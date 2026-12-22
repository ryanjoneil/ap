package lsap_test

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/bruteforce"
	"github.com/ryanjoneil/ap/lsap"
)

// randomRect returns an n×m problem with n, m ∈ 1..6 and costs in [−9, 9], and
// a mask that forbids each edge with probability 0, ¼ or ½, chosen once for
// the problem.
func randomRect(rng *rand.Rand) ([][]int64, [][]bool) {
	n, m := 1+rng.IntN(6), 1+rng.IntN(6)
	quarters := rng.IntN(3) // Forbid with probability quarters/4.
	c := make([][]int64, n)
	mask := make([][]bool, n)
	for i := range c {
		c[i] = make([]int64, m)
		mask[i] = make([]bool, m)
		for j := range c[i] {
			c[i][j] = rng.Int64N(19) - 9
			mask[i][j] = rng.IntN(4) >= quarters
		}
	}
	return c, mask
}

// allowed reports whether mask allows (u, v); a nil mask allows every edge.
func allowed(mask [][]bool, u, v int) bool {
	return mask == nil || mask[u][v]
}

// checkMatch calls Match on a and compares it with brute force for k pairs of
// c restricted to mask, where a nil mask allows every edge. It checks the
// match, Cost, and that the dual prices prove optimality: they are feasible
// and agree with ReducedCost on every allowed edge, they meet complementary
// slackness and the sign rules, and their objective equals Cost.
func checkMatch(t *testing.T, name string, a *lsap.LSAP[int64], c [][]int64, mask [][]bool, k int) {
	t.Helper()

	best, feasible := bruteforce.MinSumK(c, mask, k)
	m, err := a.Match()
	if !feasible {
		if !errors.Is(err, ap.ErrInfeasible) {
			t.Fatalf("%s: %v mask %v: got (%v, %v); want ErrInfeasible", name, c, mask, m, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("%s: %v mask %v: Match: %v", name, c, mask, err)
	}

	nU, nV := len(c), len(c[0])
	if len(m) != nU {
		t.Fatalf("%s: %v mask %v: match %v has length %d; want %d", name, c, mask, m, len(m), nU)
	}
	matchedV := make([]bool, nV)
	var pairs int
	var sum int64
	for u, v := range m {
		if v < 0 {
			continue
		}
		if v >= nV || matchedV[v] || !allowed(mask, u, v) {
			t.Fatalf("%s: %v mask %v: match %v reuses or forbids column %d", name, c, mask, m, v)
		}
		matchedV[v] = true
		pairs++
		sum += c[u][v]
	}
	if pairs != k || sum != best || a.Cost() != best {
		t.Fatalf("%s: %v mask %v: match %v has %d pairs costing %d, Cost() = %d; want %d pairs costing %d",
			name, c, mask, m, pairs, sum, a.Cost(), k, best)
	}

	d := a.DualPrices()
	if len(d.U) != nU || len(d.V) != nV {
		t.Fatalf("%s: %v: dual prices %v; want %d and %d", name, c, d, nU, nV)
	}
	if k == min(nU, nV) && d.W != 0 {
		t.Fatalf("%s: %v: W = %d; want 0", name, c, d.W)
	}
	for u := range nU {
		for v := range nV {
			got, ok := a.ReducedCost(u, v)
			if !allowed(mask, u, v) {
				if ok {
					t.Fatalf("%s: %v mask %v: ReducedCost(%d, %d) is available", name, c, mask, u, v)
				}
				continue
			}
			rc := c[u][v] - d.U[u] - d.V[v] - d.W
			if rc < 0 || !ok || got != rc || (m[u] == v && rc != 0) {
				t.Fatalf("%s: %v mask %v: match %v, duals %v: edge (%d, %d) has reduced cost %d; ReducedCost = %d, %v",
					name, c, mask, m, d, u, v, rc, got, ok)
			}
		}
	}

	obj := int64(k) * d.W
	for u, x := range d.U {
		if (k < nU && x > 0) || (m[u] < 0 && x != 0) {
			t.Fatalf("%s: %v: match %v, U[%d] = %d", name, c, m, u, x)
		}
		obj += x
	}
	for v, x := range d.V {
		if (k < nV && x > 0) || (!matchedV[v] && x != 0) {
			t.Fatalf("%s: %v: match %v, V[%d] = %d", name, c, m, v, x)
		}
		obj += x
	}
	if obj != best {
		t.Fatalf("%s: %v: duals %v have objective %d; want %d", name, c, d, obj, best)
	}
}

// forbidden returns the edges that mask forbids, in random order.
func forbidden(rng *rand.Rand, mask [][]bool) [][2]int {
	var edges [][2]int
	for u, row := range mask {
		for v, ok := range row {
			if !ok {
				edges = append(edges, [2]int{u, v})
			}
		}
	}
	rng.Shuffle(len(edges), func(i, j int) { edges[i], edges[j] = edges[j], edges[i] })
	return edges
}

// fullRectMask returns an n×m mask allowing every edge.
func fullRectMask(n, m int) [][]bool {
	mask := make([][]bool, n)
	for i := range mask {
		mask[i] = make([]bool, m)
		for j := range mask[i] {
			mask[i][j] = true
		}
	}
	return mask
}

// newMasked returns a dense solver for c with the edges forbidden by mask
// fixed out, unsolved.
func newMasked(t *testing.T, rng *rand.Rand, c [][]int64, mask [][]bool) *lsap.LSAP[int64] {
	t.Helper()
	a, err := lsap.New(c)
	if err != nil {
		t.Fatalf("%v: New: %v", c, err)
	}
	for _, e := range forbidden(rng, mask) {
		a.Fix(e[0], e[1], false)
	}
	return a
}

func TestRectDense(t *testing.T) {
	rng := rand.New(rand.NewPCG(94, 1))
	for range 3000 {
		c, mask := randomRect(rng)
		k := min(len(c), len(c[0]))
		a, err := lsap.New(c)
		if err != nil {
			t.Fatalf("%v: New: %v", c, err)
		}
		edges := forbidden(rng, mask)
		half := len(edges) / 2
		seen := fullRectMask(len(c), len(c[0]))
		for _, e := range edges[:half] {
			a.Fix(e[0], e[1], false)
			seen[e[0]][e[1]] = false
		}
		checkMatch(t, "before", a, c, seen, k)
		for _, e := range edges[half:] {
			a.Fix(e[0], e[1], false)
		}
		checkMatch(t, "after", a, c, mask, k)
	}
}

// randomFixes makes up to count random Fix calls on a, each forbidding or
// requiring an edge that mask still allows, and checks a after each.
func randomFixes(t *testing.T, rng *rand.Rand, name string, a *lsap.LSAP[int64], c [][]int64, mask [][]bool, count int) {
	t.Helper()
	k := min(len(c), len(c[0]))
	for range count {
		var live [][2]int
		for u, row := range mask {
			for v, ok := range row {
				if ok {
					live = append(live, [2]int{u, v})
				}
			}
		}
		if len(live) == 0 {
			return
		}
		e := live[rng.IntN(len(live))]
		value := rng.IntN(2) == 0
		a.Fix(e[0], e[1], value)
		fixMask(mask, e[0], e[1], value)
		checkMatch(t, name, a, c, mask, k)
	}
}

func TestRectDenseFix(t *testing.T) {
	rng := rand.New(rand.NewPCG(94, 2))
	for range 2000 {
		c, mask := randomRect(rng)
		k := min(len(c), len(c[0]))
		a := newMasked(t, rng, c, mask)
		checkMatch(t, "solve", a, c, mask, k)
		m, err := a.Match()
		cost, duals := a.Cost(), a.DualPrices()

		b := a.Copy()
		randomFixes(t, rng, "copy", b, c, cloneMask(mask), 5)
		if m2, err2 := a.Match(); !slices.Equal(m, m2) || !errors.Is(err2, err) ||
			(err == nil && (a.Cost() != cost || !reflect.DeepEqual(a.DualPrices(), duals))) {
			t.Fatalf("%v: original after fixing a copy: %v, %v; want %v, %v", c, m2, err2, m, err)
		}

		randomFixes(t, rng, "original", a, c, mask, 5)
	}
}

// TestRectFreedColumn forbids an assigned edge whose column has a price below
// 0, so that the column is freed with a price unlike the other free columns.
func TestRectFreedColumn(t *testing.T) {
	c := [][]int64{{0, 5, 9}, {0, 1, 9}}
	a, err := lsap.New(c)
	if err != nil {
		t.Fatal(err)
	}
	checkMatch(t, "solve", a, c, nil, 2)
	if a.Cost() != 1 {
		t.Fatalf("cost %d; want 1", a.Cost())
	}
	mask := fullRectMask(2, 3)
	mask[0][0] = false
	a.Fix(0, 0, false)
	checkMatch(t, "freed", a, c, mask, 2)
	if a.Cost() != 5 {
		t.Fatalf("cost %d; want 5", a.Cost())
	}
}

func TestRectShapes(t *testing.T) {
	for _, tc := range []struct {
		c    [][]int64
		want []int
	}{
		{[][]int64{{3, 1, 2}}, []int{1}},
		{[][]int64{{3}, {1}, {2}}, []int{-1, 0, -1}},
	} {
		a, err := lsap.New(tc.c)
		if err != nil {
			t.Fatalf("%v: %v", tc.c, err)
		}
		m, err := a.Match()
		if err != nil || !slices.Equal(m, tc.want) || a.Cost() != 1 {
			t.Errorf("%v: %v, %v, cost %d; want %v, cost 1", tc.c, m, err, a.Cost(), tc.want)
		}
		checkMatch(t, "shape", a, tc.c, nil, 1)
	}
	for _, c := range [][][]int64{{{}}, {}} {
		if _, err := lsap.New(c); err == nil || !strings.Contains(err.Error(), "empty") {
			t.Errorf("%v: got %v; want an empty-matrix error", c, err)
		}
	}
	// M = 1·(42 + 43) + 42 + 1 = 128 overflows int8.
	if _, err := lsap.New([][]int8{{-43, 42, 0}}); err == nil ||
		err.Error() != "lsap: cost range [-43, 42] is too wide for int8 with a 1×3 matrix" {
		t.Errorf("too wide 1×3: got %v", err)
	}
	if _, err := lsap.New([][]int8{{-43}, {42}, {0}}); err == nil ||
		err.Error() != "lsap: cost range [-43, 42] is too wide for int8 with a 3×1 matrix" {
		t.Errorf("too wide 3×1: got %v", err)
	}
	if _, err := lsap.New([][]int64{{1, 2}, {3}}); err == nil ||
		err.Error() != "lsap: cost matrix is ragged: row 1 has 1 costs; want 2" {
		t.Errorf("ragged: got %v", err)
	}
}

func TestRectAssign(t *testing.T) {
	a, err := lsap.New([][]int64{{1, 2, 3}, {4, 5, 6}})
	if err != nil {
		t.Fatal(err)
	}
	if p, err := a.Assign(); !errors.Is(err, ap.ErrInfeasible) {
		t.Errorf("2×3 Assign: %v, %v; want ErrInfeasible", p, err)
	}

	rng := rand.New(rand.NewPCG(94, 3))
	for range 200 {
		n := 1 + rng.IntN(6)
		c := make([][]int64, n)
		for i := range c {
			c[i] = make([]int64, n)
			for j := range c[i] {
				c[i][j] = rng.Int64N(19) - 9
			}
		}
		a, _ := lsap.New(c)
		b, _ := lsap.New(c)
		p, err := a.Assign()
		m, err2 := b.Match()
		if err != nil || err2 != nil || !slices.Equal([]int(p), m) || a.Cost() != b.Cost() ||
			!reflect.DeepEqual(a.DualPrices(), b.DualPrices()) {
			t.Fatalf("%v: Assign %v, %v; Match %v, %v", c, p, err, m, err2)
		}
	}
}

// TestRectOverflowInt8 checks that a narrow T never gives a wrong answer on a
// rectangular problem: New rejects it, Match reports ErrOverflow, or the cost
// is optimal.
func TestRectOverflowInt8(t *testing.T) {
	rng := rand.New(rand.NewPCG(94, 4))
	var rejected, overflowed, solved int
	for range 2000 {
		n, m := 1+rng.IntN(4), 1+rng.IntN(4)
		w := 1 + rng.Int64N(128) // Costs in [−w, w − 1] ⊆ int8.
		c64 := make([][]int64, n)
		c := make([][]int8, n)
		for i := range c {
			c64[i], c[i] = make([]int64, m), make([]int8, m)
			for j := range c[i] {
				c64[i][j] = rng.Int64N(2*w) - w
				c[i][j] = int8(c64[i][j])
			}
		}
		a, err := lsap.New(c)
		if err != nil {
			rejected++
			continue
		}
		match, err := a.Match()
		if errors.Is(err, ap.ErrOverflow) {
			overflowed++
			continue
		}
		best, _ := bruteforce.MinSumK(c64, nil, min(n, m))
		var sum int64
		for u, v := range match {
			if v >= 0 {
				sum += c64[u][v]
			}
		}
		if err != nil || sum != best || int64(a.Cost()) != best {
			t.Fatalf("%v: %v, %v, cost %d; want cost %d", c, match, err, a.Cost(), best)
		}
		solved++
	}
	if rejected == 0 || overflowed == 0 || solved == 0 {
		t.Errorf("rejected %d, overflowed %d, solved %d; want some of each", rejected, overflowed, solved)
	}
}

// checkSameMatch solves a and b with Match and checks that everything they
// report is equal.
func checkSameMatch(t *testing.T, a, b *lsap.LSAP[int64], nU, nV int) {
	t.Helper()
	m, err := a.Match()
	want, wantErr := b.Match()
	if !errors.Is(err, wantErr) || !slices.Equal(m, want) {
		t.Fatalf("Match: %v, %v; want %v, %v", m, err, want, wantErr)
	}
	if wantErr != nil {
		return
	}
	if a.Cost() != b.Cost() || !reflect.DeepEqual(a.DualPrices(), b.DualPrices()) {
		t.Fatalf("cost %d, %v; want %d, %v", a.Cost(), a.DualPrices(), b.Cost(), b.DualPrices())
	}
	for u := range nU {
		for v := range nV {
			x, ok := a.ReducedCost(u, v)
			if y, yok := b.ReducedCost(u, v); x != y || ok != yok {
				t.Fatalf("ReducedCost(%d, %d) = %d, %v; want %d, %v", u, v, x, ok, y, yok)
			}
		}
	}
}

func TestRectReset(t *testing.T) {
	rng := rand.New(rand.NewPCG(94, 5))
	a, err := lsap.New([][]int64{{1}})
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range [][2]int{{3, 5}, {5, 3}, {4, 4}, {3, 5}} {
		c := make([][]int64, shape[0])
		for i := range c {
			c[i] = make([]int64, shape[1])
			for j := range c[i] {
				c[i][j] = rng.Int64N(19) - 9
			}
		}
		if err := a.Reset(c); err != nil {
			t.Fatalf("%v: Reset: %v", shape, err)
		}
		b, err := lsap.New(c)
		if err != nil {
			t.Fatal(err)
		}
		checkSameMatch(t, a, b, shape[0], shape[1])
		checkMatch(t, "reset", a, c, nil, min(shape[0], shape[1]))
	}
}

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
	checkMatchReq(t, name, a, c, mask, k, nil)
}

// checkMatchReq is checkMatch for a solver on which the edges req are
// required, and mask allows no other edge in their rows and columns. The
// answer is then req plus the best k − len(req) pairs among the other rows and
// columns, since with k < min(n, m) a required edge's row need not be matched
// otherwise. With k < min(n, m), the sign rules don't apply to the rows and
// columns of req: their prices only make the required edges' reduced costs 0
// (see DualPrices).
func checkMatchReq(t *testing.T, name string, a *lsap.LSAP[int64], c [][]int64, mask [][]bool, k int, req [][2]int) {
	t.Helper()

	nU, nV := len(c), len(c[0])
	reqU, reqV := make([]bool, nU), make([]bool, nV)
	var best int64
	feasible := len(req) <= k
	if feasible {
		rest := fullRectMask(nU, nV)
		if mask != nil {
			rest = cloneMask(mask)
		}
		for _, e := range req {
			reqU[e[0]], reqV[e[1]] = true, true
			best += c[e[0]][e[1]]
		}
		for u := range nU {
			for v := range nV {
				if reqU[u] || reqV[v] {
					rest[u][v] = false
				}
			}
		}
		rb, ok := bruteforce.MinSumK(c, rest, k-len(req))
		best, feasible = best+rb, ok
	}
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
	for _, e := range req {
		if m[e[0]] != e[1] {
			t.Fatalf("%s: %v mask %v: match %v lacks required edge %v", name, c, mask, m, e)
		}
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

	// With k < min(nU, nV), the sign rules can't hold on required rows and
	// columns (see DualPrices), so they are exempt. With k = min(nU, nV),
	// nothing is.
	exempt := k < min(nU, nV)
	obj := int64(k) * d.W
	for u, x := range d.U {
		if (k < nU && x > 0 && (!exempt || !reqU[u])) || (m[u] < 0 && x != 0) {
			t.Fatalf("%s: %v: match %v, U[%d] = %d", name, c, m, u, x)
		}
		obj += x
	}
	for v, x := range d.V {
		if (k < nV && x > 0 && (!exempt || !reqV[v])) || (!matchedV[v] && x != 0) {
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

// randomFixes makes up to count random Fix calls on a, which solves for k
// pairs and has no required edges yet, each forbidding or requiring an edge
// that mask still allows, and checks a after each. Forbidding a required edge
// is a conflict, after which a must be infeasible, and it stops there.
func randomFixes(t *testing.T, rng *rand.Rand, name string, a *lsap.LSAP[int64], c [][]int64, mask [][]bool, k, count int) {
	t.Helper()
	var req [][2]int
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
		switch i := slices.Index(req, e); {
		case i >= 0 && !value:
			if m, err := a.Match(); !errors.Is(err, ap.ErrInfeasible) {
				t.Fatalf("%s: %v: forbade required edge %v: got %v, %v; want ErrInfeasible", name, c, e, m, err)
			}
			return
		case i < 0 && value:
			req = append(req, e)
		}
		checkMatchReq(t, name, a, c, mask, k, req)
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
		randomFixes(t, rng, "copy", b, c, cloneMask(mask), k, 5)
		if m2, err2 := a.Match(); !slices.Equal(m, m2) || !errors.Is(err2, err) ||
			(err == nil && (a.Cost() != cost || !reflect.DeepEqual(a.DualPrices(), duals))) {
			t.Fatalf("%v: original after fixing a copy: %v, %v; want %v, %v", c, m2, err2, m, err)
		}

		randomFixes(t, rng, "original", a, c, mask, k, 5)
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

// maskEdges returns the edges of c that mask allows, in random order; a nil
// mask allows every edge.
func maskEdges(rng *rand.Rand, c [][]int64, mask [][]bool) []ap.Edge[int64] {
	var edges []ap.Edge[int64]
	for u, row := range c {
		for v, cost := range row {
			if allowed(mask, u, v) {
				edges = append(edges, ap.Edge[int64]{U: u, V: v, Cost: cost})
			}
		}
	}
	rng.Shuffle(len(edges), func(i, j int) { edges[i], edges[j] = edges[j], edges[i] })
	return edges
}

// newSparseMasked returns a sparse solver for c with the edges forbidden by
// mask left out of the edge list, unsolved.
func newSparseMasked(t *testing.T, rng *rand.Rand, c [][]int64, mask [][]bool) *lsap.LSAP[int64] {
	t.Helper()
	a, err := lsap.NewSparseRect(len(c), len(c[0]), maskEdges(rng, c, mask))
	if err != nil {
		t.Fatalf("%v mask %v: NewSparseRect: %v", c, mask, err)
	}
	return a
}

func TestRectSparse(t *testing.T) {
	rng := rand.New(rand.NewPCG(96, 1))
	for range 3000 {
		c, mask := randomRect(rng)
		k := min(len(c), len(c[0]))
		a := newSparseMasked(t, rng, c, mask)
		checkMatch(t, "before", a, c, mask, k)

		// Forbid about a quarter of the remaining edges, and solve again.
		for u, row := range mask {
			for v, ok := range row {
				if ok && rng.IntN(4) == 0 {
					a.Fix(u, v, false)
					mask[u][v] = false
				}
			}
		}
		checkMatch(t, "after", a, c, mask, k)
	}
}

func TestRectSparseFix(t *testing.T) {
	rng := rand.New(rand.NewPCG(96, 2))
	for range 2000 {
		c, mask := randomRect(rng)
		k := min(len(c), len(c[0]))
		a := newSparseMasked(t, rng, c, mask)
		checkMatch(t, "solve", a, c, mask, k)
		m, err := a.Match()
		cost, duals := a.Cost(), a.DualPrices()

		b := a.Copy()
		randomFixes(t, rng, "copy", b, c, cloneMask(mask), k, 5)
		if m2, err2 := a.Match(); !slices.Equal(m, m2) || !errors.Is(err2, err) ||
			(err == nil && (a.Cost() != cost || !reflect.DeepEqual(a.DualPrices(), duals))) {
			t.Fatalf("%v: original after fixing a copy: %v, %v; want %v, %v", c, m2, err2, m, err)
		}

		randomFixes(t, rng, "original", a, c, mask, k, 5)
	}
}

// TestRectSparseFreedColumn is TestRectFreedColumn for the sparse solver.
func TestRectSparseFreedColumn(t *testing.T) {
	c := [][]int64{{0, 5, 9}, {0, 1, 9}}
	a := newSparseMasked(t, rand.New(rand.NewPCG(96, 3)), c, nil)
	checkMatch(t, "solve", a, c, nil, 2)
	mask := fullRectMask(2, 3)
	mask[0][0] = false
	a.Fix(0, 0, false)
	checkMatch(t, "freed", a, c, mask, 2)
	if a.Cost() != 5 {
		t.Fatalf("cost %d; want 5", a.Cost())
	}
}

// TestRectSparseOverflowInt8 is TestRectOverflowInt8 for the sparse solver,
// with masked edges left out.
func TestRectSparseOverflowInt8(t *testing.T) {
	rng := rand.New(rand.NewPCG(96, 4))
	var rejected, overflowed, infeasible, solved int
	for range 2000 {
		n, m := 1+rng.IntN(4), 1+rng.IntN(4)
		w := 1 + rng.Int64N(128) // Costs in [−w, w − 1] ⊆ int8.
		c64 := make([][]int64, n)
		mask := make([][]bool, n)
		var edges []ap.Edge[int8]
		for i := range c64 {
			c64[i], mask[i] = make([]int64, m), make([]bool, m)
			for j := range c64[i] {
				c64[i][j] = rng.Int64N(2*w) - w
				if mask[i][j] = rng.IntN(5) > 0; mask[i][j] {
					edges = append(edges, ap.Edge[int8]{U: i, V: j, Cost: int8(c64[i][j])})
				}
			}
		}
		a, err := lsap.NewSparseRect(n, m, edges)
		if err != nil {
			rejected++
			continue
		}
		match, err := a.Match()
		if errors.Is(err, ap.ErrOverflow) {
			overflowed++
			continue
		}
		best, feasible := bruteforce.MinSumK(c64, mask, min(n, m))
		if !feasible {
			if !errors.Is(err, ap.ErrInfeasible) {
				t.Fatalf("%v mask %v: %v, %v; want ErrInfeasible", c64, mask, match, err)
			}
			infeasible++
			continue
		}
		var sum int64
		for u, v := range match {
			if v >= 0 {
				sum += c64[u][v]
			}
		}
		if err != nil || sum != best || int64(a.Cost()) != best {
			t.Fatalf("%v mask %v: %v, %v, cost %d; want cost %d", c64, mask, match, err, a.Cost(), best)
		}
		solved++
	}
	if rejected == 0 || overflowed == 0 || infeasible == 0 || solved == 0 {
		t.Errorf("rejected %d, overflowed %d, infeasible %d, solved %d; want some of each",
			rejected, overflowed, infeasible, solved)
	}
}

func TestRectSparseIsolated(t *testing.T) {
	// Column 1 has no edge, but only the 2 rows must be assigned.
	a, err := lsap.NewSparseRect(2, 3, []ap.Edge[int64]{{U: 0, V: 0, Cost: 4}, {U: 1, V: 0, Cost: 1}, {U: 1, V: 2, Cost: 7}})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := a.Match(); err != nil || !slices.Equal(m, []int{0, 2}) || a.Cost() != 11 {
		t.Errorf("got %v, %v, cost %d; want [0 2], cost 11", m, err, a.Cost())
	}
}

func TestRectSparseEmpty(t *testing.T) {
	for _, tc := range []struct {
		name   string
		nU, nV int
		edges  []ap.Edge[int64]
	}{
		// Row 1 has no edge, and every row must be assigned.
		{"empty row", 2, 3, []ap.Edge[int64]{{U: 0, V: 0, Cost: 1}, {U: 0, V: 2, Cost: 1}}},
		// Column 1 has no edge, and every column must be assigned.
		{"empty column", 3, 2, []ap.Edge[int64]{{U: 0, V: 0, Cost: 1}, {U: 2, V: 0, Cost: 1}}},
	} {
		a, err := lsap.NewSparseRect(tc.nU, tc.nV, tc.edges)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if m, err := a.Match(); !errors.Is(err, ap.ErrInfeasible) {
			t.Errorf("%s: got %v, %v; want ErrInfeasible", tc.name, m, err)
		}
	}

	// Forbidding row 0's only edge leaves it none, which the re-solve finds.
	a, err := lsap.NewSparseRect(2, 3, []ap.Edge[int64]{{U: 0, V: 0, Cost: 0}, {U: 1, V: 0, Cost: 0}, {U: 1, V: 1, Cost: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := a.Match(); err != nil || !slices.Equal(m, []int{0, 1}) {
		t.Fatalf("got %v, %v; want [0 1]", m, err)
	}
	a.Fix(0, 0, false)
	if m, err := a.Match(); !errors.Is(err, ap.ErrInfeasible) {
		t.Errorf("after Fix: got %v, %v; want ErrInfeasible", m, err)
	}
}

func TestRectSparseErrors(t *testing.T) {
	for _, tc := range []struct {
		nU, nV int
		edges  []ap.Edge[int64]
		want   string
	}{
		{0, 3, nil, "lsap: nu = 0; want nu ≥ 1"},
		{3, 0, nil, "lsap: nv = 0; want nv ≥ 1"},
		{2, 3, []ap.Edge[int64]{{U: 0, V: 3}}, "lsap: edge 0 (0, 3) out of range for nu = 2, nv = 3"},
		// Transposed: the error still names the caller's indices.
		{3, 2, []ap.Edge[int64]{{U: 0, V: 1}, {U: 0, V: 2}}, "lsap: edge 1 (0, 2) out of range for nu = 3, nv = 2"},
		{3, 2, []ap.Edge[int64]{{U: 3, V: 0}}, "lsap: edge 0 (3, 0) out of range for nu = 3, nv = 2"},
		{2, 3, []ap.Edge[int64]{{U: 1, V: 2}, {U: 1, V: 2}}, "lsap: duplicate edge (1, 2)"},
		{3, 2, []ap.Edge[int64]{{U: 2, V: 1}, {U: 2, V: 1}}, "lsap: duplicate edge (2, 1)"},
		{2, 2, []ap.Edge[int64]{{U: 0, V: 2}}, "lsap: edge 0 (0, 2) out of range for n = 2"}, // NewSparse's message
	} {
		_, err := lsap.NewSparseRect(tc.nU, tc.nV, tc.edges)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%d×%d %v: got %v; want %q", tc.nU, tc.nV, tc.edges, err, tc.want)
		}
	}
	if _, err := lsap.NewSparseRect(0, 0, []ap.Edge[int64](nil)); err == nil ||
		err.Error() != "lsap: n = 0; want n ≥ 1" {
		t.Errorf("0×0: got %v", err)
	}
}

// TestRectSparseSquare checks that NewSparseRect(n, n, edges) is
// NewSparse(n, edges).
func TestRectSparseSquare(t *testing.T) {
	rng := rand.New(rand.NewPCG(96, 5))
	for range 200 {
		c, mask := randomRect(rng)
		n := len(c)
		c = c[:min(n, len(c[0]))]
		n = len(c)
		for i := range c {
			c[i], mask[i] = c[i][:n], mask[i][:n]
		}
		edges := maskEdges(rng, c, mask[:n])
		a, errA := lsap.NewSparseRect(n, n, edges)
		b, errB := lsap.NewSparse(n, edges)
		if errA != nil || errB != nil {
			t.Fatalf("%v: %v, %v", c, errA, errB)
		}
		checkSameMatch(t, a, b, n, n)
	}
}

// cardKind is a kind of solver for the k-cardinality tests. build returns a
// solver for c that allows exactly the edges mask allows, unsolved, where a
// nil mask allows every edge: the dense one forbids the others with Fix, and
// the sparse one leaves them out of its edges. kept returns the mask that
// SetCardinality leaves, since it drops fixes but not missing edges.
type cardKind struct {
	name   string
	build  func(t *testing.T, rng *rand.Rand, c [][]int64, mask [][]bool) *lsap.LSAP[int64]
	sparse bool
}

var cardKinds = []cardKind{{"dense", newMasked, false}, {"sparse", newSparseMasked, true}}

func (k cardKind) kept(mask [][]bool) [][]bool {
	if k.sparse {
		return mask
	}
	return nil
}

// buildInt8 is cardKind.build for int8 costs, without the shuffles, and
// returns the constructor's error.
func (k cardKind) buildInt8(c [][]int8, mask [][]bool) (*lsap.LSAP[int8], error) {
	if !k.sparse {
		a, err := lsap.New(c)
		if err != nil {
			return nil, err
		}
		for u, row := range c {
			for v := range row {
				if !allowed(mask, u, v) {
					a.Fix(u, v, false)
				}
			}
		}
		return a, nil
	}
	var edges []ap.Edge[int8]
	for u, row := range c {
		for v, cost := range row {
			if allowed(mask, u, v) {
				edges = append(edges, ap.Edge[int8]{U: u, V: v, Cost: cost})
			}
		}
	}
	return lsap.NewSparseRect(len(c), len(c[0]), edges)
}

func TestCardinalityExactlyK(t *testing.T) {
	for _, kind := range cardKinds {
		rng := rand.New(rand.NewPCG(98, 0))
		for _, c := range [][][]int64{{{-1, -1}, {-1, -1}}, {{0, 0}, {0, 0}}, {{5, 5}, {5, 5}}} {
			a := kind.build(t, rng, c, nil)
			if err := a.SetCardinality(1); err != nil {
				t.Fatal(err)
			}
			checkMatch(t, kind.name+" k = 1", a, c, nil, 1)
		}
	}
}

// setCardinality calls SetCardinality(k) on a, then forbids the edges that
// mask forbids, since SetCardinality drops fixes.
func setCardinality(t *testing.T, rng *rand.Rand, a *lsap.LSAP[int64], c [][]int64, mask [][]bool, k int) {
	t.Helper()
	if err := a.SetCardinality(k); err != nil {
		t.Fatalf("%v: SetCardinality(%d): %v", c, k, err)
	}
	for _, e := range forbidden(rng, mask) {
		a.Fix(e[0], e[1], false)
	}
}

func TestCardinality(t *testing.T) {
	for _, kind := range cardKinds {
		t.Run(kind.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(98, 1))
			for range 2000 {
				c, mask := randomRect(rng)
				a := kind.build(t, rng, c, mask)
				s := min(len(c), len(c[0]))
				for _, i := range rng.Perm(s) {
					setCardinality(t, rng, a, c, mask, i+1)
					checkMatch(t, "k", a, c, mask, i+1)
				}
			}
		})
	}
}

func TestCardinalityFix(t *testing.T) {
	for _, kind := range cardKinds {
		t.Run(kind.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(98, 2))
			for range 2000 {
				c, mask := randomRect(rng)
				s := min(len(c), len(c[0]))
				if s < 2 {
					continue
				}
				k := 1 + rng.IntN(s-1)
				a := kind.build(t, rng, c, mask)
				setCardinality(t, rng, a, c, mask, k)
				checkMatch(t, "solve", a, c, mask, k)
				m, err := a.Match()
				cost, duals := a.Cost(), a.DualPrices()

				b := a.Copy()
				randomFixes(t, rng, "copy", b, c, cloneMask(mask), k, 5)
				if m2, err2 := a.Match(); !slices.Equal(m, m2) || !errors.Is(err2, err) ||
					(err == nil && (a.Cost() != cost || !reflect.DeepEqual(a.DualPrices(), duals))) {
					t.Fatalf("%v: original after fixing a copy: %v, %v; want %v, %v", c, m2, err2, m, err)
				}

				randomFixes(t, rng, "original", a, c, mask, k, 5)
			}
		})
	}
}

func TestCardinalityRequired(t *testing.T) {
	c := [][]int64{{1, 9, 9}, {9, 9, 9}, {9, 9, 2}}
	req := [][2]int{{1, 0}, {0, 1}}
	for _, kind := range cardKinds {
		rng := rand.New(rand.NewPCG(98, 7))
		for _, k := range []int{1, 2} {
			a := kind.build(t, rng, c, nil)
			if err := a.SetCardinality(k); err != nil {
				t.Fatal(err)
			}
			mask := fullRectMask(3, 3)
			for _, e := range req {
				a.Fix(e[0], e[1], true)
				fixMask(mask, e[0], e[1], true)
			}
			m, err := a.Match()
			if k == 1 {
				if !errors.Is(err, ap.ErrInfeasible) {
					t.Errorf("%s k = 1: got %v, %v; want ErrInfeasible", kind.name, m, err)
				}
				continue
			}
			if err != nil || !slices.Equal(m, []int{1, 0, -1}) || a.Cost() != 18 {
				t.Errorf("%s k = 2: got %v, %v, cost %d; want [1 0 -1], cost 18", kind.name, m, err, a.Cost())
			}
			checkMatchReq(t, kind.name+" k = 2", a, c, mask, k, req)
		}
	}
}

func TestCardinalityDefault(t *testing.T) {
	for _, kind := range cardKinds {
		rng := rand.New(rand.NewPCG(98, 3))
		for range 200 {
			n := 2 + rng.IntN(5)
			c := make([][]int64, n)
			for i := range c {
				c[i] = make([]int64, n)
				for j := range c[i] {
					c[i][j] = rng.Int64N(19) - 9
				}
			}
			want := kind.build(t, rng, c, nil)
			p, err := want.Assign()
			if err != nil {
				t.Fatal(err)
			}
			a := kind.build(t, rng, c, nil)
			for _, k := range []int{0, n, 1 + rng.IntN(n-1), 0, n} {
				if err := a.SetCardinality(k); err != nil {
					t.Fatalf("%s %v: SetCardinality(%d): %v", kind.name, c, k, err)
				}
				got, err := a.Assign()
				if k > 0 && k < n {
					if !errors.Is(err, ap.ErrInfeasible) {
						t.Fatalf("%s %v: k = %d: Assign %v, %v; want ErrInfeasible", kind.name, c, k, got, err)
					}
					continue
				}
				if err != nil || !slices.Equal(got, p) || a.Cost() != want.Cost() ||
					!reflect.DeepEqual(a.DualPrices(), want.DualPrices()) {
					t.Fatalf("%s %v: k = %d: Assign %v, %v, cost %d, %v; want %v, cost %d, %v",
						kind.name, c, k, got, err, a.Cost(), a.DualPrices(), p, want.Cost(), want.DualPrices())
				}
			}
		}
	}
}

func TestCardinalityErrors(t *testing.T) {
	c := [][]int64{{5, 1, 7, 3, 9}, {2, 8, 4, 6, 0}}
	for _, kind := range cardKinds {
		a := kind.build(t, rand.New(rand.NewPCG(98, 8)), c, nil)
		if err := a.SetCardinality(1); err != nil {
			t.Fatal(err)
		}
		m, err := a.Match()
		if err != nil {
			t.Fatal(err)
		}
		if err := a.SetCardinality(3); err == nil || err.Error() != "lsap: cardinality 3 is larger than min(2, 5)" {
			t.Errorf("%s k = 3 on 2×5: got %v", kind.name, err)
		}
		if m2, err := a.Match(); err != nil || !slices.Equal(m, m2) {
			t.Errorf("%s after the error: %v, %v; want %v", kind.name, m2, err, m)
		}
		checkMatch(t, kind.name+" after the error", a, c, nil, 1)

		b, err := kind.buildInt8([][]int8{{-127, -127}, {-127, -127}}, nil) // M = −126
		if err != nil {
			t.Fatal(err)
		}
		if err := b.SetCardinality(1); err == nil || err.Error() != "lsap: cost -127 is too small for int8 with cardinality 1" {
			t.Errorf("%s int8 −127s with k = 1: got %v", kind.name, err)
		}
		// The cost, −254, overflows int8, so the solver still reports that.
		if m, err := b.Match(); !errors.Is(err, ap.ErrOverflow) {
			t.Errorf("%s int8 −127s after the error: %v, %v; want ErrOverflow", kind.name, m, err)
		}
	}
}

func TestCardinalityDropsFixes(t *testing.T) {
	for _, kind := range cardKinds {
		t.Run(kind.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(98, 4))
			for range 500 {
				c, mask := randomRect(rng)
				s := min(len(c), len(c[0]))
				k := 1 + rng.IntN(s)
				a := kind.build(t, rng, c, mask)
				checkMatch(t, "masked", a, c, mask, s)
				kept := kind.kept(cloneMask(mask))

				b := a.Copy()
				// After the copy, forbid one more edge in each, which the
				// other must not see, nor forget its own removals.
				u, v := rng.IntN(len(c)), rng.IntN(len(c[0]))
				a.Fix(u, v, false)
				mask[u][v] = false
				b.Fix(rng.IntN(len(c)), rng.IntN(len(c[0])), false)
				if err := b.SetCardinality(k); err != nil {
					t.Fatal(err)
				}
				checkMatch(t, "copy", b, c, kept, k)
				checkMatch(t, "original", a, c, mask, s)
				if err := a.SetCardinality(k); err != nil {
					t.Fatal(err)
				}
				checkMatch(t, "original", a, c, kept, k)
			}
		})
	}
}

// TestCardinalityOverflowInt8 is TestRectOverflowInt8 with a random k: a
// narrow T never gives a wrong answer. The sparse solver leaves out about a
// fifth of the edges, as in TestRectSparseOverflowInt8.
func TestCardinalityOverflowInt8(t *testing.T) {
	for _, kind := range cardKinds {
		t.Run(kind.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(98, 5))
			var rejected, overflowed, infeasible, solved int
			for range 2000 {
				n, m := 1+rng.IntN(4), 1+rng.IntN(4)
				k := 1 + rng.IntN(min(n, m))
				w := 1 + rng.Int64N(128) // Costs in [−w, w − 1] ⊆ int8.
				c64 := make([][]int64, n)
				c := make([][]int8, n)
				var mask [][]bool
				if kind.sparse {
					mask = make([][]bool, n)
				}
				for i := range c {
					c64[i], c[i] = make([]int64, m), make([]int8, m)
					if mask != nil {
						mask[i] = make([]bool, m)
					}
					for j := range c[i] {
						c64[i][j] = rng.Int64N(2*w) - w
						c[i][j] = int8(c64[i][j])
						if mask != nil {
							mask[i][j] = rng.IntN(5) > 0
						}
					}
				}
				a, err := kind.buildInt8(c, mask)
				if err == nil {
					err = a.SetCardinality(k)
				}
				if err != nil {
					rejected++
					continue
				}
				match, err := a.Match()
				if errors.Is(err, ap.ErrOverflow) {
					overflowed++
					continue
				}
				best, feasible := bruteforce.MinSumK(c64, mask, k)
				if !feasible {
					if !errors.Is(err, ap.ErrInfeasible) {
						t.Fatalf("%v mask %v, k = %d: %v, %v; want ErrInfeasible", c64, mask, k, match, err)
					}
					infeasible++
					continue
				}
				var sum int64
				var pairs int
				for u, v := range match {
					if v >= 0 {
						sum += c64[u][v]
						pairs++
					}
				}
				if err != nil || pairs != k || sum != best || int64(a.Cost()) != best {
					t.Fatalf("%v mask %v, k = %d: %v, %v, cost %d; want %d pairs, cost %d",
						c, mask, k, match, err, a.Cost(), k, best)
				}
				solved++
			}
			if rejected == 0 || overflowed == 0 || solved == 0 || (kind.sparse && infeasible == 0) {
				t.Errorf("rejected %d, overflowed %d, infeasible %d, solved %d; want some of each",
					rejected, overflowed, infeasible, solved)
			}
		})
	}
}

// TestCardinalitySparseDefault checks that the sparse solver takes the default
// cardinality, which drops its fixes but keeps its missing edges.
func TestCardinalitySparseDefault(t *testing.T) {
	rng := rand.New(rand.NewPCG(98, 6))
	for range 200 {
		c, mask := randomRect(rng)
		nU, nV := len(c), len(c[0])
		a := newSparseMasked(t, rng, c, mask)
		want := newSparseMasked(t, rng, c, mask)
		u, v := rng.IntN(nU), rng.IntN(nV)
		a.Fix(u, v, rng.IntN(2) == 0)
		for _, k := range []int{0, min(nU, nV)} {
			if err := a.SetCardinality(k); err != nil {
				t.Fatalf("%v: SetCardinality(%d): %v", c, k, err)
			}
			checkSameMatch(t, a, want, nU, nV)
		}
	}
}

// TestCardinalitySparseIsolated has rows and columns with no edges: only
// (0, 0) and (1, 1), so one or two pairs are feasible, and three aren't.
func TestCardinalitySparseIsolated(t *testing.T) {
	c := [][]int64{{2, 0, 0}, {0, -3, 0}, {0, 0, 0}}
	mask := [][]bool{{true, false, false}, {false, true, false}, {false, false, false}}
	edges := []ap.Edge[int64]{{U: 0, V: 0, Cost: 2}, {U: 1, V: 1, Cost: -3}}
	for _, tc := range []struct {
		k    int
		want []int
		cost int64
	}{{1, []int{-1, 1, -1}, -3}, {2, []int{0, 1, -1}, -1}, {3, nil, 0}} {
		a, err := lsap.NewSparseRect(3, 3, edges)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.SetCardinality(tc.k); err != nil {
			t.Fatalf("k = %d: %v", tc.k, err)
		}
		m, err := a.Match()
		if tc.want == nil {
			if !errors.Is(err, ap.ErrInfeasible) {
				t.Errorf("k = %d: got %v, %v; want ErrInfeasible", tc.k, m, err)
			}
			continue
		}
		if err != nil || !slices.Equal(m, tc.want) || a.Cost() != tc.cost {
			t.Errorf("k = %d: got %v, %v, cost %d; want %v, cost %d", tc.k, m, err, a.Cost(), tc.want, tc.cost)
		}
		checkMatch(t, "isolated", a, c, mask, tc.k)
	}
}

// TestPadCardinality checks the benchmarks' baselines, padCardinality and
// padCardinalitySparse, against brute force, on nonnegative costs.
func TestPadCardinality(t *testing.T) {
	rng := rand.New(rand.NewPCG(98, 9))
	for range 300 {
		c, _ := randomRect(rng)
		for _, row := range c {
			for j := range row {
				row[j] += 9
			}
		}
		n, m := len(c), len(c[0])
		k := 1 + rng.IntN(min(n, m))
		want, _ := bruteforce.MinSumK(c, nil, k)
		a, err := lsap.New(padCardinality(c, k))
		if err != nil {
			t.Fatal(err)
		}
		edges := maskEdges(rng, c, nil)
		b, err := lsap.NewSparse(n+m-k, padCardinalitySparse(n, m, k, edges))
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []*lsap.LSAP[int64]{a, b} {
			if _, err := x.Assign(); err != nil || x.Cost() != want {
				t.Fatalf("%v, k = %d: %v, cost %d; want %d", c, k, err, x.Cost(), want)
			}
		}
	}
}

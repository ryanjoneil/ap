package lsap_test

import (
	"errors"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/lsap"
)

// costsWithin returns random costs from -hi to hi.
func costsWithin(rng *rand.Rand, n int, hi int64) [][]int64 {
	c := make([][]int64, n)
	for i := range c {
		c[i] = make([]int64, n)
		for j := range c[i] {
			c[i][j] = rng.Int63n(2*hi+1) - hi
		}
	}
	return c
}

// checkSame solves a and b and checks that everything they report is equal, not
// just the optimal cost.
func checkSame(t *testing.T, n int, a, b *lsap.LSAP[int64]) {
	t.Helper()
	p, err := a.Assign()
	q, want := b.Assign()
	if !errors.Is(err, want) || !slices.Equal(p, q) {
		t.Fatalf("Assign: %v, %v; want %v, %v", p, err, q, want)
	}
	if want != nil {
		return
	}
	if a.Cost() != b.Cost() || !reflect.DeepEqual(a.DualPrices(), b.DualPrices()) {
		t.Fatalf("cost %d, %v; want %d, %v", a.Cost(), a.DualPrices(), b.Cost(), b.DualPrices())
	}
	for i := range n {
		for j := range n {
			x, ok := a.ReducedCost(i, j)
			if y, want := b.ReducedCost(i, j); x != y || ok != want {
				t.Fatalf("ReducedCost(%d, %d) = %d, %v; want %d, %v", i, j, x, ok, y, want)
			}
		}
	}
}

// TestReset reuses one solver for many problems of different sizes, with fixes
// and copies in between, and compares it with new solvers.
func TestReset(t *testing.T) {
	rng := rand.New(rand.NewSource(59))
	a, err := lsap.New(costsWithin(rng, 4, 9))
	if err != nil {
		t.Fatal(err)
	}
	type held struct {
		n    int
		a, b *lsap.LSAP[int64]
	}
	var copies []held
	for range 2000 {
		n := 1 + rng.Intn(9)
		c := costsWithin(rng, n, []int64{1, 20, math.MaxInt64 / 40}[rng.Intn(3)])
		if err := a.Reset(c); err != nil {
			t.Fatal(err)
		}
		b, err := lsap.New(c)
		if err != nil {
			t.Fatal(err)
		}
		c[0][0]++ // Reset must have copied its argument.

		for range rng.Intn(4) {
			if rng.Intn(2) == 0 {
				checkSame(t, n, a, b)
			}
			if rng.Intn(3) == 0 {
				copies = append(copies, held{n, a.Copy(), b.Copy()})
			}
			u, v, value := rng.Intn(n), rng.Intn(n), rng.Intn(3) == 0
			a.Fix(u, v, value)
			b.Fix(u, v, value)
		}
		checkSame(t, n, a, b)

		// Copies must not notice that the original was reset.
		if len(copies) > 5 {
			for _, h := range copies {
				checkSame(t, h.n, h.a, h.b)
			}
			copies = copies[:0]
		}
	}
}

func TestResetSparse(t *testing.T) {
	a, err := lsap.NewSparse(2, []ap.Edge[int64]{{U: 0, V: 0, Cost: 1}})
	if err != nil {
		t.Fatal(err)
	}
	c := [][]int64{{5, 1, 4}, {2, 9, 9}, {3, 3, 3}}
	if err := a.Reset(c); err != nil {
		t.Fatal(err)
	}
	b, err := lsap.New(c)
	if err != nil {
		t.Fatal(err)
	}
	checkSame(t, 3, a, b)
}

// TestResetAfterOverflow checks that Reset clears an overflow, which otherwise
// stays with a solver for good.
func TestResetAfterOverflow(t *testing.T) {
	a, err := lsap.New([][]int64{{math.MaxInt64 / 2}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Assign(); !errors.Is(err, ap.ErrOverflow) {
		t.Fatalf("got %v; want an overflow", err)
	}
	if err := a.Reset([][]int64{{7}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Assign(); err != nil || a.Cost() != 7 {
		t.Errorf("cost %d, %v; want 7", a.Cost(), err)
	}
}

// TestResetInvalid checks that Reset rejects what New does, with the same
// error, and leaves the solver as it was.
func TestResetInvalid(t *testing.T) {
	c := [][]int64{{4, 1}, {2, 8}}
	a, err := lsap.New(c)
	if err != nil {
		t.Fatal(err)
	}
	b := a.Copy()
	for _, bad := range [][][]int64{
		{},
		{{1, 2}},
		{{1, 2}, {3}},
		{{math.MinInt64}},
		{{0, math.MaxInt64}, {0, 0}},
	} {
		_, want := lsap.New(bad)
		if err := a.Reset(bad); err == nil || want == nil || err.Error() != want.Error() {
			t.Errorf("%v: got %v; want %v", bad, err, want)
		}
		checkSame(t, 2, a, b)
	}
}

// TestResetAllocs checks that solving no larger problems allocates only the
// permutation that Assign returns.
func TestResetAllocs(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	var problems [][][]int64
	for n := 12; n > 0; n-- {
		problems = append(problems, costsWithin(rng, n, 50))
	}
	a, err := lsap.New(problems[0])
	if err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(10, func() {
		for _, c := range problems {
			if err := a.Reset(c); err != nil {
				t.Fatal(err)
			}
			if _, err := a.Assign(); err != nil {
				t.Fatal(err)
			}
		}
	})
	if want := float64(len(problems)); allocs > want {
		t.Errorf("%v allocations for %v problems", allocs, want)
	}
}

// TestResetAfterFix checks that an edge forbidden before Reset doesn't shrink
// the range of costs that can be solved after it.
func TestResetAfterFix(t *testing.T) {
	// The largest cost that a new solver with n = 1 can solve. Forbidding an
	// edge leaves less room, since M is larger than any cost.
	const big = (math.MaxInt64 - 1) / 3
	c := [][]int64{{big}}
	a, err := lsap.New(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Copy().Assign(); err != nil {
		t.Fatalf("a new solver: %v", err)
	}
	a.Fix(0, 0, false)
	if err := a.Reset(c); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Assign(); err != nil || a.Cost() != big {
		t.Errorf("cost %d, %v; want %d", a.Cost(), err, int64(big))
	}
}

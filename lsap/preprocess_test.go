package lsap

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ryanjoneil/ap"
)

// bookExample is the cost matrix of book Examples 4.12 and 4.13.
var bookExample = [][]int64{
	{7, 9, 10, 12},
	{2, 8, 7, 9},
	{1, 6, 7, 11},
	{3, 6, 2, 4},
}

func allEdges[T ap.Integer](c [][]T) []ap.Edge[T] {
	var edges []ap.Edge[T]
	for i, row := range c {
		for j, cij := range row {
			edges = append(edges, ap.Edge[T]{U: i, V: j, Cost: cij})
		}
	}
	return edges
}

// TestSparsePreprocessingBookExample follows book Example 4.13 through Jonker
// and Volgenant's preprocessing: column reduction, Reduction_transfer, and
// Augmenting_row_reduction, which ends with the optimal assignment ϕ = (2, 3,
// 1, 4) and v = (−4, 1, 2, 4) (Figure 4.6(d) and the last step), here
// 0-based.
func TestSparsePreprocessingBookExample(t *testing.T) {
	a, err := newSparse(4, 4, allEdges(bookExample), 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{1, 2, 0, 3}; !slices.Equal(a.rowMate, want) {
		t.Errorf("rowMate = %v; want %v", a.rowMate, want)
	}
	if want := []int64{-4, 1, 2, 4}; !slices.Equal(a.v, want) {
		t.Errorf("v = %v; want %v", a.v, want)
	}
	if want := []int64{8, 5, 5, 0}; !slices.Equal(a.u, want) {
		t.Errorf("u = %v; want %v", a.u, want)
	}
	checkPreprocessed(t, "book example", a)
}

// TestSparsePreprocessingInvariants checks, on random instances with every
// degree down to 1, that preprocessing leaves feasible dual prices within the
// margin, a consistent partial assignment, and zero reduced cost on every
// assigned edge.
func TestSparsePreprocessingInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	for trial := range 3000 {
		n := 1 + rng.IntN(8)
		k := []int64{1, 3, 100, 1 << 40}[rng.IntN(4)]
		p := []float64{0.2, 0.5, 1}[rng.IntN(3)]
		var edges []ap.Edge[int64]
		for i := range n {
			for j := range n {
				if i == j || rng.Float64() < p {
					edges = append(edges, ap.Edge[int64]{U: i, V: j, Cost: rng.Int64N(2*k+1) - k})
				}
			}
		}
		a, err := newSparse(n, n, edges, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkPreprocessed(t, fmt.Sprintf("trial %d", trial), a)
	}
}

// TestSparsePreprocessingFallback checks that when Jonker and Volgenant's
// preprocessing would leave the margin, which int8 makes easy, initialize
// falls back to Basic_preprocessing, and leaves the same invariants.
func TestSparsePreprocessingFallback(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 4))
	fellBack := 0
	for trial := range 3000 {
		n := 2 + rng.IntN(4)
		k := int64(5 + rng.IntN(30))
		var edges []ap.Edge[int8]
		for i := range n {
			for j := range n {
				if i == j || rng.IntN(3) > 0 {
					edges = append(edges, ap.Edge[int8]{U: i, V: j, Cost: int8(rng.Int64N(2*k+1) - k)})
				}
			}
		}
		a, err := newSparse(n, n, edges, 0)
		if err != nil {
			t.Fatal(err)
		}
		if a.overflow {
			continue
		}
		name := fmt.Sprintf("trial %d", trial)
		checkPreprocessed(t, name, a)

		// Rerun the preprocessing alone to see whether initialize fell back.
		b, _ := newSparse(n, n, edges, 0)
		for i := range n {
			b.rowMate[i], b.colMate[i] = -1, -1
		}
		if !b.preprocess() {
			fellBack++
		}
	}
	if fellBack == 0 {
		t.Error("no trial fell back to Basic_preprocessing")
	}
}

// checkPreprocessed checks the state that initialize leaves, as above.
func checkPreprocessed[T ap.Integer](t *testing.T, name string, a *sparse[T]) {
	t.Helper()
	if a.infeasible || a.overflow {
		t.Fatalf("%s: infeasible %v, overflow %v", name, a.infeasible, a.overflow)
	}
	g, c := a.g, a.c
	for i := range a.n {
		if !a.inMargin(a.u[i]) || !a.inMargin(a.v[i]) {
			t.Fatalf("%s: u[%d] = %d or v[%d] = %d is outside the margin %d", name, i, a.u[i], i, a.v[i], a.b)
		}
		for e := g.Start[i]; e < g.Start[i+1]; e++ {
			if rc := c[e] - a.u[i] - a.v[g.Adj[e]]; rc < 0 {
				t.Fatalf("%s: edge (%d, %d) has reduced cost %d", name, i, g.Adj[e], rc)
			}
		}
		if j := a.rowMate[i]; j >= 0 {
			e := a.rowEdge[i]
			if a.colMate[j] != i || g.Adj[e] != j || e < g.Start[i] || e >= g.Start[i+1] {
				t.Fatalf("%s: row %d has column %d, edge %d, but column %d has row %d", name, i, j, e, j, a.colMate[j])
			}
			if rc := c[e] - a.u[i] - a.v[j]; rc != 0 {
				t.Fatalf("%s: assigned edge (%d, %d) has reduced cost %d", name, i, j, rc)
			}
		}
	}
	for j, i := range a.colMate {
		if i >= 0 && a.rowMate[i] != j {
			t.Fatalf("%s: column %d has row %d, which has column %d", name, j, i, a.rowMate[i])
		}
	}
}

// TestDensePreprocessingBookExample is TestSparsePreprocessingBookExample for
// the dense kernel.
func TestDensePreprocessingBookExample(t *testing.T) {
	a := new(dense[int64])
	if err := a.reset(bookExample, false, 0); err != nil {
		t.Fatal(err)
	}
	if want := []int{1, 2, 0, 3}; !slices.Equal(a.f, want) {
		t.Errorf("f = %v; want %v", a.f, want)
	}
	if want := []int64{-4, 1, 2, 4}; !slices.Equal(a.v, want) {
		t.Errorf("v = %v; want %v", a.v, want)
	}
	if want := []int64{8, 5, 5, 0}; !slices.Equal(a.u, want) {
		t.Errorf("u = %v; want %v", a.u, want)
	}
	checkDensePreprocessed(t, "book example", a)
}

// TestDensePreprocessingInvariants is TestSparsePreprocessingInvariants and
// TestSparsePreprocessingFallback for the dense kernel, on int8 so that some
// trials fall back to three edge preprocessing.
func TestDensePreprocessingInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 5))
	fellBack := 0
	for trial := range 3000 {
		n := 1 + rng.IntN(6)
		k := int64(1 + rng.IntN(20))
		c := make([][]int8, n)
		for i := range c {
			c[i] = make([]int8, n)
			for j := range c[i] {
				c[i][j] = int8(rng.Int64N(2*k+1) - k)
			}
		}
		a := new(dense[int8])
		if err := a.reset(c, false, 0); err != nil {
			continue // M doesn't fit in int8.
		}
		if a.overflow {
			continue
		}
		checkDensePreprocessed(t, fmt.Sprintf("trial %d", trial), a)

		b := new(dense[int8])
		_ = b.reset(c, false, 0)
		for i := range n {
			b.u[i], b.v[i], b.f[i], b.fBar[i] = 0, 0, -1, -1
		}
		if !b.preprocess() {
			fellBack++
		}
	}
	if fellBack == 0 {
		t.Error("no trial fell back to three edge preprocessing")
	}
}

// checkDensePreprocessed is checkPreprocessed for the dense kernel.
func checkDensePreprocessed[T ap.Integer](t *testing.T, name string, a *dense[T]) {
	t.Helper()
	for i := range a.n {
		if !a.inMargin(a.u[i]) || !a.inMargin(a.v[i]) {
			t.Fatalf("%s: u[%d] = %d or v[%d] = %d is outside the margin %d", name, i, a.u[i], i, a.v[i], a.b)
		}
		for j := range a.n {
			if rc := a.a[i][j] - a.u[i] - a.v[j]; rc < 0 {
				t.Fatalf("%s: edge (%d, %d) has reduced cost %d", name, i, j, rc)
			}
		}
		if j := a.f[i]; j >= 0 {
			if a.fBar[j] != i {
				t.Fatalf("%s: row %d has column %d, which has row %d", name, i, j, a.fBar[j])
			}
			if rc := a.a[i][j] - a.u[i] - a.v[j]; rc != 0 {
				t.Fatalf("%s: assigned edge (%d, %d) has reduced cost %d", name, i, j, rc)
			}
		}
	}
	for j, i := range a.fBar {
		if i >= 0 && a.f[i] != j {
			t.Fatalf("%s: column %d has row %d, which has column %d", name, j, i, a.f[i])
		}
	}
}

// TestDenseRectFallback checks that when Augmenting_row_reduction would leave
// the margin on a rectangular problem, initializeRect falls back to row
// reduction alone. Here a0 = 42, so b = (127 − 42 − 1)/2 = 42. Row reduction
// assigns row 0 to column 0. Row 1 takes column 0, setting v[0] = −42 − 0,
// and row 0, displaced, would set v[0] = −42 − 1 = −43.
func TestDenseRectFallback(t *testing.T) {
	a := new(dense[int8])
	if err := a.reset([][]int8{{-42, 1, 1}, {-42, 0, 1}}, false, 0); err != nil {
		t.Fatal(err)
	}
	if a.overflow || !slices.Equal(a.u, []int8{-42, -42}) || !slices.Equal(a.v, []int8{0, 0, 0}) ||
		!slices.Equal(a.f, []int{0, -1}) || !slices.Equal(a.fBar, []int{0, -1, -1}) {
		t.Errorf("overflow %v, u %v, v %v, f %v, fBar %v; want row reduction", a.overflow, a.u, a.v, a.f, a.fBar)
	}
}

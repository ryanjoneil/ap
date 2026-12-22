package lsap

import (
	"testing"

	"github.com/ryanjoneil/ap"
)

// TestCardinalityOrientation checks that the kernel's rows are the smaller
// side for every k, so that the pool holds s − k rows, not L − k.
func TestCardinalityOrientation(t *testing.T) {
	for _, shape := range [][2]int{{3, 5}, {5, 3}} {
		nU, nV := shape[0], shape[1]
		c := make([][]int64, nU)
		var edges []ap.Edge[int64]
		for u := range c {
			c[u] = make([]int64, nV)
			for v := range c[u] {
				c[u][v] = int64(3*u + 7*v%5)
				edges = append(edges, ap.Edge[int64]{U: u, V: v, Cost: c[u][v]})
			}
		}
		for _, k := range []int{1, 2} {
			d, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			s, err := NewSparseRect(nU, nV, edges)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range []*LSAP[int64]{d, s} {
				if err := a.SetCardinality(k); err != nil {
					t.Fatal(err)
				}
				var rows, capacity int
				switch k := a.k.(type) {
				case *dense[int64]:
					rows, capacity = k.n, k.poolFree+pooled(k.f, k.pool)
				case *sparse[int64]:
					rows, capacity = k.n, k.poolFree+pooled(k.rowMate, k.pool)
				}
				if rows != 3 || capacity != 3-k {
					t.Errorf("%T %d×%d, k = %d: %d rows, pool capacity %d; want 3, %d",
						a.k, nU, nV, k, rows, capacity, 3-k)
				}
				if _, err := a.Match(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// pooled returns the number of rows assigned to the pool.
func pooled(mate []int, pool int) int {
	n := 0
	for _, j := range mate {
		if j == pool {
			n++
		}
	}
	return n
}

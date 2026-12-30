package lsap_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/instances"
	"github.com/ryanjoneil/ap/lsap"
)

// padSquare returns c padded to a square matrix with zero rows or columns, as
// book §5.4.4 suggests for solving a rectangular problem with a square LSAP
// code.
func padSquare(c [][]int64) [][]int64 {
	n, m := len(c), len(c[0])
	l := max(n, m)
	p := make([][]int64, l)
	for i := range p {
		p[i] = make([]int64, l)
		if i < n {
			copy(p[i], c[i])
		}
	}
	return p
}

// BenchmarkRectDense compares the native rectangular solve with padding the
// same problem to square, on the uniform and geometric classes of book
// §4.10.1. The geometric class draws max(n, m) points for each side. The
// padded cases at 10,000 rows or columns solve a 10,000×10,000 problem and
// are opt-in; see [instances.LargeEnv].
func BenchmarkRectDense(b *testing.B) {
	classes := []struct {
		name  string
		class func(rng *rand.Rand, n int) instances.Class
	}{
		{"uniform", func(rng *rand.Rand, _ int) instances.Class { return instances.Uniform(rng, benchK) }},
		{"geometric", func(rng *rand.Rand, n int) instances.Class { return instances.Geometric(rng, n, benchK) }},
	}
	shapes := [][2]int{{1000, 2000}, {1000, 10000}, {100, 10000}, {2000, 1000}, {10000, 1000}}
	for _, cl := range classes {
		for _, s := range shapes {
			n, m := s[0], s[1]
			name := fmt.Sprintf("class=%s/n=%d/m=%d", cl.name, n, m)
			c := func() [][]int64 { return instances.DenseRect(n, m, cl.class(benchRNG(), max(n, m))) }
			b.Run(name+"/native", func(b *testing.B) {
				c := c()
				for b.Loop() {
					a, err := lsap.New(c)
					if err != nil {
						b.Fatal(err)
					}
					if _, err := a.Match(); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run(name+"/padded", func(b *testing.B) {
				if max(n, m) >= 10000 {
					instances.SkipUnlessLarge(b)
				}
				p := padSquare(c())
				benchDense(b, p)
			})
		}
	}
}

// padSparse returns the edges of an n×m sparse problem, n < m, padded to
// m×m with dummy rows n..m−1, each joined to every column at cost 0, as
// padSquare does for a dense one. Every column needs an edge in a square
// problem, and the dummy rows must be able to take any column the real rows
// leave, so they are complete.
func padSparse(n, m int, edges []ap.Edge[int64]) []ap.Edge[int64] {
	p := append(make([]ap.Edge[int64], 0, len(edges)+(m-n)*m), edges...)
	for i := n; i < m; i++ {
		for j := range m {
			p = append(p, ap.Edge[int64]{U: i, V: j})
		}
	}
	return p
}

// BenchmarkRectSparse compares the native rectangular sparse solve with
// padding the same problem to square, on the uniform class of book §4.10.1
// with 10 edges per row (see [instances.SparseRect]). The padded 10,000×100,000
// case is left out: its 90,000 complete dummy rows would need 9·10⁹ edges.
func BenchmarkRectSparse(b *testing.B) {
	const degree = 10
	for _, s := range [][2]int{{1000, 2000}, {10000, 100000}} {
		n, m := s[0], s[1]
		name := fmt.Sprintf("class=uniform/n=%d/m=%d/degree=%d", n, m, degree)
		edges := func() []ap.Edge[int64] {
			rng := benchRNG()
			return instances.SparseRect(rng, n, m, degree, instances.Uniform(rng, benchK))
		}
		b.Run(name+"/native", func(b *testing.B) {
			edges := edges()
			for b.Loop() {
				a, err := lsap.NewSparseRect(n, m, edges)
				if err != nil {
					b.Fatal(err)
				}
				if _, err := a.Match(); err != nil {
					b.Fatal(err)
				}
			}
		})
		if m > 10000 {
			continue
		}
		b.Run(name+"/padded", func(b *testing.B) {
			benchSparse(b, m, padSparse(n, m, edges()))
		})
	}
}

// padCardinality returns a square problem of size n + m − k whose optimal
// assignments contain an optimal k-cardinality solution of the n×m problem
// c: m − k dummy rows and n − k dummy columns, joined to every real element
// at cost 0 and to each other at a prohibitive cost. Each dummy row then takes
// a real column, and each dummy column a real row, which leaves exactly k real
// pairs. It is the baseline for the native solve. It is not Volgenant's
// transformation ([679] §2), which gives a rectangular m′×(n′ + m′ − k)
// problem, m′ ≤ n′ the smaller and larger sides, that v0.9.0 can't solve, but
// a square form that it can.
//
// The prohibitive cost is P = (n + m)·(maxC + 1), with costs in [0, maxC]: an
// assignment that uses it costs at least P, and one that doesn't at most
// k·maxC < P.
func padCardinality(c [][]int64, k int) [][]int64 {
	n, m := len(c), len(c[0])
	var maxC int64
	for _, row := range c {
		for _, cij := range row {
			maxC = max(maxC, cij)
		}
	}
	prohibitive := int64(n+m) * (maxC + 1)
	size := n + m - k
	p := make([][]int64, size)
	for i := range p {
		p[i] = make([]int64, size)
		if i < n {
			copy(p[i], c[i])
			continue
		}
		for j := m; j < size; j++ {
			p[i][j] = prohibitive
		}
	}
	return p
}

// padCardinalitySparse is padCardinality for the edges of an n×m sparse
// problem: the dummies' edges to real elements, at cost 0, are explicit, and
// the prohibitive ones are left out.
func padCardinalitySparse(n, m, k int, edges []ap.Edge[int64]) []ap.Edge[int64] {
	p := append(make([]ap.Edge[int64], 0, len(edges)+(m-k)*m+(n-k)*n), edges...)
	for i := n; i < n+m-k; i++ {
		for j := range m {
			p = append(p, ap.Edge[int64]{U: i, V: j})
		}
	}
	for j := m; j < n+m-k; j++ {
		for i := range n {
			p = append(p, ap.Edge[int64]{U: i, V: j})
		}
	}
	return p
}

// cardinalities returns the values of k benchmarked for s = min(n, m): s/10,
// s/2 and s − 1.
func cardinalities(s int) []int { return []int{s / 10, s / 2, s - 1} }

// BenchmarkCardinalityDense compares the native k-cardinality solve, which
// includes the call to SetCardinality, with padCardinality, on the uniform
// and geometric classes of book §4.10.1, as BenchmarkRectDense does.
func BenchmarkCardinalityDense(b *testing.B) {
	classes := []struct {
		name  string
		class func(rng *rand.Rand, n int) instances.Class
	}{
		{"uniform", func(rng *rand.Rand, _ int) instances.Class { return instances.Uniform(rng, benchK) }},
		{"geometric", func(rng *rand.Rand, n int) instances.Class { return instances.Geometric(rng, n, benchK) }},
	}
	for _, cl := range classes {
		for _, s := range [][2]int{{1000, 1000}, {1000, 2000}} {
			n, m := s[0], s[1]
			c := func() [][]int64 { return instances.DenseRect(n, m, cl.class(benchRNG(), max(n, m))) }
			for _, k := range cardinalities(min(n, m)) {
				name := fmt.Sprintf("class=%s/n=%d/m=%d/k=%d", cl.name, n, m, k)
				b.Run(name+"/native", func(b *testing.B) {
					c := c()
					for b.Loop() {
						a, err := lsap.New(c)
						if err != nil {
							b.Fatal(err)
						}
						if err := a.SetCardinality(k); err != nil {
							b.Fatal(err)
						}
						if _, err := a.Match(); err != nil {
							b.Fatal(err)
						}
					}
				})
				b.Run(name+"/padded", func(b *testing.B) {
					benchDense(b, padCardinality(c(), k))
				})
			}
		}
	}
}

// BenchmarkCardinalitySparse is BenchmarkCardinalityDense for the sparse
// solver, on the uniform class with 10 edges per row of the smaller side (see
// [instances.SparseRect]). The padded 10,000×100,000 cases are left out, as
// in BenchmarkRectSparse: their dummy rows alone would need about 10¹⁰ edges.
func BenchmarkCardinalitySparse(b *testing.B) {
	const degree = 10
	for _, s := range [][2]int{{1000, 2000}, {10000, 100000}} {
		n, m := s[0], s[1]
		edges := func() []ap.Edge[int64] {
			rng := benchRNG()
			return instances.SparseRect(rng, n, m, degree, instances.Uniform(rng, benchK))
		}
		for _, k := range cardinalities(n) {
			name := fmt.Sprintf("class=uniform/n=%d/m=%d/degree=%d/k=%d", n, m, degree, k)
			b.Run(name+"/native", func(b *testing.B) {
				edges := edges()
				for b.Loop() {
					a, err := lsap.NewSparseRect(n, m, edges)
					if err != nil {
						b.Fatal(err)
					}
					if err := a.SetCardinality(k); err != nil {
						b.Fatal(err)
					}
					if _, err := a.Match(); err != nil {
						b.Fatal(err)
					}
				}
			})
			if m > 10000 {
				continue
			}
			b.Run(name+"/padded", func(b *testing.B) {
				benchSparse(b, n+m-k, padCardinalitySparse(n, m, k, edges()))
			})
		}
	}
}

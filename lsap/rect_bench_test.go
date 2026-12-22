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

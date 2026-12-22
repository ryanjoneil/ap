package lsap_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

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

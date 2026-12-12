package qap_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/ryanjoneil/ap/internal/instances"
	"github.com/ryanjoneil/ap/qap"
)

// BenchmarkAssign proves optimality on uniformly random matrices, and on
// uniformly random symmetric flows between locations on a grid with three rows
// and rectilinear distances, in the style of the instances of C.E. Nugent, T.E.
// Vollmann and J. Ruml, "An experimental comparison of techniques for the
// assignment of facilities to locations," Oper. Res. 16:150-173, 1968 (the
// book's reference [534]). Theirs have fixed flows.
func BenchmarkAssign(b *testing.B) {
	for _, n := range []int{9, 12} {
		rng := rand.New(rand.NewPCG(1, 0))
		uniform := func() [][]int64 { return instances.Dense(n, instances.Uniform(rng, 99)) }
		bench(b, fmt.Sprintf("uniform/n=%d", n), uniform(), uniform())

		flow, distance := instances.Dense(n, instances.Uniform(rng, 5)), instances.Dense(n, grid(3))
		for i := range flow {
			flow[i][i] = 0
			for k := range i {
				flow[i][k] = flow[k][i]
			}
		}
		bench(b, fmt.Sprintf("grid/n=%d", n), flow, distance)
	}
}

func bench(b *testing.B, name string, x, y [][]int64) {
	b.Run(name, func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			q, err := qap.New(x, y, nil)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := q.Assign(context.Background()); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// grid returns the rectilinear distances between locations on a grid.
func grid(rows int) instances.Class {
	abs := func(x int) int { return max(x, -x) }
	return func(i, j int) int64 {
		return int64(abs(i%rows-j%rows) + abs(i/rows-j/rows))
	}
}

// BenchmarkSearch runs 1,000 iterations of the tabu search, and the O(n³) start
// that precedes them.
func BenchmarkSearch(b *testing.B) {
	for _, n := range []int{25, 100} {
		rng := rand.New(rand.NewPCG(1, 0))
		x := instances.Dense(n, instances.Uniform(rng, 99))
		y := instances.Dense(n, instances.Uniform(rng, 99))
		b.Run(fmt.Sprintf("uniform/n=%d", n), func(b *testing.B) {
			q, err := qap.New(x, y, nil)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				q.Search(1000, 1)
			}
		})
	}
}

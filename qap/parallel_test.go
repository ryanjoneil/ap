package qap

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"
)

// checkGoroutines fails the test if more than before goroutines are still
// running shortly after a call.
func checkGoroutines(t *testing.T, before int) {
	t.Helper()
	// A goroutine that has signaled that it's done may take a moment to exit.
	for range 100 {
		if runtime.NumGoroutine() <= before {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("%d goroutines are running; want %d", runtime.NumGoroutine(), before)
}

// TestSearchSeeds checks that a search with several seeds returns the result of
// the best of them, and of the first among equals, with any number of workers.
func TestSearchSeeds(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 8))
	distinct := 0
	for trial := range 60 {
		// Entries of 0 and 1 give many ties, and often an optimal cost of 0,
		// which New's bound proves optimal.
		n := 4 + rng.IntN(9)
		hi := []int64{1, 1, 99}[trial%3]
		a, b := matrix(rng, n, 0, hi, false, false), matrix(rng, n, 0, hi, false, false)
		if trial%3 == 1 {
			for i := range a {
				for k := range a {
					a[i][k] *= rng.Int64N(2) * rng.Int64N(2)
					b[i][k] *= rng.Int64N(2) * rng.Int64N(2)
				}
			}
		}
		start, err := New(a, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		iterations := rng.IntN(20)
		seeds := make([]uint64, rng.IntN(12))
		for i := range seeds {
			seeds[i] = rng.Uint64()
		}

		// Run each seed alone.
		want := start.Copy()
		for _, seed := range seeds {
			q := start.Copy()
			q.Search(iterations, seed)
			if q.Cost() < want.Cost() {
				want = q
			} else if q.Cost() == want.Cost() && !slices.Equal(q.best, want.best) {
				distinct++
			}
		}

		before := runtime.NumGoroutine()
		for _, workers := range []int{1, 2, 7, 0} {
			q := start.Copy()
			q.SetWorkers(workers)
			p := q.Search(iterations, seeds...)
			if !slices.Equal(p, want.best) || q.Cost() != want.Cost() || q.Bound() != start.Bound() {
				t.Fatalf("trial %d, %d workers: %v costs %d; want %v, %d",
					trial, workers, p, q.Cost(), want.best, want.Cost())
			}
			if ran := iterations > 0 && len(seeds) > 0; ran && !q.Optimal() && !q.searched {
				t.Fatalf("trial %d: Assign would search again", trial)
			}
			checkPermutation(t, fmt.Sprintf("trial %d", trial), p, n)
		}
		checkGoroutines(t, before)
	}
	if distinct == 0 {
		t.Error("no two seeds found different solutions of the same cost")
	}
}

func TestSetWorkers(t *testing.T) {
	q, err := New([][]int{{1}}, [][]int{{1}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if q.workers != 1 {
		t.Errorf("a new solver has %d workers; want 1", q.workers)
	}
	q.SetWorkers(3)
	if c := q.Copy(); c.workers != 3 {
		t.Errorf("a copy has %d workers; want 3", c.workers)
	}
	for _, n := range []int{0, -5} {
		if q.SetWorkers(n); q.workers != runtime.GOMAXPROCS(0) {
			t.Errorf("SetWorkers(%d): %d workers; want %d", n, q.workers, runtime.GOMAXPROCS(0))
		}
	}
}

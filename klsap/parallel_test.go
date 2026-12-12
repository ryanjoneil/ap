package klsap_test

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/instances"
	"github.com/ryanjoneil/ap/klsap"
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

// checkWorkers checks that a ranking is the same, ties and final error included,
// for several numbers of workers as for one.
func checkWorkers[T ap.Integer](t *testing.T, name string, build func() (*klsap.KLSAP[T], error)) error {
	t.Helper()
	before := runtime.NumGoroutine()
	one, err := build()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	perms, costs, want := drain(t, one)
	for _, workers := range []int{2, 3, 8, 0} {
		a, err := build()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		a.SetWorkers(workers)
		p, c, err := drain(t, a)
		if err != want || !slices.Equal(c, costs) || !slices.EqualFunc(p, perms, slices.Equal) {
			t.Fatalf("%s, %d workers: %v, costs %v, %v; want %v, costs %v, %v",
				name, workers, p, c, err, perms, costs, want)
		}
	}
	checkGoroutines(t, before)
	return want
}

func TestWorkers(t *testing.T) {
	rng := rand.New(rand.NewPCG(69, 1))
	for n := 1; n <= 12; n++ {
		ins := randomInstances(rng, n)
		// Costs of 0 and 1 give many ties.
		ins = append(ins, denseInstance("binary", instances.Dense(n, instances.Uniform(rng, 1))))
		for _, in := range ins {
			for _, k := range []int{1, 2, 10, 60} {
				name := fmt.Sprintf("%s n=%d k=%d", in.name, n, k)
				err := checkWorkers(t, name, func() (*klsap.KLSAP[int64], error) { return in.build(k) })
				if err != ap.ErrInfeasible {
					t.Fatalf("%s: the ranking ended with %v; want %v", name, err, ap.ErrInfeasible)
				}
			}
		}
	}
}

// TestWorkersOverflow checks rankings that end because a subproblem overflows.
func TestWorkersOverflow(t *testing.T) {
	for _, c := range overflowInstances(t, 30) {
		err := checkWorkers(t, fmt.Sprint(c), func() (*klsap.KLSAP[int8], error) { return klsap.New(c, 10) })
		if err != ap.ErrOverflow {
			t.Fatalf("%v: got %v; want an overflow", c, err)
		}
	}
}

// TestWorkersChange checks that the number of workers can change between calls.
func TestWorkersChange(t *testing.T) {
	rng := rand.New(rand.NewPCG(69, 2))
	c := instances.Dense(9, instances.Uniform(rng, 3))
	one, err := klsap.New(c, 40)
	if err != nil {
		t.Fatal(err)
	}
	a, err := klsap.New(c, 40)
	if err != nil {
		t.Fatal(err)
	}
	for r := range 40 {
		a.SetWorkers(r % 5)
		p, err := a.Next()
		q, want := one.Next()
		if err != want || !slices.Equal(p, q) || a.Cost() != one.Cost() {
			t.Fatalf("Next %d: %v, %v; want %v, %v", r, p, err, q, want)
		}
	}
}

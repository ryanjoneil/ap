package qap

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

// TestMain lets Go run at least 8 goroutines at once, since Assign and Search run
// no more than that. Otherwise, on a machine or under taskset with few cores, the
// tests with several workers would run with one.
func TestMain(m *testing.M) {
	runtime.GOMAXPROCS(max(8, runtime.GOMAXPROCS(0)))
	os.Exit(m.Run())
}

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

// TestWorkersCapped checks that Assign and Search run no more goroutines than
// Go runs at once, however many workers are allowed.
func TestWorkersCapped(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(3))
	q, err := New([][]int{{1}}, [][]int{{1}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ workers, want int }{{1, 1}, {2, 2}, {3, 3}, {4, 3}, {1 << 40, 3}} {
		q.SetWorkers(tt.workers)
		if got := q.goroutines(); got != tt.want {
			t.Errorf("%d workers: %d goroutines; want %d", tt.workers, got, tt.want)
		}
		if got := newPool(q).workers; got != tt.want {
			t.Errorf("%d workers: a pool of %d; want %d", tt.workers, got, tt.want)
		}
	}
}

// TestAssignWorkers compares Assign with several workers against one, finished
// and stopped, on problems large enough that subtrees change hands many times.
func TestAssignWorkers(t *testing.T) {
	before := runtime.NumGoroutine()
	for _, in := range instances(8, 9) {
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatal(err)
		}
		q.searched = true // Leave more to the exact search.
		one := q.Copy()
		if _, err := one.Assign(context.Background()); err != nil {
			t.Fatal(err)
		}
		for _, workers := range []int{2, 3, 8} {
			for _, checks := range []int{0, 1, 5, 30, 200, 1 << 30} {
				c := q.Copy()
				c.SetWorkers(workers)
				p, err := c.Assign(newStopAfter(checks))
				if err != nil && err != errStop {
					t.Fatal(err)
				}
				if c.evaluate(p) != c.Cost() || c.Cost() < one.Cost() || c.Bound() > one.Cost() {
					t.Fatalf("%s, %d workers, %d checks: %v costs %d; cost %d, bound %d; the optimum is %d",
						in.name, workers, checks, p, c.evaluate(p), c.Cost(), c.Bound(), one.Cost())
				}
				if err == nil && (c.Cost() != one.Cost() || !c.Optimal()) {
					t.Fatalf("%s, %d workers: cost %d, bound %d; want %d", in.name, workers, c.Cost(), c.Bound(), one.Cost())
				}
			}
		}
	}
	checkGoroutines(t, before)
}

// TestStoppedBound checks that a stopped search's bound covers the subtrees that
// were waiting for a worker.
func TestStoppedBound(t *testing.T) {
	in := instances(6)[0]
	q, err := New(in.a, in.b, in.c)
	if err != nil {
		t.Fatal(err)
	}
	p := newPool(q)
	for _, bound := range []int64{q.bound + 7, q.bound + 3, q.bound + 5} {
		p.tasks = append(p.tasks, task[int64]{i: -1, bound: bound})
	}
	if open, err := p.run(newStopAfter(0)); err != errStop || open != q.bound {
		t.Errorf("open %d, %v; want the root's bound, %d", open, err, q.bound)
	}

	// Leave out the root, which the first worker takes.
	p = newPool(q)
	p.tasks = []task[int64]{{i: -1, bound: q.bound + 7}, {i: -1, bound: q.bound + 3}, {i: -1, bound: q.bound + 5}}
	if open, err := p.run(newStopAfter(0)); err != errStop || open != q.bound+3 {
		t.Errorf("open %d, %v; want the smallest bound waiting, %d", open, err, q.bound+3)
	}
}

// failOnce is a context whose Err fails on the nth check only, as an overflow in
// one worker would.
type failOnce struct{ *stopAfter }

func (c failOnce) Err() error {
	if c.n.Add(-1) == 0 {
		return errStop
	}
	return nil
}

// TestOneWorkerFails checks that when one worker fails, the others stop too, and
// Assign returns that worker's error and a valid bound.
func TestOneWorkerFails(t *testing.T) {
	in := instances(9)[0]
	q, err := New(in.a, in.b, in.c)
	if err != nil {
		t.Fatal(err)
	}
	q.searched = true
	one := q.Copy()
	if _, err := one.Assign(context.Background()); err != nil {
		t.Fatal(err)
	}
	q.SetWorkers(4)
	for n := 1; n < 100; n += 7 {
		c := q.Copy()
		if _, err := c.Assign(failOnce{newStopAfter(n)}); err != errStop {
			t.Fatalf("failing check %d: got %v; want %v", n, err, errStop)
		}
		if c.Bound() > one.Cost() || c.Cost() < one.Cost() {
			t.Errorf("failing check %d: cost %d, bound %d; the optimum is %d", n, c.Cost(), c.Bound(), one.Cost())
		}
	}
}

// TestSameTree checks that workers divide the tree without searching any of it
// twice. If the search starts with an optimal solution, then the tree doesn't
// depend on the order in which it is searched.
func TestSameTree(t *testing.T) {
	const many = 1 << 40
	for _, in := range instances(8, 9) {
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatal(err)
		}
		solved := q.Copy()
		if _, err := solved.Assign(context.Background()); err != nil {
			t.Fatal(err)
		}
		q.best, q.cost, q.searched = solved.best, solved.cost, true

		nodes := func(workers int) int64 {
			c, ctx := q.Copy(), newStopAfter(many)
			c.SetWorkers(workers)
			if _, err := c.Assign(ctx); err != nil {
				t.Fatal(err)
			}
			return many - ctx.n.Load()
		}
		want := nodes(1)
		for _, workers := range []int{2, 3, 8} {
			if got := nodes(workers); got != want {
				t.Errorf("%s: %d workers searched %d nodes; want %d", in.name, workers, got, want)
			}
		}
	}
}

func TestPool(t *testing.T) {
	in := instances(6)[0]
	q, err := New(in.a, in.b, in.c)
	if err != nil {
		t.Fatal(err)
	}
	q.SetWorkers(2)
	p := newPool(q)

	// Only a better solution replaces the best one.
	cost, phi := q.cost, []int{5, 4, 3, 2, 1, 0}
	p.improve(phi, cost)
	p.improve(phi, cost+1)
	if q.cost != cost || p.best() != cost || slices.Equal(q.best, phi) {
		t.Errorf("a solution that is no better replaced the best")
	}
	p.improve(phi, cost-1)
	if q.cost != cost-1 || p.best() != cost-1 || !slices.Equal(q.best, phi) {
		t.Errorf("a better solution didn't replace the best")
	}

	// One worker takes the root, and the other waits until there is more.
	if _, ok := p.take(); !ok || !p.hungry() {
		t.Fatalf("take returned %v, and hungry is %v; want true, true", ok, p.hungry())
	}
	got := make(chan task[int64])
	go func() {
		x, _ := p.take()
		got <- x
	}()
	time.Sleep(10 * time.Millisecond) // Most likely, it waits by now.
	p.put([]task[int64]{{i: 3, j: 2, bound: q.bound}})
	select {
	case x := <-got:
		if x.i != 3 || x.j != 2 || p.hungry() {
			t.Errorf("took %+v, and hungry is %v", x, p.hungry())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("put didn't wake the waiting worker")
	}
}

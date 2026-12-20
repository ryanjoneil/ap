package qap

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/intmath"
)

// SetWorkers sets how many goroutines Assign and Search may use at once. The
// default is 1. If n < 1, it is the number that Go runs at once,
// runtime.GOMAXPROCS(0).
//
// The result of Search doesn't depend on the number of workers. Nor does the cost
// that Assign proves optimal, but with more than one worker, Assign may return a
// different optimal permutation each time.
//
// Neither runs more goroutines at once than Go does, runtime.GOMAXPROCS(0), however
// large n is.
func (q *QAP[T]) SetWorkers(n int) {
	if n < 1 {
		n = runtime.GOMAXPROCS(0)
	}
	q.workers = n
}

// goroutines returns how many goroutines Assign and Search may run at once: the
// number of workers, but no more than Go runs at once. Each takes O(n²) memory
// and more would add none of the speed, so a huge n can't use up the memory.
func (q *QAP[T]) goroutines() int {
	return min(q.workers, runtime.GOMAXPROCS(0))
}

// searchAll runs one tabu search per seed and keeps the best solution. This is
// the second of the two parallel versions of the method that the book (§8.2.5)
// attributes to Taillard [661]: independent runs from different starts.
//
// Every search starts from what q knows now and doesn't see what the others
// find. The cheapest solution wins, and the earliest seed if several find it. So
// the result doesn't depend on the number of workers or on timing.
func (q *QAP[T]) searchAll(ctx context.Context, iterations int, seeds []uint64) {
	start := q.Copy()
	var (
		mu    sync.Mutex // Guards q and the variables below.
		next  int        // Index of the next seed to run.
		found = -1       // Index of the seed that found q's solution, or -1.
	)
	work := func() {
		for {
			// If q's solution is optimal, then it came from an earlier seed
			// than next, so neither that nor a later one can win.
			mu.Lock()
			i, done := next, next == len(seeds) || q.Optimal()
			if !done {
				next++
			}
			mu.Unlock()
			if done {
				return
			}

			c := start.Copy()
			c.search(ctx, iterations, seeds[i])

			mu.Lock()
			if c.cost < q.cost || c.cost == q.cost && i < found {
				q.cost, found = c.cost, i
				copy(q.best, c.best)
			}
			q.searched = q.searched || c.searched
			mu.Unlock()
		}
	}

	var wg sync.WaitGroup
	for range min(q.goroutines(), len(seeds)) - 1 {
		wg.Go(work)
	}
	work()
	wg.Wait()
}

// minHandOver is the fewest unplaced facilities that a node can have for a search
// to hand over its children. Below that, searching them takes less time than
// handing them over is worth.
const minHandOver = 6

// errStopped ends the other searches of a pool once one has failed.
var errStopped = errors.New("qap: stopped")

// task is a subtree of the branch-and-bound: the placements phi, which other
// tasks may share, and that of facility i at location j, unless i < 0. Every
// solution in it costs at least bound.
type task[T ap.Integer] struct {
	phi   []int
	i, j  int
	bound T
}

// pool shares one branch-and-bound between workers. Each searches subtrees depth
// first. When there are idle workers, the others hand over subtrees that they
// haven't started. This is our design; the book (§8.1.4) describes a master that
// hands every node to a worker, for nodes that take far longer than ours.
type pool[T ap.Integer] struct {
	q       *QAP[T]
	workers int

	cost    atomic.Int64 // q.cost, to read without mu.
	wanted  atomic.Int64 // idle - len(tasks), to read without mu.
	stopped atomic.Bool  // Whether err is set, to read without mu.

	mu    sync.Mutex // Guards q's solution, the variables below, and writes to those above.
	wake  *sync.Cond // Signals a change to tasks, or the end.
	tasks []task[T]  // Subtrees that no worker has started.
	idle  int        // How many workers have no subtree.
	err   error      // First error of any worker.
	open  T          // Smallest bound of a subtree left unfinished when stopped.
}

// newPool returns a pool with q's number of goroutines as workers and one task, the
// whole tree.
func newPool[T ap.Integer](q *QAP[T]) *pool[T] {
	workers := q.goroutines()
	p := &pool[T]{
		q:       q,
		workers: workers,
		tasks:   []task[T]{{i: -1, bound: q.bound}},
		idle:    workers,
		open:    intmath.MaxOf[T](),
	}
	p.wake = sync.NewCond(&p.mu)
	p.cost.Store(int64(q.cost))
	p.changed()
	return p
}

// run searches the pool's tasks, improving q's solution. If it returns a nil
// error, that solution is optimal. Otherwise the search stopped early, and no
// solution costs less than the smaller of open and q's cost.
func (p *pool[T]) run(ctx context.Context) (open T, err error) {
	var wg sync.WaitGroup
	for range p.workers - 1 {
		wg.Go(func() { p.work(ctx) })
	}
	p.work(ctx)
	wg.Wait()

	for _, t := range p.tasks {
		p.open = min(p.open, t.bound)
	}
	return p.open, p.err
}

// work searches subtrees until none are left or some worker fails.
func (p *pool[T]) work(ctx context.Context) {
	s := newSearch(p.q)
	s.pool = p
	for {
		t, ok := p.take()
		if !ok {
			return
		}
		err := s.subtree(ctx, t)

		p.mu.Lock()
		p.idle++
		p.changed()
		if err != nil {
			p.open = min(p.open, s.open)
			if p.err == nil {
				p.err = err
				p.stopped.Store(true)
			}
			p.wake.Broadcast()
		}
		p.mu.Unlock()
	}
}

// take returns a subtree to search, waiting for one if needed. It returns false
// if the search is over.
func (p *pool[T]) take() (task[T], bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		switch {
		case p.err != nil:
			return task[T]{}, false
		case len(p.tasks) > 0:
			// The first is the oldest, and often the largest.
			t := p.tasks[0]
			p.tasks = slices.Delete(p.tasks, 0, 1)
			if t.bound > p.best()-p.q.step {
				p.changed()
				continue // The cost has improved since it was handed over.
			}
			p.idle--
			p.changed()
			return t, true
		case p.idle == p.workers:
			p.wake.Broadcast()
			return task[T]{}, false
		}
		p.wake.Wait()
	}
}

// put adds subtrees for other workers to search.
func (p *pool[T]) put(tasks []task[T]) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tasks = append(p.tasks, tasks...)
	p.changed()
	p.wake.Broadcast()
}

// changed updates wanted. The caller must hold mu, unless no worker has started.
func (p *pool[T]) changed() { p.wanted.Store(int64(p.idle - len(p.tasks))) }

// hungry returns whether some worker has nothing to do.
func (p *pool[T]) hungry() bool { return p.wanted.Load() > 0 }

// best returns the cost of the best solution found so far.
func (p *pool[T]) best() T { return T(p.cost.Load()) }

// improve saves a solution, unless another worker has found one as good.
func (p *pool[T]) improve(phi ap.Permutation, cost T) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if cost < p.q.cost {
		p.q.cost = cost
		copy(p.q.best, phi)
		p.cost.Store(int64(cost))
	}
}

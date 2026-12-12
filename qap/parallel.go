package qap

import (
	"context"
	"runtime"
	"sync"
)

// SetWorkers sets how many goroutines Search may use at once. The default is 1.
// If n < 1, it is the number that Go runs at once, runtime.GOMAXPROCS(0).
func (q *QAP[T]) SetWorkers(n int) {
	if n < 1 {
		n = runtime.GOMAXPROCS(0)
	}
	q.workers = n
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
	for range min(q.workers, len(seeds)) - 1 {
		wg.Go(work)
	}
	work()
	wg.Wait()
}

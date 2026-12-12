package klsap

import (
	"runtime"
	"sync"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/lsap"
)

// SetWorkers sets how many subproblems Next may solve at once, each in its own
// goroutine. The default is 1. If n < 1, it is the number of goroutines that Go
// runs at once, runtime.GOMAXPROCS(0).
//
// The ranking is the same for any number of workers. Next leaves no goroutine
// running when it returns.
func (a *KLSAP[T]) SetWorkers(n int) {
	if n < 1 {
		n = runtime.GOMAXPROCS(0)
	}
	a.workers = n
}

// job is a child for a worker to solve. done is closed once nd and err are set.
type job[T ap.Integer] struct {
	child *lsap.LSAP[T]
	h     int // Position in free of the row whose edge the child forbids.
	done  chan struct{}
	nd    *node[T]
	err   error
}

// splitParallel is split with several workers. The caller's goroutine creates the
// children and offers them to the queue, both in the same order as split, so the
// ranking is the same. It creates at most two children per worker ahead of the
// next one to offer, which bounds the memory they take.
func (a *KLSAP[T]) splitParallel(nd *node[T], workers int) error {
	ahead := 2 * workers
	jobs := make(chan *job[T], ahead) // Never full, so sending doesn't block.
	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(jobs)
	for range workers {
		wg.Go(func() {
			for j := range jobs {
				j.nd, j.err = nd.solve(j.child, j.h)
				close(j.done)
			}
		})
	}

	var created []*job[T] // Not yet offered, in order.
	next := func() error {
		j := created[0]
		created = created[1:]
		<-j.done
		if j.err != nil {
			return j.err
		}
		if j.nd != nil {
			a.offer(j.nd)
		}
		return nil
	}
	w := nd.a
	for h, i := range nd.free[:len(nd.free)-1] {
		if len(created) == ahead {
			if err := next(); err != nil {
				return err
			}
		}
		j := &job[T]{child: w.Copy(), h: h, done: make(chan struct{})}
		created = append(created, j)
		jobs <- j
		w.Fix(i, nd.p[i], true)
	}
	for len(created) > 0 {
		if err := next(); err != nil {
			return err
		}
	}
	return nil
}

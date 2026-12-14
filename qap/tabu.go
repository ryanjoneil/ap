package qap

import (
	"context"
	"math/rand/v2"
	"slices"

	"github.com/ryanjoneil/ap"
)

// Search looks for a good permutation with one tabu search per seed, and returns
// the best permutation found so far by any call to Search or Assign. Each search
// runs for the given number of iterations, which take O(n²) time each. Search
// proves nothing, so it leaves Bound as it is.
//
// Each search starts from a random permutation drawn from its seed, so different
// seeds explore differently. They run in parallel if SetWorkers allows it. The
// same calls give the same results, for any number of workers. Search stops early
// if the best permutation is proven optimal.
func (q *QAP[T]) Search(iterations int, seeds ...uint64) ap.Permutation {
	q.searchAll(context.Background(), iterations, seeds)
	return slices.Clone(q.best)
}

// search runs one tabu search, stopping early if ctx ends.
func (q *QAP[T]) search(ctx context.Context, iterations int, seed uint64) {
	if iterations <= 0 {
		return
	}
	s := newTabu(q, rand.New(rand.NewPCG(seed, 0)))
	for range iterations {
		if ctx.Err() != nil || q.Optimal() {
			return
		}
		s.step()
	}
	q.searched = true
}

// tabu is a robust tabu search (Taillard [661]; book §8.2.5). Each iteration
// makes the best allowed swap of two facilities' locations, even if it makes the
// solution worse. To keep the search from going back, a facility may not return
// to a location it just left for a random number of iterations.
//
// The rules and parameters are Taillard's, checked against his paper, except
// where a comment says otherwise. Where the paper leaves a choice to the user,
// they are as G. Paul restates them (see the package documentation).
type tabu[T ap.Integer] struct {
	q    *QAP[T]
	rng  *rand.Rand
	phi  ap.Permutation
	cost T // Cost of phi.

	// delta[u*n+v], for u < v, is the change in cost from swapping the
	// locations of u and v.
	delta []T

	// eligible[i*n+j] is the last iteration in which facility i may not move to
	// location j. A swap is forbidden if both of its placements are.
	eligible  []int
	iteration int

	// A swap whose placements have both been eligible for more than aspiration
	// iterations is preferred, which drives the search to new solutions.
	// It is 2n², as Paul gives it, which also did as well as other multiples of
	// n² from 1 to 10 on QAPLIB instances. Taillard (§3.3 and Table 3) instead
	// tunes it for each instance: not used on regular ones, 400 for Elshafei's,
	// and 3,000 to 10,000 for big ones. He also counts from a placement's last
	// use, where we count from when it stops being forbidden, about n
	// iterations later.
	aspiration int

	fromA, toA, fromB, toB []T // Scratch space for update.
}

func newTabu[T ap.Integer](q *QAP[T], rng *rand.Rand) *tabu[T] {
	n := q.n
	s := &tabu[T]{
		q:          q,
		rng:        rng,
		phi:        rng.Perm(n),
		delta:      make([]T, n*n),
		eligible:   make([]int, n*n),
		aspiration: 2 * n * n,
		fromA:      make([]T, n),
		toA:        make([]T, n),
		fromB:      make([]T, n),
		toB:        make([]T, n),
	}
	s.cost = q.evaluate(s.phi)
	s.record()
	for u := range n {
		for v := u + 1; v < n; v++ {
			s.delta[u*n+v] = s.swapCost(u, v)
		}
	}
	return s
}

// step runs one iteration.
func (s *tabu[T]) step() {
	s.iteration++
	r, t := s.choose()
	if r < 0 {
		return // Every swap is forbidden. Later iterations allow some.
	}
	n := s.q.n
	s.eligible[r*n+s.phi[r]] = s.iteration + s.tenure()
	s.eligible[t*n+s.phi[t]] = s.iteration + s.tenure()
	s.cost += s.delta[r*n+t]
	s.phi[r], s.phi[t] = s.phi[t], s.phi[r]
	s.record()
	s.update(r, t)
}

// tenure returns how long to forbid a placement: a random number of iterations
// from ⌊0.9n⌋ to ⌈1.1n⌉, as in Taillard (§3.4). He draws one list size for all
// placements and draws again about every 2⌈1.1n⌉ iterations. Drawing it anew
// for every placement is our choice.
func (s *tabu[T]) tenure() int {
	lo, hi := 9*s.q.n/10, (11*s.q.n+9)/10
	return lo + s.rng.IntN(hi-lo+1)
}

// choose returns the facilities to swap, or -1, -1 if every swap is forbidden.
// In order of preference, it takes the cheapest swap that
//
//  1. leads to a solution better than any found so far, forbidden or not;
//  2. has placements both unused for more than aspiration iterations;
//  3. isn't forbidden.
func (s *tabu[T]) choose() (int, int) {
	n := s.q.n
	const none = 4
	r, t, rank := -1, -1, none
	var best T
	for u := range n {
		row, j := s.eligible[u*n:(u+1)*n], s.phi[u]
		for v := u + 1; v < n; v++ {
			d := s.delta[u*n+v]
			if rank == 1 && d >= best {
				continue
			}
			x, y := row[s.phi[v]], s.eligible[v*n+j]
			k := none
			switch {
			case s.cost+d < s.q.cost:
				k = 1
			case s.iteration-s.aspiration > max(x, y):
				k = 2
			case s.iteration > min(x, y):
				k = 3
			}
			if k < rank || k == rank && k < none && d < best {
				r, t, rank, best = u, v, k, d
			}
		}
	}
	return r, t
}

// record saves the current solution if it is the best so far.
func (s *tabu[T]) record() {
	if s.cost < s.q.cost {
		s.q.cost = s.cost
		copy(s.q.best, s.phi)
	}
}

// swapCost returns the change in cost from swapping the locations of r and t, in
// O(n) time. This is book equation 8.3 for matrices that needn't be symmetric,
// plus the linear costs.
//
// Intermediate results may overflow T, but the result doesn't, since it is the
// difference of two costs. As Go's integers wrap, it is still exact. The same
// holds for update.
func (s *tabu[T]) swapCost(r, t int) T {
	n, a, b, c := s.q.n, s.q.a, s.q.b, s.q.c
	x, y := s.phi[r], s.phi[t]
	d := c[r*n+y] + c[t*n+x] - c[r*n+x] - c[t*n+y]
	d += (a[r*n+r] - a[t*n+t]) * (b[y*n+y] - b[x*n+x])
	d += (a[r*n+t] - a[t*n+r]) * (b[y*n+x] - b[x*n+y])
	for k, z := range s.phi {
		if k != r && k != t {
			d += (a[r*n+k] - a[t*n+k]) * (b[y*n+z] - b[x*n+z])
			d += (a[k*n+r] - a[k*n+t]) * (b[z*n+y] - b[z*n+x])
		}
	}
	return d
}

// update brings delta up to date after swapping the locations of r and t. Swaps
// of two other facilities take O(1) time each, by the observation of Frieze,
// Yadegar, El-Horbaty and Parkinson [300] (book equation 8.4), here for matrices
// that needn't be symmetric.
func (s *tabu[T]) update(r, t int) {
	n, a, b := s.q.n, s.q.a, s.q.b
	x, y := s.phi[r], s.phi[t]
	for k, z := range s.phi {
		s.fromA[k] = a[r*n+k] - a[t*n+k]
		s.toA[k] = a[k*n+r] - a[k*n+t]
		s.fromB[k] = b[y*n+z] - b[x*n+z]
		s.toB[k] = b[z*n+y] - b[z*n+x]
	}
	for u := range n {
		if u == r || u == t {
			for v := u + 1; v < n; v++ {
				s.delta[u*n+v] = s.swapCost(u, v)
			}
			continue
		}
		fromA, toA, fromB, toB := s.fromA[u], s.toA[u], s.fromB[u], s.toB[u]
		for v := u + 1; v < n; v++ {
			if v == r || v == t {
				s.delta[u*n+v] = s.swapCost(u, v)
				continue
			}
			s.delta[u*n+v] += (fromA-s.fromA[v])*(fromB-s.fromB[v]) +
				(toA-s.toA[v])*(toB-s.toB[v])
		}
	}
}

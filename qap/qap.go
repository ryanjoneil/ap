package qap

import (
	"context"
	"errors"
	"fmt"
	"math/bits"
	"slices"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/intmath"
)

// QAP is a quadratic assignment problem solver. Create one with [New].
//
// A QAP always holds a solution, the best found so far, and a lower bound on
// the optimal cost. Both only ever improve.
//
// A QAP is not safe for concurrent use. Give each goroutine its own Copy, or let
// Assign and Search use several goroutines themselves; see SetWorkers.
type QAP[T ap.Integer] struct {
	n       int
	a, b, c []T // Row by row; never modified, so copies share them.
	step    T   // Costs of any two solutions differ by a multiple of step.

	best  ap.Permutation
	cost  T // Cost of best.
	bound T // Lower bound on the optimal cost.

	searched bool // Whether a tabu search has finished.
	workers  int  // How many goroutines to use.
}

// New returns a solver for the problem of minimizing
//
//	∑_i ∑_k a[i][k] * b[φ(i)][φ(k)] + ∑_i c[i][φ(i)]
//
// over the permutations φ. A nil c means that there are no linear costs. New
// copies its arguments and never modifies them.
//
// New returns an error if a is empty, if the matrices aren't square and of the
// same size n, or if solving might overflow T. The last requires that
//
//	4n · (2n·maxA·maxB + maxC)
//
// is at most the largest value of T, where maxA, maxB and maxC are the largest
// magnitudes in a, b and c.
func New[T ap.Integer](a, b, c [][]T) (*QAP[T], error) {
	n := len(a)
	if n == 0 {
		return nil, errors.New("qap: empty matrix")
	}
	q := &QAP[T]{n: n, step: 1, workers: 1}
	var err error
	if q.a, err = flatten("a", a, n); err != nil {
		return nil, err
	}
	if q.b, err = flatten("b", b, n); err != nil {
		return nil, err
	}
	if c == nil {
		q.c = make([]T, n*n)
	} else if q.c, err = flatten("c", c, n); err != nil {
		return nil, err
	}

	entry, ok := maxEntry(n, magnitude(q.a), magnitude(q.b), magnitude(q.c))
	if !ok || entry > uint64(intmath.MaxOf[T]())/4/uint64(n) {
		return nil, fmt.Errorf("qap: costs are too large for %T with n = %d", T(0), n)
	}
	if q.even() {
		q.step = 2
	}

	q.best = make(ap.Permutation, n)
	for i := range q.best {
		q.best[i] = i
	}
	q.cost = q.evaluate(q.best)

	// No solution costs less than -n·entry, or than 0 if nothing is negative.
	negative := func(x T) bool { return x < 0 }
	if slices.ContainsFunc(q.a, negative) || slices.ContainsFunc(q.b, negative) || slices.ContainsFunc(q.c, negative) {
		q.bound = -T(entry) * T(n)
	}
	return q, nil
}

// Assign searches for an optimal permutation φ, where φ[i] is the column, or
// location, assigned to row, or facility, i. It can take very long, so it
// checks ctx throughout. If ctx ends first, Assign returns the best permutation
// found and ctx's error, and Cost and Bound bracket the optimal cost. A later
// call searches from the start again, but benefits from the solution found.
//
// Assign starts with a short tabu search, unless Search has been called, so that
// it has a good solution even if it is stopped early.
//
// Assign returns a nil permutation and [ap.ErrOverflow] in the unlikely case
// that a problem accepted by New still overflows T. Cost and Bound stay valid.
func (q *QAP[T]) Assign(ctx context.Context) (ap.Permutation, error) {
	if !q.searched {
		// Few iterations, so that they take little time next to the exact
		// search.
		q.search(ctx, 100*q.n, 0)
	}
	if !q.Optimal() {
		open, err := newPool(q).run(ctx)
		q.bound = max(q.bound, min(open, q.cost))
		if errors.Is(err, ap.ErrOverflow) {
			return nil, err
		}
		if err != nil {
			return slices.Clone(q.best), err
		}
	}
	return slices.Clone(q.best), nil
}

// Cost returns the cost of the best permutation found so far. Before any call
// to Search or Assign, that is the identity permutation.
func (q *QAP[T]) Cost() T { return q.cost }

// Bound returns a lower bound on the optimal cost. It is weak before any call
// to Assign, and equals Cost once Assign has returned without an error.
func (q *QAP[T]) Bound() T { return q.bound }

// Optimal returns whether the best permutation found so far is proven optimal.
func (q *QAP[T]) Optimal() bool { return q.bound == q.cost }

// Copy returns an independent solver for the same problem, with the same best
// permutation, bound and number of workers.
func (q *QAP[T]) Copy() *QAP[T] {
	c := *q
	c.best = slices.Clone(q.best)
	return &c
}

// evaluate returns the cost of p.
func (q *QAP[T]) evaluate(p ap.Permutation) T {
	n := q.n
	var z T
	for i, j := range p {
		a, b := q.a[i*n:(i+1)*n], q.b[j*n:(j+1)*n]
		z += q.c[i*n+j]
		for k, l := range p {
			z += a[k] * b[l]
		}
	}
	return z
}

// even returns whether every solution has an even cost. That holds if a and b
// are symmetric, so that off-diagonal terms come in equal pairs, the diagonal
// terms vanish, and every linear cost is even.
func (q *QAP[T]) even() bool {
	n := q.n
	diagA, diagB := false, false
	for i := range n {
		diagA = diagA || q.a[i*n+i] != 0
		diagB = diagB || q.b[i*n+i] != 0
		for k := range i {
			if q.a[i*n+k] != q.a[k*n+i] || q.b[i*n+k] != q.b[k*n+i] {
				return false
			}
		}
	}
	odd := func(x T) bool { return x%2 != 0 }
	return (!diagA || !diagB) && !slices.ContainsFunc(q.c, odd)
}

// flatten copies the n×n matrix m into one slice, row by row.
func flatten[T ap.Integer](name string, m [][]T, n int) ([]T, error) {
	if len(m) != n {
		return nil, fmt.Errorf("qap: %s has %d rows; want %d", name, len(m), n)
	}
	out := make([]T, 0, n*n)
	for i, row := range m {
		if len(row) != n {
			return nil, fmt.Errorf("qap: row %d of %s has %d entries; want %d", i, name, len(row), n)
		}
		out = append(out, row...)
	}
	return out, nil
}

// magnitude returns the largest |x| in xs, correct even for the smallest T.
func magnitude[T ap.Integer](xs []T) uint64 {
	var m uint64
	for _, x := range xs {
		if x < 0 {
			m = max(m, -uint64(int64(x)))
		} else {
			m = max(m, uint64(x))
		}
	}
	return m
}

// maxEntry returns 2n·a·b + c, which bounds the magnitude of every entry of
// the linear assignment problems that bound the QAP, and false if it overflows.
// Placing facility i at location j costs at most c, plus a·b for the diagonal
// term and for each of at most 2(n-1) products with other facilities.
//
// The cost of any partial or complete solution is then at most n times as much.
// New keeps 4n times as much within T. That leaves room for the difference of
// two costs, and for lsap.New, which needs room for its cost of a forbidden
// edge, at most (2n+1)·maxEntry + 1.
func maxEntry(n int, a, b, c uint64) (uint64, bool) {
	hi1, ab := bits.Mul64(a, b)
	hi2, quadratic := bits.Mul64(ab, 2*uint64(n))
	sum, carry := bits.Add64(quadratic, c, 0)
	return sum, hi1 == 0 && hi2 == 0 && carry == 0
}

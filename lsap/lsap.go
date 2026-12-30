package lsap

import (
	"errors"
	"fmt"
	"math"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/graph"
	"github.com/ryanjoneil/ap/internal/intmath"
)

// LSAP is a linear sum assignment problem solver. Create one with [New] for a
// complete cost matrix, or with [NewSparse] or [NewSparseRect] for a sparse
// edge list. A problem may be rectangular, n×m: then the solver assigns
// min(n, m) pairs, and Match reports them. SetCardinality asks for fewer.
//
// One can fix edges, forbidding or requiring them with Fix, before or after
// solving with Assign or Match. After a solve, the next one re-optimizes
// incrementally from the current solution. Copy duplicates a solver,
// including its current solution, for use in tree search.
//
// The results reported by Cost, DualPrices and ReducedCost are meaningful
// only after a successful solve. They are undefined before any solve, and
// after a solve that returns an error. After a solve returns
// [ap.ErrOverflow], the solver can't solve again, and neither can copies made
// from it afterwards; see Assign.
//
// An LSAP is not safe for concurrent use, with one exception: several
// goroutines may call Copy on the same solver at once, so that a solved parent
// can seed parallel work. No other method may run concurrently with any
// method, including Copy, on the same solver.
type LSAP[T ap.Integer] struct {
	k          kernel[T]
	nU, nV     int  // Rows and columns of the caller's problem
	card       int  // Number of pairs requested
	transposed bool // True if the kernel's rows are the caller's columns
}

// kernel is a solver implementation behind an LSAP. Its rows are the side
// that must be fully assigned, and every index it takes or returns is a
// kernel index: LSAP maps them to and from the caller's.
type kernel[T ap.Integer] interface {
	// assign solves, and returns a fresh slice with the column assigned to
	// each kernel row.
	assign() ([]int, error)
	cost() T
	// dualPrices returns fresh slices of the row and column prices, and W.
	dualPrices() (u, v []T, w T)
	reducedCost(i, j int) (T, bool)
	fix(i, j int, value bool)
	copy() kernel[T]
	// original returns the caller's problem in kernel orientation, without
	// fixes. It may share memory with the kernel, so the caller must not
	// modify it.
	original() problem[T]
}

// problem is a kernel's costs, as dense, a rows×cols matrix, or as edges, a
// sparse edge list. Exactly one of dense and edges is set, though edges may
// be empty.
type problem[T ap.Integer] struct {
	rows, cols int
	dense      [][]T
	edges      []ap.Edge[T]
}

// minCost returns the smallest cost, and false if there is none.
func (p problem[T]) minCost() (T, bool) {
	var minC T
	found := false
	for _, row := range p.dense {
		for _, cij := range row {
			if !found || cij < minC {
				minC, found = cij, true
			}
		}
	}
	for _, e := range p.edges {
		if !found || e.Cost < minC {
			minC, found = e.Cost, true
		}
	}
	return minC, found
}

// New returns a solver for the n×m cost matrix costs, where costs[u][v] is
// the cost of assigning u ∈ U to v ∈ V. New copies costs, so later changes to
// costs don't affect the solver, and the solver never modifies costs. A
// square matrix gives a solver for the assignment problem; a rectangular one
// gives a solver that assigns every element of the smaller side, s = min(n, m)
// pairs, at least cost.
//
// New returns an error if costs is empty, has no columns or is ragged, or if
// its costs are too wide for T. Forbidden edges are given the cost
//
//	M = s·(maxC − minC) + maxC + 1
//
// where minC and maxC are the smallest and largest costs. New requires that
// no cost is the smallest value of T, and that M is less than the largest
// value of T. For example, with T = int32 and a 1000×1000 matrix, costs in
// [0, 2145338] are accepted but costs in [0, 2145339] are not, since
// 1001·2145339 + 1 > 2³¹−1.
//
// Passing New doesn't mean that solving fits in T. Assign and Match return
// [ap.ErrOverflow] if it would overflow T. That happens most often for costs
// above about a third of the largest value of T, or once forbidden edges bring
// M into the costs, but the dual prices can exceed the costs, so it can
// happen for smaller costs too. Use a wider T in that case. To keep a solver
// to fall back on, call Copy before solving or Fix.
func New[T ap.Integer](costs [][]T) (*LSAP[T], error) {
	a := new(LSAP[T])
	if err := a.Reset(costs); err != nil {
		return nil, err
	}
	return a, nil
}

// Reset replaces the problem with the cost matrix costs, as if the solver
// had just been returned by New(costs): fixes, the current solution and any
// overflow are gone. It returns an error for the same costs as [New], and then
// leaves the solver as it was.
//
// Reset reuses the solver's memory where it can, so solving many small problems
// with one solver is faster than calling New for each. A solver created with
// [NewSparse] or [NewSparseRect] becomes a dense one. Copies made earlier are
// unaffected.
func (a *LSAP[T]) Reset(costs [][]T) error {
	if len(costs) == 0 || len(costs[0]) == 0 {
		return errors.New("lsap: empty cost matrix")
	}
	nU, nV := len(costs), len(costs[0])
	for u, row := range costs {
		if len(row) != nV {
			return fmt.Errorf(
				"lsap: cost matrix is ragged: row %d has %d costs; want %d",
				u, len(row), nV,
			)
		}
	}

	// The kernel's rows are the smaller side, which is fully assigned.
	transposed := nU > nV
	d, ok := a.k.(*dense[T])
	if !ok {
		d = new(dense[T])
	}
	if err := d.reset(costs, transposed, 0); err != nil {
		return err
	}
	*a = LSAP[T]{k: d, nU: nU, nV: nV, card: min(nU, nV), transposed: transposed}
	return nil
}

// NewSparse returns a solver for the n×n assignment problem whose allowed
// edges are given by edges, where an edge {U: u, V: v, Cost: c} allows
// assigning u ∈ U to v ∈ V at cost c. Pairs not in edges are forbidden, so
// Assign returns [ap.ErrInfeasible] if the edges admit no perfect assignment.
// NewSparse copies edges, so later changes to edges don't affect the solver,
// and the solver never modifies edges. The order of edges does not matter.
// For a rectangular problem, use [NewSparseRect].
//
// NewSparse returns an error if n < 1, if n > math.MaxInt32 (the search
// stores column indices as int32), if an edge is out of range or duplicated,
// or if a cost is the smallest or largest value of T.
//
// Passing NewSparse doesn't mean that solving fits in T. Assign returns
// [ap.ErrOverflow] if it would overflow T. That happens most often for costs
// above about a fifth of the largest value of T, but the dual prices can
// exceed the costs, so it can happen for smaller costs too. Use a wider T in
// that case. To keep a solver to fall back on, call Copy before Assign or
// Fix.
func NewSparse[T ap.Integer](n int, edges []ap.Edge[T]) (*LSAP[T], error) {
	s, err := newSparse(n, n, edges, 0)
	if err != nil {
		return nil, err
	}
	return &LSAP[T]{k: s, nU: n, nV: n, card: n}, nil
}

// NewSparseRect returns a solver for the nU×nV problem whose allowed edges are
// given by edges, as [NewSparse] does for a square one; NewSparse(n, edges) is
// NewSparseRect(n, n, edges). The solver assigns every element of the smaller
// side, s = min(nU, nV) pairs, at least cost, and Match reports them. An
// element of the larger side may have no edges, but Match returns
// [ap.ErrInfeasible] if the edges admit no assignment of s pairs.
//
// NewSparseRect returns an error if nU < 1 or nV < 1, if either is larger
// than math.MaxInt32, if an edge is out of range or duplicated, or if a cost
// is the smallest or largest value of T. For a square problem, the errors are
// NewSparse's.
func NewSparseRect[T ap.Integer](nU, nV int, edges []ap.Edge[T]) (*LSAP[T], error) {
	if nU == nV {
		return NewSparse(nU, edges)
	}
	for _, size := range []struct {
		name string
		n    int
	}{{"nu", nU}, {"nv", nV}} {
		if size.n < 1 {
			return nil, fmt.Errorf("lsap: %s = %d; want %s ≥ 1", size.name, size.n, size.name)
		}
		if size.n > math.MaxInt32 {
			return nil, fmt.Errorf("lsap: %s = %d is larger than the limit of %d", size.name, size.n, math.MaxInt32)
		}
	}

	// The kernel's rows are the smaller side, which is fully assigned. To
	// transpose, swap U and V in a copy of the edges, after checking their
	// range here, and swap a duplicate edge back, so that an error names the
	// caller's indices.
	transposed := nU > nV
	rows, cols := nU, nV
	if transposed {
		rows, cols = nV, nU
		swapped := make([]ap.Edge[T], len(edges))
		for i, e := range edges {
			if e.U < 0 || e.U >= nU || e.V < 0 || e.V >= nV {
				return nil, fmt.Errorf(
					"lsap: edge %d (%d, %d) out of range for nu = %d, nv = %d",
					i, e.U, e.V, nU, nV,
				)
			}
			swapped[i] = ap.Edge[T]{U: e.V, V: e.U, Cost: e.Cost}
		}
		edges = swapped
	}
	s, err := newSparse(rows, cols, edges, 0)
	if d := (*graph.DuplicateError)(nil); transposed && errors.As(err, &d) {
		return nil, fmt.Errorf("lsap: %w", &graph.DuplicateError{U: d.V, V: d.U})
	}
	if err != nil {
		return nil, err
	}
	return &LSAP[T]{k: s, nU: nU, nV: nV, card: rows, transposed: transposed}, nil
}

// SetCardinality asks for exactly k pairs. The default, and k < 1, mean
// min(nU, nV). Like Reset, it drops fixes and the current solution, since the
// solver rebuilds its kernel for the new k.
//
// SetCardinality returns an error, and leaves the solver as it was, if
// k > min(nU, nV), or if k < min(nU, nV) and minC − 1 is the smallest value
// of T, where minC is the smallest cost: for k < min(nU, nV) the solver gives
// its dummy elements the cost δ = min(0, minC − 1).
//
// For k < min(nU, nV), Match returns [ap.ErrInfeasible] if more than k edges
// are required, or if the allowed edges admit no k pairs. DualPrices then has
// a nonzero W in general.
func (a *LSAP[T]) SetCardinality(k int) error {
	s := min(a.nU, a.nV)
	if k < 1 {
		k = s
	}
	if k > s {
		return fmt.Errorf("lsap: cardinality %d is larger than min(%d, %d)", k, a.nU, a.nV)
	}

	// The kernel's rows are the smaller side for every k, so the orientation
	// doesn't change, and p, the problem in kernel orientation, needs no
	// transposing. For k < s the pool takes s − k of the rows (see dense).
	p := a.k.original()

	capacity := 0
	if k < s {
		if minC, ok := p.minCost(); ok && minC-1 == intmath.MinOf[T]() {
			return fmt.Errorf("lsap: cost %d is too small for %T with cardinality %d", minC, minC, k)
		}
		capacity = s - k
	}

	var next kernel[T]
	if p.dense == nil {
		sp, err := newSparse(p.rows, p.cols, p.edges, capacity)
		if err != nil {
			return err
		}
		next = sp
	} else {
		d := new(dense[T])
		if err := d.reset(p.dense, false, capacity); err != nil {
			return err
		}
		next = d
	}
	a.k, a.card = next, k
	return nil
}

// Assign returns an optimal assignment that contains every required edge. It
// is for square problems that assign every row: for any other problem it
// returns [ap.ErrInfeasible] without solving, and the caller uses [LSAP.Match].
// It returns ap.ErrInfeasible if the fixes conflict (see [LSAP.Fix]), or if
// forbidden edges, required edges, or edges missing from a sparse solver
// leave no feasible assignment. A forbidden or missing edge never appears in
// the returned assignment.
//
// Assign returns [ap.ErrOverflow] if solving would overflow T; see [New] and
// [NewSparse]. Once it does, every later call to Assign on the solver, or on
// a copy made from it afterwards, returns ap.ErrOverflow too, even after a
// conflicting Fix. If the fixes, or edges missing from a sparse solver, leave
// no feasible assignment, and proving that would overflow T, Assign may
// return ap.ErrOverflow instead of ap.ErrInfeasible.
func (a *LSAP[T]) Assign() (p ap.Permutation, err error) {
	// The named results keep Assign within Go's inlining budget.
	if a.nU != a.nV || a.card != a.nU {
		return nil, ap.ErrInfeasible
	}
	p, err = a.k.assign()
	return
}

// Match solves, and returns m with m[u] = the column assigned to row u, or −1
// if row u is unassigned. It works for every problem, and for a square one
// with the default cardinality it returns what Assign does. It returns
// [ap.ErrInfeasible] and [ap.ErrOverflow] as Assign does.
func (a *LSAP[T]) Match() ([]int, error) {
	f, err := a.k.assign()
	if err != nil || !a.transposed {
		return f, err
	}
	m := make([]int, a.nU)
	for u := range m {
		m[u] = -1
	}
	for v, u := range f {
		if u >= 0 {
			m[u] = v
		}
	}
	return m, nil
}

// Cost returns the total cost of the assignment returned by Assign or Match.
// It is meaningful only after a successful solve, and undefined before any
// solve or after a solve that returns an error.
func (a *LSAP[T]) Cost() T {
	return a.k.cost()
}

// DualPrices returns the dual prices associated with the assignment
// constraints of the U and V sets, which satisfy complementary slackness with
// the assignment returned by Assign or Match. In a rectangular problem the
// larger side's constraints are inequalities (≤ 1), so its prices are at most
// 0, and 0 on every unassigned element. With k < min(nU, nV) pairs (see
// SetCardinality), both sides' are, and W is the price of the constraint that
// there be k pairs, so that every edge has reduced cost c − U − V − W, and
// ∑U + ∑V + k·W is the cost; the sign rules there need not hold on a
// required edge's row and column, whose prices only make its reduced cost 0.
// The prices are meaningful only after a successful solve, and undefined
// before any solve or after a solve that returns an error. Edges that share a
// row or column with a required edge may have negative reduced cost, so the
// prices are dual feasible on the remaining edges only; ReducedCost reports
// those edges as unavailable.
func (a *LSAP[T]) DualPrices() ap.DualPrices[T] {
	u, v, w := a.k.dualPrices()
	if a.transposed {
		u, v = v, u
	}
	return ap.DualPrices[T]{U: u, V: v, W: w}
}

// ReducedCost returns the reduced cost of edge (u, v), and false if the edge
// is out of range, forbidden, missing from a sparse solver, or shares its row
// or column with a required edge other than itself. The reduced cost of a
// required edge is 0. The reduced cost of an edge outside the assignment is a
// lower bound on the additional cost of forcing that edge into the
// assignment. The reduced cost is meaningful only after a successful solve,
// and undefined before any solve or after a solve that returns an error. The
// ok result is always valid.
//
// For example, given some valid primal bound p, an edge (u,v) cannot be part
// of an assignment better than p if:
//
//	if rc, ok := a.ReducedCost(u, v); ok && a.Cost()+rc > p {
//	    a.Fix(u, v, false)
//	}
func (a *LSAP[T]) ReducedCost(u, v int) (rc T, ok bool) {
	// The named results keep ReducedCost within Go's inlining budget, which
	// matters to callers like qap that call it O(n²) times per solve.
	if a.transposed {
		u, v = v, u
	}
	rc, ok = a.k.reducedCost(u, v)
	return
}

// Fix forbids edge (u, v) in every later solve if value is false,
// and requires it if value is true. It is a no-op if the edge is out of range
// or already fixed to the same value, and Fix(u, v, false) is a no-op if the
// edge is missing from a sparse solver.
//
// Every other edge in the row or column of a required edge reads as
// forbidden: ReducedCost returns false for it, and it never appears in an
// assignment. Requiring an edge that is already assigned keeps the current
// solution, so the next solve doesn't re-solve. Otherwise Fix assigns u to
// v, unassigning u's old column and v's old row, and the next solve
// re-optimizes those, as it does after forbidding an assigned edge. Requiring
// an edge copies no cost rows and runs in O(n) time. It sets the dual price of
// row u, so, as with any other dual price, it can make a solve return
// [ap.ErrOverflow] if that price would leave the range in which solving is
// safe for T.
//
// Fixes that conflict make every later solve return
// [ap.ErrInfeasible]: requiring a forbidden or missing edge, fixing an edge
// both ways in either order, or requiring two edges that share a row or a
// column. There is no way to unfix an edge, so a caller that may need to back
// out should call Copy first.
//
// For a solver created with New, the initial optimization runs in O(n³) time,
// after which one can fix edges of the resulting assignment and re-solve in
// O(n²) time per unassigned row. For a solver created with NewSparse with m
// edges, these are O(n·m·log m) and O(m·log m) time. For an s×L or L×s
// rectangular solver, s ≤ L, they are O(s²·L) and O(s·L) if created with New,
// and O(s·m·log m) and O(m·log m) if created with NewSparseRect, except that a
// Fix that leaves an element of the larger side unassigned with a dual price
// other than 0 makes the next solve start again from scratch. Under
// SetCardinality(k) with k < min(nU, nV), a restart also happens when a
// required edge takes a row out of the pool while the pool's price is nonzero,
// and when a Fix frees any column whose price is nonzero, even in a square
// problem, which has no larger side.
func (a *LSAP[T]) Fix(u, v int, value bool) {
	if a.transposed {
		u, v = v, u
	}
	a.k.fix(u, v, value)
}

// Copy returns an independent solver with the same costs, fixes and current
// solution. Changes to either solver never affect the other.
//
// Copy may be called concurrently on the same solver from several
// goroutines. No other method may run concurrently with anything on that
// solver, including Copy.
func (a *LSAP[T]) Copy() *LSAP[T] {
	c := *a
	c.k = a.k.copy()
	return &c
}

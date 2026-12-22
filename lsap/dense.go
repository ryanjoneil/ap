package lsap

import (
	"fmt"
	"sync/atomic"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/intmath"
)

// dense is the kernel for a complete cost matrix. It is a port of the Fortran
// code APC of Carpaneto, Martello and Toth (1988): Lawler's O(n³) Hungarian
// algorithm (book §4.2.2, Algorithms 4.4 and 4.5). APC initializes it with
// three edge preprocessing (book §4.4.4, Algorithm 4.11).
//
// Departure from the source: it is initialized instead with Jonker and
// Volgenant's preprocessing (book §4.4.4, Algorithms 4.12 and 4.13), then the
// second phase of Algorithm 4.11, falling back to Algorithm 4.11 alone. See
// initialize.go and solve.go.
//
// Departure from the source: APC solves a single problem. Here an edge can be
// removed after solving by setting its cost to the big-M value m, and the
// problem re-solved incrementally from the current primal and dual solution.
// The cost rows are copied on write, so that Copy is cheap. Copy marks the
// source's rows as shared, so owned is atomic: several goroutines may call
// Copy on the same kernel at once. Only copy and fix touch owned.
//
// Departure from the source: an edge (i, j) can be required. fix assigns i to
// j and sets u[i] so that the edge has reduced cost 0, and path never labels
// column j, so it never reaches row i either, and never changes u[i] or v[j].
// The rest of the problem is then solved as APC would solve it with row i and
// column j deleted, and the dual prices satisfy complementary slackness on
// every required edge. Every other edge in row i or column j is unavailable,
// but its cost is left alone, so requiring an edge copies no cost rows.
//
// Departure from the source: APC does its arithmetic unchecked, in a type
// assumed wide enough. Here the kernel keeps every dual price within the
// margin b (see margin), so that the reduced costs in the inner loop of path
// cannot overflow T. initialize checks each dual price it sets, path checks
// each dual update, and assign rechecks all of them against the current b.
// A dual price outside b sets the sticky overflow flag, and assign returns
// ap.ErrOverflow. assign sums the objective value with checked additions,
// unless n·a0 fits in T, when no partial sum can overflow.
//
// Departure from the source: APC solves square problems only. Here the kernel
// has n rows and cols ≥ n columns, and assigns every row, which solves the
// rectangular LSAP of book §5.4.4 without the m − n dummy rows of zeros that
// the book uses to make it square. Book §5.4.4 cites rectangular algorithms,
// among them Bijsterbosch and Volgenant's (reference [99]), and Crouse (2016)
// is on implementing them (see doc.go). This kernel ports neither, but
// follows the argument in solve's comment: Lawler's algorithm solves an
// n×cols problem unchanged, provided every free column has the same price, 0.
// A square problem is initialized and solved exactly as before. A rectangular
// one starts from initializeRect, and after a fix that frees a column with a
// price other than 0, re-solves from scratch (see restart).
type dense[T ap.Integer] struct {
	m    T   // Cost of a removed edge; every real cost is below m
	maxT T   // Largest value of T, cached for path
	n    int // Number of rows, each of which is assigned
	cols int // Number of columns, at least n

	a0       T    // max |a[i][j]| over the original costs
	b        T    // Margin: every |u[i]| and |v[j]| is at most b
	removed  bool // True once an edge has been removed, so that m is a cost
	overflow bool // True once solving would overflow T; sticky
	conflict bool // True once the fixes conflict; sticky
	sumFits  bool // True if n·a0 fits in T, so that no cost sum overflows
	cold     bool // True once a fix frees a column with v[j] ≠ 0; see restart

	fixCol []int // fixCol[i] = column required for row i, -1 if none; nil if none at all
	fixRow []int // fixRow[j] = row required for column j, -1 if none; nil if none at all

	a     [][]T         // a[i][j] = cost of assigning row i to column j; n×cols
	owned []atomic.Bool // owned[i] = true if a[i] is not shared with another kernel
	u     []T           // u[i] = dual price for row i
	v     []T           // v[j] = dual price for column j
	z     T             // Objective value

	f    []int // f[i] = column assigned to row i, -1 if unassigned
	fBar []int // fBar[j] = row assigned to column j, -1 if unassigned
	p    []int // First column of row i not yet examined in phase 2; then scratch space for path
	c    []int // c[j] = row preceding column j in current alternating path
	pi   []T   // pi[j] = min { a[i,j] - u[i] - v[j] | i in lr, i != fBar[j] }

	uc []bool // Scratch space for path; nil until it first runs
}

// reset makes a the kernel for the non-empty, non-ragged cost matrix costs,
// or its transpose if transpose is true, which it copies, and initializes it.
// The kernel's rows must be no more than its columns. It reuses a's memory
// where it can, and never writes to cost rows shared with another kernel. It
// returns an error, without changing a, if a cost is the smallest value of T,
// or if M doesn't fit below the largest value of T; see New. If initializing
// would overflow T, reset still succeeds, and assign returns ap.ErrOverflow.
//
// A square problem is initialized as before (see initialize), and a
// rectangular one by initializeRect.
func (a *dense[T]) reset(costs [][]T, transpose bool) error {
	n, cols := len(costs), len(costs[0])
	if transpose {
		n, cols = cols, n
	}

	minC, maxC := costs[0][0], costs[0][0]
	for _, row := range costs {
		for _, cij := range row {
			minC = min(minC, cij)
			maxC = max(maxC, cij)
		}
	}

	maxT := intmath.MaxOf[T]()
	m, ok := bigM(n, minC, maxC)
	if !ok || m == maxT || minC == intmath.MinOf[T]() {
		if n != cols {
			return fmt.Errorf(
				"lsap: cost range [%d, %d] is too wide for %T with a %d×%d matrix",
				minC, maxC, minC, len(costs), len(costs[0]),
			)
		}
		return fmt.Errorf(
			"lsap: cost range [%d, %d] is too wide for %T with n = %d",
			minC, maxC, minC, n,
		)
	}

	a.m, a.maxT, a.n, a.cols = m, maxT, n, cols
	a.a0 = max(abs(minC), abs(maxC))
	a.removed, a.overflow, a.conflict, a.cold = false, false, false, false
	a.b = a.margin() // Depends on a0, maxT, removed and m.
	_, a.sumFits = intmath.MulInt(a.a0, n)
	a.fixCol, a.fixRow = nil, nil
	a.z = 0

	a.resizeRows(n)
	for i := range n {
		var row []T
		if a.owned[i].Load() {
			row = a.a[i][:0]
		} else {
			a.owned[i].Store(true)
		}
		if transpose {
			row = resize(row, cols)
			for j, crow := range costs {
				row[j] = crow[i]
			}
		} else {
			row = append(row, costs[i]...)
		}
		a.a[i] = row
	}

	a.u, a.f, a.p = resize(a.u, n), resize(a.f, n), resize(a.p, n)
	a.v, a.pi, a.fBar, a.c = resize(a.v, cols), resize(a.pi, cols), resize(a.fBar, cols), resize(a.c, cols)
	for i := range n {
		a.u[i], a.f[i], a.p[i] = 0, -1, -1
	}
	for j := range cols {
		a.v[j], a.pi[j], a.fBar[j], a.c[j] = 0, -1, -1, -1
	}
	if n == cols {
		a.initialize()
	} else {
		a.initializeRect()
	}
	return nil
}

// resizeRows sets the length of a.a and a.owned to n. Rows past the old length
// may hold memory from an earlier, larger problem, for which owned is still
// right.
func (a *dense[T]) resizeRows(n int) {
	if n <= cap(a.a) && n <= cap(a.owned) {
		a.a, a.owned = a.a[:n], a.owned[:n]
		return
	}
	a.a, a.owned = make([][]T, n), make([]atomic.Bool, n)
}

// resize returns a slice of length n with any contents, reusing s if it can.
func resize[E any](s []E, n int) []E {
	if n <= cap(s) {
		return s[:n]
	}
	return make([]E, n)
}

// abs returns |x|. x must not be the smallest value of T.
func abs[T ap.Integer](x T) T {
	if x < 0 {
		return -x
	}
	return x
}

// margin returns the bound b on the dual prices for the current costs, or −1
// if there is none. Let A be the largest |a[i][j]|: a0 until the first
// removal, then max(a0, |m|). Then
//
//	b = (maxT − A − 1) / 2.
//
// If |u[i]| ≤ b and |v[j]| ≤ b, then a[i][j] − u[i] and a[i][j] − v[j] lie
// in [−(A+b), A+b], and a[i][j] − u[i] − v[j] in [−(A+2b), A+2b], where
// A + 2b ≤ maxT − 1. So none of them overflows, and none equals maxT, the
// value path gives pi before the first scan. These are the only differences
// of costs and dual prices that path, initialize, minCol and reducedCost
// compute. reducedCost skips removed edges, so its |a[i][j]| ≤ a0 holds even
// after a removal that assign hasn't seen yet.
//
// The dual prices change only in initialize, which checks each one against b
// before using it, in path, and in require, which sets u[i] for a required
// edge (i, j) (see require). After initialize, path only raises u and lowers
// v, by d = min pi[j] over the unlabelled columns. Each pi[j] is a reduced
// cost, so 0 ≤ d ≤ maxT − 1 by dual feasibility and the bound above.
// So path checks only d ≤ b − u[i] and d ≤ v[j] + b. With |u[i]|, |v[j]| ≤ b,
// both right-hand sides lie in [0, 2b] and can't overflow. path also lowers
// each unlabelled pi[j] by d, and pi[j] ≥ d, so pi[j] − d ≥ 0. increase
// doesn't touch the dual prices. fix(i, j, false) doesn't either, but unless a
// required edge already blocks (i, j), it can raise A, which lowers b. fix(i, j, true) sets u[i] = a[i][j] − v[j], which
// can leave the margin. So assign recomputes b and rechecks every dual price
// before solving.
//
// a0 ≤ maxT, since no cost is the smallest value of T, and |m| ≤ maxT − 1,
// since minC < m < maxT. So maxT − A − 1 doesn't overflow, and it is
// negative only if A = maxT.
//
// None of this depends on the number of rows or columns, so the bounds hold
// as they are for a rectangular problem, n rows by cols > n columns: every
// bound above is on one cost and one or two dual prices. initializeRect
// checks each price it sets against b, as initialize does; restart sets
// u[i] = a[i][j] for each required edge, which has |a[i][j]| ≤ a0, and assign
// rechecks it. The only bound that counts terms is the objective's,
// which sums one cost per row: n of them, the number of pairs, whichever side
// is larger. So sumFits uses n.
func (a *dense[T]) margin() T {
	bigA := a.a0
	if a.removed {
		bigA = max(bigA, abs(a.m))
	}
	if bigA == a.maxT {
		return -1
	}
	return (a.maxT - bigA - 1) / 2
}

// inMargin reports whether |x| ≤ a.b, without computing |x|.
func (a *dense[T]) inMargin(x T) bool {
	return -a.b <= x && x <= a.b
}

// bigM returns n·(maxC − minC) + maxC + 1, and false if that overflows T.
// Any assignment that uses an edge of cost M costs more than any assignment
// that doesn't, since M + (n−1)·minC > n·maxC. Here n is the number of pairs
// in an assignment, which for a rectangular problem is the smaller side, s:
// an assignment of s pairs without M costs at most s·maxC, and one with M at
// least M + (s−1)·minC.
//
// It adds maxC − minC ≥ 0 to maxC + 1 n times, so the partial sums rise to M,
// and one overflows only if M does. Multiplying first would overflow for some
// M that fit when maxC < 0. If maxC − minC overflows, then maxC ≥ 0, so
// M ≥ (maxC − minC) + maxC + 1 overflows too.
func bigM[T ap.Integer](n int, minC, maxC T) (T, bool) {
	r, ok := intmath.Sub(maxC, minC)
	if !ok {
		return 0, false
	}
	m, ok := intmath.Add(maxC, 1)
	for k := 0; ok && k < n; k++ {
		m, ok = intmath.Add(m, r)
	}
	return m, ok
}

// assign rechecks the dual prices against the current margin, solves, and
// sums the cost of the assignment, with checked additions unless n·a0 fits in
// T. A sticky overflow takes precedence over conflicting fixes.
func (a *dense[T]) assign() ([]int, error) {
	if a.overflow {
		return nil, ap.ErrOverflow
	}
	if a.conflict {
		return nil, ap.ErrInfeasible
	}
	a.b = a.margin()
	if a.cold {
		a.restart() // Its row reduction checks u against the new margin.
	}
	for _, x := range a.u {
		if !a.inMargin(x) {
			a.overflow = true
		}
	}
	for _, x := range a.v {
		if !a.inMargin(x) {
			a.overflow = true
		}
	}
	if a.overflow {
		return nil, ap.ErrOverflow
	}
	if a.solve(); a.overflow {
		return nil, ap.ErrOverflow
	}

	for i, j := range a.f {
		if a.a[i][j] == a.m {
			return nil, ap.ErrInfeasible
		}
	}

	// No assigned edge is removed, so every |a[i][j]| summed here is at most
	// a0, and every partial sum at most n·a0. If that fits, the sum needs no
	// checks.
	var z T
	for i, j := range a.f {
		if a.sumFits {
			z += a.a[i][j]
			continue
		}
		var ok bool
		if z, ok = intmath.Add(z, a.a[i][j]); !ok {
			a.overflow = true
			return nil, ap.ErrOverflow
		}
	}
	a.z = z

	p := make([]int, a.n)
	copy(p, a.f)
	return p, nil
}

func (a *dense[T]) cost() T {
	return a.z
}

func (a *dense[T]) dualPrices() (u, v []T, w T) {
	return append([]T(nil), a.u...), append([]T(nil), a.v...), 0
}

func (a *dense[T]) inRange(i, j int) bool {
	return i >= 0 && i < a.n && j >= 0 && j < a.cols
}

// blocked reports whether edge (i, j) is unavailable because row i or column
// j is required by a different edge.
func (a *dense[T]) blocked(i, j int) bool {
	if a.fixCol == nil {
		return false
	}
	ci, rj := a.fixCol[i], a.fixRow[j]
	return (ci >= 0 && ci != j) || (rj >= 0 && rj != i)
}

func (a *dense[T]) reducedCost(i, j int) (T, bool) {
	if !a.inRange(i, j) || a.a[i][j] == a.m || a.blocked(i, j) {
		return 0, false
	}
	return a.a[i][j] - a.u[i] - a.v[j], true
}

// fix requires edge (i, j) if value is true, and forbids it otherwise. A
// conflict sets the sticky conflict flag and changes nothing else.
func (a *dense[T]) fix(i, j int, value bool) {
	if !a.inRange(i, j) {
		return
	}
	if value {
		a.require(i, j)
		return
	}
	if a.fixCol != nil && a.fixCol[i] == j {
		a.conflict = true
		return
	}
	if a.blocked(i, j) {
		return // already unavailable; removing it would only shrink the margin
	}
	a.remove(i, j)
}

// require requires edge (i, j). It unassigns row i's column and column j's
// row, unless either is already the other, assigns i to j, and sets u[i] so
// that the edge has reduced cost 0. If i was already assigned to j, then u[i]
// is unchanged, since assigned edges have reduced cost 0.
//
// u[i] = a[i][j] − v[j] can't overflow. The edge isn't removed, so
// |a[i][j]| ≤ a0. Every v[j] was checked against the margin at the time, and
// the margin is largest before any removal, so |v[j]| ≤ (maxT − a0 − 1)/2.
// Their difference is at most a0 + (maxT − a0 − 1)/2 < maxT in magnitude.
// u[i] can be outside the current margin; assign rechecks it, and path never
// reads it, since it never reaches row i. Nor does reducedCost, except for
// edge (i, j) itself, where a[i][j] − u[i] = v[j] exactly, so neither
// subtraction overflows; every other edge in row i is blocked.
func (a *dense[T]) require(i, j int) {
	if a.fixCol != nil && a.fixCol[i] == j {
		return
	}
	if (a.fixCol != nil && (a.fixCol[i] >= 0 || a.fixRow[j] >= 0)) || a.a[i][j] == a.m {
		a.conflict = true
		return
	}
	if a.fixCol == nil {
		a.fixCol = make([]int, a.n)
		a.fixRow = make([]int, a.cols)
		for k := range a.fixCol {
			a.fixCol[k] = -1
		}
		for k := range a.fixRow {
			a.fixRow[k] = -1
		}
	}

	if k := a.f[i]; k >= 0 && k != j {
		a.fBar[k] = -1
		a.freed(k)
	}
	if r := a.fBar[j]; r >= 0 && r != i {
		a.f[r] = -1
	}
	a.f[i] = j
	a.fBar[j] = i
	a.u[i] = a.a[i][j] - a.v[j]
	a.fixCol[i] = j
	a.fixRow[j] = i
}

// remove sets the cost of edge (i, j) to m, first copying row i if it is
// shared with another kernel. If the edge is assigned, it is unassigned, so
// the next solve re-optimizes row i. It is a no-op if the edge is already
// removed.
func (a *dense[T]) remove(i, j int) {
	if a.a[i][j] == a.m {
		return
	}
	if !a.owned[i].Load() {
		a.a[i] = append([]T(nil), a.a[i]...)
		a.owned[i].Store(true)
	}
	if a.f[i] == j {
		a.f[i] = -1
		a.fBar[j] = -1
		a.freed(j)
	}
	a.a[i][j] = a.m
	a.removed = true
}

// restart clears the dual prices and the assignment, keeping the required
// edges, and starts again from row reduction. Each required edge (i, j) is
// reassigned with u[i] = a[i][j], its reduced cost 0 at v[j] = 0. assign calls
// it after a fix frees a column with a price other than 0, which only happens
// in a rectangular problem (see freed).
//
// This is the design's simple rule for such fixes: re-solve from scratch.
// Afterwards v = 0, so every free column has price 0, as path needs; every
// other row has its smallest available cost as u[i], so the prices are
// feasible; and every required edge has reduced cost 0. Unlike initializeRect,
// it skips Augmenting_row_reduction, which knows nothing of required edges.
func (a *dense[T]) restart() {
	for j := range a.cols {
		a.v[j], a.fBar[j] = 0, -1
	}
	for i := range a.n {
		a.u[i], a.f[i] = 0, -1
	}
	for i, j := range a.fixCol {
		if j >= 0 {
			a.f[i], a.fBar[j], a.u[i] = j, i, a.a[i][j]
		}
	}
	a.rowReduction()
	a.cold = false
}

// freed is called when a fix unassigns column j. In a rectangular problem,
// path needs every unassigned column to have the same price, 0, which it
// never changes (see solve). If v[j] ≠ 0, freed sets cold, so that assign
// calls restart. A square problem reassigns column j, so it needs no rule.
func (a *dense[T]) freed(j int) {
	if a.n < a.cols && a.v[j] != 0 {
		a.cold = true
	}
}

// copy shares the cost rows between a and the copy, and marks them as not
// owned in both, so that whichever kernel next removes an edge from a row
// copies that row first. It clones the requirements, if any. Apart from the
// atomic stores to a.owned, it only reads a, so concurrent calls to copy on
// the same kernel are safe.
func (a *dense[T]) copy() kernel[T] {
	for i := range a.owned {
		a.owned[i].Store(false)
	}

	var fixCol, fixRow []int
	if a.fixCol != nil {
		fixCol = append([]int(nil), a.fixCol...)
		fixRow = append([]int(nil), a.fixRow...)
	}

	return &dense[T]{
		m:    a.m,
		maxT: a.maxT,
		n:    a.n,
		cols: a.cols,

		a0:       a.a0,
		b:        a.b,
		removed:  a.removed,
		overflow: a.overflow,
		conflict: a.conflict,
		sumFits:  a.sumFits,
		cold:     a.cold,

		fixCol: fixCol,
		fixRow: fixRow,

		a:     append([][]T(nil), a.a...),
		owned: make([]atomic.Bool, a.n),
		u:     append([]T(nil), a.u...),
		v:     append([]T(nil), a.v...),
		z:     a.z,

		f:    append([]int(nil), a.f...),
		fBar: append([]int(nil), a.fBar...),
		p:    append([]int(nil), a.p...),
		c:    append([]int(nil), a.c...),
		pi:   append([]T(nil), a.pi...),
	}
}

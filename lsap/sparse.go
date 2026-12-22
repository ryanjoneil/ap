package lsap

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/graph"
	"github.com/ryanjoneil/ap/internal/intmath"
)

// sparse is the kernel for a sparse edge list. It is the shortest path
// implementation of the Hungarian algorithm, Hungarian_SP (book §4.4.2,
// Algorithm 4.10), which calls Procedure Shortest_path(k) (Algorithm 4.9) for
// each unassigned row k. The search runs only over the adjacency lists of
// labelled rows, so it never touches a missing edge.
//
// This kernel follows the book's algorithms, not the code LAPJVsp of Jonker
// and Volgenant (1987), book ref [408], which also works on a sparse forward
// star. The initial duals and partial assignment come from their
// preprocessing as the book gives it (§4.4.4): column reduction, Procedure
// Reduction_transfer (Algorithm 4.12) and Procedure Augmenting_row_reduction
// (Algorithm 4.13), restricted to existing edges (see preprocess), followed by
// the second phase of Three_edge_preprocessing (Algorithm 4.11) on the rows
// still unassigned (see threeEdgePaths). If the preprocessing would leave the
// margin, Basic_preprocessing (§4.1.2, Algorithm 4.1) does instead (see
// basicPreprocessing).
//
// Departures from Algorithm 4.9:
//   - The argmin over unscanned columns uses a binary heap with lazy deletion
//     (a label decrease pushes a new entry, and entries popped for scanned
//     columns are skipped) instead of a pass over all of V, so a search costs
//     O(m log m) for m edges rather than O(n²).
//   - Ties in the argmin are broken by lowest column index, so results are
//     deterministic.
//   - Relaxing edge (i, k) does not test whether column k is scanned. A
//     scanned column has a label no larger than the current one, and reduced
//     costs are nonnegative, so the label comparison already rejects it.
//   - The dual update skips the sink, whose change δ − π_sink is zero, and
//     visits only scanned columns.
//   - Labels are reset only for the columns a search touched.
//   - Edges can be removed after solving, and the problem re-solved
//     incrementally from the current duals and partial assignment. Removing
//     an edge keeps the duals feasible; removing an assigned edge frees its
//     row and column for the next search.
//   - Edges can be required. Requiring edge (i, j) assigns i to j and sets
//     u[i] so that the edge has reduced cost 0. Between searches column j
//     keeps the label minT, the smallest value of T, which no relaxation
//     beats, and the search skips it among the columns adjacent to s. So it
//     never scans column j, never reaches row i, whose only way in is column
//     j, and never changes u[i] or v[j]. The rest of the problem is then
//     solved with row i and column j deleted, and the dual prices satisfy
//     complementary slackness on every required edge.
//   - The book does its arithmetic in unbounded integers. Here the kernel keeps
//     every dual price within the margin b, and stops a search at the first
//     label above the cap l, so that the unchecked labels and reduced costs
//     cannot overflow T (see margin). initialize checks each dual price it
//     sets, augment checks each popped label against l and each dual update
//     against b. assign sums the objective value with unchecked additions if
//     n·A fits in T, and otherwise counts the carries of wrapping additions,
//     failing only if the total doesn't fit (see assign). A failed check sets
//     the sticky overflow flag, and assign returns ap.ErrOverflow.
//   - The book's algorithms solve square problems. Here the kernel has n rows
//     and cols ≥ n columns, and assigns every row, which solves the
//     rectangular LSAP of book §5.4.4 without the cols − n dummy rows that
//     the book uses to make it square. The design is RJV's, Volgenant's
//     rectangular LAPJV (book reference [677]), as Bijsterbosch and
//     Volgenant (reference [99] §2) describe it, as in the dense kernel (see
//     dense): the search ends at the first unassigned column it scans, which
//     is right provided every unassigned column has the same price, 0. The
//     dual update lowers v only on scanned columns, which are assigned, and
//     assigned columns stay assigned, so the rule holds once it holds at the
//     start. A square problem is initialized and solved exactly as before. A
//     rectangular one starts from initializeRect, which allows columns with
//     no edges, and after a fix that frees a column with a price other than
//     0, re-solves from scratch (see restart).
//   - The kernel can solve the k-cardinality LSAP with Volgenant's
//     transformation ([679] §2), as the dense kernel does (see dense): its
//     rows are the smaller side, and the last column is a pool of capacity
//     s − k, joined to every row by an ordinary edge of cost δ, which is last
//     in the row since the pool has the highest index. The pool keeps no
//     colMate entry: its rows are those with rowMate[i] = pool. While it has
//     spare capacity it is a free column, and the search ends on scanning
//     it. Once full, scanning it scans every row in it, at the pool's label,
//     since each has reduced cost 0 on its pool edge, and the dual update
//     raises u for each of those rows and lowers the pool's price once. The
//     pool starts from poolStart, Bijsterbosch and Volgenant's start ([99]
//     §3), as in the dense kernel, and its prices map to the k-cardinality
//     dual as the dense kernel's do (see dualPrices).
type sparse[T ap.Integer] struct {
	maxT T   // Largest value of T, cached for the search
	n    int // Number of rows, each of which is assigned
	cols int // Number of columns, the pool included; at least n if there is no pool

	pool     int // Column index of the pool, the last; −1 if none
	poolFree int // Spare capacity of the pool
	delta    T   // Cost of every pool edge, δ = min(0, minC − 1)

	b        T    // Margin: every |u[i]| and |v[j]| is at most b
	l        T    // Label cap: every label the search scans is at most l
	overflow bool // True once solving would overflow T; sticky
	sumFits  bool // True if n·A fits in T, so that no cost sum overflows
	cold     bool // True once a fix frees a column with v[j] ≠ 0; see restart
	z        T    // Objective value

	g       *graph.CSR // Edges; shared between copies and never modified
	c       []T        // c[e] = cost of edge e, parallel to g.Adj; shared
	removed []bool     // removed[e] = true if edge e is removed; nil if none

	fixCol []int // fixCol[i] = column required for row i, -1 if none; nil if none at all
	fixRow []int // fixRow[j] = row required for column j, -1 if none; nil if none at all

	u       []T   // u[i] = dual price for row i
	v       []T   // v[j] = dual price for column j
	rowMate []int // rowMate[i] = column assigned to row i, -1 if unassigned
	rowEdge []int // rowEdge[i] = edge (i, rowMate[i]), if rowMate[i] ≥ 0
	colMate []int // colMate[j] = row assigned to column j, -1 if unassigned

	// infeasible is set when some row has no augmenting path, when a row has
	// no edges, or a column has none in a square problem, or when the fixes
	// conflict. Fixes only shrink the problem, so it stays set. It and
	// overflow are never both set.
	infeasible bool

	// Scratch space for augment, allocated on the first call to assign. Between
	// searches, done[j] == false for every column j, and dist[j] is minT, the
	// smallest value of T, if column j is required, and maxT otherwise.
	dist    []T        // dist[j] = shortest path label of column j (π_j)
	pred    []int      // pred[j] = row preceding column j on its path
	done    []bool     // done[j] = true if column j is scanned (j ∈ SV)
	touched []int      // Columns whose labels were set by this search
	scanned []int      // Columns scanned by this search, in order, apart from the pool
	pooled  []int      // Rows in the pool, if this search scanned it
	heap    minHeap[T] // Unscanned columns by (dist, column)
}

// newSparse builds a sparse kernel for a problem with the given edges, rows
// rows and cols columns, and initializes it. If capacity is 0, there is no
// pool, and cols ≥ rows. See NewSparse and NewSparseRect for the errors it
// returns. It checks the size of a square problem, with NewSparse's messages,
// which name n; NewSparseRect checks the sizes of a rectangular one. If
// initializing would overflow T, newSparse still succeeds, and assign returns
// ap.ErrOverflow.
//
// Otherwise the kernel has a pool column, cols, of that capacity, for a
// k-cardinality problem with capacity = s − k (see sparse), and an edge
// (i, cols) of cost δ for each row i. Then the caller must have checked the
// edges, which come from another kernel, and that minC − 1 is above the
// smallest value of T.
func newSparse[T ap.Integer](rows, cols int, edges []ap.Edge[T], capacity int) (*sparse[T], error) {
	var g *graph.CSR
	var c []T
	var err error
	pool, delta := -1, T(0)
	if capacity > 0 {
		var minC T
		for i, e := range edges {
			if i == 0 || e.Cost < minC {
				minC = e.Cost
			}
		}
		// With no edges, δ = −1 is below every real cost, vacuously.
		pool, delta = cols, min(0, minC-1)
		withPool := make([]ap.Edge[T], len(edges), len(edges)+rows)
		copy(withPool, edges)
		for i := range rows {
			withPool = append(withPool, ap.Edge[T]{U: i, V: pool, Cost: delta})
		}
		cols++
		g, c, err = graph.FromEdgesRect(rows, cols, withPool)
	} else if n := rows; n == cols {
		if n < 1 {
			return nil, fmt.Errorf("lsap: n = %d; want n ≥ 1", n)
		}
		if n > math.MaxInt32 {
			return nil, fmt.Errorf("lsap: n = %d is larger than the limit of %d", n, math.MaxInt32)
		}
		g, c, err = graph.FromEdges(n, edges)
	} else {
		g, c, err = graph.FromEdgesRect(rows, cols, edges)
	}
	if err != nil {
		return nil, fmt.Errorf("lsap: %w", err)
	}
	n := rows

	maxT, minT := intmath.MaxOf[T](), intmath.MinOf[T]()
	var bigA T // max |c[e]| over all edges
	for _, ce := range c {
		if ce == minT || ce == maxT {
			return nil, fmt.Errorf("lsap: cost %d is out of range for %T", ce, ce)
		}
		bigA = max(bigA, abs(ce))
	}

	a := &sparse[T]{
		maxT:     maxT,
		n:        n,
		cols:     cols,
		pool:     pool,
		poolFree: capacity,
		delta:    delta,
		g:        g,
		c:        c,
		u:        make([]T, n),
		v:        make([]T, cols),
		rowMate:  make([]int, n),
		rowEdge:  make([]int, n),
		colMate:  make([]int, cols),
	}
	a.b, a.l = a.margin(bigA)
	_, a.sumFits = intmath.MulInt(bigA, n)
	a.initialize()
	return a, nil
}

// margin returns the margin b on the dual prices and the cap l on the labels
// the search scans, given the largest cost magnitude A, as
//
//	b = (maxT − A − 1) / 4   and   l = maxT − A − 2b − 1.
//
// Then A + 2b ≤ maxT − 1 − 2b, and l ≥ 2b ≥ 0. Edges are never modified, and
// removing one only marks it, so A, b and l never change.
//
// If |u[i]| ≤ b and |v[j]| ≤ b, then c[e] − u[i] and c[e] − v[j] lie in
// [−(A+b), A+b], and c[e] − u[i] − v[j] in [−(A+2b), A+2b], so none of the
// reduced costs that initialize and reducedCost compute overflows.
//
// The search labels the columns adjacent to s with reduced costs, which are
// at most A + 2b ≤ maxT − 1. When it scans column j with label d, it labels
// each column k adjacent to row i = colMate[j] with (d − u[i]) + c[e] − v[k].
// Dual feasibility makes every reduced cost, and so every label, nonnegative.
// If 0 ≤ d ≤ l, then d − u[i] lies in [−b, l + b], adding c[e] gives
// [−(A+b), l + A + b], and subtracting v[k] gives [−(A+2b), l + A + 2b] =
// [−(A+2b), maxT − 1]. So no intermediate overflows, and every label is at
// most maxT − 1, below the maxT that marks an unlabelled column.
//
// The cap costs no false alarms when a sink is reachable. The search scans
// labels in nondecreasing order and ends with δ, the sink's label, so if it
// scans a label above l ≥ 2b, then either it finds no sink or δ > 2b. In the
// second case u[s] + δ > b, since u[s] ≥ −b, and the dual update would fail
// anyway. In the first case the true answer is that no augmenting path
// exists, and the search reports overflow instead, so removed or missing
// edges can turn ap.ErrInfeasible into ap.ErrOverflow.
//
// The dual prices change only in initialize, which checks each one against b
// before using it, in require, which checks u[i] = c[e] − v[j] against b
// before setting it (see require), and in the dual update, which raises u[s]
// by δ and, for each scanned column j, raises u[colMate[j]] and lowers v[j]
// by r = δ − dist[j]. Both δ and r lie in [0, l], since 0 ≤ dist[j] ≤ δ ≤ l.
// So the update checks only δ ≤ b − u[s], r ≤ b − u[colMate[j]] and
// r ≤ v[j] + b, whose right-hand sides lie in [0, 2b] and can't overflow.
//
// No cost is the smallest value of T, so A ≤ maxT and maxT − A − 1 doesn't
// overflow. If A = maxT, then there is no margin, and margin returns −1 for
// both, so that every check fails.
//
// None of this depends on the number of rows or columns, so the bounds hold
// as they are for a rectangular problem, n rows by cols > n columns: each is
// on one cost, one label and one or two dual prices, and a label is bounded
// by l, not by the length of its path. initializeRect and restart check each
// price they set against b, as initialize does. The only bound that counts
// terms is the objective's, which sums one cost per row: n of them, the
// number of pairs, whichever side is larger. So sumFits and the carry count
// of assign use n.
func (a *sparse[T]) margin(bigA T) (b, l T) {
	if bigA == a.maxT {
		return -1, -1
	}
	b = (a.maxT - bigA - 1) / 4
	return b, a.maxT - bigA - 2*b - 1
}

// inMargin reports whether |x| ≤ a.b, without computing |x|.
func (a *sparse[T]) inMargin(x T) bool {
	return -a.b <= x && x <= a.b
}

// initialize finds feasible dual prices and a partial assignment that satisfy
// complementary slackness. It marks the problem infeasible if any row has no
// edges, or, in a square problem, any column, and does no arithmetic in that
// case, so that infeasibility takes precedence over overflow. In a
// rectangular problem a column with no edges is simply never assigned.
// Otherwise a square problem uses Jonker and Volgenant's preprocessing, and
// Basic_preprocessing if that fails, and a rectangular one initializeRect. A
// problem with a pool, in which every row has an edge, starts from
// poolStart, as in the dense kernel (see initializePool).
func (a *sparse[T]) initialize() {
	g := a.g
	for i := 0; i < a.n; i++ {
		a.rowMate[i] = -1
		if g.Start[i] == g.Start[i+1] {
			a.infeasible = true
		}
	}
	for j := range a.colMate {
		a.colMate[j] = -1
	}
	if a.pool >= 0 {
		a.initializePool()
		return
	}
	if a.n == a.cols {
		seen := make([]bool, a.n) // seen[j] = true if column j has an edge
		for _, j := range g.Adj {
			seen[j] = true
		}
		for _, s := range seen {
			if !s {
				a.infeasible = true
			}
		}
	}
	if a.infeasible {
		return
	}
	if a.n < a.cols {
		a.initializeRect()
		return
	}

	if a.preprocess() {
		a.threeEdgePaths()
		return
	}
	for i := 0; i < a.n; i++ {
		a.rowMate[i] = -1
		a.colMate[i] = -1
	}
	a.basicPreprocessing()
}

// threeEdgePaths tries to assign each row that preprocess leaves unassigned,
// along an alternating path of at most three edges of zero reduced cost, as
// the second phase of Three_edge_preprocessing (book §4.4.4, Algorithm 4.11)
// does. It changes no dual price, so complementary slackness still holds.
// Augmenting_row_reduction leaves a row it displaces at a tie unassigned, so
// where costs tie it can leave many rows that this assigns.
//
// Departures from Algorithm 4.11: row i first takes its lowest free column of
// zero reduced cost, if any, and only then looks for a path through an
// assigned one. next[r] is the first edge of row r yet to be examined. As in
// APC, which the dense kernel ports, a row's edges are examined at most once
// over the whole pass, so it takes O(m) time.
func (a *sparse[T]) threeEdgePaths() {
	g, c, u, v := a.g, a.c, a.u, a.v
	next := make([]int, a.n)
	for r := range next {
		next[r] = g.Start[r]
	}
	zero := func(i, e int) bool { return c[e]-u[i]-v[g.Adj[e]] == 0 }
	for i := 0; i < a.n; i++ {
		if a.rowMate[i] >= 0 {
			continue
		}
		lo, hi := g.Start[i], g.Start[i+1]
		e := lo
		for ; e < hi && (a.colMate[g.Adj[e]] >= 0 || !zero(i, e)); e++ {
		}
		if e == hi {
			// No free column, so try to move the row of a zero one.
			e = -1
			for f := lo; f < hi && e < 0; f++ {
				if !zero(i, f) {
					continue
				}
				r := a.colMate[g.Adj[f]]
				end := g.Start[r+1]
				for k := next[r]; k < end; k++ {
					if a.colMate[g.Adj[k]] < 0 && zero(r, k) {
						a.colMate[a.rowMate[r]] = -1
						a.rowMate[r], a.rowEdge[r], a.colMate[g.Adj[k]] = g.Adj[k], k, r
						e = f
						break
					}
				}
				next[r] = end
			}
			if e < 0 {
				continue
			}
		}
		j := g.Adj[e]
		a.rowMate[i], a.rowEdge[i], a.colMate[j] = j, e, i
	}
}

// preprocess is Jonker and Volgenant's preprocessing as the book gives it
// (§4.4.4), restricted to existing edges. It returns true if it succeeds.
// Otherwise it may have changed the duals and the assignment, which the
// caller resets. Every row and column has an edge.
//
//  1. Column reduction: v[j] is the smallest cost in column j. Scanning the
//     columns from last to first, each column's row of smallest cost takes it,
//     if that row has no column yet. Ties go to the lowest row, as in the
//     first part of Algorithm 4.11 but without its preference for an
//     unassigned row (departure).
//  2. Procedure Reduction_transfer (Algorithm 4.12): each assigned row i
//     lowers v[ϕ(i)] by its smallest reduced cost over its other columns, so
//     that the row has two columns of smallest reduced cost. A row with no
//     other column is left as it is (departure: the minimum is empty).
//  3. Procedure Augmenting_row_reduction (Algorithm 4.13), twice, as Jonker
//     and Volgenant apply it, each time over the rows that are still
//     unassigned (see augmentingRowReduction).
//
// The book leaves u implicit, as u[i] = c(i, ϕ(i)) − v[ϕ(i)] for an assigned
// row. preprocess then sets every u[i] explicitly: for an assigned row as
// above, which is also its smallest reduced cost over its edges, and for an
// unassigned row as that smallest reduced cost. So every reduced cost is
// nonnegative, and every assigned edge has reduced cost 0.
//
// As a departure from the source, preprocess checks every dual price against
// the margin (see margin) before it uses it, and returns false at the first
// one outside it, so that it can never cause ap.ErrOverflow.
func (a *sparse[T]) preprocess() bool {
	g, c, u, v := a.g, a.c, a.u, a.v

	// Column reduction. Rows are scanned in order, so a strict comparison
	// keeps the lowest row among ties.
	minEdge := make([]int, a.n) // minEdge[j] = edge of smallest cost in column j
	minRow := make([]int, a.n)  // minRow[j] = its row
	for j := range minEdge {
		minEdge[j] = -1
	}
	for i := 0; i < a.n; i++ {
		for e := g.Start[i]; e < g.Start[i+1]; e++ {
			j := g.Adj[e]
			if minEdge[j] < 0 || c[e] < c[minEdge[j]] {
				minEdge[j], minRow[j] = e, i
			}
		}
	}
	for j := a.n - 1; j >= 0; j-- {
		v[j] = c[minEdge[j]]
		if !a.inMargin(v[j]) {
			return false
		}
		if i := minRow[j]; a.rowMate[i] < 0 {
			a.rowMate[i], a.rowEdge[i], a.colMate[j] = j, minEdge[j], i
		}
	}

	// Reduction transfer. Every reduced cost is nonnegative, so the minimum
	// c* is too, and v[f] − c* lies in [−(A+2b), b] and can't overflow.
	for i := 0; i < a.n; i++ {
		f := a.rowMate[i]
		if f < 0 {
			continue
		}
		var cStar T
		found := false
		for e := g.Start[i]; e < g.Start[i+1]; e++ {
			if j := g.Adj[e]; j != f {
				if r := c[e] - v[j]; !found || r < cStar {
					cStar, found = r, true
				}
			}
		}
		if found {
			if !a.inMargin(v[f] - cStar) {
				return false
			}
			v[f] -= cStar
		}
	}

	for range 2 {
		if !a.augmentingRowReduction() {
			return false
		}
	}

	for i := 0; i < a.n; i++ {
		var ui T
		if j := a.rowMate[i]; j >= 0 {
			ui = c[a.rowEdge[i]] - v[j]
		} else {
			lo, hi := g.Start[i], g.Start[i+1]
			ui = c[lo] - v[g.Adj[lo]]
			for e := lo + 1; e < hi; e++ {
				ui = min(ui, c[e]-v[g.Adj[e]])
			}
		}
		if !a.inMargin(ui) {
			return false
		}
		u[i] = ui
	}
	return true
}

// augmentingRowReduction is Procedure Augmenting_row_reduction (book §4.4.4,
// Algorithm 4.13) over the rows unassigned when it starts, with u implicit.
// It returns false if a dual price would leave the margin.
//
// Row i finds its columns f and s of smallest and second smallest reduced
// cost uf ≤ us, the lowest columns among ties. If uf < us, it lowers v[f] so
// that its reduced cost on f becomes us, and takes f. If uf = us, it takes f
// if f is free, and s otherwise. A row it displaces continues the path,
// unless uf = us, in which case it stays unassigned, as in the source.
//
// Departures from Algorithm 4.13:
//   - A row with only one column takes it without changing v, and a row it
//     displaces continues the path. The source assumes a second column.
//   - Each path has at most n extensions, the limit the book suggests to make
//     the procedure O(n³) rather than O(n³C). The row the path ends on stays
//     unassigned.
//   - The new v[f] is computed as c(i, f) − us, which equals v[f] − (us − uf),
//     and checked against the margin before it is set.
func (a *sparse[T]) augmentingRowReduction() bool {
	g, c, v := a.g, a.c, a.v
	var free []int
	for i, j := range a.rowMate {
		if j < 0 {
			free = append(free, i)
		}
	}
	for _, i := range free {
		for range a.n {
			ef, es := -1, -1 // Edges to f and s
			var uf, us T
			for e := g.Start[i]; e < g.Start[i+1]; e++ {
				r := c[e] - v[g.Adj[e]]
				if ef < 0 || r < uf {
					es, us = ef, uf
					ef, uf = e, r
				} else if es < 0 || r < us {
					es, us = e, r
				}
			}

			if g.Adj[ef] == a.pool {
				break // The row stays free; see poolStart.
			}
			e, tie := ef, false
			switch {
			case es < 0:
				// Only one column.
			case uf < us:
				vf, ok := intmath.Sub(c[ef], us)
				if !ok || !a.inMargin(vf) {
					return false
				}
				v[g.Adj[ef]] = vf
			default:
				tie = true
				if a.colMate[g.Adj[ef]] >= 0 {
					e = es
				}
			}

			j := g.Adj[e]
			if j == a.pool {
				break
			}
			r := a.colMate[j]
			a.rowMate[i], a.rowEdge[i], a.colMate[j] = j, e, i
			if r >= 0 {
				a.rowMate[r] = -1
			}
			if tie || r < 0 {
				break
			}
			i = r
		}
	}
	return true
}

// initializeRect is initialize for a rectangular problem, with fewer rows than
// columns. It runs rowReduction, then one pass of Augmenting_row_reduction
// (book §4.4.4, Algorithm 4.13), and sets u from the result as preprocess
// does. If a dual price would leave the margin, it starts again from
// rowReduction alone. It expects u and v to be 0, and rowMate and colMate to
// be −1. Every row has an edge.
//
// This is RJV's initialization, as in the dense kernel (see its
// initializeRect), with the same departure: rowReduction first assigns each
// row it can to a column of reduced cost 0, where RJV starts
// Augmenting_row_reduction with every row free. It still keeps every free
// column at price 0, as the search needs (see sparse): it lowers v[j] only for
// the column j it assigns, and assigned columns stay assigned. See
// bench/RESULTS.md for what one pass gains over rowReduction alone.
func (a *sparse[T]) initializeRect() {
	if a.rowReduction(); a.overflow {
		return
	}
	if a.augmentingRowReduction() && a.setRowPrices() {
		return
	}
	a.clear()
	a.rowReduction()
}

// initializePool is initializeRect for a problem with a pool, in which every
// row has an edge: poolStart, then Augmenting_row_reduction on the rows it
// leaves free, as in the dense kernel (see its initializeRect and poolStart).
// If a dual price would leave the margin, it starts again from poolStart
// alone.
func (a *sparse[T]) initializePool() {
	if a.poolStart(); a.overflow || a.infeasible {
		return
	}
	if a.augmentingRowReduction() && a.setRowPrices() {
		return
	}
	a.clear()
	a.poolStart()
}

// clear unassigns every row, emptying the pool if any, and sets every dual
// price to 0.
func (a *sparse[T]) clear() {
	for i := range a.n {
		if a.pool >= 0 && a.rowMate[i] == a.pool {
			a.poolFree++
		}
		a.u[i], a.rowMate[i] = 0, -1
	}
	for j := range a.cols {
		a.v[j], a.colMate[j] = 0, -1
	}
}

// poolStart is the dense kernel's poolStart (see that for the source and the
// argument), over the edges that are neither removed nor into a required
// column. A row with no such real edge gets ρ[i] = maxT, which no cost
// equals, so it goes into the pool first, and B is then outside the margin,
// so B = δ. Such a row is left free only if every pooled row has no real
// edge either; then the search finds the problem infeasible. Each pooled
// row's rowEdge is its pool edge, the last in the row.
func (a *sparse[T]) poolStart() {
	g, c := a.g, a.c
	removed, fixRow := a.removed, a.fixRow // nil if none
	pool := a.pool
	rows := a.scanned[:0] // Rows that aren't required; scanned is scratch until augment
	for i := range a.n {
		if a.fixCol != nil && a.fixCol[i] >= 0 {
			continue
		}
		rho := a.maxT // ρ[i], until it is replaced below
		for e := g.Start[i]; e < g.Start[i+1]-1; e++ {
			if (removed == nil || !removed[e]) && (fixRow == nil || fixRow[g.Adj[e]] < 0) {
				rho = min(rho, c[e])
			}
		}
		a.u[i] = rho
		rows = append(rows, i)
	}
	slices.SortStableFunc(rows, func(x, y int) int { return cmp.Compare(a.u[y], a.u[x]) })

	in := min(a.poolFree, len(rows)) // Rows that go into the pool
	bound := a.delta
	if in > 0 && in == a.poolFree {
		b := a.u[rows[in-1]]
		if vp, ok := intmath.Sub(a.delta, b); ok && a.inMargin(b) && a.inMargin(vp) {
			bound = b
		}
	}
	if !a.inMargin(bound) {
		a.overflow = true
		a.scanned = rows[:0]
		return
	}
	for _, i := range rows[:in] {
		a.u[i], a.rowMate[i], a.rowEdge[i] = bound, pool, g.Start[i+1]-1
	}
	a.poolFree -= in
	a.v[pool] = a.delta - bound

	for _, i := range rows[in:] {
		rho := a.u[i]
		if rho > bound {
			a.u[i] = bound
			continue
		}
		if !a.inMargin(rho) {
			a.overflow = true
			break
		}
		// Columns are sorted within a row, so this takes the lowest index.
		for e := g.Start[i]; e < g.Start[i+1]-1; e++ {
			j := g.Adj[e]
			if c[e] == rho && a.colMate[j] < 0 && (removed == nil || !removed[e]) && (fixRow == nil || fixRow[j] < 0) {
				a.rowMate[i], a.rowEdge[i], a.colMate[j] = j, e, i
				break
			}
		}
	}
	a.scanned = rows[:0]
}

// setRowPrices sets u[i] = c(i, rowMate[i]) − v[rowMate[i]] for each assigned
// row, and the smallest reduced cost over the row's edges for each unassigned
// one, as the end of preprocess does. It returns false if one is outside the
// margin. Every row has an edge.
func (a *sparse[T]) setRowPrices() bool {
	g, c, v := a.g, a.c, a.v
	for i := range a.n {
		var ui T
		if j := a.rowMate[i]; j >= 0 {
			ui = c[a.rowEdge[i]] - v[j]
		} else {
			lo, hi := g.Start[i], g.Start[i+1]
			ui = c[lo] - v[g.Adj[lo]]
			for e := lo + 1; e < hi; e++ {
				ui = min(ui, c[e]-v[g.Adj[e]])
			}
		}
		if !a.inMargin(ui) {
			return false
		}
		a.u[i] = ui
	}
	return true
}

// rowReduction starts a rectangular problem, with fewer rows than columns. It
// sets each row's dual price u[i] to its smallest cost, and assigns the row to
// the lowest free column where that cost lies, if any. It expects v to be 0,
// so the prices are feasible, every column price is 0, and every free column
// has price 0, as the search needs (see sparse). It skips required rows, which
// restart has already assigned, and removed edges and edges into required
// columns. It sets infeasible if a row has no edge left, and overflow if
// some u[i] is outside the margin, and stops at the first of either.
//
// Column reduction, which starts a square problem (see preprocess), would set
// a free column's price to its column minimum, so a rectangular problem starts
// from the row reduction of Basic_preprocessing (book §4.1.2, Algorithm 4.1)
// instead. A problem with a pool starts from poolStart.
func (a *sparse[T]) rowReduction() {
	g, c := a.g, a.c
	removed, fixRow := a.removed, a.fixRow // nil if none
	live := func(e int) bool {
		return (removed == nil || !removed[e]) && (fixRow == nil || fixRow[g.Adj[e]] < 0)
	}
	for i := range a.n {
		if a.fixCol != nil && a.fixCol[i] >= 0 {
			continue
		}
		lo, hi := g.Start[i], g.Start[i+1]
		first := -1 // First edge of smallest cost
		for e := lo; e < hi; e++ {
			if live(e) && (first < 0 || c[e] < c[first]) {
				first = e
			}
		}
		if first < 0 {
			a.infeasible = true
			return
		}
		ui := c[first]
		if !a.inMargin(ui) {
			a.overflow = true
			return
		}
		a.u[i] = ui
		// Columns are sorted within a row, so this takes the lowest index.
		for e := first; e < hi; e++ {
			j := g.Adj[e]
			if c[e] == ui && a.colMate[j] < 0 && live(e) {
				a.rowMate[i], a.rowEdge[i], a.colMate[j] = j, e, i
				break
			}
		}
	}
}

// basicPreprocessing is Basic_preprocessing (book §4.1.2, Algorithm 4.1)
// restricted to existing edges, in the column-first order the book mentions
// as an alternative: column reduction, then row reduction, then each row takes
// its lowest free column of zero reduced cost. It checks each dual price
// against the margin (see margin) as it sets it, before the price is used. If
// one is outside the margin, it sets a.overflow and stops. Every row and
// column has an edge.
func (a *sparse[T]) basicPreprocessing() {
	g, c, u, v := a.g, a.c, a.u, a.v

	seen := make([]bool, a.n) // seen[j] = true if v[j] is set
	for e, j := range g.Adj {
		if !seen[j] {
			seen[j] = true
			v[j] = c[e]
		} else {
			v[j] = min(v[j], c[e])
		}
	}
	for j := range v {
		if !a.inMargin(v[j]) {
			a.overflow = true
			return
		}
	}

	for i := 0; i < a.n; i++ {
		lo, hi := g.Start[i], g.Start[i+1]
		ui := c[lo] - v[g.Adj[lo]]
		for e := lo + 1; e < hi; e++ {
			ui = min(ui, c[e]-v[g.Adj[e]])
		}
		if !a.inMargin(ui) {
			a.overflow = true
			return
		}
		u[i] = ui
		// Columns are sorted within a row, so this takes the lowest index.
		for e := lo; e < hi; e++ {
			j := g.Adj[e]
			if a.colMate[j] < 0 && c[e]-ui-v[j] == 0 {
				a.rowMate[i] = j
				a.rowEdge[i] = e
				a.colMate[j] = i
				break
			}
		}
	}
}

// assign solves and sums the cost of the assignment. Every partial sum has at
// most n terms, each of magnitude at most A, so if n·A fits in T, no partial
// sum overflows, and the additions go unchecked.
//
// Otherwise a partial sum can leave T even when the total fits, since the
// costs can have either sign, so assign adds with intmath.AddWrap and counts
// the carries. By induction on the terms, the exact partial sum is always
// z + carry·2^w, where w is the width of T. Then the exact total lies in T,
// and equals z, exactly when carry = 0: if carry ≥ 1, the total is at least
// minT + 2^w = maxT + 1, and if carry ≤ −1, at most maxT − 2^w = minT − 1.
// |carry| ≤ n, so carry can't overflow.
//
// If a fix has set cold, assign first calls restart, which can find the
// problem infeasible or overflowing.
//
// With a pool, rows in it are left out of the sum and the result. If the pool
// still has spare capacity after solving, more than k edges are required, as
// in the dense kernel (see its assign), and assign returns ap.ErrInfeasible.
func (a *sparse[T]) assign() ([]int, error) {
	if a.cold && !a.infeasible && !a.overflow {
		a.restart()
	}
	if a.infeasible {
		return nil, ap.ErrInfeasible
	}
	if a.overflow {
		return nil, ap.ErrOverflow
	}
	if a.dist == nil {
		a.dist = make([]T, a.cols)
		a.pred = make([]int, a.cols)
		a.done = make([]bool, a.cols)
		for j := range a.dist {
			a.dist[j] = a.maxT
		}
		minT := intmath.MinOf[T]()
		for j, r := range a.fixRow {
			if r >= 0 {
				a.dist[j] = minT
			}
		}
	}
	for s := 0; s < a.n; s++ {
		if a.rowMate[s] < 0 && !a.augment(s) {
			if a.overflow {
				return nil, ap.ErrOverflow
			}
			a.infeasible = true
			return nil, ap.ErrInfeasible
		}
	}

	if a.poolFree > 0 {
		return nil, ap.ErrInfeasible
	}

	var z T
	carry := 0
	for i, e := range a.rowEdge {
		if a.rowMate[i] == a.pool {
			continue
		}
		ce := a.c[e]
		if a.sumFits {
			z += ce
			continue
		}
		var k int
		z, k = intmath.AddWrap(z, ce)
		carry += k
	}
	if carry != 0 {
		a.overflow = true
		return nil, ap.ErrOverflow
	}
	a.z = z

	p := make([]int, a.n)
	copy(p, a.rowMate)
	if a.pool >= 0 {
		for i, j := range p {
			if j == a.pool {
				p[i] = -1
			}
		}
	}
	return p, nil
}

// augment finds a shortest augmenting path from the unassigned row s over
// reduced costs, updates the duals and augments the assignment along the
// path. This is Procedure Shortest_path(s) (book Algorithm 4.9) followed by
// the augmentation of Hungarian_SP (Algorithm 4.10). It returns false, and
// changes nothing, if no unassigned column can be reached from s.
//
// As a departure from the source, augment stops at the first scanned label
// above the cap a.l, and checks that the dual update keeps the dual prices
// within the margin a.b (see margin), which makes the unchecked labels safe.
// If either check fails, augment sets a.overflow and returns false, without
// augmenting. It may then have updated some of the dual prices, but each
// stays within the margin.
//
// As a departure from the source, augment never labels a required column
// (see sparse). Their labels stay minT, so the relaxation's comparison
// rejects them, and the first loop, which doesn't compare, skips them. A
// label of −1 would not do: after the dual prices move, an edge into a
// required column can have negative reduced cost. Every label augment
// computes is at least −(A+2b) > minT (see margin), so none beats minT.
//
// As a departure from the source, the last column may be the pool (see
// sparse), which has no colMate entry. If it has spare capacity, augment
// takes it as the sink. Otherwise scanning it scans every row in the pool,
// each with the pool's label, and records them in pooled for updateDuals. The
// path through the pool moves one row in, pred[pool], and one out, the row
// whose rowMate was the pool, so the pool stays full. One that ends there
// takes a unit of its spare capacity.
func (a *sparse[T]) augment(s int) bool {
	g, c, u, v := a.g, a.c, a.u, a.v
	dist, pred, done := a.dist, a.pred, a.done
	removed, fixed, colMate := a.removed, a.fixRow, a.colMate
	maxT, l := a.maxT, a.l
	h := a.heap[:0]
	touched := a.touched[:0]
	scanned := a.scanned[:0]
	pooled := a.pooled[:0]

	// Label the columns adjacent to s, apart from the required ones. There
	// are no duplicate edges, so each column is labelled once here.
	us := u[s]
	for e := g.Start[s]; e < g.Start[s+1]; e++ {
		if removed != nil && removed[e] {
			continue
		}
		j := g.Adj[e]
		if fixed != nil && fixed[j] >= 0 {
			continue
		}
		d := c[e] - us - v[j]
		dist[j] = d
		pred[j] = s
		touched = append(touched, j)
		h.push(heapItem[T]{d: d, j: int32(j)})
	}

	sink := -1
	var delta T // Length of the shortest augmenting path (δ)
	for h.len() > 0 {
		it := h.pop()
		j := int(it.j)
		if done[j] {
			// Stale entry. A column's label only decreases, so its current
			// entry is popped before any stale one.
			continue
		}
		if it.d > l {
			a.overflow = true
			break
		}
		done[j] = true
		if colMate[j] < 0 {
			if j != a.pool || a.poolFree > 0 {
				sink, delta = j, it.d
				break
			}
			// The full pool: scan each row in it, as below for one row.
			// The pool's own edge gives nd = it.d, which isn't below it.
			for i, mate := range a.rowMate {
				if mate != j {
					continue
				}
				pooled = append(pooled, i)
				d := it.d - u[i]
				for e := g.Start[i]; e < g.Start[i+1]; e++ {
					if removed != nil && removed[e] {
						continue
					}
					k := g.Adj[e]
					if nd := d + c[e] - v[k]; nd < dist[k] {
						if dist[k] == maxT {
							touched = append(touched, k)
						}
						dist[k] = nd
						pred[k] = i
						h.push(heapItem[T]{d: nd, j: int32(k)})
					}
				}
			}
			continue
		}
		scanned = append(scanned, j)

		// Extend the path through row i = colMate[j], whose label is dist[j].
		i := colMate[j]
		d := it.d - u[i]
		for e := g.Start[i]; e < g.Start[i+1]; e++ {
			if removed != nil && removed[e] {
				continue
			}
			// Departure: no test of done[k]. A scanned column k has
			// dist[k] ≤ dist[j] ≤ nd, so the comparison rejects it, as it
			// does a required column, whose label is minT.
			k := g.Adj[e]
			if nd := d + c[e] - v[k]; nd < dist[k] {
				if dist[k] == maxT {
					touched = append(touched, k)
				}
				dist[k] = nd
				pred[k] = i
				h.push(heapItem[T]{d: nd, j: int32(k)})
			}
		}
	}

	if sink >= 0 && !a.updateDuals(s, delta, scanned, pooled) {
		a.overflow = true
		sink = -1
	}

	if sink >= 0 {
		if sink == a.pool {
			a.poolFree--
		}
		// Augment along the path from sink back to s.
		for j := sink; ; {
			i := pred[j]
			if j != a.pool {
				a.colMate[j] = i
			}
			next := a.rowMate[i]
			a.rowMate[i] = j
			a.rowEdge[i] = g.Find(i, j)
			if i == s {
				break
			}
			j = next
		}
	}

	for _, j := range touched {
		dist[j] = maxT
		done[j] = false
	}
	a.heap = h[:0]
	a.touched = touched[:0]
	a.scanned = scanned[:0]
	a.pooled = pooled[:0]
	return sink >= 0
}

// updateDuals raises u[s] by δ and, for each scanned column j, raises
// u[colMate[j]] and lowers v[j] by r = δ − dist[j]. This is the dual update
// of book Algorithm 4.9, with the departures listed on sparse. It returns
// false, leaving the remaining prices unchanged, at the first update that
// would leave the margin a.b. 0 ≤ r ≤ δ, so no check can overflow: b − u[i]
// and v[j] + b lie in [0, 2b].
//
// If the search scanned the full pool, pooled holds its rows: updateDuals
// raises u[i] for each by r = δ − dist[pool], and lowers the pool's price by
// r once, so that each pool edge keeps reduced cost 0.
func (a *sparse[T]) updateDuals(s int, delta T, scanned, pooled []int) bool {
	u, v, b := a.u, a.v, a.b
	if delta > b-u[s] {
		return false
	}
	u[s] += delta
	for _, j := range scanned {
		r := delta - a.dist[j]
		i := a.colMate[j]
		if r > b-u[i] || r > v[j]+b {
			return false
		}
		u[i] += r
		v[j] -= r
	}
	if len(pooled) == 0 {
		return true
	}
	r := delta - a.dist[a.pool]
	if r > v[a.pool]+b {
		return false
	}
	for _, i := range pooled {
		if r > b-u[i] {
			return false
		}
		u[i] += r
	}
	v[a.pool] -= r
	return true
}

// cost returns the objective value, which assign sums without overflow.
func (a *sparse[T]) cost() T {
	return a.z
}

// dualPrices returns the kernel's prices, or with a pool, the prices of the
// k-cardinality dual, mapped as the dense kernel's dualPrices does. None of
// them overflows: u[i], v_p and v[j] lie in the margin, and |δ| ≤ A.
func (a *sparse[T]) dualPrices() (u, v []T, w T) {
	if a.pool < 0 {
		return append([]T(nil), a.u...), append([]T(nil), a.v...), 0
	}
	vp := a.v[a.pool]
	u = make([]T, a.n)
	for i, x := range a.u {
		u[i] = x + vp - a.delta
	}
	return u, append([]T(nil), a.v[:a.pool]...), a.delta - vp
}

// realCols returns the number of columns, without the pool.
func (a *sparse[T]) realCols() int {
	if a.pool >= 0 {
		return a.pool
	}
	return a.cols
}

// live returns the index of edge (i, j), or -1 if it is out of range, missing,
// removed, or a pool edge, which isn't an edge of the caller's problem.
func (a *sparse[T]) live(i, j int) int {
	if j < 0 || j >= a.realCols() {
		return -1
	}
	e := a.g.Find(i, j)
	if e < 0 || (a.removed != nil && a.removed[e]) {
		return -1
	}
	return e
}

// blocked reports whether edge (i, j) is unavailable because row i or column
// j is required by a different edge. i and j must be in range.
func (a *sparse[T]) blocked(i, j int) bool {
	if a.fixCol == nil {
		return false
	}
	ci, rj := a.fixCol[i], a.fixRow[j]
	return (ci >= 0 && ci != j) || (rj >= 0 && rj != i)
}

func (a *sparse[T]) reducedCost(i, j int) (T, bool) {
	e := a.live(i, j)
	if e < 0 || a.blocked(i, j) {
		return 0, false
	}
	return a.c[e] - a.u[i] - a.v[j], true
}

// fix requires edge (i, j) if value is true, and forbids it otherwise. A
// conflict sets infeasible, unless overflow is already set, and changes
// nothing else.
func (a *sparse[T]) fix(i, j int, value bool) {
	if i < 0 || i >= a.n || j < 0 || j >= a.realCols() {
		return
	}
	if value {
		a.require(i, j)
		return
	}
	if a.fixCol != nil && a.fixCol[i] == j {
		a.setConflict()
		return
	}
	if a.blocked(i, j) {
		return // already unavailable; nothing to mark
	}
	a.remove(i, j)
}

// setConflict marks the problem infeasible, unless overflow is already set,
// so that the two are never both set and overflow stays sticky.
func (a *sparse[T]) setConflict() {
	if !a.overflow {
		a.infeasible = true
	}
}

// require requires edge (i, j). It unassigns row i's column and column j's
// row, unless either is already the other, assigns i to j, sets u[i] so that
// the edge has reduced cost 0, and gives column j the label minT if the
// scratch space exists. If i was already assigned to j, then u[i] is
// unchanged, since assigned edges have reduced cost 0.
//
// u[i] = c[e] − v[j] lies in [−(A+b), A+b], so it can't overflow, but it can
// leave the margin, which never changes. So require checks it, and sets
// overflow if it is outside. It does no arithmetic once overflow or
// infeasible is set: overflow may have left a v[j] outside the margin, and
// either flag makes every later solve fail anyway.
func (a *sparse[T]) require(i, j int) {
	if a.fixCol != nil && a.fixCol[i] == j {
		return
	}
	e := a.live(i, j)
	if (a.fixCol != nil && (a.fixCol[i] >= 0 || a.fixRow[j] >= 0)) || e < 0 {
		a.setConflict()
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

	switch k := a.rowMate[i]; {
	case k >= 0 && k == a.pool:
		// Row i leaves the pool, which then has spare capacity, so it is a
		// free column, and needs the free price 0 (see freed).
		a.poolFree++
		a.freed(k)
	case k >= 0 && k != j:
		a.colMate[k] = -1
		a.freed(k)
	}
	if r := a.colMate[j]; r >= 0 && r != i {
		a.rowMate[r] = -1
	}
	a.rowMate[i] = j
	a.rowEdge[i] = e
	a.colMate[j] = i
	a.fixCol[i] = j
	a.fixRow[j] = i
	if a.dist != nil {
		a.dist[j] = intmath.MinOf[T]()
	}

	if a.overflow || a.infeasible {
		return
	}
	if ui := a.c[e] - a.v[j]; a.inMargin(ui) {
		a.u[i] = ui
	} else {
		a.overflow = true
	}
}

// remove marks edge (i, j) removed. If the edge is assigned, it is unassigned,
// so the next solve re-optimizes row i. It is a no-op if the edge is missing
// or already removed.
func (a *sparse[T]) remove(i, j int) {
	e := a.live(i, j)
	if e < 0 {
		return
	}
	if a.removed == nil {
		a.removed = make([]bool, len(a.c))
	}
	a.removed[e] = true
	if a.rowMate[i] == j {
		a.rowMate[i] = -1
		a.colMate[j] = -1
		a.freed(j)
	}
}

// freed is called when a fix unassigns column j, or takes a row out of the
// pool. In a rectangular problem, or one with a pool, the search needs every
// unassigned column to have the same price, 0, which it never changes (see
// sparse). If v[j] ≠ 0, freed sets cold, so that assign calls restart. A
// square problem without a pool reassigns column j, so it needs no rule.
func (a *sparse[T]) freed(j int) {
	if (a.n < a.cols || a.pool >= 0) && a.v[j] != 0 {
		a.cold = true
	}
}

// restart clears the dual prices and the assignment, keeping the removed and
// required edges, and starts again from rowReduction. Each required edge
// (i, j) is reassigned with u[i] = c(i, j), its reduced cost 0 at v[j] = 0,
// which restart checks against the margin. assign calls it after a fix frees
// a column with a price other than 0, which only happens in a rectangular
// problem (see freed).
//
// This is the design's simple rule for such fixes: re-solve from scratch.
// Afterwards v = 0, so every free column has price 0, as the search needs;
// every other row has its smallest available cost as u[i], so the prices are
// feasible; and every required edge has reduced cost 0. Unlike
// initializeRect, it skips Augmenting_row_reduction, which knows nothing of
// removed or required edges. A row left with no available edge sets
// infeasible (see rowReduction). The labels of required columns stay minT.
// With a pool, it empties the pool and starts from poolStart instead.
func (a *sparse[T]) restart() {
	a.cold = false
	a.clear()
	for i, j := range a.fixCol {
		if j < 0 {
			continue
		}
		e := a.g.Find(i, j)
		if !a.inMargin(a.c[e]) {
			a.overflow = true
			return
		}
		a.u[i], a.rowMate[i], a.rowEdge[i], a.colMate[j] = a.c[e], j, e, i
	}
	if a.pool >= 0 {
		a.poolStart()
	} else {
		a.rowReduction()
	}
}

// original returns the edges, removed ones included and pool edges left out,
// in kernel orientation. removed only marks edges, so it needs no undo log.
func (a *sparse[T]) original() problem[T] {
	cols := a.realCols()
	edges := make([]ap.Edge[T], 0, len(a.c))
	for i := range a.n {
		for e := a.g.Start[i]; e < a.g.Start[i+1]; e++ {
			if j := a.g.Adj[e]; j < cols {
				edges = append(edges, ap.Edge[T]{U: i, V: j, Cost: a.c[e]})
			}
		}
	}
	return problem[T]{rows: a.n, cols: cols, edges: edges}
}

// copy shares the graph and costs, which are never modified, and clones the
// removals, the requirements and the primal and dual solution. Scratch space
// is allocated by the copy's first call to assign, which labels the required
// columns.
func (a *sparse[T]) copy() kernel[T] {
	var removed []bool
	if a.removed != nil {
		removed = append([]bool(nil), a.removed...)
	}
	var fixCol, fixRow []int
	if a.fixCol != nil {
		fixCol = append([]int(nil), a.fixCol...)
		fixRow = append([]int(nil), a.fixRow...)
	}
	return &sparse[T]{
		maxT:       a.maxT,
		n:          a.n,
		cols:       a.cols,
		pool:       a.pool,
		poolFree:   a.poolFree,
		delta:      a.delta,
		b:          a.b,
		l:          a.l,
		overflow:   a.overflow,
		sumFits:    a.sumFits,
		cold:       a.cold,
		z:          a.z,
		g:          a.g,
		c:          a.c,
		removed:    removed,
		fixCol:     fixCol,
		fixRow:     fixRow,
		u:          append([]T(nil), a.u...),
		v:          append([]T(nil), a.v...),
		rowMate:    append([]int(nil), a.rowMate...),
		rowEdge:    append([]int(nil), a.rowEdge...),
		colMate:    append([]int(nil), a.colMate...),
		infeasible: a.infeasible,
	}
}

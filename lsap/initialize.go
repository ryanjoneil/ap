package lsap

import "github.com/ryanjoneil/ap/internal/intmath"

// initialize finds a partial assignment and feasible dual prices that satisfy
// complementary slackness. It uses Jonker and Volgenant's preprocessing (see
// preprocess), then the second phase of three edge preprocessing on the rows
// still unassigned, and three edge preprocessing alone if preprocess fails. It
// expects u and v to be 0, and f, fBar and p to be −1.
//
// Departure from the source: APC uses three edge preprocessing alone. The
// second phase matters where costs tie: Augmenting_row_reduction leaves a row
// it displaces at a tie unassigned, and on the two-cost class it leaves nearly
// every row so, where three edge preprocessing leaves almost none.
func (a *dense[T]) initialize() {
	if a.preprocess() {
		for i := range a.n {
			a.p[i] = 0 // Every row's columns are yet to be examined.
		}
		a.initializePhase2() // u[i] is already set, so no check fails.
		return
	}
	for i := range a.n {
		a.u[i], a.v[i] = 0, 0
		a.f[i], a.fBar[i], a.p[i] = -1, -1, -1
	}
	a.threeEdgePreprocessing()
}

// preprocess is Jonker and Volgenant's preprocessing as the book gives it
// (§4.4.4), from
//
//	Roy Jonker and Anton Volgenant.
//	"A shortest augmenting path algorithm for dense and sparse linear
//	assignment problems."
//	Computing 38 (1987): 325-340.
//
// book reference [408]. It is the sparse kernel's preprocess on a complete
// matrix; see that for the steps and the departures, apart from the one for
// rows with a single column, which a dense problem with n ≥ 2 doesn't have.
// It returns true if it succeeds, and otherwise leaves the duals and the
// assignment for the caller to reset. It uses c, pi and p as scratch space,
// which path sets before it reads them, so that it allocates nothing.
func (a *dense[T]) preprocess() bool {
	n, u, v := a.n, a.u, a.v

	// Column reduction. Rows are scanned in order, so a strict comparison
	// keeps the lowest row among ties.
	minRow := a.c // minRow[j] = row of smallest cost in column j
	for j := range n {
		v[j], minRow[j] = a.a[0][j], 0
	}
	for i := 1; i < n; i++ {
		for j, cij := range a.a[i] {
			if cij < v[j] {
				v[j], minRow[j] = cij, i
			}
		}
	}
	for j := n - 1; j >= 0; j-- {
		if !a.inMargin(v[j]) {
			return false
		}
		if i := minRow[j]; a.f[i] < 0 {
			a.f[i], a.fBar[j] = j, i
		}
	}

	// Reduction transfer. Every reduced cost is nonnegative, so the minimum
	// c* is too, and v[f] − c* lies in [−(A+2b), b] and can't overflow.
	for i := range n {
		f := a.f[i]
		if f < 0 || n == 1 {
			continue
		}
		var cStar T
		found := false
		for j, cij := range a.a[i] {
			if j != f {
				if r := cij - v[j]; !found || r < cStar {
					cStar, found = r, true
				}
			}
		}
		if !a.inMargin(v[f] - cStar) {
			return false
		}
		v[f] -= cStar
	}

	for range 2 {
		if !a.augmentingRowReduction() {
			return false
		}
	}

	for i := range n {
		var ui T
		if j := a.f[i]; j >= 0 {
			ui = a.a[i][j] - v[j]
		} else {
			ui = a.a[i][0] - v[0]
			for j := 1; j < n; j++ {
				ui = min(ui, a.a[i][j]-v[j])
			}
		}
		if !a.inMargin(ui) {
			return false
		}
		u[i] = ui
	}
	return true
}

// augmentingRowReduction is the sparse kernel's augmentingRowReduction
// (Algorithm 4.13) on a complete matrix, with u implicit. It returns false if
// a dual price would leave the margin. A 1×1 problem has no second column, and
// column reduction already assigns its row; a rectangular one has at least
// two columns.
//
// As a departure from the source, it stops after 4n row scans, leaving any
// rows still unassigned to initializePhase2, in a square problem, and the
// solve. On geometric costs the displacement chains are long: uncapped, at
// n = 1,000 it makes about 88n row scans and takes longer than the whole solve
// does without it. The cap of 4n keeps the gain on uniform costs; see
// bench/RESULTS.md.
func (a *dense[T]) augmentingRowReduction() bool {
	n, v := a.n, a.v
	free := a.p[:0] // Rows unassigned when it starts
	for i, j := range a.f {
		if j < 0 {
			free = append(free, i)
		}
	}
	scans := 4 * n
	for _, i := range free {
		for range n {
			if scans == 0 {
				return true
			}
			scans--
			f, s := -1, -1
			var uf, us T
			for j, cij := range a.a[i] {
				r := cij - v[j]
				if f < 0 || r < uf {
					s, us = f, uf
					f, uf = j, r
				} else if s < 0 || r < us {
					s, us = j, r
				}
			}

			j, tie := f, false
			if uf < us {
				vf, ok := intmath.Sub(a.a[i][f], us)
				if !ok || !a.inMargin(vf) {
					return false
				}
				v[f] = vf
			} else {
				tie = true
				if a.fBar[f] >= 0 {
					j = s
				}
			}

			r := a.fBar[j]
			a.f[i], a.fBar[j] = j, i
			if r >= 0 {
				a.f[r] = -1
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
// rowReduction alone. It expects u and v to be 0, and f and fBar to be −1.
//
// As a departure from the source, which runs Augmenting_row_reduction after
// column reduction and Reduction_transfer on a square matrix, it runs here
// after row reduction on a rectangular one. It still keeps every free column
// at price 0, as path needs (see solve): it lowers v[j] only for the column j
// it assigns, and assigned columns stay assigned. One pass solves the rectangular benchmarks 7–41%
// faster than rowReduction alone; see bench/RESULTS.md.
//
// A problem with a pool starts from rowReduction alone. Augmenting_row_reduction
// knows nothing of the pool's capacity: it would assign rows to it through
// fBar, which the pool doesn't keep, and lower its price while it has spare
// capacity, which would break the free price that path needs.
func (a *dense[T]) initializeRect() {
	if a.rowReduction(); a.overflow || a.pool >= 0 {
		return
	}
	if a.augmentingRowReduction() && a.setRowPrices() {
		return
	}
	for i := range a.n {
		a.u[i], a.f[i] = 0, -1
	}
	for j := range a.cols {
		a.v[j], a.fBar[j] = 0, -1
	}
	a.rowReduction()
}

// setRowPrices sets u[i] = a[i][f[i]] − v[f[i]] for each assigned row, and the
// smallest reduced cost in the row for each unassigned one, as the end of
// preprocess does. It returns false if one is outside the margin.
func (a *dense[T]) setRowPrices() bool {
	v := a.v
	for i, row := range a.a {
		var ui T
		if j := a.f[i]; j >= 0 {
			ui = row[j] - v[j]
		} else {
			ui = row[0] - v[0]
			for j := 1; j < len(row); j++ {
				ui = min(ui, row[j]-v[j])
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
// has price 0, as path needs (see solve). It skips required rows and columns,
// which restart has already assigned. It sets overflow, and stops, if some
// u[i] is outside the margin.
//
// Column reduction, which starts a square problem (see preprocess and
// initializePhase1), would set a free column's price to its column minimum,
// so a rectangular problem starts from the row reduction of Basic_preprocessing
// (book §4.1.2, Algorithm 4.1) instead.
//
// With a pool, every row's smallest cost is δ, on its pool edge, since δ is
// below every real cost. So rowReduction sets each u[i] = δ, and assigns rows
// to the pool, in order, until it is full; the rest stay unassigned.
func (a *dense[T]) rowReduction() {
	fixRow := a.fixRow // nil if no column is required
	for i, row := range a.a {
		if a.fixCol != nil && a.fixCol[i] >= 0 {
			continue
		}
		first := true
		var ui T
		for j, cij := range row {
			if (first || cij < ui) && (fixRow == nil || fixRow[j] < 0) {
				first, ui = false, cij
			}
		}
		if !a.inMargin(ui) {
			a.overflow = true
			return
		}
		a.u[i] = ui
		for j, cij := range row {
			if cij != ui || (fixRow != nil && fixRow[j] >= 0) {
				continue
			}
			if j == a.pool {
				if a.poolFree > 0 {
					a.f[i] = j
					a.poolFree--
					break
				}
				continue
			}
			if a.fBar[j] < 0 {
				a.f[i], a.fBar[j] = j, i
				break
			}
		}
	}
}

// threeEdgePreprocessing finds a partial assignment and feasible dual prices
// that satisfy complementary slackness. It is three edge preprocessing (book
// §4.4.4, Algorithm 4.11), as coded in APC by Carpaneto, Martello, and Toth
// (1988).
//
// As a departure from the source, it checks each dual price against the
// margin a.b (see margin) as it sets it, before the price is used. If one is
// outside the margin, threeEdgePreprocessing sets a.overflow and stops. These
// checks are redundant, since assign rechecks every dual price before
// solving, and a price outside the margin stays in u or v. They stop it early,
// so that it does no arithmetic with a price outside the margin.
func (a *dense[T]) threeEdgePreprocessing() {
	if a.initializePhase1() {
		a.initializePhase2()
	}
}

// initializePhase1 sets each v[j] to the smallest cost in column j, and
// assigns that row to column j if the row is still unassigned. It returns
// false if some v[j] is outside the margin.
func (a *dense[T]) initializePhase1() bool {
	for j := 0; j < a.n; j++ {
		r := a.minRow(j)
		if !a.inMargin(a.a[r][j]) {
			a.overflow = true
			return false
		}
		a.v[j] = a.a[r][j]
		if a.f[r] < 0 {
			a.fBar[j] = r
			a.f[r] = j
			a.u[r] = 0
			a.p[r] = j + 1
		}
	}
	return true
}

// initializePhase2 sets u[i] for each unassigned row i, and tries to assign i,
// reassigning one row if needed. It stops if some u[i] is outside the margin.
func (a *dense[T]) initializePhase2() {
	for i := 0; i < a.n; i++ {
		if a.f[i] >= 0 {
			continue
		}

		// Determine value of U[i].
		j := a.minCol(i)
		ui := a.a[i][j] - a.v[j]
		if !a.inMargin(ui) {
			a.overflow = true
			return
		}
		a.u[i] = ui

		assign := a.fBar[j] < 0
		for !assign && j < a.n {
			if a.a[i][j]-a.u[i]-a.v[j] == 0 {
				r := a.fBar[j]
				if r < 0 {
					break
				}
				k := a.p[r]

				for !assign && k < a.n {
					if r >= 0 &&
						k >= 0 &&
						a.fBar[k] < 0 &&
						a.a[r][k]-a.u[r]-a.v[k] == 0 {

						assign = true
						a.f[r] = k
						a.fBar[k] = r

					} else {
						k++
					}
				}

				// Note: The paper sets p[r] = k+1, but the FORTRAN code
				//       sets p[r] = n. We use the latter as our standard.
				a.p[r] = a.n
			}

			if !assign {
				j++
			}
		}

		if assign {
			a.f[i] = j
			a.fBar[j] = i
			a.p[i] = j + 1
		}
	}
}

func (a *dense[T]) minRow(j int) int {
	first := true
	var minVal T
	minRow := 0

	for i := 0; i < a.n; i++ {
		if first || a.a[i][j] < minVal || (a.a[i][j] == minVal && a.f[i] < 0) {
			first = false
			minVal = a.a[i][j]
			minRow = i
		}
	}

	return minRow
}

func (a *dense[T]) minCol(i int) int {
	first := true
	var minVal T
	minCol := 0

	for j := 0; j < a.n; j++ {
		if first ||
			a.a[i][j]-a.v[j] < minVal ||
			a.a[i][j]-a.v[j] == minVal && a.fBar[j] < 0 {

			first = false
			minVal = a.a[i][j] - a.v[j]
			minCol = j
		}
	}

	return minCol
}

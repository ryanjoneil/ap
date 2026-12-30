package lsap

// solve updates f, fBar, u and v to the optimal LSAP solution. It is the main
// loop of Hungarian_3 (book §4.2.2, Algorithm 4.5) as coded in APC by
// Carpaneto, Martello, and Toth (1988). It stops early if path sets
// a.overflow. As a departure from APC, it doesn't compute the objective value;
// assign does that without overflow.
//
// As a departure from APC, the problem may have more columns than rows, the
// rectangular LSAP of book §5.4.4, and solve assigns every row. Its dual has
// v[j] ≤ 0, with v[j] = 0 on every free column, and the search treats the free
// columns alike, stopping at the first it reaches. That needs every free
// column to have the same price, and it keeps them at 0: path lowers v[j] only
// for labelled columns, and it labels a free column only to end the path at
// it, after which it is assigned. Assigned columns stay assigned, so their
// prices only fall, from 0. rowReduction starts with v = 0, and restart
// starts again when a fix frees a column with v[j] ≠ 0.
//
// With a pool (see dense), the pool is a free column while it has spare
// capacity, and path ends on reaching it, so its price stays 0. Once it is
// full, it is an assigned column, whose price can fall; poolStart may start
// it full at a price below 0. Rows leave it only by augmenting through it,
// which keeps it full, or by require, which restarts if its price is not 0.
func (a *dense[T]) solve() {
	for i := 0; i < a.n; i++ {
		if a.f[i] < 0 {
			j := a.path(i)
			if j < 0 {
				return
			}
			a.increase(i, j)
		}
	}
}

// path grows an alternating tree from the unassigned row i, updating the dual
// prices, until it reaches an unassigned column, which it returns. It is
// Procedure Augment(k) (book §4.2.2, Algorithm 4.4). Where the book picks any
// labelled, unscanned column, path picks the one with the lowest index.
//
// As a departure from the source, path checks that each dual update keeps the
// dual prices within the margin a.b (see margin), which makes the unchecked
// reduced costs in its inner loop safe. If an update would leave the margin,
// path sets a.overflow and returns −1 without making it.
//
// As a departure from the source, path removes every required column from uc
// before the search starts, so it never labels one, and never reaches a
// required row, whose only way in is its required column (see dense). The
// dual update skips required columns, so it leaves their v[j] and pi[j]
// alone.
//
// As a departure from the source, the last column may be the pool (see
// dense). If it has spare capacity, path returns it as it would a free
// column. Otherwise labelling it labels every row in the pool, each at reduced
// cost 0 on its pool edge, so several rows join lr at once. The top of the
// loop scans only the last row of lr, as the source does, so path scans the
// others at once, in the cold helper scanRow, which keeps the loop that every
// square problem runs in the source's shape.
func (a *dense[T]) path(i int) int {
	// Vector of labelled rows. It has at most n entries, so it fits in p, which
	// nothing needs after initialize.
	lr := append(a.p[:0], i)
	a.uc = resize(a.uc, a.cols)
	uc := a.uc        // uc[j] = true if column j is unlabelled
	fixed := a.fixRow // fixed[j] ≥ 0 if column j is required; nil if none is

	for j := 0; j < a.cols; j++ {
		uc[j] = true
		a.pi[j] = a.maxT
	}
	for j, r := range fixed {
		if r >= 0 {
			uc[j] = false
		}
	}

	for {
		r := lr[len(lr)-1]

		// Locals: otherwise the loop reloads each through a, and its speed
		// is layout-sensitive.
		ar, ur, v, pi, c := a.a[r], a.u[r], a.v, a.pi, a.c
		for j := range uc {
			if !uc[j] {
				continue
			}
			val := ar[j] - ur - v[j]
			if val < pi[j] {
				pi[j] = val
				c[j] = r
			}
		}

		found := false
		for j := 0; j < a.cols; j++ {
			if uc[j] && a.pi[j] == 0 {
				found = true
				break
			}
		}

		if !found {
			// d = min { pi[j] | j in uc }
			first := true
			var d T
			for j := 0; j < a.cols; j++ {
				if !uc[j] {
					continue
				}
				if first || a.pi[j] < d {
					first = false
					d = a.pi[j]
				}
			}

			// d ≥ 0, so u only rises and v only falls. Neither check can
			// overflow, since b − u[h] and v[j] + b lie in [0, 2b].
			for _, h := range lr {
				if d > a.b-a.u[h] {
					a.overflow = true
					return -1
				}
				a.u[h] += d
			}

			// The columns with pi[j] == 0 are the labelled ones, apart from
			// the required ones, which are skipped. Every unlabelled column
			// has pi[j] ≥ d, as d is their minimum, so pi[j] − d ≥ 0.
			for j := 0; j < a.cols; j++ {
				if fixed != nil && fixed[j] >= 0 {
					continue
				}
				if a.pi[j] == 0 {
					if d > a.v[j]+a.b {
						a.overflow = true
						return -1
					}
					a.v[j] -= d
				} else {
					a.pi[j] -= d
				}
			}
		}

		// j = first column in { k in uc | pi[k] = 0 }
		j := -1
		for k := 0; k < a.cols; k++ {
			if uc[k] && a.pi[k] == 0 {
				j = k
				break
			}
		}

		switch {
		case j < 0:
		case j == a.pool:
			if a.poolFree > 0 {
				return j
			}
			uc[j] = false
			first := len(lr)
			for h, fh := range a.f {
				if fh == j {
					lr = append(lr, h)
				}
			}
			// The top of the loop scans the last row; scan the others now.
			for _, r := range lr[first : len(lr)-1] {
				a.scanRow(r, uc)
			}
		case a.fBar[j] >= 0:
			lr = append(lr, a.fBar[j])
			uc[j] = false
		default:
			return j
		}
	}
}

// increase augments the assignment along the path from row i to column j
// found by path (the repeat loop of book Algorithm 4.5).
//
// As a departure from the source, the path may pass through the pool, or end
// there (see path). The pool keeps no fBar entry: the rows in it are those
// with f[l] = pool, and a row leaves it when f[l] changes. A path that ends at
// the pool takes one unit of its spare capacity, and one that passes through
// it moves one row in and one out.
func (a *dense[T]) increase(i, j int) {
	if j == a.pool {
		a.poolFree--
	}
	for {
		l := a.c[j]
		if j != a.pool {
			a.fBar[j] = l
		}
		k := a.f[l]
		a.f[l] = j
		j = k

		if l == i {
			break
		}
	}
}

// scanRow scans labelled row r, as the top of path's loop does, for each
// pooled row but the last when path labels the pool.
func (a *dense[T]) scanRow(r int, uc []bool) {
	ar, ur, v, pi, c := a.a[r], a.u[r], a.v, a.pi, a.c
	for j := range uc {
		if !uc[j] {
			continue
		}
		val := ar[j] - ur - v[j]
		if val < pi[j] {
			pi[j] = val
			c[j] = r
		}
	}
}

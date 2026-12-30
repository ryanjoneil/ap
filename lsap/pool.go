package lsap

import (
	"cmp"
	"slices"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/intmath"
)

// This file holds the pool logic that the dense and sparse kernels share
// (see dense for the construction). pool is the pool's column index, or −1 if
// there is none.

// realCols returns the number of columns without the pool, given cols, the
// number with it.
func realCols(cols, pool int) int {
	if pool >= 0 {
		return pool
	}
	return cols
}

// matchOf returns a fresh copy of mate, the column of each row, with every
// row in the pool reported as unassigned, −1.
func matchOf(mate []int, pool int) []int {
	// make and copy, not slices.Clone: Clone's append goes through growslice,
	// which costs qap's search, which solves once per node, about 0.5%.
	p := make([]int, len(mate))
	copy(p, mate)
	if pool >= 0 {
		for i, j := range p {
			if j == pool {
				p[i] = -1
			}
		}
	}
	return p
}

// kDuals returns fresh copies of the kernel's prices u and v, and W, mapped
// to the k-cardinality dual if there is a pool of price v[pool] and cost δ:
// u[i] + v_p − δ for each row, v[j] for each real column, and w = δ − v_p.
// See dense's dualPrices for why they are optimal and don't overflow.
func kDuals[T ap.Integer](u, v []T, pool int, delta T) (ku, kv []T, w T) {
	if pool < 0 {
		return slices.Clone(u), slices.Clone(v), 0
	}
	vp := v[pool]
	ku = make([]T, len(u))
	for i, x := range u {
		ku[i] = x + vp - delta
	}
	return ku, slices.Clone(v[:pool]), delta - vp
}

// poolBound is the common part of the kernels' poolStart. rows are the rows
// that aren't required, with rho[i] the smallest real cost of row i; free is
// the pool's spare capacity. It sorts rows by rho, largest first, stably, and
// returns the number of them that go into the pool and the bound B: the
// smallest rho among them if the pool fills and both B and δ − B lie within
// the margin, and δ otherwise.
func poolBound[T ap.Integer](rows []int, rho []T, free int, delta T, inMargin func(T) bool) (in int, bound T) {
	slices.SortStableFunc(rows, func(x, y int) int { return cmp.Compare(rho[y], rho[x]) })
	in = min(free, len(rows))
	bound = delta
	if in > 0 && in == free {
		b := rho[rows[in-1]]
		if vp, ok := intmath.Sub(delta, b); ok && inMargin(b) && inMargin(vp) {
			bound = b
		}
	}
	return in, bound
}

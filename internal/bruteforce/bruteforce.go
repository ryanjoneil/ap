// Package bruteforce provides exhaustive reference solvers for testing the
// exact solvers in this module on small instances.
//
// A mask ok restricts the allowed edges: ok == nil allows every edge, and
// ok[i][j] == false forbids the edge from row i to column j.
package bruteforce

import "slices"

// MinSum returns the minimum total cost of any assignment of the square cost
// matrix c that uses only allowed edges. feasible is false if no such
// assignment exists.
func MinSum(c [][]int64, ok [][]bool) (best int64, feasible bool) {
	return search(c, ok, func(acc, cost int64) int64 { return acc + cost })
}

// MinMax returns the minimum, over all assignments of the square cost matrix
// c that use only allowed edges, of the largest edge cost in the assignment.
// feasible is false if no such assignment exists.
func MinMax(c [][]int64, ok [][]bool) (best int64, feasible bool) {
	return search(c, ok, func(acc, cost int64) int64 { return max(acc, cost) })
}

// MinSumK returns the least total cost of k pairs in distinct rows and
// distinct columns of the rectangular cost matrix c, using only allowed edges.
// feasible is false if no such k pairs exist.
func MinSumK(c [][]int64, ok [][]bool, k int) (best int64, feasible bool) {
	if len(c) == 0 {
		return 0, k == 0
	}
	used := make([]bool, len(c[0]))

	var rec func(i, left int, acc int64)
	rec = func(i, left int, acc int64) {
		if left == 0 {
			if !feasible || acc < best {
				best, feasible = acc, true
			}
			return
		}
		if len(c)-i < left {
			return
		}
		rec(i+1, left, acc) // Skip row i.
		for j := range c[i] {
			if used[j] || (ok != nil && !ok[i][j]) {
				continue
			}
			used[j] = true
			rec(i+1, left-1, acc+c[i][j])
			used[j] = false
		}
	}

	rec(0, k, 0)
	return best, feasible
}

// MaxMatching returns the size of a maximum matching in the bipartite graph
// with len(ok) rows and len(ok[0]) columns, where row i and column j are
// adjacent if ok[i][j] is true.
func MaxMatching(ok [][]bool) int {
	if len(ok) == 0 {
		return 0
	}
	used := make([]bool, len(ok[0]))

	var rec func(i int) int
	rec = func(i int) int {
		if i == len(ok) {
			return 0
		}
		best := rec(i + 1) // Leave row i unmatched.
		for j, allowed := range ok[i] {
			if allowed && !used[j] {
				used[j] = true
				best = max(best, 1+rec(i+1))
				used[j] = false
			}
		}
		return best
	}

	return rec(0)
}

// AllSums returns the total cost of every assignment of the square cost
// matrix c that uses only allowed edges, sorted in ascending order. It
// returns nil if no such assignment exists.
func AllSums(c [][]int64, ok [][]bool) []int64 {
	var sums []int64
	enumerate(c, ok, func(acc, cost int64) int64 { return acc + cost }, func(total int64) {
		sums = append(sums, total)
	})
	slices.Sort(sums)
	return sums
}

// search enumerates every assignment of c that uses only allowed edges,
// combining edge costs with combine, and returns the smallest result.
func search(
	c [][]int64,
	ok [][]bool,
	combine func(acc, cost int64) int64,
) (best int64, feasible bool) {
	enumerate(c, ok, combine, func(total int64) {
		if !feasible || total < best {
			best, feasible = total, true
		}
	})
	return best, feasible
}

// enumerate calls visit with the combined cost of every assignment of c that
// uses only allowed edges, where combine folds each edge cost into the total.
func enumerate(
	c [][]int64,
	ok [][]bool,
	combine func(acc, cost int64) int64,
	visit func(total int64),
) {
	n := len(c)
	used := make([]bool, n)

	var rec func(i int, acc int64)
	rec = func(i int, acc int64) {
		if i == n {
			visit(acc)
			return
		}
		for j := range n {
			if used[j] || (ok != nil && !ok[i][j]) {
				continue
			}
			used[j] = true
			if i == 0 {
				rec(i+1, c[i][j])
			} else {
				rec(i+1, combine(acc, c[i][j]))
			}
			used[j] = false
		}
	}

	rec(0, 0)
}

// MinQAP returns the minimum of ∑_i ∑_k a[i][k]·b[φ(i)][φ(k)] + ∑_i c[i][φ(i)]
// over the permutations φ that agree with fixed, where fixed[i] is the column
// required for row i, or -1 for any. A nil c means no linear costs. feasible is
// false if fixed requires one column twice.
func MinQAP(a, b, c [][]int64, fixed []int) (best int64, feasible bool) {
	n := len(a)
	ok := make([][]bool, n)
	phi := make([][]int64, n) // phi[i][j] = j, so that visits see the permutation.
	for i := range ok {
		ok[i] = make([]bool, n)
		phi[i] = make([]int64, n)
		for j := range ok[i] {
			ok[i][j] = fixed[i] < 0 || fixed[i] == j
			phi[i][j] = int64(j)
		}
	}
	// Pack each permutation into one integer, n digits in base n.
	pack := func(acc, j int64) int64 { return acc*int64(n) + j }
	p := make([]int64, n)
	enumerate(phi, ok, pack, func(code int64) {
		for i := n - 1; i >= 0; i-- {
			p[i], code = code%int64(n), code/int64(n)
		}
		var z int64
		for i := range n {
			for k := range n {
				z += a[i][k] * b[p[i]][p[k]]
			}
			if c != nil {
				z += c[i][p[i]]
			}
		}
		if !feasible || z < best {
			best, feasible = z, true
		}
	})
	return best, feasible
}

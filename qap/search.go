package qap

import (
	"cmp"
	"context"
	"slices"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/intmath"
	"github.com/ryanjoneil/ap/lsap"
)

// search is a depth-first branch-and-bound over partial permutations (book
// §8.1.2). Each node bounds its partial solution with the Gilmore-Lawler bound.
// If the bound doesn't rule the node out, the search branches on one facility,
// with a child for each free location, or on one location, with a child for
// each unplaced facility (Mautor and Roucairol [504]).
//
// Several searches can share the tree through a pool, each in its own goroutine.
type search[T ap.Integer] struct {
	q    *QAP[T]
	pool *pool[T]
	open T // Smallest bound of a subtree left unfinished when stopped.

	phi, inv []int // phi[i] = location of facility i, and its inverse; -1 if none.
	fixed    T     // Cost of the placed facilities among themselves.

	// linear[i*n+j] is the cost of placing i at j, counting its own linear and
	// diagonal costs and its costs with the placed facilities, in both
	// directions. It is kept up to date for unplaced i and free j only.
	linear []T

	// byA[i*(n-1):] lists the other facilities k by increasing a[i][k], and
	// byB[j*(n-1):] the other locations l by decreasing b[j][l], so that
	// relax needn't sort.
	byA, byB []int

	// Set by relax.
	rows, cols   []int // Unplaced facilities and free locations, in order.
	lsap         lsap.LSAP[T]
	relaxed      ap.Permutation
	sortedA      []T
	sortedB      []T
	costs        [][]T
	candidate    ap.Permutation
	costsBacking []T

	// Used by branch.
	count    []int
	total    []float64
	children []child[T] // Those of every node on the current path.
}

// child is the placement of facility i at location j. rc is its reduced cost,
// a lower bound on how much it adds to its parent's bound.
type child[T ap.Integer] struct {
	i, j int
	rc   T
}

func newSearch[T ap.Integer](q *QAP[T]) *search[T] {
	n := q.n
	s := &search[T]{
		q:            q,
		open:         intmath.MaxOf[T](),
		phi:          make([]int, n),
		inv:          make([]int, n),
		linear:       make([]T, n*n),
		byA:          make([]int, 0, n*(n-1)),
		byB:          make([]int, 0, n*(n-1)),
		costs:        make([][]T, n),
		costsBacking: make([]T, n*n),
		candidate:    make(ap.Permutation, n),
		count:        make([]int, 2*n),
		total:        make([]float64, 2*n),
	}
	for i := range n {
		s.phi[i], s.inv[i] = -1, -1
		for j := range n {
			s.linear[i*n+j] = q.c[i*n+j] + q.a[i*n+i]*q.b[j*n+j]
		}
		for k := range n {
			if k != i {
				s.byA = append(s.byA, k)
				s.byB = append(s.byB, k)
			}
		}
		slices.SortFunc(s.byA[i*(n-1):], func(k, l int) int { return cmp.Compare(q.a[i*n+k], q.a[i*n+l]) })
		slices.SortFunc(s.byB[i*(n-1):], func(k, l int) int { return cmp.Compare(q.b[i*n+l], q.b[i*n+k]) })
	}
	return s
}

// node searches the subtree of the current partial solution. Every solution in
// it costs at least bound.
func (s *search[T]) node(ctx context.Context, bound T) error {
	q := s.q
	err := ctx.Err()
	if err == nil && s.pool.stopped.Load() {
		err = errStopped
	}
	if err == nil {
		err = s.relax()
	}
	if err != nil {
		s.open = min(s.open, bound)
		return err
	}

	// The relaxation's assignment completes the partial solution.
	copy(s.candidate, s.phi)
	for r, c := range s.relaxed {
		s.candidate[s.rows[r]] = s.cols[c]
	}
	if z := q.evaluate(s.candidate); z < s.pool.best() {
		s.pool.improve(s.candidate, z)
	}

	z := s.fixed + s.lsap.Cost()
	unplaced := len(s.rows)
	if unplaced <= 1 || z > s.pool.best()-q.step {
		return nil
	}
	bound = max(bound, z)
	start := len(s.children)
	children := s.branch(s.pool.best() - q.step - z)
	defer func() { s.children = s.children[:start] }()
	for x := 0; x < len(children); x++ {
		// The cost may have improved since the branching.
		c := children[x]
		if c.rc > s.pool.best()-q.step-z {
			break
		}
		if unplaced >= minHandOver && x+1 < len(children) && s.pool.hungry() {
			s.handOver(children[x+1:], bound, z)
			children = children[:x+1]
		}
		s.place(c.i, c.j)
		err := s.node(ctx, max(bound, z+c.rc))
		s.unplace(c.i, c.j)
		if err != nil {
			// That child recorded what it left open. Of those not yet
			// searched, the next has the smallest bound.
			if x+1 < len(children) {
				s.open = min(s.open, max(bound, z+children[x+1].rc))
			}
			return err
		}
	}
	return nil
}

// handOver gives children of the current node to the pool. bound and z are the
// node's, as in node.
func (s *search[T]) handOver(children []child[T], bound, z T) {
	phi := slices.Clone(s.phi)
	tasks := make([]task[T], len(children))
	for x, c := range children {
		tasks[x] = task[T]{phi: phi, i: c.i, j: c.j, bound: max(bound, z+c.rc)}
	}
	s.pool.put(tasks)
}

// subtree searches the subtree of t. The search must have nothing placed, and
// has nothing placed afterwards, unless it returns an error.
func (s *search[T]) subtree(ctx context.Context, t task[T]) error {
	for i, j := range t.phi {
		if j >= 0 {
			s.place(i, j)
		}
	}
	if t.i >= 0 {
		s.place(t.i, t.j)
	}
	if err := s.node(ctx, t.bound); err != nil {
		return err
	}
	if t.i >= 0 {
		s.unplace(t.i, t.j)
	}
	for i, j := range slices.Backward(t.phi) {
		if j >= 0 {
			s.unplace(i, j)
		}
	}
	return nil
}

// relax computes the Gilmore-Lawler bound of the current partial solution (book
// §7.5.1, equation 7.67), which is fixed plus the cost of the linear assignment
// problem left in lsap. There, the cost of placing i at j is linear[i, j] plus
// the least possible cost of i with the other unplaced facilities: the smallest
// scalar product of i's flows and j's distances, with the flows in increasing
// order and the distances in decreasing order.
func (s *search[T]) relax() error {
	n := s.q.n
	s.rows, s.cols = s.rows[:0], s.cols[:0]
	for i := range n {
		if s.phi[i] < 0 {
			s.rows = append(s.rows, i)
		}
		if s.inv[i] < 0 {
			s.cols = append(s.cols, i)
		}
	}

	s.sortedA = gather(s.sortedA[:0], s.q.a, s.byA, s.rows, s.phi)
	s.sortedB = gather(s.sortedB[:0], s.q.b, s.byB, s.cols, s.inv)
	m := len(s.rows)
	for r, i := range s.rows {
		as := s.sortedA[r*(m-1) : (r+1)*(m-1)]
		row := s.costsBacking[r*m : (r+1)*m]
		for c, j := range s.cols {
			z := s.linear[i*n+j]
			bs := s.sortedB[c*(m-1):][:len(as)]
			for t, x := range as {
				z += x * bs[t]
			}
			row[c] = z
		}
		s.costs[r] = row
	}

	if err := s.lsap.Reset(s.costs[:m]); err != nil {
		return err
	}
	var err error
	s.relaxed, err = s.lsap.Assign()
	return err
}

// gather appends, for each row in rows, its entries in matrix m in the order
// given by order, skipping the diagonal and the columns already placed.
func gather[T ap.Integer](out, m []T, order, rows, placed []int) []T {
	n := len(placed)
	for _, i := range rows {
		for _, k := range order[i*(n-1) : (i+1)*(n-1)] {
			if placed[k] < 0 {
				out = append(out, m[i*n+k])
			}
		}
	}
	return out
}

// branch returns the children to search, in order of reduced cost. It picks the
// row or column of the relaxation with the fewest children that have reduced
// costs within gap, then the largest total reduced cost, where a child out of
// the search counts as gap + 1. This choice is ours; the book (§8.1.2) says only
// that it usually depends on the reduced costs.
//
// It appends the children to s.children, which the caller must cut back when
// it's done with them.
func (s *search[T]) branch(gap T) []child[T] {
	m := len(s.rows)
	count, total := s.count[:2*m], s.total[:2*m] // Rows, then columns.
	clear(count)
	clear(total)
	for r := range m {
		for c := range m {
			rc, _ := s.lsap.ReducedCost(r, c)
			if rc <= gap {
				count[r]++
				count[m+c]++
			}
			// A float64 can't overflow, and only ties depend on it.
			x := float64(min(rc, gap+1))
			total[r] += x
			total[m+c] += x
		}
	}
	line := 0
	for l := range count {
		if count[l] < count[line] || count[l] == count[line] && total[l] > total[line] {
			line = l
		}
	}

	start := len(s.children)
	for x := range m {
		r, c := line, x
		if line >= m {
			r, c = x, line-m
		}
		if rc, _ := s.lsap.ReducedCost(r, c); rc <= gap {
			s.children = append(s.children, child[T]{s.rows[r], s.cols[c], rc})
		}
	}
	out := s.children[start:]
	slices.SortStableFunc(out, func(x, y child[T]) int { return cmp.Compare(x.rc, y.rc) })
	return out
}

// place puts facility i at location j.
func (s *search[T]) place(i, j int) {
	s.fixed += s.linear[i*s.q.n+j]
	s.phi[i], s.inv[j] = j, i
	s.update(i, j, 1)
}

// unplace undoes place(i, j). Placements must be undone in reverse order.
func (s *search[T]) unplace(i, j int) {
	s.update(i, j, -1)
	s.phi[i], s.inv[j] = -1, -1
	s.fixed -= s.linear[i*s.q.n+j]
}

// update adds sign times the costs with facility i at location j to linear.
func (s *search[T]) update(i, j int, sign T) {
	n, a, b := s.q.n, s.q.a, s.q.b
	for k := range n {
		if s.phi[k] >= 0 {
			continue
		}
		out, in := sign*a[k*n+i], sign*a[i*n+k]
		for l := range n {
			if s.inv[l] < 0 {
				s.linear[k*n+l] += out*b[l*n+j] + in*b[j*n+l]
			}
		}
	}
}

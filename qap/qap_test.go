package qap

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/bruteforce"
)

type instance struct {
	name    string
	a, b, c [][]int64
}

// matrix returns a random n×n matrix with entries in [lo, hi].
func matrix(rng *rand.Rand, n int, lo, hi int64, symmetric, zeroDiagonal bool) [][]int64 {
	m := make([][]int64, n)
	for i := range m {
		m[i] = make([]int64, n)
		for j := range m[i] {
			m[i][j] = lo + rng.Int64N(hi-lo+1)
			if symmetric && j < i {
				m[i][j] = m[j][i]
			}
			if zeroDiagonal && i == j {
				m[i][j] = 0
			}
		}
	}
	return m
}

func instances(sizes ...int) []instance {
	rng := rand.New(rand.NewPCG(1, 2))
	var out []instance
	for _, n := range sizes {
		for rep := range 4 {
			add := func(name string, a, b, c [][]int64) {
				out = append(out, instance{fmt.Sprintf("%s/n=%d/%d", name, n, rep), a, b, c})
			}
			add("asymmetric", matrix(rng, n, 0, 20, false, false), matrix(rng, n, 0, 20, false, false), nil)
			add("linear", matrix(rng, n, 0, 9, false, true), matrix(rng, n, 0, 9, false, true), matrix(rng, n, 0, 200, false, false))
			add("negative", matrix(rng, n, -9, 9, false, false), matrix(rng, n, -9, 9, false, false), matrix(rng, n, -50, 50, false, false))
			add("symmetric", matrix(rng, n, 0, 9, true, true), matrix(rng, n, 0, 9, true, true), nil)
			add("symmetric-odd-linear", matrix(rng, n, 0, 9, true, true), matrix(rng, n, 0, 9, true, true), matrix(rng, n, 0, 9, false, false))
			add("symmetric-diagonal", matrix(rng, n, 0, 9, true, false), matrix(rng, n, 0, 9, true, false), nil)
			add("ties", matrix(rng, n, 0, 1, true, true), matrix(rng, n, 0, 1, true, true), nil)
			add("zero", matrix(rng, n, 0, 0, true, true), matrix(rng, n, 0, 5, false, false), nil)
		}
	}
	return out
}

func anywhere(n int) []int {
	fixed := make([]int, n)
	for i := range fixed {
		fixed[i] = -1
	}
	return fixed
}

func checkPermutation(t *testing.T, name string, p ap.Permutation, n int) {
	t.Helper()
	s := slices.Sorted(slices.Values(p))
	for i, j := range s {
		if len(s) != n || i != j {
			t.Fatalf("%s: %v is not a permutation of size %d", name, p, n)
		}
	}
}

// eachWay runs f with every kind of Assign: with its tabu search, and without it,
// so that it can't hide mistakes in the exact search by finding the optimum first;
// and with one worker and several. f must call setUp on its solvers.
func eachWay(t *testing.T, f func(t *testing.T, setUp func(q *QAP[int64]))) {
	for _, workers := range []int{1, 2, 5} {
		for _, searched := range []bool{false, true} {
			t.Run(fmt.Sprintf("workers=%d/searched=%v", workers, searched), func(t *testing.T) {
				before := runtime.NumGoroutine()
				f(t, func(q *QAP[int64]) {
					q.searched = searched
					q.SetWorkers(workers)
				})
				checkGoroutines(t, before)
			})
		}
	}
}

func TestAssign(t *testing.T) { eachWay(t, testAssign) }

func testAssign(t *testing.T, setUp func(*QAP[int64])) {
	for _, in := range instances(1, 2, 3, 4, 6) {
		n := len(in.a)
		want, _ := bruteforce.MinQAP(in.a, in.b, in.c, anywhere(n))
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatalf("%s: %v", in.name, err)
		}
		setUp(q)
		p, err := q.Assign(context.Background())
		if err != nil {
			t.Fatalf("%s: %v", in.name, err)
		}
		checkPermutation(t, in.name, p, n)
		if got, _ := bruteforce.MinQAP(in.a, in.b, in.c, p); got != want || q.Cost() != want {
			t.Errorf("%s: %v costs %d and Cost is %d; want %d", in.name, p, got, q.Cost(), want)
		}
		if !q.Optimal() || q.Bound() != want {
			t.Errorf("%s: Optimal %v, Bound %d; want true, %d", in.name, q.Optimal(), q.Bound(), want)
		}
	}
}

// TestBoundExample checks the root bound on book Example 7.12, which gives 51.
func TestBoundExample(t *testing.T) {
	q, err := New(
		[][]int64{{7, 2, 1, 7}, {0, 0, 4, 2}, {3, 0, 5, 6}, {2, 3, 4, 0}},
		[][]int64{{1, 7, 3, 1}, {2, 1, 0, 6}, {0, 4, 2, 6}, {0, 0, 3, 7}},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	s := newSearch(q)
	if err := s.relax(); err != nil {
		t.Fatal(err)
	}
	if z := s.lsap.Cost(); z != 51 {
		t.Errorf("bound %d; want 51", z)
	}
}

// TestBoundPartial checks the bound, and the bound plus reduced cost of every
// child, against the best completion of random partial solutions.
func TestBoundPartial(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for _, in := range instances(3, 5) {
		n := len(in.a)
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatal(err)
		}
		s := newSearch(q)
		fixed := anywhere(n)
		rows, cols := rng.Perm(n), rng.Perm(n)
		for d := range n {
			if err := s.relax(); err != nil {
				t.Fatal(err)
			}
			z := s.fixed + s.lsap.Cost()
			if best, _ := bruteforce.MinQAP(in.a, in.b, in.c, fixed); z > best {
				t.Fatalf("%s: fixed %v: bound %d exceeds %d", in.name, fixed, z, best)
			}
			for r, i := range s.rows {
				for c, j := range s.cols {
					rc, ok := s.lsap.ReducedCost(r, c)
					fixed[i] = j
					if best, _ := bruteforce.MinQAP(in.a, in.b, in.c, fixed); !ok || z+rc > best {
						t.Fatalf("%s: fixed %v: child bound %d exceeds %d", in.name, fixed, z+rc, best)
					}
					fixed[i] = -1
				}
			}
			s.place(rows[d], cols[d])
			fixed[rows[d]] = cols[d]
		}
		if best, _ := bruteforce.MinQAP(in.a, in.b, in.c, fixed); s.fixed != best {
			t.Errorf("%s: cost of a complete solution %d; want %d", in.name, s.fixed, best)
		}
		for d := n - 1; d >= 0; d-- {
			s.unplace(rows[d], cols[d])
		}
		if fresh := newSearch(q); s.fixed != 0 || !slices.Equal(s.linear, fresh.linear) {
			t.Errorf("%s: unplace did not restore the search", in.name)
		}
	}
}

var errStop = errors.New("stop")

// stopAfter is a context that ends after its Err has been checked n times.
type stopAfter struct {
	context.Context
	n atomic.Int64
}

func newStopAfter(n int) *stopAfter {
	c := &stopAfter{Context: context.Background()}
	c.n.Store(int64(n))
	return c
}

func (c *stopAfter) Err() error {
	if c.n.Add(-1) < 0 {
		return errStop
	}
	return nil
}

func TestAssignStopped(t *testing.T) { eachWay(t, testAssignStopped) }

func testAssignStopped(t *testing.T, setUp func(*QAP[int64])) {
	for _, in := range instances(1, 5, 7) {
		n := len(in.a)
		want, _ := bruteforce.MinQAP(in.a, in.b, in.c, anywhere(n))
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatal(err)
		}
		setUp(q)
		check := func(when string) {
			t.Helper()
			if q.Bound() > want || q.Cost() < want || q.Optimal() != (q.Bound() == q.Cost()) {
				t.Fatalf("%s %s: bound %d, cost %d, optimal %v; the optimum is %d",
					in.name, when, q.Bound(), q.Cost(), q.Optimal(), want)
			}
		}
		check("before solving")
		for k := 0; !q.Optimal(); k = 2*k + 1 {
			bound, cost := q.Bound(), q.Cost()
			p, err := q.Assign(newStopAfter(k))
			checkPermutation(t, in.name, p, n)
			check(fmt.Sprintf("after %d checks", k))
			if err != nil && err != errStop || err == nil && !q.Optimal() {
				t.Fatalf("%s: error %v, optimal %v", in.name, err, q.Optimal())
			}
			if q.Bound() < bound || q.Cost() > cost {
				t.Fatalf("%s: a later Assign made the bound or cost worse", in.name)
			}
			if got, _ := bruteforce.MinQAP(in.a, in.b, in.c, p); got != q.Cost() {
				t.Fatalf("%s: %v costs %d; Cost is %d", in.name, p, got, q.Cost())
			}
		}
		// Once solved, the answer needs no more work.
		if _, err := q.Assign(newStopAfter(0)); err != nil {
			t.Errorf("%s: Assign on a solved problem: %v", in.name, err)
		}
	}
}

func TestNewInvalid(t *testing.T) {
	ok := [][]int64{{0, 1}, {1, 0}}
	for _, tt := range []struct {
		name    string
		a, b, c [][]int64
	}{
		{"empty", nil, nil, nil},
		{"a ragged", [][]int64{{0, 1}, {1}}, ok, nil},
		{"b ragged", ok, [][]int64{{0, 1}, {1}}, nil},
		{"b size", ok, [][]int64{{0}}, nil},
		{"c size", ok, ok, [][]int64{{0}}},
		{"c ragged", ok, ok, [][]int64{{0, 1}, {1}}},
		{"c empty", ok, ok, [][]int64{}},
	} {
		if q, err := New(tt.a, tt.b, tt.c); err == nil || q != nil {
			t.Errorf("%s: got %v, %v; want an error", tt.name, q, err)
		}
	}
}

func TestNewRange(t *testing.T) {
	one := func(x int8) [][]int8 { return [][]int8{{x}} }
	for _, tt := range []struct {
		a, b, c int8
		ok      bool
	}{
		{1, 1, 29, true}, // 4·1·(2·1·1·1 + 29) = 124 ≤ 127
		{1, 1, 30, false},
		{-1, 1, -29, true},
		{-1, 1, -30, false},
		{0, 127, 31, true},
		{0, -128, 31, true},
		{-128, -128, 0, false},
		{0, 0, -128, false},
	} {
		if _, err := New(one(tt.a), one(tt.b), one(tt.c)); (err == nil) != tt.ok {
			t.Errorf("%+v: error %v", tt, err)
		}
	}
	big := [][]int64{{1 << 62, 1}, {1, 1 << 62}}
	if _, err := New(big, big, nil); err == nil {
		t.Error("a product that overflows uint64 was accepted")
	}
}

// TestNarrow solves in int8 and int16 whatever New accepts. The results must
// be right, or the solver must report overflow.
func TestNarrow(t *testing.T) {
	narrow[int8](t, 1, 3)
	narrow[int16](t, 12, 40)
}

func narrow[T ap.Integer](t *testing.T, hi, hiC int64) {
	rng := rand.New(rand.NewPCG(5, 6))
	to := func(m [][]int64) [][]T {
		out := make([][]T, len(m))
		for i := range m {
			for _, x := range m[i] {
				out[i] = append(out[i], T(x))
			}
		}
		return out
	}
	solved := 0
	for range 400 {
		n := 2 + rng.IntN(4)
		a, b := matrix(rng, n, -hi, hi, false, false), matrix(rng, n, -hi, hi, false, false)
		c := matrix(rng, n, -hiC, hiC, false, false)
		q, err := New(to(a), to(b), to(c))
		if err != nil {
			continue
		}
		q.searched = rng.IntN(2) == 0
		q.SetWorkers(1 + rng.IntN(3))
		_, err = q.Assign(context.Background())
		if errors.Is(err, ap.ErrOverflow) {
			continue
		}
		want, _ := bruteforce.MinQAP(a, b, c, anywhere(n))
		if err != nil || int64(q.Cost()) != want {
			t.Fatalf("%T: a %v b %v c %v: cost %d, %v; want %d", T(0), a, b, c, q.Cost(), err, want)
		}
		solved++
	}
	if solved < 50 {
		t.Errorf("%T: only %d instances were solved", T(0), solved)
	}
}

func TestInputNotShared(t *testing.T) {
	in := instances(4)[1]
	want, _ := bruteforce.MinQAP(in.a, in.b, in.c, anywhere(4))
	q, err := New(in.a, in.b, in.c)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range [][][]int64{in.a, in.b, in.c} {
		for i := range m {
			clear(m[i])
		}
	}
	p, err := q.Assign(context.Background())
	if err != nil || q.Cost() != want {
		t.Fatalf("cost %d, %v; want %d", q.Cost(), err, want)
	}
	p[0], p[1] = p[1], p[0]
	again, _ := q.Assign(context.Background())
	if slices.Equal(p, again) {
		t.Error("changing a returned permutation changed the solver")
	}
}

func TestCopy(t *testing.T) {
	in := instances(6)[0]
	q, err := New(in.a, in.b, in.c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Assign(newStopAfter(1)); err != errStop {
		t.Fatalf("got %v; want the solve to stop", err)
	}
	cost, bound := q.Cost(), q.Bound()
	c := q.Copy()
	if c.Cost() != cost || c.Bound() != bound || c.Optimal() {
		t.Error("the copy's state differs")
	}
	if _, err := c.Assign(context.Background()); err != nil || !c.Optimal() {
		t.Fatal(err)
	}
	if q.Cost() != cost || q.Bound() != bound || q.Optimal() {
		t.Error("solving the copy changed the original")
	}
}

// TestStep checks that a step of 2 is used for exactly the instances built to
// have it, and that all their costs are even.
func TestStep(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	const n = 6
	sym := func(zeroDiagonal bool) [][]int64 { return matrix(rng, n, 0, 9, true, zeroDiagonal) }
	evens := matrix(rng, n, 0, 9, false, false)
	for i := range evens {
		for j := range evens[i] {
			evens[i][j] *= 2
		}
	}
	odd := matrix(rng, n, 0, 0, false, false)
	odd[2][3] = 1
	ones := matrix(rng, n, 1, 1, true, false)
	for _, tt := range []struct {
		name    string
		a, b, c [][]int64
		want    int64
	}{
		{"symmetric", sym(true), sym(true), nil, 2},
		{"diagonal in a", sym(false), sym(true), evens, 2},
		{"diagonal in b", sym(true), sym(false), evens, 2},
		{"diagonal in both", ones, ones, nil, 1},
		{"odd linear cost", sym(true), sym(true), odd, 1},
		{"a asymmetric", matrix(rng, n, 0, 9, false, true), sym(true), nil, 1},
		{"b asymmetric", sym(true), matrix(rng, n, 0, 9, false, true), nil, 1},
	} {
		q, err := New(tt.a, tt.b, tt.c)
		if err != nil {
			t.Fatal(err)
		}
		if q.step != tt.want {
			t.Errorf("%s: step %d; want %d", tt.name, q.step, tt.want)
		}
		for range 100 {
			if z := q.evaluate(rng.Perm(n)); z%q.step != 0 {
				t.Fatalf("%s: step %d but a solution costs %d", tt.name, q.step, z)
			}
		}
	}
}

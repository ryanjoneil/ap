package qap

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/ryanjoneil/ap/internal/bruteforce"
)

// TestTabuDeltas checks the cost and every swap's change in cost against direct
// evaluation after each iteration.
func TestTabuDeltas(t *testing.T) {
	for _, in := range instances(2, 3, 6, 9) {
		n := len(in.a)
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatal(err)
		}
		s := newTabu(q, rand.New(rand.NewPCG(1, 1)))
		for it := range 60 {
			if z := q.evaluate(s.phi); z != s.cost {
				t.Fatalf("%s: iteration %d: cost %d; want %d", in.name, it, s.cost, z)
			}
			for u := range n {
				for v := u + 1; v < n; v++ {
					p := slices.Clone(s.phi)
					p[u], p[v] = p[v], p[u]
					if d := q.evaluate(p) - s.cost; d != s.delta[u*n+v] {
						t.Fatalf("%s: iteration %d: swap %d, %d changes cost by %d; want %d",
							in.name, it, u, v, s.delta[u*n+v], d)
					}
				}
			}
			s.step()
		}
	}
}

// TestTabuRules checks the choice of moves against a direct statement of the
// rules.
func TestTabuRules(t *testing.T) {
	const n = 5
	in := instances(n)[0]
	q, err := New(in.a, in.b, in.c)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(9, 9))
	seen := map[string]int{}
	for range 5000 {
		s := newTabu(q, rng)
		s.iteration = 1000
		q.cost = s.cost + rng.Int64N(400) - 300
		forbidden := rng.IntN(10)
		for i := range s.eligible {
			switch {
			case rng.IntN(10) < forbidden:
				s.eligible[i] = 1000 + rng.IntN(3)
			case rng.IntN(2) == 0: // Allowed.
				s.eligible[i] = 1000 - 1 - rng.IntN(s.aspiration)
			default: // Long unused.
				s.eligible[i] = 1000 - s.aspiration - 1
			}
		}

		// The best swap of each kind, in order of preference.
		type move struct{ u, v int }
		kinds := []string{"record", "aspired", "allowed"}
		best := map[string]move{}
		for u := range n {
			for v := u + 1; v < n; v++ {
				d := s.delta[u*n+v]
				x, y := s.eligible[u*n+s.phi[v]], s.eligible[v*n+s.phi[u]]
				for _, k := range kinds {
					ok := false
					switch k {
					case "record":
						ok = s.cost+d < q.cost
					case "aspired":
						ok = 1000-s.aspiration > max(x, y)
					case "allowed":
						ok = 1000 > min(x, y)
					}
					if b, has := best[k]; ok && (!has || d < s.delta[b.u*n+b.v]) {
						best[k] = move{u, v}
					}
				}
			}
		}
		want, kind := move{-1, -1}, "none"
		for _, k := range slices.Backward(kinds) {
			if b, has := best[k]; has {
				want, kind = b, k
			}
		}
		seen[kind]++
		if u, v := s.choose(); (move{u, v}) != want {
			t.Fatalf("chose %d, %d; want %v (%s)", u, v, want, kind)
		}
	}
	for _, k := range []string{"record", "aspired", "allowed", "none"} {
		if seen[k] == 0 {
			t.Errorf("no case tested for %q", k)
		}
	}
}

func TestSearch(t *testing.T) {
	for _, in := range instances(1, 2, 3, 6) {
		n := len(in.a)
		want, _ := bruteforce.MinQAP(in.a, in.b, in.c, anywhere(n))
		q, err := New(in.a, in.b, in.c)
		if err != nil {
			t.Fatal(err)
		}
		bound := q.Bound()
		p := q.Search(2000, 1)
		checkPermutation(t, in.name, p, n)
		if got, _ := bruteforce.MinQAP(in.a, in.b, in.c, p); got != want || q.Cost() != want {
			t.Errorf("%s: %v costs %d and Cost is %d; want %d", in.name, p, got, q.Cost(), want)
		}
		if q.Bound() != bound {
			t.Errorf("%s: Search changed the bound", in.name)
		}
		if _, err := q.Assign(context.Background()); err != nil || q.Cost() != want || !q.Optimal() {
			t.Errorf("%s: Assign after Search: cost %d, %v; want %d", in.name, q.Cost(), err, want)
		}
	}
}

func TestSearchRepeats(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 3))
	const n = 25
	a, b := matrix(rng, n, 0, 99, false, false), matrix(rng, n, 0, 99, false, false)
	start, err := New(a, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	q, r := start.Copy(), start.Copy()
	if !slices.Equal(q.Search(50, 7), r.Search(50, 7)) {
		t.Error("the same seed gave different results")
	}
	if slices.Equal(start.Copy().Search(50, 8), q.best) {
		t.Error("different seeds gave the same result")
	}
	for seed := range uint64(5) {
		cost := q.Cost()
		p := q.Search(50, seed)
		if q.Cost() > cost || q.evaluate(p) != q.Cost() {
			t.Fatalf("seed %d: cost %d after %d; the result costs %d", seed, q.Cost(), cost, q.evaluate(p))
		}
	}
	cost := q.Cost()
	if p := q.Search(0, 1); q.Cost() != cost || q.evaluate(p) != cost {
		t.Error("Search with no iterations lost the best solution")
	}
	q.Search(-1, 1)
}

// TestTabuTenure checks that each swap forbids both facilities from returning,
// for between 0.9n and 1.1n iterations, and changes nothing else.
func TestTabuTenure(t *testing.T) {
	const n = 20
	rng := rand.New(rand.NewPCG(2, 2))
	q, err := New(matrix(rng, n, 0, 9, false, false), matrix(rng, n, 0, 9, false, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := newTabu(q, rng)
	seen := map[int]bool{}
	for range 500 {
		phi, eligible := slices.Clone(s.phi), slices.Clone(s.eligible)
		s.step()
		for i := range n {
			for j := range n {
				tenure := s.eligible[i*n+j] - s.iteration
				left := phi[i] == j && s.phi[i] != j
				if left {
					seen[tenure] = true
				}
				if left && (tenure < 18 || tenure > 22) || !left && s.eligible[i*n+j] != eligible[i*n+j] {
					t.Fatalf("iteration %d: facility %d, location %d: left %v, tenure %d", s.iteration, i, j, left, tenure)
				}
			}
		}
	}
	if len(seen) != 5 {
		t.Errorf("tenures used: %v; want 18 to 22", seen)
	}
}

package qap_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/internal/instances"
	"github.com/ryanjoneil/ap/qap"
)

// The tests and benchmarks in this file use the instances of QAPLIB (R.E.
// Burkard, S.E. Karisch, and F. Rendl, "QAPLIB - a quadratic assignment problem
// library," J. Global Optim. 10:391-403, 1997; the book's reference [155]). They
// aren't in this repository, and bench/README.md says where to get them. Without
// AP_QAPLIB, which names the directory that holds them, everything here is
// skipped except TestParseQAPLIB.

func qaplibDir(tb testing.TB) string {
	tb.Helper()
	dir := os.Getenv("AP_QAPLIB")
	if dir == "" {
		tb.Skip("AP_QAPLIB isn't set")
	}
	return dir
}

// qaplib is a QAPLIB instance.
type qaplib struct {
	a, b  [][]int64
	best  int64 // Best known cost, or -1 if it has no solution file.
	known bool  // Whether the solution file's permutation has that cost.
}

func readQAPLIB(dir, name string) (qaplib, error) {
	data, err := os.ReadFile(filepath.Join(dir, name+".dat"))
	if err != nil {
		return qaplib{}, err
	}
	solution, err := os.ReadFile(filepath.Join(dir, name+".sln"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return qaplib{}, err
	}
	return parseQAPLIB(string(data), string(solution))
}

// parseQAPLIB parses a data file, which holds n, A and B, and a solution file,
// which holds n, the best known cost and a permutation counted from 1. An empty
// solution is a missing one.
//
// Some solution files (such as kra30a's) list the inverse of the permutation, so
// either direction is accepted. If the permutation costs less than the file says
// (as kra32's does), then best is what it costs.
func parseQAPLIB(data, solution string) (qaplib, error) {
	v, err := numbers(data)
	if err != nil {
		return qaplib{}, err
	}
	if len(v) == 0 || v[0] < 1 || v[0] > 1000 || len(v) != int(1+2*v[0]*v[0]) {
		return qaplib{}, errors.New("data isn't n and two n×n matrices")
	}
	n := int(v[0])
	v = v[1:]
	matrix := func() [][]int64 {
		m := make([][]int64, n)
		for i := range m {
			m[i], v = v[:n], v[n:]
		}
		return m
	}
	in := qaplib{a: matrix(), b: matrix(), best: -1}
	if solution == "" {
		return in, nil
	}

	s, err := numbers(solution)
	if err != nil {
		return qaplib{}, err
	}
	if len(s) != n+2 || s[0] != int64(n) {
		return qaplib{}, errors.New("solution isn't n, a cost and a permutation")
	}
	in.best = s[1]
	p, inverse := make(ap.Permutation, n), make(ap.Permutation, n)
	seen := make([]bool, n)
	for i, j := range s[2:] {
		if j < 1 || j > int64(n) || seen[j-1] {
			return in, nil // Not a permutation, but the cost is still useful.
		}
		seen[j-1] = true
		p[i], inverse[j-1] = int(j-1), i
	}
	if z := min(in.cost(p), in.cost(inverse)); z <= in.best {
		in.best, in.known = z, true
	}
	return in, nil
}

func numbers(s string) ([]int64, error) {
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	v := make([]int64, len(fields))
	for i, f := range fields {
		var err error
		if v[i], err = strconv.ParseInt(f, 10, 64); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (in qaplib) cost(p ap.Permutation) int64 {
	var z int64
	for i, j := range p {
		for k, l := range p {
			z += in.a[i][k] * in.b[j][l]
		}
	}
	return z
}

func TestParseQAPLIB(t *testing.T) {
	// The permutation 2, 3, 1 costs 5, and its inverse 3, 1, 2 costs 19.
	const data = "3\n\n0 1 0\n0 0 2\n0 0 0\n\n0 9 4\n5 0 3\n1 8 0\n"
	for _, tt := range []struct {
		name, solution string
		best           int64
		known          bool
	}{
		{"listed", "3 5\n2 3 1\n", 5, true},
		{"inverse, commas", "3 5\n3,1,2\n", 5, true},
		{"cheaper than stated", "3 6\n2 3 1\n", 5, true},
		{"dearer than stated", "3 4\n2 3 1\n", 4, false},
		{"not a permutation", "3 5\n2 2 1\n", 5, false},
		{"out of range", "3 5\n2 4 1\n", 5, false},
		{"none", "", -1, false},
	} {
		in, err := parseQAPLIB(data, tt.solution)
		if err != nil || in.best != tt.best || in.known != tt.known {
			t.Errorf("%s: best %d, known %v, %v; want %d, %v", tt.name, in.best, in.known, err, tt.best, tt.known)
		}
		if len(in.a) != 3 || in.a[1][2] != 2 || in.b[2][1] != 8 {
			t.Errorf("%s: a = %v, b = %v", tt.name, in.a, in.b)
		}
	}
	for _, tt := range []struct{ data, solution string }{
		{"", ""}, {"0", ""}, {"2 1 2 3 4", ""}, {"1 1 1 1", ""}, {"1 x 1", ""},
		{data, "3 5 1 2"}, {data, "2 5 1 2 3"}, {data, "3 5 1 2 x"},
	} {
		if _, err := parseQAPLIB(tt.data, tt.solution); err == nil {
			t.Errorf("accepted %q, %q", tt.data, tt.solution)
		}
	}
}

// TestQAPLIB checks that New accepts every instance, and that a short search
// returns a permutation with the cost it reports, no better than the best known.
func TestQAPLIB(t *testing.T) {
	dir := qaplibDir(t)
	files, err := filepath.Glob(filepath.Join(dir, "*.dat"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no instances in %s: %v", dir, err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".dat")
		t.Run(name, func(t *testing.T) {
			in, err := readQAPLIB(dir, name)
			if err != nil {
				t.Fatal(err)
			}
			if !in.known {
				t.Logf("no solution with the best known cost (%d)", in.best)
			}
			q, err := qap.New(in.a, in.b, nil)
			if err != nil {
				t.Fatal(err)
			}
			if z := in.cost(q.Search(100, 1)); z != q.Cost() || z < in.best {
				t.Errorf("Search: cost %d; solver says %d, best known is %d", z, q.Cost(), in.best)
			}
		})
	}
}

// BenchmarkQAPLIBAssign times Assign on small instances, for up to two minutes
// each. It reports whether optimality was proven, and by how many percent the
// cost is above the best known and the bound below it.
func BenchmarkQAPLIBAssign(b *testing.B) {
	dir := qaplibDir(b)
	for _, name := range []string{
		"chr12a", "had12", "nug12", "rou12", "tai12a", "nug14", "nug15", "rou15",
		"scr15", "tai15a", "esc16a", "esc16b", "had16", "nug16b", "tai17a",
		"chr18a", "nug18", "had20", "nug20", "scr20", "chr25a",
	} {
		b.Run(name, func(b *testing.B) {
			in, err := readQAPLIB(dir, name)
			if err != nil {
				b.Fatal(err)
			}
			var q *qap.QAP[int64]
			for b.Loop() {
				if q, err = qap.New(in.a, in.b, nil); err != nil {
					b.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				_, err = q.Assign(ctx)
				cancel()
				if err != nil && !errors.Is(err, context.DeadlineExceeded) {
					b.Fatal(err)
				}
			}
			if q.Bound() > in.best || q.Cost() < in.best {
				b.Fatalf("cost %d, bound %d; best known is %d", q.Cost(), q.Bound(), in.best)
			}
			proven := 0.0
			if q.Optimal() {
				proven = 1
			}
			b.ReportMetric(proven, "proven")
			b.ReportMetric(percent(q.Cost()-in.best, in.best), "cost-gap-%")
			b.ReportMetric(percent(in.best-q.Bound(), in.best), "bound-gap-%")
		})
	}
}

// BenchmarkQAPLIBSearch times 100,000 iterations of Search, and reports the
// results of ten searches with different seeds: how many found the best known
// cost, and by how many percent their costs are above it on average.
func BenchmarkQAPLIBSearch(b *testing.B) {
	const searches = 10
	dir := qaplibDir(b)
	for _, name := range []string{
		"nug20", "scr20", "tai20b", "chr25a", "bur26a", "kra30a", "nug30", "tho30",
		"ste36a", "tai40a", "tai40b", "sko49", "lipa50a", "wil50", "tai60a",
		"tai64c", "tai80b", "sko100a", "tai100a", "tai100b",
	} {
		b.Run(name, func(b *testing.B) {
			in, err := readQAPLIB(dir, name)
			if err != nil {
				b.Fatal(err)
			}
			start, err := qap.New(in.a, in.b, nil)
			if err != nil {
				b.Fatal(err)
			}
			search := func(seed uint64) int64 {
				q := start.Copy()
				q.Search(100_000, seed)
				return q.Cost()
			}
			for b.Loop() {
				search(0)
			}
			b.StopTimer()
			var found, gap float64
			for seed := range uint64(searches) {
				z := search(seed)
				if z < in.best {
					b.Fatalf("seed %d: cost %d; best known is %d", seed, z, in.best)
				}
				if z == in.best {
					found++
				}
				gap += percent(z-in.best, in.best) / searches
			}
			b.ReportMetric(found, "found")
			b.ReportMetric(gap, "cost-gap-%")
		})
	}
}

func percent(part, whole int64) float64 { return 100 * float64(part) / float64(whole) }

// BenchmarkWorkersSearch times a Search with eight seeds and different numbers of
// workers. It uses many cores, so it also needs AP_BENCH_LARGE.
func BenchmarkWorkersSearch(b *testing.B) {
	instances.SkipUnlessLarge(b)
	dir := qaplibDir(b)
	for _, name := range []string{"tai40a", "tai100a"} {
		in, err := readQAPLIB(dir, name)
		if err != nil {
			b.Fatal(err)
		}
		for _, workers := range []int{1, 2, 4, 8, 16} {
			b.Run(fmt.Sprintf("%s/workers=%d", name, workers), func(b *testing.B) {
				start, err := qap.New(in.a, in.b, nil)
				if err != nil {
					b.Fatal(err)
				}
				start.SetWorkers(workers)
				for b.Loop() {
					start.Copy().Search(10_000, 1, 2, 3, 4, 5, 6, 7, 8)
				}
			})
		}
	}
}

// BenchmarkWorkersAssign times Assign with different numbers of workers. It uses
// many cores, so it also needs AP_BENCH_LARGE.
func BenchmarkWorkersAssign(b *testing.B) {
	instances.SkipUnlessLarge(b)
	dir := qaplibDir(b)
	for _, name := range []string{"nug16b", "tai17a", "scr20"} {
		in, err := readQAPLIB(dir, name)
		if err != nil {
			b.Fatal(err)
		}
		for _, workers := range []int{1, 2, 4, 8, 16} {
			b.Run(fmt.Sprintf("%s/workers=%d", name, workers), func(b *testing.B) {
				for b.Loop() {
					q, err := qap.New(in.a, in.b, nil)
					if err != nil {
						b.Fatal(err)
					}
					q.SetWorkers(workers)
					if _, err := q.Assign(context.Background()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

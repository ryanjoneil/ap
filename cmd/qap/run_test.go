package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/qap"
)

func runString(args []string, in string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = run(args, strings.NewReader(in), &o, &e)
	return code, o.String(), e.String()
}

// line is four facilities and four locations in a row.
const line = `{"a":[[0,5,2,0],[5,0,3,1],[2,3,0,4],[0,1,4,0]],
	"b":[[0,1,2,3],[1,0,1,2],[2,1,0,1],[3,2,1,0]]`

func TestOutput(t *testing.T) {
	const c = `,"c":[[9,9,9,0],[9,9,0,9],[9,0,9,9],[0,9,9,9]]}`
	for _, tt := range []struct {
		args []string
		in   string
		want string
	}{
		// Placement costs decide between a solution and its mirror image.
		{nil, line + c, `{"status":"optimal","cost":36,"bound":36,"permutation":[3,2,1,0]}`},
		{[]string{"-time", "0", "-iterations", "0"}, line + c, `{"status":"optimal","cost":36,"bound":36,"permutation":[3,2,1,0]}`},
		{[]string{"-cycles", "-matrix"}, `{"a":[[0,1],[2,0]],"b":[[0,1],[9,0]]}`,
			`{"status":"optimal","cost":11,"bound":11,"permutation":[1,0],"cycles":[[0,1]],"matrix":[[false,true],[true,false]]}`},
		{[]string{"-scale", "10"}, `{"a":[[0.5]],"b":[[1.5]],"c":[[0.25]]}`, `{"status":"optimal","cost":1,"bound":1,"permutation":[0]}`},
		{nil, `{"a":[[0]],"b":[[0]]}`, `{"status":"optimal","cost":0,"bound":0,"permutation":[0]}`},
		{[]string{"-heuristic"}, line + c, `{"status":"feasible","cost":36,"bound":0,"permutation":[3,2,1,0]}`},
	} {
		code, out, errOut := runString(tt.args, tt.in)
		if code != 0 || out != tt.want+"\n" || errOut != "" {
			t.Errorf("%v %s: %d %q %q; want %s", tt.args, tt.in, code, out, errOut, tt.want)
		}
	}
}

// random is a problem of size 30, far too large to solve.
func random() string {
	rng := rand.New(rand.NewPCG(1, 1))
	m := func() string {
		x := make([][]int, 30)
		for i := range x {
			for range x {
				x[i] = append(x[i], rng.IntN(100))
			}
		}
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprintf(`{"a":%s,"b":%s}`, m(), m())
}

type result struct {
	Status      string
	Cost, Bound int64
	Permutation []int
}

func solve(t *testing.T, in string, args ...string) result {
	t.Helper()
	code, out, errOut := runString(args, in)
	var got result
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil {
		t.Fatalf("%v: %d %q %v", args, code, errOut, err)
	}
	return got
}

func TestStarts(t *testing.T) {
	var in struct{ A, B [][]int64 }
	if err := json.Unmarshal([]byte(random()), &in); err != nil {
		t.Fatal(err)
	}
	search := func(seeds ...uint64) (ap.Permutation, int64) {
		q, err := qap.New(in.A, in.B, nil)
		if err != nil {
			t.Fatal(err)
		}
		p := q.Search(50, seeds...)
		return p, q.Cost()
	}
	first, _ := search(3)
	best, cost := search(3, 4, 5, 6, 7, 8)
	if slices.Equal(first, best) {
		t.Fatal("the first seed is the best, so this tests nothing")
	}

	args := []string{"-heuristic", "-iterations", "50", "-seed", "3"}
	if got := solve(t, random(), args...); !slices.Equal(got.Permutation, first) {
		t.Errorf("one start: %v, want %v", got.Permutation, first)
	}
	for _, workers := range []string{"0", "1", "3"} {
		got := solve(t, random(), append(args, "-starts", "6", "-workers", workers)...)
		if got.Cost != cost || !slices.Equal(got.Permutation, best) {
			t.Errorf("%s workers: %+v, want %d %v", workers, got, cost, best)
		}
	}
}

func TestWorkers(t *testing.T) {
	want := solve(t, line+"}")
	for _, workers := range []string{"0", "1", "4"} {
		got := solve(t, line+"}", "-workers", workers)
		if got.Status != "optimal" || got.Cost != want.Cost || got.Bound != want.Bound {
			t.Errorf("%s workers: %+v, want %+v", workers, got, want)
		}
	}

	// The exact search keeps every worker until the time limit. With no
	// iterations, a tabu search on one goroutine would use up some of it. qap
	// runs no more goroutines than Go runs at once, so let Go run 5.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(max(5, runtime.GOMAXPROCS(0))))
	before := runtime.NumGoroutine()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runString([]string{"-workers", "5", "-time", "200ms", "-iterations", "1"}, random())
	}()
	most := 0
	for running := true; running; {
		select {
		case <-done:
			running = false
		case <-time.After(time.Millisecond):
			most = max(most, runtime.NumGoroutine()-before)
		}
	}
	if most < 5 {
		t.Errorf("at most %d goroutines for 5 workers", most)
	}
}

func TestTimeLimit(t *testing.T) {
	got := solve(t, random(), "-time", "50ms", "-iterations", "100")
	if got.Status != "feasible" || got.Bound <= 0 || got.Bound >= got.Cost || len(got.Permutation) != 30 {
		t.Errorf("%+v", got)
	}
}

func TestInvalid(t *testing.T) {
	for _, tt := range []struct {
		args     []string
		in, want string
	}{
		{nil, `nope`, "JSON object"},
		{nil, `{"a":[[0,1]],"b":[[0]]}`, "entries"},
		{nil, `{"a":[[4000000000]],"b":[[4000000000]]}`, "too large"},
		{[]string{"-iterations", "-1"}, line + "}", "-iterations"},
		{[]string{"-time", "-1s"}, line + "}", "-time"},
		{[]string{"-starts", "0"}, line + "}", "-starts"},
		{[]string{"-starts", "9223372036854775807"}, line + "}", "-starts"},
		{[]string{"-workers", "-1"}, line + "}", "-workers"},
		{[]string{"-workers", "1000001"}, line + "}", "-workers"},
		{[]string{"-dual"}, line + "}", "-dual"},
	} {
		code, out, errOut := runString(tt.args, tt.in)
		if code != 1 || out != "" || !strings.HasPrefix(errOut, "qap: ") || !strings.Contains(errOut, tt.want) {
			t.Errorf("%v %s: %d %q %q; want %q", tt.args, tt.in, code, out, errOut, tt.want)
		}
	}
}

func TestHelp(t *testing.T) {
	code, out, errOut := runString([]string{"-h"}, "")
	if code != 0 || out != "" || !strings.Contains(errOut, "Usage") {
		t.Errorf("%d %q", code, errOut)
	}
}

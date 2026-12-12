package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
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

func TestTimeLimit(t *testing.T) {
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
	in := fmt.Sprintf(`{"a":%s,"b":%s}`, m(), m())
	code, out, errOut := runString([]string{"-time", "50ms", "-iterations", "100"}, in)
	var got struct {
		Status      string
		Cost, Bound int64
		Permutation []int
	}
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil {
		t.Fatalf("%d %q %v", code, errOut, err)
	}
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

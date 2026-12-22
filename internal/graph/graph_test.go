package graph

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ryanjoneil/ap"
)

func TestFromEdges(t *testing.T) {
	g, c, err := FromEdges(3, []ap.Edge[int64]{{U: 2, V: 0, Cost: 11}, {U: 0, V: 2, Cost: 12}, {U: 0, V: 1, Cost: 15}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Start, []int{0, 2, 2, 3}) || !slices.Equal(g.Adj, []int{1, 2, 0}) || !slices.Equal(c, []int64{15, 12, 11}) {
		t.Errorf("got %v %v %v", g.Start, g.Adj, c)
	}
	if g.Find(0, 2) != 1 || g.Find(1, 0) != -1 || g.Find(5, 0) != -1 || g.Find(0, -1) != -1 {
		t.Error("Find")
	}
}

func TestFromEdgesRect(t *testing.T) {
	g, c, err := FromEdgesRect(2, 4, []ap.Edge[int64]{{U: 1, V: 3, Cost: 11}, {U: 0, V: 2, Cost: 12}, {U: 1, V: 0, Cost: 15}})
	if err != nil {
		t.Fatal(err)
	}
	if g.NU != 2 || g.NV != 4 || !slices.Equal(g.Start, []int{0, 1, 3}) || !slices.Equal(g.Adj, []int{2, 0, 3}) ||
		!slices.Equal(c, []int64{12, 15, 11}) {
		t.Errorf("got %+v %v", g, c)
	}
}

func TestDuplicateError(t *testing.T) {
	_, _, err := FromEdgesRect(3, 2, []ap.Edge[int]{{U: 2, V: 1}, {U: 0, V: 0}, {U: 2, V: 1}})
	var d *DuplicateError
	if !errors.As(err, &d) || d.U != 2 || d.V != 1 || err.Error() != "duplicate edge (2, 1)" {
		t.Errorf("got %#v", err)
	}
}

func TestFromPairs(t *testing.T) {
	in := []ap.Pair{{U: 1, V: 2}, {U: 0, V: 1}, {U: 1, V: 0}}
	g, err := FromPairs(2, 3, in)
	if err != nil {
		t.Fatal(err)
	}
	if g.NU != 2 || g.NV != 3 || !slices.Equal(g.Start, []int{0, 1, 3}) || !slices.Equal(g.Adj, []int{1, 0, 2}) {
		t.Errorf("got %+v", g)
	}
}

func TestErrors(t *testing.T) {
	cases := map[string]error{}
	_, err := FromPairs(0, 1, nil)
	cases["empty"] = err
	_, err = FromPairs(2, 2, []ap.Pair{{U: 0, V: 2}})
	cases["out of range"] = err
	_, err = FromPairs(2, 2, []ap.Pair{{U: 0, V: 1}, {U: 0, V: 1}})
	cases["duplicate"] = err
	_, err = FromAdjacency([][]bool{{true}, {true, false}})
	cases["ragged"] = err
	_, _, err = FromMatrix([][]int64{{1, 2}})
	cases["not square"] = err
	for name, err := range cases {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// TestMessages checks the exact messages, which the solvers wrap with their
// own package prefix and the CLIs show to users.
func TestMessages(t *testing.T) {
	errOf := func(_ any, err error) error { return err }
	errOf3 := func(_, _ any, err error) error { return err }
	for want, err := range map[string]error{
		"graph is empty: nu = -1; want nu ≥ 1":                   errOf(FromPairs(-1, 1, nil)),
		"graph is empty: nv = 0; want nv ≥ 1":                    errOf(FromPairs(1, 0, nil)),
		"graph is empty: n = 0; want n ≥ 1":                      errOf3(FromEdges[int](0, nil)),
		"edge 1 (0, 2) out of range for nu = 2, nv = 2":          errOf(FromPairs(2, 2, []ap.Pair{{U: 0, V: 0}, {U: 0, V: 2}})),
		"edge 0 (-1, 0) out of range for n = 2":                  errOf3(FromEdges(2, []ap.Edge[int]{{U: -1, V: 0}})),
		"duplicate edge (0, 1)":                                  errOf(FromPairs(2, 2, []ap.Pair{{U: 0, V: 1}, {U: 0, V: 1}})),
		"graph is empty: nu = 0; want nu ≥ 1":                    errOf3(FromEdgesRect[int](0, 3, nil)),
		"graph is empty: nv = -1; want nv ≥ 1":                   errOf3(FromEdgesRect[int](3, -1, nil)),
		"edge 0 (0, 3) out of range for nu = 2, nv = 3":          errOf3(FromEdgesRect(2, 3, []ap.Edge[int]{{U: 0, V: 3}})),
		"duplicate edge (1, 2)":                                  errOf3(FromEdgesRect(2, 3, []ap.Edge[int]{{U: 1, V: 2}, {U: 1, V: 2}})),
		"empty adjacency matrix":                                 errOf(FromAdjacency(nil)),
		"empty adjacency matrix: row 0 has no columns":           errOf(FromAdjacency([][]bool{{}})),
		"ragged adjacency matrix: row 1 has 2 columns; want 1":   errOf(FromAdjacency([][]bool{{true}, {true, false}})),
		"empty cost matrix":                                      errOf3(FromMatrix[int](nil)),
		"empty cost matrix: row 0 has no columns":                errOf3(FromMatrix([][]int{{}})),
		"cost matrix is not square: row 0 has 3 columns; want 2": errOf3(FromMatrix([][]int{{1, 2, 3}, {4, 5}})),
	} {
		if err == nil || err.Error() != want {
			t.Errorf("got %v; want %q", err, want)
		}
	}
}

func TestEmptyInputs(t *testing.T) {
	_, err1 := FromAdjacency([][]bool{})
	_, err2 := FromAdjacency([][]bool{{}})
	_, _, err3 := FromEdges[int](0, nil)
	_, _, err4 := FromMatrix[int](nil)
	_, _, err5 := FromMatrix([][]int{{}})
	for i, err := range []error{err1, err2, err3, err4, err5} {
		if err == nil || !strings.Contains(err.Error(), "empty") {
			t.Errorf("case %d: got %v", i, err)
		}
	}
}

func TestFromEdgesErrors(t *testing.T) {
	_, _, err := FromEdges(2, []ap.Edge[int]{{U: 2, V: 0}})
	if err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("got %v", err)
	}
	_, _, err = FromEdges(2, []ap.Edge[int]{{U: 1, V: 1, Cost: 1}, {U: 1, V: 1, Cost: 2}})
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("got %v", err)
	}
}

func TestFromAdjacencyRectangular(t *testing.T) {
	in := [][]bool{{true, false, true}, {false, false, false}}
	g, err := FromAdjacency(in)
	if err != nil {
		t.Fatal(err)
	}
	if g.NU != 2 || g.NV != 3 || !slices.Equal(g.Start, []int{0, 2, 2}) || !slices.Equal(g.Adj, []int{0, 2}) {
		t.Errorf("got %+v", g)
	}
	in[0][0] = false
	if !slices.Equal(g.Adj, []int{0, 2}) {
		t.Error("aliases caller memory")
	}
}

func TestFromMatrix(t *testing.T) {
	in := [][]int{{4, 5}, {6, 7}}
	g, c, err := FromMatrix(in)
	if err != nil {
		t.Fatal(err)
	}
	if g.NU != 2 || g.NV != 2 || !slices.Equal(g.Start, []int{0, 2, 4}) || !slices.Equal(g.Adj, []int{0, 1, 0, 1}) || !slices.Equal(c, []int{4, 5, 6, 7}) {
		t.Errorf("got %+v %v", g, c)
	}
	in[0][0] = 99
	if c[0] != 4 {
		t.Error("costs alias caller memory")
	}
	if _, _, err := FromMatrix([][]int{{1, 2}, {3}}); err == nil || !strings.Contains(err.Error(), "not square") {
		t.Errorf("got %v", err)
	}
}

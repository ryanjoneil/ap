package lsap_test

import (
	"reflect"
	"testing"

	"github.com/ryanjoneil/ap"
	"github.com/ryanjoneil/ap/lsap"
)

func TestAssigner(t *testing.T) {
	a, err := lsap.New([][]int64{
		{25, 40, 9, 15},
		{12, 33, 22, 31},
		{18, 37, 18, 30},
		{32, 11, 12, 26},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Optimize the LSAP and check values.
	checkAssign(t, a, ap.Permutation{3, 0, 2, 1}) // Side effect: optimizes problem.
	checkCost(t, a, 56)
	checkDualPrices(t, a, ap.DualPrices[int64]{
		U: []int64{0, 13, 15, 3},
		V: []int64{-1, 8, 3, 15},
	})
	checkReducedCosts(t, a, [][]int64{
		{26, 32, 6, 0},
		{0, 12, 6, 3},
		{4, 14, 0, 0},
		{30, 0, 6, 8},
	}, nil)

	// Forbid edges, re-optimize, and check.
	a.Fix(2, 2, false)
	a.Fix(1, 0, false)
	a.Fix(0, 3, false)
	a.Fix(3, 1, false)
	a.Fix(2, 0, false)
	a.Fix(3, 3, false)

	checkAssign(t, a, ap.Permutation{0, 1, 3, 2}) // Side effect: optimizes problem.
	checkCost(t, a, 100)
	checkDualPrices(t, a, ap.DualPrices[int64]{
		U: []int64{26, 25, 24, 29},
		V: []int64{-1, 8, -17, 6},
	})
	checkReducedCosts(t, a, [][]int64{
		{0, 6, 0, 0},
		{0, 0, 14, 0},
		{0, 5, 0, 0},
		{4, 0, 0, 0},
	}, [][]bool{
		{true, true, true, false},
		{false, true, true, true},
		{false, true, false, true},
		{true, false, true, false},
	})
}

func checkAssign(t *testing.T, a *lsap.LSAP[int64], want ap.Permutation) {
	t.Helper()

	p, err := a.Assign()
	if err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if !reflect.DeepEqual(want, p) {
		t.Errorf("want %v; got %v", want, p)
	}
}

func checkCost(t *testing.T, a *lsap.LSAP[int64], want int64) {
	t.Helper()

	if v := a.Cost(); want != v {
		t.Errorf("want %v; got %v", want, v)
	}
}

func checkDualPrices(t *testing.T, a *lsap.LSAP[int64], want ap.DualPrices[int64]) {
	t.Helper()

	if v := a.DualPrices(); !reflect.DeepEqual(want, v) {
		t.Errorf("want %v; got %v", want, v)
	}
}

// checkReducedCosts checks every reduced cost against want. If allowed is
// non-nil, an edge with allowed[u][v] == false must report ok == false.
func checkReducedCosts(t *testing.T, a *lsap.LSAP[int64], want [][]int64, allowed [][]bool) {
	t.Helper()

	for u, row := range want {
		for v, rc := range row {
			wantOK := allowed == nil || allowed[u][v]
			got, ok := a.ReducedCost(u, v)
			switch {
			case ok != wantOK:
				t.Errorf("rc[%v][%v]: want ok = %v; got %v", u, v, wantOK, ok)
			case ok && got != rc:
				t.Errorf("want rc[%v][%v] = %v; got %v", u, v, rc, got)
			}
		}
	}
}

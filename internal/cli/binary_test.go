package cli

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/ryanjoneil/ap"
)

// bin encodes a header followed by payload values, each int64 or uint8.
func bin(version, kind uint16, rows, cols, edges uint64, payload ...any) string {
	var b bytes.Buffer
	b.WriteString("\x00APB")
	for _, x := range append([]any{version, kind, rows, cols, edges}, payload...) {
		if err := binary.Write(&b, binary.LittleEndian, x); err != nil {
			panic(err)
		}
	}
	return b.String()
}

func TestReadCostsBinary(t *testing.T) {
	got, err := ReadCosts(strings.NewReader(bin(1, 1, 2, 2, 0,
		[]int64{1, math.MinInt64, math.MaxInt64, -4})), 0)
	want := Costs{N: 2, NV: 2, Dense: [][]int64{{1, math.MinInt64}, {math.MaxInt64, -4}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("dense: got %v, %v; want %v", got, err, want)
	}

	got, err = ReadCosts(strings.NewReader(bin(1, 2, 3, 3, 2,
		[]int64{0, 2}, []int64{1, 0}, []int64{-5, 7})), 0)
	want = Costs{N: 3, NV: 3, Edges: []ap.Edge[int64]{{U: 0, V: 1, Cost: -5}, {U: 2, V: 0, Cost: 7}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sparse: got %v, %v; want %v", got, err, want)
	}
}

// TestReadCostsBinaryChunks reads more values than fit in one chunk, in one
// row and across edge arrays.
func TestReadCostsBinaryChunks(t *testing.T) {
	const n = 2*chunk + 3
	xs := make([]int64, n)
	for i := range xs {
		xs[i] = int64(i) * 1_000_003
	}
	got, err := ReadCosts(strings.NewReader(bin(1, 1, 1, n, 0, xs)), 0)
	if err != nil || !reflect.DeepEqual(got.Dense, [][]int64{xs}) {
		t.Errorf("dense: wrong values, err %v", err)
	}
	got, err = ReadCosts(strings.NewReader(bin(1, 2, n, n, n, xs, xs, xs)), 0)
	if err != nil || len(got.Edges) != n {
		t.Fatalf("sparse: %d edges, err %v", len(got.Edges), err)
	}
	for i, e := range got.Edges {
		if int64(e.U) != xs[i] || int64(e.V) != xs[i] || e.Cost != xs[i] {
			t.Fatalf("edge %d = %v", i, e)
		}
	}
}

func TestReadPairsBinary(t *testing.T) {
	got, err := ReadPairs(strings.NewReader(bin(1, 3, 2, 3, 0, []uint8{1, 0, 1, 0, 0, 1})))
	want := Pairs{NU: 2, NV: 3, Dense: [][]bool{{true, false, true}, {false, false, true}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("dense: got %v, %v; want %v", got, err, want)
	}
	got, err = ReadPairs(strings.NewReader(bin(1, 4, 2, 3, 2, []int64{0, 1}, []int64{2, 0})))
	want = Pairs{NU: 2, NV: 3, Edges: []ap.Pair{{U: 0, V: 2}, {U: 1, V: 0}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sparse: got %v, %v; want %v", got, err, want)
	}
}

func TestReadBinaryErrors(t *testing.T) {
	readCosts := func(s string) error { _, err := ReadCosts(strings.NewReader(s), 0); return err }
	readPairs := func(s string) error { _, err := ReadPairs(strings.NewReader(s)); return err }
	one := []int64{1}
	for _, tt := range []struct {
		name  string
		read  func(string) error
		input string
		want  string
	}{
		{"magic", readCosts, "\x00XYZ" + strings.Repeat("\x00", 28), "magic"},
		{"short header", readCosts, "\x00APB\x01", "truncated"},
		{"version", readCosts, bin(2, 1, 1, 1, 0, one), "version 2"},
		{"unknown kind", readCosts, bin(1, 9, 1, 1, 0, one), "kind 9"},
		{"graph as costs", readCosts, bin(1, 3, 1, 1, 0, uint8(1)), "kind 3"},
		{"costs as graph", readPairs, bin(1, 1, 1, 1, 0, one), "kind 1"},
		{"truncated dense", readCosts, bin(1, 1, 2, 2, 0, one), "truncated"},
		{"partial value", readCosts, bin(1, 1, 1, 1, 0, uint8(1)), "truncated"},
		{"truncated edges", readCosts, bin(1, 2, 2, 2, 1, one, one), "truncated"},
		{"truncated graph", readPairs, bin(1, 3, 2, 2, 0, uint8(1)), "truncated"},
		{"trailing", readCosts, bin(1, 1, 1, 1, 0, one, uint8(0)), "trailing"},
		{"trailing sparse", readPairs, bin(1, 4, 1, 1, 0, one), "trailing"},
		{"dense with edges", readCosts, bin(1, 1, 1, 1, 1, one), "edges"},
		{"sparse not square", readCosts, bin(1, 2, 1, 2, 0), "square"},
		{"not a bool", readPairs, bin(1, 3, 1, 1, 0, uint8(2)), "0 or 1"},
		{"empty", readCosts, bin(1, 1, 0, 0, 0), "empty"},

		// Sizes that must be rejected or run out of input, not allocated.
		{"no columns", readCosts, bin(1, 1, 1<<60, 0, 0), "empty"},
		{"huge dense", readCosts, bin(1, 1, 1<<60, 1<<60, 0, one), "truncated"},
		{"huge sparse", readCosts, bin(1, 2, 2, 2, 1<<60, one), "truncated"},
		{"huge graph", readPairs, bin(1, 3, 1<<60, 1<<60, 0, uint8(1)), "truncated"},
		{"size overflows int", readCosts, bin(1, 1, 1<<63, 1, 0, one), "range"},
	} {
		if err := tt.read(tt.input); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got error %v; want one containing %q", tt.name, err, tt.want)
		}
	}

	_, err := ReadCosts(strings.NewReader(bin(1, 1, 1, 1, 0, one)), 10)
	if err == nil || !strings.Contains(err.Error(), "-scale") {
		t.Errorf("scale: got error %v; want one about -scale", err)
	}
}

func TestReadQAPBinary(t *testing.T) {
	a, b, c := []int64{1, 2, 3, 4}, []int64{5, 6, 7, -8}, []int64{9, 0, 1, 2}
	want := QAP{A: [][]int64{{1, 2}, {3, 4}}, B: [][]int64{{5, 6}, {7, -8}}}
	got, err := ReadQAP(strings.NewReader(bin(1, 5, 2, 2, 2, a, b)), 0)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	want.C = [][]int64{{9, 0}, {1, 2}}
	got, err = ReadQAP(strings.NewReader(bin(1, 5, 2, 2, 3, a, b, c)), 0)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("with c: got %v, %v; want %v", got, err, want)
	}

	for _, tt := range []struct {
		name, input string
		scale       float64
		want        string
	}{
		{"one matrix", bin(1, 5, 2, 2, 1, a), 0, "2 or 3"},
		{"four matrices", bin(1, 5, 2, 2, 4, a, a, a, a), 0, "2 or 3"},
		{"missing matrix", bin(1, 5, 2, 2, 3, a, b), 0, "truncated"},
		{"trailing matrix", bin(1, 5, 2, 2, 2, a, b, c), 0, "trailing"},
		{"empty", bin(1, 5, 0, 0, 2), 0, "empty"},
		{"costs", bin(1, 1, 2, 2, 0, a), 0, "kind 1"},
		{"scale", bin(1, 5, 2, 2, 2, a, b), 10, "-scale"},
	} {
		if _, err := ReadQAP(strings.NewReader(tt.input), tt.scale); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got error %v; want one containing %q", tt.name, err, tt.want)
		}
	}
	if _, err := ReadCosts(strings.NewReader(bin(1, 5, 2, 2, 2, a, b)), 0); err == nil {
		t.Error("ReadCosts accepted a quadratic assignment problem")
	}
}

func TestReadRectCostsBinary(t *testing.T) {
	got, err := ReadRectCosts(strings.NewReader(bin(1, 2, 1, 2, 1,
		[]int64{0}, []int64{1}, []int64{5})), 0)
	want := Costs{N: 1, NV: 2, Edges: []ap.Edge[int64]{{U: 0, V: 1, Cost: 5}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sparse: got %v, %v; want %v", got, err, want)
	}
	got, err = ReadRectCosts(strings.NewReader(bin(1, 1, 1, 2, 0, []int64{1, 2})), 0)
	if err != nil || got.N != 1 || got.NV != 2 {
		t.Errorf("dense: got %v, %v", got, err)
	}
	if _, err := ReadCosts(strings.NewReader(bin(1, 2, 1, 2, 0)), 0); err == nil {
		t.Error("ReadCosts accepted a rectangular sparse problem")
	}
}

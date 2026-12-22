package ap_test

import (
	"encoding/json"
	"testing"

	"github.com/ryanjoneil/ap"
)

func TestDualPricesJSON(t *testing.T) {
	b, err := json.Marshal(ap.DualPrices[int]{U: []int{1}, V: []int{2}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"u":[1],"v":[2]}`; got != want {
		t.Errorf("got %s; want %s", got, want)
	}
	b, err = json.Marshal(ap.DualPrices[int]{U: []int{1}, V: []int{2}, W: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"u":[1],"v":[2],"w":3}`; got != want {
		t.Errorf("got %s; want %s", got, want)
	}
}

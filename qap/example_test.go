package qap_test

import (
	"context"
	"fmt"
	"time"

	"github.com/ryanjoneil/ap/qap"
)

func Example() {
	flow := [][]int{
		{0, 5, 2, 0},
		{5, 0, 3, 1},
		{2, 3, 0, 4},
		{0, 1, 4, 0},
	}
	distance := [][]int{ // Four locations in a row.
		{0, 1, 2, 3},
		{1, 0, 1, 2},
		{2, 1, 0, 1},
		{3, 2, 1, 0},
	}
	q, err := qap.New(flow, distance, nil)
	if err != nil {
		panic(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	p, err := q.Assign(ctx)
	if err != nil {
		panic(err) // Or use p: it is the best permutation found.
	}
	fmt.Println(p, q.Cost(), q.Optimal())
	// Output:
	// [0 1 2 3] 36 true
}

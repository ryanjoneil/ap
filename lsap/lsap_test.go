package lsap_test

import (
	"fmt"

	"github.com/ryanjoneil/ap/lsap"
)

func Example() {
	a, err := lsap.New([][]int{
		{10, 15, 12},
		{51, 75, 23},
		{11, 91, 10},
	})
	if err != nil {
		panic(err)
	}

	// Solve the LSAP and get information about the optimal solution.
	p, err := a.Assign()
	if err != nil {
		panic(err)
	}
	fmt.Println(p)
	fmt.Println(a.Cost())
	fmt.Println(a.DualPrices())
	rc, _ := a.ReducedCost(1, 1)
	fmt.Println(rc)

	// Forbid an edge of the optimal solution and re-solve.
	a.Fix(0, 1, false)
	p, err = a.Assign()
	if err != nil {
		panic(err)
	}
	fmt.Println(p)
	fmt.Println(a.Cost())
	// Output:
	// [1 2 0]
	// 49
	// {[0 41 28] [-17 15 -18] 0}
	// 19
	// [0 1 2]
	// 95
}

func ExampleLSAP_Match() {
	// Three rows and one column: one pair is assigned.
	a, err := lsap.New([][]int64{{3}, {1}, {2}})
	if err != nil {
		panic(err)
	}

	m, err := a.Match()
	if err != nil {
		panic(err)
	}
	fmt.Println(m, a.Cost())
	fmt.Println(a.DualPrices())
	// Output:
	// [-1 0 -1] 1
	// {[0 0 0] [1] 0}
}

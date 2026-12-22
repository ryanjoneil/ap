# `ap`: assignment problem solvers for go

This package provides data structures common to formulating and solving
[assignment problems][ap], as well as codes for solving four variants: the linear
sum assignment problem (LSAP), maximum cardinality bipartite matching (MCM), the
linear bottleneck assignment problem (LBAP), and the quadratic assignment
problem (QAP); and for ranking the k best LSAP assignments (k-best LSAP). More
details about these can be found in:

```text
Rainer Burkard, Mauro Dell'Amico, and Silvano Martello.
"Assignment Problems - Revised Reprint."
Society for Industrial and Applied Mathematics (2012).
```

LSAPs take the following form:

```text
min   ∑_i,j c_ij * x_ij
s.t.  ∑_i   x_ij = 1      ∀ j
      ∑_j   x_ij = 1      ∀ i
            x_ij ∈ {0,1}  ∀ i,j
```

LBAPs have the same constraints, but minimize the largest assigned cost,
`min_φ max_i c_iφ(i)`, over permutations φ. MCM finds as many edges as
possible in a bipartite graph, no two of which share a vertex.

## Quick Start: CLI

There is one binary per solver: `lsap`, `mcm`, `lbap`, `klsap` and `qap`. Install
them using Go.

```bash
go install github.com/ryanjoneil/ap/cmd/lsap@latest
go install github.com/ryanjoneil/ap/cmd/mcm@latest
go install github.com/ryanjoneil/ap/cmd/lbap@latest
go install github.com/ryanjoneil/ap/cmd/klsap@latest
go install github.com/ryanjoneil/ap/cmd/qap@latest
```

All of them read one JSON value from standard input and write one JSON object to
standard output. A top-level array is dense input, and a top-level object is
sparse input, except for `qap`, whose input is always an object. The output always
has a `"status"` of `"optimal"` or `"infeasible"`, or, from `qap` only,
`"feasible"`, and all of them exit 0. Invalid input or a bad flag writes
`<binary>: <message>` to standard error, writes nothing to standard output and
exits 1. `lsap`, `klsap` and `qap` do the same but exit 3 if solving would
overflow 64-bit integers.

Programs can send a [binary format](#binary-input) instead of JSON, which is
much faster for large dense problems.

### `lsap`

`lsap` reads a cost matrix, square or rectangular, and writes an optimal
permutation (or, if the answer isn't a full square assignment, a matching) and
cost. `-k` asks for exactly that many pairs.

```bash
cat <<EOF | lsap | jq
[
    [  90,  76,  75,  70 ],
    [  35,  85,  55,  65 ],
    [ 125,  95,  90, 105 ],
    [  45, 110,  95, 115 ]
]
EOF
```

```json
{
  "status": "optimal",
  "cost": 265,
  "permutation": [
    3,
    2,
    1,
    0
  ]
}
```

Sparse input is an object with `n` and a list of `[u, v, cost]` edges. An edge
that is not listed is forbidden.

```bash
echo '{"n":3,"edges":[[0,0,4],[0,1,1],[1,0,2],[1,2,6],[2,1,3],[2,2,5]]}' | lsap
```

```json
{"status":"optimal","cost":8,"permutation":[1,0,2]}
```

If there is no perfect assignment, the status says so.

```bash
echo '{"n":2,"edges":[[0,0,1],[1,0,2]]}' | lsap
```

```json
{"status":"infeasible"}
```

Costs must be integers. A cost written with a fraction or exponent, such as
`5.0` or `1e3`, is accepted if its value is an integer of magnitude at most
2^53. Use `-scale s` to multiply each cost by `s` and round it to an integer;
reported costs, dual prices and reduced costs are divided by `s`. Without it,
a non-integer cost is an error.

```bash
echo '[[1.5,2],[2,1.5]]' | lsap -scale 10
```

```json
{"status":"optimal","cost":3,"permutation":[0,1]}
```

```bash
lsap -h
```

```text
lsap solves linear sum assignment problems, given a cost matrix
that need not be square.

Input is a dense cost matrix, a JSON array of arrays, or a sparse problem,
a JSON object {"n": N, "edges": [[u, v, cost], ...]} or, if the sides differ
in size, {"nu": NU, "nv": NV, "edges": [[u, v, cost], ...]}. Costs must be
integers unless -scale s is given, which multiplies each cost by s and rounds
it to an integer. Reported costs, dual prices and reduced costs are divided
by s.
The output has a "status" of "optimal" or "infeasible". A full square
assignment is a "permutation". Any other answer is a "matching", the column
of each row or -1, and -cycles and -matrix are ignored.

Usage:

lsap < input.json -dual -rc > output.json
echo '[[1.5,2],[2,1.5]]' | lsap -scale 10

cat <<EOF | lsap | jq
[
	[  90,  76,  75,  70 ],
	[  35,  85,  55,  65 ],
	[ 125,  95,  90, 105 ],
	[  45, 110,  95, 115 ]
]
EOF

Flags:
  -cycles
    	output cyclic assignment form
  -dual
    	output dual prices
  -k int
    	assign exactly this many pairs (0 = as many as possible)
  -matrix
    	output matrix assignment form
  -rc
    	output reduced costs (a matrix for dense input, a [u, v, rc] list for sparse input)
  -scale s
    	multiply costs by s and round them to integers, to accept non-integer costs (0, the default, means off)
```

### `mcm`

`mcm` reads a boolean adjacency matrix, with one row per vertex in U and one
column per vertex in V, or a sparse graph `{"nu": NU, "nv": NV, "edges":
[[u, v], ...]}`. The two sides may differ in size. It writes the size of a
maximum matching, whether it is perfect, and for each u the matched v, or -1.

```bash
echo '[[true,false,true],[true,true,false],[false,true,false]]' | mcm
```

```json
{"status":"optimal","size":3,"perfect":true,"matching":[2,0,1]}
```

```bash
echo '{"nu":2,"nv":3,"edges":[[0,0],[1,0],[1,2]]}' | mcm
```

```json
{"status":"optimal","size":2,"perfect":false,"matching":[0,2]}
```

```bash
mcm -h
```

```text
mcm finds a maximum cardinality matching (MCM) in a bipartite graph.

Input is a dense boolean adjacency matrix, a JSON array of arrays with one row
per vertex in U and one column per vertex in V, or a sparse graph, a JSON
object {"nu": NU, "nv": NV, "edges": [[u, v], ...]}. The two sides may differ
in size. The output has a "status" of "optimal", the "size" of the matching,
whether it is "perfect" (both sides the same size and fully matched), and
"matching", where entry u is the vertex in V matched to u, or -1.
-cycles and -matrix add the permutation forms, only for a perfect matching.

Usage:

mcm < input.json -cycles > output.json

cat <<EOF | mcm | jq
[
	[ true,  false, true  ],
	[ true,  true,  false ],
	[ false, true,  false ]
]
EOF

Flags:
  -cycles
    	output cyclic assignment form (perfect matchings only)
  -matrix
    	output matrix assignment form (perfect matchings only)
```

### `lbap`

`lbap` takes the same input as `lsap`, but minimizes the largest cost used in
the assignment. The reported cost is that bottleneck value.

```bash
echo '[[90,76,75,70],[35,85,55,65],[125,95,90,105],[45,110,95,115]]' | lbap
```

```json
{"status":"optimal","cost":90,"permutation":[3,1,2,0]}
```

```bash
lbap -h
```

```text
lbap solves linear bottleneck assignment problems, given a square cost
matrix. It minimizes the largest cost used in a perfect assignment.

Input is a dense cost matrix, a JSON array of arrays, or a sparse problem,
a JSON object {"n": N, "edges": [[u, v, cost], ...]}. Costs must be integers
unless -scale s is given, which multiplies each cost by s and rounds it to an
integer. The reported cost, the bottleneck value, is divided by s.
The output has a "status" of "optimal" or "infeasible".

Usage:

lbap < input.json -cycles > output.json
echo '[[1.5,2],[2,1.5]]' | lbap -scale 10

cat <<EOF | lbap | jq
[
	[  90,  76,  75,  70 ],
	[  35,  85,  55,  65 ],
	[ 125,  95,  90, 105 ],
	[  45, 110,  95, 115 ]
]
EOF

Flags:
  -cycles
    	output cyclic assignment form
  -matrix
    	output matrix assignment form
  -scale s
    	multiply costs by s and round them to integers, to accept non-integer costs (0, the default, means off)
```

### `klsap`

`klsap` takes the same input as `lsap` and a required `-k`, and lists the `k`
best assignments in nondecreasing order of cost. If there are fewer than `k`
assignments it lists them all, and if there are none the status is
`"infeasible"` with an empty list. `-cycles` and `-matrix` apply to each
assignment. `-workers n` solves with up to `n` threads, with the same output.

```bash
echo '[[90,76,75,70],[35,85,55,65],[125,95,90,105],[45,110,95,115]]' | klsap -k 3
```

```json
{"status":"optimal","assignments":[{"cost":265,"permutation":[3,2,1,0]},{"cost":276,"permutation":[1,3,2,0]},{"cost":280,"permutation":[2,3,1,0]}]}
```

```bash
klsap -h
```

```text
klsap ranks the k best assignments of a linear sum assignment problem, given
a square cost matrix, in nondecreasing order of cost.

Input is a dense cost matrix, a JSON array of arrays, or a sparse problem,
a JSON object {"n": N, "edges": [[u, v, cost], ...]}. Costs must be integers
unless -scale s is given, which multiplies each cost by s and rounds it to an
integer. Reported costs are divided by s. The flag -k is required.
The output has a "status" of "optimal" or "infeasible", and a list of
"assignments". If there are fewer than k assignments, all are listed. They are
the same for any number of -workers.

Usage:

klsap -k 3 < input.json -cycles > output.json
echo '[[1.5,2],[2,1.5]]' | klsap -k 2 -scale 10

cat <<EOF | klsap -k 3 | jq
[
	[  90,  76,  75,  70 ],
	[  35,  85,  55,  65 ],
	[ 125,  95,  90, 105 ],
	[  45, 110,  95, 115 ]
]
EOF

Flags:
  -cycles
    	output cyclic assignment form
  -k int
    	number of assignments to rank (required, at least 1)
  -matrix
    	output matrix assignment form
  -scale s
    	multiply costs by s and round them to integers, to accept non-integer costs (0, the default, means off)
  -workers n
    	solve with up to n threads at once (0 means one for every core) (default 1)
```

### `qap`

`qap` reads two square matrices, the flow `a` between facilities and the distance
`b` between locations, and optionally a matrix `c` of placement costs. It looks
for the permutation that minimizes the total flow times distance plus placement
costs.

```bash
cat <<EOF | qap
{
    "a": [[0, 5, 2, 0], [5, 0, 3, 1], [2, 3, 0, 4], [0, 1, 4, 0]],
    "b": [[0, 1, 2, 3], [1, 0, 1, 2], [2, 1, 0, 1], [3, 2, 1, 0]]
}
EOF
```

```json
{"status":"optimal","cost":36,"bound":36,"permutation":[0,1,2,3]}
```

This problem is far harder than the others, and proving optimality is practical
only for small ones, of size 15 or so. When the `-time` limit ends the proof, the
status is `"feasible"`, and the optimal cost is between `"bound"` and `"cost"`.

For larger problems, `-starts s` runs `s` tabu searches with different seeds and keeps
the best solution. `-workers n` uses up to `n` threads for them and for the proof:

```bash
qap -starts 8 -workers 8 -time 1m < input.json
```

```bash
qap -h
```

```text
qap solves quadratic assignment problems. Given square matrices a (the flow
between facilities), b (the distance between locations) and optionally c (the
cost of placing a facility at a location), it finds the permutation p that
minimizes the sum of a[i][k]*b[p[i]][p[k]] over all i and k, plus the sum of
c[i][p[i]] over all i.

Input is a JSON object {"a": [[...]], "b": [[...]], "c": [[...]]}. Numbers must
be integers unless -scale s is given, which multiplies a and b by s and c by s*s
and rounds them to integers. The reported cost and bound are divided by s*s.

It first looks for a good solution with a tabu search, then for a proof that it
or a better one is optimal, which is practical only for small problems. The
output has a "status" of "optimal", or "feasible" if the time limit ended the
proof. No solution costs less than "bound".

With several -workers, the tabu searches of -starts run in parallel, and so does
the proof. The cost proven optimal is the same for any number of them, but the
permutation may be a different optimal one each time.

Usage:

qap < input.json -time 1m > output.json

cat <<EOF | qap | jq
{
	"a": [[0, 5, 2, 0], [5, 0, 3, 1], [2, 3, 0, 4], [0, 1, 4, 0]],
	"b": [[0, 1, 2, 3], [1, 0, 1, 2], [2, 1, 0, 1], [3, 2, 1, 0]]
}
EOF

Flags:
  -cycles
    	output cyclic assignment form
  -heuristic
    	run only the tabu search, without trying to prove optimality
  -iterations int
    	iterations of the tabu search (default 10000)
  -matrix
    	output matrix assignment form
  -scale s
    	multiply costs by s and round them to integers, to accept non-integer costs (0, the default, means off)
  -seed uint
    	random seed of the tabu search
  -starts s
    	run a tabu search for each of s seeds, from -seed up (0 follows the largest), and keep the best solution (default 1)
  -time duration
    	time limit for proving optimality, after the tabu search (0 means none) (default 10s)
  -workers n
    	solve with up to n threads at once (0 means one for every core) (default 1)
```

### Binary input

Every binary also reads a binary format, recognized by its first byte. Output is
still JSON. All values are little-endian.

| bytes | field |
|---|---|
| 0-3 | `0x00 'A' 'P' 'B'` |
| 4-5 | version, `uint16`: 1 |
| 6-7 | kind, `uint16`: 1 dense costs, 2 sparse costs, 3 dense graph, 4 sparse graph, 5 quadratic assignment |
| 8-31 | rows, columns and edges, `uint64` each; edges is 0 for a dense problem |
| 32- | the problem |

A dense problem is its entries row by row: `int64` costs, or one byte, 0 or 1,
per entry of a graph. A sparse problem is every edge's row, then every edge's
column, then, for costs, every edge's cost, all `int64`. `mcm` reads graphs,
`qap` reads kind 5, and the others read costs. Costs are integers, so `-scale`
isn't allowed.

For kind 5, the problem is the matrices `a`, `b` and optionally `c`, each stored
as dense costs, and the edges field is their number, 2 or 3.

## Quick Start: Packages

Examples are available in the [package docs][docs].

### `ap`: assignment representations

Package `ap` provides the types shared by the solvers: `Permutation`, `Cycles`
and `Matrix` representations of an assignment; `Edge` and `Pair` for sparse
input; `DualPrices`; the `Integer` constraint that costs are generic over; and
the errors `ErrInfeasible` and `ErrOverflow`.

```bash
go get github.com/ryanjoneil/ap
```

The default representation of an assignment is a `Permutation`, where `p[u]`
is the column assigned to row `u`. Permutations can be converted to cyclic and
matrix representations of assignments, and vice versa. All representations
provide `Inverse` methods that reverse the direction of assignment.

```go
p := ap.Permutation{1, 0, 2, 6, 5, 3, 4}
fmt.Println(p.Cycles())  // [[0 1] [2] [3 6 4 5]]
fmt.Println(p.Inverse()) // [1 0 2 5 6 4 3]

m := p.Matrix()      // m[u][v] is true exactly when p[u] == v
fmt.Println(m[3][6]) // true
```

Every solver's constructors return an error for bad input, and its `Assign`
returns `ap.ErrInfeasible` when there is no feasible assignment. Constructors
copy their input.

### `ap/lsap`: linear sum assignment problem solver

Package `ap/lsap` provides a primal-dual solver, with a dense variant, built
from a complete cost matrix, and a sparse variant, built from a list of edges.

```bash
go get github.com/ryanjoneil/ap/lsap
```

```go
a, err := lsap.New([][]int64{
    {10, 15, 12},
    {51, 75, 23},
    {11, 91, 10},
})
if err != nil {
    log.Fatal(err)
}

p, err := a.Assign()
if err != nil {
    log.Fatal(err)
}
fmt.Println(p, a.Cost()) // [1 2 0] 49
```

`Assign` returns `ap.ErrOverflow` if solving would overflow the cost type. Use
a wider type, such as `int64`, or smaller costs.

`New` also accepts a rectangular n×m matrix, and `NewSparseRect(nU, nV,
edges)` a rectangular sparse problem, in which an element of the larger side
may have no edges. The solver then assigns every row or every column,
whichever is fewer, and `Match` returns the column of each row, or −1 if the
row is unassigned. `Assign` is for square problems only, and
returns `ap.ErrInfeasible` for any other. Rectangular problems are solved as
Volgenant's rectangular LAPJV does, as Bijsterbosch and Volgenant (2010)
describe it: no dummy rows, and every unassigned column kept at price 0.

```go
a, err := lsap.New([][]int64{{3}, {1}, {2}})
if err != nil {
    log.Fatal(err)
}

m, err := a.Match()
if err != nil {
    log.Fatal(err)
}
fmt.Println(m, a.Cost()) // [-1 0 -1] 1
```

`SetCardinality(k)` asks either kind of solver for exactly k pairs, for any k
up to min(n, m), at least cost. Like `Reset`, it drops fixes. `DualPrices` then
sets `W`, the price of the constraint that there be k pairs, so that each edge
has reduced cost c − U − V − W. The solver uses Volgenant's (2004)
transformation, with min(n, m) − k dummy columns pooled into one, and
Bijsterbosch and Volgenant's (2010) start.

```go
a, err := lsap.New([][]int64{{4, 1, 3}, {2, 0, 5}, {3, 2, 2}})
if err != nil {
    log.Fatal(err)
}
if err := a.SetCardinality(2); err != nil {
    log.Fatal(err)
}

m, err := a.Match()
if err != nil {
    log.Fatal(err)
}
fmt.Println(m, a.Cost()) // [-1 1 2] 2
```

Both variants report dual prices and reduced costs, and both are incremental:
`Fix(u, v, false)` forbids an edge and `Fix(u, v, true)` requires it, and the
next solve (`Assign` or `Match`) re-solves from the previous solution rather than starting over.
Fixes that conflict, such as requiring a forbidden edge, make `Assign` return
`ap.ErrInfeasible`. `ReducedCost` returns `(T, bool)`, where the bool is false
for an edge that is missing, forbidden, or blocked by a required edge. `Copy`
returns an independent solver, which makes it easy to explore what-if fixes.

```go
a, err := lsap.NewSparse(3, []ap.Edge[int64]{
    {U: 0, V: 0, Cost: 4}, {U: 0, V: 1, Cost: 1},
    {U: 1, V: 0, Cost: 2}, {U: 1, V: 2, Cost: 6},
    {U: 2, V: 1, Cost: 3}, {U: 2, V: 2, Cost: 5},
})
if err != nil {
    log.Fatal(err)
}

p, err := a.Assign()
if err != nil {
    log.Fatal(err)
}
fmt.Println(p, a.Cost()) // [1 0 2] 8
rc, ok := a.ReducedCost(0, 0)
fmt.Println(rc, ok) // 2 true

b := a.Copy()
b.Fix(0, 1, false)
p, err = b.Assign()
fmt.Println(p, b.Cost(), err) // [0 2 1] 13 <nil>
fmt.Println(a.Cost())         // 8: a is unchanged

b.Fix(2, 1, false)
_, err = b.Assign()
fmt.Println(errors.Is(err, ap.ErrInfeasible)) // true

c := a.Copy()
c.Fix(1, 2, true) // require row 1 to take column 2
p, err = c.Assign()
fmt.Println(p, c.Cost(), err) // [0 2 1] 13 <nil>
```

To solve many small dense problems, call `Reset` with each cost matrix instead of
creating a new solver. It reuses the solver's memory.

### `ap/mcm`: maximum cardinality matching solver

Package `ap/mcm` finds a maximum cardinality matching in a bipartite graph,
given as a boolean adjacency matrix with `New` or as edges with `NewSparse`.
It also supports `Fix`, incremental re-solve and `Copy`.

```bash
go get github.com/ryanjoneil/ap/mcm
```

```go
m, err := mcm.NewSparse(2, 3, []ap.Pair{{U: 0, V: 0}, {U: 1, V: 0}, {U: 1, V: 2}})
if err != nil {
    log.Fatal(err)
}

mate, err := m.Match()
if err != nil {
    log.Fatal(err)
}
fmt.Println(mate)     // [0 2]: entry u is the column matched to u, or -1
fmt.Println(m.Size()) // 2
```

`Assign` returns the matching as a `Permutation` when it is perfect, and
`ap.ErrInfeasible` otherwise. `Match` returns `ap.ErrInfeasible` only when
fixes conflict.

### `ap/lbap`: linear bottleneck assignment problem solver

Package `ap/lbap` solves the bottleneck variant with a threshold algorithm. It
offers `New`, `NewSparse`, `Assign`, `Cost`, `Fix` and `Copy`, like `lsap`.
Many assignments are often optimal for a bottleneck problem. Which one is
returned is deterministic but otherwise unspecified.

```bash
go get github.com/ryanjoneil/ap/lbap
```

```go
a, err := lbap.New([][]int{
    {10, 15, 12},
    {51, 75, 23},
    {11, 91, 10},
})
if err != nil {
    log.Fatal(err)
}

p, err := a.Assign()
if err != nil {
    log.Fatal(err)
}
fmt.Println(p, a.Cost()) // [1 2 0] 23
```

### `ap/klsap`: k-best assignment ranking

Package `ap/klsap` ranks the k best assignments of an LSAP with Murty's
method, solving each subproblem incrementally with `lsap`. It offers `New`,
`NewSparse`, `Next` and `Cost`. Each `Next` returns the next assignment in
nondecreasing order of cost, and `ap.ErrInfeasible` once there are no more,
whether after k or because the problem has fewer assignments.

```bash
go get github.com/ryanjoneil/ap/klsap
```

```go
a, err := klsap.New([][]int{
    {90, 76, 75, 70},
    {35, 85, 55, 65},
    {125, 95, 90, 105},
    {45, 110, 95, 115},
}, 3)
if err != nil {
    log.Fatal(err)
}

for {
    p, err := a.Next()
    if errors.Is(err, ap.ErrInfeasible) {
        break // No more assignments.
    }
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(p, a.Cost())
}
// [3 2 1 0] 265
// [1 3 2 0] 276
// [2 3 1 0] 280
```

`SetWorkers` lets `Next` solve several subproblems at once, which doesn't change the
ranking.

### `ap/qap`: quadratic assignment problem solver

Package `ap/qap` solves the quadratic assignment problem (QAP), where the cost
of assigning a row depends on where the other rows go. Given a flow matrix `a`
between facilities, a distance matrix `b` between locations and optional
placement costs `c`, it minimizes `∑_i,k a_ik * b_φ(i)φ(k) + ∑_i c_iφ(i)` over
permutations φ.

```bash
go get github.com/ryanjoneil/ap/qap
```

The QAP is far harder than the other problems here. `Assign` proves optimality
by branch-and-bound, which may take seconds for n = 15 and years for n = 30. So
it takes a context, and when stopped it returns the best permutation found, with
`Cost` and `Bound` on either side of the optimal cost.

```go
flow := [][]int{{0, 5, 2, 0}, {5, 0, 3, 1}, {2, 3, 0, 4}, {0, 1, 4, 0}}
distance := [][]int{{0, 1, 2, 3}, {1, 0, 1, 2}, {2, 1, 0, 1}, {3, 2, 1, 0}}
q, err := qap.New(flow, distance, nil)
if err != nil {
    log.Fatal(err)
}

ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
defer cancel()
p, err := q.Assign(ctx)
if err != nil {
    log.Fatal(err) // or use p, the best permutation found
}
fmt.Println(p, q.Cost(), q.Optimal()) // [0 1 2 3] 36 true
```

For larger problems, `Search` looks for a good solution with a tabu search. It
takes a number of iterations and any number of random seeds, and proves nothing.
It runs a search for each seed and keeps the best solution, also across calls.
`SetWorkers` lets it run several at once, which doesn't change the result.
`Assign` uses the same workers to search different parts of its tree. It proves
the same cost, but may return a different optimal permutation each time.

```go
q.SetWorkers(4)
p = q.Search(100_000, 1, 2, 3, 4)
fmt.Println(p, q.Cost())
```

## Python

The [`apsolve`](python/README.md) package in `python/` runs these solvers from
Python. Its `lsap` takes rectangular costs and `k=`, as the CLI does.

## Benchmarks

Every solver has Go benchmarks, run with `go test -bench .`. The large ones
use the instance classes of the book's Section 4.10.1 at n = 1,000 to
100,000. They take seconds to minutes per run, so they are opt-in:

```bash
AP_BENCH_LARGE=1 go test -p 1 -run '^$' -bench Large ./lsap ./klsap
```

`qap` also has benchmarks on QAPLIB, whose files you download yourself.

See [bench/RESULTS.md](bench/RESULTS.md) for results and
[bench/README.md](bench/README.md) for how to run and compare them.

## References

The package documentation cites the book and the algorithm papers below. The
Burkard–Karisch–Rendl, Goldberg–Kennedy, Machol–Wien and Nugent–Vollmann–Ruml
papers are the sources of instances used by the benchmarks.

```text
J. Bijsterbosch and A.T. Volgenant.
"Solving the rectangular assignment problem and applications."
Annals of Operations Research 181 (2010): 443-462.

Rainer Burkard, Mauro Dell'Amico, and Silvano Martello.
"Assignment Problems - Revised Reprint."
Society for Industrial and Applied Mathematics (2012).

R.E. Burkard, S.E. Karisch, and F. Rendl.
"QAPLIB - a quadratic assignment problem library."
Journal of Global Optimization 10 (1997): 391-403.

Giorgio Carpaneto, Silvano Martello, and Paolo Toth.
"Algorithms and codes for the assignment problem."
In B. Simeone, P. Toth, G. Gallo, F. Maffioli, and S. Pallottino,
editors, "Fortran Codes for Network Optimization."
Annals of Operations Research 13 (1988): 193-223. Baltzer, Basel.

David F. Crouse.
"On implementing 2D rectangular assignment algorithms."
IEEE Transactions on Aerospace and Electronic Systems 52(4) (2016): 1679-1696.
doi:10.1109/TAES.2016.140952.

A.M. Frieze, J. Yadegar, S. El-Horbaty, and D. Parkinson.
"Algorithms for assignment problems on an array processor."
Parallel Computing 11 (1989): 151-162.

R. Garfinkel.
"An improved algorithm for the bottleneck assignment problem."
Operations Research 19 (1971): 1747–1751.

P.C. Gilmore.
"Optimal and suboptimal algorithms for the quadratic assignment problem."
SIAM Journal on Applied Mathematics 10 (1962): 305-313.

A.V. Goldberg and R. Kennedy. An efficient cost scaling algorithm for
the assignment problem. Math. Program., 71:153-177, 1995.

John E. Hopcroft and Richard M. Karp.
"An n^5/2 algorithm for maximum matchings in bipartite graphs."
SIAM Journal on Computing 2 (1973): 225–231.

Roy Jonker and Anton Volgenant.
"A shortest augmenting path algorithm for dense and sparse linear
assignment problems."
Computing 38 (1987): 325-340.

J.L. Kennington and Z. Wang.
"A shortest augmenting path algorithm for the semi-assignment problem."
Operations Research 40 (1992): 178-187.

T.C. Koopmans and M.J. Beckmann.
"Assignment problems and the location of economic activities."
Econometrica 25 (1957): 53-76.

E.L. Lawler.
"The quadratic assignment problem."
Management Science 9 (1963): 586-599.

R.E. Machol and M. Wien. A hard assignment problem. Oper. Res.,
24:190-192, 1976.

R.E. Machol and M. Wien. Errata. Oper. Res., 25:364, 1977.

T. Mautor and C. Roucairol.
"A new exact algorithm for the solution of quadratic assignment problems."
Discrete Applied Mathematics 55 (1994): 281-293.

Katta G. Murty.
"An algorithm for ranking all the assignments in order of increasing cost."
Operations Research 16(3) (1968): 682-687.

C.E. Nugent, T.E. Vollmann, and J. Ruml.
"An experimental comparison of techniques for the assignment of facilities to
locations."
Operations Research 16 (1968): 150-173.

Gerald Paul.
"An efficient implementation of the robust tabu search heuristic for sparse
quadratic assignment problems."
arXiv:1009.4880 (2010).

Gerald Paul.
"Comparative performance of tabu search and simulated annealing heuristics for
the quadratic assignment problem."
arXiv:1010.0157 (2010).

C.R. Pedersen, L.R. Nielsen, and K.A. Andersen.
"A note on ranking assignments using reoptimization."
Technical Report 2005/2, Department of Mathematical Sciences,
University of Aarhus (2005).

Christian Roed Pedersen, Lars Relund Nielsen, and Kim Allan Andersen.
"An algorithm for ranking assignments using reoptimization."
Computers & Operations Research 35 (2008): 3714-3726.
Erratum: Computers & Operations Research 37 (2010): 426-427.

E.D. Taillard.
"Robust taboo search for the quadratic assignment problem."
Parallel Computing 17 (1991): 443-455.

A.T. Volgenant.
"Linear and semi-assignment problems: A core oriented approach."
Computers & Operations Research 23 (1996): 917-932.

A.T. Volgenant.
"Solving the k-cardinality assignment problem by transformation."
European Journal of Operational Research 157 (2004): 322-331.
```

[ap]:   https://en.wikipedia.org/wiki/Assignment_problem
[docs]: https://pkg.go.dev/github.com/ryanjoneil/ap

# ap: Change Log

## v0.10.0 (unreleased)

Added:

* #92: `ap.DualPrices` has a field `W`, the price of the cardinality
  constraint. The test oracle and instance generators cover rectangular
  problems (`bruteforce.MinSumK`, `instances.DenseRect`, `instances.SparseRect`).
* #94: The dense `lsap` solver accepts rectangular n×m cost matrices, and
  `Match` returns the column assigned to each row, or −1. `Assign` returns
  `ap.ErrInfeasible` for a problem that isn't square. Solving 1,000×10,000
  natively is about 40 times faster than padding it to square. `klsap` and
  `lbap` still reject non-square matrices.
* #96: The sparse `lsap` solver solves rectangular problems, built with
  `lsap.NewSparseRect(nU, nV, edges)`. An element of the larger side may have
  no edges. Solving 1,000×2,000 natively is about 260 times faster than
  padding it to square.
* #98: `LSAP.SetCardinality(k)` asks either `lsap` solver, dense or sparse,
  for exactly k pairs, for any k up to min(n, m), at least cost. `DualPrices`
  then sets `W`, the price of the cardinality constraint. `SetCardinality`
  drops fixes, like `Reset`. It uses Volgenant's transformation with
  Bijsterbosch and Volgenant's start. On dense 1,000×1,000 and 1,000×2,000
  problems it is 8 to 22 times faster than padding to square for k up to
  s/2, and 1.2 to 1.4 times at k = s − 1 on 1,000×2,000, but up to 1.8 times
  slower at k = s − 1 on 1,000×1,000. Sparse 1,000×2,000 is 90 to 1,000 times
  faster than padding.
* #100: The `lsap` command accepts rectangular cost matrices and sparse
  `{"nu", "nv", "edges"}` input, and has a flag `-k` for the number of pairs.
  Answers that aren't a full square assignment have a `"matching"` in place
  of a `"permutation"`, and `-dual` adds `"w"` when it isn't 0. In `apsolve`,
  `lsap` accepts rectangular costs and `k=`; its result has `matching` and
  `w`, and `permutation` is None unless the problem is square and fully
  matched. `Assignment.permutation` is now typed `NDArray | None` for every
  `Assignment`, so strict-mypy callers of `lbap` and `klsap` need to narrow
  it, though it is never None there.

Fixed:

* #102: `qap` was about 3% slower than in v0.9.0, because `LSAP.ReducedCost`
  and `LSAP.Assign` no longer inlined, and two checks for the k-cardinality
  pool sat on the square path. It is now within about 1% of v0.9.0.

## v0.9.0

Changed:

* #33: The sparse `lsap` solver starts from Jonker and Volgenant's
  preprocessing. At n = 100,000 it solves about twice as fast on uniform and
  geometric costs, and four times as fast on the two-cost class. Where a problem
  has several optimal dual solutions, it may report different dual prices.
* #32: The dense `lsap` solver starts from the same preprocessing. It solves
  uniform costs about twice as fast, geometric costs up to 8% faster, and `qap`'s
  `Assign` 10–13% faster, but the two-cost class about a third slower. It may
  also report different dual prices.
* #86: `klsap` also cites the journal version of Pedersen, Nielsen and Andersen's
  reoptimization, and its erratum. `-starts` and `starts=` say that seed 0 follows
  the largest. `bench/README.md` says which QAPLIB instances have been solved since
  COR@L's last update.

## v0.8.0

New:

* #59: `lsap`'s `Reset` replaces a solver's problem, reusing its memory.
* #64: `qap`'s `Search` takes several seeds and runs a search for each. They run in
  parallel after a call to `SetWorkers`, with the same results.
* #66: `qap`'s `Assign` also uses the goroutines that `SetWorkers` allows. With
  more than one, it may return a different optimal permutation each time.
* #69: `klsap` gets `SetWorkers` too, to solve subproblems in parallel. The ranking
  is the same for any number of workers.
* #71: `-workers` for the `qap` and `klsap` commands, and `workers=` in `apsolve`.
  `-starts` and `starts=` run several of `qap`'s tabu searches.

Changed:

* #59: `qap`'s `Assign` allocates far less memory. Its results are the same.
* #76: `qap`'s tabu search is now checked against Taillard's paper. Only its
  comments changed.
* #79: `apsolve.lsap` returns the dual prices `u` and `v` by default. Pass
  `duals=False` to leave them out. Reduced costs are still off by default.
* #81: `qap`'s `Assign` and `Search` run no more goroutines at once than
  `GOMAXPROCS`, however many workers are allowed, and `-workers` and `workers=`
  accept at most 1,000,000. A huge value used up the memory.

## v0.7.0

New:

* #45: `apsolve`, a Python package in `python/` that runs the `lsap`, `klsap`,
  `lbap` and `mcm` binaries. It isn't on PyPI yet.
* #47: The binaries also read a binary input format, described in the README.
  It avoids most of the cost of JSON on large dense problems.
* #50: `qap`, a solver for the quadratic assignment problem. `Assign` proves
  optimality for small problems, up to about n = 15. Its context can stop it,
  leaving the best solution found and a lower bound.
* #52: `qap.Search`, a tabu search that finds good solutions to larger problems.
  `Assign` starts with a short one.
* #54: `cmd/qap` and `apsolve.qap`. The new status `"feasible"` means a solution
  that was not proven optimal. Only `qap` reports it.
* #56: QAPLIB benchmarks for `qap`, run when `AP_QAPLIB` is set.

Changed:

* #47: The `lsap` and `klsap` binaries exit 3, not 1, when solving would
  overflow. Scripts that test for exit code 1 exactly should test for nonzero.

## v0.6.0

New:

* #24: `klsap` and `cmd/klsap` rank the k best assignments.
* #34: `ap.ErrOverflow` is the error `lsap`'s `Assign` returns when solving
  would overflow `T`.

Changed:

* #39: The repo is Go only. The SciPy/OR-Tools comparison script
  (`bench/compare.py`) and its helper commands are gone. The large benchmark
  sizes it timed are opt-in Go benchmarks (`AP_BENCH_LARGE=1`, names starting
  with `BenchmarkLarge`), and `bench/RESULTS.md` records Go benchmark results.
* #38: Breaking: `Remove` is replaced by `Fix(u, v, value)` in `lsap`, `lbap`
  and `mcm`, which can also require an edge. `mcm.Match` returns an error.
  To migrate, change `Remove(u, v)` to `Fix(u, v, false)`, and check the error
  from `Match`, which is `ap.ErrInfeasible` only when fixes conflict.
* #34: `lsap` detects overflow while solving instead of ruling it out up
  front. `lsap.New` now rejects only a cost equal to `T`'s minimum, or an
  M = n·(maxC − minC) + maxC + 1 that overflows or equals `T`'s maximum. For
  example, with `int32` and n = 1000, costs in [0, 2,145,338] are accepted
  (v0.5 accepted [0, 535]). `lsap.NewSparse` rejects only costs equal to `T`'s
  minimum or maximum. `Assign` returns `ap.ErrOverflow` when the solve would
  overflow `T`. That happens most often for costs above about a third (dense)
  or a fifth (sparse) of `T`'s largest value, or once forbidden edges bring
  M into the dense costs, but the dual prices can exceed the costs, so it can
  happen for smaller costs too. The `lsap` CLI reports it as
  "use a smaller -scale or smaller costs".

## v0.5.0

New:

* #20: Sparse LSAP: `lsap.NewSparse` solves problems given as a list of edges,
  where a missing edge is forbidden.
* #22: Bipartite matching solver: new `mcm` package and `cmd/mcm` find a
  maximum cardinality matching (Hopcroft-Karp).
* #2: Linear bottleneck assignment: new `lbap` package and `cmd/lbap`
  (threshold algorithm).
* #21: Shared CLI conventions: all binaries read one JSON value (array for
  dense, object for sparse input), write one JSON object, and accept `-scale k`
  for non-integer costs.
* #23: Benchmark suite and external comparison with SciPy and OR-Tools, in
  `bench/`.
* `Remove` and `Copy` on every solver, including the new ones; the sparse and
  dense solvers re-solve incrementally after a `Remove`.
* `lsap.LSAP.Copy` may be called concurrently on the same solver, so a solved
  parent can seed parallel work. No other method may run concurrently.
* `ap.Edge` and `ap.Pair` describe sparse input (weighted and unweighted
  edges), and `ap.ErrInfeasible` is the error every solver's `Assign` returns
  when no feasible assignment exists.
* Without `-scale`, the CLIs accept a cost such as `5.0` or `1e3` whose value is
  an integer of magnitude at most 2^53.

Breaking changes (#19: `ap`/`lsap` API cleanup):

* `lsap.New` returns `(*LSAP, error)`. Handle the error; bad input no longer
  panics.
* `lsap.New` rejects cost ranges that could overflow `T` while solving; see
  `New` for the bound. For example, with `int32` and n = 1000, costs in
  [0, 535] are accepted but costs in [0, 536] are not. Use `int64`, or
  `lsap.NewSparse`, for wider ranges.
* `lsap.New` copies its input. v0.4 kept the caller's matrix and modified it
  when edges were removed.
* `Copy` returns `*LSAP[T]` instead of the removed `Assigner[T]` interface.
* `Assign` returns `(ap.Permutation, error)`. Check the error, which is
  `ap.ErrInfeasible` when no feasible assignment exists.
* `M` and `SetM` are removed. The solver handles infeasibility itself, so
  delete calls to them.
* The `ap` interfaces (`Assigner`, `Coster`, `ReducedCoster`, `DualPricer`)
  and the `lsap` interfaces are removed. Depend on the concrete solver types, or
  declare the small interface you need.
* `ap.MinOf` and `ap.MaxOf` are now internal. Use the `math` package constants
  for the integer type you need, such as `math.MinInt64`.
* `ReducedCost` returns `(T, bool)`. The bool is false for a missing or removed
  edge.
* CLI output gains `"status"`; infeasible problems print
  `{"status":"infeasible"}` and exit 0.

Follow-ups filed for later: #32 one-shot dense LSAP algorithm, #33 faster
sparse LSAP.

## v0.4.0

* Fix LSAP solver returning suboptimal assignments for cost matrices with
  negative values. Initialization compared a raw cost against a reduced cost
  when breaking ties.
* LSAP solver breaks ties by lowest column index, so it returns the same
  assignment for the same input. Previously, map iteration order made results
  vary between runs when there were multiple optimal assignments.
* Add brute-force and regression tests for the LSAP solver.
* Fix LSAP benchmarks, which only generated costs on the diagonal.
* Update Go to v1.27.
* Update GitHub Actions and golangci-lint to v2.
* Fix README CLI output and usage examples.

## v0.3.0

* LSAP solver auto-computes big-M. 
* LSAP solver provides `M` and `SetM` methods.
* Update Go to v1.21.
* Update linting and GitHub Actions.
* Assigners operate on generic signed `int` types. 
* Remove `Int64*` interface prefixes.
* `ap.Matrix` is a `[][]bool` again.
* Improve docs and examples.

## v0.2.0

* #12: Add cycle and matrix output to lsap command
  * `lsap` provides `-cycles` and `-matrix` flags for assignment forms.
  * `ap.Matrix` is now a `[][]int8` instead of `[][]bool`.
* #10: Add reduced cost and dual price output to lsap command
  * `lsap` uses `-dual` and `-rc` flags for dual prices and reduced costs.
* #6: Provide Cycle struct and method
  * Adds `ap.Cycle` and `ap.Cycles`.
  * `Permutation`, `Cycles,` and `Matrix` structs all convert to each other.
  * All assignment problem representations provide `Inverse` methods.
* #5: Rename "Assignment" to "Permutation"
  * `ap.Assignment` renamed to `ap.Permutation`.
  * `ap.Inverse(ap.Assignment)` is now `Permutation.Inverse()`.
  * `ap.ToMatrix(ap.Assignment)` is now `Permutation.Matrix()`.
  * `ap.ToPermutation(ap.Matrix)` is now `Matrix.Permutation()`.

## v0.1.0

* #1: AP code and module refactor
  * New API supports multiple forms of assignment problems.
  * Splits code into `ap` and `lsap` packages.
  * Adds benchmarks and examples.
  * Adopts Go modules and versioning.
  * Adds `lsap` binary under `cmd` subfolder.
  * Licenses library under APL v2.

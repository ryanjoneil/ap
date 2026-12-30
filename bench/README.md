# Benchmarks

All benchmarks are Go benchmarks in the solver packages' `bench_test.go`
files. Results are in [RESULTS.md](RESULTS.md).

## Running

`go test -bench .` runs the benchmarks sized to stay practical. The large
benchmarks, whose names start with `BenchmarkLarge`, skip themselves unless
`AP_BENCH_LARGE` is set:

    AP_BENCH_LARGE=1 go test -p 1 -run '^$' -bench Large -benchtime 1x -count 5 -timeout 0 ./lsap ./klsap

`-p 1` runs one package at a time, so the packages don't compete for the
machine. `-benchtime 1x` times one run per count, since a single run takes
seconds to minutes. `-timeout 0` lifts the default 10-minute test timeout.

The large benchmarks are:

- `lsap`'s `BenchmarkLargeDense`: the uniform, geometric and two-cost classes
  of book Section 4.10.1 at n = 1,000 and 5,000, and Machol–Wien at n = 1,000
  and 2,000.
- `lsap`'s `BenchmarkLargeSparse`: uniform and geometric at n = 100,000 with 10
  edges per row.
- `klsap`'s `BenchmarkLargeDense`: ranking the k = 100 best assignments of a
  uniform instance with n = 1,000.

`lsap`'s `BenchmarkRectDense` compares rectangular problems solved natively with
the same problems padded to square. Its padded cases with 10,000 rows or columns
solve a 10,000 × 10,000 problem, so they too run only if `AP_BENCH_LARGE` is set.

Instances come from `internal/instances` with seed 1 and K = 10⁶, generated
outside the timed loop. `lsap` benchmarks time `New` or `NewSparse` plus
`Assign`, which includes the solver's copy of its input. `klsap`'s dense
benchmarks also report `held-B/subproblem`, the live heap each waiting
subproblem holds.

## Workers

`BenchmarkWorkers...` in `klsap` and `qap` time the same work with 1 to 16 workers.
They use that many cores, so they need `AP_BENCH_LARGE`, and those in `qap` also need
`AP_QAPLIB` (see below). They mean little unless the machine is otherwise idle:

    AP_BENCH_LARGE=1 AP_QAPLIB=/path/to/qaplib go test -p 1 -run '^$' -bench Workers -benchtime 1x -count 5 -timeout 0 ./klsap ./qap

- `klsap`'s `BenchmarkWorkers`: the k = 100 best assignments for n = 1,000.
- `qap`'s `BenchmarkWorkersAssign`: `nug16b`, `tai17a` and `scr20`.
- `qap`'s `BenchmarkWorkersSearch`: `tai40a` and `tai100a`, with eight seeds.

## QAPLIB

`qap` also has benchmarks on instances of QAPLIB, a library of quadratic
assignment problems. The files aren't in this repo, because the pages that offer
them state no license. Download `qapdata.tar.gz` and `qapsoln.tar.gz` from
[COR@L](https://coral.ise.lehigh.edu/data-sets/qaplib/qaplib-problem-instances-and-solutions)
and extract both into one directory. Then set `AP_QAPLIB` to its absolute path:

    AP_QAPLIB=/path/to/qaplib go test -run '^$' -bench QAPLIB -benchtime 1x -timeout 0 ./qap

- `BenchmarkQAPLIBAssign` times `New` plus `Assign` on instances of size 12 to 25,
  for at most two minutes each. `proven` is 1 if it proved optimality,
  `cost-gap-%` is how far the cost is above the best known one, and `bound-gap-%`
  how far the bound is below it.
- `BenchmarkQAPLIBSearch` times 100,000 iterations of `Search` on instances of
  size 20 to 100. It then runs ten searches with different seeds, untimed. `found`
  is how many reached the best known cost, and `cost-gap-%` their average gap.

With `AP_QAPLIB` set, `go test ./qap` also checks that the solver accepts every
instance in the directory.

The best known costs are those of the `.sln` files in `qapsoln.tar.gz`. COR@L's
pages were last updated in 2012, and some instances they list as open have been
solved since, at the cost in their `.sln` files: tai30a and sko42 by Fujii et al.
([arXiv:2101.09629](https://arxiv.org/abs/2101.09629), 2021), and tho40, wil50,
tai50b and tai60b by Brixius and Goux
([arXiv:2612.09816](https://arxiv.org/abs/2612.09816), 2026, a preprint). See
the [literature review](../docs/superpowers/specs/2026-12-20-literature-review.md#5e-qaplib-status).

## Comparing

To compare two versions, save each one's output and run
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat):

    go test -run '^$' -bench . -count 10 ./lsap > old.txt
    # change the code
    go test -run '^$' -bench . -count 10 ./lsap > new.txt
    go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261117185222-4febdb082b2c old.txt new.txt

### Small differences

The same code can run a few percent faster or slower depending on where the linker
places it, and repeating a run doesn't show that. Before trusting a difference below
about 5%, build each version with several random orders of its functions, and compare
the averages over the builds:

    go test -c -ldflags=-randlayout=1 -o new-1.test ./qap
    # and so on for other seeds, and for the old version
    ./new-1.test -test.run '^$' -test.bench Assign

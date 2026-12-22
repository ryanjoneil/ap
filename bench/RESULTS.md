# Benchmark results

Date: 2026-11-28. Code: `v0.6-klsap-24` at 70300e9, plus the #39 benchmarks.

## Environment

- Machine: AMD Ryzen Threadripper PRO 5955WX 16-Cores (16 cores, 32 threads),
  247 GB RAM, Linux 7.0.0-44-generic
- Go: go1.27.0 linux/amd64

The machine was not idle: unrelated jobs from another project kept the load
average between 7 and 9 throughout. Each benchmark is single-threaded, so
this mostly shows up as occasional slow runs (for example, one geometric
n = 5,000 run took 14.3 s against a median of 7.9 s). Medians resist those.

## Commands

    AP_BENCH_LARGE=1 go test -p 1 -run '^$' -bench Large -benchtime 1x -count 5 -timeout 0 ./lsap ./klsap > large.txt
    go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261117185222-4febdb082b2c large.txt

See [README.md](README.md) for what each benchmark times. Instances use seed
1 and K = 10⁶, the same instances as v0.5's comparison.

## `lsap` (median of 5 runs, seconds)

The last column is v0.5.0's `lsap` on the same instances, from that
release's `bench/RESULTS.md` (median of 3 runs, timed by a helper command
rather than `go test`, on a similarly loaded machine). It's there for scale.
Use benchstat on runs from the same session to compare versions.

| benchmark | n | edges | v0.6 (s) | v0.5.0 (s) |
|---|---|---|---|---|
| dense uniform | 1,000 | 10⁶ | 0.063 | 0.042 |
| dense uniform | 5,000 | 2.5·10⁷ | 1.526 | 1.751 |
| dense geometric | 1,000 | 10⁶ | 0.094 | 0.171 |
| dense geometric | 5,000 | 2.5·10⁷ | 7.882 | 13.289 |
| dense two-cost | 1,000 | 10⁶ | 0.008 | 0.011 |
| dense two-cost | 5,000 | 2.5·10⁷ | 0.256 | 0.258 |
| dense Machol–Wien | 1,000 | 10⁶ | 1.526 | 3.225 |
| dense Machol–Wien | 2,000 | 4·10⁶ | 12.29 | 23.753 |
| sparse uniform | 100,000 | 10⁶ | 3.927 | 6.146 |
| sparse geometric | 100,000 | 10⁶ | 4.865 | 5.454 |

Dense uniform at n = 1,000 is the noisiest row: its runs ranged from 0.038 s
to 0.069 s.

## `klsap` (median of 5 runs)

| benchmark | time (s) | allocated per ranking | allocations | held per waiting subproblem |
|---|---|---|---|---|
| dense uniform, n = 1,000, k = 100 | 67.89 | 10.1 GiB | 2.11 M | 115 KiB |

Each waiting subproblem holds about 115 KiB at n = 1,000, so a ranking with
k = 100 keeps about 11 MiB of subproblems alive, plus the shared 8 MB cost
matrix. Most of the time and allocation goes to the up to n − 1 children solved
at each split, most of which the bounded queue then drops.

## `qap` on QAPLIB

Date: 2026-12-11 and 2026-12-12. Code: `v0.7` at a4c0989, plus the #56 benchmarks.
Same machine and Go version as above, on Linux 7.0.0-48-generic. The benchmarks ran
on one core at low priority (`GOMAXPROCS=1`, `taskset`, `nice -n 19`). Other jobs kept
the load average near 14 during the first 14 rows of the `Assign` table. For the rest
it was between 0.5 and 2.5, until other jobs started near the end of `tai100a`, the
last one run.

See [README.md](README.md#qaplib) for the command and what each benchmark times. It was
run one instance at a time, with `-count 3` for `Assign`.

### `Assign` (median of 3 runs, at most 120 s each)

The bound gap is how far the lower bound was below the best known cost at the end.

| instance | n | time (s) | proven optimal | bound gap |
|---|---|---|---|---|
| chr12a | 12 | 0.002 | yes | 0 |
| had12 | 12 | 0.009 | yes | 0 |
| nug12 | 12 | 0.048 | yes | 0 |
| rou12 | 12 | 0.043 | yes | 0 |
| tai12a | 12 | 0.006 | yes | 0 |
| nug14 | 14 | 0.329 | yes | 0 |
| nug15 | 15 | 1.7 | yes | 0 |
| rou15 | 15 | 2.2 | yes | 0 |
| scr15 | 15 | 0.019 | yes | 0 |
| tai15a | 15 | 5.1 | yes | 0 |
| esc16a | 16 | 120 | **no** | 44% |
| esc16b | 16 | 120 | **no** | 25% |
| had16 | 16 | 5.3 | yes | 0 |
| nug16b | 16 | 8.3 | yes | 0 |
| tai17a | 17 | 81.3 | yes | 0 |
| chr18a | 18 | 0.045 | yes | 0 |
| nug18 | 18 | 120 | **no** | 19% |
| had20 | 20 | 120 | **no** | 11% |
| nug20 | 20 | 120 | **no** | 20% |
| scr20 | 20 | 22.2 | yes | 0 |
| chr25a | 25 | 1.6 | yes | 0 |

Every run ended with the best known cost, proven or not. The instances that weren't
proven are held back by the Gilmore–Lawler bound, most of all the highly symmetric
`esc` ones. A stronger bound is the first thing to try next.

### `Search` (100,000 iterations)

Time is one run. Quality is over ten searches with different seeds: how many found
the best known cost, and the average gap to it. Search can't prove anything, so a
gap is only known here because QAPLIB lists the best known cost.

| instance | n | time (s) | found best known | average gap |
|---|---|---|---|---|
| nug20 | 20 | 0.30 | 10/10 | 0 |
| scr20 | 20 | 0.29 | 10/10 | 0 |
| tai20b | 20 | 0.29 | 10/10 | 0 |
| chr25a | 25 | 0.46 | 1/10 | 4.04% |
| bur26a | 26 | 0.50 | 10/10 | 0 |
| kra30a | 30 | 0.68 | 10/10 | 0 |
| nug30 | 30 | 0.68 | 10/10 | 0 |
| tho30 | 30 | 0.67 | 10/10 | 0 |
| ste36a | 36 | 0.96 | 9/10 | 0.03% |
| tai40a | 40 | 1.17 | 0/10 | 0.64% |
| tai40b | 40 | 1.17 | 7/10 | 0.46% |
| sko49 | 49 | 1.76 | 2/10 | 0.06% |
| lipa50a | 50 | 1.83 | 10/10 | 0 |
| wil50 | 50 | 1.82 | 4/10 | 0.02% |
| tai60a | 60 | 2.64 | 0/10 | 1.18% |
| tai64c | 64 | 3.12 | 10/10 | 0 |
| tai80b | 80 | 4.78 | 0/10 | 0.76% |
| sko100a | 100 | 7.58 | 0/10 | 0.11% |
| tai100a | 100 | 7.61 | 0/10 | 1.28% |

`tai100b` is in the benchmark but wasn't run, because the machine was needed for
other work. The weak spots are `chr25a`, which `Assign` solves in 1.6 s, and the
uniformly random `tai40a`, `tai60a` and `tai100a`. A better heuristic has to beat these
numbers.

## Workers (speedup over one worker)

Date: 2026-12-12. Code: `v0.8` at b3d9456. Same machine and Go version as for QAPLIB,
with 16 cores. Each run started only after other work had used less than 1.5 cores for
20 seconds, and was repeated if other work used more than 2 cores for several seconds.
The command is in [README.md](README.md#workers), but each case ran on its own, with
`-count 1` and at low priority (`nice -n 10`).

Each time is the median of two runs, or of three for one worker on `nug16b` and
`tai17a`. A third round was planned, but the machine was needed for other work. The
runs of a case were within 1% of each other for 1 to 2 workers, 2% for 4, 7% for 8 and
5% for 16.

| benchmark | 1 worker (s) | 2 | 4 | 8 | 16 |
|---|---|---|---|---|---|
| `qap` `Assign`, nug16b | 6.69 | 1.99 | 3.90 | 7.35 | 10.80 |
| `qap` `Assign`, tai17a | 69.59 | 1.99 | 3.91 | 7.26 | 11.28 |
| `qap` `Assign`, scr20 | 19.11 | 2.00 | 3.94 | 7.10 | 10.04 |
| `qap` `Search`, tai40a, 8 seeds | 0.93 | 1.99 | 3.81 | 7.16 | 7.95 |
| `qap` `Search`, tai100a, 8 seeds | 6.00 | 1.99 | 3.96 | 7.73 | 7.58 |
| `klsap`, n = 1,000, k = 100 | 60.86 | 1.98 | 3.80 | 7.05 | 10.66 |

The design asked for a speedup with 8 workers of at least 5 for `Assign`, 6 for
`Search` and 4 for `klsap`, so all three stay. `Search` runs one search per seed, so
with 8 seeds it can't use more than 8 workers.

### One worker against the versions before

The design also asks that one worker is within 2% of the version without workers.
Each version was built with 12 random orders of its functions, as described in
[README.md](README.md#small-differences). Each time is the mean over those builds, of
the median of 2 runs, or 3 for `nug14` and `nug15`. All ran on one core, while other
jobs used other cores.

| benchmark | before | time before (ms) | v0.8 at 5d77aff (ms) | change | margin (2 s.e.) |
|---|---|---|---|---|---|
| `qap` `Assign`, nug14 | cd4e8c4 | 265.9 | 265.6 | −0.1% | 0.8% |
| `qap` `Assign`, nug15 | cd4e8c4 | 1,405.0 | 1,403.4 | −0.1% | 0.7% |
| `qap` `Assign`, had16 | cd4e8c4 | 4,392 | 4,372 | −0.5% | 1.3% |
| `qap` `Search`, n = 25 | ee1fa87 | 4.9 | 4.9 | +0.3% | 1.8% |
| `qap` `Search`, n = 100 | ee1fa87 | 78.4 | 78.7 | +0.3% | 1.0% |
| `klsap`, n = 100, k = 100 | e48c945 | 118.0 | 118.1 | +0.1% | 1.6% |
| `klsap`, n = 1,000, k = 10 | e48c945 | 6,461 | 6,486 | +0.4% | 1.4% |

No difference is larger than its margin. An earlier comparison used one build of each
version and found `Assign` 1.3% to 2.6% slower in 7 runs of 4 instances. That came
from where the linker happened to place the code: the builds of a single version differ
by about 3% on `nug14` and `nug15`.

## Sparse preprocessing (#33)

Date: 2026-12-20. Code: `v0.9` at 8ea368d against the #33 branch at 9b685db,
which starts the sparse `lsap` kernel from Jonker and Volgenant's preprocessing,
then tries three-edge paths for the rows it leaves unassigned. Both ran the #33
`bench_test.go`, which adds the two-cost class to `LargeSparse`. Same machine and
Go version as above. Each benchmark ran at low priority on one pinned core,
alternating the two versions:

    go test -c -o old.test ./lsap   # and new.test, from each version
    AP_BENCH_LARGE=1 GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old.test -test.run '^$' \
        -test.bench 'LargeSparse|SparseUniform10K|SparseIncremental' -test.count 1 -test.benchmem

The machine was idle at first, and a script stopped the runs when other jobs
started, after three rounds. The first round overlapped jobs that were finishing:
its two-cost run of the old code took 1,430 s. The table gives the other two
rounds, in seconds. An earlier run of the branch before the three-edge paths, 6
rounds on an idle machine, gave the same uniform and geometric times within 1%.

| benchmark | before | after | change |
|---|---|---|---|
| `SparseUniform10K` | 0.146, 0.147 | 0.0592, 0.0588 | −60% |
| `SparseIncremental10Kx100` | 0.310, 0.308 | 0.224, 0.225 | −27% |
| `LargeSparse`, uniform, n = 100,000 | 3.45, 3.41 | 1.68, 1.67 | −51% |
| `LargeSparse`, geometric, n = 100,000 | 4.16, 4.14 | 1.95, 1.97 | −53% |
| `LargeSparse`, two-cost, n = 100,000 | 229, 224 | 50.7, 51.1 | −77% |

Augmenting_row_reduction alone, without the three-edge paths, left 187 of 1,000
rows unassigned on a two-cost instance of degree 10, against 120 for the old
Basic_preprocessing and 32 with the paths. Memory grows by about 5% (scratch arrays
of n entries).

## Dense preprocessing (#32)

Date: 2026-12-20. Code: `v0.9` at 9936ef2 against the #32 branch, which starts
the dense `lsap` kernel from the same preprocessing as the sparse one (#33), with
Augmenting_row_reduction capped at 4n row scans a pass. Same machine and Go
version as above. Five rounds on an idle machine (load average 1.4 to 2.7),
alternating the two versions, at low priority on one pinned core:

    AP_BENCH_LARGE=1 GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-lsap.test -test.run '^$' \
        -test.bench 'DenseUniform|DenseIncremental|DenseCopy|LargeDense' -test.count 1 -test.benchmem
    GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-klsap.test -test.run '^$' -test.bench '^BenchmarkDense$' -test.count 1
    GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-qap.test -test.run '^$' -test.bench '^BenchmarkAssign$' -test.count 1

Medians, in milliseconds. "Separate" means every run of one version was faster
than every run of the other.

| benchmark | before | after | change | separate |
|---|---|---|---|---|
| `DenseUniform100` | 0.184 | 0.139 | −25% | yes |
| `DenseUniform1K` | 35.1 | 18.6 | −47% | yes |
| `DenseIncremental1Kx100` | 146 | 129 | −11% | yes |
| `DenseCopy1Kx1K` | 48.9 | 32.8 | −33% | yes |
| `LargeDense`, uniform, n = 1,000 | 34.9 | 18.5 | −47% | yes |
| `LargeDense`, uniform, n = 5,000 | 1,500 | 847 | −44% | yes |
| `LargeDense`, geometric, n = 1,000 | 94.3 | 92.9 | −2% | no |
| `LargeDense`, geometric, n = 5,000 | 7,252 | 6,705 | −8% | yes |
| `LargeDense`, two-cost, n = 1,000 | 7.73 | 10.1 | +30% | yes |
| `LargeDense`, two-cost, n = 5,000 | 221 | 305 | +38% | yes |
| `LargeDense`, Machol–Wien, n = 1,000 | 1,632 | 1,624 | −0.5% | no |
| `LargeDense`, Machol–Wien, n = 2,000 | 13,023 | 13,056 | +0.2% | no |
| `klsap` `Dense`, n = 100, k = 10 | 12.3 | 12.5 | +1.5% | no |
| `klsap` `Dense`, n = 100, k = 100 | 110 | 113 | +2.1% | no |
| `klsap` `Dense`, n = 1,000, k = 10 | 6,127 | 6,245 | +1.9% | no |
| `qap` `Assign`, uniform, n = 9 | 3.15 | 2.84 | −10% | yes |
| `qap` `Assign`, grid, n = 9 | 1.06 | 1.04 | −2% | yes |
| `qap` `Assign`, uniform, n = 12 | 114 | 99.8 | −13% | yes |
| `qap` `Assign`, grid, n = 12 | 69.1 | 61.4 | −11% | yes |

Memory per operation is unchanged in `lsap` and `klsap`. An earlier five-round run
without the cap gave the same uniform and `qap` times, but geometric took 79%
longer at n = 1,000 and 9% longer at n = 5,000: there Augmenting_row_reduction
made about 88n row scans, and took longer than the whole old solve. Two-cost loses
with or without the cap. Its costs tie so often that three edge preprocessing
already assigns every row, and Augmenting_row_reduction's full row scans, about
2n of them, are extra work.

## Dense rectangular `lsap` (#94)

Date: 2026-12-22. Code: the #94 branch, which solves n×m problems natively in
the dense kernel, against `v0.9.0`. Same machine as above; Linux
7.0.0-48-generic, go1.27.0. Five rounds on an idle machine (load average 1.0 to
1.5), alternating the two versions, at low priority on one pinned core:

    AP_BENCH_LARGE=1 GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-lsap.test -test.run '^$' \
        -test.bench 'DenseUniform|DenseIncremental|DenseCopy|LargeDense' -test.count 1 -test.benchmem
    GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-klsap.test -test.run '^$' -test.bench '^BenchmarkDense$' -test.count 1 -test.benchmem
    GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-qap.test -test.run '^$' -test.bench '^BenchmarkAssign$' -test.count 1 -test.benchmem
    # and new-*.test; then, on the new code only:
    AP_BENCH_LARGE=1 GOMAXPROCS=1 nice -n 19 taskset -c 4 ./new-lsap.test -test.run '^$' \
        -test.bench RectDense -test.count 1 -test.benchmem

### Native against padding

`BenchmarkRectDense` times `New` plus `Match` on the n×m problem, against `New`
plus `Assign` on the same problem padded to square with zero rows or columns
(book §5.4.4). Medians of 5 runs, in milliseconds. Native won every run of every
case.

| class | n × m | native | padded | padded / native | native memory | padded memory |
|---|---|---|---|---|---|---|
| uniform | 1,000 × 2,000 | 6.86 | 22.5 | 3.3 | 15.7 MiB | 31.4 MiB |
| uniform | 1,000 × 10,000 | 24.5 | 1,016 | 42 | 78.5 MiB | 782 MiB |
| uniform | 100 × 10,000 | 1.74 | 1,027 | 591 | 8.1 MiB | 782 MiB |
| uniform | 2,000 × 1,000 | 14.7 | 789 | 54 | 15.8 MiB | 31.4 MiB |
| uniform | 10,000 × 1,000 | 70.2 | 7,931 | 113 | 78.6 MiB | 782 MiB |
| geometric | 1,000 × 2,000 | 8.25 | 23.5 | 2.8 | 15.7 MiB | 31.4 MiB |
| geometric | 1,000 × 10,000 | 24.6 | 1,006 | 41 | 78.5 MiB | 782 MiB |
| geometric | 100 × 10,000 | 1.74 | 1,024 | 588 | 8.1 MiB | 782 MiB |
| geometric | 2,000 × 1,000 | 19.5 | 1,180 | 60 | 15.8 MiB | 31.4 MiB |
| geometric | 10,000 × 1,000 | 70.0 | 9,400 | 134 | 78.6 MiB | 782 MiB |

Padding with zero columns (n > m) is much slower than with zero rows, probably
because every row of the padded problem then ties at cost 0 in many columns.

### Augmenting_row_reduction after row reduction

The native solve starts from row reduction. One pass of Augmenting_row_reduction
after it helps everywhere; a second pass, as the square preprocessing makes,
gives back most of the gain. Medians of 3 alternating runs of the native cases,
in milliseconds, on an earlier build of the branch that transposed less
efficiently (hence the slower times for n > m):

| class | n × m | row reduction | + 1 pass | change | + 2 passes |
|---|---|---|---|---|---|
| uniform | 1,000 × 2,000 | 11.8 | 6.99 | −41% | 8.04 |
| uniform | 1,000 × 10,000 | 33.4 | 24.5 | −27% | 30.4 |
| uniform | 100 × 10,000 | 2.38 | 1.70 | −29% | 2.25 |
| uniform | 2,000 × 1,000 | 23.9 | 18.9 | −21% | 20.1 |
| uniform | 10,000 × 1,000 | 117 | 108 | −8% | 113 |
| geometric | 1,000 × 2,000 | 12.9 | 8.20 | −36% | 9.40 |
| geometric | 1,000 × 10,000 | 33.4 | 24.9 | −25% | 30.7 |
| geometric | 100 × 10,000 | 2.28 | 1.71 | −25% | 2.40 |
| geometric | 2,000 × 1,000 | 27.2 | 23.9 | −12% | 25.6 |
| geometric | 10,000 × 1,000 | 118 | 110 | −7% | 115 |

Every change was separated. The kernel keeps one pass. Building the transposed
cost rows at full length, rather than by appending, then cut the times for n > m
by 18–36%, and their memory from 358 MiB to 79 MiB at 10,000 × 1,000.

### Square problems against v0.9.0

Medians, in milliseconds. "Separate" means every run of one version was faster
than every run of the other. Memory per operation grows by 32 bytes, the larger
`LSAP` struct.

| benchmark | v0.9.0 | #94 | change | separate |
|---|---|---|---|---|
| `DenseUniform100` | 0.139 | 0.139 | −0.2% | no |
| `DenseUniform1K` | 18.5 | 18.6 | +0.4% | no |
| `DenseIncremental1Kx100` | 131 | 130 | −0.3% | no |
| `DenseCopy1Kx1K` | 32.8 | 32.8 | −0.2% | no |
| `LargeDense`, uniform, n = 1,000 | 18.5 | 18.5 | 0.0% | no |
| `LargeDense`, uniform, n = 5,000 | 872 | 879 | +0.8% | no |
| `LargeDense`, geometric, n = 1,000 | 93.4 | 93.1 | −0.3% | no |
| `LargeDense`, geometric, n = 5,000 | 7,181 | 7,184 | 0.0% | no |
| `LargeDense`, two-cost, n = 1,000 | 10.1 | 10.0 | −0.4% | no |
| `LargeDense`, two-cost, n = 5,000 | 299 | 299 | +0.1% | no |
| `LargeDense`, Machol–Wien, n = 1,000 | 1,618 | 1,618 | 0.0% | no |
| `LargeDense`, Machol–Wien, n = 2,000 | 12,940 | 12,950 | +0.1% | no |
| `klsap` `Dense`, n = 100, k = 10 | 12.5 | 12.9 | +2.7% | yes |
| `klsap` `Dense`, n = 100, k = 100 | 113 | 116 | +2.7% | yes |
| `klsap` `Dense`, n = 1,000, k = 10 | 6,392 | 6,172 | −3.4% | yes |
| `qap` `Assign`, uniform, n = 9 | 2.84 | 2.88 | +1.6% | no |
| `qap` `Assign`, grid, n = 9 | 1.04 | 1.05 | +0.5% | no |
| `qap` `Assign`, uniform, n = 12 | 99.0 | 100 | +1.4% | yes |
| `qap` `Assign`, grid, n = 12 | 61.3 | 62.4 | +1.7% | no |

The `klsap` differences, in both directions, are code placement. Its time is
about 80% in `path`, whose instructions are the same in both versions; in the
`klsap` test binaries the function starts 32 bytes into a 64-byte line in
v0.9.0 and at the start of one in #94. In the `lsap` binaries the two start
alike, and an earlier build of the branch that placed it as the `klsap` binary
does ran Machol–Wien 3.5% slower. Following [Small differences](README.md#small-differences),
six builds of each version with `-ldflags=-randlayout=1` to `6`, two runs each,
give means of 12.68 and 12.72 ms (+0.3%) at k = 10, and 114.9 and 115.5 ms (+0.6%)
at k = 100. Each version's builds split into a fast group and a slow one, about
3% apart.

## Sparse rectangular `lsap` (#96)

Date: 2026-12-22. Code: the #96 branch, which solves n×m problems natively in
the sparse kernel, against `v0.9.0`. Same machine as above; Linux
7.0.0-48-generic, go1.27.0. Five rounds on an idle machine (load average 0.4 to
1.1), alternating the two versions, at low priority on one pinned core:

    AP_BENCH_LARGE=1 GOMAXPROCS=1 nice -n 19 taskset -c 4 ./old-lsap.test -test.run '^$' \
        -test.bench 'LargeSparse|SparseUniform10K|SparseIncremental' -test.count 1 -test.benchmem
    # and new-lsap.test; then, alternating builds with and without
    # Augmenting_row_reduction:
    GOMAXPROCS=1 nice -n 19 taskset -c 4 ./new-lsap.test -test.run '^$' \
        -test.bench '^BenchmarkRectSparse$' -test.count 1 -test.benchmem

### Native against padding

`BenchmarkRectSparse` times `NewSparseRect` plus `Match` on the uniform class
with 10 edges per row, against `NewSparse` plus `Assign` on the same problem
padded to square with dummy rows of zero cost, each joined to every column.
Medians of 5 runs (10 for padded, which both builds run alike), in
milliseconds. Native won every run.

| n × m | native | padded | padded / native | native memory | padded memory |
|---|---|---|---|---|---|
| 1,000 × 2,000 | 0.279 | 72.8 | 261 | 0.44 MiB | 61.6 MiB |
| 10,000 × 100,000 | 4.17 | — | — | 7.5 MiB | — |

The padded 10,000 × 100,000 case is left out: its 90,000 complete dummy rows
would need 9·10⁹ edges.

### Augmenting_row_reduction after row reduction

As in the dense kernel, one pass after row reduction helps. Medians of 5
alternating runs, in milliseconds:

| n × m | row reduction | + 1 pass | change | separate |
|---|---|---|---|---|
| 1,000 × 2,000 | 0.338 | 0.279 | −17% | yes |
| 10,000 × 100,000 | 4.25 | 4.17 | −1.8% | no |

The kernel keeps one pass.

### Square problems against v0.9.0

Medians, in milliseconds. No run is separated. Memory per operation grows by
32 or 33 bytes, the larger `sparse` struct.

| benchmark | v0.9.0 | #96 | change | separate |
|---|---|---|---|---|
| `SparseUniform10K` | 57.8 | 57.3 | −0.9% | no |
| `SparseIncremental10Kx100` | 221 | 221 | +0.3% | no |
| `LargeSparse`, uniform, n = 100,000 | 1,624 | 1,635 | +0.7% | no |
| `LargeSparse`, geometric, n = 100,000 | 1,897 | 1,902 | +0.3% | no |
| `LargeSparse`, two-cost, n = 100,000 | 48,545 | 48,247 | −0.6% | no |

## k-cardinality `lsap` (#98)

Date: 2026-12-22. Code: the #98 branch, which solves the k-cardinality problem
by Volgenant's transformation with one pooled dummy column, in both kernels,
against `v0.9.0`. Same machine as above; Linux 7.0.0-48-generic, go1.27.0. An
idle machine (load average 1.0 to 2.2), at low priority on one pinned core.
Five rounds of the square benchmarks, alternating the two versions, as for #94
and #96, then five runs of the cardinality benchmarks on the new code:

    GOMAXPROCS=1 nice -n 19 taskset -c 4 ./new-lsap.test -test.run '^$' \
        -test.bench Cardinality -test.count 1 -test.benchmem

A first version put the larger side in the kernel's rows, with a pool of
L − k rows; near k = s it was up to 46 times slower than padding (1,023 ms
against 22.2 for dense uniform 1,000 × 2,000 at k = 999, and 18.5 s for sparse
10,000 × 100,000 at k = 9,999), because every augmentation rescanned the full
pool, so it was replaced by the orientation of the papers, below.

### Native against padding

`BenchmarkCardinalityDense` and `BenchmarkCardinalitySparse` time `New` or
`NewSparseRect`, `SetCardinality(k)` and `Match`, against `New` or `NewSparse`
and `Assign` on the square problem of size n + m − k that `padCardinality`
builds: m − k dummy rows and n − k dummy columns, at cost 0 to every real
element and prohibitive to each other (left out in the sparse form). Medians
of 5 runs, in milliseconds; in every case, every run of one side was faster
than every run of the other.

| class | n × m | k | native | padded | padded / native |
|---|---|---|---|---|---|
| uniform | 1,000 × 1,000 | 100 | 18.8 | 229 | 12 |
| uniform | 1,000 × 1,000 | 500 | 59.6 | 547 | 9.2 |
| uniform | 1,000 × 1,000 | 999 | 50.4 | 27.8 | **0.55** |
| uniform | 1,000 × 2,000 | 100 | 15.7 | 352 | 22 |
| uniform | 1,000 × 2,000 | 500 | 55.3 | 863 | 16 |
| uniform | 1,000 × 2,000 | 999 | 16.3 | 22.6 | 1.4 |
| geometric | 1,000 × 1,000 | 100 | 20.3 | 261 | 13 |
| geometric | 1,000 × 1,000 | 500 | 75.4 | 596 | 7.9 |
| geometric | 1,000 × 1,000 | 999 | 105 | 93.0 | **0.89** |
| geometric | 1,000 × 2,000 | 100 | 20.7 | 457 | 22 |
| geometric | 1,000 × 2,000 | 500 | 64.6 | 1,039 | 16 |
| geometric | 1,000 × 2,000 | 999 | 19.9 | 23.7 | 1.2 |
| sparse uniform, 10 edges per row | 1,000 × 2,000 | 100 | 0.951 | 948 | 998 |
| sparse uniform, 10 edges per row | 1,000 × 2,000 | 500 | 3.26 | 2,505 | 768 |
| sparse uniform, 10 edges per row | 1,000 × 2,000 | 999 | 0.776 | 70.7 | 91 |
| sparse uniform, 10 edges per row | 10,000 × 100,000 | 1,000 | 19.5 | — | — |
| sparse uniform, 10 edges per row | 10,000 × 100,000 | 5,000 | 97.3 | — | — |
| sparse uniform, 10 edges per row | 10,000 × 100,000 | 9,999 | 11.2 | — | — |

Native wins everywhere but on the square 1,000 × 1,000 problems at
k = s − 1, where padding gives a square problem of size 1,001 that starts from
Jonker and Volgenant's full preprocessing, and native loses by 1.8 times
(uniform) and 1.1 times (geometric). The padded 10,000 × 100,000 cases are
left out: their dummy rows alone would need about 10¹⁰ edges.

### The start

Native runs only, three alternating runs of each build on the cases above
(load average 0.4 to 1.9), medians in milliseconds. "Row reduction" is the first version's start: every
row at u = δ, its smallest cost, and the pool filled in row order.
"Bijsterbosch–Volgenant" pools the s − k rows with the largest row minima
([99] §3; see `poolStart`). "+ ARR" adds one pass of Augmenting_row_reduction
on the other k rows.

| case | k | row reduction | B–V | B–V + ARR |
|---|---|---|---|---|
| dense uniform 1,000 × 1,000 | 100 | 98.7 | 18.3 | 18.3 |
| dense uniform 1,000 × 1,000 | 500 | 225 | 58.9 | 54.0 |
| dense uniform 1,000 × 1,000 | 999 | 61.4 | 62.9 | 51.2 |
| dense uniform 1,000 × 2,000 | 100 | 179 | 15.8 | 15.7 |
| dense uniform 1,000 × 2,000 | 500 | 363 | 57.9 | 56.1 |
| dense uniform 1,000 × 2,000 | 999 | 28.7 | 20.4 | 16.4 |
| dense geometric 1,000 × 1,000 | 100 | 102 | 20.1 | 20.2 |
| dense geometric 1,000 × 1,000 | 500 | 238 | 71.5 | 68.1 |
| dense geometric 1,000 × 1,000 | 999 | 109 | 116 | 106 |
| dense geometric 1,000 × 2,000 | 100 | 175 | 20.7 | 20.7 |
| dense geometric 1,000 × 2,000 | 500 | 391 | 70.5 | 64.7 |
| dense geometric 1,000 × 2,000 | 999 | 30.4 | 22.8 | 20.2 |
| sparse 1,000 × 2,000 | 100 | 11.0 | 0.949 | 0.946 |
| sparse 1,000 × 2,000 | 500 | 26.1 | 3.24 | 3.18 |
| sparse 1,000 × 2,000 | 999 | 0.848 | 0.830 | 0.768 |
| sparse 10,000 × 100,000 | 1,000 | 1,812 | 19.9 | 19.9 |
| sparse 10,000 × 100,000 | 5,000 | 3,864 | 98.0 | 96.9 |
| sparse 10,000 × 100,000 | 9,999 | 11.2 | 10.5 | 10.4 |

The Bijsterbosch–Volgenant start is up to 90 times faster than row reduction,
and adding Augmenting_row_reduction is up to 20% faster again, with no case
where it is separately slower. Both are kept.

### Square problems against v0.9.0

Medians of 5 alternating runs, in milliseconds. "Separate" means every run of
one version was faster than every run of the other. The dense `path` loop is
back in v0.9.0's shape, which removes the first version's Machol–Wien
(+11%) and `klsap` (+4–7%) slowdowns.

| benchmark | v0.9.0 | #98 | change | separate |
|---|---|---|---|---|
| `DenseUniform100` | 0.140 | 0.139 | −0.3% | no |
| `DenseUniform1K` | 18.6 | 17.8 | −4.4% | yes |
| `DenseIncremental1Kx100` | 131 | 119 | −9.6% | yes |
| `DenseCopy1Kx1K` | 32.5 | 31.8 | −2.2% | yes |
| `LargeDense`, uniform, n = 1,000 | 18.6 | 17.8 | −4.4% | yes |
| `LargeDense`, uniform, n = 5,000 | 865 | 823 | −4.8% | yes |
| `LargeDense`, geometric, n = 1,000 | 93.5 | 88.6 | −5.1% | yes |
| `LargeDense`, geometric, n = 5,000 | 7,134 | 6,890 | −3.4% | yes |
| `LargeDense`, two-cost, n = 1,000 | 10.1 | 10.3 | +1.8% | yes |
| `LargeDense`, two-cost, n = 5,000 | 305 | 306 | +0.1% | no |
| `LargeDense`, Machol–Wien, n = 1,000 | 1,619 | 1,644 | +1.5% | yes |
| `LargeDense`, Machol–Wien, n = 2,000 | 13,000 | 13,230 | +1.8% | no |
| `klsap` `Dense`, n = 100, k = 10 | 12.5 | 12.5 | 0.0% | no |
| `klsap` `Dense`, n = 100, k = 100 | 113 | 114 | +0.6% | no |
| `klsap` `Dense`, n = 1,000, k = 10 | 6,370 | 5,890 | −7.5% | yes |
| `qap` `Assign`, uniform, n = 9 | 2.84 | 2.91 | +2.5% | yes |
| `qap` `Assign`, grid, n = 9 | 1.04 | 1.05 | +0.8% | no |
| `qap` `Assign`, uniform, n = 12 | 98.3 | 101 | +2.2% | yes |
| `qap` `Assign`, grid, n = 12 | 61.3 | 62.5 | +2.0% | no |
| `SparseUniform10K` | 57.5 | 58.0 | +0.9% | no |
| `SparseIncremental10Kx100` | 220 | 222 | +1.0% | yes |
| `LargeSparse`, uniform, n = 100,000 | 1,640 | 1,655 | +0.9% | no |
| `LargeSparse`, geometric, n = 100,000 | 1,914 | 1,930 | +0.8% | no |
| `LargeSparse`, two-cost, n = 100,000 | 49,260 | 49,480 | +0.5% | no |

The two `qap` slowdowns above 2% persist under the [Small differences](README.md#small-differences)
procedure, six builds of each version with `-ldflags=-randlayout=1` to `6`, two
runs each, but the gap was already there before this PR. Means of the 12 runs,
in milliseconds, against `v0.9.0` and against this PR's base (the #96 branch,
2d9260b), after the pool helpers were shared between the kernels (load average
0.4 to 2.5):

| benchmark | v0.9.0 | base | #98 | #98 / base | #98 / v0.9.0 | base / v0.9.0 |
|---|---|---|---|---|---|---|
| uniform, n = 9 | 2.83 | 2.89 | 2.91 | +0.7% | +2.9% | +2.2% |
| grid, n = 9 | 1.04 | 1.06 | 1.07 | +0.5% | +2.1% | +1.6% |
| uniform, n = 12 | 98.7 | 101 | 101 | −0.1% | +1.8% | +1.9% |
| grid, n = 12 | 61.1 | 62.3 | 62.8 | +0.9% | +2.8% | +1.9% |

Against the base, no difference is separated (every build's range overlaps
the other's), so this PR adds at most about a point. The rest, about 2%,
came with the rectangular PRs.

The shared pool helpers were also timed against the commit before them on the
native k-cardinality cases above, three alternating runs: from −9.4% to +0.9%,
the separated ones all but one faster (dense uniform 1,000 × 2,000, k = 100,
+0.9%).

## `qap` on the square `lsap` path (#102)

Date: 2026-12-22. `qap`'s `BenchmarkAssign` calls `LSAP.ReducedCost` about m²
times per search node. A bisect over v0.10's merges, six builds per version
with `-ldflags=-randlayout=1` to `6` and two runs each (see
[Small differences](README.md#small-differences)), one pinned core, load
average below 2.6, found two causes:

- #94: the transposition swap and the square check took `ReducedCost` and
  `Assign` over Go's inlining budget of 80 (81 and 86). Named results bring
  them to 75 and 80.
- #98: `dense.inRange` gained a branch on the pool, through `realCols`, and
  `assign` copied its result with `slices.Clone`, which goes through
  `growslice`. `inRange` now tests `j < cols && j != pool`, and the copy uses
  `make` and `copy`.

Means of the 12 runs against `v0.9.0`, uniform costs:

| version | n = 9 | n = 12 |
|---|---|---|
| #97 merged, before | +1.9% | +2.7% |
| #97 with the inlining fix | +0.7% | +0.9% |
| #98 with the inlining fix | +2.6% to +3.0% | +2.3% to +2.9% |
| #98 with both fixes | +0.9% | +1.0% |


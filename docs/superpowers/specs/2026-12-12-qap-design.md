# Quadratic assignment (`qap`): design

Issue #25. Milestone v0.7. Status: approved by the owner on
2026-12-12.

## Why

In a quadratic assignment problem, the cost of putting facility i at location
j depends on where every other facility goes. Given n×n matrices A (flow
between facilities), B (distance between locations) and C (placement cost),
find the permutation φ that minimizes

    ∑_i ∑_k a_ik · b_φ(i)φ(k) + ∑_i c_iφ(i)

This is the Koopmans–Beckmann form (book §7.1.1, equation 7.1). It models
facility layout, circuit placement, keyboard design and graph matching. It is
NP-hard and hard in practice, so one solver can't do everything: proving
optimality works only for small n, and large problems need a heuristic.

## Goals

- **Exact:** a proven optimum for small instances, and a valid lower bound
  when stopped early.
- **Heuristic:** good solutions for n up to a few hundred.
- One type that does both, so a heuristic solution prunes the exact search.
- Never claim a solution is optimal unless it is proven.

## Non-goals for v0.7

- Lawler's general form with n⁴ costs (book §7.1.1, equation 7.2).
- Sparse input. A missing entry in A or B means zero, not a forbidden
  assignment as in the other packages, so `NewSparse` would mislead.
- `Fix`. Nothing needs it yet, and forbidden pairs complicate the heuristic.
  It can be added without breaking anything.
- Solving in parallel.

## What to expect from the exact solver

The roadmap said n ≤ about 30. That isn't realistic with the Gilmore–Lawler
bound. The book reports nug30 took 7 CPU-years with a stronger bound in 2002,
and 2.5 with a stronger one still in 2007 (§8.1.4).

A throwaway prototype was run on QAPLIB on 2026-12-11, with one thread and
some other load on the machine. It used the bound and branching below, and
started from the known optimum, which is the best case for pruning.

| Instances | n | Result |
|---|---|---|
| nug12, had12, rou12, tai12a, chr12a | 12 | under 0.1 s each |
| nug14, nug15, rou15, tai15a, scr15 | 14-15 | 0.03 s to 9 s |
| had16, nug16b | 16 | 9 s and 14 s |
| esc16a, esc16b | 16 | **not finished in 60 s** |
| tai17a, nug18, had20 | 17-20 | not finished in 75 s |
| chr18a, scr20, chr25a | 18-25 | 0.07 s, 38 s and 1.8 s |

So the honest claim is **n up to about 15 in seconds, and more when the
structure helps**. The esc instances are small but highly symmetric, which
defeats this bound. The roadmap row now says so.

## Approaches (for the exact solver)

1. **Branch-and-bound with the Gilmore–Lawler bound (proposed).** Each bound
   is one `lsap` solve, whose reduced costs also prune children. It is the
   simplest method and gives proven answers to check everything else against.
2. **Branch-and-bound with the Hahn–Grant dual bound** (book §7.6.2). Much
   tighter, and also built on linear assignment, but it works on n⁴ costs. The
   book says it gave good results. This is the first thing to try if
   benchmarks show approach 1 is too weak, as a follow-up issue.
3. **Integer programming.** Needs a solver, and this module is standard
   library only. Rejected.

## Design

### Package `qap`

Type `QAP`, binary `cmd/qap`, following the acronym rule.

```go
// New returns a solver. c may be nil. It copies its input.
func New[T ap.Integer](a, b, c [][]T) (*QAP[T], error)

// Search runs the heuristic for the given number of iterations and returns
// the best permutation known. The same seed gives the same result.
func (q *QAP[T]) Search(iterations int, seed uint64) ap.Permutation

// Assign searches for a proven optimum. If ctx ends first, it returns the
// best permutation known and ctx's error.
func (q *QAP[T]) Assign(ctx context.Context) (ap.Permutation, error)

func (q *QAP[T]) Cost() T       // Cost of the best permutation known.
func (q *QAP[T]) Bound() T      // Proven lower bound on the optimal cost.
func (q *QAP[T]) Optimal() bool // Whether Cost is proven optimal.
func (q *QAP[T]) Copy() *QAP[T]
```

- `Search` can be called repeatedly and keeps the best solution. `Assign`
  starts from it, so `Search` then `Assign` is the normal use. `Assign` on a
  new solver runs a short search first.
- **A departure:** `Assign` takes a `context.Context`, unlike the other
  solvers. They always finish in reasonable time. This one may not, so a
  caller must be able to stop it and keep what it found.
- Every permutation is feasible, so `ap.ErrInfeasible` is never returned.
- **Overflow.** `New` rejects matrices for which any sum in the solver could
  overflow `T`, based on n and the largest magnitudes in A, B and C. `lsap`
  dropped this kind of up-front check because it rejected usable costs. Here
  the products make it simpler and safer, and `int64` should leave plenty of
  room; a test confirms that every QAPLIB instance is accepted.

### Exact: `Assign`

- **Bound.** Gilmore–Lawler (book §7.5.1, equation 7.67), applied to the
  unplaced facilities and free locations. Costs between placed and unplaced
  facilities are linear, so they go into the assignment matrix exactly.
- **Branching.** One facility to every free location, or one location to every
  unplaced facility (the polytomic scheme of Mautor and Roucairol, book
  §8.1.2). Choose the row or column with the fewest children left after
  pruning, then the largest total of reduced costs.
- **Pruning.** A child is cut if the bound plus its reduced cost can't beat
  the best solution. If A and B are symmetric, C is absent and either diagonal
  is zero, every cost is even, so a child must improve by at least 2.
- **Order.** Depth first, cheapest child first. Memory is O(n³) at most.
- **`Bound` when stopped.** The smallest bound among subtrees not yet
  finished, or the root bound if that is larger.

### Heuristic: `Search`

- **Robust tabu search** (Taillard 1991, book §8.2.5): move to the best swap
  of two facilities, forbidding recent placements for a random number of
  iterations.
- **O(n²) per iteration.** Keep the cost change of every swap and update it
  with Frieze et al.'s formula (book equation 8.4). The book gives symmetric
  formulas; the general ones for asymmetric matrices with nonzero diagonals
  were checked against direct evaluation in the prototype.
- **Parameters.** Tenure between 0.9n and 1.1n, and aspiration after 2n²
  iterations, as Paul (arXiv:1010.0157) restates Taillard's. Other multiples
  of n² from 1 to 10 did no better overall on QAPLIB. Checked against
  Taillard's paper later (#76): the tenure matches, and he tunes the
  aspiration for each instance instead.

Five prototype runs per instance, from random starts, with up to 200,000
iterations:

| Instance | Runs reaching the best known cost | Average gap | Time per run |
|---|---|---|---|
| nug30, tho30, tai20b, bur26a, lipa50a | 5 of 5 | 0% | under 0.3 s |
| kra30a | 4 of 5 | 0.27% | 1.0 s |
| chr25a | 2 of 5 | 1.88% | 1.1 s |
| tai40a | 0 of 5 | 0.56% | 3.5 s |

That is a good baseline. Others, such as restarts, reactive tabu search or a
hybrid genetic algorithm, must beat it on the benchmarks to be added.

### `cmd/qap`

- Input: `{"a": [[...]], "b": [[...]], "c": [[...]]}`, with `"c"` optional.
- Flags: `-iterations` and `-seed` for the search, `-time` to limit the exact
  solve, `-heuristic` to skip it, plus `-scale`, `-cycles` and `-matrix`.
- `-time` defaults to 10 s, so that the command always ends. It doesn't include
  the tabu search, whose default is 10,000 iterations.
- Overflow found while solving exits 3, as in `lsap`. Costs that `New` rejects as
  too large exit 1.
- `-scale s` scales A and B by s and C by s², so costs are divided by s².
- Output adds a new status, `"feasible"`, for a solution not proven optimal:

  ```json
  {"status":"feasible","cost":6124,"bound":4539,"permutation":[...]}
  ```

  (The bound here is only an illustration.)

### Python and binary input

`ap.qap(a, b, c=None, *, iterations, seed, time_limit, heuristic, scale)`
returns the cost, bound, permutation and whether it is optimal. The binary
input format gets a new kind for two or three dense matrices.

## Tests

- **Brute force** for n ≤ 7: `Assign` matches it on random instances with
  asymmetric matrices, nonzero diagonals, negative entries and ties.
- **Bounds** never exceed the optimum, at the root, at inner nodes, and when
  stopped early.
- **Swap formulas** match direct evaluation, and the running cost matches a
  recomputed one after a long search.
- **Determinism:** the same seed gives the same result.
- **Cancelling** `Assign` returns promptly with a valid permutation.
- **Overflow** limits are tested at the boundary with small integer types.

## Benchmarks

- In the repo: generated instances, uniform random and grid distances, in
  `internal/instances`, each citing its source.
- **QAPLIB is opt-in and not copied into the repo.** The pages checked state
  no license. A test reads the files from a directory named by `AP_QAPLIB`
  and skips if it isn't set; `bench/README.md` says where to get them.
- Some QAPLIB solution files list the inverse permutation (`kra30a` and
  `tho30` do), so the reader accepts either direction. `kra32`'s lists a
  permutation that costs less than the file says, so the reader uses its cost.
- `bench/RESULTS.md` records the time to prove optimality, and the gap to the
  best known cost at a fixed number of iterations.

## Delivery

One issue and PR each, into `v0.7`:

1. `qap` with `New`, the Gilmore–Lawler bound and `Assign`.
2. `Search`, and `Assign` starting from it.
3. `cmd/qap`, the binary input kind and the Python function.
4. QAPLIB benchmarks and results, and the corrected roadmap row.

## Sources

Checked against the book's bibliography. The papers themselves haven't been
read yet; the builder checks each against the original where it's available.

- T.C. Koopmans, M.J. Beckmann. Assignment problems and the location of
  economic activities. *Econometrica* 25:53–76, 1957. [444]
- P.C. Gilmore. Optimal and suboptimal algorithms for the quadratic assignment
  problem. *SIAM J. Appl. Math.* 10:305–313, 1962. [323]
- E.L. Lawler. The quadratic assignment problem. *Management Sci.* 9:586–599,
  1963. [466]
- T. Mautor, C. Roucairol. A new exact algorithm for the solution of quadratic
  assignment problems. *Discr. Appl. Math.* 55:281–293, 1994. [504]
- E.D. Taillard. Robust taboo search for the quadratic assignment problem.
  *Parallel Comput.* 17:443–455, 1991. [661]
- A.M. Frieze, J. Yadegar, S. El-Horbaty, D. Parkinson. Algorithms for
  assignment problems on an array processor. *Parallel Comput.* 11:151–162,
  1989. [300]
- P.M. Hahn, T.L. Grant. Lower bounds for the quadratic assignment problem
  based upon a dual formulation. *Oper. Res.* 46:912–922, 1998. [370]
- R.E. Burkard, S.E. Karisch, F. Rendl. QAPLIB - a quadratic assignment
  problem library. *J. Glob. Optim.* 10:391–403, 1997. [155]

## Decided by the owner (2026-12-12)

1. The exact solver aims at n up to about 15 in v0.7. A stronger bound is a
   follow-up.
2. `Assign` takes a context. The other solvers keep `Assign()`.
3. `Fix` waits.

## Left to the builder

- The exact overflow rule, and how it fits `lsap.New`'s own limits.
- Whether bounds use `lsap` directly or a kernel that reuses its memory.
- Default iteration count and time limit.

# Rectangular and k-cardinality LSAP: design

Issue #90. Milestone v0.10. Status: approved by the owner on 2026-12-21.

## Why

`lsap` solves only square problems: `New` rejects a non-square matrix,
`NewSparse(n, edges)` takes one size, and `Assign` returns an `ap.Permutation`.
Many real problems aren't square. There may be more candidates than slots, or
only k pairs may be wanted from a larger matrix. SciPy's `linear_sum_assignment`,
the main point of comparison for `ap`, accepts rectangular input. The roadmap and
the [literature review](2026-12-20-literature-review.md) (§1 items 3–6, §3 item 14)
make this the next `lsap` milestone, with Crouse (2016) as the reference design.
(Amended 2026-12-22: the design follows Volgenant's rectangular LAPJV [677] as
Bijsterbosch and Volgenant [99] describe it, and Volgenant's k-cardinality
transformation [679]. Crouse (2016) could not be obtained and is a "see also".)

## Goals

- `lsap` solves an n×m problem with n ≠ m, dense or sparse, assigning
  min(n, m) pairs.
- `lsap` solves the k-cardinality problem: assign exactly k pairs, for any
  1 ≤ k ≤ min(n, m), at least cost.
- Each returns optimal dual prices and reduced costs that prove the answer, as
  square problems do now.
- Nothing that exists today changes behavior or slows down. Square problems
  with the default k take today's code path.
- The CLI and `apsolve.lsap` accept the same problems.

## Non-goals

- Rectangular or k-cardinality ranking in `klsap`. It can come later (Crouse
  (2016) is a candidate source, not yet checked). `klsap` stays square.
- Rectangular `lbap`, `qap`, or semi-assignment.
- Dell'Amico and Martello's specialized k-cardinality codes (book §5.4.2, [222],
  [224]). The transformation below is the book's alternative.

## Anti-goals

- A slower square solver. The square path must benchmark the same as v0.9.0.
- Breaking the existing API. Everything here is additive.
- Materializing dummy rows or columns for k-cardinality: there can be nearly
  max(n, m) of them, each joined to every element of the other side (see
  "k-cardinality" below).

## Approaches

Three were considered; the owner chose the second.

1. **Pad to square.** Add zero-cost dummy rows (and, for k, dummy rows and
   columns) and run today's solvers unchanged. Cheapest to build, and `Fix`,
   `Copy` and the JV preprocessing keep working. But the work grows with
   max(n, m)²: 100×10,000 becomes 10,000×10,000. Sparse padding needs every
   dummy row joined to every column.
2. **Native rectangular, with k by dummy columns (chosen).** Each kernel assigns
   from the smaller side, transposing internally if there are more rows than
   columns, so the work grows with n·m. k-cardinality uses a transformation in
   the style of Volgenant (book §5.4.2, [679]; Bijsterbosch and Volgenant [99]):
   zero-cost dummies on the smaller side, so that exactly k real pairs are
   formed. One rectangular core serves both. Approach 1 is the baseline it must
   beat in benchmarks; if it doesn't, padding stays, as the repo's rules require.
3. **Native rectangular, with k by stopping after k augmentations.** Successive
   shortest paths give the optimum at every cardinality (Rosenmann 2022), but
   each step must take the cheapest path from *any* free row. Both kernels work
   one row at a time today, so this needs a second search. It is the fallback
   if dummy columns prove slow.

## API

All additions; nothing existing changes signature.

```go
// New accepts any non-empty, non-ragged n×m matrix. Square matrices behave as now.
func New[T ap.Integer](costs [][]T) (*LSAP[T], error)

// NewSparseRect returns a solver for the nU×nV problem whose allowed edges are
// edges. NewSparse(n, edges) is NewSparseRect(n, n, edges).
func NewSparseRect[T ap.Integer](nU, nV int, edges []ap.Edge[T]) (*LSAP[T], error)

// SetCardinality asks for exactly k pairs. The default, and k < 1, mean
// min(nU, nV). Like Reset, it drops fixes and the current solution, since a
// change of k rebuilds the kernel's pool. It returns an
// error if k > min(nU, nV), or if the dummy cost δ (see the design) would not
// fit in T, and then leaves the solver as it was.
func (a *LSAP[T]) SetCardinality(k int) error

// Match solves, and returns m with m[u] = the column assigned to row u, or -1.
// It returns ap.ErrInfeasible if no assignment of the requested cardinality
// exists, and ap.ErrOverflow as Assign does.
func (a *LSAP[T]) Match() ([]int, error)
```

- `Assign` is unchanged for square problems with the default cardinality. For
  any other problem it returns `ap.ErrInfeasible`, as `mcm`'s `Assign` does for
  a non-square graph, and the caller uses `Match`. Its doc comment says so.
- `Reset(costs)` accepts rectangular matrices and resets the cardinality to the
  default.
- `Cost`, `DualPrices`, `ReducedCost`, `Fix` and `Copy` work for every problem.
  `Fix(u, v, ...)` and `ReducedCost(u, v)` take original row and column indices.
- `DualPrices` returns `len(U) = nU` and `len(V) = nV`, plus one more value,
  W, for k-cardinality; see the next section.

## Dual prices

Rectangular and k-cardinality LSAP are the linear program

    min Σ c[i][j]·x[i][j]
    s.t. Σ_j x[i][j] ≤ 1 (rows), Σ_i x[i][j] ≤ 1 (columns), Σ x[i][j] = k, x ≥ 0

with the side that must be fully assigned holding with equality when
k = min(n, m). Its dual is

    max Σ u[i] + Σ v[j] + k·w
    s.t. u[i] + v[j] + w ≤ c[i][j], u ≤ 0 and v ≤ 0 on the sides with "≤"

A row or column that is left unassigned must have dual price 0
(complementary slackness).

- **Rectangular, k = min(n, m):** w is redundant and is 0. The larger side has
  prices ≤ 0, and 0 on every unassigned element. The smaller side's prices are
  free.
- **k < min(n, m):** w is needed. Its value comes from the dummy pool's price;
  see "Dual prices under the transformation" below.

`ap.DualPrices` gains a field `W T` (JSON `"w"`, omitted when 0). It is 0 for
every square problem, so existing callers see no change. `ReducedCost(u, v)`
returns c[u][v] − U[u] − V[v] − W.

## Algorithm

### Orientation

Let s = min(n, m) and L = max(n, m). The kernel's rows are the side it must
assign fully, which is always the smaller side (amended 2026-12-22; see
"k-cardinality"). If that isn't the caller's rows, the kernel stores the
transpose and maps indices in and out at the API (`Match`, `DualPrices`,
`ReducedCost`, `Fix`). Square problems with k = n never transpose.

### Native rectangular solve (s rows, L ≥ s columns)

Both kernels already augment one row at a time along shortest paths (dense:
Lawler's Hungarian, book Algorithms 4.4 and 4.5; sparse: Hungarian_SP, book
Algorithms 4.9 and 4.10). They solve an s×L problem unchanged **provided every
free column has the same price**, which the search treats as the sink. Starting
from v = 0, a column's price only falls while it is in the search tree, and a
column joins the tree only once it is assigned or is the end of the path, which
then becomes assigned. Assigned columns stay assigned. So free columns stay at 0,
and assigned ones at ≤ 0, as the dual above needs. This is Volgenant's
rectangular LAPJV, RJV ([677], as Bijsterbosch and Volgenant describe it in [99]
§2: no column reduction, Augmenting_row_reduction from v = 0, free jobs at price
0, v ≤ 0). See also Crouse (2016).

- **Initialization for non-square problems:** column reduction sets a free
  column's price to its column minimum, which breaks the rule. So non-square
  problems start from row reduction (u[i] = the row minimum, v = 0) and then a
  greedy pass that assigns each row to a free column of reduced cost 0. Whether
  Reduction_transfer and Augmenting_row_reduction (book Algorithms 4.12, 4.13)
  help afterwards is for benchmarks to decide. Both only lower the price of a
  column they assign, so they keep the rule.
- **Overflow:** the margin rules in the
  [overflow design](2026-11-26-lsap-overflow-design.md) carry over with n
  replaced by the larger side wherever it bounds a sum of costs. The builder
  rechecks each bound.
- **Cost of a forbidden edge:** `bigM` uses s, the number of pairs, in place of
  n. An assignment without M costs at most s·maxC, and one with M at least
  M + (s − 1)·minC, so s suffices and accepts more costs than the larger side
  would. (Changed from the larger side in the dense rectangular PR, #94.)

### k-cardinality

*(Amended 2026-12-22. The first version put the larger side in the rows with
L − k dummies. It was correct but up to 4,400× slower than k = s near k = s,
because the pool held about L rows that every augmentation rescanned. The
papers, once obtained, give the orientation below.)*

The kernel's rows are the smaller side, as for k = s. Add s − k dummy columns,
each joined to every row at cost

    δ = min(0, minC − 1)

where minC is the smallest real cost. This is Volgenant's transformation
([679] §2: an m×(n + m − k) problem with m − k slack columns, after shifting
costs to be positive; δ below every real cost is that shift). Every row must be
assigned, so:

- **At least k real pairs:** at most s − k rows can go to dummies.
- **At most k real pairs:** with more than k real pairs some dummy is free, and
  moving one real pair's row to it changes the cost by δ − c < 0.

So an optimum has exactly k real pairs. Report `Cost` as the kernel's cost
minus (s − k)·δ. δ must be strictly below minC: with δ = 0, costs of 0 or less
give more than k pairs (c = [[−1, −1], [−1, −1]], k = 1). Brute-force tests
check it for every k, including negative and all-equal costs.

- **Overflow:** δ widens the cost range by at most 1. `New` and `NewSparseRect`
  already reject the smallest value of T as a cost. They must also reject
  minC − 1 being the smallest value when k < s, which `SetCardinality` checks.
  bigM and the margins use the widened range.
- **The dummies are one pooled column** with capacity s − k and one price v_p,
  never stored per dummy. [679] §2 itself aggregates the slack columns into one
  column, which turns the problem into a semi-assignment problem (Kennington
  and Wang, book [432], adapted LAPJV to it).
  - While the pool has spare capacity it is a free column. The search stops
    on reaching it, so it is never inside the tree and keeps the free price.
  - Once full, it acts as an assigned column.
  - When the search labels it, every row assigned to the pool joins the tree
    at the same distance, since each has reduced cost 0 on its pool edge.

  How each kernel represents the pool is the builder's call.
- **Start:** Bijsterbosch and Volgenant ([99] §3) initially assign to the
  dummies the s − k rows with the largest row minima and leave the k rows with
  the smallest minima free. Let B be the smallest row minimum among the
  pooled rows. With v = 0, v_p = δ − B ≤ 0, pooled rows at u = B and free rows
  at their row minimum (≤ B), every reduced cost is ≥ 0 and pooled rows are
  tight on the pool edge. (Amended 2026-12-22: the first text set v_p = 0, which
  gives free rows a negative reduced cost on the pool edge; Task 5R found it.)
  One Augmenting_row_reduction pass on the free rows won in benchmarks.
- **Infeasibility:** if the real edges admit no matching of size k, some
  kernel row can reach neither a real column nor spare pool capacity, and
  `Match` returns `ap.ErrInfeasible`.

#### Dual prices under the transformation

The smaller side's elements are equality rows in the kernel, with free prices
a[i]. The pool's price is v_p, and its edge constraint is a[i] + v_p ≤ δ, tight
for any i assigned to the pool. Report:

- the smaller side's price a[i] + v_p − δ: ≤ 0, and 0 when i is unassigned;
- the larger side's price as the kernel's column price;
- w = δ − v_p.

Each original constraint then reads (a[i] + v_p − δ) + v[j] + (δ − v_p) =
a[i] + v[j] ≤ c[i][j], which is the kernel's own constraint. The pool is full,
so the kernel's dual objective is Σ a + Σ v + (s − k)·v_p, which equals the
kernel's cost. The reported objective is Σ(a + v_p − δ) + Σ v + k·(δ − v_p) =
kernel cost − (s − k)·δ, which equals `Cost`. Complementary slackness carries
over the same way.

### Fix and incremental re-solves

`Fix` forbidding an assigned edge frees its row and column. In a square problem
the column is reassigned. In a rectangular one it may stay free with a price
below 0, which breaks the equal-free-price rule. The simple correct rule is that
a rectangular or k-cardinality solver re-solves from scratch after a `Fix` that
frees a column with a price other than the free price. A cheaper repair, such as
giving the freed column a terminal cost in the search, is the builder's call if
tests prove it correct. `klsap`, the only caller that re-solves often, stays
square, so this path isn't performance-critical in v0.10.

## CLI (`cmd/lsap`)

- **Input:**
  - Dense input may be any n×m JSON array of arrays, or the binary format, whose
    header already carries rows and columns.
  - Sparse JSON input also accepts `{"nu": .., "nv": .., "edges": [...]}`, as
    `mcm` does. `{"n": ..}` stays.
  - The relaxed shape checks are for `lsap` only. `lbap` and `klsap` still
    reject non-square input.
- **`-k`:** a new flag that sets the cardinality. 0, the default, means
  min(n, m).
- **Output:**
  - When the answer is a full square assignment, output is exactly as now:
    `"permutation"`, `-cycles` and `-matrix`.
  - Otherwise there is a `"matching"` array, one entry per row with the
    column or −1, and no `"permutation"`. `-cycles` and `-matrix` are then
    omitted, as in `mcm`.
  - `-dual` adds `"w"` when it isn't 0.
  - `-rc` gives an n×m matrix for dense input.

## Python (`apsolve.lsap`)

- Accepts rectangular arrays, `Edges` with any shape, and SciPy sparse
  matrices, plus `k: int | None = None`.
- `LSAPResult` gains `matching: list[int]`, always filled. `permutation` becomes
  `list[int] | None` and is `None` when `matching` has a −1 or the problem isn't
  square. It also gains `w`, set when duals are returned.
- `lbap` and `klsap` still raise `InvalidProblemError` for non-square input.

## Tests

- Test first, as always.
- `internal/bruteforce` gains `MinSumK(c, ok, k)`: the least cost of any k pairs
  from distinct rows and columns of a rectangular c.
- Check both kernels against it for every k from 1 to min(n, m), on random
  rectangular and square problems with n, m ≤ 7, both orientations, sparse
  masks, and negative costs.
- On every solve, check:
  - the dual constraints;
  - complementary slackness, including 0 on unassigned rows and columns, and
    sign;
  - that the dual objective equals `Cost`.
- `Fix` and `Copy` on rectangular and k-cardinality solvers, against brute
  force.
- Overflow tests in the style of `overflow_test.go`, with narrow T on
  rectangular problems.
- Existing square tests pass unchanged, including pinned dual prices.

## Benchmarks

- Dense: uniform and geometric costs at 1,000×2,000, 1,000×10,000, 100×10,000,
  and the transposes of the first two.
- Sparse: uniform at 10,000×100,000, degree 10.
- k-cardinality: k = s/10, s/2 and s − 1 on dense 1,000×1,000 and 1,000×2,000,
  and on the sparse instance.
- Each against the same problem padded to square through the v0.9.0 API: zero
  rows for rectangular, and Volgenant's square transformation for k. Native code
  stays only where it wins. The square benchmarks must show no regression.
- Benchmarks follow the shared-machine rules: one core, low priority, and only
  when the machine is idle.

## Citations

Each new kernel path cites, in its doc comment and in `lsap/doc.go`:

- Volgenant [677] and Bijsterbosch and Volgenant [99] §2 (book §5.4.4), the
  rectangular solve; Crouse 2016 as "see also", from its bibliographic record;
- Volgenant [679] §2 (book §5.4.2), the k-cardinality transformation and the
  pooled column; [99] §3, the start.

Each gets an entry in the README References.

## Deliverables (one issue and PR each, into `v0.10`)

1. **Design (this doc).**
2. **`internal/bruteforce` `MinSumK`, and `ap.DualPrices.W`.**
3. **Dense rectangular**, including orientation, `Match`, and the `Assign`
   rule.
4. **Sparse rectangular**, including `NewSparseRect`.
5. **k-cardinality in both kernels.**
6. **CLI and Python.**

Each of 3, 4 and 5 carries its own benchmarks, run against padding and against
the v0.9.0 square benchmarks. That way a loss shows up in the PR that causes
it, not after everything is built.

- **Square regression:** a PR that slows square problems is fixed or dropped.
- **Native loses everywhere:** that deliverable becomes padding inside `lsap`,
  behind the same API.
- **Mixed results:** if native wins on some shapes and loses on others, the
  solver may choose by shape (for example, pad when the sides are within a
  small ratio of each other). The rule and its benchmark go in the PR.

## Kernel shape

Generalize the existing `dense` and `sparse` kernels to nRows × nCols, rather
than adding rectangular copies beside them, so that preprocessing, `Fix`, `Copy`
and the overflow code aren't duplicated.

- Square problems with k = n keep today's preprocessing.
- The square benchmarks in each PR guard the hot loops, such as `path`'s scan
  over columns.
- The sparse kernel's check that rejects a column with no edges applies only
  when that side must be fully assigned.

## Left to the builder

- How the dummy pool is represented in each kernel.
- Whether JV preprocessing steps help non-square problems.
- Any cheaper incremental repair after `Fix`, if tests prove it correct.
- Exact overflow margins for the larger side.

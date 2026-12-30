# Rectangular and k-cardinality LSAP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `lsap` solves n×m problems and problems that ask for exactly k pairs, dense and sparse, with dual prices that prove the answer, in Go, the CLI and Python.

**Architecture:** The `dense` and `sparse` kernels are generalized from n×n to rows×cols, where the kernel's rows are always the side that must be fully assigned. `LSAP` owns orientation: it transposes the input if needed and maps indices, matches and prices back. For k < min(n, m), the kernel gets one extra column, the pool, with cost δ on every row and capacity s − k (amended 2026-12-22, Task 5R).

**Tech Stack:** Go 1.27, standard library only; Python (`uv`, numpy, pytest, mypy, ruff) for `apsolve`.

**Spec:** `docs/superpowers/specs/2026-12-21-rectangular-lsap-design.md`

## Global Constraints

- Standard library only; library costs are integers (`ap.Integer`); the API changes are additive.
- s = min(n, m), L = max(n, m). Kernel rows are always the smaller side (amended 2026-12-22; Tasks 4–5 first used the larger side when k < s, which Task 5R replaces). Square with k = n never transposes and keeps today's code path, preprocessing and pinned dual prices.
- δ = min(0, minC − 1). Free kernel columns always have price 0; every kernel column price is ≤ 0 (except in square k = n problems).
- Never store more than one pool entry per kernel row.
- Every solve is checked against `internal/bruteforce`. Every departure from a source gets a comment. Citations are checked against the paper or the book's bibliography, never memory.
- Before every commit: `gofmt -l .` (prints nothing), `go vet ./...`, `go test -race ./...`, and `GOTOOLCHAIN=go1.27.4 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...`. For `cmd/` or `python/` changes, also in `python/`: `uv sync --reinstall`, `uv run ruff check . && uv run ruff format --check . && uv run mypy`, `uv run pytest`.
- Shared machine: `nice -n 19`, one core (`taskset -c 4`, `GOMAXPROCS=1`); benchmark only when the 1-minute load is below 4, and stop if it rises above that.
- Each PR below is one issue and one branch into `v0.10`, squash-merged, with a CHANGELOG line under `## v0.10.0 (unreleased)`. **Never merge without the owner's go-ahead for that PR.** Stack the next branch while waiting.

## Review Focus

- A square problem with `SetCardinality(n)` behaves exactly like the default, `Assign` included. (Task 4)
- `Fix` frees a column whose price is below 0, and the next solve must still be optimal. (Tasks 2, 3)
- More edges are required with `Fix` than k allows: `ErrInfeasible`, not a larger matching. (Tasks 4, 5)
- A sparse problem has rows or columns with no edges. That's fine unless that side must be fully assigned, so k may still be feasible. (Tasks 3, 5)
- 1×m, n×1 and `{{}}` inputs: the first two solve; the last is an error, not a panic. (Task 2)

## File Structure

| File | Change |
|---|---|
| `internal/bruteforce/bruteforce.go` | `MinSumK` |
| `internal/instances/instances.go` | `DenseRect`, `SparseRect` |
| `internal/graph/graph.go` | `FromEdgesRect` |
| `dual.go` | `DualPrices.W` |
| `lsap/lsap.go` | Orientation, `Match`, `NewSparseRect`, `SetCardinality` |
| `lsap/dense.go`, `initialize.go`, `solve.go` | rows×cols, row reduction, pool |
| `lsap/sparse.go` | rows×cols, row reduction, pool |
| `lsap/rect_test.go`, `lsap/rect_bench_test.go` (new) | Shared checkers, tests, padding baselines |
| `klsap/klsap.go` | Its own squareness check |
| `internal/cli/input.go`, `binary.go`, `cmd/lsap/run.go` | Rectangular input, `-k`, `"matching"` |
| `python/src/apsolve/_problem.py`, `_solvers.py` | Rectangular costs, `k=`, `matching`, `w` |

---

### Task 1: Test oracle, instances and `DualPrices.W` (PR 1)

**Files:** Modify `internal/bruteforce/bruteforce.go`, `internal/instances/instances.go`, `dual.go`; test beside each package.

**Interfaces — Produces:**
- `func MinSumK(c [][]int64, ok [][]bool, k int) (best int64, feasible bool)`: least cost of k pairs in distinct rows and columns of a rectangular c.
- `func DenseRect(n, m int, c Class) [][]int64`, row-major calls. `Dense(n, c)` becomes `DenseRect(n, n, c)`.
- `func SparseRect(rng *rand.Rand, n, m, degree int, c Class) []ap.Edge[int64]`, n ≤ m, `degree` distinct columns per row; row i's first column is entry i of a random permutation of the m columns, so all n rows can be matched. `Sparse`'s output for a given seed must not change.
- `ap.DualPrices` field ``W T `json:"w,omitzero"` ``, documented as the price of the cardinality constraint, 0 unless k < min(n, m).

- [ ] **Step 1: Write failing tests**

```go
func TestMinSumK(t *testing.T) {
	c := [][]int64{{4, 1, 3}, {2, 0, 5}}
	for k, want := range map[int]int64{1: 0, 2: 3} { // 2: (0,1)+(1,0) = 1+2
		if got, ok := MinSumK(c, nil, k); !ok || got != want {
			t.Errorf("k = %d: got %d, %v; want %d", k, got, ok, want)
		}
	}
	if got, ok := MinSumK([][]int64{{-1, -1}, {-1, -1}}, nil, 1); !ok || got != -1 {
		t.Errorf("all −1: got %d, %v; want −1", got, ok)
	}
	// Both rows can use only column 0.
	if _, ok := MinSumK(c, [][]bool{{true, false, false}, {true, false, false}}, 2); ok {
		t.Error("k = 2: want infeasible")
	}
}
```

Also: `TestMinSumKSquare` (equals `MinSum` for k = n on 200 random square problems, n ≤ 5); `TestSparseRect` (4×9, degree 3: 12 distinct edges, in range, and `MaxMatching` of their adjacency is 4); a root-package test that `json.Marshal(ap.DualPrices[int]{U: []int{1}, V: []int{2}})` is `{"u":[1],"v":[2]}`, and with `W: 3` it ends `,"w":3}`.

- [ ] **Step 2:** `go test ./internal/... .` — FAIL, undefined names.
- [ ] **Step 3:** Implement the four declarations. `MinSumK` recurses over rows, either skipping a row or using it.
- [ ] **Step 4:** `go test ./...` — PASS.
- [ ] **Step 5:** Run all checks and commit. Open PR 1.

---

### Task 2: Dense rectangular (PR 2)

**Files:** Modify `lsap/lsap.go`, `lsap/dense.go`, `lsap/initialize.go`, `lsap/solve.go`, `lsap/doc.go`, `klsap/klsap.go`, `README.md`, `CHANGELOG.md`, `bench/RESULTS.md`; change the "not square" cases in `lsap/solve_test.go` and `lsap/reset_test.go`; create `lsap/rect_test.go`, `lsap/rect_bench_test.go`.

**Interfaces:**
- Consumes: `MinSumK`, `DenseRect`, `DualPrices.W`.
- Produces, public: `New` and `Reset` accept n×m; `func (a *LSAP[T]) Match() ([]int, error)`.
- Produces, internal:
  - `type LSAP[T] struct { k kernel[T]; nU, nV int; card int; transposed bool }`, where `card` is the requested number of pairs.
  - `kernel` changes: `assign() ([]int, error)` returns a fresh slice, the column for each kernel row; `dualPrices() (u, v []T, w T)`. Everything in `kernel` uses kernel indices.
  - `dense` gains `cols int` (`n` stays the row count), so `v`, `fBar`, `c`, `pi`, `uc` and `fixRow` have length `cols`, and `cold bool`; `func (d *dense[T]) reset(costs [][]T, transpose bool) error`.
  - `func (a *dense[T]) rowReduction()` in `initialize.go`; `func (a *dense[T]) restart()` in `dense.go`.
  - Test helpers in `rect_test.go`:
    - `randomRect(rng *rand.Rand) ([][]int64, [][]bool)`: n, m ∈ 1..6, costs in [−9, 9]; the mask forbids each edge with probability 0, ¼ or ½, chosen per problem.
    - `checkMatch(t *testing.T, name string, a *lsap.LSAP[int64], c [][]int64, mask [][]bool, k int)`.

**Decisions:**
- **`bigM`** is called with s, the number of pairs, not L as the spec suggests. An assignment without M costs at most s·maxC, and one with M at least M + (s − 1)·minC, so s suffices and accepts more costs. Update the spec's bullet in this PR.
- **`rowReduction`**, for rows < cols: v = 0, u[i] = the row's minimum, checked against the margin (else set `overflow`); then assign each row to its lowest free column of reduced cost 0. It skips required rows and columns.
- **`cold`** is set by `remove` and `require` when rows < cols and they free a column k with v[k] ≠ 0. `assign` then recomputes the margin and calls `restart`: clear v and the assignment, reassign every required edge (i, j) with u[i] = c[i][j], run `rowReduction`, clear `cold`. Do this before the check of every dual price.
- **`Assign`** returns `ap.ErrInfeasible`, without solving, unless nU = nV = `card`.
- **Input errors:** no rows, or a first row with no columns: `lsap: empty cost matrix`. Ragged: `lsap: cost matrix is ragged: row %d has %d costs; want %d`.
- **`klsap.New`** checks squareness itself, first: `klsap: cost matrix not square: row %d has %d costs; want %d`.

- [ ] **Step 1: Write failing tests.** `checkMatch` calls `Match`, compares with `MinSumK(c, mask, k)` (`ErrInfeasible` exactly when infeasible), then asserts:

```go
// The match: k distinct columns, no forbidden edge, sum = a.Cost() = best.
// The duals, with d := a.DualPrices():
//   every allowed (u, v): c[u][v] − d.U[u] − d.V[v] − d.W ≥ 0, and it equals
//     ReducedCost(u, v); it is 0 on matched edges
//   U[u] ≤ 0 if rows needn't all be assigned (k < nU); 0 if u is unmatched
//   V[v] ≤ 0 if k < nV; 0 if v is unmatched
//   ∑U + ∑V + k·W == a.Cost()
//   d.W == 0 if k == min(nU, nV)
```

Tests:
  - `TestRectDense`: 3,000 `randomRect` problems. Apply the mask with `Fix(u, v, false)`, half before the first `Match` and half after it, and `checkMatch` with k = min(n, m) after each half.
  - `TestRectDenseFix`: after a solve, 5 random `Fix` calls, forbidding or requiring a still-allowed edge. Track them with `fixMask` (extend it to rectangular masks); `checkMatch` after each. Repeat on a `Copy`, then check that the original still gives its earlier answer.
  - `TestRectFreedColumn`: `{{0, 5, 9}, {0, 1, 9}}` gives cost 1; then `Fix(0, 0, false)`, and `checkMatch` (best is 5, by (0,1), (1,0)).
  - `TestRectShapes`: `{{3, 1, 2}}` → `[1]`, cost 1; its transpose → `[-1 0 -1]`, cost 1; `{{}}` and `{}` are errors.
  - `TestRectAssign`: `Assign` on 2×3 returns `ap.ErrInfeasible`; `Match` on a square problem equals `Assign`.
  - `TestRectOverflowInt8`: 2,000 random int8 problems, n, m ≤ 4, costs over the whole range: either an error from `New`, `ErrOverflow`, or exactly `MinSumK`'s cost; at least one of each.
  - `TestRectReset`: one solver through 3×5, 5×3 and 4×4 matches fresh solvers.
  - `klsap`: `New([][]int64{{1, 2}}, 1)` is an error containing `not square`.

- [ ] **Step 2:** `go test ./lsap ./klsap` — FAIL: `Match` undefined.
- [ ] **Step 3:** Move orientation into `LSAP` and change the `kernel` interface, with the kernels still square. `go test ./...` passes for all existing tests.
- [ ] **Step 4:** Generalize `dense` to rows×cols with the decisions above. `path` and `increase` change only their loop bounds.
- [ ] **Step 5:** `go test ./...` — PASS, with no change to any pinned square dual price and `TestResetAllocs` unchanged.
- [ ] **Step 6: Citations.** Read Crouse (2016) and check the free-column rule and row-reduction start against it. If no copy can be reached, stop and ask the owner for one. Cite it, book §5.4.4 and [99] in `doc.go`, the kernel comments and the README's References; state in `margin`'s comment why its bounds still hold for rows ≠ cols.
- [ ] **Step 7: Benchmarks.** In `rect_bench_test.go`, `BenchmarkRectDense/class=…/n=…/m=…/{native,padded}`: uniform and geometric at 1000×2000, 1000×10000, 100×10000, 2000×1000 and 10000×1000. `padSquare(c [][]int64) [][]int64` adds zero rows or columns. Skip padded 10,000-sized cases unless `AP_BENCH_LARGE` is set. Run 5 alternating rounds, plus the square `Dense*`, `LargeDense`, `klsap` `Dense` and `qap` `Assign` benchmarks against v0.9.0, and record both tables in `bench/RESULTS.md`.
  - A square slowdown above 2%, with every run separated, must be fixed before the PR opens.
  - Try Augmenting_row_reduction after `rowReduction`; keep it only if it wins.
  - If native loses somewhere, stop and bring the numbers to the owner with a proposed shape rule.
- [ ] **Step 8:** Run all checks and commit. Open PR 2.

---

### Task 3: Sparse rectangular (PR 3)

**Files:** Modify `internal/graph/graph.go`, `lsap/lsap.go`, `lsap/sparse.go`, `lsap/doc.go`, `README.md`, `CHANGELOG.md`, `bench/RESULTS.md`; extend `lsap/rect_test.go`, `lsap/rect_bench_test.go`.

**Interfaces:**
- Consumes: Task 2's `kernel`, `LSAP` fields, `checkMatch`, `randomRect`.
- Produces:
  - `func NewSparseRect[T ap.Integer](nU, nV int, edges []ap.Edge[T]) (*LSAP[T], error)`.
  - `func FromEdgesRect[T ap.Integer](nU, nV int, edges []ap.Edge[T]) (*CSR, []T, error)`. `FromEdges` keeps its square error messages.
  - `func newSparse[T ap.Integer](rows, cols int, edges []ap.Edge[T]) (*sparse[T], error)`. `sparse` gains `cols` and `cold`, with `rowReduction()` and `restart()` as in the dense kernel.

**Decisions:**
- Transpose by swapping U and V in a copy of the edges. Endpoints are range-checked before the swap, so errors name the caller's indices.
- `initialize` treats an empty row as infeasible, and an empty column only if rows = cols.
- The `math.MaxInt32` limit applies to both sizes.
- `restart` skips removed edges. A row left with none sets `infeasible`.

- [ ] **Step 1: Write failing tests:** `TestRectSparse`, `TestRectSparseFix` and `TestRectSparseOverflowInt8`, the sparse forms of Task 2's tests, with masked edges left out of the edge list; and

```go
func TestRectSparseIsolated(t *testing.T) {
	// Column 1 has no edge, but only the 2 rows must be assigned.
	a, err := lsap.NewSparseRect(2, 3, []ap.Edge[int64]{{U: 0, V: 0, Cost: 4}, {U: 1, V: 0, Cost: 1}, {U: 1, V: 2, Cost: 7}})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := a.Match(); err != nil || !slices.Equal(m, []int{0, 2}) || a.Cost() != 11 {
		t.Errorf("got %v, %v, cost %d; want [0 2], cost 11", m, err, a.Cost())
	}
}
```

  Also: an empty row with nU < nV is `ErrInfeasible`; `NewSparseRect(0, 3, nil)`, `(3, 0, nil)`, an edge with V = nV, and a duplicate are errors.

- [ ] **Step 2:** `go test ./lsap` — FAIL: `NewSparseRect` undefined.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./...` — PASS, square dual prices unchanged.
- [ ] **Step 5: Benchmarks.** `BenchmarkRectSparse`: uniform, degree 10, at 1000×2000 `{native,padded}` and 10000×100000 native only. The padded large case would need 9·10⁹ edges; say so in `bench/RESULTS.md`. Rerun the square sparse benchmarks against v0.9.0, with Task 2's rules.
- [ ] **Step 6:** Run all checks and commit. Open PR 3.

---

### Task 4: k-cardinality, dense kernel (first half of PR 4)

**Files:** Modify `lsap/lsap.go`, `lsap/dense.go`, `lsap/initialize.go`, `lsap/solve.go`; extend `lsap/rect_test.go`.

**Interfaces:**
- Consumes: Tasks 1–2.
- Produces:
  - `func (a *LSAP[T]) SetCardinality(k int) error`.
  - `kernel` gains `original() problem[T]`: the caller's costs in kernel orientation, without fixes, where `type problem[T ap.Integer] struct { rows, cols int; dense [][]T; edges []ap.Edge[T] }`.
  - `dense` gains `pool int` (its column index, −1 if none), `poolFree int`, `delta T` and `undo []ap.Edge[T]`; `reset(costs [][]T, transpose bool, capacity int) error`, where capacity 0 means no pool.

**Decisions:**
- **Pool:** the last kernel column, stored as one extra entry δ in each cost row. `f[i] = pool` for pooled rows. `assign` returns −1 for them and leaves them out of the cost sum. `a0` becomes max(a0, |δ|), so the margin covers δ.
- **`path`:** when the pool is the next zero column, return it if `poolFree > 0`; otherwise label it and append every pooled row to `lr`. All unscanned rows in `lr` must be scanned before the next dual update, so track the next one to scan. Without a pool there is always exactly one, and the order is today's.
- **`increase`** already works through the pool, since `c[pool]` is the row that reached it and rows leave it by changing `f`. Skip writes to `fBar[pool]`, and take 1 from `poolFree` when the path ends there.
- **Duals:** kernel row price a[i], pool price v_p. Report a[i] + v_p − δ for rows, v[j] for real columns, w = δ − v_p.
- **`cold`** is also set when `require` takes a row out of the pool while v_p ≠ 0, and here and for choosing `rowReduction`, the condition rows < cols becomes "rows < cols or there is a pool", since with a pool rows can outnumber columns. `restart` refills the pool from scratch.
- **Too many required edges:** after solving, if `poolFree > 0`, return `ap.ErrInfeasible`. The proof in the spec applies to the edges left after the required ones, so the pool fills whenever at most k are required.
- **`undo`** records the original cost of each removed edge, so that `original` can restore it. `copy` shares it as `undo[:len:len]`, which keeps `Copy` as cheap as now. `reset` sets it to nil.
- **`SetCardinality`** checks k ≤ min(nU, nV) (`lsap: cardinality %d is larger than min(%d, %d)`), and minC − 1 above the smallest value of T when k < s (`lsap: cost %d is too small for %T with cardinality %d`), before changing anything. It then rebuilds the kernel from `original`.

- [ ] **Step 1: Write failing tests**

```go
func TestCardinalityExactlyK(t *testing.T) {
	for _, c := range [][][]int64{{{-1, -1}, {-1, -1}}, {{0, 0}, {0, 0}}, {{5, 5}, {5, 5}}} {
		a, err := lsap.New(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.SetCardinality(1); err != nil {
			t.Fatal(err)
		}
		checkMatch(t, "k = 1", a, c, fullMask(2), 1)
	}
}
```

  - `TestCardinalityDense`: 2,000 `randomRect` problems, every k from 1 to min(n, m), one solver reused across k in random order, with masks applied by `Fix` after each `SetCardinality`.
  - `TestCardinalityDenseFix`: random `Fix` calls as in Task 2, for random k < min(n, m).
  - `TestCardinalityRequired`: 3×3, k = 1, two compatible edges required: `ErrInfeasible`. With k = 2: exactly those two.
  - `TestCardinalityDefault`: on a square problem, `SetCardinality(0)` and `SetCardinality(n)` give the same `Assign`, duals and cost as a new solver; `Assign` with k < n is `ErrInfeasible`.
  - `TestCardinalityErrors`: k = 3 on 2×5 is an error and the solver still gives its earlier answer; and a 2×2 int8 matrix of −127s with k = 1 is an error too (`New` accepts it, since M = −126).
  - `TestCardinalityDropsFixes`: forbid edges, `SetCardinality(k)`, and the answer is that of the unfixed problem. The same on a `Copy`, whose original keeps its fixes.
  - `TestCardinalityOverflowInt8`: Task 2's int8 test, with a random k.

- [ ] **Step 2:** `go test ./lsap` — FAIL: `SetCardinality` undefined.
- [ ] **Step 3:** Implement for `dense`. The sparse kernel's `SetCardinality` for k < s returns `errors.New("lsap: cardinality not supported")` until Task 5.
- [ ] **Step 4:** `go test ./...` — PASS.
- [ ] **Step 5:** Run all checks and commit. No PR yet.

---

### Task 5: k-cardinality, sparse kernel, and benchmarks (second half of PR 4)

**Files:** Modify `lsap/sparse.go`, `lsap/lsap.go`, `lsap/doc.go`, `README.md`, `CHANGELOG.md`, `bench/RESULTS.md`; extend `lsap/rect_test.go`, `lsap/rect_bench_test.go`.

**Interfaces:**
- Consumes: Task 4's `SetCardinality`, `problem[T]`, tests and rules.
- Produces: `sparse` gains `pool`, `poolFree`, `delta`; `newSparse(rows, cols int, edges []ap.Edge[T], capacity int)`.

**Decisions:**
- The pool is column `cols`, with one ordinary edge (i, pool) of cost δ per row, sorted last in each row. `rowReduction`, `restart` and the duals follow Task 4.
- `augment`: a popped pool with `poolFree > 0` is the sink. When full, scan it by relaxing the edges of every pooled row; `updateDuals` raises u for all of them and lowers v_p once.
- `original` needs no undo log, since `removed` only marks edges. It leaves out the pool edges.
- Remove Task 4's temporary error.

- [ ] **Step 1: Write failing tests:** the sparse forms of all of Task 4's tests, and `TestCardinalitySparseIsolated`: 3×3 with edges only (0,0) cost 2 and (1,1) cost −3. k = 1 gives −3, k = 2 gives −1, k = 3 is `ErrInfeasible`.
- [ ] **Step 2:** `go test ./lsap` — FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** `go test ./...` — PASS.
- [ ] **Step 5: Citations.** Check Volgenant [679] and Bijsterbosch and Volgenant [99] against the papers, asking the owner for copies if they can't be reached. The comment on the pool gives the spec's proof and says the one-sided form with δ is ours, unless a paper has it. If the pool's handling is credited to semi-assignment (book §5.4.3, [432]), check that too.
- [ ] **Step 6: Benchmarks.** `BenchmarkCardinality{Dense,Sparse}/n=…/m=…/k=…/{native,padded}`: dense 1000×1000 and 1000×2000, sparse 1000×2000 padded and native, and sparse 10000×100000 native; k = s/10, s/2, s − 1. `padCardinality(c [][]int64, k int) [][]int64` is Volgenant's square problem of size n + m − k with a prohibitive corner. Use Task 2's rules.
  - **Watch for:** row reduction fills the pool first, because δ is below every real cost. Each of the k augmentations then labels the full pool and scans every pooled row, for about k·L·s work, so native may lose at large k. If it does, take the numbers and a rule (for example, pad above some k/s) to the owner before opening the PR.
- [ ] **Step 7:** Run all checks and commit. Open PR 4 with both tasks.

---

### Task 5R: Volgenant orientation for k < s (amendment, PR 4)

*Added 2026-12-22 after Task 5's benchmarks: with the larger side as rows, k near s was up to 46× slower than padding (dense) and 4,400× slower than k = s (sparse 10⁴×10⁵: 18.5 s). The papers ([679] §2, [99] §3) put the smaller side in the rows with s − k dummies. See the amended spec, "k-cardinality".*

**Files:** `lsap/lsap.go`, `lsap/dense.go`, `lsap/initialize.go`, `lsap/solve.go`, `lsap/sparse.go`, `lsap/doc.go`, `README.md`, `CHANGELOG.md`, `bench/RESULTS.md`; `lsap/rect_test.go`, `lsap/rect_bench_test.go`.

**Interfaces:** unchanged from Tasks 4–5 (`SetCardinality`, `reset(…, capacity)`, `newSparse(…, capacity)`, `original`, `checkMatch`, `checkMatchReq`). Capacity becomes s − k.

**Decisions:**
- **Orientation:** for every k, kernel rows are the smaller side; `transposed` depends only on nU > nV. The pool has capacity s − k.
- **Start:** pool the s − k rows with the largest row minima (ties: any fixed order) with u = δ, v = 0, v_p = 0; the other k rows get u = row minimum and are assigned greedily to a free column of reduced cost 0 where possible. Required edges are honored as in `restart`. Benchmark this against plain row reduction, and Augmenting_row_reduction on the non-pooled rows against none; keep what wins.
- **Duals:** the mapping is unchanged in form: kernel rows (now the smaller side) report a[i] + v_p − δ, columns v[j], w = δ − v_p.
- **Square path:** apply Task 5's prototype that restores v0.9.0's shape of the `path` loop (scratchpad `t5-protoA-path.diff`) or an equivalent: one row scanned per iteration without a pool, pooled rows scanned in a cold helper.
- **Citations:** replace "ours" with [679] §2 (transformation, the aggregated slack column, exactly-k proof), [432] via [679] for the semi-assignment link, [99] §3 for the start, and [677]/[99] §2 for the rectangular design (Tasks 2–3 code comments, `doc.go`, README). Crouse becomes "see also".

- [ ] **Step 1:** Tests: all existing `TestCardinality*` tests must keep passing on both kernels. Add `TestCardinalityOrientation`: for 3×5 and 5×3 with k = 1 and 2, the kernel's row count is 3 (an internal test in package `lsap`).
- [ ] **Step 2:** Implement the orientation, capacity and start in both kernels.
- [ ] **Step 3:** `go test ./...` — PASS.
- [ ] **Step 4:** Benchmarks as in Task 5 Step 6, native vs padded, plus the square benchmarks against v0.9.0. If native still loses anywhere, report the numbers to the owner (Approach 3 is the fallback).
- [ ] **Step 5:** Run all checks and commit. Open PR 4.

---

### Task 6: CLI (first half of PR 5)

**Files:** Modify `internal/cli/input.go`, `internal/cli/binary.go`, `cmd/lsap/run.go`, `README.md`; test `internal/cli/cli_test.go`, `internal/cli/binary_test.go`, `cmd/lsap/run_test.go`.

**Interfaces — Produces:** `Costs` gains `NV int` (`N` stays the row count); `func ReadRectCosts(r io.Reader, scale float64) (Costs, error)`. `ReadCosts` keeps its behavior, including rejecting non-square sparse input, so `lbap` and `klsap` don't change.

**Decisions:**
- `ReadRectCosts` also accepts `{"nu", "nv", "edges"}`. Both `n` and `nu`/`nv`: error `give either "n" or "nu" and "nv"`.
- `-k`: help text `assign exactly this many pairs (0 = as many as possible)`. A negative value fails like an invalid `-workers`, with `-k must be at least 0`.
- `"permutation"` when nU = nV = the number of pairs; otherwise `"matching"`, with `-cycles` and `-matrix` ignored. `-dual` adds `"w"` when it isn't 0, unscaled like the other prices.

- [ ] **Step 1: Write failing tests** in `cmd/lsap/run_test.go`:

| Args | Input | Output contains |
|---|---|---|
| | `[[3,1,2]]` | `"cost":1,"matching":[1]` |
| `-k 1 -dual` | `[[-1,-1],[-1,-1]]` | `"cost":-1`, `"w":-1` |
| `-rc` | `[[3,1,2]]` | `"rc":[[2,0,1]]` |
| `-cycles` | `[[3,1,2]]` | no `"cycles"`, no `"permutation"` |
| | `{"nu":1,"nv":2,"edges":[[0,1,5]]}` | `"matching":[1]` |
| `-k 2` | `{"n":2,"edges":[[0,0,5]]}` | `"status":"infeasible"` |

  And: `-k -1` and `-k 3` on 2×2 fail; `lbap` and `klsap` still fail on `[[1,2]]`; a 1×2 sparse binary problem works through `ReadRectCosts` and fails through `ReadCosts`; remove `[[1,2]]` from `TestInvalid`.

- [ ] **Step 2:** `go test ./cmd/... ./internal/cli` — FAIL.
- [ ] **Step 3:** Implement. Update the usage text and the README's copy of `-h` together.
- [ ] **Step 4:** `go test ./...` — PASS.
- [ ] **Step 5:** Run all checks and commit. No PR yet.

---

### Task 7: Python (second half of PR 5)

**Files:** Modify `python/src/apsolve/_problem.py`, `python/src/apsolve/_solvers.py`, the Python section of `README.md`, `CHANGELOG.md`; test `python/tests/test_apsolve.py`.

**Interfaces — Produces:**
- `lsap(costs, *, k: int | None = None, scale=None, duals=True, reduced_costs=False) -> LSAPResult`.
- `LSAPResult` is still an `Assignment`, with `permutation: NDArray[np.int64] | None`, and gains `matching: NDArray[np.int64]` and `w: int | float | None`, after the existing fields. Arrays, not the spec's lists, to match the other results.
- `to_costs(problem, scale, *, square: bool = True)`; `CostProblem.n` becomes `shape: tuple[int, int]`; `reduced_costs(u, v, w)`.

**Decisions:** `matching` is always set; `permutation` is None unless the problem is square and every row is matched. `w` is None if `duals=False`, and 0 when the CLI leaves it out. `k` < 1 raises `InvalidProblemError`, as in `klsap`. k > min(n, m) is the CLI's error, mapped as other input errors are.

- [ ] **Step 1: Write failing tests**

```python
def test_lsap_rectangular():
    r = ap.lsap([[3, 1, 2]], reduced_costs=True)
    assert r.cost == 1 and r.permutation is None
    assert r.matching.tolist() == [1] and r.w == 0
    assert r.reduced_costs.tolist() == [[2, 0, 1]]


def test_lsap_k():
    c = np.array([[4, 1, 3], [2, 0, 5]])
    r = ap.lsap(c, k=1, reduced_costs=True)
    assert r.cost == 0 and r.matching.tolist() == [-1, 1]
    assert (r.reduced_costs == c - r.u[:, None] - r.v - r.w).all()
    assert (r.reduced_costs >= 0).all() and r.reduced_costs[1, 1] == 0
```

  And: a square problem sets both `permutation` and `matching`; `ap.Edges((2, 3), …)` and a SciPy 2×3 matrix solve; `k=0` and `k=3` on 2×3 raise `InvalidProblemError`; `lbap` and `klsap` still raise it for `[[1, 2]]`; move the two existing "square" error cases from `lsap` to `lbap`.

- [ ] **Step 2:** `uv sync --reinstall && uv run pytest` — FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** All Python checks — PASS.
- [ ] **Step 5:** Run all checks and commit. Open PR 5 with both tasks.

---

After PR 5, the v0.10 release (release docs, PR into `master`, tag) follows AGENTS.md and needs the owner's go-ahead at each step.

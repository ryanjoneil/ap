# apsolve

A thin Python interface to the [`ap`](../README.md) solvers in this repo.

| function | problem |
|---|---|
| `lsap(costs)` | linear sum assignment: minimize the total cost, for any n×m costs and optionally exactly `k` pairs |
| `klsap(costs, k)` | the `k` cheapest linear sum assignments, in order |
| `lbap(costs)` | linear bottleneck assignment: minimize the largest cost used |
| `mcm(graph)` | maximum cardinality bipartite matching |
| `qap(a, b, c)` | quadratic assignment: costs depend on pairs of assignments |

It isn't on PyPI yet. Build it from a checkout of the whole repo, with
[Go](https://go.dev/dl) 1.27 or later. Built wheels contain the solver binaries
and need only NumPy.

```bash
uv build --wheel && pip install dist/apsolve-*.whl
```

## Use

```python
import apsolve as ap

costs = [[90, 76, 75, 70], [35, 85, 55, 65], [125, 95, 90, 105], [45, 110, 95, 115]]

r = ap.lsap(costs, reduced_costs=True)
print(r.cost, r.permutation)  # 265 [3 2 1 0]
print(r.u, r.v)  # dual prices, returned by default

for a in ap.klsap(costs, 3):
    print(a.cost, a.permutation)
# 265 [3 2 1 0]
# 276 [1 3 2 0]
# 280 [2 3 1 0]

# Costs needn't be square, and k asks for exactly k pairs. Then matching holds
# the column of each row, or -1, and permutation is None unless it's a full
# square assignment. w is the dual price of the cardinality constraint.
r = ap.lsap([[4, 1, 3], [2, 0, 5]], k=1)
print(r.cost, r.matching, r.permutation, r.w)  # 0 [-1  1] None 1

print(ap.lbap(costs).cost)  # 90
print(ap.mcm([[True, False, True], [True, False, False]]).matching)  # [2 0]
```

For a sparse problem, pass `Edges` or a SciPy sparse matrix. A missing edge is
forbidden. For costs, a stored zero is an edge of cost zero.

```python
edges = ap.Edges(
    (3, 3), u=[0, 0, 1, 1, 2, 2], v=[0, 1, 0, 2, 1, 2], cost=[4, 1, 2, 6, 3, 5]
)
print(ap.lsap(edges).cost)  # 8
```

`qap` is far harder to solve. It returns the best solution it finds, a lower bound
on the optimal cost, and whether the solution is proven optimal. By default it
stops trying to prove that after 10 seconds; see `time_limit`.

```python
flow = [[0, 5, 2, 0], [5, 0, 3, 1], [2, 3, 0, 4], [0, 1, 4, 0]]
distance = [[0, 1, 2, 3], [1, 0, 1, 2], [2, 1, 0, 1], [3, 2, 1, 0]]
r = ap.qap(flow, distance)
print(r.cost, r.permutation, r.optimal)  # 36 [0 1 2 3] True
```

`qap` and `klsap` use one thread by default. Pass `workers` to use more, or
`workers=0` for one for every core. For `qap`, `starts` runs several tabu searches
and keeps the best solution, which helps on problems too large to solve exactly.

```python
r = ap.qap(flow, distance, starts=8, workers=4)
print(r.cost, r.optimal)  # 36 True
```

The solvers work on 64-bit integers. For fractional costs, pass `scale`, which
multiplies each cost and rounds it; results are divided by it again. For `qap`,
it multiplies `a` and `b`, and its square multiplies `c`.

```python
print(ap.lsap([[1.5, 2], [2, 1.5]], scale=10).cost)  # 3.0
```

Errors derive from `APError`: `InfeasibleError`, `InvalidProblemError` (also a
`ValueError`) and `CostOverflowError` (also an `OverflowError`). `lbap` and `klsap` still
require square costs. `klsap` returns
an empty list for an infeasible problem instead of raising.

## How it works

Each call runs a bundled binary once, sending the problem in a
[binary format](../README.md#binary-input) and reading JSON back. Starting the
process takes about 2 ms, so this doesn't suit many tiny problems. See the
[design](../docs/superpowers/specs/2026-12-11-python-design.md).

## Develop

```bash
uv sync
uv run pytest
uv run ruff check . && uv run ruff format --check . && uv run mypy
```

After changing Go code, run `uv sync --reinstall` to rebuild the binaries. Set
`GOOS` and `GOARCH` to build a wheel for another platform.

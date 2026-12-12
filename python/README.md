# apsolve

A thin Python interface to the [`ap`](../README.md) solvers in this repo.

| function | problem |
|---|---|
| `lsap(costs)` | linear sum assignment: minimize the total cost |
| `klsap(costs, k)` | the `k` cheapest linear sum assignments, in order |
| `lbap(costs)` | linear bottleneck assignment: minimize the largest cost used |
| `mcm(graph)` | maximum cardinality bipartite matching |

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

r = ap.lsap(costs, duals=True, reduced_costs=True)
print(r.cost, r.permutation)  # 265 [3 2 1 0]

for a in ap.klsap(costs, 3):
    print(a.cost, a.permutation)
# 265 [3 2 1 0]
# 276 [1 3 2 0]
# 280 [2 3 1 0]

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

The solvers work on 64-bit integers. For fractional costs, pass `scale`, which
multiplies each cost and rounds it; results are divided by it again.

```python
print(ap.lsap([[1.5, 2], [2, 1.5]], scale=10).cost)  # 3.0
```

Errors derive from `APError`: `InfeasibleError`, `InvalidProblemError` (also a
`ValueError`) and `CostOverflowError` (also an `OverflowError`). `klsap` returns
an empty list for an infeasible problem instead of raising.

## How it works

Each call runs a bundled binary once and exchanges JSON over standard input and
output. Starting the process takes a few milliseconds, so this doesn't suit
many tiny problems. The [design](../docs/superpowers/specs/2026-12-11-python-design.md) covers the planned binary
format, which avoids the cost of JSON on large dense problems.

## Develop

```bash
uv sync
uv run pytest
uv run ruff check . && uv run ruff format --check . && uv run mypy
```

After changing Go code, run `uv sync --reinstall` to rebuild the binaries. Set
`GOOS` and `GOARCH` to build a wheel for another platform.

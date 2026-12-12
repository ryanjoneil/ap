"""The public solver functions."""

import math
import operator
from dataclasses import dataclass
from typing import Any

import numpy as np
from numpy.typing import NDArray

from ._errors import InfeasibleError, InvalidProblemError
from ._problem import Costs, costs_to_json, graph_to_json, to_dense, to_edges
from ._run import run


@dataclass(frozen=True, eq=False)
class Assignment:
    """An assignment of rows to columns.

    Attributes:
        cost: The objective value: an int, or a float if scale was given.
        permutation: The column assigned to each row.
    """

    cost: int | float
    permutation: NDArray[np.int64]


@dataclass(frozen=True, eq=False)
class LSAPResult(Assignment):
    """An optimal assignment, with dual information if it was requested.

    Attributes:
        u: The dual price of each row, or None.
        v: The dual price of each column, or None.
        reduced_costs: A matrix for dense input, or one value per edge, in the
            order the edges were given, for sparse input. None if not requested.
    """

    u: NDArray[Any] | None = None
    v: NDArray[Any] | None = None
    reduced_costs: NDArray[Any] | None = None


@dataclass(frozen=True, eq=False)
class Matching:
    """A maximum cardinality matching.

    Attributes:
        size: The number of matched pairs.
        perfect: Whether every vertex on both sides is matched.
        matching: The column matched to each row, or -1.
    """

    size: int
    perfect: bool
    matching: NDArray[np.int64]


def lsap(
    costs: Costs,
    *,
    scale: float | None = None,
    duals: bool = False,
    reduced_costs: bool = False,
) -> LSAPResult:
    """Find a perfect assignment of minimum total cost.

    Args:
        costs: A square matrix, an `Edges`, or a SciPy sparse matrix. In a sparse
            problem, a missing edge is forbidden and a stored zero costs zero.
        scale: Multiply each cost by this and round it to an integer, to accept
            fractional costs. Results are divided by it again.
        duals: Also return the dual prices u and v.
        reduced_costs: Also return the reduced costs.

    Raises:
        InfeasibleError: No perfect assignment exists.
        InvalidProblemError: The input is malformed.
        CostOverflowError: Solving would overflow 64-bit integers.
    """
    flags = ["-dual"] * duals + ["-rc"] * reduced_costs
    out, edges = _solve("lsap", costs, scale, flags)
    number = _number(scale)
    u = v = rc = None
    if duals:
        u = np.array(out["dual"]["u"], dtype=number)
        v = np.array(out["dual"]["v"], dtype=number)
    if reduced_costs:
        if edges is None:
            rc = np.array(out["rc"], dtype=number)
        else:  # The binary sorts edges by row, then column.
            values = np.array([r for _, _, r in out["rc"]], dtype=number)
            rc = np.empty_like(values)
            rc[np.lexsort((edges.v, edges.u))] = values
    return LSAPResult(number(out["cost"]), _ints(out["permutation"]), u, v, rc)


def lbap(costs: Costs, *, scale: float | None = None) -> Assignment:
    """Find a perfect assignment that minimizes the largest cost it uses.

    The arguments and errors are those of `lsap`.
    """
    out, _ = _solve("lbap", costs, scale, [])
    return Assignment(_number(scale)(out["cost"]), _ints(out["permutation"]))


def klsap(costs: Costs, k: int, *, scale: float | None = None) -> list[Assignment]:
    """Rank the k cheapest perfect assignments, in nondecreasing order of cost.

    Returns every assignment if there are fewer than k, so the list is empty if
    the problem is infeasible. The other arguments and errors are those of `lsap`.
    """
    k = operator.index(k)
    if k < 1:
        raise InvalidProblemError(f"k must be at least 1, not {k}")
    out, _ = _solve("klsap", costs, scale, [f"-k={k}"], infeasible_ok=True)
    number = _number(scale)
    return [
        Assignment(number(a["cost"]), _ints(a["permutation"]))
        for a in out["assignments"]
    ]


def mcm(graph: Costs) -> Matching:
    """Find a maximum cardinality matching in a bipartite graph.

    Args:
        graph: A matrix whose nonzero entries are edges, an `Edges` (its costs
            are ignored), or a SciPy sparse matrix. It needn't be square.

    Raises:
        InvalidProblemError: The input is malformed.
    """
    out = run("mcm", graph_to_json(graph))
    return Matching(out["size"], out["perfect"], _ints(out["matching"]))


def _solve(
    solver: str,
    costs: Costs,
    scale: float | None,
    args: list[str],
    infeasible_ok: bool = False,
) -> tuple[dict[str, Any], Any]:
    if scale is not None:
        if not (math.isfinite(scale) and scale > 0):
            raise InvalidProblemError(f"scale must be positive and finite, not {scale}")
        args = [*args, f"-scale={float(scale)!r}"]
    edges = to_edges(costs)
    dense = to_dense(costs) if edges is None else None
    out = run(solver, costs_to_json(dense, edges, scale is not None), *args)
    if out["status"] == "infeasible" and not infeasible_ok:
        raise InfeasibleError("no perfect assignment exists")
    return out, edges


def _number(scale: float | None) -> type[int] | type[float]:
    """Return the type of reported costs. The binaries print a float 2.0 as 2."""
    return int if scale is None else float


def _ints(x: list[int]) -> NDArray[np.int64]:
    return np.array(x, dtype=np.int64)

"""The public solver functions."""

import math
import operator
from dataclasses import dataclass
from typing import Any

import numpy as np
from numpy.typing import NDArray

from ._errors import InfeasibleError, InvalidProblemError
from ._problem import CostProblem, Costs, encode_graph, to_costs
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
    problem, out = _solve("lsap", costs, scale, *["-dual"] * (duals or reduced_costs))
    u = v = rc = None
    if duals or reduced_costs:
        u, v = _ints(out["dual"]["u"]), _ints(out["dual"]["v"])
        if reduced_costs:
            rc = _unscale(problem.reduced_costs(u, v), scale)
        u, v = (_unscale(u, scale), _unscale(v, scale)) if duals else (None, None)
    return LSAPResult(_unscale(out["cost"], scale), _ints(out["permutation"]), u, v, rc)


def lbap(costs: Costs, *, scale: float | None = None) -> Assignment:
    """Find a perfect assignment that minimizes the largest cost it uses.

    The arguments and errors are those of `lsap`.
    """
    _, out = _solve("lbap", costs, scale)
    return Assignment(_unscale(out["cost"], scale), _ints(out["permutation"]))


def klsap(costs: Costs, k: int, *, scale: float | None = None) -> list[Assignment]:
    """Rank the k cheapest perfect assignments, in nondecreasing order of cost.

    Returns every assignment if there are fewer than k, so the list is empty if
    the problem is infeasible. The other arguments and errors are those of `lsap`.
    """
    k = operator.index(k)
    if k < 1:
        raise InvalidProblemError(f"k must be at least 1, not {k}")
    _, out = _solve("klsap", costs, scale, f"-k={k}", infeasible_ok=True)
    return [
        Assignment(_unscale(a["cost"], scale), _ints(a["permutation"]))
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
    out = run("mcm", encode_graph(graph))
    return Matching(out["size"], out["perfect"], _ints(out["matching"]))


def _solve(
    solver: str,
    costs: Costs,
    scale: float | None,
    *args: str,
    infeasible_ok: bool = False,
) -> tuple[CostProblem, dict[str, Any]]:
    if scale is not None and not (math.isfinite(scale) and scale > 0):
        raise InvalidProblemError(f"scale must be positive and finite, not {scale}")
    problem = to_costs(costs, scale)
    out = run(solver, problem.encode(), *args)
    if out["status"] == "infeasible" and not infeasible_ok:
        raise InfeasibleError("no perfect assignment exists")
    return problem, out


def _unscale(x: Any, scale: float | None) -> Any:
    """Undo the scaling of an int or an integer array."""
    return x if scale is None else x / float(scale)


def _ints(x: list[int]) -> NDArray[np.int64]:
    return np.array(x, dtype=np.int64)

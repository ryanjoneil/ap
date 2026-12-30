"""The public solver functions."""

import math
import operator
from dataclasses import dataclass, field
from typing import Any

import numpy as np
from numpy.typing import ArrayLike, NDArray

from ._errors import InfeasibleError, InvalidProblemError
from ._problem import CostProblem, Costs, encode_graph, encode_qap, to_costs
from ._run import run


@dataclass(frozen=True, eq=False)
class Assignment:
    """An assignment of rows to columns.

    Attributes:
        cost: The objective value: an int, or a float if scale was given.
        permutation: The column assigned to each row. For `lsap`, None unless
            the problem is square and every row is matched.
    """

    cost: int | float
    permutation: NDArray[np.int64] | None


@dataclass(frozen=True, eq=False)
class LSAPResult(Assignment):
    """An optimal assignment, with dual information.

    Attributes:
        u: The dual price of each row, or None if duals=False.
        v: The dual price of each column, or None if duals=False.
        w: The dual price of the cardinality constraint, 0 unless fewer pairs
            than the smaller side were requested, or None if duals=False.
        reduced_costs: A matrix for dense input, or one value per edge, in the
            order the edges were given, for sparse input. None if not requested.
            An entry is its cost less u, v and w.
        matching: The column matched to each row, or -1, always set.
    """

    u: NDArray[Any] | None = None
    v: NDArray[Any] | None = None
    reduced_costs: NDArray[Any] | None = None
    matching: NDArray[np.int64] = field(default_factory=lambda: _ints([]))
    w: int | float | None = None


@dataclass(frozen=True, eq=False)
class QAPResult(Assignment):
    """The best solution found to a quadratic assignment problem.

    Attributes:
        bound: A proven lower bound on the cost of every solution.
        optimal: Whether this solution is proven optimal.
    """

    bound: int | float
    optimal: bool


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
    k: int | None = None,
    scale: float | None = None,
    duals: bool = True,
    reduced_costs: bool = False,
) -> LSAPResult:
    """Find an assignment of minimum total cost.

    By default it assigns every row of the smaller side, so a square problem
    gets a perfect assignment. With `k` it assigns exactly k pairs.

    Args:
        costs: A matrix, an `Edges`, or a SciPy sparse matrix. It needn't be
            square. In a sparse problem, a missing edge is forbidden and a
            stored zero costs zero.
        k: The number of pairs to assign, from 1 to the smaller side, or None
            for as many as possible.
        scale: Multiply each cost by this and round it to an integer, to accept
            fractional costs. Results are divided by it again.
        duals: Return the dual prices u, v and w. The solver finds them anyway,
            so this costs almost nothing.
        reduced_costs: Also return the reduced costs. These take as much memory as
            the costs, so they are off by default.

    Raises:
        InfeasibleError: No such assignment exists.
        InvalidProblemError: The input is malformed, or k is out of range.
        CostOverflowError: Solving would overflow 64-bit integers.
    """
    args = ["-dual"] * (duals or reduced_costs)
    if k is not None:
        k = operator.index(k)
        if k < 1:
            raise InvalidProblemError(f"k must be at least 1, not {k}")
        args.append(f"-k={k}")
    problem, out = _solve("lsap", costs, scale, *args, square=False)
    u = v = w = rc = None
    if duals or reduced_costs:
        u, v = _ints(out["dual"]["u"]), _ints(out["dual"]["v"])
        w_int = out["dual"].get("w", 0)
        if reduced_costs:
            rc = _unscale(problem.reduced_costs(u, v, w_int), scale)
        if duals:
            u, v, w = _unscale(u, scale), _unscale(v, scale), _unscale(w_int, scale)
        else:
            u = v = None
    matching = _ints(out["matching" if "matching" in out else "permutation"])
    permutation = _ints(out["permutation"]) if "permutation" in out else None
    return LSAPResult(_unscale(out["cost"], scale), permutation, u, v, rc, matching, w)


def lbap(costs: Costs, *, scale: float | None = None) -> Assignment:
    """Find a perfect assignment that minimizes the largest cost it uses.

    The arguments and errors are those of `lsap`.
    """
    _, out = _solve("lbap", costs, scale)
    return Assignment(_unscale(out["cost"], scale), _ints(out["permutation"]))


def klsap(
    costs: Costs, k: int, *, scale: float | None = None, workers: int = 1
) -> list[Assignment]:
    """Rank the k cheapest perfect assignments, in nondecreasing order of cost.

    Returns every assignment if there are fewer than k, so the list is empty if
    the problem is infeasible. Up to `workers` threads, at most 1,000,000, solve at
    once, or one for every core if it is 0, with the same result. The other
    arguments and errors are those of `lsap`.
    """
    k = operator.index(k)
    if k < 1:
        raise InvalidProblemError(f"k must be at least 1, not {k}")
    _, out = _solve(
        "klsap", costs, scale, f"-k={k}", _workers(workers), infeasible_ok=True
    )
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


def qap(
    a: ArrayLike,
    b: ArrayLike,
    c: ArrayLike | None = None,
    *,
    iterations: int = 10_000,
    seed: int = 0,
    starts: int = 1,
    heuristic: bool = False,
    time_limit: float | None = 10.0,
    scale: float | None = None,
    workers: int = 1,
) -> QAPResult:
    """Find a permutation p that minimizes a quadratic cost.

    The cost is the sum of `a[i, k] * b[p[i], p[k]]` over all i and k, plus the sum
    of `c[i, p[i]]` over all i. For example, a may hold the flows between
    facilities, b the distances between locations, and c the cost of placing each
    facility at each location.

    A tabu search looks for a good solution, then an exact search tries to prove
    that it or a better one is optimal. That is practical only for small problems,
    of size 15 or so. If time runs out, the best solution found is returned.

    Args:
        a: A square matrix.
        b: A matrix of the same size.
        c: A matrix of the same size, or None for no linear costs.
        iterations: Iterations of the tabu search.
        seed: Random seed of the tabu search, at least 0.
        starts: Run this many tabu searches, at most 1,000,000, with seeds from
            `seed` up, 0 following 2**64 - 1, and keep the best solution.
        heuristic: Run only the tabu search.
        time_limit: Seconds to spend on the exact search, after the tabu search.
            None means no limit, which can take years.
        scale: Multiply a and b by this, and c by its square, and round them to
            integers, to accept fractional values. Results are scaled back.
        workers: How many threads may solve at once, at most 1,000,000, or 0 for
            one for every core.
            Both the tabu searches and the exact search use them. The cost proven
            optimal is the same for any number, but with more than one, the
            permutation may be a different optimal one each time.

    Raises:
        InvalidProblemError: The input is malformed, or its costs are too large.
        CostOverflowError: Solving would overflow 64-bit integers.
    """
    iterations, seed = operator.index(iterations), operator.index(seed)
    if iterations < 0:
        raise InvalidProblemError(f"iterations must not be negative: {iterations}")
    if not 0 <= seed < 2**64:
        raise InvalidProblemError(f"seed must be an unsigned 64-bit integer: {seed}")
    starts = operator.index(starts)
    if not 1 <= starts <= 1_000_000:
        raise InvalidProblemError(f"starts must be from 1 to 1,000,000, not {starts}")
    if time_limit is not None and not (math.isfinite(time_limit) and time_limit > 0):
        raise InvalidProblemError(
            f"time_limit must be positive and finite, or None, not {time_limit}"
        )
    _check_scale(scale)
    square = None if scale is None else scale * scale
    _check_scale(square)

    # The binary takes 0 to mean no limit, and less than 2**63 nanoseconds.
    ns = 0 if time_limit is None else max(round(min(time_limit, 9e9) * 1e9), 1)
    args = [f"-iterations={iterations}", f"-seed={seed}", f"-starts={starts}"]
    args += [f"-time={ns}ns", _workers(workers)]
    out = run("qap", encode_qap(a, b, c, scale), *args, *["-heuristic"] * heuristic)
    return QAPResult(
        _unscale(out["cost"], square),
        _ints(out["permutation"]),
        _unscale(out["bound"], square),
        out["status"] == "optimal",
    )


def _workers(workers: int) -> str:
    workers = operator.index(workers)
    if not 0 <= workers <= 1_000_000:
        raise InvalidProblemError(f"workers must be from 0 to 1,000,000, not {workers}")
    return f"-workers={workers}"


def _check_scale(scale: float | None) -> None:
    if scale is not None and not (math.isfinite(scale) and scale > 0):
        raise InvalidProblemError(f"scale must be positive and finite, not {scale}")


def _solve(
    solver: str,
    costs: Costs,
    scale: float | None,
    *args: str,
    infeasible_ok: bool = False,
    square: bool = True,
) -> tuple[CostProblem, dict[str, Any]]:
    _check_scale(scale)
    problem = to_costs(costs, scale, square=square)
    out = run(solver, problem.encode(), *args)
    if out["status"] == "infeasible" and not infeasible_ok:
        raise InfeasibleError("no such assignment exists")
    return problem, out


def _unscale(x: Any, scale: float | None) -> Any:
    """Undo the scaling of an int or an integer array."""
    return x if scale is None else x / float(scale)


def _ints(x: list[int]) -> NDArray[np.int64]:
    return np.array(x, dtype=np.int64)

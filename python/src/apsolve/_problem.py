"""Validate Python inputs and encode them for the binaries."""

import struct
from dataclasses import dataclass
from typing import Any, TypeAlias

import numpy as np
from numpy.typing import ArrayLike, NDArray

from ._errors import InvalidProblemError

_MAX_EXACT_FLOAT = 2**53

_DENSE_COSTS, _SPARSE_COSTS, _DENSE_GRAPH, _SPARSE_GRAPH, _QAP = 1, 2, 3, 4, 5


class Edges:
    """A sparse problem: a list of edges, where a missing edge is forbidden.

    Args:
        shape: The number of rows and columns.
        u: The row of each edge, from 0.
        v: The column of each edge, from 0.
        cost: The cost of each edge. `mcm` ignores it; the others require it.
    """

    def __init__(
        self,
        shape: tuple[int, int],
        u: ArrayLike,
        v: ArrayLike,
        cost: ArrayLike | None = None,
    ) -> None:
        """Check that the columns are 1-D, integral where needed and equally long."""
        self.shape = (int(shape[0]), int(shape[1]))
        self.u = _indices("u", u)
        self.v = _indices("v", v)
        self.cost = None if cost is None else np.asarray(cost)
        lengths = {self.u.shape, self.v.shape}
        if self.cost is not None:
            lengths.add(self.cost.shape)
        if len(lengths) > 1:
            raise InvalidProblemError("edge arrays must be 1-D with the same length")

    def __repr__(self) -> str:
        """Summarize the problem's size."""
        return f"Edges(shape={self.shape}, edges={len(self.u)})"


# A dense matrix, an Edges, or any SciPy sparse matrix or array. SciPy is
# recognized by its methods, so that it needn't be installed.
Costs: TypeAlias = ArrayLike | Edges | Any


def to_edges(problem: Any) -> Edges | None:
    """Return problem as Edges if it's sparse, and None if it's dense."""
    if isinstance(problem, Edges):
        return problem
    if hasattr(problem, "tocoo") and hasattr(problem, "nnz"):
        coo = problem.tocoo()
        return Edges(coo.shape, coo.row, coo.col, coo.data)
    return None


def to_dense(problem: Any) -> NDArray[Any]:
    """Return problem as a nonempty 2-D array."""
    try:
        a = np.asarray(problem)
    except ValueError as e:
        raise InvalidProblemError(f"input must be a 2-D array: {e}") from e
    if a.ndim != 2:
        raise InvalidProblemError(f"input must be a 2-D array, not {a.ndim}-D")
    if a.size == 0:
        raise InvalidProblemError(f"input is empty: its shape is {a.shape}")
    return a


@dataclass(frozen=True, eq=False)
class CostProblem:
    """A validated cost matrix with int64 costs, dense or sparse.

    `cost` is the matrix if `edges` is None, and otherwise one cost per edge.
    """

    shape: tuple[int, int]
    cost: NDArray[np.int64]
    edges: Edges | None

    def encode(self) -> bytes:
        """Encode the problem in the binaries' input format."""
        if self.edges is None:
            return _encode(_DENSE_COSTS, self.shape, 0, self.cost)
        e = self.edges
        return _encode(_SPARSE_COSTS, self.shape, len(e.u), e.u, e.v, self.cost)

    def reduced_costs(
        self, u: NDArray[np.int64], v: NDArray[np.int64], w: int = 0
    ) -> NDArray[np.int64]:
        """Return cost - u - v - w for every entry or edge."""
        if self.edges is None:
            return self.cost - u[:, None] - v - w
        return self.cost - u[self.edges.u] - v[self.edges.v] - w


def to_costs(problem: Any, scale: float | None, *, square: bool = True) -> CostProblem:
    """Validate an LSAP, k-best LSAP or LBAP instance and scale its costs.

    Only `lsap` passes square=False, to accept rectangular problems.
    """
    edges = to_edges(problem)
    if edges is None:
        costs = to_dense(problem)
        shape = costs.shape
    elif edges.cost is None:
        raise InvalidProblemError("edges need costs for this problem")
    else:
        costs, shape = edges.cost, edges.shape
    if square and shape[0] != shape[1]:
        raise InvalidProblemError(f"costs must be square, not {shape[0]}x{shape[1]}")
    return CostProblem((shape[0], shape[1]), _costs(costs, scale), edges)


def encode_graph(graph: Any) -> bytes:
    """Encode an MCM instance in the binaries' input format."""
    edges = to_edges(graph)
    if edges is None:
        dense = to_dense(graph) != 0
        return _encode(_DENSE_GRAPH, dense.shape, 0, dense)
    u, v = edges.u, edges.v
    if edges is not graph:  # In a SciPy graph, a stored zero is no edge.
        keep = np.asarray(edges.cost) != 0
        u, v = u[keep], v[keep]
    return _encode(_SPARSE_GRAPH, edges.shape, len(u), u, v)


def encode_qap(a: Any, b: Any, c: Any, scale: float | None) -> bytes:
    """Encode a QAP instance, scaling a and b by scale and c by its square."""
    square = None if scale is None else scale * scale
    matrices = []
    for name, x, s in (("a", a, scale), ("b", b, scale), ("c", c, square)):
        if name == "c" and x is None:
            continue
        if to_edges(x) is not None:
            raise InvalidProblemError(f"{name} must be a dense matrix")
        try:
            m = to_dense(x)
            matrices.append(_costs(m, s))
        except InvalidProblemError as e:
            raise InvalidProblemError(f"{name}: {e}") from e
        n = len(matrices[0])
        if m.shape != (n, n):
            raise InvalidProblemError(
                f"{name} must be {n}x{n}, not {m.shape[0]}x{m.shape[1]}"
            )
    return _encode(_QAP, matrices[0].shape, len(matrices), *matrices)


def _encode(
    kind: int, shape: tuple[int, ...], edges: int, *arrays: NDArray[Any]
) -> bytes:
    """Encode a problem; internal/cli/binary.go documents the format.

    For a QAP, edges is the number of matrices.
    """
    if min(shape) < 0:
        raise InvalidProblemError(f"shape must not be negative: {shape}")
    parts: list[Any] = [struct.pack("<4sHHQQQ", b"\0APB", 1, kind, *shape, edges)]
    for a in arrays:
        dtype = np.uint8 if a.dtype == bool else np.dtype("<i8")
        parts.append(np.ascontiguousarray(a, dtype=dtype))
    return b"".join(parts)


def _indices(name: str, x: ArrayLike) -> NDArray[np.int64]:
    a = np.asarray(x)
    if a.size and a.dtype.kind not in "iu":
        raise InvalidProblemError(f"{name} must contain integers, not {a.dtype}")
    return a.astype(np.int64)


def _costs(x: Any, scale: float | None) -> NDArray[np.int64]:
    """Return costs as int64, scaled and rounded if scale is given."""
    a = np.asarray(x)
    if a.dtype.kind == "O" and all(isinstance(c, int) for c in a.flat):
        raise InvalidProblemError("costs must fit in 64-bit integers")
    if a.dtype.kind not in "biuf":
        raise InvalidProblemError(f"costs must be numeric, not {a.dtype}")
    if a.dtype.kind == "u" and a.size and a.max() > np.iinfo(np.int64).max:
        raise InvalidProblemError("costs must fit in 64-bit integers")
    if a.dtype.kind != "f" and scale is None:
        return a.astype(np.int64)

    a = a.astype(np.float64)
    if not np.isfinite(a).all():
        raise InvalidProblemError(
            "costs must be finite; to forbid an edge, pass Edges without it"
        )
    if scale is not None:
        return _scale(a, scale)
    if (a != np.trunc(a)).any():
        raise InvalidProblemError(
            "costs must be integers; pass scale to multiply and round them"
        )
    if (np.abs(a) > _MAX_EXACT_FLOAT).any():
        raise InvalidProblemError("float costs must be at most 2**53 in magnitude")
    return a.astype(np.int64)


def _scale(a: NDArray[np.float64], scale: float) -> NDArray[np.int64]:
    """Multiply and round halves away from zero, as the binaries' -scale does."""
    with np.errstate(over="ignore"):
        x = a * scale
    whole = np.trunc(x)
    with np.errstate(invalid="ignore"):
        x = whole + np.where(np.abs(x - whole) >= 0.5, np.sign(x), 0)
    if not ((x >= -(2.0**63)) & (x < 2.0**63)).all():
        raise InvalidProblemError("scaled costs must fit in 64-bit integers")
    rounded: NDArray[np.int64] = x.astype(np.int64)
    return rounded

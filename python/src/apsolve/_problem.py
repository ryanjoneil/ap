"""Translate Python inputs to the JSON values the binaries read."""

from typing import Any, TypeAlias

import numpy as np
from numpy.typing import ArrayLike, NDArray

from ._errors import InvalidProblemError

_MAX_EXACT_FLOAT = 2**53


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


def costs_to_json(dense: NDArray[Any] | None, edges: Edges | None, scaled: bool) -> Any:
    """Encode an LSAP, k-best LSAP or LBAP instance."""
    shape = edges.shape if edges is not None else dense.shape  # type: ignore[union-attr]
    if shape[0] != shape[1]:
        raise InvalidProblemError(f"costs must be square, not {shape[0]}x{shape[1]}")
    if edges is None:
        return _costs(dense, scaled).tolist()
    if edges.cost is None:
        raise InvalidProblemError("edges need costs for this problem")
    cost = _costs(edges.cost, scaled).tolist()
    triples = zip(edges.u.tolist(), edges.v.tolist(), cost, strict=True)
    return {"n": shape[0], "edges": list(triples)}


def graph_to_json(graph: Any) -> Any:
    """Encode an MCM instance."""
    edges = to_edges(graph)
    if edges is None:
        return (to_dense(graph) != 0).tolist()
    u, v = edges.u, edges.v
    if edges is not graph:  # In a SciPy graph, a stored zero is no edge.
        keep = np.asarray(edges.cost) != 0
        u, v = u[keep], v[keep]
    pairs = list(zip(u.tolist(), v.tolist(), strict=True))
    return {"nu": edges.shape[0], "nv": edges.shape[1], "edges": pairs}


def _indices(name: str, x: ArrayLike) -> NDArray[np.int64]:
    a = np.asarray(x)
    if a.size and a.dtype.kind not in "iu":
        raise InvalidProblemError(f"{name} must contain integers, not {a.dtype}")
    return a.astype(np.int64)


def _costs(x: Any, scaled: bool) -> NDArray[Any]:
    """Return costs as int64, or as float64 if they will be scaled."""
    a = np.asarray(x)
    if a.dtype.kind == "O" and all(isinstance(c, int) for c in a.flat):
        raise InvalidProblemError("costs must fit in 64-bit integers")
    if a.dtype.kind not in "biuf":
        raise InvalidProblemError(f"costs must be numeric, not {a.dtype}")
    if a.dtype.kind == "u" and a.size and a.max() > np.iinfo(np.int64).max:
        raise InvalidProblemError("costs must fit in 64-bit integers")
    if a.dtype.kind != "f":
        return a.astype(np.int64)

    a = a.astype(np.float64)
    if not np.isfinite(a).all():
        raise InvalidProblemError(
            "costs must be finite; to forbid an edge, pass Edges without it"
        )
    if scaled:
        return a
    if (a != np.trunc(a)).any():
        raise InvalidProblemError(
            "costs must be integers; pass scale to multiply and round them"
        )
    if (np.abs(a) > _MAX_EXACT_FLOAT).any():
        raise InvalidProblemError("float costs must be at most 2**53 in magnitude")
    return a.astype(np.int64)

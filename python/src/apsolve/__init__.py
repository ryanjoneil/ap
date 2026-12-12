"""Assignment problem solvers, backed by the Go solvers in github.com/ryanjoneil/ap.

By convention, import it with `import apsolve as ap`.

Each function solves one problem by piping it through a bundled binary:

- `lsap`: linear sum assignment, minimizing the total cost.
- `klsap`: the k cheapest linear sum assignments, in order.
- `lbap`: linear bottleneck assignment, minimizing the largest cost used.
- `mcm`: maximum cardinality bipartite matching.
- `qap`: quadratic assignment, where costs depend on pairs of assignments.
"""

from ._errors import APError, CostOverflowError, InfeasibleError, InvalidProblemError
from ._problem import Edges
from ._solvers import (
    Assignment,
    LSAPResult,
    Matching,
    QAPResult,
    klsap,
    lbap,
    lsap,
    mcm,
    qap,
)

__all__ = [
    "APError",
    "Assignment",
    "CostOverflowError",
    "Edges",
    "InfeasibleError",
    "InvalidProblemError",
    "LSAPResult",
    "Matching",
    "QAPResult",
    "klsap",
    "lbap",
    "lsap",
    "mcm",
    "qap",
]

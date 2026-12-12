"""Exceptions raised by the solvers."""


class APError(Exception):
    """Base class for every error raised by this package."""


class InvalidProblemError(APError, ValueError):
    """The problem or an argument is malformed."""


class InfeasibleError(APError):
    """No assignment uses only the edges that exist."""


class CostOverflowError(APError, OverflowError):
    """Solving would overflow 64-bit integers; use smaller costs or scale."""

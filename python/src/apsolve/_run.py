"""Run a bundled solver binary as a subprocess."""

import json
import os
import subprocess
from pathlib import Path
from typing import Any

from ._errors import APError, CostOverflowError, InvalidProblemError

_BIN = Path(__file__).parent / "_bin"


def run(solver: str, problem: Any, *args: str) -> dict[str, Any]:
    """Write problem to the solver as JSON and return its decoded output."""
    path = _BIN / (solver + (".exe" if os.name == "nt" else ""))
    data = json.dumps(problem, separators=(",", ":")).encode()
    try:
        done = subprocess.run([path, *args], input=data, capture_output=True)
    except OSError as e:
        raise APError(f"can't run the bundled {solver} binary: {e}") from e
    if done.returncode == 0:
        out: dict[str, Any] = json.loads(done.stdout)
        return out

    # The binaries report every error as "<solver>: <message>" and exit 1.
    # Anything else is a crash.
    message = done.stderr.decode(errors="replace").strip()
    if done.returncode != 1 or not message.startswith(f"{solver}: "):
        raise APError(f"{solver} exited with code {done.returncode}: {message}")
    if "arithmetic overflow" in message:
        raise CostOverflowError(f"{solver}: solving would overflow 64-bit integers")
    raise InvalidProblemError(message)

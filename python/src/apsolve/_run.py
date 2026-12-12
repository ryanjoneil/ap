"""Run a bundled solver binary as a subprocess."""

import json
import os
import subprocess
from pathlib import Path
from typing import Any

from ._errors import APError, CostOverflowError, InvalidProblemError

_BIN = Path(__file__).parent / "_bin"


def run(solver: str, problem: bytes, *args: str) -> dict[str, Any]:
    """Write an encoded problem to the solver and return its decoded output."""
    path = _BIN / (solver + (".exe" if os.name == "nt" else ""))
    try:
        done = subprocess.run([path, *args], input=problem, capture_output=True)
    except OSError as e:
        raise APError(f"can't run the bundled {solver} binary: {e}") from e
    if done.returncode == 0:
        out: dict[str, Any] = json.loads(done.stdout)
        return out

    # The binaries report an error as "<solver>: <message>" and exit 3 for
    # overflow and 1 for anything else. Any other ending is a crash.
    message = done.stderr.decode(errors="replace").strip()
    if done.returncode == 3:
        raise CostOverflowError(f"{solver}: solving would overflow 64-bit integers")
    if done.returncode != 1 or not message.startswith(f"{solver}: "):
        raise APError(f"{solver} exited with code {done.returncode}: {message}")
    raise InvalidProblemError(message)

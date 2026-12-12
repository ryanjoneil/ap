"""Build the Go binaries that the wheel bundles, and tag the wheel to match.

The binaries come from the Go module in the parent directory, so only wheels can be
built, from a checkout of the whole repo. Set GOOS and GOARCH to build a wheel for
another platform.
"""

import os
import shutil
import subprocess
from pathlib import Path
from typing import Any

from hatchling.builders.hooks.plugin.interface import BuildHookInterface

SOLVERS = ("klsap", "lbap", "lsap", "mcm", "qap")

# Binaries are built without cgo, so on Linux they're static and run on any libc.
# Go 1.27 needs macOS 13.
PLATFORMS = {
    ("linux", "amd64"): "manylinux_2_17_x86_64.musllinux_1_1_x86_64",
    ("linux", "arm64"): "manylinux_2_17_aarch64.musllinux_1_1_aarch64",
    ("darwin", "amd64"): "macosx_13_0_x86_64",
    ("darwin", "arm64"): "macosx_13_0_arm64",
    ("windows", "amd64"): "win_amd64",
    ("windows", "arm64"): "win_arm64",
}


class CustomBuildHook(BuildHookInterface):
    """Runs `go build` for each solver before the wheel is assembled."""

    def initialize(self, version: str, build_data: dict[str, Any]) -> None:
        """Build the binaries into src/apsolve/_bin."""
        if shutil.which("go") is None:
            raise RuntimeError(
                "building apsolve from source needs Go (https://go.dev/dl); "
                "install a prebuilt wheel instead if there is one for your platform"
            )
        root = Path(self.root)
        module = root.parent
        if not (module / "cmd" / "lsap").is_dir():
            raise RuntimeError("build from a checkout of the whole ap repo")
        target = subprocess.run(
            ["go", "env", "GOOS", "GOARCH"],
            cwd=module,
            check=True,
            capture_output=True,
            text=True,
        ).stdout.split()
        goos, goarch = target
        if (goos, goarch) not in PLATFORMS:
            raise RuntimeError(f"no wheel platform tag for {goos}/{goarch}")

        out = root / "src" / "apsolve" / "_bin"
        shutil.rmtree(out, ignore_errors=True)
        out.mkdir(parents=True)
        suffix = ".exe" if goos == "windows" else ""
        for solver in SOLVERS:
            subprocess.run(
                ["go", "build", "-trimpath", "-ldflags=-s -w",
                 "-o", str(out / (solver + suffix)),
                 f"./cmd/{solver}"],
                cwd=module, check=True, env={**os.environ, "CGO_ENABLED": "0"},
            )  # fmt: skip
        build_data["pure_python"] = False
        build_data["tag"] = f"py3-none-{PLATFORMS[goos, goarch]}"

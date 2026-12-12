# apsolve, the Python package: design

Issue #45. Milestone v0.7.

Status: steps 1 and 2 are implemented. Step 3 is a proposal.

## Why

Make the `ap` solvers usable from Python without a second implementation and
without making the Go module worse. A Rust core would have forced cgo on Go
users, and the largest gaps to other solvers are algorithmic, not a matter of
language. Other languages can reuse the same binaries.

The package lives in `python/`, which is the one exception to the repo being Go
only (#39). It's named `apsolve`, by convention imported `as ap`: `ap` is taken on
PyPI, and PyPI treats `ap.py` and `ap-py` as the taken `appy`.

## Step 1: one subprocess per call (done, #45)

- One function per problem. Inputs are arrays, `Edges` or SciPy sparse
  matrices; results are small frozen dataclasses holding NumPy arrays.
- Each call runs one binary once. Input errors are found in Python where that's
  cheap, and the binary's own message is used otherwise.
- Wheels contain the four binaries, built without cgo by `hatch_build.py` from
  the Go code in the same checkout. There's no source distribution, since it
  would have to carry the Go module.
- `fix`/re-solve isn't offered: solver state ends with the process.

## Step 2: a binary input format (done, #47)

With JSON, one quick run of dense uniform `lsap` from Python took about 0.2 s at
n = 1,000 and 6.6 s at n = 5,000. With binary input it took 0.05 s and 2.0 s,
which is close to solving in Go. The machine was loaded, so these show scale only.

The main README documents the format, and `internal/cli/binary.go` reads it.

- The binaries detect it from the first byte, which can't begin a JSON value, so
  there's no new flag. JSON input is unchanged.
- Sparse problems are stored by column (all rows, all columns, all costs), so
  that NumPy arrays can be written as they are.
- Costs are integers and `-scale` is rejected. `apsolve` scales and unscales
  itself, rounding halves away from zero as Go does. A test compares it with the
  CLI's `-scale`.
- Output stays JSON. It's O(n) because `apsolve` computes reduced costs from the
  costs and dual prices instead of asking for them.
- The header's sizes aren't trusted: arrays are read in chunks, so a false size
  runs out of input instead of allocating memory.
- Overflow has its own exit code, 3, so callers needn't match error text. It
  isn't 2 because a Go panic exits with that.

## Step 3: a long-running process (only if needed)

Keeping the process open would remove the startup cost and allow `Fix`,
re-solve and `Copy` from Python. It needs request framing, solver handles and
process lifecycle rules, so it waits for a real use.

# apsolve, the Python package: design

Issue #45. Milestone v0.7.

Status: step 1 is implemented. Steps 2 and 3 are proposals.

## Why

Make the `ap` solvers usable from Python without a second implementation and
without making the Go module worse. A Rust core would have forced cgo on Go
users, and the largest gaps to other solvers are algorithmic, not a matter of
language. Other languages can reuse the same binaries.

The package lives in `python/`, which is the one exception to the repo being Go
only (#39). It's named `apsolve`, by convention imported `as ap`: `ap` is taken on
PyPI, and PyPI treats `ap.py` and `ap-py` as the taken `appy`.

## Step 1: JSON over a subprocess (done)

- One function per problem. Inputs are arrays, `Edges` or SciPy sparse
  matrices; results are small frozen dataclasses holding NumPy arrays.
- Each call runs one binary once. Input errors are found in Python where that's
  cheap, and the binary's own message is used otherwise.
- Wheels contain the four binaries, built without cgo by `hatch_build.py` from
  the Go code in the same checkout. There's no source distribution, since it
  would have to carry the Go module.
- `fix`/re-solve isn't offered: solver state ends with the process.

Known weakness: overflow is recognized by matching the binary's error text.

## Step 2: a binary format (proposed)

On dense uniform `lsap`, JSON makes a call from Python about 2x slower than the
solve alone at n = 5,000 and about 5x at n = 1,000. Raw integers avoid most of
that.

Input, all little-endian, 8-byte aligned so that arrays can be written as they
are:

| bytes | field |
|---|---|
| 0-3 | magic: `0x00 'A' 'P' 'B'`, which can't begin a JSON value |
| 4-5 | version, `u16` = 1 |
| 6-7 | kind, `u16`: 1 dense costs, 2 sparse costs, 3 dense graph, 4 sparse graph |
| 8-31 | rows, columns, edges, each `u64` (edges is 0 for dense) |
| 32- | dense: rows x columns `i64` costs (`u8` for a graph), by row. Sparse: all u, then all v, then all costs, each `i64` (no costs for a graph) |

- The binary detects the format from the first byte, so there's no new flag.
- Costs are already scaled integers, and `-scale` is rejected with this format.
  Python then scales and unscales, rounding halves away from zero as Go does.
- Output stays JSON. It's O(n), except for reduced costs, which Python can
  compute from the costs and dual prices.
- Declared sizes aren't trusted: the binary reads in chunks rather than
  allocating what the header asks for.
- Errors need a machine-readable code, for example exit code 3 for overflow.

## Step 3: a long-running process (only if needed)

Keeping the process open would remove the startup cost and allow `Fix`,
re-solve and `Copy` from Python. It needs request framing, solver handles and
process lifecycle rules, so it waits for a real use.

# Concurrency: design

Issue #61. Milestone v0.8. Status: approved by the owner on 2026-12-12.

## Why

Every solver uses one core. The owner asked for "concurrency for solvers where
it makes sense". It makes sense where one call does a lot of independent work.

| Solver | Independent work in one call | Proposal |
|---|---|---|
| `qap` `Assign` | Subtrees of the branch-and-bound | Yes |
| `qap` `Search` | Searches from different starts | Yes |
| `klsap` `Next` | Up to n − 1 subproblems, each a `lsap` solve | Yes, if benchmarks agree |
| `lsap`, `lbap`, `mcm` | None worth it. Each step depends on the last, and is short | No |

Callers can already solve separate problems in parallel, one solver per
goroutine. The book (§4.11) covers parallel algorithms for the linear problem.
They split up much shorter steps, and aren't proposed here.

## Goals

- Use several cores for one solve, only when the caller asks.
- With one worker, behave exactly as now and run no slower.
- Never change what is proven: costs, bounds and optimality stay correct for
  any number of workers.
- Leave no goroutine running after a call returns.

## Non-goals

- Several machines, or GPUs.
- Making a solver safe to call from several goroutines. `Copy` is for that.
- Waiting on #60. The search works with any bound.

## API

```go
// SetWorkers sets how many goroutines Assign and Search may use. The default
// is 1. If n < 1, it is the number that Go runs at once (GOMAXPROCS).
func (q *QAP[T]) SetWorkers(n int)

// Search runs one tabu search per seed. (Was: seed uint64.)
func (q *QAP[T]) Search(iterations int, seeds ...uint64) ap.Permutation

// SetWorkers sets how many goroutines Next may use.
func (a *KLSAP[T]) SetWorkers(n int)
```

- **The default is one worker**, so nothing takes all of a machine unasked.
- `Copy` keeps the setting.
- **Alternatives for `SetWorkers`:** a parameter of `Assign` and `Next` would
  break callers and is usually 1. Options passed to `New` would be a new pattern
  in this module.
- `q.Search(1000, 7)` compiles and behaves as before. Only code that stores
  `Search` as a function value would notice the change.

The `qap` and `klsap` commands get `-workers` (default 1, and 0 for every core),
and `qap` gets `-starts s` (default 1), which uses seeds `seed` to `seed+s-1`. In
Python they are `workers=` and `starts=`.

## Are results the same for any number of workers?

| Call | Same result? |
|---|---|
| `Search` | Yes, exactly |
| `klsap` `Next` | Yes, exactly, including the order of ties |
| `Assign`, finished | Same cost and bound. The permutation may be a different optimal one, and may differ between runs |
| `Assign`, stopped | No. Nor is it now, since it depends on timing |

Making `Assign` return the same permutation would mean searching every subtree
that could hold an equally good one. That gives up much of the pruning, so it
isn't proposed. One worker stays deterministic.

## `qap` `Assign`

Today one goroutine searches the tree depth first. Approaches:

1. **Hand over subtrees when a worker is idle (proposed).** Each worker searches
   depth first with its own state. When some worker is idle, a busy one puts the
   unsearched children of its current node in a shared queue, unless the node is
   too deep to be worth it. Subtrees differ enormously in size, and this adapts.
2. **Split the top of the tree up front** and let workers take pieces. Simpler,
   but one large piece can leave the rest idle at the end.
3. **A master that hands out every node,** as in the grid solvers of book §8.1.4.
   Our nodes take microseconds, so the handover would cost more than the work.

Details:

- The best cost is shared and read without locking, so every worker prunes with
  the newest one. Saving a better permutation takes a lock.
- A queued subtree is its list of placements and its bound. The worker that takes
  it rebuilds its own state from them.
- When stopped, the bound is the smallest over the queue and what each worker left
  open.
- If any worker meets `ap.ErrOverflow`, all stop, and `Assign` returns it as now.

## `qap` `Search`

Book §8.2.5 says Taillard gave two parallel versions of the robust tabu search:
split the swaps of each iteration between processors, or run independent searches
from different starts.

**Proposed: independent searches,** one per seed. An iteration takes about 7 µs at
n = 30 and 80 µs at n = 100, too short to split between goroutines. It also
improves quality directly: at 100,000 iterations, `tai40b` reached the best known
cost from 7 of 10 starts and `sko49` from 2 of 10.

Each search starts from the best solution known before the call and doesn't see the
others. The best result wins, and the earliest seed on a tie. That is what makes
the result independent of the number of workers.

## `klsap`

After returning an assignment, `Next` splits its subproblem into up to n − 1
children (Murty's method) and solves each one. Those solves are nearly all of the
run time: 68 s for n = 1,000 and k = 100.

**Proposed: solve the children in parallel.** One goroutine copies the parent for
each child, in order, as now. Workers solve the copies. Results join the queue in
the original order, so ties break as before, and the first error in that order is
the one returned. At most two unfinished or unqueued children per worker exist at
once, so memory stays bounded.

The risk is memory speed: at n = 1,000 each solve scans an 8 MB matrix shared by
all workers. The benchmark decides.

## Benchmarks decide

Measured with 1, 2, 4, 8 and 16 workers on an otherwise idle 16-core machine:

| Keep it if, with 8 workers | Instances |
|---|---|
| `Assign` is at least 5 times faster | nug16b, tai17a, scr20 |
| `Search` is at least 6 times faster for 8 seeds | tai40a, tai100a |
| `klsap` is at least 4 times faster | n = 1,000, k = 100 |

With one worker, each must be within 2% of the version before. The thresholds are
a judgment, not from a source. These runs need the owner's go-ahead, since they
use many cores.

## Tests

- Every existing `qap` and `klsap` test also runs with several workers, under
  `-race`.
- `Assign` matches brute force, and its bound never exceeds the optimum when
  stopped at random points.
- `Search` and `klsap` give identical output for 1, 2 and 7 workers, with many ties.
- No goroutine outlives a call: finished, stopped, or failed with an overflow.

## Delivery

One issue and PR each, into `v0.8`:

1. `qap` `Search` with several seeds. The simplest, and it sets the API.
2. `qap` `Assign`.
3. `klsap` `Next`.
4. The commands, the Python package, and recorded results.

#60, the stronger bound, can come before or after. It makes nodes slower and fewer,
which suits several workers, but its memory is counted per worker.

## Sources

- The book: §4.11 for parallel linear assignment, §8.1.4 for parallel
  branch-and-bound, §8.2.5 for parallel tabu search.
- E.D. Taillard. Robust taboo search for the quadratic assignment problem.
  *Parallel Comput.* 17:443–455, 1991. [661] Not available to check, so the book's
  description of it is used.

Handing over subtrees to idle workers is our choice, not from a source we checked.

## Decided by the owner (2026-12-12)

1. One worker by default, set with `SetWorkers`.
2. `Search` takes several seeds.
3. `Assign` with several workers may return a different, equally good permutation.

## Left to the builder

- How deep a node may be and still hand over its children. (For now, it needs at
  least 6 unplaced facilities. With that, `Assign` was 7.1 to 7.4 times faster with 8
  workers, so no other value was tried.)
- Whether `Assign`'s short first search uses several starts. (It doesn't.)

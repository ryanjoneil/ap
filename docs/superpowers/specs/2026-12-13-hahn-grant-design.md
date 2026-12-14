# Hahn–Grant bound: design

Issue #60. Status: the owner chose option 1 on 2026-12-14, so #60 moved from
milestone v0.8 to "later". Nothing was built.

## Why

The Gilmore–Lawler bound is what stops the proofs on nug18, had20, nug20 and
esc16a/b. The issue asks to try the dual procedure of Hahn and Grant (book
§7.6.2), and to keep it only if benchmarks show it earns its place.

## What the papers say

- **The bound.** Hahn and Grant (1998) keep n⁴ costs. Each pass first adds each
  pair's complementary cost to the submatrix about to be solved. It then solves
  an assignment problem in every submatrix, moving the result to that
  submatrix's leading cost. Last, it solves one assignment problem over the
  leading costs, adding the result to the bound. Before the next pass, each
  leading cost is spread evenly over its submatrix's rows. The first pass gives
  the Gilmore–Lawler bound. The published root bounds (nug12 523, nug20 2177)
  take 2,000 passes. After 100 passes they are 516 and 2158.
- **The search.** Hahn, Grant and Hall (1998) search depth first. Each child
  starts from its parent's transformed costs rather than from the original
  problem. A node stops its passes as soon as the bound passes the best cost
  known, or once it is clear the bound won't get there. Placements that are
  ruled out get a very large cost, so later passes use them.
- **Branching.** Hahn et al. (2001) found that branching on the row or column
  with the fewest surviving children (Mautor and Roucairol, what `qap` does
  today) stops helping above n = 15. Instead, they estimate every child's bound
  by solving the child's assignment problem over its leading costs, and branch
  on the row or column with the highest average estimate. This cut their run
  times by 5 to 20 times. Each estimate costs about as much as one pass.
- **Karisch et al. (1999)** show that this bound, Gilmore–Lawler, and the others
  based on a linearization are one algorithm with different settings. Their
  best setting (KCCEB) is about as strong as Hahn and Grant's after 128 to 512
  passes. Their stronger result comes from branching once and bounding each
  child briefly, instead of bounding one node for a long time.

## The prototype

A throwaway program outside the repo, not committed. It has:

- an assignment kernel checked against brute force;
- every leading cost spread before the submatrices are solved;
- complementary costs pulled into each submatrix as Hahn and Grant do;
- children started from the parent's costs;
- ruled-out placements given a very large cost;
- up to 4 passes at each node, stopped early once they can't reach the best
  cost;
- the 2001 branching rule.

Its first pass gives exactly the published Gilmore–Lawler bounds (nug12 493,
nug15 963, nug20 2057, had16 3358, tai20a 580674).

## Results

Seconds of CPU to prove the known optimum on one core, starting from it. The
limit was 600 s.

| Instance | Today's `qap` | Prototype, today's branching | Prototype, 2001 branching |
|---|---|---|---|
| nug15 | **1.4** | 3.3 | 2.5 |
| had16 | 4.3 | 5.9 | **1.4** |
| nug16b | **6.7** | 12.8 | 11.5 |
| esc16a | 131 | 154 | **43** |
| esc16b | **277** | not proven | not proven |
| tai17a | 70 | 61 | **48** |
| nug18 | 168 | 187 | **155** |
| scr20 | **19** | 44 | 52 |
| had20 | not proven | 301 | **139** |
| nug20 | not proven | not proven | not proven |

With the 2001 branching, the prototype wins on 5 instances and loses on 4. Over
the 9 that at least one solver proves, it is about as fast as today's solver
on average (geometric mean). It proves had20, which today's solver can't in
600 s, but it doesn't prove esc16b, which today's solver does. Neither proves
nug20.

## Options

1. **Don't build it now.** Move #60 to a later milestone, and record these
   results there. Release v0.8 with what's already done.
2. **Build it as a second bound for callers to choose**, for example with a
   `SetBound` method. That is new API and n⁴ memory (about 40 MB at n = 30),
   kept for the instances it wins on. The design doc's rule that benchmarks
   decide argues against keeping something that wins only half the time.
3. **Keep working on the prototype** to see whether a careful build would win
   everywhere. The likely levers are cheaper passes (reusing work between
   passes) and Karisch et al.'s settings. That is open-ended research.

Recommendation: option 1. The owner chose it.

## References

- P.M. Hahn and T. Grant. Lower bounds for the quadratic assignment problem
  based upon a dual formulation. Operations Research 46(6) (1998) 912–922.
- P.M. Hahn, T. Grant and N. Hall. A branch-and-bound algorithm for the
  quadratic assignment problem based on the Hungarian method. European Journal
  of Operational Research 108 (1998) 629–640.
- P.M. Hahn, W.L. Hightower, T.A. Johnson, M. Guignard-Spielberg and C.
  Roucairol. Tree elaboration strategies in branch-and-bound algorithms for
  solving the quadratic assignment problem. Yugoslav Journal of Operations
  Research 11(1) (2001) 41–60.
- S.E. Karisch, E. Çela, J. Clausen and T. Espersen. A dual framework for lower
  bounds of the quadratic assignment problem based on linearization. Computing
  63 (1999) 351–403.
- T. Mautor and C. Roucairol. A new exact algorithm for the solution of
  quadratic assignment problems. Discrete Applied Mathematics 55 (1994)
  281–293.

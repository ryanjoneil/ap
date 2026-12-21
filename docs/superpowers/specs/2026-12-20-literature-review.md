# Literature review: assignment problems since Burkard, Dell'Amico & Martello

Issue #83. Prepared 2026-12-20, after v0.8.0, to plan next steps. The plan it
supports is in the suite design doc's
[Roadmap](2026-11-25-ap-solver-suite-design.md#roadmap). Main text: R. Burkard,
M. Dell'Amico, S. Martello, *Assignment Problems*, revised reprint, SIAM 2012
(BDM below).

Nothing here is implemented yet. When something is, its citation goes in the
package's `doc.go` and the README's References, checked against the original
as the [Citations](2026-11-25-ap-solver-suite-design.md#citations) rules require.

**How citations were checked.** Every entry below was checked against at least one
source fetched during this review: Crossref DOI metadata (`api.crossref.org/works`),
OpenAlex or Semantic Scholar abstracts keyed by DOI, arXiv abstract pages, or the
publisher or author page named in the entry. Where a claim about a paper's *content*
comes only from a search snippet and not from a fetched abstract, the entry says so.
Items marked **UNVERIFIED** could not be confirmed against a fetched source.
Publisher landing pages for Elsevier, DBLP and HAL refused automated access, so the
metadata for those papers comes from Crossref.

**Spot check.** The three 2026 arXiv items (5, 26, 27) were re-fetched separately;
titles, authors, dates and the headline results match their abstracts, with the two
corrections noted in items 5 and 27.

**Caveat on very recent preprints.** Three QAP items (Brixius & Goux; Brixius; Hou,
Nguyen & Toh) are arXiv preprints from November to December 2026. They are not peer
reviewed and their claims haven't been replicated yet.

---

## 0. General surveys that bracket BDM

1. **D.W. Pentico.** "Assignment problems: A golden anniversary survey." *European
   Journal of Operational Research* 176:774–793, 2007. doi:10.1016/j.ejor.2005.09.014.
   Older than BDM, but it is the broadest catalogue of LAP *variants* (semi-assignment,
   k-cardinality, bottleneck, generalized), useful as a checklist for the "later" roadmap.
   BDM has replaced it for algorithms.

2. **R.E. Burkard.** "Quadratic Assignment Problems." In *Handbook of Combinatorial
   Optimization*, 2nd ed., Springer, 2013, pp. 2741–2814. doi:10.1007/978-1-4419-7997-1_22.
   The book's QAP author updating the QAP material; the closest thing to a
   "BDM chapter 7–9, 2013 edition".

No general LAP survey published since 2012 turned up that improves on BDM. The
literature since then is spread across specialist papers, listed below.

---

## 1. LSAP: dense, sparse, rectangular

3. **D.F. Crouse.** "On implementing 2D rectangular assignment algorithms." *IEEE
   Transactions on Aerospace and Electronic Systems* 52(4):1679–1696, 2016.
   doi:10.1109/TAES.2016.140952.
   A review that combines the best known techniques into one rectangular
   shortest-augmenting-path (JV-family) algorithm and a k-best rectangular variant,
   with code. SciPy's `linear_sum_assignment` cites it as its algorithm ("modified
   Jonker–Volgenant with no initialization", rectangular supported; checked on the
   SciPy docs page). **The most useful single source for rectangular LSAP in `lsap`
   and for rectangular k-best in `klsap`.**

4. **J. Bijsterbosch & A. Volgenant.** "Solving the rectangular assignment problem
   and applications." *Annals of Operations Research* 181:443–462, 2010.
   doi:10.1007/s10479-010-0757-3.
   Adapts a LAP algorithm (Volgenant's JV line) to rectangular problems directly,
   without padding to square, and uses it to solve k-cardinality LAP and LAP with
   outsourcing by transformation. The authors report it is competitive with or faster
   than the special-purpose codes. Gives a peer-reviewed benchmark case for doing
   rectangular natively rather than padding.

5. **R. Siv, R. Reme, M. Mancas & B. Gosselin.** "Native rectangular linear assignment
   with implicit rejection: A Jonker–Volgenant solver without square expansion."
   arXiv:2610.35948, 2026 (v3, 23 Nov 2026).
   A reproducible benchmark of native-rectangular JV (Rust/C++) that also evaluates
   LAPX: more than 3% faster than the SciPy reference on all 102 required cases (the
   abstract makes that claim against SciPy only, and claims no universal ranking). The authors state plainly
   that the gains depend on representation, initialization and sparsity. This is
   recent evidence that native rectangular beats padding, though by a modest margin.

6. **L. Ramshaw & R.E. Tarjan.** "A weight-scaling algorithm for min-cost imperfect
   matchings in bipartite graphs." *Proc. IEEE 53rd FOCS*, 2012, pp. 581–590.
   doi:10.1109/FOCS.2012.9.
   Theory paper: a weight-scaling bound for *unbalanced* (rectangular / imperfect)
   assignment that depends on the smaller side. Cite it if `lsap` gets
   rectangular support. It is not a practical code.

7. **K. Date & R. Nagi.** "GPU-accelerated Hungarian algorithms for the linear
   assignment problem." *Parallel Computing* 57:52–72, 2016.
   doi:10.1016/j.parco.2016.05.012.
   The standard reference for GPU LAP. Listed only to record that GPU work is
   explicitly a non-goal for `ap`.

**Large-scale comparisons.** No peer-reviewed head-to-head benchmark of JV, auction
and cost scaling (CSA) since about 2008 turned up. The most recent broad comparisons are
still Goldberg & Kennedy (1995) and Dell'Amico & Toth (2000), both covered by BDM. A
non-peer-reviewed CRAN vignette (`couplr`) reports JV fastest at n = 1000 with CSA
1.6×, Hungarian 1.9× and auction 2.1× slower. That is anecdotal, but it fits BDM's
conclusion. **No evidence surfaced that a one-shot alternative (auction or
cost scaling) beats JV in general.** The roadmap's "one-shot algorithm only if
benchmarks call for it" stands. The likeliest place to gain is large sparse
instances with a wide cost range, where `lsap` could test CSA against the existing
Goldberg–Kennedy instance classes.

---

## 2. Maximum-cardinality bipartite matching

8. **I.S. Duff, K. Kaya & B. Uçar.** "Design, implementation, and analysis of maximum
   transversal algorithms." *ACM Transactions on Mathematical Software* 38(2):13:1–31,
   2011. doi:10.1145/2049673.2049677.
   Seven augmenting-path algorithms (Hopcroft–Karp and its variants, MC21, PFP and
   others) implemented on a common code base and compared on a wide range of sparse
   matrices. The authors call it the most comprehensive such comparison, and they
   describe an enhancement that "improves the performance of one of the existing
   algorithms in most cases, sometimes significantly" (from the fetched abstract).
   **This is the paper to read before tuning `mcm`.**

9. **K. Kaya, J. Langguth, F. Manne & B. Uçar.** "Push-relabel based algorithms for the
   maximum transversal problem." *Computers & Operations Research* 40(5):1266–1275,
   2013. doi:10.1016/j.cor.2012.12.009.
   A carefully tuned push-relabel is "competitive with all known augmenting
   path-based algorithms, and superior to the pseudoflow-based ones" (HAL abstract,
   seen as a search snippet). So push-relabel does not clearly beat Hopcroft–Karp.
   `mcm`'s choice holds, and push-relabel is a possible benchmark challenger.

10. **J. Langguth, F. Manne & P. Sanders.** "Heuristic initialization for bipartite
    matching problems." *ACM Journal of Experimental Algorithmics* 15, 2010.
    doi:10.1145/1671970.1712656.
    Shows that the speed of exact matching algorithms depends heavily on the initial
    greedy matching (Karp–Sipser and others), and proposes a new initialization heuristic. It
    is the cheapest likely win for `mcm`.

11. **A. Azad, A. Buluç & A. Pothen.** "Computing maximum cardinality matchings in
    parallel on bipartite graphs via tree-grafting." *IEEE Transactions on Parallel
    and Distributed Systems* 28(1):44–59, 2017. doi:10.1109/TPDS.2016.2546258.
    Multi-source BFS with tree grafting and direction-optimizing BFS: a
    shared-memory parallel MCM. Relevant if `mcm` follows `qap` and `klsap` into
    concurrency. It fits Go goroutines without breaking the no-GPU rule.

---

## 3. Bottleneck and other LAP variants

12. **M. Khoo, T.A. Wood, C. Manzie & I. Shames.** "A greedy and distributable approach
    to the Lexicographic Bottleneck Assignment Problem with conditions on exactness."
    *Automatica* 140:110240, 2022. doi:10.1016/j.automatica.2022.110240.
    LexBAP is usually solved in quartic time. The authors solve the sequential
    bottleneck problem (SeqBAP) in cubic time and give conditions under which its
    solutions coincide with LexBAP's. Almost the only recent algorithmic work on
    lexicographic bottleneck. The classic method remains Burkard & Rendl (1991,
    *Operations Research Letters* 10:303–308, doi:10.1016/0167-6377(91)90018-K), as in BDM.

13. **E. Gassner & B. Klinz.** "A fast parametric assignment algorithm with
    applications in max-algebra." *Networks* 55(2):61–77, 2010 (online 2009).
    doi:10.1002/net.20288.
    Parametric assignment in O(mn + n² log n) for 0/1 slopes. This gives the
    k-cardinality assignments for all k that correspond to "essential" terms.

14. **A. Rosenmann.** "Computing the sequence of k-cardinality assignments." *Journal
    of Combinatorial Optimization* 44:1265–1283, 2022. doi:10.1007/s10878-022-00889-4
    (arXiv:2104.04037).
    Completes Gassner–Klinz to all k in O(n³). The author notes this has **no clear
    advantage over the standard successive shortest path algorithm, which also gives
    every k-cardinality optimum in O(n³)**. For `ap` this means k-cardinality LSAP
    comes almost for free from `lsap`'s augmenting-path structure. Stop the
    augmentation after k steps, with a suitable dummy setup, or use the
    Bijsterbosch–Volgenant transformation (item 4).

**Balanced assignment and semi-assignment.** No significant algorithmic papers since
2008 turned up. Searches returned only the classics already in BDM: Martello, Pulleyblank, Toth &
de Werra (1984) for balanced; Kennington & Wang (1992) for semi-assignment, by
shortest augmenting path. BDM's treatment (Ch. 6) is still the reference. Semi-assignment
reduces to LSAP by replicating columns, so a thin wrapper is enough unless
benchmarks say otherwise.

---

## 4. k-best assignment (Murty)

15. **C.R. Pedersen, L.R. Nielsen & K.A. Andersen.** "An algorithm for ranking
    assignments using reoptimization." *Computers & Operations Research*
    35(11):3714–3726, 2008. doi:10.1016/j.cor.2007.04.008. Erratum: *C&OR* 37:426–427,
    2010, doi:10.1016/j.cor.2009.04.009.
    The journal version of the technical report `klsap` already cites (BDM ref [565]).
    **`klsap`'s doc comment should cite this journal paper and its erratum, not only
    the 2005 report.** It reoptimizes each subproblem in O(n²), for O(kn³) overall.

16. Crouse 2016 (item 3) also gives a k-best rectangular algorithm with bounded
    runtime built on the same JV core. This is the natural route to rectangular `klsap`.

17. **M. Motro & J. Ghosh.** "Scaling data association for hypothesis-oriented MHT."
    arXiv:1905.07466 (IEEE FUSION 2019).
    Engineering improvements for Murty-style k-best in tracking. The arXiv abstract
    confirms: handling undetected/false items without enlarging the matrix, early
    termination of solutions, and sparse or gated input. According to a search
    snippet, not confirmed against the full text, it also uses a queue bounded at k
    and stops a shortest-path solve early once its cost exceeds the current k-th best.
    Both are cheap ideas for `klsap` when k is known in advance, which is the case for
    a CLI. The authors' code (github.com/motrom/fastmurty) claims to be faster than other
    public implementations; that claim is self-reported.

The classic speedups from M.L. Miller, H.S. Stone and I.J. Cox, "Optimizing Murty's
ranked assignment method" (IEEE Trans. AES 33(3), 1997), are older than BDM and
mostly overlap with Pedersen et al.'s reoptimization. The volume and issue are
**UNVERIFIED** (seen only in search snippets).

---

## 5. Quadratic assignment

### 5a. Surveys

18. **A. Silva, L.C. Coelho & M. Darvish.** "Quadratic assignment problem variants: A
    survey and an effective parallel memetic iterated tabu search." *European Journal
    of Operational Research* 292(3):1066–1084, 2021. doi:10.1016/j.ejor.2020.11.035.
    The most recent peer-reviewed QAP survey found. It covers QAP and four variants
    (quadratic bottleneck, biquadratic, quadratic semi-assignment, generalized QAP),
    and it proposes PMITS, a parallel memetic algorithm with an iterated tabu search
    inside. It is also a good map of the 2007–2020 metaheuristic literature.
    (Note: an often-cited 2018 "comprehensive review of QAP" by Abdel-Basset et al. in
    *J. Ambient Intell. Humaniz. Comput.* has been **retracted**, according to its Crossref
    record (doi:10.1007/s12652-018-0917-x). Do not cite it.)

Item 2 (Burkard 2013) is the other post-BDM survey. Loiola et al. (EJOR 176, 2007)
is older than BDM.

### 5b. Lower bounds

19. **P.M. Hahn, Y.-R. Zhu, M. Guignard, W.L. Hightower & M.J. Saltzman.** "A level-3
    reformulation-linearization technique-based bound for the quadratic assignment
    problem." *INFORMS Journal on Computing* 24(2):202–209, 2012.
    doi:10.1287/ijoc.1110.0450.
    RLT3 bounds solve or verify Nugent instances up to n = 24 at the root. Memory
    becomes the limit above n ≈ 27. This is the successor to the Hahn–Grant (RLT1)
    family that `ap` tried and dropped (#60). Its level-2 predecessor is Adams,
    Guignard, Hahn & Hightower, *EJOR* 180:983–996, 2007,
    doi:10.1016/j.ejor.2006.03.051. RLT2 and RLT3 are much stronger but heavier.
    Given that RLT1 did not pay off at n ≤ 17, they are unlikely to pay off at `ap`'s
    target sizes.

20. **E. de Klerk & R. Sotirov.** "Exploiting group symmetry in semidefinite programming
    relaxations of the quadratic assignment problem." *Mathematical Programming*
    122(2):225–246, 2010. doi:10.1007/s10107-008-0246-5.
    Uses symmetry in the data to make SDP bounds tractable, giving the best known bounds on several
    QAPLIB instances (esc*).

21. **D.E. Oliveira, H. Wolkowicz & Y. Xu.** "ADMM for the SDP relaxation of the QAP."
    *Mathematical Programming Computation* 10:631–658, 2018.
    doi:10.1007/s12532-018-0148-3.
    Solves the strong SDP/DNN relaxation by ADMM rather than an interior-point method.
    This is the technique the current exact solvers (items 23–26) all build on. It
    is the only SDP route plausible in standard-library Go. It needs a dense symmetric
    eigendecomposition per iteration on matrices of order about n², roughly 225–400
    at n = 15–20.

22. **S. Kim, M. Kojima & K.-C. Toh.** "A Lagrangian–DNN relaxation: a fast method for
    computing tight lower bounds for a class of quadratic optimization problems."
    *Mathematical Programming* 156:161–187, 2016. doi:10.1007/s10107-015-0874-5.
    The Lagrangian-DNN bound used by Fujii et al.'s solver (item 23).

### 5c. Exact methods and newly solved QAPLIB instances

23. **K. Fujii, N. Ito, S. Kim, M. Kojima, Y. Shinano & K.-C. Toh.** "Solving
    challenging large scale QAPs." arXiv:2101.09629 (ZIB-Report 21-02), 2021.
    Parallel branch-and-bound on the UG framework with Lagrangian-DNN bounds and Newton
    bracketing. It **solved tai30a and sko42 for the first time**. A search snippet
    (not confirmed against the full text) also says tai35b and tai40b were solved.
    Large clusters were needed.

24. **M. Fischetti, M. Monaci & D. Salvagnin.** "Three ideas for the quadratic
    assignment problem." *Operations Research* 60(4):954–964, 2012.
    doi:10.1287/opre.1120.1073.
    Symmetry handling, decomposition (facility-flow splitting) and a MILP model. It
    solved all hard esc instances (esc32c/d/h, esc64a, esc128) and tai64c on a single
    PC, in seconds to hours. The esc/tai64c instances are sparse and structured. The
    lesson for `ap` is that **structure (symmetry, sparse flow) matters more than bound
    strength on such instances**, and the symmetry idea needs no LP solver.

25. **A. Nyberg & T. Westerlund.** "A new exact discrete linear reformulation of the
    quadratic assignment problem." *European Journal of Operational Research*
    220(2):314–319, 2012. doi:10.1016/j.ejor.2012.02.010.
    A MILP reformulation that solved esc32a/c/d, esc64a and finally esc32b, according
    to the QAPLIB "What's New" page fetched for this review. It needs a MILP solver,
    so it is not usable in `ap` beyond the idea.

26. **D. Hou, T.P.D. Nguyen & K.-C. Toh.** "QUADS: An SDP-based branch-and-bound solver
    for the quadratic assignment problem." arXiv:2611.37131, Nov 2026 (v2 Dec 2026).
    *Preprint.* DNN bounds by warm-started ADMM, with early pruning using bounds that
    are valid at every iterate, dual fixing and aggregated RLT cuts. It solves five
    QAPLIB instances with 25 ≤ n ≤ 32 in under two minutes each on a single core, while
    Gurobi and toulbar2 solve none in an hour. With 16 cores and 2 GPUs it solves
    nug30 in about 1 minute and tai40b in under 5 minutes. **It is the clearest sign that
    the state of the art for exact QAP is now ADMM-based DNN, not GL/RLT.**

27. **N.W. Brixius & J.-P. Goux.** "Solving large quadratic assignment problems with
    extended doubly nonnegative bounds." arXiv:2612.09816, Dec 2026. *Preprint.*
    Companion: **N.W. Brixius**, "An extended doubly nonnegative bound for the quadratic
    assignment problem," arXiv:2612.09820, Dec 2026.
    The `cognac` solver: a three-stage node bound (QPB → DNN → DNN+ with cuts) plus
    fault-tolerant cloud execution. It solves nug30 in 82.8 s on a laptop and
    proves optimality for **four previously unsolved QAPLIB problems: tho40, wil50, tai50b
    and tai60b** (abstract, checked). Brixius and Goux were two of the four authors of
    the 2000 nug30 proof (Anstreicher, Brixius, Goux & Linderoth). It uses parent-to-child
    warm starts; a figure of 3.7–5.3× fewer ADMM iterations is not in the abstract and
    is **UNVERIFIED**.

28. **K. Fujii, S. Kim, M. Kojima, H.D. Mittelmann & Y. Shinano.** "An exceptionally
    difficult binary quadratic optimization problem with symmetry: a challenge for
    the largest unsolved QAP instance Tai256c." *Optimization Letters* 19:1075–1097,
    2025 (online 2024). doi:10.1007/s11590-024-02157-2.
    Tai256c status: gap narrowed from 1.48% to 1.25%. This is the current frontier for
    that instance.

### 5d. Metaheuristics that compete with or beat robust tabu search

29. **U. Benlic & J.-K. Hao.** "Breakout local search for the quadratic assignment
    problem." *Applied Mathematics and Computation* 219(9):4800–4815, 2013.
    doi:10.1016/j.amc.2012.10.106.
    BLS is an iterated local search in which the descent is steepest-descent and the
    perturbation is adaptive (directed with tabu, or random). The search snippet says it
    attains best-known results on all but two QAPLIB instances. Source code is
    published on the authors' site. Structurally, it is a small extension of what
    `qap` already has: a fast Δ-matrix 2-swap descent with a perturbation loop.

30. **U. Benlic & J.-K. Hao.** "Memetic search for the quadratic assignment problem."
    *Expert Systems with Applications* 42(1):584–595, 2015.
    doi:10.1016/j.eswa.2014.08.011.
    BMA puts BLS inside a population with uniform crossover, fitness-based pool
    updating and adaptive mutation. According to the HAL abstract (search snippet), it
    reaches the best-known result on 133 of 135 QAPLIB instances. It is often used as
    the benchmark to beat for QAP heuristics.

31. **A. Misevičius.** "An implementation of the iterated tabu search algorithm for the
    quadratic assignment problem." *OR Spectrum* 34:665–690, 2012 (online 2011).
    doi:10.1007/s00291-011-0274-z.
    Iterated tabu search (ITS): perturb, then run a short robust tabu search. From the
    author who set most of the current tai*a best-known solutions, according to the
    QAPLIB news page (2002–2007). It is the smallest step up from `qap`'s current RoTS
    plus multi-start.

32. **Z. Drezner.** "Extensive experiments with hybrid genetic algorithms for the
    solution of the quadratic assignment problem." *Computers & Operations Research*
    35(3):717–736, 2008. doi:10.1016/j.cor.2006.05.004.
    The hybrid GA with a tabu-search improver ("concentric tabu"). Another strong
    population-based baseline.

33. **Y. Zhou, J.-K. Hao & B. Duval.** "Frequent pattern-based search: A case study on
    the quadratic assignment problem." *IEEE Transactions on Systems, Man, and
    Cybernetics: Systems* 52(3):1503–1515, 2022. doi:10.1109/TSMC.2020.3027860
    (arXiv:1708.05214).
    Builds starting solutions from patterns mined in elite solutions. The authors
    claim it is competitive with the state of the art on the 21 hardest instances;
    the arXiv abstract names no baseline.

Older but important for context: T. Stützle, "Iterated local search for the quadratic
assignment problem," *EJOR* 174:1519–1539, 2006, doi:10.1016/j.ejor.2005.01.066.

### 5e. QAPLIB status

- The Lehigh QAPLIB page (coral.ise.lehigh.edu, fetched) was last updated
  **20 April 2012**. Its newest "What's New" entry is from July 2011 (tai30b solved by
  parallel RLT B&B). It still lists tai30a and sko42 as open, although they were
  solved in 2021 (item 23).
- A Polytechnique Montréal mirror (qaplib.mgi.polymtl.ca) exists. Its newest entries
  reportedly date from 2018 (esc32b solved; an NDQCR bound for tai256c). **UNVERIFIED**:
  seen only in a search snippet, because the host did not resolve when fetched.
- **Implication:** no single source of truth exists. Since 2011, newly solved instances
  are tai30a and sko42 (2021, preprint), tai35b and tai40b (2021, from a snippet),
  and tho40, wil50, tai50b and tai60b (Dec 2026 preprint). `bench/` should record a
  per-instance source for each "optimal" or "best-known" value rather than rely on
  QAPLIB's tables.
- **New instance sets:** no widely used QAPLIB successor turned up. The newer
  benchmark activity stays on the hard QAPLIB subsets (tai*a, tai*b, sko, tho, wil) and
  tai256c.

---

## 6. Multi-index (axial and planar 3-index) assignment

34. **A.R. Kammerdiner.** "Multidimensional assignment problem." In *Encyclopedia of
    Optimization*, 2nd ed., Springer, 2009, pp. 2396–2402.
    doi:10.1007/978-0-387-74759-0_411. A 2025 living-reference update exists:
    doi:10.1007/978-3-030-54621-2_411-1.
    A short survey entry. BDM Ch. 10 is still the main survey. Spieksma (2000) is
    older than BDM.

35. **D. Karapetyan & G. Gutin.** "Local search heuristics for the multidimensional
    assignment problem." *Journal of Heuristics* 17(3):201–249, 2011.
    doi:10.1007/s10732-010-9133-3 (arXiv:0806.3258).
    An experimental comparison of MAP local searches (2-opt, v-opt, dimensionwise
    variations). It shows that combining two neighbourhoods can dominate both, and it
    classifies the existing **instance families and proposes new ones**. These are
    the obvious benchmark set for an axial-3AP package. Its sequel is Karapetyan &
    Gutin, *Evolutionary Computation* 19(3):345–371, 2011,
    doi:10.1162/EVCO_a_00026 (a memetic MAP algorithm).

36. **J.L. Walteros, C. Vogiatzis, E.L. Pasiliao & P.M. Pardalos.** "Integer programming
    models for the multidimensional assignment problem with star costs." *European
    Journal of Operational Research* 235(3):553–568, 2014.
    doi:10.1016/j.ejor.2013.10.048.
    MAP with star (decomposable) costs from multi-target tracking: the
    application-driven variant. It needs a MIP solver for its exact parts.

37. **M. Mehbali.** "Solution approaches to the three-index assignment problem."
    *RAIRO – Operations Research* 59(2):1035–1065, 2025. doi:10.1051/ro/2024140.
    A recent axial 3IAP paper. It introduces a polynomial greedy-style heuristic (GSP)
    and studies cost-matrix configurations and tie-breaking. It is a modest
    contribution, but it confirms that heuristics are still the main recent work on
    axial 3IAP.

---

## 7. Machine learning (short note)

- **G. Peyré & M. Cuturi.** "Computational optimal transport." *Foundations and Trends
  in Machine Learning* 11(5–6):355–607, 2019. doi:10.1561/2200000073.
  The standard survey of entropic OT and Sinkhorn iterations. These give a
  differentiable, approximate LSAP with floating-point costs, so they are outside
  `ap`'s integer-exact scope.
- **G. Mena, D. Belanger, S. Linderman & J. Snoek.** "Learning latent permutations with
  Gumbel-Sinkhorn networks." ICLR 2018 (arXiv:1802.08665). Relaxes permutations for
  end-to-end learning.
- **R. Wang, J. Yan & X. Yang.** "Neural graph matching network: Learning Lawler's
  quadratic assignment problem with extension to hypergraph and multiple-graph
  matching." *IEEE TPAMI*, 2021 (early access). doi:10.1109/TPAMI.2021.3078053.
  Learned QAP for graph matching.
- For `ap`: none of this beats exact or metaheuristic solvers on QAPLIB-style
  benchmarks, and it would break the "integer costs, standard library" rules. The only
  possible link is as a downstream consumer: ML pipelines often need a fast exact
  rectangular LSAP (SciPy's role), which points back to Crouse 2016.

---

## Implications for `ap` (ranked by expected value)

The repo's rule applies to everything below: implement, benchmark against the
current solver and `internal/bruteforce`, and keep only what wins.

1. **Rectangular LSAP in `lsap`, then in `klsap` (roadmap item; strongest literature
   support).** Crouse 2016 (item 3) is the reference design and SciPy's algorithm.
   Bijsterbosch & Volgenant (4) and Siv et al. (5) both show native rectangular beats
   padding to square, by modest but consistent margins. Benchmark against the padded
   square solve that `lsap` can already do. Low risk: it is the same JV
   shortest-augmenting-path core `lsap` already has.

2. **k-cardinality LSAP almost for free.** Rosenmann (14) points out that successive
   shortest paths already give the optimum for every k in O(n³). With rectangular
   support done, k-cardinality is either "stop after k augmentations from a cold
   start" or the Bijsterbosch–Volgenant transformation. This closes a second roadmap
   item at little cost. Test against `internal/bruteforce` for every k.

3. **A stronger `qap` heuristic: try ITS, then BLS, then BMA, in that order.**
   `bench/RESULTS.md` shows `qap.Search` 0.6–1.3% above best known on tai40a, tai60a,
   tai80b and tai100a, which is where RoTS is known to be weakest. Misevičius ITS (31)
   is the smallest change: RoTS plus perturbation. BLS (29) and BMA (30) are the
   published state-of-the-art baselines, and their reference code lets results be checked. Use the
   same time budget and seeds as the current multi-start, and report average gap. Keep
   the new search only if it beats the current one on tai*a at equal wall time.

4. **Cheap `mcm` wins: initialization heuristic, then push-relabel as a challenger.**
   Langguth et al. (10) show that initialization (Karp–Sipser-type) dominates matching
   runtime in practice. Duff–Kaya–Uçar (8) and Kaya et al. (9) give the tuned
   alternatives (PFP, push-relabel), which are competitive with Hopcroft–Karp but not
   clearly better. Expect the initialization heuristic to pay off and push-relabel probably not.
   A parallel tree-grafting MCM (11) is an option if concurrency is wanted.

5. **Housekeeping: citations and QAPLIB status (cheap, removes errors).**
   (a) Cite Pedersen, Nielsen & Andersen 2008 (C&OR) and its 2010 erratum in `klsap`
   alongside the 2005 report. (b) Record per-instance provenance for optimal and
   best-known values in `bench/`. Lehigh's QAPLIB has not been updated since 2012 and
   still lists tai30a and sko42 as open. (c) Small `klsap` tweaks from Motro & Ghosh
   (17): a queue bounded at k and early termination of subproblem solves above the
   current k-th cost, when k is known up front.

6. **`qap` exact bound: if anything, ADMM-based DNN, not RLT.** The literature since
   2016 (items 21–23, 26–27) agrees that DNN bounds solved by ADMM, with warm starts
   between parent and child and iterate-valid bounds for early pruning, are the
   frontier. RLT2/RLT3 (19) is the same family that already failed as Hahn–Grant. A
   DNN/ADMM bound needs a standard-library symmetric eigensolver (Jacobi or
   tridiagonal QR, roughly 200 lines) on matrices of order about n². It could push `Assign` from
   n ≈ 15–17 to n ≈ 20–25, but the per-node cost is high. Treat it as a spike with a
   go/no-go benchmark on tai17a–tai25a, nug20–nug25 and had/rou. Separately,
   Fischetti et al.'s symmetry handling (24) is solver-independent and may help on
   esc-type structured instances cheaply.

7. **Lexicographic bottleneck (`lbap` extension).** The literature is thin but
   enough: Burkard & Rendl 1991 (in BDM) for the exact method, and Khoo et al. 2022 (12)
   for a cubic sequential variant with exactness conditions. Balanced assignment and
   semi-assignment have no notable work since 2008. Implement them from BDM if users
   ask, and make semi-assignment a thin column-replication wrapper over `lsap` unless
   benchmarks say otherwise.

8. **Axial 3-index assignment (lowest).** It is NP-hard, and recent work is mostly
   heuristic (35, 37). The best concrete asset is Karapetyan & Gutin's instance
   families and their dominating local-search combinations (35). Only worth starting
   if there is user demand; it would be a new package (`ap3`/`axap` naming to be
   defined) with a heuristic plus a small-n exact B&B for testing against brute force.

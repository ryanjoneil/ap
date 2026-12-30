// Package lsap solves linear sum assignment problems. These take the form:
//
//	min   ∑_i,j c_ij * x_ij
//	s.t.  ∑_i   x_ij = 1      ∀ j
//	      ∑_j   x_ij = 1      ∀ i
//	            x_ij ∈ {0,1}  ∀ i,j
//
// x is an n-by-n matrix of binary variables representing edges in a bipartite
// graph, while c is the cost matrix for those edges. The constraints specify
// that each row (u ∈ U) is assigned to one column (v ∈ V) and vice versa.
//
// Both solvers also solve the rectangular problem, where c is n×m with
// n ≠ m (book §5.4.4): they assign every element of the smaller side, so that
// the constraints of the larger side become ∑ x ≤ 1. Their dual prices are
// then at most 0, and 0 on every unassigned element. Assign is for square
// problems; Match reports the pairs of any problem. Both solvers also solve
// the k-cardinality problem (book §5.4.2), which asks for exactly
// k < min(n, m) pairs: see [LSAP.SetCardinality].
//
// There are two solvers. [New] builds a dense solver from a complete n×m cost
// matrix, and [NewSparse] and [NewSparseRect] build a sparse solver from a
// list of edges, where a missing edge is forbidden. Both support Fix, which
// forbids or requires an edge, incremental re-solve and Copy, and both report
// dual prices and reduced costs. Reset loads a new cost matrix into a solver,
// reusing its memory.
//
// The dense solver is a port of the Fortran code APC for the dense AP given
// in:
//
//	Giorgio Carpaneto, Silvano Martello, and Paolo Toth.
//	"Algorithms and codes for the assignment problem."
//	In B. Simeone, P. Toth, G. Gallo, F. Maffioli, and S. Pallottino,
//	editors, "Fortran Codes for Network Optimization."
//	Annals of Operations Research 13 (1988): 193-223. Baltzer, Basel.
//
// APC implements Lawler's O(n³) version of the Hungarian algorithm, initialized
// with three edge preprocessing. Both are described in:
//
//	Rainer Burkard, Mauro Dell'Amico, and Silvano Martello.
//	"Assignment Problems - Revised Reprint."
//	Society for Industrial and Applied Mathematics (2012).
//
// See §4.2.2 (Algorithm 4.4, Augment, and Algorithm 4.5, Hungarian_3) for the
// solve, §4.4.4 (Algorithm 4.11, Three_edge_preprocessing) for the
// initialization, and §4.9 for APC. The book's bibliography lists the
// Carpaneto, Martello, and Toth paper as reference [169]. Unlike APC, the
// dense solver is initialized like the sparse one, below: with Jonker and
// Volgenant's preprocessing, then the second phase of Algorithm 4.11, and
// Algorithm 4.11 alone where that would overflow.
//
// The sparse solver is the shortest path implementation of the Hungarian
// algorithm in §4.4 of the same book (§4.4.2, Algorithm 4.9, Procedure
// Shortest_path(k), and Algorithm 4.10, Hungarian_SP), using a binary heap
// for the Dijkstra search over the adjacency lists of labelled rows. It is
// initialized with the preprocessing of
//
//	Roy Jonker and Anton Volgenant.
//	"A shortest augmenting path algorithm for dense and sparse linear
//	assignment problems."
//	Computing 38 (1987): 325-340.
//
// listed in the book's bibliography as reference [408], as the book gives it
// in §4.4.4: column reduction, Algorithm 4.12 (Reduction_transfer) and
// Algorithm 4.13 (Augmenting_row_reduction), restricted to existing edges,
// and then the second phase of Algorithm 4.11 (Three_edge_preprocessing) for
// the rows still unassigned. Where that would overflow, it falls back to the
// column-first variant of Basic_preprocessing (§4.1.2, Algorithm 4.1). The book's §4.4.4 and §4.9.1
// describe the related sparse code LAPJVsp of the same paper, which the
// sparse solver otherwise doesn't follow.
//
// For a rectangular problem, neither solver adds the dummy rows of zeros with
// which book §5.4.4 makes the problem square. Their rows are the smaller side,
// transposing the problem if needed, and Lawler's algorithm, or Hungarian_SP,
// runs on the problem as it is, keeping the price of every unassigned column
// at 0 and every other at most 0, so that the search may end at any of them.
// The sparse solver allows a column with no edges. This is the design of
// Volgenant's rectangular version of Jonker and Volgenant's LAPJV, RJV, which
// book §5.4.4 surveys,
//
//	A.T. Volgenant.
//	"Linear and semi-assignment problems: A core oriented approach."
//	Computers & Operations Research 23 (1996): 917-932.
//
// reference [677] in the book's bibliography, as Bijsterbosch and Volgenant
// describe it in §2 of
//
//	J. Bijsterbosch and A.T. Volgenant.
//	"Solving the rectangular assignment problem and applications."
//	Annals of Operations Research 181 (2010): 443-462.
//
// reference [99]: no column reduction, which would give unassigned columns
// other prices, and Algorithm 4.13 (Augmenting_row_reduction) from v = 0.
// Both solvers start from the row reduction of Basic_preprocessing (§4.1.2,
// Algorithm 4.1), then one pass of Algorithm 4.13, and both re-solve from
// scratch after a Fix that leaves a column unassigned at a price other than
// 0.
//
// For the k-cardinality problem, both solvers use Volgenant's transformation
// into a rectangular LSAP, from §2 of
//
//	A.T. Volgenant.
//	"Solving the k-cardinality assignment problem by transformation."
//	European Journal of Operational Research 157 (2004): 322-331.
//
// reference [679] in the book's bibliography, which book §5.4.2 cites: the
// smaller side, s = min(n, m), stays the rows, all of them assigned, and
// s − k dummy columns are joined to every row at a cost δ below every real
// cost, which forces exactly k real pairs. As [679] §2 suggests, the dummies
// are one column of capacity s − k, which makes it a semi-assignment problem
// (book §5.4.3; Kennington and Wang, reference [432], adapted Jonker and
// Volgenant's algorithm to that problem). Both solvers start it as Bijsterbosch and
// Volgenant [99] do in §3: the s − k rows with the largest row minima go to
// the dummies, and the other k start from their row minima, followed by one
// pass of Algorithm 4.13 over those k rows.
//
// See also, on implementing rectangular assignment algorithms,
//
//	David F. Crouse.
//	"On implementing 2D rectangular assignment algorithms."
//	IEEE Transactions on Aerospace and Electronic Systems 52(4) (2016):
//	1679-1696. doi:10.1109/TAES.2016.140952.
package lsap

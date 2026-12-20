// Package qap solves the quadratic assignment problem (QAP) in
// Koopmans-Beckmann form: given n×n matrices A, B and C, find a permutation φ
// that minimizes
//
//	∑_i ∑_k a_ik * b_φ(i)φ(k) + ∑_i c_iφ(i)
//
// For example, a_ik may be the flow from facility i to facility k, b_jl the
// distance from location j to location l, and c_ij the cost of placing facility
// i at location j.
//
// The problem is NP-hard, and hard in practice, so there are two methods. Search
// is a heuristic that finds good solutions, also for large n, but can't tell how
// good they are. Assign searches for a proven optimum by branch-and-bound, whose
// run time grows exponentially with n. Problems of size 15 may take seconds, and
// much larger ones years, so Assign takes a context that can stop it. The solver
// then still has the best solution found and a lower bound on the optimal cost.
//
// The problem and the methods are described in:
//
//	Rainer Burkard, Mauro Dell'Amico, and Silvano Martello.
//	"Assignment Problems - Revised Reprint."
//	Society for Industrial and Applied Mathematics (2012).
//
// See §7.1.1 (equation 7.1) for the problem, §7.5.1 (equation 7.67) for the
// Gilmore-Lawler bound, §8.1.2 for branch-and-bound, and §8.2.3 (equations 8.3
// and 8.4) and §8.2.5 for tabu search. The numbers in brackets below are those of
// the book's bibliography.
//
// The problem is from:
//
//	[444] T.C. Koopmans and M.J. Beckmann.
//	"Assignment problems and the location of economic activities."
//	Econometrica 25 (1957): 53-76.
//
// The book attributes the lower bound, and branching on single assignments, to:
//
//	[323] P.C. Gilmore.
//	"Optimal and suboptimal algorithms for the quadratic assignment problem."
//	SIAM Journal on Applied Mathematics 10 (1962): 305-313.
//
//	[466] E.L. Lawler.
//	"The quadratic assignment problem."
//	Management Science 9 (1963): 586-599.
//
// and the choice between branching on a row and on a column to:
//
//	[504] T. Mautor and C. Roucairol.
//	"A new exact algorithm for the solution of quadratic assignment problems."
//	Discrete Applied Mathematics 55 (1994): 281-293.
//
// Search is the robust tabu search of:
//
//	[661] E.D. Taillard.
//	"Robust taboo search for the quadratic assignment problem."
//	Parallel Computing 17 (1991): 443-455.
//
// The implementation was first written from the book and two papers that
// restate the method, and later checked against Taillard's paper. The first
// restatement gives the rules for choosing a move, and the second the
// parameters:
//
//	Gerald Paul.
//	"An efficient implementation of the robust tabu search heuristic for sparse
//	quadratic assignment problems."
//	arXiv:1009.4880 (2010).
//
//	Gerald Paul.
//	"Comparative performance of tabu search and simulated annealing heuristics
//	for the quadratic assignment problem."
//	arXiv:1010.0157 (2010).
//
// The book attributes evaluating all swaps in O(n²) time to:
//
//	[300] A.M. Frieze, J. Yadegar, S. El-Horbaty, and D. Parkinson.
//	"Algorithms for assignment problems on an array processor."
//	Parallel Computing 11 (1989): 151-162.
//
// Each bound is the solution of a linear assignment problem, found by package
// lsap. See its documentation for its sources.
package qap

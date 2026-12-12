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
// The problem is NP-hard, and hard in practice. Assign searches for a proven
// optimum by branch-and-bound, whose run time grows exponentially with n.
// Problems of size 15 may take seconds, and problems a little larger may take
// years, so Assign takes a context that can stop it. The solver then still has
// the best solution found and a lower bound on the optimal cost.
//
// The problem and the method are described in:
//
//	Rainer Burkard, Mauro Dell'Amico, and Silvano Martello.
//	"Assignment Problems - Revised Reprint."
//	Society for Industrial and Applied Mathematics (2012).
//
// See §7.1.1 (equation 7.1) for the problem, §7.5.1 (equation 7.67) for the
// Gilmore-Lawler bound, and §8.1.2 for branch-and-bound. The numbers in
// brackets below are those of the book's bibliography.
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
// Each bound is the solution of a linear assignment problem, found by package
// lsap. See its documentation for its sources.
package qap

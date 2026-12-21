// Package klsap ranks the k best assignments of a linear sum assignment
// problem (k-best LSAP, hence klsap). Given the LSAP
//
//	min   ∑_i,j c_ij * x_ij
//	s.t.  ∑_i   x_ij = 1      ∀ j
//	      ∑_j   x_ij = 1      ∀ i
//	            x_ij ∈ {0,1}  ∀ i,j
//
// and a count k, it finds k distinct assignments M_1, M_2, ..., M_k with
// z(M_1) ≤ z(M_2) ≤ ... ≤ z(M_k), where z(M) is the cost of M, such that
// every other assignment M has z(M) ≥ z(M_k). If the problem has fewer than
// k assignments, it ranks all of them.
//
// [New] builds a ranking from a complete n×n cost matrix, and [NewSparse]
// from a list of edges, where a missing edge is forbidden. Each call to Next
// returns the next assignment in nondecreasing order of cost.
//
// The ranking is Murty's method, from:
//
//	Katta G. Murty.
//	"An algorithm for ranking all the assignments in order of increasing
//	cost."
//	Operations Research 16(3) (1968): 682-687.
//
// It is described in:
//
//	Rainer Burkard, Mauro Dell'Amico, and Silvano Martello.
//	"Assignment Problems - Revised Reprint."
//	Society for Industrial and Applied Mathematics (2012).
//
// See §5.4.1 (Algorithm 5.1, Murty). The book's bibliography lists Murty's
// paper as reference [528].
//
// Each subproblem is solved with package lsap, incrementally from its
// parent's optimal assignment and dual prices, by a single shortest-path
// augmentation. Book §5.4.1 attributes this reoptimization to:
//
//	C.R. Pedersen, L.R. Nielsen, and K.A. Andersen.
//	"A note on ranking assignments using reoptimization."
//	Technical Report 2005/2, Department of Mathematical Sciences,
//	University of Aarhus (2005).
//
// listed in the book's bibliography as reference [565]. Its journal version
// and an erratum, whose content hasn't been checked here, are:
//
//	Christian Roed Pedersen, Lars Relund Nielsen, and Kim Allan Andersen.
//	"An algorithm for ranking assignments using reoptimization."
//	Computers & Operations Research 35 (2008): 3714-3726.
//
//	Christian Roed Pedersen, Lars Relund Nielsen, and Kim Allan Andersen.
//	"Erratum to 'An algorithm for ranking assignments using
//	reoptimization'."
//	Computers & Operations Research 37 (2010): 426-427.
//
// See the lsap documentation for the sources of its dense and sparse solvers.
package klsap

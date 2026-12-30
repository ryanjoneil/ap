package ap

// DualPrices are dual prices for the assignment constraints corresponding to
// the U and V sets, respectively. W is the price of the cardinality
// constraint: 0 unless fewer than min(n, m) pairs are asked for.
type DualPrices[T Integer] struct {
	U []T `json:"u"`
	V []T `json:"v"`
	W T   `json:"w,omitzero"`
}

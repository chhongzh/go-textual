package css

import (
	"math/big"

	txcssscalar "github.com/chhongzh/go-textual/css/scalar"
)

// layout_resolve.go is a faithful Go port of textual/_layout_resolve.py.

// LayoutEdge is any object that defines an edge (such as a Layout) in
// Python's EdgeProtocol.
type LayoutEdge struct {
	// Size is the size of the edge in cells, or nil for no fixed size.
	Size *int
	// Fraction is the portion of flexible space to use if Size is nil.
	Fraction int
	// MinSize is the minimum size for the edge, in cells.
	MinSize int
}

// NewLayoutEdge creates a LayoutEdge (Python's Edge(size, fraction, min_size)
// NamedTuple with defaults fraction=1 and min_size=1).
func NewLayoutEdge(size *int, fraction int, minSize int) LayoutEdge {
	return LayoutEdge{Size: size, Fraction: fraction, MinSize: minSize}
}

// edgeFraction returns edge's fraction, defaulting to 1 when unset (Python's
// `edge.fraction or 1`).
func edgeFraction(edge LayoutEdge) int {
	if edge.Fraction == 0 {
		return 1
	}
	return edge.Fraction
}

// LayoutResolve divides total space to satisfy size, fraction, and minSize
// constraints (Python's layout_resolve).
//
// The returned list of integers should add up to total in most cases, unless
// it is impossible to satisfy all the constraints. For instance, if there are
// two edges with a minimum size of 20 each and total is 30 then the returned
// list will be greater than total.
func LayoutResolve(total int, edges []LayoutEdge) []int {
	// Size of edge or nil for yet to be determined. As in Python, a fixed size
	// of 0 is treated as no fixed size (edge.size or None).
	sizes := make([]*int, len(edges))
	hasFlexible := false
	for index, edge := range edges {
		if edge.Size != nil && *edge.Size != 0 {
			size := *edge.Size
			sizes[index] = &size
		} else {
			hasFlexible = true
		}
	}

	if !hasFlexible {
		// No flexible edges.
		result := make([]int, len(edges))
		for index, size := range sizes {
			result[index] = *size
		}
		return result
	}

	type flexibleEdge struct {
		index int
		edge  LayoutEdge
	}

	// Get flexible edges and index to map these back on to sizes list.
	flexible := make([]flexibleEdge, 0)
	remaining := total
	for index, edge := range edges {
		if sizes[index] == nil {
			flexible = append(flexible, flexibleEdge{index: index, edge: edge})
		} else {
			remaining -= *sizes[index]
		}
	}

	if remaining <= 0 {
		// No room for flexible edges.
		result := make([]int, len(edges))
		for index, edge := range edges {
			if sizes[index] == nil {
				minimum := edge.MinSize
				if minimum == 0 {
					minimum = 1
				}
				result[index] = minimum
			} else {
				result[index] = *sizes[index]
			}
		}
		return result
	}

	// Get the total fraction value for all flexible edges.
	totalFlexible := 0
	for _, item := range flexible {
		totalFlexible += edgeFraction(item.edge)
	}

	for len(flexible) > 0 {
		// Calculate number of characters in a ratio portion.
		portion := big.NewRat(int64(remaining), int64(totalFlexible))

		// If any edges will be less than their minimum, replace size with the
		// minimum.
		removed := false
		for flexibleIndex, item := range flexible {
			fraction := big.NewRat(int64(item.edge.Fraction), 1)
			scaled := new(big.Rat).Mul(portion, fraction)
			minimum := big.NewRat(int64(item.edge.MinSize), 1)
			if scaled.Cmp(minimum) < 0 {
				// This flexible edge will be smaller than its minimum size.
				// We need to fix the size and redistribute the outstanding
				// space.
				size := item.edge.MinSize
				sizes[item.index] = &size
				remaining -= item.edge.MinSize
				totalFlexible -= edgeFraction(item.edge)
				flexible = append(flexible[:flexibleIndex], flexible[flexibleIndex+1:]...)
				// New fixed size will invalidate calculations, so we need to
				// repeat the process.
				removed = true
				break
			}
		}
		if removed {
			continue
		}

		// Distribute flexible space and compensate for rounding error. Since
		// edge sizes can only be integers we need to add the remainder to the
		// following line.
		remainder := new(big.Rat)
		for _, item := range flexible {
			fraction := big.NewRat(int64(item.edge.Fraction), 1)
			value := new(big.Rat).Mul(portion, fraction)
			value.Add(value, remainder)
			quotient := RatFloorBigInt(value)
			nextRemainder := new(big.Rat).Sub(value, new(big.Rat).SetInt(quotient))
			size := txcssscalar.ScalarBigIntToInt(quotient)
			sizes[item.index] = &size
			remainder = nextRemainder
		}
		break
	}

	// Sizes now contains integers only.
	result := make([]int, len(edges))
	for index, size := range sizes {
		if size != nil {
			result[index] = *size
		}
	}
	return result
}

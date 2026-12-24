package textual

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// extrema.go is a faithful Go port of textual/_extrema.py.
//
// Python uses fractions.Fraction for the extrema; Go uses *big.Rat (the same
// exact rational type used by css_scalar.go).

import (
	"math/big"
)

// Extrema specifies minimum and maximum dimensions (Python's Extrema
// NamedTuple). A nil field means no constraint.
type Extrema struct {
	MinWidth  *big.Rat
	MaxWidth  *big.Rat
	MinHeight *big.Rat
	MaxHeight *big.Rat
}

// NewExtrema creates an Extrema from optional rational bounds.
func NewExtrema(minWidth, maxWidth, minHeight, maxHeight *big.Rat) Extrema {
	return Extrema{
		MinWidth:  minWidth,
		MaxWidth:  maxWidth,
		MinHeight: minHeight,
		MaxHeight: maxHeight,
	}
}

// ratClone returns a copy of a rational number (nil stays nil).
func ratClone(value *big.Rat) *big.Rat {
	if value == nil {
		return nil
	}
	return new(big.Rat).Set(value)
}

// ApplyWidth applies width extrema to width (Python's Extrema.apply_width).
//
// The result is clamped between the minimum and maximum widths. The input is
// not modified; a new rational is returned.
func (e Extrema) ApplyWidth(width *big.Rat) *big.Rat {
	result := ratClone(width)
	if result == nil {
		result = new(big.Rat)
	}
	if e.MinWidth != nil && result.Cmp(e.MinWidth) < 0 {
		result = ratClone(e.MinWidth)
	}
	if e.MaxWidth != nil && result.Cmp(e.MaxWidth) > 0 {
		result = ratClone(e.MaxWidth)
	}
	return result
}

// ApplyHeight applies height extrema to height (Python's
// Extrema.apply_height). The input is not modified; a new rational is
// returned.
func (e Extrema) ApplyHeight(height *big.Rat) *big.Rat {
	result := ratClone(height)
	if result == nil {
		result = new(big.Rat)
	}
	if e.MinHeight != nil && result.Cmp(e.MinHeight) < 0 {
		result = ratClone(e.MinHeight)
	}
	if e.MaxHeight != nil && result.Cmp(e.MaxHeight) > 0 {
		result = ratClone(e.MaxHeight)
	}
	return result
}

// ApplyDimensions applies extrema to integer dimensions (Python's
// Extrema.apply_dimensions).
//
// As in Python's int(Fraction), the rational result is truncated toward zero.
func (e Extrema) ApplyDimensions(width, height int) txgeom.Size {
	widthRat := e.ApplyWidth(big.NewRat(int64(width), 1))
	heightRat := e.ApplyHeight(big.NewRat(int64(height), 1))
	return txgeom.Size{
		Width:  ratTruncInt(widthRat),
		Height: ratTruncInt(heightRat),
	}
}

// ratTruncInt converts a rational to an int, truncating toward zero (Python's
// int(Fraction)).
func ratTruncInt(value *big.Rat) int {
	if value == nil {
		return 0
	}
	quotient := new(big.Int).Quo(value.Num(), value.Denom())
	return txcssscalar.ScalarBigIntToInt(quotient)
}

package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// box_model.go is a faithful Go port of textual/box_model.py.
//
// Python stores Fraction values in BoxModel; Go uses *big.Rat, the exact
// rational type used throughout this port (see css_scalar.go). Use Equal to
// compare box models by value.

import (
	"fmt"
	"math/big"
)

// BoxModel is the result of get_box_model (Python's BoxModel NamedTuple).
type BoxModel struct {
	// Width is the content + padding + border width.
	Width *big.Rat
	// Height is the content + padding + border height.
	Height *big.Rat
	// Margin is additional margin.
	Margin txgeom.Spacing
}

// NewBoxModel creates a BoxModel. The rational values are copied so later
// mutations of the arguments do not affect the box model.
func NewBoxModel(width, height *big.Rat, margin txgeom.Spacing) BoxModel {
	return BoxModel{
		Width:  ratClone(width),
		Height: ratClone(height),
		Margin: margin,
	}
}

// Equal reports whether two box models have equal width, height and margin
// (Python's NamedTuple equality).
func (b BoxModel) Equal(other BoxModel) bool {
	if !ratEqual(b.Width, other.Width) || !ratEqual(b.Height, other.Height) {
		return false
	}
	return b.Margin == other.Margin
}

// ratEqual compares two optional rationals by value.
func ratEqual(first, second *big.Rat) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return first.Cmp(second) == 0
}

// ratFractionString formats a rational like Python's repr(Fraction(n, d)).
func ratFractionString(value *big.Rat) string {
	if value == nil {
		return "None"
	}
	return fmt.Sprintf("Fraction(%s, %s)", value.Num().String(), value.Denom().String())
}

// String returns a representation similar to the Python NamedTuple repr.
func (b BoxModel) String() string {
	return fmt.Sprintf("BoxModel(width=%s, height=%s, margin=%s)",
		ratFractionString(b.Width), ratFractionString(b.Height), b.Margin.String())
}

// Repr is an alias for String.
func (b BoxModel) Repr() string { return b.String() }

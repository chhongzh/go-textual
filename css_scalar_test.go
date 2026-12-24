package textual

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"testing"
)

// scalarTestRat builds a *big.Rat from a numerator and denominator.
func scalarTestRat(num, den int64) *big.Rat { return big.NewRat(num, den) }

// scalarTestRatString formats a rational like Python's str(Fraction).
func scalarTestRatString(r *big.Rat) string {
	if r == nil {
		return "<nil>"
	}
	return r.RatString()
}

func scalarTestEqual(a, b Scalar) bool {
	if a.Unit != b.Unit || a.PercentUnit != b.PercentUnit {
		return false
	}
	if math.IsNaN(a.Value) || math.IsNaN(b.Value) {
		return math.IsNaN(a.Value) && math.IsNaN(b.Value)
	}
	return a.Value == b.Value
}

func TestParseScalar(t *testing.T) {
	tests := []struct {
		name        string
		token       string
		percentUnit []Unit
		want        Scalar
	}{
		{name: "cells int", token: "10", want: Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "cells float", token: "10.5", want: Scalar{Value: 10.5, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "cells negative", token: "-3.25", want: Scalar{Value: -3.25, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "negative zero", token: "-0", want: Scalar{Value: math.Copysign(0, -1), Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "zero", token: "0", want: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "trailing dot", token: "1.", want: Scalar{Value: 1, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "trailing dot two digits", token: "12.", want: Scalar{Value: 12, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "leading zeros", token: "007", want: Scalar{Value: 7, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "fraction", token: "10fr", want: Scalar{Value: 10, Unit: UnitFraction, PercentUnit: UnitWidth}},
		{name: "fraction float", token: "1.5fr", want: Scalar{Value: 1.5, Unit: UnitFraction, PercentUnit: UnitWidth}},
		{name: "percent", token: "50%", want: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitWidth}},
		{name: "percent negative", token: "-5.5%", want: Scalar{Value: -5.5, Unit: UnitPercent, PercentUnit: UnitWidth}},
		{name: "width", token: "10w", want: Scalar{Value: 10, Unit: UnitWidth, PercentUnit: UnitWidth}},
		{name: "height", token: "10h", want: Scalar{Value: 10, Unit: UnitHeight, PercentUnit: UnitWidth}},
		{name: "view width", token: "25vw", want: Scalar{Value: 25, Unit: UnitViewWidth, PercentUnit: UnitWidth}},
		{name: "view height", token: "25vh", want: Scalar{Value: 25, Unit: UnitViewHeight, PercentUnit: UnitWidth}},
		{name: "auto lower", token: "auto", want: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}},
		{name: "auto upper", token: "AUTO", want: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}},
		{name: "auto mixed", token: "Auto", want: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}},
		{name: "trailing newline cells", token: "12\n", want: Scalar{Value: 12, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "trailing newline fraction", token: "12fr\n", want: Scalar{Value: 12, Unit: UnitFraction, PercentUnit: UnitWidth}},
		{name: "dot then unit", token: "5.fr", want: Scalar{Value: 5, Unit: UnitFraction, PercentUnit: UnitWidth}},
		{name: "dot then vw", token: "5.vw", want: Scalar{Value: 5, Unit: UnitViewWidth, PercentUnit: UnitWidth}},
		{name: "fullwidth digits", token: "１２", want: Scalar{Value: 12, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "arabic indic digits", token: "١٢", want: Scalar{Value: 12, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "devanagari digits", token: "१२", want: Scalar{Value: 12, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "math bold digits", token: "𝟙𝟚", want: Scalar{Value: 12, Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "math bold digits fraction", token: "𝟙𝟚fr", want: Scalar{Value: 12, Unit: UnitFraction, PercentUnit: UnitWidth}},
		{name: "percent unit height", token: "50%", percentUnit: []Unit{UnitHeight}, want: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitHeight}},
		{name: "cells percent unit height", token: "10", percentUnit: []Unit{UnitHeight}, want: Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitHeight}},
		{name: "auto ignores percent unit", token: "auto", percentUnit: []Unit{UnitHeight}, want: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}},
		{name: "overflow to infinity", token: "1" + stringRepeat("0", 400), want: Scalar{Value: math.Inf(1), Unit: UnitCells, PercentUnit: UnitWidth}},
		{name: "negative overflow to infinity", token: "-1" + stringRepeat("0", 400), want: Scalar{Value: math.Inf(-1), Unit: UnitCells, PercentUnit: UnitWidth}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseScalar(test.token, test.percentUnit...)
			if err != nil {
				t.Fatalf("ParseScalar(%q) returned error: %v", test.token, err)
			}
			if !scalarTestEqual(got, test.want) {
				t.Errorf("ParseScalar(%q) = %#v, want %#v", test.token, got, test.want)
			}
		})
	}
}

func stringRepeat(s string, count int) string {
	result := make([]byte, 0, len(s)*count)
	for i := 0; i < count; i++ {
		result = append(result, s...)
	}
	return string(result)
}

func TestParseScalarErrors(t *testing.T) {
	tests := []struct {
		token   string
		wantMsg string
	}{
		{token: " 10", wantMsg: "' 10' is not a valid scalar"},
		{token: "10 ", wantMsg: "'10 ' is not a valid scalar"},
		{token: "10 fr", wantMsg: "'10 fr' is not a valid scalar"},
		{token: "10FR", wantMsg: "'10FR' is not a valid scalar"},
		{token: ".5", wantMsg: "'.5' is not a valid scalar"},
		{token: "-.5", wantMsg: "'-.5' is not a valid scalar"},
		{token: "+5", wantMsg: "'+5' is not a valid scalar"},
		{token: "10px", wantMsg: "'10px' is not a valid scalar"},
		{token: "abc", wantMsg: "'abc' is not a valid scalar"},
		{token: "", wantMsg: "'' is not a valid scalar"},
		{token: "12\n\n", wantMsg: "'12\\n\\n' is not a valid scalar"},
		{token: "auto\n", wantMsg: "'auto\\n' is not a valid scalar"},
		{token: "10.5.5", wantMsg: "'10.5.5' is not a valid scalar"},
		{token: "--5", wantMsg: "'--5' is not a valid scalar"},
		{token: "1e3", wantMsg: "'1e3' is not a valid scalar"},
		{token: "1_0", wantMsg: "'1_0' is not a valid scalar"},
		{token: "12\r\n", wantMsg: "'12\\r\\n' is not a valid scalar"},
		{token: "\n12", wantMsg: "'\\n12' is not a valid scalar"},
		{token: "Ⅻ", wantMsg: "'Ⅻ' is not a valid scalar"},
		{token: "²", wantMsg: "'²' is not a valid scalar"},
		{token: "it's", wantMsg: "\"it's\" is not a valid scalar"},
		{token: `a'b"c`, wantMsg: `'a\'b"c' is not a valid scalar`},
		{token: `a\b`, wantMsg: `'a\\b' is not a valid scalar`},
		{token: "a\x01b", wantMsg: `'a\x01b' is not a valid scalar`},
		{token: "a\u00a0b", wantMsg: `'a\xa0b' is not a valid scalar`},
		{token: "a\tb", wantMsg: `'a\tb' is not a valid scalar`},
		{token: "café", wantMsg: "'café' is not a valid scalar"},
		{token: "a\nb", wantMsg: `'a\nb' is not a valid scalar`},
		{token: "a\rb", wantMsg: `'a\rb' is not a valid scalar`},
		{token: "\x7f", wantMsg: `'\x7f' is not a valid scalar`},
		{token: "\u2028", wantMsg: `'\u2028' is not a valid scalar`},
		{token: "\U0001F600", wantMsg: "'😀' is not a valid scalar"},
		{token: "a\x00b", wantMsg: `'a\x00b' is not a valid scalar`},
		{token: `a"b`, wantMsg: `'a"b' is not a valid scalar`},
		{token: "a'b", wantMsg: "\"a'b\" is not a valid scalar"},
		{token: "a'b\"c\nd", wantMsg: `'a\'b"c\nd' is not a valid scalar`},
		{token: "上", wantMsg: "'上' is not a valid scalar"},
	}
	for _, test := range tests {
		t.Run(fmt.Sprintf("%q", test.token), func(t *testing.T) {
			_, err := ParseScalar(test.token)
			if err == nil {
				t.Fatalf("ParseScalar(%q) expected an error", test.token)
			}
			if err.Error() != test.wantMsg {
				t.Errorf("ParseScalar(%q) error = %q, want %q", test.token, err.Error(), test.wantMsg)
			}
			var parseErr *ScalarParseError
			if !errors.As(err, &parseErr) {
				t.Errorf("error %T is not a *ScalarParseError", err)
			}
			if parseErr.Message != test.wantMsg {
				t.Errorf("parseErr.Message = %q, want %q", parseErr.Message, test.wantMsg)
			}
			// The Python hierarchy: ScalarParseError is a ScalarError.
			var baseErr *ScalarError
			if !errors.As(err, &baseErr) {
				t.Errorf("error %T does not unwrap to *ScalarError", err)
			}
		})
	}
}

func TestScalarString(t *testing.T) {
	tests := []struct {
		scalar Scalar
		want   string
	}{
		{Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}, "10"},
		{Scalar{Value: 10.5, Unit: UnitCells, PercentUnit: UnitWidth}, "10.5"},
		{Scalar{Value: -3.25, Unit: UnitCells, PercentUnit: UnitWidth}, "-3.25"},
		{Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}, "0"},
		{Scalar{Value: math.Copysign(0, -1), Unit: UnitCells, PercentUnit: UnitWidth}, "0"},
		{Scalar{Value: 1, Unit: UnitFraction, PercentUnit: UnitWidth}, "1fr"},
		{Scalar{Value: 1.5, Unit: UnitFraction, PercentUnit: UnitWidth}, "1.5fr"},
		{Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitWidth}, "50%"},
		{Scalar{Value: -5.5, Unit: UnitPercent, PercentUnit: UnitWidth}, "-5.5%"},
		{Scalar{Value: 10, Unit: UnitWidth, PercentUnit: UnitWidth}, "10w"},
		{Scalar{Value: 10, Unit: UnitHeight, PercentUnit: UnitWidth}, "10h"},
		{Scalar{Value: 25, Unit: UnitViewWidth, PercentUnit: UnitWidth}, "25vw"},
		{Scalar{Value: 25, Unit: UnitViewHeight, PercentUnit: UnitWidth}, "25vh"},
		{Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}, "auto"},
		{Scalar{Value: 1000000.5, Unit: UnitCells, PercentUnit: UnitWidth}, "1000000.5"},
		{Scalar{Value: 0.0001, Unit: UnitCells, PercentUnit: UnitWidth}, "0.0001"},
		{Scalar{Value: 1e-5, Unit: UnitCells, PercentUnit: UnitWidth}, "1e-05"},
		{Scalar{Value: 1.5e-5, Unit: UnitCells, PercentUnit: UnitWidth}, "1.5e-05"},
		{Scalar{Value: 1e-7, Unit: UnitCells, PercentUnit: UnitWidth}, "1e-07"},
		{Scalar{Value: 0.30000000000000004, Unit: UnitCells, PercentUnit: UnitWidth}, "0.30000000000000004"},
		{Scalar{Value: 1234567890123456.5, Unit: UnitCells, PercentUnit: UnitWidth}, "1234567890123456.5"},
		{Scalar{Value: 1000000000000000.5, Unit: UnitCells, PercentUnit: UnitWidth}, "1000000000000000.5"},
		{Scalar{Value: 999999999999999.9, Unit: UnitCells, PercentUnit: UnitWidth}, "999999999999999.9"},
		{Scalar{Value: 0.00012345678901234567, Unit: UnitCells, PercentUnit: UnitWidth}, "0.00012345678901234567"},
		{Scalar{Value: -0.5, Unit: UnitCells, PercentUnit: UnitWidth}, "-0.5"},
		{Scalar{Value: 5e-324, Unit: UnitCells, PercentUnit: UnitWidth}, "5e-324"},
		{Scalar{Value: 1e16, Unit: UnitCells, PercentUnit: UnitWidth}, "10000000000000000"},
		{Scalar{Value: 1e16 + 2, Unit: UnitCells, PercentUnit: UnitWidth}, "10000000000000002"},
		{Scalar{Value: 1e20, Unit: UnitCells, PercentUnit: UnitWidth}, "100000000000000000000"},
		{Scalar{Value: 9999999999999998.0, Unit: UnitCells, PercentUnit: UnitWidth}, "9999999999999998"},
		{Scalar{Value: math.Inf(1), Unit: UnitCells, PercentUnit: UnitWidth}, "inf"},
		{Scalar{Value: math.Inf(-1), Unit: UnitFraction, PercentUnit: UnitWidth}, "-inffr"},
		{Scalar{Value: math.NaN(), Unit: UnitCells, PercentUnit: UnitWidth}, "nan"},
		{Scalar{Value: math.NaN(), Unit: UnitPercent, PercentUnit: UnitWidth}, "nan%"},
	}
	for _, test := range tests {
		if got := test.scalar.String(); got != test.want {
			t.Errorf("Scalar%+v.String() = %q, want %q", test.scalar, got, test.want)
		}
	}
}

func TestScalarProperties(t *testing.T) {
	cells := Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}
	if !cells.IsCells() || cells.IsPercent() || cells.IsFraction() || cells.IsAuto() {
		t.Errorf("cell scalar predicate flags are wrong: %+v", cells)
	}
	if value, ok := cells.Cells(); !ok || value != 10 {
		t.Errorf("cells.Cells() = %d, %v; want 10, true", value, ok)
	}
	if _, ok := cells.Fraction(); ok {
		t.Errorf("cells.Fraction() should not be present")
	}
	if cells.Symbol() != "" {
		t.Errorf("cells.Symbol() = %q, want empty", cells.Symbol())
	}

	fraction := Scalar{Value: 1.5, Unit: UnitFraction, PercentUnit: UnitWidth}
	if !fraction.IsFraction() || fraction.IsCells() || fraction.IsPercent() || fraction.IsAuto() {
		t.Errorf("fraction scalar predicate flags are wrong: %+v", fraction)
	}
	if value, ok := fraction.Fraction(); !ok || value != 1 {
		t.Errorf("fraction.Fraction() = %d, %v; want 1, true", value, ok)
	}
	if _, ok := fraction.Cells(); ok {
		t.Errorf("fraction.Cells() should not be present")
	}
	if fraction.Symbol() != "fr" {
		t.Errorf("fraction.Symbol() = %q, want %q", fraction.Symbol(), "fr")
	}

	percent := Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitWidth}
	if !percent.IsPercent() || percent.IsCells() || percent.IsFraction() || percent.IsAuto() {
		t.Errorf("percent scalar predicate flags are wrong: %+v", percent)
	}
	if percent.Symbol() != "%" {
		t.Errorf("percent.Symbol() = %q, want %q", percent.Symbol(), "%")
	}

	auto := Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}
	if !auto.IsAuto() || auto.IsCells() || auto.IsPercent() || auto.IsFraction() {
		t.Errorf("auto scalar predicate flags are wrong: %+v", auto)
	}
	if auto.Symbol() != "" {
		t.Errorf("auto.Symbol() = %q, want empty (no symbol for auto)", auto.Symbol())
	}
	if _, ok := auto.Cells(); ok {
		t.Errorf("auto.Cells() should not be present")
	}

	// int(value) truncates toward zero, like Python.
	negative := Scalar{Value: -10.7, Unit: UnitCells, PercentUnit: UnitWidth}
	if value, ok := negative.Cells(); !ok || value != -10 {
		t.Errorf("negative.Cells() = %d, %v; want -10, true", value, ok)
	}
	negativeFraction := Scalar{Value: -2.9, Unit: UnitFraction, PercentUnit: UnitWidth}
	if value, ok := negativeFraction.Fraction(); !ok || value != -2 {
		t.Errorf("negativeFraction.Fraction() = %d, %v; want -2, true", value, ok)
	}
	// NaN/infinity are safe to convert.
	if value, ok := (Scalar{Value: math.NaN(), Unit: UnitCells, PercentUnit: UnitWidth}).Cells(); !ok || value != 0 {
		t.Errorf("NaN.Cells() = %d, %v; want 0, true", value, ok)
	}
	if value, ok := (Scalar{Value: math.Inf(1), Unit: UnitCells, PercentUnit: UnitWidth}).Cells(); !ok || value != math.MaxInt {
		t.Errorf("Inf.Cells() = %d, %v; want MaxInt, true", value, ok)
	}
	if value, ok := (Scalar{Value: math.Inf(-1), Unit: UnitCells, PercentUnit: UnitWidth}).Cells(); !ok || value != math.MinInt {
		t.Errorf("-Inf.Cells() = %d, %v; want MinInt, true", value, ok)
	}
}

func TestNewScalar(t *testing.T) {
	scalar := NewScalar(2.5, UnitFraction, UnitHeight)
	want := Scalar{Value: 2.5, Unit: UnitFraction, PercentUnit: UnitHeight}
	if scalar != want {
		t.Errorf("NewScalar = %+v, want %+v", scalar, want)
	}
}

func TestScalarFromNumber(t *testing.T) {
	got := ScalarFromNumber(3)
	want := Scalar{Value: 3, Unit: UnitCells, PercentUnit: UnitWidth}
	if got != want {
		t.Errorf("ScalarFromNumber(3) = %+v, want %+v", got, want)
	}
	if got := ScalarFromNumber(2.5); got != (Scalar{Value: 2.5, Unit: UnitCells, PercentUnit: UnitWidth}) {
		t.Errorf("ScalarFromNumber(2.5) = %+v", got)
	}
}

func TestScalarCopyWith(t *testing.T) {
	original := Scalar{Value: 1, Unit: UnitHeight, PercentUnit: UnitCells}

	if got := original.CopyWith(WithScalarValue(2)); got != (Scalar{Value: 2, Unit: UnitHeight, PercentUnit: UnitCells}) {
		t.Errorf("CopyWith(value) = %+v", got)
	}
	if got := original.CopyWith(WithScalarUnit(UnitWidth)); got != (Scalar{Value: 1, Unit: UnitWidth, PercentUnit: UnitCells}) {
		t.Errorf("CopyWith(unit) = %+v", got)
	}
	if got := original.CopyWith(WithScalarPercentUnit(UnitFraction)); got != (Scalar{Value: 1, Unit: UnitHeight, PercentUnit: UnitFraction}) {
		t.Errorf("CopyWith(percent_unit) = %+v", got)
	}
	if got := original.CopyWith(); got != original {
		t.Errorf("CopyWith() = %+v, want %+v", got, original)
	}
	if got := original.CopyWith(WithScalarValue(5), WithScalarUnit(UnitWidth), WithScalarPercentUnit(UnitHeight)); got != (Scalar{Value: 5, Unit: UnitWidth, PercentUnit: UnitHeight}) {
		t.Errorf("CopyWith(all) = %+v", got)
	}
	if got := original.CopyWith(nil, WithScalarValue(2)); got != (Scalar{Value: 2, Unit: UnitHeight, PercentUnit: UnitCells}) {
		t.Errorf("CopyWith(nil, value) = %+v", got)
	}
	if original != (Scalar{Value: 1, Unit: UnitHeight, PercentUnit: UnitCells}) {
		t.Errorf("CopyWith mutated the original: %+v", original)
	}
}

func TestScalarResolve(t *testing.T) {
	size := Size{Width: 20, Height: 10}
	viewport := Size{Width: 80, Height: 24}
	tests := []struct {
		name         string
		scalar       Scalar
		fractionUnit *big.Rat
		want         string
	}{
		{name: "cells", scalar: Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}, want: "10"},
		{name: "cells float", scalar: Scalar{Value: 10.5, Unit: UnitCells, PercentUnit: UnitWidth}, want: "21/2"},
		{name: "cells negative", scalar: Scalar{Value: -3.25, Unit: UnitCells, PercentUnit: UnitWidth}, want: "-13/4"},
		{name: "fraction default", scalar: Scalar{Value: 1, Unit: UnitFraction, PercentUnit: UnitWidth}, want: "1"},
		{name: "fraction explicit", scalar: Scalar{Value: 1, Unit: UnitFraction, PercentUnit: UnitWidth}, fractionUnit: scalarTestRat(3, 1), want: "3"},
		{name: "fraction 2.5 * 3/2", scalar: Scalar{Value: 2.5, Unit: UnitFraction, PercentUnit: UnitWidth}, fractionUnit: scalarTestRat(3, 2), want: "15/4"},
		{name: "fraction zero", scalar: Scalar{Value: 0, Unit: UnitFraction, PercentUnit: UnitWidth}, fractionUnit: scalarTestRat(5, 1), want: "0"},
		{name: "fraction negative value", scalar: Scalar{Value: -1, Unit: UnitFraction, PercentUnit: UnitWidth}, fractionUnit: scalarTestRat(5, 1), want: "-5"},
		{name: "fraction zero unit behaves as one", scalar: Scalar{Value: 1, Unit: UnitFraction, PercentUnit: UnitWidth}, fractionUnit: scalarTestRat(0, 1), want: "1"},
		{name: "fraction negative unit", scalar: Scalar{Value: 2, Unit: UnitFraction, PercentUnit: UnitWidth}, fractionUnit: scalarTestRat(-1, 2), want: "-1"},
		{name: "percent width", scalar: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitWidth}, want: "10"},
		{name: "percent height", scalar: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitHeight}, want: "5"},
		{name: "percent cells", scalar: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitCells}, want: "50"},
		{name: "percent fraction", scalar: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitFraction}, fractionUnit: scalarTestRat(3, 1), want: "150"},
		{name: "percent view width", scalar: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitViewWidth}, want: "40"},
		{name: "percent view height", scalar: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitViewHeight}, want: "12"},
		{name: "width", scalar: Scalar{Value: 50, Unit: UnitWidth, PercentUnit: UnitWidth}, want: "10"},
		{name: "height", scalar: Scalar{Value: 50, Unit: UnitHeight, PercentUnit: UnitWidth}, want: "5"},
		{name: "view width", scalar: Scalar{Value: 25, Unit: UnitViewWidth, PercentUnit: UnitWidth}, want: "20"},
		{name: "view height", scalar: Scalar{Value: 25, Unit: UnitViewHeight, PercentUnit: UnitWidth}, want: "6"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got *big.Rat
			var err error
			if test.fractionUnit == nil {
				got, err = test.scalar.Resolve(size, viewport)
			} else {
				got, err = test.scalar.Resolve(size, viewport, test.fractionUnit)
			}
			if err != nil {
				t.Fatalf("Resolve returned error: %v", err)
			}
			if scalarTestRatString(got) != test.want {
				t.Errorf("Resolve = %s, want %s", scalarTestRatString(got), test.want)
			}
		})
	}
}

func TestScalarResolveOddSizes(t *testing.T) {
	// A size that doesn't divide evenly exercises exact rational arithmetic.
	size := Size{Width: 21, Height: 11}
	viewport := Size{Width: 81, Height: 25}
	tests := []struct {
		scalar Scalar
		want   string
		wantIn int
		wantRd int
	}{
		{Scalar{Value: 13, Unit: UnitPercent, PercentUnit: UnitWidth}, "273/100", 2, 3},
		{Scalar{Value: 13, Unit: UnitPercent, PercentUnit: UnitHeight}, "143/100", 1, 1},
		{Scalar{Value: 33, Unit: UnitWidth, PercentUnit: UnitWidth}, "693/100", 6, 7},
		{Scalar{Value: 33, Unit: UnitHeight, PercentUnit: UnitWidth}, "363/100", 3, 4},
		{Scalar{Value: 33, Unit: UnitViewWidth, PercentUnit: UnitWidth}, "2673/100", 26, 27},
		{Scalar{Value: 33, Unit: UnitViewHeight, PercentUnit: UnitWidth}, "33/4", 8, 8},
		{Scalar{Value: -2.5, Unit: UnitCells, PercentUnit: UnitWidth}, "-5/2", -2, -2},
		{Scalar{Value: -3.5, Unit: UnitCells, PercentUnit: UnitWidth}, "-7/2", -3, -4},
		{Scalar{Value: 0.5, Unit: UnitCells, PercentUnit: UnitWidth}, "1/2", 0, 0},
		{Scalar{Value: 1.5, Unit: UnitCells, PercentUnit: UnitWidth}, "3/2", 1, 2},
		{Scalar{Value: 2.5, Unit: UnitCells, PercentUnit: UnitWidth}, "5/2", 2, 2},
		{Scalar{Value: 3.5, Unit: UnitCells, PercentUnit: UnitWidth}, "7/2", 3, 4},
	}
	for _, test := range tests {
		got, err := test.scalar.Resolve(size, viewport)
		if err != nil {
			t.Fatalf("Resolve(%+v) error: %v", test.scalar, err)
		}
		if scalarTestRatString(got) != test.want {
			t.Errorf("Resolve(%+v) = %s, want %s", test.scalar, scalarTestRatString(got), test.want)
		}
	}

	// Exact float conversion: Python Fraction(float) keeps the exact binary
	// value, so 0.1w of a 20-cell width is the exact rational below.
	got, err := (Scalar{Value: 0.1, Unit: UnitWidth, PercentUnit: UnitWidth}).Resolve(Size{Width: 20, Height: 10}, Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatalf("Resolve(0.1w) error: %v", err)
	}
	want := new(big.Rat).Mul(scalarTestRat(3602879701896397, 36028797018963968), scalarTestRat(20, 100))
	if got.Cmp(want) != 0 {
		t.Errorf("Resolve(0.1w) = %s, want %s", got.RatString(), want.RatString())
	}
}

func TestScalarResolveIntFloatRound(t *testing.T) {
	size := Size{Width: 21, Height: 11}
	viewport := Size{Width: 81, Height: 25}
	tests := []struct {
		scalar    Scalar
		fraction  *big.Rat
		wantInt   int
		wantRound int
		wantFloat float64
	}{
		{scalar: Scalar{Value: 13, Unit: UnitPercent, PercentUnit: UnitWidth}, wantInt: 2, wantRound: 3, wantFloat: 2.73},
		{scalar: Scalar{Value: 33, Unit: UnitPercent, PercentUnit: UnitHeight}, wantInt: 3, wantRound: 4, wantFloat: 3.63},
		{scalar: Scalar{Value: -2.5, Unit: UnitCells, PercentUnit: UnitWidth}, wantInt: -2, wantRound: -2, wantFloat: -2.5},
		{scalar: Scalar{Value: -3.5, Unit: UnitCells, PercentUnit: UnitWidth}, wantInt: -3, wantRound: -4, wantFloat: -3.5},
		{scalar: Scalar{Value: 0.5, Unit: UnitCells, PercentUnit: UnitWidth}, wantInt: 0, wantRound: 0, wantFloat: 0.5},
		{scalar: Scalar{Value: 1.5, Unit: UnitCells, PercentUnit: UnitWidth}, wantInt: 1, wantRound: 2, wantFloat: 1.5},
		{scalar: Scalar{Value: 2.5, Unit: UnitCells, PercentUnit: UnitWidth}, wantInt: 2, wantRound: 2, wantFloat: 2.5},
		{scalar: Scalar{Value: 3.5, Unit: UnitCells, PercentUnit: UnitWidth}, wantInt: 3, wantRound: 4, wantFloat: 3.5},
		{scalar: Scalar{Value: 2.5, Unit: UnitFraction, PercentUnit: UnitWidth}, fraction: scalarTestRat(3, 2), wantInt: 3, wantRound: 4, wantFloat: 3.75},
	}
	for _, test := range tests {
		var intGot, roundGot int
		var floatGot float64
		var err error
		if test.fraction == nil {
			intGot, err = test.scalar.ResolveInt(size, viewport)
			if err != nil {
				t.Fatalf("ResolveInt error: %v", err)
			}
			roundGot, err = test.scalar.ResolveRound(size, viewport)
			if err != nil {
				t.Fatalf("ResolveRound error: %v", err)
			}
			floatGot, err = test.scalar.ResolveFloat(size, viewport)
			if err != nil {
				t.Fatalf("ResolveFloat error: %v", err)
			}
		} else {
			intGot, err = test.scalar.ResolveInt(size, viewport, test.fraction)
			if err != nil {
				t.Fatalf("ResolveInt error: %v", err)
			}
			roundGot, err = test.scalar.ResolveRound(size, viewport, test.fraction)
			if err != nil {
				t.Fatalf("ResolveRound error: %v", err)
			}
			floatGot, err = test.scalar.ResolveFloat(size, viewport, test.fraction)
			if err != nil {
				t.Fatalf("ResolveFloat error: %v", err)
			}
		}
		if intGot != test.wantInt {
			t.Errorf("%+v ResolveInt = %d, want %d", test.scalar, intGot, test.wantInt)
		}
		if roundGot != test.wantRound {
			t.Errorf("%+v ResolveRound = %d, want %d", test.scalar, roundGot, test.wantRound)
		}
		if math.Abs(floatGot-test.wantFloat) > 1e-12 {
			t.Errorf("%+v ResolveFloat = %v, want %v", test.scalar, floatGot, test.wantFloat)
		}
	}
}

func TestScalarResolveErrors(t *testing.T) {
	size := Size{Width: 20, Height: 10}
	viewport := Size{Width: 80, Height: 24}
	tests := []struct {
		name    string
		scalar  Scalar
		wantMsg string
	}{
		{name: "auto", scalar: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}, wantMsg: "expected dimensions; found 'auto'"},
		{name: "percent of percent", scalar: Scalar{Value: 10, Unit: UnitPercent, PercentUnit: UnitPercent}, wantMsg: "expected dimensions; found '10%'"},
		{name: "percent of auto", scalar: Scalar{Value: 10, Unit: UnitPercent, PercentUnit: UnitAuto}, wantMsg: "expected dimensions; found '10%'"},
		{name: "auto with value", scalar: Scalar{Value: 10, Unit: UnitAuto, PercentUnit: UnitWidth}, wantMsg: "expected dimensions; found 'auto'"},
		{name: "unknown unit", scalar: Scalar{Value: 10, Unit: Unit(99), PercentUnit: UnitWidth}, wantMsg: "expected dimensions; found '10'"},
		{name: "zero unit", scalar: Scalar{Value: 10, Unit: Unit(0), PercentUnit: UnitWidth}, wantMsg: "expected dimensions; found '10'"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.scalar.Resolve(size, viewport)
			if err == nil {
				t.Fatalf("Resolve(%+v) expected an error", test.scalar)
			}
			if err.Error() != test.wantMsg {
				t.Errorf("error = %q, want %q", err.Error(), test.wantMsg)
			}
			var resolveErr *ScalarResolveError
			if !errors.As(err, &resolveErr) {
				t.Errorf("error %T is not a *ScalarResolveError", err)
			}
			var baseErr *ScalarError
			if !errors.As(err, &baseErr) {
				t.Errorf("error %T does not unwrap to *ScalarError", err)
			}
			// Derived conversions propagate the error.
			if _, err := test.scalar.ResolveInt(size, viewport); err == nil {
				t.Errorf("ResolveInt should propagate the error")
			}
			if _, err := test.scalar.ResolveRound(size, viewport); err == nil {
				t.Errorf("ResolveRound should propagate the error")
			}
			if _, err := test.scalar.ResolveFloat(size, viewport); err == nil {
				t.Errorf("ResolveFloat should propagate the error")
			}
		})
	}
}

func TestScalarResolveNonFinite(t *testing.T) {
	size := Size{Width: 20, Height: 10}
	viewport := Size{Width: 80, Height: 24}
	tests := []struct {
		name    string
		scalar  Scalar
		wantMsg string
	}{
		{name: "cells infinity", scalar: Scalar{Value: math.Inf(1), Unit: UnitCells, PercentUnit: UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "cells negative infinity", scalar: Scalar{Value: math.Inf(-1), Unit: UnitCells, PercentUnit: UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "width infinity", scalar: Scalar{Value: math.Inf(1), Unit: UnitWidth, PercentUnit: UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "fraction infinity", scalar: Scalar{Value: math.Inf(1), Unit: UnitFraction, PercentUnit: UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "cells nan", scalar: Scalar{Value: math.NaN(), Unit: UnitCells, PercentUnit: UnitWidth}, wantMsg: "cannot convert NaN to integer ratio"},
		{name: "width nan", scalar: Scalar{Value: math.NaN(), Unit: UnitWidth, PercentUnit: UnitWidth}, wantMsg: "cannot convert NaN to integer ratio"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.scalar.Resolve(size, viewport)
			if err == nil {
				t.Fatalf("Resolve(%+v) expected an error", test.scalar)
			}
			if err.Error() != test.wantMsg {
				t.Errorf("error = %q, want %q", err.Error(), test.wantMsg)
			}
			// These are not ScalarResolveError; Python raises OverflowError or
			// ValueError here.
			var resolveErr *ScalarResolveError
			if errors.As(err, &resolveErr) {
				t.Errorf("non-finite error should not be a *ScalarResolveError")
			}
		})
	}
}

func TestResolveHelpers(t *testing.T) {
	size := Size{Width: 20, Height: 10}
	viewport := Size{Width: 80, Height: 24}
	fractionUnit := scalarTestRat(3, 2)

	tests := []struct {
		name  string
		fn    ScalarResolver
		value float64
		fu    *big.Rat
		want  string
	}{
		{name: "cells", fn: ResolveCells, value: 10, want: "10"},
		{name: "cells fraction value", fn: ResolveCells, value: 10.5, want: "21/2"},
		{name: "fraction", fn: ResolveFraction, value: 2, fu: fractionUnit, want: "3"},
		{name: "fraction nil unit", fn: ResolveFraction, value: 2, want: "2"},
		{name: "fraction zero unit stays zero", fn: ResolveFraction, value: 2, fu: scalarTestRat(0, 1), want: "0"},
		{name: "width", fn: ResolveWidth, value: 50, want: "10"},
		{name: "width odd", fn: ResolveWidth, value: 33, want: "33/5"},
		{name: "height", fn: ResolveHeight, value: 50, want: "5"},
		{name: "height 12", fn: ResolveHeight, value: 12, want: "6/5"},
		{name: "view width", fn: ResolveViewWidth, value: 25, want: "20"},
		{name: "view height", fn: ResolveViewHeight, value: 25, want: "6"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.fn(test.value, size, viewport, test.fu)
			if err != nil {
				t.Fatalf("resolver returned error: %v", err)
			}
			if scalarTestRatString(got) != test.want {
				t.Errorf("resolver = %s, want %s", scalarTestRatString(got), test.want)
			}
		})
	}

	// The resolve map has the six resolvable units and nothing else.
	if len(ResolveMap) != 6 {
		t.Errorf("len(ResolveMap) = %d, want 6", len(ResolveMap))
	}
	for _, unit := range []Unit{UnitCells, UnitFraction, UnitWidth, UnitHeight, UnitViewWidth, UnitViewHeight} {
		if _, ok := ResolveMap[unit]; !ok {
			t.Errorf("ResolveMap is missing %v", unit)
		}
	}
	for _, unit := range []Unit{UnitPercent, UnitAuto, Unit(0), Unit(99)} {
		if _, ok := ResolveMap[unit]; ok {
			t.Errorf("ResolveMap should not contain %v", unit)
		}
	}
}

func TestResolveHelpersNonFinite(t *testing.T) {
	size := Size{Width: 20, Height: 10}
	viewport := Size{Width: 80, Height: 24}
	for _, fn := range []ScalarResolver{ResolveCells, ResolveFraction, ResolveWidth, ResolveHeight, ResolveViewWidth, ResolveViewHeight} {
		if _, err := fn(math.Inf(1), size, viewport, nil); err == nil {
			t.Errorf("resolver should reject infinity")
		}
		if _, err := fn(math.NaN(), size, viewport, nil); err == nil {
			t.Errorf("resolver should reject NaN")
		}
	}
	// fractionUnit is not mutated.
	unit := scalarTestRat(3, 2)
	if _, err := ResolveFraction(2, size, viewport, unit); err != nil {
		t.Fatalf("ResolveFraction error: %v", err)
	}
	if unit.RatString() != "3/2" {
		t.Errorf("fractionUnit was mutated: %s", unit.RatString())
	}
}

func TestScalarResolveSaturation(t *testing.T) {
	size := Size{Width: 20, Height: 10}
	viewport := Size{Width: 80, Height: 24}
	huge := Scalar{Value: 1e300, Unit: UnitCells, PercentUnit: UnitWidth}
	if got, err := huge.ResolveInt(size, viewport); err != nil || got != math.MaxInt {
		t.Errorf("ResolveInt(1e300) = %d, %v; want MaxInt", got, err)
	}
	if got, err := huge.ResolveRound(size, viewport); err != nil || got != math.MaxInt {
		t.Errorf("ResolveRound(1e300) = %d, %v; want MaxInt", got, err)
	}
	negative := Scalar{Value: -1e300, Unit: UnitCells, PercentUnit: UnitWidth}
	if got, err := negative.ResolveInt(size, viewport); err != nil || got != math.MinInt {
		t.Errorf("ResolveInt(-1e300) = %d, %v; want MinInt", got, err)
	}
	if got, err := negative.ResolveRound(size, viewport); err != nil || got != math.MinInt {
		t.Errorf("ResolveRound(-1e300) = %d, %v; want MinInt", got, err)
	}
	if got, err := huge.ResolveFloat(size, viewport); err != nil || got != 1e300 {
		t.Errorf("ResolveFloat(1e300) = %v, %v; want 1e300", got, err)
	}
	// A fraction unit larger than the float64 range converts to infinity.
	hugeUnit := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(400), nil))
	if got, err := (Scalar{Value: 1, Unit: UnitFraction, PercentUnit: UnitWidth}).ResolveFloat(size, viewport, hugeUnit); err != nil || !math.IsInf(got, 1) {
		t.Errorf("ResolveFloat(huge fraction unit) = %v, %v; want +Inf", got, err)
	}
}

func TestScalarOffsetFromOffset(t *testing.T) {
	got := ScalarOffsetFromOffset(Offset{X: 3, Y: -4})
	want := ScalarOffset{
		X: Scalar{Value: 3, Unit: UnitCells, PercentUnit: UnitWidth},
		Y: Scalar{Value: -4, Unit: UnitCells, PercentUnit: UnitHeight},
	}
	if got != want {
		t.Errorf("ScalarOffsetFromOffset = %+v, want %+v", got, want)
	}
	if got.String() != "<ScalarOffset '3' '-4'>" {
		t.Errorf("String() = %q", got.String())
	}
	origin := ScalarOffsetFromOffset(Offset{})
	if !origin.IsZero() {
		t.Errorf("origin offset should be zero")
	}
	if origin.Bool() {
		t.Errorf("origin offset should be falsey")
	}
}

func TestScalarOffsetNull(t *testing.T) {
	want := ScalarOffset{
		X: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth},
		Y: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth},
	}
	if NullScalar != want {
		t.Errorf("NullScalar = %+v, want %+v", NullScalar, want)
	}
	if NullScalarOffset() != want {
		t.Errorf("NullScalarOffset() = %+v", NullScalarOffset())
	}
	if (ScalarOffset{}).Null() != want {
		t.Errorf("ScalarOffset.Null() = %+v", (ScalarOffset{}).Null())
	}
	if NullScalar.String() != "<ScalarOffset '0' '0'>" {
		t.Errorf("NullScalar.String() = %q", NullScalar.String())
	}
	if !NullScalar.IsZero() || NullScalar.Bool() {
		t.Errorf("NullScalar should be zero/falsey")
	}
	if got := NewScalarOffset(Scalar{Value: 1, Unit: UnitCells, PercentUnit: UnitWidth}, Scalar{Value: 2, Unit: UnitCells, PercentUnit: UnitHeight}); got.X.Value != 1 || got.Y.Value != 2 {
		t.Errorf("NewScalarOffset = %+v", got)
	}
}

func TestScalarOffsetBool(t *testing.T) {
	tests := []struct {
		name   string
		offset ScalarOffset
		want   bool
	}{
		{name: "zero", offset: ScalarOffset{X: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}}, want: false},
		{name: "negative zero", offset: ScalarOffset{X: Scalar{Value: math.Copysign(0, -1), Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: math.Copysign(0, -1), Unit: UnitCells, PercentUnit: UnitWidth}}, want: false},
		{name: "x only", offset: ScalarOffset{X: Scalar{Value: 1, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}}, want: true},
		{name: "y only", offset: ScalarOffset{X: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: -1, Unit: UnitCells, PercentUnit: UnitWidth}}, want: true},
		{name: "both", offset: ScalarOffset{X: Scalar{Value: 1, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 2, Unit: UnitCells, PercentUnit: UnitWidth}}, want: true},
		{name: "nan is truthy", offset: ScalarOffset{X: Scalar{Value: math.NaN(), Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth}}, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.offset.Bool(); got != test.want {
				t.Errorf("Bool() = %v, want %v", got, test.want)
			}
			if got := test.offset.IsZero(); got == test.want {
				t.Errorf("IsZero() = %v, want %v (inverse of Bool)", got, !test.want)
			}
		})
	}
}

func TestScalarOffsetResolve(t *testing.T) {
	size := Size{Width: 21, Height: 11}
	viewport := Size{Width: 81, Height: 25}
	tests := []struct {
		name   string
		offset ScalarOffset
		want   Offset
	}{
		{
			name:   "cells",
			offset: ScalarOffset{X: Scalar{Value: 1, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 2, Unit: UnitCells, PercentUnit: UnitWidth}},
			want:   Offset{X: 1, Y: 2},
		},
		{
			name:   "percent width and height",
			offset: ScalarOffset{X: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitWidth}, Y: Scalar{Value: 50, Unit: UnitPercent, PercentUnit: UnitHeight}},
			want:   Offset{X: 10, Y: 6},
		},
		{
			name:   "fraction uses one",
			offset: ScalarOffset{X: Scalar{Value: 10, Unit: UnitFraction, PercentUnit: UnitWidth}, Y: Scalar{Value: 1, Unit: UnitFraction, PercentUnit: UnitWidth}},
			want:   Offset{X: 10, Y: 1},
		},
		{
			name:   "width height units",
			offset: ScalarOffset{X: Scalar{Value: 10, Unit: UnitWidth, PercentUnit: UnitWidth}, Y: Scalar{Value: 10, Unit: UnitHeight, PercentUnit: UnitWidth}},
			want:   Offset{X: 2, Y: 1},
		},
		{
			name:   "view units",
			offset: ScalarOffset{X: Scalar{Value: 25, Unit: UnitViewWidth, PercentUnit: UnitWidth}, Y: Scalar{Value: 25, Unit: UnitViewHeight, PercentUnit: UnitWidth}},
			want:   Offset{X: 20, Y: 6},
		},
		{
			name:   "bankers rounding negative",
			offset: ScalarOffset{X: Scalar{Value: -2.5, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: -3.5, Unit: UnitCells, PercentUnit: UnitWidth}},
			want:   Offset{X: -2, Y: -4},
		},
		{
			name:   "bankers rounding positive",
			offset: ScalarOffset{X: Scalar{Value: 0.5, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 1.5, Unit: UnitCells, PercentUnit: UnitWidth}},
			want:   Offset{X: 0, Y: 2},
		},
		{
			name:   "bankers rounding positive even",
			offset: ScalarOffset{X: Scalar{Value: 2.5, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 3.5, Unit: UnitCells, PercentUnit: UnitWidth}},
			want:   Offset{X: 2, Y: 4},
		},
		{
			name:   "percent of odd size",
			offset: ScalarOffset{X: Scalar{Value: 33, Unit: UnitPercent, PercentUnit: UnitWidth}, Y: Scalar{Value: 33, Unit: UnitPercent, PercentUnit: UnitHeight}},
			want:   Offset{X: 7, Y: 4},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.offset.Resolve(size, viewport)
			if err != nil {
				t.Fatalf("Resolve error: %v", err)
			}
			if got != test.want {
				t.Errorf("Resolve = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestScalarOffsetResolveError(t *testing.T) {
	offset := ScalarOffset{X: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}, Y: Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}}
	_, err := offset.Resolve(Size{Width: 20, Height: 10}, Size{Width: 80, Height: 24})
	if err == nil {
		t.Fatalf("expected error resolving auto offset")
	}
	if err.Error() != "expected dimensions; found 'auto'" {
		t.Errorf("error = %q", err.Error())
	}
	var resolveErr *ScalarResolveError
	if !errors.As(err, &resolveErr) {
		t.Errorf("error %T is not *ScalarResolveError", err)
	}

	offset = ScalarOffset{X: Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 1, Unit: UnitPercent, PercentUnit: UnitPercent}}
	_, err = offset.Resolve(Size{Width: 20, Height: 10}, Size{Width: 80, Height: 24})
	if err == nil || err.Error() != "expected dimensions; found '1%'" {
		t.Errorf("error = %v, want expected dimensions; found '1%%'", err)
	}
}

func TestScalarOffsetString(t *testing.T) {
	offset := ScalarOffset{X: Scalar{Value: 1, Unit: UnitCells, PercentUnit: UnitWidth}, Y: Scalar{Value: 2.5, Unit: UnitPercent, PercentUnit: UnitHeight}}
	if got := offset.String(); got != "<ScalarOffset '1' '2.5%'>" {
		t.Errorf("String() = %q", got)
	}
	auto := ScalarOffset{X: Scalar{Value: 1, Unit: UnitAuto, PercentUnit: UnitAuto}, Y: Scalar{Value: 10, Unit: UnitCells, PercentUnit: UnitWidth}}
	if got := auto.String(); got != "<ScalarOffset 'auto' '10'>" {
		t.Errorf("String() = %q", got)
	}
}

func TestUnitSymbolsAndNames(t *testing.T) {
	if UnitCells != 1 || UnitFraction != 2 || UnitPercent != 3 || UnitWidth != 4 ||
		UnitHeight != 5 || UnitViewWidth != 6 || UnitViewHeight != 7 || UnitAuto != 8 {
		t.Errorf("unit numeric values don't match Python's enum")
	}

	wantSymbols := map[Unit]string{
		UnitCells:      "",
		UnitFraction:   "fr",
		UnitPercent:    "%",
		UnitWidth:      "w",
		UnitHeight:     "h",
		UnitViewWidth:  "vw",
		UnitViewHeight: "vh",
	}
	if len(UnitSymbol) != len(wantSymbols) {
		t.Errorf("len(UnitSymbol) = %d, want %d", len(UnitSymbol), len(wantSymbols))
	}
	for unit, want := range wantSymbols {
		if got := UnitSymbol[unit]; got != want {
			t.Errorf("UnitSymbol[%v] = %q, want %q", unit, got, want)
		}
		if got := unit.Symbol(); got != want {
			t.Errorf("%v.Symbol() = %q, want %q", unit, got, want)
		}
		if got := SymbolUnit[want]; got != unit {
			t.Errorf("SymbolUnit[%q] = %v, want %v", want, got, unit)
		}
	}
	if _, ok := UnitSymbol[UnitAuto]; ok {
		t.Errorf("UnitSymbol should not contain UnitAuto")
	}
	if len(SymbolUnit) != len(wantSymbols) {
		t.Errorf("len(SymbolUnit) = %d, want %d", len(SymbolUnit), len(wantSymbols))
	}

	wantNames := map[Unit]string{
		UnitCells:      "CELLS",
		UnitFraction:   "FRACTION",
		UnitPercent:    "PERCENT",
		UnitWidth:      "WIDTH",
		UnitHeight:     "HEIGHT",
		UnitViewWidth:  "VIEW_WIDTH",
		UnitViewHeight: "VIEW_HEIGHT",
		UnitAuto:       "AUTO",
	}
	for unit, want := range wantNames {
		if got := unit.Name(); got != want {
			t.Errorf("%v.Name() = %q, want %q", unit, got, want)
		}
		if got := unit.String(); got != "Unit."+want {
			t.Errorf("%v.String() = %q, want %q", unit, got, "Unit."+want)
		}
		if got := unit.Value(); got != int(unit) {
			t.Errorf("%v.Value() = %d, want %d", unit, got, int(unit))
		}
	}
	if got := Unit(99).Name(); got != "" {
		t.Errorf("Unit(99).Name() = %q, want empty", got)
	}
	if got := Unit(99).String(); got != "Unit(99)" {
		t.Errorf("Unit(99).String() = %q", got)
	}
	if got := Unit(0).String(); got != "Unit(0)" {
		t.Errorf("Unit(0).String() = %q", got)
	}
}

func TestGetSymbols(t *testing.T) {
	got := GetSymbols(UnitCells, UnitFraction, UnitPercent)
	want := []string{"", "fr", "%"}
	if len(got) != len(want) {
		t.Fatalf("GetSymbols = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("GetSymbols[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := GetSymbols(); len(got) != 0 {
		t.Errorf("GetSymbols() = %v, want empty", got)
	}
	if got := GetSymbols(UnitWidth, UnitHeight, UnitViewWidth, UnitViewHeight); len(got) != 4 || got[0] != "w" || got[1] != "h" || got[2] != "vw" || got[3] != "vh" {
		t.Errorf("GetSymbols = %v", got)
	}
	// UnitAuto has no symbol (Python raises KeyError).
	if got := GetSymbols(UnitAuto); len(got) != 1 || got[0] != "" {
		t.Errorf("GetSymbols(UnitAuto) = %v, want [\"\"]", got)
	}
}

func TestPercentageStringToFloat(t *testing.T) {
	tests := []struct {
		input   string
		want    float64
		wantNaN bool
		wantInf int // 0 = finite, 1 = +Inf, -1 = -Inf
		wantErr string
	}{
		{input: "20%", want: 0.2},
		{input: " 20% ", want: 0.2},
		{input: "200%", want: 1.0},
		{input: "-5%", want: 0.0},
		{input: "0.5", want: 0.5},
		{input: " 1.5 ", want: 1.5},
		{input: "50", want: 50},
		{input: "inf", wantInf: 1},
		{input: "nan", wantNaN: true},
		{input: "%", wantErr: "could not convert string to float: ''"},
		{input: "abc", wantErr: "could not convert string to float: 'abc'"},
		{input: "1_0", want: 10},
		{input: "", wantErr: "could not convert string to float: ''"},
		{input: "100%%", wantErr: "could not convert string to float: '100%'"},
		{input: " %", wantErr: "could not convert string to float: ''"},
		{input: "20 %", want: 0.2},
		{input: "-0%", want: math.Copysign(0, -1)},
		{input: "0%", want: 0},
		{input: "100%", want: 1},
		{input: "1e2%", want: 1},
		{input: "+5%", want: 0.05},
		{input: "1e-1", want: 0.1},
		{input: "inf%", want: 1},
		{input: "nan%", wantNaN: true},
		{input: "Infinity", wantInf: 1},
		{input: "１２%", want: 0.12},
		{input: "12.5%", want: 0.125},
		{input: "-200%", want: 0},
		{input: "1,5", wantErr: "could not convert string to float: '1,5'"},
		{input: "0x10", wantErr: "could not convert string to float: '0x10'"},
		{input: "0x1p4", wantErr: "could not convert string to float: '0x1p4'"},
		{input: "20% ", want: 0.2},
		{input: "+nan", wantNaN: true},
		{input: "-nan", wantNaN: true},
		{input: "1e999", wantInf: 1},
		{input: "1e-999", want: 0},
		{input: "1__0", wantErr: "could not convert string to float: '1__0'"},
		{input: "1e", wantErr: "could not convert string to float: '1e'"},
		{input: "12é", wantErr: "could not convert string to float: '12é'"},
		{input: "1٢", want: 12},
		{input: "+١٢", want: 12},
		{input: "-１２.５%", want: 0},
		{input: "\x1c20%\x1c", want: 0.2},
		{input: "\x1f1.5\x1f", want: 1.5},
		{input: "\u00851\u0085", want: 1},
		{input: "\u00a020%\u00a0", want: 0.2},
		{input: "\u200320%\u2003", want: 0.2},
	}
	for _, test := range tests {
		t.Run(fmt.Sprintf("%q", test.input), func(t *testing.T) {
			got, err := PercentageStringToFloat(test.input)
			if test.wantErr != "" {
				if err == nil {
					t.Fatalf("PercentageStringToFloat(%q) = %v, expected error", test.input, got)
				}
				if err.Error() != test.wantErr {
					t.Errorf("error = %q, want %q", err.Error(), test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("PercentageStringToFloat(%q) error: %v", test.input, err)
			}
			switch {
			case test.wantNaN:
				if !math.IsNaN(got) {
					t.Errorf("got %v, want NaN", got)
				}
			case test.wantInf > 0:
				if !math.IsInf(got, 1) {
					t.Errorf("got %v, want +Inf", got)
				}
			case test.wantInf < 0:
				if !math.IsInf(got, -1) {
					t.Errorf("got %v, want -Inf", got)
				}
			default:
				if got != test.want || math.Signbit(got) != math.Signbit(test.want) {
					t.Errorf("got %v, want %v", got, test.want)
				}
			}
		})
	}
}

func TestScalarErrorTypes(t *testing.T) {
	base := NewScalarError("base message")
	if base.Error() != "base message" {
		t.Errorf("ScalarError.Error() = %q", base.Error())
	}
	resolve := NewScalarResolveError("resolve message")
	if resolve.Error() != "resolve message" {
		t.Errorf("ScalarResolveError.Error() = %q", resolve.Error())
	}
	if resolve.Message != "resolve message" {
		t.Errorf("promoted Message = %q", resolve.Message)
	}
	parse := NewScalarParseError("parse message")
	if parse.Error() != "parse message" {
		t.Errorf("ScalarParseError.Error() = %q", parse.Error())
	}
	if parse.Message != "parse message" {
		t.Errorf("promoted Message = %q", parse.Message)
	}

	var err error = parse
	var gotParse *ScalarParseError
	if !errors.As(err, &gotParse) || gotParse != parse {
		t.Errorf("errors.As failed for ScalarParseError")
	}
	var gotBase *ScalarError
	if !errors.As(err, &gotBase) || gotBase.Message != "parse message" {
		t.Errorf("errors.As failed for embedded ScalarError")
	}
	var gotResolve *ScalarResolveError
	if errors.As(err, &gotResolve) {
		t.Errorf("ScalarParseError should not match ScalarResolveError")
	}

	err = resolve
	if !errors.As(err, &gotBase) || gotBase.Message != "resolve message" {
		t.Errorf("errors.As failed for embedded ScalarError of resolve error")
	}
}

func TestScalarPyReprString(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"", "''"},
		{"abc", "'abc'"},
		{"a'b", `"a'b"`},
		{`a"b`, `'a"b'`},
		{`a'b"c`, `'a\'b"c'`},
		{`a\b`, `'a\\b'`},
		{"a\tb", `'a\tb'`},
		{"a\nb", `'a\nb'`},
		{"a\rb", `'a\rb'`},
		{"a\x01b", `'a\x01b'`},
		{"a\x00b", `'a\x00b'`},
		{"\x7f", `'\x7f'`},
		{"a\u00a0b", `'a\xa0b'`},
		{"a\u00adb", `'a\xadb'`},
		{"\u2028", `'\u2028'`},
		{"café", "'café'"},
		{"上", "'上'"},
		{"😀", "'😀'"},
		{"\U000E0001", `'\U000e0001'`},
		{"\xff", `'\xff'`},
	}
	for _, test := range tests {
		if got := scalarPyReprString(test.input); got != test.want {
			t.Errorf("scalarPyReprString(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestScalarFormatFloat(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{1.5, "1.5"},
		{-1.5, "-1.5"},
		{0.0001, "0.0001"},
		{0.00001, "1e-05"},
		{1e-5, "1e-05"},
		{1.5e-5, "1.5e-05"},
		{1e15, "1000000000000000.0"},
		{1e16, "1e+16"},
		{1e100, "1e+100"},
		{1.5e100, "1.5e+100"},
		{1e-100, "1e-100"},
		{math.NaN(), "nan"},
		{math.Inf(1), "inf"},
		{math.Inf(-1), "-inf"},
	}
	for _, test := range tests {
		if got := scalarFormatFloat(test.value); got != test.want {
			t.Errorf("scalarFormatFloat(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestScalarFormatInt(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{1, "1"},
		{-1, "-1"},
		{1e20, "100000000000000000000"},
		{1e16 + 2, "10000000000000002"},
		{-42, "-42"},
	}
	for _, test := range tests {
		if got := scalarFormatInt(test.value); got != test.want {
			t.Errorf("scalarFormatInt(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestScalarIsInteger(t *testing.T) {
	tests := []struct {
		value float64
		want  bool
	}{
		{0, true},
		{math.Copysign(0, -1), true},
		{1, true},
		{-5, true},
		{1e20, true},
		{1.5, false},
		{math.NaN(), false},
		{math.Inf(1), false},
		{math.Inf(-1), false},
	}
	for _, test := range tests {
		if got := scalarIsInteger(test.value); got != test.want {
			t.Errorf("scalarIsInteger(%v) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestScalarDigitValue(t *testing.T) {
	tests := []struct {
		r    rune
		want int
	}{
		{'0', 0},
		{'9', 9},
		{'a', -1},
		{' ', -1},
		{'٠', 0},
		{'٩', 9},
		{'０', 0},
		{'９', 9},
		{'०', 0},
		{'९', 9},
		{'𝟘', 0},
		{'𝟡', 9},
		{'²', -1},
		{'Ⅻ', -1},
		{'😀', -1},
	}
	for _, test := range tests {
		if got := scalarDigitValue(test.r); got != test.want {
			t.Errorf("scalarDigitValue(%q) = %d, want %d", test.r, got, test.want)
		}
	}
}

func TestScalarRoundHalfEven(t *testing.T) {
	tests := []struct {
		rat  *big.Rat
		want string
	}{
		{scalarTestRat(5, 2), "2"},
		{scalarTestRat(7, 2), "4"},
		{scalarTestRat(-5, 2), "-2"},
		{scalarTestRat(-7, 2), "-4"},
		{scalarTestRat(1, 2), "0"},
		{scalarTestRat(-1, 2), "0"},
		{scalarTestRat(3, 2), "2"},
		{scalarTestRat(-3, 2), "-2"},
		{scalarTestRat(0, 1), "0"},
		{scalarTestRat(40, 2), "20"},
		{scalarTestRat(-40, 2), "-20"},
		{scalarTestRat(4001, 2), "2000"},
		{scalarTestRat(-4001, 2), "-2000"},
		{scalarTestRat(4003, 2), "2002"},
		{scalarTestRat(-4003, 2), "-2002"},
	}
	for _, test := range tests {
		if got := scalarRoundHalfEven(test.rat).String(); got != test.want {
			t.Errorf("scalarRoundHalfEven(%s) = %s, want %s", test.rat.RatString(), got, test.want)
		}
	}
}

func TestScalarBigIntToInt(t *testing.T) {
	tests := []struct {
		value *big.Int
		want  int
	}{
		{big.NewInt(0), 0},
		{big.NewInt(42), 42},
		{big.NewInt(-42), -42},
		{new(big.Int).Lsh(big.NewInt(1), 200), math.MaxInt},
		{new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 200)), math.MinInt},
	}
	for _, test := range tests {
		if got := scalarBigIntToInt(test.value); got != test.want {
			t.Errorf("scalarBigIntToInt(%s) = %d, want %d", test.value, got, test.want)
		}
	}
}

func TestCSSLocationString(t *testing.T) {
	tests := []struct {
		location CSSLocation
		want     string
	}{
		{CSSLocation{Path: "foo.tcss", Variable: ""}, "('foo.tcss', '')"},
		{CSSLocation{Path: "", Variable: ""}, "('', '')"},
		{CSSLocation{Path: "/tmp/a.tcss", Variable: "Widget.DEFAULT_CSS"}, "('/tmp/a.tcss', 'Widget.DEFAULT_CSS')"},
	}
	for _, test := range tests {
		if got := test.location.String(); got != test.want {
			t.Errorf("CSSLocation%+v.String() = %q, want %q", test.location, got, test.want)
		}
	}
}

// ---------------------------------------------------------------------------
// CSS types (css/types.py)
// ---------------------------------------------------------------------------

func TestCSSTypesLiterals(t *testing.T) {
	dockEdges := []DockEdge{DockEdgeNone, DockEdgeTop, DockEdgeRight, DockEdgeBottom, DockEdgeLeft}
	wantDock := []string{"none", "top", "right", "bottom", "left"}
	if len(dockEdges) != len(wantDock) {
		t.Fatalf("dock edge count = %d, want %d", len(dockEdges), len(wantDock))
	}
	for i, edge := range dockEdges {
		if string(edge) != wantDock[i] {
			t.Errorf("dock edge %d = %q, want %q", i, edge, wantDock[i])
		}
	}

	edgeTypes := map[EdgeType]string{
		EdgeTypeEmpty: "", EdgeTypeAscii: "ascii", EdgeTypeNone: "none", EdgeTypeHidden: "hidden",
		EdgeTypeBlank: "blank", EdgeTypeRound: "round", EdgeTypeSolid: "solid", EdgeTypeThick: "thick",
		EdgeTypeBlock: "block", EdgeTypeDouble: "double", EdgeTypeDashed: "dashed", EdgeTypeHeavy: "heavy",
		EdgeTypeInner: "inner", EdgeTypeOuter: "outer", EdgeTypeHkey: "hkey", EdgeTypeVkey: "vkey",
		EdgeTypeTall: "tall", EdgeTypeTab: "tab", EdgeTypePanel: "panel", EdgeTypeWide: "wide",
	}
	if len(edgeTypes) != 20 {
		t.Errorf("edge type count = %d, want 20", len(edgeTypes))
	}
	for edge, want := range edgeTypes {
		if string(edge) != want {
			t.Errorf("edge type %q != %q", edge, want)
		}
	}
	// Every non-empty edge type except hidden is a valid border type.
	for edge := range edgeTypes {
		if edge == "" || edge == EdgeTypeHidden {
			continue
		}
		if _, ok := ValidBorder[string(edge)]; !ok {
			t.Errorf("border type %q missing from ValidBorder", edge)
		}
	}
	// Every border type except the empty string has a constant.
	for border := range ValidBorder {
		found := false
		for edge := range edgeTypes {
			if string(edge) == border {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ValidBorder value %q has no EdgeType constant", border)
		}
	}

	visibilities := map[Visibility]string{
		VisibilityVisible: "visible", VisibilityHidden: "hidden",
		VisibilityInitial: "initial", VisibilityInherit: "inherit",
	}
	for visibility, want := range visibilities {
		if string(visibility) != want {
			t.Errorf("visibility %q != %q", visibility, want)
		}
	}

	displays := map[Display]string{DisplayBlock: "block", DisplayNone: "none"}
	for display, want := range displays {
		if string(display) != want {
			t.Errorf("display %q != %q", display, want)
		}
	}

	horizontal := map[AlignHorizontal]string{
		AlignHorizontalLeft: "left", AlignHorizontalCenter: "center", AlignHorizontalRight: "right",
	}
	for value, want := range horizontal {
		if string(value) != want {
			t.Errorf("horizontal alignment %q != %q", value, want)
		}
	}

	vertical := map[AlignVertical]string{
		AlignVerticalTop: "top", AlignVerticalMiddle: "middle", AlignVerticalBottom: "bottom",
	}
	for value, want := range vertical {
		if string(value) != want {
			t.Errorf("vertical alignment %q != %q", value, want)
		}
	}

	gutters := map[ScrollbarGutter]string{ScrollbarGutterAuto: "auto", ScrollbarGutterStable: "stable"}
	for value, want := range gutters {
		if string(value) != want {
			t.Errorf("scrollbar gutter %q != %q", value, want)
		}
	}

	boxSizings := map[BoxSizing]string{BoxSizingBorderBox: "border-box", BoxSizingContentBox: "content-box"}
	for value, want := range boxSizings {
		if string(value) != want {
			t.Errorf("box sizing %q != %q", value, want)
		}
	}

	overflows := map[Overflow]string{OverflowScroll: "scroll", OverflowHidden: "hidden", OverflowAuto: "auto"}
	for value, want := range overflows {
		if string(value) != want {
			t.Errorf("overflow %q != %q", value, want)
		}
	}

	textAligns := map[TextAlign]string{
		TextAlignLeft: "left", TextAlignStart: "start", TextAlignCenter: "center",
		TextAlignRight: "right", TextAlignEnd: "end", TextAlignJustify: "justify",
	}
	if len(textAligns) != 6 {
		t.Errorf("text align count = %d, want 6", len(textAligns))
	}
	for value, want := range textAligns {
		if string(value) != want {
			t.Errorf("text align %q != %q", value, want)
		}
	}

	overlays := map[Overlay]string{OverlayNone: "none", OverlayScreen: "screen"}
	for value, want := range overlays {
		if string(value) != want {
			t.Errorf("overlay %q != %q", value, want)
		}
	}

	positions := map[Position]string{PositionRelative: "relative", PositionAbsolute: "absolute"}
	for value, want := range positions {
		if string(value) != want {
			t.Errorf("position %q != %q", value, want)
		}
	}

	textWraps := map[TextWrap]string{TextWrapWrap: "wrap", TextWrapNoWrap: "nowrap"}
	for value, want := range textWraps {
		if string(value) != want {
			t.Errorf("text wrap %q != %q", value, want)
		}
	}

	textOverflows := map[TextOverflow]string{
		TextOverflowClip: "clip", TextOverflowFold: "fold", TextOverflowEllipsis: "ellipsis",
	}
	for value, want := range textOverflows {
		if string(value) != want {
			t.Errorf("text overflow %q != %q", value, want)
		}
	}

	expands := map[Expand]string{ExpandGreedy: "greedy", ExpandExpand: "expand"}
	for value, want := range expands {
		if string(value) != want {
			t.Errorf("expand %q != %q", value, want)
		}
	}
	// Documented upstream inconsistency: types.py says "expand", constants.py
	// validates "optimal".
	if _, ok := ValidExpand["optimal"]; !ok {
		t.Errorf("ValidExpand should contain optimal")
	}
	if _, ok := ValidExpand["expand"]; ok {
		t.Errorf("ValidExpand should not contain expand")
	}

	scrollbarVisibilities := map[ScrollbarVisibility]string{
		ScrollbarVisibilityVisible: "visible", ScrollbarVisibilityHidden: "hidden",
	}
	for value, want := range scrollbarVisibilities {
		if string(value) != want {
			t.Errorf("scrollbar visibility %q != %q", value, want)
		}
	}

	pointers := map[PointerShape]string{
		PointerShapeAlias: "alias", PointerShapeCell: "cell", PointerShapeCopy: "copy",
		PointerShapeCrosshair: "crosshair", PointerShapeDefault: "default",
		PointerShapeEResize: "e-resize", PointerShapeEWResize: "ew-resize",
		PointerShapeGrab: "grab", PointerShapeGrabbing: "grabbing", PointerShapeHelp: "help",
		PointerShapeMove: "move", PointerShapeNResize: "n-resize", PointerShapeNEResize: "ne-resize",
		PointerShapeNESWResize: "nesw-resize", PointerShapeNoDrop: "no-drop",
		PointerShapeNotAllowed: "not-allowed", PointerShapeNSResize: "ns-resize",
		PointerShapeNWResize: "nw-resize", PointerShapeNWSEResize: "nwse-resize",
		PointerShapePointer: "pointer", PointerShapeProgress: "progress",
		PointerShapeSResize: "s-resize", PointerShapeSEResize: "se-resize",
		PointerShapeSWResize: "sw-resize", PointerShapeText: "text",
		PointerShapeVerticalText: "vertical-text", PointerShapeWResize: "w-resize",
		PointerShapeWait: "wait", PointerShapeZoomIn: "zoom-in", PointerShapeZoomOut: "zoom-out",
	}
	if len(pointers) != 30 {
		t.Errorf("pointer shape count = %d, want 30", len(pointers))
	}
	if len(ValidPointer) != len(pointers) {
		t.Errorf("len(ValidPointer) = %d, want %d", len(ValidPointer), len(pointers))
	}
	for pointer, want := range pointers {
		if string(pointer) != want {
			t.Errorf("pointer shape %q != %q", pointer, want)
		}
		if _, ok := ValidPointer[want]; !ok {
			t.Errorf("ValidPointer missing %q", want)
		}
	}
	for name := range ValidPointer {
		found := false
		for _, want := range pointers {
			if want == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ValidPointer value %q has no PointerShape constant", name)
		}
	}
}

func TestCSSConstrainedTypes(t *testing.T) {
	// Constrain is an alias of ConstrainAxis and reuses its constants.
	var constrain = ConstrainNone
	if constrain != "none" {
		t.Errorf("ConstrainNone = %q, want none", constrain)
	}
	if ConstrainInflect != "inflect" || ConstrainInside != "inside" {
		t.Errorf("unexpected constrain constants: %q, %q", ConstrainInflect, ConstrainInside)
	}
	for value := range map[ConstrainAxis]struct{}{ConstrainNone: {}, ConstrainInflect: {}, ConstrainInside: {}} {
		if _, ok := ValidConstrain[string(value)]; !ok {
			t.Errorf("ValidConstrain missing %q", value)
		}
	}
}

func TestCSSTypesEdgeStyle(t *testing.T) {
	style := EdgeStyle{Edge: EdgeTypeSolid, Color: Color{R: 255, A: 1}}
	if style.Edge != "solid" {
		t.Errorf("EdgeStyle.Edge = %q", style.Edge)
	}
	if style.Color != (Color{R: 255, A: 1}) {
		t.Errorf("EdgeStyle.Color = %+v", style.Color)
	}
	defaultStyle := EdgeStyle{}
	if defaultStyle.Edge != EdgeTypeEmpty {
		t.Errorf("zero EdgeStyle.Edge = %q, want empty", defaultStyle.Edge)
	}
}

func TestCSSLocationAsMapKey(t *testing.T) {
	locations := map[CSSLocation]int{
		{Path: "a.tcss", Variable: ""}:           1,
		{Path: "a.tcss", Variable: "Widget.CSS"}: 2,
		{Path: "", Variable: ""}:                 3,
	}
	if locations[CSSLocation{Path: "a.tcss"}] != 1 {
		t.Errorf("CSSLocation equality as map key failed")
	}
	if locations[CSSLocation{Variable: "Widget.CSS", Path: "a.tcss"}] != 2 {
		t.Errorf("CSSLocation field order should not matter")
	}
	if len(locations) != 3 {
		t.Errorf("len(locations) = %d, want 3", len(locations))
	}
}

func TestSpecificityOrdering(t *testing.T) {
	// Compare/Less order specificities lexicographically, as Python tuples do.
	rule := Specificity3{0, 1, 0}
	selector := Specificity3{0, 0, 1}
	id := Specificity3{1, 0, 0}
	if !selector.Less(rule) || !rule.Less(id) || !selector.Less(id) {
		t.Errorf("specificity ordering is not lexicographic")
	}
	if id.Less(selector) || rule.Less(rule) {
		t.Errorf("specificity ordering is not antisymmetric")
	}
	if selector.Compare(rule) != -1 || rule.Compare(id) != -1 || id.Compare(selector) != 1 || rule.Compare(Specificity3{0, 1, 0}) != 0 {
		t.Errorf("specificity Compare results are wrong")
	}
	if rule != (Specificity3{0, 1, 0}) {
		t.Errorf("specificity equality failed")
	}
	if got := (Specificity3{0, 1, 0}).Add(Specificity3{1, 0, 2}); got != (Specificity3{1, 1, 2}) {
		t.Errorf("Specificity3.Add = %v, want [1 1 2]", got)
	}
	six := Specificity6{0, 0, 1, 0, 0, 7}
	if six[2] != 1 || six[5] != 7 {
		t.Errorf("Specificity6 indexing failed: %v", six)
	}
	if !(Specificity6{0, 0, 1, 0, 0, 1}).Less(Specificity6{0, 0, 1, 0, 0, 2}) {
		t.Errorf("Specificity6 ordering failed")
	}
	if got := (Specificity6{0, 0, 1, 0, 0, 1}).Compare(Specificity6{0, 0, 1, 0, 1, 0}); got != -1 {
		t.Errorf("Specificity6.Compare = %d, want -1", got)
	}
	if got := (Specificity6{1, 0, 0, 0, 0, 0}).Compare(Specificity6{0, 9, 9, 9, 9, 9}); got != 1 {
		t.Errorf("Specificity6.Compare = %d, want 1", got)
	}
	if (Specificity6{1, 2, 3, 4, 5, 6}).Compare(Specificity6{1, 2, 3, 4, 5, 6}) != 0 {
		t.Errorf("Specificity6.Compare equal should be 0")
	}
}

// ---------------------------------------------------------------------------
// CSS constants (css/constants.py)
// ---------------------------------------------------------------------------

func scalarTestAssertSet(t *testing.T, name string, got map[string]struct{}, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("len(%s) = %d, want %d", name, len(got), len(want))
	}
	for _, value := range want {
		if _, ok := got[value]; !ok {
			t.Errorf("%s is missing %q", name, value)
		}
	}
}

func TestValidConstants(t *testing.T) {
	scalarTestAssertSet(t, "ValidVisibility", ValidVisibility, []string{"visible", "hidden"})
	scalarTestAssertSet(t, "ValidDisplay", ValidDisplay, []string{"block", "none"})
	scalarTestAssertSet(t, "ValidBorder", ValidBorder, []string{
		"ascii", "blank", "dashed", "double", "heavy", "hidden", "hkey", "inner", "none", "outer",
		"panel", "round", "solid", "tall", "tab", "thick", "block", "vkey", "wide",
	})
	scalarTestAssertSet(t, "ValidEdge", ValidEdge, []string{"top", "right", "bottom", "left", "none"})
	scalarTestAssertSet(t, "ValidLayout", ValidLayout, []string{"vertical", "horizontal", "grid", "stream"})
	scalarTestAssertSet(t, "ValidBoxSizing", ValidBoxSizing, []string{"border-box", "content-box"})
	scalarTestAssertSet(t, "ValidOverflow", ValidOverflow, []string{"scroll", "hidden", "auto"})
	scalarTestAssertSet(t, "ValidAlignHorizontal", ValidAlignHorizontal, []string{"left", "center", "right"})
	scalarTestAssertSet(t, "ValidAlignVertical", ValidAlignVertical, []string{"top", "middle", "bottom"})
	scalarTestAssertSet(t, "ValidPosition", ValidPosition, []string{"relative", "absolute"})
	scalarTestAssertSet(t, "ValidTextAlign", ValidTextAlign, []string{"start", "end", "left", "right", "center", "justify"})
	scalarTestAssertSet(t, "ValidScrollbarGutter", ValidScrollbarGutter, []string{"auto", "stable"})
	scalarTestAssertSet(t, "ValidStyleFlags", ValidStyleFlags, []string{
		"b", "blink", "bold", "dim", "i", "italic", "none", "not", "o", "overline", "reverse",
		"strike", "u", "underline", "uu",
	})
	scalarTestAssertSet(t, "ValidPseudoClasses", ValidPseudoClasses, []string{
		"ansi", "blur", "can-focus", "dark", "disabled", "enabled", "focus-within", "focus",
		"hover", "inline", "light", "nocolor", "first-of-type", "last-of-type", "first-child",
		"last-child", "odd", "even", "empty",
	})
	scalarTestAssertSet(t, "ValidOverlay", ValidOverlay, []string{"none", "screen"})
	scalarTestAssertSet(t, "ValidConstrain", ValidConstrain, []string{"inflect", "inside", "none"})
	scalarTestAssertSet(t, "ValidKeyline", ValidKeyline, []string{"none", "thin", "heavy", "double"})
	scalarTestAssertSet(t, "ValidHatch", ValidHatch, []string{"left", "right", "cross", "vertical", "horizontal"})
	scalarTestAssertSet(t, "ValidTextWrap", ValidTextWrap, []string{"wrap", "nowrap"})
	scalarTestAssertSet(t, "ValidTextOverflow", ValidTextOverflow, []string{"clip", "fold", "ellipsis"})
	scalarTestAssertSet(t, "ValidExpand", ValidExpand, []string{"greedy", "optimal"})
	scalarTestAssertSet(t, "ValidScrollbarVisibility", ValidScrollbarVisibility, []string{"visible", "hidden"})
	scalarTestAssertSet(t, "ValidPointer", ValidPointer, []string{
		"alias", "cell", "copy", "crosshair", "default", "e-resize", "ew-resize", "grab", "grabbing",
		"help", "move", "n-resize", "ne-resize", "nesw-resize", "no-drop", "not-allowed",
		"ns-resize", "nw-resize", "nwse-resize", "pointer", "progress", "s-resize", "se-resize",
		"sw-resize", "text", "vertical-text", "w-resize", "wait", "zoom-in", "zoom-out",
	})
}

func TestHatches(t *testing.T) {
	want := map[string]string{
		"left":       "╲",
		"right":      "╱",
		"cross":      "╳",
		"horizontal": "─",
		"vertical":   "│",
	}
	if len(Hatches) != len(want) {
		t.Errorf("len(Hatches) = %d, want %d", len(Hatches), len(want))
	}
	for name, character := range want {
		if Hatches[name] != character {
			t.Errorf("Hatches[%q] = %q, want %q", name, Hatches[name], character)
		}
	}
	for name := range Hatches {
		if _, ok := ValidHatch[name]; !ok {
			t.Errorf("Hatches key %q missing from ValidHatch", name)
		}
	}
}

// ---------------------------------------------------------------------------
// CSS errors (css/errors.py)
// ---------------------------------------------------------------------------

type scalarTestHelpText struct{ summary string }

func (h *scalarTestHelpText) String() string { return h.summary }

type scalarTestToken struct {
	Name  string
	Value string
}

func TestDeclarationError(t *testing.T) {
	token := scalarTestToken{Name: "scalar", Value: "abc"}
	err := NewDeclarationError("width", token, "bad value")
	if err.Name != "width" {
		t.Errorf("Name = %q", err.Name)
	}
	if err.Token != token {
		t.Errorf("Token = %#v", err.Token)
	}
	if err.Message != "bad value" {
		t.Errorf("Message = %#v", err.Message)
	}
	if err.Error() != "bad value" {
		t.Errorf("Error() = %q", err.Error())
	}

	// Help text messages stringify to their summary, like Python's str(HelpText).
	help := &scalarTestHelpText{summary: "expected a number"}
	helpErr := &DeclarationError{Name: "opacity", Token: token, Message: help}
	if helpErr.Error() != "expected a number" {
		t.Errorf("Error() with Stringer message = %q", helpErr.Error())
	}

	// Errors as messages use their Error() text.
	causeErr := errors.New("boom")
	if got := (&DeclarationError{Message: causeErr}).Error(); got != "boom" {
		t.Errorf("Error() with error message = %q", got)
	}
	// A nil message behaves like Python's str(None).
	if got := (&DeclarationError{}).Error(); got != "None" {
		t.Errorf("Error() with nil message = %q, want None", got)
	}
	// Other values are formatted with fmt.Sprint.
	if got := (&DeclarationError{Message: 12}).Error(); got != "12" {
		t.Errorf("Error() with int message = %q", got)
	}
	var asError error = err
	var target *DeclarationError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for DeclarationError")
	}
}

func TestStyleTypeError(t *testing.T) {
	err := NewStyleTypeError("color must be a str")
	if err.Error() != "color must be a str" {
		t.Errorf("Error() = %q", err.Error())
	}
	var asError error = err
	var target *StyleTypeError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for StyleTypeError")
	}
}

func TestUnresolvedVariableError(t *testing.T) {
	location := CSSLocation{Path: "app.tcss", Variable: "Widget.DEFAULT_CSS"}
	err := NewUnresolvedVariableError(location, "$foo", [2]int{3, 5}, "reference to undefined variable '$foo'")
	if err.Error() != "reference to undefined variable '$foo'" {
		t.Errorf("Error() = %q", err.Error())
	}
	if err.ReadFrom != location || err.Code != "$foo" {
		t.Errorf("fields = %+v", err)
	}
	if err.Start != [2]int{3, 5} {
		t.Errorf("Start = %v", err.Start)
	}
	// end defaults to start.
	if err.End != [2]int{3, 5} {
		t.Errorf("End = %v, want start (3, 5)", err.End)
	}

	withEnd := NewUnresolvedVariableError(location, "$foo", [2]int{3, 5}, "msg", [2]int{3, 8})
	if withEnd.End != [2]int{3, 8} {
		t.Errorf("End = %v, want (3, 8)", withEnd.End)
	}
	if withEnd.Error() != "msg" {
		t.Errorf("Error() = %q", withEnd.Error())
	}

	var asError error = err
	var target *UnresolvedVariableError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for UnresolvedVariableError")
	}
}

func TestStyleValueError(t *testing.T) {
	err := NewStyleValueError("invalid value")
	if err.Error() != "invalid value" {
		t.Errorf("Error() = %q", err.Error())
	}
	if err.HasHelpText() || err.HelpText != nil {
		t.Errorf("unexpected help text: %#v", err.HelpText)
	}

	help := &scalarTestHelpText{summary: "help summary"}
	withHelp := NewStyleValueError("invalid value", help)
	if withHelp.Error() != "invalid value" {
		t.Errorf("Error() = %q", withHelp.Error())
	}
	if !withHelp.HasHelpText() || withHelp.HelpText != help {
		t.Errorf("HelpText = %#v", withHelp.HelpText)
	}

	direct := &StyleValueError{Message: "direct"}
	if direct.Error() != "direct" || direct.HasHelpText() {
		t.Errorf("direct StyleValueError = %q, %v", direct.Error(), direct.HasHelpText())
	}

	var asError error = withHelp
	var target *StyleValueError
	if !errors.As(asError, &target) || target != withHelp {
		t.Errorf("errors.As failed for StyleValueError")
	}
}

func TestStylesheetError(t *testing.T) {
	err := NewStylesheetError("unable to read CSS file 'missing.tcss'")
	if err.Error() != "unable to read CSS file 'missing.tcss'" {
		t.Errorf("Error() = %q", err.Error())
	}
	var asError error = err
	var target *StylesheetError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for StylesheetError")
	}
}

package textual

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"testing"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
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

func scalarTestEqual(a, b txcssscalar.Scalar) bool {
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
		percentUnit []txcssscalar.Unit
		want        txcssscalar.Scalar
	}{
		{name: "cells int", token: "10", want: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "cells float", token: "10.5", want: txcssscalar.Scalar{Value: 10.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "cells negative", token: "-3.25", want: txcssscalar.Scalar{Value: -3.25, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "negative zero", token: "-0", want: txcssscalar.Scalar{Value: math.Copysign(0, -1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "zero", token: "0", want: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "trailing dot", token: "1.", want: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "trailing dot two digits", token: "12.", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "leading zeros", token: "007", want: txcssscalar.Scalar{Value: 7, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "fraction", token: "10fr", want: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}},
		{name: "fraction float", token: "1.5fr", want: txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}},
		{name: "percent", token: "50%", want: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}},
		{name: "percent negative", token: "-5.5%", want: txcssscalar.Scalar{Value: -5.5, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}},
		{name: "width", token: "10w", want: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}},
		{name: "height", token: "10h", want: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}},
		{name: "view width", token: "25vw", want: txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth}},
		{name: "view height", token: "25vh", want: txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewHeight, PercentUnit: txcssscalar.UnitWidth}},
		{name: "auto lower", token: "auto", want: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}},
		{name: "auto upper", token: "AUTO", want: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}},
		{name: "auto mixed", token: "Auto", want: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}},
		{name: "trailing newline cells", token: "12\n", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "trailing newline fraction", token: "12fr\n", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}},
		{name: "dot then unit", token: "5.fr", want: txcssscalar.Scalar{Value: 5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}},
		{name: "dot then vw", token: "5.vw", want: txcssscalar.Scalar{Value: 5, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth}},
		{name: "fullwidth digits", token: "１２", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "arabic indic digits", token: "١٢", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "devanagari digits", token: "१२", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "math bold digits", token: "𝟙𝟚", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "math bold digits fraction", token: "𝟙𝟚fr", want: txcssscalar.Scalar{Value: 12, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}},
		{name: "percent unit height", token: "50%", percentUnit: []txcssscalar.Unit{txcssscalar.UnitHeight}, want: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}},
		{name: "cells percent unit height", token: "10", percentUnit: []txcssscalar.Unit{txcssscalar.UnitHeight}, want: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight}},
		{name: "auto ignores percent unit", token: "auto", percentUnit: []txcssscalar.Unit{txcssscalar.UnitHeight}, want: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}},
		{name: "overflow to infinity", token: "1" + stringRepeat("0", 400), want: txcssscalar.Scalar{Value: math.Inf(1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{name: "negative overflow to infinity", token: "-1" + stringRepeat("0", 400), want: txcssscalar.Scalar{Value: math.Inf(-1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := txcssscalar.ParseScalar(test.token, test.percentUnit...)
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
			_, err := txcssscalar.ParseScalar(test.token)
			if err == nil {
				t.Fatalf("ParseScalar(%q) expected an error", test.token)
			}
			if err.Error() != test.wantMsg {
				t.Errorf("ParseScalar(%q) error = %q, want %q", test.token, err.Error(), test.wantMsg)
			}
			var parseErr *txcssscalar.ScalarParseError
			if !errors.As(err, &parseErr) {
				t.Errorf("error %T is not a *ScalarParseError", err)
			}
			if parseErr.Message != test.wantMsg {
				t.Errorf("parseErr.Message = %q, want %q", parseErr.Message, test.wantMsg)
			}
			// The Python hierarchy: ScalarParseError is a ScalarError.
			var baseErr *txcssscalar.ScalarError
			if !errors.As(err, &baseErr) {
				t.Errorf("error %T does not unwrap to *ScalarError", err)
			}
		})
	}
}

func TestScalarString(t *testing.T) {
	tests := []struct {
		scalar txcssscalar.Scalar
		want   string
	}{
		{txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "10"},
		{txcssscalar.Scalar{Value: 10.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "10.5"},
		{txcssscalar.Scalar{Value: -3.25, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "-3.25"},
		{txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "0"},
		{txcssscalar.Scalar{Value: math.Copysign(0, -1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "0"},
		{txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, "1fr"},
		{txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, "1.5fr"},
		{txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, "50%"},
		{txcssscalar.Scalar{Value: -5.5, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, "-5.5%"},
		{txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, "10w"},
		{txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}, "10h"},
		{txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth}, "25vw"},
		{txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewHeight, PercentUnit: txcssscalar.UnitWidth}, "25vh"},
		{txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}, "auto"},
		{txcssscalar.Scalar{Value: 1000000.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1000000.5"},
		{txcssscalar.Scalar{Value: 0.0001, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "0.0001"},
		{txcssscalar.Scalar{Value: 1e-5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1e-05"},
		{txcssscalar.Scalar{Value: 1.5e-5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1.5e-05"},
		{txcssscalar.Scalar{Value: 1e-7, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1e-07"},
		{txcssscalar.Scalar{Value: 0.30000000000000004, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "0.30000000000000004"},
		{txcssscalar.Scalar{Value: 1234567890123456.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1234567890123456.5"},
		{txcssscalar.Scalar{Value: 1000000000000000.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1000000000000000.5"},
		{txcssscalar.Scalar{Value: 999999999999999.9, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "999999999999999.9"},
		{txcssscalar.Scalar{Value: 0.00012345678901234567, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "0.00012345678901234567"},
		{txcssscalar.Scalar{Value: -0.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "-0.5"},
		{txcssscalar.Scalar{Value: 5e-324, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "5e-324"},
		{txcssscalar.Scalar{Value: 1e16, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "10000000000000000"},
		{txcssscalar.Scalar{Value: 1e16 + 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "10000000000000002"},
		{txcssscalar.Scalar{Value: 1e20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "100000000000000000000"},
		{txcssscalar.Scalar{Value: 9999999999999998.0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "9999999999999998"},
		{txcssscalar.Scalar{Value: math.Inf(1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "inf"},
		{txcssscalar.Scalar{Value: math.Inf(-1), Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, "-inffr"},
		{txcssscalar.Scalar{Value: math.NaN(), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "nan"},
		{txcssscalar.Scalar{Value: math.NaN(), Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, "nan%"},
	}
	for _, test := range tests {
		if got := test.scalar.String(); got != test.want {
			t.Errorf("Scalar%+v.String() = %q, want %q", test.scalar, got, test.want)
		}
	}
}

func TestScalarProperties(t *testing.T) {
	cells := txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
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

	fraction := txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}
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

	percent := txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}
	if !percent.IsPercent() || percent.IsCells() || percent.IsFraction() || percent.IsAuto() {
		t.Errorf("percent scalar predicate flags are wrong: %+v", percent)
	}
	if percent.Symbol() != "%" {
		t.Errorf("percent.Symbol() = %q, want %q", percent.Symbol(), "%")
	}

	auto := txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}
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
	negative := txcssscalar.Scalar{Value: -10.7, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
	if value, ok := negative.Cells(); !ok || value != -10 {
		t.Errorf("negative.Cells() = %d, %v; want -10, true", value, ok)
	}
	negativeFraction := txcssscalar.Scalar{Value: -2.9, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}
	if value, ok := negativeFraction.Fraction(); !ok || value != -2 {
		t.Errorf("negativeFraction.Fraction() = %d, %v; want -2, true", value, ok)
	}
	// NaN/infinity are safe to convert.
	if value, ok := (txcssscalar.Scalar{Value: math.NaN(), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}).Cells(); !ok || value != 0 {
		t.Errorf("NaN.Cells() = %d, %v; want 0, true", value, ok)
	}
	if value, ok := (txcssscalar.Scalar{Value: math.Inf(1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}).Cells(); !ok || value != math.MaxInt {
		t.Errorf("Inf.Cells() = %d, %v; want MaxInt, true", value, ok)
	}
	if value, ok := (txcssscalar.Scalar{Value: math.Inf(-1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}).Cells(); !ok || value != math.MinInt {
		t.Errorf("-Inf.Cells() = %d, %v; want MinInt, true", value, ok)
	}
}

func TestNewScalar(t *testing.T) {
	scalar := txcssscalar.NewScalar(2.5, txcssscalar.UnitFraction, txcssscalar.UnitHeight)
	want := txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitHeight}
	if scalar != want {
		t.Errorf("NewScalar = %+v, want %+v", scalar, want)
	}
}

func TestScalarFromNumber(t *testing.T) {
	got := txcssscalar.ScalarFromNumber(3)
	want := txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
	if got != want {
		t.Errorf("ScalarFromNumber(3) = %+v, want %+v", got, want)
	}
	if got := txcssscalar.ScalarFromNumber(2.5); got != (txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("ScalarFromNumber(2.5) = %+v", got)
	}
}

func TestScalarCopyWith(t *testing.T) {
	original := txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitCells}

	if got := original.CopyWith(txcssscalar.WithScalarValue(2)); got != (txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitCells}) {
		t.Errorf("CopyWith(value) = %+v", got)
	}
	if got := original.CopyWith(txcssscalar.WithScalarUnit(txcssscalar.UnitWidth)); got != (txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitCells}) {
		t.Errorf("CopyWith(unit) = %+v", got)
	}
	if got := original.CopyWith(txcssscalar.WithScalarPercentUnit(txcssscalar.UnitFraction)); got != (txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitFraction}) {
		t.Errorf("CopyWith(percent_unit) = %+v", got)
	}
	if got := original.CopyWith(); got != original {
		t.Errorf("CopyWith() = %+v, want %+v", got, original)
	}
	if got := original.CopyWith(txcssscalar.WithScalarValue(5), txcssscalar.WithScalarUnit(txcssscalar.UnitWidth), txcssscalar.WithScalarPercentUnit(txcssscalar.UnitHeight)); got != (txcssscalar.Scalar{Value: 5, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitHeight}) {
		t.Errorf("CopyWith(all) = %+v", got)
	}
	if got := original.CopyWith(nil, txcssscalar.WithScalarValue(2)); got != (txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitCells}) {
		t.Errorf("CopyWith(nil, value) = %+v", got)
	}
	if original != (txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitCells}) {
		t.Errorf("CopyWith mutated the original: %+v", original)
	}
}

func TestScalarResolve(t *testing.T) {
	size := txgeom.Size{Width: 20, Height: 10}
	viewport := txgeom.Size{Width: 80, Height: 24}
	tests := []struct {
		name         string
		scalar       txcssscalar.Scalar
		fractionUnit *big.Rat
		want         string
	}{
		{name: "cells", scalar: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, want: "10"},
		{name: "cells float", scalar: txcssscalar.Scalar{Value: 10.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, want: "21/2"},
		{name: "cells negative", scalar: txcssscalar.Scalar{Value: -3.25, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, want: "-13/4"},
		{name: "fraction default", scalar: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, want: "1"},
		{name: "fraction explicit", scalar: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fractionUnit: scalarTestRat(3, 1), want: "3"},
		{name: "fraction 2.5 * 3/2", scalar: txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fractionUnit: scalarTestRat(3, 2), want: "15/4"},
		{name: "fraction zero", scalar: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fractionUnit: scalarTestRat(5, 1), want: "0"},
		{name: "fraction negative value", scalar: txcssscalar.Scalar{Value: -1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fractionUnit: scalarTestRat(5, 1), want: "-5"},
		{name: "fraction zero unit behaves as one", scalar: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fractionUnit: scalarTestRat(0, 1), want: "1"},
		{name: "fraction negative unit", scalar: txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fractionUnit: scalarTestRat(-1, 2), want: "-1"},
		{name: "percent width", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, want: "10"},
		{name: "percent height", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}, want: "5"},
		{name: "percent cells", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitCells}, want: "50"},
		{name: "percent fraction", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitFraction}, fractionUnit: scalarTestRat(3, 1), want: "150"},
		{name: "percent view width", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitViewWidth}, want: "40"},
		{name: "percent view height", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitViewHeight}, want: "12"},
		{name: "width", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, want: "10"},
		{name: "height", scalar: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}, want: "5"},
		{name: "view width", scalar: txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth}, want: "20"},
		{name: "view height", scalar: txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewHeight, PercentUnit: txcssscalar.UnitWidth}, want: "6"},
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
	size := txgeom.Size{Width: 21, Height: 11}
	viewport := txgeom.Size{Width: 81, Height: 25}
	tests := []struct {
		scalar txcssscalar.Scalar
		want   string
		wantIn int
		wantRd int
	}{
		{txcssscalar.Scalar{Value: 13, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, "273/100", 2, 3},
		{txcssscalar.Scalar{Value: 13, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}, "143/100", 1, 1},
		{txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, "693/100", 6, 7},
		{txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}, "363/100", 3, 4},
		{txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth}, "2673/100", 26, 27},
		{txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitViewHeight, PercentUnit: txcssscalar.UnitWidth}, "33/4", 8, 8},
		{txcssscalar.Scalar{Value: -2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "-5/2", -2, -2},
		{txcssscalar.Scalar{Value: -3.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "-7/2", -3, -4},
		{txcssscalar.Scalar{Value: 0.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "1/2", 0, 0},
		{txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "3/2", 1, 2},
		{txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "5/2", 2, 2},
		{txcssscalar.Scalar{Value: 3.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "7/2", 3, 4},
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
	got, err := (txcssscalar.Scalar{Value: 0.1, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}).Resolve(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatalf("Resolve(0.1w) error: %v", err)
	}
	want := new(big.Rat).Mul(scalarTestRat(3602879701896397, 36028797018963968), scalarTestRat(20, 100))
	if got.Cmp(want) != 0 {
		t.Errorf("Resolve(0.1w) = %s, want %s", got.RatString(), want.RatString())
	}
}

func TestScalarResolveIntFloatRound(t *testing.T) {
	size := txgeom.Size{Width: 21, Height: 11}
	viewport := txgeom.Size{Width: 81, Height: 25}
	tests := []struct {
		scalar    txcssscalar.Scalar
		fraction  *big.Rat
		wantInt   int
		wantRound int
		wantFloat float64
	}{
		{scalar: txcssscalar.Scalar{Value: 13, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, wantInt: 2, wantRound: 3, wantFloat: 2.73},
		{scalar: txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}, wantInt: 3, wantRound: 4, wantFloat: 3.63},
		{scalar: txcssscalar.Scalar{Value: -2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantInt: -2, wantRound: -2, wantFloat: -2.5},
		{scalar: txcssscalar.Scalar{Value: -3.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantInt: -3, wantRound: -4, wantFloat: -3.5},
		{scalar: txcssscalar.Scalar{Value: 0.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantInt: 0, wantRound: 0, wantFloat: 0.5},
		{scalar: txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantInt: 1, wantRound: 2, wantFloat: 1.5},
		{scalar: txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantInt: 2, wantRound: 2, wantFloat: 2.5},
		{scalar: txcssscalar.Scalar{Value: 3.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantInt: 3, wantRound: 4, wantFloat: 3.5},
		{scalar: txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, fraction: scalarTestRat(3, 2), wantInt: 3, wantRound: 4, wantFloat: 3.75},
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
	size := txgeom.Size{Width: 20, Height: 10}
	viewport := txgeom.Size{Width: 80, Height: 24}
	tests := []struct {
		name    string
		scalar  txcssscalar.Scalar
		wantMsg string
	}{
		{name: "auto", scalar: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}, wantMsg: "expected dimensions; found 'auto'"},
		{name: "percent of percent", scalar: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitPercent}, wantMsg: "expected dimensions; found '10%'"},
		{name: "percent of auto", scalar: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitAuto}, wantMsg: "expected dimensions; found '10%'"},
		{name: "auto with value", scalar: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "expected dimensions; found 'auto'"},
		{name: "unknown unit", scalar: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.Unit(99), PercentUnit: txcssscalar.UnitWidth}, wantMsg: "expected dimensions; found '10'"},
		{name: "zero unit", scalar: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.Unit(0), PercentUnit: txcssscalar.UnitWidth}, wantMsg: "expected dimensions; found '10'"},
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
			var resolveErr *txcssscalar.ScalarResolveError
			if !errors.As(err, &resolveErr) {
				t.Errorf("error %T is not a *ScalarResolveError", err)
			}
			var baseErr *txcssscalar.ScalarError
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
	size := txgeom.Size{Width: 20, Height: 10}
	viewport := txgeom.Size{Width: 80, Height: 24}
	tests := []struct {
		name    string
		scalar  txcssscalar.Scalar
		wantMsg string
	}{
		{name: "cells infinity", scalar: txcssscalar.Scalar{Value: math.Inf(1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "cells negative infinity", scalar: txcssscalar.Scalar{Value: math.Inf(-1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "width infinity", scalar: txcssscalar.Scalar{Value: math.Inf(1), Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "fraction infinity", scalar: txcssscalar.Scalar{Value: math.Inf(1), Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "cannot convert Infinity to integer ratio"},
		{name: "cells nan", scalar: txcssscalar.Scalar{Value: math.NaN(), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "cannot convert NaN to integer ratio"},
		{name: "width nan", scalar: txcssscalar.Scalar{Value: math.NaN(), Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, wantMsg: "cannot convert NaN to integer ratio"},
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
			var resolveErr *txcssscalar.ScalarResolveError
			if errors.As(err, &resolveErr) {
				t.Errorf("non-finite error should not be a *ScalarResolveError")
			}
		})
	}
}

func TestResolveHelpers(t *testing.T) {
	size := txgeom.Size{Width: 20, Height: 10}
	viewport := txgeom.Size{Width: 80, Height: 24}
	fractionUnit := scalarTestRat(3, 2)

	tests := []struct {
		name  string
		fn    txcssscalar.ScalarResolver
		value float64
		fu    *big.Rat
		want  string
	}{
		{name: "cells", fn: txcssscalar.ResolveCells, value: 10, want: "10"},
		{name: "cells fraction value", fn: txcssscalar.ResolveCells, value: 10.5, want: "21/2"},
		{name: "fraction", fn: txcssscalar.ResolveFraction, value: 2, fu: fractionUnit, want: "3"},
		{name: "fraction nil unit", fn: txcssscalar.ResolveFraction, value: 2, want: "2"},
		{name: "fraction zero unit stays zero", fn: txcssscalar.ResolveFraction, value: 2, fu: scalarTestRat(0, 1), want: "0"},
		{name: "width", fn: txcssscalar.ResolveWidth, value: 50, want: "10"},
		{name: "width odd", fn: txcssscalar.ResolveWidth, value: 33, want: "33/5"},
		{name: "height", fn: txcssscalar.ResolveHeight, value: 50, want: "5"},
		{name: "height 12", fn: txcssscalar.ResolveHeight, value: 12, want: "6/5"},
		{name: "view width", fn: txcssscalar.ResolveViewWidth, value: 25, want: "20"},
		{name: "view height", fn: txcssscalar.ResolveViewHeight, value: 25, want: "6"},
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
	if len(txcssscalar.ResolveMap) != 6 {
		t.Errorf("len(ResolveMap) = %d, want 6", len(txcssscalar.ResolveMap))
	}
	for _, unit := range []txcssscalar.Unit{txcssscalar.UnitCells, txcssscalar.UnitFraction, txcssscalar.UnitWidth, txcssscalar.UnitHeight, txcssscalar.UnitViewWidth, txcssscalar.UnitViewHeight} {
		if _, ok := txcssscalar.ResolveMap[unit]; !ok {
			t.Errorf("ResolveMap is missing %v", unit)
		}
	}
	for _, unit := range []txcssscalar.Unit{txcssscalar.UnitPercent, txcssscalar.UnitAuto, txcssscalar.Unit(0), txcssscalar.Unit(99)} {
		if _, ok := txcssscalar.ResolveMap[unit]; ok {
			t.Errorf("ResolveMap should not contain %v", unit)
		}
	}
}

func TestResolveHelpersNonFinite(t *testing.T) {
	size := txgeom.Size{Width: 20, Height: 10}
	viewport := txgeom.Size{Width: 80, Height: 24}
	for _, fn := range []txcssscalar.ScalarResolver{txcssscalar.ResolveCells, txcssscalar.ResolveFraction, txcssscalar.ResolveWidth, txcssscalar.ResolveHeight, txcssscalar.ResolveViewWidth, txcssscalar.ResolveViewHeight} {
		if _, err := fn(math.Inf(1), size, viewport, nil); err == nil {
			t.Errorf("resolver should reject infinity")
		}
		if _, err := fn(math.NaN(), size, viewport, nil); err == nil {
			t.Errorf("resolver should reject NaN")
		}
	}
	// fractionUnit is not mutated.
	unit := scalarTestRat(3, 2)
	if _, err := txcssscalar.ResolveFraction(2, size, viewport, unit); err != nil {
		t.Fatalf("ResolveFraction error: %v", err)
	}
	if unit.RatString() != "3/2" {
		t.Errorf("fractionUnit was mutated: %s", unit.RatString())
	}
}

func TestScalarResolveSaturation(t *testing.T) {
	size := txgeom.Size{Width: 20, Height: 10}
	viewport := txgeom.Size{Width: 80, Height: 24}
	huge := txcssscalar.Scalar{Value: 1e300, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
	if got, err := huge.ResolveInt(size, viewport); err != nil || got != math.MaxInt {
		t.Errorf("ResolveInt(1e300) = %d, %v; want MaxInt", got, err)
	}
	if got, err := huge.ResolveRound(size, viewport); err != nil || got != math.MaxInt {
		t.Errorf("ResolveRound(1e300) = %d, %v; want MaxInt", got, err)
	}
	negative := txcssscalar.Scalar{Value: -1e300, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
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
	if got, err := (txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}).ResolveFloat(size, viewport, hugeUnit); err != nil || !math.IsInf(got, 1) {
		t.Errorf("ResolveFloat(huge fraction unit) = %v, %v; want +Inf", got, err)
	}
}

func TestScalarOffsetFromOffset(t *testing.T) {
	got := txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 3, Y: -4})
	want := txcssscalar.ScalarOffset{
		X: txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		Y: txcssscalar.Scalar{Value: -4, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
	}
	if got != want {
		t.Errorf("ScalarOffsetFromOffset = %+v, want %+v", got, want)
	}
	if got.String() != "<ScalarOffset '3' '-4'>" {
		t.Errorf("String() = %q", got.String())
	}
	origin := txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{})
	if !origin.IsZero() {
		t.Errorf("origin offset should be zero")
	}
	if origin.Bool() {
		t.Errorf("origin offset should be falsey")
	}
}

func TestScalarOffsetNull(t *testing.T) {
	want := txcssscalar.ScalarOffset{
		X: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		Y: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
	}
	if txcssscalar.NullScalar != want {
		t.Errorf("NullScalar = %+v, want %+v", txcssscalar.NullScalar, want)
	}
	if txcssscalar.NullScalarOffset() != want {
		t.Errorf("NullScalarOffset() = %+v", txcssscalar.NullScalarOffset())
	}
	if (txcssscalar.ScalarOffset{}).Null() != want {
		t.Errorf("ScalarOffset.Null() = %+v", (txcssscalar.ScalarOffset{}).Null())
	}
	if txcssscalar.NullScalar.String() != "<ScalarOffset '0' '0'>" {
		t.Errorf("NullScalar.String() = %q", txcssscalar.NullScalar.String())
	}
	if !txcssscalar.NullScalar.IsZero() || txcssscalar.NullScalar.Bool() {
		t.Errorf("NullScalar should be zero/falsey")
	}
	if got := txcssscalar.NewScalarOffset(txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight}); got.X.Value != 1 || got.Y.Value != 2 {
		t.Errorf("NewScalarOffset = %+v", got)
	}
}

func TestScalarOffsetBool(t *testing.T) {
	tests := []struct {
		name   string
		offset txcssscalar.ScalarOffset
		want   bool
	}{
		{name: "zero", offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}, want: false},
		{name: "negative zero", offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: math.Copysign(0, -1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: math.Copysign(0, -1), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}, want: false},
		{name: "x only", offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}, want: true},
		{name: "y only", offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: -1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}, want: true},
		{name: "both", offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}, want: true},
		{name: "nan is truthy", offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: math.NaN(), Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}, want: true},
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
	size := txgeom.Size{Width: 21, Height: 11}
	viewport := txgeom.Size{Width: 81, Height: 25}
	tests := []struct {
		name   string
		offset txcssscalar.ScalarOffset
		want   txgeom.Offset
	}{
		{
			name:   "cells",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: 1, Y: 2},
		},
		{
			name:   "percent width and height",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}},
			want:   txgeom.Offset{X: 10, Y: 6},
		},
		{
			name:   "fraction uses one",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: 10, Y: 1},
		},
		{
			name:   "width height units",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: 2, Y: 1},
		},
		{
			name:   "view units",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitViewHeight, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: 20, Y: 6},
		},
		{
			name:   "bankers rounding negative",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: -2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: -3.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: -2, Y: -4},
		},
		{
			name:   "bankers rounding positive",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 0.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: 0, Y: 2},
		},
		{
			name:   "bankers rounding positive even",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 3.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
			want:   txgeom.Offset{X: 2, Y: 4},
		},
		{
			name:   "percent of odd size",
			offset: txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 33, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}},
			want:   txgeom.Offset{X: 7, Y: 4},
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
	offset := txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}, Y: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}
	_, err := offset.Resolve(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 80, Height: 24})
	if err == nil {
		t.Fatalf("expected error resolving auto offset")
	}
	if err.Error() != "expected dimensions; found 'auto'" {
		t.Errorf("error = %q", err.Error())
	}
	var resolveErr *txcssscalar.ScalarResolveError
	if !errors.As(err, &resolveErr) {
		t.Errorf("error %T is not *ScalarResolveError", err)
	}

	offset = txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitPercent}}
	_, err = offset.Resolve(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 80, Height: 24})
	if err == nil || err.Error() != "expected dimensions; found '1%'" {
		t.Errorf("error = %v, want expected dimensions; found '1%%'", err)
	}
}

func TestScalarOffsetString(t *testing.T) {
	offset := txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}}
	if got := offset.String(); got != "<ScalarOffset '1' '2.5%'>" {
		t.Errorf("String() = %q", got)
	}
	auto := txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}, Y: txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}}
	if got := auto.String(); got != "<ScalarOffset 'auto' '10'>" {
		t.Errorf("String() = %q", got)
	}
}

func TestUnitSymbolsAndNames(t *testing.T) {
	if txcssscalar.UnitCells != 1 || txcssscalar.UnitFraction != 2 || txcssscalar.UnitPercent != 3 || txcssscalar.UnitWidth != 4 ||
		txcssscalar.UnitHeight != 5 || txcssscalar.UnitViewWidth != 6 || txcssscalar.UnitViewHeight != 7 || txcssscalar.UnitAuto != 8 {
		t.Errorf("unit numeric values don't match Python's enum")
	}

	wantSymbols := map[txcssscalar.Unit]string{
		txcssscalar.UnitCells:      "",
		txcssscalar.UnitFraction:   "fr",
		txcssscalar.UnitPercent:    "%",
		txcssscalar.UnitWidth:      "w",
		txcssscalar.UnitHeight:     "h",
		txcssscalar.UnitViewWidth:  "vw",
		txcssscalar.UnitViewHeight: "vh",
	}
	if len(txcssscalar.UnitSymbol) != len(wantSymbols) {
		t.Errorf("len(UnitSymbol) = %d, want %d", len(txcssscalar.UnitSymbol), len(wantSymbols))
	}
	for unit, want := range wantSymbols {
		if got := txcssscalar.UnitSymbol[unit]; got != want {
			t.Errorf("UnitSymbol[%v] = %q, want %q", unit, got, want)
		}
		if got := unit.Symbol(); got != want {
			t.Errorf("%v.Symbol() = %q, want %q", unit, got, want)
		}
		if got := txcssscalar.SymbolUnit[want]; got != unit {
			t.Errorf("SymbolUnit[%q] = %v, want %v", want, got, unit)
		}
	}
	if _, ok := txcssscalar.UnitSymbol[txcssscalar.UnitAuto]; ok {
		t.Errorf("UnitSymbol should not contain UnitAuto")
	}
	if len(txcssscalar.SymbolUnit) != len(wantSymbols) {
		t.Errorf("len(SymbolUnit) = %d, want %d", len(txcssscalar.SymbolUnit), len(wantSymbols))
	}

	wantNames := map[txcssscalar.Unit]string{
		txcssscalar.UnitCells:      "CELLS",
		txcssscalar.UnitFraction:   "FRACTION",
		txcssscalar.UnitPercent:    "PERCENT",
		txcssscalar.UnitWidth:      "WIDTH",
		txcssscalar.UnitHeight:     "HEIGHT",
		txcssscalar.UnitViewWidth:  "VIEW_WIDTH",
		txcssscalar.UnitViewHeight: "VIEW_HEIGHT",
		txcssscalar.UnitAuto:       "AUTO",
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
	if got := txcssscalar.Unit(99).Name(); got != "" {
		t.Errorf("Unit(99).Name() = %q, want empty", got)
	}
	if got := txcssscalar.Unit(99).String(); got != "Unit(99)" {
		t.Errorf("Unit(99).String() = %q", got)
	}
	if got := txcssscalar.Unit(0).String(); got != "Unit(0)" {
		t.Errorf("Unit(0).String() = %q", got)
	}
}

func TestGetSymbols(t *testing.T) {
	got := txcssscalar.GetSymbols(txcssscalar.UnitCells, txcssscalar.UnitFraction, txcssscalar.UnitPercent)
	want := []string{"", "fr", "%"}
	if len(got) != len(want) {
		t.Fatalf("GetSymbols = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("GetSymbols[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := txcssscalar.GetSymbols(); len(got) != 0 {
		t.Errorf("GetSymbols() = %v, want empty", got)
	}
	if got := txcssscalar.GetSymbols(txcssscalar.UnitWidth, txcssscalar.UnitHeight, txcssscalar.UnitViewWidth, txcssscalar.UnitViewHeight); len(got) != 4 || got[0] != "w" || got[1] != "h" || got[2] != "vw" || got[3] != "vh" {
		t.Errorf("GetSymbols = %v", got)
	}
	// UnitAuto has no symbol (Python raises KeyError).
	if got := txcssscalar.GetSymbols(txcssscalar.UnitAuto); len(got) != 1 || got[0] != "" {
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
			got, err := txcssscalar.PercentageStringToFloat(test.input)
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
	base := txcssscalar.NewScalarError("base message")
	if base.Error() != "base message" {
		t.Errorf("ScalarError.Error() = %q", base.Error())
	}
	resolve := txcssscalar.NewScalarResolveError("resolve message")
	if resolve.Error() != "resolve message" {
		t.Errorf("ScalarResolveError.Error() = %q", resolve.Error())
	}
	if resolve.Message != "resolve message" {
		t.Errorf("promoted Message = %q", resolve.Message)
	}
	parse := txcssscalar.NewScalarParseError("parse message")
	if parse.Error() != "parse message" {
		t.Errorf("ScalarParseError.Error() = %q", parse.Error())
	}
	if parse.Message != "parse message" {
		t.Errorf("promoted Message = %q", parse.Message)
	}

	var err error = parse
	var gotParse *txcssscalar.ScalarParseError
	if !errors.As(err, &gotParse) || gotParse != parse {
		t.Errorf("errors.As failed for ScalarParseError")
	}
	var gotBase *txcssscalar.ScalarError
	if !errors.As(err, &gotBase) || gotBase.Message != "parse message" {
		t.Errorf("errors.As failed for embedded ScalarError")
	}
	var gotResolve *txcssscalar.ScalarResolveError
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
		if got := txcssscalar.ScalarPyReprString(test.input); got != test.want {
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
		if got := txcssscalar.ScalarFormatFloat(test.value); got != test.want {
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
		if got := txcssscalar.ScalarFormatInt(test.value); got != test.want {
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
		if got := txcssscalar.ScalarIsInteger(test.value); got != test.want {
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
		if got := txcssscalar.ScalarDigitValue(test.r); got != test.want {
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
		if got := txcssscalar.ScalarRoundHalfEven(test.rat).String(); got != test.want {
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
		if got := txcssscalar.ScalarBigIntToInt(test.value); got != test.want {
			t.Errorf("scalarBigIntToInt(%s) = %d, want %d", test.value, got, test.want)
		}
	}
}

func TestCSSLocationString(t *testing.T) {
	tests := []struct {
		location txcsstypes.CSSLocation
		want     string
	}{
		{txcsstypes.CSSLocation{Path: "foo.tcss", Variable: ""}, "('foo.tcss', '')"},
		{txcsstypes.CSSLocation{Path: "", Variable: ""}, "('', '')"},
		{txcsstypes.CSSLocation{Path: "/tmp/a.tcss", Variable: "Widget.DEFAULT_CSS"}, "('/tmp/a.tcss', 'Widget.DEFAULT_CSS')"},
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
	dockEdges := []txcsstypes.DockEdge{txcsstypes.DockEdgeNone, txcsstypes.DockEdgeTop, txcsstypes.DockEdgeRight, txcsstypes.DockEdgeBottom, txcsstypes.DockEdgeLeft}
	wantDock := []string{"none", "top", "right", "bottom", "left"}
	if len(dockEdges) != len(wantDock) {
		t.Fatalf("dock edge count = %d, want %d", len(dockEdges), len(wantDock))
	}
	for i, edge := range dockEdges {
		if string(edge) != wantDock[i] {
			t.Errorf("dock edge %d = %q, want %q", i, edge, wantDock[i])
		}
	}

	edgeTypes := map[txcsstypes.EdgeType]string{
		txcsstypes.EdgeTypeEmpty: "", txcsstypes.EdgeTypeAscii: "ascii", txcsstypes.EdgeTypeNone: "none", txcsstypes.EdgeTypeHidden: "hidden",
		txcsstypes.EdgeTypeBlank: "blank", txcsstypes.EdgeTypeRound: "round", txcsstypes.EdgeTypeSolid: "solid", txcsstypes.EdgeTypeThick: "thick",
		txcsstypes.EdgeTypeBlock: "block", txcsstypes.EdgeTypeDouble: "double", txcsstypes.EdgeTypeDashed: "dashed", txcsstypes.EdgeTypeHeavy: "heavy",
		txcsstypes.EdgeTypeInner: "inner", txcsstypes.EdgeTypeOuter: "outer", txcsstypes.EdgeTypeHkey: "hkey", txcsstypes.EdgeTypeVkey: "vkey",
		txcsstypes.EdgeTypeTall: "tall", txcsstypes.EdgeTypeTab: "tab", txcsstypes.EdgeTypePanel: "panel", txcsstypes.EdgeTypeWide: "wide",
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
		if edge == "" || edge == txcsstypes.EdgeTypeHidden {
			continue
		}
		if _, ok := txcssconstants.ValidBorder[string(edge)]; !ok {
			t.Errorf("border type %q missing from ValidBorder", edge)
		}
	}
	// Every border type except the empty string has a constant.
	for border := range txcssconstants.ValidBorder {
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

	visibilities := map[txcsstypes.Visibility]string{
		txcsstypes.VisibilityVisible: "visible", txcsstypes.VisibilityHidden: "hidden",
		txcsstypes.VisibilityInitial: "initial", txcsstypes.VisibilityInherit: "inherit",
	}
	for visibility, want := range visibilities {
		if string(visibility) != want {
			t.Errorf("visibility %q != %q", visibility, want)
		}
	}

	displays := map[txcsstypes.Display]string{txcsstypes.DisplayBlock: "block", txcsstypes.DisplayNone: "none"}
	for display, want := range displays {
		if string(display) != want {
			t.Errorf("display %q != %q", display, want)
		}
	}

	horizontal := map[txcsstypes.AlignHorizontal]string{
		txcsstypes.AlignHorizontalLeft: "left", txcsstypes.AlignHorizontalCenter: "center", txcsstypes.AlignHorizontalRight: "right",
	}
	for value, want := range horizontal {
		if string(value) != want {
			t.Errorf("horizontal alignment %q != %q", value, want)
		}
	}

	vertical := map[txcsstypes.AlignVertical]string{
		txcsstypes.AlignVerticalTop: "top", txcsstypes.AlignVerticalMiddle: "middle", txcsstypes.AlignVerticalBottom: "bottom",
	}
	for value, want := range vertical {
		if string(value) != want {
			t.Errorf("vertical alignment %q != %q", value, want)
		}
	}

	gutters := map[txcsstypes.ScrollbarGutter]string{txcsstypes.ScrollbarGutterAuto: "auto", txcsstypes.ScrollbarGutterStable: "stable"}
	for value, want := range gutters {
		if string(value) != want {
			t.Errorf("scrollbar gutter %q != %q", value, want)
		}
	}

	boxSizings := map[txcsstypes.BoxSizing]string{txcsstypes.BoxSizingBorderBox: "border-box", txcsstypes.BoxSizingContentBox: "content-box"}
	for value, want := range boxSizings {
		if string(value) != want {
			t.Errorf("box sizing %q != %q", value, want)
		}
	}

	overflows := map[txcsstypes.Overflow]string{txcsstypes.OverflowScroll: "scroll", txcsstypes.OverflowHidden: "hidden", txcsstypes.OverflowAuto: "auto"}
	for value, want := range overflows {
		if string(value) != want {
			t.Errorf("overflow %q != %q", value, want)
		}
	}

	textAligns := map[txcsstypes.TextAlign]string{
		txcsstypes.TextAlignLeft: "left", txcsstypes.TextAlignStart: "start", txcsstypes.TextAlignCenter: "center",
		txcsstypes.TextAlignRight: "right", txcsstypes.TextAlignEnd: "end", txcsstypes.TextAlignJustify: "justify",
	}
	if len(textAligns) != 6 {
		t.Errorf("text align count = %d, want 6", len(textAligns))
	}
	for value, want := range textAligns {
		if string(value) != want {
			t.Errorf("text align %q != %q", value, want)
		}
	}

	overlays := map[txcsstypes.Overlay]string{txcsstypes.OverlayNone: "none", txcsstypes.OverlayScreen: "screen"}
	for value, want := range overlays {
		if string(value) != want {
			t.Errorf("overlay %q != %q", value, want)
		}
	}

	positions := map[txcsstypes.Position]string{txcsstypes.PositionRelative: "relative", txcsstypes.PositionAbsolute: "absolute"}
	for value, want := range positions {
		if string(value) != want {
			t.Errorf("position %q != %q", value, want)
		}
	}

	textWraps := map[txcsstypes.TextWrap]string{txcsstypes.TextWrapWrap: "wrap", txcsstypes.TextWrapNoWrap: "nowrap"}
	for value, want := range textWraps {
		if string(value) != want {
			t.Errorf("text wrap %q != %q", value, want)
		}
	}

	textOverflows := map[txcsstypes.TextOverflow]string{
		txcsstypes.TextOverflowClip: "clip", txcsstypes.TextOverflowFold: "fold", txcsstypes.TextOverflowEllipsis: "ellipsis",
	}
	for value, want := range textOverflows {
		if string(value) != want {
			t.Errorf("text overflow %q != %q", value, want)
		}
	}

	expands := map[txcsstypes.Expand]string{txcsstypes.ExpandGreedy: "greedy", txcsstypes.ExpandExpand: "expand"}
	for value, want := range expands {
		if string(value) != want {
			t.Errorf("expand %q != %q", value, want)
		}
	}
	// Documented upstream inconsistency: types.py says "expand", constants.py
	// validates "optimal".
	if _, ok := txcssconstants.ValidExpand["optimal"]; !ok {
		t.Errorf("ValidExpand should contain optimal")
	}
	if _, ok := txcssconstants.ValidExpand["expand"]; ok {
		t.Errorf("ValidExpand should not contain expand")
	}

	scrollbarVisibilities := map[txcsstypes.ScrollbarVisibility]string{
		txcsstypes.ScrollbarVisibilityVisible: "visible", txcsstypes.ScrollbarVisibilityHidden: "hidden",
	}
	for value, want := range scrollbarVisibilities {
		if string(value) != want {
			t.Errorf("scrollbar visibility %q != %q", value, want)
		}
	}

	pointers := map[txcsstypes.PointerShape]string{
		txcsstypes.PointerShapeAlias: "alias", txcsstypes.PointerShapeCell: "cell", txcsstypes.PointerShapeCopy: "copy",
		txcsstypes.PointerShapeCrosshair: "crosshair", txcsstypes.PointerShapeDefault: "default",
		txcsstypes.PointerShapeEResize: "e-resize", txcsstypes.PointerShapeEWResize: "ew-resize",
		txcsstypes.PointerShapeGrab: "grab", txcsstypes.PointerShapeGrabbing: "grabbing", txcsstypes.PointerShapeHelp: "help",
		txcsstypes.PointerShapeMove: "move", txcsstypes.PointerShapeNResize: "n-resize", txcsstypes.PointerShapeNEResize: "ne-resize",
		txcsstypes.PointerShapeNESWResize: "nesw-resize", txcsstypes.PointerShapeNoDrop: "no-drop",
		txcsstypes.PointerShapeNotAllowed: "not-allowed", txcsstypes.PointerShapeNSResize: "ns-resize",
		txcsstypes.PointerShapeNWResize: "nw-resize", txcsstypes.PointerShapeNWSEResize: "nwse-resize",
		txcsstypes.PointerShapePointer: "pointer", txcsstypes.PointerShapeProgress: "progress",
		txcsstypes.PointerShapeSResize: "s-resize", txcsstypes.PointerShapeSEResize: "se-resize",
		txcsstypes.PointerShapeSWResize: "sw-resize", txcsstypes.PointerShapeText: "text",
		txcsstypes.PointerShapeVerticalText: "vertical-text", txcsstypes.PointerShapeWResize: "w-resize",
		txcsstypes.PointerShapeWait: "wait", txcsstypes.PointerShapeZoomIn: "zoom-in", txcsstypes.PointerShapeZoomOut: "zoom-out",
	}
	if len(pointers) != 30 {
		t.Errorf("pointer shape count = %d, want 30", len(pointers))
	}
	if len(txcssconstants.ValidPointer) != len(pointers) {
		t.Errorf("len(ValidPointer) = %d, want %d", len(txcssconstants.ValidPointer), len(pointers))
	}
	for pointer, want := range pointers {
		if string(pointer) != want {
			t.Errorf("pointer shape %q != %q", pointer, want)
		}
		if _, ok := txcssconstants.ValidPointer[want]; !ok {
			t.Errorf("ValidPointer missing %q", want)
		}
	}
	for name := range txcssconstants.ValidPointer {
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
	var constrain = txgeom.ConstrainNone
	if constrain != "none" {
		t.Errorf("ConstrainNone = %q, want none", constrain)
	}
	if txgeom.ConstrainInflect != "inflect" || txgeom.ConstrainInside != "inside" {
		t.Errorf("unexpected constrain constants: %q, %q", txgeom.ConstrainInflect, txgeom.ConstrainInside)
	}
	for value := range map[txgeom.ConstrainAxis]struct{}{txgeom.ConstrainNone: {}, txgeom.ConstrainInflect: {}, txgeom.ConstrainInside: {}} {
		if _, ok := txcssconstants.ValidConstrain[string(value)]; !ok {
			t.Errorf("ValidConstrain missing %q", value)
		}
	}
}

func TestCSSTypesEdgeStyle(t *testing.T) {
	style := txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: txcolor.Color{R: 255, A: 1}}
	if style.Edge != "solid" {
		t.Errorf("EdgeStyle.Edge = %q", style.Edge)
	}
	if style.Color != (txcolor.Color{R: 255, A: 1}) {
		t.Errorf("EdgeStyle.Color = %+v", style.Color)
	}
	defaultStyle := txcsstypes.EdgeStyle{}
	if defaultStyle.Edge != txcsstypes.EdgeTypeEmpty {
		t.Errorf("zero EdgeStyle.Edge = %q, want empty", defaultStyle.Edge)
	}
}

func TestCSSLocationAsMapKey(t *testing.T) {
	locations := map[txcsstypes.CSSLocation]int{
		{Path: "a.tcss", Variable: ""}:           1,
		{Path: "a.tcss", Variable: "Widget.CSS"}: 2,
		{Path: "", Variable: ""}:                 3,
	}
	if locations[txcsstypes.CSSLocation{Path: "a.tcss"}] != 1 {
		t.Errorf("CSSLocation equality as map key failed")
	}
	if locations[txcsstypes.CSSLocation{Variable: "Widget.CSS", Path: "a.tcss"}] != 2 {
		t.Errorf("CSSLocation field order should not matter")
	}
	if len(locations) != 3 {
		t.Errorf("len(locations) = %d, want 3", len(locations))
	}
}

func TestSpecificityOrdering(t *testing.T) {
	// Compare/Less order specificities lexicographically, as Python tuples do.
	rule := txcsstypes.Specificity3{0, 1, 0}
	selector := txcsstypes.Specificity3{0, 0, 1}
	id := txcsstypes.Specificity3{1, 0, 0}
	if !selector.Less(rule) || !rule.Less(id) || !selector.Less(id) {
		t.Errorf("specificity ordering is not lexicographic")
	}
	if id.Less(selector) || rule.Less(rule) {
		t.Errorf("specificity ordering is not antisymmetric")
	}
	if selector.Compare(rule) != -1 || rule.Compare(id) != -1 || id.Compare(selector) != 1 || rule.Compare(txcsstypes.Specificity3{0, 1, 0}) != 0 {
		t.Errorf("specificity Compare results are wrong")
	}
	if rule != (txcsstypes.Specificity3{0, 1, 0}) {
		t.Errorf("specificity equality failed")
	}
	if got := (txcsstypes.Specificity3{0, 1, 0}).Add(txcsstypes.Specificity3{1, 0, 2}); got != (txcsstypes.Specificity3{1, 1, 2}) {
		t.Errorf("Specificity3.Add = %v, want [1 1 2]", got)
	}
	six := txcsstypes.Specificity6{0, 0, 1, 0, 0, 7}
	if six[2] != 1 || six[5] != 7 {
		t.Errorf("Specificity6 indexing failed: %v", six)
	}
	if !(txcsstypes.Specificity6{0, 0, 1, 0, 0, 1}).Less(txcsstypes.Specificity6{0, 0, 1, 0, 0, 2}) {
		t.Errorf("Specificity6 ordering failed")
	}
	if got := (txcsstypes.Specificity6{0, 0, 1, 0, 0, 1}).Compare(txcsstypes.Specificity6{0, 0, 1, 0, 1, 0}); got != -1 {
		t.Errorf("Specificity6.Compare = %d, want -1", got)
	}
	if got := (txcsstypes.Specificity6{1, 0, 0, 0, 0, 0}).Compare(txcsstypes.Specificity6{0, 9, 9, 9, 9, 9}); got != 1 {
		t.Errorf("Specificity6.Compare = %d, want 1", got)
	}
	if (txcsstypes.Specificity6{1, 2, 3, 4, 5, 6}).Compare(txcsstypes.Specificity6{1, 2, 3, 4, 5, 6}) != 0 {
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
	scalarTestAssertSet(t, "ValidVisibility", txcssconstants.ValidVisibility, []string{"visible", "hidden"})
	scalarTestAssertSet(t, "ValidDisplay", txcssconstants.ValidDisplay, []string{"block", "none"})
	scalarTestAssertSet(t, "ValidBorder", txcssconstants.ValidBorder, []string{
		"ascii", "blank", "dashed", "double", "heavy", "hidden", "hkey", "inner", "none", "outer",
		"panel", "round", "solid", "tall", "tab", "thick", "block", "vkey", "wide",
	})
	scalarTestAssertSet(t, "ValidEdge", txcssconstants.ValidEdge, []string{"top", "right", "bottom", "left", "none"})
	scalarTestAssertSet(t, "ValidLayout", txcssconstants.ValidLayout, []string{"vertical", "horizontal", "grid", "stream"})
	scalarTestAssertSet(t, "ValidBoxSizing", txcssconstants.ValidBoxSizing, []string{"border-box", "content-box"})
	scalarTestAssertSet(t, "ValidOverflow", txcssconstants.ValidOverflow, []string{"scroll", "hidden", "auto"})
	scalarTestAssertSet(t, "ValidAlignHorizontal", txcssconstants.ValidAlignHorizontal, []string{"left", "center", "right"})
	scalarTestAssertSet(t, "ValidAlignVertical", txcssconstants.ValidAlignVertical, []string{"top", "middle", "bottom"})
	scalarTestAssertSet(t, "ValidPosition", txcssconstants.ValidPosition, []string{"relative", "absolute"})
	scalarTestAssertSet(t, "ValidTextAlign", txcssconstants.ValidTextAlign, []string{"start", "end", "left", "right", "center", "justify"})
	scalarTestAssertSet(t, "ValidScrollbarGutter", txcssconstants.ValidScrollbarGutter, []string{"auto", "stable"})
	scalarTestAssertSet(t, "ValidStyleFlags", txcssconstants.ValidStyleFlags, []string{
		"b", "blink", "bold", "dim", "i", "italic", "none", "not", "o", "overline", "reverse",
		"strike", "u", "underline", "uu",
	})
	scalarTestAssertSet(t, "ValidPseudoClasses", txcssconstants.ValidPseudoClasses, []string{
		"ansi", "blur", "can-focus", "dark", "disabled", "enabled", "focus-within", "focus",
		"hover", "inline", "light", "nocolor", "first-of-type", "last-of-type", "first-child",
		"last-child", "odd", "even", "empty",
	})
	scalarTestAssertSet(t, "ValidOverlay", txcssconstants.ValidOverlay, []string{"none", "screen"})
	scalarTestAssertSet(t, "ValidConstrain", txcssconstants.ValidConstrain, []string{"inflect", "inside", "none"})
	scalarTestAssertSet(t, "ValidKeyline", txcssconstants.ValidKeyline, []string{"none", "thin", "heavy", "double"})
	scalarTestAssertSet(t, "ValidHatch", txcssconstants.ValidHatch, []string{"left", "right", "cross", "vertical", "horizontal"})
	scalarTestAssertSet(t, "ValidTextWrap", txcssconstants.ValidTextWrap, []string{"wrap", "nowrap"})
	scalarTestAssertSet(t, "ValidTextOverflow", txcssconstants.ValidTextOverflow, []string{"clip", "fold", "ellipsis"})
	scalarTestAssertSet(t, "ValidExpand", txcssconstants.ValidExpand, []string{"greedy", "optimal"})
	scalarTestAssertSet(t, "ValidScrollbarVisibility", txcssconstants.ValidScrollbarVisibility, []string{"visible", "hidden"})
	scalarTestAssertSet(t, "ValidPointer", txcssconstants.ValidPointer, []string{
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
	if len(txcssconstants.Hatches) != len(want) {
		t.Errorf("len(Hatches) = %d, want %d", len(txcssconstants.Hatches), len(want))
	}
	for name, character := range want {
		if txcssconstants.Hatches[name] != character {
			t.Errorf("Hatches[%q] = %q, want %q", name, txcssconstants.Hatches[name], character)
		}
	}
	for name := range txcssconstants.Hatches {
		if _, ok := txcssconstants.ValidHatch[name]; !ok {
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
	err := txcsserrors.NewDeclarationError("width", token, "bad value")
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
	helpErr := &txcsserrors.DeclarationError{Name: "opacity", Token: token, Message: help}
	if helpErr.Error() != "expected a number" {
		t.Errorf("Error() with Stringer message = %q", helpErr.Error())
	}

	// Errors as messages use their Error() text.
	causeErr := errors.New("boom")
	if got := (&txcsserrors.DeclarationError{Message: causeErr}).Error(); got != "boom" {
		t.Errorf("Error() with error message = %q", got)
	}
	// A nil message behaves like Python's str(None).
	if got := (&txcsserrors.DeclarationError{}).Error(); got != "None" {
		t.Errorf("Error() with nil message = %q, want None", got)
	}
	// Other values are formatted with fmt.Sprint.
	if got := (&txcsserrors.DeclarationError{Message: 12}).Error(); got != "12" {
		t.Errorf("Error() with int message = %q", got)
	}
	var asError error = err
	var target *txcsserrors.DeclarationError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for DeclarationError")
	}
}

func TestStyleTypeError(t *testing.T) {
	err := txcsserrors.NewStyleTypeError("color must be a str")
	if err.Error() != "color must be a str" {
		t.Errorf("Error() = %q", err.Error())
	}
	var asError error = err
	var target *txcsserrors.StyleTypeError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for StyleTypeError")
	}
}

func TestUnresolvedVariableError(t *testing.T) {
	location := txcsstypes.CSSLocation{Path: "app.tcss", Variable: "Widget.DEFAULT_CSS"}
	err := txcsserrors.NewUnresolvedVariableError(location, "$foo", [2]int{3, 5}, "reference to undefined variable '$foo'")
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

	withEnd := txcsserrors.NewUnresolvedVariableError(location, "$foo", [2]int{3, 5}, "msg", [2]int{3, 8})
	if withEnd.End != [2]int{3, 8} {
		t.Errorf("End = %v, want (3, 8)", withEnd.End)
	}
	if withEnd.Error() != "msg" {
		t.Errorf("Error() = %q", withEnd.Error())
	}

	var asError error = err
	var target *txcsserrors.UnresolvedVariableError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for UnresolvedVariableError")
	}
}

func TestStyleValueError(t *testing.T) {
	err := txcsserrors.NewStyleValueError("invalid value")
	if err.Error() != "invalid value" {
		t.Errorf("Error() = %q", err.Error())
	}
	if err.HasHelpText() || err.HelpText != nil {
		t.Errorf("unexpected help text: %#v", err.HelpText)
	}

	help := &scalarTestHelpText{summary: "help summary"}
	withHelp := txcsserrors.NewStyleValueError("invalid value", help)
	if withHelp.Error() != "invalid value" {
		t.Errorf("Error() = %q", withHelp.Error())
	}
	if !withHelp.HasHelpText() || withHelp.HelpText != help {
		t.Errorf("HelpText = %#v", withHelp.HelpText)
	}

	direct := &txcsserrors.StyleValueError{Message: "direct"}
	if direct.Error() != "direct" || direct.HasHelpText() {
		t.Errorf("direct StyleValueError = %q, %v", direct.Error(), direct.HasHelpText())
	}

	var asError error = withHelp
	var target *txcsserrors.StyleValueError
	if !errors.As(asError, &target) || target != withHelp {
		t.Errorf("errors.As failed for StyleValueError")
	}
}

func TestStylesheetError(t *testing.T) {
	err := txcsserrors.NewStylesheetError("unable to read CSS file 'missing.tcss'")
	if err.Error() != "unable to read CSS file 'missing.tcss'" {
		t.Errorf("Error() = %q", err.Error())
	}
	var asError error = err
	var target *txcsserrors.StylesheetError
	if !errors.As(asError, &target) || target != err {
		t.Errorf("errors.As failed for StylesheetError")
	}
}

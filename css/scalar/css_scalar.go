package cssscalar

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	txgeom "github.com/chhongzh/go-textual/geometry"
)

// This file is a faithful Go port of textual/css/scalar.py.
//
// It provides the Unit enum, the Scalar value type (a number paired with a
// CSS-like unit), ScalarOffset and the scalar parsing / resolution helpers.
//
// Python's Fraction type is represented by the standard library's *big.Rat,
// which gives the same exact rational arithmetic (Fraction(float) in Python
// converts the exact binary value of the float, as big.Rat.SetFloat64 does).
// Since Go methods cannot be overloaded, the optional `fraction_unit` argument
// of Scalar.resolve is a variadic *big.Rat; pass at most one value or leave it
// out to use 1 (Fraction(1)).

// ---------------------------------------------------------------------------
// Scalar errors
// ---------------------------------------------------------------------------

// ScalarError is the base type for errors raised by the Scalar type
// (Python's ScalarError exception).
type ScalarError struct {
	// Message is the error message.
	Message string
}

// Error implements the error interface.
func (e *ScalarError) Error() string { return e.Message }

// NewScalarError returns a new ScalarError with the given message.
func NewScalarError(message string) *ScalarError {
	return &ScalarError{Message: message}
}

// ScalarResolveError is raised for errors resolving scalars (unlikely to occur
// in practice). It mirrors Python's ScalarResolveError, a subclass of
// ScalarError.
type ScalarResolveError struct {
	ScalarError
}

// NewScalarResolveError returns a new ScalarResolveError with the given message.
func NewScalarResolveError(message string) *ScalarResolveError {
	return &ScalarResolveError{ScalarError: ScalarError{Message: message}}
}

// Unwrap returns the embedded ScalarError so that errors.As can match the base
// type, mirroring the Python exception hierarchy.
func (e *ScalarResolveError) Unwrap() error { return &e.ScalarError }

// ScalarParseError is raised when a scalar couldn't be parsed from a string.
// It mirrors Python's ScalarParseError, a subclass of ScalarError.
type ScalarParseError struct {
	ScalarError
}

// NewScalarParseError returns a new ScalarParseError with the given message.
func NewScalarParseError(message string) *ScalarParseError {
	return &ScalarParseError{ScalarError: ScalarError{Message: message}}
}

// Unwrap returns the embedded ScalarError so that errors.As can match the base
// type, mirroring the Python exception hierarchy.
func (e *ScalarParseError) Unwrap() error { return &e.ScalarError }

// ---------------------------------------------------------------------------
// Unit
// ---------------------------------------------------------------------------

// Unit is one of the units inherited from CSS (Python's Unit enum).
//
// The numeric values match the Python enum values (CELLS = 1 ... AUTO = 8).
type Unit int

// Units.
const (
	// UnitCells is an explicit cell size, e.g. "10".
	UnitCells Unit = 1 + iota
	// UnitFraction is a fraction of the remaining space, e.g. "1fr".
	UnitFraction
	// UnitPercent is a percentage, e.g. "50%". It is resolved using the
	// scalar's PercentUnit.
	UnitPercent
	// UnitWidth is a percentage of the parent width, e.g. "50w".
	UnitWidth
	// UnitHeight is a percentage of the parent height, e.g. "50h".
	UnitHeight
	// UnitViewWidth is a percentage of the viewport width, e.g. "25vw".
	UnitViewWidth
	// UnitViewHeight is a percentage of the viewport height, e.g. "25vh".
	UnitViewHeight
	// UnitAuto is the "auto" unit.
	UnitAuto
)

// scalarUnitNames maps a unit to its Python enum member name.
var scalarUnitNames = map[Unit]string{
	UnitCells:      "CELLS",
	UnitFraction:   "FRACTION",
	UnitPercent:    "PERCENT",
	UnitWidth:      "WIDTH",
	UnitHeight:     "HEIGHT",
	UnitViewWidth:  "VIEW_WIDTH",
	UnitViewHeight: "VIEW_HEIGHT",
	UnitAuto:       "AUTO",
}

// Name returns the name of the unit (the name of the Python enum member), for
// example "CELLS". It returns "" for an invalid unit.
func (u Unit) Name() string {
	return scalarUnitNames[u]
}

// Value returns the integer value of the unit (Python's Unit.value).
func (u Unit) Value() int { return int(u) }

// String returns the unit in the style of Python's enum repr, e.g. "Unit.CELLS".
func (u Unit) String() string {
	if name, ok := scalarUnitNames[u]; ok {
		return "Unit." + name
	}
	return fmt.Sprintf("Unit(%d)", int(u))
}

// Symbol returns the CSS symbol of the unit (e.g. "fr" for UnitFraction).
// It returns "" for UnitCells and for UnitAuto, which have no symbol.
func (u Unit) Symbol() string { return UnitSymbol[u] }

// UnitSymbol maps units to their CSS symbol (Python's UNIT_SYMBOL).
//
// Note that UnitAuto is intentionally absent, exactly as in Python, so looking
// up its symbol yields "" (Python raises KeyError).
var UnitSymbol = map[Unit]string{
	UnitCells:      "",
	UnitFraction:   "fr",
	UnitPercent:    "%",
	UnitWidth:      "w",
	UnitHeight:     "h",
	UnitViewWidth:  "vw",
	UnitViewHeight: "vh",
}

// SymbolUnit maps CSS unit symbols to units (Python's SYMBOL_UNIT).
var SymbolUnit = map[string]Unit{
	"":   UnitCells,
	"fr": UnitFraction,
	"%":  UnitPercent,
	"w":  UnitWidth,
	"h":  UnitHeight,
	"vw": UnitViewWidth,
	"vh": UnitViewHeight,
}

// GetSymbols returns the symbols for a number of units (Python's get_symbols).
//
// A unit with no symbol (such as UnitAuto) yields "" (Python raises KeyError).
func GetSymbols(units ...Unit) []string {
	symbols := make([]string, len(units))
	for index, unit := range units {
		symbols[index] = UnitSymbol[unit]
	}
	return symbols
}

// ---------------------------------------------------------------------------
// Resolve helpers
// ---------------------------------------------------------------------------

// ScalarResolver resolves a scalar value of a single unit into an exact number
// of cells. fractionUnit is the size of 1fr (never nil when called via
// Scalar.Resolve).
type ScalarResolver func(value float64, size txgeom.Size, viewport txgeom.Size, fractionUnit *big.Rat) (*big.Rat, error)

// scalarFraction converts a scalar value into an exact rational number, as
// Python's Fraction(value) does.
//
// Python raises ValueError for NaN and OverflowError for infinity; here both
// are returned as errors.
func scalarFraction(value float64) (*big.Rat, error) {
	switch {
	case math.IsNaN(value):
		return nil, errors.New("cannot convert NaN to integer ratio")
	case math.IsInf(value, 0):
		return nil, errors.New("cannot convert Infinity to integer ratio")
	}
	// SetFloat64 only fails for non-finite values, which are handled above.
	return new(big.Rat).SetFloat64(value), nil
}

// scalarFractionUnitOrOne returns fractionUnit, or 1 when it is nil or zero.
// This mirrors Python's `fraction_unit or _FRACTION_ONE`, where Fraction(0) is
// falsy.
func scalarFractionUnitOrOne(fractionUnit *big.Rat) *big.Rat {
	if fractionUnit == nil || fractionUnit.Sign() == 0 {
		return big.NewRat(1, 1)
	}
	return fractionUnit
}

// ResolveCells resolves an explicit cell size, e.g. width: 10.
func ResolveCells(value float64, _ txgeom.Size, _ txgeom.Size, _ *big.Rat) (*big.Rat, error) {
	return scalarFraction(value)
}

// ResolveFraction resolves a fraction unit, e.g. width: 2fr.
func ResolveFraction(value float64, _ txgeom.Size, _ txgeom.Size, fractionUnit *big.Rat) (*big.Rat, error) {
	fraction, err := scalarFraction(value)
	if err != nil {
		return nil, err
	}
	if fractionUnit == nil {
		// The Python helper has no default; a nil fraction unit stands in for 1.
		fractionUnit = big.NewRat(1, 1)
	}
	return new(big.Rat).Mul(fractionUnit, fraction), nil
}

// ResolveWidth resolves a width unit, e.g. width: 50w.
func ResolveWidth(value float64, size txgeom.Size, _ txgeom.Size, _ *big.Rat) (*big.Rat, error) {
	fraction, err := scalarFraction(value)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(fraction, big.NewRat(int64(size.Width), 100)), nil
}

// ResolveHeight resolves a height unit, e.g. height: 12h.
func ResolveHeight(value float64, size txgeom.Size, _ txgeom.Size, _ *big.Rat) (*big.Rat, error) {
	fraction, err := scalarFraction(value)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(fraction, big.NewRat(int64(size.Height), 100)), nil
}

// ResolveViewWidth resolves a view width unit, e.g. width: 25vw.
func ResolveViewWidth(value float64, _ txgeom.Size, viewport txgeom.Size, _ *big.Rat) (*big.Rat, error) {
	fraction, err := scalarFraction(value)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(fraction, big.NewRat(int64(viewport.Width), 100)), nil
}

// ResolveViewHeight resolves a view height unit, e.g. height: 25vh.
func ResolveViewHeight(value float64, _ txgeom.Size, viewport txgeom.Size, _ *big.Rat) (*big.Rat, error) {
	fraction, err := scalarFraction(value)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(fraction, big.NewRat(int64(viewport.Height), 100)), nil
}

// ResolveMap maps units to their resolver functions (Python's RESOLVE_MAP).
//
// Note that UnitPercent and UnitAuto are not in the map; percentages are
// mapped to their PercentUnit by Scalar.Resolve first.
var ResolveMap = map[Unit]ScalarResolver{
	UnitCells:      ResolveCells,
	UnitFraction:   ResolveFraction,
	UnitWidth:      ResolveWidth,
	UnitHeight:     ResolveHeight,
	UnitViewWidth:  ResolveViewWidth,
	UnitViewHeight: ResolveViewHeight,
}

// ---------------------------------------------------------------------------
// Scalar
// ---------------------------------------------------------------------------

// Scalar is a numeric value and a unit (Python's Scalar NamedTuple).
type Scalar struct {
	// Value is the numeric value of the scalar.
	Value float64
	// Unit is the unit of the scalar.
	Unit Unit
	// PercentUnit is the unit that UnitPercent resolves against (for example
	// UnitWidth for the CSS "width" property and UnitHeight for "height").
	PercentUnit Unit
}

// NewScalar creates a Scalar with the given value, unit and percent unit.
func NewScalar(value float64, unit Unit, percentUnit Unit) Scalar {
	return Scalar{Value: value, Unit: unit, PercentUnit: percentUnit}
}

// ScalarIsInteger reports whether value is finite and has no fractional part
// (Python's float.is_integer).
func ScalarIsInteger(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && math.Trunc(value) == value
}

// ScalarFormatInt formats a finite, integral float as a Python int (truncating
// toward zero, with arbitrary precision).
func ScalarFormatInt(value float64) string {
	if value == 0 {
		return "0"
	}
	integer, _ := new(big.Float).SetFloat64(value).Int(nil)
	return integer.String()
}

// ScalarFormatFloat formats a float the way Python's str(float) / repr(float)
// does: the shortest round-tripping decimal digits, using exponential notation
// when the decimal exponent is less than -4 or greater than or equal to 16.
func ScalarFormatFloat(value float64) string {
	switch {
	case math.IsNaN(value):
		return "nan"
	case math.IsInf(value, 1):
		return "inf"
	case math.IsInf(value, -1):
		return "-inf"
	}

	// Shortest round-tripping representation in scientific notation, e.g.
	// "-1.2345e+16" or "1e-05".
	text := strconv.FormatFloat(value, 'e', -1, 64)
	eIndex := strings.IndexByte(text, 'e')
	mantissa := text[:eIndex]
	exponent, _ := strconv.Atoi(text[eIndex+1:])

	sign := ""
	if strings.HasPrefix(mantissa, "-") {
		sign = "-"
		mantissa = mantissa[1:]
	}
	digits := strings.Replace(mantissa, ".", "", 1)

	if exponent >= -4 && exponent < 16 {
		// Fixed-point notation, such as "0.0001" or "1234567890123456.5".
		var integerPart, fractionPart string
		switch {
		case exponent < 0:
			integerPart = "0"
			fractionPart = strings.Repeat("0", -exponent-1) + digits
		case len(digits) > exponent+1:
			integerPart = digits[:exponent+1]
			fractionPart = digits[exponent+1:]
		default:
			integerPart = digits + strings.Repeat("0", exponent+1-len(digits))
		}
		if fractionPart == "" {
			// Python always shows a fractional digit for floats ("1.0").
			fractionPart = "0"
		}
		return sign + integerPart + "." + fractionPart
	}

	// Scientific notation: d[.ddd]e±dd (at least two exponent digits).
	mantissaOut := digits
	if len(digits) > 1 {
		mantissaOut = digits[:1] + "." + digits[1:]
	}
	exponentSign := "+"
	if exponent < 0 {
		exponentSign = "-"
		exponent = -exponent
	}
	exponentDigits := strconv.Itoa(exponent)
	if len(exponentDigits) < 2 {
		exponentDigits = "0" + exponentDigits
	}
	return sign + mantissaOut + "e" + exponentSign + exponentDigits
}

// String returns the CSS representation of the scalar: "auto" for UnitAuto,
// otherwise the value followed by the unit symbol (Python's Scalar.__str__).
//
// Integral values are shown without a decimal point, e.g. "10", "1.5fr",
// "50%", "25vw".
func (s Scalar) String() string {
	if s.Unit == UnitAuto {
		return "auto"
	}
	var value string
	if ScalarIsInteger(s.Value) {
		value = ScalarFormatInt(s.Value)
	} else {
		value = ScalarFormatFloat(s.Value)
	}
	return value + s.Symbol()
}

// IsCells reports whether the scalar is in explicit cells.
func (s Scalar) IsCells() bool { return s.Unit == UnitCells }

// IsPercent reports whether the scalar is a percentage unit.
func (s Scalar) IsPercent() bool { return s.Unit == UnitPercent }

// IsFraction reports whether the scalar is a fraction unit.
func (s Scalar) IsFraction() bool { return s.Unit == UnitFraction }

// IsAuto reports whether the scalar is the auto unit.
func (s Scalar) IsAuto() bool { return s.Unit == UnitAuto }

// Symbol returns the CSS symbol of the scalar's unit (Python's Scalar.symbol).
//
// It returns "" for UnitAuto, which has no symbol (Python raises KeyError).
func (s Scalar) Symbol() string { return UnitSymbol[s.Unit] }

// ScalarIntValue converts a float to an int by truncating toward zero, as
// Python's int(float) does. Out-of-range values saturate at the limits of Go's
// int and NaN becomes 0.
func ScalarIntValue(value float64) int {
	switch {
	case math.IsNaN(value):
		return 0
	case value >= float64(math.MaxInt):
		return math.MaxInt
	case value <= float64(math.MinInt):
		return math.MinInt
	}
	return int(value)
}

// Cells returns the integer cell value and true when the unit is explicit
// cells (Python's Scalar.cells property, which returns None when the unit is
// not cells).
func (s Scalar) Cells() (int, bool) {
	if s.Unit != UnitCells {
		return 0, false
	}
	return ScalarIntValue(s.Value), true
}

// Fraction returns the integer fraction value and true when the unit is a
// fraction (Python's Scalar.fraction property, which returns None when the
// unit is not a fraction).
func (s Scalar) Fraction() (int, bool) {
	if s.Unit != UnitFraction {
		return 0, false
	}
	return ScalarIntValue(s.Value), true
}

// ScalarFromNumber creates a scalar with cells unit (Python's
// Scalar.from_number). This is the Go equivalent of Scalar.from_number(value).
func ScalarFromNumber(value float64) Scalar {
	return Scalar{Value: value, Unit: UnitCells, PercentUnit: UnitWidth}
}

// ScalarDigitValue returns the decimal value (0-9) of a Unicode decimal digit,
// or -1 if r is not a decimal digit. Python's regular expression \d and the
// float() constructor both accept any Unicode decimal digit.
//
// Every Unicode decimal digit range starts at digit zero and is contiguous, so
// the digit value is the offset into the range modulo 10.
func ScalarDigitValue(r rune) int {
	if r < 0x10000 {
		for _, digitRange := range unicode.Nd.R16 {
			if rune(digitRange.Lo) <= r && r <= rune(digitRange.Hi) {
				return int((r - rune(digitRange.Lo)) % 10)
			}
		}
		return -1
	}
	for _, digitRange := range unicode.Nd.R32 {
		low, high := scalarCodePoint(digitRange.Lo), scalarCodePoint(digitRange.Hi)
		if low <= r && r <= high {
			return int((r - low) % 10)
		}
	}
	return -1
}

// scalarCodePoint converts a code point from a unicode.Range32 table to a rune.
// Range32 entries only hold valid Unicode code points.
func scalarCodePoint(code uint32) rune {
	return rune(code) //nolint:gosec // unicode code points always fit in a rune
}

// scalarMatch matches Python's regular expression
// `^(-?\d+\.?\d*)(fr|%|w|h|vw|vh)?$` against token.
//
// It supports Unicode decimal digits (like Python's \d) and the single trailing
// newline that Python's "$" anchor accepts. On success it returns the numeric
// text converted to ASCII digits and the unit symbol ("" for cells).
func scalarMatch(token string) (value string, unit string, ok bool) {
	// Python's "$" also matches just before a trailing newline.
	token = strings.TrimSuffix(token, "\n")

	var builder strings.Builder
	index := 0
	if strings.HasPrefix(token, "-") {
		builder.WriteByte('-')
		index++
	}

	digitsStart := index
	index += scalarScanDigits(token[index:], &builder)
	if index == digitsStart {
		return "", "", false
	}

	if index < len(token) && token[index] == '.' {
		builder.WriteByte('.')
		index++
		index += scalarScanDigits(token[index:], &builder)
	}

	rest := token[index:]
	switch rest {
	case "", "fr", "%", "w", "h", "vw", "vh":
		return builder.String(), rest, true
	}
	return "", "", false
}

// scalarScanDigits writes the ASCII digits at the start of text to builder and
// returns the number of bytes consumed.
func scalarScanDigits(text string, builder *strings.Builder) int {
	index := 0
	for index < len(text) {
		r, size := utf8.DecodeRuneInString(text[index:])
		digit := ScalarDigitValue(r)
		if digit < 0 {
			break
		}
		scalarWriteDigit(builder, digit)
		index += size
	}
	return index
}

// scalarParseFloat parses a float, ignoring range errors: Python's float()
// returns infinity on overflow and zero on underflow rather than raising.
func scalarParseFloat(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		var numError *strconv.NumError
		if errors.As(err, &numError) && errors.Is(numError.Err, strconv.ErrRange) {
			return value, nil
		}
		return 0, fmt.Errorf("parse float: %w", err)
	}
	return value, nil
}

// ParseScalar parses a string into a Scalar (Python's Scalar.parse).
//
// percentUnit is the unit that "%" resolves against; it is optional and
// defaults to UnitWidth, matching the default of Python's percent_unit
// parameter. Parsing "auto" (case-insensitive) always yields a scalar with both
// Unit and PercentUnit set to UnitAuto.
//
// It returns a *ScalarParseError if the token is not a valid scalar.
func ParseScalar(token string, percentUnit ...Unit) (Scalar, error) {
	if strings.ToLower(token) == "auto" {
		return Scalar{Value: 1.0, Unit: UnitAuto, PercentUnit: UnitAuto}, nil
	}

	unit := UnitWidth
	if len(percentUnit) > 0 {
		unit = percentUnit[0]
	}

	valueText, unitName, ok := scalarMatch(token)
	if !ok {
		return Scalar{}, NewScalarParseError(ScalarPyReprString(token) + " is not a valid scalar")
	}
	// The matched text is always a valid decimal literal; scalarParseFloat
	// only translates overflow into infinity, like Python's float().
	value, _ := scalarParseFloat(valueText)
	return Scalar{Value: value, Unit: SymbolUnit[unitName], PercentUnit: unit}, nil
}

// Resolve resolves the scalar into an exact number of cells (Python's
// Scalar.resolve).
//
// size is the size of the container and viewport is the size of the viewport
// (typically the terminal size). fractionUnit is the size of 1fr and is
// optional; as in Python, a nil or zero fractionUnit is treated as 1.
//
// It returns a *ScalarResolveError if the unit cannot be resolved, for example
// UnitAuto, or a percent scalar whose PercentUnit is itself a percent.
func (s Scalar) Resolve(size txgeom.Size, viewport txgeom.Size, fractionUnit ...*big.Rat) (*big.Rat, error) {
	unit := s.Unit
	if unit == UnitPercent {
		unit = s.PercentUnit
	}
	resolver, ok := ResolveMap[unit]
	if !ok {
		return nil, NewScalarResolveError("expected dimensions; found " + ScalarPyReprString(s.String()))
	}
	fraction := big.NewRat(1, 1)
	if len(fractionUnit) > 0 {
		fraction = scalarFractionUnitOrOne(fractionUnit[0])
	}
	return resolver(s.Value, size, viewport, fraction)
}

// ScalarBigIntToInt converts a big.Int to an int, saturating at the limits of
// Go's int.
func ScalarBigIntToInt(value *big.Int) int {
	if value.IsInt64() {
		integer := value.Int64()
		if strconv.IntSize == 64 || (integer >= math.MinInt32 && integer <= math.MaxInt32) {
			return int(integer)
		}
	}
	if value.Sign() < 0 {
		return math.MinInt
	}
	return math.MaxInt
}

// ScalarRoundHalfEven rounds a rational number to the nearest integer, with
// ties going to the even integer, exactly like Python's round(Fraction).
func ScalarRoundHalfEven(value *big.Rat) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(value.Num(), value.Denom(), new(big.Int))
	twiceRemainder := new(big.Int).Abs(remainder)
	twiceRemainder.Lsh(twiceRemainder, 1)

	roundAway := twiceRemainder.Cmp(value.Denom()) > 0
	roundHalf := twiceRemainder.Cmp(value.Denom()) == 0
	if roundHalf && quotient.Bit(0) == 1 {
		roundAway = true
	}
	if roundAway {
		if value.Sign() < 0 {
			quotient.Sub(quotient, big.NewInt(1))
		} else {
			quotient.Add(quotient, big.NewInt(1))
		}
	}
	return quotient
}

// ResolveInt resolves the scalar and truncates the result toward zero, as
// Python's int(scalar.resolve(...)) does. Values outside the range of int
// saturate.
func (s Scalar) ResolveInt(size txgeom.Size, viewport txgeom.Size, fractionUnit ...*big.Rat) (int, error) {
	value, err := s.Resolve(size, viewport, fractionUnit...)
	if err != nil {
		return 0, err
	}
	truncated := new(big.Int).Quo(value.Num(), value.Denom())
	return ScalarBigIntToInt(truncated), nil
}

// ResolveRound resolves the scalar and rounds the result to the nearest
// integer with ties to even, as Python's round(scalar.resolve(...)) does.
// Values outside the range of int saturate.
func (s Scalar) ResolveRound(size txgeom.Size, viewport txgeom.Size, fractionUnit ...*big.Rat) (int, error) {
	value, err := s.Resolve(size, viewport, fractionUnit...)
	if err != nil {
		return 0, err
	}
	return ScalarBigIntToInt(ScalarRoundHalfEven(value)), nil
}

// ResolveFloat resolves the scalar and converts the exact result to the
// nearest float64.
func (s Scalar) ResolveFloat(size txgeom.Size, viewport txgeom.Size, fractionUnit ...*big.Rat) (float64, error) {
	value, err := s.Resolve(size, viewport, fractionUnit...)
	if err != nil {
		return 0, err
	}
	result, _ := value.Float64()
	return result, nil
}

// ScalarCopyOption modifies a copy of a Scalar (see Scalar.CopyWith).
type ScalarCopyOption func(*Scalar)

// WithScalarValue sets the value of a copied scalar.
func WithScalarValue(value float64) ScalarCopyOption {
	return func(s *Scalar) { s.Value = value }
}

// WithScalarUnit sets the unit of a copied scalar.
func WithScalarUnit(unit Unit) ScalarCopyOption {
	return func(s *Scalar) { s.Unit = unit }
}

// WithScalarPercentUnit sets the percent unit of a copied scalar.
func WithScalarPercentUnit(unit Unit) ScalarCopyOption {
	return func(s *Scalar) { s.PercentUnit = unit }
}

// CopyWith returns a copy of the scalar with the given modifications, mirroring
// Python's Scalar.copy_with(value=..., unit=..., percent_unit=...).
//
// Unspecified fields keep their current value.
func (s Scalar) CopyWith(options ...ScalarCopyOption) Scalar {
	for _, option := range options {
		if option != nil {
			option(&s)
		}
	}
	return s
}

// ---------------------------------------------------------------------------
// ScalarOffset
// ---------------------------------------------------------------------------

// ScalarOffset is an Offset with two Scalars, used to animate between two
// Scalars (Python's ScalarOffset NamedTuple).
type ScalarOffset struct {
	X Scalar
	Y Scalar
}

// NullScalar is a ScalarOffset with both components zero (Python's NULL_SCALAR).
var NullScalar = ScalarOffset{
	X: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth},
	Y: Scalar{Value: 0, Unit: UnitCells, PercentUnit: UnitWidth},
}

// NullScalarOffset returns a null scalar offset (0, 0), mirroring the
// ScalarOffset.null() classmethod.
func NullScalarOffset() ScalarOffset { return NullScalar }

// Null returns a null scalar offset (0, 0), mirroring the ScalarOffset.null()
// classmethod.
func (ScalarOffset) Null() ScalarOffset { return NullScalar }

// NewScalarOffset creates a ScalarOffset from an x and y scalar.
func NewScalarOffset(x, y Scalar) ScalarOffset {
	return ScalarOffset{X: x, Y: y}
}

// ScalarOffsetFromOffset creates a ScalarOffset from an Offset in cells
// (Python's ScalarOffset.from_offset).
func ScalarOffsetFromOffset(offset txgeom.Offset) ScalarOffset {
	return ScalarOffset{
		X: Scalar{Value: float64(offset.X), Unit: UnitCells, PercentUnit: UnitWidth},
		Y: Scalar{Value: float64(offset.Y), Unit: UnitCells, PercentUnit: UnitHeight},
	}
}

// Bool returns the truth value of the scalar offset: true when either scalar
// value is non-zero (Python's ScalarOffset.__bool__).
func (so ScalarOffset) Bool() bool {
	return so.X.Value != 0 || so.Y.Value != 0
}

// IsZero reports whether both scalar values are zero, i.e. the negation of
// Python's bool(scalar_offset).
func (so ScalarOffset) IsZero() bool {
	return so.X.Value == 0 && so.Y.Value == 0
}

// Resolve resolves the offset into cells (Python's ScalarOffset.resolve).
//
// Both scales are resolved without a fraction unit and rounded to the nearest
// integer with ties to even, matching Python's round().
func (so ScalarOffset) Resolve(size txgeom.Size, viewport txgeom.Size) (txgeom.Offset, error) {
	x, err := so.X.Resolve(size, viewport)
	if err != nil {
		return txgeom.Offset{}, err
	}
	y, err := so.Y.Resolve(size, viewport)
	if err != nil {
		return txgeom.Offset{}, err
	}
	return txgeom.Offset{
		X: ScalarBigIntToInt(ScalarRoundHalfEven(x)),
		Y: ScalarBigIntToInt(ScalarRoundHalfEven(y)),
	}, nil
}

// String returns a representation matching Python's rich repr, for example
// "<ScalarOffset '1' '2.5%'>".
func (so ScalarOffset) String() string {
	return "<ScalarOffset " + ScalarPyReprString(so.X.String()) + " " + ScalarPyReprString(so.Y.String()) + ">"
}

// ---------------------------------------------------------------------------
// Percentage strings
// ---------------------------------------------------------------------------

// PercentageStringToFloat converts a string percentage, e.g. "20%", to a float
// in the range 0 to 1 (Python's percentage_string_to_float).
//
// A string without a "%" suffix is parsed as a plain float. When a "%" suffix
// is present, the value is divided by 100 and clamped to the range 0 to 1.
//
// Python raises ValueError when the number cannot be parsed; here an error with
// a matching message is returned.
func PercentageStringToFloat(value string) (float64, error) {
	value = ScalarPyStrip(value)
	if strings.HasSuffix(value, "%") {
		number, err := ScalarParsePyFloat(value[:len(value)-1])
		if err != nil {
			return 0, err
		}
		return txgeom.Clamp(number/100.0, 0.0, 1.0), nil
	}
	return ScalarParsePyFloat(value)
}

// ScalarPyStrip strips leading and trailing whitespace as Python's str.strip()
// does: Unicode white space plus the ASCII information separators U+001C to
// U+001F (which Go's unicode.IsSpace does not include).
func ScalarPyStrip(text string) string {
	return strings.TrimFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
	})
}

// Python's float() produces the canonical quiet NaN (0x7ff8000000000000),
// with the sign of the literal.
const (
	scalarPythonNaN    = 0x7ff8000000000000
	scalarPythonNegNaN = 0xfff8000000000000
)

// ScalarParsePyFloat parses a string like Python's float() does: surrounding
// whitespace is ignored and Unicode decimal digits are accepted.
//
// On failure it returns an error whose message matches Python's ValueError.
func ScalarParsePyFloat(text string) (float64, error) {
	trimmed := ScalarPyStrip(text)
	invalid := fmt.Errorf("could not convert string to float: %s", ScalarPyReprString(trimmed))
	lower := strings.ToLower(trimmed)
	if lower == "+nan" || lower == "-nan" {
		// Python accepts a signed NaN; strconv.ParseFloat does not.
		if lower == "-nan" {
			return math.Float64frombits(scalarPythonNegNaN), nil
		}
		return math.Float64frombits(scalarPythonNaN), nil
	}
	if strings.ContainsAny(lower, "xp") {
		// Python's float() accepts decimal literals (and inf/nan), but not the
		// hexadecimal floats that strconv.ParseFloat understands.
		return 0, invalid
	}
	normalized, ok := ScalarNormalizeDigits(trimmed)
	if !ok {
		return 0, invalid
	}
	value, err := scalarParseFloat(normalized)
	if err != nil {
		return 0, invalid
	}
	if math.IsNaN(value) {
		// Normalize Go's NaN bit pattern to Python's canonical quiet NaN.
		value = math.Float64frombits(scalarPythonNaN)
	}
	return value, nil
}

// ScalarNormalizeDigits replaces Unicode decimal digits in text with their
// ASCII equivalents. It returns false when a non-ASCII character that is not a
// decimal digit is found.
func ScalarNormalizeDigits(text string) (string, bool) {
	needsConversion := false
	for _, r := range text {
		if r > 0x7f {
			needsConversion = true
			break
		}
	}
	if !needsConversion {
		return text, true
	}
	var builder strings.Builder
	for _, r := range text {
		if r < 0x80 {
			builder.WriteRune(r)
			continue
		}
		digit := ScalarDigitValue(r)
		if digit < 0 {
			return "", false
		}
		scalarWriteDigit(&builder, digit)
	}
	return builder.String(), true
}

// scalarWriteDigit writes the ASCII representation of a decimal digit.
func scalarWriteDigit(builder *strings.Builder, digit int) {
	builder.WriteByte(byte('0' + digit)) //nolint:gosec // digit is in 0..9
}

// ---------------------------------------------------------------------------
// Python-style string repr
// ---------------------------------------------------------------------------

// scalarIsPyPrintable reports whether r is considered printable by Python's
// repr(): everything except control, format, surrogate, private-use,
// unassigned and separator characters, with the exception of the ASCII space.
func scalarIsPyPrintable(r rune) bool {
	if r == ' ' {
		return true
	}
	if unicode.Is(unicode.C, r) || unicode.Is(unicode.Z, r) {
		return false
	}
	return true
}

// ScalarPyReprString returns the Python repr() of a string, used to build error
// messages that match Python's output (for example "'foo' is not a valid
// scalar").
func ScalarPyReprString(text string) string {
	quote := byte('\'')
	if strings.ContainsRune(text, '\'') && !strings.ContainsRune(text, '"') {
		quote = '"'
	}

	var builder strings.Builder
	builder.WriteByte(quote)
	for index := 0; index < len(text); {
		r, size := utf8.DecodeRuneInString(text[index:])
		if r == utf8.RuneError && size == 1 {
			// Invalid UTF-8 can't occur in a Python str; show the raw byte.
			fmt.Fprintf(&builder, "\\x%02x", text[index])
			index++
			continue
		}
		index += size
		switch {
		case r == rune(quote) || r == '\\':
			builder.WriteByte('\\')
			builder.WriteRune(r)
		case r == '\t':
			builder.WriteString(`\t`)
		case r == '\n':
			builder.WriteString(`\n`)
		case r == '\r':
			builder.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&builder, "\\x%02x", r)
		case scalarIsPyPrintable(r):
			builder.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&builder, "\\x%02x", r)
		case r < 0x10000:
			fmt.Fprintf(&builder, "\\u%04x", r)
		default:
			fmt.Fprintf(&builder, "\\U%08x", r)
		}
	}
	builder.WriteByte(quote)
	return builder.String()
}

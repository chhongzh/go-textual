package textual

// Compatibility facade for package cssscalar.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

// GetSymbols returns the symbols for a number of units (Python's get_symbols).
//
// A unit with no symbol (such as UnitAuto) yields "" (Python raises KeyError).
var GetSymbols = txcssscalar.GetSymbols

// NewScalar creates a Scalar with the given value, unit and percent unit.
var NewScalar = txcssscalar.NewScalar

// NewScalarError returns a new ScalarError with the given message.
var NewScalarError = txcssscalar.NewScalarError

// NewScalarOffset creates a ScalarOffset from an x and y scalar.
var NewScalarOffset = txcssscalar.NewScalarOffset

// NewScalarParseError returns a new ScalarParseError with the given message.
var NewScalarParseError = txcssscalar.NewScalarParseError

// NewScalarResolveError returns a new ScalarResolveError with the given message.
var NewScalarResolveError = txcssscalar.NewScalarResolveError

// NullScalar is a ScalarOffset with both components zero (Python's NULL_SCALAR).
var NullScalar = txcssscalar.NullScalar

// NullScalarOffset returns a null scalar offset (0, 0), mirroring the
// ScalarOffset.null() classmethod.
var NullScalarOffset = txcssscalar.NullScalarOffset

// ParseScalar parses a string into a Scalar (Python's Scalar.parse).
//
// percentUnit is the unit that "%" resolves against; it is optional and
// defaults to UnitWidth, matching the default of Python's percent_unit
// parameter. Parsing "auto" (case-insensitive) always yields a scalar with both
// Unit and PercentUnit set to UnitAuto.
//
// It returns a *ScalarParseError if the token is not a valid scalar.
var ParseScalar = txcssscalar.ParseScalar

// PercentageStringToFloat converts a string percentage, e.g. "20%", to a float
// in the range 0 to 1 (Python's percentage_string_to_float).
//
// A string without a "%" suffix is parsed as a plain float. When a "%" suffix
// is present, the value is divided by 100 and clamped to the range 0 to 1.
//
// Python raises ValueError when the number cannot be parsed; here an error with
// a matching message is returned.
var PercentageStringToFloat = txcssscalar.PercentageStringToFloat

// ResolveCells resolves an explicit cell size, e.g. width: 10.
var ResolveCells = txcssscalar.ResolveCells

// ResolveFraction resolves a fraction unit, e.g. width: 2fr.
var ResolveFraction = txcssscalar.ResolveFraction

// ResolveHeight resolves a height unit, e.g. height: 12h.
var ResolveHeight = txcssscalar.ResolveHeight

// ResolveMap maps units to their resolver functions (Python's RESOLVE_MAP).
//
// Note that UnitPercent and UnitAuto are not in the map; percentages are
// mapped to their PercentUnit by Scalar.Resolve first.
var ResolveMap = txcssscalar.ResolveMap

// ResolveViewHeight resolves a view height unit, e.g. height: 25vh.
var ResolveViewHeight = txcssscalar.ResolveViewHeight

// ResolveViewWidth resolves a view width unit, e.g. width: 25vw.
var ResolveViewWidth = txcssscalar.ResolveViewWidth

// ResolveWidth resolves a width unit, e.g. width: 50w.
var ResolveWidth = txcssscalar.ResolveWidth

// Scalar is a numeric value and a unit (Python's Scalar NamedTuple).
type Scalar = txcssscalar.Scalar

// ScalarCopyOption modifies a copy of a Scalar (see Scalar.CopyWith).
type ScalarCopyOption = txcssscalar.ScalarCopyOption

// ScalarError is the base type for errors raised by the Scalar type
// (Python's ScalarError exception).
type ScalarError = txcssscalar.ScalarError

// ScalarFromNumber creates a scalar with cells unit (Python's
// Scalar.from_number). This is the Go equivalent of Scalar.from_number(value).
var ScalarFromNumber = txcssscalar.ScalarFromNumber

// ScalarOffset is an Offset with two Scalars, used to animate between two
// Scalars (Python's ScalarOffset NamedTuple).
type ScalarOffset = txcssscalar.ScalarOffset

// ScalarOffsetFromOffset creates a ScalarOffset from an Offset in cells
// (Python's ScalarOffset.from_offset).
var ScalarOffsetFromOffset = txcssscalar.ScalarOffsetFromOffset

// ScalarParseError is raised when a scalar couldn't be parsed from a string.
// It mirrors Python's ScalarParseError, a subclass of ScalarError.
type ScalarParseError = txcssscalar.ScalarParseError

// ScalarResolveError is raised for errors resolving scalars (unlikely to occur
// in practice). It mirrors Python's ScalarResolveError, a subclass of
// ScalarError.
type ScalarResolveError = txcssscalar.ScalarResolveError

// ScalarResolver resolves a scalar value of a single unit into an exact number
// of cells. fractionUnit is the size of 1fr (never nil when called via
// Scalar.Resolve).
type ScalarResolver = txcssscalar.ScalarResolver

// SymbolUnit maps CSS unit symbols to units (Python's SYMBOL_UNIT).
var SymbolUnit = txcssscalar.SymbolUnit

// Unit is one of the units inherited from CSS (Python's Unit enum).
//
// The numeric values match the Python enum values (CELLS = 1 ... AUTO = 8).
type Unit = txcssscalar.Unit

// UnitAuto is the "auto" unit.
const UnitAuto = txcssscalar.UnitAuto

// UnitCells is an explicit cell size, e.g. "10".
const UnitCells = txcssscalar.UnitCells

// UnitFraction is a fraction of the remaining space, e.g. "1fr".
const UnitFraction = txcssscalar.UnitFraction

// UnitHeight is a percentage of the parent height, e.g. "50h".
const UnitHeight = txcssscalar.UnitHeight

// UnitPercent is a percentage, e.g. "50%". It is resolved using the
// scalar's PercentUnit.
const UnitPercent = txcssscalar.UnitPercent

// UnitSymbol maps units to their CSS symbol (Python's UNIT_SYMBOL).
//
// Note that UnitAuto is intentionally absent, exactly as in Python, so looking
// up its symbol yields "" (Python raises KeyError).
var UnitSymbol = txcssscalar.UnitSymbol

// UnitViewHeight is a percentage of the viewport height, e.g. "25vh".
const UnitViewHeight = txcssscalar.UnitViewHeight

// UnitViewWidth is a percentage of the viewport width, e.g. "25vw".
const UnitViewWidth = txcssscalar.UnitViewWidth

// UnitWidth is a percentage of the parent width, e.g. "50w".
const UnitWidth = txcssscalar.UnitWidth

// WithScalarPercentUnit sets the percent unit of a copied scalar.
var WithScalarPercentUnit = txcssscalar.WithScalarPercentUnit

// WithScalarUnit sets the unit of a copied scalar.
var WithScalarUnit = txcssscalar.WithScalarUnit

// WithScalarValue sets the value of a copied scalar.
var WithScalarValue = txcssscalar.WithScalarValue

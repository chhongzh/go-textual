package validation

import (
	"fmt"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// validation.go is a faithful Go port of textual/validation.py.
//
// It provides the validation framework used by the Input widget and any other
// "stringly typed" input: ValidationResult, Failure, the Validator interface
// and the built-in validators Regex, Number, Integer, Length, Function and URL.
//
// Python's nested failure classes (Regex.NoResults, Number.NotANumber,
// Number.NotInRange, Integer.NotAnInteger, Length.Incorrect,
// Function.ReturnedFalse, URL.InvalidURL) are represented by a Failure.Kind
// field; the corresponding constructors (NewRegexNoResults, ...) set the kind
// and run the same description defaulting as Python's Failure.__post_init__.
//
// Custom validators embed ValidatorBase and implement Validate, mirroring
// Python's Validator subclassing pattern:
//
//	type Palindrome struct {
//	    textual.ValidatorBase
//	}
//
//	func (p *Palindrome) Validate(value string) textual.ValidationResult {
//	    if value == reverse(value) {
//	        return p.Success()
//	    }
//	    return textual.ValidatorFailure(p, nil, &value)
//	}

// ---------------------------------------------------------------------------
// ValidationResult
// ---------------------------------------------------------------------------

// ValidationResult is the result of calling a Validator's Validate method
// (Python's ValidationResult dataclass).
//
//nolint:revive // exported name is part of the public API.
type ValidationResult struct {
	// Failures is the list of reasons why the value was invalid. Empty if the
	// value is valid.
	Failures []Failure
}

// SuccessValidationResult constructs a successful ValidationResult (Python's
// ValidationResult.success).
func SuccessValidationResult() ValidationResult {
	return ValidationResult{Failures: []Failure{}}
}

// FailureValidationResult constructs a failed ValidationResult (Python's
// ValidationResult.failure).
func FailureValidationResult(failures ...Failure) ValidationResult {
	if failures == nil {
		failures = []Failure{}
	}
	return ValidationResult{Failures: failures}
}

// MergeValidationResults merges multiple ValidationResult objects into one
// (Python's ValidationResult.merge).
//
// The merged result is successful when every input is valid; otherwise it
// contains all of the input failures in order.
func MergeValidationResults(results ...ValidationResult) ValidationResult {
	isValid := true
	failures := make([]Failure, 0)
	for _, result := range results {
		if !result.IsValid() {
			isValid = false
		}
		failures = append(failures, result.Failures...)
	}
	if isValid {
		return SuccessValidationResult()
	}
	return FailureValidationResult(failures...)
}

// IsValid reports whether the validation was successful (Python's is_valid).
func (r ValidationResult) IsValid() bool { return len(r.Failures) == 0 }

// FailureDescriptions extracts the failure descriptions as strings, skipping
// failures without a description (Python's failure_descriptions).
func (r ValidationResult) FailureDescriptions() []string {
	descriptions := make([]string, 0, len(r.Failures))
	for _, failure := range r.Failures {
		if failure.Description != nil {
			descriptions = append(descriptions, *failure.Description)
		}
	}
	return descriptions
}

// ---------------------------------------------------------------------------
// Failure
// ---------------------------------------------------------------------------

// FailureKind identifies the nested Failure subclass used by the built-in
// validators (Python's Regex.NoResults, Number.NotANumber, ...).
type FailureKind string

// Failure kinds produced by the built-in validators.
const (
	// FailureKindGeneric is a plain Failure (no specific subclass).
	FailureKindGeneric FailureKind = ""
	// FailureKindRegexNoResults is Regex.NoResults: the regex did not match.
	FailureKindRegexNoResults FailureKind = "Regex.NoResults"
	// FailureKindNumberNotANumber is Number.NotANumber: the value is not a
	// valid number.
	FailureKindNumberNotANumber FailureKind = "Number.NotANumber"
	// FailureKindNumberNotInRange is Number.NotInRange: the number is outside
	// the allowed range.
	FailureKindNumberNotInRange FailureKind = "Number.NotInRange"
	// FailureKindIntegerNotAnInteger is Integer.NotAnInteger: the value is a
	// number but not an integer.
	FailureKindIntegerNotAnInteger FailureKind = "Integer.NotAnInteger"
	// FailureKindLengthIncorrect is Length.Incorrect: the length is outside the
	// allowed range.
	FailureKindLengthIncorrect FailureKind = "Length.Incorrect"
	// FailureKindFunctionReturnedFalse is Function.ReturnedFalse: the supplied
	// function returned False.
	FailureKindFunctionReturnedFalse FailureKind = "Function.ReturnedFalse"
	// FailureKindURLInvalid is URL.InvalidURL: the URL is not valid.
	FailureKindURLInvalid FailureKind = "URL.InvalidURL"
)

// Failure is information about a validation failure (Python's Failure
// dataclass).
type Failure struct {
	// Validator is the Validator which produced the failure.
	Validator Validator
	// Value is the value which resulted in validation failing, if supplied.
	Value *string
	// Description is an optional override describing this failure. It takes
	// precedence over any messages set in the Validator.
	Description *string
	// Kind identifies the nested Failure subclass (FailureKindGeneric for a
	// plain Failure).
	Kind FailureKind
}

// FailureOption configures a Failure created by NewFailure.
type FailureOption func(*Failure)

// WithFailureValue sets the value that failed validation.
func WithFailureValue(value string) FailureOption {
	return func(failure *Failure) {
		v := value
		failure.Value = &v
	}
}

// WithFailureValuePtr sets the value that failed validation (nil means None).
func WithFailureValuePtr(value *string) FailureOption {
	return func(failure *Failure) {
		if value == nil {
			failure.Value = nil
			return
		}
		v := *value
		failure.Value = &v
	}
}

// WithFailureDescription sets an explicit failure description.
func WithFailureDescription(description string) FailureOption {
	return func(failure *Failure) {
		d := description
		failure.Description = &d
	}
}

// WithFailureDescriptionPtr sets an explicit failure description (nil means
// None, so the description is derived from the validator).
func WithFailureDescriptionPtr(description *string) FailureOption {
	return func(failure *Failure) {
		if description == nil {
			failure.Description = nil
			return
		}
		d := *description
		failure.Description = &d
	}
}

// WithFailureKind sets the failure kind.
func WithFailureKind(kind FailureKind) FailureOption {
	return func(failure *Failure) { failure.Kind = kind }
}

// NewFailure creates a Failure, defaulting its description from the validator
// like Python's Failure.__post_init__: an explicit description takes priority,
// then validator.failure_description, then validator.describe_failure(self).
func NewFailure(validator Validator, options ...FailureOption) Failure {
	failure := Failure{Validator: validator}
	for _, option := range options {
		if option != nil {
			option(&failure)
		}
	}
	if failure.Description == nil && failure.Validator != nil {
		if description := failure.Validator.FailureDescription(); description != nil {
			d := *description
			failure.Description = &d
		} else if description := failure.Validator.DescribeFailure(failure); description != nil {
			d := *description
			failure.Description = &d
		}
	}
	return failure
}

// newKindFailure creates a failure of the given kind for validator.
func newKindFailure(validator Validator, kind FailureKind, value string) Failure {
	return NewFailure(validator, WithFailureValue(value), WithFailureKind(kind))
}

// NewRegexNoResults creates a Regex.NoResults failure.
func NewRegexNoResults(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindRegexNoResults, value)
}

// NewNumberNotANumber creates a Number.NotANumber failure.
func NewNumberNotANumber(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindNumberNotANumber, value)
}

// NewNumberNotInRange creates a Number.NotInRange failure.
func NewNumberNotInRange(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindNumberNotInRange, value)
}

// NewIntegerNotAnInteger creates an Integer.NotAnInteger failure.
func NewIntegerNotAnInteger(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindIntegerNotAnInteger, value)
}

// NewLengthIncorrect creates a Length.Incorrect failure.
func NewLengthIncorrect(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindLengthIncorrect, value)
}

// NewFunctionReturnedFalse creates a Function.ReturnedFalse failure.
func NewFunctionReturnedFalse(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindFunctionReturnedFalse, value)
}

// NewURLInvalid creates a URL.InvalidURL failure.
func NewURLInvalid(validator Validator, value string) Failure {
	return newKindFailure(validator, FailureKindURLInvalid, value)
}

// IsKind reports whether the failure has the given kind.
func (f Failure) IsKind(kind FailureKind) bool { return f.Kind == kind }

// ---------------------------------------------------------------------------
// Validator
// ---------------------------------------------------------------------------

// Validator is the interface implemented by validators (Python's Validator
// ABC). Custom validators typically embed ValidatorBase and implement
// Validate.
type Validator interface {
	// FailureDescription returns the description supplied to the validator's
	// constructor, or nil (Python's failure_description attribute).
	FailureDescription() *string
	// Validate validates the value and returns a ValidationResult describing
	// the outcome.
	Validate(value string) ValidationResult
	// DescribeFailure returns a fine-grained description of the failure, or
	// nil. It is only called when no other description has been supplied.
	DescribeFailure(failure Failure) *string
}

// ValidatorBase provides the default implementation of the non-abstract parts
// of Validator (Python's Validator methods success, failure and
// describe_failure). Embed it in concrete and custom validators.
type ValidatorBase struct {
	failureDescription *string
}

// NewValidatorBase creates a ValidatorBase with an optional failure
// description.
func NewValidatorBase(failureDescription *string) ValidatorBase {
	base := ValidatorBase{}
	if failureDescription != nil {
		d := *failureDescription
		base.failureDescription = &d
	}
	return base
}

// FailureDescription returns the failure description supplied to the
// validator, or nil.
func (v *ValidatorBase) FailureDescription() *string {
	if v == nil || v.failureDescription == nil {
		return nil
	}
	d := *v.failureDescription
	return &d
}

// SetFailureDescription sets the validator's failure description.
func (v *ValidatorBase) SetFailureDescription(description *string) {
	if v == nil {
		return
	}
	if description == nil {
		v.failureDescription = nil
		return
	}
	d := *description
	v.failureDescription = &d
}

// DescribeFailure returns the validator's failure description (Python's
// Validator.describe_failure default implementation).
func (v *ValidatorBase) DescribeFailure(_ Failure) *string {
	return v.FailureDescription()
}

// Success returns a successful ValidationResult (Python's Validator.success).
func (v *ValidatorBase) Success() ValidationResult {
	return SuccessValidationResult()
}

// Failure returns a failed ValidationResult (Python's Validator.failure).
//
// When no failures are supplied a single Failure is constructed for this
// validator with the given description and value; otherwise the supplied
// failures are returned (description and value are ignored, as in Python).
func (v *ValidatorBase) Failure(description *string, value *string, failures ...Failure) ValidationResult {
	var validator Validator
	if typed, ok := any(v).(Validator); ok {
		validator = typed
	}
	return validatorFailure(validator, description, value, failures...)
}

// validatorFailure implements Validator.failure for the given validator.
func validatorFailure(validator Validator, description *string, value *string, failures ...Failure) ValidationResult {
	if len(failures) > 0 {
		return ValidationResult{Failures: failures}
	}
	failure := NewFailure(
		validator,
		WithFailureDescriptionPtr(description),
		WithFailureValuePtr(value),
	)
	return ValidationResult{Failures: []Failure{failure}}
}

// ValidatorFailure implements Validator.failure for a custom validator
// (Python's Validator.failure method).
//
// Custom validators should call ValidatorFailure(v, ...) rather than the
// promoted ValidatorBase.Failure method: the promoted method cannot see the
// outer validator, so it cannot consult the outer type's DescribeFailure
// override or record the outer validator on the Failure. When failures are
// supplied they are returned as-is; otherwise a single Failure is built for
// validator using the description priority rules (explicit description, then
// validator.FailureDescription, then validator.DescribeFailure).
func ValidatorFailure(validator Validator, description *string, value *string, failures ...Failure) ValidationResult {
	return validatorFailure(validator, description, value, failures...)
}

// ---------------------------------------------------------------------------
// Regex
// ---------------------------------------------------------------------------

// Regex is a validator that checks the value matches a regex, like Python's
// re.fullmatch.
type Regex struct {
	ValidatorBase
	// Regex is the regular expression pattern (Python's Regex.regex).
	Regex string
	// Flags is the Python re flag bitmask (Python's Regex.flags).
	Flags int

	compiled   *regexp.Regexp
	compileErr error
	compiledOK bool
}

// RegexOption configures a Regex created by NewRegex.
type RegexOption func(*Regex)

// WithRegexFlags sets the flags passed to the regex match (Python's `flags`
// argument). Python's re.IGNORECASE (2), re.MULTILINE (8) and re.DOTALL (16)
// bit values are translated to Go's inline flags.
func WithRegexFlags(flags int) RegexOption {
	return func(regex *Regex) { regex.Flags = flags }
}

// WithRegexFailureDescription sets the failure description.
func WithRegexFailureDescription(description string) RegexOption {
	return func(regex *Regex) {
		d := description
		regex.SetFailureDescription(&d)
	}
}

// NewRegex creates a Regex validator (Python's Regex(regex, flags=0,
// failure_description=None)).
func NewRegex(pattern string, options ...RegexOption) *Regex {
	regex := &Regex{Regex: pattern}
	for _, option := range options {
		if option != nil {
			option(regex)
		}
	}
	regex.compiled, regex.compileErr = CompilePythonRegex(pattern, regex.Flags)
	regex.compiledOK = regex.compileErr == nil
	return regex
}

// Python re flag bit values accepted by WithRegexFlags.
const (
	regexFlagIgnoreCase = 2
	regexFlagMultiline  = 8
	regexFlagDotAll     = 16
)

// compilePythonRegex compiles a Python regular expression for full matching.
func CompilePythonRegex(pattern string, flags int) (*regexp.Regexp, error) {
	var inline strings.Builder
	if flags&regexFlagIgnoreCase != 0 {
		inline.WriteByte('i')
	}
	if flags&regexFlagMultiline != 0 {
		inline.WriteByte('m')
	}
	if flags&regexFlagDotAll != 0 {
		inline.WriteByte('s')
	}
	source := `\A(?:` + pattern + `)\z`
	if inline.Len() > 0 {
		source = "(?" + inline.String() + ")" + source
	}
	compiled, err := regexp.Compile(source)
	if err != nil {
		return nil, fmt.Errorf("invalid regular expression %q: %w", pattern, err)
	}
	return compiled, nil
}

// fullmatch reports whether the value matches the pattern in full.
func (r *Regex) fullmatch(value string) bool {
	if r.compiledOK && r.compiled != nil {
		return r.compiled.MatchString(value)
	}
	// Fall back to compiling (for a Regex built as a struct literal).
	compiled, err := CompilePythonRegex(r.Regex, r.Flags)
	if err != nil {
		return false
	}
	return compiled.MatchString(value)
}

// Validate ensures that the value matches the regex (Python's Regex.validate).
func (r *Regex) Validate(value string) ValidationResult {
	if !r.fullmatch(value) {
		return r.Failure(nil, nil, NewRegexNoResults(r, value))
	}
	return r.Success()
}

// DescribeFailure describes why the validator failed (Python's
// Regex.describe_failure).
func (r *Regex) DescribeFailure(_ Failure) *string {
	description := fmt.Sprintf(
		"Must match regular expression %s (flags=%d).",
		txpycompat.StrRepr(r.Regex), r.Flags,
	)
	return &description
}

// ---------------------------------------------------------------------------
// Number
// ---------------------------------------------------------------------------

// Number is a validator that ensures the value is a number, with an optional
// range check (Python's Number).
type Number struct {
	ValidatorBase
	// Minimum is the inclusive minimum value, or nil if unbounded.
	Minimum any
	// Maximum is the inclusive maximum value, or nil if unbounded.
	Maximum any
}

type numberConfig struct {
	minimum            any
	maximum            any
	failureDescription *string
}

// NumberOption configures a Number or Integer created by NewNumber or
// NewInteger.
type NumberOption func(*numberConfig)

// WithNumberMinimum sets the inclusive minimum value.
func WithNumberMinimum(minimum any) NumberOption {
	return func(config *numberConfig) { config.minimum = minimum }
}

// WithNumberMaximum sets the inclusive maximum value.
func WithNumberMaximum(maximum any) NumberOption {
	return func(config *numberConfig) { config.maximum = maximum }
}

// WithNumberFailureDescription sets the failure description.
func WithNumberFailureDescription(description string) NumberOption {
	return func(config *numberConfig) {
		d := description
		config.failureDescription = &d
	}
}

func applyNumberOptions(options []NumberOption) numberConfig {
	config := numberConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// NewNumber creates a Number validator (Python's Number(minimum=None,
// maximum=None, failure_description=None)).
func NewNumber(options ...NumberOption) *Number {
	config := applyNumberOptions(options)
	number := &Number{Minimum: config.minimum, Maximum: config.maximum}
	number.SetFailureDescription(config.failureDescription)
	return number
}

// Validate ensures that value is a valid number, optionally within a range
// (Python's Number.validate).
func (n *Number) Validate(value string) ValidationResult {
	return validateNumberValue(n, value, n.Minimum, n.Maximum)
}

// DescribeFailure describes why the validator failed (Python's
// Number.describe_failure).
func (n *Number) DescribeFailure(failure Failure) *string {
	switch failure.Kind {
	case FailureKindNumberNotANumber:
		return StringPtr("Must be a valid number.")
	case FailureKindNumberNotInRange:
		return numberRangeFailureDescription(n.Minimum, n.Maximum)
	default:
		return nil
	}
}

// numberRangeFailureDescription builds the NotInRange description shared by
// Number and Integer.
func numberRangeFailureDescription(minimum, maximum any) *string {
	var description string
	switch {
	case minimum == nil && maximum != nil:
		description = fmt.Sprintf("Must be less than or equal to %s.", ValidationFormatNumber(maximum))
	case minimum != nil && maximum == nil:
		description = fmt.Sprintf("Must be greater than or equal to %s.", ValidationFormatNumber(minimum))
	default:
		description = fmt.Sprintf(
			"Must be between %s and %s.",
			ValidationFormatNumber(minimum), ValidationFormatNumber(maximum),
		)
	}
	return &description
}

// validateNumberValue implements Number.validate for validator, which may be a
// *Number or an *Integer (so failures carry the right validator).
func validateNumberValue(validator Validator, value string, minimum, maximum any) ValidationResult {
	floatValue, ok := ValidationPythonFloat(value)
	if !ok {
		return FailureValidationResult(newKindFailure(validator, FailureKindNumberNotANumber, value))
	}
	if math.IsNaN(floatValue) || math.IsInf(floatValue, 0) {
		return FailureValidationResult(newKindFailure(validator, FailureKindNumberNotANumber, value))
	}
	if !validateNumberRange(floatValue, minimum, maximum) {
		return FailureValidationResult(newKindFailure(validator, FailureKindNumberNotInRange, value))
	}
	return SuccessValidationResult()
}

// validateNumberRange reports whether value is within [minimum, maximum].
func validateNumberRange(value float64, minimum, maximum any) bool {
	if minimum != nil {
		if minValue, ok := ValidationNumberAsFloat(minimum); ok && value < minValue {
			return false
		}
	}
	if maximum != nil {
		if maxValue, ok := ValidationNumberAsFloat(maximum); ok && value > maxValue {
			return false
		}
	}
	return true
}

// validationNumberAsFloat converts a numeric bound to float64.
//
//nolint:revive // exported name is part of the public API.
func ValidationNumberAsFloat(value any) (float64, bool) {
	switch number := value.(type) {
	case int:
		return float64(number), true
	case int8:
		return float64(number), true
	case int16:
		return float64(number), true
	case int32:
		return float64(number), true
	case int64:
		return float64(number), true
	case uint:
		return float64(number), true
	case uint8:
		return float64(number), true
	case uint16:
		return float64(number), true
	case uint32:
		return float64(number), true
	case uint64:
		return float64(number), true
	case float32:
		return float64(number), true
	case float64:
		return number, true
	default:
		return 0, false
	}
}

// validationFormatNumber formats a numeric bound like Python's f"{value}".
//
//nolint:revive // exported name is part of the public API.
func ValidationFormatNumber(value any) string {
	switch number := value.(type) {
	case int:
		return strconv.Itoa(number)
	case int8:
		return strconv.FormatInt(int64(number), 10)
	case int16:
		return strconv.FormatInt(int64(number), 10)
	case int32:
		return strconv.FormatInt(int64(number), 10)
	case int64:
		return strconv.FormatInt(number, 10)
	case uint:
		return strconv.FormatUint(uint64(number), 10)
	case uint8:
		return strconv.FormatUint(uint64(number), 10)
	case uint16:
		return strconv.FormatUint(uint64(number), 10)
	case uint32:
		return strconv.FormatUint(uint64(number), 10)
	case uint64:
		return strconv.FormatUint(number, 10)
	case float32:
		return ValidationFormatFloat(float64(number))
	case float64:
		return ValidationFormatFloat(number)
	default:
		return fmt.Sprint(value)
	}
}

// validationFormatFloat formats a float like Python's repr (e.g. 10.0, 1.5).
//
//nolint:revive // exported name is part of the public API.
func ValidationFormatFloat(value float64) string {
	if math.IsNaN(value) {
		return "nan"
	}
	if math.IsInf(value, 1) {
		return "inf"
	}
	if math.IsInf(value, -1) {
		return "-inf"
	}
	text := strconv.FormatFloat(value, 'g', -1, 64)
	if !strings.ContainsAny(text, ".eE") {
		text += ".0"
	}
	return text
}

// validationPythonFloat mimics Python's float(value) conversion for strings.
//
//nolint:revive // exported name is part of the public API.
func ValidationPythonFloat(value string) (float64, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return 0, false
	}
	lower := strings.ToLower(text)
	signless := strings.TrimLeft(lower, "+-")
	if signless == "inf" || signless == "infinity" || signless == "nan" {
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	}
	// Python's float() accepts any Unicode decimal digits; normalize them to
	// ASCII before parsing with strconv.
	text, ok := validationNormalizeDigits(text)
	if !ok {
		return 0, false
	}
	if strings.ContainsRune(text, '_') {
		if !validationValidNumericUnderscores(text) {
			return 0, false
		}
		text = strings.ReplaceAll(text, "_", "")
	}
	// Go's ParseFloat accepts hexadecimal floats (0x1p2) which Python rejects.
	unsigned := strings.TrimLeft(text, "+-")
	if strings.HasPrefix(unsigned, "0x") || strings.HasPrefix(unsigned, "0X") {
		return 0, false
	}
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// validationNormalizeDigits replaces non-ASCII Unicode decimal digits with
// their ASCII equivalents. It reports false if text contains a non-ASCII
// character that is not a decimal digit.
func validationNormalizeDigits(text string) (string, bool) {
	needsNormalization := false
	for _, char := range text {
		if char > unicode.MaxASCII {
			needsNormalization = true
			break
		}
	}
	if !needsNormalization {
		return text, true
	}
	// asciiDigits maps decimal digit values to their ASCII characters.
	const asciiDigits = "0123456789"
	var builder strings.Builder
	builder.Grow(len(text))
	for _, char := range text {
		if char <= unicode.MaxASCII {
			builder.WriteRune(char)
			continue
		}
		if digit, ok := ValidationDigitValue(char); ok && digit >= 0 && digit < len(asciiDigits) {
			builder.WriteByte(asciiDigits[digit])
			continue
		}
		return "", false
	}
	return builder.String(), true
}

// validationDigitValue returns the decimal value of a Unicode digit rune.
//
//nolint:revive // exported name is part of the public API.
func ValidationDigitValue(char rune) (int, bool) {
	if char >= '0' && char <= '9' {
		return int(char - '0'), true
	}
	for _, digitRange := range unicode.Digit.R16 {
		if rune(digitRange.Lo) <= char && char <= rune(digitRange.Hi) {
			if (char-rune(digitRange.Lo))%rune(digitRange.Stride) == 0 {
				return int(char - rune(digitRange.Lo)), true
			}
			return 0, false
		}
	}
	for _, digitRange := range unicode.Digit.R32 {
		lo, hi, stride, ok := digitRangeRunes(digitRange.Lo, digitRange.Hi, digitRange.Stride)
		if !ok {
			continue
		}
		if lo <= char && char <= hi {
			if (char-lo)%stride == 0 {
				return int(char - lo), true
			}
			return 0, false
		}
	}
	return 0, false
}

// digitRangeRunes converts the uint32 bounds of a Unicode digit range to
// runes. The Unicode tables only contain valid code points, so ok is false
// only for a malformed range.
func digitRangeRunes(low, high, stride uint32) (lo, hi, step rune, ok bool) {
	if low > utf8.MaxRune || high > utf8.MaxRune || stride > utf8.MaxRune {
		return 0, 0, 0, false
	}
	//nolint:gosec // bounds are checked against utf8.MaxRune above.
	return rune(low), rune(high), rune(stride), true
}

// validationValidNumericUnderscores checks Python's underscore placement rules
// for float literals (underscores only between digits).
func validationValidNumericUnderscores(text string) bool {
	index := 0
	if index < len(text) && (text[index] == '+' || text[index] == '-') {
		index++
	}
	scanDigits := func(start int) (int, bool) {
		position := start
		for position < len(text) && (validationIsASCIIDigit(text[position]) || text[position] == '_') {
			position++
		}
		return position, validationUnderscoreDigitsValid(text[start:position])
	}
	integerEnd, ok := scanDigits(index)
	if !ok {
		return false
	}
	hasDigits := integerEnd > index
	position := integerEnd
	if position < len(text) && text[position] == '.' {
		position++
		fractionEnd, ok := scanDigits(position)
		if !ok {
			return false
		}
		if fractionEnd > position {
			hasDigits = true
		}
		position = fractionEnd
	}
	if !hasDigits {
		return false
	}
	if position < len(text) && (text[position] == 'e' || text[position] == 'E') {
		position++
		if position < len(text) && (text[position] == '+' || text[position] == '-') {
			position++
		}
		exponentEnd, ok := scanDigits(position)
		if !ok || exponentEnd == position {
			return false
		}
		position = exponentEnd
	}
	return position == len(text)
}

func validationIsASCIIDigit(char byte) bool { return char >= '0' && char <= '9' }

// validationUnderscoreDigitsValid reports whether a run of digits and
// underscores does not start or end with an underscore or repeat one.
func validationUnderscoreDigitsValid(part string) bool {
	if part == "" {
		return true
	}
	if part[0] == '_' || part[len(part)-1] == '_' {
		return false
	}
	previousUnderscore := false
	for index := 0; index < len(part); index++ {
		if part[index] == '_' {
			if previousUnderscore {
				return false
			}
			previousUnderscore = true
		} else {
			previousUnderscore = false
		}
	}
	return true
}

// validationPythonInt mimics Python's int(value) conversion for strings,
// returning whether value is a valid integer literal.
func validationPythonInt(value string) bool {
	text := strings.TrimSpace(value)
	if text == "" {
		return false
	}
	runes := []rune(text)
	index := 0
	if runes[index] == '+' || runes[index] == '-' {
		index++
	}
	if index >= len(runes) {
		return false
	}
	digits := runes[index:]
	if digits[0] == '_' || digits[len(digits)-1] == '_' {
		return false
	}
	previousUnderscore := false
	hasDigit := false
	for _, char := range digits {
		if char == '_' {
			if previousUnderscore {
				return false
			}
			previousUnderscore = true
			continue
		}
		if !unicode.IsDigit(char) {
			return false
		}
		previousUnderscore = false
		hasDigit = true
	}
	return hasDigit
}

// ---------------------------------------------------------------------------
// Integer
// ---------------------------------------------------------------------------

// Integer is a validator which ensures the value is an integer within a range
// (Python's Integer, a subclass of Number).
type Integer struct {
	ValidatorBase
	// Minimum is the inclusive minimum value, or nil if unbounded.
	Minimum any
	// Maximum is the inclusive maximum value, or nil if unbounded.
	Maximum any
}

// NewInteger creates an Integer validator (Python's Integer(minimum=None,
// maximum=None, failure_description=None)).
func NewInteger(options ...NumberOption) *Integer {
	config := applyNumberOptions(options)
	integer := &Integer{Minimum: config.minimum, Maximum: config.maximum}
	integer.SetFailureDescription(config.failureDescription)
	return integer
}

// Validate ensures that value is an integer, optionally within a range
// (Python's Integer.validate).
func (i *Integer) Validate(value string) ValidationResult {
	numberResult := validateNumberValue(i, value, i.Minimum, i.Maximum)
	if !numberResult.IsValid() {
		return numberResult
	}
	if !validationPythonInt(value) {
		return FailureValidationResult(newKindFailure(i, FailureKindIntegerNotAnInteger, value))
	}
	return SuccessValidationResult()
}

// DescribeFailure describes why the validator failed (Python's
// Integer.describe_failure).
func (i *Integer) DescribeFailure(failure Failure) *string {
	switch failure.Kind {
	case FailureKindNumberNotANumber, FailureKindIntegerNotAnInteger:
		return StringPtr("Must be a valid integer.")
	case FailureKindNumberNotInRange:
		return numberRangeFailureDescription(i.Minimum, i.Maximum)
	default:
		return nil
	}
}

// ---------------------------------------------------------------------------
// Length
// ---------------------------------------------------------------------------

// Length validates that a string's length is within a range (inclusive)
// (Python's Length).
type Length struct {
	ValidatorBase
	// Minimum is the inclusive minimum length, or nil if unbounded.
	Minimum *int
	// Maximum is the inclusive maximum length, or nil if unbounded.
	Maximum *int
}

type lengthConfig struct {
	minimum            *int
	maximum            *int
	failureDescription *string
}

// LengthOption configures a Length created by NewLength.
type LengthOption func(*lengthConfig)

// WithLengthMinimum sets the inclusive minimum length.
func WithLengthMinimum(minimum int) LengthOption {
	return func(config *lengthConfig) { config.minimum = &minimum }
}

// WithLengthMaximum sets the inclusive maximum length.
func WithLengthMaximum(maximum int) LengthOption {
	return func(config *lengthConfig) { config.maximum = &maximum }
}

// WithLengthFailureDescription sets the failure description.
func WithLengthFailureDescription(description string) LengthOption {
	return func(config *lengthConfig) {
		d := description
		config.failureDescription = &d
	}
}

// NewLength creates a Length validator (Python's Length(minimum=None,
// maximum=None, failure_description=None)).
func NewLength(options ...LengthOption) *Length {
	config := lengthConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	length := &Length{Minimum: config.minimum, Maximum: config.maximum}
	length.SetFailureDescription(config.failureDescription)
	return length
}

// Validate ensures the value falls within the length constraints (Python's
// Length.validate).
func (l *Length) Validate(value string) ValidationResult {
	length := utf8.RuneCountInString(value)
	tooShort := l.Minimum != nil && length < *l.Minimum
	tooLong := l.Maximum != nil && length > *l.Maximum
	if tooShort || tooLong {
		return FailureValidationResult(NewLengthIncorrect(l, value))
	}
	return SuccessValidationResult()
}

// DescribeFailure describes why the validator failed (Python's
// Length.describe_failure).
func (l *Length) DescribeFailure(failure Failure) *string {
	if failure.Kind != FailureKindLengthIncorrect {
		return nil
	}
	var description string
	switch {
	case l.Minimum == nil && l.Maximum != nil:
		description = fmt.Sprintf("Must be shorter than %d characters.", *l.Maximum)
	case l.Minimum != nil && l.Maximum == nil:
		description = fmt.Sprintf("Must be longer than %d characters.", *l.Minimum)
	default:
		description = fmt.Sprintf("Must be between %d and %d characters.", *l.Minimum, *l.Maximum)
	}
	return &description
}

// ---------------------------------------------------------------------------
// Function
// ---------------------------------------------------------------------------

// Function is a validator which allows custom validation logic (Python's
// Function).
type Function struct {
	ValidatorBase
	// Function takes the value to validate and returns true if valid.
	Function func(string) bool
}

// NewFunction creates a Function validator (Python's Function(function,
// failure_description=None)).
func NewFunction(function func(string) bool, failureDescription ...string) *Function {
	fn := &Function{Function: function}
	if len(failureDescription) > 0 {
		description := failureDescription[0]
		fn.SetFailureDescription(&description)
	}
	return fn
}

// Validate validates that the supplied function returns true (Python's
// Function.validate).
func (f *Function) Validate(value string) ValidationResult {
	if f.Function != nil && f.Function(value) {
		return f.Success()
	}
	return f.Failure(nil, nil, NewFunctionReturnedFalse(f, value))
}

// DescribeFailure returns the validator's failure description (Python's
// Function.describe_failure).
func (f *Function) DescribeFailure(_ Failure) *string {
	return f.FailureDescription()
}

// ---------------------------------------------------------------------------
// URL
// ---------------------------------------------------------------------------

// URL is a validator that checks if a URL is valid, ensuring a scheme and
// netloc are present (Python's URL).
type URL struct {
	ValidatorBase
}

// NewURL creates a URL validator (Python's URL(failure_description=None)).
func NewURL(failureDescription ...string) *URL {
	validator := &URL{}
	if len(failureDescription) > 0 {
		description := failureDescription[0]
		validator.SetFailureDescription(&description)
	}
	return validator
}

// Validate validates that value is a valid URL (Python's URL.validate).
func (u *URL) Validate(value string) ValidationResult {
	scheme, netloc, err := validationURLParse(value)
	if err != nil || scheme == "" || netloc == "" {
		return FailureValidationResult(NewURLInvalid(u, value))
	}
	return SuccessValidationResult()
}

// DescribeFailure describes why the validator failed (Python's
// URL.describe_failure).
func (u *URL) DescribeFailure(_ Failure) *string {
	return StringPtr("Must be a valid URL.")
}

// ---------------------------------------------------------------------------
// URL parsing (subset of urllib.parse.urlparse used by URL validation)
// ---------------------------------------------------------------------------

// validationURLParse returns the scheme and netloc of url, mirroring the
// relevant parts of Python's urllib.parse.urlparse (including its ValueError
// for malformed bracketed hosts).
func validationURLParse(value string) (scheme string, netloc string, err error) {
	// _urlsplit: lstrip WHATWG C0 controls or space, remove tab/CR/LF.
	text := strings.TrimLeftFunc(value, func(r rune) bool { return r <= 0x20 })
	text = strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(text)

	// Scheme: [A-Za-z][A-Za-z0-9+.-]* followed by ':'.
	if colon := strings.IndexByte(text, ':'); colon > 0 {
		first := text[0]
		if (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') {
			validScheme := true
			for index := 0; index < colon; index++ {
				if !isURLSchemeChar(text[index]) {
					validScheme = false
					break
				}
			}
			if validScheme {
				scheme = strings.ToLower(text[:colon])
				text = text[colon+1:]
			}
		}
	}

	// Netloc: present when the remainder starts with "//".
	if strings.HasPrefix(text, "//") {
		delimiter := len(text)
		for _, char := range []byte{'/', '?', '#'} {
			if found := strings.IndexByte(text[2:], char); found >= 0 && 2+found < delimiter {
				delimiter = 2 + found
			}
		}
		netloc = text[2:delimiter]
		openBracket := strings.ContainsRune(netloc, '[')
		closeBracket := strings.ContainsRune(netloc, ']')
		if openBracket != closeBracket {
			return scheme, "", fmt.Errorf("invalid IPv6 URL")
		}
		if openBracket && closeBracket {
			if err := ValidationCheckBracketedNetloc(netloc); err != nil {
				return scheme, "", err
			}
		}
	}
	return scheme, netloc, nil
}

func isURLSchemeChar(char byte) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
		(char >= '0' && char <= '9') || char == '+' || char == '-' || char == '.'
}

// validationCheckBracketedNetloc mirrors urllib.parse._check_bracketed_netloc.
//
//nolint:revive // exported name is part of the public API.
func ValidationCheckBracketedNetloc(netloc string) error {
	hostnameAndPort := netloc
	if at := strings.LastIndexByte(netloc, '@'); at >= 0 {
		hostnameAndPort = netloc[at+1:]
	}
	beforeBracket, bracketed, hasOpen := strings.Cut(hostnameAndPort, "[")
	if hasOpen {
		if beforeBracket != "" {
			return fmt.Errorf("invalid IPv6 URL")
		}
		hostname, port, _ := strings.Cut(bracketed, "]")
		if port != "" && !strings.HasPrefix(port, ":") {
			return fmt.Errorf("invalid IPv6 URL")
		}
		return ValidationCheckBracketedHost(hostname)
	}
	hostname, _, _ := strings.Cut(hostnameAndPort, ":")
	return ValidationCheckBracketedHost(hostname)
}

// validationCheckBracketedHost mirrors urllib.parse._check_bracketed_host.
//
//nolint:revive // exported name is part of the public API.
func ValidationCheckBracketedHost(hostname string) error {
	if strings.HasPrefix(hostname, "v") || strings.HasPrefix(hostname, "V") {
		matched, _ := regexp.MatchString(`\A[vV][a-fA-F0-9]+\..+\z`, hostname)
		if !matched {
			return fmt.Errorf("IPvFuture address is invalid")
		}
		return nil
	}
	ip := net.ParseIP(hostname)
	if ip == nil {
		return fmt.Errorf("invalid IPv6 URL")
	}
	if ip.To4() != nil && !strings.ContainsRune(hostname, ':') {
		return fmt.Errorf("an IPv4 address cannot be in brackets")
	}
	return nil
}

// stringPtr returns a pointer to the given string.
func StringPtr(value string) *string { return &value }

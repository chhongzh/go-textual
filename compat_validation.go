package textual

// Compatibility facade for package validation.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txvalidation "github.com/chhongzh/go-textualize/validation"
)

// Failure is information about a validation failure (Python's Failure
// dataclass).
type Failure = txvalidation.Failure

// FailureKind identifies the nested Failure subclass used by the built-in
// validators (Python's Regex.NoResults, Number.NotANumber, ...).
type FailureKind = txvalidation.FailureKind

// FailureKindFunctionReturnedFalse is Function.ReturnedFalse: the supplied
// function returned False.
const FailureKindFunctionReturnedFalse = txvalidation.FailureKindFunctionReturnedFalse

// FailureKindGeneric is a plain Failure (no specific subclass).
const FailureKindGeneric = txvalidation.FailureKindGeneric

// FailureKindIntegerNotAnInteger is Integer.NotAnInteger: the value is a
// number but not an integer.
const FailureKindIntegerNotAnInteger = txvalidation.FailureKindIntegerNotAnInteger

// FailureKindLengthIncorrect is Length.Incorrect: the length is outside the
// allowed range.
const FailureKindLengthIncorrect = txvalidation.FailureKindLengthIncorrect

// FailureKindNumberNotANumber is Number.NotANumber: the value is not a
// valid number.
const FailureKindNumberNotANumber = txvalidation.FailureKindNumberNotANumber

// FailureKindNumberNotInRange is Number.NotInRange: the number is outside
// the allowed range.
const FailureKindNumberNotInRange = txvalidation.FailureKindNumberNotInRange

// FailureKindRegexNoResults is Regex.NoResults: the regex did not match.
const FailureKindRegexNoResults = txvalidation.FailureKindRegexNoResults

// FailureKindURLInvalid is URL.InvalidURL: the URL is not valid.
const FailureKindURLInvalid = txvalidation.FailureKindURLInvalid

// FailureOption configures a Failure created by NewFailure.
type FailureOption = txvalidation.FailureOption

// FailureValidationResult constructs a failed ValidationResult (Python's
// ValidationResult.failure).
var FailureValidationResult = txvalidation.FailureValidationResult

// Function is a validator which allows custom validation logic (Python's
// Function).
type Function = txvalidation.Function

// Integer is a validator which ensures the value is an integer within a range
// (Python's Integer, a subclass of Number).
type Integer = txvalidation.Integer

// Length validates that a string's length is within a range (inclusive)
// (Python's Length).
type Length = txvalidation.Length

// LengthOption configures a Length created by NewLength.
type LengthOption = txvalidation.LengthOption

// MergeValidationResults merges multiple ValidationResult objects into one
// (Python's ValidationResult.merge).
//
// The merged result is successful when every input is valid; otherwise it
// contains all of the input failures in order.
var MergeValidationResults = txvalidation.MergeValidationResults

// NewFailure creates a Failure, defaulting its description from the validator
// like Python's Failure.__post_init__: an explicit description takes priority,
// then validator.failure_description, then validator.describe_failure(self).
var NewFailure = txvalidation.NewFailure

// NewFunction creates a Function validator (Python's Function(function,
// failure_description=None)).
var NewFunction = txvalidation.NewFunction

// NewFunctionReturnedFalse creates a Function.ReturnedFalse failure.
var NewFunctionReturnedFalse = txvalidation.NewFunctionReturnedFalse

// NewInteger creates an Integer validator (Python's Integer(minimum=None,
// maximum=None, failure_description=None)).
var NewInteger = txvalidation.NewInteger

// NewIntegerNotAnInteger creates an Integer.NotAnInteger failure.
var NewIntegerNotAnInteger = txvalidation.NewIntegerNotAnInteger

// NewLength creates a Length validator (Python's Length(minimum=None,
// maximum=None, failure_description=None)).
var NewLength = txvalidation.NewLength

// NewLengthIncorrect creates a Length.Incorrect failure.
var NewLengthIncorrect = txvalidation.NewLengthIncorrect

// NewNumber creates a Number validator (Python's Number(minimum=None,
// maximum=None, failure_description=None)).
var NewNumber = txvalidation.NewNumber

// NewNumberNotANumber creates a Number.NotANumber failure.
var NewNumberNotANumber = txvalidation.NewNumberNotANumber

// NewNumberNotInRange creates a Number.NotInRange failure.
var NewNumberNotInRange = txvalidation.NewNumberNotInRange

// NewRegex creates a Regex validator (Python's Regex(regex, flags=0,
// failure_description=None)).
var NewRegex = txvalidation.NewRegex

// NewRegexNoResults creates a Regex.NoResults failure.
var NewRegexNoResults = txvalidation.NewRegexNoResults

// NewURL creates a URL validator (Python's URL(failure_description=None)).
var NewURL = txvalidation.NewURL

// NewURLInvalid creates a URL.InvalidURL failure.
var NewURLInvalid = txvalidation.NewURLInvalid

// NewValidatorBase creates a ValidatorBase with an optional failure
// description.
var NewValidatorBase = txvalidation.NewValidatorBase

// Number is a validator that ensures the value is a number, with an optional
// range check (Python's Number).
type Number = txvalidation.Number

// NumberOption configures a Number or Integer created by NewNumber or
// NewInteger.
type NumberOption = txvalidation.NumberOption

// Regex is a validator that checks the value matches a regex, like Python's
// re.fullmatch.
type Regex = txvalidation.Regex

// RegexOption configures a Regex created by NewRegex.
type RegexOption = txvalidation.RegexOption

// SuccessValidationResult constructs a successful ValidationResult (Python's
// ValidationResult.success).
var SuccessValidationResult = txvalidation.SuccessValidationResult

// URL is a validator that checks if a URL is valid, ensuring a scheme and
// netloc are present (Python's URL).
type URL = txvalidation.URL

// ValidationResult is the result of calling a Validator's Validate method
// (Python's ValidationResult dataclass).
type ValidationResult = txvalidation.ValidationResult

// Validator is the interface implemented by validators (Python's Validator
// ABC). Custom validators typically embed ValidatorBase and implement
// Validate.
type Validator = txvalidation.Validator

// ValidatorBase provides the default implementation of the non-abstract parts
// of Validator (Python's Validator methods success, failure and
// describe_failure). Embed it in concrete and custom validators.
type ValidatorBase = txvalidation.ValidatorBase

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
var ValidatorFailure = txvalidation.ValidatorFailure

// WithFailureDescription sets an explicit failure description.
var WithFailureDescription = txvalidation.WithFailureDescription

// WithFailureDescriptionPtr sets an explicit failure description (nil means
// None, so the description is derived from the validator).
var WithFailureDescriptionPtr = txvalidation.WithFailureDescriptionPtr

// WithFailureKind sets the failure kind.
var WithFailureKind = txvalidation.WithFailureKind

// WithFailureValue sets the value that failed validation.
var WithFailureValue = txvalidation.WithFailureValue

// WithFailureValuePtr sets the value that failed validation (nil means None).
var WithFailureValuePtr = txvalidation.WithFailureValuePtr

// WithLengthFailureDescription sets the failure description.
var WithLengthFailureDescription = txvalidation.WithLengthFailureDescription

// WithLengthMaximum sets the inclusive maximum length.
var WithLengthMaximum = txvalidation.WithLengthMaximum

// WithLengthMinimum sets the inclusive minimum length.
var WithLengthMinimum = txvalidation.WithLengthMinimum

// WithNumberFailureDescription sets the failure description.
var WithNumberFailureDescription = txvalidation.WithNumberFailureDescription

// WithNumberMaximum sets the inclusive maximum value.
var WithNumberMaximum = txvalidation.WithNumberMaximum

// WithNumberMinimum sets the inclusive minimum value.
var WithNumberMinimum = txvalidation.WithNumberMinimum

// WithRegexFailureDescription sets the failure description.
var WithRegexFailureDescription = txvalidation.WithRegexFailureDescription

// WithRegexFlags sets the flags passed to the regex match (Python's `flags`
// argument). Python's re.IGNORECASE (2), re.MULTILINE (8) and re.DOTALL (16)
// bit values are translated to Go's inline flags.
var WithRegexFlags = txvalidation.WithRegexFlags

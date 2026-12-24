package duration

import (
	"fmt"
	"regexp"

	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// duration.go is a faithful Go port of textual/_duration.py.

// DurationError indicates a general issue with a CSS duration (Python's
// DurationError exception).
//
//nolint:revive // exported name is part of the public API.
type DurationError struct {
	Message string
}

// NewDurationError creates a DurationError.
func NewDurationError(message string) *DurationError {
	return &DurationError{Message: message}
}

// Error implements the error interface.
func (e *DurationError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DurationParseError indicates a malformed duration string that could not be
// parsed (Python's DurationParseError exception).
//
//nolint:revive // exported name is part of the public API.
type DurationParseError struct {
	DurationError
}

// NewDurationParseError creates a DurationParseError.
func NewDurationParseError(message string) *DurationParseError {
	return &DurationParseError{DurationError: DurationError{Message: message}}
}

// Unwrap returns the embedded DurationError so errors.As can match it.
func (e *DurationParseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.DurationError
}

// durationMatchPattern mirrors Python's `re.compile(r"^(-?\d+\.?\d*)(s|ms)$")`.
var durationMatchPattern = regexp.MustCompile(`^(-?[0-9]+\.?[0-9]*)(s|ms)$`)

// DurationAsSeconds parses a duration string such as "2s" or "300ms" into
// seconds (Python's _duration_as_seconds).
//
// If no unit is supplied, e.g. "2", then the duration is assumed to be in
// seconds. It returns a *DurationParseError if the argument is not a valid
// duration string.
//
//nolint:revive // exported name is part of the public API.
func DurationAsSeconds(duration string) (float64, error) {
	if match := durationMatchPattern.FindStringSubmatch(duration); match != nil {
		value, err := txcssscalar.ScalarParsePyFloat(match[1])
		if err == nil {
			if match[2] == "ms" {
				return value / 1000, nil
			}
			return value, nil
		}
	}
	value, err := txcssscalar.ScalarParsePyFloat(duration)
	if err != nil {
		return 0, NewDurationParseError(fmt.Sprintf("%s is not a valid duration.", txpycompat.StrRepr(duration)))
	}
	return value, nil
}

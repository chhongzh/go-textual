package textual

// Compatibility facade for package duration.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txduration "github.com/chhongzh/go-textualize/duration"
)

// DurationAsSeconds parses a duration string such as "2s" or "300ms" into
// seconds (Python's _duration_as_seconds).
//
// If no unit is supplied, e.g. "2", then the duration is assumed to be in
// seconds. It returns a *DurationParseError if the argument is not a valid
// duration string.
var DurationAsSeconds = txduration.DurationAsSeconds

// DurationError indicates a general issue with a CSS duration (Python's
// DurationError exception).
type DurationError = txduration.DurationError

// DurationParseError indicates a malformed duration string that could not be
// parsed (Python's DurationParseError exception).
type DurationParseError = txduration.DurationParseError

// NewDurationError creates a DurationError.
var NewDurationError = txduration.NewDurationError

// NewDurationParseError creates a DurationParseError.
var NewDurationParseError = txduration.NewDurationParseError

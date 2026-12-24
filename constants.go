package textual

import (
	"math"
	"os"
	"strconv"
	"strings"
	"unicode"

	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

// This file is a faithful Go port of textual/constants.py.
//
// Python evaluates these constants at import time from environment variables
// (the module-level `Final` values). Go package variables are initialized once
// at program start in the same way. The helper functions that read and parse
// the environment are unexported, exactly as in Python (they are tested from
// within the package in utils_test.go).
//
// Optional string constants (Python's `str | None`) are represented as
// `*string`: nil means the environment variable is not set (Python's None),
// and a pointer to "" means it was set to the empty string.

// constantsDecimalDigits maps a decimal digit value (0-9) to its ASCII byte.
const constantsDecimalDigits = "0123456789"

// constantsIntPtr returns a pointer to value. It is used to pass optional
// minimum / maximum bounds to getEnvironInt.
func constantsIntPtr(value int) *int {
	return &value
}

// constantsPyIsSpace reports whether r is whitespace according to Python's
// str.isspace() / str.strip(). Go's unicode.IsSpace omits the ASCII file
// separators U+001C..U+001F, which Python includes.
func constantsPyIsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// constantsDecimalDigit reports the decimal value of a Unicode decimal digit
// (category Nd), matching Python's int() which accepts any Unicode decimal
// digits.
func constantsDecimalDigit(r rune) (int, bool) {
	if r >= '0' && r <= '9' {
		return int(r - '0'), true
	}
	if !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	// Each Unicode Nd block is a contiguous run of the digits 0-9.
	start := r
	for count := 0; count < 9; count++ {
		previous := start - 1
		if !unicode.Is(unicode.Nd, previous) {
			break
		}
		start = previous
	}
	return int(r - start), true
}

// constantsParseInt parses a base-10 integer following Python's int(str)
// rules: surrounding whitespace is ignored, a leading sign is allowed, any
// Unicode decimal digits are accepted, and single underscores may separate
// digits. Values too large for Go's int saturate to the largest / smallest
// representable int, which mirrors the way Python's arbitrary-precision
// integers behave under the min / max clamping done by getEnvironInt and
// getEnvironPort.
func constantsParseInt(text string) (int, bool) {
	text = strings.TrimFunc(text, constantsPyIsSpace)
	if text == "" {
		return 0, false
	}
	runes := []rune(text)
	sign := ""
	start := 0
	if runes[0] == '+' || runes[0] == '-' {
		if runes[0] == '-' {
			sign = "-"
		}
		start = 1
	}
	if start >= len(runes) {
		return 0, false
	}
	var digits strings.Builder
	digits.Grow(len(runes))
	previousUnderscore := false
	for index := start; index < len(runes); index++ {
		character := runes[index]
		if character == '_' {
			if digits.Len() == 0 || previousUnderscore || index == len(runes)-1 {
				return 0, false
			}
			previousUnderscore = true
			continue
		}
		digit, ok := constantsDecimalDigit(character)
		if !ok {
			return 0, false
		}
		previousUnderscore = false
		digits.WriteByte(constantsDecimalDigits[digit])
	}
	if digits.Len() == 0 {
		return 0, false
	}
	value, err := strconv.ParseInt(sign+digits.String(), 10, 64)
	if err != nil {
		// Only a range error is possible here (the digits were validated).
		if sign == "-" {
			return math.MinInt, true
		}
		return math.MaxInt, true
	}
	if value > int64(math.MaxInt) {
		return math.MaxInt, true
	}
	if value < int64(math.MinInt) {
		return math.MinInt, true
	}
	return int(value), true
}

// getEnvironBool checks an environment variable switch.
//
// It returns true if the env var is "1", otherwise false.
func getEnvironBool(name string) bool {
	return os.Getenv(name) == "1"
}

// getEnvironInt retrieves an integer environment variable.
//
// If the value is not set, or set to something other than a valid integer,
// defaultValue is returned. minimum and maximum are optional bounds (pass nil
// to omit them).
//
// As in Python, when minimum is provided it is applied and maximum is ignored;
// otherwise maximum (when provided) is applied.
func getEnvironInt(name string, defaultValue int, minimum *int, maximum *int) int {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return defaultValue
	}
	value, ok := constantsParseInt(raw)
	if !ok {
		return defaultValue
	}
	if minimum != nil {
		if value < *minimum {
			return *minimum
		}
		return value
	}
	if maximum != nil {
		if value > *maximum {
			return *maximum
		}
		return value
	}
	return value
}

// getEnvironPort gets a port number from an environment variable.
//
// Note that there is no 'minimum' here, as ports are more like names than a
// scalar value. Ports outside the range 0..65535 (or invalid values) yield
// defaultValue.
func getEnvironPort(name string, defaultValue int) int {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return defaultValue
	}
	value, ok := constantsParseInt(raw)
	if !ok {
		return defaultValue
	}
	if value < 0 || value > 65535 {
		return defaultValue
	}
	return value
}

// getEnvironString returns the value of an environment variable, or
// defaultValue if it is not set.
func getEnvironString(name string, defaultValue string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return defaultValue
}

// getEnvironOptional returns a pointer to the value of an environment
// variable, or nil if it is not set (Python's os.environ.get(name)).
func getEnvironOptional(name string) *string {
	if value, ok := os.LookupEnv(name); ok {
		return &value
	}
	return nil
}

// isValidAnimationLevel checks if a string is a valid animation level.
func isValidAnimationLevel(value string) bool {
	switch txcontracts.AnimationLevel(value) {
	case txcontracts.AnimationLevelNone, txcontracts.AnimationLevelBasic, txcontracts.AnimationLevelFull:
		return true
	default:
		return false
	}
}

// getTextualAnimations gets the value of the environment variable that
// controls textual animations.
//
// The variable can be any of the values defined by AnimationLevel. If it is
// set to an invalid value, it defaults to showing all animations ("full").
func getTextualAnimations() txcontracts.AnimationLevel {
	raw, ok := os.LookupEnv("TEXTUAL_ANIMATIONS")
	if !ok {
		raw = "FULL"
	}
	value := strings.ToLower(raw)
	if isValidAnimationLevel(value) {
		return txcontracts.AnimationLevel(value)
	}
	return txcontracts.AnimationLevelFull
}

// Debug enables debug mode (TEXTUAL_DEBUG).
var Debug = getEnvironBool("TEXTUAL_DEBUG")

// Driver is the import for a replacement driver (TEXTUAL_DRIVER), or nil.
var Driver = getEnvironOptional("TEXTUAL_DRIVER")

// DisableKittyKey disables the kitty key protocol (TEXTUAL_DISABLE_KITTY_KEY).
var DisableKittyKey = getEnvironBool("TEXTUAL_DISABLE_KITTY_KEY")

// Filters is a list of filters to apply to renderables (TEXTUAL_FILTERS).
var Filters = getEnvironString("TEXTUAL_FILTERS", "")

// LogFile is a last resort log file that appends all logs, when devtools
// isn't working (TEXTUAL_LOG), or nil.
var LogFile = getEnvironOptional("TEXTUAL_LOG")

// DevtoolsHost is the host where textual console is running
// (TEXTUAL_DEVTOOLS_HOST).
var DevtoolsHost = getEnvironString("TEXTUAL_DEVTOOLS_HOST", "127.0.0.1")

// DevtoolsPort is the port that the devtools will connect to
// (TEXTUAL_DEVTOOLS_PORT).
var DevtoolsPort = getEnvironPort("TEXTUAL_DEVTOOLS_PORT", 8081)

// ScreenshotDelay is the seconds delay before taking a screenshot
// (TEXTUAL_SCREENSHOT); -1 means no screenshot.
var ScreenshotDelay = getEnvironInt("TEXTUAL_SCREENSHOT", -1, constantsIntPtr(-1), nil)

// ScreenshotLocation is the location where screenshots should be written
// (TEXTUAL_SCREENSHOT_LOCATION), or nil.
var ScreenshotLocation = getEnvironOptional("TEXTUAL_SCREENSHOT_LOCATION")

// ScreenshotFilename is the filename to use for the screenshot
// (TEXTUAL_SCREENSHOT_FILENAME), or nil.
var ScreenshotFilename = getEnvironOptional("TEXTUAL_SCREENSHOT_FILENAME")

// Press is the keys to automatically press (TEXTUAL_PRESS).
var Press = getEnvironString("TEXTUAL_PRESS", "")

// ShowReturn writes the return value on exit (TEXTUAL_SHOW_RETURN).
var ShowReturn = getEnvironBool("TEXTUAL_SHOW_RETURN")

// MaxFPS is the maximum frames per second for updates (TEXTUAL_FPS).
var MaxFPS = getEnvironInt("TEXTUAL_FPS", 60, constantsIntPtr(1), nil)

// ColorSystem forces a color system override (TEXTUAL_COLOR_SYSTEM).
var ColorSystem = getEnvironString("TEXTUAL_COLOR_SYSTEM", "auto")

// TextualAnimations determines whether animations run or not
// (TEXTUAL_ANIMATIONS).
var TextualAnimations = getTextualAnimations()

// EscapeDelay is the delay (in seconds) before reporting an escape key (not
// used if the extended key protocol is available). It comes from ESCDELAY
// (milliseconds, default 100, minimum 1).
var EscapeDelay = float64(getEnvironInt("ESCDELAY", 100, constantsIntPtr(1), nil)) / 1000.0

// SlowThreshold is the time threshold (in milliseconds) after which a warning
// is logged if message processing exceeds this duration
// (TEXTUAL_SLOW_THRESHOLD).
var SlowThreshold = getEnvironInt("TEXTUAL_SLOW_THRESHOLD", 500, constantsIntPtr(100), nil)

// DefaultTheme is the textual theme to make default (TEXTUAL_THEME). More
// than one theme may be specified in a comma separated list; Textual uses the
// first theme that exists.
var DefaultTheme = getEnvironString("TEXTUAL_THEME", "textual-dark")

// SmoothScroll reports whether smooth scrolling is enabled
// (TEXTUAL_SMOOTH_SCROLL). Set TEXTUAL_SMOOTH_SCROLL=0 to disable it.
var SmoothScroll = getEnvironInt("TEXTUAL_SMOOTH_SCROLL", 1, nil, nil) == 1

// DimFactor is the percentage to use as opacity when converting ANSI 'dim'
// attribute to RGB (TEXTUAL_DIM_FACTOR), as a ratio.
//
// Note: mirroring the Python implementation, the minimum branch in
// getEnvironInt returns before the maximum is applied, so the maximum of 100
// is not actually enforced.
var DimFactor = float64(getEnvironInt("TEXTUAL_DIM_FACTOR", 66, constantsIntPtr(0), constantsIntPtr(100))) / 100

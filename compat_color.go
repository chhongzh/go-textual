package textual

// Compatibility facade for package color.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// ANSIColors are the names of ANSI colors (prefixed with "ansi_" in CSS).
//
// Python: ANSI_COLORS.
var ANSIColors = txcolor.ANSIColors

// ANSIIndex describes whether a Color is an ANSI color, and its index.
//
// The zero value means the color is not an ANSI color (Python's ansi=None).
// When Set is true, Index is the ANSI color index; -1 means the terminal
// default color (as produced by "ansi_default").
type ANSIIndex = txcolor.ANSIIndex

// Automatic creates an automatic color (Python: Color.automatic). Automatic
// colors resolve to white or black to provide maximum contrast. The optional
// alphaPercentage defaults to 100.0.
var Automatic = txcolor.Automatic

// Black is a constant for pure black.
var Black = txcolor.Black

// BlendColors returns a color that sits some distance between color1 and
// color2 in RGB color space.
//
// ratio is the ratio of color1 to color2: a ratio of 0 returns color1 and a
// ratio of 1 returns color2. If either color has no RGB triplet (for example a
// terminal default color) color2 is returned unchanged.
//
// It mirrors textual.renderables._blend_colors.blend_colors.
var BlendColors = txcolor.BlendColors

// Color represents a color.
//
// Colors are stored as red, green and blue components (each in the range 0 to
// 255) and an alpha value in the range 0 to 1 which defines where the color
// lies on a gradient of opaque to transparent.
//
// The zero value is (0, 0, 0, alpha=0), matching Python's Color(0, 0, 0, 0).
// Use NewColor / NewColorAlpha / NewANSIColor to build colors with the usual
// defaults (alpha = 1.0).
type Color = txcolor.Color

// ColorNameToRGB maps CSS color names (including "transparent", "ansi_*" and
// the CSS Color Module Level 4 keywords) to RGB values. Entries with alpha
// ("transparent") have four components; all others have three.
//
// Python: COLOR_NAME_TO_RGB.
var ColorNameToRGB = txcolor.ColorNameToRGB

// ColorParseError is returned when a color string fails to parse.
type ColorParseError = txcolor.ColorParseError

// ErrGradientFirstStop is returned when the first stop is not at 0.0.
var ErrGradientFirstStop = txcolor.ErrGradientFirstStop

// ErrGradientLastStop is returned when the last stop is not at 1.0.
var ErrGradientLastStop = txcolor.ErrGradientLastStop

// ErrGradientTooFewColors is returned by GradientFromColors and
// GradientFromStrings when fewer than two colors are given.
var ErrGradientTooFewColors = txcolor.ErrGradientTooFewColors

// ErrGradientTooFewStops is returned when fewer than two stops are given.
var ErrGradientTooFewStops = txcolor.ErrGradientTooFewStops

// FromHSL creates a color from HSL components (each in the range 0 to 1).
var FromHSL = txcolor.FromHSL

// FromHSV creates a color from HSV components (each in the range 0 to 1).
var FromHSV = txcolor.FromHSV

// FromRichColor creates a Color from a Rich color.
//
// A nil richColor yields Transparent. By default ANSI colors are preserved as
// ANSI colors; use WithRichANSI(false) to convert them to RGB (via the theme),
// WithRichTheme to supply a terminal theme, and WithRichForeground to select
// background resolution for the default color.
var FromRichColor = txcolor.FromRichColor

// FromRichColorOption configures FromRichColor.
type FromRichColorOption = txcolor.FromRichColorOption

// Gradient defines a color gradient: a sequence of color stops blended to
// form a spectrum.
type Gradient = txcolor.Gradient

// GradientFromColors constructs a gradient from a sequence of colors, where the
// stops are evenly spaced. At least two colors are required.
var GradientFromColors = txcolor.GradientFromColors

// GradientFromStrings constructs a gradient from a sequence of color strings
// (parsed with ParseColor), where the stops are evenly spaced. At least two
// colors are required.
var GradientFromStrings = txcolor.GradientFromStrings

// GradientOption configures a Gradient created by NewGradient,
// GradientFromColors or GradientFromStrings.
type GradientOption = txcolor.GradientOption

// GradientStop is a color at a position (0 to 1) in a gradient.
type GradientStop = txcolor.GradientStop

// HSL is a color in HSL (Hue, Saturation, Lightness) format.
type HSL = txcolor.HSL

// HSV is a color in HSV (Hue, Saturation, Value) format.
type HSV = txcolor.HSV

// Lab is a color in CIE-L*ab format.
type Lab = txcolor.Lab

// LabToRGB converts a CIE-L*ab color to RGB. The optional alpha defaults to 1.0.
//
// Uses the standard RGB color space with a D65/2⁰ standard illuminant.
// Conversion passes through the XYZ color space.
var LabToRGB = txcolor.LabToRGB

// NewANSIColor creates a color referring to an ANSI palette index.
// An index of -1 refers to the terminal default color.
var NewANSIColor = txcolor.NewANSIColor

// NewColor creates an opaque color from red, green and blue components.
var NewColor = txcolor.NewColor

// NewColorAlpha creates a color from red, green, blue and alpha components.
var NewColorAlpha = txcolor.NewColorAlpha

// NewGradient creates a color gradient that blends colors to form a spectrum.
//
// A gradient is defined by a sequence of stops consisting of a position
// (between 0 and 1) and a Color. The quality option (see WithGradientQuality)
// defines the number of steps in the gradient and defaults to 50.
//
// An error is returned if there are fewer than 2 stops, if the first stop is
// not at 0.0, or if the last stop is not at 1.0.
var NewGradient = txcolor.NewGradient

// NewRichTerminalTheme creates a terminal theme. normal holds 8 normal intensity
// colors; bright, when non-empty, holds 8 bright colors (otherwise normal is
// repeated).
var NewRichTerminalTheme = txcolor.NewRichTerminalTheme

// ParseColor parses a string containing a named color or CSS-style color.
//
// Colors may be parsed from the following formats:
//
//   - "#RGB", "#RGBA", "#RRGGBB", "#RRGGBBAA" hexadecimal color codes
//   - "rgb(R,G,B)" and "rgba(R,G,B,A)" with R, G, B in 0..255 and A in 0..1
//   - "hsl(H,S%,L%)" and "hsla(H,S%,L%,A)" with H in 0..360, S and L as
//     percentages and A in 0..1
//   - any CSS named color, "transparent", "ansi_default" and "ansi_<name>"
//
// A *ColorParseError is returned if the color is not encoded correctly; it
// carries a close-match suggestion where one exists.
var ParseColor = txcolor.ParseColor

// ParseGradientStop creates a gradient stop from a string color, parsed with
// ParseColor.
var ParseGradientStop = txcolor.ParseGradientStop

// RGBToLab converts an RGB color to the CIE-L*ab format.
//
// Uses the standard RGB color space with a D65/2⁰ standard illuminant.
// Conversion passes through the XYZ color space.
var RGBToLab = txcolor.RGBToLab

// RichColor mirrors rich.color.Color.
type RichColor = txcolor.RichColor

// RichColorFromANSI creates a Rich color from an 8-bit ANSI number.
var RichColorFromANSI = txcolor.RichColorFromANSI

// RichColorFromRGB creates a truecolor Rich color from RGB components (0..255).
var RichColorFromRGB = txcolor.RichColorFromRGB

// RichColorFromTriplet creates a truecolor Rich color from a triplet.
var RichColorFromTriplet = txcolor.RichColorFromTriplet

// RichColorTriplet mirrors rich.color_triplet.ColorTriplet.
type RichColorTriplet = txcolor.RichColorTriplet

// RichColorType mirrors rich.color.ColorType.
type RichColorType = txcolor.RichColorType

// Rich color types, matching rich.color.ColorType.
const RichColorTypeDefault = txcolor.RichColorTypeDefault

// Rich color types, matching rich.color.ColorType.
const RichColorTypeEightBit = txcolor.RichColorTypeEightBit

// Rich color types, matching rich.color.ColorType.
const RichColorTypeStandard = txcolor.RichColorTypeStandard

// Rich color types, matching rich.color.ColorType.
const RichColorTypeTrueColor = txcolor.RichColorTypeTrueColor

// Rich color types, matching rich.color.ColorType.
const RichColorTypeWindows = txcolor.RichColorTypeWindows

// RichDefaultColor returns a Rich color representing the default color.
var RichDefaultColor = txcolor.RichDefaultColor

// RichDefaultTerminalTheme mirrors rich.terminal_theme.DEFAULT_TERMINAL_THEME.
var RichDefaultTerminalTheme = txcolor.RichDefaultTerminalTheme

// RichTerminalTheme mirrors rich.terminal_theme.TerminalTheme.
type RichTerminalTheme = txcolor.RichTerminalTheme

// Transparent is a constant for transparent (equivalent to Color.parse("transparent")).
var Transparent = txcolor.Transparent

// White is a constant for pure white.
var White = txcolor.White

// WithGradientQuality sets the number of steps in the gradient (default 50).
// Increasing quality generates a smoother looking gradient at the expense of
// a little extra work to pre-calculate the colors.
var WithGradientQuality = txcolor.WithGradientQuality

// WithRichANSI sets whether ANSI colors should be returned as ANSI colors
// (true, the default) or converted to RGB (false).
var WithRichANSI = txcolor.WithRichANSI

// WithRichForeground sets whether the Rich color is treated as a foreground
// color (true, the default) or a background color (false).
var WithRichForeground = txcolor.WithRichForeground

// WithRichTheme sets the terminal theme used when converting ANSI colors to RGB.
var WithRichTheme = txcolor.WithRichTheme

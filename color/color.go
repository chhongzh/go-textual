package color

// This file is a faithful Go port of textual/color.py.
//
// It provides the Color type (with CSS-style parsing, alpha handling, blending,
// lightening/darkening in CIE-L*ab space, contrast text selection and ANSI color
// support), the HSL / HSV / Lab helper types, the Gradient type, and RGB <-> Lab
// conversion.
//
// The Rich color interoperability types (RichColor, RichColorTriplet,
// RichTerminalTheme, ...) are defined locally because github.com/chhongzh/go-rich
// does not expose its Color API yet. They mirror rich.color.Color /
// rich.color_triplet.ColorTriplet / rich.terminal_theme.TerminalTheme field for
// field, so swapping them for the rich package types later is mechanical.

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// ---------------------------------------------------------------------------
// Small value types
// ---------------------------------------------------------------------------

// HSL is a color in HSL (Hue, Saturation, Lightness) format.
type HSL struct {
	H float64 // Hue in range 0 to 1.
	S float64 // Saturation in range 0 to 1.
	L float64 // Lightness in range 0 to 1.
}

// CSS returns the HSL color in CSS format, e.g. "hsl(356,81.8%,43.1%)".
func (h HSL) CSS() string {
	asStr := func(number float64) string {
		formatted := fmt.Sprintf("%.1f", number)
		formatted = strings.TrimRight(formatted, "0")
		formatted = strings.TrimRight(formatted, ".")
		return formatted
	}
	return fmt.Sprintf("hsl(%s,%s%%,%s%%)", asStr(h.H*360), asStr(h.S*100), asStr(h.L*100))
}

// HSV is a color in HSV (Hue, Saturation, Value) format.
type HSV struct {
	H float64 // Hue in range 0 to 1.
	S float64 // Saturation in range 0 to 1.
	V float64 // Value in range 0 to 1.
}

// Lab is a color in CIE-L*ab format.
type Lab struct {
	L float64 // Lightness in range 0 to 100.
	A float64 // A axis in range -127 to 128.
	B float64 // B axis in range -127 to 128.
}

// ColorParseError is returned when a color string fails to parse.
//
//nolint:revive // legacy exported name
type ColorParseError struct {
	// Message is the human readable error message.
	Message string
	// SuggestedColor is a close color name suggestion, or "" if there is none
	// (the Python attribute is None in that case).
	SuggestedColor string
}

// Error implements the error interface.
func (e *ColorParseError) Error() string { return e.Message }

// HasSuggestion reports whether a suggested color is available.
func (e *ColorParseError) HasSuggestion() bool { return e.SuggestedColor != "" }

// ---------------------------------------------------------------------------
// Color
// ---------------------------------------------------------------------------

// ANSIIndex describes whether a Color is an ANSI color, and its index.
//
// The zero value means the color is not an ANSI color (Python's ansi=None).
// When Set is true, Index is the ANSI color index; -1 means the terminal
// default color (as produced by "ansi_default").
type ANSIIndex struct {
	Set   bool
	Index int
}

// Color represents a color.
//
// Colors are stored as red, green and blue components (each in the range 0 to
// 255) and an alpha value in the range 0 to 1 which defines where the color
// lies on a gradient of opaque to transparent.
//
// The zero value is (0, 0, 0, alpha=0), matching Python's Color(0, 0, 0, 0).
// Use NewColor / NewColorAlpha / NewANSIColor to build colors with the usual
// defaults (alpha = 1.0).
type Color struct {
	R    int       // Red component in range 0 to 255.
	G    int       // Green component in range 0 to 255.
	B    int       // Blue component in range 0 to 255.
	A    float64   // Alpha (opacity) component in range 0 to 1.
	ANSI ANSIIndex // ANSI palette index, if this is an ANSI color.
	// Auto is true if the color is automatic (automatic colors may be white or
	// black, to provide maximum contrast).
	Auto bool
}

// NewColor creates an opaque color from red, green and blue components.
func NewColor(r, g, b int) Color {
	return Color{R: r, G: g, B: b, A: 1.0}
}

// NewColorAlpha creates a color from red, green, blue and alpha components.
func NewColorAlpha(r, g, b int, a float64) Color {
	return Color{R: r, G: g, B: b, A: a}
}

// NewANSIColor creates a color referring to an ANSI palette index.
// An index of -1 refers to the terminal default color.
func NewANSIColor(index int) Color {
	return Color{A: 1.0, ANSI: ANSIIndex{Set: true, Index: index}}
}

// Automatic creates an automatic color (Python: Color.automatic). Automatic
// colors resolve to white or black to provide maximum contrast. The optional
// alphaPercentage defaults to 100.0.
func Automatic(alphaPercentage ...float64) Color {
	percentage := 100.0
	if len(alphaPercentage) > 0 {
		percentage = alphaPercentage[0]
	}
	return Color{A: percentage / 100.0, Auto: true}
}

// FromHSL creates a color from HSL components (each in the range 0 to 1).
func FromHSL(h, s, l float64) Color {
	r, g, b := colorHlsToRGB(h, l, s)
	return Color{
		R: int(r*255 + 0.5),
		G: int(g*255 + 0.5),
		B: int(b*255 + 0.5),
		A: 1.0,
	}
}

// FromHSV creates a color from HSV components (each in the range 0 to 1).
func FromHSV(h, s, v float64) Color {
	r, g, b := colorHsvToRGB(h, s, v)
	return Color{
		R: int(r*255 + 0.5),
		G: int(g*255 + 0.5),
		B: int(b*255 + 0.5),
		A: 1.0,
	}
}

// Inverse returns the inverse of this color.
func (c Color) Inverse() Color {
	return Color{R: 255 - c.R, G: 255 - c.G, B: 255 - c.B, A: c.A}
}

// IsTransparent reports whether the color is transparent (i.e. has 0 alpha and
// is not an ANSI color).
func (c Color) IsTransparent() bool {
	return c.A == 0 && !c.ANSI.Set
}

// Clamped returns this color with all values in the expected range.
func (c Color) Clamped() Color {
	return Color{
		R:    colorClampInt(c.R, 0, 255),
		G:    colorClampInt(c.G, 0, 255),
		B:    colorClampInt(c.B, 0, 255),
		A:    colorClampFloat(c.A, 0.0, 1.0),
		ANSI: c.ANSI,
		Auto: c.Auto,
	}
}

// Normalized returns the color components normalized to between 0 and 1.
func (c Color) Normalized() (r, g, b float64) {
	return float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255
}

// RGB returns the red, green and blue color components.
func (c Color) RGB() (r, g, b int) {
	return c.R, c.G, c.B
}

// HSL returns this color in HSL format.
func (c Color) HSL() HSL {
	r, g, b := c.Normalized()
	h, l, s := colorRGBToHLS(r, g, b)
	return HSL{H: h, S: s, L: l}
}

// HSV returns this color in HSV format.
func (c Color) HSV() HSV {
	r, g, b := c.Normalized()
	h, s, v := colorRGBToHSV(r, g, b)
	return HSV{H: h, S: s, V: v}
}

// Brightness returns the human perceptual brightness.
//
// A value of 1 is returned for pure white, and 0 for pure black. Other colors
// lie on a gradient between the two extremes.
func (c Color) Brightness() float64 {
	r, g, b := c.Normalized()
	return (299*r + 587*g + 114*b) / 1000
}

// Hex returns the color in CSS hex form, with 6 digits for RGB, and 8 digits
// for RGBA. ANSI colors return "ansi_default" or "ansi_<name>".
func (c Color) Hex() string {
	clamped := c.Clamped()
	if clamped.ANSI.Set {
		if clamped.ANSI.Index == -1 {
			return "ansi_default"
		}
		return "ansi_" + colorANSIColorNames[clamped.ANSI.Index]
	}
	if clamped.A == 1 {
		return fmt.Sprintf("#%02X%02X%02X", clamped.R, clamped.G, clamped.B)
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", clamped.R, clamped.G, clamped.B, int(clamped.A*255))
}

// Hex6 returns the color in CSS hex form, with 6 digits for RGB. Alpha is
// ignored.
func (c Color) Hex6() string {
	clamped := c.Clamped()
	return fmt.Sprintf("#%02X%02X%02X", clamped.R, clamped.G, clamped.B)
}

// CSS returns the color in CSS RGB or RGBA form, or the "auto" / "ansi_*"
// keyword forms where applicable.
func (c Color) CSS() string {
	if c.Auto {
		alphaPercentage := colorClampFloat(c.A, 0.0, 1.0) * 100.0
		if math.IsNaN(alphaPercentage) {
			return "auto nan%"
		}
		if alphaPercentage == 100 {
			return "auto"
		}
		if ColorPyMod(alphaPercentage, 1) == 0 {
			return fmt.Sprintf("auto %d%%", int(alphaPercentage))
		}
		return fmt.Sprintf("auto %.1f%%", alphaPercentage)
	}
	if c.ANSI.Set {
		if c.ANSI.Index == -1 {
			return "ansi_default"
		}
		return "ansi_" + colorANSIColorNames[c.ANSI.Index]
	}
	if c.A == 1 {
		return fmt.Sprintf("rgb(%d,%d,%d)", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%s)", c.R, c.G, c.B, ColorPyFloatStr(c.A))
}

// Monochrome returns a monochrome (black and white) version of this color.
func (c Color) Monochrome() Color {
	gray := int(math.RoundToEven(float64(c.R)*0.2126 + float64(c.G)*0.7152 + float64(c.B)*0.0722))
	return Color{R: gray, G: gray, B: gray, A: c.A}
}

// WithAlpha returns a new color with the given alpha.
// ANSI and automatic flags are not preserved (matching Python).
func (c Color) WithAlpha(alpha float64) Color {
	return Color{R: c.R, G: c.G, B: c.B, A: alpha}
}

// MultiplyAlpha returns a new color, multiplying the alpha by a constant.
// ANSI colors are returned unchanged.
func (c Color) MultiplyAlpha(alpha float64) Color {
	if c.ANSI.Set {
		return c
	}
	return Color{R: c.R, G: c.G, B: c.B, A: c.A * alpha, Auto: c.Auto}
}

// Blend generates a new color on a gradient between this color and destination.
//
// factor is a float between 0 and 1, where 0 is the original color, and 1 is
// the destination color. The optional alpha argument sets the alpha of the
// result; if omitted the alpha is interpolated between the two colors.
func (c Color) Blend(destination Color, factor float64, alpha ...float64) Color {
	if destination.Auto {
		destination = c.GetContrastText(destination.A)
	}
	if destination.ANSI.Set {
		return destination
	}
	if factor <= 0 {
		return c
	}
	if factor >= 1 {
		return destination
	}
	newAlpha := c.A + (destination.A-c.A)*factor
	if len(alpha) > 0 {
		newAlpha = alpha[0]
	}
	return Color{
		R: int(float64(c.R) + float64(destination.R-c.R)*factor),
		G: int(float64(c.G) + float64(destination.G-c.G)*factor),
		B: int(float64(c.B) + float64(destination.B-c.B)*factor),
		A: newAlpha,
	}
}

// Tint applies a tint to a color. Similar to Blend, but combines color and
// alpha. ANSI colors are returned unchanged.
func (c Color) Tint(color Color) Color {
	if c.ANSI.Set {
		return c
	}
	if color.ANSI.Set {
		return c
	}
	return Color{
		R: int(float64(c.R) + float64(color.R-c.R)*color.A),
		G: int(float64(c.G) + float64(color.G-c.G)*color.A),
		B: int(float64(c.B) + float64(color.B-c.B)*color.A),
		A: c.A,
	}
}

// Add implements Python's Color.__add__: it blends other over this color using
// other's alpha as the blend factor and a resulting alpha of 1.0.
func (c Color) Add(other Color) Color {
	return c.Blend(other, other.A, 1.0)
}

// Parse parses a string containing a named color or CSS-style color.
// It is equivalent to package level ParseColor.
func (c Color) Parse(colorText string) (Color, error) {
	return ParseColor(colorText)
}

// Darken darkens the color by a given amount (0-1 reduces luminance).
// The optional alpha argument sets the alpha component of the result; if
// omitted the alpha of this color is copied.
func (c Color) Darken(amount float64, alpha ...float64) Color {
	lab := RGBToLab(c)
	l, a, b := lab.L, lab.A, lab.B
	l -= amount * 100
	newAlpha := c.A
	if len(alpha) > 0 {
		newAlpha = alpha[0]
	}
	return LabToRGB(Lab{L: l, A: a, B: b}, newAlpha).Clamped()
}

// Lighten lightens the color by a given amount (0-1 increases luminance).
// The optional alpha argument sets the alpha component of the result; if
// omitted the alpha of this color is copied.
func (c Color) Lighten(amount float64, alpha ...float64) Color {
	return c.Darken(-amount, alpha...)
}

// GetContrastText returns a light or dark color that best contrasts this
// color, for use with text. The optional alpha defaults to 0.95.
func (c Color) GetContrastText(alpha ...float64) Color {
	a := 0.95
	if len(alpha) > 0 {
		a = alpha[0]
	}
	if c.Brightness() < 0.5 {
		return White.WithAlpha(a)
	}
	return Black.WithAlpha(a)
}

// RichColor returns this color encoded as a Rich color.
//
// ANSI colors map to the corresponding rich ANSI color (or the default color
// for index -1); all other colors map to a truecolor RichColor.
func (c Color) RichColor() *RichColor {
	if c.ANSI.Set {
		if c.ANSI.Index < 0 {
			return RichDefaultColor()
		}
		return RichColorFromANSI(c.ANSI.Index)
	}
	triplet := RichColorTriplet{Red: c.R, Green: c.G, Blue: c.B}
	return &RichColor{
		Name:    fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B),
		Type:    RichColorTypeTrueColor,
		Triplet: &triplet,
	}
}

// ---------------------------------------------------------------------------
// Color constants
// ---------------------------------------------------------------------------

// White is a constant for pure white.
var White = Color{R: 255, G: 255, B: 255, A: 1.0}

// Black is a constant for pure black.
var Black = Color{R: 0, G: 0, B: 0, A: 1.0}

// Transparent is a constant for transparent (equivalent to Color.parse("transparent")).
var Transparent = Color{R: 0, G: 0, B: 0, A: 0.0}

// ---------------------------------------------------------------------------
// Named colors
// ---------------------------------------------------------------------------

// colorANSIColorNames are the names of ANSI colors (prefixed with ansi_ in CSS).
var colorANSIColorNames = [...]string{
	"black",
	"red",
	"green",
	"yellow",
	"blue",
	"magenta",
	"cyan",
	"white",
	"bright_black",
	"bright_red",
	"bright_green",
	"bright_yellow",
	"bright_blue",
	"bright_magenta",
	"bright_cyan",
	"bright_white",
}

type colorNameEntry struct {
	name string
	rgba [4]int
	n    int // number of components: 3 for RGB, 4 for RGBA
}

// colorNameTable maps color names to RGB(A) values. The order of entries is
// significant: it matches the insertion order of Python's COLOR_NAME_TO_RGB
// dict, which affects the order (and therefore tie-breaking) of close-match
// suggestions.
var ColorNameTable = [...]colorNameEntry{
	{"transparent", [4]int{0, 0, 0, 0}, 4},
	{"ansi_black", [4]int{0, 0, 0}, 3},
	{"ansi_red", [4]int{128, 0, 0}, 3},
	{"ansi_green", [4]int{0, 128, 0}, 3},
	{"ansi_yellow", [4]int{128, 128, 0}, 3},
	{"ansi_blue", [4]int{0, 0, 128}, 3},
	{"ansi_magenta", [4]int{128, 0, 128}, 3},
	{"ansi_cyan", [4]int{0, 128, 128}, 3},
	{"ansi_white", [4]int{192, 192, 192}, 3},
	{"ansi_bright_black", [4]int{128, 128, 128}, 3},
	{"ansi_bright_red", [4]int{255, 0, 0}, 3},
	{"ansi_bright_green", [4]int{0, 255, 0}, 3},
	{"ansi_bright_yellow", [4]int{255, 255, 0}, 3},
	{"ansi_bright_blue", [4]int{0, 0, 255}, 3},
	{"ansi_bright_magenta", [4]int{255, 0, 255}, 3},
	{"ansi_bright_cyan", [4]int{0, 255, 255}, 3},
	{"ansi_bright_white", [4]int{255, 255, 255}, 3},
	{"black", [4]int{0, 0, 0}, 3},
	{"silver", [4]int{192, 192, 192}, 3},
	{"gray", [4]int{128, 128, 128}, 3},
	{"white", [4]int{255, 255, 255}, 3},
	{"maroon", [4]int{128, 0, 0}, 3},
	{"red", [4]int{255, 0, 0}, 3},
	{"purple", [4]int{128, 0, 128}, 3},
	{"fuchsia", [4]int{255, 0, 255}, 3},
	{"green", [4]int{0, 128, 0}, 3},
	{"lime", [4]int{0, 255, 0}, 3},
	{"olive", [4]int{128, 128, 0}, 3},
	{"yellow", [4]int{255, 255, 0}, 3},
	{"navy", [4]int{0, 0, 128}, 3},
	{"blue", [4]int{0, 0, 255}, 3},
	{"teal", [4]int{0, 128, 128}, 3},
	{"aqua", [4]int{0, 255, 255}, 3},
	{"orange", [4]int{255, 165, 0}, 3},
	{"aliceblue", [4]int{240, 248, 255}, 3},
	{"antiquewhite", [4]int{250, 235, 215}, 3},
	{"aquamarine", [4]int{127, 255, 212}, 3},
	{"azure", [4]int{240, 255, 255}, 3},
	{"beige", [4]int{245, 245, 220}, 3},
	{"bisque", [4]int{255, 228, 196}, 3},
	{"blanchedalmond", [4]int{255, 235, 205}, 3},
	{"blueviolet", [4]int{138, 43, 226}, 3},
	{"brown", [4]int{165, 42, 42}, 3},
	{"burlywood", [4]int{222, 184, 135}, 3},
	{"cadetblue", [4]int{95, 158, 160}, 3},
	{"chartreuse", [4]int{127, 255, 0}, 3},
	{"chocolate", [4]int{210, 105, 30}, 3},
	{"coral", [4]int{255, 127, 80}, 3},
	{"cornflowerblue", [4]int{100, 149, 237}, 3},
	{"cornsilk", [4]int{255, 248, 220}, 3},
	{"crimson", [4]int{220, 20, 60}, 3},
	{"cyan", [4]int{0, 255, 255}, 3},
	{"darkblue", [4]int{0, 0, 139}, 3},
	{"darkcyan", [4]int{0, 139, 139}, 3},
	{"darkgoldenrod", [4]int{184, 134, 11}, 3},
	{"darkgray", [4]int{169, 169, 169}, 3},
	{"darkgreen", [4]int{0, 100, 0}, 3},
	{"darkgrey", [4]int{169, 169, 169}, 3},
	{"darkkhaki", [4]int{189, 183, 107}, 3},
	{"darkmagenta", [4]int{139, 0, 139}, 3},
	{"darkolivegreen", [4]int{85, 107, 47}, 3},
	{"darkorange", [4]int{255, 140, 0}, 3},
	{"darkorchid", [4]int{153, 50, 204}, 3},
	{"darkred", [4]int{139, 0, 0}, 3},
	{"darksalmon", [4]int{233, 150, 122}, 3},
	{"darkseagreen", [4]int{143, 188, 143}, 3},
	{"darkslateblue", [4]int{72, 61, 139}, 3},
	{"darkslategray", [4]int{47, 79, 79}, 3},
	{"darkslategrey", [4]int{47, 79, 79}, 3},
	{"darkturquoise", [4]int{0, 206, 209}, 3},
	{"darkviolet", [4]int{148, 0, 211}, 3},
	{"deeppink", [4]int{255, 20, 147}, 3},
	{"deepskyblue", [4]int{0, 191, 255}, 3},
	{"dimgray", [4]int{105, 105, 105}, 3},
	{"dimgrey", [4]int{105, 105, 105}, 3},
	{"dodgerblue", [4]int{30, 144, 255}, 3},
	{"firebrick", [4]int{178, 34, 34}, 3},
	{"floralwhite", [4]int{255, 250, 240}, 3},
	{"forestgreen", [4]int{34, 139, 34}, 3},
	{"gainsboro", [4]int{220, 220, 220}, 3},
	{"ghostwhite", [4]int{248, 248, 255}, 3},
	{"gold", [4]int{255, 215, 0}, 3},
	{"goldenrod", [4]int{218, 165, 32}, 3},
	{"greenyellow", [4]int{173, 255, 47}, 3},
	{"grey", [4]int{128, 128, 128}, 3},
	{"honeydew", [4]int{240, 255, 240}, 3},
	{"hotpink", [4]int{255, 105, 180}, 3},
	{"indianred", [4]int{205, 92, 92}, 3},
	{"indigo", [4]int{75, 0, 130}, 3},
	{"ivory", [4]int{255, 255, 240}, 3},
	{"khaki", [4]int{240, 230, 140}, 3},
	{"lavender", [4]int{230, 230, 250}, 3},
	{"lavenderblush", [4]int{255, 240, 245}, 3},
	{"lawngreen", [4]int{124, 252, 0}, 3},
	{"lemonchiffon", [4]int{255, 250, 205}, 3},
	{"lightblue", [4]int{173, 216, 230}, 3},
	{"lightcoral", [4]int{240, 128, 128}, 3},
	{"lightcyan", [4]int{224, 255, 255}, 3},
	{"lightgoldenrodyellow", [4]int{250, 250, 210}, 3},
	{"lightgray", [4]int{211, 211, 211}, 3},
	{"lightgreen", [4]int{144, 238, 144}, 3},
	{"lightgrey", [4]int{211, 211, 211}, 3},
	{"lightpink", [4]int{255, 182, 193}, 3},
	{"lightsalmon", [4]int{255, 160, 122}, 3},
	{"lightseagreen", [4]int{32, 178, 170}, 3},
	{"lightskyblue", [4]int{135, 206, 250}, 3},
	{"lightslategray", [4]int{119, 136, 153}, 3},
	{"lightslategrey", [4]int{119, 136, 153}, 3},
	{"lightsteelblue", [4]int{176, 196, 222}, 3},
	{"lightyellow", [4]int{255, 255, 224}, 3},
	{"limegreen", [4]int{50, 205, 50}, 3},
	{"linen", [4]int{250, 240, 230}, 3},
	{"magenta", [4]int{255, 0, 255}, 3},
	{"mediumaquamarine", [4]int{102, 205, 170}, 3},
	{"mediumblue", [4]int{0, 0, 205}, 3},
	{"mediumorchid", [4]int{186, 85, 211}, 3},
	{"mediumpurple", [4]int{147, 112, 219}, 3},
	{"mediumseagreen", [4]int{60, 179, 113}, 3},
	{"mediumslateblue", [4]int{123, 104, 238}, 3},
	{"mediumspringgreen", [4]int{0, 250, 154}, 3},
	{"mediumturquoise", [4]int{72, 209, 204}, 3},
	{"mediumvioletred", [4]int{199, 21, 133}, 3},
	{"midnightblue", [4]int{25, 25, 112}, 3},
	{"mintcream", [4]int{245, 255, 250}, 3},
	{"mistyrose", [4]int{255, 228, 225}, 3},
	{"moccasin", [4]int{255, 228, 181}, 3},
	{"navajowhite", [4]int{255, 222, 173}, 3},
	{"oldlace", [4]int{253, 245, 230}, 3},
	{"olivedrab", [4]int{107, 142, 35}, 3},
	{"orangered", [4]int{255, 69, 0}, 3},
	{"orchid", [4]int{218, 112, 214}, 3},
	{"palegoldenrod", [4]int{238, 232, 170}, 3},
	{"palegreen", [4]int{152, 251, 152}, 3},
	{"paleturquoise", [4]int{175, 238, 238}, 3},
	{"palevioletred", [4]int{219, 112, 147}, 3},
	{"papayawhip", [4]int{255, 239, 213}, 3},
	{"peachpuff", [4]int{255, 218, 185}, 3},
	{"peru", [4]int{205, 133, 63}, 3},
	{"pink", [4]int{255, 192, 203}, 3},
	{"plum", [4]int{221, 160, 221}, 3},
	{"powderblue", [4]int{176, 224, 230}, 3},
	{"rosybrown", [4]int{188, 143, 143}, 3},
	{"royalblue", [4]int{65, 105, 225}, 3},
	{"saddlebrown", [4]int{139, 69, 19}, 3},
	{"salmon", [4]int{250, 128, 114}, 3},
	{"sandybrown", [4]int{244, 164, 96}, 3},
	{"seagreen", [4]int{46, 139, 87}, 3},
	{"seashell", [4]int{255, 245, 238}, 3},
	{"sienna", [4]int{160, 82, 45}, 3},
	{"skyblue", [4]int{135, 206, 235}, 3},
	{"slateblue", [4]int{106, 90, 205}, 3},
	{"slategray", [4]int{112, 128, 144}, 3},
	{"slategrey", [4]int{112, 128, 144}, 3},
	{"snow", [4]int{255, 250, 250}, 3},
	{"springgreen", [4]int{0, 255, 127}, 3},
	{"steelblue", [4]int{70, 130, 180}, 3},
	{"tan", [4]int{210, 180, 140}, 3},
	{"thistle", [4]int{216, 191, 216}, 3},
	{"tomato", [4]int{255, 99, 71}, 3},
	{"turquoise", [4]int{64, 224, 208}, 3},
	{"violet", [4]int{238, 130, 238}, 3},
	{"wheat", [4]int{245, 222, 179}, 3},
	{"whitesmoke", [4]int{245, 245, 245}, 3},
	{"yellowgreen", [4]int{154, 205, 50}, 3},
	{"rebeccapurple", [4]int{102, 51, 153}, 3},
}

var colorNameMap, colorNameOrder = func() (map[string]colorNameEntry, []string) {
	table := make(map[string]colorNameEntry, len(ColorNameTable))
	order := make([]string, 0, len(ColorNameTable))
	for _, entry := range ColorNameTable {
		table[entry.name] = entry
		order = append(order, entry.name)
	}
	return table, order
}()

func colorFromNameEntry(entry colorNameEntry) Color {
	color := Color{R: entry.rgba[0], G: entry.rgba[1], B: entry.rgba[2], A: 1.0}
	if entry.n == 4 {
		color.A = float64(entry.rgba[3])
	}
	return color
}

// ---------------------------------------------------------------------------
// Parsing
// ---------------------------------------------------------------------------

const (
	colorDecimalPattern = `-?\d+\.?\d*`
	colorPercentPattern = colorDecimalPattern + `%`
	// Python's `\s` matches Unicode whitespace; Go's only matches ASCII. The
	// ASCII control separators \x1c-\x1f are omitted because Python's float()
	// rejects them anyway.
	colorSpaceStar    = `[\t\n\v\f\r \x{85}\p{Z}]*`
	colorCommaPattern = colorSpaceStar + `,` + colorSpaceStar
	colorOpenPattern  = `\(` + colorSpaceStar
	colorClosePattern = colorSpaceStar + `\)`
	// Python's `$` also matches just before a trailing newline; emulate that.
	colorEndPattern = `\n?$`
)

var colorRegex = regexp.MustCompile(
	`^(?:` +
		`#([0-9a-fA-F]{3})` + colorEndPattern + `|` +
		`#([0-9a-fA-F]{4})` + colorEndPattern + `|` +
		`#([0-9a-fA-F]{6})` + colorEndPattern + `|` +
		`#([0-9a-fA-F]{8})` + colorEndPattern + `|` +
		`rgb` + colorOpenPattern + `(` + colorDecimalPattern + colorCommaPattern + colorDecimalPattern + colorCommaPattern + colorDecimalPattern + `)` + colorClosePattern + colorEndPattern + `|` +
		`rgba` + colorOpenPattern + `(` + colorDecimalPattern + colorCommaPattern + colorDecimalPattern + colorCommaPattern + colorDecimalPattern + colorCommaPattern + colorDecimalPattern + `)` + colorClosePattern + colorEndPattern + `|` +
		`hsl` + colorOpenPattern + `(` + colorDecimalPattern + colorCommaPattern + colorPercentPattern + colorCommaPattern + colorPercentPattern + `)` + colorClosePattern + colorEndPattern + `|` +
		`hsla` + colorOpenPattern + `(` + colorDecimalPattern + colorCommaPattern + colorPercentPattern + colorCommaPattern + colorPercentPattern + colorCommaPattern + colorDecimalPattern + `)` + colorClosePattern + colorEndPattern +
		`)`,
)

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
func ParseColor(colorText string) (Color, error) {
	if colorText == "ansi_default" {
		return Color{A: 1.0, ANSI: ANSIIndex{Set: true, Index: -1}}, nil
	}
	if strings.HasPrefix(colorText, "ansi_") {
		name := colorText[len("ansi_"):]
		for index, ansiName := range colorANSIColorNames {
			if ansiName == name {
				if entry, ok := colorNameMap[colorText]; ok {
					color := colorFromNameEntry(entry)
					color.ANSI = ANSIIndex{Set: true, Index: index}
					return color, nil
				}
			}
		}
	}
	if entry, ok := colorNameMap[colorText]; ok {
		return colorFromNameEntry(entry), nil
	}
	match := colorRegex.FindStringSubmatch(colorText)
	if match == nil {
		errorMessage := "failed to parse " + ColorPyRepr(colorText) + " as a color"
		suggestedColor := ""
		if !strings.HasPrefix(colorText, "#") && !strings.HasPrefix(colorText, "rgb") && !strings.HasPrefix(colorText, "hsl") {
			// Seems like we tried to use a color name: look for one that is close enough.
			suggestedColor = ColorGetSuggestion(colorText, colorNameOrder)
			if suggestedColor != "" {
				errorMessage += "; did you mean '" + suggestedColor + "'?"
			}
		}
		return Color{}, &ColorParseError{Message: errorMessage, SuggestedColor: suggestedColor}
	}

	switch {
	case match[1] != "":
		hex := match[1]
		return Color{
			R: colorHexDigit(hex[0]) * 17,
			G: colorHexDigit(hex[1]) * 17,
			B: colorHexDigit(hex[2]) * 17,
			A: 1.0,
		}, nil
	case match[2] != "":
		hex := match[2]
		return Color{
			R: colorHexDigit(hex[0]) * 17,
			G: colorHexDigit(hex[1]) * 17,
			B: colorHexDigit(hex[2]) * 17,
			A: float64(colorHexDigit(hex[3])*17) / 255.0,
		}, nil
	case match[3] != "":
		hex := match[3]
		return Color{
			R: colorHexPair(hex[0:2]),
			G: colorHexPair(hex[2:4]),
			B: colorHexPair(hex[4:6]),
			A: 1.0,
		}, nil
	case match[4] != "":
		hex := match[4]
		return Color{
			R: colorHexPair(hex[0:2]),
			G: colorHexPair(hex[2:4]),
			B: colorHexPair(hex[4:6]),
			A: float64(colorHexPair(hex[6:8])) / 255.0,
		}, nil
	case match[5] != "":
		parts := strings.Split(match[5], ",")
		return Color{
			R: colorClamp255(colorParseFloat(parts[0])),
			G: colorClamp255(colorParseFloat(parts[1])),
			B: colorClamp255(colorParseFloat(parts[2])),
			A: 1.0,
		}, nil
	case match[6] != "":
		parts := strings.Split(match[6], ",")
		return Color{
			R: colorClamp255(colorParseFloat(parts[0])),
			G: colorClamp255(colorParseFloat(parts[1])),
			B: colorClamp255(colorParseFloat(parts[2])),
			A: colorClampFloat(colorParseFloat(parts[3]), 0.0, 1.0),
		}, nil
	case match[7] != "":
		parts := strings.Split(match[7], ",")
		h := ColorPyMod(colorParseFloat(parts[0]), 360) / 360
		s := colorPercentageStringToFloat(parts[1])
		l := colorPercentageStringToFloat(parts[2])
		return FromHSL(h, s, l), nil
	case match[8] != "":
		parts := strings.Split(match[8], ",")
		h := ColorPyMod(colorParseFloat(parts[0]), 360) / 360
		s := colorPercentageStringToFloat(parts[1])
		l := colorPercentageStringToFloat(parts[2])
		a := colorClampFloat(colorParseFloat(parts[3]), 0.0, 1.0)
		return FromHSL(h, s, l).WithAlpha(a), nil
	default: // Can't get here if colorRegex matches.
		panic("color: regex matched but no group was captured")
	}
}

func colorHexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	default:
		return int(c-'A') + 10
	}
}

func colorHexPair(s string) int {
	return colorHexDigit(s[0])*16 + colorHexDigit(s[1])
}

// colorParseFloat parses a decimal number as matched by colorDecimalPattern.
func colorParseFloat(s string) float64 {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0 // Unreachable for regex-validated input.
	}
	return value
}

// colorPercentageStringToFloat converts a string percentage e.g. '20%' to a
// float e.g. 0.2 (clamped to 0..1).
func colorPercentageStringToFloat(s string) float64 {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		return colorClampFloat(colorParseFloat(s[:len(s)-1])/100.0, 0.0, 1.0)
	}
	return colorParseFloat(s)
}

// colorClamp255 truncates a component to an int and clamps it to 0..255.
func colorClamp255(value float64) int {
	return int(colorClampFloat(value, 0, 255))
}

// ---------------------------------------------------------------------------
// RGB <-> CIE-L*ab conversion
// ---------------------------------------------------------------------------

// RGBToLab converts an RGB color to the CIE-L*ab format.
//
// Uses the standard RGB color space with a D65/2⁰ standard illuminant.
// Conversion passes through the XYZ color space.
func RGBToLab(rgb Color) Lab {
	r, g, b := float64(rgb.R)/255, float64(rgb.G)/255, float64(rgb.B)/255

	if r > 0.04045 {
		r = math.Pow((r+0.055)/1.055, 2.4)
	} else {
		r /= 12.92
	}
	if g > 0.04045 {
		g = math.Pow((g+0.055)/1.055, 2.4)
	} else {
		g /= 12.92
	}
	if b > 0.04045 {
		b = math.Pow((b+0.055)/1.055, 2.4)
	} else {
		b /= 12.92
	}

	x := (r*41.24 + g*35.76 + b*18.05) / 95.047
	y := (r*21.26 + g*71.52 + b*7.22) / 100
	z := (r*1.93 + g*11.92 + b*95.05) / 108.883

	const off = 16 / 116.0
	if x > 0.008856 {
		x = math.Pow(x, 1.0/3.0)
	} else {
		x = 7.787*x + off
	}
	if y > 0.008856 {
		y = math.Pow(y, 1.0/3.0)
	} else {
		y = 7.787*y + off
	}
	if z > 0.008856 {
		z = math.Pow(z, 1.0/3.0)
	} else {
		z = 7.787*z + off
	}

	return Lab{L: 116*y - 16, A: 500 * (x - y), B: 200 * (y - z)}
}

// LabToRGB converts a CIE-L*ab color to RGB. The optional alpha defaults to 1.0.
//
// Uses the standard RGB color space with a D65/2⁰ standard illuminant.
// Conversion passes through the XYZ color space.
func LabToRGB(lab Lab, alpha ...float64) Color {
	y := (lab.L + 16) / 116
	x := lab.A/500 + y
	z := y - lab.B/200

	const off = 16 / 116.0
	if y > 0.2068930344 {
		y = y * y * y
	} else {
		y = (y - off) / 7.787
	}
	if x > 0.2068930344 {
		x = 0.95047 * x * x * x
	} else {
		x = 0.122059 * (x - off)
	}
	if z > 0.2068930344 {
		z = 1.08883 * z * z * z
	} else {
		z = 0.139827 * (z - off)
	}

	r := x*3.2406 + y*-1.5372 + z*-0.4986
	g := x*-0.9689 + y*1.8758 + z*0.0415
	b := x*0.0557 + y*-0.2040 + z*1.0570

	if r > 0.0031308 {
		r = 1.055*math.Pow(r, 1.0/2.4) - 0.055
	} else {
		r = 12.92 * r
	}
	if g > 0.0031308 {
		g = 1.055*math.Pow(g, 1.0/2.4) - 0.055
	} else {
		g = 12.92 * g
	}
	if b > 0.0031308 {
		b = 1.055*math.Pow(b, 1.0/2.4) - 0.055
	} else {
		b = 12.92 * b
	}

	alphaValue := 1.0
	if len(alpha) > 0 {
		alphaValue = alpha[0]
	}
	return Color{R: int(r * 255), G: int(g * 255), B: int(b * 255), A: alphaValue}
}

// ---------------------------------------------------------------------------
// Gradient
// ---------------------------------------------------------------------------

// GradientStop is a color at a position (0 to 1) in a gradient.
type GradientStop struct {
	Position float64
	Color    Color
}

// ParseGradientStop creates a gradient stop from a string color, parsed with
// ParseColor.
func ParseGradientStop(position float64, colorText string) (GradientStop, error) {
	color, err := ParseColor(colorText)
	if err != nil {
		return GradientStop{}, err
	}
	return GradientStop{Position: position, Color: color}, nil
}

type gradientConfig struct {
	quality int
}

// GradientOption configures a Gradient created by NewGradient,
// GradientFromColors or GradientFromStrings.
type GradientOption func(*gradientConfig)

// WithGradientQuality sets the number of steps in the gradient (default 50).
// Increasing quality generates a smoother looking gradient at the expense of
// a little extra work to pre-calculate the colors.
func WithGradientQuality(quality int) GradientOption {
	return func(config *gradientConfig) { config.quality = quality }
}

var (
	// ErrGradientTooFewStops is returned when fewer than two stops are given.
	ErrGradientTooFewStops = errors.New("At least 2 stops required.") //nolint:revive,staticcheck // mirrors Python rich error text
	// ErrGradientFirstStop is returned when the first stop is not at 0.0.
	ErrGradientFirstStop = errors.New("First stop must be 0.") //nolint:revive,staticcheck // mirrors Python rich error text
	// ErrGradientLastStop is returned when the last stop is not at 1.0.
	ErrGradientLastStop = errors.New("Last stop must be 1.") //nolint:revive,staticcheck // mirrors Python rich error text
	// ErrGradientTooFewColors is returned by GradientFromColors and
	// GradientFromStrings when fewer than two colors are given.
	ErrGradientTooFewColors = errors.New("Two or more colors required.") //nolint:revive,staticcheck // mirrors Python rich error text
)

// Gradient defines a color gradient: a sequence of color stops blended to
// form a spectrum.
type Gradient struct {
	stops   []GradientStop
	quality int
	colors  []Color
}

// NewGradient creates a color gradient that blends colors to form a spectrum.
//
// A gradient is defined by a sequence of stops consisting of a position
// (between 0 and 1) and a Color. The quality option (see WithGradientQuality)
// defines the number of steps in the gradient and defaults to 50.
//
// An error is returned if there are fewer than 2 stops, if the first stop is
// not at 0.0, or if the last stop is not at 1.0.
func NewGradient(stops []GradientStop, opts ...GradientOption) (*Gradient, error) {
	config := gradientConfig{quality: 50}
	for _, opt := range opts {
		opt(&config)
	}
	sorted := make([]GradientStop, len(stops))
	copy(sorted, stops)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Position < sorted[j].Position })
	if len(stops) < 2 {
		return nil, ErrGradientTooFewStops
	}
	if sorted[0].Position != 0.0 {
		return nil, ErrGradientFirstStop
	}
	if sorted[len(sorted)-1].Position != 1.0 {
		return nil, ErrGradientLastStop
	}
	return &Gradient{stops: sorted, quality: config.quality}, nil
}

// GradientFromColors constructs a gradient from a sequence of colors, where the
// stops are evenly spaced. At least two colors are required.
func GradientFromColors(colors []Color, opts ...GradientOption) (*Gradient, error) {
	if len(colors) < 2 {
		return nil, ErrGradientTooFewColors
	}
	stops := make([]GradientStop, len(colors))
	for i, color := range colors {
		stops[i] = GradientStop{Position: float64(i) / float64(len(colors)-1), Color: color}
	}
	return NewGradient(stops, opts...)
}

// GradientFromStrings constructs a gradient from a sequence of color strings
// (parsed with ParseColor), where the stops are evenly spaced. At least two
// colors are required.
func GradientFromStrings(colors []string, opts ...GradientOption) (*Gradient, error) {
	if len(colors) < 2 {
		return nil, ErrGradientTooFewColors
	}
	parsed := make([]Color, len(colors))
	for i, colorText := range colors {
		color, err := ParseColor(colorText)
		if err != nil {
			return nil, err
		}
		parsed[i] = color
	}
	return GradientFromColors(parsed, opts...)
}

// Colors returns a list of colors in the gradient. The returned slice is a
// copy; modifying it does not affect the gradient.
func (g *Gradient) Colors() []Color {
	if g.colors == nil {
		if g.quality == 1 {
			// Python: step_position / (quality - 1) raises ZeroDivisionError.
			panic("textual: Gradient quality of 1 would divide by zero")
		}
		if g.quality < 0 {
			panic("textual: Gradient quality must not be negative")
		}
		colors := make([]Color, 0, g.quality)
		position := 0
		stop1, color1 := g.stops[0].Position, g.stops[0].Color
		stop2, color2 := g.stops[1].Position, g.stops[1].Color
		for stepPosition := 0; stepPosition < g.quality; stepPosition++ {
			step := float64(stepPosition) / float64(g.quality-1)
			for step > stop2 {
				position++
				stop1, color1 = g.stops[position].Position, g.stops[position].Color
				stop2, color2 = g.stops[position+1].Position, g.stops[position+1].Color
			}
			colors = append(colors, color1.Blend(color2, (step-stop1)/(stop2-stop1)))
		}
		g.colors = colors
	}
	result := make([]Color, len(g.colors))
	copy(result, g.colors)
	return result
}

// GetColor gets a color from the gradient at a position between 0 and 1.
// Positions that are between stops return a blended color.
func (g *Gradient) GetColor(position float64) Color {
	colors := g.Colors()
	if position <= 0 {
		return colors[0]
	}
	if position >= 1 {
		return colors[len(colors)-1]
	}
	colorPosition := position * float64(g.quality-1)
	colorIndex := int(colorPosition)
	color1, color2 := colors[colorIndex], colors[colorIndex+1]
	return color1.Blend(color2, ColorPyMod(colorPosition, 1))
}

// GetRichColor gets a Rich color from the gradient at a position between 0 and 1.
func (g *Gradient) GetRichColor(position float64) *RichColor {
	return g.GetColor(position).RichColor()
}

// ---------------------------------------------------------------------------
// Rich color interoperability
// ---------------------------------------------------------------------------

// RichColorType mirrors rich.color.ColorType.
type RichColorType int

// Rich color types, matching rich.color.ColorType.
const (
	RichColorTypeDefault RichColorType = iota
	RichColorTypeStandard
	RichColorTypeEightBit
	RichColorTypeTrueColor
	RichColorTypeWindows
)

// String returns the Rich-style name of the color type.
func (t RichColorType) String() string {
	switch t {
	case RichColorTypeDefault:
		return "ColorType.DEFAULT"
	case RichColorTypeStandard:
		return "ColorType.STANDARD"
	case RichColorTypeEightBit:
		return "ColorType.EIGHT_BIT"
	case RichColorTypeTrueColor:
		return "ColorType.TRUECOLOR"
	case RichColorTypeWindows:
		return "ColorType.WINDOWS"
	default:
		return "ColorType(" + strconv.Itoa(int(t)) + ")"
	}
}

// RichColorTriplet mirrors rich.color_triplet.ColorTriplet.
type RichColorTriplet struct {
	Red   int
	Green int
	Blue  int
}

// Hex returns the triplet in CSS hex form, e.g. "#0a141e".
func (t RichColorTriplet) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", t.Red, t.Green, t.Blue)
}

// RGB returns the triplet as a CSS rgb() string, e.g. "rgb(10,20,30)".
func (t RichColorTriplet) RGB() string {
	return fmt.Sprintf("rgb(%d,%d,%d)", t.Red, t.Green, t.Blue)
}

// Normalized converts components into floats between 0 and 1.
func (t RichColorTriplet) Normalized() (r, g, b float64) {
	return float64(t.Red) / 255, float64(t.Green) / 255, float64(t.Blue) / 255
}

// RichColor mirrors rich.color.Color.
type RichColor struct {
	Name    string
	Type    RichColorType
	Number  *int
	Triplet *RichColorTriplet
}

// RichColorFromANSI creates a Rich color from an 8-bit ANSI number.
func RichColorFromANSI(number int) *RichColor {
	colorType := RichColorTypeEightBit
	if number < 16 {
		colorType = RichColorTypeStandard
	}
	n := number
	return &RichColor{Name: fmt.Sprintf("color(%d)", number), Type: colorType, Number: &n}
}

// RichColorFromTriplet creates a truecolor Rich color from a triplet.
func RichColorFromTriplet(triplet RichColorTriplet) *RichColor {
	t := triplet
	return &RichColor{Name: triplet.Hex(), Type: RichColorTypeTrueColor, Triplet: &t}
}

// RichColorFromRGB creates a truecolor Rich color from RGB components (0..255).
func RichColorFromRGB(red, green, blue float64) *RichColor {
	return RichColorFromTriplet(RichColorTriplet{Red: int(red), Green: int(green), Blue: int(blue)})
}

// RichDefaultColor returns a Rich color representing the default color.
func RichDefaultColor() *RichColor {
	return &RichColor{Name: "default", Type: RichColorTypeDefault}
}

// System returns the native color system for this color.
func (c *RichColor) System() RichColorType {
	if c.Type == RichColorTypeDefault {
		return RichColorTypeStandard
	}
	return c.Type
}

// IsSystemDefined reports whether the color is ultimately defined by the system.
func (c *RichColor) IsSystemDefined() bool {
	system := c.System()
	return system != RichColorTypeEightBit && system != RichColorTypeTrueColor
}

// IsDefault reports whether the color is a default color.
func (c *RichColor) IsDefault() bool {
	return c.Type == RichColorTypeDefault
}

// GetTruecolor returns an equivalent color triplet for this color. A nil theme
// uses RichDefaultTerminalTheme. foreground selects the foreground (true) or
// background (false) color for the default color.
func (c *RichColor) GetTruecolor(theme *RichTerminalTheme, foreground bool) RichColorTriplet {
	if theme == nil {
		theme = RichDefaultTerminalTheme
	}
	switch c.Type {
	case RichColorTypeTrueColor:
		return *c.Triplet
	case RichColorTypeEightBit:
		return richEightBitPalette[*c.Number]
	case RichColorTypeStandard:
		return theme.ANSIColors[*c.Number]
	case RichColorTypeWindows:
		return richWindowsPalette[*c.Number]
	default: // RichColorTypeDefault
		if foreground {
			return theme.ForegroundColor
		}
		return theme.BackgroundColor
	}
}

// RichTerminalTheme mirrors rich.terminal_theme.TerminalTheme.
type RichTerminalTheme struct {
	BackgroundColor RichColorTriplet
	ForegroundColor RichColorTriplet
	ANSIColors      [16]RichColorTriplet
}

// NewRichTerminalTheme creates a terminal theme. normal holds 8 normal intensity
// colors; bright, when non-empty, holds 8 bright colors (otherwise normal is
// repeated).
func NewRichTerminalTheme(background, foreground RichColorTriplet, normal []RichColorTriplet, bright []RichColorTriplet) *RichTerminalTheme {
	theme := &RichTerminalTheme{BackgroundColor: background, ForegroundColor: foreground}
	brightColors := bright
	if len(brightColors) == 0 {
		// Python: normal + (bright or normal)
		brightColors = normal
	}
	colors := append(append([]RichColorTriplet{}, normal...), brightColors...)
	copy(theme.ANSIColors[:], colors)
	return theme
}

// RichDefaultTerminalTheme mirrors rich.terminal_theme.DEFAULT_TERMINAL_THEME.
var RichDefaultTerminalTheme = NewRichTerminalTheme(
	RichColorTriplet{Red: 255, Green: 255, Blue: 255},
	RichColorTriplet{Red: 0, Green: 0, Blue: 0},
	[]RichColorTriplet{
		{0, 0, 0},
		{128, 0, 0},
		{0, 128, 0},
		{128, 128, 0},
		{0, 0, 128},
		{128, 0, 128},
		{0, 128, 128},
		{192, 192, 192},
	},
	[]RichColorTriplet{
		{128, 128, 128},
		{255, 0, 0},
		{0, 255, 0},
		{255, 255, 0},
		{0, 0, 255},
		{255, 0, 255},
		{0, 255, 255},
		{255, 255, 255},
	},
)

// richWindowsPalette mirrors rich._palettes.WINDOWS_PALETTE.
var richWindowsPalette = [16]RichColorTriplet{
	{12, 12, 12}, {197, 15, 31}, {19, 161, 14}, {193, 156, 0}, {0, 55, 218}, {136, 23, 152}, {58, 150, 221}, {204, 204, 204},
	{118, 118, 118}, {231, 72, 86}, {22, 198, 12}, {249, 241, 165}, {59, 120, 255}, {180, 0, 158}, {97, 214, 214}, {242, 242, 242},
}

// richEightBitPalette mirrors rich._palettes.EIGHT_BIT_PALETTE.
var richEightBitPalette = [256]RichColorTriplet{
	{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0}, {0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
	{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	{0, 0, 0}, {0, 0, 95}, {0, 0, 135}, {0, 0, 175}, {0, 0, 215}, {0, 0, 255}, {0, 95, 0}, {0, 95, 95},
	{0, 95, 135}, {0, 95, 175}, {0, 95, 215}, {0, 95, 255}, {0, 135, 0}, {0, 135, 95}, {0, 135, 135}, {0, 135, 175},
	{0, 135, 215}, {0, 135, 255}, {0, 175, 0}, {0, 175, 95}, {0, 175, 135}, {0, 175, 175}, {0, 175, 215}, {0, 175, 255},
	{0, 215, 0}, {0, 215, 95}, {0, 215, 135}, {0, 215, 175}, {0, 215, 215}, {0, 215, 255}, {0, 255, 0}, {0, 255, 95},
	{0, 255, 135}, {0, 255, 175}, {0, 255, 215}, {0, 255, 255}, {95, 0, 0}, {95, 0, 95}, {95, 0, 135}, {95, 0, 175},
	{95, 0, 215}, {95, 0, 255}, {95, 95, 0}, {95, 95, 95}, {95, 95, 135}, {95, 95, 175}, {95, 95, 215}, {95, 95, 255},
	{95, 135, 0}, {95, 135, 95}, {95, 135, 135}, {95, 135, 175}, {95, 135, 215}, {95, 135, 255}, {95, 175, 0}, {95, 175, 95},
	{95, 175, 135}, {95, 175, 175}, {95, 175, 215}, {95, 175, 255}, {95, 215, 0}, {95, 215, 95}, {95, 215, 135}, {95, 215, 175},
	{95, 215, 215}, {95, 215, 255}, {95, 255, 0}, {95, 255, 95}, {95, 255, 135}, {95, 255, 175}, {95, 255, 215}, {95, 255, 255},
	{135, 0, 0}, {135, 0, 95}, {135, 0, 135}, {135, 0, 175}, {135, 0, 215}, {135, 0, 255}, {135, 95, 0}, {135, 95, 95},
	{135, 95, 135}, {135, 95, 175}, {135, 95, 215}, {135, 95, 255}, {135, 135, 0}, {135, 135, 95}, {135, 135, 135}, {135, 135, 175},
	{135, 135, 215}, {135, 135, 255}, {135, 175, 0}, {135, 175, 95}, {135, 175, 135}, {135, 175, 175}, {135, 175, 215}, {135, 175, 255},
	{135, 215, 0}, {135, 215, 95}, {135, 215, 135}, {135, 215, 175}, {135, 215, 215}, {135, 215, 255}, {135, 255, 0}, {135, 255, 95},
	{135, 255, 135}, {135, 255, 175}, {135, 255, 215}, {135, 255, 255}, {175, 0, 0}, {175, 0, 95}, {175, 0, 135}, {175, 0, 175},
	{175, 0, 215}, {175, 0, 255}, {175, 95, 0}, {175, 95, 95}, {175, 95, 135}, {175, 95, 175}, {175, 95, 215}, {175, 95, 255},
	{175, 135, 0}, {175, 135, 95}, {175, 135, 135}, {175, 135, 175}, {175, 135, 215}, {175, 135, 255}, {175, 175, 0}, {175, 175, 95},
	{175, 175, 135}, {175, 175, 175}, {175, 175, 215}, {175, 175, 255}, {175, 215, 0}, {175, 215, 95}, {175, 215, 135}, {175, 215, 175},
	{175, 215, 215}, {175, 215, 255}, {175, 255, 0}, {175, 255, 95}, {175, 255, 135}, {175, 255, 175}, {175, 255, 215}, {175, 255, 255},
	{215, 0, 0}, {215, 0, 95}, {215, 0, 135}, {215, 0, 175}, {215, 0, 215}, {215, 0, 255}, {215, 95, 0}, {215, 95, 95},
	{215, 95, 135}, {215, 95, 175}, {215, 95, 215}, {215, 95, 255}, {215, 135, 0}, {215, 135, 95}, {215, 135, 135}, {215, 135, 175},
	{215, 135, 215}, {215, 135, 255}, {215, 175, 0}, {215, 175, 95}, {215, 175, 135}, {215, 175, 175}, {215, 175, 215}, {215, 175, 255},
	{215, 215, 0}, {215, 215, 95}, {215, 215, 135}, {215, 215, 175}, {215, 215, 215}, {215, 215, 255}, {215, 255, 0}, {215, 255, 95},
	{215, 255, 135}, {215, 255, 175}, {215, 255, 215}, {215, 255, 255}, {255, 0, 0}, {255, 0, 95}, {255, 0, 135}, {255, 0, 175},
	{255, 0, 215}, {255, 0, 255}, {255, 95, 0}, {255, 95, 95}, {255, 95, 135}, {255, 95, 175}, {255, 95, 215}, {255, 95, 255},
	{255, 135, 0}, {255, 135, 95}, {255, 135, 135}, {255, 135, 175}, {255, 135, 215}, {255, 135, 255}, {255, 175, 0}, {255, 175, 95},
	{255, 175, 135}, {255, 175, 175}, {255, 175, 215}, {255, 175, 255}, {255, 215, 0}, {255, 215, 95}, {255, 215, 135}, {255, 215, 175},
	{255, 215, 215}, {255, 215, 255}, {255, 255, 0}, {255, 255, 95}, {255, 255, 135}, {255, 255, 175}, {255, 255, 215}, {255, 255, 255},
	{8, 8, 8}, {18, 18, 18}, {28, 28, 28}, {38, 38, 38}, {48, 48, 48}, {58, 58, 58}, {68, 68, 68}, {78, 78, 78},
	{88, 88, 88}, {98, 98, 98}, {108, 108, 108}, {118, 118, 118}, {128, 128, 128}, {138, 138, 138}, {148, 148, 148}, {158, 158, 158},
	{168, 168, 168}, {178, 178, 178}, {188, 188, 188}, {198, 198, 198}, {208, 208, 208}, {218, 218, 218}, {228, 228, 228}, {238, 238, 238},
}

type fromRichColorConfig struct {
	theme      *RichTerminalTheme
	foreground bool
	ansi       bool
}

// FromRichColorOption configures FromRichColor.
type FromRichColorOption func(*fromRichColorConfig)

// WithRichTheme sets the terminal theme used when converting ANSI colors to RGB.
func WithRichTheme(theme *RichTerminalTheme) FromRichColorOption {
	return func(config *fromRichColorConfig) { config.theme = theme }
}

// WithRichForeground sets whether the Rich color is treated as a foreground
// color (true, the default) or a background color (false).
func WithRichForeground(foreground bool) FromRichColorOption {
	return func(config *fromRichColorConfig) { config.foreground = foreground }
}

// WithRichANSI sets whether ANSI colors should be returned as ANSI colors
// (true, the default) or converted to RGB (false).
func WithRichANSI(ansi bool) FromRichColorOption {
	return func(config *fromRichColorConfig) { config.ansi = ansi }
}

// FromRichColor creates a Color from a Rich color.
//
// A nil richColor yields Transparent. By default ANSI colors are preserved as
// ANSI colors; use WithRichANSI(false) to convert them to RGB (via the theme),
// WithRichTheme to supply a terminal theme, and WithRichForeground to select
// background resolution for the default color.
func FromRichColor(richColor *RichColor, opts ...FromRichColorOption) Color {
	config := fromRichColorConfig{foreground: true, ansi: true}
	for _, opt := range opts {
		opt(&config)
	}
	if richColor == nil {
		return Transparent
	}
	if config.ansi {
		r, g, b := 0, 0, 0
		if richColor.Triplet != nil {
			r, g, b = richColor.Triplet.Red, richColor.Triplet.Green, richColor.Triplet.Blue
		}
		switch richColor.Type {
		case RichColorTypeDefault:
			return Color{R: r, G: g, B: b, A: 1.0, ANSI: ANSIIndex{Set: true, Index: -1}}
		case RichColorTypeStandard:
			return Color{R: r, G: g, B: b, A: 1.0, ANSI: ANSIIndex{Set: true, Index: *richColor.Number}}
		case RichColorTypeEightBit, RichColorTypeTrueColor, RichColorTypeWindows:
			// Resolved to a truecolor triplet below.
		}
	}
	triplet := richColor.GetTruecolor(config.theme, config.foreground)
	color := Color{R: triplet.Red, G: triplet.Green, B: triplet.Blue, A: 1.0}
	if richColor.IsSystemDefined() && richColor.Number != nil {
		color.ANSI = ANSIIndex{Set: true, Index: *richColor.Number}
	}
	return color
}

// ---------------------------------------------------------------------------
// Color space helpers (ported from Python's colorsys module)
// ---------------------------------------------------------------------------

const (
	colorOneThird = 1.0 / 3.0
	colorOneSixth = 1.0 / 6.0
	colorTwoThird = 2.0 / 3.0
)

func colorV(m1, m2, hue float64) float64 {
	hue = ColorPyMod(hue, 1.0)
	if hue < colorOneSixth {
		return m1 + (m2-m1)*hue*6.0
	}
	if hue < 0.5 {
		return m2
	}
	if hue < colorTwoThird {
		return m1 + (m2-m1)*(colorTwoThird-hue)*6.0
	}
	return m1
}

// colorHlsToRGB is a port of colorsys.hls_to_rgb.
func colorHlsToRGB(h, l, s float64) (float64, float64, float64) {
	if s == 0.0 {
		return l, l, l
	}
	var m2 float64
	if l <= 0.5 {
		m2 = l * (1.0 + s)
	} else {
		m2 = l + s - (l * s)
	}
	m1 := 2.0*l - m2
	return colorV(m1, m2, h+colorOneThird), colorV(m1, m2, h), colorV(m1, m2, h-colorOneThird)
}

// colorRGBToHLS is a port of colorsys.rgb_to_hls.
func colorRGBToHLS(r, g, b float64) (h, l, s float64) {
	maxc := math.Max(r, math.Max(g, b))
	minc := math.Min(r, math.Min(g, b))
	sumc := maxc + minc
	rangec := maxc - minc
	l = sumc / 2.0
	if minc == maxc {
		return 0.0, l, 0.0
	}
	if l <= 0.5 {
		s = rangec / sumc
	} else {
		s = rangec / (2.0 - maxc - minc)
	}
	rc := (maxc - r) / rangec
	gc := (maxc - g) / rangec
	bc := (maxc - b) / rangec
	h = colorHue(maxc, r, g, rc, gc, bc)
	return h, l, s
}

// colorHue computes the hue component shared by colorsys.rgb_to_hls and
// colorsys.rgb_to_hsv.
func colorHue(maxc, r, g, rc, gc, bc float64) float64 {
	var h float64
	switch maxc {
	case r:
		h = bc - gc
	case g:
		h = 2.0 + rc - bc
	default:
		h = 4.0 + gc - rc
	}
	return ColorPyMod(h/6.0, 1.0)
}

// colorRGBToHSV is a port of colorsys.rgb_to_hsv.
func colorRGBToHSV(r, g, b float64) (h, s, v float64) {
	maxc := math.Max(r, math.Max(g, b))
	minc := math.Min(r, math.Min(g, b))
	v = maxc
	if minc == maxc {
		return 0.0, 0.0, v
	}
	s = (maxc - minc) / maxc
	rc := (maxc - r) / (maxc - minc)
	gc := (maxc - g) / (maxc - minc)
	bc := (maxc - b) / (maxc - minc)
	h = colorHue(maxc, r, g, rc, gc, bc)
	return h, s, v
}

// colorHsvToRGB is a port of colorsys.hsv_to_rgb.
func colorHsvToRGB(h, s, v float64) (float64, float64, float64) {
	if s == 0.0 {
		return v, v, v
	}
	i := int(h * 6.0)
	f := h*6.0 - float64(i)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))
	i = ((i % 6) + 6) % 6
	switch i {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	default: // 5
		return v, p, q
	}
}

// ---------------------------------------------------------------------------
// Numeric helpers with Python semantics
// ---------------------------------------------------------------------------

func colorClampInt(value, minimum, maximum int) int {
	if minimum > maximum {
		minimum, maximum = maximum, minimum
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func colorClampFloat(value, minimum, maximum float64) float64 {
	if minimum > maximum {
		minimum, maximum = maximum, minimum
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

// colorPyMod implements Python's float modulo operator (the result has the
// sign of the divisor).
//
//nolint:revive // legacy exported name
func ColorPyMod(x, y float64) float64 {
	mod := math.Mod(x, y)
	if mod != 0 {
		if (y < 0) != (mod < 0) {
			mod += y
		}
		return mod
	}
	return math.Copysign(0, y)
}

// colorPyFloatStr formats a float like Python's str(float) / repr(float):
// the shortest representation that round-trips, switching to scientific
// notation for exponents below -4 or at least 16.
//
//nolint:revive // legacy exported name
func ColorPyFloatStr(f float64) string {
	if math.IsNaN(f) {
		return "nan"
	}
	if math.IsInf(f, 1) {
		return "inf"
	}
	if math.IsInf(f, -1) {
		return "-inf"
	}
	negative := math.Signbit(f)
	abs := math.Abs(f)
	scientific := strconv.FormatFloat(abs, 'e', -1, 64)
	mantissa, exponentText, _ := strings.Cut(scientific, "e")
	exponent, _ := strconv.Atoi(exponentText)
	digits := strings.Replace(mantissa, ".", "", 1)

	var out string
	switch {
	case exponent >= 0 && exponent < 16:
		if len(digits) > exponent+1 {
			out = digits[:exponent+1] + "." + digits[exponent+1:]
		} else {
			out = digits + strings.Repeat("0", exponent+1-len(digits)) + ".0"
		}
	case exponent >= -4 && exponent < 0:
		out = "0." + strings.Repeat("0", -exponent-1) + digits
	default:
		if len(digits) > 1 {
			out = digits[:1] + "." + digits[1:]
		} else {
			out = digits
		}
		sign := "+"
		if exponent < 0 {
			sign = "-"
			exponent = -exponent
		}
		out += fmt.Sprintf("e%s%02d", sign, exponent)
	}
	if negative {
		out = "-" + out
	}
	return out
}

// colorPyRepr formats a string like Python's repr().
//
//nolint:revive // legacy exported name
func ColorPyRepr(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var builder strings.Builder
	builder.WriteByte(quote)
	for _, r := range s {
		switch {
		case r == '\\':
			builder.WriteString(`\\`)
		case r == '\n':
			builder.WriteString(`\n`)
		case r == '\r':
			builder.WriteString(`\r`)
		case r == '\t':
			builder.WriteString(`\t`)
		case r == rune(quote):
			builder.WriteByte('\\')
			builder.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&builder, `\x%02x`, r)
		case unicode.IsPrint(r):
			builder.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&builder, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&builder, `\u%04x`, r)
		default:
			fmt.Fprintf(&builder, `\U%08x`, r)
		}
	}
	builder.WriteByte(quote)
	return builder.String()
}

// ---------------------------------------------------------------------------
// difflib.SequenceMatcher based suggestions
// ---------------------------------------------------------------------------

// colorSequenceMatcher is a minimal port of Python's difflib.SequenceMatcher
// (with no isjunk function), implementing just enough to reproduce
// difflib.get_close_matches for color name suggestions.
type colorSequenceMatcher struct {
	a                  []rune
	b                  []rune
	b2j                map[rune][]int
	fullbcount         map[rune]int
	matchingBlocks     [][3]int
	haveMatchingBlocks bool
}

func (m *colorSequenceMatcher) setSeq1(a string) {
	m.a = []rune(a)
	m.matchingBlocks = nil
	m.haveMatchingBlocks = false
}

func (m *colorSequenceMatcher) setSeq2(b string) {
	m.b = []rune(b)
	b2j := make(map[rune][]int, len(m.b))
	for i, elt := range m.b {
		b2j[elt] = append(b2j[elt], i)
	}
	// difflib's automatic popular-element junk heuristic (autojunk=True).
	if len(m.b) >= 200 {
		ntest := len(m.b)/100 + 1
		for elt, indices := range b2j {
			if len(indices) > ntest {
				delete(b2j, elt)
			}
		}
	}
	m.b2j = b2j
	m.fullbcount = nil
	m.matchingBlocks = nil
	m.haveMatchingBlocks = false
}

func (m *colorSequenceMatcher) findLongestMatch(alo, ahi, blo, bhi int) (int, int, int) {
	a, b, b2j := m.a, m.b, m.b2j
	besti, bestj, bestsize := alo, blo, 0
	j2len := map[int]int{}
	for i := alo; i < ahi; i++ {
		newj2len := map[int]int{}
		for _, j := range b2j[a[i]] {
			if j < blo {
				continue
			}
			if j >= bhi {
				break
			}
			k := j2len[j-1] + 1
			newj2len[j] = k
			if k > bestsize {
				besti, bestj, bestsize = i-k+1, j-k+1, k
			}
		}
		j2len = newj2len
	}
	// The junk-aware extension loops in difflib are no-ops because no isjunk
	// function is used, so only the plain extensions are needed here.
	for besti > alo && bestj > blo && a[besti-1] == b[bestj-1] {
		besti, bestj, bestsize = besti-1, bestj-1, bestsize+1
	}
	for besti+bestsize < ahi && bestj+bestsize < bhi && a[besti+bestsize] == b[bestj+bestsize] {
		bestsize++
	}
	return besti, bestj, bestsize
}

func (m *colorSequenceMatcher) getMatchingBlocks() [][3]int {
	if m.haveMatchingBlocks {
		return m.matchingBlocks
	}
	la, lb := len(m.a), len(m.b)
	queue := [][4]int{{0, la, 0, lb}}
	var matchingBlocks [][3]int
	for len(queue) > 0 {
		quad := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		alo, ahi, blo, bhi := quad[0], quad[1], quad[2], quad[3]
		i, j, k := m.findLongestMatch(alo, ahi, blo, bhi)
		if k > 0 {
			matchingBlocks = append(matchingBlocks, [3]int{i, j, k})
			if alo < i && blo < j {
				queue = append(queue, [4]int{alo, i, blo, j})
			}
			if i+k < ahi && j+k < bhi {
				queue = append(queue, [4]int{i + k, ahi, j + k, bhi})
			}
		}
	}
	sort.Slice(matchingBlocks, func(x, y int) bool {
		return slices.Compare(matchingBlocks[x][:], matchingBlocks[y][:]) < 0
	})
	i1, j1, k1 := 0, 0, 0
	var nonAdjacent [][3]int
	for _, block := range matchingBlocks {
		i2, j2, k2 := block[0], block[1], block[2]
		if i1+k1 == i2 && j1+k1 == j2 {
			k1 += k2
		} else {
			if k1 > 0 {
				nonAdjacent = append(nonAdjacent, [3]int{i1, j1, k1})
			}
			i1, j1, k1 = i2, j2, k2
		}
	}
	if k1 > 0 {
		nonAdjacent = append(nonAdjacent, [3]int{i1, j1, k1})
	}
	nonAdjacent = append(nonAdjacent, [3]int{la, lb, 0})
	m.matchingBlocks = nonAdjacent
	m.haveMatchingBlocks = true
	return nonAdjacent
}

func colorCalculateRatio(matches, length int) float64 {
	if length > 0 {
		return 2.0 * float64(matches) / float64(length)
	}
	return 1.0
}

func (m *colorSequenceMatcher) ratio() float64 {
	matches := 0
	for _, block := range m.getMatchingBlocks() {
		matches += block[2]
	}
	return colorCalculateRatio(matches, len(m.a)+len(m.b))
}

func (m *colorSequenceMatcher) quickRatio() float64 {
	if m.fullbcount == nil {
		counts := make(map[rune]int, len(m.b))
		for _, elt := range m.b {
			counts[elt]++
		}
		m.fullbcount = counts
	}
	// avail[x] is the number of times x appears in b less the number of
	// times we've seen it in a so far ... kinda.
	avail := make(map[rune]int, len(m.fullbcount))
	matches := 0
	for _, elt := range m.a {
		numb, ok := avail[elt]
		if !ok {
			numb = m.fullbcount[elt]
		}
		avail[elt] = numb - 1
		if numb > 0 {
			matches++
		}
	}
	return colorCalculateRatio(matches, len(m.a)+len(m.b))
}

func (m *colorSequenceMatcher) realQuickRatio() float64 {
	la, lb := len(m.a), len(m.b)
	return colorCalculateRatio(min(la, lb), la+lb)
}

type colorScoreString struct {
	score float64
	value string
}

// colorGetCloseMatches is a port of difflib.get_close_matches.
//
// Matches are ordered by (score, candidate) descending, mirroring CPython's
// implementation via heapq.nlargest/max on (ratio, candidate) tuples: ties in
// ratio are broken in favour of the lexicographically greater candidate.
func colorGetCloseMatches(word string, possibilities []string, n int, cutoff float64) []string {
	if n <= 0 {
		return nil
	}
	if word == "" {
		return nil
	}
	var result []colorScoreString
	matcher := &colorSequenceMatcher{}
	matcher.setSeq2(word)
	for _, candidate := range possibilities {
		matcher.setSeq1(candidate)
		if matcher.realQuickRatio() < cutoff || matcher.quickRatio() < cutoff {
			continue
		}
		if ratio := matcher.ratio(); ratio >= cutoff {
			result = append(result, colorScoreString{score: ratio, value: candidate})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].score != result[j].score {
			return result[i].score > result[j].score
		}
		return result[i].value > result[j].value
	})
	limit := n
	if len(result) < limit {
		limit = len(result)
	}
	matches := make([]string, limit)
	for i := 0; i < limit; i++ {
		matches[i] = result[i].value
	}
	return matches
}

// colorGetSuggestion returns the closest match of word amongst possibilities,
// or "" if no close matches could be found (port of suggestions.get_suggestion).
//
//nolint:revive // legacy exported name
func ColorGetSuggestion(word string, possibilities []string) string {
	matches := colorGetCloseMatches(word, possibilities, 1, 0.6)
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

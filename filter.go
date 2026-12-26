package textual

import (
	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textual/color"
	txcss "github.com/chhongzh/go-textual/css"
)

// Filter is the interface implemented by line filters.
type Filter interface {
	// Apply transforms a list of segments.
	Apply(segments []richcore.Segment, background txcolor.Color) []richcore.Segment
	// IsEnabled reports whether the filter is enabled.
	IsEnabled() bool
}

// LineFilter is the base class for a line filter (Python's LineFilter).
type LineFilter struct {
	// Enabled: if false then the filter will not be applied.
	Enabled bool
}

// NewLineFilter creates a LineFilter. enabled defaults to true.
func NewLineFilter(enabled ...bool) LineFilter {
	value := true
	if len(enabled) > 0 {
		value = enabled[0]
	}
	return LineFilter{Enabled: value}
}

// IsEnabled reports whether the filter is enabled.
func (f *LineFilter) IsEnabled() bool {
	if f == nil {
		return false
	}
	return f.Enabled
}

// filterColorFromRich converts a rich color to a textual Color, mirroring
// Color.from_rich_color(rich_color) with the default arguments (ansi=True,
// theme=None, foreground=True).
func filterColorFromRich(richColor *richcolor.Color) txcolor.Color {
	if richColor == nil {
		return txcolor.Transparent
	}
	r, g, b := 0, 0, 0
	if richColor.HasTriplet {
		r, g, b = int(richColor.Triplet.Red), int(richColor.Triplet.Green), int(richColor.Triplet.Blue)
	}
	if richColor.Type == richcolor.ColorTypeDefault {
		return txcolor.Color{R: r, G: g, B: b, A: 1.0, ANSI: txcolor.ANSIIndex{Set: true, Index: -1}}
	}
	if richColor.Type == richcolor.ColorTypeStandard {
		return txcolor.Color{R: r, G: g, B: b, A: 1.0, ANSI: txcolor.ANSIIndex{Set: true, Index: richColor.Number}}
	}
	triplet := richColor.GetTruecolor(nil, true)
	color := txcolor.Color{R: int(triplet.Red), G: int(triplet.Green), B: int(triplet.Blue), A: 1.0}
	if richColor.IsSystemDefined() {
		color.ANSI = txcolor.ANSIIndex{Set: true, Index: richColor.Number}
	}
	return color
}

// filterColorTriplet returns the RGB triplet of a rich color, resolving system
// colors with the given terminal theme when the color has no triplet.
func filterColorTriplet(color *richcolor.Color, theme *richcolor.TerminalTheme, foreground bool) richcolor.ColorTriplet {
	if color == nil {
		return richcolor.ColorTriplet{}
	}
	if color.HasTriplet {
		return color.Triplet
	}
	return color.GetTruecolor(theme, foreground)
}

// filterMonochromeColor converts a rich color to its monochrome equivalent,
// returning nil for a nil color.
func filterMonochromeColor(color *richcolor.Color) *richcolor.Color {
	if color == nil {
		return nil
	}
	return richColorFromTextual(filterColorFromRich(color).Monochrome())
}

// MonochromeStyle converts colors in a style to monochrome (Python's
// monochrome_style).
func MonochromeStyle(style richstyle.Style) richstyle.Style {
	colorStyle := richstyle.StyleFromColor(
		filterMonochromeColor(style.Color),
		filterMonochromeColor(style.Bgcolor),
	)
	return style.Add(&colorStyle)
}

// Monochrome converts all colors to monochrome (Python's Monochrome filter).
type Monochrome struct {
	LineFilter
}

// NewMonochrome creates a Monochrome filter. enabled defaults to true.
func NewMonochrome(enabled ...bool) *Monochrome {
	return &Monochrome{LineFilter: NewLineFilter(enabled...)}
}

// Apply transforms a list of segments (Python's Monochrome.apply).
//
// Segments without a style are passed through unchanged (Python raises an
// AttributeError in this case).
func (m *Monochrome) Apply(segments []richcore.Segment, _ txcolor.Color) []richcore.Segment {
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		if segment.Style == nil {
			result = append(result, richcore.Segment{Text: segment.Text})
			continue
		}
		style := MonochromeStyle(*segment.Style)
		result = append(result, richcore.Segment{Text: segment.Text, Style: &style})
	}
	return result
}

// NoColorDefaultColors is the style used by NoColor to reset colors to the
// terminal defaults (Python's NoColor.DEFAULT_COLORS).
var NoColorDefaultColors = richstyle.StyleFromColor(richcolor.DefaultColor(), richcolor.DefaultColor())

// NoColor removes all color information from segments (Python's NoColor
// filter).
type NoColor struct {
	LineFilter
}

// NewNoColor creates a NoColor filter. enabled defaults to true.
func NewNoColor(enabled ...bool) *NoColor {
	return &NoColor{LineFilter: NewLineFilter(enabled...)}
}

// Apply transforms a list of segments (Python's NoColor.apply).
func (n *NoColor) Apply(segments []richcore.Segment, _ txcolor.Color) []richcore.Segment {
	defaultColors := NoColorDefaultColors
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		var style *richstyle.Style
		if segment.Style != nil {
			combined := segment.Style.Add(&defaultColors)
			style = &combined
		}
		result = append(result, richcore.Segment{
			Text:    segment.Text,
			Style:   style,
			Control: segment.Control,
		})
	}
	return result
}

// NoDim is a Style to set dim to False (Python's NO_DIM).
var NoDim = richstyle.NewStyle(richstyle.WithDim(false))

// FilterDefaultColor is the default rich color (Python's DEFAULT_COLOR).
var FilterDefaultColor = richcolor.DefaultColor()

// DimColor dims a color by blending towards the background (Python's
// dim_color).
//
// background is the background color, color is the foreground color, and
// factor is the blend factor (default DIM_FACTOR / constants.DimFactor).
func DimColor(background, color *richcolor.Color, factor ...float64) *richcolor.Color {
	blend := DimFactor
	if len(factor) > 0 {
		blend = factor[0]
	}
	backgroundTriplet := filterColorTriplet(background, nil, false)
	colorTriplet := filterColorTriplet(color, nil, true)
	red1, green1, blue1 := float64(backgroundTriplet.Red), float64(backgroundTriplet.Green), float64(backgroundTriplet.Blue)
	red2, green2, blue2 := float64(colorTriplet.Red), float64(colorTriplet.Green), float64(colorTriplet.Blue)
	dimmed := richcolor.ColorFromRGB(
		red1+(red2-red1)*blend,
		green1+(green2-green1)*blend,
		blue1+(blue2-blue1)*blend,
	)
	return &dimmed
}

// DimStyle replaces the dim attribute with a dim color (Python's dim_style).
//
// background is the textual background color and factor is the blend factor.
func DimStyle(style richstyle.Style, background txcolor.Color, factor float64) richstyle.Style {
	backgroundColor := style.Bgcolor
	if backgroundColor == nil || backgroundColor.IsDefault() {
		backgroundColor = txcss.StyleRichColor(background)
	}
	var color *richcolor.Color
	if style.Color != nil {
		color = DimColor(backgroundColor, style.Color, factor)
	}
	colorStyle := richstyle.StyleFromColor(color, nil)
	return style.Add(&colorStyle).Add(&NoDim)
}

// DimFilter replaces dim attributes with modified colors (Python's DimFilter).
//
// It can be used as a workaround for https://github.com/xtermjs/xterm.js/issues/4161.
type DimFilter struct {
	LineFilter
	// DimFactor is the factor to dim by; 0 is 100% background (i.e.
	// invisible), 1.0 is no change.
	DimFactor float64
}

// NewDimFilter creates a DimFilter (Python's DimFilter(dim_factor=0.5,
// enabled=True)). dimFactor defaults to 0.5; use the Enabled field (or
// SetEnabled) to disable it.
func NewDimFilter(dimFactor ...float64) *DimFilter {
	factor := 0.5
	if len(dimFactor) > 0 {
		factor = dimFactor[0]
	}
	return &DimFilter{
		LineFilter: NewLineFilter(true),
		DimFactor:  factor,
	}
}

// SetEnabled enables or disables the filter.
func (d *DimFilter) SetEnabled(enabled bool) { d.Enabled = enabled }

// Apply transforms a list of segments (Python's DimFilter.apply).
func (d *DimFilter) Apply(segments []richcore.Segment, background txcolor.Color) []richcore.Segment {
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		if segment.Style != nil && segment.Style.Dim != nil && *segment.Style.Dim {
			style := DimStyle(*segment.Style, background, d.DimFactor)
			result = append(result, richcore.Segment{Text: segment.Text, Style: &style})
		} else {
			result = append(result, segment)
		}
	}
	return result
}

// ANSIToTruecolor converts ANSI colors to their truecolor equivalents
// (Python's ANSIToTruecolor filter).
type ANSIToTruecolor struct {
	LineFilter
	terminalTheme *richcolor.TerminalTheme
}

// NewANSIToTruecolor creates an ANSIToTruecolor filter with the given
// terminal theme (Python's ANSIToTruecolor(terminal_theme, enabled=True)).
func NewANSIToTruecolor(terminalTheme *richcolor.TerminalTheme, enabled ...bool) *ANSIToTruecolor {
	if terminalTheme == nil {
		terminalTheme = richcolor.DefaultTerminalTheme
	}
	return &ANSIToTruecolor{
		LineFilter:    NewLineFilter(enabled...),
		terminalTheme: terminalTheme,
	}
}

// TerminalTheme returns the terminal theme used by the filter.
func (a *ANSIToTruecolor) TerminalTheme() *richcolor.TerminalTheme { return a.terminalTheme }

// filterTruecolorColor converts a rich color without a triplet to its
// truecolor equivalent, reporting whether the color changed.
func filterTruecolorColor(color *richcolor.Color, theme *richcolor.TerminalTheme, foreground bool) (*richcolor.Color, bool) {
	if color == nil || color.HasTriplet {
		return color, false
	}
	converted := richcolor.ColorFromTriplet(color.GetTruecolor(theme, foreground))
	return &converted, true
}

// TruecolorStyle replaces system colors with truecolor equivalents (Python's
// ANSIToTruecolor.truecolor_style).
//
// background is the rich background color.
func (a *ANSIToTruecolor) TruecolorStyle(style richstyle.Style, background *richcolor.Color) richstyle.Style {
	theme := a.terminalTheme
	if theme == nil {
		theme = richcolor.DefaultTerminalTheme
	}
	color, colorChanged := filterTruecolorColor(style.Color, theme, true)
	bgcolor, bgcolorChanged := filterTruecolorColor(style.Bgcolor, theme, false)
	changed := colorChanged || bgcolorChanged
	if style.Dim != nil && *style.Dim && color != nil {
		dimBackground := background
		if bgcolor != nil {
			dimBackground = bgcolor
		}
		color = DimColor(dimBackground, color, DimFactor)
		style = style.Add(&NoDim)
		changed = true
	}
	if changed {
		colorStyle := richstyle.StyleFromColor(color, bgcolor)
		return style.Add(&colorStyle)
	}
	return style
}

// Apply transforms a list of segments (Python's ANSIToTruecolor.apply).
func (a *ANSIToTruecolor) Apply(segments []richcore.Segment, background txcolor.Color) []richcore.Segment {
	backgroundRichColor := txcss.StyleRichColor(background)
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		var style *richstyle.Style
		if segment.Style != nil {
			converted := a.TruecolorStyle(*segment.Style, backgroundRichColor)
			style = &converted
		}
		result = append(result, richcore.Segment{Text: segment.Text, Style: style})
	}
	return result
}

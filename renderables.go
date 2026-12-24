package textual

import (
	txansi "github.com/chhongzh/go-textualize/ansi"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// renderables.go contains shared helpers for the textual.renderables port.
//
// In Python, textual/renderables/__init__.py only declares the public module
// names (`__all__ = ["bar", "blank", "digits", "gradient", "sparkline"]`). The
// Go port keeps the renderable types in renderables_<name>.go files, and this
// file holds the small pieces of infrastructure they share: a default console
// for renders invoked without one, Rich color conversion, and a faithful port
// of the ANSI-to-truecolor filter used by the opacity and tint renderables.

import (
	"math"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// RenderablesAll lists the public renderables modules, mirroring the __all__
// declaration in textual/renderables/__init__.py.
var RenderablesAll = []string{"bar", "blank", "digits", "gradient", "sparkline"}

// renderablesDefaultConsole is used when a renderable is rendered without a
// console. It mirrors rich's default 80 column console.
var renderablesDefaultConsole = rich.NewConsole(rich.WithWidth(80))

// renderablesConsole returns console, or a default 80 column console when nil.
func renderablesConsole(console *rich.Console) *rich.Console {
	if console == nil {
		return renderablesDefaultConsole
	}
	return console
}

// renderablesOptionsHeight returns options.height or options.max_height,
// matching Python's `options.height or options.max_height` (a nil or zero
// height falls back to max_height).
func renderablesOptionsHeight(options rich.ConsoleOptions) int {
	if options.Height != nil && *options.Height != 0 {
		return *options.Height
	}
	return options.MaxHeight
}

// renderablesPyRound rounds to the nearest integer, with ties going to the
// nearest even integer, matching Python's round().
func renderablesPyRound(value float64) float64 {
	return math.RoundToEven(value)
}

// renderablesRichColor converts a textual Color to a go-rich Color (Python's
// Color.rich_color).
func renderablesRichColor(color txcolor.Color) *rich.Color {
	return richColorFromTextual(color)
}

// renderablesColorFromRich converts a go-rich Color to a textual Color
// (Python's Color.from_rich_color with its default arguments).
func renderablesColorFromRich(color *rich.Color) txcolor.Color {
	if color == nil {
		return txcolor.Transparent
	}
	local := &txcolor.RichColor{Name: color.Name, Type: txcolor.RichColorType(color.Type)}
	if color.Number >= 0 {
		number := color.Number
		local.Number = &number
	}
	if color.HasTriplet {
		triplet := txcolor.RichColorTriplet{
			Red:   int(color.Triplet.Red),
			Green: int(color.Triplet.Green),
			Blue:  int(color.Triplet.Blue),
		}
		local.Triplet = &triplet
	}
	return txcolor.FromRichColor(local)
}

// ---------------------------------------------------------------------------
// ANSI to truecolor filter (textual/filter.py, ANSIToTruecolor)
// ---------------------------------------------------------------------------

// renderablesANSIToTruecolor converts ANSI colors in segments to their
// truecolor equivalents. It is a small internal port of
// textual.filter.ANSIToTruecolor, kept private to the renderables so that the
// renderables do not depend on the public filter module's exact API.
type renderablesANSIToTruecolor struct {
	theme *rich.TerminalTheme
}

// newRenderablesANSIToTruecolor creates an ANSI to truecolor converter for the
// given terminal theme.
func newRenderablesANSIToTruecolor(theme *rich.TerminalTheme) renderablesANSIToTruecolor {
	if theme == nil {
		theme = txansi.DefaultTerminalTheme
	}
	return renderablesANSIToTruecolor{theme: theme}
}

// truecolorStyle replaces system colors with their truecolor equivalents and
// converts the dim attribute to a dimmed color. It mirrors
// ANSIToTruecolor.truecolor_style.
func (f renderablesANSIToTruecolor) truecolorStyle(style rich.Style, background rich.Color) rich.Style {
	terminalTheme := f.theme
	changed := false

	color := style.Color
	if color != nil && !color.HasTriplet {
		converted := rich.ColorFromTriplet(color.GetTruecolor(terminalTheme, true))
		color = &converted
		changed = true
	}

	bgcolor := style.Bgcolor
	if bgcolor != nil && !bgcolor.HasTriplet {
		converted := rich.ColorFromTriplet(bgcolor.GetTruecolor(terminalTheme, false))
		bgcolor = &converted
		changed = true
	}

	if style.Dim != nil && *style.Dim && color != nil {
		dimBackground := background
		if bgcolor != nil {
			dimBackground = *bgcolor
		}
		dimmed := renderablesDimColor(dimBackground, *color, DimFactor)
		color = &dimmed
		noDim := false
		style = style.Add(&rich.Style{Dim: &noDim})
		changed = true
	}

	if changed {
		var colorArg any
		if color != nil {
			colorArg = *color
		}
		var bgcolorArg any
		if bgcolor != nil {
			bgcolorArg = *bgcolor
		}
		colorStyle := rich.StyleFromColor(colorArg, bgcolorArg)
		return style.Add(&colorStyle)
	}
	return style
}

// apply transforms segments, converting ANSI colors to truecolor. Control
// codes are dropped, as in Python.
func (f renderablesANSIToTruecolor) apply(segments []rich.Segment, background txcolor.Color) []rich.Segment {
	backgroundRichColor := renderablesRichColor(background)
	if backgroundRichColor == nil {
		defaultColor := rich.DefaultColor()
		backgroundRichColor = &defaultColor
	}
	result := make([]rich.Segment, 0, len(segments))
	for _, segment := range segments {
		var newStyle *rich.Style
		if segment.Style != nil {
			converted := f.truecolorStyle(*segment.Style, *backgroundRichColor)
			newStyle = &converted
		}
		result = append(result, rich.Segment{Text: segment.Text, Style: newStyle})
	}
	return result
}

// renderablesDimColor dims a color by blending it towards the background. It
// mirrors textual.filter.dim_color.
func renderablesDimColor(background, color rich.Color, factor float64) rich.Color {
	bg := background.Triplet
	fg := color.Triplet
	return rich.ColorFromRGB(
		float64(bg.Red)+(float64(fg.Red)-float64(bg.Red))*factor,
		float64(bg.Green)+(float64(fg.Green)-float64(bg.Green))*factor,
		float64(bg.Blue)+(float64(fg.Blue)-float64(bg.Blue))*factor,
	)
}

// ---------------------------------------------------------------------------
// Blended style cache (textual.renderables.text_opacity)
// ---------------------------------------------------------------------------

// renderablesBlendKey is the cache key of _get_blended_style_cached.
type renderablesBlendKey struct {
	bg      rich.ColorTriplet
	fg      rich.ColorTriplet
	opacity float64
}

var (
	renderablesBlendCacheMu sync.Mutex
	renderablesBlendCache   = map[renderablesBlendKey]rich.Style{}
)

// renderablesBlendedStyle blends fgColor into bgColor according to opacity and
// returns a Rich style with the blended foreground and bgColor background.
// It mirrors text_opacity._get_blended_style_cached.
func renderablesBlendedStyle(bgColor, fgColor rich.Color, opacity float64) rich.Style {
	key := renderablesBlendKey{bg: bgColor.Triplet, fg: fgColor.Triplet, opacity: opacity}
	renderablesBlendCacheMu.Lock()
	if cached, ok := renderablesBlendCache[key]; ok {
		renderablesBlendCacheMu.Unlock()
		return cached
	}
	renderablesBlendCacheMu.Unlock()

	blended := txcolor.BlendColors(bgColor, fgColor, opacity)
	style := rich.StyleFromColor(blended, bgColor)

	renderablesBlendCacheMu.Lock()
	if len(renderablesBlendCache) >= 1024 {
		renderablesBlendCache = map[renderablesBlendKey]rich.Style{}
	}
	renderablesBlendCache[key] = style
	renderablesBlendCacheMu.Unlock()
	return style
}

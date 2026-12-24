package textual

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// renderables_tint.go is a Go port of textual/renderables/tint.py.

import (
	rich "github.com/chhongzh/go-rich"
)

// Tint applies a color on top of an existing renderable.
//
// It mirrors textual.renderables.tint.Tint.
type Tint struct {
	// Renderable is the wrapped renderable.
	Renderable any
	// Color is the tint color (presumably with alpha).
	Color txcolor.Color
}

// NewTint wraps a renderable to apply a tint color.
func NewTint(renderable any, color txcolor.Color) *Tint {
	return &Tint{Renderable: renderable, Color: color}
}

// TintProcessSegments applies a tint to segments.
//
// ansiTheme defines how to map ANSI colors to hex, and the optional background
// defaults to transparent. It mirrors Tint.process_segments.
func TintProcessSegments(
	segments []rich.Segment,
	color txcolor.Color,
	ansiTheme *rich.TerminalTheme,
	background ...txcolor.Color,
) []rich.Segment {
	bg := txcolor.Transparent
	if len(background) > 0 {
		bg = background[0]
	}

	filter := newRenderablesANSIToTruecolor(ansiTheme)
	backgroundRichColor := renderablesRichColor(bg)
	if backgroundRichColor == nil {
		defaultColor := rich.DefaultColor()
		backgroundRichColor = &defaultColor
	}

	nullStyle := rich.NullStyle()
	result := make([]rich.Segment, 0, len(segments))
	for _, segment := range segments {
		if len(segment.Control) > 0 {
			result = append(result, segment)
			continue
		}

		var style rich.Style
		if segment.Style != nil {
			style = filter.truecolorStyle(*segment.Style, *backgroundRichColor)
		} else {
			style = nullStyle
		}

		var foreground any
		if style.Color != nil {
			tinted := renderablesColorFromRich(style.Color).Add(color)
			foreground = renderablesRichColor(tinted)
		}
		var backgroundColor any
		if style.Bgcolor != nil {
			tinted := renderablesColorFromRich(style.Bgcolor).Add(color)
			backgroundColor = renderablesRichColor(tinted)
		}
		colorStyle := rich.StyleFromColor(foreground, backgroundColor)
		newStyle := style.Add(&colorStyle)
		result = append(result, rich.Segment{
			Text:    segment.Text,
			Style:   &newStyle,
			Control: segment.Control,
		})
	}
	return result
}

// ProcessSegments applies a tint to segments using the given ANSI theme.
func (t *Tint) ProcessSegments(segments []rich.Segment, ansiTheme *rich.TerminalTheme, background ...txcolor.Color) []rich.Segment {
	return TintProcessSegments(segments, t.Color, ansiTheme, background...)
}

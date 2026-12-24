package textual

import (
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
)

import (
	txansi "github.com/chhongzh/go-textualize/ansi"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// renderables_text_opacity.go is a Go port of
// textual/renderables/text_opacity.py.

import (
	"context"
	"reflect"
	"strings"

	rich "github.com/chhongzh/go-rich"
)

// TextOpacity blends the foreground color of a renderable into its background
// color.
//
// It mirrors textual.renderables.text_opacity.TextOpacity.
type TextOpacity struct {
	// Renderable is the renderable to manipulate.
	Renderable any
	// Opacity is the opacity as a float. A value of 1.0 means text is fully
	// visible.
	Opacity float64
}

// NewTextOpacity wraps a renderable to blend its foreground color into its
// background color. The optional opacity defaults to 1.0.
func NewTextOpacity(renderable any, opacity ...float64) *TextOpacity {
	value := 1.0
	if len(opacity) > 0 {
		value = opacity[0]
	}
	return &TextOpacity{Renderable: renderable, Opacity: value}
}

// renderablesTextOpacityTheme returns the active app's ANSI theme, or the
// default terminal theme when there is no active app (Python:
// TextOpacity.__rich_console__).
func renderablesTextOpacityTheme() *rich.TerminalTheme {
	return renderablesTextOpacityThemeFromContext(context.Background())
}

// renderablesTextOpacityThemeFromContext returns the ANSI theme of the active
// app in ctx, or the default terminal theme when there is no active app.
func renderablesTextOpacityThemeFromContext(ctx context.Context) *rich.TerminalTheme {
	if app, ok := txappctx.ActiveApp.Get(ctx); ok && app != nil {
		switch value := app.(type) {
		case interface{ ANSITheme() *rich.TerminalTheme }:
			if theme := value.ANSITheme(); theme != nil {
				return theme
			}
		case interface{ ANSITheme() rich.TerminalTheme }:
			theme := value.ANSITheme()
			return &theme
		case interface{ GetANSITheme() *rich.TerminalTheme }:
			if theme := value.GetANSITheme(); theme != nil {
				return theme
			}
		}
		// Fall back to an exported ANSITheme field, if the app exposes one.
		v := reflect.ValueOf(app)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			v = v.Elem()
		}
		if v.Kind() == reflect.Struct {
			if field := v.FieldByName("ANSITheme"); field.IsValid() && field.CanInterface() {
				switch theme := field.Interface().(type) {
				case *rich.TerminalTheme:
					if theme != nil {
						return theme
					}
				case rich.TerminalTheme:
					return &theme
				}
			}
		}
	}
	return txansi.DefaultTerminalTheme
}

// TextOpacityProcessSegments applies opacity to segments.
//
// ansiTheme is the terminal theme used to map ANSI colors to truecolor, and
// nativeANSI enables the native ANSI special case. It mirrors
// TextOpacity.process_segments.
func TextOpacityProcessSegments(
	segments []rich.Segment,
	opacity float64,
	ansiTheme *rich.TerminalTheme,
	nativeANSI ...bool,
) []rich.Segment {
	native := false
	if len(nativeANSI) > 0 {
		native = nativeANSI[0]
	}

	if opacity == 0 {
		result := make([]rich.Segment, 0, len(segments))
		for _, segment := range segments {
			var bgcolor any
			if segment.Style != nil && segment.Style.Bgcolor != nil {
				bgcolor = *segment.Style.Bgcolor
			}
			invisibleStyle := rich.StyleFromColor(nil, bgcolor)
			result = append(result, rich.Segment{
				Text:  strings.Repeat(" ", rich.CellLen(segment.Text)),
				Style: &invisibleStyle,
			})
		}
		return result
	}

	if opacity == 1 {
		return segments
	}

	filter := newRenderablesANSIToTruecolor(ansiTheme)
	if native {
		// Special case for native ANSI. Without RGB we can't accurately
		// calculate the foreground color.
		dim := true
		dimStyle := rich.Style{Dim: &dim}
		converted := filter.apply(segments, txcolor.Transparent)
		result := make([]rich.Segment, 0, len(segments))
		for index, originalSegment := range segments {
			segment := converted[index]
			if originalSegment.Style != nil {
				style := originalSegment.Style
				if style.Bgcolor != nil && style.Bgcolor.IsDefault() {
					// If the opacity is less than or equal to 50%, then set the
					// dim attribute.
					if style.Color != nil && opacity <= 0.5 {
						newStyle := style.Add(&dimStyle)
						result = append(result, rich.Segment{
							Text:    originalSegment.Text,
							Style:   &newStyle,
							Control: originalSegment.Control,
						})
					} else {
						result = append(result, originalSegment)
					}
					continue
				}
			}

			style := segment.Style
			if style == nil || style.IsNull() {
				result = append(result, segment)
				continue
			}

			color := style.Color
			bgcolor := style.Bgcolor
			if color != nil && color.HasTriplet && bgcolor != nil && bgcolor.HasTriplet {
				colorStyle := renderablesBlendedStyle(*bgcolor, *color, opacity)
				newStyle := style.Add(&colorStyle)
				result = append(result, rich.Segment{
					Text:    segment.Text,
					Style:   &newStyle,
					Control: segment.Control,
				})
			} else {
				result = append(result, segment)
			}
		}
		return result
	}

	converted := filter.apply(segments, txcolor.Transparent)
	result := make([]rich.Segment, 0, len(converted))
	for _, segment := range converted {
		style := segment.Style
		if style == nil || style.IsNull() {
			result = append(result, segment)
			continue
		}

		color := style.Color
		bgcolor := style.Bgcolor
		if color != nil && color.HasTriplet && bgcolor != nil && bgcolor.HasTriplet {
			colorStyle := renderablesBlendedStyle(*bgcolor, *color, opacity)
			newStyle := style.Add(&colorStyle)
			result = append(result, rich.Segment{
				Text:    segment.Text,
				Style:   &newStyle,
				Control: segment.Control,
			})
		} else {
			result = append(result, segment)
		}
	}
	return result
}

// ProcessSegments applies opacity to segments using the default ANSI theme.
// It is a convenience wrapper around [TextOpacityProcessSegments].
func (t *TextOpacity) ProcessSegments(segments []rich.Segment, opacity float64, ansiTheme *rich.TerminalTheme, nativeANSI ...bool) []rich.Segment {
	return TextOpacityProcessSegments(segments, opacity, ansiTheme, nativeANSI...)
}

// Render implements [rich.Renderable]. It mirrors TextOpacity.__rich_console__.
func (t *TextOpacity) Render(console *rich.Console, options rich.ConsoleOptions) []rich.Segment {
	console = renderablesConsole(console)
	ansiTheme := renderablesTextOpacityTheme()
	segments := console.Render(t.Renderable, &options)
	return TextOpacityProcessSegments(segments, t.Opacity, ansiTheme)
}

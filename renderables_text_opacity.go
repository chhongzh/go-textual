package textual

import (
	"context"
	"reflect"
	"strings"

	richcells "github.com/chhongzh/go-rich/cells"
	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txcolor "github.com/chhongzh/go-textualize/color"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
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
func renderablesTextOpacityTheme() *richcolor.TerminalTheme {
	return renderablesTextOpacityThemeFromContext(context.Background())
}

// renderablesTextOpacityThemeFromContext returns the ANSI theme of the active
// app in ctx, or the default terminal theme when there is no active app.
func renderablesTextOpacityThemeFromContext(ctx context.Context) *richcolor.TerminalTheme {
	app, ok := txappctx.ActiveApp.Get(ctx)
	if !ok || app == nil {
		return txansi.DefaultTerminalTheme
	}
	if theme := renderablesThemeFromApp(app); theme != nil {
		return theme
	}
	if theme := renderablesThemeFromField(app); theme != nil {
		return theme
	}
	return txansi.DefaultTerminalTheme
}

// renderablesThemeFromApp resolves the ANSI theme from the app's methods.
func renderablesThemeFromApp(app any) *richcolor.TerminalTheme {
	switch value := app.(type) {
	case interface {
		ANSITheme() *richcolor.TerminalTheme
	}:
		return value.ANSITheme()
	case interface {
		ANSITheme() richcolor.TerminalTheme
	}:
		theme := value.ANSITheme()
		return &theme
	case interface {
		GetANSITheme() *richcolor.TerminalTheme
	}:
		return value.GetANSITheme()
	}
	return nil
}

// renderablesThemeFromField falls back to an exported ANSITheme field, if the
// app exposes one.
func renderablesThemeFromField(app any) *richcolor.TerminalTheme {
	v := reflect.ValueOf(app)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	field := v.FieldByName("ANSITheme")
	if !field.IsValid() || !field.CanInterface() {
		return nil
	}
	switch theme := field.Interface().(type) {
	case *richcolor.TerminalTheme:
		return theme
	case richcolor.TerminalTheme:
		return &theme
	}
	return nil
}

// TextOpacityProcessSegments applies opacity to segments.
//
// ansiTheme is the terminal theme used to map ANSI colors to truecolor, and
// nativeANSI enables the native ANSI special case. It mirrors
// TextOpacity.process_segments.
func TextOpacityProcessSegments(
	segments []richcore.Segment,
	opacity float64,
	ansiTheme *richcolor.TerminalTheme,
	nativeANSI ...bool,
) []richcore.Segment {
	native := false
	if len(nativeANSI) > 0 {
		native = nativeANSI[0]
	}

	if opacity == 0 {
		result := make([]richcore.Segment, 0, len(segments))
		for _, segment := range segments {
			var bgcolor any
			if segment.Style != nil && segment.Style.Bgcolor != nil {
				bgcolor = *segment.Style.Bgcolor
			}
			invisibleStyle := richstyle.StyleFromColor(nil, bgcolor)
			result = append(result, richcore.Segment{
				Text:  strings.Repeat(" ", richcells.CellLen(segment.Text)),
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
		return renderablesNativeOpacitySegments(segments, opacity, filter)
	}
	return renderablesPlainOpacitySegments(segments, opacity, filter)
}

// renderablesPlainOpacitySegments blends the truecolor-converted segments.
func renderablesPlainOpacitySegments(segments []richcore.Segment, opacity float64, filter renderablesANSIToTruecolor) []richcore.Segment {
	converted := filter.apply(segments, txcolor.Transparent)
	result := make([]richcore.Segment, 0, len(converted))
	for _, segment := range converted {
		result = append(result, renderablesBlendSegment(segment, opacity))
	}
	return result
}

// renderablesNativeOpacitySegments is the special case for native ANSI.
// Without RGB we can't accurately calculate the foreground color.
func renderablesNativeOpacitySegments(segments []richcore.Segment, opacity float64, filter renderablesANSIToTruecolor) []richcore.Segment {
	dim := true
	dimStyle := richstyle.Style{Dim: &dim}
	converted := filter.apply(segments, txcolor.Transparent)
	result := make([]richcore.Segment, 0, len(segments))
	for index, originalSegment := range segments {
		result = append(result, renderablesNativeOpacitySegment(originalSegment, converted[index], opacity, &dimStyle))
	}
	return result
}

// renderablesNativeOpacitySegment applies the native ANSI opacity rule to one
// segment: default-background text is dimmed at 50% opacity or left alone, and
// other segments are blended from their converted truecolor style.
func renderablesNativeOpacitySegment(originalSegment, segment richcore.Segment, opacity float64, dimStyle *richstyle.Style) richcore.Segment {
	if style := originalSegment.Style; style != nil && style.Bgcolor != nil && style.Bgcolor.IsDefault() {
		if style.Color != nil && opacity <= 0.5 {
			newStyle := style.Add(dimStyle)
			return richcore.Segment{
				Text:    originalSegment.Text,
				Style:   &newStyle,
				Control: originalSegment.Control,
			}
		}
		return originalSegment
	}
	return renderablesBlendSegment(segment, opacity)
}

// renderablesBlendSegment blends one segment's foreground into its background.
func renderablesBlendSegment(segment richcore.Segment, opacity float64) richcore.Segment {
	style := segment.Style
	if style == nil || style.IsNull() {
		return segment
	}
	color := style.Color
	bgcolor := style.Bgcolor
	if color == nil || !color.HasTriplet || bgcolor == nil || !bgcolor.HasTriplet {
		return segment
	}
	colorStyle := renderablesBlendedStyle(*bgcolor, *color, opacity)
	newStyle := style.Add(&colorStyle)
	return richcore.Segment{
		Text:    segment.Text,
		Style:   &newStyle,
		Control: segment.Control,
	}
}

// ProcessSegments applies opacity to segments using the default ANSI theme.
// It is a convenience wrapper around [TextOpacityProcessSegments].
func (t *TextOpacity) ProcessSegments(segments []richcore.Segment, opacity float64, ansiTheme *richcolor.TerminalTheme, nativeANSI ...bool) []richcore.Segment {
	return TextOpacityProcessSegments(segments, opacity, ansiTheme, nativeANSI...)
}

// Render implements [richcore.Renderable]. It mirrors TextOpacity.__rich_console__.
func (t *TextOpacity) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	console = renderablesConsole(console)
	ansiTheme := renderablesTextOpacityTheme()
	segments := console.Render(t.Renderable, &options)
	return TextOpacityProcessSegments(segments, t.Opacity, ansiTheme)
}

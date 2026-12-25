package textual

import (
	"reflect"

	"github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// BackgroundScreen tints a renderable and removes links / meta.
//
// It mirrors textual.renderables.background_screen.BackgroundScreen.
type BackgroundScreen struct {
	// Screen is the screen to process.
	Screen any
	// Color is the color to apply (should have alpha).
	Color txcolor.Color
}

// NewBackgroundScreen creates a BackgroundScreen for a screen and color.
func NewBackgroundScreen(screen any, color txcolor.Color) *BackgroundScreen {
	return &BackgroundScreen{Screen: screen, Color: color}
}

// BackgroundScreenProcessSegments applies a tint to segments and removes meta
// and links. Control segments are passed through unchanged.
//
// It mirrors BackgroundScreen.process_segments.
func BackgroundScreenProcessSegments(segments []core.Segment, color txcolor.Color) []core.Segment {
	nullStyle := richstyle.NullStyle()
	result := make([]core.Segment, 0, len(segments))

	baseStyle := func(segment core.Segment) richstyle.Style {
		if segment.Style == nil {
			return nullStyle
		}
		return segment.Style.ClearMetaAndLinks()
	}

	if color.A == 0 {
		// Special case for transparent color.
		for _, segment := range segments {
			if len(segment.Control) > 0 {
				result = append(result, segment)
				continue
			}
			style := baseStyle(segment)
			result = append(result, core.Segment{
				Text:    segment.Text,
				Style:   &style,
				Control: segment.Control,
			})
		}
		return result
	}

	for _, segment := range segments {
		if len(segment.Control) > 0 {
			result = append(result, segment)
			continue
		}
		style := baseStyle(segment)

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
		colorStyle := richstyle.StyleFromColor(foreground, backgroundColor)
		newStyle := style.Add(&colorStyle)
		result = append(result, core.Segment{
			Text:    segment.Text,
			Style:   &newStyle,
			Control: segment.Control,
		})
	}
	return result
}

// ProcessSegments applies the tint to segments. It is a convenience wrapper
// around [BackgroundScreenProcessSegments].
func (b *BackgroundScreen) ProcessSegments(segments []core.Segment, color txcolor.Color) []core.Segment {
	return BackgroundScreenProcessSegments(segments, color)
}

// backgroundScreenCompositor extracts the compositor renderable from the
// screen (Python: screen._compositor).
func (b *BackgroundScreen) backgroundScreenCompositor() richgeometry.RenderableType {
	if b.Screen == nil {
		return nil
	}
	switch screen := b.Screen.(type) {
	case interface{ Compositor() any }:
		return screen.Compositor()
	case interface{ Compositor() core.Renderable }:
		return screen.Compositor()
	case core.Renderable:
		return screen
	}

	// Fall back to an exported Compositor field, if the screen exposes one.
	v := reflect.ValueOf(b.Screen)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if field := v.FieldByName("Compositor"); field.IsValid() && field.CanInterface() {
			return field.Interface()
		}
	}
	return nil
}

// Render implements [core.Renderable]. It mirrors
// BackgroundScreen.__rich_console__.
func (b *BackgroundScreen) Render(console core.Console, options richgeometry.ConsoleOptions) []core.Segment {
	console = renderablesConsole(console)
	segments := console.Render(b.backgroundScreenCompositor(), &options)
	return BackgroundScreenProcessSegments(segments, b.Color)
}

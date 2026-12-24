package textual

// render.go is a faithful Go port of textual/render.py.

import (
	rich "github.com/chhongzh/go-rich"
)

// Measure measures a rich renderable (Python's render.measure).
//
//   - console: a console object.
//   - renderable: a rich renderable.
//   - defaultWidth: default width to use if the renderable does not expose
//     dimensions.
//   - containerWidth: optional width of the container; when nil the console
//     width is used.
//
// It returns the width in cells.
func Measure(console *rich.Console, renderable any, defaultWidth int, containerWidth *int) int {
	if text, ok := renderable.(string); ok {
		return rich.CellLen(text)
	}
	width := defaultWidth
	renderable = rich.RichCastValue(renderable)
	if measurable, ok := renderable.(rich.Measurable); ok {
		options := console.Options()
		if containerWidth != nil {
			options = options.WithWidth(*containerWidth)
		}
		renderWidth := measurable.Measure(console, options).Maximum
		if renderWidth < 0 {
			renderWidth = 0
		}
		width = renderWidth
	}
	return width
}

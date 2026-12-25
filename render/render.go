package render

// render.go is a faithful Go port of textual/render.py.

import (
	richcells "github.com/chhongzh/go-rich/cells"
	richcore "github.com/chhongzh/go-rich/core"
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
func Measure(console richcore.Console, renderable any, defaultWidth int, containerWidth *int) int {
	if text, ok := renderable.(string); ok {
		return richcells.CellLen(text)
	}
	width := defaultWidth
	renderable = richcore.RichCastValue(renderable)
	// Objects implementing core.Measurable report their own width, mirroring
	// Python's duck-typed __rich_measure__ lookup.
	if measurable, ok := renderable.(richcore.Measurable); ok {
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

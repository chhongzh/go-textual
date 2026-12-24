package render

// render.go is a faithful Go port of textual/render.py.

import (
	rich "github.com/chhongzh/go-rich"
	"github.com/chhongzh/go-rich/core"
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
	// go-rich exposes two measure protocols: the legacy rich.Measurable (a
	// concrete *rich.Console) and core.Measurable (a core.Console interface,
	// implemented by go-rich subpackage types such as *core.Text). Accept
	// both, mirroring Python's duck-typed __rich_measure__ lookup.
	measure := func(measurement rich.Measurement) {
		renderWidth := measurement.Maximum
		if renderWidth < 0 {
			renderWidth = 0
		}
		width = renderWidth
	}
	switch measurable := renderable.(type) {
	case rich.Measurable:
		options := console.Options()
		if containerWidth != nil {
			options = options.WithWidth(*containerWidth)
		}
		measure(measurable.Measure(console, options))
	case core.Measurable:
		options := console.Options()
		if containerWidth != nil {
			options = options.WithWidth(*containerWidth)
		}
		measure(measurable.Measure(console, options))
	}
	return width
}

package textual

import (
	"math"

	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// VerticalGradient draws a vertical gradient.
//
// It mirrors textual.renderables.gradient.VerticalGradient.
type VerticalGradient struct {
	// Color1 is the color at the top of the gradient.
	Color1 txcolor.Color
	// Color2 is the color at the bottom of the gradient.
	Color2 txcolor.Color
}

// NewVerticalGradient creates a VerticalGradient from two color definition
// strings (Python: VerticalGradient(color1, color2)).
func NewVerticalGradient(color1, color2 string) (*VerticalGradient, error) {
	first, err := txcolor.ParseColor(color1)
	if err != nil {
		return nil, err
	}
	second, err := txcolor.ParseColor(color2)
	if err != nil {
		return nil, err
	}
	return &VerticalGradient{Color1: first, Color2: second}, nil
}

// Render implements [richcore.Renderable]. It mirrors VerticalGradient.__rich_console__.
func (g *VerticalGradient) Render(_ richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	width := options.MaxWidth
	height := renderablesOptionsHeight(options)
	color1 := g.Color1
	color2 := g.Color2
	defaultColor := txcolor.NewColor(0, 0, 0)
	defaultRichColor := renderablesRichColor(defaultColor)
	richColor1 := renderablesRichColor(color1)

	segments := make([]richcore.Segment, 0, max(height, 0))
	for y := 0; y < height; y++ {
		var background *richcolor.Color
		if height > 1 {
			lineColor := color1.Blend(color2, float64(y)/float64(height-1))
			background = renderablesRichColor(lineColor)
		} else {
			background = richColor1
		}
		lineStyle := richstyle.StyleFromColor(defaultRichColor, background)
		segments = append(segments, richcore.Segment{
			Text:  renderablesRepeat(" ", width) + "\n",
			Style: &lineStyle,
		})
	}
	return segments
}

// LinearGradient renders a linear gradient with a rotation.
//
// It mirrors textual.renderables.gradient.LinearGradient.
type LinearGradient struct {
	// Angle is the angle of rotation in degrees.
	Angle float64
	// Stops are the gradient stops (Python: _stops).
	Stops []txcolor.GradientStop
	// ColorGradient is the underlying gradient (Python: _color_gradient).
	ColorGradient *txcolor.Gradient
}

// NewLinearGradient creates a LinearGradient with the given angle (in
// degrees) and stops. Stops consist of a position between 0 and 1 and a
// parsed Color; Python's constructor also accepts color strings, which may be
// parsed with [ParseColor] or [ParseGradientStop].
func NewLinearGradient(angle float64, stops []txcolor.GradientStop) (*LinearGradient, error) {
	normalized := make([]txcolor.GradientStop, len(stops))
	copy(normalized, stops)
	colorGradient, err := txcolor.NewGradient(normalized)
	if err != nil {
		return nil, err
	}
	return &LinearGradient{
		Angle:         angle,
		Stops:         normalized,
		ColorGradient: colorGradient,
	}, nil
}

// Render implements [richcore.Renderable]. It mirrors LinearGradient.__rich_console__.
func (g *LinearGradient) Render(_ richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	width := options.MaxWidth
	height := renderablesOptionsHeight(options)

	if width == 0 {
		// Python would raise ZeroDivisionError.
		panic("textual: LinearGradient cannot render with width 0")
	}

	angleRadians := -g.Angle * math.Pi / 180.0
	sinAngle := math.Sin(angleRadians)
	cosAngle := math.Cos(angleRadians)

	centerX := float64(width) / 2
	centerY := float64(height)

	newLine := richcore.SegmentLine()
	getColor := func(position float64) *richcolor.Color {
		return renderablesRichColor(g.ColorGradient.GetColor(position))
	}

	segments := make([]richcore.Segment, 0)
	for lineY := 0; lineY < height; lineY++ {
		pointY := float64(lineY)*2 - centerY
		pointX := 0.0 - centerX

		x1 := (centerX + (pointX*cosAngle - pointY*sinAngle)) / float64(width)
		x2 := (centerX + (pointX*cosAngle - (pointY+1.0)*sinAngle)) / float64(width)
		pointX = float64(width) - centerX
		endX1 := (centerX + (pointX*cosAngle - pointY*sinAngle)) / float64(width)
		deltaX := (endX1 - x1) / float64(width)

		if math.Abs(deltaX) < 0.0001 {
			// Special case for verticals.
			lineStyle := richstyle.StyleFromColor(getColor(x1), getColor(x2))
			segments = append(segments, richcore.Segment{
				Text:  renderablesRepeat("▀", width),
				Style: &lineStyle,
			})
		} else {
			for x := 0; x < width; x++ {
				offset := float64(x) * deltaX
				lineStyle := richstyle.StyleFromColor(
					getColor(x1+offset),
					getColor(x2+offset),
				)
				segments = append(segments, richcore.Segment{
					Text:  "▀",
					Style: &lineStyle,
				})
			}
		}

		segments = append(segments, newLine)
	}
	return segments
}

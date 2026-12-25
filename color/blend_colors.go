package color

// blend_colors.go is a Go port of textual/renderables/_blend_colors.py.

import (
	richcolor "github.com/chhongzh/go-rich/color"
)

// BlendColors returns a color that sits some distance between color1 and
// color2 in RGB color space.
//
// ratio is the ratio of color1 to color2: a ratio of 0 returns color1 and a
// ratio of 1 returns color2. If either color has no RGB triplet (for example a
// terminal default color) color2 is returned unchanged.
//
// It mirrors textual.renderables._blend_colors.blend_colors.
func BlendColors(color1, color2 richcolor.Color, ratio float64) richcolor.Color {
	if !color1.HasTriplet || !color2.HasTriplet {
		return color2
	}
	r1, g1, b1 := float64(color1.Triplet.Red), float64(color1.Triplet.Green), float64(color1.Triplet.Blue)
	r2, g2, b2 := float64(color2.Triplet.Red), float64(color2.Triplet.Green), float64(color2.Triplet.Blue)
	return richcolor.ColorFromRGB(
		r1+(r2-r1)*ratio,
		g1+(g2-g1)*ratio,
		b1+(b2-b1)*ratio,
	)
}

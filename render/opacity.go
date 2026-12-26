package render

import (
	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textual/color"
)

// ApplyOpacity takes a slice of foreground segments and blends them into the
// supplied background color, returning copies of the segments with blended
// foreground and background colors applied.
//
// It mirrors textual._opacity._apply_opacity. A value of 1.0 means output
// segments will have identical foreground and background colors to the input
// segments.
func ApplyOpacity(segments []richcore.Segment, baseBackground txcolor.Color, opacity float64) []richcore.Segment {
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		text := segment.Text
		style := segment.Style
		blendedStyle := style

		if style != nil {
			if style.Color != nil {
				color := StripColorFromRich(style.Color)
				blendedForeground := baseBackground.Blend(color, opacity)
				foregroundStyle := richstyle.StyleFromColor(StripRichColor(blendedForeground))
				combined := blendedStyle.Add(&foregroundStyle)
				blendedStyle = &combined
			}

			if style.Bgcolor != nil {
				bgcolor := StripColorFromRich(style.Bgcolor)
				blendedBackground := baseBackground.Blend(bgcolor, opacity)
				backgroundStyle := richstyle.StyleFromColor(nil, StripRichColor(blendedBackground))
				combined := blendedStyle.Add(&backgroundStyle)
				blendedStyle = &combined
			}
		}

		result = append(result, richcore.Segment{Text: text, Style: blendedStyle})
	}
	return result
}

// ApplyOpacityX is an alias of ApplyOpacity matching Python's _apply_opacity.
func ApplyOpacityX(segments []richcore.Segment, baseBackground txcolor.Color, opacity float64) []richcore.Segment {
	return ApplyOpacity(segments, baseBackground, opacity)
}

// stripColorFromRich converts a go-rich Color to a textual Color
// (Python's Color.from_rich_color with its default arguments).
//
// In Python both are rich.color.Color; in Go they are distinct types, so the
// conversion goes through the textual RichColor type.
func StripColorFromRich(richColor *richcolor.Color) txcolor.Color {
	if richColor == nil {
		return txcolor.Transparent
	}
	local := &txcolor.RichColor{Name: richColor.Name, Type: txcolor.RichColorType(richColor.Type)}
	if richColor.Type != richcolor.ColorTypeTruecolor {
		number := richColor.Number
		local.Number = &number
	}
	if richColor.HasTriplet {
		triplet := txcolor.RichColorTriplet{
			Red:   int(richColor.Triplet.Red),
			Green: int(richColor.Triplet.Green),
			Blue:  int(richColor.Triplet.Blue),
		}
		local.Triplet = &triplet
	}
	return txcolor.FromRichColor(local)
}

// stripRichColor converts a textual Color to a go-rich Color (Python's
// Color.rich_color property).
func StripRichColor(color txcolor.Color) *richcolor.Color {
	if color.ANSI.Set {
		if color.ANSI.Index < 0 {
			converted := richcolor.DefaultColor()
			return &converted
		}
		converted := richcolor.ColorFromAnsi(color.ANSI.Index)
		return &converted
	}
	converted := richcolor.ColorFromTriplet(richcolor.ColorTriplet{
		Red:   uint8(color.R & 0xff),
		Green: uint8(color.G & 0xff),
		Blue:  uint8(color.B & 0xff),
	})
	return &converted
}

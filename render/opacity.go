package render

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// This file is a faithful Go port of textual/_opacity.py.

import (
	rich "github.com/chhongzh/go-rich"
)

// ApplyOpacity takes a slice of foreground segments and blends them into the
// supplied background color, returning copies of the segments with blended
// foreground and background colors applied.
//
// It mirrors textual._opacity._apply_opacity. A value of 1.0 means output
// segments will have identical foreground and background colors to the input
// segments.
func ApplyOpacity(segments []rich.Segment, baseBackground txcolor.Color, opacity float64) []rich.Segment {
	result := make([]rich.Segment, 0, len(segments))
	for _, segment := range segments {
		text := segment.Text
		style := segment.Style
		blendedStyle := style

		if style != nil {
			if style.Color != nil {
				color := StripColorFromRich(style.Color)
				blendedForeground := baseBackground.Blend(color, opacity)
				foregroundStyle := rich.StyleFromColor(StripRichColor(blendedForeground))
				combined := blendedStyle.Add(&foregroundStyle)
				blendedStyle = &combined
			}

			if style.Bgcolor != nil {
				bgcolor := StripColorFromRich(style.Bgcolor)
				blendedBackground := baseBackground.Blend(bgcolor, opacity)
				backgroundStyle := rich.StyleFromColor(nil, StripRichColor(blendedBackground))
				combined := blendedStyle.Add(&backgroundStyle)
				blendedStyle = &combined
			}
		}

		result = append(result, rich.Segment{Text: text, Style: blendedStyle})
	}
	return result
}

// applyOpacity is the unexported name matching Python's _apply_opacity.
func ApplyOpacityX(segments []rich.Segment, baseBackground txcolor.Color, opacity float64) []rich.Segment {
	return ApplyOpacity(segments, baseBackground, opacity)
}

// stripColorFromRich converts a go-rich Color to a textual Color
// (Python's Color.from_rich_color with its default arguments).
//
// In Python both are rich.color.Color; in Go they are distinct types, so the
// conversion goes through the textual RichColor type.
func StripColorFromRich(richColor *rich.Color) txcolor.Color {
	if richColor == nil {
		return txcolor.Transparent
	}
	local := &txcolor.RichColor{Name: richColor.Name, Type: txcolor.RichColorType(richColor.Type)}
	if richColor.Type != rich.ColorTypeTruecolor {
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
func StripRichColor(color txcolor.Color) *rich.Color {
	if color.ANSI.Set {
		if color.ANSI.Index < 0 {
			converted := rich.DefaultColor()
			return &converted
		}
		converted := rich.ColorFromAnsi(color.ANSI.Index)
		return &converted
	}
	converted := rich.ColorFromTriplet(rich.ColorTriplet{
		Red:   uint8(color.R),
		Green: uint8(color.G),
		Blue:  uint8(color.B),
	})
	return &converted
}

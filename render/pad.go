package render

// pad.go is a faithful Go port of textual/pad.py.

import (
	rich "github.com/chhongzh/go-rich"
)

// HorizontalPad is a Rich renderable to add padding on the left and right of a
// renderable (Python's HorizontalPad).
//
// Note that unlike Rich's Padding class this aligns each line independently.
type HorizontalPad struct {
	// Renderable is the renderable to pad.
	Renderable any
	// Left is the left padding.
	Left int
	// Right is the right padding.
	Right int
	// PadStyle is the style of the padding.
	PadStyle rich.Style
	// Justify is the justify method ("left", "right" or "center").
	Justify rich.JustifyMethod
}

// NewHorizontalPad creates a HorizontalPad (Python's
// HorizontalPad(renderable, left, right, pad_style, justify)).
func NewHorizontalPad(renderable any, left, right int, padStyle rich.Style, justify rich.JustifyMethod) *HorizontalPad {
	return &HorizontalPad{
		Renderable: renderable,
		Left:       left,
		Right:      right,
		PadStyle:   padStyle,
		Justify:    justify,
	}
}

// Render implements rich.Renderable (Python's HorizontalPad.__rich_console__).
func (h *HorizontalPad) Render(console *rich.Console, options rich.ConsoleOptions) []rich.Segment {
	// Python updates options only for render_lines; the per-line Align is
	// rendered with the original options (i.e. the full width).
	alignOptions := options
	width := options.MaxWidth - h.Left - h.Right
	options = options.WithWidth(width).WithHeight(nil)
	lines := console.RenderLines(h.Renderable, &options, rich.WithRenderLinesPad(false))

	leftPad := rich.Segment{Text: padRepeatSpaces(h.Left), Style: padStylePtr(h.PadStyle)}
	rightPad := rich.Segment{Text: padRepeatSpaces(h.Right), Style: padStylePtr(h.PadStyle)}

	align := rich.AlignLeft
	switch h.Justify {
	case rich.JustifyRight:
		align = rich.AlignRight
	case rich.JustifyCenter:
		align = rich.AlignCenter
	case rich.JustifyLeft:
		align = rich.AlignLeft
	case rich.JustifyDefault, rich.JustifyFull:
		// Python's mapping only accepts "left", "right" and "center"; keep the
		// default alignment for the remaining justify methods.
		align = rich.AlignLeft
	}

	segments := make([]rich.Segment, 0, len(lines))
	for _, line := range lines {
		padLine := make([]rich.Segment, 0, len(line)+2)
		if h.Left != 0 {
			padLine = append(padLine, leftPad)
		}
		padLine = append(padLine, line...)
		if h.Right != 0 {
			padLine = append(padLine, rightPad)
		}
		aligned := rich.NewAlign(rich.NewSegments(padLine), align)
		segments = append(segments, aligned.Render(console, alignOptions)...)
	}
	return segments
}

// Measure implements rich.Measurable (Python's
// HorizontalPad.__rich_measure__).
func (h *HorizontalPad) Measure(console *rich.Console, options rich.ConsoleOptions) rich.Measurement {
	measurement := rich.Measurement{}.Get(console, options, h.Renderable)
	totalPadding := h.Left + h.Right
	return rich.Measurement{
		Minimum: measurement.Minimum + totalPadding,
		Maximum: measurement.Maximum + totalPadding,
	}
}

// padRepeatSpaces returns a string of n spaces (empty for n <= 0).
func padRepeatSpaces(n int) string {
	if n <= 0 {
		return ""
	}
	spaces := make([]byte, n)
	for index := range spaces {
		spaces[index] = ' '
	}
	return string(spaces)
}

// padStylePtr returns a pointer to a copy of style.
func padStylePtr(style rich.Style) *rich.Style {
	copied := style
	return &copied
}

// Compile-time interface checks.
var (
	_ rich.Renderable = (*HorizontalPad)(nil)
	_ rich.Measurable = (*HorizontalPad)(nil)
)

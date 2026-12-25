package textual

import (
	"fmt"
	"math"
	"sort"
	"strings"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// Bar drawing characters (Python: Bar.HALF_BAR_LEFT, Bar.BAR, Bar.HALF_BAR_RIGHT).
const (
	BarHalfBarLeft  = "╺"
	BarBar          = "━"
	BarHalfBarRight = "╸"
)

// Bar is a thin horizontal bar with a portion highlighted.
//
// It mirrors textual.renderables.bar.Bar.
type Bar struct {
	// HighlightRange is the range to highlight, as (start, end).
	HighlightRange [2]float64
	// HighlightStyle is the style of the highlighted range of the bar.
	HighlightStyle any
	// BackgroundStyle is the style of the non-highlighted range(s) of the bar.
	BackgroundStyle any
	// ClickableRanges maps a range name to a (start, end) range.
	ClickableRanges map[string][2]int
	// Width is the width of the bar, or nil to fill the available width.
	Width *int
	// Gradient is an optional gradient object.
	Gradient *txcolor.Gradient

	// clickableOrder preserves the insertion order of clickable ranges.
	clickableOrder []string
}

// BarOption configures a [Bar] created with [NewBar].
type BarOption func(*Bar)

// WithBarHighlightRange sets the range to highlight.
func WithBarHighlightRange(start, end float64) BarOption {
	return func(bar *Bar) { bar.HighlightRange = [2]float64{start, end} }
}

// WithBarHighlightStyle sets the style of the highlighted range.
func WithBarHighlightStyle(style any) BarOption {
	return func(bar *Bar) { bar.HighlightStyle = style }
}

// WithBarBackgroundStyle sets the style of the non-highlighted range(s).
func WithBarBackgroundStyle(style any) BarOption {
	return func(bar *Bar) { bar.BackgroundStyle = style }
}

// WithBarClickableRanges sets the clickable ranges. A copy of the map is
// stored.
func WithBarClickableRanges(ranges map[string][2]int) BarOption {
	return func(bar *Bar) {
		bar.ClickableRanges = make(map[string][2]int, len(ranges))
		bar.clickableOrder = make([]string, 0, len(ranges))
		names := make([]string, 0, len(ranges))
		for name := range ranges {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			bar.ClickableRanges[name] = ranges[name]
			bar.clickableOrder = append(bar.clickableOrder, name)
		}
	}
}

// WithBarClickableRange adds a single clickable range. Ranges are applied in
// the order in which they are added.
func WithBarClickableRange(name string, start, end int) BarOption {
	return func(bar *Bar) {
		if bar.ClickableRanges == nil {
			bar.ClickableRanges = map[string][2]int{}
		}
		if _, exists := bar.ClickableRanges[name]; !exists {
			bar.clickableOrder = append(bar.clickableOrder, name)
		}
		bar.ClickableRanges[name] = [2]int{start, end}
	}
}

// WithBarWidth sets the width of the bar (0 means fill the available width).
func WithBarWidth(width int) BarOption {
	return func(bar *Bar) {
		w := width
		bar.Width = &w
	}
}

// WithBarGradient sets the gradient applied to the highlighted range.
func WithBarGradient(gradient *txcolor.Gradient) BarOption {
	return func(bar *Bar) { bar.Gradient = gradient }
}

// NewBar creates a Bar with the Python defaults: no highlight, a magenta
// highlight style, a grey37 background style, no width limit and no gradient.
func NewBar(opts ...BarOption) *Bar {
	bar := &Bar{
		HighlightRange:  [2]float64{0, 0},
		HighlightStyle:  "magenta",
		BackgroundStyle: "grey37",
		ClickableRanges: map[string][2]int{},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(bar)
		}
	}
	return bar
}

// renderablesRepeat repeats text count times, returning "" when count is not
// positive (matching Python's `text * count`).
func renderablesRepeat(text string, count int) string {
	if count <= 0 {
		return ""
	}
	return strings.Repeat(text, count)
}

// clickableRangeNames returns the clickable range names in insertion order.
func (b *Bar) clickableRangeNames() []string {
	if len(b.ClickableRanges) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(b.clickableOrder))
	names := make([]string, 0, len(b.ClickableRanges))
	for _, name := range b.clickableOrder {
		if _, ok := b.ClickableRanges[name]; ok && !seen[name] {
			names = append(names, name)
			seen[name] = true
		}
	}
	if len(names) < len(b.ClickableRanges) {
		remaining := make([]string, 0, len(b.ClickableRanges)-len(names))
		for name := range b.ClickableRanges {
			if !seen[name] {
				remaining = append(remaining, name)
			}
		}
		sort.Strings(remaining)
		names = append(names, remaining...)
	}
	return names
}

// Render implements [richcore.Renderable]. It mirrors Bar.__rich_console__.
func (b *Bar) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	console = renderablesConsole(console)
	highlightStyle := console.GetStyle(b.HighlightStyle)
	backgroundStyle := console.GetStyle(b.BackgroundStyle)

	width := options.MaxWidth
	if b.Width != nil && *b.Width != 0 {
		width = *b.Width
	}
	start := b.HighlightRange[0]
	end := b.HighlightRange[1]

	start = math.Max(start, 0)
	end = math.Min(end, float64(width))

	outputBar := richcore.NewText("", richcore.WithTextEnd(""))

	if (start == 0 && end == 0) || end < 0 || start > end {
		outputBar.Append(richcore.NewText(
			renderablesRepeat(BarBar, width),
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(backgroundStyle),
		))
		return console.Render(outputBar, &options)
	}

	// Round start and end to nearest half.
	start = renderablesPyRound(start*2) / 2
	end = renderablesPyRound(end*2) / 2

	// Check if we start/end on a number that rounds to a .5.
	halfStart := start-float64(int(start)) > 0
	halfEnd := end-float64(int(end)) > 0

	drawBackground := backgroundStyle.Color == nil || !backgroundStyle.Color.IsDefault()
	backgroundBar := BarBar
	backgroundHalfBarLeft := BarHalfBarLeft
	backgroundHalfBarRight := BarHalfBarRight
	if !drawBackground {
		backgroundBar = " "
		backgroundHalfBarLeft = " "
		backgroundHalfBarRight = " "
	}

	// Initial non-highlighted portion of bar.
	outputBar.Append(richcore.NewText(
		renderablesRepeat(backgroundBar, int(start-0.5)),
		richcore.WithTextEnd(""),
		richcore.WithTextStyle(backgroundStyle),
	))
	if !halfStart && start > 0 {
		outputBar.Append(richcore.NewText(
			backgroundHalfBarRight,
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(backgroundStyle),
		))
	}

	highlightBar := richcore.NewText("", richcore.WithTextEnd(""))
	// The highlighted portion.
	barWidth := int(end) - int(start)
	if halfStart {
		highlightBar.Append(richcore.NewText(
			BarHalfBarLeft+renderablesRepeat(BarBar, barWidth-1),
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(highlightStyle),
		))
	} else {
		highlightBar.Append(richcore.NewText(
			renderablesRepeat(BarBar, barWidth),
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(highlightStyle),
		))
	}
	if halfEnd {
		highlightBar.Append(richcore.NewText(
			BarHalfBarRight,
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(highlightStyle),
		))
	}

	if b.Gradient != nil {
		barApplyGradient(highlightBar, b.Gradient, width)
	}
	outputBar.Append(highlightBar)

	// The non-highlighted tail.
	if !halfEnd && end-float64(width) != 0 {
		outputBar.Append(richcore.NewText(
			backgroundHalfBarLeft,
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(backgroundStyle),
		))
	}
	outputBar.Append(richcore.NewText(
		renderablesRepeat(backgroundBar, width-int(end)-1),
		richcore.WithTextEnd(""),
		richcore.WithTextStyle(backgroundStyle),
	))

	// Fire actions when certain ranges are clicked (e.g. for tabs).
	for _, rangeName := range b.clickableRangeNames() {
		r := b.ClickableRanges[rangeName]
		outputBar.ApplyMeta(
			map[string]any{"@click": fmt.Sprintf("range_clicked('%s')", rangeName)},
			r[0], r[1],
		)
	}

	return console.Render(outputBar, &options)
}

// barApplyGradient applies a gradient to a Rich Text instance.
func barApplyGradient(text *richcore.Text, gradient *txcolor.Gradient, width int) {
	if width == 0 {
		return
	}
	if width < 0 {
		panic("textual: Bar gradient width must be greater than 0")
	}
	maxWidth := width - 1
	if maxWidth == 0 {
		color := gradient.GetColor(0)
		text.Stylize(richstyle.StyleFromColor(renderablesRichColor(color)))
		return
	}
	textLength := text.Len()
	for offset := 0; offset < textLength; offset++ {
		barOffset := textLength - offset
		color := gradient.GetColor(float64(barOffset) / float64(maxWidth))
		text.Stylize(richstyle.StyleFromColor(renderablesRichColor(color)), offset, offset+1)
	}
}

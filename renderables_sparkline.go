package textual

import (
	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// SparklineBars are the eight bar characters used by [Sparkline]
// (Python: Sparkline.BARS).
const SparklineBars = "▁▂▃▄▅▆▇█"

// sparklineBarsRunes is SparklineBars as runes for indexed lookup.
var sparklineBarsRunes = []rune(SparklineBars)

// SparklineOption configures a [Sparkline] created with [NewSparkline].
type SparklineOption[T ~int | ~float64] func(*Sparkline[T])

// WithSparklineHeight sets the height of the sparkline in lines.
func WithSparklineHeight[T ~int | ~float64](height int) SparklineOption[T] {
	return func(sparkline *Sparkline[T]) {
		h := height
		sparkline.Height = &h
	}
}

// WithSparklineMinColor sets the color of values equal to the min value in
// data.
func WithSparklineMinColor[T ~int | ~float64](color richcolor.Color) SparklineOption[T] {
	return func(sparkline *Sparkline[T]) {
		sparkline.MinColor = richstyle.StyleFromColor(color)
	}
}

// WithSparklineMaxColor sets the color of values equal to the max value in
// data.
func WithSparklineMaxColor[T ~int | ~float64](color richcolor.Color) SparklineOption[T] {
	return func(sparkline *Sparkline[T]) {
		sparkline.MaxColor = richstyle.StyleFromColor(color)
	}
}

// WithSparklineSummaryFunction sets the function applied to each bucket
// (Python's summary_function, default max).
func WithSparklineSummaryFunction[T ~int | ~float64](summaryFunction func([]T) float64) SparklineOption[T] {
	return func(sparkline *Sparkline[T]) {
		sparkline.SummaryFunction = summaryFunction
	}
}

// Sparkline is a sparkline representing a series of data.
//
// It mirrors textual.renderables.sparkline.Sparkline.
type Sparkline[T ~int | ~float64] struct {
	// Data is the sequence of data to render.
	Data []T
	// Width is the width of the sparkline / the number of buckets to
	// partition the data into, or nil to fill the available width.
	Width *int
	// Height is the height of the sparkline in lines, or nil for 1.
	Height *int
	// MinColor is the style of values equal to the min value in data.
	MinColor richstyle.Style
	// MaxColor is the style of values equal to the max value in data.
	MaxColor richstyle.Style
	// SummaryFunction is applied to each bucket. It defaults to the maximum
	// of the bucket.
	SummaryFunction func([]T) float64
}

// NewSparkline creates a Sparkline for data. width is the desired width (0
// means fill the available width, like Python's width=None). Options configure
// height, colors and the summary function; the defaults match Python: green
// minimum, red maximum and the max summary function.
func NewSparkline[T ~int | ~float64](data []T, width int, opts ...SparklineOption[T]) *Sparkline[T] {
	sparkline := &Sparkline[T]{
		Data:            data,
		MinColor:        richstyle.StyleFromColor(richcolor.ColorFromRGB(0, 255, 0)),
		MaxColor:        richstyle.StyleFromColor(richcolor.ColorFromRGB(255, 0, 0)),
		SummaryFunction: sparklineMax[T],
	}
	if width != 0 {
		w := width
		sparkline.Width = &w
	}
	for _, opt := range opts {
		if opt != nil {
			opt(sparkline)
		}
	}
	return sparkline
}

// sparklineMax is the default summary function, mirroring Python's max.
func sparklineMax[T ~int | ~float64](values []T) float64 {
	maximum := values[0]
	for _, value := range values[1:] {
		if value > maximum {
			maximum = value
		}
	}
	return float64(maximum)
}

// sparklineBuckets partitions data into numBuckets buckets. For example, the
// data [1, 2, 3, 4] partitioned into 2 buckets is [[1, 2], [3, 4]]. Empty
// partitions are omitted.
//
// It mirrors Sparkline._buckets.
func sparklineBuckets[T ~int | ~float64](data []T, numBuckets int) [][]T {
	buckets := make([][]T, 0)
	if numBuckets <= 0 {
		return buckets
	}
	length := len(data)
	for bucketNo := 0; bucketNo < numBuckets; bucketNo++ {
		start := length * bucketNo / numBuckets
		end := length * (bucketNo + 1) / numBuckets
		if start < end {
			buckets = append(buckets, data[start:end])
		}
	}
	return buckets
}

// sparklineWidth returns the configured width or the available width.
func (s *Sparkline[T]) sparklineWidth(options richgeometry.ConsoleOptions) int {
	if s.Width != nil && *s.Width != 0 {
		return *s.Width
	}
	return options.MaxWidth
}

// sparklineHeight returns the configured height or 1.
func (s *Sparkline[T]) sparklineHeight() int {
	if s.Height != nil && *s.Height != 0 {
		return *s.Height
	}
	return 1
}

// Render implements [richcore.Renderable]. It mirrors Sparkline.__rich_console__.
func (s *Sparkline[T]) Render(_ richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	width := s.sparklineWidth(options)
	height := s.sparklineHeight()

	lenData := len(s.Data)
	if lenData == 0 {
		segments := make([]richcore.Segment, 0, max(height, 0))
		for i := 0; i < height-1; i++ {
			segments = append(segments, richcore.SegmentLine())
		}
		minColor := s.MinColor
		segments = append(segments, richcore.Segment{
			Text:  renderablesRepeat("▁", width),
			Style: &minColor,
		})
		return segments
	}
	if lenData == 1 {
		segments := make([]richcore.Segment, 0, max(height*2, 0))
		for i := 0; i < height; i++ {
			maxColor := s.MaxColor
			segments = append(segments, richcore.Segment{
				Text:  renderablesRepeat("█", width),
				Style: &maxColor,
			})
			if i < height-1 {
				segments = append(segments, richcore.SegmentLine())
			}
		}
		return segments
	}

	const barLineSegments = 8
	barSegments := barLineSegments*height - 1

	minimum := s.Data[0]
	maximum := s.Data[0]
	for _, value := range s.Data[1:] {
		if value < minimum {
			minimum = value
		}
		if value > maximum {
			maximum = value
		}
	}
	extent := float64(maximum) - float64(minimum)
	if extent == 0 {
		extent = 1
	}

	minColor := s.MinColor.Color
	maxColor := s.MaxColor.Color
	if minColor == nil || maxColor == nil {
		panic("textual: Sparkline min/max color must have a color")
	}

	buckets := sparklineBuckets(s.Data, width)
	summaryFunction := s.SummaryFunction

	segments := make([]richcore.Segment, 0, max(height, 0)*max(width, 0)*2)
	for i := height - 1; i >= 0; i-- {
		currentBarPartLow := i * barLineSegments
		currentBarPartHigh := (i + 1) * barLineSegments

		bucketIndex := 0.0
		barsRendered := 0
		step := float64(len(buckets)) / float64(width)
		for barsRendered < width {
			partition := buckets[int(bucketIndex)]
			partitionSummary := summaryFunction(partition)
			heightRatio := (partitionSummary - float64(minimum)) / extent
			barIndex := int(heightRatio * float64(barSegments))

			var bar string
			withColor := false
			switch {
			case barIndex < currentBarPartLow:
				bar = " "
			case barIndex >= currentBarPartHigh:
				bar = "█"
				withColor = true
			default:
				bar = string(sparklineBarsRunes[barIndex%barLineSegments])
				withColor = true
			}

			var style *richstyle.Style
			if withColor {
				barColor := txcolor.BlendColors(*minColor, *maxColor, heightRatio)
				colorStyle := richstyle.StyleFromColor(barColor)
				style = &colorStyle
			}

			barsRendered++
			bucketIndex += step
			segments = append(segments, richcore.Segment{Text: bar, Style: style})
		}

		if i > 0 {
			segments = append(segments, richcore.SegmentLine())
		}
	}
	return segments
}

// Measure implements [richcore.Measurable]. It mirrors Sparkline.__rich_measure__.
func (s *Sparkline[T]) Measure(_ richcore.Console, options richgeometry.ConsoleOptions) richcore.Measurement {
	return richcore.Measurement{
		Minimum: s.sparklineWidth(options),
		Maximum: s.sparklineHeight(),
	}
}

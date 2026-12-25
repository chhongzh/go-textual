package render

import (
	"fmt"
	"iter"
	"sort"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// CanvasLineType is the type of a canvas line: "thin", "heavy" or "double".
// It mirrors textual.canvas.CanvasLineType.
type CanvasLineType string

// Canvas line types.
const (
	CanvasLineThin   CanvasLineType = "thin"
	CanvasLineHeavy  CanvasLineType = "heavy"
	CanvasLineDouble CanvasLineType = "double"
)

// canvasLineTypeIndex maps a line type on to its quad value (Python's
// _LINE_TYPE_INDEX).
var canvasLineTypeIndex = map[CanvasLineType]int{
	CanvasLineThin:   1,
	CanvasLineHeavy:  2,
	CanvasLineDouble: 3,
}

// canvasLineTypeValue returns the quad value for a line type, panicking on an
// unknown value like Python's dictionary lookup (KeyError). An empty line
// type is treated as "thin" so the zero value of the primitive structs is
// useful.
func CanvasLineTypeValue(lineType CanvasLineType) int {
	if lineType == "" {
		lineType = CanvasLineThin
	}
	index, ok := canvasLineTypeIndex[lineType]
	if !ok {
		panic(fmt.Sprintf("KeyError: %q", string(lineType)))
	}
	return index
}

// canvasSpan associates a sequence of character indices with a color
// (Python's _Span NamedTuple).
type canvasSpan struct {
	Start int
	End   int // exclusive
	Color txcolor.Color
}

// Primitive is the base interface for a canvas primitive
// (Python's Primitive base class). Implementations draw themselves on to the
// canvas in Render.
type Primitive interface {
	// Render renders the primitive to the canvas.
	Render(canvas *Canvas)
}

// HorizontalLine is a horizontal line primitive.
type HorizontalLine struct {
	Origin   txgeom.Offset
	Length   int
	Color    txcolor.Color
	LineType CanvasLineType
}

// NewHorizontalLine creates a HorizontalLine. The optional line type defaults
// to "thin".
func NewHorizontalLine(origin txgeom.Offset, length int, color txcolor.Color, lineType ...CanvasLineType) *HorizontalLine {
	lt := CanvasLineThin
	if len(lineType) > 0 {
		lt = lineType[0]
	}
	return &HorizontalLine{Origin: origin, Length: length, Color: color, LineType: lt}
}

// Render draws the horizontal line on to the canvas (Python's
// HorizontalLine.render).
func (h HorizontalLine) Render(canvas *Canvas) {
	x, y := h.Origin.X, h.Origin.Y
	if y < 0 || y > canvas.height-1 {
		return
	}
	boxLine := canvas.Box[y]
	lineTypeIndex := CanvasLineTypeValue(h.LineType)

	right := x + h.Length - 1
	xLo, xHi := canvas.xBounds(x, x+h.Length)
	inRange := func(value int) bool { return value >= xLo && value < xHi }

	if inRange(x) {
		boxLine[x] = CombineQuads(canvasBoxGet(boxLine, x), Quad{0, lineTypeIndex, 0, 0})
	}
	if inRange(right) {
		boxLine[right] = CombineQuads(canvasBoxGet(boxLine, right), Quad{0, 0, 0, lineTypeIndex})
	}

	lineQuad := Quad{0, lineTypeIndex, 0, lineTypeIndex}
	for boxX := range canvas.XRange(x+1, x+h.Length-1) {
		boxLine[boxX] = CombineQuads(canvasBoxGet(boxLine, boxX), lineQuad)
	}

	canvas.Spans[y] = append(canvas.Spans[y], canvasSpan{Start: x, End: x + h.Length, Color: h.Color})
}

// VerticalLine is a vertical line primitive.
type VerticalLine struct {
	Origin   txgeom.Offset
	Length   int
	Color    txcolor.Color
	LineType CanvasLineType
}

// NewVerticalLine creates a VerticalLine. The optional line type defaults to
// "thin".
func NewVerticalLine(origin txgeom.Offset, length int, color txcolor.Color, lineType ...CanvasLineType) *VerticalLine {
	lt := CanvasLineThin
	if len(lineType) > 0 {
		lt = lineType[0]
	}
	return &VerticalLine{Origin: origin, Length: length, Color: color, LineType: lt}
}

// Render draws the vertical line on to the canvas (Python's
// VerticalLine.render).
func (v VerticalLine) Render(canvas *Canvas) {
	x, y := v.Origin.X, v.Origin.Y
	if x < 0 || x >= canvas.width {
		return
	}
	lineTypeIndex := CanvasLineTypeValue(v.LineType)
	box := canvas.Box

	yLo, yHi := canvas.yBounds(y, y+v.Length)
	inRange := func(value int) bool { return value >= yLo && value < yHi }

	if inRange(y) {
		box[y][x] = CombineQuads(canvasBoxGet(box[y], x), Quad{0, 0, lineTypeIndex, 0})
	}
	bottom := y + v.Length - 1
	if inRange(bottom) {
		box[bottom][x] = CombineQuads(canvasBoxGet(box[bottom], x), Quad{lineTypeIndex, 0, 0, 0})
	}
	lineQuad := Quad{lineTypeIndex, 0, lineTypeIndex, 0}

	for boxY := range canvas.YRange(y+1, y+v.Length-1) {
		box[boxY][x] = CombineQuads(canvasBoxGet(box[boxY], x), lineQuad)
	}

	span := canvasSpan{Start: x, End: x + 1, Color: v.Color}
	for spanY := range canvas.YRange(y, y+v.Length) {
		canvas.Spans[spanY] = append(canvas.Spans[spanY], span)
	}
}

// Rectangle is a rectangle primitive.
type Rectangle struct {
	Origin   txgeom.Offset
	Width    int
	Height   int
	Color    txcolor.Color
	LineType CanvasLineType
}

// NewRectangle creates a Rectangle. The optional line type defaults to
// "thin".
func NewRectangle(origin txgeom.Offset, width, height int, color txcolor.Color, lineType ...CanvasLineType) *Rectangle {
	lt := CanvasLineThin
	if len(lineType) > 0 {
		lt = lineType[0]
	}
	return &Rectangle{Origin: origin, Width: width, Height: height, Color: color, LineType: lt}
}

// Render draws the rectangle on to the canvas (Python's Rectangle.render).
func (r Rectangle) Render(canvas *Canvas) {
	origin := r.Origin
	width := r.Width
	height := r.Height
	color := r.Color
	lineType := r.LineType
	HorizontalLine{Origin: origin, Length: width, Color: color, LineType: lineType}.Render(canvas)
	HorizontalLine{
		Origin:   origin.Add(txgeom.Offset{X: 0, Y: height - 1}),
		Length:   width,
		Color:    color,
		LineType: lineType,
	}.Render(canvas)
	VerticalLine{Origin: origin, Length: height, Color: color, LineType: lineType}.Render(canvas)
	VerticalLine{
		Origin:   origin.Add(txgeom.Offset{X: width - 1, Y: 0}),
		Length:   height,
		Color:    color,
		LineType: lineType,
	}.Render(canvas)
}

// Canvas is a character canvas.
type Canvas struct {
	width  int
	height int
	Lines  [][]rune
	Box    []map[int]Quad
	Spans  [][]canvasSpan
}

// NewCanvas creates a Canvas of the given width and height (in cells).
func NewCanvas(width, height int) *Canvas {
	allocHeight := height
	if allocHeight < 0 {
		allocHeight = 0
	}
	blankLine := []rune(StripRepeatSpaces(width))
	canvas := &Canvas{
		width:  width,
		height: height,
		Lines:  make([][]rune, allocHeight),
		Box:    make([]map[int]Quad, allocHeight),
		Spans:  make([][]canvasSpan, allocHeight),
	}
	for row := 0; row < allocHeight; row++ {
		line := make([]rune, len(blankLine))
		copy(line, blankLine)
		canvas.Lines[row] = line
		canvas.Box[row] = make(map[int]Quad)
	}
	return canvas
}

// Width returns the canvas width (Python's Canvas.width).
func (c *Canvas) Width() int { return c.width }

// Height returns the canvas height (Python's Canvas.height).
func (c *Canvas) Height() int { return c.height }

// xBounds returns the clipped bounds of a horizontal range.
func (c *Canvas) xBounds(start, end int) (int, int) {
	return txgeom.Clamp(start, 0, c.width), txgeom.Clamp(end, 0, c.width)
}

// yBounds returns the clipped bounds of a vertical range.
func (c *Canvas) yBounds(start, end int) (int, int) {
	return txgeom.Clamp(start, 0, c.height), txgeom.Clamp(end, 0, c.height)
}

// XRange returns an iterator over x values clipped to the canvas dimensions
// (Python's Canvas.x_range).
func (c *Canvas) XRange(start, end int) iter.Seq[int] {
	lo, hi := c.xBounds(start, end)
	return txgeom.GeomIntRange(lo, hi)
}

// YRange returns an iterator over y values clipped to the canvas dimensions
// (Python's Canvas.y_range).
func (c *Canvas) YRange(start, end int) iter.Seq[int] {
	lo, hi := c.yBounds(start, end)
	return txgeom.GeomIntRange(lo, hi)
}

// canvasBoxGet returns the quad stored for offset in a box row, or the zero
// quad when absent (Python's defaultdict default).
func canvasBoxGet(boxLine map[int]Quad, offset int) Quad {
	if quad, ok := boxLine[offset]; ok {
		return quad
	}
	return Quad{}
}

// canvasSpanPoint is an entry in the span boundary list used while rendering.
type canvasSpanPoint struct {
	offset  int
	leaving bool
	styleID int
}

// Render renders the canvas (Python's Canvas.render).
//
// The primitives are rendered first, then the box drawing characters are
// resolved and colored strips are produced from the recorded spans.
func (c *Canvas) Render(primitives []Primitive, baseStyle richstyle.Style) *StripRenderable {
	for _, primitive := range primitives {
		if primitive != nil {
			primitive.Render(c)
		}
	}

	c.renderBoxes()

	width := c.width
	color := txcolor.Transparent
	if baseStyle.Bgcolor != nil {
		color = StripColorFromRich(baseStyle.Bgcolor)
	}

	strips := make([]*Strip, 0, len(c.Spans))
	for rowIndex, rawSpans := range c.Spans {
		line := c.Lines[rowIndex]
		text := string(line)
		if len(rawSpans) > 0 {
			segments := renderCanvasSpans(rawSpans, text, width, color, baseStyle)
			strips = append(strips, NewStrip(segments, width))
			continue
		}
		style := baseStyle
		strips = append(strips, NewStrip([]richcore.Segment{{Text: text, Style: &style}}, width))
	}

	return NewStripRenderable(strips, width)
}

// renderBoxes resolves the recorded box drawing quads into characters.
func (c *Canvas) renderBoxes() {
	for rowIndex, boxRow := range c.Box {
		line := c.Lines[rowIndex]
		for offset, quad := range boxRow {
			character, ok := BoxCharacters[quad]
			if !ok {
				panic(fmt.Sprintf("KeyError: %v", quad))
			}
			if offset < 0 || offset >= len(line) {
				panic(fmt.Sprintf("IndexError: index out of range: %d", offset))
			}
			if runes := []rune(character); len(runes) > 0 {
				line[offset] = runes[0]
			}
		}
	}
}

// renderCanvasSpans renders one line's spans into colored segments.
func renderCanvasSpans(rawSpans []canvasSpan, text string, width int, color txcolor.Color, baseStyle richstyle.Style) []richcore.Segment {
	colors := make([]txcolor.Color, 0, len(rawSpans)+1)
	colors = append(colors, color)
	for _, span := range rawSpans {
		colors = append(colors, span.Color)
	}

	points := canvasSpanPoints(rawSpans, width)
	segments := make([]richcore.Segment, 0, len(points))
	active := make(map[int]struct{})
	for index := 0; index+1 < len(points); index++ {
		point := points[index]
		nextOffset := points[index+1].offset
		if point.leaving {
			delete(active, point.styleID)
		} else {
			active[point.styleID] = struct{}{}
		}
		if nextOffset <= point.offset {
			continue
		}
		styleIndex := 0
		if len(active) > 0 {
			styleIndex = -1
			for id := range active {
				if id > styleIndex {
					styleIndex = id
				}
			}
		}
		foreground := richstyle.StyleFromColor(StripRichColor(colors[styleIndex]))
		style := baseStyle.Add(&foreground)
		segments = append(segments, richcore.Segment{
			Text:  CanvasPySlice(text, point.offset, nextOffset),
			Style: &style,
		})
	}
	return segments
}

// canvasSpanPoints builds and sorts the span boundary points for a line.
func canvasSpanPoints(rawSpans []canvasSpan, width int) []canvasSpanPoint {
	points := make([]canvasSpanPoint, 0, 2*len(rawSpans)+2)
	points = append(points, canvasSpanPoint{offset: 0, leaving: false, styleID: 0})
	for index, span := range rawSpans {
		points = append(points, canvasSpanPoint{offset: span.Start, leaving: false, styleID: index + 1})
	}
	for index, span := range rawSpans {
		points = append(points, canvasSpanPoint{offset: span.End, leaving: true, styleID: index + 1})
	}
	points = append(points, canvasSpanPoint{offset: width, leaving: true, styleID: 0})
	sort.SliceStable(points, func(i, j int) bool {
		if points[i].offset != points[j].offset {
			return points[i].offset < points[j].offset
		}
		return !points[i].leaving && points[j].leaving
	})
	return points
}

// canvasPySlice implements Python string slicing text[start:end] with
// negative indices and clamping (no step).
func CanvasPySlice(text string, start, end int) string {
	runes := []rune(text)
	length := len(runes)
	if start < 0 {
		start += length
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += length
		if end < 0 {
			end = 0
		}
	}
	if start > length {
		start = length
	}
	if end > length {
		end = length
	}
	if end <= start {
		return ""
	}
	return string(runes[start:end])
}

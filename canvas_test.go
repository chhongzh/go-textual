package textual

import (
	"reflect"
	"testing"

	rich "github.com/chhongzh/go-rich"
)

// Compile-time checks that the primitives implement Primitive.
var (
	_ Primitive = (*HorizontalLine)(nil)
	_ Primitive = (*VerticalLine)(nil)
	_ Primitive = (*Rectangle)(nil)
	_ Primitive = HorizontalLine{}
	_ Primitive = VerticalLine{}
	_ Primitive = Rectangle{}
)

func testColor(t *testing.T, definition string) Color {
	t.Helper()
	color, err := ParseColor(definition)
	if err != nil {
		t.Fatalf("ParseColor(%q): %v", definition, err)
	}
	return color
}

// renderableDump returns the segments of every strip in a StripRenderable as
// "text|style" strings.
func renderableDump(renderable *StripRenderable) [][]string {
	result := make([][]string, len(renderable.Strips))
	for index, strip := range renderable.Strips {
		result[index] = stripDump(strip)
	}
	return result
}

func TestCanvasLineType(t *testing.T) {
	if CanvasLineThin != "thin" || CanvasLineHeavy != "heavy" || CanvasLineDouble != "double" {
		t.Error("unexpected CanvasLineType constant values")
	}
	if got := canvasLineTypeValue(CanvasLineThin); got != 1 {
		t.Errorf("thin index = %d, want 1", got)
	}
	if got := canvasLineTypeValue(CanvasLineHeavy); got != 2 {
		t.Errorf("heavy index = %d, want 2", got)
	}
	if got := canvasLineTypeValue(CanvasLineDouble); got != 3 {
		t.Errorf("double index = %d, want 3", got)
	}
	// Empty defaults to thin so zero-valued primitives work.
	if got := canvasLineTypeValue(""); got != 1 {
		t.Errorf("empty index = %d, want 1", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("expected panic for unknown line type")
		}
	}()
	canvasLineTypeValue("dotted")
}

func TestCanvasDimensionsAndRanges(t *testing.T) {
	canvas := NewCanvas(5, 3)
	if canvas.Width() != 5 || canvas.Height() != 3 {
		t.Errorf("size = %dx%d, want 5x3", canvas.Width(), canvas.Height())
	}
	if len(canvas.Lines) != 3 || len(canvas.Box) != 3 || len(canvas.Spans) != 3 {
		t.Errorf("unexpected row counts: %d %d %d", len(canvas.Lines), len(canvas.Box), len(canvas.Spans))
	}
	for row, line := range canvas.Lines {
		if got := string(line); got != "     " {
			t.Errorf("line %d = %q, want 5 spaces", row, got)
		}
	}

	collect := func(seq func(yield func(int) bool)) []int {
		var values []int
		seq(func(value int) bool {
			values = append(values, value)
			return true
		})
		return values
	}

	rangeTests := []struct {
		start, end int
		want       []int
	}{
		{0, 5, []int{0, 1, 2, 3, 4}},
		{2, 4, []int{2, 3}},
		{-2, 2, []int{0, 1}},
		{3, 10, []int{3, 4}},
		{-5, 10, []int{0, 1, 2, 3, 4}},
		{4, 2, nil},
		{10, 20, nil},
		{-10, -5, nil},
	}
	for _, test := range rangeTests {
		if got := collect(canvas.XRange(test.start, test.end)); !reflect.DeepEqual(got, test.want) {
			t.Errorf("XRange(%d, %d) = %v, want %v", test.start, test.end, got, test.want)
		}
	}
	yTests := []struct {
		start, end int
		want       []int
	}{
		{0, 3, []int{0, 1, 2}},
		{1, 2, []int{1}},
		{-1, 2, []int{0, 1}},
		{2, 10, []int{2}},
		{3, 1, nil},
	}
	for _, test := range yTests {
		if got := collect(canvas.YRange(test.start, test.end)); !reflect.DeepEqual(got, test.want) {
			t.Errorf("YRange(%d, %d) = %v, want %v", test.start, test.end, got, test.want)
		}
	}

	// Degenerate sizes allocate no rows and clamp ranges to empty.
	zero := NewCanvas(0, 0)
	if len(zero.Lines) != 0 || len(zero.Box) != 0 || len(zero.Spans) != 0 {
		t.Error("expected no rows for 0x0 canvas")
	}
	if got := collect(zero.XRange(0, 5)); len(got) != 0 {
		t.Errorf("XRange on 0-width canvas = %v, want empty", got)
	}
	negative := NewCanvas(3, -2)
	if negative.Height() != -2 {
		t.Errorf("Height() = %d, want -2", negative.Height())
	}
	if len(negative.Lines) != 0 {
		t.Errorf("len(lines) = %d, want 0 for negative height", len(negative.Lines))
	}
}

func TestCanvasRenderRectangleThin(t *testing.T) {
	red := testColor(t, "red")
	canvas := NewCanvas(8, 4)
	renderable := canvas.Render([]Primitive{
		NewRectangle(Offset{X: 1, Y: 1}, 5, 3, red),
	}, rich.NullStyle())
	got := renderableDump(renderable)
	want := [][]string{
		{"        |none"},
		{" |#000000", "┌|#ff0000", "───|#ff0000", "┐|#ff0000", "  |#000000"},
		{" |#000000", "│|#ff0000", "   |#000000", "│|#ff0000", "  |#000000"},
		{" |#000000", "└|#ff0000", "───|#ff0000", "┘|#ff0000", "  |#000000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render:\n got  %#v\n want %#v", got, want)
	}
	if len(renderable.Strips) != 4 {
		t.Errorf("strips = %d, want 4", len(renderable.Strips))
	}
	for index, strip := range renderable.Strips {
		if strip.CellLength() != 8 {
			t.Errorf("strip %d cell length = %d, want 8", index, strip.CellLength())
		}
	}
	if got := renderable.Measure(nil, rich.ConsoleOptions{}); got != (rich.Measurement{Minimum: 8, Maximum: 8}) {
		t.Errorf("Measure() = %+v, want {8, 8}", got)
	}
}

func TestCanvasRenderRectangleHeavyWithBackground(t *testing.T) {
	blue := testColor(t, "blue")
	canvas := NewCanvas(8, 4)
	baseStyle := rich.NewStyle(rich.WithBgcolor("#123456"))
	renderable := canvas.Render([]Primitive{
		NewRectangle(Offset{X: 0, Y: 0}, 8, 4, blue, CanvasLineHeavy),
	}, baseStyle)
	got := renderableDump(renderable)
	want := [][]string{
		{"┏|#0000ff on #123456", "━━━━━━|#0000ff on #123456", "┓|#0000ff on #123456"},
		{"┃|#0000ff on #123456", "      |#123456 on #123456", "┃|#0000ff on #123456"},
		{"┃|#0000ff on #123456", "      |#123456 on #123456", "┃|#0000ff on #123456"},
		{"┗|#0000ff on #123456", "━━━━━━|#0000ff on #123456", "┛|#0000ff on #123456"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasRenderOverlappingPrimitives(t *testing.T) {
	red := testColor(t, "red")
	blue := testColor(t, "blue")
	green := testColor(t, "green")
	canvas := NewCanvas(10, 5)
	renderable := canvas.Render([]Primitive{
		NewRectangle(Offset{X: 0, Y: 0}, 10, 5, red, CanvasLineDouble),
		NewHorizontalLine(Offset{X: 2, Y: 2}, 6, blue, CanvasLineThin),
		NewVerticalLine(Offset{X: 4, Y: 1}, 3, green, CanvasLineThin),
	}, rich.NewStyle(rich.WithBold(true)))
	got := renderableDump(renderable)
	want := [][]string{
		{"╔|bold #ff0000", "════════|bold #ff0000", "╗|bold #ff0000"},
		{"║|bold #ff0000", "   |bold #000000", "╷|bold #008000", "    |bold #000000", "║|bold #ff0000"},
		{"║|bold #ff0000", " |bold #000000", "╶─|bold #0000ff", "┼|bold #008000", "──╴|bold #0000ff", " |bold #000000", "║|bold #ff0000"},
		{"║|bold #ff0000", "   |bold #000000", "╵|bold #008000", "    |bold #000000", "║|bold #ff0000"},
		{"╚|bold #ff0000", "════════|bold #ff0000", "╝|bold #ff0000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasRenderCross(t *testing.T) {
	red := testColor(t, "red")
	blue := testColor(t, "blue")
	canvas := NewCanvas(5, 5)
	renderable := canvas.Render([]Primitive{
		NewHorizontalLine(Offset{X: 0, Y: 2}, 5, red, CanvasLineHeavy),
		NewVerticalLine(Offset{X: 2, Y: 0}, 5, blue, CanvasLineDouble),
	}, rich.NullStyle())
	got := renderableDump(renderable)
	want := [][]string{
		{"  |#000000", "╻|#0000ff", "  |#000000"},
		{"  |#000000", "║|#0000ff", "  |#000000"},
		{"╺━|#ff0000", "╫|#0000ff", "━╸|#ff0000"},
		{"  |#000000", "║|#0000ff", "  |#000000"},
		{"  |#000000", "╹|#0000ff", "  |#000000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasRenderOutOfBounds(t *testing.T) {
	red := testColor(t, "red")
	tests := []struct {
		name       string
		width      int
		height     int
		primitives []Primitive
		want       [][]string
	}{
		{
			name: "negative x", width: 5, height: 2,
			primitives: []Primitive{NewHorizontalLine(Offset{X: -5, Y: 0}, 10, red)},
			want: [][]string{
				{"|#ff0000", "────╴|#ff0000"},
				{"     |none"},
			},
		},
		{
			name: "overflow x", width: 5, height: 2,
			primitives: []Primitive{NewHorizontalLine(Offset{X: 3, Y: 0}, 10, red)},
			want: [][]string{
				{"   |#000000", "╶─|#ff0000", "|#ff0000"},
				{"     |none"},
			},
		},
		{
			name: "negative y", width: 5, height: 2,
			primitives: []Primitive{NewVerticalLine(Offset{X: 2, Y: -2}, 5, red)},
			want: [][]string{
				{"  |#000000", "│|#ff0000", "  |#000000"},
				{"  |#000000", "│|#ff0000", "  |#000000"},
			},
		},
		{
			name: "horizontal out of canvas", width: 4, height: 2,
			primitives: []Primitive{NewHorizontalLine(Offset{X: 0, Y: 5}, 4, red)},
			want: [][]string{
				{"    |none"},
				{"    |none"},
			},
		},
		{
			name: "vertical out of canvas", width: 4, height: 2,
			primitives: []Primitive{NewVerticalLine(Offset{X: 7, Y: 0}, 2, red)},
			want: [][]string{
				{"    |none"},
				{"    |none"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			canvas := NewCanvas(test.width, test.height)
			renderable := canvas.Render(test.primitives, rich.NullStyle())
			if got := renderableDump(renderable); !reflect.DeepEqual(got, test.want) {
				t.Errorf("render:\n got  %#v\n want %#v", got, test.want)
			}
		})
	}
}

func TestCanvasRenderEmpty(t *testing.T) {
	canvas := NewCanvas(4, 2)
	renderable := canvas.Render(nil, rich.NullStyle())
	got := renderableDump(renderable)
	want := [][]string{
		{"    |none"},
		{"    |none"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render:\n got  %#v\n want %#v", got, want)
	}

	// A nil primitive in the list is skipped.
	canvas2 := NewCanvas(4, 1)
	got2 := renderableDump(canvas2.Render([]Primitive{nil}, rich.NullStyle()))
	if !reflect.DeepEqual(got2, [][]string{{"    |none"}}) {
		t.Errorf("nil primitive render = %#v", got2)
	}
}

func TestCanvasRenderSpans(t *testing.T) {
	red := testColor(t, "red")
	blue := testColor(t, "blue")

	// Two overlapping spans on the same line: the later span wins.
	canvas := NewCanvas(6, 1)
	got := renderableDump(canvas.Render([]Primitive{
		NewHorizontalLine(Offset{X: 0, Y: 0}, 4, red),
		NewHorizontalLine(Offset{X: 2, Y: 0}, 4, blue),
	}, rich.NullStyle()))
	want := [][]string{{"╶─|#ff0000", "──|#0000ff", "─╴|#0000ff"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("two spans:\n got  %#v\n want %#v", got, want)
	}

	// A 1x1 rectangle produces a crossing at its single cell.
	canvas = NewCanvas(3, 3)
	got = renderableDump(canvas.Render([]Primitive{NewRectangle(Offset{X: 1, Y: 1}, 1, 1, red)}, rich.NullStyle()))
	want = [][]string{
		{"   |none"},
		{" |#000000", "┼|#ff0000", " |#000000"},
		{"   |none"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("1x1:\n got  %#v\n want %#v", got, want)
	}

	// A 4x1 double rectangle.
	canvas = NewCanvas(4, 1)
	got = renderableDump(canvas.Render([]Primitive{NewRectangle(Offset{X: 0, Y: 0}, 4, 1, red, CanvasLineDouble)}, rich.NullStyle()))
	want = [][]string{{"╠|#ff0000", "══|#ff0000", "╣|#ff0000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("height 1:\n got  %#v\n want %#v", got, want)
	}

	// A horizontal line of length 1 and length 0.
	canvas = NewCanvas(4, 1)
	got = renderableDump(canvas.Render([]Primitive{NewHorizontalLine(Offset{X: 1, Y: 0}, 1, red)}, rich.NullStyle()))
	want = [][]string{{" |#000000", "─|#ff0000", "  |#000000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("len 1:\n got  %#v\n want %#v", got, want)
	}
	canvas = NewCanvas(4, 1)
	got = renderableDump(canvas.Render([]Primitive{NewHorizontalLine(Offset{X: 1, Y: 0}, 0, red)}, rich.NullStyle()))
	want = [][]string{{" |#000000", "   |#000000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("len 0:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasPrimitiveDefaultsAndStructLiterals(t *testing.T) {
	red := testColor(t, "red")

	horizontal := NewHorizontalLine(Offset{X: 0, Y: 0}, 3, red)
	if horizontal.LineType != CanvasLineThin {
		t.Errorf("default line type = %q, want thin", horizontal.LineType)
	}
	vertical := NewVerticalLine(Offset{X: 0, Y: 0}, 3, red, CanvasLineHeavy)
	if vertical.LineType != CanvasLineHeavy {
		t.Errorf("line type = %q, want heavy", vertical.LineType)
	}
	rectangle := NewRectangle(Offset{X: 0, Y: 0}, 3, 3, red, CanvasLineDouble)
	if rectangle.LineType != CanvasLineDouble || rectangle.Width != 3 || rectangle.Height != 3 {
		t.Errorf("unexpected rectangle: %+v", rectangle)
	}

	// Zero-valued LineType is treated as thin. A lone horizontal line has
	// half-line end caps rather than corners.
	canvas := NewCanvas(4, 1)
	got := renderableDump(canvas.Render([]Primitive{
		HorizontalLine{Origin: Offset{X: 0, Y: 0}, Length: 4, Color: red},
	}, rich.NullStyle()))
	want := [][]string{{"╶──╴|#ff0000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("zero line type:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasPrimitivesImplementPrimitive(t *testing.T) {
	red := testColor(t, "red")
	// Render directly through the Primitive interface.
	var primitive Primitive = NewRectangle(Offset{X: 0, Y: 0}, 3, 2, red)
	canvas := NewCanvas(3, 2)
	primitive.Render(canvas)
	renderable := canvas.Render(nil, rich.NullStyle())
	got := renderableDump(renderable)
	want := [][]string{
		{"┌|#ff0000", "─|#ff0000", "┐|#ff0000"},
		{"└|#ff0000", "─|#ff0000", "┘|#ff0000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("direct primitive render:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasRenderBaseStyleWithColor(t *testing.T) {
	// Base style with a foreground color: the foreground is replaced by the
	// span color, while other attributes are retained.
	red := testColor(t, "red")
	baseStyle := rich.NewStyle(rich.WithColor("#00ff00"), rich.WithItalic(true))
	canvas := NewCanvas(3, 1)
	got := renderableDump(canvas.Render([]Primitive{
		NewHorizontalLine(Offset{X: 0, Y: 0}, 3, red),
	}, baseStyle))
	// Row has spans covering [0, 3) so no base-only segment exists.
	if len(got) != 1 || len(got[0]) != 1 {
		t.Fatalf("unexpected render: %#v", got)
	}
	if got[0][0] != "╶─╴|italic #ff0000" {
		t.Errorf("segment = %q, want %q", got[0][0], "╶─╴|italic #ff0000")
	}
}

func TestCanvasPySlice(t *testing.T) {
	tests := []struct {
		text       string
		start, end int
		want       string
	}{
		{"abcde", 0, 3, "abc"},
		{"abcde", 2, 5, "cde"},
		{"abcde", 2, 2, ""},
		{"abcde", 4, 2, ""},
		{"abcde", -5, 0, ""},
		{"abcde", -5, -2, "abc"},
		{"abcde", -2, 5, "de"},
		{"abcde", -10, -5, ""},
		{"abcde", 0, 100, "abcde"},
		{"abcde", 100, 200, ""},
		{"日本語", 0, 2, "日本"},
		{"日本語", -1, 3, "語"},
		{"", 0, 5, ""},
	}
	for _, test := range tests {
		if got := canvasPySlice(test.text, test.start, test.end); got != test.want {
			t.Errorf("canvasPySlice(%q, %d, %d) = %q, want %q", test.text, test.start, test.end, got, test.want)
		}
	}
}

func TestCanvasRenderCachesLines(t *testing.T) {
	// Rendering resolves box characters into the canvas lines, as Python's
	// Canvas.render mutates self.lines in place.
	red := testColor(t, "red")
	canvas := NewCanvas(3, 1)
	canvas.Render([]Primitive{NewHorizontalLine(Offset{X: 0, Y: 0}, 3, red)}, rich.NullStyle())
	if got := string(canvas.Lines[0]); got != "╶─╴" {
		t.Errorf("canvas.lines[0] = %q, want %q", got, "╶─╴")
	}
}

func TestCanvasRenderPanicsOnInvalidBox(t *testing.T) {
	t.Run("unknown quad", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("expected panic for unknown quad")
			}
		}()
		canvas := NewCanvas(2, 1)
		canvas.Box[0][0] = Quad{9, 9, 9, 9}
		canvas.Render(nil, rich.NullStyle())
	})
	t.Run("offset out of range", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("expected panic for out of range offset")
			}
		}()
		canvas := NewCanvas(2, 1)
		canvas.Box[0][5] = Quad{0, 0, 0, 0}
		canvas.Render(nil, rich.NullStyle())
	})
}

func TestCanvasPySliceNegativeClamp(t *testing.T) {
	if got := canvasPySlice("abcde", 0, -10); got != "" {
		t.Errorf("canvasPySlice(0, -10) = %q, want empty", got)
	}
	if got := canvasPySlice("abcde", -10, -10); got != "" {
		t.Errorf("canvasPySlice(-10, -10) = %q, want empty", got)
	}
	if got := canvasPySlice("abcde", -10, 2); got != "ab" {
		t.Errorf("canvasPySlice(-10, 2) = %q, want ab", got)
	}
}

func TestCanvasRenderANSIColors(t *testing.T) {
	red := testColor(t, "ansi_red")
	canvas := NewCanvas(3, 1)
	got := renderableDump(canvas.Render([]Primitive{
		NewHorizontalLine(Offset{X: 0, Y: 0}, 3, red),
	}, rich.NullStyle()))
	if want := [][]string{{"╶─╴|color(1)"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ansi red:\n got  %#v\n want %#v", got, want)
	}

	// Default colors (foreground and background).
	defaultColor := testColor(t, "ansi_default")
	canvas = NewCanvas(3, 1)
	got = renderableDump(canvas.Render([]Primitive{
		NewHorizontalLine(Offset{X: 0, Y: 0}, 3, defaultColor),
	}, rich.NewStyle(rich.WithBgcolor("default"))))
	if want := [][]string{{"╶─╴|default on default"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ansi default:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasRenderDegenerateSizes(t *testing.T) {
	red := testColor(t, "red")

	// Zero width: rows exist but no cells; a span still produces an empty
	// styled segment.
	canvas := NewCanvas(0, 1)
	got := renderableDump(canvas.Render([]Primitive{
		NewHorizontalLine(Offset{X: 0, Y: 0}, 3, red),
	}, rich.NullStyle()))
	if want := [][]string{{"|#ff0000"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("0x1 horizontal:\n got  %#v\n want %#v", got, want)
	}
	canvas = NewCanvas(0, 1)
	got = renderableDump(canvas.Render([]Primitive{
		NewVerticalLine(Offset{X: 0, Y: 0}, 3, red),
	}, rich.NullStyle()))
	if want := [][]string{{"|none"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("0x1 vertical:\n got  %#v\n want %#v", got, want)
	}

	// Zero height: no rows at all.
	for _, canvas := range []*Canvas{NewCanvas(1, 0), NewCanvas(0, 0)} {
		got := renderableDump(canvas.Render([]Primitive{
			NewRectangle(Offset{X: 0, Y: 0}, 2, 2, red),
		}, rich.NullStyle()))
		if len(got) != 0 {
			t.Errorf("zero-height canvas render = %#v, want empty", got)
		}
	}
}

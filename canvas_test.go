package textual

import (
	"reflect"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
)

// Compile-time checks that the primitives implement Primitive.
var (
	_ txrender.Primitive = (*txrender.HorizontalLine)(nil)
	_ txrender.Primitive = (*txrender.VerticalLine)(nil)
	_ txrender.Primitive = (*txrender.Rectangle)(nil)
	_ txrender.Primitive = txrender.HorizontalLine{}
	_ txrender.Primitive = txrender.VerticalLine{}
	_ txrender.Primitive = txrender.Rectangle{}
)

func testColor(t *testing.T, definition string) txcolor.Color {
	t.Helper()
	color, err := txcolor.ParseColor(definition)
	if err != nil {
		t.Fatalf("ParseColor(%q): %v", definition, err)
	}
	return color
}

// renderableDump returns the segments of every strip in a StripRenderable as
// "text|style" strings.
func renderableDump(renderable *txrender.StripRenderable) [][]string {
	result := make([][]string, len(renderable.Strips))
	for index, strip := range renderable.Strips {
		result[index] = stripDump(strip)
	}
	return result
}

func TestCanvasLineType(t *testing.T) {
	if txrender.CanvasLineThin != "thin" || txrender.CanvasLineHeavy != "heavy" || txrender.CanvasLineDouble != "double" {
		t.Error("unexpected CanvasLineType constant values")
	}
	if got := txrender.CanvasLineTypeValue(txrender.CanvasLineThin); got != 1 {
		t.Errorf("thin index = %d, want 1", got)
	}
	if got := txrender.CanvasLineTypeValue(txrender.CanvasLineHeavy); got != 2 {
		t.Errorf("heavy index = %d, want 2", got)
	}
	if got := txrender.CanvasLineTypeValue(txrender.CanvasLineDouble); got != 3 {
		t.Errorf("double index = %d, want 3", got)
	}
	// Empty defaults to thin so zero-valued primitives work.
	if got := txrender.CanvasLineTypeValue(""); got != 1 {
		t.Errorf("empty index = %d, want 1", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("expected panic for unknown line type")
		}
	}()
	txrender.CanvasLineTypeValue("dotted")
}

func TestCanvasDimensionsAndRanges(t *testing.T) {
	canvas := txrender.NewCanvas(5, 3)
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
	zero := txrender.NewCanvas(0, 0)
	if len(zero.Lines) != 0 || len(zero.Box) != 0 || len(zero.Spans) != 0 {
		t.Error("expected no rows for 0x0 canvas")
	}
	if got := collect(zero.XRange(0, 5)); len(got) != 0 {
		t.Errorf("XRange on 0-width canvas = %v, want empty", got)
	}
	negative := txrender.NewCanvas(3, -2)
	if negative.Height() != -2 {
		t.Errorf("Height() = %d, want -2", negative.Height())
	}
	if len(negative.Lines) != 0 {
		t.Errorf("len(lines) = %d, want 0 for negative height", len(negative.Lines))
	}
}

func TestCanvasRenderRectangleThin(t *testing.T) {
	red := testColor(t, "red")
	canvas := txrender.NewCanvas(8, 4)
	renderable := canvas.Render([]txrender.Primitive{
		txrender.NewRectangle(txgeom.Offset{X: 1, Y: 1}, 5, 3, red),
	}, richstyle.NullStyle())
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
	if got := renderable.Measure(nil, richgeometry.ConsoleOptions{}); got != (richcore.Measurement{Minimum: 8, Maximum: 8}) {
		t.Errorf("Measure() = %+v, want {8, 8}", got)
	}
}

func TestCanvasRenderRectangleHeavyWithBackground(t *testing.T) {
	blue := testColor(t, "blue")
	canvas := txrender.NewCanvas(8, 4)
	baseStyle := richstyle.NewStyle(richstyle.WithBgcolor("#123456"))
	renderable := canvas.Render([]txrender.Primitive{
		txrender.NewRectangle(txgeom.Offset{X: 0, Y: 0}, 8, 4, blue, txrender.CanvasLineHeavy),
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
	canvas := txrender.NewCanvas(10, 5)
	renderable := canvas.Render([]txrender.Primitive{
		txrender.NewRectangle(txgeom.Offset{X: 0, Y: 0}, 10, 5, red, txrender.CanvasLineDouble),
		txrender.NewHorizontalLine(txgeom.Offset{X: 2, Y: 2}, 6, blue, txrender.CanvasLineThin),
		txrender.NewVerticalLine(txgeom.Offset{X: 4, Y: 1}, 3, green, txrender.CanvasLineThin),
	}, richstyle.NewStyle(richstyle.WithBold(true)))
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
	canvas := txrender.NewCanvas(5, 5)
	renderable := canvas.Render([]txrender.Primitive{
		txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 2}, 5, red, txrender.CanvasLineHeavy),
		txrender.NewVerticalLine(txgeom.Offset{X: 2, Y: 0}, 5, blue, txrender.CanvasLineDouble),
	}, richstyle.NullStyle())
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
		primitives []txrender.Primitive
		want       [][]string
	}{
		{
			name: "negative x", width: 5, height: 2,
			primitives: []txrender.Primitive{txrender.NewHorizontalLine(txgeom.Offset{X: -5, Y: 0}, 10, red)},
			want: [][]string{
				{"|#ff0000", "────╴|#ff0000"},
				{"     |none"},
			},
		},
		{
			name: "overflow x", width: 5, height: 2,
			primitives: []txrender.Primitive{txrender.NewHorizontalLine(txgeom.Offset{X: 3, Y: 0}, 10, red)},
			want: [][]string{
				{"   |#000000", "╶─|#ff0000", "|#ff0000"},
				{"     |none"},
			},
		},
		{
			name: "negative y", width: 5, height: 2,
			primitives: []txrender.Primitive{txrender.NewVerticalLine(txgeom.Offset{X: 2, Y: -2}, 5, red)},
			want: [][]string{
				{"  |#000000", "│|#ff0000", "  |#000000"},
				{"  |#000000", "│|#ff0000", "  |#000000"},
			},
		},
		{
			name: "horizontal out of canvas", width: 4, height: 2,
			primitives: []txrender.Primitive{txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 5}, 4, red)},
			want: [][]string{
				{"    |none"},
				{"    |none"},
			},
		},
		{
			name: "vertical out of canvas", width: 4, height: 2,
			primitives: []txrender.Primitive{txrender.NewVerticalLine(txgeom.Offset{X: 7, Y: 0}, 2, red)},
			want: [][]string{
				{"    |none"},
				{"    |none"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			canvas := txrender.NewCanvas(test.width, test.height)
			renderable := canvas.Render(test.primitives, richstyle.NullStyle())
			if got := renderableDump(renderable); !reflect.DeepEqual(got, test.want) {
				t.Errorf("render:\n got  %#v\n want %#v", got, test.want)
			}
		})
	}
}

func TestCanvasRenderEmpty(t *testing.T) {
	canvas := txrender.NewCanvas(4, 2)
	renderable := canvas.Render(nil, richstyle.NullStyle())
	got := renderableDump(renderable)
	want := [][]string{
		{"    |none"},
		{"    |none"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render:\n got  %#v\n want %#v", got, want)
	}

	// A nil primitive in the list is skipped.
	canvas2 := txrender.NewCanvas(4, 1)
	got2 := renderableDump(canvas2.Render([]txrender.Primitive{nil}, richstyle.NullStyle()))
	if !reflect.DeepEqual(got2, [][]string{{"    |none"}}) {
		t.Errorf("nil primitive render = %#v", got2)
	}
}

func TestCanvasRenderSpans(t *testing.T) {
	red := testColor(t, "red")
	blue := testColor(t, "blue")

	// Two overlapping spans on the same line: the later span wins.
	canvas := txrender.NewCanvas(6, 1)
	got := renderableDump(canvas.Render([]txrender.Primitive{
		txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 4, red),
		txrender.NewHorizontalLine(txgeom.Offset{X: 2, Y: 0}, 4, blue),
	}, richstyle.NullStyle()))
	want := [][]string{{"╶─|#ff0000", "──|#0000ff", "─╴|#0000ff"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("two spans:\n got  %#v\n want %#v", got, want)
	}

	// A 1x1 rectangle produces a crossing at its single cell.
	canvas = txrender.NewCanvas(3, 3)
	got = renderableDump(canvas.Render([]txrender.Primitive{txrender.NewRectangle(txgeom.Offset{X: 1, Y: 1}, 1, 1, red)}, richstyle.NullStyle()))
	want = [][]string{
		{"   |none"},
		{" |#000000", "┼|#ff0000", " |#000000"},
		{"   |none"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("1x1:\n got  %#v\n want %#v", got, want)
	}

	// A 4x1 double rectangle.
	canvas = txrender.NewCanvas(4, 1)
	got = renderableDump(canvas.Render([]txrender.Primitive{txrender.NewRectangle(txgeom.Offset{X: 0, Y: 0}, 4, 1, red, txrender.CanvasLineDouble)}, richstyle.NullStyle()))
	want = [][]string{{"╠|#ff0000", "══|#ff0000", "╣|#ff0000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("height 1:\n got  %#v\n want %#v", got, want)
	}

	// A horizontal line of length 1 and length 0.
	canvas = txrender.NewCanvas(4, 1)
	got = renderableDump(canvas.Render([]txrender.Primitive{txrender.NewHorizontalLine(txgeom.Offset{X: 1, Y: 0}, 1, red)}, richstyle.NullStyle()))
	want = [][]string{{" |#000000", "─|#ff0000", "  |#000000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("len 1:\n got  %#v\n want %#v", got, want)
	}
	canvas = txrender.NewCanvas(4, 1)
	got = renderableDump(canvas.Render([]txrender.Primitive{txrender.NewHorizontalLine(txgeom.Offset{X: 1, Y: 0}, 0, red)}, richstyle.NullStyle()))
	want = [][]string{{" |#000000", "   |#000000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("len 0:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasPrimitiveDefaultsAndStructLiterals(t *testing.T) {
	red := testColor(t, "red")

	horizontal := txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 3, red)
	if horizontal.LineType != txrender.CanvasLineThin {
		t.Errorf("default line type = %q, want thin", horizontal.LineType)
	}
	vertical := txrender.NewVerticalLine(txgeom.Offset{X: 0, Y: 0}, 3, red, txrender.CanvasLineHeavy)
	if vertical.LineType != txrender.CanvasLineHeavy {
		t.Errorf("line type = %q, want heavy", vertical.LineType)
	}
	rectangle := txrender.NewRectangle(txgeom.Offset{X: 0, Y: 0}, 3, 3, red, txrender.CanvasLineDouble)
	if rectangle.LineType != txrender.CanvasLineDouble || rectangle.Width != 3 || rectangle.Height != 3 {
		t.Errorf("unexpected rectangle: %+v", rectangle)
	}

	// Zero-valued LineType is treated as thin. A lone horizontal line has
	// half-line end caps rather than corners.
	canvas := txrender.NewCanvas(4, 1)
	got := renderableDump(canvas.Render([]txrender.Primitive{
		txrender.HorizontalLine{Origin: txgeom.Offset{X: 0, Y: 0}, Length: 4, Color: red},
	}, richstyle.NullStyle()))
	want := [][]string{{"╶──╴|#ff0000"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("zero line type:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasPrimitivesImplementPrimitive(t *testing.T) {
	red := testColor(t, "red")
	// Render directly through the Primitive interface.
	var primitive txrender.Primitive = txrender.NewRectangle(txgeom.Offset{X: 0, Y: 0}, 3, 2, red)
	canvas := txrender.NewCanvas(3, 2)
	primitive.Render(canvas)
	renderable := canvas.Render(nil, richstyle.NullStyle())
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
	baseStyle := richstyle.NewStyle(richstyle.WithColor("#00ff00"), richstyle.WithItalic(true))
	canvas := txrender.NewCanvas(3, 1)
	got := renderableDump(canvas.Render([]txrender.Primitive{
		txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 3, red),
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
		if got := txrender.CanvasPySlice(test.text, test.start, test.end); got != test.want {
			t.Errorf("canvasPySlice(%q, %d, %d) = %q, want %q", test.text, test.start, test.end, got, test.want)
		}
	}
}

func TestCanvasRenderCachesLines(t *testing.T) {
	// Rendering resolves box characters into the canvas lines, as Python's
	// Canvas.render mutates self.lines in place.
	red := testColor(t, "red")
	canvas := txrender.NewCanvas(3, 1)
	canvas.Render([]txrender.Primitive{txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 3, red)}, richstyle.NullStyle())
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
		canvas := txrender.NewCanvas(2, 1)
		canvas.Box[0][0] = txrender.Quad{9, 9, 9, 9}
		canvas.Render(nil, richstyle.NullStyle())
	})
	t.Run("offset out of range", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("expected panic for out of range offset")
			}
		}()
		canvas := txrender.NewCanvas(2, 1)
		canvas.Box[0][5] = txrender.Quad{0, 0, 0, 0}
		canvas.Render(nil, richstyle.NullStyle())
	})
}

func TestCanvasPySliceNegativeClamp(t *testing.T) {
	if got := txrender.CanvasPySlice("abcde", 0, -10); got != "" {
		t.Errorf("canvasPySlice(0, -10) = %q, want empty", got)
	}
	if got := txrender.CanvasPySlice("abcde", -10, -10); got != "" {
		t.Errorf("canvasPySlice(-10, -10) = %q, want empty", got)
	}
	if got := txrender.CanvasPySlice("abcde", -10, 2); got != "ab" {
		t.Errorf("canvasPySlice(-10, 2) = %q, want ab", got)
	}
}

func TestCanvasRenderANSIColors(t *testing.T) {
	red := testColor(t, "ansi_red")
	canvas := txrender.NewCanvas(3, 1)
	got := renderableDump(canvas.Render([]txrender.Primitive{
		txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 3, red),
	}, richstyle.NullStyle()))
	if want := [][]string{{"╶─╴|color(1)"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ansi red:\n got  %#v\n want %#v", got, want)
	}

	// Default colors (foreground and background).
	defaultColor := testColor(t, "ansi_default")
	canvas = txrender.NewCanvas(3, 1)
	got = renderableDump(canvas.Render([]txrender.Primitive{
		txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 3, defaultColor),
	}, richstyle.NewStyle(richstyle.WithBgcolor("default"))))
	if want := [][]string{{"╶─╴|default on default"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ansi default:\n got  %#v\n want %#v", got, want)
	}
}

func TestCanvasRenderDegenerateSizes(t *testing.T) {
	red := testColor(t, "red")

	// Zero width: rows exist but no cells; a span still produces an empty
	// styled segment.
	canvas := txrender.NewCanvas(0, 1)
	got := renderableDump(canvas.Render([]txrender.Primitive{
		txrender.NewHorizontalLine(txgeom.Offset{X: 0, Y: 0}, 3, red),
	}, richstyle.NullStyle()))
	if want := [][]string{{"|#ff0000"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("0x1 horizontal:\n got  %#v\n want %#v", got, want)
	}
	canvas = txrender.NewCanvas(0, 1)
	got = renderableDump(canvas.Render([]txrender.Primitive{
		txrender.NewVerticalLine(txgeom.Offset{X: 0, Y: 0}, 3, red),
	}, richstyle.NullStyle()))
	if want := [][]string{{"|none"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("0x1 vertical:\n got  %#v\n want %#v", got, want)
	}

	// Zero height: no rows at all.
	for _, canvas := range []*txrender.Canvas{txrender.NewCanvas(1, 0), txrender.NewCanvas(0, 0)} {
		got := renderableDump(canvas.Render([]txrender.Primitive{
			txrender.NewRectangle(txgeom.Offset{X: 0, Y: 0}, 2, 2, red),
		}, richstyle.NullStyle()))
		if len(got) != 0 {
			t.Errorf("zero-height canvas render = %#v, want empty", got)
		}
	}
}

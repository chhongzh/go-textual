package textual

// renderables_test.go tests the textual.renderables port and box drawing
// helpers. Most rendering tests compare against the Python textual
// implementation (ref/textual/src) used as a live oracle.

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"testing"
	"unicode/utf8"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txcolor "github.com/chhongzh/go-textualize/color"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txrender "github.com/chhongzh/go-textualize/render"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// renderablesTestConsole returns a truecolor console matching the Python
// test helper (width 100, color_system="truecolor", force_terminal).
func renderablesTestConsole() *richconsole.Console {
	return richconsole.NewConsole(
		richconsole.WithWidth(100),
		richconsole.WithColorSystem("truecolor"),
		richconsole.WithForceTerminal(true),
	)
}

// renderablesRender renders a renderable to a string of ANSI output, mirroring
// the Python tests' render() helper: console.print(renderable, end="").
func renderablesRender(renderable any, opts ...richcore.PrintOption) string {
	console := renderablesTestConsole()
	allOpts := make([]richcore.PrintOption, 0, len(opts)+1)
	allOpts = append(allOpts, richcore.WithPrintEnd(""))
	allOpts = append(allOpts, opts...)
	return console.Capture(func() {
		console.PrintWith([]any{renderable}, allOpts...)
	})
}

// renderablesOracleRenderHelper is the Python render() helper shared by the
// oracle scripts below.
const renderablesOracleRenderHelper = `
import io
from rich.console import Console

def render(renderable, height=None, width=None):
    console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
    kwargs = {"end": ""}
    if height is not None:
        kwargs["height"] = height
    if width is not None:
        kwargs["width"] = width
    with console.capture() as capture:
        console.print(renderable, **kwargs)
    return capture.get()
`

// ---------------------------------------------------------------------------
// BlendColors
// ---------------------------------------------------------------------------

const renderablesBlendOracleScript = `
import json, sys
from rich.color import Color
from textual.renderables._blend_colors import blend_colors

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def parse(spec):
    if spec.get("default"):
        return Color.parse("default")
    return Color.from_rgb(*spec["rgb"])

out = []
for case in data["cases"]:
    result = blend_colors(parse(case["c1"]), parse(case["c2"]), case["ratio"])
    out.append(None if result.triplet is None else list(result.triplet))
print(json.dumps(out))
`

func TestBlendColorsOracle(t *testing.T) {
	cases := []map[string]any{
		{"c1": map[string]any{"rgb": []int{0, 0, 0}}, "c2": map[string]any{"rgb": []int{255, 0, 0}}, "ratio": 0.5},
		{"c1": map[string]any{"rgb": []int{0, 255, 0}}, "c2": map[string]any{"rgb": []int{255, 0, 0}}, "ratio": 0.5},
		{"c1": map[string]any{"rgb": []int{10, 20, 30}}, "c2": map[string]any{"rgb": []int{200, 100, 50}}, "ratio": 0.0},
		{"c1": map[string]any{"rgb": []int{10, 20, 30}}, "c2": map[string]any{"rgb": []int{200, 100, 50}}, "ratio": 1.0},
		{"c1": map[string]any{"rgb": []int{10, 20, 30}}, "c2": map[string]any{"rgb": []int{200, 100, 50}}, "ratio": 0.25},
		{"c1": map[string]any{"rgb": []int{10, 20, 30}}, "c2": map[string]any{"rgb": []int{200, 100, 50}}, "ratio": 0.75},
		{"c1": map[string]any{"rgb": []int{1, 2, 3}}, "c2": map[string]any{"rgb": []int{4, 5, 6}}, "ratio": 0.333},
		{"c1": map[string]any{"default": true}, "c2": map[string]any{"rgb": []int{100, 150, 200}}, "ratio": 0.5},
		{"c1": map[string]any{"rgb": []int{100, 150, 200}}, "c2": map[string]any{"default": true}, "ratio": 0.5},
		{"c1": map[string]any{"default": true}, "c2": map[string]any{"default": true}, "ratio": 0.5},
	}
	want := oracleCall[[]*[3]int](t, renderablesBlendOracleScript, map[string]any{"cases": cases})

	toRich := func(spec map[string]any) richcolor.Color {
		if d, _ := spec["default"].(bool); d {
			return richcolor.DefaultColor()
		}
		rgb := spec["rgb"].([]int)
		return richcolor.ColorFromRGB(float64(rgb[0]), float64(rgb[1]), float64(rgb[2]))
	}
	for index, c := range cases {
		ratio := c["ratio"].(float64)
		got := txcolor.BlendColors(toRich(c["c1"].(map[string]any)), toRich(c["c2"].(map[string]any)), ratio)
		if want[index] == nil {
			if got.HasTriplet {
				t.Errorf("case %d: got triplet %v, want no triplet", index, got.Triplet)
			}
			continue
		}
		if !got.HasTriplet {
			t.Errorf("case %d: got no triplet, want %v", index, *want[index])
			continue
		}
		gotTriplet := [3]int{int(got.Triplet.Red), int(got.Triplet.Green), int(got.Triplet.Blue)}
		if gotTriplet != *want[index] {
			t.Errorf("case %d: got %v, want %v", index, gotTriplet, *want[index])
		}
	}
}

// ---------------------------------------------------------------------------
// Box drawing
// ---------------------------------------------------------------------------

const boxDrawingOracleScript = `
import json, sys
from textual._box_drawing import BOX_CHARACTERS, combine_quads

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = {
    "chars": [[list(q), BOX_CHARACTERS[tuple(q)]] for q in data["quads"]],
    "combined": [list(combine_quads(tuple(a), tuple(b))) for a, b in data["pairs"]],
}
print(json.dumps(out))
`

func TestBoxDrawingOracle(t *testing.T) {
	quads := make([][4]int, 0, 256)
	for top := 0; top < 4; top++ {
		for right := 0; right < 4; right++ {
			for bottom := 0; bottom < 4; bottom++ {
				for left := 0; left < 4; left++ {
					quads = append(quads, [4]int{top, right, bottom, left})
				}
			}
		}
	}
	pairs := [][2][4]int{
		{{0, 0, 0, 0}, {0, 0, 0, 0}},
		{{0, 0, 0, 1}, {0, 0, 0, 0}},
		{{0, 0, 0, 1}, {0, 0, 0, 1}},
		{{0, 0, 0, 2}, {0, 0, 0, 1}},
		{{0, 0, 0, 2}, {1, 2, 3, 0}},
		{{0, 1, 0, 2}, {1, 0, 3, 0}},
		{{2, 2, 2, 2}, {3, 1, 0, 2}},
		{{3, 3, 3, 3}, {0, 0, 0, 0}},
	}

	result := oracleCall[struct {
		Chars    [][]any  `json:"chars"`
		Combined [][4]int `json:"combined"`
	}](t, boxDrawingOracleScript, map[string]any{"quads": quads, "pairs": pairs})

	if len(result.Chars) != 256 {
		t.Fatalf("oracle returned %d chars, want 256", len(result.Chars))
	}
	for _, entry := range result.Chars {
		q := entry[0].([]any)
		quad := txrender.Quad{int(q[0].(float64)), int(q[1].(float64)), int(q[2].(float64)), int(q[3].(float64))}
		wantChar := entry[1].(string)
		gotChar, ok := txrender.BoxCharacters[quad]
		if !ok {
			t.Errorf("BoxCharacters missing quad %v (want %q)", quad, wantChar)
			continue
		}
		if gotChar != wantChar {
			t.Errorf("BoxCharacters[%v] = %q, want %q", quad, gotChar, wantChar)
		}
	}

	for index, pair := range pairs {
		got := txrender.CombineQuads(txrender.Quad(pair[0]), txrender.Quad(pair[1]))
		want := result.Combined[index]
		if got != txrender.Quad(want) {
			t.Errorf("CombineQuads(%v, %v) = %v, want %v", pair[0], pair[1], got, want)
		}
	}
}

func TestBoxDrawingTables(t *testing.T) {
	if len(txrender.BoxCharacters) != 256 {
		t.Errorf("len(BoxCharacters) = %d, want 256", len(txrender.BoxCharacters))
	}
	if got := txrender.BoxCharacters[txrender.Quad{0, 0, 0, 0}]; got != " " {
		t.Errorf("BoxCharacters[0,0,0,0] = %q", got)
	}
	if got := txrender.BoxCharacters[txrender.Quad{1, 1, 1, 1}]; got != "┼" {
		t.Errorf("BoxCharacters[1,1,1,1] = %q", got)
	}
	if got := txrender.CombineQuads(txrender.Quad{0, 1, 0, 0}, txrender.Quad{0, 0, 0, 1}); got != (txrender.Quad{0, 1, 0, 1}) {
		t.Errorf("CombineQuads = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Bar
// ---------------------------------------------------------------------------

const barOracleScript = renderablesOracleRenderHelper + `
import json, sys
from textual.renderables.bar import Bar
from textual.color import Color, Gradient

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = []
for case in data["cases"]:
    kwargs = {}
    if "highlight_range" in case:
        kwargs["highlight_range"] = tuple(case["highlight_range"])
    if "highlight_style" in case:
        kwargs["highlight_style"] = case["highlight_style"]
    if "background_style" in case:
        kwargs["background_style"] = case["background_style"]
    if "width" in case:
        kwargs["width"] = case["width"]
    if "gradient" in case:
        kwargs["gradient"] = Gradient(*[(stop["position"], Color.parse(stop["color"])) for stop in case["gradient"]])
    out.append(render(Bar(**kwargs)))
print(json.dumps(out))
`

type barOracleStop struct {
	Position float64 `json:"position"`
	Color    string  `json:"color"`
}

type barOracleCase struct {
	HighlightRange  *[2]float64     `json:"highlight_range,omitempty"`
	HighlightStyle  string          `json:"highlight_style,omitempty"`
	BackgroundStyle string          `json:"background_style,omitempty"`
	Width           *int            `json:"width,omitempty"`
	Gradient        []barOracleStop `json:"gradient,omitempty"`
}

func renderablesIntPtr(value int) *int { return &value }

func renderablesFloatRange(start, end float64) *[2]float64 { return &[2]float64{start, end} }

func barFromOracleCase(t *testing.T, c barOracleCase) *Bar {
	t.Helper()
	opts := make([]BarOption, 0)
	if c.HighlightRange != nil {
		opts = append(opts, WithBarHighlightRange(c.HighlightRange[0], c.HighlightRange[1]))
	}
	if c.HighlightStyle != "" {
		opts = append(opts, WithBarHighlightStyle(c.HighlightStyle))
	}
	if c.BackgroundStyle != "" {
		opts = append(opts, WithBarBackgroundStyle(c.BackgroundStyle))
	}
	if c.Width != nil {
		opts = append(opts, WithBarWidth(*c.Width))
	}
	if len(c.Gradient) > 0 {
		stops := make([]txcolor.GradientStop, len(c.Gradient))
		for i, stop := range c.Gradient {
			color, err := txcolor.ParseColor(stop.Color)
			if err != nil {
				t.Fatalf("parse gradient color: %v", err)
			}
			stops[i] = txcolor.GradientStop{Position: stop.Position, Color: color}
		}
		gradient, err := txcolor.NewGradient(stops)
		if err != nil {
			t.Fatalf("NewGradient: %v", err)
		}
		opts = append(opts, WithBarGradient(gradient))
	}
	return NewBar(opts...)
}

func TestBarOracle(t *testing.T) {
	cases := []barOracleCase{
		{Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(0, 2.5), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(0.5, 2), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(2, 4), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(2.5, 4), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(2, 4.5), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(-1, 3), Width: renderablesIntPtr(8)},
		{HighlightRange: renderablesFloatRange(0, 0), Width: renderablesIntPtr(5)},
		{HighlightRange: renderablesFloatRange(5, 2), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(0, 10), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(0.25, 2.25), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(0.75, 2.75), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(1, 3), Width: renderablesIntPtr(8), HighlightStyle: "red", BackgroundStyle: "blue"},
		{HighlightRange: renderablesFloatRange(1, 3), Width: renderablesIntPtr(8), BackgroundStyle: "default"},
		{HighlightRange: renderablesFloatRange(0, 6), Width: renderablesIntPtr(6), Gradient: []barOracleStop{{0, "#ff0000"}, {1, "#00ff00"}}},
		{HighlightRange: renderablesFloatRange(0, 1), Width: renderablesIntPtr(1), Gradient: []barOracleStop{{0, "#ff0000"}, {1, "#00ff00"}}},
		{HighlightRange: renderablesFloatRange(0, 50)},
		{},
		{HighlightRange: renderablesFloatRange(0.5, 4.5), Width: renderablesIntPtr(6)},
		{HighlightRange: renderablesFloatRange(2, 4), Width: renderablesIntPtr(6), HighlightStyle: "bold white on red", BackgroundStyle: "on green"},
		{HighlightRange: renderablesFloatRange(1, 5), Width: renderablesIntPtr(6), Gradient: []barOracleStop{{0, "#881177"}, {0.5, "#eedd00"}, {1, "#3366bb"}}},
	}
	want := oracleCall[[]string](t, barOracleScript, map[string]any{"cases": cases})
	if len(want) != len(cases) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(cases))
	}
	for index, c := range cases {
		bar := barFromOracleCase(t, c)
		got := renderablesRender(bar)
		if got != want[index] {
			t.Errorf("case %d (%+v):\n  Go: %q\n  Py: %q", index, c, got, want[index])
		}
	}
}

func TestBarClickableRangesMeta(t *testing.T) {
	bar := NewBar(
		WithBarWidth(6),
		WithBarHighlightRange(0, 2),
		WithBarClickableRange("one", 0, 2),
		WithBarClickableRange("two", 3, 5),
	)
	console := richconsole.NewConsole(richconsole.WithWidth(6), richconsole.WithColorSystem("truecolor"))
	options := console.Options()
	segments := console.Render(bar, &options)

	type segmentInfo struct {
		text string
		meta map[string]any
	}
	got := make([]segmentInfo, 0, len(segments))
	for _, segment := range segments {
		var meta map[string]any
		if segment.Style != nil && segment.Style.Meta != nil {
			meta = segment.Style.Meta
		}
		got = append(got, segmentInfo{segment.Text, meta})
	}
	want := []segmentInfo{
		{"━━", map[string]any{"@click": "range_clicked('one')"}},
		{"╺", nil},
		{"━━", map[string]any{"@click": "range_clicked('two')"}},
		{"━", nil},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %#v, want %#v", got, want)
	}
}

func TestBarDefaults(t *testing.T) {
	bar := NewBar()
	if bar.HighlightRange != [2]float64{0, 0} {
		t.Errorf("HighlightRange = %v", bar.HighlightRange)
	}
	if bar.HighlightStyle != "magenta" || bar.BackgroundStyle != "grey37" {
		t.Errorf("styles = %v, %v", bar.HighlightStyle, bar.BackgroundStyle)
	}
	if bar.Width != nil || bar.Gradient != nil || len(bar.ClickableRanges) != 0 {
		t.Errorf("unexpected defaults: %+v", bar)
	}
}

// ---------------------------------------------------------------------------
// Digits
// ---------------------------------------------------------------------------

const digitsOracleScript = renderablesOracleRenderHelper + `
import json, sys
from textual.renderables.digits import Digits

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = []
widths = []
for case in data["cases"]:
    out.append(render(Digits(case["text"], case.get("style", ""))))
    widths.append(Digits.get_width(case["text"]))
print(json.dumps({"renders": out, "widths": widths}))
`

func TestDigitsOracle(t *testing.T) {
	cases := []map[string]any{
		{"text": "123"},
		{"text": "0"},
		{"text": "0123456789"},
		{"text": "123", "style": "bold"},
		{"text": "12", "style": "bold red"},
		{"text": "12", "style": "red"},
		{"text": "12", "style": "on blue"},
		{"text": "12", "style": "italic underline"},
		{"text": "1.2a"},
		{"text": "+-^x:"},
		{"text": "ABCDEF"},
		{"text": "$£€()"},
		{"text": ""},
		{"text": "9.5", "style": "bold"},
		{"text": "a1b2", "style": "bold"},
		{"text": "  "},
		{"text": "1234567890+-^x:ABCDEF$£€().", "style": "bold"},
	}
	result := oracleCall[struct {
		Renders []string `json:"renders"`
		Widths  []int    `json:"widths"`
	}](t, digitsOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		text := c["text"].(string)
		style, _ := c["style"].(string)
		digits := NewDigits(text, style)
		got := renderablesRender(digits)
		if got != result.Renders[index] {
			t.Errorf("case %d (%q, %q):\n  Go: %q\n  Py: %q", index, text, style, got, result.Renders[index])
		}
		if gotWidth := DigitsGetWidth(text); gotWidth != result.Widths[index] {
			t.Errorf("DigitsGetWidth(%q) = %d, want %d", text, gotWidth, result.Widths[index])
		}
		if gotWidth := digits.GetWidth(); gotWidth != result.Widths[index] {
			t.Errorf("Digits.GetWidth(%q) = %d, want %d", text, gotWidth, result.Widths[index])
		}
	}
}

func TestDigitsTables(t *testing.T) {
	if got := utf8.RuneCountInString(DigitsCharacters); got != 27 {
		t.Errorf("rune count of DigitsCharacters = %d, want 27", got)
	}
	if len(Digits3x3) != 81 {
		t.Errorf("len(Digits3x3) = %d, want 81", len(Digits3x3))
	}
	if len(Digits3x3Bold) != 81 {
		t.Errorf("len(Digits3x3Bold) = %d, want 81", len(Digits3x3Bold))
	}
}

func TestDigitsMeasure(t *testing.T) {
	console := renderablesTestConsole()
	options := console.Options()
	digits := NewDigits("12a")
	got := digits.Measure(console, options)
	want := richcore.Measurement{Minimum: 7, Maximum: 7}
	if got != want {
		t.Errorf("Measure = %v, want %v", got, want)
	}
}

// ---------------------------------------------------------------------------
// Sparkline
// ---------------------------------------------------------------------------

const sparklineOracleScript = renderablesOracleRenderHelper + `
import json, statistics, sys
from rich.console import Console
from rich.color import Color
from rich.measure import Measurement
from textual.renderables.sparkline import Sparkline

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

FUNCS = {
    "max": max,
    "min": min,
    "last": lambda values: values[-1],
    "median": statistics.median,
    "mean": statistics.mean,
}

def build(case):
    kwargs = {"width": case["width"]}
    if case.get("height") is not None:
        kwargs["height"] = case["height"]
    if case.get("min_color"):
        kwargs["min_color"] = Color.parse(case["min_color"])
    if case.get("max_color"):
        kwargs["max_color"] = Color.parse(case["max_color"])
    if case.get("summary"):
        kwargs["summary_function"] = FUNCS[case["summary"]]
    return Sparkline(case["data"], **kwargs)

out = {"renders": [], "measures": []}
measure_console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
for case in data["cases"]:
    sparkline = build(case)
    out["renders"].append(render(sparkline))
    measure = sparkline.__rich_measure__(measure_console, measure_console.options)
    got = Measurement.get(measure_console, measure_console.options, sparkline)
    out["measures"].append([measure.minimum, measure.maximum, got.minimum, got.maximum])
print(json.dumps(out))
`

type sparklineOracleCase struct {
	Data     []float64 `json:"data"`
	Width    *int      `json:"width"`
	Height   *int      `json:"height,omitempty"`
	MinColor string    `json:"min_color,omitempty"`
	MaxColor string    `json:"max_color,omitempty"`
	Summary  string    `json:"summary,omitempty"`
}

func sparklineTestSummary(name string) func([]float64) float64 {
	switch name {
	case "", "max":
		return func(values []float64) float64 {
			maximum := values[0]
			for _, value := range values[1:] {
				if value > maximum {
					maximum = value
				}
			}
			return maximum
		}
	case "min":
		return func(values []float64) float64 {
			minimum := values[0]
			for _, value := range values[1:] {
				if value < minimum {
					minimum = value
				}
			}
			return minimum
		}
	case "last":
		return func(values []float64) float64 { return values[len(values)-1] }
	case "median":
		return func(values []float64) float64 {
			sorted := append([]float64(nil), values...)
			sort.Float64s(sorted)
			n := len(sorted)
			if n%2 == 1 {
				return sorted[n/2]
			}
			return (sorted[n/2-1] + sorted[n/2]) / 2
		}
	case "mean":
		return func(values []float64) float64 {
			total := 0.0
			for _, value := range values {
				total += value
			}
			return total / float64(len(values))
		}
	}
	panic("unknown summary " + name)
}

func sparklineFromOracleCase(t *testing.T, c sparklineOracleCase) *Sparkline[float64] {
	t.Helper()
	opts := make([]SparklineOption[float64], 0)
	if c.Height != nil {
		opts = append(opts, WithSparklineHeight[float64](*c.Height))
	}
	if c.MinColor != "" {
		color, err := richcolor.ParseColor(c.MinColor)
		if err != nil {
			t.Fatalf("parse min color: %v", err)
		}
		opts = append(opts, WithSparklineMinColor[float64](color))
	}
	if c.MaxColor != "" {
		color, err := richcolor.ParseColor(c.MaxColor)
		if err != nil {
			t.Fatalf("parse max color: %v", err)
		}
		opts = append(opts, WithSparklineMaxColor[float64](color))
	}
	if c.Summary != "" {
		opts = append(opts, WithSparklineSummaryFunction[float64](sparklineTestSummary(c.Summary)))
	}
	width := 0
	if c.Width != nil {
		width = *c.Width
	}
	return NewSparkline(c.Data, width, opts...)
}

func TestSparklineOracle(t *testing.T) {
	cases := []sparklineOracleCase{
		{Data: []float64{}, Width: renderablesIntPtr(4)},
		{Data: []float64{2.5}, Width: renderablesIntPtr(4)},
		{Data: []float64{2, 4}, Width: renderablesIntPtr(2)},
		{Data: []float64{2, 4}, Width: renderablesIntPtr(4)},
		{Data: []float64{2, 4}, Width: renderablesIntPtr(3)},
		{Data: []float64{2, 2, 4, 4, 6, 6}, Width: renderablesIntPtr(3)},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3)},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Height: renderablesIntPtr(2)},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Height: renderablesIntPtr(3)},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Height: renderablesIntPtr(0)},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Summary: "min"},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Summary: "last"},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Summary: "median"},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), Summary: "mean"},
		{Data: []float64{10, 2, 30, 60, 45, 20, 7, 8, 9, 10, 50, 13, 10, 6, 5, 4, 3, 7, 20}, Width: renderablesIntPtr(12), Summary: "max"},
		{Data: []float64{10, 2, 30, 60, 45, 20, 7, 8, 9, 10, 50, 13, 10, 6, 5, 4, 3, 7, 20}, Width: renderablesIntPtr(12), Height: renderablesIntPtr(4), Summary: "median"},
		{Data: []float64{10, 2, 30, 60, 45, 20, 7, 8, 9, 10, 50, 13, 10, 6, 5, 4, 3, 7, 20}, Width: renderablesIntPtr(12), Summary: "mean"},
		{Data: []float64{10, 2, 30, 60, 45, 20, 7, 8, 9, 10, 50, 13, 10, 6, 5, 4, 3, 7, 20}, Width: renderablesIntPtr(12), Summary: "last"},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(3), MinColor: "#0000ff", MaxColor: "#ffff00"},
		{Data: []float64{1, 2, 3}},
		{Data: []float64{5, 5, 5}, Width: renderablesIntPtr(3)},
		{Data: []float64{0, 100}, Width: renderablesIntPtr(5), Height: renderablesIntPtr(3)},
		{Data: []float64{-10, 0, 10}, Width: renderablesIntPtr(4), Height: renderablesIntPtr(2)},
		{Data: []float64{1, 2, 3, 4, 5}, Width: renderablesIntPtr(1)},
		{Data: []float64{1, 2, 3}, Width: renderablesIntPtr(20)},
	}
	result := oracleCall[struct {
		Renders  []string `json:"renders"`
		Measures [][]int  `json:"measures"`
	}](t, sparklineOracleScript, map[string]any{"cases": cases})

	console := renderablesTestConsole()
	options := console.Options()
	for index, c := range cases {
		sparkline := sparklineFromOracleCase(t, c)
		got := renderablesRender(sparkline)
		if got != result.Renders[index] {
			t.Errorf("case %d (%+v):\n  Go: %q\n  Py: %q", index, c, got, result.Renders[index])
		}
		measure := sparkline.Measure(console, options)
		gotGet := richcore.Measurement{}.Get(console, options, sparkline)
		gotMeasure := []int{measure.Minimum, measure.Maximum, gotGet.Minimum, gotGet.Maximum}
		if !reflect.DeepEqual(gotMeasure, result.Measures[index]) {
			t.Errorf("case %d measure: got %v, want %v", index, gotMeasure, result.Measures[index])
		}
	}
}

func TestSparklineBuckets(t *testing.T) {
	data := []int{1, 2, 3, 4}
	buckets := sparklineBuckets(data, 2)
	want := [][]int{{1, 2}, {3, 4}}
	if !reflect.DeepEqual(buckets, want) {
		t.Errorf("buckets = %v, want %v", buckets, want)
	}
	// Empty partitions are omitted.
	buckets = sparklineBuckets([]int{1, 2}, 4)
	want = [][]int{{1}, {2}}
	if !reflect.DeepEqual(buckets, want) {
		t.Errorf("buckets = %v, want %v", buckets, want)
	}
	if got := sparklineBuckets(data, 0); len(got) != 0 {
		t.Errorf("buckets with 0 = %v", got)
	}
}

func TestSparklineIntType(t *testing.T) {
	sparkline := NewSparkline([]int{1, 2, 3}, 3)
	if got := renderablesRender(sparkline); got != "\x1b[38;2;0;255;0m▁\x1b[0m\x1b[38;2;127;127;0m▄\x1b[0m\x1b[38;2;255;0;0m█\x1b[0m" {
		t.Errorf("int sparkline = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Gradient
// ---------------------------------------------------------------------------

const gradientOracleScript = renderablesOracleRenderHelper + `
import json, sys
from textual.color import Color, Gradient
from textual.renderables.gradient import VerticalGradient, LinearGradient

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = []
for case in data["cases"]:
    height = case.get("height")
    width = case.get("width")
    if case["kind"] == "vertical":
        renderable = VerticalGradient(case["color1"], case["color2"])
    else:
        stops = [(stop["position"], Color.parse(stop["color"])) for stop in case["stops"]]
        renderable = LinearGradient(case["angle"], stops)
    out.append(render(renderable, height=height, width=width))
print(json.dumps(out))
`

func TestGradientOracle(t *testing.T) {
	type stop struct {
		Position float64 `json:"position"`
		Color    string  `json:"color"`
	}
	cases := []map[string]any{
		{"kind": "vertical", "color1": "#ff0000", "color2": "#0000ff", "height": 3, "width": 20},
		{"kind": "vertical", "color1": "#000000", "color2": "#ffffff", "height": 5, "width": 10},
		{"kind": "vertical", "color1": "#ff0000", "color2": "#0000ff", "height": 1, "width": 10},
		{"kind": "vertical", "color1": "#ff0000", "color2": "#0000ff", "height": 0, "width": 10},
		{"kind": "vertical", "color1": "red", "color2": "blue", "height": 4, "width": 10},
		{"kind": "linear", "angle": 0.0, "stops": []stop{{0, "#ff0000"}, {1, "#0000ff"}}, "height": 3, "width": 20},
		{"kind": "linear", "angle": 25.0, "stops": []stop{{0, "#881177"}, {1, "#663399"}}, "height": 4, "width": 20},
		{"kind": "linear", "angle": 45.0, "stops": []stop{{0, "#ff0000"}, {0.5, "#00ff00"}, {1, "#0000ff"}}, "height": 4, "width": 20},
		{"kind": "linear", "angle": 90.0, "stops": []stop{{0, "#ff0000"}, {1, "#0000ff"}}, "height": 4, "width": 20},
		{"kind": "linear", "angle": 270.0, "stops": []stop{{0, "#ff0000"}, {1, "#0000ff"}}, "height": 3, "width": 10},
		{"kind": "linear", "angle": 180.0, "stops": []stop{{0, "#ff0000"}, {1, "#0000ff"}}, "height": 3, "width": 10},
		{"kind": "linear", "angle": -30.0, "stops": []stop{{0, "#881177"}, {0.1, "#aa3355"}, {0.5, "#eedd00"}, {1, "#3366bb"}}, "height": 3, "width": 15},
		{"kind": "linear", "angle": 25.0, "stops": []stop{{0, "#ff0000"}, {1, "#00ff00"}}, "height": 1, "width": 10},
		{"kind": "linear", "angle": 25.0, "stops": []stop{{0, "#ff0000"}, {1, "#00ff00"}}, "height": 2, "width": 10},
	}
	want := oracleCall[[]string](t, gradientOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		height := c["height"].(int)
		width := c["width"].(int)
		var renderable any
		if c["kind"] == "vertical" {
			gradient, err := NewVerticalGradient(c["color1"].(string), c["color2"].(string))
			if err != nil {
				t.Fatalf("NewVerticalGradient: %v", err)
			}
			renderable = gradient
		} else {
			rawStops := c["stops"].([]stop)
			stops := make([]txcolor.GradientStop, len(rawStops))
			for i, rawStop := range rawStops {
				color, err := txcolor.ParseColor(rawStop.Color)
				if err != nil {
					t.Fatalf("parse stop: %v", err)
				}
				stops[i] = txcolor.GradientStop{Position: rawStop.Position, Color: color}
			}
			gradient, err := NewLinearGradient(c["angle"].(float64), stops)
			if err != nil {
				t.Fatalf("NewLinearGradient: %v", err)
			}
			renderable = gradient
		}
		got := renderablesRender(renderable, richcore.WithPrintHeight(height), richcore.WithPrintWidth(width))
		if got != want[index] {
			t.Errorf("case %d (%v):\n  Go: %q\n  Py: %q", index, c["kind"], got, want[index])
		}
	}
}

func TestNewVerticalGradientErrors(t *testing.T) {
	if _, err := NewVerticalGradient("not-a-color", "#000000"); err == nil {
		t.Errorf("expected error for invalid color")
	}
}

func TestNewLinearGradientErrors(t *testing.T) {
	if _, err := NewLinearGradient(0, []txcolor.GradientStop{{Position: 0, Color: txcolor.Black}}); err == nil {
		t.Errorf("expected error for too few stops")
	}
	if _, err := NewLinearGradient(0, []txcolor.GradientStop{{Position: 0.5, Color: txcolor.Black}, {Position: 1, Color: txcolor.White}}); err == nil {
		t.Errorf("expected error for first stop not 0")
	}
}

// ---------------------------------------------------------------------------
// Styled
// ---------------------------------------------------------------------------

const styledOracleScript = renderablesOracleRenderHelper + `
import json, sys
from rich.console import Console
from rich.measure import Measurement
from rich.text import Text
from textual.renderables.styled import Styled

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = {"renders": [], "measures": []}
measure_console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
for case in data["cases"]:
    text = Text(case["text"], style=case.get("style", ""), end=case.get("end", "\n"))
    styled = Styled(text, case["pre"], case["post"])
    out["renders"].append(render(styled))
    m = Measurement.get(measure_console, measure_console.options, styled)
    out["measures"].append([m.minimum, m.maximum])
print(json.dumps(out))
`

func TestStyledOracle(t *testing.T) {
	cases := []map[string]any{
		{"text": "hello", "pre": "red", "post": "bold"},
		{"text": "hello", "pre": "", "post": ""},
		{"text": "hello", "pre": "on blue", "post": "italic"},
		{"text": "hello", "style": "italic", "pre": "red", "post": "bold"},
		{"text": "hello", "style": "bold", "pre": "on red", "post": "underline"},
		{"text": "hello world", "pre": "red", "post": "", "end": ""},
		{"text": "", "pre": "red", "post": "bold"},
	}
	result := oracleCall[struct {
		Renders  []string `json:"renders"`
		Measures [][]int  `json:"measures"`
	}](t, styledOracleScript, map[string]any{"cases": cases})

	console := renderablesTestConsole()
	options := console.Options()
	for index, c := range cases {
		textStyle, _ := c["style"].(string)
		end, ok := c["end"].(string)
		if !ok {
			end = "\n"
		}
		text := richcore.NewText(c["text"].(string), richcore.WithTextStyle(textStyle), richcore.WithTextEnd(end))
		styled := NewStyled(text, c["pre"], c["post"])
		got := renderablesRender(styled)
		if got != result.Renders[index] {
			t.Errorf("case %d (%v):\n  Go: %q\n  Py: %q", index, c, got, result.Renders[index])
		}
		measure := styled.Measure(console, options)
		gotMeasure := []int{measure.Minimum, measure.Maximum}
		if !reflect.DeepEqual(gotMeasure, result.Measures[index]) {
			t.Errorf("case %d measure: got %v, want %v", index, gotMeasure, result.Measures[index])
		}
	}
}

// ---------------------------------------------------------------------------
// TextOpacity
// ---------------------------------------------------------------------------

const textOpacityOracleScript = renderablesOracleRenderHelper + `
import json, sys
from rich.console import Console
from rich.text import Text
from textual.renderables.text_opacity import TextOpacity

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = []
for case in data["cases"]:
    text = Text(case["text"], style=case.get("style", ""), end="")
    out.append(render(TextOpacity(text, opacity=case["opacity"])))
print(json.dumps(out))
`

func TestTextOpacityOracle(t *testing.T) {
	cases := []map[string]any{
		{"text": "Hello, world!", "style": "#ff0000 on #00ff00", "opacity": 0.5},
		{"text": "Hello, world!", "style": "#ff0000 on #00ff00", "opacity": 0.0},
		{"text": "Hello, world!", "style": "#ff0000 on #00ff00", "opacity": 1.0},
		{"text": "Hello, world!", "opacity": 0.2},
		{"text": "Hello, world!", "style": "#ff0000", "opacity": 0.5},
		{"text": "Hello, world!", "style": "on #ff0000", "opacity": 0.5},
		{"text": "Hello, world!", "style": "red on blue", "opacity": 0.5},
		{"text": "Hello, world!", "style": "bright_red on bright_blue", "opacity": 0.25},
		{"text": "Hello, world!", "style": "bold #ff0000 on #00ff00", "opacity": 0.75},
		{"text": "Hello, world!", "style": "dim red on #00ff00", "opacity": 0.5},
		{"text": "Hello, world!", "style": "red", "opacity": 0.0},
		{"text": "Hello, world!", "style": "on red", "opacity": 0.0},
		{"text": "Hello, world!", "style": "on #000000", "opacity": 0.0},
		{"text": "Hello, world!", "style": "on default", "opacity": 0.5},
		{"text": "Hello, world!", "style": "on default", "opacity": 0.5},
		{"text": "Hello, world!", "style": "dim", "opacity": 0.5},
		{"text": "Hello, world!", "style": "dim on #112233", "opacity": 0.5},
	}
	want := oracleCall[[]string](t, textOpacityOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		textStyle, _ := c["style"].(string)
		text := richcore.NewText(c["text"].(string), richcore.WithTextStyle(textStyle), richcore.WithTextEnd(""))
		opacity := c["opacity"].(float64)
		got := renderablesRender(NewTextOpacity(text, opacity))
		if got != want[index] {
			t.Errorf("case %d (%v):\n  Go: %q\n  Py: %q", index, c, got, want[index])
		}
	}
}

const textOpacityNativeOracleScript = `
import io, json, sys
from rich.console import Console
from rich.segment import Segments
from rich.text import Text
from textual._ansi_theme import DEFAULT_TERMINAL_THEME
from textual.renderables.text_opacity import TextOpacity

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = []
for case in data["cases"]:
    console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
    text = Text(case["text"], style=case.get("style", ""), end="")
    segments = list(console.render(text, console.options))
    processed = list(TextOpacity.process_segments(segments, case["opacity"], DEFAULT_TERMINAL_THEME, native_ansi=True))
    with console.capture() as capture:
        console.print(Segments(processed), end="")
    out.append(capture.get())
print(json.dumps(out))
`

func TestTextOpacityNativeANSI(t *testing.T) {
	cases := []map[string]any{
		{"text": "Hello", "style": "red on blue", "opacity": 0.5},
		{"text": "Hello", "style": "red on default", "opacity": 0.4},
		{"text": "Hello", "style": "red on default", "opacity": 0.75},
		{"text": "Hello", "style": "red", "opacity": 0.4},
		{"text": "Hello", "style": "on blue", "opacity": 0.5},
		{"text": "Hello", "opacity": 0.5},
		{"text": "Hello", "style": "red on blue", "opacity": 0.0},
		{"text": "Hello", "style": "red on blue", "opacity": 1.0},
		{"text": "Hello", "style": "bold red on default", "opacity": 0.5},
		{"text": "Hello", "style": "red on default", "opacity": 0.5},
		{"text": "Hello", "style": "bright_red on bright_blue", "opacity": 0.3},
	}
	want := oracleCall[[]string](t, textOpacityNativeOracleScript, map[string]any{"cases": cases})

	console := renderablesTestConsole()
	options := console.Options()
	for index, c := range cases {
		textStyle, _ := c["style"].(string)
		text := richcore.NewText(c["text"].(string), richcore.WithTextStyle(textStyle), richcore.WithTextEnd(""))
		segments := console.Render(text, &options)
		processed := TextOpacityProcessSegments(segments, c["opacity"].(float64), txansi.DefaultTerminalTheme, true)
		got := console.Capture(func() {
			console.PrintWith([]any{richcore.NewSegments(processed)}, richcore.WithPrintEnd(""))
		})
		if got != want[index] {
			t.Errorf("case %d (%v):\n  Go: %q\n  Py: %q", index, c, got, want[index])
		}
	}
}

func TestTextOpacityProcessSegmentsDirect(t *testing.T) {
	segments := []richcore.Segment{{Text: "abc"}}
	got := TextOpacityProcessSegments(segments, 1, txansi.DefaultTerminalTheme)
	if !reflect.DeepEqual(got, segments) {
		t.Errorf("opacity 1 should return segments unchanged: %v", got)
	}
	opacity := NewTextOpacity("x")
	if opacity.Opacity != 1 {
		t.Errorf("default opacity = %v, want 1", opacity.Opacity)
	}
}

// ---------------------------------------------------------------------------
// Tint
// ---------------------------------------------------------------------------

const tintOracleScript = `
import io, json, sys
from rich.console import Console
from rich.segment import Segments
from rich.text import Text
from rich.terminal_theme import DIMMED_MONOKAI
from textual._ansi_theme import DEFAULT_TERMINAL_THEME
from textual.color import Color
from textual.renderables.tint import Tint

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = []
for case in data["cases"]:
    console = Console(width=80, file=io.StringIO(), force_terminal=True, color_system="truecolor")
    renderable = Text.from_markup(case["markup"])
    segments = list(console.render(renderable))
    color = Color(*case["color"])
    theme = DIMMED_MONOKAI if case.get("theme") == "dimmed" else DEFAULT_TERMINAL_THEME
    background = Color.parse(case.get("background", "transparent"))
    processed = list(Tint.process_segments(segments, color, theme, background=background))
    console.print(Segments(processed))
    out.append(console.file.getvalue())
print(json.dumps(out))
`

func tintDimmedMonokaiTheme() *richcolor.TerminalTheme {
	normal := []richcolor.ColorTriplet{
		{Red: 58, Green: 61, Blue: 67},
		{Red: 190, Green: 63, Blue: 72},
		{Red: 135, Green: 154, Blue: 59},
		{Red: 197, Green: 166, Blue: 53},
		{Red: 79, Green: 118, Blue: 161},
		{Red: 133, Green: 92, Blue: 141},
		{Red: 87, Green: 143, Blue: 164},
		{Red: 185, Green: 188, Blue: 186},
	}
	bright := []richcolor.ColorTriplet{
		{Red: 136, Green: 137, Blue: 135},
		{Red: 251, Green: 0, Blue: 31},
		{Red: 15, Green: 114, Blue: 47},
		{Red: 196, Green: 112, Blue: 51},
		{Red: 24, Green: 109, Blue: 227},
		{Red: 251, Green: 0, Blue: 103},
		{Red: 46, Green: 112, Blue: 109},
		{Red: 253, Green: 255, Blue: 185},
	}
	return richcolor.NewTerminalTheme(
		richcolor.ColorTriplet{Red: 25, Green: 25, Blue: 25},
		richcolor.ColorTriplet{Red: 185, Green: 188, Blue: 186},
		normal,
		bright,
	)
}

func TestTintOracle(t *testing.T) {
	cases := []map[string]any{
		{"markup": "[#aabbcc on #112233]foo", "color": []any{0, 100, 0, 0.5}},
		{"markup": "[red on yellow]foo", "color": []any{0, 100, 0, 0.5}, "theme": "dimmed"},
		{"markup": "[bold red]foo", "color": []any{255, 0, 0, 0.5}},
		{"markup": "[dim red]foo", "color": []any{0, 0, 255, 0.25}},
		{"markup": "[dim red]foo", "color": []any{0, 0, 255, 0.25}, "background": "#112233"},
		{"markup": "[#ff0000]foo", "color": []any{0, 255, 0, 1.0}},
		{"markup": "[#ff0000]foo", "color": []any{0, 255, 0, 0.0}},
		{"markup": "[on #112233]foo", "color": []any{0, 100, 0, 0.5}},
		{"markup": "[#aabbcc on #112233]foo", "color": []any{0, 100, 0, 0.5}, "background": "#445566"},
		{"markup": "[italic underline #ffffff on #000000]foo", "color": []any{10, 20, 30, 0.75}},
	}
	want := oracleCall[[]string](t, tintOracleScript, map[string]any{"cases": cases})

	console := richconsole.NewConsole(richconsole.WithWidth(80), richconsole.WithColorSystem("truecolor"), richconsole.WithForceTerminal(true))
	options := console.Options()
	for index, c := range cases {
		text, err := richcore.TextFromMarkup(c["markup"].(string))
		if err != nil {
			t.Fatalf("TextFromMarkup: %v", err)
		}
		segments := console.Render(text, &options)
		colorValues := c["color"].([]any)
		color := txcolor.NewColorAlpha(
			colorValues[0].(int), colorValues[1].(int), colorValues[2].(int), colorValues[3].(float64),
		)
		theme := txansi.DefaultTerminalTheme
		if c["theme"] == "dimmed" {
			theme = tintDimmedMonokaiTheme()
		}
		background := txcolor.Transparent
		if bg, ok := c["background"].(string); ok {
			parsed, err := txcolor.ParseColor(bg)
			if err != nil {
				t.Fatalf("parse background: %v", err)
			}
			background = parsed
		}
		processed := TintProcessSegments(segments, color, theme, background)
		got := console.Capture(func() {
			console.Print(richcore.NewSegments(processed))
		})
		if got != want[index] {
			t.Errorf("case %d (%v):\n  Go: %q\n  Py: %q", index, c["markup"], got, want[index])
		}
	}
}

// ---------------------------------------------------------------------------
// BackgroundScreen
// ---------------------------------------------------------------------------

const backgroundScreenOracleScript = `
import json, sys
from rich.color import Color as RichColor
from rich.segment import Segment
from rich.style import Style
from textual.color import Color
from textual.renderables.background_screen import BackgroundScreen

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def color_spec(spec):
    if spec is None:
        return None
    if "rgb" in spec:
        return RichColor.from_rgb(*spec["rgb"])
    return RichColor.parse(spec["parse"])

def style_spec(spec):
    if spec is None:
        return None
    return Style(
        color=color_spec(spec.get("color")),
        bgcolor=color_spec(spec.get("bgcolor")),
        bold=spec.get("bold"),
        link=spec.get("link"),
        meta=spec.get("meta"),
    )

def describe(segment):
    style = segment.style
    if style is None:
        return {"text": segment.text, "control": segment.control is not None, "style": None}
    fg = None if style.color is None else list(style.color.triplet) if style.color.triplet else None
    bg = None if style.bgcolor is None else list(style.bgcolor.triplet) if style.bgcolor.triplet else None
    return {
        "text": segment.text,
        "control": segment.control is not None,
        "style": {
            "color": fg,
            "bgcolor": bg,
            "bold": bool(style.bold) if style.bold is not None else None,
            "link": style.link,
            "meta": dict(style.meta) if style.meta else None,
        },
    }

out = []
for case in data["cases"]:
    segments = [Segment(s["text"], style_spec(s.get("style")), s.get("control")) for s in case["segments"]]
    color = Color(*case["color"])
    result = list(BackgroundScreen.process_segments(segments, color))
    out.append([describe(segment) for segment in result])
print(json.dumps(out))
`

func TestBackgroundScreenOracle(t *testing.T) {
	meta := map[string]any{"@click": "handler"}
	link := "https://example.com"
	cases := []map[string]any{
		{
			"segments": []map[string]any{
				{"text": "foo", "style": map[string]any{"color": map[string]any{"rgb": []int{255, 0, 0}}, "bgcolor": map[string]any{"rgb": []int{0, 0, 255}}, "bold": true, "link": link, "meta": meta}},
				{"text": "bar"},
			},
			"color": []any{0, 100, 0, 0.5},
		},
		{
			"segments": []map[string]any{
				{"text": "foo", "style": map[string]any{"color": map[string]any{"parse": "red"}, "bgcolor": map[string]any{"parse": "blue"}}},
				{"text": "bar", "style": map[string]any{"color": map[string]any{"rgb": []int{10, 20, 30}}, "link": link}},
			},
			"color": []any{255, 0, 0, 0.5},
		},
		{
			"segments": []map[string]any{
				{"text": "foo", "style": map[string]any{"color": map[string]any{"rgb": []int{255, 0, 0}}, "link": link, "meta": meta}},
			},
			"color": []any{0, 0, 0, 0.0},
		},
		{
			"segments": []map[string]any{
				{"text": "\n", "control": []any{}},
				{"text": "foo", "style": map[string]any{"color": map[string]any{"rgb": []int{255, 0, 0}}}},
			},
			"color": []any{0, 0, 0, 0.0},
		},
		{
			"segments": []map[string]any{
				{"text": "foo", "style": map[string]any{"bgcolor": map[string]any{"rgb": []int{0, 0, 255}}}},
			},
			"color": []any{255, 255, 0, 0.25},
		},
		{
			"segments": []map[string]any{
				{"text": "plain"},
				{"text": "ctl", "control": []any{}},
			},
			"color": []any{0, 0, 0, 0.0},
		},
		{
			"segments": []map[string]any{
				{"text": "plain"},
				{"text": "ctl", "control": []any{}},
			},
			"color": []any{0, 100, 0, 0.5},
		},
		{
			"segments": []map[string]any{
				{"text": "plain"},
				{"text": "ctl", "control": []any{"x"}},
			},
			"color": []any{0, 0, 0, 0.0},
		},
		{
			"segments": []map[string]any{
				{"text": "plain"},
				{"text": "ctl", "control": []any{"x"}},
			},
			"color": []any{0, 100, 0, 0.5},
		},
	}
	want := oracleCall[[]json.RawMessage](t, backgroundScreenOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		rawSegments := c["segments"].([]map[string]any)
		segments := make([]richcore.Segment, 0, len(rawSegments))
		for _, raw := range rawSegments {
			var style *richstyle.Style
			if rawStyle, ok := raw["style"].(map[string]any); ok {
				s := richstyle.Style{}
				if colorSpec, ok := rawStyle["color"].(map[string]any); ok {
					s.Color = backgroundScreenOracleColor(t, colorSpec)
				}
				if bgSpec, ok := rawStyle["bgcolor"].(map[string]any); ok {
					s.Bgcolor = backgroundScreenOracleColor(t, bgSpec)
				}
				if boldValue, ok := rawStyle["bold"].(bool); ok {
					s.Bold = &boldValue
				}
				if linkValue, ok := rawStyle["link"].(string); ok {
					s.Link = &linkValue
				}
				if metaValue, ok := rawStyle["meta"].(map[string]any); ok {
					s.Meta = metaValue
				}
				style = &s
			}
			segment := richcore.Segment{Text: raw["text"].(string), Style: style}
			if controlValue, ok := raw["control"]; ok {
				if list, isList := controlValue.([]any); isList && len(list) > 0 {
					segment.Control = make([]richcore.ControlCode, len(list))
				} else {
					segment.Control = []richcore.ControlCode{}
				}
			}
			segments = append(segments, segment)
		}
		colorValues := c["color"].([]any)
		color := txcolor.NewColorAlpha(colorValues[0].(int), colorValues[1].(int), colorValues[2].(int), colorValues[3].(float64))
		got := BackgroundScreenProcessSegments(segments, color)
		gotJSON, err := json.Marshal(backgroundScreenDescribeSegments(got))
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if !renderablesJSONEqual(gotJSON, want[index]) {
			t.Errorf("case %d:\n  Go: %s\n  Py: %s", index, gotJSON, want[index])
		}
	}
}

func backgroundScreenOracleColor(t *testing.T, spec map[string]any) *richcolor.Color {
	t.Helper()
	if rgb, ok := spec["rgb"].([]int); ok {
		color := richcolor.ColorFromRGB(float64(rgb[0]), float64(rgb[1]), float64(rgb[2]))
		return &color
	}
	if parsed, ok := spec["parse"].(string); ok {
		color, err := richcolor.ParseColor(parsed)
		if err != nil {
			t.Fatalf("parse color: %v", err)
		}
		return &color
	}
	t.Fatalf("unknown color spec %v", spec)
	return nil
}

func backgroundScreenDescribeSegments(segments []richcore.Segment) []map[string]any {
	result := make([]map[string]any, 0, len(segments))
	for _, segment := range segments {
		entry := map[string]any{"text": segment.Text, "control": segment.Control != nil}
		if segment.Style == nil {
			entry["style"] = nil
		} else {
			style := map[string]any{}
			if segment.Style.Color != nil && segment.Style.Color.HasTriplet {
				style["color"] = []int{int(segment.Style.Color.Triplet.Red), int(segment.Style.Color.Triplet.Green), int(segment.Style.Color.Triplet.Blue)}
			} else {
				style["color"] = nil
			}
			if segment.Style.Bgcolor != nil && segment.Style.Bgcolor.HasTriplet {
				style["bgcolor"] = []int{int(segment.Style.Bgcolor.Triplet.Red), int(segment.Style.Bgcolor.Triplet.Green), int(segment.Style.Bgcolor.Triplet.Blue)}
			} else {
				style["bgcolor"] = nil
			}
			if segment.Style.Bold != nil {
				style["bold"] = *segment.Style.Bold
			} else {
				style["bold"] = nil
			}
			if segment.Style.Link != nil {
				style["link"] = *segment.Style.Link
			} else {
				style["link"] = nil
			}
			if len(segment.Style.Meta) > 0 {
				style["meta"] = segment.Style.Meta
			} else {
				style["meta"] = nil
			}
			entry["style"] = style
		}
		result = append(result, entry)
	}
	return result
}

func renderablesJSONEqual(a, b []byte) bool {
	var left, right any
	if err := json.Unmarshal(a, &left); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &right); err != nil {
		return false
	}
	return reflect.DeepEqual(left, right)
}

// ---------------------------------------------------------------------------
// Blank
// ---------------------------------------------------------------------------

func TestBlank(t *testing.T) {
	blank, err := NewBlank("#112233")
	if err != nil {
		t.Fatalf("NewBlank: %v", err)
	}
	if got := blank.GetOptimalWidth(nil, 42); got != 42 {
		t.Errorf("GetOptimalWidth = %d, want 42", got)
	}
	if got := blank.GetHeight(nil, 42); got != 1 {
		t.Errorf("GetHeight = %d, want 1", got)
	}
	if got := blank.GetMinimalWidth(nil); got != 1 {
		t.Errorf("GetMinimalWidth = %d, want 1", got)
	}
	if blank.Visualize() != blank {
		t.Errorf("Visualize should return the blank itself")
	}

	strips := blank.RenderStrips(5, nil, NullStyle, RenderOptions{})
	if len(strips) != 1 {
		t.Fatalf("RenderStrips nil height returned %d strips, want 1", len(strips))
	}
	if got := strips[0].CellLength(); got != 5 {
		t.Errorf("strip cell length = %d, want 5", got)
	}
	if got := strips[0].Render(renderablesTestConsole()); got != "\x1b[48;2;17;34;51m     \x1b[0m" {
		t.Errorf("blank strip = %q", got)
	}

	height := 3
	strips = blank.RenderStrips(4, &height, NullStyle, RenderOptions{})
	if len(strips) != 3 {
		t.Errorf("RenderStrips height 3 returned %d strips, want 3", len(strips))
	}
	height = 0
	if got := blank.RenderStrips(4, &height, NullStyle, RenderOptions{}); len(got) != 0 {
		t.Errorf("RenderStrips height 0 returned %d strips, want 0", len(got))
	}

	transparent, err := NewBlank()
	if err != nil {
		t.Fatalf("NewBlank(): %v", err)
	}
	if transparent.RichStyle().Bgcolor == nil {
		t.Errorf("transparent blank should have a background color")
	}
	if _, err := NewBlank("not-a-color"); err == nil {
		t.Errorf("expected error for invalid color")
	}
}

// ---------------------------------------------------------------------------
// Misc
// ---------------------------------------------------------------------------

func TestRenderablesAll(t *testing.T) {
	want := []string{"bar", "blank", "digits", "gradient", "sparkline"}
	if !reflect.DeepEqual(RenderablesAll, want) {
		t.Errorf("RenderablesAll = %v, want %v", RenderablesAll, want)
	}
}

func TestRenderablesRepeat(t *testing.T) {
	if got := renderablesRepeat("ab", 3); got != "ababab" {
		t.Errorf("repeat = %q", got)
	}
	if got := renderablesRepeat("ab", 0); got != "" {
		t.Errorf("repeat 0 = %q", got)
	}
	if got := renderablesRepeat("ab", -2); got != "" {
		t.Errorf("repeat negative = %q", got)
	}
}

func TestRenderablesPyRound(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{0.5, 0}, {1.5, 2}, {2.5, 2}, {3.5, 4}, {0.25, 0}, {4.5, 4}, {5.5, 6}, {2.0, 2},
	}
	for _, c := range cases {
		if got := renderablesPyRound(c.in); got != c.want {
			t.Errorf("renderablesPyRound(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestRenderablesOptionsHeight(t *testing.T) {
	options := richgeometry.ConsoleOptions{MaxHeight: 10}
	if got := renderablesOptionsHeight(options); got != 10 {
		t.Errorf("height = %d, want 10", got)
	}
	height := 3
	options.Height = &height
	if got := renderablesOptionsHeight(options); got != 3 {
		t.Errorf("height = %d, want 3", got)
	}
	zero := 0
	options.Height = &zero
	if got := renderablesOptionsHeight(options); got != 10 {
		t.Errorf("zero height = %d, want 10", got)
	}
}

func TestRenderablesRichColorRoundTrip(t *testing.T) {
	color := txcolor.NewColor(10, 20, 30)
	back := renderablesColorFromRich(renderablesRichColor(color))
	if back.R != 10 || back.G != 20 || back.B != 30 || back.A != 1 {
		t.Errorf("round trip = %+v", back)
	}
	ansi := txcolor.NewANSIColor(5)
	back = renderablesColorFromRich(renderablesRichColor(ansi))
	if !back.ANSI.Set || back.ANSI.Index != 5 {
		t.Errorf("ansi round trip = %+v", back)
	}
	if got := renderablesColorFromRich(nil); got != txcolor.Transparent {
		t.Errorf("nil rich color = %+v, want transparent", got)
	}
}

// ---------------------------------------------------------------------------
// Additional coverage tests
// ---------------------------------------------------------------------------

type renderablesFakeAppMethod struct {
	theme *richcolor.TerminalTheme
}

func (a renderablesFakeAppMethod) ANSITheme() *richcolor.TerminalTheme { return a.theme }

type renderablesFakeAppValue struct {
	theme richcolor.TerminalTheme
}

func (a renderablesFakeAppValue) ANSITheme() richcolor.TerminalTheme { return a.theme }

type renderablesFakeAppGetter struct {
	theme *richcolor.TerminalTheme
}

func (a renderablesFakeAppGetter) GetANSITheme() *richcolor.TerminalTheme { return a.theme }

type renderablesFakeAppField struct {
	ANSITheme *richcolor.TerminalTheme
}

func TestTextOpacityThemeFromContext(t *testing.T) {
	custom := tintDimmedMonokaiTheme()
	ctx := context.Background()
	if got := renderablesTextOpacityThemeFromContext(ctx); got != txansi.DefaultTerminalTheme {
		t.Errorf("no active app theme = %p, want default", got)
	}
	if got := renderablesTextOpacityTheme(); got != txansi.DefaultTerminalTheme {
		t.Errorf("default theme = %p, want default", got)
	}

	cases := []struct {
		name string
		app  any
		want *richcolor.TerminalTheme
	}{
		{"method pointer", renderablesFakeAppMethod{theme: custom}, custom},
		{"method nil", renderablesFakeAppMethod{theme: nil}, txansi.DefaultTerminalTheme},
		{"method value", renderablesFakeAppValue{theme: *custom}, custom},
		{"getter", renderablesFakeAppGetter{theme: custom}, custom},
		{"field", &renderablesFakeAppField{ANSITheme: custom}, custom},
		{"field nil", &renderablesFakeAppField{ANSITheme: nil}, txansi.DefaultTerminalTheme},
		{"no theme", struct{}{}, txansi.DefaultTerminalTheme},
		{"nil app", nil, txansi.DefaultTerminalTheme},
	}
	for _, c := range cases {
		appCtx := txappctx.WithActiveApp(context.Background(), c.app)
		got := renderablesTextOpacityThemeFromContext(appCtx)
		if !reflect.DeepEqual(*got, *c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, *got, *c.want)
		}
	}
}

func TestTextOpacityMethodProcessSegments(t *testing.T) {
	opacity := NewTextOpacity("x", 0.5)
	segments := []richcore.Segment{{Text: "abc"}}
	got := opacity.ProcessSegments(segments, 1, txansi.DefaultTerminalTheme)
	if !reflect.DeepEqual(got, segments) {
		t.Errorf("ProcessSegments = %v, want %v", got, segments)
	}
}

func TestTextOpacityNilStyleSegments(t *testing.T) {
	segments := []richcore.Segment{{Text: "abc"}}
	// A nil style passes through the non-native filter unchanged.
	got := TextOpacityProcessSegments(segments, 0.5, nil)
	if len(got) != 1 || got[0].Text != "abc" {
		t.Errorf("nil style segments = %v", got)
	}
	// Opacity 0 with a nil style yields spaces with a null style.
	got = TextOpacityProcessSegments(segments, 0, nil)
	if len(got) != 1 || got[0].Text != "   " {
		t.Errorf("opacity 0 nil style = %v", got)
	}
}

func TestTextOpacityDefaultConsole(t *testing.T) {
	text := richcore.NewText("hi", richcore.WithTextStyle("#ff0000 on #00ff00"), richcore.WithTextEnd(""))
	got := NewTextOpacity(text, 0.5).Render(nil, richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(got) == 0 {
		t.Errorf("Render with nil console returned no segments")
	}
}

func TestBarGradientEdgeCases(t *testing.T) {
	gradient, err := txcolor.NewGradient([]txcolor.GradientStop{{Position: 0, Color: txcolor.NewColor(255, 0, 0)}, {Position: 1, Color: txcolor.NewColor(0, 255, 0)}})
	if err != nil {
		t.Fatalf("NewGradient: %v", err)
	}
	text := richcore.NewText("abc", richcore.WithTextEnd(""))
	barApplyGradient(text, gradient, 0)
	if text.Len() != 3 {
		t.Errorf("gradient with width 0 changed text")
	}
	barApplyGradient(text, gradient, 1)
	if len(text.Spans()) == 0 {
		t.Errorf("gradient with width 1 did not stylize text")
	}
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic for negative gradient width")
		}
	}()
	barApplyGradient(text, gradient, -1)
}

func TestBarClickableRangesOptionAndDirectMutation(t *testing.T) {
	bar := NewBar(WithBarClickableRanges(map[string][2]int{
		"zeta":  {4, 6},
		"alpha": {0, 2},
		"mid":   {2, 4},
	}))
	names := bar.clickableRangeNames()
	want := []string{"alpha", "mid", "zeta"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("clickableRangeNames = %v, want %v", names, want)
	}
	// Mutating the map directly adds unknown names in sorted order.
	bar.ClickableRanges["beta"] = [2]int{1, 3}
	names = bar.clickableRangeNames()
	want = []string{"alpha", "mid", "zeta", "beta"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("clickableRangeNames after mutation = %v, want %v", names, want)
	}
	// Removing a name from the map drops it.
	delete(bar.ClickableRanges, "mid")
	names = bar.clickableRangeNames()
	want = []string{"alpha", "zeta", "beta"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("clickableRangeNames after delete = %v, want %v", names, want)
	}
	if got := NewBar().clickableRangeNames(); len(got) != 0 {
		t.Errorf("empty clickableRangeNames = %v", got)
	}
}

func TestBarClickableRangeOnZeroValue(t *testing.T) {
	bar := &Bar{}
	WithBarClickableRange("one", 0, 2)(bar)
	if bar.ClickableRanges["one"] != [2]int{0, 2} {
		t.Errorf("ClickableRanges = %v", bar.ClickableRanges)
	}
	if got := bar.clickableRangeNames(); !reflect.DeepEqual(got, []string{"one"}) {
		t.Errorf("clickableRangeNames = %v", got)
	}
}

func TestBarClickableRangeDuplicateName(t *testing.T) {
	bar := NewBar(
		WithBarClickableRange("one", 0, 2),
		WithBarClickableRange("two", 2, 4),
		WithBarClickableRange("one", 4, 6),
	)
	if got := bar.clickableRangeNames(); !reflect.DeepEqual(got, []string{"one", "two"}) {
		t.Errorf("clickableRangeNames = %v", got)
	}
	if bar.ClickableRanges["one"] != [2]int{4, 6} {
		t.Errorf("one = %v, want [4 6]", bar.ClickableRanges["one"])
	}
}

func TestBarRenderWithNilConsole(t *testing.T) {
	bar := NewBar(WithBarWidth(4), WithBarHighlightRange(0, 2))
	segments := bar.Render(nil, richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(segments) == 0 {
		t.Errorf("Render with nil console returned no segments")
	}
}

func TestBarNegativeWidth(t *testing.T) {
	bar := NewBar(WithBarWidth(-3))
	if got := renderablesRender(bar); got != "" {
		t.Errorf("negative width render = %q, want empty", got)
	}
	bar = NewBar(WithBarWidth(-3), WithBarHighlightRange(0, 2))
	if got := renderablesRender(bar); got != "" {
		t.Errorf("negative width highlight render = %q, want empty", got)
	}
}

func TestDigitsAccessors(t *testing.T) {
	digits := NewDigits("42", "bold")
	if digits.Text() != "42" {
		t.Errorf("Text = %q", digits.Text())
	}
	if digits.Style() != "bold" {
		t.Errorf("Style = %v", digits.Style())
	}
	plain := NewDigits("1")
	if plain.Style() != nil {
		t.Errorf("default Style = %v, want nil", plain.Style())
	}
	got := plain.Render(nil, richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(got) != 6 {
		t.Errorf("Render with nil console returned %d segments, want 6", len(got))
	}
}

func TestSparklineEmptyAndSingleHeights(t *testing.T) {
	console := renderablesTestConsole()
	options := console.Options()

	empty := NewSparkline([]float64{}, 4, WithSparklineHeight[float64](3))
	got := empty.Render(console, options)
	if len(got) != 3 {
		t.Fatalf("empty sparkline height 3 returned %d segments, want 3", len(got))
	}
	if got[0].Text != "\n" || got[1].Text != "\n" || got[2].Text != "▁▁▁▁" {
		t.Errorf("empty sparkline segments = %v", got)
	}

	single := NewSparkline([]float64{2.5}, 4, WithSparklineHeight[float64](2))
	got = single.Render(console, options)
	if len(got) != 3 {
		t.Fatalf("single sparkline height 2 returned %d segments, want 3", len(got))
	}
	if got[0].Text != "████" || got[1].Text != "\n" || got[2].Text != "████" {
		t.Errorf("single sparkline segments = %v", got)
	}

	negativeHeight := NewSparkline([]float64{2.5}, 4, WithSparklineHeight[float64](-1))
	if got := negativeHeight.Render(console, options); len(got) != 0 {
		t.Errorf("negative height single sparkline = %v", got)
	}
	negativeEmpty := NewSparkline([]float64{}, 4, WithSparklineHeight[float64](-1))
	if got := negativeEmpty.Render(console, options); len(got) != 1 || got[0].Text != "▁▁▁▁" {
		t.Errorf("negative height empty sparkline = %v", got)
	}
}

func TestSparklineNilSummaryAndColors(t *testing.T) {
	// A nil summary function is a programming error; the default is set by
	// NewSparkline, and zero-value fields are covered by direct construction.
	sparkline := &Sparkline[int]{
		Data:            []int{1, 2},
		MinColor:        richstyle.StyleFromColor(richcolor.ColorFromRGB(0, 255, 0)),
		MaxColor:        richstyle.StyleFromColor(richcolor.ColorFromRGB(255, 0, 0)),
		SummaryFunction: sparklineMax[int],
	}
	console := renderablesTestConsole()
	got := sparkline.Render(console, console.Options())
	if len(got) == 0 {
		t.Errorf("direct sparkline render returned no segments")
	}
}

func TestNewVerticalGradientSecondColorError(t *testing.T) {
	if _, err := NewVerticalGradient("#000000", "not-a-color"); err == nil {
		t.Errorf("expected error for invalid second color")
	}
}

func TestLinearGradientZeroWidthPanics(t *testing.T) {
	gradient, err := NewLinearGradient(0, []txcolor.GradientStop{{Position: 0, Color: txcolor.Black}, {Position: 1, Color: txcolor.White}})
	if err != nil {
		t.Fatalf("NewLinearGradient: %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic for width 0")
		}
	}()
	gradient.Render(renderablesTestConsole(), richgeometry.ConsoleOptions{MaxWidth: 0, MaxHeight: 1})
}

func TestBlendColorsCacheAndNilTheme(t *testing.T) {
	filter := newRenderablesANSIToTruecolor(nil)
	if filter.theme != txansi.DefaultTerminalTheme {
		t.Errorf("nil theme should default to DefaultTerminalTheme")
	}
	bg := richcolor.ColorFromRGB(0, 0, 0)
	fg := richcolor.ColorFromRGB(255, 0, 0)
	first := renderablesBlendedStyle(bg, fg, 0.5)
	second := renderablesBlendedStyle(bg, fg, 0.5)
	if !first.Equal(second) {
		t.Errorf("cached style differs")
	}
}

func TestTintHelpers(t *testing.T) {
	tint := NewTint("renderable", txcolor.NewColorAlpha(0, 100, 0, 0.5))
	if tint.Renderable != "renderable" || tint.Color.A != 0.5 {
		t.Errorf("NewTint = %+v", tint)
	}
	segments := []richcore.Segment{
		{Text: "foo", Style: &richstyle.Style{Color: &richcolor.Color{HasTriplet: true, Triplet: richcolor.ColorTriplet{Red: 170, Green: 187, Blue: 204}}}},
		{Text: "\n"},
		{Text: "nil-style"},
		{Text: "ctl", Control: []richcore.ControlCode{{}}},
	}
	got := tint.ProcessSegments(segments, txansi.DefaultTerminalTheme)
	if len(got) != 4 {
		t.Fatalf("ProcessSegments returned %d segments, want 4", len(got))
	}
	if got[1].Style == nil || !got[1].Style.IsNull() {
		t.Errorf("null-style segment = %+v", got[1])
	}
	if got[2].Style == nil || !got[2].Style.IsNull() {
		t.Errorf("nil-style segment = %+v", got[2])
	}
	if !got[3].Equal(segments[3]) {
		t.Errorf("control segment changed: %+v", got[3])
	}
}

type renderablesFakeCompositorAny struct {
	renderable any
}

func (f renderablesFakeCompositorAny) Compositor() any { return f.renderable }

type renderablesFakeCompositorRenderable struct {
	renderable richcore.Renderable
}

func (f renderablesFakeCompositorRenderable) Compositor() richcore.Renderable { return f.renderable }

// renderablesLegacyText adapts a go-rich *Text (which implements the split
// core.Renderable protocol) to the same core.Renderable protocol taking the
// core.Console interface.
type renderablesLegacyText struct {
	text *richcore.Text
}

func (r renderablesLegacyText) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	return r.text.Render(console, options)
}

type renderablesFakeScreenField struct {
	Compositor any
}

func TestBackgroundScreenMethodsAndRender(t *testing.T) {
	color := txcolor.NewColorAlpha(0, 100, 0, 0.5)
	screen := &BackgroundScreen{Screen: nil, Color: color}
	got := screen.ProcessSegments([]richcore.Segment{{Text: "x", Style: &richstyle.Style{}}}, color)
	if len(got) != 1 {
		t.Errorf("ProcessSegments returned %d segments", len(got))
	}
	if NewBackgroundScreen(nil, color).Color != color {
		t.Errorf("NewBackgroundScreen did not set color")
	}

	text := richcore.NewText("hello", richcore.WithTextStyle("#ff0000 on #00ff00"), richcore.WithTextEnd(""))

	// Screen implements richcore.Renderable directly.
	direct := NewBackgroundScreen(text, color)
	segments := direct.Render(renderablesTestConsole(), richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(segments) == 0 {
		t.Errorf("direct Render returned no segments")
	}

	// Screen exposes Compositor() any.
	anyScreen := NewBackgroundScreen(renderablesFakeCompositorAny{renderable: text}, color)
	segments = anyScreen.Render(renderablesTestConsole(), richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(segments) == 0 {
		t.Errorf("Compositor() any Render returned no segments")
	}

	// Screen exposes Compositor() richcore.Renderable.
	renderableScreen := NewBackgroundScreen(renderablesFakeCompositorRenderable{renderable: renderablesLegacyText{text: text}}, color)
	segments = renderableScreen.Render(renderablesTestConsole(), richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(segments) == 0 {
		t.Errorf("Compositor() Renderable Render returned no segments")
	}

	// Screen exposes an exported Compositor field.
	fieldScreen := NewBackgroundScreen(&renderablesFakeScreenField{Compositor: text}, color)
	segments = fieldScreen.Render(renderablesTestConsole(), richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25})
	if len(segments) == 0 {
		t.Errorf("Compositor field Render returned no segments")
	}

	// No compositor yields no segments.
	empty := NewBackgroundScreen(nil, color)
	if got := empty.Render(renderablesTestConsole(), richgeometry.ConsoleOptions{MaxWidth: 80, MaxHeight: 25}); len(got) != 0 {
		t.Errorf("nil screen Render = %v", got)
	}
}

func TestBlankColorVariants(t *testing.T) {
	blank, err := NewBlank(txcolor.NewColor(1, 2, 3))
	if err != nil {
		t.Fatalf("NewBlank(Color): %v", err)
	}
	if blank.RichStyle().Bgcolor == nil || blank.RichStyle().Bgcolor.Triplet != (richcolor.ColorTriplet{Red: 1, Green: 2, Blue: 3}) {
		t.Errorf("blank bgcolor = %v", blank.RichStyle().Bgcolor)
	}
	pointer := txcolor.NewColor(4, 5, 6)
	blank, err = NewBlank(&pointer)
	if err != nil {
		t.Fatalf("NewBlank(*Color): %v", err)
	}
	if blank.RichStyle().Bgcolor == nil || blank.RichStyle().Bgcolor.Triplet != (richcolor.ColorTriplet{Red: 4, Green: 5, Blue: 6}) {
		t.Errorf("blank bgcolor = %v", blank.RichStyle().Bgcolor)
	}
	if blank, err = NewBlank(nil); err != nil || blank == nil {
		t.Errorf("NewBlank(nil) = %v, %v", blank, err)
	}
	var nilColor *txcolor.Color
	if blank, err = NewBlank(nilColor); err != nil || blank == nil {
		t.Errorf("NewBlank(nil *Color) = %v, %v", blank, err)
	}
	if _, err := NewBlank(42); err == nil {
		t.Errorf("expected error for unsupported color type")
	}
}

func TestCombineQuadsCacheReuseAndReset(t *testing.T) {
	// Repeat the same pair to exercise the cache hit path.
	want := txrender.Quad{1, 2, 3, 1}
	for i := 0; i < 3; i++ {
		if got := txrender.CombineQuads(txrender.Quad{1, 2, 3, 0}, txrender.Quad{0, 0, 0, 1}); got != want {
			t.Errorf("CombineQuads = %v, want %v", got, want)
		}
	}
	// Fill the cache beyond its limit to exercise the reset path.
	quads := make([]txrender.Quad, 0, 256)
	for a := 0; a < 4; a++ {
		for b := 0; b < 4; b++ {
			for c := 0; c < 4; c++ {
				for d := 0; d < 4; d++ {
					quads = append(quads, txrender.Quad{a, b, c, d})
				}
			}
		}
	}
	for round := 0; round < 5; round++ {
		for index := range quads {
			txrender.CombineQuads(quads[index], quads[(index+round)%len(quads)])
		}
	}
	if got := txrender.CombineQuads(txrender.Quad{0, 1, 0, 2}, txrender.Quad{1, 0, 3, 0}); got != (txrender.Quad{1, 1, 3, 2}) {
		t.Errorf("CombineQuads after reset = %v", got)
	}
}

package textual

// render_core_oracle_test.go contains Python oracle comparisons for the
// render-core layer: Content rendering, Strip operations, border/box drawing,
// markup parsing/rendering, style conversion, layout resolution and
// selection.
//
// The Python textual sources under ref/textual/src are the oracle. Each test
// ships inputs to a small Python script and compares the results with the Go
// implementation. Tests are skipped when Python or the textual sources are
// unavailable (see oracleRun in oracle_test.go).
//
// Border rendering itself is already covered by the live oracle tests in
// border_test.go (TestBorderTablesOracle, TestGetBoxOracle,
// TestRenderRowOracle, TestRenderBorderLabelOracle); this file adds the box
// drawing table/combine oracle and the remaining render-core areas.

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Layout resolve
// ---------------------------------------------------------------------------

const rcLayoutResolveScript = `
import json, sys
from types import SimpleNamespace
from textual._layout_resolve import layout_resolve

data = json.loads(sys.stdin.buffer.read().decode())
out = []
for case in data:
    edges = [
        SimpleNamespace(size=edge["size"], fraction=edge["fraction"], min_size=edge["min_size"])
        for edge in (case["edges"] or [])
    ]
    out.append(layout_resolve(case["total"], edges))
print(json.dumps(out))
`

type rcLayoutEdgeSpec struct {
	Size     *int `json:"size"`
	Fraction int  `json:"fraction"`
	MinSize  int  `json:"min_size"`
}

type rcLayoutCase struct {
	Total int                `json:"total"`
	Edges []rcLayoutEdgeSpec `json:"edges"`
}

func rcIntPtr(value int) *int { return &value }

func TestRenderCoreOracleLayoutResolve(t *testing.T) {
	fixed := func(size int) rcLayoutEdgeSpec {
		return rcLayoutEdgeSpec{Size: rcIntPtr(size), Fraction: 1, MinSize: 1}
	}
	fraction := func(value int) rcLayoutEdgeSpec {
		return rcLayoutEdgeSpec{Fraction: value, MinSize: 1}
	}
	minFraction := func(value, minSize int) rcLayoutEdgeSpec {
		return rcLayoutEdgeSpec{Fraction: value, MinSize: minSize}
	}

	// Deterministic combinations to exercise the constraint solver.
	totals := []int{0, 1, 5, 10, 30, 100}
	patterns := [][]rcLayoutEdgeSpec{
		{fraction(1), fraction(1)},
		{fraction(1), fraction(2), fraction(3)},
		{fixed(4), fraction(1), minFraction(1, 6)},
		{minFraction(2, 8), minFraction(1, 2), fraction(3)},
		{minFraction(1, 0), fixed(0), minFraction(3, 7), fraction(0)},
	}

	cases := make([]rcLayoutCase, 0, 33+len(patterns)*len(totals))
	cases = append(cases, []rcLayoutCase{
		{Total: 10, Edges: nil},
		{Total: 0, Edges: []rcLayoutEdgeSpec{fixed(10)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fixed(10)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fraction(1)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fraction(2)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{minFraction(1, 20)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{minFraction(1, 120)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fixed(10), fixed(20)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fixed(120), fraction(1)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fraction(1), fraction(1)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fraction(2), fraction(1)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fraction(3), fraction(1)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{fraction(3), minFraction(1, 30)}},
		{Total: 100, Edges: []rcLayoutEdgeSpec{minFraction(1, 30), fraction(3)}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{fixed(8), minFraction(0, 2), fixed(4)}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{fraction(1), fraction(1), fraction(1)}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{fixed(5), fraction(1), fraction(1)}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{fraction(2), fixed(3), fraction(1)}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{fraction(4), fraction(1), fraction(1), fraction(1)}},
		{Total: 2, Edges: []rcLayoutEdgeSpec{fraction(1), fraction(1), fraction(1)}},
		{Total: 2, Edges: []rcLayoutEdgeSpec{minFraction(1, 5), minFraction(1, 4), minFraction(1, 3)}},
		{Total: 18, Edges: []rcLayoutEdgeSpec{minFraction(1, 1), fixed(3), minFraction(1, 1), fixed(4), minFraction(1, 1), fixed(5), minFraction(1, 1)}},
		// Edge cases around zero sizes, zero fractions and zero min sizes.
		{Total: 10, Edges: []rcLayoutEdgeSpec{fixed(0), fraction(1)}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{{Size: nil, Fraction: 0, MinSize: 0}}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{{Size: nil, Fraction: 0, MinSize: 3}}},
		{Total: 10, Edges: []rcLayoutEdgeSpec{{Size: nil, Fraction: 1, MinSize: 0}, {Size: nil, Fraction: 1, MinSize: 0}}},
		{Total: 0, Edges: []rcLayoutEdgeSpec{{Size: nil, Fraction: 1, MinSize: 0}, {Size: nil, Fraction: 1, MinSize: 0}}},
		{Total: -5, Edges: []rcLayoutEdgeSpec{fraction(1), fraction(2)}},
		{Total: 1, Edges: []rcLayoutEdgeSpec{fraction(1), fraction(1)}},
		{Total: 3, Edges: []rcLayoutEdgeSpec{fraction(1), fraction(1), fraction(1), fraction(1), fraction(1)}},
		{Total: 7, Edges: []rcLayoutEdgeSpec{fixed(1), fraction(2), minFraction(1, 4), fraction(3)}},
		{Total: 50, Edges: []rcLayoutEdgeSpec{fixed(10), minFraction(2, 15), fraction(1)}},
		{Total: 30, Edges: []rcLayoutEdgeSpec{minFraction(1, 20), minFraction(1, 20)}},
	}...)

	for _, total := range totals {
		for _, edges := range patterns {
			cases = append(cases, rcLayoutCase{Total: total, Edges: edges})
		}
	}

	result := oracleCall[[][]int](t, rcLayoutResolveScript, cases)
	if len(result) != len(cases) {
		t.Fatalf("oracle returned %d results, want %d", len(result), len(cases))
	}
	for index, c := range cases {
		edges := make([]txcss.LayoutEdge, len(c.Edges))
		for edgeIndex, edge := range c.Edges {
			var size *int
			if edge.Size != nil {
				value := *edge.Size
				size = &value
			}
			edges[edgeIndex] = txcss.LayoutEdge{Size: size, Fraction: edge.Fraction, MinSize: edge.MinSize}
		}
		got := txcss.LayoutResolve(c.Total, edges)
		if len(got) == 0 && len(result[index]) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, result[index]) {
			t.Errorf("case %d (total=%d edges=%+v):\n  Go: %v\n  Py: %v", index, c.Total, c.Edges, got, result[index])
		}
	}
}

// ---------------------------------------------------------------------------
// Selection
// ---------------------------------------------------------------------------

const rcSelectionScript = `
import json, sys
from textual.geometry import Offset
from textual.selection import Selection

data = json.loads(sys.stdin.buffer.read().decode())

def make_offset(value):
    return None if value is None else Offset(value[0], value[1])

def offset_pair(offset):
    return None if offset is None else [offset.x, offset.y]

out = []
for case in data:
    selection = Selection(make_offset(case.get("start")), make_offset(case.get("end")))
    try:
        extracted = selection.extract(case["text"])
        extract_error = None
    except Exception as error:
        extracted = ""
        extract_error = type(error).__name__
    entry = {"extract": extracted, "extract_error": extract_error, "spans": []}
    for y in range(-1, case.get("max_y", 6)):
        span = selection.get_span(y)
        entry["spans"].append(None if span is None else [span[0], span[1]])
    if case.get("offsets") is not None:
        a, b = case["offsets"]
        ordered = Selection.from_offsets(Offset(*a), Offset(*b))
        entry["from_offsets"] = [offset_pair(ordered.start), offset_pair(ordered.end)]
    out.append(entry)
print(json.dumps(out))
`

type rcSelectionCase struct {
	Text    string     `json:"text"`
	Start   *[2]int    `json:"start"`
	End     *[2]int    `json:"end"`
	MaxY    int        `json:"max_y,omitempty"`
	Offsets *[2][2]int `json:"offsets,omitempty"`
}

type rcSelectionResult struct {
	Extract      string  `json:"extract"`
	ExtractError string  `json:"extract_error"`
	Spans        [][]int `json:"spans"`
	FromOffsets  [][]int `json:"from_offsets"`
}

func TestRenderCoreOracleSelection(t *testing.T) {
	offset := func(x, y int) *[2]int { return &[2]int{x, y} }
	texts := []string{
		"Hello",
		"Hello\nWorld",
		"Foo",
		"",
		"a\nb\nc",
		"héllo\nwörld",
		"a\r\nb\rc",
		"line1\nline2\nline3\n",
		"💩x\ny💩z",
		"one\n\ntwo\n\n",
		"a\nb",
		"single line with trailing spaces   ",
	}
	type selSpec struct {
		start *[2]int
		end   *[2]int
	}
	sels := []selSpec{
		{nil, nil},
		{nil, offset(5, 0)},
		{offset(0, 1), nil},
		{offset(0, 0), offset(1, 0)},
		{offset(1, 0), offset(2, 0)},
		{offset(0, 0), offset(2, 0)},
		{offset(1, 0), offset(1, 2)},
		{offset(2, 0), offset(1, 2)},
		{offset(0, 0), offset(5, 2)},
		{offset(2, 1), offset(1, 1)},
		{offset(0, 0), offset(100, 100)},
		{offset(0, 10), offset(1, 0)},
		{offset(3, 2), nil},
		{nil, offset(0, 1)},
		{offset(2, 1), offset(4, 1)},
	}

	// from_offsets ordering, including reversed and equal offsets.
	offsetPairs := [][2][2]int{
		{{5, 2}, {1, 1}},
		{{1, 1}, {5, 2}},
		{{2, 0}, {2, 0}},
		{{0, 3}, {4, 1}},
		{{3, 2}, {3, 2}},
		{{0, 0}, {0, 0}},
	}

	cases := make([]rcSelectionCase, 0, len(sels)*len(texts)+len(offsetPairs))
	for _, text := range texts {
		for _, sel := range sels {
			cases = append(cases, rcSelectionCase{Text: text, Start: sel.start, End: sel.end, MaxY: 5})
		}
	}
	for _, pair := range offsetPairs {
		pairCopy := pair
		cases = append(cases, rcSelectionCase{Text: "Hello\nWorld", MaxY: 4, Offsets: &pairCopy})
	}

	result := oracleCall[[]rcSelectionResult](t, rcSelectionScript, cases)
	if len(result) != len(cases) {
		t.Fatalf("oracle returned %d results, want %d", len(result), len(cases))
	}

	toOffset := func(value *[2]int) *txgeom.Offset {
		if value == nil {
			return nil
		}
		return &txgeom.Offset{X: value[0], Y: value[1]}
	}

	for index, c := range cases {
		selection := txselection.Selection{Start: toOffset(c.Start), End: toOffset(c.End)}
		want := result[index]
		// Python raises IndexError when the selection starts on the line just
		// past the end of the text; Go returns an empty string instead, so
		// those cases are not comparable.
		if want.ExtractError == "" {
			if got := selection.Extract(c.Text); got != want.Extract {
				t.Errorf("case %d (%q, %v, %v): Extract = %q, want %q", index, c.Text, c.Start, c.End, got, want.Extract)
			}
		}
		maxY := c.MaxY
		if maxY == 0 {
			maxY = 6
		}
		for y := -1; y < maxY; y++ {
			start, end, ok := selection.GetSpan(y)
			spanIndex := y + 1
			if spanIndex >= len(want.Spans) {
				break
			}
			var wantSpan []int
			if spanIndex < len(want.Spans) {
				wantSpan = want.Spans[spanIndex]
			}
			if wantSpan == nil {
				if ok {
					t.Errorf("case %d (%q, %v, %v): GetSpan(%d) = (%d,%d), want None", index, c.Text, c.Start, c.End, y, start, end)
				}
				continue
			}
			if !ok || start != wantSpan[0] || end != wantSpan[1] {
				t.Errorf("case %d (%q, %v, %v): GetSpan(%d) = (%d,%d,%v), want (%d,%d,true)", index, c.Text, c.Start, c.End, y, start, end, ok, wantSpan[0], wantSpan[1])
			}
		}
		if c.Offsets != nil {
			first := txgeom.Offset{X: c.Offsets[0][0], Y: c.Offsets[0][1]}
			second := txgeom.Offset{X: c.Offsets[1][0], Y: c.Offsets[1][1]}
			ordered := txselection.SelectionFromOffsets(first, second)
			gotPair := []any{nil, nil}
			if ordered.Start != nil {
				gotPair[0] = []int{ordered.Start.X, ordered.Start.Y}
			}
			if ordered.End != nil {
				gotPair[1] = []int{ordered.End.X, ordered.End.Y}
			}
			var wantPair []any
			for _, item := range want.FromOffsets {
				if item == nil {
					wantPair = append(wantPair, nil)
				} else {
					wantPair = append(wantPair, []int{item[0], item[1]})
				}
			}
			if !reflect.DeepEqual(gotPair, wantPair) {
				t.Errorf("case %d: SelectionFromOffsets(%v, %v) = %v, want %v", index, first, second, gotPair, wantPair)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style conversion
// ---------------------------------------------------------------------------

const rcStyleScript = `
import json, sys
from rich.style import Style as RichStyle
from textual.style import Style

data = json.loads(sys.stdin.buffer.read().decode())

ATTRS = ["bold", "dim", "italic", "underline", "underline2", "reverse", "strike", "blink"]

def meta_key(meta):
    if not meta:
        return ""
    parts = []
    for key in sorted(meta):
        value = meta[key]
        if isinstance(value, tuple):
            value = ",".join(str(item) for item in value)
        parts.append(f"{key}={value}")
    return ";".join(parts)

def color_hex(color):
    return "-" if color is None else color.hex

def flag(value):
    return "N" if value is None else ("T" if value else "F")

def style_key(style):
    return "|".join(
        [color_hex(style.background), color_hex(style.foreground)]
        + [flag(getattr(style, attr)) for attr in ATTRS]
        + [
            style.link or "-",
            "T" if style.auto_color else "F",
            str(style),
            style.markup_tag,
            str(style.rich_style),
            meta_key(style.rich_style.meta),
            str(style.without_color),
            str(style.background_style),
            "T" if style.has_transparent_foreground else "F",
            meta_key(style.meta),
        ]
    )

def apply(op):
    kind = op["op"]
    if kind == "parse":
        return style_key(Style.parse(op["text"], op.get("variables")))
    if kind == "add":
        return style_key(Style.parse(op["a"]) + Style.parse(op["b"]))
    if kind == "combine":
        return style_key(Style.combine([Style.parse(text) for text in op["styles"]]))
    if kind == "from_rich":
        return style_key(Style.from_rich_style(RichStyle.parse(op["text"])))
    if kind == "from_meta":
        return style_key(Style.from_meta(op["meta"]))
    if kind == "rich_offset":
        rich_style = Style.parse(op["text"]).rich_style_with_offset(op["x"], op["y"])
        return str(rich_style) + "|" + meta_key(rich_style.meta)
    if kind == "normalize":
        return Style._normalize_markup_tag(op["text"])
    if kind == "bool":
        return "T" if Style.parse(op["text"]) else "F"
    if kind == "error":
        try:
            Style.parse(op["text"])
            return "ok"
        except Exception:
            return "error"
    raise ValueError(kind)

out = []
for op in data:
    try:
        out.append({"ok": True, "value": apply(op)})
    except Exception as error:
        out.append({"ok": False, "error": type(error).__name__ + ": " + str(error)})
print(json.dumps(out))
`

func rcStyleColorHex(color *txcolor.Color) string {
	if color == nil {
		return "-"
	}
	return color.Hex()
}

func rcStyleBoolKey(value *bool) string {
	if value == nil {
		return "N"
	}
	if *value {
		return "T"
	}
	return "F"
}

// rcMetaKey produces a canonical representation of rich style meta data,
// comparable with the Python oracle's meta_key helper.
func rcMetaKey(meta map[string]any) string {
	if len(meta) == 0 {
		return ""
	}
	keys := make([]string, 0, len(meta))
	for key := range meta {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value := meta[key]
		switch typed := value.(type) {
		case txgeom.Offset:
			value = fmt.Sprintf("%d,%d", typed.X, typed.Y)
		case *txgeom.Offset:
			if typed != nil {
				value = fmt.Sprintf("%d,%d", typed.X, typed.Y)
			}
		case []any:
			items := make([]string, len(typed))
			for index, item := range typed {
				items[index] = fmt.Sprint(item)
			}
			value = strings.Join(items, ",")
		}
		parts = append(parts, key+"="+fmt.Sprint(value))
	}
	return strings.Join(parts, ";")
}

func rcStyleKey(style Style) string {
	link := "-"
	if style.Link != nil && *style.Link != "" {
		link = *style.Link
	}
	auto := "F"
	if style.AutoColor {
		auto = "T"
	}
	transparent := style.HasTransparentForeground()
	richStyle := style.RichStyle()
	parts := []string{
		rcStyleColorHex(style.Background),
		rcStyleColorHex(style.Foreground),
		rcStyleBoolKey(style.Bold),
		rcStyleBoolKey(style.Dim),
		rcStyleBoolKey(style.Italic),
		rcStyleBoolKey(style.Underline),
		rcStyleBoolKey(style.Underline2),
		rcStyleBoolKey(style.Reverse),
		rcStyleBoolKey(style.Strike),
		rcStyleBoolKey(style.Blink),
		link,
		auto,
		style.String(),
		style.MarkupTag(),
		richStyle.String(),
		rcMetaKey(richStyle.Meta),
		style.WithoutColor().String(),
		style.BackgroundStyle().String(),
		rcStyleBoolKey(&transparent),
		rcMetaKey(style.Meta),
	}
	return strings.Join(parts, "|")
}

func TestRenderCoreOracleStyleConversion(t *testing.T) {
	validDefs := []string{
		"",
		"bold",
		"not bold",
		"red",
		"on blue",
		"bold red",
		"red on blue",
		"bold italic underline strike dim reverse blink underline2",
		"not bold not dim not italic not underline not underline2 not reverse not strike not blink",
		"rgb(10, 20, 30) on #112233",
		"#ff000080",
		"red 50%",
		"on blue 25%",
		"bold red on blue 50%",
		"auto",
		"auto on red",
		"red on auto",
		"auto on auto",
		"link='https://example.com'",
		"link='https://example.com' bold",
		"@click='foo'",
		"@click=foo",
		"key='value'",
		"bold @click='foo'",
		"b i u r s",
		"d",
		"uu",
		"b not i",
		"not b i",
		"bold not italic",
		"#112233 on #445566 bold",
		"reverse red on blue",
		"underline2 italic",
		"blink strike",
		"dim",
		"not dim",
		"bold red on #112233",
		"on #112233",
		"#112233",
	}
	invalidDefs := []string{
		"bogus_color",
		"red on",
		"50%",
		"@click=",
		"link=",
		"rgb(300,0,0)",
		"on",
		"bold red on blue on green",
		"not",
	}

	// rich.style.Style accepts a smaller grammar than textual's Style.parse.
	richDefs := []string{
		"",
		"bold",
		"not bold",
		"red",
		"on blue",
		"bold red",
		"red on blue",
		"bold italic underline strike dim reverse blink underline2",
		"not bold not dim not italic not underline not underline2 not reverse not strike not blink",
		"rgb(10, 20, 30) on #112233",
		"#ff880080",
		"link https://example.com",
		"link https://example.com bold",
		"b i u r s",
		"d",
		"uu",
		"b not i",
		"not b i",
		"bold not italic",
		"#112233 on #445566 bold",
		"reverse red on blue",
		"underline2 italic",
		"blink strike",
		"dim",
		"not dim",
		"bold red on #112233",
		"on #112233",
		"#112233",
	}

	addPairs := [][2]string{
		{"bold", "red"},
		{"red", "bold"},
		{"bold red on blue", "italic on #112233"},
		{"not bold", "bold"},
		{"bold", "not bold"},
		{"link='https://example.com'", "bold"},
		{"", "bold"},
		{"bold", ""},
		{"auto", "red"},
		{"red", "auto"},
		{"#112233", "50%"},
		{"red 50%", "bold"},
	}

	combines := [][]string{
		{"bold", "red", "on blue"},
		{"italic", "not bold", "#112233"},
		{"red 50%", "on blue 50%", "underline"},
		{"bold red", ""},
	}

	ops := make([]map[string]any, 0, 3*len(validDefs)+len(richDefs)+2*len(invalidDefs)+len(addPairs)+len(combines)+11)
	for _, def := range validDefs {
		ops = append(ops, map[string]any{"op": "parse", "text": def})
		ops = append(ops, map[string]any{"op": "bool", "text": def})
		ops = append(ops, map[string]any{"op": "normalize", "text": def})
	}
	for _, def := range richDefs {
		ops = append(ops, map[string]any{"op": "from_rich", "text": def})
	}
	for _, def := range invalidDefs {
		ops = append(ops, map[string]any{"op": "error", "text": def})
		ops = append(ops, map[string]any{"op": "normalize", "text": def})
	}
	// Variable substitution.
	ops = append(ops,
		map[string]any{"op": "parse", "text": "bold $accent on $bg", "variables": map[string]string{"accent": "red", "bg": "#112233"}},
		map[string]any{"op": "parse", "text": "$accent", "variables": map[string]string{"accent": "#ff8800"}},
		map[string]any{"op": "parse", "text": "bold $accent 50%", "variables": map[string]string{"accent": "rgb(1,2,3)"}},
	)
	// Style addition and combination.
	for _, pair := range addPairs {
		ops = append(ops, map[string]any{"op": "add", "a": pair[0], "b": pair[1]})
	}
	for _, styles := range combines {
		ops = append(ops, map[string]any{"op": "combine", "styles": styles})
	}
	// Meta styles.
	ops = append(ops,
		map[string]any{"op": "from_meta", "meta": map[string]any{"key": "value"}},
		map[string]any{"op": "from_meta", "meta": map[string]any{"num": 3}},
		map[string]any{"op": "from_meta", "meta": map[string]any{}},
		map[string]any{"op": "parse", "text": "@click='foo'"},
		map[string]any{"op": "parse", "text": "@click='foo' bold"},
	)
	// Rich style with offset.
	ops = append(ops,
		map[string]any{"op": "rich_offset", "text": "bold red", "x": 2, "y": 3},
		map[string]any{"op": "rich_offset", "text": "on blue", "x": 0, "y": 0},
		map[string]any{"op": "rich_offset", "text": "@click='foo'", "x": 1, "y": 1},
	)

	type styleResult struct {
		OK    bool   `json:"ok"`
		Value string `json:"value"`
		Error string `json:"error"`
	}
	result := oracleCall[[]styleResult](t, rcStyleScript, ops)
	if len(result) != len(ops) {
		t.Fatalf("oracle returned %d results, want %d", len(result), len(ops))
	}

	for index, op := range ops {
		want := result[index]
		kind := op["op"].(string)
		got, err := func() (string, error) {
			switch kind {
			case "parse":
				var variables map[string]string
				if raw, ok := op["variables"].(map[string]string); ok {
					variables = raw
				}
				style, err := ParseStyle(op["text"].(string), variables)
				if err != nil {
					return "", err
				}
				return rcStyleKey(style), nil
			case "add":
				a, err := ParseStyle(op["a"].(string))
				if err != nil {
					return "", err
				}
				b, err := ParseStyle(op["b"].(string))
				if err != nil {
					return "", err
				}
				return rcStyleKey(a.Add(b)), nil
			case "combine":
				texts := op["styles"].([]string)
				styles := make([]Style, len(texts))
				for i, text := range texts {
					style, err := ParseStyle(text)
					if err != nil {
						return "", err
					}
					styles[i] = style
				}
				return rcStyleKey(CombineStyles(styles)), nil
			case "from_rich":
				richStyle, err := richstyle.ParseStyle(op["text"].(string))
				if err != nil {
					return "", err
				}
				return rcStyleKey(StyleFromRichStyle(richStyle)), nil
			case "from_meta":
				var meta map[string]any
				if raw, ok := op["meta"].(map[string]any); ok {
					meta = raw
				}
				return rcStyleKey(StyleFromMeta(meta)), nil
			case "rich_offset":
				style, err := ParseStyle(op["text"].(string))
				if err != nil {
					return "", err
				}
				richStyle := style.RichStyleWithOffset(op["x"].(int), op["y"].(int))
				return richStyle.String() + "|" + rcMetaKey(richStyle.Meta), nil
			case "normalize":
				return NormalizeMarkupTag(op["text"].(string)), nil
			case "bool":
				style, err := ParseStyle(op["text"].(string))
				if err != nil {
					return "", err
				}
				if style.IsNull() {
					return "F", nil
				}
				return "T", nil
			case "error":
				if _, err := ParseStyle(op["text"].(string)); err != nil {
					//nolint:nilerr // the oracle encodes the parse failure as the result.
					return "error", nil
				}
				return "ok", nil
			}
			return "", fmt.Errorf("unknown op %s", kind)
		}()
		if kind == "error" {
			if err != nil {
				t.Errorf("op %d (%v): Go returned error: %v", index, op, err)
				continue
			}
			if got != want.Value {
				t.Errorf("op %d (%v): Go = %q, Py = %q", index, op, got, want.Value)
			}
			continue
		}
		if !want.OK {
			if err == nil {
				t.Errorf("op %d (%v): Go succeeded (%q), Py failed: %s", index, op, got, want.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("op %d (%v): Go error: %v (Py: %q)", index, op, err, want.Value)
			continue
		}
		if got != want.Value {
			t.Errorf("op %d (%v):\n  Go: %s\n  Py: %s", index, op, got, want.Value)
		}
	}
}

// ---------------------------------------------------------------------------
// Markup parse / render
// ---------------------------------------------------------------------------

const rcMarkupScript = `
import json, sys
from textual.markup import escape, to_content
from textual.style import Style

data = json.loads(sys.stdin.buffer.read().decode())

def style_key(style):
    if style is None:
        return "nil"
    if isinstance(style, Style):
        return "S:" + str(style)
    return "s:" + str(style)

def spans_key(content):
    return ",".join(f"{span.start}:{span.end}:{style_key(span.style)}" for span in content.spans)

def content_key(content):
    return f"{content.plain}|{spans_key(content)}|{content.cell_length}"

def segment_key(segment):
    style = segment.style
    if style is None or not style:
        return segment.text + "|"
    return segment.text + "|" + str(style)

out = {"content": [], "escape": [], "render": []}

for case in data["content_cases"]:
    try:
        style = case.get("style", "")
        if case.get("style_as_object"):
            style = Style.parse(style)
        content = to_content(case["markup"], style, case.get("variables"))
        out["content"].append({
            "ok": True,
            "content": content_key(content),
            "markup": content.markup,
        })
    except Exception as error:
        out["content"].append({
            "ok": False,
            "error": type(error).__name__,
            "message": str(error),
        })

for text in data["escape_cases"]:
    out["escape"].append(escape(text))

for case in data["render_cases"]:
    try:
        content = to_content(case["markup"], case.get("style", ""))
        base = Style.parse(case.get("base", ""))
        segments = content.render_segments(base, case.get("end", ""))
        out["render"].append({"ok": True, "value": "||".join(segment_key(segment) for segment in segments)})
    except Exception as error:
        out["render"].append({"ok": False, "error": type(error).__name__ + ": " + str(error)})

print(json.dumps(out))
`

type rcMarkupContentCase struct {
	Markup        string         `json:"markup"`
	Style         string         `json:"style,omitempty"`
	StyleAsObject bool           `json:"style_as_object,omitempty"`
	Variables     map[string]any `json:"variables,omitempty"`
}

type rcMarkupRenderCase struct {
	Markup string `json:"markup"`
	Style  string `json:"style,omitempty"`
	Base   string `json:"base,omitempty"`
	End    string `json:"end,omitempty"`
}

type rcMarkupContentResult struct {
	OK      bool   `json:"ok"`
	Content string `json:"content"`
	Markup  string `json:"markup"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

type rcMarkupRenderResult struct {
	OK    bool   `json:"ok"`
	Value string `json:"value"`
	Error string `json:"error"`
}

type rcMarkupResult struct {
	Content []rcMarkupContentResult `json:"content"`
	Escape  []string                `json:"escape"`
	Render  []rcMarkupRenderResult  `json:"render"`
}

func TestRenderCoreOracleMarkup(t *testing.T) {
	contentCases := []rcMarkupContentCase{
		{Markup: ""},
		{Markup: "Hello"},
		{Markup: "[bold]Hello"},
		{Markup: "[bold red]Hello[/] World"},
		{Markup: "[bold]a[/bold]b"},
		{Markup: "[bold][italic]x[/italic][/bold]"},
		{Markup: "[red]a[blue]b[/blue]c[/red]"},
		{Markup: "foo[bar]baz[/bar]"},
		{Markup: "[bold]x[/bold"},
		{Markup: "[bold"},
		{Markup: "["},
		{Markup: "[]"},
		{Markup: "[ ]"},
		{Markup: "[  ]"},
		{Markup: "[bold ]x[/bold ]"},
		{Markup: "[/]"},
		{Markup: "foo[/]"},
		{Markup: "[foo]foo[/bar]"},
		{Markup: "[bold]foo[/italic]"},
		{Markup: `\[bold]x`},
		{Markup: `\[bold]x[/bold]`},
		{Markup: `[bold]\[x\][/bold]`},
		{Markup: "[b]x[/b]"},
		{Markup: "[i]x[/i]"},
		{Markup: "[u]x[/u]"},
		{Markup: "[uu]x[/uu]"},
		{Markup: "[r]x[/r]"},
		{Markup: "[s]x[/s]"},
		{Markup: "[d]x[/d]"},
		{Markup: "[link='https://example.com']x[/link]"},
		{Markup: "[@click='foo']x[/@click]"},
		{Markup: "[bold red on blue]x[/]"},
		{Markup: "[#ff0000]x[/]"},
		{Markup: "[rgb(1,2,3)]x[/]"},
		{Markup: "[bold 50%]x[/]"},
		{Markup: "[bold]a\nb[/bold]"},
		{Markup: "[bold]a[/bold] [italic]b[/italic]"},
		{Markup: "[bold][/bold]"},
		{Markup: "[bold]x[/bold][bold]y[/bold]"},
		{Markup: "[bold red]unclosed"},
		{Markup: "hello [world] test"},
		{Markup: "[not bold]x[/not bold]"},
		{Markup: "[reverse]x[/]"},
		{Markup: "[auto]x[/]"},
		{Markup: "[on red]x[/]"},
		{Markup: "[bold]a[/bold ]b"},
		{Markup: "[bold]a[italic]b[/bold]c[/italic]"},
		{Markup: "[bold][bold]x[/bold][/bold]"},
		{Markup: "[bold][/]x"},
		{Markup: "a\\b"},
		{Markup: "text with ] bracket"},
		{Markup: "[red]a[/red][blue]b[/blue]"},
		{Markup: "[b i u]styled[/]"},
		{Markup: "[bold]x[/]", Style: "red on blue"},
		{Markup: "[bold]x[/]", Style: "bold red", StyleAsObject: true},
		{Markup: "plain", Style: "italic", StyleAsObject: true},
		{Markup: "plain", Style: "bold red"},
		// Template variables.
		{Markup: "Hello $name", Variables: map[string]any{"name": "Will"}},
		{Markup: "Hello [bold]$name[/bold]", Variables: map[string]any{"name": "Will"}},
		{Markup: "${name} and $missing and $$5", Variables: map[string]any{"name": 42}},
		{Markup: "$flag $none $text", Variables: map[string]any{"flag": true, "none": nil, "text": "ok"}},
		{Markup: "$name$name", Variables: map[string]any{"name": "X"}},
		{Markup: "Hello $name", Variables: map[string]any{}},
		{Markup: "[link='$name']$name[/link]", Variables: map[string]any{"name": "Will"}},
		{Markup: "price: $5 and ${}", Variables: map[string]any{"x": 1}},
		{Markup: "unclosed ${name", Variables: map[string]any{"name": "Will"}},
		{Markup: "bad ${1name}", Variables: map[string]any{"name": "Will"}},
	}
	escapeCases := []string{
		"",
		"[bold]x",
		`\[bold]x`,
		`\\[red]`,
		`abc\`,
		"[0]",
		"[",
		"a[b",
		"[foo",
		`\[b]`,
		`\`,
		`\\`,
		"[a]b[c]",
		`x\[red]y\`,
		"[bold]x[/bold]",
		"[red][blue]",
		"text\n[bold]x",
		`[bold][/bold]\`,
		`\[`,
		`\[x`,
		`\\[x]`,
	}
	renderCases := []rcMarkupRenderCase{
		{Markup: "plain"},
		{Markup: "plain", Base: "red on blue"},
		{Markup: "plain", End: "\n"},
		{Markup: "plain", Base: "bold", End: "\n"},
		{Markup: "[bold]Hello[/] world"},
		{Markup: "[bold]Hello[/] world", Base: "red on #112233"},
		{Markup: "[red]a[blue]b[/blue]c[/red]", Base: "italic"},
		{Markup: "[bold]x[/bold]", End: "!"},
		{Markup: "[bold red on blue]x[/]"},
		{Markup: "[link='https://example.com']link[/link]"},
		{Markup: "[@click='foo']x[/@click]"},
		{Markup: "[bold]a[/bold] [italic]b[/italic]", Base: "underline"},
		{Markup: "[#ff0000]a[/] [#00ff00]b[/]"},
		{Markup: "[bold 50%]x[/]", Base: "red"},
		{Markup: "[bold red]Hello[/]", Base: "on #112233"},
		{Markup: "multi\nline", Base: "red"},
		{Markup: "[bold]multi\nline[/]", End: "\n"},
		{Markup: "[reverse]rev[/]"},
		{Markup: "[not bold]x[/]", Base: "bold"},
		{Markup: "[auto]x[/]", Base: "red on blue"},
	}

	input := map[string]any{
		"content_cases": contentCases,
		"escape_cases":  escapeCases,
		"render_cases":  renderCases,
	}
	result := oracleCall[rcMarkupResult](t, rcMarkupScript, input)

	if len(result.Content) != len(contentCases) {
		t.Fatalf("oracle returned %d content results, want %d", len(result.Content), len(contentCases))
	}
	for index, c := range contentCases {
		want := result.Content[index]
		var style any = c.Style
		if c.StyleAsObject {
			parsed, err := ParseStyle(c.Style)
			if err != nil {
				t.Fatalf("parse style %q: %v", c.Style, err)
			}
			style = parsed
		}
		content, err := ToContent(c.Markup, style, c.Variables)
		if err != nil {
			if want.OK {
				t.Errorf("content case %d (%q): Go error: %v (Py: %q)", index, c.Markup, err, want.Content)
				continue
			}
			if _, ok := errors.AsType[*MarkupError](err); !ok {
				t.Errorf("content case %d (%q): error type = %T, want *MarkupError", index, c.Markup, err)
			}
			if err.Error() != want.Message {
				t.Errorf("content case %d (%q): error = %q, want %q", index, c.Markup, err.Error(), want.Message)
			}
			continue
		}
		if !want.OK {
			t.Errorf("content case %d (%q): Go succeeded (%q), Py error: %s: %s", index, c.Markup, contentTestKey(content), want.Error, want.Message)
			continue
		}
		if got := contentTestKey(content); got != want.Content {
			t.Errorf("content case %d (%q, style=%q):\n  Go: %s\n  Py: %s", index, c.Markup, c.Style, got, want.Content)
		}
		if got := content.Markup(); got != want.Markup {
			t.Errorf("content case %d (%q): Markup = %q, want %q", index, c.Markup, got, want.Markup)
		}
	}

	if len(result.Escape) != len(escapeCases) {
		t.Fatalf("oracle returned %d escape results, want %d", len(result.Escape), len(escapeCases))
	}
	for index, text := range escapeCases {
		if got := EscapeMarkup(text); got != result.Escape[index] {
			t.Errorf("EscapeMarkup(%q) = %q, want %q", text, got, result.Escape[index])
		}
	}

	if len(result.Render) != len(renderCases) {
		t.Fatalf("oracle returned %d render results, want %d", len(result.Render), len(renderCases))
	}
	for index, c := range renderCases {
		want := result.Render[index]
		content, err := ToContent(c.Markup, c.Style, nil)
		if err != nil {
			if want.OK {
				t.Errorf("render case %d (%q): Go error: %v", index, c.Markup, err)
			}
			continue
		}
		base := NullStyle
		if c.Base != "" {
			base, err = ParseStyle(c.Base)
			if err != nil {
				t.Fatalf("parse base %q: %v", c.Base, err)
			}
		}
		segments := content.RenderSegments(base, c.End)
		keys := make([]string, len(segments))
		for segmentIndex, segment := range segments {
			styleText := ""
			if segment.Style != nil && !segment.Style.IsNull() {
				styleText = segment.Style.String()
			}
			keys[segmentIndex] = segment.Text + "|" + styleText
		}
		got := strings.Join(keys, "||")
		if !want.OK {
			t.Errorf("render case %d (%q): Go succeeded, Py error: %s", index, c.Markup, want.Error)
			continue
		}
		if got != want.Value {
			t.Errorf("render case %d (%q, base=%q, end=%q):\n  Go: %q\n  Py: %q", index, c.Markup, c.Base, c.End, got, want.Value)
		}
	}
}

// ---------------------------------------------------------------------------
// Content render strips (markup + selection)
// ---------------------------------------------------------------------------

const rcContentRenderScript = `
import json, sys
from textual.geometry import Offset
from textual.markup import to_content
from textual.selection import Selection
from textual.style import Style
from textual.visual import RenderOptions

data = json.loads(sys.stdin.buffer.read().decode())

def get_style(style):
    if isinstance(style, Style):
        return style
    try:
        return Style.parse(style)
    except Exception:
        return Style.null()

def render_strips_key(content, case):
    selection = None
    if case.get("selection") is not None:
        start, end = case["selection"]
        selection = Selection(Offset(*start), Offset(*end))
    selection_style = Style.parse(case["selection_style"]) if case.get("selection_style") else None
    post_style = Style.parse(case["post_style"]) if case.get("post_style") else None
    options = RenderOptions(get_style, case.get("rules") or {}, selection, selection_style, post_style)
    style = Style.parse(case["style"]) if case.get("style") else Style()
    strips = content.render_strips(case["width"], case.get("height"), style, options)
    out = []
    for strip in strips:
        segments = []
        for segment in strip._segments:
            style_repr = "" if segment.style is None else str(segment.style)
            segments.append(f"{segment.text}|{style_repr}")
        out.append(f"{strip.text}|{strip.cell_length}|" + ";".join(segments))
    return "||".join(out)

out = []
for case in data:
    try:
        content = to_content(case["markup"], case.get("base", ""))
        out.append({"ok": True, "value": render_strips_key(content, case)})
    except Exception as error:
        out.append({"ok": False, "error": type(error).__name__ + ": " + str(error)})
print(json.dumps(out))
`

type rcContentRenderCase struct {
	Markup         string         `json:"markup"`
	Base           string         `json:"base,omitempty"`
	Width          int            `json:"width"`
	Height         *int           `json:"height"`
	Style          string         `json:"style,omitempty"`
	Rules          map[string]any `json:"rules,omitempty"`
	Selection      *[2][2]int     `json:"selection"`
	SelectionStyle string         `json:"selection_style,omitempty"`
	PostStyle      string         `json:"post_style,omitempty"`
}

func TestRenderCoreOracleContentRenderStrips(t *testing.T) {
	height := func(value int) *int { return &value }
	sel := func(x1, y1, x2, y2 int) *[2][2]int {
		value := [2][2]int{{x1, y1}, {x2, y2}}
		return &value
	}
	cases := []rcContentRenderCase{
		{Markup: "[bold]Hello[/] world", Width: 20},
		{Markup: "[bold]Hello[/] world", Width: 8},
		{Markup: "[bold]Hello[/] world", Width: 8, Height: height(1)},
		{Markup: "one two three four five six seven", Width: 10, Height: height(2)},
		{Markup: "[red]one two[/red] three four", Width: 12, Rules: map[string]any{"text_align": "center"}},
		{Markup: "[red]one two[/red] three four", Width: 12, Rules: map[string]any{"text_align": "right"}},
		{Markup: "[red]one two[/red] three four", Width: 12, Rules: map[string]any{"text_overflow": "ellipsis"}},
		{Markup: "[red]one two[/red] three four", Width: 12, Rules: map[string]any{"text_wrap": "nowrap", "text_overflow": "ellipsis"}},
		{Markup: "[red]one two[/red] three four", Width: 12, Rules: map[string]any{"line_pad": 1}},
		{Markup: "[bold]Hello[/] world", Width: 12, Selection: sel(0, 0, 5, 0)},
		{Markup: "[bold]Hello[/] world", Width: 12, Selection: sel(2, 0, 4, 1), SelectionStyle: "on blue"},
		{Markup: "[bold]Hello[/] world", Width: 12, Selection: sel(0, 0, 100, 5), SelectionStyle: "reverse"},
		{Markup: "[bold]Hello[/] world", Width: 12, Base: "on #112233", Style: "red on #112233"},
		{Markup: "[bold]Hello[/] world", Width: 12, PostStyle: "underline"},
		{Markup: "line one\nline two\nline three", Width: 10, Selection: sel(2, 1, 4, 2), SelectionStyle: "on green"},
		{Markup: "wide 世界 text", Width: 6},
		{Markup: "wide 世界 text", Width: 6, Selection: sel(5, 0, 7, 0), SelectionStyle: "on red"},
		{Markup: "[bold]a[/bold]\n\n[italic]b[/italic]", Width: 5, Rules: map[string]any{"text_align": "center"}},
		{Markup: "trailing spaces   ", Width: 20},
		{Markup: "", Width: 10},
		{Markup: "text", Width: 0},
	}

	type renderResult struct {
		OK    bool   `json:"ok"`
		Value string `json:"value"`
		Error string `json:"error"`
	}
	result := oracleCall[[]renderResult](t, rcContentRenderScript, cases)
	if len(result) != len(cases) {
		t.Fatalf("oracle returned %d results, want %d", len(result), len(cases))
	}

	for index, c := range cases {
		want := result[index]
		content, err := ToContent(c.Markup, c.Base, nil)
		if err != nil {
			if want.OK {
				t.Errorf("case %d (%q): Go markup error: %v", index, c.Markup, err)
			}
			continue
		}
		if !want.OK {
			t.Errorf("case %d (%q): Go succeeded, Py error: %s", index, c.Markup, want.Error)
			continue
		}
		style := NullStyle
		if c.Style != "" {
			style = contentTestStyle(t, c.Style)
		}
		options := RenderOptions{GetStyle: contentDefaultGetStyle, Rules: contentOracleRules(c.Rules)}
		if c.Selection != nil {
			start := txgeom.Offset{X: c.Selection[0][0], Y: c.Selection[0][1]}
			end := txgeom.Offset{X: c.Selection[1][0], Y: c.Selection[1][1]}
			options.Selection = &txselection.Selection{Start: &start, End: &end}
		}
		if c.SelectionStyle != "" {
			selectionStyle := contentTestStyle(t, c.SelectionStyle)
			options.SelectionStyle = &selectionStyle
		}
		if c.PostStyle != "" {
			postStyle := contentTestStyle(t, c.PostStyle)
			options.PostStyle = &postStyle
		}
		strips := content.RenderStrips(c.Width, c.Height, style, options)
		keys := make([]string, len(strips))
		for stripIndex, strip := range strips {
			segments := make([]string, len(strip.Segments))
			for segmentIndex, segment := range strip.Segments {
				styleRepr := ""
				if segment.Style != nil {
					styleRepr = segment.Style.String()
				}
				segments[segmentIndex] = segment.Text + "|" + styleRepr
			}
			keys[stripIndex] = fmt.Sprintf("%s|%d|%s", strip.Text(), strip.CellLength(), strings.Join(segments, ";"))
		}
		got := strings.Join(keys, "||")
		if got != want.Value {
			t.Errorf("case %d (%+v):\n  Go: %q\n  Py: %q", index, c, got, want.Value)
		}
	}
}

// ---------------------------------------------------------------------------
// Box drawing
// ---------------------------------------------------------------------------

const rcBoxDrawingScript = `
import json, sys
from textual._box_drawing import BOX_CHARACTERS, combine_quads

data = json.loads(sys.stdin.buffer.read().decode())

chars = {}
for quad in data["quads"]:
    chars[",".join(str(value) for value in quad)] = BOX_CHARACTERS.get(tuple(quad))

combined = []
for first, second in data["pairs"]:
    result = combine_quads(tuple(first), tuple(second))
    combined.append(list(result))

print(json.dumps({"chars": chars, "combined": combined}))
`

func TestRenderCoreOracleBoxDrawing(t *testing.T) {
	// All 256 quads.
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
	// Deterministic pairs covering every combination of line types.
	pairs := make([][2][4]int, 0, 70)
	for _, first := range [][4]int{
		{0, 0, 0, 0}, {1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1},
		{1, 1, 1, 1}, {2, 2, 2, 2}, {3, 3, 3, 3}, {1, 2, 3, 0}, {3, 0, 1, 2},
	} {
		for _, second := range [][4]int{
			{0, 0, 0, 0}, {1, 0, 0, 0}, {0, 2, 0, 0}, {0, 0, 3, 0}, {0, 0, 0, 1},
			{2, 1, 3, 2}, {3, 3, 3, 3},
		} {
			pairs = append(pairs, [2][4]int{first, second})
		}
	}

	result := oracleCall[struct {
		Chars    map[string]string `json:"chars"`
		Combined [][]int           `json:"combined"`
	}](t, rcBoxDrawingScript, map[string]any{"quads": quads, "pairs": pairs})

	if len(txrender.BoxCharacters) != len(result.Chars) {
		t.Errorf("len(BoxCharacters) = %d, want %d", len(txrender.BoxCharacters), len(result.Chars))
	}
	for _, quad := range quads {
		key := fmt.Sprintf("%d,%d,%d,%d", quad[0], quad[1], quad[2], quad[3])
		want, ok := result.Chars[key]
		if !ok {
			t.Fatalf("oracle missing quad %s", key)
		}
		got, present := txrender.BoxCharacters[txrender.Quad(quad)]
		if !present {
			t.Errorf("BoxCharacters missing quad %s", key)
			continue
		}
		if got != want {
			t.Errorf("BoxCharacters[%s] = %q, want %q", key, got, want)
		}
	}
	for index, pair := range pairs {
		got := txrender.CombineQuads(txrender.Quad(pair[0]), txrender.Quad(pair[1]))
		want := result.Combined[index]
		if got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
			t.Errorf("CombineQuads(%v, %v) = %v, want %v", pair[0], pair[1], got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Strip operations
// ---------------------------------------------------------------------------

const rcStripScript = `
import json, re, sys
from rich.console import ColorSystem
from rich.segment import Segment
from rich.style import Style as RichStyle
from textual.color import Color
from textual.filter import DimFilter, Monochrome, NoColor
from textual.strip import Strip

data = json.loads(sys.stdin.buffer.read().decode())

def meta_key(style):
    if style is None:
        return ""
    meta = style.meta
    if not meta:
        return ""
    parts = []
    for key in sorted(meta):
        value = meta[key]
        if isinstance(value, tuple):
            value = ",".join(str(item) for item in value)
        parts.append(f"{key}={value}")
    return ";".join(parts)

def style_text(style):
    return "None" if style is None else str(style)

def segment_key(segment):
    return f"{segment.text}|{style_text(segment.style)}|{meta_key(segment.style)}"

def strip_key(strip):
    segments = ";".join(segment_key(segment) for segment in strip._segments)
    return f"{strip.text}|{strip.cell_length}|{strip.cell_count}|{len(strip)}|{segments}"

def list_key(strips):
    return "||".join(strip_key(strip) for strip in strips)

def make_style(definition):
    if definition is None:
        return None
    return RichStyle.parse(definition)

def make_segments(specs):
    segments = []
    for spec in specs:
        style = None
        if spec.get("style") is not None:
            style = RichStyle.parse(spec["style"])
            if spec.get("meta"):
                style = style + RichStyle.from_meta(spec["meta"])
        segments.append(Segment(spec["text"], style))
    return segments

def make_strip(spec):
    if spec is None:
        return None
    return Strip(make_segments(spec.get("segments") or []), spec.get("cell_length"))

def link_id_of(strip):
    for segment in strip._segments:
        if segment.style is not None and segment.style._link_id:
            return segment.style._link_id
    return "missing"

def apply(op):
    name = op["op"]
    if name == "blank":
        return strip_key(Strip.blank(op["cell_length"], make_style(op.get("style"))))
    if name == "from_lines":
        lines = [make_segments(line) for line in op["lines"]]
        return list_key(Strip.from_lines(lines, op.get("cell_length")))
    if name == "join":
        return strip_key(Strip.join([make_strip(spec) for spec in op["strips"]]))
    if name == "align":
        strips = [make_strip(spec) for spec in op["strips"]]
        return list_key(Strip.align(
            strips,
            RichStyle.parse(op["style"]),
            op["width"],
            op.get("height"),
            op.get("horizontal", "left"),
            op.get("vertical", "top"),
        ))
    strip = make_strip(op.get("strip"))
    if name == "strip":
        return strip_key(strip)
    if name == "properties":
        return f"{strip.text}|{strip.cell_length}|{strip.cell_count}|{len(strip)}|{'T' if strip else 'F'}|{''.join(segment.text for segment in reversed(strip))}"
    if name == "crop":
        return strip_key(strip.crop(op["start"], op.get("end")))
    if name == "crop_extend":
        return strip_key(strip.crop_extend(op["start"], op["end"], make_style(op.get("style"))))
    if name == "divide":
        return list_key(strip.divide(op["cuts"]))
    if name == "extend_cell_length":
        return strip_key(strip.extend_cell_length(op["cell_length"], make_style(op.get("style"))))
    if name == "adjust_cell_length":
        return strip_key(strip.adjust_cell_length(op["cell_length"], make_style(op.get("style"))))
    if name == "simplify":
        return strip_key(strip.simplify())
    if name == "discard_meta":
        return strip_key(strip.discard_meta())
    if name == "apply_style":
        return strip_key(strip.apply_style(RichStyle.parse(op["style"])))
    if name == "apply_meta":
        return strip_key(strip.apply_meta(op["meta"]))
    if name == "style_links":
        return strip_key(strip.style_links(link_id_of(strip), RichStyle.parse(op["style"])))
    if name == "apply_link_style":
        return strip_key(strip._apply_link_style(RichStyle.parse(op["style"])))
    if name == "crop_pad":
        return strip_key(strip.crop_pad(op["cell_length"], op["left"], op["right"], RichStyle.parse(op["style"])))
    if name == "text_align":
        return strip_key(strip.text_align(op["width"], op["align"]))
    if name == "apply_offsets":
        return strip_key(strip.apply_offsets(op["x"], op["y"]))
    if name == "index_to_cell_position":
        try:
            return str(strip.index_to_cell_position(op["index"]))
        except Exception as error:
            return "error:" + type(error).__name__
    if name == "getitem_int":
        return strip_key(strip[op["index"]])
    if name == "getitem_slice":
        return strip_key(strip[op["start"]:op["stop"]])
    if name == "add":
        return strip_key(strip + make_strip(op["other"]))
    if name == "eq":
        return "T" if strip == make_strip(op["other"]) else "F"
    if name == "render_ansi":
        return Strip.render_ansi(RichStyle.parse(op["style"]), ColorSystem(op["color_system"]))
    if name == "render_style":
        rendered = Strip.render_style(RichStyle.parse(op["style"]), op["text"], ColorSystem(op["color_system"]))
        return re.sub(r"\x1b\]8;id=[^;]*;", "\x1b]8;id=ID;", rendered)
    if name == "apply_filter":
        background = Color.parse(op["background"])
        filters = {"monochrome": Monochrome(), "nocolor": NoColor(), "dim": DimFilter()}
        return strip_key(strip.apply_filter(filters[op["filter"]], background))
    raise ValueError(name)

out = []
for op in data["ops"]:
    try:
        out.append({"ok": True, "value": apply(op)})
    except Exception as error:
        out.append({"ok": False, "error": type(error).__name__ + ": " + str(error)})
print(json.dumps(out))
`

type rcStripSegmentSpec struct {
	Text  string         `json:"text"`
	Style *string        `json:"style"`
	Meta  map[string]any `json:"meta,omitempty"`
}

type rcStripSpec struct {
	Segments   []rcStripSegmentSpec `json:"segments"`
	CellLength *int                 `json:"cell_length"`
}

func rcStripSegmentSpecs(items ...any) []rcStripSegmentSpec {
	specs := make([]rcStripSegmentSpec, 0, len(items))
	for index := 0; index < len(items); {
		text := items[index].(string)
		index++
		spec := rcStripSegmentSpec{Text: text}
		if index < len(items) {
			switch style := items[index].(type) {
			case nil:
				index++
			case string:
				spec.Style = &style
				index++
			}
		}
		specs = append(specs, spec)
	}
	return specs
}

func rcStripSpecOf(segments []rcStripSegmentSpec, cellLength *int) rcStripSpec {
	return rcStripSpec{Segments: segments, CellLength: cellLength}
}

func rcStripSpecPtr(spec rcStripSpec) *rcStripSpec {
	return &spec
}

func rcOracleParseOptionalStyle(t *testing.T, definition *string) *richstyle.Style {
	t.Helper()
	if definition == nil {
		return nil
	}
	style, err := richstyle.ParseStyle(*definition)
	if err != nil {
		t.Fatalf("parse style %q: %v", *definition, err)
	}
	return &style
}

func rcOracleMakeStrip(t *testing.T, spec *rcStripSpec) *txrender.Strip {
	t.Helper()
	if spec == nil {
		return nil
	}
	segments := make([]richcore.Segment, len(spec.Segments))
	for index, segmentSpec := range spec.Segments {
		style := rcOracleParseOptionalStyle(t, segmentSpec.Style)
		if len(segmentSpec.Meta) > 0 && style != nil {
			metaStyle := richstyle.StyleFromMeta(segmentSpec.Meta)
			combined := style.Add(&metaStyle)
			style = &combined
		}
		segments[index] = richcore.Segment{Text: segmentSpec.Text, Style: style}
	}
	if spec.CellLength != nil {
		return txrender.NewStrip(segments, *spec.CellLength)
	}
	return txrender.NewStrip(segments)
}

func rcStripKey(strip *txrender.Strip) string {
	if strip == nil {
		return "<nil>"
	}
	segments := make([]string, len(strip.Segments))
	for index, segment := range strip.Segments {
		styleText := "None"
		meta := ""
		if segment.Style != nil {
			styleText = segment.Style.String()
			meta = rcMetaKey(segment.Style.Meta)
		}
		segments[index] = segment.Text + "|" + styleText + "|" + meta
	}
	return fmt.Sprintf("%s|%d|%d|%d|%s", strip.Text(), strip.CellLength(), strip.CellCount(), strip.Len(), strings.Join(segments, ";"))
}

func rcStripListKey(strips []*txrender.Strip) string {
	keys := make([]string, len(strips))
	for index, strip := range strips {
		keys[index] = rcStripKey(strip)
	}
	return strings.Join(keys, "||")
}

func rcStripLinkID(strip *txrender.Strip) string {
	for _, segment := range strip.Segments {
		if segment.Style != nil {
			if linkID := segment.Style.LinkID(); linkID != "" {
				return linkID
			}
		}
	}
	return "missing"
}

var rcLinkIDPattern = regexp.MustCompile("\x1b\\]8;id=[^;]*;")

func rcNormalizeLinkID(text string) string {
	return rcLinkIDPattern.ReplaceAllString(text, "\x1b]8;id=ID;")
}

func TestRenderCoreOracleStripOperations(t *testing.T) {
	ptr := func(value int) *int { return &value }
	seg := func(text string, style any) rcStripSegmentSpec {
		spec := rcStripSegmentSpec{Text: text}
		switch value := style.(type) {
		case nil:
		case string:
			spec.Style = &value
		}
		return spec
	}
	segMeta := func(text, style string, meta map[string]any) rcStripSegmentSpec {
		return rcStripSegmentSpec{Text: text, Style: &style, Meta: meta}
	}

	base := rcStripSpecOf([]rcStripSegmentSpec{
		seg("Hello ", "bold red"),
		seg("World", "blue"),
	}, nil)
	styled := rcStripSpecOf([]rcStripSegmentSpec{
		seg("abc", "bold red"),
		seg("def", "italic on #112233"),
		seg("ghi", nil),
	}, nil)
	wide := rcStripSpecOf([]rcStripSegmentSpec{
		seg("a", "red"),
		seg("💩", "green"),
		seg("bc", "blue"),
	}, nil)
	spaces := rcStripSpecOf([]rcStripSegmentSpec{
		seg("  ", nil),
		seg("x", "bold"),
		seg("   ", nil),
	}, nil)
	metas := rcStripSpecOf([]rcStripSegmentSpec{
		segMeta("click", "bold", map[string]any{"@click": "handler"}),
		segMeta("plain", "red", map[string]any{"key": "value"}),
		seg("none", nil),
	}, nil)
	links := rcStripSpecOf([]rcStripSegmentSpec{
		seg("link", "link https://example.com bold"),
		seg("other", "red"),
		seg("link2", "link https://example.org italic"),
	}, nil)
	same := []rcStripSegmentSpec{
		seg("abc", "bold red"),
		seg("def", "italic on #112233"),
		seg("ghi", nil),
	}
	mono := rcStripSpecOf([]rcStripSegmentSpec{
		seg("abc", "bold red"),
		seg("def", "italic on #112233"),
	}, nil)

	ops := []map[string]any{
		{"op": "blank", "cell_length": 5},
		{"op": "blank", "cell_length": 5, "style": "bold red"},
		{"op": "blank", "cell_length": 0, "style": "on blue"},
		{"op": "from_lines", "lines": [][]rcStripSegmentSpec{rcStripSegmentSpecs("ab", "red", "cd", nil), rcStripSegmentSpecs("ef", "bold")}},
		{"op": "from_lines", "lines": [][]rcStripSegmentSpec{rcStripSegmentSpecs("ab", "red")}, "cell_length": 4},
		{"op": "strip", "strip": base},
		{"op": "strip", "strip": wide},
		{"op": "strip", "strip": spaces},
		{"op": "properties", "strip": base},
		{"op": "properties", "strip": wide},
		{"op": "properties", "strip": spaces},
		{"op": "properties", "strip": rcStripSpecOf(nil, nil)},
		{"op": "crop", "strip": base, "start": 0, "end": 5},
		{"op": "crop", "strip": base, "start": 6},
		{"op": "crop", "strip": base, "start": 3, "end": 9},
		{"op": "crop", "strip": base, "start": -3, "end": 4},
		{"op": "crop", "strip": base, "start": 8, "end": 4},
		{"op": "crop", "strip": base, "start": 100, "end": 200},
		{"op": "crop", "strip": base, "start": 0, "end": 100},
		{"op": "crop", "strip": wide, "start": 1, "end": 4},
		{"op": "crop", "strip": wide, "start": 2, "end": 5},
		{"op": "crop_extend", "strip": base, "start": 2, "end": 15, "style": "on blue"},
		{"op": "crop_extend", "strip": base, "start": 2, "end": 5},
		{"op": "crop_extend", "strip": styled, "start": 0, "end": 20, "style": "bold"},
		{"op": "divide", "strip": base, "cuts": []int{5}},
		{"op": "divide", "strip": base, "cuts": []int{3, 7}},
		{"op": "divide", "strip": base, "cuts": []int{0, 5, 11}},
		{"op": "divide", "strip": base, "cuts": []int{100}},
		{"op": "divide", "strip": base, "cuts": []int{}},
		{"op": "divide", "strip": wide, "cuts": []int{1, 3}},
		{"op": "extend_cell_length", "strip": base, "cell_length": 20, "style": "on blue"},
		{"op": "extend_cell_length", "strip": base, "cell_length": 5, "style": "on blue"},
		{"op": "extend_cell_length", "strip": base, "cell_length": 20},
		{"op": "adjust_cell_length", "strip": base, "cell_length": 20, "style": "on blue"},
		{"op": "adjust_cell_length", "strip": base, "cell_length": 5},
		{"op": "adjust_cell_length", "strip": base, "cell_length": 11},
		{"op": "adjust_cell_length", "strip": wide, "cell_length": 3},
		{"op": "adjust_cell_length", "strip": wide, "cell_length": 2, "style": "red"},
		{"op": "simplify", "strip": rcStripSpecOf([]rcStripSegmentSpec{seg("a", "red"), seg("b", "red"), seg("c", "blue")}, nil)},
		{"op": "simplify", "strip": styled},
		{"op": "discard_meta", "strip": metas},
		{"op": "discard_meta", "strip": base},
		{"op": "apply_style", "strip": base, "style": "italic on #112233"},
		{"op": "apply_style", "strip": styled, "style": "not bold"},
		{"op": "apply_meta", "strip": base, "meta": map[string]any{"key": "value"}},
		{"op": "apply_meta", "strip": styled, "meta": map[string]any{"@click": "handler"}},
		{"op": "style_links", "strip": links, "style": "underline on #112233"},
		{"op": "style_links", "strip": base, "style": "underline"},
		{"op": "apply_link_style", "strip": links, "style": "underline on #112233"},
		{"op": "apply_link_style", "strip": metas, "style": "underline"},
		{"op": "apply_link_style", "strip": base, "style": "underline"},
		{"op": "crop_pad", "strip": base, "cell_length": 11, "left": 0, "right": 0, "style": "red"},
		{"op": "crop_pad", "strip": base, "cell_length": 8, "left": 2, "right": 1, "style": "on blue"},
		{"op": "crop_pad", "strip": base, "cell_length": 15, "left": 1, "right": 2, "style": "bold red"},
		{"op": "crop_pad", "strip": base, "cell_length": 8, "left": 0, "right": 0, "style": "red"},
		{"op": "text_align", "strip": base, "width": 11, "align": "left"},
		{"op": "text_align", "strip": base, "width": 20, "align": "center"},
		{"op": "text_align", "strip": base, "width": 20, "align": "right"},
		{"op": "text_align", "strip": base, "width": 5, "align": "left"},
		{"op": "text_align", "strip": base, "width": 20, "align": "center"},
		{"op": "apply_offsets", "strip": base, "x": 0, "y": 0},
		{"op": "apply_offsets", "strip": base, "x": 3, "y": 4},
		{"op": "apply_offsets", "strip": styled, "x": 1, "y": 2},
		{"op": "index_to_cell_position", "strip": base, "index": 0},
		{"op": "index_to_cell_position", "strip": base, "index": 5},
		{"op": "index_to_cell_position", "strip": base, "index": 6},
		{"op": "index_to_cell_position", "strip": base, "index": 11},
		{"op": "index_to_cell_position", "strip": base, "index": 12},
		{"op": "index_to_cell_position", "strip": wide, "index": 1},
		{"op": "index_to_cell_position", "strip": wide, "index": 2},
		{"op": "index_to_cell_position", "strip": rcStripSpecOf(nil, nil), "index": 0},
		{"op": "getitem_int", "strip": base, "index": 0},
		{"op": "getitem_int", "strip": base, "index": 6},
		{"op": "getitem_int", "strip": base, "index": 10},
		{"op": "getitem_slice", "strip": base, "start": 0, "stop": 5},
		{"op": "getitem_slice", "strip": base, "start": 6, "stop": nil},
		{"op": "getitem_slice", "strip": base, "start": 3, "stop": 9},
		{"op": "add", "strip": base, "other": rcStripSpecOf([]rcStripSegmentSpec{seg("!", "bold")}, nil)},
		{"op": "add", "strip": rcStripSpecOf(nil, nil), "other": base},
		{"op": "eq", "strip": styled, "other": rcStripSpecOf(same, nil)},
		{"op": "eq", "strip": styled, "other": base},
		{"op": "join", "strips": []*rcStripSpec{&base, nil, &styled, rcStripSpecPtr(rcStripSpecOf(nil, nil))}},
		{"op": "join", "strips": []*rcStripSpec{rcStripSpecPtr(rcStripSpecOf([]rcStripSegmentSpec{seg("ab", "red")}, ptr(2))), rcStripSpecPtr(rcStripSpecOf([]rcStripSegmentSpec{seg("cd", "blue")}, ptr(2)))}},
		{"op": "join", "strips": []*rcStripSpec{rcStripSpecPtr(rcStripSpecOf([]rcStripSegmentSpec{seg("ab", "red")}, nil)), rcStripSpecPtr(rcStripSpecOf([]rcStripSegmentSpec{seg("cd", "blue")}, ptr(2)))}},
		{"op": "align", "strips": []*rcStripSpec{&base, &styled}, "style": "on blue", "width": 15, "height": nil, "horizontal": "left", "vertical": "top"},
		{"op": "align", "strips": []*rcStripSpec{&base, &styled}, "style": "on blue", "width": 15, "height": ptr(4), "horizontal": "center", "vertical": "middle"},
		{"op": "align", "strips": []*rcStripSpec{&base, &styled}, "style": "bold", "width": 15, "height": ptr(4), "horizontal": "right", "vertical": "bottom"},
		{"op": "align", "strips": []*rcStripSpec{&base, &styled}, "style": "bold", "width": 15, "height": ptr(2), "horizontal": "left", "vertical": "top"},
		{"op": "align", "strips": []*rcStripSpec{&base, &styled}, "style": "bold", "width": 15, "height": ptr(3), "horizontal": "center", "vertical": "bottom"},
		{"op": "align", "strips": []*rcStripSpec{}, "style": "bold", "width": 15, "height": nil, "horizontal": "left", "vertical": "top"},
		{"op": "render_ansi", "style": "bold red", "color_system": 3},
		{"op": "render_ansi", "style": "italic #ff8800 on #00ff00", "color_system": 3},
		{"op": "render_ansi", "style": "italic #ff8800 on #00ff00", "color_system": 2},
		{"op": "render_ansi", "style": "italic #ff8800 on #00ff00", "color_system": 1},
		{"op": "render_ansi", "style": "underline2 strike", "color_system": 3},
		{"op": "render_ansi", "style": "not bold", "color_system": 3},
		{"op": "render_ansi", "style": "reverse", "color_system": 3},
		{"op": "render_ansi", "style": "", "color_system": 3},
		{"op": "render_style", "style": "bold red", "text": "X", "color_system": 3},
		{"op": "render_style", "style": "", "text": "X", "color_system": 3},
		{"op": "render_style", "style": "bold red", "text": "", "color_system": 3},
		{"op": "render_style", "style": "link https://example.com bold", "text": "link", "color_system": 3},
		{"op": "render_style", "style": "link https://example.com", "text": "text", "color_system": 3},
		{"op": "render_style", "style": "italic #ff8800 on #00ff00", "text": "hi", "color_system": 1},
		{"op": "apply_filter", "strip": base, "filter": "monochrome", "background": "#000000"},
		{"op": "apply_filter", "strip": mono, "filter": "monochrome", "background": "#112233"},
		{"op": "apply_filter", "strip": styled, "filter": "nocolor", "background": "#000000"},
		{"op": "apply_filter", "strip": rcStripSpecOf([]rcStripSegmentSpec{seg("dim", "dim #ff0000 on #112233"), seg("plain", "bold #00ff00 on #112233")}, nil), "filter": "dim", "background": "#000000"},
		{"op": "apply_filter", "strip": rcStripSpecOf([]rcStripSegmentSpec{seg("a", "dim #ff0000 on #112233"), seg("b", "bold #00ff00")}, nil), "filter": "monochrome", "background": "#000000"},
	}

	result := oracleCall[[]struct {
		OK    bool   `json:"ok"`
		Value string `json:"value"`
		Error string `json:"error"`
	}](t, rcStripScript, map[string]any{"ops": ops})
	if len(result) != len(ops) {
		t.Fatalf("oracle returned %d results, want %d", len(result), len(ops))
	}

	makeOptionalStyle := func(raw any) *string {
		if raw == nil {
			return nil
		}
		value := raw.(string)
		return &value
	}
	makeSpecPtr := func(raw any) *rcStripSpec {
		if raw == nil {
			return nil
		}
		spec := raw.(rcStripSpec)
		return &spec
	}

	for index, op := range ops {
		want := result[index]
		name := op["op"].(string)
		got, err := func() (string, error) {
			switch name {
			case "blank":
				style := rcOracleParseOptionalStyle(t, makeOptionalStyle(op["style"]))
				if style != nil {
					return rcStripKey(txrender.BlankStrip(op["cell_length"].(int), *style)), nil
				}
				return rcStripKey(txrender.BlankStrip(op["cell_length"].(int))), nil
			case "from_lines":
				rawLines := op["lines"].([][]rcStripSegmentSpec)
				lines := make([][]richcore.Segment, len(rawLines))
				for lineIndex, rawLine := range rawLines {
					segments := make([]richcore.Segment, len(rawLine))
					for segmentIndex, segmentSpec := range rawLine {
						style := rcOracleParseOptionalStyle(t, segmentSpec.Style)
						segments[segmentIndex] = richcore.Segment{Text: segmentSpec.Text, Style: style}
					}
					lines[lineIndex] = segments
				}
				if cellLength, ok := op["cell_length"].(int); ok {
					return rcStripListKey(txrender.StripsFromLines(lines, cellLength)), nil
				}
				return rcStripListKey(txrender.StripsFromLines(lines)), nil
			case "join":
				rawStrips := op["strips"].([]*rcStripSpec)
				strips := make([]*txrender.Strip, len(rawStrips))
				for stripIndex, raw := range rawStrips {
					strips[stripIndex] = rcOracleMakeStrip(t, raw)
				}
				return rcStripKey(txrender.JoinStrips(strips)), nil
			case "align":
				rawStrips := op["strips"].([]*rcStripSpec)
				strips := make([]*txrender.Strip, len(rawStrips))
				for stripIndex, raw := range rawStrips {
					strips[stripIndex] = rcOracleMakeStrip(t, raw)
				}
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				var height *int
				switch value := op["height"].(type) {
				case int:
					h := value
					height = &h
				case *int:
					height = value
				}
				horizontal, _ := op["horizontal"].(string)
				vertical, _ := op["vertical"].(string)
				return rcStripListKey(txrender.AlignStrips(strips, style, op["width"].(int), height, txcsstypes.AlignHorizontal(horizontal), txcsstypes.AlignVertical(vertical))), nil
			}
			specPtr := makeSpecPtr(op["strip"])
			strip := rcOracleMakeStrip(t, specPtr)
			switch name {
			case "strip":
				return rcStripKey(strip), nil
			case "properties":
				reversedText := make([]string, 0, len(strip.Segments))
				for i := len(strip.Segments) - 1; i >= 0; i-- {
					reversedText = append(reversedText, strip.Segments[i].Text)
				}
				boolKey := "F"
				if strip.Bool() {
					boolKey = "T"
				}
				return fmt.Sprintf("%s|%d|%d|%d|%s|%s", strip.Text(), strip.CellLength(), strip.CellCount(), strip.Len(), boolKey, strings.Join(reversedText, "")), nil
			case "crop":
				if end, ok := op["end"].(int); ok {
					return rcStripKey(strip.Crop(op["start"].(int), end)), nil
				}
				return rcStripKey(strip.Crop(op["start"].(int))), nil
			case "crop_extend":
				style := rcOracleParseOptionalStyle(t, makeOptionalStyle(op["style"]))
				if style != nil {
					return rcStripKey(strip.CropExtend(op["start"].(int), op["end"].(int), *style)), nil
				}
				return rcStripKey(strip.CropExtend(op["start"].(int), op["end"].(int))), nil
			case "divide":
				cuts := make([]int, len(op["cuts"].([]int)))
				copy(cuts, op["cuts"].([]int))
				return rcStripListKey(strip.Divide(cuts)), nil
			case "extend_cell_length":
				style := rcOracleParseOptionalStyle(t, makeOptionalStyle(op["style"]))
				if style != nil {
					return rcStripKey(strip.ExtendCellLength(op["cell_length"].(int), *style)), nil
				}
				return rcStripKey(strip.ExtendCellLength(op["cell_length"].(int))), nil
			case "adjust_cell_length":
				style := rcOracleParseOptionalStyle(t, makeOptionalStyle(op["style"]))
				if style != nil {
					return rcStripKey(strip.AdjustCellLength(op["cell_length"].(int), *style)), nil
				}
				return rcStripKey(strip.AdjustCellLength(op["cell_length"].(int))), nil
			case "simplify":
				return rcStripKey(strip.Simplify()), nil
			case "discard_meta":
				return rcStripKey(strip.DiscardMeta()), nil
			case "apply_style":
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				return rcStripKey(strip.ApplyStyle(style)), nil
			case "apply_meta":
				return rcStripKey(strip.ApplyMeta(op["meta"].(map[string]any))), nil
			case "style_links":
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				return rcStripKey(strip.StyleLinks(rcStripLinkID(strip), style)), nil
			case "apply_link_style":
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				return rcStripKey(strip.ApplyLinkStyle(style)), nil
			case "crop_pad":
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				return rcStripKey(strip.CropPad(op["cell_length"].(int), op["left"].(int), op["right"].(int), style)), nil
			case "text_align":
				return rcStripKey(strip.TextAlign(op["width"].(int), txcsstypes.AlignHorizontal(op["align"].(string)))), nil
			case "apply_offsets":
				return rcStripKey(strip.ApplyOffsets(op["x"].(int), op["y"].(int))), nil
			case "index_to_cell_position":
				position, err := strip.IndexToCellPosition(op["index"].(int))
				if err != nil {
					//nolint:nilerr // the oracle encodes the position error as the result.
					return "error:" + err.Error(), nil
				}
				return strconv.Itoa(position), nil
			case "getitem_int":
				return rcStripKey(strip.Index(op["index"].(int))), nil
			case "getitem_slice":
				var start, stop *int
				if value, ok := op["start"].(int); ok {
					start = &value
				}
				if value, ok := op["stop"].(int); ok {
					stop = &value
				}
				return rcStripKey(strip.Slice(start, stop)), nil
			case "add":
				return rcStripKey(strip.Add(rcOracleMakeStrip(t, makeSpecPtr(op["other"])))), nil
			case "eq":
				other := rcOracleMakeStrip(t, makeSpecPtr(op["other"]))
				if strip.Equal(other) {
					return "T", nil
				}
				return "F", nil
			case "render_ansi":
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				return txrender.StripRenderAnsi(style, richcolor.ColorSystem(op["color_system"].(int))), nil
			case "render_style":
				style, err := richstyle.ParseStyle(op["style"].(string))
				if err != nil {
					return "", err
				}
				return rcNormalizeLinkID(txrender.StripRenderStyle(style, op["text"].(string), richcolor.ColorSystem(op["color_system"].(int)))), nil
			case "apply_filter":
				var filter txrender.LineFilterApplier
				switch op["filter"].(string) {
				case "monochrome":
					filter = NewMonochrome()
				case "nocolor":
					filter = NewNoColor()
				case "dim":
					filter = NewDimFilter()
				}
				background, err := txcolor.ParseColor(op["background"].(string))
				if err != nil {
					return "", err
				}
				return rcStripKey(strip.ApplyFilter(filter, background)), nil
			}
			return "", fmt.Errorf("unknown op %s", name)
		}()
		if !want.OK {
			if err == nil {
				t.Errorf("op %d (%v): Go succeeded (%q), Py error: %s", index, op, got, want.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("op %d (%v): Go error: %v (Py: %q)", index, op, err, want.Value)
			continue
		}
		if got != want.Value {
			t.Errorf("op %d (%v):\n  Go: %s\n  Py: %s", index, op, got, want.Value)
		}
	}
}

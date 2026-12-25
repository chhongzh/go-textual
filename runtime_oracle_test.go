package textual

// runtime_oracle_test.go compares the runtime layer (layouts, styles cache,
// compositor and headless App) against the Python textual implementation under
// ref/textual/src, used as a live oracle.
//
// Each test ships JSON to a Python script (see oracleRun) and compares the
// Python output with the values produced by the Go port.

import (
	"bytes"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"testing"

	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
)

// roPythonPrelude stubs optional textual dependencies that are not installed
// in every environment. The layouts/styles-cache oracle does not need them,
// but importing textual.app requires platformdirs.
const roPythonPrelude = `
import sys, types

def _install_platformdirs():
    try:
        import platformdirs  # noqa: F401
        return
    except Exception:
        pass
    module = types.ModuleType("platformdirs")
    module.user_downloads_path = lambda *a, **k: "."
    module.user_documents_dir = lambda *a, **k: "."
    module.user_data_dir = lambda *a, **k: "."
    module.user_cache_dir = lambda *a, **k: "."
    module.user_config_dir = lambda *a, **k: "."
    sys.modules["platformdirs"] = module

_install_platformdirs()
`

// ---------------------------------------------------------------------------
// Layout arrange oracle
// ---------------------------------------------------------------------------

// roStyleSpec maps CSS property names (Python snake_case) to JSON values.
type roStyleSpec map[string]any

type roWidgetSpec struct {
	Name          string      `json:"name,omitempty"`
	Styles        roStyleSpec `json:"styles,omitempty"`
	ContentWidth  *int        `json:"content_width,omitempty"`
	ContentHeight *int        `json:"content_height,omitempty"`
}

type roArrangeCase struct {
	Name     string         `json:"name"`
	Layout   string         `json:"layout"`
	Parent   roWidgetSpec   `json:"parent"`
	Children []roWidgetSpec `json:"children"`
	Width    int            `json:"width"`
	Height   int            `json:"height"`
	Greedy   bool           `json:"greedy"`
}

type roPlacement struct {
	Name     string `json:"name"`
	Region   [4]int `json:"region"`
	Offset   [2]int `json:"offset"`
	Margin   [4]int `json:"margin"`
	Order    int    `json:"order"`
	Fixed    bool   `json:"fixed"`
	Overlay  bool   `json:"overlay"`
	Absolute bool   `json:"absolute"`
}

const roLayoutOracleScript = roPythonPrelude + `
import json
from textual.geometry import Size
from textual.widget import Widget
from textual.layouts.factory import get_layout

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

class FakeApp:
    def __init__(self, size):
        self.size = Size(*size)
        self.viewport_size = Size(*size)

class FakeScreen:
    def __init__(self):
        self._layout_widgets = {}

def apply_styles(widget, spec):
    for key, value in (spec or {}).items():
        if key == "border":
            value = tuple(value)
        elif key in ("margin", "padding", "offset"):
            if isinstance(value, list):
                value = tuple(value)
        setattr(widget.styles.base, key, value)

class FakeParent:
    def __init__(self, app, style_spec):
        self.app = app
        self.screen = FakeScreen()
        holder = Widget()
        apply_styles(holder, style_spec)
        self.styles = holder.styles
    def pre_layout(self, layout):
        pass

class FakeWidget(Widget):
    def __init__(self, spec):
        super().__init__()
        self._content_width_override = spec.get("content_width")
        self._content_height_override = spec.get("content_height")
    def get_content_width(self, container, viewport):
        return 0 if self._content_width_override is None else self._content_width_override
    def get_content_height(self, container, viewport, width):
        return 0 if self._content_height_override is None else self._content_height_override

out = []
for case in data:
    app = FakeApp((case["width"], case["height"]))
    parent = FakeParent(app, (case.get("parent") or {}).get("styles"))
    children = []
    for spec in case.get("children", []):
        child = FakeWidget(spec)
        apply_styles(child, spec.get("styles"))
        children.append(child)
    layout = get_layout(case["layout"])
    placements = layout.arrange(
        parent, children, Size(case["width"], case["height"]), case.get("greedy", True)
    )
    result = []
    for placement, spec in zip(placements, case.get("children", [])):
        order = placement.order
        if isinstance(order, bool):
            order = int(order)
        result.append({
            "name": spec.get("name", ""),
            "region": [placement.region.x, placement.region.y, placement.region.width, placement.region.height],
            "offset": [placement.offset.x, placement.offset.y],
            "margin": [placement.margin.top, placement.margin.right, placement.margin.bottom, placement.margin.left],
            "order": int(order),
            "fixed": bool(placement.fixed),
            "overlay": bool(placement.overlay),
            "absolute": bool(placement.absolute),
        })
    out.append(result)
print(json.dumps(out))
`

// roApplyStyles applies a style spec to Go styles. It is the counterpart of
// apply_styles in roLayoutOracleScript.
func roApplyStyles(t *testing.T, styles *txcss.Styles, spec roStyleSpec) {
	t.Helper()
	keys := make([]string, 0, len(spec))
	for key := range spec {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := spec[key]
		var err error
		switch key {
		case "width":
			err = styles.SetWidth(value)
		case "height":
			err = styles.SetHeight(value)
		case "min_width":
			err = styles.SetMinWidth(value)
		case "min_height":
			err = styles.SetMinHeight(value)
		case "max_width":
			err = styles.SetMaxWidth(value)
		case "max_height":
			err = styles.SetMaxHeight(value)
		case "margin":
			err = styles.SetMargin(roStyleSpacing(value))
		case "padding":
			err = styles.SetPadding(roStyleSpacing(value))
		case "border":
			err = styles.SetBorder(roStyleBorder(t, value))
		case "outline":
			err = styles.SetOutline(roStyleBorder(t, value))
		case "overlay":
			err = styles.SetOverlay(roStyleString(value))
		case "position":
			err = styles.SetPosition(roStyleString(value))
		case "offset":
			if items, ok := value.([]int); ok && len(items) == 2 {
				err = styles.SetOffset(txgeom.Offset{X: items[0], Y: items[1]})
			} else {
				err = styles.SetOffset(value)
			}
		case "grid_rows":
			err = styles.SetGridRows(roStyleString(value))
		case "grid_columns":
			err = styles.SetGridColumns(roStyleString(value))
		case "grid_size_columns":
			err = styles.SetGridSizeColumns(roStyleInt(value))
		case "grid_size_rows":
			err = styles.SetGridSizeRows(roStyleInt(value))
		case "grid_gutter_horizontal":
			err = styles.SetGridGutterHorizontal(roStyleInt(value))
		case "grid_gutter_vertical":
			err = styles.SetGridGutterVertical(roStyleInt(value))
		case "column_span":
			err = styles.SetColumnSpan(roStyleInt(value))
		case "row_span":
			err = styles.SetRowSpan(roStyleInt(value))
		case "color":
			err = styles.SetColor(value)
		case "background":
			err = styles.SetBackground(value)
		case "keyline":
			err = styles.SetKeyline(value)
		default:
			t.Fatalf("roApplyStyles: unsupported style property %q", key)
		}
		if err != nil {
			t.Fatalf("roApplyStyles: %s = %v: %v", key, value, err)
		}
	}
}

func roStyleString(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func roStyleInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	}
	return 0
}

func roStyleSpacing(value any) any {
	switch typed := value.(type) {
	case []int:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = item
		}
		return items
	case int:
		return typed
	}
	return value
}

func roStyleBorder(t *testing.T, value any) txcsstypes.EdgeStyle {
	t.Helper()
	parts, ok := value.([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("roStyleBorder: expected [edge, color], got %#v", value)
	}
	edge := txcsstypes.EdgeType(roStyleString(parts[0]))
	var color txcolor.Color
	if parts[1] != nil {
		parsed, err := txcolor.ParseColor(roStyleString(parts[1]))
		if err != nil {
			t.Fatalf("roStyleBorder: parse color %v: %v", parts[1], err)
		}
		color = parsed
	}
	return txcsstypes.EdgeStyle{Edge: edge, Color: color}
}

// roBuildLayoutWidget builds a fake widget for layout tests from a spec.
func roBuildLayoutWidget(t *testing.T, spec roWidgetSpec) *ltWidget {
	t.Helper()
	base := txcss.NewStyles()
	roApplyStyles(t, base, spec.Styles)
	widget := ltNewWidget(spec.Name, base, txcss.NewStyles())
	if spec.ContentWidth != nil {
		value := *spec.ContentWidth
		widget.GetContentWidthFn = func(container, viewport txgeom.Size) int { return value }
	}
	if spec.ContentHeight != nil {
		value := *spec.ContentHeight
		widget.GetContentHeightFn = func(container, viewport txgeom.Size, width int) int { return value }
	}
	return widget
}

func roIntPtr(value int) *int { return &value }

func roLayoutCases() []roArrangeCase {
	return []roArrangeCase{
		{
			Name:   "vertical/basic",
			Layout: "vertical",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "c1", Styles: roStyleSpec{"width": 10, "height": 5, "margin": 1, "padding": 1, "border": []any{"solid", "red"}}},
				{Name: "c2", Styles: roStyleSpec{"height": "2fr", "margin": []int{2, 0, 1, 0}}},
				{Name: "c3", Styles: roStyleSpec{"height": "auto", "margin": []int{0, 1, 0, 1}}, ContentHeight: roIntPtr(3)},
				{Name: "c4", Styles: roStyleSpec{"height": 4, "overlay": "screen"}},
				{Name: "c5", Styles: roStyleSpec{"height": 3, "position": "absolute", "offset": []int{2, 3}}},
			},
			Width: 80, Height: 24, Greedy: true,
		},
		{
			Name:   "vertical/margins-collapse",
			Layout: "vertical",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "a", Styles: roStyleSpec{"height": 2, "margin": []int{1, 2, 3, 4}}},
				{Name: "b", Styles: roStyleSpec{"height": "1fr", "margin": []int{2, 1, 1, 3}}},
				{Name: "c", Styles: roStyleSpec{"height": 2, "margin": []int{5, 0, 0, 0}}},
			},
			Width: 80, Height: 24, Greedy: true,
		},
		{
			Name:   "vertical/fr-not-greedy",
			Layout: "vertical",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "fa", Styles: roStyleSpec{"height": "1fr", "margin": 1}},
				{Name: "fb", Styles: roStyleSpec{"height": "1fr"}},
			},
			Width: 80, Height: 24, Greedy: false,
		},
		{
			Name:   "vertical/fr-greedy",
			Layout: "vertical",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "fa", Styles: roStyleSpec{"height": "1fr", "margin": 1}},
				{Name: "fb", Styles: roStyleSpec{"height": "1fr"}},
			},
			Width: 80, Height: 24, Greedy: true,
		},
		{
			Name:   "vertical/percent-and-minmax",
			Layout: "vertical",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "p1", Styles: roStyleSpec{"height": "50%", "min_height": 4, "max_height": 8}},
				{Name: "p2", Styles: roStyleSpec{"height": "1fr", "padding": []int{1, 2, 1, 2}}},
			},
			Width: 60, Height: 20, Greedy: true,
		},
		{
			Name:   "horizontal/basic",
			Layout: "horizontal",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "c1", Styles: roStyleSpec{"width": 10, "height": 5, "margin": 1}},
				{Name: "c2", Styles: roStyleSpec{"width": "2fr", "margin": []int{2, 0, 1, 3}}},
				{Name: "c3", Styles: roStyleSpec{"width": "auto", "margin": []int{0, 1, 0, 1}}, ContentWidth: roIntPtr(6)},
				{Name: "c4", Styles: roStyleSpec{"width": 4, "overlay": "screen"}},
				{Name: "c5", Styles: roStyleSpec{"width": 3, "position": "absolute", "offset": []int{2, 3}}},
			},
			Width: 80, Height: 24, Greedy: true,
		},
		{
			Name:   "horizontal/fixed-widths",
			Layout: "horizontal",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "w1", Styles: roStyleSpec{"width": 4}},
				{Name: "w2", Styles: roStyleSpec{"width": 6}},
				{Name: "w3", Styles: roStyleSpec{"width": 5}},
			},
			Width: 80, Height: 24, Greedy: true,
		},
		{
			Name:   "horizontal/percent-and-greedy-false",
			Layout: "horizontal",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "h1", Styles: roStyleSpec{"width": "25%", "margin": []int{0, 1, 0, 1}}},
				{Name: "h2", Styles: roStyleSpec{"width": "1fr"}},
				{Name: "h3", Styles: roStyleSpec{"width": "2fr"}},
			},
			Width: 40, Height: 10, Greedy: false,
		},
		{
			Name:   "grid/default-rows",
			Layout: "grid",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "a", Styles: roStyleSpec{"height": 2}},
				{Name: "b", Styles: roStyleSpec{"height": 2}},
				{Name: "c", Styles: roStyleSpec{"height": 2}},
			},
			Width: 80, Height: 24, Greedy: true,
		},
		{
			Name:   "grid/3x3-rows",
			Layout: "grid",
			Parent: roWidgetSpec{Name: "parent", Styles: roStyleSpec{"grid_size_columns": 3, "grid_rows": "1 2 3"}},
			Children: []roWidgetSpec{
				{Name: "c0"}, {Name: "c1"}, {Name: "c2"}, {Name: "c3"},
				{Name: "c4"}, {Name: "c5"}, {Name: "c6"},
			},
			Width: 30, Height: 10, Greedy: true,
		},
		{
			Name:   "grid/spans",
			Layout: "grid",
			Parent: roWidgetSpec{Name: "parent", Styles: roStyleSpec{"grid_size_columns": 3, "grid_rows": "1 2", "grid_columns": "5 10 15"}},
			Children: []roWidgetSpec{
				{Name: "c0", Styles: roStyleSpec{"column_span": 2, "row_span": 2}},
				{Name: "c1"}, {Name: "c2"}, {Name: "c3"},
			},
			Width: 30, Height: 10, Greedy: true,
		},
		{
			Name:   "grid/gutter",
			Layout: "grid",
			Parent: roWidgetSpec{Name: "parent", Styles: roStyleSpec{
				"grid_size_columns": 2, "grid_rows": "1 1", "grid_columns": "1fr 1fr",
				"grid_gutter_horizontal": 1, "grid_gutter_vertical": 2,
			}},
			Children: []roWidgetSpec{
				{Name: "g0", Styles: roStyleSpec{"height": 2}},
				{Name: "g1", Styles: roStyleSpec{"height": 2}},
				{Name: "g2", Styles: roStyleSpec{"height": 2}},
			},
			Width: 21, Height: 10, Greedy: true,
		},
		{
			Name:   "grid/auto-rows-with-content-height",
			Layout: "grid",
			Parent: roWidgetSpec{Name: "parent", Styles: roStyleSpec{"grid_size_columns": 2}},
			Children: []roWidgetSpec{
				{Name: "a0", ContentHeight: roIntPtr(2)},
				{Name: "a1", ContentHeight: roIntPtr(4)},
				{Name: "a2", ContentHeight: roIntPtr(3)},
			},
			Width: 20, Height: 10, Greedy: true,
		},
		{
			Name:   "stream/basic",
			Layout: "stream",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "c0", Styles: roStyleSpec{"margin": []int{1, 0, 1, 0}, "padding": 1}, ContentHeight: roIntPtr(3)},
				{Name: "c1", Styles: roStyleSpec{"margin": []int{2, 1, 0, 1}}, ContentHeight: roIntPtr(2)},
				{Name: "c2", Styles: roStyleSpec{"max_height": 4}, ContentHeight: roIntPtr(10)},
				{Name: "c3", Styles: roStyleSpec{"min_height": 5}, ContentHeight: roIntPtr(2)},
			},
			Width: 40, Height: 20, Greedy: true,
		},
		{
			Name:   "stream/margin-collapse",
			Layout: "stream",
			Parent: roWidgetSpec{Name: "parent"},
			Children: []roWidgetSpec{
				{Name: "s0", Styles: roStyleSpec{"margin": []int{0, 2, 3, 1}}, ContentHeight: roIntPtr(1)},
				{Name: "s1", Styles: roStyleSpec{"margin": []int{2, 0, 0, 0}}, ContentHeight: roIntPtr(2)},
				{Name: "s2", Styles: roStyleSpec{"margin": []int{1, 3, 4, 2}, "max_height": 2}, ContentHeight: roIntPtr(5)},
			},
			Width: 30, Height: 12, Greedy: true,
		},
	}
}

func TestRuntimeLayoutArrangeOracle(t *testing.T) {
	cases := roLayoutCases()
	want := oracleCall[[][]roPlacement](t, roLayoutOracleScript, cases)
	if len(want) != len(cases) {
		t.Fatalf("oracle returned %d results for %d cases", len(want), len(cases))
	}
	for caseIndex, testCase := range cases {
		t.Run(testCase.Name, func(t *testing.T) {
			app := &ltApp{
				Size:         txgeom.Size{Width: testCase.Width, Height: testCase.Height},
				ViewportSize: txgeom.Size{Width: testCase.Width, Height: testCase.Height},
			}
			screen := &ltScreen{layoutWidgets: map[any]map[any]struct{}{}}
			parent := roBuildLayoutWidget(t, testCase.Parent)
			parent.AppField = app
			parent.ScreenField = screen
			children := make([]any, len(testCase.Children))
			for index, spec := range testCase.Children {
				child := roBuildLayoutWidget(t, spec)
				child.AppField = app
				child.ScreenField = screen
				child.ParentField = parent
				children[index] = child
			}
			layout, err := GetLayout(testCase.Layout)
			if err != nil {
				t.Fatalf("GetLayout(%q): %v", testCase.Layout, err)
			}
			placements, err := layout.Arrange(parent, children, txgeom.Size{Width: testCase.Width, Height: testCase.Height}, testCase.Greedy)
			if err != nil {
				t.Fatalf("Arrange: %v", err)
			}
			expected := want[caseIndex]
			if len(placements) != len(expected) {
				t.Fatalf("got %d placements, oracle has %d:\n got: %+v\nwant: %+v", len(placements), len(expected), placements, expected)
			}
			for index, placement := range placements {
				got := roPlacement{
					Name:     testCase.Children[index].Name,
					Region:   [4]int{placement.Region.X, placement.Region.Y, placement.Region.Width, placement.Region.Height},
					Offset:   [2]int{placement.Offset.X, placement.Offset.Y},
					Margin:   [4]int{placement.Margin.Top, placement.Margin.Right, placement.Margin.Bottom, placement.Margin.Left},
					Order:    placement.Order,
					Fixed:    placement.Fixed,
					Overlay:  placement.Overlay,
					Absolute: placement.Absolute,
				}
				if got != expected[index] {
					t.Errorf("placement %d mismatch:\n got: %+v\nwant: %+v", index, got, expected[index])
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// StylesCache render oracle (border / padding / title / crop / opacity)
// ---------------------------------------------------------------------------

type roBorderLabelSpec struct {
	Text       string `json:"text"`
	Color      string `json:"color"`
	Background string `json:"background"`
	Style      string `json:"style"`
}

type roStylesCacheCase struct {
	Name           string             `json:"name"`
	Styles         roStyleSpec        `json:"styles,omitempty"`
	Width          int                `json:"width"`
	Height         int                `json:"height"`
	BaseBackground string             `json:"base_background"`
	Background     string             `json:"background"`
	ContentLines   []string           `json:"content_lines"`
	ContentBold    bool               `json:"content_bold"`
	ContentSize    *[2]int            `json:"content_size,omitempty"`
	Padding        *[4]int            `json:"padding,omitempty"`
	Crop           *[4]int            `json:"crop,omitempty"`
	Opacity        *float64           `json:"opacity,omitempty"`
	Title          *roBorderLabelSpec `json:"title,omitempty"`
	Subtitle       *roBorderLabelSpec `json:"subtitle,omitempty"`
}

type roStyleSegment struct {
	Text  string `json:"text"`
	Style string `json:"style"`
}

const roStylesCacheOracleScript = roPythonPrelude + `
import json
from rich.segment import Segment
from rich.style import Style as RichStyle
from textual.widget import Widget
from textual._styles_cache import StylesCache
from textual.strip import Strip
from textual.color import Color
from textual.style import Style
from textual.content import Content
from textual.geometry import Size, Region, Spacing

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def apply_styles(widget, spec):
    for key, value in (spec or {}).items():
        if key == "border" or key == "outline":
            value = tuple(value)
        elif key in ("margin", "padding", "offset"):
            if isinstance(value, list):
                value = tuple(value)
        setattr(widget.styles.base, key, value)

def label(spec):
    if spec is None:
        return None
    return (
        Content(spec["text"]),
        Color.parse(spec["color"]),
        Color.parse(spec["background"]),
        Style.parse(spec["style"]),
    )

out = []
for case in data:
    widget = Widget()
    apply_styles(widget, case.get("styles"))
    lines = case.get("content_lines", [])
    content_style = RichStyle(bold=True) if case.get("content_bold") else RichStyle()
    def render_line(y, lines=lines, content_style=content_style):
        if 0 <= y < len(lines):
            return Strip([Segment(lines[y], content_style)])
        return Strip([])
    content_size = case.get("content_size")
    padding = case.get("padding")
    crop = case.get("crop")
    cache = StylesCache()
    strips = cache.render(
        widget.styles,
        size=Size(case["width"], case["height"]),
        base_background=Color.parse(case["base_background"]),
        background=Color.parse(case["background"]),
        render_content_line=render_line,
        filters=[],
        border_title=label(case.get("title")),
        border_subtitle=label(case.get("subtitle")),
        content_size=None if content_size is None else Size(*content_size),
        padding=None if padding is None else Spacing(*padding),
        crop=None if crop is None else Region(*crop),
        opacity=1.0 if case.get("opacity") is None else case["opacity"],
    )
    rendered = []
    for strip in strips:
        rendered.append([{"text": seg.text, "style": str(seg.style)} for seg in strip])
    out.append(rendered)
print(json.dumps(out))
`

func roStylesCacheCases() []roStylesCacheCase {
	half := 0.5
	return []roStylesCacheCase{
		{
			Name:           "border",
			Styles:         roStyleSpec{"border": []any{"heavy", "white"}},
			Width:          5,
			Height:         5,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"foo", "bar", "baz"},
			ContentBold:    true,
			ContentSize:    &[2]int{3, 3},
		},
		{
			Name:           "padding",
			Styles:         roStyleSpec{"padding": 1},
			Width:          5,
			Height:         5,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"foo", "bar", "baz"},
			ContentBold:    true,
			ContentSize:    &[2]int{3, 3},
		},
		{
			Name:           "border-padding-title-subtitle",
			Styles:         roStyleSpec{"padding": 1, "border": []any{"round", "white"}},
			Width:          21,
			Height:         9,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"alpha", "beta", "gamma"},
			ContentBold:    true,
			ContentSize:    &[2]int{15, 5},
			Title:          &roBorderLabelSpec{Text: "Title", Color: "white", Background: "red", Style: "bold"},
			Subtitle:       &roBorderLabelSpec{Text: "sub", Color: "yellow", Background: "blue", Style: "italic"},
		},
		{
			Name:           "outline",
			Styles:         roStyleSpec{"outline": []any{"heavy", "white"}},
			Width:          3,
			Height:         3,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"a"},
			ContentSize:    &[2]int{3, 3},
		},
		{
			Name:           "crop-inner",
			Styles:         roStyleSpec{"padding": 1, "border": []any{"heavy", "white"}},
			Width:          7,
			Height:         7,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"foo", "bar", "baz"},
			ContentBold:    true,
			ContentSize:    &[2]int{3, 3},
			Crop:           &[4]int{2, 2, 3, 3},
		},
		{
			Name:           "crop-border",
			Styles:         roStyleSpec{"padding": 1, "border": []any{"heavy", "white"}},
			Width:          9,
			Height:         9,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"foo", "bar", "baz"},
			ContentBold:    true,
			ContentSize:    &[2]int{3, 3},
			Crop:           &[4]int{1, 1, 6, 6},
		},
		{
			Name:           "dashed-border-colors",
			Styles:         roStyleSpec{"border": []any{"dashed", "#ff8800"}, "background": "#102030", "color": "#ffee00"},
			Width:          8,
			Height:         6,
			BaseBackground: "#000000",
			Background:     "#102030",
			ContentLines:   []string{"hello", "world"},
			ContentSize:    &[2]int{6, 4},
		},
		{
			Name:           "opacity",
			Styles:         roStyleSpec{"border": []any{"solid", "white"}, "background": "red"},
			Width:          6,
			Height:         4,
			BaseBackground: "blue",
			Background:     "red",
			ContentLines:   []string{"hi"},
			ContentSize:    &[2]int{4, 2},
			Opacity:        &half,
		},
		{
			Name:           "padding-override",
			Styles:         roStyleSpec{"border": []any{"heavy", "white"}},
			Width:          9,
			Height:         7,
			BaseBackground: "blue",
			Background:     "green",
			ContentLines:   []string{"foo", "bar"},
			ContentBold:    true,
			ContentSize:    &[2]int{3, 3},
			Padding:        &[4]int{1, 2, 1, 2},
		},
	}
}

func roParseColorOrFail(t *testing.T, text string) txcolor.Color {
	t.Helper()
	color, err := txcolor.ParseColor(text)
	if err != nil {
		t.Fatalf("ParseColor(%q): %v", text, err)
	}
	return color
}

func roBorderLabelFromSpec(t *testing.T, spec *roBorderLabelSpec) *BorderLabelInfo {
	t.Helper()
	if spec == nil {
		return nil
	}
	style, err := ParseStyle(spec.Style)
	if err != nil {
		t.Fatalf("ParseStyle(%q): %v", spec.Style, err)
	}
	return &BorderLabelInfo{
		Content:    NewContent(spec.Text),
		Color:      roParseColorOrFail(t, spec.Color),
		Background: roParseColorOrFail(t, spec.Background),
		Style:      style,
	}
}

func roStripSegments(strips []*txrender.Strip) [][]roStyleSegment {
	result := make([][]roStyleSegment, len(strips))
	for lineIndex, strip := range strips {
		segments := make([]roStyleSegment, 0, len(strip.Segments))
		for _, segment := range strip.Segments {
			segments = append(segments, roStyleSegment{Text: segment.Text, Style: segment.Style.String()})
		}
		result[lineIndex] = segments
	}
	return result
}

func TestRuntimeStylesCacheRenderOracle(t *testing.T) {
	cases := roStylesCacheCases()
	want := oracleCall[[][][]roStyleSegment](t, roStylesCacheOracleScript, cases)
	if len(want) != len(cases) {
		t.Fatalf("oracle returned %d results for %d cases", len(want), len(cases))
	}
	for caseIndex, testCase := range cases {
		t.Run(testCase.Name, func(t *testing.T) {
			base := txcss.NewStyles()
			roApplyStyles(t, base, testCase.Styles)
			renderStyles := txcss.NewRenderStyles(nil, base, txcss.NewStyles())

			contentBold, err := richstyle.ParseStyle("bold")
			if err != nil {
				t.Fatalf("ParseStyle bold: %v", err)
			}
			renderContentLine := func(y int) *txrender.Strip {
				if y >= 0 && y < len(testCase.ContentLines) {
					style := richstyle.Style{}
					if testCase.ContentBold {
						style = contentBold
					}
					return txrender.NewStrip([]richcore.Segment{{Text: testCase.ContentLines[y], Style: &style}})
				}
				return txrender.NewStrip(nil)
			}

			options := []StylesCacheRenderOption{}
			if testCase.ContentSize != nil {
				options = append(options, WithStylesCacheContentSize(txgeom.Size{Width: testCase.ContentSize[0], Height: testCase.ContentSize[1]}))
			}
			if testCase.Padding != nil {
				p := testCase.Padding
				options = append(options, WithStylesCachePadding(txgeom.Spacing{Top: p[0], Right: p[1], Bottom: p[2], Left: p[3]}))
			}
			if testCase.Crop != nil {
				c := testCase.Crop
				options = append(options, WithStylesCacheCrop(txgeom.Region{X: c[0], Y: c[1], Width: c[2], Height: c[3]}))
			}
			if testCase.Opacity != nil {
				options = append(options, WithStylesCacheOpacity(*testCase.Opacity))
			}

			cache := NewStylesCache()
			strips, err := cache.Render(
				renderStyles,
				txgeom.Size{Width: testCase.Width, Height: testCase.Height},
				roParseColorOrFail(t, testCase.BaseBackground),
				roParseColorOrFail(t, testCase.Background),
				renderContentLine,
				nil,
				roBorderLabelFromSpec(t, testCase.Title),
				roBorderLabelFromSpec(t, testCase.Subtitle),
				options...,
			)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			got := roStripSegments(strips)
			expected := want[caseIndex]
			if len(got) != len(expected) {
				t.Fatalf("got %d lines, oracle has %d:\n got: %+v\nwant: %+v", len(got), len(expected), got, expected)
			}
			for lineIndex := range expected {
				if len(got[lineIndex]) != len(expected[lineIndex]) {
					t.Errorf("line %d: got %d segments, oracle has %d:\n got: %+v\nwant: %+v", lineIndex, len(got[lineIndex]), len(expected[lineIndex]), got[lineIndex], expected[lineIndex])
					continue
				}
				for segmentIndex := range expected[lineIndex] {
					if got[lineIndex][segmentIndex] != expected[lineIndex][segmentIndex] {
						t.Errorf("line %d segment %d mismatch:\n got: %+v\nwant: %+v", lineIndex, segmentIndex, got[lineIndex][segmentIndex], expected[lineIndex][segmentIndex])
					}
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// App / compositor / headless run oracle
// ---------------------------------------------------------------------------

const roAppScrollCSS = `
Screen { layout: vertical; }
#root { height: 1fr; overflow-y: scroll; overflow-x: hidden; background: #102030; }
#a { width: 10; height: 5; background: red; border: heavy white; }
#b { width: 20; height: 3; color: blue; }
`

const roAppNestedCSS = `
Screen { layout: vertical; }
#root { width: 100%; height: 100%; layout: vertical; overflow: hidden hidden; }
#top { width: 100%; height: 3; }
#topA { width: 10; height: 3; background: red; border: solid white; }
#topB { width: 1fr; height: 3; background: green; color: yellow; }
#mid { width: 100%; height: 1fr; layout: grid; grid-size-columns: 2; grid-rows: 1fr 1fr; }
#g1 { background: blue; }
#g2 { background: magenta; }
#g3 { background: cyan; }
#g4 { background: yellow; color: black; }
#foot { width: 100%; height: 2; color: white; background: #222222; }
`

const roAppCounterCSS = `
Screen { layout: vertical; }
#box { width: 24; height: 5; border: round green; background: #123456; }
#title { width: 100%; height: 1; color: yellow; background: #444444; }
#msg { width: 100%; height: 1; color: white; }
`

type roTextWidget struct {
	Widget
	text string
}

func (w *roTextWidget) Init(owner any, options ...WidgetOption) {
	w.Widget.Init(owner, options...)
}

func (w *roTextWidget) Render() any {
	return richcore.NewText(w.text)
}

type roVerticalWidget struct {
	Vertical
	children []any
}

func (w *roVerticalWidget) Compose() []any { return w.children }

type roHorizontalWidget struct {
	Horizontal
	children []any
}

func (w *roHorizontalWidget) Compose() []any { return w.children }

type roGridWidget struct {
	Grid
	children []any
}

func (w *roGridWidget) Compose() []any { return w.children }

func roText(text, id string) *roTextWidget {
	widget := &roTextWidget{text: text}
	widget.Widget.Init(widget, WithID(id))
	return widget
}

func roVertical(id string, children ...any) *roVerticalWidget {
	widget := &roVerticalWidget{children: children}
	widget.Init(widget, WithID(id))
	return widget
}

func roHorizontal(id string, children ...any) *roHorizontalWidget {
	widget := &roHorizontalWidget{children: children}
	widget.Init(widget, WithID(id))
	return widget
}

func roGrid(id string, children ...any) *roGridWidget {
	widget := &roGridWidget{children: children}
	widget.Init(widget, WithID(id))
	return widget
}

type roScenarioApp struct {
	App
	scope      string
	count      int
	mountCount int
	title      *roTextWidget
	msg        *roTextWidget
}

func (a *roScenarioApp) Compose() []any {
	switch a.scope {
	case "scroll":
		return []any{roVertical("root", roText("AAAAA", "a"), roText("BB", "b"))}
	case "nested":
		return []any{roVertical("root",
			roHorizontal("top", roText("LEFT", "topA"), roText("RIGHT", "topB")),
			roGrid("mid", roText("one", "g1"), roText("two", "g2"), roText("three", "g3"), roText("four", "g4")),
			roText("FOOT", "foot"),
		)}
	case "counter":
		a.title = roText("Ready", "title")
		a.msg = roText("Count 0", "msg")
		return []any{roVertical("box", a.title, a.msg)}
	}
	return nil
}

func (a *roScenarioApp) OnMount(event *Mount) {
	if a.scope == "counter" && a.title != nil {
		a.mountCount++
		a.title.text = "Mounted"
		a.title.Refresh()
	}
}

func (a *roScenarioApp) OnKey(event *Key) {
	if a.scope == "counter" && event != nil && event.Key == "space" && a.msg != nil {
		a.count++
		a.msg.text = fmt.Sprintf("Count %d", a.count)
		a.msg.Refresh()
	}
}

func roAppCSS(scope string) string {
	switch scope {
	case "scroll":
		return roAppScrollCSS
	case "nested":
		return roAppNestedCSS
	case "counter":
		return roAppCounterCSS
	}
	return ""
}

type roMapEntry struct {
	Name          string   `json:"name"`
	Region        [4]int   `json:"region"`
	Order         [][3]int `json:"order"`
	Clip          [4]int   `json:"clip"`
	VirtualSize   [2]int   `json:"virtual_size"`
	ContainerSize [2]int   `json:"container_size"`
	VirtualRegion [4]int   `json:"virtual_region"`
	DockGutter    [4]int   `json:"dock_gutter"`
}

type roAppResult struct {
	Map        []roMapEntry `json:"map"`
	Visible    []string     `json:"visible"`
	Text       string       `json:"text"`
	Styled     string       `json:"styled"`
	SVG        string       `json:"svg"`
	Count      int          `json:"count,omitempty"`
	MountCount int          `json:"mount_count,omitempty"`
}

func roRegionArray(region txgeom.Region) [4]int {
	return [4]int{region.X, region.Y, region.Width, region.Height}
}

func roSizeArray(size txgeom.Size) [2]int {
	return [2]int{size.Width, size.Height}
}

func roSpacingArray(spacing txgeom.Spacing) [4]int {
	return [4]int{spacing.Top, spacing.Right, spacing.Bottom, spacing.Left}
}

func roWidgetDisplayName(widget any) string {
	if _, ok := widget.(*ScrollBar); ok {
		return "ScrollBar"
	}
	if node := domNodeOf(widget); node != nil && node.id != "" {
		return node.id
	}
	return fmt.Sprintf("%T", widget)
}

func roStyledExportText(compositor *Compositor, app *App, size txgeom.Size) (string, error) {
	update, err := compositor.RenderUpdate(true, app.BackgroundScreens(), false)
	if err != nil {
		return "", err
	}
	console := richconsole.NewConsole(
		richconsole.WithWidth(size.Width),
		richconsole.WithHeight(size.Height),
		richconsole.WithFile(&bytes.Buffer{}),
		richconsole.WithForceTerminal(true),
		richconsole.WithColorSystem("truecolor"),
		richconsole.WithRecord(true),
		richconsole.WithLegacyWindows(false),
		richconsole.WithSafeBox(false),
	)
	console.Print(update)
	return console.ExportText(richconsole.WithExportTextClear(true), richconsole.WithExportTextStyles(true)), nil
}

func roRunAppScenario(t *testing.T, scope string, size txgeom.Size) roAppResult {
	t.Helper()
	app := &roScenarioApp{scope: scope}
	app.Init(app, WithAppCSS(roAppCSS(scope)))
	var result roAppResult
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if scope == "counter" {
			if err := pilot.Press("space", "space", "x"); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
		}
		screen := app.Screen()
		// Read the compositor and export text on the screen's message pump so
		// the snapshot cannot race with the screen's update timer.
		var snapshotErr error
		if err := pilot.runOnScreenPump(screen, func() {
			compositor, ok := appScreenCompositor(screen).(*Compositor)
			if !ok {
				snapshotErr = fmt.Errorf("screen compositor type = %T", appScreenCompositor(screen))
				return
			}
			full, err := compositor.FullMap()
			if err != nil {
				snapshotErr = err
				return
			}
			entries := make([]roMapEntry, 0, full.Len())
			for _, entry := range full.Entries() {
				geometry := entry.Geometry
				order := make([][3]int, len(geometry.Order))
				copy(order, geometry.Order)
				entries = append(entries, roMapEntry{
					Name:          roWidgetDisplayName(entry.Widget),
					Region:        roRegionArray(geometry.Region),
					Order:         order,
					Clip:          roRegionArray(geometry.Clip),
					VirtualSize:   roSizeArray(geometry.VirtualSize),
					ContainerSize: roSizeArray(geometry.ContainerSize),
					VirtualRegion: roRegionArray(geometry.VirtualRegion),
					DockGutter:    roSpacingArray(geometry.DockGutter),
				})
			}
			visibleWidgets := compositor.VisibleWidgets().Widgets()
			visible := make([]string, 0, len(visibleWidgets))
			for _, widget := range visibleWidgets {
				visible = append(visible, roWidgetDisplayName(widget))
			}
			styled, err := roStyledExportText(compositor, &app.App, size)
			if err != nil {
				snapshotErr = err
				return
			}
			result = roAppResult{
				Map:        entries,
				Visible:    visible,
				Text:       app.ExportText(),
				Styled:     styled,
				SVG:        app.ExportScreenshot("Test", false),
				Count:      app.count,
				MountCount: app.mountCount,
			}
		}); err != nil {
			return err
		}
		if snapshotErr != nil {
			return snapshotErr
		}
		app.Exit(nil)
		return nil
	}, WithRunTestSize(size.Width, size.Height))
	if err != nil {
		t.Fatalf("RunTest(%s): %v", scope, err)
	}
	if !app.IsExit() {
		t.Errorf("app is not marked exited after Exit")
	}
	return result
}

func roNormalizeSVG(svg string) string {
	return regexp.MustCompile(`terminal-\d+`).ReplaceAllString(svg, "terminal-X")
}

func roFirstDifference(got, want string) string {
	limit := len(got)
	if len(want) < limit {
		limit = len(want)
	}
	index := -1
	for i := 0; i < limit; i++ {
		if got[i] != want[i] {
			index = i
			break
		}
	}
	if index < 0 {
		if len(got) == len(want) {
			return "equal"
		}
		index = limit
	}
	start := max(0, index-60)
	endGot := min(len(got), index+60)
	endWant := min(len(want), index+60)
	return fmt.Sprintf("first difference at byte %d\n  got : %q\n  want: %q", index, got[start:endGot], want[start:endWant])
}

const roAppOracleScript = `import sys, types
try:
    import platformdirs
except Exception:
    _pd = types.ModuleType("platformdirs")
    _pd.user_downloads_path = lambda *a, **k: "."
    _pd.user_documents_dir = lambda *a, **k: "."
    _pd.user_data_dir = lambda *a, **k: "."
    _pd.user_cache_dir = lambda *a, **k: "."
    _pd.user_config_dir = lambda *a, **k: "."
    sys.modules["platformdirs"] = _pd
import asyncio, io, json
from rich.console import Console
from textual.app import App, ComposeResult
from textual.widget import Widget
from textual.containers import Vertical, Horizontal, Grid

class Box(Widget):
    def __init__(self, label, **kw):
        super().__init__(**kw); self.label = label
    def render(self): return self.label

SCROLL_CSS = """
Screen { layout: vertical; }
#root { height: 1fr; overflow-y: scroll; overflow-x: hidden; background: #102030; }
#a { width: 10; height: 5; background: red; border: heavy white; }
#b { width: 20; height: 3; color: blue; }
"""
NESTED_CSS = """
Screen { layout: vertical; }
#root { width: 100%; height: 100%; layout: vertical; overflow: hidden hidden; }
#top { width: 100%; height: 3; }
#topA { width: 10; height: 3; background: red; border: solid white; }
#topB { width: 1fr; height: 3; background: green; color: yellow; }
#mid { width: 100%; height: 1fr; layout: grid; grid-size-columns: 2; grid-rows: 1fr 1fr; }
#g1 { background: blue; }
#g2 { background: magenta; }
#g3 { background: cyan; }
#g4 { background: yellow; color: black; }
#foot { width: 100%; height: 2; color: white; background: #222222; }
"""
COUNTER_CSS = """
Screen { layout: vertical; }
#box { width: 24; height: 5; border: round green; background: #123456; }
#title { width: 100%; height: 1; color: yellow; background: #444444; }
#msg { width: 100%; height: 1; color: white; }
"""

class ScrollApp(App):
    CSS = SCROLL_CSS
    def compose(self) -> ComposeResult:
        with Vertical(id="root"):
            yield Box("AAAAA", id="a")
            yield Box("BB", id="b")

class NestedApp(App):
    CSS = NESTED_CSS
    def compose(self) -> ComposeResult:
        with Vertical(id="root"):
            with Horizontal(id="top"):
                yield Box("LEFT", id="topA")
                yield Box("RIGHT", id="topB")
            with Grid(id="mid"):
                yield Box("one", id="g1")
                yield Box("two", id="g2")
                yield Box("three", id="g3")
                yield Box("four", id="g4")
            yield Box("FOOT", id="foot")

class CounterApp(App):
    CSS = COUNTER_CSS
    def __init__(self):
        super().__init__()
        self.count = 0
        self.mount_count = 0
    def compose(self) -> ComposeResult:
        with Vertical(id="box"):
            yield Box("Ready", id="title")
            yield Box("Count 0", id="msg")
    def on_mount(self):
        self.mount_count += 1
        title = self.query_one("#title", Box)
        title.label = "Mounted"
        title.refresh()
    def on_key(self, event):
        if event.key == "space":
            self.count += 1
            msg = self.query_one("#msg", Box)
            msg.label = f"Count {self.count}"
            msg.refresh()

def name_of(widget):
    return widget.id or type(widget).__name__

async def snapshot(app):
    comp = app.screen._compositor
    entries = []
    for widget, g in comp.full_map.items():
        entries.append({
            "name": name_of(widget),
            "region": list(g.region), "order": [[int(v) for v in o] for o in g.order], "clip": list(g.clip),
            "virtual_size": list(g.virtual_size), "container_size": list(g.container_size),
            "virtual_region": list(g.virtual_region), "dock_gutter": list(g.dock_gutter),
        })
    visible = [name_of(w) for w in comp.visible_widgets.keys()]
    update = comp.render_update(full=True, screen_stack=app._background_screens, simplify=False)
    def export(styles):
        console = Console(width=app.size.width, height=app.size.height, file=io.StringIO(), force_terminal=True,
                          color_system="truecolor", record=True, legacy_windows=False, safe_box=False)
        console.print(update)
        return console.export_text(clear=True, styles=styles)
    return {
        "map": entries, "visible": visible,
        "text": export(False), "styled": export(True),
        "svg": app.export_screenshot(title="Test"),
    }

async def run(name, size):
    if name == "scroll":
        app = ScrollApp()
    elif name == "nested":
        app = NestedApp()
    elif name == "counter":
        app = CounterApp()
    else:
        raise SystemExit("unknown scenario")
    async with app.run_test(size=size) as pilot:
        await pilot.pause()
        if name == "counter":
            await pilot.press("space", "space", "x")
            await pilot.pause()
        result = await snapshot(app)
        if name == "counter":
            result["count"] = app.count
            result["mount_count"] = app.mount_count
        app.exit()
    print(json.dumps(result))

scenario = json.loads(sys.stdin.buffer.read().decode("utf-8"))
asyncio.run(run(scenario["scenario"], tuple(scenario["size"])))
`

func TestRuntimeAppHeadlessOracle(t *testing.T) {
	scenarios := []struct {
		name  string
		scope string
	}{
		{"scroll-compositor", "scroll"},
		{"nested-containers", "nested"},
		{"counter-compose-css-mount-keys", "counter"},
	}
	size := txgeom.Size{Width: 40, Height: 12}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			want := oracleCall[roAppResult](t, roAppOracleScript, map[string]any{
				"scenario": scenario.scope,
				"size":     []int{size.Width, size.Height},
			})
			got := roRunAppScenario(t, scenario.scope, size)

			if len(got.Map) != len(want.Map) {
				t.Fatalf("full map has %d entries, oracle has %d:\n got: %+v\nwant: %+v", len(got.Map), len(want.Map), got.Map, want.Map)
			}
			for index := range want.Map {
				if !reflect.DeepEqual(got.Map[index], want.Map[index]) {
					t.Errorf("full map entry %d mismatch:\n got: %+v\nwant: %+v", index, got.Map[index], want.Map[index])
				}
			}
			if !reflect.DeepEqual(got.Visible, want.Visible) {
				t.Errorf("visible widgets order:\n got: %v\nwant: %v", got.Visible, want.Visible)
			}
			if got.Text != want.Text {
				t.Errorf("export text mismatch:\n%s", roFirstDifference(got.Text, want.Text))
			}
			if got.Styled != want.Styled {
				t.Errorf("styled export mismatch:\n%s", roFirstDifference(got.Styled, want.Styled))
			}
			if roNormalizeSVG(got.SVG) != roNormalizeSVG(want.SVG) {
				t.Errorf("screenshot SVG mismatch:\n%s", roFirstDifference(roNormalizeSVG(got.SVG), roNormalizeSVG(want.SVG)))
			}
			if got.Count != want.Count || got.MountCount != want.MountCount {
				t.Errorf("counter state = (count %d, mounts %d), want (%d, %d)", got.Count, got.MountCount, want.Count, want.MountCount)
			}
		})
	}
}

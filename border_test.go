package textual

// border_test.go tests the textual._border port against the Python textual
// implementation (ref/textual/src) used as a live oracle.

import (
	"encoding/json"
	"reflect"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

const borderOracleTablesScript = `
import json, sys
from textual._border import (
    BORDER_CHARS,
    BORDER_LOCATIONS,
    BORDER_TITLE_FLIP,
    BORDER_LABEL_LOCATIONS,
    INVISIBLE_EDGE_TYPES,
    INNER,
    OUTER,
    normalize_border_value,
)
from textual.color import Color

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
out = {
    "chars": {name: [list(row) for row in rows] for name, rows in BORDER_CHARS.items()},
    "locations": {name: [list(row) for row in rows] for name, rows in BORDER_LOCATIONS.items()},
    "title_flip": {name: list(flips) for name, flips in BORDER_TITLE_FLIP.items()},
    "label_locations": {name: list(loc) for name, loc in BORDER_LABEL_LOCATIONS.items()},
    "invisible": sorted(INVISIBLE_EDGE_TYPES),
    "inner": INNER,
    "outer": OUTER,
    "normalized": [
        [normalize_border_value((edge, Color.parse("#112233")))[0], normalize_border_value((edge, Color.parse("#112233")))[1].hex]
        for edge in data["edges"]
    ],
}
print(json.dumps(out))
`

func TestBorderTablesOracle(t *testing.T) {
	edges := []string{"", "ascii", "none", "hidden", "blank", "round", "solid", "thick", "block", "double", "dashed", "heavy", "inner", "outer", "hkey", "vkey", "tall", "tab", "panel", "wide"}
	result := oracleCall[struct {
		Chars          map[string][][]string `json:"chars"`
		Locations      map[string][][]int    `json:"locations"`
		TitleFlip      map[string][]bool     `json:"title_flip"`
		LabelLocations map[string][]int      `json:"label_locations"`
		Invisible      []string              `json:"invisible"`
		Inner          int                   `json:"inner"`
		Outer          int                   `json:"outer"`
		Normalized     [][2]any              `json:"normalized"`
	}](t, borderOracleTablesScript, map[string]any{"edges": edges})

	if BorderInner != result.Inner || BorderOuter != result.Outer {
		t.Errorf("INNER/OUTER = %d/%d, want %d/%d", BorderInner, BorderOuter, result.Inner, result.Outer)
	}

	if len(BorderChars) != len(result.Chars) {
		t.Errorf("len(BorderChars) = %d, want %d", len(BorderChars), len(result.Chars))
	}
	for name, wantRows := range result.Chars {
		gotRows, ok := BorderChars[txcsstypes.EdgeType(name)]
		if !ok {
			t.Errorf("BorderChars missing %q", name)
			continue
		}
		for row := 0; row < 3; row++ {
			for column := 0; column < 3; column++ {
				if gotRows[row][column] != wantRows[row][column] {
					t.Errorf("BorderChars[%q][%d][%d] = %q, want %q", name, row, column, gotRows[row][column], wantRows[row][column])
				}
			}
		}
	}

	if len(BorderLocations) != len(result.Locations) {
		t.Errorf("len(BorderLocations) = %d, want %d", len(BorderLocations), len(result.Locations))
	}
	for name, wantRows := range result.Locations {
		gotRows, ok := BorderLocations[txcsstypes.EdgeType(name)]
		if !ok {
			t.Errorf("BorderLocations missing %q", name)
			continue
		}
		for row := 0; row < 3; row++ {
			for column := 0; column < 3; column++ {
				if gotRows[row][column] != wantRows[row][column] {
					t.Errorf("BorderLocations[%q][%d][%d] = %d, want %d", name, row, column, gotRows[row][column], wantRows[row][column])
				}
			}
		}
	}

	if len(BorderTitleFlip) != len(result.TitleFlip) {
		t.Errorf("len(BorderTitleFlip) = %d, want %d", len(BorderTitleFlip), len(result.TitleFlip))
	}
	for name, wantFlips := range result.TitleFlip {
		gotFlips, ok := BorderTitleFlip[name]
		if !ok {
			t.Errorf("BorderTitleFlip missing %q", name)
			continue
		}
		if gotFlips[0] != wantFlips[0] || gotFlips[1] != wantFlips[1] {
			t.Errorf("BorderTitleFlip[%q] = %v, want %v", name, gotFlips, wantFlips)
		}
	}

	if len(BorderLabelLocations) != len(result.LabelLocations) {
		t.Errorf("len(BorderLabelLocations) = %d, want %d", len(BorderLabelLocations), len(result.LabelLocations))
	}
	for name, wantLoc := range result.LabelLocations {
		gotLoc, ok := BorderLabelLocations[txcsstypes.EdgeType(name)]
		if !ok {
			t.Errorf("BorderLabelLocations missing %q", name)
			continue
		}
		if gotLoc[0] != wantLoc[0] || gotLoc[1] != wantLoc[1] {
			t.Errorf("BorderLabelLocations[%q] = %v, want %v", name, gotLoc, wantLoc)
		}
	}

	if len(InvisibleEdgeTypes) != len(result.Invisible) {
		t.Errorf("len(InvisibleEdgeTypes) = %d, want %d", len(InvisibleEdgeTypes), len(result.Invisible))
	}
	for _, name := range result.Invisible {
		if _, ok := InvisibleEdgeTypes[txcsstypes.EdgeType(name)]; !ok {
			t.Errorf("InvisibleEdgeTypes missing %q", name)
		}
	}

	for index, edge := range edges {
		value := NormalizeBorderValue(BorderValue{Edge: txcsstypes.EdgeType(edge), Color: txcolor.NewColor(0x11, 0x22, 0x33)})
		wantEdge := result.Normalized[index][0].(string)
		if string(value.Edge) != wantEdge {
			t.Errorf("NormalizeBorderValue(%q).Edge = %q, want %q", edge, value.Edge, wantEdge)
		}
		if value.Color.Hex() != "#112233" {
			t.Errorf("NormalizeBorderValue(%q).Color = %s", edge, value.Color.Hex())
		}
	}
}

const borderGetBoxOracleScript = `
import io, json, sys
from rich.console import Console
from rich.segment import Segments
from textual._border import get_box
from textual.style import Style

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def render_segments(segments):
    console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
    with console.capture() as capture:
        console.print(Segments(list(segments)), end="")
    return capture.get()

out = []
for case in data["cases"]:
    box = get_box(case["name"], Style.parse(case["inner"]), Style.parse(case["outer"]), Style.parse(case["style"]))
    flat = [segment for row in box for segment in row]
    out.append({"text": [segment.text for segment in flat], "render": render_segments(flat)})
print(json.dumps(out))
`

func TestGetBoxOracle(t *testing.T) {
	type boxCase struct {
		Name  string `json:"name"`
		Inner string `json:"inner"`
		Outer string `json:"outer"`
		Style string `json:"style"`
	}
	names := []string{"", "ascii", "none", "hidden", "blank", "round", "solid", "thick", "block", "double", "dashed", "heavy", "inner", "outer", "hkey", "vkey", "tall", "tab", "panel", "wide"}
	styleCombos := [][3]string{
		{"on #112233", "on #445566", "bold red"},
		{"yellow on #112233", "on #445566", "italic"},
		{"", "on #445566", "red"},
		{"on #112233", "", "red"},
		{"", "", ""},
		{"green on blue", "white on black", "bold"},
	}
	cases := make([]boxCase, 0, len(names)*len(styleCombos))
	for _, name := range names {
		for _, combo := range styleCombos {
			cases = append(cases, boxCase{Name: name, Inner: combo[0], Outer: combo[1], Style: combo[2]})
		}
	}
	result := oracleCall[[]struct {
		Text   []string `json:"text"`
		Render string   `json:"render"`
	}](t, borderGetBoxOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		inner, err := ParseStyle(c.Inner)
		if err != nil {
			t.Fatalf("parse inner: %v", err)
		}
		outer, err := ParseStyle(c.Outer)
		if err != nil {
			t.Fatalf("parse outer: %v", err)
		}
		style, err := ParseStyle(c.Style)
		if err != nil {
			t.Fatalf("parse style: %v", err)
		}
		box := GetBox(txcsstypes.EdgeType(c.Name), inner, outer, style)
		flat := make([]richcore.Segment, 0, 9)
		texts := make([]string, 0, 9)
		for row := 0; row < 3; row++ {
			for column := 0; column < 3; column++ {
				flat = append(flat, box[row][column])
				texts = append(texts, box[row][column].Text)
			}
		}
		if !reflect.DeepEqual(texts, result[index].Text) {
			t.Errorf("case %d (%+v): texts = %v, want %v", index, c, texts, result[index].Text)
		}
		got := renderablesRender(richcore.NewSegments(flat))
		if got != result[index].Render {
			t.Errorf("case %d (%+v):\n  Go: %q\n  Py: %q", index, c, got, result[index].Render)
		}
	}
}

const borderRenderRowOracleScript = `
import io, json, sys
from rich.console import Console
from rich.segment import Segment, Segments
from rich.style import Style as RichStyle
from textual._border import get_box, render_row
from textual.style import Style

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def render_segments(segments):
    console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
    with console.capture() as capture:
        console.print(Segments(list(segments)), end="")
    return capture.get()

out = []
for case in data["cases"]:
    box = get_box(case["name"], Style.parse(case["inner"]), Style.parse(case["outer"]), Style.parse(case["style"]))
    row = box[case["row"]]
    label_segments = [Segment(label["text"], RichStyle.parse(label["style"])) for label in (case.get("labels") or [])]
    segments = list(render_row(row, case["width"], case["left"], case["right"], label_segments, case["align"]))
    out.append({
        "texts": [segment.text for segment in segments],
        "render": render_segments(segments),
    })
print(json.dumps(out))
`

func TestRenderRowOracle(t *testing.T) {
	type labelSpec struct {
		Text  string `json:"text"`
		Style string `json:"style"`
	}
	type rowCase struct {
		Name   string      `json:"name"`
		Inner  string      `json:"inner"`
		Outer  string      `json:"outer"`
		Style  string      `json:"style"`
		Row    int         `json:"row"`
		Width  int         `json:"width"`
		Left   bool        `json:"left"`
		Right  bool        `json:"right"`
		Labels []labelSpec `json:"labels"`
		Align  string      `json:"align"`
	}
	cases := []rowCase{
		{Name: "round", Inner: "", Outer: "", Style: "red", Row: 0, Width: 5, Align: "left"},
		{Name: "round", Inner: "", Outer: "", Style: "red", Row: 0, Width: 5, Left: true, Align: "left"},
		{Name: "round", Inner: "", Outer: "", Style: "red", Row: 0, Width: 5, Right: true, Align: "left"},
		{Name: "round", Inner: "", Outer: "", Style: "red", Row: 0, Width: 5, Left: true, Right: true, Align: "left"},
		{Name: "round", Inner: "on #112233", Outer: "on #445566", Style: "bold red", Row: 0, Width: 12, Left: true, Right: true, Labels: []labelSpec{{"Title", "bold"}, {"! ", "italic"}}, Align: "left"},
		{Name: "round", Inner: "on #112233", Outer: "on #445566", Style: "bold red", Row: 0, Width: 12, Left: true, Right: true, Labels: []labelSpec{{"Title", "bold"}}, Align: "center"},
		{Name: "round", Inner: "on #112233", Outer: "on #445566", Style: "bold red", Row: 0, Width: 12, Left: true, Right: true, Labels: []labelSpec{{"Title", "bold"}}, Align: "right"},
		{Name: "double", Inner: "", Outer: "", Style: "green on blue", Row: 0, Width: 20, Left: true, Right: true, Labels: []labelSpec{{"A very long label", "red"}}, Align: "left"},
		{Name: "double", Inner: "", Outer: "", Style: "green on blue", Row: 0, Width: 6, Left: true, Right: true, Labels: []labelSpec{{"A very long label", "red"}}, Align: "left"},
		{Name: "panel", Inner: "on #112233", Outer: "on #445566", Style: "white", Row: 0, Width: 10, Left: true, Right: true, Labels: []labelSpec{{"Panel", "bold yellow"}}, Align: "center"},
		{Name: "tab", Inner: "on #112233", Outer: "on #445566", Style: "white", Row: 2, Width: 10, Left: true, Right: true, Labels: []labelSpec{{"Tab", "bold yellow"}}, Align: "center"},
		{Name: "ascii", Inner: "", Outer: "", Style: "", Row: 1, Width: 8, Left: true, Right: true, Align: "left"},
		{Name: "hkey", Inner: "", Outer: "", Style: "white", Row: 0, Width: 8, Left: true, Right: true, Labels: []labelSpec{{"Key", ""}}, Align: "right"},
	}
	result := oracleCall[[]struct {
		Texts  []string `json:"texts"`
		Render string   `json:"render"`
	}](t, borderRenderRowOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		inner, err := ParseStyle(c.Inner)
		if err != nil {
			t.Fatalf("parse inner: %v", err)
		}
		outer, err := ParseStyle(c.Outer)
		if err != nil {
			t.Fatalf("parse outer: %v", err)
		}
		style, err := ParseStyle(c.Style)
		if err != nil {
			t.Fatalf("parse style: %v", err)
		}
		box := GetBox(txcsstypes.EdgeType(c.Name), inner, outer, style)
		row := box[c.Row]
		labels := make([]richcore.Segment, 0, len(c.Labels))
		for _, label := range c.Labels {
			labelStyle, err := richstyle.ParseStyle(label.Style)
			if err != nil {
				t.Fatalf("parse label style: %v", err)
			}
			labels = append(labels, richcore.Segment{Text: label.Text, Style: &labelStyle})
		}
		segments := RenderRow(row, c.Width, c.Left, c.Right, labels, txcsstypes.AlignHorizontal(c.Align))
		texts := make([]string, 0, len(segments))
		for _, segment := range segments {
			texts = append(texts, segment.Text)
		}
		if !reflect.DeepEqual(texts, result[index].Texts) {
			t.Errorf("case %d: texts = %v, want %v", index, texts, result[index].Texts)
		}
		got := renderablesRender(richcore.NewSegments(segments))
		if got != result[index].Render {
			t.Errorf("case %d (%+v):\n  Go: %q\n  Py: %q", index, c, got, result[index].Render)
		}
	}
}

func TestRenderRowPanicsOnInvalidAlignment(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic for invalid alignment")
		}
	}()
	style := richstyle.NullStyle()
	row := [3]richcore.Segment{{Text: "┏", Style: &style}, {Text: "━", Style: &style}, {Text: "┓", Style: &style}}
	RenderRow(row, 5, true, true, []richcore.Segment{{Text: "x"}}, txcsstypes.AlignHorizontal("diagonal"))
}

const borderRenderLabelOracleScript = `
import io, json, sys
from rich.console import Console
from rich.segment import Segments
from textual._border import render_border_label
from textual.content import Content
from textual.style import Style

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def render_segments(segments):
    console = Console(width=100, file=io.StringIO(), color_system="truecolor", legacy_windows=False)
    with console.capture() as capture:
        console.print(Segments(list(segments)), end="")
    return capture.get()

out = []
for case in data["cases"]:
    label = (Content.from_markup(case["markup"]), Style.parse(case["label_style"]))
    segments = list(render_border_label(
        label,
        case["is_title"],
        case["name"],
        case["width"],
        Style.parse(case["inner"]),
        Style.parse(case["outer"]),
        Style.parse(case["style"]),
        case["left"],
        case["right"],
    ))
    out.append({
        "texts": [segment.text for segment in segments],
        "render": render_segments(segments),
    })
print(json.dumps(out))
`

func TestRenderBorderLabelOracle(t *testing.T) {
	type labelCase struct {
		Markup     string `json:"markup"`
		LabelStyle string `json:"label_style"`
		IsTitle    bool   `json:"is_title"`
		Name       string `json:"name"`
		Width      int    `json:"width"`
		Inner      string `json:"inner"`
		Outer      string `json:"outer"`
		Style      string `json:"style"`
		Left       bool   `json:"left"`
		Right      bool   `json:"right"`
	}
	cases := []labelCase{
		// Empty labels are skipped.
		{Markup: "", LabelStyle: "", IsTitle: true, Name: "round", Width: 10, Left: true, Right: true},
		{Markup: "", LabelStyle: "", IsTitle: true, Name: "round", Width: 1, Left: true, Right: true},
		// Narrow labels are skipped.
		{Markup: "hey", LabelStyle: "", IsTitle: true, Name: "round", Width: 2, Left: true, Right: true},
		{Markup: "hey", LabelStyle: "", IsTitle: true, Name: "round", Width: 2, Left: true, Right: false},
		{Markup: "hey", LabelStyle: "", IsTitle: true, Name: "round", Width: 2, Left: false, Right: true},
		{Markup: "hey", LabelStyle: "", IsTitle: true, Name: "round", Width: 3, Left: true, Right: true},
		{Markup: "hey", LabelStyle: "", IsTitle: true, Name: "round", Width: 4, Left: true, Right: true},
		{Markup: "hey", LabelStyle: "", IsTitle: true, Name: "round", Width: 5, Left: true, Right: true},
		// Empty text with markup.
		{Markup: "[b][/]", LabelStyle: "", IsTitle: true, Name: "round", Width: 999, Left: true, Right: true},
		{Markup: "[i b][/]", LabelStyle: "", IsTitle: true, Name: "round", Width: 999, Left: true, Right: true},
		{Markup: "[white on red][/]", LabelStyle: "", IsTitle: true, Name: "round", Width: 999, Left: true, Right: true},
		{Markup: "[blue]", LabelStyle: "", IsTitle: true, Name: "round", Width: 999, Left: true, Right: true},
		// Wide plain labels.
		{Markup: "Why did the scarecrow", LabelStyle: "", IsTitle: true, Name: "round", Width: 9999, Left: true, Right: true},
		{Markup: "win a Nobel prize?", LabelStyle: "", IsTitle: true, Name: "round", Width: 9999, Left: true, Right: true},
		{Markup: "win a Nobel prize?", LabelStyle: "", IsTitle: false, Name: "round", Width: 9999, Left: true, Right: true},
		{Markup: "center", LabelStyle: "", IsTitle: true, Name: "round", Width: 9999, Left: false, Right: false},
		{Markup: "left only", LabelStyle: "", IsTitle: true, Name: "round", Width: 9999, Left: true, Right: false},
		{Markup: "right only", LabelStyle: "", IsTitle: true, Name: "round", Width: 9999, Left: false, Right: true},
		// Styled label with markup, as in the upstream tests.
		{Markup: "[b][on red]What [i]is up[/on red] with you?[/]", LabelStyle: "", IsTitle: true, Name: "round", Width: 9999, Inner: "", Outer: "", Style: "green on blue", Left: true, Right: true},
		{Markup: "[b][on red]What [i]is up[/on red] with you?[/]", LabelStyle: "", IsTitle: true, Name: "round", Width: 9, Inner: "", Outer: "", Style: "green on blue", Left: true, Right: true},
		{Markup: "[b][on red]What [i]is up[/on red] with you?[/]", LabelStyle: "", IsTitle: false, Name: "round", Width: 12, Inner: "", Outer: "", Style: "green on blue", Left: true, Right: true},
		// Label styles and inner/outer colors.
		{Markup: "Title", LabelStyle: "bold yellow", IsTitle: true, Name: "solid", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "red", Left: true, Right: true},
		{Markup: "Subtitle", LabelStyle: "italic cyan", IsTitle: false, Name: "solid", Width: 14, Inner: "on #112233", Outer: "on #445566", Style: "red", Left: true, Right: true},
		// Border types with reversed label locations (inner/outer/tall/panel/tab/wide/block).
		{Markup: "Inner", LabelStyle: "", IsTitle: true, Name: "inner", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "Outer", LabelStyle: "", IsTitle: true, Name: "outer", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "Tall", LabelStyle: "", IsTitle: true, Name: "tall", Width: 12, Inner: "yellow on #112233", Outer: "on #445566", Style: "bold", Left: true, Right: true},
		{Markup: "TallSub", LabelStyle: "", IsTitle: false, Name: "tall", Width: 12, Inner: "yellow on #112233", Outer: "on #445566", Style: "bold", Left: true, Right: true},
		{Markup: "Panel", LabelStyle: "", IsTitle: true, Name: "panel", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "PanelSub", LabelStyle: "", IsTitle: false, Name: "panel", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "Tab", LabelStyle: "", IsTitle: true, Name: "tab", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "TabSub", LabelStyle: "", IsTitle: false, Name: "tab", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "Wide", LabelStyle: "", IsTitle: true, Name: "wide", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		{Markup: "Block", LabelStyle: "", IsTitle: true, Name: "block", Width: 12, Inner: "on #112233", Outer: "on #445566", Style: "white", Left: true, Right: true},
		// Truncation with wide characters / ellipsis.
		{Markup: "Hello, 世界!", LabelStyle: "", IsTitle: true, Name: "round", Width: 10, Left: true, Right: true},
		{Markup: "Hello, 世界!", LabelStyle: "", IsTitle: true, Name: "round", Width: 6, Left: true, Right: true},
		{Markup: "Hello, 世界!", LabelStyle: "", IsTitle: true, Name: "round", Width: 4, Left: true, Right: true},
		// Label style plus markup.
		{Markup: "[b]bold[/b] normal", LabelStyle: "italic on #000000", IsTitle: true, Name: "ascii", Width: 20, Inner: "", Outer: "", Style: "red", Left: true, Right: true},
	}
	result := oracleCall[[]struct {
		Texts  []string `json:"texts"`
		Render string   `json:"render"`
	}](t, borderRenderLabelOracleScript, map[string]any{"cases": cases})

	for index, c := range cases {
		content, err := ContentFromMarkup(c.Markup)
		if err != nil {
			t.Fatalf("ContentFromMarkup(%q): %v", c.Markup, err)
		}
		labelStyle, err := ParseStyle(c.LabelStyle)
		if err != nil {
			t.Fatalf("parse label style: %v", err)
		}
		inner, err := ParseStyle(c.Inner)
		if err != nil {
			t.Fatalf("parse inner: %v", err)
		}
		outer, err := ParseStyle(c.Outer)
		if err != nil {
			t.Fatalf("parse outer: %v", err)
		}
		style, err := ParseStyle(c.Style)
		if err != nil {
			t.Fatalf("parse style: %v", err)
		}
		segments := RenderBorderLabel(
			BorderLabel{Content: content, Style: labelStyle},
			c.IsTitle,
			txcsstypes.EdgeType(c.Name),
			c.Width,
			inner, outer, style,
			c.Left, c.Right,
		)
		texts := make([]string, 0, len(segments))
		for _, segment := range segments {
			texts = append(texts, segment.Text)
		}
		if len(result[index].Texts) != len(texts) || (len(texts) > 0 && !reflect.DeepEqual(texts, result[index].Texts)) {
			t.Errorf("case %d (%q): texts = %v, want %v", index, c.Markup, texts, result[index].Texts)
		}
		got := renderablesRender(richcore.NewSegments(segments))
		if got != result[index].Render {
			t.Errorf("case %d (%q):\n  Go: %q\n  Py: %q", index, c.Markup, got, result[index].Render)
		}
	}
}

func TestBorderLabelWidePlainMatchesUpstream(t *testing.T) {
	content, err := ContentFromMarkup("Why did the scarecrow")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	segments := RenderBorderLabel(
		BorderLabel{Content: content},
		true, "round", 9999, NullStyle, NullStyle, NullStyle, true, true,
	)
	if len(segments) != 1 {
		t.Fatalf("expected 1 segment, got %d", len(segments))
	}
	if segments[0].Text != " Why did the scarecrow " {
		t.Errorf("segment text = %q", segments[0].Text)
	}
	if segments[0].Style != nil {
		t.Errorf("segment style = %v, want nil", segments[0].Style)
	}
}

func TestGetBoxPanicsOnUnknownType(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic for unknown border type")
		}
	}()
	GetBox(txcsstypes.EdgeType("unknown"), NullStyle, NullStyle, NullStyle)
}

func TestRenderBorderLabelPanicsOnUnknownType(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic for unknown border type")
		}
	}()
	content, _ := ContentFromMarkup("hi")
	RenderBorderLabel(BorderLabel{Content: content}, true, txcsstypes.EdgeType("unknown"), 10, NullStyle, NullStyle, NullStyle, true, true)
}

func TestNormalizeBorderValue(t *testing.T) {
	cases := []struct {
		in, want txcsstypes.EdgeType
	}{
		{txcsstypes.EdgeTypeNone, txcsstypes.EdgeTypeEmpty},
		{txcsstypes.EdgeTypeHidden, txcsstypes.EdgeTypeEmpty},
		{txcsstypes.EdgeTypeRound, txcsstypes.EdgeTypeRound},
		{txcsstypes.EdgeTypeEmpty, txcsstypes.EdgeTypeEmpty},
		{txcsstypes.EdgeTypeAscii, txcsstypes.EdgeTypeAscii},
	}
	for _, c := range cases {
		got := NormalizeBorderValue(BorderValue{Edge: c.in, Color: txcolor.NewColor(1, 2, 3)})
		if got.Edge != c.want {
			t.Errorf("NormalizeBorderValue(%q).Edge = %q, want %q", c.in, got.Edge, c.want)
		}
		if got.Color != (txcolor.Color{R: 1, G: 2, B: 3, A: 1}) {
			t.Errorf("NormalizeBorderValue(%q).Color = %+v", c.in, got.Color)
		}
	}
}

func TestBorderTablesBasic(t *testing.T) {
	if BorderChars[txcsstypes.EdgeTypeRound][0] != [3]string{"╭", "─", "╮"} {
		t.Errorf("round top chars = %v", BorderChars[txcsstypes.EdgeTypeRound][0])
	}
	if BorderChars[txcsstypes.EdgeTypeDouble][1] != [3]string{"║", " ", "║"} {
		t.Errorf("double middle chars = %v", BorderChars[txcsstypes.EdgeTypeDouble][1])
	}
	if BorderLocations[txcsstypes.EdgeTypeInner][0] != [3]int{1, 1, 1} {
		t.Errorf("inner locations = %v", BorderLocations[txcsstypes.EdgeTypeInner][0])
	}
	if BorderLocations[txcsstypes.EdgeTypeTab][1] != [3]int{0, 1, 3} {
		t.Errorf("tab middle locations = %v", BorderLocations[txcsstypes.EdgeTypeTab][1])
	}
	if BorderTitleFlip["panel"] != [2]bool{true, false} {
		t.Errorf("panel title flip = %v", BorderTitleFlip["panel"])
	}
	if BorderTitleFlip["tab"] != [2]bool{true, true} {
		t.Errorf("tab title flip = %v", BorderTitleFlip["tab"])
	}
	if BorderLabelLocations[txcsstypes.EdgeTypePanel] != [2]int{0, 0} {
		t.Errorf("panel label locations = %v", BorderLabelLocations[txcsstypes.EdgeTypePanel])
	}
	if BorderLabelLocations[txcsstypes.EdgeTypeTab] != [2]int{1, 1} {
		t.Errorf("tab label locations = %v", BorderLabelLocations[txcsstypes.EdgeTypeTab])
	}
	if ReverseStyle.Reverse == nil || !*ReverseStyle.Reverse {
		t.Errorf("ReverseStyle = %+v", ReverseStyle)
	}
}

func TestBorderJSONMarshalHelpers(t *testing.T) {
	// Sanity check that BorderValue is usable with encoding/json via EdgeStyle.
	value := BorderValue{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(1, 2, 3)}
	data, err := json.Marshal(value.Edge)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(data) != `"round"` {
		t.Errorf("marshal edge = %s", data)
	}
}

func TestRenderBorderLabelNilContent(t *testing.T) {
	segments := RenderBorderLabel(BorderLabel{}, true, txcsstypes.EdgeTypeRound, 20, NullStyle, NullStyle, NullStyle, true, true)
	if len(segments) != 0 {
		t.Errorf("nil content label = %v, want no segments", segments)
	}
}

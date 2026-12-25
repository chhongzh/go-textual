package textual

// misc_test.go contains table-driven tests for the small utility modules
// ported in this batch: easing, partition, extrema, wrap, expand_tabs, cells,
// layout_resolve, auto_scroll, map_geometry, coordinate, spatial_map,
// box_model, widget_navigation, resolve, fuzzy, filter, parser, duration,
// line_split, files, path, pad, messages, suggester, on, rlock, file_monitor,
// render, walk, getters, await_remove, await_complete, work_decorator,
// import_app, system_commands, lazy, compat, tree_sitter, log, debug.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcells "github.com/chhongzh/go-textualize/cells"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txduration "github.com/chhongzh/go-textualize/duration"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txnavigation "github.com/chhongzh/go-textualize/navigation"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txrender "github.com/chhongzh/go-textualize/render"
	txsleep "github.com/chhongzh/go-textualize/sleep"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func miscRat(value int64) *big.Rat { return big.NewRat(value, 1) }

func miscRequireRat(t *testing.T, got *big.Rat, want int64, label string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %d", label, want)
	}
	if got.Cmp(miscRat(want)) != 0 {
		t.Fatalf("%s: got %s, want %d", label, got.String(), want)
	}
}

func miscRequireNear(t *testing.T, got, want, tolerance float64, label string) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tolerance {
		t.Fatalf("%s: got %v, want %v (tolerance %v)", label, got, want, tolerance)
	}
}

func miscRequireIntPtr(t *testing.T, got *int, want *int, label string) {
	t.Helper()
	if got == nil || want == nil {
		if got != want {
			t.Fatalf("%s: got %v, want %v", label, got, want)
		}
		return
	}
	if *got != *want {
		t.Fatalf("%s: got %d, want %d", label, *got, *want)
	}
}

func miscIntPtr(value int) *int { return &value }

func miscSegmentsText(segments []richcore.Segment) string {
	var builder strings.Builder
	for _, segment := range segments {
		builder.WriteString(segment.Text)
	}
	return builder.String()
}

func miscRenderStyles(width string, minWidth any, maxWidth any) *txcss.RenderStyles {
	base := txcss.NewStyles()
	if width != "" {
		if err := base.SetWidth(width); err != nil {
			panic(err)
		}
	}
	if minWidth != nil {
		if err := base.SetMinWidth(minWidth); err != nil {
			panic(err)
		}
	}
	if maxWidth != nil {
		if err := base.SetMaxWidth(maxWidth); err != nil {
			panic(err)
		}
	}
	return txcss.NewRenderStyles(nil, base, txcss.NewStyles())
}

// ---------------------------------------------------------------------------
// resolve.go
// ---------------------------------------------------------------------------

func TestMiscResolveTable(t *testing.T) {
	tests := []struct {
		scalars []string
		total   int
		gutter  int
		want    []txcss.ResolvedDimension
	}{
		{[]string{"10"}, 100, 0, []txcss.ResolvedDimension{{Offset: 0, Length: 10}}},
		{[]string{"10", "20"}, 100, 0, []txcss.ResolvedDimension{{Offset: 0, Length: 10}, {Offset: 10, Length: 20}}},
		{[]string{"10", "20"}, 100, 1, []txcss.ResolvedDimension{{Offset: 0, Length: 10}, {Offset: 11, Length: 20}}},
		{[]string{"10", "1fr"}, 100, 1, []txcss.ResolvedDimension{{Offset: 0, Length: 10}, {Offset: 11, Length: 89}}},
		{[]string{"1fr", "1fr"}, 100, 0, []txcss.ResolvedDimension{{Offset: 0, Length: 50}, {Offset: 50, Length: 50}}},
		{[]string{"3", "1fr", "1fr", "1"}, 100, 1, []txcss.ResolvedDimension{{Offset: 0, Length: 3}, {Offset: 4, Length: 46}, {Offset: 51, Length: 47}, {Offset: 99, Length: 1}}},
	}
	for _, test := range tests {
		dimensions := make([]txcssscalar.Scalar, len(test.scalars))
		for index, text := range test.scalars {
			scalar, err := txcssscalar.ParseScalar(text)
			if err != nil {
				t.Fatalf("ParseScalar(%q): %v", text, err)
			}
			dimensions[index] = scalar
		}
		got, err := txcss.Resolve(dimensions, test.total, test.gutter, txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24})
		if err != nil {
			t.Fatalf("Resolve(%v): %v", test.scalars, err)
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("Resolve(%v, %d, %d) = %v, want %v", test.scalars, test.total, test.gutter, got, test.want)
		}
	}
	empty, err := txcss.Resolve(nil, 10, 1, txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 80, Height: 24})
	if err != nil || len(empty) != 0 {
		t.Errorf("Resolve(nil) = %v, %v; want empty, nil", empty, err)
	}
}

func TestMiscResolveOptions(t *testing.T) {
	parse := func(text string) txcssscalar.Scalar {
		scalar, err := txcssscalar.ParseScalar(text)
		if err != nil {
			t.Fatalf("ParseScalar(%q): %v", text, err)
		}
		return scalar
	}
	// Expand: fixed widths grow to fill the total.
	got, err := txcss.Resolve(
		[]txcssscalar.Scalar{parse("10"), parse("20")},
		100, 0, txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24},
		txcss.WithResolveExpand(true),
	)
	if err != nil {
		t.Fatalf("Resolve expand: %v", err)
	}
	if len(got) != 2 || got[0].Offset != 0 || got[0].Length+got[1].Length != 100 {
		t.Errorf("Resolve expand = %v", got)
	}
	// Shrink: fixed widths shrink when they exceed the total.
	shrunk, err := txcss.Resolve(
		[]txcssscalar.Scalar{parse("80"), parse("80")},
		100, 0, txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24},
		txcss.WithResolveShrink(true),
	)
	if err != nil {
		t.Fatalf("Resolve shrink: %v", err)
	}
	if len(shrunk) != 2 || shrunk[0].Length+shrunk[1].Length != 100 {
		t.Errorf("Resolve shrink = %v", shrunk)
	}
	// Minimums: each dimension is at least the given minimum.
	minimums, err := txcss.Resolve(
		[]txcssscalar.Scalar{parse("1fr"), parse("1fr")},
		100, 0, txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24},
		txcss.WithResolveMinimums([]int{30, 10}),
	)
	if err != nil {
		t.Fatalf("Resolve minimums: %v", err)
	}
	if len(minimums) != 2 || minimums[0].Length < 30 || minimums[1].Length < 10 {
		t.Errorf("Resolve minimums = %v", minimums)
	}
	// Gutter larger than total is an error (invalid dimensions).
	if _, err := txcss.Resolve([]txcssscalar.Scalar{parse("1fr")}, 0, 0, txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24}); err != nil {
		t.Errorf("Resolve total 0: %v", err)
	}
}

func TestMiscResolveFractionUnit(t *testing.T) {
	styles := []*txcss.RenderStyles{
		miscRenderStyles("1fr", 20, nil),
		miscRenderStyles("2fr", 10, nil),
		miscRenderStyles("1fr", nil, nil),
	}
	tests := []struct {
		remaining int64
		want      int64
	}{
		{80, 20},
		{50, 10},
		{35, 5},
		{32, 2},
	}
	for _, test := range tests {
		got, err := txcss.ResolveFractionUnit(
			styles,
			txgeom.Size{Width: 80, Height: 24},
			txgeom.Size{Width: 80, Height: 24},
			miscRat(test.remaining),
			"width",
		)
		if err != nil {
			t.Fatalf("ResolveFractionUnit(%d): %v", test.remaining, err)
		}
		miscRequireRat(t, got, test.want, fmt.Sprintf("ResolveFractionUnit(%d)", test.remaining))
	}

	// Stress test for zero division errors.
	for remaining := 1; remaining <= 50; remaining += 10 {
		for maxWidth := 1; maxWidth < remaining; maxWidth++ {
			style := miscRenderStyles("1fr", nil, maxWidth)
			for width := 1; width < remaining; width += 2 {
				size := txgeom.Size{Width: width, Height: 24}
				got, err := txcss.ResolveFractionUnit(
					[]*txcss.RenderStyles{style, style, style},
					size, size, miscRat(int64(remaining)), "width",
				)
				if err != nil {
					t.Fatalf("stress remaining=%d max=%d width=%d: %v", remaining, maxWidth, width, err)
				}
				if got.Cmp(miscRat(int64(remaining))) > 0 {
					t.Errorf("stress remaining=%d: %s > remaining", remaining, got.String())
				}
			}
		}
	}

	// Issue 2502: min_width greater than remaining space still returns a Rat.
	issueStyles := []*txcss.RenderStyles{miscRenderStyles("1fr", 11, nil)}
	got, err := txcss.ResolveFractionUnit(
		issueStyles, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, miscRat(10), "width",
	)
	if err != nil || got == nil {
		t.Errorf("issue 2502: got %v, %v", got, err)
	}
}

// ---------------------------------------------------------------------------
// box_model.go
// ---------------------------------------------------------------------------

func TestMiscBoxModel(t *testing.T) {
	model := txrender.NewBoxModel(big.NewRat(10, 1), big.NewRat(8, 1), txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4})
	if !model.Equal(txrender.BoxModel{Width: miscRat(10), Height: miscRat(8), Margin: txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}}) {
		t.Errorf("BoxModel.Equal returned false")
	}
	if model.Equal(txrender.BoxModel{Width: miscRat(11), Height: miscRat(8), Margin: txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}}) {
		t.Errorf("BoxModel.Equal returned true for different width")
	}
	if model.Equal(txrender.BoxModel{Width: miscRat(10), Height: miscRat(8), Margin: txgeom.Spacing{Top: 0, Right: 0, Bottom: 0, Left: 0}}) {
		t.Errorf("BoxModel.Equal returned true for different margin")
	}
	// Constructor clones rationals.
	width := miscRat(5)
	cloned := txrender.NewBoxModel(width, miscRat(6), txgeom.Spacing{})
	width.SetInt64(99)
	if cloned.Width.Cmp(miscRat(5)) != 0 {
		t.Errorf("NewBoxModel did not copy width")
	}
	if !strings.Contains(model.String(), "10") || !strings.Contains(model.Repr(), "8") {
		t.Errorf("BoxModel.String/Repr = %q / %q", model.String(), model.Repr())
	}
}

// ---------------------------------------------------------------------------
// extrema.go
// ---------------------------------------------------------------------------

func TestMiscExtrema(t *testing.T) {
	extrema := txrender.NewExtrema(miscRat(10), miscRat(30), miscRat(5), miscRat(15))
	if got := extrema.ApplyWidth(miscRat(1)); got.Cmp(miscRat(10)) != 0 {
		t.Errorf("ApplyWidth(1) = %s, want 10", got.String())
	}
	if got := extrema.ApplyWidth(miscRat(20)); got.Cmp(miscRat(20)) != 0 {
		t.Errorf("ApplyWidth(20) = %s, want 20", got.String())
	}
	if got := extrema.ApplyWidth(miscRat(100)); got.Cmp(miscRat(30)) != 0 {
		t.Errorf("ApplyWidth(100) = %s, want 30", got.String())
	}
	if got := extrema.ApplyHeight(miscRat(1)); got.Cmp(miscRat(5)) != 0 {
		t.Errorf("ApplyHeight(1) = %s, want 5", got.String())
	}
	if got := extrema.ApplyHeight(miscRat(100)); got.Cmp(miscRat(15)) != 0 {
		t.Errorf("ApplyHeight(100) = %s, want 15", got.String())
	}
	// Fractional values are preserved by ApplyWidth and truncated by
	// ApplyDimensions.
	fraction := big.NewRat(23, 2) // 11.5
	if got := extrema.ApplyWidth(fraction); got.Cmp(fraction) != 0 {
		t.Errorf("ApplyWidth(11.5) = %s", got.String())
	}
	if got := extrema.ApplyDimensions(1, 100); got != (txgeom.Size{Width: 10, Height: 15}) {
		t.Errorf("ApplyDimensions(1, 100) = %v, want {10 15}", got)
	}
	if got := extrema.ApplyDimensions(23, 11); got != (txgeom.Size{Width: 23, Height: 11}) {
		t.Errorf("ApplyDimensions(23, 11) = %v, want {23 11}", got)
	}
	// Nil bounds are ignored.
	partial := txrender.NewExtrema(miscRat(10), nil, nil, miscRat(4))
	if got := partial.ApplyWidth(miscRat(100)); got.Cmp(miscRat(100)) != 0 {
		t.Errorf("partial ApplyWidth(100) = %s, want 100", got.String())
	}
	if got := partial.ApplyHeight(miscRat(100)); got.Cmp(miscRat(4)) != 0 {
		t.Errorf("partial ApplyHeight(100) = %s, want 4", got.String())
	}
	// Result of ApplyWidth is a copy.
	out := extrema.ApplyWidth(miscRat(10))
	out.SetInt64(77)
	if extrema.MinWidth.Cmp(miscRat(10)) != 0 {
		t.Errorf("ApplyWidth mutated MinWidth")
	}
}

// ---------------------------------------------------------------------------
// partition.go
// ---------------------------------------------------------------------------

func TestMiscPartition(t *testing.T) {
	isOdd := func(value int) bool { return value%2 != 0 }
	greaterThanFive := func(value int) bool { return value > 5 }
	tests := []struct {
		predicate func(int) bool
		input     []int
		wantTrue  []int
		wantFalse []int
	}{
		{isOdd, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []int{2, 4, 6, 8, 10}, []int{1, 3, 5, 7, 9}},
		{isOdd, []int{1, 2}, []int{2}, []int{1}},
		{isOdd, []int{1}, []int{}, []int{1}},
		{isOdd, []int{}, []int{}, []int{}},
		{greaterThanFive, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, []int{1, 2, 3, 4, 5}, []int{6, 7, 8, 9, 10}},
		{greaterThanFive, []int{6, 7, 8, 9, 10}, []int{}, []int{6, 7, 8, 9, 10}},
		{greaterThanFive, []int{1, 2, 3}, []int{1, 2, 3}, []int{}},
	}
	for _, test := range tests {
		// Partition returns (values where the predicate is false, values where
		// it is true), matching Python.
		gotFalse, gotTrue := txpycompat.Partition(test.predicate, test.input)
		if !reflect.DeepEqual(gotFalse, test.wantTrue) || !reflect.DeepEqual(gotTrue, test.wantFalse) {
			t.Errorf("Partition(%v) = (%v, %v), want (%v, %v)", test.input, gotFalse, gotTrue, test.wantTrue, test.wantFalse)
		}
	}
}

// ---------------------------------------------------------------------------
// line_split.go
// ---------------------------------------------------------------------------

func TestMiscLineSplit(t *testing.T) {
	tests := []struct {
		input string
		want  []txpycompat.LineEnding
	}{
		{"Hello\r\nWorld\n", []txpycompat.LineEnding{{Line: "Hello", Ending: "\r\n"}, {Line: "World", Ending: "\n"}}},
		{"Hello\rWorld\r\n", []txpycompat.LineEnding{{Line: "Hello", Ending: "\r"}, {Line: "World", Ending: "\r\n"}}},
		{"Hello\nWorld\r", []txpycompat.LineEnding{{Line: "Hello", Ending: "\n"}, {Line: "World", Ending: "\r"}}},
		{"Hello World", []txpycompat.LineEnding{{Line: "Hello World", Ending: ""}}},
		{"", nil},
		{"a", []txpycompat.LineEnding{{Line: "a", Ending: ""}}},
		{"\n", []txpycompat.LineEnding{{Line: "", Ending: "\n"}}},
		{"Hello\nWorld\nHow\nAre\nYou\n", []txpycompat.LineEnding{
			{Line: "Hello", Ending: "\n"}, {Line: "World", Ending: "\n"}, {Line: "How", Ending: "\n"}, {Line: "Are", Ending: "\n"}, {Line: "You", Ending: "\n"},
		}},
		{"a\r\nb\rc\n", []txpycompat.LineEnding{{Line: "a", Ending: "\r\n"}, {Line: "b", Ending: "\r"}, {Line: "c", Ending: "\n"}}},
	}
	for _, test := range tests {
		got := txpycompat.LineSplit(test.input)
		if len(got) == 0 && len(test.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("LineSplit(%q) = %v, want %v", test.input, got, test.want)
		}
	}
}

// ---------------------------------------------------------------------------
// duration.go
// ---------------------------------------------------------------------------

func TestMiscDurationAsSeconds(t *testing.T) {
	tests := []struct {
		input string
		want  float64
	}{
		{"30", 30.0},
		{"30s", 30.0},
		{"30000ms", 30.0},
		{"0.5", 0.5},
		{"0.5s", 0.5},
		{"500ms", 0.5},
		{"-1.5s", -1.5},
		{"0", 0},
	}
	for _, test := range tests {
		got, err := txduration.DurationAsSeconds(test.input)
		if err != nil {
			t.Errorf("DurationAsSeconds(%q): %v", test.input, err)
			continue
		}
		miscRequireNear(t, got, test.want, 1e-12, fmt.Sprintf("DurationAsSeconds(%q)", test.input))
	}
	for _, invalid := range []string{"300x", "abc", "10m", "s", "", "1s2"} {
		if _, err := txduration.DurationAsSeconds(invalid); err == nil {
			t.Errorf("DurationAsSeconds(%q) expected error", invalid)
		} else {
			var parseError *txduration.DurationParseError
			if !errors.As(err, &parseError) {
				t.Errorf("DurationAsSeconds(%q) error type %T, want *DurationParseError", invalid, err)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// wrap.go
// ---------------------------------------------------------------------------

func TestMiscChunks(t *testing.T) {
	tests := []struct {
		input string
		want  []Chunk
	}{
		{"", []Chunk{}},
		{"    ", []Chunk{{0, 4, "    "}}},
		{"\t", []Chunk{{0, 1, "\t"}}},
		{"foo", []Chunk{{0, 3, "foo"}}},
		{"  foo  ", []Chunk{{0, 2, "  "}, {2, 7, "foo  "}}},
		{"foo bar", []Chunk{{0, 4, "foo "}, {4, 7, "bar"}}},
		{"\tfoo bar", []Chunk{{0, 1, "\t"}, {1, 5, "foo "}, {5, 8, "bar"}}},
		{" foo bar", []Chunk{{0, 1, " "}, {1, 5, "foo "}, {5, 8, "bar"}}},
		{"foo bar   ", []Chunk{{0, 4, "foo "}, {4, 10, "bar   "}}},
		{"foo\t  bar   ", []Chunk{{0, 6, "foo\t  "}, {6, 12, "bar   "}}},
		{"木\t  川   ", []Chunk{{0, 4, "木\t  "}, {4, 8, "川   "}}},
	}
	for _, test := range tests {
		var got []Chunk
		for chunk := range Chunks(test.input) {
			got = append(got, chunk)
		}
		if got == nil {
			got = []Chunk{}
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("Chunks(%q) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestMiscComputeWrapOffsets(t *testing.T) {
	tests := []struct {
		text    string
		width   int
		tabSize int
		want    []int
	}{
		{"", 6, 4, nil},
		{"\t", 6, 4, nil},
		{"    ", 6, 4, nil},
		{"foo bar baz", 6, 4, []int{4, 8}},
		{"\tfoo bar baz", 6, 4, []int{1, 5, 9}},
		{"\tfo bar baz", 6, 4, []int{1, 4, 8}},
		{"\tfo bar baz", 6, 8, []int{1, 4, 8}},
		{"\tfo bar baz\t", 6, 8, []int{1, 4, 8}},
		{"\t\t\tfo bar baz\t", 20, 4, []int{10}},
		{"\t\t\t\t\t\t\t\tfo bar bar", 19, 4, []int{4, 11}},
		{"\t\t\t\t\t", 19, 4, []int{4}},
	}
	for _, test := range tests {
		got := ComputeWrapOffsets(test.text, test.width, test.tabSize, true)
		if len(got) == 0 && len(test.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("ComputeWrapOffsets(%q, %d, %d) = %v, want %v", test.text, test.width, test.tabSize, got, test.want)
		}
	}
	// Precomputed tab sections give the same result.
	for _, test := range tests {
		// Python clamps tab_size to the width before computing tab widths.
		effectiveTabSize := test.tabSize
		if effectiveTabSize > test.width {
			effectiveTabSize = test.width
		}
		sections := txcells.GetTabWidths(test.text, effectiveTabSize)
		got := ComputeWrapOffsets(test.text, test.width, test.tabSize, true, sections)
		if len(got) == 0 && len(test.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("ComputeWrapOffsets precomputed(%q) = %v, want %v", test.text, got, test.want)
		}
	}
	// Fold: long words are broken.
	folded := ComputeWrapOffsets("abcdefghij", 4, 4, true)
	if len(folded) == 0 {
		t.Errorf("ComputeWrapOffsets fold returned no offsets")
	}
}

// ---------------------------------------------------------------------------
// expand_tabs.go and cells.go
// ---------------------------------------------------------------------------

func TestMiscExpandTabsInline(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{" b ar ", " b ar "},
		{"\tbar", "    bar"},
		{"\tbar\t", "    bar "},
		{"\tr\t", "    r   "},
		{"1\tbar", "1   bar"},
		{"12\tbar", "12  bar"},
		{"123\tbar", "123 bar"},
		{"1234\tbar", "1234    bar"},
		{"💩\tbar", "💩  bar"},
		{"💩💩\tbar", "💩💩    bar"},
		{"💩💩💩\tbar", "💩💩💩  bar"},
		{"F💩\tbar", "F💩 bar"},
		{"F💩O\tbar", "F💩O    bar"},
	}
	for _, test := range tests {
		if got := txcells.ExpandTabsInline(test.line); got != test.want {
			t.Errorf("ExpandTabsInline(%q) = %q, want %q", test.line, got, test.want)
		}
		// Default tab size is 4.
		if got8 := txcells.ExpandTabsInline(test.line, 4); got8 != test.want {
			t.Errorf("ExpandTabsInline(%q, 4) = %q, want %q", test.line, got8, test.want)
		}
	}
	if got := txcells.ExpandTabsInline("\tbar", 8); got != "        bar" {
		t.Errorf("ExpandTabsInline tab size 8 = %q", got)
	}
}

func TestMiscGetTabWidths(t *testing.T) {
	tests := []struct {
		line string
		want []txcells.TabSection
	}{
		{"\tbar", []txcells.TabSection{{Text: "", Width: 4}, {Text: "bar", Width: 0}}},
		{"\tbar\t", []txcells.TabSection{{Text: "", Width: 4}, {Text: "bar", Width: 1}}},
		{"\tfoo\t\t", []txcells.TabSection{{Text: "", Width: 4}, {Text: "foo", Width: 1}, {Text: "", Width: 4}}},
		{"\t木foo\t木\t\t", []txcells.TabSection{{Text: "", Width: 4}, {Text: "木foo", Width: 3}, {Text: "木", Width: 2}, {Text: "", Width: 4}}},
		{"a\nb\tc", []txcells.TabSection{{Text: "b", Width: 3}, {Text: "c", Width: 0}}},
	}
	for _, test := range tests {
		got := txcells.GetTabWidths(test.line)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("GetTabWidths(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestMiscCells(t *testing.T) {
	if got := txcells.CellLen("hello"); got != 5 {
		t.Errorf("CellLen(hello) = %d", got)
	}
	if got := txcells.CellLen("木"); got != 2 {
		t.Errorf("CellLen(木) = %d", got)
	}
	tests := []struct {
		line      string
		cellWidth int
		tabWidth  int
		want      int
	}{
		{"", 0, 4, 0},
		{"abc", 0, 4, 0},
		{"abc", 1, 4, 1},
		{"abc", 3, 4, 3},
		{"abc", 10, 4, 3},
		{"\tabc", 4, 4, 1},
		{"\tabc", 10, 4, 4},
		{"木木", 1, 4, 0},
		{"木木", 2, 4, 1},
		{"木木", 4, 4, 2},
		{"a\tb", 4, 4, 2},
	}
	for _, test := range tests {
		got := txcells.CellWidthToColumnIndex(test.line, test.cellWidth, test.tabWidth)
		if got != test.want {
			t.Errorf("CellWidthToColumnIndex(%q, %d, %d) = %d, want %d", test.line, test.cellWidth, test.tabWidth, got, test.want)
		}
	}
}

// ---------------------------------------------------------------------------
// layout_resolve.go
// ---------------------------------------------------------------------------

func miscLayoutEdge(size *int, fraction, minSize int) txcss.LayoutEdge {
	return txcss.LayoutEdge{Size: size, Fraction: fraction, MinSize: minSize}
}

func TestMiscLayoutResolve(t *testing.T) {
	fixed := func(size int) txcss.LayoutEdge { return miscLayoutEdge(miscIntPtr(size), 1, 1) }
	fraction := func(value int) txcss.LayoutEdge { return miscLayoutEdge(nil, value, 1) }
	minFraction := func(value, minSize int) txcss.LayoutEdge { return miscLayoutEdge(nil, value, minSize) }

	tests := []struct {
		name  string
		total int
		edges []txcss.LayoutEdge
		want  []int
	}{}
	check := func(name string, total int, edges []txcss.LayoutEdge, want []int) {
		got := txcss.LayoutResolve(total, edges)
		if len(got) == 0 && len(want) == 0 {
			return
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("LayoutResolve %s: got %v, want %v", name, got, want)
		}
	}

	if got := txcss.LayoutResolve(10, nil); len(got) != 0 {
		t.Errorf("LayoutResolve empty = %v", got)
	}
	check("total zero", 0, []txcss.LayoutEdge{fixed(10)}, []int{10})
	check("single fixed", 100, []txcss.LayoutEdge{fixed(10)}, []int{10})
	check("single fraction 1", 100, []txcss.LayoutEdge{fraction(1)}, []int{100})
	check("single fraction 2", 100, []txcss.LayoutEdge{fraction(2)}, []int{100})
	check("single min 20", 100, []txcss.LayoutEdge{minFraction(1, 20)}, []int{100})
	check("single min 120", 100, []txcss.LayoutEdge{minFraction(1, 120)}, []int{120})
	check("two fixed", 100, []txcss.LayoutEdge{fixed(10), fixed(20)}, []int{10, 20})
	check("fixed exceeds", 100, []txcss.LayoutEdge{fixed(120), fraction(1)}, []int{120, 1})
	check("two fraction 1", 100, []txcss.LayoutEdge{fraction(1), fraction(1)}, []int{50, 50})
	check("two fraction 2,1", 100, []txcss.LayoutEdge{fraction(2), fraction(1)}, []int{66, 34})
	check("two fraction 2,2", 100, []txcss.LayoutEdge{fraction(2), fraction(2)}, []int{50, 50})
	check("two fraction 3,1", 100, []txcss.LayoutEdge{fraction(3), fraction(1)}, []int{75, 25})
	check("two fraction 3,1 min 30", 100, []txcss.LayoutEdge{fraction(3), minFraction(1, 30)}, []int{70, 30})
	check("two fraction 1 min 30,3", 100, []txcss.LayoutEdge{minFraction(1, 30), fraction(3)}, []int{30, 70})

	table := []struct {
		size  int
		edges []txcss.LayoutEdge
		want  []int
	}{
		{10, []txcss.LayoutEdge{fixed(8), minFraction(0, 2), fixed(4)}, []int{8, 2, 4}},
		{10, []txcss.LayoutEdge{fraction(1), fraction(1), fraction(1)}, []int{3, 3, 4}},
		{10, []txcss.LayoutEdge{fixed(5), fraction(1), fraction(1)}, []int{5, 2, 3}},
		{10, []txcss.LayoutEdge{fraction(2), fraction(1), fraction(1)}, []int{5, 2, 3}},
		{10, []txcss.LayoutEdge{fraction(2), fixed(3), fraction(1)}, []int{4, 3, 3}},
		{10, []txcss.LayoutEdge{fraction(2), fraction(1), fraction(1), fraction(1)}, []int{4, 2, 2, 2}},
		{10, []txcss.LayoutEdge{fraction(4), fraction(1), fraction(1), fraction(1)}, []int{5, 2, 1, 2}},
		{2, []txcss.LayoutEdge{fraction(1), fraction(1), fraction(1)}, []int{1, 1, 1}},
		{2, []txcss.LayoutEdge{minFraction(1, 5), minFraction(1, 4), minFraction(1, 3)}, []int{5, 4, 3}},
		{18, []txcss.LayoutEdge{minFraction(1, 1), fixed(3), minFraction(1, 1), fixed(4), minFraction(1, 1), fixed(5), minFraction(1, 1)}, []int{1, 3, 2, 4, 1, 5, 2}},
	}
	for _, item := range table {
		check(fmt.Sprintf("size %d", item.size), item.size, item.edges, item.want)
	}
	_ = tests
}

// ---------------------------------------------------------------------------
// auto_scroll.go
// ---------------------------------------------------------------------------

func TestMiscGetAutoScrollRegions(t *testing.T) {
	tests := []struct {
		region txgeom.Region
		lines  int
		wantUp txgeom.Region
		wantDn txgeom.Region
	}{
		{txgeom.Region{X: 0, Y: 0, Width: 100, Height: 20}, 1, txgeom.Region{X: 0, Y: 0, Width: 100, Height: 1}, txgeom.Region{X: 0, Y: 19, Width: 100, Height: 1}},
		{txgeom.Region{X: 0, Y: 0, Width: 100, Height: 20}, 3, txgeom.Region{X: 0, Y: 0, Width: 100, Height: 3}, txgeom.Region{X: 0, Y: 17, Width: 100, Height: 3}},
		{txgeom.Region{X: 0, Y: 0, Width: 100, Height: 5}, 3, txgeom.Region{X: 0, Y: 0, Width: 100, Height: 2}, txgeom.Region{X: 0, Y: 2, Width: 100, Height: 3}},
		{txgeom.Region{X: 0, Y: 0, Width: 100, Height: 5}, 5, txgeom.Region{X: 0, Y: 0, Width: 100, Height: 2}, txgeom.Region{X: 0, Y: 2, Width: 100, Height: 3}},
	}
	for _, test := range tests {
		up, down := GetAutoScrollRegions(test.region, test.lines)
		if up != test.wantUp || down != test.wantDn {
			t.Errorf("GetAutoScrollRegions(%v, %d) = (%v, %v), want (%v, %v)", test.region, test.lines, up, down, test.wantUp, test.wantDn)
		}
	}
}

// ---------------------------------------------------------------------------
// map_geometry.go and coordinate.go
// ---------------------------------------------------------------------------

func TestMiscMapGeometryVisibleRegion(t *testing.T) {
	geometry := txgeom.MapGeometry{
		Region: txgeom.Region{X: 10, Y: 10, Width: 20, Height: 20},
		Order:  []txgeom.PaintOrder{{1, 2, 3}},
		Clip:   txgeom.Region{X: 15, Y: 15, Width: 20, Height: 20},
	}
	if got := geometry.VisibleRegion(); got != (txgeom.Region{X: 15, Y: 15, Width: 15, Height: 15}) {
		t.Errorf("VisibleRegion = %v, want {15 15 15 15}", got)
	}
	noClip := txgeom.MapGeometry{Region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}
	if got := noClip.VisibleRegion(); !got.IsEmpty() {
		t.Errorf("VisibleRegion without clip = %v, want empty", got)
	}
	disjoint := txgeom.MapGeometry{Region: txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}, Clip: txgeom.Region{X: 10, Y: 10, Width: 5, Height: 5}}
	if got := disjoint.VisibleRegion(); !got.IsEmpty() {
		t.Errorf("VisibleRegion disjoint = %v, want empty", got)
	}
}

func TestMiscCoordinate(t *testing.T) {
	origin := txgeom.NewCoordinate(3, 4)
	if origin.Row != 3 || origin.Column != 4 {
		t.Fatalf("NewCoordinate = %+v", origin)
	}
	if got := origin.Left(); got != (txgeom.Coordinate{Row: 3, Column: 3}) {
		t.Errorf("Left = %+v", got)
	}
	if got := origin.Right(); got != (txgeom.Coordinate{Row: 3, Column: 5}) {
		t.Errorf("Right = %+v", got)
	}
	if got := origin.Up(); got != (txgeom.Coordinate{Row: 2, Column: 4}) {
		t.Errorf("Up = %+v", got)
	}
	if got := origin.Down(); got != (txgeom.Coordinate{Row: 4, Column: 4}) {
		t.Errorf("Down = %+v", got)
	}
	if !origin.Equal(txgeom.Coordinate{Row: 3, Column: 4}) || origin.Equal(txgeom.Coordinate{Row: 4, Column: 3}) {
		t.Errorf("Equal incorrect")
	}
}

// ---------------------------------------------------------------------------
// spatial_map.go
// ---------------------------------------------------------------------------

func TestMiscSpatialMapRegionToGrid(t *testing.T) {
	tests := []struct {
		region txgeom.Region
		want   []txgeom.GridCoordinate
	}{
		{txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}, []txgeom.GridCoordinate{{0, 0}}},
		{txgeom.Region{X: 10, Y: 10, Width: 10, Height: 10}, []txgeom.GridCoordinate{{1, 1}}},
		{txgeom.Region{X: 0, Y: 0, Width: 11, Height: 11}, []txgeom.GridCoordinate{{0, 0}, {0, 1}, {1, 0}, {1, 1}}},
		{txgeom.Region{X: 5, Y: 5, Width: 15, Height: 3}, []txgeom.GridCoordinate{{0, 0}, {1, 0}}},
		{txgeom.Region{X: 5, Y: 5, Width: 2, Height: 15}, []txgeom.GridCoordinate{{0, 0}, {0, 1}}},
	}
	for _, test := range tests {
		spatialMap := txgeom.NewSpatialMap[int](10, 10)
		if width, height := spatialMap.GridSize(); width != 10 || height != 10 {
			t.Errorf("GridSize = (%d, %d)", width, height)
		}
		got := spatialMap.RegionToGridCoordinates(test.region)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("RegionToGridCoordinates(%v) = %v, want %v", test.region, got, test.want)
		}
	}
	defaults := txgeom.NewSpatialMap[int]()
	if width, height := defaults.GridSize(); width != 100 || height != 20 {
		t.Errorf("default GridSize = (%d, %d), want (100, 20)", width, height)
	}
}

func TestMiscSpatialMapGetValuesInRegion(t *testing.T) {
	spatialMap := txgeom.NewSpatialMap[string](20, 10)
	spatialMap.Insert([]txgeom.SpatialEntry[string]{
		{Region: txgeom.Region{X: 10, Y: 5, Width: 5, Height: 5}, Offset: txgeom.Offset{}, Fixed: false, Overlay: false, Value: "foo"},
		{Region: txgeom.Region{X: 5, Y: 20, Width: 5, Height: 5}, Offset: txgeom.Offset{}, Fixed: false, Overlay: false, Value: "bar"},
		{Region: txgeom.Region{X: 0, Y: 0, Width: 40, Height: 1}, Offset: txgeom.Offset{}, Fixed: true, Overlay: false, Value: "title"},
	})
	tests := []struct {
		region txgeom.Region
		want   []string
	}{
		{txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, []string{"title", "foo"}},
		{txgeom.Region{X: 0, Y: 1, Width: 10, Height: 5}, []string{"title", "foo"}},
		{txgeom.Region{X: 0, Y: 10, Width: 10, Height: 5}, []string{"title"}},
		{txgeom.Region{X: 0, Y: 20, Width: 10, Height: 5}, []string{"title", "bar"}},
		{txgeom.Region{X: 5, Y: 5, Width: 50, Height: 50}, []string{"title", "foo", "bar"}},
	}
	for _, test := range tests {
		got := spatialMap.GetValuesInRegion(test.region)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("GetValuesInRegion(%v) = %v, want %v", test.region, got, test.want)
		}
	}
}

// ---------------------------------------------------------------------------
// easing.go
// ---------------------------------------------------------------------------

func TestMiscEasing(t *testing.T) {
	points := []float64{0.0, 0.25, 0.5, 0.75, 1.0}
	expected := map[string][]float64{
		"in_back":        {0.0, -0.06413656250000001, -0.08769750000000004, 0.1825903124999998, 0.9999999999999998},
		"in_bounce":      {0.0, 0.02734375, 0.234375, 0.52734375, 1.0},
		"in_circ":        {0.0, 0.031754163448145745, 0.1339745962155614, 0.3385621722338523, 1.0},
		"in_cubic":       {0.0, 0.015625, 0.125, 0.421875, 1.0},
		"in_elastic":     {0.0, -0.005524271728019903, -0.015625000000000045, 0.08838834764831832, 1.0},
		"in_expo":        {0, 0.005524271728019903, 0.03125, 0.1767766952966369, 1.0},
		"in_out_back":    {0.0, -0.09968184375, 0.5, 1.09968184375, 1.0},
		"in_out_bounce":  {0.0, 0.1171875, 0.5, 0.8828125, 1.0},
		"in_out_circ":    {0.0, 0.0669872981077807, 0.5, 0.9330127018922193, 1.0},
		"in_out_cubic":   {0.0, 0.0625, 0.5, 0.9375, 1.0},
		"in_out_elastic": {0.0, 0.011969444423734044, 0.5, 0.988030555576266, 1.0},
		"in_out_expo":    {0.0, 0.015625, 0.5, 0.984375, 1.0},
		"in_out_quad":    {0.0, 0.125, 0.5, 0.875, 1.0},
		"in_out_quart":   {0.0, 0.03125, 0.5, 0.96875, 1.0},
		"in_out_quint":   {0.0, 0.015625, 0.5, 0.984375, 1.0},
		"in_out_sine":    {0.0, 0.1464466094067262, 0.49999999999999994, 0.8535533905932737, 1.0},
		"in_quad":        {0.0, 0.0625, 0.25, 0.5625, 1.0},
		"in_quart":       {0.0, 0.00390625, 0.0625, 0.31640625, 1.0},
		"in_quint":       {0.0, 0.0009765625, 0.03125, 0.2373046875, 1.0},
		"in_sine":        {0.0, 0.07612046748871326, 0.2928932188134524, 0.6173165676349102, 0.9999999999999999},
		"linear":         {0.0, 0.25, 0.5, 0.75, 1.0},
		"none":           {1.0, 1.0, 1.0, 1.0, 1.0},
		"out_back":       {2.220446049250313e-16, 0.8174096875000002, 1.0876975, 1.0641365625, 1.0},
		"out_bounce":     {0.0, 0.47265625, 0.765625, 0.97265625, 1.0},
		"out_circ":       {0.0, 0.6614378277661477, 0.8660254037844386, 0.9682458365518543, 1.0},
		"out_cubic":      {0.0, 0.578125, 0.875, 0.984375, 1.0},
		"out_elastic":    {0.0, 0.9116116523516816, 1.015625, 1.00552427172802, 1.0},
		"out_expo":       {0.0, 0.8232233047033631, 0.96875, 0.99447572827198, 1},
		"out_quad":       {0.0, 0.4375, 0.75, 0.9375, 1.0},
		"out_quart":      {0.0, 0.68359375, 0.9375, 0.99609375, 1.0},
		"out_quint":      {0.0, 0.7626953125, 0.96875, 0.9990234375, 1.0},
		"out_sine":       {0.0, 0.3826834323650898, 0.7071067811865476, 0.9238795325112867, 1.0},
		"round":          {0.0, 0.0, 1.0, 1.0, 1.0},
	}
	if len(txpycompat.Easing) != len(expected) {
		t.Errorf("len(Easing) = %d, want %d", len(txpycompat.Easing), len(expected))
	}
	for name, values := range expected {
		function, ok := txpycompat.Easing[name]
		if !ok {
			t.Errorf("Easing missing %q", name)
			continue
		}
		for index, point := range points {
			miscRequireNear(t, function(point), values[index], 1e-9, fmt.Sprintf("%s(%v)", name, point))
		}
	}
	if _, ok := txpycompat.Easing["does_not_exist"]; ok {
		t.Error("Easing unexpectedly has does_not_exist")
	}
	if got, ok := txpycompat.GetEasing(txpycompat.DefaultEasing); !ok || got == nil {
		t.Errorf("GetEasing(%q) returned ok=%v", txpycompat.DefaultEasing, ok)
	}
	if _, ok := txpycompat.GetEasing("nope"); ok {
		t.Error("GetEasing(nope) returned ok")
	}
	if txpycompat.DefaultEasing != "in_out_cubic" || txpycompat.DefaultScrollEasing != "out_cubic" {
		t.Errorf("default easings changed: %q, %q", txpycompat.DefaultEasing, txpycompat.DefaultScrollEasing)
	}
}

// ---------------------------------------------------------------------------
// widget_navigation.go
// ---------------------------------------------------------------------------

type miscNavCandidate struct {
	Disabled bool
}

func miscNavAnchor(value int) *int { return &value }

func TestMiscWidgetNavigationDistance(t *testing.T) {
	tests := []struct {
		index     int
		start     int
		direction txnavigation.Direction
		wrapAt    int
		want      int
	}{
		{2, 8, txnavigation.DirectionForward, 10, 4},
		{2, 8, txnavigation.DirectionBackward, 10, 6},
		{8, 2, txnavigation.DirectionBackward, 10, 4},
		{8, 2, txnavigation.DirectionForward, 10, 6},
		{8, 2, txnavigation.DirectionForward, 1234123512, 6},
		{2, 8, txnavigation.DirectionForward, 11, 5},
		{2, 8, txnavigation.DirectionForward, 12, 6},
		{5, 5, txnavigation.DirectionForward, 10, 0},
	}
	for _, test := range tests {
		if got := txnavigation.GetDirectedDistance(test.index, test.start, test.direction, test.wrapAt); got != test.want {
			t.Errorf("GetDirectedDistance(%d, %d, %d, %d) = %d, want %d", test.index, test.start, test.direction, test.wrapAt, got, test.want)
		}
	}
}

func TestMiscWidgetNavigationFindEnabled(t *testing.T) {
	enabled := miscNavCandidate{Disabled: false}
	disabled := miscNavCandidate{Disabled: true}
	if got := txnavigation.FindFirstEnabled([]miscNavCandidate{}); got != nil {
		t.Errorf("FindFirstEnabled empty = %v", got)
	}
	if got := txnavigation.FindLastEnabled([]miscNavCandidate{}); got != nil {
		t.Errorf("FindLastEnabled empty = %v", got)
	}
	candidates := []miscNavCandidate{disabled, disabled, enabled, enabled}
	miscRequireIntPtr(t, txnavigation.FindFirstEnabled(candidates), miscNavAnchor(2), "FindFirstEnabled")
	miscRequireIntPtr(t, txnavigation.FindLastEnabled(candidates), miscNavAnchor(3), "FindLastEnabled")
	noEnabled := []miscNavCandidate{disabled, disabled}
	if got := txnavigation.FindFirstEnabled(noEnabled); got != nil {
		t.Errorf("FindFirstEnabled none = %v", got)
	}
	if got := txnavigation.FindLastEnabled(noEnabled); got != nil {
		t.Errorf("FindLastEnabled none = %v", got)
	}
}

func TestMiscWidgetNavigationFindNextEnabled(t *testing.T) {
	E := miscNavCandidate{Disabled: false}
	D := miscNavCandidate{Disabled: true}
	candidateList := []miscNavCandidate{E, D, D, E, E, D}

	tests := []struct {
		candidates []miscNavCandidate
		anchor     *int
		direction  txnavigation.Direction
		want       *int
	}{
		{[]miscNavCandidate{}, nil, txnavigation.DirectionForward, nil},
		{[]miscNavCandidate{}, nil, txnavigation.DirectionBackward, nil},
		{[]miscNavCandidate{E}, nil, txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, D}, nil, txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, E}, nil, txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{D, E}, nil, txnavigation.DirectionForward, miscNavAnchor(1)},
		{[]miscNavCandidate{D, D, E}, nil, txnavigation.DirectionForward, miscNavAnchor(2)},
		{[]miscNavCandidate{E}, nil, txnavigation.DirectionBackward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, E}, nil, txnavigation.DirectionBackward, miscNavAnchor(1)},
		{[]miscNavCandidate{E, D}, nil, txnavigation.DirectionBackward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, D, D}, nil, txnavigation.DirectionBackward, miscNavAnchor(0)},
		{[]miscNavCandidate{D, D, D}, miscNavAnchor(0), txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{D, D, D}, miscNavAnchor(1), txnavigation.DirectionForward, miscNavAnchor(1)},
		{[]miscNavCandidate{D, D, D}, miscNavAnchor(1), txnavigation.DirectionBackward, miscNavAnchor(1)},
		{[]miscNavCandidate{D, D, D}, nil, txnavigation.DirectionBackward, nil},
		{candidateList, miscNavAnchor(0), txnavigation.DirectionForward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(0), txnavigation.DirectionBackward, miscNavAnchor(4)},
		{candidateList, miscNavAnchor(1), txnavigation.DirectionForward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(1), txnavigation.DirectionBackward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(2), txnavigation.DirectionForward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(2), txnavigation.DirectionBackward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(3), txnavigation.DirectionForward, miscNavAnchor(4)},
		{candidateList, miscNavAnchor(3), txnavigation.DirectionBackward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(4), txnavigation.DirectionForward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(4), txnavigation.DirectionBackward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(5), txnavigation.DirectionForward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(5), txnavigation.DirectionBackward, miscNavAnchor(4)},
	}
	for index, test := range tests {
		got := txnavigation.FindNextEnabled(test.candidates, test.anchor, test.direction)
		miscRequireIntPtr(t, got, test.want, fmt.Sprintf("FindNextEnabled case %d", index))
	}
}

func TestMiscWidgetNavigationFindNextEnabledNoWrap(t *testing.T) {
	E := miscNavCandidate{Disabled: false}
	D := miscNavCandidate{Disabled: true}
	candidateList := []miscNavCandidate{E, D, D, E, E, D}

	tests := []struct {
		candidates []miscNavCandidate
		anchor     *int
		direction  txnavigation.Direction
		want       *int
	}{
		{[]miscNavCandidate{}, nil, txnavigation.DirectionForward, nil},
		{[]miscNavCandidate{}, nil, txnavigation.DirectionBackward, nil},
		{[]miscNavCandidate{E}, nil, txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, D}, nil, txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, E}, nil, txnavigation.DirectionForward, miscNavAnchor(0)},
		{[]miscNavCandidate{D, E}, nil, txnavigation.DirectionForward, miscNavAnchor(1)},
		{[]miscNavCandidate{D, D, E}, nil, txnavigation.DirectionForward, miscNavAnchor(2)},
		{[]miscNavCandidate{E}, nil, txnavigation.DirectionBackward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, E}, nil, txnavigation.DirectionBackward, miscNavAnchor(1)},
		{[]miscNavCandidate{E, D}, nil, txnavigation.DirectionBackward, miscNavAnchor(0)},
		{[]miscNavCandidate{E, D, D}, nil, txnavigation.DirectionBackward, miscNavAnchor(0)},
		{[]miscNavCandidate{D, D, D}, miscNavAnchor(0), txnavigation.DirectionForward, nil},
		{[]miscNavCandidate{D, D, D}, miscNavAnchor(1), txnavigation.DirectionForward, nil},
		{[]miscNavCandidate{D, D, D}, miscNavAnchor(1), txnavigation.DirectionBackward, nil},
		{[]miscNavCandidate{D, D, D}, nil, txnavigation.DirectionBackward, nil},
		{candidateList, miscNavAnchor(0), txnavigation.DirectionForward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(0), txnavigation.DirectionBackward, nil},
		{candidateList, miscNavAnchor(1), txnavigation.DirectionForward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(1), txnavigation.DirectionBackward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(2), txnavigation.DirectionForward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(2), txnavigation.DirectionBackward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(3), txnavigation.DirectionForward, miscNavAnchor(4)},
		{candidateList, miscNavAnchor(3), txnavigation.DirectionBackward, miscNavAnchor(0)},
		{candidateList, miscNavAnchor(4), txnavigation.DirectionForward, nil},
		{candidateList, miscNavAnchor(4), txnavigation.DirectionBackward, miscNavAnchor(3)},
		{candidateList, miscNavAnchor(5), txnavigation.DirectionForward, nil},
		{candidateList, miscNavAnchor(5), txnavigation.DirectionBackward, miscNavAnchor(4)},
	}
	for index, test := range tests {
		got := txnavigation.FindNextEnabledNoWrap(test.candidates, test.anchor, test.direction)
		miscRequireIntPtr(t, got, test.want, fmt.Sprintf("FindNextEnabledNoWrap case %d", index))
	}
	// withAnchor: when no enabled candidates exist, return the anchor.
	allEnabled := []miscNavCandidate{E, E, E}
	for _, start := range []int{0, 1, 2} {
		for _, direction := range []txnavigation.Direction{txnavigation.DirectionForward, txnavigation.DirectionBackward} {
			got := txnavigation.FindNextEnabledNoWrap(allEnabled, miscNavAnchor(start), direction, true)
			miscRequireIntPtr(t, got, miscNavAnchor(start), fmt.Sprintf("withAnchor start=%d dir=%d", start, direction))
		}
	}
}

// ---------------------------------------------------------------------------
// fuzzy.go
// ---------------------------------------------------------------------------

func TestMiscFuzzyMatcher(t *testing.T) {
	if got := NewMatcher("x").Match("foo"); got != 0 {
		t.Errorf("Matcher(x).Match(foo) = %v, want 0", got)
	}
	matcher := NewMatcher("abc")
	if got, want := matcher.Match("foo abc bar"), matcher.Match("fooa barc"); got <= want {
		t.Errorf("single group rank: %v <= %v", got, want)
	}
	boosted := NewMatcher("ss")
	if got, want := boosted.Match("Save Screenshot"), boosted.Match("Show Keys abcde"); got <= want {
		t.Errorf("boosted match: %v <= %v", got, want)
	}
	// Case sensitivity.
	// As in Python, Matcher stores case_sensitive but its internal FuzzySearch
	// is always case insensitive, so Match("abc") still produces a score.
	sensitive := NewMatcher("ABC", WithMatcherCaseSensitive(true))
	if !sensitive.CaseSensitive() {
		t.Error("Matcher CaseSensitive = false")
	}
	if got := sensitive.Match("abc"); got == 0 {
		t.Errorf("case sensitive matcher match = 0 (Python behavior keeps matching)")
	}
	if got := NewMatcher("ABC").Match("abc"); got == 0 {
		t.Errorf("case insensitive match = 0")
	}
	if matcher.Query() != "abc" || matcher.CaseSensitive() {
		t.Errorf("Matcher Query/CaseSensitive wrong: %q %v", matcher.Query(), matcher.CaseSensitive())
	}
	style := matcher.MatchStyle()
	if style.Reverse == nil || !*style.Reverse {
		t.Errorf("default match style reverse is not true: %+v", style)
	}

	highlighted := NewMatcher("foo.bar").Highlight("foo/egg.bar")
	if highlighted.Plain() != "foo/egg.bar" {
		t.Errorf("Highlight plain = %q", highlighted.Plain())
	}
	spans := highlighted.Spans()
	wantRanges := [][2]int{{0, 1}, {1, 2}, {2, 3}, {7, 8}, {8, 9}, {9, 10}, {10, 11}}
	if len(spans) != len(wantRanges) {
		t.Fatalf("Highlight spans = %v, want %d spans", spans, len(wantRanges))
	}
	for index, want := range wantRanges {
		if spans[index].Start != want[0] || spans[index].End != want[1] {
			t.Errorf("span %d = [%d,%d], want [%d,%d]", index, spans[index].Start, spans[index].End, want[0], want[1])
		}
	}
	// No match returns plain content without spans.
	noMatch := NewMatcher("zzz").Highlight("foo")
	if len(noMatch.Spans()) != 0 {
		t.Errorf("no-match highlight spans = %v", noMatch.Spans())
	}
}

func TestMiscFuzzySearch(t *testing.T) {
	search := NewFuzzySearch(false)
	score, offsets := search.Match("abc", "foo abc bar")
	if score <= 0 || len(offsets) != 3 {
		t.Errorf("FuzzySearch.Match = (%v, %v)", score, offsets)
	}
	// Case sensitivity.
	sensitive := NewFuzzySearch(true)
	if score, _ := sensitive.Match("ABC", "abc"); score != 0 {
		t.Errorf("case-sensitive Match(ABC, abc) = %v, want 0", score)
	}
	if score, _ := sensitive.Match("abc", "abc"); score <= 0 {
		t.Errorf("case-sensitive Match(abc, abc) = %v, want > 0", score)
	}
	// Empty query does not match (matching Python's guard).
	if score, _ := search.Match("", "abc"); score != 0 {
		t.Errorf("empty query score = %v, want 0", score)
	}
	// Caching returns same results.
	first, firstOffsets := search.Match("ab", "alphabet")
	second, secondOffsets := search.Match("ab", "alphabet")
	if first != second || !reflect.DeepEqual(firstOffsets, secondOffsets) {
		t.Errorf("cached Match mismatch: %v/%v vs %v/%v", first, firstOffsets, second, secondOffsets)
	}
	// GetFirstLetters finds word starts.
	letters := search.GetFirstLetters("Save Screenshot")
	for _, position := range []int{0, 5} {
		if _, ok := letters[position]; !ok {
			t.Errorf("GetFirstLetters missing offset %d: %v", position, letters)
		}
	}
	if _, ok := letters[1]; ok {
		t.Errorf("GetFirstLetters unexpectedly contains offset 1")
	}
}

// ---------------------------------------------------------------------------
// filter.go
// ---------------------------------------------------------------------------

func miscTriplet(t *testing.T, color *richcolor.Color) richcolor.ColorTriplet {
	t.Helper()
	if color == nil {
		t.Fatalf("nil color")
	}
	if !color.HasTriplet {
		return color.GetTruecolor(nil, true)
	}
	return color.Triplet
}

func TestMiscFilters(t *testing.T) {
	// LineFilter defaults.
	lineFilter := NewLineFilter()
	if !lineFilter.IsEnabled() {
		t.Error("NewLineFilter default enabled = false")
	}
	disabledFilter := NewLineFilter(false)
	if disabledFilter.IsEnabled() {
		t.Error("NewLineFilter(false) enabled = true")
	}

	// DimColor: blend white towards black at 0.5 -> 127,127,127.
	background := richcolor.ColorFromRGB(0, 0, 0)
	white := richcolor.ColorFromRGB(255, 255, 255)
	dimmed := DimColor(&background, &white, 0.5)
	triplet := miscTriplet(t, dimmed)
	if triplet.Red != 127 || triplet.Green != 127 || triplet.Blue != 127 {
		t.Errorf("DimColor = %+v, want (127,127,127)", triplet)
	}
	defaultDim := DimColor(&background, &white)
	defaultTriplet := miscTriplet(t, defaultDim)
	wantDefault := uint8(int(255 * DimFactor))
	if defaultTriplet.Red != wantDefault {
		t.Errorf("DimColor default factor red = %d, want %d", defaultTriplet.Red, wantDefault)
	}

	// DimFilter: style fg #ffffff, bg #0000ff, dim -> dimmed fg, same bg, no dim.
	dimFilter := NewDimFilter()
	if dimFilter.DimFactor != 0.5 {
		t.Errorf("NewDimFilter default factor = %v", dimFilter.DimFactor)
	}
	fg := richcolor.ColorFromRGB(255, 255, 255)
	bg := richcolor.ColorFromRGB(0, 0, 255)
	dimStyle := richstyle.NewStyle(richstyle.WithColor(fg), richstyle.WithBgcolor(bg), richstyle.WithDim(true))
	plainStyle := richstyle.NewStyle(richstyle.WithColor(fg))
	segments := []richcore.Segment{
		{Text: "Hello, World!", Style: &dimStyle},
		{Text: "plain", Style: &plainStyle},
	}
	backgroundTextual := txcolor.Color{R: 0, G: 0, B: 0, A: 1}
	filtered := dimFilter.Apply(segments, backgroundTextual)
	if len(filtered) != 2 {
		t.Fatalf("DimFilter.Apply len = %d", len(filtered))
	}
	gotStyle := filtered[0].Style
	if gotStyle == nil {
		t.Fatalf("DimFilter.Apply returned nil style")
	}
	gotFg := miscTriplet(t, gotStyle.Color)
	if gotFg.Red != 127 || gotFg.Green != 127 || gotFg.Blue != 255 {
		t.Errorf("DimFilter fg = %+v, want (127,127,255)", gotFg)
	}
	gotBg := miscTriplet(t, gotStyle.Bgcolor)
	if gotBg.Red != 0 || gotBg.Green != 0 || gotBg.Blue != 255 {
		t.Errorf("DimFilter bg = %+v, want (0,0,255)", gotBg)
	}
	if gotStyle.Dim != nil && *gotStyle.Dim {
		t.Errorf("DimFilter did not clear dim attribute")
	}
	if filtered[1].Style == nil || filtered[1].Style.Dim != nil {
		t.Errorf("DimFilter modified non-dim segment: %+v", filtered[1].Style)
	}

	// SetEnabled toggles the flag.
	dimFilter.SetEnabled(false)
	if dimFilter.IsEnabled() {
		t.Error("DimFilter.SetEnabled(false) did not disable")
	}

	// NoColor removes colors but keeps control codes and nil styles.
	red := richcolor.ColorFromRGB(255, 0, 0)
	colorStyle := richstyle.NewStyle(richstyle.WithColor(red), richstyle.WithBgcolor(red))
	noColor := NewNoColor()
	noColorSegments := noColor.Apply([]richcore.Segment{
		{Text: "nil", Style: nil},
		{Text: "colored", Style: &colorStyle},
	}, backgroundTextual)
	if noColorSegments[0].Style != nil {
		t.Errorf("NoColor changed nil style: %+v", noColorSegments[0].Style)
	}
	if noColorSegments[1].Style == nil || !noColorSegments[1].Style.Color.IsDefault() || !noColorSegments[1].Style.Bgcolor.IsDefault() {
		t.Errorf("NoColor did not reset colors: %+v", noColorSegments[1].Style)
	}

	// Monochrome converts colors to grayscale.
	mono := NewMonochrome()
	monoStyle := richstyle.NewStyle(richstyle.WithColor(richcolor.ColorFromRGB(255, 0, 0)))
	monoResult := mono.Apply([]richcore.Segment{{Text: "red", Style: &monoStyle}}, backgroundTextual)
	if len(monoResult) != 1 || monoResult[0].Style == nil {
		t.Fatalf("Monochrome.Apply = %v", monoResult)
	}
	monoColor := miscTriplet(t, monoResult[0].Style.Color)
	if monoColor.Red != monoColor.Green || monoColor.Green != monoColor.Blue {
		t.Errorf("Monochrome color is not gray: %+v", monoColor)
	}
	// MonochromeStyle matches applying the filter.
	direct := MonochromeStyle(monoStyle)
	directColor := miscTriplet(t, direct.Color)
	if directColor != monoColor {
		t.Errorf("MonochromeStyle = %+v, filter = %+v", directColor, monoColor)
	}

	// ANSIToTruecolor: 8-bit color with dim must not crash (issue 5946).
	ansiFilter := NewANSIToTruecolor(richcolor.Monokai)
	testColor := richcolor.ColorFromAnsi(253)
	testStyle := richstyle.NewStyle(richstyle.WithColor(testColor), richstyle.WithDim(true))
	ansiSegments := []richcore.Segment{{Text: "This should not crash", Style: &testStyle}}
	newSegments := ansiFilter.Apply(ansiSegments, txcolor.Color{R: 0, G: 0, B: 0, A: 1})
	if len(newSegments) != 1 || newSegments[0].Style == nil {
		t.Fatalf("ANSIToTruecolor.Apply = %v", newSegments)
	}
	if newSegments[0].Style.Color == nil || !newSegments[0].Style.Color.HasTriplet {
		t.Errorf("ANSIToTruecolor did not produce truecolor: %+v", newSegments[0].Style.Color)
	}
	if ansiFilter.TerminalTheme() != richcolor.Monokai {
		t.Errorf("ANSIToTruecolor.TerminalTheme = %v", ansiFilter.TerminalTheme())
	}
	// Nil theme defaults to richcolor.DefaultTerminalTheme.
	if defaultFilter := NewANSIToTruecolor(nil); defaultFilter.TerminalTheme() != richcolor.DefaultTerminalTheme {
		t.Errorf("nil theme default = %v", defaultFilter.TerminalTheme())
	}
	// Standard ANSI color becomes truecolor.
	standardColor := richcolor.ColorFromAnsi(1)
	standardStyle := richstyle.NewStyle(richstyle.WithColor(standardColor))
	converted := ansiFilter.TruecolorStyle(standardStyle, &background)
	if converted.Color == nil || !converted.Color.HasTriplet {
		t.Errorf("TruecolorStyle standard color = %+v", converted.Color)
	}
	// Style with triplet is unchanged.
	truecolorStyle := richstyle.NewStyle(richstyle.WithColor(richcolor.ColorFromRGB(1, 2, 3)))
	unchanged := ansiFilter.TruecolorStyle(truecolorStyle, &background)
	if unchanged.Color == nil || unchanged.Color.Triplet.Red != 1 {
		t.Errorf("TruecolorStyle changed a truecolor: %+v", unchanged.Color)
	}
	// Nil style segments pass through.
	nilSegments := ansiFilter.Apply([]richcore.Segment{{Text: "x", Style: nil}}, txcolor.Color{})
	if len(nilSegments) != 1 || nilSegments[0].Style != nil {
		t.Errorf("ANSIToTruecolor nil style = %v", nilSegments)
	}
}

// ---------------------------------------------------------------------------
// parser.go
// ---------------------------------------------------------------------------

func TestMiscParserRead1(t *testing.T) {
	parse := func(p *Parser[string], emit func(string)) error {
		for {
			data, err := p.Read1()
			if err != nil {
				var eof *ParseEOF
				if errors.As(err, &eof) {
					return nil
				}
				return err
			}
			emit(data)
		}
	}
	testData := "Where there is a Will there is a way!"
	for size := 1; size <= len(testData); size++ {
		parser := NewParser(parse)
		var data []string
		for offset := 0; offset < len(testData); offset += size {
			end := offset + size
			if end > len(testData) {
				end = len(testData)
			}
			tokens, err := parser.Feed(testData[offset:end])
			if err != nil {
				t.Fatalf("Feed size %d offset %d: %v", size, offset, err)
			}
			data = append(data, tokens...)
		}
		tokens, err := parser.Feed("")
		if err != nil {
			t.Fatalf("Feed EOF size %d: %v", size, err)
		}
		data = append(data, tokens...)
		if !parser.IsEOF() {
			t.Errorf("size %d: IsEOF = false", size)
		}
		if len(data) != len(testData) || strings.Join(data, "") != testData {
			t.Errorf("size %d: got %q, want %q", size, strings.Join(data, ""), testData)
		}
		// Feeding after EOF is an error.
		if _, err := parser.Feed("x"); err == nil {
			t.Errorf("Feed after EOF expected error")
		} else {
			var parseError *ParseError
			if !errors.As(err, &parseError) {
				t.Errorf("Feed after EOF error type %T", err)
			}
		}
	}
}

func TestMiscParserPeek(t *testing.T) {
	parse := func(p *Parser[string], emit func(string)) error {
		for {
			peeked, err := p.Peek1()
			if err != nil {
				var eof *ParseEOF
				if errors.As(err, &eof) {
					return nil
				}
				return err
			}
			read, err := p.Read1()
			if err != nil {
				return err
			}
			emit(peeked + "|" + read)
		}
	}
	parser := NewParser(parse)
	tokens, err := parser.Feed("abc")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if !reflect.DeepEqual(tokens, []string{"a|a", "b|b", "c|c"}) {
		t.Errorf("peek tokens = %v", tokens)
	}
	if eofTokens, err := parser.Feed(""); err != nil || len(eofTokens) != 0 {
		t.Errorf("Feed EOF = %v, %v", eofTokens, err)
	}
}

func TestMiscParserTimeout(t *testing.T) {
	parse := func(p *Parser[string], emit func(string)) error {
		data, err := p.Read1()
		if err != nil {
			return err
		}
		emit(data)
		_, err = p.Read1(1.0)
		if err != nil {
			var timeout *ParseTimeout
			if errors.As(err, &timeout) {
				emit("timeout")
				return nil
			}
			var eof *ParseEOF
			if errors.As(err, &eof) {
				return nil
			}
			return err
		}
		emit("unexpected")
		return nil
	}
	now := 100.0
	originalGetTime := GetTime
	GetTime = func() float64 { return now }
	defer func() { GetTime = originalGetTime }()

	parser := NewParser(parse)
	tokens, err := parser.Feed("a")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if !reflect.DeepEqual(tokens, []string{"a"}) {
		t.Errorf("first tokens = %v", tokens)
	}
	// Before the timeout nothing is produced.
	if timedOut, tickErr := parser.Tick(); tickErr != nil || len(timedOut) != 0 {
		t.Errorf("Tick before timeout = %v, %v", timedOut, tickErr)
	}
	now += 2.0
	timedOut, err := parser.Tick()
	if err != nil {
		t.Fatalf("Tick after timeout: %v", err)
	}
	if !reflect.DeepEqual(timedOut, []string{"timeout"}) {
		t.Errorf("Tick after timeout = %v, want [timeout]", timedOut)
	}
	if timedOut, tickErr := parser.Tick(); tickErr != nil || len(timedOut) != 0 {
		t.Errorf("second Tick = %v, %v", timedOut, tickErr)
	}
}

func TestMiscParseErrors(t *testing.T) {
	eofErr := NewParseEOF()
	if eofErr.Error() == "" {
		t.Error("ParseEOF message empty")
	}
	var parseError *ParseError
	if !errors.As(eofErr, &parseError) {
		t.Error("ParseEOF does not unwrap to ParseError")
	}
	timeoutErr := NewParseTimeout()
	if !errors.As(timeoutErr, &parseError) {
		t.Error("ParseTimeout does not unwrap to ParseError")
	}
	direct := NewParseError("boom")
	if direct.Error() != "boom" {
		t.Errorf("ParseError = %q", direct.Error())
	}
}

// ---------------------------------------------------------------------------
// keyboard_protocol.go (maps defined in xterm_parser.go)
// ---------------------------------------------------------------------------

func TestMiscKeyboardProtocol(t *testing.T) {
	expected := map[string]string{
		"27u":  "escape",
		"13u":  "enter",
		"9u":   "tab",
		"127u": "backspace",
		"2~":   "insert",
		"3~":   "delete",
		"1D":   "left",
		"1C":   "right",
		"1A":   "up",
		"1B":   "down",
		"5~":   "pageup",
		"6~":   "pagedown",
		"1P":   "f1",
	}
	for code, name := range expected {
		if got, ok := FunctionalKeys[code]; !ok || got != name {
			t.Errorf("FunctionalKeys[%q] = %q, %v; want %q", code, got, ok, name)
		}
	}
	for _, modifier := range []string{
		"left_shift", "left_alt", "left_control", "left_hyper", "left_meta",
		"left_super", "right_shift", "right_alt", "right_control", "right_hyper",
		"right_meta", "right_super", "iso_level3_shift", "iso_level5_shift",
	} {
		if _, ok := ModifierFunctionalKeys[modifier]; !ok {
			t.Errorf("ModifierFunctionalKeys missing %q", modifier)
		}
	}
	if len(FunctionalKeys) < 40 {
		t.Errorf("FunctionalKeys has only %d entries", len(FunctionalKeys))
	}
}

// ---------------------------------------------------------------------------
// files.go
// ---------------------------------------------------------------------------

func TestMiscGenerateDatetimeFilename(t *testing.T) {
	now := time.Date(2023, 1, 2, 3, 4, 5, 123456000, time.Local)
	tests := []struct {
		prefix string
		suffix string
		format string
		want   string
	}{
		{"foo", ".txt", "", "foo_2023-01-02T03_04_05_123456.txt"},
		{"foo", ".txt", "%Y-%m-%d %H:%M:%S", "foo_2023-01-02_03_04_05.txt"},
		{"a:b", ".log", "%d/%m/%Y", "a_b_02_01_2023.log"},
		{"x", "", "%Y%m%dT%H%M%S", "x_20230102T030405"},
		{"a<>?*|", ".x", "%Y", "a______2023.x"},
	}
	for _, test := range tests {
		got := txpycompat.GenerateDatetimeFilenameAt(now, test.prefix, test.suffix, test.format)
		if got != test.want {
			t.Errorf("GenerateDatetimeFilenameAt(%q, %q, %q) = %q, want %q", test.prefix, test.suffix, test.format, got, test.want)
		}
	}
	// No microseconds: ISO format omits the fractional part.
	noMicro := time.Date(2023, 1, 2, 3, 4, 5, 0, time.Local)
	if got := txpycompat.GenerateDatetimeFilenameAt(noMicro, "foo", ".txt", ""); got != "foo_2023-01-02T03_04_05.txt" {
		t.Errorf("isoformat without microseconds = %q", got)
	}
	generated := txpycompat.GenerateDatetimeFilename("prefix", ".suffix", "%Y")
	if !strings.HasPrefix(generated, "prefix_") || !strings.HasSuffix(generated, ".suffix") {
		t.Errorf("GenerateDatetimeFilename = %q", generated)
	}
}

// ---------------------------------------------------------------------------
// path.go
// ---------------------------------------------------------------------------

type miscPathLike string

func (p miscPathLike) String() string { return string(p) }

type miscBasePathProvider struct {
	base string
}

func (p miscBasePathProvider) BasePath() string { return p.base }

type miscRegisteredPathType struct{}

func TestMiscCSSPathTypeAsList(t *testing.T) {
	tests := []struct {
		input   any
		want    []string
		wantErr bool
	}{
		{"foo.css", []string{"foo.css"}, false},
		{[]string{"a.css", "b.css"}, []string{"a.css", "b.css"}, false},
		{[]any{"a.css", miscPathLike("b.css")}, []string{"a.css", "b.css"}, false},
		{miscPathLike("c.css"), []string{"c.css"}, false},
		{[]miscPathLike{"d.css"}, []string{"d.css"}, false},
		{[]string{}, []string{}, false},
		{123, nil, true},
		{nil, nil, true},
		{[]any{"a.css", 42}, nil, true},
	}
	for _, test := range tests {
		got, err := CSSPathTypeAsList(test.input)
		if test.wantErr {
			if err == nil {
				t.Errorf("CSSPathTypeAsList(%v) expected error", test.input)
				continue
			}
			var pathError *CSSPathError
			if !errors.As(err, &pathError) {
				t.Errorf("CSSPathTypeAsList(%v) error type %T", test.input, err)
			}
			if pathError.Error() != "Expected a str, Path or list[str | Path] for the CSS_PATH." {
				t.Errorf("CSSPathError message = %q", pathError.Error())
			}
			continue
		}
		if err != nil {
			t.Errorf("CSSPathTypeAsList(%v): %v", test.input, err)
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("CSSPathTypeAsList(%v) = %v, want %v", test.input, got, test.want)
		}
	}
	if got := CSSPathTypeAsListUnchecked(123); got != nil {
		t.Errorf("CSSPathTypeAsListUnchecked(123) = %v", got)
	}
	if got := CSSPathTypeAsListUnchecked("a.css"); !reflect.DeepEqual(got, []string{"a.css"}) {
		t.Errorf("CSSPathTypeAsListUnchecked(a.css) = %v", got)
	}
}

func TestMiscMakePathObjectRelative(t *testing.T) {
	dir := t.TempDir()
	expected := filepath.Join(dir, "sub", "app.css")
	got, err := MakePathObjectRelative("sub/app.css", miscBasePathProvider{base: dir})
	if err != nil {
		t.Fatalf("MakePathObjectRelative: %v", err)
	}
	if resolved, symlinkErr := filepath.EvalSymlinks(dir); symlinkErr == nil {
		expected = filepath.Join(resolved, "sub", "app.css")
	}
	if got != expected {
		t.Errorf("MakePathObjectRelative = %q, want %q", got, expected)
	}
	// Absolute paths are returned unchanged (cleaned).
	absolute := filepath.Join(dir, "a", "..", "b.css")
	if absoluteGot, absErr := MakePathObjectRelative(absolute, miscBasePathProvider{base: dir}); absErr != nil || absoluteGot != filepath.Clean(absolute) {
		t.Errorf("MakePathObjectRelative absolute = %q, %v", absoluteGot, absErr)
	}
	// Registered base path for a type.
	RegisterCSSBasePath(miscRegisteredPathType{}, dir)
	registered, err := MakePathObjectRelative("x.css", miscRegisteredPathType{})
	if err != nil {
		t.Fatalf("registered MakePathObjectRelative: %v", err)
	}
	wantRegistered := filepath.Join(dir, "x.css")
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		wantRegistered = filepath.Join(resolved, "x.css")
	}
	if registered != wantRegistered {
		t.Errorf("registered MakePathObjectRelative = %q, want %q", registered, wantRegistered)
	}
}

// ---------------------------------------------------------------------------
// pad.go and render.go
// ---------------------------------------------------------------------------

func TestMiscHorizontalPad(t *testing.T) {
	console := richconsole.NewConsole(richconsole.WithWidth(10), richconsole.WithColorSystem(nil))
	options := console.Options()
	padStyle := richstyle.NewStyle(richstyle.WithBgcolor(richcolor.ColorFromRGB(255, 0, 0)))

	// Measure adds left + right padding.
	padded := txrender.NewHorizontalPad(richcore.NewText("hello"), 2, 3, padStyle, richgeometry.JustifyLeft)
	measurement := padded.Measure(console, options)
	if measurement.Minimum != 10 || measurement.Maximum != 10 {
		t.Errorf("HorizontalPad.Measure = %+v, want minimum=10 maximum=10", measurement)
	}

	// Render aligns each line independently (oracle from Python textual).
	tests := []struct {
		justify richgeometry.JustifyMethod
		want    string
	}{
		{richgeometry.JustifyLeft, "  hi      \n"},
		{richgeometry.JustifyCenter, "   hi     \n"},
		{richgeometry.JustifyRight, "     hi   \n"},
	}
	for _, test := range tests {
		pad := txrender.NewHorizontalPad(richcore.NewText("hi"), 2, 3, padStyle, test.justify)
		segments := pad.Render(console, options)
		if got := miscSegmentsText(segments); got != test.want {
			t.Errorf("HorizontalPad(%s).Render = %q, want %q", test.justify, got, test.want)
		}
	}
	// Wrapping renderable.
	wide := txrender.NewHorizontalPad(richcore.NewText("hello world"), 1, 1, padStyle, richgeometry.JustifyLeft)
	segments := wide.Render(console, options)
	if got := miscSegmentsText(segments); got != " hello    \n world    \n" {
		t.Errorf("HorizontalPad wrapping = %q", got)
	}

	// render.Measure: strings use cell width; nil container uses default.
	if got := txrender.Measure(console, "hello", 10, nil); got != 5 {
		t.Errorf("Measure(string) = %d, want 5", got)
	}
	if got := txrender.Measure(console, "木", 10, nil); got != 2 {
		t.Errorf("Measure(wide string) = %d, want 2", got)
	}
	containerWidth := 20
	if got := txrender.Measure(console, richcore.NewText("hello"), 10, &containerWidth); got != 5 {
		t.Errorf("Measure(Text) = %d, want 5", got)
	}
	if got := txrender.Measure(console, struct{}{}, 10, nil); got != 10 {
		t.Errorf("Measure(unmeasurable) = %d, want default 10", got)
	}
}

// ---------------------------------------------------------------------------
// messages.go
// ---------------------------------------------------------------------------

func TestMiscMessages(t *testing.T) {
	if NewCloseMessages() == nil || NewInvokeLater(func() error { return nil }) == nil || NewPrompt() == nil {
		t.Error("internal message constructors returned nil")
	}
	prune := NewPrune()
	if prune.Bubble() {
		t.Error("Prune should not bubble")
	}
	if !prune.Verbose() {
		t.Error("Prune should be verbose")
	}
	exit := NewExitApp()
	if !exit.Bubble() || !exit.Verbose() {
		t.Errorf("ExitApp flags: bubble=%v verbose=%v", exit.Bubble(), exit.Verbose())
	}
	scroll := NewUpdateScroll()
	if !scroll.Bubble() || !scroll.Verbose() {
		t.Errorf("UpdateScroll flags: bubble=%v verbose=%v", scroll.Bubble(), scroll.Verbose())
	}
	if !scroll.CanReplace(NewUpdateScroll()) || scroll.CanReplace(NewPrune()) {
		t.Error("UpdateScroll.CanReplace incorrect")
	}
	layoutA := NewLayoutMessage("a")
	layoutB := NewLayoutMessage("b")
	if !layoutA.CanReplace(layoutB) || layoutA.CanReplace(NewPrune()) {
		t.Error("Layout.CanReplace incorrect")
	}
	widgetA := struct{ name string }{"a"}
	widgetA2 := struct{ name string }{"a"}
	widgetB := struct{ name string }{"b"}
	updateA := NewUpdate(widgetA)
	updateA2 := NewUpdate(widgetA2)
	updateB := NewUpdate(widgetB)
	if !updateA.Equal(updateA2) || updateA.Equal(updateB) || updateA.Equal("nope") {
		t.Error("Update.Equal incorrect")
	}
	if !updateA.CanReplace(updateA2) || updateA.CanReplace(updateB) {
		t.Error("Update.CanReplace incorrect")
	}
	region := txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}
	scrollTo := NewScrollToRegion(region)
	if scrollTo.Region != region || scrollTo.Bubble() {
		t.Errorf("ScrollToRegion = %+v", scrollTo)
	}
	// init() registered message metadata.
	meta := MessageMetaFor((*Prune)(nil))
	if meta.Verbose != true || meta.Bubble != false {
		t.Errorf("Prune metadata = %+v", meta)
	}
}

// ---------------------------------------------------------------------------
// on.go
// ---------------------------------------------------------------------------

type miscControlMessage struct {
	Message
	Widget any
}

func (m *miscControlMessage) Control() any { return m.Widget }

type miscDerivedControlMessage struct {
	miscControlMessage
}

func TestMiscOnBindings(t *testing.T) {
	// Bad selector syntax is reported at registration time.
	pump := NewMessagePump(nil)
	if _, err := pump.OnSelector("#ok", func(message *miscControlMessage) {}); err != nil {
		t.Fatalf("OnSelector(#ok): %v", err)
	}
	if _, err := pump.OnSelector("@", func(message *miscControlMessage) {}); err == nil {
		t.Error("OnSelector with bad selector expected error")
	} else {
		var decoratorError *OnDecoratorError
		if !errors.As(err, &decoratorError) {
			t.Errorf("error type %T, want *OnDecoratorError", err)
		}
		if !strings.Contains(err.Error(), "Unable to parse selector '@' for control; check for syntax errors") {
			t.Errorf("bad selector error = %q", err.Error())
		}
	}

	// A selector matches the message's control widget.
	widget := newMiscDOMNode("foo")
	otherWidget := newMiscDOMNode("bar")
	var matched []string
	selectorPump := NewMessagePump(nil)
	if _, err := selectorPump.OnSelector("#foo", func(message *miscControlMessage) {
		matched = append(matched, "#foo")
	}); err != nil {
		t.Fatalf("OnSelector(#foo): %v", err)
	}
	for _, test := range []struct {
		name   string
		widget any
		want   int
	}{
		{"matching widget", widget, 1},
		{"other widget", otherWidget, 0},
		{"nil control", nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := len(matched)
			message := &miscControlMessage{Widget: test.widget}
			if err := selectorPump.DispatchMessage(message); err != nil {
				t.Fatalf("DispatchMessage: %v", err)
			}
			if got := len(matched) - before; got != test.want {
				t.Errorf("matches = %d, want %d", got, test.want)
			}
		})
	}

	// A control that is not a widget raises OnNoWidget.
	badPump := NewMessagePump(nil)
	if _, err := badPump.OnSelector("#foo", func(message *miscControlMessage) {}); err != nil {
		t.Fatalf("OnSelector: %v", err)
	}
	err := badPump.DispatchMessage(&miscControlMessage{Widget: "not a widget"})
	var onNoWidget *OnNoWidget
	if !errors.As(err, &onNoWidget) {
		t.Errorf("non-widget control error = %v, want *OnNoWidget", err)
	}

	// OnMessage matches exact and derived (embedded) message types without a
	// selector.
	typedPump := NewMessagePump(nil)
	calls := 0
	unsubscribe := typedPump.OnMessage(func(message *miscControlMessage) { calls++ })
	for _, message := range []MessageItem{
		&miscControlMessage{Widget: widget},
		&miscDerivedControlMessage{miscControlMessage: miscControlMessage{Widget: widget}},
	} {
		if err := typedPump.DispatchMessage(message); err != nil {
			t.Fatalf("DispatchMessage(%T): %v", message, err)
		}
	}
	if calls != 2 {
		t.Errorf("OnMessage handler calls = %d, want 2", calls)
	}
	unsubscribe()
	if err := typedPump.DispatchMessage(&miscControlMessage{}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("unsubscribed handler calls = %d, want 2", calls)
	}
	if err := typedPump.DispatchMessage(NewPrune()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("handler called for unrelated message: calls = %d", calls)
	}
}

// ---------------------------------------------------------------------------
// suggester.go
// ---------------------------------------------------------------------------

type miscSuggestionTarget struct {
	messages []any
}

func (t *miscSuggestionTarget) PostMessage(message any) bool {
	t.messages = append(t.messages, message)
	return true
}

func TestMiscSuggestFromList(t *testing.T) {
	countries := []string{"England", "Scotland", "Portugal", "Spain", "France"}
	suggester := NewSuggestFromList(countries)
	if !suggester.CaseSensitive {
		t.Error("SuggestFromList default CaseSensitive = false, want true")
	}
	if !reflect.DeepEqual(suggester.Suggestions(), countries) {
		t.Errorf("Suggestions = %v", suggester.Suggestions())
	}
	tests := []struct {
		value      string
		suggestion string
		ok         bool
	}{
		{"P", "Portugal", true},
		{"p", "", false},
		{"S", "Scotland", true},
		{"Fra", "France", true},
		{"", "England", true},
		{"Z", "", false},
	}
	for _, test := range tests {
		got, ok := suggester.GetSuggestion(test.value)
		if got != test.suggestion || ok != test.ok {
			t.Errorf("GetSuggestion(%q) = (%q, %v), want (%q, %v)", test.value, got, ok, test.suggestion, test.ok)
		}
	}

	// Case-insensitive list still suggests the canonical casing.
	insensitive := NewSuggestFromList(countries, WithSuggestFromListCaseSensitive(false))
	if insensitive.CaseSensitive {
		t.Error("SuggestFromList(insensitive) CaseSensitive = true")
	}
	if got, ok := insensitive.GetSuggestion("p"); got != "Portugal" || !ok {
		t.Errorf("insensitive GetSuggestion(p) = (%q, %v)", got, ok)
	}
	// Unicode casefolding.
	sharpS := NewSuggestFromList([]string{"Straße"}, WithSuggestFromListCaseSensitive(false))
	if got, ok := sharpS.GetSuggestion("strasse"); got != "Straße" || !ok {
		t.Errorf("casefold GetSuggestion(strasse) = (%q, %v)", got, ok)
	}
	// Through GetSuggestionFor the incoming value is casefolded first.
	sharpTarget := &miscSuggestionTarget{}
	sharpS.GetSuggestionFor(sharpTarget, "STRASSE")
	if len(sharpTarget.messages) != 1 {
		t.Fatalf("GetSuggestionFor STRASSE messages = %v", sharpTarget.messages)
	}
	if ready := sharpTarget.messages[0].(*SuggestionReady); ready.Value != "STRASSE" || ready.Suggestion != "Straße" {
		t.Errorf("GetSuggestionFor STRASSE ready = %+v", ready)
	}

	// GetSuggestionFor posts SuggestionReady to the requester.
	target := &miscSuggestionTarget{}
	suggester.GetSuggestionFor(target, "P")
	if len(target.messages) != 1 {
		t.Fatalf("GetSuggestionFor messages = %v", target.messages)
	}
	ready, ok := target.messages[0].(*SuggestionReady)
	if !ok {
		t.Fatalf("message type %T, want *SuggestionReady", target.messages[0])
	}
	if ready.Value != "P" || ready.Suggestion != "Portugal" {
		t.Errorf("SuggestionReady = %+v", ready)
	}
	// No suggestion -> no message.
	target.messages = nil
	suggester.GetSuggestionFor(target, "Z")
	if len(target.messages) != 0 {
		t.Errorf("GetSuggestionFor no match posted %v", target.messages)
	}
}

func TestMiscSuggesterCaching(t *testing.T) {
	calls := 0
	suggester := NewSuggester(func(value string) (string, bool) {
		calls++
		if value == "hel" {
			return "hello", true
		}
		return "", false
	})
	if suggester.Cache == nil {
		t.Fatal("default Suggester should have a cache")
	}
	if !reflect.DeepEqual(DefaultSuggesterConfig(), SuggesterConfig{UseCache: true, CaseSensitive: false}) {
		t.Errorf("DefaultSuggesterConfig = %+v", DefaultSuggesterConfig())
	}
	target := &miscSuggestionTarget{}
	suggester.GetSuggestionFor(target, "HEL")
	// Cache is keyed by the casefolded value; the callback receives it.
	if calls != 1 {
		t.Errorf("calls after first = %d", calls)
	}
	suggester.GetSuggestionFor(target, "hel")
	if calls != 1 {
		t.Errorf("calls after cached = %d, want 1", calls)
	}
	if len(target.messages) != 2 {
		t.Fatalf("messages = %v", target.messages)
	}
	first := target.messages[0].(*SuggestionReady)
	if first.Value != "HEL" || first.Suggestion != "hello" {
		t.Errorf("first message = %+v", first)
	}
	// Missing suggestions are cached too.
	suggester.GetSuggestionFor(target, "xyz")
	suggester.GetSuggestionFor(target, "xyz")
	if calls != 2 {
		t.Errorf("calls after cached miss = %d, want 2", calls)
	}
	if len(target.messages) != 2 {
		t.Errorf("missing suggestion posted messages: %v", target.messages)
	}

	// Cache can be disabled.
	noCacheCalls := 0
	noCache := NewSuggester(func(value string) (string, bool) {
		noCacheCalls++
		return "x", true
	}, WithSuggesterUseCache(false))
	if noCache.Cache != nil {
		t.Error("UseCache(false) still created a cache")
	}
	noCache.GetSuggestionFor(target, "a")
	noCache.GetSuggestionFor(target, "a")
	if noCacheCalls != 2 {
		t.Errorf("no-cache calls = %d, want 2", noCacheCalls)
	}

	// Case-sensitive suggester.
	sensitiveCalls := []string{}
	sensitive := NewSuggester(func(value string) (string, bool) {
		sensitiveCalls = append(sensitiveCalls, value)
		return "", false
	}, WithSuggesterCaseSensitive(true))
	sensitive.GetSuggestionFor(target, "AbC")
	if len(sensitiveCalls) != 1 || sensitiveCalls[0] != "AbC" {
		t.Errorf("case sensitive callback values = %v", sensitiveCalls)
	}
	if got, ok := sensitive.GetSuggestion("AbC"); ok || got != "" {
		t.Errorf("GetSuggestion without function = %q, %v", got, ok)
	}
	// Nil suggester safety.
	var nilSuggester *Suggester
	nilSuggester.GetSuggestionFor(target, "x")
	if _, ok := nilSuggester.GetSuggestion("x"); ok {
		t.Error("nil Suggester.GetSuggestion returned ok")
	}
}

// ---------------------------------------------------------------------------
// rlock.go
// ---------------------------------------------------------------------------

func TestMiscRLock(t *testing.T) {
	lock := NewRLock()
	if lock.IsLocked() {
		t.Fatal("new RLock is locked")
	}
	lock.Acquire()
	if !lock.IsLocked() {
		t.Fatal("RLock not locked after Acquire")
	}
	// Re-entrant.
	lock.Acquire()
	if !lock.IsLocked() {
		t.Fatal("RLock not locked after second Acquire")
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("first Release: %v", err)
	}
	if !lock.IsLocked() {
		t.Fatal("RLock unlocked too early")
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("second Release: %v", err)
	}
	if lock.IsLocked() {
		t.Fatal("RLock still locked after final Release")
	}
	if err := lock.Release(); err == nil {
		t.Fatal("extra Release expected error")
	} else if err.Error() != "RLock.release called too many times" {
		t.Errorf("Release error = %q", err.Error())
	}

	// Lock/Unlock aliases and WithLock.
	lock.Lock()
	if !lock.IsLocked() {
		t.Error("Lock did not lock")
	}
	lock.Unlock()
	if lock.IsLocked() {
		t.Error("Unlock did not unlock")
	}
	called := false
	lock.WithLock(func() {
		if !lock.IsLocked() {
			t.Error("WithLock fn did not hold lock")
		}
		called = true
	})
	if !called || lock.IsLocked() {
		t.Errorf("WithLock called=%v locked=%v", called, lock.IsLocked())
	}

	// Another goroutine blocks until the lock is released.
	lock.Acquire()
	started := make(chan struct{})
	acquired := make(chan struct{})
	go func() {
		close(started)
		lock.Acquire()
		close(acquired)
		lock.Release()
	}()
	<-started
	select {
	case <-acquired:
		t.Fatal("other goroutine acquired locked RLock")
	case <-time.After(20 * time.Millisecond):
	}
	lock.Release()
	select {
	case <-acquired:
	case <-time.After(2 * time.Second):
		t.Fatal("other goroutine did not acquire RLock after release")
	}
}

// ---------------------------------------------------------------------------
// file_monitor.go
// ---------------------------------------------------------------------------

func TestMiscFileMonitor(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.txt")
	second := filepath.Join(dir, "second.txt")
	if err := os.WriteFile(first, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	if err := os.Chtimes(first, base, base); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(second, base, base); err != nil {
		t.Fatal(err)
	}
	calls := 0
	monitor := NewFileMonitor([]string{second, first}, func() error { calls++; return nil })
	if got := monitor.Paths(); !reflect.DeepEqual(got, []string{first, second}) {
		t.Errorf("Paths = %v", got)
	}
	if monitor.Callback() == nil {
		t.Error("Callback = nil")
	}
	if monitor.Check() {
		t.Error("Check on fresh monitor returned true")
	}
	if monitor.Check() {
		t.Error("second Check returned true without changes")
	}
	// Touch the file to simulate a change.
	touched := base.Add(10 * time.Minute)
	if err := os.Chtimes(first, touched, touched); err != nil {
		t.Fatal(err)
	}
	if !monitor.Check() {
		t.Error("Check after modification returned false")
	}
	if monitor.Check() {
		t.Error("Check after reporting change returned true")
	}
	// Call invokes the callback when changed.
	if err := monitor.Call(); err != nil || calls != 0 {
		t.Errorf("Call without change: calls=%d err=%v", calls, err)
	}
	later := touched.Add(time.Minute)
	if err := os.Chtimes(second, later, later); err != nil {
		t.Fatal(err)
	}
	if err := monitor.Call(); err != nil {
		t.Fatalf("Call after change: %v", err)
	}
	if calls != 1 {
		t.Errorf("callback calls = %d, want 1", calls)
	}
	// AddPaths monitors new files.
	third := filepath.Join(dir, "third.txt")
	if err := os.WriteFile(third, []byte("three"), 0o644); err != nil {
		t.Fatal(err)
	}
	thirdTime := later.Add(time.Minute)
	if err := os.Chtimes(third, thirdTime, thirdTime); err != nil {
		t.Fatal(err)
	}
	monitor.AddPaths(third)
	if !monitor.Check() {
		t.Error("Check after AddPaths with newer file returned false")
	}
	// Missing files are treated as modified time 0.
	missing := filepath.Join(dir, "missing.txt")
	missingMonitor := NewFileMonitor([]string{missing}, nil)
	if missingMonitor.Check() {
		t.Error("missing file monitor Check = true")
	}
	if err := missingMonitor.OnChange(); err != nil {
		t.Errorf("OnChange with nil callback: %v", err)
	}
	if err := os.WriteFile(missing, []byte("now exists"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !missingMonitor.Check() {
		t.Error("Check after missing file created = false")
	}
}

// ---------------------------------------------------------------------------
// walk.go
// ---------------------------------------------------------------------------

type miscDOMNode struct {
	DOMNode
}

func newMiscDOMNode(id string) *miscDOMNode {
	node := &miscDOMNode{}
	options := []DOMNodeOption{}
	if id != "" {
		options = append(options, WithDOMID(id))
	}
	node.Init(node, nil, options...)
	return node
}

func miscMustAddChild(t *testing.T, parent any, child any) {
	t.Helper()
	p := domNodeOf(parent)
	if err := p.AddChild(child); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
}

func miscNodeIDs(nodes []any) []string {
	ids := make([]string, len(nodes))
	for index, node := range nodes {
		if dom := domNodeOf(node); dom != nil {
			ids[index] = dom.ID()
		} else {
			ids[index] = fmt.Sprintf("%v", node)
		}
	}
	return ids
}

func TestMiscWalkDepthAndBreadth(t *testing.T) {
	root := newMiscDOMNode("root")
	a := newMiscDOMNode("a")
	a1 := newMiscDOMNode("a1")
	b := newMiscDOMNode("b")
	miscMustAddChild(t, root, a)
	miscMustAddChild(t, a, a1)
	miscMustAddChild(t, root, b)

	depth := []any{}
	for node := range WalkDepthFirst(root, nil) {
		depth = append(depth, node)
	}
	if got := miscNodeIDs(depth); !reflect.DeepEqual(got, []string{"root", "a", "a1", "b"}) {
		t.Errorf("WalkDepthFirst = %v", got)
	}
	depthNoRoot := []any{}
	for node := range WalkDepthFirst(root, nil, false) {
		depthNoRoot = append(depthNoRoot, node)
	}
	if got := miscNodeIDs(depthNoRoot); !reflect.DeepEqual(got, []string{"a", "a1", "b"}) {
		t.Errorf("WalkDepthFirst without root = %v", got)
	}

	breadth := []any{}
	for node := range WalkBreadthFirst(root, nil) {
		breadth = append(breadth, node)
	}
	if got := miscNodeIDs(breadth); !reflect.DeepEqual(got, []string{"root", "a", "b", "a1"}) {
		t.Errorf("WalkBreadthFirst = %v", got)
	}
	breadthNoRoot := []any{}
	for node := range WalkBreadthFirst(root, nil, false) {
		breadthNoRoot = append(breadthNoRoot, node)
	}
	if got := miscNodeIDs(breadthNoRoot); !reflect.DeepEqual(got, []string{"a", "b", "a1"}) {
		t.Errorf("WalkBreadthFirst without root = %v", got)
	}

	// Filter by type / exemplar.
	onlyRootType := []any{}
	for node := range WalkDepthFirst(root, reflect.TypeOf(&miscDOMNode{})) {
		onlyRootType = append(onlyRootType, node)
	}
	if got := miscNodeIDs(onlyRootType); !reflect.DeepEqual(got, []string{"root", "a", "a1", "b"}) {
		t.Errorf("WalkDepthFirst filtered by type = %v", got)
	}
	// Filter by predicate.
	byID := func(target string) func(any) bool {
		return func(value any) bool {
			dom := domNodeOf(value)
			return dom != nil && dom.ID() == target
		}
	}
	bOnly := []any{}
	for node := range WalkDepthFirst(root, byID("b")) {
		bOnly = append(bOnly, node)
	}
	if got := miscNodeIDs(bOnly); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("WalkDepthFirst predicate = %v", got)
	}
	missing := []any{}
	for node := range WalkBreadthFirst(root, byID("missing")) {
		missing = append(missing, node)
	}
	if len(missing) != 0 {
		t.Errorf("WalkBreadthFirst no matches = %v", miscNodeIDs(missing))
	}
	// Nil root yields nothing.
	for range WalkDepthFirst(nil, nil) {
		t.Error("WalkDepthFirst(nil) yielded")
	}
	for range WalkBreadthFirst(nil, nil) {
		t.Error("WalkBreadthFirst(nil) yielded")
	}

	// WalkBreadthSearchID.
	if got := WalkBreadthSearchID(root, "a1"); domNodeOf(got) == nil || domNodeOf(got).ID() != "a1" {
		t.Errorf("WalkBreadthSearchID(a1) = %v", got)
	}
	if got := WalkBreadthSearchID(root, "root"); domNodeOf(got) == nil || domNodeOf(got).ID() != "root" {
		t.Errorf("WalkBreadthSearchID(root) = %v", got)
	}
	if got := WalkBreadthSearchID(root, "root", false); got != nil {
		t.Errorf("WalkBreadthSearchID(root, withRoot=false) = %v", got)
	}
	if got := WalkBreadthSearchID(root, "nope"); got != nil {
		t.Errorf("WalkBreadthSearchID(nope) = %v", got)
	}
	if got := WalkBreadthSearchID(nil, "a"); got != nil {
		t.Errorf("WalkBreadthSearchID(nil) = %v", got)
	}
}

type miscSelectableNode struct {
	DOMNode
	Order        [2]int
	SelectRegion txgeom.Region
	Container    bool
	Selectable   bool
}

func (n *miscSelectableNode) IsContainer() bool            { return n.Container }
func (n *miscSelectableNode) AllowSelect() bool            { return n.Selectable }
func (n *miscSelectableNode) ContentRegion() txgeom.Region { return n.SelectRegion }
func (n *miscSelectableNode) SelectionOrder() [2]int       { return n.Order }

func newMiscSelectableNode(id string, order int, region txgeom.Region, container, selectable bool) *miscSelectableNode {
	node := &miscSelectableNode{
		Order:        [2]int{order, 0},
		SelectRegion: region,
		Container:    container,
		Selectable:   selectable,
	}
	node.Init(node, nil, WithDOMID(id))
	return node
}

func TestMiscWalkSelectableWidgets(t *testing.T) {
	root := newMiscSelectableNode("root", 0, txgeom.Region{X: 0, Y: 0, Width: 20, Height: 20}, true, false)
	c2 := newMiscSelectableNode("c2", 1, txgeom.Region{X: 10, Y: 0, Width: 5, Height: 5}, false, true)
	c1 := newMiscSelectableNode("c1", 2, txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}, false, true)
	c3 := newMiscSelectableNode("c3", 3, txgeom.Region{X: 10, Y: 10, Width: 5, Height: 5}, true, true)
	c4 := newMiscSelectableNode("c4", 0, txgeom.Region{X: 10, Y: 10, Width: 5, Height: 5}, false, true)
	miscMustAddChild(t, root, c2)
	miscMustAddChild(t, root, c1)
	miscMustAddChild(t, root, c3)
	miscMustAddChild(t, c3, c4)

	// Without containers, each selectable widget is yielded in selection
	// order; containers themselves are not selectable.
	var order []any
	for node := range WalkSelectableWidgets(root, txgeom.NewShape(nil), nil) {
		order = append(order, node)
	}
	if got := miscNodeIDs(order); !reflect.DeepEqual(got, []string{"c2", "c1", "c4"}) {
		t.Errorf("WalkSelectableWidgets = %v, want [c2 c1 c4]", got)
	}

	// With root in containers, children are filtered by selection bounds.
	containers := map[*DOMNode]struct{}{domNodeOf(root): {}}
	bounds := txgeom.NewShape([]txgeom.Region{{X: 0, Y: 0, Width: 5, Height: 5}})
	var filtered []any
	for node := range WalkSelectableWidgets(root, bounds, containers) {
		filtered = append(filtered, node)
	}
	if got := miscNodeIDs(filtered); !reflect.DeepEqual(got, []string{"c1"}) {
		t.Errorf("WalkSelectableWidgets filtered = %v, want [c1]", got)
	}

	// Nil root yields nothing.
	for range WalkSelectableWidgets(nil, txgeom.NewShape(nil), nil) {
		t.Error("WalkSelectableWidgets(nil) yielded")
	}
}

// ---------------------------------------------------------------------------
// getters.go
// ---------------------------------------------------------------------------

func TestMiscGettersQueryAndChild(t *testing.T) {
	root := newMiscDOMNode("root")
	label := newMiscDOMNode("label1")
	child := newMiscDOMNode("label2")
	miscMustAddChild(t, root, label)
	miscMustAddChild(t, root, child)
	// label2 is a grandchild of a nested node for query_one.
	nested := newMiscDOMNode("nested")
	miscMustAddChild(t, root, nested)
	deep := newMiscDOMNode("deep")
	miscMustAddChild(t, nested, deep)

	query := NewQueryOne("#label1")
	got, err := query.Get(root)
	if err != nil {
		t.Fatalf("QueryOneGetter.Get: %v", err)
	}
	if domNodeOf(got).ID() != "label1" {
		t.Errorf("QueryOneGetter returned %v", domRepr(got))
	}
	if deepGot, deepErr := NewQueryOne("#deep").Get(root); deepErr != nil || domNodeOf(deepGot).ID() != "deep" {
		t.Errorf("QueryOneGetter deep = %v, %v", deepGot, deepErr)
	}
	if _, getErr := NewQueryOne("#missing").Get(root); getErr == nil {
		t.Error("QueryOneGetter missing expected error")
	} else {
		var noMatches *NoMatches
		if !errors.As(getErr, &noMatches) {
			t.Errorf("missing error type %T, want *NoMatches", getErr)
		}
	}
	wrongType := NewQueryOne("#label1", reflect.TypeOf(0))
	if _, getErr := wrongType.Get(root); getErr == nil {
		t.Error("QueryOneGetter wrong type expected error")
	} else {
		var wrongTypeError *WrongType
		if !errors.As(getErr, &wrongTypeError) {
			t.Errorf("wrong type error type %T, want *WrongType", getErr)
		}
	}
	// Nil node.
	if _, getErr := query.Get(nil); getErr == nil {
		t.Error("QueryOneGetter.Get(nil) expected error")
	}
	var nilQuery *QueryOneGetter
	if _, getErr := nilQuery.Get(root); getErr == nil {
		t.Error("nil QueryOneGetter.Get expected error")
	}

	// child_by_id only considers immediate children.
	byID := NewChildByID("label2")
	got, err = byID.Get(root)
	if err != nil || domNodeOf(got).ID() != "label2" {
		t.Errorf("ChildByIDGetter.Get = %v, %v", got, err)
	}
	if _, err := NewChildByID("deep").Get(root); err == nil {
		t.Error("ChildByIDGetter should not find grandchildren")
	} else {
		var noMatches *NoMatches
		if !errors.As(err, &noMatches) {
			t.Errorf("ChildByID missing error type %T", err)
		} else if noMatches.Error() != "No child found with id='deep'" {
			t.Errorf("NoMatches message = %q", noMatches.Error())
		}
	}
	wrongChild := NewChildByID("label2", reflect.TypeOf(0))
	if _, err := wrongChild.Get(root); err == nil {
		t.Error("ChildByIDGetter wrong type expected error")
	} else {
		var wrongTypeError *WrongType
		if !errors.As(err, &wrongTypeError) {
			t.Errorf("child wrong type error type %T, want *WrongType", err)
		}
	}
	if _, err := byID.Get(nil); err == nil {
		t.Error("ChildByIDGetter.Get(nil) expected error")
	}
	var nilChild *ChildByIDGetter
	if _, err := nilChild.Get(root); err == nil {
		t.Error("nil ChildByIDGetter.Get expected error")
	}
}

// ---------------------------------------------------------------------------
// getters.go (AppGetter)
// ---------------------------------------------------------------------------

type miscWorkerApp struct {
	DOMNode
	manager *WorkerManager
}

func (a *miscWorkerApp) IsExit() bool              { return false }
func (a *miscWorkerApp) Features() map[string]bool { return map[string]bool{} }
func (a *miscWorkerApp) Workers() *WorkerManager   { return a.manager }

func newMiscWorkerApp() *miscWorkerApp {
	app := &miscWorkerApp{}
	app.Init(app, nil)
	app.manager = NewWorkerManager(app)
	return app
}

func TestMiscAppGetter(t *testing.T) {
	app := newMiscWorkerApp()
	// From the active app context variable.
	ctx := txappctx.ActiveApp.Set(context.Background(), app)
	got, err := NewApp().Get(ctx, nil)
	if err != nil || got != app {
		t.Errorf("AppGetter from context = %v, %v", got, err)
	}
	// Type check passes for the right type.
	typed := NewApp(&miscWorkerApp{})
	if got, err := typed.Get(ctx, nil); err != nil || got != app {
		t.Errorf("typed AppGetter = %v, %v", got, err)
	}
	// Lazy func() reflect.Type constructor.
	lazy := NewApp(func() reflect.Type { return reflect.TypeOf(&miscWorkerApp{}) })
	if lazy.AppType == nil {
		t.Error("lazy app getter did not resolve AppType")
	}
	if got, err := lazy.Get(ctx, nil); err != nil || got != app {
		t.Errorf("lazy AppGetter = %v, %v", got, err)
	}
	// Wrong type.
	wrong := NewApp(reflect.TypeOf(0))
	if _, err := wrong.Get(ctx, nil); err == nil {
		t.Error("AppGetter wrong type expected error")
	}
	// No active app and no parent chain.
	if _, err := NewApp().Get(context.Background(), nil); err == nil {
		t.Error("AppGetter expected NoActiveAppError")
	} else {
		var noApp *txappctx.NoActiveAppError
		if !errors.As(err, &noApp) {
			t.Errorf("error type %T, want *NoActiveAppError", err)
		}
	}
	if _, err := NewApp().Get(nil, nil); err == nil { //nolint:staticcheck // intentionally exercises nil-context handling.
		t.Error("AppGetter(nil ctx) expected error")
	}
	// Parent chain fallback (DOMNode.App resolves the AppHost set on the pump).
	node := newMiscDOMNode("")
	node.SetApp(app)
	if got, err := NewApp().Get(context.Background(), node); err != nil || got != app {
		t.Errorf("AppGetter from node chain = %v, %v", got, err)
	}
}

// ---------------------------------------------------------------------------
// await_remove.go and await_complete.go
// ---------------------------------------------------------------------------

func TestMiscAwaitRemove(t *testing.T) {
	var order []int
	tasks := []txreactive.Awaitable{
		AwaitableFunc(func() error { order = append(order, 1); return nil }),
		AwaitableFunc(func() error { order = append(order, 2); return nil }),
	}
	remove := NewAwaitRemove(tasks, func() error { order = append(order, 99); return nil })
	if err := remove.Await(); err != nil {
		t.Fatalf("AwaitRemove.Await: %v", err)
	}
	if !reflect.DeepEqual(order, []int{1, 2, 99}) {
		t.Errorf("order = %v, want [1 2 99]", order)
	}
	// Call is an alias for Await.
	order = nil
	if err := remove.Call(); err != nil {
		t.Fatalf("AwaitRemove.Call: %v", err)
	}
	if !reflect.DeepEqual(order, []int{1, 2, 99}) {
		t.Errorf("Call order = %v", order)
	}
	// Errors propagate but post-remove still runs.
	boom := errors.New("boom")
	order = nil
	failing := NewAwaitRemove([]txreactive.Awaitable{AwaitableFunc(func() error { return boom })}, func() error { order = append(order, 7); return nil })
	if err := failing.Await(); !errors.Is(err, boom) {
		t.Errorf("AwaitRemove error = %v, want boom", err)
	}
	if !reflect.DeepEqual(order, []int{7}) {
		t.Errorf("post-remove after error = %v", order)
	}
	// Convenience constructor.
	order = nil
	fromCallbacks := AwaitRemoveFromCallbacks(func() error { order = append(order, 3); return nil },
		func() error { order = append(order, 1); return nil },
		func() error { order = append(order, 2); return nil },
	)
	if err := fromCallbacks.Await(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []int{1, 2, 3}) {
		t.Errorf("AwaitRemoveFromCallbacks order = %v", order)
	}
	// Nil safety.
	var nilRemove *AwaitRemove
	if err := nilRemove.Await(); err != nil {
		t.Errorf("nil AwaitRemove = %v", err)
	}
	if err := NewAwaitRemove(nil, nil).Await(); err != nil {
		t.Errorf("empty AwaitRemove = %v", err)
	}
}

func TestMiscAwaitComplete(t *testing.T) {
	// Nothing is already done.
	nothing := NothingAwaitComplete()
	if !nothing.IsDone() {
		t.Error("NothingAwaitComplete not done")
	}
	if err := nothing.Await(); err != nil {
		t.Errorf("NothingAwaitComplete.Await: %v", err)
	}
	if result, err := nothing.AwaitResult(); err != nil || !reflect.DeepEqual(result, []any{}) {
		t.Errorf("NothingAwaitComplete.AwaitResult = %v, %v", result, err)
	}
	if nothing.Exception() != nil {
		t.Errorf("NothingAwaitComplete.Exception = %v", nothing.Exception())
	}

	// Concurrent execution: both awaitables start and run concurrently.
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	complete := NewAwaitComplete(
		func() (int, error) {
			started <- struct{}{}
			<-release
			return 1, nil
		},
		func() (string, error) {
			started <- struct{}{}
			<-release
			return "two", nil
		},
	)
	for index := 0; index < 2; index++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("awaitable did not start concurrently")
		}
	}
	if complete.IsDone() {
		t.Error("AwaitComplete done before release")
	}
	if complete.Exception() != nil {
		t.Error("Exception non-nil before done")
	}
	close(release)
	result, err := complete.AwaitResult()
	if err != nil {
		t.Fatalf("AwaitResult: %v", err)
	}
	if !reflect.DeepEqual(result, []any{1, "two"}) {
		t.Errorf("AwaitResult = %#v", result)
	}
	if !complete.IsDone() {
		t.Error("AwaitComplete not done after AwaitResult")
	}
	if complete.Exception() != nil {
		t.Errorf("Exception = %v", complete.Exception())
	}

	// Pre-await callback runs before waiting.
	preAwaitCalled := false
	pre := NewAwaitComplete(func() error { return nil })
	pre.SetPreAwaitCallback(func() error { preAwaitCalled = true; return nil })
	if awaitErr := pre.Await(); awaitErr != nil {
		t.Fatal(awaitErr)
	}
	if !preAwaitCalled {
		t.Error("pre-await callback was not called")
	}

	// Errors are reported by Await, AwaitResult and Exception.
	boom := errors.New("boom")
	failing := NewAwaitComplete(func() error { return boom })
	if awaitErr := failing.Await(); !errors.Is(awaitErr, boom) {
		t.Errorf("Await error = %v, want boom", awaitErr)
	}
	if failResult, failErr := failing.AwaitResult(); !errors.Is(failErr, boom) || failResult != nil {
		t.Errorf("failing AwaitResult = %v, %v", failResult, failErr)
	}
	if failing.Exception() == nil || !errors.Is(failing.Exception(), boom) {
		t.Errorf("Exception = %v, want boom", failing.Exception())
	}

	// Supports Awaitable, ResultAwaitable and nested AwaitComplete values.
	inner := NothingAwaitComplete()
	mixed := NewAwaitComplete(
		AwaitableFunc(func() error { return nil }),
		AwaitableResult{Fn: func() (any, error) { return "result", nil }},
		inner,
	)
	mixedResult, err := mixed.AwaitResult()
	if err != nil {
		t.Fatalf("mixed AwaitResult: %v", err)
	}
	if !reflect.DeepEqual(mixedResult, []any{nil, "result", []any{}}) {
		t.Errorf("mixed AwaitResult = %#v", mixedResult)
	}

	// Call alias and Caller / nil safety.
	if callErr := mixed.Call(); callErr != nil {
		t.Errorf("mixed.Call: %v", callErr)
	}
	if !Debug && mixed.Caller() != "" {
		t.Errorf("Caller() = %q, want empty when Debug is false", mixed.Caller())
	}
	var nilComplete *AwaitComplete
	if awaitErr := nilComplete.Await(); awaitErr != nil {
		t.Errorf("nil AwaitComplete.Await = %v", awaitErr)
	}
	if !nilComplete.IsDone() || nilComplete.Exception() != nil {
		t.Error("nil AwaitComplete state wrong")
	}
	if nilComplete.CallNext(nil) != nil {
		t.Error("nil AwaitComplete.CallNext returned non-nil")
	}
	if complete.CallNext(nil) != complete {
		t.Error("CallNext(nil) should return complete")
	}
	// Non-awaitable value is an error.
	bad := NewAwaitComplete(42)
	if err := bad.Await(); err == nil {
		t.Error("AwaitComplete(42) expected error")
	}
}

// ---------------------------------------------------------------------------
// work_decorator.go
// ---------------------------------------------------------------------------

func miscWorkSync(a int) (int, error) { return a * 2, nil }

func miscWorkAsync() txreactive.Awaitable {
	return AwaitableFunc(func() error { return nil })
}

func miscWorkResult() ResultAwaitable {
	return AwaitableResult{Fn: func() (any, error) { return "done", nil }}
}

type miscWorkerReceiver struct {
	value int
}

func (r *miscWorkerReceiver) Double(n int) (int, error) { return n * 2, nil }
func (r *miscWorkerReceiver) Value() int                { return r.value }

func TestMiscWorkDecoratorValidation(t *testing.T) {
	// Async detection.
	if IsAsyncWorkerMethod(func() error { return nil }) {
		t.Error("func() error reported async")
	}
	if IsAsyncWorkerMethod(func() {}) {
		t.Error("func() reported async")
	}
	if !IsAsyncWorkerMethod(miscWorkAsync) {
		t.Error("func returning Awaitable not reported async")
	}
	if !IsAsyncWorkerMethod(miscWorkResult) {
		t.Error("func returning ResultAwaitable not reported async")
	}
	if !IsAsyncWorkerMethod(AwaitableFunc(func() error { return nil })) {
		t.Error("AwaitableFunc not reported async")
	}
	if IsAsyncWorkerMethod(nil) || IsAsyncWorkerMethod(42) {
		t.Error("nil/int reported async")
	}

	// Non-async method without Thread raises WorkerDeclarationError.
	node := newMiscDOMNode("")
	_, err := Work(node, miscWorkSync, []any{1})
	if err == nil {
		t.Fatal("Work(non-async) expected error")
	}
	var declarationError *WorkerDeclarationError
	if !errors.As(err, &declarationError) {
		t.Fatalf("error type %T, want *WorkerDeclarationError", err)
	}
	if declarationError.Error() != "Can not create a worker from a non-async function unless `thread=True` is set on the work decorator." {
		t.Errorf("error message = %q", declarationError.Error())
	}
	if !errorsIsWorkerDeclarationError(err) {
		t.Error("errorsIsWorkerDeclarationError = false")
	}
	// Same via WorkDecorator.
	if _, workErr := WorkDecorator(func() error { return nil }); workErr == nil {
		t.Error("WorkDecorator(non-async) expected error")
	}
	// Non-DOMNode node.
	if _, workErr := Work(nil, miscWorkAsync, nil); workErr == nil {
		t.Error("Work(nil node) expected error")
	}
	// Non-callable with thread.
	if _, workErr := Work(node, 42, nil, WithWorkThread(true)); workErr == nil {
		t.Error("Work(non-callable) expected error")
	}
	// Arg count mismatch.
	if _, workErr := Work(node, miscWorkSync, []any{}, WithWorkThread(true)); workErr == nil {
		t.Error("Work(arg mismatch) expected error")
	}

	// Default config matches Python.
	if config := DefaultWorkConfig(); config.Name != "" || config.Group != "default" || !config.ExitOnError || config.Exclusive || config.Description != nil || config.Thread {
		t.Errorf("DefaultWorkConfig = %+v", config)
	}
	// Option helpers.
	config := DefaultWorkConfig()
	for _, option := range []WorkOption{
		WithWorkName("n"), WithWorkGroup("g"), WithWorkExitOnError(false),
		WithWorkExclusive(true), WithWorkDescription("d"), WithWorkThread(true),
	} {
		option(&config)
	}
	if config.Name != "n" || config.Group != "g" || config.ExitOnError || !config.Exclusive || !config.Thread || config.Description == nil || *config.Description != "d" {
		t.Errorf("WorkConfig after options = %+v", config)
	}

	// Description and repr formatting.
	if got := workDescription(miscWorkSync, []any{1, "x", true, nil}); got != "miscWorkSync(1, 'x', True, None)" {
		t.Errorf("workDescription = %q", got)
	}
	if got := workArgRepr([]any{1, "a"}); got != "[1, 'a']" {
		t.Errorf("workArgRepr slice = %q", got)
	}
	if got := workMethodName(miscWorkSync); got != "miscWorkSync" {
		t.Errorf("workMethodName = %q", got)
	}
	if got := workMethodName(nil); got != "" {
		t.Errorf("workMethodName(nil) = %q", got)
	}

	// buildWorkCallable and workInvoke.
	work, err := buildWorkCallable(node, miscWorkSync, []any{4})
	if err != nil {
		t.Fatalf("buildWorkCallable: %v", err)
	}
	callable, ok := work.(func() (any, error))
	if !ok {
		t.Fatalf("work type %T", work)
	}
	result, err := callable()
	if err != nil || result != 8 {
		t.Errorf("work callable = %v, %v", result, err)
	}
	// Method expression with receiver prepended.
	receiver := &miscWorkerReceiver{value: 9}
	work, err = buildWorkCallable(receiver, (*miscWorkerReceiver).Double, []any{5})
	if err != nil {
		t.Fatalf("buildWorkCallable method expr: %v", err)
	}
	result, err = work.(func() (any, error))()
	if err != nil || result != 10 {
		t.Errorf("method expr callable = %v, %v", result, err)
	}
	// Context-aware method receives the worker context.
	work, err = buildWorkCallable(node, func(ctx context.Context) error {
		if ctx == nil {
			return errors.New("nil context")
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatalf("buildWorkCallable context: %v", err)
	}
	if ctxFunc, ok := work.(func(context.Context) (any, error)); ok {
		if _, err := ctxFunc(context.Background()); err != nil {
			t.Errorf("context callable: %v", err)
		}
	} else {
		t.Errorf("context callable type %T", work)
	}
	// workInvoke variants.
	if result, err := workInvoke(reflect.ValueOf(func() (int, error) { return 3, nil }), nil); err != nil || result != 3 {
		t.Errorf("workInvoke (int,error) = %v, %v", result, err)
	}
	if result, err := workInvoke(reflect.ValueOf(func() error { return nil }), nil); err != nil || result != nil {
		t.Errorf("workInvoke error = %v, %v", result, err)
	}
	if result, err := workInvoke(reflect.ValueOf(func() {}), nil); err != nil || result != nil {
		t.Errorf("workInvoke void = %v, %v", result, err)
	}
	if result, err := workInvoke(reflect.ValueOf(func() (int, int) { return 1, 2 }), nil); err != nil || !reflect.DeepEqual(result, []any{1, 2}) {
		t.Errorf("workInvoke two values = %v, %v", result, err)
	}
	if result, err := workInvoke(reflect.ValueOf(func() (any, error) { return "v", nil }), nil); err != nil || result != "v" {
		t.Errorf("workInvoke (any,error) = %v, %v", result, err)
	}
	if _, err := workInvoke(reflect.ValueOf(func() (any, error) { return nil, errors.New("fail") }), nil); err == nil {
		t.Error("workInvoke expected error")
	}
	// workConvertArg errors.
	if _, err := workConvertArg("abc", reflect.TypeOf(0)); err == nil {
		t.Error("workConvertArg expected error")
	}
	if value, err := workConvertArg(int64(5), reflect.TypeOf(0)); err != nil || value.Int() != 5 {
		t.Errorf("workConvertArg convertible = %v, %v", value, err)
	}
	if value, err := workConvertArg(nil, reflect.TypeOf("")); err != nil || value.String() != "" {
		t.Errorf("workConvertArg nil = %v, %v", value, err)
	}
}

func TestMiscWorkRunsWorker(t *testing.T) {
	app := newMiscWorkerApp()
	node := newMiscDOMNode("")
	node.SetApp(app)

	worker, err := Work(node, miscWorkSync, []any{3}, WithWorkThread(true), WithWorkName("double"), WithWorkGroup("g"), WithWorkDescription("twice 3"))
	if err != nil {
		t.Fatalf("Work thread: %v", err)
	}
	if worker.Name() != "double" || worker.Group() != "g" || worker.Description() != "twice 3" || !worker.IsThreadWorker() || !worker.ExitOnError() {
		t.Errorf("worker config: name=%q group=%q description=%q thread=%v exit=%v", worker.Name(), worker.Group(), worker.Description(), worker.IsThreadWorker(), worker.ExitOnError())
	}
	result, err := worker.Wait()
	if err != nil {
		t.Fatalf("worker.Wait: %v", err)
	}
	if result != 6 {
		t.Errorf("worker result = %v, want 6", result)
	}

	// Async method.
	asyncWorker, err := Work(node, miscWorkAsync, nil)
	if err != nil {
		t.Fatalf("Work async: %v", err)
	}
	if asyncWorker.Name() != "miscWorkAsync" || asyncWorker.Description() != "miscWorkAsync()" {
		t.Errorf("async worker name=%q description=%q", asyncWorker.Name(), asyncWorker.Description())
	}
	if _, waitErr := asyncWorker.Wait(); waitErr != nil {
		t.Errorf("async worker.Wait: %v", waitErr)
	}

	// ResultAwaitable method.
	resultWorker, err := Work(node, miscWorkResult, nil, WithWorkExitOnError(false))
	if err != nil {
		t.Fatalf("Work result: %v", err)
	}
	if resultWorker.ExitOnError() {
		t.Error("ExitOnError(false) not applied")
	}
	result, err = resultWorker.Wait()
	if err != nil || result != "done" {
		t.Errorf("result worker = %v, %v", result, err)
	}

	// Reusable decorator.
	decorated, err := WorkDecorator(miscWorkSync, WithWorkThread(true))
	if err != nil {
		t.Fatalf("WorkDecorator: %v", err)
	}
	for _, input := range []int{1, 5} {
		worker, err := decorated(node, input)
		if err != nil {
			t.Fatalf("decorated(%d): %v", input, err)
		}
		got, err := worker.Wait()
		if err != nil || got != input*2 {
			t.Errorf("decorated(%d) = %v, %v; want %d", input, got, err, input*2)
		}
	}
}

// ---------------------------------------------------------------------------
// import_app.go
// ---------------------------------------------------------------------------

func TestMiscShebangPython(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	python := write("python.py", "#!/usr/bin/env python3\nprint('hi')\n")
	if !ShebangPython(python) {
		t.Error("ShebangPython(python) = false")
	}
	bash := write("bash.sh", "#!/bin/bash\necho hi\n")
	if ShebangPython(bash) {
		t.Error("ShebangPython(bash) = true")
	}
	plain := write("plain.txt", "hello")
	if ShebangPython(plain) {
		t.Error("ShebangPython(plain) = true")
	}
	noNewline := write("nonl.py", "#!/usr/bin/python")
	if !ShebangPython(noNewline) {
		t.Error("ShebangPython(no newline) = false")
	}
	if ShebangPython(filepath.Join(dir, "missing.py")) {
		t.Error("ShebangPython(missing) = true")
	}
}

func TestMiscShlexSplit(t *testing.T) {
	tests := []struct {
		input   string
		posix   bool
		want    []string
		wantErr bool
	}{
		{`a "b c" 'd e'`, true, []string{"a", "b c", "d e"}, false},
		{`a\ b c`, true, []string{"a b", "c"}, false},
		{`"a\"b" 'c\\d'`, true, []string{`a"b`, `c\\d`}, false},
		{`a "b\c"`, true, []string{`a`, `b\c`}, false},
		{`  a   b  `, true, []string{"a", "b"}, false},
		{`"" ''`, true, []string{"", ""}, false},
		{`a "b c"`, false, []string{"a", `"b`, `c"`}, false},
		{`"unclosed`, true, nil, true},
		{`'unclosed`, true, nil, true},
		{``, true, nil, false},
	}
	for _, test := range tests {
		got, err := shlexSplit(test.input, test.posix)
		if test.wantErr {
			if err == nil {
				t.Errorf("shlexSplit(%q) expected error", test.input)
			}
			continue
		}
		if err != nil {
			t.Errorf("shlexSplit(%q): %v", test.input, err)
			continue
		}
		if len(got) == 0 && len(test.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("shlexSplit(%q, %v) = %#v, want %#v", test.input, test.posix, got, test.want)
		}
	}
}

func TestMiscPySplitDrive(t *testing.T) {
	tests := []struct {
		input string
		drive string
		rest  string
	}{
		{`C:\foo\bar`, "C:", `\foo\bar`},
		{`C:foo`, "C:", "foo"},
		{`foo/bar`, "", "foo/bar"},
		{`\\server\share\dir`, `\\server\share`, `\dir`},
		{`\\server`, `\\server`, ""},
	}
	for _, test := range tests {
		drive, rest := pySplitDrive(test.input)
		if drive != test.drive || rest != test.rest {
			t.Errorf("pySplitDrive(%q) = (%q, %q), want (%q, %q)", test.input, drive, rest, test.drive, test.rest)
		}
	}
}

func TestMiscImportApp(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	defer ClearAppImporters()

	type miscImportedApp struct {
		BasePath string
		Args     []string
	}
	var receivedArgs []string
	RegisterAppImporter("misc-app", func(args []string) (any, error) {
		receivedArgs = args
		return &miscImportedApp{Args: args}, nil
	})
	app, err := ImportApp("misc-app arg1 arg2")
	if err != nil {
		t.Fatalf("ImportApp: %v", err)
	}
	imported, ok := app.(*miscImportedApp)
	if !ok {
		t.Fatalf("ImportApp returned %T", app)
	}
	if !reflect.DeepEqual(receivedArgs, []string{"arg1", "arg2"}) || !reflect.DeepEqual(imported.Args, receivedArgs) {
		t.Errorf("factory args = %v", receivedArgs)
	}
	if !reflect.DeepEqual(os.Args, []string{"misc-app", "arg1", "arg2"}) {
		t.Errorf("os.Args = %v", os.Args)
	}

	// Named app selection from a map, and constructor functions.
	RegisterAppImporter("misc-map", func(args []string) (any, error) {
		return map[string]any{
			"app":   func() any { return &miscImportedApp{} },
			"other": &miscImportedApp{},
		}, nil
	})
	app, err = ImportApp("misc-map")
	if err != nil {
		t.Fatalf("ImportApp map: %v", err)
	}
	if _, isImported := app.(*miscImportedApp); !isImported {
		t.Errorf("map app type %T", app)
	}
	other, err := ImportApp("misc-map:other")
	if err != nil {
		t.Fatalf("ImportApp map named: %v", err)
	}
	if _, isImported := other.(*miscImportedApp); !isImported {
		t.Errorf("named map app type %T", other)
	}
	if _, importErr := ImportApp("misc-map:missing"); importErr == nil {
		t.Error("ImportApp missing named app expected error")
	} else {
		var fail *AppFail
		if !errors.As(importErr, &fail) {
			t.Errorf("missing app error type %T", importErr)
		}
	}

	// Missing module.
	if _, importErr := ImportApp("misc-does-not-exist"); importErr == nil {
		t.Error("ImportApp missing module expected error")
	} else {
		var fail *AppFail
		if !errors.As(importErr, &fail) {
			t.Errorf("missing module error type %T", importErr)
		} else if fail.Error() != "Unable to find 'app' in 'misc-does-not-exist'" {
			t.Errorf("missing module message = %q", fail.Error())
		}
	}

	// Factory errors become AppFail.
	RegisterAppImporter("misc-failing", func(args []string) (any, error) {
		return nil, errors.New("factory failed")
	})
	if _, importErr := ImportApp("misc-failing"); importErr == nil || importErr.Error() != "factory failed" {
		t.Errorf("failing factory = %v", importErr)
	} else {
		var fail *AppFail
		if !errors.As(importErr, &fail) {
			t.Errorf("failing factory error type %T", importErr)
		}
	}

	// Path-based imports (".py" and python shebang).
	dir := t.TempDir()
	script := filepath.Join(dir, "my_app.py")
	content := "#!/usr/bin/env python3\n"
	if writeErr := os.WriteFile(script, []byte(content), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	absoluteScript, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return map[string]any{"MyApp": &miscImportedApp{}}, nil
	})
	pathApp, err := ImportApp(script + ":MyApp")
	if err != nil {
		t.Fatalf("ImportApp path: %v", err)
	}
	pathImported, ok := pathApp.(*miscImportedApp)
	if !ok {
		t.Fatalf("path app type %T", pathApp)
	}
	if pathImported.BasePath != absoluteScript {
		t.Errorf("BasePath = %q, want %q", pathImported.BasePath, absoluteScript)
	}
	if len(os.Args) != 1 || os.Args[0] != absoluteScript {
		t.Errorf("os.Args after path import = %v", os.Args)
	}
	if _, err := ImportApp(script + ":Missing"); err == nil {
		t.Error("ImportApp missing path name expected error")
	}
	unregistered := filepath.Join(dir, "other.py")
	if err := os.WriteFile(unregistered, []byte("#!/usr/bin/env python3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportApp(unregistered); err == nil {
		t.Error("ImportApp unregistered path expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("unregistered path error type %T", err)
		}
	}
	if _, err := ImportApp(""); err == nil {
		t.Error("ImportApp(empty) expected error")
	}
}

// ---------------------------------------------------------------------------
// system_commands.go
// ---------------------------------------------------------------------------

type miscSystemApp struct {
	seen any
}

func (a *miscSystemApp) GetSystemCommands(screen any) []SystemCommandEntry {
	a.seen = screen
	return []SystemCommandEntry{
		{Title: "Theme", Help: "Change theme", Callback: "theme-callback", Discover: true},
		{Title: "Quit", Help: "Quit the app", Callback: "quit-callback", Discover: true},
		{Title: "Hidden", Help: "Not discoverable", Callback: "hidden-callback", Discover: false},
		{Title: "Screenshot", Help: "Save screenshot", Callback: "screenshot-callback", Discover: true},
	}
}

type miscReflectSystemApp struct{}

func (a miscReflectSystemApp) GetSystemCommands(screen any) []any {
	return []any{
		struct {
			Title    string
			Help     string
			Callback any
			Discover bool
		}{"Alpha", "First", "alpha-cb", true},
		[4]any{"Beta", "Second", "beta-cb", false},
		[3]any{"Gamma", "Third", "gamma-cb"},
		map[string]any{"title": "Delta", "help": "Fourth", "callback": "delta-cb", "discover": true},
	}
}

func TestMiscSystemCommandsProvider(t *testing.T) {
	screen := "the-screen"
	app := &miscSystemApp{}
	provider := NewSystemCommandsProvider(app, screen)
	commands := provider.Commands()
	if app.seen != screen {
		t.Errorf("GetSystemCommands screen = %v", app.seen)
	}
	if len(commands) != 4 {
		t.Fatalf("Commands = %v", commands)
	}

	// Discover sorts by title and excludes non-discoverable commands.
	discoveries := provider.Discover()
	if len(discoveries) != 3 {
		t.Fatalf("Discover = %v", discoveries)
	}
	order := make([]string, 0, len(discoveries))
	for _, hit := range discoveries {
		order = append(order, hit.Display.(string))
	}
	if !reflect.DeepEqual(order, []string{"Quit", "Screenshot", "Theme"}) {
		t.Errorf("Discover order = %v", order)
	}
	for _, hit := range discoveries {
		if hit.Prompt() != hit.Display {
			t.Errorf("Prompt = %v, Display = %v", hit.Prompt(), hit.Display)
		}
		if hit.Score() != 0 {
			t.Errorf("DiscoveryHit.Score = %v", hit.Score())
		}
		if hit.Help == nil || *hit.Help == "" {
			t.Errorf("Discover hit help missing: %+v", hit)
		}
	}

	// Search uses the fuzzy matcher; non-matches are omitted.
	hits := provider.Search("qt")
	if len(hits) != 1 || hits[0].Command != "quit-callback" {
		t.Fatalf("Search(qt) = %+v", hits)
	}
	if hits[0].Score <= 0 || hits[0].MatchDisplay == nil || hits[0].Help == nil || *hits[0].Help != "Quit the app" {
		t.Errorf("Search(qt) hit = %+v", hits[0])
	}
	if hits[0].Prompt() != hits[0].MatchDisplay {
		t.Error("Hit.Prompt != MatchDisplay")
	}
	if emptyHits := provider.Search("zzzzzz"); len(emptyHits) != 0 {
		t.Errorf("Search(zzzzzz) = %v", emptyHits)
	}
	// The match display is highlighted Content.
	if content, ok := hits[0].MatchDisplay.(*Content); ok && len(content.Spans()) == 0 {
		t.Error("highlight content has no spans")
	}
	// Matcher honors case sensitivity and match style.
	style := NewStyle(WithStyleReverse(true))
	styledProvider := NewSystemCommandsProvider(app, screen, WithSystemCommandsMatchStyle(style))
	if styledProvider.MatchStyle == nil {
		t.Error("MatchStyle option not applied")
	}
	if got := styledProvider.Matcher("Qt", true).Match("Qt"); got <= 0 {
		t.Errorf("case-sensitive matcher = %v", got)
	}

	// Reflection-based conversion of natural Go return types.
	reflected := NewSystemCommandsProvider(miscReflectSystemApp{}, nil)
	reflectedCommands := reflected.Commands()
	if len(reflectedCommands) != 4 {
		t.Fatalf("reflected commands = %+v", reflectedCommands)
	}
	if reflectedCommands[0].Title != "Alpha" || reflectedCommands[0].Help != "First" || reflectedCommands[0].Callback != "alpha-cb" || !reflectedCommands[0].Discover {
		t.Errorf("reflected[0] = %+v", reflectedCommands[0])
	}
	if reflectedCommands[1].Title != "Beta" || reflectedCommands[1].Discover {
		t.Errorf("reflected[1] = %+v", reflectedCommands[1])
	}
	if reflectedCommands[2].Title != "Gamma" || !reflectedCommands[2].Discover {
		t.Errorf("reflected[2] = %+v", reflectedCommands[2])
	}
	if reflectedCommands[3].Title != "Delta" || reflectedCommands[3].Help != "Fourth" {
		t.Errorf("reflected[3] = %+v", reflectedCommands[3])
	}
	reflectedDiscoveries := reflected.Discover()
	if len(reflectedDiscoveries) != 3 {
		t.Errorf("reflected Discover = %+v", reflectedDiscoveries)
	}

	// Errors and edge cases.
	if commands := NewSystemCommandsProvider(nil, nil).Commands(); commands != nil {
		t.Errorf("nil app commands = %v", commands)
	}
	var nilProvider *SystemCommandsProvider
	if nilProvider.Discover() != nil || nilProvider.Search("x") != nil || nilProvider.Commands() != nil {
		t.Error("nil provider returned values")
	}
	if matcher := nilProvider.Matcher("x"); matcher == nil {
		t.Error("nil provider Matcher returned nil")
	}
	if commands := NewSystemCommandsProvider(struct{}{}, nil).Commands(); commands != nil {
		t.Errorf("app without GetSystemCommands = %v", commands)
	}
	if _, err := systemCommandEntryFromValue(42); err == nil {
		t.Error("systemCommandEntryFromValue(42) expected error")
	}
	if _, err := systemCommandEntryFromFields([]any{"only title"}); err == nil {
		t.Error("systemCommandEntryFromFields short expected error")
	}
	if _, err := systemCommandEntryFromMap(map[string]any{"help": "no title"}); err == nil {
		t.Error("systemCommandEntryFromMap without title expected error")
	}
}

// ---------------------------------------------------------------------------
// lazy.go
// ---------------------------------------------------------------------------

type miscComposeWidget struct {
	children []any
}

func (w *miscComposeWidget) ComposeAddChild(child any) error {
	w.children = append(w.children, child)
	return nil
}

type miscLazyParent struct {
	DOMNode
	mounted []any
	removed []any
}

func (p *miscLazyParent) MountNode(node any, after any) error {
	p.mounted = append(p.mounted, node)
	return nil
}

func (p *miscLazyParent) RemoveNode(node any) error {
	p.removed = append(p.removed, node)
	return nil
}

func TestMiscLazyAndReveal(t *testing.T) {
	wrapped := &miscComposeWidget{}
	lazy := NewLazy(wrapped)
	if lazy.ReplaceWidget != wrapped {
		t.Error("Lazy.ReplaceWidget not set")
	}
	if !strings.Contains(lazy.DOMDefaultCSS(), "display: none") || !strings.Contains(lazy.DOMDefaultCSS(), "Lazy") {
		t.Errorf("Lazy DOMDefaultCSS = %q", lazy.DOMDefaultCSS())
	}
	lazy.ComposeAddChild("child")
	if !reflect.DeepEqual(wrapped.children, []any{"child"}) {
		t.Errorf("Lazy ComposeAddChild did not delegate: %v", wrapped.children)
	}
	// No parent: MountComposedWidgets is a no-op.
	lazy.MountComposedWidgets(nil)

	// Lazy with a non-delegating wrapped widget falls back to DOMNode.
	plainLazy := NewLazy("plain")
	plainChild := newMiscDOMNode("child")
	if err := plainLazy.ComposeAddChild(plainChild); err != nil {
		t.Errorf("plain Lazy.ComposeAddChild: %v", err)
	}
	if len(plainLazy.Children()) != 1 {
		t.Errorf("plain Lazy children = %v", plainLazy.Children())
	}
	// Nil safety.
	var nilLazy *Lazy
	if err := nilLazy.ComposeAddChild("x"); err != nil {
		t.Errorf("nil Lazy.ComposeAddChild: %v", err)
	}
	nilLazy.MountComposedWidgets(nil)

	// LazyMountHost lookup through an owner.
	parentWidget := &miscLazyParent{}
	parentWidget.Init(parentWidget, nil)
	if host := lazyMountHostOf(parentWidget); host != parentWidget {
		t.Errorf("lazyMountHostOf = %v", host)
	}
	if host := lazyMountHostOf(nil); host != nil {
		t.Errorf("lazyMountHostOf(nil) = %v", host)
	}
	if pump := lazyMessagePumpOf(parentWidget); pump != &parentWidget.MessagePump {
		t.Error("lazyMessagePumpOf did not return pump")
	}

	// Reveal collects composed children.
	revealWrapped := &miscComposeWidget{}
	reveal := NewReveal(revealWrapped)
	if !strings.Contains(reveal.DOMDefaultCSS(), "Reveal") || !strings.Contains(reveal.DOMDefaultCSS(), "display: none") {
		t.Errorf("Reveal DOMDefaultCSS = %q", reveal.DOMDefaultCSS())
	}
	if err := reveal.ComposeAddChild("a"); err != nil {
		t.Fatal(err)
	}
	if err := reveal.ComposeAddChild("b"); err != nil {
		t.Fatal(err)
	}
	if got := reveal.Widgets(); !reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Errorf("Reveal.Widgets = %v", got)
	}
	// Widgets returns a copy.
	revealComposed := reveal.Widgets()
	revealComposed[0] = "mutated"
	if reveal.Widgets()[0] != "a" {
		t.Error("Reveal.Widgets did not return a copy")
	}
	var nilReveal *Reveal
	if nilReveal.Widgets() != nil || nilReveal.ComposeAddChild("x") != nil {
		t.Error("nil Reveal methods misbehaved")
	}
	nilReveal.MountComposedWidgets(nil)
	reveal.MountComposedWidgets(nil)
	RevealChildren(nil, nil)
}

// ---------------------------------------------------------------------------
// compat.go, log.go, debug.go, tree_sitter.go
// ---------------------------------------------------------------------------

func TestMiscCachedProperty(t *testing.T) {
	computes := 0
	property := txpycompat.NewCachedProperty(func() int {
		computes++
		return 42
	})
	if property.IsComputed() {
		t.Error("fresh CachedProperty is computed")
	}
	var wg sync.WaitGroup
	results := make([]int, 8)
	for index := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index] = property.Get()
		}(index)
	}
	wg.Wait()
	for _, result := range results {
		if result != 42 {
			t.Errorf("concurrent Get = %d", result)
		}
	}
	if computes != 1 {
		t.Errorf("concurrent computes = %d, want 1", computes)
	}
	if !property.IsComputed() {
		t.Error("CachedProperty should be computed")
	}
	if property.Get() != 42 || computes != 1 {
		t.Error("Get recomputed value")
	}
	property.Reset()
	if property.IsComputed() {
		t.Error("Reset did not reset")
	}
	if property.Get() != 42 || computes != 2 {
		t.Error("Get after Reset did not recompute")
	}
	property.SetCompute(func() int { return 7 })
	if property.IsComputed() || property.Get() != 7 {
		t.Error("SetCompute did not replace compute")
	}
	empty := txpycompat.NewCachedProperty[int](nil)
	if empty.Get() != 0 || !empty.IsComputed() {
		t.Error("nil compute did not return zero")
	}
	if fmt.Sprint(txpycompat.CachedPropertyNOTFOUND) != "{}" {
		t.Errorf("cachedPropertyNOTFOUND = %v", txpycompat.CachedPropertyNOTFOUND)
	}
}

func TestMiscTextualHandler(t *testing.T) {
	if !DefaultTextualHandler().Stderr || DefaultTextualHandler().Stdout {
		t.Error("DefaultTextualHandler defaults wrong")
	}
	handler := NewTextualHandler(false, false)
	if handler.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("zero Level should reject debug records")
	}
	handler.Level = slog.LevelDebug
	if !handler.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("Enabled(Debug) returned false")
	}
	handler.Level = slog.LevelWarn
	if handler.Enabled(context.Background(), slog.LevelInfo) {
		t.Error("Enabled below Level returned true")
	}
	handler.Level = slog.LevelInfo
	var buf bytes.Buffer
	app := NewTextualApp(WithAppLogWriter(&buf), WithAppLogLevel(slog.LevelDebug))
	ctx := txappctx.WithActiveApp(context.Background(), app)
	handler.Emit(ctx, "hello")
	if !strings.Contains(buf.String(), "hello") {
		t.Errorf("Emit output = %q", buf.String())
	}
	buf.Reset()
	handler.Emit(nil, "nil context") //nolint:staticcheck // intentionally exercises nil-context handling.
	if buf.Len() != 0 {
		t.Errorf("nil context output = %q, want empty", buf.String())
	}
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "record message", 0)
	record.AddAttrs(slog.String("key", "value"))
	if err := handler.Handle(ctx, record); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if !strings.Contains(buf.String(), "record message") || !strings.Contains(buf.String(), "key=value") {
		t.Errorf("Handle output = %q", buf.String())
	}
	buf.Reset()
	child := handler.WithAttrs([]slog.Attr{slog.Int("count", 2)}).WithGroup("group")
	if child == nil {
		t.Error("WithAttrs/WithGroup returned nil")
	}
	if got := handler.WithGroup(""); got != handler {
		t.Error("WithGroup with empty group should return the same handler")
	}
	child2 := child.WithAttrs([]slog.Attr{slog.String("extra", "x")})
	record2 := slog.NewRecord(time.Now(), slog.LevelInfo, "second", 0)
	if err := child2.Handle(ctx, record2); err != nil {
		t.Fatalf("child Handle: %v", err)
	}
	last := buf.String()
	if !strings.Contains(last, "group.count=2") || !strings.Contains(last, "group.extra=x") {
		t.Errorf("child formatted = %q", last)
	}
	// TextualHandler forwards to an active App even when its logger is a
	// custom slog.Logger.
	buf.Reset()
	app.SetSlogLogger(slog.New(NewAppLogHandler(app, &buf, slog.LevelDebug)))
	handler.Emit(ctx, "custom logger")
	if !strings.Contains(buf.String(), "custom logger") {
		t.Errorf("custom logger output = %q", buf.String())
	}
}

func TestMiscFormatLogRecord(t *testing.T) {
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "msg", 0)
	record.AddAttrs(
		slog.Group("", slog.String("a", "1"), slog.Group("", slog.Int("b", 2))),
		slog.String("c", "3"),
	)
	formatted := FormatLogRecord(record, nil, nil)
	for _, want := range []string{"msg", " a=1", " b=2", " c=3"} {
		if !strings.Contains(formatted, want) {
			t.Errorf("FormatLogRecord = %q, missing %q", formatted, want)
		}
	}
	attrs := []slog.Attr{slog.String("pre", "p")}
	got := FormatLogRecord(record, attrs, []string{"g1", "g2"})
	if !strings.Contains(got, "g1.g2.pre=p") || !strings.Contains(got, "g1.g2.a=1") {
		t.Errorf("grouped FormatLogRecord = %q", got)
	}
}

func miscCallerHelper() string { return GetCallerFileAndLine() }

func TestMiscGetCallerFileAndLine(t *testing.T) {
	originalDebug := Debug
	defer func() { Debug = originalDebug }()
	Debug = false
	if got := miscCallerHelper(); got != "" {
		t.Errorf("GetCallerFileAndLine with Debug=false = %q", got)
	}
	Debug = true
	got := miscCallerHelper()
	if !strings.Contains(got, "misc_test.go:") {
		t.Fatalf("GetCallerFileAndLine with Debug=true = %q", got)
	}
	index := strings.LastIndex(got, ":")
	line, err := strconv.Atoi(got[index+1:])
	if err != nil || line <= 0 {
		t.Errorf("GetCallerFileAndLine line = %q, %v", got[index+1:], err)
	}
}

func TestMiscTreeSitter(t *testing.T) {
	original := TreeSitter
	defer func() { TreeSitter = original }()
	if got := GetLanguage("misc-unknown-language"); got != nil {
		t.Errorf("GetLanguage(unknown) = %v", got)
	}
	loads := 0
	RegisterLanguageLoader("misc-lang", func() (any, error) {
		loads++
		return "language-object", nil
	})
	if !TreeSitter {
		t.Error("RegisterLanguageLoader did not enable TreeSitter")
	}
	if got := GetLanguage("misc-lang"); got != "language-object" {
		t.Errorf("GetLanguage = %v", got)
	}
	if got := GetLanguage("misc-lang"); got != "language-object" || loads != 1 {
		t.Errorf("GetLanguage cached = %v, loads=%d", got, loads)
	}
	RegisterLanguageLoader("misc-lang-fail", func() (any, error) {
		return nil, errors.New("no grammar")
	})
	if got := GetLanguage("misc-lang-fail"); got != nil {
		t.Errorf("failing loader = %v", got)
	}
	RegisterLanguageLoader("misc-lang-panic", func() (any, error) {
		panic("kaboom")
	})
	if got := GetLanguage("misc-lang-panic"); got != nil {
		t.Errorf("panicking loader = %v", got)
	}
}

// ---------------------------------------------------------------------------
// sleep.go, win_sleep.go, profile.go, logging.go
// ---------------------------------------------------------------------------

func TestMiscSleeper(t *testing.T) {
	sleeper := txsleep.NewSleeper()
	defer sleeper.Close()
	start := time.Now()
	sleeper.Sleep(0.01)
	if elapsed := time.Since(start); elapsed < 5*time.Millisecond {
		t.Errorf("Sleeper.Sleep returned too early: %v", elapsed)
	}
	if err := sleeper.SleepContext(context.Background(), 0.001); err != nil {
		t.Errorf("SleepContext: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	if err := sleeper.SleepContext(cancelled, 0.02); !errors.Is(err, context.Canceled) {
		t.Errorf("SleepContext cancelled = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("SleepContext cancelled took %v", elapsed)
	}
	// Close is idempotent.
	sleeper.Close()
	sleeper.Close()
	var nilSleeper *txsleep.Sleeper
	nilSleeper.Close()
}

func TestMiscCheckSleeps(t *testing.T) {
	var buffer bytes.Buffer
	if err := txsleep.CheckSleeps(&buffer); err != nil {
		t.Fatalf("CheckSleeps: %v", err)
	}
	output := buffer.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 21 {
		t.Errorf("CheckSleeps lines = %d, want 21", len(lines))
	}
	if !strings.Contains(output, "sleep=66.7ms") {
		t.Errorf("CheckSleeps output missing first sample: %q", output)
	}
}

func TestMiscWinSleep(t *testing.T) {
	if WinInfinite != 0xFFFFFFFF || WinWaitFailed != 0xFFFFFFFF {
		t.Error("win constants wrong")
	}
	if CreateWaitableTimerHighResolution != 0x00000002 || TimerAllAccess != 0x1F0003 {
		t.Error("win timer constants wrong")
	}
	if err := WinSleep(0); err != nil {
		t.Errorf("WinSleep(0) = %v", err)
	}
	if err := WinSleepContext(context.Background(), 0.0001); err != nil {
		t.Errorf("WinSleepContext tiny = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := WinSleepContext(ctx, 1.0); !errors.Is(err, context.Canceled) {
		t.Errorf("WinSleepContext cancelled = %v", err)
	}
	if err := TimeSleepCoro(0.0001); err != nil {
		t.Errorf("TimeSleepCoro tiny = %v", err)
	}
	if err := NoSleepCoro(); err != nil {
		t.Errorf("NoSleepCoro = %v", err)
	}
	start := time.Now()
	_ = WinSleep(0.01)
	if elapsed := time.Since(start); elapsed < 2*time.Millisecond {
		t.Errorf("WinSleep(0.01) returned too early: %v", elapsed)
	}
}

func TestMiscProfileTimer(t *testing.T) {
	var messages []string
	SetProfileLogHook(func(message string) { messages = append(messages, message) })
	defer SetProfileLogHook(nil)

	seconds := TimeProfile("subject", 0, func() {})
	if seconds < 0 {
		t.Errorf("TimeProfile returned %v", seconds)
	}
	if len(messages) != 1 || !strings.HasPrefix(messages[0], "subject elapsed ") || !strings.HasSuffix(messages[0], "ms") {
		t.Errorf("profile messages = %v", messages)
	}
	// Threshold above elapsed time suppresses logging.
	messages = nil
	timer := NewProfileTimer("quiet").WithThreshold(1000)
	if elapsed := timer.Stop(); elapsed < 0 {
		t.Errorf("Stop returned %v", elapsed)
	}
	if len(messages) != 0 {
		t.Errorf("threshold did not suppress logging: %v", messages)
	}
	if timer.Subject != "quiet" || timer.Threshold != 1000 {
		t.Errorf("ProfileTimer fields = %+v", timer)
	}
	if defaultTimer := NewProfileTimer(); defaultTimer.Subject != "time" || defaultTimer.Threshold != 0 {
		t.Errorf("default ProfileTimer = %+v", defaultTimer)
	}

	// Without a hook, messages are appended to LogFile.
	SetProfileLogHook(nil)
	originalLogFile := LogFile
	defer func() { LogFile = originalLogFile }()
	logPath := filepath.Join(t.TempDir(), "profile.log")
	LogFile = &logPath
	TimeProfile("file-subject", 0, func() {})
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	if !strings.Contains(string(data), "file-subject elapsed ") {
		t.Errorf("log file = %q", string(data))
	}
}

type miscPilot struct {
	calls   []string
	paused  []float64
	presses []string
	hovered string
	waits   int
}

func (p *miscPilot) Pause(seconds ...float64) error {
	p.calls = append(p.calls, "pause")
	if len(seconds) > 0 {
		p.paused = append(p.paused, seconds[0])
	} else {
		p.paused = append(p.paused, 0)
	}
	return nil
}

func (p *miscPilot) Press(keys ...string) error {
	p.calls = append(p.calls, "press")
	p.presses = append(p.presses, keys...)
	return nil
}

func (p *miscPilot) Hover(selector string) error {
	p.calls = append(p.calls, "hover")
	p.hovered = selector
	return nil
}

func (p *miscPilot) WaitForScheduledAnimations() error {
	p.calls = append(p.calls, "wait")
	p.waits++
	return nil
}

type miscScreenshotApp struct {
	title      string
	sizes      []txgeom.Size
	sizesMu    sync.Mutex
	pilots     []*miscPilot
	runCalls   int
	exported   []string
	exitResult any
	failRun    error
}

func (a *miscScreenshotApp) Title() string { return a.title }

func (a *miscScreenshotApp) RunScreenshot(size txgeom.Size, autoPilot func(pilot ScreenshotPilot) error) (string, error) {
	a.runCalls++
	a.sizesMu.Lock()
	a.sizes = append(a.sizes, size)
	a.sizesMu.Unlock()
	if a.failRun != nil {
		return "", a.failRun
	}
	pilot := &miscPilot{}
	a.pilots = append(a.pilots, pilot)
	if err := autoPilot(pilot); err != nil {
		return "", err
	}
	if result, ok := a.exitResult.(string); ok {
		return result, nil
	}
	return "", nil
}

func (a *miscScreenshotApp) ExportScreenshot(title string, simplify bool) string {
	a.exported = append(a.exported, fmt.Sprintf("%s:%v", title, simplify))
	return fmt.Sprintf("<svg title=%q>", title)
}

func (a *miscScreenshotApp) Exit(result any) { a.exitResult = result }

func TestMiscTakeSVGScreenshot(t *testing.T) {
	app := &miscScreenshotApp{title: "My App"}
	svg, err := TakeSVGScreenshot(app, "")
	if err != nil {
		t.Fatalf("TakeSVGScreenshot: %v", err)
	}
	if svg != `<svg title="My App">` {
		t.Errorf("svg = %q", svg)
	}
	if len(app.sizes) != 1 || app.sizes[0] != (txgeom.Size{Width: 80, Height: 24}) {
		t.Errorf("default size = %v", app.sizes)
	}
	if len(app.exported) != 1 || app.exported[0] != "My App:true" {
		t.Errorf("exported = %v", app.exported)
	}
	pilot := app.pilots[0]
	if !reflect.DeepEqual(pilot.calls, []string{"pause", "wait", "pause", "pause", "wait"}) {
		t.Errorf("default pilot calls = %v", pilot.calls)
	}

	// Options: press, hover, title, size, runBefore, no animation, simplify.
	app = &miscScreenshotApp{title: "Ignored"}
	runBeforeCalled := false
	svg, err = TakeSVGScreenshot(app, "",
		WithScreenshotPress("a", "b"),
		WithScreenshotHover("#widget"),
		WithScreenshotTitle("Custom"),
		WithScreenshotTerminalSize(100, 30),
		WithScreenshotRunBefore(func(gotApp any, gotPilot ScreenshotPilot) error {
			runBeforeCalled = true
			if gotApp != app {
				t.Errorf("runBefore app = %v", gotApp)
			}
			return nil
		}),
		WithScreenshotWaitForAnimation(false),
		WithScreenshotSimplify(false),
	)
	if err != nil {
		t.Fatalf("TakeSVGScreenshot with options: %v", err)
	}
	if svg != `<svg title="Custom">` || !runBeforeCalled {
		t.Errorf("svg=%q runBeforeCalled=%v", svg, runBeforeCalled)
	}
	if len(app.sizes) != 1 || app.sizes[0] != (txgeom.Size{Width: 100, Height: 30}) {
		t.Errorf("size = %v", app.sizes)
	}
	if len(app.exported) != 1 || app.exported[0] != "Custom:false" {
		t.Errorf("exported = %v", app.exported)
	}
	pilot = app.pilots[0]
	if !reflect.DeepEqual(pilot.presses, []string{"a", "b"}) {
		t.Errorf("presses = %v", pilot.presses)
	}
	if pilot.hovered != "#widget" {
		t.Errorf("hovered = %q", pilot.hovered)
	}
	if !reflect.DeepEqual(pilot.paused, []float64{0, 0.5, 0}) {
		t.Errorf("paused = %v", pilot.paused)
	}

	// Errors.
	if _, err := TakeSVGScreenshot(nil, ""); err == nil {
		t.Error("TakeSVGScreenshot(nil, empty) expected error")
	}
	if _, err := TakeSVGScreenshot(struct{}{}, ""); err == nil {
		t.Error("TakeSVGScreenshot(non-runner) expected error")
	}
	boom := errors.New("run failed")
	failing := &miscScreenshotApp{failRun: boom}
	if _, err := TakeSVGScreenshot(failing, ""); !errors.Is(err, boom) {
		t.Errorf("failing runner = %v", err)
	}
	runBeforeFail := errors.New("before failed")
	if _, err := TakeSVGScreenshot(&miscScreenshotApp{}, "", WithScreenshotRunBefore(func(any, ScreenshotPilot) error { return runBeforeFail })); !errors.Is(err, runBeforeFail) {
		t.Errorf("runBefore error = %v", err)
	}

	if got := screenshotAppTitle(struct{}{}); got != "" {
		t.Errorf("screenshotAppTitle empty = %q", got)
	}
	if got := screenshotAppCSSPaths(miscCSSPathApp{paths: []string{"a.css"}}); !reflect.DeepEqual(got, []string{"a.css"}) {
		t.Errorf("screenshotAppCSSPaths = %v", got)
	}
}

type miscCSSPathApp struct {
	paths []string
}

func (a miscCSSPathApp) CSSPath() []string { return a.paths }

func TestMiscScreenshotCacheAndImport(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	defer ClearAppImporters()

	dir := t.TempDir()
	t.Chdir(dir)
	script := filepath.Join(dir, "demo.py")
	if err := os.WriteFile(script, []byte("# demo app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	absolute, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	app := &miscScreenshotApp{title: "Demo"}
	RegisterAppImporter(absolute, func(args []string) (any, error) { return app, nil })
	defer UnregisterAppImporter(absolute)

	// Cache key is deterministic and ends in .svg.
	key1, err := screenshotCacheKey(absolute, nil, []string{"a", "b"}, "hover", "Title", txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatalf("screenshotCacheKey: %v", err)
	}
	key2, _ := screenshotCacheKey(absolute, nil, []string{"a", "b"}, "hover", "Title", txgeom.Size{Width: 80, Height: 24})
	if key1 != key2 || !strings.HasSuffix(key1, ".svg") || len(key1) != len("0123456789abcdef0123456789abcdef.svg") {
		t.Errorf("cache key = %q", key1)
	}
	key3, _ := screenshotCacheKey(absolute, nil, []string{"a"}, "hover", "Title", txgeom.Size{Width: 80, Height: 24})
	if key1 == key3 {
		t.Error("cache key did not depend on press")
	}
	if _, cacheErr := screenshotCacheKey(filepath.Join(dir, "missing.py"), nil, nil, "", "", txgeom.Size{Width: 80, Height: 24}); cacheErr == nil {
		t.Error("screenshotCacheKey missing file expected error")
	}

	// First call runs the app and writes the cache; second call reads cache.
	svg, err := TakeSVGScreenshot(nil, absolute)
	if err != nil {
		t.Fatalf("TakeSVGScreenshot via ImportApp: %v", err)
	}
	if svg != `<svg title="Demo">` || app.runCalls != 1 {
		t.Errorf("first call svg=%q runCalls=%d", svg, app.runCalls)
	}
	entries, err := os.ReadDir(ScreenshotCache)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache dir entries = %v, %v", entries, err)
	}
	svg2, err := TakeSVGScreenshot(nil, absolute)
	if err != nil {
		t.Fatalf("second TakeSVGScreenshot: %v", err)
	}
	if svg2 != svg || app.runCalls != 1 {
		t.Errorf("second call did not use cache: svg=%q runCalls=%d", svg2, app.runCalls)
	}
	// With RunBefore the cache is bypassed.
	called := false
	svg3, err := TakeSVGScreenshot(nil, absolute, WithScreenshotRunBefore(func(any, ScreenshotPilot) error { called = true; return nil }))
	if err != nil || !called || svg3 != svg || app.runCalls != 2 {
		t.Errorf("RunBefore bypass: svg=%q called=%v runs=%d err=%v", svg3, called, app.runCalls, err)
	}
}

func TestMiscFormatSVGAndRich(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	defer ClearAppImporters()

	// Missing path returns "".
	if got := FormatSVG(map[string]string{}); got != "" {
		t.Errorf("FormatSVG(no path) = %q", got)
	}
	if got := FormatSVG(map[string]string{"path": "missing-app.py"}); got != "" {
		t.Errorf("FormatSVG(missing) = %q", got)
	}

	dir := t.TempDir()
	t.Chdir(dir)
	script := filepath.Join(dir, "doc_app.py")
	if err := os.WriteFile(script, []byte("# doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	absolute, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	app := &miscScreenshotApp{title: "Doc"}
	RegisterAppImporter(absolute, func(args []string) (any, error) { return app, nil })
	svg := FormatSVG(map[string]string{
		"path":    `"` + absolute + `"`,
		"title":   "Doc Title",
		"press":   "a,b",
		"type":    "x",
		"columns": "30",
		"lines":   "5",
		"hover":   "#target",
	})
	if svg != `<svg title="Doc Title">` {
		t.Errorf("FormatSVG = %q", svg)
	}
	if len(app.sizes) != 1 || app.sizes[0] != (txgeom.Size{Width: 30, Height: 5}) {
		t.Errorf("FormatSVG size = %v", app.sizes)
	}
	if len(app.pilots) != 1 || !reflect.DeepEqual(app.pilots[0].presses, []string{"a", "b", "x"}) {
		t.Errorf("FormatSVG presses = %v", app.pilots)
	}
	if app.pilots[0].hovered != "#target" {
		t.Errorf("FormatSVG hover = %q", app.pilots[0].hovered)
	}
	if len(app.exported) != 1 || app.exported[0] != "Doc Title:false" {
		t.Errorf("FormatSVG exported = %v", app.exported)
	}

	// Rich renders a renderable and returns an SVG.
	richSVG := Rich(richcore.NewText("hello"), map[string]string{"title": "Rich Title", "lines": "5", "columns": "20"})
	if !strings.Contains(richSVG, "<svg") || !strings.Contains(richSVG, "Rich&#160;Title") {
		t.Errorf("Rich SVG = %q", richSVG)
	}
	emptyRich := Rich(nil, nil)
	if !strings.Contains(emptyRich, "<svg") {
		t.Errorf("Rich(nil) SVG = %q", emptyRich)
	}
}

// ---------------------------------------------------------------------------
// loop.go
// ---------------------------------------------------------------------------

func TestMiscLoopHelpers(t *testing.T) {
	values := []int{10, 20, 30}
	type pair struct {
		flag  bool
		value int
	}
	var first []pair
	for flag, value := range txpycompat.LoopFirst(values) {
		first = append(first, pair{flag, value})
	}
	if !reflect.DeepEqual(first, []pair{{true, 10}, {false, 20}, {false, 30}}) {
		t.Errorf("LoopFirst = %v", first)
	}
	var last []pair
	for flag, value := range txpycompat.LoopLast(values) {
		last = append(last, pair{flag, value})
	}
	if !reflect.DeepEqual(last, []pair{{false, 10}, {false, 20}, {true, 30}}) {
		t.Errorf("LoopLast = %v", last)
	}
	var single [][2]bool
	for flag := range txpycompat.LoopFirst([]int{1}) {
		single = append(single, [2]bool{flag, true})
	}
	if len(single) != 1 || !single[0][0] {
		t.Errorf("LoopFirst single = %v", single)
	}
	for flag := range txpycompat.LoopFirst([]int{}) {
		t.Errorf("LoopFirst empty yielded %v", flag)
	}
	for flag := range txpycompat.LoopLast([]int{}) {
		t.Errorf("LoopLast empty yielded %v", flag)
	}

	var items []txpycompat.LoopItem[int]
	for item := range txpycompat.LoopFirstLast(values) {
		items = append(items, item)
	}
	wantItems := []txpycompat.LoopItem[int]{
		{First: true, Last: false, Value: 10},
		{First: false, Last: false, Value: 20},
		{First: false, Last: true, Value: 30},
	}
	if !reflect.DeepEqual(items, wantItems) {
		t.Errorf("LoopFirstLast = %v", items)
	}
	singleItems := []txpycompat.LoopItem[int]{}
	for item := range txpycompat.LoopFirstLast([]int{7}) {
		singleItems = append(singleItems, item)
	}
	if !reflect.DeepEqual(singleItems, []txpycompat.LoopItem[int]{{First: true, Last: true, Value: 7}}) {
		t.Errorf("LoopFirstLast single = %v", singleItems)
	}
	for item := range txpycompat.LoopFirstLast([]int{}) {
		t.Errorf("LoopFirstLast empty yielded %v", item)
	}

	type step struct {
		index int
		value int
	}
	collect := func(index, direction int, wrap bool) []step {
		var steps []step
		for i, value := range txpycompat.LoopFromIndex(values, index, direction, wrap) {
			steps = append(steps, step{i, value})
		}
		return steps
	}
	tests := []struct {
		name      string
		index     int
		direction int
		wrap      bool
		want      []step
	}{
		{"forward wrap", 0, 1, true, []step{{1, 20}, {2, 30}, {0, 10}}},
		{"backward wrap", 0, -1, true, []step{{2, 30}, {1, 20}, {0, 10}}},
		{"forward no wrap", 0, 1, false, []step{{1, 20}, {2, 30}}},
		{"backward no wrap", 2, -1, false, []step{{1, 20}, {0, 10}}},
		{"forward wraps mid", 1, 1, true, []step{{2, 30}, {0, 10}, {1, 20}}},
		{"backward wraps mid", 1, -1, true, []step{{0, 10}, {2, 30}, {1, 20}}},
		{"forward end", 2, 1, false, nil},
		{"backward start", 0, -1, false, nil},
	}
	for _, test := range tests {
		got := collect(test.index, test.direction, test.wrap)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("LoopFromIndex %s = %v, want %v", test.name, got, test.want)
		}
	}
	emptySteps := 0
	for range txpycompat.LoopFromIndex([]int{}, 0, 1, true) {
		emptySteps++
	}
	if emptySteps != 0 {
		t.Errorf("LoopFromIndex empty yielded %d steps", emptySteps)
	}
	// Invalid direction panics.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("LoopFromIndex invalid direction did not panic")
			}
		}()
		txpycompat.LoopFromIndex(values, 0, 0, true)
	}()
	// loopPyMod handles negatives.
	for _, test := range []struct{ a, b, want int }{{-1, 3, 2}, {5, 3, 2}, {0, 4, 0}, {-4, 4, 0}} {
		if got := txpycompat.LoopPyMod(test.a, test.b); got != test.want {
			t.Errorf("loopPyMod(%d, %d) = %d, want %d", test.a, test.b, got, test.want)
		}
	}
}

// ---------------------------------------------------------------------------
// duration.go errors
// ---------------------------------------------------------------------------

func TestMiscDurationErrors(t *testing.T) {
	base := txduration.NewDurationError("base")
	if base.Error() != "base" {
		t.Errorf("DurationError.Error = %q", base.Error())
	}
	var nilDurationError *txduration.DurationError
	if nilDurationError.Error() != "" {
		t.Errorf("nil DurationError.Error = %q", nilDurationError.Error())
	}
	parse := txduration.NewDurationParseError("bad")
	if parse.Error() != "bad" {
		t.Errorf("DurationParseError.Error = %q", parse.Error())
	}
	var durationError *txduration.DurationError
	if !errors.As(parse, &durationError) {
		t.Error("DurationParseError does not unwrap to DurationError")
	}
	var nilParse *txduration.DurationParseError
	if nilParse.Unwrap() != nil {
		t.Error("nil DurationParseError.Unwrap != nil")
	}
	_, err := txduration.DurationAsSeconds("300x")
	if err == nil || err.Error() != "'300x' is not a valid duration." {
		t.Errorf("invalid duration error = %v", err)
	}
	var parseError *txduration.DurationParseError
	if !errors.As(err, &parseError) {
		t.Errorf("invalid duration error type %T", err)
	}
}

// ---------------------------------------------------------------------------
// layout_resolve.go constructors
// ---------------------------------------------------------------------------

func TestMiscLayoutEdge(t *testing.T) {
	size := 12
	edge := txcss.NewLayoutEdge(&size, 2, 3)
	if edge.Size == nil || *edge.Size != 12 || edge.Fraction != 2 || edge.MinSize != 3 {
		t.Errorf("NewLayoutEdge = %+v", edge)
	}
	flexible := txcss.NewLayoutEdge(nil, 1, 1)
	if flexible.Size != nil || flexible.Fraction != 1 || flexible.MinSize != 1 {
		t.Errorf("NewLayoutEdge(nil) = %+v", flexible)
	}
}

// ---------------------------------------------------------------------------
// expand_tabs.go: ExpandTextTabsFromWidths
// ---------------------------------------------------------------------------

func TestMiscExpandTextTabsFromWidths(t *testing.T) {
	// No tabs: the original Text is returned unchanged.
	plain := richcore.NewText("no tabs here")
	if got := txcells.ExpandTextTabsFromWidths(plain, nil); got != plain {
		t.Error("ExpandTextTabsFromWidths without tabs did not return original")
	}
	if got := txcells.ExpandTextTabsFromWidths(nil, []int{4}); got != nil {
		t.Errorf("ExpandTextTabsFromWidths(nil) = %v", got)
	}
	// Tabs expanded using the widths list.
	line := richcore.NewText("\tfoo\tbar")
	expanded := txcells.ExpandTextTabsFromWidths(line, []int{4, 2})
	if expanded.Plain() != "    foo  bar" {
		t.Errorf("ExpandTextTabsFromWidths = %q, want %q", expanded.Plain(), "    foo  bar")
	}
	// Trailing tab.
	trailing := richcore.NewText("a\t")
	if got := txcells.ExpandTextTabsFromWidths(trailing, []int{4}).Plain(); got != "a    " {
		t.Errorf("trailing tab expansion = %q", got)
	}
	// Short widths list falls back to zero-width expansion.
	short := richcore.NewText("\t\tx")
	if got := txcells.ExpandTextTabsFromWidths(short, []int{3}).Plain(); !strings.HasPrefix(got, "   ") {
		t.Errorf("short widths expansion = %q", got)
	}
}

// ---------------------------------------------------------------------------
// spatial_map.go helpers
// ---------------------------------------------------------------------------

func TestMiscSpatialMapHelpers(t *testing.T) {
	spatialMap := txgeom.NewSpatialMap[int](10, 10)
	direct := spatialMap.RegionToGridCoordinates(txgeom.Region{X: 0, Y: 0, Width: 11, Height: 11})
	want := []txgeom.GridCoordinate{{0, 0}, {0, 1}, {1, 0}, {1, 1}}
	if !reflect.DeepEqual(direct, want) {
		t.Errorf("regionToGridCoordinates = %v, want %v", direct, want)
	}
	if got := txgeom.SpatialFloorDiv(-1, 10); got != -1 {
		t.Errorf("spatialFloorDiv(-1, 10) = %d, want -1", got)
	}
	if got := txgeom.SpatialFloorDiv(-10, 10); got != -1 {
		t.Errorf("spatialFloorDiv(-10, 10) = %d, want -1", got)
	}
	if got := txgeom.SpatialFloorDiv(19, 10); got != 1 {
		t.Errorf("spatialFloorDiv(19, 10) = %d, want 1", got)
	}
	// Overlay entries don't contribute to TotalRegion; fixed entries are always
	// returned.
	other := txgeom.NewSpatialMap[string](10, 10)
	other.Insert([]txgeom.SpatialEntry[string]{
		{Region: txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}, Value: "a"},
		{Region: txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}, Overlay: true, Value: "overlay"},
		{Region: txgeom.Region{X: 100, Y: 100, Width: 5, Height: 5}, Fixed: true, Value: "fixed"},
	})
	if other.TotalRegion != (txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}) {
		t.Errorf("TotalRegion = %v, want region of non-overlay entries", other.TotalRegion)
	}
	got := other.GetValuesInRegion(txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5})
	if !reflect.DeepEqual(got, []string{"fixed", "a", "overlay"}) && !reflect.DeepEqual(got, []string{"fixed", "overlay", "a"}) {
		t.Errorf("GetValuesInRegion = %v", got)
	}
}

// ---------------------------------------------------------------------------
// walk.go typed helpers
// ---------------------------------------------------------------------------

type miscMethodSelectable struct{}

func (miscMethodSelectable) IsContainer() bool { return true }
func (miscMethodSelectable) AllowSelect() bool { return false }
func (miscMethodSelectable) ContentRegion() txgeom.Region {
	return txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}
}
func (miscMethodSelectable) SelectionOrder() [2]int { return [2]int{7, 3} }

func TestMiscWalkTypedHelpers(t *testing.T) {
	// Interface implementations.
	method := miscMethodSelectable{}
	if !walkIsContainer(method) {
		t.Error("walkIsContainer(method) = false")
	}
	if walkAllowSelect(method) {
		t.Error("walkAllowSelect(method) = true")
	}
	if region, ok := walkContentRegion(method); !ok || region != (txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}) {
		t.Errorf("walkContentRegion(method) = %v, %v", region, ok)
	}
	if order := walkSelectionOrder(method); order != [2]int{7, 3} {
		t.Errorf("walkSelectionOrder(method) = %v", order)
	}

	// Defaults for types with no such methods.
	if walkIsContainer(struct{}{}) || !walkAllowSelect(struct{}{}) {
		t.Error("walkIsContainer/walkAllowSelect defaults wrong")
	}
	if _, ok := walkContentRegion(struct{}{}); ok {
		t.Error("walkContentRegion(struct{}{}) reported ok")
	}
	if order := walkSelectionOrder(struct{}{}); order != [2]int{} {
		t.Errorf("walkSelectionOrder default = %v", order)
	}

	// Nil interface safety.
	var nilNode any
	if walkIsContainer(nilNode) || !walkAllowSelect(nilNode) || walkSelectionOrder(nilNode) != [2]int{} {
		t.Error("nil node defaults wrong")
	}
	if _, ok := walkContentRegion(nilNode); ok {
		t.Error("nil node ContentRegion reported ok")
	}

	// walkChildrenOf uses typed provider interfaces.
	if children := walkChildrenOf(struct{}{}); children != nil {
		t.Errorf("walkChildrenOf(empty struct) = %v", children)
	}
	if children := walkChildrenOf(nil); children != nil {
		t.Errorf("walkChildrenOf(nil) = %v", children)
	}

	// walkNodesEqual compares DOM nodes by pointer.
	nodeA := newMiscDOMNode("a")
	nodeB := newMiscDOMNode("b")
	if !walkNodesEqual(nodeA, nodeA) || walkNodesEqual(nodeA, nodeB) || !walkNodesEqual(nodeA, &nodeA.DOMNode) {
		t.Errorf("walkNodesEqual incorrect")
	}
	if !walkNodesEqual(nil, nil) || walkNodesEqual(nil, nodeA) {
		t.Errorf("walkNodesEqual nil incorrect")
	}
	if !walkNodesEqual(1, 1) || walkNodesEqual(1, 2) {
		t.Errorf("walkNodesEqual non-DOM incorrect")
	}

	// walkChildrenOf on a DOM node returns displayed and visible children.
	parent := newMiscDOMNode("parent")
	child := newMiscDOMNode("child")
	miscMustAddChild(t, parent, child)
	domChildren := walkChildrenOf(parent)
	if len(domChildren) != 1 || domNodeOf(domChildren[0]).ID() != "child" {
		t.Errorf("walkChildrenOf(DOMNode) = %v", domChildren)
	}
}

// ---------------------------------------------------------------------------
// resolve.go: ResolveBoxModels and ResolveFractionUnit edge cases
// ---------------------------------------------------------------------------

type miscBoxCall struct {
	size       txgeom.Size
	viewport   txgeom.Size
	widthFrac  *big.Rat
	heightFrac *big.Rat
	greedy     bool
}

type miscBoxWidget struct {
	styles *txcss.RenderStyles
	calls  []miscBoxCall
	fn     func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error)
}

func (w *miscBoxWidget) Styles() *txcss.RenderStyles { return w.styles }

func (w *miscBoxWidget) GetBoxModel(size txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
	w.calls = append(w.calls, miscBoxCall{
		size:       size,
		viewport:   viewport,
		widthFrac:  txrender.RatClone(widthFraction),
		heightFrac: txrender.RatClone(heightFraction),
		greedy:     greedy,
	})
	if w.fn != nil {
		return w.fn(size, viewport, widthFraction, heightFraction, greedy)
	}
	return txrender.NewBoxModel(widthFraction, heightFraction, txgeom.Spacing{}), nil
}

func miscBoxScalar(t *testing.T, value string) *txcssscalar.Scalar {
	t.Helper()
	scalar, err := txcssscalar.ParseScalar(value)
	if err != nil {
		t.Fatalf("ParseScalar(%q): %v", value, err)
	}
	return &scalar
}

func miscStylesWith(configure func(*txcss.Styles)) *txcss.RenderStyles {
	base := txcss.NewStyles()
	configure(base)
	return txcss.NewRenderStyles(nil, base, txcss.NewStyles())
}

func TestMiscResolveBoxModels(t *testing.T) {
	if config := txcss.DefaultResolveBoxModelsConfig(); config.ResolveDimension != "width" || !config.Greedy {
		t.Errorf("DefaultResolveBoxModelsConfig = %+v", config)
	}
	config := txcss.DefaultResolveBoxModelsConfig()
	for _, option := range []txcss.ResolveBoxModelsOption{txcss.WithResolveDimension("height"), txcss.WithResolveGreedy(false)} {
		option(&config)
	}
	if config.ResolveDimension != "height" || config.Greedy {
		t.Errorf("ResolveBoxModels options = %+v", config)
	}

	viewport := txgeom.Size{Width: 80, Height: 24}

	// Fixed dimensions (no fractions).
	t.Run("fixed", func(t *testing.T) {
		w1 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("10") })}
		w2 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("20") })}
		results, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "10"), miscBoxScalar(t, "20")},
			[]txcss.BoxModelProvider{w1, w2},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		if len(results) != 2 {
			t.Fatalf("results = %v", results)
		}
		if !results[0].Equal(txrender.BoxModel{Width: miscRat(60), Height: miscRat(20), Margin: txgeom.Spacing{}}) {
			t.Errorf("results[0] = %+v", results[0])
		}
		if len(w1.calls) != 1 || w1.calls[0].size != (txgeom.Size{Width: 60, Height: 20}) || w1.calls[0].viewport != viewport || !w1.calls[0].greedy {
			t.Errorf("w1 calls = %+v", w1.calls)
		}
		if w1.calls[0].widthFrac.Cmp(miscRat(60)) != 0 || w1.calls[0].heightFrac.Cmp(miscRat(20)) != 0 {
			t.Errorf("w1 fractions = %s, %s", w1.calls[0].widthFrac, w1.calls[0].heightFrac)
		}
	})

	// Fixed dimensions with per-widget margins, margin argument and greedy
	// option.
	t.Run("fixed margins", func(t *testing.T) {
		w1 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) {
			_ = s.SetWidth("10")
			if err := s.SetMargin(2); err != nil {
				t.Fatalf("SetMargin: %v", err)
			}
		})}
		w2 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("20") })}
		_, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "10"), miscBoxScalar(t, "20")},
			[]txcss.BoxModelProvider{w1, w2},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 2, Height: 1},
			txcss.WithResolveGreedy(false),
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		if w1.calls[0].widthFrac.Cmp(miscRat(56)) != 0 || w1.calls[0].heightFrac.Cmp(miscRat(16)) != 0 {
			t.Errorf("w1 fractions = %s, %s; want 56, 16", w1.calls[0].widthFrac, w1.calls[0].heightFrac)
		}
		if w1.calls[0].greedy {
			t.Error("greedy option not applied")
		}
		if w2.calls[0].widthFrac.Cmp(miscRat(60)) != 0 || w2.calls[0].heightFrac.Cmp(miscRat(20)) != 0 {
			t.Errorf("w2 fractions = %s, %s; want 60, 20", w2.calls[0].widthFrac, w2.calls[0].heightFrac)
		}
	})

	// Fraction width: two 1fr widgets share the width.
	t.Run("fraction width", func(t *testing.T) {
		w1 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("1fr") })}
		w2 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("1fr") })}
		results, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "1fr"), miscBoxScalar(t, "1fr")},
			[]txcss.BoxModelProvider{w1, w2},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		for index, widget := range []*miscBoxWidget{w1, w2} {
			if len(widget.calls) != 1 {
				t.Fatalf("widget %d calls = %d", index, len(widget.calls))
			}
			if widget.calls[0].widthFrac.Cmp(miscRat(30)) != 0 || widget.calls[0].heightFrac.Cmp(miscRat(20)) != 0 {
				t.Errorf("widget %d fractions = %s, %s; want 30, 20", index, widget.calls[0].widthFrac, widget.calls[0].heightFrac)
			}
		}
		for index, result := range results {
			if !result.Equal(txrender.BoxModel{Width: miscRat(30), Height: miscRat(20), Margin: txgeom.Spacing{}}) {
				t.Errorf("result %d = %+v", index, result)
			}
		}
	})

	// Fraction height with resolve_dimension="height".
	t.Run("fraction height", func(t *testing.T) {
		w1 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetHeight("1fr") })}
		w2 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetHeight("1fr") })}
		results, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "1fr"), miscBoxScalar(t, "1fr")},
			[]txcss.BoxModelProvider{w1, w2},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
			txcss.WithResolveDimension("height"),
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		for index, widget := range []*miscBoxWidget{w1, w2} {
			if widget.calls[0].widthFrac.Cmp(miscRat(60)) != 0 || widget.calls[0].heightFrac.Cmp(miscRat(10)) != 0 {
				t.Errorf("widget %d fractions = %s, %s; want 60, 10", index, widget.calls[0].widthFrac, widget.calls[0].heightFrac)
			}
		}
		if len(results) != 2 || !results[0].Equal(txrender.BoxModel{Width: miscRat(60), Height: miscRat(10), Margin: txgeom.Spacing{}}) {
			t.Errorf("results = %+v", results)
		}
	})

	// Mixed fixed and fraction width, using total remaining excluding the
	// fixed widget's width.
	t.Run("mixed fixed and fraction", func(t *testing.T) {
		wFixed := &miscBoxWidget{
			styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("10") }),
			fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
				return txrender.NewBoxModel(miscRat(10), heightFraction, txgeom.Spacing{}), nil
			},
		}
		wFraction := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("1fr") })}
		results, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "10"), miscBoxScalar(t, "1fr")},
			[]txcss.BoxModelProvider{wFixed, wFraction},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		if len(results) != 2 {
			t.Fatalf("results = %+v", results)
		}
		if !results[0].Equal(txrender.BoxModel{Width: miscRat(10), Height: miscRat(20), Margin: txgeom.Spacing{}}) {
			t.Errorf("fixed result = %+v", results[0])
		}
		if len(wFraction.calls) != 1 || wFraction.calls[0].widthFrac.Cmp(miscRat(50)) != 0 {
			t.Errorf("fraction calls = %+v", wFraction.calls)
		}
		if !results[1].Equal(txrender.BoxModel{Width: miscRat(50), Height: miscRat(20), Margin: txgeom.Spacing{}}) {
			t.Errorf("fraction result = %+v", results[1])
		}
	})

	// Overlay screen widgets are excluded from fraction styles.
	t.Run("overlay screen", func(t *testing.T) {
		wOverlay := &miscBoxWidget{
			styles: miscStylesWith(func(s *txcss.Styles) {
				_ = s.SetWidth("10")
				if err := s.SetOverlay("screen"); err != nil {
					t.Fatalf("SetOverlay: %v", err)
				}
			}),
			fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
				return txrender.NewBoxModel(miscRat(10), heightFraction, txgeom.Spacing{}), nil
			},
		}
		wFraction := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("1fr") })}
		_, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "10"), miscBoxScalar(t, "1fr")},
			[]txcss.BoxModelProvider{wOverlay, wFraction},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		if len(wFraction.calls) != 1 || wFraction.calls[0].widthFrac.Cmp(miscRat(60)) != 0 {
			t.Errorf("fraction calls with overlay = %+v", wFraction.calls)
		}
	})

	// Error propagation.
	t.Run("error", func(t *testing.T) {
		boom := errors.New("box error")
		w := &miscBoxWidget{
			styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("10") }),
			fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
				return txrender.BoxModel{}, boom
			},
		}
		if _, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "10")},
			[]txcss.BoxModelProvider{w},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
		); !errors.Is(err, boom) {
			t.Errorf("ResolveBoxModels error = %v, want boom", err)
		}
	})

	// Count is the shortest of dimensions and widgets.
	t.Run("zip truncation", func(t *testing.T) {
		w1 := &miscBoxWidget{styles: miscStylesWith(func(s *txcss.Styles) { _ = s.SetWidth("10") })}
		results, err := txcss.ResolveBoxModels(
			[]*txcssscalar.Scalar{miscBoxScalar(t, "10")},
			[]txcss.BoxModelProvider{w1, w1},
			txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 0},
		)
		if err != nil {
			t.Fatalf("ResolveBoxModels: %v", err)
		}
		if len(results) != 1 {
			t.Errorf("results len = %d, want 1", len(results))
		}
	})

	// Zero or missing fraction unit guard.
	if unit, err := txcss.ResolveFractionUnit(nil, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, miscRat(10)); err != nil || unit.Cmp(miscRat(1)) != 0 {
		t.Errorf("ResolveFractionUnit(nil) = %v, %v", unit, err)
	}
	if unit, err := txcss.ResolveFractionUnit([]*txcss.RenderStyles{miscRenderStyles("1fr", nil, nil)}, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, miscRat(0)); err != nil || unit.Cmp(miscRat(1)) != 0 {
		t.Errorf("ResolveFractionUnit(0) = %v, %v", unit, err)
	}
}

// ---------------------------------------------------------------------------
// system_commands.go: reflected struct conversion and fields
// ---------------------------------------------------------------------------

type miscNamedSystemCommand struct {
	Title    string
	Help     string
	Callback any
	Discover bool
}

type miscNamedSystemApp struct{}

func (miscNamedSystemApp) GetSystemCommands(screen any) []miscNamedSystemCommand {
	return []miscNamedSystemCommand{
		{Title: "One", Help: "First", Callback: "one-cb", Discover: true},
		{Title: "Two", Help: "Second", Callback: "two-cb", Discover: false},
	}
}

func TestMiscSystemCommandsReflectionExtra(t *testing.T) {
	provider := NewSystemCommandsProvider(miscNamedSystemApp{}, nil)
	commands := provider.Commands()
	if len(commands) != 2 {
		t.Fatalf("Commands = %+v", commands)
	}
	if commands[0].Title != "One" || commands[0].Help != "First" || commands[0].Callback != "one-cb" || !commands[0].Discover {
		t.Errorf("commands[0] = %+v", commands[0])
	}
	if commands[1].Title != "Two" || commands[1].Discover {
		t.Errorf("commands[1] = %+v", commands[1])
	}
	discoveries := provider.Discover()
	if len(discoveries) != 1 || discoveries[0].Display != "One" {
		t.Errorf("Discover = %+v", discoveries)
	}
}

// ---------------------------------------------------------------------------
// suggester.go options
// ---------------------------------------------------------------------------

func TestMiscSuggesterOptions(t *testing.T) {
	config := suggestFromListConfig{CaseSensitive: true, UseCache: true}
	WithSuggestFromListUseCache(false)(&config)
	if config.UseCache {
		t.Error("WithSuggestFromListUseCache(false) did not apply")
	}
	suggester := NewSuggestFromList([]string{"abc"}, WithSuggestFromListUseCache(false))
	if suggester.Cache != nil {
		t.Error("SuggestFromList UseCache(false) still has cache")
	}
	// Suggester with a nil function and missing suggestion.
	calls := 0
	cfg := DefaultSuggesterConfig()
	WithSuggesterUseCache(false)(&cfg)
	WithSuggesterCaseSensitive(true)(&cfg)
	if cfg.UseCache || !cfg.CaseSensitive {
		t.Errorf("Suggester options config = %+v", cfg)
	}
	custom := NewSuggester(func(value string) (string, bool) {
		calls++
		return "suggestion-" + value, value != ""
	}, WithSuggesterUseCache(false), WithSuggesterCaseSensitive(true))
	target := &miscSuggestionTarget{}
	custom.GetSuggestionFor(target, "")
	if calls != 1 || len(target.messages) != 0 {
		t.Errorf("empty suggestion calls=%d messages=%v", calls, target.messages)
	}
	custom.GetSuggestionFor(target, "x")
	if len(target.messages) != 1 {
		t.Fatalf("suggestion messages = %v", target.messages)
	}
	ready := target.messages[0].(*SuggestionReady)
	if ready.Value != "x" || ready.Suggestion != "suggestion-x" {
		t.Errorf("ready = %+v", ready)
	}
	// SuggestionReady initialised with name "suggestion_ready".
	if ready.HandlerName() == "" {
		t.Error("SuggestionReady HandlerName empty")
	}
}

// ---------------------------------------------------------------------------
// lazy.go helpers
// ---------------------------------------------------------------------------

type miscOwnerHost struct {
	DOMNode
	mounted []any
	removed []any
}

func (h *miscOwnerHost) MountNode(node any, after any) error {
	h.mounted = append(h.mounted, node)
	return nil
}

func (h *miscOwnerHost) RemoveNode(node any) error {
	h.removed = append(h.removed, node)
	return nil
}

func TestMiscLazyHelpers(t *testing.T) {
	owner := &miscOwnerHost{}
	owner.Init(owner, nil)
	raw := &DOMNode{}
	raw.Init(owner, nil)
	if host := lazyMountHostOf(raw); host != owner {
		t.Errorf("lazyMountHostOf(raw DOMNode) = %v, want owner", host)
	}
	if host := lazyMountHostOf(&miscLazyParent{}); host == nil {
		t.Errorf("lazyMountHostOf(LazyMountHost) = nil")
	}
	// MessagePump owner fallback.
	if host := lazyMountHostOf(&MessagePump{}); host != nil {
		t.Errorf("lazyMountHostOf(empty pump) = %v", host)
	}
	if pump := lazyMessagePumpOf(nil); pump != nil {
		t.Errorf("lazyMessagePumpOf(nil) = %v", pump)
	}
	pump := &MessagePump{}
	if lazyMessagePumpOf(pump) != pump {
		t.Error("lazyMessagePumpOf(pump) != pump")
	}
	dom := newMiscDOMNode("dom")
	if lazyMessagePumpOf(dom) != &dom.MessagePump {
		t.Error("lazyMessagePumpOf(dom) != dom pump")
	}
	// RevealChildren with a host parent queues the callback without panicking.
	parent := &miscLazyParent{}
	parent.Init(parent, nil)
	reveal := NewReveal(&miscComposeWidget{})
	reveal.RevealChildren(parent, []any{"a", "b"})
	// MountComposedWidgets with a parent present schedules the mount.
	parent.AddChild(reveal)
	reveal.MountComposedWidgets(nil)
	lazy := NewLazy(&miscComposeWidget{})
	parent.AddChild(lazy)
	lazy.MountComposedWidgets(nil)
	// Calling reveal helpers with nil widgets is a no-op.
	reveal.RevealChildren(parent, nil)
}

// ---------------------------------------------------------------------------
// doc.go helper coverage
// ---------------------------------------------------------------------------

func TestMiscDocHelpers(t *testing.T) {
	// CSS paths come from typed providers.
	if got := screenshotAppCSSPaths(miscCSSPathApp{paths: []string{"typed.css"}}); !reflect.DeepEqual(got, []string{"typed.css"}) {
		t.Errorf("screenshotAppCSSPaths = %v", got)
	}
	if got := screenshotAppCSSPaths(struct{}{}); got != nil {
		t.Errorf("screenshotAppCSSPaths empty = %v", got)
	}
	if got := screenshotAppTitle(nil); got != "" {
		t.Errorf("screenshotAppTitle(nil) = %q", got)
	}

	// Typed pilot helper calls.
	pilot := &miscPilot{}
	if err := pilotPause(pilot, 0.25); err != nil {
		t.Errorf("pilotPause: %v", err)
	}
	if err := pilotPress(pilot, "a", "b"); err != nil {
		t.Errorf("pilotPress: %v", err)
	}
	if err := pilotHover(pilot, "#x"); err != nil {
		t.Errorf("pilotHover: %v", err)
	}
	if err := pilotWaitForScheduledAnimations(pilot); err != nil {
		t.Errorf("pilotWaitForScheduledAnimations: %v", err)
	}
	if !reflect.DeepEqual(pilot.paused, []float64{0.25}) || !reflect.DeepEqual(pilot.presses, []string{"a", "b"}) || pilot.hovered != "#x" || pilot.waits != 1 {
		t.Errorf("pilot calls = %+v", pilot)
	}
	if err := pilotPause(nil, 0); err != nil {
		t.Errorf("pilotPause(nil) = %v", err)
	}
	if err := pilotPress(nil, "a"); err != nil {
		t.Errorf("pilotPress(nil) = %v", err)
	}
	if err := pilotHover(nil, "#x"); err != nil {
		t.Errorf("pilotHover(nil) = %v", err)
	}
	if err := pilotWaitForScheduledAnimations(nil); err != nil {
		t.Errorf("pilotWaitForScheduledAnimations(nil) = %v", err)
	}
	if err := pilotPress(pilot); err != nil {
		t.Errorf("pilotPress no keys = %v", err)
	}
}

// ---------------------------------------------------------------------------
// filter.go option coverage
// ---------------------------------------------------------------------------

func TestMiscFilterOptions(t *testing.T) {
	// Disabled / enabled constructors.
	if !NewMonochrome().IsEnabled() || NewMonochrome(false).IsEnabled() {
		t.Error("Monochrome enabled constructor wrong")
	}
	if !NewNoColor().IsEnabled() || NewNoColor(false).IsEnabled() {
		t.Error("NoColor enabled constructor wrong")
	}
	ansi := NewANSIToTruecolor(richcolor.Monokai, false)
	if ansi.IsEnabled() {
		t.Error("ANSIToTruecolor(false) enabled = true")
	}
	// Background color fallback when the style has no background.
	style := richstyle.NewStyle(richstyle.WithColor(richcolor.ColorFromRGB(255, 255, 255)), richstyle.WithDim(true))
	dimmed := DimStyle(style, txcolor.Color{R: 0, G: 0, B: 0, A: 1}, 0.5)
	triplet := miscTriplet(t, dimmed.Color)
	if triplet.Red != 127 || triplet.Green != 127 || triplet.Blue != 127 {
		t.Errorf("DimStyle default background = %+v", triplet)
	}
	// DimStyle uses an explicit background color when present.
	explicitBg := richstyle.NewStyle(richstyle.WithBgcolor(richcolor.ColorFromRGB(0, 0, 255)), richstyle.WithColor(richcolor.ColorFromRGB(255, 255, 255)), richstyle.WithDim(true))
	dimmedExplicit := DimStyle(explicitBg, txcolor.Color{R: 0, G: 0, B: 0, A: 1}, 0.5)
	explicitTriplet := miscTriplet(t, dimmedExplicit.Color)
	if explicitTriplet.Red != 127 || explicitTriplet.Green != 127 || explicitTriplet.Blue != 255 {
		t.Errorf("DimStyle explicit bg = %+v", explicitTriplet)
	}
	// DimStyle with no color does not crash.
	noColorStyle := richstyle.NewStyle(richstyle.WithDim(true))
	if result := DimStyle(noColorStyle, txcolor.Color{}, 0.5); result.Dim != nil && *result.Dim {
		t.Error("DimStyle with no color did not clear dim")
	}
	// MonochromeStyle with backgrounds.
	mono := MonochromeStyle(richstyle.NewStyle(richstyle.WithBgcolor(richcolor.ColorFromRGB(0, 255, 0))))
	if mono.Bgcolor == nil {
		t.Error("MonochromeStyle dropped bgcolor")
	}
	// filterColorFromRich with default color and system colors.
	defaultColor := richcolor.DefaultColor()
	if got := filterColorFromRich(&defaultColor); !got.ANSI.Set || got.ANSI.Index != -1 {
		t.Errorf("filterColorFromRich(default) = %+v", got)
	}
	if got := filterColorFromRich(nil); got != txcolor.Transparent {
		t.Errorf("filterColorFromRich(nil) = %+v", got)
	}
	// NoColor preserves control codes.
	noColor := NewNoColor()
	result := noColor.Apply([]richcore.Segment{{Text: "x", Control: []richcore.ControlCode{richcore.NewControlCode(richcore.ControlTypeBell)}}}, txcolor.Color{})
	if len(result) != 1 || len(result[0].Control) != 1 {
		t.Errorf("NoColor control codes = %+v", result)
	}
	// DimFilter with a custom factor.
	custom := NewDimFilter(0.25)
	if custom.DimFactor != 0.25 {
		t.Errorf("NewDimFilter(0.25) = %v", custom.DimFactor)
	}
}

// ---------------------------------------------------------------------------
// parser.go: ParseFunc errors and nil parse
// ---------------------------------------------------------------------------

// miscAwaitRead reads one character, reporting whether it reached a clean
// ParseEOF end of input.
func miscAwaitRead(p *Parser[string]) (eof bool, err error) {
	_, readErr := p.Read1()
	var parseEOF *ParseEOF
	if errors.As(readErr, &parseEOF) {
		return true, nil
	}
	return false, readErr
}

func TestMiscParserErrors(t *testing.T) {
	// A parse function returning an error propagates it from Feed.
	boom := errors.New("parse failed")
	parser := NewParser(func(p *Parser[string], emit func(string)) error {
		eof, readErr := miscAwaitRead(p)
		if readErr != nil {
			return readErr
		}
		if eof {
			return nil
		}
		return boom
	})
	if _, err := parser.Feed("a"); !errors.Is(err, boom) {
		t.Errorf("Feed error = %v, want boom", err)
	}
	// A panic in the parse function becomes a ParseError.
	panicker := NewParser(func(p *Parser[string], emit func(string)) error {
		panic("parser exploded")
	})
	if _, err := panicker.Feed(""); err == nil {
		t.Error("panicking parser expected error")
	} else {
		var parseError *ParseError
		if !errors.As(err, &parseError) {
			t.Errorf("panic error type %T", err)
		}
	}
	// Nil parse function completes immediately.
	nilParser := NewParser[string](nil)
	if tokens, err := nilParser.Feed("abc"); err != nil || len(tokens) != 0 {
		t.Errorf("nil parser Feed = %v, %v", tokens, err)
	}
	// Timeout before any source (no awaiting timeout): nothing happens.
	if tokens, err := nilParser.Tick(); err != nil || len(tokens) != 0 {
		t.Errorf("nil parser Tick = %v, %v", tokens, err)
	}
}

// ---------------------------------------------------------------------------
// Additional coverage: getters parent chain, strftime, path variants
// ---------------------------------------------------------------------------

func TestMiscAppGetterParentChain(t *testing.T) {
	app := newMiscWorkerApp()
	parent := newMiscDOMNode("parent")
	parent.SetApp(app)
	child := newMiscDOMNode("child")
	miscMustAddChild(t, parent, child)
	// The app is only set on the parent pump; the getter walks up via
	// ParentNode and finds it.
	got, err := NewApp().Get(context.Background(), child)
	if err != nil || got != app {
		t.Errorf("AppGetter parent chain = %v, %v", got, err)
	}
	// A node with no app and no parent raises NoActiveAppError.
	lonely := newMiscDOMNode("lonely")
	if _, err := NewApp().Get(context.Background(), lonely); err == nil {
		t.Error("AppGetter lonely node expected error")
	}
	// Weak type check across interfaces: an interface type that the app does
	// not implement fails.
	wrongInterface := NewApp(reflect.TypeOf((*LazyMountHost)(nil)).Elem())
	if _, err := wrongInterface.Get(context.Background(), parent); err == nil {
		t.Error("AppGetter interface type mismatch expected error")
	}
	// An interface type the app implements passes.
	matchingInterface := NewApp(reflect.TypeOf((*AppHost)(nil)).Elem())
	if got, err := matchingInterface.Get(context.Background(), parent); err != nil || got != app {
		t.Errorf("AppGetter interface match = %v, %v", got, err)
	}
	// getterTypeOf variants.
	if typ := getterTypeOf(reflect.TypeOf(0)); typ != reflect.TypeOf(0) {
		t.Errorf("getterTypeOf(reflect.Type) = %v", typ)
	}
	if typ := getterTypeOf(0); typ != reflect.TypeOf(0) {
		t.Errorf("getterTypeOf(value) = %v", typ)
	}
	if typ := getterTypeOf(nil); typ != nil {
		t.Errorf("getterTypeOf(nil) = %v", typ)
	}
	// NewQueryOne with a type selector and an exemplar value.
	typeSelector := NewQueryOne(reflect.TypeOf(&miscSelectableNode{}))
	if typeSelector.Selector != "miscSelectableNode" || typeSelector.ExpectType != reflect.TypeOf(&miscSelectableNode{}) {
		t.Errorf("NewQueryOne(type) = %+v", typeSelector)
	}
	exemplar := NewQueryOne(miscSelectableNode{})
	if exemplar.Selector != "miscSelectableNode" || exemplar.ExpectType != reflect.TypeOf(miscSelectableNode{}) {
		t.Errorf("NewQueryOne(exemplar) = %+v", exemplar)
	}
	withExpect := NewQueryOne("#label1", &miscDOMNode{})
	if withExpect.ExpectType != reflect.TypeOf(&miscDOMNode{}) {
		t.Errorf("NewQueryOne expectType = %v", withExpect.ExpectType)
	}
	// NewApp with a nil option resolves no type.
	nilGetter := NewApp(nil)
	if nilGetter.AppType != nil {
		t.Errorf("NewApp(nil).AppType = %v", nilGetter.AppType)
	}
}

func TestMiscPyStrftime(t *testing.T) {
	now := time.Date(2023, 1, 2, 15, 4, 5, 123456000, time.Local)
	tests := []struct {
		format string
		want   string
	}{
		{"%a %A %b %B", "Mon Monday Jan January"},
		{"%H:%M:%S %p %I", "15:04:05 PM 03"},
		{"%j %w %u", "002 1 1"},
		{"%y %Y %C %e %f", "23 2023 20  2 123456"},
		{"%%", "%"},
		{"%b %h %B", "Jan Jan January"},
		{"%d/%m/%Y", "02/01/2023"},
		{"%-d %-m %-H %-I %-M %-S", "2 1 15 3 4 5"},
		{"%c", "Mon Jan  2 15:04:05 2023"},
		{"%x %X", "01/02/23 15:04:05"},
		{"%q", "%q"},
		{"%-q", "%-q"},
		{"trailing %", "trailing %"},
	}
	for _, test := range tests {
		if got := txpycompat.PyStrftime(now, test.format); got != test.want {
			t.Errorf("pyStrftime(%q) = %q, want %q", test.format, got, test.want)
		}
	}
	// %z and %Z use the time's zone.
	utc := time.Date(2023, 1, 2, 15, 4, 5, 0, time.UTC)
	if got := txpycompat.PyStrftime(utc, "%z %Z"); got != "+0000 UTC" {
		t.Errorf("pyStrftime UTC = %q", got)
	}
	fixed := time.Date(2023, 1, 2, 15, 4, 5, 0, time.FixedZone("TEST", -5*3600-30*60))
	if got := txpycompat.PyStrftime(fixed, "%z"); got != "-0530" {
		t.Errorf("pyStrftime negative offset = %q", got)
	}
	// pyPadNumber formatting.
	if got := txpycompat.PyPadNumber(7, 3, false, '0'); got != "007" {
		t.Errorf("pyPadNumber = %q", got)
	}
	if got := txpycompat.PyPadNumber(7, 3, true, '0'); got != "7" {
		t.Errorf("pyPadNumber noPad = %q", got)
	}
}

type miscBasePathStringField struct {
	BasePath miscPathLike
}

type miscBasePathPtrField struct {
	BasePath *string
}

type miscBasePathEmptyProvider struct{}

func (m miscBasePathEmptyProvider) BasePath() string { return "" }

func TestMiscPathBaseVariants(t *testing.T) {
	dir := t.TempDir()
	resolvedDir := dir
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		resolvedDir = resolved
	}
	tests := []struct {
		name string
		obj  any
	}{
		{"string field", miscBasePathStringField{BasePath: miscPathLike(dir)}},
		{"pointer field", miscBasePathPtrField{BasePath: &dir}},
		{"provider", miscBasePathProvider{base: dir}},
	}
	for _, test := range tests {
		got, err := MakePathObjectRelative("style.css", test.obj)
		if err != nil {
			t.Errorf("%s: %v", test.name, err)
			continue
		}
		want := filepath.Join(resolvedDir, "style.css")
		if got != want {
			t.Errorf("%s: got %q, want %q", test.name, got, want)
		}
	}
	// Empty provider falls back to the working directory.
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalDir) })
	t.Chdir(dir)
	got, err := MakePathObjectRelative("cwd.css", miscBasePathEmptyProvider{})
	if err != nil {
		t.Fatalf("cwd fallback: %v", err)
	}
	if want := filepath.Join(resolvedDir, "cwd.css"); got != want {
		t.Errorf("cwd fallback = %q, want %q", got, want)
	}
	// Nil object also falls back to cwd.
	got, err = MakePathObjectRelative("nil.css", nil)
	if err != nil {
		t.Fatalf("nil fallback: %v", err)
	}
	if want := filepath.Join(resolvedDir, "nil.css"); got != want {
		t.Errorf("nil fallback = %q, want %q", got, want)
	}
	// A base path with an extension that doesn't exist is treated as a file.
	fileLike := miscBasePathProvider{base: filepath.Join(dir, "fake_module.py")}
	got, err = MakePathObjectRelative("child.css", fileLike)
	if err != nil {
		t.Fatalf("file-like base: %v", err)
	}
	if want := filepath.Join(resolvedDir, "child.css"); got != want {
		t.Errorf("file-like base = %q, want %q", got, want)
	}
	// CSSBasePathProvider returning a base directory.
	if _, ok := cssBasePathOf(miscBasePathProvider{base: dir}); !ok {
		t.Error("cssBasePathOf provider not found")
	}
	if _, ok := cssBasePathOf(nil); ok {
		t.Error("cssBasePathOf(nil) reported ok")
	}
	if _, ok := cssBasePathOf(42); ok {
		t.Error("cssBasePathOf(42) reported ok")
	}
}

func TestMiscSlogLoggerOptions(t *testing.T) {
	var customBuf bytes.Buffer
	custom := slog.New(slog.NewTextHandler(&customBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	injected := NewTextualApp(WithAppSlogLogger(custom))
	if injected.SlogLogger() != custom {
		t.Fatal("WithAppSlogLogger did not install the provided logger")
	}
	injected.SlogLogger().Info("injected-record", "k", "v")
	if got := customBuf.String(); !strings.Contains(got, "injected-record") || !strings.Contains(got, "k=v") {
		t.Errorf("injected logger output = %q", got)
	}

	var buf bytes.Buffer
	app := NewTextualApp(WithAppLogWriter(&buf), WithAppLogLevel(slog.LevelWarn))
	app.SlogLogger().Info("hidden-info", "n", 1)
	if buf.Len() != 0 {
		t.Errorf("info record should be filtered at warn level, got %q", buf.String())
	}
	app.SlogLogger().Warn("shown-warn", "n", 2)
	got := buf.String()
	if !strings.Contains(got, "shown-warn") || !strings.Contains(got, "n=2") {
		t.Errorf("warn output = %q", got)
	}
	if strings.Contains(got, "hidden-info") {
		t.Errorf("filtered info record leaked into %q", got)
	}
}

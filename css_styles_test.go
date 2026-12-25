package textual

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// float64Ptr returns a pointer to value.
func float64Ptr(value float64) *float64 { return &value }

// stylesOracleSourceDir finds ref/textual/src, skipping the test when absent.
func stylesOracleSourceDir(t *testing.T) string {
	t.Helper()
	if override := os.Getenv("TEXTUAL_ORACLE_SOURCE"); override != "" {
		return override
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		candidate := filepath.Join(dir, "ref", "textual", "src")
		if info, err := os.Stat(filepath.Join(candidate, "textual", "css", "styles.py")); err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Skip("ref/textual/src not found; skipping Python oracle comparison")
	return ""
}

// stylesOracleCall runs a Python oracle script with JSON input and decodes its
// JSON output into T.
func stylesOracleCall[T any](t *testing.T, script string, input any) T {
	t.Helper()
	interpreter := os.Getenv("TEXTUAL_ORACLE_PYTHON")
	if interpreter == "" {
		for _, candidate := range []string{"python", "python3", "py"} {
			if path, err := exec.LookPath(candidate); err == nil {
				interpreter = path
				break
			}
		}
	}
	if interpreter == "" {
		t.Skip("Python interpreter not found; skipping Python oracle comparison")
	}
	sourceDir := stylesOracleSourceDir(t)

	scriptPath := filepath.Join(t.TempDir(), "styles_oracle.py")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write oracle script: %v", err)
	}
	inputJSON, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal oracle input: %v", err)
	}

	cmd := exec.Command(interpreter, scriptPath)
	cmd.Stdin = bytes.NewReader(inputJSON)
	environ := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "PYTHONPATH") || strings.EqualFold(name, "PYTHONHOME") {
			continue
		}
		environ = append(environ, entry)
	}
	environ = append(environ, "PYTHONPATH="+sourceDir, "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	cmd.Env = environ
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := stderr.String()
		var execError *exec.Error
		if errors.As(err, &execError) {
			t.Skipf("could not run Python interpreter %q (%v); skipping Python oracle comparison", interpreter, err)
		}
		if strings.Contains(message, "ModuleNotFoundError") || strings.Contains(message, "ImportError") {
			t.Skipf("Python oracle dependencies are unavailable (%v):\n%s", err, message)
		}
		t.Fatalf("python oracle failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), message)
	}
	var result T
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode oracle output: %v\nraw output:\n%s", err, stdout.String())
	}
	return result
}

// mockStyleNode implements every optional node hook used by Styles.
type mockStyleNode struct {
	mounted    bool
	parent     any
	children   []any
	events     []mockRefreshEvent
	richStyle  richstyle.Style
	outerSize  txgeom.Size
	appSize    txgeom.Size
	callLater  []func()
	animator   *mockBoundAnimator
	scrollbars int
	showH      bool
	showV      bool
	hRefreshes int
	vRefreshes int
	nodesDone  int
	pointer    int
}

type mockRefreshEvent struct {
	kind    string
	layout  bool
	repaint bool
}

type mockBoundAnimator struct {
	boundTarget *txcss.RenderStyles
	calls       []mockAnimateCall
}

type mockAnimateCall struct {
	attribute string
	value     any
	options   txcss.AnimateOptions
}

func newMockStyleNode() *mockStyleNode {
	return &mockStyleNode{
		mounted:   true,
		outerSize: txgeom.Size{Width: 30, Height: 20},
		appSize:   txgeom.Size{Width: 80, Height: 24},
		animator:  &mockBoundAnimator{},
	}
}

func (n *mockStyleNode) IsMounted() bool { return n.mounted }
func (n *mockStyleNode) RefreshNode(layout, repaint bool) {
	n.events = append(n.events, mockRefreshEvent{kind: "refresh", layout: layout, repaint: repaint})
}
func (n *mockStyleNode) ParentNode() any { return n.parent }
func (n *mockStyleNode) StyleChildren(reverse bool) []any {
	return append([]any(nil), n.children...)
}
func (n *mockStyleNode) NodesUpdated() {
	n.events = append(n.events, mockRefreshEvent{kind: "nodes_updated"})
	n.nodesDone++
}
func (n *mockStyleNode) Screen() any { return n }
func (n *mockStyleNode) UpdatePointerShape() {
	n.events = append(n.events, mockRefreshEvent{kind: "pointer"})
	n.pointer++
}
func (n *mockStyleNode) RefreshScrollbars() {
	n.events = append(n.events, mockRefreshEvent{kind: "scrollbars"})
	n.scrollbars++
}
func (n *mockStyleNode) ShowHorizontalScrollbar() bool { return n.showH }
func (n *mockStyleNode) RefreshHorizontalScrollbar() {
	n.events = append(n.events, mockRefreshEvent{kind: "h_scrollbar"})
	n.hRefreshes++
}
func (n *mockStyleNode) ShowVerticalScrollbar() bool { return n.showV }
func (n *mockStyleNode) RefreshVerticalScrollbar() {
	n.events = append(n.events, mockRefreshEvent{kind: "v_scrollbar"})
	n.vRefreshes++
}
func (n *mockStyleNode) OuterSize() txgeom.Size { return n.outerSize }
func (n *mockStyleNode) AppSize() txgeom.Size   { return n.appSize }
func (n *mockStyleNode) CallLater(callback func()) {
	n.callLater = append(n.callLater, callback)
}
func (n *mockStyleNode) RichStyle() richstyle.Style { return n.richStyle }
func (n *mockStyleNode) BindStyleAnimator(target *txcss.RenderStyles) txcss.BoundAnimator {
	n.animator.boundTarget = target
	return n.animator
}

func (a *mockBoundAnimator) Animate(attribute string, value any, options txcss.AnimateOptions) {
	a.calls = append(a.calls, mockAnimateCall{attribute: attribute, value: value, options: options})
}

func assertRefreshEvents(t *testing.T, got, want []mockRefreshEvent) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("refresh events = %#v, want %#v", got, want)
	}
}

func refreshOnly(layout bool) []mockRefreshEvent {
	return []mockRefreshEvent{{kind: "refresh", layout: layout, repaint: true}}
}

// ---------------------------------------------------------------------------
// Transition
// ---------------------------------------------------------------------------

func TestTransition(t *testing.T) {
	defaults := txcss.DefaultTransition()
	if defaults != (txcss.Transition{Duration: 1.0, Easing: "linear", Delay: 0.0}) {
		t.Errorf("DefaultTransition() = %+v", defaults)
	}
	cases := []struct {
		transition txcss.Transition
		want       string
	}{
		{txcss.Transition{Duration: 1.0, Easing: "linear", Delay: 0}, "1.0s"},
		{txcss.Transition{Duration: 0.5, Easing: "in_out_cubic", Delay: 0}, "0.5s in_out_cubic"},
		{txcss.Transition{Duration: 2.0, Easing: "linear", Delay: 1.0}, "2.0s linear 1.0"},
		{txcss.Transition{Duration: 2.5, Easing: "ease_in_out", Delay: 0.25}, "2.5s ease_in_out 0.2"},
		{txcss.Transition{Duration: 1.25, Easing: "linear", Delay: 0.05}, "1.2s linear 0.1"},
	}
	for _, testCase := range cases {
		if got := testCase.transition.String(); got != testCase.want {
			t.Errorf("Transition%+v.String() = %q, want %q", testCase.transition, got, testCase.want)
		}
	}
	if !defaults.Equal(txcss.DefaultTransition()) || defaults.Equal(txcss.NewTransition(2, "linear", 0)) {
		t.Errorf("Transition.Equal mismatch")
	}
}

func TestTransitionsMapping(t *testing.T) {
	first := txcss.NewTransition(1, "linear", 0)
	second := txcss.NewTransition(2, "in_out_cubic", 0.5)

	transitions := txcss.NewTransitions()
	if !transitions.IsEmpty() || transitions.Len() != 0 {
		t.Fatalf("new transitions not empty")
	}
	transitions.Set("background", first)
	transitions.Set("offset", second)
	transitions.Set("color", first)
	if transitions.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", transitions.Len())
	}
	if keys := transitions.Keys(); !reflect.DeepEqual(keys, []string{"background", "offset", "color"}) {
		t.Errorf("Keys() = %v", keys)
	}
	if value, ok := transitions.Get("offset"); !ok || !value.Equal(second) {
		t.Errorf("Get(offset) = %+v, %v", value, ok)
	}
	if _, ok := transitions.Get("missing"); ok {
		t.Errorf("Get(missing) found")
	}
	// Updating an existing key keeps its position.
	transitions.Set("background", second)
	if keys := transitions.Keys(); !reflect.DeepEqual(keys, []string{"background", "offset", "color"}) {
		t.Errorf("Keys() after update = %v", keys)
	}

	items := transitions.Items()
	wantItems := []txcss.TransitionItem{
		{Name: "background", Transition: second},
		{Name: "offset", Transition: second},
		{Name: "color", Transition: first},
	}
	if !reflect.DeepEqual(items, wantItems) {
		t.Errorf("Items() = %+v, want %+v", items, wantItems)
	}

	// Copying is independent, while assigning a Transitions value shares state.
	copyValue := transitions.Copy()
	copyValue.Set("width", first)
	if transitions.Len() != 3 || copyValue.Len() != 4 {
		t.Errorf("copy not independent: %d / %d", transitions.Len(), copyValue.Len())
	}
	shared := transitions
	shared.Set("height", first)
	if transitions.Len() != 4 {
		t.Errorf("shared mapping did not observe Set: %d", transitions.Len())
	}

	transitions.Delete("height")
	if transitions.Has("height") || transitions.Len() != 3 {
		t.Errorf("Delete(height) failed: %v", transitions.Keys())
	}
	if got := transitions.Map(); len(got) != 3 || !got["offset"].Equal(second) {
		t.Errorf("Map() = %+v", got)
	}

	fromMap := txcss.TransitionsFromMap(map[string]txcss.Transition{
		"offset":     second,
		"background": second,
		"color":      first,
	})
	if keys := fromMap.Keys(); !reflect.DeepEqual(keys, []string{"background", "color", "offset"}) {
		t.Errorf("TransitionsFromMap Keys() = %v", keys)
	}
	if !fromMap.Equal(transitions) {
		t.Errorf("Equal() = false for equal mappings")
	}
	other := fromMap.Copy()
	other.Set("offset", first)
	if fromMap.Equal(other) {
		t.Errorf("Equal() = true for differing mappings")
	}
}

func TestTransitionOracle(t *testing.T) {
	const script = `
import json, sys
from textual.css.transition import Transition
data = json.load(sys.stdin)
print(json.dumps([str(Transition(*item)) for item in data]))
`
	input := [][]any{
		{1.0, "linear", 0.0},
		{0.5, "in_out_cubic", 0.0},
		{2.0, "linear", 1.0},
		{2.5, "ease_in_out", 0.25},
		{1.25, "linear", 0.05},
		{0, "linear", 0},
	}
	want := stylesOracleCall[[]string](t, script, input)
	inputs := []txcss.Transition{
		{Duration: 1, Easing: "linear"},
		{Duration: 0.5, Easing: "in_out_cubic"},
		{Duration: 2, Easing: "linear", Delay: 1},
		{Duration: 2.5, Easing: "ease_in_out", Delay: 0.25},
		{Duration: 1.25, Easing: "linear", Delay: 0.05},
		{Duration: 0, Easing: "linear", Delay: 0},
	}
	for index, transition := range inputs {
		if got := transition.String(); got != want[index] {
			t.Errorf("Transition%+v.String() = %q, Python = %q", transition, got, want[index])
		}
	}
}

// ---------------------------------------------------------------------------
// Defaults and setters
// ---------------------------------------------------------------------------

func TestStylesDefaults(t *testing.T) {
	if len(txcss.RuleNames) != 89 {
		t.Errorf("len(RuleNames) = %d, want 89", len(txcss.RuleNames))
	}
	green := txcolor.NewColor(0, 255, 0)
	emptyBackground := txcolor.NewColorAlpha(0, 0, 0, 0)
	expected := txcss.RulesMap{
		"display":                     "block",
		"visibility":                  "visible",
		"layout":                      nil,
		"auto_color":                  false,
		"color":                       txcolor.NewColor(255, 255, 255),
		"background":                  emptyBackground,
		"text_style":                  richstyle.NullStyle(),
		"background_tint":             emptyBackground,
		"opacity":                     1.0,
		"text_opacity":                1.0,
		"padding":                     txgeom.NullSpacing,
		"margin":                      txgeom.NullSpacing,
		"offset":                      txcssscalar.NullScalar,
		"position":                    "relative",
		"border_top":                  txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"border_right":                txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"border_bottom":               txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"border_left":                 txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"border_title_align":          "left",
		"border_subtitle_align":       "right",
		"outline_top":                 txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"outline_right":               txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"outline_bottom":              txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"outline_left":                txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		"keyline":                     txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeNone, Color: txcolor.Transparent},
		"box_sizing":                  "border-box",
		"width":                       nil,
		"height":                      nil,
		"min_width":                   nil,
		"min_height":                  nil,
		"max_width":                   nil,
		"max_height":                  nil,
		"dock":                        "none",
		"split":                       "none",
		"overflow_x":                  "hidden",
		"overflow_y":                  "hidden",
		"layers":                      []string{},
		"layer":                       "",
		"transitions":                 txcss.NewTransitions(),
		"tint":                        emptyBackground,
		"scrollbar_color":             txcolor.Color{R: 255, G: 0, B: 255, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: 13}},
		"scrollbar_color_hover":       txcolor.Color{R: 128, G: 128, B: 0, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: 3}},
		"scrollbar_color_active":      txcolor.Color{R: 255, G: 255, B: 0, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: 11}},
		"scrollbar_corner_color":      txcolor.NewColor(102, 102, 102),
		"scrollbar_background":        txcolor.NewColor(85, 85, 85),
		"scrollbar_background_hover":  txcolor.NewColor(68, 68, 68),
		"scrollbar_background_active": txcolor.NewColor(0, 0, 0),
		"scrollbar_gutter":            "auto",
		"scrollbar_size_vertical":     2,
		"scrollbar_size_horizontal":   1,
		"scrollbar_visibility":        "visible",
		"align_horizontal":            "left",
		"align_vertical":              "top",
		"content_align_horizontal":    "left",
		"content_align_vertical":      "top",
		"grid_size_rows":              0,
		"grid_size_columns":           1,
		"grid_gutter_horizontal":      0,
		"grid_gutter_vertical":        0,
		"grid_rows":                   nil,
		"grid_columns":                nil,
		"row_span":                    1,
		"column_span":                 1,
		"text_align":                  "start",
		"link_color":                  emptyBackground,
		"auto_link_color":             false,
		"link_background":             emptyBackground,
		"link_style":                  richstyle.NullStyle(),
		"link_color_hover":            emptyBackground,
		"auto_link_color_hover":       false,
		"link_background_hover":       emptyBackground,
		"link_style_hover":            richstyle.NullStyle(),
		"auto_border_title_color":     false,
		"border_title_color":          txcolor.NewColorAlpha(255, 255, 255, 0),
		"border_title_background":     emptyBackground,
		"border_title_style":          richstyle.NullStyle(),
		"auto_border_subtitle_color":  false,
		"border_subtitle_color":       txcolor.NewColorAlpha(255, 255, 255, 0),
		"border_subtitle_background":  emptyBackground,
		"border_subtitle_style":       richstyle.NullStyle(),
		"hatch":                       nil,
		"overlay":                     "none",
		"constrain_x":                 "none",
		"constrain_y":                 "none",
		"text_wrap":                   "wrap",
		"text_overflow":               "fold",
		"expand":                      "greedy",
		"line_pad":                    0,
		"pointer":                     "default",
	}
	if len(expected) != len(txcss.RuleNames) {
		t.Fatalf("expected table has %d entries, RuleNames has %d", len(expected), len(txcss.RuleNames))
	}
	renderRules := txcss.NewStyles().GetRenderRules()
	for _, name := range txcss.RuleNames {
		want, ok := expected[name]
		if !ok {
			t.Errorf("missing expected default for %q", name)
			continue
		}
		got := renderRules[name]
		if !txcss.StyleRuleValuesEqual(got, want) {
			t.Errorf("default %s = %#v (%T), want %#v (%T)", name, got, got, want, want)
		}
		if _, ok := txcss.StyleRuleProperties[name]; !ok {
			t.Errorf("missing descriptor for %q", name)
		}
	}
}

func TestStylesPropertySetters(t *testing.T) {
	red := txcolor.NewColor(255, 0, 0)
	green := txcolor.NewColor(0, 128, 0)
	blue := txcolor.NewColor(0, 0, 255)
	red50 := txcolor.Color{R: 255, G: 0, B: 0, A: 0.5}
	blue50 := txcolor.Color{R: 0, G: 0, B: 255, A: 0.5}

	scalarPtrCheck := func(get func(*txcss.StylesBase) *txcssscalar.Scalar) func(*txcss.StylesBase) any {
		return func(s *txcss.StylesBase) any {
			value := get(s)
			if value == nil {
				return nil
			}
			return *value
		}
	}

	tests := []struct {
		name   string
		value  any
		want   any
		getter func(*txcss.StylesBase) any
	}{
		{"display", "none", "none", func(s *txcss.StylesBase) any { return string(s.Display()) }},
		{"visibility", "hidden", "hidden", func(s *txcss.StylesBase) any { return string(s.Visibility()) }},
		{"auto_color", true, true, func(s *txcss.StylesBase) any { return s.AutoColor() }},
		{"color", "red", red, func(s *txcss.StylesBase) any { return s.Color() }},
		{"color", "blue 50%", blue50, func(s *txcss.StylesBase) any { return s.Color() }},
		{"background", "red 50%", red50, func(s *txcss.StylesBase) any { return s.Background() }},
		{"background_tint", "red", red, func(s *txcss.StylesBase) any { return s.BackgroundTint() }},
		{"text_style", "bold italic", richstyle.MustParseStyle("bold italic"), func(s *txcss.StylesBase) any { return s.TextStyle() }},
		{"opacity", "25%", 0.25, func(s *txcss.StylesBase) any { return s.Opacity() }},
		{"text_opacity", 0.75, 0.75, func(s *txcss.StylesBase) any { return s.TextOpacity() }},
		{"padding", []any{1, 2}, txgeom.Spacing{Top: 1, Right: 2, Bottom: 1, Left: 2}, func(s *txcss.StylesBase) any { return s.Padding() }},
		{"margin", 3, txgeom.Spacing{Top: 3, Right: 3, Bottom: 3, Left: 3}, func(s *txcss.StylesBase) any { return s.Margin() }},
		{"offset", []any{1, "2%"}, txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}}, func(s *txcss.StylesBase) any { return s.Offset() }},
		{"position", "absolute", "absolute", func(s *txcss.StylesBase) any { return string(s.Position()) }},
		{"border_top", txcss.BorderSpec{Edge: "heavy", Color: "red"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red}, func(s *txcss.StylesBase) any { return s.BorderTop() }},
		{"border_right", txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: green}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: green}, func(s *txcss.StylesBase) any { return s.BorderRight() }},
		{"border_bottom", txcss.BorderSpec{Edge: "none", Color: "blue"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: blue}, func(s *txcss.StylesBase) any { return s.BorderBottom() }},
		{"border_left", txcss.BorderSpec{Edge: "hidden", Color: "blue"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: blue}, func(s *txcss.StylesBase) any { return s.BorderLeft() }},
		{"border_title_align", "center", "center", func(s *txcss.StylesBase) any { return string(s.BorderTitleAlign()) }},
		{"border_subtitle_align", "left", "left", func(s *txcss.StylesBase) any { return string(s.BorderSubtitleAlign()) }},
		{"outline_top", txcss.BorderSpec{Edge: "double", Color: "green"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeDouble, Color: green}, func(s *txcss.StylesBase) any { return s.OutlineTop() }},
		{"outline_right", txcss.BorderSpec{Edge: "thick", Color: "red"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeThick, Color: red}, func(s *txcss.StylesBase) any { return s.OutlineRight() }},
		{"outline_bottom", txcss.BorderSpec{Edge: "dashed", Color: "blue"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeDashed, Color: blue}, func(s *txcss.StylesBase) any { return s.OutlineBottom() }},
		{"outline_left", txcss.BorderSpec{Edge: "solid", Color: "red"}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}, func(s *txcss.StylesBase) any { return s.OutlineLeft() }},
		{"keyline", txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeType("thin"), Color: red}, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeType("thin"), Color: red}, func(s *txcss.StylesBase) any { return s.Keyline() }},
		{"box_sizing", "content-box", "content-box", func(s *txcss.StylesBase) any { return string(s.BoxSizing()) }},
		{"width", "50%", txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}, scalarPtrCheck(func(s *txcss.StylesBase) *txcssscalar.Scalar { return s.Width() })},
		{"height", 10, txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, scalarPtrCheck(func(s *txcss.StylesBase) *txcssscalar.Scalar { return s.Height() })},
		{"min_width", 5, txcssscalar.Scalar{Value: 5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, scalarPtrCheck(func(s *txcss.StylesBase) *txcssscalar.Scalar { return s.MinWidth() })},
		{"min_height", "20%", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}, scalarPtrCheck(func(s *txcss.StylesBase) *txcssscalar.Scalar { return s.MinHeight() })},
		{"max_width", "1fr", txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, scalarPtrCheck(func(s *txcss.StylesBase) *txcssscalar.Scalar { return s.MaxWidth() })},
		{"max_height", txcssscalar.Scalar{Value: 30, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}, txcssscalar.Scalar{Value: 30, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}, scalarPtrCheck(func(s *txcss.StylesBase) *txcssscalar.Scalar { return s.MaxHeight() })},
		{"dock", "left", txcsstypes.DockEdgeLeft, func(s *txcss.StylesBase) any { return s.Dock() }},
		{"split", "bottom", txcsstypes.DockEdgeBottom, func(s *txcss.StylesBase) any { return s.Split() }},
		{"overflow_x", "scroll", "scroll", func(s *txcss.StylesBase) any { return string(s.OverflowX()) }},
		{"overflow_y", "auto", "auto", func(s *txcss.StylesBase) any { return string(s.OverflowY()) }},
		{"layers", "Main Header", []string{"main", "header"}, func(s *txcss.StylesBase) any { return s.Layers() }},
		{"layer", "foo", "foo", func(s *txcss.StylesBase) any { return s.Layer() }},
		{"tint", "dodgerblue 20%", txcolor.Color{R: 30, G: 144, B: 255, A: 0.2}, func(s *txcss.StylesBase) any { return s.Tint() }},
		{"scrollbar_color", "red", red, func(s *txcss.StylesBase) any { return s.ScrollbarColor() }},
		{"scrollbar_color_hover", "blue", blue, func(s *txcss.StylesBase) any { return s.ScrollbarColorHover() }},
		{"scrollbar_color_active", "green", green, func(s *txcss.StylesBase) any { return s.ScrollbarColorActive() }},
		{"scrollbar_corner_color", "red", red, func(s *txcss.StylesBase) any { return s.ScrollbarCornerColor() }},
		{"scrollbar_background", "blue", blue, func(s *txcss.StylesBase) any { return s.ScrollbarBackground() }},
		{"scrollbar_background_hover", "green", green, func(s *txcss.StylesBase) any { return s.ScrollbarBackgroundHover() }},
		{"scrollbar_background_active", "red", red, func(s *txcss.StylesBase) any { return s.ScrollbarBackgroundActive() }},
		{"scrollbar_gutter", "stable", "stable", func(s *txcss.StylesBase) any { return string(s.ScrollbarGutter()) }},
		{"scrollbar_size_vertical", 5, 5, func(s *txcss.StylesBase) any { return s.ScrollbarSizeVertical() }},
		{"scrollbar_size_horizontal", 4, 4, func(s *txcss.StylesBase) any { return s.ScrollbarSizeHorizontal() }},
		{"scrollbar_visibility", "hidden", "hidden", func(s *txcss.StylesBase) any { return string(s.ScrollbarVisibility()) }},
		{"align_horizontal", "center", "center", func(s *txcss.StylesBase) any { return string(s.AlignHorizontal()) }},
		{"align_vertical", "middle", "middle", func(s *txcss.StylesBase) any { return string(s.AlignVertical()) }},
		{"content_align_horizontal", "right", "right", func(s *txcss.StylesBase) any { return string(s.ContentAlignHorizontal()) }},
		{"content_align_vertical", "bottom", "bottom", func(s *txcss.StylesBase) any { return string(s.ContentAlignVertical()) }},
		{"grid_rows", "10% 20", []txcssscalar.Scalar{{Value: 10, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}, {Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight}}, func(s *txcss.StylesBase) any { return s.GridRows() }},
		{"grid_columns", "1fr 2 50%", []txcssscalar.Scalar{{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, {Value: 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, {Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}}, func(s *txcss.StylesBase) any { return s.GridColumns() }},
		{"grid_size_columns", 3, 3, func(s *txcss.StylesBase) any { return s.GridSizeColumns() }},
		{"grid_size_rows", 2, 2, func(s *txcss.StylesBase) any { return s.GridSizeRows() }},
		{"grid_gutter_horizontal", 1, 1, func(s *txcss.StylesBase) any { return s.GridGutterHorizontal() }},
		{"grid_gutter_vertical", 2, 2, func(s *txcss.StylesBase) any { return s.GridGutterVertical() }},
		{"row_span", 2, 2, func(s *txcss.StylesBase) any { return s.RowSpan() }},
		{"column_span", 3, 3, func(s *txcss.StylesBase) any { return s.ColumnSpan() }},
		{"text_align", "justify", "justify", func(s *txcss.StylesBase) any { return string(s.TextAlign()) }},
		{"link_color", "red", red, func(s *txcss.StylesBase) any { return s.LinkColor() }},
		{"auto_link_color", true, true, func(s *txcss.StylesBase) any { return s.AutoLinkColor() }},
		{"link_background", "blue", blue, func(s *txcss.StylesBase) any { return s.LinkBackground() }},
		{"link_style", "underline bold", richstyle.MustParseStyle("underline bold"), func(s *txcss.StylesBase) any { return s.LinkStyle() }},
		{"link_color_hover", "green", green, func(s *txcss.StylesBase) any { return s.LinkColorHover() }},
		{"auto_link_color_hover", true, true, func(s *txcss.StylesBase) any { return s.AutoLinkColorHover() }},
		{"link_background_hover", "red", red, func(s *txcss.StylesBase) any { return s.LinkBackgroundHover() }},
		{"link_style_hover", "italic", richstyle.MustParseStyle("italic"), func(s *txcss.StylesBase) any { return s.LinkStyleHover() }},
		{"auto_border_title_color", true, true, func(s *txcss.StylesBase) any { return s.AutoBorderTitleColor() }},
		{"border_title_color", "red", red, func(s *txcss.StylesBase) any { return s.BorderTitleColor() }},
		{"border_title_background", "blue", blue, func(s *txcss.StylesBase) any { return s.BorderTitleBackground() }},
		{"border_title_style", "bold", richstyle.MustParseStyle("bold"), func(s *txcss.StylesBase) any { return s.BorderTitleStyle() }},
		{"auto_border_subtitle_color", true, true, func(s *txcss.StylesBase) any { return s.AutoBorderSubtitleColor() }},
		{"border_subtitle_color", "green", green, func(s *txcss.StylesBase) any { return s.BorderSubtitleColor() }},
		{"border_subtitle_background", "red", red, func(s *txcss.StylesBase) any { return s.BorderSubtitleBackground() }},
		{"border_subtitle_style", "dim", richstyle.MustParseStyle("dim"), func(s *txcss.StylesBase) any { return s.BorderSubtitleStyle() }},
		{"hatch", txcss.HatchStyle{Character: "x", Color: blue}, txcss.HatchStyle{Character: "x", Color: blue}, func(s *txcss.StylesBase) any { return s.Hatch() }},
		{"overlay", "screen", "screen", func(s *txcss.StylesBase) any { return string(s.Overlay()) }},
		{"constrain_x", "inflect", "inflect", func(s *txcss.StylesBase) any { return string(s.ConstrainX()) }},
		{"constrain_y", "inside", "inside", func(s *txcss.StylesBase) any { return string(s.ConstrainY()) }},
		{"text_wrap", "nowrap", "nowrap", func(s *txcss.StylesBase) any { return string(s.TextWrap()) }},
		{"text_overflow", "ellipsis", "ellipsis", func(s *txcss.StylesBase) any { return string(s.TextOverflow()) }},
		{"expand", "optimal", "optimal", func(s *txcss.StylesBase) any { return string(s.Expand()) }},
		{"line_pad", 2, 2, func(s *txcss.StylesBase) any { return s.LinePad() }},
		{"pointer", "pointer", "pointer", func(s *txcss.StylesBase) any { return string(s.Pointer()) }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			styles := txcss.NewStyles()
			if err := styles.SetStyleProperty(testCase.name, testCase.value); err != nil {
				t.Fatalf("SetStyleProperty(%q, %#v): %v", testCase.name, testCase.value, err)
			}
			if !styles.HasRule(testCase.name) {
				t.Errorf("HasRule(%q) = false", testCase.name)
			}
			got := testCase.getter(styles)
			if !txcss.StyleRuleValuesEqual(got, testCase.want) {
				t.Errorf("getter after set %q = %#v (%T), want %#v (%T)", testCase.name, got, got, testCase.want, testCase.want)
			}
		})
	}
}

func TestStylesCompositeSetters(t *testing.T) {
	styles := txcss.NewStyles()
	if err := styles.SetAlign("center", "middle"); err != nil {
		t.Fatalf("SetAlign: %v", err)
	}
	if horizontal, vertical := styles.Align(); horizontal != txcsstypes.AlignHorizontalCenter || vertical != txcsstypes.AlignVerticalMiddle {
		t.Errorf("Align() = %v, %v", horizontal, vertical)
	}
	if err := styles.SetAlign("bogus", "middle"); err == nil {
		t.Errorf("SetAlign accepted invalid horizontal value")
	}
	if err := styles.SetContentAlign("right", "bottom"); err != nil {
		t.Fatalf("SetContentAlign: %v", err)
	}
	if horizontal, vertical := styles.ContentAlign(); horizontal != txcsstypes.AlignHorizontalRight || vertical != txcsstypes.AlignVerticalBottom {
		t.Errorf("ContentAlign() = %v, %v", horizontal, vertical)
	}
	// SetStyleProperty on composite names accepts a two-element sequence.
	if err := styles.SetStyleProperty("align", []string{"left", "top"}); err != nil {
		t.Fatalf("SetStyleProperty(align): %v", err)
	}
	if horizontal, vertical := styles.Align(); horizontal != txcsstypes.AlignHorizontalLeft || vertical != txcsstypes.AlignVerticalTop {
		t.Errorf("Align() after SetStyleProperty = %v, %v", horizontal, vertical)
	}
	if err := styles.SetStyleProperty("align", []string{"left"}); err == nil {
		t.Errorf("SetStyleProperty(align) accepted one value")
	}
	// Clearing align components.
	if err := styles.SetAlign(nil, nil); err != nil {
		t.Fatalf("SetAlign(nil, nil): %v", err)
	}
	if styles.HasRule("align_horizontal") || styles.HasRule("align_vertical") {
		t.Errorf("align rules not cleared: %v", styles.GetRules())
	}
	if err := styles.SetStyleProperty("unknown_property", 1); err == nil {
		t.Errorf("SetStyleProperty accepted unknown property")
	}
}

func TestStylesDimensionHelpers(t *testing.T) {
	styles := txcss.NewStyles()
	if styles.AutoDimensions() || styles.IsRelativeWidth() || styles.IsRelativeHeight() ||
		styles.IsAutoWidth() || styles.IsAutoHeight() || styles.IsDynamicHeight() {
		t.Errorf("dimension helpers should be false for unset styles")
	}
	if err := styles.SetWidth("auto"); err != nil {
		t.Fatal(err)
	}
	if !styles.AutoDimensions() || !styles.IsAutoWidth() || styles.IsAutoHeight() {
		t.Errorf("auto width helpers wrong")
	}
	if err := styles.SetWidth("50%"); err != nil {
		t.Fatal(err)
	}
	// Python normalizes percent scalars to the percent unit, so "50%" becomes
	// "50w" and is no longer considered a relative width.
	if got := styles.Width(); got == nil || *got != (txcssscalar.Scalar{Value: 50, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("width 50%% = %#v", got)
	}
	if styles.IsRelativeWidth() || styles.AutoDimensions() || styles.IsAutoWidth() {
		t.Errorf("percent width helpers wrong")
	}
	if err := styles.SetWidth("1fr"); err != nil {
		t.Fatal(err)
	}
	if !styles.IsRelativeWidth() || styles.AutoDimensions() || styles.IsAutoWidth() {
		t.Errorf("relative width helpers wrong")
	}
	if err := styles.SetHeight("1fr"); err != nil {
		t.Fatal(err)
	}
	if !styles.IsRelativeHeight() || !styles.IsDynamicHeight() {
		t.Errorf("relative height helpers wrong")
	}
	if err := styles.SetHeight(5); err != nil {
		t.Fatal(err)
	}
	if styles.IsRelativeHeight() || styles.IsDynamicHeight() {
		t.Errorf("fixed height reported dynamic")
	}
	if styles.IsDocked() || styles.IsSplit() {
		t.Errorf("default dock/split should not be set")
	}
	if err := styles.SetDock("top"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetSplit("left"); err != nil {
		t.Fatal(err)
	}
	if !styles.IsDocked() || !styles.IsSplit() {
		t.Errorf("dock/split not detected")
	}
}

// ---------------------------------------------------------------------------
// Validation errors
// ---------------------------------------------------------------------------

func TestStylesValidationErrors(t *testing.T) {
	tests := []struct {
		name     string
		property string
		value    any
		wantType string
		wantMsg  string
	}{
		{"display", "display", "bogus", "StyleValueError", "display must be one of 'block' or 'none' (received 'bogus')"},
		{"visibility non string", "visibility", 5, "StyleValueError", "visibility must be one of 'hidden' or 'visible' (received 5)"},
		{"overflow", "overflow_x", "bad", "StyleValueError", "overflow_x must be one of 'auto', 'hidden', or 'scroll' (received 'bad')"},
		{"border title align", "border_title_align", "middle", "StyleValueError", "border_title_align must be one of 'center', 'left', or 'right' (received 'middle')"},
		{"layer type", "layer", 5, "StyleTypeError", "layer must be a str"},
		{"scalar parse", "width", "zz", "StyleValueError", "unable to parse scalar from 'zz'"},
		{"scalar parse unit", "width", "10zz", "StyleValueError", "unable to parse scalar from '10zz'"},
		{"scalar auto", "min_width", "auto", "StyleValueError", "'auto' not allowed here"},
		{"scalar type", "width", []int{}, "StyleValueError", "expected float, int, Scalar, or None"},
		{"spacing count", "padding", []any{1, 2, 3}, "StyleValueError", "1, 2 or 4 integers required for spacing properties; 3 given"},
		{"opacity type", "opacity", "bad", "StyleValueError", "opacity must be a str (e.g. '10%') or a float (e.g. 0.1)"},
		{"opacity parse", "opacity", "bad%", "ScalarParseError", "'bad%' is not a valid scalar"},
		{"offset parse", "offset", []any{"1zz", 1}, "StyleValueError", "'1zz' is not a valid scalar"},
		{"color", "color", "bogus", "StyleValueError", "Invalid color value 'bogus'"},
		{"color percentage", "color", "red 10x%", "StyleValueError", "invalid percentage value '10x%'"},
		{"color type", "color", 5, "StyleValueError", "Invalid color value 5"},
		{"style flags word", "text_style", "bold bogus", "StyleValueError", "unknown word 'bogus' in style flags"},
		{"style flags empty word", "text_style", "bold  italic", "StyleValueError", "unknown word '' in style flags"},
		{"style flags none mix", "text_style", "none bold", "StyleValueError", "cannot mix 'none' with other style flags"},
		{"style flags syntax", "text_style", "not", "StyleSyntaxError", "expected style attribute after 'not', found ''"},
		{"hatch name", "hatch", []any{"xx", "red"}, "", "Expected a character or hatch value here; found 'xx'"},
		{"hatch color", "hatch", []any{"right", "bad"}, "ColorParseError", "failed to parse 'bad' as a color"},
		{"hatch cell len", "hatch", []any{"😀", "red"}, "", "Hatch character must have a cell length of 1"},
		{"border color", "border_top", []any{"heavy", "bad"}, "StyleValueError", "failed to parse 'bad' as a color"},
		{"border count", "border", []any{[]any{"a", "red"}, []any{"a", "red"}, []any{"a", "red"}}, "StyleValueError", "expected 1, 2, or 4 values"},
		{"grid scalar parse", "grid_columns", []any{"1zz"}, "ScalarParseError", "'1zz' is not a valid scalar"},
		{"keyline type", "keyline", 5, "", "cannot unpack"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			styles := txcss.NewStyles()
			err := styles.SetStyleProperty(testCase.property, testCase.value)
			if err == nil {
				t.Fatalf("expected error, got nil (rules: %v)", styles.GetRules())
			}
			if testCase.wantType != "" {
				switch testCase.wantType {
				case "StyleValueError":
					var target *txcsserrors.StyleValueError
					if !errors.As(err, &target) {
						t.Errorf("error type = %T (%v), want *StyleValueError", err, err)
					}
				case "StyleTypeError":
					var target *txcsserrors.StyleTypeError
					if !errors.As(err, &target) {
						t.Errorf("error type = %T (%v), want *StyleTypeError", err, err)
					}
				case "ScalarParseError":
					var target *txcssscalar.ScalarParseError
					if !errors.As(err, &target) {
						t.Errorf("error type = %T (%v), want *ScalarParseError", err, err)
					}
				case "ColorParseError":
					var target *txcolor.ColorParseError
					if !errors.As(err, &target) {
						t.Errorf("error type = %T (%v), want *ColorParseError", err, err)
					}
				case "StyleSyntaxError":
					var target *richstyle.StyleSyntaxError
					if !errors.As(err, &target) {
						t.Errorf("error type = %T (%v), want *style.StyleSyntaxError", err, err)
					}
				}
			}
			if testCase.wantMsg != "" && !strings.Contains(err.Error(), testCase.wantMsg) {
				t.Errorf("error %q does not contain %q", err.Error(), testCase.wantMsg)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Individual property behavior
// ---------------------------------------------------------------------------

func TestColorProperty(t *testing.T) {
	styles := txcss.NewStyles()
	// Empty color string parses as white (Python's default parsed color).
	if err := styles.SetColor("   "); err != nil {
		t.Fatal(err)
	}
	if got := styles.Color(); got != txcolor.NewColor(255, 255, 255) {
		t.Errorf("empty color = %#v", got)
	}
	if err := styles.SetColor("red 50%"); err != nil {
		t.Fatal(err)
	}
	if got := styles.Color(); got != (txcolor.Color{R: 255, G: 0, B: 0, A: 0.5}) {
		t.Errorf("red 50%% = %#v", got)
	}
	if err := styles.SetColor("red 100%"); err != nil {
		t.Fatal(err)
	}
	if got := styles.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("red 100%% = %#v", got)
	}
	// Multiple colors: the last one wins.
	if err := styles.SetColor("red blue"); err != nil {
		t.Fatal(err)
	}
	if got := styles.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("red blue = %#v", got)
	}
	// A Color value is stored directly.
	direct := txcolor.Color{R: 1, G: 2, B: 3, A: 1}
	if err := styles.SetColor(direct); err != nil {
		t.Fatal(err)
	}
	if got := styles.GetRule("color"); got != direct {
		t.Errorf("direct color rule = %#v", got)
	}
	// Clearing removes the rule.
	if err := styles.SetColor(nil); err != nil {
		t.Fatal(err)
	}
	if styles.HasRule("color") {
		t.Errorf("color rule not cleared")
	}
	if got := styles.Color(); got != txcolor.NewColor(255, 255, 255) {
		t.Errorf("cleared color = %#v", got)
	}
}

func TestScalarProperty(t *testing.T) {
	styles := txcss.NewStyles()
	cases := []struct {
		name  string
		value any
		want  txcssscalar.Scalar
	}{
		{"int", 5, txcssscalar.Scalar{Value: 5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{"float", 1.5, txcssscalar.Scalar{Value: 1.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{"bool", true, txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{"string cells", "20", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{"string percent", "25%", txcssscalar.Scalar{Value: 25, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}},
		{"scalar", txcssscalar.Scalar{Value: 100, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcssscalar.Scalar{Value: 100, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}},
		{"percent scalar normalized", txcssscalar.Scalar{Value: 10.6, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitPercent}, txcssscalar.Scalar{Value: 10.6, Unit: txcssscalar.UnitWidth, PercentUnit: txcssscalar.UnitWidth}},
		{"other unit scalar", txcssscalar.Scalar{Value: 10.4, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight}, txcssscalar.Scalar{Value: 10.4, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight}},
		{"auto", "auto", txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitAuto}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if err := styles.SetWidth(testCase.value); err != nil {
				t.Fatalf("SetWidth(%#v): %v", testCase.value, err)
			}
			width := styles.Width()
			if width == nil || *width != testCase.want {
				t.Errorf("Width() = %#v, want %#v", width, testCase.want)
			}
		})
	}
	// Height has UnitHeight as percent unit, and normalizes percent units.
	if err := styles.SetHeight("10%"); err != nil {
		t.Fatal(err)
	}
	if height := styles.Height(); height == nil || *height != (txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitHeight, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("Height() = %#v", height)
	}
	// Unit restrictions on a custom descriptor.
	limited := txcss.NewScalarProperty("custom", txcssscalar.UnitWidth, txcss.WithScalarUnits(txcssscalar.UnitWidth, txcssscalar.UnitCells))
	if err := limited.Set(styles, "10%"); err == nil || !strings.Contains(err.Error(), "'w'") {
		t.Errorf("limited percent error = %v", err)
	}
	if err := limited.Set(styles, "10w"); err != nil {
		t.Errorf("limited 10w error = %v", err)
	}
	if err := limited.Set(styles, "10fr"); err == nil || !strings.Contains(err.Error(), "custom units must be one of") {
		t.Errorf("limited fr error = %v", err)
	}
}

func TestScalarListProperty(t *testing.T) {
	styles := txcss.NewStyles()
	if values := styles.GridColumns(); values != nil {
		t.Errorf("unset GridColumns = %v, want nil", values)
	}
	if err := styles.SetGridColumns("1fr 2 50%"); err != nil {
		t.Fatal(err)
	}
	want := []txcssscalar.Scalar{{Value: 1, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}, {Value: 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, {Value: 50, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitWidth}}
	if got := styles.GridColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("GridColumns() = %#v, want %#v", got, want)
	}
	if err := styles.SetGridColumns([]any{1, 2.5, "3fr"}); err != nil {
		t.Fatal(err)
	}
	want = []txcssscalar.Scalar{{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, {Value: 2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, {Value: 3, Unit: txcssscalar.UnitFraction, PercentUnit: txcssscalar.UnitWidth}}
	if got := styles.GridColumns(); !reflect.DeepEqual(got, want) {
		t.Errorf("GridColumns() from slice = %#v, want %#v", got, want)
	}
	if err := styles.SetGridRows("10%"); err != nil {
		t.Fatal(err)
	}
	wantRows := []txcssscalar.Scalar{{Value: 10, Unit: txcssscalar.UnitPercent, PercentUnit: txcssscalar.UnitHeight}}
	if got := styles.GridRows(); !reflect.DeepEqual(got, wantRows) {
		t.Errorf("GridRows() = %#v, want %#v", got, wantRows)
	}
	// Empty string stores an empty list (not nil).
	if err := styles.SetGridRows(""); err != nil {
		t.Fatal(err)
	}
	if got := styles.GridRows(); got == nil || len(got) != 0 {
		t.Errorf("GridRows() after empty string = %#v", got)
	}
	if err := styles.SetGridRows(nil); err != nil {
		t.Fatal(err)
	}
	if got := styles.GridRows(); got != nil {
		t.Errorf("GridRows() after clear = %#v", got)
	}
}

func TestSpacingAndOffsetProperties(t *testing.T) {
	styles := txcss.NewStyles()
	for _, testCase := range []struct {
		value any
		want  txgeom.Spacing
	}{
		{2, txgeom.Spacing{Top: 2, Right: 2, Bottom: 2, Left: 2}},
		{[]int{1}, txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
		{[]int{1, 2}, txgeom.Spacing{Top: 1, Right: 2, Bottom: 1, Left: 2}},
		{[]any{1, 2, 3, 4}, txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}},
		{txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}, txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}},
	} {
		if err := styles.SetPadding(testCase.value); err != nil {
			t.Fatalf("SetPadding(%#v): %v", testCase.value, err)
		}
		if got := styles.Padding(); got != testCase.want {
			t.Errorf("Padding() = %v, want %v", got, testCase.want)
		}
	}
	if err := styles.SetPadding(nil); err != nil {
		t.Fatal(err)
	}
	if got := styles.Padding(); got != txgeom.NullSpacing {
		t.Errorf("cleared Padding() = %v", got)
	}

	// Offset forms.
	offsetCases := []struct {
		value any
		want  txcssscalar.ScalarOffset
	}{
		{txgeom.Offset{X: 1, Y: 2}, txcssscalar.ScalarOffset{
			X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
			Y: txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
		}},
		{[]any{"1vw", "2vh"}, txcssscalar.ScalarOffset{
			X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitViewWidth, PercentUnit: txcssscalar.UnitWidth},
			Y: txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitViewHeight, PercentUnit: txcssscalar.UnitHeight},
		}},
		{txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, Y: txcssscalar.Scalar{Value: 4, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight}}, txcssscalar.ScalarOffset{
			X: txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
			Y: txcssscalar.Scalar{Value: 4, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
		}},
	}
	for _, testCase := range offsetCases {
		if err := styles.SetOffset(testCase.value); err != nil {
			t.Fatalf("SetOffset(%#v): %v", testCase.value, err)
		}
		if got := styles.Offset(); got != testCase.want {
			t.Errorf("Offset() = %#v, want %#v", got, testCase.want)
		}
	}
	if err := styles.SetOffset(nil); err != nil {
		t.Fatal(err)
	}
	if got := styles.Offset(); got != txcssscalar.NullScalar {
		t.Errorf("cleared Offset() = %#v", got)
	}
}

func TestBorderProperties(t *testing.T) {
	styles := txcss.NewStyles()
	red := txcolor.NewColor(255, 0, 0)
	blue := txcolor.NewColor(0, 0, 255)
	green := txcolor.NewColor(0, 128, 0)

	// Empty border is false and has no spacing.
	if styles.Border().Bool() || styles.Border().Spacing() != txgeom.NullSpacing {
		t.Errorf("empty border = %#v", styles.Border())
	}
	if got := styles.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: txcolor.NewColor(0, 255, 0)}) {
		t.Errorf("default BorderTop = %#v", got)
	}

	if err := styles.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red}); err != nil {
		t.Fatal(err)
	}
	wantEdges := txcss.Edges{
		Top:    txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red},
		Right:  txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red},
		Bottom: txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red},
		Left:   txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red},
	}
	if got := styles.Border(); got != wantEdges {
		t.Errorf("Border() = %#v, want %#v", got, wantEdges)
	}
	if !styles.Border().Bool() || styles.Border().Spacing() != txgeom.SpacingAll(1) {
		t.Errorf("border spacing wrong: %v", styles.Border().Spacing())
	}
	if got := styles.Gutter(); got != txgeom.SpacingAll(1) {
		t.Errorf("Gutter() = %v", got)
	}

	// Two values: first top/bottom, second right/left.
	if err := styles.SetBorder([]txcss.BorderSpec{
		{Edge: "round", Color: "red"},
		{Edge: "heavy", Color: "blue"},
	}); err != nil {
		t.Fatal(err)
	}
	wantEdges = txcss.Edges{
		Top:    txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: red},
		Right:  txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: blue},
		Bottom: txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: red},
		Left:   txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: blue},
	}
	if got := styles.Border(); got != wantEdges {
		t.Errorf("2-value Border() = %#v, want %#v", got, wantEdges)
	}

	// Sequence of JSON-like pairs with four values.
	if err := styles.SetBorder([]any{
		[]any{"round", "red"},
		[]any{"heavy", "blue"},
		[]any{"none", "green"},
		[]any{"double", "white"},
	}); err != nil {
		t.Fatal(err)
	}
	wantEdges = txcss.Edges{
		Top:    txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: red},
		Right:  txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: blue},
		Bottom: txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: green},
		Left:   txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeDouble, Color: txcolor.NewColor(255, 255, 255)},
	}
	if got := styles.Border(); got != wantEdges {
		t.Errorf("4-value Border() = %#v, want %#v", got, wantEdges)
	}
	if got := styles.Border().Spacing(); got != (txgeom.Spacing{Top: 1, Right: 1, Bottom: 0, Left: 1}) {
		t.Errorf("4-value spacing = %v", got)
	}

	// "none" clears edge types but keeps colors.
	if err := styles.SetBorder("none"); err != nil {
		t.Fatal(err)
	}
	if styles.Border().Bool() || styles.Border().Spacing() != txgeom.NullSpacing {
		t.Errorf("border after none = %#v", styles.Border())
	}
	if got := styles.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: red}) {
		t.Errorf("border top after none = %#v", got)
	}

	// Clearing removes the rules entirely.
	if err := styles.SetBorder(nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"border_top", "border_right", "border_bottom", "border_left"} {
		if styles.HasRule(name) {
			t.Errorf("%s not cleared", name)
		}
	}

	// Setting border "none" on an unset border mirrors Python's TypeError.
	fresh := txcss.NewStyles()
	if err := fresh.SetBorder("none"); err == nil {
		t.Errorf("expected error setting border none on unset styles")
	}

	// Single edge property.
	if err := fresh.SetBorderTop(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red}); err != nil {
		t.Fatal(err)
	}
	if got := fresh.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red}) {
		t.Errorf("BorderTop() = %#v", got)
	}
	if err := fresh.SetBorderTop("none"); err != nil {
		t.Fatalf("SetBorderTop(none): %v", err)
	}
	if got := fresh.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: red}) {
		t.Errorf("BorderTop() after none = %#v", got)
	}
	if err := fresh.SetBorderTop(nil); err != nil {
		t.Fatal(err)
	}
	if fresh.HasRule("border_top") {
		t.Errorf("border_top not cleared")
	}

	// Outline has its own rules.
	if err := fresh.SetOutline(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: blue}); err != nil {
		t.Fatal(err)
	}
	if got := fresh.Outline(); got.Top != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: blue}) {
		t.Errorf("Outline() = %#v", got)
	}
	// A string other than "none" is rejected.
	if err := fresh.SetBorder("ascii"); err == nil {
		t.Errorf("SetBorder(ascii) should fail")
	}
}

func TestStyleFlagsProperty(t *testing.T) {
	styles := txcss.NewStyles()
	if got := styles.TextStyle(); !got.IsNull() {
		t.Errorf("default TextStyle = %#v", got)
	}
	if err := styles.SetTextStyle("not bold"); err != nil {
		t.Fatal(err)
	}
	want := richstyle.MustParseStyle("not bold")
	if got := styles.TextStyle(); !got.Equal(want) {
		t.Errorf("TextStyle() = %v, want %v", got, want)
	}
	if err := styles.SetTextStyle("none"); err != nil {
		t.Fatal(err)
	}
	if got := styles.TextStyle(); !got.IsNull() {
		t.Errorf("TextStyle(none) = %v", got)
	}
	direct := richstyle.MustParseStyle("underline")
	if err := styles.SetTextStyle(direct); err != nil {
		t.Fatal(err)
	}
	if got := styles.TextStyle(); !got.Equal(direct) {
		t.Errorf("TextStyle(direct) = %v", got)
	}
	if err := styles.SetTextStyle(nil); err != nil {
		t.Fatal(err)
	}
	if styles.HasRule("text_style") {
		t.Errorf("text_style not cleared")
	}
	if got := styles.TextStyle(); !got.IsNull() {
		t.Errorf("cleared TextStyle = %v", got)
	}
}

func TestNameLayersAndHatch(t *testing.T) {
	styles := txcss.NewStyles()
	if got := styles.Layer(); got != "" {
		t.Errorf("default Layer = %q", got)
	}
	if err := styles.SetLayer("base"); err != nil {
		t.Fatal(err)
	}
	if got := styles.Layer(); got != "base" {
		t.Errorf("Layer() = %q", got)
	}
	if err := styles.SetLayer(nil); err != nil {
		t.Fatal(err)
	}
	if got := styles.Layer(); got != "" {
		t.Errorf("cleared Layer = %q", got)
	}

	if got := styles.Layers(); got == nil || len(got) != 0 {
		t.Errorf("default Layers = %#v", got)
	}
	for _, testCase := range []struct {
		value any
		want  []string
	}{
		{"", []string{""}},
		{" ", []string{"", ""}},
		{" A  B ", []string{"", "a", "", "b", ""}},
		{"Main Header", []string{"main", "header"}},
		{[]string{"A", "B"}, []string{"A", "B"}},
		{5, nil}, // unsupported types are ignored, as in Python
	} {
		local := txcss.NewStyles()
		if err := local.SetLayers(testCase.value); err != nil {
			t.Fatalf("SetLayers(%#v): %v", testCase.value, err)
		}
		if testCase.want == nil {
			if local.HasRule("layers") {
				t.Errorf("SetLayers(%#v) should be ignored, rules=%v", testCase.value, local.GetRules())
			}
			continue
		}
		if got := local.Layers(); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("SetLayers(%#v) -> %#v, want %#v", testCase.value, got, testCase.want)
		}
	}

	if got := styles.Hatch(); got != nil {
		t.Errorf("default Hatch = %#v", got)
	}
	if err := styles.SetHatch([]any{"right", "red"}); err != nil {
		t.Fatal(err)
	}
	wantHatch := txcss.HatchStyle{Character: "╱", Color: txcolor.NewColor(255, 0, 0)}
	if got := styles.GetRule("hatch"); got != wantHatch {
		t.Errorf("hatch rule = %#v, want %#v", got, wantHatch)
	}
	if err := styles.SetHatch("none"); err != nil {
		t.Fatal(err)
	}
	if got := styles.GetRule("hatch"); got != "none" {
		t.Errorf("hatch none rule = %#v", got)
	}
	if err := styles.SetHatch(nil); err != nil {
		t.Fatal(err)
	}
	if styles.HasRule("hatch") {
		t.Errorf("hatch not cleared")
	}
}

func TestTransitionsProperty(t *testing.T) {
	styles := txcss.NewStyles()
	transitions := txcss.NewTransitions()
	transitions.Set("offset", txcss.NewTransition(1, "linear", 0))
	transitions.Set("background", txcss.NewTransition(2, "in_out_cubic", 0.5))
	if err := styles.SetTransitions(transitions); err != nil {
		t.Fatal(err)
	}
	// TransitionsProperty copies the mapping.
	transitions.Set("color", txcss.NewTransition(3, "linear", 0))
	got := styles.Transitions()
	if got.Len() != 2 {
		t.Errorf("Transitions() copied mapping has %d entries, want 2", got.Len())
	}
	if value, ok := styles.GetTransition("offset"); !ok || !value.Equal(txcss.NewTransition(1, "linear", 0)) {
		t.Errorf("GetTransition(offset) = %+v, %v", value, ok)
	}
	if _, ok := styles.GetTransition("background"); !ok {
		t.Errorf("GetTransition(background) missing")
	}
	// Non-animatable rules never return a transition.
	if _, ok := styles.GetTransition("border_top"); ok {
		t.Errorf("GetTransition returned transition for non-animatable rule")
	}
	if err := styles.SetTransitions(nil); err != nil {
		t.Fatal(err)
	}
	if styles.HasRule("transitions") {
		t.Errorf("transitions not cleared")
	}
	if got := styles.Transitions(); got.Len() != 0 {
		t.Errorf("cleared Transitions = %+v", got)
	}
	// Plain Go maps are accepted too.
	if err := styles.SetTransitions(map[string]txcss.Transition{"offset": txcss.NewTransition(1, "linear", 0)}); err != nil {
		t.Fatal(err)
	}
	if got := styles.Transitions().Len(); got != 1 {
		t.Errorf("transitions from map len = %d", got)
	}
}

func TestFractionalPropertyBehavior(t *testing.T) {
	cases := []struct {
		value any
		want  float64
	}{
		{0.2, 0.2},
		{-0.4, 0.0},
		{5.8, 1.0},
		{"25%", 0.25},
		{"-10%", 0.0},
		{"120%", 1.0},
		{0, 0.0},
		{true, 1.0},
	}
	for _, testCase := range cases {
		styles := txcss.NewStyles()
		if err := styles.SetTextOpacity(testCase.value); err != nil {
			t.Fatalf("SetTextOpacity(%#v): %v", testCase.value, err)
		}
		if got := styles.TextOpacity(); got != testCase.want {
			t.Errorf("SetTextOpacity(%#v) -> %v, want %v", testCase.value, got, testCase.want)
		}
	}
	styles := txcss.NewStyles()
	if err := styles.SetOpacity(nil); err != nil {
		t.Fatal(err)
	}
	if got := styles.Opacity(); got != 1.0 {
		t.Errorf("cleared Opacity() = %v", got)
	}
}

func TestLayoutProperty(t *testing.T) {
	styles := txcss.NewStyles()
	if got := styles.Layout(); got != nil {
		t.Errorf("default Layout = %#v", got)
	}
	if err := styles.SetLayout("grid"); err != nil {
		t.Fatal(err)
	}
	layout := styles.Layout()
	if txcss.StyleLayoutName(layout) != "grid" {
		t.Errorf("Layout name = %q, want grid", txcss.StyleLayoutName(layout))
	}
	if !strings.Contains(fmt.Sprintf("%v", layout), "grid") {
		t.Errorf("layout string = %v", layout)
	}
	if err := styles.SetLayout("bogus"); err == nil {
		t.Errorf("SetLayout(bogus) should fail")
	} else if !strings.Contains(err.Error(), "no layout called 'bogus', valid layouts") {
		t.Errorf("layout error = %q", err.Error())
	}
	// Setting the same layout name is a no-op (keeps the same layout object).
	before := styles.Updates
	if err := styles.SetLayout("grid"); err != nil {
		t.Fatal(err)
	}
	if styles.Updates != before {
		t.Errorf("setting same layout changed updates")
	}
	// A layout object is accepted.
	if err := styles.SetLayout(txcss.NamedLayout{Name: "vertical"}); err != nil {
		t.Fatal(err)
	}
	if txcss.StyleLayoutName(styles.Layout()) != "vertical" {
		t.Errorf("layout name after object = %q", txcss.StyleLayoutName(styles.Layout()))
	}
	// Custom layout factories can be registered.
	txcss.RegisterLayoutFactory("custom", func() any { return txcss.NamedLayout{Name: "custom"} })
	defer txcss.RegisterLayoutFactory("custom", nil)
	if err := styles.SetLayout("custom"); err != nil {
		t.Fatal(err)
	}
	if txcss.StyleLayoutName(styles.Layout()) != "custom" {
		t.Errorf("custom layout name = %q", txcss.StyleLayoutName(styles.Layout()))
	}
	if err := styles.SetLayout(nil); err != nil {
		t.Fatal(err)
	}
	if styles.HasRule("layout") {
		t.Errorf("layout not cleared")
	}
}

// ---------------------------------------------------------------------------
// Rule store behavior
// ---------------------------------------------------------------------------

func TestStylesRuleStore(t *testing.T) {
	styles := txcss.NewStyles()
	if styles.HasRule("color") {
		t.Fatalf("fresh styles has color rule")
	}
	if styles.GetRules() == nil || len(styles.GetRules()) != 0 {
		t.Errorf("GetRules() = %v", styles.GetRules())
	}
	if styles.SetRule("color", "red") != true {
		t.Errorf("first SetRule not changed")
	}
	if styles.SetRule("color", "red") != false {
		t.Errorf("same SetRule reported changed")
	}
	if styles.SetRule("color", "blue") != true {
		t.Errorf("different SetRule not changed")
	}
	// GetRules returns a copy.
	rules := styles.GetRules()
	rules["color"] = "green"
	if styles.GetRule("color") != "blue" {
		t.Errorf("mutating GetRules() affected styles: %v", styles.GetRule("color"))
	}
	if got := styles.GetRule("missing", 42); got != 42 {
		t.Errorf("GetRule missing = %v", got)
	}
	if got := styles.GetRule("missing"); got != nil {
		t.Errorf("GetRule missing default = %v", got)
	}
	if styles.ClearRule("missing") {
		t.Errorf("ClearRule on absent rule returned true")
	}
	if !styles.ClearRule("color") {
		t.Errorf("ClearRule on present rule returned false")
	}
	if styles.HasRule("color") || styles.ClearRule("color") {
		t.Errorf("ClearRule twice returned true")
	}
	if styles.SetRule("color", nil) {
		t.Errorf("SetRule(nil) on absent rule returned true")
	}
	if !styles.SetRule("color", "red") || !styles.SetRule("color", nil) {
		t.Errorf("SetRule(nil) on present rule not changed")
	}

	// set_rule(..., None) on an absent rule is a no-op in Python.
	if styles.SetRule("display", nil) || styles.HasRule("display") {
		t.Errorf("SetRule(nil) on absent rule changed styles")
	}
	// A rule explicitly stored as nil (only possible via the raw rules map in
	// Go) still counts as present; GetRule returns nil and ClearRule removes it
	// while reporting false (Python's pop is None check).
	nilValued := &txcss.Styles{Rules: txcss.RulesMap{"display": nil}}
	if !nilValued.HasRule("display") {
		t.Errorf("nil-valued rule not present")
	}
	if got := nilValued.GetRule("display", "fallback"); got != nil {
		t.Errorf("GetRule for nil-valued rule = %v, want nil", got)
	}
	if nilValued.ClearRule("display") {
		t.Errorf("ClearRule on nil-valued rule returned true (Python pop is None)")
	}
	if nilValued.HasRule("display") {
		t.Errorf("nil-valued rule not removed")
	}

	// Updates counter matches Python semantics.
	counted := txcss.NewStyles()
	if counted.Updates != 0 {
		t.Errorf("initial Updates = %d", counted.Updates)
	}
	counted.SetRule("color", "red")
	counted.SetRule("color", "red")
	counted.SetRule("color", "blue")
	counted.SetRule("color", nil)
	counted.SetRule("color", nil)
	counted.ClearRule("display")
	if counted.Updates != 3 {
		t.Errorf("Updates = %d, want 3", counted.Updates)
	}
	counted.Reset()
	if counted.Updates != 4 || len(counted.GetRules()) != 0 {
		t.Errorf("after Reset Updates=%d rules=%v", counted.Updates, counted.GetRules())
	}
}

func TestStylesCopyMergeEqual(t *testing.T) {
	original := txcss.NewStyles(txcss.WithStylesNode("node"))
	if err := original.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	original.Important["color"] = struct{}{}

	copied := original.Copy()
	if copied == original {
		t.Fatalf("Copy returned same pointer")
	}
	if copied.Node != "node" {
		t.Errorf("Copy Node = %v", copied.Node)
	}
	if copied.Updates != 0 {
		t.Errorf("Copy Updates = %d", copied.Updates)
	}
	if !copied.Equal(original) {
		t.Errorf("Copy not equal to original")
	}
	// Rules are copied; Important is shared as in Python.
	if err := copied.SetColor("blue"); err != nil {
		t.Fatal(err)
	}
	if got := original.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("modifying copy changed original: %v", got)
	}
	copied.Important["display"] = struct{}{}
	if _, ok := original.Important["display"]; !ok {
		t.Errorf("Important set is not shared")
	}

	other := txcss.NewStyles()
	if err := other.SetDisplay("none"); err != nil {
		t.Fatal(err)
	}
	if err := other.SetTextStyle("bold"); err != nil {
		t.Fatal(err)
	}
	original.Merge(other)
	if got := original.Display(); got != txcsstypes.DisplayNone {
		t.Errorf("merged Display() = %v", got)
	}
	if got := original.TextStyle(); !got.Equal(richstyle.MustParseStyle("bold")) {
		t.Errorf("merged TextStyle() = %v", got)
	}
	original.MergeRules(txcss.RulesMap{"layer": "foo"})
	if got := original.Layer(); got != "foo" {
		t.Errorf("MergeRules layer = %q", got)
	}
	// Merge accepts RenderStyles as well.
	base := txcss.NewStyles()
	if err := base.SetColor("green"); err != nil {
		t.Fatal(err)
	}
	render := txcss.NewRenderStyles(nil, base, txcss.NewStyles())
	target := txcss.NewStyles()
	target.Merge(render)
	if got := target.Color(); got != txcolor.NewColor(0, 128, 0) {
		t.Errorf("Merge(RenderStyles) color = %v", got)
	}

	// Equal across RenderStyles.
	if !base.Equal(render) {
		t.Errorf("Styles.Equal(RenderStyles) = false")
	}
	if base.Equal("not styles") {
		t.Errorf("Equal(non styles) = true")
	}
}

func TestStylesExtractRules(t *testing.T) {
	styles := txcss.NewStyles()
	styles.SetRule("color", "red")
	styles.SetRule("display", "none")
	styles.Important["color"] = struct{}{}
	rules := styles.ExtractRules(txcsstypes.Specificity3{1, 2, 3}, false, 7)
	if len(rules) != 2 {
		t.Fatalf("ExtractRules returned %d rules", len(rules))
	}
	// Sorted by name: color, display.
	if rules[0].Name != "color" {
		t.Fatalf("first rule = %q", rules[0].Name)
	}
	wantColorSpec := txcsstypes.Specificity6{1, 1, 1, 2, 3, 7}
	if rules[0].Specificity != wantColorSpec || rules[0].Value != "red" {
		t.Errorf("color extracted = %+v", rules[0])
	}
	wantDisplaySpec := txcsstypes.Specificity6{1, 0, 1, 2, 3, 7}
	if rules[1].Name != "display" || rules[1].Specificity != wantDisplaySpec {
		t.Errorf("display extracted = %+v", rules[1])
	}
	defaultRules := styles.ExtractRules(txcsstypes.Specificity3{0, 0, 1}, true, 0)
	if defaultRules[0].Specificity[0] != 0 || defaultRules[1].Specificity[0] != 0 {
		t.Errorf("isDefaultRules did not clear first specificity component: %v", defaultRules)
	}
}

func TestStylesExtractRulesOrder(t *testing.T) {
	styles := txcss.NewStyles()
	styles.SetRule("display", "none")
	styles.SetRule("color", "red")
	styles.SetRule("layer", "main")
	names := func(extracted []txcss.ExtractedRule) []string {
		result := make([]string, len(extracted))
		for index, rule := range extracted {
			result[index] = rule.Name
		}
		return result
	}
	if got := names(styles.ExtractRules(txcsstypes.Specificity3{}, false, 0)); !reflect.DeepEqual(got, []string{"display", "color", "layer"}) {
		t.Errorf("initial extraction order = %v", got)
	}
	// Updating an existing rule keeps its position; clearing and re-adding
	// moves it to the end, like a Python dict.
	styles.SetRule("display", "block")
	if got := names(styles.ExtractRules(txcsstypes.Specificity3{}, false, 0)); !reflect.DeepEqual(got, []string{"display", "color", "layer"}) {
		t.Errorf("after update order = %v", got)
	}
	styles.ClearRule("color")
	styles.SetRule("color", "blue")
	if got := names(styles.ExtractRules(txcsstypes.Specificity3{}, false, 0)); !reflect.DeepEqual(got, []string{"display", "layer", "color"}) {
		t.Errorf("after re-add order = %v", got)
	}
	other := txcss.NewStyles()
	other.SetRule("layer", "other")
	other.SetRule("width", "10")
	styles.Merge(other)
	if got := names(styles.ExtractRules(txcsstypes.Specificity3{}, false, 0)); !reflect.DeepEqual(got, []string{"display", "layer", "color", "width"}) {
		t.Errorf("after merge order = %v", got)
	}
	// Rules set directly on the map are reconciled in sorted order.
	direct := &txcss.Styles{Rules: txcss.RulesMap{"z": 1, "a": 2}}
	if got := names(direct.ExtractRules(txcsstypes.Specificity3{}, false, 0)); !reflect.DeepEqual(got, []string{"a", "z"}) {
		t.Errorf("direct rules order = %v", got)
	}
	// RenderStyles combines base and inline order, with inline new keys last.
	base := txcss.NewStyles()
	base.SetRule("color", "red")
	base.SetRule("display", "none")
	inline := txcss.NewStyles()
	inline.SetRule("color", "blue")
	inline.SetRule("layer", "foo")
	render := txcss.NewRenderStyles(nil, base, inline)
	if got := names(render.ExtractRules(txcsstypes.Specificity3{}, false, 0)); !reflect.DeepEqual(got, []string{"color", "display", "layer"}) {
		t.Errorf("render extraction order = %v", got)
	}
}

func TestStylesCollectionAccessors(t *testing.T) {
	styles := txcss.NewStyles()
	if styles.Len() != len(txcss.RuleNames) {
		t.Errorf("Len() = %d", styles.Len())
	}
	if !styles.Contains("color") || styles.Contains("border") || styles.Contains("bogus") {
		t.Errorf("Contains() mismatch")
	}
	keys := styles.Keys()
	if !reflect.DeepEqual(keys, txcss.RuleNames) {
		t.Errorf("Keys() mismatch")
	}
	keys[0] = "changed"
	if txcss.RuleNames[0] == "changed" {
		t.Errorf("Keys() did not copy RuleNames")
	}
	if got := styles.Get("color"); got != txcolor.NewColor(255, 255, 255) {
		t.Errorf("Get(color) = %#v", got)
	}
	if got := styles.Get("bogus", "fallback"); got != "fallback" {
		t.Errorf("Get(bogus) = %#v", got)
	}
	if got := styles.Get("border"); got != nil {
		t.Errorf("Get(border) should be nil (not a rule name)")
	}
	if _, err := styles.GetItem("bogus"); err == nil {
		t.Errorf("GetItem(bogus) should fail")
	}
	item, err := styles.GetItem("display")
	if err != nil || item != "block" {
		t.Errorf("GetItem(display) = %#v, %v", item, err)
	}
	values := styles.Values()
	if len(values) != len(txcss.RuleNames) {
		t.Errorf("Values len = %d", len(values))
	}
	items := styles.Items()
	if len(items) != len(txcss.RuleNames) || items[0].Name != "display" || items[0].Value != "block" {
		t.Errorf("Items[0] = %+v", items[0])
	}
	if !styles.IsAnimatable("color") || styles.IsAnimatable("border_top") {
		t.Errorf("IsAnimatable mismatch")
	}
	if !txcss.IsAnimatable("opacity") || txcss.IsAnimatable("display") {
		t.Errorf("package IsAnimatable mismatch")
	}
}

// ---------------------------------------------------------------------------
// CSS generation
// ---------------------------------------------------------------------------

func TestStylesCSSLines(t *testing.T) {
	styles := txcss.NewStyles()
	if lines := styles.CSSLines(); len(lines) != 0 {
		t.Errorf("empty CSSLines = %v", lines)
	}
	if got := styles.CSS(); got != "" {
		t.Errorf("empty CSS = %q", got)
	}

	if err := styles.SetOpacity("50%"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetTextOpacity(0.2); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetBackground("green"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetTint("dodgerblue 20%"); err != nil {
		t.Fatal(err)
	}
	want := "background: #008000;\n" +
		"color: #FF0000;\n" +
		"opacity: 0.5;\n" +
		"text-opacity: 0.2;\n" +
		"tint: rgba(30,144,255,0.2);"
	if got := styles.CSS(); got != want {
		t.Errorf("CSS =\n%s\nwant:\n%s", got, want)
	}
	if lines := styles.CSSLines(); len(lines) != 5 {
		t.Errorf("CSSLines len = %d", len(lines))
	}

	// !important markers.
	important := txcss.NewStyles()
	important.SetRule("color", "red")
	important.SetRule("display", "none")
	important.Important["color"] = struct{}{}
	if got := important.CSS(); got != "color: #FF0000 !important;\ndisplay: none;" {
		t.Errorf("important CSS = %q", got)
	}

	// Border all-equal yields a single border: line.
	border := txcss.NewStyles()
	if err := border.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	if got := border.CSS(); got != "border: round #FF0000;" {
		t.Errorf("border CSS = %q", got)
	}
	// Empty edge type preserves the double space.
	if err := border.SetBorder("none"); err != nil {
		t.Fatal(err)
	}
	if got := border.CSS(); got != "border:  #FF0000;" {
		t.Errorf("border none CSS = %q", got)
	}

	// Single edge.
	single := txcss.NewStyles()
	if err := single.SetBorderTop(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	if got := single.CSS(); got != "border-top: round #FF0000;" {
		t.Errorf("single border CSS = %q", got)
	}

	// Keyline with type "none" is omitted.
	keyline := txcss.NewStyles()
	if err := keyline.SetKeyline(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeNone, Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	if got := keyline.CSS(); got != "" {
		t.Errorf("keyline none CSS = %q", got)
	}
	if err := keyline.SetKeyline(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeType("thin"), Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	if got := keyline.CSS(); got != "keyline: thin, rgb(255,0,0);" {
		t.Errorf("keyline CSS = %q", got)
	}

	// Hatch.
	hatch := txcss.NewStyles()
	if err := hatch.SetHatch([]any{"right", "red"}); err != nil {
		t.Fatal(err)
	}
	if got := hatch.CSS(); got != "hatch: \"╱\" rgb(255,0,0);" {
		t.Errorf("hatch CSS = %q", got)
	}

	// Border subtitle style is not rendered due to upstream's typo.
	subtitle := txcss.NewStyles()
	if err := subtitle.SetBorderSubtitleStyle("bold"); err != nil {
		t.Fatal(err)
	}
	if got := subtitle.CSS(); got != "" {
		t.Errorf("border subtitle style CSS = %q, want empty", got)
	}

	// Constrain single and pair forms.
	constrain := txcss.NewStyles()
	if err := constrain.SetConstrainX("inflect"); err != nil {
		t.Fatal(err)
	}
	if err := constrain.SetConstrainY("inflect"); err != nil {
		t.Fatal(err)
	}
	if got := constrain.CSS(); got != "constrain: inflect;" {
		t.Errorf("constrain equal CSS = %q", got)
	}
	if err := constrain.SetConstrainY("inside"); err != nil {
		t.Fatal(err)
	}
	if got := constrain.CSS(); got != "constrain: inflect inside;" {
		t.Errorf("constrain pair CSS = %q", got)
	}
	if err := constrain.SetConstrainX(nil); err != nil {
		t.Fatal(err)
	}
	if got := constrain.CSS(); got != "constrain-y: inside;" {
		t.Errorf("constrain y CSS = %q", got)
	}

	// scrollbar-size combined form when the internal "scrollbar_size" rule is set.
	sizes := txcss.NewStyles()
	sizes.SetRule("scrollbar_size", true)
	if got := sizes.CSS(); got != "scrollbar-size: 1 2;" {
		t.Errorf("scrollbar-size CSS = %q", got)
	}

	// Layout, transitions and alignment.
	combined := txcss.NewStyles()
	if err := combined.SetLayout("grid"); err != nil {
		t.Fatal(err)
	}
	transitions := txcss.NewTransitions()
	transitions.Set("offset", txcss.NewTransition(1, "linear", 0))
	transitions.Set("background", txcss.NewTransition(2.5, "in_out_cubic", 0.5))
	if err := combined.SetTransitions(transitions); err != nil {
		t.Fatal(err)
	}
	if err := combined.SetAlign("center", "middle"); err != nil {
		t.Fatal(err)
	}
	if err := combined.SetContentAlignHorizontal("right"); err != nil {
		t.Fatal(err)
	}
	want = "align: center middle;\n" +
		"content-align-horizontal: right;\n" +
		"layout: grid;\n" +
		"transition: offset 1.0s, background 2.5s in_out_cubic 0.5;"
	if got := combined.CSS(); got != want {
		t.Errorf("combined CSS =\n%s\nwant:\n%s", got, want)
	}
}

func TestStylesCSSLinesOracle(t *testing.T) {
	const script = `
import json, sys
from textual.color import Color
from textual.css.styles import Styles

data = json.load(sys.stdin)

def convert(value):
    if isinstance(value, list):
        if len(value) == 2 and all(isinstance(item, str) for item in value):
            return tuple(value)
        return [convert(item) for item in value]
    return value

results = []
for case in data["cases"]:
    styles = Styles()
    for op in (case.get("ops") or []):
        kind = op[0]
        if kind == "set":
            value = convert(op[2])
            if op[1] == "keyline":
                value = (value[0], Color.parse(value[1]))
            setattr(styles, op[1], value)
        elif kind == "clear":
            setattr(styles, op[1], None)
        elif kind == "important":
            styles.important.add(op[1])
    css = styles.css
    results.append({
        "name": case["name"],
        "css": css,
        "lines": css.splitlines() if css else [],
        "keys": sorted(styles.get_rules().keys()),
    })
print(json.dumps(results))
`
	type stylesOracleOp []any
	type stylesOracleCase struct {
		Name string           `json:"name"`
		Ops  []stylesOracleOp `json:"ops"`
	}
	type stylesOracleResult struct {
		Name  string   `json:"name"`
		CSS   string   `json:"css"`
		Lines []string `json:"lines"`
		Keys  []string `json:"keys"`
	}

	cases := []stylesOracleCase{
		{Name: "empty"},
		{Name: "basic", Ops: []stylesOracleOp{
			{"set", "color", "red"},
			{"set", "background", "blue 50%"},
			{"set", "tint", "dodgerblue 20%"},
			{"set", "background_tint", "green"},
			{"set", "opacity", "50%"},
			{"set", "text_opacity", 0.2},
			{"set", "padding", []any{1, 2}},
			{"set", "margin", 3},
		}},
		{Name: "borders", Ops: []stylesOracleOp{
			{"set", "border", []any{[]any{"round", "red"}, []any{"heavy", "blue"}}},
			{"set", "border_title_align", "center"},
			{"set", "border_subtitle_align", "left"},
			{"set", "outline", []any{"double", "green"}},
			{"set", "border_title_color", "yellow"},
			{"set", "border_title_background", "black"},
			{"set", "border_title_style", "bold italic"},
			{"set", "border_subtitle_color", "white"},
			{"set", "border_subtitle_background", "red"},
			{"set", "border_subtitle_style", "dim"},
			{"set", "keyline", []any{"thin", "red"}},
		}},
		{Name: "border-single-none", Ops: []stylesOracleOp{
			{"set", "border", []any{"heavy", "red"}},
			{"set", "outline", []any{"round", "green"}},
			{"clear", "outline"},
			{"set", "border", "none"},
		}},
		{Name: "border-outline-none", Ops: []stylesOracleOp{
			{"set", "outline", []any{"solid", "blue"}},
			{"set", "outline", "none"},
		}},
		{Name: "layout-enums", Ops: []stylesOracleOp{
			{"set", "layout", "grid"},
			{"set", "display", "none"},
			{"set", "visibility", "hidden"},
			{"set", "position", "absolute"},
			{"set", "dock", "left"},
			{"set", "split", "top"},
			{"set", "layers", "Main Header"},
			{"set", "layer", "base"},
			{"set", "box_sizing", "content-box"},
		}},
		{Name: "sizing", Ops: []stylesOracleOp{
			{"set", "width", "50%"},
			{"set", "height", "10"},
			{"set", "min_width", 5},
			{"set", "min_height", "20%"},
			{"set", "max_width", "1fr"},
			{"set", "max_height", "30%"},
			{"set", "overflow_x", "scroll"},
			{"set", "overflow_y", "auto"},
		}},
		{Name: "scrollbar", Ops: []stylesOracleOp{
			{"set", "scrollbar_color", "red"},
			{"set", "scrollbar_color_hover", "green"},
			{"set", "scrollbar_color_active", "blue"},
			{"set", "scrollbar_corner_color", "white"},
			{"set", "scrollbar_background", "black"},
			{"set", "scrollbar_background_hover", "gray"},
			{"set", "scrollbar_background_active", "#123456"},
			{"set", "scrollbar_gutter", "stable"},
			{"set", "scrollbar_size_vertical", 3},
			{"set", "scrollbar_size_horizontal", 2},
			{"set", "scrollbar_visibility", "hidden"},
		}},
		{Name: "align", Ops: []stylesOracleOp{
			{"set", "align_horizontal", "center"},
			{"set", "align_vertical", "middle"},
			{"set", "content_align_horizontal", "right"},
			{"set", "content_align_vertical", "bottom"},
			{"set", "text_align", "justify"},
			{"set", "border_title_align", "left"},
			{"set", "border_subtitle_align", "right"},
		}},
		{Name: "grid", Ops: []stylesOracleOp{
			{"set", "grid_columns", "1fr 2 50%"},
			{"set", "grid_rows", "10% 20"},
			{"set", "grid_size_columns", 3},
			{"set", "grid_size_rows", 2},
			{"set", "grid_gutter_horizontal", 1},
			{"set", "grid_gutter_vertical", 2},
			{"set", "row_span", 2},
			{"set", "column_span", 3},
		}},
		{Name: "links", Ops: []stylesOracleOp{
			{"set", "link_color", "red"},
			{"set", "link_background", "blue"},
			{"set", "link_style", "underline bold"},
			{"set", "link_color_hover", "green"},
			{"set", "link_background_hover", "yellow"},
			{"set", "link_style_hover", "italic"},
		}},
		{Name: "misc", Ops: []stylesOracleOp{
			{"set", "text_style", "bold italic"},
			{"set", "hatch", []any{"right", "red"}},
			{"set", "text_wrap", "nowrap"},
			{"set", "text_overflow", "ellipsis"},
			{"set", "expand", "optimal"},
			{"set", "line_pad", 2},
			{"set", "overlay", "screen"},
			{"set", "constrain_x", "inflect"},
			{"set", "constrain_y", "inflect"},
			{"set", "offset", []any{1, "2%"}},
			{"set", "pointer", "pointer"},
		}},
		{Name: "important", Ops: []stylesOracleOp{
			{"set", "color", "red"},
			{"set", "display", "none"},
			{"important", "color"},
		}},
		{Name: "alpha-colors", Ops: []stylesOracleOp{
			{"set", "color", "red 50%"},
			{"set", "background", "blue 20%"},
			{"set", "tint", "white 0%"},
			{"set", "scrollbar_color", "red 50%"},
		}},
		{Name: "align-variants", Ops: []stylesOracleOp{
			{"set", "align_horizontal", "center"},
			{"set", "content_align_horizontal", "right"},
			{"set", "content_align_vertical", "bottom"},
		}},
		{Name: "content-align-vertical-only", Ops: []stylesOracleOp{
			{"set", "content_align_vertical", "middle"},
			{"set", "align_vertical", "bottom"},
		}},
		{Name: "grid-empty", Ops: []stylesOracleOp{
			{"set", "grid_columns", ""},
			{"set", "grid_rows", "1fr 2"},
		}},
		{Name: "keyline-none", Ops: []stylesOracleOp{
			{"set", "keyline", []any{"none", "red"}},
		}},
		{Name: "outline-edges", Ops: []stylesOracleOp{
			{"set", "outline_top", []any{"heavy", "red"}},
			{"set", "outline_left", []any{"round", "blue"}},
		}},
		{Name: "offset-units", Ops: []stylesOracleOp{
			{"set", "offset", []any{"1vw", "2vh"}},
			{"set", "width", "50vw"},
			{"set", "height", "2fr"},
			{"set", "min_width", "5"},
			{"set", "max_height", "3h"},
		}},
		{Name: "border-all-same", Ops: []stylesOracleOp{
			{"set", "border", []any{"round", "red"}},
			{"set", "outline", []any{"solid", "blue"}},
		}},
		{Name: "border-mixed", Ops: []stylesOracleOp{
			{"set", "border", []any{
				[]any{"round", "red"},
				[]any{"heavy", "blue"},
				[]any{"none", "green"},
				[]any{"double", "white"},
			}},
		}},
		{Name: "text-style-none", Ops: []stylesOracleOp{
			{"set", "text_style", "none"},
		}},
		{Name: "opacity-bounds", Ops: []stylesOracleOp{
			{"set", "opacity", "0%"},
			{"set", "text_opacity", 1},
		}},
		{Name: "layer-layers-empty", Ops: []stylesOracleOp{
			{"set", "layer", ""},
			{"set", "layers", ""},
		}},
		{Name: "clears", Ops: []stylesOracleOp{
			{"set", "color", "red"},
			{"clear", "color"},
			{"set", "padding", 1},
			{"clear", "padding"},
			{"set", "width", "10"},
			{"clear", "width"},
		}},
	}

	want := stylesOracleCall[[]stylesOracleResult](t, script, map[string]any{"cases": cases})

	for _, result := range want {
		t.Run(result.Name, func(t *testing.T) {
			var testCase stylesOracleCase
			for _, candidate := range cases {
				if candidate.Name == result.Name {
					testCase = candidate
					break
				}
			}
			styles := txcss.NewStyles()
			for _, op := range testCase.Ops {
				switch op[0] {
				case "set":
					if err := styles.SetStyleProperty(op[1].(string), op[2]); err != nil {
						t.Fatalf("SetStyleProperty(%q, %#v): %v", op[1], op[2], err)
					}
				case "clear":
					if err := styles.SetStyleProperty(op[1].(string), nil); err != nil {
						t.Fatalf("clear %q: %v", op[1], err)
					}
				case "important":
					styles.Important[op[1].(string)] = struct{}{}
				}
			}
			gotCSS := styles.CSS()
			if gotCSS != result.CSS {
				t.Errorf("CSS mismatch:\nGo:\n%s\nPython:\n%s", gotCSS, result.CSS)
			}
			gotLines := styles.CSSLines()
			if len(gotLines) == 0 && len(result.Lines) == 0 {
				// both empty
			} else if !reflect.DeepEqual(gotLines, result.Lines) {
				t.Errorf("CSS lines mismatch:\nGo: %#v\nPython: %#v", gotLines, result.Lines)
			}
			keys := make([]string, 0, len(styles.GetRules()))
			for key := range styles.GetRules() {
				keys = append(keys, key)
			}
			sortStrings(keys)
			if !reflect.DeepEqual(keys, result.Keys) {
				t.Errorf("rule keys mismatch: Go=%v Python=%v", keys, result.Keys)
			}
		})
	}
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func TestStylesTransitionsCSSTypoOracle(t *testing.T) {
	// Confirm the upstream typo: border_subtitle_style is not rendered, while
	// border_title_style is rendered as title-text-style.
	const script = `
import json, sys
from textual.css.styles import Styles
styles = Styles()
styles.border_title_style = "bold"
styles.border_subtitle_style = "bold"
print(json.dumps({"css": styles.css, "rules": sorted(styles.get_rules().keys())}))
`
	want := stylesOracleCall[struct {
		CSS   string   `json:"css"`
		Rules []string `json:"rules"`
	}](t, script, struct{}{})

	styles := txcss.NewStyles()
	if err := styles.SetBorderTitleStyle("bold"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetBorderSubtitleStyle("bold"); err != nil {
		t.Fatal(err)
	}
	if got := styles.CSS(); got != want.CSS {
		t.Errorf("CSS = %q, Python = %q", got, want.CSS)
	}
}

func TestStylesTransitionsOracle(t *testing.T) {
	const script = `
import json, sys
from textual.css.styles import Styles
from textual.css.transition import Transition

data = json.load(sys.stdin)
styles = Styles()
transitions = {}
for name, duration, easing, delay in data["items"]:
    transitions[name] = Transition(duration, easing, delay)
styles.transitions = transitions
print(json.dumps({
    "css": styles.css,
    "get_offset": styles._get_transition("offset") is not None,
    "get_display": styles._get_transition("display") is not None,
}))
`
	input := map[string]any{
		"items": [][]any{
			{"offset", 1.0, "linear", 0.0},
			{"background", 2.5, "in_out_cubic", 0.5},
			{"color", 0.25, "linear", 0.0},
		},
	}
	want := stylesOracleCall[struct {
		CSS        string `json:"css"`
		GetOffset  bool   `json:"get_offset"`
		GetDisplay bool   `json:"get_display"`
	}](t, script, input)

	styles := txcss.NewStyles()
	transitions := txcss.NewTransitions()
	transitions.Set("offset", txcss.NewTransition(1, "linear", 0))
	transitions.Set("background", txcss.NewTransition(2.5, "in_out_cubic", 0.5))
	transitions.Set("color", txcss.NewTransition(0.25, "linear", 0))
	if err := styles.SetTransitions(transitions); err != nil {
		t.Fatal(err)
	}
	if got := styles.CSS(); got != want.CSS {
		t.Errorf("CSS = %q, Python = %q", got, want.CSS)
	}
	if _, ok := styles.GetTransition("offset"); ok != want.GetOffset {
		t.Errorf("GetTransition(offset) = %v, Python = %v", ok, want.GetOffset)
	}
	if _, ok := styles.GetTransition("display"); ok != want.GetDisplay {
		t.Errorf("GetTransition(display) = %v, Python = %v", ok, want.GetDisplay)
	}
}

func TestStylesAlignOracle(t *testing.T) {
	const script = `
import json, sys
from textual.css.styles import Styles

data = json.load(sys.stdin)
results = []
for case in data:
    styles = Styles()
    styles.align_horizontal = case["align_horizontal"]
    styles.align_vertical = case["align_vertical"]
    results.append({
        "width": styles._align_width(case["width"], case["parent_width"]),
        "height": styles._align_height(case["height"], case["parent_height"]),
        "size": list(styles._align_size((case["width"], case["height"]), (case["parent_width"], case["parent_height"]))),
    })
print(json.dumps(results))
`
	cases := []struct {
		AlignHorizontal string `json:"align_horizontal"`
		AlignVertical   string `json:"align_vertical"`
		Width           int    `json:"width"`
		Height          int    `json:"height"`
		ParentWidth     int    `json:"parent_width"`
		ParentHeight    int    `json:"parent_height"`
	}{
		{"left", "top", 10, 5, 30, 20},
		{"center", "middle", 10, 5, 30, 20},
		{"center", "middle", 11, 5, 30, 20}, // negative odd difference exercises floor division
		{"right", "bottom", 11, 7, 30, 20},
	}
	want := stylesOracleCall[[]struct {
		Width  int   `json:"width"`
		Height int   `json:"height"`
		Size   []int `json:"size"`
	}](t, script, cases)
	for index, testCase := range cases {
		styles := txcss.NewStyles()
		if err := styles.SetAlign(testCase.AlignHorizontal, testCase.AlignVertical); err != nil {
			t.Fatal(err)
		}
		width := styles.AlignWidth(testCase.Width, testCase.ParentWidth)
		height := styles.AlignHeight(testCase.Height, testCase.ParentHeight)
		size := styles.AlignSize(txgeom.Size{Width: testCase.Width, Height: testCase.Height}, txgeom.Size{Width: testCase.ParentWidth, Height: testCase.ParentHeight})
		if width != want[index].Width || height != want[index].Height || size != (txgeom.Offset{X: want[index].Size[0], Y: want[index].Size[1]}) {
			t.Errorf("case %d: got width=%d height=%d size=%v, want %+v", index, width, height, size, want[index])
		}
	}
	// Also exercise floor division with negative differences directly.
	styles := txcss.NewStyles()
	if err := styles.SetAlign("center", "middle"); err != nil {
		t.Fatal(err)
	}
	if got := styles.AlignWidth(5, 2); got != -2 {
		t.Errorf("AlignWidth(5, 2) = %d, want -2", got)
	}
}

// ---------------------------------------------------------------------------
// Refresh behavior
// ---------------------------------------------------------------------------

func TestStylesRefreshBehavior(t *testing.T) {
	tests := []struct {
		name string
		set  func(s *txcss.StylesBase) error
		want []mockRefreshEvent
	}{
		{
			name: "color",
			set:  func(s *txcss.StylesBase) error { return s.SetColor("red") },
			want: refreshOnly(false),
		},
		{
			name: "text style",
			set:  func(s *txcss.StylesBase) error { return s.SetTextStyle("bold") },
			want: refreshOnly(false),
		},
		{
			name: "width",
			set:  func(s *txcss.StylesBase) error { return s.SetWidth(10) },
			want: refreshOnly(true),
		},
		{
			name: "padding",
			set:  func(s *txcss.StylesBase) error { return s.SetPadding(1) },
			want: refreshOnly(true),
		},
		{
			name: "offset",
			set:  func(s *txcss.StylesBase) error { return s.SetOffset([]any{1, 2}) },
			want: refreshOnly(true),
		},
		{
			name: "display",
			set:  func(s *txcss.StylesBase) error { return s.SetDisplay("none") },
			want: refreshOnly(true),
		},
		{
			name: "visibility",
			set:  func(s *txcss.StylesBase) error { return s.SetVisibility("hidden") },
			want: refreshOnly(true),
		},
		{
			name: "layer",
			set:  func(s *txcss.StylesBase) error { return s.SetLayer("foo") },
			want: refreshOnly(true),
		},
		{
			name: "opacity",
			set:  func(s *txcss.StylesBase) error { return s.SetOpacity(0.5) },
			want: refreshOnly(false),
		},
		{
			name: "overflow",
			set:  func(s *txcss.StylesBase) error { return s.SetOverflowX("scroll") },
			want: []mockRefreshEvent{
				{kind: "scrollbars"},
				{kind: "refresh", layout: false, repaint: true},
			},
		},
		{
			name: "border changes spacing",
			set: func(s *txcss.StylesBase) error {
				return s.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(255, 0, 0)})
			},
			want: []mockRefreshEvent{
				// Each edge property refreshes (layout true because edge presence changed).
				{kind: "refresh", layout: true, repaint: true},
				{kind: "refresh", layout: true, repaint: true},
				{kind: "refresh", layout: true, repaint: true},
				{kind: "refresh", layout: true, repaint: true},
				// BorderProperty check_refresh detects spacing changed.
				{kind: "refresh", layout: true, repaint: true},
			},
		},
		{
			name: "outline does not layout",
			set: func(s *txcss.StylesBase) error {
				return s.SetOutline(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(255, 0, 0)})
			},
			want: []mockRefreshEvent{
				{kind: "refresh", layout: true, repaint: true},
				{kind: "refresh", layout: true, repaint: true},
				{kind: "refresh", layout: true, repaint: true},
				{kind: "refresh", layout: true, repaint: true},
				// Outline BorderProperty has Layout=false so check_refresh calls refresh() without layout.
				{kind: "refresh", layout: false, repaint: true},
			},
		},
		{
			name: "layout",
			set:  func(s *txcss.StylesBase) error { return s.SetLayout("grid") },
			want: refreshOnly(true),
		},
		{
			name: "pointer",
			set:  func(s *txcss.StylesBase) error { return s.SetPointer("pointer") },
			want: []mockRefreshEvent{
				{kind: "refresh", layout: false, repaint: true},
				{kind: "pointer"},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			node := newMockStyleNode()
			styles := txcss.NewStyles(txcss.WithStylesNode(node))
			if err := testCase.set(styles); err != nil {
				t.Fatalf("set: %v", err)
			}
			assertRefreshEvents(t, node.events, testCase.want)
		})
	}
}

func TestStylesRefreshTree(t *testing.T) {
	parent := newMockStyleNode()
	node := newMockStyleNode()
	child := newMockStyleNode()
	node.parent = parent
	node.children = []any{child}

	styles := txcss.NewStyles(txcss.WithStylesNode(node))
	styles.Refresh(
		txcss.WithRefreshLayout(true),
		txcss.WithRefreshParent(true),
		txcss.WithRefreshChildren(true),
		txcss.WithRefreshRepaint(false),
	)
	parentEvents := parent.events
	if len(parentEvents) != 1 || parentEvents[0].layout != false || parentEvents[0].repaint != false {
		t.Errorf("parent events = %#v", parentEvents)
	}
	if len(node.events) != 1 || node.events[0].layout != true || node.events[0].repaint != true {
		t.Errorf("node events = %#v", node.events)
	}
	if len(child.events) != 1 || child.events[0].layout != true || child.events[0].repaint != false {
		t.Errorf("child events = %#v", child.events)
	}
}

func TestStylesRefreshUnmountedAndNil(t *testing.T) {
	node := newMockStyleNode()
	node.mounted = false
	styles := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := styles.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if len(node.events) != 0 {
		t.Errorf("unmounted node received events: %#v", node.events)
	}
	// No node is a no-op.
	detached := txcss.NewStyles()
	if err := detached.SetColor("red"); err != nil {
		t.Fatal(err)
	}
}

func TestStylesDisplayNodesUpdated(t *testing.T) {
	parent := newMockStyleNode()
	node := newMockStyleNode()
	node.parent = parent
	styles := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := styles.SetDisplay("none"); err != nil {
		t.Fatal(err)
	}
	if node.nodesDone != 1 {
		t.Errorf("setting display: nodesDone = %d, want 1", node.nodesDone)
	}
	// Clearing display also notifies the node list.
	if err := styles.SetDisplay(nil); err != nil {
		t.Fatal(err)
	}
	if node.nodesDone != 2 {
		t.Errorf("clearing display: nodesDone = %d, want 2", node.nodesDone)
	}
	// Without a parent the node list is not notified.
	orphan := newMockStyleNode()
	orphanStyles := txcss.NewStyles(txcss.WithStylesNode(orphan))
	if err := orphanStyles.SetDisplay("none"); err != nil {
		t.Fatal(err)
	}
	if orphan.nodesDone != 0 {
		t.Errorf("orphan nodesDone = %d, want 0", orphan.nodesDone)
	}
}

func TestStylesScrollbarColorRefresh(t *testing.T) {
	node := newMockStyleNode()
	node.showH = true
	node.showV = false
	styles := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := styles.SetScrollbarColor("red"); err != nil {
		t.Fatal(err)
	}
	if node.hRefreshes != 1 || node.vRefreshes != 0 {
		t.Errorf("scrollbar refreshes h=%d v=%d, want 1/0", node.hRefreshes, node.vRefreshes)
	}
	node.showV = true
	if err := styles.SetScrollbarColorHover("blue"); err != nil {
		t.Fatal(err)
	}
	if node.hRefreshes != 2 || node.vRefreshes != 1 {
		t.Errorf("scrollbar refreshes h=%d v=%d, want 2/1", node.hRefreshes, node.vRefreshes)
	}
}

func TestStylesChildrenRefresh(t *testing.T) {
	node := newMockStyleNode()
	child := newMockStyleNode()
	node.children = []any{child}
	styles := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := styles.SetOpacity(0.5); err != nil { // opacity has children=True
		t.Fatal(err)
	}
	if len(child.events) != 1 || child.events[0].layout != false || child.events[0].repaint != true {
		t.Errorf("child events = %#v", child.events)
	}

	node2 := newMockStyleNode()
	child2 := newMockStyleNode()
	node2.children = []any{child2}
	styles2 := txcss.NewStyles(txcss.WithStylesNode(node2))
	if err := styles2.SetGridColumns("1fr 2"); err != nil { // grid_columns refresh_children
		t.Fatal(err)
	}
	if len(child2.events) != 1 || child2.events[0].layout != true {
		t.Errorf("grid child events = %#v", child2.events)
	}
}

func TestStylesPropertyNoRefreshWhenUnchanged(t *testing.T) {
	node := newMockStyleNode()
	styles := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := styles.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	node.events = nil
	if err := styles.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if len(node.events) != 0 {
		t.Errorf("unchanged color refreshed: %#v", node.events)
	}
	// Scalar clear refreshes unconditionally even when no rule was set.
	node.events = nil
	if err := styles.SetWidth(nil); err != nil {
		t.Fatal(err)
	}
	if len(node.events) != 1 || node.events[0].layout != true {
		t.Errorf("scalar clear events = %#v", node.events)
	}
	// Name clear is conditional.
	node.events = nil
	if err := styles.SetLayer(nil); err != nil {
		t.Fatal(err)
	}
	if len(node.events) != 0 {
		t.Errorf("name clear (absent) events = %#v", node.events)
	}
}

// ---------------------------------------------------------------------------
// RenderStyles
// ---------------------------------------------------------------------------

func TestRenderStyles(t *testing.T) {
	node := newMockStyleNode()
	base := txcss.NewStyles()
	inline := txcss.NewStyles()
	render := txcss.NewRenderStyles(node, base, inline)

	if render.Base() != base || render.Inline() != inline {
		t.Errorf("Base/Inline accessors mismatch")
	}
	if render.Node != node {
		t.Errorf("RenderStyles.Node = %v", render.Node)
	}

	// Upstream test_styles.py: test_render_styles_border.
	if err := base.SetBorderTop([]any{"heavy", "red"}); err != nil {
		t.Fatal(err)
	}
	if got := render.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: txcolor.NewColor(255, 0, 0)}) {
		t.Errorf("BorderTop via render = %#v", got)
	}
	if err := inline.SetBorderLeft([]any{"round", "green"}); err != nil {
		t.Fatal(err)
	}
	if got := render.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: txcolor.NewColor(255, 0, 0)}) {
		t.Errorf("render BorderTop = %#v", got)
	}
	if got := render.BorderLeft(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(0, 128, 0)}) {
		t.Errorf("render BorderLeft = %#v", got)
	}
	wantEdges := txcss.Edges{
		Top:    txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: txcolor.NewColor(255, 0, 0)},
		Right:  txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: txcolor.NewColor(0, 255, 0)},
		Bottom: txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: txcolor.NewColor(0, 255, 0)},
		Left:   txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(0, 128, 0)},
	}
	if got := render.Border(); got != wantEdges {
		t.Errorf("render Border() = %#v, want %#v", got, wantEdges)
	}
	if !render.HasRule("border_top") || !render.HasRule("border_left") || render.HasRule("color") {
		t.Errorf("HasRule mismatch")
	}
	if !render.HasAnyRules("border_top", "color") || render.HasAnyRules("color", "display") {
		t.Errorf("HasAnyRules mismatch")
	}

	// Inline overrides base; clearing inline reveals base.
	if err := base.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if err := inline.SetColor("blue"); err != nil {
		t.Fatal(err)
	}
	if got := render.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("render Color = %#v", got)
	}
	if got := render.GetRule("color"); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("render GetRule(color) = %#v", got)
	}
	if got := render.GetRules()["color"]; got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("render GetRules color = %#v", got)
	}
	render.ClearRule("color")
	if got := render.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("render Color after clearing inline = %#v", got)
	}
	if !base.HasRule("color") {
		t.Errorf("clearing inline cleared base")
	}
	// Setting through render writes inline, not base.
	if err := render.SetColor("green"); err != nil {
		t.Fatal(err)
	}
	if !inline.HasRule("color") || inline.Color() != txcolor.NewColor(0, 128, 0) {
		t.Errorf("render SetColor did not write inline")
	}
	if base.Color() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("render SetColor modified base")
	}
	if !render.SetRule("layer", "foo") {
		t.Errorf("render SetRule returned false")
	}
	if inline.Layer() != "foo" || render.Layer() != "foo" {
		t.Errorf("render SetRule layer mismatch")
	}
	if render.ClearRule("layer") != true {
		t.Errorf("render ClearRule layer returned false")
	}

	// merge / merge_rules / reset update inline and render updates.
	otherBase := txcss.NewStyles()
	if err := otherBase.SetDisplay("none"); err != nil {
		t.Fatal(err)
	}
	render.Merge(otherBase)
	if render.Display() != txcsstypes.DisplayNone || !inline.HasRule("display") {
		t.Errorf("render Merge did not merge into inline")
	}
	before := render.Updates
	render.MergeRules(txcss.RulesMap{"layer": "bar"})
	if render.Layer() != "bar" || render.Updates != before+1 {
		t.Errorf("render MergeRules layer=%q updates=%d (before %d)", render.Layer(), render.Updates, before)
	}
	render.Reset()
	// Python's RenderStyles.reset only resets the inline styles.
	if len(inline.GetRules()) != 0 {
		t.Errorf("render Reset left inline rules: %v", inline.GetRules())
	}
	if len(render.GetRules()) == 0 || !render.HasRule("border_top") || render.Color() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("render Reset cleared base rules: %v", render.GetRules())
	}

	// Gutter cache responds to cache key changes.
	baseGutter := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	if got := baseGutter.Gutter(); got != txgeom.NullSpacing {
		t.Errorf("initial gutter = %v", got)
	}
	if err := baseGutter.Inline().SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := baseGutter.Inline().SetPadding(1); err != nil {
		t.Fatal(err)
	}
	if got := baseGutter.Gutter(); got != (txgeom.Spacing{Top: 2, Right: 2, Bottom: 2, Left: 2}) {
		t.Errorf("gutter after inline = %v", got)
	}
	key := baseGutter.CacheKey()
	if key == 0 {
		t.Errorf("CacheKey() = 0")
	}
	// The cached gutter is returned until a cache key changes.
	baseGutter.Inline().Updates++
	if baseGutter.CacheKey() == key {
		t.Errorf("CacheKey did not change with Updates")
	}

	// Equality compares raw base and inline rules.
	first := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	second := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	if !first.Equal(second) || first.Equal(txcss.NewStyles()) {
		t.Errorf("RenderStyles.Equal mismatch")
	}
	if err := first.Base().SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if first.Equal(second) {
		t.Errorf("RenderStyles.Equal true after base change")
	}
	if err := second.Base().SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if !first.Equal(second) {
		t.Errorf("RenderStyles.Equal false after matching base")
	}

	// CSS merges base then inline, dropping important flags (new Styles()).
	if err := base.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if err := inline.SetBackground("blue"); err != nil {
		t.Fatal(err)
	}
	wantCSS := "background: #0000FF;\nborder-top: heavy #FF0000;\ncolor: #FF0000;"
	if got := render.CSS(); got != wantCSS {
		t.Errorf("render CSS = %q, want %q", got, wantCSS)
	}
	if got := render.CSSLines(); len(got) != 3 {
		t.Errorf("render CSSLines = %#v", got)
	}

	// RichStyle delegates to the node.
	node.richStyle = richstyle.MustParseStyle("bold red")
	if got := render.RichStyle(); !got.Equal(node.richStyle) {
		t.Errorf("render RichStyle = %v", got)
	}
	// UpdateNode replaces the node.
	newNode := newMockStyleNode()
	render.UpdateNode(newNode)
	if render.Node != newNode {
		t.Errorf("UpdateNode did not update node")
	}
	if got := render.RichStyle(); !got.IsNull() {
		t.Errorf("render RichStyle after UpdateNode = %v", got)
	}
}

func TestRenderStylesRefreshAndAnimate(t *testing.T) {
	node := newMockStyleNode()
	base := txcss.NewStyles()
	inline := txcss.NewStyles(txcss.WithStylesNode(node))
	render := txcss.NewRenderStyles(node, base, inline)

	// Refresh delegates to the inline styles.
	render.Refresh(txcss.WithRefreshLayout(true))
	want := refreshOnly(true)
	assertRefreshEvents(t, node.events, want)

	// Animate binds an animator once and forwards options.
	if err := render.Animate("background", "white",
		txcss.WithAnimateDuration(1.5),
		txcss.WithAnimateDelay(0.25),
		txcss.WithAnimateEasing("linear"),
		txcss.WithAnimateLevel("basic"),
		txcss.WithAnimateFinalValue("black"),
	); err != nil {
		t.Fatalf("Animate: %v", err)
	}
	if node.animator.boundTarget != render {
		t.Errorf("animator bound target = %v, want render", node.animator.boundTarget)
	}
	if len(node.animator.calls) != 1 {
		t.Fatalf("animator calls = %d", len(node.animator.calls))
	}
	call := node.animator.calls[0]
	if call.attribute != "background" || call.value != "white" {
		t.Errorf("animate call = %+v", call)
	}
	if call.options.Duration == nil || *call.options.Duration != 1.5 ||
		call.options.Delay != 0.25 || call.options.Easing != "linear" ||
		call.options.Level != "basic" || call.options.Speed != nil ||
		!call.options.HasFinalValue || call.options.FinalValue != "black" {
		t.Errorf("animate options = %+v", call.options)
	}
	// Defaults for a second animation.
	if err := render.Animate("color", "red"); err != nil {
		t.Fatalf("Animate default: %v", err)
	}
	if len(node.animator.calls) != 2 {
		t.Fatalf("animator calls after second = %d", len(node.animator.calls))
	}
	defaultCall := node.animator.calls[1]
	if defaultCall.options.Duration != nil || defaultCall.options.Speed != nil ||
		defaultCall.options.Delay != 0 || defaultCall.options.Easing != "in_out_cubic" ||
		defaultCall.options.Level != "full" || defaultCall.options.HasFinalValue ||
		defaultCall.options.OnComplete != nil {
		t.Errorf("default animate options = %+v", defaultCall.options)
	}
	// Rebind is not attempted again.
	newNode := newMockStyleNode()
	render.Node = newNode
	if err := render.Animate("color", "blue"); err != nil {
		t.Fatalf("Animate after node change: %v", err)
	}
	if newNode.animator.boundTarget != nil {
		t.Errorf("animator was rebound on second call")
	}

	// No node / no animator provider errors.
	if err := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles()).Animate("color", "red"); err == nil {
		t.Errorf("expected error animating without node")
	}
	if err := txcss.NewRenderStyles("not a node", txcss.NewStyles(), txcss.NewStyles()).Animate("color", "red"); err == nil {
		t.Errorf("expected error animating with non-provider node")
	}
}

// ---------------------------------------------------------------------------
// ScalarAnimation
// ---------------------------------------------------------------------------

func TestScalarAnimationScalarProperty(t *testing.T) {
	widget := newMockStyleNode()
	styles := txcss.NewStyles()
	if err := styles.SetHeight(txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}); err != nil {
		t.Fatal(err)
	}
	easing := func(factor float64) float64 { return factor }

	animation, err := txcss.NewScalarAnimation(widget, styles, 0.0, "height", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{
		Duration: float64Ptr(2.0),
		Easing:   easing,
		Level:    "full",
	})
	if err != nil {
		t.Fatalf("NewScalarAnimation: %v", err)
	}
	if animation.Duration != 2.0 {
		t.Errorf("Duration = %v", animation.Duration)
	}
	startFloat, ok := ratFloat64(animation.Start)
	if !ok || startFloat != 10 {
		t.Errorf("Start = %#v (%T)", animation.Start, animation.Start)
	}
	destFloat, ok := ratFloat64(animation.Destination)
	if !ok || destFloat != 20 {
		t.Errorf("Destination = %#v (%T)", animation.Destination, animation.Destination)
	}

	// At t=1 (halfway): factor 0.5, height becomes 15.
	if complete := animation.Call(1.0); complete {
		t.Errorf("Call(1.0) completed early")
	}
	height := styles.Height()
	if height == nil || *height != (txcssscalar.Scalar{Value: 15, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height at halfway = %#v", height)
	}
	// At t=3 (past the end): completes and applies FinalValue.
	if complete := animation.Call(3.0); !complete {
		t.Errorf("Call(3.0) not complete")
	}
	height = styles.Height()
	if height == nil || *height != (txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height after completion = %#v", height)
	}

	// App animation levels.
	styles2 := txcss.NewStyles()
	if err = styles2.SetHeight(10); err != nil {
		t.Fatal(err)
	}
	basicAnimation, err := txcss.NewScalarAnimation(widget, styles2, 0, "height", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{
		Duration: float64Ptr(1),
		Easing:   easing,
		Level:    "full",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !basicAnimation.Call(0.1, "basic") {
		t.Errorf("level basic with full animation should complete")
	}
	if got := styles2.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height after basic skip = %#v", got)
	}

	styles3 := txcss.NewStyles()
	if err = styles3.SetHeight(10); err != nil {
		t.Fatal(err)
	}
	noneAnimation, err := txcss.NewScalarAnimation(widget, styles3, 0, "height", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{
		Duration: float64Ptr(1),
		Easing:   easing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !noneAnimation.Call(0.1, "none") {
		t.Errorf("level none should complete")
	}
	if got := styles3.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height after none skip = %#v", got)
	}

	// Level basic animations run normally at app level basic.
	styles4 := txcss.NewStyles()
	if err = styles4.SetHeight(10); err != nil {
		t.Fatal(err)
	}
	runAnimation, err := txcss.NewScalarAnimation(widget, styles4, 0, "height", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{
		Duration: float64Ptr(2),
		Easing:   easing,
		Level:    "basic",
	})
	if err != nil {
		t.Fatal(err)
	}
	if runAnimation.Call(1, "basic") {
		t.Errorf("level basic animation skipped")
	}
	if got := styles4.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 15, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height at basic halfway = %#v", got)
	}
}

// ratFloat64 extracts the float value from a *big.Rat (used by animation tests).
func ratFloat64(value any) (float64, bool) {
	switch typed := value.(type) {
	case interface{ Float64() (float64, bool) }:
		return typed.Float64()
	case float64:
		return typed, true
	}
	return 0, false
}

func TestScalarAnimationOffsetAndSpeed(t *testing.T) {
	widget := newMockStyleNode()
	styles := txcss.NewStyles()
	if err := styles.SetOffset([]any{0, 0}); err != nil {
		t.Fatal(err)
	}
	easing := func(factor float64) float64 { return factor }
	animation, err := txcss.NewScalarAnimation(widget, styles, 0, "offset", txcssscalar.ScalarOffset{
		X: txcssscalar.Scalar{Value: 6, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		Y: txcssscalar.Scalar{Value: 8, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
	}, txcss.ScalarAnimationOptions{
		Speed:  float64Ptr(10),
		Easing: easing,
	})
	if err != nil {
		t.Fatalf("NewScalarAnimation(offset): %v", err)
	}
	if animation.Duration != 1.0 {
		t.Errorf("Duration from speed = %v, want 1", animation.Duration)
	}
	if _, ok := animation.Start.(txgeom.Offset); !ok {
		t.Errorf("Start is %T, want Offset", animation.Start)
	}
	if complete := animation.Call(0.5); complete {
		t.Errorf("offset animation completed early")
	}
	wantOffset := txcssscalar.ScalarOffset{
		X: txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		Y: txcssscalar.Scalar{Value: 4, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
	}
	if got := styles.Offset(); got != wantOffset {
		t.Errorf("offset at halfway = %#v, want %#v", got, wantOffset)
	}
	if !animation.Call(2.0) {
		t.Errorf("offset animation not complete at end")
	}
	wantFinal := txcssscalar.ScalarOffset{
		X: txcssscalar.Scalar{Value: 6, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		Y: txcssscalar.Scalar{Value: 8, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
	}
	if got := styles.Offset(); got != wantFinal {
		t.Errorf("offset final = %#v, want %#v", got, wantFinal)
	}
}

func TestScalarAnimationCallbacksAndEquality(t *testing.T) {
	widget := newMockStyleNode()
	styles := txcss.NewStyles()
	if err := styles.SetHeight(0); err != nil {
		t.Fatal(err)
	}
	completed := 0
	animation, err := txcss.NewScalarAnimation(widget, styles, 0, "height", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{
		Duration:   float64Ptr(1),
		OnComplete: func() { completed++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	if animation.Level != "full" {
		t.Errorf("default Level = %q", animation.Level)
	}
	// Stop without completing: callback still invoked, value unchanged.
	animation.Stop(false)
	if completed != 1 {
		t.Errorf("callback count = %d, want 1", completed)
	}
	if got := styles.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height changed on incomplete stop: %#v", got)
	}
	// Stop with completion applies the final value.
	animation.Stop(true)
	if completed != 2 {
		t.Errorf("callback count = %d, want 2", completed)
	}
	if got := styles.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height after complete stop = %#v", got)
	}
	self := animation
	if !animation.Equal(self) {
		t.Errorf("animation not equal to itself")
	}
	other := *animation
	other.Duration = 2
	if animation.Equal(&other) {
		t.Errorf("animations with different durations equal")
	}
	if animation.Equal("not animation") {
		t.Errorf("animation equal to non-animation")
	}

	// Validation errors.
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "height", txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{}); err == nil {
		t.Errorf("expected error without duration or speed")
	}
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "height", 5, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err == nil {
		t.Errorf("expected error for numeric destination")
	}
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "width", txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err == nil {
		t.Errorf("expected error for unset start property")
	}
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "height", txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{Speed: float64Ptr(1)}); err == nil {
		t.Errorf("expected error using speed with scalar property")
	}
	if _, err := txcss.NewScalarAnimation(nil, styles, 0, "height", txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err == nil {
		t.Errorf("expected error without widget")
	}
}

func TestStylesTextualAnimation(t *testing.T) {
	widget := newMockStyleNode()
	styles := txcss.NewStyles(txcss.WithStylesNode(widget))
	if err := styles.SetWidth(txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}); err != nil {
		t.Fatal(err)
	}

	onComplete := func() {}
	animation, err := styles.TextualAnimation(
		"width",
		txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		100,
		1.0,
		txcss.ScalarAnimationOptions{
			Duration:   float64Ptr(1),
			Easing:     func(f float64) float64 { return f },
			OnComplete: onComplete,
		},
	)
	if err != nil {
		t.Fatalf("TextualAnimation: %v", err)
	}
	if animation == nil {
		t.Fatalf("TextualAnimation returned nil")
	}
	// Numeric destination converted to Scalar(value, CELLS, CELLS).
	wantFinal := txcssscalar.Scalar{Value: 100, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitCells}
	if !txcss.StyleRuleValuesEqual(animation.FinalValue, wantFinal) {
		t.Errorf("FinalValue = %#v, want %#v", animation.FinalValue, wantFinal)
	}
	// onComplete is wrapped in app.call_later.
	if animation.OnComplete == nil {
		t.Fatalf("OnComplete is nil")
	}
	if len(widget.callLater) != 0 {
		t.Errorf("callback scheduled too early")
	}
	animation.InvokeCallback()
	if len(widget.callLater) != 1 {
		t.Errorf("CallLater calls = %d, want 1", len(widget.callLater))
	}

	// Non-scalar start values return nil, nil.
	if result, err := styles.TextualAnimation("color", "red", "blue", 0, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err != nil || result != nil {
		t.Errorf("non-scalar start returned %v, %v", result, err)
	}
	// Missing node returns nil, nil.
	detached := txcss.NewStyles()
	if err := detached.SetWidth(10); err != nil {
		t.Fatal(err)
	}
	if result, err := detached.TextualAnimation("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, 20, 0, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err != nil || result != nil {
		t.Errorf("nil node returned %v, %v", result, err)
	}
	// Invalid destination type returns nil, nil.
	if result, err := styles.TextualAnimation("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "bogus", 0, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err != nil || result != nil {
		t.Errorf("invalid destination returned %v, %v", result, err)
	}
	// ScalarOffset start creates a scalar animation.
	if err := styles.SetOffset([]any{0, 0}); err != nil {
		t.Fatal(err)
	}
	if result, err := styles.TextualAnimation("offset", styles.Offset(), txcssscalar.ScalarOffset{
		X: txcssscalar.Scalar{Value: 5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth},
		Y: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitHeight},
	}, 0, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err != nil || result == nil {
		t.Errorf("offset TextualAnimation = %v, %v", result, err)
	}
	// Node that is not a widget (does not implement OuterSize/AppSize/CallLater).
	nonWidget := "node"
	nonWidgetStyles := txcss.NewStyles(txcss.WithStylesNode(nonWidget))
	if err := nonWidgetStyles.SetWidth(10); err != nil {
		t.Fatal(err)
	}
	if result, err := nonWidgetStyles.TextualAnimation("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, 20, 0, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)}); err == nil {
		t.Errorf("expected error for non-widget node, got %v", result)
	}
}

// ---------------------------------------------------------------------------
// PartialRichStyle, Parse, nil receivers
// ---------------------------------------------------------------------------

func TestStylesPartialRichStyle(t *testing.T) {
	styles := txcss.NewStyles()
	if got := styles.PartialRichStyle(); !got.IsNull() {
		t.Errorf("empty PartialRichStyle = %v", got)
	}
	if err := styles.SetColor("red"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetBackground("blue"); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetTextStyle("bold italic"); err != nil {
		t.Fatal(err)
	}
	got := styles.PartialRichStyle()
	if got.String() != "bold italic #ff0000 on #0000ff" {
		t.Errorf("PartialRichStyle = %q, want %q", got.String(), "bold italic #ff0000 on #0000ff")
	}
	// Rule set to a transparent color does not set the rich color.
	transparent := txcss.NewStyles()
	if err := transparent.SetColor("transparent"); err != nil {
		t.Fatal(err)
	}
	if got := transparent.PartialRichStyle(); got.Color != nil {
		t.Errorf("transparent color set rich Color = %v", got.Color)
	}
	// ANSI colors are converted too.
	ansi := txcss.NewStyles()
	if err := ansi.SetColor("ansi_red"); err != nil {
		t.Fatal(err)
	}
	richStyle := ansi.PartialRichStyle()
	if richStyle.Color == nil || richStyle.Color.Number != 1 {
		t.Errorf("ansi_red rich color = %#v", richStyle.Color)
	}
}

type testDeclarationBuilder struct {
	styles *txcss.Styles
}

func (b *testDeclarationBuilder) AddDeclaration(declaration txcss.Declaration) *txcsserrors.DeclarationError {
	if declaration.Name == "color" {
		b.styles.SetRule("color", txcolor.NewColor(255, 0, 0))
	}
	return nil
}

func (b *testDeclarationBuilder) Styles() *txcss.Styles { return b.styles }

func TestParseStyles(t *testing.T) {
	txcss.RegisterDeclarationBuilder(func() txcss.DeclarationBuilder {
		return &testDeclarationBuilder{styles: txcss.NewStyles()}
	})
	defer txcss.RegisterDeclarationBuilder(nil)

	node := newMockStyleNode()
	styles, err := txcss.ParseStyles("color: red;", txcsstypes.CSSLocation{Path: "test.tcss"}, txcss.WithStylesParseNode(node))
	if err != nil {
		t.Fatalf("ParseStyles: %v", err)
	}
	if styles.Node != node {
		t.Errorf("ParseStyles node = %v, want %v", styles.Node, node)
	}
	if got := styles.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("ParseStyles color = %#v", got)
	}

	// Method form.
	styles2, err := txcss.NewStyles().Parse("color: red;", txcsstypes.CSSLocation{Path: "test.tcss"})
	if err != nil {
		t.Fatalf("Styles.Parse: %v", err)
	}
	if styles2.Node != nil {
		t.Errorf("Styles.Parse default node = %v", styles2.Node)
	}
	if got := styles2.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("Styles.Parse color = %#v", got)
	}
}

func TestStylesNilAndZeroValue(t *testing.T) {
	var styles *txcss.Styles
	if lines := styles.CSSLines(); lines != nil {
		t.Errorf("nil Styles.CSSLines() = %v, want nil", lines)
	}
	if got := styles.CSS(); got != "" {
		t.Errorf("nil Styles.CSS() = %q", got)
	}
	if styles.Copy() != nil {
		t.Errorf("nil Styles.Copy() should be nil")
	}
	var nilProvider txcss.StylesProvider

	// Zero value works for rule access and CSS lines.
	var zero txcss.Styles
	if zero.HasRule("color") {
		t.Errorf("zero Styles has color rule")
	}
	if !zero.SetRule("color", "red") {
		t.Errorf("zero Styles SetRule failed")
	}
	if got := zero.GetRules(); len(got) != 1 || got["color"] != "red" {
		t.Errorf("zero Styles rules = %v", got)
	}
	if got := zero.CSS(); got != "color: #FF0000;" {
		t.Errorf("zero Styles CSS = %q", got)
	}
	if got := zero.Display(); got != txcsstypes.DisplayBlock {
		t.Errorf("zero Styles Display = %v", got)
	}
	// Merging a nil provider is a no-op.
	beforeMerge := zero.CSS()
	zero.Merge(nilProvider)
	if got := zero.CSS(); got != beforeMerge {
		t.Errorf("Merge(nil provider) changed CSS from %q to %q", beforeMerge, got)
	}
	// Zero value Copy works.
	copied := zero.Copy()
	if !copied.Equal(&zero) {
		t.Errorf("zero value copy not equal")
	}
}

func TestStylesEdgeCaseFidelity(t *testing.T) {
	// A two-element Go slice starting with an edge string is a single border
	// pair even when the color is a Color value rather than a string.
	styles := txcss.NewStyles()
	red := txcolor.NewColor(255, 0, 0)
	if err := styles.SetBorder([]any{"heavy", red}); err != nil {
		t.Fatalf("SetBorder([]any{string, Color}): %v", err)
	}
	if got := styles.Border(); got.Top != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red}) || got.Left != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: red}) {
		t.Errorf("Border() = %#v", got)
	}
	if err := styles.SetBorderTop([]any{"round", red}); err != nil {
		t.Fatalf("SetBorderTop([]any{string, Color}): %v", err)
	}
	if got := styles.BorderTop(); got != (txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeRound, Color: red}) {
		t.Errorf("BorderTop() = %#v", got)
	}
	// A string border with more than two characters matches Python's unpacking
	// error rather than being split into first character + remainder.
	if err := styles.SetBorderTop("abcd"); err == nil || !strings.Contains(err.Error(), "too many values to unpack") {
		t.Errorf("SetBorderTop(abcd) error = %v", err)
	}
	if err := styles.SetBorderTop("a"); err == nil || !strings.Contains(err.Error(), "not enough values to unpack") {
		t.Errorf("SetBorderTop(a) error = %v", err)
	}

	// Style flag words are stripped for validation, as in Python.
	flags := txcss.NewStyles()
	if err := flags.SetTextStyle("bold \titalic"); err != nil {
		t.Fatalf("SetTextStyle with tab: %v", err)
	}
	if got := flags.TextStyle(); !got.Equal(richstyle.MustParseStyle("bold italic")) {
		t.Errorf("TextStyle() = %v", got)
	}
	if err := flags.SetTextStyle("bold \t"); err == nil || !strings.Contains(err.Error(), "unknown word ''") {
		t.Errorf("SetTextStyle trailing tab error = %v", err)
	}

	// Hatch unpack errors.
	hatch := txcss.NewStyles()
	if err := hatch.SetHatch([]any{"x"}); err == nil || !strings.Contains(err.Error(), "not enough values to unpack") {
		t.Errorf("hatch short error = %v", err)
	}
	if err := hatch.SetHatch([]any{"x", "red", "extra"}); err == nil || !strings.Contains(err.Error(), "too many values to unpack") {
		t.Errorf("hatch long error = %v", err)
	}

	// RuleNamesSet mirrors RULE_NAMES_SET.
	if len(txcss.RuleNamesSet) != len(txcss.RuleNames) {
		t.Errorf("len(RuleNamesSet) = %d", len(txcss.RuleNamesSet))
	}
	for _, name := range txcss.RuleNames {
		if _, ok := txcss.RuleNamesSet[name]; !ok {
			t.Errorf("RuleNamesSet missing %q", name)
		}
	}

	// Clearing overflow calls _before_refresh even when clearing, refreshing
	// widget scrollbars.
	node := newMockStyleNode()
	overflow := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := overflow.SetOverflowX("scroll"); err != nil {
		t.Fatal(err)
	}
	if node.scrollbars != 1 {
		t.Errorf("scrollbars after set = %d, want 1", node.scrollbars)
	}
	if err := overflow.SetOverflowX(nil); err != nil {
		t.Fatal(err)
	}
	if node.scrollbars != 2 {
		t.Errorf("scrollbars after clear = %d, want 2", node.scrollbars)
	}
}

func TestScalarAnimationEasingAndStopDefault(t *testing.T) {
	widget := newMockStyleNode()
	styles := txcss.NewStyles()
	if err := styles.SetHeight(0); err != nil {
		t.Fatal(err)
	}
	squared := func(factor float64) float64 { return factor * factor }
	animation, err := txcss.NewScalarAnimation(widget, styles, 0, "height", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{
		Duration: float64Ptr(2),
		Easing:   squared,
	})
	if err != nil {
		t.Fatal(err)
	}
	// t=1 -> factor 0.5 -> eased 0.25 -> height 2.5.
	if animation.Call(1) {
		t.Fatalf("animation completed early")
	}
	if got := styles.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 2.5, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height with eased factor = %#v", got)
	}
	// Completion is based on eased factor >= 1. At t=2 factor is 1 and eased 1.
	if !animation.Call(2) {
		t.Errorf("animation not complete at end")
	}
	if got := styles.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height at end = %#v", got)
	}

	// Stop() defaults to completing the animation, matching complete=True.
	styles2 := txcss.NewStyles()
	if err = styles2.SetHeight(0); err != nil {
		t.Fatal(err)
	}
	animation2, err := txcss.NewScalarAnimation(widget, styles2, 0, "height", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.ScalarAnimationOptions{Duration: float64Ptr(1)})
	if err != nil {
		t.Fatal(err)
	}
	animation2.Stop()
	if got := styles2.Height(); got == nil || *got != (txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}) {
		t.Errorf("height after Stop() = %#v", got)
	}
}

func TestStylesCSSWithInvalidValuesDoesNotPanic(t *testing.T) {
	styles := txcss.NewStyles()
	// Explicit nil (CSS "initial") rule values should not panic CSS rendering.
	for _, name := range txcss.RuleNames {
		styles.SetRule(name, nil)
	}
	_ = styles.CSS()
	for name := range styles.GetRules() {
		_ = name
	}
	if len(styles.Important) != 0 {
		t.Fatal("unexpected important")
	}
}

func TestStylesStyleFlagsEdgeCases(t *testing.T) {
	for _, testCase := range []struct {
		value string
		want  string
	}{
		{"bold italic", richstyle.MustParseStyle("bold italic").String()},
		{"none", "none"},
		{"b u", richstyle.MustParseStyle("b u").String()},
		{"not bold", richstyle.MustParseStyle("not bold").String()},
		{"bold bold", richstyle.MustParseStyle("bold").String()},
		{"u uu", richstyle.MustParseStyle("u uu").String()},
		{"b i u strike", richstyle.MustParseStyle("b i u strike").String()},
	} {
		styles := txcss.NewStyles()
		if err := styles.SetTextStyle(testCase.value); err != nil {
			t.Fatalf("SetTextStyle(%q): %v", testCase.value, err)
		}
		if got := styles.CSS(); got != "text-style: "+testCase.want+";" {
			t.Errorf("SetTextStyle(%q) CSS = %q, want %q", testCase.value, got, "text-style: "+testCase.want+";")
		}
	}
}

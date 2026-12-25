package textual

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// withRealStylesBuilder installs the real StylesBuilder for the duration of a
// test. Other tests in the package (css_styles_test.go) intentionally reset the
// declaration builder to the placeholder, so each test that parses CSS must
// install it explicitly.
func withRealStylesBuilder(t *testing.T) {
	t.Helper()
	txcss.DeclarationBuilderMu.RLock()
	previous := txcss.DeclarationBuilderFactory
	txcss.DeclarationBuilderMu.RUnlock()
	txcss.RegisterDeclarationBuilder(func() txcss.DeclarationBuilder { return txcss.NewStylesBuilder() })
	t.Cleanup(func() {
		txcss.DeclarationBuilderMu.Lock()
		txcss.DeclarationBuilderFactory = previous
		txcss.DeclarationBuilderMu.Unlock()
	})
}

func parseDeclStyles(t *testing.T, css string) *txcss.Styles {
	t.Helper()
	styles, err := txcss.ParseDeclarations(css, txcsstypes.CSSLocation{Path: "test.tcss"})
	if err != nil {
		t.Fatalf("ParseDeclarations(%q) error: %v", css, err)
	}
	return styles
}

func sheetColorString(color txcolor.Color) string {
	return fmt.Sprintf("Color(%d,%d,%d,%g,ansi=%v:%d,auto=%v)",
		color.R, color.G, color.B, color.A, color.ANSI.Set, color.ANSI.Index, color.Auto)
}

func sheetScalarString(scalar txcssscalar.Scalar) string {
	return fmt.Sprintf("Scalar(%g,%d,%d)", scalar.Value, scalar.Unit, scalar.PercentUnit)
}

func sheetSpacingString(spacing txgeom.Spacing) string {
	return fmt.Sprintf("Spacing(%d,%d,%d,%d)", spacing.Top, spacing.Right, spacing.Bottom, spacing.Left)
}

func sheetRuleValueString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "nil"
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case int:
		return strconv.Itoa(typed)
	case float64:
		return strconv.FormatFloat(typed, 'g', -1, 64)
	case txcssscalar.Scalar:
		return sheetScalarString(typed)
	case *txcssscalar.Scalar:
		if typed == nil {
			return "nil"
		}
		return sheetScalarString(*typed)
	case txgeom.Spacing:
		return sheetSpacingString(typed)
	case txcolor.Color:
		return sheetColorString(typed)
	case *txcolor.Color:
		if typed == nil {
			return "nil"
		}
		return sheetColorString(*typed)
	case txcsstypes.EdgeStyle:
		return "Edge(" + string(typed.Edge) + "," + sheetColorString(typed.Color) + ")"
	case *txcsstypes.EdgeStyle:
		if typed == nil {
			return "nil"
		}
		return "Edge(" + string(typed.Edge) + "," + sheetColorString(typed.Color) + ")"
	case txcss.HatchStyle:
		return "Hatch(" + typed.Character + "," + sheetColorString(typed.Color) + ")"
	case txcssscalar.ScalarOffset:
		return "Offset(" + sheetScalarString(typed.X) + "," + sheetScalarString(typed.Y) + ")"
	case []txcssscalar.Scalar:
		parts := make([]string, len(typed))
		for index, scalar := range typed {
			parts[index] = sheetScalarString(scalar)
		}
		return "Scalars[" + strings.Join(parts, ";") + "]"
	case []string:
		return "Strings[" + strings.Join(typed, ";") + "]"
	case txcss.Transitions:
		parts := make([]string, 0, typed.Len())
		for _, item := range typed.Items() {
			parts = append(parts, fmt.Sprintf("%s:%g,%s,%g", item.Name, item.Transition.Duration, item.Transition.Easing, item.Transition.Delay))
		}
		return "Transitions[" + strings.Join(parts, ";") + "]"
	default:
		if layout, ok := value.(interface{ LayoutName() string }); ok {
			return "Layout(" + layout.LayoutName() + ")"
		}
		return fmt.Sprintf("%T:%v", value, value)
	}
}

func sheetRuleMapStrings(rules txcss.RulesMap) map[string]string {
	result := make(map[string]string, len(rules))
	for name, value := range rules {
		result[name] = sheetRuleValueString(value)
	}
	return result
}

func sheetColorS(r, g, b int, alpha ...float64) string {
	if len(alpha) > 0 {
		return sheetColorString(txcolor.NewColorAlpha(r, g, b, alpha[0]))
	}
	return sheetColorString(txcolor.NewColor(r, g, b))
}

func sheetScalarS(value float64, unit txcssscalar.Unit, percentUnit txcssscalar.Unit) string {
	return sheetScalarString(txcssscalar.Scalar{Value: value, Unit: unit, PercentUnit: percentUnit})
}

func sheetSpacingS(top, right, bottom, left int) string {
	return sheetSpacingString(txgeom.Spacing{Top: top, Right: right, Bottom: bottom, Left: left})
}

func sheetEdgeS(edge txcsstypes.EdgeType, color string) string {
	return "Edge(" + string(edge) + "," + color + ")"
}

func assertRules(t *testing.T, styles *txcss.Styles, want map[string]string) {
	t.Helper()
	got := sheetRuleMapStrings(styles.Rules)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rules mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func assertImportant(t *testing.T, styles *txcss.Styles, want ...string) {
	t.Helper()
	got := make([]string, 0, len(styles.Important))
	for name := range styles.Important {
		got = append(got, name)
	}
	sort.Strings(got)
	sortedWant := append([]string(nil), want...)
	sort.Strings(sortedWant)
	if !reflect.DeepEqual(got, sortedWant) {
		t.Errorf("important = %v, want %v", got, sortedWant)
	}
}

func segmentsPlainText(segments []richcore.Segment) string {
	var builder strings.Builder
	for _, segment := range segments {
		builder.WriteString(segment.Text)
	}
	return builder.String()
}

// ---------------------------------------------------------------------------
// _error_tools.py
// ---------------------------------------------------------------------------

func TestFriendlyListStylesheet(t *testing.T) {
	cases := []struct {
		name    string
		words   []string
		joiner  []string
		want    string
		options *struct {
			joiner    string
			omitEmpty bool
		}
	}{
		{name: "three words sorted", words: []string{"foo", "bar", "baz"}, want: "'bar', 'baz', or 'foo'"},
		{name: "two words", words: []string{"b", "a"}, want: "'a' or 'b'"},
		{name: "one word", words: []string{"only"}, want: "'only'"},
		{name: "empty", words: nil, want: ""},
		{name: "joiner", words: []string{"foo", "bar"}, joiner: []string{"and"}, want: "'bar' and 'foo'"},
		{name: "case insensitive", words: []string{"B", "a", "C"}, want: "'a', 'B', or 'C'"},
		{name: "omit empty", words: []string{"", "b", "a"}, want: "'a' or 'b'"},
		{name: "keep empty", words: []string{"", "a"}, options: &struct {
			joiner    string
			omitEmpty bool
		}{joiner: "or", omitEmpty: false}, want: "'' or 'a'"},
		{name: "single empty kept", words: []string{""}, options: &struct {
			joiner    string
			omitEmpty bool
		}{joiner: "or", omitEmpty: false}, want: "''"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var got string
			if testCase.options != nil {
				got = txcsstokenizer.FriendlyListWithOptions(testCase.words, testCase.options.joiner, testCase.options.omitEmpty)
			} else {
				got = txcsstokenizer.FriendlyList(testCase.words, testCase.joiner...)
			}
			if got != testCase.want {
				t.Errorf("FriendlyList(%v) = %q, want %q", testCase.words, got, testCase.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// _help_text.py and _help_renderables.py
// ---------------------------------------------------------------------------

func TestContextSpecificBullets(t *testing.T) {
	inline := txcss.Bullet{Markup: "inline"}
	css := txcss.Bullet{Markup: "css"}
	bullets := txcss.NewContextSpecificBullets([]txcss.Bullet{inline}, []txcss.Bullet{css})
	gotInline := bullets.GetByContext(txcss.StylingContextInline)
	gotCSS := bullets.GetByContext(txcss.StylingContextCSS)
	gotOther := bullets.GetByContext(txcss.StylingContext("other"))
	if len(gotInline) != 1 || gotInline[0].Markup != "inline" {
		t.Errorf("inline bullets = %#v", gotInline)
	}
	if len(gotCSS) != 1 || gotCSS[0].Markup != "css" {
		t.Errorf("css bullets = %#v", gotCSS)
	}
	if len(gotOther) != 1 || gotOther[0].Markup != "css" {
		t.Errorf("other context should select css bullets, got %#v", gotOther)
	}
	// Returned slices are copies.
	gotInline[0].Markup = "mutated"
	if bullets.Inline[0].Markup != "inline" {
		t.Errorf("GetByContext returned a slice aliasing the original")
	}
}

func TestHelpTextSummaries(t *testing.T) {
	cases := []struct {
		name    string
		got     *txcss.HelpText
		summary string
		bullets int
	}{
		{
			name:    "invalid property inline",
			got:     txcss.PropertyInvalidValueHelpText("max-width", txcss.StylingContextInline),
			summary: "Invalid CSS property 'max_width'",
		},
		{
			name:    "invalid property css suggestion",
			got:     txcss.PropertyInvalidValueHelpText("wdth", txcss.StylingContextCSS, txcss.WithSuggestedPropertyName("width")),
			summary: "Invalid CSS property 'wdth'. Did you mean 'width'?",
		},
		{
			name:    "spacing wrong number css",
			got:     txcss.SpacingWrongNumberOfValuesHelpText("margin", 3, txcss.StylingContextCSS),
			summary: "Invalid number of values for the [i]margin[/] property",
			bullets: 3,
		},
		{
			name:    "spacing wrong number inline",
			got:     txcss.SpacingWrongNumberOfValuesHelpText("margin", 3, txcss.StylingContextInline),
			summary: "Invalid number of values for the [i]margin[/] property",
			bullets: 4,
		},
		{
			name:    "spacing invalid value css",
			got:     txcss.SpacingInvalidValueHelpText("padding", txcss.StylingContextCSS),
			summary: "Invalid value for the [i]padding[/] property",
			bullets: 1,
		},
		{
			name:    "spacing invalid value inline",
			got:     txcss.SpacingInvalidValueHelpText("padding", txcss.StylingContextInline),
			summary: "Invalid value for the [i]padding[/] property",
			bullets: 2,
		},
		{
			name:    "scalar",
			got:     txcss.ScalarHelpText("max-width", txcss.StylingContextInline),
			summary: "Invalid value for the [i]max_width[/] property",
			bullets: 3,
		},
		{
			name:    "string enum",
			got:     txcss.StringEnumHelpText("display", []string{"none", "hidden"}, txcss.StylingContextCSS),
			summary: "Invalid value for the [i]display[/] property",
			bullets: 2,
		},
		{
			name:    "color no value",
			got:     txcss.ColorPropertyHelpText("background", txcss.StylingContextInline),
			summary: "Invalid value for the [i]background[/] property",
			bullets: 3,
		},
		{
			name:    "color with value",
			got:     txcss.ColorPropertyHelpText("background", txcss.StylingContextCSS, txcss.WithColorPropertyValue("notacolor")),
			summary: "Invalid value ('notacolor') for the [i]background[/] property",
			bullets: 3,
		},
		{
			name:    "border",
			got:     txcss.BorderPropertyHelpText("border", txcss.StylingContextCSS),
			summary: "Invalid value for [i]border[/] property",
			bullets: 3,
		},
		{
			name:    "layout",
			got:     txcss.LayoutPropertyHelpText("layout", txcss.StylingContextCSS),
			summary: "Invalid value for [i]layout[/] property",
			bullets: 1,
		},
		{
			name:    "dock",
			got:     txcss.DockPropertyHelpText("dock", txcss.StylingContextInline),
			summary: "Invalid value for [i]dock[/] property",
			bullets: 2,
		},
		{
			name:    "split",
			got:     txcss.SplitPropertyHelpText("split", txcss.StylingContextCSS),
			summary: "Invalid value for [i]split[/] property",
			bullets: 2,
		},
		{
			name:    "fractional",
			got:     txcss.FractionalPropertyHelpText("opacity", txcss.StylingContextCSS),
			summary: "Invalid value for [i]opacity[/] property",
			bullets: 1,
		},
		{
			name:    "offset",
			got:     txcss.OffsetPropertyHelpText(txcss.StylingContextCSS),
			summary: "Invalid value for [i]offset[/] property",
			bullets: 2,
		},
		{
			name:    "scrollbar size",
			got:     txcss.ScrollbarSizePropertyHelpText(txcss.StylingContextCSS),
			summary: "Invalid value for [i]scrollbar-size[/] property",
			bullets: 2,
		},
		{
			name:    "scrollbar single axis",
			got:     txcss.ScrollbarSizeSingleAxisHelpText("scrollbar-size-vertical"),
			summary: "Invalid value for [i]scrollbar-size-vertical[/]",
			bullets: 1,
		},
		{
			name:    "integer",
			got:     txcss.IntegerHelpText("column-span"),
			summary: "Invalid value for [i]column-span[/]",
			bullets: 1,
		},
		{
			name:    "align",
			got:     txcss.AlignHelpText(),
			summary: "Invalid value for [i]align[/] property",
			bullets: 3,
		},
		{
			name:    "keyline",
			got:     txcss.KeylineHelpText(),
			summary: "Invalid value for [i]keyline[/] property",
			bullets: 2,
		},
		{
			name:    "text align",
			got:     txcss.TextAlignHelpText(),
			summary: "Invalid value for the [i]text-align[/] property.",
			bullets: 1,
		},
		{
			name:    "offset single axis",
			got:     txcss.OffsetSingleAxisHelpText("offset-x"),
			summary: "Invalid value for [i]offset-x[/]",
			bullets: 2,
		},
		{
			name:    "position",
			got:     txcss.PositionHelpText("position"),
			summary: "Invalid value for [i]position[/]",
			bullets: 1,
		},
		{
			name:    "expand",
			got:     txcss.ExpandHelpText("expand"),
			summary: "Invalid value for [i]expand[/]",
			bullets: 1,
		},
		{
			name:    "style flags",
			got:     txcss.StyleFlagsPropertyHelpText("text-style", "notavalue", txcss.StylingContextCSS),
			summary: "Invalid value 'notavalue' in [i]text-style[/] property",
			bullets: 4,
		},
		{
			name:    "table rows",
			got:     txcss.TableRowsOrColumnsHelpText("grid-rows", "bad", txcss.StylingContextCSS),
			summary: "Invalid value 'bad' in [i]grid-rows[/] property",
			bullets: 0,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.got == nil {
				t.Fatal("nil HelpText")
			}
			if testCase.got.Summary != testCase.summary {
				t.Errorf("summary = %q, want %q", testCase.got.Summary, testCase.summary)
			}
			if len(testCase.got.Bullets) != testCase.bullets {
				t.Errorf("bullets = %d, want %d", len(testCase.got.Bullets), testCase.bullets)
			}
			if testCase.got.String() != testCase.got.Summary {
				t.Errorf("String() = %q, want summary", testCase.got.String())
			}
		})
	}
}

func TestHelpTextContextualExamples(t *testing.T) {
	inline := txcss.SpacingInvalidValueHelpText("padding", txcss.StylingContextInline)
	inlineText := inline.PlainText()
	if !strings.Contains(inlineText, "widget.styles.padding") {
		t.Errorf("inline help text missing inline example:\n%s", inlineText)
	}
	if strings.Contains(inlineText, "padding:") {
		t.Errorf("inline help text should not contain CSS example:\n%s", inlineText)
	}
	css := txcss.SpacingInvalidValueHelpText("padding", txcss.StylingContextCSS)
	cssText := css.PlainText()
	if !strings.Contains(cssText, "padding:") {
		t.Errorf("css help text missing CSS example:\n%s", cssText)
	}
	if strings.Contains(cssText, "widget.styles") {
		t.Errorf("css help text should not contain inline example:\n%s", cssText)
	}

	scalarInline := txcss.ScalarHelpText("max-width", txcss.StylingContextInline)
	if !strings.Contains(scalarInline.PlainText(), "max_width") {
		t.Errorf("scalar inline help text should contextualize property name")
	}
	scalarCSS := txcss.ScalarHelpText("max-width", txcss.StylingContextCSS)
	if !strings.Contains(scalarCSS.PlainText(), "max-width") {
		t.Errorf("scalar css help text should contextualize property name")
	}

	styleInline := txcss.StyleFlagsPropertyHelpText("text-style", "bad", txcss.StylingContextInline)
	if !strings.Contains(styleInline.Summary, "text_style") {
		t.Errorf("inline style flags summary = %q", styleInline.Summary)
	}
	styleCSS := txcss.StyleFlagsPropertyHelpText("text-style", "bad", txcss.StylingContextCSS)
	if !strings.Contains(styleCSS.Summary, "text-style") {
		t.Errorf("css style flags summary = %q", styleCSS.Summary)
	}
}

func TestHelpTextStringEnumExamples(t *testing.T) {
	inline := txcss.StringEnumHelpText("display", []string{"none", "hidden"}, txcss.StylingContextInline)
	if len(inline.Bullets) != 2 {
		t.Fatalf("bullets = %d", len(inline.Bullets))
	}
	examples := inline.Bullets[1].Examples
	if len(examples) != 2 {
		t.Fatalf("examples = %d", len(examples))
	}
	// Examples are sorted by valid value.
	if examples[0].Markup != `widget.styles.display = "hidden"` {
		t.Errorf("first inline example = %q", examples[0].Markup)
	}
	if examples[1].Markup != `widget.styles.display = "none"` {
		t.Errorf("second inline example = %q", examples[1].Markup)
	}
	css := txcss.StringEnumHelpText("display", []string{"none", "hidden"}, txcss.StylingContextCSS)
	if got := css.Bullets[1].Examples[0].Markup; got != "display: hidden;" {
		t.Errorf("first css example = %q", got)
	}
}

func TestColorPropertyHelpTextSuggestion(t *testing.T) {
	_, parseErr := txcolor.ParseColor("blu")
	if parseErr == nil {
		t.Fatal("ParseColor('blu') unexpectedly succeeded")
	}
	help := txcss.ColorPropertyHelpText("color", txcss.StylingContextCSS,
		txcss.WithColorPropertyError(parseErr), txcss.WithColorPropertyValue("blu"))
	want := "Invalid value ('blu') for the [i]color[/] property. Did you mean 'blue'?"
	if help.Summary != want {
		t.Errorf("summary = %q, want %q", help.Summary, want)
	}
	// Non-ColorParseError errors do not add a suggestion.
	help = txcss.ColorPropertyHelpText("color", txcss.StylingContextCSS,
		txcss.WithColorPropertyError(errors.New("boom")), txcss.WithColorPropertyValue("blu"))
	if strings.Contains(help.Summary, "Did you mean") {
		t.Errorf("unexpected suggestion in %q", help.Summary)
	}
}

func TestHelpTextRender(t *testing.T) {
	help := txcss.NewHelpText(
		"Invalid value for width",
		*txcss.NewBullet("The width must be a number", *txcss.NewExample("width: 50%")),
		*txcss.NewBullet("Second bullet"),
	)
	console := richconsole.NewConsole(richconsole.WithWidth(40), richconsole.WithNoColor(true))
	got := segmentsPlainText(help.Render(console, richgeometry.ConsoleOptions{}))
	want := "Invalid value for width\n├── The width must be a number\n│     e.g. width: 50%\n└── Second bullet\n"
	if got != want {
		t.Errorf("render width 40 =\n%q\nwant\n%q", got, want)
	}

	console20 := richconsole.NewConsole(richconsole.WithWidth(20), richconsole.WithNoColor(true))
	got20 := segmentsPlainText(help.Render(console20, richgeometry.ConsoleOptions{}))
	want20 := "Invalid value for \nwidth\n├── The width must \n│   be a number\n│     e.g. width: \n│   50%\n└── Second bullet\n"
	if got20 != want20 {
		t.Errorf("render width 20 =\n%q\nwant\n%q", got20, want20)
	}

	// A last bullet uses a blank continuation guide.
	lastHelp := txcss.NewHelpText("Invalid value for width", *txcss.NewBullet("First", *txcss.NewExample("width: 50%")))
	gotLast := segmentsPlainText(lastHelp.Render(console20, richgeometry.ConsoleOptions{}))
	wantLast := "Invalid value for \nwidth\n└── First\n      e.g. width: \n    50%\n"
	if gotLast != wantLast {
		t.Errorf("render last bullet =\n%q\nwant\n%q", gotLast, wantLast)
	}

	// Nil console uses the default console rather than panicking.
	if got := segmentsPlainText(help.Render(nil, richgeometry.ConsoleOptions{})); !strings.Contains(got, "Invalid value for width") {
		t.Errorf("nil console render = %q", got)
	}
}

func TestHelpRenderables(t *testing.T) {
	console := richconsole.NewConsole(richconsole.WithWidth(40), richconsole.WithNoColor(true))
	example := txcss.NewExample("width: 50%")
	if got := segmentsPlainText(example.Render(console, richgeometry.ConsoleOptions{})); got != "  e.g. width: 50%\n" {
		t.Errorf("Example render = %q", got)
	}
	if example.String() != "width: 50%" {
		t.Errorf("Example.String = %q", example.String())
	}
	bullet := txcss.NewBullet("The width must be a number", *txcss.NewExample("width: 50%"))
	gotBullet := segmentsPlainText(bullet.Render(console, richgeometry.ConsoleOptions{}))
	if !strings.Contains(gotBullet, "The width must be a number") || !strings.Contains(gotBullet, "e.g. width: 50%") {
		t.Errorf("Bullet render = %q", gotBullet)
	}
	if bullet.String() != "The width must be a number" {
		t.Errorf("Bullet.String = %q", bullet.String())
	}
	// Value receivers also implement core.Renderable.
	var _ richcore.Renderable = txcss.Example{}
	var _ richcore.Renderable = txcss.Bullet{}
	var _ richcore.Renderable = (*txcss.HelpText)(nil)
}

// ---------------------------------------------------------------------------
// _styles_builder.py
// ---------------------------------------------------------------------------

func TestStylesBuilderDeclarations(t *testing.T) {
	withRealStylesBuilder(t)

	color := sheetColorS
	scalar := sheetScalarS
	spacing := sheetSpacingS
	edge := sheetEdgeS

	cases := []struct {
		name      string
		css       string
		want      map[string]string
		important []string
	}{
		{
			name: "display",
			css:  "display: block;",
			want: map[string]string{"display": "block"},
		},
		{
			name: "display lowercase",
			css:  "display: BLOCK;",
			want: map[string]string{"display": "block"},
		},
		{
			name: "display multiple last wins",
			css:  "display: block none;",
			want: map[string]string{"display": "none"},
		},
		{
			name: "box sizing",
			css:  "box-sizing: content-box;",
			want: map[string]string{"box_sizing": "content-box"},
		},
		{
			name: "width cells",
			css:  "width: 10;",
			want: map[string]string{"width": scalar(10, txcssscalar.UnitCells, txcssscalar.UnitWidth)},
		},
		{
			name: "width percent",
			css:  "width: 50%;",
			want: map[string]string{"width": scalar(50, txcssscalar.UnitPercent, txcssscalar.UnitWidth)},
		},
		{
			name: "width fraction",
			css:  "width: 1fr;",
			want: map[string]string{"width": scalar(1, txcssscalar.UnitFraction, txcssscalar.UnitWidth)},
		},
		{
			name: "width auto",
			css:  "width: auto;",
			want: map[string]string{"width": scalar(1, txcssscalar.UnitAuto, txcssscalar.UnitAuto)},
		},
		{
			name: "height",
			css:  "height: 5;",
			want: map[string]string{"height": scalar(5, txcssscalar.UnitCells, txcssscalar.UnitWidth)},
		},
		{
			name: "min max sizes",
			css:  "min-width: 1; max-width: 2; min-height: 3; max-height: 4;",
			want: map[string]string{
				"min_width":  scalar(1, txcssscalar.UnitCells, txcssscalar.UnitWidth),
				"max_width":  scalar(2, txcssscalar.UnitCells, txcssscalar.UnitWidth),
				"min_height": scalar(3, txcssscalar.UnitCells, txcssscalar.UnitWidth),
				"max_height": scalar(4, txcssscalar.UnitCells, txcssscalar.UnitWidth),
			},
		},
		{
			name: "overflow single",
			css:  "overflow: auto;",
			want: map[string]string{"overflow_x": "auto", "overflow_y": "auto"},
		},
		{
			name: "overflow two",
			css:  "overflow: hidden scroll;",
			want: map[string]string{"overflow_x": "hidden", "overflow_y": "scroll"},
		},
		{
			name: "overflow does not validate values",
			css:  "overflow: nope;",
			want: map[string]string{"overflow_x": "nope", "overflow_y": "nope"},
		},
		{
			name: "overflow x",
			css:  "overflow-x: scroll;",
			want: map[string]string{"overflow_x": "scroll"},
		},
		{
			name: "overflow y",
			css:  "overflow-y: auto;",
			want: map[string]string{"overflow_y": "auto"},
		},
		{
			name: "visibility",
			css:  "visibility: hidden;",
			want: map[string]string{"visibility": "hidden"},
		},
		{
			name: "visibility ignores non token",
			css:  "visibility: 1;",
			want: map[string]string{},
		},
		{
			name: "text wrap",
			css:  "text-wrap: nowrap;",
			want: map[string]string{"text_wrap": "nowrap"},
		},
		{
			name: "text overflow",
			css:  "text-overflow: ellipsis;",
			want: map[string]string{"text_overflow": "ellipsis"},
		},
		{
			name: "opacity percent",
			css:  "opacity: 50%;",
			want: map[string]string{"opacity": "0.5"},
		},
		{
			name: "opacity number",
			css:  "opacity: 0.25;",
			want: map[string]string{"opacity": "0.25"},
		},
		{
			name: "opacity clamped high",
			css:  "opacity: 2;",
			want: map[string]string{"opacity": "1"},
		},
		{
			name: "opacity clamped low",
			css:  "opacity: -1;",
			want: map[string]string{"opacity": "0"},
		},
		{
			name: "text opacity",
			css:  "text-opacity: 10%;",
			want: map[string]string{"text_opacity": "0.1"},
		},
		{
			name: "padding one",
			css:  "padding: 1;",
			want: map[string]string{"padding": spacing(1, 1, 1, 1)},
		},
		{
			name: "padding two",
			css:  "padding: 1 2;",
			want: map[string]string{"padding": spacing(1, 2, 1, 2)},
		},
		{
			name: "padding four",
			css:  "padding: 1 2 3 4;",
			want: map[string]string{"padding": spacing(1, 2, 3, 4)},
		},
		{
			name: "margin two",
			css:  "margin: 1 2;",
			want: map[string]string{"margin": spacing(1, 2, 1, 2)},
		},
		{
			name: "margin top",
			css:  "margin-top: 3;",
			want: map[string]string{"margin": spacing(3, 0, 0, 0)},
		},
		{
			name: "margin top then left",
			css:  "margin-top: 2; margin-left: 4;",
			want: map[string]string{"margin": spacing(2, 0, 0, 4)},
		},
		{
			name: "padding left",
			css:  "padding-left: 4;",
			want: map[string]string{"padding": spacing(0, 0, 0, 4)},
		},
		{
			name: "padding partial then full",
			css:  "padding: 1 2; padding-right: 5;",
			want: map[string]string{"padding": spacing(1, 5, 1, 2)},
		},
		{
			name: "border full",
			css:  "border: solid red;",
			want: map[string]string{
				"border_top":    edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_right":  edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_bottom": edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_left":   edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
			},
		},
		{
			name: "border color only defaults solid",
			css:  "border: red;",
			want: map[string]string{
				"border_top":    edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_right":  edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_bottom": edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_left":   edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
			},
		},
		{
			name: "border none normalizes empty edge",
			css:  "border: none;",
			want: map[string]string{
				"border_top":    edge(txcsstypes.EdgeTypeEmpty, color(0, 255, 0)),
				"border_right":  edge(txcsstypes.EdgeTypeEmpty, color(0, 255, 0)),
				"border_bottom": edge(txcsstypes.EdgeTypeEmpty, color(0, 255, 0)),
				"border_left":   edge(txcsstypes.EdgeTypeEmpty, color(0, 255, 0)),
			},
		},
		{
			name: "border alpha",
			css:  "border: dashed #00ee22 50%;",
			want: map[string]string{
				"border_top":    edge(txcsstypes.EdgeTypeDashed, color(0, 238, 34, 0.5)),
				"border_right":  edge(txcsstypes.EdgeTypeDashed, color(0, 238, 34, 0.5)),
				"border_bottom": edge(txcsstypes.EdgeTypeDashed, color(0, 238, 34, 0.5)),
				"border_left":   edge(txcsstypes.EdgeTypeDashed, color(0, 238, 34, 0.5)),
			},
		},
		{
			name: "border top",
			css:  "border-top: solid blue;",
			want: map[string]string{"border_top": edge(txcsstypes.EdgeTypeSolid, color(0, 0, 255))},
		},
		{
			name: "border right",
			css:  "border-right: round red;",
			want: map[string]string{"border_right": edge(txcsstypes.EdgeTypeRound, color(255, 0, 0))},
		},
		{
			name: "border bottom",
			css:  "border-bottom: tall green;",
			want: map[string]string{"border_bottom": edge(txcsstypes.EdgeTypeTall, color(0, 128, 0))},
		},
		{
			name: "border left",
			css:  "border-left: outer white;",
			want: map[string]string{"border_left": edge(txcsstypes.EdgeTypeOuter, color(255, 255, 255))},
		},
		{
			name: "outline",
			css:  "outline: solid green;",
			want: map[string]string{
				"outline_top":    edge(txcsstypes.EdgeTypeSolid, color(0, 128, 0)),
				"outline_right":  edge(txcsstypes.EdgeTypeSolid, color(0, 128, 0)),
				"outline_bottom": edge(txcsstypes.EdgeTypeSolid, color(0, 128, 0)),
				"outline_left":   edge(txcsstypes.EdgeTypeSolid, color(0, 128, 0)),
			},
		},
		{
			name: "outline bottom",
			css:  "outline-bottom: dashed red;",
			want: map[string]string{"outline_bottom": edge(txcsstypes.EdgeTypeDashed, color(255, 0, 0))},
		},
		{
			name: "outline top",
			css:  "outline-top: heavy blue;",
			want: map[string]string{"outline_top": edge(txcsstypes.EdgeTypeHeavy, color(0, 0, 255))},
		},
		{
			name: "outline right",
			css:  "outline-right: panel white;",
			want: map[string]string{"outline_right": edge(txcsstypes.EdgeTypePanel, color(255, 255, 255))},
		},
		{
			name: "outline left",
			css:  "outline-left: inner green;",
			want: map[string]string{"outline_left": edge(txcsstypes.EdgeTypeInner, color(0, 128, 0))},
		},
		{
			name: "keyline",
			css:  "keyline: thin red;",
			want: map[string]string{"keyline": edge("thin", color(255, 0, 0))},
		},
		{
			name: "keyline alpha",
			css:  "keyline: heavy #fff 50%;",
			want: map[string]string{"keyline": edge("heavy", color(255, 255, 255, 0.5))},
		},
		{
			name: "keyline ignores number token",
			css:  "keyline: thin red 2;",
			want: map[string]string{"keyline": edge("thin", color(255, 0, 0))},
		},
		{
			name: "offset",
			css:  "offset: 2 3;",
			want: map[string]string{"offset": "Offset(" + scalar(2, txcssscalar.UnitCells, txcssscalar.UnitWidth) + "," + scalar(3, txcssscalar.UnitCells, txcssscalar.UnitHeight) + ")"},
		},
		{
			name: "offset percent",
			css:  "offset: 2 50%;",
			want: map[string]string{"offset": "Offset(" + scalar(2, txcssscalar.UnitCells, txcssscalar.UnitWidth) + "," + scalar(50, txcssscalar.UnitPercent, txcssscalar.UnitHeight) + ")"},
		},
		{
			name: "offset x preserves y",
			css:  "offset-y: 10%; offset-x: 5;",
			want: map[string]string{"offset": "Offset(" + scalar(5, txcssscalar.UnitCells, txcssscalar.UnitWidth) + "," + scalar(10, txcssscalar.UnitPercent, txcssscalar.UnitHeight) + ")"},
		},
		{
			name: "position",
			css:  "position: absolute;",
			want: map[string]string{"position": "absolute"},
		},
		{
			name: "layout",
			css:  "layout: grid;",
			want: map[string]string{"layout": "Layout(grid)"},
		},
		{
			name: "color",
			css:  "color: red;",
			want: map[string]string{"auto_color": "false", "color": color(255, 0, 0)},
		},
		{
			name: "color hex alpha",
			css:  "color: #ffcc0033;",
			want: map[string]string{"auto_color": "false", "color": color(255, 204, 0, 0.2)},
		},
		{
			name: "color rgb",
			css:  "color: rgb(200,90,30);",
			want: map[string]string{"auto_color": "false", "color": color(200, 90, 30)},
		},
		{
			name: "color alpha percent",
			css:  "color: red 50%;",
			want: map[string]string{"auto_color": "false", "color": color(255, 0, 0, 0.5)},
		},
		{
			name: "color auto",
			css:  "color: auto;",
			want: map[string]string{"auto_color": "true"},
		},
		{
			name: "tint",
			css:  "tint: blue;",
			want: map[string]string{"auto_tint": "false", "tint": color(0, 0, 255)},
		},
		{
			name: "scrollbar color",
			css:  "scrollbar-color: red;",
			want: map[string]string{"auto_scrollbar_color": "false", "scrollbar_color": color(255, 0, 0)},
		},
		{
			name: "scrollbar visibility",
			css:  "scrollbar-visibility: hidden;",
			want: map[string]string{"scrollbar_visibility": "hidden"},
		},
		{
			name: "text style",
			css:  "text-style: bold italic;",
			want: map[string]string{"text_style": "bold italic"},
		},
		{
			name: "text style none",
			css:  "text-style: none;",
			want: map[string]string{"text_style": "none"},
		},
		{
			name: "link style",
			css:  "link-style: underline;",
			want: map[string]string{"link_style": "underline"},
		},
		{
			name: "text align",
			css:  "text-align: center;",
			want: map[string]string{"text_align": "center"},
		},
		{
			name: "dock",
			css:  "dock: top;",
			want: map[string]string{"dock": "top"},
		},
		{
			name: "split",
			css:  "split: left;",
			want: map[string]string{"split": "left"},
		},
		{
			name: "layer",
			css:  "layer: foo;",
			want: map[string]string{"layer": "foo"},
		},
		{
			name: "layers",
			css:  "layers: foo bar;",
			want: map[string]string{"layers": "Strings[foo;bar]"},
		},
		{
			name: "transition full",
			css:  "transition: color 2s in_out_sine 100ms;",
			want: map[string]string{"transitions": "Transitions[color:2,in_out_sine,0.1]"},
		},
		{
			name: "transition defaults",
			css:  "transition: color;",
			want: map[string]string{"transitions": "Transitions[color:1,linear,0]"},
		},
		{
			name: "transition multiple groups",
			css:  "transition: color 2s linear 100ms, background 300ms;",
			want: map[string]string{"transitions": "Transitions[color:2,linear,0.1;background:0.3,linear,0]"},
		},
		{
			name: "align",
			css:  "align: center middle;",
			want: map[string]string{"align_horizontal": "center", "align_vertical": "middle"},
		},
		{
			name: "content align",
			css:  "content-align: left bottom;",
			want: map[string]string{"content_align_horizontal": "left", "content_align_vertical": "bottom"},
		},
		{
			name: "align horizontal",
			css:  "align-horizontal: center;",
			want: map[string]string{"align_horizontal": "center"},
		},
		{
			name: "align vertical",
			css:  "align-vertical: middle;",
			want: map[string]string{"align_vertical": "middle"},
		},
		{
			name: "border title align",
			css:  "border-title-align: right;",
			want: map[string]string{"border_title_align": "right"},
		},
		{
			name: "scrollbar gutter",
			css:  "scrollbar-gutter: stable;",
			want: map[string]string{"scrollbar_gutter": "stable"},
		},
		{
			name: "scrollbar size",
			css:  "scrollbar-size: 2 3;",
			want: map[string]string{"scrollbar_size_horizontal": "2", "scrollbar_size_vertical": "3"},
		},
		{
			name: "scrollbar size vertical zero allowed",
			css:  "scrollbar-size-vertical: 0;",
			want: map[string]string{"scrollbar_size_vertical": "0"},
		},
		{
			name: "scrollbar size horizontal",
			css:  "scrollbar-size-horizontal: 4;",
			want: map[string]string{"scrollbar_size_horizontal": "4"},
		},
		{
			name: "grid rows",
			css:  "grid-rows: 1fr 2fr;",
			want: map[string]string{"grid_rows": "Scalars[" + scalar(1, txcssscalar.UnitFraction, txcssscalar.UnitHeight) + ";" + scalar(2, txcssscalar.UnitFraction, txcssscalar.UnitHeight) + "]"},
		},
		{
			name: "grid columns",
			css:  "grid-columns: 10 50%;",
			want: map[string]string{"grid_columns": "Scalars[" + scalar(10, txcssscalar.UnitCells, txcssscalar.UnitWidth) + ";" + scalar(50, txcssscalar.UnitPercent, txcssscalar.UnitWidth) + "]"},
		},
		{
			name: "grid rows auto",
			css:  "grid-rows: auto;",
			want: map[string]string{"grid_rows": "Scalars[" + scalar(1, txcssscalar.UnitAuto, txcssscalar.UnitAuto) + "]"},
		},
		{
			name: "grid gutter horizontal",
			css:  "grid-gutter-horizontal: 2;",
			want: map[string]string{"grid_gutter_horizontal": "2"},
		},
		{
			name: "column span",
			css:  "column-span: 2;",
			want: map[string]string{"column_span": "2"},
		},
		{
			name: "grid gutter single",
			css:  "grid-gutter: 1;",
			want: map[string]string{"grid_gutter_horizontal": "1", "grid_gutter_vertical": "1"},
		},
		{
			name: "grid gutter two clamps negative",
			css:  "grid-gutter: -2 3;",
			want: map[string]string{"grid_gutter_horizontal": "0", "grid_gutter_vertical": "3"},
		},
		{
			name: "grid size single",
			css:  "grid-size: 2;",
			want: map[string]string{"grid_size_columns": "2", "grid_size_rows": "0"},
		},
		{
			name: "grid size two",
			css:  "grid-size: 2 3;",
			want: map[string]string{"grid_size_columns": "2", "grid_size_rows": "3"},
		},
		{
			name: "grid size negative clamps",
			css:  "grid-size: -1;",
			want: map[string]string{"grid_size_columns": "0", "grid_size_rows": "0"},
		},
		{
			name: "overlay",
			css:  "overlay: screen;",
			want: map[string]string{"overlay": "screen"},
		},
		{
			name: "constrain one",
			css:  "constrain: inside;",
			want: map[string]string{"constrain_x": "inside", "constrain_y": "inside"},
		},
		{
			name: "constrain two",
			css:  "constrain: inside inf;",
			want: map[string]string{"constrain_x": "inside", "constrain_y": "inf"},
		},
		{
			name: "constrain x uses raw rule name quirk",
			css:  "constrain-x: inside;",
			want: map[string]string{"constrain-x": "inside"},
		},
		{
			name: "constrain y uses raw rule name quirk",
			css:  "constrain-y: inside;",
			want: map[string]string{"constrain-y": "inside"},
		},
		{
			name: "hatch named",
			css:  "hatch: cross red;",
			want: map[string]string{"hatch": "Hatch(╳," + color(255, 0, 0) + ")"},
		},
		{
			name: "hatch none",
			css:  "hatch: none;",
			want: map[string]string{"hatch": "none"},
		},
		{
			name: "hatch alpha",
			css:  "hatch: cross red 50%;",
			want: map[string]string{"hatch": "Hatch(╳," + color(255, 0, 0, 0.5) + ")"},
		},
		{
			name: "hatch string",
			css:  `hatch: "x" red;`,
			want: map[string]string{"hatch": "Hatch(x," + color(255, 0, 0) + ")"},
		},
		{
			name: "expand",
			css:  "expand: greedy;",
			want: map[string]string{"expand": "greedy"},
		},
		{
			name: "pointer lowercases",
			css:  "pointer: POINTER;",
			want: map[string]string{"pointer": "pointer"},
		},
		{
			name: "pointer ignores non token",
			css:  "pointer: 1;",
			want: map[string]string{},
		},
		{
			name:      "important color",
			css:       "color: red !important;",
			want:      map[string]string{"auto_color": "false", "color": color(255, 0, 0)},
			important: []string{"color"},
		},
		{
			name: "important border distributes",
			css:  "border: solid red !important;",
			want: map[string]string{
				"border_top":    edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_right":  edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_bottom": edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
				"border_left":   edge(txcsstypes.EdgeTypeSolid, color(255, 0, 0)),
			},
			important: []string{"border_top", "border_right", "border_bottom", "border_left"},
		},
		{
			name:      "important overflow distributes",
			css:       "overflow: auto hidden !important;",
			want:      map[string]string{"overflow_x": "auto", "overflow_y": "hidden"},
			important: []string{"overflow_x", "overflow_y"},
		},
		{
			name:      "important align distributes",
			css:       "align: center middle !important;",
			want:      map[string]string{"align_horizontal": "center", "align_vertical": "middle"},
			important: []string{"align_horizontal", "align_vertical"},
		},
		{
			name: "initial width",
			css:  "width: initial;",
			want: map[string]string{"width": "nil"},
		},
		{
			name: "initial border",
			css:  "border: initial;",
			want: map[string]string{"border": "nil"},
		},
		{
			name: "initial margin",
			css:  "margin: initial;",
			want: map[string]string{"margin": "nil"},
		},
		{
			name: "initial display",
			css:  "display: initial;",
			want: map[string]string{"display": "nil"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			styles := parseDeclStyles(t, testCase.css)
			assertRules(t, styles, testCase.want)
			if len(testCase.important) > 0 {
				assertImportant(t, styles, testCase.important...)
			} else if len(styles.Important) != 0 {
				t.Errorf("unexpected important rules: %v", styles.Important)
			}
		})
	}
}

func TestStylesBuilderErrors(t *testing.T) {
	withRealStylesBuilder(t)

	type errorCase struct {
		name          string
		css           string
		wantName      string
		wantMessage   string
		wantHelp      bool
		wantTokenName string
		wantTokenVal  string
	}
	cases := []errorCase{
		{name: "display invalid", css: "display: flex;", wantName: "token", wantMessage: "Invalid value for the [i]display[/] property", wantHelp: true},
		{name: "display non token", css: "display: 1;", wantName: "number", wantMessage: "Invalid value for the [i]display[/] property", wantHelp: true},
		{name: "box sizing invalid", css: "box-sizing: nope;", wantName: "token", wantMessage: "Invalid value for the [i]box-sizing[/] property", wantHelp: true},
		{name: "width too many tokens", css: "width: 1 2;", wantName: "width", wantMessage: "Invalid value for the [i]width[/] property", wantHelp: true},
		{name: "overflow too many tokens", css: "overflow: auto auto auto;", wantName: "overflow", wantMessage: "expected 1 to 2 tokens here"},
		{name: "overflow invalid token name", css: "overflow: 1;", wantName: "overflow", wantMessage: "invalid token '1'; expected 'auto', 'hidden', or 'scroll'"},
		{name: "overflow x too many", css: "overflow-x: auto hidden;", wantName: "overflow-x", wantMessage: "Invalid value for the [i]overflow-x[/] property", wantHelp: true},
		{name: "visibility invalid", css: "visibility: nope;", wantName: "token", wantMessage: "Invalid value for the [i]visibility[/] property", wantHelp: true},
		{name: "text wrap invalid", css: "text-wrap: nope;", wantName: "token", wantMessage: "Invalid value for the [i]text-wrap[/] property", wantHelp: true},
		{name: "text overflow invalid", css: "text-overflow: nope;", wantName: "token", wantMessage: "Invalid value for the [i]text-overflow[/] property", wantHelp: true},
		{name: "opacity invalid", css: "opacity: auto;", wantName: "opacity", wantMessage: "Invalid value for [i]opacity[/] property", wantHelp: true},
		{name: "padding three", css: "padding: 1 2 3;", wantName: "padding", wantMessage: "Invalid number of values for the [i]padding[/] property", wantHelp: true},
		{name: "padding five", css: "padding: 1 2 3 4 5;", wantName: "padding", wantMessage: "Invalid number of values for the [i]padding[/] property", wantHelp: true},
		{name: "padding float", css: "padding: 1.5;", wantName: "padding", wantMessage: "Invalid value for the [i]padding[/] property", wantHelp: true},
		{name: "padding auto", css: "padding: auto;", wantName: "padding", wantMessage: "Invalid value for the [i]padding[/] property", wantHelp: true},
		{name: "margin top float wrapped", css: "margin-top: 1.5;", wantName: "margin-top", wantMessage: "invalid literal for int() with base 10: '1.5'"},
		{name: "margin top too many", css: "margin-top: 1 2;", wantName: "margin-top", wantMessage: "Invalid value for the [i]margin-top[/] property", wantHelp: true},
		{name: "margin top auto", css: "margin-top: auto;", wantName: "margin-top", wantMessage: "Invalid value for the [i]margin-top[/] property", wantHelp: true},
		{name: "border invalid", css: "border: nope;", wantName: "border", wantMessage: "Invalid value for [i]border[/] property", wantHelp: true},
		{name: "border bad number", css: "border: solid 1;", wantName: "border", wantMessage: "Invalid value for [i]border[/] property", wantHelp: true},
		{name: "border left invalid", css: "border-left: nope;", wantName: "border-left", wantMessage: "Invalid value for [i]border-left[/] property", wantHelp: true},
		{name: "keyline invalid style", css: "keyline: nope;", wantName: "keyline", wantMessage: "Invalid value for [i]keyline[/] property", wantHelp: true},
		{name: "keyline too many", css: "keyline: thin red 50% blue;", wantName: "keyline", wantMessage: "Invalid value for [i]keyline[/] property", wantHelp: true},
		{name: "offset missing y", css: "offset: 2;", wantName: "offset", wantMessage: "Invalid value for [i]offset[/] property", wantHelp: true},
		{name: "offset bad x", css: "offset: auto 2;", wantName: "offset", wantMessage: "Invalid value for [i]offset[/] property", wantHelp: true},
		{name: "offset bad y", css: "offset: 2 auto;", wantName: "offset", wantMessage: "Invalid value for [i]offset[/] property", wantHelp: true, wantTokenVal: "auto"},
		{name: "offset x too many", css: "offset-x: 1 2;", wantName: "offset-x", wantMessage: "Invalid value for [i]offset-x[/]", wantHelp: true},
		{name: "offset x bad token", css: "offset-x: auto;", wantName: "offset-x", wantMessage: "Invalid value for [i]offset-x[/]", wantHelp: true, wantTokenVal: "auto"},
		{name: "offset y too many", css: "offset-y: 1 2;", wantName: "offset-y", wantMessage: "Invalid value for [i]offset-y[/]", wantHelp: true},
		{name: "offset y bad token", css: "offset-y: auto;", wantName: "offset-y", wantMessage: "Invalid value for [i]offset-y[/]", wantHelp: true},
		{name: "position invalid", css: "position: nope;", wantName: "position", wantMessage: "Invalid value for [i]position[/]", wantHelp: true},
		{name: "position too many", css: "position: 1 2;", wantName: "position", wantMessage: "Invalid value for [i]position[/]", wantHelp: true},
		{name: "layout invalid", css: "layout: nope;", wantName: "layout", wantMessage: "Invalid value for [i]layout[/] property", wantHelp: true},
		{name: "layout too many", css: "layout: grid vertical;", wantName: "layout", wantMessage: "Invalid value for [i]layout[/] property", wantHelp: true},
		{name: "background auto invalid", css: "background: auto;", wantName: "background", wantMessage: "Invalid value ('auto') for the [i]background[/] property", wantHelp: true},
		{name: "color invalid", css: "color: nope;", wantName: "color", wantMessage: "Invalid value ('nope') for the [i]color[/] property", wantHelp: true},
		{name: "color number invalid", css: "color: 1;", wantName: "color", wantMessage: "Invalid value ('1') for the [i]color[/] property", wantHelp: true},
		{name: "scrollbar visibility invalid", css: "scrollbar-visibility: nope;", wantName: "scrollbar-visibility", wantMessage: "Invalid value for the [i]scrollbar-visibility[/] property", wantHelp: true},
		{name: "text style invalid", css: "text-style: bold nope;", wantName: "text-style", wantMessage: "Invalid value 'nope' in [i]text-style[/] property", wantHelp: true},
		{name: "text align invalid", css: "text-align: nope;", wantName: "text-align", wantMessage: "Invalid value for the [i]text-align[/] property.", wantHelp: true},
		{name: "text align too many", css: "text-align: left right;", wantName: "text-align", wantMessage: "Invalid value for the [i]text-align[/] property.", wantHelp: true},
		{name: "dock invalid", css: "dock: middle;", wantName: "dock", wantMessage: "Invalid value for [i]dock[/] property", wantHelp: true},
		{name: "dock too many", css: "dock: left right;", wantName: "dock", wantMessage: "Invalid value for [i]dock[/] property", wantHelp: true, wantTokenVal: "left"},
		{name: "split invalid", css: "split: nope;", wantName: "split", wantMessage: "Invalid value for [i]split[/] property", wantHelp: true},
		{name: "split too many", css: "split: left right;", wantName: "split", wantMessage: "Invalid value for [i]split[/] property", wantHelp: true, wantTokenVal: "left"},
		{name: "layer too many", css: "layer: foo bar;", wantName: "layer", wantMessage: "unexpected tokens in dock-edge declaration"},
		{name: "layers bad token", css: "layers: 1;", wantName: "layers", wantMessage: "number not expected here"},
		{name: "transition expected property", css: "transition: 1 2s linear 0s;", wantName: "transition", wantMessage: "expected property", wantTokenName: "number", wantTokenVal: "1"},
		{name: "transition expected duration", css: "transition: color auto;", wantName: "transition", wantMessage: "expected duration or number", wantTokenVal: "auto"},
		{name: "transition expected easing function", css: "transition: color 2s 5;", wantName: "transition", wantMessage: "easing function expected", wantTokenVal: "5"},
		{name: "transition expected easing", css: "transition: color 2s nope 0s;", wantName: "transition", wantMessage: "expected easing function; found 'nope'"},
		{name: "transition bad duration tokenized as easing", css: "transition: color 2ss linear 0s;", wantName: "transition", wantMessage: "expected easing function; found 's'", wantTokenName: "token", wantTokenVal: "s"},
		{name: "transition expected delay", css: "transition: color 2s linear auto;", wantName: "transition", wantMessage: "expected duration or number", wantTokenVal: "auto"},
		{name: "align invalid", css: "align: middle left;", wantName: "align", wantMessage: "Invalid value for [i]align[/] property", wantHelp: true},
		{name: "align wrong count", css: "align: center;", wantName: "align", wantMessage: "Invalid value for [i]align[/] property", wantHelp: true},
		{name: "align non token horizontal", css: "align: 1 left;", wantName: "align", wantMessage: "Invalid value for [i]align[/] property", wantHelp: true, wantTokenVal: "1"},
		{name: "align non token vertical", css: "align: left 1;", wantName: "align", wantMessage: "Invalid value for [i]align[/] property", wantHelp: true, wantTokenVal: "1"},
		{name: "align invalid vertical reports horizontal token", css: "align: left nope;", wantName: "align", wantMessage: "Invalid value for [i]align[/] property", wantHelp: true, wantTokenVal: "left"},
		{name: "align horizontal invalid", css: "align-horizontal: top;", wantName: "align-horizontal", wantMessage: "Invalid value for the [i]align-horizontal[/] property", wantHelp: true},
		{name: "align horizontal non token", css: "align-horizontal: 1;", wantName: "align-horizontal", wantMessage: "Invalid value for the [i]align-horizontal[/] property", wantHelp: true},
		{name: "align vertical non token", css: "align-vertical: 1;", wantName: "align-vertical", wantMessage: "Invalid value for the [i]align-vertical[/] property", wantHelp: true},
		{name: "scrollbar gutter invalid", css: "scrollbar-gutter: nope;", wantName: "scrollbar-gutter", wantMessage: "Invalid value for the [i]scrollbar-gutter[/] property", wantHelp: true},
		{name: "scrollbar size one", css: "scrollbar-size: 2;", wantName: "scrollbar-size", wantMessage: "Invalid value for [i]scrollbar-size[/] property", wantHelp: true},
		{name: "scrollbar size negative", css: "scrollbar-size: 2 -1;", wantName: "scrollbar-size", wantMessage: "Invalid value for [i]scrollbar-size[/] property", wantHelp: true},
		{name: "scrollbar size alpha", css: "scrollbar-size: a 2;", wantName: "scrollbar-size", wantMessage: "Invalid value for [i]scrollbar-size[/] property", wantHelp: true},
		{name: "scrollbar size bad vertical", css: "scrollbar-size: 2 a;", wantName: "scrollbar-size", wantMessage: "Invalid value for [i]scrollbar-size[/] property", wantHelp: true, wantTokenVal: "a"},
		{name: "scrollbar size vertical bad", css: "scrollbar-size-vertical: a;", wantName: "scrollbar-size-vertical", wantMessage: "Invalid value for [i]scrollbar-size-vertical[/]", wantHelp: true},
		{name: "scrollbar size vertical too many", css: "scrollbar-size-vertical: 1 2;", wantName: "scrollbar-size-vertical", wantMessage: "Invalid value for [i]scrollbar-size-vertical[/]", wantHelp: true},
		{name: "scrollbar size horizontal bad", css: "scrollbar-size-horizontal: a;", wantName: "scrollbar-size-horizontal", wantMessage: "Invalid value for [i]scrollbar-size-horizontal[/]", wantHelp: true},
		{name: "grid rows invalid", css: "grid-rows: nope;", wantName: "grid-rows", wantMessage: "Invalid value 'nope' in [i]grid-rows[/] property", wantHelp: true},
		{name: "grid gutter horizontal zero", css: "grid-gutter-horizontal: 0;", wantName: "grid-gutter-horizontal", wantMessage: "Invalid value for [i]grid-gutter-horizontal[/]", wantHelp: true},
		{name: "grid gutter horizontal float", css: "grid-gutter-horizontal: 1.5;", wantName: "grid-gutter-horizontal", wantMessage: "Invalid value for [i]grid-gutter-horizontal[/]", wantHelp: true},
		{name: "grid gutter one invalid", css: "grid-gutter: auto;", wantName: "grid-gutter", wantMessage: "Invalid value for [i]grid-gutter[/]", wantHelp: true},
		{name: "grid gutter two second invalid", css: "grid-gutter: 1 auto;", wantName: "grid-gutter", wantMessage: "Invalid value for [i]grid-gutter[/]", wantHelp: true, wantTokenVal: "auto"},
		{name: "grid gutter three", css: "grid-gutter: 1 2 3;", wantName: "grid-gutter", wantMessage: "expected two integers here"},
		{name: "grid size one invalid", css: "grid-size: auto;", wantName: "grid-size", wantMessage: "Invalid value for [i]grid-size[/]", wantHelp: true},
		{name: "grid size two second invalid", css: "grid-size: 1 auto;", wantName: "grid-size", wantMessage: "Invalid value for [i]grid-size[/]", wantHelp: true, wantTokenVal: "auto"},
		{name: "grid size three", css: "grid-size: 1 2 3;", wantName: "grid-size", wantMessage: "expected two integers here"},
		{name: "overlay invalid", css: "overlay: nope;", wantName: "overlay", wantMessage: "Invalid value for the [i]overlay[/] property", wantHelp: true},
		{name: "constrain invalid", css: "constrain: nope;", wantName: "constrain", wantMessage: "Invalid value for the [i]constrain[/] property", wantHelp: true},
		{name: "constrain too many", css: "constrain: none none none;", wantName: "constrain", wantMessage: "one or two values expected here"},
		{name: "constrain x invalid", css: "constrain-x: nope;", wantName: "constrain-x", wantMessage: "Invalid value for the [i]constrain-x[/] property", wantHelp: true},
		{name: "constrain y invalid", css: "constrain-y: nope;", wantName: "constrain-y", wantMessage: "Invalid value for the [i]constrain-y[/] property", wantHelp: true},
		{name: "hatch short string", css: `hatch: "xx" red;`, wantName: "hatch", wantMessage: `Hatch type requires a string of length 1; got "xx"`},
		{name: "hatch invalid color", css: "hatch: cross nope;", wantName: "hatch", wantMessage: "Invalid value ('nope') for the [i]hatch[/] property", wantHelp: true},
		{name: "hatch opacity not percent", css: "hatch: cross red 2;", wantName: "hatch", wantMessage: "expected a percentage here; found '2'"},
		{name: "hatch invalid hatch name", css: "hatch: nope red;", wantName: "hatch", wantMessage: "Invalid value for the [i]hatch[/] property", wantHelp: true},
		{name: "hatch too few", css: "hatch: cross;", wantName: "hatch", wantMessage: "2 or 3 values expected here"},
		{name: "expand invalid", css: "expand: nope;", wantName: "expand", wantMessage: "Invalid value for [i]expand[/]", wantHelp: true},
		{name: "expand too many", css: "expand: greedy optimal;", wantName: "expand", wantMessage: "Invalid value for [i]expand[/]", wantHelp: true},
		{name: "pointer invalid", css: "pointer: nope;", wantName: "token", wantMessage: "Invalid value for the [i]pointer[/] property", wantHelp: true},
		{name: "unknown property", css: "unknown-prop: 1;", wantName: "unknown-prop", wantMessage: "Invalid CSS property 'unknown-prop'", wantHelp: true},
		{name: "suggested property", css: "wdth: 10;", wantName: "wdth", wantMessage: "Invalid CSS property 'wdth'. Did you mean 'width'?", wantHelp: true},
		{name: "color suggestion", css: "color: blu;", wantName: "color", wantMessage: "Invalid value ('blu') for the [i]color[/] property. Did you mean 'blue'?", wantHelp: true},
		{name: "missing value", css: "width:;", wantName: "width", wantMessage: "Missing property value for 'width:'"},
		{name: "important only overflow", css: "overflow: !important;", wantName: "overflow", wantMessage: "list index out of range"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := txcss.ParseDeclarations(testCase.css, txcsstypes.CSSLocation{Path: "test.tcss"})
			if err == nil {
				t.Fatalf("ParseDeclarations(%q) expected error", testCase.css)
			}
			var declErr *txcsserrors.DeclarationError
			if !errors.As(err, &declErr) {
				t.Fatalf("error = %T (%v), want *DeclarationError", err, err)
			}
			if declErr.Name != testCase.wantName {
				t.Errorf("error name = %q, want %q", declErr.Name, testCase.wantName)
			}
			if declErr.Error() != testCase.wantMessage {
				t.Errorf("error message = %q, want %q", declErr.Error(), testCase.wantMessage)
			}
			_, isHelp := declErr.Message.(*txcss.HelpText)
			if isHelp != testCase.wantHelp {
				t.Errorf("message help type = %v (%T), want %v", isHelp, declErr.Message, testCase.wantHelp)
			}
			if testCase.wantTokenName != "" || testCase.wantTokenVal != "" {
				token := txcss.CssErrorToken(declErr.Token)
				if testCase.wantTokenName != "" && token.Name != testCase.wantTokenName {
					t.Errorf("error token name = %q, want %q", token.Name, testCase.wantTokenName)
				}
				if testCase.wantTokenVal != "" && token.Value != testCase.wantTokenVal {
					t.Errorf("error token value = %q, want %q", token.Value, testCase.wantTokenVal)
				}
			}
		})
	}
}

func TestStylesBuilderTokenErrors(t *testing.T) {
	withRealStylesBuilder(t)
	_, err := txcss.ParseDeclarations("color red;", txcsstypes.CSSLocation{Path: "test.tcss"})
	if err == nil {
		t.Fatal("expected a TokenError")
	}
	if !txcsstokenizer.IsTokenError(err) {
		t.Fatalf("error = %T (%v), want TokenError", err, err)
	}
	if !strings.Contains(err.Error(), "Expected rule declaration") {
		t.Errorf("error message = %q", err.Error())
	}
}

func TestStylesBuilderInitialFollowedByPartial(t *testing.T) {
	withRealStylesBuilder(t)
	// After margin: initial, the rule value is nil; a partial margin update
	// fails to unpack it, exactly as Python's list(None) does.
	_, err := txcss.ParseDeclarations("margin: initial; margin-top: 2;", txcsstypes.CSSLocation{Path: "test.tcss"})
	if err == nil {
		t.Fatal("expected an error")
	}
	var declErr *txcsserrors.DeclarationError
	if !errors.As(err, &declErr) {
		t.Fatalf("error = %T, want *DeclarationError", err)
	}
	if declErr.Name != "margin-top" || !strings.Contains(declErr.Error(), "NoneType") {
		t.Errorf("error = %s (%v)", declErr.Name, declErr.Error())
	}
}

// ---------------------------------------------------------------------------
// Placeholder node types used by stylesheet/query tests (defined here so the
// first test batch compiles independently).
// ---------------------------------------------------------------------------

type sheetTestRefresh struct {
	layout  bool
	repaint bool
}

type sheetTestNode struct {
	id       string
	classes  []string
	types    []string
	pseudo   map[string]struct{}
	parent   *sheetTestNode
	children []*sheetTestNode

	base   *txcss.Styles
	inline *txcss.Styles
	styles *txcss.RenderStyles

	flags     StylesheetPseudoFlags
	notified  int
	refreshed []sheetTestRefresh

	screen *qTestScreen

	focusable  bool
	focusCount int
	display    bool
	visible    bool
	disabled   bool
	loading    bool

	app *qTestApp

	scrollable bool
	showV      bool
	showH      bool
	sizeV      int
	sizeH      int
	vscroll    *sheetTestNode
	hscroll    *sheetTestNode
	corner     *sheetTestNode

	componentClasses []string
	componentStyles  map[string]*txcss.RenderStyles
	componentFactory func(component string) any

	animator      StylesheetAnimator
	boundAnimator *sheetTestBoundAnimator
}

func newSheetTestNode(id string, classes ...string) *sheetTestNode {
	node := &sheetTestNode{
		id:      id,
		classes: append([]string(nil), classes...),
		types:   []string{"Widget"},
		pseudo:  map[string]struct{}{},
	}
	node.base = txcss.NewStyles()
	node.inline = txcss.NewStyles()
	node.styles = txcss.NewRenderStyles(node, node.base, node.inline)
	return node
}

func (n *sheetTestNode) PythonRepr() string {
	if n == nil {
		return "None"
	}
	if n.id != "" {
		return "<" + n.id + ">"
	}
	return "<node>"
}

func (n *sheetTestNode) PythonStr() string { return n.PythonRepr() }

func (n *sheetTestNode) HasClass(classNames ...string) bool {
	for _, name := range classNames {
		found := false
		for _, existing := range n.classes {
			if existing == name {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (n *sheetTestNode) HasCSSTypeName(name string) bool {
	for _, existing := range n.types {
		if existing == name {
			return true
		}
	}
	return false
}

func (n *sheetTestNode) CSSNodeID() string { return n.id }

func (n *sheetTestNode) HasPseudoClasses(pseudoClasses map[string]struct{}) bool {
	for name := range pseudoClasses {
		if _, ok := n.pseudo[name]; !ok {
			return false
		}
	}
	return true
}

func (n *sheetTestNode) CSSPathNodes() []txcss.SelectorNode {
	var chain []txcss.SelectorNode
	for current := n; current != nil; current = current.parent {
		chain = append(chain, current)
	}
	for left, right := 0, len(chain)-1; left < right; left, right = left+1, right-1 {
		chain[left], chain[right] = chain[right], chain[left]
	}
	return chain
}

func (n *sheetTestNode) ParentNode() any {
	if n.parent == nil {
		return nil
	}
	return n.parent
}

func (n *sheetTestNode) StyleChildren(reverse bool) []any {
	result := make([]any, 0, len(n.children))
	for _, child := range n.children {
		result = append(result, child)
	}
	if reverse {
		for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
			result[left], result[right] = result[right], result[left]
		}
	}
	return result
}

func (n *sheetTestNode) QueryChildren(deep bool) []any {
	if !deep {
		return n.StyleChildren(false)
	}
	var result []any
	var visit func(node *sheetTestNode)
	visit = func(node *sheetTestNode) {
		for _, child := range node.children {
			result = append(result, child)
			visit(child)
		}
	}
	visit(n)
	return result
}

func (n *sheetTestNode) IsWidget() bool { return true }

func (n *sheetTestNode) Styles() *txcss.RenderStyles { return n.styles }
func (n *sheetTestNode) InlineStyles() *txcss.Styles { return n.inline }

func (n *sheetTestNode) Classes() []string {
	return append([]string(nil), n.classes...)
}

func (n *sheetTestNode) CSSTypeNames() []string {
	return append([]string(nil), n.types...)
}

func (n *sheetTestNode) SelectorNames() []string {
	names := []string{"*"}
	for _, className := range n.classes {
		names = append(names, "."+className)
	}
	names = append(names, n.types...)
	if n.id != "" {
		names = append(names, "#"+n.id)
	}
	return names
}

func (n *sheetTestNode) SetPseudoStyleFlags(flags StylesheetPseudoFlags) { n.flags = flags }
func (n *sheetTestNode) NotifyStyleUpdate()                              { n.notified++ }
func (n *sheetTestNode) RefreshNode(layout, repaint bool) {
	n.refreshed = append(n.refreshed, sheetTestRefresh{layout: layout, repaint: repaint})
}

func (n *sheetTestNode) AllowFocus() bool { return n.focusable }
func (n *sheetTestNode) Focus()           { n.focusCount++ }
func (n *sheetTestNode) Screen() any {
	if n.screen == nil {
		return nil
	}
	return n.screen
}

func (n *sheetTestNode) App() any {
	if n.app == nil {
		return nil
	}
	return n.app
}

func (n *sheetTestNode) SetDisplay(value bool)  { n.display = value }
func (n *sheetTestNode) SetVisible(value bool)  { n.visible = value }
func (n *sheetTestNode) SetDisabled(value bool) { n.disabled = value }
func (n *sheetTestNode) SetLoading(value bool)  { n.loading = value }

func (n *sheetTestNode) SetClass(add bool, classNames ...string) {
	if add {
		n.AddClass(classNames...)
	} else {
		n.RemoveClass(classNames...)
	}
}

func (n *sheetTestNode) SetClasses(classes any) {
	switch value := classes.(type) {
	case string:
		n.classes = strings.Fields(value)
	case []string:
		n.classes = append([]string(nil), value...)
	case nil:
		n.classes = nil
	default:
		n.classes = nil
	}
}

func (n *sheetTestNode) AddClass(classNames ...string) {
	for _, name := range classNames {
		if !n.HasClass(name) {
			n.classes = append(n.classes, name)
		}
	}
}

func (n *sheetTestNode) RemoveClass(classNames ...string) {
	for _, name := range classNames {
		for index, existing := range n.classes {
			if existing == name {
				n.classes = append(n.classes[:index], n.classes[index+1:]...)
				break
			}
		}
	}
}

func (n *sheetTestNode) ToggleClass(classNames ...string) {
	for _, name := range classNames {
		if n.HasClass(name) {
			n.RemoveClass(name)
		} else {
			n.AddClass(name)
		}
	}
}

func (n *sheetTestNode) IsScrollable() bool            { return n.scrollable }
func (n *sheetTestNode) ShowVerticalScrollbar() bool   { return n.showV }
func (n *sheetTestNode) ShowHorizontalScrollbar() bool { return n.showH }
func (n *sheetTestNode) ScrollbarSizeVertical() int    { return n.sizeV }
func (n *sheetTestNode) ScrollbarSizeHorizontal() int  { return n.sizeH }
func (n *sheetTestNode) VerticalScrollbar() any        { return n.vscroll }
func (n *sheetTestNode) HorizontalScrollbar() any      { return n.hscroll }
func (n *sheetTestNode) ScrollbarCorner() any          { return n.corner }

func (n *sheetTestNode) GetComponentClasses() []string {
	return append([]string(nil), n.componentClasses...)
}

func (n *sheetTestNode) ComponentStyles() map[string]*txcss.RenderStyles {
	return n.componentStyles
}

func (n *sheetTestNode) NewComponentNode(component string) any {
	if n.componentFactory == nil {
		return nil
	}
	return n.componentFactory(component)
}

func (n *sheetTestNode) StylesheetAnimator() StylesheetAnimator {
	if n.animator == nil {
		return nil
	}
	return n.animator
}

func (n *sheetTestNode) BindStyleAnimator(target *txcss.RenderStyles) txcss.BoundAnimator {
	if n.boundAnimator == nil {
		return nil
	}
	n.boundAnimator.target = target
	return n.boundAnimator
}

type qTestScreen struct {
	focused any
	resets  []qTestFocusReset
}

type qTestFocusReset struct {
	focused  any
	avoiding []any
}

func (s *qTestScreen) FocusedNode() any { return s.focused }
func (s *qTestScreen) ResetFocus(focused any, avoiding []any) {
	s.resets = append(s.resets, qTestFocusReset{focused: focused, avoiding: append([]any(nil), avoiding...)})
	s.focused = nil
}

type qTestPruneCall struct {
	nodes  []any
	parent any
}

type qTestApp struct {
	pruned []qTestPruneCall
}

func (a *qTestApp) Prune(nodes []any, parent any) error {
	a.pruned = append(a.pruned, qTestPruneCall{nodes: append([]any(nil), nodes...), parent: parent})
	return nil
}

type sheetTestAnimateCall struct {
	key     string
	value   any
	options txcss.AnimateOptions
}

type sheetTestAnimator struct {
	beingAnimated map[string]bool
	calls         []sheetTestAnimateCall
}

func (a *sheetTestAnimator) IsBeingAnimated(target *txcss.Styles, key string) bool {
	return a.beingAnimated[key]
}

func (a *sheetTestAnimator) Animate(target *txcss.Styles, key string, value any, options ...txcss.AnimateOption) {
	config := txcss.DefaultAnimateOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	a.calls = append(a.calls, sheetTestAnimateCall{key: key, value: value, options: config})
}

type sheetTestBoundAnimator struct {
	target *txcss.RenderStyles
	calls  []sheetTestAnimateCall
}

func (a *sheetTestBoundAnimator) Animate(attribute string, value any, options txcss.AnimateOptions) {
	a.calls = append(a.calls, sheetTestAnimateCall{key: attribute, value: value, options: options})
}

func mustParseSelectorSets(t *testing.T, selector string) []txcss.SelectorSet {
	t.Helper()
	sets, err := txcss.ParseSelectors(selector)
	if err != nil {
		t.Fatalf("ParseSelectors(%q): %v", selector, err)
	}
	return sets
}

func mustParseStylesheet(t *testing.T, css string) *Stylesheet {
	t.Helper()
	withRealStylesBuilder(t)
	stylesheet := NewStylesheet()
	stylesheet.AddSource(css)
	if err := stylesheet.Parse(); err != nil {
		t.Fatalf("Stylesheet.Parse() error: %v", err)
	}
	return stylesheet
}

func newQuery(t *testing.T, node any, options ...DOMQueryOption) *DOMQuery {
	t.Helper()
	query, err := NewDOMQuery(node, options...)
	if err != nil {
		t.Fatalf("NewDOMQuery: %v", err)
	}
	return query
}

func queryIDs(query *DOMQuery) []string {
	nodes := query.Nodes()
	ids := make([]string, len(nodes))
	for index, node := range nodes {
		ids[index] = node.(*sheetTestNode).id
	}
	return ids
}

func boolPointer(value bool) *bool { return &value }

func TestCSSMatchSelectors(t *testing.T) {
	app := newSheetTestNode("app")
	app.types = []string{"App", "Widget"}
	main := newSheetTestNode("main", "view")
	main.types = []string{"View", "Widget"}
	main.parent = app
	app.children = []*sheetTestNode{main}
	child := newSheetTestNode("child", "float")
	child.types = []string{"Widget"}
	child.parent = main
	main.children = []*sheetTestNode{child}
	child.pseudo = map[string]struct{}{"hover": {}}

	cases := []struct {
		selector string
		node     *sheetTestNode
		want     bool
	}{
		{"*", app, true},
		{"*", child, true},
		{"App", app, true},
		{"App", main, false},
		{"Widget", main, true},
		{".float", child, true},
		{".float", main, false},
		{"#main", main, true},
		{"#main", child, false},
		{"View#main.view", main, true},
		{"App > View", main, true},
		{"App > View", child, false},
		{"App > Widget", main, true},
		{"App > Widget", child, false},
		{"App View", main, true},
		{"App View", child, false},
		{"App .float", child, true},
		{"App > View .float", child, true},
		{"View > .float", child, true},
		{"Widget:hover", child, true},
		{"Widget:focus", child, false},
		{"View:hover", child, false},
		{"#main, #child", main, true},
		{"#main, #child", child, true},
		{"#missing, #child", main, false},
		{"#missing, #child", child, true},
		{"App > View > Widget", child, true},
		{"App > View > View", child, false},
	}
	for _, testCase := range cases {
		sets := mustParseSelectorSets(t, testCase.selector)
		got := txcss.Match(sets, testCase.node)
		if got != testCase.want {
			t.Errorf("Match(%q, %s) = %v, want %v", testCase.selector, testCase.node.id, got, testCase.want)
		}
		// CheckSelectors against the explicit path gives the same answer.
		path := testCase.node.CSSPathNodes()
		wantPath := false
		for _, set := range sets {
			if txcss.CheckSelectors(set.Selectors, path) {
				wantPath = true
				break
			}
		}
		if got != wantPath {
			t.Errorf("CheckSelectors(%q) = %v, Match = %v", testCase.selector, wantPath, got)
		}
	}
	if txcss.CheckSelectors(nil, nil) {
		t.Errorf("CheckSelectors with empty path should be false")
	}
}

func TestStylesheetSourceManagement(t *testing.T) {
	withRealStylesBuilder(t)

	stylesheet := NewStylesheet()
	if len(stylesheet.Source) != 0 {
		t.Fatalf("new stylesheet source = %v", stylesheet.Source)
	}
	rules, err := stylesheet.Rules()
	if err != nil || len(rules) != 0 {
		t.Fatalf("Rules() = (%v, %v)", rules, err)
	}
	rulesMap, err := stylesheet.RulesMap()
	if err != nil || len(rulesMap) != 0 {
		t.Fatalf("RulesMap() = (%v, %v)", rulesMap, err)
	}
	cssText, err := stylesheet.CSS()
	if err != nil || cssText != "" {
		t.Fatalf("CSS() = (%q, %v)", cssText, err)
	}

	location := txcsstypes.CSSLocation{Path: "a.tcss"}
	css := ".a { color: red; }"
	stylesheet.AddSource(css,
		WithSourceReadFrom(location),
		WithSourceIsDefaultCSS(true),
		WithSourceTieBreaker(5),
		WithSourceScope("Label"),
	)
	source, ok := stylesheet.Source[location]
	if !ok {
		t.Fatalf("source missing for %v", location)
	}
	if source.Content != css || !source.IsDefaults || source.TieBreaker != 5 || source.Scope != "Label" {
		t.Errorf("source = %+v", source)
	}
	if !stylesheet.HasSource("a.tcss", "") {
		t.Errorf("HasSource should be true")
	}
	if stylesheet.HasSource("a.tcss", "Other") {
		t.Errorf("HasSource with different class var should be false")
	}

	// Same content with a smaller tie breaker replaces the tie breaker while
	// preserving is_defaults and scope.
	stylesheet.AddSource(css, WithSourceReadFrom(location), WithSourceTieBreaker(2))
	source = stylesheet.Source[location]
	if source.TieBreaker != 2 || !source.IsDefaults || source.Scope != "Label" {
		t.Errorf("after smaller tie breaker source = %+v", source)
	}
	// A larger tie breaker does not replace the existing one.
	stylesheet.AddSource(css, WithSourceReadFrom(location), WithSourceTieBreaker(7))
	if got := stylesheet.Source[location].TieBreaker; got != 2 {
		t.Errorf("tie breaker = %d, want 2", got)
	}
	// Identical add_source does not create a second entry.
	if len(stylesheet.Source) != 1 {
		t.Errorf("source count = %d, want 1", len(stylesheet.Source))
	}
	// Different content overwrites the source.
	stylesheet.AddSource(".b { color: blue; }",
		WithSourceReadFrom(location), WithSourceTieBreaker(9), WithSourceScope("Button"))
	source = stylesheet.Source[location]
	if source.Content != ".b { color: blue; }" || source.TieBreaker != 9 || source.Scope != "Button" || source.IsDefaults {
		t.Errorf("overwritten source = %+v", source)
	}

	// Default read_from uses a deterministic hash in the variable slot.
	stylesheet2 := NewStylesheet()
	stylesheet2.AddSource(".x { color: red; }")
	if len(stylesheet2.Source) != 1 {
		t.Fatalf("default source count = %d", len(stylesheet2.Source))
	}
	for key := range stylesheet2.Source {
		if key.Path != "" || key.Variable == "" {
			t.Errorf("default location = %+v", key)
		}
	}

	// RulesMap indexes every selector name, and pointer entries are shared.
	stylesheet3 := mustParseStylesheet(t, ".a, #id { color: red; } .b { margin: 1; }")
	rulesMap, err = stylesheet3.RulesMap()
	if err != nil {
		t.Fatalf("RulesMap error: %v", err)
	}
	for _, name := range []string{".a", "#id", ".b"} {
		if len(rulesMap[name]) != 1 {
			t.Errorf("rulesMap[%q] len = %d, want 1", name, len(rulesMap[name]))
		}
	}
	if rulesMap[".a"][0] != rulesMap["#id"][0] {
		t.Errorf("rules for selectors of one rule set should share a pointer")
	}

	// CSS output contains both rules.
	cssOut, err := stylesheet3.CSS()
	if err != nil {
		t.Fatalf("CSS error: %v", err)
	}
	if !strings.Contains(cssOut, ".a, #id") || !strings.Contains(cssOut, ".b") || !strings.Contains(cssOut, "#FF0000") {
		t.Errorf("CSS output = %q", cssOut)
	}
}

func TestStylesheetCopyAndVariables(t *testing.T) {
	withRealStylesBuilder(t)

	stylesheet := NewStylesheet(WithStylesheetVariables(map[string]string{"accent": "red"}))
	stylesheet.AddSource("* { color: $accent; width: 10; }")
	if err := stylesheet.Parse(); err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	rules, _ := stylesheet.Rules()
	if len(rules) != 1 {
		t.Fatalf("rules = %d", len(rules))
	}
	if got := rules[0].Styles.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("color = %v, want red", got)
	}

	copied := stylesheet.Copy()
	if len(copied.Source) != 1 {
		t.Errorf("copy source = %v", copied.Source)
	}
	// Python's Stylesheet.copy() does not carry the parsed rules.
	copiedRules, err := copied.Rules()
	if err != nil || len(copiedRules) != 0 {
		t.Errorf("copied Rules() = (%v, %v), want empty", copiedRules, err)
	}
	if err := copied.Parse(); err != nil {
		t.Fatalf("copied Parse error: %v", err)
	}
	copiedRules, _ = copied.Rules()
	if len(copiedRules) != 1 || copiedRules[0].Styles.Color() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("copied parsed rules = %v", copiedRules)
	}
	// Variables are copied, not shared.
	copied.SetVariables(map[string]string{"accent": "blue"})
	if err := copied.Reparse(); err != nil {
		t.Fatalf("copied Reparse error: %v", err)
	}
	if got := copiedRules[0].Styles.Color(); got != txcolor.NewColor(255, 0, 0) {
		// Note: copiedRules points at the old slice; fetch new rules.
		_ = got
	}
	copiedRules, _ = copied.Rules()
	if got := copiedRules[0].Styles.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("copied reparsed color = %v, want blue", got)
	}
	originalRules, _ := stylesheet.Rules()
	if got := originalRules[0].Styles.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("original color changed to %v", got)
	}

	// Reparse original with new variables.
	stylesheet.SetVariables(map[string]string{"accent": "green"})
	if err := stylesheet.Reparse(); err != nil {
		t.Fatalf("Reparse error: %v", err)
	}
	originalRules, _ = stylesheet.Rules()
	if got := originalRules[0].Styles.Color(); got != txcolor.NewColor(0, 128, 0) {
		t.Errorf("original reparsed color = %v, want green", got)
	}

	// Reparse failure keeps the old rules and marks the CSS invalid.
	stylesheet.SetVariables(map[string]string{})
	if err := stylesheet.Reparse(); err == nil {
		t.Fatal("Reparse with missing variable should fail")
	} else if !txcsstokenizer.IsTokenError(err) {
		t.Errorf("Reparse error = %T (%v), want TokenError", err, err)
	}
	originalRules, _ = stylesheet.Rules()
	if got := originalRules[0].Styles.Color(); got != txcolor.NewColor(0, 128, 0) {
		t.Errorf("rules changed after failed Reparse: %v", got)
	}
}

func TestStylesheetReadFiles(t *testing.T) {
	withRealStylesBuilder(t)
	dir := t.TempDir()

	firstPath := filepath.Join(dir, "first.tcss")
	firstContent := ".a {\r\n  color: red;\r\n}\r\n"
	if err := os.WriteFile(firstPath, []byte(firstContent), 0o600); err != nil {
		t.Fatal(err)
	}
	secondPath := filepath.Join(dir, "second.tcss")
	secondContent := ".b { color: blue; }\n"
	if err := os.WriteFile(secondPath, []byte(secondContent), 0o600); err != nil {
		t.Fatal(err)
	}
	invalidPath := filepath.Join(dir, "invalid.tcss")
	if err := os.WriteFile(invalidPath, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}

	stylesheet := NewStylesheet()
	if err := stylesheet.Read(firstPath); err != nil {
		t.Fatalf("Read error: %v", err)
	}
	absolute, err := filepath.Abs(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	source, ok := stylesheet.Source[txcsstypes.CSSLocation{Path: absolute, Variable: ""}]
	if !ok {
		t.Fatalf("source keys = %v, want %q", stylesheet.Source, absolute)
	}
	// Python's text mode normalizes CRLF to LF.
	if strings.Contains(source.Content, "\r") || source.Content != ".a {\n  color: red;\n}\n" {
		t.Errorf("source content = %q", source.Content)
	}
	if !stylesheet.HasSource(absolute, "") {
		t.Errorf("HasSource should find absolute path")
	}
	rules, err := stylesheet.Rules()
	if err != nil || len(rules) != 1 {
		t.Fatalf("Rules() = (%v, %v)", rules, err)
	}
	if got := rules[0].Styles.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("color = %v", got)
	}

	// ReadAll preserves file order.
	stylesheet2 := NewStylesheet()
	if err = stylesheet2.ReadAll(firstPath, secondPath); err != nil {
		t.Fatalf("ReadAll error: %v", err)
	}
	rules, err = stylesheet2.Rules()
	if err != nil || len(rules) != 2 {
		t.Fatalf("ReadAll rules = (%v, %v)", rules, err)
	}
	if rules[0].Selectors() != ".a" || rules[1].Selectors() != ".b" {
		t.Errorf("rule order = %q, %q", rules[0].Selectors(), rules[1].Selectors())
	}

	// Missing file.
	missing := filepath.Join(dir, "missing.tcss")
	err = NewStylesheet().Read(missing)
	if err == nil {
		t.Fatal("Read missing file should fail")
	}
	var stylesheetErr *txcsserrors.StylesheetError
	if !errors.As(err, &stylesheetErr) {
		t.Errorf("missing file error = %T, want *StylesheetError", err)
	}
	if !strings.Contains(err.Error(), "unable to read CSS file") || !strings.Contains(err.Error(), "missing.tcss") {
		t.Errorf("missing file error = %q", err.Error())
	}

	// Invalid UTF-8.
	err = NewStylesheet().Read(invalidPath)
	if err == nil || !strings.Contains(err.Error(), "unable to read CSS file") {
		t.Errorf("invalid UTF-8 error = %v", err)
	}

	// ReadAll stops at the first error.
	stylesheet3 := NewStylesheet()
	err = stylesheet3.ReadAll(firstPath, missing, secondPath)
	if err == nil {
		t.Fatal("ReadAll with missing file should fail")
	}
	if len(stylesheet3.Source) != 1 {
		t.Errorf("ReadAll partial source count = %d, want 1", len(stylesheet3.Source))
	}
}

func TestStylesheetParseErrorsAndRecovery(t *testing.T) {
	withRealStylesBuilder(t)

	stylesheet := NewStylesheet()
	stylesheet.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "test.tcss"}))
	err := stylesheet.Parse()
	if err == nil {
		t.Fatal("Parse should fail")
	}
	var parseError *StylesheetParseError
	if !errors.As(err, &parseError) {
		t.Fatalf("error = %T (%v), want *StylesheetParseError", err, err)
	}
	if parseError.Errors == nil {
		t.Fatal("StylesheetParseError.Errors is nil")
	}
	if parseError.Errors.ErrorCount() != 1 {
		t.Errorf("ErrorCount = %d, want 1", parseError.Errors.ErrorCount())
	}
	if got := parseError.Errors.Summary(); got != "CSS parsing failed: 1 error found in stylesheet" {
		t.Errorf("Summary = %q", got)
	}
	entries := parseError.Errors.Errors()
	if len(entries) != 1 {
		t.Fatalf("Errors() len = %d", len(entries))
	}
	help, ok := entries[0].Message.(*txcss.HelpText)
	if !ok {
		t.Fatalf("error message = %T, want *HelpText", entries[0].Message)
	}
	if help.Summary != "Invalid CSS property 'bad-prop'" {
		t.Errorf("help summary = %q", help.Summary)
	}
	if parseError.Error() != parseError.Errors.Summary() {
		t.Errorf("Error() = %q, want summary %q", parseError.Error(), parseError.Errors.Summary())
	}
	if parseError.Unwrap() == nil {
		t.Errorf("Unwrap() = nil")
	}
	plain := parseError.Errors.PlainText()
	for _, expected := range []string{
		"Error at",
		"test.tcss:1:",
		">    1",
		"Invalid CSS property 'bad-prop'",
		"CSS parsing failed: 1 error found in stylesheet",
	} {
		if !strings.Contains(plain, expected) {
			t.Errorf("PlainText missing %q:\n%s", expected, plain)
		}
	}
	rendered := parseError.Errors.Render(nil, richgeometry.ConsoleOptions{})
	renderedText := segmentsPlainText(rendered)
	if !strings.Contains(renderedText, "CSS parsing failed:") || !strings.Contains(renderedText, "bad-prop") {
		t.Errorf("Render text = %q", renderedText)
	}
	if parseError.Render(nil, richgeometry.ConsoleOptions{}) == nil {
		t.Errorf("StylesheetParseError.Render returned nil")
	}

	// The failed CSS is marked invalid; a second parse skips it.
	rules, err := stylesheet.Rules()
	if err != nil {
		t.Errorf("second Rules() error = %v", err)
	}
	if len(rules) != 0 {
		t.Errorf("second Rules() = %v, want empty", rules)
	}

	// Multiple errors in one rule set.
	multi := NewStylesheet()
	multi.AddSource("* { display: nope; color: nope; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "multi.tcss"}))
	err = multi.Parse()
	if !errors.As(err, &parseError) {
		t.Fatalf("multi error = %T, want StylesheetParseError", err)
	}
	if parseError.Errors.ErrorCount() != 2 {
		t.Errorf("multi ErrorCount = %d, want 2", parseError.Errors.ErrorCount())
	}
	if got := parseError.Errors.Summary(); got != "CSS parsing failed: 2 errors found in stylesheet" {
		t.Errorf("multi Summary = %q", got)
	}
	if len(parseError.Errors.Rules) != 1 || len(parseError.Errors.Rules[0].Errors) != 2 {
		t.Errorf("multi rules/errors = %d/%d", len(parseError.Errors.Rules), len(parseError.Errors.Rules[0].Errors))
	}

	// Invalid CSS is skipped, allowing later sources to parse on retry.
	recovery := NewStylesheet()
	recovery.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad.tcss"}))
	recovery.AddSource("* { color: red; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "good.tcss"}))
	if err = recovery.Parse(); err == nil {
		t.Fatal("first recovery parse should fail")
	}
	rules, err = recovery.Rules()
	if err != nil {
		t.Fatalf("second recovery parse error: %v", err)
	}
	if len(rules) != 1 || rules[0].Styles.Color() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("recovery rules = %v", rules)
	}

	// Token errors propagate rather than being wrapped in StylesheetParseError.
	tokenSheet := NewStylesheet()
	tokenSheet.AddSource("* { color: (); }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "token.tcss"}))
	err = tokenSheet.Parse()
	if err == nil {
		t.Fatal("token parse should fail")
	}
	if !txcsstokenizer.IsTokenError(err) {
		t.Errorf("token error = %T (%v), want TokenError", err, err)
	}
	var notParseError *StylesheetParseError
	if errors.As(err, &notParseError) {
		t.Errorf("token error should not be StylesheetParseError")
	}

	// Unresolved variables are TokenErrors.
	variableSheet := NewStylesheet()
	variableSheet.AddSource("* { color: $missing; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "vars.tcss"}))
	err = variableSheet.Parse()
	if err == nil || !txcsstokenizer.IsTokenError(err) {
		t.Errorf("missing variable error = %T (%v), want TokenError", err, err)
	}
}

func TestStylesheetErrorsDeduplicationAndZero(t *testing.T) {
	token := txcsstokenizer.Token{Name: "token", Value: "x", Location: [2]int{0, 0}, Code: "x { bad: x; }"}
	ruleSet := txcss.RuleSet{Errors: []txcss.RuleError{
		{Token: token, Message: "same"},
		{Token: token, Message: "same"},
		{Token: token, Message: "other"},
	}}
	errs := NewStylesheetErrors([]txcss.RuleSet{ruleSet})
	if errs.ErrorCount() != 2 {
		t.Errorf("ErrorCount = %d, want 2", errs.ErrorCount())
	}
	if got := errs.Summary(); got != "CSS parsing failed: 2 errors found in stylesheet" {
		t.Errorf("Summary = %q", got)
	}
	empty := NewStylesheetErrors(nil)
	if empty.ErrorCount() != 0 {
		t.Errorf("empty ErrorCount = %d", empty.ErrorCount())
	}
	if got := empty.Summary(); got != "CSS parsing failed: 0 errors found in stylesheet" {
		t.Errorf("empty Summary = %q", got)
	}
	if got := empty.PlainText(); !strings.Contains(got, "0 errors found in stylesheet") {
		t.Errorf("empty PlainText = %q", got)
	}
	if errs.Render(nil, richgeometry.ConsoleOptions{}) == nil {
		t.Errorf("Render returned nil")
	}
	if got := errs.String(); got != errs.PlainText() {
		t.Errorf("String() = %q, want PlainText %q", got, errs.PlainText())
	}
	if (*StylesheetErrors)(nil).String() != "" {
		t.Errorf("nil String() should be empty")
	}
	if (*StylesheetErrors)(nil).ErrorCount() != 0 {
		t.Errorf("nil ErrorCount should be 0")
	}
}

func TestStylesheetParseStyle(t *testing.T) {
	visualStyleParserMu.RLock()
	previous := visualStyleParser
	visualStyleParserMu.RUnlock()
	t.Cleanup(func() {
		visualStyleParserMu.Lock()
		visualStyleParser = previous
		visualStyleParserMu.Unlock()
	})

	stylesheet := NewStylesheet()
	// The markup package registers a visual style parser in init; clear it to
	// exercise the "no parser" path, which must fail.
	RegisterVisualStyleParser(nil)
	if _, err := stylesheet.ParseStyle("bold red"); err == nil {
		t.Fatal("ParseStyle without parser should fail")
	}
	// Non-strings are returned unchanged (an already-parsed Style in Python).
	marker := struct{ name string }{"style"}
	if got, err := stylesheet.ParseStyle(marker); err != nil || got != marker {
		t.Errorf("ParseStyle(non-string) = (%v, %v)", got, err)
	}

	calls := 0
	RegisterVisualStyleParser(func(text string) (any, error) {
		calls++
		if text == "bad" {
			return nil, errors.New("bad style")
		}
		return "parsed:" + text, nil
	})
	got, err := stylesheet.ParseStyle("bold red")
	if err != nil || got != "parsed:bold red" {
		t.Errorf("ParseStyle = (%v, %v)", got, err)
	}
	// Cached on the second call.
	if _, err := stylesheet.ParseStyle("bold red"); err != nil {
		t.Errorf("second ParseStyle error: %v", err)
	}
	if calls != 1 {
		t.Errorf("parser calls = %d, want 1", calls)
	}
	if _, err := stylesheet.ParseStyle("bad"); err == nil {
		t.Errorf("ParseStyle error should propagate")
	}
	// SetVariables clears the style parse cache.
	stylesheet.SetVariables(map[string]string{})
	if _, err := stylesheet.ParseStyle("bold red"); err != nil {
		t.Errorf("ParseStyle after SetVariables: %v", err)
	}
	if calls != 3 {
		t.Errorf("parser calls after cache clear = %d, want 3", calls)
	}
}

func TestStylesheetReparseInvalidCssFlag(t *testing.T) {
	withRealStylesBuilder(t)
	stylesheet := NewStylesheet(WithStylesheetVariables(map[string]string{"accent": "red"}))
	stylesheet.AddSource("* { color: $accent; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "a.tcss"}))
	if err := stylesheet.Parse(); err != nil {
		t.Fatal(err)
	}
	// A failed reparse records the CSS as invalid on the original stylesheet.
	stylesheet.SetVariables(map[string]string{})
	if err := stylesheet.Reparse(); err == nil {
		t.Fatal("expected reparse error")
	}
	if _, ok := stylesheet.invalidCSS["* { color: $accent; }"]; !ok {
		t.Errorf("invalidCSS = %v, expected failed CSS", stylesheet.invalidCSS)
	}
}

func linkTestNodes(parent *sheetTestNode, children ...*sheetTestNode) {
	for _, child := range children {
		child.parent = parent
		parent.children = append(parent.children, child)
	}
}

func TestStylesheetApplySpecificity(t *testing.T) {
	withRealStylesBuilder(t)

	// ID beats class.
	node := newSheetTestNode("id", "class")
	stylesheet := mustParseStylesheet(t, "#id { color: red; } .class { color: blue; }")
	if err := stylesheet.Apply(node); err != nil {
		t.Fatalf("Apply error: %v", err)
	}
	if got := node.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("color = %v, want red", got)
	}
	if node.notified != 1 {
		t.Errorf("notified = %d, want 1", node.notified)
	}

	// Default values are untouched.
	node2 := newSheetTestNode("id2")
	stylesheet = mustParseStylesheet(t, "#id2 { color: red; }")
	if err := stylesheet.Apply(node2); err != nil {
		t.Fatal(err)
	}
	if got := node2.base.Margin(); got != (txgeom.Spacing{}) {
		t.Errorf("margin = %v, want zero", got)
	}
	if got := node2.base.BoxSizing(); got != txcsstypes.BoxSizingBorderBox {
		t.Errorf("box sizing = %q", got)
	}

	// Two classes beat one class regardless of source order.
	node3 := newSheetTestNode("", "a", "b", "c")
	stylesheet = mustParseStylesheet(t, ".b.c { background: blue; } .a { background: red; color: lime; }")
	if err := stylesheet.Apply(node3); err != nil {
		t.Fatal(err)
	}
	if got := node3.base.Background(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("background = %v, want blue", got)
	}
	if got := node3.base.Color(); got != txcolor.NewColor(0, 255, 0) {
		t.Errorf("color = %v, want lime", got)
	}

	// Many classes cannot beat an ID.
	node4 := newSheetTestNode("id", "a", "b", "c", "d")
	stylesheet = mustParseStylesheet(t, "#id { color: red; } .a.b.c.d { color: blue; }")
	if err := stylesheet.Apply(node4); err != nil {
		t.Fatal(err)
	}
	if got := node4.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("color = %v, want red", got)
	}

	// Last declaration in a rule set wins.
	node5 := newSheetTestNode("id")
	stylesheet = mustParseStylesheet(t, "#id { color: red; color: blue; }")
	if err := stylesheet.Apply(node5); err != nil {
		t.Fatal(err)
	}
	if got := node5.base.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("color = %v, want blue", got)
	}

	// Duplicate selectors merge.
	node6 := newSheetTestNode("id")
	stylesheet = mustParseStylesheet(t, "#id { color: red; background: lime; } #id { color: blue; }")
	if err := stylesheet.Apply(node6); err != nil {
		t.Fatal(err)
	}
	if got := node6.base.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("color = %v, want blue", got)
	}
	if got := node6.base.Background(); got != txcolor.NewColor(0, 255, 0) {
		t.Errorf("background = %v, want lime", got)
	}

	// Equal specificity: last rule wins.
	node7 := newSheetTestNode("c", "a", "b")
	stylesheet = mustParseStylesheet(t, ".a { background: red; color: lime; } .b { background: blue; }")
	if err := stylesheet.Apply(node7); err != nil {
		t.Fatal(err)
	}
	if got := node7.base.Background(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("background = %v, want blue", got)
	}
	if got := node7.base.Color(); got != txcolor.NewColor(0, 255, 0) {
		t.Errorf("color = %v, want lime", got)
	}

	// Empty rule sets do not crash or notify.
	node8 := newSheetTestNode("", "a", "b")
	stylesheet = mustParseStylesheet(t, ".a {} .b {}")
	if err := stylesheet.Apply(node8); err != nil {
		t.Fatal(err)
	}
	if node8.notified != 0 {
		t.Errorf("empty rulesets notified = %d, want 0", node8.notified)
	}
}

func TestStylesheetApplyUserVsDefaultCss(t *testing.T) {
	withRealStylesBuilder(t)
	stylesheet := NewStylesheet()
	stylesheet.AddSource(".a { color: red; tint: yellow; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "user.tcss"}))
	stylesheet.AddSource(".a { color: blue !important; background: lime; }",
		WithSourceReadFrom(txcsstypes.CSSLocation{Path: "widget.py:MyWidget"}),
		WithSourceIsDefaultCSS(true),
	)
	if err := stylesheet.Parse(); err != nil {
		t.Fatal(err)
	}
	node := newSheetTestNode("", "a")
	if err := stylesheet.Apply(node); err != nil {
		t.Fatal(err)
	}
	if got := node.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("color = %v, want red (user CSS overrides widget DEFAULT_CSS)", got)
	}
	if got := node.base.Background(); got != txcolor.NewColor(0, 255, 0) {
		t.Errorf("background = %v, want lime", got)
	}
	if got := node.base.Tint(); got != txcolor.NewColor(255, 255, 0) {
		t.Errorf("tint = %v, want yellow", got)
	}
}

func TestStylesheetApplyInitialValues(t *testing.T) {
	withRealStylesBuilder(t)

	// A user rule set to initial clears the rule.
	node := newSheetTestNode("n")
	node.base.SetRule("color", txcolor.NewColor(1, 2, 3))
	stylesheet := mustParseStylesheet(t, "* { color: initial; }")
	if err := stylesheet.Apply(node); err != nil {
		t.Fatal(err)
	}
	if node.base.HasRule("color") {
		t.Errorf("color rule should have been cleared, rules = %v", node.base.Rules)
	}
	if got := node.base.Color(); got != txcolor.NewColor(255, 255, 255) {
		t.Errorf("color = %v, want default white", got)
	}

	// Default CSS set to initial applies the default value.
	defaultSheet := NewStylesheet()
	defaultSheet.AddSource("* { color: initial; display: initial; margin: initial; }",
		WithSourceReadFrom(txcsstypes.CSSLocation{Path: "defaults"}),
		WithSourceIsDefaultCSS(true),
	)
	if err := defaultSheet.Parse(); err != nil {
		t.Fatal(err)
	}
	node2 := newSheetTestNode("n2")
	if err := defaultSheet.Apply(node2); err != nil {
		t.Fatal(err)
	}
	if got := node2.base.Color(); got != txcolor.NewColor(255, 255, 255) {
		t.Errorf("default initial color = %v", got)
	}
	if got := node2.base.GetRule("color"); got != any(txcolor.NewColor(255, 255, 255)) {
		t.Errorf("default initial color rule = %#v", got)
	}
	if got := node2.base.Display(); got != txcsstypes.DisplayBlock {
		t.Errorf("default initial display = %v", got)
	}
	if got := node2.base.Margin(); got != (txgeom.Spacing{}) {
		t.Errorf("default initial margin = %v", got)
	}

	// border: initial clears all border edges.
	node3 := newSheetTestNode("n3")
	borderSheet := mustParseStylesheet(t, "* { border: initial; }")
	if err := borderSheet.Apply(node3); err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"border_top", "border_right", "border_bottom", "border_left"} {
		if node3.base.HasRule(edge) {
			t.Errorf("%s should not be set", edge)
		}
	}
}

func TestStylesheetApplyPseudoFlagsAndMatching(t *testing.T) {
	withRealStylesBuilder(t)
	stylesheet := mustParseStylesheet(t, `
		Widget:hover { color: red; }
		Widget:focus-within { color: blue; }
		Widget:first-child { color: green; }
		Widget:odd { color: yellow; }
	`)
	node := newSheetTestNode("n")
	if err := stylesheet.Apply(node); err != nil {
		t.Fatal(err)
	}
	wantFlags := StylesheetPseudoFlags{HasHoverStyle: true, HasFocusWithin: true, HasOrderStyle: true, HasOddOrEven: true}
	if node.flags != wantFlags {
		t.Errorf("flags = %+v, want %+v", node.flags, wantFlags)
	}
	if node.base.HasRule("color") {
		t.Errorf("node without pseudo classes should not match any pseudo rule")
	}

	// A matching pseudo class applies the rule.
	hoverNode := newSheetTestNode("h")
	hoverNode.pseudo = map[string]struct{}{"hover": {}}
	if err := stylesheet.Apply(hoverNode); err != nil {
		t.Fatal(err)
	}
	if got := hoverNode.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("hover color = %v, want red", got)
	}

	// No pseudo rules -> all flags false.
	plainSheet := mustParseStylesheet(t, "Widget { color: red; }")
	plainNode := newSheetTestNode("p")
	if err := plainSheet.Apply(plainNode); err != nil {
		t.Fatal(err)
	}
	if plainNode.flags != (StylesheetPseudoFlags{}) {
		t.Errorf("plain flags = %+v", plainNode.flags)
	}
}

func TestStylesheetApplyCache(t *testing.T) {
	withRealStylesBuilder(t)

	// Same classes share a cache entry.
	stylesheet := mustParseStylesheet(t, ".a { color: red; }")
	node1 := newSheetTestNode("one", "a")
	node2 := newSheetTestNode("two", "a")
	cache := StylesheetCache{}
	if err := stylesheet.Apply(node1, WithApplyCache(cache)); err != nil {
		t.Fatal(err)
	}
	if len(cache) != 1 {
		t.Fatalf("cache len after first = %d, want 1", len(cache))
	}
	if err := stylesheet.Apply(node2, WithApplyCache(cache)); err != nil {
		t.Fatal(err)
	}
	if len(cache) != 1 {
		t.Errorf("cache len after second = %d, want 1", len(cache))
	}
	if node1.base.Color() != txcolor.NewColor(255, 0, 0) || node2.base.Color() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("cached colors = %v, %v", node1.base.Color(), node2.base.Color())
	}

	// IDs are only included in the cache key when a rule exists for the ID.
	idSheet := mustParseStylesheet(t, "#a { color: red; } Widget { background: blue; }")
	idNodeA := newSheetTestNode("a")
	idNodeB := newSheetTestNode("b")
	idCache := StylesheetCache{}
	if err := idSheet.Apply(idNodeA, WithApplyCache(idCache)); err != nil {
		t.Fatal(err)
	}
	if err := idSheet.Apply(idNodeB, WithApplyCache(idCache)); err != nil {
		t.Fatal(err)
	}
	if len(idCache) != 2 {
		t.Errorf("id cache len = %d, want 2", len(idCache))
	}
	if idNodeA.base.Background() != txcolor.NewColor(0, 0, 255) || idNodeB.base.Background() != txcolor.NewColor(0, 0, 255) {
		t.Errorf("backgrounds = %v, %v", idNodeA.base.Background(), idNodeB.base.Background())
	}

	// Pseudo classes that iterate multiple nodes are excluded from the cache.
	excludedSheet := mustParseStylesheet(t, "Widget:first-child { color: red; }")
	excludedNode := newSheetTestNode("excluded")
	excludedCache := StylesheetCache{}
	if err := excludedSheet.Apply(excludedNode, WithApplyCache(excludedCache)); err != nil {
		t.Fatal(err)
	}
	if len(excludedCache) != 0 {
		t.Errorf("excluded pseudo cache len = %d, want 0", len(excludedCache))
	}

	// Cache keys include pseudo classes for other pseudo rules.
	pseudoSheet := mustParseStylesheet(t, "Widget { background: blue; } Widget:hover { color: red; }")
	hoverNode := newSheetTestNode("hover")
	hoverNode.pseudo = map[string]struct{}{"hover": {}}
	plainNode := newSheetTestNode("plain")
	pseudoCache := StylesheetCache{}
	if err := pseudoSheet.Apply(hoverNode, WithApplyCache(pseudoCache)); err != nil {
		t.Fatal(err)
	}
	if err := pseudoSheet.Apply(plainNode, WithApplyCache(pseudoCache)); err != nil {
		t.Fatal(err)
	}
	if len(pseudoCache) != 2 {
		t.Errorf("pseudo cache len = %d, want 2", len(pseudoCache))
	}
}

func TestStylesheetApplyComponentClasses(t *testing.T) {
	withRealStylesBuilder(t)
	stylesheet := mustParseStylesheet(t, ".foo { color: red; }")
	parent := newSheetTestNode("parent")
	parent.componentClasses = []string{"foo"}
	parent.componentStyles = map[string]*txcss.RenderStyles{}
	parent.componentFactory = func(component string) any {
		virtual := newSheetTestNode("", component)
		virtual.parent = parent
		return virtual
	}
	if err := stylesheet.Apply(parent); err != nil {
		t.Fatal(err)
	}
	componentStyles, ok := parent.componentStyles["foo"]
	if !ok || componentStyles == nil {
		t.Fatalf("componentStyles = %v", parent.componentStyles)
	}
	if got := componentStyles.Base().Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("component color = %v, want red", got)
	}
	if len(parent.refreshed) != 1 || parent.refreshed[0] != (sheetTestRefresh{layout: false, repaint: true}) {
		t.Errorf("parent refreshed = %v", parent.refreshed)
	}

	// Re-applying with unchanged component styles does not refresh again and
	// keeps the published component style pointer (no write to the live map).
	if err := stylesheet.Apply(parent); err != nil {
		t.Fatal(err)
	}
	if len(parent.refreshed) != 1 {
		t.Errorf("parent refreshed after second apply = %v", parent.refreshed)
	}
	if got := parent.componentStyles["foo"]; got != componentStyles {
		t.Error("unchanged component styles replaced the existing entry")
	}
}

func TestStylesheetReplaceRules(t *testing.T) {
	stylesheet := NewStylesheet()

	// Non-animated replacement clears old rules and sets new ones.
	node := newSheetTestNode("n")
	node.base.SetRule("color", txcolor.NewColor(255, 0, 0))
	node.base.SetRule("margin", txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1})
	if err := stylesheet.ReplaceRules(node, txcss.RulesMap{"color": txcolor.NewColor(0, 0, 255)}); err != nil {
		t.Fatalf("ReplaceRules error: %v", err)
	}
	if got := node.base.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("color = %v, want blue", got)
	}
	if node.base.HasRule("margin") {
		t.Errorf("margin should have been cleared")
	}
	if node.notified != 1 {
		t.Errorf("notified = %d, want 1", node.notified)
	}

	// Animated replacement with no changes returns early without notifying.
	node2 := newSheetTestNode("n2")
	node2.base.SetRule("color", txcolor.NewColor(255, 0, 0))
	if err := stylesheet.ReplaceRules(node2, txcss.RulesMap{"color": txcolor.NewColor(255, 0, 0)}, true); err != nil {
		t.Fatalf("ReplaceRules animate error: %v", err)
	}
	if node2.notified != 0 {
		t.Errorf("early return notified = %d, want 0", node2.notified)
	}

	// Animated replacement uses the node's StylesheetAnimator.
	transitions := txcss.NewTransitions()
	transitions.Set("color", txcss.NewTransition(1.0, "linear", 0.0))
	node3 := newSheetTestNode("n3")
	node3.base.SetRule("color", txcolor.NewColor(255, 0, 0))
	animator := &sheetTestAnimator{}
	node3.animator = animator
	rules := txcss.RulesMap{"color": txcolor.NewColor(0, 0, 255), "transitions": transitions}
	if err := stylesheet.ReplaceRules(node3, rules, true); err != nil {
		t.Fatalf("ReplaceRules animated error: %v", err)
	}
	if len(animator.calls) != 1 {
		t.Fatalf("animator calls = %d, want 1", len(animator.calls))
	}
	call := animator.calls[0]
	if call.key != "color" || call.value != any(txcolor.NewColor(0, 0, 255)) {
		t.Errorf("animation call = %+v", call)
	}
	if !call.options.HasFinalValue || call.options.FinalValue != any(txcolor.NewColor(0, 0, 255)) {
		t.Errorf("animation final value = %#v", call.options)
	}
	if call.options.Duration == nil || *call.options.Duration != 1.0 || call.options.Delay != 0 || call.options.Easing != "linear" {
		t.Errorf("animation options = %+v", call.options)
	}
	// The animated attribute itself is not assigned directly.
	if got := node3.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("base color = %v, want unchanged red while animating", got)
	}
	if node3.notified != 1 {
		t.Errorf("animated notified = %d, want 1", node3.notified)
	}

	// Animated replacement falls back to RenderStyles.Animate via the bound
	// animator when no StylesheetAnimator is exposed.
	node4 := newSheetTestNode("n4")
	node4.base.SetRule("color", txcolor.NewColor(255, 0, 0))
	bound := &sheetTestBoundAnimator{}
	node4.boundAnimator = bound
	if err := stylesheet.ReplaceRules(node4, rules, true); err != nil {
		t.Fatalf("ReplaceRules bound error: %v", err)
	}
	if len(bound.calls) != 1 {
		t.Fatalf("bound animator calls = %d, want 1", len(bound.calls))
	}
	if bound.calls[0].key != "color" || bound.calls[0].value != any(txcolor.NewColor(0, 0, 255)) {
		t.Errorf("bound animation call = %+v", bound.calls[0])
	}
	if bound.calls[0].options.Duration == nil || *bound.calls[0].options.Duration != 1.0 {
		t.Errorf("bound animation options = %+v", bound.calls[0].options)
	}
	if bound.target != node4.styles {
		t.Errorf("bound animator target = %p, want %p", bound.target, node4.styles)
	}
	if got := node4.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("base color = %v, want unchanged red while animating", got)
	}

	// Without an animator the attribute is assigned directly.
	node5 := newSheetTestNode("n5")
	node5.base.SetRule("color", txcolor.NewColor(255, 0, 0))
	if err := stylesheet.ReplaceRules(node5, rules, true); err != nil {
		t.Fatalf("ReplaceRules no animator error: %v", err)
	}
	if got := node5.base.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("color without animator = %v, want blue", got)
	}

	// A node without styles returns a StyleTypeError.
	if err := stylesheet.ReplaceRules(struct{}{}, txcss.RulesMap{}); err == nil {
		t.Errorf("ReplaceRules without styles should fail")
	} else {
		var typeError *txcsserrors.StyleTypeError
		if !errors.As(err, &typeError) {
			t.Errorf("error = %T, want *StyleTypeError", err)
		}
	}
}

func TestStylesheetUpdateAndScrollbars(t *testing.T) {
	withRealStylesBuilder(t)
	stylesheet := mustParseStylesheet(t, "Widget { color: red; }")
	root := newSheetTestNode("root")
	child := newSheetTestNode("child")
	grandchild := newSheetTestNode("grandchild")
	linkTestNodes(root, child)
	linkTestNodes(child, grandchild)
	if err := stylesheet.Update(root); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	for _, node := range []*sheetTestNode{root, child, grandchild} {
		if got := node.base.Color(); got != txcolor.NewColor(255, 0, 0) {
			t.Errorf("%s color = %v, want red", node.id, got)
		}
		if node.notified != 1 {
			t.Errorf("%s notified = %d, want 1", node.id, node.notified)
		}
	}

	// Scrollbars and corner are styled by UpdateNodes.
	scrollSheet := mustParseStylesheet(t, `
		Widget { background: yellow; }
		VerticalScrollbar { color: red; }
		HorizontalScrollbar { color: green; }
		ScrollbarCorner { color: blue; }
	`)
	scrollable := newSheetTestNode("scrollable")
	scrollable.scrollable = true
	scrollable.showV = true
	scrollable.showH = true
	scrollable.sizeV = 2
	scrollable.sizeH = 3
	vscroll := newSheetTestNode("v")
	vscroll.types = []string{"VerticalScrollbar"}
	hscroll := newSheetTestNode("h")
	hscroll.types = []string{"HorizontalScrollbar"}
	corner := newSheetTestNode("c")
	corner.types = []string{"ScrollbarCorner"}
	scrollable.vscroll = vscroll
	scrollable.hscroll = hscroll
	scrollable.corner = corner
	if err := scrollSheet.UpdateNodes([]any{scrollable}); err != nil {
		t.Fatalf("UpdateNodes error: %v", err)
	}
	if got := scrollable.base.Background(); got != txcolor.NewColor(255, 255, 0) {
		t.Errorf("scrollable background = %v, want yellow", got)
	}
	if got := vscroll.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("vertical scrollbar color = %v, want red", got)
	}
	if got := hscroll.base.Color(); got != txcolor.NewColor(0, 128, 0) {
		t.Errorf("horizontal scrollbar color = %v, want green", got)
	}
	if got := corner.base.Color(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("corner color = %v, want blue", got)
	}

	// Hidden scrollbars are not styled.
	hidden := newSheetTestNode("hidden")
	hidden.scrollable = true
	hidden.showV = false
	hidden.showH = true
	hidden.sizeV = 2
	hidden.sizeH = 0 // size 0 means not shown
	hiddenV := newSheetTestNode("hv")
	hiddenV.types = []string{"VerticalScrollbar"}
	hiddenH := newSheetTestNode("hh")
	hiddenH.types = []string{"HorizontalScrollbar"}
	hidden.vscroll = hiddenV
	hidden.hscroll = hiddenH
	if err := scrollSheet.UpdateNodes([]any{hidden}); err != nil {
		t.Fatal(err)
	}
	if hiddenV.base.HasRule("color") || hiddenH.base.HasRule("color") {
		t.Errorf("hidden scrollbars should not have been styled: %v %v", hiddenV.base.Rules, hiddenH.base.Rules)
	}
}

func buildQueryTestTree() (*sheetTestNode, map[string]*sheetTestNode) {
	root := newSheetTestNode("root")
	root.types = []string{"App", "Widget"}
	main := newSheetTestNode("main", "view")
	main.types = []string{"View", "Widget"}
	help := newSheetTestNode("help", "view")
	help.types = []string{"View2", "View", "Widget"}
	widget1 := newSheetTestNode("widget1")
	widget2 := newSheetTestNode("widget2")
	sidebar := newSheetTestNode("sidebar", "float")
	sub := newSheetTestNode("sub", "-subview")
	sub.types = []string{"View", "Widget"}
	tooltip := newSheetTestNode("tooltip", "float", "transient")
	markdown := newSheetTestNode("markdown")
	helpbar := newSheetTestNode("helpbar", "float")

	linkTestNodes(root, main, help)
	linkTestNodes(main, widget1, widget2, sidebar, sub)
	linkTestNodes(sub, tooltip)
	linkTestNodes(help, markdown, helpbar)

	root.screen = &qTestScreen{}
	root.app = &qTestApp{}

	nodes := map[string]*sheetTestNode{
		"root": root, "main": main, "help": help,
		"widget1": widget1, "widget2": widget2, "sidebar": sidebar,
		"sub": sub, "tooltip": tooltip, "markdown": markdown, "helpbar": helpbar,
	}
	return root, nodes
}

func TestDOMQueryFiltering(t *testing.T) {
	root, _ := buildQueryTestTree()

	cases := []struct {
		name    string
		node    *sheetTestNode
		options []DOMQueryOption
		want    []string
	}{
		{name: "direct children", node: root, options: []DOMQueryOption{WithQueryDeep(false)}, want: []string{"main", "help"}},
		{name: "direct children universal", node: root, options: []DOMQueryOption{WithQueryDeep(false), WithQueryFilter("*")}, want: []string{"main", "help"}},
		{name: "direct children id", node: root, options: []DOMQueryOption{WithQueryDeep(false), WithQueryFilter("#help")}, want: []string{"help"}},
		{name: "direct children class", node: root, options: []DOMQueryOption{WithQueryDeep(false), WithQueryFilter(".float")}, want: nil},
		{name: "unknown type", node: root, options: []DOMQueryOption{WithQueryFilter("Frob")}, want: nil},
		{name: "unknown class", node: root, options: []DOMQueryOption{WithQueryFilter(".frob")}, want: nil},
		{name: "unknown id", node: root, options: []DOMQueryOption{WithQueryFilter("#frob")}, want: nil},
		{name: "root excluded", node: root, options: []DOMQueryOption{WithQueryFilter("App")}, want: nil},
		{name: "id", node: root, options: []DOMQueryOption{WithQueryFilter("#main")}, want: []string{"main"}},
		{name: "type and id", node: root, options: []DOMQueryOption{WithQueryFilter("View#main")}, want: []string{"main"}},
		{name: "subclass type and id", node: root, options: []DOMQueryOption{WithQueryFilter("View2#help")}, want: []string{"help"}},
		{name: "widget1", node: root, options: []DOMQueryOption{WithQueryFilter("#widget1")}, want: []string{"widget1"}},
		{name: "id case sensitive", node: root, options: []DOMQueryOption{WithQueryFilter("#Widget1")}, want: nil},
		{name: "class query", node: root, options: []DOMQueryOption{WithQueryFilter("Widget.float")}, want: []string{"sidebar", "tooltip", "helpbar"}},
		{name: "multi class", node: root, options: []DOMQueryOption{WithQueryFilter("Widget.float.transient")}, want: []string{"tooltip"}},
		{name: "child combinator", node: root, options: []DOMQueryOption{WithQueryFilter("App > View")}, want: []string{"main", "help"}},
		{name: "child combinator id", node: root, options: []DOMQueryOption{WithQueryFilter("App > View#help")}, want: []string{"help"}},
		{name: "child then descendant", node: root, options: []DOMQueryOption{WithQueryFilter("App > View#main .float")}, want: []string{"sidebar", "tooltip"}},
		{name: "view child view", node: root, options: []DOMQueryOption{WithQueryFilter("View > View")}, want: []string{"sub"}},
		{name: "help descendants", node: root, options: []DOMQueryOption{WithQueryFilter("#help *")}, want: []string{"markdown", "helpbar"}},
		{name: "main descendants", node: root, options: []DOMQueryOption{WithQueryFilter("#main *")}, want: []string{"widget1", "widget2", "sidebar", "sub", "tooltip"}},
		{name: "view all", node: root, options: []DOMQueryOption{WithQueryFilter("View")}, want: []string{"main", "sub", "help"}},
		{name: "selector list", node: root, options: []DOMQueryOption{WithQueryFilter("#widget1, #widget2")}, want: []string{"widget1", "widget2"}},
		{name: "selector list with spaces", node: root, options: []DOMQueryOption{WithQueryFilter("#widget1 , #widget2")}, want: []string{"widget1", "widget2"}},
		{name: "selector list excludes root", node: root, options: []DOMQueryOption{WithQueryFilter("#widget1, #widget2, App")}, want: []string{"widget1", "widget2"}},
		{name: "empty filter matches nothing", node: root, options: []DOMQueryOption{WithQueryFilter("")}, want: nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			query := newQuery(t, testCase.node, testCase.options...)
			got := queryIDs(query)
			if len(got) == 0 && len(testCase.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("ids = %v, want %v", got, testCase.want)
			}
		})
	}

	// Direct children of a nested node.
	mainNode := mustFindNode(root, "main")
	query := newQuery(t, mainNode, WithQueryDeep(false), WithQueryFilter(".float"))
	if got := queryIDs(query); !reflect.DeepEqual(got, []string{"sidebar"}) {
		t.Errorf("main direct .float = %v", got)
	}

	// Empty exclude matches nothing (so excludes nothing).
	all := newQuery(t, root, WithQueryFilter("Widget.float"), WithQueryExclude(""))
	if got := queryIDs(all); !reflect.DeepEqual(got, []string{"sidebar", "tooltip", "helpbar"}) {
		t.Errorf("empty exclude result = %v", got)
	}
}

func mustFindNode(root *sheetTestNode, id string) *sheetTestNode {
	if root.id == id {
		return root
	}
	for _, child := range root.children {
		if found := mustFindNode(child, id); found != nil {
			return found
		}
	}
	return nil
}

func TestDOMQueryFilterExcludeChaining(t *testing.T) {
	root, _ := buildQueryTestTree()
	query := newQuery(t, root, WithQueryFilter("Widget"))
	if got := query.Len(); got != 9 {
		t.Fatalf("Widget len = %d, want 9", got)
	}
	filtered, err := query.Filter(".float")
	if err != nil {
		t.Fatal(err)
	}
	if got := queryIDs(filtered); !reflect.DeepEqual(got, []string{"sidebar", "tooltip", "helpbar"}) {
		t.Errorf("filtered = %v", got)
	}
	// Parent filters are copied into the new query.
	if filtered.QueryExpression() != "Widget AND .float" {
		t.Errorf("query expression = %q", filtered.QueryExpression())
	}
	excluded, err := filtered.Exclude("#tooltip")
	if err != nil {
		t.Fatal(err)
	}
	if got := queryIDs(excluded); !reflect.DeepEqual(got, []string{"sidebar", "helpbar"}) {
		t.Errorf("excluded = %v", got)
	}
	if excluded.ExcludeExpression() != "#tooltip" {
		t.Errorf("exclude expression = %q", excluded.ExcludeExpression())
	}
	// Multiple excludes are ORed.
	excluded2, err := excluded.Exclude("#sidebar")
	if err != nil {
		t.Fatal(err)
	}
	if got := queryIDs(excluded2); !reflect.DeepEqual(got, []string{"helpbar"}) {
		t.Errorf("excluded2 = %v", got)
	}
	if excluded2.ExcludeExpression() != "#tooltip OR #sidebar" {
		t.Errorf("exclude expression = %q", excluded2.ExcludeExpression())
	}
	// Excluding a non-matching selector leaves the result unchanged.
	unchanged, err := query.Exclude("#sub")
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Len() != 8 {
		t.Errorf("excluding #sub len = %d, want 8", unchanged.Len())
	}
	// Original query is unaffected by derived queries.
	if query.Len() != 9 || len(query.filters) != 1 || len(query.excludes) != 0 {
		t.Errorf("original query mutated: len=%d filters=%d excludes=%d", query.Len(), len(query.filters), len(query.excludes))
	}
}

func TestDOMQueryIterationAndAccessors(t *testing.T) {
	root, nodes := buildQueryTestTree()
	query := newQuery(t, root, WithQueryFilter("Widget.float"))
	want := []string{"sidebar", "tooltip", "helpbar"}
	if got := queryIDs(query); !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	if query.Len() != 3 || query.IsEmpty() || !query.Bool() {
		t.Errorf("Len=%d IsEmpty=%v Bool=%v", query.Len(), query.IsEmpty(), query.Bool())
	}

	var all []string
	for node := range query.All() {
		all = append(all, node.(*sheetTestNode).id)
	}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("All = %v", all)
	}
	var iterIDs []string
	for node := range query.Iter() {
		iterIDs = append(iterIDs, node.(*sheetTestNode).id)
	}
	if !reflect.DeepEqual(iterIDs, want) {
		t.Errorf("Iter = %v", iterIDs)
	}
	var reversed []string
	for node := range query.Reverse() {
		reversed = append(reversed, node.(*sheetTestNode).id)
	}
	if !reflect.DeepEqual(reversed, []string{"helpbar", "tooltip", "sidebar"}) {
		t.Errorf("Reverse = %v", reversed)
	}
	var filtered []string
	for node := range query.Results(QueryTypeOf[*sheetTestNode]()) {
		filtered = append(filtered, node.(*sheetTestNode).id)
	}
	if !reflect.DeepEqual(filtered, want) {
		t.Errorf("Results(*sheetTestNode) = %v", filtered)
	}
	var none []any
	for node := range query.Results(QueryTypeOf[string]()) {
		none = append(none, node)
	}
	if len(none) != 0 {
		t.Errorf("Results(string) = %v", none)
	}

	if got := query.At(0); got != nodes["sidebar"] {
		t.Errorf("At(0) = %v", got)
	}
	if got := query.At(-1); got != nodes["helpbar"] {
		t.Errorf("At(-1) = %v", got)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("At out of range should panic")
			}
		}()
		_ = query.At(3)
	}()

	if got := query.Slice(0, 2); !reflect.DeepEqual(got, []any{nodes["sidebar"], nodes["tooltip"]}) {
		t.Errorf("Slice(0,2) = %v", got)
	}
	if got := query.Slice(-2, 10); !reflect.DeepEqual(got, []any{nodes["tooltip"], nodes["helpbar"]}) {
		t.Errorf("Slice(-2,10) = %v", got)
	}
	if got := query.Slice(2, 1); len(got) != 0 {
		t.Errorf("Slice(2,1) = %v", got)
	}
	if got := query.Slice(-10, 2); !reflect.DeepEqual(got, []any{nodes["sidebar"], nodes["tooltip"]}) {
		t.Errorf("Slice(-10,2) = %v", got)
	}

	// Nodes returns a copy.
	copied := query.Nodes()
	copied[0] = nil
	if got := query.Nodes()[0]; got != nodes["sidebar"] {
		t.Errorf("Nodes() exposed internal slice")
	}

	// Empty query accessors.
	empty := newQuery(t, root, WithQueryFilter(".no_such"))
	if empty.Len() != 0 || !empty.IsEmpty() || empty.Bool() {
		t.Errorf("empty Len=%d IsEmpty=%v Bool=%v", empty.Len(), empty.IsEmpty(), empty.Bool())
	}
	if got := empty.Slice(0, 10); len(got) != 0 {
		t.Errorf("empty Slice = %v", got)
	}

	// Results are cached until the query is recreated.
	query.Nodes()
	sidebar := nodes["sidebar"]
	sidebar.RemoveClass("float")
	if query.Len() != 3 {
		t.Errorf("cached query len = %d, want 3", query.Len())
	}
	if got := newQuery(t, root, WithQueryFilter("Widget.float")).Len(); got != 2 {
		t.Errorf("new query len = %d, want 2", got)
	}
}

func TestDOMQueryFirstLastOnlyOne(t *testing.T) {
	root, nodes := buildQueryTestTree()
	query := newQuery(t, root, WithQueryFilter("Widget.float"))
	first, err := query.First()
	if err != nil || first != nodes["sidebar"] {
		t.Errorf("First = (%v, %v)", first, err)
	}
	firstTyped, err := query.First(QueryTypeOf[*sheetTestNode]())
	if err != nil || firstTyped != nodes["sidebar"] {
		t.Errorf("First(typed) = (%v, %v)", firstTyped, err)
	}
	last, err := query.Last()
	if err != nil || last != nodes["helpbar"] {
		t.Errorf("Last = (%v, %v)", last, err)
	}
	lastTyped, err := query.Last(QueryTypeOf[*sheetTestNode]())
	if err != nil || lastTyped != nodes["helpbar"] {
		t.Errorf("Last(typed) = (%v, %v)", lastTyped, err)
	}

	if _, err = query.OnlyOne(); err == nil {
		t.Errorf("OnlyOne with multiple matches should fail")
	} else {
		var tooMany *TooManyMatches
		if !errors.As(err, &tooMany) {
			t.Errorf("OnlyOne error = %T, want *TooManyMatches", err)
		}
		if err.Error() != "Call to only_one resulted in more than one matched node" {
			t.Errorf("OnlyOne error = %q", err.Error())
		}
	}
	one := newQuery(t, root, WithQueryFilter("#sidebar"))
	only, err := one.OnlyOne()
	if err != nil || only != nodes["sidebar"] {
		t.Errorf("OnlyOne = (%v, %v)", only, err)
	}
	onlyTyped, err := one.OnlyOne(QueryTypeOf[*sheetTestNode]())
	if err != nil || onlyTyped != nodes["sidebar"] {
		t.Errorf("OnlyOne(typed) = (%v, %v)", onlyTyped, err)
	}

	noMatches := newQuery(t, root, WithQueryFilter(".no_such_class"))
	_, err = noMatches.First()
	if err == nil {
		t.Fatal("First with no matches should fail")
	}
	var noMatch *NoMatches
	if !errors.As(err, &noMatch) {
		t.Errorf("First error = %T, want *NoMatches", err)
	}
	if err.Error() != "No nodes match <DOMQuery query='.no_such_class'> on <root>" {
		t.Errorf("First no-match error = %q", err.Error())
	}
	var queryErr *QueryError
	if !errors.As(err, &queryErr) {
		t.Errorf("First error should unwrap to *QueryError")
	}

	_, err = noMatches.Last()
	if err == nil {
		t.Fatal("Last with no matches should fail")
	}
	if !errors.As(err, &noMatch) {
		t.Errorf("Last error = %T, want *NoMatches", err)
	}
	if err.Error() != "No nodes match <DOMQuery query='.no_such_class'> on dom<root>" {
		t.Errorf("Last no-match error = %q", err.Error())
	}

	_, err = noMatches.OnlyOne()
	if err == nil {
		t.Fatal("OnlyOne with no matches should fail")
	}
	if !errors.As(err, &noMatch) {
		t.Errorf("OnlyOne no-match error = %T, want *NoMatches", err)
	}

	_, err = query.First(QueryTypeOf[string]())
	if err == nil {
		t.Fatal("First wrong type should fail")
	}
	var wrongType *WrongType
	if !errors.As(err, &wrongType) {
		t.Errorf("First wrong type error = %T, want *WrongType", err)
	}
	if err.Error() != "Query value is the wrong type; expected type 'string', found <sidebar>" {
		t.Errorf("First wrong type error = %q", err.Error())
	}
	_, err = query.Last(QueryTypeOf[string]())
	if !errors.As(err, &wrongType) {
		t.Errorf("Last wrong type error = %T, want *WrongType", err)
	}
	if err.Error() != "Query value is the wrong type; expected type 'string', found <helpbar>" {
		t.Errorf("Last wrong type error = %q", err.Error())
	}
	if !errors.As(err, &queryErr) {
		t.Errorf("WrongType error should unwrap to *QueryError")
	}
}

func TestDOMQueryErrorTypes(t *testing.T) {
	base := NewQueryError("base message")
	if base.Error() != "base message" {
		t.Errorf("QueryError.Error() = %q", base.Error())
	}
	var nilBase *QueryError
	if nilBase.Error() != "" {
		t.Errorf("nil QueryError.Error() = %q", nilBase.Error())
	}
	constructors := []struct {
		name string
		err  error
		kind string
	}{
		{"InvalidQueryFormat", NewInvalidQueryFormat("invalid"), "invalid"},
		{"NoMatches", NewNoMatches("missing"), "missing"},
		{"TooManyMatches", NewTooManyMatches("too many"), "too many"},
		{"WrongType", NewWrongType("wrong"), "wrong"},
	}
	for _, tc := range constructors {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Error() != tc.kind {
				t.Errorf("Error() = %q, want %q", tc.err.Error(), tc.kind)
			}
			var baseErr *QueryError
			if !errors.As(tc.err, &baseErr) {
				t.Errorf("%s should unwrap to *QueryError", tc.name)
			}
			if !errors.Is(tc.err, tc.err) {
				t.Errorf("%s should equal itself", tc.name)
			}
		})
	}
	if (*InvalidQueryFormat)(nil).Unwrap() != nil || (*NoMatches)(nil).Unwrap() != nil ||
		(*TooManyMatches)(nil).Unwrap() != nil || (*WrongType)(nil).Unwrap() != nil {
		t.Errorf("nil query error Unwrap should return nil")
	}
}

func TestDOMQueryRepr(t *testing.T) {
	root, _ := buildQueryTestTree()
	cases := []struct {
		name    string
		options []DOMQueryOption
		want    string
	}{
		{name: "empty", options: nil, want: "<DOMQuery >"},
		{name: "filter", options: []DOMQueryOption{WithQueryFilter(".a")}, want: "<DOMQuery query='.a'>"},
		{name: "filter list", options: []DOMQueryOption{WithQueryFilter(".a, .b")}, want: "<DOMQuery query='.a,.b'>"},
		{name: "filter and exclude", options: []DOMQueryOption{WithQueryFilter(".a"), WithQueryExclude(".b")}, want: "<DOMQuery query='.a' exclude='.b'>"},
		{name: "exclude", options: []DOMQueryOption{WithQueryExclude(".b")}, want: "<DOMQuery exclude='.b'>"},
		{name: "empty filter", options: []DOMQueryOption{WithQueryFilter("")}, want: "<DOMQuery query=''>"},
		{name: "empty exclude", options: []DOMQueryOption{WithQueryExclude("")}, want: "<DOMQuery exclude=''>"},
		{name: "empty filter and exclude", options: []DOMQueryOption{WithQueryFilter(""), WithQueryExclude("")}, want: "<DOMQuery query='' exclude=''>"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			query := newQuery(t, root, testCase.options...)
			if got := query.Repr(); got != testCase.want {
				t.Errorf("Repr() = %q, want %q", got, testCase.want)
			}
			if got := query.String(); got != testCase.want {
				t.Errorf("String() = %q, want %q", got, testCase.want)
			}
			if got := query.PythonRepr(); got != testCase.want {
				t.Errorf("PythonRepr() = %q, want %q", got, testCase.want)
			}
		})
	}
	query := newQuery(t, root, WithQueryFilter(".a"))
	query2, err := query.Filter(".b")
	if err != nil {
		t.Fatal(err)
	}
	if got := query2.Repr(); got != "<DOMQuery query='.a AND .b'>" {
		t.Errorf("chained filter repr = %q", got)
	}
	query3, err := query2.Exclude(".c")
	if err != nil {
		t.Fatal(err)
	}
	query4, err := query3.Exclude(".d")
	if err != nil {
		t.Fatal(err)
	}
	if got := query4.Repr(); got != "<DOMQuery query='.a AND .b' exclude='.c OR .d'>" {
		t.Errorf("chained exclude repr = %q", got)
	}
}

func TestDOMQueryInvalidFormat(t *testing.T) {
	root, _ := buildQueryTestTree()
	cases := []struct {
		name    string
		options []DOMQueryOption
		want    string
	}{
		{name: "filter bad identifier", options: []DOMQueryOption{WithQueryFilter("foo_bar")}, want: "Unable to parse filter 'foo_bar' as query"},
		{name: "filter number", options: []DOMQueryOption{WithQueryFilter("1")}, want: "Unable to parse filter '1' as query"},
		{name: "filter bad id", options: []DOMQueryOption{WithQueryFilter("#3")}, want: "Unable to parse filter '#3' as query"},
		// Upstream bug: exclude errors mention the filter (None when absent).
		{name: "exclude only mentions filter", options: []DOMQueryOption{WithQueryExclude("#2")}, want: "Unable to parse filter None as query"},
		{name: "filter and bad exclude mentions filter", options: []DOMQueryOption{WithQueryFilter(".a"), WithQueryExclude("#2")}, want: "Unable to parse filter '.a' as query"},
		{name: "both bad reports filter", options: []DOMQueryOption{WithQueryFilter("#3"), WithQueryExclude("#2")}, want: "Unable to parse filter '#3' as query"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewDOMQuery(root, testCase.options...)
			if err == nil {
				t.Fatalf("expected error")
			}
			var invalid *InvalidQueryFormat
			if !errors.As(err, &invalid) {
				t.Fatalf("error = %T (%v), want *InvalidQueryFormat", err, err)
			}
			if err.Error() != testCase.want {
				t.Errorf("error = %q, want %q", err.Error(), testCase.want)
			}
			var queryErr *QueryError
			if !errors.As(err, &queryErr) {
				t.Errorf("error should unwrap to *QueryError")
			}
		})
	}

	query := newQuery(t, root)
	if _, err := query.Filter("foo_bar"); err == nil {
		t.Errorf("Filter invalid should fail")
	} else {
		var invalid *InvalidQueryFormat
		if !errors.As(err, &invalid) {
			t.Errorf("Filter error = %T, want *InvalidQueryFormat", err)
		}
	}
	if _, err := query.Exclude("#2"); err == nil {
		t.Errorf("Exclude invalid should fail")
	} else if err.Error() != "Unable to parse filter None as query" {
		t.Errorf("Exclude error = %q", err.Error())
	}
}

func TestDOMQueryClasses(t *testing.T) {
	root, nodes := buildQueryTestTree()
	query := newQuery(t, root, WithQueryFilter("Widget.float"))
	sidebar, tooltip, helpbar := nodes["sidebar"], nodes["tooltip"], nodes["helpbar"]

	if got := query.SetClasses("foo bar"); got != query {
		t.Errorf("SetClasses should return self")
	}
	for _, node := range []*sheetTestNode{sidebar, tooltip, helpbar} {
		if !node.HasClass("foo", "bar") || node.HasClass("float") {
			t.Errorf("%s classes = %v", node.id, node.classes)
		}
	}
	if got := newQuery(t, root, WithQueryFilter(".foo")).Len(); got != 3 {
		t.Errorf(".foo len = %d", got)
	}
	if got := newQuery(t, root, WithQueryFilter(".bar")).Len(); got != 3 {
		t.Errorf(".bar len = %d", got)
	}
	if got := newQuery(t, root, WithQueryFilter(".float")).Len(); got != 0 {
		t.Errorf(".float len after SetClasses = %d", got)
	}

	query.SetClasses("")
	for _, node := range []*sheetTestNode{sidebar, tooltip, helpbar} {
		if len(node.classes) != 0 {
			t.Errorf("%s classes after empty string = %v", node.id, node.classes)
		}
	}
	query.SetClasses("foo bar")
	query.SetClasses([]string{})
	for _, node := range []*sheetTestNode{sidebar, tooltip, helpbar} {
		if len(node.classes) != 0 {
			t.Errorf("%s classes after empty slice = %v", node.id, node.classes)
		}
	}

	query.SetClasses("a")
	query.AddClass("b", "c")
	if !sidebar.HasClass("a", "b", "c") {
		t.Errorf("AddClass classes = %v", sidebar.classes)
	}
	query.RemoveClass("b")
	if sidebar.HasClass("b") || !sidebar.HasClass("a", "c") {
		t.Errorf("RemoveClass classes = %v", sidebar.classes)
	}
	query.SetClass(true, "d")
	query.SetClass(false, "a")
	if !sidebar.HasClass("c", "d") || sidebar.HasClass("a") {
		t.Errorf("SetClass classes = %v", sidebar.classes)
	}
	query.ToggleClass("d", "e")
	if sidebar.HasClass("d") || !sidebar.HasClass("e") {
		t.Errorf("ToggleClass classes = %v", sidebar.classes)
	}
	query.ToggleClass("e")
	if sidebar.HasClass("e") {
		t.Errorf("ToggleClass second classes = %v", sidebar.classes)
	}

	// Chaining returns the query itself.
	if query.AddClass("x") != query || query.RemoveClass("x") != query || query.ToggleClass("x") != query ||
		query.SetClass(true, "x") != query || query.SetClasses("") != query {
		t.Errorf("class methods should return self")
	}
}

type qFieldClassNode struct {
	Classes map[string]struct{}
}

func TestDOMQueryClassFieldFallback(t *testing.T) {
	node := &qFieldClassNode{Classes: map[string]struct{}{"a": {}}}
	querySetClass(node, true, "b", "c")
	for _, name := range []string{"a", "b", "c"} {
		if _, ok := node.Classes[name]; !ok {
			t.Errorf("missing class %q in %v", name, node.Classes)
		}
	}
	querySetClass(node, false, "b")
	if _, ok := node.Classes["b"]; ok {
		t.Errorf("class b not removed: %v", node.Classes)
	}
	if queryCallStringMethod(node, "AddClass", []string{"x"}) {
		t.Errorf("queryCallStringMethod unexpectedly found AddClass on qFieldClassNode")
	}
	queryMutateClasses(node, "toggle", false, []string{"a", "d"})
	if _, ok := node.Classes["a"]; ok {
		t.Errorf("class a not toggled off: %v", node.Classes)
	}
	if _, ok := node.Classes["d"]; !ok {
		t.Errorf("class d not toggled on: %v", node.Classes)
	}
	queryMutateClasses(node, "set", false, []string{"only"})
	if len(node.Classes) != 1 {
		t.Errorf("classes after set = %v", node.Classes)
	}
	if _, ok := node.Classes["only"]; !ok {
		t.Errorf("classes after set = %v", node.Classes)
	}
}

func TestDOMQuerySetStyles(t *testing.T) {
	withRealStylesBuilder(t)
	root, nodes := buildQueryTestTree()
	sidebar := nodes["sidebar"]
	query := newQuery(t, root, WithQueryFilter("#sidebar"))

	if _, err := query.SetStyles("color: red; background: blue;"); err != nil {
		t.Fatalf("SetStyles error: %v", err)
	}
	if got := sidebar.inline.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("inline color = %v, want red", got)
	}
	if got := sidebar.inline.Background(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("inline background = %v, want blue", got)
	}
	if sidebar.base.HasRule("color") || sidebar.base.HasRule("background") {
		t.Errorf("base styles should not be modified: %v", sidebar.base.Rules)
	}
	if len(sidebar.refreshed) == 0 || sidebar.refreshed[len(sidebar.refreshed)-1] != (sheetTestRefresh{layout: true, repaint: true}) {
		t.Errorf("refresh events = %v", sidebar.refreshed)
	}

	// Keyword style updates (Python's **update_styles) plus empty CSS.
	if _, err := query.SetStyles("", map[string]any{"color": "green"}); err != nil {
		t.Fatalf("SetStyles update error: %v", err)
	}
	if got := sidebar.inline.Color(); got != txcolor.NewColor(0, 128, 0) {
		t.Errorf("inline color after update = %v, want green", got)
	}
	if got := sidebar.inline.Background(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("inline background should be preserved, got %v", got)
	}

	if _, err := query.UpdateStyles(map[string]any{"background": "red"}); err != nil {
		t.Fatalf("UpdateStyles error: %v", err)
	}
	if got := sidebar.inline.Background(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("inline background after UpdateStyles = %v, want red", got)
	}
	if _, err := query.UpdateStyles(map[string]any{"not_a_rule": 1}); err == nil {
		t.Errorf("UpdateStyles with unknown property should fail")
	}

	// Invalid CSS raises a DeclarationError before modifying styles.
	_, err := query.SetStyles("random-rule: 1fr;")
	if err == nil {
		t.Fatal("SetStyles invalid CSS should fail")
	}
	var declErr *txcsserrors.DeclarationError
	if !errors.As(err, &declErr) {
		t.Errorf("SetStyles error = %T, want *DeclarationError", err)
	}

	// Nil query is a no-op.
	var nilQuery *DOMQuery
	if got, err := nilQuery.SetStyles("color: red;"); got != nil || err != nil {
		t.Errorf("nil SetStyles = (%v, %v)", got, err)
	}

	if err := querySetStyleProperty(struct{}{}, "color", "red"); err == nil {
		t.Errorf("querySetStyleProperty without styles should fail")
	} else {
		var typeErr *txcsserrors.StyleTypeError
		if !errors.As(err, &typeErr) {
			t.Errorf("error = %T, want *StyleTypeError", err)
		}
	}
}

func TestDOMQueryRefreshFocusBlurSet(t *testing.T) {
	root, nodes := buildQueryTestTree()
	sidebar, tooltip, helpbar := nodes["sidebar"], nodes["tooltip"], nodes["helpbar"]

	// Refresh defaults.
	query := newQuery(t, root, WithQueryFilter("#sidebar"))
	query.Refresh()
	if len(sidebar.refreshed) != 1 || sidebar.refreshed[0] != (sheetTestRefresh{layout: false, repaint: true}) {
		t.Errorf("Refresh default events = %v", sidebar.refreshed)
	}
	query.Refresh(WithQueryRefreshRepaint(false), WithQueryRefreshLayout(true), WithQueryRefreshRecompose(true))
	if len(sidebar.refreshed) != 2 || sidebar.refreshed[1] != (sheetTestRefresh{layout: true, repaint: false}) {
		t.Errorf("Refresh custom events = %v", sidebar.refreshed)
	}
	query.RefreshWith(false, true, true)
	if len(sidebar.refreshed) != 3 || sidebar.refreshed[2] != (sheetTestRefresh{layout: true, repaint: false}) {
		t.Errorf("RefreshWith events = %v", sidebar.refreshed)
	}

	// Focus focuses the first focusable matching node.
	floatQuery := newQuery(t, root, WithQueryFilter(".float"))
	floatQuery.Focus()
	if sidebar.focusCount != 0 || tooltip.focusCount != 0 || helpbar.focusCount != 0 {
		t.Errorf("focus counts with no focusable nodes = %d,%d,%d", sidebar.focusCount, tooltip.focusCount, helpbar.focusCount)
	}
	sidebar.focusable = true
	tooltip.focusable = true
	floatQuery.Focus()
	if sidebar.focusCount != 1 || tooltip.focusCount != 0 {
		t.Errorf("focus counts = %d,%d", sidebar.focusCount, tooltip.focusCount)
	}
	sidebar.focusable = false
	floatQuery.Focus()
	if tooltip.focusCount != 1 {
		t.Errorf("tooltip focus count = %d, want 1", tooltip.focusCount)
	}

	// Blur resets focus on the screen when the focused node is in the query.
	screen := root.screen
	screen.focused = tooltip
	floatQuery.Blur()
	if len(screen.resets) != 1 {
		t.Fatalf("blur resets = %v", screen.resets)
	}
	reset := screen.resets[0]
	if reset.focused != tooltip {
		t.Errorf("reset focused = %v", reset.focused)
	}
	if !reflect.DeepEqual(reset.avoiding, []any{sidebar, tooltip, helpbar}) {
		t.Errorf("reset avoiding = %v", reset.avoiding)
	}
	if screen.focused != nil {
		t.Errorf("screen focused should be nil after reset")
	}
	// Not focused / focused not in query / nil screen do nothing.
	screen.focused = nodes["main"]
	floatQuery.Blur()
	if len(screen.resets) != 1 {
		t.Errorf("blur with focused not in query added reset")
	}
	screen.focused = nil
	floatQuery.Blur()
	if len(screen.resets) != 1 {
		t.Errorf("blur with nil focused added reset")
	}
	root.screen = nil
	floatQuery.Blur()
	root.screen = screen

	// Set common attributes.
	setQuery := newQuery(t, root, WithQueryFilter("#sidebar"))
	setQuery.Set(QuerySetOptions{
		Display:  boolPointer(true),
		Visible:  boolPointer(false),
		Disabled: boolPointer(true),
		Loading:  boolPointer(false),
	})
	if !sidebar.display || sidebar.visible || !sidebar.disabled || sidebar.loading {
		t.Errorf("Set attributes = display=%v visible=%v disabled=%v loading=%v", sidebar.display, sidebar.visible, sidebar.disabled, sidebar.loading)
	}
	setQuery.Set(QuerySetOptions{Display: boolPointer(false)})
	if sidebar.display || !sidebar.disabled || sidebar.visible {
		t.Errorf("partial Set changed other attributes: %+v", sidebar)
	}
}

func TestDOMQueryRemove(t *testing.T) {
	root, nodes := buildQueryTestTree()
	sidebar := nodes["sidebar"]
	app := root.app
	query := newQuery(t, root, WithQueryFilter("#sidebar"))
	if err := query.Remove(); err != nil {
		t.Fatalf("Remove error: %v", err)
	}
	if len(app.pruned) != 1 {
		t.Fatalf("pruned = %v", app.pruned)
	}
	if !reflect.DeepEqual(app.pruned[0].nodes, []any{sidebar}) || app.pruned[0].parent != any(root) {
		t.Errorf("prune call = %+v", app.pruned[0])
	}

	// No app -> QueryError.
	orphan := newSheetTestNode("orphan")
	orphanQuery := newQuery(t, orphan)
	if err := orphanQuery.Remove(); err == nil {
		t.Errorf("Remove without app should fail")
	} else {
		var queryErr *QueryError
		if !errors.As(err, &queryErr) {
			t.Errorf("Remove error = %T, want *QueryError", err)
		}
	}

	// RemoveContext uses the active app in the context.
	root2, _ := buildQueryTestTree()
	root2.app = nil
	app2 := &qTestApp{}
	ctx := txappctx.WithActiveApp(context.Background(), app2)
	query2 := newQuery(t, root2, WithQueryFilter("#helpbar"))
	if err := query2.RemoveContext(ctx); err != nil {
		t.Fatalf("RemoveContext error: %v", err)
	}
	if len(app2.pruned) != 1 || len(app2.pruned[0].nodes) != 1 {
		t.Errorf("RemoveContext pruned = %+v", app2.pruned)
	}
	if app2.pruned[0].parent != any(root2) {
		t.Errorf("RemoveContext parent = %v", app2.pruned[0].parent)
	}
	if err := query2.RemoveContext(context.Background()); err == nil {
		t.Errorf("RemoveContext without active app should fail")
	} else {
		var noApp *txappctx.NoActiveAppError
		if !errors.As(err, &noApp) {
			t.Errorf("RemoveContext error = %T, want *NoActiveAppError", err)
		}
	}
}

func TestDOMQueryNilAndEdgeCases(t *testing.T) {
	var nilQuery *DOMQuery
	if nilQuery.Node() != nil || nilQuery.Deep() || nilQuery.Len() != 0 || !nilQuery.IsEmpty() || nilQuery.Bool() {
		t.Errorf("nil query accessors unexpected")
	}
	if nilQuery.Nodes() != nil {
		t.Errorf("nil Nodes() = %v", nilQuery.Nodes())
	}
	if nilQuery.Repr() != "<DOMQuery >" {
		t.Errorf("nil Repr() = %q", nilQuery.Repr())
	}
	if got := nilQuery.Slice(0, 2); got != nil {
		t.Errorf("nil Slice = %v", got)
	}
	if got := nilQuery.Refresh(); got != nil {
		t.Errorf("nil Refresh = %v", got)
	}
	if got := nilQuery.Focus(); got != nil {
		t.Errorf("nil Focus = %v", got)
	}
	if got := nilQuery.Blur(); got != nil {
		t.Errorf("nil Blur = %v", got)
	}
	if got := nilQuery.Set(QuerySetOptions{}); got != nil {
		t.Errorf("nil Set = %v", got)
	}
	if got := nilQuery.SetClass(true, "x"); got != nil {
		t.Errorf("nil SetClass = %v", got)
	}
	if got := nilQuery.SetClasses("x"); got != nil {
		t.Errorf("nil SetClasses = %v", got)
	}
	if got := nilQuery.AddClass("x"); got != nil {
		t.Errorf("nil AddClass = %v", got)
	}
	if got := nilQuery.RemoveClass("x"); got != nil {
		t.Errorf("nil RemoveClass = %v", got)
	}
	if got := nilQuery.ToggleClass("x"); got != nil {
		t.Errorf("nil ToggleClass = %v", got)
	}
	if err := nilQuery.Remove(); err != nil {
		t.Errorf("nil Remove = %v", err)
	}
	if err := nilQuery.RemoveContext(context.Background()); err != nil {
		t.Errorf("nil RemoveContext = %v", err)
	}
	if _, err := nilQuery.Filter(".a"); err == nil {
		t.Errorf("nil Filter should fail")
	}
	if _, err := nilQuery.Exclude(".a"); err == nil {
		t.Errorf("nil Exclude should fail")
	}
	if got := QueryTypeOf[*sheetTestNode](); got != reflect.TypeOf((*sheetTestNode)(nil)) {
		t.Errorf("QueryTypeOf = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Reflection / fallback hook tests
// ---------------------------------------------------------------------------

type matchReflectNode struct {
	id       string
	types    []string
	parent   *matchReflectNode
	children []*matchReflectNode
}

func (n *matchReflectNode) HasClass(...string) bool { return false }
func (n *matchReflectNode) HasCSSTypeName(name string) bool {
	for _, existing := range n.types {
		if existing == name {
			return true
		}
	}
	return false
}
func (n *matchReflectNode) CSSNodeID() string                         { return n.id }
func (n *matchReflectNode) HasPseudoClasses(map[string]struct{}) bool { return true }
func (n *matchReflectNode) CSSPathNodes() []*matchReflectNode {
	var chain []*matchReflectNode
	for current := n; current != nil; current = current.parent {
		chain = append(chain, current)
	}
	for left, right := 0, len(chain)-1; left < right; left, right = left+1, right-1 {
		chain[left], chain[right] = chain[right], chain[left]
	}
	return chain
}

type matchParentNode struct {
	id     string
	types  []string
	parent *matchParentNode
}

func (n *matchParentNode) HasClass(...string) bool { return false }
func (n *matchParentNode) HasCSSTypeName(name string) bool {
	for _, existing := range n.types {
		if existing == name {
			return true
		}
	}
	return false
}
func (n *matchParentNode) CSSNodeID() string                         { return n.id }
func (n *matchParentNode) HasPseudoClasses(map[string]struct{}) bool { return true }
func (n *matchParentNode) Parent() *matchParentNode                  { return n.parent }

func TestCSSMatchReflectionFallbacks(t *testing.T) {
	// CSSPathNodes returning a concrete slice type is handled via reflection.
	root := &matchReflectNode{id: "root", types: []string{"App", "Widget"}}
	child := &matchReflectNode{id: "child", types: []string{"Widget"}, parent: root}
	root.children = []*matchReflectNode{child}
	if !txcss.Match(mustParseSelectorSets(t, "App > Widget"), child) {
		t.Errorf("reflection CSSPathNodes match failed")
	}
	if txcss.Match(mustParseSelectorSets(t, "App > Widget"), root) {
		t.Errorf("root should not match App > Widget")
	}

	// Parent() returning a concrete pointer type is handled via reflection.
	parentRoot := &matchParentNode{id: "root", types: []string{"App", "Widget"}}
	parentChild := &matchParentNode{id: "child", types: []string{"Widget"}, parent: parentRoot}
	if !txcss.Match(mustParseSelectorSets(t, "App > Widget"), parentChild) {
		t.Errorf("reflection Parent() match failed")
	}
	if !txcss.Match(mustParseSelectorSets(t, "App Widget"), parentChild) {
		t.Errorf("reflection Parent() descendant match failed")
	}
	if got := txcss.CssNodeParent(parentChild); got != any(parentRoot) {
		t.Errorf("cssNodeParent = %v", got)
	}
}

type matchPathAnyNode struct{ path []any }

func (n *matchPathAnyNode) CSSPathNodes() []any { return n.path }

type matchNonComparableValue struct{ values []int }

func (n matchNonComparableValue) HasClass(...string) bool                   { return false }
func (n matchNonComparableValue) HasCSSTypeName(string) bool                { return true }
func (n matchNonComparableValue) CSSNodeID() string                         { return "" }
func (n matchNonComparableValue) HasPseudoClasses(map[string]struct{}) bool { return true }

func TestCSSMatchPathFallbacks(t *testing.T) {
	if got := txcss.CssPathNodes(nil); got != nil {
		t.Errorf("nil path = %v", got)
	}
	if got := txcss.CssPathNodes(struct{}{}); len(got) != 0 {
		t.Errorf("struct path = %v", got)
	}

	root := &matchReflectNode{id: "root", types: []string{"App", "Widget"}}
	child := &matchReflectNode{id: "child", types: []string{"Widget"}, parent: root}
	provider := &matchPathAnyNode{path: []any{root, child}}
	if got := txcss.CssPathNodes(provider); len(got) != 2 || got[1] != child {
		t.Errorf("CSSPathNodes []any = %v", got)
	}
	if !txcss.Match(mustParseSelectorSets(t, "App > Widget"), provider) {
		t.Errorf("CSSPathNodes []any provider should match App > Widget")
	}
	badProvider := &matchPathAnyNode{path: []any{root, "not a selector node"}}
	if got := txcss.CssPathNodes(badProvider); got != nil {
		t.Errorf("bad CSSPathNodes []any = %v", got)
	}
	if txcss.Match(mustParseSelectorSets(t, "App"), badProvider) {
		t.Errorf("bad provider should not match")
	}
	if txcss.Match(mustParseSelectorSets(t, "App"), struct{}{}) {
		t.Errorf("struct should not match")
	}

	if !txcss.SelectorNodeSame(nil, nil) || txcss.SelectorNodeSame(root, nil) || txcss.SelectorNodeSame(nil, child) {
		t.Errorf("selectorNodeSame nil handling failed")
	}
	if txcss.SelectorNodeSame(root, child) {
		t.Errorf("selectorNodeSame different nodes should be false")
	}
	if !txcss.SelectorNodeSame(root, root) {
		t.Errorf("selectorNodeSame identical pointer should be true")
	}
	if txcss.SelectorNodeSame(root, &matchParentNode{}) {
		t.Errorf("selectorNodeSame different types should be false")
	}
	nonComparable := matchNonComparableValue{values: []int{1}}
	if txcss.SelectorNodeSame(nonComparable, nonComparable) {
		t.Errorf("selectorNodeSame non-comparable value should be false")
	}
}

type qWalkListNode struct {
	id       string
	parent   *qWalkListNode
	children []*qWalkListNode
}

func (n *qWalkListNode) HasClass(...string) bool                   { return false }
func (n *qWalkListNode) HasCSSTypeName(string) bool                { return true }
func (n *qWalkListNode) CSSNodeID() string                         { return n.id }
func (n *qWalkListNode) HasPseudoClasses(map[string]struct{}) bool { return true }
func (n *qWalkListNode) Parent() *qWalkListNode                    { return n.parent }
func (n *qWalkListNode) WalkChildren(withSelf, reverse bool) []any {
	var result []any
	var visit func(*qWalkListNode)
	visit = func(node *qWalkListNode) {
		for _, child := range node.children {
			result = append(result, child)
			visit(child)
		}
	}
	if withSelf {
		result = append(result, n)
	}
	visit(n)
	if withSelf {
		// Move self to the front (matching walk_children(with_self=True)).
		copy(result[1:], result[:len(result)-1])
		result[0] = n
	}
	return result
}

type qWalkIterNode struct {
	id       string
	parent   *qWalkIterNode
	children []*qWalkIterNode
}

func (n *qWalkIterNode) HasClass(...string) bool                   { return false }
func (n *qWalkIterNode) HasCSSTypeName(string) bool                { return true }
func (n *qWalkIterNode) CSSNodeID() string                         { return n.id }
func (n *qWalkIterNode) HasPseudoClasses(map[string]struct{}) bool { return true }
func (n *qWalkIterNode) Parent() *qWalkIterNode                    { return n.parent }
func (n *qWalkIterNode) WalkChildren(withSelf, reverse bool) iter.Seq[any] {
	return func(yield func(any) bool) {
		var visit func(*qWalkIterNode) bool
		visit = func(node *qWalkIterNode) bool {
			for _, child := range node.children {
				if !yield(child) {
					return false
				}
				if !visit(child) {
					return false
				}
			}
			return true
		}
		if withSelf && !yield(n) {
			return
		}
		visit(n)
	}
}

type qChildrenReflectNode struct {
	id       string
	parent   *qChildrenReflectNode
	children []*qChildrenReflectNode
}

func (n *qChildrenReflectNode) HasClass(...string) bool                   { return false }
func (n *qChildrenReflectNode) HasCSSTypeName(string) bool                { return true }
func (n *qChildrenReflectNode) CSSNodeID() string                         { return n.id }
func (n *qChildrenReflectNode) HasPseudoClasses(map[string]struct{}) bool { return true }
func (n *qChildrenReflectNode) Parent() *qChildrenReflectNode             { return n.parent }
func (n *qChildrenReflectNode) QueryChildren(deep bool) []*qChildrenReflectNode {
	if !deep {
		return append([]*qChildrenReflectNode(nil), n.children...)
	}
	var result []*qChildrenReflectNode
	var visit func(*qChildrenReflectNode)
	visit = func(node *qChildrenReflectNode) {
		for _, child := range node.children {
			result = append(result, child)
			visit(child)
		}
	}
	visit(n)
	return result
}

func TestDOMQueryWalkChildrenFallbacks(t *testing.T) {
	// WalkChildren returning []any.
	root := &qWalkListNode{id: "root"}
	a := &qWalkListNode{id: "a", parent: root}
	b := &qWalkListNode{id: "b", parent: root}
	c := &qWalkListNode{id: "c", parent: a}
	root.children = []*qWalkListNode{a, b}
	a.children = []*qWalkListNode{c}

	deep := newQuery(t, root, WithQueryFilter("*"))
	deepIDs := make([]string, 0, len(deep.Nodes()))
	for _, node := range deep.Nodes() {
		deepIDs = append(deepIDs, node.(*qWalkListNode).id)
	}
	if !reflect.DeepEqual(deepIDs, []string{"a", "c", "b"}) {
		t.Errorf("walk deep ids = %v, want [a c b]", deepIDs)
	}
	shallow := newQuery(t, root, WithQueryDeep(false), WithQueryFilter("*"))
	shallowIDs := make([]string, 0, len(shallow.Nodes()))
	for _, node := range shallow.Nodes() {
		shallowIDs = append(shallowIDs, node.(*qWalkListNode).id)
	}
	if !reflect.DeepEqual(shallowIDs, []string{"a", "b"}) {
		t.Errorf("walk shallow ids = %v, want [a b]", shallowIDs)
	}
	if got := newQuery(t, root, WithQueryDeep(false), WithQueryFilter("#c")).Len(); got != 0 {
		t.Errorf("shallow #c len = %d, want 0", got)
	}

	// WalkChildren returning iter.Seq[any].
	iterRoot := &qWalkIterNode{id: "root"}
	iterA := &qWalkIterNode{id: "a", parent: iterRoot}
	iterB := &qWalkIterNode{id: "b", parent: iterRoot}
	iterC := &qWalkIterNode{id: "c", parent: iterA}
	iterRoot.children = []*qWalkIterNode{iterA, iterB}
	iterA.children = []*qWalkIterNode{iterC}
	iterQuery := newQuery(t, iterRoot, WithQueryFilter("*"))
	iterIDs := make([]string, 0, len(iterQuery.Nodes()))
	for _, node := range iterQuery.Nodes() {
		iterIDs = append(iterIDs, node.(*qWalkIterNode).id)
	}
	if !reflect.DeepEqual(iterIDs, []string{"a", "c", "b"}) {
		t.Errorf("iter walk ids = %v, want [a c b]", iterIDs)
	}

	// QueryChildren returning a concrete slice type is invoked via reflection.
	reflectRoot := &qChildrenReflectNode{id: "root"}
	reflectA := &qChildrenReflectNode{id: "a", parent: reflectRoot}
	reflectB := &qChildrenReflectNode{id: "b", parent: reflectRoot}
	reflectC := &qChildrenReflectNode{id: "c", parent: reflectA}
	reflectRoot.children = []*qChildrenReflectNode{reflectA, reflectB}
	reflectA.children = []*qChildrenReflectNode{reflectC}
	reflectQuery := newQuery(t, reflectRoot, WithQueryFilter("*"))
	reflectIDs := make([]string, 0, len(reflectQuery.Nodes()))
	for _, node := range reflectQuery.Nodes() {
		reflectIDs = append(reflectIDs, node.(*qChildrenReflectNode).id)
	}
	if !reflect.DeepEqual(reflectIDs, []string{"a", "c", "b"}) {
		t.Errorf("reflection QueryChildren ids = %v, want [a c b]", reflectIDs)
	}
	shallowReflect := newQuery(t, reflectRoot, WithQueryDeep(false), WithQueryFilter("*"))
	if got := len(shallowReflect.Nodes()); got != 2 {
		t.Errorf("reflection shallow len = %d, want 2", got)
	}
}

type qRefreshReflectNode struct {
	repaint, layout, recompose bool
	called                     int
}

func (n *qRefreshReflectNode) Refresh(repaint, layout, recompose bool) {
	n.repaint, n.layout, n.recompose = repaint, layout, recompose
	n.called++
}

type qSetFieldNode struct {
	Display  bool
	Visible  bool
	Disabled bool
	Loading  bool
}

type qScreenFieldNode struct {
	Focused any
}

type qNodeScreenField struct {
	Screen any
}

func TestDOMQueryReflectionHooks(t *testing.T) {
	refreshNode := &qRefreshReflectNode{}
	queryRefreshNode(refreshNode, true, false, true)
	if refreshNode.called != 1 || !refreshNode.repaint || refreshNode.layout || !refreshNode.recompose {
		t.Errorf("reflection refresh = %+v", refreshNode)
	}
	queryRefreshNode(nil, true, false, true)

	fieldNode := &qSetFieldNode{}
	querySetBoolAttribute(fieldNode, "Display", true)
	querySetBoolAttribute(fieldNode, "Visible", false)
	querySetBoolAttribute(fieldNode, "Disabled", true)
	querySetBoolAttribute(fieldNode, "Loading", true)
	if !fieldNode.Display || fieldNode.Visible || !fieldNode.Disabled || !fieldNode.Loading {
		t.Errorf("field set attributes = %+v", fieldNode)
	}
	querySetBoolAttribute(nil, "Display", true)
	querySetBoolAttribute(&struct{}{}, "Display", true)

	focused := &qSetFieldNode{}
	screenField := &qScreenFieldNode{Focused: focused}
	if got := queryScreenFocused(screenField); got != focused {
		t.Errorf("queryScreenFocused field = %v", got)
	}
	if got := queryScreenFocused(&struct{}{}); got != nil {
		t.Errorf("queryScreenFocused missing field = %v", got)
	}
	if got := queryNodeScreen(&qNodeScreenField{Screen: screenField}); got != screenField {
		t.Errorf("queryNodeScreen field = %v", got)
	}
	if got := queryNodeScreen(&struct{}{}); got != nil {
		t.Errorf("queryNodeScreen missing field = %v", got)
	}
	if got := queryNodeApp(&struct{}{}); got != nil {
		t.Errorf("queryNodeApp missing field = %v", got)
	}
}

type selectorFallbackNode struct {
	inner *sheetTestNode
}

func (n *selectorFallbackNode) HasClass(classNames ...string) bool {
	return n.inner.HasClass(classNames...)
}
func (n *selectorFallbackNode) HasCSSTypeName(name string) bool {
	return n.inner.HasCSSTypeName(name)
}
func (n *selectorFallbackNode) CSSNodeID() string { return n.inner.CSSNodeID() }
func (n *selectorFallbackNode) HasPseudoClasses(pseudo map[string]struct{}) bool {
	return n.inner.HasPseudoClasses(pseudo)
}
func (n *selectorFallbackNode) CSSPathNodes() []txcss.SelectorNode { return []txcss.SelectorNode{n} }
func (n *selectorFallbackNode) ParentNode() any                    { return nil }
func (n *selectorFallbackNode) Classes() []string                  { return n.inner.Classes() }
func (n *selectorFallbackNode) CSSTypeName() string                { return "Widget" }
func (n *selectorFallbackNode) Styles() *txcss.RenderStyles        { return n.inner.Styles() }
func (n *selectorFallbackNode) InlineStyles() *txcss.Styles        { return n.inner.InlineStyles() }
func (n *selectorFallbackNode) NotifyStyleUpdate()                 { n.inner.NotifyStyleUpdate() }
func (n *selectorFallbackNode) SetPseudoStyleFlags(flags StylesheetPseudoFlags) {
	n.inner.SetPseudoStyleFlags(flags)
}

func TestStylesheetSelectorNameFallbacks(t *testing.T) {
	withRealStylesBuilder(t)
	inner := newSheetTestNode("id", "cls")
	node := &selectorFallbackNode{inner: inner}
	stylesheet := mustParseStylesheet(t, `
		#id { color: red; }
		.cls { background: blue; }
		Widget { margin: 1; }
	`)
	cache := StylesheetCache{}
	if err := stylesheet.Apply(node, WithApplyCache(cache)); err != nil {
		t.Fatalf("Apply error: %v", err)
	}
	if got := inner.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("color = %v, want red", got)
	}
	if got := inner.base.Background(); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("background = %v, want blue", got)
	}
	if got := inner.base.Margin(); got != (txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}) {
		t.Errorf("margin = %v", got)
	}
	if len(cache) != 1 {
		t.Errorf("fallback cache len = %d, want 1", len(cache))
	}
}

type styleFieldNode struct {
	Styles *txcss.RenderStyles
}

type baseStylesMethodNode struct {
	Base *txcss.Styles
}

func (n *baseStylesMethodNode) BaseStyles() *txcss.Styles { return n.Base }

func TestStylesheetRenderStylesFallbacks(t *testing.T) {
	base := txcss.NewStyles()
	render := txcss.NewRenderStyles(nil, base, nil)
	fieldNode := &styleFieldNode{Styles: render}
	gotRender, gotBase, ok := stylesheetNodeRenderStyles(fieldNode)
	if !ok || gotRender != render || gotBase != base {
		t.Errorf("field Styles lookup = (%v, %v, %v)", gotRender, gotBase, ok)
	}
	baseNode := &baseStylesMethodNode{Base: base}
	gotRender, gotBase, ok = stylesheetNodeRenderStyles(baseNode)
	if !ok || gotRender == nil || gotBase != base {
		t.Errorf("BaseStyles lookup = (%v, %v, %v)", gotRender, gotBase, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(&struct{ Base *txcss.Styles }{Base: base}); ok {
		t.Errorf("unexpected lookup for unrelated struct")
	}
	if _, _, ok := stylesheetNodeRenderStyles(nil); ok {
		t.Errorf("nil lookup should fail")
	}
	var nilNode *styleFieldNode
	if _, _, ok := stylesheetNodeRenderStyles(nilNode); ok {
		t.Errorf("nil pointer lookup should fail")
	}
}

type stylesheetWalkNode struct {
	*sheetTestNode
	walkNodes []any
}

func (n *stylesheetWalkNode) WalkChildren(withSelf, reverse bool) []any {
	return append([]any(nil), n.walkNodes...)
}

func TestStylesheetWalkChildrenAndComponentFactory(t *testing.T) {
	withRealStylesBuilder(t)

	// WalkChildren hook is used by Update.
	rootInner := newSheetTestNode("root")
	childInner := newSheetTestNode("child")
	rootWalk := &stylesheetWalkNode{sheetTestNode: rootInner, walkNodes: []any{rootInner, childInner}}
	stylesheet := mustParseStylesheet(t, "Widget { color: red; }")
	if err := stylesheet.Update(rootWalk); err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if rootInner.base.Color() != txcolor.NewColor(255, 0, 0) || childInner.base.Color() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("walk update colors = %v, %v", rootInner.base.Color(), childInner.base.Color())
	}

	// Component class virtual node factory registered globally.
	previousFactory := stylesheetComponentFactory
	RegisterStylesheetComponentNodeFactory(func(parent any, component string) any {
		virtual := newSheetTestNode("", component)
		if parentNode, ok := parent.(*sheetTestNode); ok {
			virtual.parent = parentNode
		}
		return virtual
	})
	t.Cleanup(func() { RegisterStylesheetComponentNodeFactory(previousFactory) })

	componentSheet := mustParseStylesheet(t, ".bar { color: green; }")
	parent := newSheetTestNode("parent")
	parent.componentClasses = []string{"bar"}
	parent.componentStyles = map[string]*txcss.RenderStyles{}
	// NewComponentNode returns nil because componentFactory is nil; the
	// registered global factory should be used.
	if err := componentSheet.Apply(parent); err != nil {
		t.Fatalf("component Apply error: %v", err)
	}
	if parent.componentStyles["bar"] == nil || parent.componentStyles["bar"].Base().Color() != txcolor.NewColor(0, 128, 0) {
		t.Errorf("component styles = %v", parent.componentStyles)
	}
}

func TestCssSourceConstructors(t *testing.T) {
	source := NewCssSource("css", true)
	if source.Content != "css" || !source.IsDefaults || source.TieBreaker != 0 || source.Scope != "" {
		t.Errorf("default CssSource = %+v", source)
	}
	source = NewCssSource("css", false, WithCssSourceTieBreaker(7), WithCssSourceScope("Label"))
	if source.TieBreaker != 7 || source.Scope != "Label" {
		t.Errorf("option CssSource = %+v", source)
	}
}

type qValuesNode struct{ values []any }

func (n *qValuesNode) Values() []any { return n.values }

type qItemsNode struct{ items []any }

func (n *qItemsNode) Items() iter.Seq[any] {
	return func(yield func(any) bool) {
		for _, item := range n.items {
			if !yield(item) {
				return
			}
		}
	}
}

type qAllNode struct{ items []any }

func (n *qAllNode) All() []any { return n.items }

type qBadValuesNode struct{}

func (n *qBadValuesNode) Values() int { return 0 }

type qNamedBool bool

type qConvertibleChildNode struct{ kids []any }

func (n *qConvertibleChildNode) QueryChildren(deep qNamedBool) []any { return n.kids }

type qWrongArityChildNode struct{}

func (n *qWrongArityChildNode) QueryChildren(deep bool, extra bool) []any { return nil }

type qInconvertibleChildNode struct{}

func (n *qInconvertibleChildNode) QueryChildren(deep int) []any { return nil }

type qWalkOneBoolNode struct{ nodes []any }

func (n *qWalkOneBoolNode) WalkChildren(withSelf bool) []any { return n.nodes }

type qWalkBadArgsNode struct{}

func (n *qWalkBadArgsNode) WalkChildren(a, b int) []any { return nil }

type qWalkThreeArgsNode struct{}

func (n *qWalkThreeArgsNode) WalkChildren(a, b, c bool) []any { return nil }

type qNonWidgetNode struct{}

func (n *qNonWidgetNode) IsWidget() bool { return false }

type qNonWidgetNodeFlag struct{}

func (n *qNonWidgetNodeFlag) IsWidgetNode() bool { return false }

type qDirectChildrenNode struct{ kids []any }

func (n *qDirectChildrenNode) DirectChildren() []any { return n.kids }

type qChildNodesNode struct{ kids []any }

func (n *qChildNodesNode) ChildNodes() []any { return n.kids }

type qChildrenNode struct{ kids []any }

func (n *qChildrenNode) Children() []any { return n.kids }

type qWalkNoParentNode struct{ nodes []any }

func (n *qWalkNoParentNode) WalkChildren(withSelf, reverse bool) []any { return n.nodes }

type qStyleChildNode struct{ parent any }

func (n *qStyleChildNode) Parent() any { return n.parent }

type qWalkWithParentNode struct{ nodes []any }

func (n *qWalkWithParentNode) WalkChildren(withSelf, reverse bool) []any { return n.nodes }

type qStyleChildrenOnlyNode struct{ nodes []any }

func (n *qStyleChildrenOnlyNode) StyleChildren(reverse bool) []any {
	if reverse {
		result := append([]any(nil), n.nodes...)
		for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
			result[left], result[right] = result[right], result[left]
		}
		return result
	}
	return n.nodes
}

func TestDOMQueryCollectionAndTraversalFallbacks(t *testing.T) {
	// queryReflectNodes accepts slices, iter.Seq values and collections
	// exposing Values/Items/Nodes/All.
	sliceNodes, ok := queryReflectNodes(reflect.ValueOf([]any{"a", "b"}))
	if !ok || !reflect.DeepEqual(sliceNodes, []any{"a", "b"}) {
		t.Errorf("slice nodes = (%v, %v)", sliceNodes, ok)
	}
	seq := iter.Seq[any](func(yield func(any) bool) {
		for _, item := range []any{1, 2} {
			if !yield(item) {
				return
			}
		}
	})
	seqNodes, ok := queryReflectNodes(reflect.ValueOf(seq))
	if !ok || !reflect.DeepEqual(seqNodes, []any{1, 2}) {
		t.Errorf("iter.Seq nodes = (%v, %v)", seqNodes, ok)
	}
	if nodes, ok := queryReflectNodes(reflect.ValueOf(&qValuesNode{values: []any{"v"}})); !ok || !reflect.DeepEqual(nodes, []any{"v"}) {
		t.Errorf("Values() nodes = (%v, %v)", nodes, ok)
	}
	if nodes, ok := queryReflectNodes(reflect.ValueOf(&qItemsNode{items: []any{"i"}})); !ok || !reflect.DeepEqual(nodes, []any{"i"}) {
		t.Errorf("Items() nodes = (%v, %v)", nodes, ok)
	}
	if nodes, ok := queryReflectNodes(reflect.ValueOf(&qAllNode{items: []any{"a"}})); !ok || !reflect.DeepEqual(nodes, []any{"a"}) {
		t.Errorf("All() nodes = (%v, %v)", nodes, ok)
	}
	if nodes, ok := queryReflectNodes(reflect.ValueOf(&qBadValuesNode{})); ok || nodes != nil {
		t.Errorf("bad Values() = (%v, %v)", nodes, ok)
	}
	if nodes, ok := queryReflectNodes(reflect.Value{}); ok || nodes != nil {
		t.Errorf("invalid reflect.Value = (%v, %v)", nodes, ok)
	}
	var nilValues *qValuesNode
	if nodes, ok := queryReflectNodes(reflect.ValueOf(nilValues)); ok || nodes != nil {
		t.Errorf("nil pointer = (%v, %v)", nodes, ok)
	}

	// queryCallChildMethod converts convertible arguments.
	if nodes, ok := queryCallChildMethod(&qConvertibleChildNode{kids: []any{"k"}}, "QueryChildren", reflect.ValueOf(true)); !ok || !reflect.DeepEqual(nodes, []any{"k"}) {
		t.Errorf("convertible QueryChildren = (%v, %v)", nodes, ok)
	}
	if _, ok := queryCallChildMethod(&qWrongArityChildNode{}, "QueryChildren", reflect.ValueOf(true)); ok {
		t.Errorf("wrong arity QueryChildren should fail")
	}
	if _, ok := queryCallChildMethod(&qInconvertibleChildNode{}, "QueryChildren", reflect.ValueOf(true)); ok {
		t.Errorf("inconvertible QueryChildren should fail")
	}

	// queryWalkChildren supports the one-bool signature and rejects bad ones.
	if nodes, ok := queryWalkChildren(&qWalkOneBoolNode{nodes: []any{"w"}}, true); !ok || !reflect.DeepEqual(nodes, []any{"w"}) {
		t.Errorf("one-bool WalkChildren = (%v, %v)", nodes, ok)
	}
	if _, ok := queryWalkChildren(&qWalkBadArgsNode{}, false); ok {
		t.Errorf("bad-args WalkChildren should fail")
	}
	if _, ok := queryWalkChildren(&qWalkThreeArgsNode{}, false); ok {
		t.Errorf("three-args WalkChildren should fail")
	}
	if _, ok := queryWalkChildren(struct{}{}, false); ok {
		t.Errorf("missing WalkChildren should fail")
	}

	// queryFilterWidgets removes nil and explicitly non-widget nodes.
	filtered := queryFilterWidgets([]any{nil, &qNonWidgetNode{}, &qNonWidgetNodeFlag{}, "kept", &sheetTestNode{}})
	if len(filtered) != 2 || filtered[0] != "kept" {
		t.Errorf("filtered widgets = %v", filtered)
	}

	// queryDirectChildren optional interfaces.
	if got := queryDirectChildren(nil); got != nil {
		t.Errorf("nil direct children = %v", got)
	}
	if got := queryDirectChildren(&qDirectChildrenNode{kids: []any{"d"}}); !reflect.DeepEqual(got, []any{"d"}) {
		t.Errorf("DirectChildren = %v", got)
	}
	if got := queryDirectChildren(&qChildNodesNode{kids: []any{"c"}}); !reflect.DeepEqual(got, []any{"c"}) {
		t.Errorf("ChildNodes = %v", got)
	}
	if got := queryDirectChildren(&qChildrenNode{kids: []any{"ch"}}); !reflect.DeepEqual(got, []any{"ch"}) {
		t.Errorf("Children = %v", got)
	}

	// WalkChildren fallback without parent information returns all nodes.
	noParent := &qWalkNoParentNode{nodes: []any{"a", "b"}}
	if got := queryDirectChildren(noParent); !reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Errorf("WalkChildren no parent = %v", got)
	}
	// WalkChildren fallback with parent information filters direct children.
	root := &qWalkWithParentNode{}
	matching := &qStyleChildNode{parent: root}
	other := &qStyleChildNode{parent: "someone"}
	root.nodes = []any{matching, other}
	if got := queryDirectChildren(root); !reflect.DeepEqual(got, []any{matching}) {
		t.Errorf("WalkChildren with parent = %v", got)
	}

	// StyleChildren fallback without and with parent information.
	styleNoParent := &qStyleChildrenOnlyNode{nodes: []any{"s1", "s2"}}
	if got := queryDirectChildren(styleNoParent); !reflect.DeepEqual(got, []any{"s1", "s2"}) {
		t.Errorf("StyleChildren no parent = %v", got)
	}
	styleRoot := &qStyleChildrenOnlyNode{}
	styleMatching := &qStyleChildNode{parent: styleRoot}
	styleOther := &qStyleChildNode{parent: "other"}
	styleRoot.nodes = []any{styleMatching, styleOther}
	if got := queryDirectChildren(styleRoot); !reflect.DeepEqual(got, []any{styleMatching}) {
		t.Errorf("StyleChildren with parent = %v", got)
	}
}

type qClassMethodShapes struct {
	calls []string
}

func (n *qClassMethodShapes) Variadic(names ...string) {
	n.calls = append(n.calls, "variadic:"+strings.Join(names, ","))
}
func (n *qClassMethodShapes) Slice(names []string) {
	n.calls = append(n.calls, "slice:"+strings.Join(names, ","))
}
func (n *qClassMethodShapes) Single(name string) {
	n.calls = append(n.calls, "single:"+name)
}
func (n *qClassMethodShapes) Exact(a, b string) {
	n.calls = append(n.calls, "exact:"+a+","+b)
}
func (n *qClassMethodShapes) BadSlice(names []int)     { n.calls = append(n.calls, "badslice") }
func (n *qClassMethodShapes) BadArgs(a, b int)         { n.calls = append(n.calls, "badargs") }
func (n *qClassMethodShapes) BadVariadic(names ...int) { n.calls = append(n.calls, "badvariadic") }
func (n *qClassMethodShapes) ZeroArg()                 { n.calls = append(n.calls, "zeroarg") }

type qSetClassVariadic struct {
	add   bool
	names []string
}

func (n *qSetClassVariadic) SetClass(add bool, names ...string) {
	n.add = add
	n.names = append([]string(nil), names...)
}

type qSetClassSlice struct {
	add   bool
	names []string
}

func (n *qSetClassSlice) SetClass(add bool, names []string) {
	n.add = add
	n.names = append([]string(nil), names...)
}

type qSetClassExact struct {
	add   bool
	names []string
}

func (n *qSetClassExact) SetClass(add bool, a, b string) {
	n.add = add
	n.names = []string{a, b}
}

type qSetClassBadBool struct{}

func (n *qSetClassBadBool) SetClass(add string, names ...string) {}

type qSetClassBadSlice struct{}

func (n *qSetClassBadSlice) SetClass(add bool, names []int) {}

type qSetClassBadExact struct{}

func (n *qSetClassBadExact) SetClass(add bool, a int, b string) {}

type qSetClassesString struct {
	value string
}

func (n *qSetClassesString) SetClasses(classes string) { n.value = classes }

type qSetClassesSlice struct {
	names []string
}

func (n *qSetClassesSlice) SetClasses(names []string) { n.names = append([]string(nil), names...) }

type qSetClassesAny struct {
	value any
}

func (n *qSetClassesAny) SetClasses(classes any) { n.value = classes }

type qSetClassesBadSlice struct{}

func (n *qSetClassesBadSlice) SetClasses(names []int) {}

func TestDOMQueryClassMethodShapeFallbacks(t *testing.T) {
	shapes := &qClassMethodShapes{}
	if !queryCallStringMethod(shapes, "Variadic", []string{"a", "b"}) {
		t.Errorf("Variadic should be called")
	}
	if !queryCallStringMethod(shapes, "Slice", []string{"c", "d"}) {
		t.Errorf("Slice should be called")
	}
	if !queryCallStringMethod(shapes, "Single", []string{"e", "f"}) {
		t.Errorf("Single should be called")
	}
	if !queryCallStringMethod(shapes, "Exact", []string{"g", "h"}) {
		t.Errorf("Exact should be called")
	}
	if queryCallStringMethod(shapes, "BadSlice", []string{"x"}) {
		t.Errorf("BadSlice should fail")
	}
	if queryCallStringMethod(shapes, "BadArgs", []string{"x", "y"}) {
		t.Errorf("BadArgs should fail")
	}
	if queryCallStringMethod(shapes, "BadVariadic", []string{"x"}) {
		t.Errorf("BadVariadic should fail")
	}
	if queryCallStringMethod(shapes, "ZeroArg", []string{"x"}) {
		t.Errorf("ZeroArg should fail")
	}
	if queryCallStringMethod(shapes, "Missing", []string{"x"}) {
		t.Errorf("Missing should fail")
	}
	wantCalls := []string{"variadic:a,b", "slice:c,d", "single:e f", "exact:g,h"}
	if !reflect.DeepEqual(shapes.calls, wantCalls) {
		t.Errorf("calls = %v, want %v", shapes.calls, wantCalls)
	}

	variadic := &qSetClassVariadic{}
	if !queryCallSetClass(variadic, true, []string{"a", "b"}) || !variadic.add || !reflect.DeepEqual(variadic.names, []string{"a", "b"}) {
		t.Errorf("SetClass variadic = %+v", variadic)
	}
	slice := &qSetClassSlice{}
	if !queryCallSetClass(slice, false, []string{"c"}) || slice.add || !reflect.DeepEqual(slice.names, []string{"c"}) {
		t.Errorf("SetClass slice = %+v", slice)
	}
	exact := &qSetClassExact{}
	if !queryCallSetClass(exact, true, []string{"d", "e"}) || !exact.add || !reflect.DeepEqual(exact.names, []string{"d", "e"}) {
		t.Errorf("SetClass exact = %+v", exact)
	}
	if queryCallSetClass(&qSetClassBadBool{}, true, []string{"a"}) {
		t.Errorf("SetClass bad bool should fail")
	}
	if queryCallSetClass(&qSetClassBadSlice{}, true, []string{"a"}) {
		t.Errorf("SetClass bad slice should fail")
	}
	if queryCallSetClass(&qSetClassBadExact{}, true, []string{"a", "b"}) {
		t.Errorf("SetClass bad exact should fail")
	}
	if queryCallSetClass(struct{}{}, true, []string{"a"}) {
		t.Errorf("SetClass missing should fail")
	}
	if queryCallSetClass(exact, true, []string{"only-one"}) {
		t.Errorf("SetClass exact with wrong count should fail")
	}

	strClasses := &qSetClassesString{}
	if !queryCallSetClasses(strClasses, "foo bar", []string{"foo", "bar"}) || strClasses.value != "foo bar" {
		t.Errorf("SetClasses string = %+v", strClasses)
	}
	sliceClasses := &qSetClassesSlice{}
	if !queryCallSetClasses(sliceClasses, "foo bar", []string{"foo", "bar"}) || !reflect.DeepEqual(sliceClasses.names, []string{"foo", "bar"}) {
		t.Errorf("SetClasses slice = %+v", sliceClasses)
	}
	anyClasses := &qSetClassesAny{}
	if !queryCallSetClasses(anyClasses, "foo bar", []string{"foo", "bar"}) || anyClasses.value != "foo bar" {
		t.Errorf("SetClasses any string = %+v", anyClasses)
	}
	anyClasses = &qSetClassesAny{}
	if !queryCallSetClasses(anyClasses, "foo bar", []string{"foo", "baz"}) || !reflect.DeepEqual(anyClasses.value, []string{"foo", "baz"}) {
		t.Errorf("SetClasses any list = %+v", anyClasses)
	}
	anyClasses = &qSetClassesAny{}
	if !queryCallSetClasses(anyClasses, "", []string{}) || !reflect.DeepEqual(anyClasses.value, []string{}) {
		t.Errorf("SetClasses any empty = %+v", anyClasses)
	}
	if queryCallSetClasses(&qSetClassesBadSlice{}, "x", []string{"x"}) {
		t.Errorf("SetClasses bad slice should fail")
	}
	if queryCallSetClasses(struct{}{}, "x", []string{"x"}) {
		t.Errorf("SetClasses missing should fail")
	}
}

type qReprRich struct{}

func (n qReprRich) RichRepr() string { return "rich-repr" }

type qReprStringer struct{}

func (n qReprStringer) String() string { return "stringer" }

type qStrPython struct{}

func (n qStrPython) PythonStr() string { return "python-str" }

type qStrStringer struct{}

func (n qStrStringer) String() string { return "plain-stringer" }

type qStyleSetter struct {
	name   string
	value  any
	result error
}

func (n *qStyleSetter) SetStyleProperty(name string, value any) error {
	n.name = name
	n.value = value
	return n.result
}

type qStyleSetterBadName struct{}

func (n *qStyleSetterBadName) SetStyleProperty(name int, value any) error { return nil }

type qStyleSetterBadValue struct{}

func (n *qStyleSetterBadValue) SetStyleProperty(name string, value int) error { return nil }

type qRefreshTwoBool struct{ called bool }

func (n *qRefreshTwoBool) RefreshNode(layout, repaint qNamedBool) {
	n.called = true
}

type qRefreshTwoArgs struct{ repaint, layout bool }

func (n *qRefreshTwoArgs) Refresh(repaint, layout bool) {
	n.repaint, n.layout = repaint, layout
}

type qRefreshOneArg struct{ repaint bool }

func (n *qRefreshOneArg) Refresh(repaint bool) { n.repaint = repaint }

type qRefreshZeroArg struct{ called bool }

func (n *qRefreshZeroArg) Refresh() { n.called = true }

type qRefreshWithOptionsNode struct {
	repaint, layout, recompose bool
}

func (n *qRefreshWithOptionsNode) RefreshWithOptions(repaint, layout, recompose bool) {
	n.repaint, n.layout, n.recompose = repaint, layout, recompose
}

type qRefreshNodeFullNode struct {
	repaint, layout, recompose bool
}

func (n *qRefreshNodeFullNode) RefreshNodeFull(repaint, layout, recompose bool) {
	n.repaint, n.layout, n.recompose = repaint, layout, recompose
}

type qPruneVariadic struct {
	nodes []any
}

func (n *qPruneVariadic) Prune(nodes ...any) error {
	n.nodes = append([]any(nil), nodes...)
	return nil
}

type qPruneOneArg struct {
	nodes []any
}

func (n *qPruneOneArg) QueryPrune(nodes []any) error {
	n.nodes = append([]any(nil), nodes...)
	return nil
}

type qPruneTwoArgs struct {
	nodes  []any
	parent any
	err    error
}

func (n *qPruneTwoArgs) Prune(nodes []any, parent any) error {
	n.nodes = append([]any(nil), nodes...)
	n.parent = parent
	return n.err
}

type qPruneBad struct{}

func (n *qPruneBad) Prune(a, b, c int) error { return nil }

func TestDOMQueryMiscReflectionFallbacks(t *testing.T) {
	if got := queryNodeRepr(nil); got != "None" {
		t.Errorf("nil repr = %q", got)
	}
	if got := queryNodeRepr(qReprRich{}); got != "rich-repr" {
		t.Errorf("RichRepr = %q", got)
	}
	if got := queryNodeRepr(qReprStringer{}); got != "stringer" {
		t.Errorf("Stringer repr = %q", got)
	}
	if got := queryNodeRepr(42); got != "42" {
		t.Errorf("default repr = %q", got)
	}
	if got := queryNodeString(nil); got != "None" {
		t.Errorf("nil str = %q", got)
	}
	if got := queryNodeString(qStrPython{}); got != "python-str" {
		t.Errorf("PythonStr = %q", got)
	}
	if got := queryNodeString(qStrStringer{}); got != "plain-stringer" {
		t.Errorf("Stringer str = %q", got)
	}
	if got := queryNodeString(42); got != "42" {
		t.Errorf("default str = %q", got)
	}

	if got := queryTypeName(nil); got != "" {
		t.Errorf("nil type name = %q", got)
	}
	if got := queryTypeName(QueryTypeOf[string]()); got != "string" {
		t.Errorf("string type name = %q", got)
	}
	if got := queryTypeName(QueryTypeOf[*sheetTestNode]()); got != "sheetTestNode" {
		t.Errorf("pointer type name = %q", got)
	}
	if got := queryTypeName(reflect.TypeOf([]int{})); got != "[]int" {
		t.Errorf("unnamed type name = %q", got)
	}
	if queryIsInstance(nil, QueryTypeOf[string]()) {
		t.Errorf("nil isInstance should be false")
	}
	if queryIsInstance("x", nil) {
		t.Errorf("nil type isInstance should be false")
	}
	if !queryIsInstance("x", QueryTypeOf[string]()) {
		t.Errorf("string isInstance should be true")
	}
	if !queryIsInstance(&sheetTestNode{}, QueryTypeOf[any]()) {
		t.Errorf("interface isInstance should be true")
	}
	if !queryIsInstance(&sheetTestNode{}, reflect.TypeOf(sheetTestNode{})) {
		t.Errorf("pointer elem isInstance should be true")
	}

	// querySetStyleProperty method fallback and errors.
	setter := &qStyleSetter{}
	if err := querySetStyleProperty(setter, "color", "red"); err != nil || setter.name != "color" || setter.value != "red" {
		t.Errorf("SetStyleProperty fallback = (%v, %+v)", err, setter)
	}
	sentinel := errors.New("setter failed")
	setter = &qStyleSetter{result: sentinel}
	if err := querySetStyleProperty(setter, "color", "red"); !errors.Is(err, sentinel) {
		t.Errorf("SetStyleProperty error = %v", err)
	}
	if err := querySetStyleProperty(&qStyleSetterBadName{}, "color", "red"); err == nil {
		t.Errorf("bad name SetStyleProperty should fail")
	}
	if err := querySetStyleProperty(&qStyleSetterBadValue{}, "color", "red"); err == nil {
		t.Errorf("bad value SetStyleProperty should fail")
	}
	if err := cssReflectError(reflect.Value{}); err != nil {
		t.Errorf("invalid cssReflectError = %v", err)
	}
	if err := cssReflectError(reflect.ValueOf(error(nil))); err != nil {
		t.Errorf("nil error cssReflectError = %v", err)
	}
	if err := cssReflectError(reflect.ValueOf(sentinel)); !errors.Is(err, sentinel) {
		t.Errorf("cssReflectError = %v", err)
	}

	// queryRefreshNode dispatch variants.
	twoBool := &qRefreshTwoBool{}
	queryRefreshNode(twoBool, true, true, true)
	if !twoBool.called {
		t.Errorf("RefreshNode reflection not called")
	}
	twoArgs := &qRefreshTwoArgs{}
	queryRefreshNode(twoArgs, true, false, true)
	if !twoArgs.repaint || twoArgs.layout {
		t.Errorf("Refresh two-arg = %+v", twoArgs)
	}
	oneArg := &qRefreshOneArg{}
	queryRefreshNode(oneArg, true, false, false)
	if !oneArg.repaint {
		t.Errorf("Refresh one-arg = %+v", oneArg)
	}
	zeroArg := &qRefreshZeroArg{}
	queryRefreshNode(zeroArg, true, false, false)
	if !zeroArg.called {
		t.Errorf("Refresh zero-arg not called")
	}
	options := &qRefreshWithOptionsNode{}
	queryRefreshNode(options, true, false, true)
	if !options.repaint || options.layout || !options.recompose {
		t.Errorf("RefreshWithOptions = %+v", options)
	}
	full := &qRefreshNodeFullNode{}
	queryRefreshNode(full, true, false, true)
	if !full.repaint || full.layout || !full.recompose {
		t.Errorf("RefreshNodeFull = %+v", full)
	}
	queryRefreshNode(nil, true, false, false)
	queryRefreshNode(struct{}{}, true, false, false)

	// queryCallPrune variants.
	nodes := []any{"n1", "n2"}
	variadic := &qPruneVariadic{}
	if handled, err := queryCallPrune(variadic, nodes, "parent"); !handled || err != nil || !reflect.DeepEqual(variadic.nodes, nodes) {
		t.Errorf("variadic prune = (%v, %v, %v)", handled, err, variadic.nodes)
	}
	pruneOneArg := &qPruneOneArg{}
	if handled, err := queryCallPrune(pruneOneArg, nodes, "parent"); !handled || err != nil || !reflect.DeepEqual(pruneOneArg.nodes, nodes) {
		t.Errorf("one-arg prune = (%v, %v, %v)", handled, err, pruneOneArg.nodes)
	}
	pruneErr := errors.New("prune failed")
	pruneTwoArgs := &qPruneTwoArgs{err: pruneErr}
	if handled, err := queryCallPrune(pruneTwoArgs, nodes, "parent"); !handled || !errors.Is(err, pruneErr) || pruneTwoArgs.parent != "parent" {
		t.Errorf("two-arg prune = (%v, %v, %+v)", handled, err, pruneTwoArgs)
	}
	if handled, err := queryCallPrune(&qPruneBad{}, nodes, "parent"); handled || err != nil {
		t.Errorf("bad prune = (%v, %v)", handled, err)
	}
	if handled, err := queryCallPrune(nil, nodes, "parent"); handled || err != nil {
		t.Errorf("nil prune = (%v, %v)", handled, err)
	}
	if handled, err := queryCallPrune(struct{}{}, nodes, "parent"); handled || err != nil {
		t.Errorf("missing prune = (%v, %v)", handled, err)
	}
}

type styleStringSetNode struct{}

func (styleStringSetNode) Classes() []string  { return []string{"b", "a", "b"} }
func (styleStringSetNode) ClassNames() string { return "z y" }
func (styleStringSetNode) ClassList() map[string]struct{} {
	return map[string]struct{}{"m": {}, "k": {}}
}
func (styleStringSetNode) Bad() int { return 1 }

type styleStringNode struct{}

func (styleStringNode) CSSTypeName() string { return "Widget" }

type styleSelectorNamesNode struct{ styleStringSetNode }

func (styleSelectorNamesNode) CSSTypeName() string { return "Widget" }

type styleBadStringNode struct{}

func (styleBadStringNode) CSSTypeName() int { return 1 }

type styleNilStringNode struct{}

func (styleNilStringNode) CSSTypeName() *string { return nil }

type styleAnimatorMethodNode struct{ animator StylesheetAnimator }

func (n *styleAnimatorMethodNode) StyleAnimator() StylesheetAnimator { return n.animator }

type styleAnimatorPlainMethodNode struct{ animator StylesheetAnimator }

func (n *styleAnimatorPlainMethodNode) Animator() StylesheetAnimator { return n.animator }

type styleRefreshSimpleNode struct{ count int }

func (n *styleRefreshSimpleNode) RefreshNodeSimple() { n.count++ }

type styleRefreshPlainNode struct{ count int }

func (n *styleRefreshPlainNode) Refresh() { n.count++ }

type styleComponentStylesFieldNode struct {
	ComponentStyles map[string]*txcss.RenderStyles
}

type styleComponentStylesNilMethodNode struct{}

func (n *styleComponentStylesNilMethodNode) ComponentStyles() map[string]*txcss.RenderStyles {
	return nil
}

func TestStylesheetReflectionHelpers(t *testing.T) {
	// stylesheetReflectStringSet supported shapes.
	cases := []struct {
		name string
		in   reflect.Value
		want []string
		ok   bool
	}{
		{"invalid", reflect.Value{}, nil, false},
		{"nil pointer", reflect.ValueOf((*[]string)(nil)), nil, false},
		{"slice", reflect.ValueOf([]string{"b", "a", "b"}), []string{"a", "b"}, true},
		{"array", reflect.ValueOf([2]string{"d", "c"}), []string{"c", "d"}, true},
		{"interface slice", reflect.ValueOf([]any{"e", "f"}), []string{"e", "f"}, true},
		{"map", reflect.ValueOf(map[string]int{"y": 1, "x": 2}), []string{"x", "y"}, true},
		{"string", reflect.ValueOf("  q p q "), []string{"p", "q"}, true},
		{"bad slice", reflect.ValueOf([]int{1}), nil, false},
		{"bad map", reflect.ValueOf(map[int]string{1: "x"}), nil, false},
		{"bad kind", reflect.ValueOf(42), nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := stylesheetReflectStringSet(tc.in)
			if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("stylesheetReflectStringSet = (%v, %v), want (%v, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}

	if got, ok := stylesheetCallStringSet(nil, "Classes"); ok || got != nil {
		t.Errorf("nil CallStringSet = (%v, %v)", got, ok)
	}
	node := styleStringSetNode{}
	if got, ok := stylesheetCallStringSet(node, "Missing", "Classes"); !ok || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("CallStringSet Classes = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetCallStringSet(node, "ClassNames"); !ok || !reflect.DeepEqual(got, []string{"y", "z"}) {
		t.Errorf("CallStringSet ClassNames = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetCallStringSet(node, "ClassList"); !ok || !reflect.DeepEqual(got, []string{"k", "m"}) {
		t.Errorf("CallStringSet ClassList = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetCallStringSet(node, "Bad"); ok || got != nil {
		t.Errorf("CallStringSet Bad = (%v, %v)", got, ok)
	}

	if got, ok := stylesheetCallString(nil, "CSSTypeName"); ok || got != "" {
		t.Errorf("nil CallString = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetCallString(styleStringNode{}, "Missing", "CSSTypeName"); !ok || got != "Widget" {
		t.Errorf("CallString CSSTypeName = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetCallString(styleBadStringNode{}, "CSSTypeName"); ok || got != "" {
		t.Errorf("CallString bad = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetCallString(styleNilStringNode{}, "CSSTypeName"); ok || got != "" {
		t.Errorf("CallString nil = (%v, %v)", got, ok)
	}

	// nodeSelectorNames fallback with Classes and singular CSSTypeName.
	stylesheet := NewStylesheet()
	selectorNode := styleSelectorNamesNode{}
	names, ok := stylesheet.nodeSelectorNames(selectorNode)
	if !ok || !reflect.DeepEqual(names, []string{"*", ".a", ".b", "Widget"}) {
		t.Errorf("nodeSelectorNames = (%v, %v)", names, ok)
	}
	if names, ok := stylesheet.nodeSelectorNames(struct{}{}); ok || names != nil {
		t.Errorf("nodeSelectorNames struct = (%v, %v)", names, ok)
	}

	// stylesheetExpandUser.
	if got := stylesheetExpandUser("relative/path.tcss"); got != "relative/path.tcss" {
		t.Errorf("ExpandUser relative = %q", got)
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if got := stylesheetExpandUser("~"); got != home {
			t.Errorf("ExpandUser ~ = %q, want %q", got, home)
		}
		if got := stylesheetExpandUser("~/x.tcss"); got != filepath.Join(home, "x.tcss") {
			t.Errorf("ExpandUser ~/x = %q", got)
		}
		if got := stylesheetExpandUser(`~\x.tcss`); got != filepath.Join(home, "x.tcss") {
			t.Errorf("ExpandUser ~\\x = %q", got)
		}
	}

	// stylesheetNodeAnimator optional accessors.
	animator := &sheetTestAnimator{}
	if got := stylesheetNodeAnimator(&styleAnimatorMethodNode{animator: animator}); got != animator {
		t.Errorf("StyleAnimator() = %v", got)
	}
	if got := stylesheetNodeAnimator(&styleAnimatorPlainMethodNode{animator: animator}); got != animator {
		t.Errorf("Animator() = %v", got)
	}
	if got := stylesheetNodeAnimator(struct{}{}); got != nil {
		t.Errorf("missing animator = %v", got)
	}

	// stylesheetNodeRefresh dispatch.
	simple := &styleRefreshSimpleNode{}
	stylesheetNodeRefresh(simple)
	if simple.count != 1 {
		t.Errorf("RefreshNodeSimple count = %d", simple.count)
	}
	plain := &styleRefreshPlainNode{}
	stylesheetNodeRefresh(plain)
	if plain.count != 1 {
		t.Errorf("Refresh count = %d", plain.count)
	}
	fallback := newSheetTestNode("refresh")
	stylesheetNodeRefresh(fallback)
	if len(fallback.refreshed) != 1 || fallback.refreshed[0] != (sheetTestRefresh{layout: false, repaint: true}) {
		t.Errorf("refresh fallback = %v", fallback.refreshed)
	}
	stylesheetNodeRefresh(nil)

	// stylesheetNodeComponentStyles interface, field, and nil paths.
	componentMap := map[string]*txcss.RenderStyles{"x": txcss.NewRenderStyles(nil, txcss.NewStyles(), nil)}
	fieldNode := &styleComponentStylesFieldNode{ComponentStyles: componentMap}
	if got, ok := stylesheetNodeComponentStyles(fieldNode); !ok || len(got) != 1 {
		t.Errorf("ComponentStyles field = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetNodeComponentStyles(&styleComponentStylesNilMethodNode{}); ok || got != nil {
		t.Errorf("ComponentStyles nil = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetNodeComponentStyles(nil); ok || got != nil {
		t.Errorf("ComponentStyles nil node = (%v, %v)", got, ok)
	}
	var nilFieldNode *styleComponentStylesFieldNode
	if got, ok := stylesheetNodeComponentStyles(nilFieldNode); ok || got != nil {
		t.Errorf("ComponentStyles nil pointer = (%v, %v)", got, ok)
	}
	if got, ok := stylesheetNodeComponentStyles(struct{}{}); ok || got != nil {
		t.Errorf("ComponentStyles struct = (%v, %v)", got, ok)
	}

	// stylesheetSetStyleAttribute unknown/nil rules are ignored.
	if err := stylesheetSetStyleAttribute(nil, "color", "red"); err != nil {
		t.Errorf("nil set style = %v", err)
	}
	base := txcss.NewStyles()
	if err := stylesheetSetStyleAttribute(base, "not_a_rule", "x"); err != nil {
		t.Errorf("unknown set style = %v", err)
	}
	if err := stylesheetSetStyleAttribute(base, "color", txcolor.NewColor(1, 2, 3)); err != nil {
		t.Errorf("color set style = %v", err)
	}
	if got := base.Color(); got != txcolor.NewColor(1, 2, 3) {
		t.Errorf("color = %v", got)
	}
	stylesheetNotifyStyleUpdate(nil)
}

var _ = context.Background

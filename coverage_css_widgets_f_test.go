package textual

import (
	"math"
	"testing"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// These tests cover the error and edge branches of css_styles_builder.go.

func tok(name, value string) txcsstokenizer.Token {
	return txcsstokenizer.Token{Name: name, Value: value}
}

func TestCoverageStylesBuilderGenericHelpers(t *testing.T) {
	// Nil styles fallback paths.
	var empty txcss.StylesBuilder
	if empty.Styles() == nil {
		t.Errorf("Styles() on zero builder returned nil")
	}
	var setRuleBuilder txcss.StylesBuilder
	setRuleBuilder.SetRule("color", txcolor.NewColor(1, 2, 3))
	if !setRuleBuilder.Styles().HasRule("color") {
		t.Errorf("setRule on zero builder did not store rule")
	}
	var importantBuilder txcss.StylesBuilder
	importantBuilder.MarkImportant("color")
	if _, ok := importantBuilder.Styles().Important["color"]; !ok {
		t.Errorf("markImportant on zero builder = %v", importantBuilder.Styles().Important)
	}
	var ensureBuilder txcss.StylesBuilder
	if ensureBuilder.EnsureStyles() == nil {
		t.Errorf("ensureStyles on zero builder returned nil")
	}
	rawRulesBuilder := &txcss.StylesBuilder{StylesValue: &txcss.Styles{}}
	rawRulesBuilder.SetRule("color", txcolor.NewColor(1, 2, 3))
	if rawRulesBuilder.Styles().Rules == nil {
		t.Errorf("setRule did not initialize nil Rules map")
	}
	rawImportantBuilder := &txcss.StylesBuilder{StylesValue: &txcss.Styles{}}
	rawImportantBuilder.MarkImportant("color")
	if rawImportantBuilder.Styles().Important == nil {
		t.Errorf("markImportant did not initialize nil Important map")
	}

	// AddDeclaration with only an !important token reports the missing value.
	b := txcss.NewStylesBuilder()
	if err := b.AddDeclaration(txcss.Declaration{Name: ""}); err != nil {
		t.Errorf("empty declaration name error = %v", err)
	}
	declErr := b.AddDeclaration(txcss.Declaration{
		Name:   "overflow",
		Token:  tok("declaration_name", "overflow"),
		Tokens: []txcsstokenizer.Token{{Name: "important", Value: "!important"}},
	})
	if declErr == nil {
		t.Errorf("important-only declaration should error")
	}

	// processEnumMultiple direct edge cases.
	if _, err := b.ProcessEnumMultiple("overflow", nil, txcssconstants.ValidOverflow, 2); err == nil {
		t.Errorf("empty enum multiple should error")
	}
	two := []txcsstokenizer.Token{tok("token", "auto"), tok("token", "hidden")}
	values, err := b.ProcessEnumMultiple("overflow", two, txcssconstants.ValidOverflow, 3)
	if err != nil || len(values) != 3 {
		t.Errorf("truncated enum multiple = (%v, %v)", values, err)
	}

	// processEnum with no tokens.
	if _, err := b.ProcessEnum("display", nil, txcssconstants.ValidDisplay); err == nil {
		t.Errorf("empty enum should error")
	}

	// processBoxSizing non-token error.
	if err := b.ProcessBoxSizing("box-sizing", []txcsstokenizer.Token{tok("number", "1")}); err == nil {
		t.Errorf("box-sizing non-token should error")
	}

	// processScalar with no tokens is a no-op.
	if err := b.ProcessScalar("width", nil); err != nil {
		t.Errorf("empty scalar error = %v", err)
	}
	if err := b.ProcessScalar("width", []txcsstokenizer.Token{tok("token", "notscalar")}); err == nil {
		t.Errorf("invalid scalar should error")
	}

	// processOverflowY error propagation.
	if err := b.ProcessOverflowY("overflow_y", []txcsstokenizer.Token{tok("number", "1")}); err == nil {
		t.Errorf("overflow-y invalid token should error")
	}

	// processFractional branches.
	if err := b.ProcessFractional("opacity", nil); err != nil {
		t.Errorf("empty fractional error = %v", err)
	}
	if err := b.ProcessFractional("opacity", []txcsstokenizer.Token{tok("number", "0.5"), tok("number", "0.2")}); err == nil {
		t.Errorf("multi-token fractional should error")
	}
	if err := b.ProcessFractional("opacity", []txcsstokenizer.Token{tok("scalar", "abc%")}); err == nil {
		t.Errorf("bad percentage fractional should error")
	}
	if err := b.ProcessFractional("opacity", []txcsstokenizer.Token{tok("number", "abc")}); err == nil {
		t.Errorf("bad number fractional should error")
	}

	// processSpace empty and malformed inputs.
	if err := b.ProcessSpace("padding", nil); err == nil {
		t.Errorf("empty space should error")
	}

	// processSpacePartial empty and rule-state branches.
	if err := b.ProcessSpacePartial("margin_top", nil); err == nil {
		t.Errorf("empty partial space should error")
	}
	number := []txcsstokenizer.Token{tok("number", "2")}
	var nilSpacing *txgeom.Spacing
	nilPtrBuilder := txcss.NewStylesBuilder()
	nilPtrBuilder.Styles().SetRule("margin", nilSpacing)
	if err := nilPtrBuilder.ProcessSpacePartial("margin_top", number); err == nil {
		t.Errorf("nil *Spacing rule should error")
	}
	spacing := txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}
	ptrBuilder := txcss.NewStylesBuilder()
	ptrBuilder.Styles().SetRule("margin", &spacing)
	if err := ptrBuilder.ProcessSpacePartial("margin_top", number); err != nil {
		t.Errorf("non-nil *Spacing rule error = %v", err)
	}
	if got := ptrBuilder.Styles().Margin(); got.Top != 2 {
		t.Errorf("partial space margin = %v", got)
	}
	nilRuleBuilder := txcss.NewStylesBuilder()
	nilRuleBuilder.Styles().Rules = txcss.RulesMap{"margin": nil}
	if err := nilRuleBuilder.ProcessSpacePartial("margin_top", number); err == nil {
		t.Errorf("nil margin rule should error")
	}
	badRuleBuilder := txcss.NewStylesBuilder()
	badRuleBuilder.Styles().SetRule("margin", 42)
	if err := badRuleBuilder.ProcessSpacePartial("margin_top", number); err == nil {
		t.Errorf("non-iterable margin rule should error")
	}
	if err := txcss.NewStylesBuilder().ProcessSpacePartial("margin", number); err == nil {
		t.Errorf("unknown edge should error")
	}
	bottomBuilder := txcss.NewStylesBuilder()
	if err := bottomBuilder.ProcessSpacePartial("margin_bottom", number); err != nil {
		t.Errorf("margin_bottom error = %v", err)
	}

	// processBorder edge errors.
	if _, err := b.ParseBorder("border", []txcsstokenizer.Token{tok("color", "notacolor")}); err == nil {
		t.Errorf("invalid color border should error")
	}
	if _, err := b.ParseBorder("border", []txcsstokenizer.Token{tok("scalar", "bogus")}); err == nil {
		t.Errorf("invalid scalar border should error")
	}
	if _, err := b.ParseBorder("border", []txcsstokenizer.Token{tok("scalar", "50")}); err == nil {
		t.Errorf("non-percent alpha border should error")
	}

	// Outline error propagation.
	if err := b.ProcessOutlineEdge("top", "outline_top", []txcsstokenizer.Token{tok("color", "notacolor")}); err == nil {
		t.Errorf("processOutlineEdge should return parse error")
	}
	if err := b.ProcessOutline("outline", []txcsstokenizer.Token{tok("color", "notacolor")}); err == nil {
		t.Errorf("processOutline should return parse error")
	}

	// processKeyline branches.
	if err := b.ProcessKeyline("keyline", nil); err != nil {
		t.Errorf("empty keyline error = %v", err)
	}
	if err := b.ProcessKeyline("keyline", []txcsstokenizer.Token{tok("color", "notacolor")}); err == nil {
		t.Errorf("invalid keyline color should error")
	}
	if err := b.ProcessKeyline("keyline", []txcsstokenizer.Token{
		tok("token", "thin"),
		tok("color", "red"),
		tok("scalar", "bogus"),
	}); err == nil {
		t.Errorf("invalid keyline alpha should error")
	}
	if err := b.ProcessKeyline("keyline", []txcsstokenizer.Token{
		tok("token", "thin"),
		tok("color", "red"),
		tok("scalar", "50"),
	}); err == nil {
		t.Errorf("non-percent keyline alpha should error")
	}

	// Offset branches.
	if err := b.ProcessOffset("offset", nil); err != nil {
		t.Errorf("empty offset error = %v", err)
	}
	if err := b.ProcessOffset("offset", []txcsstokenizer.Token{tok("scalar", "bogus"), tok("number", "1")}); err == nil {
		t.Errorf("invalid offset x should error")
	}
	if err := b.ProcessOffset("offset", []txcsstokenizer.Token{tok("number", "1"), tok("scalar", "bogus")}); err == nil {
		t.Errorf("invalid offset y should error")
	}
	if err := b.ProcessOffsetX("offset_x", nil); err != nil {
		t.Errorf("empty offset_x error = %v", err)
	}
	if err := b.ProcessOffsetX("offset_x", []txcsstokenizer.Token{tok("scalar", "bogus")}); err == nil {
		t.Errorf("invalid offset_x should error")
	}
	if err := b.ProcessOffsetY("offset_y", nil); err != nil {
		t.Errorf("empty offset_y error = %v", err)
	}
	if err := b.ProcessOffsetY("offset_y", []txcsstokenizer.Token{tok("scalar", "bogus")}); err == nil {
		t.Errorf("invalid offset_y should error")
	}

	// Position, layout and color branches.
	if err := b.ProcessPosition("position", nil); err != nil {
		t.Errorf("empty position error = %v", err)
	}
	if err := b.ProcessLayout("layout", nil); err != nil {
		t.Errorf("empty layout error = %v", err)
	}
	if err := b.ProcessColor("color", []txcsstokenizer.Token{tok("scalar", "bogus")}); err == nil {
		t.Errorf("invalid color scalar should error")
	}
	if err := b.ProcessColor("color", []txcsstokenizer.Token{tok("scalar", "50")}); err == nil {
		t.Errorf("non-percent color alpha should error")
	}

	// Text align, dock, split, layer and expand empty branches.
	if err := b.ProcessTextAlign("text_align", nil); err != nil {
		t.Errorf("empty text align error = %v", err)
	}
	if err := b.ProcessDock("dock", nil); err != nil {
		t.Errorf("empty dock error = %v", err)
	}
	if err := b.ProcessSplit("split", nil); err != nil {
		t.Errorf("empty split error = %v", err)
	}
	if err := b.ProcessLayer("layer", nil); err == nil {
		t.Errorf("empty layer should error")
	}
	if err := b.ProcessExpand("expand", nil); err != nil {
		t.Errorf("empty expand error = %v", err)
	}
}

func TestCoverageStylesBuilderTransitionGridAndHatch(t *testing.T) {
	b := txcss.NewStylesBuilder()

	// Transition duration errors.
	if err := b.ProcessTransition("transition", []txcsstokenizer.Token{
		tok("token", "color"),
		tok("number", "bogus"),
	}); err == nil {
		t.Errorf("bad transition duration should error")
	}
	if err := b.ProcessTransition("transition", []txcsstokenizer.Token{
		tok("token", "color"),
		tok("number", "1s"),
		tok("token", "linear"),
		tok("number", "bogus"),
	}); err == nil {
		t.Errorf("bad transition delay should error")
	}

	// Align with no tokens.
	if err := b.ProcessAlign("align", nil); err == nil {
		t.Errorf("empty align should error")
	}

	huge := "99999999999999999999999999999999999999999999999999"

	// Scrollbar size error branches.
	if err := b.ProcessScrollbarSize("scrollbar_size", nil); err != nil {
		t.Errorf("empty scrollbar size error = %v", err)
	}
	if err := b.ProcessScrollbarSize("scrollbar_size", []txcsstokenizer.Token{
		tok("number", huge), tok("number", "1"),
	}); err == nil {
		t.Errorf("overflow scrollbar horizontal should error")
	}
	if err := b.ProcessScrollbarSize("scrollbar_size", []txcsstokenizer.Token{
		tok("number", "1"), tok("number", huge),
	}); err == nil {
		t.Errorf("overflow scrollbar vertical should error")
	}
	if err := b.ProcessScrollbarSizeVertical("scrollbar_size_vertical", nil); err != nil {
		t.Errorf("empty scrollbar vertical error = %v", err)
	}
	if err := b.ProcessScrollbarSizeVertical("scrollbar_size_vertical", []txcsstokenizer.Token{tok("number", huge)}); err == nil {
		t.Errorf("overflow scrollbar vertical should error")
	}

	// Grid rows/columns error branches.
	if err := b.ProcessGridRowsOrColumns("grid-rows", []txcsstokenizer.Token{tok("number", "abc")}); err == nil {
		t.Errorf("bad grid rows number should error")
	}
	if err := b.ProcessGridRowsOrColumns("grid-rows", []txcsstokenizer.Token{tok("scalar", "bogus")}); err == nil {
		t.Errorf("bad grid rows scalar should error")
	}

	// Integer branches.
	if err := b.ProcessInteger("column_span", nil); err != nil {
		t.Errorf("empty integer error = %v", err)
	}
	if err := b.ProcessInteger("column_span", []txcsstokenizer.Token{tok("number", "1"), tok("number", "2")}); err == nil {
		t.Errorf("multi-token integer should error")
	}
	if err := b.ProcessInteger("column_span", []txcsstokenizer.Token{tok("number", huge)}); err == nil {
		t.Errorf("overflow integer should error")
	}

	// Grid gutter branches.
	if err := b.ProcessGridGutter("grid_gutter", nil); err != nil {
		t.Errorf("empty gutter error = %v", err)
	}
	if err := b.ProcessGridGutter("grid_gutter", []txcsstokenizer.Token{tok("number", "abc")}); err == nil {
		t.Errorf("bad single gutter should error")
	}
	if err := b.ProcessGridGutter("grid_gutter", []txcsstokenizer.Token{tok("number", "abc"), tok("number", "1")}); err == nil {
		t.Errorf("bad first gutter should error")
	}
	if err := b.ProcessGridGutter("grid_gutter", []txcsstokenizer.Token{tok("token", "x"), tok("number", "1")}); err == nil {
		t.Errorf("non-number gutter should error")
	}
	if err := b.ProcessGridGutter("grid_gutter", []txcsstokenizer.Token{tok("number", "1"), tok("number", "abc")}); err == nil {
		t.Errorf("bad second gutter should error")
	}

	// Grid size branches.
	if err := b.ProcessGridSize("grid_size", nil); err != nil {
		t.Errorf("empty grid size error = %v", err)
	}
	if err := b.ProcessGridSize("grid_size", []txcsstokenizer.Token{tok("number", "abc")}); err == nil {
		t.Errorf("bad single grid size should error")
	}
	if err := b.ProcessGridSize("grid_size", []txcsstokenizer.Token{tok("token", "x"), tok("number", "1")}); err == nil {
		t.Errorf("non-number grid size should error")
	}
	if err := b.ProcessGridSize("grid_size", []txcsstokenizer.Token{tok("number", "abc"), tok("number", "1")}); err == nil {
		t.Errorf("bad first grid size should error")
	}
	if err := b.ProcessGridSize("grid_size", []txcsstokenizer.Token{tok("number", "1"), tok("number", "abc")}); err == nil {
		t.Errorf("bad second grid size should error")
	}

	// Constrain branches.
	if err := b.ProcessConstrain("constrain", nil); err == nil {
		t.Errorf("empty constrain should error")
	}
	if err := b.ProcessConstrain("constrain", []txcsstokenizer.Token{tok("number", "1"), tok("number", "2")}); err == nil {
		t.Errorf("invalid constrain values should error")
	}

	// Hatch branches.
	if err := b.ProcessHatch("hatch", nil); err != nil {
		t.Errorf("empty hatch error = %v", err)
	}
	if err := b.ProcessHatch("hatch", []txcsstokenizer.Token{tok("string", "\"😀\""), tok("color", "red")}); err == nil {
		t.Errorf("wide hatch character should error")
	}
	if err := b.ProcessHatch("hatch", []txcsstokenizer.Token{tok("token", "left"), tok("number", "1")}); err == nil {
		t.Errorf("non-color hatch token should error")
	}
	if err := b.ProcessHatch("hatch", []txcsstokenizer.Token{
		tok("token", "left"), tok("color", "red"), tok("scalar", "bogus"),
	}); err == nil {
		t.Errorf("bad hatch opacity should error")
	}
	if err := b.ProcessHatch("hatch", []txcsstokenizer.Token{
		tok("token", "left"), tok("color", "red"), tok("scalar", "50"),
	}); err == nil {
		t.Errorf("non-percent hatch opacity should error")
	}
	// Unhandled character token name leaves the character empty (space).
	if err := b.ProcessHatch("hatch", []txcsstokenizer.Token{tok("whitespace", " "), tok("color", "red")}); err != nil {
		t.Errorf("hatch empty character error = %v", err)
	} else if got, ok := b.Styles().Hatch().(txcss.HatchStyle); !ok || got.Character != " " {
		t.Errorf("hatch empty character = %#v", b.Styles().Hatch())
	}
}

func TestCoverageStylesBuilderDurationAndPyHelpers(t *testing.T) {
	if value, err := txcss.StylesBuilderDurationAsSeconds("2s"); err != nil || value != 2 {
		t.Errorf("2s = (%v, %v)", value, err)
	}
	if value, err := txcss.StylesBuilderDurationAsSeconds("500ms"); err != nil || math.Abs(value-0.5) > 1e-9 {
		t.Errorf("500ms = (%v, %v)", value, err)
	}
	if value, err := txcss.StylesBuilderDurationAsSeconds("1.25"); err != nil || value != 1.25 {
		t.Errorf("1.25 = (%v, %v)", value, err)
	}
	if _, err := txcss.StylesBuilderDurationAsSeconds("bogus"); err == nil {
		t.Errorf("bogus duration should error")
	}

	if txcss.StylesBuilderIsPyDigits("") {
		t.Errorf("empty string is not digits")
	}
	if !txcss.StylesBuilderIsPyDigits("123") {
		t.Errorf("123 should be digits")
	}
	if txcss.StylesBuilderIsPyDigits("12a") {
		t.Errorf("12a is not digits")
	}

	if value, err := txcss.StylesBuilderPyInt(" 42 "); err != nil || value != 42 {
		t.Errorf("pyInt 42 = (%v, %v)", value, err)
	}
	if value, err := txcss.StylesBuilderPyInt("1_000"); err != nil || value != 1000 {
		t.Errorf("pyInt 1_000 = (%v, %v)", value, err)
	}
	for _, bad := range []string{"1__0", "_1", "1_", "1é", "1a", "99999999999999999999999999999999"} {
		if _, err := txcss.StylesBuilderPyInt(bad); err == nil {
			t.Errorf("pyInt(%q) should error", bad)
		}
	}

	if !txcss.IsASCIIDigit('5') || txcss.IsASCIIDigit('a') {
		t.Errorf("isASCIIDigit unexpected")
	}
	if got := txcss.StylePyTypeName(nil); got != "NoneType" {
		t.Errorf("stylePyTypeName(nil) = %q", got)
	}
	if got := txcss.StylePyTypeName(txgeom.Spacing{}); got != "Spacing" {
		t.Errorf("stylePyTypeName(Spacing) = %q", got)
	}
	if got := txcss.StylePyTypeName(&txgeom.Spacing{}); got != "Spacing" {
		t.Errorf("stylePyTypeName(*Spacing) = %q", got)
	}
	if got := txcss.StylePyTypeName(5); got != "int" {
		t.Errorf("stylePyTypeName(5) = %q", got)
	}

	// Direct processEnumMultiple with zero tokens and invalid validValues map.
	if _, err := txcss.NewStylesBuilder().ProcessEnumMultiple("overflow", nil, txcssconstants.ValidOverflow, 3); err == nil {
		t.Errorf("empty enum multiple should error")
	}
}

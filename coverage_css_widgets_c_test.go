package textual

// coverage_css_widgets_c_test.go adds coverage tests for css_styles.go
// (typed setter accessors, rule ordering, equality helpers, CSS generation),
// theme.go and system_commands.go.

import (
	"errors"
	"iter"
	"math"
	"reflect"
	"testing"

	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

func TestCoverageStylesSetters(t *testing.T) {
	styles := txcss.NewStyles(
		txcss.WithStylesImportant(nil),
		txcss.WithStylesUpdates(7),
	)
	if styles.Important == nil {
		t.Error("WithStylesImportant(nil) left nil map")
	}
	if styles.Updates != 7 {
		t.Errorf("WithStylesUpdates = %d, want 7", styles.Updates)
	}
	// ensureImportant initialises the map.
	var bare txcss.StylesBase
	bare.EnsureImportant()
	if bare.Important == nil {
		t.Error("ensureImportant left nil map")
	}

	if err := styles.SetAutoColor(true); err != nil || !styles.AutoColor() {
		t.Errorf("SetAutoColor = %v (%v)", styles.AutoColor(), err)
	}
	if err := styles.SetBackgroundTint("red 50%"); err != nil || styles.BackgroundTint() != txcolor.NewColorAlpha(255, 0, 0, 0.5) {
		t.Errorf("SetBackgroundTint = %v (%v)", styles.BackgroundTint(), err)
	}
	if err := styles.SetBorderRight(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil || styles.BorderRight().Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("SetBorderRight = %+v (%v)", styles.BorderRight(), err)
	}
	if err := styles.SetBorderBottom(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeDouble, Color: "blue"}); err != nil || styles.BorderBottom().Edge != txcsstypes.EdgeTypeDouble {
		t.Errorf("SetBorderBottom = %+v (%v)", styles.BorderBottom(), err)
	}
	if err := styles.SetBorderTitleAlign("center"); err != nil || styles.BorderTitleAlign() != txcsstypes.AlignHorizontalCenter {
		t.Errorf("SetBorderTitleAlign = %q (%v)", styles.BorderTitleAlign(), err)
	}
	if err := styles.SetBorderSubtitleAlign("right"); err != nil || styles.BorderSubtitleAlign() != txcsstypes.AlignHorizontalRight {
		t.Errorf("SetBorderSubtitleAlign = %q (%v)", styles.BorderSubtitleAlign(), err)
	}
	if err := styles.SetOutlineTop(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil || styles.OutlineTop().Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("SetOutlineTop = %+v (%v)", styles.OutlineTop(), err)
	}
	if err := styles.SetOutlineRight(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil || styles.OutlineRight().Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("SetOutlineRight = %+v (%v)", styles.OutlineRight(), err)
	}
	if err := styles.SetOutlineBottom(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil || styles.OutlineBottom().Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("SetOutlineBottom = %+v (%v)", styles.OutlineBottom(), err)
	}
	if err := styles.SetOutlineLeft(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil || styles.OutlineLeft().Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("SetOutlineLeft = %+v (%v)", styles.OutlineLeft(), err)
	}
	if err := styles.SetBoxSizing("content-box"); err != nil || styles.BoxSizing() != txcsstypes.BoxSizing("content-box") {
		t.Errorf("SetBoxSizing = %q (%v)", styles.BoxSizing(), err)
	}
	if err := styles.SetScrollbarColorActive("red"); err != nil || styles.ScrollbarColorActive() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("SetScrollbarColorActive = %v (%v)", styles.ScrollbarColorActive(), err)
	}
	if err := styles.SetScrollbarCornerColor("#123456"); err != nil || styles.ScrollbarCornerColor() == (txcolor.Color{}) {
		t.Errorf("SetScrollbarCornerColor = %v (%v)", styles.ScrollbarCornerColor(), err)
	}
	if err := styles.SetScrollbarBackground("#222222"); err != nil || styles.ScrollbarBackground() == (txcolor.Color{}) {
		t.Errorf("SetScrollbarBackground = %v (%v)", styles.ScrollbarBackground(), err)
	}
	if err := styles.SetScrollbarBackgroundHover("#333333"); err != nil || styles.ScrollbarBackgroundHover() == (txcolor.Color{}) {
		t.Errorf("SetScrollbarBackgroundHover = %v (%v)", styles.ScrollbarBackgroundHover(), err)
	}
	if err := styles.SetScrollbarBackgroundActive("#444444"); err != nil || styles.ScrollbarBackgroundActive() == (txcolor.Color{}) {
		t.Errorf("SetScrollbarBackgroundActive = %v (%v)", styles.ScrollbarBackgroundActive(), err)
	}
	if err := styles.SetScrollbarSizeHorizontal(3); err != nil || styles.ScrollbarSizeHorizontal() != 3 {
		t.Errorf("SetScrollbarSizeHorizontal = %d (%v)", styles.ScrollbarSizeHorizontal(), err)
	}
	if err := styles.SetScrollbarVisibility("hidden"); err != nil || styles.ScrollbarVisibility() != txcsstypes.ScrollbarVisibility("hidden") {
		t.Errorf("SetScrollbarVisibility = %q (%v)", styles.ScrollbarVisibility(), err)
	}
	if err := styles.SetContentAlignVertical("bottom"); err != nil || styles.ContentAlignVertical() != txcsstypes.AlignVerticalBottom {
		t.Errorf("SetContentAlignVertical = %q (%v)", styles.ContentAlignVertical(), err)
	}
	if err := styles.SetGridSizeRows(4); err != nil || styles.GridSizeRows() != 4 {
		t.Errorf("SetGridSizeRows = %d (%v)", styles.GridSizeRows(), err)
	}
	if err := styles.SetLinkColor("red"); err != nil || styles.LinkColor() != txcolor.NewColor(255, 0, 0) {
		t.Errorf("SetLinkColor = %v (%v)", styles.LinkColor(), err)
	}
	if err := styles.SetAutoLinkColor(true); err != nil || !styles.AutoLinkColor() {
		t.Errorf("SetAutoLinkColor = %v (%v)", styles.AutoLinkColor(), err)
	}
	if err := styles.SetLinkBackground("blue"); err != nil || styles.LinkBackground() != txcolor.NewColor(0, 0, 255) {
		t.Errorf("SetLinkBackground = %v (%v)", styles.LinkBackground(), err)
	}
	if err := styles.SetLinkStyle("underline"); err != nil || styles.LinkStyle().IsNull() {
		t.Errorf("SetLinkStyle = %v (%v)", styles.LinkStyle(), err)
	}
	if err := styles.SetLinkColorHover("green"); err != nil || styles.LinkColorHover() == (txcolor.Color{}) {
		t.Errorf("SetLinkColorHover = %v (%v)", styles.LinkColorHover(), err)
	}
	if err := styles.SetAutoLinkColorHover(true); err != nil || !styles.AutoLinkColorHover() {
		t.Errorf("SetAutoLinkColorHover = %v (%v)", styles.AutoLinkColorHover(), err)
	}
	if err := styles.SetLinkBackgroundHover("yellow"); err != nil || styles.LinkBackgroundHover() == (txcolor.Color{}) {
		t.Errorf("SetLinkBackgroundHover = %v (%v)", styles.LinkBackgroundHover(), err)
	}
	if err := styles.SetLinkStyleHover("bold"); err != nil || styles.LinkStyleHover().IsNull() {
		t.Errorf("SetLinkStyleHover = %v (%v)", styles.LinkStyleHover(), err)
	}
	if err := styles.SetTextWrap("nowrap"); err != nil || styles.TextWrap() != txcsstypes.TextWrap("nowrap") {
		t.Errorf("SetTextWrap = %q (%v)", styles.TextWrap(), err)
	}
	if err := styles.SetTextOverflow("ellipsis"); err != nil || styles.TextOverflow() != txcsstypes.TextOverflow("ellipsis") {
		t.Errorf("SetTextOverflow = %q (%v)", styles.TextOverflow(), err)
	}
	if err := styles.SetLinePad(2); err != nil || styles.LinePad() != 2 {
		t.Errorf("SetLinePad = %d (%v)", styles.LinePad(), err)
	}
}

func TestCoverageStylesRulesInternals(t *testing.T) {
	// Zero value StylesBase operations.
	var zero txcss.StylesBase
	if zero.ImportantContains("x") {
		t.Error("zero ImportantContains = true")
	}
	var nilStyles *txcss.StylesBase
	if nilStyles.ImportantContains("x") {
		t.Error("nil ImportantContains = true")
	}
	if nilStyles.UpdatesCount() != 0 {
		t.Error("nil updatesCount != 0")
	}
	if nilStyles.CopyRules() != nil {
		t.Error("nil copyRules != nil")
	}
	if zero.CopyRules() != nil {
		t.Error("zero copyRules != nil")
	}
	if zero.ClearRule("x") {
		t.Error("zero ClearRule = true")
	}
	// Nil pointer methods.
	if nilStyles.Equal(txcss.NewStyles()) {
		t.Error("nil styles Equal = true")
	}
	if (*txcss.StylesBase)(nil).StyleBase() != nil {
		t.Error("nil StyleBase != nil")
	}
	if nilStyles.Equal(nil) {
		t.Error("nil styles Equal(nil) = true")
	}
	self := nilStyles
	if nilStyles.Equal(self) {
		t.Error("nil styles Equal(itself) = true")
	}

	// ruleNameOrder with duplicate and unknown rule names.
	s := txcss.NewStyles()
	s.Rules["width"] = 1
	s.Rules["height"] = 2
	s.RuleOrder = []string{"ghost", "width", "width"}
	order := s.RuleNameOrder()
	if len(order) != 2 || order[0] != "width" || order[1] != "height" {
		t.Errorf("ruleNameOrder = %v, want [width height]", order)
	}

	// Render view rule ordering with duplicate names across base and inline.
	base := txcss.NewStyles()
	base.SetWidth(1)
	base.SetHeight(2)
	inline := txcss.NewStyles()
	inline.SetWidth(3)
	render := txcss.NewRenderStyles(nil, base, inline)
	if order := render.RuleNameOrder(); len(order) != 2 {
		t.Errorf("render ruleNameOrder = %v", order)
	}
	// rawRule in render mode with no base or inline.
	emptyRender := &txcss.RenderStyles{StylesBase: txcss.StylesBase{Render: &txcss.RenderState{}}}
	if value, ok := emptyRender.RawRule("width"); ok || value != nil {
		t.Errorf("empty render rawRule = %v, %v", value, ok)
	}
	if emptyRender.SetRule("width", 1) {
		t.Error("render SetRule without inline = true")
	}
	if emptyRender.ClearRule("width") {
		t.Error("render ClearRule without inline = false")
	}
	if render.SetRule("width", 9) != true {
		t.Error("render SetRule should delegate to inline")
	}
	if render.GetRule("width") != 9 {
		t.Errorf("render inline width = %v", render.GetRule("width"))
	}
	if render.ClearRule("width") != true {
		t.Error("render ClearRule should delegate to inline")
	}

	// AppendRuleOrder duplicate no-op.
	s2 := txcss.NewStyles()
	s2.SetRule("width", 1)
	s2.AppendRuleOrder("width")
	if len(s2.RuleOrder) != 1 {
		t.Errorf("appendRuleOrder duplicate = %v", s2.RuleOrder)
	}

	// Merge with nil and nil StyleBase.
	s3 := txcss.NewStyles()
	s3.Merge(nil)
	s3.Merge(nilStyles)
	if s3.Updates != 0 {
		t.Errorf("Merge nil updates = %d", s3.Updates)
	}
	// Merge where other's order omits a rule exercises the defensive fallback.
	other := txcss.NewStyles()
	other.Rules["width"] = 5
	other.RuleOrder = nil
	s3.Merge(other)
	if s3.GetRule("width") != 5 {
		t.Errorf("Merge fallback width = %v", s3.GetRule("width"))
	}
	// Merge in render mode delegates to inline and bumps update count.
	renderInline := txcss.NewStyles()
	r := txcss.NewRenderStyles(nil, txcss.NewStyles(), renderInline)
	r.Merge(other)
	if renderInline.GetRule("width") != 5 {
		t.Errorf("render Merge inline width = %v", renderInline.GetRule("width"))
	}
	emptyRender.Merge(other)
	emptyRender.MergeRules(txcss.RulesMap{"height": 4})
	emptyRender.Reset()

	// MergeRules on non-render styles.
	s4 := txcss.NewStyles()
	s4.MergeRules(txcss.RulesMap{"height": 3, "width": 2})
	if s4.GetRule("height") != 3 || s4.GetRule("width") != 2 {
		t.Errorf("MergeRules = %v", s4.GetRules())
	}

	// Equal variants.
	var nilProvider *txcss.Styles
	if txcss.NewStyles().Equal(nilProvider) {
		t.Error("Equal(typed nil) = true")
	}
	if txcss.NewStyles().Equal(5) {
		t.Error("Equal(int) = true")
	}
	if txcss.NewStyles().Equal(txcss.NewStyles()) != true {
		t.Error("Equal(empty, empty) = false")
	}
}

func TestCoverageStyleRuleValuesEqualAndTransitions(t *testing.T) {
	style := richstyle.MustParseStyle("bold")
	stylePtr := &style
	var nilStylePtr *richstyle.Style
	transition := txcss.NewTransition(1, "linear", 0)
	transA := txcss.NewTransitions()
	transA.Set("width", transition)
	transB := txcss.NewTransitions()
	transB.Set("width", txcss.NewTransition(2, "linear", 0))

	if !txcss.StyleRuleValuesEqual(nil, nil) || txcss.StyleRuleValuesEqual(nil, 1) || txcss.StyleRuleValuesEqual(1, nil) {
		t.Error("nil equality mismatch")
	}
	if !txcss.StyleRuleValuesEqual(style, style) || !txcss.StyleRuleValuesEqual(style, richstyle.MustParseStyle("bold")) {
		t.Error("rich.Style equality mismatch")
	}
	if txcss.StyleRuleValuesEqual(style, "bold") {
		t.Error("rich.Style vs string should be false")
	}
	if !txcss.StyleRuleValuesEqual(stylePtr, stylePtr) || !txcss.StyleRuleValuesEqual(stylePtr, &style) {
		t.Error("*rich.Style equality mismatch")
	}
	if !txcss.StyleRuleValuesEqual(nilStylePtr, nilStylePtr) {
		t.Error("nil *rich.Style equality mismatch")
	}
	if txcss.StyleRuleValuesEqual(nilStylePtr, stylePtr) || txcss.StyleRuleValuesEqual(stylePtr, nilStylePtr) {
		t.Error("nil vs non-nil *rich.Style = true")
	}
	if txcss.StyleRuleValuesEqual(stylePtr, style) {
		t.Error("*rich.Style vs rich.Style = true")
	}
	if !txcss.StyleRuleValuesEqual(transition, transition) || txcss.StyleRuleValuesEqual(transition, "x") {
		t.Error("Transition equality mismatch")
	}
	if !txcss.StyleRuleValuesEqual(transA, transA) || txcss.StyleRuleValuesEqual(transA, "x") {
		t.Error("Transitions equality mismatch")
	}
	if !txcss.StyleRuleValuesEqual(transA, map[string]txcss.Transition{"width": transition}) {
		t.Error("Transitions vs map equality failed")
	}
	if txcss.StyleRuleValuesEqual(transA, transB) {
		t.Error("Transitions different values should be false")
	}
	if !txcss.StyleRuleValuesEqual(map[string]txcss.Transition{"width": transition}, map[string]txcss.Transition{"width": transition}) {
		t.Error("map vs map equal failed")
	}
	if txcss.StyleRuleValuesEqual(map[string]txcss.Transition{"width": transition}, map[string]txcss.Transition{"width": transition, "height": transition}) {
		t.Error("map length mismatch = true")
	}
	if txcss.StyleRuleValuesEqual(map[string]txcss.Transition{"width": transition}, map[string]txcss.Transition{"height": transition}) {
		t.Error("map missing key = true")
	}
	if txcss.StyleRuleValuesEqual(map[string]txcss.Transition{"width": transition}, map[string]txcss.Transition{"width": txcss.NewTransition(2, "linear", 0)}) {
		t.Error("map different value = true")
	}
	if !txcss.StyleRuleValuesEqual(map[string]txcss.Transition{"width": transition}, transA) {
		t.Error("map vs Transitions equal failed")
	}
	if txcss.StyleRuleValuesEqual(map[string]txcss.Transition{"width": transition}, "x") {
		t.Error("map vs non-transition = true")
	}
	if txcss.StyleRuleValuesEqual(transA, map[string]txcss.Transition{"height": transition}) {
		t.Error("Transitions missing key = true")
	}
	if txcss.StyleRuleValuesEqual(transA, map[string]txcss.Transition{"width": txcss.NewTransition(3, "linear", 0)}) {
		t.Error("Transitions map diff value = true")
	}
	if !txcss.StyleRuleValuesEqual(1, 1.0) || txcss.StyleRuleValuesEqual(1, "1") {
		t.Error("number equality mismatch")
	}
	if !txcss.StyleRuleValuesEqual("a", "a") || txcss.StyleRuleValuesEqual("a", "b") {
		t.Error("fallback equality mismatch")
	}

	// Direct styleTransitionsEqualMap branches.
	if txcss.StyleTransitionsEqualMap(transA, map[string]txcss.Transition{"width": transition, "height": transition}) {
		t.Error("length mismatch = true")
	}
	if txcss.StyleTransitionsEqualMap(transA, map[string]txcss.Transition{"height": transition}) {
		t.Error("missing key = true")
	}
	if txcss.StyleTransitionsEqualMap(transA, map[string]txcss.Transition{"width": txcss.NewTransition(9, "linear", 0)}) {
		t.Error("value mismatch = true")
	}
	if !txcss.StyleTransitionsEqualMap(transA, map[string]txcss.Transition{"width": transition}) {
		t.Error("equal map = false")
	}

	// cssRulesEqual missing key branch.
	first := txcss.RulesMap{"a": 1, "b": 2}
	second := txcss.RulesMap{"a": 1, "c": 2}
	if txcss.CssRulesEqual(first, second) {
		t.Error("cssRulesEqual missing key = true")
	}
	if txcss.CssRulesEqual(txcss.RulesMap{"a": 1}, txcss.RulesMap{"a": 2}) {
		t.Error("cssRulesEqual different value = true")
	}
	if !txcss.CssRulesEqual(txcss.RulesMap{"a": 1}, txcss.RulesMap{"a": 1.0}) {
		t.Error("cssRulesEqual equal numbers = false")
	}
}

func TestCoverageStylesCSSLinesAndRenderStyles(t *testing.T) {
	// styleRuleStringValue / styleStyleStringValue.
	if got := txcss.StyleRuleStringValue(nil); got != "None" {
		t.Errorf("styleRuleStringValue(nil) = %q", got)
	}
	if got := txcss.StyleRuleStringValue("text"); got != "text" {
		t.Errorf("styleRuleStringValue(string) = %q", got)
	}
	style := richstyle.MustParseStyle("bold")
	if got := txcss.StyleStyleStringValue(style); got == "" {
		t.Error("styleStyleStringValue(rich.Style) empty")
	}
	if got := txcss.StyleStyleStringValue(&style); got == "" {
		t.Error("styleStyleStringValue(*rich.Style) empty")
	}
	if got := txcss.StyleStyleStringValue((*richstyle.Style)(nil)); got != "None" {
		t.Errorf("styleStyleStringValue(nil *Style) = %q", got)
	}
	if got := txcss.StyleStyleStringValue(nil); got != "None" {
		t.Errorf("styleStyleStringValue(nil) = %q", got)
	}
	if got := txcss.StyleStyleStringValue("raw"); got != "raw" {
		t.Errorf("styleStyleStringValue(string) = %q", got)
	}
	if got := txcss.StyleScalarPtrString(nil); got != "None" {
		t.Errorf("styleScalarPtrString(nil) = %q", got)
	}
	if got := txcss.StyleScalarPtrString(&txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitCells}); got == "" {
		t.Error("styleScalarPtrString non-nil empty")
	}

	// CSSLines branches: only constrain_x, constrain_y, subtitle-text-style,
	// pointer hatch and nil border edge value.
	s := txcss.NewStyles()
	s.Rules["constrain_x"] = "none"
	s.Rules["hatch"] = &txcss.HatchStyle{Character: "x", Color: txcolor.NewColor(255, 0, 0)}
	s.Rules["border_subtitle_text_style"] = "bold"
	lines := s.CSSLines()
	joined := ""
	for _, line := range lines {
		joined += line + "\n"
	}
	if !containsSubstring(joined, "constrain-x: none") {
		t.Errorf("CSSLines constrain-x missing: %q", joined)
	}
	if !containsSubstring(joined, "hatch: \"x\"") {
		t.Errorf("CSSLines pointer hatch missing: %q", joined)
	}
	if !containsSubstring(joined, "subtitle-text-style:") {
		t.Errorf("CSSLines subtitle-text-style missing: %q", joined)
	}
	s2 := txcss.NewStyles()
	s2.Rules["constrain_y"] = "inside"
	if got := s2.CSS(); !containsSubstring(got, "constrain-y: inside") {
		t.Errorf("CSSLines constrain-y missing: %q", got)
	}
	// Border edge with nil value is skipped.
	s3 := txcss.NewStyles()
	s3.Rules["border_top"] = nil
	if got := s3.CSSLines(); len(got) != 0 {
		t.Errorf("CSSLines nil border edge = %v", got)
	}
	// Border with all equal edges.
	s4 := txcss.NewStyles()
	s4.SetBorder([]any{"solid", "red"})
	if got := s4.CSS(); !containsSubstring(got, "border: solid") {
		t.Errorf("CSSLines equal border = %q", got)
	}

	// NewRenderStyles with nil base/inline and CSSLines in render mode.
	r := txcss.NewRenderStyles(nil, nil, nil)
	if r.Base() == nil || r.Inline() == nil {
		t.Error("NewRenderStyles nil defaults are nil")
	}
	if got := r.CSSLines(); len(got) != 0 {
		t.Errorf("empty render CSSLines = %v", got)
	}
	if r.RichStyle().IsNull() == false {
		t.Error("RichStyle(nil node) should be null")
	}
	r2 := txcss.NewRenderStyles("not-a-node", txcss.NewStyles(), txcss.NewStyles())
	if !r2.RichStyle().IsNull() {
		t.Error("RichStyle(non-node) should be null")
	}
	node := newMockStyleNode()
	node.richStyle = style
	r3 := txcss.NewRenderStyles(node, nil, nil)
	if !r3.RichStyle().Equal(style) {
		t.Errorf("RichStyle(node) = %v", r3.RichStyle())
	}
	// RenderStyles Equal.
	if !r.Equal(txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())) {
		t.Error("two empty renders should be equal")
	}
	different := txcss.NewRenderStyles("not-a-node", txcss.NewStyles(txcss.WithStylesRules(txcss.RulesMap{"width": 1})), txcss.NewStyles())
	if r.Equal(different) {
		t.Error("empty render should not equal differing render")
	}
	_ = r2
	if r.Equal(nil) || r.Equal("x") {
		t.Error("Equal non-render or nil = true")
	}
	base := txcss.NewStyles()
	base.SetWidth(1)
	inline := txcss.NewStyles()
	inline.SetWidth(2)
	ra := txcss.NewRenderStyles(nil, base, inline)
	rb := txcss.NewRenderStyles(nil, base.Copy(), inline.Copy())
	if !ra.Equal(rb) {
		t.Error("Equal render copies = false")
	}
	inline.SetWidth(3)
	if ra.Equal(rb) {
		t.Error("Equal after mutation = true")
	}
	// RenderStyles with nil baseStyles/inlineStyles fields.
	empty := &txcss.RenderStyles{}
	if empty.Equal(ra) {
		t.Error("empty Equal = true")
	}
	empty2 := &txcss.RenderStyles{}
	if !empty.Equal(empty2) {
		t.Error("both empty RenderStyles should be equal")
	}
	if empty.CacheKey() != 0 {
		t.Errorf("empty CacheKey = %d", empty.CacheKey())
	}
	// HasAnyRules.
	if ra.HasAnyRules("width") != true || ra.HasAnyRules("height") != false {
		t.Error("HasAnyRules mismatch")
	}
	if empty.HasAnyRules("width") {
		t.Error("empty HasAnyRules = true")
	}
}

func containsSubstring(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

var _ = math.IsNaN

func reflectValueOfAny(value any) reflect.Value {
	if value == nil {
		return reflect.Value{}
	}
	return reflect.ValueOf(value)
}

// ---------------------------------------------------------------------------
// theme.go provider reflection helpers
// ---------------------------------------------------------------------------

type ccwThemeMapValueProvider struct{ themes map[string]Theme }

func (p ccwThemeMapValueProvider) AvailableThemes() map[string]Theme { return p.themes }

type ccwThemeMapPtrProvider struct{ themes map[string]*Theme }

func (p ccwThemeMapPtrProvider) AvailableThemes() map[string]*Theme { return p.themes }

type ccwThemeMethodAny struct{ value any }

func (p ccwThemeMethodAny) AvailableThemes() any { return p.value }

type ccwThemeMethodAnyMap struct{ value map[string]any }

func (p ccwThemeMethodAnyMap) AvailableThemes() map[string]any { return p.value }

type ccwThemeMethodAnySlice struct{ value []any }

func (p ccwThemeMethodAnySlice) AvailableThemes() []any { return p.value }

type ccwThemeMethodSlice struct{ themes []Theme }

func (p ccwThemeMethodSlice) AvailableThemes() []Theme { return p.themes }

type ccwThemeMethodPointerSlice struct{ themes []*Theme }

func (p ccwThemeMethodPointerSlice) AvailableThemes() []*Theme { return p.themes }

type ccwThemeMethodMap struct{ themes map[string]Theme }

func (p ccwThemeMethodMap) AvailableThemes() map[string]Theme { return p.themes }

type ccwThemeFieldProvider struct {
	AvailableThemes map[string]Theme
}

type ccwThemePointerFieldProvider struct {
	AvailableThemes *map[string]Theme
}

type ccwThemeSetterFunc struct{ called string }

func (s *ccwThemeSetterFunc) SetTheme(name string) { s.called = name }

type ccwThemeSetterError struct{ called string }

func (s *ccwThemeSetterError) SetTheme(name string) error { s.called = name; return nil }

type ccwThemeSetterAny struct{ called any }

func (s *ccwThemeSetterAny) SetTheme(value any) { s.called = value }

type ccwThemeSetterNamed struct{ called any }

func (s *ccwThemeSetterNamed) SetTheme(value namedThemeName) { s.called = value }

type namedThemeName string

type ccwThemeFieldSetter struct {
	Theme string
}

type ccwThemeNamedStruct struct{ Name string }

type ccwThemeUnknownStruct struct{ Other int }

type ccwNoThemeSetter struct{}

func TestCoverageThemeProviderHelpers(t *testing.T) {
	if themes := themeProviderAvailableThemes(nil); themes != nil {
		t.Errorf("themeProviderAvailableThemes(nil) = %v", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMapPtrProvider{themes: map[string]*Theme{"a": {Name: "a"}, "nil": nil}}); len(themes) != 1 || themes[0].Name != "a" {
		t.Errorf("map ptr provider = %v", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMapValueProvider{themes: map[string]Theme{"a": {Name: "a"}}}); len(themes) != 1 || themes[0].Name != "a" {
		t.Errorf("map value provider = %v", themes)
	}
	// Method returning a slice of Theme values.
	if themes := themeProviderAvailableThemes(ccwThemeMethodSlice{themes: []Theme{{Name: "a"}, {Name: "b"}}}); len(themes) != 2 || themes[1].Name != "b" {
		t.Errorf("slice method provider = %v", themes)
	}
	// Method returning a slice of *Theme values, including nil entries.
	if themes := themeProviderAvailableThemes(ccwThemeMethodPointerSlice{themes: []*Theme{{Name: "a"}, nil}}); len(themes) != 1 || themes[0].Name != "a" {
		t.Errorf("pointer slice method provider = %v", themes)
	}
	// Method returning a map[string]Theme.
	if themes := themeProviderAvailableThemes(ccwThemeMethodMap{themes: map[string]Theme{"a": {Name: "a"}}}); len(themes) != 1 || themes[0].Name != "a" {
		t.Errorf("map method provider = %v", themes)
	}
	// Interface results: a slice through an interface works; a bare Theme
	// through an interface dereferences to a struct and yields no themes.
	if themes := themeProviderAvailableThemes(ccwThemeMethodAny{value: Theme{Name: "iface-theme"}}); len(themes) != 0 {
		t.Errorf("bare interface Theme provider = %v, want none", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMethodAny{value: &Theme{Name: "iface-ptr"}}); len(themes) != 0 {
		t.Errorf("bare interface *Theme provider = %v, want none", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMethodAny{value: []Theme{{Name: "iface-slice"}}}); len(themes) != 1 || themes[0].Name != "iface-slice" {
		t.Errorf("interface slice provider = %v", themes)
	}
	// Map and slice values of interface type exercise the pointer/interface
	// loop in themeProviderThemeFromValue.
	if themes := themeProviderAvailableThemes(ccwThemeMethodAnyMap{value: map[string]any{
		"value": Theme{Name: "map-value"}, "ptr": &Theme{Name: "map-ptr"}, "nil": nil, "num": 5,
	}}); len(themes) != 2 {
		t.Errorf("map any provider = %v", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMethodAnySlice{value: []any{
		Theme{Name: "slice-value"}, &Theme{Name: "slice-ptr"}, (*Theme)(nil), nil, 5,
	}}); len(themes) != 2 {
		t.Errorf("slice any provider = %v", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMethodAny{value: nil}); len(themes) != 0 {
		t.Errorf("interface nil provider = %v", themes)
	}
	var nilPtr *Theme
	if themes := themeProviderAvailableThemes(ccwThemeMethodAny{value: nilPtr}); len(themes) != 0 {
		t.Errorf("interface nil *Theme provider = %v", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemeMethodAny{value: 5}); len(themes) != 0 {
		t.Errorf("interface int provider = %v", themes)
	}
	// Field based providers.
	if themes := themeProviderAvailableThemes(ccwThemeFieldProvider{AvailableThemes: map[string]Theme{"a": {Name: "field"}}}); len(themes) != 1 || themes[0].Name != "field" {
		t.Errorf("field provider = %v", themes)
	}
	if themes := themeProviderAvailableThemes(&ccwThemeFieldProvider{AvailableThemes: map[string]Theme{"a": {Name: "field-ptr"}}}); len(themes) != 1 || themes[0].Name != "field-ptr" {
		t.Errorf("field ptr provider = %v", themes)
	}
	if themes := themeProviderAvailableThemes(ccwThemePointerFieldProvider{AvailableThemes: nil}); len(themes) != 0 {
		t.Errorf("nil pointer field provider = %v", themes)
	}
	// No provider at all.
	if themes := themeProviderAvailableThemes(ccwNoThemeSetter{}); themes != nil {
		t.Errorf("no provider = %v", themes)
	}

	// themeProviderThemeFromValue inputs.
	cases := []struct {
		name string
		in   any
		want string
		nilW bool
	}{
		{"nil", nil, "", true},
		{"*Theme", &Theme{Name: "p"}, "p", false},
		{"Theme", Theme{Name: "v"}, "v", false},
		{"nil *Theme", (*Theme)(nil), "", true},
		{"Name struct", ccwThemeNamedStruct{Name: "named"}, "named", false},
		{"*Name struct", &ccwThemeNamedStruct{Name: "named-ptr"}, "named-ptr", false},
		{"unknown struct", ccwThemeUnknownStruct{Other: 1}, "", true},
		{"string", "x", "", true},
	}
	for _, tc := range cases {
		got := themeProviderThemeFromValue(reflectValueOfAny(tc.in))
		if tc.nilW {
			if got != nil {
				t.Errorf("themeProviderThemeFromValue(%s) = %v, want nil", tc.name, got)
			}
			continue
		}
		if got == nil || got.Name != tc.want {
			t.Errorf("themeProviderThemeFromValue(%s) = %v, want %q", tc.name, got, tc.want)
		}
	}
	if got := themeProviderMapValues(nil); len(got) != 0 {
		t.Errorf("themeProviderMapValues(nil) = %v", got)
	}

	// themeProviderSetTheme variants.
	themeProviderSetTheme(nil, "dark")
	fnSetter := &ccwThemeSetterFunc{}
	themeProviderSetTheme(fnSetter, "dark")
	if fnSetter.called != "dark" {
		t.Errorf("SetTheme func called = %q", fnSetter.called)
	}
	errSetter := &ccwThemeSetterError{}
	themeProviderSetTheme(errSetter, "light")
	if errSetter.called != "light" {
		t.Errorf("SetTheme error called = %q", errSetter.called)
	}
	anySetter := &ccwThemeSetterAny{}
	themeProviderSetTheme(anySetter, "textual-dark")
	if anySetter.called != "textual-dark" {
		t.Errorf("SetTheme any called = %v", anySetter.called)
	}
	namedSetter := &ccwThemeSetterNamed{}
	themeProviderSetTheme(namedSetter, "textual-light")
	if namedSetter.called != nil {
		t.Errorf("SetTheme named mismatch should not be called, got %v", namedSetter.called)
	}
	fieldSetter := &ccwThemeFieldSetter{}
	themeProviderSetTheme(fieldSetter, "textual-dark")
	if fieldSetter.Theme != "textual-dark" {
		t.Errorf("Theme field = %q", fieldSetter.Theme)
	}
	// Value with no setter is a no-op.
	themeProviderSetTheme(ccwNoThemeSetter{}, "dark")
}

// ---------------------------------------------------------------------------
// system_commands.go
// ---------------------------------------------------------------------------

type ccwSysScreen struct{}

type ccwSysSliceProvider struct{ entries []SystemCommandEntry }

func (p ccwSysSliceProvider) GetSystemCommands(screen any) []SystemCommandEntry {
	return p.entries
}

type ccwSysNoArgSliceProvider struct{ entries []SystemCommandEntry }

func (p ccwSysNoArgSliceProvider) GetSystemCommands() []SystemCommandEntry { return p.entries }

type ccwSysSeqProvider struct{ entries []SystemCommandEntry }

func (p ccwSysSeqProvider) GetSystemCommands(screen any) iter.Seq[SystemCommandEntry] {
	return func(yield func(SystemCommandEntry) bool) {
		for _, entry := range p.entries {
			if !yield(entry) {
				return
			}
		}
	}
}

type ccwSysNoArgSeqProvider struct{ entries []SystemCommandEntry }

func (p ccwSysNoArgSeqProvider) GetSystemCommands() iter.Seq[SystemCommandEntry] {
	return func(yield func(SystemCommandEntry) bool) {
		for _, entry := range p.entries {
			if !yield(entry) {
				return
			}
		}
	}
}

type ccwSysAnySliceProvider struct{ entries []any }

func (p ccwSysAnySliceProvider) GetSystemCommands(screen any) []any { return p.entries }

type ccwSysReflectStringArg struct {
	entries []SystemCommandEntry
	screen  string
}

func (p *ccwSysReflectStringArg) GetSystemCommands(screen string) []SystemCommandEntry {
	p.screen = screen
	return p.entries
}

type ccwSysReflectNoResult struct{}

func (p ccwSysReflectNoResult) GetSystemCommands() {}

type ccwSysReflectTwoArgs struct{}

func (p ccwSysReflectTwoArgs) GetSystemCommands(a, b int) []SystemCommandEntry { return nil }

type ccwSysReflectUnsupported struct{}

func (p ccwSysReflectUnsupported) GetSystemCommands() int { return 1 }

type ccwSysReflectError struct{ err error }

func (p ccwSysReflectError) GetSystemCommands() ([]SystemCommandEntry, error) {
	return []SystemCommandEntry{{Title: "ok"}}, p.err
}

type ccwSysReflectAny struct{ value any }

func (p ccwSysReflectAny) GetSystemCommands() any { return p.value }

type ccwSysNoMethod struct{}

type ccwSysNamedBool bool

type ccwSysFieldStruct struct {
	Title    string
	Help     string
	Callback any
	Discover bool
}

type ccwSysPositionalStruct struct {
	hidden string
	A      string
	B      string
	C      any
}

func ccwSysSeq(values ...SystemCommandEntry) iter.Seq[SystemCommandEntry] {
	return func(yield func(SystemCommandEntry) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}

func TestCoverageSystemCommandsFastPaths(t *testing.T) {
	if entries, err := systemCommandsOf(nil, nil); entries != nil || err != nil {
		t.Errorf("systemCommandsOf(nil) = %v, %v", entries, err)
	}
	if _, err := systemCommandsOf(ccwSysNoMethod{}, nil); err == nil {
		t.Error("systemCommandsOf(no method) should error")
	}
	entries := []SystemCommandEntry{{Title: "one", Help: "help", Callback: "cb", Discover: true}}
	if got, err := systemCommandsOf(ccwSysSliceProvider{entries: entries}, nil); err != nil || len(got) != 1 || got[0].Title != "one" {
		t.Errorf("slice provider = %v, %v", got, err)
	}
	if got, err := systemCommandsOf(ccwSysNoArgSliceProvider{entries: entries}, nil); err != nil || len(got) != 1 {
		t.Errorf("no-arg slice provider = %v, %v", got, err)
	}
	if got, err := systemCommandsOf(ccwSysSeqProvider{entries: entries}, nil); err != nil || len(got) != 1 {
		t.Errorf("seq provider = %v, %v", got, err)
	}
	if got, err := systemCommandsOf(ccwSysNoArgSeqProvider{entries: entries}, nil); err != nil || len(got) != 1 {
		t.Errorf("no-arg seq provider = %v, %v", got, err)
	}
	if got, err := systemCommandsOf(ccwSysAnySliceProvider{entries: []any{entries[0], map[string]any{"title": "mapped"}}}, nil); err != nil || len(got) != 2 || got[1].Title != "mapped" {
		t.Errorf("any slice provider = %v, %v", got, err)
	}

	// Reflection fallback with a typed screen argument.
	typed := &ccwSysReflectStringArg{entries: entries}
	if got, err := systemCommandsOf(typed, "screen"); err != nil || len(got) != 1 || typed.screen != "screen" {
		t.Errorf("reflection string arg = %v, %v (screen %q)", got, err, typed.screen)
	}
	// Incompatible screen becomes the zero value.
	typed.screen = ""
	if got, err := systemCommandsOf(typed, ccwSysScreen{}); err != nil || len(got) != 1 || typed.screen != "" {
		t.Errorf("reflection incompatible arg = %v, %v (screen %q)", got, err, typed.screen)
	}
	// Integer screens are convertible to string (rune conversion).
	typed.screen = ""
	if _, err := systemCommandsOf(typed, 123); err != nil || typed.screen != "{" {
		t.Errorf("reflection convertible arg screen = %q, %v", typed.screen, err)
	}
	// No results.
	if got, err := systemCommandsOf(ccwSysReflectNoResult{}, nil); err != nil || got != nil {
		t.Errorf("reflection no result = %v, %v", got, err)
	}
	// Unsupported signature.
	if _, err := systemCommandsOf(ccwSysReflectTwoArgs{}, nil); err == nil {
		t.Error("reflection two args should error")
	}
	// Unsupported result type.
	if _, err := systemCommandsOf(ccwSysReflectUnsupported{}, nil); err == nil {
		t.Error("reflection unsupported result should error")
	}
	// Error propagation.
	sentinel := errors.New("boom")
	if _, err := systemCommandsOf(ccwSysReflectError{err: sentinel}, nil); !errors.Is(err, sentinel) {
		t.Errorf("reflection error = %v, want boom", err)
	}
	if got, err := systemCommandsOf(ccwSysReflectError{}, nil); err != nil || len(got) != 1 {
		t.Errorf("reflection nil error = %v, %v", got, err)
	}
	// Reflection with []any result.
	anyApp := ccwSysReflectAny{value: []any{entries[0]}}
	if got, err := systemCommandsOf(anyApp, nil); err != nil || len(got) != 1 {
		t.Errorf("reflection []any = %v, %v", got, err)
	}
	// Reflection with []SystemCommandEntry result.
	if got, err := systemCommandsOf(ccwSysReflectAny{value: entries}, nil); err != nil || len(got) != 1 {
		t.Errorf("reflection []SystemCommandEntry = %v, %v", got, err)
	}
	// Reflection with nil result.
	if got, err := systemCommandsOf(ccwSysReflectAny{value: nil}, nil); err != nil || got != nil {
		t.Errorf("reflection nil = %v, %v", got, err)
	}
	// Reflection result containing a convert error reports unsupported.
	if got, err := systemCommandsOf(ccwSysReflectAny{value: []any{5}}, nil); err == nil || got != nil {
		t.Errorf("reflection bad []any = %v, %v", got, err)
	}
	// Reflection unsupported result type via any.
	if _, err := systemCommandsOf(ccwSysReflectAny{value: 5}, nil); err == nil {
		t.Error("reflection any int should error")
	}
}

func TestCoverageSystemCommandsProviderMethods(t *testing.T) {
	entries := []SystemCommandEntry{
		{Title: "Zebra", Help: "stripes", Callback: "z", Discover: true},
		{Title: "Alpha", Callback: "a", Discover: false},
		{Title: "Beta", Help: "", Callback: "b", Discover: true},
	}
	provider := NewSystemCommandsProvider(ccwSysSliceProvider{entries: entries}, nil, WithSystemCommandsMatchStyle(Style{}))
	if provider.MatchStyle == nil {
		t.Error("MatchStyle not set")
	}
	matcher := provider.Matcher("Beta", true)
	if matcher == nil {
		t.Fatal("Matcher returned nil")
	}
	discover := provider.Discover()
	if len(discover) != 2 || discover[0].Display != "Beta" || discover[1].Display != "Zebra" {
		t.Errorf("Discover = %+v", discover)
	}
	if discover[0].Help != nil {
		t.Errorf("Beta help = %v, want nil", discover[0].Help)
	}
	if discover[1].Help == nil || *discover[1].Help != "stripes" {
		t.Errorf("Zebra help = %v", discover[1].Help)
	}
	if discover[0].Prompt() != "Beta" || discover[0].Score() != 0 {
		t.Error("discovery hit helpers mismatch")
	}
	hits := provider.Search("Beta")
	if len(hits) != 1 || hits[0].Command != "b" || hits[0].Help != nil {
		t.Errorf("Search Beta = %+v", hits)
	}
	hits = provider.Search("Zebra")
	if len(hits) != 1 || hits[0].Help == nil || *hits[0].Help != "stripes" || hits[0].Prompt() == nil {
		t.Errorf("Search Zebra = %+v", hits)
	}
	// Nil provider methods.
	var nilProvider *SystemCommandsProvider
	if nilProvider.Discover() != nil || nilProvider.Search("x") != nil || nilProvider.Commands() != nil {
		t.Error("nil provider methods should return nil")
	}
	empty := &SystemCommandsProvider{}
	if empty.Commands() != nil {
		t.Error("nil app provider Commands = non-nil")
	}
	// Provider Commands with conversion error returns nil.
	bad := NewSystemCommandsProvider(ccwSysReflectAny{value: 5}, nil)
	if bad.Commands() != nil {
		t.Error("bad provider Commands should be nil")
	}
	// Matcher with case sensitivity false path.
	_ = NewSystemCommandsProvider(ccwSysSliceProvider{}, nil).Matcher("x")
}

func TestCoverageSystemCommandEntryConversions(t *testing.T) {
	// systemCommandEntryFromValue variants.
	base := SystemCommandEntry{Title: "base", Help: "h", Callback: "c", Discover: true}
	if got, err := systemCommandEntryFromValue(base); err != nil || got != base {
		t.Errorf("from value = %v, %v", got, err)
	}
	if _, err := systemCommandEntryFromValue(nil); err == nil {
		t.Error("nil value should error")
	}
	var nilPtr *SystemCommandEntry
	if _, err := systemCommandEntryFromValue(nilPtr); err == nil {
		t.Error("nil pointer should error")
	}
	if got, err := systemCommandEntryFromValue(&base); err != nil || got.Title != "base" {
		t.Errorf("from pointer = %v, %v", got, err)
	}
	anonymous := struct {
		Title    string
		Help     string
		Callback any
		Discover bool
	}{Title: "anon", Help: "ah", Callback: "ac", Discover: false}
	if got, err := systemCommandEntryFromValue(anonymous); err != nil || got.Title != "anon" || got.Discover {
		t.Errorf("from anonymous struct = %v, %v", got, err)
	}
	positional := ccwSysPositionalStruct{hidden: "h", A: "pos", B: "ph", C: "pc"}
	if got, err := systemCommandEntryFromValue(positional); err != nil || got.Title != "pos" || got.Help != "ph" || !got.Discover {
		t.Errorf("from positional = %v, %v", got, err)
	}
	sliceValue := []any{"slice", "sh", "sc", true}
	if got, err := systemCommandEntryFromValue(sliceValue); err != nil || got.Title != "slice" || !got.Discover {
		t.Errorf("from slice = %v, %v", got, err)
	}
	if _, err := systemCommandEntryFromValue(5); err == nil {
		t.Error("int should error")
	}
	if got, err := systemCommandEntryFromValue(map[string]any{"title": "map", "help": "mh", "callback": "mc"}); err != nil || got.Title != "map" || got.Help != "mh" {
		t.Errorf("from map = %v, %v", got, err)
	}

	// systemCommandEntryFromFields positional details.
	if _, err := systemCommandEntryFromFields([]any{"a", "b"}); err == nil {
		t.Error("short fields should error")
	}
	if _, err := systemCommandEntryFromFields([]any{5, "b", "c"}); err == nil {
		t.Error("non-string title should error")
	}
	if got, err := systemCommandEntryFromFields([]any{"t", 5, "cb"}); err != nil || got.Help != "" || !got.Discover {
		t.Errorf("non-string help = %v, %v", got, err)
	}
	if got, err := systemCommandEntryFromFields([]any{"t", "h", "cb", false}); err != nil || got.Discover {
		t.Errorf("discover false = %v, %v", got, err)
	}
	if got, err := systemCommandEntryFromFields([]any{"t", "h", "cb", ccwSysNamedBool(false)}); err != nil || got.Discover {
		t.Errorf("named bool discover = %v, %v", got, err)
	}
	if got, err := systemCommandEntryFromFields([]any{"t", "h", "cb", nil}); err != nil || !got.Discover {
		t.Errorf("nil discover = %v, %v", got, err)
	}
	if got, err := systemCommandEntryFromFields([]any{"t", "h", "cb", 5}); err != nil || !got.Discover {
		t.Errorf("non-bool discover = %v, %v", got, err)
	}

	// systemCommandEntryFromStruct named and positional variants.
	named := ccwSysFieldStruct{Title: "named", Help: "nh", Callback: "nc", Discover: false}
	if got, err := systemCommandEntryFromValue(named); err != nil || got.Title != "named" || got.Help != "nh" || got.Discover {
		t.Errorf("named struct = %v, %v", got, err)
	}
	if _, err := systemCommandEntryFromValue(struct{}{}); err == nil {
		t.Error("empty struct should error")
	}

	// systemCommandEntryFromMap branches.
	if _, err := systemCommandEntryFromMap(map[string]any{"help": "h"}); err == nil {
		t.Error("map without title should error")
	}
	if _, err := systemCommandEntryFromMap(map[string]any{"title": 5}); err == nil {
		t.Error("map non-string title should error")
	}
	got, err := systemCommandEntryFromMap(map[string]any{"TITLE": "upper", "HELP": 5, "CALLBACK": "cb", "DISCOVER": false})
	if err != nil || got.Title != "upper" || got.Help != "" || got.Callback != "cb" || got.Discover {
		t.Errorf("map case-insensitive = %v, %v", got, err)
	}
}

func TestCoverageSystemCommandEntriesFromReflect(t *testing.T) {
	if got, ok := systemCommandEntriesFromReflect(reflect.Value{}); !ok || got != nil {
		t.Errorf("invalid reflect = %v, %v", got, ok)
	}
	entries := []SystemCommandEntry{{Title: "a"}}
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf(entries)); !ok || len(got) != 1 {
		t.Errorf("[]SystemCommandEntry = %v, %v", got, ok)
	}
	seq := ccwSysSeq(entries...)
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf(seq)); !ok || len(got) != 1 {
		t.Errorf("iter.Seq[SystemCommandEntry] = %v, %v", got, ok)
	}
	anySeq := iter.Seq[any](func(yield func(any) bool) {
		yield(SystemCommandEntry{Title: "seq"})
		yield(map[string]any{"title": "mapped"})
	})
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf(anySeq)); !ok || len(got) != 2 || got[1].Title != "mapped" {
		t.Errorf("iter.Seq[any] = %v, %v", got, ok)
	}
	badSeq := iter.Seq[any](func(yield func(any) bool) { yield(5) })
	if _, ok := systemCommandEntriesFromReflect(reflect.ValueOf(badSeq)); ok {
		t.Error("bad iter.Seq[any] = ok")
	}
	var nilSlicePtr *[]SystemCommandEntry
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf(nilSlicePtr)); !ok || got != nil {
		t.Errorf("nil pointer = %v, %v", got, ok)
	}
	slicePtr := &entries
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf(slicePtr)); !ok || len(got) != 1 {
		t.Errorf("pointer to slice = %v, %v", got, ok)
	}
	if _, ok := systemCommandEntriesFromReflect(reflect.ValueOf(5)); ok {
		t.Error("int = ok")
	}
	if _, ok := systemCommandEntriesFromReflect(reflect.ValueOf([]any{5})); ok {
		t.Error("[]any with int = ok")
	}
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf([]any{entries[0]})); !ok || len(got) != 1 {
		t.Errorf("[]any = %v, %v", got, ok)
	}
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf([1]SystemCommandEntry{{Title: "arr"}})); !ok || len(got) != 1 || got[0].Title != "arr" {
		t.Errorf("array = %v, %v", got, ok)
	}
	if got, ok := systemCommandEntriesFromReflect(reflect.ValueOf([]any{entries[0]})); !ok || len(got) != 1 {
		t.Errorf("[]any valid = %v, %v", got, ok)
	}
}

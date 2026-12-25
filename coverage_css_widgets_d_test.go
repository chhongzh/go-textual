package textual

// coverage_css_widgets_d_test.go adds coverage tests for css_stylesheet.go.

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

func TestCoverageStylesheetErrorsHelpers(t *testing.T) {
	// NewStylesheetParseError with nil errors and nil receiver methods.
	nilErr := NewStylesheetParseError(nil)
	if nilErr.Error() != "" || nilErr.Errors != nil {
		t.Errorf("nil parse error = %q, %v", nilErr.Error(), nilErr.Errors)
	}
	var nilParseErr *StylesheetParseError
	if nilParseErr.Error() != "" || nilParseErr.Unwrap() != nil || nilParseErr.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Error("nil StylesheetParseError methods = unexpected")
	}
	// Error with empty message but errors set.
	errs := NewStylesheetErrors([]txcss.RuleSet{{
		Errors: []txcss.RuleError{{Token: txcsstokenizer.Token{Location: [2]int{0, 0}, Code: "x { bad: x; }"}, Message: "bad"}},
	}})
	parseErr := &StylesheetParseError{Errors: errs}
	if parseErr.Error() != errs.Summary() {
		t.Errorf("parse error fallback = %q", parseErr.Error())
	}
	if parseErr.Unwrap() == nil {
		t.Error("Unwrap nil")
	}

	// stylesheetErrorMessageIdentity variants.
	help := txcss.IntegerHelpText("width")
	identityCases := []struct {
		value any
		want  string
	}{
		{"msg", "str:msg"},
		{help, fmt.Sprintf("help:%p", help)},
		{ccwStringerType{label: "str"}, "str:str"},
		{errors.New("boom"), "err:boom"},
		{42, "val:42"},
	}
	for _, tc := range identityCases {
		if got := stylesheetErrorMessageIdentity(tc.value); got != tc.want {
			t.Errorf("stylesheetErrorMessageIdentity(%T) = %q, want %q", tc.value, got, tc.want)
		}
	}

	// stylesheetErrorLocation with ReferencedBy.
	ref := txcsstokenizer.Token{Location: [2]int{0, 0}, Code: "ref code"}
	referenced := txcsstokenizer.Token{Location: [2]int{5, 6}, Code: "token code", ReferencedBy: &txcsstokenizer.ReferencedBy{Location: [2]int{2, 3}, Code: "var code"}}
	line, col, code := stylesheetErrorLocation(referenced)
	if line != 3 || col != 4 || code != "var code" {
		t.Errorf("stylesheetErrorLocation(referenced) = %d %d %q", line, col, code)
	}
	line, col, code = stylesheetErrorLocation(ref)
	if line != 1 || col != 1 || code != "ref code" {
		t.Errorf("stylesheetErrorLocation = %d %d %q", line, col, code)
	}

	// stylesheetErrorPath variants.
	pathCases := []struct {
		name       string
		token      txcsstokenizer.Token
		wantPath   string
		wantWidget string
	}{
		{"no path no var", txcsstokenizer.Token{}, "<unknown>:1:1", ""},
		{"path no var", txcsstokenizer.Token{ReadFrom: txcsstypes.CSSLocation{Path: "foo.tcss"}}, "", ""},
		{"path with var", txcsstokenizer.Token{ReadFrom: txcsstypes.CSSLocation{Path: "foo.tcss", Variable: "@theme"}}, "", " in @theme:1:1"},
		{"no path with var", txcsstokenizer.Token{ReadFrom: txcsstypes.CSSLocation{Variable: "@theme"}}, "<unknown>", " in @theme:1:1"},
	}
	for _, tc := range pathCases {
		path, widget := stylesheetErrorPath(tc.token, 1, 1)
		if tc.name == "path no var" {
			if !strings.HasSuffix(path, "foo.tcss:1:1") || widget != "" {
				t.Errorf("stylesheetErrorPath(%s) = %q, %q", tc.name, path, widget)
			}
			continue
		}
		if tc.name == "path with var" {
			if !strings.HasSuffix(path, "foo.tcss") || widget != tc.wantWidget {
				t.Errorf("stylesheetErrorPath(%s) = %q, %q", tc.name, path, widget)
			}
			continue
		}
		if path != tc.wantPath || widget != tc.wantWidget {
			t.Errorf("stylesheetErrorPath(%s) = %q, %q, want %q, %q", tc.name, path, widget, tc.wantPath, tc.wantWidget)
		}
	}

	// stylesheetErrorMessageText variants.
	textCases := []struct {
		value any
		want  string
	}{
		{nil, "None"},
		{"hello", "hello"},
		{help, help.PlainText()},
		{ccwStringerType{label: "stringer"}, "stringer"},
		{errors.New("error text"), "error text"},
		{42, "42"},
	}
	for _, tc := range textCases {
		if got := stylesheetErrorMessageText(tc.value); got != tc.want {
			t.Errorf("stylesheetErrorMessageText(%T) = %q, want %q", tc.value, got, tc.want)
		}
	}

	// helpIndentSegments with control segments, multi-line text and empty parts.
	segments := []richcore.Segment{
		{Control: []richcore.ControlCode{{Type: richcore.ControlTypeHome}}},
		{Text: "a\n\nb"},
		{Text: ""},
	}
	indented := helpIndentSegments(segments, "> ")
	plain := ""
	for _, seg := range indented {
		plain += seg.Text
	}
	if !strings.Contains(plain, "> a\n\n> b") {
		t.Errorf("helpIndentSegments = %q", plain)
	}
	if len(indented) == 0 || indented[0].Control == nil {
		t.Error("control segment not preserved")
	}

	// StylesheetErrors.Errors deduplicates different message kinds.
	mixed := NewStylesheetErrors([]txcss.RuleSet{{Errors: []txcss.RuleError{
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}}, Message: "same"},
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}}, Message: "same"},
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}}, Message: help},
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}}, Message: 42},
	}}})
	if got := len(mixed.Errors()); got != 3 {
		t.Errorf("mixed Errors len = %d, want 3", got)
	}
	if got := stylesheetErrorMessageText(nil); got != "None" {
		t.Errorf("nil message text = %q", got)
	}
	// Render with a HelpText message and with a nil HelpText.
	helpErrors := NewStylesheetErrors([]txcss.RuleSet{{Errors: []txcss.RuleError{
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}, Code: "x { width: bad; }"}, Message: help},
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}, Code: "x { color: bad; }"}, Message: (*txcss.HelpText)(nil)},
		{Token: txcsstokenizer.Token{Location: [2]int{0, 0}, Code: "x { color: bad; }"}, Message: "plain message"},
	}}})
	rendered := helpErrors.Render(nil, richgeometry.ConsoleOptions{MaxWidth: 20})
	if len(rendered) == 0 || !strings.Contains(segmentsPlainText(rendered), "CSS parsing failed") {
		t.Errorf("helpErrors Render = %v", segmentsPlainText(rendered))
	}
	// Render's HelpText branch with a wide MaxWidth.
	_ = helpErrors.Render(nil, richgeometry.ConsoleOptions{MaxWidth: 2})
	if (*StylesheetErrors)(nil).Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Error("nil StylesheetErrors Render != nil")
	}
}

func TestCoverageStylesheetSourceAndCaches(t *testing.T) {
	// Zero stylesheet cache initialization.
	zero := &Stylesheet{}
	zero.ensureCaches()
	if zero.parseCache == nil || zero.styleParseCache == nil || zero.invalidCSS == nil {
		t.Error("ensureCaches did not initialise caches")
	}

	// sourceLocations handles duplicates, missing entries, and unsorted maps.
	s := NewStylesheet()
	locA := txcsstypes.CSSLocation{Path: "b.tcss"}
	locB := txcsstypes.CSSLocation{Path: "a.tcss"}
	locC := txcsstypes.CSSLocation{Path: "a.tcss", Variable: "@x"}
	s.Source[locA] = CssSource{Content: "a"}
	s.Source[locB] = CssSource{Content: "b"}
	s.Source[locC] = CssSource{Content: "c"}
	s.sourceOrder = []txcsstypes.CSSLocation{locA, locA, {Path: "missing.tcss"}}
	locations := s.sourceLocations()
	if len(locations) != 3 || locations[0] != locA || locations[1] != locB || locations[2] != locC {
		t.Errorf("sourceLocations = %v", locations)
	}

	// setSourceLocked initialises a nil Source map and tracks new keys.
	nilSource := &Stylesheet{}
	nilSource.setSourceLocked(locA, CssSource{Content: "x"})
	if nilSource.Source[locA].Content != "x" || len(nilSource.sourceOrder) != 1 {
		t.Errorf("setSourceLocked = %v %v", nilSource.Source, nilSource.sourceOrder)
	}

	// variableTokens success and failure.
	vars := NewStylesheet(WithStylesheetVariables(map[string]string{"accent": "red"}))
	tokens, err := vars.variableTokens()
	if err != nil || len(tokens) == 0 {
		t.Errorf("variableTokens = %v, %v", tokens, err)
	}
	// Cached on second call.
	if cached, err := vars.variableTokens(); err != nil || len(cached) != len(tokens) {
		t.Errorf("variableTokens cached = %v, %v", cached, err)
	}
	badVars := NewStylesheet(WithStylesheetVariables(map[string]string{"bad": "()"}))
	if _, err := badVars.variableTokens(); err == nil {
		t.Error("variableTokens invalid variables should error")
	}

	// NewStylesheet with nil variables option.
	nilVars := NewStylesheet(WithStylesheetVariables(nil))
	if nilVars.variables == nil {
		t.Error("WithStylesheetVariables(nil) left nil map")
	}
	// SetVariables(nil) resets maps and clears caches.
	vars.SetVariables(nil)
	if vars.variables == nil || vars.variableTokensCache != nil {
		t.Error("SetVariables(nil) did not reset state")
	}

	// NewCssSource options.
	source := NewCssSource("a { color: red; }", true, WithCssSourceTieBreaker(5), WithCssSourceScope("scope"), nil)
	if source.TieBreaker != 5 || source.Scope != "scope" || !source.IsDefaults {
		t.Errorf("NewCssSource = %+v", source)
	}

	// Copy copies variables and sources.
	orig := NewStylesheet(WithStylesheetVariables(map[string]string{"a": "1"}))
	orig.AddSource("* { color: red; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "a.tcss"}))
	copied := orig.Copy()
	if copied.variables["a"] != "1" || len(copied.Source) != 1 {
		t.Errorf("Copy = %v %v", copied.variables, copied.Source)
	}

	// ensureRulesLocked with requireParse true and a parse error.
	withRealStylesBuilder(t)
	bad := NewStylesheet()
	bad.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad.tcss"}))
	if err := bad.Parse(); err == nil {
		t.Fatal("bad Parse should error")
	}
	// Rules on a fresh failing stylesheet returns the parse error.
	bad2 := NewStylesheet()
	bad2.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad2.tcss"}))
	bad2.requireParse = true
	if _, err := bad2.Rules(); err == nil {
		t.Error("Rules should return parse error")
	}
	bad3 := NewStylesheet()
	bad3.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad3.tcss"}))
	bad3.requireParse = true
	if _, err := bad3.RulesMap(); err == nil {
		t.Error("RulesMap should return parse error")
	}
	bad4 := NewStylesheet()
	bad4.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad4.tcss"}))
	bad4.requireParse = true
	if _, err := bad4.CSS(); err == nil {
		t.Error("CSS should return parse error")
	}
	bad5 := NewStylesheet()
	bad5.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad5.tcss"}))
	bad5.requireParse = true
	if _, err := bad5.rulesMapAndRules(); err == nil {
		t.Error("rulesMapAndRules should return parse error")
	}
	// ensureRulesLocked initialises a nil rules slice.
	r := &Stylesheet{}
	if rules, err := r.ensureRulesLocked(); err != nil || rules == nil {
		t.Errorf("ensureRulesLocked zero = %v, %v", rules, err)
	}

	// RulesMap populates SelectorNames on parsed rules.
	good := NewStylesheet()
	good.AddSource("* { color: red; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "good.tcss"}))
	if _, err := good.RulesMap(); err != nil {
		t.Fatalf("RulesMap: %v", err)
	}
	rm, _ := good.RulesMap()
	if len(rm["*"]) != 1 {
		t.Errorf("RulesMap[*] = %v", rm["*"])
	}
	// Parse cache hit.
	if _, err := good.parseRules("* { color: blue; }", txcsstypes.CSSLocation{Path: "cached.tcss"}, false, 0, ""); err != nil {
		t.Fatalf("parseRules: %v", err)
	}
	if _, err := good.parseRules("* { color: blue; }", txcsstypes.CSSLocation{Path: "cached.tcss"}, false, 0, ""); err != nil {
		t.Fatalf("parseRules cached: %v", err)
	}
	// parseRules with invalid variables propagates the token error.
	badVar := NewStylesheet(WithStylesheetVariables(map[string]string{"bad": "()"}))
	if _, err := badVar.parseRules("* { color: red; }", txcsstypes.CSSLocation{Path: "x.tcss"}, false, 0, ""); err == nil || !txcsstokenizer.IsTokenError(err) {
		t.Errorf("parseRules bad variables err = %v (token=%v)", err, txcsstokenizer.IsTokenError(err))
	}

	// ParseStyle on a zero Stylesheet initialises caches before caching.
	visualStyleParserMu.RLock()
	previous := visualStyleParser
	visualStyleParserMu.RUnlock()
	t.Cleanup(func() {
		visualStyleParserMu.Lock()
		visualStyleParser = previous
		visualStyleParserMu.Unlock()
	})
	RegisterVisualStyleParser(func(text string) (any, error) { return "s:" + text, nil })
	zeroSheet := &Stylesheet{}
	if got, err := zeroSheet.ParseStyle("bold"); err != nil || got != "s:bold" {
		t.Errorf("zero ParseStyle = %v, %v", got, err)
	}
	if got, err := zeroSheet.ParseStyle("bold"); err != nil || got != "s:bold" {
		t.Errorf("zero ParseStyle cached = %v, %v", got, err)
	}
}

func TestCoverageStylesheetReflectHelpers(t *testing.T) {
	cases := []struct {
		name string
		val  any
		want []string
		ok   bool
	}{
		{"nil", nil, nil, false},
		{"nil ptr", (*[]string)(nil), nil, false},
		{"slice", []string{"b", "a", "b"}, []string{"a", "b"}, true},
		{"array", [2]string{"b", "a"}, []string{"a", "b"}, true},
		{"any slice", []any{"a", "b"}, []string{"a", "b"}, true},
		{"any slice nil", []any{"a", nil}, nil, false},
		{"any slice int", []any{"a", 1}, nil, false},
		{"map", map[string]int{"b": 1, "a": 2}, []string{"a", "b"}, true},
		{"map non-string key", map[int]string{1: "a"}, nil, false},
		{"string", "b a b", []string{"a", "b"}, true},
		{"int", 5, nil, false},
		{"ptr to slice", &[]string{"x"}, []string{"x"}, true},
	}
	for _, tc := range cases {
		var value reflect.Value
		if tc.val != nil {
			value = reflect.ValueOf(tc.val)
		}
		got, ok := stylesheetReflectStringSet(value)
		if ok != tc.ok {
			t.Errorf("stylesheetReflectStringSet(%s) ok = %v, want %v", tc.name, ok, tc.ok)
			continue
		}
		if tc.ok && (len(got) != len(tc.want) || strings.Join(got, ",") != strings.Join(tc.want, ",")) {
			t.Errorf("stylesheetReflectStringSet(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	// stylesheetCallStringSet.
	if _, ok := stylesheetCallStringSet(nil, "X"); ok {
		t.Error("stylesheetCallStringSet(nil) ok")
	}
	if values, ok := stylesheetCallStringSet(ccwSelectorNameNode{}, "SelectorNames"); !ok || len(values) != 2 {
		t.Errorf("stylesheetCallStringSet = %v, %v", values, ok)
	}
	if _, ok := stylesheetCallStringSet(ccwBadStringSetNode{}, "Classes"); ok {
		t.Error("stylesheetCallStringSet wrong return ok")
	}
	if _, ok := stylesheetCallStringSet(ccwStringSetMethodNode{}, "Classes"); !ok {
		t.Error("stylesheetCallStringSet Classes = false")
	}

	// stylesheetCallString.
	if _, ok := stylesheetCallString(nil, "X"); ok {
		t.Error("stylesheetCallString(nil) ok")
	}
	if got, ok := stylesheetCallString(ccwStringMethodNode{}, "CSSTypeName"); !ok || got != "Type" {
		t.Errorf("stylesheetCallString = %q, %v", got, ok)
	}
	if got, ok := stylesheetCallString(ccwStringPtrMethodNode{}, "Name"); !ok || got != "ptr" {
		t.Errorf("stylesheetCallString ptr = %q, %v", got, ok)
	}
	if _, ok := stylesheetCallString(ccwNilStringPtrMethodNode{}, "Name"); ok {
		t.Error("stylesheetCallString nil ptr ok")
	}
	if _, ok := stylesheetCallString(ccwIntStringMethodNode{}, "Name"); ok {
		t.Error("stylesheetCallString int ok")
	}
	if _, ok := stylesheetCallString(ccwBadStringMethodNode{}, "Name"); ok {
		t.Error("stylesheetCallString wrong signature ok")
	}

	// nodeSelectorNames and nodeClassesKey / nodeTypeNameKey.
	sheet := NewStylesheet()
	if names, ok := sheet.nodeSelectorNames(ccwSelectorNameNode{}); !ok || len(names) != 2 {
		t.Errorf("nodeSelectorNames SelectorNames = %v, %v", names, ok)
	}
	names, ok := sheet.nodeSelectorNames(newCCWFullNode())
	if !ok || names[0] != "*" {
		t.Errorf("nodeSelectorNames full = %v, %v", names, ok)
	}
	if typeNames, typeOK := sheet.nodeSelectorNames(ccwTypeNameOnlyNode{}); !typeOK || len(typeNames) != 3 || typeNames[2] != "Widget" {
		t.Errorf("nodeSelectorNames type only = %v, %v", typeNames, typeOK)
	}

	if _, noNamesOK := sheet.nodeSelectorNames(ccwNoNamesNode{}); noNamesOK {
		t.Error("nodeSelectorNames none = ok")
	}
	classes, ok := sheet.nodeClassesKey(ccwStringSetMethodNode{})
	if !ok || classes != "a\x00b" {
		t.Errorf("nodeClassesKey Classes method = %q, %v", classes, ok)
	}
	classes, ok = sheet.nodeClassesKey(ccwOnlySelectorNamesNode{})
	if !ok || classes != "a" {
		t.Errorf("nodeClassesKey via selector names = %q, %v", classes, ok)
	}
	if _, ok := sheet.nodeClassesKey(ccwNoNamesNode{}); ok {
		t.Error("nodeClassesKey none = ok")
	}
	if got, ok := sheet.nodeTypeNameKey(ccwTypeNameOnlyNode{}); !ok || got != "Widget" {
		t.Errorf("nodeTypeNameKey = %q, %v", got, ok)
	}
	if got, ok := sheet.nodeTypeNameKey(ccwStringSetMethodNode{}); !ok || got != "T" {
		t.Errorf("nodeTypeNameKey via set = %q, %v", got, ok)
	}
	if got, ok := sheet.nodeTypeNameKey(ccwOnlySelectorNamesNode{}); !ok || got != "Type" {
		t.Errorf("nodeTypeNameKey via selector names = %q, %v", got, ok)
	}
	if _, ok := sheet.nodeTypeNameKey(ccwNoNamesNode{}); ok {
		t.Error("nodeTypeNameKey none = ok")
	}

	// stylesheetNodeIdentity variants.
	if stylesheetNodeIdentity(nil) != "" {
		t.Error("stylesheetNodeIdentity(nil) != empty")
	}
	var nilNode *ccwFullNode
	if stylesheetNodeIdentity(nilNode) != "" {
		t.Error("stylesheetNodeIdentity(nil ptr) != empty")
	}
	if got := stylesheetNodeIdentity(&ccwFullNode{}); !strings.Contains(got, "*textual.ccwFullNode") {
		t.Errorf("stylesheetNodeIdentity(ptr) = %q", got)
	}
	if got := stylesheetNodeIdentity(ccwNoNamesNode{}); !strings.Contains(got, "ccwNoNamesNode") {
		t.Errorf("stylesheetNodeIdentity(struct) = %q", got)
	}
	if got := stylesheetNodeIdentity(map[string]int(nil)); got != "" {
		t.Errorf("stylesheetNodeIdentity(nil map) = %q", got)
	}
	if got := stylesheetNodeIdentity(map[string]int{"a": 1}); !strings.Contains(got, "map[string]int") {
		t.Errorf("stylesheetNodeIdentity(map) = %q", got)
	}

	// stylesheetNodePseudoKey variants.
	node := &ccwPseudoCacheKeyNode{key: "hover"}
	if got := stylesheetNodePseudoKey(node); got != "hover" {
		t.Errorf("stylesheetNodePseudoKey string = %q", got)
	}
	if got := stylesheetNodePseudoKey(&ccwPseudoCacheKeyAnyNode{key: 5}); got != "5" {
		t.Errorf("stylesheetNodePseudoKey any = %q", got)
	}
	if got := stylesheetNodePseudoKey(ccwSelectorNodePseudo{}); !strings.Contains(got, "hover") {
		t.Errorf("stylesheetNodePseudoKey selector = %q", got)
	}
	if got := stylesheetNodePseudoKey(ccwNoNamesNode{}); got != "" {
		t.Errorf("stylesheetNodePseudoKey none = %q", got)
	}
}

// Fake nodes implementing selector/stylesheet interfaces.

type ccwSelectorNameNode struct{}

func (ccwSelectorNameNode) SelectorNames() []string { return []string{".x", ".y"} }
func (ccwSelectorNameNode) Classes() []string       { return []string{"y", "x"} }
func (ccwSelectorNameNode) CSSTypeNames() []string  { return []string{"Untyped"} }
func (ccwSelectorNameNode) CSSTypeName() string     { return "Widget" }

type ccwStringSetMethodNode struct{}

func (ccwStringSetMethodNode) Classes() []string      { return []string{"b", "a"} }
func (ccwStringSetMethodNode) CSSTypeNames() []string { return []string{"T"} }

type ccwTypeNameOnlyNode struct{}

func (ccwTypeNameOnlyNode) Classes() []string      { return []string{"c"} }
func (ccwTypeNameOnlyNode) CSSTypeNames() []string { return []string{"Widget"} }

type ccwOnlySelectorNamesNode struct{}

func (ccwOnlySelectorNamesNode) SelectorNames() []string { return []string{"*", ".a", "Type", "#id"} }

type ccwNoNamesNode struct{}

type ccwStringMethodNode struct{}

func (ccwStringMethodNode) CSSTypeName() string { return "Type" }

type ccwStringPtrMethodNode struct{}

func (n ccwStringPtrMethodNode) Name() *string { value := "ptr"; return &value }

type ccwNilStringPtrMethodNode struct{}

func (ccwNilStringPtrMethodNode) Name() *string { return nil }

type ccwIntStringMethodNode struct{}

func (ccwIntStringMethodNode) Name() int { return 1 }

type ccwBadStringMethodNode struct{}

func (ccwBadStringMethodNode) Name(arg int) string { return "" }

type ccwBadStringSetNode struct{}

func (ccwBadStringSetNode) Classes() int { return 1 }

type ccwPseudoCacheKeyNode struct{ key string }

func (n *ccwPseudoCacheKeyNode) PseudoClassesCacheKey() string { return n.key }

type ccwPseudoCacheKeyAnyNode struct{ key any }

func (n *ccwPseudoCacheKeyAnyNode) PseudoClassesCacheKey() any { return n.key }

type ccwSelectorNodePseudo struct{}

func (ccwSelectorNodePseudo) HasClass(classNames ...string) bool { return false }
func (ccwSelectorNodePseudo) HasCSSTypeName(name string) bool    { return false }
func (ccwSelectorNodePseudo) CSSNodeID() string                  { return "" }
func (ccwSelectorNodePseudo) HasPseudoClasses(pseudoClasses map[string]struct{}) bool {
	_, ok := pseudoClasses["hover"]
	return ok
}

type ccwFullNode struct {
	id          string
	classes     []string
	typeNames   []string
	pseudo      map[string]struct{}
	styles      *txcss.RenderStyles
	component   map[string]*txcss.RenderStyles
	components  []string
	flagsSet    *StylesheetPseudoFlags
	notified    *int
	componentFn func(parent any, component string) any
}

func (n *ccwFullNode) HasClass(classNames ...string) bool {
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
func (n *ccwFullNode) HasCSSTypeName(name string) bool {
	for _, existing := range n.typeNames {
		if existing == name {
			return true
		}
	}
	return false
}
func (n *ccwFullNode) CSSNodeID() string { return n.id }
func (n *ccwFullNode) HasPseudoClasses(pseudoClasses map[string]struct{}) bool {
	for name := range pseudoClasses {
		if _, ok := n.pseudo[name]; !ok {
			return false
		}
	}
	return true
}
func (n *ccwFullNode) Classes() []string { return n.classes }
func (n *ccwFullNode) CSSTypeName() string {
	if len(n.typeNames) > 0 {
		return n.typeNames[0]
	}
	return ""
}
func (n *ccwFullNode) Styles() *txcss.RenderStyles { return n.styles }
func (n *ccwFullNode) SetPseudoStyleFlags(flags StylesheetPseudoFlags) {
	if n.flagsSet != nil {
		*n.flagsSet = flags
	}
}
func (n *ccwFullNode) NotifyStyleUpdate() {
	if n.notified != nil {
		*n.notified++
	}
}
func (n *ccwFullNode) GetComponentClasses() []string { return n.components }
func (n *ccwFullNode) ComponentStyles() map[string]*txcss.RenderStyles {
	return n.component
}
func (n *ccwFullNode) NewComponentNode(component string) any {
	if n.componentFn != nil {
		return n.componentFn(n, component)
	}
	return nil
}

func newCCWFullNode() *ccwFullNode {
	node := &ccwFullNode{
		classes:   []string{"cls"},
		typeNames: []string{"Widget"},
		component: map[string]*txcss.RenderStyles{},
		pseudo:    map[string]struct{}{},
	}
	node.styles = txcss.NewRenderStyles(node, txcss.NewStyles(), txcss.NewStyles())
	return node
}

var _ = errors.New

// Additional fake nodes for stylesheet reflection branches.

type ccwNilStylesNode struct{}

func (ccwNilStylesNode) Styles() *txcss.RenderStyles { return nil }

type ccwRenderStylesNode struct{ styles *txcss.RenderStyles }

func (n ccwRenderStylesNode) RenderStyles() *txcss.RenderStyles { return n.styles }

type ccwGetStylesNode struct{ styles *txcss.RenderStyles }

func (n ccwGetStylesNode) GetStyles() *txcss.RenderStyles { return n.styles }

type ccwBaseStylesNode struct{ base *txcss.Styles }

func (n ccwBaseStylesNode) BaseStyles() *txcss.Styles { return n.base }

type ccwGetBaseStylesNode struct{ base *txcss.Styles }

func (n ccwGetBaseStylesNode) GetBaseStyles() *txcss.Styles { return n.base }

type ccwAnyStylesNode struct{ styles any }

func (n ccwAnyStylesNode) Styles() any { return n.styles }

type ccwAnyBaseStylesNode struct{ base any }

func (n ccwAnyBaseStylesNode) BaseStyles() any { return n.base }

type ccwFieldStylesNode struct {
	Styles *txcss.RenderStyles
}

type ccwFieldBaseStylesNode struct {
	BaseStyles *txcss.Styles
}

type ccwFieldCSSStylesNode struct {
	CSSStyles *txcss.Styles
}

type ccwFieldCssStylesNode struct {
	CssStyles *txcss.Styles
}

type ccwAddressableStylesNode struct {
	Styles txcss.RenderStyles
}

type ccwNoStylesNode struct{}

type ccwComponentStylesAnyNode struct{ styles any }

func (n ccwComponentStylesAnyNode) ComponentStyles() any { return n.styles }

type ccwComponentStylesFieldNode struct {
	ComponentStyles map[string]*txcss.RenderStyles
}

type ccwRefreshSimpleNode struct{ refreshed int }

func (n *ccwRefreshSimpleNode) RefreshNodeSimple() { n.refreshed++ }

type ccwRefreshPlainNode struct{ refreshed int }

func (n *ccwRefreshPlainNode) Refresh() { n.refreshed++ }

type ccwRefreshMethodNode struct{ refreshed int }

func (n *ccwRefreshMethodNode) RefreshNode(layout, repaint bool) { n.refreshed++ }

type ccwWalkChildrenNode struct{ children []any }

func (n ccwWalkChildrenNode) WalkChildren(withSelf, reverse bool) []any { return n.children }

type ccwWalkChildrenWithSelfNode struct{ children []any }

func (n ccwWalkChildrenWithSelfNode) WalkChildrenWithSelf() []any { return n.children }

type ccwCyclicChildrenNode struct{ children []any }

func (n *ccwCyclicChildrenNode) StyleChildren(reverse bool) []any { return n.children }

type ccwAnimatorNode struct{ animator StylesheetAnimator }

func (n ccwAnimatorNode) StylesheetAnimator() StylesheetAnimator { return n.animator }

type ccwStyleAnimatorNode struct{ animator StylesheetAnimator }

func (n ccwStyleAnimatorNode) StyleAnimator() StylesheetAnimator { return n.animator }

type ccwPlainAnimatorNode struct{ animator StylesheetAnimator }

func (n ccwPlainAnimatorNode) Animator() StylesheetAnimator { return n.animator }

type ccwAttachNodeVirtual struct{ attached any }

func (v *ccwAttachNodeVirtual) AttachNode(parent any) { v.attached = parent }

type ccwAttachVirtual struct{ attached any }

func (v *ccwAttachVirtual) Attach(parent any) { v.attached = parent }

func TestCoverageStylesheetApplyPseudoAndInitial(t *testing.T) {
	withRealStylesBuilder(t)

	// Pseudo flags: odd/even and order pseudo classes.
	sheet := NewStylesheet()
	sheet.AddSource("*:odd { color: red; } *:even { color: blue; } *:first-child { background: green; } *:hover { color: yellow; } *:focus-within { color: cyan; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "pseudo.tcss"}))
	node := newSheetTestNode("pseudo")
	node.pseudo["odd"] = struct{}{}
	if err := sheet.Apply(node); err != nil {
		t.Fatalf("Apply pseudo: %v", err)
	}
	if !node.flags.HasOddOrEven || !node.flags.HasOrderStyle || !node.flags.HasHoverStyle || !node.flags.HasFocusWithin {
		t.Errorf("pseudo flags = %+v", node.flags)
	}

	// Initial value with a default CSS rule for the same property: the default
	// rule value is restored.
	initialSheet := NewStylesheet()
	initialSheet.AddSource("Widget { width: 5; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "default.tcss"}), WithSourceIsDefaultCSS(true))
	initialSheet.AddSource("* { width: initial; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "user.tcss"}))
	n1 := newSheetTestNode("n1")
	if err := initialSheet.Apply(n1); err != nil {
		t.Fatalf("Apply initial case 1: %v", err)
	}
	if got := n1.base.Width(); got == nil || got.Value != 5 {
		t.Errorf("initial width with default = %v, want 5", got)
	}

	// initial in default CSS with no user override: falls back to the property
	// default value (width default is nil).
	defaultInitialSheet := NewStylesheet()
	defaultInitialSheet.AddSource("Widget { display: initial; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "d2.tcss"}), WithSourceIsDefaultCSS(true))
	n2 := newSheetTestNode("n2")
	if err := defaultInitialSheet.Apply(n2); err != nil {
		t.Fatalf("Apply initial case 2: %v", err)
	}
	if got := n2.base.Display(); got != txcsstypes.Display("block") {
		t.Errorf("initial display default = %q, want block", got)
	}

	// initial in user CSS with no default rule.
	userInitialSheet := NewStylesheet()
	userInitialSheet.AddSource("* { width: initial; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "u3.tcss"}))
	n3 := newSheetTestNode("n3")
	if err := userInitialSheet.Apply(n3); err != nil {
		t.Fatalf("Apply initial case 3: %v", err)
	}
	if got := n3.base.Width(); got != nil {
		t.Errorf("initial width user only = %v, want nil", got)
	}

	// Pseudo flag node interface is called even with no rules.
	n4 := newSheetTestNode("n4")
	n4.flags = StylesheetPseudoFlags{HasHoverStyle: true}
	emptySheet := NewStylesheet()
	if err := emptySheet.Apply(n4); err != nil {
		t.Fatal(err)
	}
	if n4.flags.HasHoverStyle {
		t.Errorf("empty apply flags = %+v", n4.flags)
	}
	// Nil options are ignored.
	if err := emptySheet.Apply(n4, nil); err != nil {
		t.Fatal(err)
	}

	// Apply with a parse error.
	badSheet := NewStylesheet()
	badSheet.AddSource("* { bad-prop: 1; }", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "bad-apply.tcss"}))
	if err := badSheet.Apply(n4); err == nil {
		t.Error("Apply with parse error should fail")
	}
}

func TestCoverageStylesheetApplyCache(t *testing.T) {
	withRealStylesBuilder(t)
	sheet := mustParseStylesheet(t, "Widget { color: red; }")
	cache := StylesheetCache{}
	n1 := newSheetTestNode("cached1", "cls")
	n1.types = []string{"Widget"}
	if err := sheet.Apply(n1, WithApplyCache(cache)); err != nil {
		t.Fatalf("Apply cache: %v", err)
	}
	if len(cache) != 1 {
		t.Errorf("cache len = %d, want 1", len(cache))
	}
	if got := n1.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("n1 color = %v", got)
	}
	// A different class gives a different key.
	n2 := newSheetTestNode("cached2", "other")
	n2.types = []string{"Widget"}
	if err := sheet.Apply(n2, WithApplyCache(cache)); err != nil {
		t.Fatalf("Apply cache n2: %v", err)
	}
	if len(cache) != 2 {
		t.Errorf("cache len after n2 = %d, want 2", len(cache))
	}
	// A node with the same id and types reuses the cached rules.
	n3 := newSheetTestNode("cached1", "cls")
	n3.types = []string{"Widget"}
	// Invalidate inline styles to confirm the cache path applies rules.
	n3.base.SetColor("blue")
	if err := sheet.Apply(n3, WithApplyCache(cache)); err != nil {
		t.Fatalf("Apply cache n3: %v", err)
	}
	if got := n3.base.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("n3 color after cached apply = %v, want red", got)
	}
	// Pseudo classes excluded from cache: odd rule disables caching.
	oddSheet := mustParseStylesheet(t, "Widget:odd { color: green; }")
	oddNode := newSheetTestNode("odd-node")
	oddNode.types = []string{"Widget"}
	oddNode.pseudo["odd"] = struct{}{}
	oddCache := StylesheetCache{}
	if err := oddSheet.Apply(oddNode, WithApplyCache(oddCache)); err != nil {
		t.Fatalf("Apply odd: %v", err)
	}
	if len(oddCache) != 0 {
		t.Errorf("odd cache len = %d, want 0", len(oddCache))
	}
	// Node that lacks selector names is not cached.
	noNames := &ccwNoNamesNode{}
	if err := sheet.Apply(noNames, WithApplyCache(cache)); err != nil {
		t.Fatalf("Apply no names: %v", err)
	}
}

func TestCoverageStylesheetReplaceRulesAndRefresh(t *testing.T) {
	withRealStylesBuilder(t)
	sheet := NewStylesheet()

	// Animated ReplaceRules with an invalid value returns the property error.
	node := newSheetTestNode("replace-error")
	node.base.SetRule("width", txcssscalar.ScalarFromNumber(1))
	if err := sheet.ReplaceRules(node, txcss.RulesMap{"width": "not-a-scalar-!!"}, true); err == nil {
		t.Error("ReplaceRules with invalid animated value should error")
	}
	// Non-animated error too.
	if err := sheet.ReplaceRules(node, txcss.RulesMap{"width": "not-a-scalar-!!"}); err == nil {
		t.Error("ReplaceRules with invalid value should error")
	}
	// Unknown rule names are ignored.
	if err := sheet.ReplaceRules(node, txcss.RulesMap{"unknown-rule": 1}); err != nil {
		t.Errorf("ReplaceRules unknown rule = %v", err)
	}
	// stylesheetSetStyleAttribute nil/unknown.
	if err := stylesheetSetStyleAttribute(nil, "width", 1); err != nil {
		t.Errorf("stylesheetSetStyleAttribute(nil) = %v", err)
	}
	if err := stylesheetSetStyleAttribute(txcss.NewStyles(), "unknown-rule", 1); err != nil {
		t.Errorf("stylesheetSetStyleAttribute(unknown) = %v", err)
	}

	// stylesheetNodeRefresh variants.
	simple := &ccwRefreshSimpleNode{}
	stylesheetNodeRefresh(simple)
	if simple.refreshed != 1 {
		t.Errorf("RefreshNodeSimple calls = %d", simple.refreshed)
	}
	plain := &ccwRefreshPlainNode{}
	stylesheetNodeRefresh(plain)
	if plain.refreshed != 1 {
		t.Errorf("Refresh calls = %d", plain.refreshed)
	}
	method := &ccwRefreshMethodNode{}
	stylesheetNodeRefresh(method)
	if method.refreshed != 1 {
		t.Errorf("RefreshNode calls = %d", method.refreshed)
	}
	stylesheetNodeRefresh(nil)

	// stylesheetNotifyStyleUpdate variants.
	stylesheetNotifyStyleUpdate(nil)
	stylesheetNotifyStyleUpdate(ccwNoNamesNode{})
	count := 0
	stylesheetNotifyStyleUpdate(ccwNotifyOnlyNode{count: &count})
	if count != 1 {
		t.Errorf("reflection NotifyStyleUpdate calls = %d", count)
	}

	// stylesheetNodeAnimator variants.
	anim := &sheetTestAnimator{}
	if got := stylesheetNodeAnimator(ccwAnimatorNode{animator: anim}); got != anim {
		t.Error("StylesheetAnimatorNode mismatch")
	}
	if got := stylesheetNodeAnimator(ccwStyleAnimatorNode{animator: anim}); got != anim {
		t.Error("StyleAnimator() mismatch")
	}
	if got := stylesheetNodeAnimator(ccwPlainAnimatorNode{animator: anim}); got != anim {
		t.Error("Animator() mismatch")
	}
	if got := stylesheetNodeAnimator(ccwNoNamesNode{}); got != nil {
		t.Error("stylesheetNodeAnimator none should be nil")
	}
}

type ccwNotifyOnlyNode struct{ count *int }

func (n ccwNotifyOnlyNode) NotifyStyleUpdate() { *n.count++ }

func TestCoverageStylesheetNodeRenderStylesVariants(t *testing.T) {
	node := newSheetTestNode("render-node")
	node.base.SetRule("width", "10")
	render := node.styles

	if styles, base, ok := stylesheetNodeRenderStyles(nil); ok || styles != nil || base != nil {
		t.Errorf("nil node = %v %v %v", styles, base, ok)
	}
	var nilNode *ccwFullNode
	if _, _, ok := stylesheetNodeRenderStyles(nilNode); ok {
		t.Error("nil pointer node = ok")
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwNilStylesNode{}); ok {
		t.Error("nil Styles() should fall through to false")
	}
	if styles, _, ok := stylesheetNodeRenderStyles(ccwRenderStylesNode{styles: render}); !ok || styles != render {
		t.Errorf("RenderStyles() = %v, %v", styles, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwRenderStylesNode{}); ok {
		t.Error("nil RenderStyles() = ok")
	}
	if styles, _, ok := stylesheetNodeRenderStyles(ccwGetStylesNode{styles: render}); !ok || styles != render {
		t.Errorf("GetStyles() = %v, %v", styles, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwGetStylesNode{}); ok {
		t.Error("nil GetStyles() = ok")
	}
	if styles, base, ok := stylesheetNodeRenderStyles(ccwBaseStylesNode{base: node.base}); !ok || styles == nil || base != node.base {
		t.Errorf("BaseStyles() = %v %v %v", styles, base, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwBaseStylesNode{}); ok {
		t.Error("nil BaseStyles() = ok")
	}
	if styles, base, ok := stylesheetNodeRenderStyles(ccwGetBaseStylesNode{base: node.base}); !ok || styles == nil || base != node.base {
		t.Errorf("GetBaseStyles() = %v %v %v", styles, base, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwGetBaseStylesNode{}); ok {
		t.Error("nil GetBaseStyles() = ok")
	}
	if styles, _, ok := stylesheetNodeRenderStyles(ccwAnyStylesNode{styles: render}); !ok || styles != render {
		t.Errorf("any Styles() = %v, %v", styles, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwAnyStylesNode{styles: "bad"}); ok {
		t.Error("any Styles() bad = ok")
	}
	if styles, base, ok := stylesheetNodeRenderStyles(ccwAnyBaseStylesNode{base: node.base}); !ok || styles == nil || base != node.base {
		t.Errorf("any BaseStyles() = %v %v %v", styles, base, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwAnyBaseStylesNode{base: "bad"}); ok {
		t.Error("any BaseStyles() bad = ok")
	}
	if styles, _, ok := stylesheetNodeRenderStyles(&ccwFieldStylesNode{Styles: render}); !ok || styles != render {
		t.Errorf("field Styles ptr = %v, %v", styles, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(&ccwFieldStylesNode{}); ok {
		t.Error("nil field Styles ptr = ok")
	}
	if styles, _, ok := stylesheetNodeRenderStyles(&ccwAddressableStylesNode{}); !ok || styles == nil {
		t.Errorf("field Styles value addr = %v, %v", styles, ok)
	}
	if styles, base, ok := stylesheetNodeRenderStyles(&ccwFieldBaseStylesNode{BaseStyles: node.base}); !ok || styles == nil || base != node.base {
		t.Errorf("field BaseStyles = %v %v %v", styles, base, ok)
	}
	if _, _, ok := stylesheetNodeRenderStyles(&ccwFieldCSSStylesNode{CSSStyles: node.base}); !ok {
		t.Error("field CSSStyles = false")
	}
	if _, _, ok := stylesheetNodeRenderStyles(&ccwFieldCssStylesNode{CssStyles: node.base}); !ok {
		t.Error("field CssStyles = false")
	}
	if _, _, ok := stylesheetNodeRenderStyles(&ccwFieldBaseStylesNode{}); ok {
		t.Error("nil field BaseStyles = ok")
	}
	if _, _, ok := stylesheetNodeRenderStyles(ccwNoStylesNode{}); ok {
		t.Error("no styles node = ok")
	}
}

func TestCoverageStylesheetComponentAndWalkHelpers(t *testing.T) {
	// renderStylesValuesEqual.
	a := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	if !renderStylesValuesEqual(nil, nil) || renderStylesValuesEqual(nil, a) || renderStylesValuesEqual(a, nil) {
		t.Error("nil renderStylesValuesEqual mismatch")
	}
	b := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	if !renderStylesValuesEqual(a, b) {
		t.Error("equal renders = false")
	}
	c := txcss.NewRenderStyles(nil, txcss.NewStyles(txcss.WithStylesRules(txcss.RulesMap{"width": 1})), txcss.NewStyles())
	if renderStylesValuesEqual(a, c) || renderStylesValuesEqual(c, a) {
		t.Error("different renders should not be equal")
	}

	// stylesheetNodeComponentStyles variants.
	comp := map[string]*txcss.RenderStyles{"a": a}
	if got, ok := stylesheetNodeComponentStyles(ccwComponentStylesAnyNode{styles: comp}); !ok || len(got) != 1 {
		t.Errorf("ComponentStyles() any = %v, %v", got, ok)
	}
	if _, ok := stylesheetNodeComponentStyles(ccwComponentStylesAnyNode{styles: 5}); ok {
		t.Error("ComponentStyles() any invalid = ok")
	}
	if _, ok := stylesheetNodeComponentStyles(ccwComponentStylesAnyNode{}); ok {
		t.Error("ComponentStyles() any nil = ok")
	}
	if got, ok := stylesheetNodeComponentStyles(&ccwComponentStylesFieldNode{ComponentStyles: comp}); !ok || len(got) != 1 {
		t.Errorf("field ComponentStyles = %v, %v", got, ok)
	}
	if _, ok := stylesheetNodeComponentStyles(&ccwComponentStylesFieldNode{}); ok {
		t.Error("nil field ComponentStyles = ok")
	}
	var nilCompPtr *ccwComponentStylesFieldNode
	if _, ok := stylesheetNodeComponentStyles(nilCompPtr); ok {
		t.Error("nil component node = ok")
	}
	if _, ok := stylesheetNodeComponentStyles(5); ok {
		t.Error("int component node = ok")
	}

	// stylesheetNewComponentNode with factories and attach hooks.
	RegisterStylesheetComponentNodeFactory(nil)
	if got := stylesheetNewComponentNode(ccwNoNamesNode{}, "x"); got != nil {
		t.Errorf("nil factory = %v", got)
	}
	attachNodeVirt := &ccwAttachNodeVirtual{}
	RegisterStylesheetComponentNodeFactory(func(parent any, component string) any { return attachNodeVirt })
	if got := stylesheetNewComponentNode("parent", "x"); got != attachNodeVirt || attachNodeVirt.attached != "parent" {
		t.Errorf("AttachNode virtual = %v, attached %v", got, attachNodeVirt.attached)
	}
	attachVirt := &ccwAttachVirtual{}
	RegisterStylesheetComponentNodeFactory(func(parent any, component string) any { return attachVirt })
	if got := stylesheetNewComponentNode("parent2", "x"); got != attachVirt || attachVirt.attached != "parent2" {
		t.Errorf("Attach virtual = %v, attached %v", got, attachVirt.attached)
	}
	RegisterStylesheetComponentNodeFactory(func(parent any, component string) any { return nil })
	if got := stylesheetNewComponentNode(ccwNoNamesNode{}, "x"); got != nil {
		t.Errorf("factory nil result = %v", got)
	}
	RegisterStylesheetComponentNodeFactory(func(parent any, component string) any { return "virtual" })
	if got := stylesheetNewComponentNode(ccwNoNamesNode{}, "x"); got != "virtual" {
		t.Errorf("factory plain = %v", got)
	}
	RegisterStylesheetComponentNodeFactory(nil)
	// Parent with NewComponentNode method returning nil uses the factory.
	parent := newCCWFullNode()
	if got := stylesheetNewComponentNode(parent, "x"); got != nil {
		t.Errorf("parent NewComponentNode nil = %v", got)
	}
	// Parent whose NewComponentNode returns a node directly.
	direct := &ccwFullNode{}
	parent.componentFn = func(parent any, component string) any { return direct }
	if got := stylesheetNewComponentNode(parent, "x"); got != direct {
		t.Errorf("parent NewComponentNode = %v", got)
	}

	// processComponentClasses: no component styles map returns nil.
	node := newSheetTestNode("pcc", "foo")
	node.componentClasses = []string{"foo"}
	node.componentStyles = nil
	sheet := NewStylesheet()
	if err := sheet.processComponentClasses(node); err != nil {
		t.Errorf("processComponentClasses nil styles = %v", err)
	}
	// Virtual node nil is skipped.
	node.componentStyles = map[string]*txcss.RenderStyles{}
	node.componentFactory = func(component string) any { return nil }
	if err := sheet.processComponentClasses(node); err != nil {
		t.Errorf("processComponentClasses nil virtual = %v", err)
	}
	if len(node.componentStyles) != 0 {
		t.Errorf("componentStyles = %v", node.componentStyles)
	}
	// No component classes.
	if err := sheet.processComponentClasses(ccwNoNamesNode{}); err != nil {
		t.Errorf("processComponentClasses none = %v", err)
	}

	// stylesheetWalkChildrenWithSelf variants.
	if got := stylesheetWalkChildrenWithSelf(nil); got != nil {
		t.Errorf("walk nil = %v", got)
	}
	if got := stylesheetWalkChildrenWithSelf(ccwWalkChildrenNode{children: []any{"a"}}); len(got) != 1 {
		t.Errorf("walk WalkChildren = %v", got)
	}
	if got := stylesheetWalkChildrenWithSelf(ccwWalkChildrenWithSelfNode{children: []any{"b"}}); len(got) != 1 {
		t.Errorf("walk WalkChildrenWithSelf = %v", got)
	}
	root := &ccwCyclicChildrenNode{}
	child := &ccwCyclicChildrenNode{}
	root.children = []any{nil, root, child}
	child.children = []any{root, child}
	got := stylesheetWalkChildrenWithSelf(root)
	if len(got) != 2 || got[0] != root || got[1] != child {
		t.Errorf("walk cyclic = %v", got)
	}
	got = stylesheetWalkChildrenWithSelf(ccwNoNamesNode{})
	if len(got) != 1 {
		t.Errorf("walk plain = %v", got)
	}
}

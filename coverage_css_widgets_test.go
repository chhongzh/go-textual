package textual

// coverage_css_widgets_test.go contains additional coverage tests for
// highlight.go, css_transition.go, css_scalar_animation.go and walk.go.
// These tests exercise remaining branches of the built-in lexers, transition
// containers, scalar animation helpers and DOM walking helpers.

import (
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"

	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// highlight.go
// ---------------------------------------------------------------------------

func ccwTokenTypeCounts(tokens []highlightToken) map[TokenType]int {
	counts := map[TokenType]int{}
	for _, token := range tokens {
		counts[token.tokenType]++
	}
	return counts
}

// ccwCheckTokenizeRoundTrip verifies that a tokenizer consumes the entire
// input without stalling or dropping characters.
func ccwCheckTokenizeRoundTrip(t *testing.T, name string, tokenize func(string) []highlightToken, code string) []highlightToken {
	t.Helper()
	if !strings.HasSuffix(code, "\n") {
		code += "\n"
	}
	tokens := tokenize(code)
	var builder strings.Builder
	for _, token := range tokens {
		builder.WriteString(token.value)
	}
	if builder.String() != code {
		t.Errorf("%s tokenizer round trip = %q, want %q", name, builder.String(), code)
	}
	return tokens
}

func TestCoverageHighlightLexerTokenBranches(t *testing.T) {
	// Python: triple-quoted strings with escapes, decorators, class names,
	// builtins, self/cls, numbers with exponents and error characters.
	pythonCode := "@decorator.method\n" +
		"class Foo:\n" +
		"    \"\"\"doc \\\\\"\"\"\n" +
		"    '''single doc'''\n" +
		"    def bar(self):\n" +
		"        print(len(\"x\") + 'y')\n" +
		"        x = 1e+5 + .5\n" +
		"        cls ?\n"
	pythonTokens := ccwCheckTokenizeRoundTrip(t, "python", tokenizePython, pythonCode)
	pythonCounts := ccwTokenTypeCounts(pythonTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenNameDecorator,
		HighlightTokenNameClass,
		HighlightTokenLiteralStringDoc,
		HighlightTokenNameBuiltin,
		HighlightTokenNameBuiltinPseudo,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralStringSingle,
		HighlightTokenError,
	} {
		if pythonCounts[tokenType] == 0 {
			t.Errorf("python tokens missing %s: %v", tokenType, pythonTokens)
		}
	}
	// Doc string tokens for both quote styles.
	docCount := 0
	for _, token := range pythonTokens {
		if token.tokenType == HighlightTokenLiteralStringDoc {
			docCount++
		}
	}
	if docCount != 2 {
		t.Errorf("python doc string tokens = %d, want 2", docCount)
	}

	// JSON: whitespace lookahead for keys, error words, error characters,
	// negative/exponent numbers and constants.
	jsonCode := `{"key"   : 1, "s": "v", "n": -1.5e+10, "t": true, "f": false, "z": null, "bad": tru, "@": []} @`
	jsonTokens := ccwCheckTokenizeRoundTrip(t, "json", tokenizeJSON, jsonCode)
	jsonCounts := ccwTokenTypeCounts(jsonTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenNameTag,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralNumberInteger,
		HighlightTokenKeywordConstant,
		HighlightTokenError,
		HighlightTokenPunctuation,
		HighlightTokenTextWhitespace,
	} {
		if jsonCounts[tokenType] == 0 {
			t.Errorf("json tokens missing %s: %v", tokenType, jsonTokens)
		}
	}

	// Markup: comments, self-closing tags, attributes, equals, strings.
	markupCode := `<!-- comment --><br/><a href="x" class='y' !>text</a>`
	markupTokens := ccwCheckTokenizeRoundTrip(t, "markup", tokenizeMarkupLang, markupCode)
	markupCounts := ccwTokenTypeCounts(markupTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentMultiline,
		HighlightTokenPunctuation,
		HighlightTokenNameTag,
		HighlightTokenNameAttribute,
		HighlightTokenOperator,
		HighlightTokenLiteralStringDouble,
		HighlightTokenText,
		HighlightTokenTextWhitespace,
	} {
		if markupCounts[tokenType] == 0 {
			t.Errorf("markup tokens missing %s: %v", tokenType, markupTokens)
		}
	}

	// CSS: multiline and line comments, strings, at-keywords, variables,
	// hashes, numbers and default text.
	cssCode := "/* multi */\n// line\n@import \"x\";\nbody { color: red; $var: 10px; }\n#ff0000 { margin: 1.5em; }\n!important"
	cssTokens := ccwCheckTokenizeRoundTrip(t, "css", tokenizeCSS, cssCode)
	cssCounts := ccwTokenTypeCounts(cssTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentMultiline,
		HighlightTokenCommentSingle,
		HighlightTokenLiteralStringDouble,
		HighlightTokenKeyword,
		HighlightTokenNameVariable,
		HighlightTokenLiteralNumber,
		HighlightTokenNameAttribute,
		HighlightTokenNameTag,
		HighlightTokenPunctuation,
		HighlightTokenText,
	} {
		if cssCounts[tokenType] == 0 {
			t.Errorf("css tokens missing %s: %v", tokenType, cssTokens)
		}
	}

	// JavaScript: comments, double/single/backtick strings, exponent numbers,
	// keywords, punctuation and default text.
	jsCode := "// line\n/* block */\nconst s = \"d\" + 's' + `b`;\nlet n = 1e+3;\nif (@x) return null;"
	jsTokens := ccwCheckTokenizeRoundTrip(t, "js", tokenizeJavaScript, jsCode)
	jsCounts := ccwTokenTypeCounts(jsTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentSingle,
		HighlightTokenCommentMultiline,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralStringSingle,
		HighlightTokenLiteralStringBacktick,
		HighlightTokenLiteralNumberInteger,
		HighlightTokenKeyword,
		HighlightTokenKeywordConstant,
		HighlightTokenOperator,
		HighlightTokenPunctuation,
		HighlightTokenText,
	} {
		if jsCounts[tokenType] == 0 {
			t.Errorf("js tokens missing %s: %v", tokenType, jsTokens)
		}
	}

	// Go: comments, strings, rune literals, operators and default text.
	goCode := "// line\n/* block */\npackage main\nconst s = \"d\" + `b` + 'r'\nvar y int\nfunc f() { x := 1 + 2; @ }"
	goTokens := ccwCheckTokenizeRoundTrip(t, "go", tokenizeGo, goCode)
	goCounts := ccwTokenTypeCounts(goTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentSingle,
		HighlightTokenCommentMultiline,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralStringBacktick,
		HighlightTokenLiteralStringSingle,
		HighlightTokenKeyword,
		HighlightTokenKeywordType,
		HighlightTokenOperator,
		HighlightTokenPunctuation,
		HighlightTokenText,
		HighlightTokenName,
	} {
		if goCounts[tokenType] == 0 {
			t.Errorf("go tokens missing %s: %v", tokenType, goTokens)
		}
	}

	// Shell: comments, quotes, variables, keywords and default text.
	shellCode := "# comment\necho \"d\" 's' $VAR ${X}\nif true; then x=1; fi\n@"
	shellTokens := ccwCheckTokenizeRoundTrip(t, "shell", tokenizeShell, shellCode)
	shellCounts := ccwTokenTypeCounts(shellTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentSingle,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralStringSingle,
		HighlightTokenNameVariable,
		HighlightTokenKeyword,
		HighlightTokenName,
		HighlightTokenText,
	} {
		if shellCounts[tokenType] == 0 {
			t.Errorf("shell tokens missing %s: %v", tokenType, shellTokens)
		}
	}

	// Ruby: comments, strings, symbols, numbers, keywords, operators and
	// default text.
	rubyCode := "# comment\nx = \"d\" + 's'\ny = :sym\nz = 42 + 1\nputs(x);\nif true\nend\n@"
	rubyTokens := ccwCheckTokenizeRoundTrip(t, "ruby", tokenizeRuby, rubyCode)
	rubyCounts := ccwTokenTypeCounts(rubyTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentSingle,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralStringSingle,
		HighlightTokenNameConstant,
		HighlightTokenLiteralNumberInteger,
		HighlightTokenKeyword,
		HighlightTokenKeywordConstant,
		HighlightTokenOperator,
		HighlightTokenText,
	} {
		if rubyCounts[tokenType] == 0 {
			t.Errorf("ruby tokens missing %s: %v", tokenType, rubyTokens)
		}
	}

	// SQL: comments, strings, numbers, keywords, operators and default text.
	sqlCode := "-- comment\nSELECT 'x' FROM t WHERE a = 1 AND b > 2;\n@"
	sqlTokens := ccwCheckTokenizeRoundTrip(t, "sql", tokenizeSQL, sqlCode)
	sqlCounts := ccwTokenTypeCounts(sqlTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentSingle,
		HighlightTokenLiteralStringSingle,
		HighlightTokenLiteralNumberInteger,
		HighlightTokenKeyword,
		HighlightTokenOperator,
		HighlightTokenPunctuation,
		HighlightTokenText,
	} {
		if sqlCounts[tokenType] == 0 {
			t.Errorf("sql tokens missing %s: %v", tokenType, sqlTokens)
		}
	}

	// C-like: comments, strings, chars, numbers, keywords, operators, default.
	cCode := "// line\n/* block */\nint main() { char *s = \"d\"; char c = 'x'; return 1 + 2; @ }"
	cTokens := ccwCheckTokenizeRoundTrip(t, "c", tokenizeCLike, cCode)
	cCounts := ccwTokenTypeCounts(cTokens)
	for _, tokenType := range []TokenType{
		HighlightTokenCommentSingle,
		HighlightTokenCommentMultiline,
		HighlightTokenLiteralStringDouble,
		HighlightTokenLiteralStringSingle,
		HighlightTokenLiteralNumberInteger,
		HighlightTokenKeyword,
		HighlightTokenKeywordType,
		HighlightTokenOperator,
		HighlightTokenText,
	} {
		if cCounts[tokenType] == 0 {
			t.Errorf("c tokens missing %s: %v", tokenType, cTokens)
		}
	}

	// Text lexer with empty input.
	if tokens := tokenizeTextLines(""); tokens != nil {
		t.Errorf("tokenizeTextLines(empty) = %v, want nil", tokens)
	}
	if tokens := (highlightLexer{tokenize: func(code string) []highlightToken {
		if code == "" {
			return nil
		}
		return []highlightToken{{HighlightTokenText, code}}
	}}).tokenize(""); tokens != nil {
		t.Errorf("text tokenizer(empty) = %v, want nil", tokens)
	}
	if lexer := highlightLexerByName["text"]; lexer == nil || len(lexer.tokenize("")) != 0 {
		t.Errorf("text lexer empty tokenize = %v", lexer)
	}

	// Markdown headings and plain lines (sanity round trip).
	mdCode := "# Heading\nplain text\n# Another"
	ccwCheckTokenizeRoundTrip(t, "markdown", tokenizeMarkdown, mdCode)
}

func TestCoverageHighlightScannerHelpers(t *testing.T) {
	empty := newHighlightScanner("")
	if got := empty.peek(); got != 0 {
		t.Errorf("empty peek = %q, want 0", got)
	}
	if got := empty.peekAt(0); got != 0 {
		t.Errorf("empty peekAt(0) = %q, want 0", got)
	}
	if got := empty.peekAt(3); got != 0 {
		t.Errorf("empty peekAt(3) = %q, want 0", got)
	}
	if empty.hasPrefix("x") {
		t.Error("empty hasPrefix = true")
	}
	if got := empty.take(3); got != "" {
		t.Errorf("empty take(3) = %q", got)
	}
	scanner := newHighlightScanner("abc")
	if got := scanner.peekAt(10); got != 0 {
		t.Errorf("peekAt past end = %q, want 0", got)
	}
	if got := scanner.take(10); got != "abc" {
		t.Errorf("take past end = %q, want abc", got)
	}

	// Strings with escapes and with a newline terminator.
	escaped := newHighlightScanner(`"a\"b" rest`)
	if got := highlightScanString(escaped, '"'); got != `"a\"b"` {
		t.Errorf("escaped string = %q", got)
	}
	unterminated := newHighlightScanner("\"line\nnext")
	if got := highlightScanString(unterminated, '"'); got != "\"line\n" {
		t.Errorf("newline string = %q", got)
	}
	exp := newHighlightScanner("1e+5")
	if got := highlightScanNumber(exp); got != "1e+5" {
		t.Errorf("exponent number = %q", got)
	}
	neg := newHighlightScanner("1e-5")
	if got := highlightScanNumber(neg); got != "1e-5" {
		t.Errorf("negative exponent number = %q", got)
	}
}

func TestCoverageHighlightGuessAndPaths(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"foo", ""},
		{".hidden", ""},
		{"dir/file", ""},
		{"a/b.tar.gz", ".gz"},
		{"dir.withdot/file", ""},
		{"foo.pY", ".pY"},
	}
	for _, tc := range cases {
		if _, ext := pythonSplitext(tc.path); ext != tc.want {
			t.Errorf("pythonSplitext(%q) ext = %q, want %q", tc.path, ext, tc.want)
		}
	}

	shebangs := []struct {
		code string
		want string
	}{
		{"#!/usr/bin/env python3\nprint(1)", "python"},
		{"#!/usr/bin/env node\n", "javascript"},
		{"#!/usr/bin/env ruby\n", "ruby"},
		{"#!/usr/bin/perl\n", "perl"},
		{"#!/usr/bin/env bash\n", "bash"},
		{"#!/bin/sh\n", "bash"},
		{"#!/usr/bin/zsh\n", "bash"},
		{"#!unknown\n", ""},
		{"no shebang", ""},
	}
	for _, tc := range shebangs {
		if got := highlightShebangLanguage(tc.code); got != tc.want {
			t.Errorf("highlightShebangLanguage(%q) = %q, want %q", tc.code, got, tc.want)
		}
	}

	if lexer := highlightGuessLexerFromCode("   \n\t"); lexer != nil {
		t.Errorf("guess blank code = %v, want nil", lexer)
	}
	if lexer := highlightGuessLexerFromCode("<root>"); lexer == nil || lexer.name != "XML" {
		t.Errorf("guess xml = %v", lexer)
	}
	if lexer := highlightGuessLexerFromCode("<!DOCTYPE html><html>"); lexer == nil || lexer.name != "HTML" {
		t.Errorf("guess html = %v", lexer)
	}
	if lexer := highlightGuessLexerFromCode(`{"a": 1}`); lexer == nil || lexer.name != "JSON" {
		t.Errorf("guess json = %v", lexer)
	}
	if lexer := highlightGuessLexerFromCode("function f() {}"); lexer == nil || lexer.name != "JavaScript" {
		t.Errorf("guess js = %v", lexer)
	}
	if lexer := highlightGuessLexerFromCode("plain words"); lexer != nil {
		t.Errorf("guess plain = %v, want nil", lexer)
	}

	// A lexer without aliases reports its display name.
	custom := &highlightLexer{name: "Plain", extensions: []string{".plain"}, tokenize: tokenizeTextLines}
	t.Cleanup(func() {
		delete(highlightLexerByName, "plain")
		delete(highlightLexerByExt, ".plain")
		for index, lexer := range highlightLexers {
			if lexer == custom {
				highlightLexers = append(highlightLexers[:index], highlightLexers[index+1:]...)
				break
			}
		}
	})
	registerHighlightLexer(custom)
	if got := GuessLanguage("x", "file.plain"); got != "Plain" {
		t.Errorf("GuessLanguage no-alias lexer = %q, want Plain", got)
	}
	// Empty code with a known extension falls back to the extension name.
	if got := GuessLanguage("", "foo.py"); got != "python" {
		t.Errorf("GuessLanguage empty code path = %q, want python", got)
	}
	// Unknown extension without code.
	if got := GuessLanguage("", "foo.bogus"); got != "default" {
		t.Errorf("GuessLanguage unknown ext = %q, want default", got)
	}
	// tcss extension without code.
	if got := GuessLanguage("", "foo.tcss"); got != "scss" {
		t.Errorf("GuessLanguage tcss = %q, want scss", got)
	}
}

func TestCoverageHighlightFunctionEdgeCases(t *testing.T) {
	// Empty text language.
	content := Highlight("", WithHighlightLanguage("text"))
	if content.Plain() != "" {
		t.Errorf("empty text plain = %q", content.Plain())
	}
	// All builtin languages with a simple snippet containing special markup.
	snippets := map[string]string{
		"text": "just text", "python": "x = 1", "json": `{"a": 1}`, "xml": "<a/>", "html": "<p>x</p>",
		"scss": "$x: 1;", "css": "a { color: red; }", "javascript": "let x = 1;", "typescript": "let x: number = 1;",
		"go": "var x = 1", "bash": "echo hi", "ruby": "puts :hi", "yaml": "a: 1", "toml": "a = 1",
		"markdown": "# hi", "sql": "SELECT 1", "c": "int x;", "cpp": "int x;", "java": "int x;", "rust": "let x = 1;",
	}
	for language, code := range snippets {
		got := Highlight(code, WithHighlightLanguage(language))
		if got.Plain() != code {
			t.Errorf("Highlight(%s).Plain() = %q, want %q", language, got.Plain(), code)
		}
	}
	// Options, nil option and path based language.
	_ = Highlight("x", WithHighlightPath("file.py"), WithHighlightTabSize(2), nil, WithHighlightTheme(ANSIDarkHighlightTheme))
}

// ---------------------------------------------------------------------------
// css_transition.go
// ---------------------------------------------------------------------------

func TestCoverageTransitionFormatting(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{math.NaN(), "nan"},
		{math.Inf(1), "inf"},
		{math.Inf(-1), "-inf"},
		{1.25, "1.2"},
		{math.Copysign(0, -1), "-0.0"},
	}
	for _, tc := range cases {
		if got := txcss.StyleFormatOneDecimal(tc.value); got != tc.want {
			t.Errorf("styleFormatOneDecimal(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
	if got := txcss.NewTransition(0.5, "ease-in", 0).String(); got != "0.5s ease-in" {
		t.Errorf("eased transition = %q", got)
	}
	// Non-empty container accessors.
	populated := txcss.NewTransitions()
	populated.Set("width", txcss.NewTransition(1, "linear", 0))
	populated.Set("height", txcss.NewTransition(2, "ease", 0.5))
	if keys := populated.Keys(); len(keys) != 2 || keys[0] != "width" || keys[1] != "height" {
		t.Errorf("Keys = %v", keys)
	}
	if items := populated.Items(); len(items) != 2 || items[1].Name != "height" || items[1].Transition.Duration != 2 {
		t.Errorf("Items = %v", items)
	}
	copied := populated.Copy()
	copied.Set("color", txcss.NewTransition(1, "linear", 0))
	if populated.Len() != 2 || copied.Len() != 3 {
		t.Errorf("Copy independence failed: orig=%d copy=%d", populated.Len(), copied.Len())
	}
	mapped := populated.Map()
	if len(mapped) != 2 || mapped["width"].Duration != 1 {
		t.Errorf("Map = %v", mapped)
	}
	fromMap := txcss.TransitionsFromMap(map[string]txcss.Transition{"b": txcss.NewTransition(1, "linear", 0), "a": txcss.NewTransition(2, "linear", 0)})
	if keys := fromMap.Keys(); len(keys) != 2 || keys[0] != "a" || keys[1] != "b" {
		t.Errorf("TransitionsFromMap keys = %v", keys)
	}
	// NaN/Inf duration string forms.
	if got := txcss.NewTransition(math.NaN(), "linear", 0).String(); got != "nans" {
		t.Errorf("NaN transition = %q", got)
	}
	if got := txcss.NewTransition(math.Inf(1), "ease-in", 0.5).String(); got != "infs ease-in 0.5" {
		t.Errorf("Inf transition = %q", got)
	}
}

func TestCoverageTransitionsZeroValue(t *testing.T) {
	var zero txcss.Transitions
	if zero.Len() != 0 {
		t.Errorf("zero Len = %d", zero.Len())
	}
	if !zero.IsEmpty() {
		t.Error("zero IsEmpty = false")
	}
	if zero.Has("x") {
		t.Error("zero Has = true")
	}
	if _, ok := zero.Get("x"); ok {
		t.Error("zero Get found")
	}
	if keys := zero.Keys(); keys == nil || len(keys) != 0 {
		t.Errorf("zero Keys = %#v", keys)
	}
	if items := zero.Items(); items == nil || len(items) != 0 {
		t.Errorf("zero Items = %#v", items)
	}
	if mapped := zero.Map(); mapped == nil || len(mapped) != 0 {
		t.Errorf("zero Map = %#v", mapped)
	}
	if copied := zero.Copy(); copied.Len() != 0 {
		t.Errorf("zero Copy Len = %d", copied.Len())
	}
	zero.Delete("missing")
	zero.Set("width", txcss.DefaultTransition())
	if zero.Len() != 1 || !zero.Has("width") {
		t.Errorf("zero Set failed: len=%d has=%v", zero.Len(), zero.Has("width"))
	}

	other := txcss.NewTransitions()
	other.Set("height", txcss.DefaultTransition())
	other.Delete("height")
	other.Delete("not-there")
	if other.Len() != 0 {
		t.Errorf("Delete leftover len = %d", other.Len())
	}
	self := zero
	if !zero.Equal(self) {
		t.Error("Transitions.Equal(self) = false")
	}
	if zero.Equal(other) {
		t.Error("different lengths should not be equal")
	}
	empty := txcss.NewTransitions()
	if !empty.Equal(txcss.Transitions{}) {
		t.Error("empty Transitions should equal zero value")
	}
	if !(txcss.Transitions{}).Equal(empty) {
		t.Error("zero value should equal empty Transitions")
	}

	a := txcss.NewTransitions()
	a.Set("width", txcss.NewTransition(1, "linear", 0))
	b := txcss.NewTransitions()
	b.Set("width", txcss.NewTransition(2, "linear", 0))
	if a.Equal(b) {
		t.Error("different transitions should not be equal")
	}
	c := txcss.NewTransitions()
	c.Set("color", txcss.NewTransition(1, "linear", 0))
	if a.Equal(c) {
		t.Error("different keys should not be equal")
	}
	if a.Get("width"); a.IsEmpty() {
		t.Error("a should not be empty")
	}
}

// ---------------------------------------------------------------------------
// css_scalar_animation.go
// ---------------------------------------------------------------------------

type ccwAnimWidget struct {
	outer     txgeom.Size
	app       txgeom.Size
	callLater []func()
}

func (w *ccwAnimWidget) OuterSize() txgeom.Size { return w.outer }
func (w *ccwAnimWidget) AppSize() txgeom.Size   { return w.app }
func (w *ccwAnimWidget) CallLater(callback func()) {
	w.callLater = append(w.callLater, callback)
}

func ccwFloatPtr(value float64) *float64 { return &value }

func TestCoverageScalarAnimationHelpers(t *testing.T) {
	linear := txcss.ScalarAnimationLinear(nil)
	if got := linear(0.25); got != 0.25 {
		t.Errorf("default easing(0.25) = %v", got)
	}
	custom := func(f float64) float64 { return f * f }
	if got := txcss.ScalarAnimationLinear(custom)(0.5); got != 0.25 {
		t.Errorf("custom easing(0.5) = %v", got)
	}

	size := txgeom.Size{Width: 100, Height: 50}
	var nilScalar *txcssscalar.Scalar
	var nilOffset *txcssscalar.ScalarOffset
	resolveCases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"nil", nil, true},
		{"scalar", txcssscalar.ScalarFromNumber(2), false},
		{"scalar ptr", &txcssscalar.Scalar{Value: 2, Unit: txcssscalar.UnitCells}, false},
		{"nil scalar ptr", nilScalar, true},
		{"offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 1, Y: 2}), false},
		{"offset ptr", &txcssscalar.NullScalar, false},
		{"nil offset ptr", nilOffset, true},
		{"bad type", "x", true},
	}
	for _, tc := range resolveCases {
		_, err := txcss.ScalarAnimationResolve(tc.value, size, size)
		if (err != nil) != tc.wantErr {
			t.Errorf("scalarAnimationResolve(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}

	normalizeCases := []struct {
		value   any
		wantErr bool
	}{
		{txcssscalar.ScalarFromNumber(1), false},
		{&txcssscalar.Scalar{Value: 1}, false},
		{nilScalar, true},
		{txcssscalar.ScalarOffset{}, false},
		{&txcssscalar.ScalarOffset{}, false},
		{nilOffset, true},
		{"bad", true},
	}
	for _, tc := range normalizeCases {
		if _, err := txcss.ScalarAnimationNormalizeValue(tc.value); (err != nil) != tc.wantErr {
			t.Errorf("scalarAnimationNormalizeValue(%#v) err = %v, wantErr %v", tc.value, err, tc.wantErr)
		}
	}
}

func TestCoverageScalarAnimationErrors(t *testing.T) {
	widget := &ccwAnimWidget{outer: txgeom.Size{Width: 100, Height: 50}, app: txgeom.Size{Width: 100, Height: 50}}
	styles := txcss.NewStyles()
	styles.SetWidth(10)
	styles.SetOffset(txgeom.Offset{X: 0, Y: 0})

	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "width", txcssscalar.ScalarFromNumber(20), txcss.ScalarAnimationOptions{}); err == nil {
		t.Error("expected error without speed or duration")
	}
	if _, err := txcss.NewScalarAnimation(nil, styles, 0, "width", txcssscalar.ScalarFromNumber(20), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)}); err == nil {
		t.Error("expected widget error")
	}
	if _, err := txcss.NewScalarAnimation(widget, nil, 0, "width", txcssscalar.ScalarFromNumber(20), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)}); err == nil {
		t.Error("expected styles error")
	}
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "width", nil, txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)}); err == nil {
		t.Error("expected normalize error")
	}
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "does_not_exist", txcssscalar.ScalarFromNumber(20), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)}); err == nil {
		t.Error("expected unknown attribute error")
	}
	// Start value cannot be resolved (raw int rule instead of Scalar).
	badStyles := txcss.NewStyles()
	badStyles.Rules["width"] = 5
	if _, err := txcss.NewScalarAnimation(widget, badStyles, 0, "width", txcssscalar.ScalarFromNumber(20), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)}); err == nil {
		t.Error("expected start resolve error")
	}
	// Destination value cannot be resolved (auto unit).
	badDest := txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto, PercentUnit: txcssscalar.UnitWidth}
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "width", badDest, txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)}); err == nil {
		t.Error("expected destination resolve error")
	}

	// Speed derived duration for offsets.
	offsetStyles := txcss.NewStyles()
	offsetStyles.SetOffset(txgeom.Offset{X: 0, Y: 0})
	anim, err := txcss.NewScalarAnimation(widget, offsetStyles, 0, "offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 10, Y: 0}), txcss.ScalarAnimationOptions{Speed: ccwFloatPtr(10)})
	if err != nil {
		t.Fatalf("offset speed animation: %v", err)
	}
	if anim.Duration != 1 {
		t.Errorf("offset speed duration = %v, want 1", anim.Duration)
	}
	if anim.Level != txcontracts.AnimationLevelFull {
		t.Errorf("default level = %q, want full", anim.Level)
	}
	// Zero speed divides by zero.
	if _, err := txcss.NewScalarAnimation(widget, offsetStyles, 0, "offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 10, Y: 0}), txcss.ScalarAnimationOptions{Speed: ccwFloatPtr(0)}); err == nil {
		t.Error("expected division by zero error")
	}
	// Speed with scalar start.
	if _, err := txcss.NewScalarAnimation(widget, styles, 0, "width", txcssscalar.ScalarFromNumber(20), txcss.ScalarAnimationOptions{Speed: ccwFloatPtr(1)}); err == nil {
		t.Error("expected Fraction has no get_distance_to error")
	}
	// Speed with offset start but scalar destination (e.g. offset attribute to scalar).
	if _, err := txcss.NewScalarAnimation(widget, offsetStyles, 0, "offset", txcssscalar.ScalarFromNumber(2), txcss.ScalarAnimationOptions{Speed: ccwFloatPtr(1)}); err == nil {
		t.Error("expected Fraction has no x error")
	}
}

func TestCoverageScalarAnimationCallAndStop(t *testing.T) {
	widget := &ccwAnimWidget{outer: txgeom.Size{Width: 100, Height: 50}, app: txgeom.Size{Width: 100, Height: 50}}
	styles := txcss.NewStyles()
	styles.SetWidth(0)
	anim, err := txcss.NewScalarAnimation(widget, styles, 0, "width", txcssscalar.ScalarFromNumber(10), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1), Easing: func(f float64) float64 { return f }})
	if err != nil {
		t.Fatalf("NewScalarAnimation: %v", err)
	}
	if anim.Call(0.5) {
		t.Error("Call at half should not complete")
	}
	if got := styles.Width(); got == nil || got.Value != 5 {
		t.Errorf("width at half = %v, want 5", got)
	}
	// Same value again does not reset the rule.
	again, againErr := txcss.NewScalarAnimation(widget, styles, 0, "width", txcssscalar.ScalarFromNumber(10), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1), Easing: func(f float64) float64 { return f }})
	if againErr != nil {
		t.Fatalf("NewScalarAnimation: %v", againErr)
	}
	if setErr := again.Styles.SetWidth(txcssscalar.ScalarFromNumber(7.5)); setErr != nil {
		t.Fatalf("SetWidth: %v", setErr)
	}
	if again.Call(0.75) {
		t.Error("Call at 0.75 should not complete")
	}
	if rem := again.Call(1.0); !rem {
		t.Error("Call at end should complete")
	}
	if got := styles.Width(); got == nil || got.Value != 10 {
		t.Errorf("width at end = %v, want 10", got)
	}

	// Animation levels bypass interpolation.
	for _, tc := range []struct {
		name  string
		level txcontracts.AnimationLevel
		anim  txcontracts.AnimationLevel
	}{
		{"none", txcontracts.AnimationLevelNone, txcontracts.AnimationLevelFull},
		{"basic", txcontracts.AnimationLevelBasic, txcontracts.AnimationLevelFull},
	} {
		s := txcss.NewStyles()
		s.SetWidth(0)
		a, animErr := txcss.NewScalarAnimation(widget, s, 0, "width", txcssscalar.ScalarFromNumber(10), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1), Level: tc.anim})
		if animErr != nil {
			t.Fatalf("%s: %v", tc.name, animErr)
		}
		if !a.Call(0.1, tc.level) {
			t.Errorf("%s: expected completion", tc.name)
		}
		if got := s.Width(); got == nil || got.Value != 10 {
			t.Errorf("%s: width = %v, want 10", tc.name, got)
		}
	}

	// Offset animation.
	offsetStyles := txcss.NewStyles()
	offsetStyles.SetOffset(txgeom.Offset{X: 0, Y: 0})
	offsetAnim, err := txcss.NewScalarAnimation(widget, offsetStyles, 0, "offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 10, Y: 20}), txcss.ScalarAnimationOptions{Duration: ccwFloatPtr(1)})
	if err != nil {
		t.Fatalf("offset animation: %v", err)
	}
	if offsetAnim.Call(0.5) {
		t.Error("offset animation completed early")
	}
	if got := offsetStyles.GetRule("offset"); got == nil {
		t.Error("offset rule not set")
	}
	if !offsetAnim.Call(2) {
		t.Error("offset animation at past end should complete")
	}

	// Mismatched Start/Destination types return false from Call.
	badDest := &txcss.ScalarAnimation{Styles: styles, Attribute: "width", Start: txgeom.Offset{}, Destination: txcssscalar.ScalarFromNumber(1), Easing: txcss.ScalarAnimationLinear(nil), Duration: 1}
	if badDest.Call(0.5) {
		t.Error("offset start + scalar destination should return false")
	}
	badStart := &txcss.ScalarAnimation{Styles: styles, Attribute: "width", Start: txcssscalar.ScalarFromNumber(1), Destination: txgeom.Offset{}, Easing: txcss.ScalarAnimationLinear(nil), Duration: 1}
	if badStart.Call(0.5) {
		t.Error("scalar start + offset destination should return false")
	}
	// Unknown start type returns false.
	unknown := &txcss.ScalarAnimation{Styles: styles, Attribute: "width", Start: "bad", Destination: txcssscalar.ScalarFromNumber(1), Easing: txcss.ScalarAnimationLinear(nil), Duration: 1}
	if unknown.Call(0.5) {
		t.Error("unknown start should return false")
	}
	// Rational start with a non-rational destination returns false.
	ratStart := &txcss.ScalarAnimation{Styles: styles, Attribute: "width", Start: big.NewRat(1, 1), Destination: "bad", Easing: txcss.ScalarAnimationLinear(nil), Duration: 1}
	if ratStart.Call(0.5) {
		t.Error("rational start with bad destination should return false")
	}

	// setAttribute panics on validation errors.
	panicky := &txcss.ScalarAnimation{Styles: styles, Attribute: "width", FinalValue: "not-a-scalar"}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("setAttribute should panic on invalid value")
			}
		}()
		panicky.SetAttribute("not-a-scalar")
	}()

	// Default Stop completes the animation.
	completeStyles := txcss.NewStyles()
	completeStyles.SetWidth(1)
	completing := &txcss.ScalarAnimation{Styles: completeStyles, Attribute: "width", FinalValue: txcssscalar.ScalarFromNumber(5)}
	completing.Stop()
	if got := completeStyles.Width(); got == nil || got.Value != 5 {
		t.Errorf("width after Stop() = %v, want 5", got)
	}

	// Stop(complete=False) leaves the value alone but invokes callback.
	callbackCount := 0
	stopStyles := txcss.NewStyles()
	stopStyles.SetWidth(3)
	stopped := &txcss.ScalarAnimation{Styles: stopStyles, Attribute: "width", FinalValue: txcssscalar.ScalarFromNumber(99), OnComplete: func() { callbackCount++ }}
	stopped.Stop(false)
	if callbackCount != 1 {
		t.Errorf("callback count = %d, want 1", callbackCount)
	}
	if got := stopStyles.Width(); got == nil || got.Value != 3 {
		t.Errorf("width after Stop(false) = %v, want 3", got)
	}
	// Equal handles non-animation and compares final value and duration.
	other := &txcss.ScalarAnimation{FinalValue: txcssscalar.ScalarFromNumber(99), Duration: 0}
	if !stopped.Equal(other) {
		t.Error("Equal should compare final value and duration")
	}
	if stopped.Equal("other") {
		t.Error("Equal(non-animation) = true")
	}
}

// ---------------------------------------------------------------------------
// walk.go
// ---------------------------------------------------------------------------

type ccwWalkStringer struct{ value string }

func (n *ccwWalkStringer) DisplayedAndVisibleChildren() []any { return []any{n.value} }

type ccwWalkChildrenField struct {
	Children []string
	Hidden   string `json:"hidden"`
}

type ccwWalkChildrenMethod struct{}

func (ccwWalkChildrenMethod) Children() []any { return []any{"c"} }

type ccwWalkSelectable struct {
	children  []any
	order     int
	container bool
	allow     bool
	region    txgeom.Region
}

func (n *ccwWalkSelectable) SelectionOrder() int          { return n.order }
func (n *ccwWalkSelectable) IsContainer() bool            { return n.container }
func (n *ccwWalkSelectable) AllowSelect() bool            { return n.allow }
func (n *ccwWalkSelectable) ContentRegion() txgeom.Region { return n.region }
func (n *ccwWalkSelectable) Children() []any              { return n.children }

type ccwWalkMethodOnly struct{}

func (ccwWalkMethodOnly) Alpha() int { return 7 }

func TestCoverageWalkFiltersAndHelpers(t *testing.T) {
	// Filter construction and matching.
	if f := newWalkFilter(nil); f.typ != nil || f.fn != nil {
		t.Errorf("nil filter = %+v", f)
	}
	if f := newWalkFilter(reflect.TypeOf(0)); f.typ != reflect.TypeOf(0) {
		t.Errorf("type filter = %+v", f)
	}
	predicate := func(v any) bool { return v == "yes" }
	if f := newWalkFilter(predicate); !f.match("yes") || f.match("no") {
		t.Error("predicate filter mismatch")
	}
	f := newWalkFilter(reflect.TypeOf(0))
	if f.match(nil) {
		t.Error("typed filter should not match nil")
	}
	if f.match("x") {
		t.Error("int-typed filter matched string")
	}
	if f.match(int32(0)) {
		t.Error("int-typed filter matched int32")
	}
	// Named bool/number values through reflection.
	type namedBool bool
	type namedInt int
	type namedFloat float64
	type namedString string
	type namedUint uint
	type ccwStringer struct{ s string }

	if got := txcss.StylePyRepr(nil); got != "None" {
		t.Errorf("stylePyRepr(nil) = %q", got)
	}
	if got := txcss.StylePyRepr("a'b"); got != `"a'b"` {
		t.Errorf("stylePyRepr(string) = %q", got)
	}
	if got := txcss.StylePyRepr(true); got != "True" {
		t.Errorf("stylePyRepr(true) = %q", got)
	}
	if got := txcss.StylePyRepr(false); got != "False" {
		t.Errorf("stylePyRepr(false) = %q", got)
	}
	if got := txcss.StylePyRepr(1.5); got != "1.5" {
		t.Errorf("stylePyRepr(1.5) = %q", got)
	}
	if got := txcss.StylePyRepr(float32(1.5)); got != "1.5" {
		t.Errorf("stylePyRepr(float32) = %q", got)
	}
	if got := txcss.StylePyRepr(namedString("x")); got != "'x'" {
		t.Errorf("stylePyRepr(namedString) = %q", got)
	}
	if got := txcss.StylePyRepr(namedBool(true)); got != "True" {
		t.Errorf("stylePyRepr(namedBool) = %q", got)
	}
	if got := txcss.StylePyRepr(namedFloat(2.0)); got != "2.0" {
		t.Errorf("stylePyRepr(namedFloat) = %q", got)
	}
	if got := txcss.StylePyRepr(namedInt(-3)); got != "-3" {
		t.Errorf("stylePyRepr(namedInt) = %q", got)
	}
	if got := txcss.StylePyRepr(namedUint(4)); got != "4" {
		t.Errorf("stylePyRepr(namedUint) = %q", got)
	}
	if got := txcss.StylePyRepr(int8(8)); got != "8" {
		t.Errorf("stylePyRepr(int8) = %q", got)
	}
	if got := txcss.StylePyRepr(uint16(8)); got != "8" {
		t.Errorf("stylePyRepr(uint16) = %q", got)
	}
	if got := txcss.StylePyRepr(ccwStringer{s: "s"}); got != "{s}" {
		t.Errorf("stylePyRepr(struct) = %q", got)
	}

	if got := txcss.StylePyStr(nil); got != "None" {
		t.Errorf("stylePyStr(nil) = %q", got)
	}
	if got := txcss.StylePyStr("x"); got != "x" {
		t.Errorf("stylePyStr(string) = %q", got)
	}
	if got := txcss.StylePyStr(true); got != "True" || txcss.StylePyStr(false) != "False" {
		t.Errorf("stylePyStr(bool) = %q", txcss.StylePyStr(false))
	}
	if got := txcss.StylePyStr(1.5); got != "1.5" || txcss.StylePyStr(float32(1.5)) != "1.5" {
		t.Errorf("stylePyStr(float) = %q", got)
	}
	if got := txcss.StylePyStr(namedString("x")); got != "x" {
		t.Errorf("stylePyStr(namedString) = %q", got)
	}
	if got := txcss.StylePyStr(namedBool(true)); got != "True" {
		t.Errorf("stylePyStr(namedBool) = %q", got)
	}
	if got := txcss.StylePyStr(namedFloat(2.0)); got != "2.0" {
		t.Errorf("stylePyStr(namedFloat) = %q", got)
	}
	if got := txcss.StylePyStr(namedInt(-3)); got != "-3" {
		t.Errorf("stylePyStr(namedInt) = %q", got)
	}
	if got := txcss.StylePyStr(namedUint(4)); got != "4" {
		t.Errorf("stylePyStr(namedUint) = %q", got)
	}

	// styleAsNumber / styleAsIntValue / styleTruthy across types.
	boolPtr := true
	if v, ok := txcss.StyleAsNumber(boolPtr); !ok || v != 1 {
		t.Errorf("styleAsNumber(bool ptr) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsNumber(namedBool(false)); !ok || v != 0 {
		t.Errorf("styleAsNumber(named bool) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsNumber(namedInt(5)); !ok || v != 5 {
		t.Errorf("styleAsNumber(named int) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsNumber(namedUint(5)); !ok || v != 5 {
		t.Errorf("styleAsNumber(named uint) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsNumber(namedFloat(1.5)); !ok || v != 1.5 {
		t.Errorf("styleAsNumber(named float) = %v, %v", v, ok)
	}
	if _, ok := txcss.StyleAsNumber("x"); ok {
		t.Error("styleAsNumber(string) = ok")
	}
	if v, ok := txcss.StyleAsIntValue(boolPtr); !ok || v != 1 {
		t.Errorf("styleAsIntValue(bool ptr) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsIntValue(namedBool(false)); !ok || v != 0 {
		t.Errorf("styleAsIntValue(named bool) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsIntValue(namedInt(5)); !ok || v != 5 {
		t.Errorf("styleAsIntValue(named int) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsIntValue(namedUint(5)); !ok || v != 5 {
		t.Errorf("styleAsIntValue(named uint) = %v, %v", v, ok)
	}
	if v, ok := txcss.StyleAsIntValue(namedFloat(1.9)); !ok || v != 1 {
		t.Errorf("styleAsIntValue(named float) = %v, %v", v, ok)
	}
	if _, ok := txcss.StyleAsIntValue("x"); ok {
		t.Error("styleAsIntValue(string) = ok")
	}
	if v, ok := txcss.StyleAsIntValue(1.9); !ok || v != 1 {
		t.Errorf("styleAsIntValue(1.9) = %v, %v", v, ok)
	}
	if txcss.StyleTruthy(nil) || txcss.StyleTruthy(false) || txcss.StyleTruthy("") || txcss.StyleTruthy(0) {
		t.Error("falsy values reported truthy")
	}
	if !txcss.StyleTruthy(true) || !txcss.StyleTruthy("x") || !txcss.StyleTruthy(1) {
		t.Error("truthy values reported falsy")
	}
	if !txcss.StyleTruthy(namedString("x")) || txcss.StyleTruthy(namedString("")) {
		t.Error("named string truthiness")
	}
	if !txcss.StyleTruthy([]int{1}) || txcss.StyleTruthy([]int{}) {
		t.Error("slice truthiness")
	}
	if !txcss.StyleTruthy(map[string]int{"a": 1}) || txcss.StyleTruthy(map[string]int{}) {
		t.Error("map truthiness")
	}
	if !txcss.StyleTruthy(&boolPtr) || txcss.StyleTruthy((*int)(nil)) {
		t.Error("pointer truthiness")
	}
	if !txcss.StyleTruthy(ccwStringer{}) {
		t.Error("struct should be truthy")
	}

	// walkMatch for non-DOM values.
	anyType := reflect.TypeOf((*any)(nil)).Elem()
	if !newWalkFilter(anyType).match(5) {
		t.Error("interface filter should match int")
	}
	if !newWalkFilter(reflect.TypeOf("")).match("x") {
		t.Error("string type filter mismatch")
	}
	if newWalkFilter(reflect.TypeOf(0)).match("x") {
		t.Error("int type filter matched string")
	}
	exemplar := newWalkFilter(5)
	if !exemplar.match(1) || exemplar.match("x") {
		t.Error("exemplar filter mismatch")
	}
}

func TestCoverageWalkTypedHelpers(t *testing.T) {
	if got := walkChildrenOf(&ccwWalkStringer{value: "v"}); len(got) != 1 || got[0] != "v" {
		t.Errorf("walkChildrenOf interface = %v", got)
	}
	if got := walkChildrenOf(ccwWalkChildrenMethod{}); len(got) != 1 || got[0] != "c" {
		t.Errorf("walkChildrenOf method = %v", got)
	}
	if got := walkChildrenOf(ccwWalkChildrenField{}); got != nil {
		t.Errorf("walkChildrenOf struct field = %v", got)
	}
	if got := walkChildrenOf(ccwWalkMethodOnly{}); got != nil {
		t.Errorf("walkChildrenOf missing = %v", got)
	}
	if got := walkChildrenOf(nil); got != nil {
		t.Errorf("walkChildrenOf(nil) = %v", got)
	}

	node := &ccwWalkSelectable{order: 3, container: true, allow: false, region: txgeom.Region{Width: 2, Height: 2}}
	if got := walkSelectionOrder(node); got != [2]int{3, 0} {
		t.Errorf("walkSelectionOrder = %v", got)
	}
	if !walkIsContainer(node) || walkAllowSelect(node) {
		t.Error("walkIsContainer/walkAllowSelect mismatch")
	}
	if region, ok := walkContentRegion(node); !ok || region != node.region {
		t.Errorf("walkContentRegion = %v, %v", region, ok)
	}

	// Defaults for types with no relevant methods.
	if walkIsContainer(struct{}{}) || !walkAllowSelect(struct{}{}) {
		t.Error("walkIsContainer/walkAllowSelect defaults wrong")
	}
	if _, ok := walkContentRegion(struct{}{}); ok {
		t.Error("walkContentRegion default should be false")
	}
	if got := walkSelectionOrder(struct{}{}); got != [2]int{} {
		t.Errorf("walkSelectionOrder default = %v", got)
	}
	if walkSelectionOrder(nil) != [2]int{} {
		t.Error("walkSelectionOrder(nil) should be zero")
	}
}

func TestCoverageWalkDepthAndBreadthCallbacks(t *testing.T) {
	// Build a small DOM tree with widgets/DOM nodes.
	root := NewWidget()
	root.Init(root)
	childA := NewWidget(WithID("a"))
	childA.Init(childA)
	childB := NewWidget(WithID("b"))
	childB.Init(childB)
	// Walking a root with no children stops immediately when the callback
	// returns false (covers early return in includeRoot branch).
	count := 0
	for range WalkDepthFirst(root, nil, true) {
		count++
		break
	}
	if count != 1 {
		t.Errorf("depth first count = %d, want 1", count)
	}
	count = 0
	for range WalkDepthFirst(root, func(any) bool { return true }, true) {
		count++
		break
	}
	if count != 1 {
		t.Errorf("depth first filtered count = %d, want 1", count)
	}
	count = 0
	for range WalkBreadthFirst(root, func(any) bool { return true }, true) {
		count++
		break
	}
	if count != 1 {
		t.Errorf("breadth first count = %d, want 1", count)
	}
	// Walk child yields stop early inside the stack loop.
	count = 0
	for range WalkDepthFirst(root, func(any) bool { return true }, true) {
		count++
		if count >= 1 {
			break
		}
	}
	// walkWithRoot default/explicit.
	if !walkWithRoot(nil) || walkWithRoot([]bool{false}) || !walkWithRoot([]bool{true}) {
		t.Error("walkWithRoot mismatch")
	}
	// walkSelectionOrder / walkIsContainer / walkAllowSelect / walkContentRegion
	// with interface providers.
	node := &ccwWalkSelectable{order: 3, container: true, allow: false, region: txgeom.Region{Width: 2, Height: 2}}
	if region, ok := walkContentRegion(node); walkSelectionOrder(node) != [2]int{3, 0} || !walkIsContainer(node) || walkAllowSelect(node) || !ok || region != node.region {
		t.Error("ccwWalkSelectable interface provider mismatch")
	}
	if walkSelectionOrder(ccwWalkMethodOnly{}) != [2]int{} || walkIsContainer(ccwWalkMethodOnly{}) || !walkAllowSelect(ccwWalkMethodOnly{}) {
		t.Error("default values mismatch")
	}
	if _, ok := walkContentRegion(ccwWalkMethodOnly{}); ok {
		t.Error("walkContentRegion default should be false")
	}

	// WalkSelectableWidgets over fake selectable nodes to cover the
	// non-DOM container branch and early returns.
	leaf := &ccwWalkSelectable{allow: true, region: txgeom.Region{Width: 1, Height: 1}}
	hidden := &ccwWalkSelectable{allow: false, region: txgeom.Region{Width: 1, Height: 1}}
	parent := &ccwWalkSelectable{container: true, allow: true, children: []any{leaf, hidden}, region: txgeom.Region{Width: 5, Height: 5}}
	var visited []any
	for n := range WalkSelectableWidgets(parent, txgeom.NewShape([]txgeom.Region{{Width: 5, Height: 5}}), map[*DOMNode]struct{}{}) {
		visited = append(visited, n)
	}
	if len(visited) != 1 || visited[0] != leaf {
		t.Errorf("WalkSelectableWidgets visited = %v, want [leaf]", visited)
	}
	// Early break from yield.
	visited = nil
	for n := range WalkSelectableWidgets(parent, txgeom.NewShape([]txgeom.Region{{Width: 5, Height: 5}}), nil) {
		visited = append(visited, n)
		break
	}
	if len(visited) != 1 {
		t.Errorf("WalkSelectableWidgets early break visited = %d", len(visited))
	}
	// Containers matched by equality for non-DOM interface nodes.
	// walkNodesEqual with equal values.
	if !walkNodesEqual(ccwWalkMethodOnly{}, ccwWalkMethodOnly{}) {
		t.Error("walkNodesEqual equal structs")
	}
	if walkNodesEqual(nil, ccwWalkMethodOnly{}) {
		t.Error("walkNodesEqual nil vs value")
	}
	// WalkDepthFirst with predicate returning false for root and children.
	for range WalkDepthFirst(root, func(any) bool { return false }, true) {
		t.Error("filtered root should not yield")
	}
	// WalkBreadthFirst with no root.
	for range WalkBreadthFirst(root, func(v any) bool { return v != nil }, false) {
	}
	// child constructors used to avoid unused variable warnings
	_ = childA
	_ = childB
}

func TestCoverageWalkSelectableContainerReflection(t *testing.T) {
	// A non-DOM root with no children still yields itself because AllowSelect
	// defaults to true.
	visited := 0
	for range WalkSelectableWidgets(123, txgeom.NewShape(nil), nil) {
		visited++
	}
	if visited != 1 {
		t.Errorf("WalkSelectableWidgets(123) yielded %d, want 1", visited)
	}

	// Non-DOM containers visit their children in selection order.
	root := &ccwWalkSelectable{container: true, allow: true, region: txgeom.Region{Width: 4, Height: 4}}
	inside := &ccwWalkSelectable{allow: true, region: txgeom.Region{X: 1, Y: 1, Width: 1, Height: 1}}
	outside := &ccwWalkSelectable{allow: true, region: txgeom.Region{X: 10, Y: 10, Width: 1, Height: 1}}
	root.children = []any{inside, outside}
	var got []any
	for n := range WalkSelectableWidgets(root, txgeom.NewShape([]txgeom.Region{{Width: 2, Height: 2}}), nil) {
		got = append(got, n)
	}
	if len(got) != 2 || got[0] != inside || got[1] != outside {
		t.Errorf("selectable children = %v, want [inside outside]", got)
	}
}

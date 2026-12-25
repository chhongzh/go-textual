package textual

// render_core_coverage_test.go contains focused coverage tests for the
// render-core helpers: markup edge cases, style meta data handling, selection
// state/reflection helpers and the built-in syntax highlighting lexers.

import (
	"reflect"
	"strings"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Markup helpers
// ---------------------------------------------------------------------------

func TestRenderCoreMarkupCoverage(t *testing.T) {
	// Escape is an alias for EscapeMarkup.
	if got := Escape("[bold]x"); got != `\[bold]x` {
		t.Errorf("Escape = %q", got)
	}

	// newStyleTokenizer builds the style state machine.
	state := newStyleTokenizer()
	tokens, err := state.Tokenize("bold red", txcsstypes.CSSLocation{Path: "inline style", Variable: ""})
	if err != nil {
		t.Fatalf("newStyleTokenizer Tokenize: %v", err)
	}
	if len(tokens) == 0 {
		t.Errorf("newStyleTokenizer returned no tokens")
	}

	// Escaped bracket sentinels avoid existing private-use runes.
	text, openSentinel, closeSentinel := markupTransformEscapedBrackets("\uE000\uE001\\[x\\]")
	if openSentinel != 0xE002 || closeSentinel != 0xE003 {
		t.Errorf("sentinels = %U/%U, want U+E002/U+E003", openSentinel, closeSentinel)
	}
	restored := markupRestoreBrackets(text, openSentinel, closeSentinel)
	if restored != "\uE000\uE001\\[x\\]" {
		t.Errorf("restored = %q", restored)
	}
	if got := markupRestoreBrackets("plain", openSentinel, closeSentinel); got != "plain" {
		t.Errorf("restore without sentinels = %q", got)
	}

	// markupSpanStyleFromString returns the style unchanged.
	if got := markupSpanStyleFromString("bold red"); got != "bold red" {
		t.Errorf("markupSpanStyleFromString = %q", got)
	}

	// markupStyleValue resolves base style arguments.
	bold := NewStyle(WithStyleBold(true))
	nullStyle := NullStyle
	var nilStyle *Style
	styleValueTests := []struct {
		name     string
		input    any
		want     any
		wantUsed bool
	}{
		{"nil", nil, nil, false},
		{"empty string", "", nil, false},
		{"string", "red", "red", true},
		{"null style", nullStyle, nil, false},
		{"null style pointer", &nullStyle, nil, false},
		{"nil style pointer", nilStyle, nil, false},
		{"style value", bold, bold, true},
		{"style pointer", &bold, bold, true},
		{"other", 42, 42, true},
	}
	for _, test := range styleValueTests {
		got, used := markupStyleValue(test.input)
		if used != test.wantUsed || !reflect.DeepEqual(got, test.want) {
			t.Errorf("markupStyleValue(%s) = (%v, %v), want (%v, %v)", test.name, got, used, test.want, test.wantUsed)
		}
	}

	// markupTemplateValueString mirrors Python's str() for template values.
	valueTests := []struct {
		input any
		want  string
	}{
		{"text", "text"},
		{nil, "None"},
		{true, "True"},
		{false, "False"},
		{3.5, "3.5"},
		{42, "42"},
	}
	for _, test := range valueTests {
		if got := markupTemplateValueString(test.input); got != test.want {
			t.Errorf("markupTemplateValueString(%v) = %q, want %q", test.input, got, test.want)
		}
	}

	// markupSafeSubstitute handles invalid and missing placeholders.
	variables := map[string]any{"name": "Will", "num": 42}
	substituteTests := []struct {
		template string
		vars     map[string]any
		want     string
	}{
		{"a$", variables, "a$"},
		{"a$$b", variables, "a$b"},
		{"$name", nil, "$name"},
		{"${name}", variables, "Will"},
		{"${name", variables, "${name"},
		{"${}", variables, "${}"},
		{"${1name}", variables, "${1name}"},
		{"${a-b}", variables, "${a-b}"},
		{"${missing}", variables, "${missing}"},
		{"$missing", variables, "$missing"},
		{"price $5", variables, "price $5"},
		{"$num and $name", variables, "42 and Will"},
		{"$", nil, "$"},
	}
	for _, test := range substituteTests {
		if got := markupSafeSubstitute(test.template, test.vars); got != test.want {
			t.Errorf("markupSafeSubstitute(%q) = %q, want %q", test.template, got, test.want)
		}
	}

	// parseIntStrict mirrors Python's int().
	if value, parseErr := parseIntStrict(" 12 "); parseErr != nil || value != 12 {
		t.Errorf("parseIntStrict(12) = (%d, %v)", value, parseErr)
	}
	if _, parseErr := parseIntStrict("abc"); parseErr == nil {
		t.Errorf("parseIntStrict(abc) should fail")
	}

	// Style parse error paths: non-integer percentage and an empty meta key.
	if _, parseErr := ParseStyle("bold 12.5%"); parseErr == nil {
		t.Errorf("ParseStyle(bold 12.5%%) should fail")
	}
	if style, parseErr := ParseStyle("@click="); parseErr != nil {
		t.Errorf("ParseStyle(@click=) error: %v", parseErr)
	} else if style.Meta["@click"] != "" {
		t.Errorf("ParseStyle(@click=) meta = %#v", style.Meta)
	}
	if style, parseErr := ParseStyle("@click='x'"); parseErr != nil {
		t.Errorf("ParseStyle(@click='x') error: %v", parseErr)
	} else if style.Meta["@click"] != "x" {
		t.Errorf("ParseStyle(@click='x') meta = %#v", style.Meta)
	}
	if _, parseErr := ParseStyle("$missing", map[string]string{}); parseErr == nil {
		t.Errorf("ParseStyle($missing) should fail")
	}
	if style, parseErr := ParseStyle("$accent", map[string]string{"accent": "red"}); parseErr != nil {
		t.Errorf("ParseStyle variable error: %v", parseErr)
	} else if style.Foreground == nil || style.Foreground.Hex() != "#FF0000" {
		t.Errorf("ParseStyle variable foreground = %#v", style.Foreground)
	}
	if _, parseErr := ParseStyle("bold", map[string]string{"bad": "("}); parseErr == nil {
		t.Errorf("ParseStyle with invalid variable should fail")
	}

	// ToContent accepts *Style and other base styles.
	if content, parseErr := ToContent("plain", &bold, nil); parseErr != nil {
		t.Errorf("ToContent(*Style) error: %v", parseErr)
	} else if spans := content.Spans(); len(spans) != 1 {
		t.Errorf("ToContent(*Style) spans = %v", spans)
	}
	if content, parseErr := ToContent("plain", nilStyle, nil); parseErr != nil {
		t.Errorf("ToContent(nil *Style) error: %v", parseErr)
	} else if len(content.Spans()) != 0 {
		t.Errorf("ToContent(nil *Style) spans = %v", content.Spans())
	}
	if content, parseErr := ToContent("plain", 42, nil); parseErr != nil {
		t.Errorf("ToContent(other style) error: %v", parseErr)
	} else if spans := content.Spans(); len(spans) != 1 || spans[0].Style != 42 {
		t.Errorf("ToContent(other style) spans = %v", spans)
	}

	// The visual style parser registered in init parses styles for
	// Stylesheet.ParseStyle.
	stylesheet := NewStylesheet()
	parsed, err := stylesheet.ParseStyle("bold red")
	if err != nil {
		t.Fatalf("Stylesheet.ParseStyle default parser: %v", err)
	}
	style, ok := parsed.(Style)
	if !ok || style.Foreground == nil || style.Foreground.Hex() != "#FF0000" {
		t.Errorf("Stylesheet.ParseStyle default parser = %#v", parsed)
	}
}

// ---------------------------------------------------------------------------
// Style meta data
// ---------------------------------------------------------------------------

func TestRenderCoreStyleCoverage(t *testing.T) {
	// Optional color options.
	red := txcolor.NewColor(255, 0, 0)
	withBackground := NewStyle(WithStyleBackground(red), WithStyleBackgroundPtr(nil))
	if withBackground.Background != nil {
		t.Errorf("WithStyleBackgroundPtr(nil) = %#v", withBackground.Background)
	}
	withBackground = NewStyle(WithStyleBackgroundPtr(&red))
	if withBackground.Background == nil || *withBackground.Background != red {
		t.Errorf("WithStyleBackgroundPtr(color) = %#v", withBackground.Background)
	}
	withForeground := NewStyle(WithStyleForeground(red), WithStyleForegroundPtr(nil))
	if withForeground.Foreground != nil {
		t.Errorf("WithStyleForegroundPtr(nil) = %#v", withForeground.Foreground)
	}
	withForeground = NewStyle(WithStyleForegroundPtr(&red))
	if withForeground.Foreground == nil || *withForeground.Foreground != red {
		t.Errorf("WithStyleForegroundPtr(color) = %#v", withForeground.Foreground)
	}

	// Style.Parse method and GoString.
	parsed, err := Style{}.Parse("bold red")
	if err != nil || parsed.String() != "rgb(255,0,0) bold" {
		t.Errorf("Style.Parse = (%v, %v)", parsed, err)
	}
	if got := parsed.GoString(); got != parsed.String() {
		t.Errorf("GoString = %q, want %q", got, parsed.String())
	}

	// StyleFromStyles(nil) returns the null style.
	if got := StyleFromStyles(nil); !got.Equal(NullStyle) {
		t.Errorf("StyleFromStyles(nil) = %#v", got)
	}

	// Meta data with a variety of value types exercises the repr and hash
	// canonicalisation code.
	meta := map[string]any{
		"nil":        nil,
		"flag":       true,
		"count":      3,
		"i8":         int8(4),
		"i16":        int16(5),
		"i32":        int32(6),
		"i64":        int64(7),
		"u":          uint(8),
		"u64":        uint64(9),
		"ratio":      1.5,
		"f32":        float32(2.5),
		"list":       []any{"a", 1, true, nil},
		"nested":     map[string]any{"b": 2, "a": "x"},
		"k'quote":    "v1",
		"k\"quote":   "v2",
		"k'\"both":   "v3",
		"numeric":    []any{1, 2},
		"empty_list": []any{},
	}
	metaStyle := StyleFromMeta(meta)
	definition := metaStyle.String()
	if definition == "" {
		t.Errorf("meta style definition is empty")
	}
	// Simple string meta data round-trips through the parser.
	simpleMeta := StyleFromMeta(map[string]any{"@click": "handler"})
	if parsedMeta, err := ParseStyle(simpleMeta.String()); err != nil {
		t.Errorf("ParseStyle(meta definition) error: %v (%q)", err, simpleMeta.String())
	} else if parsedMeta.Meta["@click"] != "handler" {
		t.Errorf("parsed meta = %#v", parsedMeta.Meta)
	}
	if tag := metaStyle.MarkupTag(); !strings.Contains(tag, "quote=") {
		t.Errorf("meta style markup tag = %q", tag)
	}
	// Hash and Equal must agree for identical meta maps.
	sameMeta := StyleFromMeta(map[string]any{
		"nil": nil, "flag": true, "count": 3, "i8": int8(4), "i16": int16(5),
		"i32": int32(6), "i64": int64(7), "u": uint(8), "u64": uint64(9),
		"ratio": 1.5, "f32": float32(2.5), "list": []any{"a", 1, true, nil},
		"nested": map[string]any{"b": 2, "a": "x"}, "k'quote": "v1",
		"k\"quote": "v2", "k'\"both": "v3", "numeric": []any{1, 2}, "empty_list": []any{},
	})
	if !metaStyle.Equal(sameMeta) {
		t.Errorf("meta styles should be equal")
	}
	if metaStyle.Hash() != sameMeta.Hash() {
		t.Errorf("equal meta styles have different hashes")
	}
	if metaStyle.Equal(StyleFromMeta(map[string]any{"flag": false})) {
		t.Errorf("different meta styles should not be equal")
	}
	if metaStyle.Equal(StyleFromMeta(map[string]any{"flag": true})) {
		t.Errorf("meta styles with different key counts should not be equal")
	}
	if NullStyle.Equal(metaStyle) {
		t.Errorf("null style should not equal meta style")
	}
	// Meta equality compares function pointers (handler meta).
	handler := func() {}
	handlerStyle := StyleFromMeta(map[string]any{"@click": handler})
	if !handlerStyle.Equal(StyleFromMeta(map[string]any{"@click": handler})) {
		t.Errorf("handler meta styles should be equal")
	}
	if handlerStyle.Equal(StyleFromMeta(map[string]any{"@click": func() {}})) {
		t.Errorf("different handlers should not be equal")
	}
	if handlerStyle.Equal(StyleFromMeta(map[string]any{"@click": "handler"})) {
		t.Errorf("handler and string meta should not be equal")
	}
	if handlerStyle.Hash() == 0 {
		t.Errorf("handler meta hash should be non-zero")
	}

	// Links containing quotes use the alternate quoting form.
	single := "https://example.com/it's"
	double := `https://example.com/it"s`
	both := `https://example.com/it's"both`
	for _, link := range []string{single, double, both} {
		linkStyle := Style{Link: &link}
		_ = linkStyle.String()
		_ = linkStyle.MarkupTag()
	}
	if got := (Style{Link: &single}).String(); !strings.Contains(got, `link="`) {
		t.Errorf("single-quote link definition = %q", got)
	}
	if got := (Style{Link: &double}).String(); !strings.Contains(got, `link='`) {
		t.Errorf("double-quote link definition = %q", got)
	}
	if got := (Style{Link: &both}).String(); strings.Contains(got, "link=") {
		t.Errorf("both-quote link should be omitted, got %q", got)
	}

	// AddOptional handles nil and non-nil styles.
	if got := parsed.AddOptional(nil); !got.Equal(parsed) {
		t.Errorf("AddOptional(nil) = %v", got)
	}
	if got := NullStyle.AddOptional(&parsed); !got.Equal(parsed) {
		t.Errorf("AddOptional(style) = %v", got)
	}

	// Meta data merging in Add: both present, base only, other only.
	a := StyleFromMeta(map[string]any{"a": 1})
	b := StyleFromMeta(map[string]any{"b": 2})
	merged := a.Add(b)
	if merged.Meta["a"] != 1 || merged.Meta["b"] != 2 {
		t.Errorf("merged meta = %#v", merged.Meta)
	}
	if got := a.Add(NullStyle); got.Meta["a"] != 1 {
		t.Errorf("base-only meta = %#v", got.Meta)
	}
	if got := NullStyle.Add(b); got.Meta["b"] != 2 {
		t.Errorf("other-only meta = %#v", got.Meta)
	}

	// Background blending in Add.
	bg := NewStyle(WithStyleBackground(txcolor.NewColor(0, 0, 0)))
	overlay := NewStyle(WithStyleBackground(txcolor.NewColorAlpha(255, 255, 255, 0.5)))
	blended := bg.Add(overlay)
	if blended.Background == nil {
		t.Fatalf("blended background is nil")
	}
	if got := bg.Add(NewStyle(WithStyleBackground(txcolor.NewColorAlpha(255, 255, 255, 0)))); got.Background == nil || *got.Background != *bg.Background {
		t.Errorf("transparent other background should keep base, got %#v", got.Background)
	}
	if got := NullStyle.Add(overlay); got.Background == nil || *got.Background != *overlay.Background {
		t.Errorf("null base should take other background, got %#v", got.Background)
	}
	baseForeground := NewStyle(WithStyleForeground(txcolor.NewColor(1, 2, 3)))
	if got := baseForeground.Add(NewStyle(WithStyleForeground(txcolor.NewColorAlpha(255, 0, 0, 0)))); got.Foreground == nil || *got.Foreground != *baseForeground.Foreground {
		t.Errorf("transparent other foreground should keep base, got %#v", got.Foreground)
	}
	if got := overlay.Add(NewStyle(WithStyleForeground(txcolor.NewColorAlpha(255, 0, 0, 0)))); got.Foreground != nil {
		t.Errorf("transparent other foreground over nil base = %#v", got.Foreground)
	}
	if got := overlay.Add(NullStyle); got.Foreground != nil {
		t.Errorf("null other foreground should be nil, got %#v", got.Foreground)
	}

	// Rich style conversions: default and standard ANSI colors.
	defaultRich := richcolor.DefaultColor()
	fromDefault := StyleFromRichStyle(richstyle.Style{Color: &defaultRich})
	if !fromDefault.Foreground.ANSI.Set || fromDefault.Foreground.ANSI.Index != -1 {
		t.Errorf("from default color = %#v", fromDefault.Foreground)
	}
	if got := fromDefault.RichStyle(); got.Color == nil || got.Color.Type != richcolor.ColorTypeDefault {
		t.Errorf("default rich style = %#v", got.Color)
	}
	ansiRed := richcolor.ColorFromAnsi(1)
	fromStandard := StyleFromRichStyle(richstyle.Style{Color: &ansiRed})
	if !fromStandard.Foreground.ANSI.Set || fromStandard.Foreground.ANSI.Index != 1 {
		t.Errorf("from standard color = %#v", fromStandard.Foreground)
	}
	eightBit := richcolor.ColorFromAnsi(200)
	fromEightBit := StyleFromRichStyle(richstyle.Style{Color: &eightBit})
	if fromEightBit.Foreground == nil {
		t.Errorf("from eight-bit color is nil")
	}
	windowsColor := richcolor.Color{Name: "color(1)", Type: richcolor.ColorTypeWindows, Number: 1, HasTriplet: true, Triplet: richcolor.ColorTriplet{Red: 1, Green: 2, Blue: 3}}
	fromWindows := StyleFromRichStyle(richstyle.Style{Color: &windowsColor})
	if fromWindows.Foreground == nil || !fromWindows.Foreground.ANSI.Set {
		t.Errorf("from windows color = %#v", fromWindows.Foreground)
	}
	// Transparent foreground.
	if !NullStyle.HasTransparentForeground() {
		t.Errorf("null style should have transparent foreground")
	}
	transparent := NewStyle(WithStyleForeground(txcolor.NewColorAlpha(255, 0, 0, 0)))
	if !transparent.HasTransparentForeground() {
		t.Errorf("transparent foreground should be transparent")
	}
	if parsed.HasTransparentForeground() {
		t.Errorf("opaque foreground should not be transparent")
	}
	// MetaMap returns a copy.
	metaCopy := metaStyle.MetaMap()
	metaCopy["new"] = true
	if _, ok := metaStyle.Meta["new"]; ok {
		t.Errorf("MetaMap should return a copy")
	}
	if got := NullStyle.MetaMap(); len(got) != 0 {
		t.Errorf("NullStyle.MetaMap = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Highlighting lexers
// ---------------------------------------------------------------------------

func TestRenderCoreHighlightLanguages(t *testing.T) {
	snippets := []struct {
		language  string
		code      string
		wantSpans bool
	}{
		{"go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hi\", 42)\n}\n", true},
		{"javascript", "const x = 42; // comment\nfunction f(a) { return `t` + a; }\n", true},
		{"typescript", "interface A { x: number }\nconst a: A = { x: 1 };\n", true},
		{"css", "body { color: #ff0000; margin: 10px; } /* c */\n", true},
		{"scss", "$c: #fff; .a { color: $c; &:hover { color: red; } }\n", true},
		{"html", "<!DOCTYPE html>\n<html><body><p class=\"x\">Hi</p></body></html>\n", true},
		{"xml", "<?xml version=\"1.0\"?><root attr=\"1\">text</root>\n", true},
		{"bash", "#!/bin/bash\nfor f in *.txt; do echo \"$f\"; done\n", true},
		{"ruby", "def hello(name)\n  puts \"Hi #{name}\"\nend\n", true},
		{"sql", "SELECT id, name FROM users WHERE id = 1; -- comment\n", true},
		{"c", "#include <stdio.h>\nint main(void) { return 0; }\n", true},
		{"cpp", "#include <vector>\nclass A { public: int x = 1; };\n", true},
		{"java", "public class Main { public static void main(String[] args) { System.out.println(\"hi\"); } }\n", true},
		{"rust", "fn main() { let x: i32 = 5; println!(\"{}\", x); }\n", true},
		{"markdown", "# Title\n\nSome **bold** and *em* text with `code`.\n\n- item\n", true},
		{"yaml", "key: value\nlist:\n  - 1\n", true},
		{"toml", "title = \"x\"\n[section]\nkey = 1\n", true},
		{"json", "{\"a\": [1, 2, true, null], \"b\": \"x\"}\n", true},
		{"python", "def f(x):\n    return x + 1\n", true},
		{"text", "hello world\n", false},
		{"unknown-language", "hello world\n", false},
	}
	for _, snippet := range snippets {
		t.Run(snippet.language, func(t *testing.T) {
			content := Highlight(snippet.code, WithHighlightLanguage(snippet.language))
			wantPlain := strings.Join(txselection.SelectionSplitLines(snippet.code), "\n")
			if got := content.Plain(); got != wantPlain {
				t.Errorf("Highlight(%s).Plain() = %q, want %q", snippet.language, got, wantPlain)
			}
			spans := content.Spans()
			if snippet.wantSpans && len(spans) == 0 {
				t.Errorf("Highlight(%s) produced no spans", snippet.language)
			}
			for _, span := range spans {
				style, ok := span.Style.(string)
				if !ok {
					t.Errorf("Highlight(%s) span style type = %T", snippet.language, span.Style)
					continue
				}
				if style == "" {
					t.Errorf("Highlight(%s) produced an empty span style", snippet.language)
				}
			}
		})
	}

	// Path-based guessing and options.
	guessed := Highlight("package main\nfunc main() {}\n", WithHighlightPath("main.go"))
	if got := guessed.Plain(); !strings.Contains(got, "package main") {
		t.Errorf("Highlight with path = %q", got)
	}
	// Tab expansion / tabsize option is accepted.
	_ = Highlight("a\tb", WithHighlightLanguage("text"), WithHighlightTabSize(4))
	// nil theme falls back to the default theme.
	_ = Highlight("x = 1", WithHighlightLanguage("python"), WithHighlightTheme(nil))
	// Custom theme and token style lookup.
	custom := &HighlightTheme{Styles: map[TokenType]string{HighlightTokenKeyword: "bold red"}}
	if style, ok := custom.StyleFor(HighlightTokenKeywordNamespace); !ok || style != "bold red" {
		t.Errorf("StyleFor parent lookup = (%q, %v)", style, ok)
	}
	if _, ok := custom.StyleFor(HighlightTokenText); ok {
		t.Errorf("StyleFor unknown token should fail")
	}
	if _, ok := (*HighlightTheme)(nil).StyleFor(HighlightTokenText); ok {
		t.Errorf("nil theme StyleFor should fail")
	}
	if parent, ok := (TokenType("")).Parent(); ok || parent != "" {
		t.Errorf("root token Parent = (%q, %v)", parent, ok)
	}
	if parent, ok := (TokenType("Keyword")).Parent(); !ok || parent != "" {
		t.Errorf("Keyword Parent = (%q, %v)", parent, ok)
	}
	if got := Highlight("x", WithHighlightLanguage("python"), WithHighlightTheme(custom)).Spans(); len(got) == 0 {
		t.Errorf("custom theme produced no spans")
	}
	// GuessLanguage for various paths and code heuristics.
	guessTests := []struct {
		code string
		path string
		want string
	}{
		{"", "file.tcss", "scss"},
		{"", "file.unknown", "default"},
		{"#!/usr/bin/env python\nprint(1)", "", "python"},
		{"#!/usr/bin/env node\nconsole.log(1)", "", "javascript"},
		{"#!/usr/bin/env ruby\nputs 1", "", "ruby"},
		{"#!/usr/bin/env perl\nprint 1;", "", "default"},
		{"#!/bin/bash\necho hi", "", "bash"},
		{"#!/bin/zsh\necho hi", "", "bash"},
		{"{\"a\": 1}", "", "json"},
		{"<html><body></body></html>", "", "html"},
		{"<root/>", "", "xml"},
		{"package main\nfunc main() {}", "", "go"},
		{"def f():\n    pass", "", "python"},
		{"const x = () => 1;", "", "javascript"},
		{"plain words", "", "default"},
		{"", "", "default"},
	}
	for _, test := range guessTests {
		got := GuessLanguage(test.code, test.path)
		if got != test.want {
			t.Errorf("GuessLanguage(%q, %q) = %q, want %q", test.code, test.path, got, test.want)
		}
	}
}

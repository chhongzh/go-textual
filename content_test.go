package textual

// content_test.go tests content.go (a port of textual/content.py).
//
// It includes ports of the upstream tests in ref/textual/tests/test_content.py,
// table-driven unit tests for every public method, and an oracle test which
// compares Go results against the Python implementation under ref/textual/src.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func contentTestStyle(t *testing.T, definition string) Style {
	t.Helper()
	style, err := ParseStyle(definition)
	if err != nil {
		t.Fatalf("ParseStyle(%q): %v", definition, err)
	}
	return style
}

func contentTestStyleKey(style StyleOrString) string {
	switch value := style.(type) {
	case nil:
		return "nil"
	case string:
		return "s:" + value
	case Style:
		return "S:" + value.String()
	case *Style:
		if value == nil {
			return "nil"
		}
		return "S:" + value.String()
	}
	return fmt.Sprintf("%T:%v", style, style)
}

func contentTestSpansKey(spans []Span) []string {
	keys := make([]string, len(spans))
	for index, span := range spans {
		keys[index] = fmt.Sprintf("%d:%d:%s", span.Start, span.End, contentTestStyleKey(span.Style))
	}
	return keys
}

func contentTestKey(content *Content) string {
	return fmt.Sprintf("%s|%s|%d", content.Plain(), strings.Join(contentTestSpansKey(content.Spans()), ","), content.CellLength())
}

// ---------------------------------------------------------------------------
// Ports of upstream tests (ref/textual/tests/test_content.py)
// ---------------------------------------------------------------------------

func TestContentBlank(t *testing.T) {
	blank := NewContent("")
	if blank.String() != "" {
		t.Errorf("str = %q", blank.String())
	}
	if blank.Plain() != "" {
		t.Errorf("plain = %q", blank.Plain())
	}
	if blank.Bool() {
		t.Error("blank content should be falsy")
	}
	if blank.Markup() != "" {
		t.Errorf("markup = %q", blank.Markup())
	}
	if blank.Len() != 0 {
		t.Errorf("len = %d", blank.Len())
	}
	if len(blank.Spans()) != 0 {
		t.Errorf("spans = %v", blank.Spans())
	}
}

func TestContentSimple(t *testing.T) {
	simple := NewContent("foo")
	if simple.String() != "foo" || simple.Plain() != "foo" {
		t.Errorf("unexpected plain %q", simple.Plain())
	}
	if !simple.Bool() {
		t.Error("non-empty content should be truthy")
	}
	if simple.Markup() != "foo" {
		t.Errorf("markup = %q", simple.Markup())
	}
	if simple.Len() != 3 {
		t.Errorf("len = %d", simple.Len())
	}
	if len(simple.Spans()) != 0 {
		t.Errorf("spans = %v", simple.Spans())
	}
}

func TestContentConstructor(t *testing.T) {
	content := NewContent("Hello, World")
	if !content.Bool() || content.Len() != 12 || content.CellLength() != 12 || content.Plain() != "Hello, World" {
		t.Errorf("unexpected content %q len=%d cell=%d", content.Plain(), content.Len(), content.CellLength())
	}
	if content.Repr() == "" {
		t.Error("Repr is empty")
	}
}

func TestContentBool(t *testing.T) {
	if !NewContent("foo").Bool() {
		t.Error("Content(\"foo\") should be true")
	}
	if NewContent("").Bool() {
		t.Error("Content(\"\") should be false")
	}
}

func TestContentFromRichText(t *testing.T) {
	text, err := richcore.TextFromMarkup("[red]Hello[/red] [blue]World[/blue]")
	if err != nil {
		t.Fatalf("TextFromMarkup: %v", err)
	}
	content, err := ContentFromRichText(text)
	if err != nil {
		t.Fatalf("ContentFromRichText: %v", err)
	}
	if content.Len() != 11 || content.Plain() != "Hello World" {
		t.Fatalf("plain=%q len=%d", content.Plain(), content.Len())
	}
	expected := []Span{
		{Start: 0, End: 5, Style: Style{Foreground: &txcolor.Color{R: 0, G: 0, B: 0, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: 1}}}},
		{Start: 6, End: 11, Style: Style{Foreground: &txcolor.Color{R: 0, G: 0, B: 0, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: 4}}}},
	}
	if !contentSpansEqual(content.Spans(), expected) {
		t.Errorf("spans = %s", strings.Join(contentTestSpansKey(content.Spans()), " "))
	}
}

func TestContentStyled(t *testing.T) {
	text := ContentStyled("Hello", "red")
	if text.Plain() != "Hello" || text.Len() != 5 || text.CellLength() != 5 {
		t.Errorf("unexpected %q", text.Plain())
	}
	if !reflect.DeepEqual(text.Spans(), []Span{{Start: 0, End: 5, Style: "red"}}) {
		t.Errorf("spans = %v", text.Spans())
	}
	if ContentStyled("", "red") != EmptyContent() {
		t.Error("styled empty should return EMPTY_CONTENT")
	}
	if len(ContentStyled("Hello", "").Spans()) != 0 {
		t.Error("empty style should not create a span")
	}
}

func TestContentGetItem(t *testing.T) {
	content := NewContent("Hello, world").Stylize("blue", 0, 5)
	first := content.At(0)
	if first.Plain() != "H" || !reflect.DeepEqual(first.Spans(), []Span{{Start: 0, End: 1, Style: "blue"}}) {
		t.Errorf("content[0] = %q %v", first.Plain(), first.Spans())
	}
	last := content.At(-1)
	if last.Plain() != "d" || len(last.Spans()) != 0 {
		t.Errorf("content[-1] = %q %v", last.Plain(), last.Spans())
	}
	prefix := content.Slice(0, 2)
	if prefix.Plain() != "He" || !reflect.DeepEqual(prefix.Spans(), []Span{{Start: 0, End: 2, Style: "blue"}}) {
		t.Errorf("content[:2] = %q %v", prefix.Plain(), prefix.Spans())
	}
	if content.Slice(0, 100) != content {
		t.Error("full slice should return self")
	}
	if got := content.Slice(7, 12).Plain(); got != "world" {
		t.Errorf("content[7:12] = %q", got)
	}
	if got := content.Slice(-5, -1).Plain(); got != "worl" {
		t.Errorf("content[-5:-1] = %q", got)
	}
	if got := content.Slice(5, 3).Plain(); got != "" {
		t.Errorf("empty slice = %q", got)
	}
}

func TestContentCellLength(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"", 0},
		{"foo", 3},
		{"💩", 2},
		{"💩a", 3},
		{"a\u0301", 1}, // combining acute accent
		{"你好", 4},
	}
	for _, testCase := range cases {
		if got := NewContent(testCase.text).CellLength(); got != testCase.want {
			t.Errorf("CellLength(%q) = %d, want %d", testCase.text, got, testCase.want)
		}
	}
}

func TestContentStylize(t *testing.T) {
	foo := NewContent("foo bar")
	if len(foo.Spans()) != 0 {
		t.Fatalf("spans = %v", foo.Spans())
	}
	redFoo := foo.Stylize("red")
	if len(foo.Spans()) != 0 {
		t.Error("stylize must not modify the original")
	}
	if !reflect.DeepEqual(redFoo.Spans(), []Span{{Start: 0, End: 7, Style: "red"}}) {
		t.Errorf("spans = %v", redFoo.Spans())
	}
	redFoo = redFoo.Stylize("blue", 4, 7)
	expected := []Span{{0, 7, "red"}, {4, 7, "blue"}}
	if !contentSpansEqual(redFoo.Spans(), expected) {
		t.Errorf("spans = %v", redFoo.Spans())
	}
	// Empty style is a no-op.
	if foo.Stylize("") != foo {
		t.Error("stylize with empty style should return self")
	}
	// Out of range offsets are a no-op.
	if foo.Stylize("red", 10) != foo || foo.Stylize("red", 0, 0) != foo {
		t.Error("out of range stylize should return self")
	}
	// Negative offsets.
	if got := foo.Stylize("red", -2).Spans(); !reflect.DeepEqual(got, []Span{{Start: 5, End: 7, Style: "red"}}) {
		t.Errorf("stylize(-2) spans = %v", got)
	}
	if got := foo.Stylize("red", 1, 100).Spans(); !reflect.DeepEqual(got, []Span{{Start: 1, End: 7, Style: "red"}}) {
		t.Errorf("stylize(1, 100) spans = %v", got)
	}
}

func TestContentStylizeBefore(t *testing.T) {
	foo := NewContent("foo bar")
	redFoo := foo.Stylize("red")
	redFoo = redFoo.StylizeBefore("blue", 4, 7)
	expected := []Span{{4, 7, "blue"}, {0, 7, "red"}}
	if !contentSpansEqual(redFoo.Spans(), expected) {
		t.Errorf("spans = %v", redFoo.Spans())
	}
}

func TestContentEq(t *testing.T) {
	if !NewContent("foo").Equal(NewContent("foo")) {
		t.Error("equal Content")
	}
	if !NewContent("foo").Equal("foo") {
		t.Error("equal string")
	}
	if NewContent("foo").Equal(NewContent("bar")) || NewContent("foo").Equal("bar") {
		t.Error("unequal")
	}
	if NewContent("foo").Equal(42) {
		t.Error("unsupported type should not be equal")
	}
}

func TestContentAdd(t *testing.T) {
	if !NewContent("").Add(NewContent("")).Equal("") {
		t.Error("empty + empty")
	}
	if !NewContent("foo").Add(NewContent("")).Equal("foo") {
		t.Error("foo + empty")
	}
	if !NewContent("foo").Add("").Equal("foo") {
		t.Error("foo + empty str")
	}
	content := ContentStyled("foo", "red").Add(" ").Add(ContentStyled("bar", "blue"))
	if content.String() != "foo bar" {
		t.Errorf("str = %q", content.String())
	}
	if !contentSpansEqual(content.Spans(), []Span{{0, 3, "red"}, {4, 7, "blue"}}) {
		t.Errorf("spans = %v", content.Spans())
	}
	if content.CellLength() != 7 {
		t.Errorf("cell_length = %d", content.CellLength())
	}
}

func TestContentRAdd(t *testing.T) {
	if !NewContent("bar").RAdd("foo").Equal(NewContent("foobar")) {
		t.Error("foo + bar")
	}
	content := ContentStyled("bar", "blue").RAdd("foo ")
	if content.String() != "foo bar" {
		t.Errorf("str = %q", content.String())
	}
	if !contentSpansEqual(content.Spans(), []Span{{4, 7, "blue"}}) {
		t.Errorf("spans = %v", content.Spans())
	}
}

func TestContentFromMarkup(t *testing.T) {
	content, err := ContentFromMarkup("[red]Hello[/red] [blue]World[/blue]")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	if content.Len() != 11 || content.Plain() != "Hello World" {
		t.Fatalf("plain=%q len=%d", content.Plain(), content.Len())
	}
	expected := []Span{{0, 5, "red"}, {6, 11, "blue"}}
	if !contentSpansEqual(content.Spans(), expected) {
		t.Errorf("spans = %v", content.Spans())
	}
	// Passing Content returns it unmodified.
	same, err := ContentFromMarkup(content)
	if err != nil || same != content {
		t.Errorf("from_markup(Content) should return the same content (err=%v)", err)
	}
	if _, callErr := ContentFromMarkup(content, map[string]any{"x": 1}); callErr == nil {
		t.Error("expected error for variables with Content")
	}
	// Template variables.
	withVars, err := ContentFromMarkup("Hello, [b]$name[/b]!", map[string]any{"name": "Will"})
	if err != nil {
		t.Fatalf("from_markup with variables: %v", err)
	}
	if withVars.Plain() != "Hello, Will!" {
		t.Errorf("plain = %q", withVars.Plain())
	}
}

func TestContentMarkup(t *testing.T) {
	content, err := ContentFromMarkup("[red]Hello[/red] [blue]World[/blue]")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	if content.Plain() != "Hello World" {
		t.Errorf("plain = %q", content.Plain())
	}
	if got := content.Markup(); got != "[red]Hello[/red] [blue]World[/blue]" {
		t.Errorf("markup = %q", got)
	}
	// Markup escapes square brackets.
	if got := NewContent("[red]literal").Markup(); got != `\[red]literal` {
		t.Errorf("escaped markup = %q", got)
	}
}

func TestContentJoin(t *testing.T) {
	if !NewContent("").Join(nil).Equal("") {
		t.Error("empty join empty")
	}
	if !NewContent(".").Join(nil).Equal("") {
		t.Error("dot join empty")
	}
	if !NewContent("").Join([]any{"foo"}).Equal("foo") {
		t.Error("empty join foo")
	}
	if !NewContent(".").Join([]any{"foo"}).Equal("foo") {
		t.Error("dot join foo")
	}
	pieces := []any{ContentStyled("foo", "red"), "bar", ContentStyled("baz", "blue")}
	content := NewContent(".").Join(pieces)
	if content.Plain() != "foo.bar.baz" {
		t.Errorf("plain = %q", content.Plain())
	}
	if !contentSpansEqual(content.Spans(), []Span{{0, 3, "red"}, {8, 11, "blue"}}) {
		t.Errorf("spans = %v", content.Spans())
	}
}

func TestContentSort(t *testing.T) {
	contents := []*Content{NewContent("foo"), NewContent("bar"), NewContent("baz")}
	for i := 0; i < len(contents); i++ {
		for j := i + 1; j < len(contents); j++ {
			if contents[i].Less(contents[j]) && contents[j].Less(contents[i]) {
				t.Fatal("inconsistent ordering")
			}
		}
	}
	if !NewContent("bar").Less(NewContent("baz")) || !NewContent("baz").Less(NewContent("foo")) {
		t.Error("unexpected ordering")
	}
	if NewContent("foo").Compare("bar") <= 0 || NewContent("bar").Compare("bar") != 0 {
		t.Error("Compare")
	}
}

func TestContentTruncate(t *testing.T) {
	content, err := ContentFromMarkup("[red]Hello World[/red]")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	cases := []struct {
		maxWidth int
		ellipsis bool
		pad      bool
		want     string
	}{
		{0, false, false, ""},
		{0, true, false, ""},
		{1, true, false, "[red]…[/red]"},
		{3, false, false, "[red]Hel[/red]"},
		{11, false, false, "[red]Hello World[/red]"},
		{5, true, false, "[red]Hell…[/red]"},
		{15, false, false, "[red]Hello World[/red]"},
		{15, false, true, "[red]Hello World[/red]    "},
	}
	for _, testCase := range cases {
		opts := []TruncateOption{}
		if testCase.ellipsis {
			opts = append(opts, WithTruncateEllipsis(true))
		}
		if testCase.pad {
			opts = append(opts, WithTruncatePad(true))
		}
		if got := content.Truncate(testCase.maxWidth, opts...).Markup(); got != testCase.want {
			t.Errorf("truncate(%d, ellipsis=%v, pad=%v) = %q, want %q", testCase.maxWidth, testCase.ellipsis, testCase.pad, got, testCase.want)
		}
	}
	if content.Truncate(11) != content {
		t.Error("truncate to same width should return self")
	}
}

func TestContentAssemble(t *testing.T) {
	inner, err := ContentFromMarkup("pieces of [red]text[/red] or [blue]content[/blue] into ")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	content := ContentAssemble([]any{
		"Assemble: ",
		inner,
		ContentTuple{Text: "a single Content instance", Style: "underline"},
	})
	if content.Plain() != "Assemble: pieces of text or content into a single Content instance" {
		t.Errorf("plain = %q", content.Plain())
	}
	expected := []Span{{20, 24, "red"}, {28, 35, "blue"}, {41, 66, "underline"}}
	if !contentSpansEqual(content.Spans(), expected) {
		t.Errorf("spans = %v", content.Spans())
	}
	// End option.
	withEnd := ContentAssemble([]any{"a", "b"}, WithAssembleEnd("!"))
	if withEnd.Plain() != "ab!" {
		t.Errorf("plain = %q", withEnd.Plain())
	}
}

func TestContentEscape(t *testing.T) {
	cases := []struct{ markup, plain string }{
		{`\[`, "["},
		{`\[foo`, "[foo"},
		{`\[foo]`, "[foo]"},
		{`\[/foo`, "[/foo"},
		{`\[/foo]`, "[/foo]"},
		{`\[]`, "[]"},
		{`\[0]`, "[0]"},
	}
	for _, testCase := range cases {
		content, err := ContentFromMarkup(testCase.markup)
		if err != nil {
			t.Fatalf("ContentFromMarkup(%q): %v", testCase.markup, err)
		}
		if content.Plain() != testCase.plain {
			t.Errorf("from_markup(%q).plain = %q, want %q", testCase.markup, content.Plain(), testCase.plain)
		}
		if len(content.Spans()) != 0 {
			t.Errorf("from_markup(%q).spans = %v", testCase.markup, content.Spans())
		}
	}
}

func TestContentStripControlCodes(t *testing.T) {
	if got := NewContent("foo\r\nbar").Plain(); got != "foo\nbar" {
		t.Errorf("plain = %q", got)
	}
	content, err := ContentFromMarkup("foo\r\nbar")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	if content.Plain() != "foo\nbar" {
		t.Errorf("markup plain = %q", content.Plain())
	}
	if got := NewContent("a\ab\bc\vd\fe\rf", WithContentStripControlCodes(false)).Plain(); got != "a\ab\bc\vd\fe\rf" {
		t.Errorf("strip_control_codes=False should preserve codes, got %q", got)
	}
	if got := NewContent("a\ab\bc\vd\fe\rf").Plain(); got != "abcdef" {
		t.Errorf("stripped = %q", got)
	}
}

func TestContentFromText(t *testing.T) {
	content1, err := ContentFromText("[bold]Hello World")
	if err != nil {
		t.Fatalf("ContentFromText: %v", err)
	}
	if content1.Plain() != "Hello World" || !contentSpansEqual(content1.Spans(), []Span{{0, 11, "bold"}}) {
		t.Errorf("from_text markup = %q %v", content1.Plain(), content1.Spans())
	}
	content2, err := ContentFromText(content1)
	if err != nil || content2 != content1 {
		t.Errorf("from_text(Content) should return same instance (err=%v)", err)
	}
	text, err := richcore.TextFromMarkup("[bold]Hello World")
	if err != nil {
		t.Fatalf("TextFromMarkup: %v", err)
	}
	content3, err := ContentFromText(text)
	if err != nil {
		t.Fatalf("ContentFromText(Text): %v", err)
	}
	if content3.Plain() != "Hello World" {
		t.Errorf("plain = %q", content3.Plain())
	}
	bold := true
	expected := []Span{{Start: 0, End: 11, Style: Style{Bold: &bold}}}
	if !contentSpansEqual(content3.Spans(), expected) {
		t.Errorf("spans = %s", strings.Join(contentTestSpansKey(content3.Spans()), " "))
	}
	content4, err := ContentFromText("[bold]Hello World", false)
	if err != nil {
		t.Fatalf("ContentFromText markup=false: %v", err)
	}
	if content4.Plain() != "[bold]Hello World" || len(content4.Spans()) != 0 {
		t.Errorf("markup disabled = %q %v", content4.Plain(), content4.Spans())
	}
	if _, err := ContentFromText(123); err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestContentFirstLine(t *testing.T) {
	content := NewContent("foo\nbar").Stylize("red")
	firstLine := content.FirstLine()
	if firstLine.Plain() != "foo" || !contentSpansEqual(firstLine.Spans(), []Span{{0, 3, "red"}}) {
		t.Errorf("first_line = %q %v", firstLine.Plain(), firstLine.Spans())
	}
	single := NewContent("foo")
	if single.FirstLine() != single {
		t.Error("single line first_line should return self")
	}
}

func TestContentSimplify(t *testing.T) {
	content, err := ContentFromMarkup("[bold]Foo[/][bold]Bar[/]")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	if !contentSpansEqual(content.Spans(), []Span{{0, 3, "bold"}, {3, 6, "bold"}}) {
		t.Fatalf("spans = %v", content.Spans())
	}
	content.Simplify()
	if !contentSpansEqual(content.Spans(), []Span{{0, 6, "bold"}}) {
		t.Errorf("simplified spans = %v", content.Spans())
	}
	// Distinct styles are not merged.
	other := NewContent("ab", WithContentSpans(Span{0, 1, "red"}, Span{1, 2, "blue"}))
	other.Simplify()
	if len(other.Spans()) != 2 {
		t.Errorf("spans = %v", other.Spans())
	}
}

func TestContentExpandTabs(t *testing.T) {
	cases := []struct {
		input    *Content
		tabWidth int
		plain    string
		spans    []Span
	}{
		{NewContent(""), 8, "", nil},
		{NewContent("H"), 8, "H", nil},
		{NewContent("Hello"), 8, "Hello", nil},
		{NewContent("\t"), 8, strings.Repeat(" ", 8), nil},
		{NewContent("A\t"), 8, "A" + strings.Repeat(" ", 7), nil},
		{NewContent("ABCD\t"), 8, "ABCD" + strings.Repeat(" ", 4), nil},
		{NewContent("ABCDEFG\t"), 8, "ABCDEFG ", nil},
		{NewContent("ABCDEFGH\t"), 8, "ABCDEFGH" + strings.Repeat(" ", 8), nil},
		{NewContent("Hel\tlo!"), 4, "Hel lo!", nil},
		{NewContent("\t\t"), 4, strings.Repeat(" ", 8), nil},
		{NewContent("FO\t\t"), 4, "FO      ", nil},
		{NewContent("FO\tOB\t"), 4, "FO  OB  ", nil},
		{NewContent("FOO", WithContentSpans(Span{0, 3, "red"})), 4, "FOO", []Span{{0, 3, "red"}}},
		{NewContent("FOO\tBAR", WithContentSpans(Span{0, 3, "red"})), 8, "FOO     BAR", []Span{{0, 3, "red"}}},
		{NewContent("FOO\tBAR", WithContentSpans(Span{0, 3, "red"}, Span{4, 8, "blue"})), 8, "FOO     BAR", []Span{{0, 3, "red"}, {8, 11, "blue"}}},
		{NewContent("foo\tbar\nbaz", WithContentSpans(Span{0, 11, "red"})), 8, "foo     bar\nbaz", []Span{{0, 15, "red"}}},
	}
	for index, testCase := range cases {
		output := testCase.input.ExpandTabs(testCase.tabWidth).Simplify()
		if output.Plain() != testCase.plain {
			t.Errorf("case %d: plain = %q, want %q", index, output.Plain(), testCase.plain)
		}
		if testCase.spans == nil {
			if len(output.Spans()) != 0 {
				t.Errorf("case %d: spans = %v, want none", index, output.Spans())
			}
		} else if !contentSpansEqual(output.Spans(), testCase.spans) {
			t.Errorf("case %d: spans = %v, want %v", index, output.Spans(), testCase.spans)
		}
	}
}

func TestContentAddSpans(t *testing.T) {
	content, err := ContentFromMarkup("[red]Hello[/red], World!")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	content = content.AddSpans([]Span{{0, 5, "green"}, {7, 9, "blue"}})
	expected := []Span{{0, 5, "red"}, {0, 5, "green"}, {7, 9, "blue"}}
	if !contentSpansEqual(content.Spans(), expected) {
		t.Errorf("spans = %v", content.Spans())
	}
	if content.AddSpans(nil) != content {
		t.Error("AddSpans(nil) should return self")
	}
}

func TestContentWrap(t *testing.T) {
	content, err := ContentFromMarkup("[green]Hello, [b]World, One two three[/b]")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	wrapped := content.Wrap(6)
	expected := []*Content{
		NewContent("Hello,", WithContentSpans(Span{0, 6, "green"})),
		NewContent("World,", WithContentSpans(Span{0, 6, "green"}, Span{0, 6, "b"})),
		NewContent("One", WithContentSpans(Span{0, 3, "green"}, Span{0, 3, "b"})),
		NewContent("two", WithContentSpans(Span{0, 3, "green"}, Span{0, 3, "b"})),
		NewContent("three", WithContentSpans(Span{0, 5, "green"}, Span{0, 5, "b"})),
	}
	if len(wrapped) != len(expected) {
		t.Fatalf("got %d lines, want %d", len(wrapped), len(expected))
	}
	for index := range expected {
		if !wrapped[index].IsSame(expected[index]) {
			t.Errorf("line %d: got %q %v, want %q %v", index, wrapped[index].Plain(), wrapped[index].Spans(), expected[index].Plain(), expected[index].Spans())
		}
	}
}

func TestContentFold(t *testing.T) {
	type foldCase struct {
		content *Content
		width   int
		lines   []string
	}
	wide := NewContent("📦000📦111📦222📦333📦444📦555📦666📦777📦888📦999")
	cases := []foldCase{
		{NewContent("111222333"), 3, []string{"111", "222", "333"}},
		{NewContent("1112223334"), 3, []string{"111", "222", "333", "4"}},
		{NewContent(""), 10, []string{""}},
		{NewContent("1"), 10, []string{"1"}},
		{NewContent("📦"), 10, []string{"📦"}},
		{NewContent("📦"), 1, []string{"📦"}},
		{NewContent("Hello"), 10, []string{"Hello"}},
		{NewContent("Hello"), 5, []string{"Hello"}},
		{NewContent("Hello"), 2, []string{"He", "ll", "o"}},
		{NewContent("💩💩💩"), 1, []string{"💩", "💩", "💩"}},
		{NewContent("💩💩💩"), 3, []string{"💩", "💩", "💩"}},
		{NewContent("💩💩💩"), 4, []string{"💩💩", "💩"}},
		{wide, 50, []string{wide.Plain()}},
		{wide, 49, []string{"📦000📦111📦222📦333📦444📦555📦666📦777📦888📦99", "9"}},
		{wide, 48, []string{"📦000📦111📦222📦333📦444📦555📦666📦777📦888📦9", "99"}},
		{wide, 47, []string{"📦000📦111📦222📦333📦444📦555📦666📦777📦888📦", "999"}},
		{wide, 46, []string{"📦000📦111📦222📦333📦444📦555📦666📦777📦888", "📦999"}},
		{wide, 45, []string{"📦000📦111📦222📦333📦444📦555📦666📦777📦888", "📦999"}},
		{wide, 44, []string{"📦000📦111📦222📦333📦444📦555📦666📦777📦88", "8📦999"}},
	}
	for index, testCase := range cases {
		result := testCase.content.Fold(testCase.width)
		got := make([]string, len(result))
		for i, line := range result {
			got[i] = line.Plain()
		}
		if !reflect.DeepEqual(got, testCase.lines) {
			t.Errorf("case %d: fold(%d) = %q, want %q", index, testCase.width, got, testCase.lines)
		}
	}
	// Spans are preserved by fold.
	content, err := ContentFromMarkup("H[b]ell[/]o")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	folded := content.Fold(2)
	expected := []*Content{
		NewContent("He", WithContentSpans(Span{1, 2, "b"})),
		NewContent("ll", WithContentSpans(Span{0, 2, "b"})),
		NewContent("o"),
	}
	if len(folded) != len(expected) {
		t.Fatalf("fold spans: got %d lines", len(folded))
	}
	for index := range expected {
		if !folded[index].IsSame(expected[index]) {
			t.Errorf("fold span line %d: %q %v", index, folded[index].Plain(), folded[index].Spans())
		}
	}
}

func TestContentBlankMethod(t *testing.T) {
	cases := []struct {
		width      int
		style      StyleOrString
		text       string
		spans      []Span
		cellLength int
	}{
		{5, nil, "     ", nil, 5},
		{0, nil, "", nil, 0},
		{5, "on red", "     ", []Span{{0, 5, "on red"}}, 5},
	}
	for _, testCase := range cases {
		blank := ContentBlank(testCase.width, testCase.style)
		if blank.Plain() != testCase.text {
			t.Errorf("blank(%d) plain = %q", testCase.width, blank.Plain())
		}
		if testCase.spans == nil {
			if len(blank.Spans()) != 0 {
				t.Errorf("blank(%d) spans = %v", testCase.width, blank.Spans())
			}
		} else if !contentSpansEqual(blank.Spans(), testCase.spans) {
			t.Errorf("blank(%d) spans = %v", testCase.width, blank.Spans())
		}
		if blank.CellLength() != testCase.cellLength {
			t.Errorf("blank(%d) cell length = %d", testCase.width, blank.CellLength())
		}
	}
	if ContentBlank(0) != EmptyContent() {
		t.Error("blank(0) should return EMPTY_CONTENT")
	}
}

// ---------------------------------------------------------------------------
// Additional unit tests
// ---------------------------------------------------------------------------

func TestContentSpanMethods(t *testing.T) {
	span := Span{Start: 2, End: 5, Style: "red"}
	if got := span.Extend(0); got != span {
		t.Errorf("Extend(0) = %v", got)
	}
	if got := span.Extend(3); got != (Span{Start: 2, End: 8, Style: "red"}) {
		t.Errorf("Extend(3) = %v", got)
	}
	if got := span.shift(-4); got != (Span{Start: 0, End: 1, Style: "red"}) {
		t.Errorf("shift(-4) = %v", got)
	}
	if got := span.shift(-1); got != (Span{Start: 1, End: 4, Style: "red"}) {
		t.Errorf("shift(-1) = %v", got)
	}
	if got := span.shift(3); got != (Span{Start: 5, End: 8, Style: "red"}) {
		t.Errorf("shift(3) = %v", got)
	}
}

func TestContentWithoutSpansAndIsRegular(t *testing.T) {
	content := NewContent("abc", WithContentSpans(Span{0, 2, "red"}, Span{2, 1, "blue"}))
	if content.isRegular() {
		t.Error("span with end <= start should be irregular")
	}
	without := content.WithoutSpans()
	if len(without.Spans()) != 0 || without.Plain() != "abc" {
		t.Errorf("without spans = %q %v", without.Plain(), without.Spans())
	}
	if without.WithoutSpans() != without {
		t.Error("WithoutSpans without spans should return self")
	}
	regular := NewContent("abc", WithContentSpans(Span{0, 2, "red"}))
	if !regular.isRegular() {
		t.Error("regular spans")
	}
}

func TestContentPadAndAlign(t *testing.T) {
	content := NewContent("abc")
	if got := content.PadLeft(2); got.Plain() != "  abc" || got.Len() != 5 {
		t.Errorf("PadLeft = %q", got.Plain())
	}
	if got := content.PadLeft(2, ".").Plain(); got != "..abc" {
		t.Errorf("PadLeft(.) = %q", got)
	}
	if got := content.PadRight(2).Plain(); got != "abc  " {
		t.Errorf("PadRight = %q", got)
	}
	if got := content.Pad(1, 2, "-").Plain(); got != "-abc--" {
		t.Errorf("Pad = %q", got)
	}
	if got := content.Pad(0, 0); got != content {
		t.Error("Pad(0,0) should return self")
	}
	if got := content.PadLeft(0); got != content {
		t.Error("PadLeft(0) should return self")
	}
	if got := content.PadRight(0); got != content {
		t.Error("PadRight(0) should return self")
	}
	// Spans shift when padding on the left.
	styled := NewContent("abc", WithContentSpans(Span{0, 2, "red"}))
	padded := styled.PadLeft(3)
	if !contentSpansEqual(padded.Spans(), []Span{{3, 5, "red"}}) {
		t.Errorf("PadLeft spans = %v", padded.Spans())
	}
	if got := styled.Pad(2, 0); !contentSpansEqual(got.Spans(), []Span{{2, 4, "red"}}) {
		t.Errorf("Pad spans = %v", got.Spans())
	}
	// ExtendRight extends spans at the end.
	extended := styled.ExtendRight(2, ".")
	if extended.Plain() != "abc.." {
		t.Errorf("ExtendRight plain = %q", extended.Plain())
	}
	if !contentSpansEqual(extended.Spans(), []Span{{0, 2, "red"}}) {
		t.Errorf("ExtendRight spans = %v", extended.Spans())
	}
	if got := NewContent("abc", WithContentSpans(Span{0, 3, "red"})).ExtendRight(2); !contentSpansEqual(got.Spans(), []Span{{0, 5, "red"}}) {
		t.Errorf("ExtendRight ending span = %v", got.Spans())
	}
	if got := NewContent("abc", WithContentSpans(Span{0, 2, "red"})).ExtendRight(2); !contentSpansEqual(got.Spans(), []Span{{0, 2, "red"}}) {
		t.Errorf("ExtendRight non-ending span = %v", got.Spans())
	}
	// Center and Right.
	// As in Python, right = width - left (so the padded line may exceed width).
	if got := NewContent("ab").Center(5).Plain(); got != " ab    " {
		t.Errorf("Center = %q", got)
	}
	if got := NewContent("abcde").Center(3).Plain(); got != "abc   " {
		t.Errorf("Center truncate = %q", got)
	}
	if got := NewContent("ab").Right(5).Plain(); got != "   ab" {
		t.Errorf("Right = %q", got)
	}
	if got := NewContent("abcde").Right(3, true).Plain(); got != "ab…" {
		t.Errorf("Right ellipsis = %q", got)
	}
}

func TestContentPadAssertions(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic for multi-character pad")
		}
	}()
	NewContent("abc").PadLeft(1, "ab")
}

func TestContentRightCropAndRStrip(t *testing.T) {
	styled := NewContent("abcdef", WithContentSpans(Span{0, 6, "red"}))
	cropped := styled.RightCrop(2)
	if cropped.Plain() != "abcd" || !contentSpansEqual(cropped.Spans(), []Span{{0, 4, "red"}}) {
		t.Errorf("RightCrop = %q %v", cropped.Plain(), cropped.Spans())
	}
	if got := styled.RightCrop(0); got.Plain() != "" {
		t.Errorf("RightCrop(0) plain = %q (Python: ''[:-0] is '')", got.Plain())
	}
	if got := NewContent("  hello  ").RStrip().Plain(); got != "  hello" {
		t.Errorf("RStrip = %q", got)
	}
	if got := NewContent("xxhelloxx").RStrip("x").Plain(); got != "xxhello" {
		t.Errorf("RStrip(x) = %q", got)
	}
	if got := NewContent("abc").RStrip("").Plain(); got != "abc" {
		t.Errorf("RStrip('') = %q", got)
	}
	if got := NewContent("abc   ").RStripEnd(4).Plain(); got != "abc " {
		t.Errorf("RStripEnd = %q", got)
	}
	if got := NewContent("abc   ").RStripEnd(10).Plain(); got != "abc   " {
		t.Errorf("RStripEnd no-op = %q", got)
	}
	if got := NewContent("abcdef").RStripEnd(3).Plain(); got != "abcdef" {
		t.Errorf("RStripEnd no whitespace = %q", got)
	}
}

func TestContentExtendStyle(t *testing.T) {
	styled := NewContent("abc", WithContentSpans(Span{0, 3, "red"}))
	extended := styled.ExtendStyle(2)
	if extended.Plain() != "abc  " || !contentSpansEqual(extended.Spans(), []Span{{0, 5, "red"}}) {
		t.Errorf("ExtendStyle = %q %v", extended.Plain(), extended.Spans())
	}
	if styled.ExtendStyle(0) != styled || styled.ExtendStyle(-1) != styled {
		t.Error("ExtendStyle(<=0) should return self")
	}
	plain := NewContent("abc")
	plainExtended := plain.ExtendStyle(2)
	if plainExtended.Plain() != "abc  " || len(plainExtended.Spans()) != 0 {
		t.Errorf("plain ExtendStyle = %q %v", plainExtended.Plain(), plainExtended.Spans())
	}
}

func TestContentDivideAndSplit(t *testing.T) {
	content := NewContent("Hello, world!", WithContentSpans(Span{0, 5, "red"}, Span{7, 12, "blue"}))
	divided := content.Divide([]int{6})
	if len(divided) != 2 {
		t.Fatalf("divide produced %d parts", len(divided))
	}
	if divided[0].Plain() != "Hello," || divided[1].Plain() != " world!" {
		t.Errorf("divide parts = %q %q", divided[0].Plain(), divided[1].Plain())
	}
	if !contentSpansEqual(divided[0].Spans(), []Span{{0, 5, "red"}}) {
		t.Errorf("part 0 spans = %v", divided[0].Spans())
	}
	if !contentSpansEqual(divided[1].Spans(), []Span{{1, 6, "blue"}}) {
		t.Errorf("part 1 spans = %v", divided[1].Spans())
	}
	if parts := content.Divide(nil); len(parts) != 1 || parts[0] != content {
		t.Error("Divide(nil) should return [self]")
	}
	// Unsorted offsets are sorted first.
	parts := NewContent("abcdef").Divide([]int{4, 2})
	if len(parts) != 3 || parts[0].Plain() != "ab" || parts[1].Plain() != "cd" || parts[2].Plain() != "ef" {
		t.Errorf("sorted divide = %v", parts)
	}

	lines := NewContent("a\nb\nc").Split("\n")
	if len(lines) != 3 || lines[0].Plain() != "a" || lines[2].Plain() != "c" {
		t.Errorf("split = %v", lines)
	}
	lines = NewContent("a\nb\n").Split("\n")
	if len(lines) != 2 {
		t.Errorf("split trailing separator = %d lines", len(lines))
	}
	lines = NewContent("a\nb\n").Split("\n", WithSplitAllowBlank(true))
	if len(lines) != 3 || lines[2].Plain() != "" {
		t.Errorf("split allow_blank = %d lines", len(lines))
	}
	lines = NewContent("a\nb\n").Split("\n", WithSplitIncludeSeparator(true))
	if len(lines) != 2 || lines[0].Plain() != "a\n" || lines[1].Plain() != "b\n" {
		t.Errorf("split include_separator = %v", lines)
	}
	// No separator found returns self.
	single := NewContent("abc")
	if got := single.Split("\n"); len(got) != 1 || got[0] != single {
		t.Error("split without separator should return [self]")
	}
	// Cache hits return a copy of the cached slice, so mutating the returned
	// slice doesn't corrupt the cache.
	cacheOwner := NewContent("a\nb")
	firstResult := cacheOwner.Split("\n")
	first := firstResult[0]
	secondResult := cacheOwner.Split("\n")
	secondResult[0] = NewContent("mutated")
	thirdResult := cacheOwner.Split("\n")
	if thirdResult[0] != first {
		t.Error("Split did not return a copy of the cached slice")
	}
}

func TestContentSplitEmptySeparatorPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic for empty separator")
		}
	}()
	NewContent("abc").Split("")
}

func TestContentGetStyleAtOffset(t *testing.T) {
	red := contentTestStyle(t, "red")
	content := NewContent("abc", WithContentSpans(Span{0, 2, red}))
	if got := content.GetStyleAtOffset(1); !got.Equal(Style{Foreground: red.Foreground}) {
		t.Errorf("style at 1 = %v", got)
	}
	if got := content.GetStyleAtOffset(-1); !got.IsNull() {
		t.Errorf("style at -1 = %v", got)
	}
	// String styles are parsed (Python raises TypeError here; Go resolves the
	// style definition).
	if got := NewContent("abc", WithContentSpans(Span{0, 2, "red"})).GetStyleAtOffset(0); got.IsNull() {
		t.Error("expected parsed style for string span")
	}
}

func TestContentGetOptimalAndMinimalWidth(t *testing.T) {
	content := NewContent("hello\nworldwide")
	if got := content.GetOptimalWidth(nil, 80); got != 9 {
		t.Errorf("optimal width = %d", got)
	}
	if got := content.GetOptimalWidth(txcss.RulesMap{"line_pad": 2}, 80); got != 13 {
		t.Errorf("optimal width with line_pad = %d", got)
	}
	if got := content.GetMinimalWidth(nil); got != 9 {
		t.Errorf("minimal width = %d", got)
	}
	if got := content.GetMinimalWidth(txcss.RulesMap{"line_pad": 1}); got != 11 {
		t.Errorf("minimal width with line_pad = %d", got)
	}
	if got := NewContent("   \n\t ").GetMinimalWidth(nil); got != 0 {
		t.Errorf("minimal width whitespace = %d", got)
	}
}

func TestContentGetHeight(t *testing.T) {
	content := NewContent("one two three four")
	if got := content.GetHeight(nil, 8); got != 3 {
		t.Errorf("height = %d, want 3", got)
	}
	if got := content.GetHeight(txcss.RulesMap{"text_wrap": txcsstypes.TextWrapNoWrap}, 8); got != 3 {
		t.Errorf("nowrap height = %d, want 3", got)
	}
	if got := content.GetHeight(txcss.RulesMap{"line_pad": 1}, 10); got != 3 {
		t.Errorf("line_pad height = %d", got)
	}
}

func TestContentRender(t *testing.T) {
	content := NewContent("Hello World", WithContentSpans(Span{0, 5, "red"}, Span{6, 11, "blue"}))
	parts := content.Render(NullStyle, "", nil)
	if len(parts) != 3 {
		t.Fatalf("parts = %v", parts)
	}
	if parts[0].Text != "Hello" || !parts[0].Style.Equal(contentTestStyle(t, "red")) {
		t.Errorf("part 0 = %q %v", parts[0].Text, parts[0].Style)
	}
	if parts[1].Text != " " || !parts[1].Style.IsNull() {
		t.Errorf("part 1 = %q %v", parts[1].Text, parts[1].Style)
	}
	if parts[2].Text != "World" || !parts[2].Style.Equal(contentTestStyle(t, "blue")) {
		t.Errorf("part 2 = %q %v", parts[2].Text, parts[2].Style)
	}
	// No spans yields text and end.
	plain := NewContent("abc").Render(NullStyle, "\n", nil)
	if len(plain) != 2 || plain[0].Text != "abc" || plain[1].Text != "\n" {
		t.Errorf("plain render = %v", plain)
	}
	// Overlapping spans combine in order.
	overlap := NewContent("abc", WithContentSpans(Span{0, 3, "bold"}, Span{1, 2, "red"}))
	parts = overlap.Render(NullStyle, "", nil)
	if len(parts) != 3 {
		t.Fatalf("overlap parts = %v", parts)
	}
	if parts[1].Text != "b" || !parts[1].Style.Equal(contentTestStyle(t, "bold red")) {
		t.Errorf("overlap middle = %q %v", parts[1].Text, parts[1].Style)
	}
	// parse_style callback.
	called := false
	parts = content.Render(NullStyle, "", func(style StyleOrString) Style {
		called = true
		if name, ok := style.(string); ok {
			return contentTestStyle(t, name)
		}
		return NullStyle
	})
	if !called || len(parts) != 3 {
		t.Errorf("parse_style called=%v parts=%d", called, len(parts))
	}
	// End text is emitted with base style.
	base := contentTestStyle(t, "green")
	parts = content.Render(base, "\n", nil)
	if len(parts) != 4 || parts[3].Text != "\n" || !parts[3].Style.Equal(base) {
		t.Errorf("render with end = %v", parts)
	}
}

func TestContentRenderSegmentsAndRich(t *testing.T) {
	content := NewContent("Hi", WithContentSpans(Span{0, 1, "red"}))
	segments := content.RenderSegments(NullStyle, "")
	if len(segments) != 2 {
		t.Fatalf("segments = %v", segments)
	}
	if segments[0].Text != "H" || segments[0].Style == nil || segments[1].Style != nil {
		t.Errorf("segments = %v", segments)
	}
	if segments[0].Style == nil || segments[0].Style.Color == nil {
		t.Errorf("expected red foreground, got %v", segments[0].Style)
	}
	renderable := content.Rich()
	if _, ok := renderable.(*richcore.Segments); !ok {
		t.Errorf("Rich() returned %T", renderable)
	}
}

func TestContentHighlightRegex(t *testing.T) {
	content := NewContent("foo bar foo baz foo")
	highlighted, err := content.HighlightRegex("foo", "red")
	if err != nil {
		t.Fatalf("HighlightRegex: %v", err)
	}
	expected := []Span{{0, 3, "red"}, {8, 11, "red"}, {16, 19, "red"}}
	if !contentSpansEqual(highlighted.Spans(), expected) {
		t.Errorf("spans = %v", highlighted.Spans())
	}
	limited, err := content.HighlightRegex(regexp.MustCompile("foo"), "red", 2)
	if err != nil {
		t.Fatalf("HighlightRegex: %v", err)
	}
	if !contentSpansEqual(limited.Spans(), expected[:2]) {
		t.Errorf("limited spans = %v", limited.Spans())
	}
	if _, callErr := content.HighlightRegex("[invalid", "red"); callErr == nil {
		t.Error("expected error for invalid regex")
	}
	if _, callErr := content.HighlightRegex(42, "red"); callErr == nil {
		t.Error("expected error for invalid pattern type")
	}
	// Unicode offsets are rune based.
	unicode, err := NewContent("é foo 💩").HighlightRegex("foo", "red")
	if err != nil {
		t.Fatalf("HighlightRegex: %v", err)
	}
	if !contentSpansEqual(unicode.Spans(), []Span{{2, 5, "red"}}) {
		t.Errorf("unicode spans = %v", unicode.Spans())
	}
}

func TestContentAppendAndAppendText(t *testing.T) {
	base := ContentStyled("abc", "red")
	appended := base.Append("def")
	if appended.Plain() != "abcdef" || appended.CellLength() != 6 {
		t.Errorf("Append string = %q cell=%d", appended.Plain(), appended.CellLength())
	}
	if !contentSpansEqual(appended.Spans(), []Span{{0, 3, "red"}}) {
		t.Errorf("Append string spans = %v", appended.Spans())
	}
	withContent := base.Append(ContentStyled("def", "blue"))
	if withContent.Plain() != "abcdef" || !contentSpansEqual(withContent.Spans(), []Span{{0, 3, "red"}, {3, 6, "blue"}}) {
		t.Errorf("Append Content = %q %v", withContent.Plain(), withContent.Spans())
	}
	// Append with Content resets the cached cell length to unknown (as Python).
	if withContent.cellLength != nil {
		t.Error("Append(Content) should have unknown cell length")
	}
	text := base.AppendText("xyz", "bold")
	if text.Plain() != "abcxyz" || !contentSpansEqual(text.Spans(), []Span{{0, 3, "red"}, {3, 6, "bold"}}) {
		t.Errorf("AppendText = %q %v", text.Plain(), text.Spans())
	}
	plainText := base.AppendText("xyz")
	if plainText.Plain() != "abcxyz" || len(plainText.Spans()) != 1 {
		t.Errorf("AppendText no style = %q %v", plainText.Plain(), plainText.Spans())
	}
}

func TestContentHashAndRepr(t *testing.T) {
	a := NewContent("foo")
	b := NewContent("foo", WithContentSpans(Span{0, 3, "red"}))
	if a.Hash() != b.Hash() {
		t.Error("hash should be based on text only")
	}
	if NewContent("foo").Hash() == NewContent("bar").Hash() {
		t.Error("different text should hash differently")
	}
	if got := NewContent("foo").Repr(); got != "Content('foo')" {
		t.Errorf("Repr = %q", got)
	}
	if got := NewContent("it's").Repr(); got != `Content("it's")` {
		t.Errorf("Repr = %q", got)
	}
	if got := NewContent("a\nb").Repr(); got != `Content('a\nb')` {
		t.Errorf("Repr = %q", got)
	}
}

func TestContentIsSame(t *testing.T) {
	a := NewContent("abc", WithContentSpans(Span{0, 2, "red"}))
	b := NewContent("abc", WithContentSpans(Span{0, 2, "red"}))
	c := NewContent("abc", WithContentSpans(Span{0, 2, "blue"}))
	if !a.IsSame(a) || !a.IsSame(b) {
		t.Error("identical content should be same")
	}
	if a.IsSame(c) {
		t.Error("different styles should not be same")
	}
	if a.IsSame(nil) {
		t.Error("nil content should not be same")
	}
	if !a.Equal(c) {
		t.Error("Equal should only compare plain text")
	}
}

func TestContentRulesHelpers(t *testing.T) {
	rules := txcss.RulesMap{"line_pad": 3, "text_align": txcsstypes.TextAlignCenter, "text_overflow": txcsstypes.TextOverflowEllipsis, "text_wrap": txcsstypes.TextWrapNoWrap}
	if got := contentRulesInt(rules, "line_pad", 0); got != 3 {
		t.Errorf("line_pad = %d", got)
	}
	if got := contentRulesInt(rules, "missing", 7); got != 7 {
		t.Errorf("default int = %d", got)
	}
	if got := contentRulesString(rules, "text_align", "left"); got != "center" {
		t.Errorf("text_align = %q", got)
	}
	if got := contentRulesString(rules, "missing", "x"); got != "x" {
		t.Errorf("default string = %q", got)
	}
	if got := contentRulesString(nil, "text_align", "left"); got != "left" {
		t.Errorf("nil rules = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Oracle test against Python textual
// ---------------------------------------------------------------------------

const contentOracleScript = `
import json
import re
import sys

from textual.content import Content, Span
from textual.geometry import Offset
from textual.selection import Selection
from textual.style import Style
from textual.visual import RenderOptions

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))

def style_key(style):
    if style is None:
        return "nil"
    if isinstance(style, Style):
        return "S:" + str(style)
    return "s:" + str(style)

def make_style(value):
    if value is None:
        return None
    if value.startswith("S:"):
        return Style.parse(value[2:])
    if value.startswith("s:"):
        return value[2:]
    return value

def make_spans(items):
    return [Span(start, end, make_style(style)) for start, end, style in items]

def make_content(spec):
    return Content(spec["text"], make_spans(spec.get("spans", [])), spec.get("cell_length"))

def spans_key(content):
    return ",".join(f"{span.start}:{span.end}:{style_key(span.style)}" for span in content.spans)

def content_key(content):
    return f"{content.plain}|{spans_key(content)}|{content.cell_length}"

def list_key(contents):
    return "||".join(content_key(content) for content in contents)

def get_style(style):
    if isinstance(style, Style):
        return style
    try:
        return Style.parse(style)
    except Exception:
        return Style.null()

def render_strips_key(content, width, height, rules, style_def, selection=None, selection_style=None, post_style=None):
    sel = None
    if selection is not None:
        sel = Selection(Offset(*selection[0]), Offset(*selection[1]))
    sel_style = Style.parse(selection_style) if selection_style else None
    post = Style.parse(post_style) if post_style else None
    options = RenderOptions(get_style, rules, sel, sel_style, post)
    style = Style.parse(style_def) if style_def else Style()
    strips = content.render_strips(width, height, style, options)
    out = []
    for strip in strips:
        segments = []
        for segment in strip._segments:
            style_repr = ""
            if segment.style is not None:
                style_repr = str(segment.style)
            segments.append(f"{segment.text}|{style_repr}")
        out.append(f"{strip.text}|{strip.cell_length}|" + ";".join(segments))
    return "||".join(out)

def apply(op):
    name = op["op"]
    c = make_content(op["content"]) if "content" in op else None
    if name == "plain":
        return c.plain
    if name == "spans":
        return spans_key(c)
    if name == "cell_length":
        return str(c.cell_length)
    if name == "length":
        return str(len(c))
    if name == "bool":
        return "T" if c else "F"
    if name == "markup":
        return c.markup
    if name == "first_line":
        return content_key(c.first_line)
    if name == "without_spans":
        return content_key(c.without_spans)
    if name == "at":
        return content_key(c[op["index"]])
    if name == "slice":
        return content_key(c[op["start"]:op["stop"]])
    if name == "stylize":
        args = op.get("args", [])
        if len(args) == 0:
            return content_key(c.stylize(make_style(op["style"])))
        if len(args) == 1:
            return content_key(c.stylize(make_style(op["style"]), args[0]))
        return content_key(c.stylize(make_style(op["style"]), args[0], args[1]))
    if name == "stylize_before":
        args = op.get("args", [])
        if len(args) == 0:
            return content_key(c.stylize_before(make_style(op["style"])))
        if len(args) == 1:
            return content_key(c.stylize_before(make_style(op["style"]), args[0]))
        return content_key(c.stylize_before(make_style(op["style"]), args[0], args[1]))
    if name == "truncate":
        return content_key(c.truncate(op["max_width"], ellipsis=op.get("ellipsis", False), pad=op.get("pad", False)))
    if name == "pad_left":
        return content_key(c.pad_left(op["count"], op.get("character", " ")))
    if name == "pad_right":
        return content_key(c.pad_right(op["count"], op.get("character", " ")))
    if name == "pad":
        return content_key(c.pad(op["left"], op["right"], op.get("character", " ")))
    if name == "extend_right":
        return content_key(c.extend_right(op["count"], op.get("character", " ")))
    if name == "center":
        return content_key(c.center(op["width"], op.get("ellipsis", False)))
    if name == "right":
        return content_key(c.right(op["width"], op.get("ellipsis", False)))
    if name == "right_crop":
        return content_key(c.right_crop(op["amount"]))
    if name == "rstrip":
        return content_key(c.rstrip(op.get("chars")))
    if name == "rstrip_end":
        return content_key(c.rstrip_end(op["size"]))
    if name == "extend_style":
        return content_key(c.extend_style(op["spaces"]))
    if name == "fold":
        return list_key(c.fold(op["width"]))
    if name == "wrap":
        return list_key(c.wrap(op["width"], align=op.get("align", "left"), overflow=op.get("overflow", "fold")))
    if name == "divide":
        return list_key(c.divide(op["offsets"]))
    if name == "split":
        return list_key(c.split(op.get("separator", "\n"), include_separator=op.get("include_separator", False), allow_blank=op.get("allow_blank", False)))
    if name == "expand_tabs":
        return content_key(c.expand_tabs(op.get("tab_size", 8)))
    if name == "simplify":
        return content_key(c.simplify())
    if name == "add_spans":
        return content_key(c.add_spans(make_spans(op["spans"])))
    if name == "join":
        parts = [make_content(p) if isinstance(p, dict) else p for p in op["parts"]]
        return content_key(c.join(parts))
    if name == "append":
        other = op["other"]
        if isinstance(other, dict):
            other = make_content(other)
        return content_key(c.append(other))
    if name == "append_text":
        return content_key(c.append_text(op["text"], make_style(op.get("style", "")) or ""))
    if name == "add":
        other = op["other"]
        if isinstance(other, dict):
            other = make_content(other)
        return content_key(c + other)
    if name == "radd":
        return content_key(op["text"] + c)
    if name == "highlight_regex":
        result = c.highlight_regex(op["pattern"], style=make_style(op["style"]), maximum_highlights=op.get("maximum"))
        return content_key(result)
    if name == "get_style_at_offset":
        return style_key(c.get_style_at_offset(op["offset"]))
    if name == "render":
        base = Style.parse(op["base"]) if op.get("base") else Style()
        parts = c.render(base, op.get("end", ""))
        return "||".join(f"{text}|{style_key(style)}" for text, style in parts)
    if name == "render_segments":
        base = Style.parse(op["base"]) if op.get("base") else Style()
        segments = c.render_segments(base, op.get("end", ""))
        return "||".join(f"{segment.text}|{str(segment.style) if segment.style else ''}" for segment in segments)
    if name == "get_optimal_width":
        return str(c.get_optimal_width(op.get("rules", {}), op.get("container_width", 80)))
    if name == "get_minimal_width":
        return str(c.get_minimal_width(op.get("rules", {})))
    if name == "get_height":
        return str(c.get_height(op.get("rules", {}), op["width"]))
    if name == "render_strips":
        return render_strips_key(c, op["width"], op.get("height"), op.get("rules", {}), op.get("style", ""), op.get("selection"), op.get("selection_style"), op.get("post_style"))
    if name == "is_same":
        return "T" if c.is_same(make_content(op["other"])) else "F"
    if name == "equal":
        return "T" if c == op["other"] else "F"
    if name == "less":
        return "T" if c < op["other"] else "F"
    if name == "from_markup":
        return content_key(Content.from_markup(op["markup"]))
    if name == "is_regular":
        return "T" if c._is_regular else "F"
    if name == "getitem_slice_error":
        try:
            c[0:2:2]
            return "no error"
        except TypeError:
            return "TypeError"
    raise ValueError("unknown op " + name)

out = []
for op in data["ops"]:
    try:
        out.append({"ok": True, "value": apply(op)})
    except Exception as error:
        out.append({"ok": False, "error": type(error).__name__ + ": " + str(error)})
sys.stdout.write(json.dumps(out))
`

func TestContentOracle(t *testing.T) {
	red := "s:red"
	bold := "s:bold"
	blue := "s:blue"
	styleRed := "S:red"
	styleBold := "S:bold"
	contentSpec := func(text string, spans ...any) map[string]any {
		spec := map[string]any{"text": text}
		if len(spans) > 0 {
			spanSpecs := make([]any, 0, len(spans)/3)
			for i := 0; i+2 < len(spans); i += 3 {
				spanSpecs = append(spanSpecs, []any{spans[i], spans[i+1], spans[i+2]})
			}
			spec["spans"] = spanSpecs
		}
		return spec
	}

	plain := contentSpec("Hello, world!")
	styled := contentSpec("Hello, world!", 0, 5, red, 7, 12, blue)
	multiline := contentSpec("one two three\nfour five six\nseven", 0, 13, red, 14, 20, bold)
	spaces := contentSpec("  hello  world  ")
	empty := contentSpec("")
	styledSpans := contentSpec("abcdef", 0, 3, styleRed, 2, 6, styleBold)

	ops := []map[string]any{
		{"op": "plain", "content": styled},
		{"op": "spans", "content": styled},
		{"op": "cell_length", "content": styled},
		{"op": "length", "content": styled},
		{"op": "bool", "content": empty},
		{"op": "bool", "content": plain},
		{"op": "markup", "content": styled},
		{"op": "markup", "content": contentSpec("[red]x[/red]", 0, 3, "s:[red]")},
		{"op": "first_line", "content": multiline},
		{"op": "first_line", "content": plain},
		{"op": "without_spans", "content": styled},
		{"op": "is_regular", "content": styled},
		{"op": "is_regular", "content": contentSpec("abc", 2, 1, red)},
		{"op": "at", "content": styled, "index": 0},
		{"op": "at", "content": styled, "index": -1},
		{"op": "at", "content": styled, "index": 7},
		{"op": "slice", "content": styled, "start": 0, "stop": 5},
		{"op": "slice", "content": styled, "start": 0, "stop": 100},
		{"op": "slice", "content": styled, "start": 3, "stop": 10},
		{"op": "slice", "content": styled, "start": -6, "stop": -1},
		{"op": "slice", "content": styled, "start": 8, "stop": 2},
		{"op": "stylize", "content": plain, "style": red},
		{"op": "stylize", "content": plain, "style": red, "args": []int{2, 7}},
		{"op": "stylize", "content": plain, "style": red, "args": []int{-5}},
		{"op": "stylize", "content": plain, "style": red, "args": []int{3, 100}},
		{"op": "stylize", "content": plain, "style": red, "args": []int{100}},
		{"op": "stylize", "content": plain, "style": "s:"},
		{"op": "stylize_before", "content": styled, "style": bold, "args": []int{2, 9}},
		{"op": "truncate", "content": styled, "max_width": 0},
		{"op": "truncate", "content": styled, "max_width": 0, "ellipsis": true},
		{"op": "truncate", "content": styled, "max_width": 1, "ellipsis": true},
		{"op": "truncate", "content": styled, "max_width": 3},
		{"op": "truncate", "content": styled, "max_width": 13},
		{"op": "truncate", "content": styled, "max_width": 5, "ellipsis": true},
		{"op": "truncate", "content": styled, "max_width": 20},
		{"op": "truncate", "content": styled, "max_width": 20, "pad": true},
		{"op": "truncate", "content": contentSpec("💩💩💩"), "max_width": 5},
		{"op": "truncate", "content": contentSpec("💩💩💩"), "max_width": 5, "ellipsis": true},
		{"op": "pad_left", "content": styled, "count": 2},
		{"op": "pad_left", "content": styled, "count": 3, "character": "."},
		{"op": "pad_left", "content": styled, "count": 0},
		{"op": "pad_right", "content": styled, "count": 2},
		{"op": "pad_right", "content": styled, "count": 2, "character": "*"},
		{"op": "pad", "content": styled, "left": 1, "right": 2},
		{"op": "pad", "content": styled, "left": 0, "right": 2, "character": "-"},
		{"op": "pad", "content": styled, "left": 2, "right": 0, "character": "-"},
		{"op": "extend_right", "content": styled, "count": 3},
		{"op": "extend_right", "content": styled, "count": 2, "character": "."},
		{"op": "center", "content": spaces, "width": 20},
		{"op": "center", "content": spaces, "width": 8},
		{"op": "center", "content": spaces, "width": 8, "ellipsis": true},
		{"op": "right", "content": spaces, "width": 20},
		{"op": "right", "content": spaces, "width": 8, "ellipsis": true},
		{"op": "right_crop", "content": styled, "amount": 2},
		{"op": "right_crop", "content": styled, "amount": 0},
		{"op": "right_crop", "content": styled, "amount": 100},
		{"op": "rstrip", "content": spaces},
		{"op": "rstrip", "content": contentSpec("xxabcxx"), "chars": "x"},
		{"op": "rstrip", "content": styled, "chars": "d!"},
		{"op": "rstrip_end", "content": spaces, "size": 15},
		{"op": "rstrip_end", "content": spaces, "size": 5},
		{"op": "rstrip_end", "content": contentSpec("abc   "), "size": 4},
		{"op": "extend_style", "content": styled, "spaces": 2},
		{"op": "extend_style", "content": plain, "spaces": 2},
		{"op": "extend_style", "content": styled, "spaces": 0},
		{"op": "fold", "content": contentSpec("1112223334"), "width": 3},
		{"op": "fold", "content": contentSpec("Hello"), "width": 2},
		{"op": "fold", "content": contentSpec("💩💩💩"), "width": 4},
		{"op": "fold", "content": contentSpec("📦000📦111📦222📦333📦444📦555📦666📦777📦888📦999"), "width": 45},
		{"op": "fold", "content": contentSpec("H[b]ell[/]o", 1, 4, bold), "width": 2},
		{"op": "fold", "content": empty, "width": 4},
		{"op": "wrap", "content": multiline, "width": 8},
		{"op": "wrap", "content": multiline, "width": 8, "align": "center"},
		{"op": "wrap", "content": multiline, "width": 8, "align": "right"},
		{"op": "wrap", "content": multiline, "width": 8, "align": "justify"},
		{"op": "wrap", "content": multiline, "width": 8, "overflow": "ellipsis"},
		{"op": "wrap", "content": multiline, "width": 8, "overflow": "clip"},
		{"op": "wrap", "content": multiline, "width": 4, "align": "center"},
		{"op": "divide", "content": styled, "offsets": []int{6}},
		{"op": "divide", "content": styled, "offsets": []int{4, 2, 9}},
		{"op": "divide", "content": styled, "offsets": []int{0, 5, 13}},
		{"op": "divide", "content": styled, "offsets": []int{}},
		{"op": "split", "content": multiline},
		{"op": "split", "content": multiline, "include_separator": true},
		{"op": "split", "content": contentSpec("a\nb\n"), "allow_blank": true},
		{"op": "split", "content": contentSpec("a\nb\n")},
		{"op": "split", "content": contentSpec("a\n\nb"), "allow_blank": true},
		{"op": "split", "content": contentSpec("a--b--c"), "separator": "--", "include_separator": true},
		{"op": "split", "content": contentSpec("a--b--c"), "separator": "--"},
		{"op": "split", "content": plain, "separator": "\n"},
		{"op": "expand_tabs", "content": contentSpec("FOO\tBAR", 0, 3, red, 4, 8, blue), "tab_size": 8},
		{"op": "expand_tabs", "content": contentSpec("foo\tbar\nbaz", 0, 11, red), "tab_size": 8},
		{"op": "expand_tabs", "content": contentSpec("FO\t\t"), "tab_size": 4},
		{"op": "expand_tabs", "content": contentSpec("a\tb"), "tab_size": 0},
		{"op": "expand_tabs", "content": contentSpec("a\tb"), "tab_size": 8},
		{"op": "simplify", "content": contentSpec("FooBar", 0, 3, bold, 3, 6, bold)},
		{"op": "simplify", "content": contentSpec("FooBar", 0, 3, bold, 3, 6, red)},
		{"op": "simplify", "content": styledSpans},
		{"op": "add_spans", "content": styled, "spans": []any{[]any{0, 5, "s:green"}, []any{7, 9, "s:blue"}}},
		{"op": "join", "content": contentSpec("."), "parts": []any{contentSpec("foo", 0, 3, red), "bar", contentSpec("baz", 0, 3, blue)}},
		{"op": "join", "content": contentSpec(""), "parts": []any{contentSpec("foo", 0, 3, red), "bar", contentSpec("baz", 0, 3, blue)}},
		{"op": "join", "content": contentSpec("--"), "parts": []any{"a", "b", "c"}},
		{"op": "join", "content": contentSpec("."), "parts": []any{}},
		{"op": "join", "content": contentSpec("-"), "parts": []any{"", "a", "", "b"}},
		{"op": "join", "content": contentSpec("-"), "parts": []any{contentSpec("a", 0, 1, ""), contentSpec("b", 0, 1, red)}},
		{"op": "append", "content": styled, "other": "!!"},
		{"op": "append", "content": styled, "other": contentSpec(" more", 0, 5, bold)},
		{"op": "append", "content": styled, "other": contentSpec("")},
		{"op": "append_text", "content": styled, "text": "!!", "style": bold},
		{"op": "append_text", "content": styled, "text": "!!"},
		{"op": "add", "content": styled, "other": " tail"},
		{"op": "add", "content": styled, "other": contentSpec(" tail", 0, 5, bold)},
		{"op": "add", "content": contentSpec("a", 0, 1, red), "other": contentSpec("b", 0, 1, blue)},
		{"op": "radd", "content": styled, "text": "pre "},
		{"op": "highlight_regex", "content": contentSpec("foo bar foo baz foo"), "pattern": "foo", "style": red},
		{"op": "highlight_regex", "content": contentSpec("foo bar foo baz foo"), "pattern": "foo", "style": red, "maximum": 2},
		{"op": "highlight_regex", "content": contentSpec("é foo 💩"), "pattern": "foo", "style": red},
		{"op": "highlight_regex", "content": contentSpec("abc"), "pattern": "x*", "style": red},
		{"op": "get_style_at_offset", "content": contentSpec("abc", 0, 2, styleRed), "offset": 1},
		{"op": "get_style_at_offset", "content": contentSpec("abc", 0, 2, styleRed), "offset": -1},
		{"op": "get_style_at_offset", "content": contentSpec("abc", 0, 2, styleRed, 1, 3, styleBold), "offset": 1},
		{"op": "render", "content": styled},
		{"op": "render", "content": styled, "base": "green", "end": "\n"},
		{"op": "render", "content": plain, "end": "\n"},
		{"op": "render", "content": contentSpec("abc", 0, 3, styleBold, 1, 2, styleRed)},
		{"op": "render", "content": contentSpec("abc", 0, 1, red, 2, 3, blue)},
		{"op": "render_segments", "content": styled},
		{"op": "render_segments", "content": styled, "base": "green", "end": "!"},
		{"op": "get_optimal_width", "content": multiline},
		{"op": "get_optimal_width", "content": multiline, "rules": map[string]any{"line_pad": 2}},
		{"op": "get_minimal_width", "content": multiline},
		{"op": "get_minimal_width", "content": multiline, "rules": map[string]any{"line_pad": 1}},
		{"op": "get_minimal_width", "content": spaces},
		{"op": "get_height", "content": multiline, "width": 8},
		{"op": "get_height", "content": multiline, "width": 8, "rules": map[string]any{"text_wrap": "nowrap"}},
		{"op": "get_height", "content": multiline, "width": 10, "rules": map[string]any{"line_pad": 1}},
		{"op": "get_height", "content": multiline, "width": 8, "rules": map[string]any{"text_overflow": "ellipsis"}},
		{"op": "get_height", "content": empty, "width": 8},
		{"op": "render_strips", "content": styled, "width": 13},
		{"op": "render_strips", "content": multiline, "width": 8},
		{"op": "render_strips", "content": multiline, "width": 8, "height": 2},
		{"op": "render_strips", "content": multiline, "width": 8, "style": "on blue"},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"text_align": "center"}},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"text_align": "right"}},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"text_align": "justify"}},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"text_wrap": "nowrap"}},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"text_wrap": "nowrap", "text_overflow": "ellipsis"}},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"text_wrap": "nowrap", "text_overflow": "clip"}},
		{"op": "render_strips", "content": multiline, "width": 8, "rules": map[string]any{"line_pad": 1}},
		{"op": "render_strips", "content": multiline, "width": 0},
		{"op": "render_strips", "content": empty, "width": 5},
		{"op": "is_same", "content": styled, "other": contentSpec("Hello, world!", 0, 5, red, 7, 12, blue)},
		{"op": "is_same", "content": styled, "other": contentSpec("Hello, world!", 0, 5, red)},
		{"op": "equal", "content": styled, "other": "Hello, world!"},
		{"op": "equal", "content": styled, "other": "other"},
		{"op": "less", "content": contentSpec("abc"), "other": "abd"},
		{"op": "from_markup", "markup": "[red]Hello[/red] [blue]World[/blue]"},
		{"op": "from_markup", "markup": "plain text"},
		{"op": "from_markup", "markup": "[bold]Foo[/][bold]Bar[/]"},
		{"op": "from_markup", "markup": `\[escaped]`},
		{"op": "from_markup", "markup": "foo\r\nbar"},
		{"op": "split", "content": contentSpec("aaaa"), "separator": "aa"},
		{"op": "split", "content": contentSpec("aaaa"), "separator": "aa", "include_separator": true},
		{"op": "split", "content": contentSpec("abc"), "separator": " "},
		{"op": "highlight_regex", "content": contentSpec("foo bar foo"), "pattern": "foo", "style": red, "maximum": 0},
		{"op": "highlight_regex", "content": contentSpec("abc"), "pattern": "z", "style": red},
		{"op": "pad_left", "content": styled, "count": -1},
		{"op": "pad_right", "content": styled, "count": -1},
		{"op": "extend_right", "content": styled, "count": -1},
		{"op": "center", "content": contentSpec("abcdef"), "width": 4, "ellipsis": true},
		{"op": "right", "content": contentSpec("abcdef"), "width": 4},
		{"op": "expand_tabs", "content": contentSpec("a\tb\tc"), "tab_size": -2},
		{"op": "divide", "content": styled, "offsets": []int{20}},
		{"op": "divide", "content": styled, "offsets": []int{-1, 5}},
		{"op": "rstrip", "content": contentSpec("abc\u00a0\u2003"), "chars": "\u00a0\u2003"},
		{"op": "rstrip", "content": contentSpec("abc\u00a0\u2003")},
		{"op": "rstrip_end", "content": contentSpec("abc\u00a0\u2003"), "size": 4},
		{"op": "render", "content": contentSpec("abc", 0, 3, styleBold, 1, 2, styleRed), "end": ""},
		{"op": "render", "content": contentSpec("abc", 0, 2, styleRed, 0, 2, styleBold)},
		{"op": "render_segments", "content": contentSpec("abc", 0, 3, styleBold, 1, 2, styleRed)},
		{"op": "render_strips", "content": multiline, "width": 8, "selection": [][2]int{{0, 0}, {4, 1}}, "selection_style": "on red"},
		{"op": "render_strips", "content": multiline, "width": 8, "selection": [][2]int{{2, 0}, {3, 2}}, "selection_style": "on red", "post_style": "italic"},
		{"op": "render_strips", "content": multiline, "width": 8, "selection": [][2]int{{0, 0}, {2, 0}}, "rules": map[string]any{"text_align": "center"}},
		{"op": "render_strips", "content": styled, "width": 13, "post_style": "italic"},
		{"op": "render_strips", "content": multiline, "width": 8, "height": 1, "rules": map[string]any{"text_align": "right", "text_overflow": "ellipsis"}},
		{"op": "get_style_at_offset", "content": styledSpans, "offset": 2},
		{"op": "markup", "content": styledSpans},
		{"op": "markup", "content": contentSpec("a[b]c", 0, 5, red)},
	}

	input := map[string]any{"ops": ops}
	raw := oracleRun(t, contentOracleScript, input)
	var results []struct {
		OK    bool   `json:"ok"`
		Value string `json:"value"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &results); err != nil {
		t.Fatalf("decode oracle: %v", err)
	}
	if len(results) != len(ops) {
		t.Fatalf("oracle returned %d results for %d ops", len(results), len(ops))
	}

	for index, op := range ops {
		want := results[index]
		got, err := contentOracleApply(t, op)
		if want.OK {
			if err != nil {
				t.Errorf("op %d (%s): Go error: %v (Python: %q)", index, op["op"], err, want.Value)
				continue
			}
			if got != want.Value {
				t.Errorf("op %d (%s):\n  Go: %s\n  Py: %s\n  op: %v", index, op["op"], got, want.Value, op)
			}
		} else if err == nil {
			t.Errorf("op %d (%s): Python error %q, Go returned %q", index, op["op"], want.Error, got)
		}
	}
}

func contentOracleInt(value any) int {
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

func contentOracleMakeContent(t *testing.T, spec map[string]any) *Content {
	t.Helper()
	text := spec["text"].(string)
	opts := []ContentOption{}
	if spansValue, ok := spec["spans"]; ok {
		rawSpans := spansValue.([]any)
		spans := make([]Span, 0, len(rawSpans))
		for _, rawSpan := range rawSpans {
			items := rawSpan.([]any)
			start := contentOracleInt(items[0])
			end := contentOracleInt(items[1])
			styleSpec := items[2].(string)
			var style StyleOrString
			switch {
			case strings.HasPrefix(styleSpec, "S:"):
				style = contentTestStyle(t, styleSpec[2:])
			case strings.HasPrefix(styleSpec, "s:"):
				style = styleSpec[2:]
			default:
				style = styleSpec
			}
			spans = append(spans, Span{Start: start, End: end, Style: style})
		}
		opts = append(opts, WithContentSpans(spans...))
	}
	if cellLength, ok := spec["cell_length"]; ok && cellLength != nil {
		opts = append(opts, WithContentCellLength(contentOracleInt(cellLength)))
	}
	return NewContent(text, opts...)
}

func contentOracleMakeStyle(t *testing.T, value string) StyleOrString {
	t.Helper()
	if strings.HasPrefix(value, "S:") {
		return contentTestStyle(t, value[2:])
	}
	if strings.HasPrefix(value, "s:") {
		return value[2:]
	}
	return value
}

func contentOracleRules(rulesValue any) txcss.RulesMap {
	if rulesValue == nil {
		return nil
	}
	raw := rulesValue.(map[string]any)
	rules := make(txcss.RulesMap, len(raw))
	for key, value := range raw {
		if number, ok := value.(float64); ok {
			rules[key] = int(number)
		} else {
			rules[key] = value
		}
	}
	return rules
}

func contentOracleIntList(values any) []int {
	switch typed := values.(type) {
	case nil:
		return nil
	case []int:
		return typed
	case []any:
		result := make([]int, len(typed))
		for index, value := range typed {
			result[index] = contentOracleInt(value)
		}
		return result
	}
	return nil
}

func contentOracleApply(t *testing.T, op map[string]any) (string, error) {
	t.Helper()
	var content *Content
	if spec, ok := op["content"].(map[string]any); ok {
		content = contentOracleMakeContent(t, spec)
	}
	name := op["op"].(string)
	listKey := func(contents []*Content) string {
		parts := make([]string, len(contents))
		for index, item := range contents {
			parts[index] = contentTestKey(item)
		}
		return strings.Join(parts, "||")
	}
	switch name {
	case "plain":
		return content.Plain(), nil
	case "spans":
		return strings.Join(contentTestSpansKey(content.Spans()), ","), nil
	case "cell_length":
		return fmt.Sprintf("%d", content.CellLength()), nil
	case "length":
		return fmt.Sprintf("%d", content.Len()), nil
	case "bool":
		if content.Bool() {
			return "T", nil
		}
		return "F", nil
	case "markup":
		return content.Markup(), nil
	case "first_line":
		return contentTestKey(content.FirstLine()), nil
	case "without_spans":
		return contentTestKey(content.WithoutSpans()), nil
	case "is_regular":
		if content.isRegular() {
			return "T", nil
		}
		return "F", nil
	case "at":
		return contentTestKey(content.At(contentOracleInt(op["index"]))), nil
	case "slice":
		return contentTestKey(content.Slice(contentOracleInt(op["start"]), contentOracleInt(op["stop"]))), nil
	case "stylize", "stylize_before":
		style := contentOracleMakeStyle(t, op["style"].(string))
		args := contentOracleIntList(op["args"])
		var result *Content
		if name == "stylize" {
			result = content.Stylize(style, args...)
		} else {
			result = content.StylizeBefore(style, args...)
		}
		return contentTestKey(result), nil
	case "truncate":
		opts := []TruncateOption{}
		if value, ok := op["ellipsis"].(bool); ok && value {
			opts = append(opts, WithTruncateEllipsis(true))
		}
		if value, ok := op["pad"].(bool); ok && value {
			opts = append(opts, WithTruncatePad(true))
		}
		return contentTestKey(content.Truncate(contentOracleInt(op["max_width"]), opts...)), nil
	case "pad_left":
		char := " "
		if value, ok := op["character"].(string); ok {
			char = value
		}
		return contentTestKey(content.PadLeft(contentOracleInt(op["count"]), char)), nil
	case "pad_right":
		char := " "
		if value, ok := op["character"].(string); ok {
			char = value
		}
		return contentTestKey(content.PadRight(contentOracleInt(op["count"]), char)), nil
	case "pad":
		char := " "
		if value, ok := op["character"].(string); ok {
			char = value
		}
		return contentTestKey(content.Pad(contentOracleInt(op["left"]), contentOracleInt(op["right"]), char)), nil
	case "extend_right":
		char := " "
		if value, ok := op["character"].(string); ok {
			char = value
		}
		return contentTestKey(content.ExtendRight(contentOracleInt(op["count"]), char)), nil
	case "center":
		ellipsis, _ := op["ellipsis"].(bool)
		return contentTestKey(content.Center(contentOracleInt(op["width"]), ellipsis)), nil
	case "right":
		ellipsis, _ := op["ellipsis"].(bool)
		return contentTestKey(content.Right(contentOracleInt(op["width"]), ellipsis)), nil
	case "right_crop":
		return contentTestKey(content.RightCrop(contentOracleInt(op["amount"]))), nil
	case "rstrip":
		if chars, ok := op["chars"].(string); ok {
			return contentTestKey(content.RStrip(chars)), nil
		}
		return contentTestKey(content.RStrip()), nil
	case "rstrip_end":
		return contentTestKey(content.RStripEnd(contentOracleInt(op["size"]))), nil
	case "extend_style":
		return contentTestKey(content.ExtendStyle(contentOracleInt(op["spaces"]))), nil
	case "fold":
		return listKey(content.Fold(contentOracleInt(op["width"]))), nil
	case "wrap":
		opts := []WrapOption{}
		if align, ok := op["align"].(string); ok {
			opts = append(opts, WithWrapAlign(txcsstypes.TextAlign(align)))
		}
		if overflow, ok := op["overflow"].(string); ok {
			opts = append(opts, WithWrapOverflow(txcsstypes.TextOverflow(overflow)))
		}
		return listKey(content.Wrap(contentOracleInt(op["width"]), opts...)), nil
	case "divide":
		return listKey(content.Divide(contentOracleIntList(op["offsets"]))), nil
	case "split":
		separator := "\n"
		if value, ok := op["separator"].(string); ok {
			separator = value
		}
		opts := []SplitOption{}
		if value, ok := op["include_separator"].(bool); ok {
			opts = append(opts, WithSplitIncludeSeparator(value))
		}
		if value, ok := op["allow_blank"].(bool); ok {
			opts = append(opts, WithSplitAllowBlank(value))
		}
		return listKey(content.Split(separator, opts...)), nil
	case "expand_tabs":
		tabSize := 8
		if value, ok := op["tab_size"]; ok {
			tabSize = contentOracleInt(value)
		}
		return contentTestKey(content.ExpandTabs(tabSize)), nil
	case "simplify":
		return contentTestKey(content.Simplify()), nil
	case "add_spans":
		spec := map[string]any{"text": content.Plain(), "spans": op["spans"]}
		extra := contentOracleMakeContent(t, spec)
		return contentTestKey(content.AddSpans(extra.Spans())), nil
	case "join":
		parts := make([]any, 0)
		for _, rawPart := range op["parts"].([]any) {
			if spec, ok := rawPart.(map[string]any); ok {
				parts = append(parts, contentOracleMakeContent(t, spec))
			} else {
				parts = append(parts, rawPart.(string))
			}
		}
		return contentTestKey(content.Join(parts)), nil
	case "append":
		var other any
		if spec, ok := op["other"].(map[string]any); ok {
			other = contentOracleMakeContent(t, spec)
		} else {
			other = op["other"].(string)
		}
		return contentTestKey(content.Append(other)), nil
	case "append_text":
		style := StyleOrString("")
		if value, ok := op["style"].(string); ok {
			style = contentOracleMakeStyle(t, value)
		}
		return contentTestKey(content.AppendText(op["text"].(string), style)), nil
	case "add":
		var other any
		if spec, ok := op["other"].(map[string]any); ok {
			other = contentOracleMakeContent(t, spec)
		} else {
			other = op["other"].(string)
		}
		return contentTestKey(content.Add(other)), nil
	case "radd":
		return contentTestKey(content.RAdd(op["text"].(string))), nil
	case "highlight_regex":
		var maximum []int
		if value, ok := op["maximum"]; ok {
			maximum = []int{contentOracleInt(value)}
		}
		result, err := content.HighlightRegex(op["pattern"].(string), contentOracleMakeStyle(t, op["style"].(string)), maximum...)
		if err != nil {
			return "", err
		}
		return contentTestKey(result), nil
	case "get_style_at_offset":
		return contentTestStyleKey(content.GetStyleAtOffset(contentOracleInt(op["offset"]))), nil
	case "render":
		base := NullStyle
		if value, ok := op["base"].(string); ok && value != "" {
			base = contentTestStyle(t, value)
		}
		end := ""
		if value, ok := op["end"].(string); ok {
			end = value
		}
		parts := content.Render(base, end, nil)
		keys := make([]string, len(parts))
		for index, part := range parts {
			keys[index] = part.Text + "|" + contentTestStyleKey(part.Style)
		}
		return strings.Join(keys, "||"), nil
	case "render_segments":
		base := NullStyle
		if value, ok := op["base"].(string); ok && value != "" {
			base = contentTestStyle(t, value)
		}
		end := ""
		if value, ok := op["end"].(string); ok {
			end = value
		}
		segments := content.RenderSegments(base, end)
		keys := make([]string, len(segments))
		for index, segment := range segments {
			styleRepr := ""
			if segment.Style != nil {
				styleRepr = segment.Style.String()
			}
			keys[index] = segment.Text + "|" + styleRepr
		}
		return strings.Join(keys, "||"), nil
	case "get_optimal_width":
		rules := contentOracleRules(op["rules"])
		containerWidth := 80
		if value, ok := op["container_width"]; ok {
			containerWidth = contentOracleInt(value)
		}
		return fmt.Sprintf("%d", content.GetOptimalWidth(rules, containerWidth)), nil
	case "get_minimal_width":
		return fmt.Sprintf("%d", content.GetMinimalWidth(contentOracleRules(op["rules"]))), nil
	case "get_height":
		return fmt.Sprintf("%d", content.GetHeight(contentOracleRules(op["rules"]), contentOracleInt(op["width"]))), nil
	case "render_strips":
		rules := contentOracleRules(op["rules"])
		var height *int
		if value, ok := op["height"]; ok && value != nil {
			h := contentOracleInt(value)
			height = &h
		}
		style := NullStyle
		if value, ok := op["style"].(string); ok && value != "" {
			style = contentTestStyle(t, value)
		}
		options := RenderOptions{GetStyle: contentDefaultGetStyle, Rules: rules}
		if selectionValue, ok := op["selection"].([][2]int); ok && len(selectionValue) == 2 {
			start := txgeom.Offset{X: selectionValue[0][0], Y: selectionValue[0][1]}
			end := txgeom.Offset{X: selectionValue[1][0], Y: selectionValue[1][1]}
			options.Selection = &txselection.Selection{Start: &start, End: &end}
		}
		if value, ok := op["selection_style"].(string); ok && value != "" {
			selectionStyle := contentTestStyle(t, value)
			options.SelectionStyle = &selectionStyle
		}
		if value, ok := op["post_style"].(string); ok && value != "" {
			postStyle := contentTestStyle(t, value)
			options.PostStyle = &postStyle
		}
		strips := content.RenderStrips(contentOracleInt(op["width"]), height, style, options)
		keys := make([]string, len(strips))
		for index, strip := range strips {
			segments := make([]string, len(strip.Segments))
			for segmentIndex, segment := range strip.Segments {
				styleRepr := ""
				if segment.Style != nil {
					styleRepr = segment.Style.String()
				}
				segments[segmentIndex] = segment.Text + "|" + styleRepr
			}
			keys[index] = fmt.Sprintf("%s|%d|%s", strip.Text(), strip.CellLength(), strings.Join(segments, ";"))
		}
		return strings.Join(keys, "||"), nil
	case "is_same":
		other := contentOracleMakeContent(t, op["other"].(map[string]any))
		if content.IsSame(other) {
			return "T", nil
		}
		return "F", nil
	case "equal":
		if content.Equal(op["other"]) {
			return "T", nil
		}
		return "F", nil
	case "less":
		if content.Less(op["other"]) {
			return "T", nil
		}
		return "F", nil
	case "from_markup":
		result, err := ContentFromMarkup(op["markup"].(string))
		if err != nil {
			return "", err
		}
		return contentTestKey(result), nil
	}
	return "", fmt.Errorf("unknown op %s", name)
}

// ---------------------------------------------------------------------------
// Coverage tests for helpers and alternate code paths
// ---------------------------------------------------------------------------

func TestContentStyleHelpers(t *testing.T) {
	red := contentTestStyle(t, "red")
	bold := contentTestStyle(t, "bold")

	// contentResolveStyle
	if got := contentResolveStyle(red); !got.Equal(red) {
		t.Errorf("contentResolveStyle(Style) = %v", got)
	}
	if got := contentResolveStyle(&red); !got.Equal(red) {
		t.Errorf("contentResolveStyle(*Style) = %v", got)
	}
	if got := contentResolveStyle("bold"); !got.Equal(bold) {
		t.Errorf("contentResolveStyle(string) = %v", got)
	}
	if got := contentResolveStyle("definitely not a style ??"); !got.IsNull() {
		t.Errorf("contentResolveStyle(invalid) = %v", got)
	}
	if got := contentResolveStyle(nil); !got.IsNull() {
		t.Errorf("contentResolveStyle(nil) = %v", got)
	}
	if got := contentResolveStyle((*Style)(nil)); !got.IsNull() {
		t.Errorf("contentResolveStyle(nil *Style) = %v", got)
	}
	if got := contentResolveStyle(123); !got.IsNull() {
		t.Errorf("contentResolveStyle(int) = %v", got)
	}

	// contentStyleString
	if got := contentStyleString("abc"); got != "abc" {
		t.Errorf("contentStyleString(string) = %q", got)
	}
	if got := contentStyleString(red); got != red.String() {
		t.Errorf("contentStyleString(Style) = %q", got)
	}
	if got := contentStyleString(&red); got != red.String() {
		t.Errorf("contentStyleString(*Style) = %q", got)
	}
	if got := contentStyleString((*Style)(nil)); got != "" {
		t.Errorf("contentStyleString(nil *Style) = %q", got)
	}
	if got := contentStyleString(nil); got != "" {
		t.Errorf("contentStyleString(nil) = %q", got)
	}
	if got := contentStyleString(123); got != "123" {
		t.Errorf("contentStyleString(int) = %q", got)
	}

	// contentDefaultGetStyle
	if got := contentDefaultGetStyle(red); !got.Equal(red) {
		t.Errorf("default get style (Style) = %v", got)
	}
	if got := contentDefaultGetStyle(&red); !got.Equal(red) {
		t.Errorf("default get style (*Style) = %v", got)
	}
	if got := contentDefaultGetStyle((*Style)(nil)); !got.IsNull() {
		t.Errorf("default get style (nil *Style) = %v", got)
	}
	if got := contentDefaultGetStyle(nil); !got.IsNull() {
		t.Errorf("default get style (nil) = %v", got)
	}
	if got := contentDefaultGetStyle("bold"); !got.Equal(bold) {
		t.Errorf("default get style (string) = %v", got)
	}
	if got := contentDefaultGetStyle("definitely not a style ??"); !got.IsNull() {
		t.Errorf("default get style (invalid) = %v", got)
	}
	if got := contentDefaultGetStyle(123); !got.IsNull() {
		t.Errorf("default get style (int) = %v", got)
	}

	// contentStyleTruthy
	if contentStyleTruthy(nil) || contentStyleTruthy("") || contentStyleTruthy(NullStyle) || contentStyleTruthy((*Style)(nil)) {
		t.Error("falsy style values reported truthy")
	}
	if !contentStyleTruthy("red") || !contentStyleTruthy(red) || !contentStyleTruthy(&red) || !contentStyleTruthy(42) {
		t.Error("truthy style values reported falsy")
	}

	// contentSpanStyleEqual
	if !contentSpanStyleEqual(red, &red) || !contentSpanStyleEqual(&red, red) || !contentSpanStyleEqual(&red, &red) {
		t.Error("Style and *Style should compare equal")
	}
	if !contentSpanStyleEqual(nil, nil) || !contentSpanStyleEqual((*Style)(nil), (*Style)(nil)) {
		t.Error("nil styles should compare equal")
	}
	if contentSpanStyleEqual(nil, red) || contentSpanStyleEqual("red", red) || contentSpanStyleEqual(red, "red") {
		t.Error("different style kinds should not compare equal")
	}
	if contentSpanStyleEqual((*Style)(nil), red) || contentSpanStyleEqual(red, (*Style)(nil)) {
		t.Error("nil pointer style should not equal a style")
	}
	if !contentSpanStyleEqual(123, 123) || contentSpanStyleEqual(123, "x") {
		t.Error("fallback comparison mismatch")
	}
	if contentSpanStyleEqual(&red, "red") || contentSpanStyleEqual("red", &red) {
		t.Error("string vs pointer style should not be equal")
	}
	if !contentSpanStyleEqual(&red, &red) {
		t.Error("same pointer should be equal")
	}
}

func TestContentRulesHelpersExtended(t *testing.T) {
	type contentTestInt int
	type contentTestUint uint
	rules := txcss.RulesMap{
		"int":     3,
		"int8":    int8(4),
		"int16":   int16(5),
		"int32":   int32(6),
		"int64":   int64(7),
		"uint":    uint(8),
		"uint8":   uint8(9),
		"uint16":  uint16(10),
		"uint32":  uint32(11),
		"uint64":  uint64(12),
		"float64": float64(13),
		"float32": float32(14),
		"custom":  contentTestInt(15),
		"ucustom": contentTestUint(16),
		"string":  "17",
		"nil":     nil,
	}
	expected := map[string]int{
		"int": 3, "int8": 4, "int16": 5, "int32": 6, "int64": 7,
		"uint": 8, "uint8": 9, "uint16": 10, "uint32": 11, "uint64": 12,
		"float64": 13, "float32": 14, "custom": 15, "ucustom": 16,
		"string": 99, "nil": 99, "missing": 99,
	}
	for key, want := range expected {
		if got := contentRulesInt(rules, key, 99); got != want {
			t.Errorf("contentRulesInt(%q) = %d, want %d", key, got, want)
		}
	}
	if got := contentRulesInt(nil, "x", 42); got != 42 {
		t.Errorf("contentRulesInt(nil) = %d", got)
	}
	if got := contentRulesInt(txcss.RulesMap{"x": "str"}, "x", 42); got != 42 {
		t.Errorf("contentRulesInt(non-number) = %d", got)
	}
	if got := contentRulesString(txcss.RulesMap{"x": 5}, "x", "d"); got != "d" {
		t.Errorf("contentRulesString(non-string) = %q", got)
	}
	if got := contentRulesString(txcss.RulesMap{"x": nil}, "x", "d"); got != "d" {
		t.Errorf("contentRulesString(nil) = %q", got)
	}
}

func TestContentRuneSliceHelper(t *testing.T) {
	text := "héllo💩"
	cases := []struct {
		start, stop int
		want        string
	}{
		{0, 0, ""},
		{0, 1, "h"},
		{1, 3, "él"},
		{5, 6, "💩"},
		{-1, 6, "💩"},
		{-3, -1, "lo"},
		{-100, 100, text},
		{4, 2, ""},
		{100, 200, ""},
		{0, -100, ""},
	}
	for _, testCase := range cases {
		if got := contentRuneSlice(text, testCase.start, testCase.stop); got != testCase.want {
			t.Errorf("contentRuneSlice(%d, %d) = %q, want %q", testCase.start, testCase.stop, got, testCase.want)
		}
	}
}

func TestContentSplitLinesAndWhitespaceHelpers(t *testing.T) {
	lines := contentSplitLines("a\nb\r\nc\rd\ve\ff\x1cg\x1dh\x1ei\u0085j\u2028k\u2029")
	want := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("contentSplitLines = %q", lines)
	}
	if got := contentSplitLines(""); len(got) != 0 {
		t.Errorf("splitlines empty = %q", got)
	}
	if got := contentSplitLines("a\n"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("splitlines trailing = %q", got)
	}
	if got := contentSplitWhitespace("  a\tb\n c\x1cd "); !reflect.DeepEqual(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("contentSplitWhitespace = %q", got)
	}
	if got := contentSplitWhitespace("   "); len(got) != 0 {
		t.Errorf("contentSplitWhitespace whitespace = %q", got)
	}
}

func TestContentOptionsExtended(t *testing.T) {
	span := NewSpan(0, 2, "red")
	if span.Start != 0 || span.End != 2 || span.Style != "red" {
		t.Errorf("NewSpan = %v", span)
	}
	content := NewContent("hello", WithContentCellLength(5))
	if content.cellLength == nil || *content.cellLength != 5 {
		t.Error("WithContentCellLength did not set cell length")
	}
	unknown := NewContent("hello", WithContentCellLength(5), WithContentCellLengthPtr(nil))
	if unknown.cellLength != nil {
		t.Error("WithContentCellLengthPtr(nil) should clear cell length")
	}
	known := NewContent("hello", WithContentCellLengthPtr(visualTestIntPtr(7)))
	if known.CellLength() != 7 {
		t.Errorf("WithContentCellLengthPtr = %d", known.CellLength())
	}
	if got := (Content{}).Empty(); got != EmptyContent() {
		t.Error("Content.Empty() should return the empty content")
	}
	// Assemble strip_control_codes option.
	stripped := ContentAssemble([]any{"a\rb"})
	if stripped.Plain() != "ab" {
		t.Errorf("assembled stripped = %q", stripped.Plain())
	}
	unStripped := ContentAssemble([]any{"a\rb"}, WithAssembleStripControlCodes(false))
	if unStripped.Plain() != "a\rb" {
		t.Errorf("assembled unstripped = %q", unStripped.Plain())
	}
	// ContentTuple pointer part.
	assembled := ContentAssemble([]any{&ContentTuple{Text: "xy", Style: "bold"}, *NewContent("z")})
	if assembled.Plain() != "xyz" || !contentSpansEqual(assembled.Spans(), []Span{{0, 2, "bold"}}) {
		t.Errorf("assembled pointer tuple = %q %v", assembled.Plain(), assembled.Spans())
	}
}

type contentTestApp struct {
	console *richconsole.Console
	theme   *richcolor.TerminalTheme
}

func (a *contentTestApp) Console() *richconsole.Console { return a.console }
func (a *contentTestApp) AnsiTheme() *richcolor.TerminalTheme {
	return a.theme
}

type contentTestGetConsoleApp struct {
	console *richconsole.Console
}

func (a *contentTestGetConsoleApp) GetConsole() *richconsole.Console { return a.console }

type contentTestANSIThemeApp struct {
	theme *richcolor.TerminalTheme
}

func (a *contentTestANSIThemeApp) ANSITheme() *richcolor.TerminalTheme { return a.theme }

type contentTestValueThemeApp struct {
	theme richcolor.TerminalTheme
}

func (a *contentTestValueThemeApp) AnsiTheme() richcolor.TerminalTheme { return a.theme }

func TestContentFromRichTextExtended(t *testing.T) {
	// String input is parsed as Rich markup.
	content, err := ContentFromRichText("[bold]hi[/bold] there")
	if err != nil {
		t.Fatalf("ContentFromRichText(string): %v", err)
	}
	if content.Plain() != "hi there" || len(content.Spans()) != 1 {
		t.Errorf("string input = %q %v", content.Plain(), content.Spans())
	}
	if _, ok := content.Spans()[0].Style.(Style); !ok {
		t.Errorf("span style type = %T", content.Spans()[0].Style)
	}

	// Invalid Rich markup returns an error.
	if _, callErr := ContentFromRichText("[/bold]"); callErr == nil {
		t.Error("expected error for invalid rich markup")
	}
	if _, callErr := ContentFromRichText(42); callErr == nil {
		t.Error("expected error for unsupported type")
	}

	// Base style as a string.
	baseString := richcore.NewText("hi")
	baseString.SetStyle("bold")
	content, err = ContentFromRichText(baseString)
	if err != nil {
		t.Fatalf("ContentFromRichText(base string): %v", err)
	}
	if !contentSpansEqual(content.Spans(), []Span{{0, 2, "bold"}}) {
		t.Errorf("base string spans = %v", content.Spans())
	}

	// Base style as a rich Style.
	italic := true
	baseRich := richcore.NewText("hi")
	baseRich.SetStyle(richstyle.Style{Italic: &italic})
	content, err = ContentFromRichText(baseRich)
	if err != nil {
		t.Fatalf("ContentFromRichText(base style): %v", err)
	}
	if len(content.Spans()) != 1 {
		t.Fatalf("base style spans = %v", content.Spans())
	}
	baseStyle, ok := content.Spans()[0].Style.(Style)
	if !ok || baseStyle.Italic == nil || !*baseStyle.Italic {
		t.Errorf("base style = %#v", content.Spans()[0].Style)
	}
	baseRichPtr := richcore.NewText("hi")
	baseRichPtr.SetStyle(&richstyle.Style{Italic: &italic})
	if _, callErr := ContentFromRichText(baseRichPtr); callErr != nil {
		t.Errorf("base *Style: %v", callErr)
	}

	// Span style as a rich Style (not a string).
	boldTrue := true
	richSpan := richcore.NewText("hi")
	richSpan.SetSpans([]richcore.Span{{Start: 0, End: 2, Style: richstyle.Style{Bold: &boldTrue}}})
	content, err = ContentFromRichText(richSpan)
	if err != nil {
		t.Fatalf("ContentFromRichText(rich span style): %v", err)
	}
	if len(content.Spans()) != 1 {
		t.Fatalf("rich span spans = %v", content.Spans())
	}
	spanStyle, ok := content.Spans()[0].Style.(Style)
	if !ok || spanStyle.Bold == nil || !*spanStyle.Bold {
		t.Errorf("rich span style = %#v", content.Spans()[0].Style)
	}
	richSpanPtr := richcore.NewText("hi")
	richSpanPtr.SetSpans([]richcore.Span{{Start: 0, End: 2, Style: &richstyle.Style{Bold: &boldTrue}}})
	content, err = ContentFromRichText(richSpanPtr)
	if err != nil || len(content.Spans()) != 1 {
		t.Errorf("rich span *Style: %v %v", content, err)
	}

	// Explicit console resolves named colors to ANSI colors.
	console := richconsole.NewConsole(richconsole.WithWidth(80), richconsole.WithHeight(24))
	named := richcore.NewText("hi")
	named.SetSpans([]richcore.Span{{Start: 0, End: 2, Style: "red"}})
	content, err = ContentFromRichText(named, WithRichTextConsole(console))
	if err != nil {
		t.Fatalf("ContentFromRichText(console): %v", err)
	}
	namedStyle, ok := content.Spans()[0].Style.(Style)
	if !ok || namedStyle.Foreground == nil || !namedStyle.Foreground.ANSI.Set {
		t.Errorf("console-resolved style = %#v", content.Spans()[0].Style)
	}

	// Active app from context supplies console and ANSI theme.
	theme := richcolor.NewTerminalTheme(
		richcolor.ColorTriplet{Red: 1, Green: 2, Blue: 3},
		richcolor.ColorTriplet{Red: 4, Green: 5, Blue: 6},
		[]richcolor.ColorTriplet{{Red: 255, Green: 0, Blue: 0}},
		[]richcolor.ColorTriplet{{Red: 128, Green: 0, Blue: 0}},
	)
	app := &contentTestApp{console: console, theme: theme}
	ctx := txappctx.WithActiveApp(context.Background(), app)
	ansiColor := richcolor.ColorFromAnsi(1)
	indexed := richcore.NewText("hi")
	indexed.SetSpans([]richcore.Span{{Start: 0, End: 2, Style: richstyle.Style{Color: &ansiColor}}})
	content, err = ContentFromRichText(indexed, WithRichTextContext(ctx))
	if err != nil {
		t.Fatalf("ContentFromRichText(ctx): %v", err)
	}
	if len(content.Spans()) != 1 {
		t.Fatalf("ctx spans = %v", content.Spans())
	}
	ctxStyle, ok := content.Spans()[0].Style.(Style)
	if !ok || ctxStyle.Foreground == nil {
		t.Errorf("ctx style = %#v", content.Spans()[0].Style)
	}

	// Alternate app shapes.
	for name, testApp := range map[string]any{
		"GetConsole":      &contentTestGetConsoleApp{console: console},
		"ANSITheme":       &contentTestANSIThemeApp{theme: theme},
		"AnsiTheme value": &contentTestValueThemeApp{theme: *theme},
	} {
		altCtx := txappctx.WithActiveApp(context.Background(), testApp)
		altContent, altErr := ContentFromRichText(indexed, WithRichTextContext(altCtx))
		if altErr != nil || len(altContent.Spans()) != 1 {
			t.Errorf("%s: content=%v err=%v", name, altContent, altErr)
		}
	}

	// An app without a console falls back to the default style parser.
	emptyApp := &contentTestApp{}
	emptyCtx := txappctx.WithActiveApp(context.Background(), emptyApp)
	if _, err := ContentFromRichText(indexed, WithRichTextContext(emptyCtx)); err != nil {
		t.Errorf("empty app: %v", err)
	}
	// Context without an active app.
	if _, err := ContentFromRichText(indexed, WithRichTextContext(context.Background())); err != nil {
		t.Errorf("background context: %v", err)
	}
}

func TestContentRenderExtended(t *testing.T) {
	red := contentTestStyle(t, "red")
	// Span style as *Style.
	content := NewContent("abc", WithContentSpans(Span{0, 2, &red}))
	parts := content.Render(NullStyle, "", nil)
	if len(parts) != 2 || !parts[0].Style.Equal(red) {
		t.Errorf("render *Style spans = %v", parts)
	}

	// parse_style callback: string styles are cached, Style values are passed
	// through directly.
	callCount := 0
	callback := func(style StyleOrString) Style {
		callCount++
		if name, ok := style.(string); ok {
			return contentTestStyle(t, name)
		}
		return contentResolveStyle(style)
	}
	content = NewContent("abcd", WithContentSpans(Span{0, 1, "red"}, Span{1, 2, "red"}, Span{2, 3, red}))
	parts = content.Render(NullStyle, "", callback)
	if len(parts) != 4 {
		t.Fatalf("render callback parts = %d", len(parts))
	}
	// Only string styles go through parse_style, and "red" is cached; Style
	// values are used directly (as in Python's Content.render).
	if callCount != 1 {
		t.Errorf("parse_style call count = %d, want 1", callCount)
	}

	// Irregular spans (start > end) should not panic.
	irregular := NewContent("abc", WithContentSpans(Span{2, 1, "red"}))
	_ = irregular.Render(NullStyle, "", nil)

	// Render a span with an unknown style type: resolves to the null style.
	odd := NewContent("abc", WithContentSpans(Span{0, 2, 42}))
	parts = odd.Render(NullStyle, "", nil)
	if len(parts) != 2 || !parts[0].Style.IsNull() {
		t.Errorf("odd style render = %v", parts)
	}

	// Empty content with end.
	parts = NewContent("").Render(NullStyle, "\n", nil)
	if len(parts) != 2 || parts[0].Text != "" || parts[1].Text != "\n" {
		t.Errorf("empty render = %v", parts)
	}
}

func TestFormattedLineApplyLinkStyle(t *testing.T) {
	line := newFormattedLine(nil, NewContent("x"), 5, 0, 0, txcsstypes.TextAlignLeft, false)
	clickStyle := richstyle.Style{Meta: map[string]any{"@click": "handler"}}
	metaStyle := richstyle.Style{Meta: map[string]any{"other": 1}}
	underline := true
	linkStyle := richstyle.Style{Underline: &underline}
	segments := []richcore.Segment{
		{Text: "a", Style: &clickStyle},
		{Text: "b", Style: &metaStyle},
		{Text: "c", Style: nil},
	}
	result := line.applyLinkStyle(linkStyle, segments)
	if len(result) != 2 {
		t.Fatalf("result = %v", result)
	}
	if result[0].Style == nil || result[0].Style.Underline == nil || !*result[0].Style.Underline {
		t.Errorf("click segment should have link style: %v", result[0].Style)
	}
	if result[1].Style == nil || result[1].Style.Underline != nil {
		t.Errorf("meta segment should be unchanged: %v", result[1].Style)
	}
	// formattedLine.plain
	if line.plain() != "x" {
		t.Errorf("plain = %q", line.plain())
	}
}

func TestContentCompareVariants(t *testing.T) {
	a := NewContent("abc")
	b := NewContent("abd")
	if a.Compare(b) != -1 || b.Compare(a) != 1 || a.Compare(NewContent("abc")) != 0 {
		t.Error("Compare with Content mismatch")
	}
	if a.Compare("abd") != -1 || a.Compare("abc") != 0 {
		t.Error("Compare with string mismatch")
	}
	abcValue := NewContent("abc")
	if a.Compare(abcValue) != 0 {
		t.Error("Compare with Content value mismatch")
	}
	if a.Compare((*Content)(nil)) != 1 {
		t.Error("Compare with nil Content mismatch")
	}
	if a.Compare(42) != 0 {
		t.Error("Compare with unsupported type mismatch")
	}
	if !a.Less("abd") || !a.Less(b) || a.Less(abcValue) || a.Less((*Content)(nil)) || a.Less(42) {
		t.Error("Less variants mismatch")
	}
	if !a.Equal(abcValue) || a.Equal((*Content)(nil)) {
		t.Error("Equal variants mismatch")
	}
}

// contentTestSelection* are selection-like test doubles for exercising
// contentSelectionGetSpan.
type contentTestSelectionInt struct{ start, end int }

func (s contentTestSelectionInt) GetSpan(y int) (int, int) { return s.start, s.end }

type contentTestSelectionPtr struct{ span *Span }

func (s contentTestSelectionPtr) GetSpan(y int) (*Span, bool) { return s.span, s.span != nil }

type contentTestSelectionValue struct{ span *Span }

func (s contentTestSelectionValue) GetSpan(y int) *Span { return s.span }

type contentTestSelectionBool struct{ start, end int }

func (s contentTestSelectionBool) GetSpan(y int) (bool, int, int) { return true, s.start, s.end }

type contentTestSpanStruct struct{ Start, End int }

type contentTestSelectionStructPtr struct{ span *contentTestSpanStruct }

func (s contentTestSelectionStructPtr) GetSpan(y int) (*contentTestSpanStruct, bool) {
	return s.span, s.span != nil
}

type contentTestSelectionBoolSecond struct{ start, end int }

func (s contentTestSelectionBoolSecond) GetSpan(y int) (int, bool, int) {
	return s.start, true, s.end
}

type contentTestSelectionBad struct{}

func (s contentTestSelectionBad) GetSpan(y int) int { return 1 }

func TestContentSelectionGetSpanVariants(t *testing.T) {
	start := txgeom.Offset{X: 1, Y: 0}
	end := txgeom.Offset{X: 4, Y: 0}
	selection := txselection.Selection{Start: &start, End: &end}
	if s, e, ok := contentSelectionGetSpan(&selection, 0); !ok || s != 1 || e != 4 {
		t.Errorf("*Selection = %d %d %v", s, e, ok)
	}
	if s, e, ok := contentSelectionGetSpan(selection, 0); !ok || s != 1 || e != 4 {
		t.Errorf("Selection = %d %d %v", s, e, ok)
	}
	if _, _, ok := contentSelectionGetSpan((*txselection.Selection)(nil), 0); ok {
		t.Error("nil *Selection should not have a span")
	}
	if _, _, ok := contentSelectionGetSpan(nil, 0); ok {
		t.Error("nil selection should not have a span")
	}
	if s, e, ok := contentSelectionGetSpan(contentTestSelectionInt{2, 5}, 0); !ok || s != 2 || e != 5 {
		t.Errorf("(int,int) = %d %d %v", s, e, ok)
	}
	span := &Span{Start: 3, End: 6}
	if s, e, ok := contentSelectionGetSpan(contentTestSelectionPtr{span}, 0); !ok || s != 3 || e != 6 {
		t.Errorf("(*Span,bool) = %d %d %v", s, e, ok)
	}
	if _, _, ok := contentSelectionGetSpan(contentTestSelectionPtr{nil}, 0); ok {
		t.Error("nil span should not be ok")
	}
	if s, e, ok := contentSelectionGetSpan(contentTestSelectionValue{span}, 0); !ok || s != 3 || e != 6 {
		t.Errorf("*Span = %d %d %v", s, e, ok)
	}
	if _, _, ok := contentSelectionGetSpan(contentTestSelectionValue{nil}, 0); ok {
		t.Error("nil *Span should not be ok")
	}
	if s, e, ok := contentSelectionGetSpan(contentTestSelectionBool{7, 9}, 0); !ok || s != 7 || e != 9 {
		t.Errorf("reflection bool first = %d %d %v", s, e, ok)
	}
	structSpan := &contentTestSpanStruct{Start: 10, End: 12}
	if s, e, ok := contentSelectionGetSpan(contentTestSelectionStructPtr{structSpan}, 0); !ok || s != 10 || e != 12 {
		t.Errorf("reflection struct ptr = %d %d %v", s, e, ok)
	}
	if _, _, ok := contentSelectionGetSpan(contentTestSelectionStructPtr{nil}, 0); ok {
		t.Error("nil struct ptr should not be ok")
	}
	if s, e, ok := contentSelectionGetSpan(contentTestSelectionBoolSecond{13, 15}, 0); !ok || s != 13 || e != 15 {
		t.Errorf("reflection bool second = %d %d %v", s, e, ok)
	}
	if _, _, ok := contentSelectionGetSpan(contentTestSelectionBad{}, 0); ok {
		t.Error("bad selection signature should not be ok")
	}
}

func TestContentFromMarkupError(t *testing.T) {
	if _, err := ContentFromMarkup("[/red]"); err == nil {
		t.Error("expected error for mismatched closing tag")
	}
	if _, err := ContentFromMarkup(42); err == nil {
		t.Error("expected error for non-string markup")
	}
	content, err := ContentFromMarkup(NewContent("value"))
	if err != nil || content.Plain() != "value" {
		t.Errorf("Content value markup: %v %v", content, err)
	}
}

func TestContentJoinValue(t *testing.T) {
	value := *NewContent("x", WithContentSpans(Span{0, 1, "red"}))
	joined := NewContent(",").Join([]any{value, "y"})
	if joined.Plain() != "x,y" || !contentSpansEqual(joined.Spans(), []Span{{0, 1, "red"}}) {
		t.Errorf("join value = %q %v", joined.Plain(), joined.Spans())
	}
	// Content value append.
	appended := NewContent("a").Append(value)
	if appended.Plain() != "ax" {
		t.Errorf("append value = %q", appended.Plain())
	}
	// Content value add.
	if added := NewContent("a").Add(value); added.Plain() != "ax" {
		t.Errorf("add value = %q", added.Plain())
	}
}

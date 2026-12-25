package textual

import (
	"errors"
	"testing"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

type markupTestSpan struct {
	start int
	end   int
	style string
}

func markupTestCheckContent(t *testing.T, markup string, content *Content, text string, spans []markupTestSpan) {
	t.Helper()
	if content == nil {
		t.Fatalf("ToContent(%q) returned nil", markup)
	}
	if got := content.Plain(); got != text {
		t.Errorf("ToContent(%q).Plain() = %q, want %q", markup, got, text)
	}
	gotSpans := content.Spans()
	if len(gotSpans) != len(spans) {
		t.Errorf("ToContent(%q) spans = %v, want %v", markup, gotSpans, spans)
		return
	}
	for i, want := range spans {
		got := gotSpans[i]
		if got.Start != want.start || got.End != want.end {
			t.Errorf("ToContent(%q) span[%d] = (%d,%d), want (%d,%d)", markup, i, got.Start, got.End, want.start, want.end)
		}
		style, ok := got.Style.(string)
		if !ok {
			t.Errorf("ToContent(%q) span[%d] style type = %T, want string", markup, i, got.Style)
			continue
		}
		if style != want.style {
			t.Errorf("ToContent(%q) span[%d] style = %q, want %q", markup, i, style, want.style)
		}
	}
}

func TestToContentMarkup(t *testing.T) {
	tests := []struct {
		markup string
		text   string
		spans  []markupTestSpan
	}{
		{"", "", nil},
		{"[", "[", nil},
		{"[]", "[]", nil},
		{"[ ", "[ ", nil},
		{"[  ", "[  ", nil},
		{"[  ]", "[  ]", nil},
		{"[0", "[0", nil},
		{"[0]", "[0]", nil},
		{"[red", "[red", nil},
		{"[red]", "", nil},
		{"foo", "foo", nil},
		{"foo\n", "foo\n", nil},
		{"foo\nbar", "foo\nbar", nil},
		{"[bold]Hello", "Hello", []markupTestSpan{{0, 5, "bold"}}},
		{
			"[bold rgb(10, 20, 30)]Hello",
			"Hello",
			[]markupTestSpan{{0, 5, "bold rgb(10, 20, 30)"}},
		},
		{
			"[bold red]Hello[/] World",
			"Hello World",
			[]markupTestSpan{{0, 5, "bold red"}},
		},
		{
			"[bold red]Hello",
			"Hello",
			[]markupTestSpan{{0, 5, "bold red"}},
		},
		{
			"[bold red]Hello[/]\nWorld",
			"Hello\nWorld",
			[]markupTestSpan{{0, 5, "bold red"}},
		},
		{
			"[b][on red]What [i]is up[/on red] with you?[/]",
			"What is up with you?",
			[]markupTestSpan{
				{0, 20, "b"},
				{0, 10, "on red"},
				{5, 20, "i"},
			},
		},
		{
			"[b]Welcome to Textual[/b]\n\nI must not fear",
			"Welcome to Textual\n\nI must not fear",
			[]markupTestSpan{{0, 18, "b"}},
		},
		{
			"[$accent]Hello",
			"Hello",
			[]markupTestSpan{{0, 5, "$accent"}},
		},
		{
			"[on red @click=app.bell]Click me",
			"Click me",
			[]markupTestSpan{{0, 8, "on red @click=app.bell"}},
		},
		{
			"[on red @click=app.bell]Click me[/on red @click=]",
			"Click me",
			[]markupTestSpan{{0, 8, "on red @click=app.bell"}},
		},
		{
			"[#ff0000]Hello, [#ffffff]world!\nMy work here is done.",
			"Hello, world!\nMy work here is done.",
			[]markupTestSpan{
				{0, 35, "#ff0000"},
				{7, 35, "#ffffff"},
			},
		},
		{
			"[blue][green][red]R[/red]G[/green]B[/blue]",
			"RGB",
			[]markupTestSpan{
				{0, 3, "blue"},
				{0, 2, "green"},
				{0, 1, "red"},
			},
		},
		{
			"[red][blue]X[/blue][/red]",
			"X",
			[]markupTestSpan{
				{0, 1, "red"},
				{0, 1, "blue"},
			},
		},
		{
			"[red][blue]X[/red][/blue]",
			"X",
			[]markupTestSpan{
				{0, 1, "blue"},
				{0, 1, "red"},
			},
		},
		{
			"[red][blue]X[/red]",
			"X",
			[]markupTestSpan{
				{0, 1, "blue"},
				{0, 1, "red"},
			},
		},
		{
			"[red][blue]X",
			"X",
			[]markupTestSpan{
				{0, 1, "red"},
				{0, 1, "blue"},
			},
		},
		{"[bold][/bold]", "", nil},
		{"[bold][/]", "", nil},
		{"[bold]", "", nil},
		{"[red][green][/red]", "", nil},
		// Escaped brackets are literal text.
		{`a\[b] c`, `a[b] c`, nil},
		{`\[red]x`, `[red]x`, nil},
		// Unclosed tag at EOF.
		{"foo[bar", "foo[bar", nil},
		// Blank tags.
		{"a[ ]b", "a[ ]b", nil},
	}
	for _, test := range tests {
		content, err := ToContent(test.markup, "", nil)
		if err != nil {
			t.Errorf("ToContent(%q) unexpected error: %v", test.markup, err)
			continue
		}
		markupTestCheckContent(t, test.markup, content, test.text, test.spans)
	}
}

func TestToContentBaseStyle(t *testing.T) {
	content, err := ToContent("[bold]Hello[/]", "red on blue", nil)
	if err != nil {
		t.Fatalf("ToContent error: %v", err)
	}
	if content.Plain() != "Hello" {
		t.Fatalf("plain = %q", content.Plain())
	}
	spans := content.Spans()
	if len(spans) != 2 {
		t.Fatalf("spans = %v", spans)
	}
	if spans[0].Start != 0 || spans[0].End != 5 || spans[0].Style != "red on blue" {
		t.Errorf("base span = %+v", spans[0])
	}
	if spans[1].Start != 0 || spans[1].End != 5 || spans[1].Style != "bold" {
		t.Errorf("inner span = %+v", spans[1])
	}

	// A null Style is falsy and adds no base span.
	nullContent, err := ToContent("Hello", NullStyle, nil)
	if err != nil {
		t.Fatalf("ToContent error: %v", err)
	}
	if len(nullContent.Spans()) != 0 {
		t.Errorf("null style added spans: %v", nullContent.Spans())
	}

	// A non-null Style adds a Style-valued span.
	style, err := ParseStyle("bold")
	if err != nil {
		t.Fatalf("ParseStyle error: %v", err)
	}
	styledContent, err := ToContent("Hello", style, nil)
	if err != nil {
		t.Fatalf("ToContent error: %v", err)
	}
	styledSpans := styledContent.Spans()
	if len(styledSpans) != 1 {
		t.Fatalf("styled spans = %v", styledSpans)
	}
	if got, ok := styledSpans[0].Style.(Style); !ok || !got.Equal(style) {
		t.Errorf("styled span style = %#v, want %#v", styledSpans[0].Style, style)
	}
}

func TestToContentErrors(t *testing.T) {
	tests := []struct {
		markup  string
		message string
	}{
		{"[foo]foo[/bar]", "closing tag '[/bar]' does not match any open tag"},
		{"foo[/]", "auto closing tag ('[/]') has nothing to close"},
		{"[bold]foo", ""}, // unclosed tags are allowed (EOF closes them)
	}
	for _, test := range tests {
		_, err := ToContent(test.markup, "", nil)
		if test.message == "" {
			if err != nil {
				t.Errorf("ToContent(%q) unexpected error: %v", test.markup, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("ToContent(%q) expected error", test.markup)
			continue
		}
		var markupErr *MarkupError
		if !errors.As(err, &markupErr) {
			t.Errorf("ToContent(%q) error type = %T, want *MarkupError", test.markup, err)
		}
		if err.Error() != test.message {
			t.Errorf("ToContent(%q) error = %q, want %q", test.markup, err.Error(), test.message)
		}
	}
}

func TestToContentTemplateVariables(t *testing.T) {
	tests := []struct {
		markup    string
		variables map[string]any
		text      string
		spans     []markupTestSpan
	}{
		{
			"Hello $name",
			map[string]any{"name": "Will"},
			"Hello Will",
			nil,
		},
		{
			"Hello [bold]$name[/bold]",
			map[string]any{"name": "Will"},
			"Hello Will",
			[]markupTestSpan{{6, 10, "bold"}},
		},
		{
			"Hello [link='$name']$name[/link]",
			map[string]any{"name": "Will"},
			"Hello Will",
			[]markupTestSpan{{6, 10, "link='$name'"}},
		},
		{
			"${name} and $missing and $$5",
			map[string]any{"name": 42},
			"42 and $missing and $5",
			nil,
		},
	}
	for _, test := range tests {
		content, err := ToContent(test.markup, "", test.variables)
		if err != nil {
			t.Errorf("ToContent(%q) error: %v", test.markup, err)
			continue
		}
		markupTestCheckContent(t, test.markup, content, test.text, test.spans)
	}
}

func TestEscapeMarkup(t *testing.T) {
	tests := []struct{ input, want string }{
		{"[bold]x", `\[bold]x`},
		{`\[bold]`, `\\\[bold]`},
		{`\\[red]`, `\\\\\[red]`},
		{`abc\`, `abc\\`},
		{"[0]", "[0]"},
		{"[", "["},
		{"a[b", "a[b"},
		{"[foo", "[foo"},
		{`\[b]`, `\\\[b]`},
	}
	for _, test := range tests {
		if got := EscapeMarkup(test.input); got != test.want {
			t.Errorf("EscapeMarkup(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestParseStyleMarkup(t *testing.T) {
	bold := true
	falseValue := false
	color := txcolor.NewColor(10, 20, 30)
	halfColor := txcolor.NewColorAlpha(10, 20, 30, 0.5)
	red := txcolor.NewColor(255, 0, 0)
	blue := txcolor.NewColor(0, 0, 255)
	tests := []struct {
		text string
		want Style
	}{
		{"", Style{}},
		{"b", Style{Bold: &bold}},
		{"i", Style{Italic: &bold}},
		{"u", Style{Underline: &bold}},
		{"r", Style{Reverse: &bold}},
		{"bold", Style{Bold: &bold}},
		{"italic", Style{Italic: &bold}},
		{"underline", Style{Underline: &bold}},
		{"reverse", Style{Reverse: &bold}},
		{"bold italic", Style{Bold: &bold, Italic: &bold}},
		{"not bold italic", Style{Bold: &falseValue, Italic: &bold}},
		{"bold not italic", Style{Bold: &bold, Italic: &falseValue}},
		{"rgb(10, 20, 30)", Style{Foreground: &color}},
		{"rgba(10, 20, 30, 0.5)", Style{Foreground: &halfColor}},
		{"rgb(10, 20, 30) 50%", Style{Foreground: &halfColor}},
		{"on rgb(10, 20, 30)", Style{Background: &color}},
		{"on rgb(10, 20, 30) 50%", Style{Background: &halfColor}},
		{"@click=app.bell", Style{Meta: map[string]any{"@click": "app.bell"}}},
		{"@click='app.bell'", Style{Meta: map[string]any{"@click": "app.bell"}}},
		{`@click="app.bell"`, Style{Meta: map[string]any{"@click": "app.bell"}}},
		{"@click=app.bell()", Style{Meta: map[string]any{"@click": "app.bell()"}}},
		{"@click=app.notify('hello')", Style{Meta: map[string]any{"@click": "app.notify('hello')"}}},
		{"@click=app.notify('hello [World]!')", Style{Meta: map[string]any{"@click": "app.notify('hello [World]!')"}}},
		{"@click=app.notify('hello') bold", Style{Bold: &bold, Meta: map[string]any{"@click": "app.notify('hello')"}}},
		// Reset of the tokenizer expectation after a meta value.
		{"@click=app.bell() bold", Style{Bold: &bold, Meta: map[string]any{"@click": "app.bell()"}}},
		{"@click=x red", Style{Foreground: &red, Meta: map[string]any{"@click": "x"}}},
		{"bold @click=app.notify('hello [World]!')", Style{Bold: &bold, Meta: map[string]any{"@click": "app.notify('hello [World]!')"}}},
		// Style abbreviations.
		{"uu b d i u r s", Style{Bold: &bold, Dim: &bold, Italic: &bold, Underline: &bold, Underline2: &bold, Reverse: &bold, Strike: &bold}},
		{"not underline2", Style{Underline2: &falseValue}},
		// Links.
		{"link", Style{Link: markupTestStringPtr("")}},
		{"link='http://x'", Style{Link: markupTestStringPtr("http://x")}},
		{`link="http://x"`, Style{Link: markupTestStringPtr("http://x")}},
		{"red on blue bold", Style{Foreground: &red, Background: &blue, Bold: &bold}},
	}
	for _, test := range tests {
		got, err := ParseStyle(test.text)
		if err != nil {
			t.Errorf("ParseStyle(%q) error: %v", test.text, err)
			continue
		}
		if !got.Equal(test.want) {
			t.Errorf("ParseStyle(%q) = %#v, want %#v", test.text, got, test.want)
		}
	}
}

func markupTestStringPtr(value string) *string { return &value }

func TestParseStyleAutoAndVariables(t *testing.T) {
	auto := txcolor.Automatic()
	got, err := ParseStyle("auto")
	if err != nil {
		t.Fatalf("ParseStyle(auto) error: %v", err)
	}
	if got.Foreground == nil || !got.Foreground.Auto || got.Foreground.A != 1 {
		t.Errorf("ParseStyle(auto).Foreground = %#v", got.Foreground)
	}

	got, err = ParseStyle("auto 50%")
	if err != nil {
		t.Fatalf("ParseStyle(auto 50%%) error: %v", err)
	}
	if got.Foreground == nil || !got.Foreground.Auto || got.Foreground.A != 0.5 {
		t.Errorf("ParseStyle(auto 50%%).Foreground = %#v", got.Foreground)
	}
	_ = auto

	got, err = ParseStyle("on auto")
	if err != nil {
		t.Fatalf("ParseStyle(on auto) error: %v", err)
	}
	if got.Background == nil || !got.Background.Auto {
		t.Errorf("ParseStyle(on auto).Background = %#v", got.Background)
	}

	variables := map[string]string{"primary": "red", "bg": "#010203"}
	got, err = ParseStyle("$primary 50%", variables)
	if err != nil {
		t.Fatalf("ParseStyle($primary) error: %v", err)
	}
	if got.Foreground == nil || got.Foreground.R != 255 || got.Foreground.A != 0.5 {
		t.Errorf("ParseStyle($primary 50%%) = %#v", got.Foreground)
	}

	got, err = ParseStyle("on $bg", variables)
	if err != nil {
		t.Fatalf("ParseStyle(on $bg) error: %v", err)
	}
	if got.Background == nil || got.Background.R != 1 || got.Background.G != 2 || got.Background.B != 3 {
		t.Errorf("ParseStyle(on $bg) = %#v", got.Background)
	}

	if _, err := ParseStyle("$undefined"); err == nil {
		t.Errorf("ParseStyle($undefined) expected error")
	}
}

func TestStyleTokenizerTokens(t *testing.T) {
	stream := newStyleTokenStream("bold red on blue", txcsstypes.CSSLocation{Path: "inline style"})
	var names []string
	for {
		token, ok, err := stream.Next()
		if err != nil {
			t.Fatalf("tokenize error: %v", err)
		}
		if !ok {
			break
		}
		names = append(names, token.Name+":"+token.Value)
	}
	want := []string{"token:bold", "whitespace: ", "token:red", "whitespace: ", "token:on", "whitespace: ", "token:blue", "eof:"}
	if len(names) != len(want) {
		t.Fatalf("tokens = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("token[%d] = %q, want %q", i, names[i], want[i])
		}
	}
}

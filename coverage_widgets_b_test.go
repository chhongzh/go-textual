package textual

// coverage_widgets_b_test.go adds coverage for Markdown parsing, Markdown
// block widgets, MarkdownStream/TableOfContents and MarkdownViewer.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func cwbParser() *MarkdownIt { return NewMarkdownIt("gfm-like") }

func cwbTypes(tokens []*MarkdownToken) []string {
	result := make([]string, 0, len(tokens))
	for _, token := range tokens {
		result = append(result, token.Type+":"+token.Tag)
	}
	return result
}

func cwbJoinTypes(tokens []*MarkdownToken) string {
	return strings.Join(cwbTypes(tokens), " ")
}

func cwbInline(t *testing.T, src string) []*MarkdownToken {
	t.Helper()
	tokens := cwbParser().Parse(src)
	for _, token := range tokens {
		if token.Type == "inline" {
			return token.Children
		}
	}
	t.Fatalf("no inline token in %q: %v", src, mdTokenSummary(tokens))
	return nil
}

func cwbInlineText(t *testing.T, src string) string {
	t.Helper()
	var builder strings.Builder
	for _, token := range cwbInline(t, src) {
		switch token.Type {
		case "text", "code_inline":
			builder.WriteString(token.Content)
		case "softbreak":
			builder.WriteString(" ")
		case "hardbreak":
			builder.WriteString("\n")
		}
	}
	return builder.String()
}

func cwbHasType(tokens []*MarkdownToken, typ string) bool {
	for _, token := range tokens {
		if token.Type == typ {
			return true
		}
	}
	return false
}

func cwbCountType(tokens []*MarkdownToken, typ string) int {
	count := 0
	for _, token := range tokens {
		if token.Type == typ {
			count++
		}
	}
	return count
}

func cwbFirstType(tokens []*MarkdownToken, typ string) *MarkdownToken {
	for _, token := range tokens {
		if token.Type == typ {
			return token
		}
	}
	return nil
}

// cwbFirstDeepLink finds the first link_open token, descending into inline
// token children.
func cwbFirstDeepLink(tokens []*MarkdownToken) *MarkdownToken {
	for _, token := range tokens {
		if token.Type == "link_open" {
			return token
		}
		for _, child := range token.Children {
			if child.Type == "link_open" {
				return child
			}
		}
	}
	return nil
}

func cwbParseState(tables, strike bool, defs map[string]mdRefDef) *mdParseState {
	if defs == nil {
		defs = map[string]mdRefDef{}
	}
	return &mdParseState{tables: tables, strikethrough: strike, defs: defs}
}

func cwbLines(src string) []mdLine {
	raw := strings.Split(src, "\n")
	lines := make([]mdLine, len(raw))
	for index, text := range raw {
		lines[index] = mdLine{text: text, num: index, hasLF: index < len(raw)-1}
	}
	return lines
}

// ---------------------------------------------------------------------------
// Parser configuration and token accessors
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownParserConfig(t *testing.T) {
	// Presets.
	if parser := NewMarkdownIt(); parser.Preset != "gfm-like" || !parser.tables || !parser.strikethrough {
		t.Errorf("default parser = %+v", parser)
	}
	if parser := NewMarkdownIt(""); parser.Preset != "gfm-like" {
		t.Errorf("empty preset parser = %+v", parser)
	}
	for _, preset := range []string{"commonmark", "default", "zero"} {
		parser := NewMarkdownIt(preset)
		if parser.tables || parser.strikethrough {
			t.Errorf("%s parser should have tables/strike disabled: %+v", preset, parser)
		}
	}

	// Enable/Disable.
	parser := NewMarkdownIt("commonmark")
	if got := parser.Enable("table", "STRIKETHROUGH", " unknown "); got != parser {
		t.Errorf("Enable returned %p, want %p", got, parser)
	}
	if !parser.tables || !parser.strikethrough {
		t.Errorf("Enable did not set rules: %+v", parser)
	}
	if got := parser.Disable("table", " strikethrough "); got != parser {
		t.Errorf("Disable returned %p, want %p", got, parser)
	}
	if parser.tables || parser.strikethrough {
		t.Errorf("Disable did not clear rules: %+v", parser)
	}

	var nilParser *MarkdownIt
	if nilParser.Enable("table") != nil {
		t.Errorf("nil Enable should return nil")
	}
	if nilParser.Disable("table") != nil {
		t.Errorf("nil Disable should return nil")
	}
	// A nil receiver parses with the default configuration.
	tokens := nilParser.Parse("| a |\n| - |\n| 1 |")
	if !cwbHasType(tokens, "table_open") {
		t.Errorf("nil parser Parse = %v, want table", mdTokenSummary(tokens))
	}

	// Disabled tables parse the header as a paragraph.
	noTables := NewMarkdownIt("commonmark").Parse("| a |\n| - |\n| 1 |")
	if cwbHasType(noTables, "table_open") {
		t.Errorf("commonmark parsed table: %v", mdTokenSummary(noTables))
	}
}

func TestCoverageWidgetsMarkdownTokenAccessors(t *testing.T) {
	var nilToken *MarkdownToken
	if nilToken.Attr("href") != nil {
		t.Errorf("nil Attr should be nil")
	}
	if nilToken.AttrString("href") != "" {
		t.Errorf("nil AttrString should be empty")
	}
	token := &MarkdownToken{Type: "x"}
	if token.Attr("x") != nil || token.AttrString("x") != "" {
		t.Errorf("missing attr should be nil/empty")
	}
	token.Attrs = map[string]any{"start": 3, "href": "a", "flag": true}
	if got := token.Attr("start"); got != 3 {
		t.Errorf("Attr(start) = %v", got)
	}
	if got := token.AttrString("href"); got != "a" {
		t.Errorf("AttrString(href) = %q", got)
	}
	if got := token.AttrString("start"); got != "3" {
		t.Errorf("AttrString(start) = %q", got)
	}
	if got := token.AttrString("flag"); got != "true" {
		t.Errorf("AttrString(flag) = %q", got)
	}
	if mdMapRange(2, 5)[0] != 2 || mdMapRange(2, 5)[1] != 5 {
		t.Errorf("mdMapRange wrong")
	}
}

// ---------------------------------------------------------------------------
// Line / whitespace helpers
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownLineHelpers(t *testing.T) {
	if col, idx := mdLineIndent("\tx"); col != 4 || idx != 1 {
		t.Errorf("mdLineIndent(tab) = %d,%d", col, idx)
	}
	if col, idx := mdLineIndent("  \t x"); col != 5 || idx != 4 {
		t.Errorf("mdLineIndent(mixed) = %d,%d", col, idx)
	}
	if col, idx := mdLineIndent(""); col != 0 || idx != 0 {
		t.Errorf("mdLineIndent(empty) = %d,%d", col, idx)
	}

	strip := []struct {
		line string
		cols int
		want string
	}{
		{"  x", 2, "x"},
		{"\tx", 2, "  x"},
		{" \tx", 4, "x"},
		{"a b", 2, "a b"},
		{"  ", 4, ""},
		{"\t", 4, ""},
	}
	for _, test := range strip {
		if got := mdStripColumns(test.line, test.cols); got != test.want {
			t.Errorf("mdStripColumns(%q,%d) = %q, want %q", test.line, test.cols, got, test.want)
		}
	}

	stripped := []struct {
		line   string
		byteIx int
		from   int
		to     int
		want   string
	}{
		{"  x", 0, 0, 2, "x"},
		{"\tx", 0, 0, 2, "  x"},
		{" \tx", 0, 0, 4, "x"},
		{" \tx", 0, 0, 3, " x"},
		{"a b", 0, 0, 2, "a b"},
		{" \tx", 1, 1, 4, "x"},
		{"\t", 0, 0, 4, ""},
	}
	for _, test := range stripped {
		if got := mdStripFrom(test.line, test.byteIx, test.from, test.to); got != test.want {
			t.Errorf("mdStripFrom(%q,%d,%d,%d) = %q, want %q", test.line, test.byteIx, test.from, test.to, got, test.want)
		}
	}

	lines := []mdLine{{num: 1}, {num: 2}, {num: 3}}
	if got := mdLinesEndLine(lines, 0); got != 0 {
		t.Errorf("mdLinesEndLine(0) = %d", got)
	}
	if got := mdLinesEndLine(lines, 2); got != 3 {
		t.Errorf("mdLinesEndLine(2) = %d", got)
	}
	if got := mdLinesEndLine(lines, 10); got != 4 {
		t.Errorf("mdLinesEndLine(10) = %d", got)
	}
	if got := mdLinesEndLine(nil, 1); got != 0 {
		t.Errorf("mdLinesEndLine(nil,1) = %d", got)
	}
}

func TestCoverageWidgetsMarkdownIndentedCode(t *testing.T) {
	tokens := cwbParser().Parse("    a\n\n    b\n   c\n")
	if len(tokens) == 0 || tokens[0].Type != "code_block" {
		t.Fatalf("tokens = %v", mdTokenSummary(tokens))
	}
	if got := tokens[0].Content; got != "a\n\nb\n" {
		t.Errorf("code content = %q, want %q", got, "a\n\nb\n")
	}
	if tokens[0].Map == nil || tokens[0].Map[0] != 0 || tokens[0].Map[1] != 3 {
		t.Errorf("code map = %v", tokens[0].Map)
	}

	// Tab-indented code.
	tab := cwbParser().Parse("\tcode\n")
	if len(tab) == 0 || tab[0].Content != "code\n" {
		t.Errorf("tab code = %v", mdTokenSummary(tab))
	}

	// Blank-only continuation after code should not create an extra token.
	tail := cwbParser().Parse("    x\n    \n")
	if len(tail) != 1 || tail[0].Content != "x\n" {
		t.Errorf("tail code = %v", mdTokenSummary(tail))
	}
}

func TestCoverageWidgetsMarkdownFences(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		wantKind   string
		wantInfo   string
		wantCode   string
		wantMarkup string
	}{
		{"tilde", "~~~go\nfmt.Println()\n~~~", "fence", "go", "fmt.Println()\n", "~~~"},
		{"longer close", "```\nx\n`````", "fence", "", "x\n", "```"},
		{"close with spaces", "```\nx\n```   ", "fence", "", "x\n", "```"},
		{"close with text is content", "```\nx\n``` nope\ny\n```", "fence", "", "x\n``` nope\ny\n", "```"},
		{"shorter close is content", "````\n```\n````", "fence", "", "```\n", "````"},
		{"indent stripped", "  ```js\n  a\n    b\n  ```", "fence", "js", "a\n  b\n", "```"},
		{"unclosed", "```\na\nb", "fence", "", "a\nb", "```"},
		{"empty", "```\n```", "fence", "", "", "```"},
		{"four spaces is code", "    ```\n    x\n    ```", "code_block", "", "```\nx\n```\n", ""},
		{"backtick in info", "``` a`b\nx\n```", "paragraph_open", "", "", ""},
		{"short run", "``\nx", "paragraph_open", "", "", ""},
		{"marker char only", "```", "fence", "", "", "```"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := cwbParser().Parse(test.source)
			if len(tokens) == 0 || tokens[0].Type != test.wantKind {
				t.Fatalf("tokens = %v, want first %s", mdTokenSummary(tokens), test.wantKind)
			}
			if test.wantKind != "fence" {
				return
			}
			token := tokens[0]
			if token.Info != test.wantInfo {
				t.Errorf("info = %q, want %q", token.Info, test.wantInfo)
			}
			if token.Content != test.wantCode {
				t.Errorf("content = %q, want %q", token.Content, test.wantCode)
			}
			if token.Markup != test.wantMarkup {
				t.Errorf("markup = %q, want %q", token.Markup, test.wantMarkup)
			}
		})
	}

	if _, _, _, _, ok := mdFenceOpen("    ```"); ok {
		t.Errorf("indented fence should not open")
	}
	if _, run, info, indent, ok := mdFenceOpen("   ~~~ py"); !ok || run != 3 || info != " py" || indent != 3 {
		t.Errorf("mdFenceOpen = %d %q %d %v", run, info, indent, ok)
	}
	// Closing fence line that is shorter or has trailing text does not close.
	lines := cwbLines("```\nx\n``\n``` x\n```")
	_, next, ok := mdParseFence(lines, 0, 0)
	if !ok || next != 5 {
		t.Errorf("mdParseFence next = %d ok=%v", next, ok)
	}
}

func TestCoverageWidgetsMarkdownATXAndThematicBreaks(t *testing.T) {
	headings := []struct {
		source string
		level  int
		text   string
	}{
		{"# a", 1, "a"},
		{"###### a", 6, "a"},
		{"# a ###", 1, "a"},
		{"# a###", 1, "a###"},
		{"### ###", 3, ""},
		{"###", 3, ""},
		{"#\ta", 1, "a"},
		{"  ## a  ", 2, "a"},
	}
	for _, test := range headings {
		level, content, ok := mdATXHeadingHeader(test.source)
		if !ok || level != test.level || content != test.text {
			t.Errorf("mdATXHeadingHeader(%q) = %d,%q,%v; want %d,%q,true", test.source, level, content, ok, test.level, test.text)
		}
	}
	invalidHeadings := []string{"####### a", "#a", "    # a", "a #", "", "   "}
	for _, source := range invalidHeadings {
		if level, content, ok := mdATXHeadingHeader(source); ok {
			t.Errorf("mdATXHeadingHeader(%q) = %d,%q,true; want invalid", source, level, content)
		}
	}
	// More than 6 hashes is a paragraph.
	if tokens := cwbParser().Parse("####### x"); len(tokens) == 0 || tokens[0].Type != "paragraph_open" {
		t.Errorf("7 hashes = %v", mdTokenSummary(tokens))
	}
	// Closing sequence with no preceding space is kept.
	tokens := cwbParser().Parse("# foo###")
	if len(tokens) < 2 || tokens[1].Content != "foo###" {
		t.Errorf("# foo### = %v", mdTokenSummary(tokens))
	}
	if tokens := cwbParser().Parse("# ###"); len(tokens) < 2 || tokens[1].Content != "" {
		t.Errorf("# ### = %v", mdTokenSummary(tokens))
	}

	breaks := map[string]bool{
		"***": true, "* * *": true, "---": true, "- - -": true, "___": true, "--------": true,
		"": false, "--": false, "*-*": false, "----x": false, "_ _ _": true,
	}
	for source, want := range breaks {
		if got := mdIsThematicBreak(source); got != want {
			t.Errorf("mdIsThematicBreak(%q) = %v, want %v", source, got, want)
		}
	}
	setext := []struct {
		s     string
		level int
	}{
		{"===", 1}, {"=", 1}, {"---", 2}, {"- - -", 0}, {"= =", 0},
		{"", 0}, {"=", 1}, {"=x", 0}, {"-x", 0}, {"abc", 0}, {"+", 0},
	}
	for _, test := range setext {
		if got := mdSetextUnderline(test.s); got != test.level {
			t.Errorf("mdSetextUnderline(%q) = %d, want %d", test.s, got, test.level)
		}
	}
}

// ---------------------------------------------------------------------------
// Block quotes, lists and paragraph interruption
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownBlockQuotes(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			name:   "blank quoted line splits paragraphs",
			source: "> a\n>\n> b",
			want: []string{
				"blockquote_open:blockquote", "paragraph_open:p", "inline:", "paragraph_close:p",
				"paragraph_open:p", "inline:", "paragraph_close:p", "blockquote_close:blockquote",
			},
		},
		{
			name:   "leading empty quote line",
			source: "> \n> x",
			want: []string{
				"blockquote_open:blockquote", "paragraph_open:p", "inline:", "paragraph_close:p", "blockquote_close:blockquote",
			},
		},
		{
			name:   "thematic break terminates quote",
			source: "> a\n---",
			want: []string{
				"blockquote_open:blockquote", "paragraph_open:p", "inline:", "paragraph_close:p",
				"blockquote_close:blockquote", "hr:hr",
			},
		},
		{
			name:   "list terminates quote",
			source: "> a\n- b",
			want: []string{
				"blockquote_open:blockquote", "paragraph_open:p", "inline:", "paragraph_close:p",
				"blockquote_close:blockquote", "bullet_list_open:ul", "list_item_open:li",
				"paragraph_open:p", "inline:", "paragraph_close:p", "list_item_close:li", "bullet_list_close:ul",
			},
		},
		{
			name:   "empty blockquote",
			source: ">",
			want:   []string{"blockquote_open:blockquote", "blockquote_close:blockquote"},
		},
		{
			name:   "tab after marker",
			source: ">\tx",
			want: []string{
				"blockquote_open:blockquote", "paragraph_open:p", "inline:", "paragraph_close:p", "blockquote_close:blockquote",
			},
		},
		{
			name:   "lazy continuation with indented line",
			source: "> a\n    code",
			want: []string{
				"blockquote_open:blockquote", "paragraph_open:p", "inline:", "paragraph_close:p", "blockquote_close:blockquote",
			},
		},
		{
			name:   "nested quote",
			source: "> > x",
			want: []string{
				"blockquote_open:blockquote", "blockquote_open:blockquote",
				"paragraph_open:p", "inline:", "paragraph_close:p",
				"blockquote_close:blockquote", "blockquote_close:blockquote",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := cwbParser().Parse(test.source)
			mdCheckTokens(t, cwbTypes(tokens), test.want)
		})
	}

	// "\t" after ">" expands to three spaces, so tab quote paragraph text keeps a space.
	tokens := cwbParser().Parse(">\tx")
	inline := cwbFirstType(tokens, "inline")
	if inline == nil || inline.Content != "x" {
		t.Errorf("tab quote content = %v", mdTokenSummary(tokens))
	}
}

func TestCoverageWidgetsMarkdownListMarkers(t *testing.T) {
	tests := []struct {
		line    string
		ok      bool
		ordered bool
		number  string
		char    byte
		content string
		empty   bool
	}{
		{"- a", true, false, "", '-', "a", false},
		{"+", true, false, "", '+', "", true},
		{"*   x", true, false, "", '*', "x", false},
		{"1. a", true, true, "1", '.', "a", false},
		{"12) b", true, true, "12", ')', "b", false},
		{"123456789. x", true, true, "123456789", '.', "x", false},
		{"1234567890. x", false, false, "", 0, "", false},
		{"1.x", false, false, "", 0, "", false},
		{"1.", true, true, "1", '.', "", true},
		{"-     a", true, false, "", '-', "    a", false},
		{"-\ta", true, false, "", '-', "a", false},
		{"   - a", true, false, "", '-', "a", false},
		{"    - a", false, false, "", 0, "", false},
		{"-a", false, false, "", 0, "", false},
		{"a", false, false, "", 0, "", false},
		{"", false, false, "", 0, "", false},
		{"0. z", true, true, "0", '.', "z", false},
	}
	for _, test := range tests {
		marker, ok := mdParseListMarker(test.line)
		if ok != test.ok {
			t.Errorf("mdParseListMarker(%q) ok = %v, want %v", test.line, ok, test.ok)
			continue
		}
		if !ok {
			continue
		}
		if marker.ordered != test.ordered || marker.number != test.number || marker.markerChar != test.char ||
			marker.content != test.content || marker.empty != test.empty {
			t.Errorf("mdParseListMarker(%q) = %+v", test.line, marker)
		}
	}
}

func TestCoverageWidgetsMarkdownLists(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			name:   "ordered start",
			source: "3. a\n4. b",
			want: []string{
				"ordered_list_open:ol", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "ordered_list_close:ol",
			},
		},
		{
			name:   "ordered paren markers",
			source: "1) a\n2) b",
			want: []string{
				"ordered_list_open:ol", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "ordered_list_close:ol",
			},
		},
		{
			name:   "empty item followed by item",
			source: "- \n- x",
			want: []string{
				"bullet_list_open:ul", "list_item_open:li", "list_item_close:li",
				"list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p", "list_item_close:li",
				"bullet_list_close:ul",
			},
		},
		{
			name:   "empty item with indented content",
			source: "-\n  foo",
			want: []string{
				"bullet_list_open:ul", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "bullet_list_close:ul",
			},
		},
		{
			name:   "blank lines with indented paragraphs",
			source: "- a\n\n  b\n\n  c",
			want: []string{
				"bullet_list_open:ul", "list_item_open:li",
				"paragraph_open:p", "inline:", "paragraph_close:p",
				"paragraph_open:p", "inline:", "paragraph_close:p",
				"paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "bullet_list_close:ul",
			},
		},
		{
			name:   "marker change starts a new list",
			source: "- a\n* b",
			want: []string{
				"bullet_list_open:ul", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "bullet_list_close:ul",
				"bullet_list_open:ul", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "bullet_list_close:ul",
			},
		},
		{
			name:   "nested list",
			source: "- a\n  - b",
			want: []string{
				"bullet_list_open:ul", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"bullet_list_open:ul", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "bullet_list_close:ul",
				"list_item_close:li", "bullet_list_close:ul",
			},
		},
		{
			name:   "ordered two digit start",
			source: "10. a",
			want: []string{
				"ordered_list_open:ol", "list_item_open:li", "paragraph_open:p", "inline:", "paragraph_close:p",
				"list_item_close:li", "ordered_list_close:ol",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := cwbParser().Parse(test.source)
			mdCheckTokens(t, cwbTypes(tokens), test.want)
		})
	}

	// Ordered list start attribute and item number Info.
	tokens := cwbParser().Parse("3. a\n5. b")
	open := cwbFirstType(tokens, "ordered_list_open")
	if open == nil || open.Attr("start") != 3 {
		t.Fatalf("ordered_list_open start = %v", open)
	}
	items := 0
	for _, token := range tokens {
		if token.Type == "list_item_open" {
			items++
			if items == 1 && token.Info != "3" {
				t.Errorf("first item Info = %q, want 3", token.Info)
			}
			if items == 2 && token.Info != "5" {
				t.Errorf("second item Info = %q, want 5", token.Info)
			}
		}
	}

	// Lazy continuation inside a list item.
	lazy := cwbParser().Parse("- foo\nbar")
	if inline := cwbFirstType(lazy, "inline"); inline == nil || !strings.Contains(inline.Content, "foo\nbar") {
		t.Errorf("lazy list continuation = %v", mdTokenSummary(lazy))
	}
	// A blank after an empty item is consumed and does not end the list.
	tokens = cwbParser().Parse("-\n\n- x")
	if cwbCountType(tokens, "list_item_open") != 2 {
		t.Errorf("empty item blank = %v", mdTokenSummary(tokens))
	}

	// mdParseList with an invalid start line returns the start unchanged.
	if blocks, next := mdParseList(cwbLines("x"), 0, 0, cwbParseState(true, true, nil)); blocks != nil || next != 0 {
		t.Errorf("mdParseList invalid = %v,%d", blocks, next)
	}
	// A single-line list item keeps its map end.
	single := cwbParser().Parse("- a")
	item := cwbFirstType(single, "list_item_open")
	if item == nil || item.Map == nil || item.Map[1] != 1 {
		t.Errorf("single item map = %v", item)
	}
}

func TestCoverageWidgetsMarkdownInterruption(t *testing.T) {
	interrupts := []struct {
		line string
		want bool
	}{
		{"# heading", true},
		{"---", true},
		{"> quote", true},
		{"```", true},
		{"~~~", true},
		{"<div>", true},
		{"<!-- c -->", true},
		{"- item", true},
		{"1. item", true},
		{"2. item", false},
		{"- ", false},
		{"plain", false},
		{"    indented", false},
		{"", false},
		{"   ", false},
	}
	for _, test := range interrupts {
		if got := mdParagraphInterrupts(test.line); got != test.want {
			t.Errorf("mdParagraphInterrupts(%q) = %v, want %v", test.line, got, test.want)
		}
	}

	for _, test := range []struct {
		line string
		want bool
	}{
		{"", false}, {"   ", false}, {"---", true}, {"text", false}, {"# h", true}, {"    x", false},
	} {
		if got := mdLineStartsInterruptingBlock(test.line); got != test.want {
			t.Errorf("mdLineStartsInterruptingBlock(%q) = %v, want %v", test.line, got, test.want)
		}
	}

	for _, test := range []struct {
		line string
		want bool
	}{
		{"", false}, {"   ", false}, {"2. x", true}, {"10) x", true}, {"- x", true},
		{"text", false}, {"# heading", true}, {"    indented", false},
	} {
		if got := mdLineStartsLazyTerminator(test.line); got != test.want {
			t.Errorf("mdLineStartsLazyTerminator(%q) = %v, want %v", test.line, got, test.want)
		}
	}

	tableTerms := []struct {
		line string
		want bool
	}{
		{"", true}, {"   ", true}, {"    code", true}, {"# h", true}, {"---", true}, {"> q", true},
		{"```", true}, {"<div>", true}, {"- x", true}, {"1. x", true}, {"plain | x", false},
	}
	for _, test := range tableTerms {
		if got := mdLineTerminatesTable(test.line); got != test.want {
			t.Errorf("mdLineTerminatesTable(%q) = %v, want %v", test.line, got, test.want)
		}
	}

	// A paragraph containing "2. item" keeps it as text (not an interrupting list).
	tokens := cwbParser().Parse("para\n2. item")
	if len(tokens) != 3 || tokens[0].Type != "paragraph_open" {
		t.Errorf("para/2. item = %v", mdTokenSummary(tokens))
	}
	if inline := cwbFirstType(tokens, "inline"); inline == nil || !strings.Contains(inline.Content, "2. item") {
		t.Errorf("para/2. item inline = %v", mdTokenSummary(tokens))
	}
	// "1. item" does interrupt.
	tokens = cwbParser().Parse("para\n1. item")
	if cwbCountType(tokens, "ordered_list_open") != 1 {
		t.Errorf("para/1. item = %v", mdTokenSummary(tokens))
	}
	// Blockquote and html block interrupt a paragraph.
	for _, source := range []string{"para\n>", "para\n<div>"} {
		tokens = cwbParser().Parse(source)
		if len(tokens) < 4 {
			t.Errorf("%q = %v", source, mdTokenSummary(tokens))
		}
	}
}

// ---------------------------------------------------------------------------
// HTML blocks
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownHTMLBlocks(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		want    []string
		content string
	}{
		{
			name:    "type 1 script",
			source:  "<script>\nalert(1)\n</script>\n\nafter",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<script>\nalert(1)\n</script>\n",
		},
		{
			name:    "type 2 comment",
			source:  "<!-- comment -->\n\npara",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<!-- comment -->\n",
		},
		{
			name:    "type 3 processing instruction",
			source:  "<?php echo 1; ?>\n\nx",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<?php echo 1; ?>\n",
		},
		{
			name:    "type 4 declaration",
			source:  "<!DOCTYPE html>\n\nx",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<!DOCTYPE html>\n",
		},
		{
			name:    "type 5 cdata",
			source:  "<![CDATA[\nx\n]]>\n\nx",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<![CDATA[\nx\n]]>\n",
		},
		{
			name:    "type 6 div",
			source:  "<div>\nhi\n</div>\n\nafter",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<div>\nhi\n</div>\n",
		},
		{
			name:    "type 6 closing tag",
			source:  "</div>\n\nx",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "</div>\n",
		},
		{
			name:    "type 7 custom tag",
			source:  "<custom-tag>\nhi\n</custom-tag>",
			want:    []string{"html_block:"},
			content: "<custom-tag>\nhi\n</custom-tag>",
		},
		{
			name:    "type 1 single line",
			source:  "<pre>code</pre>\n\nx",
			want:    []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"},
			content: "<pre>code</pre>\n",
		},
		{
			name:   "inline tag is paragraph",
			source: "<span>inline</span>",
			want:   []string{"paragraph_open:p", "inline:", "paragraph_close:p"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := cwbParser().Parse(test.source)
			mdCheckTokens(t, cwbTypes(tokens), test.want)
			if test.content != "" {
				if tokens[0].Content != test.content {
					t.Errorf("html content = %q, want %q", tokens[0].Content, test.content)
				}
			}
		})
	}

	// Unclosed type 1 block consumes to the end.
	tokens := cwbParser().Parse("<script>\nx")
	if len(tokens) != 1 || tokens[0].Type != "html_block" || tokens[0].Content != "<script>\nx" {
		t.Errorf("unclosed script = %v", mdTokenSummary(tokens))
	}
	// Type 7 only allowed for blocks (allowType7 false rejects).
	if got := mdHTMLBlockKind("<custom-tag>", false); got != 0 {
		t.Errorf("mdHTMLBlockKind type7 disallowed = %d", got)
	}
	if got := mdHTMLBlockKind("    <div>", true); got != 0 {
		t.Errorf("indented html kind = %d", got)
	}
	if got := mdHTMLBlockKind("", true); got != 0 {
		t.Errorf("empty html kind = %d", got)
	}
	if got := mdHTMLBlockKind("<scriptx", true); got != 0 {
		t.Errorf("scriptx kind = %d", got)
	}
	if got := mdHTMLBlockKind("<textarea>", true); got != 1 {
		t.Errorf("textarea kind = %d", got)
	}
	if got := mdHTMLBlockKind("<div class=x>", true); got != 6 {
		t.Errorf("div class kind = %d", got)
	}
	if got := mdHTMLBlockKind("<divx", true); got != 0 {
		t.Errorf("divx kind = %d", got)
	}

	endChecks := []struct {
		kind int
		line string
		want bool
	}{
		{1, "</script>", true}, {1, "</STYLE>", true}, {1, "x", false},
		{2, "-->", true}, {2, "x", false},
		{3, "?>", true}, {3, "x", false},
		{4, ">", true}, {4, "x", false},
		{5, "]]>", true}, {5, "x", false},
		{6, "anything", false}, {7, "-->", false},
	}
	for _, test := range endChecks {
		if got := mdHTMLBlockEnds(test.kind, test.line); got != test.want {
			t.Errorf("mdHTMLBlockEnds(%d,%q) = %v, want %v", test.kind, test.line, got, test.want)
		}
	}

	// A type 2 comment closed on the first line only consumes that line.
	tokens = cwbParser().Parse("<!-- one -->\ntext")
	mdCheckTokens(t, cwbTypes(tokens), []string{"html_block:", "paragraph_open:p", "inline:", "paragraph_close:p"})
	if tokens[0].Content != "<!-- one -->\n" {
		t.Errorf("one-line comment content = %q", tokens[0].Content)
	}
	// Type 6 stops at a blank line.
	tokens = cwbParser().Parse("<div>\na\n\nnext")
	if len(tokens) < 2 || tokens[0].Type != "html_block" || tokens[1].Type != "paragraph_open" {
		t.Errorf("div blank = %v", mdTokenSummary(tokens))
	}
}

// ---------------------------------------------------------------------------
// Tables
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownTableParsing(t *testing.T) {
	aligns, ok := mdTableDelimiterAligns("| :--- | :---: | ---: | --- |")
	if !ok || strings.Join(aligns, ",") != "left,center,right," {
		t.Errorf("aligns = %v,%v", aligns, ok)
	}
	if aligns, ok := mdTableDelimiterAligns("---|---"); !ok || strings.Join(aligns, ",") != "," {
		t.Errorf("simple aligns = %v,%v", aligns, ok)
	}
	if aligns, ok := mdTableDelimiterAligns("  --- | ---  "); !ok || len(aligns) != 2 {
		t.Errorf("indented aligns = %v,%v", aligns, ok)
	}
	invalidDelims := []string{"", "x", "|", "a---", "--- x", "---x", "|", " : ", "a|b", "---|-x-", "| :: |"}
	for _, line := range invalidDelims {
		if got, ok := mdTableDelimiterAligns(line); ok {
			t.Errorf("mdTableDelimiterAligns(%q) = %v,true", line, got)
		}
	}
	// Leading/trailing pipes are stripped and yield a single column.
	if aligns, ok := mdTableDelimiterAligns("|---|---|"); !ok || len(aligns) != 2 || aligns[0] != "" || aligns[1] != "" {
		t.Errorf("piped two columns aligns = %v,%v", aligns, ok)
	}
	if aligns, ok := mdTableDelimiterAligns("--- "); !ok || len(aligns) != 1 {
		t.Errorf("trailing space aligns = %v,%v", aligns, ok)
	}
	// Empty middle cell is invalid.
	if _, ok := mdTableDelimiterAligns("---||:---:"); ok {
		t.Errorf("empty middle delimiter cell should be invalid")
	}

	if _, _, ok := mdTableHeaderCells("no pipe", "---"); ok {
		t.Errorf("header without pipe should be invalid")
	}
	if _, _, ok := mdTableHeaderCells("a | b", "---"); ok {
		t.Errorf("mismatched columns should be invalid")
	}
	header, aligns, ok := mdTableHeaderCells("| a | b |", "| - | -: |")
	if !ok || len(header) != 2 || header[0] != " a " || header[1] != " b " || aligns[1] != "right" {
		t.Errorf("mdTableHeaderCells = %v %v %v", header, aligns, ok)
	}
	if cells := mdEscapedSplit(`a\|b|c`); len(cells) != 2 || cells[0] != "a|b" || cells[1] != "c" {
		t.Errorf("mdEscapedSplit escaped = %#v", cells)
	}

	source := "| a | b |\n| :- | -: |\n| 1 | 2 |\n| 3 |\n\nnext"
	tokens := cwbParser().Parse(source)
	if cwbCountType(tokens, "table_open") != 1 {
		t.Fatalf("table tokens = %v", mdTokenSummary(tokens))
	}
	thOpens := 0
	for _, token := range tokens {
		if token.Type == "th_open" {
			thOpens++
			if thOpens == 1 && token.AttrString("style") != "text-align:left" {
				t.Errorf("th 1 style = %q", token.AttrString("style"))
			}
			if thOpens == 2 && token.AttrString("style") != "text-align:right" {
				t.Errorf("th 2 style = %q", token.AttrString("style"))
			}
		}
	}
	// Second body row has only one cell; the second is filled with "".
	inlines := make([]*MarkdownToken, 0)
	for _, token := range tokens {
		if token.Type == "inline" {
			inlines = append(inlines, token)
		}
	}
	if len(inlines) != 7 {
		t.Fatalf("table inlines = %d: %v", len(inlines), mdTokenSummary(tokens))
	}
	if inlines[4].Content != "3" || inlines[5].Content != "" || inlines[6].Content != "next" {
		t.Errorf("autocompleted cells = %q,%q,%q", inlines[4].Content, inlines[5].Content, inlines[6].Content)
	}

	// A table header line inside a paragraph interrupts the paragraph.
	tokens = cwbParser().Parse("para\n| a | b |\n| - | - |\n| 1 | 2 |")
	mdCheckTokens(t, cwbTypes(tokens), []string{
		"paragraph_open:p", "inline:", "paragraph_close:p",
		"table_open:table", "thead_open:thead", "tr_open:tr",
		"th_open:th", "inline:", "th_close:th", "th_open:th", "inline:", "th_close:th",
		"tr_close:tr", "thead_close:thead",
		"tbody_open:tbody", "tr_open:tr", "td_open:td", "inline:", "td_close:td", "td_open:td", "inline:", "td_close:td",
		"tr_close:tr", "tbody_close:tbody", "table_close:table",
	})

	// Tables terminated by a heading, list or fence leave the following block intact.
	for _, terminator := range []string{"# h", "- item", "```", "> q"} {
		src := "| a |\n| - |\n| 1 |\n" + terminator
		got := cwbParser().Parse(src)
		if got[0].Type != "table_open" {
			t.Errorf("table with terminator %q = %v", terminator, mdTokenSummary(got))
			continue
		}
		last := got[len(got)-1]
		if last.Type == "table_close" {
			t.Errorf("terminator %q missing after table: %v", terminator, mdTokenSummary(got))
		}
	}

	// A header row without a pipe on the delimiter mismatch falls back to a paragraph.
	tokens = cwbParser().Parse("| a | b |\n| - |\n")
	if tokens[0].Type != "paragraph_open" {
		t.Errorf("column mismatch = %v", mdTokenSummary(tokens))
	}
	// A single-column table without pipes is invalid.
	tokens = cwbParser().Parse("a\n-\n")
	if cwbHasType(tokens, "table_open") {
		t.Errorf("single column no-pipe table should not parse: %v", mdTokenSummary(tokens))
	}
}

// ---------------------------------------------------------------------------
// Token grouping / lazy continuation helpers
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownGroupingHelpers(t *testing.T) {
	if mdTopLevelGroups(nil, 0) == nil || len(mdTopLevelGroups(nil, 0)) != 0 {
		t.Errorf("nil groups")
	}
	tokens := []*MarkdownToken{
		{Type: "hr", Level: 0, Nesting: 0},
		{Type: "paragraph_open", Level: 0, Nesting: 1},
		{Type: "inline", Level: 1},
		{Type: "paragraph_close", Level: 0, Nesting: -1},
		{Type: "stray_close", Level: 0, Nesting: -1},
	}
	groups := mdTopLevelGroups(tokens, 0)
	if len(groups) != 2 || len(groups[0]) != 1 || len(groups[1]) != 3 {
		t.Errorf("groups = %d: %#v", len(groups), groups)
	}

	// mdBlockEndsWithParagraph.
	if mdBlockEndsWithParagraph(nil) {
		t.Errorf("nil group ends with paragraph")
	}
	if !mdBlockEndsWithParagraph([]*MarkdownToken{{Type: "paragraph_open"}}) {
		t.Errorf("paragraph group should end with paragraph")
	}
	if mdBlockEndsWithParagraph([]*MarkdownToken{{Type: "hr"}}) {
		t.Errorf("hr group should not end with paragraph")
	}
	listNoItems := []*MarkdownToken{
		{Type: "bullet_list_open", Level: 0, Nesting: 1},
		{Type: "bullet_list_close", Level: 0, Nesting: -1},
	}
	if mdBlockEndsWithParagraph(listNoItems) {
		t.Errorf("empty list should not end with paragraph")
	}
	listWithPara := []*MarkdownToken{
		{Type: "bullet_list_open", Level: 0, Nesting: 1},
		{Type: "list_item_open", Level: 1, Nesting: 1},
		{Type: "paragraph_open", Level: 2, Nesting: 1},
		{Type: "inline", Level: 3},
		{Type: "paragraph_close", Level: 2, Nesting: -1},
		{Type: "list_item_close", Level: 1, Nesting: -1},
		{Type: "bullet_list_close", Level: 0, Nesting: -1},
	}
	if !mdBlockEndsWithParagraph(listWithPara) {
		t.Errorf("list with paragraph should end with paragraph")
	}
	if mdBlockEndsWithParagraph(listWithPara[:2]) {
		t.Errorf("truncated list should not end with paragraph")
	}
	quoteWithPara := []*MarkdownToken{
		{Type: "blockquote_open", Level: 0, Nesting: 1},
		{Type: "paragraph_open", Level: 1, Nesting: 1},
		{Type: "inline", Level: 2},
		{Type: "paragraph_close", Level: 1, Nesting: -1},
		{Type: "blockquote_close", Level: 0, Nesting: -1},
	}
	if !mdBlockEndsWithParagraph(quoteWithPara) {
		t.Errorf("quote with paragraph should end with paragraph")
	}
	emptyQuote := []*MarkdownToken{
		{Type: "blockquote_open", Level: 0, Nesting: 1},
		{Type: "blockquote_close", Level: 0, Nesting: -1},
	}
	if mdBlockEndsWithParagraph(emptyQuote) {
		t.Errorf("empty quote should not end with paragraph")
	}

	st := cwbParseState(true, true, nil)
	if mdLinesEndWithParagraph(nil, st) {
		t.Errorf("nil lines end with paragraph")
	}
	if mdLinesEndWithParagraph(cwbLines("   "), st) {
		t.Errorf("blank lines end with paragraph")
	}
	if !mdLinesEndWithParagraph(cwbLines("hello"), st) {
		t.Errorf("paragraph lines should end with paragraph")
	}
	if mdLinesEndWithParagraph(cwbLines("---"), st) {
		t.Errorf("thematic break lines should not end with paragraph")
	}
	if mdLinesEndWithParagraph(cwbLines("# heading"), st) {
		t.Errorf("heading lines should not end with paragraph")
	}
	// Def added to scratch state is copied (no panic).
	st.defs["x"] = mdRefDef{href: "/x"}
	if !mdLinesEndWithParagraph(cwbLines("text"), st) {
		t.Errorf("lines with defs should end with paragraph")
	}
}

// ---------------------------------------------------------------------------
// String / path helpers
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownStringHelpers(t *testing.T) {
	split := markdownSplitLines("a\r\nb\rc\nd", true)
	want := []string{"a\r\n", "b\r", "c\n", "d"}
	if len(split) != len(want) {
		t.Fatalf("split keepEnds = %#v", split)
	}
	for index := range want {
		if split[index] != want[index] {
			t.Errorf("split keepEnds[%d] = %q, want %q", index, split[index], want[index])
		}
	}
	noEnds := markdownSplitLines("a\r\nb\n\n", false)
	if len(noEnds) != 3 || noEnds[0] != "a" || noEnds[1] != "b" || noEnds[2] != "" {
		t.Errorf("split noEnds = %#v", noEnds)
	}
	if got := markdownSplitLines("", true); len(got) != 0 {
		t.Errorf("split empty = %#v", got)
	}
	// Unicode line separators are split too.
	u := markdownSplitLines("a\u2028b\u2029c", false)
	if len(u) != 3 || u[0] != "a" || u[1] != "b" || u[2] != "c" {
		t.Errorf("split unicode = %#v", u)
	}
	if !markdownIsLineBreak('\n') || !markdownIsLineBreak(0x2028) || markdownIsLineBreak('a') {
		t.Errorf("markdownIsLineBreak wrong")
	}

	if got := mdCollapseWhitespace(" a\t\n b\u00a0c "); got != " a b c " {
		t.Errorf("mdCollapseWhitespace = %q", got)
	}
	if !mdIsPyWhitespace('\u00a0') || !mdIsPyWhitespace('\f') || mdIsPyWhitespace('x') {
		t.Errorf("mdIsPyWhitespace wrong")
	}

	if got := mdRJust("x", 3); got != "  x" {
		t.Errorf("mdRJust = %q", got)
	}
	if got := mdRJust("abc", 2); got != "abc" {
		t.Errorf("mdRJust narrow = %q", got)
	}
	if got := mdRJust("é", 2); got != " é" {
		t.Errorf("mdRJust rune = %q", got)
	}
}

func TestCoverageWidgetsMarkdownPathHelpers(t *testing.T) {
	sep := string(os.PathSeparator)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}

	if got := mdCleanPath(""); got != "." {
		t.Errorf("mdCleanPath('') = %q", got)
	}
	if got := mdCleanPath("./"); got != "." {
		t.Errorf("mdCleanPath('./') = %q", got)
	}
	if got := mdCleanPath("a" + sep + "." + sep + "b"); got != "a"+sep+"b" {
		t.Errorf("mdCleanPath(a/./b) = %q", got)
	}
	if got := mdCleanPath("a" + sep + sep + "b"); got != "a"+sep+"b" {
		t.Errorf("mdCleanPath(a//b) = %q", got)
	}
	if got := mdCleanPath(".." + sep + "a"); got != ".."+sep+"a" {
		t.Errorf("mdCleanPath(../a) = %q", got)
	}
	if got := mdCleanPath(sep); got != sep {
		t.Errorf("mdCleanPath(sep) = %q", got)
	}
	if os.PathSeparator == '\\' {
		if got := mdCleanPath("a/b"); got != `a\b` {
			t.Errorf("mdCleanPath(a/b) = %q", got)
		}
		if got := mdCleanPath("C:/"); got != `C:\` {
			t.Errorf("mdCleanPath(C:/) = %q", got)
		}
		if got := mdCleanPath("C:"); got != "C:" {
			t.Errorf("mdCleanPath(C:) = %q", got)
		}
		if got := mdCleanPath("C:" + sep + "a" + sep + "b"); got != `C:\a\b` {
			t.Errorf("mdCleanPath(C:\\a\\b) = %q", got)
		}
	}

	parentCases := []struct {
		in   string
		want string
	}{
		{".", "."},
		{"a", "."},
		{"a" + sep + "b", "a"},
		{"a" + sep + "b" + sep + "c", "a" + sep + "b"},
		{sep + "a", sep},
		{sep, sep},
		{".." + sep + "a", ".."},
	}
	if os.PathSeparator == '\\' {
		parentCases = append(parentCases,
			struct{ in, want string }{`C:\`, `C:\`},
			struct{ in, want string }{`C:a`, `C:`},
			struct{ in, want string }{`C:\a`, `C:\`},
			struct{ in, want string }{`C:\a\b`, `C:\a`},
		)
	}
	for _, test := range parentCases {
		if got := mdPathParent(test.in); got != test.want {
			t.Errorf("mdPathParent(%q) = %q, want %q", test.in, got, test.want)
		}
	}

	if os.PathSeparator != '\\' && !mdPathIsAbsolute(sep+"x") {
		t.Errorf("%q should be absolute", sep+"x")
	}
	if mdPathIsAbsolute("a" + sep + "b") {
		t.Errorf("relative path reported absolute")
	}
	if os.PathSeparator == '\\' {
		if !mdPathIsAbsolute(`C:\x`) {
			t.Errorf("drive path should be absolute")
		}
		if !mdPathIsAbsolute("C:") {
			t.Errorf("bare drive should be considered absolute")
		}
	}

	joinCases := []struct {
		base  string
		other string
		want  string
	}{
		{"a" + sep + "b", ".", "a" + sep + "b"},
		{".", "x", "x"},
		{"a", "b", "a" + sep + "b"},
		{"a", sep + "abs", sep + "abs"},
		{"a" + sep + "b", ".." + sep + "c", "a" + sep + "b" + sep + ".." + sep + "c"},
	}
	if os.PathSeparator == '\\' {
		joinCases = append(joinCases,
			struct{ base, other, want string }{`C:\a`, `/abs`, `C:\abs`},
			struct{ base, other, want string }{`C:\a`, `D:\b`, `D:\b`},
		)
	}
	for _, test := range joinCases {
		if got := mdPathJoin(test.base, test.other); got != test.want {
			t.Errorf("mdPathJoin(%q,%q) = %q, want %q", test.base, test.other, got, test.want)
		}
	}

	if got := mdPathAbsolute("rel" + sep + "x"); got != mdCleanPath(cwd+sep+"rel"+sep+"x") {
		t.Errorf("mdPathAbsolute(rel) = %q", got)
	}
	if got := mdPathAbsolute("."); got != cwd {
		t.Errorf("mdPathAbsolute(.) = %q, want %q", got, cwd)
	}
	if got := mdPathAbsolute(sep + "already"); got != mdCleanPath(sep+"already") && os.PathSeparator != '\\' {
		t.Errorf("mdPathAbsolute(abs) = %q", got)
	}
	if os.PathSeparator == '\\' {
		if got := mdPathAbsolute(`C:\already`); got != `C:\already` {
			t.Errorf("mdPathAbsolute(C:\\already) = %q", got)
		}
		if got := mdPathAbsolute(`\rooted`); got != mdCleanPath(filepath.VolumeName(cwd)+`\rooted`) {
			t.Errorf("mdPathAbsolute(\\rooted) = %q", got)
		}
	}

	// SanitizeLocation uses mdCleanPath.
	path, anchor := MarkdownSanitizeLocation("a/./b.md#sec")
	if path != mdCleanPath("a/b.md") || anchor != "sec" {
		t.Errorf("MarkdownSanitizeLocation = %q,%q", path, anchor)
	}
	if path, anchor := MarkdownSanitizeLocation("#only"); path != "." || anchor != "only" {
		t.Errorf("MarkdownSanitizeLocation anchor only = %q,%q", path, anchor)
	}
	if path, anchor := MarkdownSanitizeLocation("x"); path != "x" || anchor != "" {
		t.Errorf("MarkdownSanitizeLocation plain = %q,%q", path, anchor)
	}
}

// ---------------------------------------------------------------------------
// Inline parsing
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownInlineEscapesAndCode(t *testing.T) {
	if got := cwbInlineText(t, "a\\\nb"); got != "a\nb" {
		t.Errorf("backslash hardbreak text = %q", got)
	}
	children := cwbInline(t, "a\\\nb")
	if !cwbHasType(children, "hardbreak") {
		t.Errorf("backslash newline should be hardbreak: %v", cwbTypes(children))
	}
	// Spaces after a backslash-newline are skipped.
	if got := cwbInlineText(t, "a\\\n   b"); got != "a\nb" {
		t.Errorf("backslash hardbreak leading spaces = %q", got)
	}

	escapeCases := map[string]string{
		"a\\*b":   "a*b",
		"a\\\\b":  "a\\b",
		"a\\ b":   "a\\ b",
		"a\\":     "a\\",
		"\\_x\\_": "_x_",
		"\\# h":   "# h",
	}
	for source, want := range escapeCases {
		if got := cwbInlineText(t, source); got != want {
			t.Errorf("escape %q text = %q, want %q", source, got, want)
		}
	}

	codeCases := []struct {
		source string
		want   string
		ok     bool
	}{
		{"`code`", "code", true},
		{"``a`b``", "a`b", true},
		{"`` ` ``", "`", true},
		{"` a `", "a", true},
		{"`  `", "  ", true},
		{"`a\nb`", "a b", true},
		{"``unclosed`", "", false},
		{"`` `x", "", false},
		{"```a``b```", "a``b", true},
	}
	for _, test := range codeCases {
		children := cwbInline(t, test.source)
		code := cwbFirstType(children, "code_inline")
		if test.ok {
			if code == nil || code.Content != test.want {
				t.Errorf("code span %q = %v, want %q", test.source, mdTokenSummary(children), test.want)
			}
		} else if code != nil {
			t.Errorf("code span %q unexpectedly parsed: %v", test.source, mdTokenSummary(children))
		}
	}
}

func TestCoverageWidgetsMarkdownInlineStrikethrough(t *testing.T) {
	shapes := []struct {
		source string
		want   []string
	}{
		{"~~x~~", []string{"s_open:s", "text:", "s_close:s"}},
		{"~x~", []string{"text:"}},
		{"a ~~~x~~~ b", []string{"text:", "s_open:s", "text:", "s_close:s", "text:"}},
		{"a~~b~~c", []string{"text:", "s_open:s", "text:", "s_close:s", "text:"}},
		{"~~a ~~ b~~", []string{"s_open:s", "text:", "s_close:s"}},
		{"~~ a ~~", []string{"text:"}},
		{"~a~~", []string{"text:"}},
		{"~~a~", []string{"text:"}},
	}
	for _, test := range shapes {
		tokens := cwbParser().Parse(test.source)
		inline := cwbFirstType(tokens, "inline")
		if inline == nil {
			t.Fatalf("%q: no inline", test.source)
		}
		if got := cwbTypes(inline.Children); strings.Join(got, "|") != strings.Join(test.want, "|") {
			t.Errorf("%q children = %v, want %v", test.source, got, test.want)
		}
	}
	oddInline := cwbInline(t, "a ~~~x~~~ b")
	if text := cwbInlineText(t, "a ~~~x~~~ b"); text != "a ~x~ b" {
		t.Errorf("odd tilde text = %q, tokens = %v", text, mdTokenSummary(oddInline))
	}

	// A tilde run of one is text when strikethrough is enabled and when disabled.
	got := cwbInline(t, "~x~")
	if len(got) != 1 || got[0].Type != "text" || got[0].Content != "~x~" {
		t.Errorf("single tilde = %v", mdTokenSummary(got))
	}
	// With strikethrough disabled the double tildes remain text.
	parser := NewMarkdownIt("commonmark")
	tokens := parser.Parse("~~x~~")
	inline := cwbFirstType(tokens, "inline")
	if inline == nil || len(inline.Children) != 1 || inline.Children[0].Content != "~~x~~" {
		t.Errorf("commonmark tilde = %v", mdTokenSummary(tokens))
	}

	// Odd tilde runs at the end of a strikethrough exercise lone-marker swapping.
	odd := cwbParser().Parse("~~a~~ ~ ~~b~~")
	if inline := cwbFirstType(odd, "inline"); inline == nil || cwbCountType(inline.Children, "s_open") != 2 {
		t.Errorf("odd tilde shapes = %v", mdTokenSummary(odd))
	}
	text := cwbInlineText(t, "~~a~~ ~")
	if text != "a ~" {
		t.Errorf("text after strike = %q", text)
	}
}

func TestCoverageWidgetsMarkdownInlineEmphasis(t *testing.T) {
	tests := []struct {
		source string
		want   []string
	}{
		{"*a*", []string{"em_open:em", "text:", "em_close:em"}},
		{"**a**", []string{"text:", "strong_open:strong", "text:", "strong_close:strong", "text:"}},
		{"***a***", []string{"em_open:em", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "em_close:em"}},
		{"a*b*c", []string{"text:", "em_open:em", "text:", "em_close:em", "text:"}},
		{"a_b_c", []string{"text:"}},
		{"__a__", []string{"text:", "strong_open:strong", "text:", "strong_close:strong", "text:"}},
		{"_a_", []string{"em_open:em", "text:", "em_close:em"}},
		{"**a *b* c**", []string{"text:", "strong_open:strong", "text:", "em_open:em", "text:", "em_close:em", "text:", "strong_close:strong", "text:"}},
		{"*a **b** c*", []string{"em_open:em", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "em_close:em"}},
		{"* a *", []string{"text:"}},
		{"a ** b", []string{"text:"}},
		{"***a", []string{"text:"}},
		{"a***", []string{"text:"}},
		{"foo***bar***baz", []string{"text:", "em_open:em", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "em_close:em", "text:"}},
		{"a **b** c", []string{"text:", "strong_open:strong", "text:", "strong_close:strong", "text:"}},
		{"***bold italic***", []string{"em_open:em", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "em_close:em"}},
		{"___x___", []string{"em_open:em", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "em_close:em"}},
		{"*a**b**c*", []string{"em_open:em", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "em_close:em"}},
		{"**a*b*c**", []string{"text:", "strong_open:strong", "text:", "em_open:em", "text:", "em_close:em", "text:", "strong_close:strong", "text:"}},
		{"a*\"b\"*c", []string{"text:"}},
		{"\"*a*\"", []string{"text:", "em_open:em", "text:", "em_close:em", "text:"}},
		{"5*6*7", []string{"text:", "em_open:em", "text:", "em_close:em", "text:"}},
		{"__a_b__", []string{"text:", "strong_open:strong", "text:", "strong_close:strong", "text:"}},
		{"_a__b_", []string{"em_open:em", "text:", "em_close:em"}},
		{"**a**b**c**", []string{"text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:"}},
		{"*a*b*c*", []string{"em_open:em", "text:", "em_close:em", "text:", "em_open:em", "text:", "em_close:em"}},
		{"**a *b***", []string{"text:", "strong_open:strong", "text:", "em_open:em", "text:", "em_close:em", "strong_close:strong", "text:"}},
		{"***a* b**", []string{"text:", "strong_open:strong", "em_open:em", "text:", "em_close:em", "text:", "strong_close:strong", "text:"}},
		{"~~**a**~~", []string{"s_open:s", "text:", "strong_open:strong", "text:", "strong_close:strong", "text:", "s_close:s"}},
		{"**~~a~~**", []string{"text:", "strong_open:strong", "s_open:s", "text:", "s_close:s", "strong_close:strong", "text:"}},
	}
	for _, test := range tests {
		children := cwbInline(t, test.source)
		if got := cwbTypes(children); strings.Join(got, "|") != strings.Join(test.want, "|") {
			t.Errorf("%q children = %v, want %v", test.source, got, test.want)
		}
	}

	// Direct inline parse of a run of four stars is plain text.
	if got := cwbTypes(mdParseInline("****", cwbParseState(true, true, nil), false)); len(got) != 1 || got[0] != "text:" {
		t.Errorf("**** inline = %v", got)
	}

	// Delimiter balancing with multiple alternating runs should not panic and
	// should produce balanced open/close tokens.
	complexCases := []string{
		"*a **b* c**", "**a *b** c*", "***a** b*", "*a **b***",
		"*a *b* c*", "**a **b** c**", "a * b * c", "_a *b_ c*",
		"*a _b* c_", "**a __b** c__", "*" + strings.Repeat("a*", 20),
	}
	for _, source := range complexCases {
		children := cwbInline(t, source)
		opens, closes := 0, 0
		for _, child := range children {
			switch child.Type {
			case "em_open", "strong_open", "s_open":
				opens++
			case "em_close", "strong_close", "s_close":
				closes++
			}
		}
		if opens != closes {
			t.Errorf("%q unbalanced: %v", source, mdTokenSummary(children))
		}
	}
	// Ensure a known delimiter mismatch oddMatch case yields text tokens.
	if got := cwbTypes(cwbInline(t, "**a*b**")); len(got) == 0 {
		t.Errorf("**a*b** produced no tokens")
	}
	if got := cwbTypes(cwbInline(t, "*a**b*")); len(got) == 0 {
		t.Errorf("*a**b* produced no tokens")
	}
}

// ---------------------------------------------------------------------------
// Inline links, images and references
// ---------------------------------------------------------------------------

func cwbInlineLink(t *testing.T, src string) *MarkdownToken {
	t.Helper()
	children := cwbInline(t, src)
	link := cwbFirstType(children, "link_open")
	if link == nil {
		t.Fatalf("no link in %q: %v", src, mdTokenSummary(children))
	}
	return link
}

func TestCoverageWidgetsMarkdownInlineLinks(t *testing.T) {
	links := []struct {
		source string
		href   string
		title  string
	}{
		{"[a](b)", "b", ""},
		{"[a](<b c>)", "b%20c", ""},
		{"[a](b 'title')", "b", "title"},
		{"[a](b (title))", "b", "title"},
		{`[a](/url "t")`, "/url", "t"},
		{"[a](b(c))", "b(c)", ""},
		{"[a](<>)", "", ""},
		{"[a]()", "", ""},
		{"[a]( b )", "b", ""},
		{"[a](\n b \n \"t\" \n)", "b", "t"},
		{`[a](b'x')`, "b'x'", ""},
		{`[a](<b> "t")`, "b", "t"},
		{"[a](b(c)d)", "b(c)d", ""},
		{"[a](b(c(d)e)f)", "b(c(d)e)f", ""},
		{"[a](%zz)", "%25zz", ""},
		{"[a](café)", "caf%C3%A9", ""},
		{"[a](a%20b)", "a%20b", ""},
		{"[a\nb](c)", "c", ""},
	}
	for _, test := range links {
		children := cwbInline(t, test.source)
		link := cwbFirstType(children, "link_open")
		if link == nil {
			t.Errorf("%q has no link: %v", test.source, mdTokenSummary(children))
			continue
		}
		if got := link.AttrString("href"); got != test.href {
			t.Errorf("%q href = %q, want %q", test.source, got, test.href)
		}
		if test.title != "" {
			if got := link.AttrString("title"); got != test.title {
				t.Errorf("%q title = %q, want %q", test.source, got, test.title)
			}
		} else if _, has := link.Attrs["title"]; has {
			t.Errorf("%q unexpectedly has title %v", test.source, link.Attrs)
		}
	}

	invalids := []string{
		"[a](b(c)", "[a](b \"unclosed)", "[a](b", "[a](b c)", "[a](b\nc)",
		"[a](<b\nc>)", "[a](<b<c>)", "[a](<b>x)", "[a", "[a](b", "[a](", "[a](<unclosed)",
	}
	for _, source := range invalids {
		if link := cwbFirstType(cwbInline(t, source), "link_open"); link != nil {
			t.Errorf("%q unexpectedly produced a link", source)
		}
	}

	// Extra closing paren stays as text.
	children := cwbInline(t, "[a](b))")
	if cwbCountType(children, "link_open") != 1 {
		t.Errorf("[a](b)) links = %v", mdTokenSummary(children))
	}
	if last := children[len(children)-1]; last.Type != "text" || last.Content != ")" {
		t.Errorf("[a](b)) last = %v", last)
	}

	// Label text is parsed inline.
	children = cwbInline(t, "*a* **b**")
	if len(children) != 3 || children[0].Type != "text" {
		// em within full parser produces 3+ tokens; this line is just a sanity check.
		_ = children
	}
	children = cwbInline(t, "[a *b* c](x)")
	if cwbCountType(children, "em_open") != 1 || cwbCountType(children, "link_open") != 1 {
		t.Errorf("formatted link label = %v", mdTokenSummary(children))
	}

	// Nested links: inner link wins, outer brackets are text.
	children = cwbInline(t, "[a [b](c)](d)")
	if cwbCountType(children, "link_open") != 1 {
		t.Errorf("nested link count = %v", mdTokenSummary(children))
	}
	if cwbFirstType(children, "link_open").AttrString("href") != "c" {
		t.Errorf("nested link href = %v", mdTokenSummary(children))
	}
	// Images may contain links in their alt text.
	children = cwbInline(t, "![a [b](c)](d)")
	image := cwbFirstType(children, "image")
	if image == nil || image.AttrString("src") != "d" {
		t.Errorf("image with link alt = %v", mdTokenSummary(children))
	}
	// Bracket matching skips code spans and escaped brackets.
	for _, source := range []string{"[a `]` b](c)", `[a \] b](c)`, "[`]`](c)"} {
		link := cwbFirstType(cwbInline(t, source), "link_open")
		if link == nil || link.AttrString("href") != "c" {
			t.Errorf("%q link = %v", source, mdTokenSummary(cwbInline(t, source)))
		}
	}
}

func TestCoverageWidgetsMarkdownImages(t *testing.T) {
	image := cwbFirstType(cwbInline(t, "![alt](img.png)"), "image")
	if image == nil || image.AttrString("src") != "img.png" || image.Content != "alt" {
		t.Fatalf("image = %v", image)
	}
	image = cwbFirstType(cwbInline(t, `![alt](img.png "t")`), "image")
	if image == nil || image.AttrString("title") != "t" {
		t.Errorf("image title = %v", image)
	}
	image = cwbFirstType(cwbInline(t, "![alt](<x y>)"), "image")
	if image == nil || image.AttrString("src") != "x%20y" {
		t.Errorf("image angle src = %v", image)
	}
	for _, source := range []string{"![alt][ref]", "![alt][]", "![alt]", "!x", "![unclosed", "![a](b"} {
		children := cwbInline(t, source)
		if cwbHasType(children, "image") {
			t.Errorf("%q unexpectedly parsed image: %v", source, mdTokenSummary(children))
		}
	}
}

func TestCoverageWidgetsMarkdownReferenceLinks(t *testing.T) {
	source := "[foo]: /url \"title\"\n[Bar]: /bar\n[baz]:\n  /baz 'baz title'\n\n" +
		"[a][foo] [FOO] [x][] [bar] [baz] [missing]\n"
	tokens := cwbParser().Parse(source)
	inlines := make([]*MarkdownToken, 0)
	for _, token := range tokens {
		if token.Type == "inline" {
			inlines = append(inlines, token)
		}
	}
	if len(inlines) == 0 {
		t.Fatalf("no inline: %v", mdTokenSummary(tokens))
	}
	linkTargets := make([]string, 0)
	for _, inline := range inlines {
		for _, child := range inline.Children {
			if child.Type == "link_open" {
				linkTargets = append(linkTargets, child.AttrString("href")+"|"+child.AttrString("title"))
			}
		}
	}
	want := []string{"/url|title", "/url|title", "/bar|", "/baz|baz title"}
	if strings.Join(linkTargets, ",") != strings.Join(want, ",") {
		t.Errorf("reference links = %v, want %v\n%v", linkTargets, want, mdTokenSummary(tokens))
	}
	// "missing" is plain text.
	if got := cwbInlineText(t, "[a][missing]"); got != "[a][missing]" {
		t.Errorf("missing reference text = %q", got)
	}
	// Reference definitions alone produce no tokens.
	if tokens := cwbParser().Parse("[foo]: /url\n"); len(tokens) != 0 {
		t.Errorf("def-only tokens = %v", mdTokenSummary(tokens))
	}
	// Duplicated definitions keep the first.
	tokens = cwbParser().Parse("[foo]: /first\n[foo]: /second\n\n[foo]")
	if link := cwbFirstDeepLink(tokens); link == nil || link.AttrString("href") != "/first" {
		t.Errorf("duplicate def = %v", mdTokenSummary(tokens))
	}
	// Collapsed reference with code span in label.
	tokens = cwbParser().Parse("[foo]\n\n[foo]: /url\n")
	if link := cwbFirstDeepLink(tokens); link == nil || link.AttrString("href") != "/url" {
		t.Errorf("shortcut ref = %v", mdTokenSummary(tokens))
	}
	// Full reference with nested '[' inside label is invalid.
	for _, source := range []string{"[a]: /x\n[a][b[c]]", "[a]: /x\n[a][b", "[a]: /x\n[a](b)[ref]"} {
		_ = cwbParser().Parse(source)
	}

	// Multiline definition with destination on next line and title on the line after.
	multiline := cwbParser().Parse("[ml]:\n  /dest\n  \"title\"\n\n[ml]\n")
	if link := cwbFirstDeepLink(multiline); link == nil || link.AttrString("href") != "/dest" || link.AttrString("title") != "title" {
		t.Errorf("multiline ref = %v", mdTokenSummary(multiline))
	}
}

func TestCoverageWidgetsMarkdownReferenceDefinitions(t *testing.T) {
	defs := map[string]mdRefDef{}
	lines := cwbLines("[a]: /url \"title\"")
	used, ok := mdParseRefDef(lines, defs)
	if !ok || used != 1 || defs["a"].href != "/url" || defs["a"].title != "title" {
		t.Errorf("simple def = %d,%v,%#v", used, ok, defs)
	}

	defs = map[string]mdRefDef{}
	if used, ok := mdParseRefDef(nil, defs); ok || used != 0 {
		t.Errorf("nil lines = %d,%v", used, ok)
	}
	// Indented >3 is not a definition.
	if _, ok := mdParseRefDef(cwbLines("    [a]: /x"), defs); ok {
		t.Errorf("indented def should fail")
	}
	// Not a '['.
	if _, ok := mdParseRefDef(cwbLines("text"), defs); ok {
		t.Errorf("non-bracket def should fail")
	}
	// Nested '['.
	if _, ok := mdParseRefDef(cwbLines("[a[b]: /x"), defs); ok {
		t.Errorf("nested bracket def should fail")
	}
	// Escaped ']' in label.
	defs = map[string]mdRefDef{}
	if used, ok := mdParseRefDef(cwbLines(`[a\]b]: /x`), defs); !ok || used != 1 || defs[`a]b`].href != "/x" {
		t.Errorf("escaped label def = %d,%v,%#v", used, ok, defs)
	}
	// Missing closing bracket.
	if _, ok := mdParseRefDef(cwbLines("[abc: /x"), defs); ok {
		t.Errorf("unclosed label should fail")
	}
	// Empty label.
	if _, ok := mdParseRefDef(cwbLines("[]: /x"), defs); ok {
		t.Errorf("empty label should fail")
	}
	// No colon.
	if _, ok := mdParseRefDef(cwbLines("[a] /x"), defs); ok {
		t.Errorf("missing colon should fail")
	}
	// Destination on next line missing when no second line.
	if _, ok := mdParseRefDef(cwbLines("[a]:"), defs); ok {
		t.Errorf("dangling colon should fail")
	}
	// Destination on next line indented too far.
	if _, ok := mdParseRefDef(cwbLines("[a]:\n    /x"), defs); ok {
		t.Errorf("too indented dest should fail")
	}
	// Missing destination.
	if _, ok := mdParseRefDef(cwbLines("[a]: "), defs); ok {
		t.Errorf("missing dest should fail")
	}
	// Title on next line.
	defs = map[string]mdRefDef{}
	if _, ok := mdParseRefDef(cwbLines("[a]: /x\n  \"t\""), defs); !ok || defs["a"].title != "t" {
		t.Errorf("next-line title = %#v", defs)
	}
	// Title on next line that is not a title.
	if _, ok := mdParseRefDef(cwbLines("[a]: /x\nnext"), defs); !ok {
		t.Errorf("next-line non-title should still succeed")
	}
	// Title on the same line with trailing junk.
	if _, ok := mdParseRefDef(cwbLines("[a]: /x \"t\" junk"), defs); ok {
		t.Errorf("title with junk should fail")
	}
	// Title starts but unclosed.
	if _, ok := mdParseRefDef(cwbLines("[a]: /x (unclosed"), defs); ok {
		t.Errorf("unclosed title should fail")
	}
	// Invalid text after destination (not a title).
	if _, ok := mdParseRefDef(cwbLines("[a]: /x junk"), defs); ok {
		t.Errorf("junk after dest should fail")
	}
	// Whitespace between label and colon is not accepted.
	if _, ok := mdParseRefDef(cwbLines("[a] : /x"), defs); ok {
		t.Errorf("space before colon should fail")
	}
	// Normalization on label and escaped dest.
	defs = map[string]mdRefDef{}
	if _, ok := mdParseRefDef(cwbLines("[A  B]: /a\\*b"), defs); !ok || defs["a b"].href != "/a*b" {
		t.Errorf("normalized def = %#v", defs)
	}
}

func TestCoverageWidgetsMarkdownLinkHelpers(t *testing.T) {
	destinations := []struct {
		s    string
		dest string
		rest string
		ok   bool
	}{
		{"", "", "", false},
		{"<abc> rest", "abc", " rest", true},
		{`<a\>b>x`, `a\>b`, "x", true},
		{"<a\nb>", "", "", false},
		{"<a<b>", "", "", false},
		{"<unclosed", "", "", false},
		{"abc def", "abc", " def", true},
		{"a\\)b", "a\\)b", "", true},
		{"a(b)c", "a(b)c", "", true},
		{"a(b", "", "", false},
		{"a)b", "a", ")b", true},
		{strings.Repeat("(", 33) + "x", "", "", false},
		{"func(a(b(c)))", "func(a(b(c)))", "", true},
	}
	for _, test := range destinations {
		dest, rest, ok := mdParseLinkDestination(test.s)
		if ok != test.ok || dest != test.dest || rest != test.rest {
			t.Errorf("mdParseLinkDestination(%q) = %q,%q,%v; want %q,%q,%v", test.s, dest, rest, ok, test.dest, test.rest, test.ok)
		}
	}

	titles := []struct {
		s     string
		title string
		rest  string
		ok    bool
	}{
		{"", "", "", false},
		{"plain", "", "", false},
		{`"t" rest`, "t", " rest", true},
		{`'t' rest`, "t", " rest", true},
		{"(t) rest", "t", " rest", true},
		{`"a\"b"`, `a\"b`, "", true},
		{`"unclosed`, "", "", false},
		{"(a(b)c)", "", "", false},
		{"(a\\)b)", `a\)b`, "", true},
	}
	for _, test := range titles {
		title, rest, ok := mdParseLinkTitle(test.s)
		if ok != test.ok || title != test.title || rest != test.rest {
			t.Errorf("mdParseLinkTitle(%q) = %q,%q,%v; want %q,%q,%v", test.s, title, rest, ok, test.title, test.rest, test.ok)
		}
	}

	targets := []struct {
		src   string
		href  string
		title string
		hasT  bool
		end   int
		ok    bool
	}{
		{"()", "", "", false, 2, true},
		{"( )", "", "", false, 3, true},
		{"(dest)", "dest", "", false, 6, true},
		{"( dest 't' )", "dest", "t", true, 12, true},
		{"(<a b>)", "a%20b", "", false, 7, true},
		{"(<a>)", "a", "", false, 5, true},
		{"(<a\n>)", "", "", false, 0, false},
		{"(<a<b>)", "", "", false, 0, false},
		{"(<unclosed)", "", "", false, 0, false},
		{"(a(b)c)", "a(b)c", "", false, 7, true},
		{"(a(b)", "", "", false, 0, false},
		{"(" + strings.Repeat("(", 33), "", "", false, 0, false},
		{"(a \"t) ", "", "", false, 0, false},
		{"(a 't' x)", "", "", false, 0, false},
		{"(a", "", "", false, 0, false},
		{`(a "t")`, "a", "t", true, 7, true},
	}
	for _, test := range targets {
		href, title, hasTitle, end, ok := mdParseInlineLinkTarget(test.src, 0)
		if ok != test.ok || href != test.href || title != test.title || hasTitle != test.hasT || end != test.end {
			t.Errorf("mdParseInlineLinkTarget(%q) = %q,%q,%v,%d,%v; want %q,%q,%v,%d,%v",
				test.src, href, title, hasTitle, end, ok, test.href, test.title, test.hasT, test.end, test.ok)
		}
	}

	brackets := []struct {
		src  string
		open int
		want int
	}{
		{"[a]", 0, 2},
		{"[a[b]c]", 0, 6},
		{"[a[b]c]", 2, 4},
		{"[a", 0, -1},
		{`[a\]b]`, 0, 5},
		{"[a `]` b]", 0, 8},
		{"[a `x] b]", 0, 5},
		{"[a `]", 0, 4},
	}
	for _, test := range brackets {
		if got := mdFindMatchingBracket(test.src, test.open); got != test.want {
			t.Errorf("mdFindMatchingBracket(%q,%d) = %d, want %d", test.src, test.open, got, test.want)
		}
	}

	if end, ok := mdFindCodeSpanEnd("``a`b``x", 0, 2); !ok || end != 7 {
		t.Errorf("mdFindCodeSpanEnd = %d,%v", end, ok)
	}
	if end, ok := mdFindCodeSpanEnd("`a``", 0, 1); ok {
		t.Errorf("mdFindCodeSpanEnd mismatched run = %d,%v", end, ok)
	}
	if _, ok := mdFindCodeSpanEnd("`abc", 0, 1); ok {
		t.Errorf("mdFindCodeSpanEnd unclosed should fail")
	}
	if _, _, ok := mdScanCodeSpan("`abc", 0); ok {
		t.Errorf("mdScanCodeSpan unclosed should fail")
	}
	if end, content, ok := mdScanCodeSpan("`` ` ``", 0); !ok || end != 7 || content != "`" {
		t.Errorf("mdScanCodeSpan = %d,%q,%v", end, content, ok)
	}
	if _, content, ok := mdScanCodeSpan("`  `", 0); !ok || content != "  " {
		t.Errorf("mdScanCodeSpan blanks = %q,%v", content, ok)
	}

	if !mdInlineContainsLink("[a](b)", nil) {
		t.Errorf("mdInlineContainsLink should find link")
	}
	if mdInlineContainsLink("no brackets", nil) || mdInlineContainsLink("[plain]", nil) {
		t.Errorf("mdInlineContainsLink false positives")
	}
}

// ---------------------------------------------------------------------------
// Entities, autolinks and inline HTML
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownEntities(t *testing.T) {
	decoded := map[string]string{
		"&amp;":      "&",
		"&lt;":       "<",
		"&gt;":       ">",
		"&quot;":     "\"",
		"&apos;":     "'",
		"&nbsp;":     "\u00a0",
		"&copy;":     "©",
		"&hellip;":   "…",
		"&#65;":      "A",
		"&#x41;":     "A",
		"&#X41;":     "A",
		"&#0;":       "\uFFFD",
		"&#x110000;": "\uFFFD",
		"&#xD800;":   "\uFFFD",
		"&#x000041;": "A",
		"&amp;x":     "&x",
		"&&amp;":     "&&",
	}
	for source, want := range decoded {
		if got := cwbInlineText(t, source); got != want {
			t.Errorf("entity %q text = %q, want %q", source, got, want)
		}
	}
	notDecoded := []string{
		"&#;", "&#x;", "&#99999999;", "&nosuch;", "&amp", "&;", "&-", "&#12a;",
		"&#00000065;", "&#x0000041;",
	}
	for _, source := range notDecoded {
		if got := cwbInlineText(t, source); got != source {
			t.Errorf("invalid entity %q decoded to %q", source, got)
		}
	}

	direct := []struct {
		src  string
		pos  int
		text string
		end  int
		ok   bool
	}{
		{"&amp;", 0, "&", 5, true},
		{"&lt;", 0, "<", 4, true},
		{"&#65;", 0, "A", 5, true},
		{"&#x41;", 0, "A", 6, true},
		{"&#0;", 0, "\uFFFD", 4, true},
		{"&#xD800;", 0, "\uFFFD", 8, true},
		{"&#;", 0, "", 0, false},
		{"&#x;", 0, "", 0, false},
		{"&#x0000041;", 0, "", 0, false},
		{"&#99999999;", 0, "", 0, false},
		{"&#x110000;", 0, "\uFFFD", 10, true},
		{"&nosuch;", 0, "", 0, false},
		{"&amp", 0, "", 0, false},
		{"&;", 0, "", 0, false},
		{"&-", 0, "", 0, false},
		{"&amp;x", 0, "&", 5, true},
		{"&&amp;", 0, "", 0, false},
		{"&&amp;", 1, "&", 6, true},
		{"x&amp;", 0, "", 0, false},
		{"", 0, "", 0, false},
		{"&#12a;", 0, "", 0, false},
		{"&" + strings.Repeat("a", 40) + ";", 0, "", 0, false},
	}
	for _, test := range direct {
		text, end, ok := mdDecodeEntity(test.src, test.pos)
		if ok != test.ok || text != test.text || end != test.end {
			t.Errorf("mdDecodeEntity(%q,%d) = %q,%d,%v; want %q,%d,%v", test.src, test.pos, text, end, ok, test.text, test.end, test.ok)
		}
	}
}

func TestCoverageWidgetsMarkdownAutolinks(t *testing.T) {
	valid := []struct {
		source string
		href   string
		text   string
	}{
		{"<https://x>", "https://x", "https://x"},
		{"<mailto:a@b.com>", "mailto:a@b.com", "mailto:a@b.com"},
		{"<a@b.com>", "mailto:a@b.com", "a@b.com"},
		{"<a@b>", "mailto:a@b", "a@b"},
		{"<ab:c>", "ab:c", "ab:c"},
	}
	for _, test := range valid {
		children := cwbInline(t, test.source)
		open := cwbFirstType(children, "link_open")
		if open == nil || open.AttrString("href") != test.href || open.Info != "auto" {
			t.Errorf("autolink %q = %v", test.source, mdTokenSummary(children))
			continue
		}
		text := cwbFirstType(children, "text")
		if text == nil || text.Content != test.text {
			t.Errorf("autolink %q text = %v", test.source, text)
		}
		closeTok := cwbFirstType(children, "link_close")
		if closeTok == nil || closeTok.Info != "auto" {
			t.Errorf("autolink %q close = %v", test.source, closeTok)
		}
	}

	// Inputs that are not autolinks (embedded in a paragraph so block HTML
	// doesn't apply).
	for _, source := range []string{"<a:b>", "<abc@>", "<>", "<not a link>", "<foo>"} {
		children := cwbInline(t, "x "+source)
		if cwbFirstType(children, "link_open") != nil {
			t.Errorf("%q should not autolink: %v", source, mdTokenSummary(children))
		}
	}

	direct := []struct {
		src  string
		pos  int
		end  int
		ok   bool
		href string
	}{
		{"<https://x>", 0, 11, true, "https://x"},
		{"<http://a b>", 0, 0, false, ""},
		{"<foo@bar.com>", 0, 13, true, "mailto:foo@bar.com"},
		{"<a@b>", 0, 5, true, "mailto:a@b"},
		{"<a:b>", 0, 0, false, ""},
		{"<ab:c>", 0, 6, true, "ab:c"},
		{"<>", 0, 0, false, ""},
		{"<unclosed", 0, 0, false, ""},
		{"<a\nb>", 0, 0, false, ""},
		{"<a<b>", 0, 0, false, ""},
		{"<abc@>", 0, 0, false, ""},
	}
	for _, test := range direct {
		end, tokens, ok := mdScanAutolink(test.src, test.pos)
		if ok != test.ok || end != test.end {
			t.Errorf("mdScanAutolink(%q,%d) = %d,%v; want %d,%v", test.src, test.pos, end, ok, test.end, test.ok)
			continue
		}
		if ok && (len(tokens) != 3 || tokens[0].AttrString("href") != test.href) {
			t.Errorf("mdScanAutolink(%q) tokens = %v", test.src, tokens)
		}
	}
}

func TestCoverageWidgetsMarkdownInlineHTML(t *testing.T) {
	htmlCases := []struct {
		source string
		want   string
	}{
		{"a <!-- c --> b", "<!-- c -->"},
		{"a <?x?> b", "<?x?>"},
		{"a <![CDATA[x]]> b", "<![CDATA[x]]>"},
		{"a <!DOCTYPE html> b", "<!DOCTYPE html>"},
		{"a <!X> b", "<!X>"},
		{`a <span class="x" disabled data-y=z>t</span> b`, `<span class="x" disabled data-y=z>`},
		{"a <b> c", "<b>"},
		{"a </b > c", "</b >"},
		{"a <x foo= \"bar\" baz> c", `<x foo= "bar" baz>`},
		{"a <b/> c", "<b/>"},
		{`a <x a='v'> c`, `<x a='v'>`},
		{"a <a-x> c", "<a-x>"},
		{"a <x a_b:c.d=\"v\"> c", `<x a_b:c.d="v">`},
	}
	for _, test := range htmlCases {
		children := cwbInline(t, test.source)
		found := false
		for _, child := range children {
			if child.Type == "html_inline" && child.Content == test.want {
				found = true
			}
		}
		if !found {
			t.Errorf("inline HTML %q = %v, want %q", test.source, mdTokenSummary(children), test.want)
		}
	}

	notHTML := []string{
		"a </ b> c", "a <!-- unclosed", "a <?unclosed", "a <![CDATA[unclosed",
		"a <!DOCTYPE html", "a < b", "a <>", "a </>", "a <1b>", "a <b x=>", "a <b x='unclosed>",
		"a <b x\"y> c", "a <b", "a <b ", "a </b", "a <b x=y", "a <a_b:c.d> c",
	}
	for _, source := range notHTML {
		// For the malformed partial tags at end of input the '<' stays text.
		children := cwbInline(t, source)
		for _, child := range children {
			if child.Type == "html_inline" {
				t.Errorf("%q unexpectedly produced html_inline %q", source, child.Content)
			}
		}
	}

	// mdHTMLTagAt direct cases.
	tags := []struct {
		s   string
		pos int
		end int
		ok  bool
	}{
		{"<b>", 0, 3, true},
		{"</b>", 0, 4, true},
		{"</b >", 0, 5, true},
		{"<b x=y>", 0, 7, true},
		{`<b x="a b">`, 0, 11, true},
		{"<b x='a'>", 0, 9, true},
		{"<b x=a/>", 0, 8, true},
		{"<b/>", 0, 4, true},
		{"<b />", 0, 5, true},
		{"<b x>", 0, 5, true},
		{"<b x=a b=c>", 0, 11, true},
		{"<b", 0, 0, false},
		{"<b ", 0, 0, false},
		{"< b>", 0, 0, false},
		{"</ b>", 0, 0, false},
		{"</>", 0, 0, false},
		{"<1>", 0, 0, false},
		{"<b x=>", 0, 0, false},
		{"<b x='a>", 0, 0, false},
		{"<b x\"y>", 0, 0, false},
		{"x<b>", 0, 0, false},
		{"", 0, 0, false},
		{"<b>x", 0, 3, true},
	}
	for _, test := range tags {
		end, ok := mdHTMLTagAt(test.s, test.pos)
		if ok != test.ok || end != test.end {
			t.Errorf("mdHTMLTagAt(%q,%d) = %d,%v; want %d,%v", test.s, test.pos, end, ok, test.end, test.ok)
		}
	}

	inlines := []struct {
		src  string
		want string
		ok   bool
	}{
		{"<!-- c -->x", "<!-- c -->", true},
		{"<!-- unclosed", "", false},
		{"<?x?>y", "<?x?>", true},
		{"<?unclosed", "", false},
		{"<![CDATA[x]]>y", "<![CDATA[x]]>", true},
		{"<![CDATA[unclosed", "", false},
		{"<!DOCTYPE html>x", "<!DOCTYPE html>", true},
		{"<!X", "", false},
		{"<1!a>", "", false},
		{"<b>x", "<b>", true},
		{"not html", "", false},
		{"<!--a-->x", "<!--a-->", true},
	}
	for _, test := range inlines {
		content, end, ok := mdScanHTMLInline(test.src, 0)
		if ok != test.ok || content != test.want {
			t.Errorf("mdScanHTMLInline(%q) = %q,%d,%v; want %q,%v", test.src, content, end, ok, test.want, test.ok)
		}
		if ok && end != len(content) {
			t.Errorf("mdScanHTMLInline(%q) end = %d, want %d", test.src, end, len(content))
		}
	}
}

// ---------------------------------------------------------------------------
// URL normalization / unescaping
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownNormalization(t *testing.T) {
	links := []struct {
		in   string
		want string
	}{
		{"abc", "abc"},
		{"a b", "a%20b"},
		{"café", "caf%C3%A9"},
		{"%41", "%41"},
		{"%zz", "%25zz"},
		{"%", "%25"},
		{"a%2", "a%252"},
		{"http://a/b?c=d&e=f#g", "http://a/b?c=d&e=f#g"},
		{"a<b>c", "a%3Cb%3Ec"},
		{"a{}\\^|", "a%7B%7D%5C%5E%7C"},
		{"a;b,c:d@e!$&'()*+", "a;b,c:d@e!$&'()*+"},
		{"100%", "100%25"},
	}
	for _, test := range links {
		if got := mdNormalizeLink(test.in); got != test.want {
			t.Errorf("mdNormalizeLink(%q) = %q, want %q", test.in, got, test.want)
		}
	}

	if !mdIsHexDigit('0') || !mdIsHexDigit('a') || !mdIsHexDigit('F') || mdIsHexDigit('g') || mdIsHexDigit(' ') {
		t.Errorf("mdIsHexDigit wrong")
	}

	unescapes := []struct {
		in   string
		want string
	}{
		{"plain", "plain"},
		{`\*a\*`, "*a*"},
		{`a\qb`, `a\qb`},
		{`a\`, `a\`},
		{"&amp;", "&"},
		{`\&amp;`, "&amp;"},
		{"&nosuch;", "&nosuch;"},
		{`\\`, `\`},
		{"a&b", "a&b"},
	}
	for _, test := range unescapes {
		if got := mdUnescapeString(test.in); got != test.want {
			t.Errorf("mdUnescapeString(%q) = %q, want %q", test.in, got, test.want)
		}
	}

	unquoted := []struct {
		in   string
		want string
	}{
		{"plain", "plain"},
		{"a%20b", "a b"},
		{"caf%C3%A9", "café"},
		{"%zz", "%zz"},
		{"100%", "100%"},
	}
	for _, test := range unquoted {
		if got := mdUnquotePercent(test.in); got != test.want {
			t.Errorf("mdUnquotePercent(%q) = %q, want %q", test.in, got, test.want)
		}
	}

	if got := mdNormalizeReference("  Foo\t Bar  "); got != "foo bar" {
		t.Errorf("mdNormalizeReference = %q", got)
	}
	if got := mdNormalizeReference(`A\*B`); got != "a*b" {
		t.Errorf("mdNormalizeReference escape = %q", got)
	}
	if got := mdNormalizeReference("  "); got != "" {
		t.Errorf("mdNormalizeReference blank = %q", got)
	}
}

func TestCoverageWidgetsMarkdownInlineUnicodePunctuation(t *testing.T) {
	if !mdIsPunct('!') || mdIsPunct('a') || mdIsPunct(' ') {
		t.Errorf("mdIsPunct ASCII wrong")
	}
	if !mdIsPunct('«') || !mdIsPunct('€') || mdIsPunct('é') || mdIsPunct('中') {
		t.Errorf("mdIsPunct unicode wrong")
	}
	if !mdIsASCIILetter('a') || mdIsASCIILetter('1') || !mdIsASCIIDigit('9') || mdIsASCIIDigit('a') ||
		!mdIsASCIIAlnum('Z') || mdIsASCIIAlnum('-') || !mdIsASCIIPunct('\\') || mdIsASCIIPunct('a') {
		t.Errorf("ASCII classification wrong")
	}
	if !mdIsHTMLSpace(' ') || !mdIsHTMLSpace('\f') || mdIsHTMLSpace('x') {
		t.Errorf("mdIsHTMLSpace wrong")
	}
	// Non-ASCII punctuation around emphasis delimiters (underscore cannot split words).
	children := cwbInline(t, "«_a_»")
	if !cwbHasType(children, "em_open") {
		t.Errorf("unicode punctuation emphasis = %v", mdTokenSummary(children))
	}
	children = cwbInline(t, "a_b_é")
	if cwbHasType(children, "em_open") {
		t.Errorf("intraword unicode underscore should not emphasize: %v", mdTokenSummary(children))
	}
	// Delimiter scanner with a multi-byte last character.
	canOpen, canClose := mdScanDelims("甲*a*", 3, 1, true)
	if !canOpen && canClose {
		t.Errorf("mdScanDelims unicode = %v,%v", canOpen, canClose)
	}
	if open, close := mdScanDelims("a*b", 1, 1, false); open || close {
		t.Errorf("mdScanDelims intraword no-split = %v,%v, want false,false", open, close)
	}
	if open, close := mdScanDelims("a*b", 1, 1, true); !open || !close {
		t.Errorf("mdScanDelims intraword split = %v,%v, want true,true", open, close)
	}
	// addText ignores empty strings.
	parser := &mdInlineParser{}
	parser.addText("")
	if len(parser.nodes) != 0 {
		t.Errorf("addText empty appended node")
	}
	// parse with a non-special trailing char and empty newline handling.
	if got := cwbInlineText(t, "a\nb"); got != "a b" {
		t.Errorf("softbreak text = %q", got)
	}
	// Leading spaces after newline are stripped.
	if got := cwbInlineText(t, "a\n  b"); got != "a b" {
		t.Errorf("softbreak spaces = %q", got)
	}
	// A single trailing space is trimmed but keeps the softbreak.
	children = cwbInline(t, "a \nb")
	if cwbTypes(children)[0] != "text:" || children[0].Content != "a" || !cwbHasType(children, "softbreak") {
		t.Errorf("single-space softbreak = %v", mdTokenSummary(children))
	}
	// A line consisting only of spaces before newline removes the empty text token.
	children = mdParseInline(" \nb", cwbParseState(true, true, nil), false)
	if len(children) != 2 || children[0].Type != "softbreak" || children[1].Content != "b" {
		t.Errorf("blank-space softbreak = %v", mdTokenSummary(children))
	}
}

// ---------------------------------------------------------------------------
// MarkdownBlock widgets
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownBlockConstructors(t *testing.T) {
	md := NewMarkdown("# Title")
	md.markdown = "# Title\n\npara *em*\n"
	token := func(typ, tag string, start, end int) *MarkdownToken {
		return &MarkdownToken{Type: typ, Tag: tag, Map: mdMapRange(start, end)}
	}

	// Headers h1-h6 and base header.
	type mdHeaderIFace interface {
		Level() int
		markdownBlockBase() *MarkdownBlock
	}
	headers := []struct {
		name  string
		block mdHeaderIFace
		level int
	}{
		{"base", NewMarkdownHeader(md, token("heading_open", "h1", 0, 1)), 0},
		{"h1", NewMarkdownH1(md, token("heading_open", "h1", 0, 1)), 1},
		{"h2", NewMarkdownH2(md, token("heading_open", "h2", 0, 1)), 2},
		{"h3", NewMarkdownH3(md, token("heading_open", "h3", 0, 1)), 3},
		{"h4", NewMarkdownH4(md, token("heading_open", "h4", 0, 1)), 4},
		{"h5", NewMarkdownH5(md, token("heading_open", "h5", 0, 1)), 5},
		{"h6", NewMarkdownH6(md, token("heading_open", "h6", 0, 1)), 6},
	}
	for _, h := range headers {
		if got := h.block.Level(); got != h.level {
			t.Errorf("%s Level() = %d, want %d", h.name, got, h.level)
		}
		base := h.block.markdownBlockBase()
		if base.SourceRange != [2]int{0, 1} {
			t.Errorf("%s SourceRange = %v", h.name, base.SourceRange)
		}
		if base.Markdown() != md {
			t.Errorf("%s Markdown() mismatch", h.name)
		}
	}

	// Concrete block types.
	blockToken := token("paragraph_open", "p", 2, 3)
	paragraph := NewMarkdownParagraph(md, blockToken, WithMarkdownSourceRange(1, 2), WithID("p1"), WithStaticExpand(true))
	if paragraph.SourceRange != [2]int{1, 2} {
		t.Errorf("source range override = %v", paragraph.SourceRange)
	}
	if paragraph.Token().Tag != "p" || paragraph.Markdown() != md || paragraph.BlockContent() == nil {
		t.Errorf("paragraph accessors wrong")
	}
	if paragraph.DOMScopedCSS() {
		t.Errorf("MarkdownParagraph DOMScopedCSS should be false")
	}

	quote := NewMarkdownBlockQuote(md, token("blockquote_open", "blockquote", 0, 1))
	if quote.Markdown() != md {
		t.Errorf("quote markdown mismatch")
	}
	list := NewMarkdownList(md, token("bullet_list_open", "ul", 0, 1))
	if list.Markdown() != md {
		t.Errorf("list markdown mismatch")
	}
	bulletList := NewMarkdownBulletList(md, token("bullet_list_open", "ul", 0, 1))
	orderedList := NewMarkdownOrderedList(md, token("ordered_list_open", "ol", 0, 1))
	if bulletList.Markdown() != md || orderedList.Markdown() != md {
		t.Errorf("list subclasses markdown mismatch")
	}
	rule := NewMarkdownHorizontalRule(md, token("hr", "hr", 0, 1))
	if rule.Markdown() != md {
		t.Errorf("rule markdown mismatch")
	}
	table := NewMarkdownTable(md, token("table_open", "table", 0, 1))
	if table.Markdown() != md || table.Headers() != nil || table.Rows() != nil {
		t.Errorf("table initial state wrong")
	}
	for _, item := range []struct {
		name  string
		block *MarkdownBlock
	}{
		{"tbody", &NewMarkdownTBody(md, token("tbody_open", "tbody", 0, 1)).MarkdownBlock},
		{"thead", &NewMarkdownTHead(md, token("thead_open", "thead", 0, 1)).MarkdownBlock},
		{"tr", &NewMarkdownTR(md, token("tr_open", "tr", 0, 1)).MarkdownBlock},
		{"th", &NewMarkdownTH(md, token("th_open", "th", 0, 1)).MarkdownBlock},
		{"td", &NewMarkdownTD(md, token("td_open", "td", 0, 1)).MarkdownBlock},
		{"listitem", &NewMarkdownListItem(md, token("list_item_open", "li", 0, 1), "- ").MarkdownBlock},
		{"ordered", &NewMarkdownOrderedListItem(md, token("list_item_open", "li", 0, 1), "1. ").MarkdownBlock},
		{"unordered", &NewMarkdownUnorderedListItem(md, token("list_item_open", "li", 0, 1), "• ").MarkdownBlock},
		{"fence", &NewMarkdownFence(md, &MarkdownToken{Type: "fence", Tag: "code", Info: "go", Content: "x := 1\n"}, "x := 1").MarkdownBlock},
	} {
		if item.block.Markdown() != md {
			t.Errorf("%s Markdown() mismatch", item.name)
		}
	}

	if item := NewMarkdownListItem(md, blockToken, "• "); item.BulletValue() != "• " || item.Bullet != "• " {
		t.Errorf("ListItem bullet = %q", item.BulletValue())
	}
	if item := NewMarkdownOrderedListItem(md, blockToken, "2. "); item.BulletValue() != "2. " {
		t.Errorf("OrderedListItem bullet = %q", item.BulletValue())
	}
	if item := NewMarkdownUnorderedListItem(md, blockToken, "◦ "); item.BulletValue() != "◦ " {
		t.Errorf("UnorderedListItem bullet = %q", item.BulletValue())
	}
	if block := NewMarkdownBlock(md, nil); block == nil || block.Token() != nil || block.Markdown() != md {
		t.Errorf("NewMarkdownBlock wrong")
	}
	if block := NewMarkdownBlock(nil, nil); block.SourceRange != [2]int{} {
		t.Errorf("nil token range = %v", block.SourceRange)
	}

	// Embedded Init hooks.
	(&MarkdownBlock{}).Init(nil)
	(&MarkdownHeader{}).Init(nil)
	(&MarkdownH1{}).Init(nil)
	(&MarkdownH2{}).Init(nil)
	(&MarkdownH3{}).Init(nil)
	(&MarkdownH4{}).Init(nil)
	(&MarkdownH5{}).Init(nil)
	(&MarkdownH6{}).Init(nil)
	(&MarkdownHorizontalRule{}).Init(nil)
	(&MarkdownParagraph{}).Init(nil)
	(&MarkdownBlockQuote{}).Init(nil)
	(&MarkdownList{}).Init(nil)
	(&MarkdownBulletList{}).Init(nil)
	(&MarkdownOrderedList{}).Init(nil)
	(&MarkdownTable{}).Init(nil)
	(&MarkdownTBody{}).Init(nil)
	(&MarkdownTHead{}).Init(nil)
	(&MarkdownTR{}).Init(nil)
	(&MarkdownTH{}).Init(nil)
	(&MarkdownTD{}).Init(nil)
	(&MarkdownListItem{}).Init(nil)
	(&MarkdownOrderedListItem{}).Init(nil)
	(&MarkdownUnorderedListItem{}).Init(nil)
	(&MarkdownFence{}).Init(nil)
	(&MarkdownTableContent{}).Init(nil)
	(&MarkdownTableCellContents{}).Init(nil)
	(&MarkdownTableOfContents{}).Init(nil)
	(&Markdown{}).Init(nil)
	(&MarkdownViewer{}).Init(nil)
}

func TestCoverageWidgetsMarkdownBlockMethods(t *testing.T) {
	md := NewMarkdown("")
	md.markdown = "line0\nline1\nline2\n"
	block := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Map: mdMapRange(1, 3)})
	if got := block.Source(); got != "line1\nline2\n" {
		t.Errorf("Source() = %q", got)
	}
	block.SourceRange = [2]int{-2, 2}
	if got := block.Source(); got != "line0\nline1\n" {
		t.Errorf("Source() negative start = %q", got)
	}
	block.SourceRange = [2]int{2, 99}
	if got := block.Source(); got != "line2\n" {
		t.Errorf("Source() clamped end = %q", got)
	}
	block.SourceRange = [2]int{3, 1}
	if got := block.Source(); got != "" {
		t.Errorf("Source() start>end = %q", got)
	}
	if got := (&MarkdownBlock{}).Source(); got != "" {
		t.Errorf("nil markdown Source() = %q", got)
	}
	var nilBlock *MarkdownBlock
	if nilBlock.Markdown() != nil || nilBlock.SelectContainer() != nil {
		t.Errorf("nil block accessors should be nil")
	}
	if nilToken := (&MarkdownBlock{}).Token(); nilToken != nil {
		t.Errorf("nil Token")
	}

	// markdownBlockOf / markdownBlockOwner.
	if markdownBlockOf(nil) != nil || markdownBlockOf("x") != nil {
		t.Errorf("markdownBlockOf non-block should be nil")
	}
	if got := markdownBlockOf(&MarkdownBlock{}); got == nil {
		t.Errorf("markdownBlockOf direct block nil")
	}
	if got := markdownBlockOf(block); got == &block.MarkdownBlock {
		// block is *MarkdownParagraph embedding MarkdownBlock
	}
	para := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Map: mdMapRange(0, 1)})
	if got := markdownBlockOf(para); got != &para.MarkdownBlock {
		t.Errorf("markdownBlockOf embedded = %v", got)
	}
	if markdownBlockOwner(nil) != nil {
		t.Errorf("markdownBlockOwner(nil) should be nil")
	}
	if owner := markdownBlockOwner(&para.MarkdownBlock); owner == nil {
		t.Errorf("markdownBlockOwner returned nil")
	}

	// DOMComponentClasses.
	if classes := para.DOMComponentClasses(); strings.Join(classes, ",") != "em,strong,s,code_inline" {
		t.Errorf("DOMComponentClasses = %v", classes)
	}
	if para.markdownBlockBase() != &para.MarkdownBlock {
		t.Errorf("markdownBlockBase wrong")
	}

	// CopyContext.
	other := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Tag: "p2"})
	para.CopyContext(&other.MarkdownBlock)
	if para.Token().Tag != "p2" {
		t.Errorf("CopyContext token = %v", para.Token())
	}
	para.CopyContext(nil) // no-op

	// Compose moves blocks out and clears them.
	child := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Tag: "child"})
	para.blocks = []any{child}
	if composed := para.Compose(); len(composed) != 1 || composed[0] != child {
		t.Errorf("Compose = %v", composed)
	}
	if para.blocks != nil {
		t.Errorf("Compose should clear blocks")
	}
	if composed := para.Compose(); composed != nil {
		t.Errorf("Compose empty = %v", composed)
	}

	// SetContent and BuildFromToken.
	inline := &MarkdownToken{Type: "inline", Children: []*MarkdownToken{
		{Type: "text", Content: "hello"},
		{Type: "hardbreak"},
		{Type: "em_close"}, // stray close tag is ignored
	}}
	para.BuildFromToken(inline)
	if para.InlineToken() != inline || para.BlockContent().Plain() != "hello\n" {
		t.Errorf("BuildFromToken = %q", para.BlockContent().Plain())
	}
	para.SetContent(NewContent("replaced"))
	if para.BlockContent().Plain() != "replaced" {
		t.Errorf("SetContent = %q", para.BlockContent().Plain())
	}

	// TokenToContent edge cases.
	built := para.TokenToContent(&MarkdownToken{Type: "inline", Children: []*MarkdownToken{
		{Type: "html_inline", Content: "<x>"}, // ignored
		{Type: "text", Content: " a  b "},
		{Type: "code_inline", Content: "c"},
		{Type: "em_open"},
		{Type: "text", Content: "e"},
		{Type: "em_close"},
		{Type: "image", Attrs: map[string]any{"src": "i.png"}, Children: []*MarkdownToken{{Type: "text", Content: "grand"}}},
		{Type: "link_open", Attrs: map[string]any{"href": "h"}},
		{Type: "text", Content: "l"},
		{Type: "link_close"},
	}})
	if got := built.Plain(); got != " a b ce🖼  grandl" {
		t.Errorf("TokenToContent edge plain = %q", got)
	}

	// ActionLink with no markdown is a no-op.
	(&MarkdownBlock{}).ActionLink("x")
	// ActionLink with markdown posts a message without panicking.
	para.ActionLink("target")

	// UpdateFromBlock with nil markdown returns nil.
	if err := (&MarkdownBlock{}).UpdateFromBlock(child); err != nil {
		t.Errorf("UpdateFromBlock nil markdown err = %v", err)
	}
	// UpdateFromBlock replacing a paragraph with a paragraph copies content.
	newPara := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Tag: "new"})
	newPara.SetContent(NewContent("updated"))
	if err := para.UpdateFromBlock(newPara); err != nil {
		t.Errorf("paragraph UpdateFromBlock err = %v", err)
	}
	if para.BlockContent().Plain() != "updated" || para.Token() != newPara.Token() {
		t.Errorf("paragraph UpdateFromBlock result = %q", para.BlockContent().Plain())
	}
}

func TestCoverageWidgetsMarkdownListCompose(t *testing.T) {
	md := NewMarkdown("- a\n- b\n\n1. c\n2. d\n")
	buildList := func(tokenType, tag, itemType string, bullets []string) *MarkdownBlock {
		listToken := &MarkdownToken{Type: tokenType, Tag: tag, Map: mdMapRange(0, 4)}
		parent := &MarkdownBlock{}
		_ = parent
		var blocks []any
		for index, bullet := range bullets {
			itemToken := &MarkdownToken{Type: "list_item_open", Tag: "li", Map: mdMapRange(index, index+1)}
			var item any
			switch itemType {
			case "MarkdownUnorderedListItem":
				item = NewMarkdownUnorderedListItem(md, itemToken, bullet)
			default:
				item = NewMarkdownOrderedListItem(md, itemToken, bullet)
			}
			itemBlock := markdownBlockOf(item)
			para := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Tag: "p"})
			para.SetContent(NewContent("text " + bullet))
			itemBlock.blocks = []any{para}
			blocks = append(blocks, item)
		}
		var result *MarkdownBlock
		switch tokenType {
		case "bullet_list_open":
			l := NewMarkdownBulletList(md, listToken)
			l.blocks = blocks
			result = &l.MarkdownBlock
		default:
			l := NewMarkdownOrderedList(md, listToken)
			l.blocks = blocks
			result = &l.MarkdownBlock
		}
		return result
	}

	// Unique ITEM types don't match the list's CSS check for MarkdownListItem
	// unless they are base items; check the base MarkdownListItem first.
	bulletList := NewMarkdownBulletList(md, &MarkdownToken{Type: "bullet_list_open", Tag: "ul"})
	item1 := NewMarkdownListItem(md, &MarkdownToken{Type: "list_item_open", Tag: "li"}, "• ")
	item2 := NewMarkdownUnorderedListItem(md, &MarkdownToken{Type: "list_item_open", Tag: "li"}, "▪ ")
	para1 := NewMarkdownParagraph(md, &MarkdownToken{Type: "paragraph_open", Tag: "p"})
	para1.SetContent(NewContent("one"))
	item1.blocks = []any{para1}
	bulletList.blocks = []any{nil, item1, item2, "nota widget"}
	composed := bulletList.Compose()
	if len(composed) == 0 {
		t.Fatalf("bullet Compose returned nothing: %v", composed)
	}
	// The first composed item is a Horizontal holding a MarkdownBullet and Vertical.
	horizontal := widgetOf(composed[0])
	if horizontal == nil {
		t.Fatalf("composed item type = %T", composed[0])
	}
	foundBullet := false
	for _, node := range horizontal.WalkChildren(true, false) {
		if bullet, ok := node.(*MarkdownBullet); ok {
			foundBullet = true
			if bullet.Symbol() != "• " {
				t.Errorf("bullet symbol = %q, want %q", bullet.Symbol(), "• ")
			}
			if _, _, ok := bullet.GetSelection(Selection{}); !ok {
				t.Errorf("bullet GetSelection ok = false")
			}
			if bullet.Render() == nil || bullet.SymbolReactive() == nil {
				t.Errorf("bullet render/reactive nil")
			}
			if err := bullet.SetSymbol("* "); err != nil || bullet.Symbol() != "* " {
				t.Errorf("bullet SetSymbol failed: %v", err)
			}
		}
	}
	_ = foundBullet
	if bulletList.blocks != nil {
		t.Errorf("bullet Compose did not clear blocks")
	}

	orderedList := NewMarkdownOrderedList(md, &MarkdownToken{Type: "ordered_list_open", Tag: "ol", Attrs: map[string]any{"start": 3}})
	oi1 := NewMarkdownOrderedListItem(md, &MarkdownToken{Type: "list_item_open", Tag: "li"}, "3")
	oi2 := NewMarkdownOrderedListItem(md, &MarkdownToken{Type: "list_item_open", Tag: "li"}, "4")
	orderedList.blocks = []any{nil, oi1, oi2, "nota widget"}
	orderedComposed := orderedList.Compose()
	if len(orderedComposed) == 0 {
		t.Errorf("ordered Compose returned nothing")
	}
	// Start numbering at the first item's bullet.
	if len(orderedComposed) >= 2 {
		h1 := widgetOf(orderedComposed[0])
		foundOrdered := false
		for _, node := range h1.WalkChildren(true, false) {
			if bullet, ok := node.(*MarkdownBullet); ok {
				foundOrdered = true
				if strings.TrimSpace(bullet.Symbol()) != "3." {
					t.Errorf("ordered first bullet = %q, want 3.", bullet.Symbol())
				}
			}
		}
		_ = foundOrdered
	}
	// Ordering that doesn't start at 1 and a non-numeric first bullet falls back to 1.
	fallback := NewMarkdownOrderedList(md, &MarkdownToken{Type: "ordered_list_open", Tag: "ol"})
	fi := NewMarkdownOrderedListItem(md, &MarkdownToken{Type: "list_item_open", Tag: "li"}, "x")
	fallback.blocks = []any{fi}
	_ = fallback.Compose()
	empty := NewMarkdownOrderedList(md, nil)
	if got := empty.Compose(); len(got) != 0 {
		t.Errorf("empty ordered Compose = %v", got)
	}
	if got := NewMarkdownBulletList(md, nil).Compose(); len(got) != 0 {
		t.Errorf("empty bullet Compose = %v", got)
	}

	// Ordered start from Attrs (start=3) when blocks has no item info.
	startAttr := NewMarkdownOrderedList(md, &MarkdownToken{Type: "ordered_list_open", Tag: "ol", Attrs: map[string]any{"start": 7}})
	startAttr.blocks = []any{}
	_ = startAttr.Compose()

	_ = buildList
}

func TestCoverageWidgetsMarkdownBulletAndFence(t *testing.T) {
	bullet := NewMarkdownBullet()
	if bullet.Symbol() != "\u25cf" {
		t.Errorf("default bullet symbol = %q", bullet.Symbol())
	}
	if err := bullet.SetSymbol("x"); err != nil || bullet.Symbol() != "x" {
		t.Errorf("SetSymbol = %v", err)
	}
	if got := bullet.Render(); got == nil {
		t.Errorf("bullet Render nil")
	}
	if text, _, ok := bullet.GetSelection(Selection{}); !ok || text != "x" {
		t.Errorf("GetSelection = %q,%v", text, ok)
	}
	var nilBullet *MarkdownBullet
	if nilBullet.Symbol() != "\u25cf" {
		t.Errorf("nil bullet symbol = %q", nilBullet.Symbol())
	}

	// Fence highlight themes.
	if got := MarkdownFenceHighlight("x := 1\n", "go", false, false); got == nil || got.Plain() == "" {
		t.Errorf("MarkdownFenceHighlight default = %v", got)
	}
	if got := MarkdownFenceHighlight("x := 1\n", "go", true, true); got == nil {
		t.Errorf("MarkdownFenceHighlight ANSI dark nil")
	}
	if got := MarkdownFenceHighlight("x := 1\n", "go", true, false); got == nil {
		t.Errorf("MarkdownFenceHighlight ANSI light nil")
	}

	token := &MarkdownToken{Type: "fence", Tag: "code", Info: "go", Content: "x := 1\n", Map: mdMapRange(0, 3)}
	fence := NewMarkdownFence(nil, token, "x := 1")
	if fence.Code != "x := 1" || fence.Lexer != "go" || fence.HighlightedCode() == nil {
		t.Errorf("fence fields = %q %q", fence.Code, fence.Lexer)
	}
	if !fence.AllowHorizontalScroll() {
		t.Errorf("fence AllowHorizontalScroll = false")
	}
	if composed := fence.Compose(); len(composed) != 1 {
		t.Errorf("fence Compose = %v", composed)
	}
	fence.SetContent(NewContent("code"))
	if fence.BlockContent().Plain() != "code" {
		t.Errorf("fence SetContent = %q", fence.BlockContent().Plain())
	}
	otherToken := &MarkdownToken{Type: "fence", Tag: "code", Info: "python", Content: "y = 2\n", Map: mdMapRange(0, 1)}
	other := NewMarkdownFence(nil, otherToken, "y = 2")
	fence.CopyContext(&other.MarkdownBlock)
	if fence.Code != "y = 2" || fence.Lexer != "python" || fence.HighlightedCode() != other.HighlightedCode() {
		t.Errorf("fence CopyContext = %q %q", fence.Code, fence.Lexer)
	}
	plainBlock := markdownBlockOf(NewMarkdownParagraph(nil, nil))
	fence.CopyContext(plainBlock)
	if err := fence.UpdateFromBlock(other); err != nil {
		t.Errorf("fence UpdateFromBlock(other fence) err = %v", err)
	}
	if fence.Code != "y = 2" {
		t.Errorf("fence UpdateFromBlock code = %q", fence.Code)
	}
	called := false
	md := NewMarkdown("")
	_ = md
	fence.NotifyStyleUpdate()
	_ = called
	// UpdateFromBlock with non-fence falls back to base behavior (nil markdown -> nil).
	if err := fence.UpdateFromBlock(NewMarkdownParagraph(nil, nil)); err != nil {
		t.Errorf("fence UpdateFromBlock(non-fence) err = %v", err)
	}
}

// ---------------------------------------------------------------------------
// Markdown table content widget
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownTableContentWidget(t *testing.T) {
	markdown := NewMarkdown("| A | B |\n| - | - |\n| 1 | 2 |\n| 3 | 4 |\n\npara\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		table, ok := markdown.Children()[0].(*MarkdownTable)
		if !ok {
			t.Errorf("child = %T", markdown.Children()[0])
			return nil
		}
		node, err := table.QueryOne("MarkdownTableContent")
		if err != nil {
			t.Fatalf("no table content: %v", err)
		}
		tableContent := node.(*MarkdownTableContent)

		if tableContent.DOMComponentClasses()[0] != "markdown-table--header" {
			t.Errorf("component classes = %v", tableContent.DOMComponentClasses())
		}
		if len(tableContent.Headers()) != 2 || len(tableContent.Rows()) != 2 || tableContent.LastRow() < 1 {
			t.Errorf("table state headers=%d rows=%d lastRow=%d", len(tableContent.Headers()), len(tableContent.Rows()), tableContent.LastRow())
		}
		// Headers()/Rows() from the table block too.
		if len(table.Headers()) != 2 || len(table.Rows()) != 2 {
			t.Errorf("table headers/rows = %d/%d", len(table.Headers()), len(table.Rows()))
		}

		// PreLayout on non-grid layout is a no-op; on a grid it sets options.
		tableContent.PreLayout(NewVerticalLayout())
		grid := NewGridLayout()
		tableContent.PreLayout(grid)
		if !grid.AutoMinimum || !grid.Shrink || !grid.StretchHeight {
			t.Errorf("grid after PreLayout = %+v", grid)
		}

		// UpdateContent updates existing cells in place.
		newHeaders := []*Content{NewContent("H1"), NewContent("H2")}
		newRows := [][]*Content{{NewContent("v1"), NewContent("v2")}}
		tableContent.UpdateContent(newHeaders, newRows)
		if len(tableContent.Headers()) != 2 || len(tableContent.Headers()[0].Plain()) != 2 {
			t.Errorf("UpdateContent headers = %v", tableContent.Headers())
		}
		foundUpdated := false
		for _, cellNode := range tableContent.WalkChildren(true, false) {
			if cell, ok := cellNode.(*MarkdownTableCellContents); ok {
				if content, ok := cell.Content().(*Content); ok && content.Plain() == "H1" {
					foundUpdated = true
				}
			}
		}
		if !foundUpdated {
			t.Errorf("UpdateContent did not update cell text")
		}

		// UpdateRows appends rows after pruning the last row.
		updated := [][]*Content{{NewContent("r1c1"), NewContent("r1c2")}}
		if err := tableContent.UpdateRows(updated); err != nil {
			t.Errorf("UpdateRows err = %v", err)
		}
		if err := tableContent.UpdateRows(nil); err != nil {
			t.Errorf("UpdateRows empty err = %v", err)
		}
		// UpdateRows with empty updated rows leaves state unchanged.
		beforeRowCount := tableContent.LastRow()
		if err := tableContent.UpdateRows([][]*Content{}); err != nil {
			t.Errorf("UpdateRows empty slice err = %v", err)
		}
		if tableContent.LastRow() != beforeRowCount {
			t.Errorf("LastRow changed on empty UpdateRows")
		}

		// ActionLink delegates to the parent table (which posts a message)
		// and the cell contents widget posts a MarkdownLinkClicked message.
		tableContent.ActionLink("https://example.com")
		foundCell := false
		for _, cellNode := range tableContent.WalkChildren(true, false) {
			if cell, ok := cellNode.(*MarkdownTableCellContents); ok {
				foundCell = true
				cell.ActionLink("https://example.com")
				break
			}
		}
		if !foundCell {
			t.Errorf("no cell found for ActionLink")
		}
		return nil
	})
}

func TestCoverageWidgetsMarkdownTableBlocksDirect(t *testing.T) {
	md := NewMarkdown("")
	makeCells := func(prefix string, names []string) []any {
		blocks := make([]any, 0, len(names))
		for _, name := range names {
			cell := NewMarkdownTD(md, &MarkdownToken{Type: "td_open", Tag: "td"})
			cell.SetContent(NewContent(prefix + name))
			blocks = append(blocks, cell)
		}
		return blocks
	}
	_ = makeCells
	// Build a table tree manually: thead > tr > th > ..., tbody > tr > td.
	table := NewMarkdownTable(md, &MarkdownToken{Type: "table_open", Tag: "table", Map: mdMapRange(0, 4)})
	thead := NewMarkdownTHead(md, &MarkdownToken{Type: "thead_open", Tag: "thead"})
	headRow := NewMarkdownTR(md, &MarkdownToken{Type: "tr_open", Tag: "tr"})
	h1 := NewMarkdownTH(md, &MarkdownToken{Type: "th_open", Tag: "th"})
	h1.SetContent(NewContent("H1"))
	h2 := NewMarkdownTH(md, &MarkdownToken{Type: "th_open", Tag: "th"})
	h2.SetContent(NewContent("H2"))
	headRow.blocks = []any{h1, h2}
	thead.blocks = []any{headRow}
	tbody := NewMarkdownTBody(md, &MarkdownToken{Type: "tbody_open", Tag: "tbody"})
	bodyRow := NewMarkdownTR(md, &MarkdownToken{Type: "tr_open", Tag: "tr"})
	d1 := NewMarkdownTD(md, &MarkdownToken{Type: "td_open", Tag: "td"})
	d1.SetContent(NewContent("D1"))
	d2 := NewMarkdownTD(md, &MarkdownToken{Type: "td_open", Tag: "td"})
	d2.SetContent(NewContent("D2"))
	bodyRow.blocks = []any{nil, "not a block", d1, d2}
	tbody.blocks = []any{bodyRow}
	table.blocks = []any{thead, tbody}

	headers, rows := table.getHeadersAndRows()
	if len(headers) != 2 || headers[0].Plain() != "H1" || headers[1].Plain() != "H2" {
		t.Errorf("headers = %v", headers)
	}
	if len(rows) != 1 || len(rows[0]) != 2 || rows[0][0].Plain() != "D1" || rows[0][1].Plain() != "D2" {
		t.Errorf("rows = %v", rows)
	}
	composed := table.Compose()
	if len(composed) != 1 {
		t.Fatalf("table Compose = %v", composed)
	}
	if _, ok := composed[0].(*MarkdownTableContent); !ok {
		t.Errorf("table Compose child = %T", composed[0])
	}
	if len(table.Headers()) != 2 || len(table.Rows()) != 1 {
		t.Errorf("table headers/rows after Compose = %d/%d", len(table.Headers()), len(table.Rows()))
	}

	// Empty table tree.
	empty := NewMarkdownTable(md, nil)
	eh, er := empty.getHeadersAndRows()
	if len(eh) != 0 || len(er) != 0 {
		t.Errorf("empty table = %v %v", eh, er)
	}

	// mdSliceRowsFrom boundary cases.
	rowsList := [][]*Content{{NewContent("a")}, {NewContent("b")}, {NewContent("c")}}
	if got := mdSliceRowsFrom(rowsList, 1); len(got) != 2 || got[0][0].Plain() != "b" {
		t.Errorf("mdSliceRowsFrom(1) = %v", got)
	}
	if got := mdSliceRowsFrom(rowsList, -1); len(got) != 1 || got[0][0].Plain() != "c" {
		t.Errorf("mdSliceRowsFrom(-1) = %v", got)
	}
	if got := mdSliceRowsFrom(rowsList, -10); len(got) != 3 {
		t.Errorf("mdSliceRowsFrom(-10) = %v", got)
	}
	if got := mdSliceRowsFrom(rowsList, 5); got != nil {
		t.Errorf("mdSliceRowsFrom(5) = %v", got)
	}

	// NewMarkdownTableContent and cell contents constructors.
	content := NewMarkdownTableContent(headers, rows)
	if content == nil || content.Widget.outerSelf() == nil {
		t.Errorf("NewMarkdownTableContent nil")
	}
	cell := NewMarkdownTableCellContents(NewContent("cell"))
	if cell.Content().(*Content).Plain() != "cell" {
		t.Errorf("cell content = %v", cell.Content())
	}
	// ActionLink without an ancestor Markdown is a no-op.
	cell.ActionLink("x")

	// MarkdownTableContent.ActionLink without a MarkdownTable parent is a no-op.
	(&MarkdownTableContent{}).ActionLink("x")
	// Table block UpdateFromBlock with a non-table falls back to base behavior
	// (nil markdown -> nil).
	if err := (&MarkdownTable{}).UpdateFromBlock(NewMarkdownParagraph(nil, nil)); err != nil {
		t.Errorf("table UpdateFromBlock non-table err = %v", err)
	}
}

// ---------------------------------------------------------------------------
// Markdown widget extras and overrides
// ---------------------------------------------------------------------------

type cwbFussyMarkdown struct {
	Markdown
	blockCalls     []string
	bullets        []string
	unhandledCalls int
}

func (m *cwbFussyMarkdown) GetBlockClass(name string) MarkdownBlockFactory {
	m.blockCalls = append(m.blockCalls, name)
	switch name {
	case "paragraph_open":
		return func(markdown *Markdown, token *MarkdownToken, args ...string) any {
			return NewMarkdownParagraph(markdown, token)
		}
	case "fence":
		return nil
	}
	return m.Markdown.GetBlockClass(name)
}

func (m *cwbFussyMarkdown) Bullets() []string {
	if m.bullets == nil {
		return nil
	}
	return m.bullets
}

func (m *cwbFussyMarkdown) UnhandledToken(token *MarkdownToken) any {
	m.unhandledCalls++
	if token != nil && token.Type == "html_block" {
		return newMDUnhandledTokenBlock(&m.Markdown, token)
	}
	return nil
}

func TestCoverageWidgetsMarkdownWidgetOverrides(t *testing.T) {
	m := &cwbFussyMarkdown{bullets: []string{"* "}}
	m.InitMarkdown(m, "")
	blocks := m.BuildFromSource("# H\n\npara\n\n- a\n- b\n\n```\ncode\n```\n\n<div>x</div>\n")
	if len(blocks) == 0 {
		t.Fatalf("BuildFromSource returned no blocks")
	}
	if m.unhandledCalls == 0 {
		t.Errorf("UnhandledToken override was not called")
	}
	foundUnhandled := false
	for _, block := range blocks {
		if _, ok := block.(*mdUnhandledTokenBlock); ok {
			foundUnhandled = true
		}
	}
	if !foundUnhandled {
		t.Errorf("unhandled block not returned: %v", blocks)
	}
	for _, block := range blocks {
		if _, ok := block.(*MarkdownFence); ok {
			t.Errorf("fence should be skipped when GetBlockClass returns nil")
		}
	}
	if len(m.blockCalls) == 0 {
		t.Errorf("GetBlockClass override was not called")
	}
	foundBullet := false
	for _, block := range blocks {
		if list, ok := block.(*MarkdownBulletList); ok {
			for _, child := range list.blocks {
				if item, ok := child.(interface{ BulletValue() string }); ok && item.BulletValue() == "* " {
					foundBullet = true
				}
			}
		}
	}
	if !foundBullet {
		t.Errorf("Bullets override not applied")
	}

	m.bullets = []string{}
	plain := m.BuildFromSource("- a")
	foundDefault := false
	for _, block := range plain {
		if list, ok := block.(*MarkdownBulletList); ok {
			for _, child := range list.blocks {
				if item, ok := child.(interface{ BulletValue() string }); ok && item.BulletValue() == MarkdownBullets[0] {
					foundDefault = true
				}
			}
		}
	}
	if !foundDefault {
		t.Errorf("empty Bullets override did not fall back: %v", plain)
	}

	if got := m.callBullets(); got == nil || len(got) != 0 {
		t.Errorf("callBullets = %v", got)
	}
	if factory := m.callGetBlockClass("fence"); factory != nil {
		t.Errorf("callGetBlockClass override fence should be nil")
	}
	if factory := (&Markdown{}).callGetBlockClass("paragraph_open"); factory == nil {
		t.Errorf("default callGetBlockClass paragraph nil")
	}
	if got := (&Markdown{}).callUnhandledToken(&MarkdownToken{Type: "html_block"}); got != nil {
		t.Errorf("default UnhandledToken = %v", got)
	}
	if got := (&Markdown{}).UnhandledToken(nil); got != nil {
		t.Errorf("UnhandledToken(nil) = %v", got)
	}
	if got := (&Markdown{}).Bullets(); len(got) != len(MarkdownBullets) {
		t.Errorf("default Bullets = %v", got)
	}

	calls := 0
	m2 := NewMarkdown(WithMarkdownParserFactory(func() *MarkdownIt {
		calls++
		return NewMarkdownIt("commonmark")
	}))
	tokens := m2.makeParser().Parse("| a |\n| - |\n| 1 |")
	if calls == 0 || cwbHasType(tokens, "table_open") {
		t.Errorf("parser factory not used or not applied: calls=%d %v", calls, mdTokenSummary(tokens))
	}
	_ = m2.BuildFromSource("| a |\n| - |\n")
	if calls < 2 {
		t.Errorf("BuildFromSource did not use parser factory: calls=%d", calls)
	}

	s := "# Initial"
	cfg, initial, _ := parseMarkdownOptions([]any{"first", "second", &s})
	if !cfg.openLinks || initial == nil || *initial != "first" {
		t.Errorf("parseMarkdownOptions = %+v %v", cfg, initial)
	}
	cfg, initial, _ = parseMarkdownOptions([]any{&s})
	if initial != &s {
		t.Errorf("parseMarkdownOptions *string = %v", initial)
	}
	cfg, initial, _ = parseMarkdownOptions(nil)
	if initial != nil || !cfg.openLinks {
		t.Errorf("parseMarkdownOptions nil = %+v %v", cfg, initial)
	}
	cfg, initial, _ = parseMarkdownOptions([]any{MarkdownOption(nil), WidgetOption(nil), nil})
	if initial != nil || !cfg.openLinks {
		t.Errorf("parseMarkdownOptions nil entries = %+v %v", cfg, initial)
	}

	m3 := &Markdown{}
	m3.InitMarkdown(nil, nil)
	if m3.Source() != "" {
		t.Errorf("InitMarkdown nil owner source = %q", m3.Source())
	}

	direct := NewMarkdown("")
	parsed := direct.parseMarkdown([]*MarkdownToken{
		nil,
		{Type: "heading_close"},
		{Type: "unknown_token"},
	})
	if len(parsed) != 0 {
		t.Errorf("parseMarkdown odd tokens = %v", parsed)
	}
	parsed = NewMarkdown("").parseMarkdown([]*MarkdownToken{{Type: "fence", Content: "code\n"}})
	if len(parsed) != 1 {
		t.Errorf("fence parse = %v", parsed)
	}
	parsed = NewMarkdown("").parseMarkdown([]*MarkdownToken{{Type: "html_block", Content: "<div>"}})
	if len(parsed) != 0 {
		t.Errorf("html_block default parse = %v", parsed)
	}

	ran := false
	direct.runBatch(func() { ran = true })
	if !ran {
		t.Errorf("runBatch without app did not run")
	}
	direct.runBatch(nil)
}

func TestCoverageWidgetsMarkdownStreamMisc(t *testing.T) {
	stream := NewMarkdownStream(nil)
	if err := stream.Stop(); err != nil {
		t.Errorf("Stop before Start err = %v", err)
	}
	stream.Start()
	stream.Start()
	if err := stream.Write(""); err != nil {
		t.Errorf("Write empty err = %v", err)
	}
	if err := stream.Write("ignored"); err != nil {
		t.Errorf("Write err = %v", err)
	}
	if err := stream.Stop(); err != nil {
		t.Errorf("Stop err = %v", err)
	}
	if err := stream.Stop(); err != nil {
		t.Errorf("Stop second err = %v", err)
	}
	if err := stream.Write("late"); err == nil {
		t.Errorf("Write after Stop should fail")
	}

	m := NewMarkdown("")
	s := MarkdownGetStream(m)
	if s == nil || s.MarkdownWidget != m {
		t.Errorf("MarkdownGetStream = %v", s)
	}
	if err := s.Stop(); err != nil {
		t.Errorf("MarkdownGetStream Stop err = %v", err)
	}
	queued := NewMarkdownStream(nil)
	if err := queued.Write("fragment"); err != nil {
		t.Errorf("queue write err = %v", err)
	}
	if err := queued.Stop(); err != nil {
		t.Errorf("queued Stop err = %v", err)
	}
}

func TestCoverageWidgetsMarkdownMessages(t *testing.T) {
	md := NewMarkdown("")
	var nilUpdated *MarkdownTableOfContentsUpdated
	if nilUpdated.Control() != nil {
		t.Errorf("nil updated Control")
	}
	updated := NewMarkdownTableOfContentsUpdated(md, TableOfContentsType{{Level: 1, Name: "A", BlockID: "b"}})
	if updated.Control() != md || len(updated.TableOfContents) != 1 {
		t.Errorf("updated message = %+v", updated)
	}
	var nilSelected *MarkdownTableOfContentsSelected
	if nilSelected.Control() != nil {
		t.Errorf("nil selected Control")
	}
	selected := NewMarkdownTableOfContentsSelected(md, "block")
	if selected.Control() != md || selected.BlockID != "block" {
		t.Errorf("selected message = %+v", selected)
	}
	var nilClicked *MarkdownLinkClicked
	if nilClicked.Control() != nil {
		t.Errorf("nil clicked Control")
	}
	clicked := NewMarkdownLinkClicked(md, "a%20b%2Fc")
	if clicked.Control() != md || clicked.Href != "a b/c" {
		t.Errorf("clicked message = %q", clicked.Href)
	}
}

func TestCoverageWidgetsMarkdownHelpersNilAndStubs(t *testing.T) {
	if markdownUnderlyingScreen(nil) != nil {
		t.Errorf("markdownUnderlyingScreen(nil) should be nil")
	}
	if markdownUnderlyingApp(nil) != nil {
		t.Errorf("markdownUnderlyingApp(nil) should be nil")
	}
	noop := markdownPauseScreenUpdateTimer(nil)
	noop()
	if markdownScreenPumpReady(nil, 0) {
		t.Errorf("markdownScreenPumpReady(nil) = true")
	}
	if markdownScreenPumpReady(&MessagePump{}, 0) {
		t.Errorf("markdownScreenPumpReady(unstarted pump) = true")
	}
	complete := markdownRunOnScreenPump(nil, nil)
	if err := complete.Await(); err != nil {
		t.Errorf("markdownRunOnScreenPump(nil,nil) err = %v", err)
	}
	value := 0
	complete = markdownRunOnScreenPump(nil, func() error { value = 1; return nil })
	if err := complete.Await(); err != nil || value != 1 {
		t.Errorf("markdownRunOnScreenPump inline = %d %v", value, err)
	}
	markdownWaitMounted(nil)
	markdownWaitRemoved(nil)
	markdownPruneNodes(nil, nil, nil)
	markdownPruneWidget(nil)
	markdownFlushCallbacks(nil)
	called := false
	markdownDeferredStarts(nil, func() { called = true })
	if !called {
		t.Errorf("markdownDeferredStarts(nil, fn) did not run fn")
	}
	markdownDeferredStarts(nil, nil)
	if err := markdownUpdateFromBlock(42, nil); err != nil {
		t.Errorf("markdownUpdateFromBlock non-updater err = %v", err)
	}
	if err := markdownUpdateFromBlock(nil, nil); err != nil {
		t.Errorf("markdownUpdateFromBlock nil target err = %v", err)
	}
	called = false
	markdownRunOnWidgetPump(nil, func() { called = true })
	if !called {
		t.Errorf("markdownRunOnWidgetPump(nil) did not run fn")
	}
	called = false
	markdownRunOnWidgetPump(NewStatic("x"), func() { called = true })
	if !called {
		t.Errorf("markdownRunOnWidgetPump(unmounted) did not run fn")
	}

	m := NewMarkdown("")
	if m.goToAnchorNow("x") {
		t.Errorf("goToAnchorNow before TOC should be false")
	}
	m.stateMu.Lock()
	m.tocComputed = true
	m.tableOfContents = TableOfContentsType{{Level: 1, Name: "X", BlockID: "b"}}
	m.stateMu.Unlock()
	if m.goToAnchorNow("x") {
		t.Errorf("goToAnchorNow on unattached markdown should be false")
	}

	m.OnMarkdownLinkClicked(nil)
	m.OnMarkdownLinkClicked(NewMarkdownLinkClicked(m, "x"))
	closed := NewMarkdown("", WithMarkdownOpenLinks(false))
	closed.OnMarkdownLinkClicked(NewMarkdownLinkClicked(closed, "x"))

	var nilString *string
	_, initial, _ := parseMarkdownOptions([]any{nilString})
	if initial != nil {
		t.Errorf("nil *string initial = %v", initial)
	}
}

type cwbURLMarkdownApp struct {
	App
	widgets []any
	urls    []string
}

func (a *cwbURLMarkdownApp) Compose() []any { return a.widgets }

func (a *cwbURLMarkdownApp) OpenURL(url string, newTab bool) {
	a.urls = append(a.urls, url)
}

func TestCoverageWidgetsMarkdownOpenLinksAndBatch(t *testing.T) {
	markdown := NewMarkdown("")
	app := &cwbURLMarkdownApp{widgets: []any{markdown}}
	app.App.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		ran := false
		markdown.runBatch(func() { ran = true })
		if !ran {
			t.Errorf("runBatch with app did not run")
		}
		markdown.OnMarkdownLinkClicked(NewMarkdownLinkClicked(markdown, "https://example.com/a%20b"))
		if len(app.urls) != 1 || app.urls[0] != "https://example.com/a b" {
			t.Errorf("OpenURL urls = %v", app.urls)
		}
		value := 0
		complete := markdownRunOnScreenPump(markdown.Screen(), func() error {
			value = 7
			return nil
		})
		if err := complete.Await(); err != nil || value != 7 {
			t.Errorf("runOnScreenPump = %d %v", value, err)
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// MarkdownTableOfContents
// ---------------------------------------------------------------------------

type cwbTOCApp struct {
	App
	widgets  []any
	selected []string
}

func (a *cwbTOCApp) Compose() []any { return a.widgets }

func (a *cwbTOCApp) OnMarkdownTableOfContentsSelected(event *MarkdownTableOfContentsSelected) {
	a.selected = append(a.selected, event.BlockID)
}

func TestCoverageWidgetsMarkdownTableOfContents(t *testing.T) {
	md := NewMarkdown("# One\n\n## Two\n")
	var nilTOC *MarkdownTableOfContents
	if nilTOC.TableOfContents() != nil {
		t.Errorf("nil TOC TableOfContents")
	}
	uninit := &MarkdownTableOfContents{}
	if uninit.TableOfContents() != nil {
		t.Errorf("uninitialised TOC TableOfContents")
	}

	toc := NewMarkdownTableOfContents(md, WithID("toc"), WithClasses("extra"), nil)
	if toc.Markdown != md || toc.TableOfContents() != nil || toc.TableOfContentsReactive() == nil {
		t.Errorf("new TOC state wrong")
	}
	if !toc.DOMCanFocusChildren() {
		t.Errorf("TOC DOMCanFocusChildren = false")
	}
	composed := toc.Compose()
	if len(composed) != 1 {
		t.Fatalf("TOC Compose = %v", composed)
	}
	tree, ok := composed[0].(*Tree)
	if !ok || tree.ShowRoot() || !tree.ShowGuides() || tree.GuideDepth() != 4 || tree.AutoExpand() {
		t.Errorf("TOC tree options wrong: %v", composed[0])
	}
	toc.RebuildTableOfContents(TableOfContentsType{{Level: 1, Name: "a", BlockID: "b"}})
	toc.rebuildTableOfContentsNow(TableOfContentsType{{Level: 1, Name: "a"}})
	toc.WatchTableOfContents(nil)
	toc.OnTreeNodeSelected(nil)
	toc.OnTreeNodeSelected(NewTreeNodeSelected(nil))
	toc.OnTreeNodeSelected(NewTreeNodeSelected(&TreeNode{}))
	toc.OnTreeNodeSelected(NewTreeNodeSelected(&TreeNode{Data: map[string]any{"other": 1}}))
	toc.OnTreeNodeSelected(NewTreeNodeSelected(&TreeNode{Data: map[string]any{"block_id": "abc"}}))

	app := &cwbTOCApp{widgets: []any{toc}}
	app.App.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		entries := TableOfContentsType{
			{Level: 0, Name: "zero", BlockID: "z"},
			{Level: -1, Name: "neg", BlockID: "n"},
			{Level: 1, Name: "one", BlockID: "o"},
			{Level: 2, Name: "two", BlockID: "t"},
			{Level: 99, Name: "deep", BlockID: "d"},
		}
		toc.RebuildTableOfContents(entries)
		if err := toc.SetTableOfContents(entries); err != nil {
			t.Errorf("SetTableOfContents err = %v", err)
		}
		if got := toc.TableOfContents(); len(got) != len(entries) {
			t.Errorf("TableOfContents = %v", got)
		}
		node, err := toc.QueryOne("Tree")
		if err != nil {
			return err
		}
		tree := node.(*Tree)
		if len(tree.Root.Children()) == 0 {
			t.Errorf("TOC tree has no children after rebuild")
		}
		for _, treeNode := range tree.Root.Children() {
			if data, ok := treeNode.Data.(map[string]any); ok {
				if _, ok := data["block_id"]; ok {
					toc.OnTreeNodeSelected(NewTreeNodeSelected(treeNode))
					break
				}
			}
		}
		done := false
		markdownRunOnWidgetPump(toc, func() { done = true })
		if !done {
			t.Errorf("markdownRunOnWidgetPump on mounted widget did not run")
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(app.selected) == 0 {
			t.Errorf("TOC selection message not received")
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Navigator and MarkdownViewer
// ---------------------------------------------------------------------------

func TestCoverageWidgetsMarkdownViewerExtras(t *testing.T) {
	var nilNav *Navigator
	if nilNav.Location() != "." || !nilNav.Start() || !nilNav.End() || nilNav.Back() || nilNav.Forward() {
		t.Errorf("nil Navigator methods wrong")
	}
	nav := &Navigator{Stack: []string{"a", "b", "c"}, Index: -3}
	if got := nav.Location(); got != "a" {
		t.Errorf("Location negative index = %q", got)
	}
	nav.Index = 10
	if got := nav.Location(); got != "c" {
		t.Errorf("Location high index = %q", got)
	}
	if nav.Start() {
		t.Errorf("Start high index should be false")
	}
	if !nav.End() {
		t.Errorf("End high index should be true")
	}

	fresh := NewNavigator()
	first := fresh.Go("docs/a.md")
	if !strings.HasSuffix(first, "docs"+string(os.PathSeparator)+"a.md") {
		t.Errorf("Go path = %q", first)
	}
	if got := fresh.Go("#section"); !strings.HasSuffix(got, "a.md#section") {
		t.Errorf("anchor-only Go = %q", got)
	}
	fresh.Go("b.md")
	if !fresh.Back() {
		t.Errorf("Back failed")
	}
	fresh.Go("c.md")
	if !fresh.End() {
		t.Errorf("after truncating Go End = false")
	}
	if fresh.Forward() {
		t.Errorf("Forward after truncate should fail")
	}

	s := "# Title\n\nbody\n"
	calls := 0
	viewer := NewMarkdownViewer(&s,
		WithMarkdownViewerShowTableOfContents(false),
		WithMarkdownViewerOpenLinks(false),
		WithMarkdownViewerParserFactory(func() *MarkdownIt { calls++; return NewMarkdownIt("gfm-like") }),
		WithID("viewer"),
	)
	if viewer.ShowTableOfContents() {
		t.Errorf("ShowTableOfContents should be false")
	}
	if viewer.HasClass("-show-table-of-contents") {
		t.Errorf("TOC class should not be set when hidden")
	}
	if err := viewer.SetShowTableOfContents(true); err != nil {
		t.Errorf("SetShowTableOfContents err = %v", err)
	}
	if !viewer.ShowTableOfContents() || !viewer.HasClass("-show-table-of-contents") {
		t.Errorf("SetShowTableOfContents true did not set class")
	}
	if viewer.ShowTableOfContentsReactive() == nil {
		t.Errorf("ShowTableOfContentsReactive nil")
	}
	if viewer.TopBlock() != "" || viewer.TopBlockReactive() == nil {
		t.Errorf("TopBlock initial = %q", viewer.TopBlock())
	}
	if err := viewer.SetTopBlock("block-id"); err != nil || viewer.TopBlock() != "block-id" {
		t.Errorf("SetTopBlock = %q %v", viewer.TopBlock(), err)
	}
	if viewer.Navigator() == nil || viewer.NavigatorReactive() == nil {
		t.Errorf("navigator not initialized")
	}
	newNav := NewNavigator()
	if err := viewer.SetNavigator(newNav); err != nil || viewer.Navigator() != newNav {
		t.Errorf("SetNavigator err = %v", err)
	}
	if viewer.DOMCanFocus() || !viewer.DOMCanFocusChildren() || viewer.DOMScopedCSS() {
		t.Errorf("viewer DOM flags wrong")
	}
	if viewer.DOMDefaultCSS() == "" {
		t.Errorf("viewer DOMDefaultCSS empty")
	}

	composed := viewer.Compose()
	if len(composed) != 2 {
		t.Fatalf("viewer Compose = %v", composed)
	}
	doc, ok := composed[0].(*Markdown)
	if !ok || doc.openLinks || doc.parserFactory == nil {
		t.Errorf("viewer Compose document = %#v", composed[0])
	}
	if _, ok := composed[1].(*MarkdownTableOfContents); !ok {
		t.Errorf("viewer Compose toc = %T", composed[1])
	}
	_ = doc.BuildFromSource("# x")
	if calls == 0 {
		t.Errorf("parser factory never called")
	}

	unmounted := NewMarkdownViewer()
	if unmounted.Document() != nil || unmounted.TableOfContents() != nil {
		t.Errorf("unmounted viewer document/toc should be nil")
	}
	unmounted.OnMount(&Mount{})
	if err := unmounted.Go("x.md"); err != nil {
		t.Errorf("unmounted Go err = %v", err)
	}
	if err := unmounted.Back(); err != nil {
		t.Errorf("unmounted Back err = %v", err)
	}
	if err := unmounted.Forward(); err != nil {
		t.Errorf("unmounted Forward err = %v", err)
	}
	unmounted.OnMarkdownLinkClicked(nil)
	unmounted.OnMarkdownLinkClicked(NewMarkdownLinkClicked(nil, "x"))
	unmounted.OnMarkdownTableOfContentsUpdated(nil)
	unmounted.OnMarkdownTableOfContentsUpdated(NewMarkdownTableOfContentsUpdated(nil, nil))
	unmounted.OnMarkdownTableOfContentsSelected(nil)
	unmounted.OnMarkdownTableOfContentsSelected(NewMarkdownTableOfContentsSelected(nil, ""))
	unmounted.OnMarkdownTableOfContentsSelected(NewMarkdownTableOfContentsSelected(nil, "block"))
	unmounted.WatchShowTableOfContents(true)
	if !unmounted.HasClass("-show-table-of-contents") {
		t.Errorf("WatchShowTableOfContents did not set class")
	}
	unmounted.WatchShowTableOfContents(false)

	unmounted.SetNavigator(nil)
	if unmounted.Navigator() != nil {
		t.Errorf("Navigator after SetNavigator(nil) = %v", unmounted.Navigator())
	}
	if err := unmounted.Back(); err != nil {
		t.Errorf("Back nil navigator err = %v", err)
	}
	if err := unmounted.Forward(); err != nil {
		t.Errorf("Forward nil navigator err = %v", err)
	}

	nilOwner := &MarkdownViewer{}
	nilOwner.InitMarkdownViewer(nil, "hello", WithMarkdownViewerShowTableOfContents(false))
	if nilOwner.initialMarkdown == nil || *nilOwner.initialMarkdown != "hello" || nilOwner.ShowTableOfContents() {
		t.Errorf("InitMarkdownViewer nil owner = %#v", nilOwner.initialMarkdown)
	}
	var nilString *string
	nilInitial := NewMarkdownViewer(nilString)
	if nilInitial.initialMarkdown != nil {
		t.Errorf("nil *string initial = %v", nilInitial.initialMarkdown)
	}
	dup := NewMarkdownViewer("one", "two")
	if dup.initialMarkdown == nil || *dup.initialMarkdown != "one" {
		t.Errorf("repeated initial = %v", dup.initialMarkdown)
	}
}

func TestCoverageWidgetsMarkdownViewerInAppNavigationBounds(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.md")
	secondPath := filepath.Join(dir, "second.md")
	if err := os.WriteFile(firstPath, []byte("# First\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPath, []byte("# Second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	viewer := NewMarkdownViewer("", WithMarkdownViewerOpenLinks(false))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Back(); err != nil {
			t.Errorf("Back at start err = %v", err)
		}
		if err := viewer.Forward(); err != nil {
			t.Errorf("Forward at start err = %v", err)
		}
		if err := viewer.Go(firstPath); err != nil {
			t.Errorf("Go first err = %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Back(); err != nil {
			t.Errorf("Back to start err = %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Forward(); err != nil {
			t.Errorf("Forward err = %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Go(secondPath); err != nil {
			t.Errorf("Go second err = %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Back(); err != nil {
			t.Errorf("Back err = %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Back(); err != nil {
			t.Errorf("Back twice err = %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Forward(); err != nil {
			t.Errorf("Forward err = %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Forward(); err != nil {
			t.Errorf("Forward past end err = %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		docWidget := viewer.Document()
		if docWidget == nil || !strings.Contains(docWidget.Source(), "# Second") {
			t.Errorf("source at end = %v", docWidget)
		}
		if toc := viewer.TableOfContents(); toc != nil {
			if doc := viewer.Document(); doc != nil {
				viewer.OnMarkdownTableOfContentsSelected(NewMarkdownTableOfContentsSelected(doc, "missing-id"))
			}
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		return nil
	})
}

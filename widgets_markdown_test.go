package textual

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

type mdTestApp struct {
	App
	widgets []any
}

func mdNewApp(widgets ...any) *mdTestApp {
	app := &mdTestApp{widgets: widgets}
	app.Init(app)
	return app
}

func (a *mdTestApp) Compose() []any { return a.widgets }

func mdRunApp(t *testing.T, app any, fn func(*Pilot) error) {
	t.Helper()
	runner, ok := app.(interface {
		RunTest(func(*Pilot) error, ...RunTestOption) error
	})
	if !ok {
		t.Fatalf("app %T does not implement RunTest", app)
	}
	if err := runner.RunTest(fn); err != nil {
		t.Fatalf("RunTest failed: %v", err)
	}
}

// mdPause pauses the pilot while the screen update timer is stopped. Pilot.Pause
// invokes Screen.OnTimerUpdate on the screen pump; stopping the timer first
// keeps Go's timer goroutine from rendering concurrently with that call.
func mdPause(pilot *Pilot) error {
	if pilot == nil || pilot.App == nil {
		if pilot == nil {
			return nil
		}
		return pilot.Pause()
	}
	screen := pilot.App.Screen()
	resume := markdownPauseScreenUpdateTimer(screen)
	err := pilot.Pause()
	resume()
	return err
}

// mdClick clicks a widget while the screen update timer is stopped, so the
// internal Pilot.Pause does not race with Go's timer goroutine.
func mdClick(pilot *Pilot, widget any, options ...MouseOption) (bool, error) {
	if pilot == nil || pilot.App == nil {
		return pilot.Click(widget, options...)
	}
	screen := pilot.App.Screen()
	resume := markdownPauseScreenUpdateTimer(screen)
	clicked, err := pilot.Click(widget, options...)
	resume()
	return clicked, err
}

// mdNodeTypes returns the Go type names of the MarkdownBlock descendants of
// root in document order (mirroring the upstream test helper).
func mdNodeTypes(root any) []string {
	result := []string{}
	var visit func(node any)
	visit = func(node any) {
		for _, child := range domNodeOf(node).Children() {
			if markdownBlockOf(child) != nil {
				result = append(result, typeNameOf(child))
			}
			visit(child)
		}
	}
	visit(root)
	return result
}

func typeNameOf(value any) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", value), "*textual.")
}

// ---------------------------------------------------------------------------
// Parser tests
// ---------------------------------------------------------------------------

func mdTokenSummary(tokens []*MarkdownToken) []string {
	result := make([]string, 0, len(tokens))
	for _, token := range tokens {
		result = append(result, token.Type+":"+token.Tag+":"+token.Content)
	}
	return result
}

func mdCheckTokens(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("tokens mismatch:\n got: %v\nwant: %v", got, want)
	}
	for index := range got {
		if got[index] != want[index] {
			t.Fatalf("token %d = %q, want %q\nall: %v", index, got[index], want[index], got)
		}
	}
}

func TestMarkdownParserBasicBlocks(t *testing.T) {
	parser := NewMarkdownIt("gfm-like")
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			name:   "empty",
			source: "",
			want:   []string{},
		},
		{
			name:   "heading",
			source: "# Hello",
			want: []string{
				"heading_open:h1:",
				"inline::Hello",
				"heading_close:h1:",
			},
		},
		{
			name:   "setext heading",
			source: "Title\n=====",
			want: []string{
				"heading_open:h1:",
				"inline::Title",
				"heading_close:h1:",
			},
		},
		{
			name:   "paragraph",
			source: "Hello\nWorld",
			want: []string{
				"paragraph_open:p:",
				"inline::Hello\nWorld",
				"paragraph_close:p:",
			},
		},
		{
			name:   "thematic break",
			source: "---",
			want:   []string{"hr:hr:"},
		},
		{
			name:   "blockquote",
			source: "> Hello",
			want: []string{
				"blockquote_open:blockquote:",
				"paragraph_open:p:",
				"inline::Hello",
				"paragraph_close:p:",
				"blockquote_close:blockquote:",
			},
		},
		{
			name:   "bullet list",
			source: "- One\n- Two",
			want: []string{
				"bullet_list_open:ul:",
				"list_item_open:li:",
				"paragraph_open:p:",
				"inline::One",
				"paragraph_close:p:",
				"list_item_close:li:",
				"list_item_open:li:",
				"paragraph_open:p:",
				"inline::Two",
				"paragraph_close:p:",
				"list_item_close:li:",
				"bullet_list_close:ul:",
			},
		},
		{
			name:   "ordered list",
			source: "1. One\n2. Two",
			want: []string{
				"ordered_list_open:ol:",
				"list_item_open:li:",
				"paragraph_open:p:",
				"inline::One",
				"paragraph_close:p:",
				"list_item_close:li:",
				"list_item_open:li:",
				"paragraph_open:p:",
				"inline::Two",
				"paragraph_close:p:",
				"list_item_close:li:",
				"ordered_list_close:ol:",
			},
		},
		{
			name:   "fence",
			source: "```python\nx = 1\n```",
			want: []string{
				"fence:code:x = 1\n",
			},
		},
		{
			name:   "indented code",
			source: "    1",
			want: []string{
				"code_block:code:1\n",
			},
		},
		{
			name:   "table",
			source: "| One | Two |\n| :- | :- |\n| 1 | 2 |",
			want: []string{
				"table_open:table:",
				"thead_open:thead:",
				"tr_open:tr:",
				"th_open:th:",
				"inline::One",
				"th_close:th:",
				"th_open:th:",
				"inline::Two",
				"th_close:th:",
				"tr_close:tr:",
				"thead_close:thead:",
				"tbody_open:tbody:",
				"tr_open:tr:",
				"td_open:td:",
				"inline::1",
				"td_close:td:",
				"td_open:td:",
				"inline::2",
				"td_close:td:",
				"tr_close:tr:",
				"tbody_close:tbody:",
				"table_close:table:",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := parser.Parse(test.source)
			mdCheckTokens(t, mdTokenSummary(tokens), test.want)
		})
	}
}

func TestMarkdownParserInline(t *testing.T) {
	parser := NewMarkdownIt("gfm-like")
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			name:   "emphasis strong strike code",
			source: "*em* **strong** ~~gone~~ `code`",
			want: []string{
				"em_open:em:", "text::em", "em_close:em:",
				"text:: ", "strong_open:strong:", "text::strong", "strong_close:strong:",
				"text:: ", "s_open:s:", "text::gone", "s_close:s:",
				"text:: ", "code_inline:code:code",
			},
		},
		{
			name:   "link",
			source: "[text](https://example.com)",
			want: []string{
				"link_open:a:",
				"text::text",
				"link_close:a:",
			},
		},
		{
			name:   "autolink",
			source: "<https://example.com>",
			want: []string{
				"link_open:a:",
				"text::https://example.com",
				"link_close:a:",
			},
		},
		{
			name:   "image",
			source: "![alt](img.png)",
			want: []string{
				"image:img:alt",
			},
		},
		{
			name:   "hard and soft breaks",
			source: "a  \nb\nc",
			want: []string{
				"text::a", "hardbreak:br:", "text::b", "softbreak:br:", "text::c",
			},
		},
		{
			name:   "entity and escape",
			source: `&amp; \*not em\*`,
			want: []string{
				"text::& *not em*",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokens := parser.Parse(test.source)
			if len(tokens) < 2 || tokens[1].Type != "inline" {
				t.Fatalf("expected inline token, got %v", mdTokenSummary(tokens))
			}
			mdCheckTokens(t, mdTokenSummary(tokens[1].Children), test.want)
		})
	}
}

func TestMarkdownParserReferencesAndLazyContinuation(t *testing.T) {
	parser := NewMarkdownIt("gfm-like")
	source := "[foo]: /url \"title\"\n\n[link][foo]\n\n> quoted\nlazy\n"
	tokens := parser.Parse(source)
	foundLink := false
	for _, token := range tokens {
		if token.Type == "inline" {
			for _, child := range token.Children {
				if child.Type == "link_open" && child.AttrString("href") == "/url" {
					foundLink = true
				}
			}
		}
	}
	if !foundLink {
		t.Fatalf("reference link not resolved: %v", mdTokenSummary(tokens))
	}
	blockquotes := 0
	for _, token := range tokens {
		if token.Type == "blockquote_close" {
			blockquotes++
		}
	}
	if blockquotes != 1 {
		t.Fatalf("expected one blockquote, got %v", mdTokenSummary(tokens))
	}
	// Lazy continuation keeps "lazy" inside the blockquote paragraph.
	summary := mdTokenSummary(tokens)
	if len(tokens) < 8 || tokens[3].Type != "blockquote_open" || tokens[6].Type != "paragraph_close" {
		t.Fatalf("unexpected lazy continuation tokens: %v", summary)
	}
	if !strings.Contains(summary[5], "quoted\nlazy") {
		t.Fatalf("lazy continuation missing: %v", summary)
	}
}

// ---------------------------------------------------------------------------
// MarkdownBlock.TokenToContent
// ---------------------------------------------------------------------------

func mdInlineToken(t *testing.T, source string) *MarkdownToken {
	t.Helper()
	parser := NewMarkdownIt("gfm-like")
	tokens := parser.Parse(source)
	for _, token := range tokens {
		if token.Type == "inline" {
			return token
		}
	}
	t.Fatalf("no inline token in %q", source)
	return nil
}

func TestMarkdownTokenToContentSoftbreakLink(t *testing.T) {
	block := &MarkdownBlock{}
	token := mdInlineToken(t, "My site [has\nthis\nURL](https://example.com)")
	content := block.TokenToContent(token)
	if got := content.Plain(); got != "My site has this URL" {
		t.Fatalf("plain = %q", got)
	}
	expected := []Span{NewSpan(8, 20, StyleFromMeta(map[string]any{"@click": "link('https://example.com')"}))}
	if len(content.Spans()) != len(expected) {
		t.Fatalf("spans = %#v, want %#v", content.Spans(), expected)
	}
	span := content.Spans()[0]
	if span.Start != 8 || span.End != 20 {
		t.Fatalf("span range = (%d,%d), want (8,20)", span.Start, span.End)
	}
	style, ok := span.Style.(Style)
	if !ok {
		t.Fatalf("span style type = %T", span.Style)
	}
	if got := style.Meta["@click"]; got != "link('https://example.com')" {
		t.Fatalf("@click = %v", got)
	}
}

func TestMarkdownTokenToContentStylesAndImage(t *testing.T) {
	block := &MarkdownBlock{}
	token := mdInlineToken(t, "*em* **strong** ~~gone~~ `code` ![alt](img.png)")
	content := block.TokenToContent(token)
	wantPlain := "em strong gone code 🖼  alt"
	if got := content.Plain(); got != wantPlain {
		t.Fatalf("plain = %q, want %q", got, wantPlain)
	}
	if len(content.Spans()) != 5 {
		t.Fatalf("expected 5 spans, got %#v", content.Spans())
	}
	styles := make([]string, 0, len(content.Spans()))
	for _, span := range content.Spans() {
		switch value := span.Style.(type) {
		case string:
			styles = append(styles, value)
		case Style:
			styles = append(styles, fmt.Sprintf("meta:%v", value.Meta["@click"]))
		default:
			styles = append(styles, "?")
		}
	}
	joined := strings.Join(styles, ",")
	if !strings.Contains(joined, ".em") || !strings.Contains(joined, ".strong") ||
		!strings.Contains(joined, ".s") || !strings.Contains(joined, ".code_inline") ||
		!strings.Contains(joined, "meta:link('img.png')") {
		t.Fatalf("unexpected span styles: %v", joined)
	}
}

func TestMarkdownTokenToContentCollapsesWhitespace(t *testing.T) {
	block := &MarkdownBlock{}
	token := mdInlineToken(t, "a\t\tb   c")
	content := block.TokenToContent(token)
	if got := content.Plain(); got != "a b c" {
		t.Fatalf("plain = %q, want %q", got, "a b c")
	}
}

func TestMarkdownTokenToContentNoChildren(t *testing.T) {
	block := &MarkdownBlock{}
	content := block.TokenToContent(&MarkdownToken{Type: "inline"})
	if content.Plain() != "" {
		t.Fatalf("plain = %q", content.Plain())
	}
}

// ---------------------------------------------------------------------------
// Markdown widget integration
// ---------------------------------------------------------------------------

func TestMarkdownNodes(t *testing.T) {
	tests := []struct {
		name     string
		document string
		want     []string
	}{
		{"empty", "", []string{}},
		{"h1", "# Hello", []string{"MarkdownH1"}},
		{"h2", "## Hello", []string{"MarkdownH2"}},
		{"h3", "### Hello", []string{"MarkdownH3"}},
		{"h4", "#### Hello", []string{"MarkdownH4"}},
		{"h5", "##### Hello", []string{"MarkdownH5"}},
		{"h6", "###### Hello", []string{"MarkdownH6"}},
		{"hr", "---", []string{"MarkdownHorizontalRule"}},
		{"paragraph", "Hello", []string{"MarkdownParagraph"}},
		{"paragraph multiline", "Hello\nWorld", []string{"MarkdownParagraph"}},
		{"blockquote", "> Hello", []string{"MarkdownBlockQuote", "MarkdownParagraph"}},
		{"bullet list and paragraph", "- One\n-Two", []string{"MarkdownBulletList", "MarkdownParagraph"}},
		{
			"ordered list",
			"1. One\n2. Two",
			[]string{"MarkdownOrderedList", "MarkdownParagraph", "MarkdownParagraph"},
		},
		{"indented code", "    1", []string{"MarkdownFence"}},
		{"fence", "```\n1\n```", []string{"MarkdownFence"}},
		{"fence python", "```python\n1\n```", []string{"MarkdownFence"}},
		{"table", "| One | Two |\n| :- | :- |\n| 1 | 2 |", []string{"MarkdownTable"}},
		{
			"list with fence",
			"- One\n```\nTwo\n```\n- Three\n",
			[]string{
				"MarkdownBulletList", "MarkdownParagraph", "MarkdownFence",
				"MarkdownBulletList", "MarkdownParagraph",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			markdown := NewMarkdown(test.document)
			app := mdNewApp(markdown)
			mdRunApp(t, app, func(pilot *Pilot) error {
				if err := mdPause(pilot); err != nil {
					return err
				}
				got := mdNodeTypes(markdown)
				if len(got) != len(test.want) {
					t.Errorf("nodes = %v, want %v", got, test.want)
					return nil
				}
				for index := range got {
					if got[index] != test.want[index] {
						t.Errorf("node %d = %q, want %q (all %v)", index, got[index], test.want[index], got)
					}
				}
				return nil
			})
		})
	}
}

func TestMarkdownParagraphContentAndSpans(t *testing.T) {
	markdown := NewMarkdown("My site [has\nthis\nURL](https://example.com)\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 1 {
			t.Errorf("children = %d", len(children))
			return nil
		}
		paragraph, ok := children[0].(*MarkdownParagraph)
		if !ok {
			t.Errorf("child type = %T", children[0])
			return nil
		}
		content := paragraph.BlockContent()
		if got := content.Plain(); got != "My site has this URL" {
			t.Errorf("plain = %q", got)
		}
		if len(content.Spans()) != 1 || content.Spans()[0].Start != 8 || content.Spans()[0].End != 20 {
			t.Errorf("spans = %#v", content.Spans())
		}
		return nil
	})
}

func TestMarkdownHeadingIDsAndTOC(t *testing.T) {
	markdown := NewMarkdown("# One\n\n## Two\n\n# One\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		toc := markdown.TableOfContents()
		if len(toc) != 3 {
			t.Errorf("toc length = %d (%#v)", len(toc), toc)
			return nil
		}
		wantLevels := []int{1, 2, 1}
		wantNames := []string{"One", "Two", "One"}
		for index, entry := range toc {
			if entry.Level != wantLevels[index] || entry.Name != wantNames[index] {
				t.Errorf("entry %d = %#v", index, entry)
			}
			if !strings.HasPrefix(entry.BlockID, "heading-") {
				t.Errorf("entry %d id = %q", index, entry.BlockID)
			}
		}
		children := markdown.Children()
		header, ok := children[0].(*MarkdownH1)
		if !ok {
			t.Errorf("first child type = %T", children[0])
			return nil
		}
		if header.Level() != 1 {
			t.Errorf("level = %d", header.Level())
		}
		if header.ID() == "" || !strings.HasPrefix(header.ID(), "heading-one-") {
			t.Errorf("header id = %q", header.ID())
		}
		third, ok := children[2].(*MarkdownH1)
		if !ok {
			t.Errorf("third child type = %T", children[2])
			return nil
		}
		if third.ID() == header.ID() {
			t.Errorf("duplicate heading ids: %q", header.ID())
		}
		return nil
	})
}

func TestMarkdownTOCWidgetRebuild(t *testing.T) {
	document := "# One\n\n## Two\n\n### Three\n\n# Four\n"
	viewer := NewMarkdownViewer(document, WithMarkdownViewerShowTableOfContents(true))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		tocWidget := viewer.TableOfContents()
		if tocWidget == nil {
			t.Errorf("missing TOC widget")
			return nil
		}
		node, err := tocWidget.QueryOne("Tree")
		if err != nil {
			t.Errorf("missing Tree: %v", err)
			return nil
		}
		tree := node.(*Tree)
		if tree.ShowRoot() {
			t.Errorf("show_root should be false")
		}
		if !tree.ShowGuides() || tree.GuideDepth() != 4 || tree.AutoExpand() {
			t.Errorf("tree config: guides=%v depth=%d auto=%v", tree.ShowGuides(), tree.GuideDepth(), tree.AutoExpand())
		}
		rootChildren := tree.Root.Children()
		if len(rootChildren) != 2 {
			t.Errorf("root children = %d", len(rootChildren))
			return nil
		}
		if firstLabel := rootChildren[0].Label().Plain(); firstLabel != "Ⅰ One" {
			t.Errorf("first label = %q", firstLabel)
		}
		firstChildren := rootChildren[0].Children()
		if len(firstChildren) != 1 {
			t.Errorf("first children = %d", len(firstChildren))
			return nil
		}
		if secondLabel := firstChildren[0].Label().Plain(); secondLabel != "Ⅱ Two" {
			t.Errorf("second label = %q", secondLabel)
		}
		secondChildren := firstChildren[0].Children()
		if len(secondChildren) != 1 || secondChildren[0].Label().Plain() != "Ⅲ Three" {
			t.Errorf("third level labels = %v", secondChildren)
		}
		if len(rootChildren[1].Children()) != 0 || rootChildren[1].Label().Plain() != "Ⅰ Four" {
			t.Errorf("fourth label = %q children=%d", rootChildren[1].Label().Plain(), len(rootChildren[1].Children()))
		}
		if got := tocWidget.TableOfContents(); len(got) != 4 {
			t.Errorf("toc data length = %d", len(got))
		}
		return nil
	})
}

func TestMarkdownTOCHeadingsLookLikeMarkup(t *testing.T) {
	document := "# Hey [[/test]]"
	viewer := NewMarkdownViewer(document, WithMarkdownViewerShowTableOfContents(true))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		documentWidget := viewer.Document()
		if documentWidget == nil {
			t.Errorf("missing document")
			return nil
		}
		children := documentWidget.Children()
		if len(children) != 1 {
			t.Errorf("children = %d", len(children))
			return nil
		}
		h1, ok := children[0].(*MarkdownH1)
		if !ok {
			t.Errorf("child type = %T", children[0])
			return nil
		}
		if got := h1.BlockContent().Plain(); got != "Hey [[/test]]" {
			t.Errorf("h1 content = %q", got)
		}
		tocWidget := viewer.TableOfContents()
		node, _ := tocWidget.QueryOne("Tree")
		label := node.(*Tree).Root.Children()[0].Label()
		if label.Plain() != "Ⅰ Hey [[/test]]" {
			t.Errorf("toc label = %q", label.Plain())
		}
		return nil
	})
}

type mdTOCMessageApp struct {
	App
	widgets  []any
	messages *[]TableOfContentsType
}

func (a *mdTOCMessageApp) Compose() []any { return a.widgets }

func (a *mdTOCMessageApp) OnMarkdownTableOfContentsUpdated(event *MarkdownTableOfContentsUpdated) {
	*a.messages = append(*a.messages, event.TableOfContents)
}

func TestMarkdownTOCUpdatedMessage(t *testing.T) {
	var messages []TableOfContentsType
	markdown := NewMarkdown("# One\n\n# Two\n")
	app := &mdTOCMessageApp{widgets: []any{markdown}, messages: &messages}
	app.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(messages) != 1 {
			t.Errorf("messages after mount = %d", len(messages))
		}
		if err := markdown.Update("").Await(); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(messages) != 2 {
			t.Errorf("messages after update = %d", len(messages))
		}
		if len(messages[0]) != 2 {
			t.Errorf("first TOC entries = %d", len(messages[0]))
		}
		if len(messages[1]) != 0 {
			t.Errorf("updated TOC entries = %d", len(messages[1]))
		}
		return nil
	})
}

func TestMarkdownGoToAnchor(t *testing.T) {
	markdown := NewMarkdown("# Hello There\n\nGeneral.\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if markdown.GoToAnchor("hello-world") {
			t.Errorf("hello-world should not be found")
		}
		if !markdown.GoToAnchor("hello-there") {
			t.Errorf("hello-there should be found")
		}
		return nil
	})
}

func TestMarkdownLoadAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("# First\n\n# Second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	markdown := NewMarkdown("")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := markdown.Load(filepath.Join(dir, "missing-file.md")); err == nil {
			t.Errorf("expected error loading missing file")
		}
		if err := markdown.Load(path + "#second"); err != nil {
			t.Errorf("Load failed: %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := markdown.Source(); !strings.Contains(got, "# Second") {
			t.Errorf("source = %q", got)
		}
		if len(markdown.Children()) != 2 {
			t.Errorf("children = %d", len(markdown.Children()))
		}
		return nil
	})
}

func TestMarkdownAppend(t *testing.T) {
	markdown := NewMarkdown("# Title\n\nFirst paragraph.\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := markdown.Source(); got != "# Title\n\nFirst paragraph.\n" {
			t.Errorf("initial source = %q", got)
		}
		if err := markdown.Append("More text.\n").Await(); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 2 {
			t.Errorf("children after append = %d (%v)", len(children), mdNodeTypes(markdown))
			return nil
		}
		paragraph, ok := children[1].(*MarkdownParagraph)
		if !ok {
			t.Errorf("second child type = %T", children[1])
			return nil
		}
		if got := paragraph.BlockContent().Plain(); got != "First paragraph. More text." {
			t.Errorf("merged paragraph = %q", got)
		}
		if err := markdown.Append("\n\n# Second\n").Await(); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(markdown.Children()) != 3 {
			t.Errorf("children after header append = %d (%v)", len(markdown.Children()), mdNodeTypes(markdown))
		}
		if got := len(markdown.TableOfContents()); got != 2 {
			t.Errorf("toc length = %d", got)
		}
		return nil
	})
}

func TestMarkdownAppendFence(t *testing.T) {
	markdown := NewMarkdown("```python\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		for _, fragment := range []string{"x = 1\n", "y = 2\n", "```\n"} {
			if err := markdown.Append(fragment).Await(); err != nil {
				return err
			}
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 1 {
			t.Errorf("children = %d (%v)", len(children), mdNodeTypes(markdown))
			return nil
		}
		fence, ok := children[0].(*MarkdownFence)
		if !ok {
			t.Errorf("child type = %T", children[0])
			return nil
		}
		if fence.Code != "x = 1\ny = 2" {
			t.Errorf("fence code = %q", fence.Code)
		}
		if fence.Lexer != "python" {
			t.Errorf("fence lexer = %q", fence.Lexer)
		}
		return nil
	})
}

func TestMarkdownAppendTable(t *testing.T) {
	markdown := NewMarkdown("| A | B |\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		for _, fragment := range []string{"| - | - |\n", "| 1 | 2 |\n", "| 3 | 4 |\n"} {
			if err := markdown.Append(fragment).Await(); err != nil {
				return err
			}
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 1 {
			t.Errorf("children = %d (%v)", len(children), mdNodeTypes(markdown))
			return nil
		}
		table, ok := children[0].(*MarkdownTable)
		if !ok {
			t.Errorf("child type = %T", children[0])
			return nil
		}
		if len(table.Rows()) != 2 {
			t.Errorf("rows = %d", len(table.Rows()))
		}
		node, err := table.QueryOne("MarkdownTableContent")
		if err != nil {
			t.Errorf("missing table content: %v", err)
			return nil
		}
		tableContent := node.(*MarkdownTableContent)
		if tableContent.LastRow() != 2 {
			t.Errorf("table content last row=%d", tableContent.LastRow())
		}
		query, err := tableContent.Query(".cell")
		if err != nil {
			t.Errorf("query cells: %v", err)
			return nil
		}
		cells := query.Nodes()
		if len(cells) != 4 {
			t.Errorf("cell count=%d", len(cells))
			return nil
		}
		texts := make([]string, 0, len(cells))
		for _, node := range cells {
			if static, ok := node.(*Static); ok {
				if content, ok := static.Content().(*Content); ok {
					texts = append(texts, content.Plain())
				}
			}
		}
		if strings.Join(texts, ",") != "1,2,3,4" {
			t.Errorf("cell texts = %v", texts)
		}
		return nil
	})
}

func TestMarkdownFenceProperties(t *testing.T) {
	markdown := NewMarkdown("```python\nx = 1\n```\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 1 {
			t.Errorf("children = %d", len(children))
			return nil
		}
		fence, ok := children[0].(*MarkdownFence)
		if !ok {
			t.Errorf("child type = %T", children[0])
			return nil
		}
		if fence.Lexer != "python" {
			t.Errorf("lexer = %q", fence.Lexer)
		}
		if fence.Code != "x = 1" {
			t.Errorf("code = %q", fence.Code)
		}
		if !fence.AllowHorizontalScroll() {
			t.Errorf("allow horizontal scroll should be true")
		}
		if fence.HighlightedCode() == nil || fence.HighlightedCode().Plain() != "x = 1" {
			t.Errorf("highlighted = %#v", fence.HighlightedCode())
		}
		node, err := fence.QueryOne("#code-content")
		if err != nil {
			t.Errorf("missing code label: %v", err)
			return nil
		}
		if _, ok := node.(*Label); !ok {
			t.Errorf("code label type = %T", node)
		}
		return nil
	})
}

func TestMarkdownBullet(t *testing.T) {
	bullet := NewMarkdownBullet()
	if got := bullet.Symbol(); got != "●" {
		t.Errorf("default symbol = %q", got)
	}
	if err := bullet.SetSymbol("• "); err != nil {
		t.Fatal(err)
	}
	if got := bullet.Symbol(); got != "• " {
		t.Errorf("symbol = %q", got)
	}
	text, ending, ok := bullet.GetSelection(txselection.Selection{})
	if !ok || text != "• " || ending != " " {
		t.Errorf("selection = (%q,%q,%v)", text, ending, ok)
	}
	rendered, ok := bullet.Render().(*Content)
	if !ok || rendered.Plain() != "• " {
		t.Errorf("render = %#v", bullet.Render())
	}
}

func TestMarkdownBulletListSymbols(t *testing.T) {
	markdown := NewMarkdown("- A\n  - B\n    - C\n\n3. X\n4. Y\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		bullets := []string{}
		for _, node := range markdown.WalkChildren(true, false) {
			if bullet, ok := node.(*MarkdownBullet); ok {
				bullets = append(bullets, bullet.Symbol())
			}
		}
		want := []string{"• ", "▪ ", "‣ ", " 3. ", " 4. "}
		if len(bullets) != len(want) {
			t.Errorf("bullets = %q, want %q", bullets, want)
			return nil
		}
		for index := range want {
			if bullets[index] != want[index] {
				t.Errorf("bullet %d = %q, want %q (all %q)", index, bullets[index], want[index], bullets)
			}
		}
		return nil
	})
}

func TestMarkdownTableContentCells(t *testing.T) {
	markdown := NewMarkdown("| One | Two |\n| :- | :- |\n| 1 | 2 |\n| 3 | 4 |\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		table, ok := markdown.Children()[0].(*MarkdownTable)
		if !ok {
			t.Errorf("child type = %T", markdown.Children()[0])
			return nil
		}
		node, err := table.QueryOne("MarkdownTableContent")
		if err != nil {
			t.Errorf("missing content: %v", err)
			return nil
		}
		tableContent := node.(*MarkdownTableContent)
		if len(tableContent.Headers()) != 2 || len(tableContent.Rows()) != 2 {
			t.Errorf("headers=%d rows=%d", len(tableContent.Headers()), len(tableContent.Rows()))
			return nil
		}
		headers := []string{}
		for _, node := range tableContent.WalkChildren(false, false) {
			cell, ok := node.(*MarkdownTableCellContents)
			if !ok {
				continue
			}
			if _, isHeader := domNodeOf(cell).Classes()["header"]; !isHeader {
				continue
			}
			if content, ok := cell.Content().(*Content); ok {
				headers = append(headers, content.Plain())
			}
		}
		if strings.Join(headers, ",") != "One,Two" {
			t.Errorf("header cells = %v", headers)
		}
		return nil
	})
}

type mdUnhandledTokenBlock struct {
	MarkdownBlock
}

func newMDUnhandledTokenBlock(markdown *Markdown, token *MarkdownToken) *mdUnhandledTokenBlock {
	block := &mdUnhandledTokenBlock{}
	markdownInitBlock(block, &block.MarkdownBlock, markdown, token, nil)
	return block
}

type mdFussyMarkdown struct {
	Markdown
}

func (f *mdFussyMarkdown) UnhandledToken(token *MarkdownToken) any {
	if token.Type == "html_block" {
		return newMDUnhandledTokenBlock(&f.Markdown, token)
	}
	return nil
}

func TestMarkdownUnhandledToken(t *testing.T) {
	markdown := &mdFussyMarkdown{}
	markdown.InitMarkdown(markdown, "<div>hi</div>\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 1 {
			t.Errorf("children = %d (%v)", len(children), children)
			return nil
		}
		if _, ok := children[0].(*mdUnhandledTokenBlock); !ok {
			t.Errorf("child type = %T", children[0])
		}
		return nil
	})
}

func TestMarkdownStream(t *testing.T) {
	markdown := NewMarkdown("")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		stream := markdown.GetStream()
		if err := stream.Write("# Hello\n\n"); err != nil {
			t.Errorf("write: %v", err)
		}
		if err := stream.Write(""); err != nil {
			t.Errorf("empty write: %v", err)
		}
		if err := stream.Write("Body text.\n"); err != nil {
			t.Errorf("write 2: %v", err)
		}
		if err := stream.Stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := markdown.Source(); got != "# Hello\n\nBody text.\n" {
			t.Errorf("source = %q", got)
		}
		if len(markdown.Children()) != 2 {
			t.Errorf("children = %d (%v)", len(markdown.Children()), mdNodeTypes(markdown))
		}
		if err := stream.Write("more"); err == nil {
			t.Errorf("expected error writing after stop")
		} else if !strings.Contains(err.Error(), "Can't write to the stream after it has stopped.") {
			t.Errorf("unexpected error: %v", err)
		}
		return nil
	})
}

func TestMarkdownSanitizeLocation(t *testing.T) {
	sep := string(os.PathSeparator)
	tests := []struct {
		location string
		path     string
		anchor   string
	}{
		{"", ".", ""},
		{".", ".", ""},
		{"#anchor", ".", "anchor"},
		{"file.md", "file.md", ""},
		{"file.md#anchor", "file.md", "anchor"},
		{"dir/../file.md#a#b", "dir" + sep + ".." + sep + "file.md", "a#b"},
		{"./dir//file.md", "dir" + sep + "file.md", ""},
	}
	for _, test := range tests {
		path, anchor := MarkdownSanitizeLocation(test.location)
		if path != test.path || anchor != test.anchor {
			t.Errorf("SanitizeLocation(%q) = (%q,%q), want (%q,%q)", test.location, path, anchor, test.path, test.anchor)
		}
	}
}

func TestNavigatorStack(t *testing.T) {
	dir := t.TempDir()
	navigator := NewNavigator()
	if navigator.Location() != "." || !navigator.Start() || !navigator.End() {
		t.Errorf("initial state: loc=%q start=%v end=%v", navigator.Location(), navigator.Start(), navigator.End())
	}
	first := filepath.Join(dir, "first.md")
	second := filepath.Join(dir, "second.md")
	third := filepath.Join(dir, "third.md")
	if got := navigator.Go(first); got != first {
		t.Errorf("go first = %q, want %q", got, first)
	}
	if got := navigator.Go(second); got != second {
		t.Errorf("go second = %q, want %q", got, second)
	}
	if got := navigator.Go(third); got != third {
		t.Errorf("go third = %q, want %q", got, third)
	}
	if navigator.Location() != third || navigator.Start() || !navigator.End() {
		t.Errorf("after go: loc=%q start=%v end=%v", navigator.Location(), navigator.Start(), navigator.End())
	}
	if !navigator.Back() || navigator.Location() != second {
		t.Errorf("back: loc=%q", navigator.Location())
	}
	if !navigator.Back() || navigator.Location() != first {
		t.Errorf("back 2: loc=%q", navigator.Location())
	}
	if navigator.Back() {
		t.Errorf("back at start should be false")
	}
	if !navigator.Forward() || navigator.Location() != second {
		t.Errorf("forward: loc=%q", navigator.Location())
	}
	fourth := filepath.Join(dir, "fourth.md")
	if got := navigator.Go(fourth); got != fourth {
		t.Errorf("go fourth = %q", got)
	}
	if navigator.Forward() {
		t.Errorf("forward after truncation should be false")
	}
	if len(navigator.Stack) != 3 {
		t.Errorf("stack length = %d (%v)", len(navigator.Stack), navigator.Stack)
	}
}

func TestNavigatorRelativeAndAnchor(t *testing.T) {
	sep := string(os.PathSeparator)
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.md")
	navigator := NewNavigator()
	navigator.Go(fileA)
	got := navigator.Go("#section")
	if got != fileA+"#section" {
		t.Errorf("anchor go = %q, want %q", got, fileA+"#section")
	}
	navigator2 := NewNavigator()
	navigator2.Go(filepath.Join(dir, "sub", "one.md"))
	got = navigator2.Go("../b.md")
	want := dir + sep + "sub" + sep + ".." + sep + "b.md"
	if got != want {
		t.Errorf("relative go = %q, want %q", got, want)
	}
}

func TestMarkdownViewerNavigation(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.md")
	secondPath := filepath.Join(dir, "second.md")
	document := "# First\n\nThe first.\n\n# Second\n\nThe second.\n"
	if err := os.WriteFile(firstPath, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPath, []byte("# Other\n\nOther document.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	viewer := NewMarkdownViewer("", WithMarkdownViewerOpenLinks(false))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Go(firstPath); err != nil {
			t.Errorf("Go first: %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		docWidget := viewer.Document()
		if docWidget == nil {
			t.Errorf("missing document")
			return nil
		}
		if !strings.Contains(docWidget.Source(), "# First") {
			t.Errorf("source = %q", docWidget.Source())
		}
		if err := viewer.Go(secondPath); err != nil {
			t.Errorf("Go second: %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if !strings.Contains(docWidget.Source(), "# Other") {
			t.Errorf("source after second = %q", docWidget.Source())
		}
		if err := viewer.Back(); err != nil {
			t.Errorf("Back: %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if !strings.Contains(docWidget.Source(), "# First") {
			t.Errorf("source after back = %q", docWidget.Source())
		}
		if err := viewer.Forward(); err != nil {
			t.Errorf("Forward: %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if !strings.Contains(docWidget.Source(), "# Other") {
			t.Errorf("source after forward = %q", docWidget.Source())
		}
		return nil
	})
}

func TestMarkdownViewerShowTableOfContentsClass(t *testing.T) {
	viewer := NewMarkdownViewer("# Hello\n")
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if !viewer.HasClass("-show-table-of-contents") {
			t.Errorf("expected class by default; classes=%v", domNodeOf(viewer).Classes())
		}
		if err := viewer.SetShowTableOfContents(false); err != nil {
			t.Errorf("set: %v", err)
			return nil
		}
		if viewer.HasClass("-show-table-of-contents") {
			t.Errorf("class should be removed")
		}
		if err := viewer.SetShowTableOfContents(true); err != nil {
			t.Errorf("set true: %v", err)
			return nil
		}
		if !viewer.HasClass("-show-table-of-contents") {
			t.Errorf("class should be restored")
		}
		return nil
	})
}

type mdLinkApp struct {
	App
	markdown *Markdown
	hrefs    *[]string
}

func (a *mdLinkApp) Compose() []any { return []any{a.markdown} }

func (a *mdLinkApp) OnMarkdownLinkClicked(event *MarkdownLinkClicked) {
	*a.hrefs = append(*a.hrefs, event.Href)
}

func TestMarkdownLinkClickedQuoting(t *testing.T) {
	var hrefs []string
	markdown := NewMarkdown("[tété](tété)", WithMarkdownOpenLinks(false))
	app := &mdLinkApp{markdown: markdown, hrefs: &hrefs}
	app.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if _, err := mdClick(pilot, markdown, WithMouseOffsetXY(3, 0)); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(hrefs) != 1 || hrefs[0] != "tété" {
			t.Errorf("hrefs = %v size=%v region=%v children=%v", hrefs, markdown.Size(), markdown.Region(), mdNodeTypes(markdown))
		}
		return nil
	})
}

func TestMarkdownTableLinkClicked(t *testing.T) {
	var hrefs []string
	document := "| Textual Links                                    |\n" +
		"| ------------------------------------------------ |\n" +
		"| [GitHub](https://github.com/textualize/textual/) |\n" +
		"| [Documentation](https://textual.textualize.io/)  |\n"
	markdown := NewMarkdown(document, WithMarkdownOpenLinks(false))
	app := &mdLinkApp{markdown: markdown, hrefs: &hrefs}
	app.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if _, err := mdClick(pilot, markdown, WithMouseOffsetXY(8, 3)); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(hrefs) != 1 || hrefs[0] != "https://github.com/textualize/textual/" {
			t.Errorf("hrefs = %v", hrefs)
		}
		return nil
	})
}

func TestMarkdownViewerLinkClickedNavigation(t *testing.T) {
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.md")
	secondPath := filepath.Join(dir, "second.md")
	if err := os.WriteFile(firstPath, []byte("[go](second.md#second)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPath, []byte("# Second\n\nTarget.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	viewer := NewMarkdownViewer("", WithMarkdownViewerOpenLinks(false))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := viewer.Go(firstPath); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		documentWidget := viewer.Document()
		if _, err := mdClick(pilot, documentWidget, WithMouseOffsetXY(2, 0)); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := documentWidget.Source(); !strings.Contains(got, "# Second") {
			t.Errorf("source after link click = %q", got)
		}
		if navigator := viewer.Navigator(); !strings.HasSuffix(navigator.Location(), "second.md#second") {
			t.Errorf("navigator location = %q", navigator.Location())
		}
		return nil
	})
}

type mdViewerMessageApp struct {
	App
	viewer  *MarkdownViewer
	updates *int
}

func (a *mdViewerMessageApp) Compose() []any { return []any{a.viewer} }

func (a *mdViewerMessageApp) OnMarkdownViewerNavigatorUpdated(event *MarkdownViewerNavigatorUpdated) {
	*a.updates++
}

func TestMarkdownViewerNavigatorUpdatedMessage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var updates int
	viewer := NewMarkdownViewer("", WithMarkdownViewerOpenLinks(false))
	app := &mdViewerMessageApp{viewer: viewer, updates: &updates}
	app.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := viewer.Go(path); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if updates != 1 {
			t.Errorf("updates = %d", updates)
		}
		return nil
	})
}

type mdTOCSelectionApp struct {
	App
	widgets  []any
	selected *[]string
}

func (a *mdTOCSelectionApp) Compose() []any { return a.widgets }

func (a *mdTOCSelectionApp) OnMarkdownTableOfContentsSelected(event *MarkdownTableOfContentsSelected) {
	*a.selected = append(*a.selected, event.BlockID)
}

func TestMarkdownTOCSelectionMessage(t *testing.T) {
	var selected []string
	markdown := NewMarkdown("# One\n\n## Two\n\n# Three\n")
	toc := NewMarkdownTableOfContents(markdown)
	app := &mdTOCSelectionApp{widgets: []any{markdown, toc}, selected: &selected}
	app.Init(app)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		toc.SetTableOfContents(markdown.TableOfContents())
		if err := mdPause(pilot); err != nil {
			return err
		}
		node, err := toc.QueryOne("Tree")
		if err != nil {
			t.Errorf("missing tree: %v", err)
			return nil
		}
		tree := node.(*Tree)
		leaf := tree.Root.Children()[0].Children()[0]
		tree.PostMessage(NewTreeNodeSelected(leaf))
		if err := mdPause(pilot); err != nil {
			return err
		}
		if len(selected) != 1 || selected[0] == "" {
			t.Errorf("selected = %v", selected)
		}
		if len(selected) == 1 {
			found := false
			for _, child := range markdown.Children() {
				if domNodeOf(child).ID() == selected[0] {
					found = true
				}
			}
			if !found {
				t.Errorf("selected block id %q not found among headers", selected[0])
			}
		}
		return nil
	})
}

func TestMarkdownViewerInitialMarkdownNone(t *testing.T) {
	viewer := NewMarkdownViewer(nil, WithMarkdownViewerShowTableOfContents(false))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		documentWidget := viewer.Document()
		if documentWidget == nil {
			t.Errorf("missing document")
			return nil
		}
		if documentWidget.Source() != "" {
			t.Errorf("source = %q", documentWidget.Source())
		}
		if len(documentWidget.Children()) != 0 {
			t.Errorf("children = %d", len(documentWidget.Children()))
		}
		return nil
	})
}

func TestMarkdownDefaultCSSRegistration(t *testing.T) {
	markdown := NewMarkdown("")
	rules := markdown.GetDefaultCSS()
	found := false
	for _, rule := range rules {
		if rule.Scope == "Markdown" && strings.Contains(rule.CSS, "overflow-y: hidden") {
			found = true
		}
	}
	if !found {
		t.Errorf("Markdown default CSS not found in %#v", rules)
	}
	paragraph := NewMarkdownParagraph(markdown, &MarkdownToken{Type: "paragraph_open", Level: 0})
	if paragraph.ScopedCSS() {
		t.Errorf("MarkdownParagraph SCOPED_CSS should be false")
	}
	viewer := NewMarkdownViewer("")
	if viewer.ScopedCSS() {
		t.Errorf("MarkdownViewer SCOPED_CSS should be false")
	}
	if viewer.CanFocus {
		t.Errorf("MarkdownViewer CanFocus should be false")
	}
	if !viewer.CanFocusChildren {
		t.Errorf("MarkdownViewer CanFocusChildren should be true")
	}
}

func TestMarkdownBlockSourceRanges(t *testing.T) {
	markdown := NewMarkdown("# Title\n\nPara one.\n\nPara two.\n")
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		children := markdown.Children()
		if len(children) != 3 {
			t.Errorf("children = %d (%v)", len(children), mdNodeTypes(markdown))
			return nil
		}
		heading, ok := children[0].(*MarkdownH1)
		if !ok {
			t.Errorf("heading type = %T", children[0])
			return nil
		}
		if got := heading.Source(); got != "# Title\n" {
			t.Errorf("heading source = %q", got)
		}
		first, ok := children[1].(*MarkdownParagraph)
		if !ok {
			t.Errorf("first paragraph type = %T", children[1])
			return nil
		}
		if got := first.Source(); got != "Para one.\n" {
			t.Errorf("first paragraph source = %q", got)
		}
		if err := markdown.Append("More text.\n").Await(); err != nil {
			return err
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		children = markdown.Children()
		if len(children) != 3 {
			t.Errorf("children after append = %d (%v)", len(children), mdNodeTypes(markdown))
			return nil
		}
		last, ok := children[2].(*MarkdownParagraph)
		if !ok {
			t.Errorf("last paragraph type = %T", children[2])
			return nil
		}
		if got := last.BlockContent().Plain(); got != "Para two. More text." {
			t.Errorf("last paragraph = %q", got)
		}
		if got := last.Source(); got != "Para two.\nMore text.\n" {
			t.Errorf("last paragraph source = %q", got)
		}
		return nil
	})
}

func TestMarkdownViewerAnchorOnlyGo(t *testing.T) {
	viewer := NewMarkdownViewer("# One\n\nSome text.\n\n# Two\n", WithMarkdownViewerOpenLinks(false))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		document := viewer.Document()
		if document == nil {
			t.Errorf("missing document")
			return nil
		}
		before := document.Source()
		if err := viewer.Go("#two"); err != nil {
			t.Errorf("Go anchor: %v", err)
			return nil
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := document.Source(); got != before {
			t.Errorf("source changed on anchor go: %q", got)
		}
		if location := viewer.Navigator().Location(); location != "." {
			t.Errorf("navigator location = %q", location)
		}
		return nil
	})
}

func TestMarkdownViewerTableOfContentsUpdates(t *testing.T) {
	viewer := NewMarkdownViewer("# One\n\n## Two\n", WithMarkdownViewerShowTableOfContents(true))
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		toc := viewer.TableOfContents()
		if toc == nil {
			t.Errorf("missing table of contents")
			return nil
		}
		entries := toc.TableOfContents()
		if len(entries) != 2 {
			t.Errorf("toc entries = %v", entries)
			return nil
		}
		if entries[0].Level != 1 || entries[0].Name != "One" {
			t.Errorf("entry 0 = %+v", entries[0])
		}
		if entries[1].Level != 2 || entries[1].Name != "Two" {
			t.Errorf("entry 1 = %+v", entries[1])
		}
		node, err := toc.QueryOne("Tree")
		if err != nil {
			t.Errorf("missing tree: %v", err)
			return nil
		}
		tree, ok := node.(*Tree)
		if !ok {
			t.Errorf("tree type = %T", node)
			return nil
		}
		rootChildren := tree.Root.Children()
		if len(rootChildren) != 1 || len(rootChildren[0].Children()) != 1 {
			t.Errorf("tree structure root=%d first=%d", len(rootChildren), len(rootChildren[0].Children()))
		}
		return nil
	})
}

func TestMarkdownTimeoutsDoNotHang(t *testing.T) {
	// Guard against regressions where Await calls block forever.
	done := make(chan struct{})
	go func() {
		defer close(done)
		markdown := NewMarkdown("# Fast\n")
		app := mdNewApp(markdown)
		_ = app.RunTest(mdPause)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("markdown app test timed out")
	}
}

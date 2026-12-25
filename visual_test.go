package textual

// visual_test.go tests visual.go (a port of textual/visual.py).

import (
	"errors"
	"strings"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Test doubles
// ---------------------------------------------------------------------------

type visualTestApp struct {
	console   *richconsole.Console
	options   richgeometry.ConsoleOptions
	ansiTheme *richcolor.TerminalTheme
}

func (a *visualTestApp) Console() *richconsole.Console { return a.console }
func (a *visualTestApp) ConsoleOptions() richgeometry.ConsoleOptions {
	return a.options
}
func (a *visualTestApp) AnsiTheme() *richcolor.TerminalTheme { return a.ansiTheme }

type visualTestScreen struct {
	selecting       bool
	selectionStyles *txcss.RenderStyles
}

func (s *visualTestScreen) Selecting() bool { return s.selecting }

func (s *visualTestScreen) GetComponentStyles(names ...string) (*txcss.RenderStyles, error) {
	for _, name := range names {
		if name == "screen--selection" && s.selectionStyles != nil {
			return s.selectionStyles, nil
		}
	}
	return txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles()), nil
}

type visualTestWidget struct {
	app            *visualTestApp
	screen         *visualTestScreen
	selection      *txselection.Selection
	styles         *txcss.RenderStyles
	autoLinks      bool
	isContainer    bool
	linkStyle      richstyle.Style
	postRender     func(renderable any, style richstyle.Style) any
	postRenderSeen *richstyle.Style
}

func (w *visualTestWidget) App() any { return w.app }
func (w *visualTestWidget) TextSelection() *txselection.Selection {
	return w.selection
}
func (w *visualTestWidget) Screen() any { return w.screen }
func (w *visualTestWidget) GetStyle(style StyleOrString) Style {
	return contentDefaultGetStyle(style)
}
func (w *visualTestWidget) Styles() *txcss.RenderStyles { return w.styles }
func (w *visualTestWidget) AutoLinks() bool             { return w.autoLinks }
func (w *visualTestWidget) IsContainer() bool           { return w.isContainer }
func (w *visualTestWidget) LinkStyle() richstyle.Style  { return w.linkStyle }
func (w *visualTestWidget) PostRender(renderable any, style richstyle.Style) any {
	seen := style
	w.postRenderSeen = &seen
	if w.postRender != nil {
		return w.postRender(renderable, style)
	}
	return renderable
}

// visualTestRenderable is a simple richcore.Renderable returning fixed segments.
type visualTestRenderable struct {
	segments []richcore.Segment
}

func (r *visualTestRenderable) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	return r.segments
}

func newVisualTestApp(width, height int) *visualTestApp {
	console := richconsole.NewConsole(richconsole.WithWidth(width), richconsole.WithHeight(height))
	return &visualTestApp{
		console: console,
		options: console.Options(),
	}
}

func newVisualTestWidget() *visualTestWidget {
	app := newVisualTestApp(80, 24)
	return &visualTestWidget{
		app:    app,
		screen: &visualTestScreen{},
		styles: txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles()),
	}
}

func visualTestIntPtr(value int) *int { return &value }

func stripKeys(strips []*txrender.Strip) []string {
	keys := make([]string, len(strips))
	for index, strip := range strips {
		if strip == nil {
			keys[index] = "<nil>"
			continue
		}
		keys[index] = strip.Text()
	}
	return keys
}

// ---------------------------------------------------------------------------
// IsVisual / Visualize
// ---------------------------------------------------------------------------

type visualTestTextualize struct{}

func (v *visualTestTextualize) Textualize() {}

type visualTestVisualizable struct {
	visual Visual
}

func (v *visualTestVisualizable) Visualize() Visual { return v.visual }

type visualTestVisualizableRenderable struct {
	renderable any
}

func (v *visualTestVisualizableRenderable) Visualize() any { return v.renderable }

type visualTestProtocol struct{}

func (v *visualTestProtocol) Visualize(widget any, obj any) Visual {
	return NewContent("protocol")
}

func TestIsVisual(t *testing.T) {
	if !IsVisual(NewContent("hello")) {
		t.Error("Content should be a Visual")
	}
	if !IsVisual(&visualTestTextualize{}) {
		t.Error("object with Textualize should be visual")
	}
	if IsVisual("hello") || IsVisual(42) || IsVisual(nil) {
		t.Error("str/int/nil should not be visual")
	}
	blank, err := NewBlank("red")
	if err != nil {
		t.Fatalf("NewBlank: %v", err)
	}
	if !IsVisual(blank) {
		t.Error("Blank should be a Visual")
	}
}

func TestVisualize(t *testing.T) {
	widget := newVisualTestWidget()

	// Visual objects are returned as-is.
	content := NewContent("hello")
	visual, err := Visualize(widget, content)
	if err != nil || visual != content {
		t.Errorf("Visualize(Content) = %v, %v", visual, err)
	}

	// Strings are parsed as markup (or literal when markup is false).
	visual, err = Visualize(widget, "[red]hello[/red]")
	if err != nil {
		t.Fatalf("Visualize markup string: %v", err)
	}
	marked, ok := visual.(*Content)
	if !ok || marked.Plain() != "hello" || !contentSpansEqual(marked.Spans(), []Span{{0, 5, "red"}}) {
		t.Errorf("Visualize markup string = %#v", visual)
	}
	visual, err = Visualize(widget, "[red]hello[/red]", false)
	if err != nil {
		t.Fatalf("Visualize literal string: %v", err)
	}
	literal := visual.(*Content)
	if literal.Plain() != "[red]hello[/red]" || len(literal.Spans()) != 0 {
		t.Errorf("Visualize literal = %q %v", literal.Plain(), literal.Spans())
	}

	// Invalid markup returns an error (an unclosed tag is literal text, but a
	// mismatched closing tag is an error).
	if _, visErr := Visualize(widget, "[/red]"); visErr == nil {
		t.Error("expected error for invalid markup")
	}

	// Rich Text is converted to Content.
	richText, err := richcore.TextFromMarkup("[bold]Hello[/bold]")
	if err != nil {
		t.Fatalf("TextFromMarkup: %v", err)
	}
	visual, err = Visualize(widget, richText)
	if err != nil {
		t.Fatalf("Visualize(Text): %v", err)
	}
	textContent, ok := visual.(*Content)
	if !ok || textContent.Plain() != "Hello" || len(textContent.Spans()) != 1 {
		t.Errorf("Visualize(Text) = %#v", visual)
	}

	// Other rich renderables are wrapped in RichVisual.
	renderable := &visualTestRenderable{segments: []richcore.Segment{{Text: "hi"}}}
	visual, err = Visualize(widget, renderable)
	if err != nil {
		t.Fatalf("Visualize(renderable): %v", err)
	}
	richVisual, ok := visual.(*RichVisual)
	if !ok || richVisual.Widget() != widget {
		t.Fatalf("Visualize(renderable) = %T", visual)
	}
	if _, isRenderable := richVisual.Renderable().(*visualTestRenderable); !isRenderable {
		t.Errorf("RichVisual renderable = %T", richVisual.Renderable())
	}

	// Objects exposing Visualize() are used.
	target := NewContent("target")
	visual, err = Visualize(widget, &visualTestVisualizable{visual: target})
	if err != nil || visual != target {
		t.Errorf("Visualize(visualize protocol) = %v, %v", visual, err)
	}

	// SupportsVisual protocol form.
	visual, err = Visualize(widget, &visualTestProtocol{})
	if err != nil || visual == nil || visual.(*Content).Plain() != "protocol" {
		t.Errorf("Visualize(SupportsVisual) = %v, %v", visual, err)
	}

	// Visualize() returning a rich renderable wraps it in a RichVisual.
	visual, err = Visualize(widget, &visualTestVisualizableRenderable{renderable: "plain"})
	if err != nil {
		t.Fatalf("Visualize(renderable result): %v", err)
	}
	if _, isRichVisual := visual.(*RichVisual); !isRichVisual {
		t.Errorf("Visualize(renderable result) = %T", visual)
	}

	// Unsupported types produce a VisualError.
	_, err = Visualize(widget, 42)
	visualErr := &VisualError{}
	ok = errors.As(err, &visualErr)
	if !ok {
		t.Fatalf("expected *VisualError, got %T (%v)", err, err)
	}
	wantMessage := "unable to display 'int' type; must be a str, Rich renderable, or Textual Visual object"
	if visualErr.Error() != wantMessage {
		t.Errorf("error message = %q, want %q", visualErr.Error(), wantMessage)
	}
}

// ---------------------------------------------------------------------------
// RichVisual
// ---------------------------------------------------------------------------

func TestRichVisualOptimalWidthAndHeight(t *testing.T) {
	widget := newVisualTestWidget()
	richVisual := NewRichVisual(widget, richcore.NewText("hello\nworld wide"))

	if got := richVisual.GetMinimalWidth(nil); got != 1 {
		t.Errorf("GetMinimalWidth = %d, want 1", got)
	}
	if got := richVisual.GetOptimalWidth(nil, 40); got != 10 {
		t.Errorf("GetOptimalWidth = %d, want 10", got)
	}
	// textual.render.measure does not clamp the measurement to the container.
	if got := richVisual.GetOptimalWidth(nil, 4); got != 10 {
		t.Errorf("GetOptimalWidth small container = %d, want 10", got)
	}
	if got := richVisual.GetHeight(nil, 5); got != 3 {
		t.Errorf("GetHeight = %d, want 3", got)
	}

	// Text wrapping height.
	wrapVisual := NewRichVisual(widget, richcore.NewText("hello world"))
	if got := wrapVisual.GetHeight(nil, 3); got != 4 {
		t.Errorf("GetHeight wrapped = %d, want 4", got)
	}
	noWrap := true
	nowrapText := richcore.NewText("hello world")
	nowrapText.SetNoWrap(&noWrap)
	if got := NewRichVisual(widget, nowrapText).GetHeight(nil, 3); got != 1 {
		t.Errorf("GetHeight nowrap = %d, want 1", got)
	}

	// Non-Text renderables measure as the default width and count newlines.
	renderable := &visualTestRenderable{segments: []richcore.Segment{
		{Text: "ab\ncd\n"},
	}}
	renderableVisual := NewRichVisual(widget, renderable)
	if got := renderableVisual.GetOptimalWidth(nil, 12); got != 12 {
		t.Errorf("GetOptimalWidth renderable = %d, want 12", got)
	}
	if got := renderableVisual.GetHeight(nil, 10); got != 2 {
		t.Errorf("GetHeight renderable = %d, want 2", got)
	}
}

func TestRichVisualRenderStrips(t *testing.T) {
	widget := newVisualTestWidget()
	renderable := &visualTestRenderable{segments: []richcore.Segment{
		{Text: "hello world\nsecond line\n"},
	}}
	richVisual := NewRichVisual(widget, renderable)
	strips := richVisual.RenderStrips(5, nil, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if got, want := stripKeys(strips), []string{"hello", "secon"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("strips = %q, want %q", got, want)
	}
	for index, strip := range strips {
		if strip.CellLength() != 5 {
			t.Errorf("strip %d cell length = %d, want 5", index, strip.CellLength())
		}
	}

	// Height limits the number of strips.
	limited := richVisual.RenderStrips(5, visualTestIntPtr(1), NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(limited) != 1 || limited[0].Text() != "hello" {
		t.Errorf("limited strips = %q", stripKeys(limited))
	}
	zero := richVisual.RenderStrips(5, visualTestIntPtr(0), NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(zero) != 0 {
		t.Errorf("zero height strips = %d", len(zero))
	}

	// post_render is called with the rich style.
	style := contentTestStyle(t, "on blue")
	richVisual.RenderStrips(5, nil, style, RenderOptions{GetStyle: contentDefaultGetStyle})
	if widget.postRenderSeen == nil || !widget.postRenderSeen.Equal(style.RichStyle()) {
		t.Errorf("post_render style = %v, want %v", widget.postRenderSeen, style.RichStyle())
	}
}

func TestRichVisualPostRenderWrapping(t *testing.T) {
	widget := newVisualTestWidget()
	widget.postRender = func(renderable any, style richstyle.Style) any {
		return &visualTestRenderable{segments: []richcore.Segment{{Text: "wrapped", Style: &style}}}
	}
	richVisual := NewRichVisual(widget, richcore.NewText("ignored"))
	strips := richVisual.RenderStrips(10, nil, contentTestStyle(t, "red"), RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(strips) != 1 || strips[0].Text() != "wrapped" {
		t.Fatalf("strips = %q", stripKeys(strips))
	}
	if len(strips[0].Segments) == 0 || strips[0].Segments[0].Style == nil {
		t.Fatalf("expected styled segment, got %v", strips[0].Segments)
	}
}

func TestRichVisualMeasure(t *testing.T) {
	widget := newVisualTestWidget()
	richVisual := NewRichVisual(widget, richcore.NewText("hello"))
	measurement := richVisual.measure(widget.app.console, widget.app.options)
	if measurement.Maximum != 5 {
		t.Errorf("measurement = %v", measurement)
	}
	// Cached: a second call returns the same measurement.
	widget.postRender = func(renderable any, style richstyle.Style) any {
		return &visualTestRenderable{segments: []richcore.Segment{{Text: "much longer text"}}}
	}
	if got := richVisual.measure(widget.app.console, widget.app.options).Maximum; got != 5 {
		t.Errorf("cached measurement = %d, want 5", got)
	}
}

// ---------------------------------------------------------------------------
// Padding
// ---------------------------------------------------------------------------

func TestPadding(t *testing.T) {
	inner := NewContent("abc")
	padding := NewPadding(inner, txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1})

	if got := padding.Visual(); got != inner {
		t.Error("Visual() mismatch")
	}
	if got := padding.Spacing(); got != (txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}) {
		t.Errorf("Spacing() = %v", got)
	}
	if got := padding.GetMinimalWidth(nil); got != 1 {
		t.Errorf("GetMinimalWidth = %d", got)
	}
	if got := padding.GetOptimalWidth(nil, 80); got != 5 {
		t.Errorf("GetOptimalWidth = %d, want 5", got)
	}
	if got := padding.GetHeight(nil, 5); got != 3 {
		t.Errorf("GetHeight = %d, want 3", got)
	}

	strips := padding.RenderStrips(5, nil, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(strips) != 3 {
		t.Fatalf("got %d strips, want 3", len(strips))
	}
	for index, strip := range strips {
		if strip.CellLength() != 5 {
			t.Errorf("strip %d cell length = %d, want 5", index, strip.CellLength())
		}
	}
	if got := strips[0].Text(); got != "     " {
		t.Errorf("top strip = %q", got)
	}
	if got := strips[1].Text(); got != " abc " {
		t.Errorf("middle strip = %q", got)
	}
	if got := strips[2].Text(); got != "     " {
		t.Errorf("bottom strip = %q", got)
	}

	// Too narrow for the horizontal padding.
	if narrowStrips := padding.RenderStrips(2, nil, NullStyle, RenderOptions{}); len(narrowStrips) != 0 {
		t.Errorf("narrow padding produced %d strips", len(narrowStrips))
	}

	// Zero spacing leaves the inner strips untouched.
	noPadding := NewPadding(inner, txgeom.Spacing{})
	strips = noPadding.RenderStrips(10, nil, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(strips) != 1 || strips[0].Text() != "abc" {
		t.Errorf("no padding strips = %q", stripKeys(strips))
	}

	// Height is reduced by the vertical padding.
	multi := NewContent("a\nb\nc")
	padded := NewPadding(multi, txgeom.Spacing{Top: 1, Bottom: 1})
	strips = padded.RenderStrips(5, visualTestIntPtr(3), NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	// height - vertical padding = 1 line of content.
	if len(strips) != 3 {
		t.Fatalf("padded height strips = %d, want 3", len(strips))
	}
	if strips[1].Text() != "a    " {
		t.Errorf("middle strip = %q", strips[1].Text())
	}
}

// ---------------------------------------------------------------------------
// VisualToStrips
// ---------------------------------------------------------------------------

func TestVisualToStripsBasic(t *testing.T) {
	widget := newVisualTestWidget()
	content := NewContent("hello")

	strips := VisualToStrips(widget, content, 10, nil, NullStyle)
	if len(strips) != 1 || strips[0].Text() != "hello" || strips[0].CellLength() != 5 {
		t.Errorf("strips = %q", stripKeys(strips))
	}

	// Pad extends to the desired width with the rich style.
	strips = VisualToStrips(widget, content, 10, nil, contentTestStyle(t, "on blue"), WithToStripsPad(true))
	if len(strips) != 1 || strips[0].Text() != "hello     " || strips[0].CellLength() != 10 {
		t.Errorf("padded strips = %q", stripKeys(strips))
	}
	if len(strips[0].Segments) == 0 || strips[0].Segments[len(strips[0].Segments)-1].Style == nil {
		t.Errorf("padded segment should be styled")
	}
}

func TestVisualToStripsSelection(t *testing.T) {
	widget := newVisualTestWidget()
	selectionStart := txgeom.Offset{X: 0, Y: 0}
	selectionEnd := txgeom.Offset{X: 5, Y: 0}
	widget.selection = &txselection.Selection{Start: &selectionStart, End: &selectionEnd}
	base := txcss.NewStyles()
	if err := base.SetBackground("red"); err != nil {
		t.Fatalf("SetBackground: %v", err)
	}
	widget.screen.selectionStyles = txcss.NewRenderStyles(nil, base, txcss.NewStyles())

	content := NewContent("hello world")
	strips := VisualToStrips(widget, content, 20, nil, NullStyle)
	if len(strips) != 1 || strips[0].Text() != "hello world" {
		t.Fatalf("strips = %q", stripKeys(strips))
	}
	// The first 5 characters should have the selection style's background.
	var selectedText strings.Builder
	for _, segment := range strips[0].Segments {
		if segment.Style != nil && segment.Style.Bgcolor != nil {
			selectedText.WriteString(segment.Text)
		}
	}
	if selectedText.String() != "hello" {
		t.Errorf("selected text = %q, want %q", selectedText.String(), "hello")
	}

	// With selection application disabled, no selection style is applied.
	strips = VisualToStrips(widget, content, 20, nil, NullStyle, WithToStripsApplySelection(false))
	for _, segment := range strips[0].Segments {
		if segment.Style != nil && segment.Style.Bgcolor != nil {
			t.Errorf("selection should not be applied: %v", segment)
		}
	}
}

func TestVisualToStripsAutoLinks(t *testing.T) {
	widget := newVisualTestWidget()
	widget.autoLinks = true
	underline := true
	widget.linkStyle = richstyle.Style{Underline: &underline}

	content := NewContent("click here", WithContentSpans(Span{0, 5, Style{Meta: map[string]any{"@click": "do"}}}))
	strips := VisualToStrips(widget, content, 20, nil, NullStyle)
	if len(strips) != 1 {
		t.Fatalf("strips = %q", stripKeys(strips))
	}
	var linkText strings.Builder
	for _, segment := range strips[0].Segments {
		if segment.Style != nil && segment.Style.Underline != nil && *segment.Style.Underline {
			linkText.WriteString(segment.Text)
		}
	}
	if linkText.String() != "click" {
		t.Errorf("link styled text = %q, want %q", linkText.String(), "click")
	}

	// No auto links: no link style applied.
	widget.autoLinks = false
	strips = VisualToStrips(widget, content, 20, nil, NullStyle)
	for _, segment := range strips[0].Segments {
		if segment.Style != nil && segment.Style.Underline != nil && *segment.Style.Underline {
			t.Errorf("link style should not be applied: %v", segment)
		}
	}

	// Containers don't get link styles.
	widget.autoLinks = true
	widget.isContainer = true
	strips = VisualToStrips(widget, content, 20, nil, NullStyle)
	for _, segment := range strips[0].Segments {
		if segment.Style != nil && segment.Style.Underline != nil && *segment.Style.Underline {
			t.Errorf("link style should not be applied to container: %v", segment)
		}
	}

	// Selecting disables link styles.
	widget.isContainer = false
	widget.screen.selecting = true
	strips = VisualToStrips(widget, content, 20, nil, NullStyle)
	for _, segment := range strips[0].Segments {
		if segment.Style != nil && segment.Style.Underline != nil && *segment.Style.Underline {
			t.Errorf("link style should not be applied while selecting: %v", segment)
		}
	}
}

func TestVisualToStripsContentAlign(t *testing.T) {
	widget := newVisualTestWidget()
	if err := widget.styles.SetStyleProperty("content_align_horizontal", "center"); err != nil {
		t.Fatalf("SetStyleProperty: %v", err)
	}
	content := NewContent("abc")
	strips := VisualToStrips(widget, content, 7, nil, NullStyle)
	if len(strips) != 1 || strips[0].Text() != "  abc  " || strips[0].CellLength() != 7 {
		t.Errorf("centered strips = %q", stripKeys(strips))
	}

	if err := widget.styles.SetStyleProperty("content_align_horizontal", "right"); err != nil {
		t.Fatalf("SetStyleProperty: %v", err)
	}
	if err := widget.styles.SetStyleProperty("content_align_vertical", "bottom"); err != nil {
		t.Fatalf("SetStyleProperty: %v", err)
	}
	strips = VisualToStrips(widget, content, 7, visualTestIntPtr(3), NullStyle)
	if len(strips) != 3 {
		t.Fatalf("got %d strips, want 3", len(strips))
	}
	if got := stripKeys(strips); got[0] != "       " || got[1] != "       " || got[2] != "    abc" {
		t.Errorf("bottom-right strips = %q", got)
	}
}

func TestVisualToStripsRules(t *testing.T) {
	widget := newVisualTestWidget()
	if err := widget.styles.SetStyleProperty("text_align", "right"); err != nil {
		t.Fatalf("SetStyleProperty: %v", err)
	}
	if err := widget.styles.SetStyleProperty("line_pad", 1); err != nil {
		t.Fatalf("SetStyleProperty: %v", err)
	}
	content := NewContent("a b c d")
	strips := VisualToStrips(widget, content, 6, nil, NullStyle)
	if len(strips) == 0 {
		t.Fatal("expected strips")
	}
	for index, strip := range strips {
		if strip.CellLength() != 6 {
			t.Errorf("strip %d cell length = %d, want 6 (%q)", index, strip.CellLength(), strip.Text())
		}
	}
}

func TestVisualToStripsContent(t *testing.T) {
	widget := newVisualTestWidget()
	content, err := ContentFromMarkup("[red]hello[/red] world")
	if err != nil {
		t.Fatalf("ContentFromMarkup: %v", err)
	}
	strips := VisualToStrips(widget, content, 20, nil, NullStyle)
	if len(strips) != 1 || strips[0].Text() != "hello world" {
		t.Fatalf("strips = %q", stripKeys(strips))
	}
	if len(strips[0].Segments) != 2 {
		t.Fatalf("segments = %v", strips[0].Segments)
	}
	if strips[0].Segments[0].Style == nil || strips[0].Segments[0].Style.Color == nil {
		t.Errorf("expected red segment, got %v", strips[0].Segments[0])
	}
	second := strips[0].Segments[1].Style
	if second == nil || second.Color != nil || second.Bgcolor != nil {
		t.Errorf("expected uncolored second segment, got %v", second)
	}
	if offset, ok := second.Meta["offset"]; !ok || offset != (txgeom.Offset{X: 5, Y: 0}) {
		t.Errorf("second segment offset meta = %v, want {5 0}", second.Meta["offset"])
	}
}

// ---------------------------------------------------------------------------
// Coverage tests for alternate duck-typed widget shapes and fallbacks
// ---------------------------------------------------------------------------

type visualTestReflectScreen struct {
	selecting bool
	styles    *txcss.RenderStyles
}

func (s *visualTestReflectScreen) Selecting() bool { return s.selecting }

func (s *visualTestReflectScreen) GetComponentStyles(names ...string) *txcss.RenderStyles {
	return s.styles
}

type visualTestReflectWidget struct {
	app            *visualTestApp
	screen         *visualTestReflectScreen
	selection      txselection.Selection
	styles         *txcss.RenderStyles
	autoLinks      bool
	isContainer    bool
	linkStyle      richstyle.Style
	postRenderSeen *richstyle.Style
	postResult     any
}

func (w *visualTestReflectWidget) App() any                             { return w.app }
func (w *visualTestReflectWidget) TextSelection() txselection.Selection { return w.selection }
func (w *visualTestReflectWidget) Screen() any                          { return w.screen }
func (w *visualTestReflectWidget) Styles() *txcss.RenderStyles          { return w.styles }
func (w *visualTestReflectWidget) GetStyle(style StyleOrString) Style {
	return contentDefaultGetStyle(style)
}
func (w *visualTestReflectWidget) AutoLinks() bool   { return w.autoLinks }
func (w *visualTestReflectWidget) IsContainer() bool { return w.isContainer }
func (w *visualTestReflectWidget) LinkStyle() *richstyle.Style {
	style := w.linkStyle
	return &style
}
func (w *visualTestReflectWidget) PostRender(renderable any, baseStyle *richstyle.Style) any {
	if baseStyle != nil {
		seen := *baseStyle
		w.postRenderSeen = &seen
	}
	if w.postResult != nil {
		return w.postResult
	}
	return renderable
}

func TestVisualToStripsAlternateWidgetShapes(t *testing.T) {
	app := newVisualTestApp(80, 24)
	base := txcss.NewStyles()
	if err := base.SetBackground("red"); err != nil {
		t.Fatalf("SetBackground: %v", err)
	}
	screenStyles := txcss.NewRenderStyles(nil, base, txcss.NewStyles())
	underline := true
	widget := &visualTestReflectWidget{
		app:       app,
		screen:    &visualTestReflectScreen{styles: screenStyles},
		selection: txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}, End: &txgeom.Offset{X: 3, Y: 0}},
		styles:    txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles()),
		autoLinks: true,
		linkStyle: richstyle.Style{Underline: &underline},
	}
	content := NewContent("click here", WithContentSpans(Span{0, 5, Style{Meta: map[string]any{"@click": "do"}}}))
	strips := VisualToStrips(widget, content, 20, nil, NullStyle)
	if len(strips) != 1 || strips[0].Text() != "click here" {
		t.Fatalf("strips = %q", stripKeys(strips))
	}
	// Selection style (background) applied to first 3 chars; link style applied
	// to the "@click" span.
	var selected, linked strings.Builder
	for _, segment := range strips[0].Segments {
		if segment.Style == nil {
			continue
		}
		if segment.Style.Bgcolor != nil {
			selected.WriteString(segment.Text)
		}
		if segment.Style.Underline != nil && *segment.Style.Underline {
			linked.WriteString(segment.Text)
		}
	}
	if selected.String() != "cli" {
		t.Errorf("selected = %q, want %q", selected.String(), "cli")
	}
	if linked.String() != "click" {
		t.Errorf("linked = %q, want %q", linked.String(), "click")
	}

	// GetStyle reflection path: string style resolves, Style passes through
	// the default resolver.
	getStyle := visualWidgetGetStyle(widget)
	if got := getStyle("bold"); !got.Equal(contentTestStyle(t, "bold")) {
		t.Errorf("GetStyle(bold) = %v", got)
	}
	if got := getStyle(contentTestStyle(t, "red")); !got.Equal(contentTestStyle(t, "red")) {
		t.Errorf("GetStyle(Style) = %v", got)
	}
	if got := getStyle(nil); !got.IsNull() {
		t.Errorf("GetStyle(nil) = %v", got)
	}
}

// visualTestStringStyleWidget has a GetStyle that only accepts strings.
type visualTestStringStyleWidget struct{}

func (w *visualTestStringStyleWidget) GetStyle(style string) Style {
	resolved, err := ParseStyle(style)
	if err != nil {
		return NullStyle
	}
	return resolved
}

func TestVisualWidgetGetStyleFallbacks(t *testing.T) {
	// A widget whose GetStyle does not implement the canonical Signature falls
	// back to the default resolver.
	widget := &visualTestStringStyleWidget{}
	getStyle := visualWidgetGetStyle(widget)
	if got := getStyle("bold"); !got.Equal(contentTestStyle(t, "bold")) {
		t.Errorf("GetStyle(bold) = %v", got)
	}
	if got := getStyle(contentTestStyle(t, "red")); !got.Equal(contentTestStyle(t, "red")) {
		t.Errorf("GetStyle(Style) = %v", got)
	}
	if got := getStyle(nil); !got.IsNull() {
		t.Errorf("GetStyle(nil) = %v", got)
	}
	// nil widget returns the default resolver.
	if got := visualWidgetGetStyle(nil)("bold"); !got.Equal(contentTestStyle(t, "bold")) {
		t.Errorf("nil widget GetStyle = %v", got)
	}
}

type visualTestIsSelectingScreen struct{}

func (s *visualTestIsSelectingScreen) IsSelecting() bool { return true }

type visualTestUnderscoreScreen struct{}

type visualTestAppHost struct {
	console *richconsole.Console
}

func (a *visualTestAppHost) IsRunning() bool               { return true }
func (a *visualTestAppHost) IsClosing() bool               { return false }
func (a *visualTestAppHost) IsClosed() bool                { return false }
func (a *visualTestAppHost) IsExit() bool                  { return false }
func (a *visualTestAppHost) Features() map[string]bool     { return nil }
func (a *visualTestAppHost) HandleException(err error)     {}
func (a *visualTestAppHost) Screen() any                   { return nil }
func (a *visualTestAppHost) Console() *richconsole.Console { return a.console }

type visualTestAppHostWidget struct {
	app *visualTestAppHost
}

func (w *visualTestAppHostWidget) App() AppHost { return w.app }

func TestVisualWidgetBoolAndLinkHelpers(t *testing.T) {
	widget := &visualTestWidget{
		screen:      &visualTestScreen{selecting: true},
		autoLinks:   true,
		isContainer: true,
	}
	if !visualWidgetAutoLinks(widget) {
		t.Error("AutoLinks should be true")
	}
	if !visualWidgetIsContainer(widget) {
		t.Error("IsContainer should be true")
	}
	if !visualWidgetSelecting(widget) {
		t.Error("Screen Selecting should be true")
	}
	if visualWidgetAutoLinks(nil) || visualWidgetIsContainer(nil) || visualWidgetSelecting(nil) {
		t.Error("nil widget helpers should be false")
	}
	if visualWidgetAutoLinks(&visualTestWidget{}) {
		t.Error("AutoLinks false should be false")
	}
	if !visualWidgetAutoLinks(&visualTestOptionsWidget{}) {
		t.Error("default AutoLinks should be true")
	}
	if visualWidgetSelecting(&visualTestWidget{}) {
		t.Error("nil screen should not be selecting")
	}
	selectingWidget := &visualTestReflectWidget{screen: &visualTestReflectScreen{selecting: true}}
	if !visualWidgetSelecting(selectingWidget) {
		t.Error("Selecting method should be true")
	}
	if visualWidgetSelecting(&visualTestReflectWidget{screen: &visualTestReflectScreen{selecting: false}}) {
		t.Error("Selecting method false should be false")
	}

	// Link style variants.
	underline := true
	richStyle := richstyle.Style{Underline: &underline}
	if got := visualWidgetLinkStyle(&visualTestReflectWidget{linkStyle: richStyle}); !got.Equal(richStyle) {
		t.Errorf("LinkStyle() *rich.Style = %v", got)
	}
	if got := visualWidgetLinkStyle(&visualTestWidget{linkStyle: richStyle}); !got.Equal(richStyle) {
		t.Errorf("LinkStyle() rich.Style = %v", got)
	}
	if got := visualWidgetLinkStyle(nil); !got.IsNull() {
		t.Errorf("LinkStyle() nil widget = %v", got)
	}

	// App() AppHost variant.
	appHostWidget := &visualTestAppHostWidget{app: &visualTestAppHost{console: richconsole.NewConsole(richconsole.WithWidth(80), richconsole.WithHeight(24))}}
	if got := visualWidgetConsole(appHostWidget); got == nil {
		t.Error("console from AppHost should be non-nil")
	}
	if got := visualWidgetConsole(nil); got != nil {
		t.Error("console for nil widget should be nil")
	}
}

func TestVisualScreenSelectionStylesVariants(t *testing.T) {
	// Screen exposing GetComponentStyles(names ...string) *RenderStyles.
	screenStyles := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	widget := &visualTestReflectWidget{screen: &visualTestReflectScreen{styles: screenStyles}}
	if got := visualScreenSelectionStyles(widget); got != screenStyles {
		t.Error("GetComponentStyles (single return) not used")
	}
	// nil screen.
	if got := visualScreenSelectionStyles(&visualTestReflectWidget{}); got != nil {
		t.Error("nil screen should yield nil styles")
	}
	if got := visualScreenSelectionStyles(nil); got != nil {
		t.Error("nil widget should yield nil styles")
	}
}

func TestVisualScreenMethodVariants(t *testing.T) {
	// Direct helper coverage.
	if visualWidgetSelecting(nil) {
		t.Error("nil widget selecting")
	}
	if visualWidgetSelecting(&visualTestReflectWidget{screen: &visualTestReflectScreen{}}) {
		t.Error("screen not selecting")
	}
	// Widget with Screen() any returning an IsSelecting screen.
	widget := &visualTestIsSelectingWidget{screen: &visualTestIsSelectingScreen{}}
	if !visualWidgetSelecting(widget) {
		t.Error("IsSelecting screen should report selecting")
	}
	// Screens without typed selection methods are not selecting.
	underscore := &visualTestUnderscoreWidget{screen: &visualTestUnderscoreScreen{}}
	if visualWidgetSelecting(underscore) {
		t.Error("screen without IsSelecting should not report selecting")
	}
}

type visualTestIsSelectingWidget struct{ screen *visualTestIsSelectingScreen }

func (w *visualTestIsSelectingWidget) Screen() any { return w.screen }

type visualTestUnderscoreWidget struct{ screen *visualTestUnderscoreScreen }

func (w *visualTestUnderscoreWidget) Screen() any { return w.screen }

type visualTestAppOptionsPtr struct {
	console *richconsole.Console
	options richgeometry.ConsoleOptions
}

func (a *visualTestAppOptionsPtr) Console() *richconsole.Console { return a.console }
func (a *visualTestAppOptionsPtr) ConsoleOptions() *richgeometry.ConsoleOptions {
	options := a.options
	return &options
}

func TestRichVisualConsoleFallbacks(t *testing.T) {
	// Widget without app: default console and options.
	renderable := &visualTestRenderable{segments: []richcore.Segment{{Text: "ab\ncd\n"}}}
	visual := NewRichVisual(nil, renderable)
	if got := visual.GetHeight(nil, 10); got != 2 {
		t.Errorf("GetHeight no app = %d, want 2", got)
	}
	strips := visual.RenderStrips(3, nil, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if got := stripKeys(strips); len(got) != 2 || got[0] != "ab" || got[1] != "cd" {
		t.Errorf("RenderStrips no app = %q", got)
	}
	if got := visual.GetOptimalWidth(nil, 7); got != 7 {
		t.Errorf("GetOptimalWidth non-measurable = %d, want 7", got)
	}
	textVisual := NewRichVisual(nil, richcore.NewText("hello"))
	if got := textVisual.GetOptimalWidth(nil, 40); got != 5 {
		t.Errorf("GetOptimalWidth text no app = %d, want 5", got)
	}

	// ConsoleOptions() *rich.ConsoleOptions variant.
	appPtr := &visualTestAppOptionsPtr{console: richconsole.NewConsole(richconsole.WithWidth(80), richconsole.WithHeight(24))}
	appPtr.options = appPtr.console.Options()
	ptrWidget := &visualTestOptionsWidget{app: appPtr}
	if got := NewRichVisual(ptrWidget, renderable).GetHeight(nil, 10); got != 2 {
		t.Errorf("GetHeight pointer options app = %d", got)
	}
	// measure() caches the measurement.
	measurable := NewRichVisual(ptrWidget, richcore.NewText("hi"))
	options := appPtr.console.Options()
	if got := measurable.measure(appPtr.console, options).Maximum; got != 2 {
		t.Errorf("measure = %d", got)
	}
}

type visualTestOptionsWidget struct{ app any }

func (w *visualTestOptionsWidget) App() any { return w.app }

func TestVisualWidgetPostRenderVariants(t *testing.T) {
	// nil widget returns renderable unchanged.
	if got := visualWidgetPostRender(nil, "x", richstyle.Style{}); got != "x" {
		t.Errorf("nil widget PostRender = %v", got)
	}
	// Widget without PostRender.
	plain := &visualTestNoMethodsWidget{}
	if got := visualWidgetPostRender(plain, "x", richstyle.Style{}); got != "x" {
		t.Errorf("default PostRender = %v", got)
	}
	// Widget with the canonical PostRender signature is invoked.
	widget := &visualTestWidget{}
	if got := visualWidgetPostRender(widget, "x", richstyle.Style{}); got != "x" {
		t.Errorf("canonical PostRender = %v", got)
	}
}

type visualTestRichCast struct {
	renderable any
}

func (r *visualTestRichCast) Rich() richgeometry.RenderableType { return r.renderable }

type visualTestVisualizeNil struct{}

func (v *visualTestVisualizeNil) Visualize() any { return nil }

type visualTestVisualizeConcrete struct{}

func (v *visualTestVisualizeConcrete) Visualize() any { return NewContent("concrete") }

type visualTestVisualizeTwoArg struct{}

func (v *visualTestVisualizeTwoArg) Visualize(widget any, obj any) any {
	return NewContent("two-arg")
}

type visualTestVisualizeRenderable struct{}

func (v *visualTestVisualizeRenderable) Visualize() any { return 42 }

type visualTestOpaque struct{}

type visualTestTextualizeReflect struct{}

func (v *visualTestTextualizeReflect) Textualize() bool { return true }

func TestVisualizeVariants(t *testing.T) {
	widget := newVisualTestWidget()

	// nil object.
	if _, err := Visualize(widget, nil); err == nil {
		t.Error("expected error for nil object")
	} else if !strings.Contains(err.Error(), "'NoneType'") {
		t.Errorf("nil error = %v", err)
	}

	// Visualize() returning nil.
	if visual, err := Visualize(widget, &visualTestVisualizeNil{}); visual != nil || err != nil {
		t.Errorf("Visualize(nil result) = %v, %v", visual, err)
	}

	// Visualize() returning any with a concrete Visual value.
	visual, err := Visualize(widget, &visualTestVisualizeConcrete{})
	if err != nil || visual == nil || visual.(*Content).Plain() != "concrete" {
		t.Errorf("Visualize(concrete) = %v, %v", visual, err)
	}

	// Two-argument Visualize returning any.
	visual, err = Visualize(widget, &visualTestVisualizeTwoArg{})
	if err != nil || visual == nil || visual.(*Content).Plain() != "two-arg" {
		t.Errorf("Visualize(two-arg) = %v, %v", visual, err)
	}

	// Visualize() returning a non-renderable value yields nil.
	if nilVisual, nilErr := Visualize(widget, &visualTestVisualizeRenderable{}); nilVisual != nil || nilErr != nil {
		t.Errorf("Visualize(non-renderable) = %v, %v", nilVisual, nilErr)
	}

	// RichCast renderable is cast before wrapping.
	cast := &visualTestRichCast{renderable: richcore.NewText("cast")}
	visual, err = Visualize(widget, cast)
	if err != nil {
		t.Fatalf("Visualize(RichCast): %v", err)
	}
	richVisual, ok := visual.(*RichVisual)
	if !ok {
		t.Fatalf("Visualize(RichCast) = %T", visual)
	}
	if _, ok := richVisual.Renderable().(*richcore.Text); !ok {
		t.Errorf("RichCast renderable = %T", richVisual.Renderable())
	}

	// Pointer type name in error message.
	_, err = Visualize(widget, &visualTestOpaque{})
	if err == nil || !strings.Contains(err.Error(), "'visualTestOpaque'") {
		t.Errorf("pointer type error = %v", err)
	}

	// Unnamed type (map) in error message.
	_, err = Visualize(widget, map[string]int{})
	if err == nil || !strings.Contains(err.Error(), "map[string]int") {
		t.Errorf("map type error = %v", err)
	}

	// Only the canonical Textualize() interface is recognized.
	if IsVisual(&visualTestTextualizeReflect{}) {
		t.Error("non-canonical Textualize() bool should not be detected")
	}

	// Visualize error value.
	visualErr := NewVisualError("boom")
	if visualErr.Error() != "boom" {
		t.Errorf("VisualError = %q", visualErr.Error())
	}
}

func TestToStripsOptions(t *testing.T) {
	style := contentTestStyle(t, "red")
	options := toStripsOptions{applySelection: true}
	WithToStripsPostStyle(style)(&options)
	if options.postStyle == nil || !options.postStyle.Equal(style) {
		t.Error("WithToStripsPostStyle did not set post style")
	}
	WithToStripsPad(true)(&options)
	if !options.pad {
		t.Error("WithToStripsPad did not set pad")
	}
	WithToStripsApplySelection(false)(&options)
	if options.applySelection {
		t.Error("WithToStripsApplySelection did not clear applySelection")
	}
	// Nil options are ignored.
	VisualToStrips(newVisualTestWidget(), NewContent("x"), 5, nil, NullStyle, nil)
}

func TestVisualMeasureRich(t *testing.T) {
	console := richconsole.NewConsole(richconsole.WithWidth(80), richconsole.WithHeight(24))
	if got := visualMeasureRich(console, "hello", 10, nil); got != 5 {
		t.Errorf("measure string = %d", got)
	}
	// Measurable with nil container width uses console options.
	if got := visualMeasureRich(console, richcore.NewText("hello"), 10, nil); got != 5 {
		t.Errorf("measure Text nil container = %d", got)
	}
	// Non-measurable returns default.
	if got := visualMeasureRich(console, &visualTestRenderable{}, 17, nil); got != 17 {
		t.Errorf("measure default = %d", got)
	}
	// Negative measurement maximum clamps to 0.
	if got := visualMeasureRich(console, &visualTestNegativeMeasure{}, 5, nil); got != 0 {
		t.Errorf("negative measure = %d, want 0", got)
	}
}

type visualTestNegativeMeasure struct{}

func (m *visualTestNegativeMeasure) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	return nil
}

func (m *visualTestNegativeMeasure) Measure(console richcore.Console, options richgeometry.ConsoleOptions) richcore.Measurement {
	return richcore.Measurement{Minimum: -5, Maximum: -3}
}

// ---------------------------------------------------------------------------
// Additional coverage for duck-typed helper fallbacks
// ---------------------------------------------------------------------------

type visualTestValueSelectionWidget struct {
	sel txselection.Selection
}

func (w *visualTestValueSelectionWidget) TextSelection() txselection.Selection { return w.sel }

type visualTestAnySelectionWidget struct {
	result any
}

func (w *visualTestAnySelectionWidget) TextSelection() any { return w.result }

type visualTestAnyStylesWidget struct{ styles any }

func (w *visualTestAnyStylesWidget) Styles() any { return w.styles }

type visualTestStringStylesWidget struct{}

func (w *visualTestStringStylesWidget) Styles() string { return "" }

type visualTestAnyLinkStyleWidget struct{ linkStyle any }

func (w *visualTestAnyLinkStyleWidget) LinkStyle() any { return w.linkStyle }

type visualTestNilPtrLinkStyleWidget struct{}

func (w *visualTestNilPtrLinkStyleWidget) LinkStyle() *richstyle.Style { return nil }

type visualTestReflectionAppWidget struct{ app *visualTestApp }

func (w *visualTestReflectionAppWidget) App() any {
	if w.app == nil {
		return nil
	}
	return w.app
}

type visualTestNoMethodsWidget struct{}

type visualTestTextualizeNoReturn struct{}

func (v *visualTestTextualizeNoReturn) Textualize() {}

type visualTestTestError struct{}

func (visualTestTestError) Error() string { return "test error" }

type visualTestErrorScreen struct{}

func (s *visualTestErrorScreen) GetComponentStyles(names ...string) (*txcss.RenderStyles, error) {
	return nil, visualTestTestError{}
}

type visualTestErrorScreenWidget struct{ screen *visualTestErrorScreen }

func (w *visualTestErrorScreenWidget) Screen() any { return w.screen }

type visualTestAnyStylesScreen struct{ styles *txcss.RenderStyles }

func (s *visualTestAnyStylesScreen) GetComponentStyles(names ...string) any {
	return s.styles
}

type visualTestAnyStylesScreenWidget struct{ screen *visualTestAnyStylesScreen }

func (w *visualTestAnyStylesScreenWidget) Screen() any { return w.screen }

type visualTestNoGetComponentStylesScreen struct{}

type visualTestNoGetComponentStylesScreenWidget struct {
	screen *visualTestNoGetComponentStylesScreen
}

func (w *visualTestNoGetComponentStylesScreenWidget) Screen() any { return w.screen }

func TestVisualWidgetSelectionVariants(t *testing.T) {
	sel := txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 1}, End: &txgeom.Offset{X: 2, Y: 1}}
	valueWidget := &visualTestValueSelectionWidget{sel: sel}
	if got := visualWidgetSelection(valueWidget); got == nil || got.Start == nil || got.Start.X != 1 {
		t.Errorf("value Selection = %+v", got)
	}
	pointerWidget := &visualTestWidget{selection: &sel}
	if got := visualWidgetSelection(pointerWidget); got != &sel {
		t.Errorf("*Selection result = %v", got)
	}
	if got := visualWidgetSelection(&visualTestAnySelectionWidget{result: &sel}); got != nil {
		t.Errorf("non-canonical TextSelection should yield nil, got %v", got)
	}
	if got := visualWidgetSelection(&visualTestNoMethodsWidget{}); got != nil {
		t.Errorf("no method = %v", got)
	}
	if got := visualWidgetSelection(nil); got != nil {
		t.Errorf("nil widget = %v", got)
	}
}

func TestVisualWidgetStylesVariants(t *testing.T) {
	styles := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
	widget := &visualTestWidget{styles: styles}
	if got := visualWidgetStyles(widget); got != styles {
		t.Error("Styles() did not return styles")
	}
	widget.styles = nil
	if got := visualWidgetStyles(widget); got != nil {
		t.Error("Styles() nil should be nil")
	}
	// Non-canonical Styles signatures are ignored.
	if got := visualWidgetStyles(&visualTestAnyStylesWidget{styles: styles}); got != nil {
		t.Error("Styles() any should yield nil")
	}
	if got := visualWidgetStyles(&visualTestStringStylesWidget{}); got != nil {
		t.Error("Styles() string should yield nil")
	}
	if got := visualWidgetStyles(&visualTestNoMethodsWidget{}); got != nil {
		t.Error("no Styles method should yield nil")
	}
	if got := visualWidgetStyles(nil); got != nil {
		t.Error("nil widget should yield nil")
	}
	if got := visualWidgetRules(&visualTestWidget{}); got != nil {
		t.Errorf("nil styles rules = %v", got)
	}
	if got := visualWidgetRules(nil); got != nil {
		t.Errorf("nil widget rules = %v", got)
	}
	horizontal, vertical := visualWidgetContentAlign(nil)
	if horizontal != txcsstypes.AlignHorizontalLeft || vertical != txcsstypes.AlignVerticalTop {
		t.Errorf("nil content align = %v, %v", horizontal, vertical)
	}
	horizontal, vertical = visualWidgetContentAlign(&visualTestWidget{})
	if horizontal != txcsstypes.AlignHorizontalLeft || vertical != txcsstypes.AlignVerticalTop {
		t.Errorf("nil styles content align = %v, %v", horizontal, vertical)
	}
}

func TestVisualWidgetLinkStyleVariants(t *testing.T) {
	underline := true
	richStyle := richstyle.Style{Underline: &underline}
	if got := visualWidgetLinkStyle(&visualTestAnyLinkStyleWidget{linkStyle: richStyle}); !got.IsNull() {
		t.Errorf("non-canonical LinkStyle() any = %v, want null", got)
	}
	if got := visualWidgetLinkStyle(&visualTestNilPtrLinkStyleWidget{}); !got.IsNull() {
		t.Errorf("nil pointer LinkStyle = %v", got)
	}
	if got := visualWidgetLinkStyle(&visualTestNoMethodsWidget{}); !got.IsNull() {
		t.Errorf("no LinkStyle = %v", got)
	}
}

func TestVisualWidgetAppVariants(t *testing.T) {
	app := newVisualTestApp(80, 24)
	reflectionWidget := &visualTestReflectionAppWidget{app: app}
	if got := visualWidgetApp(reflectionWidget); got != app {
		t.Errorf("reflection App() = %v", got)
	}
	if got := visualWidgetConsole(reflectionWidget); got != app.console {
		t.Error("reflection App console mismatch")
	}
	if got := visualWidgetApp(&visualTestNoMethodsWidget{}); got != nil {
		t.Errorf("no App method = %v", got)
	}
	if got := visualWidgetApp(nil); got != nil {
		t.Errorf("nil widget App = %v", got)
	}
	// App returning a nil pointer is treated as nil console.
	nilAppWidget := &visualTestReflectionAppWidget{}
	if got := visualWidgetConsole(nilAppWidget); got != nil {
		t.Error("nil app pointer should yield nil console")
	}
}

func TestVisualScreenVariants(t *testing.T) {
	// Error-returning GetComponentStyles.
	errWidget := &visualTestErrorScreenWidget{screen: &visualTestErrorScreen{}}
	if got := visualScreenSelectionStyles(errWidget); got != nil {
		t.Errorf("error screen styles = %v", got)
	}
	// Non-canonical variadic method returning `any` is ignored.
	anyWidget := &visualTestAnyStylesScreenWidget{screen: &visualTestAnyStylesScreen{styles: txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())}}
	if got := visualScreenSelectionStyles(anyWidget); got != nil {
		t.Error("non-canonical GetComponentStyles should yield nil")
	}
	// Screen without GetComponentStyles.
	noStyles := &visualTestNoGetComponentStylesScreenWidget{screen: &visualTestNoGetComponentStylesScreen{}}
	if got := visualScreenSelectionStyles(noStyles); got != nil {
		t.Error("no GetComponentStyles should be nil")
	}
	// Screen returning nil.
	if got := visualScreen(&visualTestWidget{}); got != nil {
		t.Errorf("nil screen = %v", got)
	}
	if got := visualScreen(&visualTestNoMethodsWidget{}); got != nil {
		t.Errorf("no Screen method = %v", got)
	}
	if got := visualScreen(nil); got != nil {
		t.Errorf("nil widget screen = %v", got)
	}
}

type visualTestAppNilOptions struct{ console *richconsole.Console }

func (a *visualTestAppNilOptions) Console() *richconsole.Console { return a.console }
func (a *visualTestAppNilOptions) ConsoleOptions() *richgeometry.ConsoleOptions {
	return nil
}

func TestRichVisualConsoleOptionsNilAndTabSize(t *testing.T) {
	app := &visualTestAppNilOptions{console: richconsole.NewConsole(richconsole.WithWidth(80), richconsole.WithHeight(24))}
	widget := &visualTestOptionsWidget{app: app}
	renderable := &visualTestRenderable{segments: []richcore.Segment{{Text: "ab\n"}}}
	if got := NewRichVisual(widget, renderable).GetHeight(nil, 10); got != 1 {
		t.Errorf("GetHeight nil options app = %d", got)
	}

	// Text with an explicit tab size exercises the TabSize branch.
	tabbed := richcore.NewText("a\tb", richcore.WithTextTabSize(4))
	height := NewRichVisual(nil, tabbed).GetHeight(nil, 80)
	if height != 1 {
		t.Errorf("tabbed text height = %d, want 1", height)
	}
}

type visualTestPointerPostRenderWidget struct {
	seen *richstyle.Style
}

func (w *visualTestPointerPostRenderWidget) PostRender(renderable any, baseStyle *richstyle.Style) any {
	if baseStyle != nil {
		style := *baseStyle
		w.seen = &style
	}
	return renderable
}

func TestVisualWidgetPostRenderFallbacks(t *testing.T) {
	// Pointer-style interface PostRender.
	ptrWidget := &visualTestPointerPostRenderWidget{}
	got := visualWidgetPostRender(ptrWidget, "x", richstyle.NullStyle())
	if got != "x" {
		t.Errorf("pointer PostRender = %v", got)
	}
	if ptrWidget.seen == nil {
		t.Error("pointer PostRender did not receive style")
	}

	// Pointer PostRender through RichVisual.RenderStrips.
	widget := &visualTestPointerPostRenderWidget{}
	strips := NewRichVisual(widget, &visualTestRenderable{segments: []richcore.Segment{{Text: "hi\n"}}}).
		RenderStrips(5, nil, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(strips) != 1 || strips[0].Text() != "hi" {
		t.Errorf("RenderStrips pointer PostRender = %q", stripKeys(strips))
	}
	if widget.seen == nil {
		t.Error("RenderStrips did not call pointer PostRender")
	}

	// Negative height yields no strips.
	negativeHeight := -1
	strips = NewRichVisual(nil, &visualTestRenderable{segments: []richcore.Segment{{Text: "hi\n"}}}).
		RenderStrips(5, &negativeHeight, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(strips) != 0 {
		t.Errorf("negative height strips = %q", stripKeys(strips))
	}
}

type visualTestZeroReturnVisualize struct{}

func (v *visualTestZeroReturnVisualize) Visualize() {}

type visualTestNilPointerVisualize struct{}

func (v *visualTestNilPointerVisualize) Visualize() any { return (*Content)(nil) }

type visualTestIncompatibleVisualize struct{}

func (v *visualTestIncompatibleVisualize) Visualize(widget int, obj string) Visual {
	return NewContent("incompatible")
}

type visualTestWrongArityVisualize struct{}

func (v *visualTestWrongArityVisualize) Visualize(a int) Visual { return nil }

func TestVisualCallVisualizeFallbacks(t *testing.T) {
	widget := newVisualTestWidget()

	// Nil object passed directly to the helper.
	if result, ok, found := visualCallVisualize(nil, widget); found || ok || result != nil {
		t.Errorf("nil obj = %v, %v, %v", result, ok, found)
	}
	if result, ok, found := visualCallVisualize(widget, &visualTestNoMethodsWidget{}); found || ok || result != nil {
		t.Errorf("no Visualize = %v, %v, %v", result, ok, found)
	}
	// Non-canonical Visualize signatures are not found.
	if _, _, found := visualCallVisualize(&visualTestIncompatibleVisualize{}, widget); found {
		t.Error("incompatible Visualize should not be found")
	}
	if _, _, found := visualCallVisualize(&visualTestWrongArityVisualize{}, widget); found {
		t.Error("wrong arity Visualize should not be found")
	}
	if _, _, found := visualCallVisualize(&visualTestZeroReturnVisualize{}, widget); found {
		t.Error("zero-return Visualize should not be found")
	}
	// Nil pointer return is normalized to nil.
	if result, ok, found := visualCallVisualize(&visualTestNilPointerVisualize{}, widget); !found || !ok || result != nil {
		t.Errorf("nil pointer Visualize = %v, %v, %v", result, ok, found)
	}
	if visual, err := Visualize(widget, &visualTestNilPointerVisualize{}); visual != nil || err != nil {
		t.Errorf("Visualize nil result = %v, %v", visual, err)
	}

	// Textualize method with no return is detected as a Visual protocol.
	if !IsVisual(&visualTestTextualizeNoReturn{}) {
		t.Error("Textualize() no-return should be detected")
	}
}

type visualTestSliceVisual struct {
	strips []*txrender.Strip
}

func (v *visualTestSliceVisual) RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip {
	return v.strips
}

func (v *visualTestSliceVisual) GetOptimalWidth(rules txcss.RulesMap, containerWidth int) int {
	return 0
}
func (v *visualTestSliceVisual) GetMinimalWidth(rules txcss.RulesMap) int      { return 1 }
func (v *visualTestSliceVisual) GetHeight(rules txcss.RulesMap, width int) int { return len(v.strips) }

func TestVisualToStripsNilStrips(t *testing.T) {
	visual := &visualTestSliceVisual{strips: []*txrender.Strip{nil, txrender.NewStrip([]richcore.Segment{{Text: "ab"}})}}
	strips := VisualToStrips(newVisualTestWidget(), visual, 4, nil, NullStyle, WithToStripsPad(true))
	if len(strips) != 2 || strips[0] != nil || strips[1] == nil {
		t.Fatalf("nil strip handling = %v", stripKeys(strips))
	}
	// Padding handles nil strips from the inner visual.
	padding := NewPadding(visual, txgeom.Spacing{Top: 1, Bottom: 1, Left: 1, Right: 1})
	padded := padding.RenderStrips(10, nil, NullStyle, RenderOptions{GetStyle: contentDefaultGetStyle})
	if len(padded) != 4 || padded[1] != nil {
		t.Errorf("padded nil strip = %v", stripKeys(padded))
	}
	// Zero width returns no strips.
	if got := padding.RenderStrips(2, nil, NullStyle, RenderOptions{}); len(got) != 0 {
		t.Errorf("zero-width padding = %q", stripKeys(got))
	}
}

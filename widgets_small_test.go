package textual

// widgets_small_test.go tests the small widgets ported from
// textual/widgets: Static, Label, Pretty, Link, Digits, Sparkline,
// LoadingIndicator, Placeholder, Tooltip, Toast/ToastHolder/ToastRack, Welcome,
// KeyPanel/BindingsTable, ContentSwitcher and HelpPanel.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	richalign "github.com/chhongzh/go-rich/align"
	richbox "github.com/chhongzh/go-rich/box"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richmarkdown "github.com/chhongzh/go-rich/markdown"
	richtable "github.com/chhongzh/go-rich/table"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Test helpers and test widget classes
// ---------------------------------------------------------------------------

type wsKeyWidget struct {
	Widget
}

type wsHelpWidget struct {
	Widget
}

func (w *wsHelpWidget) Compose() []any {
	return []any{NewStatic("child", WithID("help-child"), WithCanFocus(true))}
}

func init() {
	help := "\n    This is the ws help text.\n\n    Indented line.\n    "
	groupTitle := "Ws Key Widget"
	RegisterDOMNodeClass(&wsHelpWidget{}, DOMNodeClassConfig{Help: &help})
	RegisterDOMNodeClass(&wsKeyWidget{}, DOMNodeClassConfig{
		Bindings: []txbinding.BindingType{
			txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha action")),
			txbinding.NewBinding("b", "alpha", txbinding.WithBindingDescription("Alpha action"), txbinding.WithBindingKeyDisplay("B")),
			txbinding.NewBinding("c", "beta", txbinding.WithBindingDescription("[b]Beta[/b]"), txbinding.WithBindingTooltip("Beta tip")),
			txbinding.NewBinding("z", "hidden", txbinding.WithBindingDescription("Hidden"), txbinding.WithBindingSystem(true)),
		},
		BindingGroupTitle: &groupTitle,
	})
}

// wsOuter unwraps a DOM node or widget value to the outermost widget value.
func wsOuter(value any) any {
	if widget := widgetOf(value); widget != nil {
		return widget.outerSelf()
	}
	return value
}

// wsRecover runs fn and returns the recovered panic value (nil when there was
// no panic).
func wsRecover(fn func()) (recovered any) {
	defer func() { recovered = recover() }()
	fn()
	return nil
}

// wsRichRender renders a Rich renderable to plain text.
func wsRichRender(renderable any, width int) string {
	console := richconsole.NewConsole(
		richconsole.WithWidth(width),
		richconsole.WithNoColor(true),
		richconsole.WithForceTerminal(true),
	)
	return console.Capture(func() { console.Print(renderable) })
}

// wsWaitFor polls condition until it is true or a short timeout elapses.
func wsWaitFor(condition func() bool) bool {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return condition()
}

// wsWaitIdle waits until the process is idle without invoking Pilot's
// timerUpdate. The screen's update timer runs on its own goroutine; calling
// Pilot.Pause concurrently with a pending screen update can render the same
// widget from two goroutines (a scaffold timer race).
func wsWaitIdle() error {
	return WaitForIdle(context.Background(), WithMinSleep(0.05), WithMaxSleep(2))
}

// wsAppWithCompose builds an atApp that composes the result of compose.
func wsAppWithCompose(compose func() []any, options ...AppOption) *atApp {
	app := atNewApp(options...)
	app.compose = compose
	return app
}

// wsStringPtr returns a pointer to value.
func wsStringPtr(value string) *string { return &value }

// wsToastWidgets returns the mounted *Toast widgets under root.
func wsToastWidgets(root any) []*Toast {
	dn := domNodeOf(root)
	if dn == nil {
		return nil
	}
	query, err := dn.Query("Toast")
	if err != nil || query == nil {
		return nil
	}
	toasts := make([]*Toast, 0)
	for _, node := range query.Nodes() {
		if toast, ok := wsOuter(node).(*Toast); ok {
			toasts = append(toasts, toast)
		}
	}
	return toasts
}

// wsFakeScreen is a minimal screen stand-in for HelpPanel helpers.
type wsFakeScreen struct {
	Focused any
	active  bool
}

func (s *wsFakeScreen) IsActive() bool { return s.active }

// wsFindToastRack returns the screen's internal ToastRack.
func wsFindToastRack(screen any) (*ToastRack, error) {
	dn := domNodeOf(screen)
	if dn == nil {
		return nil, errors.New("screen is not a DOM node")
	}
	found, err := dn.QueryOne("ToastRack")
	if err != nil {
		return nil, err
	}
	rack, ok := wsOuter(found).(*ToastRack)
	if !ok {
		return nil, fmt.Errorf("found %T, want *ToastRack", found)
	}
	return rack, nil
}

// ---------------------------------------------------------------------------
// Static
// ---------------------------------------------------------------------------

func TestStaticWidgetContentAndOptions(t *testing.T) {
	s := NewStatic(
		"Hello [b]World[/b]",
		WithID("static1"),
		WithClasses("a b"),
		WithStaticExpand(true),
		WithStaticShrink(true),
	)
	if s.ID() != "static1" {
		t.Errorf("ID = %q, want static1", s.ID())
	}
	if !s.HasClass("a") || !s.HasClass("b") {
		t.Errorf("classes = %v, want a and b", s.Classes())
	}
	if !s.Expand() {
		t.Error("Expand() = false, want true")
	}
	if !s.Shrink() {
		t.Error("Shrink() = false, want true")
	}
	if s.Content() != "Hello [b]World[/b]" {
		t.Errorf("Content() = %#v", s.Content())
	}
	visual := s.Visual()
	content, ok := visual.(*Content)
	if !ok {
		t.Fatalf("Visual() = %T, want *Content", visual)
	}
	if content.Plain() != "Hello World" {
		t.Errorf("visual plain = %q, want %q", content.Plain(), "Hello World")
	}
	// The visual is cached until the content changes.
	if s.Visual() != visual {
		t.Error("Visual() did not return the cached visual")
	}
	if s.Render() != visual {
		t.Error("Render() did not return the visual")
	}

	defaults := NewStatic("plain")
	if defaults.Expand() || defaults.Shrink() {
		t.Errorf("default expand/shrink = %v/%v, want false/false", defaults.Expand(), defaults.Shrink())
	}
	if defaults.ID() != "" {
		t.Errorf("default ID = %q, want empty", defaults.ID())
	}
	if plain := defaults.Visual().(*Content).Plain(); plain != "plain" {
		t.Errorf("default visual plain = %q, want plain", plain)
	}

	noMarkup := NewStatic("[b]kept[/b]", WithMarkup(false))
	if got := noMarkup.Visual().(*Content).Plain(); got != "[b]kept[/b]" {
		t.Errorf("markup=false visual plain = %q, want literal markup", got)
	}

	rules := s.GetDefaultCSS()
	joined := ""
	for _, rule := range rules {
		joined += rule.CSS + "\n"
	}
	if !strings.Contains(joined, "Static {") || !strings.Contains(joined, "height: auto") {
		t.Errorf("Static default CSS = %q, want height: auto", joined)
	}
}

func TestStaticWidgetUpdateAndErrors(t *testing.T) {
	s := NewStatic("one")

	if err := s.Update("[i]two[/i]"); err != nil {
		t.Fatalf("Update markup: %v", err)
	}
	if s.Content() != "[i]two[/i]" {
		t.Errorf("Content() = %#v", s.Content())
	}
	if got := s.Visual().(*Content).Plain(); got != "two" {
		t.Errorf("visual plain = %q, want two", got)
	}

	if err := s.Update("three", false); err != nil {
		t.Fatalf("Update no layout: %v", err)
	}
	if got := s.Visual().(*Content).Plain(); got != "three" {
		t.Errorf("visual plain = %q, want three", got)
	}

	if err := s.SetContent("four"); err != nil {
		t.Fatalf("SetContent: %v", err)
	}
	if s.Content() != "four" {
		t.Errorf("Content() = %#v, want four", s.Content())
	}
	if got := s.Visual().(*Content).Plain(); got != "four" {
		t.Errorf("visual plain = %q, want four", got)
	}

	// Non-visualizable content is reported as an error and leaves the state
	// unchanged.
	if err := s.Update(42); err == nil {
		t.Error("Update(42) error = nil, want error")
	}
	if s.Content() != "four" {
		t.Errorf("Content() changed after failed Update: %#v", s.Content())
	}
	if err := s.SetContent(42); err == nil {
		t.Error("SetContent(42) error = nil, want error")
	}
	if s.Content() != "four" {
		t.Errorf("Content() changed after failed SetContent: %#v", s.Content())
	}
	if got := s.Visual().(*Content).Plain(); got != "four" {
		t.Errorf("visual plain = %q, want four", got)
	}

	// Visual() panics for content that could not be visualized.
	bad := NewStatic(42)
	recovered := wsRecover(func() { _ = bad.Visual() })
	if recovered == nil {
		t.Error("expected Visual() to panic for non-visualizable content")
	}

	// nil is not visualizable either.
	if err := s.SetContent(nil); err == nil {
		t.Error("SetContent(nil) error = nil, want error")
	}
}

// ---------------------------------------------------------------------------
// Label
// ---------------------------------------------------------------------------

func TestLabelWidget(t *testing.T) {
	allVariants := []string{"success", "error", "warning", "primary", "secondary", "accent"}

	cases := []struct {
		name    string
		options []any
		want    string
	}{
		{"default", nil, ""},
		{"option string", []any{WithLabelVariant("success")}, "success"},
		{"option variant", []any{WithLabelVariant(LabelVariantError)}, "error"},
		{"raw variant", []any{LabelVariantWarning}, "warning"},
		{"raw string", []any{"warning"}, "warning"},
		{"raw variant primary", []any{LabelVariantPrimary}, "primary"},
		{"raw variant secondary", []any{LabelVariantSecondary}, "secondary"},
		{"raw variant accent", []any{LabelVariantAccent}, "accent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			options := append([]any{}, tc.options...)
			options = append(options, WithID("label"), WithStaticExpand(true))
			label := NewLabel("Label [b]text[/b]", options...)
			if label.ID() != "label" {
				t.Errorf("ID = %q, want label", label.ID())
			}
			if !label.Expand() {
				t.Error("Expand() = false, want true")
			}
			if label.Content() != "Label [b]text[/b]" {
				t.Errorf("Content() = %#v", label.Content())
			}
			if got := label.Visual().(*Content).Plain(); got != "Label text" {
				t.Errorf("visual plain = %q, want Label text", got)
			}
			for _, variant := range allVariants {
				wantClass := variant == tc.want
				if label.HasClass(variant) != wantClass {
					t.Errorf("HasClass(%q) = %v, want %v", variant, label.HasClass(variant), wantClass)
				}
			}
			rules := label.GetDefaultCSS()
			joined := ""
			for _, rule := range rules {
				joined += rule.CSS + "\n"
			}
			for _, want := range []string{"Label {", "min-height: 1", "text-success", "text-error", "text-warning"} {
				if !strings.Contains(joined, want) {
					t.Errorf("Label default CSS missing %q:\n%s", want, joined)
				}
			}
		})
	}

	// nil option value is ignored.
	label := NewLabel("x", WithLabelVariant(nil))
	if label.HasClass("success") || label.HasClass("error") {
		t.Error("nil variant should not add a variant class")
	}
}

// ---------------------------------------------------------------------------
// Pretty
// ---------------------------------------------------------------------------

func TestPrettyWidget(t *testing.T) {
	pretty := NewPretty(map[string]int{"b": 2, "a": 1}, WithID("pretty"))
	if pretty.ID() != "pretty" {
		t.Errorf("ID = %q, want pretty", pretty.ID())
	}
	if pretty.Shrink() {
		t.Error("Shrink() = true, want false")
	}
	if pretty.PrettyRenderable() == nil {
		t.Fatal("PrettyRenderable() = nil")
	}
	if pretty.Render() != pretty.PrettyRenderable() {
		t.Error("Render() != PrettyRenderable()")
	}
	before := pretty.PrettyRenderable()
	out := wsRichRender(pretty.Render(), 40)
	if !strings.Contains(out, "1") || !strings.Contains(out, "2") {
		t.Errorf("pretty output = %q, want map contents", out)
	}

	pretty.Update([]int{3, 4, 5})
	if pretty.PrettyRenderable() == before {
		t.Error("Update did not replace the pretty renderable")
	}
	if pretty.Render() != pretty.PrettyRenderable() {
		t.Error("Render() != PrettyRenderable() after Update")
	}
	out = wsRichRender(pretty.Render(), 40)
	if !strings.Contains(out, "3") || !strings.Contains(out, "5") {
		t.Errorf("pretty output after update = %q", out)
	}

	joined := ""
	for _, rule := range pretty.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	if !strings.Contains(joined, "Pretty {") || !strings.Contains(joined, "height: auto") {
		t.Errorf("Pretty default CSS = %q", joined)
	}
}

// ---------------------------------------------------------------------------
// Link
// ---------------------------------------------------------------------------

func TestLinkWidgetState(t *testing.T) {
	link := NewLink(
		"Example",
		WithLinkURL("https://example.com"),
		WithLinkTooltip("Go there"),
		WithID("link1"),
		WithClasses("c1"),
	)
	if link.ID() != "link1" {
		t.Errorf("ID = %q, want link1", link.ID())
	}
	if !link.HasClass("c1") {
		t.Errorf("classes = %v, want c1", link.Classes())
	}
	if !link.CanFocus {
		t.Error("Link should be focusable")
	}
	if link.Text() != "Example" {
		t.Errorf("Text() = %q, want Example", link.Text())
	}
	if link.URL() != "https://example.com" {
		t.Errorf("URL() = %q", link.URL())
	}
	if link.Content() != "Example" {
		t.Errorf("Content() = %#v, want Example", link.Content())
	}
	if link.Tooltip() != "Go there" {
		t.Errorf("Tooltip() = %#v, want Go there", link.Tooltip())
	}
	if got := link.Visual().(*Content).Plain(); got != "Example" {
		t.Errorf("visual plain = %q, want Example", got)
	}

	// URL defaults to the text, and markup is disabled for links.
	markup := NewLink("[b]x[/b]")
	if markup.Text() != "[b]x[/b]" {
		t.Errorf("Text() = %q", markup.Text())
	}
	if markup.URL() != "[b]x[/b]" {
		t.Errorf("URL() = %q, want text as URL", markup.URL())
	}
	if got := markup.Visual().(*Content).Plain(); got != "[b]x[/b]" {
		t.Errorf("visual plain = %q, want literal markup", got)
	}
	if markup.Tooltip() != nil {
		t.Errorf("default Tooltip() = %#v, want nil", markup.Tooltip())
	}
	emptyURL := NewLink("Text", WithLinkURL(""))
	if emptyURL.URL() != "" {
		t.Errorf("empty URL = %q, want empty", emptyURL.URL())
	}

	// Changing the text updates the content (and visual) but not the URL.
	if err := markup.SetText("[i]y[/i]"); err != nil {
		t.Fatalf("SetText: %v", err)
	}
	if markup.Text() != "[i]y[/i]" {
		t.Errorf("Text() = %q", markup.Text())
	}
	if markup.Content() != "[i]y[/i]" {
		t.Errorf("Content() = %#v", markup.Content())
	}
	if got := markup.Visual().(*Content).Plain(); got != "[i]y[/i]" {
		t.Errorf("visual plain after SetText = %q", got)
	}
	if markup.URL() != "[b]x[/b]" {
		t.Errorf("URL() changed to %q after SetText", markup.URL())
	}

	if err := markup.SetURL("https://new.example"); err != nil {
		t.Fatalf("SetURL: %v", err)
	}
	if markup.URL() != "https://new.example" {
		t.Errorf("URL() = %q", markup.URL())
	}

	// WatchText updates the static content directly.
	markup.WatchText("Direct")
	if markup.Content() != "Direct" {
		t.Errorf("Content() after WatchText = %#v", markup.Content())
	}
	if got := markup.Visual().(*Content).Plain(); got != "Direct" {
		t.Errorf("visual plain after WatchText = %q", got)
	}
	if markup.Text() != "[i]y[/i]" {
		t.Errorf("Text() changed by WatchText: %q", markup.Text())
	}

	// The enter -> open_link binding is merged from the registered class.
	foundEnter := false
	pairs := link.Bindings().Iter()
	for _, pair := range pairs {
		if pair.Key == "enter" {
			foundEnter = true
			if pair.Binding.Action != "open_link" {
				t.Errorf("enter action = %q, want open_link", pair.Binding.Action)
			}
			if pair.Binding.Description != "Open link" {
				t.Errorf("enter description = %q, want Open link", pair.Binding.Description)
			}
			if !pair.Binding.Show {
				t.Error("enter binding Show = false, want true")
			}
		}
	}
	if !foundEnter {
		t.Errorf("Bindings keys = %v, want enter", link.Bindings().Keys())
	}

	joined := ""
	for _, rule := range link.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Link {", "text-style: underline", "pointer: pointer"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Link default CSS missing %q:\n%s", want, joined)
		}
	}
}

type wsLinkApp struct {
	App
	mu      sync.Mutex
	widgets []any
	urls    []string
	tabs    []bool
}

func (a *wsLinkApp) Compose() []any { return a.widgets }

func (a *wsLinkApp) OpenURL(url string, newTab bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.urls = append(a.urls, url)
	a.tabs = append(a.tabs, newTab)
}

func (a *wsLinkApp) opened() ([]string, []bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.urls...), append([]bool(nil), a.tabs...)
}

func TestLinkWidgetActionOpenLink(t *testing.T) {
	app := &wsLinkApp{}
	app.Init(app)
	link := NewLink("Example", WithLinkURL("https://one.example"), WithID("link"))
	empty := NewLink("", WithID("empty"))
	app.widgets = []any{link, empty}

	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		// Direct action call.
		link.ActionOpenLink()
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		// Pressing enter while the link is focused invokes the binding.
		_ = link.SetURL("https://two.example")
		app.SetFocus(link)
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		// Click handler.
		_ = link.SetURL("https://three.example")
		link.OnClick(&Click{})
		// An empty URL does nothing.
		_ = link.SetURL("")
		link.ActionOpenLink()
		empty.ActionOpenLink()
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}

	urls, tabs := app.opened()
	wantURLs := []string{"https://one.example", "https://two.example", "https://three.example"}
	if !reflect.DeepEqual(urls, wantURLs) {
		t.Errorf("opened URLs = %v, want %v", urls, wantURLs)
	}
	for index, tab := range tabs {
		if !tab {
			t.Errorf("opened[%d] newTab = false, want true", index)
		}
	}
}

// ---------------------------------------------------------------------------
// Digits
// ---------------------------------------------------------------------------

func TestDigitsWidget(t *testing.T) {
	digits := NewDigitsWidget("12:34", WithID("clock"), WithClasses("big"))
	if digits.DOMCSSTypeName() != "Digits" {
		t.Errorf("DOMCSSTypeName = %q, want Digits", digits.DOMCSSTypeName())
	}
	if digits.ID() != "clock" {
		t.Errorf("ID = %q, want clock", digits.ID())
	}
	if !digits.HasClass("big") {
		t.Errorf("classes = %v, want big", digits.Classes())
	}
	if digits.Value() != "12:34" {
		t.Errorf("Value() = %q, want 12:34", digits.Value())
	}

	text, ending, ok := digits.GetSelection(txselection.Selection{})
	if text != "12:34" || ending != "\n" || !ok {
		t.Errorf("GetSelection = (%q, %q, %v), want (12:34, \\n, true)", text, ending, ok)
	}

	if got := digits.GetContentWidth(txgeom.Size{}, txgeom.Size{}); got != DigitsGetWidth("12:34") {
		t.Errorf("GetContentWidth = %d, want %d", got, DigitsGetWidth("12:34"))
	}
	if got := digits.GetContentHeight(txgeom.Size{}, txgeom.Size{}, 80); got != 3 {
		t.Errorf("GetContentHeight = %d, want 3", got)
	}

	renderAlign := func() *richalign.Align {
		t.Helper()
		aligned, ok := digits.Render().(*richalign.Align)
		if !ok {
			t.Fatalf("Render() = %T, want *rich.Align", digits.Render())
		}
		return aligned
	}

	aligned := renderAlign()
	if aligned.Align != richgeometry.AlignLeft {
		t.Errorf("default align = %q, want left", aligned.Align)
	}
	if _, ok := aligned.Renderable.(*Digits); !ok {
		t.Errorf("aligned renderable = %T, want *Digits", aligned.Renderable)
	}

	if err := digits.Styles().SetTextAlign(txcsstypes.TextAlignCenter); err != nil {
		t.Fatalf("SetTextAlign(center): %v", err)
	}
	if got := renderAlign().Align; got != richgeometry.AlignCenter {
		t.Errorf("center align = %q, want center", got)
	}
	if err := digits.Styles().SetTextAlign(txcsstypes.TextAlignRight); err != nil {
		t.Fatalf("SetTextAlign(right): %v", err)
	}
	if got := renderAlign().Align; got != richgeometry.AlignRight {
		t.Errorf("right align = %q, want right", got)
	}
	if err := digits.Styles().SetTextAlign(txcsstypes.TextAlignJustify); err != nil {
		t.Fatalf("SetTextAlign(justify): %v", err)
	}
	if got := renderAlign().Align; got != richgeometry.AlignLeft {
		t.Errorf("justify align = %q, want left", got)
	}

	digits.Update("9")
	if digits.Value() != "9" {
		t.Errorf("Value() after Update = %q, want 9", digits.Value())
	}

	joined := ""
	for _, rule := range digits.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Digits {", "text-align: left", "box-sizing: border-box"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Digits default CSS missing %q:\n%s", want, joined)
		}
	}
}

// ---------------------------------------------------------------------------
// Sparkline
// ---------------------------------------------------------------------------

func TestSparklineWidget(t *testing.T) {
	sparkline := NewSparklineWidget([]float64{1, 2, 3}, WithID("spark"), WithClasses("c"))
	if sparkline.DOMCSSTypeName() != "Sparkline" {
		t.Errorf("DOMCSSTypeName = %q, want Sparkline", sparkline.DOMCSSTypeName())
	}
	if sparkline.ID() != "spark" {
		t.Errorf("ID = %q, want spark", sparkline.ID())
	}
	if !sparkline.HasClass("c") {
		t.Errorf("classes = %v, want c", sparkline.Classes())
	}
	if !reflect.DeepEqual(sparkline.Data(), []float64{1, 2, 3}) {
		t.Errorf("Data() = %v, want [1 2 3]", sparkline.Data())
	}
	if got := sparkline.SummaryFunction()([]float64{4, 9, 2}); got != 9 {
		t.Errorf("default SummaryFunction = %v, want 9", got)
	}
	if sparkline.MinColor() != nil || sparkline.MaxColor() != nil {
		t.Errorf("default min/max colors = %v/%v, want nil/nil", sparkline.MinColor(), sparkline.MaxColor())
	}
	if sparkline.DataReactive() == nil || sparkline.SummaryFunctionReactive() == nil {
		t.Error("reactives should be non-nil")
	}

	if err := sparkline.SetData([]float64{5, 6}); err != nil {
		t.Fatalf("SetData: %v", err)
	}
	if !reflect.DeepEqual(sparkline.Data(), []float64{5, 6}) {
		t.Errorf("Data() after SetData = %v", sparkline.Data())
	}

	first := NewSparklineWidget(nil, WithSparklineWidgetSummaryFunction(func(values []float64) float64 {
		if len(values) == 0 {
			return 0
		}
		return values[0]
	}))
	if got := first.SummaryFunction()([]float64{3, 1}); got != 3 {
		t.Errorf("custom SummaryFunction = %v, want 3", got)
	}
	if err := first.SetSummaryFunction(func(values []float64) float64 { return float64(len(values)) }); err != nil {
		t.Fatalf("SetSummaryFunction: %v", err)
	}
	if got := first.SummaryFunction()([]float64{1, 2, 3, 4}); got != 4 {
		t.Errorf("SummaryFunction after SetSummaryFunction = %v, want 4", got)
	}

	minColor := txcolor.NewColor(255, 0, 0)
	maxColor := txcolor.NewColor(0, 0, 255)
	colored := NewSparklineWidget(
		[]float64{1, 2},
		WithSparklineWidgetMinColor(minColor),
		WithSparklineWidgetMaxColor(maxColor),
	)
	if colored.MinColor() == nil || *colored.MinColor() != minColor {
		t.Errorf("MinColor() = %v, want %v", colored.MinColor(), minColor)
	}
	if colored.MaxColor() == nil || *colored.MaxColor() != maxColor {
		t.Errorf("MaxColor() = %v, want %v", colored.MaxColor(), maxColor)
	}
	if err := colored.SetMinColor("#00ff00"); err != nil {
		t.Fatalf("SetMinColor string: %v", err)
	}
	if colored.MinColor() == nil || colored.MinColor().G != 255 || colored.MinColor().R != 0 {
		t.Errorf("MinColor() after string = %v", colored.MinColor())
	}
	if err := colored.SetMinColor(nil); err != nil {
		t.Fatalf("SetMinColor(nil): %v", err)
	}
	if colored.MinColor() != nil {
		t.Errorf("MinColor() after nil = %v, want nil", colored.MinColor())
	}
	if err := colored.SetMinColor(123); err == nil {
		t.Error("SetMinColor(123) error = nil, want error")
	}
	explicit := txcolor.Color{R: 1, G: 2, B: 3, A: 1}
	if err := colored.SetMaxColor(explicit); err != nil {
		t.Fatalf("SetMaxColor(Color): %v", err)
	}
	if colored.MaxColor() == nil || *colored.MaxColor() != explicit {
		t.Errorf("MaxColor() = %v, want %v", colored.MaxColor(), explicit)
	}
	if recovered := wsRecover(func() {
		_ = NewSparklineWidget(nil, WithSparklineWidgetMinColor(struct{}{}))
	}); recovered == nil {
		t.Error("expected panic for invalid min color")
	}

	// Rendering unmounted builds the Sparkline renderable from the data.
	render := sparkline.Render()
	rendered, ok := render.(*Sparkline[float64])
	if !ok {
		t.Fatalf("Render() = %T, want *Sparkline[float64]", render)
	}
	if !reflect.DeepEqual(rendered.Data, []float64{5, 6}) {
		t.Errorf("rendered data = %v, want [5 6]", rendered.Data)
	}
	if rendered.SummaryFunction == nil {
		t.Error("rendered SummaryFunction = nil")
	}

	// Explicit colors are combined with the widget's base background.
	_, base := colored.BackgroundColors()
	renderedColored := colored.Render().(*Sparkline[float64])
	wantMax := base.Add(explicit)
	if renderedColored.MaxColor.Color == nil {
		t.Fatal("rendered MaxColor.Color = nil")
	}
	if *renderedColored.MaxColor.Color != *richColorFromTextual(wantMax) {
		t.Errorf("rendered MaxColor = %v, want %v", renderedColored.MaxColor.Color, richColorFromTextual(wantMax))
	}

	joined := ""
	for _, rule := range sparkline.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Sparkline {", "height: 1", "sparkline--max-color", "sparkline--min-color"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Sparkline default CSS missing %q:\n%s", want, joined)
		}
	}
}

func TestSparklineWidgetMountedRender(t *testing.T) {
	sparkline := NewSparklineWidget([]float64{1, 5, 3, 9, 2}, WithID("spark"))
	app := wsAppWithCompose(func() []any { return []any{sparkline} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		rendered, ok := sparkline.Render().(*Sparkline[float64])
		if !ok {
			return fmt.Errorf("Render() = %T, want *Sparkline[float64]", sparkline.Render())
		}
		if rendered.Width == nil || *rendered.Width != sparkline.Size().Width {
			return fmt.Errorf("renderable width = %v, want %d", rendered.Width, sparkline.Size().Width)
		}
		if rendered.Width != nil && *rendered.Width <= 0 {
			return fmt.Errorf("renderable width = %d, want > 0", *rendered.Width)
		}
		if rendered.Height == nil || *rendered.Height != sparkline.Size().Height {
			return fmt.Errorf("renderable height = %v, want %d", rendered.Height, sparkline.Size().Height)
		}
		if rendered.MinColor.Color == nil || rendered.MaxColor.Color == nil {
			return errors.New("component class colors were not resolved")
		}
		output := app.ExportText()
		if !strings.ContainsAny(output, "▁▂▃▄▅▆▇█") {
			return fmt.Errorf("sparkline output has no bars: %q", output)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// LoadingIndicator
// ---------------------------------------------------------------------------

// wsTestMessage is a plain non-input message used to exercise OnEvent's
// fallback path.
type wsTestMessage struct {
	Message
}

func TestLoadingIndicatorUnit(t *testing.T) {
	indicator := NewLoadingIndicator(WithID("loading"), WithClasses("x"))
	if indicator.ID() != "loading" {
		t.Errorf("ID = %q, want loading", indicator.ID())
	}
	if indicator.StartTime() != 0 {
		t.Errorf("initial StartTime = %v, want 0", indicator.StartTime())
	}
	indicator.SetStartTime(12.5)
	if indicator.StartTime() != 12.5 {
		t.Errorf("StartTime = %v, want 12.5", indicator.StartTime())
	}

	// With the default animation level the indicator renders five dots.
	indicator.SetStartTime(GetTime())
	render := indicator.Render()
	text, ok := render.(*richcore.Text)
	if !ok {
		t.Fatalf("Render() = %T, want *rich.Text", render)
	}
	if got := text.Plain(); got != "● ● ● ● ●" {
		t.Errorf("Render() plain = %q, want %q", got, "● ● ● ● ●")
	}

	// Input events are stopped and have their default prevented.
	key := NewKey("a", nil)
	if err := indicator.OnEvent(key); err != nil {
		t.Fatalf("OnEvent(key): %v", err)
	}
	if !key.MessageBase().Stopped() {
		t.Error("input event was not stopped")
	}
	if !key.MessageBase().PreventedDefault() {
		t.Error("input event default was not prevented")
	}

	// Non-input messages pass through to the default handler.
	plain := &wsTestMessage{}
	if err := indicator.OnEvent(plain); err != nil {
		t.Fatalf("OnEvent(plain): %v", err)
	}
	if plain.MessageBase().Stopped() {
		t.Error("non-input message should not be stopped")
	}

	joined := ""
	for _, rule := range indicator.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"LoadingIndicator {", "content-align: center middle", "layer: _loading"} {
		if !strings.Contains(joined, want) {
			t.Errorf("LoadingIndicator default CSS missing %q:\n%s", want, joined)
		}
	}
}

func TestLoadingIndicatorMounted(t *testing.T) {
	t.Run("animation none", func(t *testing.T) {
		indicator := NewLoadingIndicator(WithID("loading"))
		app := wsAppWithCompose(
			func() []any { return []any{indicator} },
			WithAppAnimationLevel(txcontracts.AnimationLevelNone),
		)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.WaitForIdle(); err != nil {
				return err
			}
			if indicator.StartTime() <= 0 {
				return fmt.Errorf("StartTime = %v, want > 0", indicator.StartTime())
			}
			auto := indicator.AutoRefresh()
			if auto == nil || *auto != 1.0/16.0 {
				return fmt.Errorf("AutoRefresh = %v, want 1/16", auto)
			}
			render := indicator.Render()
			text, ok := render.(*richcore.Text)
			if !ok {
				return fmt.Errorf("Render() = %T, want *rich.Text", render)
			}
			if text.Plain() != "Loading..." {
				return fmt.Errorf("Render plain = %q, want Loading...", text.Plain())
			}
			return nil
		})
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})

	t.Run("animated", func(t *testing.T) {
		indicator := NewLoadingIndicator(WithID("loading"))
		app := wsAppWithCompose(
			func() []any { return []any{indicator} },
			WithAppAnimationLevel(txcontracts.AnimationLevelFull),
		)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.WaitForIdle(); err != nil {
				return err
			}
			render := indicator.Render()
			text, ok := render.(*richcore.Text)
			if !ok {
				return fmt.Errorf("Render() = %T, want *rich.Text", render)
			}
			if text.Plain() != "● ● ● ● ●" {
				return fmt.Errorf("Render plain = %q", text.Plain())
			}
			if output := app.ExportText(); !strings.Contains(output, "●") {
				return fmt.Errorf("ExportText missing indicator: %q", output)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})
}

// ---------------------------------------------------------------------------
// Placeholder
// ---------------------------------------------------------------------------

func TestPlaceholderWidgetConstruction(t *testing.T) {
	placeholder := NewPlaceholder("My Label", WithID("ph1"))
	if placeholder.ID() != "ph1" {
		t.Errorf("ID = %q, want ph1", placeholder.ID())
	}
	if placeholder.Variant() != PlaceholderVariantDefault {
		t.Errorf("Variant() = %q, want default", placeholder.Variant())
	}
	if got := placeholder.Render(); got != "My Label" {
		t.Errorf("Render() = %#v, want My Label", got)
	}
	if placeholder.ColorOffset() != 0 {
		t.Errorf("ColorOffset() = %d, want 0", placeholder.ColorOffset())
	}
	if placeholder.VariantReactive() == nil {
		t.Error("VariantReactive() = nil")
	}
	// Initialising the reactive runs its watcher with the default value, so the
	// "-default" class is added (Python does the same via _initialize_reactive).
	if !placeholder.HasClass("-default") {
		t.Error("initial placeholder should have a -default class")
	}

	if got := NewPlaceholder("", WithID("ph2")).Render(); got != "#ph2" {
		t.Errorf("labelless placeholder Render() = %#v, want #ph2", got)
	}
	if got := NewPlaceholder("").Render(); got != "Placeholder" {
		t.Errorf("unlabelled placeholder Render() = %#v, want Placeholder", got)
	}

	if len(PlaceholderBackgroundColors) != 12 {
		t.Errorf("len(PlaceholderBackgroundColors) = %d, want 12", len(PlaceholderBackgroundColors))
	}
	if !strings.HasPrefix(PlaceholderLoremIpsum, "Lorem ipsum") {
		t.Errorf("PlaceholderLoremIpsum = %q", PlaceholderLoremIpsum)
	}

	joined := ""
	for _, rule := range placeholder.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Placeholder {", "content-align: center middle", "opacity: 0.7", "Placeholder.-text"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Placeholder default CSS missing %q:\n%s", want, joined)
		}
	}
}

func TestPlaceholderWidgetVariantsAndCycle(t *testing.T) {
	placeholder := NewPlaceholder("P", WithID("ph"), WithPlaceholderVariant("size"))
	if placeholder.Variant() != PlaceholderVariantSize {
		t.Fatalf("Variant() = %q, want size", placeholder.Variant())
	}
	if !placeholder.HasClass("-size") {
		t.Error("placeholder should have the -size class")
	}
	if placeholder.HasClass("-default") {
		t.Error("placeholder should not keep the -default class")
	}
	if got := placeholder.Render(); got != "" {
		t.Errorf("initial size Render() = %#v, want empty", got)
	}

	placeholder.OnResize(&Resize{Size: txgeom.Size{Width: 12, Height: 7}})
	if got := placeholder.Render(); got != "[b]12 x 7[/b]" {
		t.Errorf("size Render() = %#v, want [b]12 x 7[/b]", got)
	}
	placeholder.OnResize(nil)
	if got := placeholder.Render(); got != "[b]12 x 7[/b]" {
		t.Errorf("size Render() after nil resize = %#v", got)
	}

	// Starting at size, the cycle goes size -> text -> default -> size.
	placeholder.CycleVariant()
	if placeholder.Variant() != PlaceholderVariantText {
		t.Errorf("Variant() after cycle = %q, want text", placeholder.Variant())
	}
	if !placeholder.HasClass("-text") || placeholder.HasClass("-size") {
		t.Errorf("classes after cycling to text = %v", placeholder.Classes())
	}
	lorem := placeholder.Render().(string)
	if got := strings.Count(lorem, PlaceholderLoremIpsum); got != 5 {
		t.Errorf("lorem count = %d, want 5", got)
	}
	if got := strings.Count(lorem, "\n\n"); got != 4 {
		t.Errorf("lorem separators = %d, want 4", got)
	}

	placeholder.CycleVariant()
	if placeholder.Variant() != PlaceholderVariantDefault {
		t.Errorf("Variant() after second cycle = %q, want default", placeholder.Variant())
	}
	if !placeholder.HasClass("-default") || placeholder.HasClass("-text") {
		t.Errorf("classes after cycling to default = %v", placeholder.Classes())
	}
	if got := placeholder.Render(); got != "P" {
		t.Errorf("default Render() = %#v, want P", got)
	}

	placeholder.CycleVariant()
	if placeholder.Variant() != PlaceholderVariantSize {
		t.Errorf("Variant() after third cycle = %q, want size", placeholder.Variant())
	}

	// Raw string and PlaceholderVariant options select the initial variant.
	if got := NewPlaceholder("Q", "text").Variant(); got != PlaceholderVariantText {
		t.Errorf("raw string variant = %q, want text", got)
	}
	if got := NewPlaceholder("R", PlaceholderVariantDefault).Variant(); got != PlaceholderVariantDefault {
		t.Errorf("raw PlaceholderVariant = %q, want default", got)
	}

	// Text variant starts cycling at default.
	text := NewPlaceholder("T", WithPlaceholderVariant(PlaceholderVariantText))
	text.CycleVariant()
	if text.Variant() != PlaceholderVariantDefault {
		t.Errorf("text variant cycle = %q, want default", text.Variant())
	}

	// Clicking cycles the variant.
	before := text.Variant()
	text.OnClick(&Click{})
	if text.Variant() == before {
		t.Error("OnClick did not cycle the variant")
	}
}

func TestPlaceholderWidgetInvalidVariant(t *testing.T) {
	const wantMessage = "Valid placeholder variants are 'default', 'size', or 'text'"
	if got := placeholderInvalidVariantMessage(); got != wantMessage {
		t.Errorf("invalid variant message = %q, want %q", got, wantMessage)
	}

	recovered := wsRecover(func() {
		NewPlaceholder("bad", WithPlaceholderVariant("this is clearly not a valid variant!"))
	})
	err, ok := recovered.(*InvalidPlaceholderVariant)
	if !ok {
		t.Fatalf("constructor panic = %T, want *InvalidPlaceholderVariant", recovered)
	}
	if err.Error() != wantMessage {
		t.Errorf("constructor panic message = %q, want %q", err.Error(), wantMessage)
	}

	placeholder := NewPlaceholder("ok")
	if err := placeholder.SetVariant(PlaceholderVariant("this is clearly not a valid variant!")); err == nil {
		t.Error("SetVariant(invalid) error = nil, want error")
	} else {
		var invalid *InvalidPlaceholderVariant
		if !errors.As(err, &invalid) {
			t.Errorf("SetVariant error = %T, want *InvalidPlaceholderVariant", err)
		}
		if err.Error() != wantMessage {
			t.Errorf("SetVariant error message = %q", err.Error())
		}
	}
	if placeholder.Variant() != PlaceholderVariantDefault {
		t.Errorf("Variant() changed to %q", placeholder.Variant())
	}

	// ValidateVariant panics with the same error.
	recovered = wsRecover(func() { placeholder.ValidateVariant("nope") })
	if _, ok := recovered.(*InvalidPlaceholderVariant); !ok {
		t.Errorf("ValidateVariant panic = %T, want *InvalidPlaceholderVariant", recovered)
	}
	if got := placeholder.ValidateVariant(PlaceholderVariantText); got != PlaceholderVariantText {
		t.Errorf("ValidateVariant(text) = %q", got)
	}

	// Setting the reactive directly validates and fails without changing the
	// variant.
	var reactiveErr error
	recovered = wsRecover(func() {
		reactiveErr = placeholder.VariantReactive().Set(PlaceholderVariant("nope"))
	})
	if recovered == nil && reactiveErr == nil {
		t.Error("expected invalid reactive assignment to fail")
	}
	if placeholder.Variant() != PlaceholderVariantDefault {
		t.Errorf("Variant() after failed reactive set = %q, want default", placeholder.Variant())
	}
}

func TestPlaceholderWidgetComposeColorsAndResize(t *testing.T) {
	placeholder := NewPlaceholder("P")
	if got := placeholder.ColorOffset(); got != 0 {
		t.Fatalf("ColorOffset() = %d, want 0", got)
	}
	placeholder.OnCompose(&Compose{})
	background := placeholder.Styles().Background()
	if background.R != 0x88 || background.G != 0x11 || background.B != 0x77 {
		t.Errorf("background = %+v, want #881177", background)
	}
	if background.A != 0.5 {
		t.Errorf("background alpha = %v, want 0.5", background.A)
	}

	// Consecutive placeholders created while an app is composing get
	// consecutive color offsets, and OnCompose applies the matching color.
	var first, second *Placeholder
	app := wsAppWithCompose(func() []any {
		first = NewPlaceholder("one", WithID("p1"))
		second = NewPlaceholder("two", WithID("p2"))
		return []any{first, second}
	})
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if first.ColorOffset() != 0 {
		t.Errorf("first ColorOffset = %d, want 0", first.ColorOffset())
	}
	if second.ColorOffset() != 1 {
		t.Errorf("second ColorOffset = %d, want 1", second.ColorOffset())
	}
	firstBackground := first.Styles().Background()
	if firstBackground.R != 0x88 || firstBackground.G != 0x11 || firstBackground.B != 0x77 {
		t.Errorf("first background = %+v, want #881177", firstBackground)
	}
	secondBackground := second.Styles().Background()
	if secondBackground.R != 0xaa || secondBackground.G != 0x33 || secondBackground.B != 0x55 {
		t.Errorf("second background = %+v, want #aa3355", secondBackground)
	}
	if secondBackground.A != 0.5 {
		t.Errorf("second background alpha = %v, want 0.5", secondBackground.A)
	}

	// OnResize updates the size renderable and refreshes only when it is shown.
	resized := NewPlaceholder("R", WithPlaceholderVariant(PlaceholderVariantDefault))
	resized.OnResize(&Resize{Size: txgeom.Size{Width: 30, Height: 10}})
	if resized.Variant() != PlaceholderVariantDefault {
		t.Fatalf("Variant() changed to %q", resized.Variant())
	}
	if err := resized.SetVariant(PlaceholderVariantSize); err != nil {
		t.Fatalf("SetVariant(size): %v", err)
	}
	if got := resized.Render(); got != "[b]30 x 10[/b]" {
		t.Errorf("Render() after resize = %#v, want [b]30 x 10[/b]", got)
	}
}

// ---------------------------------------------------------------------------
// Tooltip
// ---------------------------------------------------------------------------

func TestTooltipWidget(t *testing.T) {
	tooltip := NewTooltip(WithID("textual-tooltip"))
	if tooltip.ID() != "textual-tooltip" {
		t.Errorf("ID = %q, want textual-tooltip", tooltip.ID())
	}
	if tooltip.DOMCSSTypeName() != "Tooltip" {
		t.Errorf("DOMCSSTypeName = %q, want Tooltip", tooltip.DOMCSSTypeName())
	}
	if !tooltip.HasClass("-textual-system") {
		t.Errorf("classes = %v, want -textual-system", tooltip.Classes())
	}
	if tooltip.Content() != "" {
		t.Errorf("default Content() = %#v, want empty", tooltip.Content())
	}

	joined := ""
	for _, rule := range tooltip.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Tooltip {", "layer: _tooltips", "offset-x: -50%", "display: none"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Tooltip default CSS missing %q:\n%s", want, joined)
		}
	}

	if screenTooltipFactory == nil {
		t.Fatal("screenTooltipFactory = nil")
	}
	made := screenTooltipFactory()
	built, ok := wsOuter(made).(*Tooltip)
	if !ok {
		t.Fatalf("screenTooltipFactory() = %T, want *Tooltip", made)
	}
	if built.ID() != "textual-tooltip" {
		t.Errorf("factory tooltip ID = %q, want textual-tooltip", built.ID())
	}
	if !built.HasClass("-textual-system") {
		t.Errorf("factory tooltip classes = %v, want -textual-system", built.Classes())
	}

	withContent := NewTooltip("Hello [b]tip[/b]", WithID("tt"))
	if withContent.Content() != "Hello [b]tip[/b]" {
		t.Errorf("Content() = %#v", withContent.Content())
	}
	if got := withContent.Visual().(*Content).Plain(); got != "Hello tip" {
		t.Errorf("visual plain = %q, want Hello tip", got)
	}
	if err := withContent.Update("Updated"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := withContent.Visual().(*Content).Plain(); got != "Updated" {
		t.Errorf("visual plain after Update = %q, want Updated", got)
	}
}

func TestTooltipMountedHover(t *testing.T) {
	target := NewStatic("hover me", WithID("target"))
	target.SetTooltip("This is a test tooltip")
	tooltipWidget := screenTooltipFactory()
	app := wsAppWithCompose(
		func() []any { return []any{tooltipWidget, target} },
		WithAppTooltipDelay(0.02),
	)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		found, err := domNodeOf(app.Screen()).QueryOne("#textual-tooltip")
		if err != nil {
			return fmt.Errorf("tooltip not found: %w", err)
		}
		tooltip, ok := wsOuter(found).(*Tooltip)
		if !ok {
			return fmt.Errorf("tooltip = %T, want *Tooltip", found)
		}
		if tooltip.Display() {
			return errors.New("tooltip should start hidden")
		}
		if err := pilot.Hover("#target"); err != nil {
			return err
		}
		if err := pilot.Pause(0.15); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return tooltip.Display() }) {
			return errors.New("tooltip was not displayed after hover")
		}
		if tooltip.Content() != "This is a test tooltip" {
			return fmt.Errorf("tooltip Content() = %#v", tooltip.Content())
		}
		return nil
	}, WithRunTestTooltips(true))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Toast helper functions
// ---------------------------------------------------------------------------

func TestToastNotificationHelpers(t *testing.T) {
	raisedAt := GetTime() - 4
	note := Notification{
		Message:  "m",
		Title:    "t",
		Severity: SeverityWarning,
		Markup:   true,
		Timeout:  9,
		RaisedAt: raisedAt,
		Identity: "id-1",
	}
	if got := toastNotificationIdentity(note); got != "id-1" {
		t.Errorf("identity = %q, want id-1", got)
	}
	if got := toastNotificationKey(note); got != "id-1" {
		t.Errorf("key = %q, want id-1", got)
	}
	if got := ToastRackToastID(note); got != "--textual-toast-id-1" {
		t.Errorf("ToastRackToastID = %q, want --textual-toast-id-1", got)
	}
	if got := note.ToastID(); got != "--textual-toast-id-1" {
		t.Errorf("Notification.ToastID = %q, want --textual-toast-id-1", got)
	}
	if got := note.TimeLeft(); got < 4.5 || got > 5.1 {
		t.Errorf("TimeLeft() = %v, want about 5", got)
	}
	if note.HasExpired() {
		t.Error("note should not have expired")
	}
	var rack ToastRack
	if got := rack.ToastID(note); got != "--textual-toast-id-1" {
		t.Errorf("ToastID = %q, want --textual-toast-id-1", got)
	}

	// Missing identity falls back to "none".
	anonymous := Notification{Message: "anon"}
	if got := toastNotificationIdentity(anonymous); got != "none" {
		t.Errorf("anonymous identity = %q, want none", got)
	}
	if got := ToastRackToastID(anonymous); got != "--textual-toast-none" {
		t.Errorf("anonymous toast ID = %q, want --textual-toast-none", got)
	}
	if got := anonymous.ToastID(); got != "--textual-toast-none" {
		t.Errorf("anonymous Notification.ToastID = %q, want --textual-toast-none", got)
	}

	// Notifications with the same identity are the same notification even if
	// their remaining time changed.
	noteLater := note
	noteLater.Timeout = 12
	if !toastNotificationSame(note, noteLater) {
		t.Error("notifications with the same identity should match")
	}
	if toastNotificationSame(note, Notification{Identity: "other"}) {
		t.Error("notifications with different identities should not match")
	}
	// Without identities, values are compared.
	if !toastNotificationSame(anonymous, Notification{Message: "anon"}) {
		t.Error("equal notifications without identities should match")
	}
	if toastNotificationSame(anonymous, Notification{Message: "different"}) {
		t.Error("different notifications without identities should not match")
	}
	if !toastNotificationSame(Notification{}, Notification{}) {
		t.Error("zero notifications should match")
	}

	if !toastNotificationIn(note, []Notification{noteLater}) {
		t.Error("toastNotificationIn should find a notification by identity")
	}
	if toastNotificationIn(note, []Notification{anonymous}) {
		t.Error("toastNotificationIn should not find an unrelated notification")
	}
	if toastNotificationIn(note, nil) {
		t.Error("toastNotificationIn should not find anything in an empty list")
	}
}

// ---------------------------------------------------------------------------
// Toast, ToastHolder and ToastRack
// ---------------------------------------------------------------------------

func TestToastWidgetUnit(t *testing.T) {
	raisedAt := GetTime()
	note := Notification{
		Message:  "Message text",
		Title:    "My Title",
		Severity: SeverityWarning,
		Timeout:  8,
		Markup:   false,
		RaisedAt: raisedAt,
		Identity: "toast-note",
	}
	toast := NewToast(note, WithToastID("toast"))
	if got := toast.Notification(); got != note {
		t.Errorf("Notification() = %#v, want note", got)
	}
	if got := toast.Timeout(); got <= 7.5 || got > 8.01 {
		t.Errorf("Timeout() = %v, want about 8", got)
	}
	if !toast.HasClass("-warning") {
		t.Errorf("classes = %v, want -warning", toast.Classes())
	}
	if toast.HasClass("-textual-system") {
		t.Errorf("constructor classes should replace DEFAULT_CLASSES, got %v", toast.Classes())
	}
	if toast.ID() != "toast" {
		t.Errorf("ID = %q, want toast", toast.ID())
	}
	if toast.DOMCSSTypeName() != "Toast" {
		t.Errorf("DOMCSSTypeName = %q, want Toast", toast.DOMCSSTypeName())
	}

	content, ok := toast.Render().(*Content)
	if !ok {
		t.Fatalf("Render() = %T, want *Content", toast.Render())
	}
	if got := content.Plain(); got != "My Title\nMessage text" {
		t.Errorf("Render plain = %q, want %q", got, "My Title\nMessage text")
	}

	withoutTitle := NewToast(Notification{
		Message:  "Only",
		Severity: SeverityInformation,
		Timeout:  3,
		RaisedAt: raisedAt,
	})
	if got := withoutTitle.Timeout(); got <= 2.5 || got > 3.01 {
		t.Errorf("Timeout() = %v, want about 3", got)
	}
	if !withoutTitle.HasClass("-information") {
		t.Errorf("classes = %v, want -information", withoutTitle.Classes())
	}
	noTitleContent := withoutTitle.Render().(*Content)
	if got := noTitleContent.Plain(); got != "Only" {
		t.Errorf("no-title render plain = %q, want Only", got)
	}

	markupToast := NewToast(Notification{
		Message:  "[b]Bold[/b] and [i]italic[/i]",
		Severity: SeverityError,
		Timeout:  -1,
		Markup:   true,
		RaisedAt: raisedAt,
	})
	if !markupToast.HasClass("-error") {
		t.Errorf("classes = %v, want -error", markupToast.Classes())
	}
	if got := markupToast.Render().(*Content).Plain(); got != "Bold and italic" {
		t.Errorf("markup render plain = %q, want Bold and italic", got)
	}
	plainToast := NewToast(Notification{
		Message:  "[b]Bold[/b]",
		Severity: SeverityError,
		Timeout:  -1,
		RaisedAt: raisedAt,
	})
	if got := plainToast.Render().(*Content).Plain(); got != "[b]Bold[/b]" {
		t.Errorf("plain render plain = %q, want literal markup", got)
	}

	// Explicit timeout overrides the notification's remaining time.
	override := NewToast(note, WithToastTimeout(2.5))
	if got := override.Timeout(); got != 2.5 {
		t.Errorf("override Timeout() = %v, want 2.5", got)
	}

	// If the notification's timeout is overridden by its remaining time when
	// it was raised in the past.
	old := Notification{Message: "old", Timeout: 10, RaisedAt: GetTime() - 7}
	timed := NewToast(old)
	if got := timed.Timeout(); got <= 2.5 || got > 3.1 {
		t.Errorf("timed Timeout() = %v, want about 3", got)
	}

	// Defaults from NewNotification: information severity, timeout 5.
	bare := NewToast(NewNotification(""))
	if got := bare.Timeout(); got <= 4.5 || got > 5.1 {
		t.Errorf("bare Timeout() = %v, want about 5", got)
	}
	if !bare.HasClass("-information") {
		t.Errorf("bare classes = %v, want -information", bare.Classes())
	}
	if got := bare.Render().(*Content).Plain(); got != "" {
		t.Errorf("bare render plain = %q, want empty", got)
	}

	// Extra classes are appended to the severity class.
	classes := NewToast(note, WithToastClasses("extra"), WithToastWidgetOptions(WithClasses("more")))
	if !classes.HasClass("-warning") || !classes.HasClass("extra") || !classes.HasClass("more") {
		t.Errorf("classes = %v, want -warning, extra and more", classes.Classes())
	}

	// Empty severity falls back to -information.
	noSeverity := NewToast(Notification{Message: "no severity", RaisedAt: raisedAt})
	if !noSeverity.HasClass("-information") {
		t.Errorf("no-severity classes = %v, want -information", noSeverity.Classes())
	}

	// Invalid markup panics (Python raises MarkupError).
	badMarkup := NewToast(Notification{Message: "[/]", Markup: true, RaisedAt: raisedAt})
	if recovered := wsRecover(func() { badMarkup.Render() }); recovered == nil {
		t.Error("invalid markup did not panic")
	}

	joined := ""
	for _, rule := range toast.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Toast {", "toast--title", "Toast.-information", "Toast.-warning", "Toast.-error"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Toast default CSS missing %q:\n%s", want, joined)
		}
	}

	holder := NewToastHolder(WithChildren(toast), WithID("holder"))
	if holder.ID() != "holder" {
		t.Errorf("ToastHolder ID = %q, want holder", holder.ID())
	}
	// Init is idempotent for subclass embedding.
	subHolder := &ToastHolder{}
	subHolder.Init(nil, WithID("sub-holder"))
	if subHolder.ID() != "sub-holder" {
		t.Errorf("ToastHolder.Init ID = %q", subHolder.ID())
	}
	subRack := &ToastRack{}
	subRack.Init(nil, WithID("sub-rack"))
	if subRack.ID() != "sub-rack" {
		t.Errorf("ToastRack.Init ID = %q", subRack.ID())
	}
	subToast := &Toast{}
	subToast.Init(nil, WithID("sub-toast"))
	if subToast.ID() != "sub-toast" {
		t.Errorf("Toast.Init ID = %q", subToast.ID())
	}
	var nilToast *Toast
	if got := nilToast.Notification(); got != (Notification{}) {
		t.Errorf("nil Toast.Notification() = %#v", got)
	}
	if got := nilToast.Timeout(); got != 0 {
		t.Errorf("nil Toast.Timeout() = %v", got)
	}
}

func TestToastRackAppNotifications(t *testing.T) {
	rackWidget, ok := screenToastRackFactory().(*ToastRack)
	if !ok {
		t.Fatalf("screenToastRackFactory() = %T, want *ToastRack", screenToastRackFactory())
	}
	if rackWidget.ID() != "textual-toastrack" {
		t.Errorf("factory rack ID = %q, want textual-toastrack", rackWidget.ID())
	}
	app := wsAppWithCompose(func() []any { return []any{rackWidget, NewStatic("body", WithID("body"))} })
	err := app.RunTest(func(pilot *Pilot) error {
		rack, err := wsFindToastRack(app.Screen())
		if err != nil {
			return err
		}
		if rack.ID() != "textual-toastrack" {
			return fmt.Errorf("rack ID = %q, want textual-toastrack", rack.ID())
		}
		if rack.DOMCSSTypeName() != "ToastRack" {
			return fmt.Errorf("rack DOMCSSTypeName = %q", rack.DOMCSSTypeName())
		}
		if rack.Display() {
			return errors.New("rack should start hidden")
		}

		first := NewNotification(
			"Hello",
			WithNotificationTitle("Title"),
			WithNotificationSeverity(SeverityWarning),
			WithNotificationTimeout(30),
			WithNotificationIdentity("first"),
		)
		second := NewNotification(
			"Second",
			WithNotificationSeverity(SeverityError),
			WithNotificationTimeout(30),
			WithNotificationIdentity("second"),
		)
		show := func(notifications []Notification) {
			app.CallLater(func() { rack.Show(notifications) })
		}

		// Showing a notification creates a toast in a holder with the internal
		// ID.
		show([]Notification{first})
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 1 }) {
			return fmt.Errorf("toasts after Show = %d, want 1", len(wsToastWidgets(rack)))
		}
		if !rack.Display() {
			return errors.New("rack should be displayed when notifications exist")
		}
		toast := wsToastWidgets(rack)[0]
		if toast.Notification() != first {
			return fmt.Errorf("toast notification = %#v, want first", toast.Notification())
		}
		if !toast.HasClass("-warning") {
			return fmt.Errorf("toast classes = %v, want -warning", toast.Classes())
		}
		if got := toast.Render().(*Content).Plain(); got != "Title\nHello" {
			return fmt.Errorf("toast render plain = %q, want Title\\nHello", got)
		}
		if toast.Timeout() <= 0 || toast.Timeout() > 30.01 {
			return fmt.Errorf("toast timeout = %v, want in (0, 30]", toast.Timeout())
		}
		holder, ok := wsOuter(toast.Parent()).(*ToastHolder)
		if !ok {
			return fmt.Errorf("toast parent = %T, want *ToastHolder", toast.Parent())
		}
		if !holder.HasCSSTypeName("ToastHolder") {
			return errors.New("parent does not have CSS type name ToastHolder")
		}
		wantID := ToastRackToastID(toast.Notification())
		if holder.ID() != wantID {
			return fmt.Errorf("holder ID = %q, want %q", holder.ID(), wantID)
		}
		if !strings.HasPrefix(holder.ID(), "--textual-toast-") {
			return fmt.Errorf("holder ID = %q, want --textual-toast- prefix", holder.ID())
		}

		// Showing the same notification again does not duplicate its toast.
		show([]Notification{first})
		if err := pilot.Pause(); err != nil {
			return err
		}
		if toasts := wsToastWidgets(rack); len(toasts) != 1 {
			return fmt.Errorf("toasts after duplicate Show = %d, want 1", len(toasts))
		}

		// A second notification adds a second toast.
		show([]Notification{first, second})
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 2 }) {
			return fmt.Errorf("toasts after second Show = %d, want 2", len(wsToastWidgets(rack)))
		}
		foundSecond := false
		for _, candidate := range wsToastWidgets(rack) {
			note := candidate.Notification()
			if note.Identity == "second" {
				foundSecond = true
				if !candidate.HasClass("-error") {
					return fmt.Errorf("second toast classes = %v, want -error", candidate.Classes())
				}
				if got := candidate.Render().(*Content).Plain(); got != "Second" {
					return fmt.Errorf("second toast render = %q, want Second", got)
				}
			}
		}
		if !foundSecond {
			return errors.New("second toast not found")
		}

		// Removing a notification removes the corresponding toast and keeps
		// the other.
		show([]Notification{second})
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 1 }) {
			return fmt.Errorf("toasts after removing first = %d, want 1", len(wsToastWidgets(rack)))
		}
		if remaining := wsToastWidgets(rack); len(remaining) == 1 {
			if note := remaining[0].Notification(); note.Identity != "second" {
				return fmt.Errorf("remaining toast = %#v, want second", note)
			}
		}

		// Showing an empty list hides the rack and removes all toasts.
		show(nil)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 0 }) {
			return fmt.Errorf("toasts after empty Show = %d, want 0", len(wsToastWidgets(rack)))
		}
		if rack.Display() {
			return errors.New("rack should be hidden when there are no notifications")
		}

		// Expired notifications are not turned into toasts.
		expired := Notification{
			Message:  "late",
			Severity: SeverityInformation,
			Timeout:  -1,
			RaisedAt: GetTime(),
			Identity: "expired",
		}
		show([]Notification{expired})
		if err := pilot.Pause(); err != nil {
			return err
		}
		if toasts := wsToastWidgets(rack); len(toasts) != 0 {
			return fmt.Errorf("expired notification created %d toast(s)", len(toasts))
		}
		if rack.Display() {
			return errors.New("rack should be hidden for expired notifications only")
		}

		// Update accepts Notification and *Notification values and ignores
		// unknown values.
		app.CallLater(func() {
			rack.Update([]any{first, &second, "ignored", (*Notification)(nil)})
		})
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 2 }) {
			return fmt.Errorf("toasts after Update = %d, want 2", len(wsToastWidgets(rack)))
		}
		return nil
	}, WithRunTestNotifications(true))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestToastRackExpireTimerAndClick(t *testing.T) {
	rackWidget := screenToastRackFactory()
	app := wsAppWithCompose(func() []any { return []any{rackWidget, NewStatic("body", WithID("body"))} })
	err := app.RunTest(func(pilot *Pilot) error {
		rack, err := wsFindToastRack(app.Screen())
		if err != nil {
			return err
		}

		// Short timeout: the toast expires by itself and removes itself.
		expiring := NewNotification("Expire me", WithNotificationTimeout(0.05), WithNotificationIdentity("expire"))
		app.CallLater(func() { rack.Show([]Notification{expiring}) })
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 1 }) {
			return errors.New("toast was not mounted")
		}
		if err := pilot.Pause(0.3); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 0 }) {
			return fmt.Errorf("toasts after timeout = %d, want 0", len(wsToastWidgets(rack)))
		}

		// Clicking a toast expires it too.
		clicking := NewNotification("Click me", WithNotificationSeverity(SeverityWarning), WithNotificationTimeout(30), WithNotificationIdentity("click"))
		app.CallLater(func() { rack.Show([]Notification{clicking}) })
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 1 }) {
			return errors.New("click toast was not mounted")
		}
		toast := wsToastWidgets(rack)[0]
		app.CallLater(func() { toast.OnClick(&Click{}) })
		if err := pilot.Pause(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return len(wsToastWidgets(rack)) == 0 }) {
			return fmt.Errorf("toasts after click = %d, want 0", len(wsToastWidgets(rack)))
		}
		return nil
	}, WithRunTestNotifications(true))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// ContentSwitcher
// ---------------------------------------------------------------------------

func wsNewSwitcher(initial *string) (*ContentSwitcher, []*Static) {
	first := NewStatic("one", WithID("w1"))
	second := NewStatic("two", WithID("w2"))
	third := NewStatic("three", WithID("w3"))
	options := []any{WithID("switcher"), first, second, third}
	if initial != nil {
		options = append(options, WithContentSwitcherInitial(*initial))
	}
	switcher := NewContentSwitcher(options...)
	return switcher, []*Static{first, second, third}
}

func wsCheckSwitcherDisplayed(children []*Static, want string) error {
	for _, child := range children {
		shouldShow := child.ID() == want
		if child.Display() != shouldShow {
			return fmt.Errorf("child %s Display() = %v, want %v", child.ID(), child.Display(), shouldShow)
		}
	}
	return nil
}

func TestContentSwitcherInitialNone(t *testing.T) {
	switcher, children := wsNewSwitcher(nil)
	if switcher.DOMCSSTypeName() != "ContentSwitcher" {
		t.Errorf("DOMCSSTypeName = %q, want ContentSwitcher", switcher.DOMCSSTypeName())
	}
	if switcher.Initial() != nil {
		t.Errorf("Initial() = %v, want nil", switcher.Initial())
	}
	app := wsAppWithCompose(func() []any { return []any{switcher} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := wsCheckSwitcherDisplayed(children, ""); err != nil {
			return err
		}
		if current := switcher.Current(); current != nil {
			return fmt.Errorf("Current() = %q, want nil", *current)
		}
		if visible := switcher.VisibleContent(); visible != nil {
			return fmt.Errorf("VisibleContent() = %v, want nil", visible)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}

	joined := ""
	for _, rule := range switcher.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	if !strings.Contains(joined, "ContentSwitcher {") || !strings.Contains(joined, "height: auto") {
		t.Errorf("ContentSwitcher default CSS = %q", joined)
	}
}

func TestContentSwitcherInitialSelected(t *testing.T) {
	switcher, children := wsNewSwitcher(wsStringPtr("w3"))
	if got := switcher.Initial(); got == nil || *got != "w3" {
		t.Fatalf("Initial() = %v, want w3", got)
	}
	if switcher.Current() != nil {
		t.Errorf("Current() before mount = %q, want nil", *switcher.Current())
	}
	app := wsAppWithCompose(func() []any { return []any{switcher} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := wsCheckSwitcherDisplayed(children, "w3"); err != nil {
			return err
		}
		current := switcher.Current()
		if current == nil || *current != "w3" {
			return fmt.Errorf("Current() = %v, want w3", current)
		}
		visible := switcher.VisibleContent()
		if !widgetSame(visible, children[2]) {
			return fmt.Errorf("VisibleContent() = %v, want w3", visible)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestContentSwitcherSwitchingAndErrors(t *testing.T) {
	switcher, children := wsNewSwitcher(nil)
	app := wsAppWithCompose(func() []any { return []any{switcher} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := switcher.SetCurrent(wsStringPtr("w2")); err != nil {
			return err
		}
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := wsCheckSwitcherDisplayed(children, "w2"); err != nil {
			return err
		}
		if current := switcher.Current(); current == nil || *current != "w2" {
			return fmt.Errorf("Current() = %v, want w2", current)
		}
		if !widgetSame(switcher.VisibleContent(), children[1]) {
			return fmt.Errorf("VisibleContent() = %v, want w2", switcher.VisibleContent())
		}

		// Switch again via the reactive.
		if err := switcher.SetCurrent(wsStringPtr("w3")); err != nil {
			return err
		}
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := wsCheckSwitcherDisplayed(children, "w3"); err != nil {
			return err
		}
		if !widgetSame(switcher.VisibleContent(), children[2]) {
			return fmt.Errorf("VisibleContent() = %v, want w3", switcher.VisibleContent())
		}

		// Unknown IDs are rejected and leave the current widget unchanged.
		if err := switcher.SetCurrent(wsStringPtr("missing")); err == nil {
			return errors.New("SetCurrent(missing) error = nil, want error")
		}
		if current := switcher.Current(); current == nil || *current != "w3" {
			return fmt.Errorf("Current() after failed SetCurrent = %v, want w3", current)
		}

		// Setting nil hides everything.
		if err := switcher.SetCurrent(nil); err != nil {
			return err
		}
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := wsCheckSwitcherDisplayed(children, ""); err != nil {
			return err
		}
		if switcher.Current() != nil {
			return fmt.Errorf("Current() = %q, want nil", *switcher.Current())
		}
		if switcher.VisibleContent() != nil {
			return fmt.Errorf("VisibleContent() = %v, want nil", switcher.VisibleContent())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestContentSwitcherReactiveUnknownPanics(t *testing.T) {
	switcher, _ := wsNewSwitcher(wsStringPtr("w1"))
	app := wsAppWithCompose(func() []any { return []any{switcher} })
	var panicValue any
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		bad := "does-not-exist"
		panicValue = wsRecover(func() {
			_ = switcher.CurrentReactive().Set(&bad)
		})
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if panicValue == nil {
		t.Error("setting current to an unknown ID via the reactive should panic")
	}
}

func TestContentSwitcherAddContent(t *testing.T) {
	switcher, children := wsNewSwitcher(wsStringPtr("w1"))
	app := wsAppWithCompose(func() []any { return []any{switcher} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}

		// A widget with no ID is rejected synchronously.
		noID := NewStatic("no id")
		if _, err := switcher.AddContent(noID); err == nil {
			return errors.New("AddContent(no ID) error = nil, want error")
		} else if !strings.Contains(err.Error(), "Widget must have an ID") {
			return fmt.Errorf("AddContent(no ID) error = %q", err.Error())
		}

		// Adding content hidden with an ID.
		hidden := NewStatic("four")
		await, err := switcher.AddContent(hidden, WithContentSwitcherAddID("w4"))
		if err != nil {
			return err
		}
		if await == nil {
			return errors.New("AddContent returned nil awaitable")
		}
		if awaitErr := await.Await(); awaitErr != nil {
			return awaitErr
		}
		if waitErr := pilot.WaitForIdle(); waitErr != nil {
			return waitErr
		}
		if hidden.ID() != "w4" {
			return fmt.Errorf("added widget ID = %q, want w4", hidden.ID())
		}
		if hidden.Parent() == nil {
			return errors.New("added widget was not mounted")
		}
		if hidden.Display() {
			return errors.New("added widget should be hidden by default")
		}
		if current := switcher.Current(); current == nil || *current != "w1" {
			return fmt.Errorf("Current() = %v, want w1", current)
		}

		// Adding content and making it current shows it.
		shown := NewStatic("five")
		await, err = switcher.AddContent(shown, WithContentSwitcherAddID("w5"), WithContentSwitcherAddSetCurrent(true))
		if err != nil {
			return err
		}
		if await == nil {
			return errors.New("AddContent returned nil awaitable")
		}
		if awaitErr := await.Await(); awaitErr != nil {
			return awaitErr
		}
		if waitErr := pilot.WaitForIdle(); waitErr != nil {
			return waitErr
		}
		if shown.ID() != "w5" {
			return fmt.Errorf("added widget ID = %q, want w5", shown.ID())
		}
		if current := switcher.Current(); current == nil || *current != "w5" {
			return fmt.Errorf("Current() = %v, want w5", current)
		}
		if !shown.Display() {
			return errors.New("added current widget should be displayed")
		}
		for _, child := range children {
			if child.Display() {
				return fmt.Errorf("original child %s should be hidden", child.ID())
			}
		}
		if !widgetSame(switcher.VisibleContent(), shown) {
			return fmt.Errorf("VisibleContent() = %v, want added widget", switcher.VisibleContent())
		}

		// A widget that already has an ID needs no id option.
		existing := NewStatic("six", WithID("w6"))
		await, err = switcher.AddContent(existing)
		if err != nil {
			return err
		}
		if await == nil {
			return errors.New("AddContent returned nil awaitable")
		}
		if awaitErr := await.Await(); awaitErr != nil {
			return awaitErr
		}
		if existing.Display() {
			return errors.New("added widget with existing ID should be hidden")
		}
		if current := switcher.Current(); current == nil || *current != "w5" {
			return fmt.Errorf("Current() = %v, want w5", current)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// KeyPanel and BindingsTable
// ---------------------------------------------------------------------------

func TestBindingsTableRendering(t *testing.T) {
	keyWidget := &wsKeyWidget{}
	keyWidget.Init(keyWidget, WithID("key-widget"), WithCanFocus(true))
	table := NewBindingsTable(WithID("bt"))
	app := wsAppWithCompose(
		func() []any { return []any{keyWidget, table} },
		WithAppBindings(
			txbinding.NewBinding("q", "quit", txbinding.WithBindingDescription("Quit application"), txbinding.WithBindingTooltip("Exit now")),
		),
		WithAppBindingGroupTitle("App Group"),
	)
	err := app.RunTest(func(pilot *Pilot) error {
		app.SetFocus(keyWidget)
		if err := pilot.Pause(); err != nil {
			return err
		}
		rendered := table.RenderBindingsTable()
		if rendered == nil {
			return errors.New("RenderBindingsTable() = nil")
		}
		if table.Render() != rendered {
			// Render() builds a fresh table each call; just check it is a table.
			if _, ok := table.Render().(*richtable.Table); !ok {
				return fmt.Errorf("Render() = %T, want *rich.Table", table.Render())
			}
		}
		if len(rendered.Columns) != 2 {
			return fmt.Errorf("columns = %d, want 2", len(rendered.Columns))
		}
		if rendered.Columns[0].Justify != richgeometry.JustifyRight {
			return fmt.Errorf("key column justify = %q, want right", rendered.Columns[0].Justify)
		}
		if rendered.ShowHeader {
			return errors.New("ShowHeader = true, want false")
		}
		hasSection := false
		for _, row := range rendered.Rows {
			if row.EndSection {
				hasSection = true
				break
			}
		}
		if !hasSection {
			return errors.New("table has no section break between binding groups")
		}
		output := wsRichRender(rendered, 80)
		for _, want := range []string{
			"Ws Key Widget",
			"a B",
			"Alpha action",
			"Beta",
			"Beta tip",
			"App Group",
			"Quit application",
			"Exit now",
		} {
			if !strings.Contains(output, want) {
				return fmt.Errorf("rendered bindings table missing %q:\n%s", want, output)
			}
		}
		if strings.Contains(output, "Hidden") {
			return fmt.Errorf("system binding should not be rendered:\n%s", output)
		}
		namespaceIndex := strings.Index(output, "Ws Key Widget")
		appIndex := strings.Index(output, "App Group")
		if namespaceIndex < 0 || appIndex < 0 || namespaceIndex > appIndex {
			return fmt.Errorf("expected widget group before app group:\n%s", output)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}

	joined := ""
	for _, rule := range table.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	if !strings.Contains(joined, "BindingsTable {") || !strings.Contains(joined, "width: auto") {
		t.Errorf("BindingsTable default CSS = %q", joined)
	}
}

func TestKeyPanelComposeAndMount(t *testing.T) {
	// Compose alone builds a shrunk, non-expanded BindingsTable.
	panel := NewKeyPanel()
	if panel.DOMCSSTypeName() != "KeyPanel" {
		t.Errorf("DOMCSSTypeName = %q, want KeyPanel", panel.DOMCSSTypeName())
	}
	if !panel.HasClass("-textual-system") {
		t.Errorf("classes = %v, want -textual-system", panel.Classes())
	}
	composed := panel.Compose()
	if len(composed) != 1 {
		t.Fatalf("Compose() len = %d, want 1", len(composed))
	}
	composedTable, ok := wsOuter(composed[0]).(*BindingsTable)
	if !ok {
		t.Fatalf("Compose() = %T, want *BindingsTable", composed[0])
	}
	if !composedTable.Shrink() || composedTable.Expand() {
		t.Errorf("composed BindingsTable shrink/expand = %v/%v, want true/false", composedTable.Shrink(), composedTable.Expand())
	}

	joined := ""
	for _, rule := range panel.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"KeyPanel {", "bindings-table--key", "bindings-table--divider", "#bindings-table"} {
		if !strings.Contains(joined, want) {
			t.Errorf("KeyPanel default CSS missing %q:\n%s", want, joined)
		}
	}

	// Mounted panel subscribes to the screen and renders the bindings table
	// with the transparent divider from its CSS.
	keyWidget := &wsKeyWidget{}
	keyWidget.Init(keyWidget, WithID("key-widget"), WithCanFocus(true))
	secondKeyWidget := &wsKeyWidget{}
	secondKeyWidget.Init(secondKeyWidget, WithID("key-widget-2"), WithCanFocus(true))
	mounted := NewKeyPanel(WithID("keys-help"))
	app := wsAppWithCompose(
		func() []any { return []any{keyWidget, secondKeyWidget, mounted} },
		WithAppBindings(
			txbinding.NewBinding("q", "quit", txbinding.WithBindingDescription("Quit application")),
		),
		WithAppBindingGroupTitle("App Group"),
	)
	err := app.RunTest(func(pilot *Pilot) error {
		app.SetFocus(keyWidget)
		if pauseErr := pilot.Pause(); pauseErr != nil {
			return pauseErr
		}
		if mounted.mountScreen == nil {
			return errors.New("mountScreen was not recorded on mount")
		}
		if mounted.HasClass("-ansi-scrollbar") {
			return errors.New("unexpected -ansi-scrollbar class when ansi_color is not set")
		}
		var table *BindingsTable
		if !wsWaitFor(func() bool {
			found, err := mounted.QueryOne("BindingsTable")
			if err != nil {
				return false
			}
			table, _ = wsOuter(found).(*BindingsTable)
			return table != nil
		}) {
			return errors.New("BindingsTable child not found")
		}
		if !table.Shrink() || table.Expand() {
			return fmt.Errorf("child shrink/expand = %v/%v, want true/false", table.Shrink(), table.Expand())
		}
		rendered := table.RenderBindingsTable()
		if rendered.Box == nil || *rendered.Box != richbox.SIMPLE {
			return fmt.Errorf("table box = %v, want SIMPLE (transparent divider)", rendered.Box)
		}
		output := wsRichRender(rendered, 80)
		for _, want := range []string{"Ws Key Widget", "Alpha action", "Quit application"} {
			if !strings.Contains(output, want) {
				return fmt.Errorf("key panel output missing %q:\n%s", want, output)
			}
		}
		// Changing focus publishes a bindings update, which recomposes the panel.
		app.SetFocus(secondKeyWidget)
		if pauseErr := pilot.Pause(); pauseErr != nil {
			return pauseErr
		}
		if !wsWaitFor(func() bool {
			found, err := mounted.QueryOne("BindingsTable")
			if err != nil {
				return false
			}
			next, _ := wsOuter(found).(*BindingsTable)
			return next != nil && next != table
		}) {
			return errors.New("KeyPanel did not recompose its BindingsTable after focus changed")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}

	// With ansi_color set the panel gets the -ansi-scrollbar class on mount.
	ansiWidget := &wsKeyWidget{}
	ansiWidget.Init(ansiWidget, WithID("ansi-key"), WithCanFocus(true))
	ansiPanel := NewKeyPanel(WithID("ansi-keys"))
	ansiApp := wsAppWithCompose(
		func() []any { return []any{ansiWidget, ansiPanel} },
		WithAppAnsiColor(true),
	)
	err = ansiApp.RunTest(func(pilot *Pilot) error {
		if waitErr := pilot.WaitForIdle(); waitErr != nil {
			return waitErr
		}
		if !ansiPanel.HasClass("-ansi-scrollbar") {
			return fmt.Errorf("classes = %v, want -ansi-scrollbar", ansiPanel.Classes())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest (ansi): %v", err)
	}
}

// ---------------------------------------------------------------------------
// Welcome
// ---------------------------------------------------------------------------

func TestWelcomeWidget(t *testing.T) {
	if !strings.HasPrefix(WelcomeMarkdown, "# Welcome!") {
		t.Errorf("WelcomeMarkdown = %q", WelcomeMarkdown)
	}
	if !strings.Contains(WelcomeMarkdown, "## Dune quote") {
		t.Error("WelcomeMarkdown is missing the Dune quote heading")
	}
	if !strings.HasSuffix(WelcomeMarkdown, `Only I will remain."`+"\n") {
		t.Errorf("WelcomeMarkdown has unexpected ending: %q", WelcomeMarkdown[len(WelcomeMarkdown)-40:])
	}

	welcome := NewWelcome(WithID("welcome"))
	if welcome.DOMCSSTypeName() != "Welcome" {
		t.Errorf("DOMCSSTypeName = %q, want Welcome", welcome.DOMCSSTypeName())
	}
	if welcome.ID() != "welcome" {
		t.Errorf("ID = %q, want welcome", welcome.ID())
	}
	joined := ""
	for _, rule := range welcome.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{"Welcome {", "background: $surface", "Welcome #text", "Welcome #close"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Welcome default CSS missing %q:\n%s", want, joined)
		}
	}

	composed := welcome.Compose()
	if len(composed) != 2 {
		t.Fatalf("Compose() len = %d, want 2", len(composed))
	}
	container, ok := wsOuter(composed[0]).(*Container)
	if !ok {
		t.Fatalf("Compose()[0] = %T, want *Container", composed[0])
	}
	if container.ID() != "md" {
		t.Errorf("container ID = %q, want md", container.ID())
	}
	button, ok := wsOuter(composed[1]).(*Button)
	if !ok {
		t.Fatalf("Compose()[1] = %T, want *Button", composed[1])
	}
	if button.ID() != "close" {
		t.Errorf("button ID = %q, want close", button.ID())
	}
	if !button.HasClass("-success") {
		t.Errorf("button classes = %v, want -success", button.Classes())
	}

	// Mounting the welcome widget produces the documented structure.
	mounted := NewWelcome(WithID("welcome"))
	app := wsAppWithCompose(func() []any { return []any{mounted} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		mdContainer, err := mounted.QueryOne("#md")
		if err != nil {
			return fmt.Errorf("container #md not found: %w", err)
		}
		if _, ok := wsOuter(mdContainer).(*Container); !ok {
			return fmt.Errorf("#md = %T, want *Container", mdContainer)
		}
		textChild, err := mounted.QueryOne("#text")
		if err != nil {
			return fmt.Errorf("#text not found: %w", err)
		}
		textStatic, ok := wsOuter(textChild).(*Static)
		if !ok {
			return fmt.Errorf("#text = %T, want *Static", textChild)
		}
		if _, isMarkdown := textStatic.Content().(*richmarkdown.Markdown); !isMarkdown {
			return fmt.Errorf("#text content = %T, want *rich.Markdown", textStatic.Content())
		}
		closeButton, err := mounted.QueryOne("#close")
		if err != nil {
			return fmt.Errorf("#close not found: %w", err)
		}
		closeWidget, ok := wsOuter(closeButton).(*Button)
		if !ok {
			return fmt.Errorf("#close = %T, want *Button", closeButton)
		}
		if !closeWidget.HasClass("-success") {
			return fmt.Errorf("#close classes = %v, want -success", closeWidget.Classes())
		}
		output := app.ExportText()
		if !strings.Contains(output, "Welcome!") {
			return fmt.Errorf("welcome output missing heading: %q", output)
		}
		if !strings.Contains(output, "OK") {
			return fmt.Errorf("welcome output missing OK button: %q", output)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// HelpPanel
// ---------------------------------------------------------------------------

func TestHelpPanelTextwrapDedent(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"no indent", "hello", "hello"},
		{"uniform", "  hello\n  world\n", "hello\nworld\n"},
		{"mixed indent", "    hello\n      world\n", "hello\n  world\n"},
		{"tabs", "\thello\n\tworld\n", "hello\nworld\n"},
		{"tabs vs spaces", "\thello\n  world\n", "\thello\n  world\n"},
		{"blank line", "  hello\n\n  world\n", "hello\n\nworld\n"},
		{"whitespace line", "  hello\n   \n  world\n", "hello\n\nworld\n"},
		{"tab whitespace line", "  hello\n\t\n  world\n", "hello\n\nworld\n"},
		{"only whitespace", "   \n", "\n"},
		{"three lines", "    line1\n      line2\n    line3", "line1\n  line2\nline3"},
		{"partial overlap", "  a\n b\n", " a\nb\n"},
		{"tab and space prefix", "\t a\n\t b\n", "a\nb\n"},
		{"no common indent", "a\n  b\n", "a\n  b\n"},
		{"trailing whitespace line", "  a\n    \n  b", "a\n\nb"},
		{"cr line", "  a\r\n  b\r\n", "a\r\nb\r\n"},
		{"bare cr whitespace", "  a\n \r \n  b\n", "a\n\nb\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := textwrapDedent(tc.in); got != tc.want {
				t.Errorf("textwrapDedent(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestHelpPanelComposeAndFactory(t *testing.T) {
	panel := NewHelpPanel(WithID("help"))
	if panel.ID() != "help" {
		t.Errorf("ID = %q, want help", panel.ID())
	}
	if panel.DOMCSSTypeName() != "HelpPanel" {
		t.Errorf("DOMCSSTypeName = %q, want HelpPanel", panel.DOMCSSTypeName())
	}
	if !panel.HasClass("-textual-system") {
		t.Errorf("classes = %v, want -textual-system", panel.Classes())
	}
	joined := ""
	for _, rule := range panel.GetDefaultCSS() {
		joined += rule.CSS + "\n"
	}
	for _, want := range []string{
		"HelpPanel {",
		"split: right",
		"&.-show-help #widget-help",
		"KeyPanel#keys-help",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("HelpPanel default CSS missing %q:\n%s", want, joined)
		}
	}

	composed := panel.Compose()
	if len(composed) != 2 {
		t.Fatalf("Compose() len = %d, want 2", len(composed))
	}
	if got := domNodeOf(composed[0]).ID(); got != "widget-help" {
		t.Errorf("Compose()[0] ID = %q, want widget-help", got)
	}
	keys, ok := wsOuter(composed[1]).(*KeyPanel)
	if !ok {
		t.Fatalf("Compose()[1] = %T, want *KeyPanel", composed[1])
	}
	if keys.ID() != "keys-help" {
		t.Errorf("Compose()[1] ID = %q, want keys-help", keys.ID())
	}

	if appHelpPanelFactory == nil {
		t.Fatal("appHelpPanelFactory = nil")
	}
	made := appHelpPanelFactory()
	if _, ok := wsOuter(made).(*HelpPanel); !ok {
		t.Fatalf("appHelpPanelFactory() = %T, want *HelpPanel", made)
	}

	// helpPanelScreenActive reports screen.is_active and
	// helpPanelFocusedWidget reads screen.focused.
	active := &wsFakeScreen{active: true, Focused: "focused-value"}
	if !helpPanelScreenActive(active) {
		t.Error("helpPanelScreenActive(active) = false, want true")
	}
	if helpPanelScreenActive(&wsFakeScreen{active: false}) {
		t.Error("helpPanelScreenActive(inactive) = true, want false")
	}
	if helpPanelScreenActive(nil) {
		t.Error("helpPanelScreenActive(nil) = true, want false")
	}
	if got := helpPanelFocusedWidget(active); got != "focused-value" {
		t.Errorf("helpPanelFocusedWidget = %v, want focused-value", got)
	}
	if got := helpPanelFocusedWidget(&wsFakeScreen{}); got != nil {
		t.Errorf("helpPanelFocusedWidget(unfocused) = %v, want nil", got)
	}
	if got := helpPanelFocusedWidget(nil); got != nil {
		t.Errorf("helpPanelFocusedWidget(nil) = %v, want nil", got)
	}
}

func TestHelpPanelUpdateHelp(t *testing.T) {
	helped := &wsHelpWidget{}
	helped.Init(helped, WithID("helped"), WithCanFocus(true))
	plain := NewStatic("plain", WithID("plain"), WithCanFocus(true))
	panel := NewHelpPanel(WithID("help-panel"))
	app := wsAppWithCompose(func() []any { return []any{helped, plain, panel} })
	err := app.RunTest(func(pilot *Pilot) error {
		if err := wsWaitIdle(); err != nil {
			return err
		}
		// Focus a widget without help: no help is shown.
		app.SetFocus(plain)
		if err := wsWaitIdle(); err != nil {
			return err
		}
		if panel.HasClass("-show-help") {
			return errors.New("-show-help should not be set for a widget without help")
		}
		// Focus the widget with help: -show-help is added and the help is
		// rendered in the Markdown child.
		app.SetFocus(helped)
		if err := wsWaitIdle(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return panel.HasClass("-show-help") }) {
			return errors.New("-show-help was not set when focusing a widget with help")
		}
		found, err := panel.QueryOne("Markdown")
		if err != nil {
			return fmt.Errorf("Markdown child not found: %w", err)
		}
		if got := domNodeOf(found).ID(); got != "widget-help" {
			return fmt.Errorf("Markdown ID = %q, want widget-help", got)
		}
		if !wsWaitFor(func() bool {
			output := app.ExportText()
			return strings.Contains(output, "This is the ws help") &&
				strings.Contains(output, "Indented line.")
		}) {
			return fmt.Errorf("help text was not rendered: %q", app.ExportText())
		}
		// Focusing a child inherits help from its ancestor.
		var helpChild any
		if !wsWaitFor(func() bool {
			found, err := helped.QueryOne("#help-child")
			if err != nil {
				return false
			}
			helpChild = found
			return true
		}) {
			return errors.New("help child was not composed")
		}
		app.SetFocus(helpChild)
		if err := wsWaitIdle(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return panel.HasClass("-show-help") }) {
			return errors.New("-show-help should be set for a widget whose ancestor has help")
		}
		// Focus the widget without help again: the class is removed.
		app.SetFocus(plain)
		if err := wsWaitIdle(); err != nil {
			return err
		}
		if !wsWaitFor(func() bool { return !panel.HasClass("-show-help") }) {
			return errors.New("-show-help was not removed when focusing a widget without help")
		}
		// Focus nothing.
		app.SetFocus(nil)
		if err := wsWaitIdle(); err != nil {
			return err
		}
		if panel.HasClass("-show-help") {
			return errors.New("-show-help should not be set when nothing is focused")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Default CSS registration
// ---------------------------------------------------------------------------

func TestSmallWidgetDefaultCSS(t *testing.T) {
	cases := []struct {
		name   string
		widget any
		wants  []string
	}{
		{"Static", NewStatic(""), []string{"Static {", "height: auto"}},
		{"Label", NewLabel(""), []string{"Label {", "min-height: 1", "$text-success"}},
		{"Pretty", NewPretty(1), []string{"Pretty {", "height: auto"}},
		{"Link", NewLink("x"), []string{"Link {", "text-style: underline"}},
		{"Digits", NewDigitsWidget("1"), []string{"Digits {", "width: 1fr", "box-sizing: border-box"}},
		{"Sparkline", NewSparklineWidget(nil), []string{"Sparkline {", "height: 1"}},
		{"LoadingIndicator", NewLoadingIndicator(), []string{"LoadingIndicator {", "width: 100%"}},
		{"Placeholder", NewPlaceholder("x"), []string{"Placeholder {", "overflow: hidden"}},
		{"Tooltip", NewTooltip(), []string{"Tooltip {", "max-width: 40"}},
		{"Toast", NewToast(Notification{Severity: SeverityInformation}), []string{"Toast {", "Toast.-error"}},
		{"ToastRack", NewToastRack(), []string{"ToastRack {", "dock: bottom"}},
		{"Welcome", NewWelcome(), []string{"Welcome {", "Welcome #close"}},
		{"BindingsTable", NewBindingsTable(), []string{"BindingsTable {", "height: auto"}},
		{"KeyPanel", NewKeyPanel(), []string{"KeyPanel {", "min-width: 30"}},
		{"ContentSwitcher", NewContentSwitcher(), []string{"ContentSwitcher {", "height: auto"}},
		{"HelpPanel", NewHelpPanel(), []string{"HelpPanel {", "min-width: 30"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := domNodeOf(tc.widget)
			if node == nil {
				t.Fatalf("domNodeOf(%T) = nil", tc.widget)
			}
			rules := node.GetDefaultCSS()
			if len(rules) == 0 {
				t.Fatalf("%s: GetDefaultCSS() returned no rules", tc.name)
			}
			joined := ""
			for _, rule := range rules {
				joined += rule.CSS + "\n"
			}
			for _, want := range tc.wants {
				if !strings.Contains(joined, want) {
					t.Errorf("%s default CSS missing %q:\n%s", tc.name, want, joined)
				}
			}
		})
	}
}

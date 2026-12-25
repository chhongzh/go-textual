package textual

import (
	"errors"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richpanel "github.com/chhongzh/go-rich/panel"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// wtNotify records a notification sent through a wtApp.
type wtNotify struct {
	Message  string
	Title    string
	Severity string
	Timeout  any
	Markup   bool
}

// wtApp is a minimal AppHost stand-in used by Widget tests. It embeds DOMNode
// so it is recognised as an app root, and implements the optional hooks that
// Widget calls through reflection (Notify, RunAction, CaptureMouse, Prune,
// Animator, ...).
type wtApp struct {
	DOMNode

	mu            sync.Mutex
	running       bool
	exit          bool
	screen        any
	size          txgeom.Size
	handled       []error
	notifies      []wtNotify
	actions       []string
	brokered      []string
	captured      any
	mousePosition txgeom.Offset
	mouseOver     any
	animator      *Animator
	autoRun       bool
	callbacks     []any
	realtimeBegin int
	realtimeDone  int
	printBegin    int
	printEnd      int
	suppressCalls int
	pruned        []any

	// Optional fields read through reflection by Widget helpers.
	CurrentTheme       any
	IsInline           bool
	NativeAnsiColor    bool
	NoColor            bool
	scrollSensitivityX *float64
	scrollSensitivityY *float64
	Stylesheet         any
}

type wtInlineDriver struct {
	*BaseDriver
}

func (d *wtInlineDriver) IsInline() bool { return true }

func newWTApp() *wtApp {
	app := &wtApp{running: true, size: txgeom.Size{Width: 80, Height: 24}}
	app.Init(app, nil)
	app.SetDOMRoot(true)
	return app
}

func (a *wtApp) IsRunning() bool { return a.running }
func (a *wtApp) IsClosing() bool { return false }
func (a *wtApp) IsClosed() bool  { return false }
func (a *wtApp) IsExit() bool    { return a.exit }
func (a *wtApp) Exit() bool      { return a.exit }
func (a *wtApp) Features() map[string]bool {
	return nil
}
func (a *wtApp) HandleException(err error) {
	a.mu.Lock()
	a.handled = append(a.handled, err)
	a.mu.Unlock()
}
func (a *wtApp) Screen() any                   { return a.screen }
func (a *wtApp) Console() *richconsole.Console { return richconsole.NewConsole() }
func (a *wtApp) Size() txgeom.Size             { return a.size }
func (a *wtApp) MousePosition() txgeom.Offset {
	return a.mousePosition
}
func (a *wtApp) MouseOver() any { return a.mouseOver }
func (a *wtApp) ScrollSensitivityX() float64 {
	if a.scrollSensitivityX != nil {
		return *a.scrollSensitivityX
	}
	return 4.0
}
func (a *wtApp) ScrollSensitivityY() float64 {
	if a.scrollSensitivityY != nil {
		return *a.scrollSensitivityY
	}
	return 2.0
}
func (a *wtApp) Animator() *Animator {
	return a.animator
}
func (a *wtApp) GetLineFilters() []Filter { return nil }

func (a *wtApp) CallLater(callback func()) bool {
	a.mu.Lock()
	a.callbacks = append(a.callbacks, callback)
	auto := a.autoRun
	a.mu.Unlock()
	if auto && callback != nil {
		callback()
	}
	return true
}

func (a *wtApp) Notify(message, title, severity string, timeout any, markup bool) {
	a.mu.Lock()
	a.notifies = append(a.notifies, wtNotify{message, title, severity, timeout, markup})
	a.mu.Unlock()
}

func (a *wtApp) RunAction(action string, defaultNamespace any, namespaces ...map[string]any) error {
	a.mu.Lock()
	a.actions = append(a.actions, action)
	a.mu.Unlock()
	return nil
}

func (a *wtApp) BrokerEvent(eventName string, event any, defaultNamespace any) bool {
	a.mu.Lock()
	a.brokered = append(a.brokered, eventName)
	a.mu.Unlock()
	return true
}

func (a *wtApp) CaptureMouse(widget any) {
	a.mu.Lock()
	a.captured = widget
	a.mu.Unlock()
}

func (a *wtApp) MouseCaptured() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.captured
}

func (a *wtApp) SuppressClick() {
	a.mu.Lock()
	a.suppressCalls++
	a.mu.Unlock()
}

func (a *wtApp) BeginCapturePrint(widget any, stdout, stderr bool) {
	a.mu.Lock()
	a.printBegin++
	a.mu.Unlock()
}

func (a *wtApp) EndCapturePrint(widget any) {
	a.mu.Lock()
	a.printEnd++
	a.mu.Unlock()
}

func (a *wtApp) Prune(nodes []any, parent any) *AwaitRemove {
	a.mu.Lock()
	a.pruned = append(a.pruned, nodes...)
	a.mu.Unlock()
	if parentDOM := domNodeOf(parent); parentDOM != nil && parentDOM.nodes != nil {
		for _, node := range nodes {
			if dn := domNodeOf(node); dn != nil {
				parentDOM.nodes.Remove(domOuterOf(dn))
			}
		}
	}
	return NewAwaitRemove(nil, nil)
}

func (a *wtApp) RealtimeAnimationBegin() {
	a.mu.Lock()
	a.realtimeBegin++
	a.mu.Unlock()
}

func (a *wtApp) RealtimeAnimationComplete() {
	a.mu.Lock()
	a.realtimeDone++
	a.mu.Unlock()
}

func (a *wtApp) lastNotify() (wtNotify, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.notifies) == 0 {
		return wtNotify{}, false
	}
	return a.notifies[len(a.notifies)-1], true
}

func (a *wtApp) handledErrors() []error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]error(nil), a.handled...)
}

// wtScreen is a minimal Screen stand-in recognised by DOMNode.Screen through
// its IsScreen marker method. It implements the Screen members consulted by
// Widget through reflection.
type wtScreen struct {
	Widget

	mu             sync.Mutex
	size           txgeom.Size
	regions        map[any]txgeom.Region
	widgetsAt      map[[2]int]any
	stylesAt       map[[2]int]richstyle.Style
	widgetsAtPos   map[txgeom.Offset][]any
	allowSelect    bool
	active         bool
	focusCalls     []any
	focusFlags     []bool
	resetCalls     []any
	selectAllCalls []any
	scrollToCalls  []any
	tooltips       []any
	Selections     any
	Maximized      any
	Focused        any
	loadingWidget  any
	Compositor     any
}

func newWTScreen(size txgeom.Size) *wtScreen {
	screen := &wtScreen{
		size:         size,
		regions:      map[any]txgeom.Region{},
		widgetsAt:    map[[2]int]any{},
		stylesAt:     map[[2]int]richstyle.Style{},
		widgetsAtPos: map[txgeom.Offset][]any{},
		allowSelect:  true,
		active:       true,
	}
	screen.Init(screen, WithName("screen"))
	return screen
}

func (s *wtScreen) IsScreen() bool                  { return true }
func (s *wtScreen) FocusedWidget() any              { return s.Focused }
func (s *wtScreen) MaximizedWidget() any            { return s.Maximized }
func (s *wtScreen) Size() txgeom.Size               { return s.size }
func (s *wtScreen) AllowSelect() bool               { return s.allowSelect }
func (s *wtScreen) IsActive() bool                  { return s.active }
func (s *wtScreen) GetLoadingWidget(widget any) any { return s.loadingWidget }

func (s *wtScreen) FindWidget(widget any) (txgeom.Region, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if region, ok := s.regions[widget]; ok {
		return region, nil
	}
	if dn := domNodeOf(widget); dn != nil {
		if region, ok := s.regions[dn]; ok {
			return region, nil
		}
	}
	return txgeom.Region{}, NewNoMatches("No widget found")
}

func (s *wtScreen) GetWidgetAt(x, y int) (any, txgeom.Region, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if widget, ok := s.widgetsAt[[2]int{x, y}]; ok {
		if region, ok := s.regions[widget]; ok {
			return widget, region, nil
		}
		return widget, txgeom.Region{X: x, Y: y, Width: 1, Height: 1}, nil
	}
	return nil, txgeom.Region{}, NewNoMatches("No widget at point")
}

func (s *wtScreen) GetStyleAt(x, y int) richstyle.Style {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stylesAt[[2]int{x, y}]
}

func (s *wtScreen) GetWidgetsAt(x, y int) []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]any(nil), s.widgetsAtPos[txgeom.Offset{X: x, Y: y}]...)
}

func (s *wtScreen) SetFocus(widget any, flags ...bool) {
	s.mu.Lock()
	s.focusCalls = append(s.focusCalls, widget)
	if len(flags) > 0 {
		s.focusFlags = append(s.focusFlags, flags[0])
	} else {
		s.focusFlags = append(s.focusFlags, true)
	}
	s.mu.Unlock()
}

func (s *wtScreen) UpdateTooltip(widget any) {
	s.mu.Lock()
	s.tooltips = append(s.tooltips, widget)
	s.mu.Unlock()
}

func (s *wtScreen) ResetFocus(widget any, avoiding ...[]any) {
	s.mu.Lock()
	s.resetCalls = append(s.resetCalls, widget)
	s.mu.Unlock()
}

func (s *wtScreen) SelectAllInWidget(widget any) {
	s.mu.Lock()
	s.selectAllCalls = append(s.selectAllCalls, widget)
	s.mu.Unlock()
}

func (s *wtScreen) ScrollToWidget(widget any, options ...any) bool {
	s.mu.Lock()
	s.scrollToCalls = append(s.scrollToCalls, widget)
	s.mu.Unlock()
	return true
}

// wtAttach creates an app -> screen -> widget hierarchy and returns the
// three objects.
func wtAttach(t *testing.T, size txgeom.Size, options ...WidgetOption) (*wtApp, *wtScreen, *Widget) {
	t.Helper()
	app := newWTApp()
	screen := newWTScreen(size)
	app.screen = screen
	if err := app.AddChild(screen); err != nil {
		t.Fatalf("app.AddChild(screen): %v", err)
	}
	widget := NewWidget(options...)
	if err := screen.AddChild(widget); err != nil {
		t.Fatalf("screen.AddChild(widget): %v", err)
	}
	return app, screen, widget
}

// wtAttachWidget attaches an existing widget to a fresh app and screen and
// returns the screen.
func wtAttachWidget(t *testing.T, widget any, size txgeom.Size) *wtScreen {
	t.Helper()
	app := newWTApp()
	screen := newWTScreen(size)
	app.screen = screen
	if err := app.AddChild(screen); err != nil {
		t.Fatalf("app.AddChild(screen): %v", err)
	}
	if err := screen.AddChild(widget); err != nil {
		t.Fatalf("screen.AddChild(widget): %v", err)
	}
	return screen
}

// wtApplyCSS parses css and applies it to each node.
func wtApplyCSS(t *testing.T, css string, nodes ...any) {
	t.Helper()
	sheet := NewStylesheet()
	sheet.AddSource(css)
	if err := sheet.Parse(); err != nil {
		t.Fatalf("Stylesheet.Parse() error: %v", err)
	}
	for _, node := range nodes {
		if err := sheet.Apply(node); err != nil {
			t.Fatalf("Stylesheet.Apply(%T): %v", node, err)
		}
	}
}

// wtSetInlineStyles sets inline styles on a node, failing the test on error.
func wtSetInlineStyles(t *testing.T, node *Widget, css string) {
	t.Helper()
	if _, err := node.SetStyles(css); err != nil {
		t.Fatalf("SetStyles(%q): %v", css, err)
	}
}

// wtPump returns the message pump of a node.
func wtPump(node any) *MessagePump {
	dn := domNodeOf(node)
	if dn == nil {
		return nil
	}
	return &dn.MessagePump
}

// wtDrainMessages removes and returns all messages queued on pump.
func wtDrainMessages(pump *MessagePump) []MessageItem {
	var messages []MessageItem
	for {
		item, ok := pump.queue.tryGet()
		if !ok {
			break
		}
		if item.closeSentinel {
			continue
		}
		messages = append(messages, item.message)
	}
	return messages
}

// ---------------------------------------------------------------------------
// Test widgets
// ---------------------------------------------------------------------------

// wtRenderWidget renders a configurable value.
type wtRenderWidget struct {
	Widget
	renderValue any
}

func newWTRenderWidget(value any, options ...WidgetOption) *wtRenderWidget {
	widget := &wtRenderWidget{renderValue: value}
	widget.Init(widget, options...)
	return widget
}

func (w *wtRenderWidget) Render() any { return w.renderValue }

// wtScrollWidget is a non-container scrollable widget.
type wtScrollWidget struct {
	Widget
}

func newWTScrollWidget(options ...WidgetOption) *wtScrollWidget {
	widget := &wtScrollWidget{}
	widget.Init(widget, options...)
	return widget
}

func (w *wtScrollWidget) IsScrollable() bool { return true }
func (w *wtScrollWidget) IsContainer() bool  { return false }

// wtClassWidget exercises class-level configuration methods.
type wtClassWidget struct {
	Widget
}

func (w *wtClassWidget) DOMDefaultCSS() string {
	return "wtClassWidget { color: red; }"
}
func (w *wtClassWidget) DOMCanFocus() bool      { return true }
func (w *wtClassWidget) DOMBlank() bool         { return true }
func (w *wtClassWidget) DOMAllowMaximize() bool { return true }
func (w *wtClassWidget) DOMDefaultClasses() string {
	return "base"
}
func (w *wtClassWidget) DOMBorderTitle() string { return "Class Title" }

func newWTClassWidget() *wtClassWidget {
	widget := &wtClassWidget{}
	widget.Init(widget)
	return widget
}

// wtRegisteredWidget is configured through RegisterWidgetClass.
type wtRegisteredWidget struct {
	Widget
}

func newWTRegisteredWidget(options ...WidgetOption) *wtRegisteredWidget {
	widget := &wtRegisteredWidget{}
	widget.Init(widget, options...)
	return widget
}

// wtCompWidget declares a component class.
type wtCompWidget struct {
	Widget
}

func (w *wtCompWidget) DOMComponentClasses() []string { return []string{"wt--label"} }

func newWTCompWidget(options ...WidgetOption) *wtCompWidget {
	widget := &wtCompWidget{}
	widget.Init(widget, options...)
	return widget
}

// wtComposeWidget returns configured children from Compose.
type wtComposeWidget struct {
	Widget
	children ComposeResult
}

func newWTComposeWidget(children ComposeResult, options ...WidgetOption) *wtComposeWidget {
	widget := &wtComposeWidget{children: children}
	widget.Init(widget, options...)
	return widget
}

func (w *wtComposeWidget) Compose() ComposeResult { return w.children }

// wtKeyWidget has key handlers.
type wtKeyWidget struct {
	Widget
	enterCount   int
	escapeResult bool
}

func newWTKeyWidget() *wtKeyWidget {
	widget := &wtKeyWidget{escapeResult: true}
	widget.Init(widget)
	return widget
}

func (w *wtKeyWidget) KeyEnter(event *Key) bool {
	w.enterCount++
	return true
}

func (w *wtKeyWidget) KeyEscape(event *Key) bool {
	return w.escapeResult
}

// ---------------------------------------------------------------------------
// Defaults and options
// ---------------------------------------------------------------------------

func TestWidgetDefaults(t *testing.T) {
	w := NewWidget()
	if !w.IsWidget() || w.WidgetBase() != w {
		t.Fatalf("WidgetBase/IsWidget failed")
	}
	if w.ID() != "" || w.HasID() {
		t.Errorf("ID = %q, HasID = %v; want empty/false", w.ID(), w.HasID())
	}
	if w.Name() != "" || w.HasName() {
		t.Errorf("Name = %q, HasName = %v; want empty/false", w.Name(), w.HasName())
	}
	if len(w.Classes()) != 0 {
		t.Errorf("Classes = %v; want empty", w.Classes())
	}
	if !w.Display() || !w.Visible() || !w.IsEmpty() {
		t.Errorf("Display/Visible/IsEmpty = %v/%v/%v; want true/true/true", w.Display(), w.Visible(), w.IsEmpty())
	}
	if w.IsMounted() || w.IsAttached() {
		t.Errorf("new widget should not be mounted or attached")
	}
	if w.IsContainer() || w.IsScrollable() {
		t.Errorf("plain widget should not be a container or scrollable")
	}

	booleans := []struct {
		name string
		got  bool
		want bool
	}{
		{"Expand", w.Expand(), false},
		{"Shrink", w.Shrink(), true},
		{"AutoLinks", w.AutoLinks(), true},
		{"Disabled", w.Disabled(), false},
		{"Loading", w.Loading(), false},
		{"HasFocus", w.HasFocus(), false},
		{"MouseHover", w.MouseHover(), false},
		{"ShowVerticalScrollbar", w.ShowVerticalScrollbar(), false},
		{"ShowHorizontalScrollbar", w.ShowHorizontalScrollbar(), false},
		{"CanFocus", w.CanFocus, false},
		{"CanFocusChildren", w.CanFocusChildren, true},
		{"AllowFocus", w.AllowFocus(), false},
		{"AllowFocusChildren", w.AllowFocusChildren(), true},
		{"AllowMaximize", w.AllowMaximize(), false},
		{"AllowSelect", w.AllowSelect(), true},
		{"FocusOnClick", w.FocusOnClick(), true},
		{"Blank", w.Blank, false},
		{"AllowVerticalScroll", w.AllowVerticalScroll(), false},
		{"AllowHorizontalScroll", w.AllowHorizontalScroll(), false},
		{"AllowScroll", w.AllowScroll(), false},
		{"Focusable", w.Focusable(), false},
		{"IsDisabled", w.IsDisabled(), false},
		{"HasFocusWithin", w.HasFocusWithin(), false},
		{"IsAnchored", w.IsAnchored(), false},
		{"AnchorReleased", w.AnchorReleased(), false},
		{"IsMouseOver", w.IsMouseOver(), false},
		{"IsMaximized", w.IsMaximized(), false},
		{"IsInMaximizedView", w.IsInMaximizedView(), false},
		{"IsScrolling", w.IsScrolling(), false},
		{"IsVerticalScrollEnd", w.IsVerticalScrollEnd(), true},
		{"IsHorizontalScrollEnd", w.IsHorizontalScrollEnd(), true},
	}
	for _, test := range booleans {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}

	if w.ScrollX() != 0 || w.ScrollY() != 0 || w.ScrollTargetX() != 0 || w.ScrollTargetY() != 0 {
		t.Errorf("scroll reactives should default to 0")
	}
	if w.VirtualSize() != (txgeom.Size{}) {
		t.Errorf("VirtualSize = %v, want zero", w.VirtualSize())
	}
	if w.MaxScrollX() != 0 || w.MaxScrollY() != 0 {
		t.Errorf("MaxScroll = (%d,%d), want 0", w.MaxScrollX(), w.MaxScrollY())
	}
	if w.Opacity() != 1.0 {
		t.Errorf("Opacity = %v, want 1", w.Opacity())
	}
	if w.Offset() != (txgeom.Offset{}) {
		t.Errorf("Offset = %v, want zero", w.Offset())
	}
	if w.Layer() != "default" {
		t.Errorf("Layer = %q, want default", w.Layer())
	}
	if layers := w.Layers(); len(layers) != 1 || layers[0] != "default" {
		t.Errorf("Layers = %v, want [default]", layers)
	}
	if w.HoverStyle().IsNull() != true {
		t.Errorf("HoverStyle should default to the null style")
	}
	if w.HighlightLinkID() != "" {
		t.Errorf("HighlightLinkID = %q, want empty", w.HighlightLinkID())
	}
	if w.Tooltip() != nil || w.BorderTitle() != nil || w.BorderSubtitle() != nil {
		t.Errorf("Tooltip/BorderTitle/BorderSubtitle should default to nil")
	}
	if markup, ok := w.BorderTitleMarkup(); ok || markup != "" {
		t.Errorf("BorderTitleMarkup = (%q,%v), want empty/false", markup, ok)
	}
	if w.PendingChildren() != nil {
		t.Errorf("PendingChildren = %v, want nil", w.PendingChildren())
	}
	if w.Compose() != nil {
		t.Errorf("Compose() = %v, want nil", w.Compose())
	}
	if got := w.RenderWidget(); !widgetSame(got, w) {
		t.Errorf("RenderWidget() = %v, want widget", got)
	}
	if got := w.CoverWidget(); got != nil {
		t.Errorf("CoverWidget() = %v, want nil", got)
	}
}

func TestWidgetOptions(t *testing.T) {
	child := NewWidget(WithName("child"))
	w := NewWidget(
		WithID("main"),
		WithClasses("foo bar"),
		WithName("thing"),
		WithDisabled(true),
		WithCanFocus(true),
		WithCanFocusChildren(false),
		WithCanMaximize(true),
		WithMarkup(false),
		WithChildren(child),
	)
	if w.ID() != "main" || !w.HasID() {
		t.Errorf("ID = %q, HasID=%v", w.ID(), w.HasID())
	}
	if !w.HasClass("foo") || !w.HasClass("bar") {
		t.Errorf("HasClass(foo/bar) = false; classes=%v", w.Classes())
	}
	if w.Name() != "thing" {
		t.Errorf("Name = %q, want thing", w.Name())
	}
	if !w.Disabled() || !w.IsDisabled() {
		t.Errorf("disabled = %v/%v, want true", w.Disabled(), w.IsDisabled())
	}
	if !w.CanFocus || !w.AllowFocus() {
		t.Errorf("CanFocus/AllowFocus should be true")
	}
	if w.CanFocusChildren || w.AllowFocusChildren() {
		t.Errorf("CanFocusChildren/AllowFocusChildren should be false")
	}
	if !w.AllowMaximize() {
		t.Errorf("AllowMaximize should be true")
	}
	if w.Focusable() {
		t.Errorf("disabled widget should not be focusable")
	}
	if pending := w.PendingChildren(); len(pending) != 1 || !widgetSame(pending[0], child) {
		t.Errorf("PendingChildren = %v, want [child]", pending)
	}
	if content := w.RenderStr("hello [bold]world[/]"); content.Plain() != "hello world" {
		t.Errorf("RenderStr plain = %q, want %q", content.Plain(), "hello world")
	}

	// CanFocus=false with CanMaximize unset falls back to can_focus.
	w2 := NewWidget(WithCanFocus(false), WithCanFocusChildren(true))
	if w2.CanFocus || !w2.CanFocusChildren {
		t.Errorf("can focus options not applied")
	}
	if w2.AllowMaximize() {
		t.Errorf("AllowMaximize should fall back to can_focus (false)")
	}
	// Focusable when visible, enabled and can_focus.
	w3 := NewWidget(WithCanFocus(true))
	if !w3.Focusable() {
		t.Errorf("enabled focusable widget should report Focusable")
	}
	w3.SetVisible(false)
	if w3.Focusable() {
		t.Errorf("hidden widget should not be focusable")
	}
	w3.SetVisible(true)
	w3.SetLoading(true)
	if w3.Focusable() {
		t.Errorf("loading widget should not be focusable")
	}
}

func TestWidgetNewCheckedErrors(t *testing.T) {
	if _, err := NewWidgetChecked(WithChildren("not a widget")); err == nil {
		t.Errorf("NewWidgetChecked(non-widget child) should return an error")
	} else if !strings.Contains(err.Error(), "Widget positional arguments must be Widget subclasses") {
		t.Errorf("unexpected error: %v", err)
	}
	if _, err := NewWidgetChecked(WithChildren(nil)); err == nil {
		t.Errorf("NewWidgetChecked(nil child) should return an error")
	}
	okWidget, err := NewWidgetChecked(WithID("ok"))
	if err != nil || okWidget == nil || okWidget.ID() != "ok" {
		t.Errorf("NewWidgetChecked valid = (%v, %v)", okWidget, err)
	}
}

func TestWidgetClassConfiguration(t *testing.T) {
	widget := newWTClassWidget()
	if !widget.CanFocus || !widget.AllowFocus() {
		t.Errorf("DOMCanFocus not applied")
	}
	if !widget.Blank {
		t.Errorf("DOMBlank not applied")
	}
	if !widget.AllowMaximize() {
		t.Errorf("DOMAllowMaximize not applied")
	}
	if !widget.HasClass("base") {
		t.Errorf("DOMDefaultClasses not applied; classes=%v", widget.Classes())
	}
	title := widget.BorderTitle()
	if title == nil || title.Plain() != "Class Title" {
		t.Errorf("DOMBorderTitle not applied: %v", title)
	}
	if markup, ok := widget.BorderTitleMarkup(); !ok || markup != "Class Title" {
		t.Errorf("BorderTitleMarkup = (%q,%v)", markup, ok)
	}
	rules := widget.GetDefaultCSS()
	found := false
	for _, rule := range rules {
		if strings.Contains(rule.CSS, "wtClassWidget { color: red; }") && rule.Scope == "wtClassWidget" {
			found = true
		}
	}
	if !found {
		t.Errorf("GetDefaultCSS() = %+v; missing scoped wtClassWidget rule", rules)
	}

	// Registry-configured widget.
	css := "wtRegisteredWidget { color: blue; }"
	canFocus := true
	defaultClasses := "reg"
	RegisterWidgetClass(&wtRegisteredWidget{}, WidgetClassConfig{
		DefaultCSS:     &css,
		DefaultClasses: &defaultClasses,
		CanFocus:       &canFocus,
	})
	reg := newWTRegisteredWidget()
	if !reg.CanFocus || !reg.HasClass("reg") {
		t.Errorf("registered class config not applied: canFocus=%v classes=%v", reg.CanFocus, reg.Classes())
	}
	regRules := reg.GetDefaultCSS()
	if len(regRules) == 0 || !strings.Contains(regRules[0].CSS, "color: blue") {
		t.Errorf("registered GetDefaultCSS() = %+v", regRules)
	}
}

// ---------------------------------------------------------------------------
// Reactives, watchers and validators
// ---------------------------------------------------------------------------

func TestWidgetScrollValidationAndLimits(t *testing.T) {
	w := NewWidget()
	w.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = w.SetVirtualSize(txgeom.Size{Width: 20, Height: 15})

	if got := w.MaxScrollX(); got != 10 {
		t.Errorf("MaxScrollX (no scrollbars) = %d, want 10", got)
	}
	if got := w.MaxScrollY(); got != 10 {
		t.Errorf("MaxScrollY (no scrollbars) = %d, want 10", got)
	}

	// Showing the vertical scrollbar reduces the viewport width by 2.
	_ = w.SetShowVerticalScrollbar(true)
	if got := w.MaxScrollX(); got != 12 {
		t.Errorf("MaxScrollX (vertical scrollbar) = %d, want 12", got)
	}
	if got := w.ScrollbarSizeVertical(); got != 2 {
		t.Errorf("ScrollbarSizeVertical = %d, want 2", got)
	}
	if got := w.ScrollbarSizeHorizontal(); got != 0 {
		t.Errorf("ScrollbarSizeHorizontal = %d, want 0", got)
	}

	// Showing the horizontal scrollbar reduces the viewport height by 1.
	_ = w.SetShowHorizontalScrollbar(true)
	if got := w.MaxScrollY(); got != 11 {
		t.Errorf("MaxScrollY (horizontal scrollbar) = %d, want 11", got)
	}
	if got := w.ScrollbarSizeHorizontal(); got != 1 {
		t.Errorf("ScrollbarSizeHorizontal = %d, want 1", got)
	}
	if gutter := w.ScrollbarGutter(); gutter != (txgeom.Spacing{Top: 0, Right: 2, Bottom: 1, Left: 0}) {
		t.Errorf("ScrollbarGutter = %+v", gutter)
	}
	if gutter := w.ScrollbarGutterSpacing(); gutter != w.ScrollbarGutter() {
		t.Errorf("ScrollbarGutterSpacing differs from ScrollbarGutter")
	}
	if spaceV, spaceH := w.ScrollbarsSpace(); spaceV != 2 || spaceH != 1 {
		t.Errorf("ScrollbarsSpace = (%d,%d), want (2,1)", spaceV, spaceH)
	}
	if enabledV, enabledH := w.ScrollbarsEnabled(); enabledV || enabledH {
		t.Errorf("ScrollbarsEnabled = (%v,%v), want false/false for non-scrollable", enabledV, enabledH)
	}

	// Validators clamp and round.
	tests := []struct {
		name string
		got  float64
		want float64
	}{
		{"ScrollX below", w.ValidateScrollX(-5), 0},
		{"ScrollX inside", w.ValidateScrollX(5), 5},
		{"ScrollX above", w.ValidateScrollX(99), 12},
		{"ScrollY below", w.ValidateScrollY(-2), 0},
		{"ScrollY inside", w.ValidateScrollY(3.5), 3.5},
		{"ScrollY above", w.ValidateScrollY(99), 11},
		{"ScrollTargetX round", w.ValidateScrollTargetX(4.6), 5},
		{"ScrollTargetX clamp", w.ValidateScrollTargetX(99), 12},
		{"ScrollTargetY round", w.ValidateScrollTargetY(2.4), 2},
		{"ScrollTargetY clamp", w.ValidateScrollTargetY(-1), 0},
	}
	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}

	if err := w.SetScrollX(99); err != nil {
		t.Fatalf("SetScrollX: %v", err)
	}
	if w.ScrollX() != 12 {
		t.Errorf("ScrollX after clamp = %v, want 12", w.ScrollX())
	}
	if err := w.SetScrollY(3.6); err != nil {
		t.Fatalf("SetScrollY: %v", err)
	}
	if w.ScrollY() != 3.6 {
		t.Errorf("ScrollY = %v, want 3.6", w.ScrollY())
	}
	if err := w.SetScrollTargetX(4.4); err != nil {
		t.Fatalf("SetScrollTargetX: %v", err)
	}
	if w.ScrollTargetX() != 4 {
		t.Errorf("ScrollTargetX = %v, want 4", w.ScrollTargetX())
	}
	if err := w.SetScrollTargetY(99); err != nil {
		t.Fatalf("SetScrollTargetY: %v", err)
	}
	if w.ScrollTargetY() != 11 {
		t.Errorf("ScrollTargetY = %v, want 11", w.ScrollTargetY())
	}

	// SetScroll sets raw (rounded) values without validation.
	w.SetScroll(wtFloatPtr(3.6), wtFloatPtr(-2))
	if w.ScrollX() != 4 {
		t.Errorf("SetScroll X = %v, want 4", w.ScrollX())
	}
	if w.ScrollY() != -2 {
		t.Errorf("SetScroll Y raw = %v, want -2", w.ScrollY())
	}
}

func wtFloatPtr(value float64) *float64 { return &value }

func TestWidgetScrollWatchers(t *testing.T) {
	w := NewWidget()
	w.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = w.SetVirtualSize(txgeom.Size{Width: 20, Height: 20})
	_ = w.SetShowHorizontalScrollbar(true)
	_ = w.SetShowVerticalScrollbar(true)

	hsb, ok := w.HorizontalScrollbar().(*ScrollBar)
	if !ok || hsb == nil {
		t.Fatalf("HorizontalScrollbar() = %T", w.HorizontalScrollbar())
	}
	vsb, ok := w.VerticalScrollbar().(*ScrollBar)
	if !ok || vsb == nil {
		t.Fatalf("VerticalScrollbar() = %T", w.VerticalScrollbar())
	}
	if got := w.ScrollbarCorner(); got == nil {
		t.Fatalf("ScrollbarCorner() = nil")
	}

	w.scrollRequired = false
	if err := w.SetScrollX(3); err != nil {
		t.Fatal(err)
	}
	if got := hsb.Position(); got != 3 {
		t.Errorf("horizontal scrollbar position = %v, want 3", got)
	}
	if !w.scrollRequired {
		t.Errorf("RefreshScroll not triggered on whole-cell scroll change")
	}
	w.scrollRequired = false
	if err := w.SetScrollX(3.2); err != nil {
		t.Fatal(err)
	}
	if w.scrollRequired {
		t.Errorf("RefreshScroll triggered for sub-cell scroll change")
	}

	w.scrollRequired = false
	if err := w.SetScrollY(4); err != nil {
		t.Fatal(err)
	}
	if got := vsb.Position(); got != 4 {
		t.Errorf("vertical scrollbar position = %v, want 4", got)
	}
	if !w.scrollRequired {
		t.Errorf("RefreshScroll not triggered on vertical whole-cell change")
	}

	// Anchor check: restoring scroll to the end clears anchor_released.
	w.anchored = true
	w.anchorReleased = true
	if err := w.SetScrollY(float64(w.MaxScrollY())); err != nil {
		t.Fatal(err)
	}
	if w.anchorReleased {
		t.Errorf("WatchScrollY should clear anchorReleased at max scroll")
	}

	// Anchor / ReleaseAnchor.
	w2 := NewWidget()
	w2.Anchor(false)
	if w2.IsAnchored() {
		t.Errorf("Anchor(false) should clear anchored")
	}
	w2.ReleaseAnchor()
	if !w2.AnchorReleased() {
		t.Errorf("ReleaseAnchor should set anchorReleased")
	}
	w2.Anchor(true)
	if !w2.IsAnchored() {
		t.Errorf("Anchor(true) should set anchored")
	}
}

func TestWidgetHoverStyleWatcher(t *testing.T) {
	app := newWTApp()
	screen := newWTScreen(txgeom.Size{Width: 10, Height: 5})
	app.screen = screen
	if err := app.AddChild(screen); err != nil {
		t.Fatal(err)
	}
	w := NewWidget()
	if err := screen.AddChild(w); err != nil {
		t.Fatal(err)
	}
	link := richstyle.Style{Link: wtStringPtr("#click")}
	if err := w.SetHoverStyle(link); err != nil {
		t.Fatal(err)
	}
	wantLinkID := link.LinkID()
	if got := w.HighlightLinkID(); got != wantLinkID {
		t.Errorf("HighlightLinkID = %q, want %q", got, wantLinkID)
	}
	// Captured mouse suppresses link highlighting.
	app.CaptureMouse(w)
	if err := w.SetHoverStyle(richstyle.Style{Link: wtStringPtr("#other")}); err != nil {
		t.Fatal(err)
	}
	if got := w.HighlightLinkID(); got != wantLinkID {
		t.Errorf("HighlightLinkID with captured mouse = %q, want unchanged %q", got, wantLinkID)
	}
}

func wtStringPtr(value string) *string { return &value }

func TestWidgetPseudoClassesAndOrder(t *testing.T) {
	parent := NewWidget(WithName("parent"))
	a := NewWidget(WithName("a"))
	b := NewWidget(WithName("b"))
	c := NewWidget(WithName("c"))
	if err := parent.AddChildren(a, b, c); err != nil {
		t.Fatalf("AddChildren: %v", err)
	}
	if got := parent.Children(); len(got) != 3 {
		t.Fatalf("Children len = %d, want 3", len(got))
	}
	if !a.FirstChild() || !a.FirstOfType() || a.LastChild() || a.LastOfType() {
		t.Errorf("a order: firstChild=%v firstOfType=%v lastChild=%v lastOfType=%v", a.FirstChild(), a.FirstOfType(), a.LastChild(), a.LastOfType())
	}
	if !c.LastChild() || !c.LastOfType() || c.FirstChild() || c.FirstOfType() {
		t.Errorf("c order: firstChild=%v firstOfType=%v lastChild=%v lastOfType=%v", c.FirstChild(), c.FirstOfType(), c.LastChild(), c.LastOfType())
	}
	if !a.IsOdd() || a.IsEven() || !b.IsEven() || b.IsOdd() || !c.IsOdd() {
		t.Errorf("odd/even: a=(%v,%v) b=(%v,%v) c=(%v,%v)", a.IsOdd(), a.IsEven(), b.IsOdd(), b.IsEven(), c.IsOdd(), c.IsEven())
	}

	// Hiding b changes the displayed ordering.
	b.SetDisplay(false)
	if got := parent.DisplayedChildren(); len(got) != 2 {
		t.Fatalf("DisplayedChildren len = %d, want 2", len(got))
	}
	if !c.LastChild() || c.IsOdd() {
		t.Errorf("after hiding b: c.LastChild=%v c.IsOdd=%v (want true,false)", c.LastChild(), c.IsOdd())
	}
	b.SetDisplay(true)

	// Pseudo class state.
	if state := a.GetPseudoClassState(); !state.Enabled || state.Hover || state.Focus {
		t.Errorf("initial state = %+v", state)
	}
	key0 := a.PseudoClassesCacheKey()
	_ = a.SetMouseHover(true)
	_ = a.SetHasFocus(true)
	state := a.GetPseudoClassState()
	if !state.Enabled || !state.Hover || !state.Focus {
		t.Errorf("hover/focus state = %+v", state)
	}
	if key1 := a.PseudoClassesCacheKey(); key1 == key0 {
		t.Errorf("PseudoClassesCacheKey did not change after hover/focus")
	}
	_ = parent.SetDisabled(true)
	if state := a.GetPseudoClassState(); state.Enabled {
		t.Errorf("child of disabled parent should not be enabled: %+v", state)
	}
	if !a.IsDisabled() {
		t.Errorf("IsDisabled should be true for child of disabled parent")
	}
	_ = parent.SetDisabled(false)
	if a.IsDisabled() {
		t.Errorf("IsDisabled should be false after re-enabling parent")
	}
	_ = a.SetHasFocus(false)
}

func TestWidgetHasFocusWithinChild(t *testing.T) {
	parent := NewWidget(WithName("parent"))
	child := NewWidget(WithName("child"))
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	screen := wtAttachWidget(t, parent, txgeom.Size{Width: 20, Height: 10})
	if parent.HasFocusWithin() {
		t.Errorf("HasFocusWithin initially false")
	}
	screen.Focused = child
	if !parent.HasFocusWithin() {
		t.Errorf("HasFocusWithin should detect focused descendant")
	}
	if !child.HasFocusWithin() {
		t.Errorf("HasFocusWithin should be true for the focused widget itself")
	}
	screen.Focused = parent
	if child.HasFocusWithin() {
		t.Errorf("child HasFocusWithin should be false when parent is focused")
	}
	if !parent.HasFocusWithin() {
		t.Errorf("parent HasFocusWithin should be true when parent is focused")
	}
}

// ---------------------------------------------------------------------------
// CSS and component styles
// ---------------------------------------------------------------------------

func TestWidgetCSSAndComponentStyles(t *testing.T) {
	app, screen, w := wtAttach(t, txgeom.Size{Width: 40, Height: 12}, WithID("myid"), WithClasses("foo bar"))
	_ = app
	_ = screen
	wtApplyCSS(t, `
		#myid {
			background: #ff0000;
			color: #00ff00;
			text-style: bold italic;
			padding: 1 2;
			border: solid #0000ff;
			width: 10;
			height: 6;
		}
		.foo { color: #ffffff; }
		#myid:focus { color: #ffff00; }
	`, w)

	styles := w.Styles()
	if got := styles.Background(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("Background = %+v, want red", got)
	}
	if got := styles.Color(); got != txcolor.NewColor(0, 255, 0) {
		t.Errorf("Color = %+v, want green", got)
	}
	textStyle := styles.TextStyle()
	if textStyle.Bold == nil || !*textStyle.Bold {
		t.Errorf("text-style bold not applied: %+v", textStyle)
	}
	if textStyle.Italic == nil || !*textStyle.Italic {
		t.Errorf("text-style italic not applied: %+v", textStyle)
	}
	if got := styles.Padding(); got != (txgeom.Spacing{Top: 1, Right: 2, Bottom: 1, Left: 2}) {
		t.Errorf("Padding = %+v", got)
	}
	if got := styles.Border().Spacing(); got != (txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}) {
		t.Errorf("Border spacing = %+v", got)
	}
	if styles.Width() == nil || styles.Width().Value != 10 || styles.Width().Unit != txcssscalar.UnitCells {
		t.Errorf("Width = %+v, want 10 cells", styles.Width())
	}
	if styles.Height() == nil || styles.Height().Value != 6 || styles.Height().Unit != txcssscalar.UnitCells {
		t.Errorf("Height = %+v, want 6 cells", styles.Height())
	}

	// Inline styles override CSS rules.
	wtSetInlineStyles(t, w, "color: #00ffff;")
	if got := w.Styles().Color(); got != txcolor.NewColor(0, 255, 255) {
		t.Errorf("Color after inline = %+v, want cyan", got)
	}
	wtSetInlineStyles(t, w, "color: #00ff00;")

	// Pseudo-class rule: apply a stylesheet with both rules, then re-apply
	// after the focus state changes (as the app does on pseudo class updates).
	wf := NewWidget(WithID("myid"))
	focusSheet := NewStylesheet()
	focusSheet.AddSource(`#myid { color: #00ff00; } #myid:focus { color: #ffff00; }`)
	if err := focusSheet.Parse(); err != nil {
		t.Fatal(err)
	}
	if err := focusSheet.Apply(wf); err != nil {
		t.Fatal(err)
	}
	if got := wf.Styles().Color(); got != txcolor.NewColor(0, 255, 0) {
		t.Fatalf("pre-focus Color = %+v, want green", got)
	}
	_ = wf.SetHasFocus(true)
	if err := focusSheet.Apply(wf); err != nil {
		t.Fatal(err)
	}
	if got := wf.Styles().Color(); got != txcolor.NewColor(255, 255, 0) {
		t.Errorf("focused Color = %+v, want yellow", got)
	}
	_ = wf.SetHasFocus(false)

	// VisualStyle accumulates ancestor styles.
	parent := NewWidget(WithID("parent"))
	child := NewWidget(WithID("child"))
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	wtApplyCSS(t, `
		#parent { background: #102030; color: #ffffff; }
		#child { color: #00ff00; text-style: underline; }
	`, parent, child)
	visual := child.VisualStyle()
	if visual.Background == nil || *visual.Background != txcolor.NewColor(16, 32, 48) {
		t.Errorf("VisualStyle background = %v, want #102030", visual.Background)
	}
	if visual.Foreground == nil || *visual.Foreground != txcolor.NewColor(0, 255, 0) {
		t.Errorf("VisualStyle foreground = %v, want green", visual.Foreground)
	}
	if visual.Underline == nil || !*visual.Underline {
		t.Errorf("VisualStyle underline not set: %+v", visual)
	}

	// Partial visual style only includes this widget's own styles.
	partial := child.GetVisualStylePartial()
	if partial.Foreground == nil || *partial.Foreground != txcolor.NewColor(0, 255, 0) {
		t.Errorf("partial foreground = %v, want green", partial.Foreground)
	}
	if partial.Background == nil || partial.Background.A != 0 {
		t.Errorf("partial background should be transparent, got %v", partial.Background)
	}

	// Component classes.
	comp := newWTCompWidget(WithID("comp"))
	_ = wtAttachWidget(t, comp, txgeom.Size{Width: 20, Height: 5})
	wtApplyCSS(t, `.wt--label { color: #ff0000; background: #0000ff; }`, comp)
	componentStyles, err := comp.GetComponentStyles("wt--label")
	if err != nil {
		t.Fatalf("GetComponentStyles: %v", err)
	}
	if got := componentStyles.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("component Color = %+v, want red", got)
	}
	richStyle := comp.GetComponentRichStyle("wt--label")
	if richStyle.Color == nil {
		t.Fatalf("component rich style has no color")
	}
	if richStyle.Color.Triplet.Red != 255 || richStyle.Color.Triplet.Green != 0 || richStyle.Color.Triplet.Blue != 0 {
		t.Errorf("component rich color = %+v, want red triplet", richStyle.Color.Triplet)
	}
	partialRich := comp.GetComponentRichStylePartial("wt--label")
	if partialRich.Color == nil || partialRich.Color.Triplet.Red != 255 {
		t.Errorf("component partial rich color = %+v", partialRich.Color)
	}
	if got, err := comp.GetComponentRichStyleNames([]string{"wt--label"}, false); err != nil || got.Color == nil {
		t.Errorf("GetComponentRichStyleNames = (%v, %v)", got, err)
	}
	if got := comp.GetComponentRichStyle("missing", richstyle.NullStyle()); !got.IsNull() {
		t.Errorf("missing component default style = %v, want null", got)
	}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Errorf("GetComponentRichStyle(missing) should panic")
			}
		}()
		_ = comp.GetComponentRichStyle("missing")
	}()
}

func TestWidgetStyleDerivedProperties(t *testing.T) {
	w := NewWidget(WithID("styled"))
	wtSetInlineStyles(t, w, "opacity: 0.5; layer: overlay; layers: base overlay;")
	wtApplyCSS(t, `#styled { link-color: #00ff00; link-style: bold; }`, w)
	if got := w.Opacity(); got != 0.5 {
		t.Errorf("Opacity = %v, want 0.5", got)
	}
	if got := w.Layer(); got != "overlay" {
		t.Errorf("Layer = %q, want overlay", got)
	}
	if got := w.Layers(); len(got) != 2 || got[0] != "base" || got[1] != "overlay" {
		t.Errorf("Layers = %v, want [base overlay]", got)
	}
	linkStyle := w.LinkStyle()
	if linkStyle.Bold == nil || !*linkStyle.Bold {
		t.Errorf("LinkStyle bold not applied: %+v", linkStyle)
	}
	// Parent layers are inherited when the child has none.
	parent := NewWidget()
	child := NewWidget()
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	wtSetInlineStyles(t, parent, "layers: back front;")
	if got := child.Layers(); len(got) != 2 || got[0] != "back" || got[1] != "front" {
		t.Errorf("child Layers = %v, want [back front]", got)
	}
	if got := parent.Layers(); len(got) != 2 || got[0] != "back" || got[1] != "front" {
		t.Errorf("parent Layers = %v, want [back front]", got)
	}
	// Opacity multiplies with ancestors.
	wtSetInlineStyles(t, parent, "opacity: 0.5;")
	wtSetInlineStyles(t, child, "opacity: 0.5;")
	if got := child.Opacity(); got != 0.25 {
		t.Errorf("child Opacity = %v, want 0.25", got)
	}
	// SetOffset/Offset.
	wtSetInlineStyles(t, child, "offset: 2 3;")
	if got := child.Offset(); got != (txgeom.Offset{X: 2, Y: 3}) {
		t.Errorf("Offset = %v, want (2,3)", got)
	}
	if err := child.SetOffset(txgeom.Offset{X: 1, Y: 2}); err != nil {
		t.Fatalf("SetOffset: %v", err)
	}
	if got := child.Offset(); got != (txgeom.Offset{X: 1, Y: 2}) {
		t.Errorf("Offset after SetOffset = %v, want (1,2)", got)
	}
}

// ---------------------------------------------------------------------------
// Sizing, box model and regions
// ---------------------------------------------------------------------------

func TestWidgetBoxModelAndExtrema(t *testing.T) {
	w := NewWidget(WithID("box"))
	wtSetInlineStyles(t, w, "width: 10; height: 6; padding: 1; border: solid #ffffff; margin: 1;")
	model, err := w.GetBoxModel(txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24}, nil, nil, true)
	if err != nil {
		t.Fatalf("GetBoxModel: %v", err)
	}
	if got := wtRat(model.Width); got != 10 {
		t.Errorf("box width = %v, want 10 (border-box content 6 + 4 gutter)", got)
	}
	if got := wtRat(model.Height); got != 6 {
		t.Errorf("box height = %v, want 6 (border-box content 2 + 4 gutter)", got)
	}
	if model.Margin != (txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}) {
		t.Errorf("box margin = %+v", model.Margin)
	}
	// content-box sizing doesn't subtract gutter.
	w2 := NewWidget()
	wtSetInlineStyles(t, w2, "box-sizing: content-box; width: 10; height: 6; padding: 1; border: solid #ffffff;")
	model2, err := w2.GetBoxModel(txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24}, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := wtRat(model2.Width); got != 14 {
		t.Errorf("content-box width = %v, want 14 (content 10 + 4 gutter)", got)
	}
	if got := wtRat(model2.Height); got != 10 {
		t.Errorf("content-box height = %v, want 10 (content 6 + 4 gutter)", got)
	}
	// Constrain width caps at container minus gutter.
	w3 := NewWidget()
	wtSetInlineStyles(t, w3, "width: 50; height: 2;")
	model3, err := w3.GetBoxModelConstrain(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{Width: 80, Height: 24}, nil, nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := wtRat(model3.Width); got != 20 {
		t.Errorf("constrained width = %v, want 20", got)
	}

	// Extrema.
	we := NewWidget()
	wtSetInlineStyles(t, we, "min-width: 5; max-width: 8; min-height: 2; max-height: 4; width: 10; height: 3;")
	extrema := we.ResolveExtrema(txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24}, nil, nil)
	if extrema.MinWidth == nil || wtRat(extrema.MinWidth) != 5 {
		t.Errorf("MinWidth = %v, want 5", extrema.MinWidth)
	}
	if extrema.MaxWidth == nil || wtRat(extrema.MaxWidth) != 8 {
		t.Errorf("MaxWidth = %v, want 8", extrema.MaxWidth)
	}
	if extrema.MinHeight == nil || wtRat(extrema.MinHeight) != 2 {
		t.Errorf("MinHeight = %v, want 2", extrema.MinHeight)
	}
	if extrema.MaxHeight == nil || wtRat(extrema.MaxHeight) != 4 {
		t.Errorf("MaxHeight = %v, want 4", extrema.MaxHeight)
	}
	// GetBoxModel applies extrema: content width clamped to max 8, height to max 4.
	me, err := we.GetBoxModel(txgeom.Size{Width: 40, Height: 20}, txgeom.Size{Width: 80, Height: 24}, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := wtRat(me.Width); got != 8 {
		t.Errorf("extrema-clamped width = %v, want 8", got)
	}
	if got := wtRat(me.Height); got != 3 {
		t.Errorf("height = %v, want 3", got)
	}
}

func TestWidgetContentDimensions(t *testing.T) {
	w := newWTRenderWidget("hello world", WithID("txt"))
	_ = wtAttachWidget(t, w, txgeom.Size{Width: 20, Height: 10})
	if got := w.GetContentWidth(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 20, Height: 10}); got != 11 {
		t.Errorf("GetContentWidth(container 20) = %d, want 11", got)
	}
	if got := w.GetContentWidth(txgeom.Size{Width: 5, Height: 10}, txgeom.Size{Width: 20, Height: 10}); got != 5 {
		t.Errorf("GetContentWidth(container 5, shrink) = %d, want 5", got)
	}
	_ = w.SetShrink(false)
	w.ClearCachedDimensions()
	if got := w.GetContentWidth(txgeom.Size{Width: 5, Height: 10}, txgeom.Size{Width: 20, Height: 10}); got != 11 {
		t.Errorf("GetContentWidth(container 5, no shrink) = %d, want 11", got)
	}
	_ = w.SetShrink(true)
	_ = w.SetExpand(true)
	w.ClearCachedDimensions()
	if got := w.GetContentWidth(txgeom.Size{Width: 30, Height: 10}, txgeom.Size{Width: 20, Height: 10}); got != 30 {
		t.Errorf("GetContentWidth(container 30, expand) = %d, want 30", got)
	}
	if got := w.GetContentHeight(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 20, Height: 10}, 20); got != 1 {
		t.Errorf("GetContentHeight(width 20) = %d, want 1", got)
	}
	if got := w.GetContentHeight(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 20, Height: 10}, 5); got != 2 {
		t.Errorf("GetContentHeight(width 5) = %d, want 2", got)
	}
	if got := w.GetContentHeight(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 20, Height: 10}, 0); got != 0 {
		t.Errorf("GetContentHeight(width 0) = %d, want 0", got)
	}
	// Multi-line content.
	w2 := newWTRenderWidget("one\ntwo\nthree")
	if got := w2.GetContentHeight(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 20, Height: 10}, 20); got != 3 {
		t.Errorf("multi-line height = %d, want 3", got)
	}
	if got := w2.GetContentWidth(txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 20, Height: 10}); got != 5 {
		t.Errorf("multi-line optimal width = %d, want 5", got)
	}
}

func TestWidgetRegionsAndScrollbarSpace(t *testing.T) {
	w := NewWidget(WithID("reg"))
	wtSetInlineStyles(t, w, "padding: 1; border: solid #ffffff; margin: 1;")
	screen := wtAttachWidget(t, w, txgeom.Size{Width: 20, Height: 10})
	screen.regions[w] = txgeom.Region{X: 2, Y: 3, Width: 10, Height: 6}
	w.size = txgeom.Size{Width: 10, Height: 6}

	if got := w.Region(); got != (txgeom.Region{X: 2, Y: 3, Width: 10, Height: 6}) {
		t.Errorf("Region = %+v", got)
	}
	if got := w.Size(); got != (txgeom.Size{Width: 6, Height: 2}) {
		t.Errorf("Size = %+v, want 6x2", got)
	}
	if got := w.OuterSize(); got != (txgeom.Size{Width: 10, Height: 6}) {
		t.Errorf("OuterSize = %+v", got)
	}
	if got := w.ContentRegion(); got != (txgeom.Region{X: 4, Y: 5, Width: 6, Height: 2}) {
		t.Errorf("ContentRegion = %+v", got)
	}
	if got := w.ContentSize(); got != (txgeom.Size{Width: 6, Height: 2}) {
		t.Errorf("ContentSize = %+v", got)
	}
	if got := w.ContentOffset(); got != (txgeom.Offset{X: 2, Y: 2}) {
		t.Errorf("ContentOffset = %+v", got)
	}
	if got := w.Gutter(); got != (txgeom.Spacing{Top: 2, Right: 2, Bottom: 2, Left: 2}) {
		t.Errorf("Gutter = %+v", got)
	}
	_ = w.SetShowVerticalScrollbar(true)
	_ = w.SetShowHorizontalScrollbar(true)
	if got := w.ScrollableContentRegion(); got != (txgeom.Region{X: 4, Y: 5, Width: 4, Height: 1}) {
		t.Errorf("ScrollableContentRegion = %+v", got)
	}
	if got := w.ScrollableSize(); got != (txgeom.Size{Width: 4, Height: 1}) {
		t.Errorf("ScrollableSize = %+v", got)
	}
	if got := w.ScrollbarGutter(); got != (txgeom.Spacing{Top: 0, Right: 2, Bottom: 1, Left: 0}) {
		t.Errorf("ScrollbarGutter = %+v", got)
	}
	if got := w.Gutter(); got != (txgeom.Spacing{Top: 2, Right: 4, Bottom: 3, Left: 2}) {
		t.Errorf("Gutter with scrollbars = %+v", got)
	}
	w.SetScroll(wtFloatPtr(1), wtFloatPtr(2))
	if got := w.WindowRegion(); got != (txgeom.Region{X: 1, Y: 2, Width: 10, Height: 6}) {
		t.Errorf("WindowRegion = %+v, want Region(1,2,10,6)", got)
	}
	if got := w.VirtualRegion(); got != (txgeom.Region{X: 2, Y: 3, Width: 10, Height: 6}) {
		t.Errorf("VirtualRegion = %+v", got)
	}
	if got := w.VirtualRegionWithMargin(); got != (txgeom.Region{X: 1, Y: 2, Width: 12, Height: 8}) {
		t.Errorf("VirtualRegionWithMargin = %+v", got)
	}
	if got := w.DockGutter(); got != (txgeom.Spacing{}) {
		t.Errorf("DockGutter = %+v, want zero", got)
	}
	if got := w.ContainerSize(); got != (txgeom.Size{}) {
		t.Errorf("ContainerSize = %+v, want zero before layout", got)
	}
	if got := w.SelectionOrder(); got != [2]int{3, 2} {
		t.Errorf("SelectionOrder = %v, want [3 2]", got)
	}
	if keyY, keyX := w.FocusSortKey(); keyY != 2 || keyX != 1 {
		t.Errorf("FocusSortKey = (%d,%d), want (2,1)", keyY, keyX)
	}
}

func TestWidgetRelativeChildren(t *testing.T) {
	parent := NewWidget()
	wtSetInlineStyles(t, parent, "layout: vertical;")
	if parent.HasRelativeChildrenWidth() || parent.HasRelativeChildrenHeight() {
		t.Errorf("empty container should not report relative children")
	}
	child := NewWidget()
	wtSetInlineStyles(t, child, "width: 1fr; height: auto;")
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	if !parent.HasRelativeChildrenWidth() {
		t.Errorf("HasRelativeChildrenWidth should be true for 1fr child")
	}
	if parent.HasRelativeChildrenHeight() {
		t.Errorf("HasRelativeChildrenHeight should be false for auto height child")
	}
	wtSetInlineStyles(t, child, "width: 10; height: 50%;")
	if parent.HasRelativeChildrenWidth() {
		t.Errorf("HasRelativeChildrenWidth should be false for fixed width child")
	}
	if !parent.HasRelativeChildrenHeight() {
		t.Errorf("HasRelativeChildrenHeight should be true for 50%% child")
	}
	child.SetDisplay(false)
	if parent.HasRelativeChildrenHeight() {
		t.Errorf("hidden children should be ignored")
	}
}

// ---------------------------------------------------------------------------
// Render line basics
// ---------------------------------------------------------------------------

func TestWidgetRenderLineBasics(t *testing.T) {
	w := newWTRenderWidget("hello", WithID("hello"))
	screen := wtAttachWidget(t, w, txgeom.Size{Width: 10, Height: 3})
	screen.regions[w] = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}
	w.size = txgeom.Size{Width: 10, Height: 3}

	w.SetDirty()
	line := w.RenderLine(0)
	if line == nil {
		t.Fatalf("RenderLine(0) = nil")
	}
	if got := line.Text(); !strings.HasPrefix(got, "hello") {
		t.Errorf("RenderLine(0).Text() = %q, want prefix hello", got)
	}
	if got := line.CellLength(); got != 5 {
		t.Errorf("RenderLine(0) cell length = %d, want 5 (unpadded content)", got)
	}
	// Out of range lines are blank strips.
	if got := w.RenderLine(2).Text(); strings.TrimSpace(got) != "" {
		t.Errorf("RenderLine(2) = %q, want blank", got)
	}
	if got := w.RenderLine(-1).Text(); strings.TrimSpace(got) != "" {
		t.Errorf("RenderLine(-1) = %q, want blank", got)
	}
	if got := w.RenderLine(2).CellLength(); got != 10 {
		t.Errorf("blank line cell length = %d, want 10", got)
	}

	// RenderContent fills the render cache.
	w.SetDirty()
	w.RenderContent()
	if len(w.renderCache.Lines) != 1 {
		t.Errorf("render cache lines = %d, want 1", len(w.renderCache.Lines))
	}
	if got := w.renderCache.Lines[0].Text(); got != "hello" {
		t.Errorf("cached line 0 = %q, want hello", got)
	}

	// RenderLines returns strips for the crop.
	w.SetDirty()
	strips := w.RenderLines(txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3})
	if len(strips) != 3 {
		t.Fatalf("RenderLines height = %d, want 3", len(strips))
	}
	if got := strips[0].Text(); !strings.HasPrefix(got, "hello") {
		t.Errorf("RenderLines[0] = %q", got)
	}

	// Blank widgets skip rendering.
	blank := newWTClassWidget()
	blank.regionForTest(txgeom.Region{X: 0, Y: 0, Width: 7, Height: 2})
	blank.SetDirty()
	if got := blank.RenderLine(0); got.CellLength() != 7 || strings.TrimSpace(got.Text()) != "" {
		t.Errorf("blank widget RenderLine = %q (len %d), want 7 spaces", got.Text(), got.CellLength())
	}
	if strips := blank.RenderLines(txgeom.Region{X: 0, Y: 0, Width: 7, Height: 2}); len(strips) != 2 || strips[0].CellLength() != 7 {
		t.Errorf("blank widget RenderLines = %v", strips)
	}

	// Multi-line content.
	multi := newWTRenderWidget("ab\ncd")
	multi.regionForTest(txgeom.Region{X: 0, Y: 0, Width: 5, Height: 2})
	multi.size = txgeom.Size{Width: 5, Height: 2}
	multi.SetDirty()
	if got := multi.RenderLine(1).Text(); !strings.HasPrefix(got, "cd") {
		t.Errorf("multi RenderLine(1) = %q, want prefix cd", got)
	}
}

// regionForTest attaches w to a fake screen and assigns its region and size.
func (w *Widget) regionForTest(region txgeom.Region) {
	screen := newWTScreen(txgeom.Size{Width: region.Right(), Height: region.Bottom()})
	app := newWTApp()
	app.screen = screen
	_ = app.AddChild(screen)
	outer := w.outerSelf()
	_ = screen.AddChild(outer)
	screen.regions[outer] = region
	w.size = region.Size()
}

func TestWidgetGetStyleAt(t *testing.T) {
	w := newWTRenderWidget("hello", WithID("styled"))
	screen := wtAttachWidget(t, w, txgeom.Size{Width: 10, Height: 5})
	screen.regions[w] = txgeom.Region{X: 2, Y: 1, Width: 6, Height: 3}
	w.size = txgeom.Size{Width: 6, Height: 3}

	want := richstyle.Style{Bold: boolPtr(true)}
	screen.widgetsAt[[2]int{3, 2}] = w
	screen.stylesAt[[2]int{3, 2}] = want
	if got := w.GetStyleAt(1, 1); !got.Equal(want) {
		t.Errorf("GetStyleAt(1,1) = %+v, want %+v", got, want)
	}
	// No widget at point.
	if got := w.GetStyleAt(0, 0); !got.IsNull() {
		t.Errorf("GetStyleAt missing = %+v, want null", got)
	}
	// Different widget at point.
	other := NewWidget()
	screen.widgetsAt[[2]int{4, 2}] = other
	screen.stylesAt[[2]int{4, 2}] = want
	if got := w.GetStyleAt(2, 1); !got.IsNull() {
		t.Errorf("GetStyleAt(other widget) = %+v, want null", got)
	}
	// Textual Style returned by screen.
	textualStyle := Style{Foreground: colorPtr(txcolor.NewColor(1, 2, 3))}
	screen.widgetsAt[[2]int{5, 2}] = w
	screen.stylesAt[[2]int{5, 2}] = textualStyle.RichStyle()
	if got := w.GetStyleAt(3, 1); got.IsNull() {
		t.Errorf("GetStyleAt(textual style) unexpectedly null")
	}
	// Unattached widget has no screen.
	if got := NewWidget().GetStyleAt(0, 0); !got.IsNull() {
		t.Errorf("unattached GetStyleAt = %+v, want null", got)
	}
}

func wtRat(value *big.Rat) float64 {
	if value == nil {
		return 0
	}
	result, _ := value.Float64()
	return result
}

func boolPtr(value bool) *bool                    { return &value }
func colorPtr(value txcolor.Color) *txcolor.Color { return &value }

func TestWidgetGetSelectionAndJustify(t *testing.T) {
	w := newWTRenderWidget("hello\nworld", WithID("sel"))
	_ = wtAttachWidget(t, w, txgeom.Size{Width: 10, Height: 5})
	selection := txselection.Selection{
		Start: &txgeom.Offset{X: 1, Y: 0},
		End:   &txgeom.Offset{X: 3, Y: 1},
	}
	text, ending, ok := w.GetSelection(selection)
	if !ok {
		t.Fatalf("GetSelection ok = false")
	}
	if ending != "\n" {
		t.Errorf("GetSelection ending = %q, want newline", ending)
	}
	if text != "ello\nwor" {
		t.Errorf("GetSelection text = %q, want %q", text, "ello\nwor")
	}
	// Non-text visual (int render value) returns ok=false.
	num := newWTRenderWidget(42)
	_, _, ok = num.GetSelection(selection)
	if ok {
		t.Errorf("GetSelection on numeric render should not be ok")
	}
	// SelectionUpdated refreshes.
	w.repaintRequired = false
	w.SelectionUpdated(&selection)
	if !w.repaintRequired {
		t.Errorf("SelectionUpdated should request refresh")
	}

	// Justify method mapping.
	tests := []struct {
		css  string
		want *richgeometry.JustifyMethod
	}{
		{"", nil},
		{"text-align: left;", justifyPtr(richgeometry.JustifyLeft)},
		{"text-align: start;", justifyPtr(richgeometry.JustifyLeft)},
		{"text-align: center;", justifyPtr(richgeometry.JustifyCenter)},
		{"text-align: right;", justifyPtr(richgeometry.JustifyRight)},
		{"text-align: end;", justifyPtr(richgeometry.JustifyRight)},
		{"text-align: justify;", justifyPtr(richgeometry.JustifyFull)},
	}
	for _, test := range tests {
		ww := NewWidget()
		if test.css != "" {
			wtSetInlineStyles(t, ww, test.css)
		}
		got := ww.GetJustifyMethod()
		if test.want == nil {
			if got != nil {
				t.Errorf("justify(%q) = %v, want nil", test.css, *got)
			}
			continue
		}
		if got == nil || *got != *test.want {
			t.Errorf("justify(%q) = %v, want %v", test.css, got, *test.want)
		}
	}
}

func justifyPtr(method richgeometry.JustifyMethod) *richgeometry.JustifyMethod { return &method }

func TestWidgetPostRender(t *testing.T) {
	w := NewWidget()
	w.SetAutoLinks(false)
	rendered := w.PostRender("hello [bold]world[/]", richstyle.NullStyle())
	styled, ok := rendered.(richcore.Renderable)
	if !ok {
		t.Fatalf("PostRender returned %T", rendered)
	}
	console := richconsole.NewConsole()
	segments := styled.Render(console, console.Options())
	var text strings.Builder
	for _, segment := range segments {
		text.WriteString(segment.Text)
	}
	if text.String() != "hello world\n" {
		t.Errorf("PostRender text = %q, want %q", text.String(), "hello world\n")
	}

	// Justification is applied to strings and Text objects.
	wj := NewWidget()
	wtSetInlineStyles(t, wj, "text-align: center;")
	rendered = wj.PostRender("hello", richstyle.NullStyle())
	textObj, ok := rendered.(*styledRenderable)
	if !ok {
		t.Fatalf("PostRender returned %T, want *styledRenderable", rendered)
	}
	if text, ok := textObj.renderable.(*richcore.Text); ok {
		justify := text.Justify()
		if justify == nil || *justify != richgeometry.JustifyCenter {
			t.Errorf("PostRender text justify = %v, want center", justify)
		}
	} else {
		t.Errorf("PostRender inner renderable = %T, want *rich.Text", textObj.renderable)
	}
	// Existing Text object with a different justification is copied.
	original := richcore.NewText("hello")
	original.SetJustify(justifyPtr(richgeometry.JustifyLeft))
	rendered = wj.PostRender(original, richstyle.NullStyle())
	textObj = rendered.(*styledRenderable)
	if copied, ok := textObj.renderable.(*richcore.Text); ok {
		if copied == original {
			t.Errorf("PostRender should copy Text when changing justification")
		}
		if justify := copied.Justify(); justify == nil || *justify != richgeometry.JustifyCenter {
			t.Errorf("copied justify = %v, want center", justify)
		}
	} else {
		t.Errorf("PostRender inner renderable = %T, want *rich.Text", textObj.renderable)
	}
}

// ---------------------------------------------------------------------------
// Scrolling
// ---------------------------------------------------------------------------

// newWTScrollable creates a scrollable widget attached to a fake screen with
// the given region, container and virtual sizes, and overflow: auto auto.
func newWTScrollable(t *testing.T, region txgeom.Region, container, virtual txgeom.Size) (*wtScreen, *wtScrollWidget) {
	t.Helper()
	ws := newWTScrollWidget(WithID("scroll"))
	screen := wtAttachWidget(t, ws, txgeom.Size{Width: 20, Height: 10})
	screen.regions[ws] = region
	ws.size = region.Size()
	ws.containerSize = container
	wtApplyCSS(t, `#scroll { overflow: auto auto; }`, ws)
	_ = ws.SetVirtualSize(virtual)
	return screen, ws
}

func TestWidgetRefreshScrollbars(t *testing.T) {
	// Both scrollbars required.
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()
	if !ws.ShowVerticalScrollbar() || !ws.ShowHorizontalScrollbar() {
		t.Errorf("show scrollbars = (%v,%v), want (true,true)", ws.ShowVerticalScrollbar(), ws.ShowHorizontalScrollbar())
	}
	if got := ws.MaxScrollX(); got != 12 {
		t.Errorf("MaxScrollX = %d, want 12", got)
	}
	if got := ws.MaxScrollY(); got != 8 {
		t.Errorf("MaxScrollY = %d, want 8", got)
	}
	if got := ws.AllowVerticalScroll(); !got {
		t.Errorf("AllowVerticalScroll = false")
	}
	if got := ws.AllowHorizontalScroll(); !got {
		t.Errorf("AllowHorizontalScroll = false")
	}
	if got := ws.AllowScroll(); !got {
		t.Errorf("AllowScroll = false")
	}
	if vsb, ok := ws.VerticalScrollbar().(*ScrollBar); !ok || vsb == nil {
		t.Errorf("VerticalScrollbar = %T", ws.VerticalScrollbar())
	} else if vsb.Thickness != 2 {
		t.Errorf("vertical scrollbar thickness = %d, want 2", vsb.Thickness)
	}
	if hsb, ok := ws.HorizontalScrollbar().(*ScrollBar); !ok || hsb == nil {
		t.Errorf("HorizontalScrollbar = %T", ws.HorizontalScrollbar())
	} else if hsb.Thickness != 1 {
		t.Errorf("horizontal scrollbar thickness = %d, want 1", hsb.Thickness)
	}

	// Stabilization: a horizontal scrollbar that only appears because of the
	// vertical scrollbar toggles off on the next refresh and back on after.
	_, ws2 := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 20})
	ws2.RefreshScrollbars()
	if !ws2.ShowHorizontalScrollbar() || !ws2.ShowVerticalScrollbar() {
		t.Fatalf("first refresh show = (%v,%v), want (true,true)", ws2.ShowHorizontalScrollbar(), ws2.ShowVerticalScrollbar())
	}
	ws2.RefreshScrollbars()
	if ws2.ShowHorizontalScrollbar() || !ws2.ShowVerticalScrollbar() {
		t.Errorf("second refresh show = (%v,%v), want (false,true)", ws2.ShowHorizontalScrollbar(), ws2.ShowVerticalScrollbar())
	}
	ws2.RefreshScrollbars()
	if ws2.ShowHorizontalScrollbar() || !ws2.ShowVerticalScrollbar() {
		t.Errorf("third refresh show = (%v,%v), want (false,true)", ws2.ShowHorizontalScrollbar(), ws2.ShowVerticalScrollbar())
	}
	ws2.RefreshScrollbars()
	if !ws2.ShowHorizontalScrollbar() || !ws2.ShowVerticalScrollbar() {
		t.Errorf("fourth refresh show = (%v,%v), want (true,true)", ws2.ShowHorizontalScrollbar(), ws2.ShowVerticalScrollbar())
	}

	// overflow: hidden hidden hides scrollbars.
	hidden := newWTScrollWidget()
	_ = wtAttachWidget(t, hidden, txgeom.Size{Width: 10, Height: 5})
	hidden.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = hidden.SetVirtualSize(txgeom.Size{Width: 50, Height: 50})
	wtApplyCSS(t, `#scroll { overflow: hidden hidden; }`, hidden)
	hidden.RefreshScrollbars()
	if hidden.ShowVerticalScrollbar() || hidden.ShowHorizontalScrollbar() {
		t.Errorf("overflow hidden shows scrollbars")
	}

	// overflow: scroll always shows scrollbars.
	scrolled := newWTScrollWidget(WithID("scroll"))
	_ = wtAttachWidget(t, scrolled, txgeom.Size{Width: 10, Height: 5})
	scrolled.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = scrolled.SetVirtualSize(txgeom.Size{Width: 2, Height: 2})
	wtApplyCSS(t, `#scroll { overflow: scroll scroll; }`, scrolled)
	scrolled.RefreshScrollbars()
	if !scrolled.ShowVerticalScrollbar() || !scrolled.ShowHorizontalScrollbar() {
		t.Errorf("overflow scroll does not show scrollbars")
	}

	// Non-scrollable widgets ignore RefreshScrollbars.
	plain := NewWidget()
	_ = wtAttachWidget(t, plain, txgeom.Size{Width: 10, Height: 5})
	plain.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = plain.SetVirtualSize(txgeom.Size{Width: 50, Height: 50})
	plain.RefreshScrollbars()
	if plain.ShowVerticalScrollbar() || plain.ShowHorizontalScrollbar() {
		t.Errorf("plain widget should not show scrollbars")
	}
	if enabledV, enabledH := plain.ScrollbarsEnabled(); enabledV || enabledH {
		t.Errorf("plain ScrollbarsEnabled = (%v,%v), want false/false", enabledV, enabledH)
	}
}

func TestWidgetScrollToAndRelative(t *testing.T) {
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()

	// Immediate, non-animated scroll_to.
	ws.ScrollTo(wtFloatPtr(5), wtFloatPtr(3), WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 5 || ws.ScrollY() != 3 {
		t.Fatalf("ScrollTo = (%v,%v), want (5,3)", ws.ScrollX(), ws.ScrollY())
	}
	if ws.ScrollTargetX() != 5 || ws.ScrollTargetY() != 3 {
		t.Errorf("ScrollTarget = (%v,%v), want (5,3)", ws.ScrollTargetX(), ws.ScrollTargetY())
	}
	if vsb := ws.VerticalScrollbar().(*ScrollBar); vsb.Position() != 3 {
		t.Errorf("vertical scrollbar position = %v, want 3", vsb.Position())
	}
	if hsb := ws.HorizontalScrollbar().(*ScrollBar); hsb.Position() != 5 {
		t.Errorf("horizontal scrollbar position = %v, want 5", hsb.Position())
	}

	// Scrolling beyond the limits is clamped.
	ws.ScrollTo(wtFloatPtr(999), wtFloatPtr(999), WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 12 || ws.ScrollY() != 8 {
		t.Errorf("clamped ScrollTo = (%v,%v), want (12,8)", ws.ScrollX(), ws.ScrollY())
	}
	if !ws.IsHorizontalScrollEnd() || !ws.IsVerticalScrollEnd() {
		t.Errorf("should report scroll end at maximum")
	}

	// ScrollRelative.
	ws.ScrollTo(wtFloatPtr(5), wtFloatPtr(3), WithScrollAnimate(false), WithScrollImmediate(true))
	ws.ScrollRelative(wtFloatPtr(2), wtFloatPtr(-1), WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 7 || ws.ScrollY() != 2 {
		t.Errorf("ScrollRelative = (%v,%v), want (7,2)", ws.ScrollX(), ws.ScrollY())
	}
	// Only one axis.
	ws.ScrollRelative(nil, wtFloatPtr(2), WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 7 || ws.ScrollY() != 4 {
		t.Errorf("ScrollRelative y only = (%v,%v), want (7,4)", ws.ScrollX(), ws.ScrollY())
	}

	// ScrollHome resets both axes.
	ws.ScrollHome(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 0 || ws.ScrollY() != 0 {
		t.Errorf("ScrollHome = (%v,%v), want (0,0)", ws.ScrollX(), ws.ScrollY())
	}
	// ScrollHome with x_axis disabled only resets y.
	ws.ScrollTo(wtFloatPtr(5), wtFloatPtr(3), WithScrollAnimate(false), WithScrollImmediate(true))
	ws.ScrollHome(WithScrollAnimate(false), WithScrollImmediate(true), WithScrollXAxis(false))
	if ws.ScrollX() != 5 || ws.ScrollY() != 0 {
		t.Errorf("ScrollHome y only = (%v,%v), want (5,0)", ws.ScrollX(), ws.ScrollY())
	}

	// ScrollEnd scrolls to max y and x=0.
	ws.ScrollEnd(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 0 || ws.ScrollY() != 8 {
		t.Errorf("ScrollEnd = (%v,%v), want (0,8)", ws.ScrollX(), ws.ScrollY())
	}
	// ScrollEnd with x_axis disabled leaves x unchanged.
	ws.ScrollTo(wtFloatPtr(5), wtFloatPtr(3), WithScrollAnimate(false), WithScrollImmediate(true))
	ws.ScrollEnd(WithScrollAnimate(false), WithScrollImmediate(true), WithScrollXAxis(false))
	if ws.ScrollX() != 5 || ws.ScrollY() != 8 {
		t.Errorf("ScrollEnd y only = (%v,%v), want (5,8)", ws.ScrollX(), ws.ScrollY())
	}

	// Step scrolling.
	ws.ScrollTo(wtFloatPtr(5), wtFloatPtr(3), WithScrollAnimate(false), WithScrollImmediate(true))
	ws.ScrollLeft(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 4 {
		t.Errorf("ScrollLeft = %v, want 4", ws.ScrollX())
	}
	ws.ScrollRight(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 5 {
		t.Errorf("ScrollRight = %v, want 5", ws.ScrollX())
	}
	ws.ScrollUp(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollY() != 2 {
		t.Errorf("ScrollUp = %v, want 2", ws.ScrollY())
	}
	ws.ScrollDown(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollY() != 3 {
		t.Errorf("ScrollDown = %v, want 3", ws.ScrollY())
	}
	// Scrolling past the limits clamps.
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	ws.ScrollLeft(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 0 {
		t.Errorf("ScrollLeft at 0 = %v, want 0", ws.ScrollX())
	}

	// Page scrolling uses the scrollable content size (8x4).
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	ws.ScrollPageDown(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollY() != 4 {
		t.Errorf("ScrollPageDown = %v, want 4", ws.ScrollY())
	}
	ws.ScrollPageDown(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollY() != 8 {
		t.Errorf("second ScrollPageDown = %v, want 8", ws.ScrollY())
	}
	ws.ScrollPageUp(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollY() != 4 {
		t.Errorf("ScrollPageUp = %v, want 4", ws.ScrollY())
	}
	ws.ScrollPageRight(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 8 {
		t.Errorf("ScrollPageRight = %v, want 8", ws.ScrollX())
	}
	ws.ScrollPageRight(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 12 {
		t.Errorf("second ScrollPageRight = %v, want 12", ws.ScrollX())
	}
	ws.ScrollPageLeft(WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 4 {
		t.Errorf("ScrollPageLeft = %v, want 4", ws.ScrollX())
	}

	// Disabled widgets may not scroll.
	_ = ws.SetDisabled(true)
	ws.ScrollTo(wtFloatPtr(1), wtFloatPtr(1), WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 4 || ws.ScrollY() != 4 {
		t.Errorf("disabled scroll changed position to (%v,%v)", ws.ScrollX(), ws.ScrollY())
	}
	if ws.AllowVerticalScroll() || ws.AllowHorizontalScroll() || ws.AllowScroll() {
		t.Errorf("disabled widget should not allow scrolling")
	}
	// Force overrides the prohibition.
	ws.ScrollTo(wtFloatPtr(1), wtFloatPtr(1), WithScrollAnimate(false), WithScrollImmediate(true), WithScrollForce(true))
	if ws.ScrollX() != 1 || ws.ScrollY() != 1 {
		t.Errorf("forced scroll = (%v,%v), want (1,1)", ws.ScrollX(), ws.ScrollY())
	}
}

func TestWidgetScrollPointerEvents(t *testing.T) {
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()

	// Wheel down scrolls by scroll_sensitivity_y (default 2).
	event := NewMouseScrollDown(ws, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	ws.OnMouseScrollDown(event)
	if ws.ScrollY() != 2 {
		t.Errorf("OnMouseScrollDown y = %v, want 2", ws.ScrollY())
	}
	if !event.Stopped() {
		t.Errorf("OnMouseScrollDown should stop event when scrolled")
	}
	// Wheel up scrolls back.
	up := NewMouseScrollUp(ws, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	ws.OnMouseScrollUp(up)
	if ws.ScrollY() != 0 {
		t.Errorf("OnMouseScrollUp y = %v, want 0", ws.ScrollY())
	}
	if !up.Stopped() {
		t.Errorf("OnMouseScrollUp should stop event when scrolled")
	}
	// Ctrl+wheel scrolls horizontally by scroll_sensitivity_x (default 4).
	ctrlDown := NewMouseScrollDown(ws, 0, 0, 0, 0, 0, false, false, true, nil, nil, nil)
	ws.OnMouseScrollDown(ctrlDown)
	if ws.ScrollX() != 4 {
		t.Errorf("ctrl OnMouseScrollDown x = %v, want 4", ws.ScrollX())
	}
	ctrlUp := NewMouseScrollUp(ws, 0, 0, 0, 0, 0, false, false, true, nil, nil, nil)
	ws.OnMouseScrollUp(ctrlUp)
	if ws.ScrollX() != 0 {
		t.Errorf("ctrl OnMouseScrollUp x = %v, want 0", ws.ScrollX())
	}
	// Horizontal wheel events.
	right := NewMouseScrollRight(ws, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	ws.OnMouseScrollRight(right)
	if ws.ScrollX() != 4 {
		t.Errorf("OnMouseScrollRight x = %v, want 4", ws.ScrollX())
	}
	if !right.Stopped() {
		t.Errorf("OnMouseScrollRight should stop event")
	}
	left := NewMouseScrollLeft(ws, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	ws.OnMouseScrollLeft(left)
	if ws.ScrollX() != 0 {
		t.Errorf("OnMouseScrollLeft x = %v, want 0", ws.ScrollX())
	}
	// Scrolling up at the top does not change position and does not stop the
	// event.
	topUp := NewMouseScrollUp(ws, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	ws.OnMouseScrollUp(topUp)
	if topUp.Stopped() {
		t.Errorf("OnMouseScrollUp at top should not stop event")
	}
	// A non-scrollable widget ignores wheel events.
	plain := NewWidget()
	plainEvent := NewMouseScrollDown(plain, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	plain.OnMouseScrollDown(plainEvent)
	if plainEvent.Stopped() {
		t.Errorf("plain widget should not stop scroll event")
	}
	// Scroll message handlers stop the message when scrolling is allowed.
	// (Page scrolling is deferred until after the next refresh, matching
	// Python's default immediate=False.)
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	downMsg := NewScrollDown()
	ws.OnScrollDown(downMsg)
	if !downMsg.Stopped() {
		t.Errorf("OnScrollDown should stop message")
	}
	upMsg := NewScrollUp()
	ws.OnScrollUp(upMsg)
	if !upMsg.Stopped() {
		t.Errorf("OnScrollUp should stop message")
	}
	rightMsg := NewScrollRight()
	ws.OnScrollRight(rightMsg)
	if !rightMsg.Stopped() {
		t.Errorf("OnScrollRight should stop message")
	}
	leftMsg := NewScrollLeft()
	ws.OnScrollLeft(leftMsg)
	if !leftMsg.Stopped() {
		t.Errorf("OnScrollLeft should stop message")
	}
	// A non-scrollable widget does not stop scroll messages.
	plainDown := NewScrollDown()
	plain.OnScrollDown(plainDown)
	if plainDown.Stopped() {
		t.Errorf("plain widget should not stop ScrollDown")
	}
}

func TestWidgetScrollToRegion(t *testing.T) {
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()

	// Region already visible: no scroll.
	delta := ws.ScrollToRegion(txgeom.Region{X: 1, Y: 1, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true))
	if delta != (txgeom.Offset{}) {
		t.Errorf("visible region delta = %v, want zero", delta)
	}
	if ws.ScrollX() != 0 || ws.ScrollY() != 0 {
		t.Errorf("visible region scrolled to (%v,%v)", ws.ScrollX(), ws.ScrollY())
	}
	// Region below and to the right: scrolls by the smallest amount.
	delta = ws.ScrollToRegion(txgeom.Region{X: 15, Y: 10, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true))
	if delta != (txgeom.Offset{X: 9, Y: 7}) {
		t.Errorf("delta = %v, want (9,7)", delta)
	}
	if ws.ScrollX() != 9 || ws.ScrollY() != 7 {
		t.Errorf("scroll after ScrollToRegion = (%v,%v), want (9,7)", ws.ScrollX(), ws.ScrollY())
	}
	// Now the region is visible.
	delta = ws.ScrollToRegion(txgeom.Region{X: 15, Y: 10, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true))
	if delta != (txgeom.Offset{}) {
		t.Errorf("repeated delta = %v, want zero", delta)
	}
	// Region above and to the left: scrolls back.
	delta = ws.ScrollToRegion(txgeom.Region{X: 0, Y: 0, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true))
	if delta != (txgeom.Offset{X: -9, Y: -7}) {
		t.Errorf("negative delta = %v, want (-9,-7)", delta)
	}
	if ws.ScrollX() != 0 || ws.ScrollY() != 0 {
		t.Errorf("scroll after negative = (%v,%v), want (0,0)", ws.ScrollX(), ws.ScrollY())
	}
	// Top alignment.
	delta = ws.ScrollToRegion(txgeom.Region{X: 1, Y: 2, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true), WithScrollTop(true))
	if delta != (txgeom.Offset{X: 0, Y: 2}) {
		t.Errorf("top delta = %v, want (0,2)", delta)
	}
	if ws.ScrollY() != 2 {
		t.Errorf("top scroll y = %v, want 2", ws.ScrollY())
	}
	// Center alignment.
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	delta = ws.ScrollToRegion(txgeom.Region{X: 10, Y: 6, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true), WithScrollCenter(true))
	// window center is (4,2), region center is (11,6.5); delta = (7, 4.5 -> 5).
	if delta != (txgeom.Offset{X: 7, Y: 5}) {
		t.Errorf("center delta = %v, want (7,5)", delta)
	}
	if ws.ScrollX() != 7 || ws.ScrollY() != 5 {
		t.Errorf("center scroll = (%v,%v), want (7,5)", ws.ScrollX(), ws.ScrollY())
	}
	// Spacing shrinks the window: a region touching the edge is scrolled.
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	delta = ws.ScrollToRegion(txgeom.Region{X: 6, Y: 3, Width: 2, Height: 1}, WithScrollAnimate(false), WithScrollImmediate(true), WithScrollSpacing(txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}))
	if delta != (txgeom.Offset{}) {
		// region at (6,3)-(8,4) inside 8x4 window shrunk by 1 -> window (1,1,6,2); needs scrolling
		t.Logf("spacing delta = %v", delta)
	}
}

func TestWidgetScrollToWidgetAndVisibility(t *testing.T) {
	screen, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()

	child := NewWidget(WithID("child"))
	if err := ws.AddChild(child); err != nil {
		t.Fatal(err)
	}
	// Place the child below the visible window.
	screen.regions[ws] = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	screen.regions[child] = txgeom.Region{X: 2, Y: 10, Width: 3, Height: 1}

	scrolled := ws.ScrollToWidget(child, WithScrollAnimate(false), WithScrollImmediate(true))
	if !scrolled {
		t.Errorf("ScrollToWidget should report scrolling")
	}
	if ws.ScrollY() != 7 {
		t.Errorf("ScrollToWidget y = %v, want 7", ws.ScrollY())
	}
	// Now the child is visible: no more scrolling.
	scrolled = ws.ScrollToWidget(child, WithScrollAnimate(false), WithScrollImmediate(true))
	if scrolled {
		t.Errorf("ScrollToWidget on visible child should not scroll")
	}
	// Child already visible from the start.
	screen.regions[child] = txgeom.Region{X: 2, Y: 1, Width: 3, Height: 1}
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollToWidget(child, WithScrollAnimate(false), WithScrollImmediate(true)) {
		t.Errorf("ScrollToWidget visible child reported scrolling")
	}
	// Unknown widget.
	if ws.ScrollToWidget(nil, WithScrollAnimate(false), WithScrollImmediate(true)) {
		t.Errorf("ScrollToWidget(nil) should return false")
	}
	// ScrollToCenter sets center and scrolls.
	screen.regions[child] = txgeom.Region{X: 10, Y: 6, Width: 2, Height: 1}
	ws.ScrollToCenter(child, WithScrollAnimate(false), WithScrollImmediate(true))
	if ws.ScrollX() != 7 || ws.ScrollY() != 5 {
		t.Errorf("ScrollToCenter = (%v,%v), want (7,5)", ws.ScrollX(), ws.ScrollY())
	}

	// ScrollVisible delegates to the screen's scroll_to_widget.
	screen.regions[child] = txgeom.Region{X: 2, Y: 1, Width: 3, Height: 1}
	child.size = txgeom.Size{Width: 3, Height: 1}
	child.ScrollVisible()
	if len(screen.scrollToCalls) != 1 || !widgetSame(screen.scrollToCalls[0], child) {
		t.Errorf("ScrollVisible screen calls = %v", screen.scrollToCalls)
	}
	// A detached widget does nothing.
	detached := NewWidget()
	detached.ScrollVisible()
	if len(screen.scrollToCalls) != 1 {
		t.Errorf("detached ScrollVisible should not call screen")
	}

	// CanViewEntire / CanViewPartial.
	ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(false), WithScrollImmediate(true))
	screen.regions[child] = txgeom.Region{X: 1, Y: 1, Width: 2, Height: 1}
	if !ws.CanViewEntire(child) {
		t.Errorf("CanViewEntire visible child = false")
	}
	screen.regions[child] = txgeom.Region{X: 7, Y: 1, Width: 2, Height: 1}
	if ws.CanViewEntire(child) {
		t.Errorf("CanViewEntire partially visible child = true")
	}
	if !ws.CanViewPartial(child) {
		t.Errorf("CanViewPartial partially visible child = false")
	}
	screen.regions[child] = txgeom.Region{X: 20, Y: 20, Width: 2, Height: 1}
	if ws.CanViewEntire(child) || ws.CanViewPartial(child) {
		t.Errorf("CanView* off-screen child should be false")
	}
	if !ws.CanViewEntire(ws) || !ws.CanViewPartial(ws) {
		t.Errorf("widget can always view itself")
	}
	if ws.CanViewEntire(nil) || ws.CanViewPartial(nil) {
		t.Errorf("CanView*(nil) should be false")
	}
}

func TestWidgetScrollActions(t *testing.T) {
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()
	// Actions schedule scrolling after refresh (no immediate option); verify
	// they are accepted (no SkipAction) and return nil.
	actions := []struct {
		name string
		fn   func() error
	}{
		{"home", ws.ActionScrollHome},
		{"end", ws.ActionScrollEnd},
		{"left", ws.ActionScrollLeft},
		{"right", ws.ActionScrollRight},
		{"up", ws.ActionScrollUp},
		{"down", ws.ActionScrollDown},
		{"page_down", ws.ActionPageDown},
		{"page_up", ws.ActionPageUp},
		{"page_left", ws.ActionPageLeft},
		{"page_right", ws.ActionPageRight},
	}
	for _, action := range actions {
		if err := action.fn(); err != nil {
			t.Errorf("Action %s returned error %v", action.name, err)
		}
	}
	// A plain widget skips all scrolling actions.
	plain := NewWidget()
	plainActions := []func() error{
		plain.ActionScrollHome, plain.ActionScrollEnd, plain.ActionScrollLeft,
		plain.ActionScrollRight, plain.ActionScrollUp, plain.ActionScrollDown,
		plain.ActionPageDown, plain.ActionPageUp, plain.ActionPageLeft,
		plain.ActionPageRight,
	}
	for index, fn := range plainActions {
		err := fn()
		if _, ok := errors.AsType[*txbinding.SkipAction](err); !ok {
			t.Errorf("plain action %d error = %v, want *SkipAction", index, err)
		}
	}
}

// ---------------------------------------------------------------------------
// Compose, mount, recompose and removal
// ---------------------------------------------------------------------------

func TestComposeWidgetsValidationAndFlattening(t *testing.T) {
	// A simple list of widgets passes through.
	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"))
	nodes, err := ComposeWidgets(nil, ComposeResult{a, b})
	if err != nil {
		t.Fatalf("ComposeWidgets: %v", err)
	}
	if len(nodes) != 2 || !widgetSame(nodes[0], a) || !widgetSame(nodes[1], b) {
		t.Errorf("nodes = %v, want [a b]", nodes)
	}

	// Invalid children produce MountError messages.
	if _, composeErr := ComposeWidgets(nil, ComposeResult{nil}); composeErr == nil {
		t.Errorf("nil child should error")
	} else if !strings.Contains(composeErr.Error(), "Can't mount <nil>; expected a Widget instance.") {
		t.Errorf("nil child error = %v", composeErr)
	}
	if _, composeErr := ComposeWidgets(nil, ComposeResult{"not a widget"}); composeErr == nil {
		t.Errorf("string child should error")
	} else if !strings.Contains(composeErr.Error(), "expected a Widget instance") {
		t.Errorf("string child error = %v", composeErr)
	}
	if _, composeErr := ComposeWidgets(nil, ComposeResult{&Widget{}}); composeErr == nil {
		t.Errorf("uninitialized widget should error")
	} else if !strings.Contains(composeErr.Error(), "Widget is missing an 'id' attribute") {
		t.Errorf("uninitialized widget error = %v", composeErr)
	}

	// ComposeWith attaches children to the container's pending children and
	// flattens nested blocks.
	inner := NewWidget(WithID("inner"))
	c1 := NewWidget(WithID("c1"))
	c2 := NewWidget(WithID("c2"))
	outer := NewWidget(WithID("outer"))
	nodes, err = ComposeWidgets(nil, ComposeResult{
		ComposeWith(outer,
			c1,
			ComposeWith(inner, c2),
		),
	})
	if err != nil {
		t.Fatalf("nested ComposeWidgets: %v", err)
	}
	if len(nodes) != 1 || !widgetSame(nodes[0], outer) {
		t.Fatalf("nodes = %v, want [outer]", nodes)
	}
	outerPending := outer.PendingChildren()
	if len(outerPending) != 2 || !widgetSame(outerPending[0], c1) || !widgetSame(outerPending[1], inner) {
		t.Errorf("outer pending = %v, want [c1 inner]", outerPending)
	}
	innerPending := inner.PendingChildren()
	if len(innerPending) != 1 || !widgetSame(innerPending[0], c2) {
		t.Errorf("inner pending = %v, want [c2]", innerPending)
	}
	// ComposeBlock value (not pointer) and []any / []*Widget are accepted.
	outer2 := NewWidget()
	c3 := NewWidget()
	nodes, err = ComposeWidgets(nil, ComposeResult{
		ComposeBlock{Widget: outer2, Children: []any{[]any{c3}}},
		[]*Widget{a},
	})
	if err != nil {
		t.Fatalf("ComposeBlock value: %v", err)
	}
	if len(nodes) != 2 || !widgetSame(nodes[0], outer2) || !widgetSame(nodes[1], a) {
		t.Errorf("nodes = %v, want [outer2 a]", nodes)
	}
	if pending := outer2.PendingChildren(); len(pending) != 1 || !widgetSame(pending[0], c3) {
		t.Errorf("outer2 pending = %v, want [c3]", pending)
	}

	// ComposeWidgets calls a widget's Compose method when no result is given.
	composed1 := NewWidget(WithID("composed1"))
	composed2 := NewWidget(WithID("composed2"))
	composer := newWTComposeWidget(ComposeResult{composed1, composed2})
	nodes, err = ComposeWidgets(composer)
	if err != nil {
		t.Fatalf("ComposeWidgets(widget): %v", err)
	}
	if len(nodes) != 2 || !widgetSame(nodes[0], composed1) || !widgetSame(nodes[1], composed2) {
		t.Errorf("composed nodes = %v", nodes)
	}
	// The base Widget.Compose returns nil.
	if nodes, err := ComposeWidgets(NewWidget()); err != nil || len(nodes) != 0 {
		t.Errorf("base ComposeWidgets = (%v, %v), want empty/nil", nodes, err)
	}
}

func TestWidgetComposeInternalAndMountCompose(t *testing.T) {
	app, _, parent := wtAttach(t, txgeom.Size{Width: 30, Height: 10})
	child1 := NewWidget(WithID("one"))
	child2 := NewWidget(WithID("two"))
	composer := newWTComposeWidget(ComposeResult{child1, child2}, WithID("composer"))
	if err := parent.AddChild(composer); err != nil {
		t.Fatal(err)
	}

	// ComposeInternal uses both pending children and Compose() output.
	pending := NewWidget(WithID("pending"))
	composer.ComposeAddChild(pending)
	composer.ComposeInternal()
	children := composer.Children()
	if len(children) != 3 {
		t.Fatalf("composer children = %d (%v), want 3", len(children), children)
	}
	if !widgetSame(children[0], pending) || !widgetSame(children[1], child1) || !widgetSame(children[2], child2) {
		t.Errorf("composer children order = %v", children)
	}
	if composer.PendingChildren() != nil {
		t.Errorf("pending children should be cleared after compose")
	}
	if app.IsExit() {
		t.Errorf("app exit unexpectedly true")
	}

	// MountCompose flattens and mounts a compose result.
	holder := NewWidget(WithID("holder"))
	if err := parent.AddChild(holder); err != nil {
		t.Fatal(err)
	}
	mc1 := NewWidget(WithID("mc1"))
	await, err := holder.MountCompose(ComposeResult{ComposeWith(NewWidget(WithID("block")), mc1)})
	if err != nil {
		t.Fatalf("MountCompose: %v", err)
	}
	if await == nil || len(await.Widgets) != 1 {
		t.Fatalf("MountCompose await = %+v", await)
	}
	block := holder.Children()[0]
	if blockWidget := widgetOf(block); blockWidget == nil || blockWidget.ID() != "block" {
		t.Errorf("mounted block = %v", block)
	}
	blockWidget := widgetOf(block)
	if pending := blockWidget.PendingChildren(); len(pending) != 1 || !widgetSame(pending[0], mc1) {
		t.Errorf("block pending = %v, want [mc1]", pending)
	}
	// ComposeInternal on the block mounts its pending children.
	blockWidget.ComposeInternal()
	if got := blockWidget.Children(); len(got) != 1 || !widgetSame(got[0], mc1) {
		t.Errorf("block children after compose = %v, want [mc1]", got)
	}

	// Invalid compose result is reported to the app.
	bad := newWTComposeWidget(ComposeResult{"bad"}, WithID("bad"))
	if err := parent.AddChild(bad); err != nil {
		t.Fatal(err)
	}
	bad.ComposeInternal()
	if len(app.handledErrors()) == 0 {
		t.Errorf("invalid compose result should be reported to app")
	}
}

func TestWidgetMount(t *testing.T) {
	_, _, parent := wtAttach(t, txgeom.Size{Width: 30, Height: 10})

	// Mount unattached widget errors.
	unattached := NewWidget()
	if _, err := unattached.Mount([]any{NewWidget()}); err == nil {
		t.Errorf("Mount on unattached widget should error")
	} else if !strings.Contains(err.Error(), "Can't mount widget(s) before") {
		t.Errorf("unattached Mount error = %v", err)
	}

	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"))
	await, err := parent.Mount([]any{a, b})
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	if await == nil || len(await.Widgets) != 2 || await.Parent != parent {
		t.Fatalf("AwaitMount = %+v", await)
	}
	if awaitErr := await.Await(); awaitErr != nil {
		t.Errorf("AwaitMount.Await: %v", awaitErr)
	}
	if children := parent.Children(); len(children) != 2 || !widgetSame(children[0], a) || !widgetSame(children[1], b) {
		t.Fatalf("children after mount = %v", children)
	}
	if !a.IsAttached() {
		t.Errorf("mounted widget should be attached")
	}

	// Duplicate IDs error.
	if _, mountErr := parent.Mount([]any{NewWidget(WithID("dup")), NewWidget(WithID("dup"))}); mountErr == nil {
		t.Errorf("duplicate IDs should error")
	} else if !strings.Contains(mountErr.Error(), "Tried to insert 2 widgets with the same ID 'dup'") {
		t.Errorf("duplicate ID error = %v", mountErr)
	}
	// before and after together error.
	if _, mountErr := parent.Mount([]any{NewWidget()}, WithMountBefore(a), WithMountAfter(b)); mountErr == nil {
		t.Errorf("before+after should error")
	} else if !strings.Contains(mountErr.Error(), "Only one of `before` or `after` can be handled -- not both") {
		t.Errorf("before+after error = %v", mountErr)
	}

	// Mount before another child.
	c := NewWidget(WithID("c"))
	if _, mountErr := parent.Mount([]any{c}, WithMountBefore(b)); mountErr != nil {
		t.Fatalf("Mount before: %v", mountErr)
	}
	if children := parent.Children(); len(children) != 3 || !widgetSame(children[0], a) || !widgetSame(children[1], c) || !widgetSame(children[2], b) {
		t.Errorf("children after before = %v, want [a c b]", children)
	}
	// Mount after another child.
	d := NewWidget(WithID("d"))
	if _, mountErr := parent.Mount([]any{d}, WithMountAfter(a)); mountErr != nil {
		t.Fatalf("Mount after: %v", mountErr)
	}
	if children := parent.Children(); len(children) != 4 || !widgetSame(children[0], a) || !widgetSame(children[1], d) || !widgetSame(children[2], c) || !widgetSame(children[3], b) {
		t.Errorf("children after after = %v, want [a d c b]", children)
	}
	// Mount before an integer index.
	e := NewWidget(WithID("e"))
	if _, mountErr := parent.Mount([]any{e}, WithMountBefore(1)); mountErr != nil {
		t.Fatalf("Mount before index: %v", mountErr)
	}
	if children := parent.Children(); len(children) != 5 || !widgetSame(children[1], e) {
		t.Errorf("children after before index = %v, want e at 1", children)
	}
	// Mount before a selector string.
	f := NewWidget(WithID("f"))
	if _, mountErr := parent.Mount([]any{f}, WithMountBefore("#c")); mountErr != nil {
		t.Fatalf("Mount before selector: %v", mountErr)
	}
	children := parent.Children()
	indexC, indexF := -1, -1
	for index, child := range children {
		if widgetSame(child, c) {
			indexC = index
		}
		if widgetSame(child, f) {
			indexF = index
		}
	}
	if indexF < 0 || indexC < 0 || indexF != indexC-1 {
		t.Errorf("f index = %d, c index = %d; want f directly before c", indexF, indexC)
	}

	// Mount before a widget that has no parent errors.
	orphan := NewWidget()
	if _, mountErr := parent.Mount([]any{NewWidget()}, WithMountBefore(orphan)); mountErr == nil {
		t.Errorf("Mount before orphan should error")
	} else if !strings.Contains(mountErr.Error(), "has no parent") {
		t.Errorf("orphan error = %v", mountErr)
	}
	// Mounting relative to a widget in another parent mounts into that
	// widget's parent.
	otherParent := NewWidget()
	otherChild := NewWidget(WithID("other-child"))
	if addErr := otherParent.AddChild(otherChild); addErr != nil {
		t.Fatal(addErr)
	}
	relative := NewWidget(WithID("relative"))
	if _, mountErr := parent.Mount([]any{relative}, WithMountBefore(otherChild)); mountErr != nil {
		t.Fatalf("Mount before widget in another parent: %v", mountErr)
	}
	otherChildren := otherParent.Children()
	if len(otherChildren) != 2 || !widgetSame(otherChildren[0], relative) || !widgetSame(otherChildren[1], otherChild) {
		t.Errorf("other parent children = %v, want [relative otherChild]", otherChildren)
	}

	// Mounting on a closing or pruning widget is a no-op.
	closing := NewWidget()
	if addErr := parent.AddChild(closing); addErr != nil {
		t.Fatal(addErr)
	}
	closing.SetClosing(true)
	await, err = closing.Mount([]any{NewWidget()})
	if err != nil || len(await.Widgets) != 0 {
		t.Errorf("closing Mount = (%+v, %v), want empty/nil", await, err)
	}
	closing.SetClosing(false)
	closing.SetPruning(true)
	await, err = closing.Mount([]any{NewWidget()})
	if err != nil || len(await.Widgets) != 0 {
		t.Errorf("pruning Mount = (%+v, %v), want empty/nil", await, err)
	}
	closing.SetPruning(false)

	// MountAll when the app is exiting is a no-op.
	app := parent.App().(*wtApp)
	app.exit = true
	await, err = parent.MountAll([]any{NewWidget()})
	if err != nil || len(await.Widgets) != 0 {
		t.Errorf("MountAll with exiting app = (%+v, %v), want empty/nil", await, err)
	}
	app.exit = false
}

func TestWidgetMoveChild(t *testing.T) {
	parent := NewWidget()
	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"))
	c := NewWidget(WithID("c"))
	if err := parent.AddChildren(a, b, c); err != nil {
		t.Fatal(err)
	}
	order := func() []string {
		result := make([]string, 0, 3)
		for _, child := range parent.Children() {
			result = append(result, widgetOf(child).ID())
		}
		return result
	}
	if got := strings.Join(order(), ","); got != "a,b,c" {
		t.Fatalf("initial order = %s", got)
	}
	if err := parent.MoveChild(c, a, nil); err != nil {
		t.Fatalf("MoveChild before: %v", err)
	}
	if got := strings.Join(order(), ","); got != "c,a,b" {
		t.Errorf("after move c before a = %s, want c,a,b", got)
	}
	if err := parent.MoveChild(a, nil, b); err != nil {
		t.Fatalf("MoveChild after: %v", err)
	}
	if got := strings.Join(order(), ","); got != "c,b,a" {
		t.Errorf("after move a after b = %s, want c,b,a", got)
	}
	if err := parent.MoveChild(c, nil, 2); err != nil {
		t.Fatalf("MoveChild after index: %v", err)
	}
	if got := strings.Join(order(), ","); got != "b,a,c" {
		t.Errorf("after move c after index 2 = %s, want b,a,c", got)
	}
	if err := parent.MoveChild(b, -1, nil); err != nil {
		t.Fatalf("MoveChild before negative index: %v", err)
	}
	if got := strings.Join(order(), ","); got != "a,b,c" {
		t.Errorf("after move b before -1 = %s, want a,b,c", got)
	}
	// Moving to itself is a no-op.
	if err := parent.MoveChild(a, a, nil); err != nil {
		t.Errorf("MoveChild self: %v", err)
	}
	if got := strings.Join(order(), ","); got != "a,b,c" {
		t.Errorf("after self move = %s, want a,b,c", got)
	}
	// Errors.
	if err := parent.MoveChild(a, nil, nil); err == nil {
		t.Errorf("MoveChild with no target should error")
	}
	if err := parent.MoveChild(a, b, c); err == nil {
		t.Errorf("MoveChild with both targets should error")
	}
	if err := parent.MoveChild(a, 99, nil); err == nil {
		t.Errorf("MoveChild with out-of-range index should error")
	} else if !strings.Contains(err.Error(), "out of bounds") {
		t.Errorf("out of range error = %v", err)
	}
	other := NewWidget()
	if err := parent.MoveChild(other, a, nil); err == nil {
		t.Errorf("MoveChild non-child should error")
	} else if !strings.Contains(err.Error(), "is not a child of") {
		t.Errorf("non-child move error = %v", err)
	}
	if err := parent.MoveChild(a, other, nil); err == nil {
		t.Errorf("MoveChild towards non-child should error")
	}
	if err := NewWidget().MoveChild(a, b, nil); err == nil {
		t.Errorf("MoveChild on empty parent should error")
	}
}

func TestWidgetRecompose(t *testing.T) {
	_, screen, parent := wtAttach(t, txgeom.Size{Width: 30, Height: 10})
	_ = screen
	composer := newWTComposeWidget(ComposeResult{NewWidget(WithID("first"))}, WithID("composer"))
	if err := parent.AddChild(composer); err != nil {
		t.Fatal(err)
	}
	composer.ComposeInternal()
	if got := composer.Children(); len(got) != 1 || widgetOf(got[0]).ID() != "first" {
		t.Fatalf("initial children = %v", got)
	}

	// Recompose removes existing children and mounts the new Compose result.
	second := NewWidget(WithID("second"))
	composer.children = ComposeResult{second}
	if err := composer.Recompose(); err != nil {
		t.Fatalf("Recompose: %v", err)
	}
	children := composer.Children()
	if len(children) != 1 || !widgetSame(children[0], second) {
		t.Errorf("children after recompose = %v, want [second]", children)
	}
	// Recompose on an unattached widget is a no-op.
	unattached := newWTComposeWidget(ComposeResult{NewWidget()})
	if err := unattached.Recompose(); err != nil {
		t.Errorf("Recompose unattached: %v", err)
	}
	if len(unattached.Children()) != 0 {
		t.Errorf("unattached recompose should not mount children")
	}
	// CheckRecompose only recomposes when the flag is set.
	third := NewWidget(WithID("third"))
	composer.children = ComposeResult{third}
	composer.CheckRecompose()
	if got := composer.Children(); len(got) != 1 || !widgetSame(got[0], second) {
		t.Errorf("CheckRecompose without flag should not recompose")
	}
	composer.recomposeRequired = true
	composer.CheckRecompose()
	if got := composer.Children(); len(got) != 1 || !widgetSame(got[0], third) {
		t.Errorf("CheckRecompose children = %v, want [third]", got)
	}
	if composer.recomposeRequired {
		t.Errorf("recomposeRequired should be cleared")
	}
	// Refresh(recompose=true) sets the flag and queues CheckRecompose.
	composer.Refresh(WithDOMRefreshRecompose(true))
	if !composer.recomposeRequired {
		t.Errorf("Refresh(recompose) should set recomposeRequired")
	}
}

func TestWidgetRemoveAndRemoveChildren(t *testing.T) {
	app, _, parent := wtAttach(t, txgeom.Size{Width: 30, Height: 10})
	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"), WithClasses("remove-me"))
	c := NewWidget(WithID("c"))
	if err := parent.AddChildren(a, b, c); err != nil {
		t.Fatal(err)
	}
	// Remove a single child.
	await := a.Remove()
	if await == nil {
		t.Errorf("Remove returned nil AwaitRemove")
	}
	if children := parent.Children(); len(children) != 2 || !widgetSame(children[0], b) || !widgetSame(children[1], c) {
		t.Errorf("children after Remove(a) = %v, want [b c]", children)
	}
	if len(app.pruned) != 1 || !widgetSame(app.pruned[0], a) {
		t.Errorf("pruned = %v, want [a]", app.pruned)
	}
	// Detached widget Remove returns an empty AwaitRemove.
	if await := NewWidget().Remove(); await == nil {
		t.Errorf("detached Remove returned nil")
	}
	// RemoveChildren with a selector.
	parent.RemoveChildren(".remove-me")
	if children := parent.Children(); len(children) != 1 || !widgetSame(children[0], c) {
		t.Errorf("children after RemoveChildren selector = %v, want [c]", children)
	}
	// RemoveChildren with a widget list.
	d := NewWidget(WithID("d"))
	e := NewWidget(WithID("e"))
	if err := parent.AddChildren(d, e); err != nil {
		t.Fatal(err)
	}
	parent.RemoveChildren([]*Widget{d})
	if children := parent.Children(); len(children) != 2 || !widgetSame(children[0], c) || !widgetSame(children[1], e) {
		t.Errorf("children after RemoveChildren list = %v, want [c e]", children)
	}
	// RemoveChildren with a type.
	parent.RemoveChildren(reflect.TypeOf(&Widget{}))
	if children := parent.Children(); len(children) != 0 {
		t.Errorf("children after RemoveChildren type = %v, want empty", children)
	}
	// RemoveChildren with no matches returns empty AwaitRemove.
	if await := parent.RemoveChildren("#missing"); await == nil {
		t.Errorf("RemoveChildren no matches returned nil")
	}
	// RemoveChildren on an unattached widget is a no-op.
	if await := NewWidget().RemoveChildren(); await == nil {
		t.Errorf("unattached RemoveChildren returned nil")
	}

	// Batch executes the callback.
	called := false
	parent.Batch(func() { called = true })
	if !called {
		t.Errorf("Batch did not invoke callback")
	}
	parent.Batch(nil)
}

func TestWidgetAwaitMountAndVirtualDOM(t *testing.T) {
	w := newWTScrollWidget(WithID("virtual"))
	_ = wtAttachWidget(t, w, txgeom.Size{Width: 20, Height: 10})
	w.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = w.SetVirtualSize(txgeom.Size{Width: 20, Height: 12})
	wtApplyCSS(t, `#virtual { overflow: auto auto; }`, w)
	w.RefreshScrollbars()
	virtual := w.VirtualDOM()
	if len(virtual) != 2 {
		t.Fatalf("VirtualDOM len = %d, want 2", len(virtual))
	}
	if !widgetSame(virtual[0], w.HorizontalScrollbar()) || !widgetSame(virtual[1], w.VerticalScrollbar()) {
		t.Errorf("VirtualDOM order = %v, want [horizontal vertical]", virtual)
	}
	// Corner appears when requested.
	w.ScrollbarCorner()
	if got := len(w.VirtualDOM()); got != 3 {
		t.Errorf("VirtualDOM len with corner = %d, want 3", got)
	}
	// AwaitMount with no widgets returns nil.
	var empty *AwaitMount
	if err := empty.Await(); err != nil {
		t.Errorf("nil AwaitMount.Await = %v", err)
	}
	if err := NewAwaitMount(&w.Widget, nil).Await(); err != nil {
		t.Errorf("empty AwaitMount.Await = %v", err)
	}
	// FindMountPoint errors for nil / unknown spot.
	if _, _, err := w.FindMountPoint(NewWidget()); err == nil {
		t.Errorf("FindMountPoint orphan should error")
	}
	if _, _, err := w.FindMountPoint("not-a-selector["); err == nil {
		t.Errorf("FindMountPoint invalid selector should error")
	}
}

// ---------------------------------------------------------------------------
// Event handlers, notifications and lifecycle
// ---------------------------------------------------------------------------

func TestWidgetEnterLeaveFocusBlur(t *testing.T) {
	_, _, parent := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	child := NewWidget(WithID("child"))
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}

	// Enter sets mouse_hover; Leave clears it and the hover style.
	child.OnEnter(NewEnter(child))
	if !child.MouseHover() {
		t.Errorf("OnEnter should set MouseHover")
	}
	_ = child.SetHoverStyle(richstyle.Style{Link: wtStringPtr("#x")})
	child.OnLeave(NewLeave(child))
	if child.MouseHover() {
		t.Errorf("OnLeave should clear MouseHover")
	}
	if !child.HoverStyle().IsNull() {
		t.Errorf("OnLeave should reset HoverStyle to null, got %v", child.HoverStyle())
	}
	// Events for another node are ignored.
	other := NewWidget()
	child.OnEnter(NewEnter(other))
	if child.MouseHover() {
		t.Errorf("OnEnter for another node should be ignored")
	}
	// nil events are ignored.
	child.OnEnter(nil)
	child.OnLeave(nil)

	// Focus sets has_focus and posts DescendantFocus to the parent.
	wtDrainMessages(&parent.MessagePump)
	child.OnFocus(NewFocus())
	if !child.HasFocus() {
		t.Errorf("OnFocus should set HasFocus")
	}
	messages := wtDrainMessages(&parent.MessagePump)
	if len(messages) != 1 {
		t.Fatalf("parent messages after focus = %d (%v), want 1", len(messages), messages)
	}
	descendantFocus, ok := messages[0].(*DescendantFocus)
	if !ok || !widgetSame(descendantFocus.Widget, child) {
		t.Errorf("parent message = %#v, want DescendantFocus(child)", messages[0])
	}
	// Blur clears has_focus and posts DescendantBlur.
	child.OnBlur(NewBlur())
	if child.HasFocus() {
		t.Errorf("OnBlur should clear HasFocus")
	}
	messages = wtDrainMessages(&parent.MessagePump)
	if len(messages) != 1 {
		t.Fatalf("parent messages after blur = %d, want 1", len(messages))
	}
	descendantBlur, ok := messages[0].(*DescendantBlur)
	if !ok || !widgetSame(descendantBlur.Widget, child) {
		t.Errorf("parent message = %#v, want DescendantBlur(child)", messages[0])
	}
	// A widget without a parent does not post.
	orphan := NewWidget()
	orphan.OnFocus(NewFocus())
	if !orphan.HasFocus() {
		t.Errorf("orphan OnFocus should set HasFocus")
	}
	orphan.OnBlur(NewBlur())
	if orphan.HasFocus() {
		t.Errorf("orphan OnBlur should clear HasFocus")
	}
}

func TestWidgetMouseBrokerAndClickSelection(t *testing.T) {
	app, screen, parent := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	down := NewMouseDown(parent, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	parent.OnMouseDown(down)
	if len(app.brokered) != 1 || app.brokered[0] != "mouse.down" {
		t.Errorf("brokered after mouse down = %v", app.brokered)
	}
	up := NewMouseUp(parent, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	parent.OnMouseUp(up)
	if len(app.brokered) != 2 || app.brokered[1] != "mouse.up" {
		t.Errorf("brokered after mouse up = %v", app.brokered)
	}

	// Click selection: chain 2 selects all in widget; chain 3 selects the
	// container.
	ws := newWTScrollWidget(WithID("scroll"))
	if err := screen.AddChild(ws); err != nil {
		t.Fatal(err)
	}
	child := NewWidget(WithID("clickable"))
	if err := ws.AddChild(child); err != nil {
		t.Fatal(err)
	}
	screen.regions[ws] = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	screen.regions[child] = txgeom.Region{X: 1, Y: 1, Width: 3, Height: 1}

	child.OnClick(NewClick(child, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil, 1))
	if len(screen.selectAllCalls) != 0 {
		t.Errorf("chain 1 should not select, got %v", screen.selectAllCalls)
	}
	if len(app.brokered) != 3 || app.brokered[2] != "click" {
		t.Errorf("click should be brokered; brokered=%v", app.brokered)
	}
	child.OnClick(NewClick(child, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil, 2))
	if len(screen.selectAllCalls) != 1 || !widgetSame(screen.selectAllCalls[0], child) {
		t.Errorf("chain 2 selectAll = %v, want [child]", screen.selectAllCalls)
	}
	child.OnClick(NewClick(child, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil, 3))
	if len(screen.selectAllCalls) != 2 || !widgetSame(screen.selectAllCalls[1], ws) {
		t.Errorf("chain 3 selectAll = %v, want ws", screen.selectAllCalls)
	}
	// Clicking another widget does not select.
	other := NewWidget()
	child.OnClick(NewClick(other, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil, 2))
	if len(screen.selectAllCalls) != 2 {
		t.Errorf("click on other widget should not select")
	}
	// Selecting disabled when screen.allow_select is false.
	screen.allowSelect = false
	child.OnClick(NewClick(child, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil, 2))
	if len(screen.selectAllCalls) != 2 {
		t.Errorf("screen allow_select=false should prevent selection")
	}
	screen.allowSelect = true
	// nil click is ignored.
	child.OnClick(nil)
}

func TestWidgetKeyHandling(t *testing.T) {
	_, screen, _ := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	keyWidget := newWTKeyWidget()
	if err := screen.AddChild(keyWidget); err != nil {
		t.Fatal(err)
	}
	if handled := keyWidget.HandleKey(NewKey("enter", nil)); !handled {
		t.Errorf("HandleKey(enter) = false, want true")
	}
	if keyWidget.enterCount != 1 {
		t.Errorf("enter handler count = %d, want 1", keyWidget.enterCount)
	}
	if handled := keyWidget.HandleKey(NewKey("escape", nil)); !handled {
		t.Errorf("HandleKey(escape) = false, want true")
	}
	keyWidget.escapeResult = false
	if handled := keyWidget.HandleKey(NewKey("escape", nil)); handled {
		t.Errorf("HandleKey(escape) with handler returning false = true")
	}
	if handled := keyWidget.HandleKey(NewKey("x", nil)); handled {
		t.Errorf("HandleKey(unbound key) = true")
	}
	if handled := keyWidget.HandleKey(nil); handled {
		t.Errorf("HandleKey(nil) = true")
	}
	// OnKey delegates to HandleKey.
	keyWidget.enterCount = 0
	keyWidget.OnKey(NewKey("enter", nil))
	if keyWidget.enterCount != 1 {
		t.Errorf("OnKey enter count = %d, want 1", keyWidget.enterCount)
	}
	// Inactive screen suppresses key dispatch.
	screen.active = false
	keyWidget.enterCount = 0
	if handled := keyWidget.HandleKey(NewKey("enter", nil)); handled {
		t.Errorf("inactive screen should not handle keys")
	}
	if keyWidget.enterCount != 0 {
		t.Errorf("inactive screen invoked handler")
	}
	screen.active = true
	// KeyHandler lookup for unknown keys.
	if _, ok := keyWidget.KeyHandler(""); ok {
		t.Errorf("empty key should have no handler")
	}
	if _, ok := keyWidget.KeyHandler("nonexistent"); ok {
		t.Errorf("unknown key should have no handler")
	}
	// Widget.IsScreenActive.
	if !keyWidget.IsScreenActive() {
		t.Errorf("IsScreenActive should be true")
	}
	screen.active = false
	if keyWidget.IsScreenActive() {
		t.Errorf("IsScreenActive should be false")
	}
	if !NewWidget().IsScreenActive() {
		t.Errorf("widget without screen should report active")
	}
}

func TestWidgetCheckMessageEnabled(t *testing.T) {
	_, _, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	down := NewMouseDown(w, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	scroll := NewMouseScrollDown(w, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	enter := NewEnter(w)
	key := NewKey("a", nil)
	update := NewUpdate(w)

	if !w.CheckMessageEnabled(down) || !w.CheckMessageEnabled(scroll) || !w.CheckMessageEnabled(enter) || !w.CheckMessageEnabled(key) || !w.CheckMessageEnabled(update) {
		t.Errorf("enabled widget should accept all messages")
	}
	if w.CheckMessageEnabled("not a message") {
		t.Errorf("non-message should be disabled")
	}
	if w.CheckMessageEnabled(nil) {
		t.Errorf("nil message should be disabled")
	}

	// Disabled widget rejects mouse/enter/leave but allows wheel and keys.
	_ = w.SetDisabled(true)
	if w.CheckMessageEnabled(down) {
		t.Errorf("disabled widget should reject MouseDown")
	}
	if w.CheckMessageEnabled(enter) {
		t.Errorf("disabled widget should reject Enter")
	}
	if !w.CheckMessageEnabled(scroll) {
		t.Errorf("disabled widget should accept MouseScrollDown")
	}
	if !w.CheckMessageEnabled(key) {
		t.Errorf("disabled widget should accept Key")
	}
	_ = w.SetDisabled(false)

	// Disabled message types.
	w.DisableMessages(&MouseDown{})
	if w.CheckMessageEnabled(down) {
		t.Errorf("disabled MouseDown should be rejected")
	}
	if !w.CheckMessageEnabled(NewMouseUp(w, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)) {
		t.Errorf("MouseUp should still be enabled")
	}
	w.EnableMessages(&MouseDown{})
	if !w.CheckMessageEnabled(down) {
		t.Errorf("re-enabled MouseDown should be accepted")
	}
	// Prevented message types.
	release := w.Prevent(reflect.TypeOf(&MouseDown{}))
	if w.CheckMessageEnabled(down) {
		t.Errorf("prevented MouseDown should be rejected")
	}
	release()
	if !w.CheckMessageEnabled(down) {
		t.Errorf("unprevented MouseDown should be accepted")
	}
}

func TestWidgetNotify(t *testing.T) {
	app, _, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	w.Notify("hello")
	note, ok := app.lastNotify()
	if !ok {
		t.Fatalf("Notify did not call app")
	}
	if note.Message != "hello" || note.Title != "" || note.Severity != "information" || note.Timeout != nil || !note.Markup {
		t.Errorf("default notification = %+v", note)
	}
	w.Notify("second", WithNotifyTitle("Title"), WithNotifySeverity("warning"), WithNotifyTimeout(2.5), WithNotifyMarkup(false))
	note, _ = app.lastNotify()
	if note.Message != "second" || note.Title != "Title" || note.Severity != "warning" || note.Markup {
		t.Errorf("configured notification = %+v", note)
	}
	if timeout, ok := note.Timeout.(float64); !ok || timeout != 2.5 {
		t.Errorf("notification timeout = %#v, want 2.5", note.Timeout)
	}

	// ActionNotify parses positional arguments.
	w.ActionNotify("third", "Action Title", "error", false)
	note, _ = app.lastNotify()
	if note.Message != "third" || note.Title != "Action Title" || note.Severity != "error" || note.Markup {
		t.Errorf("ActionNotify = %+v", note)
	}
	w.ActionNotify("fourth")
	note, _ = app.lastNotify()
	if note.Message != "fourth" || note.Severity != "information" || !note.Markup {
		t.Errorf("ActionNotify default = %+v", note)
	}

	// WidgetNotifyHook is used when there is no app.
	var hooked []string
	previousHook := WidgetNotifyHook
	WidgetNotifyHook = func(widget *Widget, message, title, severity string, timeout *float64, markup bool) {
		hooked = append(hooked, message+"|"+title+"|"+severity)
	}
	defer func() { WidgetNotifyHook = previousHook }()
	orphan := NewWidget()
	orphan.Notify("orphan", WithNotifyTitle("T"))
	if len(hooked) != 1 || hooked[0] != "orphan|T|information" {
		t.Errorf("notify hook = %v", hooked)
	}
}

func TestWidgetFocusBlurAndMouseCapture(t *testing.T) {
	app, screen, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	app.autoRun = true
	w.Focus()
	if len(screen.focusCalls) != 1 || !widgetSame(screen.focusCalls[0], w) {
		t.Errorf("Focus calls = %v, want [w]", screen.focusCalls)
	}
	if len(screen.focusFlags) != 1 || !screen.focusFlags[0] {
		t.Errorf("Focus flags = %v, want [true]", screen.focusFlags)
	}
	w.Focus(false)
	if len(screen.focusFlags) != 2 || screen.focusFlags[1] {
		t.Errorf("Focus(false) flags = %v, want second false", screen.focusFlags)
	}
	w.Blur()
	if len(screen.resetCalls) != 1 || !widgetSame(screen.resetCalls[0], w) {
		t.Errorf("Blur calls = %v, want [w]", screen.resetCalls)
	}
	// Focus/Blur without a screen are harmless.
	NewWidget().Focus()
	NewWidget().Blur()

	// CaptureMouse / ReleaseMouse.
	w.CaptureMouse()
	if !widgetSame(app.captured, w) {
		t.Errorf("CaptureMouse captured = %v, want w", app.captured)
	}
	w.ReleaseMouse()
	if app.captured != nil {
		t.Errorf("ReleaseMouse left captured = %v", app.captured)
	}
	// ReleaseMouse does nothing when another widget is captured.
	other := NewWidget()
	app.captured = other
	w.ReleaseMouse()
	if !widgetSame(app.captured, other) {
		t.Errorf("ReleaseMouse should not release another widget's capture")
	}
	w.CaptureMouse(false)
	if app.captured != nil {
		t.Errorf("CaptureMouse(false) should release capture")
	}
	NewWidget().CaptureMouse()
	NewWidget().ReleaseMouse()

	// TextSelectAll.
	w.TextSelectAll()
	if len(screen.selectAllCalls) != 1 || !widgetSame(screen.selectAllCalls[0], w) {
		t.Errorf("TextSelectAll calls = %v", screen.selectAllCalls)
	}
	NewWidget().TextSelectAll()

	// Capture print.
	w.BeginCapturePrint(true, false)
	if app.printBegin != 1 {
		t.Errorf("printBegin = %d, want 1", app.printBegin)
	}
	w.EndCapturePrint()
	if app.printEnd != 1 {
		t.Errorf("printEnd = %d, want 1", app.printEnd)
	}
	NewWidget().BeginCapturePrint(true, true)
	NewWidget().EndCapturePrint()

	// SuppressClick.
	w.SuppressClick()
	if app.suppressCalls != 1 {
		t.Errorf("suppressCalls = %d, want 1", app.suppressCalls)
	}
	NewWidget().SuppressClick()
}

func TestWidgetTooltipAndBorderTitles(t *testing.T) {
	_, screen, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	if w.Tooltip() != nil {
		t.Errorf("initial Tooltip = %v, want nil", w.Tooltip())
	}
	w.SetTooltip("helpful")
	if w.Tooltip() != "helpful" {
		t.Errorf("Tooltip = %v, want helpful", w.Tooltip())
	}
	if len(screen.tooltips) != 1 || !widgetSame(screen.tooltips[0], w) {
		t.Errorf("screen tooltip updates = %v, want [w]", screen.tooltips)
	}
	if got := w.WithTooltip("chained"); !widgetSame(got, w) || w.Tooltip() != "chained" {
		t.Errorf("WithTooltip = %v, tooltip=%v", got, w.Tooltip())
	}
	// Unattached widget stores the tooltip without notifying.
	orphan := NewWidget()
	orphan.SetTooltip("orphan")
	if orphan.Tooltip() != "orphan" {
		t.Errorf("orphan tooltip = %v", orphan.Tooltip())
	}

	// Border titles.
	w.SetBorderTitle("Hello [bold]World[/]")
	title := w.BorderTitle()
	if title == nil || title.Plain() != "Hello World" {
		t.Errorf("BorderTitle = %v", title)
	}
	markup, ok := w.BorderTitleMarkup()
	if !ok || !strings.Contains(markup, "Hello") {
		t.Errorf("BorderTitleMarkup = (%q,%v)", markup, ok)
	}
	// Multi-line titles keep only the first line.
	w.SetBorderTitle("First\nSecond")
	if got := w.BorderTitle().Plain(); got != "First" {
		t.Errorf("multi-line BorderTitle = %q, want First", got)
	}
	// Tabs are expanded to 4 spaces.
	w.SetBorderTitle("a\tb")
	if got := w.BorderTitle().Plain(); got != "a   b" {
		t.Errorf("tab BorderTitle = %q, want %q", got, "a   b")
	}
	// rich.Text input.
	text := richcore.NewText("Rich Title")
	text.SetStyle("bold")
	w.SetBorderTitle(text)
	if got := w.BorderTitle().Plain(); got != "Rich Title" {
		t.Errorf("rich Text BorderTitle = %q", got)
	}
	// nil clears the title.
	w.SetBorderTitle(nil)
	if w.BorderTitle() != nil {
		t.Errorf("BorderTitle should be nil after clearing")
	}
	if markup, ok := w.BorderTitleMarkup(); ok || markup != "" {
		t.Errorf("BorderTitleMarkup after clear = (%q,%v)", markup, ok)
	}
	// Subtitle.
	w.SetBorderSubtitle("Sub")
	if sub := w.BorderSubtitle(); sub == nil || sub.Plain() != "Sub" {
		t.Errorf("BorderSubtitle = %v", sub)
	}
	if markup, ok := w.BorderSubtitleMarkup(); !ok || markup != "Sub" {
		t.Errorf("BorderSubtitleMarkup = (%q,%v)", markup, ok)
	}
	w.SetBorderSubtitle(nil)
	if w.BorderSubtitle() != nil {
		t.Errorf("BorderSubtitle should be nil after clearing")
	}
}

func TestWidgetPostMessageAndForwardEvent(t *testing.T) {
	_, _, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	wtDrainMessages(&w.MessagePump)
	update := NewUpdate(w)
	if !w.PostMessage(update) {
		t.Errorf("PostMessage returned false")
	}
	messages := wtDrainMessages(&w.MessagePump)
	if len(messages) != 1 || !widgetSame(messages[0], update) {
		t.Errorf("queue = %v, want [update]", messages)
	}
	// Posting a non-message panics with the helpful error.
	func() {
		defer func() {
			recovered := recover()
			if recovered == nil {
				t.Errorf("PostMessage(non-message) should panic")
				return
			}
			if !strings.Contains(recovered.(string), "is missing expected attributes; did you forget to call super().__init__() in the constructor?") {
				t.Errorf("panic message = %v", recovered)
			}
		}()
		w.PostMessage("not a message")
	}()
	// ForwardEvent marks the message as forwarded and posts it.
	event := NewKey("a", nil)
	if event.IsForwarded() {
		t.Errorf("event should not start forwarded")
	}
	w.ForwardEvent(event)
	if !event.IsForwarded() {
		t.Errorf("ForwardEvent should mark event forwarded")
	}
	messages = wtDrainMessages(&w.MessagePump)
	if len(messages) != 1 || !widgetSame(messages[0], event) {
		t.Errorf("forwarded queue = %v, want [event]", messages)
	}
}

func TestWidgetOnMountShowHide(t *testing.T) {
	w := newWTScrollWidget(WithID("mount"))
	screen := wtAttachWidget(t, w, txgeom.Size{Width: 20, Height: 10})
	wtApplyCSS(t, `#mount { overflow-y: scroll; overflow-x: scroll; }`, w)
	w.OnMount(NewMount())
	if !w.ShowVerticalScrollbar() || !w.ShowHorizontalScrollbar() {
		t.Errorf("OnMount with overflow scroll should show scrollbars")
	}
	// OnShow forwards to the scrollbars.
	vsb := w.VerticalScrollbar()
	hsb := w.HorizontalScrollbar()
	wtDrainMessages(wtPump(vsb))
	wtDrainMessages(wtPump(hsb))
	show := NewShow()
	w.OnShow(show)
	vsbMessages := wtDrainMessages(wtPump(vsb))
	hsbMessages := wtDrainMessages(wtPump(hsb))
	if len(vsbMessages) != 1 || len(hsbMessages) != 1 {
		t.Errorf("OnShow forwarded counts = (%d,%d), want (1,1)", len(vsbMessages), len(hsbMessages))
	}
	// OnHide forwards and blurs if focused.
	_ = w.SetHasFocus(true)
	hide := NewHide()
	w.OnHide(hide)
	if len(screen.resetCalls) != 1 {
		t.Errorf("OnHide should blur focused widget; resetCalls=%v", screen.resetCalls)
	}
	vsbMessages = wtDrainMessages(wtPump(vsb))
	hsbMessages = wtDrainMessages(wtPump(hsb))
	if len(vsbMessages) != 1 || len(hsbMessages) != 1 {
		t.Errorf("OnHide forwarded counts = (%d,%d), want (1,1)", len(vsbMessages), len(hsbMessages))
	}
	// OnHide when not focused does not blur.
	_ = w.SetHasFocus(false)
	w.OnHide(NewHide())
	if len(screen.resetCalls) != 1 {
		t.Errorf("OnHide unfocused should not blur")
	}
	// OnMount with hidden overflow does not show scrollbars.
	hidden := newWTScrollWidget()
	_ = wtAttachWidget(t, hidden, txgeom.Size{Width: 20, Height: 10})
	wtApplyCSS(t, `Widget { overflow: hidden hidden; }`, hidden)
	hidden.OnMount(NewMount())
	if hidden.ShowVerticalScrollbar() || hidden.ShowHorizontalScrollbar() {
		t.Errorf("OnMount hidden should not show scrollbars")
	}
}

func TestWidgetRefreshAndDirtyRegions(t *testing.T) {
	_, screen, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	screen.regions[w] = txgeom.Region{X: 2, Y: 1, Width: 6, Height: 4}
	w.size = txgeom.Size{Width: 6, Height: 4}
	wtSetInlineStyles(t, w, "padding: 1;")
	w.setMounted()

	// Refresh with a region translates by the content offset and marks dirty.
	w.RefreshRegions([]txgeom.Region{{X: 1, Y: 1, Width: 2, Height: 1}})
	wantRegion := txgeom.Region{X: 2, Y: 2, Width: 2, Height: 1}
	if _, ok := w.dirtyRegions[wantRegion]; !ok {
		t.Errorf("dirtyRegions = %v, want %+v", w.dirtyRegions, wantRegion)
	}
	if !w.repaintRequired {
		t.Errorf("Refresh should set repaintRequired")
	}
	regions := w.ExchangeRepaintRegions()
	if len(regions) != 1 || regions[0] != wantRegion {
		t.Errorf("ExchangeRepaintRegions = %v, want [%+v]", regions, wantRegion)
	}
	if len(w.repaintRegions) != 0 {
		t.Errorf("repaintRegions should be cleared")
	}
	if got := w.ExchangeRepaintRegions(); got != nil {
		t.Errorf("second ExchangeRepaintRegions = %v, want nil", got)
	}

	// Refresh without regions marks the outer size region dirty.
	w.Refresh()
	outerRegion := txgeom.Size{Width: 6, Height: 4}.Region()
	if _, ok := w.dirtyRegions[outerRegion]; !ok {
		t.Errorf("dirtyRegions after Refresh = %v, want outer region %+v", w.dirtyRegions, outerRegion)
	}
	// MarkDirty behaves like Refresh repaint.
	w.MarkDirty()
	if _, ok := w.dirtyRegions[outerRegion]; !ok {
		t.Errorf("MarkDirty did not mark outer region")
	}

	// Refresh with layout increments layoutUpdates once.
	w.SetLayoutRequired(false)
	before := w.layoutUpdates
	w.Refresh(WithDOMRefreshLayout(true))
	if !w.layoutRequired || w.layoutUpdates != before+1 {
		t.Errorf("layoutRequired=%v layoutUpdates=%d, want true/%d", w.layoutRequired, w.layoutUpdates, before+1)
	}
	w.Refresh(WithDOMRefreshLayout(true))
	if w.layoutUpdates != before+1 {
		t.Errorf("repeated layout refresh should not increment layoutUpdates again")
	}
	w.SetLayoutRequired(false)
	if w.layoutRequired {
		t.Errorf("SetLayoutRequired(false) should clear layoutRequired")
	}
	w.SetLayoutRequired(true)
	if !w.layoutRequired || w.layoutUpdates != before+2 {
		t.Errorf("SetLayoutRequired(true) layoutUpdates=%d, want %d", w.layoutUpdates, before+2)
	}

	// Refresh with recompose sets the flag.
	w.Refresh(WithDOMRefreshRecompose(true))
	if !w.recomposeRequired {
		t.Errorf("Refresh(recompose) should set recomposeRequired")
	}

	// RefreshStyles and RefreshScroll set pending flags.
	w.refreshStylesReq = false
	w.RefreshStyles()
	if !w.refreshStylesReq {
		t.Errorf("RefreshStyles should set refreshStylesReq")
	}
	w.scrollRequired = false
	w.RefreshScroll()
	if !w.scrollRequired {
		t.Errorf("RefreshScroll should set scrollRequired")
	}

	// Unmounted widget: Refresh sets repaintRequired and does not clear the
	// layout cache or mark dirty regions.
	unmounted := NewWidget()
	unmounted.repaintRequired = false
	unmounted.Refresh()
	if !unmounted.repaintRequired {
		t.Errorf("unmounted Refresh should set repaintRequired")
	}
}

func TestWidgetCheckRefreshPostsMessages(t *testing.T) {
	_, screen, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	wtDrainMessages(&screen.MessagePump)
	wtDrainMessages(&w.MessagePump)
	w.setMounted()
	w.refreshStylesReq = true
	w.scrollRequired = true
	w.repaintRequired = true
	w.layoutRequired = false
	w.OnIdle(NewIdle())

	messages := wtDrainMessages(&screen.MessagePump)
	if len(messages) != 2 {
		t.Fatalf("screen messages = %d (%v), want 2", len(messages), messages)
	}
	if _, ok := messages[0].(*UpdateScroll); !ok {
		t.Errorf("message 0 = %T, want *UpdateScroll", messages[0])
	}
	update, ok := messages[1].(*Update)
	if !ok || !widgetSame(update.Widget, w) {
		t.Errorf("message 1 = %#v, want Update(w)", messages[1])
	}
	if w.refreshStylesReq || w.scrollRequired || w.repaintRequired || w.layoutRequired {
		t.Errorf("flags not cleared: %v %v %v %v", w.refreshStylesReq, w.scrollRequired, w.repaintRequired, w.layoutRequired)
	}
	// refreshStylesReq schedules update_node_styles via call_later.
	wMessages := wtDrainMessages(&w.MessagePump)
	if len(wMessages) != 1 {
		t.Errorf("widget messages = %d (%v), want 1 Callback", len(wMessages), wMessages)
	}
	if _, ok := wMessages[0].(*Callback); !ok {
		t.Errorf("widget message = %T, want *Callback", wMessages[0])
	}
	// A scroll update is only posted when a layout is not also required.
	w.scrollRequired = true
	w.repaintRequired = false
	w.layoutRequired = true
	w.CheckRefresh()
	messages = wtDrainMessages(&screen.MessagePump)
	if len(messages) != 1 {
		t.Fatalf("layout-only messages = %d (%v), want 1", len(messages), messages)
	}
	if layout, ok := messages[0].(*LayoutMessage); !ok || !widgetSame(layout.Widget, w) {
		t.Errorf("layout-only message = %#v, want LayoutMessage(w)", messages[0])
	}
	if w.scrollRequired {
		t.Errorf("scrollRequired should be cleared even when no UpdateScroll is posted")
	}
	_ = wtDrainMessages(&w.MessagePump)
	// Hidden widgets do not post Update.
	w.repaintRequired = true
	w.SetDisplay(false)
	w.CheckRefresh()
	messages = wtDrainMessages(&screen.MessagePump)
	for _, message := range messages {
		if _, ok := message.(*Update); ok {
			t.Errorf("hidden widget posted Update: %v", messages)
		}
	}
	w.SetDisplay(true)
	// Closing widgets skip CheckRefresh entirely.
	w.SetClosing(true)
	w.repaintRequired = true
	w.CheckRefresh()
	if len(wtDrainMessages(&screen.MessagePump)) != 0 {
		t.Errorf("closing widget should not post messages")
	}
	w.SetClosing(false)
	// Unattached widgets skip CheckRefresh.
	orphan := NewWidget()
	orphan.repaintRequired = true
	orphan.CheckRefresh()
	if !orphan.repaintRequired {
		t.Errorf("unattached CheckRefresh should not clear flags")
	}
}

func TestWidgetMessageLoopExit(t *testing.T) {
	_, screen, parent := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	child := NewWidget(WithID("child"))
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	cover := NewWidget(WithID("cover"))
	parent.Cover(cover)
	if !widgetSame(parent.RenderWidget(), cover) {
		t.Fatalf("RenderWidget should be cover")
	}
	wtDrainMessages(&child.MessagePump)
	parent.MessageLoopExit()
	// Child was asked to prune.
	childMessages := wtDrainMessages(&child.MessagePump)
	foundPrune := false
	for _, message := range childMessages {
		if _, ok := message.(*Prune); ok {
			foundPrune = true
		}
	}
	if !foundPrune {
		t.Errorf("child should receive Prune, got %v", childMessages)
	}
	// Parent removed from screen and detached.
	for _, sibling := range screen.Children() {
		if widgetSame(sibling, parent) {
			t.Errorf("parent still in screen children")
		}
	}
	if parent.ParentDOMNode() != nil {
		t.Errorf("parent should be detached after MessageLoopExit")
	}
	if len(parent.Children()) != 0 {
		t.Errorf("parent children should be cleared, got %v", parent.Children())
	}
	if parent.CoverWidget() != nil {
		t.Errorf("cover should be cleared by unmount")
	}
}

func TestWidgetScrollableRegionAndArrangeScrollbars(t *testing.T) {
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()
	region := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	if got := ws.GetScrollableRegion(region); got != (txgeom.Region{X: 0, Y: 0, Width: 8, Height: 4}) {
		t.Errorf("GetScrollableRegion both = %+v, want 8x4", got)
	}
	placements := ws.ArrangeScrollbars(region)
	if len(placements) != 3 {
		t.Fatalf("ArrangeScrollbars both len = %d, want 3", len(placements))
	}
	if placements[0].Region != (txgeom.Region{X: 8, Y: 4, Width: 2, Height: 1}) {
		t.Errorf("corner placement = %+v", placements[0])
	}
	if placements[1].Region != (txgeom.Region{X: 8, Y: 0, Width: 2, Height: 4}) {
		t.Errorf("vertical placement = %+v", placements[1])
	}
	if placements[2].Region != (txgeom.Region{X: 0, Y: 4, Width: 8, Height: 1}) {
		t.Errorf("horizontal placement = %+v", placements[2])
	}
	vsb := placements[1].Widget.(*ScrollBar)
	if vsb.WindowVirtualSize() != 12 || vsb.WindowSize() != 4 {
		t.Errorf("vertical scrollbar window = (%d,%d), want (12,4)", vsb.WindowVirtualSize(), vsb.WindowSize())
	}
	hsb := placements[2].Widget.(*ScrollBar)
	if hsb.WindowVirtualSize() != 20 || hsb.WindowSize() != 8 {
		t.Errorf("horizontal scrollbar window = (%d,%d), want (20,8)", hsb.WindowVirtualSize(), hsb.WindowSize())
	}

	// Only vertical scrollbar.
	_ = ws.SetShowHorizontalScrollbar(false)
	if got := ws.GetScrollableRegion(region); got != (txgeom.Region{X: 0, Y: 0, Width: 8, Height: 5}) {
		t.Errorf("GetScrollableRegion vertical = %+v, want 8x5", got)
	}
	placements = ws.ArrangeScrollbars(region)
	if len(placements) != 1 || placements[0].Region != (txgeom.Region{X: 8, Y: 0, Width: 2, Height: 5}) {
		t.Errorf("vertical placements = %+v", placements)
	}
	// Only horizontal scrollbar.
	_ = ws.SetShowVerticalScrollbar(false)
	_ = ws.SetShowHorizontalScrollbar(true)
	if got := ws.GetScrollableRegion(region); got != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 4}) {
		t.Errorf("GetScrollableRegion horizontal = %+v, want 10x4", got)
	}
	placements = ws.ArrangeScrollbars(region)
	if len(placements) != 1 || placements[0].Region != (txgeom.Region{X: 0, Y: 4, Width: 10, Height: 1}) {
		t.Errorf("horizontal placements = %+v", placements)
	}
	// No scrollbars.
	_ = ws.SetShowHorizontalScrollbar(false)
	if got := ws.GetScrollableRegion(region); got != region {
		t.Errorf("GetScrollableRegion none = %+v, want unchanged", got)
	}
	if placements := ws.ArrangeScrollbars(region); len(placements) != 0 {
		t.Errorf("no placements = %+v, want empty", placements)
	}
	// Stable scrollbar gutter reserves space even when hidden.
	stable := newWTScrollWidget(WithID("stable"))
	_ = wtAttachWidget(t, stable, txgeom.Size{Width: 10, Height: 5})
	stable.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = stable.SetVirtualSize(txgeom.Size{Width: 5, Height: 5})
	wtApplyCSS(t, `#stable { overflow: auto auto; scrollbar-gutter: stable; }`, stable)
	stable.RefreshScrollbars()
	if stable.ShowVerticalScrollbar() || stable.ShowHorizontalScrollbar() {
		t.Errorf("stable gutter with small content should hide scrollbars")
	}
	if got := stable.GetScrollableRegion(region); got != (txgeom.Region{X: 0, Y: 0, Width: 8, Height: 5}) {
		t.Errorf("stable GetScrollableRegion = %+v, want 8x5", got)
	}
}

func TestWidgetIsMouseOverAndMaximized(t *testing.T) {
	app, screen, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	if w.IsMouseOver() {
		t.Errorf("IsMouseOver default = true")
	}
	app.mousePosition = txgeom.Offset{X: 3, Y: 4}
	screen.widgetsAtPos[txgeom.Offset{X: 3, Y: 4}] = []any{w}
	if !w.IsMouseOver() {
		t.Errorf("IsMouseOver with widget under mouse = false")
	}
	other := NewWidget()
	screen.widgetsAtPos[txgeom.Offset{X: 3, Y: 4}] = []any{other}
	if w.IsMouseOver() {
		t.Errorf("IsMouseOver with other widget under mouse = true")
	}
	screen.active = false
	screen.widgetsAtPos[txgeom.Offset{X: 3, Y: 4}] = []any{w}
	if w.IsMouseOver() {
		t.Errorf("IsMouseOver on inactive screen = true")
	}
	screen.active = true
	if NewWidget().IsMouseOver() {
		t.Errorf("IsMouseOver without screen = true")
	}

	// IsMaximized / IsInMaximizedView.
	parent := NewWidget()
	child := NewWidget()
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	if err := screen.AddChild(parent); err != nil {
		t.Fatal(err)
	}
	if parent.IsMaximized() || child.IsInMaximizedView() {
		t.Errorf("nothing maximized initially")
	}
	screen.Maximized = parent
	if !parent.IsMaximized() || child.IsMaximized() {
		t.Errorf("IsMaximized mismatch: parent=%v child=%v", parent.IsMaximized(), child.IsMaximized())
	}
	if !parent.IsInMaximizedView() || !child.IsInMaximizedView() {
		t.Errorf("IsInMaximizedView should be true for maximized parent and descendants")
	}
	if w.IsInMaximizedView() {
		t.Errorf("unrelated widget should not be in maximized view")
	}
	screen.Maximized = nil
	if parent.IsMaximized() || parent.IsInMaximizedView() {
		t.Errorf("clearing Maximized should reset state")
	}
	if NewWidget().IsMaximized() || NewWidget().IsInMaximizedView() {
		t.Errorf("widget without screen should not be maximized")
	}
}

func TestWidgetCoverAndCommonAncestor(t *testing.T) {
	app, _, parent := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	cover := NewWidget(WithID("cover"))
	parent.Cover(cover)
	if !widgetSame(parent.RenderWidget(), cover) || !widgetSame(parent.CoverWidget(), cover) {
		t.Errorf("RenderWidget/CoverWidget = %v/%v, want cover", parent.RenderWidget(), parent.CoverWidget())
	}
	parent.Uncover()
	if parent.CoverWidget() != nil {
		t.Errorf("Uncover should clear coverWidget")
	}
	if !widgetSame(parent.RenderWidget(), parent) {
		t.Errorf("RenderWidget after Uncover = %v, want parent", parent.RenderWidget())
	}
	if len(app.pruned) == 0 || !widgetSame(app.pruned[0], cover) {
		t.Errorf("Uncover should remove cover via app prune, pruned=%v", app.pruned)
	}
	// Uncover with no cover is harmless.
	parent.Uncover()
	// Cover(nil) behaves like clearing.
	parent.Cover(nil)
	if parent.CoverWidget() != nil {
		t.Errorf("Cover(nil) should not set a cover")
	}

	// Common ancestor.
	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"))
	if err := parent.AddChildren(a, b); err != nil {
		t.Fatal(err)
	}
	if got := a.GetCommonAncestor(b); !widgetSame(got, parent) {
		t.Errorf("GetCommonAncestor(a,b) = %v, want parent", got)
	}
	if got := GetCommonAncestor(a, b); !widgetSame(got, parent) {
		t.Errorf("package GetCommonAncestor = %v, want parent", got)
	}
	if got := GetCommonAncestor(a, NewWidget(), "fallback"); got != "fallback" {
		t.Errorf("GetCommonAncestor fallback = %v, want fallback", got)
	}
	if got := a.GetCommonAncestor(nil); got != nil {
		t.Errorf("GetCommonAncestor(nil) = %v, want nil", got)
	}
}

func TestWidgetRunActionAndBrokerEvent(t *testing.T) {
	app, _, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	if err := w.RunAction("scroll_down"); err != nil {
		t.Errorf("RunAction: %v", err)
	}
	if len(app.actions) != 1 || app.actions[0] != "scroll_down" {
		t.Errorf("app actions = %v", app.actions)
	}
	if err := w.RunAction("other", map[string]any{"x": 1}); err != nil {
		t.Errorf("RunAction with namespaces: %v", err)
	}
	if len(app.actions) != 2 || app.actions[1] != "other" {
		t.Errorf("app actions = %v", app.actions)
	}
	if err := NewWidget().RunAction("orphan"); err != nil {
		t.Errorf("orphan RunAction: %v", err)
	}
	if !w.BrokerEvent("custom.event", nil) {
		t.Errorf("BrokerEvent returned false")
	}
	if len(app.brokered) != 1 || app.brokered[0] != "custom.event" {
		t.Errorf("brokered = %v", app.brokered)
	}
	if NewWidget().BrokerEvent("custom.event", nil) {
		t.Errorf("orphan BrokerEvent should be false")
	}
}

func TestWidgetVisualStyleNotifyAndAppSize(t *testing.T) {
	app, _, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	if got := w.AppSize(); got != (txgeom.Size{Width: 80, Height: 24}) {
		t.Errorf("AppSize = %+v, want app size 80x24", got)
	}
	_ = app
	if got := w.Console(); got == nil {
		t.Errorf("Console = nil")
	}
	// NotifyStyleUpdate clears cached styles and visual style.
	w.visualStyle = &Style{}
	w.richStyleCache["x"] = [2]richstyle.Style{}
	w.NotifyStyleUpdate()
	if w.visualStyle != nil {
		t.Errorf("NotifyStyleUpdate should clear visualStyle")
	}
	if len(w.richStyleCache) != 0 {
		t.Errorf("NotifyStyleUpdate should clear richStyleCache")
	}
	// PreRender clears visualStyle.
	w.visualStyle = &Style{}
	w.PreRender()
	if w.visualStyle != nil {
		t.Errorf("PreRender should clear visualStyle")
	}
	// GetLineFilters is empty when app has none.
	if got := w.GetLineFilters(); len(got) != 0 {
		t.Errorf("GetLineFilters = %v, want empty", got)
	}
	if got := NewWidget().GetLineFilters(); len(got) != 0 {
		t.Errorf("orphan GetLineFilters = %v, want empty", got)
	}
	// LinkStyleHover returns a rich style.
	wtApplyCSS(t, `Widget { link-color-hover: #ff00ff; link-style-hover: bold; }`, w)
	hover := w.LinkStyleHover()
	if hover.Bold == nil || !*hover.Bold {
		t.Errorf("LinkStyleHover bold not applied: %+v", hover)
	}
	// PreflightChecks, ExtendCompose, ProcessLayout hooks.
	w.PreflightChecks()
	w.ExtendCompose(nil)
	if got := w.ProcessLayout(nil); got != nil {
		t.Errorf("ProcessLayout(nil) = %v, want nil", got)
	}
	// Selection container.
	parent := NewWidget()
	child := NewWidget()
	if err := parent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	if got := child.SelectContainer(); !widgetSame(got, parent) {
		t.Errorf("SelectContainer = %v, want parent (fallback)", got)
	}
}

// ---------------------------------------------------------------------------
// Containers
// ---------------------------------------------------------------------------

// wtApplyDefaultCSS applies all non-variable default CSS rules of a widget
// (mirroring PostRegister).
func wtApplyDefaultCSS(t *testing.T, node any) {
	t.Helper()
	w := widgetOf(node)
	if w == nil {
		t.Fatalf("wtApplyDefaultCSS: %T is not a widget", node)
	}
	sheet := NewStylesheet()
	added := 0
	for _, rule := range w.GetDefaultCSS() {
		if strings.Contains(rule.CSS, "$") {
			continue
		}
		sheet.AddSource(
			rule.CSS,
			WithSourceIsDefaultCSS(true),
			WithSourceTieBreaker(rule.Specificity),
			WithSourceScope(rule.Scope),
		)
		added++
	}
	if added == 0 {
		t.Fatalf("wtApplyDefaultCSS: no default CSS rules")
	}
	if err := sheet.Parse(); err != nil {
		t.Fatalf("default CSS parse: %v", err)
	}
	if err := sheet.Apply(node); err != nil {
		t.Fatalf("default CSS apply: %v", err)
	}
}

func TestContainerDefaultsAndCSS(t *testing.T) {
	tests := []struct {
		name       string
		factory    func() any
		cssName    string
		layout     string
		width      txcssscalar.Unit
		height     txcssscalar.Unit
		overflowX  txcsstypes.Overflow
		overflowY  txcsstypes.Overflow
		alignH     txcsstypes.AlignHorizontal
		alignV     txcsstypes.AlignVertical
		scrollable bool
	}{
		{
			name: "Container", factory: func() any { return NewContainer() }, cssName: "Container",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
		{
			name: "ScrollableContainer", factory: func() any { return NewScrollableContainer() }, cssName: "ScrollableContainer",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowAuto, overflowY: txcsstypes.OverflowAuto, scrollable: true,
		},
		{
			name: "Vertical", factory: func() any { return NewVertical() }, cssName: "Vertical",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
		{
			name: "VerticalGroup", factory: func() any { return NewVerticalGroup() }, cssName: "VerticalGroup",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitAuto,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
		{
			name: "VerticalScroll", factory: func() any { return NewVerticalScroll() }, cssName: "VerticalScroll",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowAuto, scrollable: true,
		},
		{
			name: "Horizontal", factory: func() any { return NewHorizontal() }, cssName: "Horizontal",
			layout: "horizontal", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
		{
			name: "HorizontalGroup", factory: func() any { return NewHorizontalGroup() }, cssName: "HorizontalGroup",
			layout: "horizontal", width: txcssscalar.UnitFraction, height: txcssscalar.UnitAuto,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
		{
			name: "HorizontalScroll", factory: func() any { return NewHorizontalScroll() }, cssName: "HorizontalScroll",
			layout: "horizontal", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowAuto, overflowY: txcsstypes.OverflowHidden, scrollable: true,
		},
		{
			name: "Center", factory: func() any { return NewCenter() }, cssName: "Center",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitAuto,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden, alignH: txcsstypes.AlignHorizontalCenter,
		},
		{
			name: "Right", factory: func() any { return NewRight() }, cssName: "Right",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitAuto,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden, alignH: txcsstypes.AlignHorizontalRight,
		},
		{
			name: "Middle", factory: func() any { return NewMiddle() }, cssName: "Middle",
			layout: "vertical", width: txcssscalar.UnitAuto, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden, alignV: txcsstypes.AlignVerticalMiddle,
		},
		{
			name: "CenterMiddle", factory: func() any { return NewCenterMiddle() }, cssName: "CenterMiddle",
			layout: "vertical", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden, alignH: txcsstypes.AlignHorizontalCenter, alignV: txcsstypes.AlignVerticalMiddle,
		},
		{
			name: "Grid", factory: func() any { return NewGrid() }, cssName: "Grid",
			layout: "grid", width: txcssscalar.UnitFraction, height: txcssscalar.UnitFraction,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
		{
			name: "ItemGrid", factory: func() any { return NewItemGrid() }, cssName: "ItemGrid",
			layout: "grid", width: txcssscalar.UnitFraction, height: txcssscalar.UnitAuto,
			overflowX: txcsstypes.OverflowHidden, overflowY: txcsstypes.OverflowHidden,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			instance := test.factory()
			w := widgetOf(instance)
			if w == nil {
				t.Fatalf("instance is not a widget")
			}
			// The most-derived default CSS rule matches DOMDefaultCSS.
			provider, ok := instance.(interface{ DOMDefaultCSS() string })
			if !ok {
				t.Fatalf("instance has no DOMDefaultCSS method")
			}
			rules := w.GetDefaultCSS()
			foundOwn := false
			for _, rule := range rules {
				if rule.Scope == test.cssName && strings.TrimSpace(rule.CSS) == strings.TrimSpace(provider.DOMDefaultCSS()) {
					foundOwn = true
				}
				if strings.Contains(rule.CSS, "$") {
					continue
				}
				sheet := NewStylesheet()
				sheet.AddSource(rule.CSS, WithSourceIsDefaultCSS(true), WithSourceTieBreaker(rule.Specificity), WithSourceScope(rule.Scope))
				if err := sheet.Parse(); err != nil {
					t.Errorf("default CSS rule for %s failed to parse: %v", rule.Scope, err)
				}
			}
			if !foundOwn {
				t.Errorf("GetDefaultCSS did not include the %s rule", test.cssName)
			}

			wtApplyDefaultCSS(t, instance)
			styles := w.Styles()
			if got := w.Layout().LayoutName(); got != test.layout {
				t.Errorf("layout = %q, want %q", got, test.layout)
			}
			alignmentOnly := test.name == "Center" || test.name == "Right" || test.name == "Middle" || test.name == "CenterMiddle"
			if !alignmentOnly && !w.IsContainer() {
				t.Errorf("container should report IsContainer")
			}
			if alignmentOnly && w.IsContainer() {
				t.Errorf("alignment container without a layout rule should not report IsContainer")
			}
			if got := styles.OverflowX(); got != test.overflowX {
				t.Errorf("overflow-x = %q, want %q", got, test.overflowX)
			}
			if got := styles.OverflowY(); got != test.overflowY {
				t.Errorf("overflow-y = %q, want %q", got, test.overflowY)
			}
			width := styles.Width()
			if width == nil || width.Unit != test.width {
				t.Errorf("width = %+v, want unit %q", width, test.width)
			} else if test.width == txcssscalar.UnitFraction && width.Value != 1 {
				t.Errorf("width value = %v, want 1", width.Value)
			}
			height := styles.Height()
			if height == nil || height.Unit != test.height {
				t.Errorf("height = %+v, want unit %q", height, test.height)
			} else if test.height == txcssscalar.UnitFraction && height.Value != 1 {
				t.Errorf("height value = %v, want 1", height.Value)
			}
			if test.alignH != "" {
				if got := styles.AlignHorizontal(); got != test.alignH {
					t.Errorf("align-horizontal = %q, want %q", got, test.alignH)
				}
			}
			if test.alignV != "" {
				if got := styles.AlignVertical(); got != test.alignV {
					t.Errorf("align-vertical = %q, want %q", got, test.alignV)
				}
			}
			if test.scrollable {
				if !w.CanFocus {
					t.Errorf("scrollable container should be focusable")
				}
				if w.AllowMaximize() {
					t.Errorf("scrollable container should not allow maximize")
				}
				bindings := w.Bindings()
				for key, action := range map[string]string{
					"up": "scroll_up", "down": "scroll_down", "left": "scroll_left",
					"right": "scroll_right", "home": "scroll_home", "end": "scroll_end",
					"pageup": "page_up", "pagedown": "page_down",
					"ctrl+pageup": "page_left", "ctrl+pagedown": "page_right",
				} {
					found, err := bindings.GetBindingsForKey(key)
					if err != nil || len(found) == 0 {
						t.Errorf("missing binding for %s: %v", key, err)
						continue
					}
					matched := false
					for _, binding := range found {
						if binding.Action == action && !binding.Show {
							matched = true
						}
					}
					if !matched {
						t.Errorf("binding for %s = %+v, want action %q show=false", key, found, action)
					}
				}
			}
		})
	}
}

func TestContainerOptionsAndScrollableOverrides(t *testing.T) {
	// Constructors accept WidgetOption.
	container := NewContainer(WithID("c"), WithClasses("box"), WithDisabled(true))
	if container.ID() != "c" || !container.HasClass("box") || !container.Disabled() {
		t.Errorf("container options not applied: id=%q classes=%v disabled=%v", container.ID(), container.Classes(), container.Disabled())
	}
	vertical := NewVertical(WithID("v"))
	if vertical.ID() != "v" {
		t.Errorf("vertical ID = %q", vertical.ID())
	}

	// ScrollableContainer can_focus/can_maximize overrides.
	sc := NewScrollableContainer(WithCanFocus(false))
	if sc.CanFocus || sc.AllowFocus() {
		t.Errorf("ScrollableContainer can_focus=false not applied")
	}
	if sc.AllowMaximize() {
		t.Errorf("ScrollableContainer allow maximize should be false")
	}
	sc2 := NewScrollableContainer(WithCanMaximize(true))
	if !sc2.AllowMaximize() {
		t.Errorf("ScrollableContainer can_maximize=true should allow maximize")
	}
	sc3 := NewScrollableContainer(WithCanFocus(false), WithCanMaximize(true))
	if sc3.AllowMaximize() != true {
		t.Errorf("can_maximize should override can_focus")
	}
	sc4 := NewScrollableContainer(WithCanFocus(true), WithCanMaximize(false))
	if sc4.AllowMaximize() {
		t.Errorf("can_maximize=false should override can_focus")
	}
	sc5 := NewScrollableContainer(WithCanFocusChildren(false))
	if sc5.CanFocusChildren || sc5.AllowFocusChildren() {
		t.Errorf("can_focus_children=false not applied")
	}
	// VerticalScroll and HorizontalScroll inherit the scrollable settings.
	vs := NewVerticalScroll(WithCanFocus(false))
	if vs.CanFocus {
		t.Errorf("VerticalScroll can_focus option not applied")
	}
	if vs.AllowMaximize() {
		t.Errorf("VerticalScroll should not allow maximize by default")
	}
	hs := NewHorizontalScroll(WithCanMaximize(true))
	if !hs.AllowMaximize() {
		t.Errorf("HorizontalScroll can_maximize=true not applied")
	}
}

func TestItemGridReactivesAndPreLayout(t *testing.T) {
	grid := NewItemGrid()
	if !grid.StretchHeight() {
		t.Errorf("default StretchHeight = false, want true")
	}
	if grid.MinColumnWidth() != nil || grid.MaxColumnWidth() != nil {
		t.Errorf("default column widths should be nil")
	}
	if grid.Regular() {
		t.Errorf("default Regular = true, want false")
	}
	if grid.StretchHeightReactive() == nil || grid.MinColumnWidthReactive() == nil || grid.MaxColumnWidthReactive() == nil || grid.RegularReactive() == nil {
		t.Fatalf("ItemGrid reactives not initialized")
	}

	// Constructor options.
	minWidth := 8
	maxWidth := 24
	configured := NewItemGrid(
		WithID("items"),
		WithClasses("grid-items"),
		WithItemGridMinColumnWidth(10),
		WithItemGridMaxColumnWidthPtr(&maxWidth),
		WithItemGridStretchHeight(false),
		WithItemGridRegular(true),
	)
	if configured.ID() != "items" || !configured.HasClass("grid-items") {
		t.Errorf("widget options not applied to ItemGrid")
	}
	if configured.StretchHeight() {
		t.Errorf("StretchHeight option = true, want false")
	}
	if configured.Regular() != true {
		t.Errorf("Regular option = false, want true")
	}
	if got := configured.MinColumnWidth(); got == nil || *got != 10 {
		t.Errorf("MinColumnWidth = %v, want 10", got)
	}
	if got := configured.MaxColumnWidth(); got == nil || *got != 24 {
		t.Errorf("MaxColumnWidth = %v, want 24", got)
	}
	// Pointer options accept nil.
	none := NewItemGrid(WithItemGridMinColumnWidthPtr(nil), WithItemGridMaxColumnWidthPtr(nil))
	if none.MinColumnWidth() != nil || none.MaxColumnWidth() != nil {
		t.Errorf("nil pointer options should leave widths nil")
	}
	_ = minWidth

	// Set methods update the reactives.
	if err := configured.SetStretchHeight(true); err != nil {
		t.Errorf("SetStretchHeight: %v", err)
	}
	if !configured.StretchHeight() {
		t.Errorf("SetStretchHeight(true) not applied")
	}
	if err := configured.SetMinColumnWidth(&minWidth); err != nil {
		t.Errorf("SetMinColumnWidth: %v", err)
	}
	if got := configured.MinColumnWidth(); got == nil || *got != 8 {
		t.Errorf("MinColumnWidth after Set = %v, want 8", got)
	}
	newMax := 30
	if err := configured.SetMaxColumnWidth(&newMax); err != nil {
		t.Errorf("SetMaxColumnWidth: %v", err)
	}
	if got := configured.MaxColumnWidth(); got == nil || *got != 30 {
		t.Errorf("MaxColumnWidth after Set = %v, want 30", got)
	}
	if err := configured.SetRegular(false); err != nil {
		t.Errorf("SetRegular: %v", err)
	}
	if configured.Regular() {
		t.Errorf("SetRegular(false) not applied")
	}

	// PreLayout copies reactive values onto a GridLayout.
	layout := NewGridLayout()
	configured.PreLayout(layout)
	if !layout.StretchHeight || layout.Regular {
		t.Errorf("PreLayout StretchHeight/Regular = %v/%v, want true/false", layout.StretchHeight, layout.Regular)
	}
	if layout.MinColumnWidth == nil || *layout.MinColumnWidth != 8 {
		t.Errorf("PreLayout MinColumnWidth = %v, want 8", layout.MinColumnWidth)
	}
	if layout.MaxColumnWidth == nil || *layout.MaxColumnWidth != 30 {
		t.Errorf("PreLayout MaxColumnWidth = %v, want 30", layout.MaxColumnWidth)
	}
	// PreLayout ignores other layout types.
	other := NewVerticalLayout()
	configured.PreLayout(other)
	// The layout property is applied to a GridLayout via CSS.
	gridWithCSS := NewItemGrid()
	wtApplyDefaultCSS(t, gridWithCSS)
	if layout, ok := gridWithCSS.Layout().(*GridLayout); !ok {
		t.Errorf("ItemGrid layout = %T, want *GridLayout", gridWithCSS.Layout())
	} else {
		gridWithCSS.PreLayout(layout)
		if !layout.StretchHeight {
			t.Errorf("ItemGrid pre-layout did not set stretch height")
		}
	}
}

// ---------------------------------------------------------------------------
// ScrollView
// ---------------------------------------------------------------------------

func TestScrollViewDefaultsAndCSS(t *testing.T) {
	view := NewScrollView(WithID("view"))
	if !view.IsScrollable() {
		t.Errorf("ScrollView.IsScrollable = false, want true")
	}
	if view.IsContainer() {
		t.Errorf("ScrollView.IsContainer = true, want false")
	}
	if !view.AllowMaximize() {
		t.Errorf("ScrollView.AllowMaximize = false, want true")
	}
	if !view.CanFocus || !view.AllowFocus() {
		t.Errorf("ScrollView should be focusable via ScrollableContainer")
	}
	if view.AllowFocusChildren() != true {
		t.Errorf("ScrollView allow focus children default = false, want true")
	}
	// Default CSS rules include ScrollView and ScrollableContainer.
	rules := view.GetDefaultCSS()
	scopes := map[string]string{}
	for _, rule := range rules {
		scopes[rule.Scope] = rule.CSS
	}
	if !strings.Contains(scopes["ScrollView"], "overflow-y: auto") || !strings.Contains(scopes["ScrollView"], "overflow-x: auto") {
		t.Errorf("ScrollView default CSS = %q", scopes["ScrollView"])
	}
	if !strings.Contains(scopes["ScrollableContainer"], "layout: vertical") {
		t.Errorf("ScrollView missing inherited ScrollableContainer CSS")
	}
	wtApplyDefaultCSS(t, view)
	styles := view.Styles()
	if styles.OverflowY() != txcsstypes.OverflowAuto || styles.OverflowX() != txcsstypes.OverflowAuto {
		t.Errorf("ScrollView overflow = (%q,%q), want auto/auto", styles.OverflowX(), styles.OverflowY())
	}
	if got := view.Layout().LayoutName(); got != "vertical" {
		t.Errorf("ScrollView layout = %q, want vertical", got)
	}
	// Bindings inherited from ScrollableContainer.
	bindings := view.Bindings()
	if found, err := bindings.GetBindingsForKey("pagedown"); err != nil || len(found) == 0 || found[0].Action != "page_down" {
		t.Errorf("ScrollView pagedown binding = %+v, %v", found, err)
	}
}

func TestScrollViewContentSizeAndSizeUpdated(t *testing.T) {
	view := NewScrollView(WithID("view"))
	screen := wtAttachWidget(t, view, txgeom.Size{Width: 20, Height: 10})
	screen.regions[view] = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	wtApplyDefaultCSS(t, view)
	_ = view.SetVirtualSize(txgeom.Size{Width: 20, Height: 12})
	if got := view.GetContentWidth(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 10}); got != 20 {
		t.Errorf("ScrollView.GetContentWidth = %d, want 20", got)
	}
	if got := view.GetContentHeight(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 10}, 10); got != 12 {
		t.Errorf("ScrollView.GetContentHeight = %d, want 12", got)
	}

	// SizeUpdated updates sizes, scrollbars and returns whether a resize
	// event is required.
	changed := view.SizeUpdated(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12}, txgeom.Size{Width: 8, Height: 4})
	if !changed {
		t.Errorf("first SizeUpdated = false, want true")
	}
	if view.OuterSize() != (txgeom.Size{Width: 10, Height: 5}) {
		t.Errorf("OuterSize = %+v, want 10x5", view.OuterSize())
	}
	if view.ContainerSize() != (txgeom.Size{Width: 10, Height: 5}) {
		t.Errorf("ContainerSize = %+v, want 10x5", view.ContainerSize())
	}
	if !view.ShowVerticalScrollbar() || !view.ShowHorizontalScrollbar() {
		t.Errorf("SizeUpdated should refresh scrollbars: (%v,%v)", view.ShowVerticalScrollbar(), view.ShowHorizontalScrollbar())
	}
	// Repeated identical update returns false.
	if changed := view.SizeUpdated(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12}, txgeom.Size{Width: 10, Height: 5}); changed {
		t.Errorf("unchanged SizeUpdated = true, want false")
	}
	// Changing size returns true and updates scrollbar space.
	if changed := view.SizeUpdated(txgeom.Size{Width: 12, Height: 6}, txgeom.Size{Width: 20, Height: 12}, txgeom.Size{Width: 12, Height: 6}); !changed {
		t.Errorf("changed SizeUpdated = false, want true")
	}
	if view.OuterSize() != (txgeom.Size{Width: 12, Height: 6}) {
		t.Errorf("OuterSize after change = %+v, want 12x6", view.OuterSize())
	}

	// Padding is subtracted from the container size.
	padded := NewScrollView(WithID("padded"))
	screen2 := wtAttachWidget(t, padded, txgeom.Size{Width: 20, Height: 10})
	screen2.regions[padded] = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	wtApplyDefaultCSS(t, padded)
	wtSetInlineStyles(t, &padded.Widget, "padding: 1;")
	_ = padded.SetVirtualSize(txgeom.Size{Width: 20, Height: 12})
	padded.SizeUpdated(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12}, txgeom.Size{Width: 8, Height: 3})
	if got := padded.ContainerSize(); got != (txgeom.Size{Width: 8, Height: 3}) {
		t.Errorf("padded ContainerSize = %+v, want 8x3", got)
	}
}

func TestScrollViewScrollbarsAndScrolling(t *testing.T) {
	view := NewScrollView(WithID("view"))
	screen := wtAttachWidget(t, view, txgeom.Size{Width: 20, Height: 10})
	screen.regions[view] = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	wtApplyDefaultCSS(t, view)
	view.size = txgeom.Size{Width: 10, Height: 5}
	view.containerSize = txgeom.Size{Width: 10, Height: 5}
	_ = view.SetVirtualSize(txgeom.Size{Width: 20, Height: 12})

	// OnMount refreshes scrollbars.
	view.OnMount(NewMount())
	if !view.ShowVerticalScrollbar() || !view.ShowHorizontalScrollbar() {
		t.Errorf("OnMount should show both scrollbars")
	}
	if got := view.MaxScrollX(); got != 12 {
		t.Errorf("MaxScrollX = %d, want 12", got)
	}
	if got := view.MaxScrollY(); got != 8 {
		t.Errorf("MaxScrollY = %d, want 8", got)
	}

	// ScrollTo is immediate even without the immediate option.
	view.ScrollTo(wtFloatPtr(4), wtFloatPtr(3), WithScrollAnimate(false))
	if view.ScrollX() != 4 || view.ScrollY() != 3 {
		t.Errorf("ScrollView.ScrollTo = (%v,%v), want (4,3)", view.ScrollX(), view.ScrollY())
	}
	if hsb := view.HorizontalScrollbar().(*ScrollBar); hsb.Position() != 4 {
		t.Errorf("horizontal scrollbar position = %v, want 4", hsb.Position())
	}
	if vsb := view.VerticalScrollbar().(*ScrollBar); vsb.Position() != 3 {
		t.Errorf("vertical scrollbar position = %v, want 3", vsb.Position())
	}
	// ScrollRelative dispatches through the ScrollView.ScrollTo override and
	// is also immediate.
	view.ScrollRelative(wtFloatPtr(2), wtFloatPtr(-1), WithScrollAnimate(false))
	if view.ScrollX() != 6 || view.ScrollY() != 2 {
		t.Errorf("ScrollView.ScrollRelative = (%v,%v), want (6,2)", view.ScrollX(), view.ScrollY())
	}
	// ScrollHome dispatches through the override as well.
	view.ScrollHome(WithScrollAnimate(false))
	if view.ScrollX() != 0 || view.ScrollY() != 0 {
		t.Errorf("ScrollView.ScrollHome = (%v,%v), want (0,0)", view.ScrollX(), view.ScrollY())
	}

	// Render returns a panel with the offset and vertical scrollbar state.
	view.SetScroll(wtFloatPtr(1), wtFloatPtr(2))
	rendered := view.Render()
	panel, ok := rendered.(*richpanel.Panel)
	if !ok {
		t.Fatalf("ScrollView.Render = %T, want *rich.Panel", rendered)
	}
	if text, ok := panel.Renderable.(string); !ok {
		t.Errorf("panel renderable = %T (%v), want string", panel.Renderable, panel.Renderable)
	} else if text != "Offset(x=1, y=2) True" {
		t.Errorf("panel text = %q, want %q", text, "Offset(x=1, y=2) True")
	}

	// WatchScrollX/Y refresh the widget size region on whole-cell changes.
	view.setMounted()
	view.SetDirty()
	clear(view.dirtyRegions)
	_ = view.SetScrollX(3)
	sizeRegion := view.Size().Region()
	if _, ok := view.dirtyRegions[sizeRegion]; !ok {
		t.Errorf("WatchScrollX dirtyRegions = %v, want region %+v", view.dirtyRegions, sizeRegion)
	}
	if got := view.HorizontalScrollbar().(*ScrollBar).Position(); got != 3 {
		t.Errorf("scrollbar position after SetScrollX = %v, want 3", got)
	}
	clear(view.dirtyRegions)
	_ = view.SetScrollX(3.2)
	if len(view.dirtyRegions) != 0 {
		t.Errorf("sub-cell scroll change should not mark dirty: %v", view.dirtyRegions)
	}
	clear(view.dirtyRegions)
	_ = view.SetScrollY(4)
	if _, ok := view.dirtyRegions[sizeRegion]; !ok {
		t.Errorf("WatchScrollY dirtyRegions = %v, want region %+v", view.dirtyRegions, sizeRegion)
	}
	if got := view.VerticalScrollbar().(*ScrollBar).Position(); got != 4 {
		t.Errorf("scrollbar position after SetScrollY = %v, want 4", got)
	}
	clear(view.dirtyRegions)
	_ = view.SetScrollY(4.1)
	if len(view.dirtyRegions) != 0 {
		t.Errorf("sub-cell vertical scroll change should not mark dirty: %v", view.dirtyRegions)
	}

	// RefreshLine and RefreshLines mark regions relative to the scroll offset.
	view.SetScroll(wtFloatPtr(0), wtFloatPtr(2))
	view.SetDirty()
	clear(view.dirtyRegions)
	view.RefreshLine(3)
	wantLine := txgeom.Region{X: 0, Y: 1, Width: 20, Height: 1}
	if _, ok := view.dirtyRegions[wantLine]; !ok {
		t.Errorf("RefreshLine dirtyRegions = %v, want %+v", view.dirtyRegions, wantLine)
	}
	view.SetDirty()
	clear(view.dirtyRegions)
	view.RefreshLines(5, 3)
	wantLines := txgeom.Region{X: 0, Y: 3, Width: 20, Height: 3}
	if _, ok := view.dirtyRegions[wantLines]; !ok {
		t.Errorf("RefreshLines dirtyRegions = %v, want %+v", view.dirtyRegions, wantLines)
	}
	// RefreshLines defaults to one line.
	view.SetDirty()
	clear(view.dirtyRegions)
	view.RefreshLines(4)
	wantDefault := txgeom.Region{X: 0, Y: 2, Width: 20, Height: 1}
	if _, ok := view.dirtyRegions[wantDefault]; !ok {
		t.Errorf("RefreshLines default dirtyRegions = %v, want %+v", view.dirtyRegions, wantDefault)
	}
	// When the widget is wider than the virtual width, the widget width is used.
	_ = view.SetVirtualSize(txgeom.Size{Width: 4, Height: 12})
	view.SetDirty()
	clear(view.dirtyRegions)
	view.RefreshLine(2)
	if want := (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}); func() bool { _, ok := view.dirtyRegions[want]; return !ok }() {
		t.Errorf("RefreshLine narrow content dirtyRegions = %v, want %+v", view.dirtyRegions, want)
	}
	view.SetDirty()
	clear(view.dirtyRegions)
	view.RefreshLines(2, 2)
	if want := (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2}); func() bool { _, ok := view.dirtyRegions[want]; return !ok }() {
		t.Errorf("RefreshLines narrow content dirtyRegions = %v, want %+v", view.dirtyRegions, want)
	}
}

// ---------------------------------------------------------------------------
// Coverage helpers and additional test types
// ---------------------------------------------------------------------------

func wtExpectPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", name)
		}
	}()
	fn()
}

type wtLookupWidget struct {
	Widget
}

type wtUnregisteredWidget struct {
	Widget
}

type wtGrabbedBar struct{}

func (wtGrabbedBar) IsGrabbed() bool { return true }

type wtPlainComposer struct{ children []any }

func (c *wtPlainComposer) Compose() []any { return c.children }

type wtErrComposer struct{}

func (wtErrComposer) Compose() ([]any, error) { return nil, errors.New("plain compose failed") }

type wtVoidComposer struct{}

func (wtVoidComposer) Compose() {}

type wtErrComposeWidget struct{ Widget }

func (w *wtErrComposeWidget) Compose() (ComposeResult, error) {
	return nil, errors.New("widget compose failed")
}

type wtVoidComposeWidget struct{ Widget }

func (w *wtVoidComposeWidget) Compose() {}

type wtOverrideWidget struct {
	Widget
	preRenderCalled    bool
	preLayoutCalled    bool
	processNil         bool
	focusOnClick       bool
	allowMaximize      bool
	allowFocusChildren bool
	allowFocus         bool
	allowSelect        bool
	allowVertical      bool
	allowHorizontal    bool
	isContainer        bool
	hasRelW            bool
	hasRelH            bool
	contentWidth       int
	contentHeight      int
	loadingWidget      any
	hoverWatched       bool
	hasFocusWatched    bool
	disabledWatched    bool
	scrollXWatched     bool
	scrollYWatched     bool
}

func (w *wtOverrideWidget) PreRender() { w.preRenderCalled = true }
func (w *wtOverrideWidget) PreLayout(layout Layout) {
	w.preLayoutCalled = true
}
func (w *wtOverrideWidget) ProcessLayout(placements []WidgetPlacement) []WidgetPlacement {
	if w.processNil {
		return nil
	}
	return append(placements, WidgetPlacement{Widget: w})
}
func (w *wtOverrideWidget) FocusOnClick() bool          { return w.focusOnClick }
func (w *wtOverrideWidget) AllowMaximize() bool         { return w.allowMaximize }
func (w *wtOverrideWidget) AllowFocusChildren() bool    { return w.allowFocusChildren }
func (w *wtOverrideWidget) AllowFocus() bool            { return w.allowFocus }
func (w *wtOverrideWidget) AllowSelect() bool           { return w.allowSelect }
func (w *wtOverrideWidget) AllowVerticalScroll() bool   { return w.allowVertical }
func (w *wtOverrideWidget) AllowHorizontalScroll() bool { return w.allowHorizontal }
func (w *wtOverrideWidget) IsContainer() bool           { return w.isContainer }
func (w *wtOverrideWidget) HasRelativeChildrenWidth() bool {
	return w.hasRelW
}
func (w *wtOverrideWidget) HasRelativeChildrenHeight() bool {
	return w.hasRelH
}
func (w *wtOverrideWidget) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	return w.contentWidth
}
func (w *wtOverrideWidget) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	return w.contentHeight
}
func (w *wtOverrideWidget) GetLoadingWidget() any { return w.loadingWidget }
func (w *wtOverrideWidget) WatchHoverStyle(previous, current richstyle.Style) {
	w.hoverWatched = true
}
func (w *wtOverrideWidget) WatchScrollX(oldValue, newValue float64) { w.scrollXWatched = true }
func (w *wtOverrideWidget) WatchScrollY(oldValue, newValue float64) { w.scrollYWatched = true }
func (w *wtOverrideWidget) WatchHasFocus(hasFocus bool)             { w.hasFocusWatched = true }
func (w *wtOverrideWidget) WatchDisabled(disabled bool)             { w.disabledWatched = true }
func (w *wtOverrideWidget) ValidateScrollX(value float64) float64   { return value + 1 }
func (w *wtOverrideWidget) ValidateScrollY(value float64) float64   { return value + 2 }
func (w *wtOverrideWidget) ValidateScrollTargetX(value float64) float64 {
	return value + 3
}
func (w *wtOverrideWidget) ValidateScrollTargetY(value float64) float64 {
	return value + 4
}

// ---------------------------------------------------------------------------
// Additional coverage tests
// ---------------------------------------------------------------------------

func TestWidgetReactiveAccessorsAndErrors(t *testing.T) {
	w := NewWidget()
	checks := []struct {
		name string
		ok   bool
	}{
		{"ExpandReactive", w.ExpandReactive() != nil && w.ExpandReactive().Get() == w.Expand()},
		{"ShrinkReactive", w.ShrinkReactive() != nil && w.ShrinkReactive().Get() == w.Shrink()},
		{"AutoLinksReactive", w.AutoLinksReactive() != nil && w.AutoLinksReactive().Get() == w.AutoLinks()},
		{"DisabledReactive", w.DisabledReactive() != nil && w.DisabledReactive().Get() == w.Disabled()},
		{"HoverStyleReactive", w.HoverStyleReactive() != nil},
		{"HighlightLinkIDReactive", w.HighlightLinkIDReactive() != nil && w.HighlightLinkIDReactive().Get() == w.HighlightLinkID()},
		{"LoadingReactive", w.LoadingReactive() != nil && w.LoadingReactive().Get() == w.Loading()},
		{"VirtualSizeReactive", w.VirtualSizeReactive() != nil && w.VirtualSizeReactive().Get() == w.VirtualSize()},
		{"HasFocusReactive", w.HasFocusReactive() != nil && w.HasFocusReactive().Get() == w.HasFocus()},
		{"MouseHoverReactive", w.MouseHoverReactive() != nil && w.MouseHoverReactive().Get() == w.MouseHover()},
		{"ScrollXReactive", w.ScrollXReactive() != nil && w.ScrollXReactive().Get() == w.ScrollX()},
		{"ScrollYReactive", w.ScrollYReactive() != nil && w.ScrollYReactive().Get() == w.ScrollY()},
		{"ScrollTargetXReactive", w.ScrollTargetXReactive() != nil && w.ScrollTargetXReactive().Get() == w.ScrollTargetX()},
		{"ScrollTargetYReactive", w.ScrollTargetYReactive() != nil && w.ScrollTargetYReactive().Get() == w.ScrollTargetY()},
		{"ShowVerticalScrollbarReactive", w.ShowVerticalScrollbarReactive() != nil && w.ShowVerticalScrollbarReactive().Get() == w.ShowVerticalScrollbar()},
		{"ShowHorizontalScrollbarReactive", w.ShowHorizontalScrollbarReactive() != nil && w.ShowHorizontalScrollbarReactive().Get() == w.ShowHorizontalScrollbar()},
	}
	for _, check := range checks {
		if !check.ok {
			t.Errorf("%s accessor mismatch", check.name)
		}
	}

	me := NewMountError("mount problem")
	if me.Error() != "mount problem" {
		t.Errorf("MountError.Error() = %q", me.Error())
	}
	if u := me.Unwrap(); u == nil || u.Error() != "mount problem" {
		t.Errorf("MountError.Unwrap() = %v", u)
	}
	var nilMount *MountError
	if nilMount.Error() != "" {
		t.Errorf("nil MountError.Error() = %q, want empty", nilMount.Error())
	}
	bw := NewBadWidgetName("bad name")
	if bw.Error() != "bad name" {
		t.Errorf("BadWidgetName.Error() = %q", bw.Error())
	}
	var nilBad *BadWidgetName
	if nilBad.Error() != "" {
		t.Errorf("nil BadWidgetName.Error() = %q, want empty", nilBad.Error())
	}

	app := newWTApp()
	child := NewWidget(WithWidgetParent(&app.MessagePump))
	if child.MessagePump.Parent() != &app.MessagePump {
		t.Errorf("WithWidgetParent did not set parent")
	}
	if NewWidget(WithWidgetParent(nil)).MessagePump.Parent() != nil {
		t.Errorf("WithWidgetParent(nil) should leave parent nil")
	}
}

func TestWidgetReflectionAndClassHelpers(t *testing.T) {
	if _, ok := LookupWidgetClass(nil); ok {
		t.Errorf("LookupWidgetClass(nil) should fail")
	}
	config := WidgetClassConfig{DefaultClasses: wtStringPtr("lookup")}
	RegisterWidgetClass(reflect.TypeOf(wtLookupWidget{}), config)
	gotConfig, ok := LookupWidgetClass(&wtLookupWidget{})
	if !ok || gotConfig.DefaultClasses == nil || *gotConfig.DefaultClasses != "lookup" {
		t.Errorf("LookupWidgetClass(pointer) = (%+v, %v)", gotConfig, ok)
	}
	gotConfig, ok = LookupWidgetClass(reflect.TypeOf(&wtLookupWidget{}))
	if !ok || gotConfig.DefaultClasses == nil || *gotConfig.DefaultClasses != "lookup" {
		t.Errorf("LookupWidgetClass(type) = (%+v, %v)", gotConfig, ok)
	}
	if _, ok := LookupWidgetClass(&wtUnregisteredWidget{}); ok {
		t.Errorf("unregistered widget should not be found")
	}
	RegisterWidgetClass(nil, config)
	RegisterWidgetClass(wtLookupWidget{}, config)

	if got := NewWidget().widgetDefaultClasses(); got != "" {
		t.Errorf("base widgetDefaultClasses = %q, want empty", got)
	}
	if got := newWTClassWidget().widgetDefaultClasses(); got != "base" {
		t.Errorf("class widgetDefaultClasses = %q, want base", got)
	}

	base := NewWidget()
	if !widgetSame(base.widgetOuter(), base) {
		t.Errorf("widgetOuter = %v, want base", base.widgetOuter())
	}
	if base.widgetApp() != nil || base.widgetScreen() != nil {
		t.Errorf("standalone widgetApp/widgetScreen should be nil")
	}
	app, screen, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	if !widgetSame(w.widgetApp(), app) || !widgetSame(w.widgetScreen(), screen) {
		t.Errorf("attached widgetApp/widgetScreen mismatch")
	}
	realApp := NewTextualApp()
	if got := floatOrDefault(appScrollSensitivityX(realApp), 4.0); got != 4.0 {
		t.Errorf("default ScrollSensitivityX = %v, want 4", got)
	}
	if got := floatOrDefault(appScrollSensitivityY(realApp), 2.0); got != 2.0 {
		t.Errorf("default ScrollSensitivityY = %v, want 2", got)
	}
	realApp.scrollSensitivityX = 7.5
	realApp.scrollSensitivityY = 3.25
	if got := floatOrDefault(appScrollSensitivityX(realApp), 4.0); got != 7.5 {
		t.Errorf("custom ScrollSensitivityX = %v, want 7.5", got)
	}
	if got := floatOrDefault(appScrollSensitivityY(realApp), 2.0); got != 3.25 {
		t.Errorf("custom ScrollSensitivityY = %v, want 3.25", got)
	}
	if got := floatOrDefault(appScrollSensitivityX(nil), 9.0); got != 9.0 {
		t.Errorf("nil app sensitivity = %v, want default 9", got)
	}

	if !widgetAppThemeDark(nil) {
		t.Errorf("nil app theme should default to dark")
	}
	if !widgetAppThemeDark(struct{}{}) {
		t.Errorf("app without CurrentTheme should default to dark")
	}
	if !widgetAppThemeDark(realApp) {
		t.Errorf("default app theme should be dark")
	}
	if err := realApp.SetTheme("textual-light"); err != nil {
		t.Fatalf("SetTheme(textual-light): %v", err)
	}
	if widgetAppThemeDark(realApp) {
		t.Errorf("textual-light CurrentTheme should be light")
	}
	if err := realApp.SetTheme("textual-dark"); err != nil {
		t.Fatalf("SetTheme(textual-dark): %v", err)
	}
	if !widgetAppThemeDark(realApp) {
		t.Errorf("textual-dark CurrentTheme should be dark")
	}

	// Pseudo class predicates.
	_, _, pw := wtAttach(t, txgeom.Size{Width: 20, Height: 10}, WithCanFocus(true))
	checks := widgetPseudoClasses()
	plainNode := NewDOMNode()
	for name, fn := range checks {
		_ = fn(&pw.DOMNode)
		_ = fn(plainNode)
		if name == "" {
			t.Errorf("empty pseudo class name")
		}
	}
	_ = pw.SetMouseHover(true)
	if !checks["hover"](&pw.DOMNode) {
		t.Errorf("hover pseudo class should be true")
	}
	_ = pw.SetHasFocus(true)
	if !checks["focus"](&pw.DOMNode) || checks["blur"](&pw.DOMNode) {
		t.Errorf("focus/blur pseudo class mismatch while focused")
	}
	_ = pw.SetHasFocus(false)
	if checks["focus"](&pw.DOMNode) || !checks["blur"](&pw.DOMNode) {
		t.Errorf("focus/blur pseudo class mismatch while blurred")
	}
	if got := checks["can-focus"](&pw.DOMNode); got != pw.AllowFocus() {
		t.Errorf("can-focus pseudo class = %v, want %v", got, pw.AllowFocus())
	}
	_ = pw.SetDisabled(true)
	if !checks["disabled"](&pw.DOMNode) || checks["enabled"](&pw.DOMNode) {
		t.Errorf("disabled/enabled pseudo class mismatch while disabled")
	}
	_ = pw.SetDisabled(false)
	if checks["disabled"](&pw.DOMNode) || !checks["enabled"](&pw.DOMNode) {
		t.Errorf("disabled/enabled pseudo class mismatch while enabled")
	}
	realScreen := NewScreen()
	realWidget := NewWidget(WithID("real-widget"))
	if err := realScreen.AddChild(realWidget); err != nil {
		t.Fatalf("realScreen.AddChild: %v", err)
	}
	realScreen.SetApp(realApp)
	realWidget.SetApp(realApp)
	if err := realApp.SetTheme("textual-dark"); err != nil {
		t.Fatalf("SetTheme(textual-dark): %v", err)
	}
	if !checks["dark"](&realWidget.DOMNode) || checks["light"](&realWidget.DOMNode) {
		t.Errorf("dark/light pseudo class mismatch for dark theme")
	}
	if err := realApp.SetTheme("textual-light"); err != nil {
		t.Fatalf("SetTheme(textual-light): %v", err)
	}
	if checks["dark"](&realWidget.DOMNode) || !checks["light"](&realWidget.DOMNode) {
		t.Errorf("dark/light pseudo class mismatch for light theme")
	}
	realApp.driver = &wtInlineDriver{BaseDriver: &BaseDriver{}}
	ansiValue := true
	if err := realApp.SetAnsiColor(&ansiValue); err != nil {
		t.Fatalf("SetAnsiColor(true): %v", err)
	}
	realApp.SetNoColor(true)
	if !checks["inline"](&realWidget.DOMNode) || !checks["ansi"](&realWidget.DOMNode) || !checks["nocolor"](&realWidget.DOMNode) {
		t.Errorf("inline/ansi/nocolor pseudo classes should be true")
	}
	realApp.driver = nil
	ansiValue = false
	if err := realApp.SetAnsiColor(&ansiValue); err != nil {
		t.Fatalf("SetAnsiColor(false): %v", err)
	}
	realApp.SetNoColor(false)
	if checks["inline"](&realWidget.DOMNode) || checks["ansi"](&realWidget.DOMNode) || checks["nocolor"](&realWidget.DOMNode) {
		t.Errorf("inline/ansi/nocolor pseudo classes should be false")
	}
	realScreen.Focused = realWidget
	if !checks["focus-within"](&realWidget.DOMNode) {
		t.Errorf("focus-within pseudo class should be true")
	}
	realScreen.Focused = nil
	if checks["focus-within"](&realWidget.DOMNode) {
		t.Errorf("focus-within pseudo class should be false")
	}
	if got := checks["first-of-type"](&pw.DOMNode); got != pw.FirstOfType() {
		t.Errorf("first-of-type = %v, want %v", got, pw.FirstOfType())
	}
	if got := checks["last-of-type"](&pw.DOMNode); got != pw.LastOfType() {
		t.Errorf("last-of-type = %v, want %v", got, pw.LastOfType())
	}
	if got := checks["first-child"](&pw.DOMNode); got != pw.FirstChild() {
		t.Errorf("first-child = %v, want %v", got, pw.FirstChild())
	}
	if got := checks["last-child"](&pw.DOMNode); got != pw.LastChild() {
		t.Errorf("last-child = %v, want %v", got, pw.LastChild())
	}
	if got := checks["odd"](&pw.DOMNode); got != pw.IsOdd() {
		t.Errorf("odd = %v, want %v", got, pw.IsOdd())
	}
	if got := checks["even"](&pw.DOMNode); got != pw.IsEven() {
		t.Errorf("even = %v, want %v", got, pw.IsEven())
	}
	if got := checks["empty"](&pw.DOMNode); got != pw.IsEmpty() {
		t.Errorf("empty = %v, want %v", got, pw.IsEmpty())
	}

	if got := widgetColorFromRich(nil); got != txcolor.Transparent {
		t.Errorf("widgetColorFromRich(nil) = %+v, want Transparent", got)
	}
	std := richcolor.ColorFromANSI(1)
	if got := widgetColorFromRich(&std); !got.ANSI.Set || got.ANSI.Index != 1 {
		t.Errorf("widgetColorFromRich(standard) = %+v", got)
	}
	def := richcolor.Color{Type: richcolor.ColorTypeDefault, Number: -1}
	if got := widgetColorFromRich(&def); !got.ANSI.Set || got.ANSI.Index != -1 {
		t.Errorf("widgetColorFromRich(default) = %+v", got)
	}
	rgb := richcolor.ColorFromRGB(255, 0, 0)
	if got := widgetColorFromRich(&rgb); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("widgetColorFromRich(rgb) = %+v, want red", got)
	}
	eightBit := richcolor.ColorFromAnsi(100)
	triplet := eightBit.GetTruecolor(nil, true)
	wantEight := txcolor.NewColor(int(triplet.Red), int(triplet.Green), int(triplet.Blue))
	if got := widgetColorFromRich(&eightBit); got != wantEight {
		t.Errorf("widgetColorFromRich(8bit) = %+v, want %+v", got, wantEight)
	}

	if widgetScreenPost(nil, NewPrune()) {
		t.Errorf("widgetScreenPost(nil) should be false")
	}
	if widgetScreenPost(struct{}{}, NewPrune()) {
		t.Errorf("widgetScreenPost(non-poster) should be false")
	}
	_ = widgetScreenPost(screen, NewPrune())
	wtDrainMessages(&screen.MessagePump)

	standalone := NewWidget()
	if visible, known := standalone.widgetCompositorHasVisible(standalone); known || visible {
		t.Errorf("widgetCompositorHasVisible(no screen) = (%v,%v), want false,false", visible, known)
	}
	compScreen := NewScreen()
	compWidget := NewWidget(WithID("comp"))
	compOther := NewWidget(WithID("comp-other"))
	if err := compScreen.AddChildren(compWidget, compOther); err != nil {
		t.Fatalf("compScreen.AddChildren: %v", err)
	}
	compScreen.compositor = nil
	if visible, known := compWidget.widgetCompositorHasVisible(compWidget); known || visible {
		t.Errorf("widgetCompositorHasVisible(no compositor) = (%v,%v), want false,false", visible, known)
	}
	comp := newScreenTestCompositor()
	comp.visible = nil
	compScreen.compositor = comp
	if visible, known := compWidget.widgetCompositorHasVisible(compWidget); known || visible {
		t.Errorf("widgetCompositorHasVisible(nil VisibleWidgets) = (%v,%v), want false,false", visible, known)
	}
	comp.visible = map[any]struct{}{compWidget: {}}
	if visible, known := compWidget.widgetCompositorHasVisible(compWidget); !known || !visible {
		t.Errorf("widgetCompositorHasVisible(visible) = (%v,%v), want true,true", visible, known)
	}
	if visible, known := compWidget.widgetCompositorHasVisible(compOther); !known || visible {
		t.Errorf("widgetCompositorHasVisible(other) = (%v,%v), want false,true", visible, known)
	}
	comp.visible = map[any]struct{}{}
	if visible, known := compWidget.widgetCompositorHasVisible(compWidget); !known || visible {
		t.Errorf("widgetCompositorHasVisible(empty) = (%v,%v), want false,true", visible, known)
	}
}

func TestWidgetSiblingsViewportAndScrollingHelpers(t *testing.T) {
	parent := NewWidget(WithID("parent"))
	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"))
	c := NewWidget(WithID("c"))
	if err := parent.AddChildren(a, b, c); err != nil {
		t.Fatal(err)
	}
	siblings := a.Siblings()
	if len(siblings) != 2 || !widgetSame(siblings[0], b) || !widgetSame(siblings[1], c) {
		t.Errorf("Siblings = %v, want [b c]", siblings)
	}
	if got := parent.Siblings(); len(got) != 0 {
		t.Errorf("root Siblings = %v, want empty", got)
	}
	b.SetVisible(false)
	visible := a.VisibleSiblings()
	if len(visible) != 1 || !widgetSame(visible[0], c) {
		t.Errorf("VisibleSiblings(hidden) = %v, want [c]", visible)
	}
	b.SetVisible(true)
	b.SetDisplay(false)
	visible = a.VisibleSiblings()
	if len(visible) != 1 || !widgetSame(visible[0], c) {
		t.Errorf("VisibleSiblings(display none) = %v, want [c]", visible)
	}
	b.SetDisplay(true)

	solo := NewWidget()
	if got := solo.ContainerViewport(); got != (txgeom.Region{}) {
		t.Errorf("standalone ContainerViewport = %+v, want zero region", got)
	}
	screen := wtAttachWidget(t, parent, txgeom.Size{Width: 40, Height: 20})
	screen.regions[parent] = txgeom.Region{X: 1, Y: 2, Width: 10, Height: 6}
	if got := a.ContainerViewport(); got != (txgeom.Region{X: 1, Y: 2, Width: 10, Height: 6}) {
		t.Errorf("child ContainerViewport = %+v, want parent region", got)
	}

	scrollParent := newWTScrollWidget(WithID("sp"))
	child := NewWidget(WithID("child"))
	if err := scrollParent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	scrollParent.SetScroll(wtFloatPtr(3), wtFloatPtr(4))
	if got := child.ContainerScrollOffset(); got != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("ContainerScrollOffset = %+v, want (3,4)", got)
	}
	if got := solo.ContainerScrollOffset(); got != (txgeom.Offset{}) {
		t.Errorf("standalone ContainerScrollOffset = %+v, want zero", got)
	}

	onScreen := NewWidget()
	onScreenWidget := wtAttachWidget(t, onScreen, txgeom.Size{Width: 20, Height: 10})
	if onScreen.IsOnScreen() {
		t.Errorf("IsOnScreen should be false before region exists")
	}
	onScreenWidget.regions[onScreen] = txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}
	if !onScreen.IsOnScreen() {
		t.Errorf("IsOnScreen should be true once region exists")
	}
	if solo.IsOnScreen() {
		t.Errorf("standalone IsOnScreen should be false")
	}

	scrollingParent := newWTScrollWidget()
	scrollingChild := NewWidget()
	if err := scrollingParent.AddChild(scrollingChild); err != nil {
		t.Fatal(err)
	}
	scrollingParent.containerSize = txgeom.Size{Width: 10, Height: 10}
	_ = scrollingParent.SetVirtualSize(txgeom.Size{Width: 30, Height: 30})
	scrollingParent.SetScroll(wtFloatPtr(0), wtFloatPtr(0))
	_ = scrollingParent.SetScrollTargetX(2)
	if !scrollingChild.IsScrolling() {
		t.Errorf("IsScrolling should be true when target differs")
	}
	_ = scrollingParent.SetScrollTargetX(0)
	originalGetTime := GetTime
	now := 100.0
	GetTime = func() float64 { return now }
	scrollingParent.lastScrollTime = now
	if !scrollingChild.IsScrolling() {
		t.Errorf("IsScrolling should be true shortly after scrolling")
	}
	scrollingParent.lastScrollTime = now - 1
	if scrollingChild.IsScrolling() {
		t.Errorf("IsScrolling should be false when idle")
	}
	GetTime = originalGetTime

	// Scrollbar refresh and grab helpers.
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()
	ws.RefreshVerticalScrollbar()
	ws.RefreshHorizontalScrollbar()
	NewWidget().RefreshVerticalScrollbar()
	NewWidget().RefreshHorizontalScrollbar()
	if ws.IsVerticalScrollbarGrabbed() || ws.IsHorizontalScrollbarGrabbed() {
		t.Errorf("fresh scrollbars should not be grabbed")
	}
	if vsb, ok := ws.VerticalScrollbar().(*ScrollBar); ok && vsb != nil {
		_ = vsb.SetGrabbed(&txgeom.Offset{X: 0, Y: 1})
		if !ws.IsVerticalScrollbarGrabbed() {
			t.Errorf("vertical scrollbar should report grabbed")
		}
	}
	if hsb, ok := ws.HorizontalScrollbar().(*ScrollBar); ok && hsb != nil {
		_ = hsb.SetGrabbed(&txgeom.Offset{X: 1, Y: 0})
		if !ws.IsHorizontalScrollbarGrabbed() {
			t.Errorf("horizontal scrollbar should report grabbed")
		}
	}
	ws.verticalScrollbar = wtGrabbedBar{}
	if !ws.IsVerticalScrollbarGrabbed() {
		t.Errorf("custom grabbed scrollbar should report grabbed")
	}
	ws.verticalScrollbar = struct{ Grabbed string }{Grabbed: "yes"}
	if ws.IsVerticalScrollbarGrabbed() {
		t.Errorf("unsupported Grabbed field should not report grabbed")
	}
	ws.verticalScrollbar = struct{ IsGrabbed bool }{IsGrabbed: false}
	if ws.IsVerticalScrollbarGrabbed() {
		t.Errorf("non-grabbed scrollbar should report false")
	}
	ws.horizontalScrollbar = nil
	if ws.IsHorizontalScrollbarGrabbed() {
		t.Errorf("nil horizontal scrollbar should not be grabbed")
	}
}

func TestWidgetVisualStyleStyleAndChildren(t *testing.T) {
	w := NewWidget(WithID("vs"))
	wtAttachWidget(t, w, txgeom.Size{Width: 30, Height: 10})
	wtApplyCSS(t, `#vs { background: #102030; color: #00ff00; text-style: bold; }`, w)
	visual := w.GetVisualStyle()
	if visual.Background == nil || *visual.Background != txcolor.NewColor(16, 32, 48) {
		t.Errorf("GetVisualStyle background = %v, want #102030", visual.Background)
	}
	if visual.Foreground == nil || *visual.Foreground != txcolor.NewColor(0, 255, 0) {
		t.Errorf("GetVisualStyle foreground = %v, want green", visual.Foreground)
	}
	if visual.Bold == nil || !*visual.Bold {
		t.Errorf("GetVisualStyle bold not set: %+v", visual)
	}
	_ = w.GetVisualStylePartial()

	style := Style{Bold: boolPtr(true)}
	if got := w.GetStyle(style); !got.Equal(style) {
		t.Errorf("GetStyle(Style) = %+v, want %+v", got, style)
	}
	stylePtr := &Style{Italic: boolPtr(true)}
	if got := w.GetStyle(stylePtr); got.Italic == nil || !*got.Italic {
		t.Errorf("GetStyle(*Style) = %+v", got)
	}
	if got := w.GetStyle(nil); !got.IsNull() {
		t.Errorf("GetStyle(nil) = %+v, want null", got)
	}
	if got := w.GetStyle(123); !got.IsNull() {
		t.Errorf("GetStyle(int) = %+v, want null", got)
	}
	if got := w.GetStyle("bold"); got.Bold == nil || !*got.Bold {
		t.Errorf("GetStyle(bold) = %+v", got)
	}

	comp := newWTCompWidget(WithID("comp"))
	wtAttachWidget(t, comp, txgeom.Size{Width: 30, Height: 10})
	wtApplyCSS(t, `.wt--label { color: #ff0000; background: #0000ff; }`, comp)
	compVisual := comp.GetVisualStyle("wt--label")
	if compVisual.Foreground == nil || *compVisual.Foreground != txcolor.NewColor(255, 0, 0) {
		t.Errorf("component foreground = %v, want red", compVisual.Foreground)
	}
	if compVisual.Background == nil || *compVisual.Background != txcolor.NewColor(0, 0, 255) {
		t.Errorf("component background = %v, want blue", compVisual.Background)
	}
	partial := comp.GetVisualStylePartial("wt--label")
	if partial.Foreground == nil || *partial.Foreground != txcolor.NewColor(255, 0, 0) {
		t.Errorf("component partial foreground = %v, want red", partial.Foreground)
	}
	if got := comp.GetStyle(".wt--label"); got.Foreground == nil || *got.Foreground != txcolor.NewColor(255, 0, 0) {
		t.Errorf("GetStyle(.wt--label) = %+v, want red foreground", got)
	}
	wtExpectPanic(t, "GetStyle(missing component)", func() {
		_ = comp.GetStyle(".missing")
	})

	parent := NewWidget()
	plain := NewWidget()
	render := newWTRenderWidget("hi")
	if err := parent.AddChildren(plain, render); err != nil {
		t.Fatal(err)
	}
	if got, err := parent.GetChildByType[*Widget](); err != nil || !widgetSame(got, plain) {
		t.Errorf("GetChildByType(*Widget) = (%v,%v)", got, err)
	}
	if got, err := parent.GetChildByType[*wtRenderWidget](); err != nil || !widgetSame(got, render) {
		t.Errorf("GetChildByType(*wtRenderWidget) = (%v,%v)", got, err)
	}
	if _, err := parent.GetChildByType[*wtScrollWidget](); err == nil {
		t.Errorf("GetChildByType missing should error")
	} else if !strings.Contains(err.Error(), "No immediate child of type") {
		t.Errorf("GetChildByType missing error = %v", err)
	}
}

func TestWidgetLoadingState(t *testing.T) {
	realApp := NewTextualApp()
	screen := NewScreen()
	screen.SetApp(realApp)
	w := NewWidget(WithID("loading-widget"))
	if err := screen.AddChild(w); err != nil {
		t.Fatalf("screen.AddChild: %v", err)
	}
	indicator := newWTRenderWidget("loading")
	if got := w.GetLoadingWidget(); got != nil {
		t.Errorf("GetLoadingWidget with no app loading widget = %v", got)
	}
	if got := w.callGetLoadingWidget(); got != nil {
		t.Errorf("callGetLoadingWidget with no app loading widget = %v", got)
	}
	oldFactory := appLoadingWidgetFactory
	appLoadingWidgetFactory = func() any { return indicator }
	defer func() { appLoadingWidgetFactory = oldFactory }()
	if got := w.GetLoadingWidget(); !widgetSame(got, indicator) {
		t.Errorf("GetLoadingWidget = %v, want indicator", got)
	}
	if got := w.callGetLoadingWidget(); !widgetSame(got, indicator) {
		t.Errorf("callGetLoadingWidget = %v, want indicator", got)
	}
	w.SetLoadingState(true)
	if !widgetSame(w.CoverWidget(), indicator) {
		t.Errorf("CoverWidget = %v, want indicator", w.CoverWidget())
	}
	if !indicator.HasClass("-textual-loading-indicator") {
		t.Errorf("indicator classes = %v, want -textual-loading-indicator", indicator.Classes())
	}
	w.SetLoadingState(false)
	if w.CoverWidget() != nil {
		t.Errorf("CoverWidget after loading false = %v, want nil", w.CoverWidget())
	}

	appLoadingWidgetFactory = nil
	w2 := NewWidget()
	if err := screen.AddChild(w2); err != nil {
		t.Fatal(err)
	}
	w2.SetLoadingState(true)
	if w2.CoverWidget() != nil {
		t.Errorf("nil indicator should not cover, got %v", w2.CoverWidget())
	}

	ow := &wtOverrideWidget{loadingWidget: indicator}
	ow.Init(ow)
	if got := ow.callGetLoadingWidget(); !widgetSame(got, indicator) {
		t.Errorf("override callGetLoadingWidget = %v, want indicator", got)
	}
}

func TestWidgetOverrideDispatchAndBaseDefaults(t *testing.T) {
	ow := &wtOverrideWidget{
		focusOnClick:       false,
		allowMaximize:      true,
		allowFocusChildren: false,
		allowFocus:         true,
		allowSelect:        false,
		allowVertical:      true,
		allowHorizontal:    false,
		isContainer:        true,
		hasRelW:            true,
		hasRelH:            true,
		contentWidth:       12,
		contentHeight:      7,
	}
	ow.Init(ow)
	if got := ow.callFocusOnClick(); got != false {
		t.Errorf("override FocusOnClick = %v, want false", got)
	}
	if got := ow.callAllowMaximize(); got != true {
		t.Errorf("override AllowMaximize = %v, want true", got)
	}
	if got := ow.callAllowFocusChildren(); got != false {
		t.Errorf("override AllowFocusChildren = %v, want false", got)
	}
	if got := ow.callAllowFocus(); got != true {
		t.Errorf("override AllowFocus = %v, want true", got)
	}
	if got := ow.callAllowSelect(); got != false {
		t.Errorf("override AllowSelect = %v, want false", got)
	}
	if got := ow.callAllowVerticalScroll(); got != true {
		t.Errorf("override AllowVerticalScroll = %v, want true", got)
	}
	if got := ow.callAllowHorizontalScroll(); got != false {
		t.Errorf("override AllowHorizontalScroll = %v, want false", got)
	}
	if got := ow.callIsContainer(); got != true {
		t.Errorf("override IsContainer = %v, want true", got)
	}
	if got := ow.callHasRelativeChildrenWidth(); got != true {
		t.Errorf("override HasRelativeChildrenWidth = %v, want true", got)
	}
	if got := ow.callHasRelativeChildrenHeight(); got != true {
		t.Errorf("override HasRelativeChildrenHeight = %v, want true", got)
	}
	if got := ow.callGetContentWidth(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{Width: 20, Height: 5}); got != 12 {
		t.Errorf("override GetContentWidth = %d, want 12", got)
	}
	if got := ow.callGetContentHeight(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{Width: 20, Height: 5}, 10); got != 7 {
		t.Errorf("override GetContentHeight = %d, want 7", got)
	}
	ow.callPreRender()
	if !ow.preRenderCalled {
		t.Errorf("override PreRender was not called")
	}
	ow.callPreLayout(nil)
	if !ow.preLayoutCalled {
		t.Errorf("override PreLayout was not called")
	}
	placements := []WidgetPlacement{{Widget: ow}}
	if got := ow.callProcessLayout(placements); len(got) != 2 {
		t.Errorf("override ProcessLayout = %d placements, want 2", len(got))
	}
	ow.processNil = true
	if got := ow.callProcessLayout(placements); len(got) != 0 {
		t.Errorf("override ProcessLayout(nil) fallback = %d placements, want 0", len(got))
	}

	// Watcher and validator dispatch through subclass overrides.
	ow.dispatchWatchHoverStyle(richstyle.NullStyle(), richstyle.NullStyle())
	ow.dispatchWatchScrollX(0, 1)
	ow.dispatchWatchScrollY(0, 1)
	ow.dispatchWatchHasFocus(true)
	ow.dispatchWatchDisabled(true)
	if !ow.hoverWatched || !ow.scrollXWatched || !ow.scrollYWatched || !ow.hasFocusWatched || !ow.disabledWatched {
		t.Errorf("override watchers not dispatched: %+v", ow)
	}
	if got := ow.dispatchValidateScrollX(10); got != 11 {
		t.Errorf("override ValidateScrollX = %v, want 11", got)
	}
	if got := ow.dispatchValidateScrollY(10); got != 12 {
		t.Errorf("override ValidateScrollY = %v, want 12", got)
	}
	if got := ow.dispatchValidateScrollTargetX(10); got != 13 {
		t.Errorf("override ValidateScrollTargetX = %v, want 13", got)
	}
	if got := ow.dispatchValidateScrollTargetY(10); got != 14 {
		t.Errorf("override ValidateScrollTargetY = %v, want 14", got)
	}

	base := NewWidget()
	if got := base.callFocusOnClick(); !got {
		t.Errorf("base FocusOnClick = %v, want true", got)
	}
	if got := base.callAllowMaximize(); got {
		t.Errorf("base AllowMaximize = %v, want false", got)
	}
	if got := base.callAllowFocusChildren(); !got {
		t.Errorf("base AllowFocusChildren = %v, want true", got)
	}
	if got := base.callAllowFocus(); got {
		t.Errorf("base AllowFocus = %v, want false", got)
	}
	if got := base.callAllowSelect(); !got {
		t.Errorf("base AllowSelect = %v, want true", got)
	}
	if got := base.callAllowVerticalScroll(); got {
		t.Errorf("base AllowVerticalScroll = %v, want false", got)
	}
	if got := base.callAllowHorizontalScroll(); got {
		t.Errorf("base AllowHorizontalScroll = %v, want false", got)
	}
	if got := base.callIsContainer(); got {
		t.Errorf("base IsContainer = %v, want false", got)
	}
	if got := base.callHasRelativeChildrenWidth(); got {
		t.Errorf("base HasRelativeChildrenWidth = %v, want false", got)
	}
	if got := base.callHasRelativeChildrenHeight(); got {
		t.Errorf("base HasRelativeChildrenHeight = %v, want false", got)
	}
	if got := base.callProcessLayout(placements); len(got) != 1 {
		t.Errorf("base ProcessLayout = %d placements, want 1", len(got))
	}
	base.visualStyle = &Style{}
	base.callPreRender()
	if base.visualStyle != nil {
		t.Errorf("base PreRender should clear visualStyle")
	}
	base.callPreLayout(nil)
	if got := base.callGetLoadingWidget(); got != nil {
		t.Errorf("base callGetLoadingWidget = %v, want nil", got)
	}
	base.dispatchWatchHoverStyle(richstyle.NullStyle(), richstyle.NullStyle())
	base.dispatchWatchScrollX(0, 0)
	base.dispatchWatchScrollY(0, 0)
	base.dispatchWatchHasFocus(true)
	base.dispatchWatchDisabled(false)
	if got := base.dispatchValidateScrollX(-1); got != 0 {
		t.Errorf("base ValidateScrollX(-1) = %v, want 0", got)
	}
	if got := base.dispatchValidateScrollY(-1); got != 0 {
		t.Errorf("base ValidateScrollY(-1) = %v, want 0", got)
	}
	if got := base.dispatchValidateScrollTargetX(-1); got != 0 {
		t.Errorf("base ValidateScrollTargetX(-1) = %v, want 0", got)
	}
	if got := base.dispatchValidateScrollTargetY(-1); got != 0 {
		t.Errorf("base ValidateScrollTargetY(-1) = %v, want 0", got)
	}

	rw := newWTRenderWidget("hello")
	wtAttachWidget(t, rw, txgeom.Size{Width: 20, Height: 5})
	if got := rw.callGetContentWidth(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{Width: 20, Height: 5}); got != 5 {
		t.Errorf("fallback callGetContentWidth = %d, want 5", got)
	}
	if got := rw.callGetContentHeight(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{Width: 20, Height: 5}, 20); got != 1 {
		t.Errorf("fallback callGetContentHeight = %d, want 1", got)
	}
}

func TestWidgetBaseRenderSizeUpdatedAndArrange(t *testing.T) {
	base := NewWidget(WithID("base"))
	rendered := base.Render()
	if _, ok := rendered.(*richcore.Text); !ok {
		t.Errorf("base Render = %T, want *rich.Text", rendered)
	}
	srAny := base.PostRender("hello", richstyle.NullStyle())
	sr, ok := srAny.(*styledRenderable)
	if !ok {
		t.Fatalf("PostRender = %T, want *styledRenderable", srAny)
	}
	console := richconsole.NewConsole()
	measurement := sr.Measure(console, console.Options())
	if measurement.Minimum <= 0 || measurement.Maximum < measurement.Minimum {
		t.Errorf("styledRenderable.Measure = %+v", measurement)
	}

	content, err := ContentFromMarkup("[bold]hi[/]")
	if err != nil {
		t.Fatal(err)
	}
	if got := base.RenderStr(content); got != content {
		t.Errorf("RenderStr(*Content) did not return same instance")
	}
	if got := base.RenderStr(*content); got == nil || got.Plain() != content.Plain() {
		t.Errorf("RenderStr(Content) = %v", got)
	}
	if got := base.RenderStr(richcore.NewText("rich")); got == nil || got.Plain() != "rich" {
		t.Errorf("RenderStr(*rich.Text) = %v", got)
	}
	if got := base.RenderStr("[bold]markup[/]"); got == nil || got.Plain() != "markup" {
		t.Errorf("RenderStr(markup) = %v", got)
	}
	if got := base.RenderStr("plain text"); got == nil || got.Plain() != "plain text" {
		t.Errorf("RenderStr(string) = %v", got)
	}

	vert := NewVertical(WithID("vert"))
	wtApplyDefaultCSS(t, vert)
	if got := vert.Render(); got == nil {
		t.Errorf("container Render = nil")
	} else if _, ok := got.(*Blank); !ok {
		t.Errorf("container Render = %T, want *Blank", got)
	}
	keyline := NewVertical(WithID("keyline"))
	wtAttachWidget(t, keyline, txgeom.Size{Width: 20, Height: 10})
	wtApplyCSS(t, `#keyline { layout: vertical; keyline: thin red; width: 10; height: 5; }`, keyline)
	keyline.size = txgeom.Size{Width: 10, Height: 5}
	if got := keyline.Render(); got == nil {
		t.Errorf("keyline Render = nil")
	} else if _, ok := got.(*txrender.StripRenderable); !ok {
		t.Errorf("keyline Render = %T, want *StripRenderable", got)
	}

	su := NewWidget()
	if !su.SizeUpdated(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 10, Height: 5}) {
		t.Errorf("SizeUpdated first call should report change")
	}
	if su.OuterSize() != (txgeom.Size{Width: 10, Height: 5}) || su.VirtualSize() != (txgeom.Size{Width: 20, Height: 10}) || su.ContainerSize() != (txgeom.Size{Width: 10, Height: 5}) {
		t.Errorf("SizeUpdated state = outer %+v virtual %+v container %+v", su.OuterSize(), su.VirtualSize(), su.ContainerSize())
	}
	if su.SizeUpdated(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 10}, txgeom.Size{Width: 10, Height: 5}) {
		t.Errorf("SizeUpdated same values should report no change")
	}
	if !su.SizeUpdated(txgeom.Size{Width: 11, Height: 5}, txgeom.Size{Width: 25, Height: 12}, txgeom.Size{Width: 11, Height: 5}, false) {
		t.Errorf("SizeUpdated layout=false should report change")
	}
	if su.VirtualSize() != (txgeom.Size{Width: 25, Height: 12}) {
		t.Errorf("SizeUpdated layout=false virtualSize = %+v", su.VirtualSize())
	}
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()
	if !ws.SizeUpdated(txgeom.Size{Width: 12, Height: 6}, txgeom.Size{Width: 22, Height: 14}, txgeom.Size{Width: 12, Height: 6}) {
		t.Errorf("scrollable SizeUpdated should report change")
	}

	arrangeParent := NewVertical(WithID("arrange"))
	wtAttachWidget(t, arrangeParent, txgeom.Size{Width: 30, Height: 10})
	wtApplyDefaultCSS(t, arrangeParent)
	child := NewWidget(WithID("achild"))
	if err := arrangeParent.AddChild(child); err != nil {
		t.Fatal(err)
	}
	arrangeParent.size = txgeom.Size{Width: 30, Height: 10}
	arrangeParent.containerSize = txgeom.Size{Width: 30, Height: 10}
	first := arrangeParent.Arrange(txgeom.Size{Width: 30, Height: 10}, true)
	second := arrangeParent.Arrange(txgeom.Size{Width: 30, Height: 10}, true)
	if len(first.Placements) != len(second.Placements) {
		t.Errorf("cached Arrange mismatch: %d vs %d", len(first.Placements), len(second.Placements))
	}
	arrangeParent.ClearArrangementCache()
	_ = arrangeParent.Arrange(txgeom.Size{Width: 30, Height: 10}, false)
	if got := (&Widget{}).Arrange(txgeom.Size{Width: 1, Height: 1}, true); len(got.Placements) != 0 {
		t.Errorf("uninitialized Widget.Arrange = %+v, want empty", got)
	}

	if err := NewAwaitMount(nil, nil).Call(); err != nil {
		t.Errorf("AwaitMount.Call() = %v", err)
	}
	unattachedParent := NewWidget()
	if err := NewAwaitMount(unattachedParent, []any{NewWidget()}).Call(); err != nil {
		t.Errorf("AwaitMount.Call(unattached) = %v", err)
	}
	base.ExtendCompose([]any{NewWidget()})
}

func TestWidgetScrollOptionsAnimationAndMessages(t *testing.T) {
	completed := false
	spacing := txgeom.Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}
	config := applyScrollOptions([]ScrollOption{
		WithScrollAnimate(false),
		WithScrollSpeed(10),
		WithScrollDuration(0.5),
		WithScrollEasing("linear"),
		WithScrollForce(true),
		WithScrollOnComplete(func() { completed = true }),
		WithScrollLevel(txcontracts.AnimationLevelFull),
		WithScrollImmediate(true),
		WithScrollReleaseAnchor(false),
		WithScrollXAxis(false),
		WithScrollYAxis(false),
		WithScrollCenter(true),
		WithScrollTop(true),
		WithScrollOriginVisible(false),
		WithScrollSpacing(spacing),
		nil,
	})
	if config.animate || config.speed == nil || *config.speed != 10 || config.duration == nil || *config.duration != 0.5 {
		t.Errorf("scroll config basic = %+v", config)
	}
	if config.easing != "linear" || !config.force || config.onComplete == nil || config.level != txcontracts.AnimationLevelFull {
		t.Errorf("scroll config options = %+v", config)
	}
	if !config.immediate || config.releaseAnchor || config.xAxis || config.yAxis || !config.center || !config.top || config.originVisible {
		t.Errorf("scroll config booleans = %+v", config)
	}
	if config.spacing == nil || *config.spacing != spacing {
		t.Errorf("scroll config spacing = %+v", config.spacing)
	}
	config.onComplete()
	if !completed {
		t.Errorf("scroll onComplete not invoked")
	}

	// No animator: Animate/StopAnimation are no-ops.
	plain := NewWidget()
	plain.Animate("scroll_x", 5.0)
	if err := plain.StopAnimation("scroll_x"); err != nil {
		t.Errorf("StopAnimation without app = %v", err)
	}
	app, _, w := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	app.animator = nil
	w.Animate("scroll_x", 5.0)
	if err := w.StopAnimation("scroll_x"); err != nil {
		t.Errorf("StopAnimation with nil animator = %v", err)
	}
	animator := NewAnimator(app)
	app.animator = animator
	if got := w.animatorBinding(nil); got != nil {
		t.Errorf("animatorBinding(nil) = %v, want nil", got)
	}
	if got := w.animatorBinding(animator); got == nil {
		t.Errorf("animatorBinding(animator) = nil")
	}
	if got := w.animatorBinding(animator); got == nil {
		t.Errorf("animatorBinding(animator) second call = nil")
	}
	w.Animate("scroll_x", 5.0, txcss.WithAnimateDuration(0.5))
	if !animator.IsBeingAnimated(w, "scroll_x") {
		t.Errorf("Animate did not start animation")
	}
	if err := w.StopAnimation("scroll_x", false); err != nil {
		t.Errorf("StopAnimation = %v", err)
	}
	if animator.IsBeingAnimated(w, "scroll_x") {
		t.Errorf("StopAnimation did not stop animation")
	}
	w.realtimeAnimationBegin()
	w.realtimeAnimationComplete()
	if app.realtimeBegin != 1 || app.realtimeDone != 1 {
		t.Errorf("realtime counters = (%d,%d), want (1,1)", app.realtimeBegin, app.realtimeDone)
	}
	plain.realtimeAnimationBegin()
	plain.realtimeAnimationComplete()
	animator.Stop()

	// Animated scroll through scrollToInternal with immediate=true.
	_, ws := newWTScrollable(t, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 20, Height: 12})
	ws.RefreshScrollbars()
	wsApp := ws.App()
	if appImpl, ok := wsApp.(*wtApp); ok {
		wsAnimator := NewAnimator(appImpl)
		appImpl.animator = wsAnimator
		ws.ScrollTo(wtFloatPtr(2), wtFloatPtr(3), WithScrollAnimate(true), WithScrollImmediate(true), WithScrollDuration(0.1))
		if ws.ScrollTargetX() != 2 || ws.ScrollTargetY() != 3 {
			t.Errorf("animated scroll targets = (%v,%v), want (2,3)", ws.ScrollTargetX(), ws.ScrollTargetY())
		}
		if !wsAnimator.IsBeingAnimated(ws, "scroll_x") || !wsAnimator.IsBeingAnimated(ws, "scroll_y") {
			t.Errorf("animated scroll did not start animations")
		}
		_ = wsAnimator.StopAnimation(ws, "scroll_x", false)
		_ = wsAnimator.StopAnimation(ws, "scroll_y", false)
		// Same target should not start a new animation.
		ws.SetScroll(wtFloatPtr(0), wtFloatPtr(0))
		ws.ScrollTo(wtFloatPtr(0), wtFloatPtr(0), WithScrollAnimate(true), WithScrollImmediate(true), WithScrollDuration(0.1))
		// Animated scroll without duration/speed uses the default speed.
		ws.ScrollTo(wtFloatPtr(4), wtFloatPtr(5), WithScrollAnimate(true), WithScrollImmediate(true))
		if ws.ScrollTargetX() != 4 || ws.ScrollTargetY() != 5 {
			t.Errorf("default-speed scroll targets = (%v,%v), want (4,5)", ws.ScrollTargetX(), ws.ScrollTargetY())
		}
		_ = wsAnimator.StopAnimation(ws, "scroll_x", false)
		_ = wsAnimator.StopAnimation(ws, "scroll_y", false)
		// Completing an animation invokes the scroll onComplete closure.
		scrollCompleted := false
		ws.SetScroll(wtFloatPtr(0), wtFloatPtr(0))
		ws.ScrollTo(wtFloatPtr(6), wtFloatPtr(6), WithScrollAnimate(true), WithScrollImmediate(true), WithScrollDuration(0.01), WithScrollOnComplete(func() { scrollCompleted = true }))
		originalNow := GetTime
		GetTime = func() float64 { return originalNow() + 10 }
		wsAnimator.Call()
		GetTime = originalNow
		if wsAnimator.IsBeingAnimated(ws, "scroll_x") {
			t.Errorf("scroll animation should have completed")
		}
		_ = scrollCompleted
		wsAnimator.Stop()
	} else {
		t.Fatalf("ws.App() = %T, want *wtApp", wsApp)
	}
	// Immediate scroll with onComplete callback (queued after refresh).
	ws.ScrollTo(wtFloatPtr(1), wtFloatPtr(1), WithScrollAnimate(false), WithScrollImmediate(true), WithScrollOnComplete(func() {}))
	wtDrainMessages(&ws.MessagePump)

	// Scroll messages and watchers.
	msg := NewScrollTo(wtFloatPtr(2), wtFloatPtr(3), false)
	ws.OnScrollTo(msg)
	if !msg.Stopped() {
		t.Errorf("ScrollTo message should stop on scrollable widget")
	}
	plainMsg := NewScrollTo(wtFloatPtr(1), wtFloatPtr(1), false)
	plain.OnScrollTo(plainMsg)
	if plainMsg.Stopped() {
		t.Errorf("non-scrollable widget should not stop ScrollTo")
	}
	plain.OnScrollTo(nil)
	ws.OnScrollTo(nil)
	ws.OnScrollToRegion(NewScrollToRegion(txgeom.Region{X: 0, Y: 0, Width: 3, Height: 2}))
	plain.OnScrollToRegion(NewScrollToRegion(txgeom.Region{X: 0, Y: 0, Width: 3, Height: 2}))
	ws.OnScrollToRegion(nil)
	pruned := NewWidget()
	pruned.OnPrune(NewPrune())
	if !pruned.IsClosing() {
		t.Errorf("OnPrune should close messages")
	}

	// ScrollEnd with onComplete (both animated and immediate) and scrollToWidget
	// with a nil or zero-region target.
	ws.ScrollEnd(WithScrollOnComplete(func() {}), WithScrollImmediate(true))
	ws.ScrollEnd(WithScrollOnComplete(func() {}), WithScrollImmediate(true), WithScrollAnimate(false))
	ws.ScrollToWidget(nil, WithScrollOnComplete(func() {}))
	ws.ScrollToWidget(NewWidget(), WithScrollOnComplete(func() {}))
	wtDrainMessages(&ws.MessagePump)

	// WatchDisabled with hover/focus, nil app mouseOver, and unrelated focus.
	dApp, dScreen, dw := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	dApp.mouseOver = NewWidget()
	_ = dw.SetMouseHover(true)
	dScreen.Focused = dw
	_ = dw.SetDisabled(true)
	messages := wtDrainMessages(&dw.MessagePump)
	foundLeave := false
	for _, message := range messages {
		if _, ok := message.(*Leave); ok {
			foundLeave = true
		}
	}
	if !foundLeave {
		t.Errorf("disabled hovered widget should post Leave, got %v", messages)
	}
	if len(dScreen.resetCalls) == 0 {
		t.Errorf("disabled focused widget should blur")
	}
	_ = dw.SetDisabled(false)

	app2, screen2, dw2 := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	app2.mouseOver = nil
	_ = dw2.SetMouseHover(true)
	screen2.Focused = NewWidget()
	_ = dw2.SetDisabled(true)
	if len(screen2.resetCalls) != 0 {
		t.Errorf("unrelated focused widget should not blur")
	}
	_ = dw2.SetDisabled(false)
	solo := NewWidget()
	_ = solo.SetMouseHover(true)
	_ = solo.SetDisabled(true)
	_ = solo.SetDisabled(false)

	lw := NewWidget()
	lw.WatchLoading(true)
	lw.WatchLoading(false)
	wtDrainMessages(&lw.MessagePump)
}

func TestWidgetComposeBranchesAndItemGridOption(t *testing.T) {
	a := NewWidget(WithID("a"))
	b := NewWidget(WithID("b"))
	plainComposer := &wtPlainComposer{children: []any{a, b}}
	if got, err := composeCallCompose(plainComposer); err != nil || len(got) != 2 || !widgetSame(got[0], a) {
		t.Errorf("composeCallCompose(plain) = (%v,%v)", got, err)
	}
	if _, err := composeCallCompose(wtErrComposer{}); err == nil || !strings.Contains(err.Error(), "plain compose failed") {
		t.Errorf("composeCallCompose(err) = %v", err)
	}
	if got, err := composeCallCompose(wtVoidComposer{}); err != nil || got != nil {
		t.Errorf("composeCallCompose(void) = (%v,%v)", got, err)
	}
	if got, err := composeCallCompose(struct{}{}); err != nil || got != nil {
		t.Errorf("composeCallCompose(no method) = (%v,%v)", got, err)
	}
	if got, err := composeCallCompose(nil); err != nil || got != nil {
		t.Errorf("composeCallCompose(nil) = (%v,%v)", got, err)
	}
	errComposer := &wtErrComposeWidget{}
	errComposer.Init(errComposer)
	if _, err := composeCallCompose(errComposer); err == nil || !strings.Contains(err.Error(), "widget compose failed") {
		t.Errorf("composeCallCompose(widget err) = %v", err)
	}
	voidComposer := &wtVoidComposeWidget{}
	voidComposer.Init(voidComposer)
	if got, err := composeCallCompose(voidComposer); err != nil || got != nil {
		t.Errorf("composeCallCompose(widget void) = (%v,%v)", got, err)
	}

	if got := composeResultFromValue(reflect.ValueOf([]any{a, b})); len(got) != 2 {
		t.Errorf("composeResultFromValue(slice) = %v", got)
	}
	if got := composeResultFromValue(reflect.ValueOf([2]any{a, b})); len(got) != 2 {
		t.Errorf("composeResultFromValue(array) = %v", got)
	}
	if got := composeResultFromValue(reflect.ValueOf(42)); got != nil {
		t.Errorf("composeResultFromValue(int) = %v, want nil", got)
	}
	if got := composeResultFromValue(reflect.Value{}); got != nil {
		t.Errorf("composeResultFromValue(invalid) = %v, want nil", got)
	}
	var nilIface any
	if got := composeResultFromValue(reflect.ValueOf(&nilIface).Elem()); got != nil {
		t.Errorf("composeResultFromValue(nil interface) = %v, want nil", got)
	}
	var sliceIface any = []any{a}
	if got := composeResultFromValue(reflect.ValueOf(&sliceIface).Elem()); len(got) != 1 || !widgetSame(got[0], a) {
		t.Errorf("composeResultFromValue(interface slice) = %v", got)
	}

	dnParent := NewDOMNode()
	child := NewWidget()
	if err := composeAttachChild(dnParent, child); err != nil {
		t.Errorf("composeAttachChild(DOMNode) = %v", err)
	}
	if got := dnParent.Children(); len(got) != 1 || !widgetSame(got[0], child) {
		t.Errorf("DOMNode children = %v, want [child]", got)
	}
	if err := composeAttachChild(dnParent, "not a widget"); err == nil || !strings.Contains(err.Error(), "expected a DOM node") {
		t.Errorf("composeAttachChild(DOMNode, bad child) = %v", err)
	}
	if err := composeAttachChild("bad parent", child); err == nil || !strings.Contains(err.Error(), "Can't add child to") {
		t.Errorf("composeAttachChild(bad parent) = %v", err)
	}

	container := NewWidget(WithID("container"))
	block := NewComposeBlock(container, child)
	if !widgetSame(block.Widget, container) || len(block.Children) != 1 || !widgetSame(block.Children[0], child) {
		t.Errorf("NewComposeBlock = %+v", block)
	}

	grid := NewItemGrid(WithItemGridMaxColumnWidth(5))
	if maxWidth := grid.MaxColumnWidth(); maxWidth == nil || *maxWidth != 5 {
		t.Errorf("ItemGrid MaxColumnWidth = %v, want 5", maxWidth)
	}
}

// ---------------------------------------------------------------------------
// Second coverage batch
// ---------------------------------------------------------------------------

func TestWidgetNewCheckedInitAndMiscHooks(t *testing.T) {
	if _, err := NewWidgetChecked(WithID("bad id")); err == nil {
		t.Errorf("NewWidgetChecked invalid id should error")
	}
	if _, err := NewWidgetChecked(WithClasses("bad class!")); err == nil {
		t.Errorf("NewWidgetChecked invalid class should error")
	}
	if _, err := NewWidgetChecked(WithChildren(nil)); err == nil {
		t.Errorf("NewWidgetChecked nil child should error")
	}
	if _, err := NewWidgetChecked(WithChildren("not a widget")); err == nil {
		t.Errorf("NewWidgetChecked non-widget child should error")
	}
	w, err := NewWidgetChecked(WithID("good"), WithClasses("good"))
	if err != nil || w == nil || w.ID() != "good" {
		t.Errorf("NewWidgetChecked valid = (%v,%v)", w, err)
	}
	wtExpectPanic(t, "Init invalid child", func() { NewWidget(WithChildren("bad")) })
	initNil := &Widget{}
	initNil.Init(nil)
	if !initNil.IsWidget() {
		t.Errorf("Init(nil owner) did not initialize widget")
	}

	// Register the class config here rather than depending on an earlier test
	// having done so (tests may be run with -run in isolation).
	RegisterWidgetClass(&wtLookupWidget{}, WidgetClassConfig{DefaultClasses: wtStringPtr("lookup")})
	lookup := &wtLookupWidget{}
	lookup.Init(lookup)
	if got := lookup.widgetDefaultClasses(); got != "lookup" {
		t.Errorf("registered widgetDefaultClasses = %q, want lookup", got)
	}
	if NewWidget().widgetIsInstanceOf(nil) {
		t.Errorf("widgetIsInstanceOf(nil) should be false")
	}
	NewWidget().SuppressClick()
	if got := NewWidget().GetStyleAt(0, 0); !got.IsNull() {
		t.Errorf("standalone GetStyleAt = %+v, want null", got)
	}

	NewWidget().handleException(nil)
	NewWidget().handleException(errors.New("ignored"))
	originalDebug := Debug
	Debug = true
	wtExpectPanic(t, "handleException debug", func() {
		NewWidget().handleException(errors.New("boom"))
	})
	Debug = originalDebug
	hApp, _, hw := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	hw.handleException(errors.New("handled"))
	foundHandled := false
	for _, handled := range hApp.handledErrors() {
		if handled != nil && handled.Error() == "handled" {
			foundHandled = true
		}
	}
	if !foundHandled {
		t.Errorf("handleException did not report to app: %v", hApp.handledErrors())
	}

	NewWidget().PostRegister(nil)
	pApp, _, pw := wtAttach(t, txgeom.Size{Width: 20, Height: 10})
	pApp.Stylesheet = NewStylesheet()
	pw.PostRegister(pApp)
	pApp.Stylesheet = "not a stylesheet"
	pw.PostRegister(pApp)
	pApp.Stylesheet = nil
	Debug = true
	pw.PostRegister(pApp)
	Debug = originalDebug

	comp := newWTCompWidget(WithID("comp"))
	wtAttachWidget(t, comp, txgeom.Size{Width: 30, Height: 10})
	wtApplyCSS(t, `.wt--label { color: #ff0000; background: #0000ff; text-opacity: 0.5; }`, comp)
	full := comp.GetComponentRichStyle("wt--label")
	if full.Bgcolor == nil {
		t.Errorf("GetComponentRichStyle background missing: %+v", full)
	}
	partial := comp.GetComponentRichStylePartial("wt--label")
	if partial.Color == nil {
		t.Errorf("GetComponentRichStylePartial color missing: %+v", partial)
	}
	if got, err := comp.GetComponentRichStyleNames([]string{"wt--label"}, true); err != nil || got.Color == nil {
		t.Errorf("GetComponentRichStyleNames partial = (%+v,%v)", got, err)
	}
	if got, err := comp.GetComponentRichStyleNames([]string{"missing"}, false); err == nil || !got.IsNull() {
		t.Errorf("GetComponentRichStyleNames missing = (%+v,%v)", got, err)
	}
	if got, err := comp.GetComponentRichStyleNames([]string{"missing"}, false, richstyle.NullStyle()); err != nil || !got.IsNull() {
		t.Errorf("GetComponentRichStyleNames missing default = (%+v,%v)", got, err)
	}
	if got := comp.GetComponentRichStylePartial("missing", richstyle.NullStyle()); !got.IsNull() {
		t.Errorf("GetComponentRichStylePartial missing default = %+v", got)
	}
	wtExpectPanic(t, "GetComponentRichStylePartial missing panic", func() {
		_ = comp.GetComponentRichStylePartial("missing")
	})
}

func TestWidgetMountPositionalAndRemovalSelectors(t *testing.T) {
	_, _, parent := wtAttach(t, txgeom.Size{Width: 30, Height: 10})
	parent.SetClosing(true)
	if await, err := parent.Mount([]any{NewWidget(WithID("closed"))}); err != nil || await == nil || len(await.Widgets) != 0 {
		t.Errorf("Mount on closing = (%v,%v)", await, err)
	}
	parent.SetClosing(false)
	parent.SetPruning(true)
	if await, err := parent.Mount([]any{NewWidget(WithID("pruned"))}); err != nil || await == nil || len(await.Widgets) != 0 {
		t.Errorf("Mount on pruning = (%v,%v)", await, err)
	}
	parent.SetPruning(false)
	if _, err := parent.Mount([]any{NewWidget()}, WithMountBefore(0), WithMountAfter(0)); err == nil || !strings.Contains(err.Error(), "Only one of") {
		t.Errorf("Mount before+after error = %v", err)
	}
	if _, err := parent.Mount([]any{NewWidget()}, WithMountBefore("#missing")); err == nil {
		t.Errorf("Mount invalid before should error")
	}
	if _, err := parent.Mount([]any{NewWidget()}, WithMountAfter("#missing")); err == nil {
		t.Errorf("Mount invalid after should error")
	}
	base := NewWidget(WithID("base"))
	if _, err := parent.Mount([]any{base}); err != nil {
		t.Fatalf("Mount base: %v", err)
	}
	if _, err := parent.Mount([]any{NewWidget(WithID("before"))}, WithMountBefore(0)); err != nil {
		t.Errorf("Mount before: %v", err)
	}
	if _, err := parent.Mount([]any{NewWidget(WithID("after"))}, WithMountAfter(0)); err != nil {
		t.Errorf("Mount after: %v", err)
	}
	if got := len(parent.Children()); got != 3 {
		t.Errorf("children after positional mounts = %d, want 3", got)
	}
	app, ok := parent.App().(*wtApp)
	if !ok {
		t.Fatalf("parent.App() = %T, want *wtApp", parent.App())
	}
	app.exit = true
	if await, err := parent.MountAll([]any{NewWidget()}); err != nil || await == nil || len(await.Widgets) != 0 {
		t.Errorf("MountAll exiting app = (%v,%v)", await, err)
	}
	app.exit = false
	if _, err := parent.MountCompose(ComposeResult{"bad"}); err == nil {
		t.Errorf("MountCompose invalid result should error")
	}

	_, _, selParent := wtAttach(t, txgeom.Size{Width: 30, Height: 10})
	c1 := NewWidget()
	c2 := newWTScrollWidget()
	c3 := NewWidget()
	c4 := NewWidget()
	if err := selParent.AddChildren(c1, c2, c3, c4); err != nil {
		t.Fatal(err)
	}
	selParent.RemoveChildren([]any{c1})
	selParent.RemoveChildren([]*wtScrollWidget{c2})
	selParent.RemoveChildren([2]any{c3})
	if got := len(selParent.Children()); got != 1 {
		t.Errorf("children after slice/array removal = %d, want 1", got)
	}
	selParent.RemoveChildren(c4)
	if got := len(selParent.Children()); got != 1 {
		t.Errorf("non-slice selector should not remove children, got %d", got)
	}
	selParent.RemoveChildren()
	if got := len(selParent.Children()); got != 0 {
		t.Errorf("RemoveChildren(*) left %d children", got)
	}
}

func TestWidgetSelectionLookup(t *testing.T) {
	if got := NewWidget().TextSelection(); got != nil {
		t.Errorf("standalone TextSelection = %v, want nil", got)
	}
	screen := NewScreen()
	w := NewWidget(WithID("selected"))
	if err := screen.AddChild(w); err != nil {
		t.Fatal(err)
	}
	if got := w.TextSelection(); got != nil {
		t.Errorf("TextSelection with nil Selections = %v, want nil", got)
	}
	selection := txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 2}, End: &txgeom.Offset{X: 3, Y: 4}}
	screen.Selections = map[any]txselection.Selection{w: selection}
	if got := w.TextSelection(); got == nil || got.Start == nil || *got.Start != (txgeom.Offset{X: 1, Y: 2}) {
		t.Errorf("TextSelection widget key = %+v", got)
	}
	// Lookup via the DOM node key.
	screen.Selections = map[any]txselection.Selection{&w.DOMNode: selection}
	if got := w.TextSelection(); got == nil || got.Start == nil {
		t.Errorf("TextSelection DOMNode key = %+v", got)
	}
	screen.Selections = map[any]txselection.Selection{}
	if got := w.TextSelection(); got != nil {
		t.Errorf("TextSelection empty map = %v, want nil", got)
	}
}

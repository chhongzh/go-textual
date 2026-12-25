package textual

// widgets_tabs_rule_test.go tests the Tabs, Tab, TabbedContent, TabPane and
// Rule widgets ported from textual/widgets (_tabs.py, _tab.py, _tab_pane.py,
// _tabbed_content.py and _rule.py). The tests mirror the upstream test suite
// (tests/test_tabs.py, tests/test_tabbed_content.py, tests/test_rule.py).

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// wtrQuietUpdates slows down the screen's automatic update timer for the
// duration of a test.
//
// The headless test driver drives layout explicitly through Pilot.Pause; the
// background screen timer only causes layout work to race with widget message
// pumps in the current core runtime. Restoring the package default in cleanup
// keeps screen_test.go's assertion about UpdatePeriod intact. Tests in this
// package do not run in parallel.
func wtrQuietUpdates(t *testing.T) {
	t.Helper()
	old := UpdatePeriod
	UpdatePeriod = 3600
	t.Cleanup(func() { UpdatePeriod = old })
}

// wtrApp is a test app recording Tabs and TabbedContent messages.
type wtrApp struct {
	App
	composeFn func() []any

	mu             sync.Mutex
	handlers       []string
	activatedTabs  []string
	activatedPanes []string
	cleared        int
	hidden         int
	shown          int
	badControl     int
}

func wtrNewApp(compose func() []any) *wtrApp {
	app := &wtrApp{composeFn: compose}
	app.Init(app)
	// Parse the app stylesheet before widget pumps start so concurrent style
	// lookups during startup do not race on a lazy parse. Widget default CSS
	// is normally added lazily when each widget is registered; preload it here
	// so the stylesheet does not re-parse while widgets mount concurrently.
	if err := app.appPreludeCSS(); err == nil && app.stylesheet != nil {
		wtrPreloadDefaultCSS(app)
		if app.stylesheet.Parse() == nil {
			_, _ = app.stylesheet.RulesMap()
		}
	}
	return app
}

// wtrPreloadDefaultCSS adds every registered widget/DOM node class's
// DEFAULT_CSS to app.stylesheet, mirroring Widget.GetDefaultCSS for each
// registered type.
func wtrPreloadDefaultCSS(app *wtrApp) {
	if app == nil || app.stylesheet == nil {
		return
	}
	seen := make(map[reflect.Type]struct{})
	types := make([]reflect.Type, 0)
	widgetClassRegistryMu.RLock()
	for typ := range widgetClassRegistry {
		if _, ok := seen[typ]; !ok {
			seen[typ] = struct{}{}
			types = append(types, typ)
		}
	}
	widgetClassRegistryMu.RUnlock()
	domNodeClassRegistryMu.RLock()
	for typ := range domNodeClassRegistry {
		if _, ok := seen[typ]; !ok {
			seen[typ] = struct{}{}
			types = append(types, typ)
		}
	}
	domNodeClassRegistryMu.RUnlock()
	for _, typ := range types {
		if typ == nil || typ.Kind() != reflect.Struct {
			continue
		}
		proto := reflect.New(typ).Interface()
		for tieBreaker, node := range domClassChain(proto) {
			css, ok := domTypeDefaultCSS(node)
			if (!ok || css == "") && widgetClassRegistryHasDefaultCSS(node.typ) {
				if config, found := widgetLookupClassConfig(node.typ); found && config.DefaultCSS != nil {
					css, ok = *config.DefaultCSS, true
				}
			}
			if !ok || css == "" {
				continue
			}
			scoped := true
			if value, ok := domTypeScopedCSS(node); ok {
				scoped = value
			}
			scope := ""
			if scoped {
				scope = domTypeCSSTypeNameFor(node)
			}
			app.stylesheet.AddSource(
				css,
				WithSourceReadFrom(domTypeCSSLocation(node, "DEFAULT_CSS")),
				WithSourceIsDefaultCSS(true),
				WithSourceTieBreaker(-tieBreaker),
				WithSourceScope(scope),
			)
		}
	}
}

func (a *wtrApp) Compose() []any {
	if a.composeFn == nil {
		return nil
	}
	return a.composeFn()
}

func (a *wtrApp) record(name string) {
	a.handlers = append(a.handlers, name)
}

func (a *wtrApp) OnTabsTabActivated(event *TabsTabActivated) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabs_tab_activated")
	if event.Control() != event.Tabs {
		a.badControl++
	}
}

func (a *wtrApp) OnTabsCleared(event *TabsCleared) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabs_cleared")
	if event.Control() != event.Tabs {
		a.badControl++
	}
}

func (a *wtrApp) OnTabsTabDisabled(event *TabsTabDisabled) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabs_tab_disabled")
}

func (a *wtrApp) OnTabsTabEnabled(event *TabsTabEnabled) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabs_tab_enabled")
}

func (a *wtrApp) OnTabsTabHidden(event *TabsTabHidden) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabs_tab_hidden")
	a.hidden++
}

func (a *wtrApp) OnTabsTabShown(event *TabsTabShown) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabs_tab_shown")
	a.shown++
}

func (a *wtrApp) OnTabbedContentTabActivated(event *TabbedContentTabActivated) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabbed_content_tab_activated")
	if event.Control() != event.TabbedContent {
		a.badControl++
	}
	if event.Tab != nil {
		a.activatedTabs = append(a.activatedTabs, event.Tab.ID())
	} else {
		a.activatedTabs = append(a.activatedTabs, "")
	}
	if event.Pane != nil {
		a.activatedPanes = append(a.activatedPanes, event.Pane.ID())
	} else {
		a.activatedPanes = append(a.activatedPanes, "")
	}
}

func (a *wtrApp) OnTabbedContentCleared(event *TabbedContentCleared) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tabbed_content_cleared")
	if event.Control() != event.TabbedContent {
		a.badControl++
	}
	a.cleared++
}

func (a *wtrApp) OnTabPaneDisabled(event *TabPaneDisabled) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tab_pane_disabled")
}

func (a *wtrApp) OnTabPaneEnabled(event *TabPaneEnabled) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tab_pane_enabled")
}

func (a *wtrApp) OnTabClicked(event *TabClicked) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_tab_clicked")
}

func (a *wtrApp) OnUnderlineClicked(event *UnderlineClicked) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("on_underline_clicked")
}

func (a *wtrApp) snapshot() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.handlers...)
}

func (a *wtrApp) reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.handlers = nil
	a.activatedTabs = nil
	a.activatedPanes = nil
	a.cleared = 0
	a.hidden = 0
	a.shown = 0
}

func (a *wtrApp) handlerCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.handlers)
}

func (a *wtrApp) activatedSnapshot() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.activatedTabs...)
}

func (a *wtrApp) activatedPaneSnapshot() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.activatedPanes...)
}

func (a *wtrApp) clearedCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cleared
}

func (a *wtrApp) hiddenShownCounts() (int, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hidden, a.shown
}

func (a *wtrApp) badControlCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.badControl
}

// wtrRun creates an app with compose and runs fn under RunTest, returning the
// test app.
func wtrRun(t *testing.T, compose func() []any, fn func(pilot *Pilot, app *wtrApp) error) *wtrApp {
	t.Helper()
	app := wtrNewApp(compose)
	if err := app.RunTest(func(pilot *Pilot) error {
		return fn(pilot, app)
	}); err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if bad := app.badControlCount(); bad != 0 {
		t.Errorf("%d messages had an unexpected Control()", bad)
	}
	return app
}

// wtrSettle pauses a few times so queued messages and bubbles are delivered.
func wtrSettle(pilot *Pilot) error {
	for i := 0; i < 4; i++ {
		if err := pilot.Pause(); err != nil {
			return err
		}
	}
	return nil
}

// wtrWaitFor pauses until condition is true or a short timeout elapses.
func wtrWaitFor(pilot *Pilot, condition func() bool) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		if condition() {
			return nil
		}
		if time.Now().After(deadline) {
			return nil
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// wtrRecover runs fn and returns the recovered panic value (nil when there was
// no panic).
func wtrRecover(fn func()) (recovered any) {
	defer func() { recovered = recover() }()
	fn()
	return nil
}

func wtrEqualStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

func wtrVisible(region txgeom.Region) bool {
	return !region.IsEmpty()
}

// wtrRegion returns the region of the widget with the given ID inside tc.
func wtrRegion(tc *TabbedContent, id string) txgeom.Region {
	node, err := tc.QueryOne("#" + id)
	if err != nil {
		return txgeom.Region{}
	}
	widget := widgetOf(node)
	if widget == nil {
		return txgeom.Region{}
	}
	return widget.Region()
}

// wtrTabIDs returns the IDs of the tabs of a Tabs widget, in visual order.
func wtrTabIDs(tabs *Tabs) []string {
	query, err := tabs.Query("#tabs-list > Tab")
	if err != nil || query == nil {
		return nil
	}
	ids := make([]string, 0, query.Len())
	for _, node := range query.Nodes() {
		if tab := tabsAsTab(node); tab != nil {
			ids = append(ids, tab.ID())
		}
	}
	return ids
}

// wtrContentTabIDs returns the unprefixed tab IDs of a TabbedContent.
func wtrContentTabIDs(tc *TabbedContent) []string {
	tabs := tc.contentTabs()
	if tabs == nil {
		return nil
	}
	ids := wtrTabIDs(&tabs.Tabs)
	for index, id := range ids {
		ids[index] = ContentTabSansPrefix(id)
	}
	return ids
}

// wtrPaneIDs returns the pane IDs of a TabbedContent's switcher.
func wtrPaneIDs(tc *TabbedContent) []string {
	switcher := tc.contentSwitcher()
	if switcher == nil {
		return nil
	}
	ids := make([]string, 0, len(switcher.Children()))
	for _, child := range switcher.Children() {
		if pane, ok := child.(*TabPane); ok {
			ids = append(ids, pane.ID())
		}
	}
	return ids
}

// ---------------------------------------------------------------------------
// Rule
// ---------------------------------------------------------------------------

func TestRuleInvalidConstruction(t *testing.T) {
	cases := []struct {
		name     string
		build    func()
		wantKind string
		wantMsg  string
	}{
		{
			name:     "invalid orientation option",
			build:    func() { NewRule(WithRuleOrientation("diagonal")) },
			wantKind: "orientation",
			wantMsg:  "Valid rule orientations are 'horizontal' or 'vertical'",
		},
		{
			name:     "invalid orientation argument",
			build:    func() { NewRule(RuleOrientation("invalid orientation!")) },
			wantKind: "orientation",
			wantMsg:  "Valid rule orientations are 'horizontal' or 'vertical'",
		},
		{
			name:     "invalid line style option",
			build:    func() { NewRule(WithRuleLineStyle("wavy")) },
			wantKind: "line_style",
			wantMsg:  "Valid rule line styles are 'ascii', 'blank', 'dashed', 'double', 'heavy', 'hidden', 'none', 'solid', or 'thick'",
		},
		{
			name:     "invalid line style argument",
			build:    func() { NewRule(LineStyle("invalid line style!")) },
			wantKind: "line_style",
			wantMsg:  "Valid rule line styles are 'ascii', 'blank', 'dashed', 'double', 'heavy', 'hidden', 'none', 'solid', or 'thick'",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recovered := wtrRecover(tc.build)
			switch tc.wantKind {
			case "orientation":
				err, ok := recovered.(*InvalidRuleOrientation)
				if !ok {
					t.Fatalf("panic = %#v (%T), want *InvalidRuleOrientation", recovered, recovered)
				}
				if err.Error() != tc.wantMsg {
					t.Errorf("message = %q, want %q", err.Error(), tc.wantMsg)
				}
			case "line_style":
				err, ok := recovered.(*InvalidLineStyle)
				if !ok {
					t.Fatalf("panic = %#v (%T), want *InvalidLineStyle", recovered, recovered)
				}
				if err.Error() != tc.wantMsg {
					t.Errorf("message = %q, want %q", err.Error(), tc.wantMsg)
				}
			}
		})
	}
}

func TestRuleValidationAndReactiveChanges(t *testing.T) {
	rule := NewRule()
	if err := rule.SetOrientation("diagonal"); err == nil {
		t.Fatal("SetOrientation accepted an invalid orientation")
	} else if _, ok := errors.AsType[*InvalidRuleOrientation](err); !ok {
		t.Errorf("SetOrientation error = %T, want *InvalidRuleOrientation", err)
	}
	if err := rule.SetLineStyle("wavy"); err == nil {
		t.Fatal("SetLineStyle accepted an invalid line style")
	} else if _, ok := errors.AsType[*InvalidLineStyle](err); !ok {
		t.Errorf("SetLineStyle error = %T, want *InvalidLineStyle", err)
	}

	// Invalid reactive assignments panic (Python raises in the validator).
	if recovered := wtrRecover(func() { _ = rule.OrientationReactive().Set("diagonal") }); recovered == nil {
		t.Error("OrientationReactive().Set did not panic")
	} else if _, ok := recovered.(*InvalidRuleOrientation); !ok {
		t.Errorf("orientation reactive panic = %T, want *InvalidRuleOrientation", recovered)
	}
	if recovered := wtrRecover(func() { _ = rule.LineStyleReactive().Set("wavy") }); recovered == nil {
		t.Error("LineStyleReactive().Set did not panic")
	} else if _, ok := recovered.(*InvalidLineStyle); !ok {
		t.Errorf("line style reactive panic = %T, want *InvalidLineStyle", recovered)
	}

	// The exported validators panic with the documented error types.
	if recovered := wtrRecover(func() { rule.ValidateOrientation("bad") }); recovered == nil {
		t.Error("ValidateOrientation did not panic")
	} else if _, ok := recovered.(*InvalidRuleOrientation); !ok {
		t.Errorf("ValidateOrientation panic = %T", recovered)
	}
	if recovered := wtrRecover(func() { rule.ValidateLineStyle("bad") }); recovered == nil {
		t.Error("ValidateLineStyle did not panic")
	} else if _, ok := recovered.(*InvalidLineStyle); !ok {
		t.Errorf("ValidateLineStyle panic = %T", recovered)
	}
}

func TestRuleDefaultsClassesAndSizes(t *testing.T) {
	rule := NewRule()
	if rule.Orientation() != RuleOrientationHorizontal {
		t.Errorf("default orientation = %q, want horizontal", rule.Orientation())
	}
	if rule.LineStyle() != LineStyleSolid {
		t.Errorf("default line style = %q, want solid", rule.LineStyle())
	}
	if !rule.HasClass("-horizontal") || rule.HasClass("-vertical") {
		t.Errorf("default classes = %v", rule.Classes())
	}
	if rule.CanFocus {
		t.Error("Rule should not be focusable")
	}

	horizontal := rule.Render()
	hr, ok := horizontal.(*HorizontalRuleRenderable)
	if !ok {
		t.Fatalf("default Render() = %T, want *HorizontalRuleRenderable", horizontal)
	}
	if hr.Character != "─" {
		t.Errorf("default character = %q, want ─", hr.Character)
	}

	if err := rule.SetLineStyle(LineStyleDouble); err != nil {
		t.Fatalf("SetLineStyle: %v", err)
	}
	if err := rule.SetOrientation(RuleOrientationVertical); err != nil {
		t.Fatalf("SetOrientation: %v", err)
	}
	if rule.Orientation() != RuleOrientationVertical || rule.LineStyle() != LineStyleDouble {
		t.Errorf("orientation=%q lineStyle=%q", rule.Orientation(), rule.LineStyle())
	}
	if !rule.HasClass("-vertical") || rule.HasClass("-horizontal") {
		t.Errorf("classes after vertical = %v", rule.Classes())
	}
	vertical := rule.Render()
	vr, ok := vertical.(*VerticalRuleRenderable)
	if !ok {
		t.Fatalf("vertical Render() = %T, want *VerticalRuleRenderable", vertical)
	}
	if vr.Character != "║" {
		t.Errorf("vertical double character = %q, want ║", vr.Character)
	}

	if err := rule.SetOrientation(RuleOrientationHorizontal); err != nil {
		t.Fatalf("SetOrientation horizontal: %v", err)
	}
	if !rule.HasClass("-horizontal") || rule.HasClass("-vertical") {
		t.Errorf("classes after horizontal = %v", rule.Classes())
	}
	if err := rule.SetLineStyle(LineStyleAscii); err != nil {
		t.Fatalf("SetLineStyle ascii: %v", err)
	}
	hr, ok = rule.Render().(*HorizontalRuleRenderable)
	if !ok || hr.Character != "-" {
		t.Errorf("ascii render = %#v", rule.Render())
	}

	if NewHorizontalRule().Orientation() != RuleOrientationHorizontal {
		t.Error("NewHorizontalRule orientation")
	}
	if NewVerticalRule().Orientation() != RuleOrientationVertical {
		t.Error("NewVerticalRule orientation")
	}

	container := txgeom.Size{Width: 30, Height: 5}
	viewport := txgeom.Size{Width: 80, Height: 24}
	if got := rule.GetContentWidth(container, viewport); got != 30 {
		t.Errorf("horizontal GetContentWidth = %d, want 30", got)
	}
	if got := rule.GetContentHeight(container, viewport, 30); got != 1 {
		t.Errorf("horizontal GetContentHeight = %d, want 1", got)
	}
	vrule := NewVerticalRule()
	if got := vrule.GetContentWidth(container, viewport); got != 1 {
		t.Errorf("vertical GetContentWidth = %d, want 1", got)
	}
	if got := vrule.GetContentHeight(container, viewport, 1); got != 5 {
		t.Errorf("vertical GetContentHeight = %d, want 5", got)
	}
}

func TestRuleRenderables(t *testing.T) {
	style := richstyle.NullStyle()
	hr := NewHorizontalRuleRenderable("─", style, 5)
	segments := hr.Render(nil, richgeometry.ConsoleOptions{})
	if len(segments) != 1 || segments[0].Text != "─────" {
		t.Errorf("horizontal segments = %#v", segments)
	}
	if nilHR := (*HorizontalRuleRenderable)(nil); nilHR.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Error("nil HorizontalRuleRenderable should render no segments")
	}

	vr := NewVerticalRuleRenderable("│", style, 3)
	vsegments := vr.Render(nil, richgeometry.ConsoleOptions{})
	wantTexts := []string{"│", "\n", "│", "\n", "│"}
	if len(vsegments) != len(wantTexts) {
		t.Fatalf("vertical segments = %#v, want %d segments", vsegments, len(wantTexts))
	}
	for index, want := range wantTexts {
		if vsegments[index].Text != want {
			t.Errorf("vertical segment %d = %q, want %q", index, vsegments[index].Text, want)
		}
	}
	if got := NewVerticalRuleRenderable("│", style, 0).Render(nil, richgeometry.ConsoleOptions{}); got != nil {
		t.Errorf("zero-height vertical segments = %#v, want nil", got)
	}
	if nilVR := (*VerticalRuleRenderable)(nil); nilVR.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Error("nil VerticalRuleRenderable should render no segments")
	}
}

func TestRuleLineStyles(t *testing.T) {
	cases := []struct {
		style      LineStyle
		horizontal string
		vertical   string
	}{
		{LineStyleAscii, "-", "|"},
		{LineStyleBlank, " ", " "},
		{LineStyleDashed, "╍", "╏"},
		{LineStyleDouble, "═", "║"},
		{LineStyleHeavy, "━", "┃"},
		{LineStyleHidden, " ", " "},
		{LineStyleNone, " ", " "},
		{LineStyleSolid, "─", "│"},
		{LineStyleThick, "█", "█"},
	}
	for _, tc := range cases {
		t.Run(string(tc.style), func(t *testing.T) {
			hrule := NewRule(WithRuleLineStyle(tc.style))
			hr, ok := hrule.Render().(*HorizontalRuleRenderable)
			if !ok {
				t.Fatalf("Render() = %T, want *HorizontalRuleRenderable", hrule.Render())
			}
			if hr.Character != tc.horizontal {
				t.Errorf("horizontal character = %q, want %q", hr.Character, tc.horizontal)
			}
			vrule := NewRule(WithRuleOrientation(RuleOrientationVertical), WithRuleLineStyle(tc.style))
			vr, ok := vrule.Render().(*VerticalRuleRenderable)
			if !ok {
				t.Fatalf("Render() = %T, want *VerticalRuleRenderable", vrule.Render())
			}
			if vr.Character != tc.vertical {
				t.Errorf("vertical character = %q, want %q", vr.Character, tc.vertical)
			}
		})
	}
}

func TestRuleInApp(t *testing.T) {
	wtrQuietUpdates(t)
	var rule *Rule
	wtrRun(t, func() []any {
		rule = NewRule()
		return []any{rule}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if !rule.HasClass("-horizontal") || rule.HasClass("-vertical") {
			t.Errorf("horizontal classes = %v", rule.Classes())
		}
		region := rule.Region()
		if region.Width != 80 || region.Height != 1 {
			t.Errorf("horizontal region = %v, want width 80 height 1", region)
		}
		hr, ok := rule.Render().(*HorizontalRuleRenderable)
		if !ok {
			t.Fatalf("Render() = %T", rule.Render())
		}
		if hr.Width != 80 {
			t.Errorf("horizontal render width = %d, want 80", hr.Width)
		}
		if err := rule.SetOrientation(RuleOrientationVertical); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if !rule.HasClass("-vertical") || rule.HasClass("-horizontal") {
			t.Errorf("vertical classes = %v", rule.Classes())
		}
		vr, ok := rule.Render().(*VerticalRuleRenderable)
		if !ok {
			t.Fatalf("vertical Render() = %T", rule.Render())
		}
		if region := rule.Region(); region.Width != 1 || region.Height <= 1 {
			t.Errorf("vertical region = %v, want width 1 and height > 1", region)
		}
		if vr.Height != rule.ContentSize().Height {
			t.Errorf("vertical render height = %d, content height = %d", vr.Height, rule.ContentSize().Height)
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Underline
// ---------------------------------------------------------------------------

func TestUnderlineWidget(t *testing.T) {
	wtrQuietUpdates(t)
	underline := NewUnderline()
	if underline.DOMCSSTypeName() != "Underline" {
		t.Errorf("DOMCSSTypeName = %q", underline.DOMCSSTypeName())
	}
	if got := underline.DOMComponentClasses(); len(got) != 1 || got[0] != "underline--bar" {
		t.Errorf("DOMComponentClasses = %v", got)
	}
	if underline.CanFocus {
		t.Error("Underline should not be focusable")
	}
	if underline.HighlightStart() != 0 || underline.HighlightEnd() != 0 {
		t.Errorf("default highlight = (%d, %d)", underline.HighlightStart(), underline.HighlightEnd())
	}
	if !underline.ShowHighlight() {
		t.Error("ShowHighlight default should be true")
	}
	if start, end := underline.HighlightRange(); start != 0 || end != 0 {
		t.Errorf("default range = (%d, %d)", start, end)
	}
	if err := underline.SetHighlightStart(2); err != nil {
		t.Fatal(err)
	}
	if err := underline.SetHighlightEnd(5); err != nil {
		t.Fatal(err)
	}
	if start, end := underline.HighlightRange(); start != 2 || end != 5 {
		t.Errorf("range = (%d, %d), want (2, 5)", start, end)
	}
	if err := underline.SetShowHighlight(false); err != nil {
		t.Fatal(err)
	}
	if start, end := underline.HighlightRange(); start != 0 || end != 0 {
		t.Errorf("hidden range = (%d, %d), want (0, 0)", start, end)
	}
	if err := underline.SetShowHighlight(true); err != nil {
		t.Fatal(err)
	}
	if start, end := underline.HighlightRange(); start != 2 || end != 5 {
		t.Errorf("restored range = (%d, %d), want (2, 5)", start, end)
	}

	// Inside an app the underline renders a Bar.
	var tabs *Tabs
	wtrRun(t, func() []any {
		tabs = NewTabs("John", "Aeryn")
		return []any{tabs}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		found := tabs.findUnderline()
		if found == nil {
			t.Fatal("Tabs did not compose an Underline")
		}
		if _, ok := found.Render().(*Bar); !ok {
			t.Errorf("Underline Render() = %T, want *Bar", found.Render())
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Tab
// ---------------------------------------------------------------------------

func TestTabLabel(t *testing.T) {
	tab := NewTab("Pilot")
	if tab.LabelText() != "Pilot" {
		t.Errorf("LabelText = %q, want Pilot", tab.LabelText())
	}
	if tab.Label() == nil {
		t.Fatal("Label() = nil")
	}
}

func TestTabRelabel(t *testing.T) {
	tab := NewTab("Pilot")
	if err := tab.SetLabel("Aeryn"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}
	if tab.LabelText() != "Aeryn" {
		t.Errorf("LabelText = %q, want Aeryn", tab.LabelText())
	}
	if err := tab.SetLabel(NewContent("Moya")); err != nil {
		t.Fatalf("SetLabel(Content): %v", err)
	}
	if tab.LabelText() != "Moya" {
		t.Errorf("LabelText = %q, want Moya", tab.LabelText())
	}
	if err := tab.SetLabel(richcore.NewText("Pilot")); err != nil {
		t.Fatalf("SetLabel(Text): %v", err)
	}
	if tab.LabelText() != "Pilot" {
		t.Errorf("LabelText = %q, want Pilot", tab.LabelText())
	}
}

func TestTabUpdateAndRelabelInApp(t *testing.T) {
	wtrQuietUpdates(t)
	var tabs *Tabs
	wtrRun(t, func() []any {
		tabs = NewTabs("John", "Aeryn")
		return []any{tabs}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		tab := tabs.GetTab("tab-1")
		if tab == nil {
			t.Fatal("GetTab(tab-1) = nil")
		}
		if tab.LabelText() != "John" {
			t.Errorf("LabelText = %q, want John", tab.LabelText())
		}
		if err := tab.SetLabel("New"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tab.LabelText() != "New" {
			t.Errorf("LabelText after SetLabel = %q, want New", tab.LabelText())
		}
		// Python's Tab.update updates the Static content but does not change the
		// tab's label property.
		tab.Update("Updated")
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tab.LabelText() != "New" {
			t.Errorf("LabelText after Update = %q, want New", tab.LabelText())
		}
		if content, ok := tab.Content().(string); !ok || content != "Updated" {
			t.Errorf("Content after Update = %#v, want Updated", tab.Content())
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Tabs
// ---------------------------------------------------------------------------

func TestTabsCompose(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("empty", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs()
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 0 {
				t.Errorf("TabCount = %d, want 0", tabs.TabCount())
			}
			if tabs.ActiveTab() != nil {
				t.Errorf("ActiveTab = %v, want nil", tabs.ActiveTab())
			}
			if tabs.Active() != "" {
				t.Errorf("Active = %q, want empty", tabs.Active())
			}
			return nil
		})
	})

	t.Run("strings", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 4 {
				t.Errorf("TabCount = %d, want 4", tabs.TabCount())
			}
			if tabs.ActiveTab() == nil || tabs.ActiveTab().ID() != "tab-1" {
				t.Errorf("ActiveTab = %v, want tab-1", tabs.ActiveTab())
			}
			wantIDs := []string{"tab-1", "tab-2", "tab-3", "tab-4"}
			if got := wtrTabIDs(tabs); !wtrEqualStrings(got, wantIDs) {
				t.Errorf("tab IDs = %v, want %v", got, wantIDs)
			}
			wantLabels := []string{"John", "Aeryn", "Moya", "Pilot"}
			for index, id := range wantIDs {
				tab := tabs.GetTab(id)
				if tab == nil || tab.LabelText() != wantLabels[index] {
					t.Errorf("tab %s = %v, want label %q", id, tab, wantLabels[index])
				}
			}
			if tabs.GetTab("missing") != nil {
				t.Error("GetTab(missing) should be nil")
			}
			return nil
		})
	})

	t.Run("tab widgets", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs(
				NewTab("John"),
				NewTab("Aeryn"),
				NewTab("Moya"),
				NewTab("Pilot"),
			)
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 4 {
				t.Errorf("TabCount = %d, want 4", tabs.TabCount())
			}
			if tabs.ActiveTab() == nil || tabs.ActiveTab().ID() != "tab-1" {
				t.Errorf("ActiveTab = %v, want tab-1", tabs.ActiveTab())
			}
			return nil
		})
	})

	t.Run("explicit tab ids", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs(
				NewTab("Alpha", WithID("alpha")),
				NewTab("Beta", WithID("beta")),
			)
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "alpha" || tabs.ActiveTab().ID() != "alpha" {
				t.Errorf("Active = %q, ActiveTab = %v", tabs.Active(), tabs.ActiveTab())
			}
			if tab := tabs.GetTab("beta"); tab == nil || tab.LabelText() != "Beta" {
				t.Errorf("GetTab(beta) = %v", tab)
			}
			return nil
		})
	})
}

func TestTabsAddTabFromEmpty(t *testing.T) {
	wtrQuietUpdates(t)
	var tabs *Tabs
	wtrRun(t, func() []any {
		tabs = NewTabs()
		return []any{tabs}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		await, err := tabs.AddTab("John")
		if err != nil {
			return err
		}
		if err = await.Await(); err != nil {
			return err
		}
		if err = wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
			return err
		}
		if err = wtrSettle(pilot); err != nil {
			return err
		}
		if tabs.TabCount() != 1 || tabs.Active() != "tab-1" {
			t.Errorf("after first add: count=%d active=%q", tabs.TabCount(), tabs.Active())
		}
		if tabs.ActiveTab() == nil || tabs.ActiveTab().ID() != "tab-1" {
			t.Errorf("ActiveTab = %v, want tab-1", tabs.ActiveTab())
		}
		await, err = tabs.AddTab("Aeryn")
		if err != nil {
			return err
		}
		if err = await.Await(); err != nil {
			return err
		}
		if err = wtrSettle(pilot); err != nil {
			return err
		}
		if tabs.TabCount() != 2 || tabs.Active() != "tab-1" {
			t.Errorf("after second add: count=%d active=%q", tabs.TabCount(), tabs.Active())
		}
		if tabs.ActiveTab() == nil || tabs.ActiveTab().ID() != "tab-1" {
			t.Errorf("ActiveTab = %v, want tab-1", tabs.ActiveTab())
		}
		return nil
	})
}

func TestTabsAddTabBeforeAndAfter(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("before", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			await, err := tabs.AddTab("John", WithTabBefore("tab-1"))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 2 || tabs.Active() != "tab-1" {
				t.Errorf("after before id: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			await, err = tabs.AddTab("John", WithTabBefore(tabs.ActiveTab()))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 3 || tabs.Active() != "tab-1" {
				t.Errorf("after before tab: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			want := []string{"tab-2", "tab-3", "tab-1"}
			if got := wtrTabIDs(tabs); !wtrEqualStrings(got, want) {
				t.Errorf("tab IDs = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("after", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			await, err := tabs.AddTab("John", WithTabAfter("tab-1"))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 2 || tabs.Active() != "tab-1" {
				t.Errorf("after after id: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			await, err = tabs.AddTab("John", WithTabAfter(tabs.ActiveTab()))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 3 || tabs.Active() != "tab-1" {
				t.Errorf("after after tab: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			want := []string{"tab-1", "tab-3", "tab-2"}
			if got := wtrTabIDs(tabs); !wtrEqualStrings(got, want) {
				t.Errorf("tab IDs = %v, want %v", got, want)
			}
			return nil
		})
	})
}

func TestTabsAddTabErrors(t *testing.T) {
	wtrQuietUpdates(t)
	var tabs *Tabs
	wtrRun(t, func() []any {
		tabs = NewTabs("Pilot")
		return []any{tabs}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		cases := []struct {
			name    string
			options []TabsAddOption
			wantMsg string
		}{
			{"before unknown id", []TabsAddOption{WithTabBefore("this-is-not-a-tab")}, "There is no tab with ID 'this-is-not-a-tab' to mount before"},
			{"before orphan tab", []TabsAddOption{WithTabBefore(NewTab("I just made this up"))}, "Request to add a tab before a tab that isn't part of this tab collection"},
			{"after unknown id", []TabsAddOption{WithTabAfter("this-is-not-a-tab")}, "There is no tab with ID 'this-is-not-a-tab' to mount after"},
			{"after orphan tab", []TabsAddOption{WithTabAfter(NewTab("I just made this up"))}, "Request to add a tab after a tab that isn't part of this tab collection"},
			{"before and after", []TabsAddOption{WithTabBefore("tab-1"), WithTabAfter("tab-1")}, "Unable to add a tab both before and after a tab"},
		}
		for _, tc := range cases {
			_, err := tabs.AddTab("John", tc.options...)
			if err == nil {
				t.Errorf("%s: expected an error", tc.name)
				continue
			}
			if _, ok := errors.AsType[*TabsTabError](err); !ok {
				t.Errorf("%s: error type = %T, want *TabsTabError", tc.name, err)
			}
			if err.Error() != tc.wantMsg {
				t.Errorf("%s: error = %q, want %q", tc.name, err.Error(), tc.wantMsg)
			}
			if tabs.TabCount() != 1 || tabs.Active() != "tab-1" {
				t.Errorf("%s: state changed: count=%d active=%q", tc.name, tabs.TabCount(), tabs.Active())
			}
		}
		return nil
	})
}

func TestTabsRemoveTabs(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("forward", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := tabs.RemoveTab("tab-1").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 3 || tabs.Active() != "tab-2" {
				t.Errorf("after remove tab-1: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			if err := tabs.RemoveTab(tabs.GetTab("tab-2")).Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 2 || tabs.Active() != "tab-3" {
				t.Errorf("after remove tab-2: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			// Removing an unknown ID or nil is a no-op.
			if err := tabs.RemoveTab("tab-does-not-exist").Await(); err != nil {
				return err
			}
			if err := tabs.RemoveTab(nil).Await(); err != nil {
				return err
			}
			if err := tabs.RemoveTab("").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 2 || tabs.Active() != "tab-3" {
				t.Errorf("after no-op removals: count=%d active=%q", tabs.TabCount(), tabs.Active())
			}
			if err := tabs.RemoveTab("tab-3").Await(); err != nil {
				return err
			}
			if err := tabs.RemoveTab("tab-4").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 0 || tabs.ActiveTab() != nil {
				t.Errorf("after removing all: count=%d activeTab=%v", tabs.TabCount(), tabs.ActiveTab())
			}
			return nil
		})
	})

	t.Run("reversed", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			for _, id := range []string{"tab-4", "tab-3", "tab-2"} {
				if err := tabs.RemoveTab(id).Await(); err != nil {
					return err
				}
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				if tabs.Active() != "tab-1" {
					t.Errorf("after remove %s: active=%q, want tab-1", id, tabs.Active())
				}
			}
			if err := tabs.RemoveTab("tab-1").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 0 || tabs.ActiveTab() != nil {
				t.Errorf("after removing last: count=%d activeTab=%v", tabs.TabCount(), tabs.ActiveTab())
			}
			return nil
		})
	})

	t.Run("clear", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := tabs.Clear().Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.TabCount() != 0 || tabs.ActiveTab() != nil {
				t.Errorf("after clear: count=%d activeTab=%v", tabs.TabCount(), tabs.ActiveTab())
			}
			if got := wtrTabIDs(tabs); len(got) != 0 {
				t.Errorf("tab IDs after clear = %v", got)
			}
			return nil
		})
	})
}

func TestTabsChangeActiveFromCode(t *testing.T) {
	wtrQuietUpdates(t)
	var tabs *Tabs
	wtrRun(t, func() []any {
		tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
		return []any{tabs}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if err := tabs.SetActive("tab-2"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tabs.Active() != "tab-2" || tabs.ActiveTab() == nil || tabs.ActiveTab().ID() != "tab-2" {
			t.Errorf("after SetActive(tab-2): active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
		}
		if err := tabs.SetActive(""); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tabs.Active() != "" || tabs.ActiveTab() != nil {
			t.Errorf("after SetActive(empty): active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
		}
		if err := tabs.SetActive("tab-1"); err != nil {
			return err
		}
		err := tabs.SetActive("X")
		if err == nil {
			t.Fatal("SetActive(X) should fail")
		}
		if _, ok := errors.AsType[*TabValueError](err); !ok {
			t.Errorf("SetActive error type = %T, want *TabValueError", err)
		}
		if err.Error() != "No Tab with id 'X'" {
			t.Errorf("SetActive error = %q", err.Error())
		}
		if recovered := wtrRecover(func() { tabs.ValidateActive("X") }); recovered == nil {
			t.Error("ValidateActive did not panic")
		} else if _, ok := recovered.(*TabValueError); !ok {
			t.Errorf("ValidateActive panic = %T, want *TabValueError", recovered)
		}
		return nil
	})
}

func TestTabsKeyboardNavigation(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("tabs", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := pilot.Press("right"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-2" || tabs.ActiveTab().ID() != "tab-2" {
				t.Errorf("after right: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			if err := pilot.Press("left"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-1" || tabs.ActiveTab().ID() != "tab-1" {
				t.Errorf("after left: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			for i := 0; i < tabs.TabCount(); i++ {
				if err := pilot.Press("left"); err != nil {
					return err
				}
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-1" || tabs.ActiveTab().ID() != "tab-1" {
				t.Errorf("after wrap left: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			// Direct actions move and wrap as well.
			tabs.ActionPreviousTab()
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-4" {
				t.Errorf("after ActionPreviousTab: active=%q, want tab-4", tabs.Active())
			}
			tabs.ActionNextTab()
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-1" {
				t.Errorf("after ActionNextTab: active=%q, want tab-1", tabs.Active())
			}
			return nil
		})
	})

	t.Run("empty tabs", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs()
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := pilot.Press("right"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "" || tabs.ActiveTab() != nil {
				t.Errorf("after right on empty: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			if err := pilot.Press("left"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "" || tabs.ActiveTab() != nil {
				t.Errorf("after left on empty: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			tabs.ActionNextTab()
			tabs.ActionPreviousTab()
			return nil
		})
	})
}

func TestTabsMouseNavigation(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("click tab and underline", func(t *testing.T) {
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if _, err := pilot.Click("#tab-2"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-2" || tabs.ActiveTab().ID() != "tab-2" {
				t.Errorf("after click #tab-2: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			if _, err := pilot.Click("Underline", WithMouseOffset(txgeom.Offset{X: 2, Y: 0})); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "tab-1" || tabs.ActiveTab().ID() != "tab-1" {
				t.Errorf("after click Underline: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			return nil
		})
	})

	t.Run("disabled tab is not activated by clicking underline", func(t *testing.T) {
		// Regression test for Textualize/textual#4701.
		var tabs *Tabs
		wtrRun(t, func() []any {
			tabs = NewTabs(
				NewTab("Enabled", WithID("enabled")),
				NewTab("Disabled", WithID("disabled"), WithDisabled(true)),
			)
			return []any{tabs}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tabs.ActiveTab() != nil }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if _, err := pilot.Click(tabs, WithMouseOffset(txgeom.Offset{X: 14, Y: 2})); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "enabled" || tabs.ActiveTab() == nil || tabs.ActiveTab().ID() != "enabled" {
				t.Errorf("after underline click over disabled tab: active=%q activeTab=%v", tabs.Active(), tabs.ActiveTab())
			}
			if _, err := pilot.Click("#disabled"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tabs.Active() != "enabled" {
				t.Errorf("after clicking disabled tab: active=%q, want enabled", tabs.Active())
			}
			return nil
		})
	})
}

func TestTabsMessages(t *testing.T) {
	wtrQuietUpdates(t)
	cases := []struct {
		name string
		want []string
		run  func(pilot *Pilot, app *wtrApp, tabs *Tabs) error
	}{
		{
			name: "startup",
			want: []string{"on_tabs_tab_activated"},
			run: func(pilot *Pilot, app *wtrApp, tabs *Tabs) error {
				return wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 1 })
			},
		},
		{
			name: "change tab with code",
			want: []string{"on_tabs_tab_activated", "on_tabs_tab_activated"},
			run: func(pilot *Pilot, app *wtrApp, tabs *Tabs) error {
				if err := wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 1 }); err != nil {
					return err
				}
				if err := tabs.SetActive("tab-2"); err != nil {
					return err
				}
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				return wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 2 })
			},
		},
		{
			name: "remove tabs",
			want: []string{
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
				"on_tabs_cleared",
			},
			run: func(pilot *Pilot, app *wtrApp, tabs *Tabs) error {
				if err := wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 1 }); err != nil {
					return err
				}
				for n := 1; n <= 4; n++ {
					if err := tabs.RemoveTab(fmt.Sprintf("tab-%d", n)).Await(); err != nil {
						return err
					}
				}
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				return wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 5 })
			},
		},
		{
			name: "reverse remove tabs",
			want: []string{"on_tabs_tab_activated", "on_tabs_cleared"},
			run: func(pilot *Pilot, app *wtrApp, tabs *Tabs) error {
				if err := wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 1 }); err != nil {
					return err
				}
				for n := 4; n >= 1; n-- {
					if err := tabs.RemoveTab(fmt.Sprintf("tab-%d", n)).Await(); err != nil {
						return err
					}
				}
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				return wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 2 })
			},
		},
		{
			name: "keyboard navigation",
			want: []string{
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
			},
			run: func(pilot *Pilot, app *wtrApp, tabs *Tabs) error {
				if err := wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 1 }); err != nil {
					return err
				}
				if err := pilot.Press("right"); err != nil {
					return err
				}
				if err := pilot.Pause(); err != nil {
					return err
				}
				if err := pilot.Press("left"); err != nil {
					return err
				}
				if err := pilot.Pause(); err != nil {
					return err
				}
				return wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 3 })
			},
		},
		{
			name: "mouse navigation",
			want: []string{
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
				"on_tabs_tab_activated",
			},
			run: func(pilot *Pilot, app *wtrApp, tabs *Tabs) error {
				if err := wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 1 }); err != nil {
					return err
				}
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				if _, err := pilot.Click("#tab-2"); err != nil {
					return err
				}
				if err := pilot.Pause(); err != nil {
					return err
				}
				if _, err := pilot.Click("Underline", WithMouseOffset(txgeom.Offset{X: 2, Y: 0})); err != nil {
					return err
				}
				if err := pilot.Pause(); err != nil {
					return err
				}
				return wtrWaitFor(pilot, func() bool { return app.handlerCount() >= 3 })
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tabs *Tabs
			app := wtrRun(t, func() []any {
				tabs = NewTabs("John", "Aeryn", "Moya", "Pilot")
				return []any{tabs}
			}, func(pilot *Pilot, app *wtrApp) error {
				return tc.run(pilot, app, tabs)
			})
			if got := app.snapshot(); !wtrEqualStrings(got, tc.want) {
				t.Errorf("handlers = %v, want %v", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TabbedContent
// ---------------------------------------------------------------------------

func TestTabbedContentSwitchViaCode(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("foo", WithID("foo"), NewStatic("Foo", WithID("foo-label"))),
			NewTabPane("bar", WithID("bar"), NewStatic("Bar", WithID("bar-label"))),
			NewTabPane("baz", WithID("baz"), NewStatic("Baz", WithID("baz-label"))),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool {
			return tc.Active() == "foo" && wtrVisible(wtrRegion(tc, "foo-label"))
		}); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "foo" || tc.ActivePane() == nil || tc.ActivePane().ID() != "foo" {
			t.Errorf("startup active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		if !wtrVisible(wtrRegion(tc, "foo-label")) || wtrVisible(wtrRegion(tc, "bar-label")) || wtrVisible(wtrRegion(tc, "baz-label")) {
			t.Errorf("startup regions foo=%v bar=%v baz=%v",
				wtrRegion(tc, "foo-label"), wtrRegion(tc, "bar-label"), wtrRegion(tc, "baz-label"))
		}
		if err := tc.SetActive("bar"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "bar" || tc.ActivePane() == nil || tc.ActivePane().ID() != "bar" {
			t.Errorf("after bar active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		if wtrVisible(wtrRegion(tc, "foo-label")) || !wtrVisible(wtrRegion(tc, "bar-label")) || wtrVisible(wtrRegion(tc, "baz-label")) {
			t.Errorf("bar regions foo=%v bar=%v baz=%v",
				wtrRegion(tc, "foo-label"), wtrRegion(tc, "bar-label"), wtrRegion(tc, "baz-label"))
		}
		if err := tc.SetActive("baz"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "baz" || tc.ActivePane() == nil || tc.ActivePane().ID() != "baz" {
			t.Errorf("after baz active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		if wtrVisible(wtrRegion(tc, "foo-label")) || wtrVisible(wtrRegion(tc, "bar-label")) || !wtrVisible(wtrRegion(tc, "baz-label")) {
			t.Errorf("baz regions foo=%v bar=%v baz=%v",
				wtrRegion(tc, "foo-label"), wtrRegion(tc, "bar-label"), wtrRegion(tc, "baz-label"))
		}
		err := tc.SetActive("X")
		if err == nil {
			t.Fatal("SetActive(X) should fail")
		}
		if _, ok := errors.AsType[*TabValueError](err); !ok {
			t.Errorf("SetActive error type = %T, want *TabValueError", err)
		}
		if err.Error() != "No Tab with id '--content-tab-X'" {
			t.Errorf("SetActive error = %q", err.Error())
		}
		if recovered := wtrRecover(func() { tc.ValidateActive("X") }); recovered == nil {
			t.Error("ValidateActive did not panic")
		} else if _, ok := recovered.(*TabValueError); !ok {
			t.Errorf("ValidateActive panic = %T, want *TabValueError", recovered)
		}
		return nil
	})
}

func TestTabbedContentSwitchViaUI(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("foo", WithID("foo"), NewStatic("Foo", WithID("foo-label"))),
			NewTabPane("bar", WithID("bar"), NewStatic("Bar", WithID("bar-label"))),
			NewTabPane("baz", WithID("baz"), NewStatic("Baz", WithID("baz-label"))),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool {
			return tc.Active() == "foo" && wtrVisible(wtrRegion(tc, "foo-label"))
		}); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("bar")); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "bar" || tc.ActivePane().ID() != "bar" {
			t.Errorf("after click bar: active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		if wtrVisible(wtrRegion(tc, "foo-label")) || !wtrVisible(wtrRegion(tc, "bar-label")) || wtrVisible(wtrRegion(tc, "baz-label")) {
			t.Errorf("after click bar regions foo=%v bar=%v baz=%v",
				wtrRegion(tc, "foo-label"), wtrRegion(tc, "bar-label"), wtrRegion(tc, "baz-label"))
		}
		if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("baz")); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "baz" || tc.ActivePane().ID() != "baz" {
			t.Errorf("after click baz: active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		if err := pilot.Press("left"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "bar" {
			t.Errorf("after left: active=%q, want bar", tc.Active())
		}
		if err := pilot.Press("right"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "baz" {
			t.Errorf("after right: active=%q, want baz", tc.Active())
		}
		want := []string{"foo", "bar", "baz", "bar", "baz"}
		got := app.activatedSnapshot()
		for index, id := range got {
			got[index] = ContentTabSansPrefix(id)
		}
		if !wtrEqualStrings(got, want) {
			t.Errorf("activation history = %v, want %v", got, want)
		}
		return nil
	})
}

func TestTabbedContentInitial(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(
			WithTabbedContentInitial("bar"),
			WithTabbedContentPanes(
				NewTabPane("foo", WithID("foo"), NewStatic("Foo", WithID("foo-label"))),
				NewTabPane("bar", WithID("bar"), NewStatic("Bar", WithID("bar-label"))),
				NewTabPane("baz", WithID("baz"), NewStatic("Baz", WithID("baz-label"))),
			),
		)
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool {
			return tc.Active() == "bar" && wtrVisible(wtrRegion(tc, "bar-label"))
		}); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "bar" || tc.ActivePane() == nil || tc.ActivePane().ID() != "bar" {
			t.Errorf("initial active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		if wtrVisible(wtrRegion(tc, "foo-label")) || !wtrVisible(wtrRegion(tc, "bar-label")) || wtrVisible(wtrRegion(tc, "baz-label")) {
			t.Errorf("initial regions foo=%v bar=%v baz=%v",
				wtrRegion(tc, "foo-label"), wtrRegion(tc, "bar-label"), wtrRegion(tc, "baz-label"))
		}
		want := []string{"--content-tab-bar"}
		if got := app.activatedSnapshot(); !wtrEqualStrings(got, want) {
			t.Errorf("activation history = %v, want %v", got, want)
		}
		return nil
	})
}

func TestTabbedContentUnsetActive(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(
			WithTabbedContentInitial("bar"),
			WithTabbedContentPanes(
				NewTabPane("foo", WithID("foo")),
				NewTabPane("bar", WithID("bar")),
				NewTabPane("baz", WithID("baz")),
			),
		)
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "bar" }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() == "" {
			t.Fatal("expected an active tab before unsetting")
		}
		if err := tc.SetActive(""); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if err := wtrWaitFor(pilot, func() bool { return app.clearedCount() >= 1 }); err != nil {
			return err
		}
		if tc.Active() != "" {
			t.Errorf("active = %q, want empty", tc.Active())
		}
		if tc.ActivePane() != nil {
			t.Errorf("ActivePane = %v, want nil", tc.ActivePane())
		}
		if app.clearedCount() != 1 {
			t.Errorf("cleared count = %d, want 1", app.clearedCount())
		}
		return nil
	})
}

func TestTabbedContentMessages(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("foo", WithID("foo")),
			NewTabPane("bar", WithID("bar")),
			NewTabPane("baz", WithID("baz")),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "foo" && len(app.activatedSnapshot()) >= 1 }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if err := tc.SetActive("bar"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if err := wtrWaitFor(pilot, func() bool { return len(app.activatedSnapshot()) >= 2 }); err != nil {
			return err
		}
		wantTabs := []string{"--content-tab-foo", "--content-tab-bar"}
		if got := app.activatedSnapshot(); !wtrEqualStrings(got, wantTabs) {
			t.Errorf("activated tabs = %v, want %v", got, wantTabs)
		}
		wantPanes := []string{"foo", "bar"}
		if got := app.activatedPaneSnapshot(); !wtrEqualStrings(got, wantPanes) {
			t.Errorf("activated panes = %v, want %v", got, wantPanes)
		}
		// The activated ContentTab is the one returned by GetTab.
		tab, err := tc.GetTab("bar")
		if err != nil {
			return err
		}
		if tab == nil || tab.ID() != "--content-tab-bar" {
			t.Errorf("GetTab(bar) = %v", tab)
		}
		wantHandlers := []string{"on_tabbed_content_tab_activated", "on_tabbed_content_tab_activated"}
		if got := app.snapshot(); !wtrEqualStrings(got, wantHandlers) {
			t.Errorf("handlers = %v, want %v", got, wantHandlers)
		}
		return nil
	})
}

func TestTabbedContentAddPane(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("from empty", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent()
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "" || tc.TabCount() != 0 {
				t.Errorf("empty: active=%q count=%d", tc.Active(), tc.TabCount())
			}
			app.reset()
			await, err := tc.AddPane(NewTabPane("Test 1", WithID("test-1")))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrWaitFor(pilot, func() bool { return tc.Active() == "test-1" }); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 1 || tc.Active() != "test-1" {
				t.Errorf("after first add: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			// Adding the first tab to empty Tabs posts two Tabs.TabActivated
			// messages in Python (watch_active plus the explicit message).
			if got := app.activatedSnapshot(); len(got) != 2 {
				t.Errorf("activation messages after first add = %v, want 2", got)
			}
			app.reset()
			await, err = tc.AddPane(NewTabPane("Test 2", WithID("test-2")))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 2 || tc.Active() != "test-1" {
				t.Errorf("after second add: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			if got := app.activatedSnapshot(); len(got) != 0 {
				t.Errorf("activation messages after second add = %v, want none", got)
			}
			if got, want := wtrContentTabIDs(tc), []string{"test-1", "test-2"}; !wtrEqualStrings(got, want) {
				t.Errorf("tab IDs = %v, want %v", got, want)
			}
			if got, want := wtrPaneIDs(tc), []string{"test-1", "test-2"}; !wtrEqualStrings(got, want) {
				t.Errorf("pane IDs = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("from composed", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("Test 1", WithID("initial-1")),
				NewTabPane("Test 2", WithID("initial-2")),
				NewTabPane("Test 3", WithID("initial-3")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "initial-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 3 || tc.Active() != "initial-1" {
				t.Errorf("startup: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			await, err := tc.AddPane(NewTabPane("Test 4", WithID("test-1")))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 4 || tc.Active() != "initial-1" {
				t.Errorf("after add 4: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			await, err = tc.AddPane(NewTabPane("Test 5", WithID("test-2")))
			if err != nil {
				return err
			}
			if err = await.Await(); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 5 || tc.Active() != "initial-1" {
				t.Errorf("after add 5: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			return nil
		})
	})
}

func TestTabbedContentAddPaneOrderingAndErrors(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("Test 1", WithID("initial-1")),
			NewTabPane("Test 2", WithID("initial-2")),
			NewTabPane("Test 3", WithID("initial-3")),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "initial-1" }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		pane1, err := tc.GetPane("initial-1")
		if err != nil {
			return err
		}
		await, err := tc.AddPane(NewTabPane("Added", WithID("new-1")), WithPaneBefore("initial-1"))
		if err != nil {
			return err
		}
		if err = await.Await(); err != nil {
			return err
		}
		if err = wtrSettle(pilot); err != nil {
			return err
		}
		if got, want := wtrContentTabIDs(tc), []string{"new-1", "initial-1", "initial-2", "initial-3"}; !wtrEqualStrings(got, want) {
			t.Errorf("tab order after before id = %v, want %v", got, want)
		}
		if tc.Active() != "initial-1" {
			t.Errorf("active after before id = %q", tc.Active())
		}
		await, err = tc.AddPane(NewTabPane("Added 2", WithID("new-2")), WithPaneBefore(pane1))
		if err != nil {
			return err
		}
		if err = await.Await(); err != nil {
			return err
		}
		if err = wtrSettle(pilot); err != nil {
			return err
		}
		if got, want := wtrContentTabIDs(tc), []string{"new-1", "new-2", "initial-1", "initial-2", "initial-3"}; !wtrEqualStrings(got, want) {
			t.Errorf("tab order after before pane = %v, want %v", got, want)
		}
		await, err = tc.AddPane(NewTabPane("Added 3", WithID("new-3")), WithPaneAfter("initial-1"))
		if err != nil {
			return err
		}
		if err = await.Await(); err != nil {
			return err
		}
		if err = wtrSettle(pilot); err != nil {
			return err
		}
		if got, want := wtrContentTabIDs(tc), []string{"new-1", "new-2", "initial-1", "new-3", "initial-2", "initial-3"}; !wtrEqualStrings(got, want) {
			t.Errorf("tab order after after id = %v, want %v", got, want)
		}
		await, err = tc.AddPane(NewTabPane("Added 4", WithID("new-4")), WithPaneAfter(pane1))
		if err != nil {
			return err
		}
		if err = await.Await(); err != nil {
			return err
		}
		if err = wtrSettle(pilot); err != nil {
			return err
		}
		if got, want := wtrContentTabIDs(tc), []string{"new-1", "new-2", "initial-1", "new-4", "new-3", "initial-2", "initial-3"}; !wtrEqualStrings(got, want) {
			t.Errorf("tab order after after pane = %v, want %v", got, want)
		}
		// Panes are appended to the switcher regardless of tab position.
		wantPanes := []string{"initial-1", "initial-2", "initial-3", "new-1", "new-2", "new-3", "new-4"}
		if got := wtrPaneIDs(tc); !wtrEqualStrings(got, wantPanes) {
			t.Errorf("pane order = %v, want %v", got, wantPanes)
		}

		errorCases := []struct {
			name    string
			options []AddPaneOption
			wantMsg string
		}{
			{"before unknown", []AddPaneOption{WithPaneBefore("unknown-1")}, "to mount before"},
			{"after unknown", []AddPaneOption{WithPaneAfter("unknown-1")}, "to mount after"},
			{"before and after", []AddPaneOption{WithPaneBefore("initial-1"), WithPaneAfter("initial-1")}, "both before and after"},
		}
		beforeCount := tc.TabCount()
		for _, ec := range errorCases {
			_, err := tc.AddPane(NewTabPane("Added", WithID("bad")), ec.options...)
			if err == nil {
				t.Errorf("%s: expected an error", ec.name)
				continue
			}
			if _, ok := errors.AsType[*TabsTabError](err); !ok {
				t.Errorf("%s: error type = %T, want *TabsTabError", ec.name, err)
			}
			if !strings.Contains(err.Error(), ec.wantMsg) {
				t.Errorf("%s: error = %q, want substring %q", ec.name, err.Error(), ec.wantMsg)
			}
			if tc.TabCount() != beforeCount {
				t.Errorf("%s: tab count changed to %d", ec.name, tc.TabCount())
			}
		}
		return nil
	})
}

func TestTabbedContentGetTabGetPane(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("foo", WithID("foo")),
			NewTabPane("bar", WithID("bar")),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "foo" }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		tab, err := tc.GetTab("foo")
		if err != nil {
			return err
		}
		if tab == nil || tab.ID() != ContentTabAddPrefix("foo") {
			t.Errorf("GetTab(foo) = %v", tab)
		}
		pane, err := tc.GetPane("foo")
		if err != nil {
			return err
		}
		if pane == nil || pane.ID() != "foo" {
			t.Errorf("GetPane(foo) = %v", pane)
		}
		// GetTab accepts a TabPane, GetPane accepts a ContentTab.
		if got, err := tc.GetTab(pane); err != nil || got != tab {
			t.Errorf("GetTab(pane) = %v, %v", got, err)
		}
		if got, err := tc.GetPane(tab); err != nil || got != pane {
			t.Errorf("GetPane(tab) = %v, %v", got, err)
		}
		if _, err := tc.GetTab(""); err == nil || err.Error() != "'pane_id' must be a non-empty string or a TabPane with an id." {
			t.Errorf("GetTab(empty) err = %v", err)
		}
		if _, err := tc.GetPane(""); err == nil || err.Error() != "'pane_id' must be a non-empty string or a ContentTab with an id." {
			t.Errorf("GetPane(empty) err = %v", err)
		}
		if _, err := tc.GetTab("nope"); err == nil || !strings.Contains(err.Error(), "No nodes match") {
			t.Errorf("GetTab(nope) err = %v", err)
		}
		if _, err := tc.GetPane("nope"); err == nil || !strings.Contains(err.Error(), "No child found with id='nope'") {
			t.Errorf("GetPane(nope) err = %v", err)
		}
		if got, err := tc.GetTab(&TabPane{}); err == nil || got != nil {
			t.Errorf("GetTab(pane without id) = %v, %v; want nil, error", got, err)
		}
		if _, err := tc.GetPane(&ContentTab{}); err == nil {
			t.Error("GetPane(tab without id) should error")
		}
		return nil
	})
}

func TestTabbedContentRemoveAndClear(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("remove forward", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("Test 1", WithID("initial-1")),
				NewTabPane("Test 2", WithID("initial-2")),
				NewTabPane("Test 3", WithID("initial-3")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "initial-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			app.reset()
			if err := tc.RemovePane("initial-1").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 2 || tc.Active() != "initial-2" {
				t.Errorf("after remove initial-1: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			if app.clearedCount() != 0 || len(app.activatedSnapshot()) != 1 {
				t.Errorf("after remove initial-1: cleared=%d activated=%v", app.clearedCount(), app.activatedSnapshot())
			}
			if err := tc.RemovePane("initial-2").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.TabCount() != 1 || tc.Active() != "initial-3" {
				t.Errorf("after remove initial-2: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			if app.clearedCount() != 0 || len(app.activatedSnapshot()) != 2 {
				t.Errorf("after remove initial-2: cleared=%d activated=%v", app.clearedCount(), app.activatedSnapshot())
			}
			if err := tc.RemovePane("initial-3").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := wtrWaitFor(pilot, func() bool { return app.clearedCount() >= 1 }); err != nil {
				return err
			}
			if tc.TabCount() != 0 || tc.Active() != "" {
				t.Errorf("after remove initial-3: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			if app.clearedCount() != 1 {
				t.Errorf("cleared count = %d, want 1", app.clearedCount())
			}
			if ids := wtrContentTabIDs(tc); len(ids) != 0 {
				t.Errorf("remaining tab IDs = %v", ids)
			}
			if ids := wtrPaneIDs(tc); len(ids) != 0 {
				t.Errorf("remaining pane IDs = %v", ids)
			}
			return nil
		})
	})

	t.Run("remove reversed", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("Test 1", WithID("initial-1")),
				NewTabPane("Test 2", WithID("initial-2")),
				NewTabPane("Test 3", WithID("initial-3")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "initial-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			app.reset()
			for _, id := range []string{"initial-3", "initial-2"} {
				if err := tc.RemovePane(id).Await(); err != nil {
					return err
				}
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				if tc.Active() != "initial-1" {
					t.Errorf("after remove %s: active=%q, want initial-1", id, tc.Active())
				}
				if app.clearedCount() != 0 || len(app.activatedSnapshot()) != 0 {
					t.Errorf("after remove %s: cleared=%d activated=%v", id, app.clearedCount(), app.activatedSnapshot())
				}
			}
			if err := tc.RemovePane("initial-1").Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := wtrWaitFor(pilot, func() bool { return app.clearedCount() >= 1 }); err != nil {
				return err
			}
			if tc.TabCount() != 0 || tc.Active() != "" {
				t.Errorf("after remove last: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			if app.clearedCount() != 1 {
				t.Errorf("cleared count = %d, want 1", app.clearedCount())
			}
			return nil
		})
	})

	t.Run("clear panes", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("Test 1", WithID("initial-1")),
				NewTabPane("Test 2", WithID("initial-2")),
				NewTabPane("Test 3", WithID("initial-3")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "initial-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			app.reset()
			if err := tc.ClearPanes().Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := wtrWaitFor(pilot, func() bool { return app.clearedCount() >= 1 }); err != nil {
				return err
			}
			if tc.TabCount() != 0 || tc.Active() != "" {
				t.Errorf("after clear: count=%d active=%q", tc.TabCount(), tc.Active())
			}
			if app.clearedCount() != 1 {
				t.Errorf("cleared count = %d, want 1", app.clearedCount())
			}
			if ids := wtrContentTabIDs(tc); len(ids) != 0 {
				t.Errorf("remaining tab IDs = %v", ids)
			}
			if ids := wtrPaneIDs(tc); len(ids) != 0 {
				t.Errorf("remaining pane IDs = %v", ids)
			}
			return nil
		})
	})
}

func TestTabbedContentDisableEnable(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("via tabbed content", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("foo", WithID("foo")),
				NewTabPane("bar", WithID("bar")),
				NewTabPane("baz", WithID("baz")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "foo" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := tc.DisableTab("bar"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			tab, err := tc.GetTab("bar")
			if err != nil {
				return err
			}
			pane, err := tc.GetPane("bar")
			if err != nil {
				return err
			}
			if !tab.Disabled() || !pane.Disabled() {
				t.Errorf("after DisableTab: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			if tc.Active() != "foo" {
				t.Errorf("disabling inactive tab changed active to %q", tc.Active())
			}
			if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("bar")); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "foo" {
				t.Errorf("clicking disabled tab changed active to %q", tc.Active())
			}
			if err := tc.EnableTab("bar"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tab.Disabled() || pane.Disabled() {
				t.Errorf("after EnableTab: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("bar")); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "bar" {
				t.Errorf("clicking re-enabled tab active=%q, want bar", tc.Active())
			}
			return nil
		})
	})

	t.Run("via tab pane", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("foo", WithID("foo")),
				NewTabPane("bar", WithID("bar")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "foo" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			tab, err := tc.GetTab("bar")
			if err != nil {
				return err
			}
			pane, err := tc.GetPane("bar")
			if err != nil {
				return err
			}
			if err := pane.SetDisabled(true); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if !tab.Disabled() || !pane.Disabled() {
				t.Errorf("after pane disable: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("bar")); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "foo" {
				t.Errorf("clicking disabled tab active=%q, want foo", tc.Active())
			}
			if err := pane.SetDisabled(false); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tab.Disabled() || pane.Disabled() {
				t.Errorf("after pane enable: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("bar")); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "bar" {
				t.Errorf("clicking re-enabled tab active=%q, want bar", tc.Active())
			}
			return nil
		})
	})

	t.Run("via tab", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("foo", WithID("foo")),
				NewTabPane("bar", WithID("bar")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "foo" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			tab, err := tc.GetTab("bar")
			if err != nil {
				return err
			}
			pane, err := tc.GetPane("bar")
			if err != nil {
				return err
			}
			if err := tab.SetDisabled(true); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if !tab.Disabled() || !pane.Disabled() {
				t.Errorf("after tab disable: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			if err := tab.SetDisabled(false); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tab.Disabled() || pane.Disabled() {
				t.Errorf("after tab enable: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			return nil
		})
	})

	t.Run("disabling active tab does not deactivate it", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("tab-1", WithID("tab-1")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			tab, err := tc.GetTab("tab-1")
			if err != nil {
				return err
			}
			if err := tab.SetDisabled(true); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-1" {
				t.Errorf("active after disabling active tab = %q, want tab-1", tc.Active())
			}
			return nil
		})
	})

	t.Run("creating disabled tab", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("first", NewStatic("hello"), WithID("tab-1")),
				NewTabPane("second", NewStatic("world"), WithID("tab-2"), WithDisabled(true)),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			tab, err := tc.GetTab("tab-2")
			if err != nil {
				return err
			}
			pane, err := tc.GetPane("tab-2")
			if err != nil {
				return err
			}
			if !tab.Disabled() || !pane.Disabled() {
				t.Errorf("created disabled pane: tab=%v pane=%v", tab.Disabled(), pane.Disabled())
			}
			if _, err := pilot.Click("Tab#" + ContentTabAddPrefix("tab-2")); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-1" {
				t.Errorf("clicked created-disabled tab: active=%q, want tab-1", tc.Active())
			}
			return nil
		})
	})

	t.Run("navigation around disabled tabs", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("tab-1", WithID("tab-1")),
				NewTabPane("tab-2", WithID("tab-2")),
				NewTabPane("tab-3", WithID("tab-3")),
				NewTabPane("tab-4", WithID("tab-4")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			tab1, err := tc.GetTab("tab-1")
			if err != nil {
				return err
			}
			tab3, err := tc.GetTab("tab-3")
			if err != nil {
				return err
			}
			if err := tab1.SetDisabled(true); err != nil {
				return err
			}
			if err := tab3.SetDisabled(true); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-1" {
				t.Errorf("startup active = %q, want tab-1", tc.Active())
			}
			tabs := tc.contentTabs()
			if tabs == nil {
				t.Fatal("contentTabs() = nil")
			}
			steps := []struct {
				action func()
				want   string
			}{
				{tabs.ActionNextTab, "tab-2"},
				{tabs.ActionNextTab, "tab-4"},
				{tabs.ActionNextTab, "tab-2"},
				{tabs.ActionPreviousTab, "tab-4"},
			}
			for index, step := range steps {
				step.action()
				if err := wtrSettle(pilot); err != nil {
					return err
				}
				if tc.Active() != step.want {
					t.Errorf("step %d: active = %q, want %q", index, tc.Active(), step.want)
				}
			}
			return nil
		})
	})
}

func TestTabbedContentUnknownTabErrors(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("tab-1", WithID("tab-1")),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		cases := []struct {
			name string
			call func(string) error
			want string
		}{
			{"disable", tc.DisableTab, "There is no tab with ID '--content-tab-nope' to disable."},
			{"enable", tc.EnableTab, "There is no tab with ID '--content-tab-nope' to enable."},
			{"hide", tc.HideTab, "There is no tab with ID '--content-tab-nope' to hide."},
			{"show", tc.ShowTab, "There is no tab with ID '--content-tab-nope' to show."},
		}
		for _, tc := range cases {
			err := tc.call("nope")
			if err == nil {
				t.Errorf("%s: expected an error", tc.name)
				continue
			}
			if _, ok := errors.AsType[*TabsTabError](err); !ok {
				t.Errorf("%s: error type = %T, want *TabsTabError", tc.name, err)
			}
			if err.Error() != tc.want {
				t.Errorf("%s: error = %q, want %q", tc.name, err.Error(), tc.want)
			}
		}
		return nil
	})
}

func TestTabbedContentHideShow(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("active moves and messages", func(t *testing.T) {
		var tc *TabbedContent
		wtrRun(t, func() []any {
			tc = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("tab-1", WithID("tab-1")),
				NewTabPane("tab-2", WithID("tab-2")),
				NewTabPane("tab-3", WithID("tab-3")),
			))
			return []any{tc}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := tc.HideTab("tab-1"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-2" {
				t.Errorf("after hide tab-1: active=%q, want tab-2", tc.Active())
			}
			if err := tc.HideTab("tab-2"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-3" {
				t.Errorf("after hide tab-2: active=%q, want tab-3", tc.Active())
			}
			if err := tc.HideTab("tab-3"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "" }); err != nil {
				return err
			}
			if tc.Active() != "" {
				t.Errorf("after hiding all tabs: active=%q, want empty", tc.Active())
			}
			if err := tc.ShowTab("tab-1"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-1" {
				t.Errorf("after showing first tab with none active: active=%q, want tab-1", tc.Active())
			}
			if err := tc.ShowTab("tab-2"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if tc.Active() != "tab-1" {
				t.Errorf("after showing another tab: active=%q, want tab-1", tc.Active())
			}
			hidden, shown := app.hiddenShownCounts()
			if hidden != 3 || shown != 2 {
				t.Errorf("hidden=%d shown=%d, want hidden=3 shown=2", hidden, shown)
			}
			return nil
		})
	})

	t.Run("showing first tab activates it", func(t *testing.T) {
		for _, tabID := range []string{"tab-1", "tab-2"} {
			t.Run(tabID, func(t *testing.T) {
				var tc *TabbedContent
				wtrRun(t, func() []any {
					tc = NewTabbedContent(WithTabbedContentPanes(
						NewTabPane("tab-1", WithID("tab-1")),
						NewTabPane("tab-2", WithID("tab-2")),
					))
					return []any{tc}
				}, func(pilot *Pilot, app *wtrApp) error {
					if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
						return err
					}
					if err := wtrSettle(pilot); err != nil {
						return err
					}
					if err := tc.HideTab("tab-1"); err != nil {
						return err
					}
					if err := tc.HideTab("tab-2"); err != nil {
						return err
					}
					if err := wtrSettle(pilot); err != nil {
						return err
					}
					if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "" }); err != nil {
						return err
					}
					if tc.Active() != "" {
						t.Fatalf("active after hiding both = %q, want empty", tc.Active())
					}
					if err := tc.ShowTab(tabID); err != nil {
						return err
					}
					if err := wtrSettle(pilot); err != nil {
						return err
					}
					if tc.Active() != tabID {
						t.Errorf("active after showing %s = %q, want %q", tabID, tc.Active(), tabID)
					}
					return nil
				})
			})
		}
	})
}

func TestTabbedContentTitlesOnly(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent("foo", "bar", "baz")
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "tab-1" }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.TabCount() != 3 || tc.Active() != "tab-1" {
			t.Errorf("titles-only: count=%d active=%q", tc.TabCount(), tc.Active())
		}
		if tc.ActivePane() == nil || tc.ActivePane().ID() != "tab-1" {
			t.Errorf("ActivePane = %v", tc.ActivePane())
		}
		if tab, err := tc.GetTab("tab-1"); err != nil || tab.LabelText() != "foo" {
			t.Errorf("GetTab(tab-1) = %v, %v", tab, err)
		}
		if err := tc.SetActive("tab-2"); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.Active() != "tab-2" || tc.ActivePane() == nil || tc.ActivePane().ID() != "tab-2" {
			t.Errorf("after switch: active=%q activePane=%v", tc.Active(), tc.ActivePane())
		}
		return nil
	})
}

func TestTabbedContentWithChildrenCompose(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(
			WithTabbedContentInitial("bar"),
			WithChildren(
				NewTabPane("foo", WithID("foo"), NewStatic("Foo", WithID("foo-label"))),
				NewTabPane("bar", WithID("bar"), NewStatic("Bar", WithID("bar-label"))),
				NewTabPane("baz", WithID("baz"), NewStatic("Baz", WithID("baz-label"))),
			),
		)
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool {
			return tc.Active() == "bar" && wtrVisible(wtrRegion(tc, "bar-label"))
		}); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if tc.TabCount() != 3 || tc.Active() != "bar" {
			t.Errorf("WithChildren compose: count=%d active=%q", tc.TabCount(), tc.Active())
		}
		if wtrVisible(wtrRegion(tc, "foo-label")) || !wtrVisible(wtrRegion(tc, "bar-label")) || wtrVisible(wtrRegion(tc, "baz-label")) {
			t.Errorf("regions foo=%v bar=%v baz=%v",
				wtrRegion(tc, "foo-label"), wtrRegion(tc, "bar-label"), wtrRegion(tc, "baz-label"))
		}
		return nil
	})
}

func TestTabbedContentFocusPane(t *testing.T) {
	wtrQuietUpdates(t)
	var tc *TabbedContent
	wtrRun(t, func() []any {
		tc = NewTabbedContent(WithTabbedContentPanes(
			NewTabPane("foo", WithID("foo"), NewStatic("Foo", WithID("foo-label"))),
			NewTabPane("bar", WithID("bar"), NewStatic("Bar", WithID("bar-label"), WithCanFocus(true))),
		))
		return []any{tc}
	}, func(pilot *Pilot, app *wtrApp) error {
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "foo" }); err != nil {
			return err
		}
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		node, err := tc.QueryOne("#bar-label")
		if err != nil {
			return err
		}
		widget := widgetOf(node)
		if widget == nil {
			t.Fatal("bar-label widget not found")
		}
		widget.Focus()
		if err := wtrSettle(pilot); err != nil {
			return err
		}
		if err := wtrWaitFor(pilot, func() bool { return tc.Active() == "bar" }); err != nil {
			return err
		}
		if tc.Active() != "bar" {
			t.Errorf("focusing a widget in pane bar set active=%q, want bar", tc.Active())
		}
		return nil
	})
}

func TestTabbedContentNested(t *testing.T) {
	wtrQuietUpdates(t)

	t.Run("nested tabbed content", func(t *testing.T) {
		var outer *TabbedContent
		var inner *TabbedContent
		wtrRun(t, func() []any {
			inner = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("Inner Pane 1", WithID("inner-1")),
				NewTabPane("Inner Pane 2", WithID("inner-2")),
			))
			outer = NewTabbedContent(WithID("tabbed-content"),
				WithTabbedContentPanes(
					NewTabPane("Tab Pane 1", WithID("tab-1")),
					NewTabPane("Tab Pane 2", WithID("tab-2")),
					NewTabPane("Tab Pane 3", WithID("tab-3"), inner),
				),
			)
			return []any{outer}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool { return outer.Active() == "tab-1" && inner.Active() == "inner-1" }); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := outer.DisableTab("tab-1"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := outer.EnableTab("tab-1"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if err := outer.HideTab("tab-1"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if outer.Active() != "tab-2" {
				t.Errorf("after hiding outer tab-1: outer active=%q, want tab-2", outer.Active())
			}
			if err := outer.ShowTab("tab-1"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			// Disabling an inner pane must not affect an outer pane or tab.
			innerPane, err := inner.GetPane("inner-1")
			if err != nil {
				return err
			}
			if err = innerPane.SetDisabled(true); err != nil {
				return err
			}
			if err = wtrSettle(pilot); err != nil {
				return err
			}
			outerPane, err := outer.GetPane("tab-1")
			if err != nil {
				return err
			}
			outerTab, err := outer.GetTab("tab-1")
			if err != nil {
				return err
			}
			innerTab, err := inner.GetTab("inner-1")
			if err != nil {
				return err
			}
			if !innerTab.Disabled() {
				t.Error("inner tab was not disabled")
			}
			if outerTab.Disabled() || outerPane.Disabled() {
				t.Errorf("outer tab/pane were affected: tab=%v pane=%v", outerTab.Disabled(), outerPane.Disabled())
			}
			if outer.Active() != "tab-2" {
				t.Errorf("outer active changed to %q", outer.Active())
			}
			return nil
		})
	})

	t.Run("nested tabs do not interfere", func(t *testing.T) {
		var innerTabs *Tabs
		var outer *TabbedContent
		wtrRun(t, func() []any {
			innerTabs = NewTabs(
				NewTab("Tab1", WithID("duplicate")),
				NewTab("Tab2", WithID("stay-enabled")),
				WithID("test-tabs"),
			)
			outer = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("OuterTab", WithID("outer1"), innerTabs),
			))
			return []any{outer}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool {
				return innerTabs.ActiveTab() != nil && outer.Active() == "outer1"
			}); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if innerTabs.ActiveTab() == nil || innerTabs.ActiveTab().ID() != "duplicate" {
				t.Errorf("inner active tab = %v, want duplicate", innerTabs.ActiveTab())
			}
			if outer.Active() != "outer1" {
				t.Errorf("outer active = %q, want outer1", outer.Active())
			}
			if _, err := innerTabs.Disable("duplicate"); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			innerTab := innerTabs.GetTab("duplicate")
			if innerTab == nil || !innerTab.Disabled() {
				t.Errorf("inner tab not disabled: %v", innerTab)
			}
			pane, err := outer.GetPane("outer1")
			if err != nil {
				return err
			}
			if pane.Disabled() {
				t.Error("outer pane was disabled by inner tab disable")
			}
			if outer.Active() != "outer1" {
				t.Errorf("outer active after inner disable = %q", outer.Active())
			}
			if err := innerTabs.Clear().Await(); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if innerTabs.ActiveTab() != nil {
				t.Errorf("inner active after clear = %v, want nil", innerTabs.ActiveTab())
			}
			if outer.Active() != "outer1" {
				t.Errorf("outer active after inner clear = %q, want outer1", outer.Active())
			}
			return nil
		})
	})

	t.Run("tabs nested in tabbed content does not crash", func(t *testing.T) {
		var innerTabs *Tabs
		var outer *TabbedContent
		wtrRun(t, func() []any {
			innerTabs = NewTabs("Inner Tab")
			outer = NewTabbedContent(WithTabbedContentPanes(
				NewTabPane("Outer TabPane", WithID("outer-pane"), innerTabs),
			))
			return []any{outer}
		}, func(pilot *Pilot, app *wtrApp) error {
			if err := wtrWaitFor(pilot, func() bool {
				return innerTabs.ActiveTab() != nil && outer.Active() == "outer-pane"
			}); err != nil {
				return err
			}
			if err := wtrSettle(pilot); err != nil {
				return err
			}
			if innerTabs.ActiveTab() == nil || innerTabs.ActiveTab().ID() != "tab-1" {
				t.Errorf("inner active tab = %v", innerTabs.ActiveTab())
			}
			if outer.Active() != "outer-pane" {
				t.Errorf("outer active = %q, want outer-pane", outer.Active())
			}
			return nil
		})
	})
}

func TestContentTabPrefix(t *testing.T) {
	cases := []struct {
		input string
		add   string
		sans  string
	}{
		{"", "", ""},
		{"foo", "--content-tab-foo", "foo"},
		{"--content-tab-foo", "--content-tab---content-tab-foo", "foo"},
	}
	for _, tc := range cases {
		if got := ContentTabAddPrefix(tc.input); got != tc.add {
			t.Errorf("ContentTabAddPrefix(%q) = %q, want %q", tc.input, got, tc.add)
		}
		if got := ContentTabSansPrefix(tc.input); got != tc.sans {
			t.Errorf("ContentTabSansPrefix(%q) = %q, want %q", tc.input, got, tc.sans)
		}
	}
}

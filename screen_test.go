package textual

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txselection "github.com/chhongzh/go-textualize/selection"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// ---------------------------------------------------------------------------
// Test types
// ---------------------------------------------------------------------------

type screenTestScreen struct {
	Screen
}

func newScreenTestScreen(options ...WidgetOption) *screenTestScreen {
	screen := &screenTestScreen{}
	screen.Init(screen, options...)
	return screen
}

type screenTestModalByMethod struct {
	Screen
}

func (s *screenTestModalByMethod) DOMModal() bool { return true }

type screenTestConfiguredScreen struct {
	Screen
}

func (s *screenTestConfiguredScreen) DOMTitle() *string {
	title := "Configured"
	return &title
}

func (s *screenTestConfiguredScreen) DOMSubTitle() *string {
	subTitle := "Sub"
	return &subTitle
}

func (s *screenTestConfiguredScreen) DOMAutoFocus() *string {
	selector := "#second"
	return &selector
}

func (s *screenTestConfiguredScreen) DOMCSS() string {
	return "Screen { color: red; }"
}

func (s *screenTestConfiguredScreen) DOMCSSPath() any {
	return []string{"a.css", "b.css"}
}

func (s *screenTestConfiguredScreen) DOMHorizontalBreakpoints() []ScreenBreakpoint {
	return []ScreenBreakpoint{{Dimension: 80, ClassName: "wide"}, {Dimension: 40, ClassName: "narrow"}}
}

func (s *screenTestConfiguredScreen) DOMVerticalBreakpoints() []ScreenBreakpoint {
	return []ScreenBreakpoint{{Dimension: 30, ClassName: "tall"}}
}

func (s *screenTestConfiguredScreen) DOMCommands() []any { return []any{"command"} }

func (s *screenTestConfiguredScreen) DOMAllowInMaximizedView() *string {
	selector := "Footer"
	return &selector
}

func (s *screenTestConfiguredScreen) DOMEscapeToMinimize() *bool {
	value := true
	return &value
}

func newScreenTestConfiguredScreen() *screenTestConfiguredScreen {
	screen := &screenTestConfiguredScreen{}
	screen.Init(screen)
	return screen
}

// ScreenTestTypedWidget is a distinct widget type used for type-selector tests.
type ScreenTestTypedWidget struct {
	Widget
}

func newScreenTestTypedWidget(id string) *ScreenTestTypedWidget {
	widget := &ScreenTestTypedWidget{}
	widget.Init(widget, WithID(id))
	widget.CanFocus = true
	return widget
}

// screenTestSortedWidget provides a custom focus sort key.
type screenTestSortedWidget struct {
	Widget
	key [2]int
}

func newScreenTestSortedWidget(id string, y, x int) *screenTestSortedWidget {
	widget := &screenTestSortedWidget{key: [2]int{y, x}}
	widget.Init(widget, WithID(id))
	widget.CanFocus = true
	return widget
}

func (w *screenTestSortedWidget) FocusSortKey() (int, int) {
	return w.key[0], w.key[1]
}

// screenTestBindingWidget declares bindings and a check_action implementation.
type screenTestBindingWidget struct {
	Widget
	bindings []txbinding.BindingType
	states   map[string]*bool
}

func newScreenTestBindingWidget(id string, bindings ...txbinding.BindingType) *screenTestBindingWidget {
	widget := &screenTestBindingWidget{bindings: bindings, states: map[string]*bool{}}
	widget.Init(widget, WithID(id))
	widget.CanFocus = true
	return widget
}

func (w *screenTestBindingWidget) DOMBindings() []txbinding.BindingType { return w.bindings }

func (w *screenTestBindingWidget) CheckAction(action string, parameters ...any) *bool {
	if state, ok := w.states[action]; ok {
		return state
	}
	enabled := true
	return &enabled
}

// screenTestSelectionWidget reports selection text and attachment.
type screenTestSelectionWidget struct {
	Widget
	text     string
	ending   string
	updates  []*txselection.Selection
	attached bool
}

func newScreenTestSelectionWidget(id, text, ending string) *screenTestSelectionWidget {
	widget := &screenTestSelectionWidget{text: text, ending: ending, attached: true}
	widget.Init(widget, WithID(id))
	return widget
}

func (w *screenTestSelectionWidget) IsAttached() bool { return w.attached }

func (w *screenTestSelectionWidget) GetSelection(selection txselection.Selection) (string, string) {
	return w.text, w.ending
}

func (w *screenTestSelectionWidget) SelectionUpdated(selection *txselection.Selection) {
	w.updates = append(w.updates, selection)
}

// screenTestRegionTarget implements Region() for pilotMouseMessageArguments.
type screenTestRegionTarget struct {
	region txgeom.Region
}

func (t screenTestRegionTarget) Region() txgeom.Region { return t.region }

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func screenTestAddChildren(t *testing.T, parent any, children ...any) {
	t.Helper()
	parentNode := domNodeOf(parent)
	if parentNode == nil {
		t.Fatalf("parent %T is not a DOM node", parent)
	}
	for _, child := range children {
		if err := parentNode.AddChild(child); err != nil {
			t.Fatalf("AddChild(%T): %v", child, err)
		}
	}
}

func screenTestFocusWidget(id string, focusable bool) *Widget {
	widget := NewWidget(WithID(id))
	widget.CanFocus = focusable
	return widget
}

func screenTestIDs(widgets []any) []string {
	ids := make([]string, len(widgets))
	for index, widget := range widgets {
		if node := domNodeOf(widget); node != nil {
			ids[index] = node.ID()
		}
	}
	return ids
}

func screenTestNewPump() *MessagePump {
	pump := &MessagePump{}
	pump.Init(pump, nil)
	return pump
}

// ---------------------------------------------------------------------------
// Construction and defaults
// ---------------------------------------------------------------------------

func TestScreenDefaultCSSMatchesUpstream(t *testing.T) {
	// Python: Screen.DEFAULT_CSS (byte-exact, including trailing spaces).
	expected := "\n    Screen {\n        layout: vertical;\n        overflow-y: auto;\n" +
		"        background: $background;        \n        \n        &:inline {\n" +
		"            height: auto;\n            min-height: 1;\n" +
		"            border-top: tall $background;\n            border-bottom: tall $background;\n        }\n" +
		"        & > .screen--selection {\n            background: $screen-selection-background;\n" +
		"            color: $screen-selection-foreground;           \n        }\n" +
		"        &:ansi {\n            background: ansi_default;\n            color: ansi_default;\n" +
		"            &.-screen-suspended {\n                text-style: dim;\n" +
		"                ScrollBar {\n                    text-style: not dim;\n                }\n            }\n" +
		"            &:inline {\n                border-top: tall $ansi-background;\n" +
		"                border-bottom: tall $ansi-background;\n            }\n        }\n    }\n    \n    "
	if ScreenDefaultCSS != expected {
		t.Errorf("ScreenDefaultCSS mismatch:\ngot  %q\nwant %q", ScreenDefaultCSS, expected)
	}

	expectedModal := "\n    ModalScreen {\n        layout: vertical;\n        overflow-y: auto;\n" +
		"        background: $background 60%;\n        &:ansi {\n" +
		"            background: transparent;                   \n        }\n    }\n    "
	if ModalScreenDefaultCSS != expectedModal {
		t.Errorf("ModalScreenDefaultCSS mismatch:\ngot  %q\nwant %q", ModalScreenDefaultCSS, expectedModal)
	}
	if got := (&Screen{}).DOMDefaultCSS(); got != ScreenDefaultCSS {
		t.Errorf("base Screen.DOMDefaultCSS != ScreenDefaultCSS")
	}
}

func TestScreenConstructionDefaults(t *testing.T) {
	screen := NewScreen()
	if screen == nil {
		t.Fatal("NewScreen returned nil")
	}
	if !screen.IsScreen() {
		t.Error("IsScreen() = false, want true")
	}
	if screen.ScreenBase() != screen {
		t.Error("ScreenBase() should return the receiver")
	}
	if screen.IsModal() {
		t.Error("new Screen should not be modal")
	}
	if screen.IsCurrent() || screen.IsActive() {
		t.Error("detached Screen should not be current or active")
	}
	if screen.Title != nil || screen.SubTitle != nil {
		t.Errorf("Title/SubTitle = %v/%v, want nil/nil", screen.Title, screen.SubTitle)
	}
	if screen.AutoFocus != nil {
		t.Errorf("AutoFocus = %v, want nil", screen.AutoFocus)
	}
	if screen.CSS != "" {
		t.Errorf("CSS = %q, want empty", screen.CSS)
	}
	if screen.CSSPath != nil {
		t.Errorf("CSSPath = %v, want nil", screen.CSSPath)
	}
	if len(screen.CSSPaths) != 0 {
		t.Errorf("CSSPaths = %v, want empty", screen.CSSPaths)
	}
	if screen.CSSUpdateCount != -1 {
		t.Errorf("CSSUpdateCount = %d, want -1", screen.CSSUpdateCount)
	}
	if screen.Focused != nil {
		t.Errorf("Focused = %v, want nil", screen.Focused)
	}
	if screen.Maximized != nil {
		t.Errorf("Maximized = %v, want nil", screen.Maximized)
	}
	if screen.StackUpdates != 0 {
		t.Errorf("StackUpdates = %d, want 0", screen.StackUpdates)
	}
	if screen.Selecting {
		t.Error("Selecting = true, want false")
	}
	if screen.SelectState != nil {
		t.Errorf("SelectState = %v, want nil", screen.SelectState)
	}
	if screen.MouseDownOffset != nil {
		t.Errorf("MouseDownOffset = %v, want nil", screen.MouseDownOffset)
	}
	if screen.Selections == nil || len(screen.Selections) != 0 {
		t.Errorf("Selections = %v, want empty non-nil map", screen.Selections)
	}
	if screen.PointerShape != txcsstypes.PointerShapeDefault {
		t.Errorf("PointerShape = %q, want default", screen.PointerShape)
	}
	if screen.ScreenLayoutRefreshSignal == nil || screen.BindingsUpdatedSignal == nil || screen.TextSelectionStartedSignal == nil {
		t.Error("screen signals should be initialized")
	}
	if screen.Compositor() == nil {
		t.Error("Compositor() = nil, want compositor")
	}
	if screen.LayoutWidgets == nil {
		t.Error("LayoutWidgets should be initialized")
	}
	if UpdatePeriod != 1.0/float64(MaxFPS) {
		t.Errorf("UpdatePeriod = %v, want 1/MaxFPS", UpdatePeriod)
	}
	if got := screen.DOMComponentClasses(); !reflect.DeepEqual(got, []string{"screen--selection"}) {
		t.Errorf("DOMComponentClasses() = %v", got)
	}
	bindings := screen.DOMBindings()
	if len(bindings) != 3 {
		t.Fatalf("DOMBindings() length = %d, want 3", len(bindings))
	}
	type expectedBinding struct {
		key, action, description string
		show                     bool
	}
	expectedBindings := []expectedBinding{
		{"tab", "app.focus_next", "Focus Next", false},
		{"shift+tab", "app.focus_previous", "Focus Previous", false},
		{"ctrl+c,super+c", "screen.copy_text", "Copy selected text", false},
	}
	for index, expected := range expectedBindings {
		binding, ok := bindings[index].(txbinding.Binding)
		if !ok {
			t.Fatalf("binding %d is %T, want Binding", index, bindings[index])
		}
		if binding.Key != expected.key || binding.Action != expected.action || binding.Description != expected.description || binding.Show != expected.show {
			t.Errorf("binding %d = %+v, want %+v", index, binding, expected)
		}
	}
}

func TestScreenOptions(t *testing.T) {
	screen := newScreenTestScreen(WithID("main"), WithClasses("alpha beta"), WithName("Main"))
	if got := screen.ID(); got != "main" {
		t.Errorf("ID() = %q, want main", got)
	}
	if !screen.HasClass("alpha", "beta") {
		t.Error("classes alpha/beta not set")
	}
	if got := screen.Name(); got != "Main" {
		t.Errorf("Name() = %q, want Main", got)
	}
	if got := screen.CSSIdentifier(); got != "screenTestScreen#main" {
		// Class name comes from the concrete Go type.
		if !strings.HasSuffix(got, "#main") {
			t.Errorf("CSSIdentifier() = %q, want suffix #main", got)
		}
	}

	if _, err := NewScreenChecked(WithID("valid-id"), WithClasses("ok")); err != nil {
		t.Errorf("NewScreenChecked(valid) error = %v", err)
	}
	if _, err := NewScreenChecked(WithID("invalid id")); err == nil {
		t.Error("NewScreenChecked(invalid id) expected an error")
	}
}

func TestModalScreens(t *testing.T) {
	modal := NewModalScreen(WithID("modal"))
	if !modal.IsModal() {
		t.Error("NewModalScreen.IsModal() = false, want true")
	}
	if got := modal.DOMDefaultCSS(); got != ModalScreenDefaultCSS {
		t.Error("ModalScreen.DOMDefaultCSS != ModalScreenDefaultCSS")
	}
	if !modal.IsScreen() {
		t.Error("ModalScreen should be a Screen")
	}

	system := NewSystemModalScreen()
	if !system.IsModal() {
		t.Error("NewSystemModalScreen.IsModal() = false, want true")
	}
	if system.DOMInheritCSS() {
		t.Error("SystemModalScreen.DOMInheritCSS() = true, want false")
	}

	byMethod := &screenTestModalByMethod{}
	byMethod.Init(byMethod)
	if !byMethod.IsModal() {
		t.Error("DOMModal method should make the screen modal")
	}

	plain := newScreenTestScreen()
	if plain.IsModal() {
		t.Error("plain test screen should not be modal")
	}
}

func TestScreenClassConfiguration(t *testing.T) {
	screen := newScreenTestConfiguredScreen()
	if screen.Title != "Configured" {
		t.Errorf("Title = %v, want Configured", screen.Title)
	}
	if screen.SubTitle != "Sub" {
		t.Errorf("SubTitle = %v, want Sub", screen.SubTitle)
	}
	if value, ok := screen.classAutoFocus(); !ok || value == nil || *value != "#second" {
		t.Errorf("AutoFocus class value = %v, %v", value, ok)
	}
	if css, ok := screen.classCSS(); !ok || css != "Screen { color: red; }" {
		t.Errorf("CSS class value = %q, %v", css, ok)
	}
	if value, ok := screen.classAllowInMaximizedView(); !ok || value == nil || *value != "Footer" {
		t.Errorf("AllowInMaximizedView class value = %v, %v", value, ok)
	}
	if value, ok := screen.classEscapeToMinimize(); !ok || value == nil || !*value {
		t.Errorf("EscapeToMinimize class value = %v, %v", value, ok)
	}
	if commands, ok := screen.classCommands(); !ok || len(commands) != 1 || commands[0] != "command" {
		t.Errorf("DOMCommands = %v, %v", commands, ok)
	}
	if len(screen.CSSPaths) != 2 || !strings.HasSuffix(screen.CSSPaths[0], "a.css") || !strings.HasSuffix(screen.CSSPaths[1], "b.css") {
		t.Errorf("CSSPaths = %v, want a.css and b.css", screen.CSSPaths)
	}
	horizontal, declared := screen.horizontalBreakpoints()
	if !declared || len(horizontal) != 2 || horizontal[0] != (ScreenBreakpoint{Dimension: 80, ClassName: "wide"}) {
		t.Errorf("horizontalBreakpoints() = %v, %v", horizontal, declared)
	}
	vertical, declared := screen.verticalBreakpoints()
	if !declared || len(vertical) != 1 || vertical[0] != (ScreenBreakpoint{Dimension: 30, ClassName: "tall"}) {
		t.Errorf("verticalBreakpoints() = %v, %v", vertical, declared)
	}

	// Field overrides class method.
	screen.HorizontalBreakpoints = []ScreenBreakpoint{{Dimension: 50, ClassName: "field"}}
	horizontal, declared = screen.horizontalBreakpoints()
	if !declared || len(horizontal) != 1 || horizontal[0].ClassName != "field" {
		t.Errorf("field HorizontalBreakpoints not used: %v", horizontal)
	}
}

func TestScreenBreakpointClasses(t *testing.T) {
	breakpoints := []ScreenBreakpoint{
		{Dimension: 40, ClassName: "narrow"},
		{Dimension: 80, ClassName: "wide"},
		{Dimension: 60, ClassName: "medium"},
	}
	cases := []struct {
		dimension int
		want      []string
	}{
		{120, []string{"wide"}},
		{80, []string{"wide"}},
		{79, []string{"medium"}},
		{60, []string{"medium"}},
		{41, []string{"narrow"}},
		{40, []string{"narrow"}},
		{39, nil},
	}
	for _, tc := range cases {
		got := screenBreakpointClasses(tc.dimension, breakpoints)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("screenBreakpointClasses(%d) = %v, want %v", tc.dimension, got, tc.want)
		}
	}
	if got := screenBreakpointClasses(100, nil); got != nil {
		t.Errorf("screenBreakpointClasses(nil) = %v, want nil", got)
	}
	if got := NewScreenBreakpoint(70, "small"); got.Dimension != 70 || got.ClassName != "small" {
		t.Errorf("NewScreenBreakpoint = %+v", got)
	}
}

func TestScreenOnResizeBreakpoints(t *testing.T) {
	cases := []struct {
		name      string
		size      txgeom.Size
		wantClass []string
		denyClass []string
	}{
		{"wide-and-tall", txgeom.Size{Width: 100, Height: 40}, []string{"wide", "tall"}, []string{"narrow"}},
		{"wide-only", txgeom.Size{Width: 90, Height: 20}, []string{"wide"}, []string{"tall", "narrow"}},
		{"narrow-only", txgeom.Size{Width: 50, Height: 10}, []string{"narrow"}, []string{"wide", "tall"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			screen := newScreenTestConfiguredScreen()
			event := NewResize(tc.size, tc.size, nil, nil)
			screen.OnResize(event)
			if !event.Stopped() {
				t.Error("Resize event should be stopped by Screen.OnResize")
			}
			for _, class := range tc.wantClass {
				if !screen.HasClass(class) {
					t.Errorf("screen missing class %q (classes checked); have %v", class, screen.Classes())
				}
			}
			for _, class := range tc.denyClass {
				if screen.HasClass(class) {
					t.Errorf("screen unexpectedly has class %q", class)
				}
			}
		})
	}

	// Resize event previously applied classes are removed when no longer matching.
	screen := newScreenTestConfiguredScreen()
	screen.OnResize(NewResize(txgeom.Size{Width: 100, Height: 40}, txgeom.Size{Width: 100, Height: 40}, nil, nil))
	if !screen.HasClass("wide", "tall") {
		t.Fatalf("expected wide+tall, classes=%v", screen.Classes())
	}
	screen.OnResize(NewResize(txgeom.Size{Width: 30, Height: 10}, txgeom.Size{Width: 30, Height: 10}, nil, nil))
	if screen.HasClass("wide") || screen.HasClass("tall") {
		t.Errorf("stale breakpoint classes remain: %v", screen.Classes())
	}
}

// ---------------------------------------------------------------------------
// Focus chain and focus management
// ---------------------------------------------------------------------------

func TestScreenFocusChain(t *testing.T) {
	screen := newScreenTestScreen()
	a := screenTestFocusWidget("a", true)
	hidden := screenTestFocusWidget("hidden", true)
	hidden.SetVisible(false)
	container := NewWidget(WithID("container"))
	d := screenTestFocusWidget("d", true)
	screenTestAddChildren(t, container, d)
	b := screenTestFocusWidget("b", true)
	disabled := screenTestFocusWidget("disabled", true)
	disabled.SetDisabled(true)
	plain := screenTestFocusWidget("plain", false)
	blocked := NewWidget(WithID("blocked"))
	blocked.CanFocusChildren = false
	inner := screenTestFocusWidget("inner", true)
	screenTestAddChildren(t, blocked, inner)
	c := screenTestFocusWidget("c", true)
	screenTestAddChildren(t, screen, a, hidden, container, b, disabled, plain, blocked, c)

	got := screenTestIDs(screen.FocusChain())
	want := []string{"a", "d", "b", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FocusChain() = %v, want %v", got, want)
	}

	// Hidden containers skip their children.
	container.SetVisible(false)
	got = screenTestIDs(screen.FocusChain())
	want = []string{"a", "b", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FocusChain() with hidden container = %v, want %v", got, want)
	}
	container.SetVisible(true)
}

func TestScreenFocusChainSorting(t *testing.T) {
	screen := newScreenTestScreen()
	first := newScreenTestSortedWidget("first", 5, 2)
	second := newScreenTestSortedWidget("second", 1, 10)
	third := newScreenTestSortedWidget("third", 1, 3)
	fourth := newScreenTestSortedWidget("fourth", 5, 1)
	screenTestAddChildren(t, screen, first, second, third, fourth)

	got := screenTestIDs(screen.FocusChain())
	want := []string{"third", "second", "fourth", "first"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FocusChain() sorted = %v, want %v", got, want)
	}
}

func TestScreenFocusChainTrap(t *testing.T) {
	screen := newScreenTestScreen()
	outside := screenTestFocusWidget("outside", true)
	trap := NewWidget(WithID("trap"))
	trap.TrapFocus()
	t1 := screenTestFocusWidget("t1", true)
	t2 := screenTestFocusWidget("t2", true)
	screenTestAddChildren(t, trap, t1, t2)
	screenTestAddChildren(t, screen, outside, trap)

	screen.Focused = t1
	got := screenTestIDs(screen.FocusChain())
	want := []string{"t1", "t2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FocusChain() with trap = %v, want %v", got, want)
	}

	screen.Focused = outside
	got = screenTestIDs(screen.FocusChain())
	want = []string{"outside", "t1", "t2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FocusChain() outside trap = %v, want %v", got, want)
	}
}

func TestScreenSetFocusAndMoveFocus(t *testing.T) {
	screen := newScreenTestScreen()
	a := screenTestFocusWidget("a", true)
	b := screenTestFocusWidget("b", true)
	c := screenTestFocusWidget("c", true)
	plain := screenTestFocusWidget("plain", false)
	screenTestAddChildren(t, screen, a, plain, b, c)
	_ = a.AddClass("special")
	_ = c.AddClass("special")

	// Focusing a non-focusable widget does nothing.
	screen.SetFocus(plain)
	if screen.Focused != nil {
		t.Errorf("SetFocus(non-focusable) focused %v", screen.Focused)
	}

	screen.SetFocus(a)
	if !screenSameWidget(screen.Focused, a) {
		t.Fatalf("SetFocus(a) focused %v", screen.Focused)
	}

	// focus_next / focus_previous cycle through the chain.
	if got := screen.FocusNext(); !screenSameWidget(got, b) {
		t.Errorf("FocusNext() = %v, want b", screenTestIDs([]any{got}))
	}
	if got := screen.FocusNext(); !screenSameWidget(got, c) {
		t.Errorf("FocusNext() = %v, want c", screenTestIDs([]any{got}))
	}
	if got := screen.FocusNext(); !screenSameWidget(got, a) {
		t.Errorf("FocusNext() should wrap to a, got %v", screenTestIDs([]any{got}))
	}
	if got := screen.FocusPrevious(); !screenSameWidget(got, c) {
		t.Errorf("FocusPrevious() should wrap to c, got %v", screenTestIDs([]any{got}))
	}
	if got := screen.FocusPrevious(); !screenSameWidget(got, b) {
		t.Errorf("FocusPrevious() = %v, want b", screenTestIDs([]any{got}))
	}

	// Selector filters.
	if got := screen.FocusNext(".special"); !screenSameWidget(got, c) {
		t.Errorf("FocusNext(.special) = %v, want c", screenTestIDs([]any{got}))
	}
	if got := screen.FocusNext(".special"); !screenSameWidget(got, a) {
		t.Errorf("FocusNext(.special) = %v, want a", screenTestIDs([]any{got}))
	}
	if got := screen.FocusPrevious(".special"); !screenSameWidget(got, c) {
		t.Errorf("FocusPrevious(.special) = %v, want c", screenTestIDs([]any{got}))
	}
	if got := screen.FocusNext("#b"); !screenSameWidget(got, b) {
		t.Errorf("FocusNext(#b) = %v, want b", screenTestIDs([]any{got}))
	}

	// MoveFocus with direction 0 keeps focus when it still matches.
	if got := screen.MoveFocus(0, "#b"); !screenSameWidget(got, b) {
		t.Errorf("MoveFocus(0, #b) = %v, want b", screenTestIDs([]any{got}))
	}

	// ActionFocus / ActionBlur.
	if err := screen.ActionFocus("#c"); err != nil {
		t.Errorf("ActionFocus error = %v", err)
	}
	if !screenSameWidget(screen.Focused, c) {
		t.Errorf("ActionFocus(#c) focused %v, want c", screenTestIDs([]any{screen.Focused}))
	}
	if err := screen.ActionFocus("#does-not-exist"); err != nil {
		t.Errorf("ActionFocus(missing) error = %v", err)
	}
	if !screenSameWidget(screen.Focused, c) {
		t.Error("ActionFocus(missing) changed focus")
	}
	if err := screen.ActionBlur(); err != nil {
		t.Errorf("ActionBlur error = %v", err)
	}
	if screen.Focused != nil {
		t.Errorf("ActionBlur left Focused = %v", screen.Focused)
	}

	// MoveFocus with no focus selects the first matching widget.
	if got := screen.MoveFocus(1, "#c"); !screenSameWidget(got, c) {
		t.Errorf("MoveFocus with no focus = %v, want c", screenTestIDs([]any{got}))
	}
}

func TestScreenSetFocusOptions(t *testing.T) {
	screen := newScreenTestScreen()
	widget := screenTestFocusWidget("w", true)
	screenTestAddChildren(t, screen, widget)
	screen.SetFocusWithOptions(widget, WithScrollVisible(false), WithFromAppFocus(true))
	if !screenSameWidget(screen.Focused, widget) {
		t.Fatalf("SetFocusWithOptions did not focus widget")
	}
}

func TestScreenResetFocus(t *testing.T) {
	screen := newScreenTestScreen()
	a := screenTestFocusWidget("a", true)
	b := screenTestFocusWidget("b", true)
	c := screenTestFocusWidget("c", true)
	screenTestAddChildren(t, screen, a, b, c)

	// Not the focused widget: no-op.
	screen.SetFocus(b)
	screen.ResetFocus(a)
	if !screenSameWidget(screen.Focused, b) {
		t.Fatalf("ResetFocus(non-focused) changed focus")
	}

	// b -> previous in chain is a.
	screen.ResetFocus(b)
	if !screenSameWidget(screen.Focused, a) {
		t.Errorf("ResetFocus(b) focused %v, want a", screenTestIDs([]any{screen.Focused}))
	}
	// a -> wraps to c.
	screen.ResetFocus(a)
	if !screenSameWidget(screen.Focused, c) {
		t.Errorf("ResetFocus(a) focused %v, want c", screenTestIDs([]any{screen.Focused}))
	}

	// Avoiding skips candidates.
	screen.SetFocus(b)
	screen.ResetFocus(b, []any{a})
	if !screenSameWidget(screen.Focused, c) {
		t.Errorf("ResetFocus(b, avoiding a) focused %v, want c", screenTestIDs([]any{screen.Focused}))
	}

	// All candidates avoided: clear focus.
	screen.SetFocus(b)
	screen.ResetFocus(b, []any{a, c})
	if screen.Focused != nil {
		t.Errorf("ResetFocus with all avoided focused %v, want nil", screen.Focused)
	}

	// Hidden focused widget not in chain: choose a visible focusable sibling.
	screen.SetFocus(b)
	b.SetVisible(false)
	screen.ResetFocus(b)
	if screen.Focused == nil || screenSameWidget(screen.Focused, b) {
		t.Errorf("ResetFocus(hidden) focused %v, want visible sibling", screen.Focused)
	}
}

func TestScreenAutoFocus(t *testing.T) {
	screen := newScreenTestConfiguredScreen()
	first := screenTestFocusWidget("first", true)
	second := screenTestFocusWidget("second", true)
	screenTestAddChildren(t, screen, first, second)

	screen.UpdateAutoFocus()
	if !screenSameWidget(screen.Focused, second) {
		t.Errorf("UpdateAutoFocus focused %v, want second (#second)", screen.Focused)
	}

	// Explicit AutoFocus field overrides the class method.
	screen2 := newScreenTestConfiguredScreen()
	first2 := screenTestFocusWidget("first", true)
	second2 := screenTestFocusWidget("second", true)
	screenTestAddChildren(t, screen2, first2, second2)
	selector := "#first"
	screen2.AutoFocus = &selector
	screen2.UpdateAutoFocus()
	if !screenSameWidget(screen2.Focused, first2) {
		t.Errorf("UpdateAutoFocus with AutoFocus field focused %v, want first", screen2.Focused)
	}

	// An empty AUTO_FOCUS disables auto-focus.
	screen3 := newScreenTestConfiguredScreen()
	widget3 := screenTestFocusWidget("second", true)
	screenTestAddChildren(t, screen3, widget3)
	empty := ""
	screen3.AutoFocus = &empty
	screen3.UpdateAutoFocus()
	if screen3.Focused != nil {
		t.Errorf("AutoFocus='' should not focus anything, got %v", screen3.Focused)
	}

	// Existing focus is preserved.
	screen.SetFocus(first)
	screen.UpdateAutoFocus()
	if !screenSameWidget(screen.Focused, first) {
		t.Errorf("UpdateAutoFocus changed existing focus to %v", screen.Focused)
	}
}

func TestScreenMaximize(t *testing.T) {
	screen := newScreenTestScreen()
	plain := screenTestFocusWidget("plain", false)
	focusable := screenTestFocusWidget("focusable", true)
	container := screenTestFocusWidget("container", true)
	child := screenTestFocusWidget("child", true)
	screenTestAddChildren(t, container, child)
	screenTestAddChildren(t, screen, plain, focusable, container)

	if screen.Maximize(plain) {
		t.Error("Maximize(non-maximizable) = true, want false")
	}
	if screen.Maximized != nil {
		t.Errorf("Maximized = %v, want nil", screen.Maximized)
	}

	if !screen.Maximize(focusable) {
		t.Error("Maximize(focusable) = false, want true")
	}
	if !screenSameWidget(screen.Maximized, focusable) {
		t.Errorf("Maximized = %v, want focusable", screen.Maximized)
	}
	if !screen.HasClass("-maximized-view") || !focusable.HasClass("-maximized") {
		t.Errorf("maximize classes missing: screen=%v widget=%v", screen.Classes(), focusable.Classes())
	}

	screen.Minimize()
	if screen.Maximized != nil {
		t.Errorf("Minimize left Maximized = %v", screen.Maximized)
	}
	if screen.HasClass("-maximized-view") || focusable.HasClass("-maximized") {
		t.Error("Minimize did not remove maximize classes")
	}

	// With container=true (default), maximizing a child maximizes its maximizable ancestor.
	if !screen.Maximize(child) {
		t.Error("Maximize(child) = false, want true")
	}
	if !screenSameWidget(screen.Maximized, container) {
		t.Errorf("Maximize(child) maximized %v, want container", screen.Maximized)
	}
	if !container.HasClass("-maximized") {
		t.Error("container missing -maximized class")
	}
	screen.Minimize()

	// ActionMaximize uses the focused widget.
	screen.SetFocus(focusable)
	if err := screen.ActionMaximize(); err != nil {
		t.Errorf("ActionMaximize error = %v", err)
	}
	if !screenSameWidget(screen.Maximized, focusable) {
		t.Errorf("ActionMaximize maximized %v, want focusable", screen.Maximized)
	}
	if err := screen.ActionMinimize(); err != nil {
		t.Errorf("ActionMinimize error = %v", err)
	}
	if screen.Maximized != nil {
		t.Errorf("ActionMinimize left Maximized = %v", screen.Maximized)
	}

	// With no focus, ActionMaximize is a no-op.
	screen.SetFocus(nil)
	if err := screen.ActionMaximize(); err != nil {
		t.Errorf("ActionMaximize(no focus) error = %v", err)
	}
	if screen.Maximized != nil {
		t.Errorf("ActionMaximize(no focus) maximized %v", screen.Maximized)
	}
}

// ---------------------------------------------------------------------------
// Bindings
// ---------------------------------------------------------------------------

func TestScreenActiveBindingsAndChains(t *testing.T) {
	screen := newScreenTestScreen()

	active := screen.ActiveBindings()
	for key, wantAction := range map[string]string{
		"tab":       "app.focus_next",
		"shift+tab": "app.focus_previous",
		"ctrl+c":    "screen.copy_text",
		"super+c":   "screen.copy_text",
	} {
		binding, ok := active[key]
		if !ok {
			t.Errorf("ActiveBindings missing %q", key)
			continue
		}
		if binding.Binding.Action != wantAction {
			t.Errorf("ActiveBindings[%q].Action = %q, want %q", key, binding.Binding.Action, wantAction)
		}
		if !binding.Enabled {
			t.Errorf("ActiveBindings[%q].Enabled = false, want true", key)
		}
		if !screenSameWidget(binding.Node, screen) {
			t.Errorf("ActiveBindings[%q].Node = %v, want screen", key, binding.Node)
		}
	}

	chain := screen.BindingChain()
	if len(chain) != 2 {
		t.Fatalf("BindingChain() length = %d, want 2", len(chain))
	}
	if !screenSameWidget(chain[0].Node, screen) {
		t.Errorf("BindingChain()[0].Node = %v, want screen", chain[0].Node)
	}
	if len(chain[1].Bindings.Keys()) != 0 {
		t.Errorf("BindingChain()[1].Bindings = %v, want empty", chain[1].Bindings.Keys())
	}
	if modalChain := screen.ModalBindingChain(); len(modalChain) != len(chain) {
		t.Errorf("ModalBindingChain() length = %d, want %d for non-modal", len(modalChain), len(chain))
	}

	// Focused widget bindings appear first; the chain is the focused widget
	// and its ancestors (the screen), without the app namespace.
	widget := newScreenTestBindingWidget("widget", txbinding.NewBinding("x", "do_x", txbinding.WithBindingDescription("Do X")))
	screenTestAddChildren(t, screen, widget)
	screen.SetFocus(widget)
	chain = screen.BindingChain()
	if len(chain) != 2 {
		t.Fatalf("BindingChain() with focus length = %d, want 2", len(chain))
	}
	if !screenSameWidget(chain[0].Node, widget) {
		t.Errorf("BindingChain()[0].Node = %v, want widget", chain[0].Node)
	}
	if keys := chain[0].Bindings.Keys(); !reflect.DeepEqual(keys, []string{"x"}) {
		t.Errorf("widget binding keys = %v, want [x]", keys)
	}
	if !screenSameWidget(chain[1].Node, screen) {
		t.Errorf("BindingChain()[1].Node = %v, want screen", chain[1].Node)
	}

	active = screen.ActiveBindings()
	if binding, ok := active["x"]; !ok {
		t.Error("ActiveBindings missing widget binding x")
	} else if binding.Binding.Action != "do_x" || !binding.Enabled || !screenSameWidget(binding.Node, widget) {
		t.Errorf("ActiveBindings[x] = %+v", binding)
	}

	// check_action returning False disables and hides the binding.
	disabled := false
	widget.states["do_x"] = &disabled
	active = screen.ActiveBindings()
	if _, ok := active["x"]; ok {
		t.Error("disabled binding x should be omitted from ActiveBindings")
	}

	// check_action returning None leaves the binding visible but not enabled.
	widget.states["do_x"] = nil
	active = screen.ActiveBindings()
	if binding, ok := active["x"]; !ok {
		t.Error("binding with action_state None should remain in ActiveBindings")
	} else if binding.Enabled {
		t.Error("binding with action_state None should not be Enabled")
	}

	// check_action returning True enables it.
	enabled := true
	widget.states["do_x"] = &enabled
	active = screen.ActiveBindings()
	if binding, ok := active["x"]; !ok || !binding.Enabled {
		t.Errorf("binding with action_state True = %+v, ok=%v", binding, ok)
	}
}

func TestScreenModalBindingChain(t *testing.T) {
	modal := NewModalScreen()
	widget := newScreenTestBindingWidget("w", txbinding.NewBinding("x", "do_x"))
	screenTestAddChildren(t, modal, widget)
	modal.SetFocus(widget)

	chain := modal.BindingChain()
	if len(chain) != 2 {
		t.Fatalf("ModalScreen BindingChain length = %d, want 2", len(chain))
	}
	modalChain := modal.ModalBindingChain()
	if len(modalChain) != 2 {
		t.Fatalf("ModalBindingChain length = %d, want 2 (focused widget + modal screen)", len(modalChain))
	}
	if !screenSameWidget(modalChain[0].Node, widget) {
		t.Errorf("ModalBindingChain[0].Node = %v, want focused widget", modalChain[0].Node)
	}
	if !screenSameWidget(modalChain[1].Node, modal) {
		t.Errorf("ModalBindingChain[1].Node = %v, want modal screen", modalChain[1].Node)
	}
	active := modal.ActiveBindings()
	if _, ok := active["x"]; !ok {
		t.Error("focused widget binding should be active in the modal binding chain")
	}
	if _, ok := active["tab"]; !ok {
		t.Error("modal screen bindings should be active")
	}
}

// ---------------------------------------------------------------------------
// Queries and geometry lookups
// ---------------------------------------------------------------------------

func TestScreenQueryAndGeometryLookups(t *testing.T) {
	screen := newScreenTestScreen()
	a := screenTestFocusWidget("a", true)
	_ = a.AddClass("klass")
	typed := newScreenTestTypedWidget("typed")
	container := NewWidget(WithID("container"))
	inner := screenTestFocusWidget("inner", true)
	screenTestAddChildren(t, container, inner)
	screenTestAddChildren(t, screen, a, typed, container)

	got, err := screen.QueryOne("#a")
	if err != nil || !screenSameWidget(got, a) {
		t.Errorf("QueryOne(#a) = %v, %v", got, err)
	}
	got, err = screen.QueryOne(".klass")
	if err != nil || !screenSameWidget(got, a) {
		t.Errorf("QueryOne(.klass) = %v, %v", got, err)
	}
	got, err = screen.QueryOne("#inner")
	if err != nil || !screenSameWidget(got, inner) {
		t.Errorf("QueryOne(#inner) = %v, %v", got, err)
	}
	got, err = screen.QueryOne(reflect.TypeOf(ScreenTestTypedWidget{}))
	if err != nil || !screenSameWidget(got, typed) {
		t.Errorf("QueryOne(type) = %v, %v", got, err)
	}
	if _, err := screen.QueryOne("#missing"); err == nil {
		t.Error("QueryOne(#missing) expected error")
	}
	if child, err := screen.GetChildByID("a"); err != nil || !screenSameWidget(child, a) {
		t.Errorf("GetChildByID(a) = %v, %v", child, err)
	}

	// Empty compositor lookups.
	if _, _, err := screen.GetWidgetAt(0, 0); err == nil {
		t.Error("GetWidgetAt with empty compositor should return an error")
	}
	if widgets := screen.GetWidgetsAt(0, 0); len(widgets) != 0 {
		t.Errorf("GetWidgetsAt = %v, want empty", widgets)
	}
	if _, err := screen.GetHoverWidgetsAt(0, 0); err == nil {
		t.Error("GetHoverWidgetsAt with empty compositor should return an error")
	}
	if widget := screen.GetFocusableWidgetAt(0, 0); widget != nil {
		t.Errorf("GetFocusableWidgetAt = %v, want nil", widget)
	}
	if widget, offset := screen.GetWidgetAndOffsetAt(0, 0); widget != nil || offset != nil {
		t.Errorf("GetWidgetAndOffsetAt = %v, %v, want nil, nil", widget, offset)
	}
	if _, err := screen.FindWidget(a); err == nil {
		t.Error("FindWidget with empty compositor should return an error")
	}
	if got := screen.GetOffset(a); got != (txgeom.Offset{}) {
		t.Errorf("GetOffset = %v, want zero", got)
	}
	if got := screen.GetStyleAt(0, 0); !reflect.DeepEqual(got, richstyle.NullStyle()) {
		t.Errorf("GetStyleAt = %v, want null style", got)
	}
	if screen.CanViewEntire(a) {
		t.Error("CanViewEntire should be false when not in compositor")
	}
	if screen.CanViewPartial(a) {
		t.Error("CanViewPartial should be false when not in compositor")
	}
}

// ---------------------------------------------------------------------------
// Selection
// ---------------------------------------------------------------------------

func TestScreenSelection(t *testing.T) {
	screen := newScreenTestScreen()
	first := newScreenTestSelectionWidget("first", "hello", "\n\n")
	second := newScreenTestSelectionWidget("second", "world", "")
	child := newScreenTestSelectionWidget("child", "!", "\n")
	screenTestAddChildren(t, first, child)
	screenTestAddChildren(t, screen, first, second)

	if got := screen.GetSelectedText(); got != nil {
		t.Errorf("GetSelectedText with no selection = %v, want nil", *got)
	}
	if err := screen.ActionCopyText(); err == nil {
		t.Error("ActionCopyText with no selection expected SkipAction")
	} else {
		var skip *txbinding.SkipAction
		if !errors.As(err, &skip) {
			t.Errorf("ActionCopyText error = %T, want *SkipAction", err)
		}
	}

	// SelectAllInWidget selects the widget and its descendants.
	screen.SelectAllInWidget(first)
	if len(screen.Selections) != 2 {
		t.Fatalf("Selections length = %d, want 2", len(screen.Selections))
	}
	if _, ok := screen.Selections[first]; !ok {
		t.Error("first widget not selected")
	}
	if _, ok := screen.Selections[child]; !ok {
		t.Error("child widget not selected")
	}
	if len(first.updates) == 0 || first.updates[len(first.updates)-1] == nil {
		t.Error("SelectionUpdated was not called with a selection")
	}

	got := screen.GetSelectedText()
	if got == nil {
		t.Fatal("GetSelectedText returned nil with selection")
	}
	// "hello" + "\n\n" + "!" + "\n"; trailing newlines are stripped.
	if *got != "hello\n\n!" {
		t.Errorf("GetSelectedText = %q, want %q", *got, "hello\n\n!")
	}

	if err := screen.ActionCopyText(); err != nil {
		t.Errorf("ActionCopyText with selection error = %v", err)
	}

	// Unattached widgets are skipped.
	first.attached = false
	got = screen.GetSelectedText()
	if got == nil || *got != "!" {
		t.Errorf("GetSelectedText with detached widget = %v, want !", got)
	}
	first.attached = true

	// SetSelections replaces the selection and notifies removed widgets.
	screen.SetSelections(map[any]txselection.Selection{second: txselection.SelectAll})
	if len(screen.Selections) != 1 {
		t.Errorf("Selections after SetSelections = %v", screen.Selections)
	}
	if first.updates[len(first.updates)-1] != nil {
		t.Error("removed widget should have SelectionUpdated(nil)")
	}
	if got := screen.GetSelectedText(); got == nil || *got != "world" {
		t.Errorf("GetSelectedText(second) = %v, want world", got)
	}

	// ClearSelection resets everything.
	screen.ClearSelection()
	if len(screen.Selections) != 0 {
		t.Errorf("Selections after ClearSelection = %v", screen.Selections)
	}
	if screen.SelectState != nil || screen.Selecting {
		t.Errorf("ClearSelection left SelectState=%v Selecting=%v", screen.SelectState, screen.Selecting)
	}
}

func TestScreenDismissResultCallbacks(t *testing.T) {
	screen := newScreenTestScreen()
	pump1 := screenTestNewPump()
	pump2 := screenTestNewPump()

	var got1, got2 any
	future := make(chan any, 1)
	screen.PushResultCallback(pump1, func(result any) { got1 = result }, future)
	screen.PushResultCallback(pump2, func(result any) { got2 = result }, nil)

	// Pop removes the latest callback (pump2).
	screen.PopResultCallback()

	await := screen.Dismiss("result-value")
	if await == nil {
		t.Fatal("Dismiss returned nil AwaitComplete")
	}
	if err := await.Await(); err != nil {
		t.Errorf("Dismiss().Await() error = %v", err)
	}
	// ResultCallback schedules the callback on the requester's next callbacks.
	pump1.flushNextCallbacks()
	pump2.flushNextCallbacks()
	if got1 != "result-value" {
		t.Errorf("first result callback = %v, want result-value", got1)
	}
	if got2 != nil {
		t.Errorf("popped callback should not be invoked, got %v", got2)
	}
	select {
	case value := <-future:
		if value != "result-value" {
			t.Errorf("future result = %v, want result-value", value)
		}
	default:
		t.Error("future was not resolved synchronously")
	}

	// Awaiting dismiss from the screen's own message handler raises ScreenError.
	await2 := screen.Dismiss("again")
	pop := pushActiveMessagePump(&screen.MessagePump)
	err := await2.Await()
	pop()
	if err == nil {
		t.Fatal("awaiting dismiss from screen message handler expected error")
	}
	var screenErr *ScreenError
	if !errors.As(err, &screenErr) {
		t.Errorf("error type = %T, want *ScreenError", err)
	}
	if !strings.Contains(err.Error(), "dismiss") {
		t.Errorf("ScreenError message = %q", err.Error())
	}
}

func TestScreenActionDismiss(t *testing.T) {
	screen := newScreenTestScreen()
	pump := screenTestNewPump()
	called := false
	screen.PushResultCallback(pump, func(result any) {
		called = result == "ok"
	}, nil)
	if err := screen.ActionDismiss("ok"); err != nil {
		t.Errorf("ActionDismiss error = %v", err)
	}
	pump.flushNextCallbacks()
	if !called {
		t.Error("ActionDismiss result callback was not invoked")
	}
}

// ---------------------------------------------------------------------------
// Compose / lifecycle / timers / callbacks
// ---------------------------------------------------------------------------

func TestScreenComposeAndExtendCompose(t *testing.T) {
	screen := newScreenTestScreen()
	if got := screen.Compose(); got != nil {
		t.Errorf("base Compose() = %v, want nil", got)
	}
	oldTooltip := screenTooltipFactory
	oldToast := screenToastRackFactory
	defer func() {
		screenTooltipFactory = oldTooltip
		screenToastRackFactory = oldToast
	}()
	screenTooltipFactory = func() any { return nil }
	screenToastRackFactory = func() any { return nil }

	original := []any{"widget"}
	got := screen.ExtendCompose(append([]any(nil), original...))
	if !reflect.DeepEqual(got, original) {
		t.Errorf("ExtendCompose with nil factories = %v, want %v", got, original)
	}

	screenTooltipFactory = func() any { return "tooltip" }
	screenToastRackFactory = func() any { return "toastrack" }

	got = screen.ExtendCompose(append([]any(nil), original...))
	want := []any{"toastrack", "tooltip", "widget"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ExtendCompose = %v, want %v", got, want)
	}
}

func TestScreenLifecycleHandlers(t *testing.T) {
	screen := newScreenTestScreen()

	screen.OnMount(NewMount())

	screen.OnScreenSuspend()
	if screen.StackUpdates != 1 {
		t.Errorf("StackUpdates after suspend = %d, want 1", screen.StackUpdates)
	}
	screen.OnScreenResume(NewScreenResume())
	if screen.StackUpdates != 2 {
		t.Errorf("StackUpdates after resume = %d, want 2", screen.StackUpdates)
	}
	screen.OnScreenResume(NewScreenResume(false))
	if screen.StackUpdates != 3 {
		t.Errorf("StackUpdates after second resume = %d, want 3", screen.StackUpdates)
	}

	// OnIdle prevents default and invokes queued callbacks when not current.
	idle := NewIdle()
	screen.OnIdle(idle)
	if !idle.PreventedDefault() {
		t.Error("OnIdle should prevent default")
	}
	order := []string{}
	screen.InvokeLater(func() error { order = append(order, "first"); return nil }, nil)
	screen.InvokeLater(func() error { order = append(order, "second"); return nil }, nil)
	screen.OnIdle(NewIdle())
	if !reflect.DeepEqual(order, []string{"first", "second"}) {
		t.Errorf("OnIdle callbacks order = %v", order)
	}
	screen.OnIdle(NewIdle())
	if !reflect.DeepEqual(order, []string{"first", "second"}) {
		t.Errorf("callbacks should be cleared after invocation: %v", order)
	}

	// OnUpdateScroll stops and prevents default.
	updateScroll := NewUpdateScroll()
	screen.OnUpdateScroll(updateScroll)
	if !updateScroll.Stopped() || !updateScroll.PreventedDefault() {
		t.Error("OnUpdateScroll should stop and prevent default")
	}
	if !screen.scrollRequired {
		t.Error("OnUpdateScroll should set scrollRequired")
	}

	// OnUpdate stops and prevents default; empty compositor leaves dirty set empty.
	update := NewUpdate(screen)
	screen.OnUpdate(update)
	if !update.Stopped() || !update.PreventedDefault() {
		t.Error("OnUpdate should stop and prevent default")
	}
}

func TestScreenOnTimerUpdateRunsCallbacks(t *testing.T) {
	screen := newScreenTestScreen()
	ran := false
	screen.InvokeLater(func() error { ran = true; return nil }, nil)
	screen.OnTimerUpdate()
	if ran {
		t.Error("OnTimerUpdate should schedule callback via CallNext, not run inline")
	}
	screen.flushNextCallbacks()
	if !ran {
		t.Error("callback did not run after flushing next callbacks")
	}
}

func TestScreenOnLayoutMessage(t *testing.T) {
	screen := newScreenTestScreen()
	child := screenTestFocusWidget("child", true)
	screenTestAddChildren(t, screen, child)

	message := NewLayoutMessage(child)
	screen.OnLayoutMessage(message)
	if !message.Stopped() || !message.PreventedDefault() {
		t.Error("OnLayoutMessage should stop and prevent default")
	}
	entries, ok := screen.LayoutWidgets[screen]
	if !ok {
		t.Fatalf("LayoutWidgets missing screen entry: %v", screen.LayoutWidgets)
	}
	if _, ok := entries[child]; !ok {
		t.Errorf("LayoutWidgets[screen] missing child: %v", entries)
	}
	if !screen.layoutRequired {
		t.Error("OnLayoutMessage should set layoutRequired")
	}

	// Upstream quirk: the outer-map check remains false, so a second message
	// sets layoutRequired again after it is cleared.
	screen.layoutRequired = false
	screen.OnLayoutMessage(NewLayoutMessage(child))
	if !screen.layoutRequired {
		t.Error("upstream quirk: second OnLayoutMessage should set layoutRequired")
	}
}

func TestScreenInvokeLaterCallbacks(t *testing.T) {
	screen := newScreenTestScreen()
	sender := screenTestNewPump()

	var order []string
	var active *MessagePump
	screen.InvokeLater(func() error {
		active = currentActiveMessagePump()
		order = append(order, "a")
		return nil
	}, sender)
	screen.InvokeLater(func() error {
		order = append(order, "b")
		return nil
	}, nil)
	screen.invokeAndClearCallbacks()
	if !reflect.DeepEqual(order, []string{"a", "b"}) {
		t.Errorf("callback order = %v", order)
	}
	if active != sender {
		t.Errorf("active pump during callback = %p, want sender %p", active, sender)
	}
}

func TestScreenInvokeLaterCallbackError(t *testing.T) {
	screen := newScreenTestScreen()
	wantErr := errors.New("callback failed")
	screen.InvokeLater(func() error { return wantErr }, nil)
	screen.invokeAndClearCallbacks()
	errs := screen.Errors()
	if len(errs) == 0 {
		t.Fatal("callback error was not recorded")
	}
	if !errors.Is(errs[len(errs)-1], wantErr) {
		t.Errorf("recorded error = %v, want %v", errs[len(errs)-1], wantErr)
	}
}

// ---------------------------------------------------------------------------
// Tools / mouse / pointer
// ---------------------------------------------------------------------------

func TestScreenTooltipNoWidgetIsNoop(t *testing.T) {
	screen := newScreenTestScreen()
	widget := screenTestFocusWidget("w", true)
	screenTestAddChildren(t, screen, widget)
	// None of these should panic when there is no Tooltip child.
	screen.UpdateTooltip(widget)
	screen.ClearTooltip()
	screen.MaybeClearTooltip(nil)
	screen.tooltipWidgetRef = widget
	screen.MaybeClearTooltip(nil)
	screen.handleTooltipTimer(widget)
	screen.tooltipWidgetRef = nil
	if tooltip := screen.tooltipWidget(); tooltip != nil {
		t.Errorf("tooltipWidget() = %v, want nil", tooltip)
	}
}

func TestScreenForwardEvent(t *testing.T) {
	screen := newScreenTestScreen()
	child := screenTestFocusWidget("child", true)
	screenTestAddChildren(t, screen, child)

	// Default branch (Key) posts to the screen.
	before := screen.MessageQueueSize()
	key := NewKey("a", nil)
	screen.ForwardEvent(key)
	if !key.IsForwarded() {
		t.Error("ForwardEvent should mark the event forwarded")
	}
	if got := screen.MessageQueueSize(); got != before+1 {
		t.Errorf("queue size after ForwardEvent(key) = %d, want %d", got, before+1)
	}

	// Already-forwarded events are ignored.
	screen.ForwardEvent(key)
	if got := screen.MessageQueueSize(); got != before+1 {
		t.Errorf("already-forwarded event should be ignored; queue size = %d", got)
	}

	// Enter and Leave go to the screen queue.
	enter := NewEnter(child)
	screen.ForwardEvent(enter)
	if !enter.IsForwarded() {
		t.Error("Enter should be forwarded")
	}
	if got := screen.MessageQueueSize(); got != before+2 {
		t.Errorf("queue size after Enter = %d, want %d", got, before+2)
	}
	leave := NewLeave(child)
	screen.ForwardEvent(leave)
	if !leave.IsForwarded() {
		t.Error("Leave should be forwarded")
	}
	if got := screen.MessageQueueSize(); got != before+3 {
		t.Errorf("queue size after Leave = %d, want %d", got, before+3)
	}

	// MouseDown records the mouse down offset and clears selection state when
	// no widget is under the pointer.
	sx, sy := float64(3), float64(4)
	mouseDown := NewMouseDown(child, 3, 4, 0, 0, 1, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(mouseDown)
	if screen.MouseDownOffset == nil || *screen.MouseDownOffset != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("MouseDownOffset = %v, want {3,4}", screen.MouseDownOffset)
	}
	if screen.SelectState != nil {
		t.Errorf("SelectState = %v, want nil without widget under pointer", screen.SelectState)
	}

	// MouseUp at the same offset clears MouseDownOffset and clears selection.
	queueBeforeUp := screen.MessageQueueSize()
	mouseUp := NewMouseUp(child, 3, 4, 0, 0, 1, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(mouseUp)
	if screen.MouseDownOffset != nil {
		t.Errorf("MouseDownOffset after MouseUp = %v, want nil", screen.MouseDownOffset)
	}
	if screen.Selecting {
		t.Error("Selecting should be false after MouseUp")
	}
	if got := screen.MessageQueueSize(); got <= queueBeforeUp {
		t.Errorf("MouseUp should post TextSelected; queue size %d -> %d", queueBeforeUp, got)
	}

	// MouseMove is forwarded even without a widget under the pointer.
	mouseMove := NewMouseMove(child, 2, 2, 1, 0, 0, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(mouseMove)
	if !mouseMove.IsForwarded() {
		t.Error("MouseMove should be marked forwarded")
	}

	// Click is forwarded.
	click := NewClick(child, 3, 4, 0, 0, 1, false, false, false, &sx, &sy, nil, 1)
	screen.ForwardEvent(click)
	if !click.IsForwarded() {
		t.Error("Click should be marked forwarded")
	}
}

func TestScreenKeyEscapeAndPointerShape(t *testing.T) {
	screen := newScreenTestScreen()
	widget := newScreenTestSelectionWidget("w", "text", "")
	screenTestAddChildren(t, screen, widget)
	screen.SelectAllInWidget(widget)
	if len(screen.Selections) == 0 {
		t.Fatal("setup: expected selections")
	}

	screen.UpdatePointerShape()
	if screen.PointerShape != txcsstypes.PointerShapeDefault {
		t.Errorf("PointerShape = %q, want default", screen.PointerShape)
	}
	screen.Selecting = true
	screen.UpdatePointerShape()
	if screen.PointerShape != txcsstypes.PointerShapeText {
		t.Errorf("PointerShape while selecting = %q, want text", screen.PointerShape)
	}

	screen.KeyEscape()
	if len(screen.Selections) != 0 {
		t.Errorf("KeyEscape should clear selections: %v", screen.Selections)
	}
	screen.UpdatePointerShape()
	if screen.PointerShape != txcsstypes.PointerShapeDefault {
		t.Errorf("PointerShape after key escape = %q, want default", screen.PointerShape)
	}
}

// ---------------------------------------------------------------------------
// Misc properties
// ---------------------------------------------------------------------------

func TestScreenMiscProperties(t *testing.T) {
	screen := newScreenTestScreen()

	if screen.AllowSelect() != true {
		t.Error("AllowSelect() default = false, want true")
	}
	if got := screen.Layers(); !reflect.DeepEqual(got, []string{"default", "_loading", "_toastrack", "_tooltips"}) {
		t.Errorf("Layers() = %v", got)
	}
	if widget := screen.GetLoadingWidget(); widget != nil {
		t.Errorf("GetLoadingWidget() = %v, want nil", widget)
	}
	if got := screen.Size(); got != (txgeom.Size{}) {
		t.Errorf("Size() without app = %v, want zero", got)
	}
	if height := screen.GetInlineHeight(txgeom.Size{Width: 80, Height: 24}); height != 0 {
		t.Errorf("GetInlineHeight without app = %d, want 0", height)
	}
	if screen.Render() == nil {
		t.Error("Render() returned nil")
	}
	if got := screen.LayoutWidgetsFor(nil); len(got) != 0 {
		t.Errorf("LayoutWidgetsFor(nil) = %v", got)
	}

	// Title validation / setters.
	if got := screen.ValidateTitle(nil); got != nil {
		t.Errorf("ValidateTitle(nil) = %v", got)
	}
	if got := screen.ValidateTitle("hello"); got != "hello" {
		t.Errorf("ValidateTitle(hello) = %v", got)
	}
	if got := screen.ValidateTitle(123); got != "123" {
		t.Errorf("ValidateTitle(123) = %v", got)
	}
	if got := screen.ValidateSubTitle(45); got != "45" {
		t.Errorf("ValidateSubTitle(45) = %v", got)
	}
	screen.SetTitle("New Title")
	screen.SetSubTitle("New SubTitle")
	if screen.Title != "New Title" || screen.SubTitle != "New SubTitle" {
		t.Errorf("SetTitle/SetSubTitle = %v/%v", screen.Title, screen.SubTitle)
	}

	if got := screen.GetSelectedText(); got != nil {
		t.Errorf("GetSelectedText with empty selections = %v, want nil", got)
	}
}

func TestScreenPopUntilActiveWithoutAppIsNoop(t *testing.T) {
	screen := newScreenTestScreen()
	if err := screen.PopUntilActive(); err != nil {
		t.Errorf("PopUntilActive without app error = %v", err)
	}
}

func TestScreenPointerShapeConstants(t *testing.T) {
	// Sanity check the pointer shape constants used by Screen.
	if txcsstypes.PointerShapeDefault == txcsstypes.PointerShapeText || txcsstypes.PointerShapeText == txcsstypes.PointerShapeWait {
		t.Error("pointer shape constants should be distinct")
	}
}

// ---------------------------------------------------------------------------
// Additional helper test types
// ---------------------------------------------------------------------------

type screenTestFutureResult struct {
	value any
	calls int
}

func (f *screenTestFutureResult) SetResult(value any) {
	f.value = value
	f.calls++
}

type screenTestFutureError struct {
	value any
	calls int
}

func (f *screenTestFutureError) SetResult(value any) error {
	f.value = value
	f.calls++
	return errors.New("future error ignored")
}

type screenTestRegistryScreen struct {
	Screen
}

type screenTestRegistryTypeScreen struct {
	Screen
}

type screenTestRegistryMergeScreen struct {
	Screen
}

type screenTestNilConfigScreen struct {
	Screen
}

func (s *screenTestNilConfigScreen) DOMTitle() *string                { return nil }
func (s *screenTestNilConfigScreen) DOMAutoFocus() *string            { return nil }
func (s *screenTestNilConfigScreen) DOMAllowInMaximizedView() *string { return nil }
func (s *screenTestNilConfigScreen) DOMModal() *bool                  { return nil }
func (s *screenTestNilConfigScreen) DOMEscapeToMinimize() *bool       { return nil }

type screenTestBoolMethodScreen struct {
	Screen
}

func (s *screenTestBoolMethodScreen) DOMModal() bool { return true }

// Selection helper widget types.
type screenTestSelTwo struct {
	Widget
	text   string
	ending string
}

func (w *screenTestSelTwo) GetSelection(txselection.Selection) (string, string) {
	return w.text, w.ending
}

type screenTestSelThree struct {
	Widget
	text   string
	ending string
	ok     bool
}

func (w *screenTestSelThree) GetSelection(txselection.Selection) (string, string, bool) {
	return w.text, w.ending, w.ok
}

type screenTestSelValueUpdated struct {
	Widget
	updates []txselection.Selection
}

func (w *screenTestSelValueUpdated) SelectionUpdated(selection txselection.Selection) {
	w.updates = append(w.updates, selection)
}

// Refresh/scroll override screens.
type screenTestOverrideScreen struct {
	Screen
	refreshCalls     int
	recomposeCalls   int
	centerWidgets    []any
	centerOptions    [][]any
	scrollWidgets    []any
	scrollWidgetOpts [][]any
}

func (s *screenTestOverrideScreen) Refresh(options ...DOMRefreshOption) *Widget {
	s.refreshCalls++
	return &s.Widget
}

func (s *screenTestOverrideScreen) Recompose() error {
	s.recomposeCalls++
	return nil
}

func (s *screenTestOverrideScreen) ScrollToCenter(widget any, options ...any) {
	s.centerWidgets = append(s.centerWidgets, widget)
	s.centerOptions = append(s.centerOptions, options)
}

func (s *screenTestOverrideScreen) ScrollToWidget(widget any, options ...any) bool {
	s.scrollWidgets = append(s.scrollWidgets, widget)
	s.scrollWidgetOpts = append(s.scrollWidgetOpts, options)
	return true
}

type screenTestLegacyScrollScreen struct {
	Screen
	centerWidget any
	widget       any
	animate      bool
}

func (s *screenTestLegacyScrollScreen) ScrollToCenter(widget any) {
	s.centerWidget = widget
}

func (s *screenTestLegacyScrollScreen) ScrollToWidget(widget any, animate bool) {
	s.widget = widget
	s.animate = animate
}

type screenTestSingleScrollScreen struct {
	Screen
	widget any
}

func (s *screenTestSingleScrollScreen) ScrollToWidget(widget any) {
	s.widget = widget
}

// Binding/consume-key helper types.
type screenTestBindingsScreen struct {
	Screen
}

func (s *screenTestBindingsScreen) DOMBindings() []txbinding.BindingType {
	bindings := s.Screen.DOMBindings()
	return append(bindings, txbinding.NewBinding("a", "screen.do_a"))
}

type screenTestConsumeWidget struct {
	Widget
}

func (w *screenTestConsumeWidget) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{txbinding.NewBinding("a", "widget.do_a"), txbinding.NewBinding("b", "widget.do_b")}
}

func (w *screenTestConsumeWidget) CheckConsumeKey(key string, character *string) bool {
	return key == "a"
}

// Tooltip helper types.
type screenTestTooltipWidget struct {
	Widget
	Content any
	updates []any
}

func (t *screenTestTooltipWidget) Update(content any) {
	t.Content = content
	t.updates = append(t.updates, content)
}

// Auto-scroll helper type.
type screenTestScrollWidget struct {
	Widget
	contentRegion txgeom.Region
	maxScrollY    float64
}

func (w *screenTestScrollWidget) AllowVerticalScroll() bool    { return true }
func (w *screenTestScrollWidget) ContentRegion() txgeom.Region { return w.contentRegion }
func (w *screenTestScrollWidget) MaxScrollY() float64          { return w.maxScrollY }

// Forward event helper.
type screenTestForwardWidget struct {
	Widget
	forwarded []any
}

func (w *screenTestForwardWidget) ForwardEvent(event any) {
	w.forwarded = append(w.forwarded, event)
}

// Generic node helpers.
type screenTestDisplaySetter struct {
	display bool
}

func (n *screenTestDisplaySetter) Display() bool         { return n.display }
func (n *screenTestDisplaySetter) SetDisplay(value bool) { n.display = value }

type screenTestOffsetSetter struct {
	offset *txgeom.Offset
}

func (n *screenTestOffsetSetter) SetAbsoluteOffset(offset *txgeom.Offset) { n.offset = offset }

type screenTestHoverNode struct {
	style richstyle.Style
	has   bool
}

func (n *screenTestHoverNode) SetHoverStyle(style richstyle.Style) { n.style = style; n.has = true }
func (n *screenTestHoverNode) HasHoverStyle() bool                 { return n.has }

type screenTestHoverStyleNode struct {
	style Style
	has   bool
}

func (n *screenTestHoverStyleNode) SetHoverStyle(style Style) { n.style = style; n.has = true }
func (n *screenTestHoverStyleNode) HasHoverStyle() bool       { return n.has }

type screenTestClassNode struct {
	classes map[string]bool
}

func (n *screenTestClassNode) HasClass(class string) bool { return n.classes[class] }

type screenTestModalNode struct {
	modal bool
}

func (n *screenTestModalNode) IsModal() bool { return n.modal }

type screenTestQueryNode struct {
	query *DOMQuery
	err   error
}

func (n screenTestQueryNode) Query(selector string) (*DOMQuery, error) { return n.query, n.err }

type screenTestVisibleSiblingsNode struct {
	siblings []any
}

func (n *screenTestVisibleSiblingsNode) VisibleSiblings() []any { return n.siblings }

type screenTestFocusWithinNode struct {
	within bool
}

func (n *screenTestFocusWithinNode) HasFocusWithinStyle() bool { return n.within }

type screenTestSortKeyPair struct {
	Widget
	key [2]int
}

func (w *screenTestSortKeyPair) FocusSortKey() [2]int { return w.key }

type screenTestSortKeyOffset struct {
	Widget
	key txgeom.Offset
}

func (w *screenTestSortKeyOffset) FocusSortKey() txgeom.Offset { return w.key }

// screenTestHostApp is a fake AppHost exposing every attribute used by the
// reflective screenApp* helpers.
type screenTestHostApp struct {
	screen     any
	exceptions []error

	bindings     *txbinding.BindingsMap
	keymap       txbinding.Keymap
	actionStates map[string]*bool
	clashes      []txbinding.Binding
	clashNodes   []any

	mouseOver     any
	hoverOver     any
	mouseCaptured any
	mousePosition txgeom.Offset
	pointerShape  txcsstypes.PointerShape
	copied        []string
	messages      []any
	notifications int

	inlineHeight           int
	size                   txgeom.Size
	previousInlineHeight   *int
	appFocus               bool
	allowSelect            bool
	disableNotifications   bool
	disableTooltips        bool
	enableSelectAutoScroll bool
	selectAutoScrollSpeed  float64
	selectAutoScrollLines  int
	tooltipDelay           float64
	allowInMaximizedView   string
	suspendedScreenClass   string
	autoFocus              string
	batchCount             int
	isInline               bool
	stylesheet             *Stylesheet
	horizontalBreakpoints  []ScreenBreakpoint
	backgroundScreens      []any
	domReady               bool

	displayScreen         any
	displayUpdate         any
	updateMouseOverScreen any
}

func (a *screenTestHostApp) IsRunning() bool           { return true }
func (a *screenTestHostApp) IsClosing() bool           { return false }
func (a *screenTestHostApp) IsClosed() bool            { return false }
func (a *screenTestHostApp) IsExit() bool              { return false }
func (a *screenTestHostApp) Features() map[string]bool { return map[string]bool{} }
func (a *screenTestHostApp) HandleException(err error) { a.exceptions = append(a.exceptions, err) }
func (a *screenTestHostApp) Screen() any               { return a.screen }

func (a *screenTestHostApp) Bindings() *txbinding.BindingsMap { return a.bindings }
func (a *screenTestHostApp) Keymap() txbinding.Keymap         { return a.keymap }
func (a *screenTestHostApp) CheckActionState(action string, namespace any) *bool {
	if state, ok := a.actionStates[action]; ok {
		return state
	}
	return nil
}
func (a *screenTestHostApp) HandleBindingsClash(clashed []txbinding.Binding, node any) {
	a.clashes = append(a.clashes, clashed...)
	a.clashNodes = append(a.clashNodes, node)
}

func (a *screenTestHostApp) MouseOver() any               { return a.mouseOver }
func (a *screenTestHostApp) MouseCaptured() any           { return a.mouseCaptured }
func (a *screenTestHostApp) MousePosition() txgeom.Offset { return a.mousePosition }
func (a *screenTestHostApp) SetMouseOver(widget any, hover any) {
	a.mouseOver = widget
	a.hoverOver = hover
}
func (a *screenTestHostApp) SetPointerShape(shape txcsstypes.PointerShape) { a.pointerShape = shape }
func (a *screenTestHostApp) CopyToClipboard(text string)                   { a.copied = append(a.copied, text) }
func (a *screenTestHostApp) PostMessage(message any) bool {
	a.messages = append(a.messages, message)
	return true
}
func (a *screenTestHostApp) RefreshNotifications() { a.notifications++ }

func (a *screenTestHostApp) GetInlineHeight() int         { return a.inlineHeight }
func (a *screenTestHostApp) Size() txgeom.Size            { return a.size }
func (a *screenTestHostApp) AppFocus() bool               { return a.appFocus }
func (a *screenTestHostApp) AllowSelect() bool            { return a.allowSelect }
func (a *screenTestHostApp) DisableNotifications() bool   { return a.disableNotifications }
func (a *screenTestHostApp) DisableTooltips() bool        { return a.disableTooltips }
func (a *screenTestHostApp) EnableSelectAutoScroll() bool { return a.enableSelectAutoScroll }
func (a *screenTestHostApp) SelectAutoScrollSpeed() float64 {
	return a.selectAutoScrollSpeed
}
func (a *screenTestHostApp) SelectAutoScrollLines() int { return a.selectAutoScrollLines }
func (a *screenTestHostApp) TooltipDelay() float64      { return a.tooltipDelay }
func (a *screenTestHostApp) AllowInMaximizedView() string {
	return a.allowInMaximizedView
}
func (a *screenTestHostApp) SuspendedScreenClass() string { return a.suspendedScreenClass }
func (a *screenTestHostApp) AutoFocus() string            { return a.autoFocus }
func (a *screenTestHostApp) BatchCount() int              { return a.batchCount }
func (a *screenTestHostApp) IsInline() bool               { return a.isInline }
func (a *screenTestHostApp) Stylesheet() *Stylesheet      { return a.stylesheet }
func (a *screenTestHostApp) HorizontalBreakpoints() []ScreenBreakpoint {
	return a.horizontalBreakpoints
}
func (a *screenTestHostApp) BackgroundScreens() []any   { return a.backgroundScreens }
func (a *screenTestHostApp) PreviousInlineHeight() *int { return a.previousInlineHeight }
func (a *screenTestHostApp) SetPreviousInlineHeight(height int) {
	copied := height
	a.previousInlineHeight = &copied
}
func (a *screenTestHostApp) DOMReady() bool { return a.domReady }
func (a *screenTestHostApp) SetDOMReady(value ...bool) {
	ready := true
	if len(value) > 0 {
		ready = value[0]
	}
	a.domReady = ready
}
func (a *screenTestHostApp) Display(screen any, update any) {
	a.displayScreen = screen
	a.displayUpdate = update
}
func (a *screenTestHostApp) UpdateMouseOver(screen any) { a.updateMouseOverScreen = screen }

// screenTestMinimalHost implements AppHost without CheckActionState/Keymap so
// the namespace check_action fallback is exercised.
type screenTestMinimalHost struct {
	screen   any
	bindings *txbinding.BindingsMap
}

func (a *screenTestMinimalHost) IsRunning() bool                  { return true }
func (a *screenTestMinimalHost) IsClosing() bool                  { return false }
func (a *screenTestMinimalHost) IsClosed() bool                   { return false }
func (a *screenTestMinimalHost) IsExit() bool                     { return false }
func (a *screenTestMinimalHost) Features() map[string]bool        { return nil }
func (a *screenTestMinimalHost) HandleException(error)            {}
func (a *screenTestMinimalHost) Screen() any                      { return a.screen }
func (a *screenTestMinimalHost) Bindings() *txbinding.BindingsMap { return a.bindings }

// ---------------------------------------------------------------------------
// Additional helper coverage
// ---------------------------------------------------------------------------

func TestScreenHoverWidgetsHelpers(t *testing.T) {
	first := screenTestFocusWidget("first", true)
	second := screenTestFocusWidget("second", true)

	empty := HoverWidgets{MouseOver: WidgetRegion{Widget: first}}
	if got, hover := empty.Widgets(); !screenSameWidget(got, first) || hover != nil {
		t.Errorf("Widgets() = %v, %v; want first, nil", got, hover)
	}
	if !screenSameWidget(empty.MouseOverWidget(), first) {
		t.Errorf("MouseOverWidget() = %v, want first", empty.MouseOverWidget())
	}
	if got := empty.HoverOverWidget(); got != nil {
		t.Errorf("HoverOverWidget() = %v, want nil", got)
	}

	full := HoverWidgets{
		MouseOver: WidgetRegion{Widget: first, Region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}},
		HoverOver: &WidgetRegion{Widget: second, Region: txgeom.Region{X: 5, Y: 6, Width: 7, Height: 8}},
	}
	mouse, hover := full.Widgets()
	if !screenSameWidget(mouse, first) || !screenSameWidget(hover, second) {
		t.Errorf("Widgets() = %v, %v; want first, second", mouse, hover)
	}
	if !screenSameWidget(full.MouseOverWidget(), first) || !screenSameWidget(full.HoverOverWidget(), second) {
		t.Errorf("MouseOverWidget/HoverOverWidget = %v/%v", full.MouseOverWidget(), full.HoverOverWidget())
	}
}

func TestScreenResolveFutureVariants(t *testing.T) {
	valueFuture := &screenTestFutureResult{}
	screenResolveFuture(valueFuture, "a")
	if valueFuture.value != "a" || valueFuture.calls != 1 {
		t.Errorf("SetResult(any) future = %v, calls %d", valueFuture.value, valueFuture.calls)
	}

	errorFuture := &screenTestFutureError{}
	screenResolveFuture(errorFuture, "b")
	if errorFuture.value != "b" || errorFuture.calls != 1 {
		t.Errorf("SetResult(any) error future = %v, calls %d", errorFuture.value, errorFuture.calls)
	}

	channel := make(chan any, 1)
	screenResolveFuture(channel, "c")
	select {
	case got := <-channel:
		if got != "c" {
			t.Errorf("channel future = %v, want c", got)
		}
	default:
		t.Error("channel future was not resolved")
	}

	full := make(chan any, 1)
	full <- "full"
	screenResolveFuture(full, "d")
	if got := <-full; got != "full" {
		t.Errorf("full channel should not be overwritten, got %v", got)
	}

	var fnValue any
	screenResolveFuture(func(value any) { fnValue = value }, "e")
	if fnValue != "e" {
		t.Errorf("func future = %v, want e", fnValue)
	}
	var fnErrValue any
	screenResolveFuture(func(value any) error {
		fnErrValue = value
		return errors.New("ignored")
	}, "f")
	if fnErrValue != "f" {
		t.Errorf("func error future = %v, want f", fnErrValue)
	}

	// Unknown and nil futures are ignored.
	screenResolveFuture(nil, "x")
	screenResolveFuture(42, "x")

	// ResultCallback resolves the future and schedules the callback on the
	// requester's pump.
	pump := screenTestNewPump()
	called := 0
	callback := &ResultCallback{
		Requester: pump,
		Callback:  func(any) { called++ },
		Future:    valueFuture,
	}
	callback.Call("g")
	if valueFuture.value != "g" || valueFuture.calls != 2 {
		t.Errorf("future after Call = %v, calls %d", valueFuture.value, valueFuture.calls)
	}
	if callback.Callback != nil {
		t.Error("Callback should be cleared after Call")
	}
	pump.flushNextCallbacks()
	if called != 1 {
		t.Errorf("callback calls = %d, want 1", called)
	}

	var nilCallback *ResultCallback
	nilCallback.Call("x")

	noRequester := &ResultCallback{
		Callback: func(any) { called++ },
		Future:   channel,
	}
	noRequester.Call("h")
	if got := <-channel; got != "h" {
		t.Errorf("no-requester future = %v, want h", got)
	}
	if called != 1 {
		t.Errorf("callback without requester should not run, calls = %d", called)
	}

	noCallback := &ResultCallback{Requester: pump, Future: valueFuture}
	noCallback.Call("i")
	if valueFuture.value != "i" {
		t.Errorf("no-callback future = %v, want i", valueFuture.value)
	}
}

func TestScreenRegisterClassConfig(t *testing.T) {
	RegisterScreenClass(nil, ScreenClassConfig{})
	RegisterScreenClass(struct{}{}, ScreenClassConfig{})

	title := "Registry Title"
	subTitle := "Registry Sub"
	autoFocus := "#second"
	css := "Screen { color: blue; }"
	allow := "Footer"
	escape := true
	defaultCSS := "Screen { background: red; }"
	inheritCSS := false
	modal := true
	config := ScreenClassConfig{
		Title:                 &title,
		SubTitle:              &subTitle,
		AutoFocus:             &autoFocus,
		CSS:                   &css,
		CSSPath:               []string{"x.css"},
		HorizontalBreakpoints: []ScreenBreakpoint{{Dimension: 50, ClassName: "small"}},
		VerticalBreakpoints:   []ScreenBreakpoint{{Dimension: 20, ClassName: "short"}},
		Commands:              []any{"cmd"},
		AllowInMaximizedView:  &allow,
		EscapeToMinimize:      &escape,
		DefaultCSS:            &defaultCSS,
		Bindings:              []txbinding.BindingType{txbinding.NewBinding("z", "do_z")},
		Modal:                 &modal,
		InheritCSS:            &inheritCSS,
	}
	RegisterScreenClass(reflect.TypeOf(screenTestRegistryTypeScreen{}), config)

	screen := &screenTestRegistryTypeScreen{}
	screen.Init(screen)
	if !screen.IsModal() {
		t.Error("registered Modal = false, want true")
	}
	if screen.Title != title || screen.SubTitle != subTitle {
		t.Errorf("Title/SubTitle = %v/%v", screen.Title, screen.SubTitle)
	}
	if screen.CSS != css {
		t.Errorf("CSS = %q, want %q", screen.CSS, css)
	}
	if !reflect.DeepEqual(screen.Commands, []any{"cmd"}) {
		t.Errorf("Commands = %v", screen.Commands)
	}
	if screen.EscapeToMinimize == nil || !*screen.EscapeToMinimize {
		t.Errorf("EscapeToMinimize = %v, want true", screen.EscapeToMinimize)
	}
	if screen.AllowInMaximizedView == nil || *screen.AllowInMaximizedView != allow {
		t.Errorf("AllowInMaximizedView = %v, want %q", screen.AllowInMaximizedView, allow)
	}
	if len(screen.CSSPaths) != 1 || !strings.HasSuffix(screen.CSSPaths[0], "x.css") {
		t.Errorf("CSSPaths = %v", screen.CSSPaths)
	}
	horizontal, declared := screen.horizontalBreakpoints()
	if !declared || len(horizontal) != 1 || horizontal[0] != (ScreenBreakpoint{Dimension: 50, ClassName: "small"}) {
		t.Errorf("horizontalBreakpoints() = %v, %v", horizontal, declared)
	}
	vertical, declared := screen.verticalBreakpoints()
	if !declared || len(vertical) != 1 || vertical[0] != (ScreenBreakpoint{Dimension: 20, ClassName: "short"}) {
		t.Errorf("verticalBreakpoints() = %v, %v", vertical, declared)
	}
	if value, ok := screen.classAutoFocus(); !ok || value == nil || *value != autoFocus {
		t.Errorf("DOMAutoFocus registry value = %v, %v", value, ok)
	}
	if value, ok := screen.classCSS(); !ok || value != css {
		t.Errorf("DOMCSS registry value = %q, %v", value, ok)
	}
	if value := screen.classModal(); !value {
		t.Errorf("DOMModal registry value = %v, want true", value)
	}
	if value, ok := screen.classCSSPath(); !ok || value == nil {
		t.Errorf("DOMCSSPath registry value = %v, %v", value, ok)
	}
	if value, ok := screen.classCommands(); !ok || !reflect.DeepEqual(value, []any{"cmd"}) {
		t.Errorf("DOMCommands registry value = %v, %v", value, ok)
	}

	// DefaultCSS/Bindings/InheritCSS are mirrored to the DOM node registry.
	foundDefault := false
	for _, rule := range screen.GetDefaultCSS() {
		if rule.CSS == defaultCSS {
			foundDefault = true
		}
	}
	if !foundDefault {
		t.Errorf("GetDefaultCSS() does not include registered DefaultCSS: %+v", screen.GetDefaultCSS())
	}
	if screen.InheritCSS() {
		t.Error("InheritCSS() = true, want false")
	}
	if keys := screen.Bindings().Keys(); !containsString(keys, "z") || !containsString(keys, "tab") {
		t.Errorf("Bindings keys = %v, want z and tab", keys)
	}

	// Pointer prototype registration.
	RegisterScreenClass(&screenTestRegistryScreen{}, ScreenClassConfig{Title: &title})
	pointerScreen := &screenTestRegistryScreen{}
	pointerScreen.Init(pointerScreen)
	if pointerScreen.Title != title {
		t.Errorf("pointer-registered Title = %v, want %q", pointerScreen.Title, title)
	}

	// Mirroring preserves existing DOM node configuration.
	oldCSS := "Screen { color: green; }"
	newCSS := "Screen { color: purple; }"
	RegisterDOMNodeClass(reflect.TypeOf(screenTestRegistryMergeScreen{}), DOMNodeClassConfig{
		DefaultCSS:       &oldCSS,
		ComponentClasses: []string{"merge--thing"},
	})
	RegisterScreenClass((*screenTestRegistryMergeScreen)(nil), ScreenClassConfig{
		DefaultCSS: &newCSS,
		InheritCSS: &inheritCSS,
		Bindings:   []txbinding.BindingType{txbinding.NewBinding("m", "do_m")},
	})
	merge := &screenTestRegistryMergeScreen{}
	merge.Init(merge)
	foundNew, foundOld := false, false
	for _, rule := range merge.GetDefaultCSS() {
		if rule.CSS == newCSS {
			foundNew = true
		}
		if rule.CSS == oldCSS {
			foundOld = true
		}
	}
	if !foundNew || foundOld {
		t.Errorf("merged GetDefaultCSS(): new=%v old=%v rules=%+v", foundNew, foundOld, merge.GetDefaultCSS())
	}
	if _, ok := merge.ComponentClasses()["merge--thing"]; !ok {
		t.Errorf("ComponentClasses() = %v, want merge--thing preserved", merge.ComponentClasses())
	}
	if merge.InheritCSS() {
		t.Error("merged InheritCSS() = true, want false")
	}
	if _, ok := merge.Bindings().KeyToBindings["m"]; !ok {
		t.Errorf("merged Bindings keys = %v, want m", merge.Bindings().Keys())
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestScreenClassMethodAndString(t *testing.T) {
	configured := newScreenTestConfiguredScreen()
	if title := configured.classTitle(); title != "Configured" {
		t.Errorf("classTitle() = %#v, want Configured", title)
	}
	if subTitle := configured.classSubTitle(); subTitle != "Sub" {
		t.Errorf("classSubTitle() = %#v, want Sub", subTitle)
	}
	if css, ok := configured.classCSS(); !ok || css != "Screen { color: red; }" {
		t.Errorf("classCSS() = %q, %v", css, ok)
	}
	if commands, ok := configured.classCommands(); !ok || !reflect.DeepEqual(commands, []any{"command"}) {
		t.Errorf("classCommands() = %v, %v", commands, ok)
	}
	base := newScreenTestScreen()
	if title := base.classTitle(); title != nil {
		t.Errorf("base classTitle() = %#v, want nil", title)
	}
	if _, ok := base.classCSS(); ok {
		t.Error("base screen should not declare DOMCSS")
	}
}

func TestScreenNilClassOverrides(t *testing.T) {
	screen := &screenTestNilConfigScreen{}
	screen.Init(screen)
	if screen.Title != nil || screen.SubTitle != nil {
		t.Errorf("Title/SubTitle = %v/%v, want nil", screen.Title, screen.SubTitle)
	}
	if screen.IsModal() {
		t.Error("DOMModal() *bool nil should not make the screen modal")
	}
	if screen.EscapeToMinimize != nil || screen.AllowInMaximizedView != nil {
		t.Errorf("EscapeToMinimize/AllowInMaximizedView = %v/%v, want nil", screen.EscapeToMinimize, screen.AllowInMaximizedView)
	}
	if title := screen.classTitle(); title != nil {
		t.Errorf("classTitle() = %#v, want nil", title)
	}
	if value, ok := screen.classAutoFocus(); !ok || value != nil {
		t.Errorf("classAutoFocus() = %v, %v; want nil, true", value, ok)
	}
	if value := screen.classModal(); value {
		t.Error("classModal() = true, want false")
	}
	if value, ok := screen.classEscapeToMinimize(); !ok || value != nil {
		t.Errorf("classEscapeToMinimize() = %v, %v; want nil, true", value, ok)
	}
	base := newScreenTestScreen()
	if value, ok := base.classAutoFocus(); ok || value != nil {
		t.Errorf("missing classAutoFocus() = %v, %v; want nil, false", value, ok)
	}
	if value, ok := base.classEscapeToMinimize(); ok || value != nil {
		t.Errorf("missing classEscapeToMinimize() = %v, %v; want nil, false", value, ok)
	}

	boolScreen := &screenTestBoolMethodScreen{}
	boolScreen.Init(boolScreen)
	if !boolScreen.IsModal() {
		t.Error("DOMModal() bool true should make the screen modal")
	}
	if value := boolScreen.classModal(); !value {
		t.Error("classModal() = false, want true")
	}
}

func TestScreenSelectionHelpers(t *testing.T) {
	selection := txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}, End: &txgeom.Offset{X: 2, Y: 0}}

	selectionCases := []struct {
		name       string
		widget     any
		wantText   string
		wantEnding string
		wantOK     bool
	}{
		{"three results ok", &screenTestSelThree{text: "t", ending: "e", ok: true}, "t", "e", true},
		{"three results not ok", &screenTestSelThree{text: "t", ending: "e", ok: false}, "t", "e", false},
		{"two results", &screenTestSelTwo{text: "t", ending: "e"}, "t", "e", true},
		{"no method", struct{}{}, "", "", false},
		{"nil widget", nil, "", "", false},
	}
	for _, tc := range selectionCases {
		t.Run(tc.name, func(t *testing.T) {
			text, ending, ok := screenWidgetSelection(tc.widget, selection)
			if text != tc.wantText || ending != tc.wantEnding || ok != tc.wantOK {
				t.Errorf("screenWidgetSelection() = %q, %q, %v; want %q, %q, %v",
					text, ending, ok, tc.wantText, tc.wantEnding, tc.wantOK)
			}
		})
	}

	pointerWidget := newScreenTestSelectionWidget("pointer", "text", "\n")
	screenSelectionUpdated(pointerWidget, &selection)
	if len(pointerWidget.updates) != 1 || pointerWidget.updates[0] == nil || *pointerWidget.updates[0] != selection {
		t.Errorf("pointer SelectionUpdated updates = %v", pointerWidget.updates)
	}

	valueWidget := &screenTestSelValueUpdated{}
	screenSelectionUpdated(valueWidget, &selection)
	if len(valueWidget.updates) != 1 || valueWidget.updates[0] != selection {
		t.Errorf("value SelectionUpdated updates = %v", valueWidget.updates)
	}
	screenSelectionUpdated(valueWidget, nil)
	if len(valueWidget.updates) != 2 || valueWidget.updates[1] != (txselection.Selection{}) {
		t.Errorf("nil SelectionUpdated updates = %v", valueWidget.updates)
	}

	screenSelectionUpdated(nil, &selection)
	screenSelectionUpdated(NewWidget(), &selection)
}

type screenTestFocusConfigNode struct {
	allowFocus          bool
	allowFocusChildren  bool
	focusable           bool
	allowMaximize       bool
	focusOnClick        bool
	allowSelect         bool
	allowVerticalScroll bool
	disabled            bool
	loading             bool
	visible             bool
}

func (n *screenTestFocusConfigNode) AllowFocus() bool          { return n.allowFocus }
func (n *screenTestFocusConfigNode) AllowFocusChildren() bool  { return n.allowFocusChildren }
func (n *screenTestFocusConfigNode) Focusable() bool           { return n.focusable }
func (n *screenTestFocusConfigNode) AllowMaximize() bool       { return n.allowMaximize }
func (n *screenTestFocusConfigNode) FocusOnClick() bool        { return n.focusOnClick }
func (n *screenTestFocusConfigNode) AllowSelect() bool         { return n.allowSelect }
func (n *screenTestFocusConfigNode) AllowVerticalScroll() bool { return n.allowVerticalScroll }
func (n *screenTestFocusConfigNode) Disabled() bool            { return n.disabled }
func (n *screenTestFocusConfigNode) Loading() bool             { return n.loading }
func (n *screenTestFocusConfigNode) Visible() bool             { return n.visible }

// screenTestFocusableFallbackNode has no Focusable method so the reflective
// screenFocusable fallback logic runs.
type screenTestFocusableFallbackNode struct {
	allowFocus bool
	loading    bool
	visible    bool
}

func (n *screenTestFocusableFallbackNode) AllowFocus() bool { return n.allowFocus }
func (n *screenTestFocusableFallbackNode) Loading() bool    { return n.loading }
func (n *screenTestFocusableFallbackNode) Visible() bool    { return n.visible }

type screenTestScrollValuesNode struct {
	scrollY    float64
	maxScrollY int
}

func (n *screenTestScrollValuesNode) ScrollY() float64 { return n.scrollY }
func (n *screenTestScrollValuesNode) MaxScrollY() int  { return n.maxScrollY }

func TestScreenHostAppHelpers(t *testing.T) {
	screen := newScreenTestScreen()
	widget := screenTestFocusWidget("widget", true)
	hover := screenTestFocusWidget("hover", true)
	screenTestAddChildren(t, screen, widget, hover)

	host := &screenTestHostApp{
		screen:                 screen,
		bindings:               txbinding.NewBindingsMapFromBindings(txbinding.NewBinding("x", "app.x")),
		keymap:                 txbinding.Keymap{"app.x": "y"},
		inlineHeight:           12,
		size:                   txgeom.Size{Width: 90, Height: 30},
		appFocus:               true,
		allowSelect:            true,
		disableNotifications:   true,
		disableTooltips:        true,
		enableSelectAutoScroll: true,
		selectAutoScrollSpeed:  120,
		selectAutoScrollLines:  5,
		tooltipDelay:           0.25,
		allowInMaximizedView:   "Footer",
		suspendedScreenClass:   "-suspended",
		autoFocus:              "#first",
		batchCount:             2,
		isInline:               true,
		stylesheet:             NewStylesheet(),
		horizontalBreakpoints:  []ScreenBreakpoint{{Dimension: 100, ClassName: "wide"}},
		mousePosition:          txgeom.Offset{X: 4, Y: 5},
		mouseCaptured:          widget,
	}
	screen.SetApp(host)

	if !screenAppIsInline(host) {
		t.Error("screenAppIsInline = false, want true")
	}
	if !screenAppDisableNotifications(host) {
		t.Error("screenAppDisableNotifications = false, want true")
	}
	if !screenAppDisableTooltips(host) {
		t.Error("screenAppDisableTooltips = false, want true")
	}
	if got := screenAppAllowInMaximizedView(host); got != "Footer" {
		t.Errorf("screenAppAllowInMaximizedView = %q", got)
	}
	if got := screenAppSuspendedScreenClass(host); got != "-suspended" {
		t.Errorf("screenAppSuspendedScreenClass = %q", got)
	}
	if got := screenAppAutoFocus(host); got != "#first" {
		t.Errorf("screenAppAutoFocus = %q", got)
	}
	if !screenAppAppFocus(host) {
		t.Error("screenAppAppFocus = false, want true")
	}
	if got := screenAppBatchCount(host); got != 2 {
		t.Errorf("screenAppBatchCount = %d, want 2", got)
	}
	if screenAppDOMReady(host) {
		t.Error("screenAppDOMReady = true before SetDOMReady")
	}
	screenAppSetDOMReady(host)
	if !host.domReady || !screenAppDOMReady(host) {
		t.Errorf("DOMReady after SetDOMReady = %v", host.domReady)
	}
	if got := screenAppGetInlineHeight(host); got != 12 {
		t.Errorf("screenAppGetInlineHeight = %d, want 12", got)
	}
	if got := screenAppSize(host); got != (txgeom.Size{Width: 90, Height: 30}) {
		t.Errorf("screenAppSize = %v", got)
	}
	if value, ok := screenAppPreviousInlineHeight(host); value != 0 || ok {
		t.Errorf("previous inline height = %d, %v; want 0, false", value, ok)
	}
	screenAppSetPreviousInlineHeight(host, 7)
	if value, ok := screenAppPreviousInlineHeight(host); value != 7 || !ok {
		t.Errorf("previous inline height after set = %d, %v; want 7, true", value, ok)
	}
	if got := screenAppMouseCaptured(host); !screenSameWidget(got, widget) {
		t.Errorf("screenAppMouseCaptured = %v, want widget", got)
	}
	screenAppSetMouseOver(host, widget, hover)
	if !screenSameWidget(host.mouseOver, widget) || !screenSameWidget(host.hoverOver, hover) {
		t.Errorf("SetMouseOver = %v / %v", host.mouseOver, host.hoverOver)
	}
	if got := screenAppMouseOver(host); !screenSameWidget(got, widget) {
		t.Errorf("screenAppMouseOver = %v, want widget", got)
	}
	screenAppSetPointerShape(host, txcsstypes.PointerShapeText)
	if host.pointerShape != txcsstypes.PointerShapeText {
		t.Errorf("pointer shape = %q, want text", host.pointerShape)
	}
	if got := screenAppMousePosition(host); got != (txgeom.Offset{X: 4, Y: 5}) {
		t.Errorf("screenAppMousePosition = %v", got)
	}
	if got := screenAppTooltipDelay(host); got != 0.25 {
		t.Errorf("screenAppTooltipDelay = %v", got)
	}
	if got := screenAppSelectAutoScrollSpeed(host); got != 120 {
		t.Errorf("screenAppSelectAutoScrollSpeed = %v", got)
	}
	if !screenAppEnableSelectAutoScroll(host) {
		t.Error("screenAppEnableSelectAutoScroll = false")
	}
	if got := screenAppSelectAutoScrollLines(host); got != 5 {
		t.Errorf("screenAppSelectAutoScrollLines = %d", got)
	}
	if !screenAppAllowSelect(host) {
		t.Error("screenAppAllowSelect = false")
	}
	screenAppRefreshNotifications(host)
	if host.notifications != 1 {
		t.Errorf("notifications = %d, want 1", host.notifications)
	}
	screenAppCopyToClipboard(host, "copy")
	if len(host.copied) != 1 || host.copied[0] != "copy" {
		t.Errorf("copied = %v", host.copied)
	}
	if got := screenAppStylesheet(host); got != host.stylesheet {
		t.Errorf("screenAppStylesheet = %v, want %v", got, host.stylesheet)
	}
	if got := screenAppKeymap(host); !reflect.DeepEqual(got, host.keymap) {
		t.Errorf("screenAppKeymap = %v", got)
	}
	if keys := screenAppBindings(host).Keys(); !reflect.DeepEqual(keys, []string{"x"}) {
		t.Errorf("screenAppBindings keys = %v, want [x]", keys)
	}
	clashBinding := txbinding.NewBinding("c", "do_c")
	screenAppHandleBindingsClash(host, []txbinding.Binding{clashBinding}, screen)
	if len(host.clashes) != 1 || host.clashes[0] != clashBinding || len(host.clashNodes) != 1 || host.clashNodes[0] != screen {
		t.Errorf("clash handling = %v / %v", host.clashes, host.clashNodes)
	}
	if got := screenAppHorizontalBreakpoints(host); !reflect.DeepEqual(got, host.horizontalBreakpoints) {
		t.Errorf("screenAppBreakpoints = %v", got)
	}
	screenAppDisplay(host, screen, "update")
	if host.displayScreen != screen || host.displayUpdate != "update" {
		t.Errorf("screenAppDisplay = %v / %v", host.displayScreen, host.displayUpdate)
	}
	screenAppUpdateMouseOver(host, screen)
	if host.updateMouseOverScreen != screen {
		t.Errorf("screenAppUpdateMouseOver = %v", host.updateMouseOverScreen)
	}
	screenAppHandleException(host, errors.New("boom"))
	if len(host.exceptions) != 1 {
		t.Errorf("exceptions = %v, want 1", host.exceptions)
	}
	screenAppHandleException(host, nil)
	if len(host.exceptions) != 1 {
		t.Errorf("nil exception should be ignored, got %v", host.exceptions)
	}
	screenAppPostMessage(host, "msg")
	if len(host.messages) != 1 || host.messages[0] != "msg" {
		t.Errorf("messages = %v", host.messages)
	}

	// Nil app defaults and no-ops.
	if screenAppIsInline(nil) || screenAppDisableNotifications(nil) || screenAppDisableTooltips(nil) {
		t.Error("nil app bool helpers should default to false")
	}
	if screenAppAllowInMaximizedView(nil) != "" || screenAppSuspendedScreenClass(nil) != "" || screenAppAutoFocus(nil) != "" {
		t.Error("nil app string helpers should default to empty")
	}
	if !screenAppAppFocus(nil) {
		t.Error("screenAppAppFocus(nil) should default to true")
	}
	if screenAppBatchCount(nil) != 0 || screenAppDOMReady(nil) {
		t.Error("nil app batch/DOMReady defaults should be zero")
	}
	if screenAppGetInlineHeight(nil) != 0 || screenAppSize(nil) != (txgeom.Size{}) {
		t.Error("nil app size helpers should be zero")
	}
	if value, ok := screenAppPreviousInlineHeight(nil); value != 0 || ok {
		t.Errorf("screenAppPreviousInlineHeight(nil) = %d, %v", value, ok)
	}
	screenAppSetPreviousInlineHeight(nil, 3)
	if screenAppTooltipDelay(nil) != 0.5 || screenAppSelectAutoScrollSpeed(nil) != 60 {
		t.Error("nil app delays/speeds should use defaults")
	}
	if !screenAppEnableSelectAutoScroll(nil) || screenAppSelectAutoScrollLines(nil) != 3 || !screenAppAllowSelect(nil) {
		t.Error("nil app auto scroll/allow select defaults wrong")
	}
	if screenAppMouseCaptured(nil) != nil || screenAppMouseOver(nil) != nil || screenAppMousePosition(nil) != (txgeom.Offset{}) {
		t.Error("nil app mouse helpers should be zero")
	}
	if screenAppStylesheet(nil) != nil || screenAppKeymap(nil) != nil {
		t.Error("nil app stylesheet/keymap should be nil")
	}
	if bindings := screenAppBindings(nil); bindings == nil || len(bindings.Keys()) != 0 {
		t.Errorf("screenAppBindings(nil) = %v, want empty map", bindings)
	}
	if screenAppHorizontalBreakpoints(nil) != nil {
		t.Error("screenAppBreakpoints(nil) should be nil")
	}
	screenAppHandleBindingsClash(nil, []txbinding.Binding{clashBinding}, nil)
	screenAppDisplay(nil, nil, nil)
	screenAppUpdateMouseOver(nil, nil)
	screenAppSetMouseOver(nil, nil, nil)
	screenAppSetPointerShape(nil, txcsstypes.PointerShapeText)
	screenAppRefreshNotifications(nil)
	screenAppCopyToClipboard(nil, "x")
	screenAppHandleException(nil, errors.New("ignored"))
	screenAppPostMessage(nil, "x")
	screenAppSetDOMReady(nil)

	// A host without bindings/keymap methods yields empty defaults.
	emptyHost := &screenTestHostApp{}
	if bindings := screenAppBindings(emptyHost); bindings == nil || len(bindings.Keys()) != 0 {
		t.Errorf("screenAppBindings(empty host) = %v", bindings)
	}
	if screenAppKeymap(emptyHost) != nil {
		t.Error("screenAppKeymap(empty host) should be nil")
	}
	minimal := &screenTestMinimalHost{}
	if got := screenAppGetInlineHeight(minimal); got != 0 {
		t.Errorf("screenAppGetInlineHeight(minimal) = %d, want 0", got)
	}
}

func TestScreenHostActiveBindings(t *testing.T) {
	enabled := true
	disabled := false
	host := &screenTestHostApp{
		bindings: txbinding.NewBindingsMapFromBindings(txbinding.NewBinding("x", "app.x")),
		actionStates: map[string]*bool{
			"app.focus_next":     &enabled,
			"app.focus_previous": &disabled,
			"screen.copy_text":   nil,
			"app.x":              &enabled,
		},
	}
	screen := newScreenTestScreen()
	screen.SetApp(host)
	host.screen = screen

	active := screen.ActiveBindings()
	if binding, ok := active["tab"]; !ok || !binding.Enabled || !screenSameWidget(binding.Node, screen) {
		t.Errorf("ActiveBindings[tab] = %+v, ok=%v", binding, ok)
	}
	if _, ok := active["shift+tab"]; ok {
		t.Error("disabled binding shift+tab should be omitted")
	}
	for _, key := range []string{"ctrl+c", "super+c"} {
		if binding, ok := active[key]; !ok {
			t.Errorf("ActiveBindings missing %q", key)
		} else if binding.Enabled {
			t.Errorf("ActiveBindings[%q].Enabled = true, want false for None state", key)
		}
	}
	if binding, ok := active["x"]; !ok || !binding.Enabled || binding.Node != host {
		t.Errorf("ActiveBindings[x] = %+v, ok=%v", binding, ok)
	}

	// A priority app binding replaces the screen binding for the same key.
	priorityHost := &screenTestHostApp{
		bindings:     txbinding.NewBindingsMapFromBindings(txbinding.NewBinding("tab", "app.custom_tab", txbinding.WithBindingPriority(true))),
		actionStates: map[string]*bool{"app.custom_tab": &enabled, "app.focus_next": &enabled},
	}
	priorityScreen := newScreenTestScreen()
	priorityScreen.SetApp(priorityHost)
	priorityHost.screen = priorityScreen
	active = priorityScreen.ActiveBindings()
	if binding, ok := active["tab"]; !ok || binding.Binding.Action != "app.custom_tab" || binding.Node != priorityHost {
		t.Errorf("priority ActiveBindings[tab] = %+v, ok=%v", binding, ok)
	}

	// A non-priority app binding does not replace the screen binding.
	nonPriorityHost := &screenTestHostApp{
		bindings:     txbinding.NewBindingsMapFromBindings(txbinding.NewBinding("tab", "app.other_tab")),
		actionStates: map[string]*bool{"app.other_tab": &enabled, "app.focus_next": &enabled},
	}
	nonPriorityScreen := newScreenTestScreen()
	nonPriorityScreen.SetApp(nonPriorityHost)
	nonPriorityHost.screen = nonPriorityScreen
	active = nonPriorityScreen.ActiveBindings()
	if binding, ok := active["tab"]; !ok || binding.Binding.Action != "app.focus_next" {
		t.Errorf("non-priority ActiveBindings[tab] = %+v, ok=%v", binding, ok)
	}

	// Keymap application and clash reporting.
	clashHost := &screenTestHostApp{
		bindings: txbinding.NewBindingsMapFromBindings(
			txbinding.NewBinding("x", "app.x", txbinding.WithBindingID("app.x")),
			txbinding.NewBinding("z", "app.z"),
		),
		keymap:       txbinding.Keymap{"app.x": "z"},
		actionStates: map[string]*bool{},
	}
	clashScreen := newScreenTestScreen()
	clashScreen.SetApp(clashHost)
	clashHost.screen = clashScreen
	chain := clashScreen.BindingChain()
	if len(chain) != 2 {
		t.Fatalf("BindingChain length = %d, want 2", len(chain))
	}
	if chain[1].Node != clashHost {
		t.Errorf("BindingChain[1].Node = %v, want host", chain[1].Node)
	}
	keys := chain[1].Bindings.Keys()
	if len(keys) != 1 || keys[0] != "z" {
		t.Errorf("keymapped app binding keys = %v, want [z]", keys)
	}
	if bindings := chain[1].Bindings.KeyToBindings["z"]; len(bindings) != 1 || bindings[0].Action != "app.x" {
		t.Errorf("keymapped binding z = %+v, want action app.x", bindings)
	}
	if len(clashHost.clashes) != 1 || clashHost.clashes[0].Action != "app.z" {
		t.Errorf("clashed bindings = %+v, want app.z", clashHost.clashes)
	}
	if len(clashHost.clashNodes) != 1 || clashHost.clashNodes[0] != clashHost {
		t.Errorf("clash nodes = %v, want host", clashHost.clashNodes)
	}

	// Namespace check_action fallback when the app has no CheckActionState.
	minimal := &screenTestMinimalHost{bindings: txbinding.NewBindingsMapFromBindings(txbinding.NewBinding("q", "app.q"))}
	fallbackScreen := newScreenTestScreen()
	fallbackScreen.SetApp(minimal)
	minimal.screen = fallbackScreen
	widget := newScreenTestBindingWidget("widget", txbinding.NewBinding("x", "do_x"), txbinding.NewBinding("y", "do_y"))
	fallbackScreen.SetApp(minimal)
	screenTestAddChildren(t, fallbackScreen, widget)
	fallbackScreen.SetFocus(widget)
	widget.states["do_x"] = &disabled
	widget.states["do_y"] = nil
	active = fallbackScreen.ActiveBindings()
	if _, ok := active["x"]; ok {
		t.Error("disabled binding x should be omitted via namespace CheckAction")
	}
	if binding, ok := active["y"]; !ok || binding.Enabled {
		t.Errorf("ActiveBindings[y] = %+v, ok=%v; want visible but not enabled", binding, ok)
	}
	if binding, ok := active["tab"]; !ok || !binding.Enabled {
		t.Errorf("ActiveBindings[tab] = %+v, ok=%v; want enabled", binding, ok)
	}

	if state := screenCheckActionState(host, "app.x", screen); state == nil || !*state {
		t.Errorf("screenCheckActionState(host, app.x) = %v", state)
	}
	if state := screenCheckActionState(nil, "do_x", widget); state == nil || *state {
		t.Errorf("screenCheckActionState(nil, do_x) = %v, want false", state)
	}
	if state := screenCheckActionState(nil, "unknown", fallbackScreen); state == nil || !*state {
		t.Errorf("screenCheckActionState(nil, unknown) = %v, want true", state)
	}
}

func TestScreenConsumeKeyAndBindingChain(t *testing.T) {
	screen := &screenTestBindingsScreen{}
	screen.Init(screen)
	widget := &screenTestConsumeWidget{}
	widget.Init(widget, WithID("consume"))
	widget.CanFocus = true
	screenTestAddChildren(t, screen, widget)
	screen.SetFocus(widget)

	character := "a"
	if !screenCheckConsumeKey(widget, "a", &character) {
		t.Error("CheckConsumeKey(a) = false, want true")
	}
	if !screenCheckConsumeKey(widget, "a", (*string)(nil)) {
		t.Error("CheckConsumeKey(a, nil) = false, want true")
	}
	if screenCheckConsumeKey(widget, "b", &character) {
		t.Error("CheckConsumeKey(b) = true, want false")
	}
	if screenCheckConsumeKey(nil, "a", &character) {
		t.Error("screenCheckConsumeKey(nil) = true, want false")
	}
	if screenCheckConsumeKey(NewWidget(), "a", &character) {
		t.Error("base widget CheckConsumeKey = true, want false")
	}

	chain := screen.BindingChain()
	if len(chain) != 2 {
		t.Fatalf("BindingChain length = %d, want 2", len(chain))
	}
	if !screenSameWidget(chain[0].Node, widget) {
		t.Errorf("BindingChain[0].Node = %v, want widget", chain[0].Node)
	}
	if !screenSameWidget(chain[1].Node, screen) {
		t.Errorf("BindingChain[1].Node = %v, want screen", chain[1].Node)
	}
	widgetKeys := chain[0].Bindings.Keys()
	if !containsString(widgetKeys, "a") || !containsString(widgetKeys, "b") {
		t.Errorf("widget binding keys = %v, want a and b", widgetKeys)
	}
	screenKeys := chain[1].Bindings.Keys()
	if containsString(screenKeys, "a") {
		t.Errorf("screen binding a should be consumed by the focused widget: %v", screenKeys)
	}
	if !containsString(screenKeys, "tab") {
		t.Errorf("screen binding tab should remain: %v", screenKeys)
	}
}

func TestScreenTooltipLifecycle(t *testing.T) {
	screen := newScreenTestScreen()
	tooltip := &screenTestTooltipWidget{}
	tooltip.Init(tooltip, WithID("textual-tooltip"))
	target := screenTestFocusWidget("target", true)
	target.SetTooltip("hello")
	screenTestAddChildren(t, screen, tooltip, target)

	if got := screen.tooltipWidget(); !screenSameWidget(got, tooltip) {
		t.Fatalf("tooltipWidget() = %v, want tooltip", got)
	}
	if !screenDisplay(tooltip) {
		t.Fatal("new tooltip should be displayed")
	}

	// UpdateTooltip without a matching tooltip_widget reference does nothing.
	screen.UpdateTooltip(target)
	if len(tooltip.updates) != 0 {
		t.Errorf("UpdateTooltip without ref produced updates %v", tooltip.updates)
	}

	// With the reference set, the tooltip content comes from the widget.
	screen.tooltipWidgetRef = target
	screen.UpdateTooltip(target)
	if len(tooltip.updates) != 1 || tooltip.Content != "hello" {
		t.Errorf("tooltip updates = %v, content = %v", tooltip.updates, tooltip.Content)
	}
	if tooltip.AbsoluteOffset == nil || *tooltip.AbsoluteOffset != (txgeom.Offset{}) {
		t.Errorf("tooltip AbsoluteOffset = %v", tooltip.AbsoluteOffset)
	}

	// The app mouse position is used as the absolute offset.
	host := &screenTestHostApp{mousePosition: txgeom.Offset{X: 5, Y: 6}}
	screen.SetApp(host)
	host.screen = screen
	screen.handleTooltipTimer(target)
	if tooltip.AbsoluteOffset == nil || *tooltip.AbsoluteOffset != (txgeom.Offset{X: 5, Y: 6}) {
		t.Errorf("tooltip AbsoluteOffset with app = %v", tooltip.AbsoluteOffset)
	}

	// A widget without tooltip content hides the tooltip.
	plain := screenTestFocusWidget("plain", true)
	screenTestAddChildren(t, screen, plain)
	screen.handleTooltipTimer(plain)
	if screenDisplay(tooltip) {
		t.Error("tooltip should be hidden for a widget without tooltip")
	}

	// UpdateTooltip only updates an already displayed tooltip (Python checks
	// tooltip.display), so the hidden tooltip stays hidden.
	screen.tooltipWidgetRef = target
	screen.UpdateTooltip(target)
	if screenDisplay(tooltip) {
		t.Error("UpdateTooltip should not display a hidden tooltip")
	}
	screen.handleTooltipTimer(target)
	if !screenDisplay(tooltip) {
		t.Error("handleTooltipTimer should display the tooltip")
	}

	// ClearTooltip hides it and stops the timer.
	screen.tooltipTimer = screen.SetTimer(1.0, func() {})
	screen.ClearTooltip()
	if screenDisplay(tooltip) {
		t.Error("ClearTooltip should hide the tooltip")
	}
	screen.ClearTooltip()

	// MaybeClearTooltip returns early when GetWidgetAt fails (empty compositor).
	screen.tooltipWidgetRef = target
	screen.handleTooltipTimer(target)
	screen.MaybeClearTooltip(nil)
	if !screenDisplay(tooltip) {
		t.Error("MaybeClearTooltip with empty compositor should leave the tooltip visible")
	}
	screen.ClearTooltip()
	screen.tooltipTimer = nil
}

func TestScreenAutoScrollHelpers(t *testing.T) {
	screen := newScreenTestScreen()
	plain := screenTestFocusWidget("plain", true)
	scroll := &screenTestScrollWidget{contentRegion: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}, maxScrollY: 10}
	scroll.Init(scroll, WithID("scroll"))
	scroll.SetVirtualSize(txgeom.Size{Width: 10, Height: 20})
	scroll.containerSize = txgeom.Size{Width: 10, Height: 5}
	if err := scroll.SetScrollY(5); err != nil {
		t.Fatalf("SetScrollY: %v", err)
	}
	screenTestAddChildren(t, screen, plain, scroll)

	// screenAllowVerticalScroll variants.
	if !screenAllowVerticalScroll(scroll) {
		t.Error("screenAllowVerticalScroll(scroll) = false, want true")
	}
	if screenAllowVerticalScroll(plain) {
		t.Error("screenAllowVerticalScroll(plain) = true, want false")
	}
	disabledWidget := screenTestFocusWidget("disabled", true)
	disabledWidget.SetDisabled(true)
	if screenAllowVerticalScroll(disabledWidget) {
		t.Error("screenAllowVerticalScroll(disabled) = true, want false")
	}
	verticalNode := &screenTestFocusConfigNode{allowVerticalScroll: true}
	if !screenAllowVerticalScroll(verticalNode) {
		t.Error("screenAllowVerticalScroll(node) = false, want true")
	}
	if screenAllowVerticalScroll(nil) {
		t.Error("screenAllowVerticalScroll(nil) = true, want false")
	}

	// screenScrollYAndMax variants.
	if scrollY, maxScrollY := screenScrollYAndMax(scroll); scrollY != 5 || maxScrollY != 10 {
		t.Errorf("screenScrollYAndMax(scroll) = %v, %v; want 5, 10", scrollY, maxScrollY)
	}
	plainWidget := NewWidget()
	plainWidget.SetVirtualSize(txgeom.Size{Width: 10, Height: 20})
	plainWidget.containerSize = txgeom.Size{Width: 10, Height: 5}
	if scrollY, maxScrollY := screenScrollYAndMax(plainWidget); scrollY != 0 || maxScrollY != 15 {
		t.Errorf("screenScrollYAndMax(plain) = %v, %v; want 0, 15", scrollY, maxScrollY)
	}
	valuesNode := &screenTestScrollValuesNode{scrollY: 2, maxScrollY: 9}
	if scrollY, maxScrollY := screenScrollYAndMax(valuesNode); scrollY != 2 || maxScrollY != 9 {
		t.Errorf("screenScrollYAndMax(values) = %v, %v; want 2, 9", scrollY, maxScrollY)
	}
	if scrollY, maxScrollY := screenScrollYAndMax(struct{}{}); scrollY != 0 || maxScrollY != 0 {
		t.Errorf("screenScrollYAndMax(struct{}) = %v, %v; want 0, 0", scrollY, maxScrollY)
	}

	// startAutoScroll requires a positive speed.
	for _, speed := range []float64{0, -1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("startAutoScroll(speed=%v) expected panic", speed)
				}
			}()
			screen.startAutoScroll(scroll, 1, speed)
		}()
	}

	// With no SelectState the callback is a no-op but the timer is managed.
	screen.startAutoScroll(scroll, 1, 1)
	if screen.autoScrollTimer == nil {
		t.Fatal("startAutoScroll did not set autoScrollTimer")
	}
	if scroll.ScrollY() != 5 {
		t.Errorf("ScrollY without SelectState = %v, want 5", scroll.ScrollY())
	}
	screen.stopAutoScroll()
	if screen.autoScrollTimer != nil {
		t.Error("stopAutoScroll did not clear autoScrollTimer")
	}
	screen.stopAutoScroll()

	// With a SelectState the callback updates the selection state.
	state := txselection.NewSelectState(txgeom.Offset{X: 1, Y: 1}, txselection.SelectStart{}, nil)
	screen.SelectState = &state
	screen.startAutoScroll(scroll, 1, 1)
	if !screen.Selecting {
		t.Error("startAutoScroll with SelectState should call UpdateSelect")
	}
	if screen.autoScrollTimer == nil {
		t.Error("startAutoScroll with SelectState did not set timer")
	}
	screen.stopAutoScroll()
	screen.SelectState = nil
	screen.Selecting = false

	// checkAutoScroll early return: no timer and deltaY below one.
	screen.checkAutoScroll(scroll, 1, 4, 0)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll with deltaY < 1 and no timer should not start")
	}

	// Upper region scrolls up.
	screen.checkAutoScroll(scroll, 1, 0, 2)
	if screen.autoScrollTimer == nil {
		t.Fatal("checkAutoScroll in upper region should start auto scroll")
	}
	screen.stopAutoScroll()

	// Lower region scrolls down.
	screen.checkAutoScroll(scroll, 1, 9, 2)
	if screen.autoScrollTimer == nil {
		t.Fatal("checkAutoScroll in lower region should start auto scroll")
	}
	screen.stopAutoScroll()

	// At the top, the upper region does not start scrolling.
	_ = scroll.SetScrollY(0)
	screen.checkAutoScroll(scroll, 1, 0, 2)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll at scrollY 0 in upper region should not start")
	}

	// At the bottom, the lower region does not start scrolling.
	_ = scroll.SetScrollY(10)
	screen.checkAutoScroll(scroll, 1, 9, 2)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll at max scrollY in lower region should not start")
	}

	// Outside both regions stops any existing timer.
	_ = scroll.SetScrollY(5)
	screen.startAutoScroll(scroll, 1, 1)
	screen.checkAutoScroll(scroll, 1, 4, 2)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll in the middle should stop auto scroll")
	}

	// An active timer bypasses the deltaY < 1 check.
	screen.startAutoScroll(scroll, 1, 1)
	screen.checkAutoScroll(scroll, 1, 4, 0)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll with active timer in the middle should stop it")
	}

	// A non-scrollable widget stops any auto scroll.
	screen.checkAutoScroll(plain, 1, 0, 2)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll on non-scrollable widget should not start")
	}

	// Disabled auto scroll on the app returns early.
	host := &screenTestHostApp{enableSelectAutoScroll: false}
	screen.SetApp(host)
	host.screen = screen
	screen.checkAutoScroll(scroll, 1, 0, 2)
	if screen.autoScrollTimer != nil {
		t.Error("checkAutoScroll with auto scroll disabled should not start")
	}
}

func TestScreenRefreshAndScrollOverrides(t *testing.T) {
	screen := &screenTestOverrideScreen{}
	screen.Init(screen)
	widget := screenTestFocusWidget("w", true)

	screen.refreshSelf()
	if screen.refreshCalls != 1 {
		t.Errorf("refreshSelf calls = %d, want 1", screen.refreshCalls)
	}
	screen.recomposeSelf()
	if screen.recomposeCalls != 1 {
		t.Errorf("recomposeSelf calls = %d, want 1", screen.recomposeCalls)
	}

	screen.scrollToCenter(widget, true)
	if len(screen.centerWidgets) != 1 || !screenSameWidget(screen.centerWidgets[0], widget) {
		t.Errorf("scrollToCenter widgets = %v", screen.centerWidgets)
	}
	if len(screen.centerOptions) != 1 {
		t.Fatalf("scrollToCenter options length = %d, want 1", len(screen.centerOptions))
	}
	config := parseScrollOptionsAny(screen.centerOptions[0])
	if !config.center || !config.originVisible {
		t.Errorf("scrollToCenter(true) config = %+v", config)
	}
	screen.scrollToCenter(widget, false)
	config = parseScrollOptionsAny(screen.centerOptions[1])
	if !config.center || config.originVisible {
		t.Errorf("scrollToCenter(false) config = %+v", config)
	}

	screen.scrollToWidget(widget, true, true)
	if len(screen.scrollWidgets) != 1 || !screenSameWidget(screen.scrollWidgets[0], widget) {
		t.Errorf("scrollToWidget widgets = %v", screen.scrollWidgets)
	}
	if len(screen.scrollWidgetOpts) != 1 {
		t.Fatalf("scrollToWidget options length = %d, want 1", len(screen.scrollWidgetOpts))
	}
	config = parseScrollOptionsAny(screen.scrollWidgetOpts[0])
	if !config.animate || !config.center {
		t.Errorf("scrollToWidget(true, true) config = %+v", config)
	}
	screen.scrollToWidget(widget, false, false)
	config = parseScrollOptionsAny(screen.scrollWidgetOpts[1])
	if config.animate || config.center {
		t.Errorf("scrollToWidget(false, false) config = %+v", config)
	}

	// Fallback signatures without options.
	legacy := &screenTestLegacyScrollScreen{}
	legacy.Init(legacy)
	legacy.scrollToCenter(widget, true)
	if !screenSameWidget(legacy.centerWidget, widget) {
		t.Errorf("legacy scrollToCenter widget = %v", legacy.centerWidget)
	}
	legacy.scrollToWidget(widget, true, false)
	if !screenSameWidget(legacy.widget, widget) || !legacy.animate {
		t.Errorf("legacy scrollToWidget(true) = %v, %v", legacy.widget, legacy.animate)
	}
	legacy.scrollToWidget(widget, false, true)
	if legacy.animate {
		t.Error("legacy scrollToWidget(false) animate = true")
	}

	single := &screenTestSingleScrollScreen{}
	single.Init(single)
	single.scrollToWidget(widget, true, true)
	if !screenSameWidget(single.widget, widget) {
		t.Errorf("single-arg scrollToWidget widget = %v", single.widget)
	}
}

func TestScreenForwardEventHelpers(t *testing.T) {
	widget := screenTestFocusWidget("w", true)
	sx, sy := float64(1), float64(2)
	events := []struct {
		name  string
		event MessageItem
	}{
		{"move", NewMouseMove(widget, 1, 2, 0, 0, 0, false, false, false, &sx, &sy, nil)},
		{"down", NewMouseDown(widget, 1, 2, 0, 0, 1, false, false, false, &sx, &sy, nil)},
		{"up", NewMouseUp(widget, 1, 2, 0, 0, 1, false, false, false, &sx, &sy, nil)},
		{"click", NewClick(widget, 1, 2, 0, 0, 1, false, false, false, &sx, &sy, nil, 1)},
		{"scroll down", NewMouseScrollDown(widget, 1, 2, 0, 1, 0, false, false, false, &sx, &sy, nil)},
		{"scroll up", NewMouseScrollUp(widget, 1, 2, 0, -1, 0, false, false, false, &sx, &sy, nil)},
		{"scroll left", NewMouseScrollLeft(widget, 1, 2, -1, 0, 0, false, false, false, &sx, &sy, nil)},
		{"scroll right", NewMouseScrollRight(widget, 1, 2, 1, 0, 0, false, false, false, &sx, &sy, nil)},
		{"mouse event", NewMouseEvent(widget, 1, 2, 0, 0, 0, false, false, false, &sx, &sy, nil)},
	}
	for _, tc := range events {
		t.Run(tc.name, func(t *testing.T) {
			got := screenMouseEventOf(tc.event)
			if got == nil {
				t.Fatal("screenMouseEventOf returned nil")
			}
			if got.X != 1 || got.Y != 2 {
				t.Errorf("screenMouseEventOf coordinates = %d, %d; want 1, 2", got.X, got.Y)
			}
		})
	}
	if got := screenMouseEventOf(NewKey("a", nil)); got != nil {
		t.Errorf("screenMouseEventOf(Key) = %v, want nil", got)
	}
	if got := screenMouseEventOf(nil); got != nil {
		t.Errorf("screenMouseEventOf(nil) = %v, want nil", got)
	}

	forward := &screenTestForwardWidget{}
	forward.Init(forward, WithID("forward"))
	key := NewKey("a", nil)
	screenForwardEventTo(forward, key)
	if len(forward.forwarded) != 1 || forward.forwarded[0] != key {
		t.Errorf("forwarded events = %v", forward.forwarded)
	}
	screenForwardEventTo(nil, key)

	plain := screenTestFocusWidget("plain", true)
	before := plain.MessageQueueSize()
	key2 := NewKey("b", nil)
	screenForwardEventTo(plain, key2)
	if got := plain.MessageQueueSize(); got != before+1 {
		t.Errorf("plain widget queue size = %d, want %d", got, before+1)
	}
	if !key2.IsForwarded() {
		t.Error("Widget.ForwardEvent should mark the event forwarded")
	}
}

func TestScreenQueryHelper(t *testing.T) {
	screen := newScreenTestScreen()
	widget := screenTestFocusWidget("q", true)
	screenTestAddChildren(t, screen, widget)

	query, err := screenQuery(screen, "#q")
	if err != nil || query == nil {
		t.Fatalf("screenQuery(screen, #q) = %v, %v", query, err)
	}
	nodes := query.Nodes()
	if len(nodes) != 1 || !screenSameWidget(nodes[0], widget) {
		t.Errorf("screenQuery nodes = %v, want widget", nodes)
	}
	if _, queryErr := screenQuery(nil, "*"); queryErr == nil {
		t.Error("screenQuery(nil) expected error")
	}
	if _, queryErr := screenQuery(struct{}{}, "*"); queryErr == nil {
		t.Error("screenQuery(no Query) expected error")
	}
	wrapper := screenTestQueryNode{query: query}
	got, err := screenQuery(wrapper, "*")
	if err != nil || got != query {
		t.Errorf("screenQuery(wrapper) = %v, %v; want %v", got, err, query)
	}
	errWrapper := screenTestQueryNode{err: errors.New("query failed")}
	if _, queryErr := screenQuery(errWrapper, "*"); queryErr == nil {
		t.Error("screenQuery(error wrapper) expected error")
	}
}

func TestScreenNodeHelpers(t *testing.T) {
	// Display helpers.
	widget := screenTestFocusWidget("w", true)
	if !screenDisplay(widget) {
		t.Error("new widget Display = false")
	}
	screenSetDisplay(widget, false)
	if screenDisplay(widget) {
		t.Error("widget Display after false = true")
	}
	screenSetDisplay(widget, true)
	if !screenDisplay(widget) {
		t.Error("widget Display after true = false")
	}

	setter := &screenTestDisplaySetter{}
	if screenDisplay(setter) {
		t.Error("display setter Display = true, want false")
	}
	screenSetDisplay(setter, true)
	if !setter.display {
		t.Error("screenSetDisplay(method) did not call SetDisplay")
	}
	screenSetDisplay(setter, false)
	if setter.display {
		t.Error("screenSetDisplay(method, false) did not call SetDisplay")
	}

	if screenDisplay(nil) {
		t.Error("screenDisplay(nil) = true")
	}
	screenSetDisplay(nil, true)

	// AbsoluteOffset helpers.
	screenSetAbsoluteOffset(widget, txgeom.Offset{X: 3, Y: 4})
	if widget.AbsoluteOffset == nil || *widget.AbsoluteOffset != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("widget AbsoluteOffset = %v", widget.AbsoluteOffset)
	}
	offsetSetter := &screenTestOffsetSetter{}
	screenSetAbsoluteOffset(offsetSetter, txgeom.Offset{X: 7, Y: 8})
	if offsetSetter.offset == nil || *offsetSetter.offset != (txgeom.Offset{X: 7, Y: 8}) {
		t.Errorf("method AbsoluteOffset = %v", offsetSetter.offset)
	}
	screenSetAbsoluteOffset(nil, txgeom.Offset{})

	// Hover style helpers.
	style := richstyle.NewStyle(richstyle.WithBold(true))
	screenSetHoverStyle(widget, style, nil)
	if !reflect.DeepEqual(widget.HoverStyle(), style) {
		t.Errorf("widget HoverStyle = %#v, want %#v", widget.HoverStyle(), style)
	}
	hoverNode := &screenTestHoverNode{}
	if screenHasHoverStyle(hoverNode) {
		t.Error("hover node should start without hover style")
	}
	screenSetHoverStyle(hoverNode, style, nil)
	if !hoverNode.has || !reflect.DeepEqual(hoverNode.style, style) || !screenHasHoverStyle(hoverNode) {
		t.Errorf("hover node style = %#v, has=%v", hoverNode.style, hoverNode.has)
	}
	styleNode := &screenTestHoverStyleNode{}
	screenSetHoverStyle(styleNode, style, nil)
	if !styleNode.has || !screenHasHoverStyle(styleNode) {
		t.Error("converted hover style was not set")
	}
	if reflect.DeepEqual(styleNode.style, Style{}) {
		t.Error("converted hover Style is zero")
	}
	if screenHasHoverStyle(nil) {
		t.Error("screenHasHoverStyle(nil) = true")
	}
	screenSetHoverStyle(nil, style, nil)

	// Class helpers.
	classed := screenTestFocusWidget("classed", true)
	_ = classed.AddClass("active")
	if !screenHasClass(classed, "active") || screenHasClass(classed, "missing") {
		t.Error("screenHasClass(widget) wrong result")
	}
	classNode := &screenTestClassNode{classes: map[string]bool{"active": true}}
	if !screenHasClass(classNode, "active") || screenHasClass(classNode, "missing") {
		t.Error("screenHasClass(node) wrong result")
	}
	if screenHasClass(nil, "active") {
		t.Error("screenHasClass(nil) = true")
	}

	// Modal helpers.
	if !screenNodeIsModal(NewModalScreen()) {
		t.Error("ModalScreen is_modal = false")
	}
	if screenNodeIsModal(newScreenTestScreen()) {
		t.Error("base screen is_modal = true")
	}
	if !screenNodeIsModal(&screenTestModalNode{modal: true}) {
		t.Error("modal node is_modal = false")
	}
	if screenNodeIsModal(&screenTestModalNode{modal: false}) || screenNodeIsModal(nil) {
		t.Error("non-modal node reported as modal")
	}
}

func TestScreenSelectorString(t *testing.T) {
	cases := []struct {
		name     string
		selector any
		want     string
	}{
		{"nil", nil, "*"},
		{"string", "#first", "#first"},
		{"type", reflect.TypeOf(ScreenTestTypedWidget{}), "ScreenTestTypedWidget"},
		{"pointer type", reflect.TypeOf((*ScreenTestTypedWidget)(nil)), "ScreenTestTypedWidget"},
		{"nil pointer", (*ScreenTestTypedWidget)(nil), "ScreenTestTypedWidget"},
		{"pointer value", &ScreenTestTypedWidget{}, "ScreenTestTypedWidget"},
		{"value", ScreenTestTypedWidget{}, "ScreenTestTypedWidget"},
		{"int", 42, "int"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := screenSelectorString(tc.selector); got != tc.want {
				t.Errorf("screenSelectorString(%v) = %q, want %q", tc.selector, got, tc.want)
			}
		})
	}
}

func TestScreenWatchSelectState(t *testing.T) {
	screen := &screenTestOverrideScreen{}
	screen.Init(screen)
	screen.Selecting = true
	screen.watchSelectState(nil)
	if screen.Selecting {
		t.Error("watchSelectState(nil) should clear Selecting")
	}
	if screen.refreshCalls != 1 {
		t.Errorf("watchSelectState(nil) refreshCalls = %d, want 1", screen.refreshCalls)
	}

	// End == nil: selection has started but the pointer has not moved.
	state := txselection.NewSelectState(txgeom.Offset{X: 1, Y: 1}, txselection.SelectStart{}, nil)
	screen.SelectState = &state
	screen.watchSelectState(&state)
	if !screen.Selecting {
		t.Error("watchSelectState with End nil should set Selecting")
	}
	if screen.SelectState != &state {
		t.Error("watchSelectState with End nil should keep SelectState")
	}

	// End present but widgets not attached: state is cleared.
	end := txselection.SelectEnd{}
	unattached := txselection.NewSelectState(txgeom.Offset{X: 2, Y: 2}, txselection.SelectStart{}, &end)
	screen.SelectState = &unattached
	screen.watchSelectState(&unattached)
	if screen.SelectState != nil {
		t.Error("unattached select state should be cleared")
	}
	if !screen.Selecting {
		t.Error("Selecting should remain true")
	}

	// Single content widget selection.
	widget := newScreenTestSelectionWidget("sel", "hello", "\n")
	screenTestAddChildren(t, screen, widget)
	startOffset := txgeom.Offset{X: 0, Y: 0}
	endOffset := txgeom.Offset{X: 2, Y: 0}
	single := txselection.NewSelectState(
		txgeom.Offset{X: 2, Y: 0},
		txselection.SelectStart{Container: widget, ContentWidget: widget, ContentOffset: &startOffset},
		&txselection.SelectEnd{Container: widget, ContentWidget: widget, ContentOffset: &endOffset},
	)
	screen.SelectState = &single
	screen.watchSelectState(&single)
	if !screen.Selecting {
		t.Error("single selection Selecting = false")
	}
	selection, ok := screen.Selections[widget]
	if !ok {
		t.Fatalf("single selection missing widget, selections = %v", screen.Selections)
	}
	if selection.Start == nil || selection.End == nil {
		t.Fatalf("single selection = %+v", selection)
	}
	if *selection.Start != (txgeom.Offset{X: 0, Y: 0}) || *selection.End != (txgeom.Offset{X: 3, Y: 0}) {
		t.Errorf("single selection offsets = %v..%v, want {0,0}..{3,0}", *selection.Start, *selection.End)
	}
	if len(widget.updates) != 1 {
		t.Errorf("widget SelectionUpdated calls = %d, want 1", len(widget.updates))
	}

	// Multi-widget branch: no content widget on the start, so nothing is
	// selected but the state is still processed.
	multi := txselection.NewSelectState(
		txgeom.Offset{X: 3, Y: 1},
		txselection.SelectStart{Container: widget},
		&txselection.SelectEnd{Container: widget},
	)
	screen.SelectState = &multi
	screen.watchSelectState(&multi)
	if !screen.Selecting {
		t.Error("multi selection Selecting = false")
	}
	if len(screen.Selections) != 0 {
		t.Errorf("multi selection Selections = %v, want empty", screen.Selections)
	}
}

func TestScreenFocusHelpers(t *testing.T) {
	// Focus sort key variants.
	pair := &screenTestSortKeyPair{key: [2]int{3, 4}}
	pair.Init(pair)
	if y, x := screenFocusSortKey(pair); y != 3 || x != 4 {
		t.Errorf("screenFocusSortKey(pair) = %d, %d; want 3, 4", y, x)
	}
	offset := &screenTestSortKeyOffset{key: txgeom.Offset{X: 5, Y: 6}}
	offset.Init(offset)
	if y, x := screenFocusSortKey(offset); y != 6 || x != 5 {
		t.Errorf("screenFocusSortKey(offset) = %d, %d; want 6, 5", y, x)
	}
	sorted := newScreenTestSortedWidget("sorted", 7, 8)
	if y, x := screenFocusSortKey(sorted); y != 7 || x != 8 {
		t.Errorf("screenFocusSortKey(sorted) = %d, %d; want 7, 8", y, x)
	}
	plain := screenTestFocusWidget("plain", true)
	_, _ = screenFocusSortKey(plain)

	// Allow focus.
	if !screenAllowFocus(plain) {
		t.Error("screenAllowFocus(focusable widget) = false")
	}
	if screenAllowFocus(screenTestFocusWidget("nofocus", false)) {
		t.Error("screenAllowFocus(non-focusable widget) = true")
	}
	if screenAllowFocus(nil) {
		t.Error("screenAllowFocus(nil) = true")
	}
	configNode := &screenTestFocusConfigNode{allowFocus: true, allowFocusChildren: true, focusable: true, allowMaximize: true, focusOnClick: true, allowSelect: true, allowVerticalScroll: true, visible: true}
	if !screenAllowFocus(configNode) {
		t.Error("screenAllowFocus(config node) = false")
	}
	configNode.allowFocus = false
	if screenAllowFocus(configNode) {
		t.Error("screenAllowFocus(config node false) = true")
	}

	// Allow focus children.
	childrenParent := NewWidget()
	childrenParent.CanFocusChildren = true
	if !screenAllowFocusChildren(childrenParent) {
		t.Error("screenAllowFocusChildren(true) = false")
	}
	childrenParent.CanFocusChildren = false
	if screenAllowFocusChildren(childrenParent) {
		t.Error("screenAllowFocusChildren(false) = true")
	}
	if !screenAllowFocusChildren(configNode) {
		t.Error("screenAllowFocusChildren(config node) = false")
	}
	if !screenAllowFocusChildren(nil) {
		t.Error("screenAllowFocusChildren(nil) should default to true")
	}
	if !screenAllowFocusChildren(struct{}{}) {
		t.Error("screenAllowFocusChildren(non-widget) should default to true")
	}

	// Focusable fallback logic (no Focusable method).
	fallback := &screenTestFocusableFallbackNode{allowFocus: true, visible: true}
	if !screenFocusable(fallback) {
		t.Error("screenFocusable(fallback) = false, want true")
	}
	fallback.loading = true
	if screenFocusable(fallback) {
		t.Error("screenFocusable(loading) = true, want false")
	}
	fallback.loading = false
	fallback.allowFocus = false
	if screenFocusable(fallback) {
		t.Error("screenFocusable(allowFocus=false) = true, want false")
	}
	fallback.allowFocus = true
	fallback.visible = false
	if screenFocusable(fallback) {
		t.Error("screenFocusable(visible=false) = true, want false")
	}
	if screenFocusable(nil) {
		t.Error("screenFocusable(nil) = true")
	}

	// Focusable widgets honour loading and disabled ancestors.
	child := screenTestFocusWidget("child", true)
	parent := NewWidget(WithID("parent"))
	screenTestAddChildren(t, parent, child)
	if !screenFocusable(child) {
		t.Error("child should be focusable")
	}
	child.SetLoading(true)
	if screenFocusable(child) {
		t.Error("loading child should not be focusable")
	}
	child.SetLoading(false)
	parent.SetDisabled(true)
	if !screenSelfOrAncestorsDisabled(child) {
		t.Error("screenSelfOrAncestorsDisabled(child) = false with disabled parent")
	}
	if screenFocusable(child) {
		t.Error("child of disabled parent should not be focusable")
	}
	parent.SetDisabled(false)
	if screenSelfOrAncestorsDisabled(child) {
		t.Error("screenSelfOrAncestorsDisabled(child) = true after enabling parent")
	}
	if !screenFocusable(child) {
		t.Error("child should be focusable again")
	}
	if screenSelfOrAncestorsDisabled(nil) {
		t.Error("screenSelfOrAncestorsDisabled(nil) = true")
	}

	// CheckDisabled.
	if screenCheckDisabled(plain) {
		t.Error("plain widget should not be disabled")
	}
	disabledWidget := screenTestFocusWidget("disabled", true)
	disabledWidget.SetDisabled(true)
	if !screenCheckDisabled(disabledWidget) {
		t.Error("disabled widget CheckDisabled = false")
	}
	loadingWidget := screenTestFocusWidget("loading", true)
	loadingWidget.SetLoading(true)
	if !screenCheckDisabled(loadingWidget) {
		t.Error("loading widget CheckDisabled = false")
	}
	disabledNode := &screenTestFocusConfigNode{disabled: true}
	if !screenCheckDisabled(disabledNode) {
		t.Error("disabled config node CheckDisabled = false")
	}
	loadingNode := &screenTestFocusConfigNode{loading: true}
	if !screenCheckDisabled(loadingNode) {
		t.Error("loading config node CheckDisabled = false")
	}
	if screenCheckDisabled(nil) {
		t.Error("screenCheckDisabled(nil) = true")
	}

	// AllowMaximize.
	maximizeWidget := screenTestFocusWidget("max", true)
	if !screenAllowMaximize(maximizeWidget) {
		t.Error("focusable widget AllowMaximize = false")
	}
	if screenAllowMaximize(screenTestFocusWidget("nomax", false)) {
		t.Error("non-focusable widget AllowMaximize = true")
	}
	if !screenAllowMaximize(configNode) {
		t.Error("config node AllowMaximize = false")
	}
	if screenAllowMaximize(nil) {
		t.Error("screenAllowMaximize(nil) = true")
	}

	// FocusOnClick.
	if !screenFocusOnClick(plain) {
		t.Error("widget FocusOnClick default = false")
	}
	if !screenFocusOnClick(configNode) {
		t.Error("config node FocusOnClick = false")
	}
	clickNode := &screenTestFocusConfigNode{focusOnClick: false}
	if screenFocusOnClick(clickNode) {
		t.Error("config node FocusOnClick(false) = true")
	}
	if !screenFocusOnClick(nil) {
		t.Error("screenFocusOnClick(nil) should default to true")
	}

	// AllowSelect.
	if !screenAllowSelectWidget(plain) {
		t.Error("widget AllowSelect default = false")
	}
	selectNode := &screenTestFocusConfigNode{allowSelect: false}
	if screenAllowSelectWidget(selectNode) {
		t.Error("config node AllowSelect(false) = true")
	}
	if !screenAllowSelectWidget(nil) {
		t.Error("screenAllowSelectWidget(nil) should default to true")
	}

	// VisibleSiblings.
	screen := newScreenTestScreen()
	a := screenTestFocusWidget("a", true)
	b := screenTestFocusWidget("b", true)
	c := screenTestFocusWidget("c", true)
	screenTestAddChildren(t, screen, a, b, c)
	b.SetDisplay(false)
	siblings := screenVisibleSiblings(c)
	if len(siblings) != 1 || !screenSameWidget(siblings[0], a) {
		t.Errorf("screenVisibleSiblings(c) = %v, want [a]", siblings)
	}
	siblingsNode := &screenTestVisibleSiblingsNode{siblings: []any{a, b}}
	if got := screenVisibleSiblings(siblingsNode); len(got) != 2 || !screenSameWidget(got[0], a) || !screenSameWidget(got[1], b) {
		t.Errorf("screenVisibleSiblings(node) = %v", got)
	}
	if got := screenVisibleSiblings(NewWidget()); len(got) != 0 {
		t.Errorf("screenVisibleSiblings(parentless widget) = %v, want empty", got)
	}

	// Focus-within style.
	if !screenHasFocusWithinStyle(&screenTestFocusWithinNode{within: true}) {
		t.Error("screenHasFocusWithinStyle(true node) = false")
	}
	if screenHasFocusWithinStyle(&screenTestFocusWithinNode{within: false}) {
		t.Error("screenHasFocusWithinStyle(false node) = true")
	}
	if screenHasFocusWithinStyle(plain) {
		t.Error("plain widget HasFocusWithinStyle = true")
	}
	if screenHasFocusWithinStyle(nil) {
		t.Error("screenHasFocusWithinStyle(nil) = true")
	}
}

type screenTestRegionWidget struct {
	Widget
	region txgeom.Region
}

func (w *screenTestRegionWidget) Region() txgeom.Region                  { return w.region }
func (w *screenTestRegionWidget) ScrollableContentRegion() txgeom.Region { return w.region }

type screenTestRefreshRegionsWidget struct {
	Widget
	regions []txgeom.Region
}

func (w *screenTestRefreshRegionsWidget) RefreshRegions(regions []txgeom.Region) {
	w.regions = regions
}

func TestScreenArrangeAndMaximizeWidgets(t *testing.T) {
	screen := newScreenTestScreen()
	plain := screenTestFocusWidget("plain", false)
	focusable := screenTestFocusWidget("focusable", true)
	footer := screenTestFocusWidget("footer", false)
	system := screenTestFocusWidget("system", false)
	_ = system.AddClass("-textual-system")
	screenTestAddChildren(t, screen, plain, focusable, footer, system)

	result, err := screen.Arrange(txgeom.Size{Width: 20, Height: 10}, false)
	if err != nil {
		t.Fatalf("Arrange error = %v", err)
	}
	if len(result.Widgets) != 4 {
		t.Errorf("Arrange widgets = %d, want 4", len(result.Widgets))
	}

	// The second call hits the arrangement cache.
	if cached, arrErr := screen.Arrange(txgeom.Size{Width: 20, Height: 10}, false); arrErr != nil || len(cached.Widgets) != 4 {
		t.Errorf("cached Arrange = %d widgets, %v", len(cached.Widgets), arrErr)
	}

	screen.Maximize(focusable)
	selector := "#footer"
	screen.AllowInMaximizedView = &selector
	result, err = screen.Arrange(txgeom.Size{Width: 20, Height: 10}, false)
	if err != nil {
		t.Fatalf("maximized Arrange error = %v", err)
	}
	if len(result.Widgets) != 3 {
		t.Errorf("maximized Arrange widgets = %d, want 3", len(result.Widgets))
	}
	for _, widget := range []any{focusable, footer, system} {
		if _, ok := result.Widgets[widget]; !ok {
			t.Errorf("maximized Arrange missing %v", widget)
		}
	}
	if _, ok := result.Widgets[plain]; ok {
		t.Error("maximized Arrange should not include plain")
	}
}

func TestScreenCanViewPartialHelpers(t *testing.T) {
	root := newScreenTestScreen()
	child := screenTestFocusWidget("child", true)
	screenTestAddChildren(t, root, child)

	if !screenWidgetCanViewEntire(root, root, nil) {
		t.Error("screenWidgetCanViewEntire(root, root) = false")
	}
	if !screenWidgetCanViewPartial(root, root, nil) {
		t.Error("screenWidgetCanViewPartial(root, root) = false")
	}
	hidden := screenTestFocusWidget("hidden", true)
	hidden.SetDisplay(false)
	if screenWidgetCanViewPartial(root, hidden, nil) {
		t.Error("screenWidgetCanViewPartial(hidden) = true")
	}

	// Without a screen in the ancestor chain the containment loop runs.
	parent := &screenTestRegionWidget{region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}}
	parent.Init(parent, WithID("parent"))
	visibleChild := &screenTestRegionWidget{region: txgeom.Region{X: 1, Y: 1, Width: 2, Height: 2}}
	visibleChild.Init(visibleChild, WithID("visible"))
	screenTestAddChildren(t, parent, visibleChild)
	if !screenWidgetCanViewEntire(parent, visibleChild, nil) {
		t.Error("screenWidgetCanViewEntire(parent, child) = false")
	}
	if !screenWidgetCanViewPartial(parent, visibleChild, nil) {
		t.Error("screenWidgetCanViewPartial(parent, child) = false")
	}
	if !screenWidgetCanViewPartial(parent, parent, nil) {
		t.Error("screenWidgetCanViewPartial(parent, parent) = false")
	}
	visibleChild.SetDisplay(false)
	if screenWidgetCanViewPartial(parent, visibleChild, nil) {
		t.Error("screenWidgetCanViewPartial(hidden child) = true")
	}
}

func TestScreenRefreshRegionsHelper(t *testing.T) {
	regions := []txgeom.Region{{X: 1, Y: 2, Width: 3, Height: 4}}
	widget := &screenTestRefreshRegionsWidget{}
	widget.Init(widget, WithID("refresh"))
	screenRefreshRegions(widget, regions)
	if !reflect.DeepEqual(widget.regions, regions) {
		t.Errorf("RefreshRegions regions = %v, want %v", widget.regions, regions)
	}
	// Widgets without RefreshRegions use Widget.Refresh.
	screenRefreshRegions(screenTestFocusWidget("plain", true), regions)
	// Non-widgets without either method are ignored.
	screenRefreshRegions(struct{}{}, regions)
	screenRefreshRegions(nil, regions)

	screen := newScreenTestScreen()
	screen.addDirtyRegions(nil)
	if len(screen.dirtyRegions) != 0 {
		t.Errorf("dirtyRegions after nil = %v", screen.dirtyRegions)
	}
	screen.addDirtyRegions(regions)
	if _, ok := screen.dirtyRegions[regions[0]]; !ok {
		t.Errorf("dirtyRegions = %v, want %v", screen.dirtyRegions, regions[0])
	}
}

type screenTestResizedScreen struct {
	Screen
	resized []txgeom.Size
}

func (s *screenTestResizedScreen) ScreenResized(size txgeom.Size) {
	s.resized = append(s.resized, size)
}

type screenTestKeymapApp struct {
	keymap txbinding.Keymap
}

func (a *screenTestKeymapApp) Keymap() txbinding.Keymap { return a.keymap }

type screenTestPopHost struct {
	await *AwaitComplete
	err   error
}

func (a *screenTestPopHost) PopScreen() (*AwaitComplete, error) { return a.await, a.err }

type screenTestPopToHost struct {
	popped any
	err    error
}

func (a *screenTestPopToHost) PopToScreen(screen any) error {
	a.popped = screen
	return a.err
}

type screenTestInlineDriver struct {
	inline bool
}

func (d *screenTestInlineDriver) IsInline() bool { return d.inline }

type screenTestDriverInlineApp struct {
	driver any
}

func (a *screenTestDriverInlineApp) Driver() any { return a.driver }

type screenTestSizeUpdatedNode struct {
	size          txgeom.Size
	virtualSize   txgeom.Size
	containerSize txgeom.Size
}

func (n *screenTestSizeUpdatedNode) SizeUpdated(size, virtualSize, containerSize txgeom.Size) bool {
	n.size = size
	n.virtualSize = virtualSize
	n.containerSize = containerSize
	return true
}

type screenTestPreviousInlineHost struct {
	previous int
}

func (a *screenTestPreviousInlineHost) PreviousInlineHeight() int          { return a.previous }
func (a *screenTestPreviousInlineHost) SetPreviousInlineHeight(height int) { a.previous = height }

type screenTestVirtualRegionNode struct {
	region txgeom.Region
}

func (n *screenTestVirtualRegionNode) VirtualRegion() txgeom.Region { return n.region }

type screenTestSortKeySingle struct {
	Widget
}

func (w *screenTestSortKeySingle) FocusSortKey() int { return 9 }

type screenTestSiblingNode struct {
	parent  any
	display bool
	visible bool
}

func (n *screenTestSiblingNode) Parent() any   { return n.parent }
func (n *screenTestSiblingNode) Display() bool { return n.display }
func (n *screenTestSiblingNode) Visible() bool { return n.visible }

type screenTestChildrenNode struct {
	children []any
}

func (n *screenTestChildrenNode) DisplayedChildren() []any {
	displayed := make([]any, 0, len(n.children))
	for _, child := range n.children {
		if layoutWidgetDisplay(child) {
			displayed = append(displayed, child)
		}
	}
	return displayed
}

func TestScreenCompositorRefreshAndBackgroundResize(t *testing.T) {
	screen := newScreenTestScreen()
	host := &screenTestHostApp{screen: screen}
	screen.SetApp(host)
	host.screen = screen

	// Non-inline active screen.
	screen.compositorRefresh()
	if host.displayScreen != screen {
		t.Errorf("displayScreen = %v, want screen", host.displayScreen)
	}
	if host.updateMouseOverScreen != screen {
		t.Errorf("updateMouseOverScreen = %v, want screen", host.updateMouseOverScreen)
	}

	// Inline active screen records the inline height.
	host.isInline = true
	host.inlineHeight = 5
	screen.compositorRefresh()
	if host.previousInlineHeight == nil || *host.previousInlineHeight != 5 {
		t.Errorf("previousInlineHeight = %v, want 5", host.previousInlineHeight)
	}
	host.inlineHeight = 3
	screen.compositorRefresh()
	if host.previousInlineHeight == nil || *host.previousInlineHeight != 3 {
		t.Errorf("previousInlineHeight after shrink = %v, want 3", host.previousInlineHeight)
	}

	// Background screen refresh (inline).
	background := newScreenTestScreen()
	host.screen = background
	host.backgroundScreens = []any{screen}
	adapter, ok := screen.compositor.(*screenCompositorAdapter)
	if !ok {
		t.Fatalf("compositor type = %T, want *screenCompositorAdapter", screen.compositor)
	}
	region := txgeom.Region{X: 0, Y: 0, Width: 2, Height: 1}
	adapter.dirtyRegions = map[txgeom.Region]struct{}{region: {}}
	screen.compositorRefresh()
	if _, dirty := adapter.dirtyRegions[region]; dirty {
		t.Error("inline background refresh should clear compositor dirty regions")
	}
	if _, dirty := screen.dirtyRegions[region]; dirty {
		t.Error("inline background refresh should not add screen dirty regions")
	}

	// Background screen refresh (non-inline).
	host.isInline = false
	adapter.dirtyRegions = map[txgeom.Region]struct{}{region: {}}
	screen.compositorRefresh()
	if _, dirty := screen.dirtyRegions[region]; !dirty {
		t.Errorf("non-inline background dirtyRegions = %v, want %v", screen.dirtyRegions, region)
	}
	if _, dirty := adapter.dirtyRegions[region]; dirty {
		t.Error("non-inline background refresh should clear compositor dirty regions")
	}
	if !screen.repaintRequired {
		t.Error("non-inline background refresh should set repaintRequired")
	}
}

func TestScreenBackgroundResizeAndBreakpoints(t *testing.T) {
	screen := newScreenTestScreen()
	background := &screenTestResizedScreen{}
	background.Init(background)
	host := &screenTestHostApp{
		screen:                screen,
		backgroundScreens:     []any{background},
		horizontalBreakpoints: []ScreenBreakpoint{{Dimension: 50, ClassName: "small"}},
	}
	screen.SetApp(host)
	host.screen = screen

	event := NewResize(txgeom.Size{Width: 60, Height: 20}, txgeom.Size{Width: 60, Height: 20}, nil, nil)
	screen.OnResize(event)
	if !event.Stopped() {
		t.Error("Resize event should be stopped")
	}
	if len(background.resized) != 1 || background.resized[0] != (txgeom.Size{Width: 60, Height: 20}) {
		t.Errorf("background resized = %v", background.resized)
	}
	if !screen.HasClass("small") {
		t.Errorf("screen missing app breakpoint class small: %v", screen.Classes())
	}

	screenCallScreenResized(nil, txgeom.Size{})
	screenCallScreenResized(newScreenTestScreen(), txgeom.Size{Width: 10, Height: 5})
}

func TestScreenAppKeymapAndPopHelpers(t *testing.T) {
	if got := screenAppKeymap(&screenTestKeymapApp{keymap: txbinding.Keymap{"a": "b"}}); !reflect.DeepEqual(got, txbinding.Keymap{"a": "b"}) {
		t.Errorf("screenAppKeymap(map) = %v", got)
	}
	if got := screenAppKeymap(&screenTestKeymapApp{}); got != nil {
		t.Errorf("screenAppKeymap(nil) = %v, want nil", got)
	}

	await := NewAwaitComplete(func() error { return nil })
	popHost := &screenTestPopHost{await: await}
	if got := screenAppPopScreen(popHost); got != await {
		t.Errorf("screenAppPopScreen(await) = %v, want %v", got, await)
	}
	popHost.err = errors.New("pop failed")
	if err := screenAppPopScreen(popHost).Await(); err == nil || err.Error() != "pop failed" {
		t.Errorf("screenAppPopScreen(error).Await() = %v", err)
	}
	popHost.err = nil
	popHost.await = nil
	if err := screenAppPopScreen(popHost).Await(); err != nil {
		t.Errorf("screenAppPopScreen(nil await).Await() = %v", err)
	}
	if got := screenAppPopScreen(struct{}{}); got == nil || got.Await() != nil {
		t.Errorf("screenAppPopScreen(no method) = %v", got)
	}
	if got := screenAppPopScreen(nil); got == nil || got.Await() != nil {
		t.Errorf("screenAppPopScreen(nil) = %v", got)
	}

	screen := newScreenTestScreen()
	popTo := &screenTestPopToHost{}
	if err := screenAppPopToScreen(popTo, screen); err != nil || !screenSameWidget(popTo.popped, screen) {
		t.Errorf("screenAppPopToScreen = %v, popped %v", err, popTo.popped)
	}
	popTo.err = errors.New("popto failed")
	if err := screenAppPopToScreen(popTo, screen); err == nil || err.Error() != "popto failed" {
		t.Errorf("screenAppPopToScreen error = %v", err)
	}
	if err := screenAppPopToScreen(struct{}{}, screen); err != nil {
		t.Errorf("screenAppPopToScreen(no method) = %v", err)
	}
	if err := screenAppPopToScreen(nil, screen); err != nil {
		t.Errorf("screenAppPopToScreen(nil) = %v", err)
	}
}

func TestScreenSizeUpdatedAndPreviousInline(t *testing.T) {
	widget := NewWidget()
	if !screenSizeUpdated(widget, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 20}, txgeom.Size{Width: 10, Height: 5}, true) {
		t.Error("first screenSizeUpdated(widget) = false, want true")
	}
	if screenSizeUpdated(widget, txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 20}, txgeom.Size{Width: 10, Height: 5}, true) {
		t.Error("unchanged screenSizeUpdated(widget) = true, want false")
	}
	custom := &screenTestSizeUpdatedNode{}
	if !screenSizeUpdated(custom, txgeom.Size{Width: 4, Height: 3}, txgeom.Size{Width: 4, Height: 9}, txgeom.Size{Width: 4, Height: 3}, false) {
		t.Error("screenSizeUpdated(3-arg node) = false, want true")
	}
	if custom.size != (txgeom.Size{Width: 4, Height: 3}) || custom.virtualSize != (txgeom.Size{Width: 4, Height: 9}) || custom.containerSize != (txgeom.Size{Width: 4, Height: 3}) {
		t.Errorf("size updated node = %+v", custom)
	}
	if screenSizeUpdated(struct{}{}, txgeom.Size{}, txgeom.Size{}, txgeom.Size{}, true) {
		t.Error("screenSizeUpdated(struct) = true, want false")
	}
	if screenSizeUpdated(nil, txgeom.Size{}, txgeom.Size{}, txgeom.Size{}, true) {
		t.Error("screenSizeUpdated(nil) = true, want false")
	}

	previousHost := &screenTestPreviousInlineHost{}
	if value, ok := screenAppPreviousInlineHeight(previousHost); value != 0 || !ok {
		t.Errorf("previous inline initial = %d, %v; want 0, true", value, ok)
	}
	screenAppSetPreviousInlineHeight(previousHost, 8)
	if previousHost.previous != 8 {
		t.Errorf("SetPreviousInlineHeight method = %d, want 8", previousHost.previous)
	}
	if value, ok := screenAppPreviousInlineHeight(previousHost); value != 8 || !ok {
		t.Errorf("previous inline method value = %d, %v; want 8, true", value, ok)
	}

	if !screenAppIsInline(&screenTestDriverInlineApp{driver: &screenTestInlineDriver{inline: true}}) {
		t.Error("screenAppIsInline(driver inline) = false")
	}
	if screenAppIsInline(&screenTestDriverInlineApp{driver: &screenTestInlineDriver{inline: false}}) {
		t.Error("screenAppIsInline(driver not inline) = true")
	}
	if screenAppIsInline(&screenTestDriverInlineApp{}) {
		t.Error("screenAppIsInline(nil driver) = true")
	}
}

func TestScreenFocusSortKeyFallbacksAndVisibleSiblings(t *testing.T) {
	virtual := &screenTestVirtualRegionNode{region: txgeom.Region{X: 3, Y: 4, Width: 1, Height: 1}}
	if y, x := screenFocusSortKey(virtual); y != 4 || x != 3 {
		t.Errorf("screenFocusSortKey(virtual region) = %d, %d; want 4, 3", y, x)
	}
	if y, x := screenFocusSortKey(struct{}{}); y != 0 || x != 0 {
		t.Errorf("screenFocusSortKey(struct) = %d, %d; want 0, 0", y, x)
	}
	single := &screenTestSortKeySingle{}
	single.Init(single)
	_, _ = screenFocusSortKey(single)

	parentNode := &screenTestChildrenNode{}
	a := &screenTestSiblingNode{parent: parentNode, display: true, visible: true}
	b := &screenTestSiblingNode{parent: parentNode, display: true, visible: true}
	c := &screenTestSiblingNode{parent: parentNode, display: true, visible: true}
	parentNode.children = []any{a, b, c}
	got := screenVisibleSiblings(c)
	if len(got) != 2 || got[0] != any(a) || got[1] != any(b) {
		t.Errorf("screenVisibleSiblings(fallback) = %v, want [a b]", got)
	}
	b.display = false
	if got := screenVisibleSiblings(c); len(got) != 1 || got[0] != any(a) {
		t.Errorf("screenVisibleSiblings(hidden display) = %v, want [a]", got)
	}
	b.display = true
	b.visible = false
	if got := screenVisibleSiblings(c); len(got) != 1 || got[0] != any(a) {
		t.Errorf("screenVisibleSiblings(hidden visible) = %v, want [a]", got)
	}
	if got := screenVisibleSiblings(&screenTestSiblingNode{}); got != nil {
		t.Errorf("screenVisibleSiblings(parentless) = %v, want nil", got)
	}
}

func TestScreenRefreshLayout(t *testing.T) {
	screen := newScreenTestScreen()
	screen.RefreshLayout(txgeom.Size{Width: 20, Height: 10})
	screen.RefreshLayoutScroll(txgeom.Size{Width: 20, Height: 10}, false)
	screen.RefreshLayoutScroll(txgeom.Size{Width: 20, Height: 10}, true)
	if screen.updateTimer != nil {
		screen.updateTimer.Stop()
		screen.updateTimer = nil
	}

	zero := newScreenTestScreen()
	zero.RefreshLayout(txgeom.Size{})
	if zero.updateTimer != nil {
		t.Error("zero-size RefreshLayout should not create an update timer")
	}
}

// screenTestCompositor is a controllable screenCompositor for geometry and
// event tests.
type screenTestCompositor struct {
	layers []screenLayer

	widgetAt  map[[2]int]any
	regionAt  map[[2]int]txgeom.Region
	widgetsAt map[[2]int][]WidgetRegion
	styleAt   map[[2]int]richstyle.Style
	offsetAt  map[[2]int]*txgeom.Offset
	offsets   map[any]txgeom.Offset
	find      map[any]txgeom.MapGeometry
	findErr   error
	visible   map[any]struct{}
	dirty     []txgeom.Region

	reflowResult     screenReflowResult
	reflowErr        error
	reflowVisible    map[any]struct{}
	reflowVisibleErr error

	renderUpdate any
	renderInline any
	inlineSize   txgeom.Size
	inlineStack  []any
	inlineClear  bool
	updateCalled map[any]struct{}
	cleared      bool
}

func newScreenTestCompositor() *screenTestCompositor {
	return &screenTestCompositor{}
}

func (c *screenTestCompositor) Clear() { c.cleared = true }

func (c *screenTestCompositor) UpdateWidgets(widgets map[any]struct{}) { c.updateCalled = widgets }

func (c *screenTestCompositor) Reflow(parent any, size txgeom.Size) (screenReflowResult, error) {
	return c.reflowResult, c.reflowErr
}

func (c *screenTestCompositor) ReflowVisible(parent any, size txgeom.Size) (map[any]struct{}, error) {
	return c.reflowVisible, c.reflowVisibleErr
}

func (c *screenTestCompositor) Layers() []screenLayer { return c.layers }

func (c *screenTestCompositor) GetOffset(widget any) txgeom.Offset { return c.offsets[widget] }

func (c *screenTestCompositor) GetWidgetAt(x, y int) (any, txgeom.Region, error) {
	key := [2]int{x, y}
	if widget, ok := c.widgetAt[key]; ok {
		return widget, c.regionAt[key], nil
	}
	return nil, txgeom.Region{}, txtexterrors.NewNoWidget("fake: no widget")
}

func (c *screenTestCompositor) GetWidgetsAt(x, y int) []WidgetRegion {
	return c.widgetsAt[[2]int{x, y}]
}

func (c *screenTestCompositor) GetStyleAt(x, y int) richstyle.Style {
	if style, ok := c.styleAt[[2]int{x, y}]; ok {
		return style
	}
	return richstyle.NullStyle()
}

func (c *screenTestCompositor) GetWidgetAndOffsetAt(x, y int) (any, *txgeom.Offset) {
	key := [2]int{x, y}
	widget, ok := c.widgetAt[key]
	if !ok {
		return nil, nil
	}
	return widget, c.offsetAt[key]
}

func (c *screenTestCompositor) FindWidget(widget any) (txgeom.MapGeometry, error) {
	if c.findErr != nil {
		return txgeom.MapGeometry{}, c.findErr
	}
	if geometry, ok := c.find[widget]; ok {
		return geometry, nil
	}
	return txgeom.MapGeometry{}, txtexterrors.NewNoWidget("fake: widget not found")
}

func (c *screenTestCompositor) Contains(widget any) bool {
	_, ok := c.find[widget]
	return ok
}

func (c *screenTestCompositor) VisibleWidgets() map[any]struct{} { return c.visible }

func (c *screenTestCompositor) DirtyRegions() []txgeom.Region { return c.dirty }

func (c *screenTestCompositor) ClearDirtyRegions() { c.dirty = nil }

func (c *screenTestCompositor) RenderUpdate(screenStack []any) any { return c.renderUpdate }

func (c *screenTestCompositor) RenderInline(size txgeom.Size, screenStack []any, clearScreen bool) any {
	c.inlineSize = size
	c.inlineStack = screenStack
	c.inlineClear = clearScreen
	return c.renderInline
}

func TestScreenFakeCompositorGeometry(t *testing.T) {
	screen := newScreenTestScreen()
	fake := newScreenTestCompositor()
	screen.compositor = fake

	widget := screenTestFocusWidget("w", true)
	other := screenTestFocusWidget("other", true)
	noFocus := screenTestFocusWidget("nofocus", false)
	system := screenTestFocusWidget("system", false)
	_ = system.AddClass("-textual-system")
	loading := screenTestFocusWidget("loading", true)
	loading.SetLoading(true)
	screenTestAddChildren(t, screen, widget, other, noFocus, system, loading)

	region := txgeom.Region{X: 1, Y: 2, Width: 5, Height: 6}
	fake.widgetAt = map[[2]int]any{
		{1, 2}: widget,
		{3, 4}: noFocus,
		{5, 6}: system,
		{7, 8}: loading,
	}
	fake.regionAt = map[[2]int]txgeom.Region{{1, 2}: region}
	style := richstyle.NewStyle(richstyle.WithBold(true))
	fake.styleAt = map[[2]int]richstyle.Style{{1, 2}: style}
	offset := txgeom.Offset{X: 2, Y: 1}
	fake.offsetAt = map[[2]int]*txgeom.Offset{{1, 2}: &offset}
	fake.offsets = map[any]txgeom.Offset{widget: {X: 7, Y: 8}}
	fake.find = map[any]txgeom.MapGeometry{
		widget: {Region: region},
		screen: {Region: txgeom.Region{X: 0, Y: 0, Width: 20, Height: 10}},
	}
	fake.visible = map[any]struct{}{widget: {}}

	if got := screen.GetOffset(widget); got != (txgeom.Offset{X: 7, Y: 8}) {
		t.Errorf("GetOffset(widget) = %v", got)
	}
	if got := screen.GetOffset(other); got != (txgeom.Offset{}) {
		t.Errorf("GetOffset(other) = %v, want zero", got)
	}
	gotWidget, gotRegion, err := screen.GetWidgetAt(1, 2)
	if err != nil || !screenSameWidget(gotWidget, widget) || gotRegion != region {
		t.Errorf("GetWidgetAt = %v, %v, %v", gotWidget, gotRegion, err)
	}
	if _, _, getErr := screen.GetWidgetAt(9, 9); getErr == nil {
		t.Error("GetWidgetAt missing expected error")
	}
	if got := screen.GetStyleAt(1, 2); !reflect.DeepEqual(got, style) {
		t.Errorf("GetStyleAt = %#v, want %#v", got, style)
	}
	if got := screen.GetStyleAt(9, 9); !reflect.DeepEqual(got, richstyle.NullStyle()) {
		t.Errorf("GetStyleAt missing = %#v, want null style", got)
	}
	gotWidget, gotOffset := screen.GetWidgetAndOffsetAt(1, 2)
	if !screenSameWidget(gotWidget, widget) || gotOffset == nil || *gotOffset != offset {
		t.Errorf("GetWidgetAndOffsetAt = %v, %v", gotWidget, gotOffset)
	}
	if w, o := screen.GetWidgetAndOffsetAt(9, 9); w != nil || o != nil {
		t.Errorf("GetWidgetAndOffsetAt missing = %v, %v", w, o)
	}
	geometry, err := screen.FindWidget(widget)
	if err != nil || geometry.Region != region {
		t.Errorf("FindWidget = %+v, %v", geometry, err)
	}
	if _, findErr := screen.FindWidget(other); findErr == nil {
		t.Error("FindWidget(other) expected error")
	}
	fake.findErr = errors.New("find failed")
	if _, findErr := screen.FindWidget(widget); findErr == nil {
		t.Error("FindWidget with findErr expected error")
	}
	fake.findErr = nil
	if !fake.Contains(widget) {
		t.Error("fake.Contains(widget) = false")
	}
	if fake.Contains(other) {
		t.Error("fake.Contains(other) = true")
	}

	// GetWidgetsAt and GetHoverWidgetsAt.
	widgetsRegion := WidgetRegion{Widget: widget, Region: region}
	otherRegion := WidgetRegion{Widget: other, Region: txgeom.Region{X: 3, Y: 4, Width: 2, Height: 2}}
	fake.widgetsAt = map[[2]int][]WidgetRegion{
		{1, 2}: {widgetsRegion, otherRegion},
		{3, 4}: {widgetsRegion, {Widget: noFocus, Region: region}},
		{5, 6}: {otherRegion, widgetsRegion},
	}
	if got := screen.GetWidgetsAt(1, 2); len(got) != 2 {
		t.Errorf("GetWidgetsAt = %v", got)
	}
	if _, hoverErr := screen.GetHoverWidgetsAt(9, 9); hoverErr == nil {
		t.Error("GetHoverWidgetsAt missing expected error")
	}
	hover, err := screen.GetHoverWidgetsAt(1, 2)
	if err != nil || hover == nil || !screenSameWidget(hover.MouseOver.Widget, widget) || hover.HoverOver != nil {
		t.Errorf("GetHoverWidgetsAt no hover = %+v, %v", hover, err)
	}
	other.hasHoverStyle = true
	hover, err = screen.GetHoverWidgetsAt(1, 2)
	if err != nil || hover == nil || hover.HoverOver == nil || !screenSameWidget(hover.HoverOver.Widget, other) {
		t.Errorf("GetHoverWidgetsAt second hover = %+v, %v", hover, err)
	}
	hover, err = screen.GetHoverWidgetsAt(5, 6)
	if err != nil || hover == nil || hover.HoverOver == nil || !screenSameWidget(hover.HoverOver.Widget, other) {
		t.Errorf("GetHoverWidgetsAt top hover = %+v, %v", hover, err)
	}
	other.hasHoverStyle = false
	hover, err = screen.GetHoverWidgetsAt(3, 4)
	if err != nil || hover == nil || hover.HoverOver != nil {
		t.Errorf("GetHoverWidgetsAt no hover anywhere = %+v, %v", hover, err)
	}

	// GetFocusableWidgetAt.
	if got := screen.GetFocusableWidgetAt(1, 2); !screenSameWidget(got, widget) {
		t.Errorf("GetFocusableWidgetAt(focusable) = %v", got)
	}
	if got := screen.GetFocusableWidgetAt(3, 4); got != nil {
		t.Errorf("GetFocusableWidgetAt(non-focusable) = %v, want nil", got)
	}
	if got := screen.GetFocusableWidgetAt(5, 6); got != nil {
		t.Errorf("GetFocusableWidgetAt(system) = %v, want nil", got)
	}
	if got := screen.GetFocusableWidgetAt(7, 8); got != nil {
		t.Errorf("GetFocusableWidgetAt(loading) = %v, want nil", got)
	}
	if got := screen.GetFocusableWidgetAt(9, 9); got != nil {
		t.Errorf("GetFocusableWidgetAt(missing) = %v, want nil", got)
	}

	// CanViewEntire / CanViewPartial return false for widgets that are not in
	// the compositor's visible set.
	fake.visible = map[any]struct{}{}
	if screen.CanViewEntire(widget) || screen.CanViewPartial(widget) {
		t.Error("CanView* should be false for invisible widget")
	}
}

func TestScreenForwardEventMouseWithCompositor(t *testing.T) {
	screen := newScreenTestScreen()
	fake := newScreenTestCompositor()
	screen.compositor = fake
	host := &screenTestHostApp{screen: screen, allowSelect: true}
	screen.SetApp(host)
	host.screen = screen

	widget := screenTestFocusWidget("widget", true)
	other := screenTestFocusWidget("other", true)
	screenTestAddChildren(t, screen, widget, other)

	region := txgeom.Region{X: 2, Y: 3, Width: 5, Height: 5}
	otherRegion := txgeom.Region{X: 4, Y: 5, Width: 2, Height: 2}
	fake.widgetAt = map[[2]int]any{{2, 3}: widget, {4, 5}: other}
	fake.regionAt = map[[2]int]txgeom.Region{{2, 3}: region, {4, 5}: otherRegion}
	offset := txgeom.Offset{X: 1, Y: 1}
	otherOffset := txgeom.Offset{X: 0, Y: 0}
	fake.offsetAt = map[[2]int]*txgeom.Offset{{2, 3}: &offset, {4, 5}: &otherOffset}
	fake.find = map[any]txgeom.MapGeometry{
		widget: {Region: region},
		other:  {Region: otherRegion},
		screen: {Region: txgeom.Region{X: 0, Y: 0, Width: 20, Height: 10}},
	}
	style := richstyle.NewStyle(richstyle.WithBold(true))
	fake.styleAt = map[[2]int]richstyle.Style{{2, 3}: style}
	fake.widgetsAt = map[[2]int][]WidgetRegion{
		{4, 5}: {{Widget: other, Region: otherRegion}},
		{6, 7}: {{Widget: screen, Region: txgeom.Region{X: 0, Y: 0, Width: 20, Height: 10}}},
	}

	sx, sy := float64(2), float64(3)
	mouseDown := NewMouseDown(widget, 2, 3, 0, 0, 1, false, false, false, &sx, &sy, nil)
	widgetBefore := widget.MessageQueueSize()
	screen.ForwardEvent(mouseDown)
	if !mouseDown.IsForwarded() {
		t.Error("MouseDown should be marked forwarded")
	}
	if screen.MouseDownOffset == nil || *screen.MouseDownOffset != (txgeom.Offset{X: 2, Y: 3}) {
		t.Errorf("MouseDownOffset = %v", screen.MouseDownOffset)
	}
	if screen.SelectState == nil {
		t.Fatal("MouseDown should create SelectState")
	}
	if !screenSameWidget(screen.SelectState.Start.ContentWidget, widget) {
		t.Errorf("SelectState ContentWidget = %v, want widget", screen.SelectState.Start.ContentWidget)
	}
	if screen.SelectState.Start.ContentOffset == nil || *screen.SelectState.Start.ContentOffset != offset {
		t.Errorf("SelectState ContentOffset = %v", screen.SelectState.Start.ContentOffset)
	}
	if !screenSameWidget(screen.Focused, widget) {
		t.Errorf("MouseDown focused %v, want widget", screen.Focused)
	}
	if widget.MessageQueueSize() <= widgetBefore {
		t.Error("MouseDown should forward the event to the widget")
	}
	if !reflect.DeepEqual(mouseDown.Style, style) {
		t.Errorf("MouseDown style = %#v, want %#v", mouseDown.Style, style)
	}

	// MouseMove while selecting.
	screen.Selecting = true
	sx4, sy4 := float64(4), float64(5)
	mouseMove := NewMouseMove(other, 4, 5, 0, 1, 0, false, false, false, &sx4, &sy4, nil)
	otherBefore := other.MessageQueueSize()
	screen.ForwardEvent(mouseMove)
	if !mouseMove.IsForwarded() {
		t.Error("MouseMove should be marked forwarded")
	}
	if !screenSameWidget(host.mouseOver, other) {
		t.Errorf("host.mouseOver = %v, want other", host.mouseOver)
	}
	if host.pointerShape != txcsstypes.PointerShapeText {
		t.Errorf("pointer shape while selecting = %q, want text", host.pointerShape)
	}
	if other.MessageQueueSize() <= otherBefore {
		t.Error("MouseMove should forward to widget under mouse")
	}
	if screen.SelectState != nil {
		t.Errorf("detached screen SelectState = %v, want nil after watchSelectState", screen.SelectState)
	}

	// MouseUp at the same offset clears the selection.
	screenBefore := screen.MessageQueueSize()
	widgetBefore = widget.MessageQueueSize()
	mouseUp := NewMouseUp(widget, 2, 3, 0, 0, 1, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(mouseUp)
	if screen.MouseDownOffset != nil {
		t.Errorf("MouseDownOffset after MouseUp = %v, want nil", screen.MouseDownOffset)
	}
	if screen.Selecting {
		t.Error("Selecting should be false after MouseUp")
	}
	if widget.MessageQueueSize() <= widgetBefore {
		t.Error("MouseUp should forward to the widget")
	}
	if screen.MessageQueueSize() <= screenBefore {
		t.Error("MouseUp should post TextSelected to the screen")
	}

	// Click and scroll events are forwarded to the widget under the mouse.
	widgetBefore = widget.MessageQueueSize()
	click := NewClick(widget, 2, 3, 0, 0, 1, false, false, false, &sx, &sy, nil, 1)
	screen.ForwardEvent(click)
	if !click.IsForwarded() || widget.MessageQueueSize() <= widgetBefore {
		t.Error("Click should be forwarded to the widget")
	}
	widgetBefore = widget.MessageQueueSize()
	scrollDown := NewMouseScrollDown(widget, 2, 3, 0, 1, 0, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(scrollDown)
	if !scrollDown.IsForwarded() || widget.MessageQueueSize() <= widgetBefore {
		t.Error("MouseScrollDown should be forwarded to the widget")
	}

	// MouseMove over the screen itself is posted to the screen.
	screenBefore = screen.MessageQueueSize()
	sx6, sy6 := float64(6), float64(7)
	moveToScreen := NewMouseMove(screen, 6, 7, 0, 0, 0, false, false, false, &sx6, &sy6, nil)
	screen.ForwardEvent(moveToScreen)
	if !moveToScreen.IsForwarded() {
		t.Error("MouseMove over screen should be marked forwarded")
	}
	if screen.MessageQueueSize() <= screenBefore {
		t.Error("MouseMove over screen should post to the screen")
	}

	// A captured widget receives mouse events and suppresses selection.
	host.mouseCaptured = other
	screen.SelectState = nil
	otherBefore = other.MessageQueueSize()
	mouseDown2 := NewMouseDown(widget, 2, 3, 0, 0, 1, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(mouseDown2)
	if screen.SelectState != nil {
		t.Error("captured MouseDown should not create SelectState")
	}
	if other.MessageQueueSize() <= otherBefore {
		t.Error("captured MouseDown should forward to the captured widget")
	}

	// A captured widget lookup error clears focus and does not forward.
	fake.findErr = errors.New("find failed")
	screen.SetFocus(widget)
	otherBefore = other.MessageQueueSize()
	mouseUp2 := NewMouseUp(widget, 2, 3, 0, 0, 1, false, false, false, &sx, &sy, nil)
	screen.ForwardEvent(mouseUp2)
	if screen.Focused != nil {
		t.Errorf("captured lookup error Focused = %v, want nil", screen.Focused)
	}
	if other.MessageQueueSize() != otherBefore {
		t.Error("captured lookup error should not forward the event")
	}
	fake.findErr = nil
	host.mouseCaptured = nil
}

func TestScreenHandleMouseMoveTooltipBranches(t *testing.T) {
	screen := newScreenTestScreen()
	fake := newScreenTestCompositor()
	screen.compositor = fake
	tooltip := &screenTestTooltipWidget{}
	tooltip.Init(tooltip, WithID("textual-tooltip"))
	widget := screenTestFocusWidget("widget", true)
	other := screenTestFocusWidget("other", true)
	screenTestAddChildren(t, screen, tooltip, widget, other)

	host := &screenTestHostApp{screen: screen, tooltipDelay: 10}
	screen.SetApp(host)
	host.screen = screen

	region := txgeom.Region{X: 1, Y: 2, Width: 3, Height: 3}
	fake.widgetAt = map[[2]int]any{{1, 2}: widget}
	fake.regionAt = map[[2]int]txgeom.Region{{1, 2}: region}
	fake.find = map[any]txgeom.MapGeometry{widget: {Region: region}, other: {Region: region}}
	fake.widgetsAt = map[[2]int][]WidgetRegion{
		{1, 2}: {{Widget: widget, Region: region}},
	}

	widget.SetTooltip("tip")
	screen.tooltipWidgetRef = widget
	screen.handleTooltipTimer(widget)
	if !screenDisplay(tooltip) {
		t.Fatal("tooltip should be displayed")
	}
	screen.tooltipTimer = screen.SetTimer(1.0, func() {})

	// Captured widget lookup failure hides the tooltip and clears mouse over.
	host.mouseCaptured = other
	fake.findErr = errors.New("find failed")
	sx, sy := float64(1), float64(2)
	move := NewMouseMove(other, 1, 2, 0, 0, 0, false, false, false, &sx, &sy, nil)
	screen.handleMouseMove(move)
	if host.mouseOver != nil {
		t.Errorf("mouseOver = %v, want nil", host.mouseOver)
	}
	if screenDisplay(tooltip) {
		t.Error("tooltip should be hidden after lookup error")
	}
	screen.tooltipTimer = nil
	fake.findErr = nil
	host.mouseCaptured = nil

	// Hovering a new widget starts the tooltip timer.
	screen.handleMouseMove(move)
	if screen.tooltipTimer == nil {
		t.Error("hover should start the tooltip timer")
	}
	if !screenSameWidget(screen.tooltipWidgetRef, widget) {
		t.Errorf("tooltipWidgetRef = %v, want widget", screen.tooltipWidgetRef)
	}
	if screen.tooltipTimer != nil {
		screen.tooltipTimer.Stop()
		screen.tooltipTimer = nil
	}

	// Re-hovering the same widget while the tooltip is displayed hides it.
	screen.handleTooltipTimer(widget)
	if !screenDisplay(tooltip) {
		t.Fatal("tooltip should be displayed again")
	}
	screen.handleMouseMove(move)
	if screenDisplay(tooltip) {
		t.Error("re-hovering the same widget should hide the tooltip")
	}

	// Hovering while hidden starts a new timer.
	screen.handleMouseMove(move)
	if screen.tooltipTimer == nil {
		t.Error("hover while hidden should start the tooltip timer")
	}
	if screen.tooltipTimer != nil {
		screen.tooltipTimer.Stop()
		screen.tooltipTimer = nil
	}

	// A captured widget receives the move even when not under the pointer.
	host.mouseCaptured = other
	screen.handleMouseMove(move)
	if !screenSameWidget(host.mouseOver, other) {
		t.Errorf("captured mouseOver = %v, want other", host.mouseOver)
	}
	if screen.tooltipTimer != nil {
		screen.tooltipTimer.Stop()
		screen.tooltipTimer = nil
	}
	host.mouseCaptured = nil

	// A hover-style widget under the cursor is reported to the app.
	other.hasHoverStyle = true
	fake.widgetsAt[[2]int{1, 2}] = []WidgetRegion{
		{Widget: widget, Region: region},
		{Widget: other, Region: region},
	}
	screen.handleMouseMove(move)
	if !screenSameWidget(host.mouseOver, widget) || !screenSameWidget(host.hoverOver, other) {
		t.Errorf("mouse over/hover over = %v / %v, want widget / other", host.mouseOver, host.hoverOver)
	}
	if screen.tooltipTimer != nil {
		screen.tooltipTimer.Stop()
		screen.tooltipTimer = nil
	}
	other.hasHoverStyle = false
}

func TestScreenRefreshLayoutWithCompositor(t *testing.T) {
	screen := newScreenTestScreen()
	fake := newScreenTestCompositor()
	screen.compositor = fake
	hidden := screenTestFocusWidget("hidden", true)
	shown := screenTestFocusWidget("shown", true)
	resized := screenTestFocusWidget("resized", true)
	plain := screenTestFocusWidget("plain", true)
	screenTestAddChildren(t, screen, hidden, shown, resized, plain)
	screen.addDirtyWidget(plain)

	region := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 4}
	fake.reflowResult = screenReflowResult{
		Hidden:  map[any]struct{}{hidden: {}},
		Shown:   map[any]struct{}{shown: {}},
		Resized: map[any]struct{}{resized: {}},
	}
	fake.layers = []screenLayer{
		{Widget: hidden, Region: region, VirtualSize: txgeom.Size{Width: 10, Height: 4}, ContainerSize: txgeom.Size{Width: 10, Height: 4}},
		{Widget: shown, Region: region, VirtualSize: txgeom.Size{Width: 10, Height: 8}, ContainerSize: txgeom.Size{Width: 10, Height: 4}},
		{Widget: resized, Region: region, VirtualSize: txgeom.Size{Width: 10, Height: 4}, ContainerSize: txgeom.Size{Width: 10, Height: 4}},
		{Widget: plain, Region: region, VirtualSize: txgeom.Size{Width: 10, Height: 4}, ContainerSize: txgeom.Size{Width: 10, Height: 4}},
	}
	hiddenBefore := hidden.MessageQueueSize()
	shownBefore := shown.MessageQueueSize()
	resizedBefore := resized.MessageQueueSize()
	screen.RefreshLayout(txgeom.Size{Width: 10, Height: 4})
	if screen.updateTimer == nil {
		t.Fatal("RefreshLayout should create the update timer")
	}
	screen.updateTimer.Stop()
	screen.updateTimer = nil
	if len(screen.LayoutWidgets) != 0 {
		t.Errorf("LayoutWidgets = %v, want empty map", screen.LayoutWidgets)
	}
	if len(fake.updateCalled) != 1 {
		t.Errorf("UpdateWidgets called with %v, want [plain]", fake.updateCalled)
	}
	if hidden.MessageQueueSize() <= hiddenBefore {
		t.Error("hidden widget should receive a Hide message")
	}
	if shown.MessageQueueSize() <= shownBefore {
		t.Error("shown widget should receive Resize and Show messages")
	}
	if resized.MessageQueueSize() <= resizedBefore {
		t.Error("resized widget should receive a Resize message")
	}

	// ReflowVisible branch (scroll=true with no LayoutWidgets).
	exposed := screenTestFocusWidget("exposed", true)
	screenTestAddChildren(t, screen, exposed)
	fake.layers = []screenLayer{
		{Widget: exposed, Region: region, VirtualSize: txgeom.Size{Width: 10, Height: 9}, ContainerSize: txgeom.Size{Width: 10, Height: 4}},
	}
	fake.reflowVisible = map[any]struct{}{exposed: {}}
	screen.LayoutWidgets = map[any]map[any]struct{}{}
	exposedBefore := exposed.MessageQueueSize()
	screen.RefreshLayoutScroll(txgeom.Size{Width: 10, Height: 4}, true)
	if screen.updateTimer != nil {
		screen.updateTimer.Stop()
		screen.updateTimer = nil
	}
	if exposed.MessageQueueSize() <= exposedBefore {
		t.Error("exposed widget with a changed size should receive a Resize message")
	}

	// Error paths report exceptions through the app.
	host := &screenTestHostApp{screen: screen}
	screen.SetApp(host)
	host.screen = screen
	fake.reflowErr = errors.New("reflow failed")
	screen.RefreshLayout(txgeom.Size{Width: 10, Height: 4})
	if len(host.exceptions) != 1 {
		t.Errorf("reflow error exceptions = %v, want 1", host.exceptions)
	}
	fake.reflowErr = nil
	fake.reflowVisibleErr = errors.New("reflow visible failed")
	screen.LayoutWidgets = map[any]map[any]struct{}{}
	screen.RefreshLayoutScroll(txgeom.Size{Width: 10, Height: 4}, true)
	if len(host.exceptions) != 2 {
		t.Errorf("reflow visible error exceptions = %v, want 2", host.exceptions)
	}
	fake.reflowVisibleErr = nil

	// Batch count schedules compositorRefresh with CallLater.
	host.batchCount = 1
	fake.reflowResult = screenReflowResult{}
	queueBefore := screen.MessageQueueSize()
	screen.RefreshLayout(txgeom.Size{Width: 10, Height: 4})
	if screen.MessageQueueSize() <= queueBefore {
		t.Error("batch count should schedule compositorRefresh with CallLater")
	}
	host.batchCount = 0

	// DOMReady skips posting Ready.
	host.domReady = true
	queueBefore = screen.MessageQueueSize()
	screen.RefreshLayout(txgeom.Size{Width: 10, Height: 4})
	if screen.MessageQueueSize() > queueBefore {
		t.Error("DOMReady refresh should not post Ready")
	}
	if screen.updateTimer != nil {
		screen.updateTimer.Stop()
		screen.updateTimer = nil
	}
}

type screenTestRefreshOnlyWidget struct {
	refreshed bool
}

func (w *screenTestRefreshOnlyWidget) Refresh(options ...DOMRefreshOption) { w.refreshed = true }

type screenTestWidgetBaseOnly struct {
	widget *Widget
}

func (w *screenTestWidgetBaseOnly) WidgetBase() *Widget { return w.widget }

type screenTestClassMethodNode struct {
	classes map[string]bool
}

func (n *screenTestClassMethodNode) AddClass(class string) {
	if n.classes == nil {
		n.classes = map[string]bool{}
	}
	n.classes[class] = true
}

func (n *screenTestClassMethodNode) RemoveClass(class string) { delete(n.classes, class) }

func (n *screenTestClassMethodNode) HasClass(class string) bool { return n.classes[class] }

type screenTestBoolDOMReadyApp struct {
	ready bool
}

func (a *screenTestBoolDOMReadyApp) SetDOMReady(value bool) { a.ready = value }

func (a *screenTestBoolDOMReadyApp) DOMReady() bool { return a.ready }

type screenTestStringPointerApp struct {
	shape string
}

func (a *screenTestStringPointerApp) SetPointerShape(shape txcsstypes.PointerShape) {
	a.shape = string(shape)
}

type screenTestNilKeymapApp struct{}

func (a *screenTestNilKeymapApp) Keymap() txbinding.Keymap { return nil }

func TestScreenNilCompositorAndAdapterHelpers(t *testing.T) {
	screen := newScreenTestScreen()
	saved := screen.compositor
	screen.compositor = nil
	widget := NewWidget()
	if got := screen.GetOffset(widget); got != (txgeom.Offset{}) {
		t.Errorf("GetOffset with nil compositor = %v", got)
	}
	if got, region, err := screen.GetWidgetAt(1, 2); got != nil || region != (txgeom.Region{}) || err == nil ||
		err.Error() != "No widget under screen coordinate (1, 2)" {
		t.Errorf("GetWidgetAt with nil compositor = %v, %v, %v", got, region, err)
	}
	if got := screen.GetWidgetsAt(1, 2); got != nil {
		t.Errorf("GetWidgetsAt with nil compositor = %v, want nil", got)
	}
	if got := screen.GetStyleAt(1, 2); !reflect.DeepEqual(got, richstyle.NullStyle()) {
		t.Errorf("GetStyleAt with nil compositor = %v, want null style", got)
	}
	if got, offset := screen.GetWidgetAndOffsetAt(1, 2); got != nil || offset != nil {
		t.Errorf("GetWidgetAndOffsetAt with nil compositor = %v, %v", got, offset)
	}
	if _, err := screen.FindWidget(widget); err == nil || err.Error() != "Widget is not in layout" {
		t.Errorf("FindWidget with nil compositor err = %v", err)
	}
	if screen.CanViewEntire(widget) || screen.CanViewPartial(widget) {
		t.Error("CanView* with nil compositor should be false")
	}
	screen.RefreshLayout(txgeom.Size{Width: 10, Height: 4})
	screen.handleMouseMove(nil)
	screen.compositor = saved

	fake := newScreenTestCompositor()
	screen.compositor = fake
	if got := screen.Compositor(); got != fake {
		t.Errorf("Compositor() = %v, want fake compositor", got)
	}
	screen.compositor = saved

	adapter, ok := screen.compositor.(*screenCompositorAdapter)
	if !ok {
		t.Fatalf("compositor type = %T, want *screenCompositorAdapter", screen.compositor)
	}
	if got := screen.Compositor(); got != adapter.Compositor {
		t.Errorf("Compositor() = %v, want underlying *Compositor", got)
	}
	if got := adapter.GetOffset(NewWidget()); got != (txgeom.Offset{}) {
		t.Errorf("adapter.GetOffset unknown = %v", got)
	}
	if got := adapter.RenderUpdate(nil); got != nil {
		t.Errorf("adapter.RenderUpdate with no dirty regions = %v, want nil", got)
	}
	regions := []txgeom.Region{
		{X: 1, Y: 2, Width: 3, Height: 4},
		{X: 1, Y: 1, Width: 2, Height: 5},
		{X: 0, Y: 1, Width: 2, Height: 5},
		{X: 1, Y: 1, Width: 1, Height: 5},
		{X: 1, Y: 1, Width: 1, Height: 2},
		{X: 0, Y: 1, Width: 1, Height: 5},
	}
	adapter.dirtyRegions = map[txgeom.Region]struct{}{}
	for _, region := range regions {
		adapter.dirtyRegions[region] = struct{}{}
	}
	want := []txgeom.Region{
		{X: 0, Y: 1, Width: 1, Height: 5},
		{X: 0, Y: 1, Width: 2, Height: 5},
		{X: 1, Y: 1, Width: 1, Height: 2},
		{X: 1, Y: 1, Width: 1, Height: 5},
		{X: 1, Y: 1, Width: 2, Height: 5},
		{X: 1, Y: 2, Width: 3, Height: 4},
	}
	if got := adapter.DirtyRegions(); !reflect.DeepEqual(got, want) {
		t.Errorf("adapter.DirtyRegions() = %v, want %v", got, want)
	}
	adapter.ClearDirtyRegions()
	if got := adapter.DirtyRegions(); len(got) != 0 {
		t.Errorf("adapter.DirtyRegions after clear = %v, want empty", got)
	}
	_ = adapter.RenderInline(txgeom.Size{Width: 1, Height: 1}, nil, true)
}

func TestScreenRefreshRegionsAndSizeUpdatedVariants(t *testing.T) {
	regions := []txgeom.Region{{X: 1, Y: 2, Width: 3, Height: 4}}
	refreshOnly := &screenTestRefreshOnlyWidget{}
	screenRefreshRegions(refreshOnly, regions)
	if !refreshOnly.refreshed {
		t.Error("widget with Refresh should have Refresh called")
	}

	base := &screenTestWidgetBaseOnly{widget: NewWidget()}
	screenRefreshRegions(base, regions)
	if _, ok := base.widget.dirtyRegions[regions[0]]; !ok {
		t.Errorf("dirtyRegions = %v, want %v", base.widget.dirtyRegions, regions[0])
	}
	if !base.widget.repaintRequired {
		t.Error("fallback refresh should set repaintRequired")
	}

	if screenSizeUpdated(nil, txgeom.Size{Width: 1, Height: 1}, txgeom.Size{}, txgeom.Size{}, false) {
		t.Error("screenSizeUpdated(nil) = true")
	}
	size := txgeom.Size{Width: 10, Height: 4}
	virtualSize := txgeom.Size{Width: 10, Height: 8}
	containerSize := txgeom.Size{Width: 10, Height: 4}
	if !screenSizeUpdated(base, size, virtualSize, containerSize, false) {
		t.Error("screenSizeUpdated fallback changed = false")
	}
	if base.widget.size != size || base.widget.VirtualSize() != virtualSize || base.widget.containerSize != containerSize {
		t.Errorf("fallback sizes = %v, %v, %v", base.widget.size, base.widget.VirtualSize(), base.widget.containerSize)
	}
	if !base.widget.repaintRequired {
		t.Error("fallback size change should set repaintRequired")
	}
	if screenSizeUpdated(base, size, virtualSize, containerSize, false) {
		t.Error("screenSizeUpdated fallback unchanged = true")
	}
	if screenSizeUpdated(struct{}{}, size, virtualSize, containerSize, false) {
		t.Error("screenSizeUpdated non-widget = true")
	}
}

func TestScreenNodeHelperVariants(t *testing.T) {
	if got := screenAncestorsWithSelf(nil); got != nil {
		t.Errorf("screenAncestorsWithSelf(nil) = %v", got)
	}
	if got := screenAncestors(nil); got != nil {
		t.Errorf("screenAncestors(nil) = %v", got)
	}
	if got := screenParent(nil); got != nil {
		t.Errorf("screenParent(nil) = %v", got)
	}
	if got := screenWalkWithSelf(nil); got != nil {
		t.Errorf("screenWalkWithSelf(nil) = %v", got)
	}
	marker := struct{}{}
	if got := screenAncestorsWithSelf(marker); len(got) != 1 || got[0] != marker {
		t.Errorf("screenAncestorsWithSelf(non-node) = %v", got)
	}
	if got := screenAncestors(marker); got != nil {
		t.Errorf("screenAncestors(non-node) = %v", got)
	}
	if got := screenParent(marker); got != nil {
		t.Errorf("screenParent(non-node) = %v", got)
	}
	if got := screenWalkWithSelf(marker); len(got) != 1 || got[0] != marker {
		t.Errorf("screenWalkWithSelf(non-node) = %v", got)
	}

	screenAddClass(nil, "x")
	screenRemoveClass(nil, "x")
	classNode := &screenTestClassMethodNode{}
	screenAddClass(classNode, "alpha")
	if !classNode.classes["alpha"] {
		t.Error("screenAddClass did not call AddClass")
	}
	if !screenHasClass(classNode, "alpha") {
		t.Error("screenHasClass(method) = false")
	}
	screenRemoveClass(classNode, "alpha")
	if classNode.classes["alpha"] {
		t.Error("screenRemoveClass did not call RemoveClass")
	}
	if screenHasClass(marker, "alpha") {
		t.Error("screenHasClass(non-node) = true")
	}

	dom := NewDOMNode()
	screenSetDisplay(dom, false)
	if screenDisplay(dom) {
		t.Error("screenDisplay(DOMNode false) = true")
	}
	screenSetDisplay(dom, true)
	if !screenDisplay(dom) {
		t.Error("screenDisplay(DOMNode true) = false")
	}
	screenSetDisplay(nil, false)
	if screenDisplay(nil) {
		t.Error("screenDisplay(nil) = true")
	}
}

func TestScreenAppHelperVariants(t *testing.T) {
	domReady := &screenTestBoolDOMReadyApp{}
	screenAppSetDOMReady(domReady)
	if !domReady.ready {
		t.Error("SetDOMReady(bool) was not called")
	}
	if !screenAppDOMReady(domReady) {
		t.Error("screenAppDOMReady = false")
	}

	pointer := &screenTestStringPointerApp{}
	screenAppSetPointerShape(pointer, txcsstypes.PointerShapeText)
	if pointer.shape != string(txcsstypes.PointerShapeText) {
		t.Errorf("pointer shape = %q, want %q", pointer.shape, txcsstypes.PointerShapeText)
	}

	if got := screenAppKeymap(&screenTestNilKeymapApp{}); got != nil {
		t.Errorf("screenAppKeymap nil map = %v, want nil", got)
	}
}

func TestScreenValidateTitleVariants(t *testing.T) {
	screen := newScreenTestScreen()
	if got := screen.ValidateTitle(nil); got != nil {
		t.Errorf("ValidateTitle(nil) = %v", got)
	}
	if got := screen.ValidateTitle("Title"); got != "Title" {
		t.Errorf("ValidateTitle(string) = %v", got)
	}
	var nilTitle *string
	if got := screen.ValidateTitle(nilTitle); got != nil {
		t.Errorf("ValidateTitle(nil *string) = %v", got)
	}
	title := "Pointer"
	if got := screen.ValidateTitle(&title); got != "Pointer" {
		t.Errorf("ValidateTitle(*string) = %v", got)
	}
	if got := screen.ValidateTitle(42); got != "42" {
		t.Errorf("ValidateTitle(int) = %v", got)
	}
	screen.SetTitle("New")
	screen.SetSubTitle((*string)(nil))
	if screen.Title != "New" || screen.SubTitle != nil {
		t.Errorf("Title/SubTitle = %v/%v", screen.Title, screen.SubTitle)
	}
}

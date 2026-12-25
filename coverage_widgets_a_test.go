package textual

// coverage_widgets_a_test.go adds coverage for Footer, Header, KeyPanel,
// ContentSwitcher and other widget modules.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txrender "github.com/chhongzh/go-textualize/render"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Helper types
// ---------------------------------------------------------------------------

type cwaAppHolder struct{ App }

type cwaScreenHolder struct{ Screen }

type cwaPaletteField struct {
	enable  bool
	binding string
}

func (p cwaPaletteField) DOMEnableCommandPalette() bool { return p.enable }
func (p cwaPaletteField) CommandPaletteBinding() string { return p.binding }

type cwaPaletteMethod struct{}

func (cwaPaletteMethod) DOMEnableCommandPalette() bool { return true }

type cwaDisplayApp struct{}

func (cwaDisplayApp) GetKeyDisplay(binding txbinding.Binding) string { return "[" + binding.Key + "]" }

type cwaBadDisplayApp struct{}

func (cwaBadDisplayApp) GetKeyDisplay(binding txbinding.Binding) int { return 1 }

type cwaFocusAppBool struct{ focus bool }

func (c cwaFocusAppBool) AppFocus() bool { return c.focus }

type cwaFocusAppPtr struct{ focus *bool }

func (c cwaFocusAppPtr) AppFocus() *bool { return c.focus }

type cwaFocusAppNilPtr struct{}

func (c cwaFocusAppNilPtr) AppFocus() *bool { return nil }

type cwaFocusWrongType struct{ AppFocus string }

type cwaFakeHost struct {
	title    string
	subTitle string
	screen   any
}

func (f *cwaFakeHost) IsRunning() bool           { return false }
func (f *cwaFakeHost) IsClosing() bool           { return false }
func (f *cwaFakeHost) IsClosed() bool            { return false }
func (f *cwaFakeHost) IsExit() bool              { return false }
func (f *cwaFakeHost) Features() map[string]bool { return nil }
func (f *cwaFakeHost) HandleException(err error) {}
func (f *cwaFakeHost) Screen() any               { return f.screen }
func (f *cwaFakeHost) TitleField() string        { return f.title }
func (f *cwaFakeHost) SubTitleField() string     { return f.subTitle }

// ---------------------------------------------------------------------------
// Footer shared helpers
// ---------------------------------------------------------------------------

func TestCoverageWidgetsFooterHelpers(t *testing.T) {
	// widgetUnderlyingApp / widgetUnderlyingScreen.
	if widgetUnderlyingApp(nil) != nil || widgetUnderlyingScreen(nil) != nil {
		t.Errorf("nil underlying lookups should be nil")
	}
	app := &App{}
	if got := widgetUnderlyingApp(app); got != app {
		t.Errorf("widgetUnderlyingApp(*App) = %v", got)
	}
	if got := widgetUnderlyingApp(app); got == nil {
		t.Errorf("widgetUnderlyingApp direct nil")
	}
	holder := &cwaAppHolder{}
	if got := widgetUnderlyingApp(holder); got != &holder.App {
		t.Errorf("widgetUnderlyingApp(embedded) = %v, want %v", got, &holder.App)
	}
	if got := widgetUnderlyingApp(42); got != nil {
		t.Errorf("widgetUnderlyingApp(int) = %v", got)
	}
	screen := &Screen{}
	if got := widgetUnderlyingScreen(screen); got != screen {
		t.Errorf("widgetUnderlyingScreen(*Screen) = %v", got)
	}
	screenHolder := &cwaScreenHolder{}
	if got := widgetUnderlyingScreen(screenHolder); got != &screenHolder.Screen {
		t.Errorf("widgetUnderlyingScreen(embedded) = %v", got)
	}
	if got := widgetUnderlyingScreen(42); got != nil {
		t.Errorf("widgetUnderlyingScreen(int) = %v", got)
	}

	// Command palette enabled.
	if widgetAppCommandPaletteEnabled(nil) {
		t.Errorf("nil app palette should be disabled")
	}
	if widgetAppCommandPaletteEnabled(&App{}) {
		t.Errorf("default App palette should be disabled")
	}
	paletteApp := &App{}
	paletteApp.useCommandPalette = true
	if !widgetAppCommandPaletteEnabled(paletteApp) {
		t.Errorf("useCommandPalette = true should be enabled")
	}
	if !widgetAppCommandPaletteEnabled(cwaPaletteField{enable: true}) {
		t.Errorf("DOMEnableCommandPalette field not honored")
	}
	if widgetAppCommandPaletteEnabled(cwaPaletteField{}) {
		t.Errorf("false DOMEnableCommandPalette should be disabled")
	}
	if !widgetAppCommandPaletteEnabled(cwaPaletteMethod{}) {
		t.Errorf("DOMEnableCommandPalette method not honored")
	}
	if widgetAppCommandPaletteEnabled(struct{}{}) {
		t.Errorf("plain struct palette should be disabled")
	}

	// Command palette binding.
	if got := widgetAppCommandPaletteBinding(nil); got != "ctrl+p" {
		t.Errorf("default palette binding = %q", got)
	}
	if got := widgetAppCommandPaletteBinding(&App{}); got != "ctrl+p" {
		t.Errorf("App palette binding = %q", got)
	}
	configured := &App{}
	configured.config.commandPaletteBind = wsStringPtr("ctrl+k")
	if got := widgetAppCommandPaletteBinding(configured); got != "ctrl+k" {
		t.Errorf("configured palette binding = %q", got)
	}
	if got := widgetAppCommandPaletteBinding(cwaPaletteField{binding: "f1"}); got != "f1" {
		t.Errorf("field palette binding = %q", got)
	}
	if got := widgetAppCommandPaletteBinding(struct{}{}); got != "ctrl+p" {
		t.Errorf("plain struct palette binding = %q", got)
	}
	empty := &App{}
	empty.config.commandPaletteBind = wsStringPtr("")
	if got := widgetAppCommandPaletteBinding(empty); got != "ctrl+p" {
		t.Errorf("empty configured binding = %q", got)
	}

	// GetKeyDisplay.
	binding := txbinding.NewBinding("a", "alpha")
	if got := widgetAppGetKeyDisplay(nil, binding); got != "a" {
		t.Errorf("GetKeyDisplay nil app = %q", got)
	}
	if got := widgetAppGetKeyDisplay(cwaDisplayApp{}, binding); got != "[a]" {
		t.Errorf("GetKeyDisplay override = %q", got)
	}
	if got := widgetAppGetKeyDisplay(cwaBadDisplayApp{}, binding); got != "a" {
		t.Errorf("GetKeyDisplay wrong return = %q", got)
	}
	if got := widgetAppGetKeyDisplay(struct{}{}, binding); got != "a" {
		t.Errorf("GetKeyDisplay no method = %q", got)
	}

	// App focus.
	if !widgetAppFocus(nil) {
		t.Errorf("nil app focus should be true")
	}
	if got := widgetAppFocus(cwaFocusAppBool{focus: true}); !got {
		t.Errorf("AppFocus true = %v", got)
	}
	if got := widgetAppFocus(cwaFocusAppBool{focus: false}); got {
		t.Errorf("AppFocus false = %v", got)
	}
	focused := true
	if got := widgetAppFocus(cwaFocusAppPtr{focus: &focused}); !got {
		t.Errorf("AppFocus *bool true = %v", got)
	}
	if got := widgetAppFocus(&cwaFocusAppPtr{focus: &focused}); !got {
		t.Errorf("AppFocus pointer receiver = %v", got)
	}
	if got := widgetAppFocus(cwaFocusAppNilPtr{}); !got {
		t.Errorf("AppFocus nil *bool should default true")
	}
	if got := widgetAppFocus(cwaFocusWrongType{AppFocus: "yes"}); !got {
		t.Errorf("AppFocus wrong type should default true")
	}
}

// ---------------------------------------------------------------------------
// Footer widgets
// ---------------------------------------------------------------------------

type cwaFooterCompactSubclass struct {
	Footer
	compactCalls []bool
}

func (f *cwaFooterCompactSubclass) WatchCompact(compact bool) {
	f.compactCalls = append(f.compactCalls, compact)
}

type cwaFooterKeyCompactSubclass struct {
	FooterKey
	compactCalls []bool
}

func (k *cwaFooterKeyCompactSubclass) WatchCompact(compact bool) {
	k.compactCalls = append(k.compactCalls, compact)
}

func TestCoverageWidgetsFooterWidgets(t *testing.T) {
	// KeyGroup.
	if (&KeyGroup{}).DOMCSSTypeName() != "KeyGroup" || (&KeyGroup{}).DOMDefaultCSS() == "" {
		t.Errorf("KeyGroup DOM metadata wrong")
	}
	(&KeyGroup{}).Init(nil)
	group := NewKeyGroup(nil, WidgetOption(nil), WithID("g"))
	if group == nil {
		t.Errorf("NewKeyGroup nil")
	}

	// FooterKey.
	key := NewFooterKey("a", "A", "Alpha", "alpha")
	if key.DOMComponentClasses()[0] != "footer-key--key" || key.DOMAllowSelect() {
		t.Errorf("FooterKey DOM metadata wrong")
	}
	if key.CompactReactive() == nil {
		t.Errorf("FooterKey CompactReactive nil")
	}
	if key.Disabled() {
		t.Errorf("new FooterKey should be enabled")
	}
	if err := key.SetCompact(false); err != nil || key.Compact() {
		t.Errorf("FooterKey SetCompact = %v", err)
	}
	if key.HasClass("-compact") {
		t.Errorf("FooterKey -compact should be removed")
	}
	key.SetCompact(true)
	if !key.Compact() || !key.HasClass("-compact") {
		t.Errorf("FooterKey SetCompact true did not add class")
	}
	// Disabled/tooltip options and nil option entries.
	dkey := NewFooterKey("x", "X", "Xray", "xray", WithFooterKeyDisabled(true), WithFooterKeyTooltip("X tip"), FooterKeyOption(nil), WidgetOption(nil))
	if !dkey.Disabled() || !dkey.HasClass("-disabled") {
		t.Errorf("disabled FooterKey state wrong")
	}
	if tip, _ := dkey.Tooltip().(string); tip != "X tip" {
		t.Errorf("FooterKey tooltip = %q", tip)
	}
	// Uninitialised / nil FooterKey guards.
	var nilKey *FooterKey
	if nilKey.Compact() != true || nilKey.SetCompact(false) != nil {
		t.Errorf("nil FooterKey guards wrong")
	}
	emptyKey := &FooterKey{}
	if emptyKey.Compact() != true || emptyKey.SetCompact(false) != nil {
		t.Errorf("uninitialised FooterKey guards wrong")
	}
	(&FooterKey{}).Init(nil)
	subKey := &cwaFooterKeyCompactSubclass{}
	subKey.Init(subKey)
	subKey.compactCalls = nil
	if err := subKey.SetCompact(false); err != nil {
		t.Errorf("subclass SetCompact err = %v", err)
	}
	if len(subKey.compactCalls) == 0 || subKey.compactCalls[len(subKey.compactCalls)-1] {
		t.Errorf("subclass WatchCompact calls = %v", subKey.compactCalls)
	}

	// FooterLabel.
	lbl := NewFooterLabel("Label content", WithLabelVariant("success"), WithID("lbl"))
	if !lbl.HasClass("success") {
		t.Errorf("FooterLabel variant class missing: %v", lbl.Classes())
	}
	if lbl.DOMCSSTypeName() != "FooterLabel" {
		t.Errorf("FooterLabel DOMCSSTypeName = %q", lbl.DOMCSSTypeName())
	}
	plainLbl := NewFooterLabel("Plain")
	if plainLbl.HasClass("success") {
		t.Errorf("plain FooterLabel has variant class")
	}
	initLbl := &FooterLabel{}
	initLbl.initFooterLabel(nil, "x", WithLabelVariant("error"))
	if !initLbl.HasClass("error") {
		t.Errorf("initFooterLabel variant class missing: %v", initLbl.Classes())
	}
	(&FooterLabel{}).Init(nil)

	// Footer constructor/options and children handling.
	childA := NewStatic("a")
	childB := NewStatic("b")
	childC := NewStatic("c")
	widgetSlice := []*Widget{widgetOf(childC)}
	footer := NewFooter(
		WithFooterCompact(true),
		WithFooterShowCommandPalette(false),
		FooterOption(nil),
		WidgetOption(nil),
		nil,
		childA,
		[]any{childB},
		widgetSlice,
		WithID("footer"),
	)
	if !footer.Compact() || footer.ShowCommandPalette() {
		t.Errorf("footer options wrong compact=%v palette=%v", footer.Compact(), footer.ShowCommandPalette())
	}
	if footer.DOMCSSTypeName() != "Footer" || footer.DOMCanFocus() || footer.DOMCanFocusChildren() || footer.DOMAllowSelect() {
		t.Errorf("Footer DOM metadata wrong")
	}
	if footer.DOMDefaultCSS() == "" || footer.CompactReactive() == nil || footer.BindingsReadyReactive() == nil ||
		footer.ShowCommandPaletteReactive() == nil || footer.CombineGroupsReactive() == nil {
		t.Errorf("Footer accessors nil")
	}
	// Children from widget, []any and []*Widget are queued as pending children.
	if got := len(footer.PendingChildren()); got != 3 {
		t.Errorf("Footer pending children = %d, want 3", got)
	}

	// Reactive getters/setters.
	if err := footer.SetCompact(false); err != nil || footer.Compact() {
		t.Errorf("Footer SetCompact false = %v", err)
	}
	if err := footer.SetBindingsReady(true); err != nil || !footer.BindingsReady() {
		t.Errorf("Footer SetBindingsReady = %v", err)
	}
	if err := footer.SetShowCommandPalette(true); err != nil || !footer.ShowCommandPalette() {
		t.Errorf("Footer SetShowCommandPalette = %v", err)
	}
	if !footer.CombineGroups() {
		t.Errorf("Footer CombineGroups default should be true")
	}
	if err := footer.SetCombineGroups(false); err != nil || footer.CombineGroups() {
		t.Errorf("Footer SetCombineGroups = %v", err)
	}

	// Uninitialised / nil Footer guards.
	var nilFooter *Footer
	if nilFooter.Compact() || nilFooter.SetCompact(true) != nil || nilFooter.BindingsReady() ||
		nilFooter.SetBindingsReady(true) != nil || nilFooter.ShowCommandPalette() ||
		nilFooter.SetShowCommandPalette(true) != nil || nilFooter.CombineGroups() ||
		nilFooter.SetCombineGroups(true) != nil {
		t.Errorf("nil Footer guards wrong")
	}
	emptyFooter := &Footer{}
	if emptyFooter.Compact() || emptyFooter.SetCompact(true) != nil || emptyFooter.BindingsReady() ||
		emptyFooter.SetBindingsReady(true) != nil || emptyFooter.ShowCommandPalette() ||
		emptyFooter.SetShowCommandPalette(true) != nil || emptyFooter.CombineGroups() ||
		emptyFooter.SetCombineGroups(true) != nil {
		t.Errorf("uninitialised Footer guards wrong")
	}
	(&Footer{}).Init(nil)
	(&Footer{}).BindingsChanged(nil)
	if err := (&Footer{}).SetBindingsReady(true); err != nil {
		t.Errorf("uninitialised SetBindingsReady err = %v", err)
	}

	// Subclass WatchCompact override.
	subFooter := &cwaFooterCompactSubclass{}
	subFooter.Init(subFooter)
	subFooter.compactCalls = nil
	if err := subFooter.SetCompact(true); err != nil {
		t.Errorf("subclass footer SetCompact err = %v", err)
	}
	if len(subFooter.compactCalls) == 0 || !subFooter.compactCalls[len(subFooter.compactCalls)-1] {
		t.Errorf("subclass footer WatchCompact calls = %v", subFooter.compactCalls)
	}

	// Compose without bindings ready returns nil; with ready and no screen
	// returns an empty list.
	if composed := NewFooter().Compose(); composed != nil {
		t.Errorf("Footer Compose not ready = %v", composed)
	}
	noScreen := NewFooter()
	_ = noScreen.SetBindingsReady(true)
	composed := noScreen.Compose()
	if len(composed) != 0 {
		t.Errorf("Footer Compose without screen = %v", composed)
	}
	// Compose with a screen that has no active bindings.
	if len(noScreen.Compose()) != 0 {
		t.Errorf("Footer Compose repeated = %v", noScreen.Compose())
	}

	// OnMount without a screen returns early.
	NewFooter().OnMount(&Mount{})
	(&Footer{}).OnMount(&Mount{})

	// Binding helpers with custom screens.
	if footerActiveBindingsMap(nil) != nil {
		t.Errorf("nil active map")
	}
	if footerActiveBindingsMap(struct{}{}) != nil {
		t.Errorf("plain struct active map should be nil")
	}
	if footerOrderedActiveBindings(nil) != nil {
		t.Errorf("nil ordered bindings")
	}
	if footerOrderedActiveBindings(struct{}{}) != nil {
		t.Errorf("plain struct ordered bindings should be nil")
	}
	if footerBindingsSignal(nil) != nil {
		t.Errorf("nil bindings signal")
	}
	if footerBindingsSignal(struct{}{}) != nil {
		t.Errorf("plain struct bindings signal should be nil")
	}
	if footerBindingsSignal(&cwaBindingProvider{}) != nil {
		t.Errorf("provider without signal should be nil")
	}
	signal := &txreactive.Signal[any]{}
	provider := &cwaBindingProvider{signal: signal}
	if footerBindingsSignal(provider) != signal {
		t.Errorf("provider signal not returned")
	}

	footerKey := NewFooterKey("k", "K", "Desc", "act")
	activeMap := map[string]txbinding.ActiveBinding{
		"a":     {Node: footerKey, Binding: txbinding.NewBinding("a", "alpha"), Enabled: true},
		"b":     {Node: footerKey, Binding: txbinding.NewBinding("b", "beta"), Enabled: false},
		"extra": {Node: footerKey, Binding: txbinding.NewBinding("e", "extra"), Enabled: true},
	}
	chainBindings, err := txbinding.NewBindingsMap(txbinding.NewBinding("b", "beta"), txbinding.NewBinding("a", "alpha"), txbinding.NewBinding("a", "alpha"), txbinding.NewBinding("missing", "missing"))
	if err != nil {
		t.Fatal(err)
	}
	provider.active = activeMap
	provider.chain = []ScreenBinding{
		{Node: nil, Bindings: nil},
		{Node: footerKey, Bindings: chainBindings},
	}
	if got := footerActiveBindingsMap(provider); len(got) != len(activeMap) {
		t.Errorf("footerActiveBindingsMap = %v", got)
	}
	ordered := footerOrderedActiveBindings(provider)
	if len(ordered) != 2 || ordered[0].Binding.Key != "b" || ordered[1].Binding.Key != "a" {
		t.Errorf("footerOrderedActiveBindings = %v", ordered)
	}
	// A screen value embedding a Screen is unwrapped through its base screen;
	// the empty Screen has no active bindings.
	if got := footerActiveBindingsMap(cwaScreenHolder{}); len(got) != 0 {
		t.Errorf("screen holder value active bindings = %v", got)
	}

	// footerKeyFromNode and syncCompactChildren.
	if footerKeyFromNode(nil) != nil || footerKeyFromNode("x") != nil {
		t.Errorf("footerKeyFromNode non-key should be nil")
	}
	if got := footerKeyFromNode(key); got != key {
		t.Errorf("footerKeyFromNode direct = %v", got)
	}
	if got := footerKeyFromNode(subKey); got != &subKey.FooterKey {
		t.Errorf("footerKeyFromNode embedded = %v", got)
	}
	// syncCompactChildren skips command palette keys.
	paletteKey := NewFooterKey("p", "P", "", "command_palette", WithClasses("-command-palette"))
	regularKey := NewFooterKey("r", "R", "", "reg")
	f := NewFooter()
	f.syncCompactChildren([]any{key, paletteKey, regularKey, "x", nil}, false)
	if key.Compact() || regularKey.Compact() {
		t.Errorf("syncCompactChildren did not propagate false")
	}
	if paletteKey.Compact() != true {
		t.Errorf("syncCompactChildren should skip command palette keys")
	}
}

type cwaBindingProvider struct {
	active map[string]txbinding.ActiveBinding
	chain  []ScreenBinding
	signal *txreactive.Signal[any]
}

func (p *cwaBindingProvider) ActiveBindings() map[string]txbinding.ActiveBinding { return p.active }
func (p *cwaBindingProvider) ModalBindingChain() []ScreenBinding                 { return p.chain }

// BindingsUpdatedSignal is looked up reflectively by footerBindingsSignal.
func (p *cwaBindingProvider) BindingsUpdatedSignal() *txreactive.Signal[any] { return p.signal }

func TestCoverageWidgetsFooterEdgeBindings(t *testing.T) {
	group := txbinding.NewBindingGroup("Grouped", false)
	bindings := []txbinding.BindingType{
		txbinding.NewBinding("g", "group_a", txbinding.WithBindingDescription("Group A"), txbinding.WithBindingGroup(group)),
		txbinding.NewBinding("h", "group_b", txbinding.WithBindingDescription("Group B"), txbinding.WithBindingGroup(group)),
		txbinding.NewBinding("t", "tooltip_action", txbinding.WithBindingDescription("Tooltip"), txbinding.WithBindingTooltip("Tip text")),
		txbinding.NewBinding("ctrl+p", "command_palette", txbinding.WithBindingDescription("Palette"), txbinding.WithBindingShow(false)),
	}
	footer := NewFooter()
	app := &wllApp{widgets: []any{footer}, bindings: bindings}
	app.checkAction = func(action string) *bool {
		switch action {
		case "group_b", "command_palette":
			return nil
		}
		return wllBoolPtr(true)
	}
	app.Init(app)
	wllRunApp(t, app, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool {
			keys := wllCollectFooterKeys(footer)
			return wllFooterKeyByAction(keys, "group_a") != nil && wllFooterKeyByAction(keys, "group_b") != nil
		}) {
			return fmt.Errorf("footer did not compose grouped keys: actions=%v children=%v", wllFooterKeyActions(wllCollectFooterKeys(footer)), wllFooterChildrenTypes(footer))
		}
		wllPump(t, pilot, app.Screen(), func() {
			keys := wllCollectFooterKeys(footer)
			groupA := wllFooterKeyByAction(keys, "group_a")
			groupB := wllFooterKeyByAction(keys, "group_b")
			if groupA == nil || groupB == nil {
				t.Errorf("group keys missing: %v", keys)
				return
			}
			if groupA.Disabled() {
				t.Errorf("group_a should be enabled")
			}
			if !groupB.Disabled() {
				t.Errorf("group_b should be disabled")
			}
			if tip, _ := groupB.Tooltip().(string); tip != "Group B" {
				t.Errorf("group_b tooltip = %q, want Group B", tip)
			}
			tipKey := wllFooterKeyByAction(keys, "tooltip_action")
			if tipKey == nil {
				t.Errorf("tooltip key missing")
			} else if tip, _ := tipKey.Tooltip().(string); tip != "Tip text" {
				t.Errorf("tooltip key tooltip = %q", tip)
			}
			paletteKey := wllFooterKeyByAction(keys, "command_palette")
			if paletteKey == nil {
				t.Errorf("command palette key missing")
			} else {
				if !paletteKey.Disabled() {
					t.Errorf("command palette key should be disabled")
				}
				if tip, _ := paletteKey.Tooltip().(string); tip != "Palette" {
					t.Errorf("command palette tooltip = %q, want Palette", tip)
				}
			}
		})
		return nil
	})
}

type cwaHeaderSubclass struct {
	Header
	tallCalls []bool
	iconCalls []string
	timeCalls []string
}

func (h *cwaHeaderSubclass) WatchTall(tall bool) {
	h.tallCalls = append(h.tallCalls, tall)
}

func (h *cwaHeaderSubclass) WatchIcon(icon string) {
	h.iconCalls = append(h.iconCalls, icon)
}

func (h *cwaHeaderSubclass) WatchTimeFormat(format string) {
	h.timeCalls = append(h.timeCalls, format)
}

func TestCoverageWidgetsHeaderWidgets(t *testing.T) {
	// HeaderIcon.
	icon := NewHeaderIcon(WidgetOption(nil), WithID("icon"))
	if icon.DOMCSSTypeName() != "HeaderIcon" || icon.DOMDefaultCSS() == "" {
		t.Errorf("HeaderIcon DOM metadata wrong")
	}
	if icon.Icon() == "" || icon.IconReactive() == nil {
		t.Errorf("HeaderIcon default icon = %q", icon.Icon())
	}
	if err := icon.SetIcon("X"); err != nil || icon.Icon() != "X" {
		t.Errorf("HeaderIcon SetIcon = %q %v", icon.Icon(), err)
	}
	if got := icon.Render(); got != "X" {
		t.Errorf("HeaderIcon Render = %v", got)
	}
	var nilIcon *HeaderIcon
	if nilIcon.Icon() != "" || nilIcon.SetIcon("x") != nil {
		t.Errorf("nil HeaderIcon guards wrong")
	}
	emptyIcon := &HeaderIcon{}
	if emptyIcon.Icon() != "" || emptyIcon.SetIcon("x") != nil {
		t.Errorf("uninitialised HeaderIcon guards wrong")
	}
	(&HeaderIcon{}).Init(nil)

	// HeaderClockSpace.
	space := NewHeaderClockSpace(WidgetOption(nil), WithID("space"))
	if space.DOMCSSTypeName() != "HeaderClockSpace" || space.DOMDefaultCSS() == "" || space.Render() != "" {
		t.Errorf("HeaderClockSpace metadata wrong")
	}
	(&HeaderClockSpace{}).Init(nil)

	// HeaderClock.
	clock := NewHeaderClock(WidgetOption(nil), WithID("clock"))
	if clock.DOMCSSTypeName() != "HeaderClock" || clock.DOMDefaultCSS() == "" {
		t.Errorf("HeaderClock DOM metadata wrong")
	}
	if clock.TimeFormat() != "%X" || clock.TimeFormatReactive() == nil {
		t.Errorf("HeaderClock default format = %q", clock.TimeFormat())
	}
	if err := clock.SetTimeFormat("%H:%M"); err != nil || clock.TimeFormat() != "%H:%M" {
		t.Errorf("HeaderClock SetTimeFormat = %q %v", clock.TimeFormat(), err)
	}
	if got := clock.Render(); got == nil {
		t.Errorf("HeaderClock Render nil")
	}
	var nilClock *HeaderClock
	if nilClock.TimeFormat() != "" || nilClock.SetTimeFormat("%H") != nil {
		t.Errorf("nil HeaderClock guards wrong")
	}
	emptyClock := &HeaderClock{}
	if emptyClock.TimeFormat() != "" || emptyClock.SetTimeFormat("%H") != nil {
		t.Errorf("uninitialised HeaderClock guards wrong")
	}
	(&HeaderClock{}).Init(nil)
	// OnMount starts the clock timer; unmounted it is safe.
	clock.OnMount(nil)

	// HeaderTitle.
	title := NewHeaderTitle("Title", WithID("t"))
	if title.DOMCSSTypeName() != "HeaderTitle" || title.DOMDefaultCSS() == "" {
		t.Errorf("HeaderTitle DOM metadata wrong")
	}
	(&HeaderTitle{}).Init(nil)

	// Header.
	header := NewHeader(WithHeaderIcon("★"), WithHeaderTimeFormat("%H:%M"), WithID("h"))
	if header.DOMCSSTypeName() != "Header" || header.DOMDefaultCSS() == "" {
		t.Errorf("Header DOM metadata wrong")
	}
	if header.Icon() != "★" || header.TimeFormat() != "%H:%M" {
		t.Errorf("Header options icon=%q time=%q", header.Icon(), header.TimeFormat())
	}
	if header.Tall() || header.TallReactive() == nil || header.IconReactive() == nil || header.TimeFormatReactive() == nil {
		t.Errorf("Header reactive accessors wrong")
	}
	if header.ShowClock() {
		t.Errorf("Header default ShowClock should be false")
	}
	if err := header.SetTall(true); err != nil || !header.Tall() || !header.HasClass("-tall") {
		t.Errorf("Header SetTall = %v", err)
	}
	if err := header.SetTall(false); err != nil || header.Tall() || header.HasClass("-tall") {
		t.Errorf("Header SetTall false err = %v", err)
	}
	if err := header.SetIcon("Y"); err != nil || header.Icon() != "Y" {
		t.Errorf("Header SetIcon = %q %v", header.Icon(), err)
	}
	if err := header.SetTimeFormat("%I:%M %p"); err != nil || header.TimeFormat() != "%I:%M %p" {
		t.Errorf("Header SetTimeFormat = %q %v", header.TimeFormat(), err)
	}
	// Options slice with nil WidgetOption/HeaderOption and bool positional.
	optHeader := NewHeader(WidgetOption(nil), HeaderOption(nil), true, WithID("opt"))
	if !optHeader.ShowClock() {
		t.Errorf("positional true ShowClock = false")
	}
	if falseHeader := NewHeader(false); falseHeader.ShowClock() {
		t.Errorf("positional false ShowClock = true")
	}

	// Compose with and without clock.
	noClock := NewHeader()
	children := noClock.Compose()
	if len(children) != 3 {
		t.Fatalf("Header Compose = %v", children)
	}
	if _, ok := children[2].(*HeaderClockSpace); !ok {
		t.Errorf("Header Compose third child = %T, want *HeaderClockSpace", children[2])
	}
	withClock := NewHeader(true, WithHeaderTimeFormat("%H"))
	children = withClock.Compose()
	if len(children) != 3 {
		t.Fatalf("Header clock Compose = %v", children)
	}
	if clockChild, ok := children[2].(*HeaderClock); !ok || clockChild.TimeFormat() != "%H" {
		t.Errorf("Header Compose third child = %#v", children[2])
	}
	// Re-compose without clock clears clock widget.
	withClock.showClock = false
	children = withClock.Compose()
	if _, ok := children[2].(*HeaderClockSpace); !ok {
		t.Errorf("Header re-Compose third child = %T", children[2])
	}

	// Sync helpers handle nil children.
	header.syncIconChild()
	header.syncClockChild()
	header.OnClick()
	if !header.HasClass("-tall") {
		t.Errorf("Header OnClick did not toggle -tall")
	}

	// OnMount / OnUnmount / updateTitle without children.
	unmounted := NewHeader()
	unmounted.updateTitle()
	unmounted.pollScreenTitle()
	unmounted.OnMount(nil)
	unmounted.OnUnmount(nil)
	unmounted.pollTimer = nil

	// headerOptionalTitle.
	if text, ok := headerOptionalTitle(nil); ok || text != "" {
		t.Errorf("headerOptionalTitle(nil) = %q,%v", text, ok)
	}
	if text, ok := headerOptionalTitle("title"); !ok || text != "title" {
		t.Errorf("headerOptionalTitle(string) = %q,%v", text, ok)
	}
	var nilString *string
	if text, ok := headerOptionalTitle(nilString); ok || text != "" {
		t.Errorf("headerOptionalTitle(nil *string) = %q,%v", text, ok)
	}
	if text, ok := headerOptionalTitle(wsStringPtr("ptr")); !ok || text != "ptr" {
		t.Errorf("headerOptionalTitle(*string) = %q,%v", text, ok)
	}
	if text, ok := headerOptionalTitle(42); !ok || text != "42" {
		t.Errorf("headerOptionalTitle(int) = %q,%v", text, ok)
	}

	// Nil / uninitialised Header guards.
	var nilHeader *Header
	if nilHeader.Tall() || nilHeader.SetTall(true) != nil || nilHeader.Icon() != "" ||
		nilHeader.SetIcon("x") != nil || nilHeader.TimeFormat() != "" || nilHeader.SetTimeFormat("%H") != nil {
		t.Errorf("nil Header guards wrong")
	}
	emptyHeader := &Header{}
	if emptyHeader.Tall() || emptyHeader.SetTall(true) != nil || emptyHeader.Icon() != "" ||
		emptyHeader.SetIcon("x") != nil || emptyHeader.TimeFormat() != "" || emptyHeader.SetTimeFormat("%H") != nil {
		t.Errorf("uninitialised Header guards wrong")
	}
	(&Header{}).Init(nil)
	(&Header{}).OnMount(nil)
	(&Header{}).OnUnmount(nil)

	// Subclass Watch* overrides suppress the base behaviour.
	sub := &cwaHeaderSubclass{}
	sub.Init(sub)
	sub.tallCalls, sub.iconCalls, sub.timeCalls = nil, nil, nil
	if err := sub.SetTall(true); err != nil {
		t.Errorf("subclass SetTall err = %v", err)
	}
	if err := sub.SetIcon("Z"); err != nil {
		t.Errorf("subclass SetIcon err = %v", err)
	}
	if err := sub.SetTimeFormat("%M"); err != nil {
		t.Errorf("subclass SetTimeFormat err = %v", err)
	}
	if len(sub.tallCalls) == 0 || !sub.tallCalls[len(sub.tallCalls)-1] {
		t.Errorf("subclass WatchTall calls = %v", sub.tallCalls)
	}
	if len(sub.iconCalls) == 0 || sub.iconCalls[len(sub.iconCalls)-1] != "Z" {
		t.Errorf("subclass WatchIcon calls = %v", sub.iconCalls)
	}
	if len(sub.timeCalls) == 0 || sub.timeCalls[len(sub.timeCalls)-1] != "%M" {
		t.Errorf("subclass WatchTimeFormat calls = %v", sub.timeCalls)
	}
	// The base WatchTall/WatchIcon/WatchTimeFormat were suppressed by the
	// override, so the tall class is not toggled by the reactive watcher.
	if sub.HasClass("-tall") {
		t.Errorf("subclass override should suppress base WatchTall")
	}
}

// ---------------------------------------------------------------------------
// KeyPanel / BindingsTable helpers
// ---------------------------------------------------------------------------

type cwaGroupTitleNode struct{ title string }

func (n cwaGroupTitleNode) BindingGroupTitle() string { return n.title }

type cwaBadGroupTitleNode struct{}

func (cwaBadGroupTitleNode) BindingGroupTitle() int { return 1 }

type cwaKeyScreen struct {
	Screen
	active map[string]txbinding.ActiveBinding
	chain  []ScreenBinding
}

func (s *cwaKeyScreen) ModalBindingChain() []ScreenBinding                 { return s.chain }
func (s *cwaKeyScreen) ActiveBindings() map[string]txbinding.ActiveBinding { return s.active }

type cwaBareScreen struct{ Widget }

func (s *cwaBareScreen) IsScreen() bool { return true }

type cwaChainOnlyScreen struct{ Widget }

func (s *cwaChainOnlyScreen) IsScreen() bool { return true }
func (s *cwaChainOnlyScreen) ModalBindingChain() []ScreenBinding {
	return nil
}

type cwaFocusMethodApp struct{ focus bool }

func (a cwaFocusMethodApp) AppFocus() bool { return a.focus }

type cwaFocusBadMethodApp struct{}

func (cwaFocusBadMethodApp) AppFocus() int { return 1 }

type cwaAnsiMethodApp struct{ ansi bool }

func (a cwaAnsiMethodApp) AnsiColor() bool { return a.ansi }

type cwaAnsiBadMethodApp struct{}

func (cwaAnsiBadMethodApp) AnsiColor() string { return "yes" }

type cwaAnsiHost struct {
	cwaFakeHost
	ansi bool
}

func (h *cwaAnsiHost) AnsiColor() bool { return h.ansi }

type cwaAfterRefreshScreen struct {
	called bool
	result bool
}

func (s *cwaAfterRefreshScreen) CallAfterRefresh(func()) bool {
	s.called = true
	return s.result
}

func TestCoverageWidgetsKeyPanelHelpers(t *testing.T) {
	// BindingsTable constructor and embedded Init.
	(&BindingsTable{}).Init(nil)
	bt := NewBindingsTable(WithID("bt"), WithStaticShrink(true))
	if bt.DOMCSSTypeName() != "BindingsTable" {
		t.Errorf("BindingsTable type name = %q", bt.DOMCSSTypeName())
	}

	// bindingsTableSameNode.
	if !bindingsTableSameNode(nil, nil) || bindingsTableSameNode(nil, 1) || bindingsTableSameNode(1, nil) {
		t.Errorf("bindingsTableSameNode nil handling wrong")
	}
	if !bindingsTableSameNode(42, 42) || bindingsTableSameNode(42, 43) {
		t.Errorf("bindingsTableSameNode comparable handling wrong")
	}
	if bindingsTableSameNode([]int{1}, []int{1}) {
		t.Errorf("slice values should not compare equal")
	}
	if bindingsTableSameNode("a", 1) {
		t.Errorf("different types should not compare equal")
	}
	w1 := NewStatic("a")
	w2 := NewStatic("b")
	if !bindingsTableSameNode(w1, w1) || bindingsTableSameNode(w1, w2) {
		t.Errorf("DOM nodes should compare by identity")
	}

	// bindingsTableGroupTitle.
	if got := bindingsTableGroupTitle(nil); got != "" {
		t.Errorf("nil group title = %q", got)
	}
	if got := bindingsTableGroupTitle(42); got != "" {
		t.Errorf("int group title = %q", got)
	}
	if got := bindingsTableGroupTitle(cwaGroupTitleNode{title: "My Group"}); got != "My Group" {
		t.Errorf("group title = %q", got)
	}
	if got := bindingsTableGroupTitle(cwaBadGroupTitleNode{}); got != "" {
		t.Errorf("bad group title = %q", got)
	}

	// bindingsTableKeyDisplay.
	binding := txbinding.NewBinding("a", "alpha")
	if got := bindingsTableKeyDisplay(nil, binding); got != "a" {
		t.Errorf("nil key display = %q", got)
	}
	if got := bindingsTableKeyDisplay(cwaDisplayApp{}, binding); got != "[a]" {
		t.Errorf("key display override = %q", got)
	}
	if got := bindingsTableKeyDisplay(cwaBadDisplayApp{}, binding); got != "a" {
		t.Errorf("key display wrong return = %q", got)
	}
	if got := bindingsTableKeyDisplay(struct{}{}, binding); got != "a" {
		t.Errorf("key display no method = %q", got)
	}

	// bindingsTableRenderDescription with malformed markup falls back to text.
	for _, desc := range []string{"[unclosed", "[/bold]", "plain"} {
		text := bindingsTableRenderDescription(txbinding.NewBinding("a", "act", txbinding.WithBindingDescription(desc)), richstyle.NullStyle())
		if text == nil {
			t.Errorf("description %q returned nil", desc)
		}
	}
	emptyDesc := bindingsTableRenderDescription(txbinding.NewBinding("a", "act", txbinding.WithBindingDescription(""), txbinding.WithBindingTooltip("only tip")), richstyle.NullStyle())
	if emptyDesc == nil || !strings.Contains(emptyDesc.Plain(), "only tip") {
		t.Errorf("empty description with tooltip = %v", emptyDesc)
	}
	tooltipDesc := bindingsTableRenderDescription(txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("Desc"), txbinding.WithBindingTooltip("Tip")), richstyle.NullStyle())
	if tooltipDesc == nil || !strings.Contains(tooltipDesc.Plain(), "Desc Tip") {
		t.Errorf("description with tooltip = %v", tooltipDesc)
	}

	// activeBindingsOrdered guards.
	if got := (&BindingsTable{}).activeBindingsOrdered(); got != nil {
		t.Errorf("unattached activeBindingsOrdered = %v", got)
	}
	keyWidget := NewStatic("key")
	chainBindings := txbinding.NewBindingsMapFromBindings(
		txbinding.NewBinding("b", "beta"),
		txbinding.NewBinding("a", "alpha"),
		txbinding.NewBinding("a", "alpha"),
		txbinding.NewBinding("missing", "missing"),
	)
	provider := &cwaKeyScreen{
		active: map[string]txbinding.ActiveBinding{
			"a": {Node: keyWidget, Binding: txbinding.NewBinding("a", "alpha")},
			"b": {Node: keyWidget, Binding: txbinding.NewBinding("b", "beta")},
		},
		chain: []ScreenBinding{
			{Bindings: nil},
			{Node: keyWidget, Bindings: chainBindings},
		},
	}
	provider.Init(provider)
	bt.Attach(&provider.MessagePump)
	ordered := bt.activeBindingsOrdered()
	if len(ordered) != 2 || ordered[0].Binding.Key != "b" || ordered[1].Binding.Key != "a" {
		t.Errorf("activeBindingsOrdered = %v", ordered)
	}

	// Screen without ModalBindingChain returns nil.
	bare := &cwaBareScreen{}
	bare.Init(bare)
	bt2 := NewBindingsTable()
	bt2.Attach(&bare.MessagePump)
	if got := bt2.activeBindingsOrdered(); got != nil {
		t.Errorf("activeBindingsOrdered non-provider = %v", got)
	}

	// Chain provider without ActiveBindings.
	chainOnly := &cwaChainOnlyScreen{}
	chainOnly.Init(chainOnly)
	bt3 := NewBindingsTable()
	bt3.Attach(&chainOnly.MessagePump)
	if got := bt3.activeBindingsOrdered(); got != nil {
		t.Errorf("activeBindingsOrdered chain-only = %v", got)
	}
}

func TestCoverageWidgetsKeyPanelWidget(t *testing.T) {
	(&KeyPanel{}).Init(nil)
	panel := NewKeyPanel(WithID("keys"), WidgetOption(nil))
	if panel.DOMCSSTypeName() != "KeyPanel" {
		t.Errorf("KeyPanel type = %q", panel.DOMCSSTypeName())
	}
	if composed := panel.Compose(); len(composed) != 1 {
		t.Errorf("KeyPanel Compose = %v", composed)
	}
	unattached := NewKeyPanel()
	if err := unattached.Recompose(); err != nil {
		t.Errorf("unattached KeyPanel Recompose err = %v", err)
	}
	unattached.OnUnmount(nil)
	unattached.OnMount(nil)
	unattached.callBindingsChanged(nil)

	// keyPanelAppFocus / keyPanelAnsiColor.
	if keyPanelAppFocus(nil) || keyPanelAppFocus(struct{}{}) {
		t.Errorf("keyPanelAppFocus defaults should be false")
	}
	if !keyPanelAppFocus(cwaFocusMethodApp{focus: true}) || keyPanelAppFocus(cwaFocusMethodApp{focus: false}) {
		t.Errorf("keyPanelAppFocus method wrong")
	}
	if keyPanelAppFocus(cwaFocusBadMethodApp{}) {
		t.Errorf("keyPanelAppFocus bad return should be false")
	}
	if keyPanelAnsiColor(nil) || keyPanelAnsiColor(struct{}{}) {
		t.Errorf("keyPanelAnsiColor defaults should be false")
	}
	if !keyPanelAnsiColor(cwaAnsiMethodApp{ansi: true}) || keyPanelAnsiColor(cwaAnsiMethodApp{ansi: false}) {
		t.Errorf("keyPanelAnsiColor method wrong")
	}
	if keyPanelAnsiColor(cwaAnsiBadMethodApp{}) {
		t.Errorf("keyPanelAnsiColor bad return should be false")
	}

	// keyPanelCallAfterRefresh variants.
	ran := false
	keyPanelCallAfterRefresh(nil, nil)
	keyPanelCallAfterRefresh(nil, func() { ran = true })
	if !ran {
		t.Errorf("nil screen did not run callback")
	}
	ran = false
	keyPanelCallAfterRefresh(42, func() { ran = true })
	if !ran {
		t.Errorf("non-DOM screen did not run callback")
	}
	ran = false
	accepted := &cwaAfterRefreshScreen{result: true}
	keyPanelCallAfterRefresh(accepted, func() { ran = true })
	if !accepted.called || ran {
		t.Errorf("accepted CallAfterRefresh: called=%v ran=%v", accepted.called, ran)
	}
	rejected := &cwaAfterRefreshScreen{result: false}
	keyPanelCallAfterRefresh(rejected, func() { ran = true })
	if !rejected.called || !ran {
		t.Errorf("rejected CallAfterRefresh: called=%v ran=%v", rejected.called, ran)
	}

	// OnMount with an ANSI-colour app but no screen runs the update inline.
	ansiPanel := NewKeyPanel(WithID("ansi"))
	ansiPanel.SetApp(&cwaAnsiHost{ansi: true})
	ansiPanel.OnMount(nil)
	if !ansiPanel.HasClass("-ansi-scrollbar") {
		t.Errorf("ANSI panel missing -ansi-scrollbar class")
	}
	ansiPanel.OnUnmount(nil)

	// BindingsTable rendering: duplicate key displays for one action collapse.
	app := &wllApp{widgets: []any{NewBindingsTable(WithID("bt2"))}, bindings: []txbinding.BindingType{
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("Action"), txbinding.WithBindingKeyDisplay("K")),
		txbinding.NewBinding("b", "act", txbinding.WithBindingDescription("Action"), txbinding.WithBindingKeyDisplay("K")),
	}}
	app.Init(app)
	var tableWidget *BindingsTable
	for _, w := range app.widgets {
		tableWidget, _ = w.(*BindingsTable)
	}
	wllRunApp(t, app, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return tableWidget.Screen() != nil }) {
			return fmt.Errorf("bindings table did not mount")
		}
		wllPump(t, pilot, app.Screen(), func() {
			rendered := tableWidget.RenderBindingsTable()
			if rendered == nil {
				t.Errorf("RenderBindingsTable nil")
				return
			}
			plain := wsRichRender(rendered, 80)
			if !strings.Contains(plain, "Action") {
				t.Errorf("bindings table output missing Action: %s", plain)
			}
			if got := strings.Count(plain, "K"); got != 1 {
				t.Errorf("duplicate key display rendered %d times: %s", got, plain)
			}
		})
		return nil
	})
}

// ---------------------------------------------------------------------------
// ContentSwitcher
// ---------------------------------------------------------------------------

func TestCoverageWidgetsContentSwitcherExtras(t *testing.T) {
	(&ContentSwitcher{}).Init(nil)
	initial := "b"
	switcher := NewContentSwitcher(
		WithContentSwitcherInitial("a"),
		WithContentSwitcherInitial("b"),
		ContentSwitcherOption(nil),
		WidgetOption(nil),
		nil,
		NewStatic("child a", WithID("a")),
		NewStatic("child b", WithID("b")),
		WithID("switcher"),
	)
	if switcher.DOMCSSTypeName() != "ContentSwitcher" {
		t.Errorf("ContentSwitcher type = %q", switcher.DOMCSSTypeName())
	}
	if got := switcher.Initial(); got == nil || *got != "b" {
		t.Errorf("Initial = %v", got)
	}
	switcher.SetInitial(&initial)
	if got := switcher.Initial(); got == nil || *got != "b" {
		t.Errorf("SetInitial = %v", got)
	}
	switcher.SetInitial(nil)
	if switcher.Initial() != nil {
		t.Errorf("SetInitial(nil) = %v", switcher.Initial())
	}

	// nil receiver and uninitialised guards.
	var nilSwitcher *ContentSwitcher
	if nilSwitcher.Current() != nil || nilSwitcher.VisibleContent() != nil {
		t.Errorf("nil ContentSwitcher guards wrong")
	}
	empty := &ContentSwitcher{}
	if empty.Current() != nil || empty.VisibleContent() != nil {
		t.Errorf("uninitialised ContentSwitcher guards wrong")
	}
	if empty.CurrentReactive() != nil {
		t.Errorf("uninitialised CurrentReactive should be nil")
	}

	// Current/VisibleContent edge cases.
	if got := switcher.VisibleContent(); got != nil {
		t.Errorf("VisibleContent without current = %v", got)
	}
	if err := switcher.SetCurrent(wsStringPtr("missing")); err == nil {
		t.Errorf("SetCurrent missing child should error")
	}
	if got := switcher.VisibleContent(); got != nil {
		t.Errorf("VisibleContent missing child = %v", got)
	}
	if err := switcher.SetCurrent(wsStringPtr("")); err != nil {
		t.Errorf("SetCurrent empty err = %v", err)
	}
	if err := switcher.SetCurrent(nil); err != nil {
		t.Errorf("SetCurrent nil err = %v", err)
	}

	// WatchCurrent with an unknown id panics (Python's NoMatches).
	panicValue := wsRecover(func() { switcher.WatchCurrent(nil, wsStringPtr("unknown")) })
	if panicValue == nil {
		t.Errorf("WatchCurrent unknown id did not panic")
	}
	switcher.WatchCurrent(nil, nil)
	switcher.WatchCurrent(wsStringPtr(""), wsStringPtr(""))

	// contentSwitcherRunOnScreenPump edge cases.
	if err := contentSwitcherRunOnScreenPump(nil, nil); err != nil {
		t.Errorf("runOnScreenPump nil fn err = %v", err)
	}
	ran := false
	if err := contentSwitcherRunOnScreenPump(nil, func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("runOnScreenPump nil screen = %v %v", ran, err)
	}
	ran = false
	if err := contentSwitcherRunOnScreenPump(42, func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("runOnScreenPump non-DOM screen = %v %v", ran, err)
	}
	if err := contentSwitcherRunOnScreenPump(&MessagePump{}, func() error { return nil }); err != nil {
		t.Errorf("runOnScreenPump unstarted pump err = %v", err)
	}

	// AddContent errors and options.
	if complete, err := switcher.AddContent("not a widget"); err == nil || complete != nil {
		t.Errorf("AddContent non-widget = %v,%v", complete, err)
	}
	noID := NewStatic("no id")
	if complete, err := switcher.AddContent(noID); err == nil || complete != nil {
		t.Errorf("AddContent without ID = %v,%v", complete, err)
	} else if !strings.Contains(err.Error(), "must have an ID") {
		t.Errorf("AddContent without ID error = %v", err)
	}
	withID := NewStatic("with id")
	if complete, err := switcher.AddContent(withID, WithContentSwitcherAddID("added"), WithContentSwitcherAddSetCurrent(false), nil); err != nil {
		t.Errorf("AddContent with ID err = %v", err)
	} else if complete == nil {
		t.Errorf("AddContent with ID returned nil await")
	}
	if domNodeOf(withID).ID() != "added" {
		t.Errorf("AddContent ID = %q", domNodeOf(withID).ID())
	}
	badID := NewStatic("bad id")
	if complete, err := switcher.AddContent(badID, WithContentSwitcherAddID("not a valid id!")); err == nil || complete != nil {
		t.Errorf("AddContent invalid ID = %v,%v", complete, err)
	}
}

// ---------------------------------------------------------------------------
// Small widget embedded Init hooks, getters and message helpers
// ---------------------------------------------------------------------------

func TestCoverageWidgetsSmallWidgetHooks(t *testing.T) {
	// Link.
	(&Link{}).Init(nil)
	link := NewLink("Text", WithLinkURL("https://example.com"))
	if link.TextReactive() == nil || link.URLReactive() == nil {
		t.Errorf("Link reactive accessors nil")
	}
	link.dispatchWatchText("Updated")
	if link.Content() != "Updated" {
		t.Errorf("Link content after dispatchWatchText = %v", link.Content())
	}
	NewLink("Empty").ActionOpenLink() // empty URL returns early
	unattached := NewLink("Unattached", WithLinkURL("https://example.com"))
	unattached.ActionOpenLink() // no app returns early
	unattached.OnClick(nil)
	if err := link.SetText("Again"); err != nil {
		t.Errorf("Link SetText err = %v", err)
	}
	if link.Content() != "Again" {
		t.Errorf("Link content after SetText = %v", link.Content())
	}
	(&Link{}).initLink(nil, "", linkConfig{}, nil)

	// Digits.
	(&DigitsWidget{}).Init(nil)
	if got := (&DigitsWidget{}).digitAlignMethod(); got != richgeometry.AlignLeft {
		t.Errorf("zero Digits digitAlignMethod = %v", got)
	}

	// Tooltip.
	(&Tooltip{}).Init(nil)
	tooltip := NewTooltip(WithStaticShrink(true), StaticOption(nil), nil, "Tip content", WithID("tip"))
	if tooltip == nil || tooltip.ID() != "tip" {
		t.Errorf("NewTooltip nil or wrong ID")
	}

	// Welcome.
	(&Welcome{}).Init(nil)

	// Pretty.
	(&Pretty{}).Init(nil)
	if pretty := NewPretty(nil, WidgetOption(nil)); pretty == nil {
		t.Errorf("NewPretty nil")
	}

	// Tab.
	if got := (*TabMessage)(nil).Control(); got != nil {
		t.Errorf("nil TabMessage Control = %v", got)
	}
	tab := NewTab("Tab", WithID("tab"))
	if msg := NewTabClicked(tab); msg.Control() != tab {
		t.Errorf("TabClicked Control = %v", msg.Control())
	}
	(&Tab{}).Init(nil)
	if got := (*Tab)(nil).Label(); got != nil {
		t.Errorf("nil Tab Label = %v", got)
	}
	if got := (&Tab{}).LabelText(); got != "" {
		t.Errorf("zero Tab LabelText = %q", got)
	}
	if err := tab.SetLabel(42); err == nil {
		t.Errorf("Tab SetLabel(int) should error")
	}
	tabPanicked := wsRecover(func() { NewTab(42) })
	if tabPanicked == nil {
		t.Errorf("NewTab(int) should panic")
	}
	updatePanicked := wsRecover(func() { tab.Update(42) })
	if updatePanicked == nil {
		t.Errorf("Tab.Update(int) should panic")
	}

	// TabPane.
	if got := (*TabPaneMessage)(nil).Control(); got != nil {
		t.Errorf("nil TabPaneMessage Control = %v", got)
	}
	pane := NewTabPane("Pane", WithID("pane"))
	if msg := NewTabPaneDisabled(pane); msg.Control() != pane {
		t.Errorf("TabPaneDisabled Control = %v", msg.Control())
	}
	(&TabPane{}).Init(nil)
	if got := (*TabPane)(nil).Title(); got != nil {
		t.Errorf("nil TabPane Title = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Tabs helper functions, Underline and message/error types
// ---------------------------------------------------------------------------

type cwaPruner struct {
	called bool
	await  *AwaitRemove
}

func (p *cwaPruner) Prune(nodes []any, parent ...any) *AwaitRemove {
	p.called = true
	return p.await
}

type cwaAnimHost struct {
	cwaFakeHost
	level txcontracts.AnimationLevel
}

func (h *cwaAnimHost) AnimationLevel() txcontracts.AnimationLevel { return h.level }

type cwaMouseOverHost struct {
	cwaFakeHost
	MouseOver any
}

func TestCoverageWidgetsTabsHelpers(t *testing.T) {
	// tabsWaitPump no-op cases.
	tabsWaitPump(nil)
	tabsWaitPump(&MessagePump{})

	// tabsWaitMounted.
	if err := tabsWaitMounted(nil); err != nil {
		t.Errorf("tabsWaitMounted(nil) = %v", err)
	}
	if err := tabsWaitMounted(&AwaitMount{Widgets: []any{42, nil}}); err != nil {
		t.Errorf("tabsWaitMounted(non-widgets) = %v", err)
	}

	// tabsAwaitRemove.
	if err := tabsAwaitRemove(nil, nil); err != nil {
		t.Errorf("tabsAwaitRemove(nil) = %v", err)
	}
	taskErr := fmt.Errorf("task failed")
	awaitRemove := NewAwaitRemove([]txreactive.Awaitable{nil, AwaitableFunc(func() error { return taskErr })}, nil)
	if err := tabsAwaitRemove(NewStatic("app-node"), awaitRemove); !errors.Is(err, taskErr) {
		t.Errorf("tabsAwaitRemove error = %v, want %v", err, taskErr)
	}
	if err := tabsAwaitRemove(nil, NewAwaitRemove(nil, nil)); err != nil {
		t.Errorf("tabsAwaitRemove empty = %v", err)
	}

	// tabsPrune with a pruner app, and fallback without one.
	if err := tabsPrune(nil, nil, nil); err != nil {
		t.Errorf("tabsPrune empty = %v", err)
	}
	pruner := &cwaPruner{await: NewAwaitRemove(nil, nil)}
	if err := tabsPrune(pruner, []any{42}, nil); err != nil || !pruner.called {
		t.Errorf("tabsPrune pruner err = %v called=%v", err, pruner.called)
	}
	if err := tabsPrune(struct{}{}, []any{nil, 42, NewStatic("x")}, nil); err != nil {
		t.Errorf("tabsPrune fallback err = %v", err)
	}

	// tabsWatchDisabled nil and simple cases.
	tabsWatchDisabled(nil, true)
	tab := NewTab("Tab", WithID("tab"))
	tabWidget := &tab.Widget
	tabsWatchDisabled(tabWidget, false)
	tabsWatchDisabled(tabWidget, true)
	if err := tabWidget.SetMouseHover(true); err != nil {
		t.Errorf("SetMouseHover err = %v", err)
	}
	mouseHost := &cwaMouseOverHost{MouseOver: "hovered"}
	tabWidget.SetApp(mouseHost)
	tabsWatchDisabled(tabWidget, true)
	if tabWidget.MessageQueueSize() == 0 {
		t.Errorf("tabsWatchDisabled hover should post a Leave message")
	}

	// tabsRunOnScreenPump.
	tabsRunOnScreenPump(nil, nil)
	ran := false
	tabsRunOnScreenPump(nil, func() { ran = true })
	if !ran {
		t.Errorf("tabsRunOnScreenPump(nil) did not run fn")
	}
	ran = false
	tabsRunOnScreenPump(NewStatic("x"), func() { ran = true })
	if !ran {
		t.Errorf("tabsRunOnScreenPump(unattached) did not run fn")
	}

	// goroutineSuppress enter/restore.
	var suppress goroutineSuppress
	restore := suppress.enter()
	if !suppress.active() {
		t.Errorf("goroutineSuppress should be active after enter")
	}
	suppress.enter() // nested count
	restore()        // once: decrements count only
	restore()        // repeated restore is ignored
	suppress.counts = map[uint64]int{currentGoroutineID(): 2}
	restore2 := suppress.enter()
	restore2()
	if suppress.counts[currentGoroutineID()] != 2 {
		t.Errorf("goroutineSuppress nested count = %d, want 2", suppress.counts[currentGoroutineID()])
	}
	suppress.counts = nil

	// Underline nil/uninitialized guards and getters.
	var nilUnderline *Underline
	if nilUnderline.HighlightStart() != 0 || nilUnderline.HighlightEnd() != 0 || !nilUnderline.ShowHighlight() {
		t.Errorf("nil Underline getters wrong")
	}
	if (&Underline{}).HighlightStartReactive() != nil || (&Underline{}).HighlightEndReactive() != nil || (&Underline{}).ShowHighlightReactive() != nil {
		t.Errorf("uninitialised Underline reactive getters should be nil")
	}
	nilUnderline.OnClick(nil)
	(&Underline{}).Init(nil)
	underline := NewUnderline(WithID("underline"))
	if underline.HighlightStartReactive() == nil || underline.HighlightEndReactive() == nil || underline.ShowHighlightReactive() == nil {
		t.Errorf("Underline reactive getters nil")
	}
	underline.OnClick(nil)
	if err := underline.SetHighlightStart(2); err != nil || underline.HighlightStart() != 2 {
		t.Errorf("Underline SetHighlightStart = %d %v", underline.HighlightStart(), err)
	}
	if err := underline.SetHighlightEnd(5); err != nil || underline.HighlightEnd() != 5 {
		t.Errorf("Underline SetHighlightEnd = %d %v", underline.HighlightEnd(), err)
	}
	if err := underline.SetShowHighlight(false); err != nil || underline.ShowHighlight() {
		t.Errorf("Underline SetShowHighlight = %v %v", underline.ShowHighlight(), err)
	}
	underline.OnClick(&Click{})

	// Tabs messages.
	if got := (*TabsTabMessage)(nil).Control(); got != nil {
		t.Errorf("nil TabsTabMessage Control = %v", got)
	}
	tabsWidget := NewTabs("A")
	if msg := NewTabsTabActivated(tabsWidget, tab); msg.Control() != tabsWidget {
		t.Errorf("TabsTabActivated Control = %v", msg.Control())
	}
	if got := (*TabsCleared)(nil).Control(); got != nil {
		t.Errorf("nil TabsCleared Control = %v", got)
	}
	if cleared := NewTabsCleared(tabsWidget); cleared.Control() != tabsWidget {
		t.Errorf("TabsCleared Control = %v", cleared.Control())
	}

	// Error types.
	if got := NewTabError("boom").Error(); got != "boom" {
		t.Errorf("NewTabError.Error = %q", got)
	}
	if got := (*TabsTabError)(nil).Error(); got != "" {
		t.Errorf("nil TabsTabError.Error = %q", got)
	}
	if got := NewTabValueError("bad").Error(); got != "bad" {
		t.Errorf("TabValueError.Error = %q", got)
	}
	if got := (*TabValueError)(nil).Error(); got != "" {
		t.Errorf("nil TabValueError.Error = %q", got)
	}

	// tabsAsTab / tabsTabWidget / tabsIsAncestor.
	if tabsAsTab(nil) != nil || tabsAsTab(42) != nil {
		t.Errorf("tabsAsTab(non-tab) should be nil")
	}
	if got := tabsAsTab(tab); got != tab {
		t.Errorf("tabsAsTab(*Tab) = %v", got)
	}
	var nilContentTab *ContentTab
	if tabsAsTab(nilContentTab) != nil {
		t.Errorf("tabsAsTab(nil *ContentTab) should be nil")
	}
	contentTab := NewContentTab("CT", "c1")
	if got := tabsAsTab(contentTab); got != &contentTab.Tab {
		t.Errorf("tabsAsTab(*ContentTab) = %v", got)
	}
	if tabsTabWidget(nil) != nil || tabsTabWidget(42) != 42 {
		t.Errorf("tabsTabWidget passthrough failed")
	}
	if tabsTabWidget(tab) != tab || tabsTabWidget(contentTab) != contentTab {
		t.Errorf("tabsTabWidget tab values wrong")
	}
	if tabsIsAncestor(tab, 42) || tabsIsAncestor(nil, tab) {
		t.Errorf("tabsIsAncestor false cases wrong")
	}

	// tabsAppAnimationLevel.
	if got := tabsAppAnimationLevel(nil); got != txcontracts.AnimationLevelFull {
		t.Errorf("tabsAppAnimationLevel(nil) = %v", got)
	}
	appForLevel := &App{}
	if got := tabsAppAnimationLevel(appForLevel); got != appForLevel.AnimationLevel() {
		t.Errorf("tabsAppAnimationLevel(App) = %v, want %v", got, appForLevel.AnimationLevel())
	}
	animHost := &cwaAnimHost{level: txcontracts.AnimationLevelBasic}
	if got := tabsAppAnimationLevel(animHost); got != txcontracts.AnimationLevelBasic {
		t.Errorf("tabsAppAnimationLevel(provider) = %v", got)
	}
	if got := tabsAppAnimationLevel(&cwaFakeHost{}); got != txcontracts.AnimationLevelFull {
		t.Errorf("tabsAppAnimationLevel(no provider) = %v", got)
	}
}

func TestCoverageWidgetsTabsWidgetHelpers(t *testing.T) {
	(&Tabs{}).Init(nil)
	if got := (*Tabs)(nil).Active(); got != "" {
		t.Errorf("nil Tabs Active = %q", got)
	}
	if got := (&Tabs{}).Active(); got != "" {
		t.Errorf("uninitialised Tabs Active = %q", got)
	}
	if (&Tabs{}).ActiveReactive() != nil {
		t.Errorf("uninitialised Tabs ActiveReactive should be nil")
	}

	tabs := NewTabs(
		WithTabsActive("y"),
		TabsOption(nil),
		WidgetOption(nil),
		nil,
		WithID("tabs"),
		"Auto",
		NewTab("Explicit", WithID("y")),
		NewTab("AutoTab"),
	)
	if tabs.ID() != "tabs" || len(tabs.tabs) != 3 {
		t.Errorf("NewTabs ID=%q tabs=%d", tabs.ID(), len(tabs.tabs))
	}
	if tabs.firstActive == nil || *tabs.firstActive != "y" {
		t.Errorf("NewTabs firstActive = %v", tabs.firstActive)
	}
	if !tabs.hasTabID("y") || tabs.hasTabID("nope") {
		t.Errorf("hasTabID results wrong")
	}
	if tabs.ActiveReactive() == nil {
		t.Errorf("ActiveReactive nil")
	}
	if tabs.Active() != "" || tabs.ActiveTab() != nil || tabs.TabCount() != 0 {
		t.Errorf("unattached Tabs state wrong")
	}
	if tabs.findUnderline() != nil || tabs.nextActive() != nil || len(tabs.tabListTabs()) != 0 {
		t.Errorf("unattached Tabs helper results wrong")
	}
	if got := tabs.GetTab("y"); got != nil {
		t.Errorf("unattached GetTab = %v", got)
	}
	if _, err := tabs.findTabByID("x"); err == nil {
		t.Errorf("unattached findTabByID should error")
	}
	if err := tabs.validateActive("x"); err == nil {
		t.Errorf("validateActive unknown should error")
	}
	if err := tabs.SetActive("x"); err == nil {
		t.Errorf("SetActive unknown should error")
	}
	if err := tabs.validateActive(""); err != nil {
		t.Errorf("validateActive empty err = %v", err)
	}
	if err := tabs.SetActive(""); err != nil {
		t.Errorf("SetActive empty err = %v", err)
	}
	tabs.WatchActive("", "missing")

	// AddTab fails before mount because the tab list is absent.
	if complete, err := tabs.AddTab("New"); err == nil || complete != nil {
		t.Errorf("AddTab unattached = %v, %v", complete, err)
	}

	// Clear on an unattached Tabs.
	if complete := tabs.Clear(); complete == nil {
		t.Errorf("Clear returned nil")
	} else {
		_ = complete.Await()
	}

	// RemoveTab variants.
	contentTab := NewContentTab("CT", "c1")
	if complete := tabs.RemoveTab(contentTab); complete == nil {
		t.Errorf("RemoveTab(ContentTab) returned nil")
	} else if err := complete.Await(); err != nil {
		t.Errorf("RemoveTab(ContentTab) err = %v", err)
	}
	if complete := tabs.RemoveTab(42); complete == nil {
		t.Errorf("RemoveTab(int) returned nil")
	} else if err := complete.Await(); err != nil {
		t.Errorf("RemoveTab(int) err = %v", err)
	}
	if complete := tabs.RemoveTab("missing"); complete == nil {
		t.Errorf("RemoveTab(string missing) returned nil")
	} else if err := complete.Await(); err != nil {
		t.Errorf("RemoveTab(string missing) err = %v", err)
	}

	// Message handlers with nil events.
	tabs.OnTabClicked(nil)
	tabs.OnUnderlineClicked(nil)
	tabs.OnTabDisabled(nil)
	tabs.OnTabEnabled(nil)
	tabs.OnTabRelabelled(nil)
	tabs.activateTab(nil)
	tabs.scrollActiveTab()

	// applyActiveClass on an unmounted Tabs schedules the style update.
	applyTab := NewTab("Apply", WithID("apply"))
	tabs.applyActiveClass(applyTab)
	if !applyTab.HasClass("-active") {
		t.Errorf("applyActiveClass did not add -active")
	}

	// Auto IDs and makeTabWidget.
	autoTab := NewTab("No ID")
	if got := tabs.newTabAutoID(autoTab); got != autoTab || !autoTab.HasID() {
		t.Errorf("newTabAutoID(*Tab) = %v id=%q", got, autoTab.ID())
	}
	if got := tabs.newTabAutoID(42); got != 42 {
		t.Errorf("newTabAutoID(int) = %v", got)
	}
	existing := NewTab("Existing", WithID("existing"))
	if got := tabs.makeTabWidget(existing); got != existing {
		t.Errorf("makeTabWidget(*Tab) = %v", got)
	}
	newContent := NewContentTab("NewC", "c2")
	if got := tabs.makeTabWidget(newContent); got != newContent {
		t.Errorf("makeTabWidget(*ContentTab) = %v", got)
	}

	// activateInitialTab edge cases.
	tabs.activateInitialTab(1000) // retry capped and returns
	emptyInitial := NewTabs(WithTabsActive(""))
	emptyInitial.activateInitialTab(0) // FirstActive already equals Active
	withActive := NewTabs("A")
	_ = withActive.activeReactive.SetRaw("A")
	withActive.activateInitialTab(0) // Active already set

	badInitial := NewTabs(WithTabsActive("missing"))
	if recovered := wsRecover(func() { badInitial.activateInitialTab(0) }); recovered == nil {
		t.Errorf("activateInitialTab with unknown ID should panic")
	}
}

// ---------------------------------------------------------------------------
// RichLog extras
// ---------------------------------------------------------------------------

func TestCoverageWidgetsRichLogExtras(t *testing.T) {
	var writeConfig richLogWriteConfig
	WithRichLogWriteAnimate(true)(&writeConfig)
	if !writeConfig.animate {
		t.Errorf("WithRichLogWriteAnimate did not set animate")
	}

	(&RichLog{}).Init(nil)
	log := NewRichLog(RichLogOption(nil), WidgetOption(nil), nil, WithID("log"))
	if log.ID() != "log" {
		t.Errorf("NewRichLog ID = %q", log.ID())
	}
	if log.MaxLinesReactive() == nil || log.MinWidthReactive() == nil || log.WrapReactive() == nil ||
		log.HighlightReactive() == nil || log.MarkupReactive() == nil || log.AutoScrollReactive() == nil {
		t.Errorf("RichLog reactive getters nil")
	}
	maxLines := 5
	if err := log.SetMaxLines(&maxLines); err != nil || log.MaxLines() == nil || *log.MaxLines() != 5 {
		t.Errorf("SetMaxLines = %v %v", log.MaxLines(), err)
	}
	if err := log.SetMaxLines(nil); err != nil || log.MaxLines() != nil {
		t.Errorf("SetMaxLines(nil) = %v %v", log.MaxLines(), err)
	}
	if err := log.SetMinWidth(10); err != nil || log.MinWidth() != 10 {
		t.Errorf("SetMinWidth = %d %v", log.MinWidth(), err)
	}
	if err := log.SetWrap(true); err != nil || !log.Wrap() {
		t.Errorf("SetWrap = %v %v", log.Wrap(), err)
	}
	if err := log.SetHighlight(true); err != nil || !log.Highlight() {
		t.Errorf("SetHighlight = %v %v", log.Highlight(), err)
	}
	if err := log.SetMarkup(true); err != nil || !log.Markup() {
		t.Errorf("SetMarkup = %v %v", log.Markup(), err)
	}
	if err := log.SetAutoScroll(false); err != nil || log.AutoScroll() {
		t.Errorf("SetAutoScroll = %v %v", log.AutoScroll(), err)
	}

	// Nil receiver guards.
	var nilLog *RichLog
	if nilLog.MaxLines() != nil || nilLog.SetMaxLines(nil) != nil || nilLog.MinWidth() != 0 ||
		nilLog.SetMinWidth(1) != nil || nilLog.Wrap() || nilLog.SetWrap(true) != nil ||
		nilLog.Highlight() || nilLog.SetHighlight(true) != nil || nilLog.Markup() ||
		nilLog.SetMarkup(true) != nil || nilLog.AutoScroll() || nilLog.SetAutoScroll(true) != nil ||
		nilLog.Lines() != nil || nilLog.LineCount() != 0 {
		t.Errorf("nil RichLog guards wrong")
	}

	// Uninitialised guards.
	empty := &RichLog{}
	if empty.MaxLines() != nil || empty.SetMaxLines(nil) != nil || empty.MinWidth() != 0 ||
		empty.SetMinWidth(1) != nil || empty.Wrap() || empty.SetWrap(true) != nil ||
		empty.Highlight() || empty.SetHighlight(true) != nil || empty.Markup() ||
		empty.SetMarkup(true) != nil || empty.AutoScroll() || empty.SetAutoScroll(true) != nil ||
		empty.Lines() != nil || empty.LineCount() != 0 {
		t.Errorf("uninitialised RichLog guards wrong")
	}

	// OnResize ignores nil events, zero width, and later resizes.
	log.OnResize(nil)
	log.OnResize(&Resize{Size: txgeom.Size{Width: 0}})
	if log.sizeKnown {
		t.Errorf("OnResize zero width marked sizeKnown")
	}
	log.OnResize(&Resize{Size: txgeom.Size{Width: 20}})
	if !log.sizeKnown {
		t.Errorf("OnResize did not mark sizeKnown")
	}
	log.OnResize(&Resize{Size: txgeom.Size{Width: 30}})

	// MakeRenderable panics on malformed markup when markup is enabled.
	markupLog := NewRichLog(WithRichLogMarkup(true))
	if recovered := wsRecover(func() { markupLog.MakeRenderable("[bold]unclosed[/italic]") }); recovered == nil {
		t.Errorf("MakeRenderable malformed markup did not panic")
	}

	// writeInternal falls back to a console when no app is attached, and can
	// append a blank strip when the renderable produces no lines.
	internal := NewRichLog()
	internal.writeInternal("", richLogWriteConfig{})
	if internal.LineCount() == 0 {
		t.Errorf("writeInternal empty produced no lines")
	}
	content := NewRichLog(WithRichLogWrap(false))
	content.writeInternal("hello", richLogWriteConfig{expand: true, shrink: true})
	if content.LineCount() == 0 {
		t.Errorf("writeInternal text produced no lines")
	}
}

// ---------------------------------------------------------------------------
// DirectoryTree helpers and edge cases
// ---------------------------------------------------------------------------

type cwaDirTreeFilter struct {
	DirectoryTree
	paths []string
}

func (d *cwaDirTreeFilter) FilterPaths(paths []string) []string { return d.paths }

type cwaDirTreeBadFilter struct {
	DirectoryTree
}

func (d *cwaDirTreeBadFilter) FilterPaths(paths []string) int { return 1 }

type cwaDirTreeBadValidate struct {
	DirectoryTree
}

func (d *cwaDirTreeBadValidate) ValidatePath(path string) int { return 1 }

func TestCoverageWidgetsDirectoryTreeHelpers(t *testing.T) {
	// Message Control nil cases.
	if got := NewDirectoryTreeFileSelected(nil, "x").Control(); got != nil {
		t.Errorf("file selected nil node Control = %v", got)
	}
	if got := NewDirectoryTreeDirectorySelected(nil, "x").Control(); got != nil {
		t.Errorf("directory selected nil node Control = %v", got)
	}

	// Embedded Init hooks and uninitialised guards.
	(&DirectoryTree{}).Init(nil)
	zeroTree := &DirectoryTree{}
	zeroTree.initDirectoryTree(nil, ".", nil)
	if zeroTree.DOMAllowSelect() {
		t.Errorf("DirectoryTree DOMAllowSelect should be false")
	}
	if got := (*DirectoryTree)(nil).Path(); got != "" {
		t.Errorf("nil DirectoryTree Path = %q", got)
	}
	if got := (&DirectoryTree{}).Path(); got != "" {
		t.Errorf("uninitialised DirectoryTree Path = %q", got)
	}
	tree := NewDirectoryTree(t.TempDir(), WithID("tree"))
	if tree.PathReactive() == nil || tree.Path() == "" {
		t.Errorf("DirectoryTree path/reactive wrong: %q", tree.Path())
	}
	if tree.Path() == "" {
		t.Errorf("DirectoryTree Path empty")
	}
	if got := tree.dispatchValidatePath("abc"); got != "abc" {
		t.Errorf("dispatchValidatePath = %q", got)
	}
	badValidate := &cwaDirTreeBadValidate{}
	badValidate.InitDirectoryTree(badValidate, ".")
	if got := badValidate.dispatchValidatePath("abc"); got != "abc" {
		t.Errorf("bad override dispatchValidatePath = %q", got)
	}
	tree.dispatchWatchPath("changed-before-mount")

	// watchPathNow with nil root.
	(&DirectoryTree{}).watchPathNow()

	// directoryTreePathName.
	for _, test := range []struct {
		path string
		want string
	}{
		{"", ""},
		{".", ""},
		{string(filepath.Separator), ""},
		{filepath.Join("some", "dir", "leaf"), "leaf"},
	} {
		if got := directoryTreePathName(test.path); got != test.want {
			t.Errorf("directoryTreePathName(%q) = %q, want %q", test.path, got, test.want)
		}
	}

	// directoryTreeExpandUser.
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if got := directoryTreeExpandUser("~"); got != home {
			t.Errorf("directoryTreeExpandUser(~) = %q, want %q", got, home)
		}
		if got := directoryTreeExpandUser("~/sub"); got != filepath.Join(home, "sub") {
			t.Errorf("directoryTreeExpandUser(~/sub) = %q", got)
		}
		if got := directoryTreeExpandUser(`~\sub`); got != filepath.Join(home, "sub") {
			t.Errorf("directoryTreeExpandUser(~\\sub) = %q", got)
		}
	}
	if got := directoryTreeExpandUser("~user/x"); got != "~user/x" {
		t.Errorf("directoryTreeExpandUser(~user) = %q", got)
	}
	if got := directoryTreeExpandUser("plain"); got != "plain" {
		t.Errorf("directoryTreeExpandUser(plain) = %q", got)
	}

	// directoryTreeResolve / SafeIsDir / Content.
	if got := directoryTreeResolve("."); !filepath.IsAbs(got) {
		t.Errorf("directoryTreeResolve(.) = %q, want absolute", got)
	}
	if directoryTreeSafeIsDir(filepath.Join(t.TempDir(), "missing")) {
		t.Errorf("missing path should not be a directory")
	}
	dir := t.TempDir()
	if !directoryTreeSafeIsDir(dir) {
		t.Errorf("temp dir should be a directory")
	}
	if got := directoryTreeContent(filepath.Join(dir, "missing")); got != nil {
		t.Errorf("missing content = %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := directoryTreeContent(dir); len(got) != 2 {
		t.Errorf("content = %v, want 2 entries", got)
	}

	// dispatchFilterPaths base and overridden.
	if got := tree.dispatchFilterPaths([]string{"a"}); len(got) != 1 || got[0] != "a" {
		t.Errorf("base dispatchFilterPaths = %v", got)
	}
	badFilter := &cwaDirTreeBadFilter{}
	badFilter.InitDirectoryTree(badFilter, dir)
	if got := badFilter.dispatchFilterPaths([]string{"a"}); len(got) != 1 || got[0] != "a" {
		t.Errorf("bad filter fallback = %v", got)
	}
	filter := &cwaDirTreeFilter{paths: []string{filepath.Join(dir, "Z"), filepath.Join(dir, "z")}}
	filter.InitDirectoryTree(filter, dir)
	if got := filter.loadDirectory(&TreeNode{Data: &DirEntry{Path: dir}}); len(got) != 2 {
		t.Errorf("filtered loadDirectory = %v", got)
	}

	// loadDirectory without entry.
	if got := tree.loadDirectory(nil); got != nil {
		t.Errorf("loadDirectory(nil) = %v", got)
	}
	if got := tree.loadDirectory(&TreeNode{Data: "not an entry"}); got != nil {
		t.Errorf("loadDirectory(no entry) = %v", got)
	}

	// directoryTreeEntry variants.
	if directoryTreeEntry(nil) != nil {
		t.Errorf("directoryTreeEntry(nil) should be nil")
	}
	if got := directoryTreeEntry(&TreeNode{Data: &DirEntry{Path: "p"}}); got == nil || got.Path != "p" {
		t.Errorf("directoryTreeEntry(pointer) = %v", got)
	}
	if got := directoryTreeEntry(&TreeNode{Data: DirEntry{Path: "v"}}); got == nil || got.Path != "v" {
		t.Errorf("directoryTreeEntry(value) = %v", got)
	}
	if got := directoryTreeEntry(&TreeNode{Data: 42}); got != nil {
		t.Errorf("directoryTreeEntry(unknown) = %v", got)
	}

	// AddToLoadQueue / ClearNode / ResetNode / ReloadNode edge cases.
	if complete := tree.AddToLoadQueue(&TreeNode{}); complete == nil {
		t.Errorf("AddToLoadQueue nil await")
	}
	if got := tree.ClearNode(nil); got != tree {
		t.Errorf("ClearNode(nil) = %v", got)
	}
	if got := tree.ResetNode(nil, "x"); got != tree {
		t.Errorf("ResetNode(nil) = %v", got)
	}
	tree.ReloadNode(nil)

	// ProcessLabel variants.
	if got := tree.ProcessLabel("plain"); got == nil || got.Plain() != "plain" {
		t.Errorf("ProcessLabel string = %v", got)
	}
	if got := tree.ProcessLabel(richcore.NewText("rich")); got == nil || got.Plain() != "rich" {
		t.Errorf("ProcessLabel *core.Text = %v", got)
	}
	var nilRichText *richcore.Text
	if recovered := wsRecover(func() { tree.ProcessLabel(nilRichText) }); recovered == nil {
		t.Errorf("ProcessLabel nil *core.Text did not panic")
	}
	if recovered := wsRecover(func() { tree.ProcessLabel(42) }); recovered == nil {
		t.Errorf("ProcessLabel int did not panic")
	}

	// RenderLabel(nil) and nil-event handlers.
	if got := tree.RenderLabel(nil, richstyle.NullStyle(), richstyle.NullStyle()); got == nil || got.Plain() != "" {
		t.Errorf("RenderLabel(nil) = %v", got)
	}
	tree.OnTreeNodeExpanded(nil)
	tree.OnTreeNodeSelected(nil)
	tree.OnTreeNodeExpanded(NewTreeNodeExpanded(&TreeNode{}))
	tree.OnTreeNodeSelected(NewTreeNodeSelected(&TreeNode{}))
}

// ---------------------------------------------------------------------------
// TabbedContent extras
// ---------------------------------------------------------------------------

func TestCoverageWidgetsTabbedContentExtras(t *testing.T) {
	(&ContentTab{}).Init(nil)
	(&ContentTabs{}).Init(nil)

	tabs := NewContentTabs(
		nil,
		WithTabsActive("pane1"),
		TabsOption(nil),
		WidgetOption(nil),
		nil,
		"Label",
		NewContentTab("CT", "pane1"),
	)
	if tabs.DOMCSSTypeName() != "ContentTabs" || tabs.TabbedContent() != nil {
		t.Errorf("NewContentTabs metadata wrong")
	}
	if (*ContentTabs)(nil).TabbedContent() != nil {
		t.Errorf("nil ContentTabs TabbedContent should be nil")
	}
	if _, err := tabs.GetContentTab("missing"); err == nil {
		t.Errorf("unattached ContentTabs.GetContentTab should error")
	}

	// Messages.
	if got := (*TabbedContentTabActivated)(nil).Control(); got != nil {
		t.Errorf("nil TabbedContentTabActivated Control = %v", got)
	}
	if got := (*TabbedContentCleared)(nil).Control(); got != nil {
		t.Errorf("nil TabbedContentCleared Control = %v", got)
	}
	activated := NewTabbedContentTabActivated(nil, nil)
	if activated.Pane != nil {
		t.Errorf("activated pane with nil args should be nil")
	}
	if NewTabbedContentCleared(nil).Control().(*TabbedContent) != nil {
		t.Errorf("cleared Control with nil tc should wrap nil")
	}

	(&TabbedContent{}).Init(nil)
	tc := NewTabbedContent(
		WithTabbedContentInitial("pane1"),
		WithTabbedContentPanes(NewTabPane("Pane", WithID("pane1"))),
		NewTabPane("Direct", WithID("pane2")),
		TabbedContentOption(nil),
		WidgetOption(nil),
		nil,
		"Title",
		WithID("tc"),
	)
	if tc.ID() != "tc" || !tc.DOMAllowMaximize() {
		t.Errorf("NewTabbedContent metadata wrong")
	}
	if tc.Active() != "" {
		t.Errorf("unattached TabbedContent Active = %q", tc.Active())
	}
	if got := (*TabbedContent)(nil).Active(); got != "" {
		t.Errorf("nil TabbedContent Active = %q", got)
	}
	if (&TabbedContent{}).Active() != "" {
		t.Errorf("uninitialised TabbedContent Active should be empty")
	}
	if tc.ActiveReactive() == nil {
		t.Errorf("TabbedContent ActiveReactive nil")
	}
	if tc.validateActive("x") == nil {
		t.Errorf("unattached validateActive should error")
	}
	if err := tc.validateActive(""); err != nil {
		t.Errorf("validateActive empty err = %v", err)
	}
	if tc.ActivePane() != nil {
		t.Errorf("unattached ActivePane should be nil")
	}
	if tc.TabCount() != 0 {
		t.Errorf("unattached TabCount = %d", tc.TabCount())
	}
	if tc.contentTabs() != nil || tc.contentSwitcher() != nil {
		t.Errorf("unattached contentTabs/contentSwitcher should be nil")
	}
	tc.ComposeAddChild(NewStatic("composed"))
	if len(tc.tabContent) == 0 {
		t.Errorf("ComposeAddChild did not append")
	}
	if tc.isAssociatedTabs(nil) || tc.isAssociatedTabs(NewTabs()) {
		t.Errorf("isAssociatedTabs false cases wrong")
	}

	// Compose on unattached TabbedContent produces tabs and switcher.
	if composed := tc.Compose(); len(composed) != 2 {
		t.Errorf("Compose result = %v", composed)
	}

	// AddPane errors and unattached guards.
	if complete, err := tc.AddPane(nil); err == nil || complete != nil {
		t.Errorf("AddPane(nil) = %v, %v", complete, err)
	}
	if complete, err := tc.AddPane(NewTabPane("P", WithID("p"))); err == nil || complete != nil {
		t.Errorf("AddPane unattached = %v, %v", complete, err)
	}

	// Event handlers with nil events and absent children.
	tc.OnTabsTabActivated(nil)
	tc.OnTabPaneFocused(nil)
	tc.OnTabPaneFocused(&TabPaneFocused{})
	tc.OnTabsCleared(nil)
	tc.OnTabsTabDisabled(nil)
	tc.OnTabsTabDisabled(&TabsTabDisabled{})
	tc.OnTabPaneDisabled(nil)
	tc.OnTabPaneDisabled(&TabPaneDisabled{})
	tc.OnTabsTabEnabled(nil)
	tc.OnTabsTabEnabled(&TabsTabEnabled{})
	tc.OnTabPaneEnabled(nil)
	tc.OnTabPaneEnabled(&TabPaneEnabled{})
	tc.WatchActive("")
	tc.WatchActive("x")

	// Associating ContentTabs with tc allows event dispatch to reach further.
	associated := NewContentTabs(tc, WithTabsActive("pane1"))
	tc.OnTabsTabActivated(NewTabsTabActivated(&associated.Tabs, nil))
	tc.OnTabsCleared(NewTabsCleared(&associated.Tabs))
	tc.WatchActive("x")

	// GetTab / GetPane argument errors.
	if _, err := tc.GetTab(nil); err == nil {
		t.Errorf("GetTab(nil) should error")
	}
	var nilPane *TabPane
	if _, err := tc.GetTab(nilPane); err == nil {
		t.Errorf("GetTab(nil *TabPane) should error")
	}
	var nilContent *ContentTab
	if _, err := tc.GetTab(nilContent); err == nil {
		t.Errorf("GetTab(nil *ContentTab) should error")
	}
	if _, err := tc.GetTab(NewContentTab("CT", "pane1")); err == nil {
		t.Errorf("GetTab unattached with ContentTab should error")
	}
	if _, err := tc.GetPane(nil); err == nil {
		t.Errorf("GetPane(nil) should error")
	}
	if _, err := tc.GetPane(NewContentTab("CT", "")); err == nil {
		t.Errorf("GetPane ContentTab without ID should error")
	}
	if _, err := tc.GetPane(NewContentTab("CT", "pane1")); err == nil {
		t.Errorf("GetPane unattached should error")
	}

	// DisableTab / EnableTab / HideTab / ShowTab absent ContentTabs errors.
	if err := tc.DisableTab("x"); err == nil {
		t.Errorf("DisableTab unattached should error")
	}
	if err := tc.EnableTab("x"); err == nil {
		t.Errorf("EnableTab unattached should error")
	}
	if err := tc.HideTab("x"); err == nil {
		t.Errorf("HideTab unattached should error")
	}
	if err := tc.ShowTab("x"); err == nil {
		t.Errorf("ShowTab unattached should error")
	}
}

// ---------------------------------------------------------------------------
// Select helpers and edge cases
// ---------------------------------------------------------------------------

func TestCoverageWidgetsSelectExtras(t *testing.T) {
	if got := SelectNULL.GoString(); got != "Select.NULL" {
		t.Errorf("NoSelection.GoString = %q", got)
	}
	if got := (*InvalidSelectValueError)(nil).Error(); got != "" {
		t.Errorf("nil InvalidSelectValueError = %q", got)
	}
	if got := (*EmptySelectError)(nil).Error(); got != "" {
		t.Errorf("nil EmptySelectError = %q", got)
	}
	if got := selectValueRepr(true); got != "True" {
		t.Errorf("selectValueRepr(true) = %q", got)
	}
	if got := selectValueRepr(false); got != "False" {
		t.Errorf("selectValueRepr(false) = %q", got)
	}
	if got := selectValueRepr(NoSelection{}); got != "Select.NULL" {
		t.Errorf("selectValueRepr(NoSelection value) = %q", got)
	}

	// selectValueEqual branches.
	if selectValueEqual("x", 1) {
		t.Errorf("string should not equal number")
	}
	if !selectValueEqual([]int{1, 2}, []int{1, 2}) {
		t.Errorf("deep equal slices should be equal")
	}
	if selectValueEqual([]int{1}, []string{"1"}) {
		t.Errorf("different slice types should not be equal")
	}
	if !selectValueEqual(1, int64(1)) {
		t.Errorf("numeric equality across types failed")
	}

	// selectNumber covers all numeric kinds.
	numeric := []any{int(1), int8(1), int16(1), int32(1), int64(1), uint(1), uint8(1), uint16(1), uint32(1), uint64(1), float32(1), float64(1)}
	for _, value := range numeric {
		if got, ok := selectNumber(value); !ok || got != 1 {
			t.Errorf("selectNumber(%T) = %v %v", value, got, ok)
		}
	}
	if _, ok := selectNumber("x"); ok {
		t.Errorf("selectNumber(string) should fail")
	}

	// NonSelectableStatic Init hook.
	(&NonSelectableStatic{}).Init(nil)

	// SelectCurrent.
	(&SelectCurrent{}).Init(nil)
	if (&SelectCurrent{}).HasValueReactive() != nil {
		t.Errorf("uninitialised SelectCurrent HasValueReactive should be nil")
	}
	var nilCurrent *SelectCurrent
	nilCurrent.Update("x")
	current := NewSelectCurrent("Pick")
	if current.HasValueReactive() == nil {
		t.Errorf("SelectCurrent HasValueReactive nil")
	}

	// SelectOverlay Init hooks and search.
	(&SelectOverlay{}).Init(nil)
	zeroOverlay := &SelectOverlay{}
	zeroOverlay.initSelectOverlay(nil, true, nil)
	overlay := NewSelectOverlay()
	overlay.options = []*Option{
		nil,
		{Prompt: (*richcore.Text)(nil)},
		{Prompt: *richcore.NewText("Alpha")},
		{Prompt: "Beta"},
		{Prompt: 42},
	}
	if match := overlay.findSearchMatch("alp"); match == nil || *match != 2 {
		t.Errorf("findSearchMatch(alp) = %v", match)
	}
	overlay.OnOptionListOptionSelected(nil)

	// WithSelectTooltip.
	if fn := WithSelectTooltip("tip"); fn == nil {
		t.Errorf("WithSelectTooltip nil")
	}

	// Select messages.
	if got := (*SelectChanged)(nil).Control(); got != nil {
		t.Errorf("nil SelectChanged Control = %v", got)
	}

	// Select Init hook and constructors.
	(&Select{}).Init(nil)
	if (&Select{}).DOMAllowSelect() {
		t.Errorf("Select DOMAllowSelect should be false")
	}
	withTooltip, err := NewSelectChecked([]SelectOption{{Prompt: "A", Value: "a"}},
		WithSelectTooltip("tooltip"), WidgetOption(nil), nil, WithSelectPrompt("Choose"))
	if err != nil {
		t.Fatalf("NewSelectChecked tooltip err = %v", err)
	}
	if tip, _ := withTooltip.Tooltip().(string); tip != "tooltip" {
		t.Errorf("Select tooltip = %q", tip)
	}
	if withTooltip.ExpandedReactive() == nil || withTooltip.PromptReactive() == nil ||
		withTooltip.ValueReactive() == nil || withTooltip.CompactReactive() == nil {
		t.Errorf("Select reactive getters nil")
	}
	if got := SelectFromValues([]any{1, 2}); got == nil {
		t.Errorf("SelectFromValues nil")
	}

	// SetValue recovers InvalidSelectValueError but re-panics other panics.
	if setErr := withTooltip.SetValue("nope"); setErr == nil {
		t.Errorf("SetValue invalid should error")
	}

	// setupOptionsRenderables with nil overlay; initSelectedOption with
	// allow_blank false.
	(&Select{}).setupOptionsRenderables()
	noBlank, err := NewSelectChecked([]SelectOption{{Prompt: "A", Value: "a"}}, WithSelectAllowBlank(false))
	if err != nil {
		t.Fatalf("NewSelectChecked noBlank err = %v", err)
	}
	noBlank.initSelectedOption(SelectNULL)
	if noBlank.Value() != "a" {
		t.Errorf("initSelectedOption noBlank value = %v", noBlank.Value())
	}

	// dispatch/watch helpers.
	base := NewSelect([]SelectOption{{Prompt: "One", Value: 1}})
	base.dispatchWatchValue(1)
	base.dispatchWatchExpanded(false)
	base.WatchExpanded(false)
	base.dispatchWatchPrompt("Prompt")
	base.OnSelectOverlayUpdateSelection(nil)
	base.OnSelectOverlayUpdateSelection(NewSelectOverlayUpdateSelection(99))

	// WatchPrompt mounted branches.
	mountedNoBlank, _ := NewSelectChecked([]SelectOption{{Prompt: "A", Value: "a"}}, WithSelectAllowBlank(false))
	mountedNoBlank.Compose()
	mountedNoBlank.setMounted()
	mountedNoBlank.WatchPrompt("Changed") // current != nil, allow_blank false returns
	mountedNoBlank.current = nil
	mountedNoBlank.WatchPrompt("Changed") // allow_blank false returns

	// SetOptions error when allow_blank is false and no options are given.
	if err := (&Select{}).SetOptions(nil); err == nil {
		t.Errorf("SetOptions empty without allow_blank should error")
	}
}

// ---------------------------------------------------------------------------
// ProgressBar helpers and edge cases
// ---------------------------------------------------------------------------

type cwaCustomProgressClock struct{ t float64 }

func (c *cwaCustomProgressClock) Time() float64 { return c.t }
func (c *cwaCustomProgressClock) Reset()        {}

type cwaAnimStringHost struct {
	cwaFakeHost
	level string
}

func (h *cwaAnimStringHost) AnimationLevel() string { return h.level }

type cwaBarWatch1 struct{ ProgressBarBar }

func (b *cwaBarWatch1) WatchPercentage(percentage *float64) {}

type cwaBarWatch2 struct{ ProgressBarBar }

func (b *cwaBarWatch2) WatchPercentage(oldValue, value *float64) {}

type cwaProgTotalOverride struct{ ProgressBar }

func (p *cwaProgTotalOverride) ValidateTotal(total *float64) *float64 {
	if total == nil {
		return nil
	}
	value := *total + 10
	return &value
}

type cwaProgTotalBad struct{ ProgressBar }

func (p *cwaProgTotalBad) ValidateTotal(total *float64) string { return "bad" }

type cwaProgWatchTotal1 struct{ ProgressBar }

func (p *cwaProgWatchTotal1) WatchTotal(total *float64) {}

type cwaProgWatchTotal2 struct{ ProgressBar }

func (p *cwaProgWatchTotal2) WatchTotal(oldTotal, total *float64) {}

type cwaProgWatchProgress1 struct{ ProgressBar }

func (p *cwaProgWatchProgress1) WatchProgress(progress float64) {}

type cwaProgWatchProgress2 struct{ ProgressBar }

func (p *cwaProgWatchProgress2) WatchProgress(oldProgress, progress float64) {}

type cwaProgComputeGood struct{ ProgressBar }

func (p *cwaProgComputeGood) ComputePercentage() *float64 {
	value := 0.5
	return &value
}

type cwaProgComputeBad struct{ ProgressBar }

func (p *cwaProgComputeBad) ComputePercentage() string { return "bad" }

func TestCoverageWidgetsProgressBarExtras(t *testing.T) {
	// Clock helpers.
	if cloneProgressClock(nil) != nil {
		t.Errorf("cloneProgressClock(nil) should be nil")
	}
	if cloneProgressClock((*Clock)(nil)) != nil {
		t.Errorf("cloneProgressClock(nil *Clock) should be nil")
	}
	if cloneProgressClock(NewClock()) == nil {
		t.Errorf("cloneProgressClock(*Clock) nil")
	}
	if cloneProgressClock((*MockClock)(nil)) != nil {
		t.Errorf("cloneProgressClock(nil *MockClock) should be nil")
	}
	if cloneProgressClock(NewMockClock()) == nil {
		t.Errorf("cloneProgressClock(*MockClock) nil")
	}
	customClock := &cwaCustomProgressClock{t: 3}
	if cloneProgressClock(customClock) != customClock {
		t.Errorf("cloneProgressClock(custom clock) should pass through")
	}
	if cloneProgressClock(42) != nil {
		t.Errorf("cloneProgressClock(int) should be nil")
	}
	if progressClockOrDefault(nil) == nil || progressClockOrDefault(42) == nil {
		t.Errorf("progressClockOrDefault returned nil")
	}

	// widgetAnimationLevel.
	if got := widgetAnimationLevel(nil); got != txcontracts.AnimationLevelFull {
		t.Errorf("widgetAnimationLevel(nil) = %v", got)
	}
	if got := widgetAnimationLevel(&cwaAnimStringHost{level: "none"}); got != txcontracts.AnimationLevelNone {
		t.Errorf("widgetAnimationLevel(string provider) = %v", got)
	}
	if got := widgetAnimationLevel(struct{}{}); got != txcontracts.AnimationLevelFull {
		t.Errorf("widgetAnimationLevel(plain) = %v", got)
	}
	if got := widgetAnimationLevel(&App{}); got != (&App{}).AnimationLevel() {
		t.Errorf("widgetAnimationLevel(App) = %v", got)
	}

	// ProgressBarBar.
	(&ProgressBarBar{}).Init(nil)
	var nilBar *ProgressBarBar
	if nilBar.Percentage() != nil || nilBar.SetPercentage(nil) != nil ||
		nilBar.Gradient() != nil || nilBar.SetGradient(nil) != nil {
		t.Errorf("nil ProgressBarBar guards wrong")
	}
	emptyBar := &ProgressBarBar{}
	if emptyBar.Percentage() != nil || emptyBar.SetPercentage(nil) != nil || emptyBar.PercentageReactive() != nil ||
		emptyBar.Gradient() != nil || emptyBar.SetGradient(nil) != nil || emptyBar.GradientReactive() != nil {
		t.Errorf("uninitialised ProgressBarBar guards wrong")
	}
	bar := NewProgressBarBar(ProgressBarBarOption(nil), WidgetOption(nil))
	if bar.PercentageReactive() == nil || bar.GradientReactive() == nil {
		t.Errorf("ProgressBarBar reactive getters nil")
	}
	if got := emptyBar.RenderIndeterminate(); got == nil {
		t.Errorf("RenderIndeterminate nil")
	}
	if got := (&ProgressBarBar{}).newBarRenderable(); got == nil {
		t.Errorf("newBarRenderable nil")
	}
	bar1 := &cwaBarWatch1{}
	bar1.Init(bar1)
	bar1.dispatchWatchPercentage(widgetOptFloat{}, widgetOptFloatOf(0.5))
	bar2 := &cwaBarWatch2{}
	bar2.Init(bar2)
	bar2.dispatchWatchPercentage(widgetOptFloat{}, widgetOptFloatOf(0.5))
	baseBar := NewProgressBarBar()
	baseBar.dispatchWatchPercentage(widgetOptFloat{}, widgetOptFloatOf(0.5))

	// PercentageStatus.
	(&PercentageStatus{}).Init(nil)
	var nilPct *PercentageStatus
	if nilPct.Percentage() != nil || nilPct.SetPercentage(nil) != nil {
		t.Errorf("nil PercentageStatus guards wrong")
	}
	emptyPct := &PercentageStatus{}
	if emptyPct.Percentage() != nil || emptyPct.SetPercentage(nil) != nil || emptyPct.PercentageReactive() != nil {
		t.Errorf("uninitialised PercentageStatus guards wrong")
	}
	pct := NewPercentageStatus()
	if pct.PercentageReactive() == nil {
		t.Errorf("PercentageStatus reactive nil")
	}

	// ETAStatus.
	(&ETAStatus{}).Init(nil)
	var nilEta *ETAStatus
	if nilEta.ETA() != nil || nilEta.SetETA(nil) != nil {
		t.Errorf("nil ETAStatus guards wrong")
	}
	emptyEta := &ETAStatus{}
	if emptyEta.ETA() != nil || emptyEta.SetETA(nil) != nil || emptyEta.ETAReactive() != nil {
		t.Errorf("uninitialised ETAStatus guards wrong")
	}
	etaStatus := NewETAStatus()
	if etaStatus.ETAReactive() == nil {
		t.Errorf("ETAStatus reactive nil")
	}

	// WithProgressBarRenderable option.
	renderCfg := progressBarConfig{}
	var factoryCalled bool
	WithProgressBarRenderable(func(opts ...BarOption) *Bar {
		factoryCalled = true
		return NewBar(opts...)
	})(&renderCfg)
	if renderCfg.barRenderable == nil {
		t.Fatalf("WithProgressBarRenderable did not set factory")
	}
	if got := renderCfg.barRenderable(); got == nil || !factoryCalled {
		t.Errorf("custom bar renderable = %v called=%v", got, factoryCalled)
	}

	// ProgressBar Init and option/clock paths.
	(&ProgressBar{}).Init(nil)
	var nilProg *ProgressBar
	if nilProg.Progress() != 0 || nilProg.SetProgress(1) != nil ||
		nilProg.Total() != nil || nilProg.SetTotal(nil) != nil ||
		nilProg.Percentage() != nil || nilProg.DisplayETA() != nil ||
		nilProg.Gradient() != nil || nilProg.SetGradient(nil) != nil {
		t.Errorf("nil ProgressBar guards wrong")
	}
	emptyProg := &ProgressBar{}
	if emptyProg.Progress() != 0 || emptyProg.SetProgress(1) != nil || emptyProg.ProgressReactive() != nil ||
		emptyProg.Total() != nil || emptyProg.SetTotal(nil) != nil || emptyProg.TotalReactive() != nil ||
		emptyProg.Percentage() != nil || emptyProg.PercentageReactive() != nil || emptyProg.DisplayETA() != nil ||
		emptyProg.Gradient() != nil || emptyProg.SetGradient(nil) != nil || emptyProg.GradientReactive() != nil {
		t.Errorf("uninitialised ProgressBar guards wrong")
	}
	clockPtr := NewClock()
	totalValue := 10.0
	grad, err := txcolor.NewGradient([]txcolor.GradientStop{
		{Position: 0, Color: txcolor.NewColor(255, 0, 0)},
		{Position: 1, Color: txcolor.NewColor(0, 0, 255)},
	})
	if err != nil {
		t.Fatalf("NewGradient err = %v", err)
	}
	prog := NewProgressBar(
		WidgetOption(nil),
		WithID("pb"),
		ProgressBarOption(nil),
		float64(5),
		float32(6),
		int(7),
		&totalValue,
		WithProgressBarClock(clockPtr),
		WithProgressBarGradient(grad),
		WithProgressBarRenderable(NewBar),
		nil,
		"ignored",
	)
	if prog.ID() != "pb" {
		t.Errorf("NewProgressBar ID = %q", prog.ID())
	}
	if prog.ProgressReactive() == nil || prog.TotalReactive() == nil || prog.PercentageReactive() == nil || prog.GradientReactive() == nil {
		t.Errorf("ProgressBar reactive getters nil")
	}
	NewProgressBar(WithProgressBarClock((*Clock)(nil)))
	NewProgressBar(WithProgressBarClock(NewMockClock()))
	NewProgressBar(WithProgressBarClock((*MockClock)(nil)))
	NewProgressBar(WithProgressBarClock(&cwaCustomProgressClock{t: 1}))
	NewProgressBar(WithProgressBarClock("unsupported"))

	// Subclass dispatch overrides.
	totalOverride := &cwaProgTotalOverride{}
	totalOverride.Init(totalOverride)
	gotTotal := totalOverride.dispatchValidateTotal(widgetOptFloatOf(5))
	if !gotTotal.valid || gotTotal.value != 15 {
		t.Errorf("ValidateTotal override = %+v", gotTotal)
	}
	totalBad := &cwaProgTotalBad{}
	totalBad.Init(totalBad)
	if got := totalBad.dispatchValidateTotal(widgetOptFloatOf(-2)); !got.valid || got.value != 0 {
		t.Errorf("ValidateTotal bad override fallback = %+v", got)
	}
	watchTotal1 := &cwaProgWatchTotal1{}
	watchTotal1.Init(watchTotal1)
	watchTotal1.dispatchWatchTotal(widgetOptFloat{}, widgetOptFloatOf(3))
	watchTotal2 := &cwaProgWatchTotal2{}
	watchTotal2.Init(watchTotal2)
	watchTotal2.dispatchWatchTotal(widgetOptFloat{}, widgetOptFloatOf(3))
	baseProg := NewProgressBar()
	baseProg.dispatchWatchTotal(widgetOptFloat{}, widgetOptFloatOf(3))
	watchProgress1 := &cwaProgWatchProgress1{}
	watchProgress1.Init(watchProgress1)
	watchProgress1.dispatchWatchProgress(0, 1)
	watchProgress2 := &cwaProgWatchProgress2{}
	watchProgress2.Init(watchProgress2)
	watchProgress2.dispatchWatchProgress(0, 1)
	baseProg.dispatchWatchProgress(0, 1)
	computeGood := &cwaProgComputeGood{}
	computeGood.Init(computeGood)
	if got := computeGood.computePercentage(); got == nil || *got != 0.5 {
		t.Errorf("ComputePercentage override = %v", got)
	}
	computeBad := &cwaProgComputeBad{}
	computeBad.Init(computeBad)
	if got := computeBad.computePercentage(); got != nil {
		t.Errorf("ComputePercentage bad override = %v", got)
	}
	_ = baseProg.computePercentage()

	// Compose includes the ETA status when _display_eta is set.
	displayEta := NewProgressBar()
	_ = displayEta.Percentage() // settle reactive initialization watchers
	if err := displayEta.displayEtaReactive.SetRaw(widgetOptIntOf(42)); err != nil {
		t.Fatalf("SetRaw displayEta err = %v", err)
	}
	if children := displayEta.Compose(); len(children) != 3 {
		t.Errorf("Compose with ETA children = %v", children)
	}
	if etaWidget := displayEta.etaWidget; etaWidget == nil || etaWidget.ETA() == nil || *etaWidget.ETA() != 42 {
		t.Errorf("Compose ETA status = %v eta=%v", etaWidget, etaWidget.ETA())
	}

	// OnMount sets up the ETA interval.
	mountProg := NewProgressBar()
	mountProg.OnMount(&Mount{})
}

// ---------------------------------------------------------------------------
// SparklineWidget and Toast extras
// ---------------------------------------------------------------------------

func TestCoverageWidgetsSparklineExtras(t *testing.T) {
	if got := sparklineWidgetMax(nil); got != 0 {
		t.Errorf("sparklineWidgetMax(nil) = %v", got)
	}
	if got := sparklineWidgetMax([]float64{3, 1, 2}); got != 3 {
		t.Errorf("sparklineWidgetMax = %v", got)
	}
	if color, err := sparklineWidgetParseColor((*txcolor.Color)(nil)); color != nil || err != nil {
		t.Errorf("parse nil *Color = %v %v", color, err)
	}
	baseColor := txcolor.NewColor(1, 2, 3)
	if color, err := sparklineWidgetParseColor(&baseColor); err != nil || color == nil || *color != baseColor {
		t.Errorf("parse *Color = %v %v", color, err)
	}
	if _, err := sparklineWidgetParseColor("not-a-color"); err == nil {
		t.Errorf("parse invalid color string should error")
	}
	if _, err := sparklineWidgetParseColor(123); err == nil {
		t.Errorf("parse invalid type should error")
	}

	(&SparklineWidget{}).Init(nil)
	if recovered := wsRecover(func() {
		NewSparklineWidget(nil, WithSparklineWidgetMaxColor("not-a-color"))
	}); recovered == nil {
		t.Errorf("NewSparklineWidget invalid max color did not panic")
	}
	// Data Bind error.
	dataOwner := NewWidget()
	dataDummy := txreactive.NewReactive(0)
	if err := dataDummy.Bind(dataOwner, "data"); err != nil {
		t.Fatalf("dummy data bind: %v", err)
	}
	if recovered := wsRecover(func() {
		s := &SparklineWidget{}
		s.initSparklineWidget(dataOwner, sparklineWidgetConfig{}, nil, nil)
	}); recovered == nil {
		t.Errorf("initSparklineWidget duplicate data bind did not panic")
	}
	// summary_function Bind error.
	summaryOwner := NewWidget()
	summaryDummy := txreactive.NewReactive(0)
	if err := summaryDummy.Bind(summaryOwner, "summary_function"); err != nil {
		t.Fatalf("dummy summary bind: %v", err)
	}
	if recovered := wsRecover(func() {
		s := &SparklineWidget{}
		s.initSparklineWidget(summaryOwner, sparklineWidgetConfig{}, nil, nil)
	}); recovered == nil {
		t.Errorf("initSparklineWidget duplicate summary bind did not panic")
	}

	if err := NewSparklineWidget(nil).SetMaxColor("not-a-color"); err == nil {
		t.Errorf("SetMaxColor invalid should error")
	}
	emptySpark := NewSparklineWidget(nil)
	if got := emptySpark.Render(); got == nil {
		t.Errorf("Render with nil data returned nil")
	}
	coloredSpark := NewSparklineWidget([]float64{1, 2}, WithSparklineWidgetMinColor(baseColor))
	if got := coloredSpark.Render(); got == nil {
		t.Errorf("Render with explicit min color returned nil")
	}
}

func TestCoverageWidgetsToastExtras(t *testing.T) {
	// identity / equality edge cases.
	if got := toastNotificationIdentity(Notification{}); got != "none" {
		t.Errorf("identity of zero notification = %q", got)
	}
	if got := toastNotificationKey(Notification{Identity: "k"}); got != "k" {
		t.Errorf("key = %q", got)
	}
	if !toastNotificationSame(Notification{}, Notification{}) {
		t.Errorf("zero notifications should match")
	}
	if toastNotificationSame(Notification{Message: "a"}, Notification{Message: "b"}) {
		t.Errorf("distinct notifications without identities should not match")
	}
	if !toastNotificationSame(Notification{Identity: "same", Message: "a"}, Notification{Identity: "same", Message: "b"}) {
		t.Errorf("notifications with the same identity should match")
	}
	if toastNotificationSame(Notification{Identity: "a"}, Notification{Identity: "b"}) {
		t.Errorf("notifications with different identities should not match")
	}
	if !toastNotificationIn(Notification{Identity: "x"}, []Notification{{Identity: "x"}}) {
		t.Errorf("toastNotificationIn should match identity")
	}
	if toastNotificationIn(Notification{Identity: "x"}, nil) {
		t.Errorf("toastNotificationIn(nil) = true")
	}
	if got := ToastRackToastID(Notification{}); got != "--textual-toast-none" {
		t.Errorf("ToastRackToastID(zero) = %q", got)
	}
	var nilRack *ToastRack
	nilRack.Show([]Notification{{Message: "ignored"}})
	if got := nilRack.ToastID(Notification{Identity: "i"}); got != "--textual-toast-i" {
		t.Errorf("nil rack ToastID = %q", got)
	}

	// Init hooks.
	(&ToastHolder{}).Init(nil)
	(&Toast{}).Init(nil)
	rackInit := &ToastRack{}
	rackInit.Init(nil)
	if rackInit.ID() != "" {
		t.Errorf("unexpected rack ID %q", rackInit.ID())
	}

	raisedAt := GetTime()
	// Toast.Render malformed markup panics.
	badMarkup := NewToast(Notification{
		Message:  "[bold]unclosed[/italic]",
		Severity: SeverityError,
		Timeout:  1,
		Markup:   true,
		RaisedAt: raisedAt,
	})
	if recovered := wsRecover(func() { badMarkup.Render() }); recovered == nil {
		t.Errorf("Toast.Render malformed markup did not panic")
	}

	// Expire without an app or parent removes the toast directly.
	toast := NewToast(Notification{Message: "bye", Timeout: 1, RaisedAt: raisedAt})
	toast.Expire()

	// Expire with an app calls Unnotify.
	app := &App{}
	appToast := NewToast(Notification{Message: "app", Timeout: 1, RaisedAt: raisedAt, Identity: "app-toast"})
	appToast.SetApp(app)
	appToast.Expire()

	// Toast.Notify / nil edge cases.
	if got := toastFromWidget(nil); got != nil {
		t.Errorf("toastFromWidget(nil) = %v", got)
	}
	if got := toastFromWidget(NewStatic("not toast")); got != nil {
		t.Errorf("toastFromWidget(Static) = %v", got)
	}
	directToast := NewToast(Notification{Message: "direct", Timeout: 1, RaisedAt: raisedAt})
	if got := toastFromWidget(directToast); got != directToast {
		t.Errorf("toastFromWidget(*Toast) = %v", got)
	}
}

type cwaBadMasked struct {
	MaskedInput
}

func (m *cwaBadMasked) ValidateValue(value string) (string, error) {
	if value == "" {
		return value, nil
	}
	return "", NewInputError("rejected")
}

func TestCoverageWidgetsMaskedInputExtras(t *testing.T) {
	// Python-style rune slicing helpers.
	sampleRunes := []rune("abcdef")
	if got := maskedRunesPrefix(sampleRunes, -2); got != "abcd" {
		t.Errorf("maskedRunesPrefix(-2) = %q", got)
	}
	if got := maskedRunesPrefix(sampleRunes, -99); got != "" {
		t.Errorf("maskedRunesPrefix(-99) = %q", got)
	}
	if got := maskedRunesPrefix(sampleRunes, 99); got != "abcdef" {
		t.Errorf("maskedRunesPrefix(99) = %q", got)
	}
	if got := maskedRunesSuffix(sampleRunes, -2); got != "ef" {
		t.Errorf("maskedRunesSuffix(-2) = %q", got)
	}
	if got := maskedRunesSuffix(sampleRunes, -99); got != "abcdef" {
		t.Errorf("maskedRunesSuffix(-99) = %q", got)
	}
	if got := maskedRunesSuffix(sampleRunes, 99); got != "" {
		t.Errorf("maskedRunesSuffix(99) = %q", got)
	}
	if got := maskedRunesSlice(sampleRunes, -3, 99); got != "def" {
		t.Errorf("maskedRunesSlice(-3, 99) = %q", got)
	}
	if got := maskedRunesSlice(sampleRunes, -99, 2); got != "ab" {
		t.Errorf("maskedRunesSlice(-99, 2) = %q", got)
	}
	if got := maskedRunesSlice(sampleRunes, 3, 1); got != "" {
		t.Errorf("maskedRunesSlice(3, 1) = %q", got)
	}

	// Constructor option variants: nil entries, InputOption, WidgetOption,
	// typed nil MaskedInputOption, positional value and placeholder.
	optioned, err := NewMaskedInputChecked(
		"99",
		nil,
		MaskedInputOption(nil),
		WithInputPlaceholder("p"),
		"12",
		"cc",
		WithID("cwa-masked-optioned"),
	)
	if err != nil {
		t.Fatalf("NewMaskedInputChecked options: %v", err)
	}
	if optioned.Value() != "12" {
		t.Errorf("optioned value = %q", optioned.Value())
	}
	if optioned.Placeholder() != "cc" {
		t.Errorf("optioned placeholder = %q, want cc", optioned.Placeholder())
	}
	if _, callErr := NewMaskedInputChecked("99", "a", "b", "c"); callErr == nil {
		t.Errorf("three positional strings should error")
	}
	if _, callErr := NewMaskedInputChecked("99", 42); callErr == nil {
		t.Errorf("unsupported option should error")
	}

	// Init panics when the owner already has a template reactive binding.
	owner := NewWidget()
	if bindErr := txreactive.NewVar("").Bind(owner, "template"); bindErr != nil {
		t.Fatalf("Bind template: %v", bindErr)
	}
	clashing := &MaskedInput{}
	if recovered := wsRecover(func() { clashing.Init(owner) }); recovered == nil {
		t.Errorf("MaskedInput.Init with clashing template binding did not panic")
	}

	// initMaskedInputBase with a nil owner falls back to the widget itself.
	base := &MaskedInput{}
	if initErr := base.initMaskedInputBase(nil, "99", maskedInputConfig{inputConfig: defaultInputConfig()}, nil); initErr != nil {
		t.Fatalf("initMaskedInputBase(nil): %v", initErr)
	}
	if base.Template() != "99" || base.templateParser == nil {
		t.Errorf("base template = %q parser=%v", base.Template(), base.templateParser)
	}

	// WatchTemplate invalid templates, mounted revalidation and truncation.
	watcher := NewMaskedInput("99")
	watcher.WatchTemplate("---")
	if watcher.templateParser != nil {
		t.Errorf("invalid WatchTemplate should clear parser")
	}
	// WatchTemplate directly does not change the reactive; it only clears the
	// parser (checked below).
	watcher.WatchTemplate("")
	if watcher.templateParser != nil {
		t.Errorf("empty WatchTemplate should clear parser")
	}
	watcher.WatchTemplate("99")
	if watcher.templateParser == nil {
		t.Fatalf("valid WatchTemplate did not install parser")
	}
	truncated, err := watcher.ValidateValue("123")
	if err != nil || truncated != "12" {
		t.Errorf("ValidateValue truncation = %q, %v; want 12", truncated, err)
	}
	watcher.setMounted()
	watcher.WatchTemplate("99")

	// Template helper edge cases.
	parser := watcher.templateParser
	if !parser.allSeparatorsBefore(0) || !parser.allSeparatorsBefore(-1) {
		t.Errorf("allSeparatorsBefore(<=0) should be true")
	}
	if parser.allSeparatorsBefore(100) {
		t.Errorf("allSeparatorsBefore(100) should be false for 99")
	}
	leading := NewMaskedInput("-99")
	if leading.templateParser == nil {
		t.Fatalf("leading separator parser missing")
	}
	if !leading.templateParser.allSeparatorsBefore(1) {
		t.Errorf("allSeparatorsBefore(1) for -99 should be true")
	}
	parser.MoveCursor(0)
	_ = watcher.SetCursorPosition(0)
	parser.MoveCursor(-10)
	outOfRange := 99
	if parser.AtSeparator(&outOfRange) {
		t.Errorf("AtSeparator(out of range) = true")
	}
	negative := -1
	if parser.AtSeparator(&negative) {
		t.Errorf("AtSeparator(negative) = true")
	}
	if got := parser.Display("123456"); got != "12" {
		t.Errorf("Display(overlong) = %q, want 12", got)
	}

	// InsertTextAtCursor separator handling.
	edit := NewMaskedInput("99-99", WithMaskedInputSelectOnFocus(false))
	if err := edit.SetValue("12"); err != nil {
		t.Fatalf("SetValue(12): %v", err)
	}
	if err := edit.SetCursorPosition(1); err != nil {
		t.Fatalf("SetCursorPosition(1): %v", err)
	}
	edit.InsertTextAtCursor("-")
	if edit.CursorPosition() != 3 {
		t.Errorf("separator insert cursor = %d, want 3", edit.CursorPosition())
	}
	// Typing a separator at zero only continues.
	atZero := NewMaskedInput("99-99", WithMaskedInputSelectOnFocus(false))
	atZero.InsertTextAtCursor("-")
	if atZero.Value() != "" {
		t.Errorf("separator at zero changed value to %q", atZero.Value())
	}
	// Attempting to insert onto a separator is rejected.
	onSep := NewMaskedInput("99-99", WithMaskedInputSelectOnFocus(false))
	if err := onSep.SetValue("12-34"); err != nil {
		t.Fatalf("SetValue(12-34): %v", err)
	}
	if err := onSep.SetCursorPosition(2); err != nil {
		t.Fatalf("SetCursorPosition(2): %v", err)
	}
	onSep.InsertTextAtCursor("7")
	if onSep.Value() != "12-34" {
		t.Errorf("separator rejection changed value to %q", onSep.Value())
	}

	// DeleteAtPosition with explicit position and separator target.
	clearInput := NewMaskedInput("99-99", WithMaskedInputSelectOnFocus(false))
	if err := clearInput.SetValue("12-34"); err != nil {
		t.Fatalf("SetValue(12-34): %v", err)
	}
	zeroPos := 0
	clearInput.templateParser.DeleteAtPosition(&zeroPos)
	sepPos := 2
	clearInput.templateParser.DeleteAtPosition(&sepPos)
	if clearInput.Value() != " 2-34" {
		t.Errorf("DeleteAtPosition result = %q", clearInput.Value())
	}

	// RenderLine with value longer than the template.
	longValue := NewMaskedInput("99")
	if err := longValue.SetValue("12"); err != nil {
		t.Fatalf("SetValue(12): %v", err)
	}
	longValue.WatchTemplate("9")
	if strip := longValue.RenderLine(0); strip == nil {
		t.Errorf("RenderLine(0) returned nil")
	}

	// InsertTextAtCursor where SetValue rejects the generated value.
	bad := &cwaBadMasked{}
	bad.Init(bad)
	bad.WatchTemplate("99")
	bad.InsertTextAtCursor("1")
	if bad.Value() != "" {
		t.Errorf("bad masked value = %q, want empty", bad.Value())
	}

	// Cursor and deletion actions at boundaries.
	cursor := NewMaskedInput("99-99", WithMaskedInputSelectOnFocus(false))
	if err := cursor.SetValue("12-34"); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	if err := cursor.SetCursorPosition(3); err != nil {
		t.Fatalf("SetCursorPosition(3): %v", err)
	}
	cursor.ActionCursorLeftWord()
	if cursor.CursorPosition() != 0 {
		t.Errorf("ActionCursorLeftWord cursor = %d, want 0", cursor.CursorPosition())
	}
	cursor.ActionDeleteLeft()
	cursor.ActionDeleteLeftWord()
	cursor.ActionDeleteLeftAll()
	if cursor.Value() != "12-34" {
		t.Errorf("delete actions at cursor 0 changed value to %q", cursor.Value())
	}
	endInput := NewMaskedInput("99-99", WithMaskedInputSelectOnFocus(false))
	if err := endInput.SetValue("12"); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	if err := endInput.SetCursorPosition(2); err != nil {
		t.Fatalf("SetCursorPosition(2): %v", err)
	}
	endInput.ActionDeleteLeftAll()
	if endInput.Value() != "" {
		t.Errorf("ActionDeleteLeftAll at end = %q, want empty", endInput.Value())
	}
}

type cwaEmbeddedListItem struct {
	ListItem
}

type cwaHighlightListItem struct {
	ListItem
	calls []bool
}

func (i *cwaHighlightListItem) WatchHighlighted(value bool) {
	i.calls = append(i.calls, value)
}

type cwaEmbeddedLog struct {
	Log
}

func TestCoverageWidgetsListLogRadioExtras(t *testing.T) {
	// ListItem embedded Init and nil/uninitialized guards.
	embeddedItem := &cwaEmbeddedListItem{}
	embeddedItem.Init(nil, WithID("cwa-embedded-item"))
	if embeddedItem.Highlighted() {
		t.Errorf("embedded item should start unhighlighted")
	}
	if got := (&ListItem{}).Highlighted(); got {
		t.Errorf("zero-value ListItem.Highlighted() = true")
	}
	var nilItem *ListItem
	if nilItem.Highlighted() {
		t.Errorf("nil ListItem.Highlighted() = true")
	}
	if err := nilItem.SetHighlighted(true); err != nil {
		t.Errorf("nil ListItem.SetHighlighted error = %v", err)
	}
	if err := (&ListItem{}).SetHighlighted(true); err != nil {
		t.Errorf("zero ListItem.SetHighlighted error = %v", err)
	}
	if got := (&ListItem{}).ownerNode(); got == nil {
		t.Errorf("zero ListItem.ownerNode() = nil")
	}
	zeroItem := &ListItem{}
	if got := zeroItem.ownerNode(); got != any(zeroItem) {
		t.Errorf("zero ListItem.ownerNode() = %#v, want self", got)
	}
	plainItem := NewListItem(NewStatic("child"))
	if plainItem.HighlightedReactive() == nil {
		t.Errorf("ListItem.HighlightedReactive() = nil")
	}
	plainItem.requestNodeStylesUpdate()

	// Subclass WatchHighlighted override.
	overrideItem := &cwaHighlightListItem{}
	overrideItem.Init(overrideItem, WithID("cwa-highlight-item"))
	if err := overrideItem.SetHighlighted(true); err != nil {
		t.Fatalf("SetHighlighted: %v", err)
	}
	overrideItem.dispatchWatchHighlighted(true)
	if len(overrideItem.calls) == 0 || !overrideItem.calls[len(overrideItem.calls)-1] {
		t.Errorf("WatchHighlighted override calls = %v", overrideItem.calls)
	}

	// Attached with an app but no screen updates styles directly.
	attachedItem := NewListItem()
	attachedItem.SetApp(&App{})
	attachedItem.SetDOMRoot(true)
	attachedItem.requestNodeStylesUpdate()
	attachedItem.SetDOMRoot(false)

	// updateStylesOnScreenPump with no app calls UpdateNodeStyles.
	unattachedItem := NewListItem()
	unattachedItem.updateStylesOnScreenPump()

	// Log embedded Init.
	embeddedLog := &cwaEmbeddedLog{}
	embeddedLog.Init(nil, WithID("cwa-embedded-log"))
	if !embeddedLog.AutoScroll() {
		t.Errorf("embedded Log AutoScroll should default true")
	}
	if embeddedLog.MaxLines() != nil {
		t.Errorf("embedded Log MaxLines = %v, want nil", embeddedLog.MaxLines())
	}
	embeddedLog2 := &cwaEmbeddedLog{}
	embeddedLog2.Init(embeddedLog2)

	// Log nil/uninitialized guards and reactive accessors.
	var nilLog *Log
	if nilLog.MaxLines() != nil || nilLog.AutoScroll() || nilLog.Lines() != nil {
		t.Errorf("nil Log accessors should be zero")
	}
	if err := nilLog.SetMaxLines(nil); err != nil {
		t.Errorf("nil Log.SetMaxLines = %v", err)
	}
	if err := nilLog.SetAutoScroll(true); err != nil {
		t.Errorf("nil Log.SetAutoScroll = %v", err)
	}
	zeroLog := &Log{}
	if zeroLog.MaxLines() != nil || zeroLog.AutoScroll() {
		t.Errorf("zero Log accessors should be zero")
	}
	if err := zeroLog.SetMaxLines(nil); err != nil {
		t.Errorf("zero Log.SetMaxLines = %v", err)
	}
	if err := zeroLog.SetAutoScroll(true); err != nil {
		t.Errorf("zero Log.SetAutoScroll = %v", err)
	}
	log := NewLog()
	if log.MaxLinesReactive() == nil || log.AutoScrollReactive() == nil {
		t.Errorf("Log reactive accessors returned nil")
	}
	copied := log.Lines()
	if len(copied) != 0 {
		t.Errorf("Log.Lines() = %#v, want empty", copied)
	}

	// updateMaximumWidth / updateSize.
	updater := NewLog()
	updater.updateMaximumWidth(updater.updates+1, 10)
	updater.updateSize(updater.updates, nil)
	updater.updateSize(updater.updates, []string{"abcde"})
	if updater.width != 5 {
		t.Errorf("Log width after updateSize = %d, want 5", updater.width)
	}

	// pruneMaxLines: nil max, nothing to remove and cache shifting.
	noMax := NewLog()
	noMax.lines = []string{"a"}
	noMax.pruneMaxLines()
	if len(noMax.lines) != 1 {
		t.Errorf("noMax lines = %v", noMax.lines)
	}
	pruner := NewLog(WithLogMaxLines(2))
	pruner.lines = []string{"a"}
	pruner.pruneMaxLines()
	if len(pruner.lines) != 1 {
		t.Errorf("pruner unchanged lines = %v", pruner.lines)
	}
	pruner.lines = []string{"a", "b", "c", "d"}
	pruner.renderLineCache.Set(0, txrender.StripBlank(1, richstyle.NullStyle()))
	pruner.renderLineCache.Set(2, txrender.StripBlank(1, richstyle.NullStyle()))
	pruner.renderLineCache.Set(3, txrender.StripBlank(1, richstyle.NullStyle()))
	pruner.pruneMaxLines()
	if len(pruner.lines) != 2 || pruner.lines[0] != "c" || pruner.lines[1] != "d" {
		t.Errorf("pruned lines = %v, want [c d]", pruner.lines)
	}
	if _, ok := pruner.renderLineCache.Get(0); ok {
		t.Errorf("cache key 0 should be cleared")
	}
	if _, ok := pruner.renderLineCache.Get(1); !ok {
		t.Errorf("cache key 3 should shift to 1")
	}
	if _, ok := pruner.renderLineCache.Get(3); ok {
		t.Errorf("cache key 3 should be removed")
	}

	// WriteLines explicit scrollEnd and fallback console.
	writer := NewLog()
	scrollEnd := false
	writer.WriteLines([]string{"one", "two"}, &scrollEnd)
	if len(writer.Lines()) != 2 {
		t.Errorf("WriteLines lines = %v", writer.Lines())
	}
	if console := writer.logConsole(); console == nil {
		t.Errorf("logConsole fallback returned nil")
	}

	// renderLineStrip cache hit, out of range, and no console attachment.
	cached := NewLog()
	cached.lines = []string{"hello"}
	marker := txrender.StripBlank(1, richstyle.NullStyle())
	cached.renderLineCache.Set(0, marker)
	if got := cached.renderLineStrip(0, richstyle.NullStyle()); got != marker {
		t.Errorf("renderLineStrip cache hit returned %p, want %p", got, marker)
	}
	blank := cached.renderLineStrip(99, richstyle.NullStyle())
	if blank == nil {
		t.Errorf("renderLineStrip out of range returned nil")
	}

	// renderLineStrip with a screen selection exercises selection styling
	// and caching.
	selLog := NewLog()
	selApp := wllNewConfiguredApp([]any{selLog}, WithAppCSS("Log { height: 4; }"))
	wllRunApp(t, selApp, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, selApp.Screen(), func() {
			selLog.WriteLines([]string{"ab", "cd"})
			screen, ok := selApp.Screen().(*Screen)
			if !ok || screen == nil {
				t.Errorf("selApp.Screen() = %T, want *Screen", selApp.Screen())
				return
			}
			screen.Selections = map[any]txselection.Selection{selLog: txselection.NewSelection(nil, nil)}
			if line := selLog.RenderLine(0); line == nil {
				t.Errorf("RenderLine with selection returned nil")
			}
		})
		return nil
	})

	// RadioButton embedded Init.
	radio := &RadioButton{}
	radio.Init(nil, WithID("cwa-radio-embedded"))
	if radio.DOMCSSTypeName() != "RadioButton" || radio.ButtonInner() != RadioButtonInner {
		t.Errorf("RadioButton embedded init unexpected")
	}
	radio2 := &RadioButton{}
	radio2.Init(radio2)
}

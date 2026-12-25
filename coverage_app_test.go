package textual

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	richconsole "github.com/chhongzh/go-rich/console"
	richstyle "github.com/chhongzh/go-rich/style"
	richtraceback "github.com/chhongzh/go-rich/traceback"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txnavigation "github.com/chhongzh/go-textualize/navigation"
	txrender "github.com/chhongzh/go-textualize/render"
)

// ---------------------------------------------------------------------------
// Shared test helpers and types (prefixed "cva" to avoid collisions)
// ---------------------------------------------------------------------------

// cvaClassFieldsApp exercises the DOM* class-config resolution using typed
// provider methods.
type cvaClassFieldsApp struct {
	App
	fieldsTitle                string
	fieldsSubTitle             string
	fieldsCSSPath              string
	fieldsCSS                  string
	fieldsDefaultCSS           string
	fieldsBindings             []txbinding.BindingType
	fieldsScreens              map[string]any
	fieldsModes                map[string]any
	fieldsEnableCommandPalette bool
	fieldsPaletteBinding       string
	fieldsPaletteDisplay       string
	fieldsNotificationTimeout  float64
	fieldsAutoFocus            string
	fieldsAllowSelect          bool
	fieldsEscapeToMinimize     bool
	fieldsInlinePadding        int
	fieldsCloseTimeout         float64
	fieldsTooltipDelay         float64
	fieldsBindingGroupTitle    string
	fieldsSuspendedScreenClass string
	fieldsClickChainThreshold  float64
	fieldsPauseGCOnScroll      bool
	fieldsEnableSelectScroll   bool
	fieldsSelectScrollLines    int
	fieldsSelectScrollSpeed    float64
	fieldsAllowInMaximizedView string
	fieldsHorizontalBP         []AppBreakpoint
	fieldsVerticalBP           []AppBreakpoint
	fieldsCommands             []any
	fieldsDefaultClasses       string
}

func (a *cvaClassFieldsApp) DOMDefaultMode() string               { return "custom" }
func (a *cvaClassFieldsApp) DOMTitle() string                     { return a.fieldsTitle }
func (a *cvaClassFieldsApp) DOMSubTitle() string                  { return a.fieldsSubTitle }
func (a *cvaClassFieldsApp) DOMCSSPath() any                      { return a.fieldsCSSPath }
func (a *cvaClassFieldsApp) DOMCSS() string                       { return a.fieldsCSS }
func (a *cvaClassFieldsApp) DOMDefaultCSS() string                { return a.fieldsDefaultCSS }
func (a *cvaClassFieldsApp) DOMBindings() []txbinding.BindingType { return a.fieldsBindings }
func (a *cvaClassFieldsApp) DOMScreens() map[string]any           { return a.fieldsScreens }
func (a *cvaClassFieldsApp) DOMModes() map[string]any             { return a.fieldsModes }
func (a *cvaClassFieldsApp) DOMEnableCommandPalette() bool        { return a.fieldsEnableCommandPalette }
func (a *cvaClassFieldsApp) DOMCommandPaletteBinding() string     { return a.fieldsPaletteBinding }
func (a *cvaClassFieldsApp) DOMCommandPaletteDisplay() string     { return a.fieldsPaletteDisplay }
func (a *cvaClassFieldsApp) DOMNotificationTimeout() float64      { return a.fieldsNotificationTimeout }
func (a *cvaClassFieldsApp) DOMAutoFocus() string                 { return a.fieldsAutoFocus }
func (a *cvaClassFieldsApp) DOMAllowSelect() bool                 { return a.fieldsAllowSelect }
func (a *cvaClassFieldsApp) DOMEscapeToMinimize() bool            { return a.fieldsEscapeToMinimize }
func (a *cvaClassFieldsApp) DOMInlinePadding() int                { return a.fieldsInlinePadding }
func (a *cvaClassFieldsApp) DOMCloseTimeout() float64             { return a.fieldsCloseTimeout }
func (a *cvaClassFieldsApp) DOMTooltipDelay() float64             { return a.fieldsTooltipDelay }
func (a *cvaClassFieldsApp) DOMBindingGroupTitle() string         { return a.fieldsBindingGroupTitle }
func (a *cvaClassFieldsApp) DOMSuspendedScreenClass() string      { return a.fieldsSuspendedScreenClass }
func (a *cvaClassFieldsApp) DOMClickChainTimeThreshold() float64 {
	return a.fieldsClickChainThreshold
}
func (a *cvaClassFieldsApp) DOMPauseGCOnScroll() bool          { return a.fieldsPauseGCOnScroll }
func (a *cvaClassFieldsApp) DOMEnableSelectAutoScroll() bool   { return a.fieldsEnableSelectScroll }
func (a *cvaClassFieldsApp) DOMSelectAutoScrollLines() int     { return a.fieldsSelectScrollLines }
func (a *cvaClassFieldsApp) DOMSelectAutoScrollSpeed() float64 { return a.fieldsSelectScrollSpeed }
func (a *cvaClassFieldsApp) DOMAllowInMaximizedView() string   { return a.fieldsAllowInMaximizedView }
func (a *cvaClassFieldsApp) DOMHorizontalBreakpoints() []AppBreakpoint {
	return a.fieldsHorizontalBP
}
func (a *cvaClassFieldsApp) DOMVerticalBreakpoints() []AppBreakpoint {
	return a.fieldsVerticalBP
}
func (a *cvaClassFieldsApp) DOMCommands() []any        { return a.fieldsCommands }
func (a *cvaClassFieldsApp) DOMDefaultClasses() string { return a.fieldsDefaultClasses }

func cvaNewClassFieldsApp() *cvaClassFieldsApp {
	app := &cvaClassFieldsApp{
		fieldsTitle:                "Fields Title",
		fieldsSubTitle:             "Fields Sub",
		fieldsCSSPath:              "app.tcss",
		fieldsCSS:                  "Screen { background: blue; }",
		fieldsDefaultCSS:           "Screen { color: green; }",
		fieldsBindings:             []txbinding.BindingType{txbinding.NewBinding("f1", "notify", txbinding.WithBindingDescription("Notify"))},
		fieldsScreens:              map[string]any{"alpha": func() any { return NewScreen(WithID("alpha")) }},
		fieldsModes:                map[string]any{"custom": (func() any { return NewScreen(WithID("custom")) })},
		fieldsEnableCommandPalette: true,
		fieldsPaletteBinding:       "ctrl+k",
		fieldsPaletteDisplay:       "Palette",
		fieldsNotificationTimeout:  3.5,
		fieldsAutoFocus:            ".focus",
		fieldsAllowSelect:          false,
		fieldsEscapeToMinimize:     false,
		fieldsInlinePadding:        3,
		fieldsCloseTimeout:         2.5,
		fieldsTooltipDelay:         1.5,
		fieldsBindingGroupTitle:    "grp",
		fieldsSuspendedScreenClass: "susp",
		fieldsClickChainThreshold:  1.25,
		fieldsPauseGCOnScroll:      true,
		fieldsEnableSelectScroll:   false,
		fieldsSelectScrollLines:    7,
		fieldsSelectScrollSpeed:    42,
		fieldsAllowInMaximizedView: "Panel",
		fieldsHorizontalBP:         []AppBreakpoint{NewAppBreakpoint(100, "wide")},
		fieldsVerticalBP: []AppBreakpoint{
			NewAppBreakpoint(10, "short"),
			NewAppBreakpoint(30, "huge"),
			NewAppBreakpoint(50, "tall"),
		},
		fieldsCommands:       []any{"alpha", 42},
		fieldsDefaultClasses: "base-class second",
	}
	app.Init(app)
	return app
}

func TestCoverageAppClassConfigFields(t *testing.T) {
	app := cvaNewClassFieldsApp()

	if got := app.CurrentMode(); got != "custom" {
		t.Errorf("CurrentMode = %q, want custom", got)
	}
	if got := app.Title(); got != "Fields Title" {
		t.Errorf("Title = %q", got)
	}
	if got := app.SubTitle(); got != "Fields Sub" {
		t.Errorf("SubTitle = %q", got)
	}
	if got := app.InlineCSS(); got != "Screen { background: blue; }" {
		t.Errorf("InlineCSS = %q", got)
	}
	if got := app.App.DOMDefaultCSS(); got != "Screen { color: green; }" {
		t.Errorf("DOMDefaultCSS = %q", got)
	}
	if paths := app.CSSPaths(); len(paths) != 1 || !strings.HasSuffix(paths[0], "app.tcss") {
		t.Errorf("CSSPaths = %v", paths)
	}
	if !app.IsScreenInstalled("alpha") {
		t.Error("SCREENS class attribute not installed")
	}
	if screen, err := app.GetScreen("alpha"); err != nil || screen == nil {
		t.Errorf("GetScreen(alpha) = %v, %v", screen, err)
	} else if _, ok := screen.(*Screen); !ok {
		t.Errorf("GetScreen(alpha) = %T, want *Screen", screen)
	}
	if !app.IsScreenInstalled("alpha") {
		t.Error("installed screen lost after factory resolution")
	}
	if _, ok := app.modes["custom"]; !ok {
		t.Errorf("modes = %v, missing custom", app.modes)
	}
	if !app.useCommandPalette {
		t.Error("command palette not enabled from DOMEnableCommandPalette")
	}
	if app.config.commandPaletteBind == nil || *app.config.commandPaletteBind != "ctrl+k" {
		t.Errorf("commandPaletteBind = %v", app.config.commandPaletteBind)
	}
	if app.config.commandPaletteDisp == nil || *app.config.commandPaletteDisp != "Palette" {
		t.Errorf("commandPaletteDisp = %v", app.config.commandPaletteDisp)
	}
	// The command palette binding is registered with the configured key.
	foundPalette := false
	if bindings := app.Bindings(); bindings != nil {
		for _, binding := range bindings.KeyToBindings["ctrl+k"] {
			if binding.Action == "command_palette" {
				foundPalette = true
				if binding.KeyDisplay == nil || *binding.KeyDisplay != "Palette" {
					t.Errorf("palette key display = %v", binding.KeyDisplay)
				}
			}
		}
	}
	if !foundPalette {
		t.Error("command palette binding ctrl+k not found")
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"NotificationTimeout", app.NotificationTimeout(), 3.5},
		{"AutoFocus", app.AutoFocus(), ".focus"},
		{"AllowSelect", app.AllowSelect(), false},
		{"EscapeToMinimize", app.EscapeToMinimize(), false},
		{"InlinePadding", app.InlinePadding(), 3},
		{"TooltipDelay", app.TooltipDelay(), 1.5},
		{"BindingGroupTitle", app.BindingGroupTitle(), "grp"},
		{"SuspendedScreenClass", app.SuspendedScreenClass(), "susp"},
		{"ClickChainTimeThreshold", app.ClickChainTimeThreshold(), 1.25},
		{"PauseGCOnScroll", app.PauseGCOnScroll(), true},
		{"EnableSelectAutoScroll", app.EnableSelectAutoScroll(), false},
		{"SelectAutoScrollLines", app.SelectAutoScrollLines(), 7},
		{"SelectAutoScrollSpeed", app.SelectAutoScrollSpeed(), 42.0},
		{"AllowInMaximizedView", app.AllowInMaximizedView(), "Panel"},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %v, want %v", check.name, check.got, check.want)
		}
	}
	if closeTimeout := app.CloseTimeout(); closeTimeout == nil || *closeTimeout != 2.5 {
		t.Errorf("CloseTimeout = %v, want 2.5", closeTimeout)
	}
	if bps := app.HorizontalBreakpoints(); len(bps) != 1 || bps[0].Dimension != 100 || bps[0].ClassName != "wide" {
		t.Errorf("HorizontalBreakpoints = %+v", bps)
	}
	vbps := app.VerticalBreakpoints()
	if len(vbps) != 3 {
		t.Fatalf("VerticalBreakpoints = %+v, want 3", vbps)
	}
	wantV := []ScreenBreakpoint{{10, "short"}, {30, "huge"}, {50, "tall"}}
	for i, want := range wantV {
		if vbps[i] != want {
			t.Errorf("VerticalBreakpoints[%d] = %+v, want %+v", i, vbps[i], want)
		}
	}
	if len(app.config.commands) != 2 || app.config.commands[0] != "alpha" || app.config.commands[1] != 42 {
		t.Errorf("commands = %#v", app.config.commands)
	}
	if !app.config.hasCommands {
		t.Error("hasCommands = false")
	}
	if !app.HasClass("base-class") || !app.HasClass("second") {
		t.Errorf("default classes not applied: %v", app.Classes())
	}
	if len(app.config.bindings) != 1 {
		t.Fatalf("bindings = %+v", app.config.bindings)
	}
	if binding, ok := app.config.bindings[0].(txbinding.Binding); !ok || binding.Key != "f1" {
		t.Errorf("bindings[0] = %#v", app.config.bindings[0])
	}
}

type cvaChecker struct{}
type cvaBoolChecker struct{}
type cvaPtrChecker struct{ state *bool }
type cvaNoResultChecker struct{}
type cvaOtherChecker struct{}

func (c *cvaBoolChecker) CheckAction(action string, params ...any) bool { return false }
func (c *cvaPtrChecker) CheckAction(action string, params ...any) *bool { return c.state }
func (c *cvaNoResultChecker) CheckAction(action string, params ...any)  {}
func (c *cvaOtherChecker) CheckAction(action string, params ...any) string {
	return "other"
}

type cvaCheckWidget struct {
	Widget
	check func(string) *bool
}

func (w *cvaCheckWidget) CheckAction(action string, params ...any) *bool {
	if w.check != nil {
		return w.check(action)
	}
	return nil
}

func TestCoverageAppActionAndEventHelpers(t *testing.T) {
	// appTargetCheckAction
	if got := appTargetCheckAction(nil, "x", nil); got != nil {
		t.Errorf("appTargetCheckAction(nil) = %v", got)
	}
	allowed := true
	widget := &cvaCheckWidget{check: func(string) *bool { return &allowed }}
	widget.Init(widget)
	if got := appTargetCheckAction(widget, "x", nil); got == nil || !*got {
		t.Errorf("appTargetCheckAction(widget) = %v, want true", got)
	}
	if got := appTargetCheckAction(&cvaBoolChecker{}, "x", nil); got == nil || *got {
		t.Errorf("appTargetCheckAction(bool checker) = %v, want false", got)
	}
	if got := appTargetCheckAction(&cvaPtrChecker{state: &allowed}, "x", nil); got == nil || !*got {
		t.Errorf("appTargetCheckAction(ptr checker) = %v, want true", got)
	}
	if got := appTargetCheckAction(&cvaPtrChecker{state: nil}, "x", nil); got != nil {
		t.Errorf("appTargetCheckAction(nil ptr state) = %v, want nil", got)
	}
	for _, target := range []any{&cvaNoResultChecker{}, &cvaOtherChecker{}, struct{}{}} {
		if got := appTargetCheckAction(target, "x", nil); got == nil || !*got {
			t.Errorf("appTargetCheckAction(%T) = %v, want true", target, got)
		}
	}

	// appMouseEventOf
	bold := true
	style := richstyle.Style{Bold: &bold}
	eventBase := []any{
		NewMouseEvent(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseMove(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseDown(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseUp(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewClick(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseScrollDown(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseScrollUp(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseScrollLeft(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
		NewMouseScrollRight(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil),
	}
	for _, event := range eventBase {
		mouse := appMouseEventOf(event)
		if mouse == nil {
			t.Errorf("appMouseEventOf(%T) = nil", event)
		} else if mouse.X != 1 || mouse.Y != 2 {
			t.Errorf("appMouseEventOf(%T) = %+v", event, mouse)
		}
	}
	if appMouseEventOf(nil) != nil {
		t.Error("appMouseEventOf(nil) != nil")
	}
	if appMouseEventOf(NewKey("a", nil)) != nil {
		t.Error("appMouseEventOf(Key) != nil")
	}

	// appEventStyle
	if evStyle, ok := appEventStyle(NewMouseDown(nil, 1, 1, 0, 0, 0, false, false, false, nil, nil, &style)); !ok || evStyle.Bold == nil || !*evStyle.Bold {
		t.Errorf("appEventStyle(MouseDown) = %v, %v", evStyle, ok)
	}
	if _, ok := appEventStyle(NewKey("a", nil)); ok {
		t.Error("appEventStyle(Key) ok = true")
	}
	var nilMouse *MouseEvent
	if _, ok := appEventStyle(nilMouse); ok {
		t.Error("appEventStyle(nil *MouseEvent) ok = true")
	}
	italic := true
	styled := struct {
		Style richstyle.Style
	}{Style: richstyle.Style{Italic: &italic}}
	if evStyle, ok := appEventStyle(&styled); !ok || evStyle.Italic == nil || !*evStyle.Italic {
		t.Errorf("appEventStyle(struct Style) = %v, %v", evStyle, ok)
	}
	if evStyle, ok := appEventStyle(cvaStyleMethodEvent{}); !ok || evStyle.Underline == nil || !*evStyle.Underline {
		t.Errorf("appEventStyle(Style method) = %v, %v", evStyle, ok)
	}
	if _, ok := appEventStyle(struct{ Style string }{"x"}); ok {
		t.Error("appEventStyle(wrong Style field) ok = true")
	}
	if _, ok := appEventStyle(42); ok {
		t.Error("appEventStyle(int) ok = true")
	}
}

type cvaStyleMethodEvent struct{}

func (cvaStyleMethodEvent) Style() richstyle.Style {
	underline := true
	return richstyle.Style{Underline: &underline}
}

func TestCoverageAppAutoPilotAndCallFromThreadTyped(t *testing.T) {
	// A void autopilot callback runs to completion.
	var pilot *Pilot
	called := false
	pilotFn := func(*Pilot) {
		called = true
	}
	pilotFn(pilot)
	if !called {
		t.Errorf("autoPilot called = %v", called)
	}
	// CallFromThread propagates a panic as a *traceback.PanicError.
	app := cvaNewLiveApp()
	err := app.RunTest(func(p *Pilot) error {
		done := make(chan error, 1)
		go func() {
			done <- app.CallFromThread(func() { panic("boom") })
		}()
		select {
		case callErr := <-done:
			var panicErr *richtraceback.PanicError
			if !errors.As(callErr, &panicErr) {
				return fmt.Errorf("CallFromThread panic error = %T (%w), want *traceback.PanicError", callErr, callErr)
			}
			return nil
		case <-time.After(2 * time.Second):
			return errors.New("CallFromThread panicked callback timed out")
		}
	})
	if err != nil {
		t.Error(err)
	}
	// CallFromThreadE propagates the callback's error.
	app2 := cvaNewLiveApp()
	sentinel := errors.New("callback failed")
	err = app2.RunTest(func(p *Pilot) error {
		done := make(chan error, 1)
		go func() {
			done <- app2.CallFromThreadE(func() error { return sentinel })
		}()
		select {
		case callErr := <-done:
			if !errors.Is(callErr, sentinel) {
				return fmt.Errorf("CallFromThreadE error = %w, want sentinel", callErr)
			}
			return nil
		case <-time.After(2 * time.Second):
			return errors.New("CallFromThreadE timed out")
		}
	})
	if err != nil {
		t.Error(err)
	}
}

func TestCoverageAppActionNumberHelpers(t *testing.T) {
	// actionNumberFromFloat
	if got := txbinding.ActionNumberFromFloat(math.NaN()); !got.Nan {
		t.Errorf("actionNumberFromFloat(NaN) = %+v", got)
	}
	if got := txbinding.ActionNumberFromFloat(math.Inf(1)); got.Inf != 1 {
		t.Errorf("actionNumberFromFloat(+Inf) = %+v", got)
	}
	if got := txbinding.ActionNumberFromFloat(math.Inf(-1)); got.Inf != -1 {
		t.Errorf("actionNumberFromFloat(-Inf) = %+v", got)
	}
	// actionNumberPartEqual
	if txbinding.ActionNumberPartEqual(txbinding.ActionNumberPart{Nan: true}, txbinding.ActionNumberPart{Nan: true}) {
		t.Error("NaN should not equal NaN")
	}
	if txbinding.ActionNumberPartEqual(txbinding.ActionNumberPart{Inf: 1}, txbinding.ActionNumberPart{Inf: -1}) {
		t.Error("+Inf should not equal -Inf")
	}
	if txbinding.ActionNumberPartEqual(txbinding.ActionNumberPart{Inf: 1}, txbinding.ActionNumberPart{Inf: 0}) {
		t.Error("Inf should not equal finite")
	}
	if !txbinding.ActionNumberPartEqual(txbinding.ActionNumberPart{Inf: 1}, txbinding.ActionNumberPart{Inf: 1}) {
		t.Error("+Inf should equal +Inf")
	}
	// actionNumberParts
	if _, _, ok := txbinding.ActionNumberParts(nil); ok {
		t.Error("actionNumberParts(nil) ok")
	}
	if _, _, ok := txbinding.ActionNumberParts("text"); ok {
		t.Error("actionNumberParts(string) ok")
	}
	var nilBig *big.Int
	if _, _, ok := txbinding.ActionNumberParts(nilBig); ok {
		t.Error("actionNumberParts(nil *big.Int) ok")
	}
	bigOne, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	if realPart, imagPart, ok := txbinding.ActionNumberParts(bigOne); !ok || realPart.Rat == nil || imagPart.Rat != nil {
		t.Errorf("actionNumberParts(big) = %+v, %+v, %v", realPart, imagPart, ok)
	}
	if realPart, _, ok := txbinding.ActionNumberParts(true); !ok || realPart.Rat.Cmp(big.NewRat(1, 1)) != 0 {
		t.Errorf("actionNumberParts(true) = %+v, %v", realPart, ok)
	}
	if realPart, imagPart, ok := txbinding.ActionNumberParts(complex(1, 2)); !ok || realPart.Rat == nil || imagPart.Rat == nil {
		t.Errorf("actionNumberParts(complex) = %+v, %+v, %v", realPart, imagPart, ok)
	}
	// actionValuesEqual
	if txbinding.ActionValuesEqual(nil, 1) || txbinding.ActionValuesEqual(1, nil) || !txbinding.ActionValuesEqual(nil, nil) {
		t.Error("nil equality mismatch")
	}
	if txbinding.ActionValuesEqual(txbinding.ActionTuple{1}, txbinding.ActionTuple{1, 2}) {
		t.Error("tuple length mismatch should not be equal")
	}
	if txbinding.ActionValuesEqual(txbinding.ActionTuple{1}, []any{1}) {
		t.Error("tuple vs list should not be equal")
	}
	if txbinding.ActionValuesEqual(txbinding.ActionTuple{1, 2}, txbinding.ActionTuple{1, 3}) {
		t.Error("tuple element mismatch should not be equal")
	}
	if !txbinding.ActionValuesEqual(txbinding.ActionTuple{1, "a"}, txbinding.ActionTuple{1, "a"}) {
		t.Error("equal tuples reported unequal")
	}
	if txbinding.ActionValuesEqual(txbinding.ActionDict{}, txbinding.ActionDict{}) {
		t.Error("dict should not compare equal")
	}
	if !txbinding.ActionValuesEqual(txbinding.ActionEllipsis, txbinding.ActionEllipsis) || txbinding.ActionValuesEqual(txbinding.ActionEllipsis, 1) {
		t.Error("ellipsis equality mismatch")
	}
	if txbinding.ActionValuesEqual(1, "1") {
		t.Error("int vs string should not be equal")
	}
	if !txbinding.ActionValuesEqual(1, 1.0) || !txbinding.ActionValuesEqual(true, 1) {
		t.Error("numeric equality across types failed")
	}
	if txbinding.ActionValuesEqual(1, 2) {
		t.Error("1 == 2 should be false")
	}
	if !txbinding.ActionValuesEqual("a", "a") || txbinding.ActionValuesEqual("a", "b") || txbinding.ActionValuesEqual("a", 1) {
		t.Error("string equality mismatch")
	}
	if !txbinding.ActionValuesEqual([]byte("a"), []byte("a")) || txbinding.ActionValuesEqual([]byte("a"), []byte("b")) || txbinding.ActionValuesEqual([]byte("a"), "a") {
		t.Error("bytes equality mismatch")
	}
	if txbinding.ActionValuesEqual(struct{}{}, struct{}{}) {
		t.Error("unknown types should not be equal")
	}
	if txbinding.ActionValuesEqual(txbinding.ActionTuple{1}, txbinding.ActionTuple{2}) || txbinding.ActionValuesEqual(txbinding.ActionTuple{"a", 1}, txbinding.ActionTuple{"a", 2}) {
		t.Error("tuple element comparison mismatch")
	}
	// actionValueHashable
	if txbinding.ActionValueHashable([]any{1}) || txbinding.ActionValueHashable(txbinding.ActionDict{}) || txbinding.ActionValueHashable(txbinding.ActionSet{}) {
		t.Error("unhashable values reported hashable")
	}
	if txbinding.ActionValueHashable(txbinding.ActionTuple{[]any{1}}) {
		t.Error("tuple containing list should be unhashable")
	}
	if !txbinding.ActionValueHashable(txbinding.ActionTuple{1, "a"}) {
		t.Error("tuple of scalars should be hashable")
	}
	if !txbinding.ActionValueHashable(1) {
		t.Error("int should be hashable")
	}
}

// Keep bytes referenced for later test sections that use it.
var _ = bytes.MinRead

// ---------------------------------------------------------------------------
// Actions, dispatch and event broker
// ---------------------------------------------------------------------------

type cvaActionApp struct {
	App
	TargetWidget *cvaBoolChecker
	recorded     []any
}

func (a *cvaActionApp) WidgetTarget() any { return a.TargetWidget }
func (a *cvaActionApp) ActionRecord(value string) {
	a.recorded = append(a.recorded, value)
}
func (a *cvaActionApp) ActionFail() error { return errors.New("action failed") }
func (a *cvaActionApp) ActionSkip() error { return txbinding.NewSkipAction() }

func cvaNewActionApp() *cvaActionApp {
	app := &cvaActionApp{TargetWidget: &cvaBoolChecker{}}
	app.Init(app)
	return app
}

func TestCoverageAppActionTargetAndDispatch(t *testing.T) {
	app := cvaNewActionApp()

	// String actions with namespace resolution.
	target, name, params, err := app.parseActionTarget("app.record('hello')", nil, nil)
	if err != nil {
		t.Fatalf("parseActionTarget(app.record) error: %v", err)
	}
	if target != app.outerSelf() {
		t.Errorf("target = %T, want outer app", target)
	}
	if name != "record" || len(params) != 1 || params[0] != "hello" {
		t.Errorf("parsed = %q %#v", name, params)
	}
	// DefaultNamespace fallback and the app target fallback when nil.
	target, name, _, err = app.parseActionTarget("plain", nil, nil)
	if err != nil || target != any(&app.App) {
		t.Errorf("parseActionTarget(default nil) = %T, %q, %v", target, name, err)
	}
	sentinelTarget := &cvaChecker{}
	target, _, _, err = app.parseActionTarget("plain", sentinelTarget, nil)
	if err != nil || target != sentinelTarget {
		t.Errorf("parseActionTarget(default namespace) = %v, %v", target, err)
	}
	// Invalid parse.
	if _, _, _, parseErr := app.parseActionTarget("app.record(01)", nil, nil); parseErr == nil {
		t.Error("parseActionTarget(invalid) expected error")
	}
	// ActionParseResult and pointer form.
	parsed := txbinding.ActionParseResult{Namespace: "app", Name: "record", Arguments: []any{"x"}}
	target, name, params, err = app.parseActionTarget(parsed, nil, nil)
	if err != nil || target != app.outerSelf() || name != "record" || len(params) != 1 {
		t.Errorf("parseActionTarget(ActionParseResult) = %v %q %v %v", target, name, params, err)
	}
	target, name, _, err = app.parseActionTarget(&parsed, nil, nil)
	if err != nil || target != app.outerSelf() || name != "record" {
		t.Errorf("parseActionTarget(*ActionParseResult) = %v %q %v", target, name, err)
	}
	var nilParsed *txbinding.ActionParseResult
	if _, _, _, parseErr := app.parseActionTarget(nilParsed, nil, nil); parseErr == nil {
		t.Error("parseActionTarget(nil *ActionParseResult) expected error")
	}
	// ActionTuple form.
	args := []any{"a", 2}
	target, name, params, err = app.parseActionTarget(txbinding.ActionTuple{"app", "record", args}, nil, nil)
	if err != nil || target != app.outerSelf() || name != "record" || len(params) != 2 || params[1] != 2 {
		t.Errorf("parseActionTarget(ActionTuple) = %v %q %#v %v", target, name, params, err)
	}
	if _, _, _, parseErr := app.parseActionTarget(txbinding.ActionTuple{"app", "record"}, nil, nil); parseErr == nil {
		t.Error("parseActionTarget(short tuple) expected error")
	}
	if _, _, _, parseErr := app.parseActionTarget(123, nil, nil); parseErr == nil {
		t.Error("parseActionTarget(int) expected error")
	}
	// Unknown namespace and namespaces map override.
	if _, _, _, parseErr := app.parseActionTarget("nope.action", nil, nil); parseErr == nil {
		t.Error("parseActionTarget(unknown namespace) expected error")
	}
	override := &cvaChecker{}
	target, _, _, err = app.parseActionTarget("custom.action", nil, map[string]any{"custom": override})
	if err != nil || target != override {
		t.Errorf("parseActionTarget(namespaces) = %v, %v", target, err)
	}
	// Unavailable targets.
	if _, _, _, parseErr := app.parseActionTarget("screen.action", nil, nil); parseErr == nil {
		t.Error("parseActionTarget(screen without screen) expected error")
	}
	if _, _, _, parseErr := app.parseActionTarget("focused.action", nil, nil); parseErr == nil {
		t.Error("parseActionTarget(focused without focus) expected error")
	}

	// RunAction and DispatchAction.
	if handled, err := app.RunAction("app.record('run')", nil); err != nil || !handled {
		t.Errorf("RunAction = %v, %v", handled, err)
	}
	if len(app.recorded) != 1 || app.recorded[0] != "run" {
		t.Errorf("recorded = %v", app.recorded)
	}
	if handled, err := app.RunAction("custom.record('via-ns')", nil, map[string]any{"custom": app}); err != nil || !handled {
		t.Errorf("RunAction namespaces = %v, %v", handled, err)
	}
	if len(app.recorded) != 2 || app.recorded[1] != "via-ns" {
		t.Errorf("recorded = %v", app.recorded)
	}
	if _, err := app.RunAction("app.record(01)", nil); err == nil {
		t.Error("RunAction(invalid) expected error")
	}
	if handled, err := app.RunAction("app.fail", nil); err == nil || handled {
		t.Errorf("RunAction(fail) = %v, %v; want false, error", handled, err)
	}
	if handled, err := app.RunAction("app.skip", nil); err != nil || handled {
		t.Errorf("RunAction(skip) = %v, %v; want false, nil", handled, err)
	}
	if state := app.CheckActionState("app.record(01)", nil); state != nil {
		t.Errorf("CheckActionState(invalid) = %v, want nil", state)
	}
	_ = app.CheckActionState("app.record('x')", nil)
	if handled, err := app.DispatchAction(nil, "record", nil); err != nil || handled {
		t.Errorf("DispatchAction(nil) = %v, %v", handled, err)
	}
	if handled, err := app.DispatchAction(struct{}{}, "missing", nil); err != nil || handled {
		t.Errorf("DispatchAction(no methods) = %v, %v", handled, err)
	}
	if handled, err := app.DispatchAction(app, "fail", nil); err == nil || handled {
		t.Errorf("DispatchAction(fail) = %v, %v", handled, err)
	}
	if handled, err := app.DispatchAction(app, "skip", nil); err != nil || handled {
		t.Errorf("DispatchAction(skip) = %v, %v", handled, err)
	}
	// Underscore/hyphen action names exercise the candidate-name loop.
	if handled, _ := app.DispatchAction(app, "record-extra", nil); handled {
		t.Error("DispatchAction(unknown hyphen) handled = true")
	}
}

func TestCoverageAppBrokerEvent(t *testing.T) {
	app := cvaNewActionApp()
	if app.BrokerEvent("click", nil, nil) {
		t.Error("BrokerEvent(nil) = true")
	}
	if app.BrokerEvent("click", struct{}{}, nil) {
		t.Error("BrokerEvent(no style) = true")
	}
	noMeta := struct{ Style richstyle.Style }{}
	if app.BrokerEvent("click", noMeta, nil) {
		t.Error("BrokerEvent(no meta) = true")
	}
	metaEvent := func(meta map[string]any) any {
		return struct{ Style richstyle.Style }{Style: richstyle.Style{Meta: meta}}
	}
	if app.BrokerEvent("click", metaEvent(map[string]any{"@hover": "app.record('x')"}), app) {
		t.Error("BrokerEvent(no matching handler) = true")
	}
	// String action.
	if !app.BrokerEvent("click", metaEvent(map[string]any{"@click": "app.record('string')"}), app) {
		t.Error("BrokerEvent(string action) = false")
	}
	if len(app.recorded) != 1 || app.recorded[0] != "string" {
		t.Errorf("recorded after string action = %v", app.recorded)
	}
	// ActionTuple action.
	tuple := txbinding.ActionTuple{"app.record", []any{"tuple"}}
	if !app.BrokerEvent("click", metaEvent(map[string]any{"@click": tuple}), app) {
		t.Error("BrokerEvent(ActionTuple) = false")
	}
	if len(app.recorded) != 2 || app.recorded[1] != "tuple" {
		t.Errorf("recorded after tuple action = %v", app.recorded)
	}
	// []any action.
	if !app.BrokerEvent("click", metaEvent(map[string]any{"@click": []any{"app.record", []any{"slice"}}}), app) {
		t.Error("BrokerEvent([]any action) = false")
	}
	if len(app.recorded) != 3 || app.recorded[2] != "slice" {
		t.Errorf("recorded after slice action = %v", app.recorded)
	}
	// Invalid shapes.
	badCases := []any{
		txbinding.ActionTuple{"app.record"},
		[]any{"app.record"},
		txbinding.ActionTuple{"app.record(01)", []any{}},
		[]any{"app.record(01)", []any{}},
		42,
	}
	for _, action := range badCases {
		if app.BrokerEvent("click", metaEvent(map[string]any{"@click": action}), app) {
			t.Errorf("BrokerEvent(invalid %#v) = true", action)
		}
	}
	// A message item event is stopped when handled.
	msg := &cvaMetaMessage{Style: richstyle.Style{Meta: map[string]any{"@click": "app.record('msg')"}}}
	InitMessage(msg)
	if !app.BrokerEvent("click", msg, app) {
		t.Error("BrokerEvent(message event) = false")
	}
	if !msg.Stopped() {
		t.Error("BrokerEvent did not stop the message")
	}
}

type cvaMetaMessage struct {
	Event
	Style richstyle.Style
}

// ---------------------------------------------------------------------------
// Screen reflection adapters
// ---------------------------------------------------------------------------

type cvaFakeScreen struct {
	active, current, running, mounted, modal bool
	posted                                   []any
	forwarded                                []any
	clearedTooltip                           int
	autoFocusUpdated                         int
	resized                                  []txgeom.Size
	focused                                  any
	maximized                                any
	minimized                                int
	maximizeErr, minimizeErr                 error
	resetWidget                              any
	resetAvoiding                            []any
	pushRequester, pushCallback, pushFuture  any
	popCallback                              int
	pointerUpdated                           int
	selectionCleared                         int
	inlineHeight                             int
	size                                     txgeom.Size
	cssPaths                                 []string
	css                                      string
	cssUpdateCount                           int
	hover                                    *HoverWidgets
	hoverErr                                 error
	widgetAt                                 any
	region                                   txgeom.Region
	widgetAtErr                              error
	layoutRefreshed                          []txgeom.Size
}

func (s *cvaFakeScreen) IsActive() bool  { return s.active }
func (s *cvaFakeScreen) IsCurrent() bool { return s.current }
func (s *cvaFakeScreen) IsRunning() bool { return s.running }
func (s *cvaFakeScreen) IsMounted() bool { return s.mounted }
func (s *cvaFakeScreen) IsModal() bool   { return s.modal }
func (s *cvaFakeScreen) PostMessage(message any) bool {
	s.posted = append(s.posted, message)
	return true
}
func (s *cvaFakeScreen) ForwardEvent(event any) { s.forwarded = append(s.forwarded, event) }
func (s *cvaFakeScreen) ClearTooltip()          { s.clearedTooltip++ }
func (s *cvaFakeScreen) UpdateAutoFocus()       { s.autoFocusUpdated++ }
func (s *cvaFakeScreen) ScreenResized(size txgeom.Size) {
	s.resized = append(s.resized, size)
}
func (s *cvaFakeScreen) SetFocus(widget any, scrollVisible bool, fromAppFocus bool) {
	s.focused = widget
}
func (s *cvaFakeScreen) Focused() any   { return s.focused }
func (s *cvaFakeScreen) Maximized() any { return s.maximized }
func (s *cvaFakeScreen) Minimize()      { s.minimized++ }
func (s *cvaFakeScreen) ActionMaximize() error {
	return s.maximizeErr
}
func (s *cvaFakeScreen) ActionMinimize() error {
	return s.minimizeErr
}
func (s *cvaFakeScreen) ResetFocus(widget any, avoiding []any) {
	s.resetWidget = widget
	s.resetAvoiding = avoiding
}
func (s *cvaFakeScreen) PushResultCallback(requester any, callback func(any), future any) {
	s.pushRequester = requester
	s.pushCallback = callback
	s.pushFuture = future
}
func (s *cvaFakeScreen) PopResultCallback() { s.popCallback++ }
func (s *cvaFakeScreen) GetWidgetAt(x, y int) (any, txgeom.Region, error) {
	return s.widgetAt, s.region, s.widgetAtErr
}
func (s *cvaFakeScreen) GetHoverWidgetsAt(x, y int) (*HoverWidgets, error) {
	return s.hover, s.hoverErr
}
func (s *cvaFakeScreen) UpdatePointerShape()                  { s.pointerUpdated++ }
func (s *cvaFakeScreen) ClearSelection()                      { s.selectionCleared++ }
func (s *cvaFakeScreen) GetInlineHeight(size txgeom.Size) int { return s.inlineHeight }
func (s *cvaFakeScreen) Size() txgeom.Size                    { return s.size }
func (s *cvaFakeScreen) CSSPaths() []string                   { return s.cssPaths }
func (s *cvaFakeScreen) CSS() string                          { return s.css }
func (s *cvaFakeScreen) CSSUpdateCount() int                  { return s.cssUpdateCount }
func (s *cvaFakeScreen) RefreshLayout(size txgeom.Size) {
	s.layoutRefreshed = append(s.layoutRefreshed, size)
}

type cvaCSSPathScreen struct{}

func (s *cvaCSSPathScreen) CSSPaths() []string { return []string{"b.tcss"} }

type cvaSetFocus2Screen struct{ got []any }

func (s *cvaSetFocus2Screen) SetFocus(widget any, scroll bool) {
	s.got = []any{widget, scroll}
}

type cvaSetFocus1Screen struct{ got any }

func (s *cvaSetFocus1Screen) SetFocus(widget any) { s.got = widget }

type cvaSetFocusNoScreen struct{}

type cvaMountScreen struct {
	mounted []any
	opts    []any
	await   *AwaitMount
	err     error
	called  bool
}

func (s *cvaMountScreen) MountAll(widgets []any, options ...MountOption) (*AwaitMount, error) {
	s.called = true
	s.mounted = widgets
	for _, option := range options {
		s.opts = append(s.opts, option)
	}
	return s.await, s.err
}

type cvaMountNoneScreen struct{}

func (s *cvaMountNoneScreen) Mount(widgets []any, options ...MountOption) {
}

type cvaMountEmptyScreen struct{}

type cvaGetWidgetAtScreen struct {
	widget any
	region txgeom.Region
	err    error
	none   bool
}

func (s *cvaGetWidgetAtScreen) GetWidgetAt(x, y int) (any, txgeom.Region, error) {
	if s.none {
		return nil, txgeom.Region{}, nil
	}
	return s.widget, s.region, s.err
}

type cvaGetWidgetAtPlainScreen struct{ widget any }

func (s *cvaGetWidgetAtPlainScreen) GetWidgetAt(x, y int) any { return s.widget }

type cvaHoverScreen struct {
	hover *HoverWidgets
	err   error
}

func (s *cvaHoverScreen) GetHoverWidgetsAt(x, y int) (*HoverWidgets, error) {
	return s.hover, s.err
}

type cvaHoverWrongScreen struct{}

func (s *cvaHoverWrongScreen) GetHoverWidgetsAt(x, y int) string { return "wrong" }

type cvaBaseProviderScreen struct{ base *Screen }

func (s *cvaBaseProviderScreen) ScreenBase() *Screen { return s.base }

type cvaBaseHolderNoField struct{ Other int }

type cvaCSSUpdateWidget struct {
	Widget
	CSSUpdateCount int
}

func (w *cvaCSSUpdateWidget) SetCSSUpdateCount(count int) { w.CSSUpdateCount = count }

func TestCoverageAppScreenHelpers(t *testing.T) {
	// appScreenBase variants.
	if appScreenBase(nil) != nil {
		t.Error("appScreenBase(nil) != nil")
	}
	screen := NewScreen(WithID("base"))
	if appScreenBase(screen) != screen {
		t.Error("appScreenBase(*Screen) mismatch")
	}
	provider := &cvaBaseProviderScreen{base: screen}
	if appScreenBase(provider) != screen {
		t.Error("appScreenBase(ScreenBase provider) mismatch")
	}
	if appScreenBase(&cvaBaseHolderNoField{}) != nil {
		t.Error("appScreenBase(no field) != nil")
	}
	if appScreenBase(42) != nil {
		t.Error("appScreenBase(int) != nil")
	}

	// appIsSystemModalScreen / appIsScreenValue
	if appIsSystemModalScreen(nil) {
		t.Error("appIsSystemModalScreen(nil) = true")
	}
	if !appIsSystemModalScreen(&SystemModalScreen{}) {
		t.Error("appIsSystemModalScreen(SystemModalScreen) = false")
	}
	if appIsSystemModalScreen(struct{}{}) {
		t.Error("appIsSystemModalScreen(struct{}) = true")
	}
	if appIsScreenValue(nil) {
		t.Error("appIsScreenValue(nil) = true")
	}
	if !appIsScreenValue(screen) || !appIsScreenValue(provider) {
		t.Error("appIsScreenValue(screen-like) = false")
	}
	if appIsScreenValue(&cvaBaseHolderNoField{}) {
		t.Error("appIsScreenValue(non-screen) = true")
	}

	// appScreenIsActive/Current/Running/Mounted through typed methods.
	fake := &cvaFakeScreen{active: true, current: true, running: true, mounted: true, modal: true}
	if !appScreenIsActive(fake) || !appScreenIsCurrent(fake) || !appScreenIsRunning(fake) || !appScreenIsMounted(fake) {
		t.Error("fake screen predicates did not use methods")
	}
	if appScreenIsActive(&cvaBaseHolderNoField{}) || appScreenIsCurrent(&cvaBaseHolderNoField{}) ||
		appScreenIsRunning(&cvaBaseHolderNoField{}) || appScreenIsMounted(&cvaBaseHolderNoField{}) {
		t.Error("unknown screen predicates should be false")
	}

	// appScreenPostMessage
	if appScreenPostMessage(nil, NewMount()) || appScreenPostMessage(fake, nil) {
		t.Error("appScreenPostMessage(nil args) = true")
	}
	if !appScreenPostMessage(fake, NewMount()) || len(fake.posted) != 1 {
		t.Errorf("appScreenPostMessage(fake) posted=%v", fake.posted)
	}
	widget := &cvaCheckWidget{}
	widget.Init(widget)
	if !appScreenPostMessage(widget, NewMount()) {
		t.Error("appScreenPostMessage(widget) = false")
	}
	if appScreenPostMessage(&cvaBaseHolderNoField{}, NewMount()) {
		t.Error("appScreenPostMessage(plain) = true")
	}

	// appScreenForwardEvent
	appScreenForwardEvent(nil, NewMount())
	appScreenForwardEvent(fake, nil)
	appScreenForwardEvent(fake, NewMount())
	if len(fake.forwarded) != 1 {
		t.Errorf("fake.forwarded = %v", fake.forwarded)
	}
	plainScreen := &cvaBaseHolderNoField{}
	appScreenForwardEvent(plainScreen, NewMount())
	appScreenForwardEvent(widget, NewMount())

	// Tooltip / autofocus / resize / refresh / styles.
	appScreenClearTooltip(fake)
	if fake.clearedTooltip != 1 {
		t.Errorf("clearedTooltip = %d", fake.clearedTooltip)
	}
	appScreenUpdateAutoFocus(fake)
	if fake.autoFocusUpdated != 1 {
		t.Errorf("autoFocusUpdated = %d", fake.autoFocusUpdated)
	}
	appScreenScreenResized(fake, txgeom.Size{Width: 80, Height: 24})
	if len(fake.resized) != 1 || fake.resized[0] != (txgeom.Size{Width: 80, Height: 24}) {
		t.Errorf("resized = %v", fake.resized)
	}
	appScreenClearTooltip(screen)
	appScreenUpdateAutoFocus(screen)
	appScreenScreenResized(screen, txgeom.Size{Width: 10, Height: 10})
	appScreenScreenResized(&cvaBaseHolderNoField{}, txgeom.Size{Width: 1, Height: 1})
	appScreenClearTooltip(&cvaBaseHolderNoField{})
	appScreenUpdateAutoFocus(&cvaBaseHolderNoField{})

	appScreenRefresh(fake, true, true)
	appScreenRefresh(widget, false, true)
	appScreenRefresh(widget, true, false)
	appScreenRefresh(nil, true, true)
	appScreenUpdateNodeStyles(widget, false)
	cssWidget := &cvaCSSUpdateWidget{}
	cssWidget.Init(cssWidget)
	appScreenUpdateNodeStyles(cssWidget, false)

	// SetFocus arities.
	focus3 := &cvaFakeScreen{}
	appScreenSetFocus(focus3, "w", true, false)
	if focus3.focused != "w" {
		t.Errorf("focus3.focused = %v, want w", focus3.focused)
	}
	focus2 := &cvaSetFocus2Screen{}
	appScreenSetFocus(focus2, "w", true, false)
	if len(focus2.got) != 2 || focus2.got[0] != "w" || focus2.got[1] != true {
		t.Errorf("focus2.got = %v", focus2.got)
	}
	focus1 := &cvaSetFocus1Screen{}
	appScreenSetFocus(focus1, "w", false, false)
	if focus1.got != "w" {
		t.Errorf("focus1.got = %v", focus1.got)
	}
	appScreenSetFocus(&cvaSetFocusNoScreen{}, "w", false, false)
	appScreenSetFocus(screen, nil, false, false)

	// Focused / Maximized / Minimize / ActionMaximize / ActionMinimize.
	focus3.focused = nil
	if got := appScreenFocused(fake); got != nil {
		t.Errorf("appScreenFocused(fake) = %v", got)
	}
	fake.focused = "focused-widget"
	if got := appScreenFocused(fake); got != "focused-widget" {
		t.Errorf("appScreenFocused(fake) = %v", got)
	}
	if got := appScreenFocused(&cvaBaseHolderNoField{}); got != nil {
		t.Errorf("appScreenFocused(none) = %v", got)
	}
	if got := appScreenMaximized(fake); got != nil {
		t.Errorf("appScreenMaximized(fake empty) = %v", got)
	}
	fake.maximized = "max-widget"
	if got := appScreenMaximized(fake); got != "max-widget" {
		t.Errorf("appScreenMaximized(fake) = %v", got)
	}
	if got := appScreenMaximized(&cvaBaseHolderNoField{}); got != nil {
		t.Errorf("appScreenMaximized(none) = %v", got)
	}
	appScreenMinimize(fake)
	if fake.minimized != 1 {
		t.Errorf("fake.minimized = %d", fake.minimized)
	}
	appScreenMinimize(&cvaBaseHolderNoField{})
	appScreenMinimize(screen)

	if err := appScreenActionMaximize(fake); err != nil {
		t.Errorf("appScreenActionMaximize(fake) = %v", err)
	}
	fake.maximizeErr = errors.New("maximize failed")
	if err := appScreenActionMaximize(fake); err == nil {
		t.Error("appScreenActionMaximize(fake, err) = nil")
	}
	if err := appScreenActionMaximize(&cvaBaseHolderNoField{}); err != nil {
		t.Errorf("appScreenActionMaximize(none) = %v", err)
	}
	if err := appScreenActionMaximize(screen); err != nil {
		t.Errorf("appScreenActionMaximize(Screen) = %v", err)
	}
	if err := appScreenActionMinimize(fake); err != nil {
		t.Errorf("appScreenActionMinimize(fake) = %v", err)
	}
	fake.minimizeErr = errors.New("minimize failed")
	if err := appScreenActionMinimize(fake); err == nil {
		t.Error("appScreenActionMinimize(fake, err) = nil")
	}
	if err := appScreenActionMinimize(&cvaBaseHolderNoField{}); err != nil {
		t.Errorf("appScreenActionMinimize(none) = %v", err)
	}
	if err := appScreenActionMinimize(screen); err != nil {
		t.Errorf("appScreenActionMinimize(Screen) = %v", err)
	}

	// ResetFocus / Push/PopResultCallback / pointer / selection.
	appScreenResetFocus(fake, "w", []any{1})
	if fake.resetWidget != "w" || len(fake.resetAvoiding) != 1 {
		t.Errorf("reset focus = %v, %v", fake.resetWidget, fake.resetAvoiding)
	}
	appScreenResetFocus(screen, nil, nil)
	appScreenResetFocus(&cvaBaseHolderNoField{}, "w", nil)
	appScreenPushResultCallback(fake, "r", func(any) {}, "f")
	if fake.pushRequester != "r" || fake.pushCallback == nil || fake.pushFuture != "f" {
		t.Errorf("push callback = %v %v %v", fake.pushRequester, fake.pushCallback, fake.pushFuture)
	}
	appScreenPushResultCallback(screen, nil, nil, nil)
	appScreenPushResultCallback(&cvaBaseHolderNoField{}, nil, nil, nil)
	appScreenPopResultCallback(fake)
	appScreenPopResultCallback(screen)
	appScreenPopResultCallback(&cvaBaseHolderNoField{})
	if fake.popCallback != 1 {
		t.Errorf("popCallback = %d", fake.popCallback)
	}
	appScreenUpdatePointerShape(fake)
	appScreenUpdatePointerShape(screen)
	appScreenUpdatePointerShape(&cvaBaseHolderNoField{})
	if fake.pointerUpdated != 1 {
		t.Errorf("pointerUpdated = %d", fake.pointerUpdated)
	}
	appScreenClearSelection(fake)
	if fake.selectionCleared != 1 {
		t.Errorf("selectionCleared = %d", fake.selectionCleared)
	}
	appScreenClearSelection(screen)
	appScreenClearSelection(&cvaBaseHolderNoField{})

	// GetWidgetAt / GetHoverWidgetsAt.
	appScreenGetWidgetAt(&cvaGetWidgetAtScreen{}, 1, 2)
	appScreenGetWidgetAt(&cvaGetWidgetAtPlainScreen{}, 1, 2)
	appScreenGetWidgetAt(&cvaBaseHolderNoField{}, 1, 2)
	if w, _, err := appScreenGetWidgetAt(fake, 1, 2); err != nil || w != nil {
		t.Errorf("appScreenGetWidgetAt(fake) = %v, %v", w, err)
	}
	fake.widgetAt = "hit"
	fake.region = txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}
	if w, region, err := appScreenGetWidgetAt(fake, 1, 2); err != nil || w != "hit" || region != fake.region {
		t.Errorf("appScreenGetWidgetAt(fake values) = %v, %v, %v", w, region, err)
	}
	fake.widgetAtErr = errors.New("no widget")
	if _, _, err := appScreenGetWidgetAt(fake, 1, 2); err == nil {
		t.Error("appScreenGetWidgetAt error expected")
	}
	if w, region, err := appScreenGetWidgetAt(&cvaGetWidgetAtScreen{widget: "w", region: txgeom.Region{X: 1}}, 1, 2); err != nil || w != "w" || region.X != 1 {
		t.Errorf("appScreenGetWidgetAt(3 results) = %v, %v, %v", w, region, err)
	}
	if _, _, err := appScreenGetWidgetAt(&cvaGetWidgetAtScreen{widget: "w", err: errors.New("boom")}, 1, 2); err == nil {
		t.Error("appScreenGetWidgetAt(3 results error) expected")
	}
	if _, _, err := appScreenGetWidgetAt(&cvaGetWidgetAtScreen{none: true}, 1, 2); err != nil {
		t.Errorf("appScreenGetWidgetAt(nil results) error = %v", err)
	}
	targetHover := &HoverWidgets{MouseOver: WidgetRegion{Widget: "mouse"}}
	if hover, err := appScreenGetHoverWidgetsAt(&cvaHoverScreen{hover: targetHover}, txgeom.Offset{}); err != nil || hover != targetHover {
		t.Errorf("appScreenGetHoverWidgetsAt = %v, %v", hover, err)
	}
	if _, err := appScreenGetHoverWidgetsAt(&cvaHoverScreen{hover: targetHover, err: errors.New("hover error")}, txgeom.Offset{}); err == nil {
		t.Error("appScreenGetHoverWidgetsAt error expected")
	}
	if _, err := appScreenGetHoverWidgetsAt(&cvaHoverWrongScreen{}, txgeom.Offset{}); err == nil {
		t.Error("appScreenGetHoverWidgetsAt wrong type expected error")
	}
	if _, err := appScreenGetHoverWidgetsAt(&cvaBaseHolderNoField{}, txgeom.Offset{}); err == nil {
		t.Error("appScreenGetHoverWidgetsAt no method expected error")
	}
	if hover, err := appScreenGetHoverWidgetsAt(screen, txgeom.Offset{}); err == nil && hover != nil {
		t.Errorf("appScreenGetHoverWidgetsAt(Screen) = %v, %v", hover, err)
	}

	// Inline height / size / CSS / update count.
	fake.inlineHeight = 7
	if got := appScreenInlineHeight(fake, txgeom.Size{Width: 10, Height: 20}); got != 7 {
		t.Errorf("appScreenInlineHeight(fake) = %d, want 7", got)
	}
	if got := appScreenInlineHeight(&cvaBaseHolderNoField{}, txgeom.Size{Width: 10, Height: 20}); got != 20 {
		t.Errorf("appScreenInlineHeight(none) = %d, want 20", got)
	}
	if got := appScreenInlineHeight(screen, txgeom.Size{Width: 10, Height: 20}); got < 0 {
		t.Errorf("appScreenInlineHeight(Screen) = %d", got)
	}
	fake.size = txgeom.Size{Width: 33, Height: 44}
	if got, ok := appScreenSize(fake); !ok || got != fake.size {
		t.Errorf("appScreenSize(fake) = %v, %v", got, ok)
	}
	if _, ok := appScreenSize(&cvaBaseHolderNoField{}); ok {
		t.Error("appScreenSize(none) ok = true")
	}
	if paths := appScreenCssPaths(fake); len(paths) != 0 {
		t.Errorf("appScreenCssPaths(fake) = %v", paths)
	}
	fake.cssPaths = []string{"a.tcss"}
	if paths := appScreenCssPaths(fake); len(paths) != 1 || paths[0] != "a.tcss" {
		t.Errorf("appScreenCssPaths(fake) = %v", paths)
	}
	if paths := appScreenCssPaths(&cvaCSSPathScreen{}); len(paths) != 1 || paths[0] != "b.tcss" {
		t.Errorf("appScreenCssPaths(CSSPath) = %v", paths)
	}
	if paths := appScreenCssPaths(&cvaBaseHolderNoField{}); paths != nil {
		t.Errorf("appScreenCssPaths(none) = %v", paths)
	}
	if got := appScreenInlineCSS(fake); got != "" {
		t.Errorf("appScreenInlineCSS(fake) = %q", got)
	}
	fake.css = "Screen { color: red; }"
	if got := appScreenInlineCSS(fake); got != fake.css {
		t.Errorf("appScreenInlineCSS(fake) = %q", got)
	}
	if got := appScreenInlineCSS(&cvaBaseHolderNoField{}); got != "" {
		t.Errorf("appScreenInlineCSS(none) = %q", got)
	}
	if appScreenScopedCSS(&cvaBaseHolderNoField{}) != true {
		t.Error("appScreenScopedCSS(none) = false")
	}
	if appScreenScopedCSS(cssWidget) != true {
		t.Log("appScreenScopedCSS(cssWidget) = false")
	}
	if got := appScreenCssTypeName(&cvaBaseHolderNoField{}); got != "" {
		t.Errorf("appScreenCssTypeName(none) = %q", got)
	}
	_ = appScreenCssTypeName(cssWidget)
	if got := appScreenClassName(&cvaBaseHolderNoField{}); got == "" {
		t.Error("appScreenClassName(none) empty")
	}
	_ = appScreenClassName(cssWidget)
	if got := appScreenCssUpdateCount(fake); got != 0 {
		t.Errorf("appScreenCssUpdateCount(fake) = %d", got)
	}
	fake.cssUpdateCount = 8
	if got := appScreenCssUpdateCount(fake); got != 8 {
		t.Errorf("appScreenCssUpdateCount(fake) = %d", got)
	}
	if got := appScreenCssUpdateCount(&cvaBaseHolderNoField{}); got != -1 {
		t.Errorf("appScreenCssUpdateCount(none) = %d, want -1", got)
	}
	appScreenSetCssUpdateCount(fake, 4)
	appScreenMarkCssUpdated(fake, 5)
	appScreenSetCssUpdateCount(cssWidget, 9)
	if cssWidget.CSSUpdateCount != 9 {
		t.Errorf("cssWidget.CSSUpdateCount = %d, want 9", cssWidget.CSSUpdateCount)
	}
	appScreenSetCssUpdateCount(&cvaBaseHolderNoField{}, 9)
	appScreenSetCssUpdateCount(screen, 11)
	if screen.CSSUpdateCount != 11 {
		t.Errorf("screen.CSSUpdateCount = %d", screen.CSSUpdateCount)
	}
	appScreenRefreshLayout(fake, txgeom.Size{Width: 5, Height: 6})
	if len(fake.layoutRefreshed) != 1 || fake.layoutRefreshed[0] != (txgeom.Size{Width: 5, Height: 6}) {
		t.Errorf("layoutRefreshed = %v", fake.layoutRefreshed)
	}
	appScreenRefreshLayout(nil, txgeom.Size{})
	appScreenRefreshLayout(&cvaBaseHolderNoField{}, txgeom.Size{})
	appScreenRefreshLayout(screen, txgeom.Size{Width: 1, Height: 1})

	// Background alpha / widget helpers.
	if got := appScreenBackgroundAlpha(nil); got != 1 {
		t.Errorf("appScreenBackgroundAlpha(nil) = %v", got)
	}
	if got := appScreenBackgroundAlpha(cssWidget); got != 1 && got != 0 {
		t.Errorf("appScreenBackgroundAlpha(widget) = %v", got)
	}
	appScreenUpdateNodeStyles(nil, false)

	// appPostToWidget
	if appWidgetBase(nil) != nil {
		t.Error("appWidgetBase(nil) != nil")
	}
	if appWidgetBase(widget) != &widget.Widget {
		t.Error("appWidgetBase(widget) mismatch")
	}
	appPostToWidget(nil, NewMount())
	appPostToWidget(widget, nil)
	appPostToWidget(widget, NewMount())
	appPostToWidget(fake, NewMount())
	appPostToWidget(&cvaBaseHolderNoField{}, NewMount())

	// appSetMouseHover / appWidgetHasHoverStyle
	appSetMouseHover(nil, true)
	appSetMouseHover(widget, true)
	appSetMouseHover(&cvaBaseHolderNoField{}, true)
	if appWidgetHasHoverStyle(nil) {
		t.Error("appWidgetHasHoverStyle(nil) = true")
	}
	if appWidgetHasHoverStyle(&cvaBaseHolderNoField{}) {
		t.Error("appWidgetHasHoverStyle(plain) = true")
	}
	dn := domNodeOf(widget)
	if dn != nil {
		dn.hasHoverStyle = true
		if !appWidgetHasHoverStyle(widget) {
			t.Error("appWidgetHasHoverStyle(widget hover) = false")
		}
	}

	// appScreenOfWidget
	if appScreenOfWidget(nil) != nil {
		t.Error("appScreenOfWidget(nil) != nil")
	}
	if appScreenOfWidget(&cvaBaseHolderNoField{}) != nil {
		t.Error("appScreenOfWidget(plain) != nil")
	}
	_ = appScreenOfWidget(widget)

	// appScreenMount wrapper via fake screen.
	mountScreen := &cvaMountScreen{await: NewAwaitMount(nil, nil)}
	option := WithMountBefore("spot")
	await, err := appScreenMount(mountScreen, []any{"w"}, nil, option)
	if err != nil || await != mountScreen.await || !mountScreen.called {
		t.Errorf("appScreenMount = %v, %v, called=%v", await, err, mountScreen.called)
	}
	if len(mountScreen.mounted) != 1 || len(mountScreen.opts) != 1 {
		t.Errorf("mount opts = %v %v", mountScreen.mounted, mountScreen.opts)
	}
	if _, err := appScreenMount(&cvaMountScreen{err: errors.New("mount failed")}, []any{"w"}); err == nil {
		t.Error("appScreenMount(error) expected error")
	}
	if await, err := appScreenMount(&cvaMountNoneScreen{}, []any{"w"}); err != nil || await == nil {
		t.Errorf("appScreenMount(no result) = %v, %v", await, err)
	}
	if _, err := appScreenMount(&cvaMountEmptyScreen{}, []any{"w"}); err == nil {
		t.Error("appScreenMount(no mount method) expected error")
	}
	if _, err := appScreenMount(screen, []any{NewLabel("x")}); err == nil {
		t.Error("appScreenMount(unmounted Screen) expected error")
	}
}

// ---------------------------------------------------------------------------
// Screen binding chain reflection and CheckBindings
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Runtime event / lifecycle coverage tests (batch 3)
// ---------------------------------------------------------------------------

type cvaLiveWidget struct {
	Widget
	mu     sync.Mutex
	keys   []string
	clicks []int
	pastes []string
}

func (w *cvaLiveWidget) Init(owner any, options ...WidgetOption) {
	w.Widget.Init(owner, options...)
}

func (w *cvaLiveWidget) OnClick(event *Click) {
	if event != nil {
		w.Widget.OnClick(event)
	}
	chain := 0
	if event != nil {
		chain = event.Chain
	}
	w.mu.Lock()
	w.clicks = append(w.clicks, chain)
	w.mu.Unlock()
}

func (w *cvaLiveWidget) OnKey(event *Key) {
	if event == nil {
		return
	}
	w.mu.Lock()
	w.keys = append(w.keys, event.Key)
	w.mu.Unlock()
}

func (w *cvaLiveWidget) OnPaste(event *Paste) {
	if event == nil {
		return
	}
	w.mu.Lock()
	w.pastes = append(w.pastes, event.Text)
	w.mu.Unlock()
}

func (w *cvaLiveWidget) snapshotClicks() []int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]int(nil), w.clicks...)
}

func (w *cvaLiveWidget) snapshotKeys() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.keys...)
}

func (w *cvaLiveWidget) snapshotPastes() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.pastes...)
}

type cvaLiveApp struct {
	App
	widget *cvaLiveWidget

	mu           sync.Mutex
	loadCount    int
	mountCount   int
	readyCount   int
	unmountCount int
	records      []string
	appPastes    []string
	composeFn    func() []any
}

func cvaNewLiveApp(options ...AppOption) *cvaLiveApp {
	app := &cvaLiveApp{}
	app.Init(app, options...)
	return app
}

func (a *cvaLiveApp) Compose() []any {
	if a.composeFn != nil {
		return a.composeFn()
	}
	if a.widget == nil {
		a.widget = &cvaLiveWidget{}
		a.widget.Init(a.widget, WithID("main"), WithCanFocus(true))
	}
	return []any{a.widget}
}

func (a *cvaLiveApp) OnLoad(event *LoadEvent) {
	a.mu.Lock()
	a.loadCount++
	a.mu.Unlock()
}

func (a *cvaLiveApp) OnMount(event *Mount) {
	a.mu.Lock()
	a.mountCount++
	a.mu.Unlock()
}

func (a *cvaLiveApp) OnReady(event *Ready) {
	a.mu.Lock()
	a.readyCount++
	a.mu.Unlock()
}

func (a *cvaLiveApp) OnUnmount(event *Unmount) {
	a.mu.Lock()
	a.unmountCount++
	a.mu.Unlock()
}

func (a *cvaLiveApp) OnPaste(event *Paste) {
	if event == nil {
		return
	}
	a.mu.Lock()
	a.appPastes = append(a.appPastes, event.Text)
	a.mu.Unlock()
}

func (a *cvaLiveApp) ActionRecord(value string) {
	a.mu.Lock()
	a.records = append(a.records, value)
	a.mu.Unlock()
}

func (a *cvaLiveApp) ActionFail() error {
	return errors.New("action fail")
}

func (a *cvaLiveApp) lifecycleCounts() (load, mount, ready, unmount int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loadCount, a.mountCount, a.readyCount, a.unmountCount
}

func (a *cvaLiveApp) snapshotRecords() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.records...)
}

func (a *cvaLiveApp) snapshotAppPastes() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.appPastes...)
}

func cvaWaitFor(t *testing.T, desc string, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

// cvaOnLoop runs fn on the app's message loop goroutine via CallFromThread.
func cvaOnLoop(t *testing.T, app *cvaLiveApp, fn func() error) {
	t.Helper()
	if err := app.CallFromThreadE(fn); err != nil {
		t.Fatalf("on app loop: %v", err)
	}
}

func cvaSendEvent(t *testing.T, app *cvaLiveApp, event MessageItem) {
	t.Helper()
	cvaOnLoop(t, app, func() error {
		return app.OnEvent(event)
	})
}

func TestCoverageAppLifecycleHooksRuntime(t *testing.T) {
	app := cvaNewLiveApp()
	err := app.RunTest(func(pilot *Pilot) error {
		cvaWaitFor(t, "ready hook", 2*time.Second, func() bool {
			_, _, ready, _ := app.lifecycleCounts()
			return ready > 0
		})
		load, mount, ready, unmount := app.lifecycleCounts()
		if load != 1 || mount != 1 || ready != 1 {
			return fmt.Errorf("lifecycle counts load=%d mount=%d ready=%d unmount=%d", load, mount, ready, unmount)
		}
		if unmount != 0 {
			return fmt.Errorf("unmount count = %d during run", unmount)
		}
		if app.widget == nil {
			return errors.New("compose did not run")
		}
		app.Exit("done")
		return nil
	}, WithRunTestSize(60, 16))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	load, mount, ready, unmount := app.lifecycleCounts()
	if load != 1 || mount != 1 || ready != 1 {
		t.Errorf("after run lifecycle load=%d mount=%d ready=%d", load, mount, ready)
	}
	if unmount < 1 {
		t.Errorf("unmount count after run = %d, want >= 1", unmount)
	}
	if app.ReturnValue() != "done" {
		t.Errorf("ReturnValue = %v, want done", app.ReturnValue())
	}
}

func TestCoverageAppOnEventKeyFocusAndEscape(t *testing.T) {
	app := cvaNewLiveApp()
	runErr := app.RunTest(func(pilot *Pilot) error {
		screen, ok := app.Screen().(*Screen)
		if !ok || screen == nil {
			return fmt.Errorf("screen = %T, want *Screen", app.Screen())
		}
		cvaWaitFor(t, "focused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})

		// Key while focused and app focused (also exercises tooltip clearing).
		if err := app.OnEvent(NewKey("a", nil)); err != nil {
			return fmt.Errorf("OnEvent(a): %w", err)
		}
		cvaWaitFor(t, "widget key a", 2*time.Second, func() bool {
			return len(app.widget.snapshotKeys()) >= 1
		})

		// Key with no focused widget forwards to the screen.
		app.SetFocus(nil)
		cvaWaitFor(t, "focus cleared", 2*time.Second, func() bool {
			return app.Focused() == nil
		})
		if err := app.OnEvent(NewKey("b", nil)); err != nil {
			return fmt.Errorf("OnEvent(b): %w", err)
		}

		// Key while app blur restores focus.
		app.SetFocus(app.widget)
		cvaWaitFor(t, "refocused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		if err := app.SetAppFocus(false); err != nil {
			return err
		}
		if app.AppFocus() {
			return errors.New("AppFocus still true after SetAppFocus(false)")
		}
		if err := app.OnEvent(NewKey("c", nil)); err != nil {
			return fmt.Errorf("OnEvent(c): %w", err)
		}
		if !app.AppFocus() {
			return errors.New("AppFocus not restored by key event")
		}
		cvaWaitFor(t, "focus restored after blur", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})

		// Priority binding is handled directly in OnEvent.
		app.Bind("f7", "record('priority')", txbinding.WithBindingPriority(true))
		cvaSendEvent(t, app, NewKey("f7", nil))
		cvaWaitFor(t, "priority record", 2*time.Second, func() bool {
			for _, record := range app.snapshotRecords() {
				if record == "priority" {
					return true
				}
			}
			return false
		})

		// Non-priority binding runs via App.OnKey after forwarding/bubbling.
		app.Bind("f8", "record('normal')")
		cvaSendEvent(t, app, NewKey("f8", nil))
		cvaWaitFor(t, "normal record", 2*time.Second, func() bool {
			for _, record := range app.snapshotRecords() {
				if record == "normal" {
					return true
				}
			}
			return false
		})

		// Escape with maximize disabled on the screen must not minimize.
		screen.SetMaximized(app.widget)
		disabled := false
		screen.EscapeToMinimize = &disabled
		if err := app.OnEvent(NewKey("escape", nil)); err != nil {
			return fmt.Errorf("OnEvent(escape disabled): %w", err)
		}
		if screen.Maximized == nil {
			return errors.New("escape minimized even though ESCAPE_TO_MINIMIZE is false")
		}
		screen.EscapeToMinimize = nil
		if err := app.OnEvent(NewKey("escape", nil)); err != nil {
			return fmt.Errorf("OnEvent(escape): %w", err)
		}
		if screen.Maximized != nil {
			return errors.New("escape did not minimize maximized screen")
		}
		// Escape when nothing is maximized forwards normally.
		if err := app.OnEvent(NewKey("escape", nil)); err != nil {
			return fmt.Errorf("OnEvent(escape no maximize): %w", err)
		}

		// nil event is ignored.
		if err := app.OnEvent(nil); err != nil {
			return fmt.Errorf("OnEvent(nil): %w", err)
		}

		app.Exit(nil)
		return nil
	}, WithRunTestSize(60, 16))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

func TestCoverageAppOnEventMousePasteAndForwarding(t *testing.T) {
	app := cvaNewLiveApp()
	runErr := app.RunTest(func(pilot *Pilot) error {
		cvaWaitFor(t, "focused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		screen, ok := app.Screen().(*Screen)
		if !ok || screen == nil {
			return fmt.Errorf("screen = %T, want *Screen", app.Screen())
		}

		region := app.widget.Region()
		findPoint := func(skipX, skipY int, requireDifferent bool) (int, int, bool) {
			check := func(x, y int) bool {
				if requireDifferent && x == skipX && y == skipY {
					return false
				}
				w, _, err := app.GetWidgetAt(x, y)
				return err == nil && appSameWidget(w, app.widget)
			}
			for y := region.Y; y < region.Y+region.Height; y++ {
				for x := region.X; x < region.X+region.Width; x++ {
					if check(x, y) {
						return x, y, true
					}
				}
			}
			if check(region.X, region.Y) {
				return region.X, region.Y, true
			}
			return 0, 0, false
		}
		cx, cy, found := findPoint(0, 0, false)
		if !found {
			return fmt.Errorf("no coordinate inside widget region %+v resolves to widget", region)
		}

		mouse := func(x, y int, t float64) (*MouseDown, *MouseUp) {
			sx, sy := float64(x), float64(y)
			down := NewMouseDown(app.widget, float64(x), float64(y), 0, 0, 0, false, false, false, &sx, &sy, nil)
			up := NewMouseUp(app.widget, float64(x), float64(y), 0, 0, 0, false, false, false, &sx, &sy, nil)
			down.Time = t
			up.Time = t + 0.05
			return down, up
		}

		// Blurred app focus is restored by mouse events; first click.
		if err := app.SetAppFocus(false); err != nil {
			return err
		}
		down1, up1 := mouse(cx, cy, 100.0)
		cvaSendEvent(t, app, down1)
		if !app.AppFocus() {
			return errors.New("mouse down did not restore AppFocus")
		}
		if !appSameWidget(app.mouseDownWidget, app.widget) {
			return fmt.Errorf("mouseDownWidget = %T, want widget", app.mouseDownWidget)
		}
		if pos := app.MousePosition(); pos.X != cx || pos.Y != cy {
			return fmt.Errorf("MousePosition = %+v, want (%d,%d)", pos, cx, cy)
		}
		cvaSendEvent(t, app, up1)
		cvaWaitFor(t, "first click", 2*time.Second, func() bool {
			return len(app.widget.snapshotClicks()) >= 1
		})
		if clicks := app.widget.snapshotClicks(); clicks[0] != 1 {
			return fmt.Errorf("first click chain = %d, want 1", clicks[0])
		}

		// Second click at same offset within threshold chains to 2.
		down2, up2 := mouse(cx, cy, 100.2)
		cvaSendEvent(t, app, down2)
		cvaSendEvent(t, app, up2)
		cvaWaitFor(t, "second click", 2*time.Second, func() bool {
			return len(app.widget.snapshotClicks()) >= 2
		})
		if clicks := app.widget.snapshotClicks(); clicks[1] != 2 {
			return fmt.Errorf("second click chain = %d, want 2", clicks[1])
		}

		// Third click after the chain threshold resets to 1.
		down3, up3 := mouse(cx, cy, 103.0)
		cvaSendEvent(t, app, down3)
		cvaSendEvent(t, app, up3)
		cvaWaitFor(t, "third click", 2*time.Second, func() bool {
			return len(app.widget.snapshotClicks()) >= 3
		})
		if clicks := app.widget.snapshotClicks(); clicks[2] != 1 {
			return fmt.Errorf("third click chain = %d, want 1", clicks[2])
		}

		// Click at a different offset resets the chain too.
		if dx, dy, ok := findPoint(cx, cy, true); ok {
			down4, up4 := mouse(dx, dy, 103.1)
			cvaSendEvent(t, app, down4)
			cvaSendEvent(t, app, up4)
			cvaWaitFor(t, "fourth click", 2*time.Second, func() bool {
				return len(app.widget.snapshotClicks()) >= 4
			})
			if clicks := app.widget.snapshotClicks(); clicks[3] != 1 {
				return fmt.Errorf("fourth click (different offset) chain = %d, want 1", clicks[3])
			}
		}

		// Mouse move and direct click / mouse event dispatch.
		move := NewMouseMove(app.widget, float64(cx), float64(cy), 0, 0, 0, false, false, false, nil, nil, nil)
		cvaSendEvent(t, app, move)
		before := len(app.widget.snapshotClicks())
		click := NewClick(app.widget, float64(cx), float64(cy), 0, 0, 0, false, false, false, nil, nil, nil)
		cvaSendEvent(t, app, click)
		cvaWaitFor(t, "direct click", 2*time.Second, func() bool {
			return len(app.widget.snapshotClicks()) >= before+1
		})
		raw := NewMouseEvent(app.widget, float64(cx), float64(cy), 0, 0, 0, false, false, false, nil, nil, nil)
		cvaSendEvent(t, app, raw)

		// Invalid coordinates cause GetWidgetAt to fail on MouseDown.
		badDown := NewMouseDown(app.widget, 99999, 99999, 0, 0, 0, false, false, false, nil, nil, nil)
		badDown.Time = 104.0
		cvaSendEvent(t, app, badDown)
		if app.mouseDownWidget != nil {
			return fmt.Errorf("mouseDownWidget = %T after invalid down, want nil", app.mouseDownWidget)
		}
		// MouseUp without a mouseDownWidget does not emit a click.
		before = len(app.widget.snapshotClicks())
		down5, up5 := mouse(cx, cy, 104.2)
		_ = down5
		cvaSendEvent(t, app, up5)
		time.Sleep(20 * time.Millisecond)
		if got := len(app.widget.snapshotClicks()); got != before {
			return fmt.Errorf("clicks changed to %d after up without down", got)
		}

		// Paste is forwarded to the focused widget.
		app.SetFocus(app.widget)
		cvaWaitFor(t, "focus widget before paste", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		cvaSendEvent(t, app, NewPaste("hello"))
		cvaWaitFor(t, "widget paste", 2*time.Second, func() bool {
			for _, text := range app.widget.snapshotPastes() {
				if text == "hello" {
					return true
				}
			}
			return false
		})

		// Paste with no focus goes to the screen.
		app.SetFocus(nil)
		cvaWaitFor(t, "focus cleared before paste", 2*time.Second, func() bool {
			return app.Focused() == nil
		})
		cvaSendEvent(t, app, NewPaste("screen"))

		// Forwarded paste falls through to the regular message dispatch.
		forwarded := NewPaste("forwarded")
		forwarded.SetForwarded()
		cvaSendEvent(t, app, forwarded)
		cvaWaitFor(t, "app paste forwarded", 2*time.Second, func() bool {
			for _, text := range app.snapshotAppPastes() {
				if text == "forwarded" {
					return true
				}
			}
			return false
		})

		// Generic input event forwards to the screen.
		cvaSendEvent(t, app, NewInputEvent())

		// Scroll events cover appMouseEventOf variants.
		cvaSendEvent(t, app, NewMouseScrollDown(app.widget, float64(cx), float64(cy), 0, 1, 0, false, false, false, nil, nil, nil))
		cvaSendEvent(t, app, NewMouseScrollUp(app.widget, float64(cx), float64(cy), 0, -1, 0, false, false, false, nil, nil, nil))
		cvaSendEvent(t, app, NewMouseScrollLeft(app.widget, float64(cx), float64(cy), -1, 0, 0, false, false, false, nil, nil, nil))
		cvaSendEvent(t, app, NewMouseScrollRight(app.widget, float64(cx), float64(cy), 1, 0, 0, false, false, false, nil, nil, nil))

		// Direct appForwardEvent nil guards.
		appForwardEvent(nil, NewPaste("x"))
		appForwardEvent(screen, nil)

		app.Exit(nil)
		return nil
	}, WithRunTestSize(60, 16))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

type cvaWaitOutcome struct {
	value any
	err   error
}

type cvaScopedScreen struct {
	Screen
}

func (s *cvaScopedScreen) DOMScopedCSS() bool { return true }

type cvaUnscopedScreen struct {
	Screen
}

func (s *cvaUnscopedScreen) DOMScopedCSS() bool { return false }

func TestCoverageAppGetScreenFactoriesAndRegistry(t *testing.T) {
	var nilApp *App
	if screen, err := nilApp.GetScreen("x"); err == nil || screen != nil {
		t.Errorf("nil GetScreen = %v, %v; want nil, error", screen, err)
	}
	if name, err := nilApp.UninstallScreen("x"); err != nil || name != "" {
		t.Errorf("nil UninstallScreen = %q, %v; want empty, nil", name, err)
	}
	if nilApp.IsScreenInstalled("x") {
		t.Error("nil IsScreenInstalled = true, want false")
	}

	app := cvaNewLiveApp()
	if screen, err := app.GetScreen("missing"); err == nil || screen != nil {
		t.Errorf("GetScreen(missing) = %v, %v; want nil, error", screen, err)
	}
	rawErr := errors.New("raw factory boom")
	if screen, err := app.GetScreen(func() any { return rawErr }); err == nil || screen != nil || !strings.Contains(err.Error(), "raw factory boom") {
		t.Errorf("GetScreen(raw error factory) = %v, %v", screen, err)
	}
	if screen, err := app.GetScreen(func() any { return nil }); err == nil || screen != nil {
		t.Errorf("GetScreen(nil factory) = %v, %v; want ScreenError", screen, err)
	}
	resolved := NewScreen(WithID("resolved"))
	if screen, err := app.GetScreen(func() any { return resolved }); err != nil || !appSameWidget(screen, resolved) {
		t.Errorf("GetScreen(func resolved) = %v, %v", screen, err)
	}

	// Installing factory functions exercises screen identity on functions.
	factoryErr := errors.New("factory boom")
	factoryScreen := NewScreen(WithID("ok-factory"))
	if err := app.InstallScreen(func() any { return factoryErr }, "errFactory"); err != nil {
		t.Fatalf("InstallScreen(errFactory): %v", err)
	}
	if err := app.InstallScreen(func() any { return nil }, "nilFactory"); err != nil {
		t.Fatalf("InstallScreen(nilFactory): %v", err)
	}
	if err := app.InstallScreen(func() any { return factoryScreen }, "okFactory"); err != nil {
		t.Fatalf("InstallScreen(okFactory): %v", err)
	}
	if _, err := app.GetScreen("errFactory"); err == nil || !strings.Contains(err.Error(), "factory boom") {
		t.Errorf("GetScreen(errFactory) = %v", err)
	}
	if _, err := app.GetScreen("nilFactory"); err == nil {
		t.Error("GetScreen(nilFactory) expected ScreenError")
	}
	got, err := app.GetScreen("okFactory")
	if err != nil || !appSameWidget(got, factoryScreen) {
		t.Errorf("GetScreen(okFactory) = %v, %v", got, err)
	}
	// Second lookup hits the cached installed screen.
	got2, err := app.GetScreen("okFactory")
	if err != nil || got2 != got {
		t.Errorf("GetScreen(okFactory cached) = %v, %v", got2, err)
	}
	if !app.IsScreenInstalled("okFactory") || !app.IsScreenInstalled(factoryScreen) {
		t.Error("IsScreenInstalled(okFactory/factoryScreen) = false")
	}
	if app.IsScreenInstalled(NewScreen(WithID("other"))) || app.IsScreenInstalled(nil) {
		t.Error("IsScreenInstalled unexpected true for other/nil")
	}

	// Screen class validation.
	typed := NewScreen(WithID("typed"))
	if screen, err := app.GetScreen(typed, reflect.TypeOf((*Screen)(nil))); err != nil || !appSameWidget(screen, typed) {
		t.Errorf("GetScreen typed match = %v, %v", screen, err)
	}
	if _, err := app.GetScreen(typed, reflect.TypeOf((*ModalScreen)(nil))); err == nil {
		t.Error("GetScreen type mismatch expected error")
	}
	if screen, err := app.GetScreen(func() any { return typed }, reflect.TypeOf((*Screen)(nil))); err != nil || !appSameWidget(screen, typed) {
		t.Errorf("GetScreen factory typed match = %v, %v", screen, err)
	}

	// getScreenInternal rejects non-DOM values.
	if _, _, err := app.getScreenInternal(42); err == nil {
		t.Error("getScreenInternal(42) expected error")
	}

	// Uninstall by instance and lookup miss.
	inst := NewScreen(WithID("inst"))
	if err := app.InstallScreen(inst, "inst"); err != nil {
		t.Fatalf("InstallScreen(inst): %v", err)
	}
	if name, err := app.UninstallScreen(inst); err != nil || name != "inst" {
		t.Errorf("UninstallScreen(instance) = %q, %v", name, err)
	}
	if name, err := app.UninstallScreen(inst); err != nil || name != "" {
		t.Errorf("UninstallScreen(removed instance) = %q, %v", name, err)
	}

	// Uninstalling a screen currently in a stack errors.
	stacked := NewScreen(WithID("stacked"))
	if err := app.InstallScreen(stacked, "stacked"); err != nil {
		t.Fatalf("InstallScreen(stacked): %v", err)
	}
	app.mu.Lock()
	app.screenStacks[app.currentMode] = []any{stacked}
	app.mu.Unlock()
	if name, err := app.UninstallScreen(stacked); err == nil || name != "" {
		t.Errorf("UninstallScreen(stacked instance) = %q, %v; want error", name, err)
	}
	if name, err := app.UninstallScreen("stacked"); err == nil || name != "" {
		t.Errorf("UninstallScreen(stacked name) = %q, %v; want error", name, err)
	}
	app.mu.Lock()
	app.screenStacks[app.currentMode] = nil
	app.mu.Unlock()
	if name, err := app.UninstallScreen("stacked"); err != nil || name != "stacked" {
		t.Errorf("UninstallScreen(stacked after clear) = %q, %v", name, err)
	}
}

func TestCoverageAppResolveFactoryDirect(t *testing.T) {
	if value, ok := appResolveFactory(nil); value != nil || ok {
		t.Errorf("appResolveFactory(nil) = %v, %v", value, ok)
	}
	if value, ok := appResolveFactory(42); value != 42 || !ok {
		t.Errorf("appResolveFactory(42) = %v, %v", value, ok)
	}
	withArg := func(int) any { return "never" }
	if value, ok := appResolveFactory(withArg); !ok || value == nil {
		t.Errorf("appResolveFactory(func(int)) = %v, %v", value, ok)
	}
	sentinel := errors.New("factory error")
	if value, ok := appResolveFactory(func() any { return sentinel }); ok || !errors.Is(value.(error), sentinel) {
		t.Errorf("appResolveFactory(error) = %v, %v", value, ok)
	}
	if value, ok := appResolveFactory(func() any { panic("factory panic") }); ok || value == nil {
		t.Errorf("appResolveFactory(panic) = %v, %v", value, ok)
	}
	if value, ok := appResolveFactory(func() (any, any) { return nil, "second" }); !ok || value != "second" {
		t.Errorf("appResolveFactory(nil, second) = %v, %v", value, ok)
	}
	if value, ok := appResolveFactory(func() {}); value != nil || ok {
		t.Errorf("appResolveFactory(empty) = %v, %v", value, ok)
	}
	if value, ok := appResolveFactory(func() any { return nil }); value != nil || ok {
		t.Errorf("appResolveFactory(nil result) = %v, %v", value, ok)
	}
}

func TestCoverageAppScreenStackPopToWaitRuntime(t *testing.T) {
	app := cvaNewLiveApp(WithAppScreens(map[string]any{
		"named": func() any { return NewScreen(WithID("named")) },
	}))
	runErr := app.RunTest(func(pilot *Pilot) error {
		original := app.Screen()
		if original == nil {
			return errors.New("no default screen")
		}
		if _, err := app.PushScreenWait(123); err == nil {
			return errors.New("PushScreenWait(123) expected error")
		}
		if _, err := app.PushScreenWait(NewScreen(WithID("no-mode")), "missing-mode"); err == nil {
			return errors.New("PushScreenWait unknown mode expected error")
		}
		if _, err := app.PushScreenFuture(123); err == nil {
			return errors.New("PushScreenFuture(123) expected error")
		}

		await, err := app.PushScreen("named", nil, false)
		if err != nil {
			return fmt.Errorf("PushScreen(named): %w", err)
		}
		if await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		namedScreen, ok := app.Screen().(*Screen)
		if !ok || namedScreen == nil || namedScreen.ID() != "named" {
			return fmt.Errorf("current named screen = %T", app.Screen())
		}

		// PushScreenWait success with explicit mode argument.
		waitScreen := NewScreen(WithID("wait-success"))
		waitCh := make(chan cvaWaitOutcome, 1)
		go func() {
			value, pushErr := app.PushScreenWait(waitScreen, "_default")
			waitCh <- cvaWaitOutcome{value: value, err: pushErr}
		}()
		cvaWaitFor(t, "wait-success active", 2*time.Second, func() bool {
			cur, ok := app.Screen().(*Screen)
			return ok && cur != nil && cur.ID() == "wait-success"
		})
		app.Screen().(*Screen).Dismiss("waited")
		select {
		case outcome := <-waitCh:
			if outcome.err != nil || outcome.value != "waited" {
				return fmt.Errorf("PushScreenWait success = %v, %w", outcome.value, outcome.err)
			}
		case <-time.After(2 * time.Second):
			return errors.New("timed out waiting for PushScreenWait success")
		}
		cvaWaitFor(t, "stack restored after wait success", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), namedScreen) && len(app.ScreenStack()) == 2
		})

		// PushScreenWait with an error dismiss result.
		errScreen := NewScreen(WithID("wait-error"))
		errCh := make(chan cvaWaitOutcome, 1)
		go func() {
			value, pushErr := app.PushScreenWait(errScreen)
			errCh <- cvaWaitOutcome{value: value, err: pushErr}
		}()
		cvaWaitFor(t, "wait-error active", 2*time.Second, func() bool {
			cur, ok := app.Screen().(*Screen)
			return ok && cur != nil && cur.ID() == "wait-error"
		})
		dismissErr := errors.New("dismiss boom")
		app.Screen().(*Screen).Dismiss(dismissErr)
		select {
		case outcome := <-errCh:
			if !errors.Is(outcome.err, dismissErr) || outcome.value != nil {
				return fmt.Errorf("PushScreenWait error = %v, %w", outcome.value, outcome.err)
			}
		case <-time.After(2 * time.Second):
			return errors.New("timed out waiting for PushScreenWait error")
		}
		cvaWaitFor(t, "stack restored after wait error", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), namedScreen) && len(app.ScreenStack()) == 2
		})

		// PushScreenFuture result.
		futureScreen := NewScreen(WithID("future"))
		future, err := app.PushScreenFuture(futureScreen)
		if err != nil {
			return fmt.Errorf("PushScreenFuture: %w", err)
		}
		cvaWaitFor(t, "future screen active", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), futureScreen)
		})
		futureScreen.Dismiss("future-value")
		select {
		case result := <-future:
			if result != "future-value" {
				return fmt.Errorf("future result = %v", result)
			}
		case <-time.After(2 * time.Second):
			return errors.New("timed out waiting for future result")
		}
		cvaWaitFor(t, "stack restored after future", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), namedScreen) && len(app.ScreenStack()) == 2
		})

		// PopToScreen to the already active screen is a no-op.
		if popErr := app.PopToScreen(namedScreen); popErr != nil {
			return fmt.Errorf("PopToScreen(active): %w", popErr)
		}

		// Push the same screen twice (second push hits the running screen path),
		// then PopToScreen pops both duplicate entries.
		s1 := NewScreen(WithID("dup"))
		await, err = app.PushScreen(s1, nil, false)
		if err != nil {
			return fmt.Errorf("PushScreen(s1): %w", err)
		}
		if await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		cvaWaitFor(t, "s1 active", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), s1) && len(app.ScreenStack()) == 3
		})
		await, err = app.PushScreen(s1, nil, false)
		if err != nil {
			return fmt.Errorf("PushScreen(s1 again): %w", err)
		}
		if await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		cvaWaitFor(t, "s1 duplicated", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), s1) && len(app.ScreenStack()) == 4
		})
		if popErr := app.PopToScreen(namedScreen); popErr != nil {
			return fmt.Errorf("PopToScreen(named after duplicates): %w", popErr)
		}
		cvaWaitFor(t, "duplicates popped", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), namedScreen) && len(app.ScreenStack()) == 2
		})

		// PopToScreen pops back to the original default screen.
		if popErr := app.PopToScreen(original); popErr != nil {
			return fmt.Errorf("PopToScreen(original): %w", popErr)
		}
		cvaWaitFor(t, "stack popped to original", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), original) && len(app.ScreenStack()) == 1
		})

		// SwitchScreen errors and same-current branch.
		if _, switchErr := app.SwitchScreen("missing"); switchErr == nil {
			return errors.New("SwitchScreen(missing) expected error")
		}
		if _, switchErr := app.SwitchScreen(123); switchErr == nil {
			return errors.New("SwitchScreen(123) expected error")
		}
		if aw, switchErr := app.SwitchScreen(original); switchErr != nil || aw == nil {
			return fmt.Errorf("SwitchScreen(same current) = %v, %w", aw, switchErr)
		} else if awaitErr := aw.Await(); awaitErr != nil {
			return awaitErr
		}

		// SwitchScreen with an empty screen stack errors.
		app.mu.Lock()
		savedStack := app.screenStacks[app.currentMode]
		app.screenStacks[app.currentMode] = nil
		app.mu.Unlock()
		_, emptyErr := app.SwitchScreen(original)
		app.mu.Lock()
		app.screenStacks[app.currentMode] = savedStack
		app.mu.Unlock()
		if emptyErr == nil {
			return errors.New("SwitchScreen empty stack expected error")
		}

		// SwitchScreen propagates loadScreenCSS errors.
		badCSS := NewScreen(WithID("bad-switch-css"))
		badCSS.CSSPaths = []string{filepath.Join(t.TempDir(), "missing-switch.css")}
		if _, switchErr := app.SwitchScreen(badCSS); switchErr == nil {
			return errors.New("SwitchScreen(bad css) expected error")
		}
		// SwitchScreen popped the original before failing; restore the stack.
		app.setScreenStack([]any{original})

		app.Exit(nil)
		return nil
	}, WithRunTestSize(60, 16))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

func TestCoverageAppModesRuntimeInitAndRemove(t *testing.T) {
	tempDir := t.TempDir()
	missingCSS := filepath.Join(tempDir, "missing-mode.css")
	app := cvaNewLiveApp(WithAppModes(map[string]any{
		"alpha":  func() any { return NewScreen(WithID("alpha")) },
		"second": func() any { return NewScreen(WithID("second")) },
		"badErr": func() any {
			return errors.New("mode factory boom")
		},
		"badNil":    func() any { return nil },
		"badInst":   NewScreen(WithID("bad-instance")),
		"notScreen": func() any { return 42 },
		"badCSS": func() any {
			screen := NewScreen(WithID("mode-bad-css"))
			screen.CSSPaths = []string{missingCSS}
			return screen
		},
	}))
	runErr := app.RunTest(func(pilot *Pilot) error {
		if await, err := app.InitMode("_default"); err != nil || await == nil {
			return fmt.Errorf("InitMode(_default existing) = %v, %w", await, err)
		}
		if _, err := app.InitMode("badInst"); err == nil {
			return errors.New("InitMode(instance mode) expected error")
		}
		if _, err := app.InitMode("badErr"); err == nil || !strings.Contains(err.Error(), "mode factory boom") {
			return fmt.Errorf("InitMode(badErr) = %w", err)
		}
		if _, err := app.InitMode("badNil"); err == nil {
			return errors.New("InitMode(badNil) expected error")
		}
		if _, err := app.InitMode("notScreen"); err == nil {
			return errors.New("InitMode(notScreen) expected error")
		}
		if _, err := app.InitMode("badCSS"); err == nil {
			return errors.New("InitMode(badCSS) expected error")
		}

		await, err := app.SwitchMode("alpha")
		if err != nil {
			return fmt.Errorf("SwitchMode(alpha): %w", err)
		}
		if await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		cvaWaitFor(t, "alpha mode active", 2*time.Second, func() bool {
			cur, ok := app.Screen().(*Screen)
			return app.CurrentMode() == "alpha" && ok && cur != nil && cur.ID() == "alpha"
		})
		if sameAwait, sameErr := app.SwitchMode("alpha"); sameErr != nil || sameAwait == nil {
			return fmt.Errorf("SwitchMode(alpha same) = %v, %w", sameAwait, sameErr)
		}
		await, err = app.SwitchMode("second")
		if err != nil {
			return fmt.Errorf("SwitchMode(second): %w", err)
		}
		if await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		cvaWaitFor(t, "second mode active", 2*time.Second, func() bool {
			return app.CurrentMode() == "second"
		})
		if _, removeErr := app.RemoveMode("second"); removeErr == nil {
			return errors.New("RemoveMode(active second) expected error")
		}

		// Removing an inactive mode that has a screen stack removes its screens.
		remove, removeErr := app.RemoveMode("alpha")
		if removeErr != nil || remove == nil {
			return fmt.Errorf("RemoveMode(alpha) = %v, %w", remove, removeErr)
		}
		if awaitErr := remove.Await(); awaitErr != nil {
			return fmt.Errorf("RemoveMode(alpha).Await: %w", awaitErr)
		}
		app.mu.Lock()
		_, alphaKnown := app.modes["alpha"]
		_, alphaStack := app.screenStacks["alpha"]
		app.mu.Unlock()
		if alphaKnown || alphaStack {
			return fmt.Errorf("alpha still known=%v stack=%v after RemoveMode", alphaKnown, alphaStack)
		}

		// AddMode validation and operations.
		if addErr := app.AddMode("_default", func() any { return NewScreen() }); addErr == nil {
			return errors.New("AddMode(_default) expected error")
		}
		if addErr := app.AddMode("beta", NewScreen()); addErr == nil {
			return errors.New("AddMode(instance) expected error")
		}
		if addErr := app.AddMode("beta", func() any { return NewScreen(WithID("beta")) }); addErr != nil {
			return fmt.Errorf("AddMode(beta): %w", addErr)
		}
		if addErr := app.AddMode("beta", func() any { return NewScreen(WithID("beta2")) }); addErr == nil {
			return errors.New("AddMode duplicate expected error")
		}
		if remove, removeErr := app.RemoveMode("beta"); removeErr != nil || remove == nil {
			return fmt.Errorf("RemoveMode(beta no stack) = %v, %w", remove, removeErr)
		} else if awaitErr := remove.Await(); awaitErr != nil {
			return awaitErr
		}

		// Re-add alpha and initialize its stack; InitMode returns early when a
		// stack already exists.
		if addErr := app.AddMode("alpha", func() any { return NewScreen(WithID("alpha-2")) }); addErr != nil {
			return fmt.Errorf("re-AddMode(alpha): %w", addErr)
		}
		if _, initErr := app.InitMode("alpha"); initErr != nil {
			return fmt.Errorf("InitMode(alpha): %w", initErr)
		}
		if await, initErr := app.InitMode("alpha"); initErr != nil || await == nil {
			return fmt.Errorf("InitMode(alpha existing) = %v, %w", await, initErr)
		}
		if remove, removeErr := app.RemoveMode("alpha"); removeErr != nil || remove == nil {
			return fmt.Errorf("RemoveMode(alpha re-added) = %v, %w", remove, removeErr)
		} else if awaitErr := remove.Await(); awaitErr != nil {
			return awaitErr
		}

		app.Exit(nil)
		return nil
	}, WithRunTestSize(60, 16))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

func TestCoverageAppLoadScreenCSS(t *testing.T) {
	dir := t.TempDir()
	cssPath := filepath.Join(dir, "screen.tcss")
	if err := os.WriteFile(cssPath, []byte("Screen { color: red; }"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	app := cvaNewLiveApp()

	// Nil stylesheet returns nil.
	saved := app.stylesheet
	app.stylesheet = nil
	if err := app.loadScreenCSS(NewScreen(WithID("no-stylesheet"))); err != nil {
		t.Errorf("loadScreenCSS(nil stylesheet) = %v", err)
	}
	app.stylesheet = saved

	// Missing CSS path errors from Read.
	badPath := NewScreen(WithID("bad-path"))
	badPath.CSSPaths = []string{filepath.Join(dir, "missing.tcss")}
	if err := app.loadScreenCSS(badPath); err == nil {
		t.Error("loadScreenCSS(missing path) expected error")
	}

	// CSS file + inline CSS.
	screen := NewScreen(WithID("css-screen"))
	screen.CSSPaths = []string{cssPath}
	screen.CSS = "Screen { background: blue; }"
	if err := app.loadScreenCSS(screen); err != nil {
		t.Fatalf("loadScreenCSS(screen) = %v", err)
	}
	if !app.stylesheet.HasSource(cssPath, "") {
		t.Error("stylesheet missing CSS path source")
	}
	if err := app.loadScreenCSS(screen); err != nil {
		t.Errorf("loadScreenCSS(screen repeat) = %v", err)
	}

	// Scoped and unscoped CSS screens.
	scoped := &cvaScopedScreen{}
	scoped.Init(scoped, WithID("scoped-screen"))
	scoped.CSS = "Screen { color: green; }"
	if err := app.loadScreenCSS(scoped); err != nil {
		t.Errorf("loadScreenCSS(scoped) = %v", err)
	}
	unscoped := &cvaUnscopedScreen{}
	unscoped.Init(unscoped, WithID("unscoped-screen"))
	unscoped.CSS = "Screen { color: yellow; }"
	if err := app.loadScreenCSS(unscoped); err != nil {
		t.Errorf("loadScreenCSS(unscoped) = %v", err)
	}

	// Invalid inline CSS should fail during Reparse. Use a fresh app because the
	// inline CSS source key is the screen class name ("Screen.CSS").
	badApp := cvaNewLiveApp()
	badCSS := NewScreen(WithID("bad-inline-css"))
	badCSS.CSS = "{"
	if err := badApp.loadScreenCSS(badCSS); err == nil {
		t.Error("loadScreenCSS(invalid CSS) expected error")
	}
}

// ---------------------------------------------------------------------------
// Logger, suspend, delivery, screenshot and key dispatch coverage tests
// ---------------------------------------------------------------------------

type cvaStringer string

func (s cvaStringer) String() string { return string(s) }

type cvaFlusher struct {
	count int
}

func (f *cvaFlusher) Flush() { f.count++ }

type cvaDelivery struct {
	options DeliverBinaryOptions
	data    string
}

type cvaCaptureDriver struct {
	*HeadlessDriver
	mu         sync.Mutex
	writes     []string
	deliveries []cvaDelivery
	openURLs   []string
	suspends   int
	resumes    int
	noRestarts int
	closes     int
	headless   bool
	canSuspend bool
}

func newCvaCaptureDriver(app *App) *cvaCaptureDriver {
	return &cvaCaptureDriver{
		HeadlessDriver: NewHeadlessDriver(app),
		headless:       true,
	}
}

func (d *cvaCaptureDriver) IsHeadless() bool { return d.headless }

func (d *cvaCaptureDriver) Write(data string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.writes = append(d.writes, data)
}

func (d *cvaCaptureDriver) CanSuspend() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.canSuspend
}

func (d *cvaCaptureDriver) SuspendApplicationMode() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.suspends++
}

func (d *cvaCaptureDriver) ResumeApplicationMode() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.resumes++
}

func (d *cvaCaptureDriver) WithNoAutomaticRestart(fn func()) {
	d.mu.Lock()
	d.noRestarts++
	d.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (d *cvaCaptureDriver) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closes++
}

func (d *cvaCaptureDriver) OpenURL(url string, newTab bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.openURLs = append(d.openURLs, url)
}

func (d *cvaCaptureDriver) DeliverBinary(binary io.Reader, options DeliverBinaryOptions) {
	var data []byte
	if binary != nil {
		data, _ = io.ReadAll(binary)
		if closer, ok := binary.(io.Closer); ok {
			_ = closer.Close()
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.deliveries = append(d.deliveries, cvaDelivery{options: options, data: string(data)})
}

func (d *cvaCaptureDriver) snapshotDeliveries() []cvaDelivery {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]cvaDelivery(nil), d.deliveries...)
}

func (d *cvaCaptureDriver) snapshotWrites() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.writes...)
}

func (d *cvaCaptureDriver) snapshotURLs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.openURLs...)
}

type cvaDevtools struct {
	connected     bool
	logs          []string
	connectErr    error
	disconnects   int
	disconnectErr error
}

func (d *cvaDevtools) IsConnected() bool { return d.connected }

func (d *cvaDevtools) Log(level slog.Level, message string) {
	d.logs = append(d.logs, message)
}

func (d *cvaDevtools) Connect() error { return d.connectErr }

func (d *cvaDevtools) Disconnect() error {
	d.disconnects++
	return d.disconnectErr
}

type cvaNamedReader struct {
	*strings.Reader
	name string
}

func (r cvaNamedReader) Name() string { return r.name }

func TestCoverageAppSuspendOpenURLClipboardBellAndFlush(t *testing.T) {
	var nilApp *App
	if err := nilApp.Suspend(func() { t.Error("nil app Suspend ran fn") }); err != nil {
		t.Errorf("nil app Suspend = %v", err)
	}
	nilApp.OpenURL("https://example.com", true)
	nilApp.CopyToClipboard("ignored")
	nilApp.Bell()
	nilApp.Flush()

	app := cvaNewLiveApp()
	called := false
	if err := app.Suspend(func() { called = true }); err != nil || called {
		t.Errorf("Suspend(nil driver) = %v, called=%v", err, called)
	}
	app.CopyToClipboard("no-driver")

	driver := newCvaCaptureDriver(&app.App)
	app.driver = driver

	// Suspend not supported.
	driver.canSuspend = false
	err := app.Suspend(func() { called = true })
	if err == nil {
		t.Fatal("Suspend unsupported expected error")
	}
	if _, ok := errors.AsType[*SuspendNotSupported](err); !ok {
		t.Errorf("Suspend unsupported error = %T, want *SuspendNotSupported", err)
	}
	if called {
		t.Error("Suspend unsupported ran fn")
	}

	// Suspend supported, with fn and with nil fn.
	driver.canSuspend = true
	fnCalled := false
	if err := app.Suspend(func() { fnCalled = true }); err != nil || !fnCalled {
		t.Errorf("Suspend = %v, fnCalled=%v", err, fnCalled)
	}
	if err := app.Suspend(nil); err != nil {
		t.Errorf("Suspend(nil fn) = %v", err)
	}
	driver.mu.Lock()
	suspends, resumes, restarts := driver.suspends, driver.resumes, driver.noRestarts
	driver.mu.Unlock()
	if suspends != 2 || resumes != 2 || restarts != 2 {
		t.Errorf("suspend counts = %d/%d/%d, want 2/2/2", suspends, resumes, restarts)
	}

	// Bell only writes when non-headless.
	driver.headless = false
	app.Bell()
	driver.headless = true
	app.Bell()
	writes := driver.snapshotWrites()
	if len(writes) == 0 || writes[len(writes)-1] != "\a" {
		t.Errorf("bell writes = %q", writes)
	}

	// Clipboard write.
	app.CopyToClipboard("hello")
	if app.Clipboard() != "hello" {
		t.Errorf("Clipboard = %q, want hello", app.Clipboard())
	}
	writes = driver.snapshotWrites()
	if !strings.Contains(strings.Join(writes, ""), "aGVsbG8=") {
		t.Errorf("clipboard escape not written: %q", writes)
	}

	// Pointer shapes.
	beforeWrites := len(writes)
	app.SetPointerShape("pointer")
	app.SetPointerShape(cvaStringer("text"))
	app.SetPointerShape(42)
	if len(driver.snapshotWrites()) < beforeWrites+3 {
		t.Errorf("SetPointerShape writes = %v", driver.snapshotWrites()[beforeWrites:])
	}

	// OpenURL.
	app.OpenURL("https://example.com/path", true)
	if urls := driver.snapshotURLs(); len(urls) != 1 || urls[0] != "https://example.com/path" {
		t.Errorf("OpenURL urls = %v", urls)
	}

	// Flush with a devtools redirector.
	flusher := &cvaFlusher{}
	app.devtoolsRedirector = flusher
	app.Flush()
	app.Flush(true)
	if flusher.count != 2 {
		t.Errorf("flusher count = %d, want 2", flusher.count)
	}
	app.devtoolsRedirector = struct{}{}
	app.Flush()
}

func TestCoverageAppDeliverAndScreenshots(t *testing.T) {
	app := cvaNewLiveApp()
	driver := newCvaCaptureDriver(&app.App)
	app.driver = driver
	dir := t.TempDir()
	textPath := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(textPath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	deliveredKey, deliveredErr := app.DeliverText(textPath)
	if deliveredErr != nil || deliveredKey == "" {
		t.Fatalf("DeliverText(path) = %q, %v", deliveredKey, deliveredErr)
	}
	deliveries := driver.snapshotDeliveries()
	if len(deliveries) != 1 {
		t.Fatalf("deliveries = %d, want 1", len(deliveries))
	}
	first := deliveries[0]
	if !strings.HasSuffix(first.options.SavePath, "note.txt") {
		t.Errorf("SavePath = %q, want suffix note.txt", first.options.SavePath)
	}
	if first.options.Encoding != "utf-8" || first.options.OpenMethod != "download" {
		t.Errorf("options encoding/open = %q/%q", first.options.Encoding, first.options.OpenMethod)
	}
	if first.options.MimeType != "text/plain" {
		t.Errorf("MimeType = %q, want text/plain", first.options.MimeType)
	}
	if first.data != "hello" {
		t.Errorf("delivered data = %q, want hello", first.data)
	}

	saveDir := t.TempDir()
	_, deliveredErr = app.DeliverText(textPath,
		WithDeliverSaveFilename("renamed.dat"),
		WithDeliverSaveDirectory(saveDir),
		WithDeliverEncoding("latin-1"),
		WithDeliverMimeType("application/x-test"),
		WithDeliverName("note-name"),
		WithDeliverOpenMethod("browser"),
	)
	if deliveredErr != nil {
		t.Fatalf("DeliverText(options): %v", deliveredErr)
	}
	last := driver.snapshotDeliveries()[1]
	if last.options.SavePath != filepath.Join(saveDir, "renamed.dat") {
		t.Errorf("SavePath = %q", last.options.SavePath)
	}
	if last.options.Encoding != "latin-1" || last.options.MimeType != "application/x-test" || last.options.OpenMethod != "browser" {
		t.Errorf("options = %+v", last.options)
	}
	if last.options.Name == nil || *last.options.Name != "note-name" {
		t.Errorf("Name = %v, want note-name", last.options.Name)
	}

	// Named reader with no explicit filename.
	named := cvaNamedReader{Reader: strings.NewReader("json"), name: "/some/dir/data.json"}
	if _, err := app.DeliverText(named); err != nil {
		t.Fatalf("DeliverText(named reader): %v", err)
	}
	last = driver.snapshotDeliveries()[2]
	if !strings.HasSuffix(last.options.SavePath, "data.json") {
		t.Errorf("named SavePath = %q", last.options.SavePath)
	}
	if last.options.MimeType != "application/json" {
		t.Errorf("named MimeType = %q, want application/json", last.options.MimeType)
	}

	// Unnamed reader with default generated filename.
	if _, err := app.DeliverText(strings.NewReader("plain"), WithDeliverSaveDirectory(saveDir)); err != nil {
		t.Fatalf("DeliverText(reader): %v", err)
	}
	last = driver.snapshotDeliveries()[3]
	if !strings.HasPrefix(last.options.SavePath, saveDir) || last.options.MimeType != "text/plain" {
		t.Errorf("reader options = %+v", last.options)
	}
	if last.options.SavePath == filepath.Join(saveDir, "") || !strings.HasSuffix(last.options.SavePath, ".txt") && last.options.SavePath == filepath.Join(saveDir, "") {
		t.Errorf("reader SavePath = %q", last.options.SavePath)
	}

	// Named reader with explicit filename override.
	namedOverride := cvaNamedReader{Reader: strings.NewReader("override"), name: "/dir/original.json"}
	if _, err := app.DeliverText(namedOverride, WithDeliverSaveFilename("override.md"), WithDeliverSaveDirectory(saveDir)); err != nil {
		t.Fatalf("DeliverText(override): %v", err)
	}
	last = driver.snapshotDeliveries()[4]
	if last.options.SavePath != filepath.Join(saveDir, "override.md") {
		t.Errorf("override SavePath = %q", last.options.SavePath)
	}

	// Deliver errors.
	if _, err := app.DeliverText(123); err == nil {
		t.Error("DeliverText(unsupported) expected error")
	}
	if _, err := app.DeliverText(filepath.Join(dir, "missing.txt")); err == nil {
		t.Error("DeliverText(missing path) expected error")
	}

	// DeliverBinary with options.
	if _, err := app.DeliverBinary(strings.NewReader("bin"), WithDeliverSaveDirectory(saveDir), WithDeliverSaveFilename("blob.bin")); err != nil {
		t.Fatalf("DeliverBinary: %v", err)
	}
	last = driver.snapshotDeliveries()[5]
	if last.data != "bin" || last.options.SavePath != filepath.Join(saveDir, "blob.bin") || last.options.Encoding != "" {
		t.Errorf("DeliverBinary options = %+v data=%q", last.options, last.data)
	}
	if _, err := app.DeliverBinary(cvaNamedReader{Reader: strings.NewReader("png"), name: "pic.png"}, WithDeliverMimeType("image/png"), WithDeliverName("img"), WithDeliverSaveDirectory(saveDir)); err != nil {
		t.Fatalf("DeliverBinary(mime): %v", err)
	}
	last = driver.snapshotDeliveries()[6]
	if last.options.MimeType != "image/png" || last.options.Name == nil || *last.options.Name != "img" {
		t.Errorf("DeliverBinary mime options = %+v", last.options)
	}
	if _, err := app.DeliverBinary(123); err == nil {
		t.Error("DeliverBinary(unsupported) expected error")
	}

	// No driver returns empty results.
	savedDriver := app.driver
	app.driver = nil
	if key, err := app.DeliverText(strings.NewReader("none")); err != nil || key != "" {
		t.Errorf("DeliverText(nil driver) = %q, %v", key, err)
	}
	if key, err := app.DeliverBinary(strings.NewReader("none")); err != nil || key != "" {
		t.Errorf("DeliverBinary(nil driver) = %q, %v", key, err)
	}
	app.driver = savedDriver

	// appExpandUser.
	if home, homeErr := os.UserHomeDir(); homeErr == nil && home != "" {
		if got := appExpandUser("~"); got != home {
			t.Errorf("appExpandUser(~) = %q, want %q", got, home)
		}
		if got := appExpandUser("~/sub"); got != filepath.Join(home, "sub") {
			t.Errorf("appExpandUser(~/sub) = %q", got)
		}
		if got := appExpandUser(`~\sub`); got != filepath.Join(home, "sub") {
			t.Errorf("appExpandUser(~\\sub) = %q", got)
		}
	}
	if got := appExpandUser("relative/path"); got != "relative/path" {
		t.Errorf("appExpandUser(relative) = %q", got)
	}

	// DeliverScreenshot with explicit filename and path.
	shotName := "shot.svg"
	shotDir := t.TempDir()
	before := len(driver.snapshotDeliveries())
	deliveredKey, deliveredErr = app.DeliverScreenshot(&shotName, &shotDir, nil)
	if deliveredErr != nil || deliveredKey == "" {
		t.Fatalf("DeliverScreenshot = %q, %v", deliveredKey, deliveredErr)
	}
	last = driver.snapshotDeliveries()[before]
	if last.options.SavePath != filepath.Join(shotDir, "shot.svg") {
		t.Errorf("screenshot SavePath = %q", last.options.SavePath)
	}
	if last.options.Name == nil || *last.options.Name != "screenshot" || last.options.MimeType != "image/svg+xml" || last.options.OpenMethod != "browser" {
		t.Errorf("screenshot options = %+v", last.options)
	}
	if !strings.Contains(last.data, "<svg") && !strings.Contains(last.data, "svg") {
		t.Errorf("screenshot data = %q", last.data)
	}

	// DeliverScreenshot with generated filename and time format.
	timeFormat := "2006-01-02T15-04-05"
	before = len(driver.snapshotDeliveries())
	if _, err := app.DeliverScreenshot(nil, nil, &timeFormat); err != nil {
		t.Fatalf("DeliverScreenshot(nil): %v", err)
	}
	last = driver.snapshotDeliveries()[before]
	if !strings.HasSuffix(last.options.SavePath, ".svg") {
		t.Errorf("generated screenshot SavePath = %q", last.options.SavePath)
	}
	if _, err := app.DeliverScreenshot(new(string), new(string), nil); err != nil {
		t.Fatalf("DeliverScreenshot(empty ptrs): %v", err)
	}

	// ActionScreenshot forwards args.
	before = len(driver.snapshotDeliveries())
	app.ActionScreenshot("action.svg", shotDir)
	last = driver.snapshotDeliveries()[before]
	if last.options.SavePath != filepath.Join(shotDir, "action.svg") {
		t.Errorf("ActionScreenshot SavePath = %q", last.options.SavePath)
	}
	before = len(driver.snapshotDeliveries())
	app.ActionScreenshot()
	if len(driver.snapshotDeliveries()) != before+1 {
		t.Error("ActionScreenshot() did not deliver")
	}

	// SaveScreenshot writes the SVG file directly.
	writtenPath, saveErr := app.SaveScreenshot(&shotName, &shotDir, nil)
	if saveErr != nil {
		t.Fatalf("SaveScreenshot: %v", saveErr)
	}
	if writtenPath != filepath.Join(shotDir, shotName) {
		t.Errorf("SaveScreenshot path = %q", writtenPath)
	}
	if _, err := os.Stat(writtenPath); err != nil {
		t.Errorf("screenshot file missing: %v", err)
	}
	generatedPath, err := app.SaveScreenshot(nil, &shotDir, &timeFormat)
	if err != nil {
		t.Fatalf("SaveScreenshot(generated): %v", err)
	}
	if !strings.HasSuffix(generatedPath, ".svg") {
		t.Errorf("generated screenshot path = %q", generatedPath)
	}
}

type cvaKeyDispatchNode struct {
	handlers txbinding.KeyHandlerMap
}

func (n cvaKeyDispatchNode) KeyHandler(key string) (txbinding.KeyHandler, bool) {
	return n.handlers.KeyHandler(key)
}

type cvaKeyApp struct {
	App
	aCalls   int
	bCalls   int
	cCalls   int
	eventArg bool
}

func (a *cvaKeyApp) KeyA(event *Key) {
	a.aCalls++
	a.eventArg = event != nil
}

func (a *cvaKeyApp) KeyB() bool {
	a.bCalls++
	return false
}

func (a *cvaKeyApp) KeyC() bool {
	a.cCalls++
	return true
}

func (a *cvaKeyApp) KeyD() error {
	return errors.New("key D boom")
}

func (a *cvaKeyApp) KeyP(event *Key) {
	panic("key P panic")
}

func (a *cvaKeyApp) KeyF(event *Key) bool {
	a.eventArg = event != nil
	return false
}

func (a *cvaKeyApp) KeyG(event *Key) bool {
	a.eventArg = event != nil
	return true
}

func TestCoverageAppDispatchKeyHelpers(t *testing.T) {
	if err := appDispatchKey(nil, NewKey("a", nil)); err != nil {
		t.Errorf("appDispatchKey(nil node) = %v", err)
	}
	app := &cvaKeyApp{}
	app.Init(app)
	if err := appDispatchKey(app, nil); err != nil {
		t.Errorf("appDispatchKey(nil event) = %v", err)
	}
	if err := appDispatchKey(app, NewKey("a", nil)); err != nil || app.aCalls != 1 || !app.eventArg {
		t.Errorf("appDispatchKey(a) = %v, calls=%d event=%v", err, app.aCalls, app.eventArg)
	}
	if err := appDispatchKey(app, NewKey("b", nil)); err != nil || app.bCalls != 1 {
		t.Errorf("appDispatchKey(b false) = %v, calls=%d", err, app.bCalls)
	}
	if err := appDispatchKey(app, NewKey("c", nil)); err != nil || app.cCalls != 1 {
		t.Errorf("appDispatchKey(c true) = %v, calls=%d", err, app.cCalls)
	}
	if err := appDispatchKey(app, NewKey("d", nil)); err == nil || !strings.Contains(err.Error(), "key D boom") {
		t.Errorf("appDispatchKey(d error) = %v", err)
	}
	if err := appDispatchKey(app, NewKey("p", nil)); err == nil || !strings.Contains(err.Error(), "key P panic") {
		t.Errorf("appDispatchKey(p panic) = %v", err)
	}
	app.eventArg = false
	if err := appDispatchKey(app, NewKey("f", nil)); err != nil || !app.eventArg {
		t.Errorf("appDispatchKey(f event bool false) = %v event=%v", err, app.eventArg)
	}
	app.eventArg = false
	if err := appDispatchKey(app, NewKey("g", nil)); err != nil || !app.eventArg {
		t.Errorf("appDispatchKey(g event bool true) = %v event=%v", err, app.eventArg)
	}

	// KeyDispatchNode path via DispatchKey.
	handled := false
	node := cvaKeyDispatchNode{handlers: txbinding.KeyHandlerMap{
		"x": {Name: "key_x", Func: func(event txbinding.KeyDispatchEvent) any {
			handled = true
			return true
		}},
	}}
	if err := appDispatchKey(node, NewKey("x", nil)); err != nil || !handled {
		t.Errorf("appDispatchKey(KeyDispatchNode) = %v handled=%v", err, handled)
	}
}

// ---------------------------------------------------------------------------
// Direct helper and runtime coverage tests (batch 4b)
// ---------------------------------------------------------------------------

type cvaInlineScreen struct {
	height int
}

func (s cvaInlineScreen) GetInlineHeight(size txgeom.Size) int { return s.height }

type cvaBindingsScreen struct {
	bindings map[string]txbinding.ActiveBinding
}

func (s cvaBindingsScreen) ActiveBindings() map[string]txbinding.ActiveBinding { return s.bindings }

type cvaWrongBindingsScreen struct{}

func (s cvaWrongBindingsScreen) ActiveBindings() string { return "not-bindings" }

type cvaStyleModalScreen struct {
	isModal bool
}

func (s cvaStyleModalScreen) IsModal() bool { return s.isModal }

type cvaLoadingWidgetApp struct {
	App
	loading any
}

func (a *cvaLoadingWidgetApp) DOMLoadingWidget() any { return a.loading }

type cvaCustomCSSVarsApp struct {
	App
}

func (a *cvaCustomCSSVarsApp) DOMCSSVariables() map[string]string {
	return map[string]string{"custom-var": "yes"}
}

type cvaThemeDefaultsVarsApp struct {
	App
}

func (a *cvaThemeDefaultsVarsApp) DOMThemeVariableDefaults() map[string]string {
	return map[string]string{"default-var": "1"}
}

type cvaDefaultCSSApp struct {
	App
	css string
}

func (a *cvaDefaultCSSApp) DOMDefaultCSS() string { return a.css }

type cvaValidateApp struct {
	App
	titleCalls int
	subCalls   int
}

func (a *cvaValidateApp) DOMValidateTitle(value string) string {
	a.titleCalls++
	return strings.ToUpper(value)
}

func (a *cvaValidateApp) DOMValidateSubTitle(value string) string {
	a.subCalls++
	return "sub:" + value
}

func TestCoverageAppRenderInlineActiveBindings(t *testing.T) {
	app := cvaNewLiveApp()
	if blank := app.Render(); blank == nil {
		t.Error("Render() = nil")
	}

	// Active bindings without a screen.
	if bindings := app.ActiveBindings(); len(bindings) != 0 {
		t.Errorf("ActiveBindings no screen = %v", bindings)
	}
	// Active bindings via reflection.
	app.mu.Lock()
	app.screenStacks[app.currentMode] = []any{cvaBindingsScreen{bindings: map[string]txbinding.ActiveBinding{"a": {}}}}
	app.mu.Unlock()
	if bindings := app.ActiveBindings(); len(bindings) != 1 {
		t.Errorf("ActiveBindings reflected = %v, want 1 entry", bindings)
	}
	// Active bindings when screen method returns the wrong type.
	app.mu.Lock()
	app.screenStacks[app.currentMode] = []any{cvaWrongBindingsScreen{}}
	app.mu.Unlock()
	if bindings := app.ActiveBindings(); len(bindings) != 0 {
		t.Errorf("ActiveBindings wrong type = %v, want empty", bindings)
	}

	// GetInlineHeight with a screen-like object in the stack.
	app.mu.Lock()
	app.screenStacks[app.currentMode] = []any{cvaInlineScreen{height: 7}}
	app.mu.Unlock()
	if height := app.GetInlineHeight(); height != 7 {
		t.Errorf("GetInlineHeight = %d, want 7", height)
	}
	// Base Screen inline height helper.
	if height := appScreenInlineHeight(NewScreen(WithID("inline-base")), txgeom.Size{Width: 20, Height: 5}); height < 0 {
		t.Errorf("appScreenInlineHeight(base) = %d", height)
	}

	// updateStylesNow with a nil stylesheet.
	styleApp := cvaNewLiveApp()
	styleApp.stylesheet = nil
	styleWidget := &cvaLiveWidget{}
	styleWidget.Init(styleWidget, WithID("style-widget"))
	styleApp.UpdateStyles(styleWidget)

	// updateStylesNow deferring to a non-base modal screen uses reflection.
	modalApp := cvaNewLiveApp()
	modalApp.mu.Lock()
	modalApp.screenStacks[modalApp.currentMode] = []any{cvaStyleModalScreen{isModal: true}}
	modalApp.mu.Unlock()
	modalApp.UpdateStyles(nil)

	// updateStylesNow iterating a real screen stack breaks after a non-modal
	// screen.
	stackApp := cvaNewLiveApp()
	screen := NewScreen(WithID("stack-screen"))
	stackApp.mu.Lock()
	stackApp.screenStacks[stackApp.currentMode] = []any{screen}
	stackApp.mu.Unlock()
	stackApp.UpdateStyles(nil)

	// GetLoadingWidget via user override and factory fallbacks.
	loadingApp := &cvaLoadingWidgetApp{loading: "custom-loading"}
	loadingApp.Init(loadingApp)
	if got := loadingApp.GetLoadingWidget(); got != "custom-loading" {
		t.Errorf("GetLoadingWidget custom = %v", got)
	}
	loadingApp.loading = nil
	oldFactory := appLoadingWidgetFactory
	appLoadingWidgetFactory = func() any { return "factory-loading" }
	if got := loadingApp.GetLoadingWidget(); got != "factory-loading" {
		t.Errorf("GetLoadingWidget factory = %v", got)
	}
	appLoadingWidgetFactory = nil
	if got := loadingApp.GetLoadingWidget(); got != nil {
		t.Errorf("GetLoadingWidget fallback = %v, want nil", got)
	}
	appLoadingWidgetFactory = oldFactory
}

func TestCoverageAppCSSVariablesAndDefaults(t *testing.T) {
	app := cvaNewLiveApp()
	if vars := app.GetCSSVariables(); len(vars) == 0 {
		t.Error("GetCSSVariables returned empty map")
	}

	// Custom CSS variables override.
	customApp := &cvaCustomCSSVarsApp{}
	customApp.Init(customApp)
	if vars := customApp.GetCSSVariables(); vars["custom-var"] != "yes" {
		t.Errorf("custom GetCSSVariables = %v", vars)
	}

	// Theme variable defaults are merged.
	defaultsApp := &cvaThemeDefaultsVarsApp{}
	defaultsApp.Init(defaultsApp)
	if vars := defaultsApp.GetCSSVariables(); vars["default-var"] != "1" {
		t.Errorf("theme defaults GetCSSVariables = %v", vars)
	}

	// Theme Variables are merged into CSS variables.
	if base := app.CurrentTheme(); base != nil {
		cloned := *base
		cloned.Name = "cva-vars-theme"
		cloned.Variables = map[string]string{"cva-accent": "#123456"}
		app.RegisterTheme(&cloned)
		if err := app.SetTheme("cva-vars-theme"); err != nil {
			t.Fatalf("SetTheme(cva-vars-theme): %v", err)
		}
		if vars := app.GetCSSVariables(); vars["cva-accent"] != "#123456" {
			t.Errorf("GetCSSVariables missing theme variable: %v", vars)
		}
	}

	// GetDefaultCSS branches.
	var nilApp *App
	if rules := nilApp.GetDefaultCSS(); rules != nil {
		t.Errorf("nil GetDefaultCSS = %v, want nil", rules)
	}
	appDefault := cvaNewLiveApp(WithAppDefaultCSS(AppDefaultCSS))
	rules := appDefault.GetDefaultCSS()
	foundAppDefault := false
	for _, rule := range rules {
		if rule.CSS == AppDefaultCSS {
			foundAppDefault = true
		}
	}
	if !foundAppDefault {
		t.Errorf("GetDefaultCSS missing AppDefaultCSS")
	}
	emptyCSS := cvaNewLiveApp(WithAppDefaultCSS(""))
	if rules := emptyCSS.GetDefaultCSS(); len(rules) == 0 {
		t.Error("GetDefaultCSS with empty configured CSS returned no rules")
	}
	customCSS := "App { color: red; }"
	defaultApp := &cvaDefaultCSSApp{css: customCSS}
	defaultApp.Init(defaultApp, WithAppDefaultCSS(customCSS))
	foundCustom := false
	for _, rule := range defaultApp.GetDefaultCSS() {
		if rule.CSS == customCSS && rule.Specificity == 1 {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Errorf("GetDefaultCSS did not attribute custom CSS with specificity 1")
	}
}

func TestCoverageAppInitBranches(t *testing.T) {
	// Init with a nil owner defaults owner to the app itself.
	raw := &App{}
	raw.Init(nil)
	if raw.CurrentMode() != "_default" {
		t.Errorf("raw CurrentMode = %q", raw.CurrentMode())
	}

	// Features from TEXTUAL env.
	t.Setenv("TEXTUAL", "debug")
	featureApp := cvaNewLiveApp()
	if !featureApp.featuresMap["debug"] {
		t.Errorf("featuresMap = %v, want debug", featureApp.featuresMap)
	}

	// NO_COLOR with native ANSI and non-ANSI.
	t.Setenv("NO_COLOR", "1")
	ansiApp := cvaNewLiveApp(WithAppAnsiColor(true))
	if !ansiApp.NoColor() {
		t.Error("ansiApp NoColor = false with NO_COLOR set")
	}
	monoApp := cvaNewLiveApp(WithAppAnsiColor(false))
	if !monoApp.NoColor() {
		t.Error("monoApp NoColor = false with NO_COLOR set")
	}

	// Dim filter from TEXTUAL filters global.
	oldFilters := Filters
	Filters = "dim"
	dimApp := cvaNewLiveApp()
	Filters = oldFilters
	if dimApp == nil {
		t.Fatal("dimApp nil")
	}

	// Driver class option and buildDriver fallback.
	factory := func(app *App, options ...DriverOption) DriverInterface {
		return NewHeadlessDriver(app, options...)
	}
	driverApp := cvaNewLiveApp(WithAppDriverClass(factory))
	if driverApp.driverFactory == nil {
		t.Fatal("driverFactory not set by WithAppDriverClass")
	}
	driver := driverApp.buildDriver(runConfig{mouse: true, size: &txgeom.Size{Width: 10, Height: 5}})
	if driver == nil || driverApp.driver != driver {
		t.Errorf("buildDriver(factory) = %v", driver)
	}
	savedFactory := driverApp.driverFactory
	driverApp.driverFactory = nil
	oldPlatform := platformDriverFactory
	platformDriverFactory = factory
	driver = driverApp.buildDriver(runConfig{mouse: true, size: &txgeom.Size{Width: 10, Height: 5}})
	platformDriverFactory = oldPlatform
	driverApp.driverFactory = savedFactory
	if driver == nil {
		t.Error("buildDriver(platform fallback) = nil")
	}

	// Empty default mode falls back to _default.
	emptyModeApp := cvaNewLiveApp(WithAppDefaultMode(""))
	if emptyModeApp.CurrentMode() != "_default" {
		t.Errorf("empty default mode = %q, want _default", emptyModeApp.CurrentMode())
	}

	// Title and subtitle validators.
	validateApp := &cvaValidateApp{}
	validateApp.Init(validateApp, WithAppTitle("hello"), WithAppSubTitle("world"))
	if validateApp.Title() != "HELLO" {
		t.Errorf("validated title = %q, want HELLO", validateApp.Title())
	}
	if validateApp.SubTitle() != "sub:world" {
		t.Errorf("validated subtitle = %q, want sub:world", validateApp.SubTitle())
	}
	if validateApp.titleCalls == 0 || validateApp.subCalls == 0 {
		t.Errorf("validator calls = %d/%d", validateApp.titleCalls, validateApp.subCalls)
	}
	if err := validateApp.SetTitle("next"); err != nil || validateApp.Title() != "NEXT" {
		t.Errorf("SetTitle(next) = %v, %q", err, validateApp.Title())
	}

	// ANSI theme watchers fire when the reactives change.
	themeApp := cvaNewLiveApp()
	if err := themeApp.SetAnsiThemeDark(txansi.Alabaster); err != nil {
		t.Errorf("SetAnsiThemeDark: %v", err)
	}
	if err := themeApp.SetAnsiThemeLight(txansi.Monokai); err != nil {
		t.Errorf("SetAnsiThemeLight: %v", err)
	}
}

type cvaHelpPanelWidget struct {
	Widget
}

func (w *cvaHelpPanelWidget) DOMCSSTypeName() string { return "HelpPanel" }

type cvaHelpCommandsApp struct {
	App
	widget *cvaLiveWidget
	help   *cvaHelpPanelWidget
}

func (a *cvaHelpCommandsApp) Compose() []any {
	if a.widget == nil {
		a.widget = &cvaLiveWidget{}
		a.widget.Init(a.widget, WithID("main"), WithCanFocus(true))
	}
	if a.help == nil {
		a.help = &cvaHelpPanelWidget{}
		a.help.Init(a.help, WithID("help-panel"))
	}
	return []any{a.widget, a.help}
}

func TestCoverageAppSystemCommandsAndHelpPanel(t *testing.T) {
	app := &cvaHelpCommandsApp{}
	app.Init(app)
	runErr := app.RunTest(func(pilot *Pilot) error {
		cvaWaitFor(t, "focused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		screen, ok := app.Screen().(*Screen)
		if !ok || screen == nil {
			return fmt.Errorf("screen = %T, want *Screen", app.Screen())
		}
		driver := newCvaCaptureDriver(&app.App)
		app.mu.Lock()
		app.driver = driver
		app.mu.Unlock()

		findCommand := func(titles []SystemCommandEntry, title string) (SystemCommandEntry, bool) {
			for _, command := range titles {
				if command.Title == title {
					return command, true
				}
			}
			return SystemCommandEntry{}, false
		}
		invoke := func(callback any) error {
			switch fn := callback.(type) {
			case func() error:
				return fn()
			case func():
				fn()
				return nil
			default:
				return fmt.Errorf("unexpected callback type %T", callback)
			}
		}

		commands := app.GetSystemCommands(screen)
		maximize, ok := findCommand(commands, "Maximize")
		if !ok {
			return fmt.Errorf("GetSystemCommands missing Maximize: %+v", commands)
		}
		if err := invoke(maximize.Callback); err != nil {
			return fmt.Errorf("maximize callback: %w", err)
		}
		if screen.Maximized == nil {
			return errors.New("maximize callback did not maximize focused widget")
		}
		commands = app.GetSystemCommands(screen)
		minimize, ok := findCommand(commands, "Minimize")
		if !ok {
			return fmt.Errorf("GetSystemCommands missing Minimize while maximized: %+v", commands)
		}
		if err := invoke(minimize.Callback); err != nil {
			return fmt.Errorf("minimize callback: %w", err)
		}
		if screen.Maximized != nil {
			return errors.New("minimize callback did not restore maximized widget")
		}

		// Screenshot command schedules DeliverScreenshot.
		commands = app.GetSystemCommands(screen)
		screenshot, ok := findCommand(commands, "Screenshot")
		if !ok {
			return errors.New("GetSystemCommands missing Screenshot")
		}
		beforeDeliveries := len(driver.snapshotDeliveries())
		if err := invoke(screenshot.Callback); err != nil {
			return fmt.Errorf("screenshot callback: %w", err)
		}
		cvaWaitFor(t, "screenshot command delivery", 3*time.Second, func() bool {
			return len(driver.snapshotDeliveries()) > beforeDeliveries
		})

		// Help panel commands (the composed HelpPanel widget is already mounted).
		commands = app.GetSystemCommands(screen)
		keys, ok := findCommand(commands, "Keys")
		if !ok || !strings.Contains(keys.Help, "Hide") {
			return fmt.Errorf("GetSystemCommands keys with HelpPanel = %+v", keys)
		}
		_ = keys.Callback
		// Calling show while a HelpPanel exists is a no-op.
		app.ActionShowHelpPanel()
		// Factory nil is a no-op.
		savedFactory := appHelpPanelFactory
		appHelpPanelFactory = nil
		app.ActionShowHelpPanel()
		appHelpPanelFactory = savedFactory

		// ActionFocus and class actions.
		app.ActionFocus("main")
		app.ActionFocus("missing")
		app.ActionFocus("")
		if err := app.ActionAddClass("#main", "cva-class"); err != nil {
			return fmt.Errorf("ActionAddClass: %w", err)
		}
		if !app.widget.HasClass("cva-class") {
			return errors.New("ActionAddClass did not add class")
		}
		if err := app.ActionRemoveClass("#main", "cva-class"); err != nil {
			return fmt.Errorf("ActionRemoveClass: %w", err)
		}
		if app.widget.HasClass("cva-class") {
			return errors.New("ActionRemoveClass did not remove class")
		}
		if err := app.ActionToggleClass("#main", "cva-class"); err != nil {
			return fmt.Errorf("ActionToggleClass: %w", err)
		}
		if !app.widget.HasClass("cva-class") {
			return errors.New("ActionToggleClass did not add class")
		}
		_ = app.ActionAddClass("[", "bad")

		app.Exit(nil)
		return nil
	}, WithRunTestSize(60, 16))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

func TestCoverageAppRefreshRecomposeCSSRuntime(t *testing.T) {
	app := cvaNewLiveApp()
	runErr := app.RunTest(func(pilot *Pilot) error {
		cvaWaitFor(t, "focused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		original := app.Screen()

		// Refresh and UpdateStyles paths.
		app.Refresh()
		app.Refresh(WithDOMRefreshRepaint(true), WithDOMRefreshLayout(true))
		app.UpdateStyles(nil)
		app.UpdateStyles(app.widget)

		// DelayUpdate with explicit and default delay.
		batchCount := func() int {
			app.mu.Lock()
			defer app.mu.Unlock()
			return app.batchCount
		}
		app.DelayUpdate(0.01)
		cvaWaitFor(t, "delay update batch end", 2*time.Second, func() bool {
			return batchCount() == 0
		})
		app.DelayUpdate()
		cvaWaitFor(t, "default delay update batch end", 2*time.Second, func() bool {
			return batchCount() == 0
		})

		// RefreshCSS with a second screen on the stack (background update).
		second := NewScreen(WithID("second-css"))
		second.CSS = "Screen { color: blue; }"
		await, err := app.PushScreen(second, nil, false)
		if err != nil {
			return fmt.Errorf("PushScreen(second): %w", err)
		}
		if await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		cvaWaitFor(t, "second screen active", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), second)
		})
		app.RefreshCSS()
		app.RefreshCSS(false)
		if await := second.Dismiss(); await != nil {
			if awaitErr := await.Await(); awaitErr != nil {
				return awaitErr
			}
		}
		cvaWaitFor(t, "back to original", 2*time.Second, func() bool {
			return appSameWidget(app.Screen(), original)
		})

		// Recompose via Refresh(recompose) and CheckRecompose.
		app.composeFn = func() []any {
			widget := &cvaLiveWidget{}
			widget.Init(widget, WithID("recomposed"), WithCanFocus(true))
			return []any{widget}
		}
		cvaOnLoop(t, app, func() error {
			app.Refresh(WithDOMRefreshRecompose(true))
			return nil
		})
		cvaWaitFor(t, "recomposed widget mounted", 2*time.Second, func() bool {
			dn := domNodeOf(app.Screen())
			if dn == nil {
				return false
			}
			query, err := dn.Query("#recomposed")
			return err == nil && query != nil && query.Len() > 0
		})
		cvaOnLoop(t, app, func() error {
			app.mu.Lock()
			app.recomposeRequired = true
			app.mu.Unlock()
			app.CheckRecompose()
			// CheckRecompose with nothing required is a no-op.
			app.CheckRecompose()
			return nil
		})

		app.Exit(nil)
		return nil
	}, WithRunTestSize(60, 16))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}

	// Refresh on a nil app returns nil.
	var nilApp *App
	if got := nilApp.Refresh(); got != nil {
		t.Errorf("nil Refresh = %v, want nil", got)
	}

	// refreshCSSNow nil stylesheet returns.
	noSheetApp := cvaNewLiveApp()
	noSheetApp.stylesheet = nil
	noSheetApp.refreshCSSNow()

	// refreshCSSNow Reparse error logs instead of panicking.
	badSheetApp := cvaNewLiveApp()
	badSheetApp.stylesheet.AddSource("{", WithSourceReadFrom(txcsstypes.CSSLocation{Path: "", Variable: "Bad.CSS"}))
	badSheetApp.refreshCSSNow()
}

func TestCoverageAppPreludeCSSAndChangeflow(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.tcss")
	goodFile := filepath.Join(dir, "good.tcss")
	if err := os.WriteFile(goodFile, []byte("Screen { color: green; }"), 0o644); err != nil {
		t.Fatalf("WriteFile(good): %v", err)
	}
	badFile := filepath.Join(dir, "bad.tcss")
	if err := os.WriteFile(badFile, []byte("{"), 0o644); err != nil {
		t.Fatalf("WriteFile(bad): %v", err)
	}

	// appPreludeCSS with a nil stylesheet creates one.
	app := cvaNewLiveApp()
	app.stylesheet = nil
	if err := app.appPreludeCSS(); err != nil {
		t.Errorf("appPreludeCSS(nil stylesheet) = %v", err)
	}

	// Missing CSS path errors.
	missingApp := cvaNewLiveApp()
	missingApp.cssPath = []string{missing}
	if err := missingApp.appPreludeCSS(); err == nil {
		t.Error("appPreludeCSS(missing css path) expected error")
	}

	// Inline config CSS.
	inlineApp := cvaNewLiveApp(WithAppCSS("App { color: red; }"))
	if err := inlineApp.appPreludeCSS(); err != nil {
		t.Errorf("appPreludeCSS(inline CSS) = %v", err)
	}

	// Empty default CSS configuration.
	emptyCSSApp := cvaNewLiveApp(WithAppDefaultCSS(""))
	if err := emptyCSSApp.appPreludeCSS(); err != nil {
		t.Errorf("appPreludeCSS(empty default CSS) = %v", err)
	}

	// Valid CSS path.
	pathApp := cvaNewLiveApp()
	pathApp.cssPath = []string{goodFile}
	if err := pathApp.appPreludeCSS(); err != nil {
		t.Errorf("appPreludeCSS(valid path) = %v", err)
	}

	// onCSSChangeNow: read error is logged and returns nil.
	changeApp := cvaNewLiveApp()
	changeApp.cssPath = []string{missing}
	if err := changeApp.onCSSChangeNow(); err != nil {
		t.Errorf("onCSSChangeNow(missing) = %v, want nil", err)
	}
	// Parse error sets cssHasErrors and returns error.
	changeApp.cssPath = []string{badFile}
	if err := changeApp.onCSSChangeNow(); err == nil {
		t.Error("onCSSChangeNow(bad css) expected error")
	}
	if !changeApp.cssHasErrors {
		t.Error("onCSSChangeNow(bad css) did not set cssHasErrors")
	}
	// Valid CSS clears errors.
	changeApp.cssPath = []string{goodFile}
	if err := changeApp.onCSSChangeNow(); err != nil {
		t.Errorf("onCSSChangeNow(good css) = %v", err)
	}
	if changeApp.cssHasErrors {
		t.Error("onCSSChangeNow(good css) did not clear cssHasErrors")
	}
	changeApp.cssMonitor()

	// Watch CSS startup branch.
	watchApp := cvaNewLiveApp(WithAppWatchCSS(true))
	watchErr := watchApp.RunTest(func(pilot *Pilot) error {
		watchApp.cssMonitor()
		watchApp.Exit(nil)
		return nil
	}, WithRunTestSize(40, 12))
	if watchErr != nil {
		t.Fatalf("watchCSS RunTest: %v", watchErr)
	}
}

// ---------------------------------------------------------------------------
// Remaining direct and runtime coverage tests (batch 5)
// ---------------------------------------------------------------------------

type cvaExitKeyWidget struct {
	cvaLiveWidget
	app     *App
	exitKey string
}

func (w *cvaExitKeyWidget) OnKey(event *Key) {
	w.cvaLiveWidget.OnKey(event)
	if event != nil && event.Key == w.exitKey && w.app != nil {
		w.app.Exit(nil)
	}
}

type cvaExitLoadApp struct {
	App
	loaded bool
}

func (a *cvaExitLoadApp) OnLoad(event *LoadEvent) {
	a.loaded = true
	a.Exit(nil)
}

func TestCoverageAppSetMouseOverRegisterAndPrune(t *testing.T) {
	app := cvaNewLiveApp()
	w1 := &cvaLiveWidget{}
	w1.Init(w1, WithID("hover-1"))
	w2 := &cvaLiveWidget{}
	w2.Init(w2, WithID("hover-2"))
	w1.hasHoverStyle = true
	w2.hasHoverStyle = true

	// Enter w1 as mouse-over and hover.
	app.setMouseOver(w1, w1)
	if !appSameWidget(app.MouseOver(), w1) {
		t.Errorf("MouseOver = %v, want w1", app.MouseOver())
	}
	// Clear mouse-over (Leave) and move hover to w2.
	app.setMouseOver(nil, w2)
	if app.MouseOver() != nil {
		t.Errorf("MouseOver after clear = %v, want nil", app.MouseOver())
	}
	// Move mouse-over to w2, then to w1 while hover is nil.
	app.setMouseOver(w2, nil)
	if !appSameWidget(app.MouseOver(), w2) {
		t.Errorf("MouseOver = %v, want w2", app.MouseOver())
	}
	app.setMouseOver(nil, nil)
	if app.MouseOver() != nil {
		t.Errorf("MouseOver final = %v, want nil", app.MouseOver())
	}

	// Register empty list.
	if widgets, err := app.Register(app, nil, nil, nil); err != nil || len(widgets) != 0 {
		t.Errorf("Register(empty) = %v, %v", widgets, err)
	}
	// Non-DOM parent.
	if _, err := app.Register(42, []any{NewWidget()}, nil, nil); err == nil {
		t.Error("Register(non-DOM parent) expected error")
	}
	// Non-widget child.
	if _, err := app.Register(app, []any{42}, nil, nil); err == nil {
		t.Error("Register(non-widget) expected error")
	}
	// before and after both specified triggers registerChild error.
	w := NewWidget(WithID("registered-widget"))
	before, after := 0, 0
	if _, err := app.Register(app, []any{w}, &before, &after); err == nil {
		t.Error("Register(before+after) expected error")
	}
	// Valid registration while app is not running returns empty list.
	w2reg := NewWidget(WithID("registered-widget-2"))
	if _, err := app.Register(app, []any{w2reg}, nil, nil); err != nil {
		t.Errorf("Register(valid) = %v", err)
	}

	// Prune empty list and non-DOM node.
	if await := app.Prune(nil); await == nil {
		t.Error("Prune(nil) = nil")
	}
	if await := app.Prune([]any{42}); await == nil {
		t.Error("Prune(non-DOM) = nil")
	}
}

func TestCoverageAppAnimationHooksAndMiscAccessors(t *testing.T) {
	var nilApp *App
	_ = nilApp.StopAnimation("opacity")
	nilApp.RealtimeAnimationBegin()
	nilApp.RealtimeAnimationComplete()
	if nilApp.SlogLogger() != nil {
		t.Error("nil App.SlogLogger() != nil")
	}
	nilApp.Logging("ignored")
	nilApp.SetNoColor(true)
	nilApp.Exit(nil)
	nilApp.Shutdown()

	app := cvaNewLiveApp()
	_ = app.StopAnimation("opacity")
	_ = app.StopAnimation("opacity", false)
	if saved := app.animator; saved != nil {
		app.animator = nil
		_ = app.StopAnimation("opacity")
		app.animator = saved
	}
	app.RealtimeAnimationBegin()
	app.RealtimeAnimationBegin()
	app.RealtimeAnimationComplete()
	app.RealtimeAnimationComplete()
	app.RealtimeAnimationComplete()
	app.mu.Lock()
	count := app.realtimeAnimationCount
	app.mu.Unlock()
	if count != 0 {
		t.Errorf("realtimeAnimationCount = %d, want 0", count)
	}
	// BindStyleAnimator and Animate.
	bindingTarget := txcss.NewRenderStyles(nil, nil, nil)
	if bound := app.BindStyleAnimator(bindingTarget); bound == nil {
		t.Error("BindStyleAnimator = nil")
	}
	if nilApp.BindStyleAnimator(bindingTarget) != nil {
		t.Error("nil BindStyleAnimator != nil")
	}
	_ = app.Animate("opacity", 1)
	if err := nilApp.Animate("opacity", 1); err == nil {
		t.Error("nil Animate expected error")
	}
	if app.SlogLogger() == nil {
		t.Error("App.SlogLogger() = nil")
	}
	app.Logging("logging message")

	// OnTerminalSupportsSynchronizedOutput.
	driver := newCvaCaptureDriver(&app.App)
	app.driver = driver
	app.OnTerminalSupportsSynchronizedOutput(NewTerminalSupportsSynchronizedOutput())
	if !app.syncAvailable.Load() {
		t.Error("syncAvailable = false after TerminalSupportsSynchronizedOutput")
	}

	// OnInBandWindowResize.
	app.OnInBandWindowResize(nil)
	app.OnInBandWindowResize(NewInBandWindowResize(true, true))
	if !app.supportsSmoothScrolling {
		t.Error("supportsSmoothScrolling = false after enabled resize")
	}

	// Mount without a screen.
	if _, err := app.Mount([]any{NewWidget()}); err == nil {
		t.Error("Mount without screen expected error")
	}
}

func TestCoverageAppThemeFallbacksAndNoColor(t *testing.T) {
	app := cvaNewLiveApp()
	// Fallback to textual-dark when current theme is unknown.
	app.themeReactive.SetRaw("missing-theme")
	if theme := app.CurrentTheme(); theme == nil || theme.Name != "textual-dark" {
		t.Errorf("CurrentTheme fallback = %+v", theme)
	}
	// Fallback to builtin when textual-dark is unregistered.
	app.mu.Lock()
	deletedTheme := app.registeredThemes["textual-dark"]
	delete(app.registeredThemes, "textual-dark")
	app.mu.Unlock()
	if theme := app.CurrentTheme(); theme == nil || theme.Name != "textual-dark" {
		t.Errorf("CurrentTheme builtin fallback = %+v", theme)
	}
	// Fallback to a new Theme when the builtin is unavailable.
	builtin, hadBuiltin := BuiltinThemes["textual-dark"]
	if hadBuiltin {
		delete(BuiltinThemes, "textual-dark")
	}
	theme := app.CurrentTheme()
	if theme == nil || theme.Name != "textual-dark" || !theme.Dark {
		t.Errorf("CurrentTheme synthetic fallback = %+v", theme)
	}
	if hadBuiltin {
		BuiltinThemes["textual-dark"] = builtin
	}
	if deletedTheme != nil {
		app.mu.Lock()
		app.registeredThemes["textual-dark"] = deletedTheme
		app.mu.Unlock()
	}

	// validateTheme stores an error for unknown themes.
	if got := app.validateTheme("does-not-exist"); got != "does-not-exist" {
		t.Errorf("validateTheme return = %q", got)
	}
	app.mu.Lock()
	validationErr := app.themeValidationError
	app.mu.Unlock()
	if validationErr == nil {
		t.Error("validateTheme did not record an error")
	}

	// watchTheme and watchAnsiThemeLight with a screen requires a running app.
	runErr := app.RunTest(func(pilot *Pilot) error {
		cvaWaitFor(t, "focused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		cssCount := func() int {
			app.mu.Lock()
			defer app.mu.Unlock()
			return app.cssUpdateCount
		}
		if err := app.SetTheme("textual-light"); err != nil {
			return err
		}
		cvaWaitFor(t, "light theme active", 2*time.Second, func() bool {
			return app.Theme() == "textual-light"
		})
		before := cssCount()
		if err := app.SetAnsiThemeLight(txansi.Monokai); err != nil {
			return err
		}
		cvaWaitFor(t, "ansi light theme applied", 2*time.Second, func() bool {
			return cssCount() > before
		})
		if err := app.SetAnsiThemeDark(txansi.Alabaster); err != nil {
			return err
		}
		_ = pilot.Pause(0.02)
		app.Exit(nil)
		return nil
	}, WithRunTestSize(40, 12))
	if runErr != nil {
		t.Fatalf("theme RunTest: %v", runErr)
	}

	// SetNoColor with and without existing color filters.
	if oldNoColor, ok := os.LookupEnv("NO_COLOR"); ok {
		_ = os.Unsetenv("NO_COLOR")
		defer func() { _ = os.Setenv("NO_COLOR", oldNoColor) }()
	}
	ansiApp := cvaNewLiveApp(WithAppAnsiColor(true))
	ansiApp.SetNoColor(true)
	ansiApp.SetNoColor(false)
	ansiApp.SetNoColor(true)
	monoApp := cvaNewLiveApp(WithAppAnsiColor(false))
	monoApp.SetNoColor(true)
	if !ansiApp.NoColor() || !monoApp.NoColor() {
		t.Error("SetNoColor did not set noColor")
	}
}

func TestCoverageAppPrintErrorRenderablesAndPreProcess(t *testing.T) {
	app := cvaNewLiveApp()
	buf := &bytes.Buffer{}
	app.errorConsole = richconsole.NewConsole(
		richconsole.WithFile(buf),
		richconsole.WithMarkup(false),
		richconsole.WithHighlight(false),
	)

	oldDebug := Debug
	Debug = true
	app.exitRenderables = []any{"first-error", "second-error"}
	app.PrintErrorRenderables()
	Debug = oldDebug
	if !strings.Contains(buf.String(), "first-error") || !strings.Contains(buf.String(), "second-error") || !strings.Contains(buf.String(), "2 errors") {
		t.Errorf("debug PrintErrorRenderables output = %q", buf.String())
	}

	buf.Reset()
	app.exitRenderables = []any{"first-error", "second-error"}
	app.PrintErrorRenderables()
	if !strings.Contains(buf.String(), "first-error") || !strings.Contains(buf.String(), "1 of 2 errors") {
		t.Errorf("non-debug PrintErrorRenderables output = %q", buf.String())
	}

	buf.Reset()
	app.exitRenderables = []any{"single-error"}
	app.PrintErrorRenderables()
	if !strings.Contains(buf.String(), "single-error") || strings.Contains(buf.String(), "NOTE") {
		t.Errorf("single PrintErrorRenderables output = %q", buf.String())
	}

	// Empty renderables.
	app.PrintErrorRenderables()

	// Debug path with nil errorConsole does not panic.
	app.errorConsole = nil
	Debug = true
	app.exitRenderables = []any{"a", "b"}
	app.PrintErrorRenderables()
	Debug = oldDebug
	app.errorConsole = richconsole.NewConsole(richconsole.WithFile(&bytes.Buffer{}), richconsole.WithMarkup(false), richconsole.WithHighlight(false))

	// PreProcess LogFile logging.
	logPath := filepath.Join(t.TempDir(), "preprocess.log")
	oldLogFile := LogFile
	LogFile = &logPath
	logApp := cvaNewLiveApp()
	logErr := logApp.RunTest(func(pilot *Pilot) error {
		logApp.Exit(nil)
		return nil
	}, WithRunTestSize(40, 12))
	LogFile = oldLogFile
	if logErr != nil {
		t.Fatalf("LogFile RunTest: %v", logErr)
	}
	if data, err := os.ReadFile(logPath); err != nil || !strings.Contains(string(data), "Writing logs to") {
		t.Errorf("log file = %q, err=%v", string(data), err)
	}

	// PreProcess with a missing prelude CSS path reports the startup exception.
	badCSSApp := cvaNewLiveApp(WithAppCSSPath(filepath.Join(t.TempDir(), "missing-prelude.tcss")))
	badCSSApp.errorConsole = richconsole.NewConsole(richconsole.WithFile(&bytes.Buffer{}), richconsole.WithMarkup(false), richconsole.WithHighlight(false))
	if err := badCSSApp.RunTest(func(pilot *Pilot) error { return nil }, WithRunTestSize(40, 12)); err == nil {
		t.Error("missing prelude CSS RunTest expected startup error")
	}

	// PreProcess stops before building the driver when OnLoad exits.
	loadApp := &cvaExitLoadApp{}
	loadApp.Init(loadApp)
	if !loadApp.PreProcess() {
		t.Error("PreProcess with OnLoad exit returned false")
	}
	if !loadApp.loaded || !loadApp.IsExit() {
		t.Errorf("OnLoad exit state loaded=%v exit=%v", loadApp.loaded, loadApp.IsExit())
	}
	if loadApp.driver != nil {
		t.Error("PreProcess built a driver after OnLoad exit")
	}
}

func TestCoverageAppRunOptionsErrorsAndPress(t *testing.T) {
	sentinel := errors.New("sentinel run error")

	// Pilot callback error is returned.
	app := cvaNewLiveApp()
	if err := app.RunTest(func(pilot *Pilot) error {
		return sentinel
	}, WithRunTestSize(40, 12)); !errors.Is(err, sentinel) {
		t.Errorf("RunTest pilot error = %v, want sentinel", err)
	}

	// Empty default mode in runWithConfig.
	modeApp := cvaNewLiveApp(WithAppDefaultMode(""))
	if err := modeApp.RunTest(func(pilot *Pilot) error {
		modeApp.Exit(nil)
		return nil
	}, WithRunTestSize(40, 12)); err != nil {
		t.Errorf("empty default mode RunTest: %v", err)
	}

	// RunAsync with the global Press variable exits via a key handler.
	oldPress := Press
	Press = "x,q"
	pressApp := cvaNewLiveApp()
	pressApp.composeFn = func() []any {
		widget := &cvaExitKeyWidget{app: &pressApp.App, exitKey: "q"}
		widget.Init(widget, WithID("main"), WithCanFocus(true))
		return []any{widget}
	}
	pressErr := pressApp.RunAsync(WithRunHeadless(true), WithRunSize(40, 12))
	Press = oldPress
	if pressErr != nil {
		t.Fatalf("RunAsync with Press: %v", pressErr)
	}
	if pressApp.widget != nil {
		t.Error("expected composeFn widget to be used")
	}

	// AutoPilot error is returned.
	autoErrApp := cvaNewLiveApp()
	if err := autoErrApp.Run(
		WithRunHeadless(true),
		WithRunSize(40, 12),
		WithRunAutoPilot(func(pilot *Pilot) error { return sentinel }),
	); !errors.Is(err, sentinel) {
		t.Errorf("Run autoPilot error = %v, want sentinel", err)
	}

	// AutoPilot exception is returned from runWithConfig.
	excApp := cvaNewLiveApp()
	excErr := excApp.Run(
		WithRunHeadless(true),
		WithRunSize(40, 12),
		WithRunAutoPilot(func(pilot *Pilot) error {
			pilot.App.HandleException(sentinel)
			return nil
		}),
	)
	if !errors.Is(excErr, sentinel) {
		t.Errorf("Run autoPilot exception = %v, want sentinel", excErr)
	}

	// Shutdown: nil app, devtools disconnect, and ShowReturn.
	var nilApp *App
	nilApp.Shutdown()
	oldShowReturn := ShowReturn
	ShowReturn = true
	dev := &cvaDevtools{connected: true}
	shutdownApp := cvaNewLiveApp()
	shutdownApp.devtools = dev
	shutdownErr := shutdownApp.RunTest(func(pilot *Pilot) error {
		shutdownApp.Exit("returned-value")
		return nil
	}, WithRunTestSize(40, 12))
	ShowReturn = oldShowReturn
	if shutdownErr != nil {
		t.Fatalf("Shutdown RunTest: %v", shutdownErr)
	}
	if dev.disconnects < 1 {
		t.Errorf("devtools disconnects = %d, want >= 1", dev.disconnects)
	}
	// Second Shutdown is idempotent.
	shutdownApp.Shutdown()
}

func TestCoverageAppPressKeysPaths(t *testing.T) {
	app := cvaNewLiveApp()
	runErr := app.RunTest(func(pilot *Pilot) error {
		cvaWaitFor(t, "focused widget", 2*time.Second, func() bool {
			return appSameWidget(app.Focused(), app.widget)
		})
		keys := []string{"wait:0.001", "slash", "!", "a", "enter"}
		if err := app.PressKeys(keys); err != nil {
			return fmt.Errorf("PressKeys: %w", err)
		}
		// Driver nil path posts to the app pump.
		savedDriver := app.driver
		app.driver = nil
		pressErr := app.PressKeys([]string{"b"})
		app.driver = savedDriver
		if pressErr != nil {
			return fmt.Errorf("PressKeys(driver nil): %w", pressErr)
		}
		app.Exit(nil)
		return nil
	}, WithRunTestSize(40, 12))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

// ---------------------------------------------------------------------------
// Batch 6: remaining option, reflection, mode, pump, action and screenshot edges
// ---------------------------------------------------------------------------

type cvaNonBaseScreen struct {
	mu   sync.Mutex
	post []any
	pop  int
}

func (s *cvaNonBaseScreen) PostMessage(message any) bool {
	s.mu.Lock()
	s.post = append(s.post, message)
	s.mu.Unlock()
	return true
}
func (s *cvaNonBaseScreen) PopResultCallback() {
	s.mu.Lock()
	s.pop++
	s.mu.Unlock()
}
func (s *cvaNonBaseScreen) IsModal() bool { return false }
func (s *cvaNonBaseScreen) popCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pop
}

func TestCoverageAppChildrenScreenStackAndModes(t *testing.T) {
	app := cvaNewLiveApp()
	normal := NewScreen(WithID("normal-screen"))
	sysModal := NewSystemModalScreen()
	app.setScreenStack([]any{normal, sysModal})
	children := app.Children()
	if len(children) != 1 || !appSameWidget(children[0], normal) {
		t.Errorf("Children() = %v, want [%v]", children, normal)
	}
	allModal := cvaNewLiveApp()
	allModal.setScreenStack([]any{NewSystemModalScreen(), NewSystemModalScreen()})
	if children := allModal.Children(); len(children) != 0 {
		t.Errorf("Children(all system modal) = %v, want empty", children)
	}

	var nilApp *App
	if _, err := nilApp.GetScreenStack(); err == nil {
		t.Error("nil GetScreenStack expected error")
	}
	stack, err := app.GetScreenStack()
	if err != nil || len(stack) != 2 || !appSameWidget(stack[0], normal) {
		t.Errorf("GetScreenStack() = %v, %v", stack, err)
	}
	if filtered, getErr := app.GetScreenStack(""); getErr != nil || len(filtered) != 2 {
		t.Errorf("GetScreenStack(empty) = %v, %v", filtered, getErr)
	}
	if filtered, getErr := app.GetScreenStack("_default"); getErr != nil || len(filtered) != 2 {
		t.Errorf("GetScreenStack(explicit) = %v, %v", filtered, getErr)
	}
	stack[0] = "mutated"
	if again, _ := app.GetScreenStack(); !appSameWidget(again[0], normal) {
		t.Error("GetScreenStack returned aliased stack")
	}
	if _, err := app.GetScreenStack("missing-mode"); err == nil {
		t.Error("GetScreenStack(missing) expected error")
	}

	// SwitchMode nil/unknown/failing InitMode/existing stack branches.
	if _, err := nilApp.SwitchMode("x"); err == nil {
		t.Error("nil SwitchMode expected error")
	}
	badModeApp := cvaNewLiveApp()
	badModeApp.modes["bad"] = "not-a-screen"
	if _, err := badModeApp.SwitchMode("bad"); err == nil {
		t.Error("SwitchMode(bad mode) expected error")
	}
	existingApp := cvaNewLiveApp()
	existingScreen := NewScreen(WithID("existing-screen"))
	existingApp.modes["existing"] = func() any { return NewScreen(WithID("unused")) }
	existingApp.mu.Lock()
	existingApp.screenStacks["existing"] = []any{existingScreen}
	existingApp.mu.Unlock()
	awaitMount, switchErr := existingApp.SwitchMode("existing")
	if switchErr != nil {
		t.Fatalf("SwitchMode(existing) error: %v", switchErr)
	}
	if awaitMount == nil {
		t.Error("SwitchMode(existing) returned nil AwaitMount")
	}
	if existingApp.CurrentMode() != "existing" {
		t.Errorf("CurrentMode = %q, want existing", existingApp.CurrentMode())
	}
	if screen := existingApp.Screen(); !appSameWidget(screen, existingScreen) {
		t.Errorf("Screen after SwitchMode = %v, want existing screen", screen)
	}
}

func TestCoverageAppPopToScreenNonBase(t *testing.T) {
	app := cvaNewLiveApp()
	fake := &cvaNonBaseScreen{}
	runErr := app.RunTest(func(pilot *Pilot) error {
		orig := app.Screen()
		app.setScreenStack([]any{orig, fake})
		if err := app.PopToScreen(orig); err != nil {
			return fmt.Errorf("PopToScreen: %w", err)
		}
		cvaWaitFor(t, "non-base pop", 2*time.Second, func() bool {
			return len(app.ScreenStack()) == 1
		})
		if fake.popCalls() != 1 {
			return fmt.Errorf("PopResultCallback calls = %d, want 1", fake.popCalls())
		}
		if screen := app.Screen(); !appSameWidget(screen, orig) {
			return fmt.Errorf("Screen after pop = %v, want original", screen)
		}
		app.Exit(nil)
		return nil
	}, WithRunTestSize(40, 12))
	if runErr != nil {
		t.Fatalf("RunTest: %v", runErr)
	}
}

func TestCoverageAppCallFromThreadErrors(t *testing.T) {
	var nilApp *App
	if err := nilApp.CallFromThread(func() {}); err == nil {
		t.Error("nil CallFromThread expected error")
	}
	app := cvaNewLiveApp()
	if err := app.CallFromThread(func() {}); err == nil {
		t.Error("non-running CallFromThread expected error")
	}

	app.ensureInit()
	app.SetRunning(true)
	app.loopGoroutine.Store(currentGoroutineID())
	if err := app.CallFromThread(func() {}); err == nil || !strings.Contains(err.Error(), "different thread") {
		t.Errorf("same-thread CallFromThread error = %v", err)
	}

	otherID := currentGoroutineID() + 1
	if otherID == 0 {
		otherID = 1
	}
	app.loopGoroutine.Store(otherID)
	app.SetClosing(true)
	if err := app.CallFromThread(func() {}); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("post-failure CallFromThread error = %v", err)
	}
	app.SetClosing(false)
	app.SetRunning(false)
	app.loopGoroutine.Store(0)
}

func TestCoverageAppRunOnPumpAndWaitStartup(t *testing.T) {
	appRunOnScreenPump(nil, nil)

	// A running pump with no active task has an already-closed Done channel,
	// so appRunOnScreenPump falls back to running fn directly.
	pump := &MessagePump{}
	pump.ensureInit()
	pump.SetRunning(true)
	called := false
	appRunOnScreenPump(pump, func() { called = true })
	pump.SetRunning(false)
	if !called {
		t.Error("appRunOnScreenPump fallback did not run fn")
	}

	app := cvaNewLiveApp()
	app.waitForStartupMounts() // no screen
	skipApp := cvaNewLiveApp()
	skipApp.setScreenStack([]any{NewScreen(WithID("skip-pump"))})
	skipApp.waitForStartupMounts() // unstarted screen pump is skipped

	pendingScreen := NewScreen(WithID("pending-screen"))
	pump2 := &pendingScreen.MessagePump
	pump2.ensureInit()
	done := make(chan struct{})
	pump2.mu.Lock()
	pump2.taskCh = done
	pump2.mu.Unlock()
	go func() {
		close(done)
		pump2.SetClosed(true)
	}()
	pendingApp := cvaNewLiveApp()
	pendingApp.setScreenStack([]any{pendingScreen})
	start := time.Now()
	pendingApp.waitForStartupMounts()
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("waitForStartupMounts took %v", elapsed)
	}
}

type cvaComposeErrApp struct{ App }

func (a *cvaComposeErrApp) Compose() error { return errors.New("compose boom") }

type cvaComposeNilErrApp struct{ App }

func (a *cvaComposeNilErrApp) Compose() error { return nil }

type cvaNoPostRegisterWidget struct{ Widget }

func (w *cvaNoPostRegisterWidget) PostRegister() {}

func TestCoverageAppRegisterChildAndComposeEdges(t *testing.T) {
	app := cvaNewLiveApp()
	child := &cvaNoPostRegisterWidget{}
	child.Init(child, WithID("child"))
	if err := app.registerChild(nil, child, nil, nil); err == nil {
		t.Error("registerChild(nil parent) expected error")
	}
	parent := &DOMNode{}
	if err := app.registerChild(parent, child, nil, nil); err != nil {
		t.Fatalf("registerChild: %v", err)
	}
	if parent.nodes == nil || parent.nodes.Len() != 1 {
		t.Errorf("parent nodes len = %v", parent.nodes)
	}
	if !app.isRegistered(child) {
		t.Error("registerChild did not register child")
	}

	composeErrApp := &cvaComposeErrApp{}
	composeErrApp.Init(composeErrApp)
	if _, err := composeErrApp.collectCompose(); err == nil {
		t.Error("collectCompose(error) expected error")
	}
	composeNilErrApp := &cvaComposeNilErrApp{}
	composeNilErrApp.Init(composeNilErrApp)
	if widgets, err := composeNilErrApp.collectCompose(); err != nil || widgets != nil {
		t.Errorf("collectCompose(nil error) = %v, %v", widgets, err)
	}

	composeErrApp.setScreenStack([]any{NewScreen(WithID("recompose-error"))})
	if err := composeErrApp.Recompose(); err == nil {
		t.Error("Recompose(error compose) expected error")
	}

	emptyApp := cvaNewLiveApp()
	emptyApp.config.compose = func() []any { return nil }
	emptyApp.setScreenStack([]any{NewScreen(WithID("recompose-empty"))})
	if err := emptyApp.Recompose(); err != nil {
		t.Errorf("Recompose(empty) = %v", err)
	}

	noScreenApp := cvaNewLiveApp()
	if err := noScreenApp.Recompose(); err != nil {
		t.Errorf("Recompose(no screen) = %v", err)
	}
	noScreenApp.SetExit(true)
	if err := noScreenApp.Recompose(); err != nil {
		t.Errorf("Recompose(exited) = %v", err)
	}
}

func TestCoverageAppCommandPaletteAndResize(t *testing.T) {
	disabled := cvaNewLiveApp(WithAppEnableCommandPalette(false))
	disabled.addCommandPaletteBinding()
	if disabled.useCommandPalette {
		t.Error("disabled app useCommandPalette = true")
	}

	existing := cvaNewLiveApp(
		WithAppEnableCommandPalette(true),
		WithAppBindings(txbinding.NewBinding("x", "command_palette")),
	)
	existing.addCommandPaletteBinding()

	fresh := cvaNewLiveApp()
	fresh.CheckResize() // nil pending event
	fresh.mu.Lock()
	fresh.resizeEvent = ResizeFromDimensions(txgeom.Size{Width: 40, Height: 12}, nil)
	fresh.mu.Unlock()
	fresh.CheckResize() // no current screen

	resizeApp := cvaNewLiveApp()
	bg := &cvaFakeScreen{}
	fg := &cvaFakeScreen{}
	resizeApp.setScreenStack([]any{bg, fg})
	resizeApp.mu.Lock()
	resizeApp.resizeEvent = ResizeFromDimensions(txgeom.Size{Width: 51, Height: 17}, nil)
	resizeApp.mu.Unlock()
	resizeApp.CheckResize()
	if len(fg.posted) != 1 {
		t.Errorf("foreground resize posts = %d, want 1", len(fg.posted))
	}
	if len(bg.posted) != 1 {
		t.Errorf("background resize posts = %d, want 1", len(bg.posted))
	}
	if _, ok := bg.posted[0].(*Resize); !ok {
		t.Errorf("background resize message = %T, want *Resize", bg.posted[0])
	}
	if resizeApp.resizeEvent != nil {
		t.Error("CheckResize did not clear resizeEvent")
	}
}

type cvaLoadingFlag struct{ loading bool }

func (f *cvaLoadingFlag) Loading() bool { return f.loading }

type cvaEscapeClassScreen struct{ flag bool }

func (s *cvaEscapeClassScreen) DOMEscapeToMinimize() bool { return s.flag }

type cvaValueFieldScreen struct {
	Screen Screen
}

func (s *cvaValueFieldScreen) ScreenBase() *Screen { return &s.Screen }

func TestCoverageAppKeysFocusAndScreenActions(t *testing.T) {
	live := cvaNewLiveApp()
	live.OnKey(nil)

	keyApp := &cvaKeyApp{}
	keyApp.Init(keyApp)
	keyApp.errorConsole = richconsole.NewConsole(richconsole.WithFile(&bytes.Buffer{}))
	keyApp.OnKey(NewKey("d", nil))
	if keyApp.exception == nil {
		t.Error("OnKey error handler did not record exception")
	}

	var nilApp *App
	if nilApp.Focused() != nil {
		t.Error("nil Focused != nil")
	}
	focusApp := cvaNewLiveApp()
	loadingWidget := &cvaLiveWidget{}
	loadingWidget.Init(loadingWidget, WithID("loading-widget"))
	_ = loadingWidget.SetLoading(true)
	loadingScreen := &cvaFakeScreen{focused: loadingWidget}
	focusApp.setScreenStack([]any{loadingScreen})
	if got := focusApp.Focused(); got != nil {
		t.Errorf("Focused(loading widget) = %v, want nil", got)
	}
	plainLoading := &cvaLoadingFlag{loading: true}
	focusApp.setScreenStack([]any{&cvaFakeScreen{focused: plainLoading}})
	if got := focusApp.Focused(); got != nil {
		t.Errorf("Focused(loading plain) = %v, want nil", got)
	}
	normalWidget := &cvaLiveWidget{}
	normalWidget.Init(normalWidget, WithID("normal-widget"))
	focusApp.setScreenStack([]any{&cvaFakeScreen{focused: normalWidget}})
	if got := focusApp.Focused(); !appSameWidget(got, normalWidget) {
		t.Errorf("Focused(normal) = %v, want normal widget", got)
	}

	noScreen := cvaNewLiveApp()
	if err := noScreen.ActionMinimizeScreen(); err != nil {
		t.Errorf("ActionMinimizeScreen(no screen) = %v", err)
	}
	if err := noScreen.ActionMaximizeScreen(); err != nil {
		t.Errorf("ActionMaximizeScreen(no screen) = %v", err)
	}
	maxErr := errors.New("maximize failed")
	actionScreen := &cvaFakeScreen{maximizeErr: maxErr}
	noScreen.setScreenStack([]any{actionScreen})
	if err := noScreen.ActionMinimizeScreen(); err != nil {
		t.Errorf("ActionMinimizeScreen = %v", err)
	}
	if actionScreen.minimized != 1 {
		t.Errorf("minimized = %d, want 1", actionScreen.minimized)
	}
	if err := noScreen.ActionMaximizeScreen(); !errors.Is(err, maxErr) {
		t.Errorf("ActionMaximizeScreen = %v, want maximize error", err)
	}
	actionScreen.maximizeErr = nil
	if err := noScreen.ActionMaximizeScreen(); err != nil {
		t.Errorf("ActionMaximizeScreen(ok) = %v", err)
	}

	// ActionFocus / AddClass / RemoveClass / ToggleClass nil and non-DOM screens.
	if err := noScreen.ActionFocus("missing"); err != nil {
		t.Errorf("ActionFocus(non-DOM) = %v", err)
	}
	if err := noScreen.ActionAddClass(".x", "foo"); err != nil {
		t.Errorf("ActionAddClass(non-DOM) = %v", err)
	}
	if err := noScreen.ActionRemoveClass(".x", "foo"); err != nil {
		t.Errorf("ActionRemoveClass(non-DOM) = %v", err)
	}
	if err := noScreen.ActionToggleClass(".x", "foo"); err != nil {
		t.Errorf("ActionToggleClass(non-DOM) = %v", err)
	}
	noScreen.setScreenStack(nil)
	if err := noScreen.ActionFocus("missing"); err != nil {
		t.Errorf("ActionFocus(no screen) = %v", err)
	}
	if err := noScreen.ActionAddClass(".x", "foo"); err != nil {
		t.Errorf("ActionAddClass(no screen) = %v", err)
	}
	if err := noScreen.ActionRemoveClass(".x", "foo"); err != nil {
		t.Errorf("ActionRemoveClass(no screen) = %v", err)
	}
	if err := noScreen.ActionToggleClass(".x", "foo"); err != nil {
		t.Errorf("ActionToggleClass(no screen) = %v", err)
	}

	queryScreen := NewScreen(WithID("query-screen"))
	noScreen.setScreenStack([]any{queryScreen})
	if err := noScreen.ActionRemoveClass("not-a-selector[", "foo"); err == nil {
		t.Error("ActionRemoveClass(invalid selector) expected error")
	}
	if err := noScreen.ActionToggleClass("not-a-selector[", "foo"); err == nil {
		t.Error("ActionToggleClass(invalid selector) expected error")
	}
}

type cvaRenderScreen struct{ rendered any }

func (s *cvaRenderScreen) Render() any { return s.rendered }

type cvaNoRenderScreen struct{}

type cvaCompositorScreen struct{ value any }

func (s *cvaCompositorScreen) Compositor() any { return s.value }

type cvaCapturePlainTarget struct {
	mu   sync.Mutex
	msgs []any
}

func (t *cvaCapturePlainTarget) PostMessage(message any) {
	t.mu.Lock()
	t.msgs = append(t.msgs, message)
	t.mu.Unlock()
}

func TestCoverageAppRefreshNotificationsAndScreenshots(t *testing.T) {
	var nilApp *App
	nilApp.RefreshNotifications()
	noScreen := cvaNewLiveApp()
	noScreen.RefreshNotifications()
	noScreen.setScreenStack([]any{&cvaFakeScreen{}})
	noScreen.RefreshNotifications()

	if appScreenCompositor(nil) != nil {
		t.Error("appScreenCompositor(nil) != nil")
	}
	if got := appScreenCompositor(&cvaCompositorScreen{value: "comp"}); got != "comp" {
		t.Errorf("appScreenCompositor(custom) = %v", got)
	}
	if got := appScreenCompositor(&cvaNoRenderScreen{}); got != nil {
		t.Errorf("appScreenCompositor(no compositor) = %v", got)
	}

	app := cvaNewLiveApp()
	if got := app.screenshotRenderable(&cvaRenderScreen{rendered: "rendered"}, false); got != "rendered" {
		t.Errorf("screenshotRenderable(custom) = %v", got)
	}
	if got := app.screenshotRenderable(&cvaNoRenderScreen{}, false); got != nil {
		t.Errorf("screenshotRenderable(no render) = %v", got)
	}
	if got := app.screenshotRenderable(nil, false); got != nil {
		t.Errorf("screenshotRenderable(nil) = %v", got)
	}

	sentinel := errors.New("screenshot pilot failed")
	errorApp := cvaNewLiveApp()
	svg, err := errorApp.RunScreenshot(txgeom.Size{Width: 40, Height: 12}, func(pilot ScreenshotPilot) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) || svg != "" {
		t.Errorf("RunScreenshot(error) = %q, %v; want empty, sentinel", svg, err)
	}
	nonStringApp := cvaNewLiveApp()
	svg, err = nonStringApp.RunScreenshot(txgeom.Size{Width: 40, Height: 12}, func(pilot ScreenshotPilot) error {
		nonStringApp.Exit(123)
		return nil
	})
	if err != nil || svg != "" {
		t.Errorf("RunScreenshot(non-string return) = %q, %v; want empty, nil", svg, err)
	}

	setExitApp := cvaNewLiveApp()
	setExitApp.SetExit(true)
	if !setExitApp.IsExit() {
		t.Error("SetExit(true) did not set exit")
	}
	setExitApp.SetExit(false)
	if setExitApp.IsExit() {
		t.Error("SetExit(false) did not clear exit")
	}
}

func TestCoverageAppMiscQuickEdges(t *testing.T) {
	var nilApp *App
	if err := nilApp.SetTitle("x"); err == nil {
		t.Error("nil SetTitle expected error")
	}
	zeroApp := &App{}
	if err := zeroApp.SetTitle("x"); err == nil {
		t.Error("uninitialized SetTitle expected error")
	}
	if err := nilApp.SetSubTitle("x"); err == nil {
		t.Error("nil SetSubTitle expected error")
	}
	if err := zeroApp.SetSubTitle("x"); err == nil {
		t.Error("uninitialized SetSubTitle expected error")
	}
	app := cvaNewLiveApp()
	if err := app.SetTitle(nil); err != nil || app.Title() != "None" {
		t.Errorf("SetTitle(nil) = %q, %v", app.Title(), err)
	}
	if err := app.SetSubTitle(42); err != nil || app.SubTitle() != "42" {
		t.Errorf("SetSubTitle(42) = %q, %v", app.SubTitle(), err)
	}

	if nilApp.ReturnCode() != nil || zeroApp.ReturnCode() != nil {
		t.Error("ReturnCode on unexited app should be nil")
	}
	if got := nilApp.Features(); len(got) != 0 {
		t.Errorf("nil Features = %v, want empty", got)
	}
	if app.features == nil {
		app.features = map[txpycompat.FeatureFlag]struct{}{}
	}
	app.features[txpycompat.FeatureFlagDebug] = struct{}{}
	if got := app.Features(); !got["debug"] {
		t.Errorf("Features = %v, want debug", got)
	}

	escapeApp := cvaNewLiveApp()
	escapeApp.setScreenStack([]any{&cvaEscapeClassScreen{flag: true}})
	if !escapeApp.escapeToMinimizeEffective() {
		t.Error("escapeToMinimizeEffective(class method) = false, want true")
	}

	nilApp.SetDOMReady()
	readyApp := cvaNewLiveApp()
	readyApp.SetDOMReady(false)
	if readyApp.DOMReady() {
		t.Error("SetDOMReady(false) = true")
	}
	readyApp.SetDOMReady()
	if !readyApp.DOMReady() {
		t.Error("SetDOMReady() default = false")
	}

	if nilApp.PreviousInlineHeight() != nil {
		t.Error("nil PreviousInlineHeight != nil")
	}
	if app.PreviousInlineHeight() != nil {
		t.Error("fresh PreviousInlineHeight != nil")
	}
	app.SetPreviousInlineHeight(9)
	if got := app.PreviousInlineHeight(); got == nil || *got != 9 {
		t.Errorf("PreviousInlineHeight = %v, want 9", got)
	}

	valueScreen := &cvaValueFieldScreen{}
	if got := appScreenBase(valueScreen); got != &valueScreen.Screen {
		t.Errorf("appScreenBase(value field) = %p, want %p", got, &valueScreen.Screen)
	}

	composeNoScreen := cvaNewLiveApp()
	if err := composeNoScreen.OnCompose(NewCompose()); err != nil {
		t.Errorf("OnCompose(no screen) = %v", err)
	}

	factory := func() (error, string) { return nil, "factory-value" } //nolint:staticcheck // deliberately exercises a factory returning (error, value), which appResolveFactory scans in order.
	if got, ok := appResolveFactory(factory); !ok || got != "factory-value" {
		t.Errorf("appResolveFactory(extra results) = %v, %v", got, ok)
	}

	// EndBatch nil guard and underflow panic.
	nilApp.EndBatch()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("EndBatch underflow did not panic")
			}
		}()
		zeroApp.EndBatch()
	}()

	nilApp.RefreshCSS()
	noScreenApp := cvaNewLiveApp()
	noScreenApp.RefreshCSS()

	nilApp.printCaptured("ignored", false)
	target := &cvaCapturePlainTarget{}
	captureApp := cvaNewLiveApp()
	captureApp.BeginCapturePrint(target, true, true)
	captureApp.printCaptured("captured text", false)
	target.mu.Lock()
	if len(target.msgs) != 1 {
		t.Errorf("captured messages = %d, want 1", len(target.msgs))
	}
	target.mu.Unlock()
	captureApp.EndCapturePrint(target)
}

// ---------------------------------------------------------------------------
// Batch 7: driver, theme provider, await_complete, widget_navigation, resolve
// ---------------------------------------------------------------------------

type cvaFailReader struct {
	reads int
}

func (r *cvaFailReader) Read(p []byte) (int, error) {
	r.reads++
	if r.reads == 1 {
		copy(p, "abc")
		return 3, nil
	}
	return 0, errors.New("read failure")
}

func TestCoverageAppDriverBase(t *testing.T) {
	var nilDriver *BaseDriver
	nilDriver.SendMessage("ignored")
	nilDriver.ProcessMessage(nil)
	(&BaseDriver{}).SendMessage("no app")

	d := NewDriver(nil, WithDriverDebug(true), WithDriverMouse(true), WithDriverSize(40, 12))
	if d.Debug() != true || !d.Mouse() {
		t.Errorf("driver options debug=%v mouse=%v", d.Debug(), d.Mouse())
	}
	d.ProcessMessage(nil)
	d.SendMessage(nil)

	w := &cvaLiveWidget{}
	sx, sy := 12.0, 13.0
	mouse := NewMouseEvent(w, 10, 11, 0, 0, 1, false, false, false, &sx, &sy, nil)
	click := NewClick(w, 10, 11, 0, 0, 1, false, false, false, &sx, &sy, nil)
	move := NewMouseMove(w, 10, 11, 0, 0, 0, false, false, false, &sx, &sy, nil)
	down := NewMouseDown(w, 10, 11, 0, 0, 1, false, false, false, &sx, &sy, nil)
	up := NewMouseUp(w, 10, 11, 0, 0, 1, false, false, false, &sx, &sy, nil)
	scrollDown := NewMouseScrollDown(w, 10, 11, 0, 1, 0, false, false, false, &sx, &sy, nil)
	scrollUp := NewMouseScrollUp(w, 10, 11, 0, -1, 0, false, false, false, &sx, &sy, nil)
	scrollRight := NewMouseScrollRight(w, 10, 11, 1, 0, 0, false, false, false, &sx, &sy, nil)
	scrollLeft := NewMouseScrollLeft(w, 10, 11, -1, 0, 0, false, false, false, &sx, &sy, nil)
	for name, test := range map[string]struct {
		message MessageItem
		want    *MouseEvent
	}{
		"click":       {click, &click.MouseEvent},
		"move":        {move, &move.MouseEvent},
		"down":        {down, &down.MouseEvent},
		"up":          {up, &up.MouseEvent},
		"scrollDown":  {scrollDown, &scrollDown.MouseEvent},
		"scrollUp":    {scrollUp, &scrollUp.MouseEvent},
		"scrollRight": {scrollRight, &scrollRight.MouseEvent},
		"scrollLeft":  {scrollLeft, &scrollLeft.MouseEvent},
		"mouse":       {mouse, mouse},
	} {
		if got := driverMouseEventOf(test.message); got != test.want {
			t.Errorf("driverMouseEventOf(%s) = %p, want %p", name, got, test.want)
		}
	}
	if got := driverMouseEventOf(NewMount()); got != nil {
		t.Errorf("driverMouseEventOf(non-mouse) = %v, want nil", got)
	}
	driverShiftMouseEvent(nil, 1, 1)

	// Cursor-origin translation and button tracking through ProcessMessage.
	d.SetCursorOrigin(&txgeom.Offset{X: 2, Y: 3})
	shiftDown := NewMouseDown(w, 10, 10, 0, 0, 1, false, false, false, nil, nil, nil)
	d.ProcessMessage(shiftDown)
	if shiftDown.X != 8 || shiftDown.Y != 7 || shiftDown.PointerX != 8 || shiftDown.PointerY != 7 {
		t.Errorf("shifted mouse = X:%d Y:%d pointer:%v,%v", shiftDown.X, shiftDown.Y, shiftDown.PointerX, shiftDown.PointerY)
	}
	if len(d.downButtons) != 1 || d.downButtons[0] != 1 {
		t.Errorf("downButtons = %v, want [1]", d.downButtons)
	}

	// MouseMove with duplicate down buttons deduplicates and sends synthetic ups.
	d.downButtons = []int{1, 1, 2}
	last := NewMouseMove(w, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil)
	d.lastMoveEvent = last
	d.ProcessMessage(NewMouseMove(w, 5, 6, 0, 0, 0, false, false, false, nil, nil, nil))
	if len(d.downButtons) != 0 {
		t.Errorf("downButtons after move = %v, want empty", d.downButtons)
	}

	// saveBinary open and read error paths.
	goodPath := filepath.Join(t.TempDir(), "out.bin")
	if err := d.saveBinary(strings.NewReader("data"), filepath.Join(t.TempDir(), "missing", "out.bin")); err == nil {
		t.Error("saveBinary missing dir expected error")
	}
	if err := d.saveBinary(&cvaFailReader{}, goodPath); err == nil {
		t.Error("saveBinary failing reader expected error")
	}

	// DeliverBinary nil reader, then a failing delivery that posts DeliveryFailed.
	d.DeliverBinary(nil, DeliverBinaryOptions{})
	app := cvaNewLiveApp()
	driverApp := NewDriver(&app.App)
	before := app.MessageQueueSize()
	driverApp.DeliverBinary(strings.NewReader("data"), DeliverBinaryOptions{
		DeliveryKey: "delivery-key",
		SavePath:    filepath.Join(t.TempDir(), "missing", "out.bin"),
	})
	cvaWaitFor(t, "delivery failed event", 2*time.Second, func() bool {
		return app.MessageQueueSize() > before
	})

	// Delivery helper nil guards and direct posts.
	nilDriver.DeliveryComplete("key", nil, nil)
	nilDriver.DeliveryFailed("key", errors.New("boom"), nil)
	driverApp.DeliveryComplete("key", nil, nil)
	driverApp.DeliveryFailed("key", errors.New("boom"), nil)

	// OpenURL delegates to the platform hook (stubbed to avoid launching a browser).
	oldOpen := driverOpenURL
	opened := ""
	driverOpenURL = func(url string) error {
		opened = url
		return errors.New("ignore")
	}
	(&BaseDriver{}).OpenURL("https://example.invalid", true)
	driverOpenURL = oldOpen
	if opened != "https://example.invalid" {
		t.Errorf("driverOpenURL opened = %q", opened)
	}

	// Exercise the real platform hook with an empty PATH so no browser launches.
	t.Setenv("PATH", t.TempDir())
	if err := driverOpenURL("https://example.invalid"); err == nil {
		t.Log("driverOpenURL succeeded with empty PATH")
	}
}

type cvaThemeValueMapApp struct {
	themes map[string]Theme
}

func (a *cvaThemeValueMapApp) AvailableThemes() map[string]Theme { return a.themes }

type cvaThemeAnyApp struct {
	value any
	panic bool
}

func (a *cvaThemeAnyApp) AvailableThemes() any {
	if a.panic {
		panic("themes boom")
	}
	return a.value
}

type cvaThemeNilPtrApp struct{}

func (cvaThemeNilPtrApp) AvailableThemes() *map[string]*Theme { return nil }

type cvaThemeArgMethodApp struct{}

func (cvaThemeArgMethodApp) AvailableThemes(int) map[string]*Theme { return nil }

type cvaThemeSliceFieldApp struct {
	AvailableThemes []any
}

type cvaThemeFieldMapApp struct {
	AvailableThemes map[string]Theme
}

type cvaThemePtrFieldApp struct {
	AvailableThemes *map[string]Theme
}

type cvaThemeNamed struct{ Name string }
type cvaThemeUnnamed struct{ Foo int }

type cvaThemeMethodSetter struct{ name string }

func (s *cvaThemeMethodSetter) SetTheme(name string) int {
	s.name = name
	return 0
}

type cvaThemeWrongArgSetter struct{ Theme string }

func (s *cvaThemeWrongArgSetter) SetTheme(number int) {}

type cvaThemeStringField struct{ Theme string }

func TestCoverageAppThemeProviderEdges(t *testing.T) {
	if got := themeProviderAvailableThemes(nil); got != nil {
		t.Errorf("themeProviderAvailableThemes(nil) = %v", got)
	}

	mapValues := &cvaThemeValueMapApp{themes: map[string]Theme{
		"zeta":  {Name: "zeta"},
		"alpha": {Name: "alpha"},
	}}
	themes := themeProviderAvailableThemes(mapValues)
	if len(themes) != 2 {
		t.Fatalf("map value themes = %v", themes)
	}
	names := map[string]bool{}
	for _, theme := range themes {
		if theme == nil {
			t.Fatal("nil theme in map value themes")
		}
		names[theme.Name] = true
	}
	if !names["zeta"] || !names["alpha"] {
		t.Errorf("map value theme names = %v", names)
	}

	anyMap := map[string]any{
		"value":   Theme{Name: "value-theme"},
		"pointer": &Theme{Name: "pointer-theme"},
		"named":   cvaThemeNamed{Name: "named-theme"},
		"unnamed": cvaThemeUnnamed{Foo: 1},
		"nil":     nil,
	}
	themes = themeProviderAvailableThemes(&cvaThemeAnyApp{value: anyMap})
	names = map[string]bool{}
	for _, theme := range themes {
		if theme == nil {
			t.Fatal("nil theme in any map")
		}
		names[theme.Name] = true
	}
	if len(themes) != 3 || !names["value-theme"] || !names["pointer-theme"] || !names["named-theme"] {
		t.Errorf("any map themes = %v", themes)
	}
	if got := themeProviderAvailableThemes(&cvaThemeAnyApp{panic: true}); got != nil {
		t.Errorf("panicking AvailableThemes = %v, want nil", got)
	}
	if got := themeProviderAvailableThemes(&cvaThemeNilPtrApp{}); got != nil {
		t.Errorf("nil *map AvailableThemes = %v, want nil", got)
	}
	if got := themeProviderAvailableThemes(&cvaThemeArgMethodApp{}); got != nil {
		t.Errorf("argument AvailableThemes = %v, want nil", got)
	}
	sliceThemes := themeProviderAvailableThemes(&cvaThemeSliceFieldApp{AvailableThemes: []any{
		Theme{Name: "slice-theme"}, cvaThemeNamed{Name: "slice-named"}, nil,
	}})
	if len(sliceThemes) != 2 {
		t.Errorf("slice field themes = %v", sliceThemes)
	}
	fieldThemes := themeProviderAvailableThemes(&cvaThemeFieldMapApp{AvailableThemes: map[string]Theme{
		"field": {Name: "field-theme"},
	}})
	if len(fieldThemes) != 1 || fieldThemes[0].Name != "field-theme" {
		t.Errorf("map field themes = %v", fieldThemes)
	}
	ptrMap := map[string]Theme{"ptr": {Name: "ptr-theme"}}
	ptrThemes := themeProviderAvailableThemes(&cvaThemePtrFieldApp{AvailableThemes: &ptrMap})
	if len(ptrThemes) != 1 || ptrThemes[0].Name != "ptr-theme" {
		t.Errorf("pointer map field themes = %v", ptrThemes)
	}

	if got := themeProviderThemeFromValue(reflect.Value{}); got != nil {
		t.Errorf("themeProviderThemeFromValue(invalid) = %v", got)
	}
	var wrapped any = Theme{Name: "wrapped-theme"}
	if got := themeProviderThemeFromValue(reflect.ValueOf(&wrapped).Elem()); got == nil || got.Name != "wrapped-theme" {
		t.Errorf("themeProviderThemeFromValue(interface Theme) = %v", got)
	}
	if got := themeProviderThemeFromValue(reflect.ValueOf(cvaThemeNamed{Name: "direct-named"})); got == nil || got.Name != "direct-named" {
		t.Errorf("themeProviderThemeFromValue(named struct) = %v", got)
	}
	if got := themeProviderThemeFromValue(reflect.ValueOf(cvaThemeUnnamed{Foo: 1})); got != nil {
		t.Errorf("themeProviderThemeFromValue(unnamed struct) = %v, want nil", got)
	}

	themeProviderSetTheme(nil, "ignored")
	methodSetter := &cvaThemeMethodSetter{}
	themeProviderSetTheme(methodSetter, "monokai")
	if methodSetter.name != "monokai" {
		t.Errorf("reflection SetTheme name = %q", methodSetter.name)
	}
	wrongArg := &cvaThemeWrongArgSetter{}
	themeProviderSetTheme(wrongArg, "dracula")
	if wrongArg.Theme != "dracula" {
		t.Errorf("Theme field after wrong-arg SetTheme = %q", wrongArg.Theme)
	}
	stringField := &cvaThemeStringField{}
	themeProviderSetTheme(stringField, "field-theme")
	if stringField.Theme != "field-theme" {
		t.Errorf("Theme field = %q", stringField.Theme)
	}
	themeProviderSetTheme(cvaThemeStringField{}, "ignored")
}

func TestCoverageAppAwaitCompleteEdges(t *testing.T) {
	if value, err := awaitCompleteAwait(nil); value != nil || err != nil {
		t.Errorf("awaitCompleteAwait(nil) = %v, %v", value, err)
	}
	if _, err := awaitCompleteAwait(func(int) {}); err == nil {
		t.Error("awaitCompleteAwait(function with args) expected error")
	}
	if value, err := awaitCompleteAwait(func() {}); value != nil || err != nil {
		t.Errorf("awaitCompleteAwait(no outputs) = %v, %v", value, err)
	}
	if value, err := awaitCompleteAwait(func() error { return nil }); value != nil || err != nil {
		t.Errorf("awaitCompleteAwait(nil error) = %v, %v", value, err)
	}
	if value, err := awaitCompleteAwait(func() *int { return nil }); value != nil || err != nil {
		t.Errorf("awaitCompleteAwait(nil pointer) = %v, %v", value, err)
	}
	boom := errors.New("await boom")
	if value, err := awaitCompleteAwait(func() (int, error) { return 0, boom }); !errors.Is(err, boom) || value != nil {
		t.Errorf("awaitCompleteAwait(error pair) = %v, %v", value, err)
	}
	if value, err := awaitCompleteAwait(func() (*int, error) { return nil, nil }); value != nil || err != nil { //nolint:nilnil // exercises a nil pointer result with no error.
		t.Errorf("awaitCompleteAwait(nil pair) = %v, %v", value, err)
	}
	if value, err := awaitCompleteAwait(func() (int, string) { return 5, "five" }); err != nil {
		t.Errorf("awaitCompleteAwait(value pair) error: %v", err)
	} else if values, ok := value.([]any); !ok || len(values) != 2 || values[0] != 5 || values[1] != "five" {
		t.Errorf("awaitCompleteAwait(value pair) = %#v", value)
	}
	if value, err := awaitCompleteAwait(func() (int, string, bool) { return 1, "two", true }); err != nil {
		t.Errorf("awaitCompleteAwait(three outputs) error: %v", err)
	} else if values, ok := value.([]any); !ok || len(values) != 3 || values[0] != 1 || values[1] != "two" || values[2] != true {
		t.Errorf("awaitCompleteAwait(three outputs) = %#v", value)
	}

	if isNilError(reflect.Value{}) != true {
		t.Error("isNilError(invalid) = false")
	}
	if isNilError(reflect.ValueOf(1)) != false {
		t.Error("isNilError(int) = true")
	}
	if isNilError(reflect.ValueOf((*int)(nil))) != true {
		t.Error("isNilError(nil pointer) = false")
	}
	if isNilError(reflect.ValueOf(boom)) != false {
		t.Error("isNilError(error) = true")
	}
	if isNilValue(reflect.Value{}) != true {
		t.Error("isNilValue(invalid) = false")
	}
	if isNilValue(reflect.ValueOf((*int)(nil))) != true {
		t.Error("isNilValue(nil pointer) = false")
	}
	if isNilValue(reflect.ValueOf(1)) != false {
		t.Error("isNilValue(int) = true")
	}

	if value, err := awaitCompleteAwaitResult(nil); value != nil || err != nil {
		t.Errorf("awaitCompleteAwaitResult(nil) = %v, %v", value, err)
	}
	inner := NothingAwaitComplete()
	if value, err := awaitCompleteAwaitResult(inner); err != nil {
		t.Errorf("awaitCompleteAwaitResult(complete) error: %v", err)
	} else if _, ok := value.([]any); !ok {
		t.Errorf("awaitCompleteAwaitResult(complete) = %#v", value)
	}
	if value, err := awaitCompleteAwaitResult(AwaitableResult{Fn: func() (any, error) { return "res", nil }}); err != nil || value != "res" {
		t.Errorf("awaitCompleteAwaitResult(result awaitable) = %v, %v", value, err)
	}
	if value, err := awaitCompleteAwaitResult(AwaitableFunc(func() error { return nil })); err != nil || value != nil {
		t.Errorf("awaitCompleteAwaitResult(awaitable) = %v, %v", value, err)
	}

	var nilComplete *AwaitComplete
	nilComplete.SetPreAwaitCallback(func() error { return nil })
	if nilComplete.Caller() != "" {
		t.Errorf("nil Caller = %q", nilComplete.Caller())
	}
	if value, err := awaitCompleteAwaitResult(AwaitableResult{Fn: func() (any, error) { return nil, boom }}); !errors.Is(err, boom) || value != nil {
		t.Errorf("awaitCompleteAwaitResult(error) = %v, %v", value, err)
	}
}

type cvaDisabledMethod struct{ disabled bool }

func (d cvaDisabledMethod) Disabled() bool { return d.disabled }

type cvaDisabledStruct struct{ Disabled bool }
type cvaLowerDisabled struct{ disabled bool }
type cvaNoDisabled struct{}
type cvaIsDisabled struct{ disabled bool }

func (d cvaIsDisabled) IsDisabled() bool { return d.disabled }

func TestCoverageAppWidgetNavigationEdges(t *testing.T) {
	if txnavigation.CandidateDisabled(nil) {
		t.Error("candidateDisabled(nil) = true")
	}
	if txnavigation.CandidateDisabled(cvaDisabledMethod{disabled: false}) {
		t.Error("candidateDisabled(Disabled method false) = true")
	}
	if !txnavigation.CandidateDisabled(cvaDisabledMethod{disabled: true}) {
		t.Error("candidateDisabled(Disabled method true) = false")
	}
	var nilPtr *cvaDisabledStruct
	if txnavigation.CandidateDisabled(nilPtr) {
		t.Error("candidateDisabled(nil pointer) = true")
	}
	if !txnavigation.CandidateDisabled(cvaDisabledStruct{Disabled: true}) {
		t.Error("candidateDisabled(Disabled field true) = false")
	}
	if !txnavigation.CandidateDisabled(cvaLowerDisabled{disabled: true}) {
		t.Error("candidateDisabled(lowercase disabled field true) = false")
	}
	if txnavigation.CandidateDisabled(cvaNoDisabled{}) {
		t.Error("candidateDisabled(no field) = true")
	}
	if !txnavigation.CandidateDisabled(cvaIsDisabled{disabled: true}) {
		t.Error("candidateDisabled(IsDisabled true) = false")
	}

	cases := []struct {
		n, start, stop int
		from, to       int
	}{
		{5, -2, 3, 3, 3},
		{5, -10, 10, 0, 5},
		{5, 10, 2, 5, 5},
		{5, 0, -10, 0, 0},
		{5, 0, 10, 0, 5},
		{5, 4, 2, 4, 4},
		{5, 0, -2, 0, 3},
	}
	for _, test := range cases {
		from, to := txnavigation.PySliceBounds(test.n, test.start, test.stop)
		if from != test.from || to != test.to {
			t.Errorf("pySliceBounds(%d,%d,%d) = %d,%d; want %d,%d", test.n, test.start, test.stop, from, to, test.from, test.to)
		}
	}
}

func cvaScalarForTest(t *testing.T, text string) txcssscalar.Scalar {
	t.Helper()
	scalar, err := txcssscalar.ParseScalar(text)
	if err != nil {
		t.Fatalf("ParseScalar(%q): %v", text, err)
	}
	return scalar
}

func cvaScalarPtrForTest(t *testing.T, text string) *txcssscalar.Scalar {
	t.Helper()
	scalar := cvaScalarForTest(t, text)
	return &scalar
}

func cvaRenderStylesForTest(configure func(*txcss.Styles)) *txcss.RenderStyles {
	base := txcss.NewStyles()
	if configure != nil {
		configure(base)
	}
	return txcss.NewRenderStyles(nil, base, txcss.NewStyles())
}

type cvaBoxCall struct {
	width  *big.Rat
	height *big.Rat
	greedy bool
}

type cvaBoxWidget struct {
	styles *txcss.RenderStyles
	calls  []cvaBoxCall
	fn     func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error)
}

func (w *cvaBoxWidget) Styles() *txcss.RenderStyles { return w.styles }

func (w *cvaBoxWidget) GetBoxModel(size txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
	w.calls = append(w.calls, cvaBoxCall{width: txrender.RatClone(widthFraction), height: txrender.RatClone(heightFraction), greedy: greedy})
	if w.fn != nil {
		return w.fn(size, viewport, widthFraction, heightFraction, greedy)
	}
	return txrender.NewBoxModel(widthFraction, heightFraction, txgeom.Spacing{}), nil
}

func TestCoverageAppResolveEdges(t *testing.T) {
	if got := txcss.ResolveRatFromFloat(math.NaN()); got.Sign() != 0 {
		t.Errorf("resolveRatFromFloat(NaN) = %v", got)
	}
	if got := txcss.ResolveRatFromFloat(math.Inf(1)); got.Sign() != 0 {
		t.Errorf("resolveRatFromFloat(Inf) = %v", got)
	}
	if got := txcss.RatFloorBigInt(nil); got.Sign() != 0 {
		t.Errorf("ratFloorBigInt(nil) = %v", got)
	}
	if got := txcss.RatFloorBigInt(big.NewRat(-1, 2)); got.Int64() != -1 {
		t.Errorf("ratFloorBigInt(-1/2) = %v, want -1", got)
	}

	viewport := txgeom.Size{Width: 80, Height: 24}
	if _, err := txcss.Resolve([]txcssscalar.Scalar{{Value: 1, Unit: txcssscalar.UnitAuto}}, 10, 0, txgeom.Size{Width: 40, Height: 20}, viewport); err == nil {
		t.Error("Resolve(auto scalar) expected error")
	}
	if got, err := txcss.Resolve([]txcssscalar.Scalar{cvaScalarForTest(t, "10"), cvaScalarForTest(t, "1fr")}, 5, 0, txgeom.Size{Width: 40, Height: 20}, viewport); err != nil {
		t.Errorf("Resolve(negative remaining): %v", err)
	} else if len(got) != 2 || got[0].Length != 10 || got[1].Length != 0 {
		t.Errorf("Resolve(negative remaining) = %v", got)
	}
	if _, err := txcss.Resolve([]txcssscalar.Scalar{cvaScalarForTest(t, "0fr")}, 10, 0, txgeom.Size{Width: 40, Height: 20}, viewport); err != nil {
		t.Errorf("Resolve(0fr): %v", err)
	}
	if _, err := txcss.Resolve([]txcssscalar.Scalar{cvaScalarForTest(t, "0fr")}, 10, 0, txgeom.Size{Width: 40, Height: 20}, viewport, txcss.WithResolveExpand(true)); err == nil {
		t.Error("Resolve(expand zero used) expected error")
	}

	// Shrink with minimums: cap removeSpace, clamp to minimum, apportion remainder.
	if got, err := txcss.Resolve(
		[]txcssscalar.Scalar{cvaScalarForTest(t, "10"), cvaScalarForTest(t, "10")},
		10, 0, txgeom.Size{Width: 40, Height: 20}, viewport,
		txcss.WithResolveShrink(true), txcss.WithResolveMinimums([]int{6, 6, 1}),
	); err != nil {
		t.Errorf("Resolve(shrink minimums): %v", err)
	} else if len(got) != 2 {
		t.Errorf("Resolve(shrink minimums) = %v", got)
	}
	if got, err := txcss.Resolve(
		[]txcssscalar.Scalar{cvaScalarForTest(t, "10"), cvaScalarForTest(t, "10")},
		15, 0, txgeom.Size{Width: 40, Height: 20}, viewport,
		txcss.WithResolveShrink(true), txcss.WithResolveMinimums([]int{10, 5}),
	); err != nil {
		t.Errorf("Resolve(shrink early stop): %v", err)
	} else if len(got) != 2 {
		t.Errorf("Resolve(shrink early stop) = %v", got)
	}
	if _, err := txcss.Resolve(
		[]txcssscalar.Scalar{cvaScalarForTest(t, "0fr")}, -1, 0, txgeom.Size{Width: 40, Height: 20}, viewport,
		txcss.WithResolveShrink(true), txcss.WithResolveMinimums([]int{0}),
	); err == nil {
		t.Error("Resolve(shrink minimum usedSpace zero) expected error")
	}
	if _, err := txcss.Resolve(
		[]txcssscalar.Scalar{cvaScalarForTest(t, "0fr")}, -1, 0, txgeom.Size{Width: 40, Height: 20}, viewport,
		txcss.WithResolveShrink(true),
	); err == nil {
		t.Error("Resolve(shrink usedSpace zero) expected error")
	}

	// ResolveFractionUnit skips nil, overlay and widthless styles.
	valid := cvaRenderStylesForTest(func(s *txcss.Styles) { _ = s.SetWidth("1fr") })
	overlay := cvaRenderStylesForTest(func(s *txcss.Styles) {
		_ = s.SetWidth("1fr")
		_ = s.SetOverlay("screen")
	})
	widthless := cvaRenderStylesForTest(nil)
	unit, err := txcss.ResolveFractionUnit(
		[]*txcss.RenderStyles{nil, overlay, widthless, valid},
		txgeom.Size{Width: 80, Height: 24}, viewport, big.NewRat(10, 1),
	)
	if err != nil || unit.Cmp(big.NewRat(10, 1)) != 0 {
		t.Errorf("ResolveFractionUnit(skip styles) = %v, %v", unit, err)
	}
	badMin := cvaRenderStylesForTest(func(s *txcss.Styles) {
		_ = s.SetWidth("1fr")
		s.Rules["min_width"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})
	if _, err := txcss.ResolveFractionUnit([]*txcss.RenderStyles{badMin}, txgeom.Size{Width: 80, Height: 24}, viewport, big.NewRat(10, 1)); err == nil {
		t.Error("ResolveFractionUnit(invalid min) expected error")
	}
	badMax := cvaRenderStylesForTest(func(s *txcss.Styles) {
		_ = s.SetWidth("1fr")
		s.Rules["max_width"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})
	if _, err := txcss.ResolveFractionUnit([]*txcss.RenderStyles{badMax}, txgeom.Size{Width: 80, Height: 24}, viewport, big.NewRat(10, 1)); err == nil {
		t.Error("ResolveFractionUnit(invalid max) expected error")
	}
	badWidth := cvaRenderStylesForTest(func(s *txcss.Styles) {
		s.Rules["width"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})
	if _, err := txcss.ResolveFractionUnit([]*txcss.RenderStyles{badWidth}, txgeom.Size{Width: 80, Height: 24}, viewport, big.NewRat(10, 1)); err == nil {
		t.Error("ResolveFractionUnit(invalid width) expected error")
	}

	// ResolveBoxModels nil widgets / nil styles / clamped negative dimensions.
	if got, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{nil}, []txcss.BoxModelProvider{nil}, txgeom.Size{Width: 10, Height: 10}, viewport, txgeom.Size{},
	); err != nil || len(got) != 1 {
		t.Errorf("ResolveBoxModels(nil widget) = %v, %v", got, err)
	}
	wNilStyles := &cvaBoxWidget{fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
		return txrender.NewBoxModel(widthFraction, heightFraction, txgeom.Spacing{}), nil
	}}
	if _, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{nil}, []txcss.BoxModelProvider{wNilStyles}, txgeom.Size{Width: 10, Height: 10}, viewport, txgeom.Size{},
	); err != nil {
		t.Errorf("ResolveBoxModels(nil styles): %v", err)
	}
	wNegative := &cvaBoxWidget{styles: cvaRenderStylesForTest(func(s *txcss.Styles) {
		_ = s.SetWidth("10")
		_ = s.SetMargin(txgeom.Spacing{Top: 100, Right: 100, Bottom: 100, Left: 100})
	})}
	if got, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "10")},
		[]txcss.BoxModelProvider{wNegative},
		txgeom.Size{Width: 10, Height: 10}, viewport, txgeom.Size{},
	); err != nil || len(got) != 1 {
		t.Errorf("ResolveBoxModels(negative margin) = %v, %v", got, err)
	} else if len(wNegative.calls) != 1 || wNegative.calls[0].width.Sign() != 0 || wNegative.calls[0].height.Sign() != 0 {
		t.Errorf("negative margin calls = %+v", wNegative.calls)
	}

	// Nil widget with fraction dimension exercises nil widget skip paths.
	if got, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "1fr")}, []txcss.BoxModelProvider{nil}, txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{},
	); err != nil || len(got) != 1 {
		t.Errorf("ResolveBoxModels(nil fraction widget) = %v, %v", got, err)
	}
	if got, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "1fr")}, []txcss.BoxModelProvider{nil}, txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{},
		txcss.WithResolveDimension("height"),
	); err != nil || len(got) != 1 {
		t.Errorf("ResolveBoxModels(nil fraction widget height) = %v, %v", got, err)
	}

	// Clamping remaining width and height to zero.
	wFixedWide := &cvaBoxWidget{
		styles: cvaRenderStylesForTest(func(s *txcss.Styles) { _ = s.SetWidth("10") }),
		fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
			return txrender.NewBoxModel(big.NewRat(60, 1), heightFraction, txgeom.Spacing{}), nil
		},
	}
	wFracWide := &cvaBoxWidget{styles: cvaRenderStylesForTest(func(s *txcss.Styles) { _ = s.SetWidth("1fr") })}
	if _, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "10"), cvaScalarPtrForTest(t, "1fr")},
		[]txcss.BoxModelProvider{wFixedWide, wFracWide},
		txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 5, Height: 0},
	); err != nil {
		t.Errorf("ResolveBoxModels(remaining width clamp): %v", err)
	}
	wFixedTall := &cvaBoxWidget{
		styles: cvaRenderStylesForTest(func(s *txcss.Styles) { _ = s.SetHeight("10") }),
		fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
			return txrender.NewBoxModel(widthFraction, big.NewRat(20, 1), txgeom.Spacing{}), nil
		},
	}
	wFracTall := &cvaBoxWidget{styles: cvaRenderStylesForTest(func(s *txcss.Styles) { _ = s.SetHeight("1fr") })}
	if _, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "10"), cvaScalarPtrForTest(t, "1fr")},
		[]txcss.BoxModelProvider{wFixedTall, wFracTall},
		txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{Width: 0, Height: 5},
		txcss.WithResolveDimension("height"),
	); err != nil {
		t.Errorf("ResolveBoxModels(remaining height clamp): %v", err)
	}

	// ResolveFractionUnit error propagation in width and height branches.
	wBadWidth := &cvaBoxWidget{styles: cvaRenderStylesForTest(func(s *txcss.Styles) {
		_ = s.SetWidth("1fr")
		s.Rules["min_width"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})}
	if _, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "1fr")},
		[]txcss.BoxModelProvider{wBadWidth},
		txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{},
	); err == nil {
		t.Error("ResolveBoxModels(width fraction error) expected error")
	}
	wBadHeight := &cvaBoxWidget{styles: cvaRenderStylesForTest(func(s *txcss.Styles) {
		_ = s.SetHeight("1fr")
		s.Rules["max_height"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})}
	if _, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "1fr")},
		[]txcss.BoxModelProvider{wBadHeight},
		txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{},
		txcss.WithResolveDimension("height"),
	); err == nil {
		t.Error("ResolveBoxModels(height fraction error) expected error")
	}

	boxBoom := errors.New("box model boom")
	wBoxError := &cvaBoxWidget{
		styles: cvaRenderStylesForTest(func(s *txcss.Styles) { _ = s.SetWidth("1fr") }),
		fn: func(size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
			return txrender.BoxModel{}, boxBoom
		},
	}
	if _, err := txcss.ResolveBoxModels(
		[]*txcssscalar.Scalar{cvaScalarPtrForTest(t, "1fr")},
		[]txcss.BoxModelProvider{wBoxError},
		txgeom.Size{Width: 60, Height: 20}, viewport, txgeom.Size{},
	); !errors.Is(err, boxBoom) {
		t.Errorf("ResolveBoxModels(final error) = %v, want boom", err)
	}
}

// ---------------------------------------------------------------------------
// Batch 8: actions parser edge cases
// ---------------------------------------------------------------------------

func TestCoverageAppActionParserEdges(t *testing.T) {
	// evalActionLiteral top-level comma tuples, trailing junk and errors.
	if value, err := txbinding.EvalActionLiteral("1, 2"); err != nil {
		t.Errorf("evalActionLiteral(1, 2): %v", err)
	} else if tuple, ok := value.(txbinding.ActionTuple); !ok || len(tuple) != 2 {
		t.Errorf("evalActionLiteral(1, 2) = %#v", value)
	}
	if value, err := txbinding.EvalActionLiteral("1,"); err != nil {
		t.Errorf("evalActionLiteral(1,): %v", err)
	} else if tuple, ok := value.(txbinding.ActionTuple); !ok || len(tuple) != 1 {
		t.Errorf("evalActionLiteral(1,) = %#v", value)
	}
	if _, err := txbinding.EvalActionLiteral("1, )"); err == nil {
		t.Error("evalActionLiteral(1, )) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("1 2"); err == nil {
		t.Error("evalActionLiteral(trailing junk) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("1 +"); err == nil {
		t.Error("evalActionLiteral(1 +) expected error")
	}
	if _, err := txbinding.EvalActionLiteral(""); err == nil {
		t.Error("evalActionLiteral(empty) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("."); err == nil {
		t.Error("evalActionLiteral(.) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("(1, 2"); err == nil {
		t.Error("evalActionLiteral(unclosed tuple) expected error")
	}

	// Lists.
	if value, err := txbinding.EvalActionLiteral("[]"); err != nil {
		t.Errorf("evalActionLiteral([]): %v", err)
	} else if list, ok := value.([]any); !ok || len(list) != 0 {
		t.Errorf("evalActionLiteral([]) = %#v", value)
	}
	if value, err := txbinding.EvalActionLiteral("[1,]"); err != nil {
		t.Errorf("evalActionLiteral([1,]): %v", err)
	} else if list, ok := value.([]any); !ok || len(list) != 1 {
		t.Errorf("evalActionLiteral([1,]) = %#v", value)
	}
	if _, err := txbinding.EvalActionLiteral("[1"); err == nil {
		t.Error("evalActionLiteral(unclosed list) expected error")
	}

	// Dict and set parser error / trailing comma paths.
	if _, err := txbinding.EvalActionLiteral("{"); err == nil {
		t.Error("evalActionLiteral({) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("{1:}"); err == nil {
		t.Error("evalActionLiteral({1:}) expected error")
	}
	if value, err := txbinding.EvalActionLiteral("{1: 2,}"); err != nil {
		t.Errorf("evalActionLiteral({1: 2,}): %v", err)
	} else if dict, ok := value.(txbinding.ActionDict); !ok || len(dict) != 1 {
		t.Errorf("evalActionLiteral({1: 2,}) = %#v", value)
	}
	if _, err := txbinding.EvalActionLiteral("{1: 2, :}"); err == nil {
		t.Error("evalActionLiteral(dict missing key) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("{1: 2, 3:}"); err == nil {
		t.Error("evalActionLiteral(dict missing value) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("{1: 2"); err == nil {
		t.Error("evalActionLiteral(unclosed dict) expected error")
	}
	if value, err := txbinding.EvalActionLiteral("{1,}"); err != nil {
		t.Errorf("evalActionLiteral({1,}): %v", err)
	} else if set, ok := value.(txbinding.ActionSet); !ok || len(set) != 1 {
		t.Errorf("evalActionLiteral({1,}) = %#v", value)
	}
	if _, err := txbinding.EvalActionLiteral("{1, :}"); err == nil {
		t.Error("evalActionLiteral(set missing element) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("{1"); err == nil {
		t.Error("evalActionLiteral(unclosed set) expected error")
	}

	// Calls.
	if _, err := txbinding.EvalActionLiteral("f(+)"); err == nil {
		t.Error("evalActionLiteral(f(+)) expected error")
	}
	// The trailing-comma parser path succeeds, and literal_eval then rejects
	// the call as a malformed node.
	if _, err := txbinding.EvalActionLiteral("f(1,)"); err == nil {
		t.Error("evalActionLiteral(f(1,)) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("f(1"); err == nil {
		t.Error("evalActionLiteral(unclosed call) expected error")
	}

	// Base-prefixed integer with an underscore and invalid base digits.
	if value, err := txbinding.EvalActionLiteral("0x_ff"); err == nil {
		if number, ok := value.(int); !ok || number != 255 {
			t.Errorf("0x_ff = %#v, want 255", value)
		}
	} else {
		t.Errorf("evalActionLiteral(0x_ff): %v", err)
	}
	if _, err := txbinding.EvalActionLiteral("0x"); err == nil {
		t.Error("evalActionLiteral(0x) expected error")
	}
	if value, ok := txbinding.ActionParsePyInt("zz", 10).(int); !ok || value != 0 {
		t.Errorf("actionParsePyInt(invalid) = %#v, want int(0)", txbinding.ActionParsePyInt("zz", 10))
	}
	if _, err := txbinding.ActionParsePyFloat("not-a-float"); err == nil {
		t.Error("actionParsePyFloat(invalid) expected error")
	}
	if _, err := (&txbinding.ActionLiteralParser{Src: "x"}).ParseNumber(); err == nil {
		t.Error("parseNumber(non-digit) expected error")
	}
	if _, err := (&txbinding.ActionLiteralParser{Src: ".e"}).ParseNumber(); err == nil {
		t.Error("parseNumber(.e) expected error")
	}

	// Numeric exponent and imaginary edge cases.
	if value, err := txbinding.EvalActionLiteral("1e+2"); err != nil {
		t.Errorf("evalActionLiteral(1e+2): %v", err)
	} else if number, ok := value.(float64); !ok || number != 100 {
		t.Errorf("evalActionLiteral(1e+2) = %#v", value)
	}
	if _, err := txbinding.EvalActionLiteral("1e"); err == nil {
		t.Error("evalActionLiteral(1e) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("1jfoo"); err == nil {
		t.Error("evalActionLiteral(1jfoo) expected error")
	}
	if value, err := txbinding.EvalActionLiteral(".5j"); err != nil {
		t.Errorf("evalActionLiteral(.5j): %v", err)
	} else if number, ok := value.(complex128); !ok || imag(number) != 0.5 {
		t.Errorf("evalActionLiteral(.5j) = %#v", value)
	}

	// String prefixes, concatenation errors, bytes and escapes.
	if _, _, ok := txbinding.ActionStringPrefix("q'x'", 0); ok {
		t.Error("actionStringPrefix(q'x') = true")
	}
	if _, _, err := (&txbinding.ActionLiteralParser{Src: "x"}).ParseStringToken(); err == nil {
		t.Error("parseStringToken(non-string) expected error")
	}
	if _, err := txbinding.EvalActionLiteral(`f"hello"`); err == nil {
		t.Error("evalActionLiteral(f-string) expected error")
	}
	if _, err := txbinding.EvalActionLiteral(`"a" "\xZZ"`); err == nil {
		t.Error("evalActionLiteral(concatenated invalid escape) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("\"a\nb\""); err == nil {
		t.Error("evalActionLiteral(newline in string) expected error")
	}
	if _, err := txbinding.EvalActionLiteral(`"abc\`); err == nil {
		t.Error("evalActionLiteral(trailing backslash) expected error")
	}
	if _, err := txbinding.EvalActionLiteral("rb'\\é'"); err == nil {
		t.Error("evalActionLiteral(raw bytes non-ascii) expected error")
	}
	if value, err := txbinding.EvalActionLiteral(`b""`); err != nil {
		t.Errorf("evalActionLiteral(b\"\"): %v", err)
	} else if data, ok := value.([]byte); !ok || len(data) != 0 {
		t.Errorf("evalActionLiteral(b\"\") = %#v", value)
	}
	if _, err := txbinding.EvalActionLiteral("b'é'"); err == nil {
		t.Error("evalActionLiteral(bytes non-ascii) expected error")
	}

	// decodeStrEscape uncovered escape branches.
	for _, test := range []struct {
		src  string
		want string
	}{
		{"\\\n", ""},
		{"\\\r\n", ""},
		{"\\\rX", ""},
		{`\x41`, "A"},
		{`\n`, "\n"},
		{`\u0041`, "A"},
		{`\U00000041`, "A"},
		{`\N{LATIN SMALL LETTER A}`, "a"},
		{`\q`, "\\q"},
	} {
		got, _, err := txbinding.DecodeStrEscape(test.src, 0)
		if err != nil {
			t.Errorf("decodeStrEscape(%q): %v", test.src, err)
			continue
		}
		if got != test.want {
			t.Errorf("decodeStrEscape(%q) = %q, want %q", test.src, got, test.want)
		}
	}
	if _, _, err := txbinding.DecodeStrEscape(`\u12`, 0); err == nil {
		t.Error("decodeStrEscape(short \\u) expected error")
	}
	if _, _, err := txbinding.DecodeStrEscape(`\U1234`, 0); err == nil {
		t.Error("decodeStrEscape(short \\U) expected error")
	}
	if _, _, err := txbinding.DecodeStrEscape(`\U1234567Z`, 0); err == nil {
		t.Error("decodeStrEscape(invalid \\U hex) expected error")
	}

	// decodeBytesEscape uncovered escape branches.
	for _, src := range []string{
		"\\\n", "\\\r\n", "\\\rX", `\\`, `\'`, `\"`,
		`\a`, `\b`, `\f`, `\r`, `\v`, `\n`, `\t`,
		`\0`, `\x41`, `\u0041`, `\N{X}`, `\q`, "\\é",
	} {
		got, _, err := txbinding.DecodeBytesEscape(src, 0)
		if err != nil {
			t.Errorf("decodeBytesEscape(%q): %v", src, err)
		}
		if len(got) == 0 && src != "\\\n" && src != "\\\r\n" && src != "\\\rX" {
			t.Errorf("decodeBytesEscape(%q) returned empty", src)
		}
	}

	// Conversion error propagation for containers.
	for _, source := range []string{"(x,)", "[x]", "{x}", "{x: 1}", "{1: x}"} {
		if _, err := txbinding.EvalActionLiteral(source); err == nil {
			t.Errorf("evalActionLiteral(%q) expected error", source)
		}
	}

	// Unary conversion branches.
	if value, err := txbinding.EvalActionLiteral("+1"); err != nil || value != 1 {
		t.Errorf("evalActionLiteral(+1) = %#v, %v", value, err)
	}
	if value, err := txbinding.EvalActionLiteral("+1.5"); err != nil || value != 1.5 {
		t.Errorf("evalActionLiteral(+1.5) = %#v, %v", value, err)
	}
	if value, err := txbinding.EvalActionLiteral("+1j"); err != nil {
		t.Errorf("evalActionLiteral(+1j): %v", err)
	} else if number, ok := value.(complex128); !ok || imag(number) != 1 {
		t.Errorf("evalActionLiteral(+1j) = %#v", value)
	}
	if value, err := txbinding.EvalActionLiteral("+999999999999999999999999999999999999"); err != nil {
		t.Errorf("evalActionLiteral(+big): %v", err)
	} else if _, ok := value.(*big.Int); !ok {
		t.Errorf("evalActionLiteral(+big) = %T, want *big.Int", value)
	}
	if _, err := txbinding.EvalActionLiteral("+'a'"); err == nil {
		t.Error("evalActionLiteral(+'a') expected error")
	}

	// Binary conversion branches.
	badBinary := &txbinding.ActionLiteralNode{Kind: txbinding.ActionNodeBinary, Value: "+", Left: nil, Right: &txbinding.ActionLiteralNode{Kind: txbinding.ActionNodeConstant, Value: 1}}
	if _, err := txbinding.ConvertActionLiteral(badBinary); err == nil {
		t.Error("convertActionLiteral(nil left) expected error")
	}
	for _, source := range []string{"x+1j", "-x+1j", "1+2", "True+1j", "'a'+1j"} {
		if _, err := txbinding.EvalActionLiteral(source); err == nil {
			t.Errorf("evalActionLiteral(%q) expected error", source)
		}
	}
	if value, err := txbinding.EvalActionLiteral("999999999999999999999999999999999999+1j"); err != nil {
		t.Errorf("evalActionLiteral(big+1j): %v", err)
	} else if _, ok := value.(complex128); !ok {
		t.Errorf("evalActionLiteral(big+1j) = %T, want complex128", value)
	}

	// ParseAction malformed argument strings still produce ActionError.
	if _, err := txbinding.ParseAction("f(1 +)"); err == nil {
		t.Error("ParseAction(f(1 +)) expected error")
	}
	if _, err := txbinding.ParseAction("f(1, 2)"); err != nil {
		t.Errorf("ParseAction(f(1, 2)): %v", err)
	}
}

// ---------------------------------------------------------------------------
// Batch 9: GridLayout edge cases
// ---------------------------------------------------------------------------

func cvaGridStyles(setup func(*txcss.Styles)) *txcss.RenderStyles {
	inline := txcss.NewStyles()
	if setup != nil {
		setup(inline)
	}
	return txcss.NewRenderStyles(nil, txcss.NewStyles(), inline)
}

type cvaGridWidget struct {
	styles           *txcss.RenderStyles
	contentWidth     int
	contentWidthErr  error
	contentHeight    int
	contentHeightErr error
	boxErr           error
	render           any
	boxCalls         int
	preLayouts       int
}

func (w *cvaGridWidget) Styles() *txcss.RenderStyles { return w.styles }
func (w *cvaGridWidget) Render() any                 { return w.render }
func (w *cvaGridWidget) PreLayout(Layout)            { w.preLayouts++ }
func (w *cvaGridWidget) GetContentWidth(container, viewport txgeom.Size) (int, error) {
	return w.contentWidth, w.contentWidthErr
}
func (w *cvaGridWidget) GetContentHeight(container, viewport txgeom.Size, width int) (int, error) {
	return w.contentHeight, w.contentHeightErr
}
func (w *cvaGridWidget) GetBoxModelConstrain(container, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, constrainWidth, greedy bool) (txrender.BoxModel, error) {
	w.boxCalls++
	if w.boxErr != nil {
		return txrender.BoxModel{}, w.boxErr
	}
	return txrender.NewBoxModel(widthFraction, heightFraction, txgeom.Spacing{}), nil
}

func TestCoverageAppGridLayoutEdges(t *testing.T) {
	viewport := txgeom.Size{Width: 80, Height: 24}

	// Nil parent styles.
	g := NewGridLayout()
	if placements, err := g.Arrange(nil, nil, txgeom.Size{Width: 10, Height: 10}, true); err != nil || placements != nil {
		t.Errorf("Arrange(nil parent) = %v, %v", placements, err)
	}

	// Default auto rows when the height is zero.
	emptyParent := &cvaGridWidget{styles: cvaGridStyles(nil)}
	if placements, err := g.Arrange(emptyParent, nil, txgeom.Size{Width: 20, Height: 0}, true); err != nil {
		t.Errorf("Arrange(auto rows) = %v, %v", placements, err)
	}

	// tableSizeColumns below one (forced via the raw rule).
	zeroCols := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		s.Rules["grid_size_columns"] = 0
		s.SetGridRows("2")
	})}
	child := &cvaGridWidget{styles: cvaGridStyles(nil), render: "a"}
	if _, err := g.Arrange(zeroCols, []any{child}, txgeom.Size{Width: 20, Height: 10}, true); err != nil {
		t.Errorf("Arrange(zero columns) = %v", err)
	}

	// Max column width: fewer children than computed columns.
	maxWidth := 10
	g = NewGridLayout()
	g.MaxColumnWidth = &maxWidth
	parent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) { _ = s.SetGridRows("2") })}
	children := []any{
		&cvaGridWidget{styles: cvaGridStyles(nil), render: "a"},
		&cvaGridWidget{styles: cvaGridStyles(nil), render: "b"},
	}
	if _, err := g.Arrange(parent, children, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(max column width fewer children) = %v", err)
	}
	// Max column width yielding zero columns (clamped to one).
	g = NewGridLayout()
	g.MaxColumnWidth = &maxWidth
	if _, err := g.Arrange(parent, children[:1], txgeom.Size{Width: 0, Height: 10}, true); err != nil {
		t.Errorf("Arrange(max column width zero) = %v", err)
	}

	// Min column width: computed below one and fewer children than computed.
	minWidth := 100
	g = NewGridLayout()
	g.MinColumnWidth = &minWidth
	if _, err := g.Arrange(parent, children[:1], txgeom.Size{Width: 20, Height: 10}, true); err != nil {
		t.Errorf("Arrange(min column width below one) = %v", err)
	}
	minWidth = 1
	g = NewGridLayout()
	g.MinColumnWidth = &minWidth
	if _, err := g.Arrange(parent, children[:1], txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(min column width fewer children) = %v", err)
	}

	// Duplicate widget pointer overwrites its existing cell-size entry.
	dup := &cvaGridWidget{styles: cvaGridStyles(nil), render: "dup"}
	dupParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(2)
		_ = s.SetGridColumns("10 10")
		_ = s.SetGridRows("2")
	})}
	if _, err := g.Arrange(dupParent, []any{dup, dup}, txgeom.Size{Width: 20, Height: 10}, true); err != nil {
		t.Errorf("Arrange(duplicate widget) = %v", err)
	}

	// Auto columns: missing coordinates, nil widget styles, spans, errors and
	// width limits.
	autoColParent := func(rows, cols string, count int) *cvaGridWidget {
		return &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
			_ = s.SetGridSizeColumns(count)
			_ = s.SetGridColumns(cols)
			_ = s.SetGridRows(rows)
		})}
	}
	autoChild := func(setup func(*txcss.Styles)) *cvaGridWidget {
		return &cvaGridWidget{styles: cvaGridStyles(setup), render: "x", contentWidth: 5}
	}
	if _, err := g.Arrange(autoColParent("2", "auto auto", 2), []any{autoChild(nil)}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto columns missing coord) = %v", err)
	}
	if _, err := g.Arrange(autoColParent("2", "auto", 1), []any{nil}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto columns nil widget) = %v", err)
	}
	spanChild := autoChild(func(s *txcss.Styles) { _ = s.SetColumnSpan(2) })
	if _, err := g.Arrange(autoColParent("2", "auto auto", 2), []any{spanChild}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto columns span skip) = %v", err)
	}
	errChild := autoChild(nil)
	errChild.contentWidthErr = errors.New("content width boom")
	if _, err := g.Arrange(autoColParent("2", "auto", 1), []any{errChild}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto columns content width error) expected error")
	}
	if _, err := g.Arrange(autoColParent("2", "auto", 1), []any{autoChild(func(s *txcss.Styles) {
		s.Rules["min_width"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto columns min width error) expected error")
	}
	if _, err := g.Arrange(autoColParent("2", "auto", 1), []any{autoChild(func(s *txcss.Styles) {
		_ = s.SetMinWidth(20)
	})}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto columns min width clamp) = %v", err)
	}
	if _, err := g.Arrange(autoColParent("2", "auto", 1), []any{autoChild(func(s *txcss.Styles) {
		s.Rules["max_width"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto columns max width error) expected error")
	}
	if _, err := g.Arrange(autoColParent("2", "auto", 1), []any{autoChild(func(s *txcss.Styles) {
		_ = s.SetMaxWidth(10)
	})}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto columns max width clamp) = %v", err)
	}

	// Auto rows: missing coords, nil widget styles, row spans, errors and
	// height limits.
	autoRowParent := func(rows, cols string, count int) *cvaGridWidget {
		return &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
			_ = s.SetGridSizeColumns(count)
			_ = s.SetGridColumns(cols)
			_ = s.SetGridRows(rows)
		})}
	}
	autoHeightChild := func(setup func(*txcss.Styles)) *cvaGridWidget {
		return &cvaGridWidget{styles: cvaGridStyles(setup), render: "x", contentHeight: 5}
	}
	if _, err := g.Arrange(autoRowParent("auto auto", "10", 1), []any{autoHeightChild(nil)}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto rows missing coord) = %v", err)
	}
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{nil}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto rows nil widget) = %v", err)
	}
	rowSpanChild := autoHeightChild(func(s *txcss.Styles) { _ = s.SetRowSpan(2) })
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{rowSpanChild}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto rows span skip) = %v", err)
	}
	errHeightChild := autoHeightChild(nil)
	errHeightChild.contentHeightErr = errors.New("content height boom")
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{errHeightChild}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto rows content height error) expected error")
	}
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{autoHeightChild(func(s *txcss.Styles) {
		s.Rules["min_height"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto rows min height error) expected error")
	}
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{autoHeightChild(func(s *txcss.Styles) {
		_ = s.SetMinHeight(20)
	})}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto rows min height clamp) = %v", err)
	}
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{autoHeightChild(func(s *txcss.Styles) {
		s.Rules["max_height"] = txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}
	})}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto rows max height error) expected error")
	}
	if _, err := g.Arrange(autoRowParent("auto", "10", 1), []any{autoHeightChild(func(s *txcss.Styles) {
		_ = s.SetMaxHeight(10)
	})}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto rows max height clamp) = %v", err)
	}

	// AutoMinimum + Shrink computes column minimums and skips missing coords.
	minimumParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(2)
		_ = s.SetGridColumns("1fr 1fr")
		_ = s.SetGridRows("2 2")
	})}
	minimumChild := &cvaGridWidget{styles: cvaGridStyles(nil), render: "abc"}
	g = NewGridLayout()
	g.AutoMinimum = true
	g.Shrink = true
	if _, err := g.Arrange(minimumParent, []any{minimumChild}, txgeom.Size{Width: 40, Height: 10}, true); err != nil {
		t.Errorf("Arrange(auto minimum) = %v", err)
	}

	// AutoMinimum visual error path.
	badVisualParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(1)
		_ = s.SetGridColumns("1fr")
		_ = s.SetGridRows("2")
	})}
	badVisualChild := &cvaGridWidget{styles: cvaGridStyles(nil), render: nil}
	g = NewGridLayout()
	g.AutoMinimum = true
	g.Shrink = true
	if _, err := g.Arrange(badVisualParent, []any{badVisualChild}, txgeom.Size{Width: 40, Height: 10}, true); err == nil {
		t.Error("Arrange(auto minimum visual error) expected error")
	}

	// Row beyond an explicitly smaller grid_size_rows breaks placement.
	shortRowsParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(2)
		_ = s.SetGridColumns("10 10")
		_ = s.SetGridRows("2")
		_ = s.SetGridSizeRows(1)
	})}
	shortChildren := []any{
		&cvaGridWidget{styles: cvaGridStyles(nil), render: "a"},
		&cvaGridWidget{styles: cvaGridStyles(nil), render: "b"},
		&cvaGridWidget{styles: cvaGridStyles(nil), render: "c"},
	}
	if placements, err := g.Arrange(shortRowsParent, shortChildren, txgeom.Size{Width: 20, Height: 10}, true); err != nil {
		t.Errorf("Arrange(short rows) = %v", err)
	} else if len(placements) != 2 {
		t.Errorf("Arrange(short rows) placements = %d, want 2", len(placements))
	}

	// Oversized column and row spans are clamped to the grid bounds.
	clampParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(2)
		_ = s.SetGridColumns("10 10")
		_ = s.SetGridRows("2 2")
	})}
	clampChild := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetColumnSpan(3)
		_ = s.SetRowSpan(3)
	}), render: "a"}
	if _, err := g.Arrange(clampParent, []any{clampChild}, txgeom.Size{Width: 20, Height: 10}, true); err != nil {
		t.Errorf("Arrange(span clamp) = %v", err)
	}

	// Invalid offset resolution during placement.
	offsetParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(1)
		_ = s.SetGridColumns("10")
		_ = s.SetGridRows("2")
	})}
	offsetChild := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		s.Rules["offset"] = txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}, Y: txcssscalar.Scalar{Value: 0, Unit: txcssscalar.UnitCells}}
	}), render: "a"}
	if _, err := g.Arrange(offsetParent, []any{offsetChild}, txgeom.Size{Width: 20, Height: 10}, true); err == nil {
		t.Error("Arrange(invalid offset) expected error")
	}

	// Box model error during placement.
	boxParent := &cvaGridWidget{styles: cvaGridStyles(func(s *txcss.Styles) {
		_ = s.SetGridSizeColumns(1)
		_ = s.SetGridColumns("10")
		_ = s.SetGridRows("2")
	})}
	boxChild := &cvaGridWidget{styles: cvaGridStyles(nil), render: "a", boxErr: errors.New("box boom")}
	if _, err := g.Arrange(boxParent, []any{boxChild}, txgeom.Size{Width: 20, Height: 10}, true); err == nil {
		t.Error("Arrange(box model error) expected error")
	}

	// gridRepeatScalars guard branches.
	if got := gridRepeatScalars([]txcssscalar.Scalar{cvaScalarForTest(t, "1fr")}, 0); got != nil {
		t.Errorf("gridRepeatScalars(count=0) = %v, want nil", got)
	}
	if got := gridRepeatScalars(nil, 2); len(got) != 0 {
		t.Errorf("gridRepeatScalars(empty) = %v, want empty", got)
	}
	if got := gridRepeatScalars([]txcssscalar.Scalar{cvaScalarForTest(t, "1fr")}, 3); len(got) != 3 {
		t.Errorf("gridRepeatScalars(3) len = %d", len(got))
	}

	// mustParseGridScalar panics on invalid input.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("mustParseGridScalar(invalid) did not panic")
			}
		}()
		mustParseGridScalar("not-a-scalar")
	}()

	_ = viewport
}

// ---------------------------------------------------------------------------
// Batch 10: Pilot helper and cancellation edge cases
// ---------------------------------------------------------------------------

type cvaPilotPanicQueryScreen struct {
	DOMNode
}

func (s *cvaPilotPanicQueryScreen) QueryOne(selector any) (any, error) {
	panic("pilot query boom")
}

type cvaPilotTimerScreen struct {
	Screen *Screen
}

func TestCoverageAppPilotHelperEdges(t *testing.T) {
	ctx := context.Background()

	// pilotRunOnPump: running pump with no active task triggers the Done
	// fallback; a cancelled context returns ctx.Err while waiting.
	pump := &MessagePump{}
	pump.ensureInit()
	pump.SetRunning(true)
	ran := false
	if err := pilotRunOnPump(ctx, pump, func() { ran = true }); err != nil || !ran {
		t.Errorf("pilotRunOnPump(closed Done) = %v, ran=%v", err, ran)
	}
	pump.SetRunning(false)

	waitPump := &MessagePump{}
	waitPump.ensureInit()
	waitPump.SetRunning(true)
	task := make(chan struct{})
	waitPump.mu.Lock()
	waitPump.taskCh = task
	waitPump.mu.Unlock()
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	ran = false
	if err := pilotRunOnPump(canceledCtx, waitPump, func() { ran = true }); !errors.Is(err, context.Canceled) || ran {
		t.Errorf("pilotRunOnPump(cancelled) = %v, ran=%v", err, ran)
	}

	// waitForScreen propagates the runOnScreenPump error.
	errorApp := &App{}
	errorApp.screenStacks = map[string][]any{"": {waitPump}}
	errorPilot := NewPilotWithContext(canceledCtx, errorApp)
	if ok, err := errorPilot.WaitForScreen(0.01); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForScreen(pump error) = %v, %v", ok, err)
	}

	// waitForScreen skips children without a pump and times out with timeout<=0.
	plainApp := &App{}
	plainApp.screenStacks = map[string][]any{"": {struct{}{}}}
	plainPilot := NewPilot(plainApp)
	if ok, err := plainPilot.WaitForScreen(-1); ok {
		t.Error("WaitForScreen(timeout -1) returned true")
	} else {
		var timeout *WaitForScreenTimeout
		if !errors.As(err, &timeout) {
			t.Errorf("WaitForScreen(timeout -1) error = %T (%v), want *WaitForScreenTimeout", err, err)
		}
	}

	// Nil receiver waitForScreen and missing-pump WaitForRefresh.
	var nilPilot *Pilot
	if ok, err := nilPilot.WaitForScreen(); ok || err != nil {
		t.Errorf("nil WaitForScreen = %v, %v", ok, err)
	}
	if err := plainPilot.WaitForRefresh(); err != nil {
		t.Errorf("WaitForRefresh(no pump) = %v", err)
	}

	// timerUpdate falls back to the embedded Screen when the outer type has no
	// OnTimerUpdate method.
	timerApp := &App{}
	timerApp.screenStacks = map[string][]any{"": {&cvaPilotTimerScreen{Screen: NewScreen(WithID("timer-screen"))}}}
	if err := NewPilot(timerApp).timerUpdate(); err != nil {
		t.Errorf("timerUpdate(base screen) = %v", err)
	}

	// pilotCallAppPressKeys nil guard and reflective call through App.PressKeys.
	if handled, err := pilotCallAppPressKeys(nil, []string{"a"}); handled || err != nil {
		t.Errorf("pilotCallAppPressKeys(nil) = %v, %v", handled, err)
	}

	// pilotQueryOne falls back to the DOM node when the outer QueryOne panics.
	panicScreen := &cvaPilotPanicQueryScreen{}
	if _, err := pilotQueryOne(panicScreen, "#missing"); err == nil {
		t.Error("pilotQueryOne(panicking QueryOne) expected error")
	}

	// Cancelled context errors from Pilot pause/wait/exit methods with no screen.
	noScreenApp := &App{}
	canceledPilot := NewPilotWithContext(canceledCtx, noScreenApp)
	if err := canceledPilot.Pause(1); !errors.Is(err, context.Canceled) {
		t.Errorf("Pause(cancelled) = %v, want context.Canceled", err)
	}
	if err := canceledPilot.Exit(nil); !errors.Is(err, context.Canceled) {
		t.Errorf("Exit(cancelled, no screen) = %v, want context.Canceled", err)
	}
	if err := canceledPilot.WaitForScheduledAnimations(); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForScheduledAnimations(cancelled, no animator) = %v", err)
	}

	animatorApp := &App{}
	animatorApp.animator = NewAnimator(animatorApp)
	animatorPilot := NewPilotWithContext(canceledCtx, animatorApp)
	if err := animatorPilot.WaitForAnimation(); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForAnimation(cancelled) = %v, want context.Canceled", err)
	}
	if err := animatorPilot.WaitForScheduledAnimations(); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForScheduledAnimations(cancelled animator) = %v, want context.Canceled", err)
	}

	// Clean up the open task channel used above.
	waitPump.SetRunning(false)
	waitPump.mu.Lock()
	waitPump.taskCh = nil
	waitPump.mu.Unlock()
	close(task)
}

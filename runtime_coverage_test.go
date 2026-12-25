package textual

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	txansi "github.com/chhongzh/go-textualize/ansi"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// App options, accessors and logging helpers
// ---------------------------------------------------------------------------

func TestRuntimeAppOptionsAndAccessors(t *testing.T) {
	composed := false
	app := &App{}
	app.Init(app,
		WithAppTitle("Runtime"),
		WithAppSubTitle("sub"),
		WithAppCSS("Screen { background: red; }"),
		WithAppDefaultCSS("Screen { color: blue; }"),
		WithAppCSSPaths("first.tcss", "second.tcss"),
		WithAppWatchCSS(true),
		WithAppAnsiColor(false),
		WithAppDefaultMode("custom"),
		WithAppEnableCommandPalette(true),
		WithAppCommandPaletteBinding("ctrl+p"),
		WithAppCommandPaletteDisplay("Palette"),
		WithAppNotificationTimeout(2.5),
		WithAppCompose(func() []any { composed = true; return nil }),
		WithAppAutoFocus("#focused"),
		WithAppAllowSelect(false),
		WithAppEscapeToMinimize(false),
		WithAppInlinePadding(2),
		WithAppCloseTimeout(0.25),
		WithAppTooltipDelay(1.25),
		WithAppBindingGroupTitle("Group"),
		WithAppSuspendedScreenClass("suspended"),
		WithAppClickChainTimeThreshold(0.75),
		WithAppAnimationLevel(txcontracts.AnimationLevelBasic),
		WithAppBreakpoints(
			[]appBreakpoint{{Minimum: 100, Class: "wide"}},
			[]appBreakpoint{{Minimum: 10, Class: "short"}},
		),
		WithAppDriverClass(nil),
	)

	if got := app.Title(); got != "Runtime" {
		t.Errorf("Title = %q, want Runtime", got)
	}
	if got := app.SubTitle(); got != "sub" {
		t.Errorf("SubTitle = %q, want sub", got)
	}
	if got := app.AutoFocus(); got != "#focused" {
		t.Errorf("AutoFocus = %q", got)
	}
	if app.AllowSelect() {
		t.Error("AllowSelect = true, want false")
	}
	if got := app.InlinePadding(); got != 2 {
		t.Errorf("InlinePadding = %d, want 2", got)
	}
	if timeout := app.CloseTimeout(); timeout == nil || *timeout != 0.25 {
		t.Errorf("CloseTimeout = %v, want 0.25", timeout)
	}
	if got := app.TooltipDelay(); got != 1.25 {
		t.Errorf("TooltipDelay = %v, want 1.25", got)
	}
	if got := app.BindingGroupTitle(); got != "Group" {
		t.Errorf("BindingGroupTitle = %q", got)
	}
	if got := app.SuspendedScreenClass(); got != "suspended" {
		t.Errorf("SuspendedScreenClass = %q", got)
	}
	if got := app.ClickChainTimeThreshold(); got != 0.75 {
		t.Errorf("ClickChainTimeThreshold = %v, want 0.75", got)
	}
	if app.EscapeToMinimize() {
		t.Error("EscapeToMinimize = true, want false")
	}
	if got := app.NotificationTimeout(); got != 2.5 {
		t.Errorf("NotificationTimeout = %v, want 2.5", got)
	}
	if got := app.AnimationLevel(); got != txcontracts.AnimationLevelBasic {
		t.Errorf("AnimationLevel = %v, want basic", got)
	}
	if got := app.InlineCSS(); got != "Screen { background: red; }" {
		t.Errorf("InlineCSS = %q", got)
	}
	if paths := app.CSSPaths(); len(paths) != 2 {
		t.Errorf("CSSPaths = %v, want 2 entries", paths)
	}
	if bps := app.HorizontalBreakpoints(); len(bps) != 1 || bps[0].Dimension != 100 || bps[0].ClassName != "wide" {
		t.Errorf("HorizontalBreakpoints = %+v", bps)
	}
	if bps := app.VerticalBreakpoints(); len(bps) != 1 || bps[0].Dimension != 10 || bps[0].ClassName != "short" {
		t.Errorf("VerticalBreakpoints = %+v", bps)
	}
	if app.IsHeadless() || app.IsInline() || app.IsWeb() {
		t.Error("app without a running driver should not report a driver mode")
	}
	if !app.IsAttached() || !app.IsDOMRoot() {
		t.Error("IsAttached/IsDOMRoot should be true")
	}
	if app.Clipboard() != "" {
		t.Errorf("Clipboard = %q, want empty", app.Clipboard())
	}
	if app.Children() != nil {
		t.Errorf("Children = %v before screens exist, want nil", app.Children())
	}

	// Defaults for options not supplied.
	defaults := &App{}
	defaults.Init(defaults)
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"AutoFocus", defaults.AutoFocus(), "*"},
		{"AllowInMaximizedView", defaults.AllowInMaximizedView(), "Footer"},
		{"NotificationTimeout", defaults.NotificationTimeout(), 5.0},
		{"TooltipDelay", defaults.TooltipDelay(), 0.5},
		{"ClickChainTimeThreshold", defaults.ClickChainTimeThreshold(), 0.5},
		{"PauseGCOnScroll", defaults.PauseGCOnScroll(), false},
		{"EnableSelectAutoScroll", defaults.EnableSelectAutoScroll(), true},
		{"SelectAutoScrollLines", defaults.SelectAutoScrollLines(), 3},
		{"SelectAutoScrollSpeed", defaults.SelectAutoScrollSpeed(), 60.0},
		{"InlinePadding", defaults.InlinePadding(), 1},
		{"EscapeToMinimize", defaults.EscapeToMinimize(), true},
		{"AllowSelect", defaults.AllowSelect(), true},
		{"BindingGroupTitle", defaults.BindingGroupTitle(), ""},
		{"SuspendedScreenClass", defaults.SuspendedScreenClass(), ""},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("default %s = %v, want %v", check.name, check.got, check.want)
		}
	}
	if timeout := defaults.CloseTimeout(); timeout == nil || *timeout != 5.0 {
		t.Errorf("default CloseTimeout = %v, want 5", timeout)
	}

	// Negative close timeout means no timeout.
	noTimeout := &App{}
	noTimeout.Init(noTimeout, WithAppCloseTimeout(-1))
	if timeout := noTimeout.CloseTimeout(); timeout != nil {
		t.Errorf("negative CloseTimeout = %v, want nil", timeout)
	}

	// Compose option is used by collectCompose.
	if widgets, err := app.collectCompose(); err != nil || len(widgets) != 0 || !composed {
		t.Errorf("collectCompose = %v, %v (composed %v)", widgets, err, composed)
	}

	// Reactive accessors and setters.
	if app.TitleReactive() == nil || app.SubTitleReactive() == nil || app.AppFocusReactive() == nil || app.ThemeReactive() == nil {
		t.Fatal("reactive accessors returned nil")
	}
	if err := app.SetTitle("New"); err != nil || app.Title() != "New" {
		t.Errorf("SetTitle = %v, Title = %q", err, app.Title())
	}
	if err := app.SetSubTitle(nil); err != nil || app.SubTitle() != "None" {
		t.Errorf("SetSubTitle(nil) = %v, SubTitle = %q", err, app.SubTitle())
	}
	if err := app.SetAppFocus(false); err != nil || app.AppFocus() {
		t.Errorf("SetAppFocus = %v, AppFocus = %v", err, app.AppFocus())
	}
	if err := app.SetTheme(DefaultTheme); err != nil {
		t.Errorf("SetTheme: %v", err)
	}
	if app.AnsiThemeDark() == nil || app.AnsiThemeLight() == nil || app.ANSITheme() == nil {
		t.Error("ANSI theme accessors returned nil")
	}
	if err := app.SetAnsiThemeDark(txansi.Monokai); err != nil {
		t.Errorf("SetAnsiThemeDark: %v", err)
	}
	if err := app.SetAnsiThemeLight(txansi.Alabaster); err != nil {
		t.Errorf("SetAnsiThemeLight: %v", err)
	}
	ansi := true
	if err := app.SetAnsiColor(&ansi); err != nil {
		t.Errorf("SetAnsiColor: %v", err)
	}
	app.watchAnsiColor(&ansi)
	app.watchAnsiColor(nil)
	app.watchAnsiThemeDark(txansi.Monokai)
	app.watchAnsiThemeLight(txansi.Alabaster)
	if !app.NativeANSIColor() {
		t.Error("NativeANSIColor should be true after SetAnsiColor(true)")
	}
	if app.NoColor() {
		t.Error("NoColor initially true")
	}
	app.SetNoColor(true)
	app.SetNoColor(true)
	if !app.NoColor() {
		t.Error("NoColor not set")
	}
	app.SetNoColor(false)

	// Misc accessors.
	app.SetDisableTooltips(true)
	app.SetDisableNotifications(true)
	if !app.DisableTooltips() || !app.DisableNotifications() {
		t.Error("disable flags not set")
	}
	app.SetPreviousInlineHeight(7)
	if height := app.PreviousInlineHeight(); height == nil || *height != 7 {
		t.Errorf("PreviousInlineHeight = %v, want 7", height)
	}
	app.SetDOMReady()
	if !app.DOMReady() || app.BatchCount() != 0 {
		t.Errorf("DOMReady/BatchCount = %v/%d", app.DOMReady(), app.BatchCount())
	}
	if content := app.FormatTitle("Hello", "World"); content == nil || !strings.Contains(content.Plain(), "Hello") || !strings.Contains(content.Plain(), "World") {
		t.Errorf("FormatTitle = %v", content)
	}
	if content := app.FormatTitle("Only", ""); content == nil || content.Plain() != "Only" {
		t.Errorf("FormatTitle(no subtitle) = %v", content)
	}
	if _, err := app.GetScreenStack("missing-mode"); err == nil {
		t.Error("GetScreenStack(missing-mode) should error")
	}
	if _, err := app.ScreenNode(); err == nil {
		t.Error("ScreenNode without screens should error")
	}
	if app.Screen() != nil || app.DefaultScreen() != nil {
		t.Error("Screen/DefaultScreen should be nil before running")
	}
	app.HandleBindingsClash(nil, nil)
	app.SetPointerShape("default")
	_ = app.ErrorConsole()
}

// ---------------------------------------------------------------------------
// Logger helpers
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Driver helpers
// ---------------------------------------------------------------------------

func TestRuntimeBaseDriverHelpers(t *testing.T) {
	app := &App{}
	app.Init(app)
	size := txgeom.Size{Width: 80, Height: 24}
	driver := NewDriver(app,
		WithDriverDebug(true),
		WithDriverMouse(false),
		WithDriverSizeValue(&size),
	)
	if driver.App() != app {
		t.Error("Driver.App mismatch")
	}
	if !driver.Debug() || driver.Mouse() {
		t.Errorf("Debug/Mouse = %v/%v, want true/false", driver.Debug(), driver.Mouse())
	}
	if got := driver.Size(); got == nil || *got != size {
		t.Errorf("Size = %v, want %v", got, size)
	}
	newSize := txgeom.Size{Width: 40, Height: 10}
	driver.SetSize(&newSize)
	newSize.Width = 1
	if got := driver.Size(); got == nil || got.Width != 40 || got.Height != 10 {
		t.Errorf("SetSize did not copy size: %v", got)
	}
	driver.SetSize(nil)
	if driver.Size() != nil {
		t.Error("SetSize(nil) should clear size")
	}
	if driver.CursorOrigin() != nil {
		t.Error("CursorOrigin initially non-nil")
	}
	origin := txgeom.Offset{X: 2, Y: 3}
	driver.SetCursorOrigin(&origin)
	origin.X = 99
	if got := driver.CursorOrigin(); got == nil || *got != (txgeom.Offset{X: 2, Y: 3}) {
		t.Errorf("CursorOrigin = %v", got)
	}
	driver.SetCursorOrigin(nil)
	if driver.CursorOrigin() != nil {
		t.Error("SetCursorOrigin(nil) should clear origin")
	}
	if !driver.AutoRestart() {
		t.Error("AutoRestart default should be true")
	}
	driver.SetAutoRestart(false)
	if driver.AutoRestart() {
		t.Error("SetAutoRestart(false) ignored")
	}
	driver.SetAutoRestart(true)
	restore := driver.NoAutomaticRestart()
	if driver.AutoRestart() {
		t.Error("NoAutomaticRestart did not disable auto restart")
	}
	restore()
	if !driver.AutoRestart() {
		t.Error("NoAutomaticRestart restore did not re-enable auto restart")
	}
	restore() // idempotent

	inside := false
	driver.WithNoAutomaticRestart(func() { inside = !driver.AutoRestart() })
	if !inside || !driver.AutoRestart() {
		t.Errorf("WithNoAutomaticRestart inside=%v after=%v", inside, driver.AutoRestart())
	}
	if driver.IsHeadless() || driver.IsInline() || driver.IsWeb() || driver.CanSuspend() {
		t.Error("base driver mode predicates should be false")
	}
	driver.Write("x")
	driver.Flush()
	driver.StartApplicationMode()
	driver.DisableInput()
	driver.StopApplicationMode()
	driver.SuspendApplicationMode()
	driver.ResumeApplicationMode()
	driver.Close()

	var nilDriver *BaseDriver
	if nilDriver.App() != nil || nilDriver.Debug() || !nilDriver.Mouse() || nilDriver.Size() != nil || nilDriver.CursorOrigin() != nil {
		t.Error("nil driver accessors returned unexpected values")
	}
	if nilDriver.AutoRestart() {
		t.Error("nil driver AutoRestart should be false")
	}
	nilDriver.SetSize(&size)
	nilDriver.SetCursorOrigin(&origin)
	nilDriver.SetAutoRestart(false)
	if restore := nilDriver.NoAutomaticRestart(); restore != nil {
		restore()
	}

	cfg := DefaultDriverConfig()
	if cfg.Debug || !cfg.Mouse || cfg.Size != nil {
		t.Errorf("DefaultDriverConfig = %+v", cfg)
	}
	withSize := NewDriver(app, WithDriverSize(30, 12))
	if got := withSize.Size(); got == nil || *got != (txgeom.Size{Width: 30, Height: 12}) {
		t.Errorf("WithDriverSize = %v", got)
	}
	signal := NewDriverSignalResume()
	if signal == nil {
		t.Error("NewDriverSignalResume returned nil")
	}
	if err := driverErrorf("boom %d", 7); err == nil || !strings.Contains(err.Error(), "boom 7") {
		t.Errorf("driverErrorf = %v", err)
	}
}

type roFailingWriter struct{}

func (roFailingWriter) Write(p []byte) (int, error) { return 0, errors.New("write failed") }

func TestRuntimeDriverSharedHelpers(t *testing.T) {
	if osName() != runtime.GOOS {
		t.Errorf("osName = %q, want %q", osName(), runtime.GOOS)
	}
	t.Setenv("RO_TEXTUAL_ENV_INT", " 42 ")
	if value, ok := driverEnvInt("RO_TEXTUAL_ENV_INT"); !ok || value != 42 {
		t.Errorf("driverEnvInt = %d, %v; want 42, true", value, ok)
	}
	t.Setenv("RO_TEXTUAL_ENV_INT", "not-a-number")
	if _, ok := driverEnvInt("RO_TEXTUAL_ENV_INT"); ok {
		t.Error("driverEnvInt parsed invalid value")
	}
	t.Setenv("RO_TEXTUAL_ENV_INT", "7")
	if value, ok := driverEnvInt("RO_TEXTUAL_ENV_INT"); !ok || value != 7 {
		t.Errorf("driverEnvInt(7) = %d, %v", value, ok)
	}

	t.Setenv("COLUMNS", "120")
	t.Setenv("LINES", "40")
	if size := detectTerminalSize(-1); size != (txgeom.Size{Width: 120, Height: 40}) {
		t.Errorf("detectTerminalSize env = %v", size)
	}
	if size := driverTerminalSize(-1); size != (txgeom.Size{Width: 120, Height: 40}) {
		t.Errorf("driverTerminalSize env = %v", size)
	}
	t.Setenv("COLUMNS", "bad")
	t.Setenv("LINES", "bad")
	fallback := detectTerminalSize(-1)
	if fallback.Width <= 0 || fallback.Height <= 0 {
		t.Errorf("detectTerminalSize fallback = %v", fallback)
	}

	driverSleep(0)
	driverSleep(-1)

	var written []string
	writeMouseSupport(func(text string) { written = append(written, text) }, true)
	if len(written) != 4 || !strings.HasSuffix(written[0], "h") {
		t.Errorf("writeMouseSupport(enable) = %v", written)
	}
	written = nil
	writeMouseSupport(func(text string) { written = append(written, text) }, false)
	if len(written) != 4 || !strings.HasSuffix(written[0], "l") {
		t.Errorf("writeMouseSupport(disable) = %v", written)
	}

	var buffer bytes.Buffer
	if err := writeString(&buffer, "hello"); err != nil || buffer.String() != "hello" {
		t.Errorf("writeString = %q, %v", buffer.String(), err)
	}
	if err := writeString(nil, "ignored"); err != nil {
		t.Errorf("writeString(nil) = %v", err)
	}
	if err := writeString(roFailingWriter{}, "x"); err == nil {
		t.Error("writeString should propagate write errors")
	}
	if stdioFD(nil) != -1 {
		t.Error("stdioFD(nil) should be -1")
	}
	if stdioFD(os.Stdout) < 0 {
		t.Error("stdioFD(os.Stdout) should be non-negative")
	}

	event := newDriverEvent()
	if event.IsSet() {
		t.Error("new event should be unset")
	}
	event.Clear()
	event.Set()
	event.Set()
	if !event.IsSet() {
		t.Error("event should be set")
	}
	event.Clear()
	if event.IsSet() {
		t.Error("event should be cleared")
	}
	var wait sync.WaitGroup
	wait.Add(1)
	waited := make(chan struct{})
	go func() {
		defer wait.Done()
		event.Wait()
		close(waited)
	}()
	event.Set()
	select {
	case <-waited:
	case <-time.After(time.Second):
		t.Fatal("driverEvent.Wait did not return after Set")
	}
	wait.Wait()
	var nilEvent *driverEvent
	if nilEvent.IsSet() {
		t.Error("nil event should not be set")
	}
	nilEvent.Set()
	nilEvent.Clear()
	nilEvent.Wait()
}

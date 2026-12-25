package textual

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	txbinding "github.com/chhongzh/go-textualize/binding"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txbinaryencode "github.com/chhongzh/go-textualize/internal/binaryencode"
	txwriterthread "github.com/chhongzh/go-textualize/internal/writerthread"
)

// ---------------------------------------------------------------------------
// Test types (prefixed "at" to avoid colliding with other test files)
// ---------------------------------------------------------------------------

type atWidget struct {
	Widget
	mu     sync.Mutex
	keyX   int
	clicks int
	prints []string
}

func (w *atWidget) Init(owner any, options ...WidgetOption) {
	w.Widget.Init(owner, options...)
}

func (w *atWidget) KeyX(event *Key) {
	w.mu.Lock()
	w.keyX++
	w.mu.Unlock()
}

func (w *atWidget) OnClick(event *Click) {
	w.Widget.OnClick(event)
	w.mu.Lock()
	w.clicks++
	w.mu.Unlock()
}

func (w *atWidget) OnPrint(event *Print) {
	w.mu.Lock()
	w.prints = append(w.prints, event.Text)
	w.mu.Unlock()
}

type atApp struct {
	App
	mu          sync.Mutex
	widget      *atWidget
	extra       []any
	mounted     bool
	printEvents []string
	visible     int
	hidden      int
	appKeyZ     int
	checkAction func(string) *bool
	compose     func() []any
}

func atNewApp(options ...AppOption) *atApp {
	app := &atApp{}
	app.Init(app, options...)
	return app
}

func (a *atApp) Compose() []any {
	if a.compose != nil {
		return a.compose()
	}
	if a.widget == nil {
		a.widget = &atWidget{}
		a.widget.Init(a.widget, WithID("main"), WithCanFocus(true))
	}
	widgets := make([]any, 1, 1+len(a.extra))
	widgets[0] = a.widget
	widgets = append(widgets, a.extra...)
	return widgets
}

func (a *atApp) OnMount(event *Mount) {
	a.mu.Lock()
	a.mounted = true
	a.mu.Unlock()
}

func (a *atApp) KeyZ() {
	a.mu.Lock()
	a.appKeyZ++
	a.mu.Unlock()
}

func (a *atApp) OnPrint(event *Print) {
	a.mu.Lock()
	a.printEvents = append(a.printEvents, event.Text)
	a.mu.Unlock()
}

func (a *atApp) ActionVisible() {
	a.mu.Lock()
	a.visible++
	a.mu.Unlock()
}

func (a *atApp) ActionHidden() {
	a.mu.Lock()
	a.hidden++
	a.mu.Unlock()
}

func (a *atApp) CheckAction(action string, params ...any) *bool {
	if a.checkAction != nil {
		return a.checkAction(action)
	}
	return nil
}

type atScreen struct {
	Screen
	mu         sync.Mutex
	mounted    bool
	keyEscapes int
}

func atNewScreen(ids ...string) *atScreen {
	id := "modal"
	if len(ids) > 0 {
		id = ids[0]
	}
	screen := &atScreen{}
	screen.Init(screen, WithID(id))
	return screen
}

func (s *atScreen) OnMount(event *Mount) {
	s.Screen.OnMount(event)
	s.mu.Lock()
	s.mounted = true
	s.mu.Unlock()
}

func (s *atScreen) KeyEscape() {
	s.mu.Lock()
	s.keyEscapes++
	s.mu.Unlock()
}

func (s *atScreen) IsMountedNow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mounted
}

type atCSSApp struct {
	App
	DEFAULT_CSS string
}

func atNewCSSApp(defaultCSS string, options ...AppOption) *atCSSApp {
	app := &atCSSApp{DEFAULT_CSS: defaultCSS}
	app.Init(app, options...)
	return app
}

func (a *atCSSApp) DOMDefaultCSS() string { return a.DEFAULT_CSS }

type atPanicApp struct {
	App
}

func (a *atPanicApp) Compose() []any {
	panic("compose boom")
}

type atErrKeyApp struct {
	App
}

func (a *atErrKeyApp) OnKey(event *Key) {
	panic("key boom")
}

func atDrain(app *App) []MessageItem {
	items := make([]MessageItem, 0, 8)
	for {
		queued, ok := app.queue.tryGet()
		if !ok {
			break
		}
		if queued.closeSentinel {
			break
		}
		if queued.message != nil {
			items = append(items, queued.message)
		}
	}
	return items
}

func atWaitFor(t *testing.T, condition func() bool, message string) {
	t.Helper()
	const timeout = 2 * time.Second
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(message)
}

// ---------------------------------------------------------------------------
// App lifecycle tests
// ---------------------------------------------------------------------------

func TestAppHeadlessLifecycleComposeAndKeys(t *testing.T) {
	app := atNewApp(WithAppTitle("My App"), WithAppSubTitle("sub"))
	err := app.RunTest(func(pilot *Pilot) error {
		app.mu.Lock()
		mounted := app.mounted
		app.mu.Unlock()
		if !mounted {
			return errors.New("app OnMount was not called")
		}
		if app.widget == nil {
			return errors.New("Compose did not run")
		}
		if !app.IsMounted(app.widget) {
			return errors.New("composed widget not registered")
		}
		if !appSameWidget(app.widget.ParentNode(), app.Screen()) {
			return fmt.Errorf("widget parent = %T, want screen", app.widget.ParentNode())
		}
		if app.Title() != "My App" || app.SubTitle() != "sub" {
			return fmt.Errorf("title/subtitle = %q/%q", app.Title(), app.SubTitle())
		}
		if !app.IsHeadless() || app.IsInline() || app.IsWeb() {
			return errors.New("expected headless driver")
		}
		if size := app.Size(); size.Width != 80 || size.Height != 24 {
			return fmt.Errorf("size = %v, want 80x24", size)
		}
		if !appSameWidget(app.Focused(), app.widget) {
			return fmt.Errorf("focused = %T, want auto-focused widget", app.Focused())
		}
		app.SetFocus(app.widget)
		if !appSameWidget(app.Focused(), app.widget) {
			return errors.New("SetFocus did not focus the widget")
		}
		if err := pilot.Press("x"); err != nil {
			return err
		}
		app.widget.mu.Lock()
		keyX := app.widget.keyX
		app.widget.mu.Unlock()
		if keyX != 1 {
			return fmt.Errorf("widget KeyX called %d times, want 1", keyX)
		}
		if err := pilot.Press("z"); err != nil {
			return err
		}
		app.mu.Lock()
		appKeyZ := app.appKeyZ
		app.mu.Unlock()
		if appKeyZ != 1 {
			return fmt.Errorf("app KeyZ called %d times, want 1", appKeyZ)
		}
		app.Exit("result")
		return nil
	}, WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if app.ReturnValue() != "result" {
		t.Errorf("ReturnValue = %v, want result", app.ReturnValue())
	}
	code := app.ReturnCode()
	if code == nil || *code != 0 {
		t.Errorf("ReturnCode = %v, want 0", code)
	}
	if !app.IsExit() {
		t.Error("IsExit = false after Exit")
	}
}

func TestAppRunAutoPilotAndErrors(t *testing.T) {
	app := atNewApp()
	ran := false
	err := app.Run(
		WithRunHeadless(true),
		WithRunSize(70, 20),
		WithRunAutoPilot(func(pilot *Pilot) error {
			ran = true
			if size := app.Size(); size.Width != 70 || size.Height != 20 {
				return fmt.Errorf("size = %v", size)
			}
			return pilot.Exit("auto")
		}),
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !ran {
		t.Error("auto pilot did not run")
	}
	if app.ReturnValue() != "auto" {
		t.Errorf("ReturnValue = %v, want auto", app.ReturnValue())
	}

	app2 := atNewApp()
	wantErr := errors.New("autopilot failed")
	err = app2.Run(
		WithRunHeadless(true),
		WithRunAutoPilot(func(pilot *Pilot) error { return wantErr }),
	)
	if !errors.Is(err, wantErr) {
		t.Errorf("Run error = %v, want %v", err, wantErr)
	}
}

func TestAppRunTestComposeError(t *testing.T) {
	app := &atPanicApp{}
	app.Init(app)
	err := app.RunTest(func(pilot *Pilot) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "compose boom") {
		t.Fatalf("RunTest error = %v, want compose boom", err)
	}
	code := app.ReturnCode()
	if code == nil || *code != 1 {
		t.Errorf("ReturnCode = %v, want 1", code)
	}
}

func TestAppRunTestKeyHandlerError(t *testing.T) {
	app := &atErrKeyApp{}
	app.Init(app)
	err := app.RunTest(func(pilot *Pilot) error {
		_ = pilot.Press("a")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "key boom") {
		t.Fatalf("RunTest error = %v, want key boom", err)
	}
}

func TestAppExitWithReturnCodeAndMessage(t *testing.T) {
	app := atNewApp()
	var renderables int
	err := app.RunTest(func(pilot *Pilot) error {
		app.ExitWith("value", 7, "exit message")
		app.exitRenderablesMu.Lock()
		renderables = len(app.exitRenderables)
		app.exitRenderablesMu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if app.ReturnValue() != "value" {
		t.Errorf("ReturnValue = %v", app.ReturnValue())
	}
	if code := app.ReturnCode(); code == nil || *code != 7 {
		t.Errorf("ReturnCode = %v, want 7", code)
	}
	if renderables != 1 {
		t.Errorf("exit renderables = %d, want 1", renderables)
	}
}

// ---------------------------------------------------------------------------
// CSS, themes, bindings and actions
// ---------------------------------------------------------------------------

func TestAppCSSPathsInlineAndDefault(t *testing.T) {
	dir := t.TempDir()
	cssPath := filepath.Join(dir, "app.tcss")
	if err := os.WriteFile(cssPath, []byte("Screen { background: #0000ff; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := atNewApp(WithAppCSSPath(cssPath))
	err := app.RunTest(func(pilot *Pilot) error {
		screen, ok := app.Screen().(*Screen)
		if !ok {
			return fmt.Errorf("screen type %T", app.Screen())
		}
		bg := screen.Styles().Background()
		if bg.R != 0 || bg.G != 0 || bg.B != 255 {
			return fmt.Errorf("file CSS background = %+v, want blue", bg)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest CSS path: %v", err)
	}

	inline := atNewApp(WithAppCSSPath(cssPath), WithAppCSS("Screen { background: #ff0000; }"))
	err = inline.RunTest(func(pilot *Pilot) error {
		screen := inline.Screen().(*Screen)
		bg := screen.Styles().Background()
		if bg.R != 255 || bg.G != 0 || bg.B != 0 {
			return fmt.Errorf("inline CSS background = %+v, want red", bg)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest inline CSS: %v", err)
	}

	defaultCSS := atNewCSSApp("Screen { background: #00ff00; }")
	err = defaultCSS.RunTest(func(pilot *Pilot) error {
		screen := defaultCSS.Screen().(*Screen)
		bg := screen.Styles().Background()
		if bg.R != 0 || bg.G != 255 || bg.B != 0 {
			return fmt.Errorf("DEFAULT_CSS background = %+v, want green", bg)
		}
		if !defaultCSS.HasPseudoClass("focus") || defaultCSS.HasPseudoClass("blur") {
			return errors.New("app pseudo classes should be focus while focused")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest DEFAULT_CSS: %v", err)
	}
}

func TestAppAppFocusPseudoClasses(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		if !app.AppFocus() {
			return errors.New("app should start focused")
		}
		if !app.HasPseudoClass("focus") || app.HasPseudoClass("blur") {
			return errors.New("app should have :focus pseudo class")
		}
		if err := app.SetAppFocus(false); err != nil {
			return err
		}
		if app.AppFocus() {
			return errors.New("SetAppFocus(false) did not update")
		}
		if !app.HasPseudoClass("blur") || app.HasPseudoClass("focus") {
			return errors.New("app pseudo classes not updated for blur")
		}
		if err := app.SetAppFocus(true); err != nil {
			return err
		}
		if !app.HasPseudoClass("focus") || app.HasPseudoClass("blur") {
			return errors.New("app pseudo classes not updated for focus")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppAppFocusEventsRestoreFocus(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		app.SetFocus(app.widget)
		app.PostMessage(NewAppBlur())
		if err := pilot.Pause(0.03); err != nil {
			return err
		}
		if app.AppFocus() {
			return errors.New("AppBlur did not clear app focus")
		}
		if app.Focused() != nil {
			return errors.New("AppBlur did not clear focused widget")
		}
		app.PostMessage(NewAppFocus())
		if err := pilot.Pause(0.03); err != nil {
			return err
		}
		if !app.AppFocus() {
			return errors.New("AppFocus did not restore app focus")
		}
		if !appSameWidget(app.Focused(), app.widget) {
			return fmt.Errorf("focus not restored: %v", app.Focused())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppBindingsActionsAndKeymap(t *testing.T) {
	app := atNewApp(WithAppBindings(
		txbinding.NewBinding("f3", "visible", txbinding.WithBindingDescription("Visible")),
		txbinding.NewBinding("f4", "hidden"),
		txbinding.NewBinding("f5", "quit", txbinding.WithBindingID("quitid")),
	))
	app.checkAction = func(action string) *bool {
		if action == "hidden" {
			disabled := false
			return &disabled
		}
		return nil
	}
	err := app.RunTest(func(pilot *Pilot) error {
		if handled, err := app.RunAction("hidden", app); err != nil || handled {
			return fmt.Errorf("RunAction(hidden) = %v, %w; want false, nil", handled, err)
		}
		state := app.CheckActionState("hidden", app)
		if state == nil || *state {
			return fmt.Errorf("CheckActionState(hidden) = %v, want &false", state)
		}
		if state := app.CheckActionState("visible", app); state != nil && !*state {
			return fmt.Errorf("CheckActionState(visible) = &false")
		}
		if err := pilot.Press("f3"); err != nil {
			return err
		}
		if err := pilot.Press("f4"); err != nil {
			return err
		}
		app.mu.Lock()
		visible, hidden := app.visible, app.hidden
		app.mu.Unlock()
		if visible != 1 {
			return fmt.Errorf("visible action ran %d times, want 1", visible)
		}
		if hidden != 0 {
			return fmt.Errorf("hidden action ran %d times, want 0", hidden)
		}
		if _, err := app.RunAction("visible", app); err != nil {
			return err
		}
		app.mu.Lock()
		visible = app.visible
		app.mu.Unlock()
		if visible != 2 {
			return fmt.Errorf("visible after RunAction = %d, want 2", visible)
		}
		active := app.ActiveBindings()
		if _, ok := active["f3"]; !ok {
			return fmt.Errorf("ActiveBindings missing f3: %v", active)
		}
		app.Bind("f6", "visible", txbinding.WithBindingDescription("Bound"))
		if err := pilot.Press("f6"); err != nil {
			return err
		}
		app.mu.Lock()
		visible = app.visible
		app.mu.Unlock()
		if visible != 3 {
			return fmt.Errorf("visible after Bind = %d, want 3", visible)
		}
		if display := app.GetKeyDisplay(txbinding.Binding{Key: "ctrl+a"}); display != "^a" {
			return fmt.Errorf("GetKeyDisplay(ctrl+a) = %q, want ^a", display)
		}
		customDisplay := "F3"
		if display := app.GetKeyDisplay(txbinding.Binding{Key: "f3", KeyDisplay: &customDisplay}); display != "F3" {
			return fmt.Errorf("GetKeyDisplay custom = %q", display)
		}
		app.SetKeymap(txbinding.Keymap{"quitid": "f9"})
		if got := app.Keymap()["quitid"]; got != "f9" {
			return fmt.Errorf("Keymap quitid = %q", got)
		}
		if err := pilot.Press("f9"); err != nil {
			return err
		}
		if !app.IsExit() {
			return errors.New("keymap f9 did not trigger quit")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppUpdateKeymapAndNormalization(t *testing.T) {
	app := atNewApp(WithAppBindings(
		txbinding.NewBinding("ctrl+q", "quit", txbinding.WithBindingID("quit")),
		txbinding.NewBinding("f2", "visible", txbinding.WithBindingID("vis")),
	))
	app.SetKeymap(txbinding.Keymap{"quit": "x"})
	if app.Keymap()["quit"] != "x" {
		t.Errorf("SetKeymap normalize = %q, want x", app.Keymap()["quit"])
	}
	app.UpdateKeymap(txbinding.Keymap{"vis": "f8"})
	if app.Keymap()["quit"] != "x" || app.Keymap()["vis"] != "f8" {
		t.Errorf("UpdateKeymap = %v", app.Keymap())
	}
}

func TestAppThemeRegistration(t *testing.T) {
	app := atNewApp()
	themes := app.AvailableThemes()
	if _, ok := themes["textual-dark"]; !ok {
		t.Fatal("textual-dark not available")
	}
	if app.GetTheme("nope,textual-dark") == nil {
		t.Error("GetTheme fallback failed")
	}
	custom := NewTheme("custom-theme", "#ff0000", WithThemeDark(true), WithThemeBackground("#000000"), WithThemeForeground("#ffffff"))
	app.RegisterTheme(custom)
	if _, ok := app.AvailableThemes()["custom-theme"]; !ok {
		t.Error("registered theme missing from AvailableThemes")
	}
	if err := app.SetTheme("custom-theme"); err != nil {
		t.Fatalf("SetTheme(custom-theme): %v", err)
	}
	if app.Theme() != "custom-theme" {
		t.Errorf("Theme = %q", app.Theme())
	}
	if app.CurrentTheme() == nil || app.CurrentTheme().Name != "custom-theme" {
		t.Errorf("CurrentTheme = %v", app.CurrentTheme())
	}
	if !app.HasClass("-theme-custom-theme") {
		t.Errorf("app missing -theme-custom-theme class; classes=%v", app.Classes())
	}
	if err := app.SetTheme("does-not-exist"); err == nil {
		t.Error("SetTheme(unknown) expected error")
	} else {
		var themeErr *InvalidThemeError
		if !errors.As(err, &themeErr) {
			t.Errorf("SetTheme error type = %T, want InvalidThemeError", err)
		}
	}
	app.UnregisterTheme("custom-theme")
	if _, ok := app.AvailableThemes()["custom-theme"]; ok {
		t.Error("unregistered theme still available")
	}
	app.ActionToggleDark()
	if app.Theme() != "textual-light" {
		t.Errorf("ActionToggleDark from dark -> %q, want textual-light", app.Theme())
	}
	app.ActionToggleDark()
	if app.Theme() != "textual-dark" {
		t.Errorf("ActionToggleDark from light -> %q, want textual-dark", app.Theme())
	}
}

func TestAppTitleSubTitleAndNotifications(t *testing.T) {
	app := atNewApp()
	if err := app.SetTitle("First"); err != nil {
		t.Fatal(err)
	}
	if app.Title() != "First" {
		t.Errorf("Title = %q", app.Title())
	}
	if err := app.SetTitle(123); err != nil {
		t.Fatal(err)
	}
	if app.Title() != "123" {
		t.Errorf("Title after number = %q, want 123", app.Title())
	}
	if err := app.SetSubTitle("Sub"); err != nil {
		t.Fatal(err)
	}
	if app.SubTitle() != "Sub" {
		t.Errorf("SubTitle = %q", app.SubTitle())
	}
	app.Notify("hello", WithNotifyTitle("Title"), WithNotifySeverity("warning"), WithNotifyTimeout(2.5), WithNotifyMarkup(false))
	notifications := app.Notifications()
	if len(notifications) != 1 {
		t.Fatalf("Notifications len = %d, want 1", len(notifications))
	}
	note, ok := notifications[0].(*appNotification)
	if !ok {
		t.Fatalf("notification type = %T", notifications[0])
	}
	if note.Message != "hello" || note.Title != "Title" || note.Severity != "warning" || note.Timeout != 2.5 || note.Markup {
		t.Errorf("notification = %+v", note)
	}
	app.Notify("positional", "PosTitle", "error", 1.0, true)
	if got := len(app.Notifications()); got != 2 {
		t.Fatalf("positional Notify len = %d, want 2", got)
	}
	second := app.Notifications()[1].(*appNotification)
	if second.Title != "PosTitle" || second.Severity != "error" || second.Timeout != 1.0 || !second.Markup {
		t.Errorf("positional notification = %+v", second)
	}
	app.Unnotify(notifications[0])
	if got := len(app.Notifications()); got != 1 {
		t.Errorf("after Unnotify len = %d, want 1", got)
	}
	app.ClearNotifications()
	if got := len(app.Notifications()); got != 0 {
		t.Errorf("after ClearNotifications len = %d, want 0", got)
	}
}

func TestAppNotificationDeliveryHandlers(t *testing.T) {
	app := atNewApp()
	path := "/tmp/shot.svg"
	name := "screenshot"
	app.OnDeliveryComplete(&DeliveryComplete{Key: "k", Path: &path, Name: &name})
	notifications := app.Notifications()
	if len(notifications) != 1 {
		t.Fatalf("notifications len = %d, want 1", len(notifications))
	}
	if n := notifications[0].(*appNotification); n.Title != "Screenshot" || !strings.Contains(n.Message, "Saved screenshot") {
		t.Errorf("notification = %+v", n)
	}
	app.OnDeliveryFailed(&DeliveryFailed{Key: "k", Exception: errors.New("x"), Name: &name})
	notifications = app.Notifications()
	if len(notifications) != 2 {
		t.Fatalf("notifications len = %d, want 2", len(notifications))
	}
	if n := notifications[1].(*appNotification); n.Severity != "error" || n.Title != "Screenshot" {
		t.Errorf("failure notification = %+v", n)
	}
	// Non-screenshot deliveries are ignored.
	other := "other"
	app.OnDeliveryComplete(&DeliveryComplete{Key: "k", Name: &other})
	if got := len(app.Notifications()); got != 2 {
		t.Errorf("non-screenshot delivery created notification: %d", got)
	}
}

// ---------------------------------------------------------------------------
// Screens, modes and focus
// ---------------------------------------------------------------------------

func TestAppScreenStackPushDismissSwitch(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		original := app.Screen()
		if original == nil {
			return errors.New("no default screen")
		}
		modal := atNewScreen("modal")
		future, err := app.PushScreenFuture(modal)
		if err != nil {
			return fmt.Errorf("PushScreenFuture: %w", err)
		}
		if len(app.ScreenStack()) != 2 {
			return fmt.Errorf("stack len = %d, want 2", len(app.ScreenStack()))
		}
		if !appSameWidget(app.Screen(), modal) {
			return fmt.Errorf("current screen = %T, want modal", app.Screen())
		}
		atWaitFor(t, modal.IsMountedNow, "modal was not mounted")
		modal.Dismiss("dismissed")
		select {
		case result := <-future:
			if result != "dismissed" {
				return fmt.Errorf("future result = %v, want dismissed", result)
			}
		case <-time.After(2 * time.Second):
			return errors.New("timed out waiting for dismiss future")
		}
		atWaitFor(t, func() bool { return len(app.ScreenStack()) == 1 }, "screen stack was not popped")
		if !appSameWidget(app.Screen(), original) {
			return errors.New("original screen not restored after dismiss")
		}

		// Push with callback.
		modal2 := atNewScreen("modal2")
		callbackResult := make(chan any, 1)
		await, err := app.PushScreen(modal2, func(result any) { callbackResult <- result }, false)
		if err != nil {
			return fmt.Errorf("PushScreen callback: %w", err)
		}
		if await != nil {
			if err = await.Await(); err != nil {
				return err
			}
		}
		atWaitFor(t, modal2.IsMountedNow, "modal2 was not mounted")
		modal2.Dismiss(42)
		select {
		case result := <-callbackResult:
			if result != 42 {
				return fmt.Errorf("callback result = %v, want 42", result)
			}
		case <-time.After(2 * time.Second):
			return errors.New("timed out waiting for dismiss callback")
		}
		atWaitFor(t, func() bool { return len(app.ScreenStack()) == 1 }, "screen stack was not popped after callback")

		// SwitchScreen replaces the top of the stack.
		modal3 := atNewScreen("modal3")
		aw, err := app.SwitchScreen(modal3)
		if err != nil {
			return fmt.Errorf("SwitchScreen: %w", err)
		}
		if aw != nil {
			if err = aw.Await(); err != nil {
				return err
			}
		}
		if !appSameWidget(app.Screen(), modal3) {
			return fmt.Errorf("screen after switch = %T", app.Screen())
		}
		aw2, err := app.SwitchScreen(original)
		if err != nil {
			return fmt.Errorf("SwitchScreen back: %w", err)
		}
		if aw2 != nil {
			if err = aw2.Await(); err != nil {
				return err
			}
		}
		if !appSameWidget(app.Screen(), original) {
			return errors.New("original screen not restored after switch")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppInstallAndUninstallScreens(t *testing.T) {
	app := atNewApp(WithAppScreens(map[string]any{
		"installed": func() any { return atNewScreen("installed-screen") },
	}))
	err := app.RunTest(func(pilot *Pilot) error {
		if !app.IsScreenInstalled("installed") {
			return errors.New("installed screen not reported as installed")
		}
		if app.IsScreenInstalled("missing") {
			return errors.New("missing screen reported as installed")
		}
		screen, err := app.GetScreen("installed")
		if err != nil {
			return fmt.Errorf("GetScreen: %w", err)
		}
		if screen == nil {
			return errors.New("GetScreen returned nil")
		}
		if _, err = app.GetScreen("missing"); err == nil {
			return errors.New("GetScreen(missing) expected error")
		}
		if err = app.InstallScreen(atNewScreen("other"), "installed"); err == nil {
			return errors.New("InstallScreen duplicate expected error")
		}
		if err = app.InstallScreen(screen, "another"); err == nil {
			return errors.New("InstallScreen same instance expected error")
		}
		extra := atNewScreen("extra")
		if err = app.InstallScreen(extra, "extra"); err != nil {
			return fmt.Errorf("InstallScreen extra: %w", err)
		}
		if !app.IsScreenInstalled(extra) {
			return errors.New("IsScreenInstalled(instance) = false")
		}
		// Push by name, then uninstalling must fail while in the stack.
		await, err := app.PushScreen("installed", nil, false)
		if err != nil {
			return fmt.Errorf("PushScreen by name: %w", err)
		}
		if await != nil {
			if err = await.Await(); err != nil {
				return err
			}
		}
		if _, err = app.UninstallScreen("installed"); err == nil {
			return errors.New("UninstallScreen while in stack expected error")
		}
		if base, ok := app.Screen().(*atScreen); ok {
			base.Dismiss()
		}
		atWaitFor(t, func() bool { return len(app.ScreenStack()) == 1 }, "stack not popped")
		name, err := app.UninstallScreen("installed")
		if err != nil || name != "installed" {
			return fmt.Errorf("UninstallScreen = %q, %w", name, err)
		}
		if app.IsScreenInstalled("installed") {
			return errors.New("screen still installed after uninstall")
		}
		if name, err := app.UninstallScreen("missing"); err != nil || name != "" {
			return fmt.Errorf("UninstallScreen(missing) = %q, %w", name, err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppModes(t *testing.T) {
	app := atNewApp(WithAppModes(map[string]any{
		"other": func() any { return atNewScreen("mode-other") },
	}))
	if _, err := app.SwitchMode("unknown"); err == nil {
		t.Error("SwitchMode(unknown) expected error")
	}
	if err := app.AddMode("other", func() any { return atNewScreen("x") }); err == nil {
		t.Error("AddMode duplicate expected error")
	}
	if err := app.AddMode("_default", func() any { return atNewScreen("x") }); err == nil {
		t.Error("AddMode(_default) expected error")
	}
	if _, err := app.RemoveMode("_default"); err == nil {
		t.Error("RemoveMode(active/current) expected error")
	}
	if _, err := app.RemoveMode("missing"); err == nil {
		t.Error("RemoveMode(unknown) expected error")
	}
	err := app.RunTest(func(pilot *Pilot) error {
		if app.CurrentMode() != "_default" {
			return fmt.Errorf("current mode = %q", app.CurrentMode())
		}
		await, err := app.SwitchMode("other")
		if err != nil {
			return fmt.Errorf("SwitchMode(other): %w", err)
		}
		if await != nil {
			if err = await.Await(); err != nil {
				return err
			}
		}
		if app.CurrentMode() != "other" {
			return fmt.Errorf("current mode = %q, want other", app.CurrentMode())
		}
		if len(app.ScreenStack()) != 1 {
			return fmt.Errorf("other stack len = %d", len(app.ScreenStack()))
		}
		if _, ok := app.Screen().(*atScreen); !ok {
			return fmt.Errorf("mode screen type = %T", app.Screen())
		}
		if _, err = app.SwitchMode("nope"); err == nil {
			return errors.New("SwitchMode(nope) expected error")
		}
		aw, err := app.SwitchMode("other")
		if err != nil || aw == nil {
			return fmt.Errorf("SwitchMode(same) = %v, %w", aw, err)
		}
		if _, err = app.RemoveMode("other"); err == nil {
			return errors.New("RemoveMode(current) expected error")
		}
		// Adding and removing an unused mode.
		if err = app.AddMode("second", func() any { return atNewScreen("second") }); err != nil {
			return fmt.Errorf("AddMode(second): %w", err)
		}
		remove, err := app.RemoveMode("second")
		if err != nil {
			return fmt.Errorf("RemoveMode(second): %w", err)
		}
		if remove != nil {
			if err = remove.Await(); err != nil {
				return err
			}
		}
		if _, err = app.RemoveMode("second"); err == nil {
			return errors.New("RemoveMode(unknown) expected error")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppPushPopErrors(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		if _, err := app.PushScreen(123, nil, false); err == nil {
			return errors.New("PushScreen(123) expected error")
		}
		if _, err := app.PushScreen("missing", nil, false); err == nil {
			return errors.New("PushScreen(missing) expected error")
		}
		if _, err := app.PopScreen(); err == nil {
			return errors.New("PopScreen with one screen expected error")
		}
		if _, err := app.SwitchScreen(123); err == nil {
			return errors.New("SwitchScreen(123) expected error")
		}
		if err := app.PopToScreen(atNewScreen("not-in-stack")); err == nil {
			return errors.New("PopToScreen not in stack expected error")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppClickAndMouseHandling(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		ok, err := pilot.Click(app.widget)
		if err != nil {
			return fmt.Errorf("Pilot.Click: %w", err)
		}
		if !ok {
			return errors.New("Pilot.Click returned false")
		}
		app.widget.mu.Lock()
		clicks := app.widget.clicks
		app.widget.mu.Unlock()
		if clicks < 1 {
			return fmt.Errorf("widget clicks = %d, want >= 1", clicks)
		}
		if _, err := pilot.HoverWidget(app.widget); err != nil {
			return fmt.Errorf("Pilot.HoverWidget: %w", err)
		}
		atWaitFor(t, func() bool { return app.MouseOver() != nil }, "MouseOver not set after hover")
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Timers, threads, print capture and message hooks
// ---------------------------------------------------------------------------

func TestAppTimersCallLaterAndCallFromThread(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		fired := make(chan struct{}, 1)
		app.SetTimer(0.02, func() { fired <- struct{}{} })
		late := make(chan struct{}, 1)
		app.CallLater(func() { late <- struct{}{} })
		resultCh := make(chan struct {
			value any
			err   error
		}, 1)
		go func() {
			value, err := app.CallFromThreadResult(func() string {
				return fmt.Sprintf("%d-%s", 7, "x")
			})
			resultCh <- struct {
				value any
				err   error
			}{value, err}
		}()
		select {
		case <-fired:
		case <-time.After(2 * time.Second):
			return errors.New("timer did not fire")
		}
		select {
		case <-late:
		case <-time.After(2 * time.Second):
			return errors.New("CallLater callback did not run")
		}
		select {
		case result := <-resultCh:
			if result.err != nil {
				return fmt.Errorf("CallFromThread: %w", result.err)
			}
			if result.value != "7-x" {
				return fmt.Errorf("CallFromThread result = %v, want 7-x", result.value)
			}
		case <-time.After(2 * time.Second):
			return errors.New("CallFromThread timed out")
		}
		// Timer that exits the app.
		app.SetTimer(0.03, func() { app.Exit("timer-exit") })
		if err := pilot.Pause(0.15); err != nil {
			return err
		}
		if !app.IsExit() {
			return errors.New("timer exit did not set exit")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if app.ReturnValue() != "timer-exit" {
		t.Errorf("ReturnValue = %v, want timer-exit", app.ReturnValue())
	}
}

func TestAppPrintCapture(t *testing.T) {
	app := atNewApp()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := app.RunTest(func(pilot *Pilot) error {
		app.originalStdout = &stdout
		app.originalStderr = &stderr
		app.BeginCapturePrint(app)
		app.printCaptured("out", false)
		app.printCaptured("err", true)
		if err := pilot.Pause(0.05); err != nil {
			return err
		}
		app.mu.Lock()
		events := append([]string(nil), app.printEvents...)
		app.mu.Unlock()
		if len(events) != 2 || events[0] != "out" || events[1] != "err" {
			return fmt.Errorf("print events = %v, want [out err]", events)
		}
		if stdout.String() != "out" || stderr.String() != "err" {
			return fmt.Errorf("headless streams = %q/%q, want out/err", stdout.String(), stderr.String())
		}
		app.EndCapturePrint(app)
		app.printCaptured("after", false)
		if err := pilot.Pause(0.05); err != nil {
			return err
		}
		app.mu.Lock()
		events = append([]string(nil), app.printEvents...)
		app.mu.Unlock()
		if len(events) != 2 {
			return fmt.Errorf("after EndCapturePrint events = %v, want 2", events)
		}
		if stdout.String() != "outafter" {
			return fmt.Errorf("headless stdout after = %q", stdout.String())
		}
		// stdout only capture.
		app.BeginCapturePrint(app, true, false)
		app.printCaptured("only-stdout", false)
		app.printCaptured("only-stderr", true)
		if err := pilot.Pause(0.05); err != nil {
			return err
		}
		app.mu.Lock()
		events = append([]string(nil), app.printEvents...)
		app.mu.Unlock()
		if len(events) != 3 || events[2] != "only-stdout" {
			return fmt.Errorf("stdout-only events = %v", events)
		}
		if stderr.String() != "erronly-stderr" {
			return fmt.Errorf("headless stderr = %q", stderr.String())
		}
		// Both false ends capture.
		app.BeginCapturePrint(app, false, false)
		app.printCaptured("not-captured", false)
		if err := pilot.Pause(0.05); err != nil {
			return err
		}
		app.mu.Lock()
		events = append([]string(nil), app.printEvents...)
		app.mu.Unlock()
		if len(events) != 3 {
			return fmt.Errorf("events after disabling capture = %v", events)
		}
		if stdout.String() != "outafteronly-stdoutnot-captured" {
			return fmt.Errorf("headless stdout final = %q", stdout.String())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppMessageHook(t *testing.T) {
	app := atNewApp()
	var mu sync.Mutex
	var seen []string
	hook := func(message any) {
		mu.Lock()
		seen = append(seen, fmt.Sprintf("%T", message))
		mu.Unlock()
	}
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Press("a"); err != nil {
			return err
		}
		return nil
	}, WithRunMessageHook(hook))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("message hook was never called")
	}
	hasMount := false
	for _, name := range seen {
		if strings.Contains(name, "Mount") {
			hasMount = true
		}
	}
	if !hasMount {
		t.Errorf("message hook did not see Mount: %v", seen)
	}
}

// ---------------------------------------------------------------------------
// Screenshots, export and delivery
// ---------------------------------------------------------------------------

func TestAppScreenshotExportAndDelivery(t *testing.T) {
	dir := t.TempDir()
	app := atNewApp(WithAppTitle("Shots"))
	err := app.RunTest(func(pilot *Pilot) error {
		svg := app.ExportScreenshot("Title", false)
		if !strings.Contains(svg, "<svg") {
			return fmt.Errorf("ExportScreenshot did not return SVG: %q", svg[:minInt(len(svg), 80)])
		}
		text := app.ExportText(false)
		if len(text) == 0 {
			return errors.New("ExportText returned empty text")
		}
		path, err := app.SaveScreenshot(nil, &dir, nil)
		if err != nil {
			return fmt.Errorf("SaveScreenshot: %w", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read screenshot: %w", err)
		}
		if !strings.Contains(string(data), "<svg") {
			return errors.New("saved screenshot does not contain svg")
		}
		key, err := app.DeliverText(
			strings.NewReader("delivery-data"),
			WithDeliverSaveDirectory(dir),
			WithDeliverSaveFilename("delivered.txt"),
			WithDeliverMimeType("text/plain"),
			WithDeliverName("custom"),
		)
		if err != nil {
			return fmt.Errorf("DeliverText: %w", err)
		}
		if key == "" {
			return errors.New("DeliverText returned empty key")
		}
		atWaitFor(t, func() bool {
			_, statErr := os.Stat(filepath.Join(dir, "delivered.txt"))
			return statErr == nil
		}, "delivered text file was not written")
		content, _ := os.ReadFile(filepath.Join(dir, "delivered.txt"))
		if string(content) != "delivery-data" {
			return fmt.Errorf("delivered content = %q", string(content))
		}
		binKey, err := app.DeliverBinary(
			bytes.NewReader([]byte{1, 2, 3}),
			WithDeliverSaveDirectory(dir),
			WithDeliverSaveFilename("bin.dat"),
		)
		if err != nil || binKey == "" {
			return fmt.Errorf("DeliverBinary = %q, %w", binKey, err)
		}
		atWaitFor(t, func() bool {
			_, statErr := os.Stat(filepath.Join(dir, "bin.dat"))
			return statErr == nil
		}, "delivered binary file was not written")
		// Deliver by path.
		sourcePath := filepath.Join(dir, "source.txt")
		if err = os.WriteFile(sourcePath, []byte("source"), 0o644); err != nil {
			return err
		}
		pathKey, err := app.DeliverText(sourcePath, WithDeliverSaveDirectory(dir), WithDeliverSaveFilename("copy.txt"))
		if err != nil || pathKey == "" {
			return fmt.Errorf("DeliverText(path) = %q, %w", pathKey, err)
		}
		atWaitFor(t, func() bool {
			data, statErr := os.ReadFile(filepath.Join(dir, "copy.txt"))
			return statErr == nil && string(data) == "source"
		}, "delivered path file was not written")
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppRunScreenshot(t *testing.T) {
	app := atNewApp()
	svg, err := app.RunScreenshot(txgeom.Size{Width: 40, Height: 12}, func(pilot ScreenshotPilot) error {
		p, ok := pilot.(*Pilot)
		if !ok {
			return fmt.Errorf("pilot type %T", pilot)
		}
		return p.Press("a")
	})
	if err != nil {
		t.Fatalf("RunScreenshot: %v", err)
	}
	if !strings.Contains(svg, "<svg") {
		t.Errorf("RunScreenshot did not return SVG (len %d)", len(svg))
	}
}

func TestAppSystemCommandsAndSearch(t *testing.T) {
	app := atNewApp()
	err := app.RunTest(func(pilot *Pilot) error {
		originalScreen := app.Screen()
		commands := app.GetSystemCommands(app.Screen())
		titles := make([]string, 0, len(commands))
		for _, command := range commands {
			titles = append(titles, command.Title)
		}
		joined := strings.Join(titles, ",")
		for _, expected := range []string{"Theme", "Quit", "Keys", "Screenshot"} {
			if !strings.Contains(joined, expected) {
				return fmt.Errorf("system commands %v missing %q", titles, expected)
			}
		}
		await, err := app.SearchCommands([]CommandListItem{
			NewSimpleCommand("Do something", func() {}, "help text"),
		}, "Search…")
		if err != nil {
			return fmt.Errorf("SearchCommands: %w", err)
		}
		if await == nil {
			return errors.New("SearchCommands returned nil AwaitMount")
		}
		if err := app.SearchThemes(); err != nil {
			return fmt.Errorf("SearchThemes: %w", err)
		}
		app.ActionCommandPalette()
		app.setScreenStack([]any{originalScreen})
		app.ActionBell()
		app.ActionNotify("note", "Title", "warning")
		if got := len(app.Notifications()); got < 1 {
			return errors.New("ActionNotify did not create a notification")
		}
		if err := app.ActionFocus("main"); err != nil {
			return fmt.Errorf("ActionFocus: %w", err)
		}
		if !appSameWidget(app.Focused(), app.widget) {
			return errors.New("ActionFocus did not focus #main")
		}
		if err := app.ActionAddClass("#main", "active"); err != nil {
			return fmt.Errorf("ActionAddClass: %w", err)
		}
		if !app.widget.HasClass("active") {
			return errors.New("ActionAddClass did not add class")
		}
		if err := app.ActionRemoveClass("#main", "active"); err != nil {
			return fmt.Errorf("ActionRemoveClass: %w", err)
		}
		if app.widget.HasClass("active") {
			return errors.New("ActionRemoveClass did not remove class")
		}
		if err := app.ActionToggleClass("#main", "active"); err != nil {
			return fmt.Errorf("ActionToggleClass: %w", err)
		}
		if !app.widget.HasClass("active") {
			return errors.New("ActionToggleClass did not toggle class")
		}
		app.ActionHideHelpPanel()
		app.ActionShowHelpPanel()
		app.ActionFocusNext()
		app.ActionFocusPrevious()
		app.ActionSimulateKey("z")
		app.ActionSuspendProcess()
		app.ActionHelpQuit()
		app.UpdateStyles(app.Screen())
		app.RefreshCSS(false)
		app.Refresh(WithDOMRefreshLayout(true))
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppActionHelpQuitNotifies(t *testing.T) {
	app := atNewApp(WithAppBindings(txbinding.NewBinding("ctrl+q", "quit")))
	err := app.RunTest(func(pilot *Pilot) error {
		app.ActionHelpQuit()
		notifications := app.Notifications()
		if len(notifications) != 1 {
			return fmt.Errorf("ActionHelpQuit notifications = %d, want 1", len(notifications))
		}
		note := notifications[0].(*appNotification)
		if !strings.Contains(note.Message, "ctrl+q") || note.Title != "Do you want to quit?" {
			return fmt.Errorf("notification = %+v", note)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestAppCSSCheckAndRecompose(t *testing.T) {
	dir := t.TempDir()
	cssPath := filepath.Join(dir, "app.tcss")
	if err := os.WriteFile(cssPath, []byte("Screen { background: #112233; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := atNewApp(WithAppCSSPath(cssPath))
	err := app.RunTest(func(pilot *Pilot) error {
		if err := app.OnCSSChange(); err != nil {
			return fmt.Errorf("OnCSSChange: %w", err)
		}
		if err := os.WriteFile(cssPath, []byte("Screen { background: #445566; }"), 0o644); err != nil {
			return err
		}
		if err := app.OnCSSChange(); err != nil {
			return fmt.Errorf("OnCSSChange second: %w", err)
		}
		screen := app.Screen().(*Screen)
		bg := screen.Styles().Background()
		if bg.R != 0x44 || bg.G != 0x55 || bg.B != 0x66 {
			return fmt.Errorf("background after CSS reload = %+v", bg)
		}
		if err := app.Recompose(); err != nil {
			return fmt.Errorf("Recompose: %w", err)
		}
		if err := pilot.Pause(0.05); err != nil {
			return err
		}
		if app.widget == nil || !app.IsMounted(app.widget) {
			return errors.New("widget not mounted after recompose")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------------------------------------------------------------------------
// Driver tests
// ---------------------------------------------------------------------------

func TestDriverHeadlessSizeAndResize(t *testing.T) {
	app := NewTextualApp()
	driver := NewHeadlessDriver(app)
	if !driver.IsHeadless() || driver.IsInline() || driver.IsWeb() {
		t.Error("HeadlessDriver flags incorrect")
	}
	t.Setenv("COLUMNS", "120")
	t.Setenv("LINES", "40")
	if size := driver.GetTerminalSize(); size.Width != 120 || size.Height != 40 {
		t.Errorf("GetTerminalSize with env = %v, want 120x40", size)
	}
	sized := NewHeadlessDriver(app, WithDriverSize(90, 20))
	if size := sized.GetTerminalSize(); size.Width != 90 || size.Height != 20 {
		t.Errorf("GetTerminalSize with size = %v, want 90x20", size)
	}
	sized.StartApplicationMode()
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("StartApplicationMode posted %d messages, want 1", len(items))
	}
	resize, ok := items[0].(*Resize)
	if !ok {
		t.Fatalf("posted %T, want *Resize", items[0])
	}
	if resize.Size.Width != 90 || resize.Size.Height != 20 {
		t.Errorf("resize size = %v, want 90x20", resize.Size)
	}
	if driver.App() != app {
		t.Error("driver.App() != app")
	}
}

func TestDriverConfigOptionsTable(t *testing.T) {
	cases := []struct {
		name      string
		options   []DriverOption
		wantDebug bool
		wantMouse bool
		wantSize  *txgeom.Size
	}{
		{name: "defaults", wantDebug: false, wantMouse: true, wantSize: nil},
		{name: "debug", options: []DriverOption{WithDriverDebug(true)}, wantDebug: true, wantMouse: true, wantSize: nil},
		{name: "no mouse", options: []DriverOption{WithDriverMouse(false)}, wantDebug: false, wantMouse: false, wantSize: nil},
		{
			name:      "size",
			options:   []DriverOption{WithDriverSize(100, 30)},
			wantDebug: false,
			wantMouse: true,
			wantSize:  &txgeom.Size{Width: 100, Height: 30},
		},
		{
			name:      "size value",
			options:   []DriverOption{WithDriverSizeValue(&txgeom.Size{Width: 50, Height: 10})},
			wantDebug: false,
			wantMouse: true,
			wantSize:  &txgeom.Size{Width: 50, Height: 10},
		},
		{
			name:      "nil size value resets",
			options:   []DriverOption{WithDriverSize(10, 10), WithDriverSizeValue(nil)},
			wantDebug: false,
			wantMouse: true,
			wantSize:  nil,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			app := NewTextualApp()
			driver := NewHeadlessDriver(app, testCase.options...)
			if driver.Debug() != testCase.wantDebug {
				t.Errorf("Debug() = %v, want %v", driver.Debug(), testCase.wantDebug)
			}
			if driver.Mouse() != testCase.wantMouse {
				t.Errorf("Mouse() = %v, want %v", driver.Mouse(), testCase.wantMouse)
			}
			size := driver.Size()
			if testCase.wantSize == nil {
				if size != nil {
					t.Errorf("Size() = %v, want nil", size)
				}
			} else if size == nil || *size != *testCase.wantSize {
				t.Errorf("Size() = %v, want %v", size, testCase.wantSize)
			}
		})
	}
	defaults := DefaultDriverConfig()
	if defaults.Debug || !defaults.Mouse || defaults.Size != nil {
		t.Errorf("DefaultDriverConfig() = %+v", defaults)
	}
}

func TestDriverBaseProcessMessageMouse(t *testing.T) {
	app := NewTextualApp()
	driver := NewDriver(app)
	origin := txgeom.Offset{X: 10, Y: 5}
	driver.SetCursorOrigin(&origin)
	if got := driver.CursorOrigin(); got == nil || *got != origin {
		t.Fatalf("CursorOrigin = %v, want %v", got, origin)
	}
	down := NewMouseDown(nil, 20, 10, 0, 0, 1, false, false, false, nil, nil, nil)
	driver.ProcessMessage(down)
	if down.X != 10 || down.Y != 5 || down.ScreenX != 10 || down.ScreenY != 5 {
		t.Errorf("shifted down coords = %d,%d screen %d,%d", down.X, down.Y, down.ScreenX, down.ScreenY)
	}
	if down.Sender() != &app.MessagePump {
		t.Error("sender not set to app pump")
	}
	driver.mu.Lock()
	buttons := append([]int(nil), driver.downButtons...)
	driver.mu.Unlock()
	if len(buttons) != 1 || buttons[0] != 1 {
		t.Errorf("downButtons = %v, want [1]", buttons)
	}
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("queue after MouseDown = %d items", len(items))
	}
	// The first MouseMove records the last move event; it does not synthesize
	// a MouseUp because there is no previous move event yet.
	firstMove := NewMouseMove(nil, 30, 15, 1, 1, 0, false, false, false, nil, nil, nil)
	driver.ProcessMessage(firstMove)
	items = atDrain(app)
	if len(items) != 1 {
		t.Fatalf("queue after first MouseMove = %d items, want 1", len(items))
	}
	if _, ok := items[0].(*MouseMove); !ok {
		t.Errorf("first move message = %T, want *MouseMove", items[0])
	}
	// MouseMove with no button while button 1 is held synthesizes a MouseUp at
	// the previous move event's coordinates.
	move := NewMouseMove(nil, 40, 20, 1, 1, 0, false, false, false, nil, nil, nil)
	driver.ProcessMessage(move)
	items = atDrain(app)
	if len(items) != 2 {
		t.Fatalf("queue after MouseMove = %d items, want 2 (synthesized MouseUp + move)", len(items))
	}
	up, ok := items[0].(*MouseUp)
	if !ok || up.Button != 1 {
		t.Errorf("first synthesized message = %T %+v", items[0], items[0])
	} else if up.X != 20 || up.Y != 10 {
		t.Errorf("synthesized MouseUp coords = %d,%d, want 20,10", up.X, up.Y)
	}
	if _, ok := items[1].(*MouseMove); !ok {
		t.Errorf("second message = %T, want *MouseMove", items[1])
	}
	driver.mu.Lock()
	buttons = append([]int(nil), driver.downButtons...)
	driver.mu.Unlock()
	if len(buttons) != 0 {
		t.Errorf("downButtons after synthesized up = %v, want empty", buttons)
	}
	// Regular MouseDown/MouseUp.
	driver.ProcessMessage(NewMouseDown(nil, 1, 1, 0, 0, 2, false, false, false, nil, nil, nil))
	driver.ProcessMessage(NewMouseUp(nil, 1, 1, 0, 0, 2, false, false, false, nil, nil, nil))
	driver.mu.Lock()
	buttons = append([]int(nil), driver.downButtons...)
	driver.mu.Unlock()
	if len(buttons) != 0 {
		t.Errorf("downButtons after up = %v", buttons)
	}
	atDrain(app)
	// Auto restart.
	if !driver.AutoRestart() {
		t.Error("AutoRestart default should be true")
	}
	driver.SetAutoRestart(false)
	if driver.AutoRestart() {
		t.Error("SetAutoRestart(false) did not apply")
	}
}

func TestDriverWriterThread(t *testing.T) {
	var buffer bytes.Buffer
	writer := txwriterthread.NewWriterThread(&buffer)
	if !writer.Isatty() {
		t.Error("Isatty = false, want true")
	}
	if writer.Fileno() != -1 {
		t.Errorf("Fileno = %d, want -1", writer.Fileno())
	}
	writer.Start()
	writer.Start() // idempotent
	writer.Write("hello")
	writer.Write(" world")
	writer.Flush()
	writer.Stop()
	writer.Stop() // idempotent
	if buffer.String() != "hello world" {
		t.Errorf("written = %q, want %q", buffer.String(), "hello world")
	}
	writer.Write("ignored")
	if buffer.String() != "hello world" {
		t.Errorf("write after stop changed buffer: %q", buffer.String())
	}
}

func TestDriverByteStream(t *testing.T) {
	makePacket := func(kind byte, payload []byte) []byte {
		packet := make([]byte, 5+len(payload))
		packet[0] = kind
		binary.BigEndian.PutUint32(packet[1:5], uint32(len(payload)))
		copy(packet[5:], payload)
		return packet
	}
	stream := NewByteStream()
	data := append(makePacket('D', []byte("hello")), makePacket('M', nil)...)
	// Feed in pieces to exercise buffering.
	packets, err := stream.Feed(data[:3])
	if err != nil {
		t.Fatalf("Feed(partial): %v", err)
	}
	if len(packets) != 0 {
		t.Fatalf("partial feed emitted %d packets", len(packets))
	}
	packets, err = stream.Feed(data[3:10])
	if err != nil {
		t.Fatalf("Feed(part 2): %v", err)
	}
	if len(packets) != 1 {
		t.Fatalf("part 2 emitted %d packets, want 1", len(packets))
	}
	if packets[0].Type != "D" || string(packets[0].Payload) != "hello" {
		t.Errorf("packet = %+v", packets[0])
	}
	packets, err = stream.Feed(data[10:])
	if err != nil {
		t.Fatalf("Feed(part 3): %v", err)
	}
	if len(packets) != 1 || packets[0].Type != "M" || len(packets[0].Payload) != 0 {
		t.Errorf("packets = %+v", packets)
	}
}

func TestDriverWebPacketsAndMeta(t *testing.T) {
	app := NewTextualApp()
	driver := NewWebDriver(app, WithDriverSize(80, 24))
	if !driver.IsWeb() || driver.IsHeadless() {
		t.Error("WebDriver flags incorrect")
	}
	var output bytes.Buffer
	driver.SetOutput(&output)
	driver.Write("hello")
	driver.WriteMeta(map[string]any{"type": "open_url", "url": "https://example.com", "new_tab": true})
	driver.OpenURL("https://example.org", false)
	driver.WriteBinaryEncoded(txbinaryencode.Tuple{"deliver_chunk", "key", []byte{1, 2}})

	// Parse the D packet.
	data := output.Bytes()
	if len(data) < 5 {
		t.Fatalf("output too short: %d", len(data))
	}
	if data[0] != 'D' {
		t.Fatalf("first packet type = %q, want D", data[0])
	}
	size := binary.BigEndian.Uint32(data[1:5])
	if string(data[5:5+size]) != "hello" {
		t.Errorf("D payload = %q", string(data[5:5+size]))
	}
	offset := 5 + int(size)
	if data[offset] != 'M' {
		t.Fatalf("second packet type = %q, want M", data[offset])
	}
	size = binary.BigEndian.Uint32(data[offset+1 : offset+5])
	var meta map[string]any
	if err := json.Unmarshal(data[offset+5:offset+5+int(size)], &meta); err != nil {
		t.Fatalf("meta JSON: %v", err)
	}
	if meta["type"] != "open_url" || meta["url"] != "https://example.com" {
		t.Errorf("meta = %v", meta)
	}
	offset += 5 + int(size)
	if data[offset] != 'M' {
		t.Fatalf("third packet type = %q, want M", data[offset])
	}
	size = binary.BigEndian.Uint32(data[offset+1 : offset+5])
	meta = nil
	if err := json.Unmarshal(data[offset+5:offset+5+int(size)], &meta); err != nil {
		t.Fatalf("open_url JSON: %v", err)
	}
	if meta["url"] != "https://example.org" || meta["new_tab"] != false {
		t.Errorf("open_url meta = %v", meta)
	}
	offset += 5 + int(size)
	if data[offset] != 'P' {
		t.Fatalf("fourth packet type = %q, want P", data[offset])
	}

	// Meta handling.
	atDrain(app)
	if err := driver.OnMeta("resize", map[string]any{"width": float64(100), "height": float64(30)}); err != nil {
		t.Fatalf("OnMeta resize: %v", err)
	}
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("resize posted %d messages, want 1", len(items))
	}
	if resize, ok := items[0].(*Resize); !ok || resize.Size.Width != 100 || resize.Size.Height != 30 {
		t.Errorf("resize message = %T %+v", items[0], items[0])
	}
	if size := driver.Size(); size == nil || size.Width != 100 || size.Height != 30 {
		t.Errorf("driver size after resize = %v", size)
	}
	_ = driver.OnMeta("focus", nil)
	_ = driver.OnMeta("blur", nil)
	_ = driver.OnMeta("quit", nil)
	items = atDrain(app)
	if len(items) != 3 {
		t.Fatalf("focus/blur/quit posted %d messages, want 3", len(items))
	}
	if _, ok := items[0].(*AppFocus); !ok {
		t.Errorf("first = %T, want *AppFocus", items[0])
	}
	if _, ok := items[1].(*AppBlur); !ok {
		t.Errorf("second = %T, want *AppBlur", items[1])
	}
	if _, ok := items[2].(*ExitApp); !ok {
		t.Errorf("third = %T, want *ExitApp", items[2])
	}
	if err := driver.OnMeta("exit", nil); !errors.Is(err, errWebExitInput) {
		t.Errorf("OnMeta(exit) = %v, want errWebExitInput", err)
	}
	if err := driver.OnMeta("unknown", nil); err != nil {
		t.Errorf("OnMeta(unknown) = %v", err)
	}
}

func TestDriverInputReader(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "input-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString("hello input"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	reader := NewInputReaderFromFile(file, 0.05, false)
	defer reader.Close()
	select {
	case chunk, ok := <-reader.Chunks():
		if !ok {
			t.Fatal("chunks closed before data")
		}
		if string(chunk) != "hello input" {
			t.Errorf("chunk = %q, want %q", string(chunk), "hello input")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for input chunk")
	}
	// Channel closes at EOF.
	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-reader.Chunks():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("chunks channel was not closed at EOF")
		}
	}
}

func TestDriverInputReaderStub(t *testing.T) {
	reader := newStubInputReader()
	select {
	case _, ok := <-reader.Chunks():
		if ok {
			t.Error("stub reader yielded data")
		}
	case <-time.After(time.Second):
		t.Error("stub reader chunks not closed")
	}
	reader.Close()
	reader.Close()
}

func TestDriverPlatformFactoryAndInline(t *testing.T) {
	app := NewTextualApp()
	factory := app.getDriverClass()
	if factory == nil {
		t.Fatal("getDriverClass returned nil")
	}
	driver := factory(app)
	if driver == nil {
		t.Fatal("driver factory returned nil")
	}
	if driver.App() != app {
		t.Error("driver.App() != app")
	}
	inline := NewLinuxInlineDriver(app, WithDriverSize(50, 10))
	if !inline.IsInline() || inline.IsHeadless() || inline.IsWeb() {
		t.Error("LinuxInlineDriver flags incorrect")
	}
	if inline.App() != app {
		t.Error("inline driver App() != app")
	}
}

// ---------------------------------------------------------------------------
// Startup ordering, deterministic startup and HandleException consistency
// ---------------------------------------------------------------------------

type atOrderApp struct {
	App
	mu     sync.Mutex
	events []string
	widget *atOrderWidget
	// screen is created lazily by DOMDefaultScreen.
	screen *atOrderScreen
}

type atOrderScreen struct {
	Screen
	app *atOrderApp
}

type atOrderWidget struct {
	Widget
	app *atOrderApp
}

func (a *atOrderApp) record(event string) {
	a.mu.Lock()
	a.events = append(a.events, event)
	a.mu.Unlock()
}

func (a *atOrderApp) snapshotEvents() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.events...)
}

func (a *atOrderApp) DOMDefaultScreen() any {
	if a.screen == nil {
		screen := &atOrderScreen{app: a}
		screen.Init(screen)
		a.screen = screen
	}
	return a.screen
}

func (a *atOrderApp) Compose() []any {
	if a.widget == nil {
		a.widget = &atOrderWidget{app: a}
		a.widget.Init(a.widget, WithID("ordered-child"))
	}
	return []any{a.widget}
}

func (a *atOrderApp) OnMount(event *Mount) {
	a.record("app.OnMount")
}

func (s *atOrderScreen) OnMount(event *Mount) {
	s.app.record("screen.OnMount")
	s.Screen.OnMount(event)
}

func (s *atOrderScreen) OnScreenResume(event *ScreenResume) {
	s.app.record("screen.ScreenResume")
	s.Screen.OnScreenResume(event)
}

func (w *atOrderWidget) OnMount(event *Mount) {
	w.app.record("child.OnMount")
}

func TestAppStartupOrderingAndDeterminism(t *testing.T) {
	want := []string{"child.OnMount", "app.OnMount", "screen.OnMount", "screen.ScreenResume"}
	for run := 0; run < 3; run++ {
		app := &atOrderApp{}
		app.Init(app)
		var orderDuringReady []string
		err := app.RunTest(func(pilot *Pilot) error {
			for frame := 0; frame < 20; frame++ {
				if len(app.snapshotEvents()) > 0 {
					break
				}
				if pauseErr := pilot.Pause(0.005); pauseErr != nil {
					return pauseErr
				}
			}
			orderDuringReady = app.snapshotEvents()
			if app.widget == nil || !app.IsMounted(app.widget) {
				return errors.New("composed widget was not mounted")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("run %d: RunTest: %v", run, err)
		}
		if strings.Join(orderDuringReady, ",") != strings.Join(want, ",") {
			t.Fatalf("run %d: startup order = %v, want %v", run, orderDuringReady, want)
		}
		if strings.Join(app.snapshotEvents(), ",") != strings.Join(want, ",") {
			// ScreenResume may occur again on shutdown/exit in some paths; only the
			// startup prefix is required to be exact.
			events := app.snapshotEvents()
			if len(events) < len(want) || strings.Join(events[:len(want)], ",") != strings.Join(want, ",") {
				t.Fatalf("run %d: final startup prefix = %v, want prefix %v", run, events, want)
			}
		}
		if got := app.snapshotEvents(); len(got) != len(want) {
			t.Fatalf("run %d: startup events = %v, want exactly %v", run, got, want)
		}
	}
}

func TestAppHandleExceptionLockConsistency(t *testing.T) {
	app := &App{}
	app.Init(app)

	errs := make([]error, 16)
	for i := range errs {
		errs[i] = fmt.Errorf("concurrent failure %d", i)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, err := range errs {
		wg.Add(1)
		go func(err error) {
			defer wg.Done()
			<-start
			app.HandleException(err)
		}(err)
	}
	close(start)
	wg.Wait()

	recorded := app.Exception()
	if recorded == nil {
		t.Fatal("Exception() = nil after HandleException")
	}
	found := false
	for _, err := range errs {
		if recorded.Error() == err.Error() {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Exception() = %v, want one of the handled errors", recorded)
	}
	code := app.ReturnCode()
	if code == nil || *code != 1 {
		t.Errorf("ReturnCode() = %v, want 1 after HandleException", code)
	}
}

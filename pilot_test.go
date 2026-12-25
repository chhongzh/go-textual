package textual

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Unit tests (no running app)
// ---------------------------------------------------------------------------

func TestPilotErrorTypes(t *testing.T) {
	outOfBounds := NewOutOfBounds()
	if outOfBounds.Error() != "Target offset is outside of currently-visible screen region." {
		t.Errorf("default OutOfBounds message = %q", outOfBounds.Error())
	}
	custom := NewOutOfBounds("custom bounds")
	if custom.Error() != "custom bounds" || custom.Message != "custom bounds" {
		t.Errorf("custom OutOfBounds = %q", custom.Error())
	}
	var nilOutOfBounds *OutOfBounds
	if nilOutOfBounds.Error() != "" {
		t.Errorf("nil OutOfBounds.Error() = %q", nilOutOfBounds.Error())
	}
	var target error = custom
	var asOutOfBounds *OutOfBounds
	if !errors.As(target, &asOutOfBounds) || asOutOfBounds != custom {
		t.Error("errors.As did not match *OutOfBounds")
	}

	timeout := NewWaitForScreenTimeout()
	if timeout.Error() != "Timed out while waiting for widgets to process pending messages." {
		t.Errorf("default WaitForScreenTimeout message = %q", timeout.Error())
	}
	customTimeout := NewWaitForScreenTimeout("too slow")
	if customTimeout.Error() != "too slow" {
		t.Errorf("custom WaitForScreenTimeout = %q", customTimeout.Error())
	}
	var nilTimeout *WaitForScreenTimeout
	if nilTimeout.Error() != "" {
		t.Errorf("nil WaitForScreenTimeout.Error() = %q", nilTimeout.Error())
	}
	emptyOutOfBounds := &OutOfBounds{}
	if emptyOutOfBounds.Error() != "Target offset is outside of currently-visible screen region." {
		t.Errorf("empty OutOfBounds message = %q", emptyOutOfBounds.Error())
	}
	emptyTimeout := &WaitForScreenTimeout{}
	if emptyTimeout.Error() != "Timed out while waiting for widgets to process pending messages." {
		t.Errorf("empty WaitForScreenTimeout message = %q", emptyTimeout.Error())
	}
}

func TestPilotConstructionAndContext(t *testing.T) {
	app := &App{}
	pilot := NewPilot(app)
	if pilot.App != app {
		t.Error("NewPilot should store app")
	}
	if pilot.Context() != context.Background() {
		t.Error("default context should be context.Background()")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	withContext := NewPilotWithContext(ctx, app)
	if withContext.Context() != ctx {
		t.Error("NewPilotWithContext did not retain the context")
	}
	if withContext.App != app {
		t.Error("NewPilotWithContext did not store app")
	}

	var nilPilot *Pilot
	if nilPilot.Context() != context.Background() {
		t.Error("nil Pilot context should default to context.Background()")
	}
}

func TestPilotNilAppAndNilReceiverErrors(t *testing.T) {
	// Press with no keys is a no-op even without an app.
	var nilPilot *Pilot
	if err := nilPilot.Press(); err != nil {
		t.Errorf("nil Pilot.Press() = %v, want nil", err)
	}
	pilotNoApp := NewPilot(nil)
	if err := pilotNoApp.Press(); err != nil {
		t.Errorf("Press() without app = %v, want nil", err)
	}

	for name, call := range map[string]func(*Pilot) error{
		"Pause":                      func(p *Pilot) error { return p.Pause() },
		"WaitForAnimation":           func(p *Pilot) error { return p.WaitForAnimation() },
		"WaitForScheduledAnimations": func(p *Pilot) error { return p.WaitForScheduledAnimations() },
		"WaitForIdle":                func(p *Pilot) error { return p.WaitForIdle() },
		"WaitForRefresh":             func(p *Pilot) error { return p.WaitForRefresh() },
		"Exit":                       func(p *Pilot) error { return p.Exit(nil) },
		"ResizeTerminal":             func(p *Pilot) error { return p.ResizeTerminal(80, 24) },
		"Press":                      func(p *Pilot) error { return p.Press("a") },
		"Hover":                      func(p *Pilot) error { return p.Hover("#w") },
	} {
		if err := call(nilPilot); err == nil {
			t.Errorf("nil Pilot.%s expected error", name)
		}
		if err := call(NewPilot(nil)); err == nil {
			t.Errorf("NewPilot(nil).%s expected error", name)
		}
	}

	if ok, err := nilPilot.MouseDown(nil); err == nil || ok {
		t.Errorf("nil Pilot.MouseDown = %v, %v; want false, error", ok, err)
	}
	if ok, err := pilotNoApp.HoverWidget(nil); err == nil || ok {
		t.Errorf("HoverWidget without app = %v, %v; want false, error", ok, err)
	}
	if ok, err := pilotNoApp.Click(nil); err == nil || ok {
		t.Errorf("Click without app = %v, %v; want false, error", ok, err)
	}

	// A pilot with an app that has no screens returns NoScreen from screen().
	emptyApp := &App{}
	if _, err := NewPilot(emptyApp).screen(); err == nil {
		t.Error("screen() without screens expected error")
	}
	if ok, err := NewPilot(emptyApp).WaitForScreen(); err != nil || ok {
		t.Errorf("WaitForScreen() without screens = %v, %v; want false, nil", ok, err)
	}
}

func TestPilotMouseOptions(t *testing.T) {
	defaults := newMouseOptions(1, nil)
	if defaults.button != 1 || defaults.times != 1 || defaults.offset != (txgeom.Offset{}) || defaults.shift || defaults.meta || defaults.control {
		t.Errorf("default mouseOptions = %+v", defaults)
	}

	cases := []struct {
		name    string
		options []MouseOption
		want    mouseOptions
	}{
		{
			name:    "offset",
			options: []MouseOption{WithMouseOffset(txgeom.Offset{X: 3, Y: 4})},
			want:    mouseOptions{offset: txgeom.Offset{X: 3, Y: 4}, button: 1, times: 1},
		},
		{
			name:    "offset xy",
			options: []MouseOption{WithMouseOffsetXY(5, 6)},
			want:    mouseOptions{offset: txgeom.Offset{X: 5, Y: 6}, button: 1, times: 1},
		},
		{
			name:    "last offset wins",
			options: []MouseOption{WithMouseOffset(txgeom.Offset{X: 1, Y: 2}), WithMouseOffsetXY(7, 8), WithMouseOffset(txgeom.Offset{X: 9, Y: 10})},
			want:    mouseOptions{offset: txgeom.Offset{X: 9, Y: 10}, button: 1, times: 1},
		},
		{
			name:    "modifiers",
			options: []MouseOption{WithMouseShift(true), WithMouseMeta(true), WithMouseControl(true)},
			want:    mouseOptions{shift: true, meta: true, control: true, button: 1, times: 1},
		},
		{
			name:    "button and times",
			options: []MouseOption{WithMouseButton(3), WithMouseTimes(2)},
			want:    mouseOptions{button: 3, times: 2},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := newMouseOptions(1, tc.options)
			if got != tc.want {
				t.Errorf("newMouseOptions = %+v, want %+v", got, tc.want)
			}
		})
	}

	hover := newMouseOptions(0, nil)
	if hover.button != 0 {
		t.Errorf("hover default button = %d, want 0", hover.button)
	}
	// nil options are ignored.
	if got := newMouseOptions(1, []MouseOption{nil}); got != defaults {
		t.Errorf("nil option changed defaults: %+v", got)
	}
}

func TestPilotMouseMessageArguments(t *testing.T) {
	cases := []struct {
		name   string
		region txgeom.Region
		offset txgeom.Offset
		want   txgeom.Offset
	}{
		{"origin", txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}, txgeom.Offset{}, txgeom.Offset{X: 0, Y: 0}},
		{"widget offset", txgeom.Region{X: 10, Y: 20, Width: 5, Height: 5}, txgeom.Offset{X: 3, Y: 4}, txgeom.Offset{X: 13, Y: 24}},
		{"negative offset", txgeom.Region{X: 2, Y: 3, Width: 5, Height: 5}, txgeom.Offset{X: -1, Y: -2}, txgeom.Offset{X: 1, Y: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := screenTestRegionTarget{region: tc.region}
			if got := pilotMouseMessageArguments(target, tc.offset); got != tc.want {
				t.Errorf("pilotMouseMessageArguments = %v, want %v", got, tc.want)
			}
		})
	}
	// Missing Region yields zero offset plus the given offset.
	if got := pilotMouseMessageArguments(struct{}{}, txgeom.Offset{X: 1, Y: 1}); got != (txgeom.Offset{X: 1, Y: 1}) {
		t.Errorf("no Region: %v", got)
	}
}

// pilotTestFakeApp creates an App whose screen stack contains screen. It is not
// running: only screen lookup and synchronous Pilot validation are exercised.
func pilotTestFakeApp(screen any) *App {
	app := &App{}
	app.screenStacks = map[string][]any{"_default": {screen}}
	app.currentMode = "_default"
	return app
}

func TestPilotResolveMouseTarget(t *testing.T) {
	screen := newScreenTestScreen()
	widget := screenTestFocusWidget("w", true)
	typed := newScreenTestTypedWidget("typed")
	screenTestAddChildren(t, screen, widget, typed)
	app := pilotTestFakeApp(screen)
	pilot := NewPilot(app)

	resolvedScreen, err := pilot.screen()
	if err != nil || !screenSameWidget(resolvedScreen, screen) {
		t.Fatalf("pilot.screen() = %v, %v", resolvedScreen, err)
	}

	target, err := pilotResolveMouseTarget(screen, nil)
	if err != nil || !screenSameWidget(target, screen) {
		t.Errorf("nil target = %v, %v; want screen", target, err)
	}
	target, err = pilotResolveMouseTarget(screen, widget)
	if err != nil || !screenSameWidget(target, widget) {
		t.Errorf("widget target = %v, %v; want widget", target, err)
	}
	target, err = pilotResolveMouseTarget(screen, "#w")
	if err != nil || !screenSameWidget(target, widget) {
		t.Errorf("#w target = %v, %v; want widget", target, err)
	}
	target, err = pilotResolveMouseTarget(screen, typed)
	if err != nil || !screenSameWidget(target, typed) {
		t.Errorf("typed widget target = %v, %v; want typed", target, err)
	}
	target, err = pilotResolveMouseTarget(screen, reflect.TypeOf(ScreenTestTypedWidget{}))
	if err != nil || !screenSameWidget(target, typed) {
		t.Errorf("type target = %v, %v; want typed", target, err)
	}
	target, err = pilotResolveMouseTarget(screen, (*ScreenTestTypedWidget)(nil))
	if err != nil || !screenSameWidget(target, typed) {
		t.Errorf("nil typed pointer target = %v, %v; want typed", target, err)
	}
	if _, err := pilotResolveMouseTarget(screen, "#missing"); err == nil {
		t.Error("#missing target expected error")
	}
}

func TestPilotMouseOutOfBoundsAndTargetErrors(t *testing.T) {
	screen := newScreenTestScreen()
	widget := screenTestFocusWidget("w", true)
	screenTestAddChildren(t, screen, widget)
	pilot := NewPilot(pilotTestFakeApp(screen))

	// The fake screen has size 0x0, so every offset is out of bounds.
	ok, err := pilot.MouseDown(nil, WithMouseOffsetXY(200, 0))
	if ok {
		t.Error("MouseDown out of bounds returned true")
	}
	var outOfBounds *OutOfBounds
	if !errors.As(err, &outOfBounds) {
		t.Errorf("MouseDown out of bounds error = %T (%v), want *OutOfBounds", err, err)
	}

	ok, err = pilot.Click("#w", WithMouseOffsetXY(200, 0))
	if ok {
		t.Error("Click out of bounds returned true")
	}
	if !errors.As(err, &outOfBounds) {
		t.Errorf("Click out of bounds error = %T (%v), want *OutOfBounds", err, err)
	}

	for name, call := range map[string]func() (bool, error){
		"mouse_down": func() (bool, error) { return pilot.MouseDown("#missing") },
		"mouse_up":   func() (bool, error) { return pilot.MouseUp("#missing") },
		"click":      func() (bool, error) { return pilot.Click("#missing") },
		"double":     func() (bool, error) { return pilot.DoubleClick("#missing") },
		"triple":     func() (bool, error) { return pilot.TripleClick("#missing") },
	} {
		if ok, err := call(); err == nil || ok {
			t.Errorf("%s with missing selector = %v, %v; want error", name, ok, err)
		}
	}
}

func TestPilotWaitForScreenWithoutRunningApp(t *testing.T) {
	screen := newScreenTestScreen()
	app := pilotTestFakeApp(screen)

	// Pumps are not running, so the scheduled callbacks are never processed.
	pilot := NewPilot(app)
	ok, err := pilot.waitForScreen(0.01)
	if ok {
		t.Error("waitForScreen with non-running pumps returned true")
	}
	var timeout *WaitForScreenTimeout
	if !errors.As(err, &timeout) {
		t.Errorf("waitForScreen timeout error = %T (%v), want *WaitForScreenTimeout", err, err)
	}

	// Zero timeout still reports a timeout when callbacks remain pending.
	ok, err = pilot.waitForScreen(0)
	if ok || !errors.As(err, &timeout) {
		t.Errorf("waitForScreen(0) = %v, %v; want false, *WaitForScreenTimeout", ok, err)
	}

	// An exception closes the wait early and reports false.
	app2 := pilotTestFakeApp(newScreenTestScreen())
	exception := make(chan struct{})
	close(exception)
	app2.exceptionEvent = exception
	pilot2 := NewPilot(app2)
	ok, err = pilot2.waitForScreen(1.0)
	if ok || err != nil {
		t.Errorf("waitForScreen with exception = %v, %v; want false, nil", ok, err)
	}

	// A cancelled context aborts the wait.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pilot3 := NewPilotWithContext(ctx, pilotTestFakeApp(newScreenTestScreen()))
	ok, err = pilot3.waitForScreen(1.0)
	if ok || !errors.Is(err, context.Canceled) {
		t.Errorf("waitForScreen with cancelled context = %v, %v; want false, context.Canceled", ok, err)
	}
	if ok, err := pilot3.WaitForScreen(1.0); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForScreen with cancelled context = %v, %v", ok, err)
	}
}

func TestPilotPauseContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	app := pilotTestFakeApp(newScreenTestScreen())
	pilot := NewPilotWithContext(ctx, app)
	// waitForScreen has background checks but with a cancelled context the
	// select is resolved by ctx.Done().
	if err := pilot.Pause(); !errors.Is(err, context.Canceled) {
		t.Errorf("Pause with cancelled context = %v, want context.Canceled", err)
	}
}

func TestPilotResizeTerminalUpdatesHeadlessDriver(t *testing.T) {
	app := &App{}
	driver := NewHeadlessDriver(app, WithDriverSize(80, 24))
	app.driver = driver

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pilot := NewPilotWithContext(ctx, app)

	err := pilot.ResizeTerminal(100, 30)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("ResizeTerminal with cancelled context = %v, want context.Canceled", err)
	}
	// The headless driver's inherent size is updated before posting Resize.
	if size := driver.Size(); size == nil || *size != (txgeom.Size{Width: 100, Height: 30}) {
		t.Errorf("driver size = %v, want 100x30", size)
	}
	if got := app.Size(); got != (txgeom.Size{Width: 100, Height: 30}) {
		t.Errorf("app.Size() = %v, want 100x30", got)
	}

	// The posted Resize message carries the new size.
	app.ensureInit()
	item, ok := app.queue.tryGet()
	if !ok {
		t.Fatal("Resize message was not posted to the app")
	}
	resize, ok := item.message.(*Resize)
	if !ok {
		t.Fatalf("posted message = %T, want *Resize", item.message)
	}
	if resize.Size != (txgeom.Size{Width: 100, Height: 30}) || resize.VirtualSize != (txgeom.Size{Width: 100, Height: 30}) {
		t.Errorf("Resize sizes = %v / %v", resize.Size, resize.VirtualSize)
	}

	// Non-headless (nil) drivers still receive the Resize message.
	app2 := &App{}
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	pilot2 := NewPilotWithContext(ctx2, app2)
	if err := pilot2.ResizeTerminal(40, 10); !errors.Is(err, context.Canceled) {
		t.Errorf("ResizeTerminal with cancelled context = %v", err)
	}
	app2.ensureInit()
	item, ok = app2.queue.tryGet()
	if !ok {
		t.Fatal("Resize message was not posted without a driver")
	}
	resize, ok = item.message.(*Resize)
	if !ok || resize.Size != (txgeom.Size{Width: 40, Height: 10}) {
		t.Errorf("posted message = %#v", item.message)
	}
}

func TestPilotPressKeysViaDriver(t *testing.T) {
	app := &App{}
	driver := NewHeadlessDriver(app, WithDriverSize(80, 24))
	app.driver = driver
	pilot := NewPilot(app)

	keys := []string{"a", "?", "enter", "wait:1"}
	if err := pilot.pressKeysViaDriver(keys); err != nil {
		t.Fatalf("pressKeysViaDriver(%v) error = %v", keys, err)
	}

	app.ensureInit()
	var events []*Key
	for {
		item, ok := app.queue.tryGet()
		if !ok {
			break
		}
		if key, ok := item.message.(*Key); ok {
			events = append(events, key)
		}
	}
	if len(events) != 3 {
		t.Fatalf("received %d key events, want 3", len(events))
	}
	if events[0].Key != "a" || events[0].Character == nil || *events[0].Character != "a" {
		t.Errorf("first key = %+v (char=%v)", events[0], events[0].Character)
	}
	if events[1].Key != "question_mark" || events[1].Character == nil || *events[1].Character != "?" {
		t.Errorf("second key = %+v (char=%v)", events[1], events[1].Character)
	}
	if events[2].Key != "enter" || events[2].Character != nil {
		t.Errorf("third key = %+v (char=%v)", events[2], events[2].Character)
	}
	for _, event := range events {
		if event.Sender() == nil {
			t.Errorf("key %q has no sender", event.Key)
		}
	}

	// Invalid wait keys report an error.
	if err := pilot.pressKeysViaDriver([]string{"wait:abc"}); err == nil {
		t.Error("pressKeysViaDriver(wait:abc) expected error")
	}
}

func TestPilotPressKeysWithoutDriver(t *testing.T) {
	pilot := NewPilot(&App{})
	if err := pilot.pressKeysViaDriver([]string{"a"}); err == nil {
		t.Error("pressKeysViaDriver without driver expected error")
	}
}

func TestPilotPressNoKeysDoesNotTouchApp(t *testing.T) {
	app := pilotTestFakeApp(newScreenTestScreen())
	pilot := NewPilot(app)
	if err := pilot.Press(); err != nil {
		t.Errorf("Press() = %v, want nil", err)
	}
}

// ---------------------------------------------------------------------------
// Integration tests (require App.RunTest)
// ---------------------------------------------------------------------------

// pilotTestButton records the mouse events it receives.
type pilotTestButton struct {
	Widget
	clicks     []*Click
	mouseDowns int
	mouseUps   int
	mouseMoves int
}

func newPilotTestButton(id string) *pilotTestButton {
	button := &pilotTestButton{}
	button.Init(button, WithID(id))
	button.CanFocus = true
	return button
}

func (b *pilotTestButton) OnClick(event *Click)     { b.clicks = append(b.clicks, event) }
func (b *pilotTestButton) OnMouseDown(_ *MouseDown) { b.mouseDowns++ }
func (b *pilotTestButton) OnMouseUp(_ *MouseUp)     { b.mouseUps++ }
func (b *pilotTestButton) OnMouseMove(_ *MouseMove) { b.mouseMoves++ }

// pilotTestScreen composes the given widgets.
type pilotTestScreen struct {
	Screen
	widgets []any
}

func newPilotTestScreen(widgets ...any) *pilotTestScreen {
	screen := &pilotTestScreen{widgets: widgets}
	screen.Init(screen)
	return screen
}

func (s *pilotTestScreen) Compose() []any { return s.widgets }

// pilotTestApp is a minimal App used to drive Pilot through App.RunTest.
type pilotTestApp struct {
	App
	screen    any
	keys      []string
	keyEvents []*Key
}

func newPilotTestApp(screen any) *pilotTestApp {
	app := &pilotTestApp{screen: screen}
	app.Init(app)
	return app
}

func (a *pilotTestApp) DOMDefaultScreen() any { return a.screen }

func (a *pilotTestApp) OnKey(event *Key) {
	a.keys = append(a.keys, event.Key)
	a.keyEvents = append(a.keyEvents, event)
}

func TestPilotRunTestPlainApp(t *testing.T) {
	app := NewApplication()
	var resized txgeom.Size
	err := app.RunTest(func(pilot *Pilot) error {
		if pilot.App == nil {
			t.Error("pilot.App is nil")
		}
		screen, err := pilot.screen()
		if err != nil {
			return err
		}
		if screen == nil {
			t.Error("current screen is nil")
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := pilot.Press("a", "b"); err != nil {
			return err
		}
		if err := pilot.PressKey("c"); err != nil {
			return err
		}
		pauseStart := time.Now()
		if err := pilot.Pause(0.002); err != nil {
			return err
		}
		if elapsed := time.Since(pauseStart); elapsed < time.Millisecond {
			t.Errorf("Pause(0.002) returned too quickly: %v", elapsed)
		}
		if err := pilot.Pause(0); err != nil {
			return err
		}
		if err := pilot.Hover("#missing"); err == nil {
			t.Error("Hover(#missing) expected error")
		}
		if err := pilot.ResizeTerminal(100, 30); err != nil {
			return err
		}
		resized = app.Size()
		if err := pilot.WaitForAnimation(); err != nil {
			return err
		}
		if err := pilot.WaitForScheduledAnimations(); err != nil {
			return err
		}
		if err := pilot.WaitForIdle(); err != nil {
			return err
		}
		if err := pilot.WaitForRefresh(); err != nil {
			return err
		}
		if err := pilot.Hover(""); err != nil {
			return err
		}
		return pilot.Exit("done")
	}, WithRunTestHeadless(true), WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest error = %v", err)
	}
	if resized != (txgeom.Size{Width: 100, Height: 30}) {
		t.Errorf("app size after ResizeTerminal = %v, want 100x30", resized)
	}
	if app.ReturnValue() != "done" {
		t.Errorf("app return value = %#v, want done", app.ReturnValue())
	}
}

func TestPilotRunTestInteraction(t *testing.T) {
	button := newPilotTestButton("button")
	screen := newPilotTestScreen(button)
	app := newPilotTestApp(screen)

	err := app.RunTest(func(pilot *Pilot) error {
		// Key press is dispatched to the app.
		if err := pilot.Press("a", "enter"); err != nil {
			return err
		}
		if err := pilot.PressKey("z"); err != nil {
			return err
		}
		if !reflect.DeepEqual(app.keys, []string{"a", "enter", "z"}) {
			t.Errorf("app keys = %v, want [a enter z]", app.keys)
		}

		// Click the button at an offset inside it.
		ok, err := pilot.Click("#button", WithMouseOffsetXY(1, 1))
		if err != nil {
			return err
		}
		if !ok {
			t.Error("Click(#button) landed on the wrong widget")
		}
		if len(button.clicks) != 1 {
			t.Errorf("button clicks = %d, want 1", len(button.clicks))
		}
		if button.mouseDowns != 1 || button.mouseUps != 1 {
			t.Errorf("button down/up = %d/%d, want 1/1", button.mouseDowns, button.mouseUps)
		}
		if pilot.App.MousePosition() != (txgeom.Offset{X: 1, Y: 1}) {
			t.Errorf("app mouse position = %v", pilot.App.MousePosition())
		}

		// Double click produces chain 1 then chain 2.
		if _, err := pilot.DoubleClick("#button", WithMouseOffsetXY(1, 1)); err != nil {
			return err
		}
		if len(button.clicks) != 3 {
			t.Fatalf("button clicks after double click = %d, want 3", len(button.clicks))
		}
		if button.clicks[1].Chain != 1 || button.clicks[2].Chain != 2 {
			t.Errorf("double click chains = %d, %d; want 1, 2", button.clicks[1].Chain, button.clicks[2].Chain)
		}

		// Triple click produces chain 1, 2, 3.
		if _, err := pilot.TripleClick("#button", WithMouseOffsetXY(1, 1)); err != nil {
			return err
		}
		if len(button.clicks) != 6 {
			t.Fatalf("button clicks after triple click = %d, want 6", len(button.clicks))
		}
		if button.clicks[3].Chain != 1 || button.clicks[4].Chain != 2 || button.clicks[5].Chain != 3 {
			t.Errorf("triple click chains = %d, %d, %d; want 1, 2, 3",
				button.clicks[3].Chain, button.clicks[4].Chain, button.clicks[5].Chain)
		}

		// MouseDown / MouseUp / HoverWidget.
		if ok, err := pilot.MouseDown("#button", WithMouseOffsetXY(1, 1)); err != nil || !ok {
			return err
		}
		if ok, err := pilot.MouseUp("#button", WithMouseOffsetXY(1, 1)); err != nil || !ok {
			return err
		}
		if ok, err := pilot.HoverWidget("#button", WithMouseOffsetXY(1, 1)); err != nil || !ok {
			return err
		}
		if button.mouseMoves == 0 {
			t.Error("button did not receive a MouseMove from hover")
		}

		// Hover(selector) is the string shorthand for HoverWidget.
		movesBefore := button.mouseMoves
		if err := pilot.Hover("#button"); err != nil {
			return err
		}
		if button.mouseMoves <= movesBefore {
			t.Errorf("button mouse moves after Hover(#button) = %d, want > %d", button.mouseMoves, movesBefore)
		}

		// Clicking with an explicit widget instance.
		if ok, err := pilot.Click(button, WithMouseOffsetXY(1, 1)); err != nil || !ok {
			t.Errorf("Click(button) = %v, %v; want true, nil", ok, err)
			return err
		}
		if len(button.clicks) != 7 {
			t.Errorf("button clicks after instance click = %d, want 7", len(button.clicks))
		}

		return pilot.Exit(nil)
	}, WithRunTestHeadless(true), WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest error = %v", err)
	}
}

func TestPilotRunTestOutOfBoundsIsError(t *testing.T) {
	button := newPilotTestButton("button")
	app := newPilotTestApp(newPilotTestScreen(button))
	err := app.RunTest(func(pilot *Pilot) error {
		_, err := pilot.Click("#button", WithMouseOffsetXY(500, 500))
		var outOfBounds *OutOfBounds
		if !errors.As(err, &outOfBounds) {
			t.Errorf("Click out of bounds error = %T (%v), want *OutOfBounds", err, err)
		}
		return pilot.Exit(nil)
	}, WithRunTestHeadless(true), WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest error = %v", err)
	}
}

func TestPilotRunTestTimeoutError(t *testing.T) {
	// Verify the helper surfaces a WaitForScreenTimeout when the app is not
	// processing messages. This uses the unit-level fake app rather than
	// RunTest to keep the test deterministic.
	app := pilotTestFakeApp(newScreenTestScreen())
	pilot := NewPilot(app)
	start := time.Now()
	ok, err := pilot.waitForScreen(0.02)
	elapsed := time.Since(start)
	if ok {
		t.Fatal("waitForScreen returned true")
	}
	var timeout *WaitForScreenTimeout
	if !errors.As(err, &timeout) {
		t.Fatalf("error = %T (%v), want *WaitForScreenTimeout", err, err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("waitForScreen took too long: %v", elapsed)
	}
}

func TestPilotSleep(t *testing.T) {
	// Zero and negative durations yield without sleeping.
	for _, seconds := range []float64{0, -1} {
		start := time.Now()
		if err := pilotSleep(context.Background(), seconds); err != nil {
			t.Errorf("pilotSleep(%v) = %v", seconds, err)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Errorf("pilotSleep(%v) took %v", seconds, elapsed)
		}
	}

	// Positive durations sleep for at least the requested time.
	start := time.Now()
	if err := pilotSleep(context.Background(), 0.005); err != nil {
		t.Errorf("pilotSleep(0.005) = %v", err)
	}
	if elapsed := time.Since(start); elapsed < time.Millisecond {
		t.Errorf("pilotSleep(0.005) returned too quickly: %v", elapsed)
	}

	// A cancelled context aborts a sleep.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := pilotSleep(ctx, 1.0); !errors.Is(err, context.Canceled) {
		t.Errorf("pilotSleep(cancelled) = %v, want context.Canceled", err)
	}
	if err := pilotSleep(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("pilotSleep(cancelled, 0) = %v, want context.Canceled", err)
	}
}

func TestPilotGetWidgetAtFallbacks(t *testing.T) {
	screen := newScreenTestScreen()
	app := pilotTestFakeApp(screen)

	// The fake screen has an empty compositor, so both the app-level and
	// screen-level lookups report an error.
	if _, err := pilotGetWidgetAt(app, screen, txgeom.Offset{X: 1, Y: 1}); err == nil {
		t.Error("pilotGetWidgetAt(app) expected error on empty compositor")
	}
	if _, err := pilotGetWidgetAt(nil, screen, txgeom.Offset{X: 1, Y: 1}); err == nil {
		t.Error("pilotGetWidgetAt(nil app) expected error on empty compositor")
	}
	// A non-screen value without a compositor also errors.
	if _, err := pilotGetWidgetAt(nil, struct{}{}, txgeom.Offset{}); err == nil {
		t.Error("pilotGetWidgetAt(struct) expected error")
	}
}

func TestPilotAnimatorAndExceptionEvent(t *testing.T) {
	var nilPilot *Pilot
	if nilPilot.animator() != nil {
		t.Error("nil Pilot.animator() should be nil")
	}
	if nilPilot.exceptionEvent() != nil {
		t.Error("nil Pilot.exceptionEvent() should be nil")
	}
	if NewPilot(nil).animator() != nil {
		t.Error("NewPilot(nil).animator() should be nil")
	}
	if NewPilot(nil).exceptionEvent() != nil {
		t.Error("NewPilot(nil).exceptionEvent() should be nil")
	}

	app := &App{}
	pilot := NewPilot(app)
	if pilot.animator() != nil {
		t.Error("zero App animator should be nil")
	}
	if pilot.exceptionEvent() != nil {
		t.Error("zero App exceptionEvent should be nil")
	}

	animator := NewAnimator(app)
	app.animator = animator
	if got := pilot.animator(); got != animator {
		t.Errorf("pilot.animator() = %v, want %v", got, animator)
	}
	exception := make(chan struct{})
	app.exceptionEvent = exception
	if got := pilot.exceptionEvent(); got != exception {
		t.Errorf("pilot.exceptionEvent() = %v, want %v", got, exception)
	}
}

func TestPilotWaitForRefreshCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pilot := NewPilotWithContext(ctx, pilotTestFakeApp(newScreenTestScreen()))
	if err := pilot.WaitForRefresh(); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForRefresh with cancelled context = %v, want context.Canceled", err)
	}
	if err := pilot.WaitForIdle(); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForIdle with cancelled context = %v, want context.Canceled", err)
	}
	if err := pilot.WaitForAnimation(); err != nil {
		t.Errorf("WaitForAnimation without animator = %v, want nil", err)
	}
	if err := pilot.WaitForScheduledAnimations(); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForScheduledAnimations with cancelled context = %v, want context.Canceled", err)
	}
	if err := pilot.Exit(nil); !errors.Is(err, context.Canceled) {
		t.Errorf("Exit with cancelled context = %v, want context.Canceled", err)
	}
}

func TestPilotRunOnPumpBranches(t *testing.T) {
	ctx := context.Background()
	if err := pilotRunOnPump(ctx, nil, nil); err != nil {
		t.Errorf("pilotRunOnPump(nil, nil) = %v", err)
	}
	ran := false
	if err := pilotRunOnPump(ctx, nil, func() { ran = true }); err != nil || !ran {
		t.Errorf("pilotRunOnPump(nil pump) = %v, ran=%v", err, ran)
	}

	// Inline when the pump is the active message pump.
	pump := screenTestNewPump()
	pump.SetRunning(true)
	pop := pushActiveMessagePump(pump)
	activeRan := false
	err := pilotRunOnPump(ctx, pump, func() {
		activeRan = true
		if currentActiveMessagePump() != pump {
			t.Error("callback should run with pump active")
		}
	})
	pop()
	pump.SetRunning(false)
	if err != nil || !activeRan {
		t.Errorf("pilotRunOnPump(active pump) = %v, ran=%v", err, activeRan)
	}

	// Inline fallback when CallLater refuses the callback (closing pump).
	closing := screenTestNewPump()
	closing.SetRunning(true)
	closing.SetClosing(true)
	closingRan := false
	if err := pilotRunOnPump(ctx, closing, func() { closingRan = true }); err != nil || !closingRan {
		t.Errorf("pilotRunOnPump(closing pump) = %v, ran=%v", err, closingRan)
	}
	closing.SetRunning(false)

	// runOnScreenPump with no pump and with a non-running pump runs inline.
	pilot := NewPilot(nil)
	screenRuns := 0
	if err := pilot.runOnScreenPump(nil, func() { screenRuns++ }); err != nil || screenRuns != 1 {
		t.Errorf("runOnScreenPump(nil) = %v, runs=%d", err, screenRuns)
	}
	screen := newScreenTestScreen()
	if err := pilot.runOnScreenPump(screen, func() { screenRuns++ }); err != nil || screenRuns != 2 {
		t.Errorf("runOnScreenPump(non-running) = %v, runs=%d", err, screenRuns)
	}
}

func TestPilotRunOnPumpUntilStop(t *testing.T) {
	t.Run("abandons callback when stop closes first", func(t *testing.T) {
		// A running pump whose app is already closing drops Callback
		// messages (MessagePump.OnCallback), like a screen pump after a
		// panic closed the app pump.
		pump := NewMessagePump(nil)
		pump.SetApp(&fakeAppHost{running: true, closing: true})
		startPump(t, pump)
		defer stopPump(t, pump)
		stop := make(chan struct{})
		close(stop)
		ran := false
		done := make(chan error, 1)
		go func() {
			done <- pilotRunOnPumpUntil(context.Background(), pump, func() { ran = true }, stop)
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("pilotRunOnPumpUntil = %v, want nil", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("pilotRunOnPumpUntil did not return after stop closed")
		}
		if ran {
			t.Error("fn ran after stop closed before the callback was dispatched")
		}
	})

	t.Run("waits for an in-flight callback", func(t *testing.T) {
		pump := screenTestNewPump()
		startPump(t, pump)
		defer stopPump(t, pump)
		started := make(chan struct{})
		release := make(chan struct{})
		stop := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- pilotRunOnPumpUntil(context.Background(), pump, func() {
				close(started)
				<-release
			}, stop)
		}()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("callback did not start")
		}
		close(stop)
		select {
		case <-done:
			t.Fatal("pilotRunOnPumpUntil returned while the callback was still running")
		case <-time.After(50 * time.Millisecond):
		}
		close(release)
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("pilotRunOnPumpUntil = %v, want nil", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("pilotRunOnPumpUntil did not return after the callback finished")
		}
	})
}

func TestPilotMiscHelperBranches(t *testing.T) {
	// pilotQueryOne without any Query method returns NoMatches.
	if _, err := pilotQueryOne(struct{}{}, "#missing"); err == nil {
		t.Error("pilotQueryOne(struct) expected error")
	}
	if _, err := pilotQueryOne(newScreenTestScreen(), "#missing"); err == nil {
		t.Error("pilotQueryOne(screen, #missing) expected error")
	}

	// pilotIsWidgetInstance table.
	var nilWidget *Widget
	cases := []struct {
		name  string
		value any
		want  bool
	}{
		{"nil", nil, false},
		{"nil widget pointer", nilWidget, false},
		{"string", "#w", false},
		{"struct", struct{}{}, false},
		{"widget", NewWidget(), true},
		{"dom node", &DOMNode{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pilotIsWidgetInstance(tc.value); got != tc.want {
				t.Errorf("pilotIsWidgetInstance(%v) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}

	// timerUpdate without an app or screen is a no-op.
	if err := NewPilot(nil).timerUpdate(); err != nil {
		t.Errorf("nil pilot timerUpdate = %v", err)
	}
	if err := NewPilot(&App{}).timerUpdate(); err != nil {
		t.Errorf("screenless timerUpdate = %v", err)
	}

	// waitForScreen returns immediately when no pump accepts callbacks.
	screen := newScreenTestScreen()
	app := pilotTestFakeApp(screen)
	app.SetClosed(true)
	screen.SetClosed(true)
	start := time.Now()
	ok, err := NewPilot(app).waitForScreen(1.0)
	if !ok || err != nil {
		t.Errorf("waitForScreen(closed pumps) = %v, %v; want true, nil", ok, err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("waitForScreen(closed pumps) took %v", elapsed)
	}
}

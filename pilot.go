package textual

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	txgeom "github.com/chhongzh/go-textualize/geometry"
	txkeys "github.com/chhongzh/go-textualize/keys"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// pilot.go ports textual/pilot.py: the Pilot used by App.RunTest to drive an
// application programmatically.
//
// Go adaptations
// --------------
//   - Python's ``async`` methods are synchronous Go methods. Pilot performs the
//     same steps (posting messages and waiting for the message pumps to drain)
//     and reports failures as errors instead of raising exceptions.
//   - Keyword arguments of Python's mouse helpers are modelled with functional
//     options (MouseOption / WithMouse*).
//   - Python's ``pilot.hover(widget=None, offset=(0, 0)) -> bool`` is exposed as
//     HoverWidget(widget, options...). The shorthand Hover(selector string) error
//     matches the pilot duck type used by TakeSVGScreenshot (doc.go) and waits for
//     the hover to settle. Hover("") (or a nil widget) hovers the screen origin.
//   - App.RunTest is expected to construct the pilot with NewPilot(app) and call
//     the test callback with it: App.RunTest(func(pilot *Pilot) error, opts...) error.
//   - Pilot waits for the app's exception channel (App.exceptionEvent) and for
//     every message pump of the current screen (and its descendants) exactly like
//     Python's Pilot._wait_for_screen.

// PilotWaitForScreenTimeout is the default timeout, in seconds, used by Pilot
// when waiting for the current screen and its children to process pending
// messages (Python's Pilot._wait_for_screen timeout default).
const PilotWaitForScreenTimeout = 30.0

// OutOfBounds is returned (as an error) when the pilot's mouse target is
// outside of the visible screen (Python's pilot.OutOfBounds).
type OutOfBounds struct {
	Message string
}

// NewOutOfBounds constructs an OutOfBounds error.
func NewOutOfBounds(message ...string) *OutOfBounds {
	text := "Target offset is outside of currently-visible screen region."
	if len(message) > 0 {
		text = message[0]
	}
	return &OutOfBounds{Message: text}
}

// Error implements error.
func (e *OutOfBounds) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return "Target offset is outside of currently-visible screen region."
}

// WaitForScreenTimeout is returned when the screen and its children did not
// process their pending messages within the timeout (Python's
// pilot.WaitForScreenTimeout).
type WaitForScreenTimeout struct {
	Message string
}

// NewWaitForScreenTimeout constructs a WaitForScreenTimeout error.
func NewWaitForScreenTimeout(message ...string) *WaitForScreenTimeout {
	text := "Timed out while waiting for widgets to process pending messages."
	if len(message) > 0 {
		text = message[0]
	}
	return &WaitForScreenTimeout{Message: text}
}

// Error implements error.
func (e *WaitForScreenTimeout) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return "Timed out while waiting for widgets to process pending messages."
}

// Pilot drives an App programmatically (Python's pilot.Pilot).
type Pilot struct {
	// App is the application under test (Python's Pilot.app).
	App *App
	// Ctx optionally bounds waits. A nil Ctx means context.Background().
	Ctx context.Context
}

// NewPilot creates a Pilot for app.
func NewPilot(app *App) *Pilot {
	return &Pilot{App: app}
}

// NewPilotWithContext creates a Pilot with a context that bounds waits.
func NewPilotWithContext(ctx context.Context, app *App) *Pilot {
	return &Pilot{App: app, Ctx: ctx}
}

// Context returns the pilot context, defaulting to context.Background().
func (p *Pilot) Context() context.Context {
	if p != nil && p.Ctx != nil {
		return p.Ctx
	}
	return context.Background()
}

// pilotNoAppError is returned when a method is called on a Pilot without an app.
func pilotNoAppError() error {
	return fmt.Errorf("textual pilot: no app")
}

// screen returns the current screen or an error.
func (p *Pilot) screen() (any, error) {
	if p == nil || p.App == nil {
		return nil, pilotNoAppError()
	}
	screen := p.App.Screen()
	if screen == nil {
		return nil, txtexterrors.NewNoScreen("No screens on stack")
	}
	return screen, nil
}

// animator returns the app animator, if any.
func (p *Pilot) animator() *Animator {
	if p == nil || p.App == nil {
		return nil
	}
	return p.App.animator
}

// exceptionEvent returns the app's exception notification channel, if any.
func (p *Pilot) exceptionEvent() <-chan struct{} {
	if p == nil || p.App == nil {
		return nil
	}
	return p.App.exceptionEvent
}

// pilotRunOnPump runs fn on pump's own goroutine and waits for it to finish.
//
// Python's Pilot calls screen methods (get_widget_at, _forward_event,
// _on_timer_update) directly on the event loop, so they never overlap with the
// screen's own rendering. Go's message pumps run in separate goroutines, so
// Pilot schedules these calls as callbacks on the screen's pump to preserve
// that serialization (and the screen's styles cache). If the pump is not
// running (for example in a unit test) fn runs inline.
func pilotRunOnPump(ctx context.Context, pump *MessagePump, fn func()) error {
	return pilotRunOnPumpUntil(ctx, pump, fn, nil)
}

// pilotRunOnPumpUntil is pilotRunOnPump with an optional stop channel. When
// stop closes before the callback has started (for example because the app
// loop exited after a panic), fn is abandoned instead of waiting forever for a
// callback the pump will never invoke. A callback that has already started is
// allowed to finish so fn never runs concurrently with itself.
func pilotRunOnPumpUntil(ctx context.Context, pump *MessagePump, fn func(), stop <-chan struct{}) error {
	if fn == nil {
		return nil
	}
	if pump == nil || !pump.IsRunning() || currentActiveMessagePump() == pump {
		fn()
		return nil
	}
	done := make(chan struct{})
	var ran atomic.Bool
	var mu sync.Mutex
	started := false
	abandoned := false
	callback := func() {
		mu.Lock()
		if abandoned {
			mu.Unlock()
			return
		}
		started = true
		mu.Unlock()
		ran.Store(true)
		defer close(done)
		fn()
	}
	if !pump.CallLater(callback) {
		fn()
		return nil
	}
	select {
	case <-done:
		return nil
	case <-pump.Done():
		if !ran.Load() {
			fn()
		}
		return nil
	case <-stop:
		mu.Lock()
		if started {
			mu.Unlock()
			<-done
			return nil
		}
		abandoned = true
		mu.Unlock()
		return nil
	case <-ctx.Done():
		return fmt.Errorf("pilot run on pump: %w", ctx.Err())
	}
}

// runOnScreenPump runs fn on the current screen's message pump goroutine.
func (p *Pilot) runOnScreenPump(screen any, fn func()) error {
	pump := screenPumpOf(screen)
	if pump == nil {
		fn()
		return nil
	}
	var appDone <-chan struct{}
	if p != nil && p.App != nil {
		appDone = p.App.loopDone
	}
	return pilotRunOnPumpUntil(p.Context(), pump, fn, appDone)
}

// timerUpdate calls the screen's _on_timer_update (Python Pilot.pause,
// wait_for_animation, wait_for_scheduled_animations). It runs on the screen's
// message pump to avoid racing with the screen's own timer updates.
func (p *Pilot) timerUpdate() error {
	if p == nil || p.App == nil {
		return nil
	}
	screen := p.App.Screen()
	if screen == nil {
		return nil
	}
	return p.runOnScreenPump(screen, func() {
		if s := screenOf(screen); s != nil {
			s.OnTimerUpdate()
		}
	})
}

// ---------------------------------------------------------------------------
// Key presses
// ---------------------------------------------------------------------------

// pilotCharacterIsAlnum mirrors Python str.isalnum for a single character.
func pilotCharacterIsAlnum(r rune) bool {
	return txkeys.IsAlnum(r)
}

// Press simulates key-presses (Python Pilot.press).
func (p *Pilot) Press(keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	if err := p.pressKeys(keys); err != nil {
		return err
	}
	_, err := p.waitForScreen(PilotWaitForScreenTimeout)
	return err
}

// PressKey simulates a single key-press (convenience alias for Press).
func (p *Pilot) PressKey(key string) error {
	return p.Press(key)
}

// pressKeys sends key events, preferring the app's own _press_keys / PressKeys
// implementation and otherwise driving the driver directly (as Python does).
func (p *Pilot) pressKeys(keys []string) error {
	if handled, err := pilotCallAppPressKeys(p.App, keys); handled {
		return err
	}
	return p.pressKeysViaDriver(keys)
}

// pilotCallAppPressKeys sends key presses through the app.
func pilotCallAppPressKeys(app *App, keys []string) (bool, error) {
	if app == nil {
		return false, nil
	}
	if hook, ok := appOwnerProvider[interface{ PressKeys([]string) error }](app.outerSelf()); ok {
		return true, hook.PressKeys(keys)
	}
	return true, app.PressKeys(keys)
}

// pressKeysViaDriver mirrors Python App._press_keys: convert the key, construct
// a Key event, send it to the driver and wait for idle / animations.
func (p *Pilot) pressKeysViaDriver(keys []string) error {
	app := p.App
	driver := app.driver
	if driver == nil {
		return fmt.Errorf("textual pilot: app has no driver")
	}
	ctx := p.Context()
	appPump := screenPumpOf(app)
	for _, rawKey := range keys {
		if strings.HasPrefix(rawKey, "wait:") {
			_, waitText, _ := strings.Cut(rawKey, ":")
			waitMS, err := strconv.ParseFloat(strings.TrimSpace(waitText), 64)
			if err != nil {
				return fmt.Errorf("textual pilot: invalid wait key %q: %w", rawKey, err)
			}
			if err := pilotSleep(ctx, waitMS/1000.0); err != nil {
				return err
			}
			if animator := p.animator(); animator != nil {
				if err := animator.WaitUntilCompleteContext(ctx); err != nil {
					return err
				}
			}
			continue
		}

		key := rawKey
		if utf8.RuneCountInString(key) == 1 {
			r, _ := utf8.DecodeRuneInString(key)
			if !pilotCharacterIsAlnum(r) {
				key = txkeys.CharacterToKey(key)
			}
		}
		originalKey := key
		if replaced, ok := txkeys.ReplacedKeys[key]; ok {
			originalKey = replaced
		}
		var character *string
		if value, ok := txkeys.UnicodeLookup(txkeys.GetUnicodeNameFromKey(originalKey)); ok {
			character = &value
		} else if utf8.RuneCountInString(key) == 1 {
			value := key
			character = &value
		}
		event := NewKey(key, character)
		if appPump != nil {
			event.SetSender(appPump)
		}
		driver.SendMessage(event)
		if err := WaitForIdle(ctx, WithMinSleep(0)); err != nil {
			return err
		}
		if animator := p.animator(); animator != nil {
			if err := animator.WaitUntilCompleteContext(ctx); err != nil {
				return err
			}
		}
		if err := WaitForIdle(ctx, WithMinSleep(0)); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Terminal resize
// ---------------------------------------------------------------------------

// ResizeTerminal resizes the terminal (Python Pilot.resize_terminal).
func (p *Pilot) ResizeTerminal(width, height int) error {
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	size := txgeom.Size{Width: width, Height: height}
	// If we're running with the headless driver, update the inherent app size.
	if driver := p.App.driver; driver != nil && driver.IsHeadless() {
		driver.SetSize(&size)
	}
	p.App.PostMessage(NewResize(size, size, nil, nil))
	return p.Pause()
}

// ---------------------------------------------------------------------------
// Mouse events
// ---------------------------------------------------------------------------

type pilotMouseEventKind int

const (
	pilotMouseEventMove pilotMouseEventKind = iota
	pilotMouseEventDown
	pilotMouseEventUp
	pilotMouseEventClick
)

// mouseOptions holds the Python keyword arguments of Pilot's mouse methods.
type mouseOptions struct {
	offset  txgeom.Offset
	shift   bool
	meta    bool
	control bool
	button  int
	times   int
}

// MouseOption configures Pilot's mouse methods (Python keyword arguments).
type MouseOption func(*mouseOptions)

// WithMouseOffset sets the offset relative to the target widget or screen
// (Python's offset argument, default (0, 0)).
func WithMouseOffset(offset txgeom.Offset) MouseOption {
	return func(options *mouseOptions) { options.offset = offset }
}

// WithMouseOffsetXY sets the offset from x and y coordinates.
func WithMouseOffsetXY(x, y int) MouseOption {
	return func(options *mouseOptions) { options.offset = txgeom.Offset{X: x, Y: y} }
}

// WithMouseShift sets whether the shift key is held (Python's shift argument).
func WithMouseShift(shift bool) MouseOption {
	return func(options *mouseOptions) { options.shift = shift }
}

// WithMouseMeta sets whether the meta key is held (Python's meta argument).
func WithMouseMeta(meta bool) MouseOption {
	return func(options *mouseOptions) { options.meta = meta }
}

// WithMouseControl sets whether the control key is held (Python's control
// argument, stored as ctrl on the event).
func WithMouseControl(control bool) MouseOption {
	return func(options *mouseOptions) { options.control = control }
}

// WithMouseButton sets the mouse button (Python's button argument).
func WithMouseButton(button int) MouseOption {
	return func(options *mouseOptions) { options.button = button }
}

// WithMouseTimes sets the number of clicks (Python's times argument).
func WithMouseTimes(times int) MouseOption {
	return func(options *mouseOptions) { options.times = times }
}

func newMouseOptions(defaultButton int, options []MouseOption) mouseOptions {
	opts := mouseOptions{button: defaultButton, times: 1}
	for _, option := range options {
		if option != nil {
			option(&opts)
		}
	}
	return opts
}

// MouseDown simulates a MouseDown event at a specified position (Python
// Pilot.mouse_down). widget may be nil (screen-relative), a Widget, a
// reflect.Type selector, or a CSS selector string.
func (p *Pilot) MouseDown(widget any, options ...MouseOption) (bool, error) {
	opts := newMouseOptions(1, options)
	return p.postMouseEvents([]pilotMouseEventKind{pilotMouseEventMove, pilotMouseEventDown}, widget, opts)
}

// MouseUp simulates a MouseUp event at a specified position (Python
// Pilot.mouse_up).
func (p *Pilot) MouseUp(widget any, options ...MouseOption) (bool, error) {
	opts := newMouseOptions(1, options)
	return p.postMouseEvents([]pilotMouseEventKind{pilotMouseEventMove, pilotMouseEventUp}, widget, opts)
}

// Click simulates clicking with the mouse at a specified position (Python
// Pilot.click).
func (p *Pilot) Click(widget any, options ...MouseOption) (bool, error) {
	opts := newMouseOptions(1, options)
	return p.postMouseEvents([]pilotMouseEventKind{pilotMouseEventDown, pilotMouseEventUp, pilotMouseEventClick}, widget, opts)
}

// DoubleClick simulates a double click (Python Pilot.double_click, an alias for
// Click with times=2).
func (p *Pilot) DoubleClick(widget any, options ...MouseOption) (bool, error) {
	opts := newMouseOptions(1, options)
	opts.times = 2
	return p.postMouseEvents([]pilotMouseEventKind{pilotMouseEventDown, pilotMouseEventUp, pilotMouseEventClick}, widget, opts)
}

// TripleClick simulates a triple click (Python Pilot.triple_click, an alias for
// Click with times=3).
func (p *Pilot) TripleClick(widget any, options ...MouseOption) (bool, error) {
	opts := newMouseOptions(1, options)
	opts.times = 3
	return p.postMouseEvents([]pilotMouseEventKind{pilotMouseEventDown, pilotMouseEventUp, pilotMouseEventClick}, widget, opts)
}

// HoverWidget simulates hovering with the mouse at a specified position
// (Python Pilot.hover). It first pauses (to let the mouse settle) and then
// posts a MouseMove with button 0. Returns true if no selector was specified or
// if the hover landed on the selected widget.
func (p *Pilot) HoverWidget(widget any, options ...MouseOption) (bool, error) {
	opts := newMouseOptions(0, options)
	if err := p.Pause(); err != nil {
		return false, err
	}
	return p.postMouseEvents([]pilotMouseEventKind{pilotMouseEventMove}, widget, opts)
}

// Hover hovers over the widget matched by selector (the shorthand expected by
// TakeSVGScreenshot, see doc.go). It is equivalent to HoverWidget(selector)
// and returns only an error. An empty selector hovers the screen origin.
func (p *Pilot) Hover(selector string) error {
	var widget any = selector
	if selector == "" {
		widget = nil
	}
	_, err := p.HoverWidget(widget)
	return err
}

// pilotMouseMessageArguments computes the screen-space position for a mouse
// event targeting widget with a relative offset (Python's
// _get_mouse_message_arguments).
func pilotMouseMessageArguments(target any, offset txgeom.Offset) txgeom.Offset {
	region := layoutWidgetRegion(target)
	return txgeom.Offset{X: region.X + offset.X, Y: region.Y + offset.Y}
}

// pilotIsWidgetInstance reports whether value is a non-nil widget instance.
func pilotIsWidgetInstance(value any) bool {
	if value == nil {
		return false
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		return false
	}
	return widgetOf(value) != nil || domNodeOf(value) != nil
}

// pilotResolveMouseTarget resolves a Pilot widget argument: nil means the
// screen, a widget instance means itself, anything else is a selector passed to
// screen.query_one.
func pilotResolveMouseTarget(screen any, widget any) (any, error) {
	if widget == nil {
		return screen, nil
	}
	if pilotIsWidgetInstance(widget) {
		return widget, nil
	}
	selector := widget
	switch v := widget.(type) {
	case string:
		selector = v
	case reflect.Type:
		selector = v
	default:
		rv := reflect.ValueOf(widget)
		if rv.IsValid() && rv.Kind() == reflect.Pointer && rv.IsNil() {
			selector = rv.Type().Elem()
		}
	}
	return pilotQueryOne(screen, selector)
}

// pilotQueryOne calls screen.query_one(selector).
func pilotQueryOne(screen any, selector any) (any, error) {
	if node := domNodeOf(screen); node != nil {
		return node.QueryOne(selector)
	}
	return nil, NewNoMatches(fmt.Sprintf("No widget matched %v", selector))
}

// pilotGetWidgetAt calls app.get_widget_at(x, y).
func pilotGetWidgetAt(app *App, screen any, offset txgeom.Offset) (any, error) {
	if app != nil {
		widget, _, err := app.GetWidgetAt(offset.X, offset.Y)
		return widget, err
	}
	widget, _, err := appScreenGetWidgetAt(screen, offset.X, offset.Y)
	return widget, err
}

// pilotSetMousePosition sets app.mouse_position without going through event
// processing (Python assigns app.mouse_position directly).
func pilotSetMousePosition(app *App, offset txgeom.Offset) {
	if app == nil {
		return
	}
	if hook, ok := appOwnerProvider[interface{ SetMousePosition(txgeom.Offset) }](app.outerSelf()); ok {
		hook.SetMousePosition(offset)
		return
	}
	app.mu.Lock()
	app.mousePosition = offset
	app.mu.Unlock()
}

// postMouseEvents implements Pilot._post_mouse_events.
func (p *Pilot) postMouseEvents(events []pilotMouseEventKind, widget any, opts mouseOptions) (bool, error) {
	screen, err := p.screen()
	if err != nil {
		return false, err
	}
	app := p.App

	// Resolve the target and compute the screen position on the screen's
	// message pump so it cannot race with the screen's own layout.
	var target any
	var offset txgeom.Offset
	var resolveErr error
	var boundsErr error
	if err := p.runOnScreenPump(screen, func() {
		target, resolveErr = pilotResolveMouseTarget(screen, widget)
		if resolveErr != nil {
			return
		}
		offset = pilotMouseMessageArguments(target, opts.offset)
		size, ok := appScreenSize(screen)
		if !ok {
			size = layoutAppSize(app)
		}
		if !size.Region().ContainsPoint(offset) {
			boundsErr = NewOutOfBounds()
		}
	}); err != nil {
		return false, err
	}
	if resolveErr != nil {
		return false, resolveErr
	}
	if boundsErr != nil {
		return false, boundsErr
	}

	clickXFloat := float64(offset.X)
	clickYFloat := float64(offset.Y)
	screenX := clickXFloat
	screenY := clickYFloat

	var widgetAt any
	for chain := 1; chain <= opts.times; chain++ {
		for _, kind := range events {
			if err := p.Pause(); err != nil {
				return false, err
			}
			var event MessageItem
			switch kind {
			case pilotMouseEventMove:
				event = NewMouseMove(target, clickXFloat, clickYFloat, 0, 0, opts.button, opts.shift, opts.meta, opts.control, &screenX, &screenY, nil)
			case pilotMouseEventDown:
				event = NewMouseDown(target, clickXFloat, clickYFloat, 0, 0, opts.button, opts.shift, opts.meta, opts.control, &screenX, &screenY, nil)
			case pilotMouseEventUp:
				event = NewMouseUp(target, clickXFloat, clickYFloat, 0, 0, opts.button, opts.shift, opts.meta, opts.control, &screenX, &screenY, nil)
			case pilotMouseEventClick:
				event = NewClick(target, clickXFloat, clickYFloat, 0, 0, opts.button, opts.shift, opts.meta, opts.control, &screenX, &screenY, nil, chain)
			}
			if event == nil {
				continue
			}
			var forwardErr error
			if err := p.runOnScreenPump(screen, func() {
				// Get the widget under the mouse before the event because the app
				// might react to the event and move things around.
				if widgetAt == nil {
					found, err := pilotGetWidgetAt(app, screen, offset)
					if err != nil {
						forwardErr = err
						return
					}
					widgetAt = found
				}
				// Bypass event processing in App.on_event, but patch the offset in
				// app.mouse_position as App.on_event normally would.
				pilotSetMousePosition(app, offset)
				appScreenForwardEvent(screen, event)
			}); err != nil {
				return false, err
			}
			if forwardErr != nil {
				return false, forwardErr
			}
		}
	}
	if err := p.Pause(); err != nil {
		return false, err
	}
	return widget == nil || widgetSame(widgetAt, target), nil
}

// ---------------------------------------------------------------------------
// Waiting
// ---------------------------------------------------------------------------

// WaitForScreen waits until the current screen and all of its children have
// processed the messages queued so far (Python Pilot._wait_for_screen). It
// returns true if all events were processed, false if an exception occurred
// (meaning not all events could be processed), and a *WaitForScreenTimeout
// error if the timeout elapsed.
func (p *Pilot) WaitForScreen(timeout ...float64) (bool, error) {
	limit := PilotWaitForScreenTimeout
	if len(timeout) > 0 {
		limit = timeout[0]
	}
	return p.waitForScreen(limit)
}

// waitForScreen implements Pilot._wait_for_screen.
func (p *Pilot) waitForScreen(timeout float64) (bool, error) {
	if p == nil || p.App == nil {
		return false, nil
	}
	app := p.App
	screen := app.Screen()
	if screen == nil {
		return false, nil
	}
	children := make([]any, 0, 8)
	children = append(children, app)
	// Walk the screen's children on the screen's message pump so the walk is
	// serialized with any mounting or recomposition happening on that pump.
	if err := p.runOnScreenPump(screen, func() {
		children = append(children, screenWalkWithSelf(screen)...)
	}); err != nil {
		return false, err
	}

	var mu sync.Mutex
	count := 0
	zeroCh := make(chan struct{})
	var zeroOnce sync.Once
	notifyZero := func() {
		zeroOnce.Do(func() { close(zeroCh) })
	}
	decrement := func() {
		mu.Lock()
		count--
		reachedZero := count == 0
		mu.Unlock()
		if reachedZero {
			notifyZero()
		}
	}

	// Increase the count for every successful call_later. Hold mu while
	// scheduling so a callback running on another pump's goroutine cannot
	// decrement the counter before every child has been counted.
	mu.Lock()
	for _, child := range children {
		pump := screenPumpOf(child)
		if pump == nil {
			continue
		}
		if pump.CallLater(decrement) {
			count++
		}
	}
	initial := count
	mu.Unlock()

	if initial == 0 {
		return true, nil
	}

	remaining := func() int {
		mu.Lock()
		defer mu.Unlock()
		return count
	}

	if timeout <= 0 {
		if remaining() == 0 {
			return true, nil
		}
		return false, NewWaitForScreenTimeout()
	}

	timer := time.NewTimer(time.Duration(timeout * float64(time.Second)))
	defer timer.Stop()

	var exceptionCh <-chan struct{}
	if channel := p.exceptionEvent(); channel != nil {
		exceptionCh = channel
	}
	ctx := p.Context()

	select {
	case <-zeroCh:
		return true, nil
	case <-exceptionCh:
		// We've either encountered an exception or all events were processed.
		if remaining() > 0 {
			return false, nil
		}
		return true, nil
	case <-timer.C:
		if remaining() == 0 {
			return true, nil
		}
		return false, NewWaitForScreenTimeout()
	case <-ctx.Done():
		return false, fmt.Errorf("wait for screen: %w", ctx.Err())
	}
}

// pilotSleep sleeps for seconds, aborting if ctx is cancelled.
func pilotSleep(ctx context.Context, seconds float64) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("pilot sleep: %w", ctx.Err())
	default:
	}
	if seconds <= 0 {
		runtime.Gosched()
		return nil
	}
	timer := time.NewTimer(time.Duration(seconds * float64(time.Second)))
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("pilot sleep: %w", ctx.Err())
	}
}

// Pause inserts a pause (Python Pilot.pause). With no delay argument it waits
// for CPU idle (wait_for_idle(0)); with a delay it sleeps for that many
// seconds. In both cases it first waits for the screen to process pending
// messages and finally calls the screen's timer update.
func (p *Pilot) Pause(seconds ...float64) error {
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	if _, err := p.waitForScreen(PilotWaitForScreenTimeout); err != nil {
		return err
	}
	ctx := p.Context()
	if len(seconds) == 0 {
		if err := WaitForIdle(ctx, WithMinSleep(0)); err != nil {
			return err
		}
	} else {
		if err := pilotSleep(ctx, seconds[0]); err != nil {
			return err
		}
	}
	return p.timerUpdate()
}

// WaitForAnimation waits for any current animation to complete (Python
// Pilot.wait_for_animation).
func (p *Pilot) WaitForAnimation() error {
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	if animator := p.animator(); animator != nil {
		if err := animator.WaitForIdleContext(p.Context()); err != nil {
			return err
		}
	}
	return p.timerUpdate()
}

// WaitForScheduledAnimations waits for any current and scheduled animations to
// complete (Python Pilot.wait_for_scheduled_animations).
func (p *Pilot) WaitForScheduledAnimations() error {
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	if _, err := p.waitForScreen(PilotWaitForScreenTimeout); err != nil {
		return err
	}
	ctx := p.Context()
	if animator := p.animator(); animator != nil {
		if err := animator.WaitUntilCompleteContext(ctx); err != nil {
			return err
		}
	}
	if _, err := p.waitForScreen(PilotWaitForScreenTimeout); err != nil {
		return err
	}
	if err := WaitForIdle(ctx); err != nil {
		return err
	}
	return p.timerUpdate()
}

// WaitForIdle waits for the app to become idle (Python's textual._wait.wait_for_idle
// as used by Pilot.pause with no delay) and then invokes the screen timer update.
// This is a Go convenience; Python's Pilot exposes it through pause().
func (p *Pilot) WaitForIdle() error {
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	if err := WaitForIdle(p.Context()); err != nil {
		return err
	}
	return p.timerUpdate()
}

// WaitForRefresh waits for the current screen to perform a refresh. This is a
// Go convenience built on Screen's message pump (Python exposes
// wait_for_refresh on the message pump, not on Pilot).
func (p *Pilot) WaitForRefresh() error {
	screen, err := p.screen()
	if err != nil {
		return err
	}
	pump := screenPumpOf(screen)
	if pump == nil {
		return nil
	}
	if !pump.WaitForRefresh() {
		// Not running, or called from the screen's own message loop.
		if _, err := p.waitForScreen(PilotWaitForScreenTimeout); err != nil {
			return err
		}
	}
	return nil
}

// Exit exits the app with the given result (Python Pilot.exit).
func (p *Pilot) Exit(result any) error {
	if p == nil || p.App == nil {
		return pilotNoAppError()
	}
	if _, err := p.waitForScreen(PilotWaitForScreenTimeout); err != nil {
		return err
	}
	if err := WaitForIdle(p.Context()); err != nil {
		return err
	}
	return p.appExit(result)
}

// appExit calls App.Exit (or app.exit), falling back to marking the app as
// exited and posting ExitApp.
func (p *Pilot) appExit(result any) error {
	app := p.App
	if hook, ok := appOwnerProvider[interface{ Exit(any) }](app.outerSelf()); ok {
		hook.Exit(result)
		return nil
	}
	if hook, ok := appOwnerProvider[interface{ Exit(any) error }](app.outerSelf()); ok {
		return hook.Exit(result)
	}
	if hook, ok := appOwnerProvider[interface{ Exit() }](app.outerSelf()); ok {
		hook.Exit()
		return nil
	}
	if hook, ok := appOwnerProvider[interface{ Exit() bool }](app.outerSelf()); ok {
		hook.Exit()
		return nil
	}
	app.Exit(result)
	return nil
}

// Compile-time check that *Pilot drives TakeSVGScreenshot screenshots.
var _ ScreenshotPilot = (*Pilot)(nil)

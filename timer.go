package textual

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// This file is a faithful Go port of textual/timer.py.
//
// Python's Timer runs as an asyncio Task; in Go it runs as a goroutine and is
// cancelled with a context. The observable state machine is preserved:
//
//   - a timer may start paused, and Pause/Resume control delivery of events;
//   - missed ticks are skipped when the timer falls behind (skip is true by
//     default);
//   - repeat is the number of repeats after the first tick (nil repeats
//     forever, 0 ticks once);
//   - Reset restarts the schedule from the next full interval;
//   - Stop cancels the timer (Wait / StopTimers wait for the goroutine).
//
// Differences imposed by Go:
//   - Python holds a weak reference to the event target. Go has no generic
//     weak references for interface values, so the Timer holds a strong
//     reference; Target returns EventTargetGone when the target is nil.
//   - Python calls App._handle_exception for exceptions raised by callbacks.
//     Go callbacks are plain functions; panics are recovered and, if an
//     error handler was supplied with WithTimerErrorHandler, passed to it.
//   - The active-app exit check in Timer._tick is not available here (the app
//     context is owned by the message pump port); stopping timers on exit is
//     done by the caller.
//
// When a timer ticks without a callback it posts a *TimerEvent (the payload
// of Python's textual.events.Timer) to its target's PostMessage method.
// events.go declares NewTimerEvent, which constructs it, and adapts it into a
// MessageItem for dispatch.

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// TimerCallback is the type of valid callbacks to be used with timers.
type TimerCallback = func()

// EventTargetGone is returned if the timer event target has been deleted
// prior to the timer event being sent.
type EventTargetGone struct{}

// Error implements the error interface.
func (e *EventTargetGone) Error() string { return "timer event target is gone" }

// ErrEventTargetGone is the canonical EventTargetGone error value.
var ErrEventTargetGone = &EventTargetGone{}

// timerClassCount mirrors Timer._timer_count. Note that in Python the
// increment in __init__ creates a per-instance attribute, so the class
// attribute remains 1 and every auto-named timer is called "Timer#1"; that
// behaviour is reproduced here.
var timerClassCount = 1

// TimerEvent is the event sent in response to a timer without a callback
// (Python's textual.events.Timer). It is constructed by NewTimerEvent in
// events.go.
type TimerEvent struct {
	// Timer is the timer object that fired.
	Timer *Timer
	// Time is the scheduled time of the tick.
	Time float64
	// Count is the number of times the timer has fired.
	Count int
	// Callback is the optional callback associated with the timer.
	Callback TimerCallback
}

// String returns the rich repr form of the event, e.g. Timer('Timer#1', count=2).
func (e *TimerEvent) String() string {
	name := ""
	if e.Timer != nil {
		name = e.Timer.Name
	}
	return "Timer(" + pyRepr(name) + ", count=" + strconv.Itoa(e.Count) + ")"
}

// timerConfig collects the keyword arguments accepted by NewTimer.
type timerConfig struct {
	name         *string
	callback     TimerCallback
	repeat       *int
	skip         bool
	pause        bool
	errorHandler func(error)
}

// TimerOption configures a Timer created by NewTimer.
type TimerOption func(*timerConfig)

// WithTimerName assigns a name to the timer (Python's name keyword argument).
// Without it a name of the form "Timer#N" is generated.
func WithTimerName(name string) TimerOption {
	return func(config *timerConfig) { config.name = &name }
}

// WithTimerCallback sets a callback to invoke when the timer ticks, instead
// of posting an event to the target.
func WithTimerCallback(callback TimerCallback) TimerOption {
	return func(config *timerConfig) { config.callback = callback }
}

// WithTimerRepeat sets the number of times to repeat the timer (the number of
// ticks after the first). The default is to repeat forever.
func WithTimerRepeat(repeat int) TimerOption {
	return func(config *timerConfig) { config.repeat = &repeat }
}

// WithTimerSkip enables or disables skipping of scheduled events that
// couldn't be sent in time (default true).
func WithTimerSkip(skip bool) TimerOption {
	return func(config *timerConfig) { config.skip = skip }
}

// WithTimerPause makes the timer start paused when true (default false).
func WithTimerPause(pause bool) TimerOption {
	return func(config *timerConfig) { config.pause = pause }
}

// WithTimerErrorHandler sets a handler for errors raised while running the
// timer callback (the Go counterpart of App._handle_exception). Panics in a
// callback are recovered and converted to errors passed to this handler.
func WithTimerErrorHandler(handler func(error)) TimerOption {
	return func(config *timerConfig) { config.errorHandler = handler }
}

// Timer is a class to send timer-based events.
type Timer struct {
	// Name is a name assigned to the event (for debugging).
	Name string

	target       txcontracts.MessageTarget
	interval     float64
	callback     TimerCallback
	repeat       *int
	skip         bool
	timerCount   int
	errorHandler func(error)

	mu      sync.Mutex
	active  bool
	reset   bool
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
	notify  chan struct{}
}

// NewTimer creates a Timer.
//
// target is the object which will receive the timer events (it may be nil
// when a callback is supplied). interval is the time between timer events in
// seconds. Options correspond to the Python keyword arguments: name,
// callback, repeat, skip (default true) and pause.
func NewTimer(target txcontracts.MessageTarget, interval float64, opts ...TimerOption) *Timer {
	config := timerConfig{skip: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	name := fmt.Sprintf("Timer#%d", timerClassCount)
	if config.name != nil {
		name = *config.name
	}
	return &Timer{
		Name:         name,
		target:       target,
		interval:     interval,
		callback:     config.callback,
		repeat:       config.repeat,
		skip:         config.skip,
		timerCount:   timerClassCount + 1,
		errorHandler: config.errorHandler,
		active:       !config.pause,
		notify:       make(chan struct{}, 1),
	}
}

// String returns the rich repr of the timer.
func (t *Timer) String() string {
	var builder strings.Builder
	builder.WriteString("Timer(")
	builder.WriteString(txcolor.ColorPyFloatStr(t.interval))
	builder.WriteString(", name=")
	builder.WriteString(pyRepr(t.Name))
	if t.repeat != nil {
		builder.WriteString(", repeat=")
		builder.WriteString(strconv.Itoa(*t.repeat))
	}
	builder.WriteString(")")
	return builder.String()
}

// timerTargetIsNil reports whether a target interface holds a nil value.
func timerTargetIsNil(target txcontracts.MessageTarget) bool {
	if target == nil {
		return true
	}
	value := reflect.ValueOf(target)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}

// Target returns the timer's event target.
//
// In Python this is a property that raises EventTargetGone if the weak
// reference has died; here it returns ErrEventTargetGone.
func (t *Timer) Target() (txcontracts.MessageTarget, error) {
	if timerTargetIsNil(t.target) {
		return nil, ErrEventTargetGone
	}
	return t.target, nil
}

// Start starts the timer.
//
// (This is Python's private _start method, called by the message pump after
// constructing a Timer.)
func (t *Timer) Start() {
	t.mu.Lock()
	if t.running {
		t.mu.Unlock()
		return
	}
	if t.notify == nil {
		t.notify = make(chan struct{}, 1)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	t.cancel = cancel
	t.done = done
	t.running = true
	t.mu.Unlock()

	go func() {
		defer close(done)
		defer func() {
			t.mu.Lock()
			if t.done == done {
				t.running = false
				t.cancel = nil
			}
			t.mu.Unlock()
		}()
		t.run(ctx)
	}()
}

// Stop stops the timer.
//
// As in Python this does not wait for a callback already in progress to
// finish; use Wait (or StopTimers) if you need to wait for completion.
func (t *Timer) Stop() {
	t.mu.Lock()
	if !t.running || t.cancel == nil {
		t.mu.Unlock()
		return
	}
	cancel := t.cancel
	t.cancel = nil
	t.running = false
	t.active = true
	notify := t.notify
	t.mu.Unlock()
	cancel()
	timerSignal(notify)
}

// timerSignal performs a non-blocking notification on a timer's wake channel.
func timerSignal(notify chan struct{}) {
	if notify == nil {
		return
	}
	select {
	case notify <- struct{}{}:
	default:
	}
}

// Wait blocks until the running timer goroutine has finished. It returns
// immediately if the timer was never started or has already finished.
func (t *Timer) Wait() {
	t.mu.Lock()
	done := t.done
	t.mu.Unlock()
	if done != nil {
		<-done
	}
}

// StopTimers stops a number of timers, and waits for their completion
// (Python's Timer._stop_all class method).
func StopTimers(timers []*Timer) {
	for _, timer := range timers {
		if timer != nil {
			timer.Stop()
		}
	}
	for _, timer := range timers {
		if timer != nil {
			timer.Wait()
		}
	}
}

// Pause pauses the timer.
//
// A paused timer will not send events until it is resumed.
func (t *Timer) Pause() {
	t.mu.Lock()
	t.active = false
	t.mu.Unlock()
}

// Reset resets the timer, so it starts from the beginning.
func (t *Timer) Reset() {
	t.mu.Lock()
	t.active = true
	t.reset = true
	notify := t.notify
	t.mu.Unlock()
	timerSignal(notify)
}

// Resume resumes a paused timer.
func (t *Timer) Resume() {
	t.mu.Lock()
	t.active = true
	notify := t.notify
	t.mu.Unlock()
	timerSignal(notify)
}

// waitActive waits until the timer is active, returning false if the context
// is cancelled first.
func (t *Timer) waitActive(ctx context.Context) bool {
	for {
		t.mu.Lock()
		active := t.active
		notify := t.notify
		t.mu.Unlock()
		if active {
			return ctx.Err() == nil
		}
		if notify == nil {
			return ctx.Err() == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-notify:
		}
	}
}

// takeReset reads and clears the reset flag.
func (t *Timer) takeReset() bool {
	t.mu.Lock()
	reset := t.reset
	t.reset = false
	t.mu.Unlock()
	return reset
}

// run runs the timer loop (Python's _run).
func (t *Timer) run(ctx context.Context) {
	count := 0
	repeat := t.repeat
	interval := t.interval
	if ctx.Err() != nil {
		return
	}
	// Force instantiation in the same thread (an active flag already exists).
	if !t.waitActive(ctx) {
		return
	}
	start := GetTime()

	for repeat == nil || count <= *repeat {
		if ctx.Err() != nil {
			return
		}
		nextTimer := start + (float64(count+1) * interval)
		now := GetTime()
		if t.skip && nextTimer < now {
			if interval <= 0 {
				// Python raises ZeroDivisionError (interval 0) or spins
				// uselessly (negative interval); stop and report instead.
				t.reportError(fmt.Errorf("timer interval must be positive: %v", interval))
				return
			}
			count = int((now-start)/interval + 1)
			continue
		}
		now = GetTime()
		waitTime := nextTimer - now
		if waitTime < 0 {
			waitTime = 0
		}
		if err := SleepContext(ctx, waitTime); err != nil {
			return
		}
		count++
		if !t.waitActive(ctx) {
			return
		}
		if t.takeReset() {
			start = GetTime()
			count = 0
			continue
		}
		if err := t.tick(nextTimer, count); err != nil {
			if _, gone := err.(*EventTargetGone); gone {
				break
			}
			t.reportError(err)
			break
		}
	}
}

// reportError passes an error to the configured error handler, if any.
func (t *Timer) reportError(err error) {
	if err != nil && t.errorHandler != nil {
		t.errorHandler(err)
	}
}

// timerRecoveredError converts a recovered panic value to an error that keeps
// the panic value and the Go stack capture.
func timerRecoveredError(recovered any) error {
	return txtexterrors.TextualPanicError(recovered)
}

// tick triggers the Timer's action: either call its callback, or send an
// event to its target (Python's _tick).
func (t *Timer) tick(nextTimer float64, count int) error {
	callback := t.callback
	if callback != nil {
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.reportError(timerRecoveredError(recovered))
				}
			}()
			callback()
		}()
		return nil
	}
	target, err := t.Target()
	if err != nil {
		return err
	}
	event := NewTimerEvent(t, nextTimer, count, callback)
	target.PostMessage(event)
	return nil
}

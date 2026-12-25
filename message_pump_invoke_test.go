package textual

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// Tests for the callback / handler invocation helpers in message_pump.go.

// ---------------------------------------------------------------------------
// Message pump misc branches: queue compaction, hooks, timers, prompt message
// ---------------------------------------------------------------------------

type pumpExtraHost struct {
	MessagePump
	mu         sync.Mutex
	handled    []error
	preCount   int
	postCount  int
	exitCount  int
	resetCount int
	clearCount int
	preResult  bool
}

func (h *pumpExtraHost) HandleException(err error) {
	h.mu.Lock()
	h.handled = append(h.handled, err)
	h.mu.Unlock()
}

func (h *pumpExtraHost) PreProcess() bool {
	h.preCount++
	return h.preResult
}

func (h *pumpExtraHost) PostMount()       { h.postCount++ }
func (h *pumpExtraHost) MessageLoopExit() { h.exitCount++ }
func (h *pumpExtraHost) ResetReactive()   { h.resetCount++ }
func (h *pumpExtraHost) ClearWatchers()   { h.clearCount++ }

type pumpTimerHost struct {
	MessagePump
	mu        sync.Mutex
	timerHits int
	handled   []error
}

func (h *pumpTimerHost) OnTimer(event MessageItem) {
	h.mu.Lock()
	h.timerHits++
	h.mu.Unlock()
}

func (h *pumpTimerHost) HandleException(err error) {
	h.mu.Lock()
	h.handled = append(h.handled, err)
	h.mu.Unlock()
}

func (h *pumpTimerHost) timerHitCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.timerHits
}

func (h *pumpTimerHost) handledCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.handled)
}

func (h *pumpExtraHost) handledCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.handled)
}

func TestMessagePumpQueueCompactionAndDone(t *testing.T) {
	queue := newMessageQueue()
	for index := 0; index < 70; index++ {
		queue.put(NewIdle())
	}
	for index := 0; index < 65; index++ {
		if _, ok := queue.tryGet(); !ok {
			t.Fatalf("tryGet %d failed", index)
		}
	}
	queue.put(NewIdle())
	if got := queue.size(); got != 6 {
		t.Errorf("queue size after compaction = %d, want 6", got)
	}

	pump := NewMessagePump(nil)
	select {
	case <-pump.Done():
	default:
		t.Errorf("Done() should be closed when no task is running")
	}
	if pump.Task() != nil {
		t.Errorf("Task() should be nil before start")
	}
	pump.SetClosing(true)
	if pump.Start() {
		t.Errorf("Start() while closing should return false")
	}
	pump.SetClosing(false)
	if !pump.Start() {
		t.Fatalf("Start() returned false")
	}
	select {
	case <-pump.MountedEvent():
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for mount")
	}
	if pump.Task() == nil {
		t.Errorf("Task() should be non-nil while running")
	}
	select {
	case <-pump.Done():
		t.Errorf("Done() should not be closed while running")
	default:
	}
	pump.Stop()
	deadline := time.Now().Add(2 * time.Second)
	for pump.Task() != nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	select {
	case <-pump.Done():
	case <-time.After(2 * time.Second):
		t.Errorf("Done() should be closed after stop")
	}
}

func TestMessagePumpHooksAndExceptions(t *testing.T) {
	pump := NewMessagePump(nil)
	var hookMessages []MessageItem
	pump.SetMessageHook(func(item MessageItem) { hookMessages = append(hookMessages, item) })
	if err := pump.DispatchMessage(NewIdle()); err != nil {
		t.Fatalf("DispatchMessage: %v", err)
	}
	if len(hookMessages) != 1 {
		t.Errorf("message hook calls = %d, want 1", len(hookMessages))
	}

	var preCalls, postCalls, exitCalls, resetCalls, clearCalls int
	var hookErr error
	pump.SetHooks(MessagePumpHooks{
		PreProcess:      func(p *MessagePump) bool { preCalls++; return true },
		PostMount:       func(p *MessagePump) { postCalls++ },
		MessageLoopExit: func(p *MessagePump) { exitCalls++ },
		ResetObject:     func(p *MessagePump) { resetCalls++ },
		ClearWatchers:   func(p *MessagePump) { clearCalls++ },
		HandleException: func(err error) { hookErr = err },
	})
	if !pump.callPreProcess() {
		t.Errorf("PreProcess hook should return true")
	}
	pump.callPostMount()
	pump.callMessageLoopExit()
	pump.callResetObject()
	pump.callClearWatchers()
	if preCalls != 1 || postCalls != 1 || exitCalls != 1 || resetCalls != 1 || clearCalls != 1 {
		t.Errorf("hook calls = %d %d %d %d %d", preCalls, postCalls, exitCalls, resetCalls, clearCalls)
	}
	pump.handleException(errors.New("hook-error"))
	if hookErr == nil || hookErr.Error() != "hook-error" {
		t.Errorf("HandleException hook error = %v", hookErr)
	}

	// Owner methods take precedence over the base implementations and hooks.
	host := &pumpExtraHost{preResult: true}
	host.Init(host, nil)
	if !host.callPreProcess() {
		t.Errorf("owner PreProcess should return true")
	}
	if host.preCount != 1 {
		t.Errorf("owner PreProcess calls = %d", host.preCount)
	}
	host.callPostMount()
	host.callMessageLoopExit()
	host.callResetObject()
	host.callClearWatchers()
	if host.postCount != 1 || host.exitCount != 1 || host.resetCount != 1 || host.clearCount != 1 {
		t.Errorf("owner hook calls = %d %d %d %d", host.postCount, host.exitCount, host.resetCount, host.clearCount)
	}
	host.handleException(errors.New("owner-error"))
	if host.handledCount() != 1 || host.handled[0].Error() != "owner-error" {
		t.Errorf("owner HandleException calls = %d", host.handledCount())
	}

	host.preResult = false
	if host.callPreProcess() {
		t.Errorf("owner PreProcess should return false")
	}
}

func TestMessagePumpTimers(t *testing.T) {
	// SetTimer with a callback option and an error handler: the callback
	// panics and the error handler receives the error.
	errorCh := make(chan error, 1)
	pump := NewMessagePump(nil)
	timer := pump.SetTimer(0.005, nil,
		WithTimerCallback(func() { panic("timer-boom") }),
		WithTimerErrorHandler(func(err error) { errorCh <- err }),
	)
	select {
	case err := <-errorCh:
		if err == nil || !strings.Contains(err.Error(), "timer-boom") {
			t.Errorf("timer error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for timer error handler")
	}
	timer.Stop()

	// SetInterval with a callback option, repeat and error handler.
	var intervalTicks int32
	intervalTimer := pump.SetInterval(0.005, nil,
		WithTimerSkip(false),
		WithTimerRepeat(1),
		WithTimerCallback(func() { atomic.AddInt32(&intervalTicks, 1) }),
		WithTimerErrorHandler(func(error) {}),
	)
	waitFor(t, 2*time.Second, func() bool { return atomic.LoadInt32(&intervalTicks) == 2 }, "interval ticks")
	if timers := pump.Timers(); len(timers) == 0 {
		t.Errorf("Timers() should include the interval timer")
	}
	pump.stopAllTimers()
	if timers := pump.Timers(); len(timers) != 0 {
		t.Errorf("Timers() after stopAllTimers = %d, want 0", len(timers))
	}
	intervalTimer.Stop()

	// SetInterval with a callback argument: the callback is invoked through
	// invokeCallable, and errors are passed to the owner's HandleException.
	host := &pumpTimerHost{}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	var callbackTicks int32
	host.SetInterval(0.005, func() {
		atomic.AddInt32(&callbackTicks, 1)
		panic("interval-boom")
	}, WithTimerSkip(false), WithTimerRepeat(1))
	waitFor(t, 2*time.Second, func() bool { return atomic.LoadInt32(&callbackTicks) == 2 && host.handledCount() == 2 }, "interval callback errors")
	host.stopAllTimers()

	// SetTimer with a callback argument schedules the callback with CallNext.
	var timerTicks int32
	host.SetTimer(0.005, func() { atomic.AddInt32(&timerTicks, 1) })
	waitFor(t, 2*time.Second, func() bool { return atomic.LoadInt32(&timerTicks) == 1 }, "timer callback")

	// SetTimer without a callback posts a TimerEvent to the pump.
	host.SetTimer(0.005, nil)
	waitFor(t, 2*time.Second, func() bool { return host.timerHitCount() >= 1 }, "timer event")

	// SetTimer with a callback option (no callback argument) is passed to the
	// timer directly.
	var optionTicks int32
	host.SetTimer(0.005, nil, WithTimerCallback(func() { atomic.AddInt32(&optionTicks, 1) }))
	waitFor(t, 2*time.Second, func() bool { return atomic.LoadInt32(&optionTicks) == 1 }, "timer option callback")

	// SetInterval with a callback option and error handler option.
	var optionIntervalTicks int32
	host.SetInterval(0.005, nil,
		WithTimerSkip(false),
		WithTimerRepeat(1),
		WithTimerCallback(func() { atomic.AddInt32(&optionIntervalTicks, 1) }),
		WithTimerErrorHandler(func(error) {}),
	)
	waitFor(t, 2*time.Second, func() bool { return atomic.LoadInt32(&optionIntervalTicks) == 2 }, "interval option callback")
	host.stopAllTimers()
}

func TestPromptMessageCanReplace(t *testing.T) {
	prompt := newPromptMessage()
	if prompt.CanReplace(nil) {
		t.Errorf("Prompt.CanReplace(nil) should be false")
	}
	if !prompt.CanReplace(newPromptMessage()) {
		t.Errorf("Prompt.CanReplace(Prompt) should be true")
	}
	if prompt.CanReplace(NewIdle()) {
		t.Errorf("Prompt.CanReplace(Idle) should be false")
	}
}

func TestMessagePumpCloseMessagesNoWaitBranch(t *testing.T) {
	pump := NewMessagePump(nil)
	if !pump.Start() {
		t.Fatalf("Start failed")
	}
	select {
	case <-pump.MountedEvent():
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for mount")
	}
	pump.CloseMessagesNoWait()
	deadline := time.Now().Add(2 * time.Second)
	for !pump.IsClosed() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !pump.IsClosed() {
		t.Errorf("pump should be closed after CloseMessagesNoWait")
	}
}

type panicHookHost struct {
	MessagePump
	handled []error
}

func (h *panicHookHost) PostMount()       { panic("post-mount-panic") }
func (h *panicHookHost) MessageLoopExit() { panic("loop-exit-panic") }
func (h *panicHookHost) HandleException(err error) {
	h.handled = append(h.handled, err)
}

func TestMessagePumpOwnerHookPanics(t *testing.T) {
	host := &panicHookHost{}
	host.Init(host, nil)
	host.callPostMount()
	if len(host.handled) != 1 || !strings.Contains(host.handled[0].Error(), "post-mount-panic") {
		t.Errorf("PostMount panic handled = %v", host.handled)
	}
	host.callMessageLoopExit()
	if len(host.handled) != 2 || !strings.Contains(host.handled[1].Error(), "loop-exit-panic") {
		t.Errorf("MessageLoopExit panic handled = %v", host.handled)
	}
}

func TestCallAfterRefreshPanicReported(t *testing.T) {
	pump := NewMessagePump(nil)
	errCh := make(chan error, 1)
	pump.SetHooks(MessagePumpHooks{HandleException: func(err error) { errCh <- err }})
	startPump(t, pump)
	defer stopPump(t, pump)
	if !pump.CallAfterRefresh(func() { panic("refresh-boom") }) {
		t.Fatalf("CallAfterRefresh returned false")
	}
	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "refresh-boom") {
			t.Errorf("refresh panic error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for refresh panic")
	}
}

func TestTimerInvalidIntervalAndDoubleStart(t *testing.T) {
	errCh := make(chan error, 1)
	timer := NewTimer(nil, -1, WithTimerSkip(true), WithTimerErrorHandler(func(err error) { errCh <- err }))
	timer.Start()
	timer.Wait()
	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "timer interval must be positive") {
			t.Errorf("invalid interval error = %v", err)
		}
	default:
		t.Errorf("expected an error for a negative interval timer")
	}

	running := NewTimer(nil, 1.0, WithTimerCallback(func() {}))
	running.Start()
	running.Start() // already running: no-op
	running.Stop()
	running.Wait()
}

func TestReactiveFuncDefault(t *testing.T) {
	host := newReactiveTestHost("Func")
	reactive := txreactive.NewReactiveFunc(func() int { return 7 })
	bindReactive(t, host, reactive, "seven")
	if got := reactive.Get(); got != 7 {
		t.Errorf("func default = %d, want 7", got)
	}
	unbound := txreactive.NewReactiveFunc(func() int { return 1 })
	if err := unbound.Initialize(); err == nil {
		t.Errorf("Initialize on unbound reactive should fail")
	}
}

func TestReactiveComputeBeforeInitialization(t *testing.T) {
	host := newReactiveTestHost("Compute")
	reactive := txreactive.NewReactive(5, txreactive.WithReactiveInit(false))
	if err := reactive.Compute(func() int { return 10 }); err != nil {
		t.Fatal(err)
	}
	bindReactive(t, host, reactive, "computed")
	var watched []int
	if err := reactive.Watch(func(value int) { watched = append(watched, value) }); err != nil {
		t.Fatal(err)
	}
	txreactive.ComputeReactives(host)
	if got := reactive.Get(); got != 10 {
		t.Errorf("computed value = %d, want 10", got)
	}
	// The watcher runs once from ComputeReactives and again when Get
	// re-runs the compute hook (Python's Reactive.__get__).
	if len(watched) != 2 || watched[0] != 10 || watched[1] != 10 {
		t.Errorf("watcher calls = %v, want [10 10]", watched)
	}
}

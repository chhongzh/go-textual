package textual

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// worker.go is a faithful Go port of textual/worker.py and
// textual/worker_manager.py.
//
// Python's Worker runs work as an asyncio Task (or in a thread executor via
// loop.run_in_executor). Go has no coroutines, so a worker runs its work in a
// goroutine; cancellation is expressed with a context.Context (passed to work
// functions that accept one) and a cancelled channel (Python's
// cancelled_event).
//
// Work may be any of:
//
//   - func() / func() T
//   - func() error / func() (T, error)
//   - func(context.Context) / func(context.Context) T /
//     func(context.Context) error / func(context.Context) (T, error)
//   - func() Awaitable (a "coroutine function": the returned awaitable is
//     awaited; a ResultAwaitable also supplies a result)
//   - Awaitable / ResultAwaitable values
//
// Any callable is accepted by both async and thread workers (in Go both run
// in a goroutine); the thread flag is retained for API parity and reported by
// IsThreadWorker.
//
// The active worker (Python's active_worker ContextVar) is tracked per
// goroutine, mirroring the active message pump tracking in message_pump.go.

// ---------------------------------------------------------------------------
// Active worker tracking (active_worker ContextVar)
// ---------------------------------------------------------------------------

var (
	activeWorkerMu     sync.Mutex
	activeWorkerStacks = map[uint64][]*Worker{}
)

// pushActiveWorker makes worker the active worker for the current goroutine
// and returns a function which restores the previous worker.
func pushActiveWorker(worker *Worker) func() {
	if worker == nil {
		return func() {}
	}
	id := currentGoroutineID()
	activeWorkerMu.Lock()
	activeWorkerStacks[id] = append(activeWorkerStacks[id], worker)
	activeWorkerMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			activeWorkerMu.Lock()
			stack := activeWorkerStacks[id]
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				delete(activeWorkerStacks, id)
			} else {
				activeWorkerStacks[id] = stack
			}
			activeWorkerMu.Unlock()
		})
	}
}

// currentActiveWorker returns the active worker for the current goroutine, or
// nil.
func currentActiveWorker() *Worker {
	id := currentGoroutineID()
	activeWorkerMu.Lock()
	defer activeWorkerMu.Unlock()
	stack := activeWorkerStacks[id]
	if len(stack) == 0 {
		return nil
	}
	return stack[len(stack)-1]
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// NoActiveWorker is returned when there is no active worker (Python's
// NoActiveWorker).
type NoActiveWorker struct {
	Message string
}

// NewNoActiveWorker creates a NoActiveWorker.
func NewNoActiveWorker(message ...string) *NoActiveWorker {
	err := &NoActiveWorker{}
	if len(message) > 0 {
		err.Message = message[0]
	}
	return err
}

// Error implements the error interface.
func (e *NoActiveWorker) Error() string {
	if e == nil || e.Message == "" {
		return "There is no active worker in this task or thread."
	}
	return e.Message
}

// WorkerError is a worker related error (Python's WorkerError).
type WorkerError struct {
	Message string
}

// NewWorkerError creates a WorkerError.
func NewWorkerError(message string) *WorkerError { return &WorkerError{Message: message} }

// Error implements the error interface.
func (e *WorkerError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// WorkerFailed is returned when the worker raised an exception and did not
// complete (Python's WorkerFailed).
type WorkerFailed struct {
	// Err is the error raised by the worker (Python's WorkerFailed.error).
	Err error
}

// NewWorkerFailed creates a WorkerFailed wrapping err.
func NewWorkerFailed(err error) *WorkerFailed { return &WorkerFailed{Err: err} }

// Error implements the error interface.
func (e *WorkerFailed) Error() string {
	if e == nil {
		return "Worker raised exception"
	}
	return fmt.Sprintf("Worker raised exception: %v", e.Err)
}

// Unwrap returns the underlying worker error.
func (e *WorkerFailed) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// DeadlockError is returned when an operation would result in a deadlock
// (Python's DeadlockError).
type DeadlockError struct {
	WorkerError
}

// NewDeadlockError creates a DeadlockError.
func NewDeadlockError(message string) *DeadlockError {
	return &DeadlockError{WorkerError: WorkerError{Message: message}}
}

// Unwrap exposes the embedded WorkerError.
func (e *DeadlockError) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.WorkerError
}

// WorkerCancelled is returned when the worker was cancelled and did not
// complete (Python's WorkerCancelled).
type WorkerCancelled struct {
	WorkerError
}

// NewWorkerCancelled creates a WorkerCancelled error.
func NewWorkerCancelled(message string) *WorkerCancelled {
	return &WorkerCancelled{WorkerError: WorkerError{Message: message}}
}

// Unwrap exposes the embedded WorkerError.
func (e *WorkerCancelled) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.WorkerError
}

// GetCurrentWorker gets the currently active worker (Python's
// get_current_worker).
//
// It returns a *NoActiveWorker error if there is no active worker in the
// current goroutine.
func GetCurrentWorker() (*Worker, error) {
	if worker := currentActiveWorker(); worker != nil {
		return worker, nil
	}
	return nil, NewNoActiveWorker("There is no active worker in this task or thread.")
}

// ---------------------------------------------------------------------------
// WorkerState
// ---------------------------------------------------------------------------

// WorkerState is a description of the worker's current state (Python's
// WorkerState enum).
type WorkerState int

// Worker states.
const (
	// WorkerStatePending: worker is initialized, but not running.
	WorkerStatePending WorkerState = 1
	// WorkerStateRunning: worker is running.
	WorkerStateRunning WorkerState = 2
	// WorkerStateCancelled: worker is not running, and was cancelled.
	WorkerStateCancelled WorkerState = 3
	// WorkerStateError: worker is not running, and exited with an error.
	WorkerStateError WorkerState = 4
	// WorkerStateSuccess: worker is not running, and completed successfully.
	WorkerStateSuccess WorkerState = 5
)

// String returns the enum member name (Python's WorkerState.name).
func (s WorkerState) String() string {
	switch s {
	case WorkerStatePending:
		return "PENDING"
	case WorkerStateRunning:
		return "RUNNING"
	case WorkerStateCancelled:
		return "CANCELLED"
	case WorkerStateError:
		return "ERROR"
	case WorkerStateSuccess:
		return "SUCCESS"
	default:
		return fmt.Sprintf("WorkerState(%d)", int(s))
	}
}

// Name returns the enum member name (Python's WorkerState.name).
func (s WorkerState) Name() string { return s.String() }

// ---------------------------------------------------------------------------
// Work helpers
// ---------------------------------------------------------------------------

const (
	// workerNoneRepr is Python's repr of None, used by workerRepr.
	workerNoneRepr = "None"
	// workerDefaultGroup is the default worker group name.
	workerDefaultGroup = "default"
)

// ResultAwaitable is an Awaitable that also produces a result. It is the Go
// equivalent of awaiting a Python coroutine that returns a value.
type ResultAwaitable interface {
	Await() (any, error)
}

// AwaitableResult is a convenience implementation of ResultAwaitable backed by
// a function.
type AwaitableResult struct {
	Fn func() (any, error)
}

// Await calls Fn and returns its result.
func (a AwaitableResult) Await() (any, error) {
	if a.Fn == nil {
		return nil, nil //nolint:nilnil // nil Fn yields Python's None result
	}
	return a.Fn()
}

// AwaitableError adapts an Awaitable (Await() error) into a ResultAwaitable.
type AwaitableError struct {
	Awaitable txreactive.Awaitable
}

// Await calls the wrapped Awaitable.
func (a AwaitableError) Await() (any, error) {
	if a.Awaitable == nil {
		return nil, nil //nolint:nilnil // nil Awaitable yields Python's None result
	}
	return nil, a.Awaitable.Await()
}

// workerFuncName returns the short name of a function value, or "".
func workerFuncName(work any) string {
	if work == nil {
		return ""
	}
	value := reflect.ValueOf(work)
	if value.Kind() != reflect.Func {
		return ""
	}
	fn := runtime.FuncForPC(value.Pointer())
	if fn == nil {
		return ""
	}
	name := fn.Name()
	if index := strings.LastIndex(name, "."); index >= 0 {
		name = name[index+1:]
	}
	name = strings.TrimSuffix(name, "-fm")
	if index := strings.Index(name, "("); index >= 0 {
		name = name[:index]
	}
	return name
}

// workerRepr returns a short representation of work, used for the default
// worker description (Python: repr(work)).
func workerRepr(work any) string {
	if work == nil {
		return workerNoneRepr
	}
	if value := reflect.ValueOf(work); value.Kind() == reflect.Func {
		if name := workerFuncName(work); name != "" {
			return fmt.Sprintf("<function %s at 0x%x>", name, value.Pointer())
		}
	}
	if text, ok := work.(string); ok {
		return txpycompat.StrRepr(text)
	}
	return fmt.Sprintf("%v", work)
}

// ---------------------------------------------------------------------------
// Worker.StateChanged message
// ---------------------------------------------------------------------------

// WorkerStateChanged is the message posted when a worker's state changes
// (Python's Worker.StateChanged, a Message with namespace "worker").
type WorkerStateChanged struct {
	Message
	// Worker is the worker object.
	Worker *Worker
	// State is the new state.
	State WorkerState
}

// NewWorkerStateChanged creates a WorkerStateChanged message.
func NewWorkerStateChanged(worker *Worker, state WorkerState) *WorkerStateChanged {
	message := &WorkerStateChanged{Worker: worker, State: state}
	InitMessage(message)
	return message
}

func init() {
	// Class-level metadata of Python's Worker.StateChanged: namespace "worker",
	// bubble=False. The explicit handler name avoids deriving
	// "on_worker_worker_state_changed" from the namespace and the Go type name.
	RegisterMessageMeta(&WorkerStateChanged{}, MessageMeta{
		Bubble:      false,
		Namespace:   "worker",
		HandlerName: "on_worker_state_changed",
	})
}

// ---------------------------------------------------------------------------
// Worker options
// ---------------------------------------------------------------------------

// WorkerConfig holds the keyword arguments of the Worker constructor.
type WorkerConfig struct {
	Name        string
	Group       string
	Description string
	ExitOnError bool
	Thread      bool
}

// WorkerOption configures a Worker created by NewWorker.
type WorkerOption func(*WorkerConfig)

// WithWorkerName sets the worker name.
func WithWorkerName(name string) WorkerOption {
	return func(config *WorkerConfig) { config.Name = name }
}

// WithWorkerGroup sets the worker group.
func WithWorkerGroup(group string) WorkerOption {
	return func(config *WorkerConfig) { config.Group = group }
}

// WithWorkerDescription sets the worker description.
func WithWorkerDescription(description string) WorkerOption {
	return func(config *WorkerConfig) { config.Description = description }
}

// WithWorkerExitOnError sets whether the app exits if the worker raises an
// error.
func WithWorkerExitOnError(exitOnError bool) WorkerOption {
	return func(config *WorkerConfig) { config.ExitOnError = exitOnError }
}

// WithWorkerThread marks the worker as a thread worker.
func WithWorkerThread(thread bool) WorkerOption {
	return func(config *WorkerConfig) { config.Thread = thread }
}

// DefaultWorkerConfig returns the defaults of Python's Worker constructor:
// name "", group "default", description "", exit_on_error true, thread false.
func DefaultWorkerConfig() WorkerConfig {
	return WorkerConfig{Group: workerDefaultGroup, ExitOnError: true}
}

// RunWorkerConfig holds the keyword arguments of DOMNode.run_worker and
// WorkerManager._new_worker.
type RunWorkerConfig struct {
	WorkerConfig
	Start     bool
	Exclusive bool
}

// RunWorkerOption configures RunWorker and WorkerManager.NewWorker.
type RunWorkerOption func(*RunWorkerConfig)

// WithRunWorkerName sets the worker name.
func WithRunWorkerName(name string) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.Name = name }
}

// WithRunWorkerGroup sets the worker group.
func WithRunWorkerGroup(group string) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.Group = group }
}

// WithRunWorkerDescription sets the worker description.
func WithRunWorkerDescription(description string) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.Description = description }
}

// WithRunWorkerExitOnError sets whether the app exits if the worker raises an
// error.
func WithRunWorkerExitOnError(exitOnError bool) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.ExitOnError = exitOnError }
}

// WithRunWorkerStart sets whether the worker starts immediately.
func WithRunWorkerStart(start bool) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.Start = start }
}

// WithRunWorkerExclusive cancels all workers in the same group before adding
// this one.
func WithRunWorkerExclusive(exclusive bool) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.Exclusive = exclusive }
}

// WithRunWorkerThread marks the worker as a thread worker.
func WithRunWorkerThread(thread bool) RunWorkerOption {
	return func(config *RunWorkerConfig) { config.Thread = thread }
}

// DefaultRunWorkerConfig returns the defaults of DOMNode.run_worker:
// group "default", exit_on_error true, start true, exclusive false, thread
// false.
func DefaultRunWorkerConfig() RunWorkerConfig {
	return RunWorkerConfig{WorkerConfig: DefaultWorkerConfig(), Start: true}
}

// ---------------------------------------------------------------------------
// Worker
// ---------------------------------------------------------------------------

// workerSequence provides a stable creation order tie-breaker for
// WorkerManager iteration.
var workerSequence struct {
	sync.Mutex
	next uint64
}

// Worker manages concurrent work, either a task or a thread (Python's Worker).
type Worker struct {
	node        any
	work        any
	name        string
	group       string
	description string
	exitOnError bool
	thread      bool

	cancelledEvent chan struct{}
	cancelledOnce  sync.Once

	mu             sync.Mutex
	state          WorkerState
	err            error
	completedSteps int
	totalSteps     *int
	cancelled      bool
	createdTime    float64
	sequence       uint64
	result         any
	started        bool
	done           chan struct{}
	doneCallback   func(*Worker)
	ctx            context.Context
	cancel         context.CancelFunc
}

// NewWorker creates a Worker (Python's Worker(node, work, *, name="",
// group="default", description="", exit_on_error=True, thread=False)).
func NewWorker(node any, work any, options ...WorkerOption) *Worker {
	config := DefaultWorkerConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	description := config.Description
	if runes := []rune(description); len(runes) > 1000 {
		description = string(runes[:1000]) + "..."
	}
	workerSequence.Lock()
	workerSequence.next++
	sequence := workerSequence.next
	workerSequence.Unlock()

	worker := &Worker{
		node:           node,
		work:           work,
		name:           config.Name,
		group:          config.Group,
		description:    description,
		exitOnError:    config.ExitOnError,
		thread:         config.Thread,
		cancelledEvent: make(chan struct{}),
		state:          WorkerStatePending,
		createdTime:    GetTime(),
		sequence:       sequence,
	}
	workerPostMessage(node, NewWorkerStateChanged(worker, WorkerStatePending))
	return worker
}

// workerPostMessage posts a message to a DOM node or MessagePump.
func workerPostMessage(node any, message any) bool {
	if node == nil || message == nil {
		return false
	}
	if poster, ok := node.(interface{ PostMessage(any) bool }); ok {
		return poster.PostMessage(message)
	}
	if pump := domNodeOf(node); pump != nil {
		return pump.PostMessage(message)
	}
	if pump, ok := node.(*MessagePump); ok && pump != nil {
		return pump.PostMessage(message)
	}
	return false
}

// Node returns the node where this worker was run from (Python's Worker.node).
func (w *Worker) Node() any {
	if w == nil {
		return nil
	}
	return w.node
}

// Name returns the worker name.
func (w *Worker) Name() string {
	if w == nil {
		return ""
	}
	return w.name
}

// Group returns the worker group.
func (w *Worker) Group() string {
	if w == nil {
		return ""
	}
	return w.group
}

// Description returns the worker description.
func (w *Worker) Description() string {
	if w == nil {
		return ""
	}
	return w.description
}

// ExitOnError reports whether the app exits if the worker raises an error.
func (w *Worker) ExitOnError() bool {
	if w == nil {
		return false
	}
	return w.exitOnError
}

// IsThreadWorker reports whether the worker was created as a thread worker.
func (w *Worker) IsThreadWorker() bool {
	if w == nil {
		return false
	}
	return w.thread
}

// State returns the current state of the worker (Python's Worker.state).
func (w *Worker) State() WorkerState {
	if w == nil {
		return WorkerStatePending
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

// SetState sets the state and posts a WorkerStateChanged message if it
// changed (Python's Worker.state setter).
func (w *Worker) SetState(state WorkerState) {
	if w == nil {
		return
	}
	w.mu.Lock()
	changed := state != w.state
	w.state = state
	w.mu.Unlock()
	if changed {
		workerPostMessage(w.node, NewWorkerStateChanged(w, state))
	}
}

// IsCancelled reports whether the work has been cancelled (Python's
// is_cancelled). Note that cancelled work may still be running.
func (w *Worker) IsCancelled() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cancelled
}

// IsRunning reports whether the worker is running (Python's is_running).
func (w *Worker) IsRunning() bool { return w != nil && w.State() == WorkerStateRunning }

// IsFinished reports whether the worker has finished (cancelled, error, or
// success) (Python's is_finished).
func (w *Worker) IsFinished() bool {
	switch w.State() {
	case WorkerStateCancelled, WorkerStateError, WorkerStateSuccess:
		return true
	case WorkerStatePending, WorkerStateRunning:
		return false
	}
	return false
}

// CompletedSteps returns the number of completed steps.
func (w *Worker) CompletedSteps() int {
	if w == nil {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.completedSteps
}

// TotalSteps returns the number of total steps, or nil if indeterminate.
func (w *Worker) TotalSteps() *int {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.totalSteps == nil {
		return nil
	}
	value := *w.totalSteps
	return &value
}

// Progress returns progress as a percentage, clamped between 0 and 100. If
// the total steps is nil (or 0) this returns 0.
func (w *Worker) Progress() float64 {
	if w == nil {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.totalSteps == nil || *w.totalSteps == 0 {
		return 0.0
	}
	progress := (float64(w.completedSteps) / float64(*w.totalSteps)) * 100.0
	if progress < 0 {
		return 0
	}
	if progress > 100 {
		return 100
	}
	return progress
}

// Result returns the result of the worker, or nil if there is no result.
func (w *Worker) Result() any {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.result
}

// Error returns the error raised by the worker, or nil if there was no error.
func (w *Worker) Error() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

// CreatedTime returns the monotonic creation time of the worker (Python's
// Worker._created_time).
func (w *Worker) CreatedTime() float64 {
	if w == nil {
		return 0
	}
	return w.createdTime
}

// CancelledEvent returns a channel which is closed when the worker is
// cancelled (Python's Worker.cancelled_event threading.Event).
func (w *Worker) CancelledEvent() <-chan struct{} {
	if w == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return w.cancelledEvent
}

// Update updates the number of completed steps (Python's Worker.update).
//
// completedSteps is added to the completed steps, or nil to leave them
// unchanged (Python's None). totalSteps may be omitted or -1 to leave the
// total unchanged, nil (a nil *int) for indeterminate, or a value (clamped to
// at least 0).
func (w *Worker) Update(completedSteps *int, totalSteps ...*int) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if completedSteps != nil {
		w.completedSteps += *completedSteps
	}
	if len(totalSteps) > 0 {
		switch {
		case totalSteps[0] == nil:
			w.totalSteps = nil
		case *totalSteps[0] != -1:
			value := *totalSteps[0]
			if value < 0 {
				value = 0
			}
			w.totalSteps = &value
		}
	}
}

// Advance advances the number of completed steps by steps (default 1)
// (Python's Worker.advance).
func (w *Worker) Advance(steps ...int) {
	if w == nil {
		return
	}
	delta := 1
	if len(steps) > 0 {
		delta = steps[0]
	}
	w.mu.Lock()
	w.completedSteps += delta
	w.mu.Unlock()
}

// Context returns the worker's cancellation context (nil before the worker is
// started). Work functions accepting a context.Context receive it.
func (w *Worker) Context() context.Context {
	if w == nil {
		return context.Background()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ctx == nil {
		return context.Background()
	}
	return w.ctx
}

// Run runs the work (Python's Worker.run). Implementations may call this from
// custom workers; NewWorker's workers run it automatically when started.
func (w *Worker) Run() (any, error) {
	if w == nil {
		return nil, NewWorkerError("nil worker")
	}
	return w.runWork()
}

// workerUnsupportedError returns the error for work that cannot be run by this
// worker (Python's Worker._run error paths).
func (w *Worker) workerUnsupportedError() error {
	if w.thread {
		return NewWorkerError("Unsupported attempt to run a thread worker")
	}
	return NewWorkerError("Unsupported attempt to run an async worker")
}

// runWork invokes the worker's work, handling callables, awaitables and
// context-aware functions.
func (w *Worker) runWork() (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
			result = nil
		}
	}()

	work := w.work
	if work == nil {
		return nil, w.workerUnsupportedError()
	}

	// Awaitable values.
	if awaitable, ok := work.(ResultAwaitable); ok {
		return awaitable.Await()
	}
	if awaitable, ok := work.(txreactive.Awaitable); ok {
		return nil, awaitable.Await()
	}

	value := reflect.ValueOf(work)
	if value.Kind() != reflect.Func {
		return nil, w.workerUnsupportedError()
	}
	fnType := value.Type()
	contextType := reflect.TypeOf((*context.Context)(nil)).Elem()
	var callArgs []reflect.Value
	switch {
	case fnType.NumIn() == 0:
	case fnType.NumIn() == 1 && fnType.In(0).Implements(contextType):
		callArgs = []reflect.Value{reflect.ValueOf(w.Context())}
	default:
		return nil, w.workerUnsupportedError()
	}
	results := value.Call(callArgs)
	switch len(results) {
	case 0:
		return nil, nil //nolint:nilnil // mirrors Python's None result
	case 1:
		single := results[0]
		if !single.IsValid() {
			return nil, nil //nolint:nilnil // mirrors Python's None result
		}
		if single.Kind() == reflect.Interface && single.IsNil() {
			return nil, nil //nolint:nilnil // mirrors Python's None result
		}
		if errorType := reflect.TypeOf((*error)(nil)).Elem(); fnType.Out(0).Implements(errorType) {
			if single.IsNil() {
				return nil, nil //nolint:nilnil // mirrors Python's None result
			}
			if errValue, ok := single.Interface().(error); ok {
				return nil, errValue
			}
		}
		resultValue := single.Interface()
		if awaitable, ok := resultValue.(ResultAwaitable); ok {
			return awaitable.Await()
		}
		if awaitable, ok := resultValue.(txreactive.Awaitable); ok {
			return nil, awaitable.Await()
		}
		return resultValue, nil
	case 2:
		errorType := reflect.TypeOf((*error)(nil)).Elem()
		if !fnType.Out(1).Implements(errorType) {
			return nil, NewWorkerError("Unsupported attempt to run an async worker")
		}
		var callErr error
		if !results[1].IsNil() {
			if errValue, ok := results[1].Interface().(error); ok {
				callErr = errValue
			}
		}
		var first any
		if !results[0].IsValid() || (results[0].Kind() == reflect.Interface && results[0].IsNil()) {
			first = nil
		} else {
			first = results[0].Interface()
		}
		if callErr != nil {
			return nil, callErr
		}
		if awaitable, ok := first.(ResultAwaitable); ok {
			return awaitable.Await()
		}
		if awaitable, ok := first.(txreactive.Awaitable); ok {
			return nil, awaitable.Await()
		}
		return first, nil
	default:
		return nil, w.workerUnsupportedError()
	}
}

// Start starts the worker (Python's Worker._start).
//
// If the worker has already been started this is a no-op. The optional
// doneCallback is invoked when the worker completes, before Wait returns.
func (w *Worker) Start(app any, doneCallback ...func(*Worker)) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return
	}
	w.started = true
	w.done = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	w.ctx = ctx
	w.cancel = cancel
	if len(doneCallback) > 0 {
		w.doneCallback = doneCallback[0]
	}
	w.mu.Unlock()

	w.SetState(WorkerStateRunning)
	go w.runTask(app)
}

// runTask runs the worker in its own goroutine (Python's Worker._run).
func (w *Worker) runTask(app any) {
	w.mu.Lock()
	done := w.done
	w.mu.Unlock()

	popWorker := pushActiveWorker(w)
	defer popWorker()

	// Python runs the worker inside app._context(); in Go this means making
	// the app's message pump the active pump for this goroutine.
	var popPump func()
	if app != nil {
		if dn := domNodeOf(app); dn != nil {
			popPump = pushActiveMessagePump(&dn.MessagePump)
		}
	}
	if popPump != nil {
		defer popPump()
	}

	w.SetState(WorkerStateRunning)

	result, err := w.runWork()

	w.mu.Lock()
	cancelled := w.cancelled
	ctxErr := w.ctx.Err()
	w.mu.Unlock()

	switch {
	case err != nil && cancelled && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctxErr != nil):
		w.mu.Lock()
		w.err = err
		w.mu.Unlock()
		w.SetState(WorkerStateCancelled)
	case err != nil:
		w.mu.Lock()
		w.err = err
		w.mu.Unlock()
		w.SetState(WorkerStateError)
		workerLog(app, w, "failed", fmt.Sprintf("%v", err))
		if w.exitOnError {
			workerHandleException(app, NewWorkerFailed(err))
		}
	case cancelled && ctxErr != nil:
		w.mu.Lock()
		w.err = ctxErr
		w.mu.Unlock()
		w.SetState(WorkerStateCancelled)
	default:
		w.mu.Lock()
		w.result = result
		w.mu.Unlock()
		w.SetState(WorkerStateSuccess)
	}

	w.mu.Lock()
	doneCallback := w.doneCallback
	w.mu.Unlock()
	if doneCallback != nil {
		doneCallback(w)
	}
	if done != nil {
		close(done)
	}
}

// workerLog optionally forwards worker log lines to an app implementing
// LogWorker(worker *Worker, args ...any).
func workerLog(app any, worker *Worker, args ...any) {
	if app == nil {
		return
	}
	if logger, ok := app.(interface {
		LogWorker(worker *Worker, args ...any)
	}); ok {
		logger.LogWorker(worker, args...)
	}
}

// workerHandleException forwards a worker exception to the app
// (Python: app._handle_exception(error)).
func workerHandleException(app any, err error) {
	if app == nil || err == nil {
		return
	}
	if handler, ok := app.(interface{ HandleException(error) }); ok {
		handler.HandleException(err)
		return
	}
	if host, ok := app.(AppHost); ok {
		host.HandleException(err)
	}
}

// Cancel cancels the worker (Python's Worker.cancel).
func (w *Worker) Cancel() {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.cancelled = true
	cancel := w.cancel
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.cancelledOnce.Do(func() { close(w.cancelledEvent) })
}

// Wait waits for the work to complete (Python's Worker.wait).
//
// It returns a *DeadlockError if called from within the worker itself, a
// *WorkerError if the worker was not started, a *WorkerFailed if the worker
// raised an error and a *WorkerCancelled if the worker was cancelled.
func (w *Worker) Wait() (any, error) {
	if w == nil {
		return nil, NewWorkerError("Worker must be started before calling this method.")
	}
	if current := currentActiveWorker(); current == w {
		return nil, NewDeadlockError("Can't call worker.wait from within the worker function!")
	}
	w.mu.Lock()
	state := w.state
	done := w.done
	w.mu.Unlock()
	if state == WorkerStatePending || done == nil {
		return nil, NewWorkerError("Worker must be started before calling this method.")
	}
	<-done
	w.mu.Lock()
	state = w.state
	err := w.err
	result := w.result
	w.mu.Unlock()
	switch state {
	case WorkerStateError:
		if err == nil {
			err = NewWorkerError("Worker raised an exception")
		}
		return nil, NewWorkerFailed(err)
	case WorkerStateCancelled:
		return nil, NewWorkerCancelled("Worker was cancelled, and did not complete.")
	case WorkerStatePending, WorkerStateRunning, WorkerStateSuccess:
	}
	return result, nil
}

// WaitContext waits for the work to complete, returning early with ctx.Err()
// if ctx is cancelled first.
func (w *Worker) WaitContext(ctx context.Context) (any, error) {
	if w == nil {
		return nil, NewWorkerError("Worker must be started before calling this method.")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if current := currentActiveWorker(); current == w {
		return nil, NewDeadlockError("Can't call worker.wait from within the worker function!")
	}
	w.mu.Lock()
	state := w.state
	done := w.done
	w.mu.Unlock()
	if state == WorkerStatePending || done == nil {
		return nil, NewWorkerError("Worker must be started before calling this method.")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // returns ctx.Err() directly like Python's cancellation error
	case <-done:
	}
	w.mu.Lock()
	state = w.state
	err := w.err
	result := w.result
	w.mu.Unlock()
	switch state {
	case WorkerStateError:
		if err == nil {
			err = NewWorkerError("Worker raised an exception")
		}
		return nil, NewWorkerFailed(err)
	case WorkerStateCancelled:
		return nil, NewWorkerCancelled("Worker was cancelled, and did not complete.")
	case WorkerStatePending, WorkerStateRunning, WorkerStateSuccess:
	}
	return result, nil
}

// String returns a representation of the worker similar to Python's
// rich repr.
func (w *Worker) String() string {
	if w == nil {
		return "Worker()"
	}
	return fmt.Sprintf(
		"Worker(%s, name=%s, group=%s, description=%s, progress=%.1f)",
		w.State().Name(), txpycompat.StrRepr(w.name), txpycompat.StrRepr(w.group),
		txpycompat.StrRepr(w.description), w.Progress(),
	)
}

// waitForWorkerCondition is a small helper used by tests.
func waitForWorkerCondition(condition func() bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if condition() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

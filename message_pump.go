package textual

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	txreactive "github.com/chhongzh/go-textual/reactive"
	txtexterrors "github.com/chhongzh/go-textual/texterrors"
)

// message_pump.go is a Go port of textual/message_pump.py.
//
// Python's MessagePump is built around asyncio tasks, an unbounded asyncio
// queue and context variables. This port models those with:
//
//   - a goroutine running the message loop (started by StartMessages),
//   - an unbounded, mutex-protected message queue with a notification channel,
//   - per-pump (optionally shared with the parent) prevent stacks,
//   - Go-native handler dispatch: typed handlers registered with OnMessage or
//     OnSelector, plus interface-based built-in OnXxx handlers invoked through
//     a static type switch and typed interface assertions.
//
// Handler methods may return an error (or nothing); non-nil errors are treated
// like Python exceptions raised by a handler. Callbacks use typed Go
// signatures (func(), func() error); registered handlers are invoked directly
// rather than through reflection.
//
// Cross-module types that are not part of this file (App, Timer, Signal,
// Reactive, Widget, DOMNode) are reached through small interfaces and hooks
// documented below:
//
//   - AppHost: the subset of App used by MessagePump (IsRunning, IsClosing,
//     IsClosed, IsExit, Features, HandleException, Screen).
//   - InvokeLaterHost: optional interface implemented by App/Screen to handle
//     call_after_refresh notifications.
//   - Timer / TimerEvent (timer.go): SetTimer and SetInterval return *Timer.
//   - Signal (signal.go): MessageSignal exposes a Signal[MessageItem].
//
// The built-in App-dependent methods (OnEvent, OnCallback, OnTimer,
// OnCloseMessages, OnInvokeLater) are exported methods on MessagePump so they
// can be found by the same reflection dispatch as user handlers.

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// MessagePumpError is the base error type for message pump errors.
type MessagePumpError struct {
	// Message is the error message.
	Message string
	// Err is an optional wrapped error.
	Err error
}

// Error implements the error interface.
func (e *MessagePumpError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "message pump error"
}

// Unwrap returns the wrapped error, if any.
func (e *MessagePumpError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewMessagePumpError constructs a MessagePumpError.
func NewMessagePumpError(message string, err ...error) *MessagePumpError {
	result := &MessagePumpError{Message: message}
	if len(err) > 0 {
		result.Err = err[0]
	}
	return result
}

// MessagePumpClosed is returned by the message loop when the message pump has
// closed (mirrors textual.message_pump.MessagePumpClosed).
type MessagePumpClosed struct {
	MessagePumpError
}

// Error implements the error interface.
func (e *MessagePumpClosed) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return "the message pump is closed"
}

// NewMessagePumpClosed constructs a MessagePumpClosed error.
func NewMessagePumpClosed(message string) *MessagePumpClosed {
	return &MessagePumpClosed{MessagePumpError: MessagePumpError{Message: message}}
}

// CallbackError is raised when a timer callback fails
// (mirrors textual.message_pump.CallbackError).
type CallbackError struct {
	MessagePumpError
	// Callback is the callback which failed.
	Callback any
}

// Error implements the error interface.
func (e *CallbackError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return "unable to run callback"
}

// NewCallbackError constructs a CallbackError.
func NewCallbackError(message string, callback any, err ...error) *CallbackError {
	result := &CallbackError{
		MessagePumpError: MessagePumpError{Message: message},
		Callback:         callback,
	}
	if len(err) > 0 {
		result.Err = err[0]
	}
	return result
}

func isMessagePumpClosedError(err error) bool {
	var closed *MessagePumpClosed
	return errors.As(err, &closed)
}

// ---------------------------------------------------------------------------
// App/dependency interfaces
// ---------------------------------------------------------------------------

// AppHost is the subset of textual.App used by MessagePump. The App port
// (or a test double) implements this interface; it can be attached with
// SetApp or exposed by the pump's owner/parent chain.
type AppHost interface {
	// IsRunning reports whether the app is running.
	IsRunning() bool
	// IsClosing reports whether the app is closing.
	IsClosing() bool
	// IsClosed reports whether the app is closed.
	IsClosed() bool
	// IsExit reports whether the app should exit.
	IsExit() bool
	// Features returns app feature flags (used for the "debug" feature).
	Features() map[string]bool
	// HandleException handles an exception raised by a message handler.
	HandleException(err error)
	// Screen returns the active screen (may be nil).
	Screen() any
}

// InvokeLaterHost is implemented by an App or Screen that supports
// call_after_refresh (Python's Screen._invoke_later).
type InvokeLaterHost interface {
	InvokeLater(callback func() error, sender *MessagePump)
}

// MessagePumpHooks allows embedders to replace parts of the message pump
// lifecycle without monkey-patching methods. Methods defined on the owner type
// take precedence over these hooks where both are supported.
type MessagePumpHooks struct {
	// PreProcess overrides the pre-processing step (Compose/Mount dispatch).
	PreProcess func(pump *MessagePump) bool
	// PostMount is called after the object has been mounted.
	PostMount func(pump *MessagePump)
	// MessageLoopExit is called when the message loop has completed.
	MessageLoopExit func(pump *MessagePump)
	// ResetObject resets reactive state (Reactive._reset_object).
	ResetObject func(pump *MessagePump)
	// ClearWatchers clears reactive watchers (Reactive._clear_watchers).
	ClearWatchers func(pump *MessagePump)
	// HandleException handles an exception when no AppHost/owner handler exists.
	HandleException func(err error)
	// SlowMessage is called when a message takes longer than SLOW_THRESHOLD
	// while the app's debug feature is enabled.
	SlowMessage func(message MessageItem, elapsed time.Duration)
}

// ---------------------------------------------------------------------------
// Active message pump tracking (active_message_pump contextvar)
// ---------------------------------------------------------------------------

var (
	activePumpMu    sync.Mutex
	activePumpStack = map[uint64][]*MessagePump{}
	activePumpCount atomic.Int64
)

// pushActiveMessagePump makes pump the active message pump for the current
// goroutine and returns a function which restores the previous pump.
func pushActiveMessagePump(pump *MessagePump) func() {
	if pump == nil {
		return func() {}
	}
	id := currentGoroutineID()
	activePumpMu.Lock()
	activePumpStack[id] = append(activePumpStack[id], pump)
	activePumpMu.Unlock()
	activePumpCount.Add(1)
	var once sync.Once
	return func() {
		once.Do(func() {
			activePumpMu.Lock()
			stack := activePumpStack[id]
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				delete(activePumpStack, id)
			} else {
				activePumpStack[id] = stack
			}
			activePumpMu.Unlock()
			activePumpCount.Add(-1)
		})
	}
}

// currentActiveMessagePump returns the active message pump for the current
// goroutine, or nil.
func currentActiveMessagePump() *MessagePump {
	if activePumpCount.Load() == 0 {
		return nil
	}
	id := currentGoroutineID()
	activePumpMu.Lock()
	defer activePumpMu.Unlock()
	stack := activePumpStack[id]
	if len(stack) == 0 {
		return nil
	}
	return stack[len(stack)-1]
}

// ---------------------------------------------------------------------------
// Message queue and prevent stack
// ---------------------------------------------------------------------------

type queuedMessage struct {
	message       MessageItem
	closeSentinel bool
}

// messageQueue is an unbounded FIFO queue with a notification channel. It
// mirrors asyncio.Queue's put_nowait/get/get_nowait semantics for a single
// consumer.
type messageQueue struct {
	mu     sync.Mutex
	items  []queuedMessage
	head   int
	notify chan struct{}
}

func newMessageQueue() *messageQueue {
	return &messageQueue{notify: make(chan struct{}, 1)}
}

func (q *messageQueue) signal() {
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

func (q *messageQueue) put(message MessageItem) {
	q.mu.Lock()
	q.items = append(q.items, queuedMessage{message: message})
	q.mu.Unlock()
	q.signal()
}

func (q *messageQueue) putSentinel() {
	q.mu.Lock()
	q.items = append(q.items, queuedMessage{closeSentinel: true})
	q.mu.Unlock()
	q.signal()
}

func (q *messageQueue) tryGet() (queuedMessage, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.head >= len(q.items) {
		return queuedMessage{}, false
	}
	item := q.items[q.head]
	q.items[q.head] = queuedMessage{}
	q.head++
	if q.head == len(q.items) {
		q.items = q.items[:0]
		q.head = 0
	} else if q.head > 64 && q.head*2 >= len(q.items) {
		copied := make([]queuedMessage, len(q.items)-q.head)
		copy(copied, q.items[q.head:])
		q.items = copied
		q.head = 0
	}
	return item, true
}

func (q *messageQueue) get() queuedMessage {
	for {
		q.mu.Lock()
		if q.head < len(q.items) {
			item := q.items[q.head]
			q.items[q.head] = queuedMessage{}
			q.head++
			if q.head == len(q.items) {
				q.items = q.items[:0]
				q.head = 0
			}
			q.mu.Unlock()
			return item
		}
		notify := q.notify
		q.mu.Unlock()
		<-notify
	}
}

func (q *messageQueue) empty() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.head >= len(q.items)
}

func (q *messageQueue) size() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items) - q.head
}

// preventStack mirrors the ContextVar prevent_message_types_stack.
type preventStack struct {
	mu     sync.Mutex
	frames []map[reflect.Type]struct{}
}

func newPreventStack() *preventStack {
	return &preventStack{frames: []map[reflect.Type]struct{}{{}}}
}

func (s *preventStack) snapshot() []reflect.Type {
	s.mu.Lock()
	defer s.mu.Unlock()
	top := s.frames[len(s.frames)-1]
	if len(top) == 0 {
		return nil
	}
	types := make([]reflect.Type, 0, len(top))
	for messageType := range top {
		types = append(types, messageType)
	}
	return types
}

func (s *preventStack) push(messageTypes []reflect.Type) {
	s.mu.Lock()
	defer s.mu.Unlock()
	top := s.frames[len(s.frames)-1]
	next := make(map[reflect.Type]struct{}, len(top)+len(messageTypes))
	for messageType := range top {
		next[messageType] = struct{}{}
	}
	for _, messageType := range messageTypes {
		if messageType != nil {
			next[messageType] = struct{}{}
		}
	}
	s.frames = append(s.frames, next)
}

func (s *preventStack) pop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.frames) > 1 {
		s.frames = s.frames[:len(s.frames)-1]
	}
}

func (s *preventStack) contains(messageType reflect.Type) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	top := s.frames[len(s.frames)-1]
	_, ok := top[messageType]
	return ok
}

// normalizeMessageType converts a message type argument (reflect.Type, message
// value, pointer, or typed nil pointer) into the canonical pointer type.
func normalizeMessageType(value any) reflect.Type {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case reflect.Type:
		return canonicalMessageType(typed)
	case MessageItem:
		return reflect.TypeOf(typed)
	}
	return canonicalMessageType(reflect.TypeOf(value))
}

func normalizeMessageTypes(values []any) []reflect.Type {
	if len(values) == 0 {
		return nil
	}
	result := make([]reflect.Type, 0, len(values))
	for _, value := range values {
		if messageType := normalizeMessageType(value); messageType != nil {
			result = append(result, messageType)
		}
	}
	return result
}

// ---------------------------------------------------------------------------
// MessagePump
// ---------------------------------------------------------------------------

// MessagePump is the base class which supplies a message pump
// (textual.message_pump.MessagePump).
type MessagePump struct {
	initOnce sync.Once

	mu sync.Mutex

	owner  any
	parent *MessagePump
	appRef AppHost

	running bool
	closing bool
	closed  bool
	domRoot bool

	disabledMessages map[reflect.Type]struct{}

	pendingMessage MessageItem
	pendingSet     bool
	queue          *messageQueue

	taskCh        chan struct{}
	taskErr       error
	loopGoroutine atomic.Uint64

	timers map[*Timer]struct{}

	lastIdle float64
	maxIdle  *float64

	mounted     bool
	mountedCh   chan struct{}
	mountedOnce sync.Once

	nextCallbacks []MessageItem
	afterRefresh  []func() error

	preventStack     *preventStack
	preventedOnMount []reflect.Type
	mountSnapshotSet bool

	messageSignal *txreactive.Signal[MessageItem]
	hooks         MessagePumpHooks
	messageHook   func(MessageItem)
	errors        []error

	// handlers holds the typed handlers registered with OnMessage and
	// OnSelector. The zero value is ready for use.
	handlers handlerRegistry
}

// NewMessagePump constructs a MessagePump with an optional parent and owner.
// The owner is the outer object (for example a Widget) on which handler
// methods are looked up; when omitted the pump itself is used as the owner.
func NewMessagePump(parent *MessagePump, owner ...any) *MessagePump {
	pump := &MessagePump{}
	if len(owner) > 0 {
		pump.owner = owner[0]
	}
	if parent != nil {
		parent.ensureInit()
		pump.parent = parent
	}
	pump.ensureInit()
	return pump
}

// Init initializes a zero-value embedded MessagePump. It records the owner
// (the outer struct), attaches it to parent, and captures the prevented
// message types currently active (Python's _prevented_messages_on_mount).
func (p *MessagePump) Init(owner any, parent *MessagePump) {
	if parent != nil {
		parent.ensureInit()
	}
	p.owner = owner
	if parent != nil {
		p.mu.Lock()
		p.parent = parent
		p.mu.Unlock()
	}
	p.ensureInit()
	if parent != nil && parent.preventStack != nil {
		p.preventStack = parent.preventStack
	}
	p.preventedOnMount = p.preventedMessageTypes()
	p.mountSnapshotSet = true
}

func (p *MessagePump) ensureInit() {
	p.initOnce.Do(func() {
		p.queue = newMessageQueue()
		p.mountedCh = make(chan struct{})
		p.preventStack = newPreventStack()
		p.disabledMessages = make(map[reflect.Type]struct{})
		p.timers = make(map[*Timer]struct{})
		p.messageSignal = txreactive.NewSignal[MessageItem](p, "messages")
		p.lastIdle = messageNow()
		if p.parent != nil && p.parent != p {
			// Note: initOnce runs without the pump mutex; parent may initialize
			// itself recursively.
			p.parent.ensureInit()
			p.preventStack = p.parent.preventStack
		}
		if !p.mountSnapshotSet {
			p.preventedOnMount = p.preventStack.snapshot()
			p.mountSnapshotSet = true
		}
	})
}

// ---------------------------------------------------------------------------
// Parent / owner / app / accessors
// ---------------------------------------------------------------------------

// Owner returns the outer object on which handlers are looked up.
func (p *MessagePump) Owner() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.owner
}

// SetOwner sets the outer object on which handlers are looked up.
func (p *MessagePump) SetOwner(owner any) {
	p.mu.Lock()
	p.owner = owner
	p.mu.Unlock()
}

// Parent returns the parent message pump, or nil.
func (p *MessagePump) Parent() *MessagePump {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.parent
}

// HasParent reports whether the pump has a parent.
func (p *MessagePump) HasParent() bool { return p.Parent() != nil }

// Attach sets the parent, linking this node to the tree (Python's _attach).
func (p *MessagePump) Attach(parent *MessagePump) {
	p.ensureInit()
	if parent != nil {
		parent.ensureInit()
	}
	p.mu.Lock()
	p.parent = parent
	p.mu.Unlock()
	if parent != nil && parent.preventStack != nil {
		p.preventStack = parent.preventStack
	}
}

// Detach sets the parent to nil (Python's _detach).
func (p *MessagePump) Detach() {
	p.mu.Lock()
	p.parent = nil
	p.mu.Unlock()
}

// SetParent is an alias for Attach.
func (p *MessagePump) SetParent(parent *MessagePump) { p.Attach(parent) }

// SetApp sets the AppHost used by this pump.
func (p *MessagePump) SetApp(app AppHost) {
	p.mu.Lock()
	p.appRef = app
	p.mu.Unlock()
}

// App returns the AppHost for this pump, searching the owner and parent chain.
// It returns nil when no app is available.
func (p *MessagePump) App() AppHost {
	p.ensureInit()
	p.mu.Lock()
	appRef := p.appRef
	p.mu.Unlock()
	if appRef != nil {
		return appRef
	}
	for node := p; node != nil; node = node.Parent() {
		node.mu.Lock()
		owner := node.owner
		node.mu.Unlock()
		if owner != nil {
			if host, ok := owner.(AppHost); ok {
				return host
			}
		}
		if host, ok := any(node).(AppHost); ok {
			return host
		}
	}
	return nil
}

// SetDOMRoot marks this pump as the DOM root (App). It is equivalent to
// overriding is_dom_root.
func (p *MessagePump) SetDOMRoot(value bool) {
	p.ensureInit()
	p.mu.Lock()
	p.domRoot = value
	p.mu.Unlock()
}

// IsDOMRoot reports whether this node is a root node (i.e. the App).
func (p *MessagePump) IsDOMRoot() bool {
	p.ensureInit()
	p.mu.Lock()
	value := p.domRoot
	p.mu.Unlock()
	return value
}

func (p *MessagePump) callIsDOMRoot() bool {
	if value, ok := p.ownerHook("IsDOMRoot"); ok {
		if handler, ok := value.(interface{ IsDOMRoot() bool }); ok {
			var result bool
			if err := recoverHandlerCall(func() error {
				result = handler.IsDOMRoot()
				return nil
			}); err == nil {
				return result
			}
		}
	}
	return p.IsDOMRoot()
}

// IsRunning reports whether the message pump is running.
func (p *MessagePump) IsRunning() bool {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// SetRunning sets the running flag (used by custom App run loops).
func (p *MessagePump) SetRunning(value bool) {
	p.ensureInit()
	p.mu.Lock()
	p.running = value
	p.mu.Unlock()
}

// IsClosing reports whether the pump is in the process of closing.
func (p *MessagePump) IsClosing() bool {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closing
}

// SetClosing sets the closing flag.
func (p *MessagePump) SetClosing(value bool) {
	p.ensureInit()
	p.mu.Lock()
	p.closing = value
	p.mu.Unlock()
}

// IsClosed reports whether the pump is closed.
func (p *MessagePump) IsClosed() bool {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// SetClosed sets the closed flag.
func (p *MessagePump) SetClosed(value bool) {
	p.ensureInit()
	p.mu.Lock()
	p.closed = value
	p.mu.Unlock()
}

// IsMounted reports whether the pump has completed pre-processing (Compose /
// Mount).
func (p *MessagePump) IsMounted() bool {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mounted
}

func (p *MessagePump) setMounted() {
	p.ensureInit()
	p.mu.Lock()
	p.mounted = true
	p.mu.Unlock()
	p.mountedOnce.Do(func() { close(p.mountedCh) })
}

// MountedEvent returns a channel closed when the pump has mounted.
func (p *MessagePump) MountedEvent() <-chan struct{} {
	p.ensureInit()
	return p.mountedCh
}

// Task returns a channel closed when the current message loop task completes,
// or nil if the pump has not been started.
func (p *MessagePump) Task() <-chan struct{} {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.taskCh == nil {
		return nil
	}
	return p.taskCh
}

// Done returns a channel closed when the current task completes. If no task is
// running, it returns a closed channel.
func (p *MessagePump) Done() <-chan struct{} {
	if task := p.Task(); task != nil {
		return task
	}
	done := make(chan struct{})
	close(done)
	return done
}

// TaskError returns the error returned by the last ProcessMessages call.
func (p *MessagePump) TaskError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.taskErr
}

// MessageQueueSize returns the current size of the message queue.
func (p *MessagePump) MessageQueueSize() int {
	p.ensureInit()
	return p.queue.size()
}

// IsParentActive reports whether the parent is active.
func (p *MessagePump) IsParentActive() bool {
	parent := p.Parent()
	return parent != nil && !parent.IsClosed() && !parent.IsClosing()
}

// IsAttached reports whether this node is linked to the app through the DOM.
func (p *MessagePump) IsAttached() bool {
	p.ensureInit()
	if app := p.App(); app != nil {
		// A panic in an app's exit property is treated like NoActiveAppError.
		exited := func() (exit bool) {
			defer func() { _ = recover() }()
			return app.IsExit()
		}()
		if exited {
			return false
		}
	}
	if p.callIsDOMRoot() {
		return true
	}
	for node := p.Parent(); node != nil; node = node.Parent() {
		if node.callIsDOMRoot() {
			return true
		}
	}
	return false
}

func (p *MessagePump) isAttached() bool {
	if value, ok := p.ownerHook("IsAttached"); ok {
		if handler, ok := value.(interface{ IsAttached() bool }); ok {
			var result bool
			if err := recoverHandlerCall(func() error {
				result = handler.IsAttached()
				return nil
			}); err == nil {
				return result
			}
		}
	}
	return p.IsAttached()
}

// MessageSignal returns the signal published whenever a message is processed
// (Python's MessagePump.message_signal: Signal[Message]).
func (p *MessagePump) MessageSignal() *txreactive.Signal[MessageItem] {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.messageSignal
}

// SignalIsRunning implements SignalNode.
func (p *MessagePump) SignalIsRunning() bool { return p.IsRunning() }

// SignalIsAttached implements SignalNode.
func (p *MessagePump) SignalIsAttached() bool { return p.IsAttached() }

// SignalIsPruning implements SignalNode. Message pumps themselves are never
// pruning; DOMNode can shadow this method.
func (p *MessagePump) SignalIsPruning() bool { return false }

// SignalCallNext implements SignalNode.
func (p *MessagePump) SignalCallNext(callback func()) {
	if callback != nil {
		p.CallNext(callback)
	}
}

// SignalAncestorsWithSelf implements SignalOwner, returning this pump and its
// ancestors nearest first.
func (p *MessagePump) SignalAncestorsWithSelf() []txreactive.SignalNode {
	var nodes []txreactive.SignalNode
	seen := make(map[*MessagePump]bool)
	for node := p; node != nil && !seen[node]; node = node.Parent() {
		seen[node] = true
		nodes = append(nodes, node)
	}
	return nodes
}

// SetMessageHook installs a hook called with every dispatched message (the Go
// equivalent of the message_hook context variable used by App.run_test).
func (p *MessagePump) SetMessageHook(hook func(MessageItem)) {
	p.ensureInit()
	p.mu.Lock()
	p.messageHook = hook
	p.mu.Unlock()
}

func (p *MessagePump) getMessageHook() func(MessageItem) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.messageHook
}

// SetHooks installs lifecycle hooks.
func (p *MessagePump) SetHooks(hooks MessagePumpHooks) {
	p.ensureInit()
	p.mu.Lock()
	p.hooks = hooks
	p.mu.Unlock()
}

func (p *MessagePump) getHooks() MessagePumpHooks {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hooks
}

// SetMaxIdle sets the maximum time between idle events (Python's _max_idle).
// Pass nil to disable timed idle events.
func (p *MessagePump) SetMaxIdle(seconds *float64) {
	p.ensureInit()
	p.mu.Lock()
	if seconds == nil {
		p.maxIdle = nil
	} else {
		value := *seconds
		p.maxIdle = &value
	}
	p.mu.Unlock()
}

// MaxIdle returns the configured maximum idle time, or nil.
func (p *MessagePump) MaxIdle() *float64 {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.maxIdle == nil {
		return nil
	}
	value := *p.maxIdle
	return &value
}

// Errors returns exceptions handled by the pump (useful in tests).
func (p *MessagePump) Errors() []error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]error(nil), p.errors...)
}

// LastError returns the last handled exception, or nil.
func (p *MessagePump) LastError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.errors) == 0 {
		return nil
	}
	return p.errors[len(p.errors)-1]
}

// ---------------------------------------------------------------------------
// Prevent / disable messages
// ---------------------------------------------------------------------------

// PushPrevent temporarily prevents the given message types from being posted.
// It returns a function which restores the previous state (idiomatic use:
// defer pump.Prevent((*MyMessage)(nil))()).
//
// The stack is shared by pumps attached to the same parent, mirroring the
// ContextVar that Python uses.
func (p *MessagePump) PushPrevent(messageTypes ...any) func() {
	p.ensureInit()
	normalized := normalizeMessageTypes(messageTypes)
	if len(normalized) == 0 {
		return func() {}
	}
	p.preventStack.push(normalized)
	var once sync.Once
	return func() { once.Do(p.preventStack.pop) }
}

// Prevent is an alias for PushPrevent. The returned function must be called to
// restore the previous state.
func (p *MessagePump) Prevent(messageTypes ...any) func() {
	return p.PushPrevent(messageTypes...)
}

func (p *MessagePump) pushPreventTypes(messageTypes []reflect.Type) func() {
	p.ensureInit()
	if len(messageTypes) == 0 {
		return func() {}
	}
	p.preventStack.push(messageTypes)
	var once sync.Once
	return func() { once.Do(p.preventStack.pop) }
}

// PreventedMessageTypes returns a snapshot of the currently prevented message
// types.
func (p *MessagePump) PreventedMessageTypes() []reflect.Type {
	p.ensureInit()
	return p.preventStack.snapshot()
}

func (p *MessagePump) preventedMessageTypes() []reflect.Type {
	p.ensureInit()
	return p.preventStack.snapshot()
}

// IsPrevented reports whether a message type is currently prevented.
func (p *MessagePump) IsPrevented(messageType any) bool {
	p.ensureInit()
	normalized := normalizeMessageType(messageType)
	if normalized == nil {
		return false
	}
	return p.preventStack.contains(normalized)
}

// CheckMessageEnabled checks if a given message is enabled (allowed to be
// sent).
func (p *MessagePump) CheckMessageEnabled(message MessageItem) bool {
	if message == nil {
		return false
	}
	messageType := MessageTypeOf(message)
	p.mu.Lock()
	_, disabled := p.disabledMessages[messageType]
	p.mu.Unlock()
	return !disabled
}

func (p *MessagePump) checkMessageEnabled(message MessageItem) bool {
	if value, ok := p.ownerHook("CheckMessageEnabled"); ok {
		var result bool
		switch handler := value.(type) {
		case interface{ CheckMessageEnabled(MessageItem) bool }:
			if err := recoverHandlerCall(func() error {
				result = handler.CheckMessageEnabled(message)
				return nil
			}); err == nil {
				return result
			}
		case interface{ CheckMessageEnabled(any) bool }:
			if err := recoverHandlerCall(func() error {
				result = handler.CheckMessageEnabled(message)
				return nil
			}); err == nil {
				return result
			}
		}
	}
	return p.CheckMessageEnabled(message)
}

// DisableMessages stops the given message types from being processed.
func (p *MessagePump) DisableMessages(messageTypes ...any) {
	p.ensureInit()
	normalized := normalizeMessageTypes(messageTypes)
	p.mu.Lock()
	for _, messageType := range normalized {
		p.disabledMessages[messageType] = struct{}{}
	}
	p.mu.Unlock()
}

// EnableMessages enables processing of the given message types.
func (p *MessagePump) EnableMessages(messageTypes ...any) {
	p.ensureInit()
	normalized := normalizeMessageTypes(messageTypes)
	p.mu.Lock()
	for _, messageType := range normalized {
		delete(p.disabledMessages, messageType)
	}
	p.mu.Unlock()
}

// DisabledMessages returns the currently disabled message types.
func (p *MessagePump) DisabledMessages() []reflect.Type {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	types := make([]reflect.Type, 0, len(p.disabledMessages))
	for messageType := range p.disabledMessages {
		types = append(types, messageType)
	}
	return types
}

// ---------------------------------------------------------------------------
// Message retrieval and posting
// ---------------------------------------------------------------------------

// getMessage gets the next message on the queue, or a MessagePumpClosed error
// when the queue is closed. Mirrors MessagePump._get_message.
func (p *MessagePump) getMessage() (MessageItem, error) {
	p.ensureInit()
	if p.IsClosed() {
		return nil, NewMessagePumpClosed("The message pump is closed")
	}
	if p.pendingSet {
		message := p.pendingMessage
		p.pendingMessage = nil
		p.pendingSet = false
		return message, nil
	}
	item := p.queue.get()
	if item.closeSentinel {
		p.SetClosed(true)
		return nil, NewMessagePumpClosed("The message pump is now closed")
	}
	return item.message, nil
}

// peekMessage peeks at the message at the head of the queue without removing
// it from the queue (it is stored as the pending message). Returns nil when the
// queue is empty. Mirrors MessagePump._peek_message.
func (p *MessagePump) peekMessage() (MessageItem, error) {
	p.ensureInit()
	if !p.pendingSet {
		item, ok := p.queue.tryGet()
		if ok {
			if item.closeSentinel {
				p.SetClosed(true)
				return nil, NewMessagePumpClosed("The message pump is now closed")
			}
			p.pendingMessage = item.message
			p.pendingSet = true
		}
	}
	if p.pendingSet {
		return p.pendingMessage, nil
	}
	return nil, nil //nolint:nilnil // mirrors Python returning None when the queue is empty
}

// messageItemFromAny converts an arbitrary value to a MessageItem. The
// textual.timer.Timer type posts its TimerEvent payload (which predates the
// events port and does not embed Message) through MessageTarget.PostMessage;
// it is adapted to a real event here.
func messageItemFromAny(message any) (MessageItem, bool) {
	if message == nil {
		return nil, false
	}
	if item, ok := message.(MessageItem); ok {
		value := reflect.ValueOf(item)
		if value.IsValid() && value.Kind() == reflect.Pointer && value.IsNil() {
			return nil, false
		}
		return item, true
	}
	if timerEvent, ok := message.(*TimerEvent); ok {
		if timerEvent == nil {
			return nil, false
		}
		return newTimerEventMessage(timerEvent), true
	}
	return nil, false
}

// PostMessage posts a message onto this pump's queue.
//
// Signed as PostMessage(any) so MessagePump satisfies MessageTarget (used by
// textual.timer.Timer). Message values should implement MessageItem (any type
// embedding Message/Event does).
//
// Returns true if the message was queued for processing, otherwise false (for
// example when the pump is closing or closed, or the message is disabled).
func (p *MessagePump) PostMessage(message any) bool {
	p.ensureInit()
	item, ok := messageItemFromAny(message)
	if !ok {
		if message == nil {
			return false
		}
		if value := reflect.ValueOf(message); value.IsValid() && value.Kind() == reflect.Pointer && value.IsNil() {
			return false
		}
		// Catch the common error (forgetting to embed Message / call InitMessage).
		panic("Message is missing attributes; did you forget to call InitMessage()?")
	}
	base := item.MessageBase()
	if base == nil {
		return false
	}
	p.mu.Lock()
	if p.closing || p.closed {
		p.mu.Unlock()
		return false
	}
	p.mu.Unlock()
	if !p.checkMessageEnabled(item) {
		return false
	}
	ensureMessageMeta(item)
	// Add a copy of the prevented message types to the message so that
	// prevented messages are honoured by the event's handler.
	base.addPreventedTypes(p.preventedMessageTypes()...)
	if base.sender == nil {
		if active := currentActiveMessagePump(); active != nil {
			base.sender = active
		} else {
			base.sender = p
		}
	}
	// Re-check closing after the enabled check to keep the queue free of
	// messages posted during shutdown.
	p.mu.Lock()
	if p.closing || p.closed {
		p.mu.Unlock()
		return false
	}
	p.queue.put(item)
	p.mu.Unlock()
	return true
}

// ---------------------------------------------------------------------------
// Dispatch
// ---------------------------------------------------------------------------

// nodeInterface returns the interface value of a chain node, reporting false
// if the value cannot be interfaced (for example an unexported embedded
// field).
func nodeInterface(node typeNode) (value any, ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			value, ok = nil, false
		}
	}()
	if !node.val.IsValid() || !node.val.CanInterface() {
		return nil, false
	}
	return node.val.Interface(), true
}

// handlerNodes returns the embedding chain of the pump's owner (outermost type
// first), including the pump's own chain when the owner does not embed a
// MessagePump.
func (p *MessagePump) handlerNodes() []typeNode {
	p.mu.Lock()
	owner := p.owner
	p.mu.Unlock()
	var nodes []typeNode
	if owner != nil && owner != p {
		nodes = buildTypeChain(owner)
	}
	hasPump := false
	for _, node := range nodes {
		if isMessagePumpType(node.typ) {
			hasPump = true
			break
		}
	}
	if !hasPump {
		seen := make(map[reflect.Type]bool, len(nodes))
		for _, node := range nodes {
			seen[node.typ] = true
		}
		for _, node := range buildTypeChain(p) {
			if !seen[node.typ] {
				nodes = append(nodes, node)
			}
		}
	}
	if len(nodes) == 0 {
		nodes = buildTypeChain(p)
	}
	return nodes
}

// OnEvent is called to process an event. The default calls on_message.
func (p *MessagePump) OnEvent(event MessageItem) error {
	return p.onMessage(event)
}

// invokeOnEventNode calls the OnEvent hook declared on one chain node. It
// supports OnEvent(MessageItem), OnEvent(*Event), OnEvent() and the error
// returning variants of each.
func invokeOnEventNode(node any, event MessageItem) (bool, error) {
	switch handler := node.(type) {
	case interface{ OnEvent(MessageItem) error }:
		return true, recoverHandlerCall(func() error { return handler.OnEvent(event) })
	case interface{ OnEvent(MessageItem) }:
		return true, recoverHandlerCall(func() error {
			handler.OnEvent(event)
			return nil
		})
	case interface{ OnEvent(*Event) error }:
		if embedded, ok := messageAs[*Event](event); ok && embedded != nil {
			return true, recoverHandlerCall(func() error { return handler.OnEvent(embedded) })
		}
	case interface{ OnEvent(*Event) }:
		if embedded, ok := messageAs[*Event](event); ok && embedded != nil {
			return true, recoverHandlerCall(func() error {
				handler.OnEvent(embedded)
				return nil
			})
		}
	case interface{ OnEvent() error }:
		return true, recoverHandlerCall(func() error { return handler.OnEvent() })
	case interface{ OnEvent() }:
		return true, recoverHandlerCall(func() error {
			handler.OnEvent()
			return nil
		})
	}
	return false, nil
}

// callOnEvent invokes the outermost OnEvent override declared on the owner's
// embedding chain, falling back to the pump's own OnEvent. Unlike message
// handlers, the event hook is a single virtual method: an override replaces
// the base implementation and may call it explicitly.
func (p *MessagePump) callOnEvent(event MessageItem) error {
	for _, node := range p.handlerNodes() {
		if !methodIsDeclared(node.typ, "OnEvent") {
			continue
		}
		value, ok := nodeInterface(node)
		if !ok {
			continue
		}
		if handled, err := invokeOnEventNode(value, event); handled {
			return err
		}
	}
	return p.OnEvent(event)
}

// onMessage dispatches a message to the pump's registered handlers and the
// owner's OnXxx handler methods, then bubbles it to the parent.
func (p *MessagePump) onMessage(message MessageItem) error {
	ensureMessageMeta(message)
	base := message.MessageBase()

	// Explicitly registered typed handlers (OnMessage / OnSelector) run first,
	// in registration order. A message that was already marked prevent_default
	// before dispatch skips every handler, as in Python.
	if !base.noDefaultAction {
		if err := p.runRegisteredHandlers(message); err != nil {
			return err
		}
	}

	// Built-in OnXxx handlers declared along the owner's embedding chain,
	// outermost type first. Calling PreventDefault from a handler stops the
	// chain, matching Python's prevent_default behaviour.
	if !base.noDefaultAction {
		if err := p.runBuiltinHandlers(message, base); err != nil {
			return err
		}
	}

	// Bubble messages up the DOM (if enabled on the message).
	parent := p.Parent()
	if message.Bubble() && parent != nil && !base.stopPropagation {
		if base.sender != nil && base.sender == parent {
			// Parent is sender, so we stop propagation after parent.
			message.Stop()
		}
		if p.IsParentActive() && p.isAttached() {
			base.bubbleTo(parent)
		}
	}
	return nil
}

// runBuiltinHandlers invokes the built-in OnXxx handlers declared along the
// owner's embedding chain, outermost type first. Calling PreventDefault from a
// handler stops the chain, matching Python's prevent_default behaviour.
func (p *MessagePump) runBuiltinHandlers(message MessageItem, base *Message) error {
	handler, ok := builtinHandlerFor(message)
	if !ok {
		return nil
	}
	for _, node := range p.handlerNodes() {
		if base.noDefaultAction {
			break
		}
		if !methodIsDeclared(node.typ, handler.methodName) {
			continue
		}
		value, nodeOK := nodeInterface(node)
		if !nodeOK {
			continue
		}
		if _, err := handler.invoke(value, message); err != nil {
			return err
		}
	}
	return nil
}

// DispatchMessage dispatches a message received from the message queue.
// Python's MessagePump._dispatch_message.
func (p *MessagePump) DispatchMessage(message any) error {
	p.ensureInit()
	if message == nil {
		return nil
	}
	item, ok := messageItemFromAny(message)
	if !ok {
		if value := reflect.ValueOf(message); value.IsValid() && value.Kind() == reflect.Pointer && value.IsNil() {
			return nil
		}
		return NewMessagePumpError("Message is missing attributes; did you forget to call InitMessage()?")
	}
	ensureMessageMeta(item)
	if item.NoDispatch() {
		return nil
	}
	popActive := func() {}
	if currentActiveMessagePump() != p {
		popActive = pushActiveMessagePump(p)
	}
	defer popActive()
	base := item.MessageBase()
	if base.sender == nil {
		if active := currentActiveMessagePump(); active != nil {
			base.sender = active
		} else {
			base.sender = p
		}
	}
	if hook := p.getMessageHook(); hook != nil {
		hook(item)
	}
	restore := p.pushPreventTypes(base.PreventedTypes())
	defer restore()

	var err error
	if item.IsEvent() {
		err = p.callOnEvent(item)
	} else {
		err = p.onMessage(item)
	}
	if err == nil && p.hasPendingCallbacks() {
		p.flushNextCallbacks()
	}
	return err
}

// dispatchIdle dispatches an Idle event without going through the queue.
func (p *MessagePump) dispatchIdle(idle *Idle) {
	if idle == nil {
		return
	}
	if err := p.onMessage(idle); err != nil {
		p.handleException(err)
	}
}

// ---------------------------------------------------------------------------
// Scheduling callbacks
// ---------------------------------------------------------------------------

// runTypedCallback runs callback, converting a panic into an error.
func runTypedCallback(callback func() error) (err error) {
	if callback == nil {
		return nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
		}
	}()
	return callback()
}

// voidCallback adapts a func() callback to func() error, preserving nil.
func voidCallback(callback func()) func() error {
	if callback == nil {
		return nil
	}
	return func() error {
		callback()
		return nil
	}
}

// CallNext schedules a callback to run immediately after processing the
// current message. A nil callback panics.
func (p *MessagePump) CallNext(callback func()) {
	p.callNextTyped(voidCallback(callback), callback == nil)
}

// CallNextErr is like CallNext for callbacks that return an error.
func (p *MessagePump) CallNextErr(callback func() error) {
	p.callNextTyped(callback, callback == nil)
}

func (p *MessagePump) callNextTyped(callback func() error, isNil bool) {
	if isNil {
		panic("callback must not be nil")
	}
	p.ensureInit()
	callbackMessage := NewCallback(callback)
	callbackMessage.MessageBase().addPreventedTypes(p.preventedMessageTypes()...)
	p.mu.Lock()
	p.nextCallbacks = append(p.nextCallbacks, callbackMessage)
	p.mu.Unlock()
	p.CheckIdle()
}

// CallLater schedules a callback to run after all messages currently queued
// in this object have been processed.
func (p *MessagePump) CallLater(callback func()) bool {
	return p.callLaterTyped(voidCallback(callback))
}

// CallLaterErr is like CallLater for callbacks that return an error.
func (p *MessagePump) CallLaterErr(callback func() error) bool {
	return p.callLaterTyped(callback)
}

func (p *MessagePump) callLaterTyped(callback func() error) bool {
	p.ensureInit()
	message := NewCallback(callback)
	return p.PostMessage(message)
}

// CallAfterRefresh schedules a callback to run after all messages are
// processed and the screen has been refreshed.
func (p *MessagePump) CallAfterRefresh(callback func()) bool {
	return p.callAfterRefreshTyped(voidCallback(callback))
}

// CallAfterRefreshErr is like CallAfterRefresh for callbacks that return an
// error.
func (p *MessagePump) CallAfterRefreshErr(callback func() error) bool {
	return p.callAfterRefreshTyped(callback)
}

func (p *MessagePump) callAfterRefreshTyped(callback func() error) bool {
	p.ensureInit()
	message := newInvokeLaterMessage(callback)
	return p.PostMessage(message)
}

// WaitForRefresh waits for the next refresh. It returns false if the pump is
// not running or when called from the message loop's own goroutine (mirroring
// Python's current_task check).
func (p *MessagePump) WaitForRefresh() bool {
	p.ensureInit()
	if !p.IsRunning() {
		return false
	}
	if id := p.loopGoroutine.Load(); id != 0 && currentGoroutineID() == id {
		return false
	}
	done := make(chan struct{})
	var once sync.Once
	if !p.CallAfterRefresh(func() { once.Do(func() { close(done) }) }) {
		return false
	}
	<-done
	return true
}

func (p *MessagePump) hasPendingCallbacks() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.nextCallbacks) > 0
}

// flushNextCallbacks invokes pending callbacks in the next callbacks queue.
func (p *MessagePump) flushNextCallbacks() {
	p.mu.Lock()
	callbacks := p.nextCallbacks
	p.nextCallbacks = nil
	p.mu.Unlock()
	for _, item := range callbacks {
		if err := p.invokeScheduledCallback(item); err != nil {
			p.handleException(err)
			break
		}
	}
}

func (p *MessagePump) invokeScheduledCallback(item MessageItem) error {
	callbackEvent, ok := item.(*Callback)
	if !ok {
		return p.DispatchMessage(item)
	}
	restore := p.pushPreventTypes(callbackEvent.MessageBase().PreventedTypes())
	defer restore()
	return runTypedCallback(callbackEvent.Callback)
}

func (p *MessagePump) addAfterRefresh(callback func() error) {
	p.mu.Lock()
	p.afterRefresh = append(p.afterRefresh, callback)
	p.mu.Unlock()
}

func (p *MessagePump) flushAfterRefresh() {
	p.mu.Lock()
	callbacks := p.afterRefresh
	p.afterRefresh = nil
	p.mu.Unlock()
	for _, callback := range callbacks {
		if err := runTypedCallback(callback); err != nil {
			p.handleException(err)
			break
		}
	}
}

// CheckIdle prompts the message pump to call idle if the queue is empty.
func (p *MessagePump) CheckIdle() {
	p.ensureInit()
	if p.IsRunning() && p.queue.empty() {
		p.PostMessage(newPromptMessage())
	}
}

// ---------------------------------------------------------------------------
// Built-in handlers
// ---------------------------------------------------------------------------

// OnCallback is the default handler for Callback events.
func (p *MessagePump) OnCallback(event *Callback) error {
	if event == nil {
		return nil
	}
	if app := p.App(); app != nil {
		if app.IsClosing() {
			return nil
		}
		if app.Screen() == nil {
			return nil
		}
	}
	return runTypedCallback(event.Callback)
}

// OnTimer is the default handler for timer events.
func (p *MessagePump) OnTimer(event MessageItem) error {
	if event == nil {
		return nil
	}
	var payload *TimerEvent
	if typed, ok := event.(*timerEventMessage); ok {
		payload = typed.Payload
	}
	if app := p.App(); app != nil && !app.IsRunning() {
		return nil
	}
	event.PreventDefault()
	event.Stop()
	if payload == nil || payload.Callback == nil {
		return nil
	}
	if app := p.App(); app != nil && app.Screen() == nil {
		return nil
	}
	callback := payload.Callback
	if err := runTypedCallback(func() error { callback(); return nil }); err != nil {
		return NewCallbackError(
			fmt.Sprintf("unable to run callback %v; %v", callback, err),
			callback,
			err,
		)
	}
	return nil
}

// OnCloseMessages is the default handler for the internal CloseMessages
// message.
func (p *MessagePump) OnCloseMessages(_ MessageItem) error {
	p.CloseMessages(false)
	return nil
}

// OnInvokeLater is the default handler for the internal InvokeLater message.
func (p *MessagePump) OnInvokeLater(event MessageItem) error {
	callbackMessage, ok := event.(*invokeLaterMessage)
	if !ok {
		return nil
	}
	sender := event.MessageBase().sender
	if sender == nil {
		sender = p
	}
	if app := p.App(); app != nil {
		if !app.IsRunning() {
			return nil
		}
		if target := app.Screen(); target != nil {
			if host, ok := target.(InvokeLaterHost); ok {
				host.InvokeLater(callbackMessage.Callback, sender)
				return nil
			}
		}
		if host, ok := app.(InvokeLaterHost); ok {
			host.InvokeLater(callbackMessage.Callback, sender)
			return nil
		}
		p.addAfterRefresh(callbackMessage.Callback)
		return nil
	}
	p.addAfterRefresh(callbackMessage.Callback)
	return nil
}

// ---------------------------------------------------------------------------
// Lifecycle
// ---------------------------------------------------------------------------

// PreProcess runs before processing messages: it dispatches Compose, Mount and
// then PostMount. Returns true on success.
func (p *MessagePump) PreProcess() (ok bool) {
	p.ensureInit()
	defer p.setMounted()

	if err := p.DispatchMessage(NewCompose()); err != nil {
		p.handleException(err)
		return false
	}
	p.mu.Lock()
	mountPrevented := append([]reflect.Type(nil), p.preventedOnMount...)
	p.mu.Unlock()
	restore := p.pushPreventTypes(mountPrevented)
	err := p.DispatchMessage(NewMount())
	restore()
	if err != nil {
		p.handleException(err)
		return false
	}
	p.callPostMount()
	return true
}

// ownerHook returns the value of the outermost owner-chain node that declares
// the named lifecycle hook, skipping the base MessagePump implementation.
func (p *MessagePump) ownerHook(name string) (any, bool) {
	p.mu.Lock()
	owner := p.owner
	p.mu.Unlock()
	if owner == nil || owner == p {
		return nil, false
	}
	for _, node := range buildTypeChain(owner) {
		if isMessagePumpType(node.typ) {
			continue
		}
		if !methodIsDeclared(node.typ, name) {
			continue
		}
		if value, ok := nodeInterface(node); ok {
			return value, true
		}
	}
	return nil, false
}

func (p *MessagePump) callPreProcess() bool {
	if hook := p.getHooks().PreProcess; hook != nil {
		return hook(p)
	}
	if value, ok := p.ownerHook("PreProcess"); ok {
		switch handler := value.(type) {
		case interface{ PreProcess() bool }:
			var result bool
			if err := recoverHandlerCall(func() error {
				result = handler.PreProcess()
				return nil
			}); err != nil {
				p.handleException(err)
				return false
			}
			return result
		case interface{ PreProcess() error }:
			if err := handler.PreProcess(); err != nil {
				p.handleException(err)
				return false
			}
			return true
		case interface{ PreProcess() }:
			handler.PreProcess()
			return true
		}
	}
	return p.PreProcess()
}

// PostMount is called after the object has been mounted.
func (p *MessagePump) PostMount() {}

func (p *MessagePump) callPostMount() {
	if hook := p.getHooks().PostMount; hook != nil {
		hook(p)
		return
	}
	if value, ok := p.ownerHook("PostMount"); ok {
		switch handler := value.(type) {
		case interface{ PostMount() }:
			if err := recoverHandlerCall(func() error {
				handler.PostMount()
				return nil
			}); err != nil {
				p.handleException(err)
			}
			return
		case interface{ PostMount() error }:
			if err := recoverHandlerCall(handler.PostMount); err != nil {
				p.handleException(err)
			}
			return
		}
	}
	p.PostMount()
}

// MessageLoopExit is called when the message loop has completed.
func (p *MessagePump) MessageLoopExit() {}

func (p *MessagePump) callMessageLoopExit() {
	if hook := p.getHooks().MessageLoopExit; hook != nil {
		hook(p)
		return
	}
	if value, ok := p.ownerHook("MessageLoopExit"); ok {
		switch handler := value.(type) {
		case interface{ MessageLoopExit() }:
			if err := recoverHandlerCall(func() error {
				handler.MessageLoopExit()
				return nil
			}); err != nil {
				p.handleException(err)
			}
			return
		case interface{ MessageLoopExit() error }:
			if err := recoverHandlerCall(handler.MessageLoopExit); err != nil {
				p.handleException(err)
			}
			return
		}
	}
	p.MessageLoopExit()
}

func (p *MessagePump) callResetObject() {
	if hook := p.getHooks().ResetObject; hook != nil {
		hook(p)
		return
	}
	if value, ok := p.ownerHook("ResetReactive"); ok {
		if handler, ok := value.(interface{ ResetReactive() }); ok {
			handler.ResetReactive()
		}
	}
}

func (p *MessagePump) callClearWatchers() {
	if hook := p.getHooks().ClearWatchers; hook != nil {
		hook(p)
		return
	}
	if value, ok := p.ownerHook("ClearWatchers"); ok {
		if handler, ok := value.(interface{ ClearWatchers() }); ok {
			handler.ClearWatchers()
		}
	}
}

// HandleException records an exception. Apps normally override HandleException
// (or implement AppHost) to display errors.
func (p *MessagePump) HandleException(err error) {
	if err == nil {
		return
	}
	p.mu.Lock()
	p.errors = append(p.errors, err)
	p.mu.Unlock()
}

func (p *MessagePump) handleException(err error) {
	if err == nil {
		return
	}
	p.mu.Lock()
	p.errors = append(p.errors, err)
	p.mu.Unlock()
	if value, ok := p.ownerHook("HandleException"); ok {
		if handler, ok := value.(interface{ HandleException(error) }); ok {
			if callErr := recoverHandlerCall(func() error {
				handler.HandleException(err)
				return nil
			}); callErr == nil {
				return
			}
		}
	}
	if app := p.App(); app != nil {
		app.HandleException(err)
		return
	}
	if hook := p.getHooks().HandleException; hook != nil {
		hook(err)
		return
	}
}

// StartMessages starts the message processing goroutine. It returns false if
// the app is not running (in which case the pump is marked closing/closed).
func (p *MessagePump) StartMessages() bool {
	p.ensureInit()
	if app := p.App(); app != nil && !app.IsRunning() {
		p.SetClosing(true)
		p.SetClosed(true)
		return false
	}
	p.mu.Lock()
	if p.taskCh != nil {
		p.mu.Unlock()
		return true
	}
	if p.closing || p.closed {
		p.mu.Unlock()
		return false
	}
	done := make(chan struct{})
	p.taskCh = done
	p.mu.Unlock()
	go func() {
		err := p.ProcessMessages()
		p.mu.Lock()
		p.taskErr = err
		if p.taskCh == done {
			close(done)
			p.taskCh = nil
		}
		p.mu.Unlock()
		if err != nil {
			p.handleException(err)
		}
	}()
	return true
}

// Start is an alias for StartMessages.
func (p *MessagePump) Start() bool { return p.StartMessages() }

// IsStarted reports whether the message pump task has been started (the
// message loop goroutine is scheduled or running). It is used as a startup
// barrier by App.runStartupSequence.
func (p *MessagePump) IsStarted() bool {
	if p == nil {
		return false
	}
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.taskCh != nil
}

// ProcessMessages runs the message loop in the current goroutine. The loop
// exits when the pump is closed. Python's MessagePump._process_messages.
func (p *MessagePump) ProcessMessages() (err error) {
	p.ensureInit()
	p.setLoopGoroutine(currentGoroutineID())
	popActive := pushActiveMessagePump(p)
	defer popActive()
	p.SetRunning(true)
	defer p.setLoopGoroutine(0)
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
		}
		p.SetRunning(false)
	}()

	if !p.callPreProcess() {
		p.SetRunning(false)
		return nil
	}
	defer func() {
		p.SetRunning(false)
		p.stopAllTimers()
		p.callClearWatchers()
		p.callMessageLoopExit()
	}()
	return p.processMessagesLoop()
}

func (p *MessagePump) processMessagesLoop() error {
	p.setLoopGoroutine(currentGoroutineID())
	runtime.Gosched()
	for !p.IsClosed() {
		message, err := p.getMessage()
		if err != nil {
			if isMessagePumpClosedError(err) {
				break
			}
			return err
		}

		// Combine any pending messages that may supersede this one.
		for !p.IsClosed() && !p.IsClosing() {
			pending, peekErr := p.peekMessage()
			if peekErr != nil {
				if isMessagePumpClosedError(peekErr) {
					break
				}
				return peekErr
			}
			if pending == nil || !message.CanReplace(pending) {
				break
			}
			next, getErr := p.getMessage()
			if getErr != nil {
				if isMessagePumpClosedError(getErr) {
					break
				}
				return getErr
			}
			message = next
		}

		dispatchErr := p.DispatchMessage(message)
		if dispatchErr != nil {
			p.setMounted()
			p.handleException(dispatchErr)
		}

		// finally block
		p.MessageSignal().Publish(message)

		currentTime := messageNow()
		p.mu.Lock()
		maxIdle := p.maxIdle
		lastIdle := p.lastIdle
		p.mu.Unlock()
		// A message peeked into pendingMessage has left the queue but is
		// still queued work, so treat it as non-empty. This matches the
		// intent of Python's `_message_queue.empty()` check (Python's
		// after-refresh callbacks are flushed by the Screen refresh cycle,
		// not by the pump, so the distinction does not arise there).
		queueEmpty := p.queue.empty() && !p.pendingSet
		maxIdleExceeded := maxIdle != nil && currentTime-lastIdle > *maxIdle
		if queueEmpty || maxIdleExceeded {
			p.mu.Lock()
			p.lastIdle = currentTime
			p.mu.Unlock()
			if !p.IsClosed() {
				p.dispatchIdle(NewIdle())
			}
			p.flushNextCallbacks()
			p.flushAfterRefresh()
		}

		if dispatchErr != nil {
			break
		}
	}
	return nil //nolint:nilerr // dispatch errors are reported to handleException and the loop continues like Python
}

// CloseMessages closes the message queue and optionally waits for the queue to
// finish processing. Python's MessagePump._close_messages.
func (p *MessagePump) CloseMessages(wait bool) {
	p.ensureInit()
	p.mu.Lock()
	if p.closed || p.closing {
		p.mu.Unlock()
		return
	}
	p.closing = true
	timers := make([]*Timer, 0, len(p.timers))
	for timer := range p.timers {
		timers = append(timers, timer)
	}
	p.timers = make(map[*Timer]struct{})
	taskCh := p.taskCh
	p.mu.Unlock()

	for _, timer := range timers {
		if timer != nil {
			timer.Stop()
		}
	}
	p.callResetObject()
	p.queue.putSentinel()

	if wait && taskCh != nil {
		loopID := p.loopGoroutine.Load()
		if loopID == 0 || currentGoroutineID() != loopID {
			<-taskCh
		}
	}
}

// CloseMessagesNoWait requests the message queue to immediately exit
// (Python's _close_messages_no_wait).
func (p *MessagePump) CloseMessagesNoWait() {
	p.ensureInit()
	p.queue.put(newCloseMessagesMessage())
}

// Stop is a convenience wrapper which closes messages without waiting.
func (p *MessagePump) Stop() {
	p.CloseMessages(false)
}

func (p *MessagePump) setLoopGoroutine(id uint64) {
	p.loopGoroutine.Store(id)
}

// ---------------------------------------------------------------------------
// Timers (textual.message_pump.MessagePump.set_timer / set_interval)
// ---------------------------------------------------------------------------

// SetTimer calls a callback after a delay. The timer is started immediately
// and the resulting Timer is returned. When callback is nil the timer posts a
// TimerEvent to this pump (mirroring Python's set_timer). The callback is
// scheduled with CallNext when the timer expires.
func (p *MessagePump) SetTimer(delay float64, callback func(), options ...TimerOption) *Timer {
	return p.setTimerTyped(delay, voidCallback(callback), options...)
}

// SetTimerErr is like SetTimer for callbacks that return an error.
func (p *MessagePump) SetTimerErr(delay float64, callback func() error, options ...TimerOption) *Timer {
	return p.setTimerTyped(delay, callback, options...)
}

func (p *MessagePump) setTimerTyped(delay float64, callback func() error, options ...TimerOption) *Timer {
	p.ensureInit()
	config := timerConfig{skip: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	name := fmt.Sprintf("set_timer#%d", timerClassCount)
	if config.name != nil {
		name = *config.name
	}
	timerOptions := []TimerOption{
		WithTimerName(name),
		WithTimerPause(config.pause),
		WithTimerSkip(config.skip),
		// Python's set_timer passes repeat=0 (a single tick).
		WithTimerRepeat(0),
	}
	if config.errorHandler != nil {
		timerOptions = append(timerOptions, WithTimerErrorHandler(config.errorHandler))
	}
	if callback != nil {
		cb := callback
		timerOptions = append(timerOptions, WithTimerCallback(func() {
			p.CallNextErr(cb)
		}))
	} else if config.callback != nil {
		timerOptions = append(timerOptions, WithTimerCallback(config.callback))
	}
	timer := NewTimer(p, delay, timerOptions...)
	timer.Start()
	p.addTimer(timer)
	return timer
}

// SetInterval calls a callback at periodic intervals. A repeat of 0 (the
// default) repeats forever. The timer is started immediately and the
// resulting Timer is returned.
func (p *MessagePump) SetInterval(interval float64, callback func(), options ...TimerOption) *Timer {
	return p.setIntervalTyped(interval, voidCallback(callback), options...)
}

// SetIntervalErr is like SetInterval for callbacks that return an error.
func (p *MessagePump) SetIntervalErr(interval float64, callback func() error, options ...TimerOption) *Timer {
	return p.setIntervalTyped(interval, callback, options...)
}

func (p *MessagePump) setIntervalTyped(interval float64, callback func() error, options ...TimerOption) *Timer {
	p.ensureInit()
	config := timerConfig{skip: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	name := fmt.Sprintf("set_interval#%d", timerClassCount)
	if config.name != nil {
		name = *config.name
	}
	timerOptions := []TimerOption{
		WithTimerName(name),
		WithTimerPause(config.pause),
		WithTimerSkip(config.skip),
	}
	// Python passes `repeat=repeat or None`: 0 means repeat forever.
	if config.repeat != nil && *config.repeat != 0 {
		timerOptions = append(timerOptions, WithTimerRepeat(*config.repeat))
	}
	if config.errorHandler != nil {
		timerOptions = append(timerOptions, WithTimerErrorHandler(config.errorHandler))
	}
	if callback != nil {
		cb := callback
		timerOptions = append(timerOptions, WithTimerCallback(func() {
			p.runIntervalCallback(cb)
		}))
	} else if config.callback != nil {
		cb := config.callback
		timerOptions = append(timerOptions, WithTimerCallback(func() { p.runIntervalCallback(voidCallback(cb)) }))
	}
	timer := NewTimer(p, interval, timerOptions...)
	timer.Start()
	p.addTimer(timer)
	return timer
}

// runIntervalCallback runs a SetInterval callback.
//
// Python timers fire on the same event loop as the message pumps, so their
// callbacks can never run concurrently with message handling. Go timers tick
// on their own goroutine, so when this pump is running the callback is
// scheduled with CallNext to serialize it with the pump's message loop.
// When the pump has not been started the callback runs inline (mirroring the
// behaviour of timers owned by standalone pumps and test doubles).
func (p *MessagePump) runIntervalCallback(callback func() error) {
	if p == nil || callback == nil {
		return
	}
	if p.IsStarted() {
		p.CallNextErr(callback)
		return
	}
	popActive := pushActiveMessagePump(p)
	defer popActive()
	if err := runTypedCallback(callback); err != nil {
		p.handleException(err)
	}
}

func (p *MessagePump) addTimer(timer *Timer) {
	p.mu.Lock()
	p.timers[timer] = struct{}{}
	p.mu.Unlock()
}

func (p *MessagePump) stopAllTimers() {
	p.mu.Lock()
	timers := make([]*Timer, 0, len(p.timers))
	for timer := range p.timers {
		timers = append(timers, timer)
	}
	p.timers = make(map[*Timer]struct{})
	p.mu.Unlock()
	for _, timer := range timers {
		if timer != nil {
			timer.Stop()
		}
	}
}

// Timers returns the active timers.
func (p *MessagePump) Timers() []*Timer {
	p.ensureInit()
	p.mu.Lock()
	defer p.mu.Unlock()
	timers := make([]*Timer, 0, len(p.timers))
	for timer := range p.timers {
		timers = append(timers, timer)
	}
	return timers
}

// ---------------------------------------------------------------------------
// Internal messages (textual/messages.py) used by the pump
// ---------------------------------------------------------------------------

// closeMessagesMessage mirrors textual.messages.CloseMessages.
type closeMessagesMessage struct {
	Message
}

func newCloseMessagesMessage() *closeMessagesMessage {
	message := &closeMessagesMessage{}
	registerInternalMessageMeta(message, MessageMeta{Bubble: true, Verbose: true, HandlerName: "on_close_messages"})
	InitMessage(message)
	return message
}

// invokeLaterMessage mirrors textual.messages.InvokeLater.
type invokeLaterMessage struct {
	Message
	Callback func() error
}

func newInvokeLaterMessage(callback func() error) *invokeLaterMessage {
	message := &invokeLaterMessage{Callback: callback}
	registerInternalMessageMeta(message, MessageMeta{Bubble: false, Verbose: true, HandlerName: "on_invoke_later"})
	InitMessage(message)
	return message
}

// promptMessage mirrors textual.messages.Prompt.
type promptMessage struct {
	Message
}

func newPromptMessage() *promptMessage {
	message := &promptMessage{}
	registerInternalMessageMeta(message, MessageMeta{Bubble: true, NoDispatch: true, HandlerName: "on_prompt"})
	InitMessage(message)
	return message
}

func (p *promptMessage) CanReplace(other MessageItem) bool {
	if other == nil {
		return false
	}
	_, ok := other.(*promptMessage)
	return ok
}

func registerInternalMessageMeta(message MessageItem, meta MessageMeta) {
	messageType := MessageTypeOf(message)
	if messageType == nil {
		return
	}
	messageMetaMu.Lock()
	messageMetaTable[messageTypeKey(messageType)] = meta
	messageMetaMu.Unlock()
}

// ---------------------------------------------------------------------------
// Reflection helpers
// ---------------------------------------------------------------------------

type typeNode struct {
	typ reflect.Type
	val reflect.Value
}

var (
	messagePumpValueType = reflect.TypeFor[MessagePump]()
	messagePumpPtrType   = reflect.TypeFor[*MessagePump]()
)

func isMessagePumpType(messageType reflect.Type) bool {
	if messageType == nil {
		return false
	}
	return messageType == messagePumpValueType || messageType == messagePumpPtrType
}

// buildTypeChain walks the embedding hierarchy of owner in pre-order
// (most-derived type first), approximating Python's MRO for single inheritance.
func buildTypeChain(owner any) []typeNode {
	if owner == nil {
		return nil
	}
	rv := reflect.ValueOf(owner)
	if !rv.IsValid() {
		return nil
	}
	if rv.Kind() != reflect.Pointer && rv.Kind() != reflect.Interface {
		addressable := reflect.New(rv.Type())
		addressable.Elem().Set(rv)
		rv = addressable
	}
	seen := make(map[reflect.Type]bool)
	var nodes []typeNode
	var walk func(value reflect.Value)
	walk = func(value reflect.Value) {
		if !value.IsValid() {
			return
		}
		for value.Kind() == reflect.Interface {
			if value.IsNil() {
				return
			}
			value = value.Elem()
		}
		if seen[value.Type()] {
			return
		}
		seen[value.Type()] = true
		nodes = append(nodes, typeNode{typ: value.Type(), val: value})

		elem, ok := embeddedStructValue(value)
		if !ok {
			return
		}
		for index := 0; index < elem.NumField(); index++ {
			fieldInfo := elem.Type().Field(index)
			if !fieldInfo.Anonymous {
				continue
			}
			walkEmbeddedField(elem.Field(index), fieldInfo.Type, walk)
		}
	}
	walk(rv)
	return nodes
}

// embeddedStructValue returns the struct value reached by dereferencing value
// if it is a non-nil pointer, reporting false when there are no embedded
// fields to walk.
func embeddedStructValue(value reflect.Value) (reflect.Value, bool) {
	elem := value
	if elem.Kind() == reflect.Pointer {
		if elem.IsNil() {
			return reflect.Value{}, false
		}
		elem = elem.Elem()
	}
	if elem.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	return elem, true
}

// walkEmbeddedField visits an anonymous struct field through the embedding
// hierarchy. Methods obtained through an unexported embedded field carry a
// read-only flag that makes reflect.Value.Call panic. Re-derive the field
// value via NewAt to clear the flag; the field is addressable because elem is
// addressable (buildTypeChain always works on a pointer).
func walkEmbeddedField(fieldValue reflect.Value, fieldType reflect.Type, walk func(reflect.Value)) {
	if fieldValue.CanAddr() && !fieldValue.CanInterface() {
		fieldValue = reflect.NewAt(fieldValue.Type(), unsafe.Pointer(fieldValue.UnsafeAddr())).Elem()
	}
	switch fieldType.Kind() {
	case reflect.Interface:
		if !fieldValue.IsNil() {
			walk(fieldValue.Elem())
		}
	case reflect.Pointer:
		if !fieldValue.IsNil() {
			walk(fieldValue)
		}
	default:
		if fieldValue.CanAddr() {
			walk(fieldValue.Addr())
		} else if fieldValue.CanInterface() {
			addressable := reflect.New(fieldValue.Type())
			addressable.Elem().Set(fieldValue)
			walk(addressable)
		}
	}
}

// declaredMethodCache caches, per type, the set of methods that type declares
// itself (as opposed to methods promoted from embedded fields).
var declaredMethodCache sync.Map // reflect.Type -> map[string]struct{}

// declaredMethodSet returns the methods declared on t, including methods with
// pointer receivers when t is a value type. Unlike reflect.Type.MethodByName
// this never invokes anything: it inspects the method set and filters out the
// compiler-generated promotion wrappers that Go marks as "<autogenerated>".
func declaredMethodSet(t reflect.Type) map[string]struct{} {
	if t == nil {
		return nil
	}
	if cached, ok := declaredMethodCache.Load(t); ok {
		if cachedSet, typeOK := cached.(map[string]struct{}); typeOK {
			return cachedSet
		}
	}
	set := make(map[string]struct{})
	for _, candidate := range methodReceiverTypes(t) {
		for index := 0; index < candidate.NumMethod(); index++ {
			method := candidate.Method(index)
			if !isDeclaredMethod(method) {
				continue
			}
			set[method.Name] = struct{}{}
		}
	}
	actual, _ := declaredMethodCache.LoadOrStore(t, set)
	if cachedSet, ok := actual.(map[string]struct{}); ok {
		return cachedSet
	}
	return set
}

// methodReceiverTypes returns the types whose method sets form t's method set:
// a pointer type also carries its value type's methods, and a value type also
// carries pointer-receiver methods.
func methodReceiverTypes(t reflect.Type) []reflect.Type {
	switch t.Kind() {
	case reflect.Pointer:
		if t.Elem().Kind() == reflect.Interface {
			return []reflect.Type{t}
		}
		return []reflect.Type{t, t.Elem()}
	case reflect.Interface:
		return []reflect.Type{t}
	default:
		return []reflect.Type{t, reflect.PointerTo(t)}
	}
}

// isDeclaredMethod reports whether method is declared rather than promoted
// from an embedded field. Go's compiler marks generated promotion wrappers
// with the "<autogenerated>" source file; interface methods have no Func and
// are always declared.
func isDeclaredMethod(method reflect.Method) bool {
	if !method.Func.IsValid() {
		return true
	}
	fn := runtime.FuncForPC(method.Func.Pointer())
	if fn == nil {
		return true
	}
	file, _ := fn.FileLine(method.Func.Pointer())
	return file != "<autogenerated>"
}

// methodIsDeclared reports whether type t declares the method name (rather
// than promoting it from an embedded field).
func methodIsDeclared(t reflect.Type, name string) bool {
	_, ok := declaredMethodSet(t)[name]
	return ok
}

// firstErrorResult returns the first non-nil error returned by a reflected
// call, if any.
func firstErrorResult(results []reflect.Value) error {
	errorType := reflect.TypeOf((*error)(nil)).Elem()
	for _, result := range results {
		if !result.IsValid() || !result.Type().Implements(errorType) {
			continue
		}
		switch result.Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
			if result.IsNil() {
				continue
			}
		}
		if err, ok := result.Interface().(error); ok && err != nil {
			return err
		}
	}
	return nil
}

func currentGoroutineID() uint64 {
	var buffer [64]byte
	n := runtime.Stack(buffer[:], false)
	fields := strings.Fields(string(buffer[:n]))
	if len(fields) >= 2 {
		if id, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
			return id
		}
	}
	return 0
}

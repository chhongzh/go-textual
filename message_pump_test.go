package textual

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

//nolint:unparam // timeout is part of the shared test helper; callers always use 2s
func waitFor(t *testing.T, timeout time.Duration, condition func() bool, description string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if condition() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(time.Millisecond)
	}
}

type logRecorder struct {
	mu      sync.Mutex
	entries []string
}

func (r *logRecorder) add(entry string) {
	r.mu.Lock()
	r.entries = append(r.entries, entry)
	r.mu.Unlock()
}

func (r *logRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.entries...)
}

func (r *logRecorder) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

func startPump(t *testing.T, pump *MessagePump) <-chan struct{} {
	t.Helper()
	if !pump.StartMessages() {
		t.Fatal("StartMessages returned false")
	}
	task := pump.Task()
	if task == nil {
		t.Fatal("Task() returned nil after StartMessages")
	}
	select {
	case <-pump.MountedEvent():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for mount")
	}
	return task
}

func stopPump(t *testing.T, pump *MessagePump) {
	t.Helper()
	pump.CloseMessages(true)
	waitFor(t, 2*time.Second, func() bool { return !pump.IsRunning() }, "pump to stop")
}

func drainPump(t *testing.T, pump *MessagePump) {
	t.Helper()
	for {
		message, err := pump.peekMessage()
		if err != nil {
			if isMessagePumpClosedError(err) {
				return
			}
			t.Fatalf("peekMessage: %v", err)
		}
		if message == nil {
			return
		}
		message, err = pump.getMessage()
		if err != nil {
			if isMessagePumpClosedError(err) {
				return
			}
			t.Fatalf("getMessage: %v", err)
		}
		if err := pump.DispatchMessage(message); err != nil {
			t.Fatalf("DispatchMessage: %v", err)
		}
	}
}

// ---------------------------------------------------------------------------
// Simple hosts used across tests
// ---------------------------------------------------------------------------

type keyRecorderHost struct {
	MessagePump
	rec    *logRecorder
	mu     sync.Mutex
	sender *MessagePump
}

func newKeyRecorderHost() *keyRecorderHost {
	h := &keyRecorderHost{rec: &logRecorder{}}
	h.Init(h, nil)
	return h
}

func (h *keyRecorderHost) OnKey(event *Key) {
	h.rec.add("key:" + event.Key)
	h.mu.Lock()
	h.sender = event.Sender()
	h.mu.Unlock()
}

func (h *keyRecorderHost) Pump() *MessagePump { return &h.MessagePump }

type noArgHost struct {
	MessagePump
	calls int
}

func (h *noArgHost) OnKey() { h.calls++ }

type baseEventHost struct {
	MessagePump
	event *Event
}

func (h *baseEventHost) OnKey(event *Event) { h.event = event }

type valueEventHost struct {
	MessagePump
	event Event
	calls int
}

func (h *valueEventHost) OnKey(event Event) {
	h.event = event
	h.calls++
}

type itemHost struct {
	MessagePump
	item MessageItem
	any  any
}

func (h *itemHost) OnKey(event MessageItem) { h.item = event; h.any = event }

type anyHost struct {
	MessagePump
	value any
}

func (h *anyHost) OnKey(event any) { h.value = event }

type messagePtrHost struct {
	MessagePump
	message *Message
}

func (h *messagePtrHost) OnKey(event *Message) { h.message = event }

type wrongParamHost struct {
	MessagePump
	calls int
}

func (h *wrongParamHost) OnKey(event *MouseEvent) { h.calls++ }

type twoParamHost struct {
	MessagePump
	calls int
}

func (h *twoParamHost) OnKey(event *Key, extra int) { h.calls++ }

type lowerCaseHost struct {
	MessagePump
	calls int
}

// onKey is unexported and therefore not discoverable via reflection.
//
//nolint:unused // present to verify reflection ignores unexported handlers
func (h *lowerCaseHost) onKey(_ *Key) { h.calls++ }

type panicHost struct {
	MessagePump
}

func (h *panicHost) OnKey(event *Key) { panic("boom") }

type errorHost struct {
	MessagePump
	err   error
	calls int
}

func (h *errorHost) OnKey(event *Key) error {
	h.calls++
	return h.err
}

type returningHost struct {
	MessagePump
	calls int
}

func (h *returningHost) OnKey(event *Key) bool {
	h.calls++
	return false
}

// ---------------------------------------------------------------------------
// Handler naming, reflection and precedence
// ---------------------------------------------------------------------------

func TestDispatchBasicReflection(t *testing.T) {
	host := newKeyRecorderHost()
	key := NewKey("a", nil)
	if key.Sender() != nil {
		t.Error("message created outside active pump should have nil sender")
	}
	if err := host.Pump().DispatchMessage(key); err != nil {
		t.Fatalf("DispatchMessage: %v", err)
	}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, []string{"key:a"}) {
		t.Errorf("calls = %v", got)
	}
	if host.sender != host.Pump() {
		t.Errorf("sender = %p, want pump %p", host.sender, host.Pump())
	}
	if key.MessageBase().Time <= 0 {
		t.Error("message time should be initialized on dispatch")
	}
}

func TestHandlerParameterVariants(t *testing.T) {
	t.Run("no arguments", func(t *testing.T) {
		host := &noArgHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
			t.Fatal(err)
		}
		if host.calls != 1 {
			t.Errorf("calls = %d", host.calls)
		}
	})
	t.Run("MessageItem interface", func(t *testing.T) {
		host := &itemHost{}
		host.Init(host, nil)
		key := NewKey("a", nil)
		if err := host.DispatchMessage(key); err != nil {
			t.Fatal(err)
		}
		if host.item != MessageItem(key) {
			t.Errorf("handler got %v, want original message", host.item)
		}
		if host.any != MessageItem(key) {
			t.Errorf("handler any = %v", host.any)
		}
	})
	t.Run("unsupported parameter shapes are ignored", func(t *testing.T) {
		// Typed dispatch only calls handlers whose parameter is the concrete
		// message pointer, MessageItem, or absent. Duck-typed parameter shapes
		// from the Python port (embedded *Event, Event value, any, *Message) are
		// not invoked.
		key := NewKey("a", nil)
		baseHost := &baseEventHost{}
		baseHost.Init(baseHost, nil)
		if err := baseHost.DispatchMessage(key); err != nil {
			t.Fatal(err)
		}
		if baseHost.event != nil {
			t.Errorf("OnKey(*Event) should not be invoked, got %v", baseHost.event)
		}
		valueHost := &valueEventHost{}
		valueHost.Init(valueHost, nil)
		if err := valueHost.DispatchMessage(key); err != nil {
			t.Fatal(err)
		}
		if valueHost.calls != 0 {
			t.Errorf("OnKey(Event) calls = %d, want 0", valueHost.calls)
		}
		anyHost := &anyHost{}
		anyHost.Init(anyHost, nil)
		if err := anyHost.DispatchMessage(key); err != nil {
			t.Fatal(err)
		}
		if anyHost.value != nil {
			t.Errorf("OnKey(any) should not be invoked, got %v", anyHost.value)
		}
		messageHost := &messagePtrHost{}
		messageHost.Init(messageHost, nil)
		if err := messageHost.DispatchMessage(key); err != nil {
			t.Fatal(err)
		}
		if messageHost.message != nil {
			t.Errorf("OnKey(*Message) should not be invoked, got %v", messageHost.message)
		}
	})
	t.Run("incompatible parameter ignored", func(t *testing.T) {
		host := &wrongParamHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if host.calls != 0 {
			t.Errorf("handler should not run; calls = %d", host.calls)
		}
	})
	t.Run("too many parameters ignored", func(t *testing.T) {
		host := &twoParamHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if host.calls != 0 {
			t.Errorf("calls = %d, want 0", host.calls)
		}
	})
	t.Run("unexported handler ignored", func(t *testing.T) {
		host := &lowerCaseHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
			t.Fatal(err)
		}
		if host.calls != 0 {
			t.Errorf("unexported onKey should not be invoked; calls=%d", host.calls)
		}
	})
	t.Run("panic recovered into error", func(t *testing.T) {
		host := &panicHost{}
		host.Init(host, nil)
		err := host.DispatchMessage(NewKey("a", nil))
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Errorf("err = %v, want panic error", err)
		}
	})
	t.Run("handler error returned", func(t *testing.T) {
		boom := errors.New("handler failed")
		host := &errorHost{err: boom}
		host.Init(host, nil)
		err := host.DispatchMessage(NewKey("a", nil))
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want %v", err, boom)
		}
		if host.calls != 1 {
			t.Errorf("calls = %d", host.calls)
		}
	})
	t.Run("non-error return ignored", func(t *testing.T) {
		host := &returningHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if host.calls != 0 {
			t.Errorf("non-void non-error handler should not be invoked; calls = %d", host.calls)
		}
	})
}

type Ping struct {
	Message
}

type StateChanged struct {
	Message
}

type LeftFired struct {
	Message
}

type registeredPumpMessage struct {
	Message
}

type aliasedMessage struct {
	Message
}

func (m *aliasedMessage) HandlerName() string { return "on_alias" }

type namingHost struct {
	MessagePump
	rec *logRecorder
}

func newNamingHost() *namingHost {
	h := &namingHost{rec: &logRecorder{}}
	h.Init(h, nil)
	return h
}

func (h *namingHost) OnPing(event *Ping) { h.rec.add("ping") }
func (h *namingHost) OnWorkerStateChanged(event *StateChanged) {
	h.rec.add("state:" + event.MessageBase().HandlerName())
}
func (h *namingHost) OnLeftFired(event *LeftFired) { h.rec.add("left") }
func (h *namingHost) OnRegisteredPumpMessage(event *registeredPumpMessage) {
	h.rec.add("registered")
}
func (h *namingHost) OnAlias(event *aliasedMessage) { h.rec.add("alias") }

func TestHandlerNamingForCustomMessages(t *testing.T) {
	host := newNamingHost()
	RegisterMessageMeta((*registeredPumpMessage)(nil), MessageMeta{})

	// Custom message types dispatch through typed registration (OnMessage);
	// metadata handler names are still computed for reporting and for
	// messages whose handler name matches a built-in handler.
	host.OnMessage(host.OnPing)
	host.OnMessage(host.OnWorkerStateChanged)
	host.OnMessage(host.OnLeftFired)
	host.OnMessage(host.OnRegisteredPumpMessage)
	host.OnMessage(host.OnAlias)

	ping := &Ping{}
	if err := host.DispatchMessage(ping); err != nil {
		t.Fatal(err)
	}

	state := &StateChanged{}
	InitMessage(state, MessageWithNamespace("worker"))
	if got := state.HandlerName(); got != "on_worker_state_changed" {
		t.Fatalf("StateChanged handler = %q", got)
	}
	if err := host.DispatchMessage(state); err != nil {
		t.Fatal(err)
	}

	left := &LeftFired{}
	EnsureMessageInitialized(left)
	if err := host.DispatchMessage(left); err != nil {
		t.Fatal(err)
	}

	registered := &registeredPumpMessage{}
	if err := host.DispatchMessage(registered); err != nil {
		t.Fatal(err)
	}

	aliased := &aliasedMessage{}
	if err := host.DispatchMessage(aliased); err != nil {
		t.Fatal(err)
	}

	want := []string{"ping", "state:on_worker_state_changed", "left", "registered", "alias"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestDerivedMessagesGetDistinctNamespaces(t *testing.T) {
	// Mirrors tests/test_message_handling.py::test_message_inheritance_namespace
	// using Go embedding.
	type baseFired struct {
		Message
	}
	type leftFired struct {
		baseFired
	}
	type rightFired struct {
		baseFired
	}
	type inheritanceHost struct {
		MessagePump
		rec *logRecorder
	}
	host := &inheritanceHost{rec: &logRecorder{}}
	host.Init(host, nil)
	left := &leftFired{}
	right := &rightFired{}
	EnsureMessageInitialized(left)
	EnsureMessageInitialized(right)

	if left.HandlerName() != "on_left_fired" || right.HandlerName() != "on_right_fired" {
		t.Fatalf("handler names = %q, %q", left.HandlerName(), right.HandlerName())
	}
}

// ---------------------------------------------------------------------------
// Handler inheritance chains and prevent_default
// ---------------------------------------------------------------------------

type chainBase struct {
	MessagePump
	rec *logRecorder
}

func (b *chainBase) OnKey(event *Key) { b.rec.add("base") }

type chainChild struct {
	chainBase
}

func newChainChild() *chainChild {
	child := &chainChild{chainBase: chainBase{rec: &logRecorder{}}}
	child.Init(child, nil)
	return child
}

func (c *chainChild) OnKey(event *Key) { c.rec.add("child") }

type chainPlain struct {
	chainBase
}

func TestHandlerChainCallsBaseAndChild(t *testing.T) {
	child := newChainChild()
	if err := child.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := child.rec.snapshot(); !reflect.DeepEqual(got, []string{"child", "base"}) {
		t.Errorf("calls = %v, want [child base]", got)
	}

	// Base-only child does not duplicate promoted methods.
	plain := &chainPlain{chainBase: chainBase{rec: &logRecorder{}}}
	plain.Init(plain, nil)
	if err := plain.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := plain.rec.snapshot(); !reflect.DeepEqual(got, []string{"base"}) {
		t.Errorf("plain calls = %v, want [base]", got)
	}

	// Pointer-embedded base.
	type ptrChild struct {
		*chainBase
	}
	ptrd := &ptrChild{chainBase: &chainBase{rec: &logRecorder{}}}
	ptrd.Init(ptrd, nil)
	if err := ptrd.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := ptrd.rec.snapshot(); !reflect.DeepEqual(got, []string{"base"}) {
		t.Errorf("pointer embedded calls = %v", got)
	}
}

type chainPreventChild struct {
	chainBase
}

func (c *chainPreventChild) OnKey(event *Key) {
	c.rec.add("child")
	event.PreventDefault()
}

type chainPreventFalseChild struct {
	chainBase
}

func (c *chainPreventFalseChild) OnKey(event *Key) {
	c.rec.add("child")
	event.PreventDefault(false)
}

type chainErrorChild struct {
	chainBase
	err error
}

func (c *chainErrorChild) OnKey(event *Key) error {
	c.rec.add("child")
	return c.err
}

type chainPanicChild struct {
	chainBase
}

func (c *chainPanicChild) OnKey(event *Key) {
	c.rec.add("child")
	panic("child panic")
}

func TestPreventDefaultStopsBaseHandlers(t *testing.T) {
	child := &chainPreventChild{chainBase: chainBase{rec: &logRecorder{}}}
	child.Init(child, nil)
	event := NewKey("a", nil)
	if err := child.DispatchMessage(event); err != nil {
		t.Fatal(err)
	}
	if got := child.rec.snapshot(); !reflect.DeepEqual(got, []string{"child"}) {
		t.Errorf("calls = %v, want [child]", got)
	}
	if !event.PreventedDefault() {
		t.Error("event should remain marked prevent_default")
	}

	falseChild := &chainPreventFalseChild{chainBase: chainBase{rec: &logRecorder{}}}
	falseChild.Init(falseChild, nil)
	if err := falseChild.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := falseChild.rec.snapshot(); !reflect.DeepEqual(got, []string{"child", "base"}) {
		t.Errorf("prevent_default(false) calls = %v, want [child base]", got)
	}
}

func TestHandlerErrorStopsChain(t *testing.T) {
	boom := errors.New("break")
	child := &chainErrorChild{chainBase: chainBase{rec: &logRecorder{}}, err: boom}
	child.Init(child, nil)
	err := child.DispatchMessage(NewKey("a", nil))
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
	if got := child.rec.snapshot(); !reflect.DeepEqual(got, []string{"child"}) {
		t.Errorf("calls = %v, want [child] (base skipped)", got)
	}

	panicChild := &chainPanicChild{chainBase: chainBase{rec: &logRecorder{}}}
	panicChild.Init(panicChild, nil)
	err = panicChild.DispatchMessage(NewKey("a", nil))
	if err == nil || !strings.Contains(err.Error(), "child panic") {
		t.Errorf("panic err = %v", err)
	}
	if got := panicChild.rec.snapshot(); !reflect.DeepEqual(got, []string{"child"}) {
		t.Errorf("panic calls = %v, want [child]", got)
	}
}

// ---------------------------------------------------------------------------
// Event hook (on_event)
// ---------------------------------------------------------------------------

type eventHookHost struct {
	MessagePump
	rec      *logRecorder
	callBase bool
}

func newEventHookHost(callBase bool) *eventHookHost {
	h := &eventHookHost{rec: &logRecorder{}, callBase: callBase}
	h.Init(h, nil)
	h.OnMessage(h.OnPing)
	return h
}

func (h *eventHookHost) OnEvent(event MessageItem) error {
	h.rec.add("hook")
	if h.callBase {
		return h.MessagePump.OnEvent(event)
	}
	return nil
}

func (h *eventHookHost) OnKey(event *Key)   { h.rec.add("key") }
func (h *eventHookHost) OnPing(event *Ping) { h.rec.add("ping") }

type typedEventHookHost struct {
	MessagePump
	got *Event
}

func (h *typedEventHookHost) OnEvent(event *Event) error {
	h.got = event
	return h.MessagePump.OnEvent(event)
}

func (h *typedEventHookHost) OnKey(event *Key) {}

func TestEventHookOverride(t *testing.T) {
	host := newEventHookHost(true)
	if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, []string{"hook", "key"}) {
		t.Errorf("calls = %v, want [hook key]", got)
	}

	swallow := newEventHookHost(false)
	if err := swallow.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := swallow.rec.snapshot(); !reflect.DeepEqual(got, []string{"hook"}) {
		t.Errorf("swallow calls = %v, want [hook]", got)
	}

	// Non-event messages do not go through on_event.
	if err := host.DispatchMessage(&Ping{}); err != nil {
		t.Fatal(err)
	}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, []string{"hook", "key", "ping"}) {
		t.Errorf("after message calls = %v", got)
	}

	// A typed OnEvent override receives the embedded *Event.
	typed := &typedEventHookHost{}
	typed.Init(typed, nil)
	key := NewKey("a", nil)
	if err := typed.DispatchMessage(key); err != nil {
		t.Fatal(err)
	}
	if typed.got != &key.Event {
		t.Errorf("typed hook got %p, want %p", typed.got, &key.Event)
	}
}

// ---------------------------------------------------------------------------
// Bubbling
// ---------------------------------------------------------------------------

type Trigger struct {
	Message
}

type Quiet struct {
	Message
}

type treeNode struct {
	MessagePump
	name      string
	rec       *logRecorder
	onKey     func(*Key)
	onTrigger func()
}

func newTreeNode(name string, parent *MessagePump, rec *logRecorder) *treeNode {
	node := &treeNode{name: name, rec: rec}
	node.Init(node, parent)
	node.OnMessage(func(event *Trigger) { node.OnTrigger(event) })
	node.OnMessage(func(event *Quiet) { node.OnQuiet(event) })
	return node
}

func (n *treeNode) Pump() *MessagePump { return &n.MessagePump }

func (n *treeNode) OnKey(event *Key) {
	n.rec.add(n.name + ":key:" + event.Key)
	if n.onKey != nil {
		n.onKey(event)
	}
}

func (n *treeNode) OnTrigger(event *Trigger) {
	n.rec.add(n.name + ":trigger")
	if n.onTrigger != nil {
		n.onTrigger()
	}
}

func (n *treeNode) OnMouseCapture(event *MouseCapture) {
	n.rec.add(n.name + ":capture")
}

func (n *treeNode) OnQuiet(event *Quiet) {
	n.rec.add(n.name + ":quiet")
}

func newTree(rec *logRecorder, domRoot bool) (middle, leaf *treeNode) {
	root := newTreeNode("root", nil, rec)
	root.Pump().SetDOMRoot(domRoot)
	middle = newTreeNode("middle", root.Pump(), rec)
	leaf = newTreeNode("leaf", middle.Pump(), rec)
	return
}

func TestBubblingToAncestors(t *testing.T) {
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	leaf.Pump().DispatchMessage(NewKey("a", nil))
	drainPump(t, middle.Pump())
	drainPump(t, middle.Parent()) // root
	want := []string{"leaf:key:a", "middle:key:a", "root:key:a"}
	if got := rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("bubbling order = %v, want %v", got, want)
	}
}

func TestBubblingStop(t *testing.T) {
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	leaf.onKey = func(event *Key) { event.Stop() }
	leaf.Pump().DispatchMessage(NewKey("a", nil))
	if middle.Pump().MessageQueueSize() != 0 {
		t.Error("stopped message should not be queued on parent")
	}
	if got := rec.snapshot(); !reflect.DeepEqual(got, []string{"leaf:key:a"}) {
		t.Errorf("calls = %v", got)
	}
}

func TestBubblingPreventDefaultIsResetForParent(t *testing.T) {
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	leaf.onKey = func(event *Key) { event.PreventDefault() }
	leaf.Pump().DispatchMessage(NewKey("a", nil))
	drainPump(t, middle.Pump())
	drainPump(t, middle.Parent())
	want := []string{"leaf:key:a", "middle:key:a", "root:key:a"}
	if got := rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v (prevent_default must not apply when bubbled)", got, want)
	}
}

func TestBubblingSenderIsParentStopsAfterParent(t *testing.T) {
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	middle.onTrigger = func() {
		key := NewKey("from-trigger", nil)
		if key.Sender() != middle.Pump() {
			rec.add("wrong-sender")
		}
		if !leaf.Pump().PostMessage(key) {
			rec.add("post-failed")
		}
	}
	trigger := &Trigger{}
	InitMessage(trigger, MessageWithBubble(false))
	middle.Pump().DispatchMessage(trigger)
	drainPump(t, leaf.Pump())
	drainPump(t, middle.Pump())
	if middle.Parent().MessageQueueSize() != 0 {
		t.Error("message should stop bubbling after the sender parent")
	}
	want := []string{"middle:trigger", "leaf:key:from-trigger", "middle:key:from-trigger"}
	if got := rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestBubblingRespectsBubbleFlagAndAttachment(t *testing.T) {
	// bubble=false events do not bubble.
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	leaf.Pump().DispatchMessage(NewMouseCapture(txgeom.Offset{}))
	if middle.Pump().MessageQueueSize() != 0 {
		t.Error("MouseCapture should not bubble")
	}
	quiet := &Quiet{}
	InitMessage(quiet, MessageWithBubble(false))
	leaf.Pump().DispatchMessage(quiet)
	if middle.Pump().MessageQueueSize() != 0 {
		t.Error("Quiet should not bubble")
	}
	if got := rec.snapshot(); !reflect.DeepEqual(got, []string{"leaf:capture", "leaf:quiet"}) {
		t.Errorf("calls = %v", got)
	}

	// A bubble=true message on an un-attached tree does not bubble.
	rec2 := &logRecorder{}
	middle2, leaf2 := newTree(rec2, false)
	leaf2.Pump().DispatchMessage(NewKey("a", nil))
	if middle2.Pump().MessageQueueSize() != 0 {
		t.Error("detached tree should not bubble")
	}
	if got := rec2.snapshot(); !reflect.DeepEqual(got, []string{"leaf:key:a"}) {
		t.Errorf("detached calls = %v", got)
	}

	// Closed parent is not active.
	rec3 := &logRecorder{}
	middle3, leaf3 := newTree(rec3, true)
	middle3.Pump().SetClosed(true)
	leaf3.Pump().DispatchMessage(NewKey("a", nil))
	if middle3.Pump().MessageQueueSize() != 0 {
		t.Error("closed parent should not receive bubbled message")
	}
}

func TestBubblingRespectsDisabledParentMessages(t *testing.T) {
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	middle.Pump().DisableMessages((*Key)(nil))
	leaf.Pump().DispatchMessage(NewKey("a", nil))
	if middle.Pump().MessageQueueSize() != 0 {
		t.Error("disabled message should not be queued on parent")
	}
	if got := rec.snapshot(); !reflect.DeepEqual(got, []string{"leaf:key:a"}) {
		t.Errorf("calls = %v", got)
	}
}

func TestBubblingCarriesParentPreventedTypes(t *testing.T) {
	rec := &logRecorder{}
	middle, leaf := newTree(rec, true)
	restore := middle.Pump().Prevent((*Key)(nil))
	key := NewKey("a", nil)
	leaf.Pump().DispatchMessage(key)
	restore()
	if middle.Pump().MessageQueueSize() != 1 {
		t.Fatalf("parent queue size = %d, want 1", middle.Pump().MessageQueueSize())
	}
	found := false
	for _, messageType := range key.PreventedTypes() {
		if messageType == MessageTypeOf((*Key)(nil)) {
			found = true
		}
	}
	if !found {
		t.Errorf("prevented types = %v, want Key", key.PreventedTypes())
	}
	drainPump(t, middle.Pump())
	if got := rec.snapshot(); !reflect.DeepEqual(got, []string{"leaf:key:a", "middle:key:a"}) {
		t.Errorf("calls = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Message delivery basics: disabled messages, queue ordering, sender
// ---------------------------------------------------------------------------

func TestDisableEnableMessages(t *testing.T) {
	host := newKeyRecorderHost()
	pump := host.Pump()
	pump.DisableMessages((*Key)(nil))
	if pump.CheckMessageEnabled(NewKey("a", nil)) {
		t.Error("Key should be disabled")
	}
	if pump.PostMessage(NewKey("a", nil)) {
		t.Error("disabled message should not be posted")
	}
	if pump.MessageQueueSize() != 0 {
		t.Error("queue should be empty")
	}
	disabled := pump.DisabledMessages()
	if len(disabled) != 1 || disabled[0] != MessageTypeOf((*Key)(nil)) {
		t.Errorf("DisabledMessages = %v", disabled)
	}
	// Exact type check: a derived message type is not disabled.
	type derivedKey struct {
		Key
	}
	derived := &derivedKey{}
	EnsureMessageInitialized(derived)
	if !pump.CheckMessageEnabled(derived) {
		t.Error("derived type should not be disabled by exact-type match")
	}
	pump.EnableMessages(reflect.TypeOf((*Key)(nil)))
	if !pump.CheckMessageEnabled(NewKey("a", nil)) {
		t.Error("Key should be enabled again")
	}
	if !pump.PostMessage(NewKey("a", nil)) {
		t.Error("Key should post after enabling")
	}
}

func TestQueueOrderAndSizes(t *testing.T) {
	host := newKeyRecorderHost()
	startPump(t, host.Pump())
	defer stopPump(t, host.Pump())

	host.Pump().PostMessage(NewKey("a", nil))
	host.Pump().PostMessage(NewKey("b", nil))
	host.Pump().PostMessage(NewKey("c", nil))
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 3 }, "three keys")
	want := []string{"key:a", "key:b", "key:c"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestQueuePeekGetAndCloseSentinel(t *testing.T) {
	pump := NewMessagePump(nil)
	key1 := NewKey("a", nil)
	key2 := NewKey("b", nil)
	if !pump.PostMessage(key1) || !pump.PostMessage(key2) {
		t.Fatal("PostMessage failed")
	}
	if got := pump.MessageQueueSize(); got != 2 {
		t.Errorf("size = %d, want 2", got)
	}
	first, err := pump.peekMessage()
	if err != nil || first != MessageItem(key1) {
		t.Fatalf("peek = %v, %v", first, err)
	}
	if got := pump.MessageQueueSize(); got != 1 {
		t.Errorf("size after peek = %d, want 1", got)
	}
	again, err := pump.peekMessage()
	if err != nil || again != MessageItem(key1) {
		t.Fatalf("second peek = %v, %v", again, err)
	}
	got, err := pump.getMessage()
	if err != nil || got != MessageItem(key1) {
		t.Fatalf("getMessage = %v, %v", got, err)
	}
	second, err := pump.peekMessage()
	if err != nil || second != MessageItem(key2) {
		t.Fatalf("peek second = %v, %v", second, err)
	}
	got, err = pump.getMessage()
	if err != nil || got != MessageItem(key2) {
		t.Fatalf("get second = %v, %v", got, err)
	}
	empty, err := pump.peekMessage()
	if err != nil || empty != nil {
		t.Fatalf("empty peek = %v, %v", empty, err)
	}

	// Close sentinel sets closed and raises MessagePumpClosed.
	pump.queue.putSentinel()
	_, err = pump.getMessage()
	var closed *MessagePumpClosed
	if !errors.As(err, &closed) {
		t.Fatalf("err = %v, want MessagePumpClosed", err)
	}
	if closed.Error() != "The message pump is now closed" {
		t.Errorf("closed error = %q", closed.Error())
	}
	if !pump.IsClosed() {
		t.Error("pump should be marked closed")
	}
	_, err = pump.getMessage()
	closed = nil
	if !errors.As(err, &closed) || closed.Error() != "The message pump is closed" {
		t.Errorf("second get err = %v", err)
	}
}

func TestPostWhileClosingOrClosed(t *testing.T) {
	// closing (sentinel queued but not consumed)
	pump := NewMessagePump(nil)
	pump.CloseMessages(false)
	if !pump.IsClosing() {
		t.Error("pump should be closing")
	}
	if pump.IsClosed() {
		t.Error("pump should not yet be closed before sentinel consumed")
	}
	if pump.PostMessage(NewKey("a", nil)) {
		t.Error("PostMessage while closing should return false")
	}
	// closed
	pump2 := NewMessagePump(nil)
	pump2.SetClosed(true)
	if pump2.PostMessage(NewKey("a", nil)) {
		t.Error("PostMessage while closed should return false")
	}
	// nil message
	if pump3 := NewMessagePump(nil); pump3.PostMessage(nil) {
		t.Error("PostMessage(nil) should return false")
	}
	// invalid message type panics like Python's RuntimeError
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Error("PostMessage of invalid type should panic")
		}
	}()
	NewMessagePump(nil).PostMessage("not a message")
}

func TestPostMessageInvalidDoesNotPanicForTypedNil(t *testing.T) {
	pump := NewMessagePump(nil)
	var key *Key
	if pump.PostMessage(key) {
		t.Error("typed nil pointer should not be posted")
	}
}

func TestDispatchMessageInvalidReturnsError(t *testing.T) {
	pump := NewMessagePump(nil)
	if err := pump.DispatchMessage("not a message"); err == nil {
		t.Error("expected error for invalid message")
	}
	if err := pump.DispatchMessage(nil); err != nil {
		t.Errorf("nil dispatch err = %v", err)
	}
	if err := pump.DispatchMessage((*Key)(nil)); err != nil {
		t.Errorf("typed nil dispatch err = %v", err)
	}
}

type createRequest struct {
	Message
	fn func()
}

type creatingHost struct {
	MessagePump
	createdSender *MessagePump
	created       *Key
}

func (h *creatingHost) OnCreateRequest(event *createRequest) {
	h.created = NewKey("nested", nil)
	h.createdSender = h.created.Sender()
	event.fn()
}

func TestMessageCreatedInHandlerInheritsSender(t *testing.T) {
	host := &creatingHost{}
	host.Init(host, nil)
	host.OnMessage(host.OnCreateRequest)
	request := &createRequest{}
	EnsureMessageInitialized(request)
	request.fn = func() {}
	if err := host.DispatchMessage(request); err != nil {
		t.Fatal(err)
	}
	if host.createdSender != &host.MessagePump {
		t.Errorf("created sender = %p, want %p", host.createdSender, &host.MessagePump)
	}
}

type barrierMessage struct {
	Message
}

type replacementHost struct {
	MessagePump
	rec      *logRecorder
	entered  chan struct{}
	release  chan struct{}
	resizeMu sync.Mutex
	resizes  []int
}

func (h *replacementHost) OnBarrierMessage(event *barrierMessage) {
	close(h.entered)
	<-h.release
}

func (h *replacementHost) OnResize(event *Resize) {
	h.resizeMu.Lock()
	h.resizes = append(h.resizes, event.Size.Width)
	h.resizeMu.Unlock()
}

func (h *replacementHost) resizesSnapshot() []int {
	h.resizeMu.Lock()
	defer h.resizeMu.Unlock()
	return append([]int(nil), h.resizes...)
}

func TestCanReplaceCombinesPendingMessages(t *testing.T) {
	host := &replacementHost{
		rec:     &logRecorder{},
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	host.Init(host, nil)
	host.OnMessage(host.OnBarrierMessage)
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	host.PostMessage(&barrierMessage{})
	select {
	case <-host.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("barrier handler not entered")
	}
	host.PostMessage(ResizeFromDimensions(txgeom.Size{Width: 10, Height: 10}, nil))
	host.PostMessage(ResizeFromDimensions(txgeom.Size{Width: 20, Height: 20}, nil))
	host.PostMessage(ResizeFromDimensions(txgeom.Size{Width: 30, Height: 30}, nil))
	close(host.release)
	waitFor(t, 2*time.Second, func() bool { return len(host.resizesSnapshot()) >= 1 }, "resize dispatch")
	// Give the loop a chance to (incorrectly) process old resizes.
	time.Sleep(20 * time.Millisecond)
	if got := host.resizesSnapshot(); !reflect.DeepEqual(got, []int{30}) {
		t.Errorf("resizes = %v, want [30] (only newest Resize)", got)
	}
}

func TestPostMessageFromOtherGoroutine(t *testing.T) {
	host := newKeyRecorderHost()
	startPump(t, host.Pump())
	defer stopPump(t, host.Pump())
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			host.Pump().PostMessage(NewKey(fmt.Sprintf("%d", i), nil))
		}()
	}
	wg.Wait()
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 20 }, "all goroutine messages")
	entries := host.rec.snapshot()
	seen := map[string]bool{}
	for _, entry := range entries {
		seen[entry] = true
	}
	if len(seen) != 20 {
		t.Errorf("unique entries = %d, want 20 (%v)", len(seen), entries)
	}
}

// ---------------------------------------------------------------------------
// Prevent stacks
// ---------------------------------------------------------------------------

func containsMessageType(types []reflect.Type, target reflect.Type) bool {
	for _, messageType := range types {
		if messageType == target {
			return true
		}
	}
	return false
}

func TestPreventStackSemantics(t *testing.T) {
	pump := NewMessagePump(nil)
	if pump.IsPrevented((*Key)(nil)) {
		t.Error("nothing should be prevented initially")
	}
	restore := pump.Prevent((*Key)(nil))
	if !pump.IsPrevented((*Key)(nil)) || !pump.IsPrevented(Key{}) || !pump.IsPrevented(reflect.TypeOf(Key{})) {
		t.Error("Key should be prevented")
	}
	inner := pump.Prevent((*MouseDown)(nil))
	if !pump.IsPrevented((*Key)(nil)) || !pump.IsPrevented((*MouseDown)(nil)) {
		t.Error("nested prevent should union types")
	}
	key := NewKey("a", nil)
	// Base MessagePump.post_message does not reject prevented messages; it
	// snapshots the prevented types onto the message.
	if !pump.PostMessage(key) {
		t.Error("base PostMessage should still accept prevented messages")
	}
	prevented := key.PreventedTypes()
	if !containsMessageType(prevented, MessageTypeOf((*Key)(nil))) || !containsMessageType(prevented, MessageTypeOf((*MouseDown)(nil))) {
		t.Errorf("message prevented types = %v", prevented)
	}
	inner()
	if pump.IsPrevented((*MouseDown)(nil)) {
		t.Error("MouseDown should no longer be prevented")
	}
	if !pump.IsPrevented((*Key)(nil)) {
		t.Error("Key should still be prevented")
	}
	restore()
	if pump.IsPrevented((*Key)(nil)) {
		t.Error("Key should no longer be prevented")
	}
	if pump.IsPrevented(nil) {
		t.Error("nil type should never be prevented")
	}

	// prevent with no arguments is a no-op.
	noop := pump.Prevent()
	noop()
	if len(pump.PreventedMessageTypes()) != 0 {
		t.Error("empty prevent should not push a frame")
	}
	// Snapshot is a copy.
	restore = pump.Prevent((*Key)(nil))
	snapshot := pump.PreventedMessageTypes()
	snapshot[0] = nil
	if !pump.IsPrevented((*Key)(nil)) {
		t.Error("mutating snapshot affected stack")
	}
	restore()
}

func TestPreventStackSharedWithChildren(t *testing.T) {
	root := NewMessagePump(nil)
	child := NewMessagePump(root)
	restore := root.Prevent((*Key)(nil))
	if !child.IsPrevented((*Key)(nil)) {
		t.Error("child should share parent prevent stack")
	}
	key := NewKey("a", nil)
	if !child.PostMessage(key) {
		t.Fatal("child PostMessage failed")
	}
	if !containsMessageType(key.PreventedTypes(), MessageTypeOf((*Key)(nil))) {
		t.Errorf("child message prevented types = %v", key.PreventedTypes())
	}
	restore()
	if child.IsPrevented((*Key)(nil)) {
		t.Error("child should see parent restore")
	}
}

type preventCheckHost struct {
	MessagePump
	mu       sync.Mutex
	accepted []string
	rejected []string
	onMount  func()
}

func newPreventCheckHost(parent *MessagePump) *preventCheckHost {
	host := &preventCheckHost{}
	host.Init(host, parent)
	return host
}

func (h *preventCheckHost) CheckMessageEnabled(message MessageItem) bool {
	if h.IsPrevented(MessageTypeOf(message)) {
		if key, ok := message.(*Key); ok {
			h.mu.Lock()
			h.rejected = append(h.rejected, key.Key)
			h.mu.Unlock()
		}
		return false
	}
	return h.MessagePump.CheckMessageEnabled(message)
}

func (h *preventCheckHost) OnMount(event *Mount) {
	if h.onMount != nil {
		h.onMount()
	}
}

func (h *preventCheckHost) OnKey(event *Key) {
	h.mu.Lock()
	h.accepted = append(h.accepted, event.Key)
	h.mu.Unlock()
}

func (h *preventCheckHost) acceptedSnapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.accepted...)
}

func (h *preventCheckHost) rejectedSnapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.rejected...)
}

func TestPreventWithOwnerCheckMessageEnabled(t *testing.T) {
	host := newPreventCheckHost(nil)
	restore := host.Prevent((*Key)(nil))
	if host.PostMessage(NewKey("blocked", nil)) {
		t.Error("owner CheckMessageEnabled should reject prevented Key")
	}
	restore()
	if !host.PostMessage(NewKey("ok", nil)) {
		t.Error("Key should post after restore")
	}
	if got := host.rejectedSnapshot(); !reflect.DeepEqual(got, []string{"blocked"}) {
		t.Errorf("rejected = %v", got)
	}
	if err := host.DispatchMessage(NewKey("direct", nil)); err != nil {
		t.Fatal(err)
	}
	// dispatch bypasses CheckMessageEnabled (Python _dispatch_message does).
	if got := host.acceptedSnapshot(); !reflect.DeepEqual(got, []string{"direct"}) {
		t.Errorf("accepted = %v", got)
	}
}

func TestPreventWithCallNext(t *testing.T) {
	host := newPreventCheckHost(nil)
	restore := host.Prevent((*Key)(nil))
	host.CallNext(func() {
		host.PostMessage(NewKey("blocked", nil))
	})
	restore()

	host.mu.Lock()
	if len(host.nextCallbacks) != 1 {
		host.mu.Unlock()
		t.Fatalf("next callbacks = %d", len(host.nextCallbacks))
	}
	callbackEvent, ok := host.nextCallbacks[0].(*Callback)
	if !ok {
		host.mu.Unlock()
		t.Fatalf("next callback = %T", host.nextCallbacks[0])
	}
	snapshot := callbackEvent.PreventedTypes()
	host.mu.Unlock()
	if !containsMessageType(snapshot, MessageTypeOf((*Key)(nil))) {
		t.Errorf("callback prevented types = %v, want Key", snapshot)
	}

	// Flushing the callback runs it with Key prevented, so PostMessage is
	// rejected by the owner's CheckMessageEnabled.
	if err := host.DispatchMessage(NewShow()); err != nil {
		t.Fatal(err)
	}
	if got := host.rejectedSnapshot(); !reflect.DeepEqual(got, []string{"blocked"}) {
		t.Errorf("rejected = %v, want [blocked]", got)
	}
	if got := host.acceptedSnapshot(); len(got) != 0 {
		t.Errorf("accepted = %v, want none", got)
	}

	// Without a surrounding prevent, the callback posts normally.
	host.CallNext(func() {
		host.PostMessage(NewKey("allowed", nil))
	})
	if err := host.DispatchMessage(NewShow()); err != nil {
		t.Fatal(err)
	}
	drainPump(t, &host.MessagePump)
	if got := host.acceptedSnapshot(); !reflect.DeepEqual(got, []string{"allowed"}) {
		t.Errorf("accepted = %v, want [allowed]", got)
	}
}

func TestPreventOnMountSnapshot(t *testing.T) {
	parent := NewMessagePump(nil)
	restore := parent.Prevent((*Key)(nil))
	host := newPreventCheckHost(parent)
	restore()
	host.onMount = func() {
		host.PostMessage(NewKey("during-mount", nil))
	}

	if !host.StartMessages() {
		t.Fatal("StartMessages failed")
	}
	select {
	case <-host.MountedEvent():
	case <-time.After(2 * time.Second):
		t.Fatal("mount timeout")
	}
	waitFor(t, 2*time.Second, func() bool { return len(host.rejectedSnapshot()) == 1 }, "mount key rejection")
	if got := host.rejectedSnapshot(); !reflect.DeepEqual(got, []string{"during-mount"}) {
		t.Errorf("rejected = %v", got)
	}
	// After mount the prevention is gone.
	host.PostMessage(NewKey("after-mount", nil))
	waitFor(t, 2*time.Second, func() bool { return len(host.acceptedSnapshot()) == 1 }, "post-mount key")
	if got := host.acceptedSnapshot(); !reflect.DeepEqual(got, []string{"after-mount"}) {
		t.Errorf("accepted = %v", got)
	}
	stopPump(t, &host.MessagePump)
}

func TestPreventIsPerPumpTree(t *testing.T) {
	root1 := NewMessagePump(nil)
	root2 := NewMessagePump(nil)
	restore := root1.Prevent((*Key)(nil))
	if root2.IsPrevented((*Key)(nil)) {
		t.Error("unrelated pumps should not share prevent stacks")
	}
	child := NewMessagePump(root1)
	if !child.IsPrevented((*Key)(nil)) {
		t.Error("child should share root1 stack")
	}
	restore()
	if child.IsPrevented((*Key)(nil)) {
		t.Error("child should see restore")
	}
}

// ---------------------------------------------------------------------------
// Callbacks: call_later, call_next, call_after_refresh, wait_for_refresh
// ---------------------------------------------------------------------------

type orderHost struct {
	MessagePump
	rec      *logRecorder
	afterKey func()
	sleep    time.Duration
}

func newOrderHost() *orderHost {
	host := &orderHost{rec: &logRecorder{}}
	host.Init(host, nil)
	return host
}

func (h *orderHost) Pump() *MessagePump { return &h.MessagePump }

func (h *orderHost) OnKey(event *Key) {
	h.rec.add("key:" + event.Key)
	if h.sleep > 0 {
		time.Sleep(h.sleep)
	}
	if h.afterKey != nil {
		h.afterKey()
	}
}

func TestCallLaterOrdering(t *testing.T) {
	host := newOrderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	host.CallLater(func() { host.rec.add("later1") })
	host.PostMessage(NewKey("a", nil))
	host.CallLater(func() { host.rec.add("later2") })
	host.PostMessage(NewKey("b", nil))

	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 4 }, "four calls")
	want := []string{"later1", "key:a", "later2", "key:b"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestCallNextAfterCurrentMessage(t *testing.T) {
	host := newOrderHost()
	host.afterKey = func() {
		host.afterKey = nil
		host.CallNext(func() { host.rec.add("next") })
	}
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	host.PostMessage(NewKey("a", nil))
	host.PostMessage(NewKey("b", nil))
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 3 }, "three calls")
	want := []string{"key:a", "next", "key:b"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestCallNextFromOutsideFlushesOnIdle(t *testing.T) {
	host := newOrderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	host.CallNext(func() { host.rec.add("idle-next") })
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 1 }, "idle flush")
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, []string{"idle-next"}) {
		t.Errorf("calls = %v", got)
	}
}

func TestCallNextNilPanics(t *testing.T) {
	host := newOrderHost()
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Error("CallNext(nil) should panic")
		}
	}()
	host.CallNext(nil)
}

func TestCallAfterRefreshStandalone(t *testing.T) {
	host := newOrderHost()
	// Queue all three messages before the pump starts: the pump goroutine is
	// concurrent with the test, so starting it first would let it observe an
	// empty queue between the posts and flush the refresh callback early.
	host.PostMessage(NewKey("a", nil))
	host.CallAfterRefresh(func() { host.rec.add("refresh") })
	host.PostMessage(NewKey("b", nil))
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 3 }, "refresh callback")
	want := []string{"key:a", "key:b", "refresh"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestCallAfterRefreshMultiplePreserveOrder(t *testing.T) {
	host := newOrderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	host.CallAfterRefresh(func() { host.rec.add("r1") })
	host.CallAfterRefresh(func() { host.rec.add("r2") })
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 2 }, "two refresh callbacks")
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, []string{"r1", "r2"}) {
		t.Errorf("calls = %v", got)
	}
}

func TestWaitForRefresh(t *testing.T) {
	host := newOrderHost()
	if host.WaitForRefresh() {
		t.Error("WaitForRefresh should return false when not running")
	}
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	result := make(chan bool, 1)
	go func() { result <- host.WaitForRefresh() }()
	select {
	case ok := <-result:
		if !ok {
			t.Error("WaitForRefresh returned false while running")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WaitForRefresh timed out")
	}

	// Called from inside the pump's own loop it returns false immediately.
	host.afterKey = func() {
		host.rec.add(fmt.Sprintf("refresh:%t", host.WaitForRefresh()))
	}
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 2 }, "same-task WaitForRefresh")
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, []string{"key:a", "refresh:false"}) {
		t.Errorf("calls = %v", got)
	}
}

func TestCallLaterCallbackErrorHandled(t *testing.T) {
	host := newOrderHost()
	startPump(t, &host.MessagePump)
	boom := errors.New("callback boom")
	host.CallLaterErr(func() error { return boom })
	waitFor(t, 2*time.Second, func() bool { return !host.IsRunning() }, "pump stop after callback error")
	if !errors.Is(host.LastError(), boom) {
		t.Errorf("last error = %v, want %v", host.LastError(), boom)
	}
	if host.IsRunning() {
		t.Error("pump should have stopped")
	}
}

func TestCallNextCallbackErrorDoesNotStopPump(t *testing.T) {
	host := newOrderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	boom := errors.New("next boom")
	host.CallNextErr(func() error { return boom })
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return len(host.Errors()) >= 1 }, "callback error recorded")
	if !errors.Is(host.LastError(), boom) {
		t.Errorf("last error = %v", host.LastError())
	}
	if !host.IsRunning() {
		t.Error("pump should keep running after call_next error")
	}
	// Subsequent messages still processed.
	host.PostMessage(NewKey("b", nil))
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 2 }, "subsequent key")
	want := []string{"key:a", "key:b"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// ---------------------------------------------------------------------------
// Idle events
// ---------------------------------------------------------------------------

type idleHost struct {
	MessagePump
	mu    sync.Mutex
	ticks int
	err   error
}

func (h *idleHost) OnIdle(event *Idle) error {
	h.mu.Lock()
	h.ticks++
	h.mu.Unlock()
	return h.err
}

func (h *idleHost) idleCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ticks
}

func TestIdleEvents(t *testing.T) {
	host := &idleHost{}
	host.Init(host, nil)
	// CheckIdle when not running does nothing.
	host.CheckIdle()
	if host.MessageQueueSize() != 0 {
		t.Errorf("CheckIdle while not running queued %d messages", host.MessageQueueSize())
	}

	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	host.CheckIdle()
	waitFor(t, 2*time.Second, func() bool { return host.idleCount() >= 1 }, "idle after CheckIdle")
	before := host.idleCount()

	// After processing a message with an empty queue, idle runs again.
	host.PostMessage(NewShow())
	waitFor(t, 2*time.Second, func() bool { return host.idleCount() > before }, "idle after message")
}

func TestIdleHookErrorHandled(t *testing.T) {
	boom := errors.New("idle boom")
	host := &idleHost{err: boom}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	host.CheckIdle()
	waitFor(t, 2*time.Second, func() bool { return errors.Is(host.LastError(), boom) }, "idle error handled")
	if !host.IsRunning() {
		t.Error("idle error should not stop the pump")
	}
}

type combinedIdleHost struct {
	MessagePump
	mu    sync.Mutex
	ticks int
	sleep time.Duration
}

func (h *combinedIdleHost) OnKey(event *Key) {
	if h.sleep > 0 {
		time.Sleep(h.sleep)
	}
}

func (h *combinedIdleHost) OnIdle(event *Idle) {
	h.mu.Lock()
	h.ticks++
	h.mu.Unlock()
}

func (h *combinedIdleHost) idleCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ticks
}

func TestMaxIdleFiresWithQueuedMessages(t *testing.T) {
	host := &combinedIdleHost{sleep: 10 * time.Millisecond}
	host.Init(host, nil)
	maxIdle := 0.002
	host.SetMaxIdle(&maxIdle)
	if got := host.MaxIdle(); got == nil || *got != maxIdle {
		t.Fatalf("MaxIdle = %v", got)
	}
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	host.PostMessage(NewKey("a", nil))
	host.PostMessage(NewKey("b", nil))
	waitFor(t, 2*time.Second, func() bool { return host.idleCount() >= 1 }, "idle with queued messages")
	host.SetMaxIdle(nil)
	if host.MaxIdle() != nil {
		t.Error("MaxIdle should be nil after clearing")
	}
}

// ---------------------------------------------------------------------------
// Lifecycle
// ---------------------------------------------------------------------------

type lifecycleHost struct {
	MessagePump
	mu          sync.Mutex
	events      []string
	failCompose error
}

func (h *lifecycleHost) add(event string) {
	h.mu.Lock()
	h.events = append(h.events, event)
	h.mu.Unlock()
}

func (h *lifecycleHost) snapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.events...)
}

func (h *lifecycleHost) OnCompose(event *Compose) error {
	h.add("compose")
	return h.failCompose
}

func (h *lifecycleHost) OnMount(event *Mount) error {
	h.add("mount")
	return nil
}

func (h *lifecycleHost) PostMount()       { h.add("postmount") }
func (h *lifecycleHost) MessageLoopExit() { h.add("loopexit") }
func (h *lifecycleHost) OnKey(event *Key) { h.add("key:" + event.Key) }

func TestLifecycleStartProcessClose(t *testing.T) {
	host := &lifecycleHost{}
	host.Init(host, nil)
	if host.IsRunning() || host.IsClosing() || host.IsClosed() || host.IsMounted() {
		t.Fatal("fresh pump flags wrong")
	}
	task := startPump(t, &host.MessagePump)
	if !host.IsRunning() || !host.IsMounted() {
		t.Error("pump should be running and mounted")
	}
	if host.Task() != task {
		t.Error("Task() changed while running")
	}
	if host.TaskError() != nil {
		t.Errorf("TaskError = %v", host.TaskError())
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"compose", "mount", "postmount"}) {
		t.Errorf("pre-process events = %v", got)
	}
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return len(host.snapshot()) == 4 }, "key processed")
	host.CloseMessages(true)
	if host.Task() != nil {
		t.Error("Task() should be nil after completion")
	}
	if host.IsRunning() {
		t.Error("pump should not be running")
	}
	if !host.IsClosed() {
		t.Error("pump should be closed")
	}
	want := []string{"compose", "mount", "postmount", "key:a", "loopexit"}
	if got := host.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	// Second close is a no-op.
	host.CloseMessages(true)
}

func TestPreProcessFailure(t *testing.T) {
	host := &lifecycleHost{failCompose: errors.New("compose failed")}
	host.Init(host, nil)
	if err := host.ProcessMessages(); err != nil {
		t.Errorf("ProcessMessages err = %v, want nil (handled exception)", err)
	}
	if host.IsRunning() {
		t.Error("pump should not be running")
	}
	if !host.IsMounted() {
		t.Error("mounted event should be set even when pre-process fails")
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"compose"}) {
		t.Errorf("events = %v, want [compose]", got)
	}
	if len(host.Errors()) != 1 || host.Errors()[0].Error() != "compose failed" {
		t.Errorf("errors = %v", host.Errors())
	}
	select {
	case <-host.MountedEvent():
	default:
		t.Error("MountedEvent channel should be closed")
	}
}

func TestHandlerErrorInLoopStopsPump(t *testing.T) {
	boom := errors.New("handler explosion")
	host := &errorHost{err: boom}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return !host.IsRunning() }, "loop exit after handler error")
	if !errors.Is(host.LastError(), boom) {
		t.Errorf("last error = %v, want %v", host.LastError(), boom)
	}
	if !host.IsMounted() {
		t.Error("mounted should be set on error")
	}
	// The loop broke, but the pump is not marked closed.
	if host.IsClosed() {
		t.Error("pump should not be marked closed after exception break")
	}
}

func TestPanicInLoopHandlerStopsPump(t *testing.T) {
	host := &panicHost{}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return !host.IsRunning() }, "loop exit after panic")
	if err := host.LastError(); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("last error = %v", err)
	}
}

func TestCloseMessagesNoWait(t *testing.T) {
	host := &lifecycleHost{}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	host.CloseMessagesNoWait()
	waitFor(t, 2*time.Second, func() bool { return !host.IsRunning() && host.IsClosed() }, "no-wait close")
	host.PostMessage(NewKey("a", nil))
}

func TestStartWhenAppNotRunningClosesImmediately(t *testing.T) {
	app := &fakeAppHost{running: false}
	pump := NewMessagePump(nil)
	pump.SetApp(app)
	if pump.StartMessages() {
		t.Error("StartMessages should return false when app is not running")
	}
	if !pump.IsClosing() || !pump.IsClosed() {
		t.Error("pump should be marked closing and closed")
	}
	if pump.Task() != nil {
		t.Error("Task should be nil")
	}
}

type lifecycleHooksHost struct {
	MessagePump
	rec *logRecorder
}

func (h *lifecycleHooksHost) OnKey(event *Key) {
	if event.Key == "boom" {
		panic("hook boom")
	}
	h.rec.add("key")
}

func TestHooks(t *testing.T) {
	host := &lifecycleHooksHost{rec: &logRecorder{}}
	host.Init(host, nil)
	var mu sync.Mutex
	var hookEvents []string
	add := func(s string) {
		mu.Lock()
		hookEvents = append(hookEvents, s)
		mu.Unlock()
	}
	host.SetHooks(MessagePumpHooks{
		PostMount:       func(p *MessagePump) { add("postmount") },
		MessageLoopExit: func(p *MessagePump) { add("loopexit") },
		ResetObject:     func(p *MessagePump) { add("reset") },
		ClearWatchers:   func(p *MessagePump) { add("clear") },
	})
	startPump(t, &host.MessagePump)
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 1 }, "key")
	stopPump(t, &host.MessagePump)
	mu.Lock()
	got := append([]string(nil), hookEvents...)
	mu.Unlock()
	want := []string{"postmount", "reset", "clear", "loopexit"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hook events = %v, want %v", got, want)
	}
}

func TestPreProcessHookOverride(t *testing.T) {
	host := &lifecycleHost{}
	host.Init(host, nil)
	called := false
	host.SetHooks(MessagePumpHooks{
		PreProcess: func(p *MessagePump) bool {
			called = true
			return false
		},
	})
	if err := host.ProcessMessages(); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("PreProcess hook not called")
	}
	if host.IsRunning() {
		t.Error("pump should not be running")
	}
	if len(host.snapshot()) != 0 {
		t.Errorf("events = %v, want none", host.snapshot())
	}
}

type preProcessOverrideHost struct {
	MessagePump
	rec *logRecorder
}

func (h *preProcessOverrideHost) PreProcess() bool {
	h.rec.add("custom-preprocess")
	return h.MessagePump.PreProcess()
}

func (h *preProcessOverrideHost) OnMount(event *Mount) { h.rec.add("mount") }

func TestOwnerPreProcessOverride(t *testing.T) {
	host := &preProcessOverrideHost{rec: &logRecorder{}}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	stopPump(t, &host.MessagePump)
	want := []string{"custom-preprocess", "mount"}
	if got := host.rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestHandleExceptionOverrides(t *testing.T) {
	type exceptionHost struct {
		MessagePump
	}
	host := &exceptionHost{}
	host.Init(host, nil)
	host.HandleException(errors.New("owner")) // base stores
	host.handleException(errors.New("owner method"))
	if len(host.Errors()) != 2 {
		t.Errorf("errors = %v, want 2", host.Errors())
	}

	// Owner method takes precedence over AppHost and hooks.
	type overridingHost struct {
		MessagePump
	}
	override := &overridingHost{}
	override.Init(override, nil)
	// Can't add method dynamically; use an app and verify AppHost path.
	app := &fakeAppHost{running: true}
	override.SetApp(app)
	override.handleException(errors.New("app"))
	if len(app.errors) != 1 || app.errors[0].Error() != "app" {
		t.Errorf("app errors = %v", app.errors)
	}
	hookErr := errors.New("hook")
	pump := &overridingHost{}
	pump.Init(pump, nil)
	pump.SetHooks(MessagePumpHooks{HandleException: func(err error) { app.errors = append(app.errors, err) }})
	pump.handleException(hookErr)
	if got := app.errors; !errors.Is(got[len(got)-1], hookErr) {
		t.Errorf("hook error not handled: %v", got)
	}

	// An owner HandleException method takes precedence over AppHost and hooks.
	custom := &customExceptionHost{}
	custom.Init(custom, nil)
	custom.SetApp(app)
	ownerErr := errors.New("custom owner")
	custom.handleException(ownerErr)
	if len(custom.handled) != 1 || !errors.Is(custom.handled[0], ownerErr) {
		t.Errorf("owner handled = %v, want [%v]", custom.handled, ownerErr)
	}
	if len(app.errors) != 2 {
		t.Errorf("app should not have received owner-handled error: %v", app.errors)
	}
	if len(custom.Errors()) != 1 || !errors.Is(custom.Errors()[0], ownerErr) {
		t.Errorf("errors = %v", custom.Errors())
	}
}

type customExceptionHost struct {
	MessagePump
	handled []error
}

func (h *customExceptionHost) HandleException(err error) {
	h.handled = append(h.handled, err)
}

// ---------------------------------------------------------------------------
// AppHost integration
// ---------------------------------------------------------------------------

type fakeAppHost struct {
	running  bool
	closing  bool
	closed   bool
	exit     bool
	features map[string]bool
	screen   any
	errors   []error
}

func (a *fakeAppHost) IsRunning() bool           { return a.running }
func (a *fakeAppHost) IsClosing() bool           { return a.closing }
func (a *fakeAppHost) IsClosed() bool            { return a.closed }
func (a *fakeAppHost) IsExit() bool              { return a.exit }
func (a *fakeAppHost) Features() map[string]bool { return a.features }
func (a *fakeAppHost) HandleException(err error) { a.errors = append(a.errors, err) }
func (a *fakeAppHost) Screen() any               { return a.screen }

type fakeScreenHost struct {
	invoked []any
	senders []*MessagePump
}

func (s *fakeScreenHost) InvokeLater(callback func() error, sender *MessagePump) {
	s.invoked = append(s.invoked, callback)
	s.senders = append(s.senders, sender)
}

func TestAppResolution(t *testing.T) {
	app := &fakeAppHost{running: true}
	pump := NewMessagePump(nil)
	if pump.App() != nil {
		t.Error("App() should be nil by default")
	}
	pump.SetApp(app)
	if pump.App() != app {
		t.Error("App() did not return SetApp value")
	}

	// Owner implementing AppHost is discovered.
	owner := &appOwner{fakeAppHost: &fakeAppHost{running: true}}
	owner.Init(owner, nil)
	if owner.App() != AppHost(owner) {
		t.Error("App() did not find AppHost owner")
	}

	// Parent chain is searched.
	root := &appOwner{fakeAppHost: &fakeAppHost{running: true}}
	root.Init(root, nil)
	child := NewMessagePump(root.Pump())
	if child.App() != AppHost(root) {
		t.Error("App() did not find AppHost in parent chain")
	}
}

func (a *appOwner) Pump() *MessagePump { return &a.MessagePump }

type appOwner struct {
	MessagePump
	*fakeAppHost
}

func (a *appOwner) IsRunning() bool           { return a.fakeAppHost.IsRunning() }
func (a *appOwner) IsClosing() bool           { return a.fakeAppHost.IsClosing() }
func (a *appOwner) IsClosed() bool            { return a.fakeAppHost.IsClosed() }
func (a *appOwner) IsExit() bool              { return a.fakeAppHost.IsExit() }
func (a *appOwner) Features() map[string]bool { return a.fakeAppHost.Features() }
func (a *appOwner) HandleException(err error) { a.fakeAppHost.HandleException(err) }
func (a *appOwner) Screen() any               { return a.fakeAppHost.Screen() }

func TestIsAttachedAndDOMRoot(t *testing.T) {
	root := NewMessagePump(nil)
	if root.IsDOMRoot() {
		t.Error("default IsDOMRoot should be false")
	}
	root.SetDOMRoot(true)
	if !root.IsDOMRoot() || !root.IsAttached() {
		t.Error("root should be DOM root and attached")
	}
	child := NewMessagePump(root)
	if !child.IsAttached() {
		t.Error("child of DOM root should be attached")
	}
	// A non-root pump with no parent is not attached.
	if (&MessagePump{}).IsAttached() {
		t.Error("unattached pump should not be attached")
	}
	// App exit makes it unattached.
	app := &fakeAppHost{running: true, exit: true}
	child.SetApp(app)
	if child.IsAttached() {
		t.Error("app exit should make node unattached")
	}
	app.exit = false
	if !child.IsAttached() {
		t.Error("node should be attached again")
	}
	// Owner override of IsDOMRoot is honoured (see
	// TestIsDOMRootOwnerOverride); here check Detach/Attach.
	child.Detach()
	if child.HasParent() {
		t.Error("Detach should clear parent")
	}
	child.Attach(root)
	if !child.HasParent() || child.Parent() != root {
		t.Error("Attach did not set parent")
	}
}

type explicitDOMRoot struct {
	MessagePump
}

func (r *explicitDOMRoot) IsDOMRoot() bool { return true }

func TestIsDOMRootOwnerOverride(t *testing.T) {
	root := &explicitDOMRoot{}
	root.Init(root, nil)
	child := NewMessagePump(&root.MessagePump)
	if !child.IsAttached() {
		t.Error("owner IsDOMRoot override should make children attached")
	}
}

func TestAppNotRunningPreventsStart(t *testing.T) {
	app := &fakeAppHost{running: false}
	host := newOrderHost()
	host.SetApp(app)
	if host.StartMessages() {
		t.Error("StartMessages should fail when app is not running")
	}
	if !host.IsClosing() || !host.IsClosed() {
		t.Error("flags not set")
	}
}

func TestOnCallbackChecksAppState(t *testing.T) {
	pump := NewMessagePump(nil)
	called := false
	callback := NewCallback(func() error { called = true; return nil })
	app := &fakeAppHost{running: true}
	pump.SetApp(app)

	app.closing = true
	if err := pump.DispatchMessage(callback); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Error("callback invoked while app closing")
	}
	app.closing = false
	app.screen = nil
	if err := pump.DispatchMessage(callback); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Error("callback invoked while screen is nil")
	}
	app.screen = &fakeScreenHost{}
	if err := pump.DispatchMessage(callback); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("callback should be invoked")
	}
}

func TestOnTimerChecksAppStateAndWrapsErrors(t *testing.T) {
	// App not running: callback not invoked, event not prevented.
	pump := NewMessagePump(nil)
	app := &fakeAppHost{running: false, screen: &fakeScreenHost{}}
	pump.SetApp(app)
	fired := false
	payload := NewTimerEvent(&Timer{Name: "t"}, 1, 1, func() { fired = true })
	if err := pump.DispatchMessage(payload); err != nil {
		t.Fatal(err)
	}
	if fired {
		t.Error("timer callback fired while app not running")
	}

	// App running, no screen: event prevented/stopped, callback not invoked.
	app.running = true
	app.screen = nil
	if err := pump.DispatchMessage(payload); err != nil {
		t.Fatal(err)
	}
	if fired {
		t.Error("timer callback fired with no screen")
	}

	// App running with screen: callback invoked.
	app.screen = &fakeScreenHost{}
	if err := pump.DispatchMessage(payload); err != nil {
		t.Fatal(err)
	}
	if !fired {
		t.Error("timer callback should fire")
	}

	// Callback panic yields CallbackError.
	panicPayload := NewTimerEvent(&Timer{Name: "t"}, 1, 2, func() { panic("timer boom") })
	err := pump.DispatchMessage(panicPayload)
	var callbackErr *CallbackError
	if !errors.As(err, &callbackErr) {
		t.Fatalf("err = %v, want CallbackError", err)
	}
	if !strings.Contains(callbackErr.Error(), "unable to run callback") {
		t.Errorf("CallbackError = %q", callbackErr.Error())
	}
	if !errors.Is(callbackErr, callbackErr.Err) {
		t.Error("CallbackError should unwrap underlying error")
	}
	if callbackErr.Callback == nil {
		t.Error("CallbackError.Callback should be set")
	}
}

func TestOnInvokeLaterForwardsToScreen(t *testing.T) {
	pump := NewMessagePump(nil)
	screen := &fakeScreenHost{}
	app := &fakeAppHost{running: true, screen: screen}
	pump.SetApp(app)
	callbackRan := false
	callback := func() error { callbackRan = true; return nil }
	message := newInvokeLaterMessage(callback)
	if err := pump.DispatchMessage(message); err != nil {
		t.Fatal(err)
	}
	if len(screen.invoked) != 1 {
		t.Fatalf("screen invoked %d callbacks, want 1", len(screen.invoked))
	}
	if len(screen.senders) != 1 || screen.senders[0] != pump {
		t.Errorf("sender = %v, want pump", screen.senders)
	}
	if callbackRan {
		t.Error("callback should not run in pump when forwarded to screen")
	}

	// App not running: dropped.
	app.running = false
	if err := pump.DispatchMessage(newInvokeLaterMessage(callback)); err != nil {
		t.Fatal(err)
	}
	if len(screen.invoked) != 1 {
		t.Error("invoke later should be dropped when app is not running")
	}
}

func TestMessageSignalPublishes(t *testing.T) {
	host := newOrderHost()
	host.Pump().SetDOMRoot(true)
	startPump(t, host.Pump())
	defer stopPump(t, host.Pump())

	node := &signalSubscriber{}
	if err := host.MessageSignal().Subscribe(node, func(message MessageItem) {
		node.add(message)
	}, true); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if host.MessageSignal().Name() != "messages" {
		t.Errorf("signal name = %q", host.MessageSignal().Name())
	}
	if host.MessageSignal().Owner() != host.Pump() {
		t.Error("signal owner mismatch")
	}
	key := NewKey("a", nil)
	host.PostMessage(key)
	waitFor(t, 2*time.Second, func() bool { return node.count() == 1 }, "signal publish")
	if got := node.snapshot(); len(got) != 1 || got[0] != MessageItem(key) {
		t.Errorf("signal messages = %v", got)
	}
	host.MessageSignal().Unsubscribe(node)
	host.PostMessage(NewKey("b", nil))
	waitFor(t, 2*time.Second, func() bool { return host.rec.len() == 2 }, "second key")
	time.Sleep(10 * time.Millisecond)
	if node.count() != 1 {
		t.Errorf("after unsubscribe count = %d, want 1", node.count())
	}
}

func TestMessageSignalDeferredAndUnattached(t *testing.T) {
	host := newOrderHost()
	host.Pump().SetDOMRoot(true)
	startPump(t, host.Pump())
	defer stopPump(t, host.Pump())

	node := &signalSubscriber{}
	if err := host.MessageSignal().Subscribe(node, func(message MessageItem) {
		node.add(message)
	}, false); err != nil {
		t.Fatal(err)
	}
	host.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return node.count() == 1 }, "deferred signal publish")
	node.mu.Lock()
	deferred := node.deferred
	node.mu.Unlock()
	if deferred != 1 {
		t.Errorf("SignalCallNext calls = %d, want 1", deferred)
	}

	// An unattached owner does not publish.
	detachedHost := newOrderHost()
	startPump(t, detachedHost.Pump())
	defer stopPump(t, detachedHost.Pump())
	detachedNode := &signalSubscriber{}
	if err := detachedHost.MessageSignal().Subscribe(detachedNode, func(message MessageItem) {
		detachedNode.add(message)
	}, true); err != nil {
		t.Fatal(err)
	}
	detachedHost.PostMessage(NewKey("a", nil))
	waitFor(t, 2*time.Second, func() bool { return detachedHost.rec.len() == 1 }, "detached key")
	time.Sleep(10 * time.Millisecond)
	if detachedNode.count() != 0 {
		t.Errorf("unattached signal published %d messages", detachedNode.count())
	}
}

type signalSubscriber struct {
	txreactive.SignalNodeBase
	mu       sync.Mutex
	messages []MessageItem
	deferred int
}

func (s *signalSubscriber) add(message MessageItem) {
	s.mu.Lock()
	s.messages = append(s.messages, message)
	s.mu.Unlock()
}

func (s *signalSubscriber) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.messages)
}

func (s *signalSubscriber) snapshot() []MessageItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]MessageItem(nil), s.messages...)
}

func (s *signalSubscriber) SignalCallNext(callback func()) {
	s.mu.Lock()
	s.deferred++
	s.mu.Unlock()
	callback()
}

// ---------------------------------------------------------------------------
// Timers via MessagePump
// ---------------------------------------------------------------------------

type timerRecorderHost struct {
	MessagePump
	rec     *logRecorder
	mu      sync.Mutex
	events  []*TimerEvent
	timerCh chan *TimerEvent
}

func newTimerRecorderHost() *timerRecorderHost {
	host := &timerRecorderHost{rec: &logRecorder{}, timerCh: make(chan *TimerEvent, 16)}
	host.Init(host, nil)
	return host
}

func (h *timerRecorderHost) Pump() *MessagePump { return &h.MessagePump }

func (h *timerRecorderHost) OnKey(event *Key) { h.rec.add("key") }

func (h *timerRecorderHost) OnTimer(event *TimerEvent) {
	h.mu.Lock()
	h.events = append(h.events, event)
	h.mu.Unlock()
	select {
	case h.timerCh <- event:
	default:
	}
}

func TestMessagePumpImplementsMessageTarget(t *testing.T) {
	var _ txcontracts.MessageTarget = (*MessagePump)(nil)
	var _ = func() {}
}

func TestSetTimerCallback(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	fired := make(chan struct{}, 4)
	timer := host.SetTimer(0.05, func() { fired <- struct{}{} }, WithTimerSkip(false))
	if timer == nil {
		t.Fatal("SetTimer returned nil")
	}
	if timer.Name != "set_timer#1" {
		t.Errorf("timer name = %q, want set_timer#1", timer.Name)
	}
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("timer callback did not fire")
	}
	// Single tick only.
	time.Sleep(30 * time.Millisecond)
	if len(fired) != 0 {
		t.Errorf("set_timer fired %d extra times", len(fired))
	}
	// Python's Timer class attribute keeps auto-names at #1.
	timer2 := host.SetTimer(0.05, func() {}, WithTimerName("ignored"))
	if timer2.Name != "ignored" {
		t.Errorf("named timer name = %q", timer2.Name)
	}
	timer2.Stop()
	timer3 := host.SetTimer(0.05, nil)
	if timer3.Name != "set_timer#1" {
		t.Errorf("second default name = %q, want set_timer#1 (Python class-attribute quirk)", timer3.Name)
	}
	timer3.Stop()
}

func TestSetTimerNilCallbackPostsTimerEvent(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	timer := host.SetTimer(0.05, nil, WithTimerSkip(false))
	if timer == nil {
		t.Fatal("nil timer")
	}
	select {
	case event := <-host.timerCh:
		if event.Timer != timer {
			t.Errorf("event.Timer = %v, want %v", event.Timer, timer)
		}
		if event.Count != 1 {
			t.Errorf("event.Count = %d, want 1", event.Count)
		}
		if event.Callback != nil {
			t.Errorf("event.Callback = %v, want nil", event.Callback)
		}
		if event.Time <= 0 {
			t.Errorf("event.Time = %v", event.Time)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timer event not posted")
	}
}

func TestSetTimerPauseResumeStop(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	fired := make(chan struct{}, 2)
	timer := host.SetTimer(0.05, func() { fired <- struct{}{} }, WithTimerPause(true), WithTimerSkip(false))
	time.Sleep(30 * time.Millisecond)
	select {
	case <-fired:
		t.Fatal("paused timer fired")
	default:
	}
	timer.Resume()
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("resumed timer did not fire")
	}

	// Stopped before firing.
	stopped := make(chan struct{}, 1)
	timer2 := host.SetTimer(0.05, func() { stopped <- struct{}{} }, WithTimerSkip(false))
	timer2.Stop()
	time.Sleep(80 * time.Millisecond)
	select {
	case <-stopped:
		t.Fatal("stopped timer fired")
	default:
	}
}

func TestSetIntervalRepeatCount(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	ticks := make(chan struct{}, 8)
	timer := host.SetInterval(0.05, func() { ticks <- struct{}{} }, WithTimerRepeat(1), WithTimerSkip(false))
	if timer.Name != "set_interval#1" {
		t.Errorf("name = %q", timer.Name)
	}
	// repeat=1 means two ticks (first plus one repeat), matching Timer.run.
	select {
	case <-ticks:
	case <-time.After(2 * time.Second):
		t.Fatal("first interval tick missing")
	}
	select {
	case <-ticks:
	case <-time.After(2 * time.Second):
		t.Fatal("second interval tick missing")
	}
	time.Sleep(40 * time.Millisecond)
	if len(ticks) != 0 {
		t.Errorf("interval fired %d extra ticks", len(ticks))
	}
}

func TestSetIntervalInfiniteAndStop(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)

	ticks := make(chan struct{}, 16)
	timer := host.SetInterval(0.01, func() { ticks <- struct{}{} })
	for i := 0; i < 2; i++ {
		select {
		case <-ticks:
		case <-time.After(2 * time.Second):
			t.Fatalf("interval tick %d missing", i)
		}
	}
	timer.Stop()
	timer.Wait()
	for len(ticks) > 0 {
		<-ticks
	}
	time.Sleep(60 * time.Millisecond)
	if len(ticks) != 0 {
		t.Errorf("interval kept firing after Stop: %d buffered", len(ticks))
	}
}

func TestSetIntervalCallbackErrorHandled(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	boom := errors.New("interval boom")
	first := make(chan struct{}, 4)
	host.SetIntervalErr(0.05, func() error {
		first <- struct{}{}
		return boom
	}, WithTimerRepeat(1), WithTimerSkip(false))
	select {
	case <-first:
	case <-time.After(2 * time.Second):
		t.Fatal("interval callback did not run")
	}
	waitFor(t, 2*time.Second, func() bool { return errors.Is(host.LastError(), boom) }, "interval error handled")
}

func TestTimerTargetMessagePump(t *testing.T) {
	host := newTimerRecorderHost()
	startPump(t, &host.MessagePump)
	defer stopPump(t, &host.MessagePump)
	timer := NewTimer(host.Pump(), 0.05, WithTimerRepeat(0), WithTimerSkip(false))
	timer.Start()
	select {
	case event := <-host.timerCh:
		if event.Timer != timer || event.Count != 1 {
			t.Errorf("timer event = %+v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timer did not post TimerEvent to pump")
	}
}

// ---------------------------------------------------------------------------
// Extension hooks: CheckMessageEnabled, owner methods
// ---------------------------------------------------------------------------

type ownerMethodsHost struct {
	MessagePump
	rec      *logRecorder
	reject   bool
	postM    bool
	loopExit bool
}

func (h *ownerMethodsHost) CheckMessageEnabled(message MessageItem) bool {
	if h.reject {
		return false
	}
	return h.MessagePump.CheckMessageEnabled(message)
}

func (h *ownerMethodsHost) PostMount()       { h.postM = true }
func (h *ownerMethodsHost) MessageLoopExit() { h.loopExit = true }

func TestOwnerCheckMessageEnabledOverride(t *testing.T) {
	host := &ownerMethodsHost{rec: &logRecorder{}, reject: true}
	host.Init(host, nil)
	if host.PostMessage(NewKey("a", nil)) {
		t.Error("owner override should reject message")
	}
	host.reject = false
	if !host.PostMessage(NewKey("a", nil)) {
		t.Error("owner override should allow message")
	}
}

func TestOwnerPostMountAndLoopExit(t *testing.T) {
	host := &ownerMethodsHost{rec: &logRecorder{}}
	host.Init(host, nil)
	startPump(t, &host.MessagePump)
	if !host.postM {
		t.Error("PostMount override not called")
	}
	stopPump(t, &host.MessagePump)
	if !host.loopExit {
		t.Error("MessageLoopExit override not called")
	}
}

type externalOwner struct {
	rec *logRecorder
}

func (o *externalOwner) OnKey(event *Key) { o.rec.add("external") }

func TestOwnerNotEmbeddingPump(t *testing.T) {
	rec := &logRecorder{}
	owner := &externalOwner{rec: rec}
	pump := NewMessagePump(nil, owner)
	if err := pump.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := rec.snapshot(); !reflect.DeepEqual(got, []string{"external"}) {
		t.Errorf("calls = %v", got)
	}
	// SetOwner replaces the owner.
	otherRec := &logRecorder{}
	pump.SetOwner(&externalOwner{rec: otherRec})
	if err := pump.DispatchMessage(NewKey("b", nil)); err != nil {
		t.Fatal(err)
	}
	if got := otherRec.snapshot(); !reflect.DeepEqual(got, []string{"external"}) {
		t.Errorf("new owner calls = %v", got)
	}
}

func TestMessagePumpErrorTypes(t *testing.T) {
	base := NewMessagePumpError("base")
	if base.Error() != "base" || base.Unwrap() != nil {
		t.Errorf("MessagePumpError = %q / %v", base.Error(), base.Unwrap())
	}
	wrapped := NewMessagePumpError("", errors.New("inner"))
	if wrapped.Error() != "inner" || wrapped.Unwrap().Error() != "inner" {
		t.Errorf("wrapped MessagePumpError = %q", wrapped.Error())
	}
	if (&MessagePumpError{}).Error() != "message pump error" {
		t.Error("empty MessagePumpError message")
	}
	closed := NewMessagePumpClosed("closed")
	if closed.Error() != "closed" {
		t.Errorf("MessagePumpClosed = %q", closed.Error())
	}
	if (&MessagePumpClosed{}).Error() != "the message pump is closed" {
		t.Errorf("empty MessagePumpClosed = %q", (&MessagePumpClosed{}).Error())
	}
	err := errors.New("cause")
	callbackErr := NewCallbackError("cb failed", "cb", err)
	if callbackErr.Error() != "cb failed" || !errors.Is(callbackErr, err) {
		t.Errorf("CallbackError = %v", callbackErr)
	}
	if (&CallbackError{}).Error() != "unable to run callback" {
		t.Errorf("empty CallbackError = %q", (&CallbackError{}).Error())
	}
}

func TestLifecycleFlagsSetters(t *testing.T) {
	pump := NewMessagePump(nil)
	pump.SetRunning(true)
	if !pump.IsRunning() {
		t.Error("SetRunning")
	}
	pump.SetClosing(true)
	if !pump.IsClosing() {
		t.Error("SetClosing")
	}
	pump.SetClosed(true)
	if !pump.IsClosed() {
		t.Error("SetClosed")
	}
	pump.SetDOMRoot(true)
	if !pump.IsDOMRoot() {
		t.Error("SetDOMRoot")
	}
	pump.SetParent(nil)
	if pump.Parent() != nil {
		t.Error("SetParent nil")
	}
}

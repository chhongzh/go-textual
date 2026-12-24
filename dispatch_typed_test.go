package textual

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// ---------------------------------------------------------------------------
// Test hosts
// ---------------------------------------------------------------------------

type typedDispatchHost struct {
	MessagePump
	mu    sync.Mutex
	calls []string
}

func newTypedDispatchHost() *typedDispatchHost {
	host := &typedDispatchHost{}
	host.Init(host, nil)
	return host
}

func (h *typedDispatchHost) add(call string) {
	h.mu.Lock()
	h.calls = append(h.calls, call)
	h.mu.Unlock()
}

func (h *typedDispatchHost) snapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.calls...)
}

func (h *typedDispatchHost) OnKey(event *Key) { h.add("default-key:" + event.Key) }

type typedPing struct {
	Message
	Value int
}

type typedPingChild struct {
	typedPing
}

// ---------------------------------------------------------------------------
// OnMessage
// ---------------------------------------------------------------------------

func TestOnMessageTypedDispatchAndOrdering(t *testing.T) {
	host := newTypedDispatchHost()
	host.OnMessage(func(event *Key) { host.add("typed:" + event.Key) })
	host.OnMessage(func(event *Key) { host.add("second:" + event.Key) })

	if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	want := []string{"typed:a", "second:a", "default-key:a"}
	if got := host.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func TestOnMessageUnsubscribeAndTypeFiltering(t *testing.T) {
	host := newTypedDispatchHost()
	calls := 0
	unsubscribe := host.OnMessage(func(event *Key) { calls++ })
	unsubscribe()
	unsubscribe() // idempotent

	host.OnMessage(func(event *MouseDown) { t.Error("MouseDown handler called for Key") })
	if err := host.DispatchMessage(NewKey("b", nil)); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("unsubscribed handler called %d times", calls)
	}
	if got := host.registeredHandlerCount(); got != 1 {
		t.Fatalf("registered handler count = %d, want 1", got)
	}

	// A nil handler is ignored.
	nilUnsubscribe := host.OnMessage[*Key](nil)
	nilUnsubscribe()
	if got := host.registeredHandlerCount(); got != 1 {
		t.Fatalf("nil handler count = %d, want 1", got)
	}

	// A nil pump returns a no-op unsubscribe.
	var nilPump *MessagePump
	nilPump.OnMessage(func(event *Key) {})()

	// Not matching.
	host.OnMessage(func(event *typedPing) { t.Error("typedPing handler called for Key") })
	if err := host.DispatchMessage(NewKey("c", nil)); err != nil {
		t.Fatal(err)
	}
}

func TestOnMessageInheritedMessageType(t *testing.T) {
	host := newTypedDispatchHost()
	var values []int
	host.OnMessage(func(message *typedPing) {
		values = append(values, message.Value)
	})
	child := &typedPingChild{typedPing: typedPing{Value: 7}}
	EnsureMessageInitialized(child)
	if err := host.DispatchMessage(child); err != nil {
		t.Fatal(err)
	}
	parent := &typedPing{Value: 3}
	EnsureMessageInitialized(parent)
	if err := host.DispatchMessage(parent); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(values, []int{7, 3}) {
		t.Fatalf("handler values = %v, want [7 3]", values)
	}
}

func TestOnMessageEventBaseType(t *testing.T) {
	host := newTypedDispatchHost()
	var received []*Event
	host.OnMessage(func(event *Event) { received = append(received, event) })
	key := NewKey("x", nil)
	if err := host.DispatchMessage(key); err != nil {
		t.Fatal(err)
	}
	if len(received) != 1 || received[0] != &key.Event {
		t.Fatalf("Event handler received %v, want embedded *Event %v", received, &key.Event)
	}
}

func TestOnMessagePanicBecomesError(t *testing.T) {
	host := newTypedDispatchHost()
	host.OnMessage(func(event *Key) { panic("typed boom") })
	err := host.DispatchMessage(NewKey("a", nil))
	if err == nil || !strings.Contains(err.Error(), "typed boom") {
		t.Fatalf("err = %v, want panic converted to error", err)
	}
	// The default handler must not run after a failing handler.
	if got := host.snapshot(); len(got) != 0 {
		t.Fatalf("default handler ran after panic: %v", got)
	}
}

func TestOnMessagePreventDefaultSkipsDefaultHandlers(t *testing.T) {
	host := newTypedDispatchHost()
	host.OnMessage(func(event *Key) {
		host.add("typed")
		event.PreventDefault()
	})
	if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"typed"}) {
		t.Fatalf("calls = %v, want only registered handler", got)
	}
}

func TestOnMessageConcurrentRegistration(t *testing.T) {
	host := newTypedDispatchHost()
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := 0; index < 20; index++ {
				unsubscribe := host.OnMessage(func(event *Key) {})
				if index%2 == 0 {
					unsubscribe()
				}
			}
		}()
	}
	wg.Wait()
	if got := host.registeredHandlerCount(); got != 80 {
		t.Fatalf("registered handler count = %d, want 80", got)
	}
	if err := host.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
}

// ---------------------------------------------------------------------------
// OnSelector / OnSelectorTarget
// ---------------------------------------------------------------------------

type selectorHost struct {
	MessagePump
	mu    sync.Mutex
	calls []string
}

func newSelectorHost() *selectorHost {
	host := &selectorHost{}
	host.Init(host, nil)
	return host
}

func (h *selectorHost) add(call string) {
	h.mu.Lock()
	h.calls = append(h.calls, call)
	h.mu.Unlock()
}

func (h *selectorHost) snapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.calls...)
}

func TestOnSelectorMatching(t *testing.T) {
	ok := NewButton("OK", WithID("ok"))
	cancel := NewButton("Cancel", WithID("cancel"), WithClasses("exit cancel"))
	quit := NewButton("Quit", WithID("quit"), WithClasses("exit quit"))

	cases := []struct {
		name     string
		selector string
		button   *Button
		want     bool
	}{
		{"id match", "#ok", ok, true},
		{"id miss", "#ok", cancel, false},
		{"class match", ".exit", cancel, true},
		{"class miss", ".exit", ok, false},
		{"compound class match", ".exit.quit", quit, true},
		{"compound class miss", ".exit.quit", cancel, false},
		{"type match", "Button", ok, true},
		{"universal match", "*", cancel, true},
		{"selector list match", ".exit, #ok", ok, true},
		{"selector list miss", ".exit, #ok", cancel, true},
		{"no match", "#missing", quit, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host := newSelectorHost()
			_, err := host.OnSelector(tc.selector, func(message *ButtonPressed) {
				host.add("matched")
			})
			if err != nil {
				t.Fatalf("OnSelector(%q): %v", tc.selector, err)
			}
			if err := host.DispatchMessage(NewButtonPressed(tc.button)); err != nil {
				t.Fatalf("DispatchMessage: %v", err)
			}
			got := len(host.snapshot()) == 1
			if got != tc.want {
				t.Fatalf("selector %q on %s: matched=%v, want %v", tc.selector, tc.button.ID(), got, tc.want)
			}
		})
	}
}

func TestOnSelectorMultipleHandlersAndUnsubscribe(t *testing.T) {
	ok := NewButton("OK", WithID("ok"))
	other := NewButton("Other", WithID("other"))
	host := newSelectorHost()

	first, err := host.OnSelector("#ok", func(message *ButtonPressed) { host.add("first") })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.OnSelector(".exit, #ok", func(message *ButtonPressed) { host.add("second") }); err != nil {
		t.Fatal(err)
	}
	if _, err := host.OnSelector("#ok", func(message *ButtonPressed) { host.add("third") }); err != nil {
		t.Fatal(err)
	}
	if err := host.DispatchMessage(NewButtonPressed(ok)); err != nil {
		t.Fatal(err)
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"first", "second", "third"}) {
		t.Fatalf("calls = %v, want registration order", got)
	}
	first()
	host.calls = nil
	if err := host.DispatchMessage(NewButtonPressed(ok)); err != nil {
		t.Fatal(err)
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"second", "third"}) {
		t.Fatalf("calls after unsubscribe = %v", got)
	}
	if err := host.DispatchMessage(NewButtonPressed(other)); err != nil {
		t.Fatal(err)
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"second", "third"}) {
		t.Fatalf("non-matching control calls = %v", got)
	}
}

func TestOnSelectorErrors(t *testing.T) {
	host := newSelectorHost()

	if _, err := host.OnSelector("@", func(message *ButtonPressed) {}); err == nil {
		t.Fatal("invalid selector should fail")
	} else {
		var decoratorError *OnDecoratorError
		if !errors.As(err, &decoratorError) {
			t.Fatalf("error type = %T, want *OnDecoratorError", err)
		}
	}
	if _, err := host.OnSelector[*ButtonPressed]("*", nil); err == nil {
		t.Fatal("nil selector handler should fail")
	}
	var nilPump *MessagePump
	if _, err := nilPump.OnSelector("*", func(message *ButtonPressed) {}); err == nil {
		t.Fatal("nil pump should fail")
	}

	// A control that is not a widget raises OnNoWidget at dispatch time.
	_, err := host.OnSelector("*", func(message *typedBadControl) {})
	if err != nil {
		t.Fatalf("OnSelector: %v", err)
	}
	err = host.DispatchMessage(&typedBadControl{})
	var noWidget *OnNoWidget
	if !errors.As(err, &noWidget) {
		t.Fatalf("non-widget control error = %v, want *OnNoWidget", err)
	}

	// A nil control does not match.
	nilControlHost := newSelectorHost()
	if _, err := nilControlHost.OnSelector("*", func(message *typedNilControl) { t.Error("nil control matched") }); err != nil {
		t.Fatal(err)
	}
	if err := nilControlHost.DispatchMessage(&typedNilControl{}); err != nil {
		t.Fatalf("DispatchMessage(nil control): %v", err)
	}
}

type typedBadControl struct {
	Message
}

func (m *typedBadControl) Control() any { return "not a widget" }

type typedNilControl struct {
	Message
}

func TestOnSelectorRequiresSender(t *testing.T) {
	host := newSelectorHost()
	calls := 0
	if _, err := host.OnSelector("*", func(message *ButtonPressed) { calls++ }); err != nil {
		t.Fatal(err)
	}
	message := NewButtonPressed(NewButton("OK", WithID("ok")))
	message.SetSender(nil)
	EnsureMessageInitialized(message)
	if err := host.onMessage(message); err != nil {
		t.Fatalf("onMessage: %v", err)
	}
	if calls != 0 {
		t.Fatalf("selector handler called without a sender: calls=%d", calls)
	}
	// With a sender (set by DispatchMessage) it matches.
	if err := host.DispatchMessage(message); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("selector handler calls = %d, want 1", calls)
	}
}

type typedPaneMessage struct {
	Message
	Pane *Button
}

func TestOnSelectorTarget(t *testing.T) {
	left := NewButton("Left", WithID("left"))
	right := NewButton("Right", WithID("right"))
	host := newSelectorHost()

	_, selectorErr := host.OnSelectorTarget("#left", func(message *typedPaneMessage) any {
		return message.Pane
	}, func(message *typedPaneMessage) {
		host.add("left")
	})
	if selectorErr != nil {
		t.Fatal(selectorErr)
	}
	_, selectorErr = host.OnSelectorTarget(".missing", func(message *typedPaneMessage) any {
		return message.Pane
	}, func(message *typedPaneMessage) {
		host.add("missing")
	})
	if selectorErr != nil {
		t.Fatal(selectorErr)
	}

	if err := host.DispatchMessage(&typedPaneMessage{Pane: left}); err != nil {
		t.Fatal(err)
	}
	if err := host.DispatchMessage(&typedPaneMessage{Pane: right}); err != nil {
		t.Fatal(err)
	}
	if got := host.snapshot(); !reflect.DeepEqual(got, []string{"left"}) {
		t.Fatalf("target selector calls = %v, want [left]", got)
	}

	// A target returning a non-widget raises OnNoWidget.
	badHost := newSelectorHost()
	if _, selectorErr := badHost.OnSelectorTarget("*", func(message *typedPaneMessage) any {
		return 42
	}, func(message *typedPaneMessage) {}); selectorErr != nil {
		t.Fatal(selectorErr)
	}
	err := badHost.DispatchMessage(&typedPaneMessage{Pane: left})
	var noWidget *OnNoWidget
	if !errors.As(err, &noWidget) {
		t.Fatalf("non-widget target error = %v, want *OnNoWidget", err)
	}
}

// ---------------------------------------------------------------------------
// Built-in typed handler variants
// ---------------------------------------------------------------------------

type mountNoArgHost struct {
	MessagePump
	calls int
}

func (h *mountNoArgHost) OnMount() { h.calls++ }

type mountItemHost struct {
	MessagePump
	item MessageItem
}

func (h *mountItemHost) OnMount(event MessageItem) { h.item = event }

type mountErrorHost struct {
	MessagePump
	err error
}

func (h *mountErrorHost) OnMount(event *Mount) error { return h.err }

type unmountItemErrorHost struct {
	MessagePump
	calls int
}

func (h *unmountItemErrorHost) OnUnmount(event MessageItem) error {
	h.calls++
	return nil
}

func TestBuiltinHandlerVariants(t *testing.T) {
	t.Run("no-argument handler", func(t *testing.T) {
		host := &mountNoArgHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewMount()); err != nil {
			t.Fatal(err)
		}
		if host.calls != 1 {
			t.Fatalf("calls = %d, want 1", host.calls)
		}
	})
	t.Run("MessageItem handler", func(t *testing.T) {
		host := &mountItemHost{}
		host.Init(host, nil)
		mount := NewMount()
		if err := host.DispatchMessage(mount); err != nil {
			t.Fatal(err)
		}
		if host.item != MessageItem(mount) {
			t.Fatalf("handler got %v, want original message", host.item)
		}
	})
	t.Run("error handler", func(t *testing.T) {
		boom := errors.New("mount failed")
		host := &mountErrorHost{err: boom}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewMount()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
	})
	t.Run("MessageItem error handler", func(t *testing.T) {
		host := &unmountItemErrorHost{}
		host.Init(host, nil)
		if err := host.DispatchMessage(NewUnmount()); err != nil {
			t.Fatal(err)
		}
		if host.calls != 1 {
			t.Fatalf("calls = %d, want 1", host.calls)
		}
	})
}

type typedEventHandlerHost struct {
	MessagePump
	got *Event
}

// OnEvent(*Event) receives the embedded event base; returning without calling
// the base hook swallows the event. To dispatch the original message, override
// OnEvent(MessageItem) instead.
func (h *typedEventHandlerHost) OnEvent(event *Event) error {
	h.got = event
	return nil
}

func TestTypedEventHook(t *testing.T) {
	host := &typedEventHandlerHost{}
	host.Init(host, nil)
	key := NewKey("z", nil)
	if err := host.DispatchMessage(key); err != nil {
		t.Fatal(err)
	}
	if host.got != &key.Event {
		t.Fatalf("hook got %v, want embedded *Event %v", host.got, &key.Event)
	}
}

type handlerDeclChainBase struct {
	MessagePump
	mu    sync.Mutex
	calls []string
}

func (b *handlerDeclChainBase) add(call string) {
	b.mu.Lock()
	b.calls = append(b.calls, call)
	b.mu.Unlock()
}

func (b *handlerDeclChainBase) OnKey(event *Key) { b.add("base") }

type handlerDeclChainChild struct {
	handlerDeclChainBase
}

func (c *handlerDeclChainChild) OnKey(event *Key) { c.add("child") }

type handlerDeclChainPlain struct {
	handlerDeclChainBase
}

func TestTypedHandlerChainDoesNotDuplicatePromotedMethods(t *testing.T) {
	child := &handlerDeclChainChild{}
	child.Init(child, nil)
	if err := child.DispatchMessage(NewKey("a", nil)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(child.calls, []string{"child", "base"}) {
		t.Fatalf("child calls = %v, want [child base]", child.calls)
	}

	plain := &handlerDeclChainPlain{}
	plain.Init(plain, nil)
	if err := plain.DispatchMessage(NewKey("b", nil)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plain.calls, []string{"base"}) {
		t.Fatalf("plain calls = %v, want [base]", plain.calls)
	}
}

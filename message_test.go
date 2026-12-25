package textual

import (
	"reflect"
	"testing"
	"unicode"

	txgeom "github.com/chhongzh/go-textualize/geometry"
)

func TestMessageCamelToSnake(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"MouseDown", "mouse_down"},
		{"MouseScrollDown", "mouse_scroll_down"},
		{"TerminalSupportsSynchronizedOutput", "terminal_supports_synchronized_output"},
		{"InBandWindowResize", "in_band_window_resize"},
		{"CSSParser", "cssparser"},
		{"HTTPServer", "httpserver"},
		{"DocHttpRequest", "doc_http_request"},
		{"F1", "f1"},
		{"Load", "load"},
		{"TextSelected", "text_selected"},
		{"Key", "key"},
		{"Action", "action"},
		{"DeliveryComplete", "delivery_complete"},
		{"AppFocus", "app_focus"},
		{"ScreenResume", "screen_resume"},
	}
	for _, test := range tests {
		if got := messageCamelToSnake(test.in); got != test.want {
			t.Errorf("messageCamelToSnake(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestKeyToIdentifier(t *testing.T) {
	// Expected values were generated with textual.events._key_to_identifier.
	tests := []struct {
		key  string
		want string
	}{
		{"a", "a"},
		{"A", "upper_a"},
		{"ctrl+a", "ctrl_a"},
		{"ctrl+A", "ctrl_upper_a"},
		{"shift+tab", "shift_tab"},
		{"ctrl+shift+left", "ctrl_shift_left"},
		{"escape", "escape"},
		{"f1", "f1"},
		{"ctrl+@", "ctrl_@"},
		{"shift+A", "shift_upper_a"},
		{"alt+1", "alt_1"},
		{"ctrl+tab", "ctrl_tab"},
		{"É", "upper_é"},
		{"ctrl+É", "ctrl_upper_é"},
		{"ǅ", "ǆ"},
		{"Ⅳ", "upper_ⅳ"},
		{"1", "1"},
		{"space", "space"},
		{"ctrl+left_square_bracket", "ctrl_left_square_bracket"},
	}
	for _, test := range tests {
		if got := keyToIdentifier(test.key); got != test.want {
			t.Errorf("keyToIdentifier(%q) = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestMessageIsUpperMatchesPython(t *testing.T) {
	tests := []struct {
		r    rune
		want bool
	}{
		{'A', true},
		{'É', true},
		{'Ⅳ', true}, // Other_Uppercase
		{'a', false},
		{'1', false},
		{'ǅ', false}, // titlecase is not upper in Python
		{'ǆ', false},
		{' ', false},
	}
	for _, test := range tests {
		if got := messageIsUpper(test.r); got != test.want {
			t.Errorf("messageIsUpper(%U) = %t, want %t", test.r, got, test.want)
		}
		if got := unicode.IsUpper(test.r) || unicode.Is(unicode.Other_Uppercase, test.r); got != test.want {
			t.Fatalf("unexpected unicode package result for %U", test.r)
		}
	}
}

func TestMessageMetadataFromConstructors(t *testing.T) {
	tests := []struct {
		name         string
		message      MessageItem
		handler      string
		bubble       bool
		verbose      bool
		noDispatch   bool
		isEvent      bool
		isInputEvent bool
		isMouseEvent bool
	}{
		{"Event", NewEvent(), "on_event", true, false, false, true, false, false},
		{"Callback", NewCallback(func() error { return nil }), "on_callback", false, true, false, true, false, false},
		{"CursorPosition", NewCursorPosition(1, 2), "on_cursor_position", false, false, false, true, false, false},
		{"Load", NewLoad(), "on_load", false, false, false, true, false, false},
		{"Idle", NewIdle(), "on_idle", false, false, false, true, false, false},
		{"Action", NewAction("foo"), "on_action", true, false, false, true, false, false},
		{"Resize", ResizeFromDimensions(txgeom.Size{Width: 80, Height: 24}, nil), "on_resize", false, false, false, true, false, false},
		{"Compose", NewCompose(), "on_compose", false, true, false, true, false, false},
		{"Mount", NewMount(), "on_mount", false, false, false, true, false, false},
		{"Unmount", NewUnmount(), "on_unmount", false, false, false, true, false, false},
		{"Show", NewShow(), "on_show", false, false, false, true, false, false},
		{"Hide", NewHide(), "on_hide", false, false, false, true, false, false},
		{"Ready", NewReady(), "on_ready", false, false, false, true, false, false},
		{"MouseCapture", NewMouseCapture(txgeom.Offset{}), "on_mouse_capture", false, false, false, true, false, false},
		{"MouseRelease", NewMouseRelease(txgeom.Offset{}), "on_mouse_release", false, false, false, true, false, false},
		{"InputEvent", NewInputEvent(), "on_input_event", true, false, false, true, true, false},
		{"Key", NewKey("a", nil), "on_key", true, false, false, true, true, false},
		{"MouseEvent", NewMouseEvent(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_event", true, false, false, true, true, true},
		{"MouseMove", NewMouseMove(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_move", true, true, false, true, true, true},
		{"MouseDown", NewMouseDown(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_down", true, true, false, true, true, true},
		{"MouseUp", NewMouseUp(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_up", true, true, false, true, true, true},
		{"MouseScrollDown", NewMouseScrollDown(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_scroll_down", true, true, false, true, true, true},
		{"MouseScrollUp", NewMouseScrollUp(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_scroll_up", true, true, false, true, true, true},
		{"MouseScrollRight", NewMouseScrollRight(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_scroll_right", true, true, false, true, true, true},
		{"MouseScrollLeft", NewMouseScrollLeft(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_mouse_scroll_left", true, true, false, true, true, true},
		{"Click", NewClick(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil), "on_click", true, false, false, true, true, true},
		{"Enter", NewEnter(nil), "on_enter", true, true, false, true, false, false},
		{"Leave", NewLeave(nil), "on_leave", true, true, false, true, false, false},
		{"Focus", NewFocus(), "on_focus", false, false, false, true, false, false},
		{"Blur", NewBlur(), "on_blur", false, false, false, true, false, false},
		{"AppFocus", NewAppFocus(), "on_app_focus", false, false, false, true, false, false},
		{"AppBlur", NewAppBlur(), "on_app_blur", false, false, false, true, false, false},
		{"DescendantFocus", NewDescendantFocus(nil), "on_descendant_focus", true, true, false, true, false, false},
		{"DescendantBlur", NewDescendantBlur(nil), "on_descendant_blur", true, true, false, true, false, false},
		{"Paste", NewPaste("hi"), "on_paste", true, false, false, true, false, false},
		{"ScreenResume", NewScreenResume(), "on_screen_resume", false, false, false, true, false, false},
		{"ScreenSuspend", NewScreenSuspend(), "on_screen_suspend", false, false, false, true, false, false},
		{"Print", NewPrint("hi"), "on_print", false, false, false, true, false, false},
		{"DeliveryComplete", NewDeliveryComplete("k", nil, nil), "on_delivery_complete", false, false, false, true, false, false},
		{"DeliveryFailed", NewDeliveryFailed("k", nil, nil), "on_delivery_failed", false, false, false, true, false, false},
		{"TextSelected", NewTextSelected(), "on_text_selected", true, false, false, true, false, false},
		{"TerminalSupportsSynchronizedOutput", NewTerminalSupportsSynchronizedOutput(), "on_terminal_supports_synchronized_output", true, false, false, false, false, false},
		{"InBandWindowResize", InBandWindowResizeFromSettingParameter(1), "on_in_band_window_resize", true, false, false, false, false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			msg := test.message
			if msg == nil {
				t.Fatal("constructor returned nil")
			}
			if got := msg.HandlerName(); got != test.handler {
				t.Errorf("HandlerName() = %q, want %q", got, test.handler)
			}
			if got := msg.Bubble(); got != test.bubble {
				t.Errorf("Bubble() = %t, want %t", got, test.bubble)
			}
			if got := msg.Verbose(); got != test.verbose {
				t.Errorf("Verbose() = %t, want %t", got, test.verbose)
			}
			if got := msg.NoDispatch(); got != test.noDispatch {
				t.Errorf("NoDispatch() = %t, want %t", got, test.noDispatch)
			}
			if got := msg.IsEvent(); got != test.isEvent {
				t.Errorf("IsEvent() = %t, want %t", got, test.isEvent)
			}
			if got := msg.IsInputEvent(); got != test.isInputEvent {
				t.Errorf("IsInputEvent() = %t, want %t", got, test.isInputEvent)
			}
			if got := msg.IsMouseEvent(); got != test.isMouseEvent {
				t.Errorf("IsMouseEvent() = %t, want %t", got, test.isMouseEvent)
			}
			if msg.MessageBase() == nil {
				t.Fatal("MessageBase() = nil")
			}
			if msg.MessageBase().Time <= 0 {
				t.Errorf("Time = %v, want positive", msg.MessageBase().Time)
			}
		})
	}
}

func TestEnsureMessageInitializedForLiterals(t *testing.T) {
	// Literals do not run a constructor; PostMessage/DispatchMessage call
	// EnsureMessageInitialized automatically.
	compose := &Compose{}
	if compose.HandlerName() != "on_message" {
		// Before initialization the embedded Message has no type information.
		t.Logf("uninitialized literal HandlerName = %q", compose.HandlerName())
	}
	EnsureMessageInitialized(compose)
	if compose.HandlerName() != "on_compose" {
		t.Errorf("initialized HandlerName = %q, want on_compose", compose.HandlerName())
	}
	if compose.Bubble() || !compose.Verbose() {
		t.Errorf("initialized Compose flags: bubble=%t verbose=%t", compose.Bubble(), compose.Verbose())
	}
	if compose.Time <= 0 {
		t.Errorf("initialized Time = %v", compose.Time)
	}
	// A literal MouseDown built by copying an initialized MouseEvent is
	// re-tagged when initialized.
	base := NewMouseEvent(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil)
	down := &MouseDown{MouseEvent: *base}
	if got := down.HandlerName(); got != "on_mouse_event" {
		t.Logf("copied literal HandlerName before init = %q", got)
	}
	EnsureMessageInitialized(down)
	if got := down.HandlerName(); got != "on_mouse_down" {
		t.Errorf("MouseDown HandlerName = %q, want on_mouse_down", got)
	}
	if !down.Verbose() {
		t.Error("MouseDown should be verbose")
	}
}

type customMessage struct {
	Message
	Value int
}

type customEvent struct {
	Event
	Value int
}

func TestInitMessageOptions(t *testing.T) {
	baseTime := GetTime
	defer func() { GetTime = baseTime }()
	GetTime = func() float64 { return 123.5 }

	message := &customMessage{Value: 7}
	InitMessage(message, MessageWithBubble(false), MessageWithVerbose(true), MessageWithNoDispatch(true), MessageWithNamespace("worker"))
	if got := message.HandlerName(); got != "on_worker_custom_message" {
		t.Errorf("HandlerName = %q, want on_worker_custom_message", got)
	}
	if message.Bubble() || !message.Verbose() || !message.NoDispatch() {
		t.Errorf("flags: bubble=%t verbose=%t noDispatch=%t", message.Bubble(), message.Verbose(), message.NoDispatch())
	}
	if message.Namespace() != "worker" {
		t.Errorf("Namespace = %q", message.Namespace())
	}
	if message.Time != 123.5 {
		t.Errorf("Time = %v, want 123.5", message.Time)
	}

	named := &customMessage{}
	InitMessage(named, MessageWithName("special"))
	if got := named.HandlerName(); got != "on_special" {
		t.Errorf("Name option HandlerName = %q, want on_special", got)
	}

	full := &customMessage{}
	InitMessage(full, MessageWithHandlerName("on_custom_name"))
	if got := full.HandlerName(); got != "on_custom_name" {
		t.Errorf("HandlerName option = %q", got)
	}

	prefixed := &customMessage{}
	InitMessage(prefixed, MessageWithHandlerName("custom_name"))
	if got := prefixed.HandlerName(); got != "on_custom_name" {
		t.Errorf("HandlerName without prefix = %q", got)
	}

	match := &customMessage{}
	InitMessage(match, MessageWithAllowSelectorMatch("control", "widget"))
	if got := match.AllowSelectorMatch(); !reflect.DeepEqual(got, []string{"control", "widget"}) {
		t.Errorf("AllowSelectorMatch = %v", got)
	}

	sender := NewMessagePump(nil)
	message.SetSender(sender)
	if message.Sender() != sender {
		t.Error("Sender did not round-trip")
	}
}

type registeredMessage struct {
	Message
}

type registeredDerived struct {
	registeredMessage
}

func TestRegisterMessageMetaAndDerivedTypes(t *testing.T) {
	RegisterMessageMeta((*registeredMessage)(nil), MessageMeta{
		Bubble:             false,
		Verbose:            true,
		NoDispatch:         true,
		Namespace:          "my_ns",
		AllowSelectorMatch: []string{"widget"},
	})
	message := &registeredMessage{}
	EnsureMessageInitialized(message)
	if got := message.HandlerName(); got != "on_my_ns_registered_message" {
		t.Errorf("registered HandlerName = %q", got)
	}
	if message.Bubble() || !message.Verbose() || !message.NoDispatch() {
		t.Errorf("registered flags wrong: bubble=%t verbose=%t noDispatch=%t", message.Bubble(), message.Verbose(), message.NoDispatch())
	}
	if got := message.AllowSelectorMatch(); !reflect.DeepEqual(got, []string{"widget"}) {
		t.Errorf("AllowSelectorMatch = %v", got)
	}
	// MetaFor accepts values, pointers and types.
	meta := MessageMetaFor(message)
	if meta.HandlerName != "on_my_ns_registered_message" || meta.Bubble {
		t.Errorf("MessageMetaFor(value) = %+v", meta)
	}
	if meta := MessageMetaFor((*registeredMessage)(nil)); meta.HandlerName != "on_my_ns_registered_message" {
		t.Errorf("MessageMetaFor(pointer) = %+v", meta)
	}
	if meta := MessageMetaFor(reflect.TypeOf(registeredMessage{})); meta.HandlerName != "on_my_ns_registered_message" {
		t.Errorf("MessageMetaFor(type) = %+v", meta)
	}
	if meta := MessageMetaFor("not a message"); meta.HandlerName != "on_string" {
		t.Errorf("MessageMetaFor(string) = %+v", meta)
	}

	// Go embedding approximates a Python subclass. Like Python's
	// __init_subclass__ defaults, an unregistered derived type resets
	// bubble/verbose/no_dispatch to their defaults and derives a new handler
	// name from its own type.
	derived := &registeredDerived{}
	EnsureMessageInitialized(derived)
	if got := derived.HandlerName(); got != "on_registered_derived" {
		t.Errorf("derived HandlerName = %q, want on_registered_derived", got)
	}
	if !derived.Bubble() || derived.Verbose() || derived.NoDispatch() {
		t.Errorf("derived flags: bubble=%t verbose=%t noDispatch=%t", derived.Bubble(), derived.Verbose(), derived.NoDispatch())
	}
}

func TestMessageNamespaceAndInheritanceNaming(t *testing.T) {
	// Mirrors tests/test_message_handling.py: inherited messages get their
	// correct namespaces.
	type baseFired struct {
		Message
	}
	type leftFired struct {
		baseFired
	}
	type rightFired struct {
		baseFired
	}
	left := &leftFired{}
	right := &rightFired{}
	EnsureMessageInitialized(left)
	EnsureMessageInitialized(right)
	if got := left.HandlerName(); got != "on_left_fired" {
		t.Errorf("left HandlerName = %q", got)
	}
	if got := right.HandlerName(); got != "on_right_fired" {
		t.Errorf("right HandlerName = %q", got)
	}
	// Explicit namespaces use the raw namespace (Python behaviour).
	explicit := &customMessage{}
	InitMessage(explicit, MessageWithNamespace("Left"))
	if got := explicit.HandlerName(); got != "on_Left_custom_message" {
		t.Errorf("explicit namespace HandlerName = %q", got)
	}
}

func TestMessageEmbeds(t *testing.T) {
	key := NewKey("a", nil)
	down := NewMouseDown(nil, 1, 1, 0, 0, 1, false, false, false, nil, nil, nil)
	event := &customEvent{}
	EnsureMessageInitialized(event)

	if !MessageEmbeds(key, (*Key)(nil)) {
		t.Error("Key should embed Key")
	}
	if !MessageEmbeds(key, (*InputEvent)(nil)) {
		t.Error("Key should embed InputEvent")
	}
	if !MessageEmbeds(key, (*Event)(nil)) {
		t.Error("Key should embed Event")
	}
	if !MessageEmbeds(key, (*Message)(nil)) {
		t.Error("Key should embed Message")
	}
	if MessageEmbeds(key, (*MouseEvent)(nil)) {
		t.Error("Key should not embed MouseEvent")
	}
	if MessageEmbeds(key, (*Click)(nil)) {
		t.Error("Key should not embed Click")
	}
	if !MessageEmbeds(down, (*MouseEvent)(nil)) || !MessageEmbeds(down, (*InputEvent)(nil)) {
		t.Error("MouseDown should embed MouseEvent/InputEvent")
	}
	if !MessageEmbeds(down, (*MouseDown)(nil)) {
		t.Error("MouseDown should match itself")
	}
	if !MessageEmbeds(event, (*customEvent)(nil)) || !MessageEmbeds(event, (*Event)(nil)) {
		t.Error("customEvent should embed Event")
	}
	if MessageEmbeds(nil, (*Key)(nil)) {
		t.Error("nil message should not match")
	}
	if MessageEmbeds(key, nil) {
		t.Error("nil target should not match")
	}
	// Accepts values and reflect.Type as targets.
	if !MessageEmbeds(key, Key{}) || !MessageEmbeds(key, reflect.TypeOf(Key{})) {
		t.Error("MessageEmbeds should accept value/type targets")
	}
}

func TestMessageFlagsAndForwarding(t *testing.T) {
	key := NewKey("a", nil)
	if key.IsForwarded() {
		t.Error("new message should not be forwarded")
	}
	key.SetForwarded()
	if !key.IsForwarded() {
		t.Error("SetForwarded did not set flag")
	}

	got := key.PreventDefault()
	if got != MessageItem(key) {
		t.Errorf("PreventDefault returned %T, want the original message", got)
	}
	if !key.PreventedDefault() {
		t.Error("PreventDefault should set flag")
	}
	key.PreventDefault(false)
	if key.PreventedDefault() {
		t.Error("PreventDefault(false) should clear flag")
	}

	if got := key.Stop(); got != MessageItem(key) {
		t.Errorf("Stop returned %T, want original", got)
	}
	if !key.Stopped() {
		t.Error("Stop should set flag")
	}
	key.Stop(false)
	if key.Stopped() {
		t.Error("Stop(false) should clear flag")
	}

	if key.CanReplace(NewKey("b", nil)) {
		t.Error("Message.CanReplace default should be false")
	}
	if key.Control() != nil {
		t.Error("default Control should be nil")
	}
	if key.Namespace() != "" {
		t.Error("default Namespace should be empty")
	}
	if key.AllowSelectorMatch() != nil {
		t.Error("default AllowSelectorMatch should be empty")
	}

	// PreventedTypes returns a copy.
	key.MessageBase().addPreventedTypes(reflect.TypeOf((*Key)(nil)))
	types := key.PreventedTypes()
	if len(types) != 1 || types[0] != reflect.TypeOf((*Key)(nil)) {
		t.Errorf("PreventedTypes = %v", types)
	}
	types[0] = nil
	if got := key.PreventedTypes(); got[0] == nil {
		t.Error("PreventedTypes did not return a copy")
	}
}

func TestMessageTypeOf(t *testing.T) {
	key := NewKey("a", nil)
	keyType := reflect.TypeOf((*Key)(nil))
	tests := []struct {
		name string
		in   any
		want reflect.Type
	}{
		{"pointer", key, keyType},
		{"value", Key{}, keyType},
		{"typed nil", (*Key)(nil), keyType},
		{"reflect type", reflect.TypeOf(Key{}), keyType},
		{"reflect pointer type", keyType, keyType},
		{"nil", nil, nil},
	}
	for _, test := range tests {
		if got := MessageTypeOf(test.in); got != test.want {
			t.Errorf("%s: MessageTypeOf = %v, want %v", test.name, got, test.want)
		}
	}
	if got := normalizeMessageType(nil); got != nil {
		t.Errorf("normalizeMessageType(nil) = %v", got)
	}
	if got := normalizeMessageTypes([]any{key, nil, reflect.TypeOf(Key{})}); !reflect.DeepEqual(got, []reflect.Type{keyType, keyType}) {
		t.Errorf("normalizeMessageTypes = %v", got)
	}
}

func TestMessageMethodsOnCustomValueTypes(t *testing.T) {
	value := customMessage{Value: 42}
	if value.Value != 42 {
		t.Fatal("sanity")
	}
	message := &value
	EnsureMessageInitialized(message)
	if message.Control() != nil {
		t.Error("custom Control should be nil")
	}
	if message.Bubble() != true {
		t.Error("default custom bubble should be true")
	}
}

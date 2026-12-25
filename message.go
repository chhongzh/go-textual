package textual

// message.go is a Go port of textual/message.py.
//
// The Python implementation uses a class hierarchy with class variables
// (`bubble`, `verbose`, `no_dispatch`, `namespace`, `handler_name`) that are
// populated by `Message.__init_subclass__` whenever a subclass is created.
//
// Go has no metaclasses, so the class-level metadata is modelled with two
// complementary mechanisms:
//
//   - Built-in message and event types are registered in the package-level
//     metadata table (see `RegisterMessageMeta` and the `init` function in
//     events.go). A message's metadata is resolved lazily from its dynamic type
//     when it is first inspected, posted, or dispatched.
//   - Message types that define their own `__init__` may call `InitMessage` to
//     attach instance metadata (using the `MessageWith*` functional options).
//
// A message embeds `Message` (directly, or through `Event`/`InputEvent`) and
// therefore implements `MessageItem`. Handlers are methods named after the
// Python handler name: `on_key` -> `OnKey`, `on_mouse_down` -> `OnMouseDown`.
// See message_pump.go for the dispatch algorithm.

import (
	"reflect"
	"strings"
	"sync"
	"unicode"
)

// MessageMeta describes the class-level attributes of a message type
// (Python's `Message.__init_subclass__` keyword arguments).
type MessageMeta struct {
	// Bubble indicates that the message will bubble to its parent.
	Bubble bool
	// Verbose indicates that the message is verbose (excluded from the console).
	Verbose bool
	// NoDispatch indicates that the message may not be handled by client code.
	NoDispatch bool
	// Namespace disambiguates messages (e.g. "worker" produces
	// "on_worker_state_changed").
	Namespace string
	// Name optionally overrides the handler suffix, e.g. "custom" produces
	// "on_custom".
	Name string
	// HandlerName optionally overrides the full handler name, e.g.
	// "on_custom" or "custom" (the "on_" prefix is added when missing).
	HandlerName string
	// AllowSelectorMatch lists additional attributes usable with the `on`
	// decorator (Python's ALLOW_SELECTOR_MATCH).
	AllowSelectorMatch []string
}

var (
	messageMetaMu    sync.RWMutex
	messageMetaTable = map[string]MessageMeta{}
)

// MessageTypeOf returns the canonical reflect.Type used to identify a message
// class: always a pointer type (messages are used through pointers).
func MessageTypeOf(message any) reflect.Type {
	switch value := message.(type) {
	case nil:
		return nil
	case reflect.Type:
		return canonicalMessageType(value)
	}
	messageType := reflect.TypeOf(message)
	return canonicalMessageType(messageType)
}

func canonicalMessageType(messageType reflect.Type) reflect.Type {
	if messageType == nil {
		return nil
	}
	if messageType.Kind() != reflect.Pointer {
		return reflect.PointerTo(messageType)
	}
	return messageType
}

// RegisterMessageMeta registers class-level metadata for a message type.
//
// messageType may be a message value, a pointer to one, or a reflect.Type. As
// in Python, the zero value of MessageMeta has Bubble false; use InitMessage
// if you want the Python defaults plus selective overrides.
func RegisterMessageMeta(messageType any, meta MessageMeta) {
	messageTypeValue := MessageTypeOf(messageType)
	if messageTypeValue == nil {
		return
	}
	key := messageTypeKey(messageTypeValue)
	meta.HandlerName = resolvedHandlerName(meta, messageTypeName(messageTypeValue))
	if meta.AllowSelectorMatch != nil {
		meta.AllowSelectorMatch = append([]string(nil), meta.AllowSelectorMatch...)
	}
	messageMetaMu.Lock()
	messageMetaTable[key] = meta
	messageMetaMu.Unlock()
}

// MessageMetaFor returns the resolved class-level metadata for a message value
// or type.
func MessageMetaFor(message any) MessageMeta {
	var messageType reflect.Type
	switch value := message.(type) {
	case reflect.Type:
		messageType = canonicalMessageType(value)
	default:
		messageType = MessageTypeOf(message)
	}
	return resolveMessageMeta(messageType)
}

func resolveMessageMeta(messageType reflect.Type) MessageMeta {
	messageType = canonicalMessageType(messageType)
	if messageType == nil {
		return MessageMeta{HandlerName: "on_message"}
	}
	key := messageTypeKey(messageType)
	messageMetaMu.RLock()
	meta, ok := messageMetaTable[key]
	messageMetaMu.RUnlock()
	if !ok {
		meta, ok = builtinMessageMeta[key]
	}
	if !ok {
		// Defaults match Message.__init_subclass__ with no arguments.
		meta = MessageMeta{Bubble: true}
	}
	if meta.AllowSelectorMatch != nil {
		meta.AllowSelectorMatch = append([]string(nil), meta.AllowSelectorMatch...)
	}
	meta.HandlerName = resolvedHandlerName(meta, messageTypeName(messageType))
	return meta
}

// messageTypeKey returns a stable string key for a message type, combining
// its package path and name. It is used instead of reflect.Type keys so the
// metadata table never keeps message type descriptors alive.
func messageTypeKey(messageType reflect.Type) string {
	messageType = canonicalMessageType(messageType)
	if messageType == nil {
		return ""
	}
	base := messageType
	if base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	if name := base.Name(); name != "" {
		if pkg := base.PkgPath(); pkg != "" {
			return pkg + "." + name
		}
		return name
	}
	return base.String()
}

func messageTypeName(messageType reflect.Type) string {
	messageType = canonicalMessageType(messageType)
	if messageType == nil {
		return "Message"
	}
	base := messageType
	if base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	if name := base.Name(); name != "" {
		return name
	}
	return base.String()
}

// resolvedHandlerName computes the Python `handler_name` class attribute.
func resolvedHandlerName(meta MessageMeta, typeName string) string {
	if meta.HandlerName != "" {
		if strings.HasPrefix(meta.HandlerName, "on_") {
			return meta.HandlerName
		}
		return "on_" + meta.HandlerName
	}
	if meta.Name != "" {
		name := strings.TrimPrefix(meta.Name, "on_")
		return "on_" + name
	}
	if meta.Namespace != "" {
		// Python: name = f"{namespace}_{camel_to_snake(cls.__name__)}"
		return "on_" + meta.Namespace + "_" + messageCamelToSnake(typeName)
	}
	// Python: namespace = qualname parts; "_".join(camel_to_snake(part)).
	return "on_" + messageCamelToSnake(typeName)
}

// messageCamelToSnake is a port of textual.case.camel_to_snake.
func messageCamelToSnake(name string) string {
	var builder strings.Builder
	builder.Grow(len(name) + 4)
	runes := []rune(name)
	for index, r := range runes {
		if index > 0 {
			previous := runes[index-1]
			if previous >= 'a' && previous <= 'z' && r >= 'A' && r <= 'Z' {
				builder.WriteByte('_')
			}
		}
		builder.WriteRune(unicode.ToLower(r))
	}
	return builder.String()
}

// MessageOption configures instance metadata for a message passed to
// InitMessage.
type MessageOption func(*MessageMeta)

// MessageWithBubble sets the bubble flag (Python's `bubble=` keyword).
func MessageWithBubble(bubble bool) MessageOption {
	return func(meta *MessageMeta) { meta.Bubble = bubble }
}

// MessageWithVerbose sets the verbose flag (Python's `verbose=` keyword).
func MessageWithVerbose(verbose bool) MessageOption {
	return func(meta *MessageMeta) { meta.Verbose = verbose }
}

// MessageWithNoDispatch sets the no_dispatch flag (Python's `no_dispatch=`
// keyword).
func MessageWithNoDispatch(noDispatch bool) MessageOption {
	return func(meta *MessageMeta) { meta.NoDispatch = noDispatch }
}

// MessageWithNamespace sets the message namespace (Python's `namespace=`
// keyword).
func MessageWithNamespace(namespace string) MessageOption {
	return func(meta *MessageMeta) { meta.Namespace = namespace }
}

// MessageWithName sets the handler suffix, e.g. "custom" for "on_custom".
func MessageWithName(name string) MessageOption {
	return func(meta *MessageMeta) { meta.Name = name }
}

// MessageWithHandlerName sets the full handler name, e.g. "on_custom".
func MessageWithHandlerName(handlerName string) MessageOption {
	return func(meta *MessageMeta) { meta.HandlerName = handlerName }
}

// MessageWithAllowSelectorMatch sets the attributes usable with the `on`
// decorator.
func MessageWithAllowSelectorMatch(attributes ...string) MessageOption {
	return func(meta *MessageMeta) {
		meta.AllowSelectorMatch = append([]string(nil), attributes...)
	}
}

// MessageItem is implemented by every message and event.
//
// Embedding Message (directly or through Event) provides all of the required
// methods. Individual message types may override methods such as Control,
// CanReplace or HandlerName.
type MessageItem interface {
	// MessageBase returns the embedded Message state.
	MessageBase() *Message
	// HandlerName returns the default handler name, e.g. "on_key".
	HandlerName() string
	// Bubble reports whether the message bubbles to its parent.
	Bubble() bool
	// Verbose reports whether the message is verbose.
	Verbose() bool
	// NoDispatch reports whether the message is excluded from normal dispatch.
	NoDispatch() bool
	// Namespace returns the message namespace.
	Namespace() string
	// AllowSelectorMatch returns attributes usable with the `on` decorator.
	AllowSelectorMatch() []string
	// Control returns the widget (or node) associated with the message.
	Control() any
	// Sender returns the message pump that sent the message.
	Sender() *MessagePump
	// SetSender sets the sender and returns the embedded message.
	SetSender(sender *MessagePump) *Message
	// IsForwarded reports whether the message has been forwarded.
	IsForwarded() bool
	// SetForwarded marks the message as forwarded.
	SetForwarded()
	// CanReplace reports whether another message may supersede this one.
	CanReplace(other MessageItem) bool
	// PreventDefault suppresses default action handlers.
	PreventDefault(prevent ...bool) MessageItem
	// Stop stops propagation of the message to its parent.
	Stop(stop ...bool) MessageItem
	// IsEvent reports whether the message is an Event.
	IsEvent() bool
	// IsInputEvent reports whether the message is an InputEvent.
	IsInputEvent() bool
	// IsMouseEvent reports whether the message is a MouseEvent.
	IsMouseEvent() bool
	// PreventedTypes returns the message types that were prevented when the
	// message was posted.
	PreventedTypes() []reflect.Type
}

// Message is the base class for all messages (textual.message.Message).
type Message struct {
	// Time is the time the message was created (seconds from an arbitrary
	// monotonic epoch, matching Python's _time.get_time()).
	Time float64

	meta            *MessageMeta
	metaForType     reflect.Type
	customMeta      bool
	sender          *MessagePump
	self            MessageItem
	forwarded       bool
	noDefaultAction bool
	stopPropagation bool
	preventedTypes  map[reflect.Type]struct{}
	timeSet         bool
}

// messageNow returns the current monotonic time in fractional seconds (using
// textual._time.get_time, ported in time.go).
func messageNow() float64 {
	return GetTime()
}

// InitMessage initializes the embedded Message of item and resolves its
// class-level metadata from the dynamic type. Options override the defaults
// (the Go equivalent of `Message.__init_subclass__` keyword arguments).
func InitMessage(item MessageItem, options ...MessageOption) {
	if item == nil {
		return
	}
	base := item.MessageBase()
	if base == nil {
		return
	}
	messageType := MessageTypeOf(item)
	meta := resolveMessageMeta(messageType)
	originalHandlerName := meta.HandlerName
	originalName := meta.Name
	originalNamespace := meta.Namespace
	for _, option := range options {
		if option != nil {
			option(&meta)
		}
	}
	switch {
	case meta.HandlerName != originalHandlerName:
		meta.HandlerName = resolvedHandlerName(MessageMeta{HandlerName: meta.HandlerName}, messageTypeName(messageType))
	case meta.Name != originalName:
		meta.HandlerName = resolvedHandlerName(MessageMeta{Name: meta.Name}, messageTypeName(messageType))
	case meta.Namespace != originalNamespace:
		meta.HandlerName = resolvedHandlerName(MessageMeta{Namespace: meta.Namespace}, messageTypeName(messageType))
	}
	base.meta = &meta
	base.metaForType = messageType
	base.customMeta = len(options) > 0
	base.self = item
	if base.sender == nil {
		if active := currentActiveMessagePump(); active != nil {
			base.sender = active
		}
	}
	if !base.timeSet {
		base.Time = messageNow()
		base.timeSet = true
	}
}

// EnsureMessageInitialized ensures that item has resolved metadata and a
// timestamp. It is called automatically by dispatch and PostMessage, so it is
// only needed when inspecting a message built as a struct literal.
func EnsureMessageInitialized(item MessageItem) {
	ensureMessageMeta(item)
}

// ensureMessageMeta resolves metadata for item, taking care not to overwrite
// metadata copied from an embedded type (for example MouseEvent copied into a
// MouseDown literal) unless custom options were applied.
func ensureMessageMeta(item MessageItem) {
	if item == nil {
		return
	}
	base := item.MessageBase()
	if base == nil {
		return
	}
	messageType := MessageTypeOf(item)
	if base.meta != nil && base.customMeta && base.metaForType == messageType {
		if base.self == nil {
			base.self = item
		}
		if !base.timeSet {
			base.Time = messageNow()
			base.timeSet = true
		}
		return
	}
	if base.meta != nil && base.metaForType == messageType && base.self == item {
		if !base.timeSet {
			base.Time = messageNow()
			base.timeSet = true
		}
		return
	}
	meta := resolveMessageMeta(messageType)
	if base.customMeta && base.meta != nil && base.metaForType == messageType {
		// Keep custom values while refreshing the derived handler name.
		copied := *base.meta
		copied.HandlerName = resolveMessageMeta(messageType).HandlerName
		meta = copied
	}
	base.meta = &meta
	base.metaForType = messageType
	base.self = item
	if !base.timeSet {
		base.Time = messageNow()
		base.timeSet = true
	}
}

// MessageBase returns the embedded message state.
func (m *Message) MessageBase() *Message { return m }

// HandlerName returns the default message handler name (e.g. "on_key").
func (m *Message) HandlerName() string {
	if m.meta != nil {
		return m.meta.HandlerName
	}
	return "on_message"
}

// Bubble reports whether the message bubbles to its parent.
func (m *Message) Bubble() bool {
	if m.meta != nil {
		return m.meta.Bubble
	}
	return true
}

// Verbose reports whether the message is verbose.
func (m *Message) Verbose() bool {
	if m.meta != nil {
		return m.meta.Verbose
	}
	return false
}

// NoDispatch reports whether the message may not be handled by client code.
func (m *Message) NoDispatch() bool {
	if m.meta != nil {
		return m.meta.NoDispatch
	}
	return false
}

// Namespace returns the message namespace.
func (m *Message) Namespace() string {
	if m.meta != nil {
		return m.meta.Namespace
	}
	return ""
}

// AllowSelectorMatch returns the extra attributes usable with the `on`
// decorator.
func (m *Message) AllowSelectorMatch() []string {
	if m.meta == nil {
		return nil
	}
	return append([]string(nil), m.meta.AllowSelectorMatch...)
}

// Control returns the widget associated with the message, or nil.
func (m *Message) Control() any { return nil }

// IsEvent reports whether the message is an Event.
func (m *Message) IsEvent() bool { return false }

// IsInputEvent reports whether the message is an InputEvent.
func (m *Message) IsInputEvent() bool { return false }

// IsMouseEvent reports whether the message is a MouseEvent.
func (m *Message) IsMouseEvent() bool { return false }

// Sender returns the message pump that sent the message.
func (m *Message) Sender() *MessagePump { return m.sender }

// SetSender sets the sender of the message.
//
// When creating a message the sender is automatically set when it is posted.
// This method is used when strict control is required over the sender.
func (m *Message) SetSender(sender *MessagePump) *Message {
	m.sender = sender
	return m
}

// IsForwarded reports whether the message has been forwarded.
func (m *Message) IsForwarded() bool { return m.forwarded }

// SetForwarded marks the event as being forwarded.
func (m *Message) SetForwarded() { m.forwarded = true }

// CanReplace reports whether another message may supersede this one.
func (m *Message) CanReplace(_ MessageItem) bool { return false }

// PreventDefault suppresses the default action(s). This will prevent handlers
// in any base classes from being called.
func (m *Message) PreventDefault(prevent ...bool) MessageItem {
	value := true
	if len(prevent) > 0 {
		value = prevent[0]
	}
	m.noDefaultAction = value
	if m.self != nil {
		return m.self
	}
	return m
}

// Stop stops propagation of the message to its parent.
func (m *Message) Stop(stop ...bool) MessageItem {
	value := true
	if len(stop) > 0 {
		value = stop[0]
	}
	m.stopPropagation = value
	if m.self != nil {
		return m.self
	}
	return m
}

// PreventedDefault reports whether default action handlers are suppressed.
func (m *Message) PreventedDefault() bool { return m.noDefaultAction }

// Stopped reports whether message propagation should stop.
func (m *Message) Stopped() bool { return m.stopPropagation }

// PreventedTypes returns the message types that were prevented when the
// message was posted.
func (m *Message) PreventedTypes() []reflect.Type {
	if len(m.preventedTypes) == 0 {
		return nil
	}
	types := make([]reflect.Type, 0, len(m.preventedTypes))
	for messageType := range m.preventedTypes {
		types = append(types, messageType)
	}
	return types
}

// addPreventedTypes merges message types into the message's prevented set.
func (m *Message) addPreventedTypes(messageTypes ...reflect.Type) {
	if len(messageTypes) == 0 {
		return
	}
	if m.preventedTypes == nil {
		m.preventedTypes = make(map[reflect.Type]struct{}, len(messageTypes))
	}
	for _, messageType := range messageTypes {
		if messageType != nil {
			m.preventedTypes[messageType] = struct{}{}
		}
	}
}

// bubbleTo bubbles the message to another pump (typically the parent).
func (m *Message) bubbleTo(pump *MessagePump) {
	m.noDefaultAction = false
	item := m.self
	if item == nil {
		item = m
	}
	pump.PostMessage(item)
}

// MessageEmbeds reports whether message is, or embeds, the given message type
// (the closest Go equivalent of Python's isinstance for embedded message
// classes). target may be a message value, pointer, or reflect.Type.
func MessageEmbeds(message MessageItem, target any) bool {
	if message == nil {
		return false
	}
	targetType := canonicalMessageType(MessageTypeOf(target))
	if targetType == nil {
		return false
	}
	targetBase := targetType
	if targetBase.Kind() == reflect.Pointer {
		targetBase = targetBase.Elem()
	}
	seen := make(map[reflect.Type]bool)
	var walk func(reflect.Type) bool
	walk = func(messageType reflect.Type) bool {
		if messageType == nil || seen[messageType] {
			return false
		}
		seen[messageType] = true
		base := messageType
		if base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		if base == targetBase {
			return true
		}
		if base.Kind() != reflect.Struct {
			return false
		}
		for index := 0; index < base.NumField(); index++ {
			field := base.Field(index)
			if field.Anonymous && walk(field.Type) {
				return true
			}
		}
		return false
	}
	return walk(reflect.TypeOf(message))
}

// keyToIdentifier is a port of textual.events._key_to_identifier: convert a key
// string to a name suitable for use as an identifier.
func keyToIdentifier(key string) string {
	parts := strings.Split(key, "+")
	keyNoModifiers := parts[len(parts)-1]
	if runes := []rune(keyNoModifiers); len(runes) == 1 && messageIsUpper(runes[0]) {
		if strings.Contains(key, "+") {
			index := strings.LastIndex(key, "+")
			key = key[:index+1] + "upper_" + keyNoModifiers
		} else {
			key = "upper_" + keyNoModifiers
		}
	}
	return strings.ToLower(strings.ReplaceAll(key, "+", "_"))
}

// messageIsUpper reports whether r is an uppercase character according to
// Python's str.isupper for a single character. Python considers characters
// with the Unicode Uppercase property (category Lu plus Other_Uppercase, such
// as Roman numerals); titlecase characters are not upper.
func messageIsUpper(r rune) bool {
	return unicode.IsUpper(r) || unicode.Is(unicode.Other_Uppercase, r)
}

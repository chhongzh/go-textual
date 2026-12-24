package textual

import (
	txkeys "github.com/chhongzh/go-textualize/keys"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// events.go is a Go port of textual/events.py.
//
// Events are messages that carry their own handler names (`on_key`,
// `on_mouse_down`, ...). Every event embeds Event (which embeds Message) so it
// implements MessageItem; the message pump dispatches events to typed OnXxx
// handler interfaces such as OnKey and OnMouseDown.
//
// Python's `events.Timer` is represented by the TimerEvent payload declared in
// timer.go (which mirrors textual.events.Timer). A MessageItem adapter
// (timerEventMessage) is created when a TimerEvent is posted or dispatched; its
// handler name is `on_timer` (method `OnTimer`).

import (
	"unicode/utf8"

	rich "github.com/chhongzh/go-rich"
)

// Event is the base class for all events.
type Event struct {
	Message
}

// IsEvent reports that this message is an Event.
func (e *Event) IsEvent() bool { return true }

// NewEvent constructs and initializes a base Event.
func NewEvent() *Event { return newEvent[Event]() }

// InputEvent is the base class for input events.
type InputEvent struct {
	Event
}

// IsInputEvent reports that this message is an InputEvent.
func (e *InputEvent) IsInputEvent() bool { return true }

// NewInputEvent constructs and initializes a base InputEvent.
func NewInputEvent() *InputEvent { return newEvent[InputEvent]() }

// newEvent initializes and returns a new zero-valued event of type T.
func newEvent[T any]() *T {
	var value T
	event := &value
	if item, ok := any(event).(MessageItem); ok {
		InitMessage(item)
	}
	return event
}

// Callback is sent by Textual to invoke a callback (see
// MessagePump.CallNext and MessagePump.CallLater).
type Callback struct {
	Event
	Callback func() error
}

// NewCallback constructs a Callback event.
func NewCallback(callback func() error) *Callback {
	event := &Callback{Callback: callback}
	InitMessage(event)
	return event
}

// CursorPosition is an internal event used to retrieve the terminal's cursor
// position.
type CursorPosition struct {
	Event
	X int
	Y int
}

// NewCursorPosition constructs a CursorPosition event.
func NewCursorPosition(x, y int) *CursorPosition {
	event := &CursorPosition{X: x, Y: y}
	InitMessage(event)
	return event
}

// LoadEvent is sent when the App is running but before the terminal is in
// application mode.
//
// Note: Python calls this event `Load`; the Go name is LoadEvent because
// binary_encode.go already provides a top-level Load function.
type LoadEvent struct {
	Event
}

// NewLoad constructs a LoadEvent.
func NewLoad() *LoadEvent { return newEvent[LoadEvent]() }

// Idle is sent when there are no more items in the message queue.
type Idle struct {
	Event
}

// NewIdle constructs an Idle event.
func NewIdle() *Idle { return newEvent[Idle]() }

// Action is sent to invoke an action.
type Action struct {
	Event
	Action string
}

// NewAction constructs an Action event.
func NewAction(action string) *Action {
	event := &Action{Action: action}
	InitMessage(event)
	return event
}

// Resize is sent when the app or widget has been resized.
type Resize struct {
	Event
	// Size is the new size of the widget.
	Size txgeom.Size
	// VirtualSize is the virtual (scrollable) size of the widget.
	VirtualSize txgeom.Size
	// ContainerSize is the size of the widget's container.
	ContainerSize txgeom.Size
	// PixelSize is the terminal window size in pixels if known, or nil.
	PixelSize *txgeom.Size
}

// NewResize constructs a Resize event. A nil containerSize defaults to size.
func NewResize(size, virtualSize txgeom.Size, containerSize, pixelSize *txgeom.Size) *Resize {
	container := size
	if containerSize != nil {
		container = *containerSize
	}
	var pixels *txgeom.Size
	if pixelSize != nil {
		copied := *pixelSize
		pixels = &copied
	}
	event := &Resize{
		Size:          size,
		VirtualSize:   virtualSize,
		ContainerSize: container,
		PixelSize:     pixels,
	}
	InitMessage(event)
	return event
}

// ResizeFromDimensions constructs a Resize from basic dimensions (Python's
// Resize.from_dimensions). pixels may be nil if unknown.
func ResizeFromDimensions(cells txgeom.Size, pixels *txgeom.Size) *Resize {
	var pixelSize *txgeom.Size
	if pixels != nil {
		copied := *pixels
		pixelSize = &copied
	}
	return NewResize(cells, cells, nil, pixelSize)
}

// CanReplace reports whether another message may supersede this one. Resize
// events can replace other Resize events.
func (r *Resize) CanReplace(other MessageItem) bool {
	return MessageEmbeds(other, (*Resize)(nil))
}

// Compose is sent to a widget to request it to compose and mount children.
type Compose struct {
	Event
}

// NewCompose constructs a Compose event.
func NewCompose() *Compose { return newEvent[Compose]() }

// Mount is sent when a widget is mounted and may receive messages.
type Mount struct {
	Event
}

// NewMount constructs a Mount event.
func NewMount() *Mount { return newEvent[Mount]() }

// Unmount is sent when a widget is unmounted and may no longer receive
// messages.
type Unmount struct {
	Event
}

// NewUnmount constructs an Unmount event.
func NewUnmount() *Unmount { return newEvent[Unmount]() }

// Show is sent when a widget is first displayed.
type Show struct {
	Event
}

// NewShow constructs a Show event.
func NewShow() *Show { return newEvent[Show]() }

// Hide is sent when a widget has been hidden.
type Hide struct {
	Event
}

// NewHide constructs a Hide event.
func NewHide() *Hide { return newEvent[Hide]() }

// Ready is sent to the App when the DOM is ready and the first frame has been
// displayed.
type Ready struct {
	Event
}

// NewReady constructs a Ready event.
func NewReady() *Ready { return newEvent[Ready]() }

// MouseCapture is sent when the mouse has been captured.
type MouseCapture struct {
	Event
	// MousePosition is the position of the mouse when captured.
	MousePosition txgeom.Offset
}

// NewMouseCapture constructs a MouseCapture event.
func NewMouseCapture(mousePosition txgeom.Offset) *MouseCapture {
	event := &MouseCapture{MousePosition: mousePosition}
	InitMessage(event)
	return event
}

// MouseRelease is sent when the mouse has been released.
type MouseRelease struct {
	Event
	// MousePosition is the position of the mouse when released.
	MousePosition txgeom.Offset
}

// NewMouseRelease constructs a MouseRelease event.
func NewMouseRelease(mousePosition txgeom.Offset) *MouseRelease {
	event := &MouseRelease{MousePosition: mousePosition}
	InitMessage(event)
	return event
}

// Key is sent when the user hits a key on the keyboard.
type Key struct {
	InputEvent
	// Key is the key that was pressed.
	Key string
	// Character is a printable character or nil if it is not printable.
	Character *string
}

// NewKey constructs a Key event. As in Python, a nil character defaults to the
// key itself when the key is a single character.
func NewKey(key string, character *string) *Key {
	var resolved *string
	if character == nil {
		if utf8.RuneCountInString(key) == 1 {
			value := key
			resolved = &value
		}
	} else {
		value := *character
		resolved = &value
	}
	event := &Key{Key: key, Character: resolved}
	InitMessage(event)
	return event
}

// Copy returns an independent copy of the key event.
func (k *Key) Copy() *Key {
	return NewKey(k.Key, k.Character)
}

// Name returns the name of a key suitable for use as a Python identifier.
func (k *Key) Name() string { return keyToIdentifier(k.Key) }

// NameAliases returns the corresponding name for every alias in Aliases.
func (k *Key) NameAliases() []string {
	aliases := k.Aliases()
	names := make([]string, len(aliases))
	for index, alias := range aliases {
		names[index] = keyToIdentifier(alias)
	}
	return names
}

// IsPrintable reports whether the key is printable (produces a Unicode
// character).
func (k *Key) IsPrintable() bool {
	if k.Character == nil {
		return false
	}
	return txkeys.IsPrintableString(*k.Character)
}

// Aliases returns the aliases for the key, including the key itself.
func (k *Key) Aliases() []string { return txkeys.GetKeyAliases(k.Key) }

// MouseEvent is sent in response to a mouse event.
type MouseEvent struct {
	InputEvent
	// Widget is the widget under the mouse at the time of the event.
	Widget any
	// X and Y are the relative cell coordinates.
	X int
	Y int
	// DeltaX and DeltaY are the change since the last event.
	DeltaX int
	DeltaY int
	// Button is the index of the pressed button.
	Button int
	// Shift, Meta and Ctrl indicate modifier keys.
	Shift bool
	Meta  bool
	Ctrl  bool
	// ScreenX and ScreenY are coordinates relative to the screen.
	ScreenX int
	ScreenY int
	// PointerX and PointerY are the high resolution relative pointer coordinates.
	PointerX float64
	PointerY float64
	// PointerScreenX and PointerScreenY are the high resolution screen coordinates.
	PointerScreenX float64
	PointerScreenY float64
	// Style is the Rich style under the cursor.
	Style rich.Style

	rawSet                 bool
	rawX, rawY             float64
	rawScreenX, rawScreenY float64
}

// NewMouseEvent constructs a MouseEvent (mirroring the Python constructor).
func NewMouseEvent(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseEvent {
	sx := x
	if screenX != nil {
		sx = *screenX
	}
	sy := y
	if screenY != nil {
		sy = *screenY
	}
	event := &MouseEvent{
		Widget:         widget,
		X:              int(x),
		Y:              int(y),
		DeltaX:         deltaX,
		DeltaY:         deltaY,
		Button:         button,
		Shift:          shift,
		Meta:           meta,
		Ctrl:           ctrl,
		ScreenX:        int(sx),
		ScreenY:        int(sy),
		PointerX:       x,
		PointerY:       y,
		PointerScreenX: sx,
		PointerScreenY: sy,
		rawSet:         true,
		rawX:           x,
		rawY:           y,
		rawScreenX:     sx,
		rawScreenY:     sy,
	}
	if style != nil {
		event.Style = *style
	}
	InitMessage(event)
	return event
}

// Control returns the widget under the mouse.
func (m *MouseEvent) Control() any { return m.Widget }

// IsMouseEvent reports that this message is a MouseEvent.
func (m *MouseEvent) IsMouseEvent() bool { return true }

// Offset returns the mouse coordinate as an Offset.
func (m *MouseEvent) Offset() txgeom.Offset { return txgeom.Offset{X: m.X, Y: m.Y} }

// ScreenOffset returns the mouse coordinate relative to the screen.
func (m *MouseEvent) ScreenOffset() txgeom.Offset { return txgeom.Offset{X: m.ScreenX, Y: m.ScreenY} }

// Delta returns the mouse coordinate delta.
func (m *MouseEvent) Delta() txgeom.Offset { return txgeom.Offset{X: m.DeltaX, Y: m.DeltaY} }

func (m *MouseEvent) rawCoordinates() (x, y, screenX, screenY float64) {
	if m.rawSet {
		return m.rawX, m.rawY, m.rawScreenX, m.rawScreenY
	}
	return float64(m.X), float64(m.Y), float64(m.ScreenX), float64(m.ScreenY)
}

// applyOffset returns a copy of this mouse event translated by x, y.
func (m *MouseEvent) applyOffset(x, y int) *MouseEvent {
	rawX, rawY, rawScreenX, rawScreenY := m.rawCoordinates()
	style := m.Style
	return NewMouseEvent(
		m.Widget,
		rawX+float64(x),
		rawY+float64(y),
		m.DeltaX,
		m.DeltaY,
		m.Button,
		m.Shift,
		m.Meta,
		m.Ctrl,
		&rawScreenX,
		&rawScreenY,
		&style,
	)
}

// ApplyOffset returns a copy of this mouse event translated by x, y.
func (m *MouseEvent) ApplyOffset(x, y int) *MouseEvent {
	return m.applyOffset(x, y)
}

// MouseEventFromEvent constructs a new MouseEvent from another mouse event
// (Python's MouseEvent.from_event classmethod).
func MouseEventFromEvent(widget any, event *MouseEvent) *MouseEvent {
	if event == nil {
		return nil
	}
	rawX, rawY, rawScreenX, rawScreenY := event.rawCoordinates()
	style := event.Style
	return NewMouseEvent(
		widget,
		rawX,
		rawY,
		event.DeltaX,
		event.DeltaY,
		event.Button,
		event.Shift,
		event.Meta,
		event.Ctrl,
		&rawScreenX,
		&rawScreenY,
		&style,
	)
}

// FromEvent constructs a new MouseEvent from another mouse event.
func (m *MouseEvent) FromEvent(widget any, event *MouseEvent) *MouseEvent {
	return MouseEventFromEvent(widget, event)
}

// GetContentOffset returns the offset within a widget's content area, or nil
// if the offset is not in the content (i.e. padding or border).
func (m *MouseEvent) GetContentOffset(widget any) *txgeom.Offset {
	region, ok := mouseWidgetContentRegion(widget)
	if !ok {
		return nil
	}
	if !region.ContainsPoint(m.ScreenOffset()) {
		return nil
	}
	offset := m.GetContentOffsetCapture(widget)
	return &offset
}

// GetContentOffsetCapture returns the offset from a widget's content area.
// This works even if the offset is outside the widget content region.
func (m *MouseEvent) GetContentOffsetCapture(widget any) txgeom.Offset {
	gutter, _ := mouseWidgetGutterTopLeft(widget)
	return m.Offset().Sub(gutter)
}

// mouseWidgetContentRegion extracts a widget's content region. Widgets expose
// it through ContentRegion() Region (see Widget.ContentRegion).
func mouseWidgetContentRegion(widget any) (txgeom.Region, bool) {
	if provider, ok := widget.(interface{ ContentRegion() txgeom.Region }); ok {
		return provider.ContentRegion(), true
	}
	return txgeom.Region{}, false
}

// mouseWidgetGutterTopLeft extracts the top-left of a widget's gutter. A
// widget may implement GutterTopLeft() Offset directly, or Gutter() Spacing
// (see Widget.Gutter); it defaults to the widget's content offset when no
// gutter provider is available.
func mouseWidgetGutterTopLeft(widget any) (txgeom.Offset, bool) {
	if provider, ok := widget.(interface{ GutterTopLeft() txgeom.Offset }); ok {
		return provider.GutterTopLeft(), true
	}
	if provider, ok := widget.(interface{ Gutter() txgeom.Spacing }); ok {
		left, top := provider.Gutter().TopLeft()
		return txgeom.Offset{X: left, Y: top}, true
	}
	if provider, ok := widget.(interface{ ContentOffset() txgeom.Offset }); ok {
		return provider.ContentOffset(), true
	}
	return txgeom.Offset{}, false
}

// MouseMove is sent when the mouse cursor moves.
type MouseMove struct {
	MouseEvent
}

// NewMouseMove constructs a MouseMove event with the MouseEvent constructor
// arguments.
func NewMouseMove(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseMove {
	event := &MouseMove{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseMove) ApplyOffset(x, y int) *MouseMove {
	event := &MouseMove{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// MouseDown is sent when a mouse button is pressed.
type MouseDown struct {
	MouseEvent
}

// NewMouseDown constructs a MouseDown event.
func NewMouseDown(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseDown {
	event := &MouseDown{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseDown) ApplyOffset(x, y int) *MouseDown {
	event := &MouseDown{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// MouseUp is sent when a mouse button is released.
type MouseUp struct {
	MouseEvent
}

// NewMouseUp constructs a MouseUp event.
func NewMouseUp(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseUp {
	event := &MouseUp{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseUp) ApplyOffset(x, y int) *MouseUp {
	event := &MouseUp{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// MouseScrollDown is sent when the mouse wheel is scrolled down.
type MouseScrollDown struct {
	MouseEvent
}

// NewMouseScrollDown constructs a MouseScrollDown event.
func NewMouseScrollDown(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseScrollDown {
	event := &MouseScrollDown{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseScrollDown) ApplyOffset(x, y int) *MouseScrollDown {
	event := &MouseScrollDown{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// MouseScrollUp is sent when the mouse wheel is scrolled up.
type MouseScrollUp struct {
	MouseEvent
}

// NewMouseScrollUp constructs a MouseScrollUp event.
func NewMouseScrollUp(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseScrollUp {
	event := &MouseScrollUp{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseScrollUp) ApplyOffset(x, y int) *MouseScrollUp {
	event := &MouseScrollUp{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// MouseScrollRight is sent when the mouse wheel is scrolled right.
type MouseScrollRight struct {
	MouseEvent
}

// NewMouseScrollRight constructs a MouseScrollRight event.
func NewMouseScrollRight(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseScrollRight {
	event := &MouseScrollRight{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseScrollRight) ApplyOffset(x, y int) *MouseScrollRight {
	event := &MouseScrollRight{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// MouseScrollLeft is sent when the mouse wheel is scrolled left.
type MouseScrollLeft struct {
	MouseEvent
}

// NewMouseScrollLeft constructs a MouseScrollLeft event.
func NewMouseScrollLeft(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
) *MouseScrollLeft {
	event := &MouseScrollLeft{MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style)}
	InitMessage(event)
	return event
}

// ApplyOffset returns a translated copy of the event.
func (m *MouseScrollLeft) ApplyOffset(x, y int) *MouseScrollLeft {
	event := &MouseScrollLeft{MouseEvent: *m.MouseEvent.applyOffset(x, y)}
	InitMessage(event)
	return event
}

// Click is sent when a widget is clicked.
type Click struct {
	MouseEvent
	// Chain is the number of clicks in the chain (2 is a double click).
	Chain int
}

// NewClick constructs a Click event. chain defaults to 1 when omitted.
func NewClick(
	widget any,
	x, y float64,
	deltaX, deltaY int,
	button int,
	shift, meta, ctrl bool,
	screenX, screenY *float64,
	style *rich.Style,
	chain ...int,
) *Click {
	clickChain := 1
	if len(chain) > 0 {
		clickChain = chain[0]
	}
	event := &Click{
		MouseEvent: *NewMouseEvent(widget, x, y, deltaX, deltaY, button, shift, meta, ctrl, screenX, screenY, style),
		Chain:      clickChain,
	}
	InitMessage(event)
	return event
}

// ClickFromEvent constructs a Click event from a mouse event (Python's
// Click.from_event classmethod).
func ClickFromEvent(widget any, event *MouseEvent, chain ...int) *Click {
	if event == nil {
		return nil
	}
	clickChain := 1
	if len(chain) > 0 {
		clickChain = chain[0]
	}
	style := event.Style
	return NewClick(
		widget,
		float64(event.X),
		float64(event.Y),
		event.DeltaX,
		event.DeltaY,
		event.Button,
		event.Shift,
		event.Meta,
		event.Ctrl,
		floatPtr(float64(event.ScreenX)),
		floatPtr(float64(event.ScreenY)),
		&style,
		clickChain,
	)
}

// FromEvent constructs a Click event from a mouse event.
func (c *Click) FromEvent(widget any, event *MouseEvent, chain ...int) *Click {
	return ClickFromEvent(widget, event, chain...)
}

// ApplyOffset returns a translated copy of the click event.
func (c *Click) ApplyOffset(x, y int) *Click {
	style := c.Style
	return NewClick(
		c.Widget,
		float64(c.X+x),
		float64(c.Y+y),
		c.DeltaX,
		c.DeltaY,
		c.Button,
		c.Shift,
		c.Meta,
		c.Ctrl,
		floatPtr(float64(c.ScreenX)),
		floatPtr(float64(c.ScreenY)),
		&style,
		c.Chain,
	)
}

// ApplyMouseOffsetEvent returns a translated copy of a mouse event, preserving
// its concrete event type (the Go equivalent of MouseEvent._apply_offset).
func ApplyMouseOffsetEvent(event MessageItem, x, y int) MessageItem {
	switch mouseEvent := event.(type) {
	case *Click:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseMove:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseDown:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseUp:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseScrollDown:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseScrollUp:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseScrollRight:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseScrollLeft:
		return mouseEvent.ApplyOffset(x, y)
	case *MouseEvent:
		return mouseEvent.ApplyOffset(x, y)
	default:
		return event
	}
}

// NewTimerEvent constructs the payload of Python's events.Timer (the
// TimerEvent type itself lives in timer.go alongside the Timer class). The
// scheduled time is stored in Time.
func NewTimerEvent(timer *Timer, at float64, count int, callback TimerCallback) *TimerEvent {
	return &TimerEvent{Timer: timer, Time: at, Count: count, Callback: callback}
}

// timerEventMessage adapts a timer.TimerEvent into a MessageItem so it can be
// dispatched through the message pump.
type timerEventMessage struct {
	Event
	// Payload is the underlying timer event.
	Payload *TimerEvent
}

func newTimerEventMessage(payload *TimerEvent) *timerEventMessage {
	if payload == nil {
		payload = &TimerEvent{}
	}
	message := &timerEventMessage{Payload: payload}
	registerInternalMessageMeta(message, MessageMeta{Bubble: false, Verbose: true, HandlerName: "on_timer"})
	InitMessage(message)
	message.Event.Message.Time = payload.Time
	message.Event.Message.timeSet = true
	return message
}

// Enter is sent when the mouse is moved over a widget.
type Enter struct {
	Event
	// Node is the node directly under the mouse.
	Node any
}

// NewEnter constructs an Enter event.
func NewEnter(node any) *Enter {
	event := &Enter{Node: node}
	InitMessage(event)
	return event
}

// Control returns the node under the mouse.
func (e *Enter) Control() any { return e.Node }

// Leave is sent when the mouse is moved away from a widget.
type Leave struct {
	Event
	// Node is the node previously directly under the mouse.
	Node any
}

// NewLeave constructs a Leave event.
func NewLeave(node any) *Leave {
	event := &Leave{Node: node}
	InitMessage(event)
	return event
}

// Control returns the node that was under the mouse.
func (l *Leave) Control() any { return l.Node }

// Focus is sent when a widget is focussed.
type Focus struct {
	Event
	// FromAppFocus is true if the focus event was caused by the app regaining
	// focus.
	FromAppFocus bool
}

// NewFocus constructs a Focus event. fromAppFocus defaults to false.
func NewFocus(fromAppFocus ...bool) *Focus {
	value := false
	if len(fromAppFocus) > 0 {
		value = fromAppFocus[0]
	}
	event := &Focus{FromAppFocus: value}
	InitMessage(event)
	return event
}

// Blur is sent when a widget is blurred (un-focussed).
type Blur struct {
	Event
}

// NewBlur constructs a Blur event.
func NewBlur() *Blur { return newEvent[Blur]() }

// AppFocus is sent when the app has focus.
type AppFocus struct {
	Event
}

// NewAppFocus constructs an AppFocus event.
func NewAppFocus() *AppFocus { return newEvent[AppFocus]() }

// AppBlur is sent when the app loses focus.
type AppBlur struct {
	Event
}

// NewAppBlur constructs an AppBlur event.
func NewAppBlur() *AppBlur { return newEvent[AppBlur]() }

// DescendantFocus is sent when a child widget is focussed.
type DescendantFocus struct {
	Event
	// Widget is the widget that was focused.
	Widget any
}

// NewDescendantFocus constructs a DescendantFocus event.
func NewDescendantFocus(widget any) *DescendantFocus {
	event := &DescendantFocus{Widget: widget}
	InitMessage(event)
	return event
}

// Control returns the widget that was focused.
func (d *DescendantFocus) Control() any { return d.Widget }

// DescendantBlur is sent when a child widget is blurred.
type DescendantBlur struct {
	Event
	// Widget is the widget that was blurred.
	Widget any
}

// NewDescendantBlur constructs a DescendantBlur event.
func NewDescendantBlur(widget any) *DescendantBlur {
	event := &DescendantBlur{Widget: widget}
	InitMessage(event)
	return event
}

// Control returns the widget that was blurred.
func (d *DescendantBlur) Control() any { return d.Widget }

// Paste is sent when text is pasted into the application.
type Paste struct {
	Event
	// Text is the text that was pasted.
	Text string
}

// NewPaste constructs a Paste event.
func NewPaste(text string) *Paste {
	event := &Paste{Text: text}
	InitMessage(event)
	return event
}

// ScreenResume is sent to a screen that has been made active.
type ScreenResume struct {
	Event
	// RefreshStyles indicates whether the resuming screen should refresh its
	// styles.
	RefreshStyles bool
}

// NewScreenResume constructs a ScreenResume event. refreshStyles defaults to
// true.
func NewScreenResume(refreshStyles ...bool) *ScreenResume {
	value := true
	if len(refreshStyles) > 0 {
		value = refreshStyles[0]
	}
	event := &ScreenResume{RefreshStyles: value}
	InitMessage(event)
	return event
}

// ScreenSuspend is sent to a screen when it is no longer active.
type ScreenSuspend struct {
	Event
}

// NewScreenSuspend constructs a ScreenSuspend event.
func NewScreenSuspend() *ScreenSuspend { return newEvent[ScreenSuspend]() }

// Print is sent to a widget that is capturing print output.
type Print struct {
	Event
	// Text is the text that was printed.
	Text string
	// Stderr is true if the print was to stderr.
	Stderr bool
}

// NewPrint constructs a Print event. stderr defaults to false.
func NewPrint(text string, stderr ...bool) *Print {
	value := false
	if len(stderr) > 0 {
		value = stderr[0]
	}
	event := &Print{Text: text, Stderr: value}
	InitMessage(event)
	return event
}

// DeliveryComplete is sent to App when a file has been delivered.
type DeliveryComplete struct {
	Event
	// Key is the delivery key associated with the delivery.
	Key string
	// Path is the path where the file was saved, or nil if not available.
	Path *string
	// Name is an optional name returned to the app.
	Name *string
}

// NewDeliveryComplete constructs a DeliveryComplete event.
func NewDeliveryComplete(key string, path, name *string) *DeliveryComplete {
	event := &DeliveryComplete{Key: key, Path: copyStringPtr(path), Name: copyStringPtr(name)}
	InitMessage(event)
	return event
}

// DeliveryFailed is sent to App when a file delivery fails.
type DeliveryFailed struct {
	Event
	// Key is the delivery key associated with the delivery.
	Key string
	// Exception is the error raised during delivery.
	Exception error
	// Name is an optional name returned to the app.
	Name *string
}

// NewDeliveryFailed constructs a DeliveryFailed event.
func NewDeliveryFailed(key string, exception error, name *string) *DeliveryFailed {
	event := &DeliveryFailed{Key: key, Exception: exception, Name: copyStringPtr(name)}
	InitMessage(event)
	return event
}

// TextSelected is sent from the screen when text is selected.
type TextSelected struct {
	Event
}

// NewTextSelected constructs a TextSelected event.
func NewTextSelected() *TextSelected { return newEvent[TextSelected]() }

// TerminalSupportsSynchronizedOutput reports that the terminal emulator
// supports synchronised output (textual.messages.TerminalSupportsSynchronizedOutput).
type TerminalSupportsSynchronizedOutput struct {
	Message
}

// NewTerminalSupportsSynchronizedOutput constructs a
// TerminalSupportsSynchronizedOutput message.
func NewTerminalSupportsSynchronizedOutput() *TerminalSupportsSynchronizedOutput {
	event := &TerminalSupportsSynchronizedOutput{}
	InitMessage(event)
	return event
}

// InBandWindowResize reports whether the in-band window resize protocol is
// supported / enabled (textual.messages.InBandWindowResize).
type InBandWindowResize struct {
	Message
	// Supported indicates whether the protocol is supported.
	Supported bool
	// Enabled indicates whether the protocol is enabled.
	Enabled bool
}

// NewInBandWindowResize constructs an InBandWindowResize message.
func NewInBandWindowResize(supported, enabled bool) *InBandWindowResize {
	event := &InBandWindowResize{Supported: supported, Enabled: enabled}
	InitMessage(event)
	return event
}

// InBandWindowResizeFromSettingParameter constructs an InBandWindowResize from
// the setting parameter reported by the terminal.
func InBandWindowResizeFromSettingParameter(settingParameter int) *InBandWindowResize {
	supported := settingParameter != 0 && settingParameter != 4
	enabled := settingParameter == 1 || settingParameter == 3
	return NewInBandWindowResize(supported, enabled)
}

// FromSettingParameter constructs an InBandWindowResize from the setting
// parameter.
func (i *InBandWindowResize) FromSettingParameter(settingParameter int) *InBandWindowResize {
	return InBandWindowResizeFromSettingParameter(settingParameter)
}

// floatPtr returns a pointer to value.
func floatPtr(value float64) *float64 { return &value }

// copyStringPtr returns an independent copy of an optional string.
func copyStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

// eventsInit registers the class-level metadata (bubble, verbose, no_dispatch
// and handler names) of every built-in event and of the message types defined
// alongside them.
func init() {
	registerEventMeta := func(messageType any, meta MessageMeta) {
		RegisterMessageMeta(messageType, meta)
	}

	registerEventMeta((*Event)(nil), MessageMeta{Bubble: true, Verbose: false})
	registerEventMeta((*Callback)(nil), MessageMeta{Bubble: false, Verbose: true})
	registerEventMeta((*CursorPosition)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*LoadEvent)(nil), MessageMeta{Bubble: false, HandlerName: "on_load"})
	registerEventMeta((*Idle)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Action)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*Resize)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Compose)(nil), MessageMeta{Bubble: false, Verbose: true})
	registerEventMeta((*Mount)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Unmount)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Show)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Hide)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Ready)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*MouseCapture)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*MouseRelease)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*InputEvent)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*Key)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*MouseEvent)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*MouseMove)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*MouseDown)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*MouseUp)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*MouseScrollDown)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*MouseScrollUp)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*MouseScrollRight)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*MouseScrollLeft)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*Click)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*timerEventMessage)(nil), MessageMeta{Bubble: false, Verbose: true, HandlerName: "on_timer"})
	registerEventMeta((*Enter)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*Leave)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*Focus)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Blur)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*AppFocus)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*AppBlur)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*DescendantFocus)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*DescendantBlur)(nil), MessageMeta{Bubble: true, Verbose: true})
	registerEventMeta((*Paste)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*ScreenResume)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*ScreenSuspend)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*Print)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*DeliveryComplete)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*DeliveryFailed)(nil), MessageMeta{Bubble: false})
	registerEventMeta((*TextSelected)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*TerminalSupportsSynchronizedOutput)(nil), MessageMeta{Bubble: true})
	registerEventMeta((*InBandWindowResize)(nil), MessageMeta{Bubble: true})
}

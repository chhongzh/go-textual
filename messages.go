package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// messages.go is a Go port of textual/messages.py.
//
// The module's internal messages used by the message pump itself
// (CloseMessages, InvokeLater, Prompt) are implemented as unexported types in
// message_pump.go; they are re-exported here as aliases so that the public API
// of textual.messages is available. TerminalSupportsSynchronizedOutput and
// InBandWindowResize are declared in events.go.

// CloseMessages requests the message pump to close (Python's
// textual.messages.CloseMessages). The concrete type is defined in
// message_pump.go.
type CloseMessages = closeMessagesMessage

// NewCloseMessages constructs a CloseMessages message.
func NewCloseMessages() *CloseMessages { return newCloseMessagesMessage() }

// InvokeLater is sent by Textual to invoke a callback (Python's
// textual.messages.InvokeLater). The concrete type is defined in
// message_pump.go.
type InvokeLater = invokeLaterMessage

// NewInvokeLater constructs an InvokeLater message for callback.
func NewInvokeLater(callback func() error) *InvokeLater { return newInvokeLaterMessage(callback) }

// Prompt is used to 'wake up' an event loop (Python's textual.messages.Prompt).
// The concrete type is defined in message_pump.go.
type Prompt = promptMessage

// NewPrompt constructs a Prompt message.
func NewPrompt() *Prompt { return newPromptMessage() }

// Prune asks the node to prune (remove from DOM) (Python's
// textual.messages.Prune).
type Prune struct {
	Message
}

// NewPrune constructs a Prune message.
func NewPrune() *Prune {
	message := &Prune{}
	InitMessage(message)
	return message
}

// ExitApp exits the app (Python's textual.messages.ExitApp).
type ExitApp struct {
	Message
}

// NewExitApp constructs an ExitApp message.
func NewExitApp() *ExitApp {
	message := &ExitApp{}
	InitMessage(message)
	return message
}

// Update is sent by Textual to request the update of a widget (Python's
// textual.messages.Update).
type Update struct {
	Message
	// Widget is the widget to update.
	Widget any
}

// NewUpdate constructs an Update message for widget.
func NewUpdate(widget any) *Update {
	message := &Update{Widget: widget}
	InitMessage(message)
	return message
}

// Equal reports whether other is an Update for the same widget (Python's
// Update.__eq__).
func (u *Update) Equal(other any) bool {
	otherUpdate, ok := other.(*Update)
	if !ok {
		return false
	}
	if u == nil || otherUpdate == nil {
		return u == otherUpdate
	}
	return u.Widget == otherUpdate.Widget
}

// CanReplace reports whether this Update may replace another message: Update
// messages can replace an update for the same widget (Python's
// Update.can_replace).
func (u *Update) CanReplace(other MessageItem) bool {
	otherUpdate, ok := other.(*Update)
	if !ok {
		return false
	}
	return u.Widget == otherUpdate.Widget
}

// LayoutMessage is sent by Textual when a layout is required (Python's
// textual.messages.Layout).
type LayoutMessage struct {
	Message
	// Widget is the widget requiring layout.
	Widget any
}

// NewLayoutMessage constructs a LayoutMessage message for widget.
func NewLayoutMessage(widget any) *LayoutMessage {
	message := &LayoutMessage{Widget: widget}
	InitMessage(message)
	return message
}

// CanReplace reports whether this LayoutMessage may replace another message: a
// Layout message can replace any other Layout message (Python's Layout.can_replace).
func (l *LayoutMessage) CanReplace(other MessageItem) bool {
	_, ok := other.(*LayoutMessage)
	return ok
}

// UpdateScroll is sent by Textual when a scroll update is required (Python's
// textual.messages.UpdateScroll).
type UpdateScroll struct {
	Message
}

// NewUpdateScroll constructs an UpdateScroll message.
func NewUpdateScroll() *UpdateScroll {
	message := &UpdateScroll{}
	InitMessage(message)
	return message
}

// CanReplace reports whether this UpdateScroll may replace another message: an
// UpdateScroll can replace any other UpdateScroll (Python's
// UpdateScroll.can_replace).
func (u *UpdateScroll) CanReplace(other MessageItem) bool {
	_, ok := other.(*UpdateScroll)
	return ok
}

// ScrollToRegion asks the parent to scroll a given region into view (Python's
// textual.messages.ScrollToRegion).
type ScrollToRegion struct {
	Message
	// Region is the region to scroll into view.
	Region txgeom.Region
}

// NewScrollToRegion constructs a ScrollToRegion message.
func NewScrollToRegion(region txgeom.Region) *ScrollToRegion {
	message := &ScrollToRegion{Region: region}
	InitMessage(message)
	return message
}

func init() {
	RegisterMessageMeta((*Prune)(nil), MessageMeta{Bubble: false, Verbose: true})
	RegisterMessageMeta((*ExitApp)(nil), MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta((*Update)(nil), MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta((*LayoutMessage)(nil), MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta((*UpdateScroll)(nil), MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta((*ScrollToRegion)(nil), MessageMeta{Bubble: false})
}

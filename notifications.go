package textual

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// notifications.go is a faithful Go port of textual/notifications.py.
//
// It provides the typed notification model used by App.Notify and the toast
// widgets:
//
//   - SeverityLevel and its constants (information, warning, error).
//   - Notification: the details of a single notification.
//   - Notifications: an identity-keyed collection that reaps expired entries.
//   - Notify: the message (bubble=False) posted to the App to show a
//     notification.
//
// Go conventions used by this port:
//
//   - Notification is a value type with exported fields, so it is comparable
//     and needs no reflection to display.
//   - Python's dataclass defaults are applied by NewNotification; Severity
//     defaults to SeverityInformation, Timeout to DefaultNotificationTimeout,
//     RaisedAt to the package clock and Identity to a random UUID v4 string.
//   - Python's App.notify posts a Notify message to the app itself and
//     App._on_notify records it. PostNotify performs the emission step; the
//     app message loop handles the Notify message via its OnNotify handler.

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"iter"
	"strings"
	"sync"
)

// SeverityLevel is the severity level for a notification (Python's
// SeverityLevel literal: "information", "warning", "error").
type SeverityLevel = string

// Notification severity levels.
const (
	// SeverityInformation is an informational notification (the default).
	SeverityInformation SeverityLevel = "information"
	// SeverityWarning is a warning notification.
	SeverityWarning SeverityLevel = "warning"
	// SeverityError is an error notification.
	SeverityError SeverityLevel = "error"
)

// DefaultNotificationTimeout is the default notification timeout in seconds
// (Python's Notification.timeout default and App.NOTIFICATION_TIMEOUT).
const DefaultNotificationTimeout = 5.0

// ValidSeverityLevels lists the supported notification severity levels.
var ValidSeverityLevels = []SeverityLevel{SeverityInformation, SeverityWarning, SeverityError}

// Notification holds the details of a notification (Python's Notification
// dataclass).
type Notification struct {
	// Message is the message for the notification.
	Message string
	// Title is the title for the notification.
	Title string
	// Severity is the severity level for the notification.
	Severity SeverityLevel
	// Timeout is the timeout in seconds for the notification.
	Timeout float64
	// Markup reports whether the notification message is rendered as content
	// markup.
	Markup bool
	// RaisedAt is the time when the notification was raised, in seconds since
	// the Unix epoch (on the package clock).
	RaisedAt float64
	// Identity is the unique identity of the notification.
	Identity string
}

// NotificationOption configures a Notification created with NewNotification
// (the Go equivalent of the keyword arguments of Notification).
type NotificationOption func(*Notification)

// WithNotificationTitle sets the title of the notification.
func WithNotificationTitle(title string) NotificationOption {
	return func(notification *Notification) { notification.Title = title }
}

// WithNotificationSeverity sets the severity level of the notification.
func WithNotificationSeverity(severity SeverityLevel) NotificationOption {
	return func(notification *Notification) { notification.Severity = severity }
}

// WithNotificationTimeout sets the timeout (in seconds) of the notification.
func WithNotificationTimeout(timeout float64) NotificationOption {
	return func(notification *Notification) { notification.Timeout = timeout }
}

// WithNotificationMarkup sets whether the message is rendered as markup.
func WithNotificationMarkup(markup bool) NotificationOption {
	return func(notification *Notification) { notification.Markup = markup }
}

// WithNotificationRaisedAt sets the time the notification was raised (on the
// package clock).
func WithNotificationRaisedAt(raisedAt float64) NotificationOption {
	return func(notification *Notification) { notification.RaisedAt = raisedAt }
}

// WithNotificationIdentity sets the identity of the notification.
func WithNotificationIdentity(identity string) NotificationOption {
	return func(notification *Notification) { notification.Identity = identity }
}

// NewNotification creates a Notification with Python's dataclass defaults:
// title "", severity "information", timeout 5, markup false, raised_at now
// and a fresh UUID v4 identity.
func NewNotification(message string, options ...NotificationOption) Notification {
	notification := Notification{
		Message:  message,
		Severity: SeverityInformation,
		Timeout:  DefaultNotificationTimeout,
		RaisedAt: GetTime(),
		Identity: newNotificationIdentity(),
	}
	for _, option := range options {
		if option != nil {
			option(&notification)
		}
	}
	if notification.Severity == "" {
		notification.Severity = SeverityInformation
	}
	return notification
}

// newNotificationIdentity returns a random RFC 4122 version 4 UUID string
// (Python's str(uuid4())).
func newNotificationIdentity() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// crypto/rand failing is catastrophic; fall back to the clock-derived
		// value used elsewhere in the port rather than panicking.
		return fmt.Sprintf("%08x-0000-4000-8000-%012x", uint32(GetTime()*1e6), uint64(GetTime()*1e6))
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(raw[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

// TimeLeft returns the time left until this notification expires (Python's
// Notification.time_left).
func (n Notification) TimeLeft() float64 {
	return (n.RaisedAt + n.Timeout) - GetTime()
}

// HasExpired reports whether the notification has expired (Python's
// Notification.has_expired).
func (n Notification) HasExpired() bool {
	return n.TimeLeft() <= 0
}

// ToastID returns the Textual-DOM-internal ID used for the toast displaying
// this notification (Python's ToastRack._toast_id).
func (n Notification) ToastID() string {
	identity := n.Identity
	if identity == "" {
		identity = "none"
	}
	return "--textual-toast-" + identity
}

// Repr returns a Python-like representation of the notification.
func (n Notification) Repr() string {
	parts := []string{fmt.Sprintf("message=%s", txpycompat.StrRepr(n.Message))}
	if n.Title != "" {
		parts = append(parts, fmt.Sprintf("title=%s", txpycompat.StrRepr(n.Title)))
	}
	parts = append(parts,
		fmt.Sprintf("severity=%s", txpycompat.StrRepr(n.Severity)),
		fmt.Sprintf("raised_at=%v", n.RaisedAt),
		fmt.Sprintf("identity=%s", txpycompat.StrRepr(n.Identity)),
		fmt.Sprintf("time_left=%v", n.TimeLeft()),
		fmt.Sprintf("has_expired=%t", n.HasExpired()),
	)
	return "Notification(" + strings.Join(parts, ", ") + ")"
}

// String returns the notification message.
func (n Notification) String() string { return n.Message }

// Notify is the message posted to the App to show a notification (Python's
// Notify(Message, bubble=False)).
type Notify struct {
	Message
	// Notification is the notification to display.
	Notification Notification
}

// NewNotify creates a Notify message for notification.
func NewNotify(notification Notification) *Notify {
	message := &Notify{Notification: notification}
	InitMessage(message, MessageWithBubble(false), MessageWithHandlerName("on_notify"))
	return message
}

// NotifyName returns the name of the notification (Python's Notify.name? no;
// kept for symmetry: message name is "Notify").
func (m *Notify) Repr() string {
	if m == nil {
		return "Notify(None)"
	}
	return "Notify(" + m.Notification.Repr() + ")"
}

// Compile-time check that Notify implements MessageItem.
var _ MessageItem = (*Notify)(nil)

func init() {
	RegisterMessageMeta(&Notify{}, MessageMeta{Bubble: false, HandlerName: "on_notify"})
}

// Notifications is a collection of notifications managed by an App (Python's
// Notifications). Entries are keyed by Notification.Identity and preserve
// insertion order; expired entries are removed whenever the collection is
// inspected or modified.
type Notifications struct {
	mu    sync.Mutex
	items map[string]Notification
	order []string
}

// NewNotifications creates an empty notification collection.
func NewNotifications() *Notifications {
	return &Notifications{items: map[string]Notification{}}
}

// reapLocked removes expired notifications. The caller must hold n.mu.
func (n *Notifications) reapLocked() {
	now := GetTime()
	kept := n.order[:0]
	for _, identity := range n.order {
		notification, ok := n.items[identity]
		if !ok {
			continue
		}
		if (notification.RaisedAt+notification.Timeout)-now <= 0 {
			delete(n.items, identity)
			continue
		}
		kept = append(kept, identity)
	}
	n.order = kept
}

// Reap removes any expired notifications from the collection and returns it
// (Python's Notifications._reap).
func (n *Notifications) Reap() *Notifications {
	if n == nil {
		return n
	}
	n.mu.Lock()
	n.ensureLocked()
	n.reapLocked()
	n.mu.Unlock()
	return n
}

func (n *Notifications) ensureLocked() {
	if n.items == nil {
		n.items = map[string]Notification{}
	}
}

// Add adds notification to the collection and returns the collection (Python's
// Notifications.add).
func (n *Notifications) Add(notification Notification) *Notifications {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	n.ensureLocked()
	n.reapLocked()
	identity := notification.Identity
	if _, exists := n.items[identity]; !exists {
		n.order = append(n.order, identity)
	}
	n.items[identity] = notification
	n.mu.Unlock()
	return n
}

// Clear removes all notifications from the collection and returns the
// collection (Python's Notifications.clear).
func (n *Notifications) Clear() *Notifications {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	clear(n.items)
	n.order = n.order[:0]
	n.mu.Unlock()
	return n
}

// Len returns the number of active notifications (Python's __len__).
func (n *Notifications) Len() int {
	if n == nil {
		return 0
	}
	n.mu.Lock()
	n.ensureLocked()
	n.reapLocked()
	count := len(n.items)
	n.mu.Unlock()
	return count
}

// All returns a snapshot of the active notifications in insertion order.
func (n *Notifications) All() []Notification {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	n.ensureLocked()
	n.reapLocked()
	result := make([]Notification, 0, len(n.order))
	for _, identity := range n.order {
		if notification, ok := n.items[identity]; ok {
			result = append(result, notification)
		}
	}
	n.mu.Unlock()
	return result
}

// Seq returns an iterator over the active notifications in insertion order
// (Python's __iter__).
func (n *Notifications) Seq() iter.Seq[Notification] {
	return func(yield func(Notification) bool) {
		for _, notification := range n.All() {
			if !yield(notification) {
				return
			}
		}
	}
}

// Contains reports whether notification is in the collection (Python's
// __contains__, which checks the identity).
func (n *Notifications) Contains(notification Notification) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.items == nil {
		return false
	}
	_, ok := n.items[notification.Identity]
	return ok
}

// Remove removes notification from the collection, returning true when it was
// present. Removing an unknown notification is a no-op (Python's __delitem__).
func (n *Notifications) Remove(notification Notification) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.items == nil {
		return false
	}
	n.reapLocked()
	if _, ok := n.items[notification.Identity]; !ok {
		return false
	}
	delete(n.items, notification.Identity)
	for index, identity := range n.order {
		if identity == notification.Identity {
			n.order = append(n.order[:index], n.order[index+1:]...)
			break
		}
	}
	return true
}

// PostNotify posts notification to the app as a Notify message (the message
// emission half of Python's App.notify). The app's OnNotify handler records
// the notification and refreshes the toast rack.
func (a *App) PostNotify(notification Notification) bool {
	if a == nil {
		return false
	}
	return a.PostMessage(NewNotify(notification))
}

// Compile-time check that Notification implements fmt.Stringer.
var _ fmt.Stringer = Notification{}

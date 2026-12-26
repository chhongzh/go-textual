package textual

// widgets_toast.go is a faithful Go port of textual/widgets/_toast.py (and the
// re-export shim textual/widgets/toast.py).
//
// It provides the widgets used to display notifications as toasts:
//
//   - ToastHolder: container holding a single toast, controlling alignment.
//   - Toast: a short-lived notification widget displaying a typed Notification.
//   - ToastRack: a docked container holding the active toasts.
//
// Integration with App: Screen._extend_compose inserts ToastRack (with id
// "textual-toastrack") via screenToastRackFactory, registered in init() below.
// App.RefreshNotifications passes the app's current notifications to
// ToastRack.Show. Notifications are the typed Notification values from
// notifications.go; there is no reflection over notification attributes.

import (
	"slices"
	"strings"
	"sync"
)

// toastNoneIdentity is the fallback notification identity used in DOM IDs.
const toastNoneIdentity = "none"

// toastHolderDefaultCSS is ToastHolder's DEFAULT_CSS (Python:
// ToastHolder.DEFAULT_CSS).
const toastHolderDefaultCSS = `
    ToastHolder {
        align-horizontal: right;
        width: 1fr;
        height: auto;
        visibility: hidden;
    }
    `

// toastDefaultCSS is Toast's DEFAULT_CSS (Python: Toast.DEFAULT_CSS).
const toastDefaultCSS = `
    Toast {
        width: 60;
        max-width: 50%;
        height: auto;
        margin-top: 1;
        visibility: visible;
        padding: 1 1;
        background: $panel-lighten-1;
        link-background: initial;
        link-color: $foreground;
        link-style: underline;
        link-background-hover: $primary;
        link-color-hover: $foreground;
        link-style-hover: bold not underline;

        &:ansi {
            background: $ansi-background;
        }
    }

    .toast--title {
        text-style: bold;
        color: $foreground;
    }

    Toast.-information {
        border-left: outer $success;
    }

    Toast.-information .toast--title {
        color: $text-success;
    }

    Toast.-warning {
        border-left: outer $warning;
    }

    Toast.-warning .toast--title {
        color: $text-warning;
    }

    Toast.-error {
        border-left: outer $error;
    }

    Toast.-error .toast--title {
       color: $text-error;
    }
    `

// toastRackDefaultCSS is ToastRack's DEFAULT_CSS (Python:
// ToastRack.DEFAULT_CSS).
const toastRackDefaultCSS = `
    ToastRack {
        display: none;
        layer: _toastrack;
        width: 1fr;
        height: auto;
        dock: bottom;
        align: right bottom;
        visibility: hidden;
        layout: vertical;
        overflow-y: scroll;
        margin-bottom: 1;
    }
    `

// toastComponentClasses returns the COMPONENT_CLASSES of Toast (Python:
// Toast.COMPONENT_CLASSES).
func toastComponentClasses() []string {
	return []string{"toast--title"}
}

func init() {
	// Screen._extend_compose creates ToastRack(id="textual-toastrack").
	screenToastRackFactory = func() any {
		return NewToastRack(WithID("textual-toastrack"))
	}
}

// ---------------------------------------------------------------------------
// Notification helpers
// ---------------------------------------------------------------------------

// toastNotificationIdentity returns the identity of notification, or "none"
// when it has none (used to build DOM IDs).
func toastNotificationIdentity(notification Notification) string {
	if notification.Identity == "" {
		return toastNoneIdentity
	}
	return notification.Identity
}

// toastNotificationKey returns the key used to identify a notification across
// calls (its identity).
func toastNotificationKey(notification Notification) string {
	return toastNotificationIdentity(notification)
}

// toastNotificationSame reports whether two notifications are the same
// notification: same identity when both have one, otherwise equal values.
func toastNotificationSame(first, second Notification) bool {
	if first.Identity != "" || second.Identity != "" {
		return first.Identity == second.Identity
	}
	return first == second
}

// toastNotificationIn reports whether notification is in notifications
// (Python's `notification in notifications`).
func toastNotificationIn(notification Notification, notifications []Notification) bool {
	return slices.ContainsFunc(notifications, func(candidate Notification) bool {
		return toastNotificationSame(notification, candidate)
	})
}

// ---------------------------------------------------------------------------
// ToastHolder
// ---------------------------------------------------------------------------

// ToastHolder is a container that holds a single toast. It is used to control
// the alignment of each of the toasts in the main toast container (Python's
// ToastHolder).
type ToastHolder struct {
	Container
}

// Init initializes the embedded ToastHolder for a type that embeds it
// (Python's ToastHolder.__init__ hook for subclasses).
func (h *ToastHolder) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	h.Widget.Init(owner, options...)
}

// NewToastHolder creates a ToastHolder.
func NewToastHolder(options ...WidgetOption) *ToastHolder {
	holder := &ToastHolder{}
	holder.Widget.Init(holder, options...)
	return holder
}

// ---------------------------------------------------------------------------
// Toast
// ---------------------------------------------------------------------------

// toastConfig holds the Toast-specific keyword arguments.
type toastConfig struct {
	timeout       float64
	hasTimeout    bool
	classes       []string
	widgetOptions []WidgetOption
}

// ToastOption configures a Toast created with NewToast.
type ToastOption func(*toastConfig)

// WithToastTimeout overrides the time (in seconds) the toast remains visible
// before expiring. By default the notification's remaining time is used.
func WithToastTimeout(timeout float64) ToastOption {
	return func(config *toastConfig) {
		config.timeout = timeout
		config.hasTimeout = true
	}
}

// WithToastID sets the DOM id of the toast widget.
func WithToastID(id string) ToastOption {
	return func(config *toastConfig) { config.widgetOptions = append(config.widgetOptions, WithID(id)) }
}

// WithToastClasses sets the CSS classes of the toast widget. The severity
// class ("-information", "-warning" or "-error") is always applied.
func WithToastClasses(classes string) ToastOption {
	return func(config *toastConfig) {
		config.classes = append(config.classes, strings.Fields(classes)...)
	}
}

// WithToastWidgetOptions appends additional WidgetOption values to the toast.
func WithToastWidgetOptions(options ...WidgetOption) ToastOption {
	return func(config *toastConfig) {
		for _, option := range options {
			if option != nil {
				config.widgetOptions = append(config.widgetOptions, option)
			}
		}
	}
}

// Toast is a widget for displaying short-lived notifications (Python's Toast).
type Toast struct {
	Static

	notification Notification
	timeout      float64
}

// DOMCSSTypeName returns the CSS type name of the widget ("Toast").
func (t *Toast) DOMCSSTypeName() string { return "Toast" }

// Init initializes the embedded Toast for a type that embeds it (Python's
// Toast.__init__ hook for subclasses).
func (t *Toast) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	initStaticWidget(owner, &t.Static, "", staticConfig{}, options)
}

// NewToast creates a Toast for notification.
//
// As in Python, the severity class is derived from the notification severity
// and the default timeout is the notification's remaining time.
func NewToast(notification Notification, options ...ToastOption) *Toast {
	config := toastConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	severity := notification.Severity
	if severity == "" {
		severity = SeverityInformation
	}
	toast := &Toast{notification: notification}
	initStaticWidget(toast, &toast.Static, "", staticConfig{}, config.widgetOptions)
	// As in Python, explicitly passing classes replaces DEFAULT_CLASSES; the
	// severity class (and any extra classes) are added to that set.
	_ = toast.RemoveClass("-textual-system")
	if err := toast.AddClass("-" + severity); err != nil {
		panic(err)
	}
	if len(config.classes) > 0 {
		if err := toast.AddClass(config.classes...); err != nil {
			panic(err)
		}
	}
	toast.timeout = notification.TimeLeft()
	if config.hasTimeout {
		toast.timeout = config.timeout
	}
	return toast
}

// Notification returns the notification displayed by the toast.
func (t *Toast) Notification() Notification {
	if t == nil {
		return Notification{}
	}
	return t.notification
}

// Timeout returns the timeout (in seconds) after which the toast expires.
func (t *Toast) Timeout() float64 {
	if t == nil {
		return 0
	}
	return t.timeout
}

// Render renders the toast's content: the notification message, preceded by
// the title styled with the "toast--title" component class when a title is
// present (Python's Toast.render).
func (t *Toast) Render() any {
	notification := t.notification
	var messageContent *Content
	if notification.Markup {
		content, err := ContentFromMarkup(notification.Message)
		if err != nil {
			panic(err)
		}
		messageContent = content
	} else {
		messageContent = NewContent(notification.Message)
	}
	if notification.Title != "" {
		headerStyle := t.GetVisualStyle("toast--title")
		messageContent = ContentAssemble([]any{
			ContentTuple{Text: notification.Title, Style: headerStyle},
			"\n",
			messageContent,
		})
	}
	return messageContent
}

// OnMount starts the expiry timer once the toast is mounted (Python's
// _on_mount).
func (t *Toast) OnMount(_ *Mount) {
	t.SetTimer(t.timeout, t.Expire)
}

// OnClick removes the toast when clicked (Python: `@on(Click) def _expire`).
func (t *Toast) OnClick(_ *Click) {
	t.Expire()
}

// Expire removes the toast once the timer has expired (Python's _expire).
//
// Before removing itself it tells the app to forget the notification that
// caused it to exist (without refreshing the display). The toast removes its
// parent ToastHolder when it is wrapped in one.
func (t *Toast) Expire() {
	if app := t.App(); app != nil {
		if typed, ok := app.(*App); ok && typed != nil {
			typed.Unnotify(t.notification, false)
		}
	}
	// Python: (self.parent if isinstance(self.parent, ToastHolder) else self).remove()
	toastRemoveWithHolder(t)
}

// toastRemoveWithHolder removes a toast, removing its wrapping ToastHolder
// when present.
func toastRemoveWithHolder(t *Toast) {
	if t == nil {
		return
	}
	if parent := t.Parent(); parent != nil {
		if dn := domNodeOf(parent); dn != nil && dn.HasCSSTypeName("ToastHolder") {
			if holder := widgetOf(parent); holder != nil {
				holder.Remove()
				return
			}
		}
	}
	t.Remove()
}

// ---------------------------------------------------------------------------
// ToastRack
// ---------------------------------------------------------------------------

// ToastRack is a container for holding toasts (Python's ToastRack).
type ToastRack struct {
	Container

	mu sync.Mutex
}

// DOMCSSTypeName returns the CSS type name of the widget ("ToastRack").
func (r *ToastRack) DOMCSSTypeName() string { return "ToastRack" }

// Init initializes the embedded ToastRack for a type that embeds it (Python's
// ToastRack.__init__ hook for subclasses).
func (r *ToastRack) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	r.Widget.Init(owner, options...)
}

// NewToastRack creates a ToastRack.
func NewToastRack(options ...WidgetOption) *ToastRack {
	rack := &ToastRack{}
	rack.Widget.Init(rack, options...)
	return rack
}

// ToastRackToastID creates the Textual-DOM-internal ID for the given
// notification (Python's ToastRack._toast_id static method).
func ToastRackToastID(notification Notification) string {
	return notification.ToastID()
}

// ToastID creates the Textual-DOM-internal ID for the given notification.
func (r *ToastRack) ToastID(notification Notification) string {
	return ToastRackToastID(notification)
}

// Show shows the notifications as toasts (Python's ToastRack.show).
func (r *ToastRack) Show(notifications []Notification) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	// Python: self.display = bool(notifications), where the Notifications
	// collection reaps expired entries before testing truthiness.
	hasActive := slices.ContainsFunc(notifications, func(notification Notification) bool {
		return !notification.HasExpired()
	})
	r.SetDisplay(hasActive)

	// Look for any stale toasts and remove them.
	if query, err := r.Query("Toast"); err == nil && query != nil {
		for _, node := range query.Nodes() {
			toast := toastFromWidget(node)
			if toast == nil {
				continue
			}
			if !toastNotificationIn(toast.Notification(), notifications) {
				toastRemoveWithHolder(toast)
			}
		}
	}

	// Gather up all the notifications that we don't have toasts for yet.
	newToasts := make([]Notification, 0)
	for _, notification := range notifications {
		// See if there's already a toast for that notification.
		if _, err := r.GetChildByID(ToastRackToastID(notification)); err == nil {
			continue
		}
		if !notification.HasExpired() {
			newToasts = append(newToasts, notification)
		}
	}

	// If we got any, mount them.
	if len(newToasts) > 0 {
		holders := make([]any, 0, len(newToasts))
		for _, notification := range newToasts {
			timeout := notification.TimeLeft()
			toast := NewToast(notification, WithToastTimeout(timeout))
			holder := NewToastHolder(WithChildren(toast), WithID(ToastRackToastID(notification)))
			holders = append(holders, holder)
		}
		_, _ = r.MountAll(holders)
		r.CallLater(func() {
			r.ScrollEnd(WithScrollAnimate(false), WithScrollForce(true))
		})
	}
}

// Update converts a dynamic list of notifications (for example the []any
// returned by an older App.Notifications implementation) and shows them. It is
// the compatibility entry point used by reflective callers; new code should
// call Show directly with []Notification.
func (r *ToastRack) Update(notifications []any) {
	typed := make([]Notification, 0, len(notifications))
	for _, item := range notifications {
		switch value := item.(type) {
		case Notification:
			typed = append(typed, value)
		case *Notification:
			if value != nil {
				typed = append(typed, *value)
			}
		}
	}
	r.Show(typed)
}

// toastFromWidget returns the *Toast for a widget value, or nil.
func toastFromWidget(node any) *Toast {
	if toast, ok := node.(*Toast); ok {
		return toast
	}
	if w := widgetOf(node); w != nil {
		if toast, ok := w.outerSelf().(*Toast); ok {
			return toast
		}
	}
	return nil
}

func builtinWidgetConfigToastHolder() *WidgetClassConfig {
	holderCSS := toastHolderDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &holderCSS}
}

func builtinDOMConfigToastHolder() *DOMNodeClassConfig {
	holderCSS := toastHolderDefaultCSS
	inheritCSS := false
	return &DOMNodeClassConfig{
		DefaultCSS: &holderCSS,
		InheritCSS: &inheritCSS,
	}
}

func builtinWidgetConfigToast() *WidgetClassConfig {
	toastCSS := toastDefaultCSS
	systemClasses := ScrollBarDefaultClasses
	components := toastComponentClasses()
	return &WidgetClassConfig{
		DefaultCSS:       &toastCSS,
		DefaultClasses:   &systemClasses,
		ComponentClasses: components,
	}
}

func builtinDOMConfigToast() *DOMNodeClassConfig {
	toastCSS := toastDefaultCSS
	inheritCSS := false
	components := toastComponentClasses()
	return &DOMNodeClassConfig{
		DefaultCSS:       &toastCSS,
		ComponentClasses: components,
		InheritCSS:       &inheritCSS,
	}
}

func builtinWidgetConfigToastRack() *WidgetClassConfig {
	rackCSS := toastRackDefaultCSS
	systemClasses := ScrollBarDefaultClasses
	return &WidgetClassConfig{
		DefaultCSS:     &rackCSS,
		DefaultClasses: &systemClasses,
	}
}

func builtinDOMConfigToastRack() *DOMNodeClassConfig {
	rackCSS := toastRackDefaultCSS
	inheritCSS := false
	return &DOMNodeClassConfig{
		DefaultCSS: &rackCSS,
		InheritCSS: &inheritCSS,
	}
}

package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// widgets_list_item.go is a faithful Go port of textual/widgets/_list_item.py.
//
// ListItem is a widget that is an item within a ListView. It highlights
// itself when the parent ListView's index points at it, and posts a
// ListItemChildClicked message (Python's ListItem._ChildClicked) when
// clicked so the parent ListView can select it.
//
// Go conventions:
//   - ListItem embeds Widget. The reactive `highlighted` is read/written with
//     Highlighted()/SetHighlighted and exposed via HighlightedReactive().
//   - Subclasses may initialise an embedded ListItem by calling
//     initListItem(owner, options...) from their own constructor.

func init() {
	canFocus := false
	RegisterWidgetClass(&ListItem{}, WidgetClassConfig{
		CanFocus: &canFocus,
	})
	RegisterMessageMeta(&ListItemChildClicked{}, MessageMeta{
		Bubble:      true,
		HandlerName: "on_list_item__child_clicked",
	})
}

// ListItemChildClicked is a message a ListItem posts when it is clicked,
// informing its parent ListView (Python's ListItem._ChildClicked).
type ListItemChildClicked struct {
	Message
	// Item is the ListItem that was clicked.
	Item *ListItem
}

// NewListItemChildClicked creates a ListItemChildClicked message.
func NewListItemChildClicked(item *ListItem) *ListItemChildClicked {
	message := &ListItemChildClicked{Item: item}
	InitMessage(message)
	return message
}

// ListItem is an item within a ListView (Python's ListItem).
type ListItem struct {
	Widget

	highlightedReactive *txreactive.Reactive[bool]
}

// NewListItem creates a ListItem.
//
// Arguments may be child widgets (as in Python's `ListItem(*children)`),
// WidgetOption values (name, id, classes, disabled, markup, ...) or options
// produced by WithListItem*. Child widgets may also be supplied as a slice.
func NewListItem(options ...any) *ListItem {
	item := &ListItem{}
	item.initListItem(item, options...)
	return item
}

// Init initializes the embedded ListItem for a type that embeds it (Python's
// ListItem.__init__ hook for subclasses).
func (i *ListItem) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = i
	}
	i.initListItem(owner, widgetOptionsAny(options)...)
}

// initListItem initialises a ListItem (or a type embedding it).
func (i *ListItem) initListItem(owner any, options ...any) {
	widgetOptions := make([]WidgetOption, 0, len(options))
	children := make([]any, 0)
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case nil:
			// Ignore nil arguments.
		default:
			children = appendWidgetChildren(children, value)
		}
	}
	if len(children) > 0 {
		widgetOptions = append(widgetOptions, WithChildren(children...))
	}
	i.Widget.Init(owner, widgetOptions...)

	i.highlightedReactive = txreactive.NewReactive(false)
	_ = i.highlightedReactive.Watch(func(value bool) { i.dispatchWatchHighlighted(value) })
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = i.highlightedReactive.Bind(host, "highlighted")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (i *ListItem) DOMCSSTypeName() string { return "ListItem" }

// DOMCanFocus returns can_focus=False.
func (i *ListItem) DOMCanFocus() bool { return false }

// PostRegister adds the item's default CSS and mounts any children supplied
// at construction time during registration, so that the stylesheet updates
// performed while mounting them are serialized with the registering pump
// (typically the screen pump). See ListView.PostRegister.
func (i *ListItem) PostRegister(app any) {
	i.Widget.PostRegister(app)
	_, _ = listViewPostRegisterMount(i, app)
}

// ownerNode returns the outer widget object (used for dynamic dispatch).
func (i *ListItem) ownerNode() any {
	if dn := domNodeOf(i); dn != nil {
		if owner := dn.Owner(); owner != nil {
			return owner
		}
	}
	return i
}

// Highlighted reports whether this item is highlighted (Python's highlighted
// reactive).
func (i *ListItem) Highlighted() bool {
	if i == nil || i.highlightedReactive == nil {
		return false
	}
	return i.highlightedReactive.Get()
}

// SetHighlighted sets whether this item is highlighted.
func (i *ListItem) SetHighlighted(highlighted bool) error {
	if i == nil || i.highlightedReactive == nil {
		return nil
	}
	return i.highlightedReactive.Set(highlighted)
}

// HighlightedReactive returns the bound highlighted reactive descriptor.
func (i *ListItem) HighlightedReactive() *txreactive.Reactive[bool] { return i.highlightedReactive }

// dispatchWatchHighlighted invokes a subclass WatchHighlighted override when
// present, otherwise the base WatchHighlighted.
func (i *ListItem) dispatchWatchHighlighted(value bool) {
	if override, ok := domOverride[interface{ WatchHighlighted(bool) }](i.ownerNode()); ok {
		override.WatchHighlighted(value)
		return
	}
	i.WatchHighlighted(value)
}

// WatchHighlighted toggles the "-highlight" class (Python's
// watch_highlighted).
func (i *ListItem) WatchHighlighted(value bool) {
	i.setListClass(value, "-highlight")
}

// setListClass adds or removes a class and updates the node's styles. During
// widget startup, style updates requested from a widget's own message pump can
// deadlock with the screen pump awaiting the mount, so updates from another
// pump are deferred to a screen refresh (Python's set_class updates eagerly).
func (i *ListItem) setListClass(add bool, className string) {
	if i.HasClass(className) == add {
		return
	}
	_ = i.SetClassWithUpdate(add, false, className)
	i.requestNodeStylesUpdate()
}

// requestNodeStylesUpdate applies pending class changes to the stylesheet.
func (i *ListItem) requestNodeStylesUpdate() {
	if !i.IsAttached() || i.App() == nil {
		return
	}
	screen := i.Screen()
	if screen == nil {
		i.UpdateNodeStyles()
		return
	}
	pump := screenPumpOf(screen)
	if pump == nil || currentActiveMessagePump() == pump {
		i.UpdateNodeStyles()
		return
	}
	// Apply the styles on the screen pump after the next refresh. Calling
	// App.UpdateStyles from another pump can deadlock while the screen pump is
	// waiting for the widget to finish mounting, so update the stylesheet
	// directly on the screen pump goroutine.
	i.CallAfterRefresh(func() { i.updateStylesOnScreenPump() })
}

// updateStylesOnScreenPump updates the ListItem's styles on the screen pump.
func (i *ListItem) updateStylesOnScreenPump() {
	app := widgetUnderlyingApp(i.App())
	if app == nil {
		i.UpdateNodeStyles()
		return
	}
	app.updateStylesNow(i.outerSelf(), true)
}

// OnCompose composes and mounts any children of the item.
func (i *ListItem) OnCompose(event *Compose) {
	widgetComposeDirect(i, event)
}

// OnClick posts a child-clicked message to the parent ListView (Python's
// _on_click).
func (i *ListItem) OnClick(_ *Click) {
	i.PostMessage(NewListItemChildClicked(i))
}

// OnEnter stops the event and updates the "-hovered" class (Python's
// on_enter_or_leave).
func (i *ListItem) OnEnter(event *Enter) {
	if event != nil {
		event.Stop()
	}
	i.setListClass(i.IsMouseOver(), "-hovered")
}

// OnLeave stops the event and updates the "-hovered" class (Python's
// on_enter_or_leave).
func (i *ListItem) OnLeave(event *Leave) {
	if event != nil {
		event.Stop()
	}
	i.setListClass(i.IsMouseOver(), "-hovered")
}

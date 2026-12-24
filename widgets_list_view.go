package textual

import (
	"fmt"
	"reflect"

	txbinding "github.com/chhongzh/go-textualize/binding"
	txcss "github.com/chhongzh/go-textualize/css"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// widgets_list_view.go is a faithful Go port of textual/widgets/_list_view.py.
//
// ListView is a vertical scrolling list of ListItem widgets which may be
// highlighted and selected with the mouse or keyboard.
//
// Go conventions:
//   - Optional integers (Python's `int | None`) are represented at the public
//     API as *int, with nil meaning None. Internally reactives use the
//     comparable widgetOptInt so that assigning an equal value does not fire
//     watchers (mirroring Python's value equality).
//   - Methods that mount widgets return (*AwaitMount, error); methods that
//     remove widgets return *AwaitRemove / *AwaitComplete.
//   - Subclass overrides of ValidateIndex/WatchIndex are dispatched through
//     typed domOverride interfaces.

// ---------------------------------------------------------------------------
// Optional value helpers (shared by the list/log/progress widgets)
// ---------------------------------------------------------------------------

// widgetOptInt is a comparable representation of Python's `int | None`.
type widgetOptInt struct {
	value int
	valid bool
}

// widgetOptIntOf returns a valid widgetOptInt holding value.
func widgetOptIntOf(value int) widgetOptInt {
	return widgetOptInt{value: value, valid: true}
}

// widgetOptIntOfPtr converts an optional int pointer to a widgetOptInt.
func widgetOptIntOfPtr(value *int) widgetOptInt {
	if value == nil {
		return widgetOptInt{}
	}
	return widgetOptInt{value: *value, valid: true}
}

// pointer returns a copy of the value as an optional int pointer.
func (o widgetOptInt) pointer() *int {
	if !o.valid {
		return nil
	}
	value := o.value
	return &value
}

// widgetOptFloat is a comparable representation of Python's `float | None`.
type widgetOptFloat struct {
	value float64
	valid bool
}

// widgetOptFloatOf returns a valid widgetOptFloat holding value.
func widgetOptFloatOf(value float64) widgetOptFloat {
	return widgetOptFloat{value: value, valid: true}
}

// widgetOptFloatOfPtr converts an optional float pointer to a widgetOptFloat.
func widgetOptFloatOfPtr(value *float64) widgetOptFloat {
	if value == nil {
		return widgetOptFloat{}
	}
	return widgetOptFloat{value: *value, valid: true}
}

// pointer returns a copy of the value as an optional float pointer.
func (o widgetOptFloat) pointer() *float64 {
	if !o.valid {
		return nil
	}
	value := o.value
	return &value
}

var listItemPtrType = reflect.TypeOf((*ListItem)(nil))

// appendWidgetChildren appends value to children, flattening slices of
// widget values ([]any, []*Widget, []*ListItem) as Python's *children and
// iterable arguments do.
func appendWidgetChildren(children []any, value any) []any {
	switch typed := value.(type) {
	case []any:
		for _, child := range typed {
			children = appendWidgetChildren(children, child)
		}
		return children
	case []*Widget:
		for _, child := range typed {
			children = appendWidgetChildren(children, child)
		}
		return children
	case []*ListItem:
		for _, child := range typed {
			children = appendWidgetChildren(children, child)
		}
		return children
	}
	return append(children, value)
}

// ---------------------------------------------------------------------------
// Class-level configuration
// ---------------------------------------------------------------------------

// ListViewDefaultCSS is the DEFAULT_CSS of ListView (Python's
// ListView.DEFAULT_CSS).
const ListViewDefaultCSS = `
    ListView {
        background: $surface;
        & > ListItem {
            color: $foreground;
            height: auto;
            overflow: hidden hidden;
            width: 1fr;

            &.-hovered {
                background: $block-hover-background;
            }

            &.-highlight {
                color: $block-cursor-blurred-foreground;
                background: $block-cursor-blurred-background;
                text-style: $block-cursor-blurred-text-style;
            }
        }

        &:focus {
            background-tint: $foreground 5%;
            & > ListItem.-highlight {
                color: $block-cursor-foreground;
                background: $block-cursor-background;
                text-style: $block-cursor-text-style;
            }
        }

    }
    `

// ListView binding descriptions and cursor actions.
const (
	listViewBindingSelect         = "Select"
	listViewBindingActionCursorUp = "cursor_up"
	listViewBindingActionDown     = "cursor_down"
)

// listViewBindings returns the BINDINGS of ListView (Python's ListView.BINDINGS).
func listViewBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "enter", Action: "select_cursor", Description: listViewBindingSelect, Show: false},
		txbinding.Binding{Key: "up", Action: listViewBindingActionCursorUp, Description: "Cursor up", Show: false},
		txbinding.Binding{Key: "down", Action: listViewBindingActionDown, Description: "Cursor down", Show: false},
	}
}

func init() {
	css := ListViewDefaultCSS
	canFocus := true
	canFocusChildren := false
	allowMaximize := true
	RegisterWidgetClass(&ListView{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         listViewBindings(),
		CanFocus:         &canFocus,
		CanFocusChildren: &canFocusChildren,
		AllowMaximize:    &allowMaximize,
	})
	RegisterMessageMeta((*ListViewHighlighted)(nil), MessageMeta{
		Bubble:             true,
		AllowSelectorMatch: []string{"item"},
		HandlerName:        "on_list_view_highlighted",
	})
	RegisterMessageMeta((*ListViewSelected)(nil), MessageMeta{
		Bubble:             true,
		AllowSelectorMatch: []string{"item"},
		HandlerName:        "on_list_view_selected",
	})
}

// ---------------------------------------------------------------------------
// ListView messages
// ---------------------------------------------------------------------------

// ListViewHighlighted is posted when the highlighted item changes (Python's
// ListView.Highlighted).
type ListViewHighlighted struct {
	Message
	// ListView is the view that contains the item highlighted.
	ListView *ListView
	// Item is the highlighted item, or nil if no item is highlighted.
	Item *ListItem
}

// NewListViewHighlighted creates a Highlighted message.
func NewListViewHighlighted(listView *ListView, item *ListItem) *ListViewHighlighted {
	message := &ListViewHighlighted{ListView: listView, Item: item}
	InitMessage(message)
	return message
}

// Control returns the view that contains the item highlighted.
func (m *ListViewHighlighted) Control() any {
	if m == nil {
		return nil
	}
	return m.ListView
}

// ListViewSelected is posted when a list item is selected, e.g. when enter is
// pressed on it (Python's ListView.Selected).
type ListViewSelected struct {
	Message
	// ListView is the view that contains the item selected.
	ListView *ListView
	// Item is the selected item.
	Item *ListItem
	// Index is the index of the selected item.
	Index int
}

// NewListViewSelected creates a Selected message.
func NewListViewSelected(listView *ListView, item *ListItem, index int) *ListViewSelected {
	message := &ListViewSelected{ListView: listView, Item: item, Index: index}
	InitMessage(message)
	return message
}

// Control returns the view that contains the item selected.
func (m *ListViewSelected) Control() any {
	if m == nil {
		return nil
	}
	return m.ListView
}

// ---------------------------------------------------------------------------
// ListView options
// ---------------------------------------------------------------------------

// listViewConfig holds the keyword arguments of ListView.__init__.
type listViewConfig struct {
	initialIndex *int
	initialSet   bool
}

// ListViewOption configures a ListView created with NewListView.
type ListViewOption func(*listViewConfig)

// WithListViewInitialIndex sets the index that should be highlighted when the
// list is first mounted (Python's initial_index). Passing nil highlights
// nothing initially (Python's initial_index=None).
func WithListViewInitialIndex(index *int) ListViewOption {
	return func(config *listViewConfig) {
		config.initialSet = true
		config.initialIndex = cloneIntPointer(index)
	}
}

// cloneIntPointer returns a copy of an optional int pointer.
func cloneIntPointer(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

// cloneFloatPointer returns a copy of an optional float pointer.
func cloneFloatPointer(value *float64) *float64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

// ---------------------------------------------------------------------------
// ListView
// ---------------------------------------------------------------------------

// ListView is a vertical list view widget (Python's ListView, a subclass of
// VerticalScroll).
type ListView struct {
	VerticalScroll

	indexReactive *txreactive.Reactive[widgetOptInt]
	initialIndex  *int
}

// NewListView creates a ListView.
//
// Each argument may be a ListItem (or a slice of ListItems), a ListViewOption
// (e.g. WithListViewInitialIndex), or a WidgetOption (name, id, classes,
// disabled, children). As in Python, initial_index defaults to 0.
func NewListView(options ...any) *ListView {
	list := &ListView{}
	list.initListView(list, options...)
	return list
}

// Init initializes the embedded ListView for a type that embeds it (Python's
// ListView.__init__ hook for subclasses).
func (l *ListView) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	l.initListView(owner, widgetOptionsAny(options)...)
}

// initListView initialises a ListView (or a type embedding it).
func (l *ListView) initListView(owner any, options ...any) {
	config := listViewConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	children := make([]any, 0)
	for _, option := range options {
		switch value := option.(type) {
		case ListViewOption:
			if value != nil {
				value(&config)
			}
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
	l.Widget.Init(owner, widgetOptions...)

	if config.initialSet {
		l.initialIndex = config.initialIndex
	} else {
		zero := 0
		l.initialIndex = &zero
	}

	l.indexReactive = txreactive.NewReactiveDescriptor(widgetOptInt{}, txreactive.WithReactiveInit(false))
	l.indexReactive.Validate(func(value widgetOptInt) widgetOptInt {
		return l.dispatchValidateIndex(value)
	})
	_ = l.indexReactive.Watch(func(oldValue, value widgetOptInt) {
		l.dispatchWatchIndex(oldValue, value)
	})
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = l.indexReactive.Bind(host, "index")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (l *ListView) DOMCSSTypeName() string { return "ListView" }

// DOMDefaultCSS returns the DEFAULT_CSS of ListView.
func (l *ListView) DOMDefaultCSS() string { return ListViewDefaultCSS }

// DOMBindings returns the keyboard bindings of ListView.
func (l *ListView) DOMBindings() []txbinding.BindingType { return listViewBindings() }

// DOMCanFocus returns can_focus=True.
func (l *ListView) DOMCanFocus() bool { return true }

// DOMCanFocusChildren returns can_focus_children=False.
func (l *ListView) DOMCanFocusChildren() bool { return false }

// DOMAllowMaximize returns ALLOW_MAXIMIZE=True.
func (l *ListView) DOMAllowMaximize() bool { return true }

// ownerNode returns the outer widget object (used for dynamic dispatch).
func (l *ListView) ownerNode() any {
	if dn := domNodeOf(l); dn != nil {
		if owner := dn.Owner(); owner != nil {
			return owner
		}
	}
	return l
}

// ---------------------------------------------------------------------------
// Reactive accessors and hooks
// ---------------------------------------------------------------------------

// Index returns the index of the currently highlighted item, or nil if no
// item is highlighted (Python's index reactive).
func (l *ListView) Index() *int {
	if l == nil || l.indexReactive == nil {
		return nil
	}
	return l.indexReactive.Get().pointer()
}

// SetIndex sets the index of the currently highlighted item.
func (l *ListView) SetIndex(index *int) error {
	if l == nil || l.indexReactive == nil {
		return nil
	}
	return l.indexReactive.Set(widgetOptIntOfPtr(index))
}

// IndexReactive returns the bound index reactive descriptor.
func (l *ListView) IndexReactive() *txreactive.Reactive[widgetOptInt] { return l.indexReactive }

// dispatchValidateIndex invokes a subclass ValidateIndex override when
// present, otherwise the base ValidateIndex.
func (l *ListView) dispatchValidateIndex(value widgetOptInt) widgetOptInt {
	index := value.pointer()
	owner := l.ownerNode()
	if override, ok := owner.(interface{ ValidateIndex(*int) *int }); ok {
		return widgetOptIntOfPtr(override.ValidateIndex(index))
	}
	if override, ok := owner.(interface{ ValidateIndex(*int) int }); ok {
		return widgetOptIntOf(override.ValidateIndex(index))
	}
	return widgetOptIntOfPtr(l.ValidateIndex(index))
}

// dispatchWatchIndex invokes a subclass WatchIndex override when present,
// otherwise the base WatchIndex.
func (l *ListView) dispatchWatchIndex(oldValue, newValue widgetOptInt) {
	oldIndex := oldValue.pointer()
	newIndex := newValue.pointer()
	owner := l.ownerNode()
	if override, ok := owner.(interface{ WatchIndex(*int, *int) }); ok {
		override.WatchIndex(oldIndex, newIndex)
		return
	}
	l.WatchIndex(oldIndex, newIndex)
}

// ValidateIndex clamps the index to the valid range, or returns nil if there
// is nothing to highlight (Python's validate_index).
func (l *ListView) ValidateIndex(index *int) *int {
	nodes := l.Children()
	if index == nil || len(nodes) == 0 {
		return nil
	}
	value := *index
	if value < 0 {
		zero := 0
		return &zero
	}
	if value >= len(nodes) {
		last := len(nodes) - 1
		return &last
	}
	cloned := value
	return &cloned
}

// isValidIndex reports whether index is a valid index into the children.
func (l *ListView) isValidIndex(index *int) bool {
	if index == nil {
		return false
	}
	return *index >= 0 && *index < len(l.Children())
}

// WatchIndex updates the highlighting when the index changes (Python's
// watch_index).
func (l *ListView) WatchIndex(oldIndex, newIndex *int) {
	nodes := l.Children()
	if newIndex != nil && *newIndex >= 0 && *newIndex < len(nodes) {
		selectedWidget := widgetOf(nodes[*newIndex])
		scroll := func() {
			l.ScrollToWidget(nodes[*newIndex], WithScrollAnimate(false))
		}
		if selectedWidget == nil || selectedWidget.Region().IsZero() {
			// Call after refresh to permit a refresh operation.
			l.CallAfterRefresh(scroll)
		} else {
			scroll()
		}
	}

	if l.isValidIndex(oldIndex) {
		if oldChild := listItemFromNode(nodes[*oldIndex]); oldChild != nil {
			_ = oldChild.SetHighlighted(false)
		}
	}

	if newIndex != nil && *newIndex >= 0 && *newIndex < len(nodes) {
		childWidget := widgetOf(nodes[*newIndex])
		if childWidget != nil && !childWidget.Disabled() {
			if newChild := listItemFromNode(nodes[*newIndex]); newChild != nil {
				_ = newChild.SetHighlighted(true)
			}
			message := NewListViewHighlighted(l, listItemFromNode(nodes[*newIndex]))
			message.SetSender(&l.MessagePump)
			l.PostMessage(message)
			return
		}
	}
	message := NewListViewHighlighted(l, nil)
	message.SetSender(&l.MessagePump)
	l.PostMessage(message)
}

// ---------------------------------------------------------------------------
// Children and highlighting
// ---------------------------------------------------------------------------

// listItemFromNode returns the *ListItem view of a child node (including a
// subclass embedding ListItem), or nil.
func listItemFromNode(node any) *ListItem {
	if node == nil {
		return nil
	}
	if item, ok := node.(*ListItem); ok {
		return item
	}
	for _, typeNode := range buildTypeChain(node) {
		if typeNode.typ != listItemPtrType {
			continue
		}
		if typeNode.val.IsValid() && typeNode.val.CanInterface() {
			if item, ok := typeNode.val.Interface().(*ListItem); ok {
				return item
			}
		}
	}
	return nil
}

// listViewItems returns the direct children that are ListItems.
func (l *ListView) listViewItems() []*ListItem {
	nodes := l.Children()
	items := make([]*ListItem, 0, len(nodes))
	for _, node := range nodes {
		if item := listItemFromNode(node); item != nil {
			items = append(items, item)
		}
	}
	return items
}

// HighlightedChild returns the currently highlighted ListItem, or nil if
// nothing is highlighted (Python's highlighted_child).
func (l *ListView) HighlightedChild() *ListItem {
	index := l.Index()
	nodes := l.Children()
	if index == nil || *index < 0 || *index >= len(nodes) {
		return nil
	}
	return listItemFromNode(nodes[*index])
}

// PostRegister adds the widget's default CSS, mounts children supplied at
// construction time during registration, and selects the initial index.
//
// The Go message pump starts a child widget's own pump as soon as it is
// registered. Mounting the initial children on the registering pump (rather
// than later on each child's own pump) keeps registration and initial styles
// serialized with the screen pump's startup focus/style work; without this,
// several ListItem pumps can mutate the shared stylesheet concurrently.
// Child pumps started during an already-running app are additionally held
// until the screen pump has processed its pending startup messages (notably
// ScreenResume, which refreshes styles for the whole screen), so they cannot
// read widget styles while the screen pump writes them. Children produced by
// a subclass Compose method still mount through the normal Compose path.
func (l *ListView) PostRegister(app any) {
	l.Widget.PostRegister(app)
	hadPending := len(l.pendingChildren) > 0
	startedDefer, appBase := listViewPostRegisterMount(l, app)
	if hadPending {
		l.applyInitialIndex()
		if startedDefer && appBase != nil {
			// Apply the highlighted item's styles before child pumps start.
			appBase.updateStylesNow(l.outerSelf(), true)
		}
	}
}

// widgetDirectMount registers widgets below owner without scheduling the
// AwaitMount callbacks that Widget.Mount queues on the parent's pump. Those
// callbacks call Parent.Refresh from the widget pump, which can trigger a full
// compositor layout concurrently with the screen pump's layout. Callers are
// responsible for refreshing the parent and new children once registration is
// complete.
func widgetDirectMount(owner any, widgets []any) error {
	w := widgetOf(owner)
	if w == nil {
		return NewWidgetError(fmt.Sprintf("Can't mount %s; expected a Widget instance", widgetRepr(owner)))
	}
	if len(widgets) == 0 || w.IsClosing() || w.IsPruning() {
		return nil
	}
	if !w.IsAttached() {
		return NewMountError(fmt.Sprintf("Can't mount widget(s) before %s is mounted", widgetRepr(owner)))
	}
	counts := map[string]int{}
	order := make([]string, 0, len(widgets))
	for _, widget := range widgets {
		wd := widgetOf(widget)
		if wd == nil || !wd.HasID() {
			continue
		}
		id := wd.ID()
		if counts[id] == 0 {
			order = append(order, id)
		}
		counts[id]++
	}
	for _, id := range order {
		if count := counts[id]; count > 1 {
			return NewMountError(fmt.Sprintf(
				"Tried to insert %d widgets with the same ID %s. Widget IDs must be unique.",
				count, txpycompat.StrRepr(id),
			))
		}
	}
	if _, err := w.registerWidgets(w.outerSelf(), widgets, nil, nil); err != nil {
		return err
	}
	// Python's AwaitMount.__await__ calls parent.refresh(layout=True) once the
	// mounted widgets are ready. Direct mounting bypasses AwaitMount, so
	// request the equivalent layout refresh here; this invalidates cached
	// auto-dimension measurements computed before the children existed.
	w.Refresh(WithDOMRefreshLayout(true))
	for _, widget := range widgets {
		if dn := domNodeOf(widget); dn != nil && dn.HasOrderStyle() {
			dn.UpdateNodeStyles()
		}
	}
	return nil
}

// widgetDeferredStartScope opens a deferred-start scope for owner when the
// app is already running and no outer deferred scope is active. Child pumps
// registered while the scope is open are started by endDeferredStarts.
func widgetDeferredStartScope(owner any, app any) (bool, *App, *MessagePump) {
	w := widgetOf(owner)
	if w == nil {
		return false, widgetUnderlyingApp(app), nil
	}
	appBase := widgetUnderlyingApp(app)
	if appBase == nil {
		appBase = widgetUnderlyingApp(w.App())
	}
	var pump *MessagePump
	if appBase != nil {
		if screen := w.Screen(); screen != nil {
			pump = screenPumpOf(screen)
		}
	}
	if appBase == nil || pump == nil {
		return false, appBase, pump
	}
	appBase.deferredStartMu.Lock()
	startup := appBase.startupFinished
	depth := appBase.deferStartDepth
	appBase.deferredStartMu.Unlock()
	if startup && depth == 0 {
		appBase.beginDeferredStarts()
		return true, appBase, pump
	}
	return false, appBase, pump
}

// widgetScheduleDeferredEnd schedules endDeferredStarts on the screen pump
// after the next refresh so pending screen messages (notably ScreenResume,
// which refreshes the whole screen's styles) run before child pumps start.
func widgetScheduleDeferredEnd(app *App, pump *MessagePump) {
	if app == nil {
		return
	}
	if pump == nil || !pump.CallAfterRefresh(func() { app.endDeferredStarts() }) {
		app.endDeferredStarts()
	}
}

// widgetPumpRunningOrStarting reports whether a pump has a live message
// processing goroutine (it may not have set its running flag yet).
func widgetPumpRunningOrStarting(pump *MessagePump) bool {
	if pump == nil {
		return false
	}
	pump.mu.Lock()
	defer pump.mu.Unlock()
	return pump.running || pump.taskCh != nil
}

// widgetComposeDirect composes and mounts a widget's children without using
// Widget.Mount's AwaitMount callbacks. Child pump startup is deferred until
// all children have been registered and styled.
func widgetComposeDirect(owner any, event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	widgetComposeOnScreenPump(owner)
}

// widgetComposeOnScreenPump performs the composition and mounting, deferring
// child pump startup until all children have been registered and styled.
func widgetComposeOnScreenPump(owner any) {
	w := widgetOf(owner)
	if w == nil {
		return
	}
	started, appBase, _ := widgetDeferredStartScope(owner, w.App())
	widgets := append([]any(nil), w.pendingChildren...)
	w.pendingChildren = nil
	composed, err := ComposeWidgets(w.outerSelf())
	if err != nil {
		if started && appBase != nil {
			appBase.endDeferredStarts()
		}
		w.handleException(fmt.Errorf("%s compose() method returned an invalid result; %w", widgetRepr(w), err))
		return
	}
	widgets = append(widgets, composed...)
	w.ExtendCompose(widgets)
	if len(widgets) > 0 {
		if err := widgetDirectMount(w.outerSelf(), widgets); err != nil {
			w.handleException(err)
		}
	}
	if started && appBase != nil {
		appBase.endDeferredStarts()
	}
}

// widgetDeferSubtreeAfterScreenResume removes a widget subtree from the app's
// startup deferred-start list and starts those pumps from a screen-pump
// callback. ScreenResume is already queued ahead of this callback, so the
// screen's full style refresh completes before the pumps begin.
func widgetDeferSubtreeAfterScreenResume(owner any, app *App) {
	if app == nil {
		return
	}
	app.CallNext(func() {
		dn := domNodeOf(owner)
		if dn == nil {
			return
		}
		nodes := dn.WalkChildren(true, false)
		app.deferredStartMu.Lock()
		if len(app.deferredStarts) > 0 && len(nodes) > 0 {
			kept := make([]any, 0, len(app.deferredStarts))
			for _, queued := range app.deferredStarts {
				inSubtree := false
				for _, node := range nodes {
					if widgetSame(queued, node) {
						inSubtree = true
						break
					}
				}
				if !inSubtree {
					kept = append(kept, queued)
				}
			}
			app.deferredStarts = kept
		}
		app.deferredStartMu.Unlock()
		start := func() {
			for _, node := range nodes {
				if widgetOf(node) != nil {
					app.startWidgetMessages(node)
				}
			}
		}
		screen := widgetOf(owner).Screen()
		pump := screenPumpOf(screen)
		if pump == nil || !pump.CallAfterRefresh(start) {
			start()
		}
	})
}

// listViewPostRegisterMount eagerly mounts pending children and defers the
// widget's own pump (and child pumps) until the screen pump has processed its
// pending messages.
func listViewPostRegisterMount(owner any, app any) (bool, *App) {
	w := widgetOf(owner)
	if w == nil {
		return false, widgetUnderlyingApp(app)
	}
	appBase := widgetUnderlyingApp(app)
	if appBase == nil {
		appBase = widgetUnderlyingApp(w.App())
	}
	startupFinished := true
	if appBase != nil {
		appBase.deferredStartMu.Lock()
		startupFinished = appBase.startupFinished
		appBase.deferredStartMu.Unlock()
	}
	if !startupFinished {
		if pending := append([]any(nil), w.pendingChildren...); len(pending) > 0 {
			w.pendingChildren = nil
			if err := widgetDirectMount(owner, pending); err != nil {
				w.handleException(err)
			}
		}
		widgetDeferSubtreeAfterScreenResume(owner, appBase)
		return false, appBase
	}
	startedDefer, appBase, pump := widgetDeferredStartScope(owner, app)
	if pending := append([]any(nil), w.pendingChildren...); len(pending) > 0 {
		w.pendingChildren = nil
		if err := widgetDirectMount(owner, pending); err != nil {
			w.handleException(err)
		}
	}
	if startedDefer {
		widgetScheduleDeferredEnd(appBase, pump)
	}
	return startedDefer, appBase
}

// applyInitialIndex selects the initial index, skipping disabled items
// (Python's ListView._on_mount).
func (l *ListView) applyInitialIndex() {
	children := l.Children()
	if l.initialIndex == nil || len(children) == 0 {
		return
	}
	index := *l.initialIndex
	if index >= len(children) {
		index = 0
	}
	// Python indexes self._nodes[index], which supports negative indices;
	// self._nodes[index].disabled may therefore inspect a trailing item.
	nodeIndex := index
	if nodeIndex < 0 {
		if normalized := nodeIndex + len(children); normalized >= 0 {
			nodeIndex = normalized
		} else {
			nodeIndex %= len(children)
			if nodeIndex < 0 {
				nodeIndex += len(children)
			}
		}
	}
	if child := widgetOf(children[nodeIndex]); child != nil && child.Disabled() {
		for candidateIndex, node := range txpycompat.LoopFromIndex(children, index, 1, true) {
			candidate := widgetOf(node)
			if candidate != nil && !candidate.Disabled() {
				index = candidateIndex
				break
			}
		}
	}
	// SetIndex clamps a still-negative initial index to 0 (Python's
	// validate_index).
	_ = l.SetIndex(&index)
}

// OnCompose composes and mounts the ListView's children.
func (l *ListView) OnCompose(event *Compose) {
	widgetComposeDirect(l, event)
}

// OnMount ensures the ListView is fully settled after mounting and selects
// the initial index (Python's _on_mount).
func (l *ListView) OnMount(_ *Mount) {
	l.applyInitialIndex()
}

// ---------------------------------------------------------------------------
// List manipulation
// ---------------------------------------------------------------------------

// Extend appends multiple new ListItems to the end of the ListView (Python's
// extend).
func (l *ListView) Extend(items ...*ListItem) (*AwaitMount, error) {
	widgets := make([]any, 0, len(items))
	for _, item := range items {
		if item != nil {
			widgets = append(widgets, item)
		}
	}
	return l.Mount(widgets)
}

// Append appends a new ListItem to the end of the ListView (Python's append).
func (l *ListView) Append(item *ListItem) (*AwaitMount, error) {
	return l.Extend(item)
}

// Clear removes all items from the ListView (Python's clear).
func (l *ListView) Clear() *AwaitRemove {
	awaitRemove := l.RemoveChildren("ListItem")
	_ = l.SetIndex(nil)
	// Return an awaitable which waits for the removal tasks only: the core
	// App.Prune schedules its post-remove refresh on the app pump (CallNext),
	// and awaiting the same AwaitRemove from another goroutine would invoke
	// that refresh concurrently with rendering.
	return listViewWaitOnlyAwaitRemove(awaitRemove)
}

// listViewWaitOnlyAwaitRemove returns an AwaitRemove that only waits for the
// removal tasks, leaving any scheduled post-remove callback to the pump which
// already owns it.
func listViewWaitOnlyAwaitRemove(awaitRemove *AwaitRemove) *AwaitRemove {
	if awaitRemove == nil {
		return nil
	}
	return &AwaitRemove{
		Tasks:  append([]txreactive.Awaitable(nil), awaitRemove.Tasks...),
		Caller: awaitRemove.Caller,
	}
}

// listViewAwaitRemovalTasks waits for the removal tasks of an AwaitRemove
// without invoking its PostRemove callback (which must run on the app pump).
func listViewAwaitRemovalTasks(awaitRemove *AwaitRemove) error {
	if awaitRemove == nil {
		return nil
	}
	for _, task := range awaitRemove.Tasks {
		if task == nil {
			continue
		}
		if err := task.Await(); err != nil {
			return err
		}
	}
	return nil
}

// runOnScreenPump runs fn serialized with the screen's layout and render work
// when the widget is attached to a running app (otherwise it runs fn
// directly).
func (l *ListView) runOnScreenPump(fn func()) {
	if fn == nil {
		return
	}
	screen := l.Screen()
	app := widgetUnderlyingApp(l.App())
	if screen == nil || app == nil {
		fn()
		return
	}
	appRunOnScreenPump(screen, fn)
}

// Insert inserts new ListItems at the specified index (Python's insert).
func (l *ListView) Insert(index int, items ...*ListItem) (*AwaitMount, error) {
	widgets := make([]any, 0, len(items))
	for _, item := range items {
		if item != nil {
			widgets = append(widgets, item)
		}
	}
	return l.Mount(widgets, WithMountBefore(index))
}

// Pop removes the last ListItem, or the ListItem at index, from the ListView
// (Python's pop). A nil index removes the last item.
//
// It returns an error when the list is empty (Python raises IndexError("pop
// from empty list")).
func (l *ListView) Pop(index ...int) (*AwaitComplete, error) {
	items := l.listViewItems()
	if len(items) == 0 {
		return nil, fmt.Errorf("pop from empty list")
	}
	requested := -1
	if len(index) > 0 {
		requested = index[0]
	}
	normalized := requested
	if normalized < 0 {
		normalized += len(items)
	}
	if normalized < 0 || normalized >= len(items) {
		return nil, txcss.ErrListIndexOutOfRange
	}
	itemToRemove := items[normalized]

	complete := NewAwaitComplete(func() error {
		if err := listViewAwaitRemovalTasks(itemToRemove.Remove()); err != nil {
			return err
		}
		l.runOnScreenPump(func() {
			if current := l.Index(); current != nil {
				if normalized < *current {
					next := *current - 1
					_ = l.SetIndex(&next)
				} else if normalized == *current {
					oldIndex := *current
					// Force a re-validation of the index.
					_ = l.SetIndex(&oldIndex)
					// If the index hasn't changed, the watcher won't be called,
					// but we need to update the highlighted item.
					if after := l.Index(); after != nil && oldIndex == *after {
						value := widgetOptIntOf(oldIndex)
						l.dispatchWatchIndex(value, value)
					}
				}
			}
		})
		return nil
	})
	return complete, nil
}

// RemoveItems removes ListItems from the ListView by indices (Python's
// remove_items).
func (l *ListView) RemoveItems(indices []int) *AwaitComplete {
	items := l.listViewItems()
	itemCount := len(items)
	itemsToRemove := make([]any, 0, len(indices))
	normalizedIndices := make(map[int]struct{}, len(indices))
	for _, index := range indices {
		normalized := index
		if normalized < 0 {
			normalized += itemCount
		}
		if normalized < 0 || normalized >= itemCount {
			return NewAwaitComplete(func() error { return txcss.ErrListIndexOutOfRange })
		}
		itemsToRemove = append(itemsToRemove, items[normalized])
		normalizedIndices[normalized] = struct{}{}
	}

	return NewAwaitComplete(func() error {
		if err := listViewAwaitRemovalTasks(l.RemoveChildren(itemsToRemove)); err != nil {
			return err
		}
		l.runOnScreenPump(func() {
			if current := l.Index(); current != nil {
				removedBeforeHighlighted := 0
				for index := range normalizedIndices {
					if index < *current {
						removedBeforeHighlighted++
					}
				}
				if removedBeforeHighlighted > 0 {
					next := *current - removedBeforeHighlighted
					_ = l.SetIndex(&next)
				} else if _, removed := normalizedIndices[*current]; removed {
					oldIndex := *current
					// Force a re-validation of the index.
					_ = l.SetIndex(&oldIndex)
					// If the index hasn't changed, the watcher won't be called,
					// but we need to update the highlighted item.
					if after := l.Index(); after != nil && oldIndex == *after {
						value := widgetOptIntOf(oldIndex)
						l.dispatchWatchIndex(value, value)
					}
				}
			}
		})
		return nil
	})
}

// Len returns the number of items in the list view (Python's __len__).
func (l *ListView) Len() int {
	if l == nil {
		return 0
	}
	return len(l.Children())
}

// ---------------------------------------------------------------------------
// Actions and events
// ---------------------------------------------------------------------------

// ActionSelectCursor selects the current item in the list (Python's
// action_select_cursor).
func (l *ListView) ActionSelectCursor() {
	selectedChild := l.HighlightedChild()
	if selectedChild == nil {
		return
	}
	index := 0
	if current := l.Index(); current != nil {
		index = *current
	}
	l.PostMessage(NewListViewSelected(l, selectedChild, index))
}

// ActionCursorDown highlights the next item in the list (Python's
// action_cursor_down).
func (l *ListView) ActionCursorDown() {
	if l.Index() == nil {
		if len(l.Children()) > 0 {
			zero := 0
			_ = l.SetIndex(&zero)
		}
		return
	}
	index := *l.Index()
	for candidateIndex, node := range txpycompat.LoopFromIndex(l.Children(), index, 1, false) {
		candidate := widgetOf(node)
		if candidate != nil && !candidate.Disabled() {
			_ = l.SetIndex(&candidateIndex)
			break
		}
	}
}

// ActionCursorUp highlights the previous item in the list (Python's
// action_cursor_up).
func (l *ListView) ActionCursorUp() {
	if l.Index() == nil {
		if children := l.Children(); len(children) > 0 {
			last := len(children) - 1
			_ = l.SetIndex(&last)
		}
		return
	}
	index := *l.Index()
	for candidateIndex, node := range txpycompat.LoopFromIndex(l.Children(), index, -1, false) {
		candidate := widgetOf(node)
		if candidate != nil && !candidate.Disabled() {
			_ = l.SetIndex(&candidateIndex)
			break
		}
	}
}

// OnListItemChildClicked selects a clicked item and focuses the list (Python's
// _on_list_item__child_clicked).
func (l *ListView) OnListItemChildClicked(event *ListItemChildClicked) {
	if event == nil {
		return
	}
	event.Stop()
	l.Focus()
	children := l.Children()
	found := -1
	for index, child := range children {
		if widgetSame(child, event.Item) {
			found = index
			break
		}
	}
	if found < 0 {
		return
	}
	_ = l.SetIndex(&found)
	selectedIndex := found
	if current := l.Index(); current != nil {
		selectedIndex = *current
	}
	l.PostMessage(NewListViewSelected(l, event.Item, selectedIndex))
}

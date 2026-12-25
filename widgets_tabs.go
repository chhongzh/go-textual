package textual

import (
	"fmt"
	"reflect"
	"sync"
	"time"

	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcss "github.com/chhongzh/go-textualize/css"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txkeys "github.com/chhongzh/go-textualize/keys"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// ---------------------------------------------------------------------------
// Await helpers
// ---------------------------------------------------------------------------

// tabsWaitPump waits for pump to process a call_later callback, which ensures
// any pending call_next callbacks queued ahead of it have run. It is a no-op
// when pump is not running or when called from the pump's own goroutine.
func tabsWaitPump(pump *MessagePump) {
	if pump == nil || !pump.IsRunning() || currentActiveMessagePump() == pump {
		return
	}
	done := make(chan struct{})
	var once sync.Once
	if !pump.CallLater(func() { once.Do(func() { close(done) }) }) {
		return
	}
	select {
	case <-done:
	case <-pump.Done():
	case <-time.After(5 * time.Second):
	}
}

// tabsWaitMounted waits for the widgets in awaitMount to finish mounting.
//
// Unlike AwaitMount.Await it does not refresh the parent: Widget.Mount already
// schedules AwaitMount.Await on the parent's message pump via call_next, which
// performs that refresh on the pump goroutine. Refreshing the parent from the
// awaiting goroutine as well would race with the pump.
func tabsWaitMounted(awaitMount *AwaitMount) error {
	if awaitMount == nil {
		return nil
	}
	for _, widget := range awaitMount.Widgets {
		dn := domNodeOf(widget)
		if dn == nil || dn.IsMounted() || !dn.IsRunning() {
			continue
		}
		select {
		case <-dn.MountedEvent():
		case <-dn.Done():
		}
	}
	if awaitMount.Parent != nil {
		tabsWaitPump(&awaitMount.Parent.MessagePump)
	}
	return nil
}

// tabsAwaitRemove waits for the tasks of an AwaitRemove to finish (the removed
// nodes' message loops exiting). The post-remove callback is run by the app's
// call_next callback on the app message pump, so it is not invoked here.
func tabsAwaitRemove(app any, awaitRemove *AwaitRemove) error {
	if awaitRemove == nil {
		return nil
	}
	var firstErr error
	for _, task := range awaitRemove.Tasks {
		if task == nil {
			continue
		}
		if err := task.Await(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if dn := domNodeOf(app); dn != nil {
		tabsWaitPump(&dn.MessagePump)
	}
	return firstErr
}

// tabsPrune prunes nodes from the DOM and waits for the removal to complete.
// It calls App.Prune directly because DOMQuery.Remove cannot invoke the
// variadic App.Prune through reflection.
func tabsPrune(app any, nodes []any, parent any) error {
	if len(nodes) == 0 {
		return nil
	}
	if pruner, ok := app.(interface {
		Prune(nodes []any, parent ...any) *AwaitRemove
	}); ok {
		return tabsAwaitRemove(app, pruner.Prune(nodes, parent))
	}
	for _, node := range nodes {
		widget := widgetOf(node)
		if widget == nil {
			continue
		}
		if err := tabsAwaitRemove(app, widget.Remove()); err != nil {
			return err
		}
	}
	return nil
}

// tabsWatchDisabled implements Widget.watch_disabled for Tab and TabPane.
//
// Python's Widget.watch_disabled blurs the focused widget only when the
// disabled widget is an ancestor of the focused widget. The shared
// Widget.WatchDisabled tests that relationship in the opposite direction, so
// disabling a tab would blur its parent Tabs (losing keyboard focus); this
// helper applies Python's semantics.
func tabsWatchDisabled(w *Widget, disabled bool) {
	if w == nil {
		return
	}
	if disabled && w.MouseHover() {
		if app := w.App(); app != nil {
			if provider, ok := app.(interface{ MouseOver() any }); ok {
				if mouseOver := provider.MouseOver(); mouseOver != nil {
					w.queue.put(NewLeave(mouseOver))
				}
			}
		}
	}
	if disabled {
		tabsBlurFocusedDescendant(w)
	}
	w.UpdateNodeStyles()
}

// tabsBlurFocusedDescendant blurs the focused widget when it is a descendant of
// w, mirroring Python's Widget.watch_disabled semantics for tabs.
func tabsBlurFocusedDescendant(w *Widget) {
	screen := w.Screen()
	if screen == nil {
		return
	}
	focused := appScreenFocused(screen)
	if focused == nil {
		return
	}
	focusedWidget := widgetOf(focused)
	if focusedWidget == nil {
		return
	}
	for _, ancestor := range focusedWidget.AncestorsWithSelf() {
		if !widgetSame(ancestor, w.outerSelf()) {
			continue
		}
		if blurrer, ok := focused.(interface{ Blur() *Widget }); ok {
			blurrer.Blur()
		} else {
			queryScreenResetFocus(screen, focused, nil)
		}
		return
	}
}

// tabsRunOnScreenPump runs fn on the screen's message pump when it is
// running, so that layout work (which reads widget styles) is serialized with
// the screen's own layout and style updates.
func tabsRunOnScreenPump(node any, fn func()) {
	if fn == nil {
		return
	}
	if dn := domNodeOf(node); dn != nil {
		if screen := dn.Screen(); screen != nil {
			if pump := screenPumpOf(screen); pump != nil {
				// appRunOnScreenPump only checks currentActiveMessagePump, which is
				// not set while Screen.OnIdle invokes refresh callbacks; compare the
				// pump's loop goroutine as well to avoid waiting on ourselves.
				if id := pump.loopGoroutine.Load(); id != 0 && id == currentGoroutineID() {
					fn()
					return
				}
			}
			appRunOnScreenPump(screen, fn)
			return
		}
	}
	fn()
}

// ---------------------------------------------------------------------------
// Class-level configuration
// ---------------------------------------------------------------------------

// underlineDefaultCSS is Underline.DEFAULT_CSS.
const underlineDefaultCSS = `
    Underline {
        width: 1fr;
        height: 1;
        & > .underline--bar {
            color: $block-cursor-background;
            background: $foreground 10%;
        }
        &:ansi {
            & > .underline--bar {
                color: $block-cursor-background;
                background: $border-blurred;
            }
        }
    }
    `

// tabsDefaultCSS is Tabs.DEFAULT_CSS.
const tabsDefaultCSS = `
    Tabs {
        width: 100%;
        height: 2;
        &:focus {
            .underline--bar {
                background: $foreground 30%;
            }
            & .-active {
                text-style: $block-cursor-text-style;
                color: $block-cursor-foreground;
                background: $block-cursor-background;
            }
        }

        & > #tabs-scroll {
            overflow: hidden;
        }

        #tabs-list {
            width: auto;
        }
        #tabs-list-bar, #tabs-list {
            width: auto;
            height: auto;
            min-width: 100%;
            overflow: hidden hidden;
        }
    }
    `

// underlineComponentClasses is Underline.COMPONENT_CLASSES.
func underlineComponentClasses() []string { return []string{"underline--bar"} }

// tabsBindings returns the BINDINGS of Tabs.
func tabsBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: string(txkeys.KeysLeft), Action: "previous_tab", Description: "Previous tab", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysRight), Action: "next_tab", Description: "Next tab", Show: false},
	}
}

func init() {
	underlineCSS := underlineDefaultCSS
	RegisterWidgetClass(&Underline{}, WidgetClassConfig{
		DefaultCSS:       &underlineCSS,
		ComponentClasses: underlineComponentClasses(),
	})
	tabsCSS := tabsDefaultCSS
	canFocus := true
	RegisterWidgetClass(&Tabs{}, WidgetClassConfig{
		DefaultCSS: &tabsCSS,
		Bindings:   tabsBindings(),
		CanFocus:   &canFocus,
	})
}

// goroutineSuppress tracks, per goroutine, whether messages of a particular
// kind should be suppressed while a reactive value is synchronised. It mirrors
// Python's task-local prevent stack (contextvars) for the narrow cases where a
// widget posts a message from a reactive watcher and a parent widget needs to
// suppress that bounce without affecting concurrent goroutines.
type goroutineSuppress struct {
	mu     sync.Mutex
	counts map[uint64]int
}

// enter suppresses messages for the current goroutine and returns a function
// that restores the previous state.
func (s *goroutineSuppress) enter() func() {
	id := currentGoroutineID()
	s.mu.Lock()
	if s.counts == nil {
		s.counts = make(map[uint64]int)
	}
	s.counts[id]++
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			if n := s.counts[id]; n <= 1 {
				delete(s.counts, id)
			} else {
				s.counts[id] = n - 1
			}
			s.mu.Unlock()
		})
	}
}

// active reports whether messages are suppressed for the current goroutine.
func (s *goroutineSuppress) active() bool {
	id := currentGoroutineID()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[id] > 0
}

// ---------------------------------------------------------------------------
// Underline
// ---------------------------------------------------------------------------

// UnderlineClicked is posted when the underline is clicked (Python's
// Underline.Clicked).
type UnderlineClicked struct {
	Message
	// Offset is the offset of the click, relative to the origin of the bar.
	Offset txgeom.Offset
}

// NewUnderlineClicked creates an UnderlineClicked message.
func NewUnderlineClicked(offset txgeom.Offset) *UnderlineClicked {
	message := &UnderlineClicked{Offset: offset}
	InitMessage(message)
	return message
}

// Underline is the animated underline beneath tabs (Python's Underline).
type Underline struct {
	Widget

	highlightStartReactive *txreactive.Reactive[int]
	highlightEndReactive   *txreactive.Reactive[int]
	showHighlightReactive  *txreactive.Reactive[bool]
}

// Init initializes the embedded Underline for a type that embeds it (Python's
// Underline.__init__ hook for subclasses).
func (u *Underline) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = u
	}
	u.initUnderline(owner, options)
}

func (u *Underline) initUnderline(owner any, options []WidgetOption) {
	u.Widget.Init(owner, options...)

	host := widgetReactiveHost(owner, &u.Widget)
	u.highlightStartReactive = txreactive.NewReactive(0)
	_ = u.highlightStartReactive.Bind(host, "highlight_start")

	u.highlightEndReactive = txreactive.NewReactive(0)
	_ = u.highlightEndReactive.Bind(host, "highlight_end")

	u.showHighlightReactive = txreactive.NewReactive(true)
	_ = u.showHighlightReactive.Bind(host, "show_highlight")
}

// NewUnderline creates an Underline widget.
func NewUnderline(options ...WidgetOption) *Underline {
	underline := &Underline{}
	underline.initUnderline(underline, options)
	return underline
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (u *Underline) DOMCSSTypeName() string { return "Underline" }

// DOMComponentClasses returns the component classes of Underline.
func (u *Underline) DOMComponentClasses() []string { return underlineComponentClasses() }

// DOMCanFocus returns can_focus=False.
func (u *Underline) DOMCanFocus() bool { return false }

// HighlightStart returns the first cell in the highlight (Python's
// highlight_start reactive).
func (u *Underline) HighlightStart() int {
	if u == nil || u.highlightStartReactive == nil {
		return 0
	}
	return u.highlightStartReactive.Get()
}

// SetHighlightStart sets the first cell in the highlight.
func (u *Underline) SetHighlightStart(value int) error {
	return u.highlightStartReactive.Set(value)
}

// HighlightStartReactive returns the bound highlight_start reactive.
func (u *Underline) HighlightStartReactive() *txreactive.Reactive[int] {
	return u.highlightStartReactive
}

// HighlightEnd returns the last cell (inclusive) in the highlight (Python's
// highlight_end reactive).
func (u *Underline) HighlightEnd() int {
	if u == nil || u.highlightEndReactive == nil {
		return 0
	}
	return u.highlightEndReactive.Get()
}

// SetHighlightEnd sets the last cell (inclusive) in the highlight.
func (u *Underline) SetHighlightEnd(value int) error {
	return u.highlightEndReactive.Set(value)
}

// HighlightEndReactive returns the bound highlight_end reactive.
func (u *Underline) HighlightEndReactive() *txreactive.Reactive[int] {
	return u.highlightEndReactive
}

// ShowHighlight reports whether a highlight should be shown at all (Python's
// show_highlight reactive).
func (u *Underline) ShowHighlight() bool {
	if u == nil || u.showHighlightReactive == nil {
		return true
	}
	return u.showHighlightReactive.Get()
}

// SetShowHighlight sets whether a highlight should be shown.
func (u *Underline) SetShowHighlight(value bool) error {
	return u.showHighlightReactive.Set(value)
}

// ShowHighlightReactive returns the bound show_highlight reactive.
func (u *Underline) ShowHighlightReactive() *txreactive.Reactive[bool] {
	return u.showHighlightReactive
}

// HighlightRange returns the highlighted range for the underline bar (Python's
// _highlight_range property).
func (u *Underline) HighlightRange() (int, int) {
	if !u.ShowHighlight() {
		return 0, 0
	}
	return u.HighlightStart(), u.HighlightEnd()
}

// Render renders the bar (Python's render).
func (u *Underline) Render() any {
	barStyle := u.GetComponentRichStyle("underline--bar")
	start, end := u.HighlightRange()
	return NewBar(
		WithBarHighlightRange(float64(start), float64(end)),
		WithBarHighlightStyle(richstyle.StyleFromColor(barStyle.Color)),
		WithBarBackgroundStyle(richstyle.StyleFromColor(barStyle.Bgcolor)),
	)
}

// OnClick handles a click on the underline (Python's _on_click). It catches
// clicks so that the underline can activate the tabs.
func (u *Underline) OnClick(event *Click) {
	if event == nil {
		return
	}
	event.Stop()
	u.PostMessage(NewUnderlineClicked(event.ScreenOffset()))
}

// ---------------------------------------------------------------------------
// Tabs messages
// ---------------------------------------------------------------------------

// TabsTabMessage is the parent class for Tabs messages that relate to a
// specific tab (Python's Tabs.TabMessage).
type TabsTabMessage struct {
	Message
	// Tabs is the tabs widget containing the tab.
	Tabs *Tabs
	// Tab is the tab that is the object of this message.
	Tab *Tab
}

// Control returns the tabs widget containing the tab.
func (m *TabsTabMessage) Control() any {
	if m == nil {
		return nil
	}
	return m.Tabs
}

// TabsTabActivated is sent when a new tab is activated (Python's
// Tabs.TabActivated).
type TabsTabActivated struct {
	TabsTabMessage
}

// NewTabsTabActivated constructs a TabsTabActivated message.
func NewTabsTabActivated(tabs *Tabs, tab *Tab) *TabsTabActivated {
	message := &TabsTabActivated{TabsTabMessage: TabsTabMessage{Tabs: tabs, Tab: tab}}
	InitMessage(message)
	return message
}

// TabsTabDisabled is sent when a tab is disabled (Python's Tabs.TabDisabled).
type TabsTabDisabled struct {
	TabsTabMessage
}

// NewTabsTabDisabled constructs a TabsTabDisabled message.
func NewTabsTabDisabled(tabs *Tabs, tab *Tab) *TabsTabDisabled {
	message := &TabsTabDisabled{TabsTabMessage: TabsTabMessage{Tabs: tabs, Tab: tab}}
	InitMessage(message)
	return message
}

// TabsTabEnabled is sent when a tab is enabled (Python's Tabs.TabEnabled).
type TabsTabEnabled struct {
	TabsTabMessage
}

// NewTabsTabEnabled constructs a TabsTabEnabled message.
func NewTabsTabEnabled(tabs *Tabs, tab *Tab) *TabsTabEnabled {
	message := &TabsTabEnabled{TabsTabMessage: TabsTabMessage{Tabs: tabs, Tab: tab}}
	InitMessage(message)
	return message
}

// TabsTabHidden is sent when a tab is hidden (Python's Tabs.TabHidden).
type TabsTabHidden struct {
	TabsTabMessage
}

// NewTabsTabHidden constructs a TabsTabHidden message.
func NewTabsTabHidden(tabs *Tabs, tab *Tab) *TabsTabHidden {
	message := &TabsTabHidden{TabsTabMessage: TabsTabMessage{Tabs: tabs, Tab: tab}}
	InitMessage(message)
	return message
}

// TabsTabShown is sent when a tab is shown (Python's Tabs.TabShown).
type TabsTabShown struct {
	TabsTabMessage
}

// NewTabsTabShown constructs a TabsTabShown message.
func NewTabsTabShown(tabs *Tabs, tab *Tab) *TabsTabShown {
	message := &TabsTabShown{TabsTabMessage: TabsTabMessage{Tabs: tabs, Tab: tab}}
	InitMessage(message)
	return message
}

// TabsCleared is sent when there are no active tabs (Python's Tabs.Cleared).
//
// This can occur when Tabs are cleared, if all tabs are hidden, or if the
// currently active tab is unset.
type TabsCleared struct {
	Message
	// Tabs is the tabs widget which was cleared.
	Tabs *Tabs
}

// NewTabsCleared constructs a TabsCleared message.
func NewTabsCleared(tabs *Tabs) *TabsCleared {
	message := &TabsCleared{Tabs: tabs}
	InitMessage(message)
	return message
}

// Control returns the tabs widget which was cleared.
func (m *TabsCleared) Control() any {
	if m == nil {
		return nil
	}
	return m.Tabs
}

func init() {
	RegisterMessageMeta((*TabsTabMessage)(nil), MessageMeta{Bubble: true, AllowSelectorMatch: []string{"tab"}})
	RegisterMessageMeta((*TabsTabActivated)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabsTabDisabled)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabsTabEnabled)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabsTabHidden)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabsTabShown)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabsCleared)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*UnderlineClicked)(nil), MessageMeta{Bubble: true})
}

// ---------------------------------------------------------------------------
// Tabs errors and types
// ---------------------------------------------------------------------------

// TabsTabError is raised when there is an error relating to tabs (Python's
// Tabs.TabError).
type TabsTabError struct {
	Message string
}

// TabError is an alias for TabsTabError (Python's Tabs.TabError).
type TabError = TabsTabError

// NewTabsTabError creates a TabsTabError.
func NewTabsTabError(message string) *TabsTabError { return &TabsTabError{Message: message} }

// NewTabError creates a TabsTabError.
func NewTabError(message string) *TabsTabError { return &TabsTabError{Message: message} }

// Error implements the error interface.
func (e *TabsTabError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// TabValueError is the Go equivalent of Python's ValueError raised when an
// invalid tab or pane identifier is supplied.
type TabValueError struct {
	Message string
}

// NewTabValueError creates a TabValueError.
func NewTabValueError(message string) *TabValueError { return &TabValueError{Message: message} }

// Error implements the error interface.
func (e *TabValueError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// Tabs options
// ---------------------------------------------------------------------------

// tabsConfig holds the keyword arguments of Tabs.__init__.
type tabsConfig struct {
	active *string
}

// TabsOption configures a Tabs created with NewTabs.
type TabsOption func(*tabsConfig)

// WithTabsActive sets the ID of the tab which should be active on start
// (Python's active= keyword).
func WithTabsActive(active string) TabsOption {
	return func(config *tabsConfig) {
		value := active
		config.active = &value
	}
}

// TabsAddOptions holds the keyword arguments of Tabs.add_tab.
type TabsAddOptions struct {
	// Before is an optional tab or tab ID to add the tab before.
	Before any
	// After is an optional tab or tab ID to add the tab after.
	After any
}

// TabsAddOption configures Tabs.AddTab.
type TabsAddOption func(*TabsAddOptions)

// WithTabBefore adds a new tab before the given tab or tab ID.
func WithTabBefore(before any) TabsAddOption {
	return func(options *TabsAddOptions) { options.Before = before }
}

// WithTabAfter adds a new tab after the given tab or tab ID.
func WithTabAfter(after any) TabsAddOption {
	return func(options *TabsAddOptions) { options.After = after }
}

// ---------------------------------------------------------------------------
// Tabs
// ---------------------------------------------------------------------------

// Tabs is a row of tabs (Python's Tabs).
type Tabs struct {
	Widget

	activeReactive *txreactive.Reactive[string]

	tabCounter  int
	tabs        []any
	firstActive *string

	// activeMessageSuppress suppresses the TabActivated/TabsCleared messages
	// posted by WatchActive for the goroutine that entered it. TabbedContent's
	// watcher suppresses them while it synchronises the ContentTabs active tab
	// (Python prevents Tabs.TabActivated and Tabs.Cleared around that
	// assignment). Suppression is per goroutine, mirroring Python's task-local
	// prevent stack, so a concurrent SetActive from another goroutine still
	// posts its messages.
	activeMessageSuppress goroutineSuppress
}

// NewTabs creates a Tabs widget.
//
// Each argument may be a *Tab (or *ContentTab) widget, a tab label (string,
// *Content or *richcore.Text), a TabsOption (e.g. WithTabsActive) or a
// WidgetOption (name, id, classes, disabled). Labels without an explicit Tab
// are given automatic IDs of the form "tab-<n>".
func NewTabs(options ...any) *Tabs {
	tabArgs := make([]any, 0, len(options))
	widgetOptions := make([]WidgetOption, 0, len(options))
	config := tabsConfig{}
	for _, option := range options {
		switch value := option.(type) {
		case TabsOption:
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
			tabArgs = append(tabArgs, option)
		}
	}
	tabs := &Tabs{}
	tabs.initTabs(tabs, tabArgs, widgetOptions, config.active)
	return tabs
}

// Init initializes the embedded Tabs for a type that embeds it (Python's
// Tabs.__init__ hook for subclasses).
func (t *Tabs) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.initTabs(owner, nil, options, nil)
}

// initTabs initialises a Tabs (or an embedding type such as ContentTabs).
func (t *Tabs) initTabs(owner any, tabArgs []any, widgetOptions []WidgetOption, firstActive *string) {
	normalized := make([]any, 0, len(tabArgs))
	for _, tab := range tabArgs {
		switch value := tab.(type) {
		case *Tab:
			if !value.HasID() {
				_ = value.SetID(fmt.Sprintf("tab-%d", t.nextTabID()))
			}
			normalized = append(normalized, value)
		case *ContentTab:
			if !value.HasID() {
				_ = value.SetID(fmt.Sprintf("tab-%d", t.nextTabID()))
			}
			normalized = append(normalized, value)
		default:
			widget := NewTab(tab, WithID(fmt.Sprintf("tab-%d", t.nextTabID())))
			normalized = append(normalized, widget)
		}
	}

	t.Widget.Init(owner, widgetOptions...)
	t.tabs = normalized
	if firstActive != nil {
		value := *firstActive
		t.firstActive = &value
	}

	t.activeReactive = txreactive.NewReactive("", txreactive.WithReactiveInit(false))
	t.activeReactive.Validate(func(value string) string {
		return t.ValidateActive(value)
	})
	_ = t.activeReactive.Watch(func(previouslyActive, active string) {
		t.WatchActive(previouslyActive, active)
	})
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = t.activeReactive.Bind(host, "active")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (t *Tabs) DOMCSSTypeName() string { return "Tabs" }

// DOMBindings returns the keyboard bindings for Tabs.
func (t *Tabs) DOMBindings() []txbinding.BindingType { return tabsBindings() }

// DOMCanFocus returns can_focus=True.
func (t *Tabs) DOMCanFocus() bool { return true }

// nextTabID returns the next tab ID in the sequence (Python's _new_tab_id).
func (t *Tabs) nextTabID() int {
	t.tabCounter++
	return t.tabCounter
}

// newTabAutoID sets an automatic ID on tab if it does not have one (Python's
// _auto_tab_id). The tab widget is returned unchanged.
func (t *Tabs) newTabAutoID(tab any) any {
	wt := tabsAsTab(tab)
	if wt != nil && !wt.HasID() {
		_ = wt.SetID(fmt.Sprintf("tab-%d", t.nextTabID()))
	}
	return tab
}

// tabsAsTab returns the *Tab view of a tab widget (including ContentTab).
func tabsAsTab(node any) *Tab {
	switch value := node.(type) {
	case nil:
		return nil
	case *Tab:
		return value
	case *ContentTab:
		if value == nil {
			return nil
		}
		return &value.Tab
	case Tab:
		return &value
	case ContentTab:
		return &value.Tab
	}
	return nil
}

// tabsTabWidget returns the widget to mount for a Tab-like value.
func tabsTabWidget(node any) any {
	switch value := node.(type) {
	case *Tab:
		return value
	case *ContentTab:
		return value
	}
	return node
}

// tabsIsAncestor reports whether ancestor is an ancestor of node (Python:
// `ancestor in node.ancestors`).
func tabsIsAncestor(ancestor any, node any) bool {
	wd := tabsAsTab(node)
	if wd == nil {
		return false
	}
	for _, item := range wd.Ancestors() {
		if widgetSame(item, ancestor) {
			return true
		}
	}
	return false
}

// tabCountOf returns the number of tabs in the tabs list.
func (t *Tabs) tabListTabs() []*Tab {
	query, err := t.Query("#tabs-list > Tab")
	if err != nil || query == nil {
		return nil
	}
	result := make([]*Tab, 0, query.Len())
	for node := range query.Results() {
		if tab := tabsAsTab(node); tab != nil {
			result = append(result, tab)
		}
	}
	return result
}

// TabCount returns the total number of tabs (Python's tab_count property).
func (t *Tabs) TabCount() int {
	return len(t.tabListTabs())
}

// potentiallyActiveTabs returns all tabs that could be active (Python's
// _potentially_active_tabs): all tabs that are shown and enabled, plus the
// active tab in case it is disabled.
func (t *Tabs) potentiallyActiveTabs() []*Tab {
	active := t.ActiveTab()
	tabs := t.tabListTabs()
	result := make([]*Tab, 0, len(tabs))
	for _, tab := range tabs {
		if (!tab.Disabled() || widgetSame(tab, active)) && tab.Display() {
			result = append(result, tab)
		}
	}
	return result
}

// nextActive returns the next tab to make active if the active tab is removed
// (Python's _next_active).
func (t *Tabs) nextActive() *Tab {
	tabs := t.potentiallyActiveTabs()
	active := t.ActiveTab()
	if active == nil {
		return nil
	}
	activeIndex := -1
	for index, tab := range tabs {
		if widgetSame(tab, active) {
			activeIndex = index
			break
		}
	}
	if activeIndex < 0 {
		return nil
	}
	remaining := make([]*Tab, 0, len(tabs)-1)
	remaining = append(remaining, tabs[:activeIndex]...)
	remaining = append(remaining, tabs[activeIndex+1:]...)
	if activeIndex < len(remaining) {
		return remaining[activeIndex]
	}
	if previous := activeIndex - 1; previous >= 0 && previous < len(remaining) {
		return remaining[previous]
	}
	return nil
}

// makeTabWidget converts tab into a Tab widget (Python's add_tab conversion).
func (t *Tabs) makeTabWidget(tab any) any {
	switch value := tab.(type) {
	case *Tab:
		return t.newTabAutoID(value)
	case *ContentTab:
		return t.newTabAutoID(value)
	default:
		return NewTab(tab, WithID(fmt.Sprintf("tab-%d", t.nextTabID())))
	}
}

// tabsAddTarget resolves a non-nil before/after target of Tabs.AddTab. position
// is "before" or "after" and is used in error messages.
func (t *Tabs) tabsAddTarget(spec any, position string) (any, error) {
	if id, ok := spec.(string); ok {
		node, err := t.QueryOne("#tabs-list > #"+id, reflect.TypeOf(Tab{}))
		if err != nil {
			return nil, NewTabsTabError(fmt.Sprintf(
				"There is no tab with ID %s to mount %s", txpycompat.StrRepr(id), position,
			))
		}
		return node, nil
	}
	if tabsAsTab(spec) == nil || !tabsIsAncestor(t, spec) {
		return nil, NewTabsTabError(fmt.Sprintf(
			"Request to add a tab %s a tab that isn't part of this tab collection", position,
		))
	}
	return tabsTabWidget(spec), nil
}

// tabsRefreshWhenEmpty builds the awaitable used when a tab is added to an
// empty Tabs: it activates the new tab once mounted.
func (t *Tabs) tabsRefreshWhenEmpty(mountedTab *Tab, mountAwait *AwaitMount) *AwaitComplete {
	activatedMessage := NewTabsTabActivated(t, mountedTab)
	return NewAwaitComplete(func() error {
		if err := tabsWaitMounted(mountAwait); err != nil {
			return err
		}
		id := ""
		if mountedTab != nil {
			id = mountedTab.ID()
		}
		if err := t.SetActive(id); err != nil {
			return err
		}
		t.highlightActive(false)
		t.PostMessage(activatedMessage)
		return nil
	})
}

// tabsRefreshHighlight builds the awaitable used when a tab is inserted before
// or after an existing tab: it refreshes the active highlight once mounted.
func (t *Tabs) tabsRefreshHighlight(mountAwait *AwaitMount) *AwaitComplete {
	return NewAwaitComplete(func() error {
		if err := tabsWaitMounted(mountAwait); err != nil {
			return err
		}
		t.highlightActive(false)
		return nil
	})
}

// AddTab adds a new tab to the end of the tab list (Python's add_tab).
//
// It returns an optionally awaitable object that waits for the tab to be
// mounted and internal state to be fully updated to reflect the new tab.
func (t *Tabs) AddTab(tab any, options ...TabsAddOption) (*AwaitComplete, error) {
	config := TabsAddOptions{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.Before != nil && config.After != nil {
		return nil, NewTabsTabError("Unable to add a tab both before and after a tab")
	}

	var beforeTarget, afterTarget any
	if config.Before != nil {
		var err error
		beforeTarget, err = t.tabsAddTarget(config.Before, "before")
		if err != nil {
			return nil, err
		}
	}
	if config.After != nil {
		var err error
		afterTarget, err = t.tabsAddTarget(config.After, "after")
		if err != nil {
			return nil, err
		}
	}

	fromEmpty := t.TabCount() == 0
	tabWidget := t.makeTabWidget(tab)

	tabsList, err := t.QueryOne("#tabs-list")
	if err != nil {
		return nil, err
	}
	listWidget := widgetOf(tabsList)
	if listWidget == nil {
		return nil, NewTabsTabError("Unable to find the tab list to mount the tab onto")
	}
	mountOptions := make([]MountOption, 0, 1)
	if beforeTarget != nil {
		mountOptions = append(mountOptions, WithMountBefore(beforeTarget))
	}
	if afterTarget != nil {
		mountOptions = append(mountOptions, WithMountAfter(afterTarget))
	}
	mountAwait, err := listWidget.Mount([]any{tabWidget}, mountOptions...)
	if err != nil {
		return nil, err
	}
	mountedTab := tabsAsTab(tabWidget)

	if fromEmpty {
		if mountedTab != nil {
			_ = mountedTab.AddClass("-active")
		}
		return t.tabsRefreshWhenEmpty(mountedTab, mountAwait), nil
	}
	if beforeTarget != nil || afterTarget != nil {
		return t.tabsRefreshHighlight(mountAwait), nil
	}
	return NewAwaitComplete(func() error { return tabsWaitMounted(mountAwait) }), nil
}

// Clear clears all the tabs (Python's clear).
func (t *Tabs) Clear() *AwaitComplete {
	if underline := t.findUnderline(); underline != nil {
		_ = underline.SetHighlightStart(0)
		_ = underline.SetHighlightEnd(0)
	}
	t.PostMessage(NewTabsCleared(t))
	_ = t.SetActive("")
	return NewAwaitComplete(func() error {
		query, err := t.Query("#tabs-list > Tab")
		if err != nil {
			return err
		}
		if query == nil || query.Len() == 0 {
			return nil
		}
		nodes := make([]any, 0, query.Len())
		nodes = append(nodes, query.Nodes()...)
		return tabsPrune(t.App(), nodes, t)
	})
}

// GetTab gets a tab from its ID, or nil if no tab has the given ID (Python's
// get_tab).
func (t *Tabs) GetTab(tabID string) *Tab {
	node, err := t.QueryOne("#tabs-list > #"+tabID, reflect.TypeOf(Tab{}))
	if err != nil {
		return nil
	}
	return tabsAsTab(node)
}

// RemoveTab removes a tab (Python's remove_tab).
//
// tabOrID is the Tab to remove or its ID; nil (or a falsy value) is a no-op.
func (t *Tabs) RemoveTab(tabOrID any) *AwaitComplete {
	if tabOrID == nil {
		return NothingAwaitComplete()
	}
	if text, ok := tabOrID.(string); ok && text == "" {
		return NothingAwaitComplete()
	}
	var removeWidget any
	switch value := tabOrID.(type) {
	case *Tab:
		removeWidget = value
	case *ContentTab:
		removeWidget = value
	case string:
		node, err := t.QueryOne("#tabs-list > #"+value, reflect.TypeOf(Tab{}))
		if err != nil {
			return NothingAwaitComplete()
		}
		removeWidget = node
	default:
		removeWidget = tabOrID
	}
	removeTab := tabsAsTab(removeWidget)
	if removeTab == nil {
		return NothingAwaitComplete()
	}

	var nextTab *Tab
	if removeTab.HasClass("-active") {
		nextTab = t.nextActive()
	}

	doRemove := func() error {
		if widget, ok := removeWidget.(interface{ Remove() *AwaitRemove }); ok {
			if err := tabsAwaitRemove(t.App(), widget.Remove()); err != nil {
				return err
			}
		}
		if len(t.tabListTabs()) == 0 {
			return t.SetActive("")
		}
		if nextTab != nil {
			return t.SetActive(nextTab.ID())
		}
		t.highlightActive(false)
		return nil
	}
	return NewAwaitComplete(doRemove)
}

// validateActive returns an error when active is not a valid tab ID (Python's
// validate_active).
func (t *Tabs) validateActive(active string) error {
	if active == "" {
		return nil
	}
	query, err := t.Query("#tabs-list > #" + active)
	if err != nil {
		return err
	}
	if query == nil || query.Len() == 0 {
		return NewTabValueError(fmt.Sprintf("No Tab with id %s", txpycompat.StrRepr(active)))
	}
	return nil
}

// ValidateActive checks that the ID assigned to active is a valid tab (Python's
// validate_active). It panics with a *TabValueError when the ID is unknown.
func (t *Tabs) ValidateActive(active string) string {
	if err := t.validateActive(active); err != nil {
		panic(err)
	}
	return active
}

// Active returns the ID of the active tab, or empty string if none are active
// (Python's active reactive).
func (t *Tabs) Active() string {
	if t == nil || t.activeReactive == nil {
		return ""
	}
	return t.activeReactive.Get()
}

// SetActive sets the active tab by ID. An empty string unset the active tab.
//
// It returns a *TabValueError when the ID does not match a tab.
func (t *Tabs) SetActive(active string) error {
	if err := t.validateActive(active); err != nil {
		return err
	}
	return t.activeReactive.Set(active)
}

// ActiveReactive returns the bound active reactive descriptor.
func (t *Tabs) ActiveReactive() *txreactive.Reactive[string] { return t.activeReactive }

// ActiveTab returns the currently active tab, or nil if there are no active
// tabs (Python's active_tab property).
func (t *Tabs) ActiveTab() *Tab {
	node, err := t.QueryOne("#tabs-list Tab.-active", reflect.TypeOf(Tab{}))
	if err != nil {
		return nil
	}
	return tabsAsTab(node)
}

// FindUnderline returns the Underline widget of these tabs, or nil.
func (t *Tabs) findUnderline() *Underline {
	node, err := t.QueryOne(reflect.TypeOf(Underline{}))
	if err != nil {
		return nil
	}
	if underline, ok := node.(*Underline); ok {
		return underline
	}
	return nil
}

// OnMount makes the first (or requested) tab active (Python's _on_mount).
func (t *Tabs) OnMount(_ *Mount) {
	t.activateInitialTab(0)
}

// activateInitialTab activates the first (or requested) tab once the tab list
// has been mounted.
//
// Python's mount process awaits composed children before dispatching Mount,
// so _on_mount can query the tabs immediately. In this port composed children
// are mounted by their own message pumps, so the tab list may not be in the
// DOM yet when OnMount runs; retry shortly until the children have mounted.
func (t *Tabs) activateInitialTab(attempt int) {
	const maxInitialTabAttempts = 1000
	retry := func() {
		if attempt >= maxInitialTabAttempts {
			return
		}
		t.CallLater(func() { t.activateInitialTab(attempt + 1) })
	}

	if t.firstActive != nil {
		if t.Active() == *t.firstActive {
			return
		}
		if t.hasTabID(*t.firstActive) {
			if err := t.SetActive(*t.firstActive); err != nil {
				retry()
				return
			}
			return
		}
		// Unknown tab ID: preserve Python's behaviour (validate_active raises).
		if err := t.SetActive(*t.firstActive); err != nil {
			panic(err)
		}
		return
	}
	if t.Active() != "" {
		return
	}
	query, err := t.Query("#tabs-list > Tab")
	if err != nil || query == nil || query.Len() == 0 {
		if len(t.tabs) > 0 {
			retry()
		}
		return
	}
	var tab *Tab
	for node := range query.Results() {
		if candidate := tabsAsTab(node); candidate != nil {
			tab = candidate
			break
		}
	}
	if tab == nil {
		if len(t.tabs) > 0 {
			retry()
		}
		return
	}
	if err := t.SetActive(tab.ID()); err != nil {
		retry()
	}
}

// hasTabID reports whether this Tabs was constructed with a tab with the given
// ID.
func (t *Tabs) hasTabID(tabID string) bool {
	for _, candidate := range t.tabs {
		if tab := tabsAsTab(candidate); tab != nil && tab.ID() == tabID {
			return true
		}
	}
	return false
}

// Compose composes the Tabs container hierarchy (Python's compose).
func (t *Tabs) Compose() ComposeResult {
	tabs := make([]any, len(t.tabs))
	copy(tabs, t.tabs)
	return ComposeResult{
		ComposeWith(NewContainer(WithID("tabs-scroll")),
			ComposeWith(NewVertical(WithID("tabs-list-bar")),
				ComposeWith(NewHorizontal(WithID("tabs-list")), tabs...),
				NewUnderline(),
			),
		),
	}
}

// applyActiveClass marks activeTab (or clears the active class when nil) with
// the `-active` class and updates node styles (Python's add_class/remove_class
// in _activate_tab and watch_active).
//
// When called while the widget is still mounting (for example from OnMount),
// the style update is deferred to the message queue. Calling UpdateNodeStyles
// synchronously there would ask the screen's message pump to run the update,
// while that pump may itself be waiting for this widget to finish mounting.
func (t *Tabs) applyActiveClass(activeTab *Tab) {
	changed := make([]*Tab, 0, 2)
	if query, err := t.Query("#tabs-list > Tab.-active"); err == nil && query != nil {
		for _, node := range query.Nodes() {
			tab := tabsAsTab(node)
			if tab == nil || !tab.HasClass("-active") {
				continue
			}
			_ = tab.RemoveClassWithUpdate(false, "-active")
			changed = append(changed, tab)
		}
	}
	if activeTab != nil && !activeTab.HasClass("-active") {
		_ = activeTab.AddClassWithUpdate(false, "-active")
		changed = append(changed, activeTab)
	}
	if len(changed) == 0 {
		return
	}
	update := func() {
		for _, tab := range changed {
			tab.UpdateNodeStyles()
		}
	}
	if t.IsMounted() {
		update()
	} else {
		t.CallLater(update)
	}
}

// WatchActive handles a change to the active tab (Python's watch_active).
func (t *Tabs) WatchActive(previouslyActive, active string) {
	if active != "" {
		node, err := t.QueryOne("#tabs-list > #"+active, reflect.TypeOf(Tab{}))
		if err != nil {
			t.applyActiveClass(nil)
			return
		}
		activeTab := tabsAsTab(node)
		if activeTab == nil {
			t.applyActiveClass(nil)
			return
		}
		t.applyActiveClass(activeTab)
		t.highlightActive(previouslyActive != "")
		t.scrollActiveTab()
		if !t.activeMessageSuppress.active() {
			t.PostMessage(NewTabsTabActivated(t, activeTab))
		}
	} else {
		t.applyActiveClass(nil)
		if underline := t.findUnderline(); underline != nil {
			_ = underline.SetHighlightStart(0)
			_ = underline.SetHighlightEnd(0)
		}
		if !t.activeMessageSuppress.active() {
			t.PostMessage(NewTabsCleared(t))
		}
	}
}

// tabsAppAnimationLevel returns the animation level of the app attached to a
// widget.
func tabsAppAnimationLevel(app AppHost) txcontracts.AnimationLevel {
	if app == nil {
		return txcontracts.AnimationLevelFull
	}
	if a, ok := app.(*App); ok && a != nil {
		return a.AnimationLevel()
	}
	if provider, ok := app.(interface {
		AnimationLevel() txcontracts.AnimationLevel
	}); ok {
		return provider.AnimationLevel()
	}
	return txcontracts.AnimationLevelFull
}

// highlightActive moves the underline bar to under the active tab (Python's
// _highlight_active).
func (t *Tabs) highlightActive(animate bool) {
	underline := t.findUnderline()
	if underline == nil {
		return
	}
	if _, err := t.QueryOne("#tabs-list > Tab.-active", reflect.TypeOf(Tab{})); err != nil {
		_ = underline.SetShowHighlight(false)
		_ = underline.SetHighlightStart(0)
		_ = underline.SetHighlightEnd(0)
		return
	}
	_ = underline.SetShowHighlight(true)

	moveUnderline := func(animate bool) {
		node, err := t.QueryOne("#tabs-list > Tab.-active", reflect.TypeOf(Tab{}))
		if err != nil {
			return
		}
		activeTab := tabsAsTab(node)
		if activeTab == nil {
			return
		}
		tabRegion := activeTab.VirtualRegion().Shrink(activeTab.Styles().Gutter())
		start, end := tabRegion.ColumnSpan()
		if animate {
			underline.Animate("highlight_start", start,
				txcss.WithAnimateDuration(0.3), txcss.WithAnimateLevel(txcontracts.AnimationLevelBasic))
			underline.Animate("highlight_end", end,
				txcss.WithAnimateDuration(0.3), txcss.WithAnimateLevel(txcontracts.AnimationLevelBasic))
		} else {
			_ = underline.SetHighlightStart(start)
			_ = underline.SetHighlightEnd(end)
		}
	}

	if animate && tabsAppAnimationLevel(t.App()) != txcontracts.AnimationLevelNone {
		t.SetTimer(0.02, func() {
			t.CallAfterRefresh(func() { tabsRunOnScreenPump(t, func() { moveUnderline(true) }) })
		})
	} else {
		t.CallAfterRefresh(func() { tabsRunOnScreenPump(t, func() { moveUnderline(false) }) })
	}
}

// OnTabClicked activates a tab that was clicked (Python's _on_tab_clicked).
func (t *Tabs) OnTabClicked(event *TabClicked) {
	if event == nil {
		return
	}
	t.Focus()
	event.Stop()
	t.activateTab(event.Tab)
}

// activateTab activates a tab (Python's _activate_tab).
func (t *Tabs) activateTab(tab *Tab) {
	if tab == nil {
		return
	}
	t.applyActiveClass(tab)
	_ = t.SetActive(tab.ID())
}

// OnUnderlineClicked activates the tab above the clicked underline (Python's
// _on_underline_clicked).
func (t *Tabs) OnUnderlineClicked(event *UnderlineClicked) {
	if event == nil {
		return
	}
	event.Stop()
	offset := event.Offset
	offset.Y--
	t.Focus()
	query, err := t.Query(reflect.TypeOf(Tab{}))
	if err != nil || query == nil {
		return
	}
	// Hit-testing reads layout regions, which belong to the screen pump; the
	// activation itself runs on this widget's pump so messages posted by the
	// reactive watcher carry the Tabs pump as their sender (as in Python).
	var clicked *Tab
	tabsRunOnScreenPump(t, func() {
		for node := range query.Results() {
			tab := tabsAsTab(node)
			if tab == nil {
				continue
			}
			if tab.Region().ContainsPoint(offset) && !tab.Disabled() {
				clicked = tab
				break
			}
		}
	})
	if clicked != nil {
		t.activateTab(clicked)
	}
}

// scrollActiveTab scrolls the active tab into view (Python's
// _scroll_active_tab).
func (t *Tabs) scrollActiveTab() {
	if !t.IsMounted() {
		// Defer scrolling until mounting has completed so the screen pump is
		// not asked to run while it waits for this widget to mount.
		t.CallLater(func() { t.scrollActiveTab() })
		return
	}
	activeTab := t.ActiveTab()
	if activeTab == nil {
		return
	}
	node, err := t.QueryOne("#tabs-scroll")
	if err != nil {
		return
	}
	scroll := widgetOf(node)
	if scroll == nil {
		return
	}
	tabsRunOnScreenPump(t, func() {
		scroll.ScrollToCenter(activeTab, WithScrollForce(true))
	})
}

// OnResize makes the active tab visible on resize (Python's _on_resize).
func (t *Tabs) OnResize(_ *Resize) {
	t.highlightActive(false)
	t.scrollActiveTab()
}

// ActionNextTab makes the next tab active (Python's action_next_tab).
func (t *Tabs) ActionNextTab() { t.moveTab(+1) }

// ActionPreviousTab makes the previous tab active (Python's
// action_previous_tab).
func (t *Tabs) ActionPreviousTab() { t.moveTab(-1) }

// moveTab activates the next enabled tab in the given direction (Python's
// _move_tab). Tab selection wraps around.
func (t *Tabs) moveTab(direction int) {
	activeTab := t.ActiveTab()
	tabs := t.potentiallyActiveTabs()
	if len(tabs) == 0 {
		return
	}
	if activeTab == nil {
		index := 0
		if direction != 1 {
			index = len(tabs) - 1
		}
		_ = t.SetActive(tabs[index].ID())
		return
	}
	tabCount := len(tabs)
	activeIndex := -1
	for index, tab := range tabs {
		if widgetSame(tab, activeTab) {
			activeIndex = index
			break
		}
	}
	if activeIndex < 0 {
		return
	}
	newIndex := (activeIndex + direction) % tabCount
	if newIndex < 0 {
		newIndex += tabCount
	}
	_ = t.SetActive(tabs[newIndex].ID())
}

// OnTabDisabled re-posts the disabled message (Python's _on_tab_disabled).
func (t *Tabs) OnTabDisabled(event *TabDisabled) {
	if event == nil {
		return
	}
	event.Stop()
	t.PostMessage(NewTabsTabDisabled(t, event.Tab))
}

// OnTabEnabled re-posts the enabled message (Python's _on_tab_enabled).
func (t *Tabs) OnTabEnabled(event *TabEnabled) {
	if event == nil {
		return
	}
	event.Stop()
	t.PostMessage(NewTabsTabEnabled(t, event.Tab))
}

// OnTabRelabelled redraws the highlight when a tab is relabelled (Python's
// _on_tab_relabelled).
func (t *Tabs) OnTabRelabelled(event *TabRelabelled) {
	if event == nil {
		return
	}
	event.Stop()
	t.highlightActive(true)
}

// findTabByID queries a direct tab child by ID (Python's `#tabs-list > Tab#id`).
func (t *Tabs) findTabByID(tabID string) (*Tab, error) {
	node, err := t.QueryOne("#tabs-list > Tab#"+tabID, reflect.TypeOf(Tab{}))
	if err != nil {
		return nil, err
	}
	tab := tabsAsTab(node)
	if tab == nil {
		return nil, NewNoMatches(fmt.Sprintf("No tab found with id=%s", txpycompat.StrRepr(tabID)))
	}
	return tab, nil
}

// Disable disables the indicated tab (Python's disable).
func (t *Tabs) Disable(tabID string) (*Tab, error) {
	tab, err := t.findTabByID(tabID)
	if err != nil {
		return nil, NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to disable.", txpycompat.StrRepr(tabID)))
	}
	_ = tab.SetDisabled(true)
	return tab, nil
}

// Enable enables the indicated tab (Python's enable).
func (t *Tabs) Enable(tabID string) (*Tab, error) {
	tab, err := t.findTabByID(tabID)
	if err != nil {
		return nil, NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to enable.", txpycompat.StrRepr(tabID)))
	}
	_ = tab.SetDisabled(false)
	return tab, nil
}

// Hide hides the indicated tab (Python's hide).
func (t *Tabs) Hide(tabID string) (*Tab, error) {
	tab, err := t.findTabByID(tabID)
	if err != nil {
		return nil, NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to hide.", txpycompat.StrRepr(tabID)))
	}
	if tab.HasClass("-active") {
		nextTab := t.nextActive()
		if nextTab != nil {
			_ = t.SetActive(nextTab.ID())
		} else {
			_ = t.SetActive("")
		}
	}
	_ = tab.AddClass("-hidden")
	message := NewTabsTabHidden(t, tab)
	message.SetSender(&t.MessagePump)
	t.PostMessage(message)
	t.CallAfterRefresh(func() { t.highlightActive(true) })
	return tab, nil
}

// Show shows the indicated tab (Python's show).
func (t *Tabs) Show(tabID string) (*Tab, error) {
	tab, err := t.findTabByID(tabID)
	if err != nil {
		return nil, NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to show.", txpycompat.StrRepr(tabID)))
	}
	_ = tab.RemoveClass("-hidden")
	message := NewTabsTabShown(t, tab)
	message.SetSender(&t.MessagePump)
	t.PostMessage(message)
	if t.Active() == "" {
		t.activateTab(tab)
	}
	t.CallAfterRefresh(func() { t.highlightActive(true) })
	return tab, nil
}

// Compile-time interface checks.
var (
	_ MessageItem = (*UnderlineClicked)(nil)
	_ MessageItem = (*TabsTabActivated)(nil)
	_ MessageItem = (*TabsTabDisabled)(nil)
	_ MessageItem = (*TabsTabEnabled)(nil)
	_ MessageItem = (*TabsTabHidden)(nil)
	_ MessageItem = (*TabsTabShown)(nil)
	_ MessageItem = (*TabsCleared)(nil)
)

package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// widgets_tabbed_content.go is a Go port of textual/widgets/_tabbed_content.py
// and textual/widgets/tabbed_content.py.
//
// It contains ContentTab, ContentTabs and TabbedContent. TabPane lives in
// widgets_tab_pane.go.

import (
	"fmt"
	"reflect"
	"strings"
)

// tabbedContentDefaultCSS is TabbedContent.DEFAULT_CSS.
const tabbedContentDefaultCSS = `
    TabbedContent {
        height: auto;
        &> ContentTabs {
            dock: top;
        }
    }
    `

func init() {
	css := tabbedContentDefaultCSS
	allowMaximize := true
	RegisterWidgetClass(&TabbedContent{}, WidgetClassConfig{
		DefaultCSS:    &css,
		AllowMaximize: &allowMaximize,
	})
	RegisterMessageMeta((*TabbedContentTabActivated)(nil), MessageMeta{
		Bubble:             true,
		AllowSelectorMatch: []string{"pane"},
	})
	RegisterMessageMeta((*TabbedContentCleared)(nil), MessageMeta{Bubble: true})
}

// ---------------------------------------------------------------------------
// ContentTab
// ---------------------------------------------------------------------------

// ContentTabPrefix is the prefix given to ContentTab IDs (Python's
// ContentTab._PREFIX).
const ContentTabPrefix = "--content-tab-"

// ContentTabAddPrefix adds the content tab prefix to the given ID (Python's
// ContentTab.add_prefix).
func ContentTabAddPrefix(contentID string) string {
	if contentID == "" {
		return contentID
	}
	return ContentTabPrefix + contentID
}

// ContentTabSansPrefix removes the content tab prefix from the given ID
// (Python's ContentTab.sans_prefix).
func ContentTabSansPrefix(contentID string) string {
	if strings.HasPrefix(contentID, ContentTabPrefix) {
		return contentID[len(ContentTabPrefix):]
	}
	return contentID
}

// ContentTab is a Tab with an associated content ID (Python's ContentTab).
type ContentTab struct {
	Tab
}

// Init initializes the embedded ContentTab for a type that embeds it
// (Python's ContentTab.__init__ hook for subclasses).
func (ct *ContentTab) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = ct
	}
	ct.initTab(owner, "", options)
}

// NewContentTab creates a ContentTab.
//
// label is the label to be displayed within the tab; contentID is the ID of
// the content associated with the tab. The tab's ID is contentID with the
// ContentTabPrefix prepended.
func NewContentTab(label any, contentID string, options ...WidgetOption) *ContentTab {
	tab := &ContentTab{}
	tabOptions := make([]WidgetOption, 0, len(options)+1)
	if prefixed := ContentTabAddPrefix(contentID); prefixed != "" {
		tabOptions = append(tabOptions, WithID(prefixed))
	}
	tabOptions = append(tabOptions, options...)
	tab.initTab(tab, label, tabOptions)
	return tab
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (ct *ContentTab) DOMCSSTypeName() string { return "ContentTab" }

// ---------------------------------------------------------------------------
// ContentTabs
// ---------------------------------------------------------------------------

// ContentTabs is a Tabs which is associated with a TabbedContent (Python's
// ContentTabs).
type ContentTabs struct {
	Tabs

	tabbedContent *TabbedContent
}

// Init initializes the embedded ContentTabs for a type that embeds it
// (Python's ContentTabs.__init__ hook for subclasses).
func (ct *ContentTabs) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = ct
	}
	ct.initTabs(owner, nil, options, nil)
}

// NewContentTabs creates a ContentTabs associated with tabbedContent.
//
// Options may be tabs (*Tab, *ContentTab or tab labels), TabsOption values and
// WidgetOption values. An active tab option is automatically prefixed with
// ContentTabPrefix.
func NewContentTabs(tabbedContent *TabbedContent, options ...any) *ContentTabs {
	tabs := &ContentTabs{tabbedContent: tabbedContent}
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
		default:
			tabArgs = append(tabArgs, option)
		}
	}
	var firstActive *string
	if config.active != nil {
		prefixed := ContentTabAddPrefix(*config.active)
		firstActive = &prefixed
	}
	tabs.initTabs(tabs, tabArgs, widgetOptions, firstActive)
	return tabs
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (ct *ContentTabs) DOMCSSTypeName() string { return "ContentTabs" }

// TabbedContent returns the TabbedContent associated with these tabs.
func (ct *ContentTabs) TabbedContent() *TabbedContent {
	if ct == nil {
		return nil
	}
	return ct.tabbedContent
}

// GetContentTab gets the ContentTab associated with the given TabPane ID
// (Python's get_content_tab).
func (ct *ContentTabs) GetContentTab(tabID string) (*ContentTab, error) {
	node, err := ct.QueryOne("#"+ContentTabAddPrefix(tabID), reflect.TypeOf(ContentTab{}))
	if err != nil {
		return nil, err
	}
	tab, ok := node.(*ContentTab)
	if !ok {
		return nil, NewNoMatches(fmt.Sprintf("No ContentTab found with id=%s", txpycompat.StrRepr(ContentTabAddPrefix(tabID))))
	}
	return tab, nil
}

// Disable disables the indicated tab; tabID is the associated TabPane ID
// (Python's ContentTabs.disable).
func (ct *ContentTabs) Disable(tabID string) (*Tab, error) {
	return ct.Tabs.Disable(ContentTabAddPrefix(tabID))
}

// Enable enables the indicated tab; tabID is the associated TabPane ID
// (Python's ContentTabs.enable).
func (ct *ContentTabs) Enable(tabID string) (*Tab, error) {
	return ct.Tabs.Enable(ContentTabAddPrefix(tabID))
}

// Hide hides the indicated tab; tabID is the associated TabPane ID (Python's
// ContentTabs.hide).
func (ct *ContentTabs) Hide(tabID string) (*Tab, error) {
	return ct.Tabs.Hide(ContentTabAddPrefix(tabID))
}

// Show shows the indicated tab; tabID is the associated TabPane ID (Python's
// ContentTabs.show).
func (ct *ContentTabs) Show(tabID string) (*Tab, error) {
	return ct.Tabs.Show(ContentTabAddPrefix(tabID))
}

// ---------------------------------------------------------------------------
// TabbedContent messages
// ---------------------------------------------------------------------------

// TabbedContentTabActivated is posted when the active tab changes (Python's
// TabbedContent.TabActivated).
type TabbedContentTabActivated struct {
	Message
	// TabbedContent is the TabbedContent widget that contains the tab
	// activated.
	TabbedContent *TabbedContent
	// Tab is the Tab widget that was selected (contains the tab label).
	Tab *ContentTab
	// Pane is the TabPane widget that was activated by selecting the tab.
	Pane *TabPane
}

// NewTabbedContentTabActivated constructs a TabbedContentTabActivated message.
func NewTabbedContentTabActivated(tabbedContent *TabbedContent, tab *ContentTab) *TabbedContentTabActivated {
	message := &TabbedContentTabActivated{TabbedContent: tabbedContent, Tab: tab}
	if tabbedContent != nil && tab != nil {
		if pane, err := tabbedContent.GetPane(tab); err == nil {
			message.Pane = pane
		}
	}
	InitMessage(message)
	return message
}

// Control returns the TabbedContent widget that contains the tab activated.
func (m *TabbedContentTabActivated) Control() any {
	if m == nil {
		return nil
	}
	return m.TabbedContent
}

// TabbedContentCleared is posted when no tab pane is active (Python's
// TabbedContent.Cleared).
type TabbedContentCleared struct {
	Message
	// TabbedContent is the TabbedContent widget that was cleared.
	TabbedContent *TabbedContent
}

// NewTabbedContentCleared constructs a TabbedContentCleared message.
func NewTabbedContentCleared(tabbedContent *TabbedContent) *TabbedContentCleared {
	message := &TabbedContentCleared{TabbedContent: tabbedContent}
	InitMessage(message)
	return message
}

// Control returns the TabbedContent widget that was cleared.
func (m *TabbedContentCleared) Control() any {
	if m == nil {
		return nil
	}
	return m.TabbedContent
}

// ---------------------------------------------------------------------------
// TabbedContent options
// ---------------------------------------------------------------------------

// tabbedContentConfig holds the keyword arguments of TabbedContent.__init__.
type tabbedContentConfig struct {
	initial   string
	hasInit   bool
	extraPane []any
}

// TabbedContentOption configures a TabbedContent created with
// NewTabbedContent.
type TabbedContentOption func(*tabbedContentConfig)

// WithTabbedContentInitial sets the ID of the initial tab, or empty string to
// select the first tab (Python's initial= keyword).
func WithTabbedContentInitial(initial string) TabbedContentOption {
	return func(config *tabbedContentConfig) {
		config.initial = initial
		config.hasInit = true
	}
}

// WithTabbedContentPanes sets initial TabPane content for the TabbedContent (a
// Go convenience mirroring the compose context manager).
func WithTabbedContentPanes(panes ...any) TabbedContentOption {
	return func(config *tabbedContentConfig) {
		config.extraPane = append(config.extraPane, panes...)
	}
}

// tabbedAddPaneOptions holds the keyword arguments of TabbedContent.add_pane.
type tabbedAddPaneOptions struct {
	before any
	after  any
}

// AddPaneOption configures TabbedContent.AddPane.
type AddPaneOption func(*tabbedAddPaneOptions)

// WithPaneBefore adds the pane before the given pane or pane ID.
func WithPaneBefore(before any) AddPaneOption {
	return func(options *tabbedAddPaneOptions) { options.before = before }
}

// WithPaneAfter adds the pane after the given pane or pane ID.
func WithPaneAfter(after any) AddPaneOption {
	return func(options *tabbedAddPaneOptions) { options.after = after }
}

// ---------------------------------------------------------------------------
// TabbedContent
// ---------------------------------------------------------------------------

// TabbedContent is a container with associated tabs to toggle content
// visibility (Python's TabbedContent).
type TabbedContent struct {
	Widget

	activeReactive *txreactive.Reactive[string]

	titles     []*Content
	tabContent []any
	initial    string
	tabCounter int

	// activePostSuppress suppresses the TabActivated/Cleared message posted by
	// WatchActive for the goroutine that entered it. OnTabsTabActivated uses it
	// while updating active so that the watcher does not post a duplicate
	// message (Python prevents TabbedContent.TabActivated around the assignment
	// and posts once itself).
	activePostSuppress goroutineSuppress
}

// NewTabbedContent creates a TabbedContent.
//
// Options may be titles (string, *Content or *rich.Text), TabPane widgets (a
// Go convenience for initial panes), TabbedContentOption values (e.g.
// WithTabbedContentInitial) and WidgetOption values (name, id, classes,
// disabled).
func NewTabbedContent(options ...any) *TabbedContent {
	config := tabbedContentConfig{}
	rootTitles := make([]any, 0, len(options))
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case TabbedContentOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case *TabPane:
			if value != nil {
				config.extraPane = append(config.extraPane, value)
			}
		case nil:
		default:
			rootTitles = append(rootTitles, option)
		}
	}

	tabbed := &TabbedContent{}
	tabbed.initTabbedContent(tabbed, config, rootTitles, widgetOptions)
	return tabbed
}

// Init initializes the embedded TabbedContent for a type that embeds it
// (Python's TabbedContent.__init__ hook for subclasses).
func (tc *TabbedContent) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = tc
	}
	tc.initTabbedContent(owner, tabbedContentConfig{}, nil, options)
}

func (tc *TabbedContent) initTabbedContent(owner any, config tabbedContentConfig, rootTitles []any, widgetOptions []WidgetOption) {
	tc.Widget.Init(owner, widgetOptions...)
	tc.titles = make([]*Content, 0, len(rootTitles))
	for _, title := range rootTitles {
		tc.titles = append(tc.titles, tc.RenderStr(title))
	}
	tc.tabContent = append(tc.tabContent, config.extraPane...)
	tc.initial = config.initial

	host := widgetReactiveHost(owner, &tc.Widget)
	tc.activeReactive = txreactive.NewReactive("", txreactive.WithReactiveInit(false))
	tc.activeReactive.Validate(func(value string) string {
		return tc.ValidateActive(value)
	})
	tc.activeReactive.Watch(func(previouslyActive, active string) {
		tc.WatchActive(active)
	})
	_ = tc.activeReactive.Bind(host, "active")
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (tc *TabbedContent) DOMCSSTypeName() string { return "TabbedContent" }

// DOMAllowMaximize returns ALLOW_MAXIMIZE=True.
func (tc *TabbedContent) DOMAllowMaximize() bool { return true }

// DOMCanFocus returns can_focus=False.
func (tc *TabbedContent) DOMCanFocus() bool { return false }

// Active returns the ID of the active tab, or empty string if none are active
// (Python's active reactive).
func (tc *TabbedContent) Active() string {
	if tc == nil || tc.activeReactive == nil {
		return ""
	}
	return tc.activeReactive.Get()
}

// validateActive checks that a pane ID is known to the associated ContentTabs.
func (tc *TabbedContent) validateActive(active string) error {
	if active == "" {
		return nil
	}
	tabs := tc.contentTabs()
	if tabs == nil {
		return NewTabValueError(fmt.Sprintf("No Tab with id %s", txpycompat.StrRepr(ContentTabAddPrefix(active))))
	}
	return tabs.validateActive(ContentTabAddPrefix(active))
}

// ValidateActive checks that the active pane ID is valid (it panics with a
// *TabValueError when it is not).
func (tc *TabbedContent) ValidateActive(active string) string {
	if err := tc.validateActive(active); err != nil {
		panic(err)
	}
	return active
}

// SetActive sets the active tab by pane ID. An empty string unsets the active
// tab. It returns a *TabValueError when no tab matches the ID.
func (tc *TabbedContent) SetActive(active string) error {
	if err := tc.validateActive(active); err != nil {
		return err
	}
	return tc.activeReactive.Set(active)
}

// ActiveReactive returns the bound active reactive descriptor.
func (tc *TabbedContent) ActiveReactive() *txreactive.Reactive[string] { return tc.activeReactive }

// ActivePane returns the currently active pane, or nil if no pane is active
// (Python's active_pane property).
func (tc *TabbedContent) ActivePane() *TabPane {
	active := tc.Active()
	if active == "" {
		return nil
	}
	pane, err := tc.GetPane(active)
	if err != nil {
		return nil
	}
	return pane
}

// generateTabID auto generates a new tab ID (Python's _generate_tab_id).
func (tc *TabbedContent) generateTabID() int {
	tc.tabCounter++
	return tc.tabCounter
}

// setPaneID sets an ID on the pane if it does not already have one (Python's
// _set_id).
func (tc *TabbedContent) setPaneID(pane *TabPane, newID int) *TabPane {
	if !pane.HasID() {
		_ = pane.SetID(fmt.Sprintf("tab-%d", newID))
	}
	return pane
}

// Compose composes the tabs and content switcher (Python's compose).
func (tc *TabbedContent) Compose() ComposeResult {
	titleCount := len(tc.titles)
	contentCount := len(tc.tabContent)
	pairCount := titleCount
	if contentCount > pairCount {
		pairCount = contentCount
	}
	panes := make([]*TabPane, 0, pairCount)
	for index := 0; index < pairCount; index++ {
		var title *Content
		if index < titleCount {
			title = tc.titles[index]
		}
		var content any
		hasContent := index < contentCount
		if hasContent {
			content = tc.tabContent[index]
		}
		var pane *TabPane
		if existing, ok := content.(*TabPane); ok && hasContent && existing != nil {
			pane = existing
		} else {
			if title == nil || !title.Bool() {
				title = tc.RenderStr(fmt.Sprintf("Tab %d", index+1))
			}
			if hasContent {
				pane = NewTabPane(title, content)
			} else {
				pane = NewTabPane(title)
			}
		}
		pane = tc.setPaneID(pane, tc.generateTabID())
		panes = append(panes, pane)
	}

	tabs := make([]any, 0, len(panes))
	for _, pane := range panes {
		tabs = append(tabs, NewContentTab(pane.Title(), pane.ID(), WithDisabled(pane.Disabled())))
	}

	active := tc.initial
	hasActive := active != ""
	contentTabs := tc.composeContentTabs(tabs, active, hasActive)

	switcherOptions := make([]any, 0, 2)
	if tc.initial != "" {
		switcherOptions = append(switcherOptions, WithContentSwitcherInitial(tc.initial))
	}
	if len(panes) > 0 {
		paneArgs := make([]any, len(panes))
		for index, pane := range panes {
			paneArgs[index] = pane
		}
		switcherOptions = append(switcherOptions, WithChildren(paneArgs...))
	}
	switcher := NewContentSwitcher(switcherOptions...)
	return ComposeResult{
		contentTabs,
		switcher,
	}
}

// composeContentTabs builds the ContentTabs used by Compose.
func (tc *TabbedContent) composeContentTabs(tabs []any, active string, hasActive bool) *ContentTabs {
	contentTabs := &ContentTabs{tabbedContent: tc}
	var firstActive *string
	if hasActive {
		prefixed := ContentTabAddPrefix(active)
		firstActive = &prefixed
	}
	contentTabs.initTabs(contentTabs, tabs, nil, firstActive)
	return contentTabs
}

// OnCompose moves composed children into the tab content list and composes
// (the Go equivalent of Python's compose_add_child override).
func (tc *TabbedContent) OnCompose(event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	if len(tc.pendingChildren) > 0 {
		tc.tabContent = append(tc.tabContent, tc.pendingChildren...)
		tc.pendingChildren = nil
	}
	tc.Widget.ComposeInternal()
}

// ComposeAddChild appends a widget to the tab content list during composition
// (Python's TabbedContent.compose_add_child).
func (tc *TabbedContent) ComposeAddChild(widget any) {
	tc.tabContent = append(tc.tabContent, widget)
}

// ContentTabs returns the ContentTabs child of this TabbedContent, or nil.
func (tc *TabbedContent) contentTabs() *ContentTabs {
	tabs, err := tc.GetChildByType[*ContentTabs]()
	if err != nil {
		return nil
	}
	return tabs
}

// contentSwitcher returns the content switcher child, or nil.
func (tc *TabbedContent) contentSwitcher() *ContentSwitcher {
	switcher, err := tc.GetChildByType[*ContentSwitcher]()
	if err != nil {
		return nil
	}
	return switcher
}

// AddPane adds a new pane to the tabbed content (Python's add_pane).
func (tc *TabbedContent) AddPane(pane *TabPane, options ...AddPaneOption) (*AwaitComplete, error) {
	if pane == nil {
		return nil, NewMountError("AddPane requires a TabPane")
	}
	config := tabbedAddPaneOptions{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	before := config.before
	if paneBefore, ok := before.(*TabPane); ok {
		if paneBefore != nil {
			before = paneBefore.ID()
		}
	}
	after := config.after
	if paneAfter, ok := after.(*TabPane); ok {
		if paneAfter != nil {
			after = paneAfter.ID()
		}
	}
	tabs := tc.contentTabs()
	if tabs == nil {
		return nil, NewNoMatches("No ContentTabs child found")
	}
	pane = tc.setPaneID(pane, tc.generateTabID())
	if !pane.HasID() {
		return nil, NewTabValueError("TabPane must have an ID")
	}
	pane.SetDisplay(false)

	addOptions := make([]TabsAddOption, 0, 2)
	if before != nil {
		if beforeID, ok := before.(string); ok {
			addOptions = append(addOptions, WithTabBefore(ContentTabAddPrefix(beforeID)))
		}
	}
	if after != nil {
		if afterID, ok := after.(string); ok {
			addOptions = append(addOptions, WithTabAfter(ContentTabAddPrefix(afterID)))
		}
	}
	addTabAwait, err := tabs.AddTab(NewContentTab(pane.Title(), pane.ID()), addOptions...)
	if err != nil {
		return nil, err
	}
	switcher := tc.contentSwitcher()
	if switcher == nil {
		return addTabAwait, nil
	}
	mountAwait, err := switcher.Mount([]any{pane})
	if err != nil {
		return nil, err
	}
	return NewAwaitComplete(addTabAwait, func() error { return tabsWaitMounted(mountAwait) }), nil
}

// RemovePane removes a given pane from the tabbed content (Python's
// remove_pane).
func (tc *TabbedContent) RemovePane(paneID string) *AwaitComplete {
	awaitables := make([]any, 0, 2)
	if tabs := tc.contentTabs(); tabs != nil {
		awaitables = append(awaitables, tabs.RemoveTab(ContentTabAddPrefix(paneID)))
	}
	if switcher := tc.contentSwitcher(); switcher != nil {
		if child, err := switcher.GetChildByID(paneID); err == nil {
			if widget, ok := child.(interface{ Remove() *AwaitRemove }); ok {
				awaitables = append(awaitables, func() error {
					return tabsAwaitRemove(tc.App(), widget.Remove())
				})
			}
		}
	}
	return NewAwaitComplete(awaitables...)
}

// ClearPanes removes all the panes in the tabbed content (Python's
// clear_panes).
func (tc *TabbedContent) ClearPanes() *AwaitComplete {
	awaitables := make([]any, 0, 2)
	if tabs := tc.contentTabs(); tabs != nil {
		awaitables = append(awaitables, tabs.Clear())
	}
	if switcher := tc.contentSwitcher(); switcher != nil {
		awaitables = append(awaitables, func() error {
			return tabsAwaitRemove(tc.App(), switcher.RemoveChildren())
		})
	}
	return NewAwaitComplete(awaitables...)
}

// isAssociatedTabs reports whether tabs is the ContentTabs controlled by this
// TabbedContent (Python's _is_associated_tabs).
func (tc *TabbedContent) isAssociatedTabs(tabs *Tabs) bool {
	if tabs == nil {
		return false
	}
	if contentTabs, ok := tabs.Owner().(*ContentTabs); ok && contentTabs != nil {
		return contentTabs.tabbedContent == tc
	}
	return false
}

// OnTabsTabActivated handles a tab activation from the associated tabs
// (Python's _on_tabs_tab_activated).
func (tc *TabbedContent) OnTabsTabActivated(event *TabsTabActivated) {
	if event == nil || !tc.isAssociatedTabs(event.Tabs) {
		return
	}
	event.Stop()
	if event.Tab == nil {
		return
	}
	paneID := ContentTabSansPrefix(event.Tab.ID())
	if switcher := tc.contentSwitcher(); switcher != nil {
		tabsRunOnScreenPump(tc, func() { _ = switcher.SetCurrent(&paneID) })
	}
	restore := tc.activePostSuppress.enter()
	err := tc.SetActive(paneID)
	restore()
	if err != nil {
		panic(err)
	}
	tabs := tc.contentTabs()
	if tabs == nil {
		return
	}
	tab, err := tabs.GetContentTab(tc.Active())
	if err != nil {
		panic(err)
	}
	tc.PostMessage(NewTabbedContentTabActivated(tc, tab))
}

// OnTabPaneFocused handles a child widget being focused inside a pane
// (Python's _on_tab_pane_focused).
func (tc *TabbedContent) OnTabPaneFocused(event *TabPaneFocused) {
	if event == nil {
		return
	}
	event.Stop()
	if event.TabPane != nil && event.TabPane.HasID() {
		_ = tc.SetActive(event.TabPane.ID())
	}
}

// OnTabsCleared handles the tabs being cleared or hidden (Python's
// _on_tabs_cleared).
func (tc *TabbedContent) OnTabsCleared(event *TabsCleared) {
	if event == nil || !tc.isAssociatedTabs(event.Tabs) {
		return
	}
	event.Stop()
	if switcher := tc.contentSwitcher(); switcher != nil {
		tabsRunOnScreenPump(tc, func() { _ = switcher.SetCurrent(nil) })
	}
	_ = tc.SetActive("")
}

// WatchActive switches tabs when the active attribute changes (Python's
// _watch_active).
func (tc *TabbedContent) WatchActive(active string) {
	if tabs := tc.contentTabs(); tabs != nil {
		restore := tabs.activeMessageSuppress.enter()
		err := tabs.SetActive(ContentTabAddPrefix(active))
		restore()
		if err != nil {
			panic(err)
		}
	}
	if switcher := tc.contentSwitcher(); switcher != nil {
		current := active
		tabsRunOnScreenPump(tc, func() { _ = switcher.SetCurrent(&current) })
	}
	if tc.activePostSuppress.active() {
		return
	}
	if active != "" {
		tabs := tc.contentTabs()
		if tabs == nil {
			return
		}
		tab, err := tabs.GetContentTab(active)
		if err != nil {
			panic(err)
		}
		tc.PostMessage(NewTabbedContentTabActivated(tc, tab))
	} else {
		message := NewTabbedContentCleared(tc)
		message.SetSender(&tc.MessagePump)
		tc.PostMessage(message)
	}
}

// TabCount returns the total number of tabs (Python's tab_count property).
func (tc *TabbedContent) TabCount() int {
	if tabs := tc.contentTabs(); tabs != nil {
		return tabs.TabCount()
	}
	return 0
}

// GetTab gets the Tab associated with the given pane ID or TabPane (Python's
// get_tab).
func (tc *TabbedContent) GetTab(paneID any) (*ContentTab, error) {
	var targetID string
	switch value := paneID.(type) {
	case string:
		targetID = value
	case *TabPane:
		if value != nil {
			targetID = value.ID()
		}
	case *ContentTab:
		if value != nil {
			targetID = ContentTabSansPrefix(value.ID())
		}
	}
	if targetID == "" {
		return nil, NewTabValueError("'pane_id' must be a non-empty string or a TabPane with an id.")
	}
	tabs := tc.contentTabs()
	if tabs == nil {
		return nil, NewNoMatches("No ContentTabs child found")
	}
	return tabs.GetContentTab(targetID)
}

// GetPane gets the TabPane associated with the given ID or ContentTab
// (Python's get_pane).
func (tc *TabbedContent) GetPane(paneID any) (*TabPane, error) {
	var targetID string
	switch value := paneID.(type) {
	case string:
		targetID = value
	case *ContentTab:
		if value != nil && value.HasID() {
			targetID = ContentTabSansPrefix(value.ID())
		}
	}
	if targetID == "" {
		return nil, NewTabValueError("'pane_id' must be a non-empty string or a ContentTab with an id.")
	}
	switcher := tc.contentSwitcher()
	if switcher == nil {
		return nil, NewNoMatches("No ContentSwitcher child found")
	}
	child, err := switcher.GetChildByID(targetID)
	if err != nil {
		return nil, err
	}
	pane, ok := child.(*TabPane)
	if !ok {
		return nil, NewWrongType(fmt.Sprintf(
			"Child with id=%s is the wrong type; expected type 'TabPane', found %s",
			txpycompat.StrRepr(targetID), domRepr(child),
		))
	}
	return pane, nil
}

// OnTabsTabDisabled disables the corresponding tab pane (Python's
// _on_tabs_tab_disabled).
func (tc *TabbedContent) OnTabsTabDisabled(event *TabsTabDisabled) {
	if event == nil || event.Tabs == nil {
		return
	}
	if !widgetSame(event.Tabs.ParentNode(), tc) {
		return
	}
	event.Stop()
	tabID := ""
	if event.Tab != nil {
		tabID = event.Tab.ID()
	}
	switcher := tc.contentSwitcher()
	if switcher == nil {
		return
	}
	child, err := switcher.GetChildByID(ContentTabSansPrefix(tabID))
	if err != nil {
		return
	}
	pane, ok := child.(*TabPane)
	if !ok {
		return
	}
	restore := pane.disabledMessageSuppress.enter()
	_ = pane.SetDisabled(true)
	restore()
}

// OnTabPaneDisabled disables the corresponding tab (Python's
// _on_tab_pane_disabled).
func (tc *TabbedContent) OnTabPaneDisabled(event *TabPaneDisabled) {
	if event == nil || event.TabPane == nil {
		return
	}
	event.Stop()
	tab, err := tc.GetTab(event.TabPane)
	if err != nil {
		return
	}
	restore := tab.disabledMessageSuppress.enter()
	_ = tab.SetDisabled(true)
	restore()
}

// OnTabsTabEnabled enables the corresponding tab pane (Python's
// _on_tabs_tab_enabled).
func (tc *TabbedContent) OnTabsTabEnabled(event *TabsTabEnabled) {
	if event == nil || event.Tabs == nil {
		return
	}
	if !widgetSame(event.Tabs.ParentNode(), tc) {
		return
	}
	event.Stop()
	tabID := ""
	if event.Tab != nil {
		tabID = event.Tab.ID()
	}
	switcher := tc.contentSwitcher()
	if switcher == nil {
		return
	}
	child, err := switcher.GetChildByID(ContentTabSansPrefix(tabID))
	if err != nil {
		return
	}
	pane, ok := child.(*TabPane)
	if !ok {
		return
	}
	restore := pane.disabledMessageSuppress.enter()
	_ = pane.SetDisabled(false)
	restore()
}

// OnTabPaneEnabled enables the corresponding tab (Python's
// _on_tab_pane_enabled).
func (tc *TabbedContent) OnTabPaneEnabled(event *TabPaneEnabled) {
	if event == nil || event.TabPane == nil {
		return
	}
	event.Stop()
	tab, err := tc.GetTab(event.TabPane)
	if err != nil {
		return
	}
	// Python prevents Tab.Disabled here (matching upstream).
	restore := tab.disabledMessageSuppress.enter()
	_ = tab.SetDisabled(false)
	restore()
}

// DisableTab disables the tab with the given pane ID (Python's disable_tab).
func (tc *TabbedContent) DisableTab(tabID string) error {
	tabs := tc.contentTabs()
	if tabs == nil {
		return NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to disable.", txpycompat.StrRepr(tabID)))
	}
	_, err := tabs.Disable(tabID)
	return err
}

// EnableTab enables the tab with the given pane ID (Python's enable_tab).
func (tc *TabbedContent) EnableTab(tabID string) error {
	tabs := tc.contentTabs()
	if tabs == nil {
		return NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to enable.", txpycompat.StrRepr(tabID)))
	}
	_, err := tabs.Enable(tabID)
	return err
}

// HideTab hides the tab with the given pane ID (Python's hide_tab).
func (tc *TabbedContent) HideTab(tabID string) error {
	tabs := tc.contentTabs()
	if tabs == nil {
		return NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to hide.", txpycompat.StrRepr(tabID)))
	}
	_, err := tabs.Hide(tabID)
	return err
}

// ShowTab shows the tab with the given pane ID (Python's show_tab).
func (tc *TabbedContent) ShowTab(tabID string) error {
	tabs := tc.contentTabs()
	if tabs == nil {
		return NewTabsTabError(fmt.Sprintf("There is no tab with ID %s to show.", txpycompat.StrRepr(tabID)))
	}
	_, err := tabs.Show(tabID)
	return err
}

// Compile-time interface checks.
var (
	_ MessageItem = (*TabbedContentTabActivated)(nil)
	_ MessageItem = (*TabbedContentCleared)(nil)
)

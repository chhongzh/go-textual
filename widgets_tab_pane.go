package textual

// widgets_tab_pane.go is a Go port of textual/widgets/_tab_pane.py and of the
// TabPane portion of textual/widgets/_tabbed_content.py.
//
// TabPane is a container for switchable content, with an additional title. It
// is intended to be used with TabbedContent.

// tabPaneDefaultCSS is TabPane.DEFAULT_CSS.
const tabPaneDefaultCSS = `
    TabPane {
        height: auto;
    }
    `

func init() {
	css := tabPaneDefaultCSS
	RegisterWidgetClass(&TabPane{}, WidgetClassConfig{DefaultCSS: &css})
	RegisterMessageMeta((*TabPaneMessage)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabPaneDisabled)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabPaneEnabled)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabPaneFocused)(nil), MessageMeta{Bubble: true})
}

// ---------------------------------------------------------------------------
// TabPane messages
// ---------------------------------------------------------------------------

// TabPaneMessage is the base class for TabPane messages (Python's
// TabPane.TabPaneMessage).
type TabPaneMessage struct {
	Message
	// TabPane is the TabPane that is the object of this message.
	TabPane *TabPane
}

// Control returns the tab pane that is the object of this message.
func (m *TabPaneMessage) Control() any {
	if m == nil {
		return nil
	}
	return m.TabPane
}

// TabPaneDisabled is sent when a tab pane is disabled via its reactive disabled
// (Python's TabPane.Disabled).
type TabPaneDisabled struct {
	TabPaneMessage
}

// NewTabPaneDisabled constructs a TabPaneDisabled message.
func NewTabPaneDisabled(tabPane *TabPane) *TabPaneDisabled {
	message := &TabPaneDisabled{TabPaneMessage: TabPaneMessage{TabPane: tabPane}}
	InitMessage(message)
	return message
}

// TabPaneEnabled is sent when a tab pane is enabled via its reactive disabled
// (Python's TabPane.Enabled).
type TabPaneEnabled struct {
	TabPaneMessage
}

// NewTabPaneEnabled constructs a TabPaneEnabled message.
func NewTabPaneEnabled(tabPane *TabPane) *TabPaneEnabled {
	message := &TabPaneEnabled{TabPaneMessage: TabPaneMessage{TabPane: tabPane}}
	InitMessage(message)
	return message
}

// TabPaneFocused is sent when a child widget is focused (Python's
// TabPane.Focused).
type TabPaneFocused struct {
	TabPaneMessage
}

// NewTabPaneFocused constructs a TabPaneFocused message.
func NewTabPaneFocused(tabPane *TabPane) *TabPaneFocused {
	message := &TabPaneFocused{TabPaneMessage: TabPaneMessage{TabPane: tabPane}}
	InitMessage(message)
	return message
}

// ---------------------------------------------------------------------------
// TabPane
// ---------------------------------------------------------------------------

// TabPane is a container for switchable content, with an additional title
// (Python's TabPane).
type TabPane struct {
	Widget

	title *Content

	// disabledMessageSuppress suppresses the Disabled/Enabled message posted
	// by WatchDisabled for the goroutine that entered it. TabbedContent uses it
	// while synchronising the disabled state of a tab's pane (Python prevents
	// TabPane.Disabled around that assignment).
	disabledMessageSuppress goroutineSuppress
}

// Init initializes the embedded TabPane for a type that embeds it (Python's
// TabPane.__init__ hook for subclasses). The title defaults to empty.
func (p *TabPane) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = p
	}
	p.Widget.Init(owner, options...)
	p.title = p.RenderStr("")
}

// NewTabPane creates a TabPane.
//
// title is the title of the TabPane (displayed in a tab label). Options may be
// child widgets or WidgetOption values (name, id, classes, disabled).
func NewTabPane(title any, options ...any) *TabPane {
	widgetOptions := make([]WidgetOption, 0, len(options))
	children := make([]any, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		default:
			if option != nil {
				children = append(children, option)
			}
		}
	}
	if len(children) > 0 {
		widgetOptions = append(widgetOptions, WithChildren(children...))
	}
	pane := &TabPane{}
	pane.Widget.Init(pane, widgetOptions...)
	pane.title = pane.RenderStr(title)
	return pane
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (tp *TabPane) DOMCSSTypeName() string { return "TabPane" }

// DOMCanFocus returns can_focus=False (the Widget default).
func (tp *TabPane) DOMCanFocus() bool { return false }

// Title returns the rendered title content of the pane (Python's _title).
func (tp *TabPane) Title() *Content {
	if tp == nil {
		return nil
	}
	return tp.title
}

// WatchDisabled notifies the parent TabbedContent that a tab pane was
// enabled/disabled (Python's _watch_disabled), then runs the Widget disabled
// watcher.
func (tp *TabPane) WatchDisabled(disabled bool) {
	if !tp.disabledMessageSuppress.active() {
		if disabled {
			tp.PostMessage(NewTabPaneDisabled(tp))
		} else {
			tp.PostMessage(NewTabPaneEnabled(tp))
		}
	}
	tabsWatchDisabled(&tp.Widget, disabled)
}

// OnDescendantFocus tells the TabbedContent parent that something is focused
// in this pane (Python's _on_descendant_focus).
func (tp *TabPane) OnDescendantFocus(event *DescendantFocus) {
	tp.PostMessage(NewTabPaneFocused(tp))
}

// Compile-time interface checks.
var (
	_ MessageItem = (*TabPaneDisabled)(nil)
	_ MessageItem = (*TabPaneEnabled)(nil)
	_ MessageItem = (*TabPaneFocused)(nil)
)

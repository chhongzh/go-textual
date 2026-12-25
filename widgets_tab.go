package textual

// widgets_tab.go is a Go port of textual/widgets/_tab.py.
//
// Tab is a single tab within a Tabs widget. Python's Tab subclasses Static,
// which provides the content/visual handling and the update() method; this
// port mirrors that relationship by embedding Static.

// tabDefaultCSS is Tab.DEFAULT_CSS (Python's Tab overrides Static.DEFAULT_CSS).
const tabDefaultCSS = `
    Tab {
        width: auto;
        height: 1;
        padding: 0 1;
        text-align: center;
        color: $foreground 50%;
        pointer: pointer;

        &:ansi {
            text-style: dim;
            &.-active {
                text-style: not dim bold;
            }
        }

        &:hover {
            color: $foreground;
        }
        &:disabled {
            color: $foreground 25%;
        }

        &.-active {
            color: $foreground;
        }
        &.-hidden {
            display: none;
        }
    }
    `

func init() {
	css := tabDefaultCSS
	allowSelect := false
	RegisterWidgetClass(&Tab{}, WidgetClassConfig{
		DefaultCSS:  &css,
		AllowSelect: &allowSelect,
	})
	RegisterDOMNodeClass(&Tab{}, DOMNodeClassConfig{DefaultCSS: &css})
	RegisterMessageMeta((*TabMessage)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabClicked)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabDisabled)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabEnabled)(nil), MessageMeta{Bubble: true})
	RegisterMessageMeta((*TabRelabelled)(nil), MessageMeta{Bubble: true})
}

// ---------------------------------------------------------------------------
// Tab messages
// ---------------------------------------------------------------------------

// TabMessage is the base class for Tab-related messages (Python's
// Tab.TabMessage). These are mostly intended for internal use when interacting
// with Tabs.
type TabMessage struct {
	Message
	// Tab is the tab that is the object of this message.
	Tab *Tab
}

// Control returns the tab that is the object of this message.
func (m *TabMessage) Control() any {
	if m == nil {
		return nil
	}
	return m.Tab
}

// TabClicked is posted when a tab is clicked (Python's Tab.Clicked).
type TabClicked struct {
	TabMessage
}

// NewTabClicked constructs a TabClicked message.
func NewTabClicked(tab *Tab) *TabClicked {
	message := &TabClicked{TabMessage: TabMessage{Tab: tab}}
	InitMessage(message)
	return message
}

// TabDisabled is posted when a tab is disabled (Python's Tab.Disabled).
type TabDisabled struct {
	TabMessage
}

// NewTabDisabled constructs a TabDisabled message.
func NewTabDisabled(tab *Tab) *TabDisabled {
	message := &TabDisabled{TabMessage: TabMessage{Tab: tab}}
	InitMessage(message)
	return message
}

// TabEnabled is posted when a tab is enabled (Python's Tab.Enabled).
type TabEnabled struct {
	TabMessage
}

// NewTabEnabled constructs a TabEnabled message.
func NewTabEnabled(tab *Tab) *TabEnabled {
	message := &TabEnabled{TabMessage: TabMessage{Tab: tab}}
	InitMessage(message)
	return message
}

// TabRelabelled is posted when a tab is relabelled (Python's Tab.Relabelled).
type TabRelabelled struct {
	TabMessage
}

// NewTabRelabelled constructs a TabRelabelled message.
func NewTabRelabelled(tab *Tab) *TabRelabelled {
	message := &TabRelabelled{TabMessage: TabMessage{Tab: tab}}
	InitMessage(message)
	return message
}

// ---------------------------------------------------------------------------
// Tab
// ---------------------------------------------------------------------------

// Tab is a widget to manage a single tab within a Tabs widget (Python's Tab,
// a Static subclass).
type Tab struct {
	Static

	label *Content

	// disabledMessageSuppress suppresses the Disabled/Enabled message posted
	// by WatchDisabled for the goroutine that entered it. TabbedContent uses it
	// while synchronising the disabled state of a pane's tab (Python prevents
	// Tab.Disabled around that assignment).
	disabledMessageSuppress goroutineSuppress
}

// Init initializes the embedded Tab for a type that embeds it (Python's
// Tab.__init__ hook for subclasses). The label defaults to empty.
func (t *Tab) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.initTab(owner, "", options)
}

// NewTab creates a Tab.
//
// label may be a string (parsed as markup), a *Content or a *richcore.Text. The
// options are WidgetOption values (name, id, classes, disabled).
func NewTab(label any, options ...WidgetOption) *Tab {
	tab := &Tab{}
	tab.initTab(tab, label, options)
	return tab
}

// initTab initialises a Tab (or an embedding type such as ContentTab) for
// owner.
func (t *Tab) initTab(owner any, label any, options []WidgetOption) {
	// Python's Tab.__init__ calls Static.__init__ without content (expand and
	// shrink default to false) and then sets the label property, which calls
	// update().
	initStaticWidget(owner, &t.Static, nil, staticConfig{}, options)

	content, err := ContentFromText(label)
	if err != nil {
		panic(err)
	}
	t.label = content
	t.Update(content)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (t *Tab) DOMCSSTypeName() string { return "Tab" }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (t *Tab) DOMAllowSelect() bool { return false }

// DOMCanFocus returns can_focus=False.
func (t *Tab) DOMCanFocus() bool { return false }

// Label returns the label for the tab (Python's Tab.label property).
func (t *Tab) Label() *Content {
	if t == nil {
		return nil
	}
	return t.label
}

// SetLabel sets the label for the tab (Python's Tab.label setter). label may
// be a string, *Content or *richcore.Text.
func (t *Tab) SetLabel(label any) error {
	content, err := ContentFromText(label)
	if err != nil {
		return err
	}
	t.label = content
	t.Update(content)
	return nil
}

// LabelText returns the undecorated text of the label (Python's label_text
// property).
func (t *Tab) LabelText() string {
	label := t.Label()
	if label == nil {
		return ""
	}
	return label.Plain()
}

// Update updates the tab's content and posts a Relabelled message (Python's
// Tab.update, which overrides Static.update). It panics with a *VisualError
// (mirroring Python's VisualError exception) when content cannot be
// visualized.
func (t *Tab) Update(content any, layout ...bool) {
	t.PostMessage(NewTabRelabelled(t))
	if err := t.Static.Update(content, layout...); err != nil {
		panic(err)
	}
}

// OnClick informs the Tabs widget that the tab was clicked (Python's
// _on_click).
func (t *Tab) OnClick(_ *Click) {
	t.PostMessage(NewTabClicked(t))
}

// WatchDisabled notifies the parent Tabs that a tab was enabled/disabled
// (Python's _watch_disabled), then runs the Widget disabled watcher.
func (t *Tab) WatchDisabled(disabled bool) {
	if !t.disabledMessageSuppress.active() {
		if disabled {
			t.PostMessage(NewTabDisabled(t))
		} else {
			t.PostMessage(NewTabEnabled(t))
		}
	}
	tabsWatchDisabled(&t.Widget, disabled)
}

// Compile-time interface checks.
var (
	_ MessageItem = (*TabClicked)(nil)
	_ MessageItem = (*TabDisabled)(nil)
	_ MessageItem = (*TabEnabled)(nil)
	_ MessageItem = (*TabRelabelled)(nil)
)

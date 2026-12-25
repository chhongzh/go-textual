package textual

import (
	txbinding "github.com/chhongzh/go-textual/binding"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// widgets_collapsible.go is a faithful Go port of
// textual/widgets/_collapsible.py and textual/widgets/collapsible.py.

var collapsibleTitleDefaultCSS = `
    CollapsibleTitle {
        width: auto;
        height: auto;        
        padding: 0 1;        
        text-style: $block-cursor-blurred-text-style;
        color: $block-cursor-blurred-foreground;
        pointer: pointer;

        &:hover {
            background: $block-hover-background;
            color: $foreground;
        }
        &:focus {
            text-style: $block-cursor-text-style;
            background: $block-cursor-background;
            color: $block-cursor-foreground;
        }
    }
    `

// CollapsibleTitleOption configures a CollapsibleTitle.
type CollapsibleTitleOption func(*collapsibleTitleConfig)

type collapsibleTitleConfig struct {
	collapsed       bool
	collapsedSymbol string
	expandedSymbol  string
}

// WithCollapsibleTitleCollapsed sets the collapsed state of the title.
func WithCollapsibleTitleCollapsed(collapsed bool) CollapsibleTitleOption {
	return func(config *collapsibleTitleConfig) { config.collapsed = collapsed }
}

// WithCollapsibleTitleCollapsedSymbol sets the symbol shown when collapsed.
func WithCollapsibleTitleCollapsedSymbol(symbol string) CollapsibleTitleOption {
	return func(config *collapsibleTitleConfig) { config.collapsedSymbol = symbol }
}

// WithCollapsibleTitleExpandedSymbol sets the symbol shown when expanded.
func WithCollapsibleTitleExpandedSymbol(symbol string) CollapsibleTitleOption {
	return func(config *collapsibleTitleConfig) { config.expandedSymbol = symbol }
}

// CollapsibleTitle is the title and symbol for the Collapsible (Python's
// CollapsibleTitle).
type CollapsibleTitle struct {
	Static

	collapsedReactive *txreactive.Reactive[bool]
	labelReactive     *txreactive.Reactive[*Content]

	// CollapsedSymbol is the symbol shown before the label when collapsed
	// (Python's collapsed_symbol).
	CollapsedSymbol string
	// ExpandedSymbol is the symbol shown before the label when expanded
	// (Python's expanded_symbol).
	ExpandedSymbol string
}

// DOMCSSTypeName returns the CSS type name.
func (t *CollapsibleTitle) DOMCSSTypeName() string { return "CollapsibleTitle" }

// DOMBindingGroupTitle returns the binding group title (Python's
// BINDING_GROUP_TITLE).
func (t *CollapsibleTitle) DOMBindingGroupTitle() string { return "Collapsible" }

// DOMBindings returns the keyboard bindings for CollapsibleTitle.
func (t *CollapsibleTitle) DOMBindings() []txbinding.BindingType { return collapsibleTitleBindings() }

func collapsibleTitleBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("enter", "toggle_collapsible", txbinding.WithBindingDescription("Toggle collapsible"), txbinding.WithBindingShow(false)),
	}
}

// NewCollapsibleTitle creates a CollapsibleTitle (Python's
// CollapsibleTitle(*, label, collapsed_symbol, expanded_symbol, collapsed)).
func NewCollapsibleTitle(label any, options ...any) *CollapsibleTitle {
	config := collapsibleTitleConfig{
		collapsed:       true,
		collapsedSymbol: "▶",
		expandedSymbol:  "▼",
	}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case CollapsibleTitleOption:
			if value != nil {
				value(&config)
			}
		}
	}
	title := &CollapsibleTitle{}
	title.initCollapsibleTitle(title, label, config, widgetOptions)
	return title
}

// Init initialises the embedded CollapsibleTitle for a type that embeds it
// (Python's CollapsibleTitle.__init__ hook for subclasses).
func (t *CollapsibleTitle) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.initCollapsibleTitle(owner, nil, collapsibleTitleConfig{
		collapsed:       true,
		collapsedSymbol: "▶",
		expandedSymbol:  "▼",
	}, options)
}

// initCollapsibleTitle initialises the embedded Static and CollapsibleTitle
// state for owner.
func (t *CollapsibleTitle) initCollapsibleTitle(owner any, label any, config collapsibleTitleConfig, options []WidgetOption) {
	t.Widget.Init(owner, options...)

	t.CollapsedSymbol = config.collapsedSymbol
	t.ExpandedSymbol = config.expandedSymbol

	t.collapsedReactive = txreactive.NewReactive(true)
	t.labelReactive = txreactive.NewReactive[*Content](NewContent("Toggle"))
	_ = t.collapsedReactive.PrivateWatch(func(_ bool) { t.updateLabel() })
	_ = t.labelReactive.PrivateWatch(func(_ *Content) { t.updateLabel() })
	_ = t.collapsedReactive.Bind(t, "collapsed")
	_ = t.labelReactive.Bind(t, "label")

	// Python: self.label = Content.from_text(label)
	if label == nil {
		label = ""
	}
	labelContent, err := ContentFromText(label)
	if err != nil {
		panic(err)
	}
	if labelContent == nil {
		labelContent = EmptyContent()
	}
	_ = t.labelReactive.Set(labelContent)
	// Python: self.collapsed = collapsed
	_ = t.collapsedReactive.Set(config.collapsed)
}

// Collapsed returns whether the title is collapsed (Python's
// CollapsibleTitle.collapsed reactive).
func (t *CollapsibleTitle) Collapsed() bool { return t.collapsedReactive.Get() }

// SetCollapsed sets whether the title is collapsed.
func (t *CollapsibleTitle) SetCollapsed(collapsed bool) error {
	return t.collapsedReactive.Set(collapsed)
}

// CollapsedReactive returns the bound collapsed reactive.
func (t *CollapsibleTitle) CollapsedReactive() *txreactive.Reactive[bool] { return t.collapsedReactive }

// Label returns the title label content (Python's CollapsibleTitle.label).
func (t *CollapsibleTitle) Label() *Content { return t.labelReactive.Get() }

// SetLabel sets the title label, parsing markup (Python's validate_label and
// label reactive setter).
func (t *CollapsibleTitle) SetLabel(label any) error {
	content := t.ValidateLabel(label)
	if t.labelReactive.IsInitialized() {
		if current := t.labelReactive.Get(); current != nil && current.Equal(content) {
			return nil
		}
	}
	return t.labelReactive.Set(content)
}

// LabelReactive returns the bound label reactive.
func (t *CollapsibleTitle) LabelReactive() *txreactive.Reactive[*Content] { return t.labelReactive }

// ValidateLabel converts label into Content (Python's validate_label).
func (t *CollapsibleTitle) ValidateLabel(label any) *Content {
	content, err := ContentFromText(label)
	if err != nil {
		panic(err)
	}
	if content == nil {
		return EmptyContent()
	}
	return content
}

// updateLabel updates the Static content with the current symbol and label
// (Python's _update_label).
func (t *CollapsibleTitle) updateLabel() {
	symbol := t.ExpandedSymbol
	if t.Collapsed() {
		symbol = t.CollapsedSymbol
	}
	label := t.Label()
	if label == nil {
		label = EmptyContent()
	}
	_ = t.Update(ContentAssemble([]any{symbol, " ", label}))
}

// OnClick informs the ancestor that we want to toggle (Python's _on_click).
func (t *CollapsibleTitle) OnClick(event *Click) {
	if event != nil {
		event.Stop()
	}
	t.PostMessage(NewCollapsibleTitleToggle())
}

// ActionToggleCollapsible toggles the state of the parent collapsible
// (Python's action_toggle_collapsible).
func (t *CollapsibleTitle) ActionToggleCollapsible() {
	t.PostMessage(NewCollapsibleTitleToggle())
}

// CollapsibleTitleToggle is the message requesting a toggle (Python's
// CollapsibleTitle.Toggle).
type CollapsibleTitleToggle struct {
	Message
}

// NewCollapsibleTitleToggle constructs a CollapsibleTitleToggle message.
func NewCollapsibleTitleToggle() *CollapsibleTitleToggle {
	message := &CollapsibleTitleToggle{}
	InitMessage(message)
	return message
}

// Compile time check that CollapsibleTitleToggle implements MessageItem.
var _ MessageItem = (*CollapsibleTitleToggle)(nil)

var collapsibleContentsDefaultCSS = `
        Contents {
            width: 100%;
            height: auto;
            padding: 1 0 0 3;            
        }
        `

// Contents is the container holding a Collapsible's contents (Python's
// Collapsible.Contents).
type Contents struct {
	Container
}

// DOMCSSTypeName returns the CSS type name.
func (c *Contents) DOMCSSTypeName() string { return "Contents" }

// DOMDefaultCSS returns the Contents DEFAULT_CSS.
func (c *Contents) DOMDefaultCSS() string { return collapsibleContentsDefaultCSS }

// Init initializes the embedded Contents for a type that embeds it (Python's
// Contents.__init__ hook for subclasses).
func (c *Contents) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	c.Widget.Init(owner, options...)
}

// NewContents creates a Contents container.
func NewContents(options ...WidgetOption) *Contents {
	contents := &Contents{}
	contents.Init(contents, options...)
	return contents
}

// CollapsibleContents is an alias for Contents (Python's Collapsible.Contents).
type CollapsibleContents = Contents

var collapsibleDefaultCSS = `
    Collapsible {
        width: 1fr;
        height: auto;
        background: $surface;
        border-top: hkey $background;
        padding-bottom: 1;
        padding-left: 1;

        &:focus-within {
            background-tint: $foreground 5%;
        }

        &.-collapsed > Contents {
            display: none;   
        }
        &:ansi {
            border-top: hkey ansi_blue;
            background: $panel;
        }
    }
    `

// CollapsibleOption configures a Collapsible created by NewCollapsible.
type CollapsibleOption func(*collapsibleConfig)

type collapsibleConfig struct {
	title           string
	collapsed       bool
	collapsedSymbol string
	expandedSymbol  string
	children        []any
}

// WithCollapsibleTitle sets the title of the collapsible (Python's title=
// keyword argument).
func WithCollapsibleTitle(title string) CollapsibleOption {
	return func(config *collapsibleConfig) { config.title = title }
}

// WithCollapsibleCollapsed sets the initial collapsed state (Python's
// collapsed= keyword argument).
func WithCollapsibleCollapsed(collapsed bool) CollapsibleOption {
	return func(config *collapsibleConfig) { config.collapsed = collapsed }
}

// WithCollapsibleCollapsedSymbol sets the symbol shown before the title when
// collapsed (Python's collapsed_symbol= keyword argument).
func WithCollapsibleCollapsedSymbol(symbol string) CollapsibleOption {
	return func(config *collapsibleConfig) { config.collapsedSymbol = symbol }
}

// WithCollapsibleExpandedSymbol sets the symbol shown before the title when
// expanded (Python's expanded_symbol= keyword argument).
func WithCollapsibleExpandedSymbol(symbol string) CollapsibleOption {
	return func(config *collapsibleConfig) { config.expandedSymbol = symbol }
}

// WithCollapsibleSymbols sets both the collapsed and expanded symbols.
func WithCollapsibleSymbols(collapsedSymbol, expandedSymbol string) CollapsibleOption {
	return func(config *collapsibleConfig) {
		config.collapsedSymbol = collapsedSymbol
		config.expandedSymbol = expandedSymbol
	}
}

// WithCollapsibleChildren sets children which will be displayed inside the
// collapsible's Contents container.
func WithCollapsibleChildren(children ...any) CollapsibleOption {
	return func(config *collapsibleConfig) {
		config.children = append(config.children, children...)
	}
}

// Collapsible is a collapsible container (Python's Collapsible).
type Collapsible struct {
	Widget

	collapsedReactive *txreactive.Reactive[bool]
	titleReactive     *txreactive.Reactive[string]

	title        *CollapsibleTitle
	contentsList []any
}

// DOMCSSTypeName returns the CSS type name.
func (c *Collapsible) DOMCSSTypeName() string { return "Collapsible" }

// NewCollapsible creates a Collapsible (Python's Collapsible(*children,
// title="Toggle", collapsed=True, collapsed_symbol="▶",
// expanded_symbol="▼", ...)).
//
// Options may be CollapsibleOption values, WidgetOption values (name, id,
// classes, disabled, ...), or child widgets which will be displayed inside the
// collapsible's Contents container.
func NewCollapsible(options ...any) *Collapsible {
	config := collapsibleConfig{
		title:           "Toggle",
		collapsed:       true,
		collapsedSymbol: "▶",
		expandedSymbol:  "▼",
	}
	widgetOptions := make([]WidgetOption, 0, len(options))
	arguments := make([]any, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case CollapsibleOption:
			if value != nil {
				value(&config)
			}
		case nil:
			continue
		default:
			if widgetOf(value) != nil {
				arguments = append(arguments, value)
			}
		}
	}
	collapsible := &Collapsible{}
	collapsible.initCollapsible(collapsible, config, widgetOptions, arguments)
	return collapsible
}

// Init initializes the embedded Collapsible for a type that embeds it
// (Python's Collapsible.__init__ hook for subclasses).
func (c *Collapsible) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	c.initCollapsible(owner, collapsibleConfig{
		title:           "Toggle",
		collapsed:       true,
		collapsedSymbol: "▶",
		expandedSymbol:  "▼",
	}, options, nil)
}

// initCollapsible initialises the embedded Widget and Collapsible state for
// owner.
func (c *Collapsible) initCollapsible(owner any, config collapsibleConfig, options []WidgetOption, children []any) {
	c.Widget.Init(owner, options...)

	c.title = NewCollapsibleTitle(
		config.title,
		WithCollapsibleTitleCollapsed(config.collapsed),
		WithCollapsibleTitleCollapsedSymbol(config.collapsedSymbol),
		WithCollapsibleTitleExpandedSymbol(config.expandedSymbol),
	)

	c.collapsedReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(false))
	_ = c.collapsedReactive.Watch(func(collapsed bool) { c.watchCollapsed(collapsed) })
	c.titleReactive = txreactive.NewReactive("Toggle")
	_ = c.titleReactive.Watch(func(title string) { c.WatchTitle(title) })
	_ = c.collapsedReactive.Bind(c, "collapsed")
	_ = c.titleReactive.Bind(c, "title")

	// Python: self.title = title
	_ = c.titleReactive.Set(config.title)

	// Python: self._contents_list = list(children)
	c.contentsList = make([]any, 0, len(config.children)+len(children)+len(c.pendingChildren))
	c.contentsList = append(c.contentsList, config.children...)
	c.contentsList = append(c.contentsList, children...)
	// Children supplied via WithChildren are also placed inside the Contents
	// container (Python's compose_add_child appends to _contents_list).
	if len(c.pendingChildren) > 0 {
		c.contentsList = append(c.contentsList, c.pendingChildren...)
		c.pendingChildren = nil
	}

	// Python: self.collapsed = collapsed
	_ = c.collapsedReactive.Set(config.collapsed)
}

// Collapsed returns whether the collapsible is collapsed (Python's Collapsible
// reactive).
func (c *Collapsible) Collapsed() bool { return c.collapsedReactive.Get() }

// SetCollapsed sets whether the collapsible is collapsed.
func (c *Collapsible) SetCollapsed(collapsed bool) error {
	return c.collapsedReactive.Set(collapsed)
}

// CollapsedReactive returns the bound collapsed reactive.
func (c *Collapsible) CollapsedReactive() *txreactive.Reactive[bool] { return c.collapsedReactive }

// Title returns the title of the collapsible (Python's Collapsible.title
// reactive).
func (c *Collapsible) Title() string { return c.titleReactive.Get() }

// SetTitle sets the title of the collapsible.
func (c *Collapsible) SetTitle(title string) error { return c.titleReactive.Set(title) }

// TitleReactive returns the bound title reactive.
func (c *Collapsible) TitleReactive() *txreactive.Reactive[string] { return c.titleReactive }

// TitleWidget returns the CollapsibleTitle widget (Python's `_title`).
func (c *Collapsible) TitleWidget() *CollapsibleTitle { return c.title }

// WatchTitle updates the title widget label (Python's _watch_title).
func (c *Collapsible) WatchTitle(title string) {
	if c.title != nil {
		_ = c.title.SetLabel(title)
	}
}

// OnCollapsibleTitleToggle handles a toggle request from the title (Python's
// _on_collapsible_title_toggle).
func (c *Collapsible) OnCollapsibleTitleToggle(event *CollapsibleTitleToggle) {
	if event != nil {
		event.Stop()
	}
	_ = c.SetCollapsed(!c.Collapsed())
}

// watchCollapsed updates the collapsed state and posts a message when the
// reactive is changed (Python's _watch_collapsed).
func (c *Collapsible) watchCollapsed(collapsed bool) {
	c.updateCollapsed(collapsed)
	if c.Collapsed() {
		c.PostMessage(NewCollapsibleCollapsed(c))
	} else {
		c.PostMessage(NewCollapsibleExpanded(c))
	}
	if c.IsMounted() {
		c.CallAfterRefresh(func() { c.ScrollVisible() })
	}
}

// updateCollapsed updates children to match the collapsed state (Python's
// _update_collapsed).
func (c *Collapsible) updateCollapsed(collapsed bool) {
	if c.title != nil {
		_ = c.title.SetCollapsed(collapsed)
	}
	_ = c.SetClass(collapsed, "-collapsed")
}

// OnMount initialises the collapsed state (Python's _on_mount).
func (c *Collapsible) OnMount(_ *Mount) {
	if c.title != nil {
		_ = c.title.SetCollapsed(c.Collapsed())
	}
	// Apply the collapsed class without an immediate styles update: during
	// mount the screen pump is awaiting this widget, so a synchronous update
	// through App.UpdateStyles would deadlock. The screen's own post-mount
	// refresh picks up the class.
	_ = c.SetClassWithUpdate(c.Collapsed(), false, "-collapsed")
}

// OnCompose composes the collapsible's children (Python composes via
// compose_add_child, which appends to _contents_list).
//
// In Go, ComposeWith(collapsible, child...) attaches child to the base Widget
// pending children before the widget's Compose runs, and the base
// ComposeInternal drains pending children before calling Compose. Moving any
// pending children into the contents list here ensures they are mounted inside
// the Contents container as in Python.
func (c *Collapsible) OnCompose(event *Compose) {
	if len(c.pendingChildren) > 0 {
		c.contentsList = append(c.contentsList, c.pendingChildren...)
		c.pendingChildren = nil
	}
	c.Widget.OnCompose(event)
}

// Compose yields the title and the Contents container (Python's compose).
func (c *Collapsible) Compose() []any {
	// Also move any pending children (normally handled by OnCompose above).
	if len(c.pendingChildren) > 0 {
		c.contentsList = append(c.contentsList, c.pendingChildren...)
		c.pendingChildren = nil
	}
	contents := NewContents()
	result := make([]any, 0, 2)
	if c.title != nil {
		result = append(result, c.title)
	}
	result = append(result, ComposeWith(contents, c.contentsList...))
	return result
}

// ComposeAddChild attaches a widget to the contents list (Python's
// compose_add_child).
func (c *Collapsible) ComposeAddChild(widget any) {
	c.contentsList = append(c.contentsList, widget)
}

// CollapsibleToggled is the parent class subclassed by Collapsible messages
// (Python's Collapsible.Toggled). It can be handled to handle expansions and
// collapses in the same way.
type CollapsibleToggled struct {
	Message
	// Collapsible is the collapsible that was toggled.
	Collapsible *Collapsible
}

// NewCollapsibleToggled constructs a CollapsibleToggled message.
func NewCollapsibleToggled(collapsible *Collapsible) *CollapsibleToggled {
	message := &CollapsibleToggled{Collapsible: collapsible}
	InitMessage(message)
	return message
}

// Control returns the collapsible that was toggled (an alias for Collapsible).
// It returns an untyped nil when there is no collapsible, matching Python None.
func (m *CollapsibleToggled) Control() any {
	if m == nil || m.Collapsible == nil {
		return nil
	}
	return m.Collapsible
}

// CollapsibleExpanded is sent when the Collapsible widget is expanded
// (Python's Collapsible.Expanded).
type CollapsibleExpanded struct {
	CollapsibleToggled
}

// NewCollapsibleExpanded constructs a CollapsibleExpanded message.
func NewCollapsibleExpanded(collapsible *Collapsible) *CollapsibleExpanded {
	message := &CollapsibleExpanded{
		CollapsibleToggled: CollapsibleToggled{Collapsible: collapsible},
	}
	InitMessage(message)
	return message
}

// CollapsibleCollapsed is sent when the Collapsible widget is collapsed
// (Python's Collapsible.Collapsed).
type CollapsibleCollapsed struct {
	CollapsibleToggled
}

// NewCollapsibleCollapsed constructs a CollapsibleCollapsed message.
func NewCollapsibleCollapsed(collapsible *Collapsible) *CollapsibleCollapsed {
	message := &CollapsibleCollapsed{
		CollapsibleToggled: CollapsibleToggled{Collapsible: collapsible},
	}
	InitMessage(message)
	return message
}

// Compile time checks that Collapsible messages implement MessageItem.
var (
	_ MessageItem = (*CollapsibleToggled)(nil)
	_ MessageItem = (*CollapsibleExpanded)(nil)
	_ MessageItem = (*CollapsibleCollapsed)(nil)
)

func builtinWidgetConfigCollapsibleTitle() *WidgetClassConfig {
	return &WidgetClassConfig{
		DefaultCSS:  &collapsibleTitleDefaultCSS,
		Bindings:    collapsibleTitleBindings(),
		CanFocus:    controlsBoolPtr(true),
		AllowSelect: controlsBoolPtr(false),
	}
}

func builtinWidgetConfigCollapsible() *WidgetClassConfig {
	return &WidgetClassConfig{
		DefaultCSS:    &collapsibleDefaultCSS,
		AllowMaximize: controlsBoolPtr(true),
	}
}

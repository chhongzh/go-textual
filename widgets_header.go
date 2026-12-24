package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// widgets_header.go is a faithful Go port of
// textual/widgets/_header.py (and the re-export shim textual/widgets/header.py).
//
// Header is a widget docked to the top of the screen, showing an icon, the
// app/screen title and (optionally) a clock. Clicking the header toggles a
// taller header.
//
// Go conventions used by this port:
//
//   - HeaderIcon, HeaderClockSpace, HeaderClock, HeaderTitle and Header are
//     value-embedded widgets registered with their Python class names and
//     DEFAULT_CSS.
//   - Reactive attributes are bound in the constructor and exposed through
//     accessors and *Reactive descriptors.
//   - Python watches the screen's reactive title / sub_title. In the Go port
//     Screen.Title and Screen.SubTitle are plain fields without change
//     notifications, so the Header additionally polls them on a short interval
//     and updates the title when they differ from the last rendered title.

import (
	"fmt"
	"reflect"
	"time"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// HeaderIcon
// ---------------------------------------------------------------------------

// HeaderIconDefaultCSS is the DEFAULT_CSS of HeaderIcon.
const HeaderIconDefaultCSS = `
    HeaderIcon {
        dock: left;
        padding: 0 1;
        width: 8;
        content-align: left middle;
    }

    HeaderIcon:hover {
        background: $foreground 10%;
    }
    `

func init() {
	css := HeaderIconDefaultCSS
	RegisterWidgetClass(&HeaderIcon{}, WidgetClassConfig{DefaultCSS: &css})
}

// HeaderIcon displays an "icon" on the left of the header (Python's
// HeaderIcon).
type HeaderIcon struct {
	Widget

	iconReactive *txreactive.Reactive[string]
}

// Init initializes the embedded HeaderIcon for a type that embeds it (Python's
// HeaderIcon.__init__ hook for subclasses).
func (h *HeaderIcon) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	h.initHeaderIcon(owner, widgetOptionsAny(options)...)
}

// NewHeaderIcon creates a HeaderIcon.
func NewHeaderIcon(options ...any) *HeaderIcon {
	icon := &HeaderIcon{}
	icon.initHeaderIcon(icon, options...)
	return icon
}

// initHeaderIcon initialises a HeaderIcon (or a type embedding it).
func (h *HeaderIcon) initHeaderIcon(owner any, options ...any) {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	h.Widget.Init(owner, widgetOptions...)
	h.iconReactive = txreactive.NewReactive("⭘", txreactive.WithReactiveInit(true))
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = h.iconReactive.Bind(host, "icon")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (h *HeaderIcon) DOMCSSTypeName() string { return "HeaderIcon" }

// DOMDefaultCSS returns the DEFAULT_CSS of HeaderIcon.
func (h *HeaderIcon) DOMDefaultCSS() string { return HeaderIconDefaultCSS }

// Icon returns the character used as the icon (Python's icon reactive).
func (h *HeaderIcon) Icon() string {
	if h == nil || h.iconReactive == nil {
		return ""
	}
	return h.iconReactive.Get()
}

// SetIcon sets the character used as the icon.
func (h *HeaderIcon) SetIcon(icon string) error {
	if h == nil || h.iconReactive == nil {
		return nil
	}
	return h.iconReactive.Set(icon)
}

// IconReactive returns the bound icon reactive descriptor.
func (h *HeaderIcon) IconReactive() *txreactive.Reactive[string] { return h.iconReactive }

// OnMount sets the tooltip or disables the icon when the command palette is
// disabled (Python's HeaderIcon.on_mount).
func (h *HeaderIcon) OnMount(event *Mount) {
	if widgetAppCommandPaletteEnabled(h.App()) {
		h.SetTooltip("Open the command palette")
	} else {
		_ = h.SetDisabled(true)
	}
}

// OnClick launches the command palette when the icon is clicked (Python's
// HeaderIcon.on_click).
func (h *HeaderIcon) OnClick(event *Click) {
	if event != nil {
		event.Stop()
	}
	_ = h.RunAction("app.command_palette")
}

// Render renders the header icon (Python's HeaderIcon.render).
func (h *HeaderIcon) Render() any {
	return h.Icon()
}

// ---------------------------------------------------------------------------
// HeaderClockSpace / HeaderClock
// ---------------------------------------------------------------------------

// HeaderClockSpaceDefaultCSS is the DEFAULT_CSS of HeaderClockSpace.
const HeaderClockSpaceDefaultCSS = `
    HeaderClockSpace {
        dock: right;
        width: 10;
        padding: 0 1;
    }
    `

func init() {
	css := HeaderClockSpaceDefaultCSS
	RegisterWidgetClass(&HeaderClockSpace{}, WidgetClassConfig{DefaultCSS: &css})
}

// HeaderClockSpace is the space taken up by the clock on the right of the
// header (Python's HeaderClockSpace).
type HeaderClockSpace struct {
	Widget
}

// Init initializes the embedded HeaderClockSpace for a type that embeds it
// (Python's HeaderClockSpace.__init__ hook for subclasses).
func (s *HeaderClockSpace) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.initHeaderClockSpace(owner, widgetOptionsAny(options)...)
}

// NewHeaderClockSpace creates a HeaderClockSpace.
func NewHeaderClockSpace(options ...any) *HeaderClockSpace {
	space := &HeaderClockSpace{}
	space.initHeaderClockSpace(space, options...)
	return space
}

// initHeaderClockSpace initialises a HeaderClockSpace (or a type embedding it).
func (s *HeaderClockSpace) initHeaderClockSpace(owner any, options ...any) {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	s.Widget.Init(owner, widgetOptions...)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (s *HeaderClockSpace) DOMCSSTypeName() string { return "HeaderClockSpace" }

// DOMDefaultCSS returns the DEFAULT_CSS of HeaderClockSpace.
func (s *HeaderClockSpace) DOMDefaultCSS() string { return HeaderClockSpaceDefaultCSS }

// Render renders empty space (Python's HeaderClockSpace.render).
func (s *HeaderClockSpace) Render() any { return "" }

// HeaderClockDefaultCSS is the DEFAULT_CSS of HeaderClock.
const HeaderClockDefaultCSS = `
    HeaderClock {
        background: $foreground-darken-1 5%;
        color: $foreground;
        text-opacity: 85%;
        content-align: center middle;
    }
    `

func init() {
	css := HeaderClockDefaultCSS
	RegisterWidgetClass(&HeaderClock{}, WidgetClassConfig{DefaultCSS: &css})
}

// HeaderClock displays a clock on the right of the header (Python's
// HeaderClock).
type HeaderClock struct {
	HeaderClockSpace

	timeFormatReactive *txreactive.Reactive[string]
}

// Init initializes the embedded HeaderClock for a type that embeds it
// (Python's HeaderClock.__init__ hook for subclasses).
func (c *HeaderClock) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	c.initHeaderClock(owner, widgetOptionsAny(options)...)
}

// NewHeaderClock creates a HeaderClock.
func NewHeaderClock(options ...any) *HeaderClock {
	clock := &HeaderClock{}
	clock.initHeaderClock(clock, options...)
	return clock
}

// initHeaderClock initialises a HeaderClock (or a type embedding it).
func (c *HeaderClock) initHeaderClock(owner any, options ...any) {
	optionValues := make([]any, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			optionValues = append(optionValues, value)
		}
	}
	c.HeaderClockSpace.initHeaderClockSpace(owner, optionValues...)
	c.timeFormatReactive = txreactive.NewReactive("%X", txreactive.WithReactiveInit(true))
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = c.timeFormatReactive.Bind(host, "time_format")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (c *HeaderClock) DOMCSSTypeName() string { return "HeaderClock" }

// DOMDefaultCSS returns the DEFAULT_CSS of HeaderClock.
func (c *HeaderClock) DOMDefaultCSS() string { return HeaderClockDefaultCSS }

// TimeFormat returns the strftime format used by the clock (Python's
// time_format reactive).
func (c *HeaderClock) TimeFormat() string {
	if c == nil || c.timeFormatReactive == nil {
		return ""
	}
	return c.timeFormatReactive.Get()
}

// SetTimeFormat sets the strftime format used by the clock.
func (c *HeaderClock) SetTimeFormat(format string) error {
	if c == nil || c.timeFormatReactive == nil {
		return nil
	}
	return c.timeFormatReactive.Set(format)
}

// TimeFormatReactive returns the bound time_format reactive descriptor.
func (c *HeaderClock) TimeFormatReactive() *txreactive.Reactive[string] { return c.timeFormatReactive }

// OnMount starts the clock refresh timer (Python's HeaderClock._on_mount).
func (c *HeaderClock) OnMount(event *Mount) {
	c.SetInterval(1, func() { c.Refresh() }, WithTimerName("update header clock"))
}

// Render renders the current time formatted with TimeFormat (Python's
// HeaderClock.render).
func (c *HeaderClock) Render() any {
	return rich.NewText(txpycompat.PyStrftime(time.Now(), c.TimeFormat()))
}

// ---------------------------------------------------------------------------
// HeaderTitle
// ---------------------------------------------------------------------------

// HeaderTitleDefaultCSS is the DEFAULT_CSS of HeaderTitle.
const HeaderTitleDefaultCSS = `
    HeaderTitle {
        text-wrap: nowrap;
        text-overflow: ellipsis;
        content-align: center middle;
        width: 100%;
    }
    `

func init() {
	css := HeaderTitleDefaultCSS
	RegisterWidgetClass(&HeaderTitle{}, WidgetClassConfig{DefaultCSS: &css})
}

// HeaderTitle displays the title / subtitle in the header (Python's
// HeaderTitle, a Static subclass).
type HeaderTitle struct {
	Static
}

// Init initializes the embedded HeaderTitle for a type that embeds it
// (Python's HeaderTitle.__init__ hook for subclasses).
func (t *HeaderTitle) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.initHeaderTitle(owner, "", widgetOptionsAny(options)...)
}

// NewHeaderTitle creates a HeaderTitle.
//
// A first positional non-option argument is used as the initial content (like
// Static.__init__(content)); otherwise the content defaults to "".
func NewHeaderTitle(options ...any) *HeaderTitle {
	title := &HeaderTitle{}
	content := any("")
	rest := options
	if len(options) > 0 {
		switch options[0].(type) {
		case WidgetOption, StaticOption, LabelOption, nil:
		default:
			content = options[0]
			rest = options[1:]
		}
	}
	title.initHeaderTitle(title, content, rest...)
	return title
}

// initHeaderTitle initialises a HeaderTitle (or a type embedding it).
func (t *HeaderTitle) initHeaderTitle(owner any, content any, options ...any) {
	static, widgetOptions := applyStaticOptions(options)
	initStaticWidget(owner, &t.Static, content, static, widgetOptions)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (t *HeaderTitle) DOMCSSTypeName() string { return "HeaderTitle" }

// DOMDefaultCSS returns the DEFAULT_CSS of HeaderTitle.
func (t *HeaderTitle) DOMDefaultCSS() string { return HeaderTitleDefaultCSS }

// ---------------------------------------------------------------------------
// Header
// ---------------------------------------------------------------------------

// HeaderDefaultCSS is the DEFAULT_CSS of Header.
const HeaderDefaultCSS = `
    Header {
        dock: top;
        width: 100%;
        background: $panel;
        color: $foreground;
        height: 1;
    }
    Header.-tall {
        height: 3;
    }
    `

func init() {
	css := HeaderDefaultCSS
	RegisterWidgetClass(&Header{}, WidgetClassConfig{DefaultCSS: &css})
}

// headerConfig holds the keyword arguments of Header.__init__.
type headerConfig struct {
	showClock  bool
	icon       *string
	timeFormat *string
}

// HeaderOption configures a Header created with NewHeader.
type HeaderOption func(*headerConfig)

// WithHeaderShowClock sets whether the clock is shown on the right of the
// header.
func WithHeaderShowClock(show bool) HeaderOption {
	return func(config *headerConfig) { config.showClock = show }
}

// WithHeaderIcon sets the icon character shown at the top left.
func WithHeaderIcon(icon string) HeaderOption {
	return func(config *headerConfig) {
		value := icon
		config.icon = &value
	}
}

// WithHeaderTimeFormat sets the strftime format used by the clock.
func WithHeaderTimeFormat(format string) HeaderOption {
	return func(config *headerConfig) {
		value := format
		config.timeFormat = &value
	}
}

// Header is a header widget with icon and clock (Python's Header).
type Header struct {
	Widget

	tallReactive       *txreactive.Reactive[bool]
	iconReactive       *txreactive.Reactive[string]
	timeFormatReactive *txreactive.Reactive[string]

	showClock   bool
	iconWidget  *HeaderIcon
	titleWidget *HeaderTitle
	clockWidget *HeaderClock
	clockSpace  *HeaderClockSpace

	lastTitleKey string
	pollTimer    *Timer
}

// Init initializes the embedded Header for a type that embeds it (Python's
// Header.__init__ hook for subclasses).
func (h *Header) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	h.initHeader(owner, widgetOptionsAny(options)...)
}

// NewHeader creates a Header widget.
//
// Options may be HeaderOption values, WidgetOption values, or a positional
// bool for show_clock.
func NewHeader(options ...any) *Header {
	header := &Header{}
	header.initHeader(header, options...)
	return header
}

// initHeader initialises a Header (or a type embedding it).
func (h *Header) initHeader(owner any, options ...any) {
	config := headerConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case HeaderOption:
			if value != nil {
				value(&config)
			}
		case bool:
			config.showClock = value
		}
	}
	h.Widget.Init(owner, widgetOptions...)
	h.showClock = config.showClock

	h.tallReactive = txreactive.NewReactive(false, txreactive.WithReactiveInit(true))
	h.tallReactive.PrivateWatch(func(tall bool) { h.dispatchWatchTall(tall) })
	h.iconReactive = txreactive.NewReactive("⭘", txreactive.WithReactiveInit(true))
	h.iconReactive.PrivateWatch(func(icon string) { h.dispatchIconChanged(icon) })
	h.timeFormatReactive = txreactive.NewReactive("%X", txreactive.WithReactiveInit(true))
	h.timeFormatReactive.PrivateWatch(func(format string) { h.dispatchTimeFormatChanged(format) })
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = h.tallReactive.Bind(host, "tall")
		_ = h.iconReactive.Bind(host, "icon")
		_ = h.timeFormatReactive.Bind(host, "time_format")
	}
	if config.icon != nil {
		_ = h.SetIcon(*config.icon)
	}
	if config.timeFormat != nil {
		_ = h.SetTimeFormat(*config.timeFormat)
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (h *Header) DOMCSSTypeName() string { return "Header" }

// PostRegister defers the Header pump until the screen pump has processed its
// startup messages.
func (h *Header) PostRegister(app any) {
	h.Widget.PostRegister(app)
	_, _ = listViewPostRegisterMount(h, app)
}

// OnCompose composes and mounts the Header's children.
func (h *Header) OnCompose(event *Compose) {
	widgetComposeDirect(h, event)
}

// DOMDefaultCSS returns the DEFAULT_CSS of Header.
func (h *Header) DOMDefaultCSS() string { return HeaderDefaultCSS }

// Tall reports whether the taller header is displayed (Python's tall
// reactive).
func (h *Header) Tall() bool {
	if h == nil || h.tallReactive == nil {
		return false
	}
	return h.tallReactive.Get()
}

// SetTall sets the taller header state.
func (h *Header) SetTall(tall bool) error {
	if h == nil || h.tallReactive == nil {
		return nil
	}
	return h.tallReactive.Set(tall)
}

// TallReactive returns the bound tall reactive descriptor.
func (h *Header) TallReactive() *txreactive.Reactive[bool] { return h.tallReactive }

// Icon returns the icon character (Python's icon reactive).
func (h *Header) Icon() string {
	if h == nil || h.iconReactive == nil {
		return ""
	}
	return h.iconReactive.Get()
}

// SetIcon sets the icon character.
func (h *Header) SetIcon(icon string) error {
	if h == nil || h.iconReactive == nil {
		return nil
	}
	return h.iconReactive.Set(icon)
}

// IconReactive returns the bound icon reactive descriptor.
func (h *Header) IconReactive() *txreactive.Reactive[string] { return h.iconReactive }

// TimeFormat returns the clock strftime format (Python's time_format
// reactive).
func (h *Header) TimeFormat() string {
	if h == nil || h.timeFormatReactive == nil {
		return ""
	}
	return h.timeFormatReactive.Get()
}

// SetTimeFormat sets the clock strftime format.
func (h *Header) SetTimeFormat(format string) error {
	if h == nil || h.timeFormatReactive == nil {
		return nil
	}
	return h.timeFormatReactive.Set(format)
}

// TimeFormatReactive returns the bound time_format reactive descriptor.
func (h *Header) TimeFormatReactive() *txreactive.Reactive[string] { return h.timeFormatReactive }

// ShowClock reports whether the clock is shown.
func (h *Header) ShowClock() bool { return h.showClock }

// dispatchWatchTall calls a subclass WatchTall override when present,
// otherwise the base WatchTall.
func (h *Header) dispatchWatchTall(tall bool) {
	if override, ok := domOverride[interface{ WatchTall(bool) }](h.outerSelf()); ok {
		override.WatchTall(tall)
		return
	}
	h.WatchTall(tall)
}

// WatchTall toggles the -tall class (Python's Header.watch_tall).
func (h *Header) WatchTall(tall bool) {
	_ = h.SetClass(tall, "-tall")
}

// dispatchIconChanged syncs the child icon and calls a subclass WatchIcon
// override when present.
func (h *Header) dispatchIconChanged(icon string) {
	h.syncIconChild()
	if override, ok := domOverride[interface{ WatchIcon(string) }](h.outerSelf()); ok {
		override.WatchIcon(icon)
	}
}

// dispatchTimeFormatChanged syncs the child clock and calls a subclass
// WatchTimeFormat override when present.
func (h *Header) dispatchTimeFormatChanged(format string) {
	h.syncClockChild()
	if override, ok := domOverride[interface{ WatchTimeFormat(string) }](h.outerSelf()); ok {
		override.WatchTimeFormat(format)
	}
}

// syncIconChild pushes the header icon to the HeaderIcon child.
func (h *Header) syncIconChild() {
	if h.iconWidget != nil {
		_ = h.iconWidget.SetIcon(h.Icon())
	}
}

// syncClockChild pushes the time format to the HeaderClock child.
func (h *Header) syncClockChild() {
	if h.clockWidget != nil {
		_ = h.clockWidget.SetTimeFormat(h.TimeFormat())
	}
}

// Compose yields the icon, title and clock (or clock space) widgets (Python's
// Header.compose).
func (h *Header) Compose() []any {
	icon := NewHeaderIcon()
	_ = icon.SetIcon(h.Icon())
	h.iconWidget = icon

	title := NewHeaderTitle()
	h.titleWidget = title

	children := []any{icon, title}
	if h.showClock {
		clock := NewHeaderClock()
		_ = clock.SetTimeFormat(h.TimeFormat())
		h.clockWidget = clock
		h.clockSpace = nil
		children = append(children, clock)
	} else {
		h.clockWidget = nil
		h.clockSpace = NewHeaderClockSpace()
		children = append(children, h.clockSpace)
	}
	return children
}

// OnClick toggles the taller header (Python's Header._on_click).
func (h *Header) OnClick() {
	_ = h.ToggleClass("-tall")
}

// screenTitleValue extracts an optional title string from a Screen.Title /
// Screen.SubTitle field value. The second result reports whether the value is
// set (not None).
func headerOptionalTitle(value any) (string, bool) {
	switch typed := value.(type) {
	case nil:
		return "", false
	case string:
		return typed, true
	case *string:
		if typed == nil {
			return "", false
		}
		return *typed, true
	default:
		return fmt.Sprint(typed), true
	}
}

// ScreenTitle returns the title that this header will display (Python's
// Header.screen_title).
func (h *Header) ScreenTitle() string {
	if screen := widgetUnderlyingScreen(h.Screen()); screen != nil {
		if title, ok := headerOptionalTitle(screen.Title); ok {
			return title
		}
	}
	if app := widgetUnderlyingApp(h.App()); app != nil {
		return app.Title()
	}
	if app := h.App(); app != nil {
		if provider, ok := app.(interface{ Title() string }); ok {
			return provider.Title()
		}
	}
	return ""
}

// ScreenSubTitle returns the sub-title that this header will display (Python's
// Header.screen_sub_title).
func (h *Header) ScreenSubTitle() string {
	if screen := widgetUnderlyingScreen(h.Screen()); screen != nil {
		if subTitle, ok := headerOptionalTitle(screen.SubTitle); ok {
			return subTitle
		}
	}
	if app := widgetUnderlyingApp(h.App()); app != nil {
		return app.SubTitle()
	}
	if app := h.App(); app != nil {
		if provider, ok := app.(interface{ SubTitle() string }); ok {
			return provider.SubTitle()
		}
	}
	return ""
}

// FormatTitle formats the title and subtitle (Python's Header.format_title).
// It defers to the app's FormatTitle method.
func (h *Header) FormatTitle() *Content {
	title := h.ScreenTitle()
	subTitle := h.ScreenSubTitle()
	if app := widgetUnderlyingApp(h.App()); app != nil {
		return app.FormatTitle(title, subTitle)
	}
	titleContent := NewContent(title)
	subTitleContent := NewContent(subTitle)
	if subTitleContent.Len() > 0 {
		return ContentAssemble([]any{
			titleContent,
			ContentTuple{Text: " — ", Style: "dim"},
			subTitleContent.Stylize("dim"),
		})
	}
	return titleContent
}

// titleKey returns a snapshot of the current title values, used to detect
// changes to the non-reactive Go Screen.Title fields.
func (h *Header) titleKey() string {
	return h.ScreenTitle() + "\x00" + h.ScreenSubTitle()
}

// updateTitle updates the HeaderTitle child with the formatted title.
func (h *Header) updateTitle() {
	title := h.titleWidget
	if title == nil {
		if node, err := h.QueryOne("HeaderTitle", reflect.TypeOf(HeaderTitle{})); err == nil && node != nil {
			if typed, ok := node.(*HeaderTitle); ok {
				title = typed
				h.titleWidget = typed
			}
		}
	}
	if title == nil {
		return
	}
	h.lastTitleKey = h.titleKey()
	_ = title.Update(h.FormatTitle())
}

// pollScreenTitle detects changes to the screen title fields (which are not
// reactive in the Go port) and updates the header title.
func (h *Header) pollScreenTitle() {
	if h.IsAttached() && h.titleKey() != h.lastTitleKey {
		h.updateTitle()
	}
}

// OnMount watches the app title reactives and sets the initial title (Python's
// Header._on_mount).
func (h *Header) OnMount(event *Mount) {
	if h.titleWidget == nil {
		if node, err := h.QueryOne("HeaderTitle", reflect.TypeOf(HeaderTitle{})); err == nil && node != nil {
			if typed, ok := node.(*HeaderTitle); ok {
				h.titleWidget = typed
			}
		}
	}
	if app := h.App(); app != nil {
		if host, ok := app.(txreactive.ReactiveHost); ok {
			callback := func() { h.updateTitle() }
			_ = txreactive.WatchReactive(h, host, "title", callback)
			_ = txreactive.WatchReactive(h, host, "sub_title", callback)
		}
	}
	h.updateTitle()
	// Python also watches the screen's reactive title and sub_title. In Go
	// these are plain fields, so poll for changes instead.
	h.pollTimer = h.SetInterval(0.01, func() { h.pollScreenTitle() }, WithTimerName("update header title"))
}

// OnUnmount stops the title polling timer.
func (h *Header) OnUnmount(event *Unmount) {
	if h.pollTimer != nil {
		h.pollTimer.Stop()
		h.pollTimer = nil
	}
}

// OnCompose composes and mounts any children of the HeaderIcon.
func (h *HeaderIcon) OnCompose(event *Compose) { widgetComposeDirect(h, event) }

// OnCompose composes and mounts any children of the HeaderClockSpace.
func (s *HeaderClockSpace) OnCompose(event *Compose) { widgetComposeDirect(s, event) }

// OnCompose composes and mounts any children of the HeaderClock.
func (c *HeaderClock) OnCompose(event *Compose) { widgetComposeDirect(c, event) }

// OnCompose composes and mounts any children of the HeaderTitle.
func (t *HeaderTitle) OnCompose(event *Compose) { widgetComposeDirect(t, event) }

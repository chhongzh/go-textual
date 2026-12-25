package textual

import (
	txbinding "github.com/chhongzh/go-textual/binding"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// widgets_link.go is a faithful Go port of textual/widgets/_link.py (and the
// re-export shim textual/widgets/link.py).
//
// Link is a focusable Static that opens a URL when clicked or when enter is
// pressed.

// linkDefaultCSS is Link's DEFAULT_CSS (Python: Link.DEFAULT_CSS).
const linkDefaultCSS = `
    Link {
        width: auto;
        height: auto;
        min-height: 1;
        color: $text-accent;
        text-style: underline;
        &:hover { color: $accent; }
        &:focus { text-style: bold reverse; }
        pointer: pointer;
    }
    `

// linkBindings returns the BINDINGS of Link (Python:
// BINDINGS = [Binding("enter", "open_link", "Open link")]).
func linkBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("enter", "open_link", txbinding.WithBindingDescription("Open link")),
	}
}

// linkConfig holds the Link-specific keyword arguments of Link.__init__.
type linkConfig struct {
	url        *string
	tooltip    any
	hasTooltip bool
}

// LinkOption configures a Link created with NewLink.
type LinkOption func(*linkConfig)

// WithLinkURL sets the URL opened when the link is clicked or activated. When
// not supplied the link text is used as the URL (Python's url= keyword
// argument, default None).
func WithLinkURL(url string) LinkOption {
	return func(config *linkConfig) {
		value := url
		config.url = &value
	}
}

// WithLinkTooltip sets the optional tooltip for the link (Python's tooltip=
// keyword argument).
func WithLinkTooltip(tooltip any) LinkOption {
	return func(config *linkConfig) {
		config.tooltip = tooltip
		config.hasTooltip = true
	}
}

// applyLinkOptions splits options into LinkOption and WidgetOption values.
func applyLinkOptions(options []any) (linkConfig, []WidgetOption) {
	config := linkConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options)+1)
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case LinkOption:
			if value != nil {
				value(&config)
			}
		}
	}
	// Python: super().__init__(text, ..., markup=False)
	widgetOptions = append(widgetOptions, WithMarkup(false))
	return config, widgetOptions
}

// Link is a simple, clickable link that opens a URL (Python's Link).
type Link struct {
	Static

	textReactive *txreactive.Reactive[string]
	urlReactive  *txreactive.Reactive[string]
}

// NewLink creates a Link.
//
// text is the text of the link. Options may be WidgetOption values (name, id,
// classes, disabled) or LinkOption values (url, tooltip).
func NewLink(text string, options ...any) *Link {
	config, widgetOptions := applyLinkOptions(options)
	link := &Link{}
	link.initLink(link, text, config, widgetOptions)
	return link
}

// Init initializes the embedded Link for a type that embeds it (Python's
// Link.__init__ hook for subclasses). The text defaults to "".
func (l *Link) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	widgetOptions := make([]WidgetOption, 0, len(options)+1)
	widgetOptions = append(widgetOptions, options...)
	widgetOptions = append(widgetOptions, WithMarkup(false))
	l.initLink(owner, "", linkConfig{}, widgetOptions)
}

func (l *Link) initLink(owner any, text string, config linkConfig, widgetOptions []WidgetOption) {
	if owner == nil {
		owner = l
	}
	initStaticWidget(owner, &l.Static, text, staticConfig{}, widgetOptions)

	host := widgetReactiveHost(owner, &l.Widget)
	l.textReactive = txreactive.NewReactive("", txreactive.WithReactiveLayout(true))
	_ = l.textReactive.Watch(func(_ string, newText string) {
		l.dispatchWatchText(newText)
	})
	l.urlReactive = txreactive.NewReactive("")
	if err := l.textReactive.Bind(host, "text"); err != nil {
		panic(err)
	}
	if err := l.urlReactive.Bind(host, "url"); err != nil {
		panic(err)
	}
	// Python: self.set_reactive(Link.text, text)
	//         self.set_reactive(Link.url, text if url is None else url)
	_ = l.SetReactive(l.textReactive, text)
	url := text
	if config.url != nil {
		url = *config.url
	}
	_ = l.SetReactive(l.urlReactive, url)
	if config.hasTooltip {
		l.SetTooltip(config.tooltip)
	}
}

// Text returns the link text reactive (Python's Link.text).
func (l *Link) Text() string { return l.textReactive.Get() }

// SetText sets the link text (Python's Link.text assignment). Changing the
// text updates the widget's content.
func (l *Link) SetText(text string) error { return l.textReactive.Set(text) }

// TextReactive returns the bound text reactive.
func (l *Link) TextReactive() *txreactive.Reactive[string] { return l.textReactive }

// URL returns the URL opened when the link is activated (Python's Link.url).
func (l *Link) URL() string { return l.urlReactive.Get() }

// SetURL sets the URL opened when the link is activated (Python's Link.url
// assignment).
func (l *Link) SetURL(url string) error { return l.urlReactive.Set(url) }

// URLReactive returns the bound url reactive.
func (l *Link) URLReactive() *txreactive.Reactive[string] { return l.urlReactive }

// dispatchWatchText dispatches a change of text to WatchText (allowing
// subclasses to override it).
func (l *Link) dispatchWatchText(text string) {
	if override, ok := domOverride[interface{ WatchText(string) }](l.outerSelf()); ok {
		override.WatchText(text)
		return
	}
	l.WatchText(text)
}

// WatchText updates the Static content when the link text changes (Python's
// watch_text).
func (l *Link) WatchText(text string) {
	_ = l.Update(text)
}

// OnClick opens the link when clicked (Python's on_click).
func (l *Link) OnClick(_ *Click) {
	l.ActionOpenLink()
}

// ActionOpenLink opens the link's URL in the app's driver (Python's
// action_open_link).
func (l *Link) ActionOpenLink() {
	url := l.URL()
	if url == "" {
		return
	}
	app := l.App()
	if app == nil {
		return
	}
	// Python: self.app.open_url(self.url) -- new_tab defaults to True.
	if opener, ok := app.(interface{ OpenURL(string, bool) }); ok {
		opener.OpenURL(url, true)
	}
}

func builtinWidgetConfigLink() *WidgetClassConfig {
	css := linkDefaultCSS
	canFocus := true
	bindings := linkBindings()
	return &WidgetClassConfig{
		DefaultCSS: &css,
		Bindings:   bindings,
		CanFocus:   &canFocus,
	}
}

func builtinDOMConfigLink() *DOMNodeClassConfig {
	css := linkDefaultCSS
	bindings := linkBindings()
	return &DOMNodeClassConfig{
		DefaultCSS: &css,
		Bindings:   bindings,
	}
}

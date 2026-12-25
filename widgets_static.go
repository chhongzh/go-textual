package textual

// widgets_static.go is a faithful Go port of textual/widgets/_static.py (and
// the re-export shim textual/widgets/static.py).
//
// Static is a widget that displays simple static content: a string (parsed as
// console markup when markup is enabled), a Content, or a Rich renderable. It
// is also the base class for a number of other widgets (Label, Link, Toast,
// Tooltip, BindingsTable and Welcome).
//
// Go conventions used by this port:
//
//   - Static embeds Widget. The class-level configuration (DEFAULT_CSS and
//     inherit_bindings=False) is registered with RegisterWidgetClass and
//     RegisterDOMNodeClass (the DOM class-variable lookups read the latter).
//   - Python's `content` property is exposed as Content()/SetContent(); the
//     read-only `visual` property is Visual(). Update() mirrors Python's
//     update(content, layout=True).
//   - Python exceptions raised by visualize() (VisualError) are returned as
//     errors from SetContent/Update, and panic from Visual() (a property getter
//     in Python).

// staticDefaultCSS is Static's DEFAULT_CSS (Python: Static.DEFAULT_CSS).
const staticDefaultCSS = `
    Static {
        height: auto;
    }
    `

// staticConfig holds the keyword arguments of Static.__init__ that are not
// Widget options.
type staticConfig struct {
	expand bool
	shrink bool
}

// StaticOption configures a Static created with NewStatic (Python's
// expand= and shrink= keyword arguments).
type StaticOption func(*staticConfig)

// WithStaticExpand sets whether the content expands to fill the container
// (Python's expand= argument, default false).
func WithStaticExpand(expand bool) StaticOption {
	return func(config *staticConfig) { config.expand = expand }
}

// WithStaticShrink sets whether the content shrinks to fit the container
// (Python's shrink= argument, default false).
func WithStaticShrink(shrink bool) StaticOption {
	return func(config *staticConfig) { config.shrink = shrink }
}

// applyStaticOptions splits options into StaticOption values and WidgetOption
// values.
func applyStaticOptions(options []any) (staticConfig, []WidgetOption) {
	config := staticConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case StaticOption:
			if value != nil {
				value(&config)
			}
		}
	}
	return config, widgetOptions
}

// initStaticWidget initialises the embedded Widget and Static state for owner.
// owner is the outer widget type (for example *Label).
func initStaticWidget(owner any, static *Static, content any, config staticConfig, widgetOptions []WidgetOption) {
	if owner == nil {
		owner = static
	}
	static.Widget.Init(owner, widgetOptions...)
	// Python: self.set_reactive(Widget.expand, expand)
	//         self.set_reactive(Widget.shrink, shrink)
	_ = static.SetReactive(static.ExpandReactive(), config.expand)
	_ = static.SetReactive(static.ShrinkReactive(), config.shrink)
	static.content = content
	static.visual = nil
	static.visualSet = false
}

// Static is a widget to display simple static content, or to use as a base
// class for more complex widgets (Python's Static).
type Static struct {
	Widget

	content   any
	visual    Visual
	visualSet bool
}

// Init initializes the embedded Static for a type that embeds Static
// (Python's Static.__init__ hook for subclasses). It uses the default
// configuration (empty content, expand and shrink false).
func (s *Static) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	initStaticWidget(owner, s, nil, staticConfig{}, options)
}

// NewStatic creates a Static widget.
//
// content may be a string (parsed as markup when markup is enabled), a
// *Content, or any Rich renderable. Options may be WidgetOption values (name,
// id, classes, disabled, markup, children, ...) or StaticOption values
// (expand, shrink).
func NewStatic(content any, options ...any) *Static {
	config, widgetOptions := applyStaticOptions(options)
	static := &Static{}
	initStaticWidget(static, static, content, config, widgetOptions)
	return static
}

// Visual returns the Visual to be displayed (Python's Static.visual property).
//
// The visual is what is ultimately rendered in the widget, but may not be the
// same object set with Update or SetContent: updating with a string produces a
// *Content visual.
func (s *Static) Visual() Visual {
	if !s.visualSet {
		visual, err := Visualize(s.outerSelf(), s.content, s.renderMarkup)
		if err != nil {
			panic(err)
		}
		s.visual = visual
		s.visualSet = true
	}
	return s.visual
}

// Content returns the original content set in the constructor or via
// SetContent/Update (Python's Static.content property).
func (s *Static) Content() any { return s.content }

// SetContent sets the original content (Python's Static.content setter).
//
// The visual is updated immediately, cached dimensions are cleared and a
// layout refresh is requested. A *VisualError is returned when content cannot
// be visualized.
func (s *Static) SetContent(content any) error {
	visual, err := Visualize(s.outerSelf(), content, s.renderMarkup)
	if err != nil {
		return err
	}
	s.content = content
	s.visual = visual
	s.visualSet = true
	s.ClearCachedDimensions()
	s.Refresh(WithDOMRefreshLayout(true))
	return nil
}

// Render returns the widget's visual (Python's Static.render).
func (s *Static) Render() any { return s.Visual() }

// Update updates the widget's content area and returns an error when content
// cannot be visualized (Python's Static.update).
//
// layout requests a layout operation and defaults to true; pass false when
// certain the size won't change.
func (s *Static) Update(content any, layout ...bool) error {
	visual, err := Visualize(s.outerSelf(), content, s.renderMarkup)
	if err != nil {
		return err
	}
	s.content = content
	s.visual = visual
	s.visualSet = true
	useLayout := true
	if len(layout) > 0 {
		useLayout = layout[0]
	}
	s.Refresh(WithDOMRefreshLayout(useLayout))
	return nil
}

func builtinWidgetConfigStatic() *WidgetClassConfig {
	css := staticDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigStatic() *DOMNodeClassConfig {
	css := staticDefaultCSS
	inheritBindings := false
	return &DOMNodeClassConfig{
		DefaultCSS:      &css,
		InheritBindings: &inheritBindings,
	}
}

package textual

// widgets_pretty.go is a faithful Go port of textual/widgets/_pretty.py (and
// the re-export shim textual/widgets/pretty.py).
//
// Pretty is a widget that pretty-prints any Go value using rich's Pretty
// renderable.

import (
	richpretty "github.com/chhongzh/go-rich/pretty"
)

// prettyDefaultCSS is Pretty's DEFAULT_CSS (Python: Pretty.DEFAULT_CSS).
const prettyDefaultCSS = `
    Pretty {
        height: auto;
    }
    `

// Pretty is a pretty-printing widget. It pretty-prints any object using Rich's
// Pretty renderable (Python's Pretty).
type Pretty struct {
	Widget

	prettyRenderable any
}

// Init initializes the embedded Pretty for a type that embeds it (Python's
// Pretty.__init__ hook for subclasses). The initial object is nil.
func (p *Pretty) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = p
	}
	p.initPretty(owner, nil, options)
}

func (p *Pretty) initPretty(owner any, object any, widgetOptions []WidgetOption) {
	p.Widget.Init(owner, widgetOptions...)
	// Python: self.shrink = False
	_ = p.SetShrink(false)
	p.prettyRenderable = richpretty.NewPretty(object)
}

// NewPretty creates a Pretty widget for object.
//
// Options may be WidgetOption values (name, id, classes, ...).
func NewPretty(object any, options ...any) *Pretty {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	pretty := &Pretty{}
	pretty.initPretty(pretty, object, widgetOptions)
	return pretty
}

// Render returns the pretty renderable (Python's Pretty.render).
func (p *Pretty) Render() any { return p.prettyRenderable }

// PrettyRenderable returns the current Rich Pretty renderable.
func (p *Pretty) PrettyRenderable() any { return p.prettyRenderable }

// Update updates the content of the pretty widget (Python's Pretty.update).
func (p *Pretty) Update(object any) {
	p.prettyRenderable = richpretty.NewPretty(object)
	p.ClearCachedDimensions()
	p.Refresh(WithDOMRefreshLayout(true))
}

func builtinWidgetConfigPretty() *WidgetClassConfig {
	css := prettyDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigPretty() *DOMNodeClassConfig {
	css := prettyDefaultCSS
	return &DOMNodeClassConfig{DefaultCSS: &css}
}

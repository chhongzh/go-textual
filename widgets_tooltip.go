package textual

// widgets_tooltip.go is a faithful Go port of textual/widgets/_tooltip.py (and
// the re-export shim textual/widgets/tooltip.py).
//
// Tooltip is the internal Static subclass used by Screen to display tooltips.
// It is created by the screen factory registered below and given the ID
// "textual-tooltip". Screen.handleTooltipTimer updates its content with the
// hovered widget's tooltip text.

// tooltipDefaultCSS is Tooltip's DEFAULT_CSS (Python: Tooltip.DEFAULT_CSS).
const tooltipDefaultCSS = `
    Tooltip {
        layer: _tooltips;
        margin: 1 0;
        padding: 1 2;
        background: $panel;
        width: auto;
        height: auto;
        constrain: inside inflect;
        max-width: 40;
        display: none;
        offset-x: -50%;
        &:ansi {
            background: $ansi-background;
        }
    }
    `

func init() {
	// Screen._extend_compose creates Tooltip(id="textual-tooltip").
	screenTooltipFactory = func() any {
		return NewTooltip(WithID("textual-tooltip"))
	}
}

// Tooltip is a widget to display a tooltip (Python's Tooltip).
type Tooltip struct {
	Static
}

// DOMCSSTypeName returns the CSS type name of the widget ("Tooltip").
func (t *Tooltip) DOMCSSTypeName() string { return "Tooltip" }

// Init initializes the embedded Tooltip for a type that embeds it (Python's
// Tooltip.__init__ hook for subclasses).
func (t *Tooltip) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	initStaticWidget(owner, &t.Static, "", staticConfig{}, options)
}

// NewTooltip creates a Tooltip.
//
// Options may be WidgetOption values (name, id, classes, disabled, ...),
// StaticOption values (expand, shrink) or a content value (any other non-nil
// argument, last one wins) to display initially, as accepted by Static.
func NewTooltip(options ...any) *Tooltip {
	config := staticConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	var content any = ""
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
		default:
			if option != nil {
				content = option
			}
		}
	}
	tooltip := &Tooltip{}
	initStaticWidget(tooltip, &tooltip.Static, content, config, widgetOptions)
	return tooltip
}

func builtinWidgetConfigTooltip() *WidgetClassConfig {
	css := tooltipDefaultCSS
	defaultClasses := ScrollBarDefaultClasses
	return &WidgetClassConfig{
		DefaultCSS:     &css,
		DefaultClasses: &defaultClasses,
	}
}

func builtinDOMConfigTooltip() *DOMNodeClassConfig {
	css := tooltipDefaultCSS
	inheritCSS := false
	return &DOMNodeClassConfig{
		DefaultCSS: &css,
		InheritCSS: &inheritCSS,
	}
}

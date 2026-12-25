package textual

// widgets_label.go is a faithful Go port of textual/widgets/_label.py (and the
// re-export shim textual/widgets/label.py).
//
// Label is a Static subclass for displaying text-oriented renderables, with
// optional colour variants selected via a CSS class (success, error, warning,
// primary, secondary or accent).

// labelDefaultCSS is Label's DEFAULT_CSS (Python: Label.DEFAULT_CSS).
const labelDefaultCSS = `
    Label {
        width: auto;
        height: auto;
        min-height: 1;

        &.success {
            color: $text-success;
            background: $success-muted;
        }
        &.error {
            color: $text-error;
            background: $error-muted;
        }
        &.warning {
            color: $text-warning;
            background: $warning-muted;
        }
        &.primary {
            color: $text-primary;
            background: $primary-muted;
        }
        &.secondary {
            color: $text-secondary;
            background: $secondary-muted;
        }
        &.accent {
            color: $text-accent;
            background: $accent-muted;
        }
    }
    `

// LabelVariant is the valid variant of a Label (Python's LabelVariant
// Literal). Variants are added to the widget as CSS classes.
type LabelVariant string

// Label variants.
const (
	LabelVariantSuccess   LabelVariant = "success"
	LabelVariantError     LabelVariant = "error"
	LabelVariantWarning   LabelVariant = "warning"
	LabelVariantPrimary   LabelVariant = "primary"
	LabelVariantSecondary LabelVariant = "secondary"
	LabelVariantAccent    LabelVariant = "accent"
)

// labelConfig holds the keyword arguments of Label.__init__ that are not
// Static/Widget options.
type labelConfig struct {
	variant string
}

// LabelOption configures a Label created with NewLabel.
type LabelOption func(*labelConfig)

// WithLabelVariant sets the variant (a CSS class added to the label), for
// example "success" (Python's variant= keyword argument).
//
// variant may be a string, a LabelVariant, or nil for no variant.
func WithLabelVariant(variant any) LabelOption {
	return func(config *labelConfig) {
		switch value := variant.(type) {
		case string:
			config.variant = value
		case LabelVariant:
			config.variant = string(value)
		}
	}
}

// applyLabelOptions splits options into LabelOption, StaticOption and
// WidgetOption values.
func applyLabelOptions(options []any) (labelConfig, staticConfig, []WidgetOption) {
	config := labelConfig{}
	static := staticConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case StaticOption:
			if value != nil {
				value(&static)
			}
		case LabelOption:
			if value != nil {
				value(&config)
			}
		case LabelVariant:
			config.variant = string(value)
		case string:
			config.variant = value
		}
	}
	return config, static, widgetOptions
}

// Label is a simple label widget for displaying text-oriented renderables
// (Python's Label).
type Label struct {
	Static
}

// Init initializes the embedded Label for a type that embeds it (Python's
// Label.__init__ hook for subclasses). The content defaults to empty.
func (l *Label) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	initStaticWidget(owner, &l.Static, "", staticConfig{}, options)
}

// NewLabel creates a Label.
//
// content may be a string (parsed as markup when markup is enabled), a
// *Content, or any Rich renderable. Options may be WidgetOption values,
// StaticOption values (expand, shrink) or LabelOption values (variant).
func NewLabel(content any, options ...any) *Label {
	config, static, widgetOptions := applyLabelOptions(options)
	label := &Label{}
	initStaticWidget(label, &label.Static, content, static, widgetOptions)
	if config.variant != "" {
		_ = label.AddClass(config.variant)
	}
	return label
}

func builtinWidgetConfigLabel() *WidgetClassConfig {
	css := labelDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigLabel() *DOMNodeClassConfig {
	css := labelDefaultCSS
	return &DOMNodeClassConfig{DefaultCSS: &css}
}

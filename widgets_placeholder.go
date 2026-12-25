package textual

import (
	"fmt"
	"reflect"
	"strings"
	"sync"

	txcsstokenizer "github.com/chhongzh/go-textual/css/tokenizer"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// widgets_placeholder.go is a faithful Go port of
// textual/widgets/_placeholder.py (and the re-export shim
// textual/widgets/placeholder.py).
//
// Placeholder is a simple widget to use before building custom widgets. It
// has three variants ("default", "size" and "text"); clicking the placeholder
// cycles through them. Consecutive placeholders in the same app are assigned
// consecutive background colours.

// PlaceholderVariant is the variant of a Placeholder (Python's
// PlaceholderVariant Literal).
type PlaceholderVariant string

// Placeholder variants.
const (
	PlaceholderVariantDefault PlaceholderVariant = "default"
	PlaceholderVariantSize    PlaceholderVariant = "size"
	PlaceholderVariantText    PlaceholderVariant = "text"
)

// placeholderValidVariantsOrdered is
// _VALID_PLACEHOLDER_VARIANTS_ORDERED: the order the variants cycle through.
var placeholderValidVariantsOrdered = []PlaceholderVariant{
	PlaceholderVariantDefault,
	PlaceholderVariantSize,
	PlaceholderVariantText,
}

// placeholderValidVariants is Python's _VALID_PLACEHOLDER_VARIANTS set.
var placeholderValidVariants = map[PlaceholderVariant]struct{}{
	PlaceholderVariantDefault: {},
	PlaceholderVariantSize:    {},
	PlaceholderVariantText:    {},
}

// PlaceholderBackgroundColors are the background colours assigned to
// consecutive placeholders (Python: _PLACEHOLDER_BACKGROUND_COLORS).
var PlaceholderBackgroundColors = []string{
	"#881177",
	"#aa3355",
	"#cc6666",
	"#ee9944",
	"#eedd00",
	"#99dd55",
	"#44dd88",
	"#22ccbb",
	"#00bbcc",
	"#0099cc",
	"#3366bb",
	"#663399",
}

// PlaceholderLoremIpsum is the lorem ipsum text used by the "text" variant
// (Python: _LOREM_IPSUM_PLACEHOLDER_TEXT).
const PlaceholderLoremIpsum = "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Etiam feugiat ac elit sit amet accumsan. Suspendisse bibendum nec libero quis gravida. Phasellus id eleifend ligula. Nullam imperdiet sem tellus, sed vehicula nisl faucibus sit amet. Praesent iaculis tempor ultricies. Sed lacinia, tellus id rutrum lacinia, sapien sapien congue mauris, sit amet pellentesque quam quam vel nisl. Curabitur vulputate erat pellentesque mauris posuere, non dictum risus mattis."

// placeholderSizeRenderTemplate is _SIZE_RENDER_TEMPLATE.
const placeholderSizeRenderTemplate = "[b]%d x %d[/b]"

// placeholderDefaultCSS is Placeholder's DEFAULT_CSS (Python:
// Placeholder.DEFAULT_CSS).
const placeholderDefaultCSS = `
    Placeholder {
        content-align: center middle;
        overflow: hidden;
        color: $text;

        &:disabled {
            opacity: 0.7;
        }
    }
    Placeholder.-text {
        padding: 1;
    }
    `

// InvalidPlaceholderVariant is the error raised when an invalid Placeholder
// variant is set (Python: InvalidPlaceholderVariant).
type InvalidPlaceholderVariant struct {
	Message string
}

// NewInvalidPlaceholderVariant creates an InvalidPlaceholderVariant error.
func NewInvalidPlaceholderVariant(message string) *InvalidPlaceholderVariant {
	return &InvalidPlaceholderVariant{Message: message}
}

// Error implements the error interface.
func (e *InvalidPlaceholderVariant) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// placeholderInvalidVariantMessage is the message Python builds with
// friendly_list(_VALID_PLACEHOLDER_VARIANTS).
func placeholderInvalidVariantMessage() string {
	return "Valid placeholder variants are " + txcsstokenizer.FriendlyList([]string{
		string(PlaceholderVariantDefault),
		string(PlaceholderVariantSize),
		string(PlaceholderVariantText),
	})
}

// placeholderColors maps an App to the last color offset assigned in that app
// (Python: Placeholder._COLORS, a WeakKeyDictionary[App, int]).
var (
	placeholderColorsMu sync.Mutex
	placeholderColors   = map[any]int{}
)

// placeholderNextColorOffset returns the next consecutive color offset for app
// (Python: self._COLORS[self.app] = self._COLORS.setdefault(self.app, -1) + 1).
func placeholderNextColorOffset(app any) int {
	if app == nil {
		return 0
	}
	appType := reflect.TypeOf(app)
	if appType == nil || !appType.Comparable() {
		return 0
	}
	placeholderColorsMu.Lock()
	defer placeholderColorsMu.Unlock()
	value, ok := placeholderColors[app]
	if !ok {
		value = -1
	}
	value++
	placeholderColors[app] = value
	return value
}

// placeholderActiveApp returns the app for a placeholder being constructed: the
// widget's own app when attached, otherwise the app of the currently active
// message pump (Python reads the active_app context variable).
func placeholderActiveApp(w *Widget) any {
	if app := w.App(); app != nil {
		return app
	}
	if pump := currentActiveMessagePump(); pump != nil {
		if app := pump.App(); app != nil {
			return app
		}
	}
	return nil
}

// placeholderConfig holds the keyword arguments of Placeholder.__init__ that
// are not Widget options.
type placeholderConfig struct {
	variant PlaceholderVariant
}

// PlaceholderOption configures a Placeholder created with NewPlaceholder.
type PlaceholderOption func(*placeholderConfig)

// WithPlaceholderVariant sets the initial variant: "default", "size" or
// "text" (Python's variant= keyword argument).
func WithPlaceholderVariant(variant any) PlaceholderOption {
	return func(config *placeholderConfig) {
		switch value := variant.(type) {
		case PlaceholderVariant:
			config.variant = value
		case string:
			config.variant = PlaceholderVariant(value)
		}
	}
}

// Placeholder is a simple placeholder widget to use before building custom
// widgets (Python's Placeholder).
type Placeholder struct {
	Widget

	variantReactive *txreactive.Reactive[PlaceholderVariant]

	renderables map[PlaceholderVariant]string
	colorOffset int
	cycleIndex  int
}

// Init initializes the embedded Placeholder for a type that embeds it
// (Python's Placeholder.__init__ hook for subclasses). It uses the default
// configuration: label "", variant "default".
func (p *Placeholder) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = p
	}
	p.initPlaceholder(owner, "", placeholderConfig{variant: PlaceholderVariantDefault}, options)
}

// NewPlaceholder creates a Placeholder widget.
//
// label is the label used by the "default" variant; when empty, the
// placeholder's ID is used (prefixed with "#"), and failing that
// "Placeholder". Options may be WidgetOption values (name, id, classes,
// disabled) or PlaceholderOption values (variant); a raw PlaceholderVariant
// or string is also accepted as the variant.
func NewPlaceholder(label string, options ...any) *Placeholder {
	config := placeholderConfig{variant: PlaceholderVariantDefault}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case PlaceholderOption:
			if value != nil {
				value(&config)
			}
		case PlaceholderVariant:
			config.variant = value
		case string:
			config.variant = PlaceholderVariant(value)
		}
	}

	placeholder := &Placeholder{}
	placeholder.initPlaceholder(placeholder, label, config, widgetOptions)
	return placeholder
}

func (p *Placeholder) initPlaceholder(owner any, label string, config placeholderConfig, widgetOptions []WidgetOption) {
	if owner == nil {
		owner = p
	}
	p.Widget.Init(owner, widgetOptions...)

	// Create and cache renderables for all the variants.
	defaultText := label
	if defaultText == "" {
		if id := p.ID(); id != "" {
			defaultText = "#" + id
		} else {
			defaultText = "Placeholder"
		}
	}
	textParts := make([]string, 5)
	for index := range textParts {
		textParts[index] = PlaceholderLoremIpsum
	}
	p.renderables = map[PlaceholderVariant]string{
		PlaceholderVariantDefault: defaultText,
		PlaceholderVariantSize:    "",
		PlaceholderVariantText:    strings.Join(textParts, "\n\n"),
	}

	host := widgetReactiveHost(owner, &p.Widget)
	p.variantReactive = txreactive.NewReactive(PlaceholderVariantDefault)
	p.variantReactive.Validate(func(variant PlaceholderVariant) PlaceholderVariant {
		return p.ValidateVariant(variant)
	})
	_ = p.variantReactive.Watch(func(oldVariant, variant PlaceholderVariant) {
		p.dispatchWatchVariant(oldVariant, variant)
	})
	if err := p.variantReactive.Bind(host, "variant"); err != nil {
		panic(err)
	}
	// Python: self.variant = self.validate_variant(variant)
	if !p.validVariant(config.variant) {
		panic(NewInvalidPlaceholderVariant(placeholderInvalidVariantMessage()))
	}
	_ = p.variantReactive.Set(config.variant)

	p.colorOffset = placeholderNextColorOffset(placeholderActiveApp(&p.Widget))

	// Set a cycle through the variants with the correct starting point.
	p.cycleIndex = 0
	for index, variant := range placeholderValidVariantsOrdered {
		if variant == p.Variant() {
			p.cycleIndex = (index + 1) % len(placeholderValidVariantsOrdered)
			break
		}
	}
}

// validVariant reports whether variant is one of the valid placeholder
// variants.
func (p *Placeholder) validVariant(variant PlaceholderVariant) bool {
	_, ok := placeholderValidVariants[variant]
	return ok
}

// Variant returns the current variant of the placeholder (Python's
// Placeholder.variant).
func (p *Placeholder) Variant() PlaceholderVariant { return p.variantReactive.Get() }

// SetVariant sets the variant of the placeholder (Python's variant
// assignment). It returns an *InvalidPlaceholderVariant error for an unknown
// variant.
func (p *Placeholder) SetVariant(variant PlaceholderVariant) error {
	if !p.validVariant(variant) {
		return NewInvalidPlaceholderVariant(placeholderInvalidVariantMessage())
	}
	return p.variantReactive.Set(variant)
}

// VariantReactive returns the bound variant reactive.
func (p *Placeholder) VariantReactive() *txreactive.Reactive[PlaceholderVariant] {
	return p.variantReactive
}

// ValidateVariant validates the variant to which the placeholder was set
// (Python's validate_variant). It panics with an *InvalidPlaceholderVariant
// for unknown variants.
func (p *Placeholder) ValidateVariant(variant PlaceholderVariant) PlaceholderVariant {
	if !p.validVariant(variant) {
		panic(NewInvalidPlaceholderVariant(placeholderInvalidVariantMessage()))
	}
	return variant
}

// dispatchWatchVariant dispatches a variant change to WatchVariant (allowing
// subclasses to override it).
func (p *Placeholder) dispatchWatchVariant(oldVariant, variant PlaceholderVariant) {
	if override, ok := p.outerSelf().(interface {
		WatchVariant(PlaceholderVariant, PlaceholderVariant)
	}); ok {
		override.WatchVariant(oldVariant, variant)
		return
	}
	p.WatchVariant(oldVariant, variant)
}

// WatchVariant updates the variant CSS classes (Python's watch_variant).
func (p *Placeholder) WatchVariant(oldVariant, variant PlaceholderVariant) {
	_ = p.RemoveClass("-" + string(oldVariant))
	_ = p.AddClass("-" + string(variant))
}

// Render renders the placeholder (Python's Placeholder.render).
func (p *Placeholder) Render() any {
	return p.renderables[p.Variant()]
}

// CycleVariant advances to the next variant in the cycle and returns the
// placeholder (Python's cycle_variant).
func (p *Placeholder) CycleVariant() *Placeholder {
	next := placeholderValidVariantsOrdered[p.cycleIndex]
	p.cycleIndex = (p.cycleIndex + 1) % len(placeholderValidVariantsOrdered)
	if err := p.SetVariant(next); err != nil {
		panic(err)
	}
	return p
}

// ColorOffset returns the background colour offset assigned to this
// placeholder.
func (p *Placeholder) ColorOffset() int { return p.colorOffset }

// OnCompose sets the background colour for this placeholder (Python's
// _on_compose).
func (p *Placeholder) OnCompose(_ *Compose) {
	colorCount := len(PlaceholderBackgroundColors)
	color := PlaceholderBackgroundColors[p.colorOffset%colorCount]
	if styles := p.Styles(); styles != nil {
		_ = styles.SetBackground(fmt.Sprintf("%s 50%%", color))
	}
}

// OnClick cycles through the placeholder variants (Python's _on_click).
func (p *Placeholder) OnClick(_ *Click) {
	p.CycleVariant()
}

// OnResize updates the "size" variant with the new placeholder size (Python's
// _on_resize).
func (p *Placeholder) OnResize(event *Resize) {
	if event == nil {
		return
	}
	p.renderables[PlaceholderVariantSize] = fmt.Sprintf(
		placeholderSizeRenderTemplate, event.Size.Width, event.Size.Height,
	)
	if p.Variant() == PlaceholderVariantSize {
		p.Refresh()
	}
}

func builtinWidgetConfigPlaceholder() *WidgetClassConfig {
	css := placeholderDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigPlaceholder() *DOMNodeClassConfig {
	css := placeholderDefaultCSS
	return &DOMNodeClassConfig{DefaultCSS: &css}
}

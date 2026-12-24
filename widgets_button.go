package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_button.go is a faithful Go port of textual/widgets/_button.py
// and textual/widgets/button.py.

import (
	rich "github.com/chhongzh/go-rich"
)

// ButtonVariant is the name of a valid button variant (Python's ButtonVariant
// Literal).
type ButtonVariant = string

// The valid button variants.
const (
	ButtonVariantDefault ButtonVariant = "default"
	ButtonVariantPrimary ButtonVariant = "primary"
	ButtonVariantSuccess ButtonVariant = "success"
	ButtonVariantWarning ButtonVariant = "warning"
	ButtonVariantError   ButtonVariant = "error"
)

// validButtonVariants is Python's _VALID_BUTTON_VARIANTS.
var validButtonVariants = map[string]struct{}{
	ButtonVariantDefault: {},
	ButtonVariantPrimary: {},
	ButtonVariantSuccess: {},
	ButtonVariantWarning: {},
	ButtonVariantError:   {},
}

const buttonVariantsMessage = "Valid button variants are 'default', 'error', 'primary', 'success', or 'warning'"

// InvalidButtonVariant is the error raised if an invalid button variant is
// used (Python's InvalidButtonVariant exception).
type InvalidButtonVariant struct {
	Message string
}

// NewInvalidButtonVariant creates an InvalidButtonVariant error.
func NewInvalidButtonVariant(message string) *InvalidButtonVariant {
	return &InvalidButtonVariant{Message: message}
}

// Error implements the error interface.
func (e *InvalidButtonVariant) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// controlsBoolPtr returns a pointer to a bool (used for class configuration).
func controlsBoolPtr(value bool) *bool { return &value }

var buttonDefaultCSS = `

    Button:ansi.-style-flat, Button:ansi.-style-default {                
        border: tall $border-blurred;
        background: ansi_default;
        

        &:disabled {
        
            text-opacity: 1;
            text-style: bold dim;
            border: tall $border-blurred !important;
            # color: initial;
            background: ansi_default !important;
            # text-style: dim;
            pointer: not-allowed;
            &:hover {
                background: ansi_default;
                
            }
        }

        &:hover {
            background: $ansi-background;
            border: tall $border;               
        }

        &.-active {
            background: $ansi-background !important;
            border: blank $background !important;           
            tint: transparent;
        }
                    
        &.-primary {
            color: $primary;
            border: tall $primary;
            background: ansi_default;
            &:hover {
                background: $ansi-background;
            }                     
        }
        &.-success {              
            color: $success;      
            border: tall $success;
            background: ansi_default;
            &:hover {
                background: $ansi-background;
            }        
        }
        &.-warning {       
            color: $warning;             
            border: tall $warning;
            background: ansi_default;
            &:hover {
                background: $ansi-background;
            }
        }
        &.-error {         
            color: $error;           
            border: tall $error;
            background: ansi_default;
            &:hover {
                background: $ansi-background;
            }
        }
    }
    
    Button {
        width: auto;
        min-width: 16;
        height:auto;
        line-pad: 1;
        text-align: center;
        content-align: center middle;
        pointer: pointer;

        &.-style-flat {
            text-style: bold;
            color: auto 90%;
            background: $surface;
            border: block $surface;
            &:hover {
                background: $primary;
                border: block $primary;
            }
            &:focus {
                text-style: $button-focus-text-style;
            }
            &.-active {
                background: $surface;
                border: block $surface;
                tint: $background 30%;
            }
            &:disabled {
                color: auto 50%;
                pointer: not-allowed;
            }

            &.-primary {
                background: $primary-muted;
                border: block $primary-muted;
                color: $text-primary;
                &:hover {
                    color: $text;
                    background: $primary;
                    border: block $primary;
                }
            }
            &.-success {
                background: $success-muted;
                border: block $success-muted;
                color: $text-success;
                &:hover {
                    color: $text;
                    background: $success;
                    border: block $success;
                }
            }
            &.-warning {
                background: $warning-muted;
                border: block $warning-muted;
                color: $text-warning;
                &:hover {
                    color: $text;
                    background: $warning;
                    border: block $warning;
                }
            }
            &.-error {
                background: $error-muted;
                border: block $error-muted;
                color: $text-error;
                &:hover {
                    color: $text;
                    background: $error;
                    border: block $error;
                }
            }
        }
        &.-style-default {
            text-style: bold;
            color: $button-foreground;
            background: $surface;
            border: none;
            border-top: tall $surface-lighten-1;
            border-bottom: tall $surface-darken-1;
            

            &.-textual-compact {
                border: none !important;
            }

            &:disabled {
                text-opacity: 0.6;
                pointer: not-allowed;
            }

            &:focus {
                text-style: $button-focus-text-style;
                background-tint: $foreground 5%;
            }
            &:hover {
                border-top: tall $surface;
                background: $surface-darken-1;
            }
    
            &.-active {
                background: $surface;
                border-bottom: tall $surface-lighten-1;
                border-top: tall $surface-darken-1;
                tint: $background 30%;
            }

            &.-primary {
                color: $button-color-foreground;
                background: $primary;
                border-top: tall $primary-lighten-3;
                border-bottom: tall $primary-darken-3;

                &:hover {
                    background: $primary-darken-2;
                    border-top: tall $primary;
                }

                &.-active {
                    background: $primary;
                    border-bottom: tall $primary-lighten-3;
                    border-top: tall $primary-darken-3;
                }
            }

            &.-success {
                color: $button-color-foreground;
                background: $success;
                border-top: tall $success-lighten-2;
                border-bottom: tall $success-darken-3;

                &:hover {
                    background: $success-darken-2;
                    border-top: tall $success;
                }

                &.-active {
                    background: $success;
                    border-bottom: tall $success-lighten-2;
                    border-top: tall $success-darken-2;
                }
            }

            &.-warning{
                color: $button-color-foreground;
                background: $warning;
                border-top: tall $warning-lighten-2;
                border-bottom: tall $warning-darken-3;

                &:hover {
                    background: $warning-darken-2;
                    border-top: tall $warning;
                }

                &.-active {
                    background: $warning;
                    border-bottom: tall $warning-lighten-2;
                    border-top: tall $warning-darken-2;
                }
            }

            &.-error {
                color: $button-color-foreground;
                background: $error;
                border-top: tall $error-lighten-2;
                border-bottom: tall $error-darken-3;

                &:hover {
                    background: $error-darken-1;
                    border-top: tall $error;
                }

                &.-active {
                    background: $error;
                    border-bottom: tall $error-lighten-2;
                    border-top: tall $error-darken-2;
                }
            }
        }
    }
    `

// ButtonOption configures a Button created by NewButton.
type ButtonOption func(*buttonConfig)

type buttonConfig struct {
	variant    string
	action     string
	hasAction  bool
	compact    bool
	flat       bool
	tooltip    any
	hasTooltip bool
}

// WithButtonVariant sets the variant name for the button
// (Python's variant= keyword argument).
func WithButtonVariant(variant string) ButtonOption {
	return func(config *buttonConfig) { config.variant = variant }
}

// WithButtonAction sets an action to run when clicked instead of posting
// ButtonPressed (Python's action= keyword argument).
func WithButtonAction(action string) ButtonOption {
	return func(config *buttonConfig) {
		config.action = action
		config.hasAction = true
	}
}

// WithButtonCompact makes the button compact (without borders) (Python's
// compact= keyword argument).
func WithButtonCompact(compact bool) ButtonOption {
	return func(config *buttonConfig) { config.compact = compact }
}

// WithButtonFlat enables the alternative flat button style (Python's flat=
// keyword argument).
func WithButtonFlat(flat bool) ButtonOption {
	return func(config *buttonConfig) { config.flat = flat }
}

// WithButtonTooltip sets the button's tooltip (Python's tooltip= keyword
// argument).
func WithButtonTooltip(tooltip any) ButtonOption {
	return func(config *buttonConfig) {
		config.tooltip = tooltip
		config.hasTooltip = true
	}
}

// Button is a simple clickable button (Python's Button).
//
// Clicking the button sends a ButtonPressed message, unless an action is
// provided.
type Button struct {
	Widget

	labelReactive   *txreactive.Reactive[*Content]
	variantReactive *txreactive.Reactive[string]
	compactReactive *txreactive.Reactive[bool]
	flatReactive    *txreactive.Reactive[bool]

	// Action is the optional action to run when the button is pressed
	// (Python's action attribute; nil/empty when unset).
	Action string
	// actionSet reports that an action was explicitly provided, including the
	// empty string.
	actionSet bool
	// ActiveEffectDuration is the amount of time in seconds the button "press"
	// animation lasts.
	ActiveEffectDuration float64
}

// DOMCSSTypeName returns the CSS type name.
func (b *Button) DOMCSSTypeName() string { return "Button" }

// DOMBindings returns the keyboard bindings for Button.
func (b *Button) DOMBindings() []txbinding.BindingType { return buttonBindings() }

func buttonBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("enter", "press", txbinding.WithBindingDescription("Press button"), txbinding.WithBindingShow(false)),
	}
}

func init() {
	RegisterWidgetClass(&Button{}, WidgetClassConfig{
		DefaultCSS:  &buttonDefaultCSS,
		Bindings:    buttonBindings(),
		CanFocus:    controlsBoolPtr(true),
		AllowSelect: controlsBoolPtr(false),
	})
}

// Init initializes the embedded Button for a type that embeds Button
// (Python's Button.__init__ hook for subclasses). It uses the default
// configuration: no label (the CSS identifier styled), variant "default",
// not compact or flat.
func (b *Button) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = b
	}
	b.initButton(owner, nil, buttonConfig{variant: ButtonVariantDefault}, options)
}

// NewButton creates a Button (Python's Button(label, variant="default", ...)).
//
// label may be a string, *Content, *rich.Text, or nil (in which case the
// styled CSS identifier is used). Options may be WidgetOption values (name,
// id, classes, disabled, ...) or ButtonOption values.
func NewButton(label any, options ...any) *Button {
	config := buttonConfig{variant: ButtonVariantDefault}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case ButtonOption:
			if value != nil {
				value(&config)
			}
		}
	}
	button := &Button{}
	button.initButton(button, label, config, widgetOptions)
	return button
}

// initButton initialises the embedded Widget and Button state for owner.
func (b *Button) initButton(owner any, label any, config buttonConfig, options []WidgetOption) {
	b.Widget.Init(owner, options...)

	// Python: if label is None: label = self.css_identifier_styled
	// (computed before variant/flat/compact add their classes).
	var labelValue any = label
	if label == nil {
		labelValue = b.CSSIdentifierStyled()
	}
	content := buttonContentFromText(labelValue)

	b.labelReactive = txreactive.NewReactive[*Content](EmptyContent())
	b.variantReactive = txreactive.NewReactive(ButtonVariantDefault, txreactive.WithReactiveInit(false))
	b.variantReactive.Validate(func(variant string) string {
		if _, ok := validButtonVariants[variant]; !ok {
			panic(NewInvalidButtonVariant(buttonVariantsMessage))
		}
		return variant
	})
	b.variantReactive.Watch(func(oldVariant, variant string) {
		b.WatchVariant(oldVariant, variant)
	})
	b.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	b.flatReactive = txreactive.NewReactive(false)
	b.flatReactive.Watch(func(flat bool) { b.WatchFlat(flat) })

	_ = b.labelReactive.Bind(b, "label")
	_ = b.variantReactive.Bind(b, "variant")
	_ = b.compactReactive.Bind(b, "compact")
	_ = b.flatReactive.Bind(b, "flat")

	// Python: self.variant = variant
	if _, ok := validButtonVariants[config.variant]; !ok {
		panic(NewInvalidButtonVariant(buttonVariantsMessage))
	}
	_ = b.variantReactive.Set(config.variant)
	// Python: self.flat = flat
	_ = b.flatReactive.Set(config.flat)
	// Python: self.compact = compact
	_ = b.compactReactive.Set(config.compact)

	// Python: self.set_reactive(Button.label, Content.from_text(label))
	_ = b.labelReactive.SetRaw(content)

	b.Action = config.action
	b.actionSet = config.hasAction
	// Python: self.active_effect_duration = 0.2
	b.ActiveEffectDuration = 0.2

	if config.hasTooltip {
		b.SetTooltip(config.tooltip)
	}
}

// buttonContentFromText converts label into Content, panicking with the
// conversion error on invalid markup (Python's Content.from_text).
func buttonContentFromText(label any) *Content {
	content, err := ContentFromText(label)
	if err != nil {
		panic(err)
	}
	return content
}

// Label returns the text label that appears within the button (Python's
// Button.label reactive).
func (b *Button) Label() *Content { return b.labelReactive.Get() }

// SetLabel sets the button label (Python's validate_label + label reactive
// setter). label may be a string, *Content or *rich.Text.
func (b *Button) SetLabel(label any) error {
	content, err := ContentFromText(label)
	if err != nil {
		return err
	}
	if content == nil {
		content = EmptyContent()
	}
	if b.labelReactive.IsInitialized() {
		if current := b.labelReactive.Get(); current != nil && current.Equal(content) {
			return nil
		}
	}
	return b.labelReactive.Set(content)
}

// LabelReactive returns the bound label reactive.
func (b *Button) LabelReactive() *txreactive.Reactive[*Content] { return b.labelReactive }

// ValidateLabel parses markup for the label (Python's validate_label).
func (b *Button) ValidateLabel(label any) *Content {
	content, err := ContentFromText(label)
	if err != nil {
		panic(err)
	}
	if content == nil {
		return EmptyContent()
	}
	return content
}

// Variant returns the variant name for the button (Python's Button.variant).
func (b *Button) Variant() string { return b.variantReactive.Get() }

// SetVariant sets the variant name for the button. It returns an
// *InvalidButtonVariant error for unknown variants.
func (b *Button) SetVariant(variant string) error {
	if _, ok := validButtonVariants[variant]; !ok {
		return NewInvalidButtonVariant(buttonVariantsMessage)
	}
	return b.variantReactive.Set(variant)
}

// VariantReactive returns the bound variant reactive.
func (b *Button) VariantReactive() *txreactive.Reactive[string] { return b.variantReactive }

// ValidateVariant validates a button variant (Python's validate_variant). It
// panics with an *InvalidButtonVariant for unknown variants.
func (b *Button) ValidateVariant(variant string) string {
	if _, ok := validButtonVariants[variant]; !ok {
		panic(NewInvalidButtonVariant(buttonVariantsMessage))
	}
	return variant
}

// WatchVariant updates the variant CSS classes (Python's watch_variant).
func (b *Button) WatchVariant(oldVariant, variant string) {
	_ = b.RemoveClass("-" + oldVariant)
	_ = b.AddClass("-" + variant)
}

// Flat returns whether the alternative flat button style is enabled (Python's
// Button.flat).
func (b *Button) Flat() bool { return b.flatReactive.Get() }

// SetFlat sets the flat button style.
func (b *Button) SetFlat(flat bool) error { return b.flatReactive.Set(flat) }

// FlatReactive returns the bound flat reactive.
func (b *Button) FlatReactive() *txreactive.Reactive[bool] { return b.flatReactive }

// WatchFlat updates the flat/default style classes (Python's watch_flat).
func (b *Button) WatchFlat(flat bool) {
	_ = b.SetClass(flat, "-style-flat")
	_ = b.SetClass(!flat, "-style-default")
}

// Compact returns whether the button is compact (Python's Button.compact).
func (b *Button) Compact() bool { return b.compactReactive.Get() }

// SetCompact sets whether the button is compact.
func (b *Button) SetCompact(compact bool) error { return b.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive.
func (b *Button) CompactReactive() *txreactive.Reactive[bool] { return b.compactReactive }

// HasAction reports whether an action was provided for this button.
func (b *Button) HasAction() bool { return b.actionSet || b.Action != "" }

// GetContentWidth returns the width of the button's content (Python's
// Button.get_content_width).
func (b *Button) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	label := b.Label()
	if label == nil {
		return 2
	}
	lines := contentSplitLines(label.Plain())
	if len(lines) == 0 {
		// Empty string label.
		return 2
	}
	width := 0
	for index, line := range lines {
		lineWidth := rich.CellLen(line)
		if index == 0 || lineWidth > width {
			width = lineWidth
		}
	}
	return width + 2
}

// Render returns the button's label (Python's Button.render).
func (b *Button) Render() any { return b.Label() }

// PostRender returns the renderable unchanged (Python's Button.post_render).
func (b *Button) PostRender(renderable any, baseStyle rich.Style) any { return renderable }

// OnClick handles a click on the button: stops the event and presses the
// button unless the active effect is already playing (Python's _on_click).
func (b *Button) OnClick(event *Click) {
	if event != nil {
		event.Stop()
	}
	if !b.HasClass("-active") {
		b.Press()
	}
}

// Press animates the button and sends ButtonPressed, or runs the button's
// action (Python's Button.press).
func (b *Button) Press() *Button {
	if b.Disabled() || !b.Display() {
		return b
	}
	b.startActiveEffect()
	if !b.HasAction() {
		b.PostMessage(NewButtonPressed(b))
	} else {
		action := b.Action
		parent := b.ParentNode()
		b.CallLater(func() {
			if app := b.App(); app != nil {
				if runner, ok := app.(interface {
					RunAction(any, any, ...map[string]any) (bool, error)
				}); ok {
					_, _ = runner.RunAction(action, parent)
					return
				}
				if runner, ok := app.(interface {
					RunAction(string, any, ...map[string]any) error
				}); ok {
					_ = runner.RunAction(action, parent)
				}
			}
		})
	}
	return b
}

// startActiveEffect starts a small animation to show the button was clicked
// (Python's _start_active_affect).
func (b *Button) startActiveEffect() {
	if b.ActiveEffectDuration > 0 {
		_ = b.AddClass("-active")
		_ = b.SetTimer(b.ActiveEffectDuration, func() {
			_ = b.RemoveClass("-active")
		})
	}
}

// ActionPress activates a press of the button (Python's action_press).
func (b *Button) ActionPress() {
	if !b.HasClass("-active") {
		b.Press()
	}
}

// NewButtonSuccess creates a success variant Button (Python's Button.success).
func NewButtonSuccess(label any, options ...any) *Button {
	return NewButton(label, append([]any{WithButtonVariant(ButtonVariantSuccess)}, options...)...)
}

// NewButtonWarning creates a warning variant Button (Python's Button.warning).
func NewButtonWarning(label any, options ...any) *Button {
	return NewButton(label, append([]any{WithButtonVariant(ButtonVariantWarning)}, options...)...)
}

// NewButtonError creates an error variant Button (Python's Button.error).
func NewButtonError(label any, options ...any) *Button {
	return NewButton(label, append([]any{WithButtonVariant(ButtonVariantError)}, options...)...)
}

// ButtonPressed is sent when a Button is pressed and there is no Button action
// (Python's Button.Pressed).
type ButtonPressed struct {
	Message
	// Button is the button that was pressed.
	Button *Button
}

// NewButtonPressed constructs a ButtonPressed message for button.
func NewButtonPressed(button *Button) *ButtonPressed {
	message := &ButtonPressed{Button: button}
	InitMessage(message)
	return message
}

// Control returns the button that was pressed (an alias for Button). It
// returns an untyped nil when there is no button, matching Python None.
func (m *ButtonPressed) Control() any {
	if m == nil || m.Button == nil {
		return nil
	}
	return m.Button
}

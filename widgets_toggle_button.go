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

// widgets_toggle_button.go is a faithful Go port of
// textual/widgets/_toggle_button.py.
//
// ToggleButton embeds Static, mirroring Python's `class ToggleButton(Static,
// can_focus=True)`. It is the common core of Checkbox and RadioButton.

var toggleButtonDefaultCSS = `
    ToggleButton {
        width: auto;
        border: tall $border-blurred;
        padding: 0 1;
        background: $surface;
        text-wrap: nowrap;
        text-overflow: ellipsis;
        pointer: pointer;

        &:ansi {
            background: ansi_default;
            & > .toggle--button {
                background: $ansi-background;
                color: $ansi-foreground;
                text-style: dim;
            }
            &.-on > .toggle--button {
                color: $accent;
                background: $ansi-background;
                text-style: bold not dim;
            }
        }
        
        &.-textual-compact {
            border: none !important;
            padding: 0;
            &:focus {
                border: tall $border;
                background-tint: $foreground 5%;
                & > .toggle--label {
                    color: $block-cursor-foreground;
                    background: $block-cursor-background;
                    text-style: $block-cursor-text-style;
                }
            }
        }

        & > .toggle--button {
            color: $panel-darken-2;
            background: $panel;
        }

        &.-on > .toggle--button {
            color: $text-success;
            background: $panel;
        }

        &:focus {       
            border: tall $border;            
            background-tint: $foreground 5%;     
     
            & > .toggle--label {                         
                color: $block-cursor-foreground;
                background: $block-cursor-background;       
                text-style: $block-cursor-text-style;                
            }
        }
        &:blur:hover {
            & > .toggle--label {
                background: $block-hover-background;
            }
        }
    }
    `

// Symbols used to draw the toggle button.
const (
	toggleButtonLeftSymbol  = "▐"
	toggleButtonInnerSymbol = "X"
	toggleButtonRightSymbol = "▌"
)

// ToggleButtonOption configures a ToggleButton, Checkbox or RadioButton.
type ToggleButtonOption func(*toggleButtonConfig)

type toggleButtonConfig struct {
	value       bool
	buttonFirst bool
	compact     bool
	tooltip     any
	hasTooltip  bool
}

// WithToggleButtonValue sets the initial value of the toggle
// (Python's value= argument).
func WithToggleButtonValue(value bool) ToggleButtonOption {
	return func(config *toggleButtonConfig) { config.value = value }
}

// WithToggleButtonFirst sets whether the button comes before the label
// (Python's button_first= argument, default true).
func WithToggleButtonFirst(buttonFirst bool) ToggleButtonOption {
	return func(config *toggleButtonConfig) { config.buttonFirst = buttonFirst }
}

// WithToggleButtonCompact enables the compact display (Python's compact=
// argument).
func WithToggleButtonCompact(compact bool) ToggleButtonOption {
	return func(config *toggleButtonConfig) { config.compact = compact }
}

// WithToggleButtonTooltip sets the tooltip (Python's tooltip= argument).
func WithToggleButtonTooltip(tooltip any) ToggleButtonOption {
	return func(config *toggleButtonConfig) {
		config.tooltip = tooltip
		config.hasTooltip = true
	}
}

// toggleButtonChangedProvider may be implemented by a ToggleButton subclass
// to customise the Changed message posted when the value changes.
type toggleButtonChangedProvider interface {
	NewChangedMessage(value bool) any
}

// radioButtonMarker is implemented (via promotion) by RadioButton types.
type radioButtonMarker interface {
	radioButtonOwner() *RadioButton
}

// checkboxMarker is implemented (via promotion) by Checkbox types.
type checkboxMarker interface {
	checkboxOwner() *Checkbox
}

// ToggleButton is the base toggle button widget (Python's ToggleButton).
//
// It exists to serve as the common core of Checkbox and RadioButton.
type ToggleButton struct {
	Static

	valueReactive   *txreactive.Reactive[bool]
	compactReactive *txreactive.Reactive[bool]

	labelContent   *Content
	buttonFirst    bool
	changedFactory func(value bool) any

	// skipClassStyleUpdate suppresses the style update caused by the `-on`
	// class change while a parent widget is mounting and cannot run a
	// synchronous App.UpdateStyles call (the screen pump is awaiting the
	// mount). The screen's post-mount refresh picks up the class.
	skipClassStyleUpdate bool
}

// DOMCSSTypeName returns the CSS type name.
func (t *ToggleButton) DOMCSSTypeName() string { return "ToggleButton" }

// DOMBindings returns the keyboard bindings for ToggleButton.
func (t *ToggleButton) DOMBindings() []txbinding.BindingType { return toggleButtonBindings() }

func toggleButtonBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("enter,space", "toggle_button", txbinding.WithBindingDescription("Toggle"), txbinding.WithBindingShow(false)),
	}
}

// DOMComponentClasses returns the component classes for ToggleButton (Python's
// COMPONENT_CLASSES).
func (t *ToggleButton) DOMComponentClasses() []string {
	return []string{"toggle--button", "toggle--label"}
}

func init() {
	RegisterWidgetClass(&ToggleButton{}, WidgetClassConfig{
		DefaultCSS:       &toggleButtonDefaultCSS,
		Bindings:         toggleButtonBindings(),
		ComponentClasses: []string{"toggle--button", "toggle--label"},
		CanFocus:         controlsBoolPtr(true),
		AllowSelect:      controlsBoolPtr(false),
	})
}

// parseToggleButtonOptions splits options into ToggleButton configuration and
// Widget options. A raw bool sets the value.
func parseToggleButtonOptions(options []any) (toggleButtonConfig, []WidgetOption) {
	config := toggleButtonConfig{buttonFirst: true}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case bool:
			config.value = value
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case ToggleButtonOption:
			if value != nil {
				value(&config)
			}
		}
	}
	return config, widgetOptions
}

// initToggleButton initialises the embedded Static/Widget and ToggleButton
// state for owner.
func (t *ToggleButton) initToggleButton(owner any, label any, options []any) {
	config, widgetOptions := parseToggleButtonOptions(options)

	// Static.__init__ (which calls Widget.__init__).
	t.Static.Widget.Init(owner, widgetOptions...)

	t.buttonFirst = config.buttonFirst
	t.labelContent = t.makeLabel(label)

	// Determine the concrete Changed message type (Python uses
	// self.Changed, which dispatches to the subclass message).
	t.changedFactory = func(value bool) any { return NewToggleButtonChanged(t, value) }
	if provider, ok := owner.(toggleButtonChangedProvider); ok {
		t.changedFactory = provider.NewChangedMessage
	} else if marker, ok := owner.(radioButtonMarker); ok {
		if radioButton := marker.radioButtonOwner(); radioButton != nil {
			t.changedFactory = func(value bool) any { return NewRadioButtonChanged(radioButton, value) }
		}
	} else if marker, ok := owner.(checkboxMarker); ok {
		if checkbox := marker.checkboxOwner(); checkbox != nil {
			t.changedFactory = func(value bool) any { return NewCheckboxChanged(checkbox, value) }
		}
	}

	t.valueReactive = txreactive.NewReactive(false, txreactive.WithReactiveInit(false))
	t.valueReactive.Watch(func(value bool) { t.WatchValue(value) })
	t.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	_ = t.valueReactive.Bind(t, "value")
	_ = t.compactReactive.Bind(t, "compact")

	// NOTE: Don't send a Changed message in response to the initial set.
	// Disable the concrete message type on this widget's own pump (rather than
	// using the shared prevent stack) so other widgets are unaffected.
	initialMessage := t.changedFactory(false)
	t.DisableMessages(initialMessage)
	_ = t.valueReactive.Set(config.value)
	t.EnableMessages(initialMessage)

	if config.hasTooltip {
		t.SetTooltip(config.tooltip)
	}
	_ = t.compactReactive.Set(config.compact)
}

// Init initializes the embedded ToggleButton for a type that embeds it
// (Python's ToggleButton.__init__ hook for subclasses). It uses the default
// configuration: empty label, value false, button first, not compact.
func (t *ToggleButton) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.initToggleButton(owner, nil, widgetOptionsAny(options))
}

// NewToggleButton creates a ToggleButton with the given label (Python's
// ToggleButton). Options may be ToggleButtonOption, WidgetOption, or a bool
// for the initial value.
func NewToggleButton(label any, options ...any) *ToggleButton {
	t := &ToggleButton{}
	t.initToggleButton(t, label, options)
	return t
}

// makeLabel makes label content (Python's ToggleButton._make_label).
func (t *ToggleButton) makeLabel(label any) *Content {
	if label == nil {
		label = ""
	}
	content, err := ContentFromText(label)
	if err != nil {
		panic(err)
	}
	if content == nil {
		content = EmptyContent()
	}
	return content.FirstLine().RStrip()
}

// Label returns the label associated with the button (Python's
// ToggleButton.label property).
func (t *ToggleButton) Label() *Content { return t.labelContent }

// SetLabel sets the label associated with the button (Python's label setter).
func (t *ToggleButton) SetLabel(label any) error {
	t.labelContent = t.makeLabel(label)
	t.Refresh(WithDOMRefreshLayout(true))
	return nil
}

// ButtonFirst reports whether the button comes before the label.
func (t *ToggleButton) ButtonFirst() bool { return t.buttonFirst }

// ButtonLeft returns the character used for the left side of the toggle
// button (Python's BUTTON_LEFT).
func (t *ToggleButton) ButtonLeft() string { return toggleButtonLeftSymbol }

// ButtonInner returns the character used for the inside of the button
// (Python's BUTTON_INNER).
func (t *ToggleButton) ButtonInner() string { return toggleButtonInnerSymbol }

// ButtonRight returns the character used for the right side of the toggle
// button (Python's BUTTON_RIGHT).
func (t *ToggleButton) ButtonRight() string { return toggleButtonRightSymbol }

// buttonSymbol resolves a BUTTON_* class attribute, honouring subclass
// overrides (e.g. RadioButton.BUTTON_INNER).
func (t *ToggleButton) buttonSymbol(name string, fallback string) string {
	owner := t.outerSelf()
	switch name {
	case "ButtonLeft":
		if provider, ok := owner.(interface{ ButtonLeft() string }); ok {
			return provider.ButtonLeft()
		}
	case "ButtonInner":
		if provider, ok := owner.(interface{ ButtonInner() string }); ok {
			return provider.ButtonInner()
		}
	case "ButtonRight":
		if provider, ok := owner.(interface{ ButtonRight() string }); ok {
			return provider.ButtonRight()
		}
	}
	return fallback
}

// Button returns the button content, reflecting the current value (Python's
// ToggleButton._button property).
func (t *ToggleButton) Button() *Content {
	// Grab the button style.
	buttonStyle := t.GetVisualStyle("toggle--button")

	// Building the style for the side characters. Note that this is sensitive
	// to the type of character used, so pay attention to BUTTON_LEFT and
	// BUTTON_RIGHT.
	_, background := t.BackgroundColors()
	sideStyle := NewStyle(
		WithStyleForegroundPtr(buttonStyle.Background),
		WithStyleBackground(background),
	)

	return ContentAssemble([]any{
		ContentTuple{Text: t.buttonSymbol("ButtonLeft", toggleButtonLeftSymbol), Style: sideStyle},
		ContentTuple{Text: t.buttonSymbol("ButtonInner", toggleButtonInnerSymbol), Style: buttonStyle},
		ContentTuple{Text: t.buttonSymbol("ButtonRight", toggleButtonRightSymbol), Style: sideStyle},
	})
}

// Render renders the content of the widget (Python's ToggleButton.render).
func (t *ToggleButton) Render() any {
	button := t.Button()
	labelStyle := t.GetVisualStyle("toggle--label")
	label := t.labelContent.Pad(1, 1).StylizeBefore(labelStyle)

	if t.buttonFirst {
		return ContentAssemble([]any{button, label})
	}
	return ContentAssemble([]any{label, button})
}

// GetContentWidth returns the content width of the toggle button (Python's
// ToggleButton.get_content_width).
func (t *ToggleButton) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	rules := t.Styles().GetRenderRules()
	labelWidth := 0
	if t.labelContent != nil && t.labelContent.Bool() {
		labelWidth = 2
	}
	labelOptimal := 0
	if t.labelContent != nil {
		labelOptimal = t.labelContent.GetOptimalWidth(rules, 0)
	}
	return t.Button().GetOptimalWidth(rules, 0) + labelWidth + labelOptimal
}

// GetContentHeight returns the content height of the toggle button (Python's
// ToggleButton.get_content_height).
func (t *ToggleButton) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	return 1
}

// Value returns the value of the button; true for on and false for off
// (Python's ToggleButton.value reactive).
func (t *ToggleButton) Value() bool { return t.valueReactive.Get() }

// SetValue sets the value of the button.
func (t *ToggleButton) SetValue(value bool) error { return t.valueReactive.Set(value) }

// ValueReactive returns the bound value reactive.
func (t *ToggleButton) ValueReactive() *txreactive.Reactive[bool] { return t.valueReactive }

// Compact returns whether compact display is enabled (Python's
// ToggleButton.compact reactive).
func (t *ToggleButton) Compact() bool { return t.compactReactive.Get() }

// SetCompact sets whether compact display is enabled.
func (t *ToggleButton) SetCompact(compact bool) error { return t.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive.
func (t *ToggleButton) CompactReactive() *txreactive.Reactive[bool] { return t.compactReactive }

// WatchValue applies the `-on` class and posts the Changed message (Python's
// ToggleButton.watch_value).
func (t *ToggleButton) WatchValue(value bool) {
	_ = t.SetClassWithUpdate(value, !t.skipClassStyleUpdate, "-on")
	if t.changedFactory != nil {
		t.PostMessage(t.changedFactory(value))
	}
}

// Toggle toggles the value of the widget (Python's ToggleButton.toggle).
func (t *ToggleButton) Toggle() *ToggleButton {
	_ = t.SetValue(!t.Value())
	return t
}

// ActionToggleButton toggles the value of the widget when called as an action
// (Python's action_toggle_button).
func (t *ToggleButton) ActionToggleButton() { t.Toggle() }

// OnClick toggles the value of the widget when clicked with the mouse (Python's
// _on_click).
func (t *ToggleButton) OnClick(event *Click) {
	t.Toggle()
}

// ToggleButtonChanged is posted when the value of the toggle button changes
// (Python's ToggleButton.Changed).
type ToggleButtonChanged struct {
	Message
	// ToggleButton is a reference to the toggle button that was changed
	// (Python's `_toggle_button`).
	ToggleButton *ToggleButton
	// Value is the value of the toggle button after the change.
	Value bool

	// owner is the concrete widget (for example a *RadioButton or *Checkbox)
	// used by subclass messages to expose their typed accessors.
	owner any
}

// NewToggleButtonChanged constructs a ToggleButtonChanged message.
func NewToggleButtonChanged(toggleButton *ToggleButton, value bool) *ToggleButtonChanged {
	message := &ToggleButtonChanged{ToggleButton: toggleButton, Value: value, owner: toggleButton}
	InitMessage(message)
	return message
}

// Compile time check that ToggleButtonChanged implements MessageItem.
var _ MessageItem = (*ToggleButtonChanged)(nil)

package textual

// widgets_radio_button.go is a faithful Go port of
// textual/widgets/_radio_button.py.

// RadioButtonInner is the character used for the inside of a radio button
// (Python's RadioButton.BUTTON_INNER).
const RadioButtonInner = "●"

// RadioButton is a radio button widget that represents a boolean value
// (Python's RadioButton).
//
// A RadioButton is best used within a RadioSet.
type RadioButton struct {
	ToggleButton
}

// DOMCSSTypeName returns the CSS type name.
func (r *RadioButton) DOMCSSTypeName() string { return "RadioButton" }

// ButtonInner returns the character used inside the radio button (Python's
// BUTTON_INNER = "●").
func (r *RadioButton) ButtonInner() string { return RadioButtonInner }

// radioButtonOwner implements radioButtonMarker.
func (r *RadioButton) radioButtonOwner() *RadioButton { return r }

// Init initializes the embedded RadioButton for a type that embeds it
// (Python's RadioButton.__init__ hook for subclasses).
func (r *RadioButton) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	r.ToggleButton.initToggleButton(owner, nil, widgetOptionsAny(options))
}

// NewRadioButton creates a RadioButton. Options may be ToggleButtonOption,
// WidgetOption values or a bool initial value.
func NewRadioButton(label any, options ...any) *RadioButton {
	radioButton := &RadioButton{}
	radioButton.ToggleButton.initToggleButton(radioButton, label, options)
	return radioButton
}

// Toggle toggles the value of the radio button (Python's
// ToggleButton.toggle, returning the RadioButton instance).
func (r *RadioButton) Toggle() *RadioButton {
	r.ToggleButton.Toggle()
	return r
}

// RadioButtonChanged is posted when the value of the radio button changes
// (Python's RadioButton.Changed).
type RadioButtonChanged struct {
	ToggleButtonChanged
}

// NewRadioButtonChanged constructs a RadioButtonChanged message.
func NewRadioButtonChanged(radioButton *RadioButton, value bool) *RadioButtonChanged {
	var toggleButton *ToggleButton
	if radioButton != nil {
		toggleButton = &radioButton.ToggleButton
	}
	message := &RadioButtonChanged{
		ToggleButtonChanged: ToggleButtonChanged{
			ToggleButton: toggleButton,
			Value:        value,
			owner:        radioButton,
		},
	}
	InitMessage(message)
	return message
}

// RadioButton returns the radio button that was changed (Python's
// Changed.radio_button).
func (m *RadioButtonChanged) RadioButton() *RadioButton {
	if m == nil {
		return nil
	}
	radioButton, _ := m.owner.(*RadioButton)
	return radioButton
}

// Control returns the radio button that was changed (an alias for
// RadioButton()). It returns an untyped nil when there is no radio button,
// matching Python None.
func (m *RadioButtonChanged) Control() any {
	radioButton := m.RadioButton()
	if radioButton == nil {
		return nil
	}
	return radioButton
}

// Compile time check that RadioButtonChanged implements MessageItem.
var _ MessageItem = (*RadioButtonChanged)(nil)

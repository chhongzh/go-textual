package textual

// widgets_checkbox.go is a faithful Go port of textual/widgets/_checkbox.py.

// Checkbox is a check box widget that represents a boolean value (Python's
// Checkbox). It extends ToggleButton.
type Checkbox struct {
	ToggleButton
}

// DOMCSSTypeName returns the CSS type name.
func (c *Checkbox) DOMCSSTypeName() string { return "Checkbox" }

// checkboxOwner implements checkboxMarker.
func (c *Checkbox) checkboxOwner() *Checkbox { return c }

// Init initializes the embedded Checkbox for a type that embeds it (Python's
// Checkbox.__init__ hook for subclasses).
func (c *Checkbox) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	c.ToggleButton.initToggleButton(owner, nil, widgetOptionsAny(options))
}

// NewCheckbox creates a Checkbox. Options may be ToggleButtonOption,
// WidgetOption values or a bool initial value.
func NewCheckbox(label any, options ...any) *Checkbox {
	checkbox := &Checkbox{}
	checkbox.ToggleButton.initToggleButton(checkbox, label, options)
	return checkbox
}

// Toggle toggles the value of the checkbox (Python's ToggleButton.toggle,
// returning the Checkbox instance).
func (c *Checkbox) Toggle() *Checkbox {
	c.ToggleButton.Toggle()
	return c
}

// CheckboxChanged is posted when the value of the checkbox changes (Python's
// Checkbox.Changed).
type CheckboxChanged struct {
	ToggleButtonChanged
}

// NewCheckboxChanged constructs a CheckboxChanged message.
func NewCheckboxChanged(checkbox *Checkbox, value bool) *CheckboxChanged {
	var toggleButton *ToggleButton
	if checkbox != nil {
		toggleButton = &checkbox.ToggleButton
	}
	message := &CheckboxChanged{
		ToggleButtonChanged: ToggleButtonChanged{
			ToggleButton: toggleButton,
			Value:        value,
			owner:        checkbox,
		},
	}
	InitMessage(message)
	return message
}

// Checkbox returns the checkbox that was changed (Python's Changed.checkbox).
func (m *CheckboxChanged) Checkbox() *Checkbox {
	if m == nil {
		return nil
	}
	checkbox, _ := m.owner.(*Checkbox)
	return checkbox
}

// Control returns the checkbox that was changed (an alias for Checkbox()). It
// returns an untyped nil when there is no checkbox, matching Python None.
func (m *CheckboxChanged) Control() any {
	checkbox := m.Checkbox()
	if checkbox == nil {
		return nil
	}
	return checkbox
}

// Compile time check that CheckboxChanged implements MessageItem.
var _ MessageItem = (*CheckboxChanged)(nil)

package textual

// widgets_controls_test.go ports and verifies the Textual 8.2.8 control
// widgets: Button, Switch, ToggleButton, Checkbox, RadioButton, RadioSet and
// Collapsible.
//
// The tests are grouped into:
//   - class metadata and message metadata (CSS types, bindings, components,
//     handler names and selector matching);
//   - unit-level constructor / reactive / validation behaviour;
//   - mounted interaction behaviour (focus, keys, clicks, messages, actions);
//   - rendering snapshots compared live against the Python textual oracle.

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	richconsole "github.com/chhongzh/go-rich/console"
	richstyle "github.com/chhongzh/go-rich/style"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Test helpers and test app
// ---------------------------------------------------------------------------

func wcBool(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func wcIntPtr(value *int) string {
	if value == nil {
		return "nil"
	}
	return fmt.Sprintf("%d", *value)
}

func wcClassList(widget *Widget) []string {
	if widget == nil {
		return nil
	}
	classes := make([]string, 0, len(widget.classes))
	for class := range widget.classes {
		classes = append(classes, class)
	}
	sort.Strings(classes)
	if len(classes) == 0 {
		return nil
	}
	return classes
}

func wcSetKeys(values map[string]struct{}) []string {
	if len(values) == 0 {
		return nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func wcQueryOne(t *testing.T, root any, selector any, expected ...reflect.Type) any {
	t.Helper()
	node, err := domNodeOf(root).QueryOne(selector, expected...)
	if err != nil {
		t.Fatalf("QueryOne(%v): %v", selector, err)
	}
	return node
}

func wcPause(t *testing.T, pilot *Pilot) {
	t.Helper()
	if err := pilot.Pause(); err != nil {
		t.Fatalf("Pilot.Pause: %v", err)
	}
}

func wcPress(t *testing.T, pilot *Pilot, keys ...string) {
	t.Helper()
	if err := pilot.Press(keys...); err != nil {
		t.Fatalf("Pilot.Press(%v): %v", keys, err)
	}
}

func wcClick(t *testing.T, pilot *Pilot, target any) {
	t.Helper()
	if _, err := pilot.Click(target); err != nil {
		t.Fatalf("Pilot.Click(%v): %v", target, err)
	}
}

func wcRunTest(t *testing.T, app *wcApp, fn func(*Pilot) error) {
	t.Helper()
	if err := app.RunTest(fn); err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

type wcApp struct {
	App

	items      []any
	checkboxEv []string
	radioEv    []string
	radioSetEv []string
	switchEv   []string
	buttonEv   []string
	toggleEv   []string
	clickEv    []string
	expandEv   []string
	collapseEv []string
	toggledEv  []string
	actionEv   []string
}

func wcNewApp(items ...any) *wcApp {
	app := &wcApp{items: items}
	app.Init(app)
	return app
}

func (a *wcApp) Compose() []any { return a.items }

func (a *wcApp) OnCheckboxChanged(event *CheckboxChanged) {
	checkbox := event.Checkbox()
	id := ""
	if checkbox != nil {
		id = checkbox.ID()
	}
	a.checkboxEv = append(a.checkboxEv, id+":"+wcBool(checkbox != nil && checkbox.Value())+":"+wcBool(event.Control() == checkbox))
}

func (a *wcApp) OnRadioButtonChanged(event *RadioButtonChanged) {
	button := event.RadioButton()
	id := ""
	if button != nil {
		id = button.ID()
	}
	a.radioEv = append(a.radioEv, id+":"+wcBool(button != nil && button.Value())+":"+wcBool(event.Control() == button))
}

func (a *wcApp) OnRadioSetChanged(event *RadioSetChanged) {
	values := make([]string, 0)
	if event.RadioSet != nil {
		if query, err := event.RadioSet.Query(reflect.TypeOf(&RadioButton{})); err == nil && query != nil {
			for _, node := range query.Nodes() {
				if button := radioButtonOf(node); button != nil {
					values = append(values, wcBool(button.Value()))
				}
			}
		}
	}
	a.radioSetEv = append(a.radioSetEv, event.RadioSet.ID()+":"+fmt.Sprintf("%d", event.Index)+":"+strings.Join(values, ","))
}

func (a *wcApp) OnSwitchChanged(event *SwitchChanged) {
	a.switchEv = append(a.switchEv, wcBool(event.Value)+":"+wcBool(event.Control() == event.Switch))
}

func (a *wcApp) OnButtonPressed(event *ButtonPressed) {
	a.buttonEv = append(a.buttonEv, "pressed:"+wcBool(event.Control() == event.Button))
}

func (a *wcApp) OnToggleButtonChanged(event *ToggleButtonChanged) {
	a.toggleEv = append(a.toggleEv, wcBool(event.Value)+":"+wcBool(event.ToggleButton != nil))
}

func (a *wcApp) OnClick(event *Click) {
	a.clickEv = append(a.clickEv, "click")
}

func (a *wcApp) OnCollapsibleExpanded(event *CollapsibleExpanded) {
	a.expandEv = append(a.expandEv, "expanded:"+wcBool(event.Collapsible != nil && event.Control() == event.Collapsible))
}

func (a *wcApp) OnCollapsibleCollapsed(event *CollapsibleCollapsed) {
	a.collapseEv = append(a.collapseEv, "collapsed:"+wcBool(event.Collapsible != nil && event.Control() == event.Collapsible))
}

func (a *wcApp) OnCollapsibleToggled(event *CollapsibleToggled) {
	a.toggledEv = append(a.toggledEv, "toggled:"+wcBool(event.Collapsible != nil && event.Control() == event.Collapsible))
}

func (a *wcApp) ActionCustom() {
	a.actionEv = append(a.actionEv, "custom")
}

// ---------------------------------------------------------------------------
// Class metadata
// ---------------------------------------------------------------------------

func TestControlsWidgetMetadata(t *testing.T) {
	type testCase struct {
		name             string
		value            any
		cssType          string
		canFocus         bool
		canFocusChildren bool
		allowSelect      bool
		allowMaximize    bool
		components       []string
		bindingGroup     string
		bindings         map[string]string
		descriptions     map[string]string
		exactBindings    bool
	}

	cases := []testCase{
		{
			name:             "Button",
			value:            NewButton("Hello"),
			cssType:          "Button",
			canFocus:         true,
			canFocusChildren: true,
			allowSelect:      false,
			allowMaximize:    true,
			bindings:         map[string]string{"enter": "press"},
			descriptions:     map[string]string{"enter": "Press button"},
			exactBindings:    true,
		},
		{
			name:             "Switch",
			value:            NewSwitch(),
			cssType:          "Switch",
			canFocus:         true,
			canFocusChildren: true,
			allowSelect:      false,
			allowMaximize:    true,
			components:       []string{"switch--slider"},
			bindings: map[string]string{
				"enter": "toggle_switch",
				"space": "toggle_switch",
			},
			descriptions: map[string]string{
				"enter": "Toggle",
				"space": "Toggle",
			},
			exactBindings: true,
		},
		{
			name:             "ToggleButton",
			value:            NewToggleButton("Toggle"),
			cssType:          "ToggleButton",
			canFocus:         true,
			canFocusChildren: true,
			allowSelect:      false,
			allowMaximize:    true,
			components:       []string{"toggle--button", "toggle--label"},
			bindings: map[string]string{
				"enter": "toggle_button",
				"space": "toggle_button",
			},
			descriptions: map[string]string{
				"enter": "Toggle",
				"space": "Toggle",
			},
			exactBindings: true,
		},
		{
			name:             "Checkbox",
			value:            NewCheckbox("Check"),
			cssType:          "Checkbox",
			canFocus:         true,
			canFocusChildren: true,
			allowSelect:      false,
			allowMaximize:    true,
			components:       []string{"toggle--button", "toggle--label"},
			bindings: map[string]string{
				"enter": "toggle_button",
				"space": "toggle_button",
			},
			descriptions: map[string]string{
				"enter": "Toggle",
				"space": "Toggle",
			},
			exactBindings: true,
		},
		{
			name:             "RadioButton",
			value:            NewRadioButton("Radio"),
			cssType:          "RadioButton",
			canFocus:         true,
			canFocusChildren: true,
			allowSelect:      false,
			allowMaximize:    true,
			components:       []string{"toggle--button", "toggle--label"},
			bindings: map[string]string{
				"enter": "toggle_button",
				"space": "toggle_button",
			},
			descriptions: map[string]string{
				"enter": "Toggle",
				"space": "Toggle",
			},
			exactBindings: true,
		},
		{
			name:             "RadioSet",
			value:            NewRadioSet("One", "Two"),
			cssType:          "RadioSet",
			canFocus:         true,
			canFocusChildren: false,
			allowSelect:      false,
			allowMaximize:    true,
			bindings: map[string]string{
				"down":          "next_button",
				"right":         "next_button",
				"enter":         "toggle_button",
				"space":         "toggle_button",
				"up":            "previous_button",
				"left":          "previous_button",
				"home":          "scroll_home",
				"end":           "scroll_end",
				"pageup":        "page_up",
				"pagedown":      "page_down",
				"ctrl+pageup":   "page_left",
				"ctrl+pagedown": "page_right",
			},
			descriptions: map[string]string{
				"down":  "Next option",
				"right": "Next option",
				"enter": "Toggle",
				"space": "Toggle",
				"up":    "Previous option",
				"left":  "Previous option",
			},
			exactBindings: true,
		},
		{
			name:             "CollapsibleTitle",
			value:            NewCollapsibleTitle("Title"),
			cssType:          "CollapsibleTitle",
			canFocus:         true,
			canFocusChildren: true,
			allowSelect:      false,
			allowMaximize:    true,
			bindingGroup:     "Collapsible",
			bindings:         map[string]string{"enter": "toggle_collapsible"},
			descriptions:     map[string]string{"enter": "Toggle collapsible"},
			exactBindings:    true,
		},
		{
			name:             "Collapsible",
			value:            NewCollapsible(),
			cssType:          "Collapsible",
			canFocus:         false,
			canFocusChildren: true,
			allowSelect:      true,
			allowMaximize:    true,
			exactBindings:    true,
		},
		{
			name:             "Contents",
			value:            NewContents(),
			cssType:          "Contents",
			canFocus:         false,
			canFocusChildren: true,
			allowSelect:      true,
			allowMaximize:    false,
			exactBindings:    true,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			widget := widgetOf(test.value)
			if widget == nil {
				t.Fatalf("widgetOf returned nil")
			}
			cssTyper, ok := test.value.(interface{ DOMCSSTypeName() string })
			if !ok {
				t.Fatalf("%T does not implement DOMCSSTypeName", test.value)
			}
			if got := cssTyper.DOMCSSTypeName(); got != test.cssType {
				t.Errorf("DOMCSSTypeName = %q, want %q", got, test.cssType)
			}
			if got := widget.CSSIdentifier(); got != test.cssType {
				t.Errorf("CSSIdentifier = %q, want %q", got, test.cssType)
			}
			if widget.CanFocus != test.canFocus {
				t.Errorf("CanFocus = %v, want %v", widget.CanFocus, test.canFocus)
			}
			if widget.CanFocusChildren != test.canFocusChildren {
				t.Errorf("CanFocusChildren = %v, want %v", widget.CanFocusChildren, test.canFocusChildren)
			}
			if got := widget.AllowSelect(); got != test.allowSelect {
				t.Errorf("AllowSelect = %v, want %v", got, test.allowSelect)
			}
			if got := widget.AllowMaximize(); got != test.allowMaximize {
				t.Errorf("AllowMaximize = %v, want %v", got, test.allowMaximize)
			}

			gotComponents := wcSetKeys(widget.GetComponentClasses())
			if !reflect.DeepEqual(gotComponents, test.components) {
				t.Errorf("ComponentClasses = %v, want %v", gotComponents, test.components)
			}
			if got := widget.BindingGroupTitle(); got != test.bindingGroup {
				t.Errorf("BindingGroupTitle = %q, want %q", got, test.bindingGroup)
			}

			bindings := widget.MergedBindings()
			if test.exactBindings {
				gotKeys := bindings.Keys()
				sort.Strings(gotKeys)
				wantKeys := make([]string, 0, len(test.bindings))
				for key := range test.bindings {
					wantKeys = append(wantKeys, key)
				}
				sort.Strings(wantKeys)
				if len(gotKeys) != len(wantKeys) {
					t.Errorf("binding keys = %v, want %v", gotKeys, wantKeys)
				} else {
					for index := range wantKeys {
						if gotKeys[index] != wantKeys[index] {
							t.Errorf("binding keys = %v, want %v", gotKeys, wantKeys)
							break
						}
					}
				}
			}
			for key, wantAction := range test.bindings {
				resolved, err := bindings.GetBindingsForKey(key)
				if err != nil || len(resolved) == 0 {
					t.Errorf("binding for key %q not found (err=%v)", key, err)
					continue
				}
				matched := false
				for _, binding := range resolved {
					if binding.Action != wantAction {
						continue
					}
					matched = true
					if wantDescription, ok := test.descriptions[key]; ok {
						if binding.Description != wantDescription {
							t.Errorf("binding %q description = %q, want %q", key, binding.Description, wantDescription)
						}
						if binding.Show {
							t.Errorf("binding %q Show = true, want false", key)
						}
					}
				}
				if !matched {
					t.Errorf("binding key %q = %v, want action %q", key, resolved, wantAction)
				}
			}
		})
	}
}

func TestControlsMessageMetadata(t *testing.T) {
	button := NewButton("Button")
	switchWidget := NewSwitch()
	toggleButton := NewToggleButton("Toggle")
	checkbox := NewCheckbox("Checkbox")
	radioButton := NewRadioButton("Radio")
	radioSet := NewRadioSet("One")
	collapsible := NewCollapsible()

	type testCase struct {
		name             string
		message          MessageItem
		handler          string
		bubble           bool
		selectorMatch    []string
		control          any
		checkValue       *bool
		checkCheckbox    *Checkbox
		checkRadioButton *RadioButton
		checkRadioSet    *RadioSet
		checkPressed     *RadioButton
		checkIndex       *int
		checkCollapsible *Collapsible
	}

	trueValue := true
	falseValue := false
	minusOne := -1
	cases := []testCase{
		{
			name:    "ButtonPressed",
			message: NewButtonPressed(button),
			handler: "on_button_pressed",
			bubble:  true,
			control: button,
		},
		{
			name:       "SwitchChanged",
			message:    NewSwitchChanged(switchWidget, true),
			handler:    "on_switch_changed",
			bubble:     true,
			control:    switchWidget,
			checkValue: &trueValue,
		},
		{
			name:       "ToggleButtonChanged",
			message:    NewToggleButtonChanged(toggleButton, false),
			handler:    "on_toggle_button_changed",
			bubble:     true,
			control:    nil,
			checkValue: &falseValue,
		},
		{
			name:          "CheckboxChanged",
			message:       NewCheckboxChanged(checkbox, true),
			handler:       "on_checkbox_changed",
			bubble:        true,
			control:       checkbox,
			checkValue:    &trueValue,
			checkCheckbox: checkbox,
		},
		{
			name:             "RadioButtonChanged",
			message:          NewRadioButtonChanged(radioButton, true),
			handler:          "on_radio_button_changed",
			bubble:           true,
			control:          radioButton,
			checkValue:       &trueValue,
			checkRadioButton: radioButton,
		},
		{
			name:          "RadioSetChanged",
			message:       NewRadioSetChanged(radioSet, nil),
			handler:       "on_radio_set_changed",
			bubble:        true,
			selectorMatch: []string{"pressed"},
			control:       radioSet,
			checkRadioSet: radioSet,
			checkIndex:    &minusOne,
		},
		{
			name:             "CollapsibleToggled",
			message:          NewCollapsibleToggled(collapsible),
			handler:          "on_collapsible_toggled",
			bubble:           true,
			control:          collapsible,
			checkCollapsible: collapsible,
		},
		{
			name:             "CollapsibleExpanded",
			message:          NewCollapsibleExpanded(collapsible),
			handler:          "on_collapsible_expanded",
			bubble:           true,
			control:          collapsible,
			checkCollapsible: collapsible,
		},
		{
			name:             "CollapsibleCollapsed",
			message:          NewCollapsibleCollapsed(collapsible),
			handler:          "on_collapsible_collapsed",
			bubble:           true,
			control:          collapsible,
			checkCollapsible: collapsible,
		},
		{
			name:    "CollapsibleTitleToggle",
			message: NewCollapsibleTitleToggle(),
			handler: "on_collapsible_title_toggle",
			bubble:  true,
			control: nil,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := test.message.HandlerName(); got != test.handler {
				t.Errorf("HandlerName = %q, want %q", got, test.handler)
			}
			if got := test.message.Bubble(); got != test.bubble {
				t.Errorf("Bubble = %v, want %v", got, test.bubble)
			}
			if got := test.message.AllowSelectorMatch(); !reflect.DeepEqual(got, test.selectorMatch) {
				t.Errorf("AllowSelectorMatch = %v, want %v", got, test.selectorMatch)
			}
			if got := test.message.Control(); got != test.control {
				t.Errorf("Control = %v, want %v", got, test.control)
			}
			if meta := MessageMetaFor(test.message); meta.HandlerName != test.handler || meta.Bubble != test.bubble {
				t.Errorf("MessageMetaFor = %+v, want handler %q bubble %v", meta, test.handler, test.bubble)
			}
			switch message := test.message.(type) {
			case *SwitchChanged:
				if message.Switch != switchWidget {
					t.Errorf("SwitchChanged.Switch = %v", message.Switch)
				}
				if test.checkValue != nil && message.Value != *test.checkValue {
					t.Errorf("SwitchChanged.Value = %v, want %v", message.Value, *test.checkValue)
				}
			case *ToggleButtonChanged:
				if message.ToggleButton != toggleButton {
					t.Errorf("ToggleButtonChanged.ToggleButton = %v", message.ToggleButton)
				}
				if test.checkValue != nil && message.Value != *test.checkValue {
					t.Errorf("ToggleButtonChanged.Value = %v, want %v", message.Value, *test.checkValue)
				}
			case *CheckboxChanged:
				if message.ToggleButton != &checkbox.ToggleButton {
					t.Errorf("CheckboxChanged.ToggleButton = %v", message.ToggleButton)
				}
				if test.checkValue != nil && message.Value != *test.checkValue {
					t.Errorf("CheckboxChanged.Value = %v, want %v", message.Value, *test.checkValue)
				}
				if message.Checkbox() != test.checkCheckbox {
					t.Errorf("CheckboxChanged.Checkbox() = %v, want %v", message.Checkbox(), test.checkCheckbox)
				}
			case *RadioButtonChanged:
				if message.ToggleButton != &radioButton.ToggleButton {
					t.Errorf("RadioButtonChanged.ToggleButton = %v", message.ToggleButton)
				}
				if test.checkValue != nil && message.Value != *test.checkValue {
					t.Errorf("RadioButtonChanged.Value = %v, want %v", message.Value, *test.checkValue)
				}
				if message.RadioButton() != test.checkRadioButton {
					t.Errorf("RadioButtonChanged.RadioButton() = %v, want %v", message.RadioButton(), test.checkRadioButton)
				}
			case *RadioSetChanged:
				if message.RadioSet != test.checkRadioSet {
					t.Errorf("RadioSetChanged.RadioSet = %v, want %v", message.RadioSet, test.checkRadioSet)
				}
				if message.Pressed != test.checkPressed {
					t.Errorf("RadioSetChanged.Pressed = %v, want %v", message.Pressed, test.checkPressed)
				}
				if test.checkIndex != nil && message.Index != *test.checkIndex {
					t.Errorf("RadioSetChanged.Index = %d, want %d", message.Index, *test.checkIndex)
				}
			case *CollapsibleExpanded:
				if message.Collapsible != test.checkCollapsible {
					t.Errorf("CollapsibleExpanded.Collapsible = %v, want %v", message.Collapsible, test.checkCollapsible)
				}
			case *CollapsibleCollapsed:
				if message.Collapsible != test.checkCollapsible {
					t.Errorf("CollapsibleCollapsed.Collapsible = %v, want %v", message.Collapsible, test.checkCollapsible)
				}
			case *CollapsibleToggled:
				if message.Collapsible != test.checkCollapsible {
					t.Errorf("CollapsibleToggled.Collapsible = %v, want %v", message.Collapsible, test.checkCollapsible)
				}
			}
		})
	}

	// Nil-safe accessors on the subclass messages.
	var nilCheckbox *CheckboxChanged
	if nilCheckbox.Checkbox() != nil || nilCheckbox.Control() != nil {
		t.Errorf("nil CheckboxChanged accessors should return nil")
	}
	var nilRadioButton *RadioButtonChanged
	if nilRadioButton.RadioButton() != nil || nilRadioButton.Control() != nil {
		t.Errorf("nil RadioButtonChanged accessors should return nil")
	}
	if message := NewCheckboxChanged(nil, false); message.Checkbox() != nil || message.Control() != nil || message.ToggleButton != nil {
		t.Errorf("NewCheckboxChanged(nil) = %+v", message)
	}
	if message := NewRadioButtonChanged(nil, false); message.RadioButton() != nil || message.Control() != nil || message.ToggleButton != nil {
		t.Errorf("NewRadioButtonChanged(nil) = %+v", message)
	}
	if message := NewRadioSetChanged(nil, nil); message.RadioSet != nil || message.Control() != nil || message.Index != -1 {
		t.Errorf("NewRadioSetChanged(nil) = %+v", message)
	}
	if message := NewButtonPressed(nil); message.Button != nil || message.Control() != nil {
		t.Errorf("NewButtonPressed(nil) = %+v", message)
	}
	if message := NewSwitchChanged(nil, false); message.Switch != nil || message.Control() != nil {
		t.Errorf("NewSwitchChanged(nil) = %+v", message)
	}
	if message := NewCollapsibleToggled(nil); message.Collapsible != nil || message.Control() != nil {
		t.Errorf("NewCollapsibleToggled(nil) = %+v", message)
	}
	if message := NewCollapsibleExpanded(nil); message.Collapsible != nil || message.Control() != nil {
		t.Errorf("NewCollapsibleExpanded(nil) = %+v", message)
	}
	if message := NewCollapsibleCollapsed(nil); message.Collapsible != nil || message.Control() != nil {
		t.Errorf("NewCollapsibleCollapsed(nil) = %+v", message)
	}
	var nilButton *ButtonPressed
	var nilSwitch *SwitchChanged
	var nilRadioSet *RadioSetChanged
	var nilCollapsible *CollapsibleToggled
	if nilButton.Control() != nil || nilSwitch.Control() != nil || nilRadioSet.Control() != nil || nilCollapsible.Control() != nil {
		t.Errorf("nil message receivers should return nil Control()")
	}
}

// ---------------------------------------------------------------------------
// Button
// ---------------------------------------------------------------------------

func TestControlsButtonProperties(t *testing.T) {
	type testCase struct {
		name          string
		options       []any
		wantLabel     string
		wantVariant   string
		wantFlat      bool
		wantCompact   bool
		wantHasAction bool
		wantAction    string
		wantClasses   []string
		wantID        string
		wantTooltip   any
	}

	fullOptions := []any{WithButtonVariant("primary"), WithButtonFlat(true), WithButtonCompact(true)}
	cases := []testCase{
		{name: "default", options: []any{"Hello"}, wantLabel: "Hello", wantVariant: "default", wantClasses: []string{"-style-default"}},
		{name: "primary", options: []any{"Hello", WithButtonVariant("primary")}, wantLabel: "Hello", wantVariant: "primary", wantClasses: []string{"-primary", "-style-default"}},
		{name: "flat", options: []any{"Hello", WithButtonFlat(true)}, wantLabel: "Hello", wantVariant: "default", wantFlat: true, wantClasses: []string{"-style-flat"}},
		{name: "compact", options: []any{"Hello", WithButtonCompact(true)}, wantLabel: "Hello", wantVariant: "default", wantCompact: true, wantClasses: []string{"-style-default", "-textual-compact"}},
		{name: "primary_flat_compact", options: []any{"Hello", fullOptions[0], fullOptions[1], fullOptions[2]}, wantLabel: "Hello", wantVariant: "primary", wantFlat: true, wantCompact: true, wantClasses: []string{"-primary", "-style-flat", "-textual-compact"}},
		{name: "success", options: []any{"Success", WithButtonVariant(ButtonVariantSuccess)}, wantLabel: "Success", wantVariant: ButtonVariantSuccess, wantClasses: []string{"-style-default", "-success"}},
		{name: "warning", options: []any{"Warning", WithButtonVariant(ButtonVariantWarning)}, wantLabel: "Warning", wantVariant: ButtonVariantWarning, wantClasses: []string{"-style-default", "-warning"}},
		{name: "error", options: []any{"Error", WithButtonVariant(ButtonVariantError)}, wantLabel: "Error", wantVariant: ButtonVariantError, wantClasses: []string{"-error", "-style-default"}},
		{name: "nil_label_with_id_classes", options: []any{nil, WithID("theid"), WithClasses("foo")}, wantLabel: "Button#theid.foo", wantVariant: "default", wantClasses: []string{"-style-default", "foo"}, wantID: "theid"},
		{name: "nil_label_with_id", options: []any{nil, WithID("theid")}, wantLabel: "Button#theid", wantVariant: "default", wantClasses: []string{"-style-default"}, wantID: "theid"},
		{name: "nil_label", options: []any{nil}, wantLabel: "Button", wantVariant: "default", wantClasses: []string{"-style-default"}},
		{name: "markup", options: []any{"[italic red]Focused[/] Button"}, wantLabel: "Focused Button", wantVariant: "default", wantClasses: []string{"-style-default"}},
		{name: "empty", options: []any{""}, wantLabel: "", wantVariant: "default", wantClasses: []string{"-style-default"}},
		{name: "tooltip", options: []any{"Tip", WithButtonTooltip("tip")}, wantLabel: "Tip", wantVariant: "default", wantClasses: []string{"-style-default"}, wantTooltip: "tip"},
		{name: "action", options: []any{"Act", WithButtonAction("app.custom")}, wantLabel: "Act", wantVariant: "default", wantHasAction: true, wantAction: "app.custom", wantClasses: []string{"-style-default"}},
		{name: "empty_action", options: []any{"Act", WithButtonAction("")}, wantLabel: "Act", wantVariant: "default", wantHasAction: true, wantAction: "", wantClasses: []string{"-style-default"}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			button := NewButton(test.options[0], test.options[1:]...)
			if got := button.Label().Plain(); got != test.wantLabel {
				t.Errorf("Label().Plain() = %q, want %q", got, test.wantLabel)
			}
			if got := button.Variant(); got != test.wantVariant {
				t.Errorf("Variant() = %q, want %q", got, test.wantVariant)
			}
			if got := button.Flat(); got != test.wantFlat {
				t.Errorf("Flat() = %v, want %v", got, test.wantFlat)
			}
			if got := button.Compact(); got != test.wantCompact {
				t.Errorf("Compact() = %v, want %v", got, test.wantCompact)
			}
			if got := button.HasAction(); got != test.wantHasAction {
				t.Errorf("HasAction() = %v, want %v", got, test.wantHasAction)
			}
			if button.Action != test.wantAction {
				t.Errorf("Action = %q, want %q", button.Action, test.wantAction)
			}
			if got := wcClassList(&button.Widget); !reflect.DeepEqual(got, test.wantClasses) {
				t.Errorf("classes = %v, want %v", got, test.wantClasses)
			}
			if got := button.ID(); got != test.wantID {
				t.Errorf("ID = %q, want %q", got, test.wantID)
			}
			if !reflect.DeepEqual(button.Tooltip(), test.wantTooltip) {
				t.Errorf("Tooltip = %v, want %v", button.Tooltip(), test.wantTooltip)
			}
			if button.ActiveEffectDuration != 0.2 {
				t.Errorf("ActiveEffectDuration = %v, want 0.2", button.ActiveEffectDuration)
			}
			if button.LabelReactive() == nil || button.VariantReactive() == nil || button.FlatReactive() == nil || button.CompactReactive() == nil {
				t.Errorf("reactive properties must not be nil")
			}
			if button.Render() != button.Label() {
				t.Errorf("Render() should return the label")
			}
			sentinel := &struct{ value int }{value: 42}
			if got := button.PostRender(sentinel, richstyle.Style{}); got != sentinel {
				t.Errorf("PostRender() = %v, want sentinel", got)
			}
		})
	}

	t.Run("factories", func(t *testing.T) {
		if got := NewButtonSuccess("S").Variant(); got != ButtonVariantSuccess {
			t.Errorf("NewButtonSuccess variant = %q", got)
		}
		if got := NewButtonWarning("W", WithButtonFlat(true)).Variant(); got != ButtonVariantWarning {
			t.Errorf("NewButtonWarning variant = %q", got)
		}
		if !NewButtonWarning("W", WithButtonFlat(true)).Flat() {
			t.Errorf("NewButtonWarning did not preserve flat option")
		}
		if got := NewButtonError("E").Variant(); got != ButtonVariantError {
			t.Errorf("NewButtonError variant = %q", got)
		}
	})
}

func TestControlsButtonValidationAndReactiveSetters(t *testing.T) {
	assertPanic := func(name string, fn func()) any {
		t.Helper()
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			fn()
		}()
		if recovered == nil {
			t.Fatalf("%s did not panic", name)
		}
		return recovered
	}

	recovered := assertPanic("invalid constructor variant", func() {
		_ = NewButton("Bad", WithButtonVariant("invalid"))
	})
	invalid, ok := recovered.(*InvalidButtonVariant)
	if !ok {
		t.Fatalf("constructor panic = %T, want *InvalidButtonVariant", recovered)
	}
	if got, want := invalid.Error(), buttonVariantsMessage; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if got := NewInvalidButtonVariant("").Error(); got != "" {
		t.Errorf("empty InvalidButtonVariant.Error() = %q", got)
	}
	if recovered := assertPanic("invalid constructor label", func() {
		_ = NewButton(123)
	}); recovered == nil {
		t.Errorf("invalid label did not panic")
	}

	button := NewButton("Original")
	if err := button.SetVariant("invalid"); err == nil {
		t.Fatalf("SetVariant(invalid) returned nil")
	} else if _, ok := errors.AsType[*InvalidButtonVariant](err); !ok {
		t.Errorf("SetVariant error = %T, want *InvalidButtonVariant", err)
	}
	validateRecovered := assertPanic("ValidateVariant invalid", func() {
		button.ValidateVariant("invalid")
	})
	if _, ok := validateRecovered.(*InvalidButtonVariant); !ok {
		t.Errorf("ValidateVariant panic = %T, want *InvalidButtonVariant", validateRecovered)
	}
	if got := button.ValidateVariant("primary"); got != "primary" {
		t.Errorf("ValidateVariant(primary) = %q", got)
	}
	if got := button.ValidateLabel("[bold]Markup[/]"); got.Plain() != "Markup" {
		t.Errorf("ValidateLabel plain = %q", got.Plain())
	}
	if recovered := assertPanic("ValidateLabel(nil)", func() {
		button.ValidateLabel(nil)
	}); recovered == nil {
		t.Errorf("ValidateLabel(nil) did not panic")
	}

	if err := button.SetVariant("primary"); err != nil {
		t.Fatalf("SetVariant(primary): %v", err)
	}
	if button.Variant() != "primary" || !button.HasClass("-primary") {
		t.Errorf("after SetVariant: variant=%q classes=%v", button.Variant(), wcClassList(&button.Widget))
	}
	if err := button.SetVariant("default"); err != nil {
		t.Fatalf("SetVariant(default): %v", err)
	}
	if button.HasClass("-primary") {
		t.Errorf("old variant class not removed: %v", wcClassList(&button.Widget))
	}

	if err := button.SetFlat(true); err != nil {
		t.Fatalf("SetFlat(true): %v", err)
	}
	if !button.Flat() || !button.HasClass("-style-flat") || button.HasClass("-style-default") {
		t.Errorf("after SetFlat(true): flat=%v classes=%v", button.Flat(), wcClassList(&button.Widget))
	}
	if err := button.SetFlat(false); err != nil {
		t.Fatalf("SetFlat(false): %v", err)
	}
	if button.Flat() || !button.HasClass("-style-default") || button.HasClass("-style-flat") {
		t.Errorf("after SetFlat(false): flat=%v classes=%v", button.Flat(), wcClassList(&button.Widget))
	}

	if err := button.SetCompact(true); err != nil {
		t.Fatalf("SetCompact(true): %v", err)
	}
	if !button.Compact() || !button.HasClass("-textual-compact") {
		t.Errorf("after SetCompact(true): compact=%v classes=%v", button.Compact(), wcClassList(&button.Widget))
	}
	if err := button.SetCompact(false); err != nil {
		t.Fatalf("SetCompact(false): %v", err)
	}
	if button.Compact() || button.HasClass("-textual-compact") {
		t.Errorf("after SetCompact(false): compact=%v classes=%v", button.Compact(), wcClassList(&button.Widget))
	}

	if err := button.SetLabel("[italic]Updated[/]"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}
	if got := button.Label().Plain(); got != "Updated" {
		t.Errorf("Label after SetLabel = %q", got)
	}
	// SetLabel is idempotent for equal content.
	if err := button.SetLabel("Updated"); err != nil {
		t.Fatalf("SetLabel equal: %v", err)
	}
	if err := button.SetLabel(nil); err == nil {
		t.Errorf("SetLabel(nil) returned nil error")
	}
	if got := button.Label().Plain(); got != "Updated" {
		t.Errorf("Label after failed SetLabel(nil) = %q", got)
	}
}

func TestControlsButtonContentWidth(t *testing.T) {
	cases := []struct {
		name  string
		label any
		want  int
	}{
		{"hello", "Hello", 7},
		{"empty", "", 2},
		{"nil_label", nil, 8}, // "Button" width 6 + padding 2
		{"single_line", "a\nlonger", 8},
		{"multi_line", "Button\nwith\nmulti-line\nlabel", 12},
		{"wide_characters", "你好", 6},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			button := NewButton(test.label)
			if got := button.GetContentWidth(txgeom.Size{}, txgeom.Size{}); got != test.want {
				t.Errorf("GetContentWidth() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestControlsButtonBehavior(t *testing.T) {
	t.Run("active_effect_reclick_and_action_press", func(t *testing.T) {
		button := NewButton("Press me", WithID("b"))
		app := wcNewApp(button)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			button.ActiveEffectDuration = 0.4
			wcPress(t, pilot, "enter")
			wcPause(t, pilot)
			if got, want := app.buttonEv, []string{"pressed:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("ButtonPressed events = %v, want %v", got, want)
			}
			if !button.HasClass("-active") {
				t.Errorf("missing -active after press")
			}
			if len(app.clickEv) != 0 {
				t.Errorf("unexpected click event: %v", app.clickEv)
			}

			// Clicking while the active effect is playing does not press again.
			wcClick(t, pilot, reflect.TypeOf(&Button{}))
			wcPause(t, pilot)
			if len(app.buttonEv) != 1 {
				t.Errorf("click during active effect pressed again: %v", app.buttonEv)
			}
			if len(app.clickEv) != 0 {
				t.Errorf("click bubbled from Button: %v", app.clickEv)
			}

			time.Sleep(450 * time.Millisecond)
			if err := pilot.Pause(0.05); err != nil {
				return err
			}
			if button.HasClass("-active") {
				t.Errorf("-active was not removed after the active effect duration")
			}

			wcClick(t, pilot, reflect.TypeOf(&Button{}))
			wcPause(t, pilot)
			if got, want := app.buttonEv, []string{"pressed:1", "pressed:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("ButtonPressed after timer = %v, want %v", got, want)
			}

			time.Sleep(450 * time.Millisecond)
			if err := pilot.Pause(0.05); err != nil {
				return err
			}
			if button.HasClass("-active") {
				t.Errorf("-active was not removed after the second active effect")
			}

			// With zero duration ActionPress can be called repeatedly.
			button.ActiveEffectDuration = 0
			button.ActionPress()
			wcPause(t, pilot)
			button.ActionPress()
			wcPause(t, pilot)
			if len(app.buttonEv) != 4 {
				t.Errorf("ActionPress did not press twice: %v", app.buttonEv)
			}
			if button.HasClass("-active") {
				t.Errorf("zero-duration press added -active")
			}
			return nil
		})
	})

	t.Run("disabled_and_hidden", func(t *testing.T) {
		button := NewButton("Disabled", WithDisabled(true))
		app := wcNewApp(button)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			button.Press()
			wcClick(t, pilot, reflect.TypeOf(&Button{}))
			wcPress(t, pilot, "enter")
			wcPause(t, pilot)
			if len(app.buttonEv) != 0 {
				t.Errorf("disabled button pressed: %v", app.buttonEv)
			}

			if err := button.SetDisabled(false); err != nil {
				return err
			}
			wcPause(t, pilot)
			button.SetDisplay(false)
			wcPause(t, pilot)
			button.Press()
			wcPause(t, pilot)
			if len(app.buttonEv) != 0 {
				t.Errorf("hidden button pressed: %v", app.buttonEv)
			}

			button.SetDisplay(true)
			wcPause(t, pilot)
			button.ActionPress()
			wcPause(t, pilot)
			if len(app.buttonEv) != 1 {
				t.Errorf("visible enabled button did not press: %v", app.buttonEv)
			}
			return nil
		})
	})

	t.Run("button_action", func(t *testing.T) {
		button := NewButton("Act", WithButtonAction("app.custom"))
		app := wcNewApp(button)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			wcPress(t, pilot, "enter")
			wcPause(t, pilot)
			if len(app.buttonEv) != 0 {
				t.Errorf("unexpected ButtonPressed: %v", app.buttonEv)
			}
			if got, want := app.actionEv, []string{"custom"}; !reflect.DeepEqual(got, want) {
				t.Errorf("action events = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("loading_suppresses_clicks", func(t *testing.T) {
		button := NewButton("Load", WithButtonAction("app.custom"))
		app := wcNewApp(button)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			wcClick(t, pilot, reflect.TypeOf(&Button{}))
			wcPause(t, pilot)
			if len(app.actionEv) != 1 {
				t.Errorf("first click actions = %v", app.actionEv)
			}
			if err := button.SetLoading(true); err != nil {
				return err
			}
			wcPause(t, pilot)
			if !button.Loading() {
				t.Errorf("Loading() = false after SetLoading(true)")
			}
			wcClick(t, pilot, reflect.TypeOf(&Button{}))
			wcPause(t, pilot)
			if len(app.actionEv) != 1 {
				t.Errorf("click while loading triggered action: %v", app.actionEv)
			}
			if err := button.SetLoading(false); err != nil {
				return err
			}
			wcPause(t, pilot)
			wcClick(t, pilot, reflect.TypeOf(&Button{}))
			wcPause(t, pilot)
			if len(app.actionEv) != 2 {
				t.Errorf("click after loading cleared actions = %v", app.actionEv)
			}
			return nil
		})
	})
}

// ---------------------------------------------------------------------------
// Switch
// ---------------------------------------------------------------------------

func TestControlsSwitchProperties(t *testing.T) {
	cases := []struct {
		name        string
		options     []any
		wantValue   bool
		wantSlider  float64
		wantOn      bool
		wantTooltip any
	}{
		{"default", nil, false, 0, false, nil},
		{"bool_true", []any{true, WithSwitchAnimate(false)}, true, 1, true, nil},
		{"option_value", []any{WithSwitchValue(true)}, true, 1, true, nil},
		{"tooltip", []any{WithSwitchTooltip("tip")}, false, 0, false, "tip"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			switchWidget := NewSwitch(test.options...)
			if got := switchWidget.Value(); got != test.wantValue {
				t.Errorf("Value() = %v, want %v", got, test.wantValue)
			}
			if got := switchWidget.SliderPosition(); got != test.wantSlider {
				t.Errorf("SliderPosition() = %v, want %v", got, test.wantSlider)
			}
			if got := switchWidget.GetSliderPosition(); got != test.wantSlider {
				t.Errorf("GetSliderPosition() = %v, want %v", got, test.wantSlider)
			}
			if got := switchWidget.HasClass("-on"); got != test.wantOn {
				t.Errorf("HasClass(-on) = %v, want %v", got, test.wantOn)
			}
			if got := switchWidget.ValueReactive(); got == nil || got.Get() != test.wantValue {
				t.Errorf("ValueReactive() = %v", got)
			}
			if got := switchWidget.SliderPositionReactive(); got == nil || got.Get() != test.wantSlider {
				t.Errorf("SliderPositionReactive() = %v", got)
			}
			if !reflect.DeepEqual(switchWidget.Tooltip(), test.wantTooltip) {
				t.Errorf("Tooltip() = %v, want %v", switchWidget.Tooltip(), test.wantTooltip)
			}
			if got := switchWidget.GetContentWidth(txgeom.Size{}, txgeom.Size{}); got != 4 {
				t.Errorf("GetContentWidth() = %d, want 4", got)
			}
			if got := switchWidget.GetContentHeight(txgeom.Size{}, txgeom.Size{}, 0); got != 1 {
				t.Errorf("GetContentHeight() = %d, want 1", got)
			}
		})
	}
	t.Run("widget_options_and_nil", func(t *testing.T) {
		switchWidget := NewSwitch(nil, WithID("sw"), WithClasses("extra"), WithDisabled(true), WithSwitchAnimate(false))
		if switchWidget.ID() != "sw" || !switchWidget.HasClass("extra") || !switchWidget.Disabled() {
			t.Errorf("widget options not applied: id=%q classes=%v disabled=%v", switchWidget.ID(), wcClassList(&switchWidget.Widget), switchWidget.Disabled())
		}
		if got := NewSwitch(nil); got.Value() || got.SliderPosition() != 0 {
			t.Errorf("NewSwitch(nil) = value %v position %v", got.Value(), got.SliderPosition())
		}
	})
}

type wcAnimatorProvider struct {
	animator *Animator
}

func (p *wcAnimatorProvider) Animator() *Animator { return p.animator }

func TestControlsSwitchAnimationHelpers(t *testing.T) {
	if got := controlsAppAnimator(nil); got != nil {
		t.Errorf("controlsAppAnimator(nil) = %v, want nil", got)
	}
	var typedNil *wcApp
	if got := controlsAppAnimator(typedNil); got != nil {
		t.Errorf("controlsAppAnimator(typed nil) = %v, want nil", got)
	}
	emptyApp := &App{}
	if got := controlsAppAnimator(emptyApp); got != emptyApp.animator {
		t.Errorf("controlsAppAnimator(*App) = %v, want %v", got, emptyApp.animator)
	}
	holder := &struct{ App *App }{App: &App{}}
	if got := controlsAppAnimator(holder); got != holder.App.animator {
		t.Errorf("controlsAppAnimator(pointer holder) = %v, want %v", got, holder.App.animator)
	}
	providerAnimator := &Animator{}
	provider := &wcAnimatorProvider{animator: providerAnimator}
	if got := controlsAppAnimator(provider); got != providerAnimator {
		t.Errorf("controlsAppAnimator(provider) = %v, want %v", got, providerAnimator)
	}
	if got := controlsAppAnimator(struct{}{}); got != nil {
		t.Errorf("controlsAppAnimator(struct{}) = %v, want nil", got)
	}
	controlsWidgetAnimate(nil, "_slider_position", 1.0)
	switchWidget := NewSwitch(WithSwitchAnimate(false))
	controlsWidgetAnimate(&switchWidget.Widget, "_slider_position", 1.0)
	if switchWidget.SliderPosition() != 0 {
		t.Errorf("appless animate changed slider position to %v", switchWidget.SliderPosition())
	}
}

func TestControlsSwitchBehavior(t *testing.T) {
	t.Run("click_does_not_bubble", func(t *testing.T) {
		switchWidget := NewSwitch(WithSwitchAnimate(false))
		app := wcNewApp(switchWidget)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			wcClick(t, pilot, reflect.TypeOf(&Switch{}))
			wcPause(t, pilot)
			if len(app.clickEv) != 0 {
				t.Errorf("app received click: %v", app.clickEv)
			}
			if !switchWidget.Value() || !switchWidget.HasClass("-on") || switchWidget.SliderPosition() != 1 {
				t.Errorf("after click value=%v on=%v pos=%v", switchWidget.Value(), switchWidget.HasClass("-on"), switchWidget.SliderPosition())
			}
			if got, want := app.switchEv, []string{"1:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("SwitchChanged = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("keyboard_and_toggle", func(t *testing.T) {
		switchWidget := NewSwitch(WithSwitchAnimate(false))
		app := wcNewApp(switchWidget)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			wcPress(t, pilot, "space")
			wcPause(t, pilot)
			if !switchWidget.Value() || !switchWidget.HasClass("-on") || switchWidget.SliderPosition() != 1 {
				t.Errorf("off->on value=%v on=%v pos=%v", switchWidget.Value(), switchWidget.HasClass("-on"), switchWidget.SliderPosition())
			}
			wcPress(t, pilot, "enter")
			wcPause(t, pilot)
			if switchWidget.Value() || switchWidget.HasClass("-on") || switchWidget.SliderPosition() != 0 {
				t.Errorf("on->off value=%v on=%v pos=%v", switchWidget.Value(), switchWidget.HasClass("-on"), switchWidget.SliderPosition())
			}
			if got, want := app.switchEv, []string{"1:1", "0:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("SwitchChanged = %v, want %v", got, want)
			}

			if got := switchWidget.Toggle(); got != switchWidget {
				t.Errorf("Toggle() did not return the widget")
			}
			wcPause(t, pilot)
			if !switchWidget.Value() {
				t.Errorf("Toggle() did not change value")
			}
			switchWidget.ActionToggleSwitch()
			wcPause(t, pilot)
			if switchWidget.Value() {
				t.Errorf("ActionToggleSwitch() did not change value")
			}
			if got, want := app.switchEv, []string{"1:1", "0:1", "1:1", "0:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("SwitchChanged = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("initial_on_does_not_emit_changed", func(t *testing.T) {
		switchWidget := NewSwitch(true, WithSwitchAnimate(false))
		app := wcNewApp(switchWidget)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if !switchWidget.Value() || !switchWidget.HasClass("-on") || switchWidget.SliderPosition() != 1 {
				t.Errorf("initial on value=%v on=%v pos=%v", switchWidget.Value(), switchWidget.HasClass("-on"), switchWidget.SliderPosition())
			}
			if len(app.switchEv) != 0 {
				t.Errorf("initial SwitchChanged events = %v", app.switchEv)
			}
			if err := switchWidget.SetValue(false); err != nil {
				return err
			}
			wcPause(t, pilot)
			if got, want := app.switchEv, []string{"0:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("SwitchChanged after SetValue = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("animated", func(t *testing.T) {
		switchWidget := NewSwitch()
		app := wcNewApp(switchWidget)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			wcPress(t, pilot, "space")
			if !switchWidget.Value() {
				t.Errorf("value was not immediately true")
			}
			if err := pilot.WaitForAnimation(); err != nil {
				return err
			}
			if switchWidget.SliderPosition() != 1 {
				t.Errorf("slider position after animation = %v", switchWidget.SliderPosition())
			}
			if !switchWidget.HasClass("-on") {
				t.Errorf("missing -on after animation")
			}
			wcPause(t, pilot)
			if got, want := app.switchEv, []string{"1:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("SwitchChanged = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("slider_position_and_render", func(t *testing.T) {
		switchWidget := NewSwitch(WithSwitchAnimate(false))
		app := wcNewApp(switchWidget)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if _, ok := switchWidget.Render().(*ScrollBarRender); !ok {
				t.Errorf("Render() = %T, want *ScrollBarRender", switchWidget.Render())
			}
			if err := switchWidget.SetSliderPosition(0.5); err != nil {
				return err
			}
			wcPause(t, pilot)
			if switchWidget.SliderPosition() != 0.5 || switchWidget.HasClass("-on") {
				t.Errorf("position 0.5: pos=%v on=%v", switchWidget.SliderPosition(), switchWidget.HasClass("-on"))
			}
			if err := switchWidget.SetSliderPosition(1); err != nil {
				return err
			}
			wcPause(t, pilot)
			if switchWidget.SliderPosition() != 1 || !switchWidget.HasClass("-on") {
				t.Errorf("position 1: pos=%v on=%v", switchWidget.SliderPosition(), switchWidget.HasClass("-on"))
			}
			if len(app.switchEv) != 0 {
				t.Errorf("changing slider position emitted SwitchChanged: %v", app.switchEv)
			}
			return nil
		})
	})
}

// ---------------------------------------------------------------------------
// ToggleButton, Checkbox and RadioButton
// ---------------------------------------------------------------------------

func TestControlsToggleButtonProperties(t *testing.T) {
	type testCase struct {
		name        string
		newWidget   func() *ToggleButton
		wantLabel   string
		wantValue   bool
		wantCompact bool
		wantFirst   bool
		wantInner   string
		wantTooltip any
		wantClasses []string
	}

	cases := []testCase{
		{
			name:      "default",
			newWidget: func() *ToggleButton { return NewToggleButton("Toggle") },
			wantLabel: "Toggle",
			wantFirst: true,
			wantInner: "X",
		},
		{
			name: "options",
			newWidget: func() *ToggleButton {
				return NewToggleButton("Toggle", true, WithToggleButtonCompact(true), WithToggleButtonFirst(false), WithToggleButtonTooltip("tip"))
			},
			wantLabel:   "Toggle",
			wantValue:   true,
			wantCompact: true,
			wantFirst:   false,
			wantInner:   "X",
			wantTooltip: "tip",
			wantClasses: []string{"-on", "-textual-compact"},
		},
		{
			name:      "nil_label",
			newWidget: func() *ToggleButton { return NewToggleButton(nil) },
			wantLabel: "",
			wantFirst: true,
			wantInner: "X",
		},
		{
			name:      "markup_label",
			newWidget: func() *ToggleButton { return NewToggleButton("[bold]Bold[/]") },
			wantLabel: "Bold",
			wantFirst: true,
			wantInner: "X",
		},
		{
			name:      "trimmed_first_line",
			newWidget: func() *ToggleButton { return NewToggleButton("First   \nSecond") },
			wantLabel: "First",
			wantFirst: true,
			wantInner: "X",
		},
		{
			name:        "checkbox",
			newWidget:   func() *ToggleButton { return &NewCheckbox("Check", WithToggleButtonValue(true)).ToggleButton },
			wantLabel:   "Check",
			wantValue:   true,
			wantFirst:   true,
			wantInner:   "X",
			wantClasses: []string{"-on"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			widget := test.newWidget()
			if got := widget.Label().Plain(); got != test.wantLabel {
				t.Errorf("Label().Plain() = %q, want %q", got, test.wantLabel)
			}
			if got := widget.Value(); got != test.wantValue {
				t.Errorf("Value() = %v, want %v", got, test.wantValue)
			}
			if got := widget.Compact(); got != test.wantCompact {
				t.Errorf("Compact() = %v, want %v", got, test.wantCompact)
			}
			if got := widget.ButtonFirst(); got != test.wantFirst {
				t.Errorf("ButtonFirst() = %v, want %v", got, test.wantFirst)
			}
			if got := widget.ButtonLeft(); got != toggleButtonLeftSymbol {
				t.Errorf("ButtonLeft() = %q", got)
			}
			if got := widget.ButtonRight(); got != toggleButtonRightSymbol {
				t.Errorf("ButtonRight() = %q", got)
			}
			if got := widget.ButtonInner(); got != test.wantInner {
				t.Errorf("ButtonInner() = %q, want %q", got, test.wantInner)
			}
			if got := widget.GetContentHeight(txgeom.Size{}, txgeom.Size{}, 0); got != 1 {
				t.Errorf("GetContentHeight() = %d, want 1", got)
			}
			if got := wcClassList(&widget.Widget); !reflect.DeepEqual(got, test.wantClasses) {
				t.Errorf("classes = %v, want %v", got, test.wantClasses)
			}
			if !reflect.DeepEqual(widget.Tooltip(), test.wantTooltip) {
				t.Errorf("Tooltip() = %v, want %v", widget.Tooltip(), test.wantTooltip)
			}
			if widget.ValueReactive() == nil || widget.CompactReactive() == nil {
				t.Errorf("reactive properties must not be nil")
			}
		})
	}

	if got := NewRadioButton("Radio").ButtonInner(); got != RadioButtonInner {
		t.Errorf("RadioButton.ButtonInner = %q", got)
	}
	if got := NewCheckbox("Check").ButtonInner(); got != toggleButtonInnerSymbol {
		t.Errorf("Checkbox.ButtonInner = %q", got)
	}
}

func TestControlsToggleButtonBehavior(t *testing.T) {
	cases := []struct {
		name       string
		makeWidget func() any
		events     func(app *wcApp) []string
		wantValue  bool
		wantClass  bool
		wantEvents []string
	}{
		{
			name:       "toggle_button",
			makeWidget: func() any { return NewToggleButton("Toggle", WithID("tb")) },
			events:     func(app *wcApp) []string { return app.toggleEv },
			wantValue:  true,
			wantClass:  true,
			wantEvents: []string{"1:1"},
		},
		{
			name:       "checkbox",
			makeWidget: func() any { return NewCheckbox("Check", WithID("cb")) },
			events:     func(app *wcApp) []string { return app.checkboxEv },
			wantValue:  true,
			wantClass:  true,
			wantEvents: []string{"cb:1:1"},
		},
		{
			name:       "radio_button",
			makeWidget: func() any { return NewRadioButton("Radio", WithID("rb")) },
			events:     func(app *wcApp) []string { return app.radioEv },
			wantValue:  true,
			wantClass:  true,
			wantEvents: []string{"rb:1:1"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			widget := test.makeWidget()
			app := wcNewApp(widget)
			wcRunTest(t, app, func(pilot *Pilot) error {
				wcPause(t, pilot)
				wcPress(t, pilot, "space")
				wcPause(t, pilot)
				toggle := widget.(interface{ Value() bool })
				domWidget := widgetOf(widget)
				if got := toggle.Value(); got != test.wantValue {
					t.Errorf("value after space = %v, want %v", got, test.wantValue)
				}
				if got := domWidget.HasClass("-on"); got != test.wantClass {
					t.Errorf("-on after space = %v, want %v", got, test.wantClass)
				}
				if got := test.events(app); !reflect.DeepEqual(got, test.wantEvents) {
					t.Errorf("events = %v, want %v", got, test.wantEvents)
				}
				wcPress(t, pilot, "enter")
				wcPause(t, pilot)
				if toggle.Value() {
					t.Errorf("value after enter = true, want false")
				}
				if domWidget.HasClass("-on") {
					t.Errorf("-on after enter = true, want false")
				}
				second := test.events(app)
				if len(second) != 2 {
					t.Errorf("events after second toggle = %v", second)
				}
				return nil
			})
		})
	}

	t.Run("toggle_methods_and_labels", func(t *testing.T) {
		checkbox := NewCheckbox("Check", WithID("cb"))
		radio := NewRadioButton("Radio", WithID("rb"))
		app := wcNewApp(checkbox, radio)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if got := checkbox.Toggle(); got != checkbox {
				t.Errorf("Checkbox.Toggle did not return checkbox")
			}
			if got := radio.Toggle(); got != radio {
				t.Errorf("RadioButton.Toggle did not return radio button")
			}
			wcPause(t, pilot)
			if !checkbox.Value() || !radio.Value() {
				t.Errorf("Toggle values checkbox=%v radio=%v", checkbox.Value(), radio.Value())
			}
			if err := checkbox.SetLabel("[bold]After[/]"); err != nil {
				return err
			}
			if err := radio.SetLabel("After "); err != nil {
				return err
			}
			if got := checkbox.Label().Plain(); got != "After" {
				t.Errorf("checkbox label = %q", got)
			}
			if got := radio.Label().Plain(); got != "After" {
				t.Errorf("radio label = %q", got)
			}
			if err := checkbox.SetCompact(true); err != nil {
				return err
			}
			wcPause(t, pilot)
			if !checkbox.Compact() || !checkbox.HasClass("-textual-compact") {
				t.Errorf("checkbox compact=%v classes=%v", checkbox.Compact(), wcClassList(&checkbox.Widget))
			}
			if err := checkbox.SetCompact(false); err != nil {
				return err
			}
			wcPause(t, pilot)
			if checkbox.HasClass("-textual-compact") {
				t.Errorf("checkbox compact class not removed")
			}

			// Button geometry helpers are available once styled/mounted.
			width := checkbox.GetContentWidth(txgeom.Size{Width: 30, Height: 10}, txgeom.Size{Width: 30, Height: 10})
			if width <= 0 {
				t.Errorf("GetContentWidth() = %d", width)
			}
			if _, ok := checkbox.Render().(*Content); !ok {
				t.Errorf("Checkbox.Render() = %T, want *Content", checkbox.Render())
			}
			buttonContent := checkbox.Button()
			if !strings.Contains(buttonContent.Plain(), toggleButtonLeftSymbol+toggleButtonInnerSymbol+toggleButtonRightSymbol) {
				t.Errorf("Checkbox.Button() = %v", buttonContent)
			}
			return nil
		})
	})
}

func TestControlsToggleButtonSetLabel(t *testing.T) {
	tb := NewToggleButton("Before")
	if err := tb.SetLabel("[bold]After[/]"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}
	if got := tb.Label().Plain(); got != "After" {
		t.Errorf("Label after SetLabel = %q", got)
	}
	if err := tb.SetLabel(nil); err != nil {
		t.Fatalf("SetLabel(nil): %v", err)
	}
	if got := tb.Label().Plain(); got != "" {
		t.Errorf("Label after SetLabel(nil) = %q", got)
	}
	if err := tb.SetLabel("Trimmed   \nNext"); err != nil {
		t.Fatalf("SetLabel multiline: %v", err)
	}
	if got := tb.Label().Plain(); got != "Trimmed" {
		t.Errorf("Label after SetLabel multiline = %q", got)
	}
}

// ---------------------------------------------------------------------------
// RadioSet
// ---------------------------------------------------------------------------

func TestControlsRadioSetInitialization(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		rs := NewRadioSet(WithID("rs"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if rs.Selected() != nil || rs.PressedButton() != nil || rs.PressedIndex() != -1 {
				t.Errorf("empty RadioSet selected=%s pressed=%v index=%d", wcIntPtr(rs.Selected()), rs.PressedButton(), rs.PressedIndex())
			}
			wcPress(t, pilot, "up", "enter", "down")
			wcPause(t, pilot)
			if rs.Selected() != nil || rs.PressedButton() != nil || rs.PressedIndex() != -1 {
				t.Errorf("empty navigation selected=%s pressed=%v index=%d", wcIntPtr(rs.Selected()), rs.PressedButton(), rs.PressedIndex())
			}
			if len(app.radioSetEv) != 0 || len(app.radioEv) != 0 {
				t.Errorf("unexpected events radioSet=%v radio=%v", app.radioSetEv, app.radioEv)
			}
			return nil
		})
	})

	t.Run("strings_and_options", func(t *testing.T) {
		rs := NewRadioSet("A", "B", "C", WithID("rs"), WithClasses("extra"), WithRadioSetCompact(true), WithRadioSetTooltip("tip"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			children := rs.Children()
			if len(children) != 3 {
				t.Fatalf("children = %d, want 3", len(children))
			}
			for index, child := range children {
				button, ok := child.(*RadioButton)
				if !ok {
					t.Fatalf("child %d = %T, want *RadioButton", index, child)
				}
				wantLabel := []string{"A", "B", "C"}[index]
				if got := button.Label().Plain(); got != wantLabel {
					t.Errorf("child %d label = %q, want %q", index, got, wantLabel)
				}
				if button.CanFocus {
					t.Errorf("child %d CanFocus = true, want false", index)
				}
				if button.Value() {
					t.Errorf("child %d value = true, want false", index)
				}
			}
			if got := rs.Selected(); got == nil || *got != 0 {
				t.Errorf("Selected = %s, want 0", wcIntPtr(got))
			}
			if rs.PressedButton() != nil || rs.PressedIndex() != -1 {
				t.Errorf("PressedButton=%v PressedIndex=%d, want nil/-1", rs.PressedButton(), rs.PressedIndex())
			}
			first := children[0]
			if !widgetOf(first).HasClass("-selected") {
				t.Errorf("first button missing -selected")
			}
			for index, child := range children {
				if widgetOf(child).HasClass("-on") {
					t.Errorf("child %d unexpectedly has -on", index)
				}
			}
			if !rs.Compact() || !rs.HasClass("-textual-compact") {
				t.Errorf("compact=%v classes=%v", rs.Compact(), wcClassList(&rs.Widget))
			}
			if rs.ID() != "rs" || !rs.HasClass("extra") {
				t.Errorf("id=%q classes=%v", rs.ID(), wcClassList(&rs.Widget))
			}
			if got := rs.Tooltip(); got != "tip" {
				t.Errorf("Tooltip() = %v", got)
			}
			if rs.SelectedReactive() == nil || rs.CompactReactive() == nil {
				t.Errorf("RadioSet reactive accessors must not be nil")
			}
			if len(app.radioSetEv) != 0 || len(app.radioEv) != 0 {
				t.Errorf("unexpected initial events radioSet=%v radio=%v", app.radioSetEv, app.radioEv)
			}

			// Clearing and navigating backwards with no anchor selects the last
			// enabled button.
			rs.SetSelected(nil)
			wcPause(t, pilot)
			rs.ActionPreviousButton()
			wcPause(t, pilot)
			if got := rs.Selected(); got == nil || *got != 2 {
				t.Errorf("Selected after previous from nil = %s, want 2", wcIntPtr(got))
			}
			if !widgetOf(children[2]).HasClass("-selected") || widgetOf(children[0]).HasClass("-selected") {
				t.Errorf("selected classes incorrect: %v", wcClassList(widgetOf(children[2])))
			}

			if err := rs.SetCompact(false); err != nil {
				return err
			}
			wcPause(t, pilot)
			if rs.Compact() || rs.HasClass("-textual-compact") {
				t.Errorf("compact class not removed")
			}
			return nil
		})
	})

	t.Run("with_widget_options_and_nil", func(t *testing.T) {
		rs := NewRadioSet(nil, WithChildren(NewRadioButton("X", WithID("x")), NewRadioButton("Y", WithID("y"))), WithID("rs"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			children := rs.Children()
			if len(children) != 2 {
				t.Fatalf("children = %d, want 2", len(children))
			}
			if got := radioButtonOf(children[0]).Label().Plain(); got != "X" {
				t.Errorf("first child label = %q", got)
			}
			if got := radioButtonOf(children[1]).Label().Plain(); got != "Y" {
				t.Errorf("second child label = %q", got)
			}
			return nil
		})
	})

	t.Run("preselected", func(t *testing.T) {
		a := NewRadioButton("A", WithToggleButtonValue(true), WithID("a"))
		b := NewRadioButton("B", WithID("b"))
		c := NewRadioButton("C", WithID("c"))
		rs := NewRadioSet(a, b, c, WithID("rs"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if got := rs.Selected(); got == nil || *got != 0 {
				t.Errorf("Selected = %s, want 0", wcIntPtr(got))
			}
			if rs.PressedButton() != a || rs.PressedIndex() != 0 {
				t.Errorf("PressedButton=%v PressedIndex=%d", rs.PressedButton(), rs.PressedIndex())
			}
			if !a.Value() || b.Value() || c.Value() {
				t.Errorf("values = %v %v %v, want true false false", a.Value(), b.Value(), c.Value())
			}
			if !a.HasClass("-on") || !a.HasClass("-selected") || b.HasClass("-on") || c.HasClass("-on") {
				t.Errorf("classes a=%v b=%v c=%v", wcClassList(&a.Widget), wcClassList(&b.Widget), wcClassList(&c.Widget))
			}
			if len(app.radioSetEv) != 0 || len(app.radioEv) != 0 {
				t.Errorf("initial events radioSet=%v radio=%v", app.radioSetEv, app.radioEv)
			}
			return nil
		})
	})

	t.Run("multiple_on", func(t *testing.T) {
		buttons := make([]any, 0, 20)
		for n := 0; n < 20; n++ {
			buttons = append(buttons, NewRadioButton(fmt.Sprintf("%d", n), WithToggleButtonValue(true)))
		}
		rs := NewRadioSet(buttons...)
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			query, err := app.Query("RadioButton.-on")
			if err != nil {
				return err
			}
			if got := len(query.Nodes()); got != 1 {
				t.Errorf("RadioButton.-on count = %d, want 1", got)
			}
			if rs.PressedIndex() != 0 {
				t.Errorf("PressedIndex = %d, want 0", rs.PressedIndex())
			}
			if got := rs.PressedButton(); got == nil || got.Label().Plain() != "0" {
				t.Errorf("PressedButton = %v", got)
			}
			if len(app.radioSetEv) != 0 || len(app.radioEv) != 0 {
				t.Errorf("initial events radioSet=%v radio=%v", app.radioSetEv, app.radioEv)
			}
			return nil
		})
	})

	t.Run("all_disabled", func(t *testing.T) {
		rs := NewRadioSet(
			NewRadioButton("A", WithDisabled(true)),
			NewRadioButton("B", WithDisabled(true)),
		)
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if rs.Selected() != nil || rs.PressedButton() != nil || rs.PressedIndex() != -1 {
				t.Errorf("all-disabled selected=%s pressed=%v index=%d", wcIntPtr(rs.Selected()), rs.PressedButton(), rs.PressedIndex())
			}
			wcPress(t, pilot, "up", "down", "enter")
			wcPause(t, pilot)
			if rs.Selected() != nil || rs.PressedButton() != nil {
				t.Errorf("all-disabled navigation selected=%s pressed=%v", wcIntPtr(rs.Selected()), rs.PressedButton())
			}
			// With an explicit anchor and no enabled candidates, navigation keeps
			// the anchor (Python's find_next_enabled returns the anchor).
			anchor := 0
			if err := rs.SetSelected(&anchor); err != nil {
				return err
			}
			wcPause(t, pilot)
			rs.ActionNextButton()
			wcPause(t, pilot)
			if got := rs.Selected(); got == nil || *got != 0 {
				t.Errorf("all-disabled navigation with anchor = %s, want 0", wcIntPtr(got))
			}
			return nil
		})
	})
}

type wcRadioButtonWrapper struct {
	RadioButton
}

func TestControlsRadioSetHelpers(t *testing.T) {
	if got := radioButtonOf(nil); got != nil {
		t.Errorf("radioButtonOf(nil) = %v, want nil", got)
	}
	if got := radioButtonOf(NewStatic("not a radio button")); got != nil {
		t.Errorf("radioButtonOf(Static) = %v, want nil", got)
	}
	wrapper := &wcRadioButtonWrapper{}
	if got := radioButtonOf(wrapper); got != &wrapper.RadioButton {
		t.Errorf("radioButtonOf(wrapper) = %v, want %p", got, &wrapper.RadioButton)
	}
	if !radioSetCandidateDisabled(struct{ Disabled bool }{Disabled: true}) {
		t.Errorf("radioSetCandidateDisabled(Disabled=true) = false")
	}
	if radioSetCandidateDisabled(struct{ Disabled bool }{Disabled: false}) {
		t.Errorf("radioSetCandidateDisabled(Disabled=false) = true")
	}
	rs := NewRadioSet("A")
	rs.OnRadioButtonChanged(nil)
	rs.OnRadioButtonChanged(&RadioButtonChanged{})
	rs.OnRadioSetChanged(nil)
	radioSetSetButtonValue(nil, true, true)
}

func TestControlsRadioSetBehavior(t *testing.T) {
	t.Run("click_sets_focus_and_selects", func(t *testing.T) {
		one := NewRadioButton("One", WithID("one"))
		two := NewRadioButton("Two", WithID("two"))
		rs := NewRadioSet(one, two, WithID("rs"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			app.SetFocus(nil)
			wcPause(t, pilot)
			if app.Focused() != nil {
				t.Fatalf("focused after clear = %v", app.Focused())
			}
			wcClick(t, pilot, "#two")
			wcPause(t, pilot)
			if one.Value() || !two.Value() {
				t.Errorf("values one=%v two=%v", one.Value(), two.Value())
			}
			if rs.PressedIndex() != 1 || !widgetSame(rs.PressedButton(), two) {
				t.Errorf("pressed index=%d button=%v", rs.PressedIndex(), rs.PressedButton())
			}
			if !widgetSame(app.Focused(), rs) {
				t.Errorf("focused = %T, want RadioSet", app.Focused())
			}
			if !two.HasClass("-on") || !two.HasClass("-selected") || one.HasClass("-on") || one.HasClass("-selected") {
				t.Errorf("classes one=%v two=%v", wcClassList(&one.Widget), wcClassList(&two.Widget))
			}
			if got, want := app.radioSetEv, []string{"rs:1:0,1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("RadioSetChanged = %v, want %v", got, want)
			}
			if len(app.radioEv) != 0 {
				t.Errorf("RadioButtonChanged bubbled from RadioSet: %v", app.radioEv)
			}
			return nil
		})
	})

	t.Run("toggle_via_child", func(t *testing.T) {
		clickme := NewRadioButton(nil, WithID("clickme"))
		second := NewRadioButton(nil)
		third := NewRadioButton(nil, WithToggleButtonValue(true))
		rs := NewRadioSet(clickme, second, third, WithID("from_buttons"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if rs.PressedIndex() != 2 {
				t.Fatalf("initial PressedIndex = %d, want 2", rs.PressedIndex())
			}
			clickme.Toggle()
			wcPause(t, pilot)
			if rs.PressedIndex() != 0 || !widgetSame(rs.PressedButton(), clickme) {
				t.Errorf("after toggle pressed index=%d button=%v", rs.PressedIndex(), rs.PressedButton())
			}
			if !clickme.Value() || third.Value() {
				t.Errorf("values clickme=%v third=%v", clickme.Value(), third.Value())
			}
			if !clickme.HasClass("-on") || third.HasClass("-on") {
				t.Errorf("classes clickme=%v third=%v", wcClassList(&clickme.Widget), wcClassList(&third.Widget))
			}
			if got, want := app.radioSetEv, []string{"from_buttons:0:1,0,0"}; !reflect.DeepEqual(got, want) {
				t.Errorf("RadioSetChanged = %v, want %v", got, want)
			}
			if len(app.radioEv) != 0 {
				t.Errorf("RadioButtonChanged bubbled from RadioSet: %v", app.radioEv)
			}
			return nil
		})
	})

	t.Run("same_button_mash", func(t *testing.T) {
		one := NewRadioButton("One")
		two := NewRadioButton("Two")
		three := NewRadioButton("Three", WithToggleButtonValue(true))
		rs := NewRadioSet(one, two, three, WithID("rs"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if rs.PressedIndex() != 2 {
				t.Fatalf("initial PressedIndex = %d, want 2", rs.PressedIndex())
			}
			three.Toggle()
			wcPause(t, pilot)
			if !three.Value() {
				t.Errorf("same button toggle turned it off")
			}
			if rs.PressedIndex() != 2 || !widgetSame(rs.PressedButton(), three) {
				t.Errorf("pressed changed: index=%d button=%v", rs.PressedIndex(), rs.PressedButton())
			}
			if len(app.radioSetEv) != 0 {
				t.Errorf("same button mash emitted RadioSetChanged: %v", app.radioSetEv)
			}
			return nil
		})
	})

	t.Run("inner_navigation", func(t *testing.T) {
		clickme := NewRadioButton(nil, WithID("clickme"))
		second := NewRadioButton(nil)
		third := NewRadioButton(nil, WithToggleButtonValue(true))
		rs := NewRadioSet(clickme, second, third, WithID("from_buttons"))
		app := wcNewApp(rs)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			steps := []struct {
				key     string
				landing int
			}{
				{"down", 1}, {"up", 0}, {"right", 1}, {"left", 0}, {"up", 2}, {"down", 0},
			}
			for _, step := range steps {
				wcPress(t, pilot, step.key, "enter")
				wcPause(t, pilot)
				children := rs.Children()
				if !widgetSame(rs.PressedButton(), children[step.landing]) {
					t.Errorf("after %s: pressed_button=%v, want child %d", step.key, rs.PressedButton(), step.landing)
				}
				if got := rs.Selected(); got == nil || *got != step.landing {
					t.Errorf("after %s: selected=%s, want %d", step.key, wcIntPtr(got), step.landing)
				}
			}
			return nil
		})
	})

	t.Run("disabled_navigation", func(t *testing.T) {
		disabled := []bool{true, false, true, true, false, false, true, false, true}
		buttons := make([]any, len(disabled))
		for index, isDisabled := range disabled {
			buttons[index] = NewRadioButton(fmt.Sprintf("%d", index), WithDisabled(isDisabled))
		}
		rs := NewRadioSet(buttons...)
		app := wcNewApp(rs)
		var selected []string
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			pick := func() string {
				wcPause(t, pilot)
				return rs.PressedButton().Label().Plain()
			}
			wcPress(t, pilot, "enter")
			selected = append(selected, pick())
			for n := 0; n < 5; n++ {
				wcPress(t, pilot, "down", "enter")
				selected = append(selected, pick())
			}
			for n := 0; n < 5; n++ {
				wcPress(t, pilot, "up", "enter")
				selected = append(selected, pick())
			}
			return nil
		})
		want := []string{"1", "4", "5", "7", "1", "4", "1", "7", "5", "4", "1"}
		if !reflect.DeepEqual(selected, want) {
			t.Errorf("selected = %v, want %v", selected, want)
		}
	})

	t.Run("tab_breakout", func(t *testing.T) {
		rs := NewRadioSet("A", "B", WithID("rs"))
		button := NewButton("After", WithID("after"))
		app := wcNewApp(rs, button)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if !widgetSame(app.Focused(), rs) {
				t.Errorf("initial focus = %T, want RadioSet", app.Focused())
			}
			wcPress(t, pilot, "tab")
			wcPause(t, pilot)
			if !widgetSame(app.Focused(), button) {
				t.Errorf("after tab focus = %T, want Button", app.Focused())
			}
			wcPress(t, pilot, "shift+tab")
			wcPause(t, pilot)
			if !widgetSame(app.Focused(), rs) {
				t.Errorf("after shift+tab focus = %T, want RadioSet", app.Focused())
			}
			return nil
		})
	})
}

// ---------------------------------------------------------------------------
// Collapsible
// ---------------------------------------------------------------------------

func TestControlsCollapsibleTitleUnit(t *testing.T) {
	cases := []struct {
		name             string
		label            any
		options          []any
		wantLabel        string
		wantCollapsed    bool
		wantCollapsedSym string
		wantExpandedSym  string
		wantRendered     string
		wantID           string
	}{
		{
			name:             "default",
			label:            "Toggle",
			wantLabel:        "Toggle",
			wantCollapsed:    true,
			wantCollapsedSym: "▶",
			wantExpandedSym:  "▼",
			wantRendered:     "▶ Toggle",
		},
		{
			name:  "options",
			label: "Pilot",
			options: []any{
				WithCollapsibleTitleCollapsed(false),
				WithCollapsibleTitleCollapsedSymbol("+"),
				WithCollapsibleTitleExpandedSymbol("-"),
				WithID("title"),
			},
			wantLabel:        "Pilot",
			wantCollapsed:    false,
			wantCollapsedSym: "+",
			wantExpandedSym:  "-",
			wantRendered:     "- Pilot",
			wantID:           "title",
		},
		{
			name:             "nil_label",
			label:            nil,
			wantLabel:        "",
			wantCollapsed:    true,
			wantCollapsedSym: "▶",
			wantExpandedSym:  "▼",
			wantRendered:     "▶ ",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			title := NewCollapsibleTitle(test.label, test.options...)
			if got := title.Label().Plain(); got != test.wantLabel {
				t.Errorf("Label().Plain() = %q, want %q", got, test.wantLabel)
			}
			if got := title.ID(); got != test.wantID {
				t.Errorf("ID() = %q, want %q", got, test.wantID)
			}
			if got := title.Collapsed(); got != test.wantCollapsed {
				t.Errorf("Collapsed() = %v, want %v", got, test.wantCollapsed)
			}
			if title.CollapsedSymbol != test.wantCollapsedSym || title.ExpandedSymbol != test.wantExpandedSym {
				t.Errorf("symbols = %q/%q, want %q/%q", title.CollapsedSymbol, title.ExpandedSymbol, test.wantCollapsedSym, test.wantExpandedSym)
			}
			if got := title.BindingGroupTitle(); got != "Collapsible" {
				t.Errorf("BindingGroupTitle() = %q", got)
			}
			rendered, ok := title.Render().(*Content)
			if !ok {
				t.Fatalf("Render() = %T, want *Content", title.Render())
			}
			if got := rendered.Plain(); got != test.wantRendered {
				t.Errorf("Render().Plain() = %q, want %q", got, test.wantRendered)
			}
		})
	}

	title := NewCollapsibleTitle("Title")
	if err := title.SetCollapsed(false); err != nil {
		t.Fatalf("SetCollapsed: %v", err)
	}
	if title.Collapsed() {
		t.Errorf("SetCollapsed(false) did not update")
	}
	if rendered := title.Render().(*Content).Plain(); rendered != "▼ Title" {
		t.Errorf("rendered after expanding = %q", rendered)
	}
	if err := title.SetLabel("[italic]New[/]"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}
	if got := title.Label().Plain(); got != "New" {
		t.Errorf("Label after SetLabel = %q", got)
	}
	if rendered := title.Render().(*Content).Plain(); rendered != "▼ New" {
		t.Errorf("rendered after SetLabel = %q", rendered)
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		title.ValidateLabel(nil)
	}()
	if recovered == nil {
		t.Errorf("ValidateLabel(nil) did not panic")
	}
	if title.CollapsedReactive() == nil || title.LabelReactive() == nil {
		t.Errorf("reactive properties must not be nil")
	}
	if err := title.CollapsedReactive().Set(true); err != nil {
		t.Fatalf("CollapsedReactive.Set: %v", err)
	}
	if title.CollapsedReactive().Get() != true {
		t.Errorf("CollapsedReactive value not updated")
	}
}

func TestControlsCollapsibleUnit(t *testing.T) {
	collapsible := NewCollapsible(
		WithCollapsibleTitle("Pilot"),
		WithCollapsibleCollapsed(true),
	)
	if got := collapsible.TitleWidget().Label().Plain(); got != "Pilot" {
		t.Errorf("title label = %q", got)
	}
	if !collapsible.Collapsed() {
		t.Errorf("Collapsed() = false")
	}
	if collapsible.Title() != "Pilot" {
		t.Errorf("Title() = %q", collapsible.Title())
	}
	if collapsible.TitleReactive() == nil || collapsible.CollapsedReactive() == nil {
		t.Errorf("reactive properties must not be nil")
	}

	configured := NewCollapsible(
		WithCollapsibleTitle("Configured"),
		WithCollapsibleCollapsed(false),
		WithCollapsibleSymbols("[", "]"),
		WithCollapsibleChildren(NewStatic("A"), NewStatic("B")),
		WithID("col"),
		WithClasses("cls"),
		nil,
	)
	if got := configured.TitleWidget().CollapsedSymbol; got != "[" {
		t.Errorf("CollapsedSymbol = %q", got)
	}
	if got := configured.TitleWidget().ExpandedSymbol; got != "]" {
		t.Errorf("ExpandedSymbol = %q", got)
	}
	if configured.Collapsed() {
		t.Errorf("configured Collapsed() = true")
	}
	if configured.ID() != "col" || !configured.HasClass("cls") {
		t.Errorf("id=%q classes=%v", configured.ID(), wcClassList(&configured.Widget))
	}
	configured.ComposeAddChild(NewStatic("C"))
	if got := len(configured.contentsList); got != 3 {
		t.Errorf("contentsList length = %d, want 3", got)
	}

	withChildren := NewCollapsible(WithChildren(NewStatic("X")))
	if got := len(withChildren.contentsList); got != 1 {
		t.Errorf("WithChildren contentsList length = %d, want 1", got)
	}

	contents := NewContents(WithID("contents"))
	if got := contents.ID(); got != "contents" {
		t.Errorf("Contents ID = %q", got)
	}
	if got := contents.DOMCSSTypeName(); got != "Contents" {
		t.Errorf("Contents DOMCSSTypeName = %q", got)
	}
	if got := contents.DOMDefaultCSS(); got != collapsibleContentsDefaultCSS {
		t.Errorf("Contents DOMDefaultCSS mismatch")
	}
	var alias = contents
	if alias != contents {
		t.Errorf("CollapsibleContents alias mismatch")
	}
}

func TestControlsCollapsibleBehavior(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		collapsible := NewCollapsible(NewStatic("Some Contents"))
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			title := wcQueryOne(t, collapsible, reflect.TypeOf(&CollapsibleTitle{})).(*CollapsibleTitle)
			if got := title.Label().Plain(); got != "Toggle" {
				t.Errorf("title label = %q, want Toggle", got)
			}
			contents := wcQueryOne(t, collapsible, reflect.TypeOf(&Contents{})).(*Contents)
			if got := len(contents.Children()); got != 1 {
				t.Errorf("contents children = %d, want 1", got)
			}
			if contents.Display() {
				t.Errorf("collapsed contents Display() = true")
			}
			if !collapsible.HasClass("-collapsed") {
				t.Errorf("collapsible missing -collapsed")
			}
			if title.Render().(*Content).Plain() != "▶ Toggle" {
				t.Errorf("title rendered = %q", title.Render().(*Content).Plain())
			}
			return nil
		})
	})

	t.Run("empty", func(t *testing.T) {
		collapsible := NewCollapsible()
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			contents := wcQueryOne(t, collapsible, reflect.TypeOf(&Contents{})).(*Contents)
			if got := len(contents.Children()); got != 0 {
				t.Errorf("contents children = %d, want 0", got)
			}
			return nil
		})
	})

	t.Run("with_children_options", func(t *testing.T) {
		collapsible := NewCollapsible(WithCollapsibleChildren(NewStatic("A"), NewStatic("B")))
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			contents := wcQueryOne(t, collapsible, reflect.TypeOf(&Contents{})).(*Contents)
			if got := len(contents.Children()); got != 2 {
				t.Errorf("contents children = %d, want 2", got)
			}
			return nil
		})
	})

	t.Run("nested", func(t *testing.T) {
		inner := NewCollapsible(NewStatic("Inner"), WithID("inner"), WithCollapsibleCollapsed(false))
		outer := NewCollapsible(inner, WithID("outer"), WithCollapsibleCollapsed(false))
		app := wcNewApp(outer)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			outerWidget := wcQueryOne(t, app.Screen(), "#outer", reflect.TypeOf(&Collapsible{})).(*Collapsible)
			innerWidget := wcQueryOne(t, app.Screen(), "#inner", reflect.TypeOf(&Collapsible{})).(*Collapsible)
			if outerWidget != outer || innerWidget != inner {
				t.Errorf("nested lookup mismatch")
			}
			outer.SetCollapsed(true)
			wcPause(t, pilot)
			if !outer.Collapsed() {
				t.Errorf("outer not collapsed")
			}
			if inner.Collapsed() {
				t.Errorf("inner became collapsed with outer")
			}
			outerContents := wcQueryOne(t, outer, reflect.TypeOf(&Contents{})).(*Contents)
			foundInner := false
			for _, child := range outerContents.Children() {
				if widgetSame(child, inner) {
					foundInner = true
				}
			}
			if !foundInner {
				t.Errorf("inner collapsible is not a child of outer Contents")
			}
			return nil
		})
	})

	t.Run("expanded", func(t *testing.T) {
		collapsible := NewCollapsible(NewStatic("Some Contents"), WithCollapsibleCollapsed(false))
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			title := wcQueryOne(t, collapsible, reflect.TypeOf(&CollapsibleTitle{})).(*CollapsibleTitle)
			contents := wcQueryOne(t, collapsible, reflect.TypeOf(&Contents{})).(*Contents)
			if title.HasClass("-collapsed") {
				t.Errorf("title has -collapsed")
			}
			if contents.HasClass("-collapsed") {
				t.Errorf("contents has -collapsed")
			}
			if collapsible.HasClass("-collapsed") {
				t.Errorf("collapsible has -collapsed")
			}
			if !contents.Display() {
				t.Errorf("expanded contents Display() = false")
			}
			return nil
		})
	})

	t.Run("click_toggle_and_events", func(t *testing.T) {
		collapsible := NewCollapsible(WithCollapsibleCollapsed(false))
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if collapsible.Collapsed() {
				t.Fatalf("initially collapsed")
			}
			if got, want := app.expandEv, []string{"expanded:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("initial expand events = %v, want %v", got, want)
			}
			wcClick(t, pilot, reflect.TypeOf(&CollapsibleTitle{}))
			wcPause(t, pilot)
			if !collapsible.Collapsed() {
				t.Errorf("after click: not collapsed")
			}
			if got, want := app.collapseEv, []string{"collapsed:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("collapse events = %v, want %v", got, want)
			}
			wcClick(t, pilot, reflect.TypeOf(&CollapsibleTitle{}))
			wcPause(t, pilot)
			if collapsible.Collapsed() {
				t.Errorf("after second click: still collapsed")
			}
			if len(app.expandEv) != 2 || len(app.collapseEv) != 1 {
				t.Errorf("events expand=%v collapse=%v", app.expandEv, app.collapseEv)
			}
			if len(app.toggledEv) != 0 {
				t.Errorf("OnCollapsibleToggled unexpectedly handled Expanded/Collapsed: %v", app.toggledEv)
			}

			// Posting the base Toggled message dispatches its own handler.
			app.PostMessage(NewCollapsibleToggled(collapsible))
			wcPause(t, pilot)
			if got, want := app.toggledEv, []string{"toggled:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("toggled events = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("keyboard_toggle", func(t *testing.T) {
		collapsible := NewCollapsible()
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			title := collapsible.TitleWidget()
			title.Focus()
			wcPause(t, pilot)
			wcPress(t, pilot, "enter")
			wcPause(t, pilot)
			if collapsible.Collapsed() {
				t.Errorf("enter did not expand collapsible")
			}
			if got, want := app.expandEv, []string{"expanded:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("expand events = %v, want %v", got, want)
			}
			wcPress(t, pilot, "enter")
			wcPause(t, pilot)
			if !collapsible.Collapsed() {
				t.Errorf("second enter did not collapse collapsible")
			}
			if got, want := app.collapseEv, []string{"collapsed:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("collapse events = %v, want %v", got, want)
			}
			return nil
		})
	})

	t.Run("watcher_messages_and_state", func(t *testing.T) {
		collapsible := NewCollapsible(WithCollapsibleCollapsed(true))
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			title := collapsible.TitleWidget()
			contents := wcQueryOne(t, collapsible, reflect.TypeOf(&Contents{})).(*Contents)
			if contents.Display() {
				t.Errorf("collapsed contents Display() = true")
			}
			if err := collapsible.SetCollapsed(false); err != nil {
				return err
			}
			wcPause(t, pilot)
			if got, want := app.expandEv, []string{"expanded:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("expand events = %v, want %v", got, want)
			}
			if title.Collapsed() || title.HasClass("-collapsed") || collapsible.HasClass("-collapsed") {
				t.Errorf("expanded state wrong: title collapsed=%v title classes=%v collapsible classes=%v", title.Collapsed(), wcClassList(&title.Widget), wcClassList(&collapsible.Widget))
			}
			if !contents.Display() {
				t.Errorf("contents Display() = false after expansion")
			}
			if err := collapsible.SetCollapsed(true); err != nil {
				return err
			}
			wcPause(t, pilot)
			if got, want := app.collapseEv, []string{"collapsed:1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("collapse events = %v, want %v", got, want)
			}
			if !title.Collapsed() || !collapsible.HasClass("-collapsed") {
				t.Errorf("collapsed state wrong")
			}
			if contents.Display() {
				t.Errorf("contents Display() = true after collapse")
			}
			return nil
		})
	})

	t.Run("title_reactive", func(t *testing.T) {
		collapsible := NewCollapsible(WithCollapsibleTitle("Old title"))
		app := wcNewApp(collapsible)
		wcRunTest(t, app, func(pilot *Pilot) error {
			wcPause(t, pilot)
			if got := collapsible.TitleWidget().Label().Plain(); got != "Old title" {
				t.Errorf("old label = %q", got)
			}
			if err := collapsible.SetTitle("New title"); err != nil {
				return err
			}
			if got := collapsible.TitleWidget().Label().Plain(); got != "New title" {
				t.Errorf("new label = %q", got)
			}
			if collapsible.Title() != "New title" {
				t.Errorf("Title() = %q", collapsible.Title())
			}
			return nil
		})
	})
}

type wcComposeWrap struct {
	Widget
	items []any
}

func (w *wcComposeWrap) Compose() []any { return w.items }

func wcNewComposeWrap(items ...any) *wcComposeWrap {
	widget := &wcComposeWrap{items: items}
	widget.Init(widget)
	return widget
}

func TestControlsCollapsibleComposeWith(t *testing.T) {
	collapsible := NewCollapsible(WithID("outer"), WithCollapsibleCollapsed(false))
	child := NewStatic("Child", WithID("child"))
	app := wcNewApp(wcNewComposeWrap(ComposeWith(collapsible, child)))
	wcRunTest(t, app, func(pilot *Pilot) error {
		wcPause(t, pilot)
		contents := wcQueryOne(t, collapsible, reflect.TypeOf(&Contents{})).(*Contents)
		found := false
		for _, candidate := range contents.Children() {
			if widgetSame(candidate, child) {
				found = true
			}
		}
		if !found {
			t.Errorf("child not inside Contents; outer children: %v", collapsible.Children())
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Rendering snapshots against the live Python oracle
// ---------------------------------------------------------------------------

var wcSnapScenarioNames = []string{
	"button",
	"button_primary_flat_compact",
	"button_disabled",
	"button_nil",
	"button_markup",
	"button_multiline",
	"switch",
	"switch_on",
	"checkbox",
	"checkbox_on",
	"checkbox_empty",
	"radiobutton",
	"radiobutton_on",
	"radiobutton_empty",
	"radioset",
	"radioset_compact",
	"radioset_preselected",
	"radioset_all_on",
	"collapsible",
	"collapsible_default",
	"collapsible_expanded",
	"collapsible_symbols",
	"togglebutton",
	"togglebutton_on",
	"togglebutton_label_first",
	"radioset_nav",
	"radioset_click",
	"collapsible_toggle",
	"collapsible_expand_toggle",
	"switch_animate_press",
	"switch_click",
	"checkbox_click",
	"all",
}

type wcSnapApp struct {
	App
	items []any
}

func (a *wcSnapApp) Compose() []any { return a.items }

func wcSnapItems(name string) []any {
	switch name {
	case "button":
		return []any{NewButton("Hello")}
	case "button_primary_flat_compact":
		return []any{NewButton("Hello", WithButtonVariant("primary"), WithButtonFlat(true), WithButtonCompact(true))}
	case "button_disabled":
		return []any{NewButton("Hello", WithDisabled(true))}
	case "button_nil":
		return []any{NewButton(nil, WithID("theid"), WithClasses("foo"))}
	case "button_markup":
		return []any{NewButton("[italic red]Focused[/] Button")}
	case "button_multiline":
		return []any{NewButton("Button\nwith\nmulti-line\nlabel")}
	case "switch":
		return []any{NewSwitch()}
	case "switch_on":
		return []any{NewSwitch(true, WithSwitchAnimate(false))}
	case "checkbox":
		return []any{NewCheckbox("Check")}
	case "checkbox_on":
		return []any{NewCheckbox("OnCheck", WithToggleButtonValue(true))}
	case "checkbox_empty":
		return []any{NewCheckbox(nil)}
	case "radiobutton":
		return []any{NewRadioButton("Radio")}
	case "radiobutton_on":
		return []any{NewRadioButton("Radio", WithToggleButtonValue(true))}
	case "radiobutton_empty":
		return []any{NewRadioButton(nil)}
	case "radioset":
		return []any{NewRadioSet("Amanda", "Connor", "Duncan")}
	case "radioset_compact":
		return []any{NewRadioSet("Amanda", "Connor", "Duncan", WithRadioSetCompact(true))}
	case "radioset_preselected":
		return []any{NewRadioSet(
			NewRadioButton("A", WithToggleButtonValue(true)),
			NewRadioButton("B", WithToggleButtonValue(true)),
			NewRadioButton("C"),
		)}
	case "radioset_all_on":
		return []any{NewRadioSet(
			NewRadioButton("A", true),
			NewRadioButton("B", true),
			NewRadioButton("C", true),
		)}
	case "collapsible":
		return []any{NewCollapsible(NewStatic("Hello world"), WithCollapsibleTitle("Title"))}
	case "collapsible_default":
		return []any{NewCollapsible(NewStatic("Body"))}
	case "collapsible_expanded":
		return []any{NewCollapsible(NewStatic("Hello world"), WithCollapsibleTitle("Title"), WithCollapsibleCollapsed(false))}
	case "collapsible_symbols":
		return []any{NewCollapsible(
			NewStatic("Body"),
			WithCollapsibleTitle("Title"),
			WithCollapsibleCollapsedSymbol("+"),
			WithCollapsibleExpandedSymbol("-"),
			WithCollapsibleCollapsed(false),
		)}
	case "togglebutton":
		return []any{NewToggleButton("Toggle")}
	case "togglebutton_on":
		return []any{NewToggleButton("Toggle", WithToggleButtonValue(true))}
	case "togglebutton_label_first":
		return []any{NewToggleButton("Toggle", WithToggleButtonFirst(false))}
	case "radioset_nav":
		return []any{NewRadioSet("A", "B", "C")}
	case "radioset_click":
		return []any{NewRadioSet(
			NewRadioButton("A", WithID("one")),
			NewRadioButton("B", WithID("two")),
		)}
	case "collapsible_toggle":
		return []any{NewCollapsible(NewStatic("Hello world"), WithCollapsibleTitle("Title"))}
	case "collapsible_expand_toggle":
		return []any{NewCollapsible(NewStatic("Hello world"), WithCollapsibleTitle("Title"), WithCollapsibleCollapsed(false))}
	case "switch_animate_press":
		return []any{NewSwitch()}
	case "switch_click":
		return []any{NewSwitch(WithSwitchAnimate(false))}
	case "checkbox_click":
		return []any{NewCheckbox("Check")}
	case "all":
		return []any{
			NewButton("Hello"),
			NewButton("Primary", WithButtonVariant("primary"), WithButtonFlat(true)),
			NewSwitch(),
			NewCheckbox("Check"),
			NewRadioButton("Radio"),
			NewRadioSet("Amanda", "Connor", "Duncan"),
			NewCollapsible(NewStatic("Inside"), WithCollapsibleTitle("Title")),
		}
	}
	panic("unknown snapshot scenario: " + name)
}

func wcSnapAction(name string, pilot *Pilot) error {
	switch name {
	case "radioset_nav":
		if err := pilot.Press("down"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		return pilot.Pause()
	case "radioset_click":
		if _, err := pilot.Click("#two"); err != nil {
			return err
		}
		return pilot.Pause()
	case "collapsible_toggle", "collapsible_expand_toggle":
		if _, err := pilot.Click(reflect.TypeOf(&CollapsibleTitle{})); err != nil {
			return err
		}
		return pilot.Pause()
	case "switch_animate_press":
		if err := pilot.Press("space"); err != nil {
			return err
		}
		if err := pilot.WaitForAnimation(); err != nil {
			return err
		}
		return pilot.Pause()
	case "switch_click":
		if _, err := pilot.Click(reflect.TypeOf(&Switch{})); err != nil {
			return err
		}
		return pilot.Pause()
	case "checkbox_click":
		if _, err := pilot.Click(reflect.TypeOf(&Checkbox{})); err != nil {
			return err
		}
		return pilot.Pause()
	}
	return nil
}

type wcSnapOut struct {
	Text    string  `json:"text"`
	Styled  string  `json:"styled"`
	Classes [][]any `json:"classes"`
}

func wcSnapStyled(compositor *Compositor, app *App, width, height int) (string, error) {
	update, err := compositor.RenderUpdate(true, app.BackgroundScreens(), false)
	if err != nil {
		return "", err
	}
	console := richconsole.NewConsole(
		richconsole.WithWidth(width),
		richconsole.WithHeight(height),
		richconsole.WithFile(&bytes.Buffer{}),
		richconsole.WithForceTerminal(true),
		richconsole.WithColorSystem("truecolor"),
		richconsole.WithRecord(true),
		richconsole.WithLegacyWindows(false),
		richconsole.WithSafeBox(false),
	)
	console.Print(update)
	return console.ExportText(richconsole.WithExportTextClear(true), richconsole.WithExportTextStyles(true)), nil
}

func wcSnapTypeName(value any) string {
	name := fmt.Sprintf("%T", value)
	name = strings.TrimPrefix(name, "*")
	if index := strings.LastIndex(name, "."); index >= 0 {
		name = name[index+1:]
	}
	return name
}

func wcSnapClassLines(classes [][]any) []string {
	lines := make([]string, 0, len(classes))
	for _, entry := range classes {
		if len(entry) != 2 {
			lines = append(lines, fmt.Sprintf("malformed:%v", entry))
			continue
		}
		typeName, _ := entry[0].(string)
		names := []string{}
		switch value := entry[1].(type) {
		case []any:
			for _, item := range value {
				names = append(names, fmt.Sprint(item))
			}
		case []string:
			names = append(names, value...)
		default:
			names = append(names, fmt.Sprint(value))
		}
		sort.Strings(names)
		lines = append(lines, typeName+":"+strings.Join(names, ","))
	}
	return lines
}

func wcSnapRun(t *testing.T, name string) wcSnapOut {
	t.Helper()
	app := &wcSnapApp{items: wcSnapItems(name)}
	app.Init(app)
	var out wcSnapOut
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := wcSnapAction(name, pilot); err != nil {
			return err
		}
		screen := app.Screen().(*Screen)
		compositor := screen.Compositor().(*Compositor)
		// Take the snapshot on the screen's message pump so it cannot race
		// with the screen's update timer or other pump goroutines.
		var snapErr error
		if err := pilot.runOnScreenPump(screen, func() {
			out.Text = app.ExportText()
			styled, err := wcSnapStyled(compositor, &app.App, 30, 10)
			if err != nil {
				snapErr = err
				return
			}
			out.Styled = styled

			var walk func(any)
			walk = func(node any) {
				domNode := domNodeOf(node)
				classes := []string{}
				if domNode != nil {
					for class := range domNode.Classes() {
						classes = append(classes, class)
					}
				}
				sort.Strings(classes)
				out.Classes = append(out.Classes, []any{wcSnapTypeName(node), classes})
				if domNode != nil {
					for _, child := range domNode.Children() {
						walk(child)
					}
				}
			}
			for _, child := range screen.Children() {
				walk(child)
			}
		}); err != nil {
			return err
		}
		return snapErr
	}, WithRunTestSize(30, 10))
	if err != nil {
		t.Fatalf("snapshot %s: %v", name, err)
	}
	return out
}

const wcSnapPythonScript = `
import sys, types
try:
    import platformdirs
except Exception:
    _pd = types.ModuleType("platformdirs")
    for _n in ("user_downloads_path", "user_documents_dir", "user_data_dir", "user_cache_dir", "user_config_dir"):
        setattr(_pd, _n, lambda *a, **k: ".")
    sys.modules["platformdirs"] = _pd

import asyncio, io, json
from rich.console import Console
from textual.app import App
from textual.widgets import Button, Switch, Checkbox, RadioButton, RadioSet, Collapsible, Static
from textual.widgets._collapsible import CollapsibleTitle
from textual.widgets._toggle_button import ToggleButton

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
width, height = data.get("size", [30, 10])

class ScenarioApp(App):
    def __init__(self, scenario_name):
        super().__init__()
        self.scenario_name = scenario_name

    def compose(self):
        n = self.scenario_name
        if n == "button":
            yield Button("Hello")
        elif n == "button_primary_flat_compact":
            yield Button("Hello", variant="primary", flat=True, compact=True)
        elif n == "button_disabled":
            yield Button("Hello", disabled=True)
        elif n == "button_nil":
            yield Button(None, id="theid", classes="foo")
        elif n == "button_markup":
            yield Button("[italic red]Focused[/] Button")
        elif n == "button_multiline":
            yield Button("Button\nwith\nmulti-line\nlabel")
        elif n == "switch":
            yield Switch()
        elif n == "switch_on":
            yield Switch(value=True, animate=False)
        elif n == "checkbox":
            yield Checkbox("Check")
        elif n == "checkbox_on":
            yield Checkbox("OnCheck", value=True)
        elif n == "checkbox_empty":
            yield Checkbox()
        elif n == "radiobutton":
            yield RadioButton("Radio")
        elif n == "radiobutton_on":
            yield RadioButton("Radio", value=True)
        elif n == "radiobutton_empty":
            yield RadioButton()
        elif n == "radioset":
            yield RadioSet("Amanda", "Connor", "Duncan")
        elif n == "radioset_compact":
            yield RadioSet("Amanda", "Connor", "Duncan", compact=True)
        elif n == "radioset_preselected":
            yield RadioSet(RadioButton("A", value=True), RadioButton("B", value=True), RadioButton("C"))
        elif n == "radioset_all_on":
            yield RadioSet(RadioButton("A", True), RadioButton("B", True), RadioButton("C", True))
        elif n == "collapsible":
            yield Collapsible(Static("Hello world"), title="Title")
        elif n == "collapsible_default":
            yield Collapsible(Static("Body"))
        elif n == "collapsible_expanded":
            yield Collapsible(Static("Hello world"), title="Title", collapsed=False)
        elif n == "collapsible_symbols":
            yield Collapsible(Static("Body"), title="Title", collapsed_symbol="+", expanded_symbol="-", collapsed=False)
        elif n == "togglebutton":
            yield ToggleButton("Toggle")
        elif n == "togglebutton_on":
            yield ToggleButton("Toggle", value=True)
        elif n == "togglebutton_label_first":
            yield ToggleButton("Toggle", button_first=False)
        elif n == "radioset_nav":
            yield RadioSet("A", "B", "C")
        elif n == "radioset_click":
            yield RadioSet(RadioButton("A", id="one"), RadioButton("B", id="two"))
        elif n == "collapsible_toggle":
            yield Collapsible(Static("Hello world"), title="Title")
        elif n == "collapsible_expand_toggle":
            yield Collapsible(Static("Hello world"), title="Title", collapsed=False)
        elif n == "switch_animate_press":
            yield Switch()
        elif n == "switch_click":
            yield Switch(animate=False)
        elif n == "checkbox_click":
            yield Checkbox("Check")
        elif n == "all":
            yield Button("Hello")
            yield Button("Primary", variant="primary", flat=True)
            yield Switch()
            yield Checkbox("Check")
            yield RadioButton("Radio")
            yield RadioSet("Amanda", "Connor", "Duncan")
            yield Collapsible(Static("Inside"), title="Title")
        else:
            raise SystemExit("unknown scenario " + n)

async def perform_action(pilot, name):
    if name == "radioset_nav":
        await pilot.press("down")
        await pilot.pause()
        await pilot.press("enter")
        await pilot.pause()
    elif name == "radioset_click":
        await pilot.click("#two")
        await pilot.pause()
    elif name in ("collapsible_toggle", "collapsible_expand_toggle"):
        await pilot.click(CollapsibleTitle)
        await pilot.pause()
    elif name == "switch_animate_press":
        await pilot.press("space")
        await pilot.wait_for_animation()
        await pilot.pause()
    elif name == "switch_click":
        await pilot.click(Switch)
        await pilot.pause()
    elif name == "checkbox_click":
        await pilot.click(Checkbox)
        await pilot.pause()

async def run_scenario(name):
    app = ScenarioApp(name)
    async with app.run_test(size=(width, height)) as pilot:
        await pilot.pause()
        await perform_action(pilot, name)
        compositor = app.screen._compositor
        update = compositor.render_update(full=True, screen_stack=app._background_screens, simplify=False)

        def export(styles):
            console = Console(
                width=width,
                height=height,
                file=io.StringIO(),
                force_terminal=True,
                color_system="truecolor",
                record=True,
                legacy_windows=False,
                safe_box=False,
            )
            console.print(update)
            return console.export_text(clear=True, styles=styles)

        classes = []
        def walk(widget):
            classes.append([type(widget).__name__, sorted(widget.classes)])
            for child in widget.children:
                walk(child)

        for child in app.screen.children:
            walk(child)
        result = {"text": export(False), "styled": export(True), "classes": classes}
        app.exit()
    return result

async def main():
    results = {}
    for scenario in data["scenarios"]:
        results[scenario] = await run_scenario(scenario)
    print(json.dumps(results))

asyncio.run(main())
`

func TestControlsRenderingSnapshotsAgainstPythonOracle(t *testing.T) {
	pythonResults := oracleCall[map[string]wcSnapOut](t, wcSnapPythonScript, map[string]any{
		"size":      []int{30, 10},
		"scenarios": wcSnapScenarioNames,
	})
	for _, name := range wcSnapScenarioNames {
		t.Run(name, func(t *testing.T) {
			goResult := wcSnapRun(t, name)
			pythonResult, ok := pythonResults[name]
			if !ok {
				t.Fatalf("Python oracle did not produce scenario %q", name)
			}
			if goResult.Text != pythonResult.Text {
				t.Errorf("plain text mismatch for %s:\nGo:\n%q\nPython:\n%q", name, goResult.Text, pythonResult.Text)
			}
			if goResult.Styled != pythonResult.Styled {
				t.Errorf("styled export mismatch for %s:\nGo:\n%q\nPython:\n%q", name, goResult.Styled, pythonResult.Styled)
			}
			goClasses := wcSnapClassLines(goResult.Classes)
			pythonClasses := wcSnapClassLines(pythonResult.Classes)
			if !reflect.DeepEqual(goClasses, pythonClasses) {
				t.Errorf("class tree mismatch for %s:\nGo:     %v\nPython: %v", name, goClasses, pythonClasses)
			}
		})
	}
}

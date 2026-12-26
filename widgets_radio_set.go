package textual

import (
	"reflect"

	txbinding "github.com/chhongzh/go-textual/binding"
	txpycompat "github.com/chhongzh/go-textual/internal/pycompat"
	txnavigation "github.com/chhongzh/go-textual/navigation"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// widgets_radio_set.go is a faithful Go port of textual/widgets/_radio_set.py.

var radioSetDefaultCSS = `
    RadioSet {
        border: tall $border-blurred;
        background: $surface;
        padding: 0 1;        
        height: auto;
        width: 1fr;
        pointer: pointer;

        &.-textual-compact {
            border: none !important;
            padding: 0;
        }

        & > RadioButton {
            background: transparent;
            border: none;
            padding: 0;
            width: 1fr;

            & > .toggle--button {
                color: $panel-darken-2;
                background: $panel;
            }            
        }

        & > RadioButton.-on .toggle--button {
            color: $text-success;
        }

        &:blur {
            & > RadioButton.-selected {
                & > .toggle--label {
                    background: $block-cursor-blurred-background;
                }
            }
        }

        &:focus {
            /* The following rules/styles mimic similar ToggleButton:focus rules in
            * ToggleButton. If those styles ever get updated, these should be too.
            */
            border: tall $border;
            background-tint: $foreground 5%;
            & > RadioButton.-selected {
            
                & > .toggle--label {
                    background: $block-cursor-background;                
                    color: $block-cursor-foreground;                
                    text-style: $block-cursor-text-style;
                }                         
            }

        }
    }
    `

// RadioSetOption configures a RadioSet created by NewRadioSet.
type RadioSetOption func(*radioSetConfig)

type radioSetConfig struct {
	compact    bool
	tooltip    any
	hasTooltip bool
}

// WithRadioSetCompact enables the compact radio set style (Python's compact=
// keyword argument).
func WithRadioSetCompact(compact bool) RadioSetOption {
	return func(config *radioSetConfig) { config.compact = compact }
}

// WithRadioSetTooltip sets the radio set's tooltip (Python's tooltip= keyword
// argument).
func WithRadioSetTooltip(tooltip any) RadioSetOption {
	return func(config *radioSetConfig) {
		config.tooltip = tooltip
		config.hasTooltip = true
	}
}

// RadioSet is a widget for grouping a collection of radio buttons into a set
// (Python's RadioSet).
//
// When a collection of RadioButtons are grouped with this widget, they will be
// treated as a mutually-exclusive grouping. If one button is turned on, the
// previously-on button will be turned off.
type RadioSet struct {
	VerticalScroll

	selectedReactive *txreactive.Reactive[*int]
	compactReactive  *txreactive.Reactive[bool]

	pressedButton *RadioButton
	// mounting is true while OnMount runs. Class changes during mount are
	// applied without an immediate styles update (which would wait on the
	// screen pump that is itself awaiting the mount); a style update is
	// scheduled instead.
	mounting bool
}

// DOMCSSTypeName returns the CSS type name.
func (r *RadioSet) DOMCSSTypeName() string { return "RadioSet" }

// DOMBindings returns the keyboard bindings for RadioSet.
func (r *RadioSet) DOMBindings() []txbinding.BindingType { return radioSetBindings() }

func radioSetBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("down,right", "next_button", txbinding.WithBindingDescription("Next option"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("enter,space", "toggle_button", txbinding.WithBindingDescription("Toggle"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("up,left", "previous_button", txbinding.WithBindingDescription("Previous option"), txbinding.WithBindingShow(false)),
	}
}

// NewRadioSet creates a RadioSet (Python's RadioSet(*buttons, name=None,
// id=None, classes=None, disabled=False, tooltip=None, compact=False)).
//
// Each argument may be a string label (a RadioButton is created from it), a
// *RadioButton, a RadioSetOption, or a WidgetOption.
func NewRadioSet(buttons ...any) *RadioSet {
	config := radioSetConfig{}
	widgetOptions := make([]WidgetOption, 0, len(buttons))
	childButtons := make([]any, 0, len(buttons))
	for _, button := range buttons {
		switch value := button.(type) {
		case nil:
			continue
		case string:
			childButtons = append(childButtons, NewRadioButton(value))
		case *RadioButton:
			childButtons = append(childButtons, value)
		case RadioSetOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		default:
			childButtons = append(childButtons, button)
		}
	}
	radioSet := &RadioSet{}
	radioSet.initRadioSet(radioSet, config, widgetOptions, childButtons)
	return radioSet
}

// Init initializes the embedded RadioSet for a type that embeds it (Python's
// RadioSet.__init__ hook for subclasses).
func (r *RadioSet) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	r.initRadioSet(owner, radioSetConfig{}, options, nil)
}

// initRadioSet initialises the embedded VerticalScroll and RadioSet state for
// owner.
func (r *RadioSet) initRadioSet(owner any, config radioSetConfig, options []WidgetOption, children []any) {
	widgetOptions := append([]WidgetOption(nil), options...)
	if len(children) > 0 {
		widgetOptions = append(widgetOptions, WithChildren(children...))
	}
	r.VerticalScroll.Init(owner, widgetOptions...)

	r.selectedReactive = txreactive.NewVar[*int](nil)
	_ = r.selectedReactive.Watch(func(value *int) { r.WatchSelected(value) })
	r.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	_ = r.selectedReactive.Bind(r, "_selected")
	_ = r.compactReactive.Bind(r, "compact")

	if config.hasTooltip {
		r.SetTooltip(config.tooltip)
	}
	_ = r.compactReactive.Set(config.compact)
}

// radioButtonOf returns the *RadioButton embedded in node, if any.
func radioButtonOf(node any) *RadioButton {
	if radioButton, ok := node.(*RadioButton); ok {
		return radioButton
	}
	if marker, ok := node.(radioButtonMarker); ok {
		return marker.radioButtonOwner()
	}
	return nil
}

// controlsIntPtrEqual compares two optional ints by value (mirroring Python's
// equality for int | None).
func controlsIntPtrEqual(first, second *int) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

// Selected returns the index of the currently-selected radio button (Python's
// `_selected` var).
func (r *RadioSet) Selected() *int { return r.selectedReactive.Get() }

// SetSelected sets the index of the currently-selected radio button.
func (r *RadioSet) SetSelected(index *int) error {
	current := r.selectedReactive.Get()
	if controlsIntPtrEqual(current, index) {
		return nil
	}
	return r.selectedReactive.Set(index)
}

// SetPressedIndex programmatically presses the radio button at index without
// posting RadioButtonChanged or RadioSetChanged. It updates the pressed button,
// every button's value, and the selected highlight. Out-of-range indexes and
// non-button children are ignored.
func (r *RadioSet) SetPressedIndex(index int) {
	children := r.Children()
	if index < 0 || index >= len(children) {
		return
	}
	target := radioButtonOf(children[index])
	if target == nil {
		return
	}
	for i, child := range children {
		if button := radioButtonOf(child); button != nil {
			radioSetSetButtonValue(button, i == index, true)
		}
	}
	r.pressedButton = target
	_ = r.SetSelected(&index)
}

// SelectedReactive returns the bound `_selected` reactive.
func (r *RadioSet) SelectedReactive() *txreactive.Reactive[*int] { return r.selectedReactive }

// Compact returns whether the compact radio set style is enabled (Python's
// RadioSet.compact).
func (r *RadioSet) Compact() bool { return r.compactReactive.Get() }

// SetCompact sets whether the compact radio set style is enabled.
func (r *RadioSet) SetCompact(compact bool) error { return r.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive.
func (r *RadioSet) CompactReactive() *txreactive.Reactive[bool] { return r.compactReactive }

// OnMount performs some processing once mounted in the DOM (Python's
// _on_mount).
func (r *RadioSet) OnMount(_ *Mount) {
	r.mounting = true
	defer func() {
		r.mounting = false
	}()
	// If there are radio buttons, select the first available one.
	r.ActionNextButton()

	// Get all the buttons within us; we'll be doing a couple of things with
	// that list.
	buttons := r.radioButtons()

	// RadioButtons can have focus, by default. But we're going to take that
	// over and handle movement between them. So here we tell them all they
	// can't focus.
	for _, button := range buttons {
		button.CanFocus = false
	}

	// It's possible for the user to pass in a collection of radio buttons,
	// with more than one set to on; they shouldn't, but we can't stop them. So
	// here we check for that and, for want of a better approach, we keep the
	// first one on and turn all the others off.
	switchedOn := make([]*RadioButton, 0, len(buttons))
	for _, button := range buttons {
		if button.Value() {
			switchedOn = append(switchedOn, button)
		}
	}
	if len(switchedOn) > 1 {
		for _, button := range switchedOn[1:] {
			radioSetSetButtonValue(button, false, false)
		}
	}

	// Keep track of which button is initially pressed.
	if len(switchedOn) > 0 {
		r.pressedButton = switchedOn[0]
	}
}

// radioButtons returns all RadioButtons contained in the set.
func (r *RadioSet) radioButtons() []*RadioButton {
	query, err := r.Query(reflect.TypeOf(&RadioButton{}))
	if err != nil || query == nil {
		return nil
	}
	nodes := query.Nodes()
	buttons := make([]*RadioButton, 0, len(nodes))
	for _, node := range nodes {
		if button := radioButtonOf(node); button != nil {
			buttons = append(buttons, button)
		}
	}
	return buttons
}

// WatchSelected updates the `-selected` CSS class (Python's watch__selected).
func (r *RadioSet) WatchSelected(value *int) {
	if query, err := r.Query(reflect.TypeOf(&RadioButton{})); err == nil && query != nil {
		if r.mounting {
			for _, node := range query.Nodes() {
				if dn := domNodeOf(node); dn != nil {
					_ = dn.RemoveClassWithUpdate(false, "-selected")
				}
			}
		} else {
			query.RemoveClass("-selected")
		}
	}
	if value != nil {
		children := r.Children()
		if *value >= 0 && *value < len(children) {
			if node := domNodeOf(children[*value]); node != nil {
				_ = node.AddClassWithUpdate(!r.mounting, "-selected")
			}
			r.scrollToSelected()
		}
	}
}

// radioSetSetButtonValue sets a radio button's value while suppressing its
// RadioButtonChanged message (Python's `with self.prevent(RadioButton.Changed)`
// around a synchronous value assignment). The concrete message type is
// disabled on the button's own pump so concurrent RadioSets are unaffected.
// When update is false the `-on` class style update is deferred to the screen's
// post-mount refresh.
func radioSetSetButtonValue(button *RadioButton, value bool, update bool) {
	if button == nil {
		return
	}
	changedType := reflect.TypeOf(&RadioButtonChanged{})
	button.DisableMessages(changedType)
	button.skipClassStyleUpdate = !update
	_ = button.SetValue(value)
	button.skipClassStyleUpdate = false
	button.EnableMessages(changedType)
}

// OnRadioButtonChanged responds to the value of a button in the set being
// changed (Python's _on_radio_button_changed).
func (r *RadioSet) OnRadioButtonChanged(event *RadioButtonChanged) {
	if event == nil {
		return
	}
	// We're going to consume the underlying radio button events, making it
	// appear as if they don't emit their own, as far as the caller is
	// concerned. As such, stop the event bubbling and also prohibit the same
	// event being sent out if/when we make a value change in here.
	event.Stop()

	button := event.RadioButton()
	if button == nil {
		return
	}
	// If the message pertains to a button being clicked to on...
	if button.Value() {
		// If there's a button pressed right now and it's not really a case of
		// the user mashing on the same button...
		if r.pressedButton != nil && !widgetSame(r.pressedButton, button) {
			radioSetSetButtonValue(r.pressedButton, false, true)
		}
		// Make the pressed button this new button.
		r.pressedButton = button
		// Emit a message to say our state has changed.
		r.PostMessage(NewRadioSetChanged(r, button))
	} else {
		// We're being clicked off, we don't want that.
		radioSetSetButtonValue(button, true, true)
	}
}

// OnRadioSetChanged handles a change to which button in the set is pressed
// (Python's _on_radio_set_changed). It ensures that, when a button is pressed,
// it's also the selected button.
func (r *RadioSet) OnRadioSetChanged(event *RadioSetChanged) {
	if event == nil {
		return
	}
	index := event.Index
	_ = r.SetSelected(&index)
}

// OnClick handles a click on or within the radio set, ensuring that focus
// moves to the clicked radio set (Python's _on_click).
func (r *RadioSet) OnClick(_ *Click) {
	r.Focus()
}

// PressedButton returns the currently-pressed RadioButton, or nil if none are
// pressed (Python's pressed_button property).
func (r *RadioSet) PressedButton() *RadioButton { return r.pressedButton }

// PressedIndex returns the index of the currently-pressed RadioButton, or -1
// if none are pressed (Python's pressed_index property).
func (r *RadioSet) PressedIndex() int {
	if r.pressedButton == nil {
		return -1
	}
	for index, child := range r.Children() {
		if widgetSame(child, r.pressedButton) {
			return index
		}
	}
	return -1
}

// radioSetCandidateDisabled reports whether a RadioSet child is disabled.
//
// Python's _widget_navigation.find_next_enabled checks the candidate's own
// `disabled` attribute rather than the inherited disabled state, so a disabled
// RadioSet does not disable navigation between its children.
func radioSetCandidateDisabled(candidate any) bool {
	if widget := widgetOf(candidate); widget != nil {
		return widget.Disabled()
	}
	return txnavigation.CandidateDisabled(candidate)
}

// radioSetFindNextEnabled mirrors _widget_navigation.find_next_enabled using
// the candidate's own disabled state.
func radioSetFindNextEnabled(candidates []any, anchor *int, direction txnavigation.Direction) *int {
	if anchor == nil {
		if direction == txnavigation.DirectionForward {
			for index, candidate := range candidates {
				if !radioSetCandidateDisabled(candidate) {
					result := index
					return &result
				}
			}
			return nil
		}
		for index := len(candidates) - 1; index >= 0; index-- {
			if !radioSetCandidateDisabled(candidates[index]) {
				result := index
				return &result
			}
		}
		return nil
	}
	for index, candidate := range txpycompat.LoopFromIndex(candidates, *anchor, int(direction), true) {
		if !radioSetCandidateDisabled(candidate) {
			result := index
			return &result
		}
	}
	result := *anchor
	return &result
}

// ActionPreviousButton navigates to the previous button in the set, wrapping
// around to the end if at the start (Python's action_previous_button).
func (r *RadioSet) ActionPreviousButton() {
	_ = r.SetSelected(radioSetFindNextEnabled(r.Children(), r.Selected(), txnavigation.DirectionBackward))
}

// ActionNextButton navigates to the next button in the set, wrapping around to
// the start if at the end (Python's action_next_button).
func (r *RadioSet) ActionNextButton() {
	_ = r.SetSelected(radioSetFindNextEnabled(r.Children(), r.Selected(), txnavigation.DirectionForward))
}

// ActionToggleButton toggles the state of the currently-selected button
// (Python's action_toggle_button).
func (r *RadioSet) ActionToggleButton() {
	selected := r.Selected()
	if selected == nil {
		return
	}
	children := r.Children()
	if *selected < 0 || *selected >= len(children) {
		return
	}
	if button := radioButtonOf(children[*selected]); button != nil {
		button.Toggle()
	}
}

// scrollToSelected ensures that the selected button is in view (Python's
// _scroll_to_selected).
func (r *RadioSet) scrollToSelected() {
	selected := r.Selected()
	if selected == nil {
		return
	}
	children := r.Children()
	if *selected < 0 || *selected >= len(children) {
		return
	}
	button := children[*selected]
	r.CallAfterRefresh(func() {
		r.ScrollToWidget(button, WithScrollAnimate(false))
	})
}

// RadioSetChanged is posted when the pressed button in the set changes
// (Python's RadioSet.Changed).
type RadioSetChanged struct {
	Message
	// RadioSet is a reference to the RadioSet that was changed.
	RadioSet *RadioSet
	// Pressed is the RadioButton that was pressed to make the change.
	Pressed *RadioButton
	// Index is the index of the RadioButton that was pressed to make the
	// change.
	Index int
}

// NewRadioSetChanged constructs a RadioSetChanged message.
func NewRadioSetChanged(radioSet *RadioSet, pressed *RadioButton) *RadioSetChanged {
	index := -1
	if radioSet != nil {
		index = radioSet.PressedIndex()
	}
	message := &RadioSetChanged{RadioSet: radioSet, Pressed: pressed, Index: index}
	InitMessage(message)
	return message
}

// Control returns the RadioSet that was changed (an alias for RadioSet). It
// returns an untyped nil when there is no radio set, matching Python None.
func (m *RadioSetChanged) Control() any {
	if m == nil || m.RadioSet == nil {
		return nil
	}
	return m.RadioSet
}

// Compile time check that RadioSetChanged implements MessageItem.
var _ MessageItem = (*RadioSetChanged)(nil)

func builtinWidgetConfigRadioSet() *WidgetClassConfig {
	return &WidgetClassConfig{
		DefaultCSS:       &radioSetDefaultCSS,
		Bindings:         radioSetBindings(),
		CanFocus:         controlsBoolPtr(true),
		CanFocusChildren: controlsBoolPtr(false),
		AllowSelect:      controlsBoolPtr(false),
		AllowMaximize:    controlsBoolPtr(true),
	}
}

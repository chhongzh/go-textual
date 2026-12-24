package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// widgets_select.go is a faithful Go port of textual/widgets/_select.py (and
// the re-export shim textual/widgets/select.py).
//
// Select is a widget to select from a list of possible options. It displays
// the current selection and, when activated (enter/down/space/up), shows a
// SelectOverlay containing an OptionList of the options. SelectCurrent shows
// the currently selected option with a down/up arrow.
//
// Go conventions used by this port:
//
//   - Options are provided as a slice of SelectOption values (Python's
//     (prompt, value) tuples). Configuration keyword arguments are passed as
//     SelectOptionFunc values (or WidgetOption values for name/id/classes/
//     disabled).
//   - Python's Select.NULL sentinel is SelectNULL (a *NoSelection).
//   - The value reactive holds `any`; Python's var(init=False) is modelled
//     with WithReactiveInit(false). Validation errors are returned from
//     SetValue/Clear (and panic from the reactive validator if set through a
//     data binding), mirroring Python's InvalidSelectValueError.
//   - Errors raised by the constructor are returned by NewSelectChecked and
//     panic from NewSelect, matching Python's constructor raising.

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// NULL sentinel and errors
// ---------------------------------------------------------------------------

// NoSelection is used by Select to flag the unselected state (Python's
// NoSelection). See SelectNULL / Select.NULL.
type NoSelection struct{}

// String returns the Python repr of the sentinel (Python's NoSelection.__repr__).
func (n *NoSelection) String() string { return "Select.NULL" }

// GoString returns the Go representation of the sentinel.
func (n *NoSelection) GoString() string { return "Select.NULL" }

// SelectNULL is the constant used by Select to flag the unselected state
// (Python's Select.NULL).
var SelectNULL = &NoSelection{}

// NULL is an alias of SelectNULL (Python's module level NULL).
var NULL = SelectNULL

// isSelectNull reports whether value is the Select.NULL sentinel.
func isSelectNull(value any) bool {
	if value == nil {
		return false
	}
	_, ok := value.(*NoSelection)
	return ok
}

// InvalidSelectValueError is returned when setting a Select to an unknown
// option (Python's InvalidSelectValueError).
type InvalidSelectValueError struct {
	Message string
}

// NewInvalidSelectValueError creates an InvalidSelectValueError.
func NewInvalidSelectValueError(message string) *InvalidSelectValueError {
	return &InvalidSelectValueError{Message: message}
}

// Error implements the error interface.
func (e *InvalidSelectValueError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// EmptySelectError is returned when a Select has no options and
// allow_blank=False (Python's EmptySelectError).
type EmptySelectError struct {
	Message string
}

// NewEmptySelectError creates an EmptySelectError.
func NewEmptySelectError(message string) *EmptySelectError {
	return &EmptySelectError{Message: message}
}

// Error implements the error interface.
func (e *EmptySelectError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// selectValueRepr returns a Python-like repr of a Select value.
func selectValueRepr(value any) string {
	switch typed := value.(type) {
	case nil:
		return "None"
	case string:
		return txpycompat.StrRepr(typed)
	case bool:
		if typed {
			return "True"
		}
		return "False"
	case *NoSelection:
		return "Select.NULL"
	case NoSelection:
		return "Select.NULL"
	default:
		return fmt.Sprintf("%v", value)
	}
}

// selectValueEqual compares two Select values, mirroring Python equality
// (sentinel identity for NULL, numeric comparison for numbers, `==` for
// comparable values and deep equality otherwise).
func selectValueEqual(a, b any) bool {
	if isSelectNull(a) || isSelectNull(b) {
		return isSelectNull(a) && isSelectNull(b)
	}
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if aFloat, ok := selectNumber(a); ok {
		if bFloat, ok := selectNumber(b); ok {
			return aFloat == bFloat
		}
		return false
	}
	if _, ok := selectNumber(b); ok {
		return false
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta == tb && ta.Comparable() {
		return a == b
	}
	if ta != tb {
		return false
	}
	return reflect.DeepEqual(a, b)
}

// selectNumber converts numeric values to float64 for Python-style numeric
// equality.
func selectNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	}
	return 0, false
}

// selectContainsValue reports whether values contains value.
func selectContainsValue(values []any, value any) bool {
	for _, candidate := range values {
		if selectValueEqual(candidate, value) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// NonSelectableStatic
// ---------------------------------------------------------------------------

// NonSelectableStatic is a Static that does not allow text selection (Python's
// NonSelectableStatic). It is used for the SelectCurrent label and arrows.
type NonSelectableStatic struct {
	Static
}

// Init initializes the embedded NonSelectableStatic for a type that embeds it
// (Python's NonSelectableStatic.__init__ hook for subclasses).
func (n *NonSelectableStatic) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = n
	}
	initStaticWidget(owner, &n.Static, "", staticConfig{}, options)
}

// NewNonSelectableStatic creates a NonSelectableStatic.
func NewNonSelectableStatic(content any, options ...any) *NonSelectableStatic {
	config, widgetOptions := applyStaticOptions(options)
	widget := &NonSelectableStatic{}
	initStaticWidget(widget, &widget.Static, content, config, widgetOptions)
	return widget
}

// DOMCSSTypeName returns the CSS type name.
func (n *NonSelectableStatic) DOMCSSTypeName() string { return "NonSelectableStatic" }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (n *NonSelectableStatic) DOMAllowSelect() bool { return false }

// ---------------------------------------------------------------------------
// SelectCurrent
// ---------------------------------------------------------------------------

// SelectCurrentDefaultCSS is the DEFAULT_CSS of SelectCurrent (Python's
// SelectCurrent.DEFAULT_CSS).
const SelectCurrentDefaultCSS = `
    SelectCurrent {
        border: tall $border-blurred;
        color: $foreground;
        background: $surface;
        width: 1fr;
        height: auto;
        padding: 0 2;
        pointer: pointer;

        &.-textual-compact {
            border: none !important;
        }

        &:ansi {
            border: tall $border-blurred;
            color: ansi_default;
            background: ansi_default;
            &:focus {
                border: tall $border;
            }
        }

        Static#label {
            width: 1fr;
            height: auto;
            color: $foreground 50%;
            background: transparent;
        }

        &.-has-value Static#label {
            color: $foreground;
        }

        .arrow {
            box-sizing: content-box;
            width: 1;
            height: 1;
            padding: 0 0 0 1;
            color: $foreground 50%;
            background: transparent;
        }
    }
    `

// SelectCurrentToggle is posted when the SelectCurrent is clicked (Python's
// SelectCurrent.Toggle). It requests the Select to toggle the overlay.
type SelectCurrentToggle struct {
	Message
}

// NewSelectCurrentToggle creates a SelectCurrentToggle message.
func NewSelectCurrentToggle() *SelectCurrentToggle {
	message := &SelectCurrentToggle{}
	InitMessage(message)
	return message
}

// SelectCurrent displays the currently selected option (Python's
// SelectCurrent).
type SelectCurrent struct {
	Horizontal

	placeholder string
	label       any

	labelView *NonSelectableStatic
	arrowDown *NonSelectableStatic
	arrowUp   *NonSelectableStatic

	hasValueReactive *txreactive.Reactive[bool]
	mounting         bool
}

func init() {
	css := SelectCurrentDefaultCSS
	allowSelect := false
	RegisterWidgetClass(&SelectCurrent{}, WidgetClassConfig{
		DefaultCSS:  &css,
		AllowSelect: &allowSelect,
	})
}

// NewSelectCurrent creates a SelectCurrent with the given placeholder.
func NewSelectCurrent(placeholder string, options ...WidgetOption) *SelectCurrent {
	current := &SelectCurrent{placeholder: placeholder, label: SelectNULL}
	current.effectiveInit(current, options...)
	return current
}

// Init initializes the embedded SelectCurrent for a type that embeds it
// (Python's SelectCurrent.__init__ hook for subclasses).
func (c *SelectCurrent) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	if c.label == nil {
		c.label = SelectNULL
	}
	c.effectiveInit(owner, options...)
}

// effectiveInit initialises the embedded widget and SelectCurrent reactives.
func (c *SelectCurrent) effectiveInit(owner any, options ...WidgetOption) {
	c.Widget.Init(owner, options...)
	c.hasValueReactive = txreactive.NewVar(false)
	c.hasValueReactive.Watch(func(oldValue, value bool) {
		c.setHasValueClass(value)
	})
	_ = c.hasValueReactive.Bind(c, "has_value")
}

// setHasValueClass mirrors the reactive toggle of the "-has-value" class. The
// class is applied without a synchronous style update while the widget is
// being mounted from its own message pump, because the screen pump is still
// waiting for the mount to finish and would otherwise block the style update
// until its timeout. The deferred update is scheduled by Select.OnMount.
func (c *SelectCurrent) setHasValueClass(value bool) {
	if c.mounting {
		if value {
			_ = c.AddClassWithUpdate(false, "-has-value")
		} else {
			_ = c.RemoveClassWithUpdate(false, "-has-value")
		}
		return
	}
	if value {
		_ = c.AddClassWithUpdate(true, "-has-value")
	} else {
		_ = c.RemoveClassWithUpdate(true, "-has-value")
	}
}

// DOMCSSTypeName returns the CSS type name.
func (c *SelectCurrent) DOMCSSTypeName() string { return "SelectCurrent" }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (c *SelectCurrent) DOMAllowSelect() bool { return false }

// HasValue reports whether there is a current value (Python's has_value var).
func (c *SelectCurrent) HasValue() bool { return c.hasValueReactive.Get() }

// SetHasValue sets whether there is a current value.
func (c *SelectCurrent) SetHasValue(value bool) error { return c.hasValueReactive.Set(value) }

// HasValueReactive returns the bound has_value reactive descriptor.
func (c *SelectCurrent) HasValueReactive() *txreactive.Reactive[bool] { return c.hasValueReactive }

// Placeholder returns the placeholder text.
func (c *SelectCurrent) Placeholder() string { return c.placeholder }

// SetPlaceholder sets the placeholder text (Python's placeholder attribute).
func (c *SelectCurrent) SetPlaceholder(placeholder string) { c.placeholder = placeholder }

// Label returns the current label (a renderable or SelectNULL).
func (c *SelectCurrent) Label() any { return c.label }

// Update updates the content displayed by the SelectCurrent (Python's
// SelectCurrent.update). Pass SelectNULL to display the placeholder.
func (c *SelectCurrent) Update(label any) {
	if c == nil {
		return
	}
	c.label = label
	_ = c.SetHasValue(!isSelectNull(label))
	content := label
	if isSelectNull(label) {
		content = c.placeholder
	}
	if c.labelView != nil {
		_ = c.labelView.Update(content)
	}
}

// Compose composes the label and arrows (Python's SelectCurrent.compose).
func (c *SelectCurrent) Compose() []any {
	content := any(c.placeholder)
	if !isSelectNull(c.label) {
		content = c.label
	}
	c.labelView = NewNonSelectableStatic(content, WithID("label"))
	c.arrowDown = NewNonSelectableStatic("▼", WithClasses("arrow down-arrow"))
	c.arrowUp = NewNonSelectableStatic("▲", WithClasses("arrow up-arrow"))
	return []any{c.labelView, c.arrowDown, c.arrowUp}
}

// OnClick informs the parent that the SelectCurrent was clicked (Python's
// SelectCurrent._on_click).
func (c *SelectCurrent) OnClick(event *Click) {
	if event != nil {
		event.Stop()
	}
	c.PostMessage(NewSelectCurrentToggle())
}

// ---------------------------------------------------------------------------
// SelectOverlay
// ---------------------------------------------------------------------------

// SelectOverlayDismiss informs ancestors the overlay should be dismissed
// (Python's SelectOverlay.Dismiss).
type SelectOverlayDismiss struct {
	Message
	// LostFocus is true if the overlay lost focus.
	LostFocus bool
}

// NewSelectOverlayDismiss creates a SelectOverlayDismiss message.
func NewSelectOverlayDismiss(lostFocus bool) *SelectOverlayDismiss {
	message := &SelectOverlayDismiss{LostFocus: lostFocus}
	InitMessage(message)
	return message
}

// SelectOverlayUpdateSelection informs ancestors the selection was changed
// (Python's SelectOverlay.UpdateSelection).
type SelectOverlayUpdateSelection struct {
	Message
	// OptionIndex is the index of the new selection.
	OptionIndex int
}

// NewSelectOverlayUpdateSelection creates a SelectOverlayUpdateSelection
// message.
func NewSelectOverlayUpdateSelection(optionIndex int) *SelectOverlayUpdateSelection {
	message := &SelectOverlayUpdateSelection{OptionIndex: optionIndex}
	InitMessage(message)
	return message
}

// selectOverlayBindings returns the BINDINGS of SelectOverlay.
func selectOverlayBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "escape", Action: "dismiss", Description: "Dismiss menu", Show: true},
	}
}

// SelectOverlay is the "pop-up" overlay for the Select control (Python's
// SelectOverlay, a subclass of OptionList).
type SelectOverlay struct {
	OptionList

	typeToSearch     bool
	searchQuery      string
	searchResetDelay float64
	searchResetTimer *Timer
}

func init() {
	allowSelect := false
	RegisterWidgetClass(&SelectOverlay{}, WidgetClassConfig{
		Bindings:    selectOverlayBindings(),
		AllowSelect: &allowSelect,
	})
}

// Init initializes the embedded SelectOverlay for a type that embeds it
// (Python's SelectOverlay.__init__ hook for subclasses). Type-to-search
// defaults to true.
func (o *SelectOverlay) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = o
	}
	o.initSelectOverlay(owner, true, options)
}

func (o *SelectOverlay) initSelectOverlay(owner any, typeToSearch bool, options []WidgetOption) {
	o.typeToSearch = typeToSearch
	o.searchResetDelay = 0.7
	if owner == nil {
		owner = o
	}
	initOptionListWith(&o.OptionList, owner, nil, nil, options)
}

// NewSelectOverlay creates a SelectOverlay.
//
// typeToSearch defaults to true: the user can type to search for a matching
// option and the cursor will jump to it.
func NewSelectOverlay(typeToSearch ...bool) *SelectOverlay {
	search := true
	if len(typeToSearch) > 0 {
		search = typeToSearch[0]
	}
	overlay := &SelectOverlay{}
	overlay.initSelectOverlay(overlay, search, nil)
	return overlay
}

// DOMCSSTypeName returns the CSS type name.
func (o *SelectOverlay) DOMCSSTypeName() string { return "SelectOverlay" }

// DOMBindings returns the bindings of SelectOverlay (escape to dismiss).
func (o *SelectOverlay) DOMBindings() []txbinding.BindingType { return selectOverlayBindings() }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (o *SelectOverlay) DOMAllowSelect() bool { return false }

// TypeToSearch reports whether typing searches for options.
func (o *SelectOverlay) TypeToSearch() bool { return o.typeToSearch }

// SearchQuery returns the current search query.
func (o *SelectOverlay) SearchQuery() string { return o.searchQuery }

// OnMount creates the search reset timer (Python's SelectOverlay.on_mount).
func (o *SelectOverlay) OnMount(event *Mount) {
	o.searchResetTimer = NewTimer(o, o.searchResetDelay, WithTimerCallback(func() {
		o.searchQuery = ""
	}))
}

// WatchHasFocus resets the search query and starts/stops the reset timer
// (Python's SelectOverlay.watch_has_focus).
func (o *SelectOverlay) WatchHasFocus(value bool) {
	o.searchQuery = ""
	if o.searchResetTimer != nil {
		if value {
			o.searchResetTimer.Start()
		} else {
			o.searchResetTimer.Reset()
			o.searchResetTimer.Stop()
		}
	}
	o.OptionList.Widget.WatchHasFocus(value)
}

// OnKey implements type-to-search (Python's SelectOverlay._on_key).
func (o *SelectOverlay) OnKey(event *Key) {
	if !o.typeToSearch || event == nil {
		return
	}
	if o.searchResetTimer != nil {
		o.searchResetTimer.Reset()
	}
	if event.Character != nil && event.IsPrintable() {
		event.Time = 0
		event.Stop()
		event.PreventDefault()

		// Update the search query and jump to the next option that matches.
		o.searchQuery += *event.Character
		if index := o.findSearchMatch(o.searchQuery); index != nil {
			o.Select(index)
		}
	}
}

// CheckConsumeKey reports whether the widget may consume the given key
// (Python's SelectOverlay.check_consume_key).
func (o *SelectOverlay) CheckConsumeKey(key string, character *string) bool {
	return o.typeToSearch && character != nil && txkeys.IsPrintableString(*character)
}

// Select moves the overlay selection (Python's SelectOverlay.select).
func (o *SelectOverlay) Select(index *int) {
	_ = o.SetHighlighted(cloneOptionalInt(index))
	o.ScrollToHighlight()
}

// findSearchMatch performs the substring search for type-to-search (Python's
// SelectOverlay._find_search_match).
func (o *SelectOverlay) findSearchMatch(query string) *int {
	var bestMatch *int
	minimumIndex := -1
	lowerQuery := strings.ToLower(query)

	options := o.Options()
	for index, option := range options {
		if option == nil {
			continue
		}
		var lowerPrompt string
		switch prompt := option.Prompt.(type) {
		case string:
			lowerPrompt = strings.ToLower(prompt)
		case *rich.Text:
			if prompt == nil {
				continue
			}
			lowerPrompt = strings.ToLower(prompt.Plain())
		case rich.Text:
			lowerPrompt = strings.ToLower(prompt.Plain())
		default:
			continue
		}
		matchIndex := strings.Index(lowerPrompt, lowerQuery)
		if matchIndex != -1 && (minimumIndex == -1 || matchIndex < minimumIndex) {
			best := index
			bestMatch = &best
			minimumIndex = matchIndex
		}
	}
	return bestMatch
}

// ActionDismiss dismisses the overlay (Python's SelectOverlay.action_dismiss).
func (o *SelectOverlay) ActionDismiss() {
	o.PostMessage(NewSelectOverlayDismiss(false))
}

// OnBlur dismisses the overlay when it loses focus (Python's
// SelectOverlay._on_blur).
func (o *SelectOverlay) OnBlur(event *Blur) {
	o.PostMessage(NewSelectOverlayDismiss(true))
	o.SuppressClick()
}

// OnOptionListOptionSelected informs the parent when an option is selected
// (Python's SelectOverlay.on_option_list_option_selected).
func (o *SelectOverlay) OnOptionListOptionSelected(event *OptionListOptionSelected) {
	if event == nil {
		return
	}
	event.Stop()
	o.PostMessage(NewSelectOverlayUpdateSelection(event.OptionIndex))
}

// OnOptionListOptionHighlighted stops option list highlighted messages leaking
// (Python's SelectOverlay.on_option_list_option_highlighted).
func (o *SelectOverlay) OnOptionListOptionHighlighted(event *OptionListOptionHighlighted) {
	if event != nil {
		event.Stop()
	}
}

// ---------------------------------------------------------------------------
// Select
// ---------------------------------------------------------------------------

// SelectOption is a (prompt, value) pair used by Select (Python's SelectOption
// tuple type alias). Prompt is the content displayed for the option and Value
// is the value returned by Select.Value.
type SelectOption struct {
	// Prompt is the renderable displayed for the option.
	Prompt VisualType
	// Value is the value associated with the option.
	Value any
}

// SelectDefaultCSS is the DEFAULT_CSS of Select (Python's Select.DEFAULT_CSS).
const SelectDefaultCSS = `
    Select {
        height: auto;
        color: $foreground;

        &.-textual-compact {
            & > SelectCurrent {
                padding: 0 1 0 0;
                border: none !important;
            }
        }

        .up-arrow {
            display: none;
        }

        &:focus > SelectCurrent {
            border: tall $border;
            background-tint: $foreground 5%;
        }

        & > SelectOverlay {
            width: 1fr;
            display: none;
            height: auto;
            max-height: 12;
            overlay: screen;
            constrain: none inside;
            color: $foreground;
            border: tall $border-blurred;
            background: $surface;
            &:focus {
                background-tint: $foreground 5%;
            }
            & > .option-list--option {
                padding: 0 1;
            }
        }

        &.-expanded {
            .down-arrow {
                display: none;
            }
            .up-arrow {
                display: block;
            }
            & > SelectOverlay {
                display: block;
            }
        }

    }

    `

// selectBindings returns the BINDINGS of Select.
func selectBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "enter,down,space,up", Action: "show_overlay", Description: "Show menu", Show: false},
	}
}

// selectConfig holds the keyword arguments of Select.__init__ that are not
// Widget options.
type selectConfig struct {
	prompt       string
	allowBlank   bool
	value        any
	typeToSearch bool
	tooltip      any
	hasTooltip   bool
	compact      bool
}

// SelectOptionFunc configures a Select created with NewSelect (Python's
// prompt=, allow_blank=, value=, type_to_search=, tooltip= and compact=
// keyword arguments).
type SelectOptionFunc func(*selectConfig)

// WithSelectPrompt sets the prompt shown when no value is selected.
func WithSelectPrompt(prompt string) SelectOptionFunc {
	return func(config *selectConfig) { config.prompt = prompt }
}

// WithSelectAllowBlank enables or disables the ability to have no selection
// made.
func WithSelectAllowBlank(allowBlank bool) SelectOptionFunc {
	return func(config *selectConfig) { config.allowBlank = allowBlank }
}

// WithSelectValue sets the initial value. Use SelectNULL for no selection.
func WithSelectValue(value any) SelectOptionFunc {
	return func(config *selectConfig) { config.value = value }
}

// WithSelectTypeToSearch sets whether typing searches for options.
func WithSelectTypeToSearch(enabled bool) SelectOptionFunc {
	return func(config *selectConfig) { config.typeToSearch = enabled }
}

// WithSelectTooltip sets the tooltip.
func WithSelectTooltip(tooltip any) SelectOptionFunc {
	return func(config *selectConfig) {
		config.tooltip = tooltip
		config.hasTooltip = true
	}
}

// WithSelectCompact enables or disables compact (borderless) style.
func WithSelectCompact(compact bool) SelectOptionFunc {
	return func(config *selectConfig) { config.compact = compact }
}

// SelectChanged is posted when the select value was changed (Python's
// Select.Changed). It can be handled with an OnSelectChanged method.
type SelectChanged struct {
	Message
	// Select is the select widget.
	Select *Select
	// Value is the value of the Select when it changed.
	Value any
}

// NewSelectChanged creates a SelectChanged message.
func NewSelectChanged(selectWidget *Select, value any) *SelectChanged {
	message := &SelectChanged{Select: selectWidget, Value: value}
	InitMessage(message)
	return message
}

// Control returns the Select that sent the message (Python's Changed.control).
func (m *SelectChanged) Control() any {
	if m == nil {
		return nil
	}
	return m.Select
}

// Select is a widget to select from a list of possible options (Python's
// Select, a subclass of Vertical).
type Select struct {
	Vertical

	allowBlank   bool
	typeToSearch bool

	options     []SelectOption
	legalValues []any
	// valueCache mirrors Python's `_value` attribute (the last value written or
	// the initial value before the reactive is initialised).
	valueCache any

	expandedReactive *txreactive.Reactive[bool]
	promptReactive   *txreactive.Reactive[string]
	valueReactive    *txreactive.Reactive[any]
	compactReactive  *txreactive.Reactive[bool]

	current *SelectCurrent
	overlay *SelectOverlay
}

func init() {
	css := SelectDefaultCSS
	canFocus := true
	allowSelect := false
	RegisterWidgetClass(&Select{}, WidgetClassConfig{
		DefaultCSS:  &css,
		Bindings:    selectBindings(),
		CanFocus:    &canFocus,
		AllowSelect: &allowSelect,
	})
}

// Init initializes the embedded Select for a type that embeds it (Python's
// Select.__init__ hook for subclasses). It uses the default configuration:
// prompt "Select", allow_blank true, type_to_search true and no options.
func (s *Select) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.allowBlank = true
	s.typeToSearch = true
	s.valueCache = SelectNULL
	s.Widget.Init(owner, options...)
	s.bindSelectReactives()
	_ = s.SetPrompt("Select")
}

// NewSelect creates a Select widget.
//
// options are the (prompt, value) pairs to select from. Additional arguments
// may be WidgetOption values (name, id, classes, disabled, ...) or
// SelectOptionFunc values (prompt, allow_blank, value, type_to_search,
// tooltip, compact).
//
// NewSelect panics with an *EmptySelectError if no options are provided and
// allow_blank is false, mirroring Python raising EmptySelectError; use
// NewSelectChecked to receive the error instead.
func NewSelect(options []SelectOption, opts ...any) *Select {
	selectWidget, err := NewSelectChecked(options, opts...)
	if err != nil {
		panic(err)
	}
	return selectWidget
}

// NewSelectChecked creates a Select widget, returning an error instead of
// panicking when the options are invalid.
func NewSelectChecked(options []SelectOption, opts ...any) (*Select, error) {
	config := selectConfig{
		prompt:       "Select",
		allowBlank:   true,
		value:        SelectNULL,
		typeToSearch: true,
	}
	widgetOptions := make([]WidgetOption, 0, len(opts))
	for _, option := range opts {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case SelectOptionFunc:
			if value != nil {
				value(&config)
			}
		}
	}
	selectWidget := &Select{
		allowBlank:   config.allowBlank,
		typeToSearch: config.typeToSearch,
		valueCache:   config.value,
	}
	selectWidget.Widget.Init(selectWidget, widgetOptions...)
	selectWidget.bindSelectReactives()
	if config.hasTooltip {
		selectWidget.SetTooltip(config.tooltip)
	}
	if err := selectWidget.setupVariablesForOptions(options); err != nil {
		return selectWidget, err
	}
	_ = selectWidget.SetPrompt(config.prompt)
	_ = selectWidget.SetCompact(config.compact)
	return selectWidget, nil
}

// NewSelectFromValues creates a Select from an arbitrary list of values, using
// str(value) as the prompt for each option (Python's Select.from_values).
func NewSelectFromValues(values []any, opts ...any) *Select {
	options := make([]SelectOption, len(values))
	for index, value := range values {
		options[index] = SelectOption{Prompt: fmt.Sprint(value), Value: value}
	}
	return NewSelect(options, opts...)
}

// SelectFromValues is an alias of NewSelectFromValues.
func SelectFromValues(values []any, opts ...any) *Select {
	return NewSelectFromValues(values, opts...)
}

func (s *Select) bindSelectReactives() {
	s.expandedReactive = txreactive.NewVar(false, txreactive.WithReactiveInit(false))
	s.expandedReactive.Watch(func(oldValue, value bool) {
		s.dispatchWatchExpanded(value)
	})
	_ = s.expandedReactive.Bind(s, "expanded")

	s.promptReactive = txreactive.NewVar("Select")
	s.promptReactive.Watch(func(oldValue, value string) {
		s.dispatchWatchPrompt(value)
	})
	_ = s.promptReactive.Bind(s, "prompt")

	s.valueReactive = txreactive.NewVar[any](SelectNULL, txreactive.WithReactiveInit(false))
	s.valueReactive.Validate(func(value any) any {
		return s.dispatchValidateValue(value)
	})
	s.valueReactive.Watch(func(oldValue, value any) {
		s.dispatchWatchValue(value)
	})
	_ = s.valueReactive.Bind(s, "value")

	s.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	s.compactReactive.Watch(func(oldValue, value bool) {
		if s.overlay != nil {
			_ = s.overlay.SetCompact(value)
		}
	})
	_ = s.compactReactive.Bind(s, "compact")
}

// DOMCSSTypeName returns the CSS type name.
func (s *Select) DOMCSSTypeName() string { return "Select" }

// DOMBindings returns the bindings of Select.
func (s *Select) DOMBindings() []txbinding.BindingType { return selectBindings() }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (s *Select) DOMAllowSelect() bool { return false }

// DOMCanFocus returns can_focus=True.
func (s *Select) DOMCanFocus() bool { return true }

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// Expanded reports whether the overlay is shown (Python's expanded var).
func (s *Select) Expanded() bool { return s.expandedReactive.Get() }

// SetExpanded shows or hides the overlay.
func (s *Select) SetExpanded(expanded bool) error { return s.expandedReactive.Set(expanded) }

// ExpandedReactive returns the bound expanded reactive descriptor.
func (s *Select) ExpandedReactive() *txreactive.Reactive[bool] { return s.expandedReactive }

// Prompt returns the prompt shown when no value is selected (Python's prompt
// var).
func (s *Select) Prompt() string { return s.promptReactive.Get() }

// SetPrompt sets the prompt.
func (s *Select) SetPrompt(prompt string) error { return s.promptReactive.Set(prompt) }

// PromptReactive returns the bound prompt reactive descriptor.
func (s *Select) PromptReactive() *txreactive.Reactive[string] { return s.promptReactive }

// Value returns the current value (Python's value var). When no selection has
// been made this returns SelectNULL.
func (s *Select) Value() any { return s.valueReactive.Get() }

// SetValue sets the current value (Python's `select.value = value`).
//
// It returns an *InvalidSelectValueError when value is not one of the options.
func (s *Select) SetValue(value any) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if invalid, ok := recovered.(*InvalidSelectValueError); ok {
				err = invalid
				return
			}
			panic(recovered)
		}
	}()
	return s.valueReactive.Set(value)
}

// ValueReactive returns the bound value reactive descriptor.
func (s *Select) ValueReactive() *txreactive.Reactive[any] { return s.valueReactive }

// Compact reports whether compact (borderless) style is enabled (Python's
// compact reactive).
func (s *Select) Compact() bool { return s.compactReactive.Get() }

// SetCompact enables or disables compact style.
func (s *Select) SetCompact(compact bool) error { return s.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive descriptor.
func (s *Select) CompactReactive() *txreactive.Reactive[bool] { return s.compactReactive }

// AllowBlank reports whether the selection may be blank.
func (s *Select) AllowBlank() bool { return s.allowBlank }

// TypeToSearch reports whether typing searches for options.
func (s *Select) TypeToSearch() bool { return s.typeToSearch }

// Current returns the SelectCurrent child, if composed.
func (s *Select) Current() *SelectCurrent { return s.current }

// Overlay returns the SelectOverlay child, if composed.
func (s *Select) Overlay() *SelectOverlay { return s.overlay }

// Selection returns the currently selected item, or nil if nothing is
// selected (Python's selection property; unlike Value it never returns NULL).
func (s *Select) Selection() any {
	value := s.Value()
	if isSelectNull(value) {
		return nil
	}
	return value
}

// IsBlank reports whether the Select is blank (Python's is_blank).
func (s *Select) IsBlank() bool {
	return isSelectNull(s.Value())
}

// Clear clears the selection if allow_blank is true (Python's clear).
func (s *Select) Clear() error {
	if err := s.SetValue(SelectNULL); err != nil {
		var invalid *InvalidSelectValueError
		if errors.As(err, &invalid) {
			return NewInvalidSelectValueError("Can't clear selection if allow_blank is set to False.")
		}
		return err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Setup and validation
// ---------------------------------------------------------------------------

// setupVariablesForOptions sets up the options and legal values (Python's
// _setup_variables_for_options).
func (s *Select) setupVariablesForOptions(options []SelectOption) error {
	newOptions := make([]SelectOption, 0, len(options)+1)
	if s.allowBlank {
		newOptions = append(newOptions, SelectOption{Prompt: "", Value: SelectNULL})
	}
	newOptions = append(newOptions, options...)
	s.options = newOptions
	if len(s.options) == 0 {
		s.legalValues = nil
		return NewEmptySelectError("Select options cannot be empty if selection can't be blank.")
	}
	legalValues := make([]any, len(s.options))
	for index, option := range s.options {
		legalValues[index] = option.Value
	}
	s.legalValues = legalValues
	return nil
}

// setupOptionsRenderables sets up the Option renderables associated with the
// Select options (Python's _setup_options_renderables).
func (s *Select) setupOptionsRenderables() {
	options := make([]*Option, 0, len(s.options))
	for _, entry := range s.options {
		if isSelectNull(entry.Value) {
			options = append(options, NewOption(rich.NewText(s.Prompt(), rich.WithTextStyle("dim"))))
		} else {
			options = append(options, NewOption(entry.Prompt))
		}
	}
	overlay := s.overlay
	if overlay == nil {
		return
	}
	overlay.ClearOptions()
	contents := make([]OptionListContent, len(options))
	for index, option := range options {
		contents[index] = option
	}
	_, _ = overlay.AddOptions(contents)
}

// initSelectedOption initialises the selected option for the Select (Python's
// _init_selected_option).
func (s *Select) initSelectedOption(hint any) {
	if isSelectNull(hint) && !s.allowBlank {
		if len(s.options) > 0 {
			hint = s.options[0].Value
		}
	}
	_ = s.valueReactive.Set(hint)
}

// dispatchValidateValue invokes a subclass ValidateValue override when present.
func (s *Select) dispatchValidateValue(value any) any {
	if override, ok := s.outerSelf().(interface{ ValidateValue(any) any }); ok {
		return override.ValidateValue(value)
	}
	return s.ValidateValue(value)
}

// ValidateValue ensures the new value is a valid option (Python's
// _validate_value). It panics with *InvalidSelectValueError for illegal
// values.
func (s *Select) ValidateValue(value any) any {
	if !selectContainsValue(s.legalValues, value) {
		helpText := ""
		if value == nil {
			helpText = " Did you mean to use Select.clear()?"
		}
		panic(NewInvalidSelectValueError(fmt.Sprintf("Illegal select value %s.%s", selectValueRepr(value), helpText)))
	}
	return value
}

// dispatchWatchValue invokes a subclass WatchValue override when present.
func (s *Select) dispatchWatchValue(value any) {
	if override, ok := s.outerSelf().(interface{ WatchValue(any) }); ok {
		override.WatchValue(value)
		return
	}
	s.WatchValue(value)
}

// WatchValue updates the current value display when the value changes
// (Python's _watch_value).
func (s *Select) WatchValue(value any) {
	s.valueCache = value
	current := s.current
	if current == nil {
		// Widget not yet composed (or removed).
		return
	}
	if isSelectNull(value) {
		current.Update(SelectNULL)
	} else {
		for index, entry := range s.options {
			if selectValueEqual(entry.Value, value) {
				if s.overlay != nil {
					_ = s.overlay.SetHighlightedIndex(index)
				}
				current.Update(entry.Prompt)
				break
			}
		}
	}
	s.PostMessage(NewSelectChanged(s, value))
}

// dispatchWatchExpanded invokes a subclass WatchExpanded override when present.
func (s *Select) dispatchWatchExpanded(expanded bool) {
	if override, ok := s.outerSelf().(interface{ WatchExpanded(bool) }); ok {
		override.WatchExpanded(expanded)
		return
	}
	s.WatchExpanded(expanded)
}

// WatchExpanded displays or hides the overlay (Python's _watch_expanded).
func (s *Select) WatchExpanded(expanded bool) {
	overlay := s.overlay
	if overlay == nil {
		// The widget has likely been removed.
		return
	}
	_ = s.SetClass(expanded, "-expanded")
	if expanded {
		overlay.Focus(false)
		if isSelectNull(s.Value()) {
			overlay.Select(nil)
			if s.current != nil {
				_ = s.current.SetHasValue(false)
			}
		} else {
			value := s.Value()
			for index, entry := range s.options {
				if selectValueEqual(value, entry.Value) {
					overlay.Select(&index)
					break
				}
			}
			if s.current != nil {
				_ = s.current.SetHasValue(true)
			}
		}
	}
}

// dispatchWatchPrompt invokes a subclass WatchPrompt override when present.
func (s *Select) dispatchWatchPrompt(prompt string) {
	if override, ok := s.outerSelf().(interface{ WatchPrompt(string) }); ok {
		override.WatchPrompt(prompt)
		return
	}
	s.WatchPrompt(prompt)
}

// WatchPrompt updates the SelectCurrent placeholder and the blank option prompt
// (Python's _watch_prompt).
func (s *Select) WatchPrompt(prompt string) {
	if !s.IsMounted() {
		return
	}
	if s.current != nil {
		s.current.SetPlaceholder(prompt)
		if !s.allowBlank {
			return
		}
		if isSelectNull(s.Value()) {
			s.current.Update(SelectNULL)
		}
	}
	if !s.allowBlank {
		return
	}
	if s.overlay != nil {
		_, _ = s.overlay.ReplaceOptionPromptAtIndex(0, rich.NewText(prompt, rich.WithTextStyle("dim")))
	}
}

// ---------------------------------------------------------------------------
// Lifecycle and composition
// ---------------------------------------------------------------------------

// Compose composes Select with its current value display and overlay (Python's
// Select.compose).
func (s *Select) Compose() []any {
	current := NewSelectCurrent(s.Prompt())
	overlay := NewSelectOverlay(s.typeToSearch)
	s.current = current
	s.overlay = overlay
	// Python: SelectOverlay(...).data_bind(compact=Select.compact)
	_ = overlay.SetCompact(s.Compact())
	return []any{current, overlay}
}

// OnMount sets the initial values (Python's Select._on_mount).
func (s *Select) OnMount(event *Mount) {
	if s.current != nil {
		s.current.mounting = true
	}
	s.setupOptionsRenderables()
	s.initSelectedOption(s.valueCache)
	if s.current != nil {
		s.current.mounting = false
		if s.current.HasValue() {
			// The "-has-value" class changed during mount; schedule the
			// style update on the screen pump once the mount completes.
			if pump := screenPumpOf(s.Screen()); pump != nil {
				pump.CallLater(func() {
					if s.current != nil {
						s.current.UpdateNodeStyles()
					}
				})
			}
		}
	}
}

// SetOptions sets the options for the Select (Python's set_options).
//
// This resets the selection. The selection will be empty, if allowed, otherwise
// the first valid option is picked.
func (s *Select) SetOptions(options []SelectOption) error {
	if err := s.setupVariablesForOptions(options); err != nil {
		return err
	}
	s.setupOptionsRenderables()
	s.initSelectedOption(SelectNULL)
	return nil
}

// ---------------------------------------------------------------------------
// Messages and actions
// ---------------------------------------------------------------------------

// OnSelectCurrentToggle shows the overlay when toggled (Python's
// Select._select_current_toggle).
func (s *Select) OnSelectCurrentToggle(event *SelectCurrentToggle) {
	if event != nil {
		event.Stop()
	}
	_ = s.SetExpanded(!s.Expanded())
}

// OnSelectOverlayDismiss dismisses the overlay (Python's
// Select._select_overlay_dismiss).
func (s *Select) OnSelectOverlayDismiss(event *SelectOverlayDismiss) {
	if event != nil {
		event.Stop()
	}
	_ = s.SetExpanded(false)
	if event == nil || !event.LostFocus {
		// If the overlay didn't lose focus, we want to re-focus the select.
		s.Focus()
	}
}

// OnSelectOverlayUpdateSelection updates the current selection (Python's
// Select._update_selection).
func (s *Select) OnSelectOverlayUpdateSelection(event *SelectOverlayUpdateSelection) {
	if event == nil {
		return
	}
	event.Stop()
	if event.OptionIndex < 0 || event.OptionIndex >= len(s.options) {
		return
	}
	value := s.options[event.OptionIndex].Value
	if !selectValueEqual(value, s.Value()) {
		_ = s.SetValue(value)
	}
	s.Focus()
	_ = s.SetExpanded(false)
}

// ActionShowOverlay shows the overlay (Python's action_show_overlay).
func (s *Select) ActionShowOverlay() {
	if s.current != nil {
		_ = s.current.SetHasValue(true)
	}
	_ = s.SetExpanded(true)
	// If we haven't opened the overlay yet, highlight the first option.
	if s.overlay != nil && s.overlay.Highlighted() == nil {
		s.overlay.ActionFirst()
	}
}

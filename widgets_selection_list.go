package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_selection_list.go is a faithful Go port of
// textual/widgets/_selection_list.py (and the re-export shim
// textual/widgets/selection_list.py).
//
// SelectionList is an OptionList whose entries are Selection options, each
// displayed with a checkbox-like button in a four cell left gutter. Toggling
// options maintains an ordered collection of selected values and emits
// SelectionList messages which wrap the OptionList events.
//
// Go conventions:
//   - Python's nested `Selection` class is named SelectionListSelection to
//     avoid colliding with the core text Selection type. It embeds Option by
//     value and adds Value and InitialState fields. Construct one with
//     NewSelectionListSelection or a struct literal.
//   - Tuple selection inputs are represented by []any slices of length 2 or 3:
//     {prompt, value} or {prompt, value, initial_state}. `[][]any` and typed
//     slices of selections are also accepted by NewSelectionList; AddOptions
//     takes a []any where each element is a selection or a []any tuple.
//   - Python's SelectionError is the error type *SelectionError; constructors
//     return it from NewSelectionListChecked / the mutator methods, and the
//     convenience constructor NewSelectionList panics on invalid input.
//   - Python's SelectionMessage / SelectionHighlighted / SelectionToggled /
//     SelectedChanged messages are SelectionListSelectionMessage,
//     SelectionListSelectionHighlighted, SelectionListSelectionToggled and
//     SelectionListSelectedChanged. Handler names match Python
//     (on_selection_list_selection_highlighted, ...).
//   - OptionList's unexported getLeftGutterWidth() is not virtual, so
//     SelectionList maintains its own gutter-aware line cache, option
//     rendering, RenderLine/RenderLines and GetContentWidth (a four cell left
//     gutter, like Python's _get_left_gutter_width override).
//   - Python async handlers are synchronous Go methods.

import (
	"fmt"
	"strings"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// SelectionError
// ---------------------------------------------------------------------------

// SelectionError is returned when a selection is badly formed (Python's
// SelectionError, a TypeError subclass).
type SelectionError struct {
	Message string
}

// NewSelectionError creates a SelectionError.
func NewSelectionError(message string) *SelectionError { return &SelectionError{Message: message} }

// Error implements the error interface.
func (e *SelectionError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// SelectionListSelection
// ---------------------------------------------------------------------------

// SelectionListSelection is an option with an associated value and initial
// selected state (Python's SelectionList.Selection, a subclass of Option).
type SelectionListSelection struct {
	Option

	// Value is the value associated with the selection (Python's `value`).
	Value any
	// InitialState is the initial selected state (Python's `initial_state`).
	InitialState bool
}

// SelectionListSelectionOption configures a SelectionListSelection created by
// NewSelectionListSelection.
type SelectionListSelectionOption func(*SelectionListSelection)

// WithSelectionListSelectionInitialState sets the initial selected state.
func WithSelectionListSelectionInitialState(initialState bool) SelectionListSelectionOption {
	return func(selection *SelectionListSelection) { selection.InitialState = initialState }
}

// WithSelectionListSelectionID sets the option ID.
func WithSelectionListSelectionID(id string) SelectionListSelectionOption {
	return func(selection *SelectionListSelection) {
		value := id
		selection.ID = &value
	}
}

// WithSelectionListSelectionDisabled sets whether the selection is disabled.
func WithSelectionListSelectionDisabled(disabled bool) SelectionListSelectionOption {
	return func(selection *SelectionListSelection) { selection.Disabled = disabled }
}

// NewSelectionListSelection creates a SelectionListSelection (Python's
// Selection(prompt, value, initial_state=False, id=None, disabled=False)).
//
// Like Python, the prompt must be a str, *rich.Text, or *Content; it is
// converted with Content.from_text and reduced to its first line. Invalid
// prompts panic with the conversion error (use the SelectionList constructors
// or AddOptions to receive errors).
func NewSelectionListSelection(prompt VisualType, value any, options ...SelectionListSelectionOption) *SelectionListSelection {
	selection, err := newSelectionListSelection(prompt, value, options...)
	if err != nil {
		panic(err)
	}
	return selection
}

// newSelectionListSelection is the error-returning form of
// NewSelectionListSelection.
func newSelectionListSelection(prompt VisualType, value any, options ...SelectionListSelectionOption) (*SelectionListSelection, error) {
	converted, err := selectionListSelectionPrompt(prompt)
	if err != nil {
		return nil, err
	}
	selection := &SelectionListSelection{
		Option: Option{Prompt: converted},
		Value:  value,
	}
	for _, option := range options {
		if option != nil {
			option(selection)
		}
	}
	return selection, nil
}

// selectionListSelectionPrompt implements Python Selection's
// `Content.from_text(prompt).split()[0]`.
func selectionListSelectionPrompt(prompt VisualType) (VisualType, error) {
	content, err := ContentFromText(prompt)
	if err != nil {
		return nil, err
	}
	if content == nil {
		content = EmptyContent()
	}
	lines := content.Split("\n")
	if len(lines) == 0 {
		return EmptyContent(), nil
	}
	return lines[0], nil
}

// IsSelection reports whether the value is a selection option.
func (s *SelectionListSelection) IsSelection() bool { return s != nil }

// ---------------------------------------------------------------------------
// CSS, bindings and component classes
// ---------------------------------------------------------------------------

// SelectionListDefaultCSS is the DEFAULT_CSS of SelectionList (Python's
// SelectionList.DEFAULT_CSS).
const SelectionListDefaultCSS = `
    SelectionList {
        height: auto;
        text-wrap: nowrap;
        text-overflow: ellipsis;

        & > .selection-list--button {
            color: $panel-darken-2;
            background: $panel;
        }

        & > .selection-list--button-highlighted {
            color: $panel-darken-2;
            background: $panel;
        }

        & > .selection-list--button-selected {
            color: $text-success;
            background: $panel;
        }

        & > .selection-list--button-selected-highlighted {
            color: $text-success;
            background: $panel;
        }

    }
    `

// Component classes exposed by SelectionList.
const (
	SelectionListButtonComponent                    = "selection-list--button"
	SelectionListButtonSelectedComponent            = "selection-list--button-selected"
	SelectionListButtonHighlightedComponent         = "selection-list--button-highlighted"
	SelectionListButtonSelectedHighlightedComponent = "selection-list--button-selected-highlighted"
)

// SelectionList gutter/checkbox characters (Python's ToggleButton.BUTTON_*).
const (
	selectionListButtonLeft  = "▐"
	selectionListButtonInner = "X"
	selectionListButtonRight = "▌"
	selectionListGutterWidth = 4 // len(BUTTON_LEFT + BUTTON_INNER + BUTTON_RIGHT + " ")
)

func selectionListComponentClasses() []string {
	return []string{
		SelectionListButtonComponent,
		SelectionListButtonSelectedComponent,
		SelectionListButtonHighlightedComponent,
		SelectionListButtonSelectedHighlightedComponent,
	}
}

func selectionListBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("space", "select", txbinding.WithBindingDescription("Toggle option"), txbinding.WithBindingShow(false)),
	}
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

// SelectionListSelectionMessage is the base class for SelectionList selection
// messages (Python's SelectionList.SelectionMessage).
type SelectionListSelectionMessage struct {
	Message
	// SelectionList is the selection list that sent the message.
	SelectionList *SelectionList
	// Selection is the highlighted/toggled selection.
	Selection *SelectionListSelection
	// SelectionIndex is the index of the selection the message relates to.
	SelectionIndex int
}

// Control returns the selection list that sent the message (an alias for
// SelectionList).
func (m *SelectionListSelectionMessage) Control() any {
	if m == nil {
		return nil
	}
	return m.SelectionList
}

// SelectionListSelectionHighlighted is posted when a selection is highlighted
// (Python's SelectionList.SelectionHighlighted).
type SelectionListSelectionHighlighted struct {
	SelectionListSelectionMessage
}

// NewSelectionListSelectionHighlighted constructs a SelectionHighlighted
// message.
func NewSelectionListSelectionHighlighted(selectionList *SelectionList, index int) *SelectionListSelectionHighlighted {
	message := &SelectionListSelectionHighlighted{
		SelectionListSelectionMessage: newSelectionListSelectionMessage(selectionList, index),
	}
	InitMessage(message)
	return message
}

// SelectionListSelectionToggled is posted when a selection is explicitly
// toggled (Python's SelectionList.SelectionToggled).
type SelectionListSelectionToggled struct {
	SelectionListSelectionMessage
}

// NewSelectionListSelectionToggled constructs a SelectionToggled message.
func NewSelectionListSelectionToggled(selectionList *SelectionList, index int) *SelectionListSelectionToggled {
	message := &SelectionListSelectionToggled{
		SelectionListSelectionMessage: newSelectionListSelectionMessage(selectionList, index),
	}
	InitMessage(message)
	return message
}

// newSelectionListSelectionMessage builds the common selection message data.
func newSelectionListSelectionMessage(selectionList *SelectionList, index int) SelectionListSelectionMessage {
	message := SelectionListSelectionMessage{
		SelectionList:  selectionList,
		SelectionIndex: index,
	}
	if selectionList != nil {
		if selection, err := selectionList.GetOptionAtIndex(index); err == nil {
			message.Selection = selection
		}
	}
	return message
}

// SelectionListSelectedChanged is posted when the collection of selected values
// changes (Python's SelectionList.SelectedChanged).
type SelectionListSelectedChanged struct {
	Message
	// SelectionList is the SelectionList that sent the message.
	SelectionList *SelectionList
}

// NewSelectionListSelectedChanged constructs a SelectedChanged message.
func NewSelectionListSelectedChanged(selectionList *SelectionList) *SelectionListSelectedChanged {
	message := &SelectionListSelectedChanged{SelectionList: selectionList}
	InitMessage(message)
	return message
}

// Control returns the selection list that sent the message.
func (m *SelectionListSelectedChanged) Control() any {
	if m == nil {
		return nil
	}
	return m.SelectionList
}

// Compile-time checks that the messages implement MessageItem.
var (
	_ MessageItem = (*SelectionListSelectionMessage)(nil)
	_ MessageItem = (*SelectionListSelectionHighlighted)(nil)
	_ MessageItem = (*SelectionListSelectionToggled)(nil)
	_ MessageItem = (*SelectionListSelectedChanged)(nil)
)

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

// selectionListConfig holds the keyword arguments of SelectionList.__init__.
type selectionListConfig struct {
	compact bool
}

// SelectionListOption configures a SelectionList created with NewSelectionList.
type SelectionListOption func(*selectionListConfig)

// WithSelectionListCompact enables or disables the compact style (Python's
// compact argument). Note that WidgetOption values (name, id, classes,
// disabled) are also accepted by NewSelectionList.
func WithSelectionListCompact(compact bool) SelectionListOption {
	return func(config *selectionListConfig) { config.compact = compact }
}

// ---------------------------------------------------------------------------
// SelectionList
// ---------------------------------------------------------------------------

// SelectionList is a vertical selection list that allows making multiple
// selections (Python's SelectionList, a subclass of OptionList).
type SelectionList struct {
	OptionList

	stateMu sync.Mutex

	selectedSet       map[any]struct{}
	selectedOrder     []any
	values            map[any]int
	selectionByOption map[*Option]*SelectionListSelection
	sendMessages      bool
	suppressChanged   int

	// lastHighlighted records the last highlight index delivered as a
	// SelectionHighlighted message. The OptionList highlighted reactive stores a
	// *int, and Go's reactive equality compares pointer identity, so
	// re-assigning an equal index fires a watcher in Go where Python's int
	// equality would not. Deduplicating consecutive equal indexes restores
	// Python behaviour.
	lastHighlighted *int
}

func init() {
	css := SelectionListDefaultCSS
	canFocus := true
	allowSelect := false
	RegisterWidgetClass(&SelectionList{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         selectionListBindings(),
		ComponentClasses: selectionListComponentClasses(),
		CanFocus:         &canFocus,
		AllowSelect:      &allowSelect,
	})
	RegisterMessageMeta((*SelectionListSelectionHighlighted)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_selection_list_selection_highlighted",
	})
	RegisterMessageMeta((*SelectionListSelectionToggled)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_selection_list_selection_toggled",
	})
	RegisterMessageMeta((*SelectionListSelectedChanged)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_selection_list_selected_changed",
	})
}

// NewSelectionList creates a SelectionList.
//
// Each argument may be a SelectionListSelection, a SelectionListSelection
// value, a []any tuple of {prompt, value} or {prompt, value, initial_state},
// a [][]any / []*SelectionListSelection / []SelectionListSelection of
// selections, a SelectionListOption (e.g. WithSelectionListCompact), or a
// WidgetOption (name, id, classes, disabled). Invalid selections panic with an
// *SelectionError; use NewSelectionListChecked to receive the error instead.
func NewSelectionList(options ...any) *SelectionList {
	list, err := NewSelectionListChecked(options...)
	if err != nil {
		panic(err)
	}
	return list
}

// NewSelectionListChecked creates a SelectionList, returning a *SelectionError
// for badly formed selections.
func NewSelectionListChecked(options ...any) (*SelectionList, error) {
	config := selectionListConfig{}
	widgetOptions := make([]WidgetOption, 0)
	items := make([]any, 0)
	for _, option := range options {
		switch value := option.(type) {
		case nil:
			items = append(items, nil)
		case SelectionListOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case *SelectionListSelection:
			items = append(items, value)
		case SelectionListSelection:
			items = append(items, value)
		case []any:
			items = append(items, value)
		case [][]any:
			for _, tuple := range value {
				items = append(items, tuple)
			}
		case []*SelectionListSelection:
			for _, selection := range value {
				items = append(items, selection)
			}
		case []SelectionListSelection:
			for index := range value {
				items = append(items, value[index])
			}
		default:
			items = append(items, value)
		}
	}

	list := &SelectionList{
		selectedSet:       map[any]struct{}{},
		values:            map[any]int{},
		selectionByOption: map[*Option]*SelectionListSelection{},
	}
	if err := list.initSelectionList(list, items, widgetOptions, config); err != nil {
		return nil, err
	}
	return list, nil
}

// Init initializes an embedded SelectionList for types embedding it.
func (m *SelectionList) Init(owner any, options ...WidgetOption) {
	m.selectedSet = map[any]struct{}{}
	m.values = map[any]int{}
	m.selectionByOption = map[*Option]*SelectionListSelection{}
	if err := m.initSelectionList(owner, nil, options, selectionListConfig{}); err != nil {
		panic(err)
	}
}

// initSelectionList initializes m for owner (normally m itself).
func (m *SelectionList) initSelectionList(owner any, items []any, widgetOptions []WidgetOption, config selectionListConfig) error {
	if owner == nil {
		owner = m
	}

	// SelectionList.__init__: build selection options first (which registers
	// any initially selected values).
	selections := make([]*SelectionListSelection, 0, len(items))
	for _, item := range items {
		selection, err := m.makeSelection(item)
		if err != nil {
			return err
		}
		selections = append(selections, selection)
	}
	m.stateMu.Lock()
	for index, selection := range selections {
		m.values[selection.Value] = index
	}
	m.stateMu.Unlock()

	// OptionList.__init__ internals, with owner set to the SelectionList.
	m.initOptionListEmbedded(owner, widgetOptions)

	// Python's OptionList.__init__ calls self.add_options(content), which
	// dispatches to SelectionList.add_options.
	if len(selections) > 0 {
		content := make([]any, len(selections))
		for index, selection := range selections {
			content[index] = selection
		}
		if _, err := m.AddOptions(content); err != nil {
			return err
		}
		m.OptionList.ActionFirst()
	}

	// SelectionList.__init__ sets compact after the OptionList constructor.
	_ = m.OptionList.SetCompact(config.compact)
	return nil
}

// initOptionListEmbedded initializes the embedded OptionList (mirroring
// initOptionList) with the given widget options.
func (m *SelectionList) initOptionListEmbedded(owner any, widgetOptions []WidgetOption) {
	m.OptionList.markup = true
	m.OptionList.idToOption = map[string]*Option{}
	m.OptionList.optionToIndex = map[*Option]int{}
	m.OptionList.optionRenderCache = txpycompat.NewLRUCache[optionRenderCacheKey, []*txrender.Strip](1024 * 2)
	m.OptionList.lineCache = newOptionListLineCache()
	m.OptionList.Widget.Init(owner, widgetOptions...)

	m.OptionList.highlightedReactive = txreactive.NewReactive[*int](nil)
	m.OptionList.highlightedReactive.Validate(func(value *int) *int {
		return m.OptionList.dispatchValidateHighlighted(value)
	})
	m.OptionList.highlightedReactive.Watch(func(oldValue, value *int) {
		m.OptionList.dispatchWatchHighlighted(value)
	})
	_ = m.OptionList.highlightedReactive.Bind(&m.OptionList, "highlighted")

	m.OptionList.mouseHoveringOverReactive = txreactive.NewReactive[*int](nil)
	_ = m.OptionList.mouseHoveringOverReactive.Bind(&m.OptionList, "_mouse_hovering_over")

	m.OptionList.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	_ = m.OptionList.compactReactive.Bind(&m.OptionList, "compact")
	_ = m.OptionList.compactReactive.Set(false)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (m *SelectionList) DOMCSSTypeName() string { return "SelectionList" }

// DOMDefaultCSS returns the DEFAULT_CSS of SelectionList.
func (m *SelectionList) DOMDefaultCSS() string { return SelectionListDefaultCSS }

// DOMBindings returns the BINDINGS of SelectionList (the space binding; the
// OptionList bindings are merged from the base class).
func (m *SelectionList) DOMBindings() []txbinding.BindingType { return selectionListBindings() }

// DOMComponentClasses returns the COMPONENT_CLASSES of SelectionList.
func (m *SelectionList) DOMComponentClasses() []string { return selectionListComponentClasses() }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (m *SelectionList) DOMAllowSelect() bool { return false }

// SetHighlighted sets the highlighted option index (Python's highlighted
// reactive setter, inherited from OptionList). It resets the highlight message
// de-duplication tracking when the highlight is cleared.
func (m *SelectionList) SetHighlighted(highlighted *int) error {
	err := m.OptionList.SetHighlighted(highlighted)
	if highlighted == nil {
		m.resetHighlightTracking()
	}
	return err
}

// resetHighlightTracking forgets the last delivered highlight index.
func (m *SelectionList) resetHighlightTracking() {
	if m == nil {
		return
	}
	m.stateMu.Lock()
	m.lastHighlighted = nil
	m.stateMu.Unlock()
}

// ---------------------------------------------------------------------------
// Selection state
// ---------------------------------------------------------------------------

// Selected returns the selected values in selection order (Python's selected
// property).
func (m *SelectionList) Selected() []any {
	if m == nil {
		return nil
	}
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return append([]any(nil), m.selectedOrder...)
}

// SelectedValues returns a copy of the selected values (alias for Selected).
func (m *SelectionList) SelectedValues() []any { return m.Selected() }

// selectionValue extracts a value from a selection or value argument.
func selectionValue(selection any) any {
	switch typed := selection.(type) {
	case *SelectionListSelection:
		if typed != nil {
			return typed.Value
		}
		return nil
	case SelectionListSelection:
		return typed.Value
	default:
		return selection
	}
}

// selectValue marks value as selected, posting a changed message when newly
// selected (Python's _select).
func (m *SelectionList) selectValue(value any) bool {
	m.stateMu.Lock()
	if _, selected := m.selectedSet[value]; selected {
		m.stateMu.Unlock()
		return false
	}
	m.selectedSet[value] = struct{}{}
	m.selectedOrder = append(m.selectedOrder, value)
	m.stateMu.Unlock()
	m.messageChanged()
	return true
}

// Select marks the given selection or value as selected (Python's select).
func (m *SelectionList) Select(selection any) *SelectionList {
	if m.selectValue(selectionValue(selection)) {
		m.Refresh()
	}
	return m
}

// SelectAll selects all items (Python's select_all).
func (m *SelectionList) SelectAll() *SelectionList {
	return m.applyToAll(m.selectValue)
}

// deselectValue marks value as not selected (Python's _deselect).
func (m *SelectionList) deselectValue(value any) bool {
	m.stateMu.Lock()
	if _, selected := m.selectedSet[value]; !selected {
		m.stateMu.Unlock()
		return false
	}
	delete(m.selectedSet, value)
	for index, existing := range m.selectedOrder {
		if existing == value {
			m.selectedOrder = append(m.selectedOrder[:index], m.selectedOrder[index+1:]...)
			break
		}
	}
	m.stateMu.Unlock()
	m.messageChanged()
	return true
}

// Deselect marks the given selection or value as not selected (Python's
// deselect).
func (m *SelectionList) Deselect(selection any) *SelectionList {
	if m.deselectValue(selectionValue(selection)) {
		m.Refresh()
	}
	return m
}

// DeselectAll deselects all items (Python's deselect_all).
func (m *SelectionList) DeselectAll() *SelectionList {
	return m.applyToAll(m.deselectValue)
}

// toggleValue toggles the selection state of value and posts a toggled message
// (Python's _toggle).
func (m *SelectionList) toggleValue(value any) bool {
	m.stateMu.Lock()
	_, selected := m.selectedSet[value]
	m.stateMu.Unlock()
	if selected {
		m.deselectValue(value)
	} else {
		m.selectValue(value)
	}
	m.stateMu.Lock()
	index, known := m.values[value]
	m.stateMu.Unlock()
	if known {
		m.messageToggled(index)
	}
	return true
}

// Toggle toggles the selected state of the given selection or value (Python's
// toggle).
func (m *SelectionList) Toggle(selection any) *SelectionList {
	m.toggleValue(selectionValue(selection))
	m.Refresh()
	return m
}

// ToggleAll toggles all items (Python's toggle_all).
func (m *SelectionList) ToggleAll() *SelectionList {
	return m.applyToAll(m.toggleValue)
}

// applyToAll applies a state change to all selections, posting a single
// SelectedChanged message if anything changed (Python's _apply_to_all).
func (m *SelectionList) applyToAll(stateChange func(any) bool) *SelectionList {
	values := m.selectionValues()
	changed := false
	m.stateMu.Lock()
	m.suppressChanged++
	m.stateMu.Unlock()
	for _, value := range values {
		if stateChange(value) {
			changed = true
		}
	}
	m.stateMu.Lock()
	m.suppressChanged--
	m.stateMu.Unlock()
	if changed {
		m.messageChanged()
	}
	m.Refresh()
	return m
}

// selectionValues returns the values of all selections in option order.
func (m *SelectionList) selectionValues() []any {
	options := m.OptionList.Options()
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	values := make([]any, 0, len(options))
	for _, option := range options {
		if selection := m.selectionByOption[option]; selection != nil {
			values = append(values, selection.Value)
		}
	}
	return values
}

// messageChanged posts a SelectedChanged message if messages may be sent
// (Python's _message_changed).
func (m *SelectionList) messageChanged() {
	m.stateMu.Lock()
	send := m.sendMessages && m.suppressChanged == 0
	m.stateMu.Unlock()
	if !send {
		return
	}
	message := NewSelectionListSelectedChanged(m)
	message.SetSender(&m.MessagePump)
	m.PostMessage(message)
}

// messageToggled posts a SelectionToggled message if messages may be sent
// (Python's _message_toggled).
func (m *SelectionList) messageToggled(optionIndex int) {
	m.stateMu.Lock()
	send := m.sendMessages
	m.stateMu.Unlock()
	if !send {
		return
	}
	message := NewSelectionListSelectionToggled(m, optionIndex)
	message.SetSender(&m.MessagePump)
	m.PostMessage(message)
}

// toggleHighlightedSelection toggles the highlighted selection if there is one
// (Python's _toggle_highlighted_selection).
func (m *SelectionList) toggleHighlightedSelection() {
	highlighted := m.OptionList.Highlighted()
	if highlighted == nil {
		return
	}
	selection, err := m.GetOptionAtIndex(*highlighted)
	if err != nil || selection == nil {
		return
	}
	m.Toggle(selection)
}

// ---------------------------------------------------------------------------
// Options management
// ---------------------------------------------------------------------------

// makeSelection converts incoming selection data into a SelectionListSelection
// (Python's _make_selection).
func (m *SelectionList) makeSelection(item any) (*SelectionListSelection, error) {
	var selection *SelectionListSelection
	switch value := item.(type) {
	case *SelectionListSelection:
		if value == nil {
			return nil, NewSelectionError("Only Selection or a prompt/value tuple is supported in SelectionList")
		}
		selection = value
	case SelectionListSelection:
		copied := value
		selection = &copied
	case []any:
		var initialState bool
		switch len(value) {
		case 2:
			initialState = false
		case 3:
			flag, ok := value[2].(bool)
			if !ok {
				return nil, NewSelectionError(fmt.Sprintf("Expected a bool initial state, got %T", value[2]))
			}
			initialState = flag
		default:
			return nil, NewSelectionError(fmt.Sprintf("Expected 2 or 3 values, got %d", len(value)))
		}
		created, err := newSelectionListSelection(value[0], value[1], WithSelectionListSelectionInitialState(initialState))
		if err != nil {
			return nil, NewSelectionError(err.Error())
		}
		selection = created
	default:
		return nil, NewSelectionError("Only Selection or a prompt/value tuple is supported in SelectionList")
	}
	if selection.InitialState {
		m.selectValue(selection.Value)
	}
	return selection, nil
}

// AddOptions adds new selection options to the end of the list (Python's
// add_options). Each item must be a *SelectionListSelection (or value) or a
// []any tuple; other types produce a *SelectionError.
func (m *SelectionList) AddOptions(items []any) (*SelectionList, error) {
	cleaned := make([]*SelectionListSelection, 0, len(items))
	for _, item := range items {
		selection, err := m.makeSelection(item)
		if err != nil {
			return m, err
		}
		cleaned = append(cleaned, selection)
	}

	start := m.OptionList.OptionCount()
	m.stateMu.Lock()
	for index, selection := range cleaned {
		m.values[selection.Value] = start + index
	}
	m.stateMu.Unlock()

	content := make([]any, len(cleaned))
	for index, selection := range cleaned {
		content[index] = &selection.Option
	}
	if _, err := m.OptionList.AddOptions(content); err != nil {
		return m, err
	}

	m.stateMu.Lock()
	for _, selection := range cleaned {
		m.selectionByOption[&selection.Option] = selection
	}
	m.stateMu.Unlock()

	m.selectionUpdateLines()
	return m, nil
}

// AddOption adds a new selection option to the end of the list (Python's
// add_option).
func (m *SelectionList) AddOption(item any) (*SelectionList, error) {
	return m.AddOptions([]any{item})
}

// ClearOptions clears the content of the selection list (Python's
// clear_options), clearing the selected values as well.
func (m *SelectionList) ClearOptions() *SelectionList {
	m.stateMu.Lock()
	m.selectedSet = map[any]struct{}{}
	m.selectedOrder = nil
	m.values = map[any]int{}
	m.selectionByOption = map[*Option]*SelectionListSelection{}
	m.lastHighlighted = nil
	m.stateMu.Unlock()
	m.OptionList.ClearOptions()
	m.selectionUpdateLines()
	return m
}

// SetOptions sets options, potentially clearing existing options (Python's
// inherited set_options, dispatching through SelectionList.add_options).
func (m *SelectionList) SetOptions(items []any) (*SelectionList, error) {
	m.OptionList.mu.Lock()
	m.OptionList.options = m.OptionList.options[:0]
	m.OptionList.lineCache.clear()
	clear(m.OptionList.idToOption)
	clear(m.OptionList.optionToIndex)
	m.OptionList.mu.Unlock()
	m.OptionList.optionRenderCache.Clear()
	m.stateMu.Lock()
	m.selectionByOption = map[*Option]*SelectionListSelection{}
	m.lastHighlighted = nil
	m.stateMu.Unlock()
	_ = m.OptionList.SetHighlighted(nil)
	_ = m.OptionList.SetScrollY(0)
	return m.AddOptions(items)
}

// RemoveOption removes the option with the given ID (Python's inherited
// remove_option).
func (m *SelectionList) RemoveOption(optionID string) (*SelectionList, error) {
	if _, err := m.OptionList.RemoveOption(optionID); err != nil {
		return m, err
	}
	if m.OptionList.Highlighted() == nil {
		m.resetHighlightTracking()
	}
	m.selectionUpdateLines()
	return m, nil
}

// RemoveOptionAtIndex removes the option at the given index (Python's
// inherited remove_option_at_index).
func (m *SelectionList) RemoveOptionAtIndex(index int) (*SelectionList, error) {
	if _, err := m.OptionList.RemoveOptionAtIndex(index); err != nil {
		return m, err
	}
	if m.OptionList.Highlighted() == nil {
		m.resetHighlightTracking()
	}
	m.selectionUpdateLines()
	return m, nil
}

// ReplaceOptionPrompt replaces the prompt of the option with the given ID.
func (m *SelectionList) ReplaceOptionPrompt(optionID string, prompt VisualType) (*SelectionList, error) {
	if _, err := m.OptionList.ReplaceOptionPrompt(optionID, prompt); err != nil {
		return m, err
	}
	m.selectionUpdateLines()
	return m, nil
}

// ReplaceOptionPromptAtIndex replaces the prompt of the option at the given
// index.
func (m *SelectionList) ReplaceOptionPromptAtIndex(index int, prompt VisualType) (*SelectionList, error) {
	if _, err := m.OptionList.ReplaceOptionPromptAtIndex(index, prompt); err != nil {
		return m, err
	}
	m.selectionUpdateLines()
	return m, nil
}

// selectionForOption returns the SelectionListSelection wrapping option.
func (m *SelectionList) selectionForOption(option *Option) *SelectionListSelection {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return m.selectionByOption[option]
}

// GetOptionAtIndex gets the selection option at the given index (Python's
// get_option_at_index, returning a Selection).
func (m *SelectionList) GetOptionAtIndex(index int) (*SelectionListSelection, error) {
	option, err := m.OptionList.GetOptionAtIndex(index)
	if err != nil {
		return nil, err
	}
	selection := m.selectionForOption(option)
	if selection == nil {
		return nil, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an index of %d", index))
	}
	return selection, nil
}

// GetOption gets the selection option with the given ID (Python's get_option,
// returning a Selection).
func (m *SelectionList) GetOption(optionID string) (*SelectionListSelection, error) {
	option, err := m.OptionList.GetOption(optionID)
	if err != nil {
		return nil, err
	}
	selection := m.selectionForOption(option)
	if selection == nil {
		return nil, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an ID of %q", optionID))
	}
	return selection, nil
}

// PreRemoveOption is a hook called prior to removing an option (Python's
// _pre_remove_option). It deselects the value, removes it from the value to
// index mapping and decrements the indexes of following options.
func (m *SelectionList) PreRemoveOption(option *Option, index int) {
	selection := m.selectionForOption(option)
	if selection == nil {
		return
	}
	m.deselectValue(selection.Value)
	m.stateMu.Lock()
	delete(m.values, selection.Value)
	for value, optionIndex := range m.values {
		if optionIndex > index {
			m.values[value] = optionIndex - 1
		}
	}
	delete(m.selectionByOption, option)
	m.stateMu.Unlock()
}

// ---------------------------------------------------------------------------
// Event handlers
// ---------------------------------------------------------------------------

// OnMount enables message sending once the DOM is ready (Python's
// SelectionList._on_mount). The base OptionList.OnMount also runs and updates
// lines; a deferred update corrects the gutter-aware line cache.
func (m *SelectionList) OnMount(event *Mount) {
	m.stateMu.Lock()
	m.sendMessages = true
	m.stateMu.Unlock()
	m.selectionUpdateLines()
	m.CallLater(func() { m.selectionUpdateLines() })
}

// OnShow updates the line cache before OptionList.OnShow scrolls to the
// highlight (Python inherits OptionList.on_show).
func (m *SelectionList) OnShow() {
	m.selectionUpdateLines()
}

// OnOptionListOptionHighlighted wraps OptionList's Highlighted message as a
// SelectionList.SelectionHighlighted message (Python's
// _on_option_list_option_highlighted).
func (m *SelectionList) OnOptionListOptionHighlighted(event *OptionListOptionHighlighted) {
	if event == nil {
		return
	}
	event.Stop()
	m.stateMu.Lock()
	if m.lastHighlighted != nil && *m.lastHighlighted == event.OptionIndex {
		m.stateMu.Unlock()
		return
	}
	index := event.OptionIndex
	m.lastHighlighted = &index
	m.stateMu.Unlock()
	message := NewSelectionListSelectionHighlighted(m, event.OptionIndex)
	message.SetSender(&m.MessagePump)
	m.PostMessage(message)
}

// OnOptionListOptionSelected toggles the highlighted selection (Python's
// _on_option_list_option_selected).
func (m *SelectionList) OnOptionListOptionSelected(event *OptionListOptionSelected) {
	if event == nil {
		return
	}
	event.Stop()
	m.toggleHighlightedSelection()
}

// ---------------------------------------------------------------------------
// Gutter-aware rendering
// ---------------------------------------------------------------------------

// selectionUpdateLines recomputes the OptionList line cache and virtual size
// using a width reduced by the left gutter (Python's OptionList._update_lines
// with SelectionList's _get_left_gutter_width override).
func (m *SelectionList) selectionUpdateLines() {
	if m == nil {
		return
	}
	region := m.ScrollableContentRegion()
	if region.IsZero() {
		return
	}
	width := region.Width - selectionListGutterWidth
	if width < 0 {
		width = 0
	}
	padding := m.OptionList.optionComponentPadding()
	rules := m.Styles().GetRenderRules()

	m.OptionList.mu.Lock()
	lineCache := &m.OptionList.lineCache
	lineCache.clear()
	for index, option := range m.OptionList.options {
		lineCache.indexToLine[index] = len(lineCache.lines)
		lineCount := m.OptionList.getVisualLocked(option).GetHeight(rules, width-padding.Width())
		if option.divider {
			lineCount++
		}
		lineCache.heights[index] = lineCount
		for lineNumber := 0; lineNumber < lineCount; lineNumber++ {
			lineCache.lines = append(lineCache.lines, optionLine{optionIndex: index, lineOffset: lineNumber})
		}
	}
	lastDivider := len(m.OptionList.options) > 0 && m.OptionList.options[len(m.OptionList.options)-1].divider
	height := len(lineCache.lines)
	if lastDivider {
		height--
	}
	m.OptionList.mu.Unlock()

	virtualSize := txgeom.Size{Width: width, Height: height}
	if virtualSize != m.VirtualSize() {
		_ = m.SetVirtualSize(virtualSize)
		m.ScrollUpdate(virtualSize)
	}
}

// selectionListGetOptionRender renders an option with width reduced by the
// gutter (Python's OptionList._get_option_render with SelectionList's gutter).
func (m *SelectionList) selectionListGetOptionRender(option *Option, style Style) []*txrender.Strip {
	padding := m.OptionList.optionComponentPadding()
	renderWidth := m.ScrollableContentRegion().Width
	width := renderWidth - selectionListGutterWidth
	if width < 0 {
		width = 0
	}
	cacheKey := optionRenderCacheKey{option: option, styleHash: style.Hash(), padding: padding}
	if strips, ok := m.OptionList.optionRenderCache.Get(cacheKey); ok {
		return strips
	}
	m.OptionList.mu.Lock()
	visual := m.OptionList.getVisualLocked(option)
	metaIndex := 0
	if index, known := m.OptionList.optionToIndex[option]; known {
		metaIndex = index
	}
	divider := option.divider
	m.OptionList.mu.Unlock()

	if !padding.IsZero() {
		visual = NewPadding(visual, padding)
	}
	strips := VisualToStrips(m, visual, width, nil, style)
	meta := map[string]any{"option": metaIndex}
	richStyle := style.RichStyle()
	styled := make([]*txrender.Strip, len(strips))
	for index, strip := range strips {
		if strip == nil {
			continue
		}
		styled[index] = strip.ExtendCellLength(width, richStyle).ApplyMeta(meta)
	}
	strips = styled
	if divider {
		separatorStyle := m.GetVisualStyle(OptionListSeparatorComponent)
		richSeparator := separatorStyle.RichStyle()
		ruleSegments := []rich.Segment{{Text: strings.Repeat("─", max(0, width)), Style: &richSeparator}}
		strips = append(strips, txrender.NewStrip(ruleSegments, width))
	}
	m.OptionList.optionRenderCache.Set(cacheKey, strips)
	return strips
}

// selectionListOptionRenderLine renders the underlying OptionList line (width
// reduced by the gutter), like OptionList.RenderLine.
func (m *SelectionList) selectionListOptionRenderLine(y int) *txrender.Strip {
	lineNumber := m.ScrollOffset().Y + y
	m.selectionUpdateLines()
	scrollWidth := m.ScrollableContentRegion().Width
	blank := func() *txrender.Strip {
		return txrender.StripBlank(scrollWidth, m.OptionList.GetVisualStyle(OptionListOptionComponent).RichStyle())
	}
	m.OptionList.mu.Lock()
	if lineNumber < 0 || lineNumber >= len(m.OptionList.lineCache.lines) {
		m.OptionList.mu.Unlock()
		return blank()
	}
	entry := m.OptionList.lineCache.lines[lineNumber]
	if entry.optionIndex < 0 || entry.optionIndex >= len(m.OptionList.options) {
		m.OptionList.mu.Unlock()
		return blank()
	}
	option := m.OptionList.options[entry.optionIndex]
	disabled := option.Disabled
	m.OptionList.mu.Unlock()

	highlighted := m.OptionList.Highlighted()
	mouseOver := false
	if hover := m.OptionList.MouseHoveringOver(); hover != nil && *hover == entry.optionIndex {
		mouseOver = true
	}
	componentClass := ""
	switch {
	case disabled:
		componentClass = OptionListOptionDisabledComponent
	case highlighted != nil && *highlighted == entry.optionIndex:
		componentClass = OptionListOptionHighlightedComponent
	case mouseOver:
		componentClass = OptionListOptionHoverComponent
	}

	var style Style
	if componentClass != "" {
		style = m.GetVisualStyle(OptionListOptionComponent, componentClass)
	} else {
		style = m.GetVisualStyle(OptionListOptionComponent)
	}

	strips := m.selectionListGetOptionRender(option, style)
	if entry.lineOffset < 0 || entry.lineOffset >= len(strips) {
		return blank()
	}
	return strips[entry.lineOffset]
}

// RenderLines renders the selection list into lines (Python's render_lines,
// preceded by OptionList._update_lines with the gutter-aware width).
func (m *SelectionList) RenderLines(crop txgeom.Region) []*txrender.Strip {
	m.selectionUpdateLines()
	return m.OptionList.ScrollView.RenderLines(crop)
}

// RenderLine renders a line of the selection list, prefixing the OptionList
// line with a checkbox button (Python's SelectionList.render_line).
func (m *SelectionList) RenderLine(y int) *txrender.Strip {
	line := m.selectionListOptionRenderLine(y)

	scrollY := m.ScrollOffset().Y
	selectionIndex := scrollY + y
	selection, err := m.GetOptionAtIndex(selectionIndex)
	if err != nil || selection == nil {
		return line
	}

	componentStyle := SelectionListButtonComponent
	m.stateMu.Lock()
	_, selected := m.selectedSet[selection.Value]
	m.stateMu.Unlock()
	if selected {
		componentStyle += "-selected"
	}
	if highlighted := m.OptionList.Highlighted(); highlighted != nil && *highlighted == selectionIndex {
		componentStyle += "-highlighted"
	}

	underlyingStyle := m.RichStyle()
	if line != nil && len(line.Segments) > 0 && line.Segments[0].Style != nil {
		candidate := *line.Segments[0].Style
		if !candidate.IsNull() {
			underlyingStyle = candidate
		}
	}

	buttonStyle := m.GetComponentRichStyle(componentStyle)
	sideStyle := rich.StyleFromColor(buttonStyle.Bgcolor, underlyingStyle.Bgcolor)
	metaStyle := rich.StyleFromMeta(map[string]any{"option": selectionIndex})
	sideStyle = sideStyle.Add(&metaStyle)
	buttonStyle = buttonStyle.Add(&metaStyle)

	side := sideStyle
	button := buttonStyle
	underlying := underlyingStyle
	segments := make([]rich.Segment, 0, 4+len(line.Segments))
	segments = append(segments,
		rich.Segment{Text: selectionListButtonLeft, Style: &side},
		rich.Segment{Text: selectionListButtonInner, Style: &button},
		rich.Segment{Text: selectionListButtonRight, Style: &side},
		rich.Segment{Text: " ", Style: &underlying},
	)
	segments = append(segments, line.Segments...)
	return txrender.NewStrip(segments)
}

// GetContentWidth gets the maximum width of options, including the left gutter
// (Python's OptionList.get_content_width with SelectionList's gutter).
func (m *SelectionList) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	if m.OptionList.OptionCount() == 0 {
		return 0
	}
	return m.OptionList.GetContentWidth(container, viewport) + selectionListGutterWidth
}

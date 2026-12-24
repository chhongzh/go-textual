package textual

import (
	txnavigation "github.com/chhongzh/go-textualize/navigation"
)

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

// widgets_option_list.go is a faithful Go port of
// textual/widgets/_option_list.py (and the re-export shim
// textual/widgets/option_list.py).
//
// OptionList is a navigable list of options displayed in a scroll view. It
// supports highlighting (by keyboard, mouse hover or programmatically),
// selecting, enabling/disabling and modifying options, separators (created by
// passing nil content) and compact mode.
//
// Go conventions used by this port:
//
//   - OptionList embeds ScrollView. The class-level configuration (DEFAULT_CSS,
//     COMPONENT_CLASSES, BINDINGS, can_focus, ALLOW_SELECT) is registered with
//     RegisterWidgetClass and also exposed through the DOM* class methods read
//     by the framework.
//   - Reactive attributes are bound in the constructor and read/written with
//     accessors: Highlighted()/SetHighlighted, Compact()/SetCompact and
//     MouseHoveringOver()/SetMouseHoveringOver. The bound *Reactive values are
//     available from HighlightedReactive(), CompactReactive() and
//     MouseHoveringOverReactive() for data binding.
//   - Python's `highlighted: int | None` is represented as `*int` (nil means
//     no highlight). Python negative indexes are accepted by the index based
//     accessors.
//   - Errors (DuplicateID, OptionDoesNotExist) are returned as error values
//     instead of being raised.

import (
	"fmt"
	"strings"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// OptionListError is an error that occurred in the option list (Python's
// OptionListError).
type OptionListError struct {
	Message string
}

// NewOptionListError creates an OptionListError.
func NewOptionListError(message string) *OptionListError {
	return &OptionListError{Message: message}
}

// Error implements the error interface.
func (e *OptionListError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DuplicateID is returned when a duplicate ID is used when adding options to an
// option list (Python's DuplicateID).
type DuplicateID struct {
	OptionListError
}

// NewDuplicateID creates a DuplicateID error.
func NewDuplicateID(message string) *DuplicateID {
	return &DuplicateID{OptionListError: OptionListError{Message: message}}
}

// Unwrap allows errors.As to match *OptionListError.
func (e *DuplicateID) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.OptionListError
}

// OptionDoesNotExist is returned when a request has been made for an option
// that doesn't exist (Python's OptionDoesNotExist).
type OptionDoesNotExist struct {
	OptionListError
}

// NewOptionDoesNotExist creates an OptionDoesNotExist error.
func NewOptionDoesNotExist(message string) *OptionDoesNotExist {
	return &OptionDoesNotExist{OptionListError: OptionListError{Message: message}}
}

// Unwrap allows errors.As to match *OptionListError.
func (e *OptionDoesNotExist) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.OptionListError
}

// ---------------------------------------------------------------------------
// Option
// ---------------------------------------------------------------------------

// Option holds details of an option in an OptionList (Python's Option).
type Option struct {
	// Prompt is the prompt (displayed content) for the option.
	Prompt VisualType
	// ID is the optional ID for the option.
	ID *string
	// Disabled disables the option (shown grayed out, and not selectable).
	Disabled bool

	divider bool
	visual  Visual
}

// OptionFunc configures an Option created with NewOption (the Go equivalent of
// the keyword arguments of Python's Option.__init__).
type OptionFunc func(*Option)

// WithOptionID sets the option ID.
func WithOptionID(id string) OptionFunc {
	return func(option *Option) {
		value := id
		option.ID = &value
	}
}

// WithOptionDisabled sets whether the option is disabled.
func WithOptionDisabled(disabled bool) OptionFunc {
	return func(option *Option) { option.Disabled = disabled }
}

// NewOption creates an Option.
//
// prompt is the content displayed for the option, optionally followed by
// options such as WithOptionID and WithOptionDisabled.
func NewOption(prompt VisualType, options ...OptionFunc) *Option {
	option := &Option{Prompt: prompt}
	for _, apply := range options {
		if apply != nil {
			apply(option)
		}
	}
	return option
}

// SetPrompt updates the prompt, invalidating any cached visual (Python's
// Option._set_prompt).
func (o *Option) SetPrompt(prompt VisualType) {
	if o == nil {
		return
	}
	o.Prompt = prompt
	o.visual = nil
}

// IsDivider reports whether the option has a divider drawn after it (Python's
// Option._divider).
func (o *Option) IsDivider() bool {
	if o == nil {
		return false
	}
	return o.divider
}

// SetDivider sets whether the option has a divider drawn after it.
func (o *Option) SetDivider(divider bool) {
	if o == nil {
		return
	}
	o.divider = divider
}

// IsDisabled reports whether the option is disabled. It lets *Option satisfy
// the disabled-candidate conventions used by the widget navigation helpers.
func (o *Option) IsDisabled() bool {
	return o != nil && o.Disabled
}

// String returns a Python-like representation of the option (used in error
// messages, mirroring Python's rich repr of Option).
func (o *Option) String() string {
	if o == nil {
		return "Option(None)"
	}
	var builder strings.Builder
	builder.WriteString("Option(")
	builder.WriteString(optionPromptRepr(o.Prompt))
	if o.ID != nil {
		builder.WriteString(", id=")
		builder.WriteString(txpycompat.StrRepr(*o.ID))
	}
	if o.Disabled {
		builder.WriteString(", disabled=True")
	}
	if o.divider {
		builder.WriteString(", _divider=True")
	}
	builder.WriteString(")")
	return builder.String()
}

// optionPromptRepr returns a Python-like repr of an option prompt.
func optionPromptRepr(prompt VisualType) string {
	switch value := prompt.(type) {
	case nil:
		return "None"
	case string:
		return txpycompat.StrRepr(value)
	case *rich.Text:
		if value == nil {
			return "None"
		}
		return fmt.Sprintf("Text(%s)", txpycompat.StrRepr(value.Plain()))
	case rich.Text:
		return fmt.Sprintf("Text(%s)", txpycompat.StrRepr(value.Plain()))
	default:
		return fmt.Sprintf("%v", prompt)
	}
}

// ---------------------------------------------------------------------------
// Internal line cache
// ---------------------------------------------------------------------------

// optionLine identifies one rendered line in the option list: the option index
// and the line offset within that option.
type optionLine struct {
	optionIndex int
	lineOffset  int
}

// optionListLineCache caches line information (Python's _LineCache).
type optionListLineCache struct {
	lines       []optionLine
	heights     map[int]int
	indexToLine map[int]int
}

func newOptionListLineCache() optionListLineCache {
	return optionListLineCache{
		heights:     map[int]int{},
		indexToLine: map[int]int{},
	}
}

// clear resets all caches.
func (c *optionListLineCache) clear() {
	c.lines = c.lines[:0]
	clear(c.heights)
	clear(c.indexToLine)
}

// optionRenderCacheKey is the cache key used by _get_option_render: the option,
// the style and the padding.
type optionRenderCacheKey struct {
	option    *Option
	styleHash uint64
	padding   txgeom.Spacing
}

// ---------------------------------------------------------------------------
// OptionList CSS, bindings and class metadata
// ---------------------------------------------------------------------------

// OptionListDefaultCSS is the DEFAULT_CSS of OptionList (Python's
// OptionList.DEFAULT_CSS).
const OptionListDefaultCSS = `
    OptionList {
        height: auto;
        max-height: 100%;
        color: $foreground;
        overflow-x: hidden;
        border: tall $border-blurred;
        padding: 0 1;
        background: $surface;
        &.-textual-compact {
            border: none !important;
            padding: 0;
            & > .option-list--option {
                padding: 0;
            }
        }
        & > .option-list--option-highlighted {
            color: $block-cursor-blurred-foreground;
            background: $block-cursor-blurred-background;
            text-style: $block-cursor-blurred-text-style;
        }
        &:focus {
            border: tall $border;
            background-tint: $foreground 5%;
            & > .option-list--option-highlighted {
                color: $block-cursor-foreground;
                background: $block-cursor-background;
                text-style: $block-cursor-text-style;
            }
        }
        & > .option-list--separator {
            color: $foreground 15%;
        }
        & > .option-list--option-highlighted {
            color: $foreground;
            background: $block-cursor-blurred-background;
        }
        & > .option-list--option-disabled {
            color: $text-disabled;
        }
        & > .option-list--option-hover {
            background: $block-hover-background;
        }
    }
    `

// Component classes exposed by OptionList.
const (
	OptionListOptionComponent            = "option-list--option"
	OptionListOptionDisabledComponent    = "option-list--option-disabled"
	OptionListOptionHighlightedComponent = "option-list--option-highlighted"
	OptionListOptionHoverComponent       = "option-list--option-hover"
	OptionListSeparatorComponent         = "option-list--separator"
)

// optionListComponentClasses returns the COMPONENT_CLASSES of OptionList.
func optionListComponentClasses() []string {
	return []string{
		OptionListOptionComponent,
		OptionListOptionDisabledComponent,
		OptionListOptionHighlightedComponent,
		OptionListOptionHoverComponent,
		OptionListSeparatorComponent,
	}
}

// optionListBindings returns the BINDINGS of OptionList.
func optionListBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "down", Action: "cursor_down", Description: "Down", Show: false},
		txbinding.Binding{Key: "end", Action: "last", Description: "Last", Show: false},
		txbinding.Binding{Key: "enter", Action: "select", Description: "Select", Show: false},
		txbinding.Binding{Key: "home", Action: "first", Description: "First", Show: false},
		txbinding.Binding{Key: "pagedown", Action: "page_down", Description: "Page Down", Show: false},
		txbinding.Binding{Key: "pageup", Action: "page_up", Description: "Page Up", Show: false},
		txbinding.Binding{Key: "up", Action: "cursor_up", Description: "Up", Show: false},
	}
}

func init() {
	css := OptionListDefaultCSS
	canFocus := true
	allowSelect := false
	RegisterWidgetClass(&OptionList{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         optionListBindings(),
		ComponentClasses: optionListComponentClasses(),
		CanFocus:         &canFocus,
		AllowSelect:      &allowSelect,
	})
}

// ---------------------------------------------------------------------------
// OptionList messages
// ---------------------------------------------------------------------------

// OptionListOptionMessage is the base class for option list messages (Python's
// OptionList.OptionMessage).
type OptionListOptionMessage struct {
	Message
	// OptionList is the option list that sent the message.
	OptionList *OptionList
	// Option is the highlighted or selected option.
	Option *Option
	// OptionID is the ID of the option that the message relates to, or nil.
	OptionID *string
	// OptionIndex is the index of the option that the message relates to.
	OptionIndex int
}

// newOptionListOptionMessage initialises the shared option message fields.
func newOptionListOptionMessage(optionList *OptionList, option *Option, index int) OptionListOptionMessage {
	base := OptionListOptionMessage{
		OptionList:  optionList,
		Option:      option,
		OptionIndex: index,
	}
	if option != nil && option.ID != nil {
		value := *option.ID
		base.OptionID = &value
	}
	return base
}

// Control returns the option list that sent the message (Python's
// OptionMessage.control).
func (m *OptionListOptionMessage) Control() any {
	if m == nil {
		return nil
	}
	return m.OptionList
}

// OptionListOptionHighlighted is sent when an option is highlighted (Python's
// OptionList.OptionHighlighted).
//
// It can be handled with an OnOptionListOptionHighlighted method on a subclass
// of OptionList or on a parent node in the DOM.
type OptionListOptionHighlighted struct {
	OptionListOptionMessage
}

// NewOptionListOptionHighlighted creates an OptionHighlighted message.
func NewOptionListOptionHighlighted(optionList *OptionList, option *Option, index int) *OptionListOptionHighlighted {
	message := &OptionListOptionHighlighted{
		OptionListOptionMessage: newOptionListOptionMessage(optionList, option, index),
	}
	InitMessage(message)
	return message
}

// Control returns the option list that sent the message.
func (m *OptionListOptionHighlighted) Control() any { return m.OptionList }

// OptionListOptionSelected is sent when an option is selected (Python's
// OptionList.OptionSelected).
//
// It can be handled with an OnOptionListOptionSelected method on a subclass of
// OptionList or on a parent node in the DOM.
type OptionListOptionSelected struct {
	OptionListOptionMessage
}

// NewOptionListOptionSelected creates an OptionSelected message.
func NewOptionListOptionSelected(optionList *OptionList, option *Option, index int) *OptionListOptionSelected {
	message := &OptionListOptionSelected{
		OptionListOptionMessage: newOptionListOptionMessage(optionList, option, index),
	}
	InitMessage(message)
	return message
}

// Control returns the option list that sent the message.
func (m *OptionListOptionSelected) Control() any { return m.OptionList }

// ---------------------------------------------------------------------------
// OptionList
// ---------------------------------------------------------------------------

// OptionListContent is the content accepted by NewOptionList and AddOptions: an
// *Option, nil (for a separator), or any VisualType (Python's
// OptionListContent type alias).
type OptionListContent = any

// optionListConfig holds the keyword arguments of OptionList.__init__.
type optionListConfig struct {
	name     *string
	id       *string
	classes  *string
	disabled bool
	markup   bool
	compact  bool
}

// OptionListOption configures an OptionList created with NewOptionListWith.
type OptionListOption func(*optionListConfig)

// WithOptionListName sets the widget name.
func WithOptionListName(name string) OptionListOption {
	return func(config *optionListConfig) {
		value := name
		config.name = &value
	}
}

// WithOptionListID sets the widget ID.
func WithOptionListID(id string) OptionListOption {
	return func(config *optionListConfig) {
		value := id
		config.id = &value
	}
}

// WithOptionListClasses sets the widget's CSS classes.
func WithOptionListClasses(classes string) OptionListOption {
	return func(config *optionListConfig) {
		value := classes
		config.classes = &value
	}
}

// WithOptionListDisabled sets whether the widget is disabled.
func WithOptionListDisabled(disabled bool) OptionListOption {
	return func(config *optionListConfig) { config.disabled = disabled }
}

// WithOptionListMarkup sets whether prompts are rendered as content markup
// (default true).
func WithOptionListMarkup(markup bool) OptionListOption {
	return func(config *optionListConfig) { config.markup = markup }
}

// WithOptionListCompact enables compact display.
func WithOptionListCompact(compact bool) OptionListOption {
	return func(config *optionListConfig) { config.compact = compact }
}

// OptionList is a navigable list of options (Python's OptionList).
//
// Mutable option state (the options, ID/index maps and line cache) is guarded
// by mu so that the option list may be safely inspected and updated from other
// goroutines (for example from a test's RunTest callback) while its message
// pump is running. Care is taken never to hold mu while calling into reactive
// setters or posting messages, since watchers re-enter the option list.
type OptionList struct {
	ScrollView

	mu sync.Mutex

	markup bool

	options       []*Option
	idToOption    map[string]*Option
	optionToIndex map[*Option]int

	optionRenderCache *txpycompat.LRUCache[optionRenderCacheKey, []*txrender.Strip]
	lineCache         optionListLineCache

	highlightedReactive       *txreactive.Reactive[*int]
	mouseHoveringOverReactive *txreactive.Reactive[*int]
	compactReactive           *txreactive.Reactive[bool]
}

// NewOptionList creates an OptionList with the given initial content.
//
// Content may be an *Option, nil (for a separator), or any renderable prompt.
func NewOptionList(content ...OptionListContent) *OptionList {
	return newOptionList(content, nil)
}

// NewOptionListWith creates an OptionList with initial content and keyword
// style options (Python's OptionList(*content, name=..., id=..., classes=...,
// disabled=..., markup=..., compact=...)).
func NewOptionListWith(content []OptionListContent, options ...OptionListOption) *OptionList {
	return newOptionList(content, options)
}

// Init initializes the embedded OptionList for a type that embeds it (Python's
// OptionList.__init__ hook for subclasses). It uses the default configuration:
// markup enabled, compact false and no initial content.
func (l *OptionList) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	initOptionListWith(l, owner, nil, nil, options)
}

func newOptionList(content []OptionListContent, options []OptionListOption) *OptionList {
	list := &OptionList{}
	return initOptionList(list, list, content, options)
}

// initOptionList initialises list for owner. owner is the outer widget type
// (normally list itself, or a subclass such as *SelectOverlay).
func initOptionList(list *OptionList, owner any, content []OptionListContent, options []OptionListOption) *OptionList {
	return initOptionListWith(list, owner, content, options, nil)
}

func initOptionListWith(list *OptionList, owner any, content []OptionListContent, options []OptionListOption, extraWidgetOptions []WidgetOption) *OptionList {
	config := optionListConfig{markup: true}
	for _, apply := range options {
		if apply != nil {
			apply(&config)
		}
	}
	list.markup = config.markup
	list.idToOption = map[string]*Option{}
	list.optionToIndex = map[*Option]int{}
	list.optionRenderCache = txpycompat.NewLRUCache[optionRenderCacheKey, []*txrender.Strip](1024 * 2)
	list.lineCache = newOptionListLineCache()

	widgetOptions := make([]WidgetOption, 0, 3+len(extraWidgetOptions))
	if config.name != nil {
		widgetOptions = append(widgetOptions, WithName(*config.name))
	}
	if config.id != nil {
		widgetOptions = append(widgetOptions, WithID(*config.id))
	}
	if config.classes != nil {
		widgetOptions = append(widgetOptions, WithClasses(*config.classes))
	}
	widgetOptions = append(widgetOptions, WithDisabled(config.disabled))
	widgetOptions = append(widgetOptions, extraWidgetOptions...)
	if owner == nil {
		owner = list
	}
	list.Widget.Init(owner, widgetOptions...)

	host := widgetReactiveHost(owner, &list.Widget)

	list.highlightedReactive = txreactive.NewReactive[*int](nil)
	list.highlightedReactive.Validate(func(value *int) *int {
		return list.dispatchValidateHighlighted(value)
	})
	list.highlightedReactive.Watch(func(oldValue, value *int) {
		list.dispatchWatchHighlighted(value)
	})
	_ = list.highlightedReactive.Bind(host, "highlighted")

	list.mouseHoveringOverReactive = txreactive.NewReactive[*int](nil)
	_ = list.mouseHoveringOverReactive.Bind(host, "_mouse_hovering_over")

	list.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	_ = list.compactReactive.Bind(host, "compact")
	_ = list.compactReactive.Set(config.compact)

	if _, err := list.AddOptions(content); err != nil {
		panic(err)
	}
	if len(list.options) > 0 {
		// TODO: Inherited from previous version. Do we always want this?
		list.ActionFirst()
	}
	return list
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (l *OptionList) DOMCSSTypeName() string { return "OptionList" }

// DOMBindings returns the keyboard bindings for OptionList.
func (l *OptionList) DOMBindings() []txbinding.BindingType { return optionListBindings() }

// DOMComponentClasses returns the COMPONENT_CLASSES of OptionList.
func (l *OptionList) DOMComponentClasses() []string { return optionListComponentClasses() }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (l *OptionList) DOMAllowSelect() bool { return false }

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// Highlighted returns the index of the currently-highlighted option, or nil if
// no option is highlighted (Python's highlighted reactive).
func (l *OptionList) Highlighted() *int { return l.highlightedReactive.Get() }

// SetHighlighted sets the highlighted option index.
func (l *OptionList) SetHighlighted(highlighted *int) error {
	value := cloneOptionalInt(highlighted)
	if l == nil || l.highlightedReactive == nil {
		return nil
	}
	current := l.highlightedReactive.Get()
	validated := l.dispatchValidateHighlighted(value)
	if optionalIntsEqual(current, validated) {
		return nil
	}
	return l.highlightedReactive.Set(validated)
}

// optionalIntsEqual reports whether two optional ints hold the same value.
func optionalIntsEqual(first, second *int) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

// SetHighlightedIndex sets the highlighted option index to a concrete index.
func (l *OptionList) SetHighlightedIndex(highlighted int) error {
	value := highlighted
	return l.SetHighlighted(&value)
}

// HighlightedReactive returns the bound highlighted reactive descriptor.
func (l *OptionList) HighlightedReactive() *txreactive.Reactive[*int] { return l.highlightedReactive }

// MouseHoveringOver returns the index of the option under the mouse or nil
// (Python's _mouse_hovering_over reactive).
func (l *OptionList) MouseHoveringOver() *int { return l.mouseHoveringOverReactive.Get() }

// SetMouseHoveringOver sets the index of the option under the mouse.
func (l *OptionList) SetMouseHoveringOver(index *int) error {
	return l.mouseHoveringOverReactive.Set(cloneOptionalInt(index))
}

// MouseHoveringOverReactive returns the bound _mouse_hovering_over reactive.
func (l *OptionList) MouseHoveringOverReactive() *txreactive.Reactive[*int] {
	return l.mouseHoveringOverReactive
}

// Compact reports whether compact display is enabled (Python's compact
// reactive).
func (l *OptionList) Compact() bool { return l.compactReactive.Get() }

// SetCompact enables or disables compact display.
func (l *OptionList) SetCompact(compact bool) error { return l.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive descriptor.
func (l *OptionList) CompactReactive() *txreactive.Reactive[bool] { return l.compactReactive }

// cloneOptionalInt copies an optional int so callers cannot mutate stored state.
func cloneOptionalInt(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

// dispatchValidateHighlighted invokes a subclass ValidateHighlighted override
// when present, otherwise ValidateHighlighted.
func (l *OptionList) dispatchValidateHighlighted(value *int) *int {
	if override, ok := l.outerSelf().(interface{ ValidateHighlighted(*int) *int }); ok {
		return override.ValidateHighlighted(value)
	}
	return l.ValidateHighlighted(value)
}

// dispatchWatchHighlighted invokes a subclass WatchHighlighted override when
// present, otherwise WatchHighlighted.
func (l *OptionList) dispatchWatchHighlighted(value *int) {
	if override, ok := l.outerSelf().(interface{ WatchHighlighted(*int) }); ok {
		override.WatchHighlighted(value)
		return
	}
	l.WatchHighlighted(value)
}

// ValidateHighlighted validates the highlighted property value on access
// (Python's validate_highlighted).
func (l *OptionList) ValidateHighlighted(highlighted *int) *int {
	if highlighted == nil {
		return nil
	}
	l.mu.Lock()
	count := len(l.options)
	l.mu.Unlock()
	if count == 0 {
		return nil
	}
	value := *highlighted
	if value < 0 {
		zero := 0
		return &zero
	}
	if value >= count {
		last := count - 1
		return &last
	}
	return cloneOptionalInt(&value)
}

// WatchHighlighted reacts to the highlighted option having changed (Python's
// watch_highlighted).
func (l *OptionList) WatchHighlighted(highlighted *int) {
	if highlighted == nil {
		return
	}
	index := *highlighted
	l.mu.Lock()
	var option *Option
	if index >= 0 && index < len(l.options) {
		option = l.options[index]
	}
	disabled := option == nil || option.Disabled
	l.mu.Unlock()
	if disabled {
		return
	}
	l.ScrollToHighlight()
	l.PostMessage(NewOptionListOptionHighlighted(l, option, index))
}

// ---------------------------------------------------------------------------
// Options API
// ---------------------------------------------------------------------------

// Options returns the options in the option list (Python's options property).
//
// The returned slice is a copy; use the Option methods/fields to modify options.
func (l *OptionList) Options() []*Option {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]*Option(nil), l.options...)
}

// OptionCount returns the number of options (Python's option_count).
func (l *OptionList) OptionCount() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.options)
}

// HighlightedOption returns the currently highlighted option, or nil if no
// option is highlighted (Python's highlighted_option).
func (l *OptionList) HighlightedOption() *Option {
	highlighted := l.Highlighted()
	if highlighted == nil {
		return nil
	}
	index := *highlighted
	l.mu.Lock()
	defer l.mu.Unlock()
	if index < 0 || index >= len(l.options) {
		return nil
	}
	return l.options[index]
}

// ClearOptions clears the content of the option list (Python's clear_options).
func (l *OptionList) ClearOptions() *OptionList {
	l.mu.Lock()
	l.options = l.options[:0]
	l.lineCache.clear()
	clear(l.idToOption)
	clear(l.optionToIndex)
	l.mu.Unlock()
	l.optionRenderCache.Clear()
	_ = l.SetHighlighted(nil)
	l.Refresh()
	_ = l.SetScrollY(0)
	l.updateLines()
	return l
}

// SetOptions sets options, potentially clearing existing options (Python's
// set_options).
func (l *OptionList) SetOptions(options []OptionListContent) (*OptionList, error) {
	l.mu.Lock()
	l.options = l.options[:0]
	l.lineCache.clear()
	clear(l.idToOption)
	clear(l.optionToIndex)
	l.mu.Unlock()
	l.optionRenderCache.Clear()
	_ = l.SetHighlighted(nil)
	_ = l.SetScrollY(0)
	return l.AddOptions(options)
}

// AddOptions adds new options (Python's add_options).
func (l *OptionList) AddOptions(newOptions []OptionListContent) (*OptionList, error) {
	// Duplicate IDs within the new options.
	seenIDs := map[string]struct{}{}
	for _, content := range newOptions {
		option, ok := content.(*Option)
		if !ok || option == nil || option.ID == nil {
			continue
		}
		if _, duplicate := seenIDs[*option.ID]; duplicate {
			return l, NewDuplicateID("New options contain duplicated IDs; Ensure that the IDs are unique.")
		}
		seenIDs[*option.ID] = struct{}{}
	}

	if len(newOptions) == 0 {
		return l, nil
	}
	if newOptions[0] == nil {
		// Handle the case where the first new option is nil, which would update
		// the previous option. This is sub-optimal, but hopefully not a common
		// occurrence.
		l.clearCaches()
	}

	var addErr error
	l.mu.Lock()
	for _, content := range newOptions {
		var option *Option
		if provided, ok := content.(*Option); ok {
			if provided == nil {
				// A typed nil *Option is a separator, like Python's None.
				if len(l.options) > 0 {
					l.options[len(l.options)-1].divider = true
				}
				continue
			}
			option = provided
		} else if content == nil {
			if len(l.options) > 0 {
				l.options[len(l.options)-1].divider = true
			}
			continue
		} else {
			option = NewOption(content)
		}
		l.optionToIndex[option] = len(l.options)
		if option.ID != nil {
			if _, exists := l.idToOption[*option.ID]; exists {
				addErr = NewDuplicateID(fmt.Sprintf("Unable to add %s due to duplicate ID", option.String()))
				break
			}
			l.idToOption[*option.ID] = option
		}
		l.options = append(l.options, option)
	}
	l.mu.Unlock()
	if addErr != nil {
		return l, addErr
	}
	if l.IsMounted() {
		l.Refresh(WithDOMRefreshLayout(l.Styles().AutoDimensions()))
		l.updateLines()
	}
	return l, nil
}

// AddOption adds a new option to the end of the option list (Python's
// add_option). Pass nil for a separator.
func (l *OptionList) AddOption(option OptionListContent) (*OptionList, error) {
	return l.AddOptions([]OptionListContent{option})
}

// GetOption gets the option with the given ID (Python's get_option).
func (l *OptionList) GetOption(optionID string) (*Option, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	option, ok := l.idToOption[optionID]
	if !ok {
		return nil, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an ID of %s", txpycompat.StrRepr(optionID)))
	}
	return option, nil
}

// GetOptionIndex gets the index (offset in Options()) of the option with the
// given ID (Python's get_option_index).
func (l *OptionList) GetOptionIndex(optionID string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	option, ok := l.idToOption[optionID]
	if !ok {
		return 0, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an ID of %s", txpycompat.StrRepr(optionID)))
	}
	index, ok := l.optionToIndex[option]
	if !ok {
		return 0, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an ID of %s", txpycompat.StrRepr(optionID)))
	}
	return index, nil
}

// optionListNormalizeIndex normalizes a Python-style index (which may be
// negative) against length, reporting whether it is in range.
func optionListNormalizeIndex(index, length int) (int, bool) {
	if index < 0 {
		index += length
	}
	if index < 0 || index >= length {
		return 0, false
	}
	return index, true
}

// GetOptionAtIndex gets the option at the given index (Python's
// get_option_at_index). Negative indexes count from the end.
func (l *OptionList) GetOptionAtIndex(index int) (*Option, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	normalized, ok := optionListNormalizeIndex(index, len(l.options))
	if !ok {
		return nil, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an index of %d", index))
	}
	return l.options[normalized], nil
}

// setOptionDisabled sets the disabled state of an option in the list (Python's
// _set_option_disabled).
func (l *OptionList) setOptionDisabled(index int, disabled bool) (*OptionList, error) {
	l.mu.Lock()
	normalized, ok := optionListNormalizeIndex(index, len(l.options))
	if !ok {
		l.mu.Unlock()
		return l, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an index of %d", index))
	}
	l.options[normalized].Disabled = disabled
	highlighted := l.Highlighted()
	isHighlighted := highlighted != nil && *highlighted == normalized
	var nextHighlight *int
	if isHighlighted {
		anchor := normalized
		nextHighlight = txnavigation.FindNextEnabled(l.options, &anchor, txnavigation.DirectionForward)
	}
	l.mu.Unlock()
	if isHighlighted {
		_ = l.SetHighlighted(nextHighlight)
	}
	// TODO: Refresh only if the affected option is visible.
	l.Refresh()
	return l, nil
}

// EnableOptionAtIndex enables the option at the given index (Python's
// enable_option_at_index).
func (l *OptionList) EnableOptionAtIndex(index int) (*OptionList, error) {
	return l.setOptionDisabled(index, false)
}

// DisableOptionAtIndex disables the option at the given index (Python's
// disable_option_at_index).
func (l *OptionList) DisableOptionAtIndex(index int) (*OptionList, error) {
	return l.setOptionDisabled(index, true)
}

// EnableOption enables the option with the given ID (Python's enable_option).
func (l *OptionList) EnableOption(optionID string) (*OptionList, error) {
	index, err := l.GetOptionIndex(optionID)
	if err != nil {
		return l, err
	}
	return l.EnableOptionAtIndex(index)
}

// DisableOption disables the option with the given ID (Python's
// disable_option).
func (l *OptionList) DisableOption(optionID string) (*OptionList, error) {
	index, err := l.GetOptionIndex(optionID)
	if err != nil {
		return l, err
	}
	return l.DisableOptionAtIndex(index)
}

// PreRemoveOption is a hook called prior to removing an option (Python's
// _pre_remove_option).
func (l *OptionList) PreRemoveOption(option *Option, index int) {}

// dispatchPreRemoveOption invokes a subclass PreRemoveOption override when
// present, otherwise PreRemoveOption.
func (l *OptionList) dispatchPreRemoveOption(option *Option, index int) {
	if override, ok := l.outerSelf().(interface{ PreRemoveOption(*Option, int) }); ok {
		override.PreRemoveOption(option, index)
		return
	}
	l.PreRemoveOption(option, index)
}

// removeOption removes the option (Python's _remove_option).
func (l *OptionList) removeOption(option *Option) (*OptionList, error) {
	l.mu.Lock()
	index, ok := l.optionToIndex[option]
	l.mu.Unlock()
	if !ok {
		return l, NewOptionDoesNotExist(fmt.Sprintf("Unable to remove; there is no option at index %d", index))
	}
	_ = l.SetMouseHoveringOver(nil)
	l.dispatchPreRemoveOption(option, index)
	l.mu.Lock()
	if current, known := l.optionToIndex[option]; known {
		index = current
	}
	if index >= 0 && index < len(l.options) {
		for _, following := range l.options[index+1:] {
			currentIndex, known := l.optionToIndex[following]
			if known {
				l.optionToIndex[following] = currentIndex - 1
			}
		}
		removed := l.options[index]
		l.options = append(l.options[:index], l.options[index+1:]...)
		if removed.ID != nil {
			delete(l.idToOption, *removed.ID)
		}
		delete(l.optionToIndex, removed)
	}
	l.mu.Unlock()
	_ = l.SetHighlighted(cloneOptionalInt(l.Highlighted()))
	l.clearCaches()
	return l, nil
}

// RemoveOption removes the option with the given ID (Python's remove_option).
func (l *OptionList) RemoveOption(optionID string) (*OptionList, error) {
	option, err := l.GetOption(optionID)
	if err != nil {
		return l, err
	}
	return l.removeOption(option)
}

// RemoveOptionAtIndex removes the option at the given index (Python's
// remove_option_at_index).
func (l *OptionList) RemoveOptionAtIndex(index int) (*OptionList, error) {
	option, err := l.GetOptionAtIndex(index)
	if err != nil {
		if _, isNotExist := err.(*OptionDoesNotExist); isNotExist {
			return l, NewOptionDoesNotExist(fmt.Sprintf("Unable to remove; there is no option at index %d", index))
		}
		return l, err
	}
	return l.removeOption(option)
}

// replaceOptionPrompt replaces the prompt of an option in the list (Python's
// _replace_option_prompt).
func (l *OptionList) replaceOptionPrompt(index int, prompt VisualType) error {
	option, err := l.GetOptionAtIndex(index)
	if err != nil {
		return err
	}
	l.mu.Lock()
	option.SetPrompt(prompt)
	l.mu.Unlock()
	l.clearCaches()
	return nil
}

// ReplaceOptionPrompt replaces the prompt of the option with the given ID
// (Python's replace_option_prompt).
func (l *OptionList) ReplaceOptionPrompt(optionID string, prompt VisualType) (*OptionList, error) {
	index, err := l.GetOptionIndex(optionID)
	if err != nil {
		return l, err
	}
	if err := l.replaceOptionPrompt(index, prompt); err != nil {
		return l, err
	}
	return l, nil
}

// ReplaceOptionPromptAtIndex replaces the prompt of the option at the given
// index (Python's replace_option_prompt_at_index).
func (l *OptionList) ReplaceOptionPromptAtIndex(index int, prompt VisualType) (*OptionList, error) {
	if err := l.replaceOptionPrompt(index, prompt); err != nil {
		return l, err
	}
	return l, nil
}

// ---------------------------------------------------------------------------
// Lines and caches
// ---------------------------------------------------------------------------

// lines returns the _lines cache, updating lines first (Python's _lines).
func (l *OptionList) lines() []optionLine {
	l.updateLines()
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]optionLine(nil), l.lineCache.lines...)
}

// heights returns the _heights cache (Python's _heights).
func (l *OptionList) heights() map[int]int {
	l.updateLines()
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make(map[int]int, len(l.lineCache.heights))
	for key, value := range l.lineCache.heights {
		result[key] = value
	}
	return result
}

// indexToLine returns the _index_to_line cache (Python's _index_to_line).
func (l *OptionList) indexToLine() map[int]int {
	l.updateLines()
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make(map[int]int, len(l.lineCache.indexToLine))
	for key, value := range l.lineCache.indexToLine {
		result[key] = value
	}
	return result
}

// clearCaches clears the option render cache and line cache and refreshes
// (Python's _clear_caches).
func (l *OptionList) clearCaches() {
	l.optionRenderCache.Clear()
	l.mu.Lock()
	l.lineCache.clear()
	l.mu.Unlock()
	l.Refresh()
}

// NotifyStyleUpdate refreshes the option list and clears style caches (Python's
// notify_style_update).
func (l *OptionList) NotifyStyleUpdate() {
	l.Refresh()
	l.Widget.NotifyStyleUpdate()
}

// OnResize clears caches when the widget is resized (Python's _on_resize).
func (l *OptionList) OnResize() {
	l.clearCaches()
}

// OnShow scrolls to the highlighted option when shown (Python's on_show).
func (l *OptionList) OnShow() {
	l.ScrollToHighlight()
}

// OnMount updates internal line information when mounted (Python's on_mount).
func (l *OptionList) OnMount(event *Mount) {
	l.updateLines()
}

// optionListMetaOption extracts the "option" meta value from a style meta map.
func optionListMetaOption(meta map[string]any) *int {
	if meta == nil {
		return nil
	}
	value, ok := meta["option"]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case int:
		result := typed
		return &result
	case int32:
		result := int(typed)
		return &result
	case int64:
		result := int(typed)
		return &result
	case float64:
		result := int(typed)
		return &result
	}
	return nil
}

// OnClick reacts to the mouse being clicked on an item (Python's _on_click).
func (l *OptionList) OnClick(event *Click) {
	if event == nil {
		return
	}
	clickedOption := optionListMetaOption(event.Style.Meta)
	if clickedOption == nil {
		return
	}
	index := *clickedOption
	l.mu.Lock()
	clickable := index >= 0 && index < len(l.options) && !l.options[index].Disabled
	l.mu.Unlock()
	if !clickable {
		return
	}
	_ = l.SetHighlighted(&index)
	l.ActionSelect()
}

// getLeftGutterWidth returns the size of any left gutter (Python's
// _get_left_gutter_width).
func (l *OptionList) getLeftGutterWidth() int { return 0 }

// OnMouseMove reacts to the mouse moving (Python's _on_mouse_move).
func (l *OptionList) OnMouseMove(event *MouseMove) {
	if event == nil {
		return
	}
	_ = l.SetMouseHoveringOver(optionListMetaOption(event.Style.Meta))
}

// OnLeave reacts to the mouse leaving the widget (Python's _on_leave).
func (l *OptionList) OnLeave(event *Leave) {
	_ = l.SetMouseHoveringOver(nil)
}

// getVisualLocked gets (and caches) a visual for the given option (Python's
// _get_visual). The caller must hold l.mu.
func (l *OptionList) getVisualLocked(option *Option) Visual {
	if option.visual != nil {
		return option.visual
	}
	visual, err := Visualize(l, option.Prompt, l.markup)
	if err != nil {
		panic(err)
	}
	option.visual = visual
	return visual
}

// getVisual gets (and caches) a visual for the given option (Python's
// _get_visual).
func (l *OptionList) getVisual(option *Option) Visual {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.getVisualLocked(option)
}

// getVisualFromIndex gets a visual from the given index (Python's
// _get_visual_from_index).
func (l *OptionList) getVisualFromIndex(index int) (Visual, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	normalized, ok := optionListNormalizeIndex(index, len(l.options))
	if !ok {
		return nil, NewOptionDoesNotExist(fmt.Sprintf("There is no option with an index of %d", index))
	}
	return l.getVisualLocked(l.options[normalized]), nil
}

// optionComponentPadding returns the padding of the option component class.
func (l *OptionList) optionComponentPadding() txgeom.Spacing {
	styles, err := l.GetComponentStyles(OptionListOptionComponent)
	if err != nil || styles == nil {
		return txgeom.Spacing{}
	}
	return styles.Padding()
}

// getOptionRender gets the rendered option with a given style (Python's
// _get_option_render).
func (l *OptionList) getOptionRender(option *Option, style Style) []*txrender.Strip {
	padding := l.optionComponentPadding()
	renderWidth := l.ScrollableContentRegion().Width
	width := renderWidth - l.getLeftGutterWidth()
	cacheKey := optionRenderCacheKey{option: option, styleHash: style.Hash(), padding: padding}
	if strips, ok := l.optionRenderCache.Get(cacheKey); ok {
		return strips
	}
	l.mu.Lock()
	visual := l.getVisualLocked(option)
	metaIndex := 0
	if index, known := l.optionToIndex[option]; known {
		metaIndex = index
	}
	divider := option.divider
	l.mu.Unlock()
	if !padding.IsZero() {
		visual = NewPadding(visual, padding)
	}
	strips := VisualToStrips(l, visual, width, nil, style)
	meta := map[string]any{"option": metaIndex}
	styled := make([]*txrender.Strip, len(strips))
	richStyle := style.RichStyle()
	for index, strip := range strips {
		if strip == nil {
			continue
		}
		styled[index] = strip.ExtendCellLength(width, richStyle).ApplyMeta(meta)
	}
	strips = styled
	if divider {
		separatorStyle := l.GetVisualStyle(OptionListSeparatorComponent)
		richSeparator := separatorStyle.RichStyle()
		ruleSegments := []rich.Segment{{Text: strings.Repeat("─", max(0, width)), Style: &richSeparator}}
		strips = append(strips, txrender.NewStrip(ruleSegments, width))
	}
	l.optionRenderCache.Set(cacheKey, strips)
	return strips
}

// updateLines updates internal structures when new lines are added (Python's
// _update_lines).
func (l *OptionList) updateLines() {
	l.updateLinesInternal(true)
}

// updateLinesForRender updates internal structures for the render path. The
// virtual size reactive is updated later on the message pump rather than
// refreshing synchronously, since rendering may run while a refresh is in
// progress on another goroutine.
func (l *OptionList) updateLinesForRender() {
	l.updateLinesInternal(false)
}

func (l *OptionList) updateLinesInternal(allowRefresh bool) {
	region := l.ScrollableContentRegion()
	if region.IsZero() {
		return
	}
	width := region.Width - l.getLeftGutterWidth()
	padding := l.optionComponentPadding()
	rules := l.Styles().GetRenderRules()

	l.mu.Lock()
	lineCache := &l.lineCache
	nextIndex := 0
	if len(lineCache.lines) > 0 {
		nextIndex = lineCache.lines[len(lineCache.lines)-1].optionIndex + 1
	}
	if nextIndex < len(l.options) {
		for index := nextIndex; index < len(l.options); index++ {
			option := l.options[index]
			lineCache.indexToLine[index] = len(lineCache.lines)
			lineCount := l.getVisualLocked(option).GetHeight(rules, width-padding.Width())
			if option.divider {
				lineCount++
			}
			lineCache.heights[index] = lineCount
			for lineNumber := 0; lineNumber < lineCount; lineNumber++ {
				lineCache.lines = append(lineCache.lines, optionLine{optionIndex: index, lineOffset: lineNumber})
			}
		}
	}
	lastDivider := len(l.options) > 0 && l.options[len(l.options)-1].divider
	height := len(lineCache.lines)
	if lastDivider {
		height--
	}
	virtualSize := txgeom.Size{Width: width, Height: height}
	l.mu.Unlock()

	if virtualSize != l.VirtualSize() {
		if allowRefresh {
			_ = l.SetVirtualSize(virtualSize)
			l.ScrollUpdate(virtualSize)
		} else {
			// Defer the reactive update to the message pump so that rendering
			// never mutates layout state concurrently with a refresh.
			l.CallLater(func() { l.updateLines() })
		}
	}
}

// GetContentWidth gets the maximum width of options (Python's
// get_content_width).
func (l *OptionList) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	options := l.Options()
	if len(options) == 0 {
		return 0
	}
	rules := l.Styles().GetRenderRules()
	padding := l.optionComponentPadding()
	gutterWidth := l.getLeftGutterWidth()
	containerWidth := container.Width
	maxWidth := 0
	for _, option := range options {
		visual := l.getVisual(option)
		if visual == nil {
			continue
		}
		if width := visual.GetOptimalWidth(rules, containerWidth); width > maxWidth {
			maxWidth = width
		}
	}
	return maxWidth + padding.Width() + gutterWidth
}

// GetContentHeight gets the height for the given width (Python's
// get_content_height).
func (l *OptionList) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	options := l.Options()
	rules := l.Styles().GetRenderRules()
	paddingWidth := l.optionComponentPadding().Width()
	height := 0
	for index, option := range options {
		last := index == len(options)-1
		height += l.getVisual(option).GetHeight(rules, width-paddingWidth)
		l.mu.Lock()
		divider := option.divider
		l.mu.Unlock()
		if divider && !last {
			height++
		}
	}
	return height
}

// getLine returns the strip for a given line (Python's _get_line).
func (l *OptionList) getLine(style Style, y int) *txrender.Strip {
	l.updateLines()
	scrollWidth := l.ScrollableContentRegion().Width
	blank := func() *txrender.Strip {
		return txrender.StripBlank(scrollWidth, l.GetVisualStyle(OptionListOptionComponent).RichStyle())
	}
	l.mu.Lock()
	if y < 0 || y >= len(l.lineCache.lines) {
		l.mu.Unlock()
		return blank()
	}
	entry := l.lineCache.lines[y]
	if entry.optionIndex < 0 || entry.optionIndex >= len(l.options) {
		l.mu.Unlock()
		return blank()
	}
	option := l.options[entry.optionIndex]
	l.mu.Unlock()
	strips := l.getOptionRender(option, style)
	if entry.lineOffset < 0 || entry.lineOffset >= len(strips) {
		return blank()
	}
	return strips[entry.lineOffset]
}

// RenderLines renders the option list into lines (Python's render_lines).
func (l *OptionList) RenderLines(crop txgeom.Region) []*txrender.Strip {
	l.updateLinesForRender()
	return l.ScrollView.RenderLines(crop)
}

// RenderLine renders a single line of the option list (Python's render_line).
func (l *OptionList) RenderLine(y int) *txrender.Strip {
	lineNumber := l.ScrollOffset().Y + y
	l.updateLinesForRender()
	scrollWidth := l.ScrollableContentRegion().Width
	blank := func() *txrender.Strip {
		return txrender.StripBlank(scrollWidth, l.GetVisualStyle(OptionListOptionComponent).RichStyle())
	}
	l.mu.Lock()
	if lineNumber < 0 || lineNumber >= len(l.lineCache.lines) {
		l.mu.Unlock()
		return blank()
	}
	entry := l.lineCache.lines[lineNumber]
	if entry.optionIndex < 0 || entry.optionIndex >= len(l.options) {
		l.mu.Unlock()
		return blank()
	}
	option := l.options[entry.optionIndex]
	disabled := option.Disabled
	l.mu.Unlock()

	highlighted := l.Highlighted()
	mouseOver := false
	if hover := l.MouseHoveringOver(); hover != nil && *hover == entry.optionIndex {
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
		style = l.GetVisualStyle(OptionListOptionComponent, componentClass)
	} else {
		style = l.GetVisualStyle(OptionListOptionComponent)
	}

	strips := l.getOptionRender(option, style)
	if entry.lineOffset < 0 || entry.lineOffset >= len(strips) {
		return blank()
	}
	return strips[entry.lineOffset]
}

// ---------------------------------------------------------------------------
// Scrolling and actions
// ---------------------------------------------------------------------------

// ScrollToHighlight scrolls to the highlighted option (Python's
// scroll_to_highlight). Pass true for top to ensure the highlighted option is
// at the top of the widget.
func (l *OptionList) ScrollToHighlight(top ...bool) {
	highlighted := l.Highlighted()
	if highlighted == nil || !l.IsMounted() {
		return
	}
	l.updateLines()
	l.mu.Lock()
	y, ok := l.lineCache.indexToLine[*highlighted]
	height := l.lineCache.heights[*highlighted]
	l.mu.Unlock()
	if !ok {
		return
	}
	scrollTop := len(top) > 0 && top[0]
	scrollWidth := l.ScrollableContentRegion().Width
	l.ScrollToRegion(
		txgeom.Region{X: 0, Y: y, Width: scrollWidth, Height: height},
		WithScrollForce(true),
		WithScrollAnimate(false),
		WithScrollTop(scrollTop),
		WithScrollImmediate(true),
	)
}

// ActionCursorUp moves the highlight up to the previous enabled option
// (Python's action_cursor_up).
func (l *OptionList) ActionCursorUp() {
	options := l.Options()
	_ = l.SetHighlighted(txnavigation.FindNextEnabled(options, cloneOptionalInt(l.Highlighted()), txnavigation.DirectionBackward))
}

// ActionCursorDown moves the highlight down to the next enabled option
// (Python's action_cursor_down).
func (l *OptionList) ActionCursorDown() {
	options := l.Options()
	_ = l.SetHighlighted(txnavigation.FindNextEnabled(options, cloneOptionalInt(l.Highlighted()), txnavigation.DirectionForward))
}

// ActionFirst moves the highlight to the first enabled option (Python's
// action_first).
func (l *OptionList) ActionFirst() {
	_ = l.SetHighlighted(txnavigation.FindFirstEnabled(l.Options()))
}

// ActionLast moves the highlight to the last enabled option (Python's
// action_last).
func (l *OptionList) ActionLast() {
	_ = l.SetHighlighted(txnavigation.FindLastEnabled(l.Options()))
}

// movePage moves the highlight roughly by one page in the given direction,
// avoiding disabled options (Python's _move_page).
func (l *OptionList) movePage(direction txnavigation.Direction) {
	if l.OptionCount() == 0 {
		return
	}
	height := l.ScrollableContentRegion().Height
	l.updateLines()
	anchorIndex := 0
	if highlighted := l.Highlighted(); highlighted != nil {
		anchorIndex = *highlighted
	}
	l.mu.Lock()
	lines := append([]optionLine(nil), l.lineCache.lines...)
	y, ok := l.lineCache.indexToLine[anchorIndex]
	options := append([]*Option(nil), l.options...)
	l.mu.Unlock()
	if !ok || len(lines) == 0 {
		return
	}
	y = txgeom.Clamp(y+int(direction)*height, 0, len(lines)-1)
	if y < 0 || y >= len(lines) {
		return
	}
	optionIndex := lines[y].optionIndex
	_ = l.SetHighlighted(txnavigation.FindNextEnabledNoWrap(options, &optionIndex, direction, true))
}

// ActionPageUp moves the highlight up one page (Python's action_page_up).
func (l *OptionList) ActionPageUp() {
	if l.Highlighted() == nil {
		l.ActionFirst()
	} else {
		l.movePage(txnavigation.DirectionBackward)
	}
}

// ActionPageDown moves the highlight down one page (Python's
// action_page_down).
func (l *OptionList) ActionPageDown() {
	if l.Highlighted() == nil {
		l.ActionLast()
	} else {
		l.movePage(txnavigation.DirectionForward)
	}
}

// ActionSelect selects the currently highlighted option (Python's
// action_select). If an option is selected then an OptionListOptionSelected
// message is posted.
func (l *OptionList) ActionSelect() {
	highlighted := l.Highlighted()
	if highlighted == nil {
		return
	}
	index := *highlighted
	l.mu.Lock()
	if index < 0 || index >= len(l.options) {
		l.mu.Unlock()
		return
	}
	option := l.options[index]
	disabled := option.Disabled
	l.mu.Unlock()
	if !disabled {
		l.PostMessage(NewOptionListOptionSelected(l, option, index))
	}
}

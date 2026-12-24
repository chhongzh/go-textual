package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txvalidation "github.com/chhongzh/go-textualize/validation"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txcells "github.com/chhongzh/go-textualize/cells"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_input.go is a faithful Go port of textual/widgets/_input.py (and the
// re-export shim textual/widgets/input.py).
//
// Input is a single line text input widget built on ScrollView.
//
// Go conventions used by this port:
//
//   - The class-level configuration (DEFAULT_CSS, COMPONENT_CLASSES, BINDINGS
//     and can_focus) is registered with RegisterWidgetClass and also exposed
//     through the DOM* class methods read by the framework.
//   - Reactive attributes (value, selection, placeholder, password, compact,
//     cursor_blink, cursor_visible, suggestion, valid_empty) are bound in the
//     constructor and read/written with accessors: Value()/SetValue,
//     Selection()/SetSelection, Placeholder()/SetPlaceholder, ... The bound
//     *Reactive values are available from the matching *Reactive() methods for
//     data binding.
//   - Python's `Input.Selection` NamedTuple collides with the core text
//     Selection type, so it is named InputSelection here. Cursor positions and
//     all string indexes are Unicode code point (rune) offsets, matching
//     Python's str indexing.
//   - Python's nested messages Changed, Submitted and Blurred are named
//     InputChanged, InputSubmitted and InputBlurred. Their handler names match
//     Python ("on_input_changed", ...).
//   - Python's `type` argument is represented by the InputType string alias
//     and its constants (InputTypeText, InputTypeInteger, InputTypeNumber).
//   - Python async methods (submit, key/mouse handlers, suggester worker) are
//     synchronous Go methods. Suggester lookups post SuggestionReady
//     synchronously rather than running in a worker.
//   - MaskedInput embeds Input and overrides behaviour through exported
//     hook methods (ValueText, ValidateValue, WatchPlaceholder,
//     WatchTemplate, InsertTextAtCursor, Validate, ...). Internally Input
//     dispatches to those hooks through typed domOverride interfaces so that a
//     subclass embedded in Input's owner chain is honoured.

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Types and errors
// ---------------------------------------------------------------------------

// InputValidationOn identifies a moment at which an Input validates its value
// (Python's InputValidationOn literal: "blur", "changed", "submitted").
type InputValidationOn = string

// Possible Input validation triggers.
const (
	InputValidationOnBlur      InputValidationOn = "blur"
	InputValidationOnChanged   InputValidationOn = "changed"
	InputValidationOnSubmitted InputValidationOn = "submitted"
)

// inputPossibleValidateOnValues is Python's _POSSIBLE_VALIDATE_ON_VALUES.
var inputPossibleValidateOnValues = []string{
	InputValidationOnBlur,
	InputValidationOnChanged,
	InputValidationOnSubmitted,
}

// InputType is the type of an Input (Python's InputType literal: "text",
// "integer", "number").
type InputType = string

// Valid Input types.
const (
	InputTypeText    InputType = "text"
	InputTypeInteger InputType = "integer"
	InputTypeNumber  InputType = "number"
)

// inputRestrictPatterns holds the regular expressions used to restrict input
// based on its type (Python's _RESTRICT_TYPES). A nil entry means no
// restriction.
var inputRestrictPatterns = map[InputType]*compiledPattern{
	InputTypeInteger: newCompiledPattern(`\A(?:[-+]?(?:\d*|\d+_)*)\z`),
	InputTypeNumber:  newCompiledPattern(`\A(?:[-+]?(?:\d*|\d+_)*\.?(?:\d*|\d+_)*(?:\d[eE]?[-+]?(?:\d*|\d+_)*)?)\z`),
}

// InputError describes an invalid Input configuration or value (the Go
// counterpart of the ValueError raised by Python's Input / MaskedInput).
type InputError struct {
	Message string
}

// NewInputError creates an InputError.
func NewInputError(message string) *InputError { return &InputError{Message: message} }

// Error implements the error interface.
func (e *InputError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// InputSelection
// ---------------------------------------------------------------------------

// InputSelection is a range of selected text within an Input (Python's
// Input.Selection NamedTuple). Text can be selected by clicking and dragging
// the mouse, or by pressing shift+arrow keys.
type InputSelection struct {
	// Start is the start index of the selection.
	Start int
	// End is the end index of the selection (also the cursor position).
	End int
}

// NewInputCursorSelection creates a selection from a cursor position (Python's
// Selection.cursor classmethod).
func NewInputCursorSelection(cursorPosition int) InputSelection {
	return InputSelection{Start: cursorPosition, End: cursorPosition}
}

// IsEmpty reports whether the selection is empty (Python's Selection.is_empty).
func (s InputSelection) IsEmpty() bool { return s.Start == s.End }

// ---------------------------------------------------------------------------
// Input CSS, bindings and class metadata
// ---------------------------------------------------------------------------

// InputDefaultCSS is the DEFAULT_CSS of Input (Python's Input.DEFAULT_CSS).
const InputDefaultCSS = `
    Input {
        background: $surface;
        color: $foreground;
        padding: 0 2;
        border: tall $border-blurred;
        width: 100%;
        height: 3;
        scrollbar-size-horizontal: 0;
        pointer: text;

        &.-textual-compact {
            border: none !important;
            height: 1;
            padding: 0;
            &.-invalid {
                background-tint: $error 20%;
            }
        }

        &:focus {
            border: tall $border;
            background-tint: $foreground 5%;
        }
        &>.input--cursor {
            background: $input-cursor-background;
            color: $input-cursor-foreground;
            text-style: $input-cursor-text-style;
        }
        &>.input--selection {
            background: $input-selection-background;
            color: $input-selection-foreground;
        }
        &>.input--placeholder, &>.input--suggestion {
            color: $text-disabled;
        }
        &.-invalid {
            border: tall $error 60%;
        }
        &.-invalid:focus {
            border: tall $error;
        }

        &:ansi {
            background: ansi_default;
            color: ansi_default;
            &>.input--cursor {
                background: ansi_white;
                color: ansi_black;
            }
            &>.input--placeholder, &>.input--suggestion {
                text-style: dim;
                color: ansi_default;
            }
            &.-invalid {
                border: tall ansi_red;
            }
            &.-invalid:focus {
                border: tall ansi_red;
            }
        }
    }

    `

// Component classes exposed by Input.
const (
	InputCursorComponent      = "input--cursor"
	InputPlaceholderComponent = "input--placeholder"
	InputSuggestionComponent  = "input--suggestion"
	InputSelectionComponent   = "input--selection"
)

func inputComponentClasses() []string {
	return []string{
		InputCursorComponent,
		InputPlaceholderComponent,
		InputSuggestionComponent,
		InputSelectionComponent,
	}
}

func inputBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("left", "cursor_left", txbinding.WithBindingDescription("Move cursor left"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("shift+left", "cursor_left(True)", txbinding.WithBindingDescription("Move cursor left and select"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+left", "cursor_left_word", txbinding.WithBindingDescription("Move cursor left a word"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+shift+left", "cursor_left_word(True)", txbinding.WithBindingDescription("Move cursor left a word and select"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("right", "cursor_right", txbinding.WithBindingDescription("Move cursor right or accept the completion suggestion"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("shift+right", "cursor_right(True)", txbinding.WithBindingDescription("Move cursor right and select"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+right", "cursor_right_word", txbinding.WithBindingDescription("Move cursor right a word"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+shift+right", "cursor_right_word(True)", txbinding.WithBindingDescription("Move cursor right a word and select"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("backspace", "delete_left", txbinding.WithBindingDescription("Delete character left"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+shift+a", "select_all", txbinding.WithBindingDescription("Select all"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("home,ctrl+a", "home", txbinding.WithBindingDescription("Go to start"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("end,ctrl+e", "end", txbinding.WithBindingDescription("Go to end"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("shift+home", "home(True)", txbinding.WithBindingDescription("Select line start"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("shift+end", "end(True)", txbinding.WithBindingDescription("Select line end"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("delete,ctrl+d", "delete_right", txbinding.WithBindingDescription("Delete character right"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("enter", "submit", txbinding.WithBindingDescription("Submit"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+w", "delete_left_word", txbinding.WithBindingDescription("Delete left to start of word"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+u,super+backspace", "delete_left_all", txbinding.WithBindingDescription("Delete all to the left"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+backspace,alt+backspace", "delete_right_word", txbinding.WithBindingDescription("Delete right to start of word"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+k", "delete_right_all", txbinding.WithBindingDescription("Delete all to the right"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+x", "cut", txbinding.WithBindingDescription("Cut selected text"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+c,super+c", "copy", txbinding.WithBindingDescription("Copy selected text"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+v", "paste", txbinding.WithBindingDescription("Paste text from the clipboard"), txbinding.WithBindingShow(false)),
	}
}

func init() {
	css := InputDefaultCSS
	RegisterWidgetClass(&Input{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         inputBindings(),
		ComponentClasses: inputComponentClasses(),
	})
	RegisterMessageMeta((*InputChanged)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_input_changed",
	})
	RegisterMessageMeta((*InputSubmitted)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_input_submitted",
	})
	RegisterMessageMeta((*InputBlurred)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_input_blurred",
	})
}

// ---------------------------------------------------------------------------
// Input messages
// ---------------------------------------------------------------------------

// InputChanged is posted when the input value changes (Python's Input.Changed).
//
// It can be handled with an OnInputChanged method on a subclass of Input or in
// a parent widget in the DOM.
type InputChanged struct {
	Message
	// Input is the Input widget that was changed.
	Input any
	// Value is the value that the input was changed to.
	Value string
	// ValidationResult is the result of validating the value, or nil if
	// validation was not performed.
	ValidationResult *txvalidation.ValidationResult
}

// NewInputChanged constructs an InputChanged message.
func NewInputChanged(input any, value string, validationResult *txvalidation.ValidationResult) *InputChanged {
	message := &InputChanged{Input: input, Value: value, ValidationResult: validationResult}
	InitMessage(message)
	return message
}

// Control returns the input widget that was changed (Python's Changed.control).
func (m *InputChanged) Control() any {
	if m == nil {
		return nil
	}
	return m.Input
}

// InputSubmitted is posted when enter is pressed within an Input (Python's
// Input.Submitted).
type InputSubmitted struct {
	Message
	// Input is the Input widget that is being submitted.
	Input any
	// Value is the value of the Input being submitted.
	Value string
	// ValidationResult is the result of validating the value on submission,
	// or nil if validation was not performed.
	ValidationResult *txvalidation.ValidationResult
}

// NewInputSubmitted constructs an InputSubmitted message.
func NewInputSubmitted(input any, value string, validationResult *txvalidation.ValidationResult) *InputSubmitted {
	message := &InputSubmitted{Input: input, Value: value, ValidationResult: validationResult}
	InitMessage(message)
	return message
}

// Control returns the input widget being submitted (Python's
// Submitted.control).
func (m *InputSubmitted) Control() any {
	if m == nil {
		return nil
	}
	return m.Input
}

// InputBlurred is posted when the widget is blurred (Python's Input.Blurred).
type InputBlurred struct {
	Message
	// Input is the Input widget that was blurred.
	Input any
	// Value is the value of the input when it was blurred.
	Value string
	// ValidationResult is the result of validating the value on blur, or nil
	// if validation was not performed.
	ValidationResult *txvalidation.ValidationResult
}

// NewInputBlurred constructs an InputBlurred message.
func NewInputBlurred(input any, value string, validationResult *txvalidation.ValidationResult) *InputBlurred {
	message := &InputBlurred{Input: input, Value: value, ValidationResult: validationResult}
	InitMessage(message)
	return message
}

// Control returns the input widget that was blurred (Python's Blurred.control).
func (m *InputBlurred) Control() any {
	if m == nil {
		return nil
	}
	return m.Input
}

// Compile-time checks that the messages implement MessageItem.
var (
	_ MessageItem = (*InputChanged)(nil)
	_ MessageItem = (*InputSubmitted)(nil)
	_ MessageItem = (*InputBlurred)(nil)
)

// ---------------------------------------------------------------------------
// Input options
// ---------------------------------------------------------------------------

// inputConfig holds the keyword arguments of Input.__init__.
type inputConfig struct {
	value         *string
	placeholder   string
	highlighter   rich.Highlighter
	password      bool
	restrict      *string
	inputType     InputType
	maxLength     int
	suggester     *Suggester
	validators    []txvalidation.Validator
	validateOn    []InputValidationOn
	validateOnSet bool
	validEmpty    bool
	selectOnFocus bool
	tooltip       any
	hasTooltip    bool
	compact       bool
}

func defaultInputConfig() inputConfig {
	return inputConfig{inputType: InputTypeText, selectOnFocus: true}
}

// InputOption configures an Input created with NewInput (the Go equivalent of
// the keyword arguments of Input.__init__). WidgetOption values (name, id,
// classes, disabled, ...) are also accepted by NewInput.
type InputOption func(*inputConfig)

// WithInputValue sets the initial value of the input (Python's value).
func WithInputValue(value string) InputOption {
	return func(config *inputConfig) {
		v := value
		config.value = &v
	}
}

// WithInputPlaceholder sets the placeholder text (Python's placeholder).
func WithInputPlaceholder(placeholder string) InputOption {
	return func(config *inputConfig) { config.placeholder = placeholder }
}

// WithInputHighlighter sets the highlighter used to style the value (Python's
// highlighter).
func WithInputHighlighter(highlighter rich.Highlighter) InputOption {
	return func(config *inputConfig) { config.highlighter = highlighter }
}

// WithInputPassword enables or disables password obfuscation (Python's
// password).
func WithInputPassword(password bool) InputOption {
	return func(config *inputConfig) { config.password = password }
}

// WithInputRestrict sets a regular expression which limits the value (Python's
// restrict). An empty pattern is allowed; use SetRestrict(nil) to remove a
// restriction.
func WithInputRestrict(restrict string) InputOption {
	return func(config *inputConfig) {
		value := restrict
		config.restrict = &value
	}
}

// WithInputRestrictPattern sets (or clears) the restrict regular expression.
func WithInputRestrictPattern(restrict *string) InputOption {
	return func(config *inputConfig) {
		if restrict == nil {
			config.restrict = nil
			return
		}
		value := *restrict
		config.restrict = &value
	}
}

// WithInputType sets the input type ("text", "integer" or "number").
func WithInputType(inputType InputType) InputOption {
	return func(config *inputConfig) { config.inputType = inputType }
}

// WithInputMaxLength sets the maximum length of the input, in characters (0
// means no maximum).
func WithInputMaxLength(maxLength int) InputOption {
	return func(config *inputConfig) { config.maxLength = maxLength }
}

// WithInputSuggester sets the suggester used to provide completions.
func WithInputSuggester(suggester *Suggester) InputOption {
	return func(config *inputConfig) { config.suggester = suggester }
}

// WithInputValidator adds a single validator.
func WithInputValidator(validator txvalidation.Validator) InputOption {
	return func(config *inputConfig) {
		if validator != nil {
			config.validators = append(config.validators, validator)
		}
	}
}

// WithInputValidators adds validators (Python's validators).
func WithInputValidators(validators ...txvalidation.Validator) InputOption {
	return func(config *inputConfig) {
		for _, validator := range validators {
			if validator != nil {
				config.validators = append(config.validators, validator)
			}
		}
	}
}

// WithInputValidateOn sets the events which trigger validation ("blur",
// "changed", "submitted"). Passing no values disables validation (the default
// when the option is omitted is to validate on all three events).
func WithInputValidateOn(validateOn ...InputValidationOn) InputOption {
	return func(config *inputConfig) {
		config.validateOnSet = true
		config.validateOn = append([]InputValidationOn(nil), validateOn...)
	}
}

// WithInputValidEmpty makes empty values pass validation (Python's
// valid_empty).
func WithInputValidEmpty(validEmpty bool) InputOption {
	return func(config *inputConfig) { config.validEmpty = validEmpty }
}

// WithInputSelectOnFocus sets whether all text is selected when the input is
// focused (Python's select_on_focus).
func WithInputSelectOnFocus(selectOnFocus bool) InputOption {
	return func(config *inputConfig) { config.selectOnFocus = selectOnFocus }
}

// WithInputTooltip sets the tooltip of the input (Python's tooltip).
func WithInputTooltip(tooltip any) InputOption {
	return func(config *inputConfig) {
		config.tooltip = tooltip
		config.hasTooltip = tooltip != nil
	}
}

// WithInputCompact makes the input compact (without borders) (Python's
// compact).
func WithInputCompact(compact bool) InputOption {
	return func(config *inputConfig) { config.compact = compact }
}

// ---------------------------------------------------------------------------
// Input
// ---------------------------------------------------------------------------

// Input is a text input widget (Python's Input, a ScrollView subclass).
type Input struct {
	ScrollView

	// Python's plain (non-reactive) attributes.
	//
	// Restrict is a regular expression limiting the value (nil for none).
	Restrict *string
	// Type is the type of the input (Python's `type`).
	Type InputType
	// MaxLength is the maximum length of the input, in characters (0 for no
	// maximum).
	MaxLength int
	// Validators are the validators run by Validate.
	Validators []txvalidation.Validator
	// Suggester provides completion suggestions as the user types.
	Suggester *Suggester
	// Highlighter styles the rendered value (used when not a password).
	Highlighter rich.Highlighter
	// SelectOnFocus selects all text when focused.
	SelectOnFocus bool
	// ValidateOn holds the events ("blur", "changed", "submitted") which
	// trigger validation (Python's validate_on set).
	ValidateOn map[string]bool

	// Bound reactives.
	valueReactive         *txreactive.Reactive[string]
	selectionReactive     *txreactive.Reactive[InputSelection]
	placeholderReactive   *txreactive.Reactive[string]
	cursorVisibleReactive *txreactive.Reactive[bool]
	passwordReactive      *txreactive.Reactive[bool]
	suggestionReactive    *txreactive.Reactive[string]
	cursorBlinkReactive   *txreactive.Reactive[bool]
	compactReactive       *txreactive.Reactive[bool]
	validEmptyReactive    *txreactive.Reactive[bool]

	// Internal state.
	blinkTimer   *Timer
	selecting    bool
	initialValue bool
	valid        bool
}

// NewInput creates an Input.
//
// Arguments may be InputOption values (e.g. WithInputValue,
// WithInputPlaceholder), WidgetOption values (e.g. WithID, WithClasses,
// WithName, WithDisabled), or a string which sets the initial value (Python's
// positional value argument). Invalid input types panic with an *InputError;
// use NewInputChecked to receive the error instead.
func NewInput(options ...any) *Input {
	input, err := newInput(options)
	if err != nil {
		panic(err)
	}
	return input
}

// NewInputChecked creates an Input, returning an error for invalid options
// (for example an unknown input type) instead of panicking.
func NewInputChecked(options ...any) (*Input, error) {
	return newInput(options)
}

func newInput(options []any) (*Input, error) {
	config := defaultInputConfig()
	widgetOptions := make([]WidgetOption, 0)
	positionalStrings := 0
	for _, option := range options {
		switch value := option.(type) {
		case nil:
			continue
		case string:
			switch positionalStrings {
			case 0:
				v := value
				config.value = &v
			case 1:
				config.placeholder = value
			default:
				return nil, NewInputError(fmt.Sprintf(
					"Input received too many positional strings (%d)", positionalStrings+1,
				))
			}
			positionalStrings++
		case WidgetOption:
			widgetOptions = append(widgetOptions, value)
		case InputOption:
			if value != nil {
				value(&config)
			}
		default:
			return nil, NewInputError(fmt.Sprintf("unsupported Input option %T", option))
		}
	}
	if !inputIsValidType(config.inputType) {
		return nil, NewInputError(fmt.Sprintf(
			"Input type must be one of %s; not %s",
			txcsstokenizer.FriendlyList([]string{InputTypeInteger, InputTypeNumber, InputTypeText}),
			txpycompat.StrRepr(config.inputType),
		))
	}
	input := &Input{}
	input.initInputBase(input, config, widgetOptions)
	return input, nil
}

// inputIsValidType reports whether inputType is one of the supported types.
func inputIsValidType(inputType InputType) bool {
	switch inputType {
	case InputTypeText, InputTypeInteger, InputTypeNumber:
		return true
	default:
		return false
	}
}

// Init initializes the embedded Input with default options (Python's Input
// hook for types embedding Input).
func (i *Input) Init(owner any, options ...WidgetOption) {
	i.initInputBase(owner, defaultInputConfig(), options)
}

// initInputBase initializes the embedded Input for a concrete widget type.
func (i *Input) initInputBase(owner any, config inputConfig, widgetOptions []WidgetOption) {
	if owner == nil {
		owner = i
	}
	wOptions := append([]WidgetOption(nil), widgetOptions...)
	i.ScrollView.Init(owner, wOptions...)

	// Plain attributes.
	i.Restrict = nil
	if config.restrict != nil {
		value := *config.restrict
		i.Restrict = &value
	}
	i.Type = config.inputType
	if i.Type == "" {
		i.Type = InputTypeText
	}
	i.MaxLength = config.maxLength
	i.Suggester = config.suggester
	i.Highlighter = config.highlighter
	i.SelectOnFocus = config.selectOnFocus
	i.ValidateOn = map[string]bool{}
	if config.validateOnSet {
		for _, name := range config.validateOn {
			switch name {
			case InputValidationOnBlur, InputValidationOnChanged, InputValidationOnSubmitted:
				i.ValidateOn[name] = true
			}
		}
	} else {
		for _, name := range inputPossibleValidateOnValues {
			i.ValidateOn[name] = true
		}
	}

	// Validators (copy, then add the default validator for integer/number).
	i.Validators = append([]txvalidation.Validator(nil), config.validators...)
	if len(i.Validators) == 0 {
		switch i.Type {
		case InputTypeInteger:
			i.Validators = append(i.Validators, txvalidation.NewInteger())
		case InputTypeNumber:
			i.Validators = append(i.Validators, txvalidation.NewNumber())
		}
	}
	i.selecting = false
	i.valid = true
	i.initialValue = true

	// Bind reactive attributes to the outer widget.
	host := inputReactiveHost(owner, i)

	i.valueReactive = txreactive.NewReactive[string]("", txreactive.WithReactiveInit(false))
	i.valueReactive.Watch(func(oldValue, value string) {
		inputDispatchWatchValue(i, oldValue, value)
	})
	i.mustBindReactive(host, i.valueReactive, "value")

	i.selectionReactive = txreactive.NewReactive(NewInputCursorSelection(0))
	i.selectionReactive.Validate(func(selection InputSelection) InputSelection {
		return i.dispatchValidateSelection(selection)
	})
	i.selectionReactive.Watch(func(oldValue, value InputSelection) {
		inputDispatchWatchSelection(i, oldValue, value)
	})
	i.mustBindReactive(host, i.selectionReactive, "selection")

	i.placeholderReactive = txreactive.NewReactive("")
	i.placeholderReactive.Watch(func(oldValue, value string) {
		inputDispatchWatchPlaceholder(i, oldValue, value)
	})
	i.mustBindReactive(host, i.placeholderReactive, "placeholder")

	i.cursorVisibleReactive = txreactive.NewReactive(true)
	i.mustBindReactive(host, i.cursorVisibleReactive, "cursor_visible")

	i.passwordReactive = txreactive.NewReactive(false)
	i.mustBindReactive(host, i.passwordReactive, "password")

	i.suggestionReactive = txreactive.NewReactive("")
	i.mustBindReactive(host, i.suggestionReactive, "suggestion")

	i.cursorBlinkReactive = txreactive.NewReactive[bool](true, txreactive.WithReactiveInit(false))
	i.cursorBlinkReactive.Watch(func(oldValue, value bool) {
		inputDispatchWatchCursorBlink(i, oldValue, value)
	})
	i.mustBindReactive(host, i.cursorBlinkReactive, "cursor_blink")

	i.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	i.mustBindReactive(host, i.compactReactive, "compact")

	i.validEmptyReactive = txreactive.NewVar(false)
	i.validEmptyReactive.Watch(func(oldValue, value bool) {
		inputDispatchWatchValidEmpty(i, oldValue, value)
	})
	i.mustBindReactive(host, i.validEmptyReactive, "valid_empty")
	_ = i.validEmptyReactive.SetRaw(config.validEmpty)

	// Initial reactive values (in Python's constructor order).
	_ = i.placeholderReactive.Set(config.placeholder)
	_ = i.passwordReactive.Set(config.password)

	// Initial value.
	if config.value != nil {
		_ = i.SetValue(*config.value)
	}
	if config.hasTooltip {
		i.SetTooltip(config.tooltip)
	}
	_ = i.compactReactive.Set(config.compact)
}

// inputReactiveHost returns the ReactiveHost for owner, falling back to
// fallback.
func inputReactiveHost(owner any, fallback any) txreactive.ReactiveHost {
	if host, ok := owner.(txreactive.ReactiveHost); ok && host != nil {
		return host
	}
	if host, ok := fallback.(txreactive.ReactiveHost); ok && host != nil {
		return host
	}
	return nil
}

// mustBindReactive binds r to host under name, panicking on error (a binding
// clash indicates a programming error).
func (i *Input) mustBindReactive(host txreactive.ReactiveHost, r interface {
	Bind(txreactive.ReactiveHost, string) error
}, name string) {
	if host == nil {
		panic(txreactive.NewReactiveError("Input has no reactive host"))
	}
	if err := r.Bind(host, name); err != nil {
		panic(err)
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (i *Input) DOMCSSTypeName() string { return "Input" }

// DOMBindings returns the keyboard bindings for Input.
func (i *Input) DOMBindings() []txbinding.BindingType { return inputBindings() }

// DOMComponentClasses returns the COMPONENT_CLASSES of Input.
func (i *Input) DOMComponentClasses() []string { return inputComponentClasses() }

// DOMDefaultCSS returns the DEFAULT_CSS of Input.
func (i *Input) DOMDefaultCSS() string { return InputDefaultCSS }

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// Value returns the current value of the input (Python's value reactive).
func (i *Input) Value() string { return i.valueReactive.Get() }

// SetValue sets the value of the input (Python's `input.value = ...`). For a
// MaskedInput the value is validated against the template first.
func (i *Input) SetValue(value string) error {
	validated, err := i.callValidateValue(value)
	if err != nil {
		return err
	}
	return i.valueReactive.Set(validated)
}

// ValueReactive returns the bound value reactive descriptor.
func (i *Input) ValueReactive() *txreactive.Reactive[string] { return i.valueReactive }

// Selection returns the currently selected range of text (Python's selection
// reactive).
func (i *Input) Selection() InputSelection { return i.selectionReactive.Get() }

// SetSelection sets the selected range of text.
func (i *Input) SetSelection(selection InputSelection) error {
	return i.selectionReactive.Set(selection)
}

// SelectionReactive returns the bound selection reactive descriptor.
func (i *Input) SelectionReactive() *txreactive.Reactive[InputSelection] { return i.selectionReactive }

// CursorPosition returns the position of the cursor, corresponding to the end
// of the selection (Python's cursor_position property).
func (i *Input) CursorPosition() int { return i.Selection().End }

// SetCursorPosition sets the cursor position, collapsing the selection.
func (i *Input) SetCursorPosition(position int) error {
	return i.SetSelection(NewInputCursorSelection(position))
}

// Placeholder returns the placeholder text.
func (i *Input) Placeholder() string { return i.placeholderReactive.Get() }

// SetPlaceholder sets the placeholder text.
func (i *Input) SetPlaceholder(placeholder string) error {
	return i.placeholderReactive.Set(placeholder)
}

// PlaceholderReactive returns the bound placeholder reactive descriptor.
func (i *Input) PlaceholderReactive() *txreactive.Reactive[string] { return i.placeholderReactive }

// Password reports whether the value is obfuscated.
func (i *Input) Password() bool { return i.passwordReactive.Get() }

// SetPassword enables or disables password obfuscation.
func (i *Input) SetPassword(password bool) error { return i.passwordReactive.Set(password) }

// PasswordReactive returns the bound password reactive descriptor.
func (i *Input) PasswordReactive() *txreactive.Reactive[bool] { return i.passwordReactive }

// Compact reports whether compact display is enabled.
func (i *Input) Compact() bool { return i.compactReactive.Get() }

// SetCompact enables or disables compact display.
func (i *Input) SetCompact(compact bool) error { return i.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive descriptor.
func (i *Input) CompactReactive() *txreactive.Reactive[bool] { return i.compactReactive }

// CursorBlink reports whether the cursor blinks.
func (i *Input) CursorBlink() bool { return i.cursorBlinkReactive.Get() }

// SetCursorBlink enables or disables cursor blinking.
func (i *Input) SetCursorBlink(blink bool) error { return i.cursorBlinkReactive.Set(blink) }

// CursorBlinkReactive returns the bound cursor_blink reactive descriptor.
func (i *Input) CursorBlinkReactive() *txreactive.Reactive[bool] { return i.cursorBlinkReactive }

// CursorVisible reports whether the cursor is currently drawn (Python's
// _cursor_visible).
func (i *Input) CursorVisible() bool { return i.cursorVisibleReactive.Get() }

// SetCursorVisible sets whether the cursor is currently drawn.
func (i *Input) SetCursorVisible(visible bool) error {
	return i.cursorVisibleReactive.Set(visible)
}

// CursorVisibleReactive returns the bound cursor_visible reactive descriptor.
func (i *Input) CursorVisibleReactive() *txreactive.Reactive[bool] { return i.cursorVisibleReactive }

// Suggestion returns the current completion suggestion (Python's _suggestion).
func (i *Input) Suggestion() string { return i.suggestionReactive.Get() }

// SetSuggestion sets the current completion suggestion.
func (i *Input) SetSuggestion(suggestion string) error {
	return i.suggestionReactive.Set(suggestion)
}

// SuggestionReactive returns the bound suggestion reactive descriptor.
func (i *Input) SuggestionReactive() *txreactive.Reactive[string] { return i.suggestionReactive }

// ValidEmpty reports whether empty values should pass validation.
func (i *Input) ValidEmpty() bool { return i.validEmptyReactive.Get() }

// SetValidEmpty sets whether empty values should pass validation.
func (i *Input) SetValidEmpty(validEmpty bool) error {
	return i.validEmptyReactive.Set(validEmpty)
}

// ValidEmptyReactive returns the bound valid_empty reactive descriptor.
func (i *Input) ValidEmptyReactive() *txreactive.Reactive[bool] { return i.validEmptyReactive }

// IsValid reports whether the value has passed validation (Python's is_valid).
func (i *Input) IsValid() bool { return i.valid }

// ---------------------------------------------------------------------------
// Hook dispatch helpers
// ---------------------------------------------------------------------------

// inputDispatchWatchValue dispatches the value watcher to a subclass override
// when present, trying (old, new), (new) and () signatures, and falling back
// to the base WatchValue.
func inputDispatchWatchValue(i *Input, oldValue, newValue string) {
	owner := i.outerSelf()
	if o, ok := domOverride[interface{ WatchValue(string, string) }](owner); ok {
		o.WatchValue(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchValue(string) }](owner); ok {
		o.WatchValue(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchValue() }](owner); ok {
		o.WatchValue()
		return
	}
	i.WatchValue(newValue)
}

// inputDispatchWatchSelection dispatches the selection watcher to a subclass
// override when present, falling back to the base WatchSelection.
func inputDispatchWatchSelection(i *Input, oldValue, newValue InputSelection) {
	owner := i.outerSelf()
	if o, ok := domOverride[interface {
		WatchSelection(InputSelection, InputSelection)
	}](owner); ok {
		o.WatchSelection(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchSelection(InputSelection) }](owner); ok {
		o.WatchSelection(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchSelection() }](owner); ok {
		o.WatchSelection()
		return
	}
	i.WatchSelection(newValue)
}

// inputDispatchWatchPlaceholder dispatches the placeholder watcher to a
// subclass override (MaskedInput defines WatchPlaceholder); plain Input has no
// base implementation.
func inputDispatchWatchPlaceholder(i *Input, oldValue, newValue string) {
	owner := i.outerSelf()
	if o, ok := domOverride[interface{ WatchPlaceholder(string, string) }](owner); ok {
		o.WatchPlaceholder(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchPlaceholder(string) }](owner); ok {
		o.WatchPlaceholder(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchPlaceholder() }](owner); ok {
		o.WatchPlaceholder()
	}
}

// inputDispatchWatchCursorBlink dispatches the cursor_blink watcher to a
// subclass override when present, falling back to the base WatchCursorBlink.
func inputDispatchWatchCursorBlink(i *Input, oldValue, newValue bool) {
	owner := i.outerSelf()
	if o, ok := domOverride[interface{ WatchCursorBlink(bool, bool) }](owner); ok {
		o.WatchCursorBlink(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchCursorBlink(bool) }](owner); ok {
		o.WatchCursorBlink(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchCursorBlink() }](owner); ok {
		o.WatchCursorBlink()
		return
	}
	i.WatchCursorBlink(newValue)
}

// inputDispatchWatchValidEmpty dispatches the valid_empty watcher to a
// subclass override when present, falling back to the base WatchValidEmpty.
func inputDispatchWatchValidEmpty(i *Input, oldValue, newValue bool) {
	owner := i.outerSelf()
	if o, ok := domOverride[interface{ WatchValidEmpty(bool, bool) }](owner); ok {
		o.WatchValidEmpty(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchValidEmpty(bool) }](owner); ok {
		o.WatchValidEmpty(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchValidEmpty() }](owner); ok {
		o.WatchValidEmpty()
	}
}

// dispatchValidateSelection invokes a subclass ValidateSelection override
// when present.
func (i *Input) dispatchValidateSelection(selection InputSelection) InputSelection {
	if override, ok := domOverride[interface {
		ValidateSelection(InputSelection) InputSelection
	}](i.outerSelf()); ok {
		return override.ValidateSelection(selection)
	}
	return i.ValidateSelection(selection)
}

// callValidateValue invokes a subclass ValidateValue override when present.
//
// ValidateValue is used by MaskedInput to enforce its template when the value
// is set.
func (i *Input) callValidateValue(value string) (string, error) {
	if validator, ok := domOverride[interface {
		ValidateValue(string) (string, error)
	}](i.outerSelf()); ok {
		return validator.ValidateValue(value)
	}
	return value, nil
}

// dispatchValidate invokes a subclass Validate override when present.
func (i *Input) dispatchValidate(value string) *txvalidation.ValidationResult {
	if validator, ok := domOverride[interface {
		Validate(string) *txvalidation.ValidationResult
	}](i.outerSelf()); ok {
		return validator.Validate(value)
	}
	return i.Validate(value)
}

// ---------------------------------------------------------------------------
// Validation and selection helpers
// ---------------------------------------------------------------------------

// ValidateSelection clamps a selection to the bounds of the value (Python's
// validate_selection).
func (i *Input) ValidateSelection(selection InputSelection) InputSelection {
	length := utf8.RuneCountInString(i.Value())
	return InputSelection{
		Start: txgeom.Clamp(selection.Start, 0, length),
		End:   txgeom.Clamp(selection.End, 0, length),
	}
}

// Validate runs all validators on value, combining the results into one
// (Python's Input.validate). It returns nil when validation was not performed
// (no validators, or a valid empty value). It also updates the -invalid and
// -valid CSS classes.
func (i *Input) Validate(value string) *txvalidation.ValidationResult {
	setClasses := func() {
		valid := i.valid
		_ = i.SetClass(!valid, "-invalid")
		_ = i.SetClass(valid, "-valid")
	}

	if len(i.Validators) == 0 {
		i.valid = true
		setClasses()
		return nil
	}
	if i.ValidEmpty() && value == "" {
		i.valid = true
		setClasses()
		return nil
	}
	results := make([]txvalidation.ValidationResult, 0, len(i.Validators))
	for _, validator := range i.Validators {
		if validator == nil {
			continue
		}
		results = append(results, validator.Validate(value))
	}
	combined := txvalidation.MergeValidationResults(results...)
	i.valid = combined.IsValid()
	setClasses()
	return &combined
}

// CheckConsumeKey reports whether the widget may capture the given key
// (Python's check_consume_key). Input captures printable characters.
func (i *Input) CheckConsumeKey(key string, character *string) bool {
	return character != nil && inputIsPrintable(*character)
}

// inputIsPrintable reports whether every character of text is printable in
// Python's sense (str.isprintable): Unicode "Other" and "Separator" categories
// are non-printable, except for the ASCII space.
func inputIsPrintable(text string) bool {
	for _, r := range text {
		if r == ' ' {
			continue
		}
		if unicode.Is(unicode.Z, r) {
			return false
		}
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// CursorAtStart reports whether the cursor is at the start (Python's
// cursor_at_start).
func (i *Input) CursorAtStart() bool { return i.CursorPosition() == 0 }

// CursorAtEnd reports whether the cursor is at the end (Python's
// cursor_at_end).
func (i *Input) CursorAtEnd() bool {
	return i.CursorPosition() == utf8.RuneCountInString(i.Value())
}

// positionToCell converts a rune index within the value to a cell position
// (Python's _position_to_cell).
func (i *Input) positionToCell(position int) int {
	value := i.Value()
	runes := []rune(value)
	position = txgeom.Clamp(position, 0, len(runes))
	return rich.CellLen(txcells.ExpandTabsInline(string(runes[:position]), 4))
}

// cursorOffset returns the cell offset of the cursor (Python's _cursor_offset).
func (i *Input) cursorOffset() int {
	offset := i.positionToCell(i.CursorPosition())
	if i.CursorAtEnd() {
		offset++
	}
	return offset
}

// CursorScreenOffset returns the offset of the cursor in screen space (Python's
// cursor_screen_offset).
func (i *Input) CursorScreenOffset() txgeom.Offset {
	region := i.ContentRegion()
	scrollX := i.ScrollOffset().X
	return txgeom.Offset{X: region.X + i.cursorOffset() - scrollX, Y: region.Y}
}

// dispatchClearSelection clears any screen text selection via the app.
func (i *Input) dispatchClearSelection() {
	app := i.App()
	if app == nil {
		return
	}
	if clearer, ok := app.(interface{ ClearSelection() }); ok {
		clearer.ClearSelection()
	}
}

// dispatchSetCursorPosition sets the terminal cursor position on the app
// (Python's `app.cursor_position = offset`).
func (i *Input) dispatchSetCursorPosition(offset txgeom.Offset) {
	app := i.App()
	if app == nil {
		return
	}
	if setter, ok := app.(interface{ SetCursorPosition(txgeom.Offset) }); ok {
		setter.SetCursorPosition(offset)
		return
	}
	if a, ok := app.(*App); ok {
		a.mu.Lock()
		a.cursorPosition = offset
		a.mu.Unlock()
	}
}

// dispatchAppBell rings the terminal bell (Python's app.bell).
func (i *Input) dispatchAppBell() {
	app := i.App()
	if app == nil {
		return
	}
	if bell, ok := app.(interface{ Bell() }); ok {
		bell.Bell()
	}
}

// dispatchCopyToClipboard copies text to the app clipboard (Python's
// app.copy_to_clipboard).
func (i *Input) dispatchCopyToClipboard(text string) {
	app := i.App()
	if app == nil {
		return
	}
	if copier, ok := app.(interface{ CopyToClipboard(string) }); ok {
		copier.CopyToClipboard(text)
	}
}

// dispatchClipboard returns the app clipboard contents (Python's app.clipboard).
func (i *Input) dispatchClipboard() string {
	app := i.App()
	if app == nil {
		return ""
	}
	if provider, ok := app.(interface{ Clipboard() string }); ok {
		return provider.Clipboard()
	}
	return ""
}

// inputTextSelectionSignal returns the screen's TextSelectionStartedSignal, or
// nil.
func inputTextSelectionSignal(screen any) *txreactive.Signal[any] {
	if screen == nil {
		return nil
	}
	if provider, ok := screen.(interface {
		TextSelectionStartedSignal() *txreactive.Signal[any]
	}); ok {
		return provider.TextSelectionStartedSignal()
	}
	if base := screenOf(screen); base != nil {
		return base.TextSelectionStartedSignal
	}
	return nil
}

// ---------------------------------------------------------------------------
// Watchers
// ---------------------------------------------------------------------------

// WatchValue updates the virtual size and suggestion, validates the value,
// posts InputChanged, and updates the cursor/selection (Python's _watch_value).
func (i *Input) WatchValue(value string) {
	_ = i.SetVirtualSize(txgeom.Size{Width: i.ContentWidth(), Height: 1})
	_ = i.suggestionReactive.Set("")
	if i.Suggester != nil && value != "" {
		requester, ok := i.outerSelf().(txcontracts.MessageTarget)
		if !ok || requester == nil {
			requester = i
		}
		i.Suggester.GetSuggestionFor(requester, value)
	}
	if styles := i.Styles(); styles != nil && styles.AutoDimensions() {
		i.Refresh(WithDOMRefreshLayout(true))
	}

	var validationResult *txvalidation.ValidationResult
	if i.ValidateOn[InputValidationOnChanged] {
		validationResult = i.dispatchValidate(value)
	}
	i.PostMessage(NewInputChanged(i.outerSelf(), value, validationResult))

	if i.initialValue {
		_ = i.SetCursorPosition(utf8.RuneCountInString(value))
		i.initialValue = false
	} else {
		// Force re-validation of the selection to account for the new length.
		selection := i.selectionReactive.Get()
		_ = i.selectionReactive.Set(selection)
	}
}

// WatchSelection clears any screen selection, updates the terminal cursor
// position and scrolls the cursor into view (Python's _watch_selection).
func (i *Input) WatchSelection(selection InputSelection) {
	i.dispatchClearSelection()
	i.dispatchSetCursorPosition(i.CursorScreenOffset())
	if !i.initialValue {
		i.ScrollToRegion(
			txgeom.Region{X: i.cursorOffset(), Y: 0, Width: 1, Height: 1},
			WithScrollForce(true),
			WithScrollAnimate(false),
		)
	}
}

// WatchCursorBlink updates the blink timer when cursor_blink changes (Python's
// _watch_cursor_blink).
func (i *Input) WatchCursorBlink(blink bool) {
	if i.blinkTimer != nil {
		if blink {
			i.blinkTimer.Resume()
		} else {
			i.pauseBlink(false)
			_ = i.SetCursorVisible(true)
		}
	}
}

// WatchValidEmpty repeats validation when valid_empty changes (Python's
// _watch_valid_empty).
func (i *Input) WatchValidEmpty() {
	if override, ok := domOverride[interface{ WatchValue(string) }](i.outerSelf()); ok {
		override.WatchValue(i.Value())
	}
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// ValueText returns the value rendered as Rich Text (Python's _value property):
// the highlighter is applied, or bullets are used for passwords.
func (i *Input) ValueText() *rich.Text {
	if i.Password() {
		count := utf8.RuneCountInString(i.Value())
		return rich.NewText(strings.Repeat("•", count),
			rich.WithTextNoWrap(true),
			rich.WithTextOverflow(rich.OverflowIgnore),
			rich.WithTextEnd(""),
		)
	}
	text := rich.NewText(i.Value(),
		rich.WithTextNoWrap(true),
		rich.WithTextOverflow(rich.OverflowIgnore),
		rich.WithTextEnd(""),
	)
	if i.Highlighter != nil {
		if highlighted, err := rich.Highlight(i.Highlighter, text); err == nil {
			return highlighted
		}
	}
	return text
}

// valueText returns ValueText, honouring a subclass (MaskedInput) override.
func (i *Input) valueText() *rich.Text {
	if override, ok := domOverride[interface{ ValueText() *rich.Text }](i.outerSelf()); ok {
		if text := override.ValueText(); text != nil {
			return text
		}
	}
	return i.ValueText()
}

// ContentWidth returns the width of the content (Python's content_width).
func (i *Input) ContentWidth() int {
	if i.Placeholder() != "" && i.Value() == "" {
		return rich.CellLen(i.Placeholder())
	}
	// Extra space for the cursor at the end.
	return i.valueText().CellLen() + 1
}

// GetContentWidth gets the width of the content (Python's get_content_width).
func (i *Input) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	return i.ContentWidth()
}

// GetContentHeight gets the height of the content (Python's get_content_height).
func (i *Input) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	return 1
}

// inputConsoleAndOptions returns the app console and console options for
// widget w (falling back to a default console when detached).
func inputConsoleAndOptions(w *Widget) (*rich.Console, rich.ConsoleOptions) {
	console := w.Console()
	if console == nil {
		console = rich.NewConsole()
	}
	if app := w.App(); app != nil {
		if provider, ok := app.(interface{ ConsoleOptions() rich.ConsoleOptions }); ok {
			return console, provider.ConsoleOptions()
		}
	}
	return console, console.Options()
}

// RenderLine renders a single line of the input (Python's render_line).
func (i *Input) RenderLine(y int) *txrender.Strip {
	if y != 0 {
		return txrender.StripBlank(i.Size().Width, i.RichStyle())
	}
	console, consoleOptions := inputConsoleAndOptions(i.WidgetBase())
	maxContentWidth := i.ScrollableContentRegion().Width
	var strip *txrender.Strip

	if i.Value() == "" {
		placeholder := rich.NewText(i.Placeholder(),
			rich.WithTextJustify(rich.JustifyLeft),
			rich.WithTextEnd(""),
		)
		placeholder.Stylize(i.GetComponentRichStyle(InputPlaceholderComponent, rich.NullStyle()))
		if i.HasFocus() {
			cursorStyle := i.GetComponentRichStyle(InputCursorComponent, rich.NullStyle())
			if i.CursorVisible() {
				if placeholder.Len() == 0 {
					placeholder = rich.NewText(" ", rich.WithTextEnd(""))
				}
				placeholder.Stylize(cursorStyle, 0, 1)
			}
		}
		options := consoleOptions.UpdateWidth(maxContentWidth + 1)
		strip = txrender.NewStrip(console.Render(placeholder, &options))
	} else {
		result := i.valueText()
		value := i.Value()
		valueLength := utf8.RuneCountInString(value)
		suggestion := i.Suggestion()
		suggestionRunes := []rune(suggestion)
		showSuggestion := len(suggestionRunes) > valueLength && i.HasFocus()
		if showSuggestion {
			result.Append(rich.NewText(
				string(suggestionRunes[valueLength:]),
				rich.WithTextStyle(i.GetComponentRichStyle(InputSuggestionComponent, rich.NullStyle())),
				rich.WithTextEnd(""),
			))
		}

		if i.HasFocus() {
			selection := i.Selection()
			if !selection.IsEmpty() {
				start, end := selection.Start, selection.End
				if start > end {
					start, end = end, start
				}
				result.StylizeBefore(i.GetComponentRichStyle(InputSelectionComponent, rich.NullStyle()), start, end)
			}
			if i.CursorVisible() {
				cursorStyle := i.GetComponentRichStyle(InputCursorComponent, rich.NullStyle())
				cursor := i.CursorPosition()
				if !showSuggestion && i.CursorAtEnd() {
					result.PadRight(1)
				}
				result.Stylize(cursorStyle, cursor, cursor+1)
			}
		}

		options := consoleOptions.UpdateWidth(i.ContentWidth())
		segments := console.Render(result, &options)
		strip = txrender.NewStrip(segments)
		scrollX := i.ScrollOffset().X
		strip = strip.Crop(scrollX, scrollX+maxContentWidth+1)
		strip = strip.ExtendCellLength(maxContentWidth + 1)
	}

	return strip.ApplyStyle(i.RichStyle())
}

// ---------------------------------------------------------------------------
// Cursor blinking
// ---------------------------------------------------------------------------

// toggleCursor toggles cursor visibility (Python's _toggle_cursor).
func (i *Input) toggleCursor() {
	if i.IsScreenActive() {
		_ = i.SetCursorVisible(!i.CursorVisible())
	} else {
		_ = i.SetCursorVisible(true)
	}
}

// restartBlink resets the cursor blink cycle (Python's _restart_blink).
func (i *Input) restartBlink() {
	_ = i.SetCursorVisible(true)
	if i.CursorBlink() && i.blinkTimer != nil {
		i.blinkTimer.Reset()
	}
}

// pauseBlink hides the cursor and pauses the blink cycle (Python's
// _pause_blink).
func (i *Input) pauseBlink(visible bool) {
	_ = i.SetCursorVisible(visible)
	if i.blinkTimer != nil {
		i.blinkTimer.Pause()
	}
}

// ---------------------------------------------------------------------------
// Event handlers
// ---------------------------------------------------------------------------

// OnMount subscribes to the screen's text selection signal and starts the
// cursor blink timer (Python's _on_mount).
func (i *Input) OnMount(event *Mount) {
	if screen := i.Screen(); screen != nil {
		if signal := inputTextSelectionSignal(screen); signal != nil {
			if node, ok := i.outerSelf().(txreactive.SignalNode); ok {
				_ = signal.Subscribe(node, func(any) {
					_ = i.SetSelection(NewInputCursorSelection(i.CursorPosition()))
				}, true)
			}
		}
	}
	pause := !(i.CursorBlink() && i.HasFocus())
	i.blinkTimer = i.SetInterval(0.5, func() { i.toggleCursor() },
		WithTimerPause(pause),
		WithTimerName("cursor blink"),
	)
}

// OnBlur pauses the cursor blink, validates when configured and posts
// InputBlurred (Python's _on_blur).
func (i *Input) OnBlur(event *Blur) {
	i.pauseBlink(false)
	var validationResult *txvalidation.ValidationResult
	if i.ValidateOn[InputValidationOnBlur] {
		validationResult = i.dispatchValidate(i.Value())
	}
	i.PostMessage(NewInputBlurred(i.outerSelf(), i.Value(), validationResult))
}

// OnFocus restarts the cursor blink, selects all text when configured and
// updates the terminal cursor (Python's _on_focus).
func (i *Input) OnFocus(event *Focus) {
	i.restartBlink()
	if i.SelectOnFocus && (event == nil || !event.FromAppFocus) {
		_ = i.SetSelection(InputSelection{Start: 0, End: utf8.RuneCountInString(i.Value())})
	}
	i.dispatchSetCursorPosition(i.CursorScreenOffset())
	_ = i.suggestionReactive.Set("")
}

// OnKey handles printable key presses, inserting (or replacing) text (Python's
// _on_key).
func (i *Input) OnKey(event *Key) {
	if event == nil {
		return
	}
	i.restartBlink()
	if event.IsPrintable() && event.Character != nil {
		event.Stop()
		character := *event.Character
		selection := i.Selection()
		if selection.IsEmpty() {
			i.dispatchInsertTextAtCursor(character)
		} else {
			i.Replace(character, selection.Start, selection.End)
		}
		event.PreventDefault()
	}
}

// dispatchInsertTextAtCursor invokes a subclass InsertTextAtCursor override
// when present, otherwise InsertTextAtCursor.
func (i *Input) dispatchInsertTextAtCursor(text string) {
	if override, ok := domOverride[interface{ InsertTextAtCursor(string) }](i.outerSelf()); ok {
		override.InsertTextAtCursor(text)
		return
	}
	i.InsertTextAtCursor(text)
}

// OnPaste handles paste events, inserting the first pasted line (Python's
// _on_paste).
func (i *Input) OnPaste(event *Paste) {
	if event == nil {
		return
	}
	if event.Text != "" {
		line := inputFirstLine(event.Text)
		selection := i.Selection()
		if selection.IsEmpty() {
			i.dispatchInsertTextAtCursor(line)
		} else {
			i.Replace(line, selection.Start, selection.End)
		}
	}
	event.Stop()
}

// inputFirstLine returns Python's text.splitlines()[0] for non-empty text.
func inputFirstLine(text string) string {
	if text == "" {
		return ""
	}
	for index, r := range text {
		switch r {
		case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x85', '\u2028', '\u2029':
			return text[:index]
		}
	}
	return text
}

// cellOffsetToIndex converts a cell offset to a character index, accounting for
// character width (Python's _cell_offset_to_index).
func (i *Input) cellOffsetToIndex(offset int) int {
	cellOffset := 0
	scrollX := i.ScrollOffset().X
	offset += scrollX
	runes := []rune(i.Value())
	for index, char := range runes {
		cellWidth := rich.GetCharacterCellSize(char)
		if cellOffset <= offset && offset < cellOffset+cellWidth {
			return index
		}
		cellOffset += cellWidth
	}
	return txgeom.Clamp(offset, 0, len(runes))
}

// OnMouseDown positions the cursor and starts a mouse selection (Python's
// _on_mouse_down).
func (i *Input) OnMouseDown(event *MouseDown) {
	if event == nil {
		return
	}
	i.pauseBlink(true)
	offset := event.GetContentOffsetCapture(i.outerSelf())
	_ = i.SetSelection(NewInputCursorSelection(i.cellOffsetToIndex(offset.X)))
	i.selecting = true
	i.CaptureMouse()
}

// endSelecting ends a mouse selection if one is active (Python's
// _end_selecting).
func (i *Input) endSelecting() {
	if i.selecting {
		i.selecting = false
		i.ReleaseMouse()
		i.restartBlink()
	}
}

// OnMouseRelease ends mouse selection (Python's _on_mouse_release).
func (i *Input) OnMouseRelease(event *MouseRelease) {
	i.endSelecting()
}

// OnMouseUp ends mouse selection (Python's _on_mouse_up).
func (i *Input) OnMouseUp(event *MouseUp) {
	i.endSelecting()
}

// OnMouseMove extends the selection while dragging (Python's _on_mouse_move).
func (i *Input) OnMouseMove(event *MouseMove) {
	if event == nil || !i.selecting {
		return
	}
	offset := event.GetContentOffsetCapture(i.outerSelf())
	selectionStart := i.Selection().Start
	_ = i.SetSelection(InputSelection{
		Start: selectionStart,
		End:   i.cellOffsetToIndex(offset.X),
	})
}

// OnSuggestionReady sets the suggestion when it corresponds to the current
// value (Python's _on_suggestion_ready).
func (i *Input) OnSuggestionReady(event *SuggestionReady) {
	if event == nil {
		return
	}
	if event.Value == i.Value() {
		_ = i.suggestionReactive.Set(event.Suggestion)
	}
}

// ---------------------------------------------------------------------------
// Text editing
// ---------------------------------------------------------------------------

// InsertTextAtCursor inserts new text at the cursor, moving the cursor to the
// end of the inserted text (Python's insert_text_at_cursor).
func (i *Input) InsertTextAtCursor(text string) {
	i.Insert(text, i.CursorPosition())
}

// Restricted is called when a character has been restricted (Python's
// restricted). The default behavior rings the system bell.
func (i *Input) Restricted() {
	i.dispatchAppBell()
}

// callRestricted invokes a subclass Restricted override when present.
func (i *Input) callRestricted() {
	if override, ok := domOverride[interface{ Restricted() }](i.outerSelf()); ok {
		override.Restricted()
		return
	}
	i.Restricted()
}

// Clear clears the input (Python's clear).
func (i *Input) Clear() {
	_ = i.SetValue("")
}

// SelectedText returns the text between the start and end points of the
// current selection (Python's selected_text property).
func (i *Input) SelectedText() string {
	selection := i.Selection()
	start, end := selection.Start, selection.End
	if start > end {
		start, end = end, start
	}
	runes := []rune(i.Value())
	start = txgeom.Clamp(start, 0, len(runes))
	end = txgeom.Clamp(end, 0, len(runes))
	if end <= start {
		return ""
	}
	return string(runes[start:end])
}

// inputFullMatch reports whether value matches pattern in full, using Python
// re.fullmatch semantics. A pattern which fails to compile does not match.
func inputFullMatch(pattern, value string) bool {
	compiled, err := txvalidation.CompilePythonRegex(pattern, 0)
	if err != nil {
		return false
	}
	return compiled.MatchString(value)
}

// Replace replaces the text between start and end with text (Python's
// replace). If the new value is not allowed by max_length, restrict or type,
// Restricted is called instead.
func (i *Input) Replace(text string, start, end int) {
	value := i.Value()
	runes := []rune(value)
	length := len(runes)

	a := start
	if a < 0 {
		a = 0
	}
	b := end
	if b > length {
		b = length
	}
	lo, hi := a, b
	if lo > hi {
		lo, hi = hi, lo
	}

	prefix := inputRuneSlicePrefix(runes, lo)
	suffix := inputRuneSliceSuffix(runes, hi)
	newValue := prefix + text + suffix

	allowed := true
	if i.MaxLength != 0 && utf8.RuneCountInString(newValue) > i.MaxLength {
		allowed = false
	}
	if allowed && i.Restrict != nil && *i.Restrict != "" {
		if !inputFullMatch(*i.Restrict, newValue) {
			allowed = false
		}
	}
	if allowed && i.Type != "" {
		if pattern := inputRestrictPatterns[i.Type]; pattern != nil {
			if !pattern.MatchString(newValue) {
				allowed = false
			}
		}
	}

	if !allowed {
		i.callRestricted()
		return
	}
	if err := i.SetValue(newValue); err != nil {
		// A subclass value validator (MaskedInput template) rejected the new
		// value.
		i.callRestricted()
		return
	}
	_ = i.SetCursorPosition(lo + utf8.RuneCountInString(text))
}

// inputRuneSlicePrefix returns runes[:index] with Python slice semantics.
func inputRuneSlicePrefix(runes []rune, index int) string {
	length := len(runes)
	if index < 0 {
		index += length
		if index < 0 {
			index = 0
		}
	} else if index > length {
		index = length
	}
	return string(runes[:index])
}

// inputRuneSliceSuffix returns runes[index:] with Python slice semantics.
func inputRuneSliceSuffix(runes []rune, index int) string {
	length := len(runes)
	if index < 0 {
		index += length
		if index < 0 {
			index = 0
		}
	} else if index > length {
		index = length
	}
	return string(runes[index:])
}

// Insert inserts text at the given index (Python's insert).
func (i *Input) Insert(text string, index int) {
	i.Replace(text, index, index)
}

// Delete deletes the text between start and end (Python's delete).
func (i *Input) Delete(start, end int) {
	i.Replace("", start, end)
}

// DeleteSelection deletes the current selection (Python's delete_selection).
func (i *Input) DeleteSelection() {
	selection := i.Selection()
	i.Delete(selection.Start, selection.End)
}

// ---------------------------------------------------------------------------
// Word boundaries (Python's _WORD_START = re.compile(r"(?<=\W)\w"))
// ---------------------------------------------------------------------------

// inputIsWordRune reports whether r matches Python's regex \w (alphanumeric
// in the Unicode sense, plus underscore).
func inputIsWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// inputWordStarts returns the rune indexes matching Python's (?<=\W)\w in s.
// Lookbehind requires a preceding character, so index 0 never matches.
func inputWordStarts(s string) []int {
	runes := []rune(s)
	var starts []int
	for index := 1; index < len(runes); index++ {
		if inputIsWordRune(runes[index]) && !inputIsWordRune(runes[index-1]) {
			starts = append(starts, index)
		}
	}
	return starts
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

// ActionCursorLeft moves the cursor one position to the left (Python's
// action_cursor_left).
func (i *Input) ActionCursorLeft(selectArg ...bool) {
	selectText := len(selectArg) > 0 && selectArg[0]
	selection := i.Selection()
	if selectText {
		_ = i.SetSelection(InputSelection{Start: selection.Start, End: selection.End - 1})
		return
	}
	if selection.IsEmpty() {
		_ = i.SetCursorPosition(i.CursorPosition() - 1)
	} else {
		target := selection.Start
		if selection.End < target {
			target = selection.End
		}
		_ = i.SetCursorPosition(target)
	}
}

// ActionCursorRight accepts an auto-completion or moves the cursor one
// position to the right (Python's action_cursor_right).
func (i *Input) ActionCursorRight(selectArg ...bool) {
	selectText := len(selectArg) > 0 && selectArg[0]
	selection := i.Selection()
	if selectText {
		_ = i.SetSelection(InputSelection{Start: selection.Start, End: selection.End + 1})
		return
	}
	if i.CursorAtEnd() && i.Suggestion() != "" {
		suggestion := i.Suggestion()
		if err := i.SetValue(suggestion); err != nil {
			i.callRestricted()
			return
		}
		_ = i.SetCursorPosition(utf8.RuneCountInString(i.Value()))
		return
	}
	if selection.IsEmpty() {
		_ = i.SetCursorPosition(i.CursorPosition() + 1)
	} else {
		target := selection.Start
		if selection.End > target {
			target = selection.End
		}
		_ = i.SetCursorPosition(target)
	}
}

// SelectAll selects all of the text in the Input (Python's select_all).
func (i *Input) SelectAll() {
	_ = i.SetSelection(InputSelection{Start: 0, End: utf8.RuneCountInString(i.Value())})
	_ = i.suggestionReactive.Set("")
}

// ActionSelectAll selects all of the text in the Input (Python's
// action_select_all).
func (i *Input) ActionSelectAll() {
	i.SelectAll()
}

// ActionHome moves the cursor to the start of the input (Python's action_home).
func (i *Input) ActionHome(selectArg ...bool) {
	selectText := len(selectArg) > 0 && selectArg[0]
	if selectText {
		_ = i.SetSelection(InputSelection{Start: i.CursorPosition(), End: 0})
		return
	}
	_ = i.SetCursorPosition(0)
}

// ActionEnd moves the cursor to the end of the input (Python's action_end).
func (i *Input) ActionEnd(selectArg ...bool) {
	selectText := len(selectArg) > 0 && selectArg[0]
	if selectText {
		_ = i.SetSelection(InputSelection{Start: i.CursorPosition(), End: utf8.RuneCountInString(i.Value())})
		return
	}
	_ = i.SetCursorPosition(utf8.RuneCountInString(i.Value()))
}

// ActionCursorLeftWord moves the cursor left to the start of a word (Python's
// action_cursor_left_word).
func (i *Input) ActionCursorLeftWord(selectArg ...bool) {
	selectText := len(selectArg) > 0 && selectArg[0]
	if i.Password() {
		i.ActionHome(selectText)
		return
	}
	selection := i.Selection()
	start := selection.Start
	runes := []rune(i.Value())
	cursor := txgeom.Clamp(i.CursorPosition(), 0, len(runes))
	starts := inputWordStarts(string(runes[:cursor]))
	target := 0
	if len(starts) > 0 {
		target = starts[len(starts)-1]
	}
	if selectText {
		_ = i.SetSelection(InputSelection{Start: start, End: target})
	} else {
		_ = i.SetCursorPosition(target)
	}
}

// ActionCursorRightWord moves the cursor right to the start of a word (Python's
// action_cursor_right_word).
func (i *Input) ActionCursorRightWord(selectArg ...bool) {
	selectText := len(selectArg) > 0 && selectArg[0]
	if i.Password() {
		i.ActionEnd(selectText)
		return
	}
	runes := []rune(i.Value())
	cursor := txgeom.Clamp(i.CursorPosition(), 0, len(runes))
	starts := inputWordStarts(string(runes[cursor:]))
	selection := i.Selection()
	start, end := selection.Start, selection.End
	target := len(runes)
	if len(starts) > 0 {
		target = end + starts[0]
	}
	if selectText {
		_ = i.SetSelection(InputSelection{Start: start, End: target})
	} else {
		_ = i.SetCursorPosition(target)
	}
}

// ActionDeleteRight deletes one character at the current cursor position
// (Python's action_delete_right).
func (i *Input) ActionDeleteRight() {
	if i.Selection().IsEmpty() {
		i.Delete(i.CursorPosition(), i.CursorPosition()+1)
	} else {
		i.DeleteSelection()
	}
}

// ActionDeleteRightWord deletes the current character and all rightward to the
// start of the next word (Python's action_delete_right_word).
func (i *Input) ActionDeleteRightWord() {
	if !i.Selection().IsEmpty() {
		i.DeleteSelection()
		return
	}
	if i.Password() {
		i.ActionDeleteRightAll()
		return
	}
	runes := []rune(i.Value())
	cursor := txgeom.Clamp(i.CursorPosition(), 0, len(runes))
	starts := inputWordStarts(string(runes[cursor:]))
	if len(starts) == 0 {
		i.ActionDeleteRightAll()
		return
	}
	start := cursor
	end := start + starts[0]
	i.Delete(start, end)
}

// ActionDeleteRightAll deletes the current character and all characters to the
// right of the cursor position (Python's action_delete_right_all).
func (i *Input) ActionDeleteRightAll() {
	if i.Selection().IsEmpty() {
		i.Delete(i.CursorPosition(), utf8.RuneCountInString(i.Value()))
	} else {
		i.DeleteSelection()
	}
}

// ActionDeleteLeft deletes one character to the left of the current cursor
// position (Python's action_delete_left).
func (i *Input) ActionDeleteLeft() {
	if i.Selection().IsEmpty() {
		i.Delete(i.CursorPosition()-1, i.CursorPosition())
	} else {
		i.DeleteSelection()
	}
}

// ActionDeleteLeftWord deletes leftward of the cursor position to the start of
// a word (Python's action_delete_left_word).
func (i *Input) ActionDeleteLeftWord() {
	if !i.Selection().IsEmpty() {
		i.DeleteSelection()
		return
	}
	if i.Password() {
		i.ActionDeleteLeftAll()
		return
	}
	runes := []rune(i.Value())
	cursor := txgeom.Clamp(i.CursorPosition(), 0, len(runes))
	starts := inputWordStarts(string(runes[:cursor]))
	target := 0
	if len(starts) > 0 {
		target = starts[len(starts)-1]
	}
	i.Delete(target, i.CursorPosition())
}

// ActionDeleteLeftAll deletes all characters to the left of the cursor
// position (Python's action_delete_left_all).
func (i *Input) ActionDeleteLeftAll() {
	if i.Selection().IsEmpty() {
		i.Delete(0, i.CursorPosition())
	} else {
		i.DeleteSelection()
	}
}

// ActionSubmit handles a submit action, validating when configured and posting
// InputSubmitted (Python's action_submit).
func (i *Input) ActionSubmit() error {
	var validationResult *txvalidation.ValidationResult
	if i.ValidateOn[InputValidationOnSubmitted] {
		validationResult = i.dispatchValidate(i.Value())
	}
	i.PostMessage(NewInputSubmitted(i.outerSelf(), i.Value(), validationResult))
	return nil
}

// ActionCut cuts the current selection: copies it to the clipboard and removes
// it from the input (Python's action_cut).
func (i *Input) ActionCut() {
	i.dispatchCopyToClipboard(i.SelectedText())
	i.DeleteSelection()
}

// ActionCopy copies the current selection to the clipboard (Python's
// action_copy). It returns a *SkipAction error when nothing is selected.
func (i *Input) ActionCopy() error {
	selectedText := i.SelectedText()
	if selectedText == "" {
		return txbinding.NewSkipAction()
	}
	i.dispatchCopyToClipboard(selectedText)
	return nil
}

// ActionPaste pastes from the local clipboard (Python's action_paste).
func (i *Input) ActionPaste() {
	clipboard := i.dispatchClipboard()
	selection := i.Selection()
	i.Replace(clipboard, selection.Start, selection.End)
}

// ---------------------------------------------------------------------------
// regexpValue
// ---------------------------------------------------------------------------

// compiledPattern is a compiled regular expression used for type restrictions.
type compiledPattern struct {
	re interface {
		MatchString(string) bool
	}
}

// newCompiledPattern compiles pattern, panicking if it is invalid.
func newCompiledPattern(pattern string) *compiledPattern {
	compiled, err := txvalidation.CompilePythonRegex(pattern, 0)
	if err != nil {
		panic(err)
	}
	return &compiledPattern{re: compiled}
}

// MatchString reports whether value matches the compiled expression.
func (r *compiledPattern) MatchString(value string) bool {
	if r == nil || r.re == nil {
		return true
	}
	return r.re.MatchString(value)
}

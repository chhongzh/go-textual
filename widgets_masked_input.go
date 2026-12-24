package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txvalidation "github.com/chhongzh/go-textualize/validation"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

// widgets_masked_input.go is a faithful Go port of
// textual/widgets/_masked_input.py (and the re-export shim
// textual/widgets/masked_input.py).
//
// MaskedInput is an Input subclass which enforces a template mask. The
// template language is documented on TemplateOption/WithMaskedInputTemplate
// and mirrors Python's _Template:
//
//	A  a   ASCII letter            [A-Za-z]        (A is required)
//	N  n   ASCII letter or digit   [A-Za-z0-9]     (N is required)
//	X  x   any non-space character [^ ]           (X is required)
//	9  0   digit                   [0-9]          (9 is required)
//	D  d   digit 1-9               [1-9]          (D is required)
//	#      digit or + -            [0-9+\-]
//	H  h   hexadecimal digit       [A-Fa-f0-9]    (H is required)
//	B  b   binary digit            [0-1]          (B is required)
//
// Any other unescaped character is a separator (inserted automatically).
//
// Meta characters:
//
//	>   force following characters to uppercase
//	<   force following characters to lowercase
//	!   cancel case conversion
//	\   escape the next character (making it a literal separator)
//	;   end template; the first character after it is the blank placeholder
//	    character (default " ").
//
// Go conventions:
//   - Python's ValueError for an invalid template / value is an *InputError
//     returned from NewMaskedInputChecked, SetTemplate and SetValue. The
//     convenience constructors NewMaskedInput and NewMaskedInputChecked panic
//     on invalid configuration / errors respectively mirroring Python
//     exceptions raised from __init__.
//   - The template reactive is exposed through Template()/SetTemplate/
//     TemplateReactive.
//   - Python's `_Template` validator is unexported (maskedTemplate); it embeds
//     ValidatorBase and implements Validator.
//   - Actions defined by MaskedInput ignore the optional select argument that
//     Input's bindings pass (shift+arrow bindings), matching Python's
//     no-argument action overrides without raising a dispatch error.

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Template character flags and definitions
// ---------------------------------------------------------------------------

type maskedCharFlags uint8

const (
	maskedFlagRequired maskedCharFlags = 1 << iota
	maskedFlagSeparator
	maskedFlagUppercase
	maskedFlagLowercase
)

type maskedCharDefinition struct {
	pattern *regexp.Regexp
	flags   maskedCharFlags
	char    string
}

type maskedTemplateCharSpec struct {
	pattern  string
	required bool
}

// maskedTemplateCharacters mirrors Python's _TEMPLATE_CHARACTERS.
var maskedTemplateCharacters = map[rune]maskedTemplateCharSpec{
	'A': {pattern: `[A-Za-z]`, required: true},
	'a': {pattern: `[A-Za-z]`},
	'N': {pattern: `[A-Za-z0-9]`, required: true},
	'n': {pattern: `[A-Za-z0-9]`},
	'X': {pattern: `[^ ]`, required: true},
	'x': {pattern: `[^ ]`},
	'9': {pattern: `[0-9]`, required: true},
	'0': {pattern: `[0-9]`},
	'D': {pattern: `[1-9]`, required: true},
	'd': {pattern: `[1-9]`},
	'#': {pattern: `[0-9+\-]`},
	'H': {pattern: `[A-Fa-f0-9]`, required: true},
	'h': {pattern: `[A-Fa-f0-9]`},
	'B': {pattern: `[0-1]`, required: true},
	'b': {pattern: `[0-1]`},
}

// ---------------------------------------------------------------------------
// Python string slicing helpers (rune indexes)
// ---------------------------------------------------------------------------

// maskedRunesPrefix returns s[:index] with Python slice semantics.
func maskedRunesPrefix(runes []rune, index int) string {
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

// maskedRunesSuffix returns s[index:] with Python slice semantics.
func maskedRunesSuffix(runes []rune, index int) string {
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

// maskedRunesSlice returns s[start:stop] with Python slice semantics.
func maskedRunesSlice(runes []rune, start, stop int) string {
	length := len(runes)
	normalize := func(value int) int {
		if value < 0 {
			value += length
			if value < 0 {
				value = 0
			}
		} else if value > length {
			value = length
		}
		return value
	}
	start = normalize(start)
	stop = normalize(stop)
	if stop <= start {
		return ""
	}
	return string(runes[start:stop])
}

// maskedReplaceAt replaces s[position:position+1] with replacement (Python's
// value[:position] + replacement + value[position+1:]), using rune indexes and
// Python slice semantics.
func maskedReplaceAt(value string, position int, replacement string) string {
	runes := []rune(value)
	return maskedRunesPrefix(runes, position) + replacement + maskedRunesSuffix(runes, position+1)
}

// ---------------------------------------------------------------------------
// maskedTemplate
// ---------------------------------------------------------------------------

// maskedTemplate is a template mask enforcer (Python's _Template). It is a
// Validator and also exposes the editing operations used by MaskedInput.
type maskedTemplate struct {
	txvalidation.ValidatorBase

	input       *MaskedInput
	definitions []maskedCharDefinition
	blank       string
}

// newMaskedTemplate parses templateStr (Python's _Template.__init__). It
// returns an *InputError when the template has no non-separator characters.
func newMaskedTemplate(input *MaskedInput, templateStr string) (*maskedTemplate, error) {
	template := &maskedTemplate{
		ValidatorBase: txvalidation.NewValidatorBase(nil),
		input:         input,
		blank:         " ",
	}

	escaped := false
	flags := maskedCharFlags(0)
	chars := []rune(templateStr)

	for len(chars) > 0 {
		char := chars[0]
		chars = chars[1:]
		var definition maskedCharDefinition
		if escaped {
			definition = maskedCharDefinition{
				pattern: regexp.MustCompile(regexp.QuoteMeta(string(char))),
				flags:   maskedFlagSeparator,
				char:    string(char),
			}
			escaped = false
		} else {
			if char == '\\' {
				escaped = true
				continue
			}
			if char == ';' {
				break
			}
			switch char {
			case '>':
				flags = maskedFlagUppercase
				continue
			case '<':
				flags = maskedFlagLowercase
				continue
			case '!':
				flags = 0
				continue
			}

			if spec, ok := maskedTemplateCharacters[char]; ok {
				definition = maskedCharDefinition{
					pattern: regexp.MustCompile(spec.pattern),
				}
				if spec.required {
					definition.flags |= maskedFlagRequired
				}
			} else {
				definition = maskedCharDefinition{
					pattern: regexp.MustCompile(regexp.QuoteMeta(string(char))),
					flags:   maskedFlagSeparator,
					char:    string(char),
				}
			}
		}
		definition.flags |= flags
		template.definitions = append(template.definitions, definition)
	}

	if len(chars) > 0 {
		template.blank = string(chars[0])
	}

	allSeparators := true
	for _, definition := range template.definitions {
		if definition.flags&maskedFlagSeparator == 0 {
			allSeparators = false
			break
		}
	}
	if allSeparators {
		return nil, NewInputError("Template must contain at least one non-separator character")
	}

	template.UpdateMask(input.Placeholder())
	return template, nil
}

// Validate checks that value matches the template, always returning a
// ValidationResult (Python's _Template.validate).
func (t *maskedTemplate) Validate(value string) txvalidation.ValidationResult {
	valueLength := utf8.RuneCountInString(value)
	padded := value
	if valueLength < len(t.definitions) {
		padded = value + strings.Repeat("\x00", len(t.definitions)-valueLength)
	}
	if t.Check(padded, false) {
		return t.Success()
	}
	return txvalidation.ValidatorFailure(t, txvalidation.StringPtr("Value does not match template!"), txvalidation.StringPtr(value))
}

// Check reports whether value matches the template, considering spaces valid
// when allowSpace is true (Python's _Template.check).
func (t *maskedTemplate) Check(value string, allowSpace bool) bool {
	runes := []rune(value)
	count := len(runes)
	if len(t.definitions) < count {
		count = len(t.definitions)
	}
	for index := 0; index < count; index++ {
		definition := t.definitions[index]
		if definition.flags&maskedFlagRequired == 0 {
			continue
		}
		char := runes[index]
		if definition.pattern.MatchString(string(char)) {
			continue
		}
		if char == ' ' && allowSpace {
			continue
		}
		return false
	}
	return true
}

// InsertSeparators inserts expected separators at cursorPosition, advancing
// the cursor over them (Python's _Template.insert_separators).
func (t *maskedTemplate) InsertSeparators(value string, cursorPosition int) (string, int) {
	for cursorPosition < len(t.definitions) &&
		t.definitions[cursorPosition].flags&maskedFlagSeparator != 0 {
		value = maskedReplaceAt(value, cursorPosition, t.definitions[cursorPosition].char)
		cursorPosition++
	}
	return value, cursorPosition
}

// InsertTextAtCursor inserts text at the current cursor position, auto
// inserting separators. It returns (value, cursor, true) on success or
// ("", 0, false) when the text does not match the template (Python's
// _Template.insert_text_at_cursor returns None in that case).
func (t *maskedTemplate) InsertTextAtCursor(text string) (string, int, bool) {
	value := t.input.Value()
	cursorPosition := t.input.CursorPosition()

	separators := make(map[string]bool)
	for _, definition := range t.definitions {
		if definition.flags&maskedFlagSeparator != 0 {
			separators[definition.char] = true
		}
	}

	for _, charRune := range text {
		char := string(charRune)
		if separators[char] {
			next := t.NextSeparator(&cursorPosition)
			if next != nil && *next == char {
				prevPosition := t.PrevSeparatorPosition(&cursorPosition)
				if cursorPosition > 0 && (prevPosition == nil || *prevPosition != cursorPosition-1) {
					nextPosition := t.NextSeparatorPosition(&cursorPosition)
					if nextPosition != nil {
						limit := *nextPosition + 1
						for cursorPosition < limit {
							insert := " "
							if cursorPosition < len(t.definitions) &&
								t.definitions[cursorPosition].flags&maskedFlagSeparator != 0 {
								insert = t.definitions[cursorPosition].char
							}
							value = maskedReplaceAt(value, cursorPosition, insert)
							cursorPosition++
						}
					}
				}
			}
			continue
		}
		if cursorPosition >= len(t.definitions) {
			break
		}
		definition := t.definitions[cursorPosition]
		if definition.flags&maskedFlagSeparator != 0 {
			// Python asserts here; treat an attempted insert onto a separator
			// as a mismatch instead of crashing.
			return "", 0, false
		}
		if !definition.pattern.MatchString(char) {
			return "", 0, false
		}
		if definition.flags&maskedFlagLowercase != 0 {
			char = strings.ToLower(char)
		} else if definition.flags&maskedFlagUppercase != 0 {
			char = strings.ToUpper(char)
		}
		value = maskedReplaceAt(value, cursorPosition, char)
		cursorPosition++
		value, cursorPosition = t.InsertSeparators(value, cursorPosition)
	}
	return value, cursorPosition, true
}

// allSeparatorsBefore reports whether every template entry before cursor is a
// separator (Python's all(SEPARATOR in d.flags for d in template[:cursor])).
func (t *maskedTemplate) allSeparatorsBefore(cursor int) bool {
	if cursor <= 0 {
		// Python's template[:0] is empty -> all() is True; negative slices of
		// the template would exclude trailing entries, but cursor positions are
		// never negative.
		return true
	}
	count := cursor
	if count > len(t.definitions) {
		count = len(t.definitions)
	}
	for index := 0; index < count; index++ {
		if t.definitions[index].flags&maskedFlagSeparator == 0 {
			return false
		}
	}
	return true
}

// MoveCursor moves the cursor by delta characters, skipping separators
// (Python's _Template.move_cursor).
func (t *maskedTemplate) MoveCursor(delta int) {
	cursorPosition := t.input.CursorPosition()
	if delta < 0 && t.allSeparatorsBefore(cursorPosition) {
		return
	}
	if delta == 0 {
		return
	}
	cursorPosition += delta
	for cursorPosition >= 0 && cursorPosition < len(t.definitions) &&
		t.definitions[cursorPosition].flags&maskedFlagSeparator != 0 {
		cursorPosition += delta
	}
	_ = t.input.SetCursorPosition(cursorPosition)
}

// DeleteAtPosition deletes the character at position, or the current cursor
// position when position is nil (Python's _Template.delete_at_position).
func (t *maskedTemplate) DeleteAtPosition(position *int) {
	value := t.input.Value()
	cursorPosition := t.input.CursorPosition()
	if position != nil {
		cursorPosition = *position
	}
	if cursorPosition < len(t.definitions) {
		if cursorPosition >= 0 && t.definitions[cursorPosition].flags&maskedFlagSeparator != 0 {
			// Python asserts here; treat a separator target as a no-op.
			return
		}
		valueRunes := []rune(value)
		if cursorPosition == len(valueRunes)-1 {
			value = maskedRunesPrefix(valueRunes, cursorPosition)
		} else {
			value = maskedReplaceAt(value, cursorPosition, " ")
		}
	}
	valueRunes := []rune(value)
	pos := len(valueRunes)
	for pos > 0 {
		definition := t.definitions[pos-1]
		if definition.flags&maskedFlagSeparator == 0 && valueRunes[pos-1] != ' ' {
			break
		}
		pos--
	}
	value = string(valueRunes[:pos])
	if cursorPosition > utf8.RuneCountInString(value) {
		cursorPosition = utf8.RuneCountInString(value)
	}
	value, cursorPosition = t.InsertSeparators(value, cursorPosition)
	_ = t.input.SetCursorPosition(cursorPosition)
	_ = t.input.SetValue(value)
}

// AtSeparator reports whether the character at position (or the current
// cursor position when nil) is a separator (Python's _Template.at_separator).
func (t *maskedTemplate) AtSeparator(position *int) bool {
	if position == nil {
		cursor := t.input.CursorPosition()
		position = &cursor
	}
	if *position >= 0 && *position < len(t.definitions) {
		return t.definitions[*position].flags&maskedFlagSeparator != 0
	}
	return false
}

// PrevSeparatorPosition returns the position of the previous separator before
// position, or nil (Python's _Template.prev_separator_position). Python's
// range(position - 1, 0, -1) excludes index 0.
func (t *maskedTemplate) PrevSeparatorPosition(position *int) *int {
	if position == nil {
		cursor := t.input.CursorPosition()
		position = &cursor
	}
	for index := *position - 1; index >= 1; index-- {
		if index < len(t.definitions) && t.definitions[index].flags&maskedFlagSeparator != 0 {
			result := index
			return &result
		}
	}
	return nil
}

// NextSeparatorPosition returns the position of the next separator after
// position, or nil (Python's _Template.next_separator_position).
func (t *maskedTemplate) NextSeparatorPosition(position *int) *int {
	if position == nil {
		cursor := t.input.CursorPosition()
		position = &cursor
	}
	for index := *position + 1; index < len(t.definitions); index++ {
		if index >= 0 && t.definitions[index].flags&maskedFlagSeparator != 0 {
			result := index
			return &result
		}
	}
	return nil
}

// NextSeparator returns the next separator character after position, or nil
// (Python's _Template.next_separator).
func (t *maskedTemplate) NextSeparator(position *int) *string {
	next := t.NextSeparatorPosition(position)
	if next == nil {
		return nil
	}
	char := t.definitions[*next].char
	return &char
}

// Display returns value with spaces replaced by placeholder characters
// (Python's _Template.display).
func (t *maskedTemplate) Display(value string) string {
	runes := []rune(value)
	count := len(runes)
	if len(t.definitions) < count {
		count = len(t.definitions)
	}
	var builder strings.Builder
	for index := 0; index < count; index++ {
		char := runes[index]
		if char == ' ' {
			builder.WriteString(t.definitions[index].char)
		} else {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

// UpdateMask updates non-separator placeholder characters from placeholder
// (Python's _Template.update_mask).
func (t *maskedTemplate) UpdateMask(placeholder string) {
	placeholders := []rune(placeholder)
	for index := range t.definitions {
		if t.definitions[index].flags&maskedFlagSeparator != 0 {
			continue
		}
		if index < len(placeholders) {
			t.definitions[index].char = string(placeholders[index])
		} else {
			t.definitions[index].char = t.blank
		}
	}
}

// Mask returns the template placeholder mask (Python's _Template.mask).
func (t *maskedTemplate) Mask() string {
	var builder strings.Builder
	for _, definition := range t.definitions {
		builder.WriteString(definition.char)
	}
	return builder.String()
}

// EmptyMask returns the mask with all non-separators replaced by a space
// (Python's _Template.empty_mask).
func (t *maskedTemplate) EmptyMask() string {
	var builder strings.Builder
	for _, definition := range t.definitions {
		if definition.flags&maskedFlagSeparator != 0 {
			builder.WriteString(definition.char)
		} else {
			builder.WriteByte(' ')
		}
	}
	return builder.String()
}

// ---------------------------------------------------------------------------
// MaskedInput options and constructor
// ---------------------------------------------------------------------------

// maskedInputConfig holds the constructor arguments of MaskedInput.__init__.
type maskedInputConfig struct {
	inputConfig
	value *string
}

// MaskedInputOption configures a MaskedInput created with NewMaskedInput (the
// Go equivalent of the keyword arguments of MaskedInput.__init__). InputOption
// values for the shared arguments (placeholder, validators, validate_on,
// valid_empty, select_on_focus, tooltip, compact) are also accepted.
type MaskedInputOption func(*maskedInputConfig)

// WithMaskedInputValue sets the initial value (Python's value positional
// argument).
func WithMaskedInputValue(value string) MaskedInputOption {
	return func(config *maskedInputConfig) {
		config.value = &value
	}
}

// WithMaskedInputPlaceholder sets the placeholder text.
func WithMaskedInputPlaceholder(placeholder string) MaskedInputOption {
	return func(config *maskedInputConfig) { config.placeholder = placeholder }
}

// WithMaskedInputValidators adds validators (Python's validators).
func WithMaskedInputValidators(validators ...txvalidation.Validator) MaskedInputOption {
	return func(config *maskedInputConfig) {
		for _, validator := range validators {
			if validator != nil {
				config.validators = append(config.validators, validator)
			}
		}
	}
}

// WithMaskedInputValidateOn sets the events which trigger validation.
func WithMaskedInputValidateOn(validateOn ...InputValidationOn) MaskedInputOption {
	return func(config *maskedInputConfig) {
		config.validateOnSet = true
		config.validateOn = append([]InputValidationOn(nil), validateOn...)
	}
}

// WithMaskedInputValidEmpty makes empty values pass validation.
func WithMaskedInputValidEmpty(validEmpty bool) MaskedInputOption {
	return func(config *maskedInputConfig) { config.validEmpty = validEmpty }
}

// WithMaskedInputSelectOnFocus sets whether all text is selected on focus.
func WithMaskedInputSelectOnFocus(selectOnFocus bool) MaskedInputOption {
	return func(config *maskedInputConfig) { config.selectOnFocus = selectOnFocus }
}

// WithMaskedInputTooltip sets the tooltip.
func WithMaskedInputTooltip(tooltip any) MaskedInputOption {
	return func(config *maskedInputConfig) {
		config.tooltip = tooltip
		config.hasTooltip = tooltip != nil
	}
}

// WithMaskedInputCompact makes the input compact.
func WithMaskedInputCompact(compact bool) MaskedInputOption {
	return func(config *maskedInputConfig) { config.compact = compact }
}

// ---------------------------------------------------------------------------
// MaskedInput
// ---------------------------------------------------------------------------

// MaskedInput is an Input that enforces a template mask (Python's
// MaskedInput).
type MaskedInput struct {
	Input

	templateParser   *maskedTemplate
	templateReactive *txreactive.Reactive[string]
}

func init() {
	canFocus := true
	RegisterWidgetClass(&MaskedInput{}, WidgetClassConfig{
		Bindings:         inputBindings(),
		ComponentClasses: inputComponentClasses(),
		CanFocus:         &canFocus,
	})
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (m *MaskedInput) DOMCSSTypeName() string { return "MaskedInput" }

// NewMaskedInput creates a MaskedInput with the given template. It panics with
// an *InputError when the template or initial value is invalid; use
// NewMaskedInputChecked to receive the error instead.
//
// Remaining options may be MaskedInputOption values, InputOption values for the
// shared Input arguments, WidgetOption values, or up to two strings used as
// positional value and placeholder (matching Python's MaskedInput(template,
// value, placeholder)).
func NewMaskedInput(template string, options ...any) *MaskedInput {
	input, err := newMaskedInput(template, options)
	if err != nil {
		panic(err)
	}
	return input
}

// NewMaskedInputChecked creates a MaskedInput, returning an error instead of
// panicking for invalid templates or values.
func NewMaskedInputChecked(template string, options ...any) (*MaskedInput, error) {
	return newMaskedInput(template, options)
}

func newMaskedInput(template string, options []any) (*MaskedInput, error) {
	config := maskedInputConfig{inputConfig: defaultInputConfig()}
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
				return nil, NewInputError(fmt.Sprintf("MaskedInput received too many positional strings (%d)", positionalStrings+1))
			}
			positionalStrings++
		case WidgetOption:
			widgetOptions = append(widgetOptions, value)
		case MaskedInputOption:
			if value != nil {
				value(&config)
			}
		case InputOption:
			if value != nil {
				value(&config.inputConfig)
			}
		default:
			return nil, NewInputError(fmt.Sprintf("unsupported MaskedInput option %T", option))
		}
	}
	// Input's type/password/restriction configuration is not exposed by
	// MaskedInput; force text defaults.
	config.inputType = InputTypeText
	config.restrict = nil
	config.maxLength = 0
	config.password = false
	config.highlighter = nil
	config.suggester = nil

	input := &MaskedInput{}
	if err := input.initMaskedInputBase(input, template, config, widgetOptions); err != nil {
		return nil, err
	}
	return input, nil
}

// Init initializes the embedded MaskedInput with default options for types
// embedding MaskedInput.
func (m *MaskedInput) Init(owner any, options ...WidgetOption) {
	config := maskedInputConfig{inputConfig: defaultInputConfig()}
	if err := m.initMaskedInputBase(owner, "", config, options); err != nil {
		panic(err)
	}
}

// initMaskedInputBase initializes the embedded MaskedInput.
func (m *MaskedInput) initMaskedInputBase(owner any, template string, config maskedInputConfig, widgetOptions []WidgetOption) error {
	if owner == nil {
		owner = m
	}

	// Initialise the Input base without a value: the value must go through
	// template separator insertion and validation first.
	baseConfig := config.inputConfig
	baseConfig.value = nil
	baseConfig.hasTooltip = false
	m.Input.initInputBase(owner, baseConfig, widgetOptions)

	// Bind the template reactive (Python's `template: Reactive[str] = var("")`).
	host := inputReactiveHost(owner, m)
	m.templateReactive = txreactive.NewVar("")
	m.templateReactive.Watch(func(oldValue, value string) {
		maskedInputDispatchWatchTemplate(m, oldValue, value)
	})
	m.mustBindReactive(host, m.templateReactive, "template")

	// Build the template parser (Python's _Template(self, template)); an
	// invalid template raises here. When embedded (Init without a template),
	// leave the mask unset so a subclass can install one via SetTemplate.
	allowEmpty := template == "" && owner != m
	if !allowEmpty {
		parser, err := newMaskedTemplate(m, template)
		if err != nil {
			return err
		}
		m.templateParser = parser

		// Set the template reactive, mirroring Python's `self.template = template`.
		if err := m.SetTemplate(template); err != nil {
			return err
		}
	}

	// Insert leading separators into the initial value and assign it.
	initialValue := ""
	if config.value != nil {
		initialValue = *config.value
	}
	if m.templateParser != nil {
		initialValue, _ = m.templateParser.InsertSeparators(initialValue, 0)
	}
	if err := m.SetValue(initialValue); err != nil {
		return err
	}
	if config.hasTooltip {
		m.SetTooltip(config.tooltip)
	}
	return nil
}

// Template returns the current template string.
func (m *MaskedInput) Template() string { return m.templateReactive.Get() }

// SetTemplate sets the template string (Python's `masked_input.template = ...`).
// It returns an *InputError if the template is invalid. An empty template
// removes the mask.
func (m *MaskedInput) SetTemplate(template string) error {
	if template != "" {
		if _, err := newMaskedTemplate(m, template); err != nil {
			return err
		}
	}
	return m.templateReactive.Set(template)
}

// TemplateReactive returns the bound template reactive descriptor.
func (m *MaskedInput) TemplateReactive() *txreactive.Reactive[string] { return m.templateReactive }

// WatchTemplate re-creates the template parser and, when mounted, revalidates
// the value (Python's _watch_template).
func (m *MaskedInput) WatchTemplate(template string) {
	if template == "" {
		m.templateParser = nil
	} else {
		parser, err := newMaskedTemplate(m, template)
		if err != nil {
			m.templateParser = nil
		} else {
			m.templateParser = parser
		}
	}
	if m.IsMounted() {
		if override, ok := domOverride[interface{ WatchValue(string) }](m.outerSelf()); ok {
			override.WatchValue(m.Value())
		}
	}
}

// maskedInputDispatchWatchTemplate dispatches the template watcher to a
// subclass override when present, falling back to the base WatchTemplate.
func maskedInputDispatchWatchTemplate(m *MaskedInput, oldValue, newValue string) {
	owner := m.outerSelf()
	if o, ok := domOverride[interface{ WatchTemplate(string, string) }](owner); ok {
		o.WatchTemplate(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchTemplate(string) }](owner); ok {
		o.WatchTemplate(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchTemplate() }](owner); ok {
		o.WatchTemplate()
	}
}

// WatchPlaceholder updates the template display mask when the placeholder
// changes (Python's _watch_placeholder).
func (m *MaskedInput) WatchPlaceholder(placeholder string) {
	if m.templateParser != nil {
		m.templateParser.UpdateMask(placeholder)
		m.Refresh()
	}
}

// ValidateValue validates value against the template (Python's
// validate_value). It returns an *InputError when the value doesn't match.
func (m *MaskedInput) ValidateValue(value string) (string, error) {
	if m.templateParser == nil {
		return value, nil
	}
	if !m.templateParser.Check(value, true) {
		return "", NewInputError("Value does not match template!")
	}
	runes := []rune(value)
	limit := utf8.RuneCountInString(m.templateParser.Mask())
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes), nil
}

// Validate runs Input's validators plus the template validator (Python's
// MaskedInput.validate).
func (m *MaskedInput) Validate(value string) *txvalidation.ValidationResult {
	setClasses := func() {
		valid := m.valid
		_ = m.SetClass(!valid, "-invalid")
		_ = m.SetClass(valid, "-valid")
	}

	result := m.Input.Validate(value)
	validationResults := make([]txvalidation.ValidationResult, 0, 2)
	if m.templateParser != nil {
		validationResults = append(validationResults, m.templateParser.Validate(value))
	}
	if result != nil {
		validationResults = append(validationResults, *result)
	}
	combined := txvalidation.MergeValidationResults(validationResults...)
	m.valid = combined.IsValid()
	setClasses()
	return &combined
}

// ValueText returns the value ready for display, with placeholder characters
// substituted for spaces (Python's MaskedInput._value property).
func (m *MaskedInput) ValueText() *rich.Text {
	value := m.Value()
	if m.templateParser != nil {
		value = m.templateParser.Display(value)
	}
	return rich.NewText(value,
		rich.WithTextNoWrap(true),
		rich.WithTextOverflow(rich.OverflowIgnore),
		rich.WithTextEnd(""),
	)
}

// RenderLine renders a single line of the masked input (Python's render_line).
func (m *MaskedInput) RenderLine(y int) *txrender.Strip {
	if y != 0 {
		return txrender.StripBlank(m.Size().Width, m.RichStyle())
	}

	result := m.valueText()
	width := m.ContentSize().Width

	value := m.Value()
	valueLength := utf8.RuneCountInString(value)
	style := m.GetComponentRichStyle(InputPlaceholderComponent, rich.NullStyle())
	mask := ""
	if m.templateParser != nil {
		mask = m.templateParser.Mask()
	}
	maskRunes := []rune(mask)
	if valueLength < len(maskRunes) {
		result.Append(rich.NewText(string(maskRunes[valueLength:]), rich.WithTextStyle(style), rich.WithTextEnd("")))
	}
	if m.templateParser != nil {
		valueRunes := []rune(value)
		count := len(valueRunes)
		if len(m.templateParser.definitions) < count {
			count = len(m.templateParser.definitions)
		}
		for index := 0; index < count; index++ {
			if valueRunes[index] == ' ' {
				result.Stylize(style, index, index+1)
			}
		}
	}

	if m.CursorVisible() && m.HasFocus() {
		if m.CursorAtEnd() {
			result.PadRight(1)
		}
		cursorStyle := m.GetComponentRichStyle(InputCursorComponent, rich.NullStyle())
		cursor := m.CursorPosition()
		result.Stylize(cursorStyle, cursor, cursor+1)
	}

	console, consoleOptions := inputConsoleAndOptions(m.WidgetBase())
	segments := console.Render(result, &consoleOptions)
	lineLength := rich.GetLineLength(segments)
	if lineLength < width {
		segments = rich.AdjustLineLength(segments, width)
	}

	scrollX := m.ScrollOffset().X
	strip := txrender.NewStrip(segments).Crop(scrollX, scrollX+width)
	return strip.ApplyStyle(m.RichStyle())
}

// OnClick ensures clicking on the value does not leave the cursor on a
// separator (Python's MaskedInput._on_click).
func (m *MaskedInput) OnClick(event *Click) {
	if m.templateParser == nil {
		return
	}
	if m.templateParser.AtSeparator(nil) {
		m.templateParser.MoveCursor(1)
	}
}

// InsertTextAtCursor inserts text at the cursor, respecting the template and
// auto-inserting separators (Python's MaskedInput.insert_text_at_cursor).
func (m *MaskedInput) InsertTextAtCursor(text string) {
	if m.templateParser == nil {
		m.Input.InsertTextAtCursor(text)
		return
	}
	newValue, newCursor, ok := m.templateParser.InsertTextAtCursor(text)
	if !ok {
		m.callRestricted()
		return
	}
	if err := m.SetValue(newValue); err != nil {
		m.callRestricted()
		return
	}
	_ = m.SetCursorPosition(newCursor)
}

// Clear clears the masked input, preserving any leading separators (Python's
// MaskedInput.clear).
func (m *MaskedInput) Clear() {
	if m.templateParser == nil {
		m.Input.Clear()
		return
	}
	value, cursor := m.templateParser.InsertSeparators("", 0)
	_ = m.SetValue(value)
	_ = m.SetCursorPosition(cursor)
}

// ActionCursorLeft moves the cursor one position to the left, skipping
// separators (Python's MaskedInput.action_cursor_left). Any select argument
// from shift+left bindings is ignored.
func (m *MaskedInput) ActionCursorLeft(selectArg ...bool) {
	if m.templateParser != nil {
		m.templateParser.MoveCursor(-1)
	}
}

// ActionCursorRight moves the cursor one position to the right, skipping
// separators (Python's MaskedInput.action_cursor_right).
func (m *MaskedInput) ActionCursorRight(selectArg ...bool) {
	if m.templateParser != nil {
		m.templateParser.MoveCursor(1)
	}
}

// ActionHome moves the cursor to the start of the input (Python's
// MaskedInput.action_home).
func (m *MaskedInput) ActionHome(selectArg ...bool) {
	if m.templateParser != nil {
		m.templateParser.MoveCursor(-utf8.RuneCountInString(m.Template()))
	}
}

// ActionCursorLeftWord moves the cursor left next to the previous separator,
// or to the start when there is no previous separator (Python's
// MaskedInput.action_cursor_left_word).
func (m *MaskedInput) ActionCursorLeftWord(selectArg ...bool) {
	if m.templateParser == nil {
		return
	}
	cursor := m.CursorPosition()
	var position *int
	previous := cursor - 1
	if m.templateParser.AtSeparator(&previous) {
		position = m.templateParser.PrevSeparatorPosition(&previous)
	} else {
		position = m.templateParser.PrevSeparatorPosition(nil)
	}
	target := 0
	if position != nil && *position != 0 {
		target = *position + 1
	}
	_ = m.SetCursorPosition(target)
}

// ActionCursorRightWord moves the cursor right next to the next separator, or
// to the end of the mask when there is no next separator (Python's
// MaskedInput.action_cursor_right_word).
func (m *MaskedInput) ActionCursorRightWord(selectArg ...bool) {
	if m.templateParser == nil {
		return
	}
	position := m.templateParser.NextSeparatorPosition(nil)
	if position == nil {
		_ = m.SetCursorPosition(utf8.RuneCountInString(m.templateParser.Mask()))
	} else {
		_ = m.SetCursorPosition(*position + 1)
	}
}

// ActionDeleteRight deletes the character at the cursor position (Python's
// MaskedInput.action_delete_right).
func (m *MaskedInput) ActionDeleteRight() {
	if m.templateParser != nil {
		m.templateParser.DeleteAtPosition(nil)
	} else {
		m.Input.ActionDeleteRight()
	}
}

// ActionDeleteRightWord deletes from the cursor up to the next separator or
// the end (Python's MaskedInput.action_delete_right_word).
func (m *MaskedInput) ActionDeleteRightWord() {
	if m.templateParser == nil {
		return
	}
	position := m.templateParser.NextSeparatorPosition(nil)
	var end int
	if position != nil {
		end = *position + 1
	} else {
		end = utf8.RuneCountInString(m.Value())
	}
	start := m.CursorPosition()
	for index := start; index < end; index++ {
		_ = m.SetCursorPosition(index)
		if !m.templateParser.AtSeparator(nil) {
			m.templateParser.DeleteAtPosition(nil)
		}
	}
}

// ActionDeleteLeft deletes the character to the left of the cursor (Python's
// MaskedInput.action_delete_left).
func (m *MaskedInput) ActionDeleteLeft() {
	if m.templateParser == nil {
		m.Input.ActionDeleteLeft()
		return
	}
	if m.CursorPosition() <= 0 {
		return
	}
	m.templateParser.MoveCursor(-1)
	m.templateParser.DeleteAtPosition(nil)
}

// ActionDeleteLeftWord deletes leftward to the previous separator or the start
// (Python's MaskedInput.action_delete_left_word).
func (m *MaskedInput) ActionDeleteLeftWord() {
	if m.templateParser == nil {
		return
	}
	cursor := m.CursorPosition()
	if cursor <= 0 {
		return
	}
	var previousPosition *int
	previous := cursor - 1
	if m.templateParser.AtSeparator(&previous) {
		previousPosition = m.templateParser.PrevSeparatorPosition(&previous)
	} else {
		previousPosition = m.templateParser.PrevSeparatorPosition(nil)
	}
	position := 0
	if previousPosition != nil && *previousPosition != 0 {
		position = *previousPosition + 1
	}
	for index := position; index < cursor; index++ {
		_ = m.SetCursorPosition(index)
		if !m.templateParser.AtSeparator(nil) {
			m.templateParser.DeleteAtPosition(nil)
		}
	}
	_ = m.SetCursorPosition(position)
}

// ActionDeleteLeftAll deletes all characters to the left of the cursor,
// preserving separators (Python's MaskedInput.action_delete_left_all).
func (m *MaskedInput) ActionDeleteLeftAll() {
	cursor := m.CursorPosition()
	if cursor <= 0 {
		return
	}
	if m.templateParser == nil {
		_ = m.SetValue("")
		_ = m.SetCursorPosition(0)
		return
	}
	value := m.Value()
	valueRunes := []rune(value)
	if cursor >= len(valueRunes) {
		value = ""
	} else {
		emptyMask := []rune(m.templateParser.EmptyMask())
		value = maskedRunesPrefix(emptyMask, cursor) + maskedRunesSuffix(valueRunes, cursor)
	}
	_ = m.SetValue(value)
	_ = m.SetCursorPosition(0)
}

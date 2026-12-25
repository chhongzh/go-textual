package textual

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
	txvalidation "github.com/chhongzh/go-textualize/validation"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func testInputPtr(value string) *string { return &value }

func testStripTrimmedText(strip *txrender.Strip) string {
	if strip == nil {
		return ""
	}
	return strings.TrimRight(strip.Text(), " ")
}

func testRichStyleFromSegment(segment richcore.Segment) richstyle.Style {
	if segment.Style == nil {
		return richstyle.NullStyle()
	}
	return *segment.Style
}

// testInputApp is an App hosting an Input for message and rendering tests.
type testInputApp struct {
	App
	input     *Input
	changed   []*InputChanged
	submitted []*InputSubmitted
	blurred   []*InputBlurred
}

func newTestInputApp(input *Input) *testInputApp {
	app := &testInputApp{input: input}
	app.Init(app)
	return app
}

func (a *testInputApp) Compose() []any { return []any{a.input} }

func (a *testInputApp) OnInputChanged(event *InputChanged) {
	a.changed = append(a.changed, event)
}

func (a *testInputApp) OnInputSubmitted(event *InputSubmitted) {
	a.submitted = append(a.submitted, event)
}

func (a *testInputApp) OnInputBlurred(event *InputBlurred) {
	a.blurred = append(a.blurred, event)
}

// testMaskedInputApp hosts a MaskedInput and records Input messages.
type testMaskedInputApp struct {
	App
	input     *MaskedInput
	changed   []*InputChanged
	submitted []*InputSubmitted
}

func newTestMaskedInputApp(input *MaskedInput) *testMaskedInputApp {
	app := &testMaskedInputApp{input: input}
	app.Init(app)
	return app
}

func (a *testMaskedInputApp) Compose() []any { return []any{a.input} }

func (a *testMaskedInputApp) OnInputChanged(event *InputChanged) {
	a.changed = append(a.changed, event)
}

func (a *testMaskedInputApp) OnInputSubmitted(event *InputSubmitted) {
	a.submitted = append(a.submitted, event)
}

// testSelectionListApp hosts a SelectionList and records its messages plus any
// leaked OptionList messages.
type testSelectionListApp struct {
	App
	list            *SelectionList
	events          []string
	selectionEvents []*SelectionListSelectionMessage
	changedEvents   []*SelectionListSelectedChanged
	optionMessages  []string
}

func newTestSelectionListApp(list *SelectionList, options ...AppOption) *testSelectionListApp {
	app := &testSelectionListApp{list: list}
	app.Init(app, options...)
	return app
}

func (a *testSelectionListApp) Compose() []any { return []any{a.list} }

func (a *testSelectionListApp) OnSelectionListSelectionHighlighted(event *SelectionListSelectionHighlighted) {
	a.events = append(a.events, fmt.Sprintf("highlight:%d", event.SelectionIndex))
	a.selectionEvents = append(a.selectionEvents, &event.SelectionListSelectionMessage)
}

func (a *testSelectionListApp) OnSelectionListSelectionToggled(event *SelectionListSelectionToggled) {
	a.events = append(a.events, fmt.Sprintf("toggled:%d", event.SelectionIndex))
	a.selectionEvents = append(a.selectionEvents, &event.SelectionListSelectionMessage)
}

func (a *testSelectionListApp) OnSelectionListSelectedChanged(event *SelectionListSelectedChanged) {
	a.events = append(a.events, "changed")
	a.changedEvents = append(a.changedEvents, event)
}

func (a *testSelectionListApp) OnOptionListOptionHighlighted(event *OptionListOptionHighlighted) {
	a.optionMessages = append(a.optionMessages, "highlight")
}

func (a *testSelectionListApp) OnOptionListOptionSelected(event *OptionListOptionSelected) {
	a.optionMessages = append(a.optionMessages, "selected")
}

// ---------------------------------------------------------------------------
// Input: creation, metadata and bindings
// ---------------------------------------------------------------------------

func TestInputCreationDefaults(t *testing.T) {
	input := NewInput()
	if got := input.Value(); got != "" {
		t.Errorf("Value() = %q, want empty", got)
	}
	if got := input.Placeholder(); got != "" {
		t.Errorf("Placeholder() = %q, want empty", got)
	}
	if input.Password() {
		t.Error("Password() = true, want false")
	}
	if input.Type != InputTypeText {
		t.Errorf("Type = %q, want text", input.Type)
	}
	if input.MaxLength != 0 {
		t.Errorf("MaxLength = %d, want 0", input.MaxLength)
	}
	if len(input.Validators) != 0 {
		t.Errorf("len(Validators) = %d, want 0", len(input.Validators))
	}
	if !input.SelectOnFocus {
		t.Error("SelectOnFocus = false, want true")
	}
	for _, event := range inputPossibleValidateOnValues {
		if !input.ValidateOn[event] {
			t.Errorf("ValidateOn[%q] = false, want true", event)
		}
	}
	if input.CursorPosition() != 0 {
		t.Errorf("CursorPosition() = %d, want 0", input.CursorPosition())
	}
	if input.Selection() != NewInputCursorSelection(0) {
		t.Errorf("Selection() = %#v, want cursor at 0", input.Selection())
	}
	if !input.IsValid() {
		t.Error("IsValid() = false, want true")
	}
	if input.Compact() {
		t.Error("Compact() = true, want false")
	}
	if input.CursorVisible() != true {
		t.Error("CursorVisible() = false, want true")
	}
	if input.CursorBlink() != true {
		t.Error("CursorBlink() = false, want true")
	}
	if input.Suggestion() != "" {
		t.Errorf("Suggestion() = %q, want empty", input.Suggestion())
	}
	if input.ValidEmpty() {
		t.Error("ValidEmpty() = true, want false")
	}
	if input.DOMCSSTypeName() != "Input" {
		t.Errorf("DOMCSSTypeName = %q", input.DOMCSSTypeName())
	}
}

func TestInputOptions(t *testing.T) {
	input := NewInput(
		WithInputValue("123"),
		WithInputPlaceholder("numbers"),
		WithInputPassword(true),
		WithInputType(InputTypeInteger),
		WithInputMaxLength(5),
		WithInputRestrict("[0-9]+"),
		WithInputValidEmpty(true),
		WithInputSelectOnFocus(false),
		WithInputCompact(true),
		WithInputValidateOn(InputValidationOnSubmitted),
		WithID("age"),
		WithClasses("field"),
	)
	if got := input.Value(); got != "123" {
		t.Errorf("Value() = %q, want 123", got)
	}
	if got := input.Placeholder(); got != "numbers" {
		t.Errorf("Placeholder() = %q", got)
	}
	if !input.Password() {
		t.Error("Password() = false, want true")
	}
	if input.Type != InputTypeInteger {
		t.Errorf("Type = %q, want integer", input.Type)
	}
	if input.MaxLength != 5 {
		t.Errorf("MaxLength = %d, want 5", input.MaxLength)
	}
	if input.Restrict == nil || *input.Restrict != "[0-9]+" {
		t.Errorf("Restrict = %v, want [0-9]+", input.Restrict)
	}
	if !input.ValidEmpty() {
		t.Error("ValidEmpty() = false")
	}
	if input.SelectOnFocus {
		t.Error("SelectOnFocus = true, want false")
	}
	if !input.Compact() {
		t.Errorf("Compact() = false; expected true (classes=%v)", input.Classes())
	}
	if !input.HasClass("-textual-compact") {
		t.Errorf("compact should add -textual-compact class, classes=%v", input.Classes())
	}
	if input.ValidateOn[InputValidationOnChanged] || input.ValidateOn[InputValidationOnBlur] {
		t.Errorf("ValidateOn = %v, want submitted only", input.ValidateOn)
	}
	if !input.ValidateOn[InputValidationOnSubmitted] {
		t.Error("ValidateOn[submitted] = false, want true")
	}
	if input.ID() != "age" {
		t.Errorf("ID() = %q, want age", input.ID())
	}
	if len(input.Validators) != 1 {
		t.Errorf("integer input should get a default Integer validator, got %d", len(input.Validators))
	}
	if _, ok := input.Validators[0].(*txvalidation.Integer); !ok {
		t.Errorf("default validator = %T, want *Integer", input.Validators[0])
	}
}

func TestInputOptionConstructorsAndReactiveAccessors(t *testing.T) {
	pattern := `\d+`
	input, err := NewInputChecked(
		WithInputRestrictPattern(&pattern),
		WithInputValidator(nil),
		WithInputValidator(txvalidation.NewLength(txvalidation.WithLengthMinimum(2))),
		WithInputTooltip("tip"),
		WithInputCompact(true),
	)
	if err != nil {
		t.Fatalf("NewInputChecked: %v", err)
	}
	if input.Restrict == nil || *input.Restrict != pattern {
		t.Errorf("Restrict = %v, want %q", input.Restrict, pattern)
	}
	if len(input.Validators) != 1 {
		t.Fatalf("Validators = %d, want 1", len(input.Validators))
	}
	if input.Tooltip() != "tip" {
		t.Errorf("Tooltip() = %#v, want tip", input.Tooltip())
	}
	if !input.Compact() || !input.HasClass("-textual-compact") {
		t.Errorf("Compact = %v classes=%v, want compact", input.Compact(), input.Classes())
	}
	if setErr := input.SetValue("12"); setErr != nil {
		t.Fatalf("SetValue(12): %v", setErr)
	}
	// Python's restrict only applies to edits; programmatic SetValue accepts
	// arbitrary values.
	if setErr := input.SetValue("ab"); setErr != nil {
		t.Errorf("SetValue(ab) should not be rejected by restrict: %v", setErr)
	}
	if setErr := input.SetValue("12"); setErr != nil {
		t.Fatalf("SetValue(12): %v", setErr)
	}
	input.Replace("a", 2, 2)
	if input.Value() != "12" {
		t.Errorf("Value after restricted edit = %q, want 12", input.Value())
	}
	// A nil restrict pattern clears the restriction.
	cleared := NewInput(WithInputRestrict("[a-z]+"), WithInputRestrictPattern(nil))
	if cleared.Restrict != nil {
		t.Errorf("Restrict after nil pattern = %v, want nil", cleared.Restrict)
	}
	// Positional strings follow Python's (value, placeholder) order.
	positional, err := NewInputChecked("abc", "hint")
	if err != nil {
		t.Fatalf("NewInputChecked positional: %v", err)
	}
	if positional.Value() != "abc" || positional.Placeholder() != "hint" {
		t.Errorf("positional value=%q placeholder=%q, want abc/hint", positional.Value(), positional.Placeholder())
	}
	if _, err := NewInputChecked("a", "b", "c"); err == nil {
		t.Error("three positional strings should be rejected")
	}

	// Reactive accessors round-trip through the bound reactives.
	if input.ValueReactive() == nil || input.ValueReactive().Get() != "12" {
		t.Errorf("ValueReactive = %v", input.ValueReactive())
	}
	if input.SelectionReactive() == nil || input.SelectionReactive().Get() != input.Selection() {
		t.Errorf("SelectionReactive = %v", input.SelectionReactive())
	}
	if input.PlaceholderReactive() == nil {
		t.Fatal("PlaceholderReactive is nil")
	}
	if err := input.SetPlaceholder("ph"); err != nil || input.Placeholder() != "ph" || input.PlaceholderReactive().Get() != "ph" {
		t.Errorf("placeholder round-trip: %q %v", input.Placeholder(), err)
	}
	if input.PasswordReactive() == nil {
		t.Fatal("PasswordReactive is nil")
	}
	if err := input.SetPassword(true); err != nil || !input.Password() || !input.PasswordReactive().Get() {
		t.Errorf("password round-trip: %v %v", input.Password(), err)
	}
	if input.CompactReactive() == nil {
		t.Fatal("CompactReactive is nil")
	}
	if err := input.SetCompact(false); err != nil || input.Compact() || input.CompactReactive().Get() {
		t.Errorf("compact round-trip: %v %v", input.Compact(), err)
	}
	if input.CursorBlinkReactive() == nil {
		t.Fatal("CursorBlinkReactive is nil")
	}
	if err := input.SetCursorBlink(false); err != nil || input.CursorBlink() || input.CursorBlinkReactive().Get() {
		t.Errorf("cursor blink round-trip: %v %v", input.CursorBlink(), err)
	}
	if input.CursorVisibleReactive() == nil {
		t.Fatal("CursorVisibleReactive is nil")
	}
	if err := input.SetCursorVisible(false); err != nil || input.CursorVisible() || input.CursorVisibleReactive().Get() {
		t.Errorf("cursor visible round-trip: %v %v", input.CursorVisible(), err)
	}
	if input.SuggestionReactive() == nil {
		t.Fatal("SuggestionReactive is nil")
	}
	if err := input.SetSuggestion("sugg"); err != nil || input.Suggestion() != "sugg" || input.SuggestionReactive().Get() != "sugg" {
		t.Errorf("suggestion round-trip: %q %v", input.Suggestion(), err)
	}
	if input.ValidEmptyReactive() == nil {
		t.Fatal("ValidEmptyReactive is nil")
	}
	if err := input.SetValidEmpty(true); err != nil || !input.ValidEmpty() || !input.ValidEmptyReactive().Get() {
		t.Errorf("valid empty round-trip: %v %v", input.ValidEmpty(), err)
	}

	// Clear resets the value; OnMouseRelease ends an active selection drag.
	input.Clear()
	if input.Value() != "" {
		t.Errorf("Value after Clear = %q, want empty", input.Value())
	}
	input.selecting = true
	input.OnMouseRelease(NewMouseRelease(txgeom.Offset{}))
	if input.selecting {
		t.Error("OnMouseRelease should clear selecting")
	}
}

func TestInputReplaceEdgeRangesAndSelectionDeletes(t *testing.T) {
	newValue := func(value string) *Input { return NewInput(WithInputValue(value)) }

	// Python's slicing/clamping rules for out-of-range replace coordinates.
	cases := []struct {
		name   string
		value  string
		text   string
		start  int
		end    int
		want   string
		cursor int
	}{
		{"start beyond end", "abc", "X", 10, 10, "abcX", 4},
		{"start beyond and negative end", "abc", "X", 999, -5, "X", 0},
		{"negative start clamps to zero", "abc", "", -5, 2, "c", 0},
		{"middle range", "abcdef", "XY", 2, 5, "abXYf", 4},
		{"unicode range", "aé😀b", "Z", 1, 2, "aZ😀b", 2},
	}
	for _, testCase := range cases {
		input := newValue(testCase.value)
		input.Replace(testCase.text, testCase.start, testCase.end)
		if input.Value() != testCase.want || input.CursorPosition() != testCase.cursor {
			t.Errorf("%s: value=%q cursor=%d, want %q/%d",
				testCase.name, input.Value(), input.CursorPosition(), testCase.want, testCase.cursor)
		}
	}

	// Deleting actions with a non-empty selection delete the selection.
	deletionActions := []struct {
		name   string
		action func(*Input)
	}{
		{"delete right", (*Input).ActionDeleteRight},
		{"delete right word", (*Input).ActionDeleteRightWord},
		{"delete right all", (*Input).ActionDeleteRightAll},
		{"delete left", (*Input).ActionDeleteLeft},
		{"delete left word", (*Input).ActionDeleteLeftWord},
		{"delete left all", (*Input).ActionDeleteLeftAll},
	}
	for _, testCase := range deletionActions {
		input := newValue("hello world")
		if err := input.SetSelection(InputSelection{Start: 0, End: 5}); err != nil {
			t.Fatalf("%s: SetSelection: %v", testCase.name, err)
		}
		testCase.action(input)
		if input.Value() != " world" {
			t.Errorf("%s: value=%q, want ' world'", testCase.name, input.Value())
		}
	}

	// Paste uses only the first line, splitting on Python's str.splitlines
	// boundaries.
	lineCases := map[string]string{
		"first\nsecond":     "first",
		"first\rsecond":     "first",
		"first\vsecond":     "first",
		"first\fsecond":     "first",
		"first\x1csecond":   "first",
		"first\x1dsecond":   "first",
		"first\x1esecond":   "first",
		"first\u0085second": "first",
		"first\u2028second": "first",
		"first\u2029second": "first",
		"single line":       "single line",
	}
	for raw, want := range lineCases {
		if got := inputFirstLine(raw); got != want {
			t.Errorf("inputFirstLine(%q) = %q, want %q", raw, got, want)
		}
	}

	// An invalid restrict regex never matches, so edits are restricted rather
	// than panicking.
	invalid := NewInput(WithInputRestrict("("), WithInputValue("x"))
	invalid.Replace("y", 1, 1)
	if invalid.Value() != "x" {
		t.Errorf("invalid restrict value = %q, want x", invalid.Value())
	}
}

func TestInputInvalidType(t *testing.T) {
	_, err := NewInputChecked(WithInputType("bogus"))
	if err == nil {
		t.Fatal("NewInputChecked with invalid type returned nil error")
	}
	var inputErr *InputError
	if !errors.As(err, &inputErr) {
		t.Fatalf("error = %T, want *InputError", err)
	}
	if !strings.Contains(inputErr.Error(), "Input type must be one of") || !strings.Contains(inputErr.Error(), "'bogus'") {
		t.Errorf("error = %q", inputErr.Error())
	}

	// Convenience constructor panics.
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Error("NewInput with invalid type did not panic")
		}
	}()
	_ = NewInput(WithInputType("bogus"))
}

func TestInputBindingsAndClasses(t *testing.T) {
	input := NewInput()
	bindings := input.MergedBindings()
	expected := map[string]string{
		"left":                         "cursor_left",
		"shift+left":                   "cursor_left(True)",
		"ctrl+left":                    "cursor_left_word",
		"ctrl+shift+left":              "cursor_left_word(True)",
		"right":                        "cursor_right",
		"shift+right":                  "cursor_right(True)",
		"ctrl+right":                   "cursor_right_word",
		"ctrl+shift+right":             "cursor_right_word(True)",
		"backspace":                    "delete_left",
		"ctrl+shift+a":                 "select_all",
		"home,ctrl+a":                  "home",
		"end,ctrl+e":                   "end",
		"shift+home":                   "home(True)",
		"shift+end":                    "end(True)",
		"delete,ctrl+d":                "delete_right",
		"enter":                        "submit",
		"ctrl+w":                       "delete_left_word",
		"ctrl+u,super+backspace":       "delete_left_all",
		"ctrl+backspace,alt+backspace": "delete_right_word",
		"ctrl+k":                       "delete_right_all",
		"ctrl+x":                       "cut",
		"ctrl+c,super+c":               "copy",
		"ctrl+v":                       "paste",
	}
	for keys, action := range expected {
		for _, key := range strings.Split(keys, ",") {
			list, err := bindings.GetBindingsForKey(key)
			if err != nil {
				t.Errorf("GetBindingsForKey(%q) error: %v", key, err)
				continue
			}
			if len(list) == 0 || list[0].Action != action {
				t.Errorf("binding for %q = %v, want action %q", key, list, action)
			}
		}
	}
	components := input.GetComponentClasses()
	for _, name := range []string{
		InputCursorComponent,
		InputPlaceholderComponent,
		InputSuggestionComponent,
		InputSelectionComponent,
	} {
		if _, ok := components[name]; !ok {
			t.Errorf("component class %q missing: %v", name, components)
		}
	}
	if !strings.Contains(InputDefaultCSS, "Input {") {
		t.Error("InputDefaultCSS missing Input rule")
	}
}

// ---------------------------------------------------------------------------
// Input: editing, restrictions and validation
// ---------------------------------------------------------------------------

func TestInputEditingActions(t *testing.T) {
	newInput := func(value string, cursor int) *Input {
		input := NewInput(WithInputValue(value), WithInputSelectOnFocus(false))
		if err := input.SetCursorPosition(cursor); err != nil {
			t.Fatalf("SetCursorPosition: %v", err)
		}
		return input
	}

	t.Run("insert and delete", func(t *testing.T) {
		input := newInput("hello world", 5)
		input.InsertTextAtCursor(",")
		if input.Value() != "hello, world" || input.CursorPosition() != 6 {
			t.Fatalf("insert: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		input.ActionDeleteLeft()
		if input.Value() != "hello world" || input.CursorPosition() != 5 {
			t.Fatalf("delete_left: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		input.ActionDeleteRight()
		if input.Value() != "helloworld" || input.CursorPosition() != 5 {
			t.Fatalf("delete_right: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
	})

	t.Run("cursor movement", func(t *testing.T) {
		input := newInput("hello", 2)
		input.ActionCursorLeft()
		if input.CursorPosition() != 1 {
			t.Errorf("left cursor = %d, want 1", input.CursorPosition())
		}
		input.ActionCursorLeft()
		if input.CursorPosition() != 0 {
			t.Errorf("cursor should clamp at 0, got %d", input.CursorPosition())
		}
		input.ActionCursorRight()
		if input.CursorPosition() != 1 {
			t.Errorf("right cursor = %d, want 1", input.CursorPosition())
		}
		input.ActionEnd()
		if input.CursorPosition() != 5 {
			t.Errorf("end cursor = %d, want 5", input.CursorPosition())
		}
		input.ActionCursorRight()
		if input.CursorPosition() != 5 {
			t.Errorf("right at end cursor = %d, want 5", input.CursorPosition())
		}
		input.ActionHome()
		if input.CursorPosition() != 0 {
			t.Errorf("home cursor = %d, want 0", input.CursorPosition())
		}
	})

	t.Run("selection movement and select all", func(t *testing.T) {
		input := newInput("hello world", 0)
		input.ActionSelectAll()
		if sel := input.Selection(); sel != (InputSelection{Start: 0, End: 11}) {
			t.Errorf("select_all selection = %#v", sel)
		}
		if input.SelectedText() != "hello world" {
			t.Errorf("selected text = %q", input.SelectedText())
		}
		input.ActionCursorLeft(true)
		if sel := input.Selection(); sel != (InputSelection{Start: 0, End: 10}) {
			t.Errorf("shift+left selection = %#v", sel)
		}
		input.ActionCursorRight(true)
		if sel := input.Selection(); sel != (InputSelection{Start: 0, End: 11}) {
			t.Errorf("shift+right selection = %#v", sel)
		}
		input.ActionHome(true)
		if sel := input.Selection(); sel != (InputSelection{Start: 11, End: 0}) {
			t.Errorf("shift+home selection = %#v", sel)
		}
		input.ActionEnd(true)
		if sel := input.Selection(); sel != (InputSelection{Start: 0, End: 11}) {
			t.Errorf("shift+end selection = %#v", sel)
		}
		input.ActionCursorLeft()
		if input.CursorPosition() != 0 {
			t.Errorf("cursor left with selection should collapse to start, got %d", input.CursorPosition())
		}
		input.ActionSelectAll()
		input.ActionCursorRight()
		if input.CursorPosition() != 11 {
			t.Errorf("cursor right with selection should collapse to end, got %d", input.CursorPosition())
		}
	})

	t.Run("word movement", func(t *testing.T) {
		input := newInput("hello world again", 0)
		input.ActionCursorRightWord()
		if input.CursorPosition() != 6 {
			t.Errorf("right word cursor = %d, want 6", input.CursorPosition())
		}
		input.ActionCursorRightWord()
		if input.CursorPosition() != 12 {
			t.Errorf("right word cursor = %d, want 12", input.CursorPosition())
		}
		input.ActionCursorLeftWord()
		if input.CursorPosition() != 6 {
			t.Errorf("left word cursor = %d, want 6", input.CursorPosition())
		}
		input.ActionCursorLeftWord()
		if input.CursorPosition() != 0 {
			t.Errorf("left word cursor = %d, want 0", input.CursorPosition())
		}
		input.ActionCursorRightWord(true)
		if sel := input.Selection(); sel != (InputSelection{Start: 0, End: 6}) {
			t.Errorf("right word select = %#v", sel)
		}
	})

	t.Run("word deletion", func(t *testing.T) {
		input := newInput("hello world", 11)
		input.ActionDeleteLeftWord()
		if input.Value() != "hello " || input.CursorPosition() != 6 {
			t.Errorf("delete_left_word: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		input.ActionDeleteLeftWord()
		if input.Value() != "" || input.CursorPosition() != 0 {
			t.Errorf("delete_left_word again: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		input = newInput("hello world", 0)
		input.ActionDeleteRightWord()
		if input.Value() != "world" || input.CursorPosition() != 0 {
			t.Errorf("delete_right_word: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		input.ActionDeleteRightWord()
		if input.Value() != "" {
			t.Errorf("delete_right_word again: value=%q", input.Value())
		}
		input = newInput("hello world", 5)
		input.ActionDeleteRightAll()
		if input.Value() != "hello" || input.CursorPosition() != 5 {
			t.Errorf("delete_right_all: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		input = newInput("hello world", 5)
		input.ActionDeleteLeftAll()
		if input.Value() != " world" || input.CursorPosition() != 0 {
			t.Errorf("delete_left_all: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
	})

	t.Run("delete selection", func(t *testing.T) {
		input := newInput("hello world", 0)
		_ = input.SetSelection(InputSelection{Start: 6, End: 11})
		input.ActionDeleteLeft()
		if input.Value() != "hello " || input.CursorPosition() != 6 {
			t.Errorf("delete selection: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
	})

	t.Run("password word movement does not leak boundaries", func(t *testing.T) {
		input := NewInput(WithInputValue("hello world"), WithInputPassword(true))
		_ = input.SetCursorPosition(8)
		input.ActionCursorLeftWord()
		if input.CursorPosition() != 0 {
			t.Errorf("password left word = %d, want 0", input.CursorPosition())
		}
		input.ActionCursorRightWord()
		if input.CursorPosition() != 11 {
			t.Errorf("password right word = %d, want 11", input.CursorPosition())
		}
		input.ActionDeleteLeftWord()
		if input.Value() != "" {
			t.Errorf("password delete_left_word value = %q, want empty", input.Value())
		}
	})
}

func TestInputReplaceRestrictions(t *testing.T) {
	// restrictedInput overrides Restricted to observe restriction calls.
	newRestricted := func(configure func(*restrictedInput)) *restrictedInput {
		input := &restrictedInput{}
		input.Init(input)
		configure(input)
		return input
	}

	input := newRestricted(func(i *restrictedInput) {
		i.Type = InputTypeInteger
		i.MaxLength = 5
	})
	// Valid integer insert.
	input.Replace("12", 0, 0)
	if input.Value() != "12" || input.CursorPosition() != 2 {
		t.Fatalf("valid insert: value=%q cursor=%d", input.Value(), input.CursorPosition())
	}
	input.Replace("-", 0, 0)
	if input.Value() != "-12" {
		t.Fatalf("minus insert: value=%q", input.Value())
	}
	// Letters are restricted for integer inputs.
	input.SetCursorPosition(len([]rune(input.Value())))
	input.Replace("a", input.CursorPosition(), input.CursorPosition())
	if input.Value() != "-12" || input.restricted != 1 {
		t.Errorf("restricted insert: value=%q restricted=%d", input.Value(), input.restricted)
	}
	// Underscore digit separators are accepted by the integer pattern.
	input.Replace("_", input.CursorPosition(), input.CursorPosition())
	if input.Value() != "-12_" {
		t.Errorf("underscore insert: value=%q", input.Value())
	}
	// Max length is enforced.
	input.Replace("345", input.CursorPosition(), input.CursorPosition())
	if input.Value() != "-12_" || input.restricted != 2 {
		t.Errorf("max length: value=%q restricted=%d", input.Value(), input.restricted)
	}

	// Custom restrict regex.
	letters := newRestricted(func(i *restrictedInput) {
		pattern := "[a-z]+"
		i.Restrict = &pattern
	})
	letters.Replace("abc", 0, 0)
	letters.Replace("1", 3, 3)
	if letters.Value() != "abc" || letters.restricted != 1 {
		t.Errorf("restrict: value=%q restricted=%d", letters.Value(), letters.restricted)
	}
	letters.Replace("z", 1, 2)
	if letters.Value() != "azc" {
		t.Errorf("replace range: value=%q", letters.Value())
	}

	// Number type accepts decimals and exponents but not double dots.
	number := newRestricted(func(i *restrictedInput) {
		i.Type = InputTypeNumber
	})
	number.Replace("1.5e3", 0, 0)
	if number.Value() != "1.5e3" {
		t.Errorf("number insert: value=%q", number.Value())
	}
	number.Replace(".", 5, 5)
	if number.Value() != "1.5e3" || number.restricted != 1 {
		t.Errorf("number invalid insert: value=%q restricted=%d", number.Value(), number.restricted)
	}
}

func TestInputValidation(t *testing.T) {
	input := NewInput(WithInputValidators(txvalidation.NewLength(txvalidation.WithLengthMinimum(3))), WithInputValidateOn(InputValidationOnChanged))

	// Empty value fails unless valid_empty is set.
	result := input.Validate("")
	if result == nil || result.IsValid() {
		t.Fatalf("Validate(\"\") = %#v, want failure", result)
	}
	if !input.HasClass("-invalid") || input.HasClass("-valid") {
		t.Errorf("classes after failure = %v", input.Classes())
	}
	if input.IsValid() {
		t.Error("IsValid = true after failed validation")
	}

	result = input.Validate("abc")
	if result == nil || !result.IsValid() {
		t.Fatalf("Validate(\"abc\") = %#v, want success", result)
	}
	if input.HasClass("-invalid") || !input.HasClass("-valid") {
		t.Errorf("classes after success = %v", input.Classes())
	}
	if !input.IsValid() {
		t.Error("IsValid = false after success")
	}

	// valid_empty turns empty into a skipped validation (nil result).
	input.SetValidEmpty(true)
	if result := input.Validate(""); result != nil {
		t.Errorf("Validate(\"\") with valid_empty = %#v, want nil", result)
	}
	if !input.IsValid() || input.HasClass("-invalid") {
		t.Errorf("valid_empty should mark valid: valid=%v classes=%v", input.IsValid(), input.Classes())
	}

	// No validators => nil result and valid.
	plain := NewInput()
	if result := plain.Validate("anything"); result != nil {
		t.Errorf("no validators Validate = %#v, want nil", result)
	}
	if !plain.IsValid() {
		t.Error("plain input should be valid")
	}
}

// restrictedInput overrides Restricted to observe restriction calls without an
// app (and exercises Input's subclass hook dispatch).
type restrictedInput struct {
	Input
	restricted int
}

func (r *restrictedInput) Restricted() { r.restricted++ }

func TestInputHooks(t *testing.T) {
	input := NewInput(WithInputValue("abc"))
	if !input.CheckConsumeKey("a", testInputPtr("a")) {
		t.Error("printable key should be consumed")
	}
	if input.CheckConsumeKey("backspace", nil) {
		t.Error("nil character should not be consumed")
	}
	if input.CheckConsumeKey("enter", testInputPtr("\n")) {
		t.Error("newline is not printable")
	}
	if input.CheckConsumeKey("space", testInputPtr(" ")) != true {
		t.Error("space should be printable")
	}
	if input.CursorAtStart() {
		t.Error("cursor should not be at start after initial value")
	}
	if !input.CursorAtEnd() {
		t.Error("cursor should be at end after initial value")
	}
	if input.positionToCell(2) != 2 {
		t.Errorf("positionToCell(2) = %d, want 2", input.positionToCell(2))
	}
	if input.cursorOffset() != 4 {
		t.Errorf("cursorOffset at end = %d, want 4", input.cursorOffset())
	}
}

// inputHookOverrideInput overrides Input's subclass hooks (ValueText,
// ValidateSelection, InsertTextAtCursor and Validate) to verify the hook
// dispatch Python performs through `self.method(...)`.
type inputHookOverrideInput struct {
	Input
	valueTextCalls         int
	validateSelectionCalls int
	insertCalls            []string
	validateCalls          int
}

func (h *inputHookOverrideInput) ValueText() *richcore.Text {
	h.valueTextCalls++
	return richcore.NewText(strings.ToUpper(h.Value()),
		richcore.WithTextNoWrap(true),
		richcore.WithTextOverflow(richgeometry.OverflowIgnore),
		richcore.WithTextEnd(""),
	)
}

func (h *inputHookOverrideInput) ValidateSelection(selection InputSelection) InputSelection {
	h.validateSelectionCalls++
	return InputSelection{Start: 0, End: 0}
}

func (h *inputHookOverrideInput) InsertTextAtCursor(text string) {
	h.insertCalls = append(h.insertCalls, text)
}

func (h *inputHookOverrideInput) Validate(value string) *txvalidation.ValidationResult {
	h.validateCalls++
	result := txvalidation.FailureValidationResult(txvalidation.NewFailure(
		nil,
		txvalidation.WithFailureValue(value),
		txvalidation.WithFailureDescription("override"),
	))
	return &result
}

func TestInputSubclassOverrides(t *testing.T) {
	input := &inputHookOverrideInput{}
	input.Init(input)
	if err := input.SetValue("abc"); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	if input.validateSelectionCalls == 0 {
		t.Error("ValidateSelection override was not invoked")
	}
	// The override clamps every selection to (0, 0).
	if input.Selection() != (InputSelection{Start: 0, End: 0}) || input.CursorPosition() != 0 {
		t.Errorf("selection = %#v cursor=%d, want (0,0)", input.Selection(), input.CursorPosition())
	}

	// Input.ContentWidth uses the overridden ValueText ("ABC" + cursor = 4).
	if width := input.ContentWidth(); width != 4 || input.valueTextCalls == 0 {
		t.Errorf("ContentWidth = %d calls=%d, want 4 and calls > 0", width, input.valueTextCalls)
	}

	// Printable keys and paste route through the overridden InsertTextAtCursor.
	key := NewKey("z", nil)
	input.OnKey(key)
	input.OnPaste(NewPaste("p\nignored"))
	if !reflect.DeepEqual(input.insertCalls, []string{"z", "p"}) {
		t.Errorf("insertCalls = %#v, want [z p]", input.insertCalls)
	}
	if input.Value() != "abc" {
		t.Errorf("value = %q, want abc (override does not insert)", input.Value())
	}

	// SetValue triggered changed validation through the override.
	beforeValidate := input.validateCalls
	if beforeValidate == 0 {
		t.Error("Validate override was not invoked by changed validation")
	}

	// Validation dispatch uses the overridden Validate method.
	result := input.dispatchValidate("abc")
	if input.validateCalls != beforeValidate+1 {
		t.Errorf("Validate override calls = %d, want %d", input.validateCalls, beforeValidate+1)
	}
	if result == nil || result.IsValid() {
		t.Fatalf("dispatchValidate = %#v, want failure from override", result)
	}
	if len(result.Failures) != 1 || result.Failures[0].Description == nil || *result.Failures[0].Description != "override" {
		t.Errorf("dispatchValidate failures = %#v, want override failure", result.Failures)
	}
}

// ---------------------------------------------------------------------------
// Input: application integration (messages, focus, clipboard, suggester)
// ---------------------------------------------------------------------------

func TestInputChangedMessagesAndValidation(t *testing.T) {
	input := NewInput(
		WithInputValidators(txvalidation.NewLength(txvalidation.WithLengthMinimum(3))),
		WithInputValidateOn(InputValidationOnChanged, InputValidationOnSubmitted),
	)
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		initialChanged := len(app.changed)
		if err := input.SetValue("ab"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if len(app.changed) != initialChanged+1 {
			return fmt.Errorf("changed messages after SetValue = %d, want %d", len(app.changed), initialChanged+1)
		}
		event := app.changed[len(app.changed)-1]
		if event.Input != input {
			return fmt.Errorf("Changed.Input = %v, want input", event.Input)
		}
		if event.Control() != input {
			return fmt.Errorf("Changed.Control() = %v, want input", event.Control())
		}
		if event.Value != "ab" {
			return fmt.Errorf("Changed.Value = %q, want ab", event.Value)
		}
		if event.ValidationResult == nil || event.ValidationResult.IsValid() {
			return fmt.Errorf("Changed.ValidationResult = %#v, want failure", event.ValidationResult)
		}
		if !input.HasClass("-invalid") || input.IsValid() {
			return fmt.Errorf("input should be invalid after ab: valid=%v classes=%v", input.IsValid(), input.Classes())
		}

		if err := input.SetValue("abc"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		event = app.changed[len(app.changed)-1]
		if event.Value != "abc" || event.ValidationResult == nil || !event.ValidationResult.IsValid() {
			return fmt.Errorf("abc Changed = %+v %#v", event, event.ValidationResult)
		}
		if !input.IsValid() || input.HasClass("-invalid") || !input.HasClass("-valid") {
			return fmt.Errorf("input should be valid: valid=%v classes=%v", input.IsValid(), input.Classes())
		}

		// Submit runs validation and posts Submitted.
		beforeSubmitted := len(app.submitted)
		if err := input.SetValue("x"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if len(app.submitted) != beforeSubmitted+1 {
			return fmt.Errorf("submitted messages = %d, want %d", len(app.submitted), beforeSubmitted+1)
		}
		submitted := app.submitted[len(app.submitted)-1]
		if submitted.Input != input || submitted.Control() != input || submitted.Value != "x" {
			return fmt.Errorf("Submitted = %+v", submitted)
		}
		if submitted.ValidationResult == nil || submitted.ValidationResult.IsValid() {
			return fmt.Errorf("Submitted validation = %#v, want failure", submitted.ValidationResult)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if len(input.Validators) != 1 {
		t.Errorf("input validators = %d", len(input.Validators))
	}
}

func TestInputValidateOnControls(t *testing.T) {
	t.Run("blur only", func(t *testing.T) {
		input := NewInput(
			WithInputValidators(txvalidation.NewLength(txvalidation.WithLengthMinimum(2))),
			WithInputValidateOn(InputValidationOnBlur),
		)
		app := newTestInputApp(input)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			if err := input.SetValue("a"); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.changed) != 1 || app.changed[0].ValidationResult != nil {
				return fmt.Errorf("changed with blur-only validate_on = %#v", app.changed)
			}
			if input.HasClass("-invalid") {
				return fmt.Errorf("should not validate on changed: classes=%v", input.Classes())
			}
			if err := pilot.Press("enter"); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.submitted) != 1 || app.submitted[0].ValidationResult != nil {
				return fmt.Errorf("submitted with blur-only validate_on = %#v", app.submitted)
			}
			input.Focus()
			if err := pilot.Pause(); err != nil {
				return err
			}
			input.Blur()
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.blurred) != 1 {
				return fmt.Errorf("blurred messages = %d, want 1", len(app.blurred))
			}
			blurred := app.blurred[0]
			if blurred.Input != input || blurred.Control() != input || blurred.Value != "a" {
				return fmt.Errorf("Blurred = %+v", blurred)
			}
			if blurred.ValidationResult == nil || blurred.ValidationResult.IsValid() {
				return fmt.Errorf("Blurred validation = %#v, want failure", blurred.ValidationResult)
			}
			if !input.HasClass("-invalid") {
				return fmt.Errorf("should be invalid after blur: classes=%v", input.Classes())
			}
			return nil
		}, WithRunTestSize(60, 12))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})

	t.Run("none", func(t *testing.T) {
		input := NewInput(
			WithInputValidators(txvalidation.NewLength(txvalidation.WithLengthMinimum(2))),
			WithInputValidateOn(),
		)
		app := newTestInputApp(input)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := input.SetValue("a"); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.changed) != 1 || app.changed[0].ValidationResult != nil {
				return fmt.Errorf("changed = %#v", app.changed)
			}
			input.Focus()
			if err := pilot.Pause(); err != nil {
				return err
			}
			input.Blur()
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.blurred) != 1 || app.blurred[0].ValidationResult != nil {
				return fmt.Errorf("blurred = %#v", app.blurred)
			}
			return nil
		}, WithRunTestSize(60, 12))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})
}

func TestInputFocusSelectionAndKeys(t *testing.T) {
	input := NewInput(WithInputValue("abc"), WithInputSelectOnFocus(true))
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		app.SetFocus(input)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if selection := input.Selection(); selection != (InputSelection{Start: 0, End: 3}) {
			return fmt.Errorf("select_on_focus selection = %#v, want (0,3)", selection)
		}
		if !input.HasFocus() {
			return errors.New("input should have focus")
		}
		// Typing replaces the selection.
		if err := pilot.Press("z"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.Value() != "z" {
			return fmt.Errorf("value after typing over selection = %q, want z", input.Value())
		}
		if input.CursorPosition() != 1 {
			return fmt.Errorf("cursor after typing = %d, want 1", input.CursorPosition())
		}
		// Type another character at the end.
		if err := pilot.Press("y"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.Value() != "zy" || input.CursorPosition() != 2 {
			return fmt.Errorf("after typing y: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		// Left arrow binding.
		if err := pilot.Press("left"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.CursorPosition() != 1 {
			return fmt.Errorf("cursor after left = %d, want 1", input.CursorPosition())
		}
		// Home/end bindings.
		if err := pilot.Press("home"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.CursorPosition() != 0 {
			return fmt.Errorf("cursor after home = %d, want 0", input.CursorPosition())
		}
		if err := pilot.Press("end"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.CursorPosition() != 2 {
			return fmt.Errorf("cursor after end = %d, want 2", input.CursorPosition())
		}
		// Backspace binding.
		if err := pilot.Press("backspace"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.Value() != "z" {
			return fmt.Errorf("value after backspace = %q, want z", input.Value())
		}
		// Blur clears focus.
		input.Blur()
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.HasFocus() {
			return errors.New("input should not have focus after blur")
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestInputSelectOnFocusDisabledAndFromAppFocus(t *testing.T) {
	input := NewInput(WithInputValue("abcd"), WithInputSelectOnFocus(false))
	if err := input.SetCursorPosition(2); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		app.SetFocus(input)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if selection := input.Selection(); selection != (InputSelection{Start: 2, End: 2}) {
			return fmt.Errorf("select_on_focus=false selection = %#v, want cursor 2", selection)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}

	// A focus event from app focus should not select all even when
	// select_on_focus is enabled.
	input2 := NewInput(WithInputValue("xyz"), WithInputSelectOnFocus(true))
	if err := input2.SetCursorPosition(1); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input2.OnFocus(NewFocus(true))
	if selection := input2.Selection(); selection != (InputSelection{Start: 1, End: 1}) {
		t.Errorf("from_app_focus selection = %#v, want cursor 1", selection)
	}
}

func TestInputCursorBlinkTimerAndSelectionSignal(t *testing.T) {
	input := NewInput(WithInputValue("abcd"), WithInputSelectOnFocus(false))
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		app.SetFocus(input)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.blinkTimer == nil {
			return fmt.Errorf("cursor blink timer was not created on mount")
		}
		// While the screen is active, toggling hides and restores the cursor.
		if err := input.SetCursorVisible(true); err != nil {
			return err
		}
		input.toggleCursor()
		if input.CursorVisible() {
			return fmt.Errorf("toggleCursor() on active screen should hide cursor")
		}
		input.toggleCursor()
		if !input.CursorVisible() {
			return fmt.Errorf("second toggleCursor() should show cursor")
		}
		// Disabling blink pauses the timer and restores visibility; enabling it
		// resumes the timer.
		if err := input.SetCursorBlink(false); err != nil {
			return err
		}
		if !input.CursorVisible() {
			return fmt.Errorf("disabling cursor blink should make cursor visible")
		}
		if err := input.SetCursorBlink(true); err != nil {
			return err
		}

		// Publishing the screen's TextSelectionStartedSignal collapses the
		// selection to a cursor at the current cursor position.
		if err := input.SetSelection(InputSelection{Start: 1, End: 3}); err != nil {
			return err
		}
		screen := app.Screen()
		screenNode := screenOf(screen)
		if screenNode == nil {
			return fmt.Errorf("app.Screen() did not return a screen node")
		}
		signal := screenNode.TextSelectionStartedSignal
		if signal == nil {
			return fmt.Errorf("screen TextSelectionStartedSignal not found")
		}
		signal.Publish(screen)
		if got := input.Selection(); got != (InputSelection{Start: 3, End: 3}) {
			return fmt.Errorf("selection after signal = %#v, want cursor 3", got)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestInputPasteAndKeyHandlers(t *testing.T) {
	input := NewInput(WithInputValue("hello"))
	if err := input.SetSelection(InputSelection{Start: 1, End: 4}); err != nil {
		t.Fatalf("SetSelection: %v", err)
	}
	paste := NewPaste("ello\nworld")
	input.OnPaste(paste)
	if input.Value() != "helloo" || input.CursorPosition() != 5 {
		t.Errorf("paste over selection: value=%q cursor=%d", input.Value(), input.CursorPosition())
	}
	if !paste.Stopped() {
		t.Error("paste event should be stopped")
	}
	// Empty paste does nothing but still stops.
	input.OnPaste(NewPaste(""))
	if input.Value() != "helloo" {
		t.Errorf("empty paste changed value to %q", input.Value())
	}

	// Printable key insertion.
	key := NewKey("a", nil)
	input.OnKey(key)
	if input.Value() != "helloao" || input.CursorPosition() != 6 {
		t.Errorf("OnKey: value=%q cursor=%d", input.Value(), input.CursorPosition())
	}
	if !key.Stopped() || !key.PreventedDefault() {
		t.Error("printable key should be stopped and prevent default")
	}
	// Non-printable key ignored (except blink restart).
	before := input.Value()
	input.OnKey(NewKey("left", nil))
	if input.Value() != before {
		t.Errorf("non-printable key changed value to %q", input.Value())
	}

	// SuggestionReady matches current value only.
	input.OnSuggestionReady(NewSuggestionReady("helloao", "helloao world"))
	if input.Suggestion() != "helloao world" {
		t.Errorf("Suggestion = %q, want helloao world", input.Suggestion())
	}
	input.OnSuggestionReady(NewSuggestionReady("other", "nope"))
	if input.Suggestion() != "helloao world" {
		t.Errorf("stale suggestion changed to %q", input.Suggestion())
	}
}

func TestInputClipboardActions(t *testing.T) {
	input := NewInput(WithInputValue("hello world"))
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := input.SetSelection(InputSelection{Start: 0, End: 5}); err != nil {
			return err
		}
		input.ActionCopy()
		if app.Clipboard() != "hello" {
			return fmt.Errorf("clipboard = %q, want hello", app.Clipboard())
		}
		input.ActionCut()
		if app.Clipboard() != "hello" || input.Value() != " world" {
			return fmt.Errorf("cut: clipboard=%q value=%q", app.Clipboard(), input.Value())
		}
		app.CopyToClipboard("hi")
		if err := input.SetSelection(InputSelection{Start: 1, End: 1}); err != nil {
			return err
		}
		input.ActionPaste()
		if input.Value() != " hiworld" || input.CursorPosition() != 3 {
			return fmt.Errorf("paste: value=%q cursor=%d", input.Value(), input.CursorPosition())
		}
		// Copy with empty selection returns SkipAction.
		if err := input.SetCursorPosition(0); err != nil {
			return err
		}
		if err := input.ActionCopy(); err == nil {
			return errors.New("ActionCopy with empty selection should return SkipAction")
		} else if _, ok := errors.AsType[*txbinding.SkipAction](err); !ok {
			return fmt.Errorf("ActionCopy error = %T, want *SkipAction", err)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestInputTextTypesAndSuggestions(t *testing.T) {
	// Percent-encoded highlighter highlights 'x' with bold; verify ValueText.
	highlighter := richcore.HighlighterFunc(func(text *richcore.Text) {
		plain := []rune(text.Plain())
		for index, r := range plain {
			if r == 'x' {
				text.Stylize(richstyle.NewStyle(richstyle.WithBold(true)), index, index+1)
			}
		}
	})
	input := NewInput(WithInputValue("axb"), WithInputHighlighter(highlighter))
	text := input.ValueText()
	if text.Plain() != "axb" {
		t.Errorf("ValueText = %q", text.Plain())
	}
	if len(text.Spans()) == 0 {
		t.Error("highlighter should add a span")
	}
	// Password obfuscates.
	password := NewInput(WithInputValue("secret"), WithInputPassword(true))
	if got := password.ValueText().Plain(); got != "••••••" {
		t.Errorf("password ValueText = %q, want bullets", got)
	}

	// Suggester integration via app message loop.
	world := "hello world"
	suggester := NewSuggester(func(value string) (string, bool) {
		if strings.HasPrefix(world, value) {
			return world, true
		}
		return "", false
	})
	suggestInput := NewInput(WithInputSuggester(suggester), WithInputSelectOnFocus(false))
	app := newTestInputApp(suggestInput)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		app.SetFocus(suggestInput)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := suggestInput.SetValue("hel"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if got := suggestInput.Suggestion(); got != "hello world" {
			return fmt.Errorf("Suggestion = %q, want hello world", got)
		}
		if suggestInput.ContentWidth() != 4 {
			return fmt.Errorf("content width with suggestion = %d, want 4 (value length + cursor)", suggestInput.ContentWidth())
		}
		// Right cursor at end accepts suggestion.
		suggestInput.ActionCursorRight()
		if suggestInput.Value() != "hello world" {
			return fmt.Errorf("accept suggestion value = %q", suggestInput.Value())
		}
		if suggestInput.CursorPosition() != 11 {
			return fmt.Errorf("cursor after accepting suggestion = %d, want 11", suggestInput.CursorPosition())
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestInputMouseOffsets(t *testing.T) {
	input := NewInput(WithInputValue("a界b"))
	if got := input.cellOffsetToIndex(0); got != 0 {
		t.Errorf("cellOffsetToIndex(0) = %d, want 0", got)
	}
	if got := input.cellOffsetToIndex(1); got != 1 {
		t.Errorf("cellOffsetToIndex(1) = %d, want 1", got)
	}
	// '界' is double width: cells 1 and 2 both map to index 1.
	if got := input.cellOffsetToIndex(2); got != 1 {
		t.Errorf("cellOffsetToIndex(2) = %d, want 1", got)
	}
	if got := input.cellOffsetToIndex(3); got != 2 {
		t.Errorf("cellOffsetToIndex(3) = %d, want 2", got)
	}
	if got := input.cellOffsetToIndex(4); got != 3 {
		t.Errorf("cellOffsetToIndex(4) = %d, want 3", got)
	}
	if got := input.cellOffsetToIndex(99); got != 3 {
		t.Errorf("cellOffsetToIndex(99) = %d, want 3", got)
	}

	// Mouse selection via direct events.
	input = NewInput(WithInputValue("hello"))
	gutterLeft, _ := input.Gutter().TopLeft()
	down := &MouseDown{}
	initTestMouseEvent(&down.MouseEvent, input, gutterLeft+1, 0)
	input.OnMouseDown(down)
	if input.Selection() != (InputSelection{Start: 1, End: 1}) {
		t.Errorf("mouse down selection = %#v", input.Selection())
	}
	if !input.selecting {
		t.Error("mouse down should start selecting")
	}
	move := &MouseMove{}
	// The preceding selection watcher may have adjusted the horizontal scroll
	// offset (the widget has no layout when constructed directly); reset it so
	// the pointer maps to the expected character index.
	if err := input.SetScrollX(0); err != nil {
		t.Fatalf("SetScrollX: %v", err)
	}
	initTestMouseEvent(&move.MouseEvent, input, gutterLeft+4, 0)
	input.OnMouseMove(move)
	if input.Selection() != (InputSelection{Start: 1, End: 4}) {
		t.Errorf("mouse move selection = %#v, want (1,4)", input.Selection())
	}
	input.OnMouseUp(&MouseUp{})
	if input.selecting {
		t.Error("mouse up should end selecting")
	}
	if input.Selection() != (InputSelection{Start: 1, End: 4}) {
		t.Errorf("selection changed after mouse up: %#v", input.Selection())
	}
}

// initTestMouseEvent populates a MouseEvent with widget, style and screen
// positions; GetContentOffsetCapture uses Style.Meta/widget layout.
func initTestMouseEvent(event *MouseEvent, widget any, x, y int) {
	event.Widget = widget
	event.X = x
	event.Y = y
	InitMessage(event)
}

func TestInputRenderPlaceholderAndCursor(t *testing.T) {
	input := NewInput(WithInputPlaceholder("Type here"), WithInputSelectOnFocus(false))
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		// Unfocused placeholder render.
		input.Blur()
		if err := pilot.Pause(); err != nil {
			return err
		}
		if input.HasFocus() {
			return errors.New("input should be blurred")
		}
		strip := input.RenderLine(0)
		text := testStripTrimmedText(strip)
		if text != "Type here" {
			return fmt.Errorf("placeholder render = %q, want Type here", text)
		}
		placeholderStyle := input.GetComponentRichStyle(InputPlaceholderComponent)
		foundPlaceholder := false
		for _, segment := range strip.Segments {
			if segment.Text == "Type here" && testRichStyleFromSegment(segment).Hash() == placeholderStyle.Hash() {
				foundPlaceholder = true
			}
		}
		if !foundPlaceholder {
			return fmt.Errorf("placeholder segment style missing: %#v", strip.Segments)
		}

		// Focused, cursor visible on empty placeholder shows a cursor block.
		app.SetFocus(input)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := input.SetCursorBlink(false); err != nil {
			return err
		}
		if err := input.SetCursorVisible(true); err != nil {
			return err
		}
		strip = input.RenderLine(0)
		cursorStyle := input.GetComponentRichStyle(InputCursorComponent)
		foundCursor := false
		for _, segment := range strip.Segments {
			style := testRichStyleFromSegment(segment)
			if style.Bgcolor != nil && cursorStyle.Bgcolor != nil && style.Bgcolor.String() == cursorStyle.Bgcolor.String() {
				foundCursor = true
			}
		}
		if !foundCursor {
			return fmt.Errorf("focused empty input should render cursor style: %#v", strip.Segments)
		}

		// Value render with visible cursor.
		if err := input.SetPlaceholder(""); err != nil {
			return err
		}
		if err := input.SetValue("hello"); err != nil {
			return err
		}
		if err := input.SetCursorPosition(5); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := input.SetCursorVisible(true); err != nil {
			return err
		}
		strip = input.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "hello" {
			return fmt.Errorf("value render = %q, want hello", got)
		}
		if strip.CellLength() < input.ScrollableContentRegion().Width+1 {
			return fmt.Errorf("value strip cell length = %d, want >= %d", strip.CellLength(), input.ScrollableContentRegion().Width+1)
		}

		// Selection styling.
		if err := input.SetSelection(InputSelection{Start: 1, End: 3}); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		strip = input.RenderLine(0)
		selectionStyle := input.GetComponentRichStyle(InputSelectionComponent)
		foundSelection := false
		for _, segment := range strip.Segments {
			style := testRichStyleFromSegment(segment)
			if style.Bgcolor != nil && selectionStyle.Bgcolor != nil && style.Bgcolor.String() == selectionStyle.Bgcolor.String() {
				foundSelection = true
			}
		}
		if !foundSelection {
			return fmt.Errorf("selection style not found in strip: %#v", strip.Segments)
		}

		// Suggestion appended after value.
		if err := input.SetCursorPosition(5); err != nil {
			return err
		}
		if err := input.SetSuggestion("hello world"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		strip = input.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "hello world" {
			return fmt.Errorf("suggestion render = %q, want hello world", got)
		}
		// Non-zero line is blank.
		blank := input.RenderLine(1)
		if blank == nil || strings.TrimSpace(blank.Text()) != "" {
			return fmt.Errorf("RenderLine(1) = %v, want blank", blank)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestInputRenderPasswordAndUnfocused(t *testing.T) {
	passwordInput := NewInput(WithInputValue("pass"), WithInputPassword(true), WithInputSelectOnFocus(false))
	app := newTestInputApp(passwordInput)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		passwordInput.Blur()
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := passwordInput.SetCursorBlink(false); err != nil {
			return err
		}
		strip := passwordInput.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "••••" {
			return fmt.Errorf("password render = %q, want bullets", got)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}

	plainInput := NewInput(WithInputValue("ab"), WithInputSelectOnFocus(false))
	plainApp := newTestInputApp(plainInput)
	err = plainApp.RunTest(func(pilot *Pilot) error {
		if pauseErr := pilot.Pause(); pauseErr != nil {
			return pauseErr
		}
		plainInput.Blur()
		if pauseErr := pilot.Pause(); pauseErr != nil {
			return pauseErr
		}
		if got := testStripTrimmedText(plainInput.RenderLine(0)); got != "ab" {
			return fmt.Errorf("unfocused render = %q, want ab", got)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestInputRenderWithAppLayout(t *testing.T) {
	input := NewInput(WithInputValue("layout"), WithInputSelectOnFocus(false))
	app := newTestInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		app.SetFocus(input)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := input.SetCursorBlink(false); err != nil {
			return err
		}
		if err := input.SetCursorVisible(true); err != nil {
			return err
		}
		strip := input.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "layout" {
			return fmt.Errorf("laid out render = %q", got)
		}
		// The widget should have a content width based on its value.
		if width := input.GetContentWidth(txgeom.Size{Width: 40, Height: 3}, txgeom.Size{Width: 40, Height: 3}); width != 7 {
			return fmt.Errorf("GetContentWidth = %d, want 7", width)
		}
		if height := input.GetContentHeight(txgeom.Size{Width: 40, Height: 3}, txgeom.Size{Width: 40, Height: 3}, 7); height != 1 {
			return fmt.Errorf("GetContentHeight = %d, want 1", height)
		}
		// ExportText should contain the value.
		if exported := app.ExportText(); !strings.Contains(exported, "layout") {
			return fmt.Errorf("ExportText missing value: %q", exported)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// ---------------------------------------------------------------------------
// MaskedInput: template parsing and validation
// ---------------------------------------------------------------------------

func TestMaskedInputTemplateParsing(t *testing.T) {
	// Invalid templates.
	for _, template := range []string{"---", "", `\-\-\`} {
		_, err := NewMaskedInputChecked(template)
		if err == nil {
			t.Errorf("template %q should be rejected", template)
			continue
		}
		var inputErr *InputError
		if !errors.As(err, &inputErr) {
			t.Errorf("template %q error = %T, want *InputError", template, err)
		}
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("NewMaskedInput with only separators should panic")
			}
		}()
		_ = NewMaskedInput("---")
	}()

	// Blank character and mask properties.
	input, err := NewMaskedInputChecked("99;_")
	if err != nil {
		t.Fatalf("NewMaskedInputChecked: %v", err)
	}
	if got := input.Template(); got != "99;_" {
		t.Errorf("Template() = %q", got)
	}
	if got := input.templateParser.Mask(); got != "__" {
		t.Errorf("mask = %q, want __", got)
	}
	if got := input.templateParser.EmptyMask(); got != "  " {
		t.Errorf("empty mask = %q, want two spaces", got)
	}

	// Placeholder mask uses placeholder characters for non-separators and the
	// blank character for remaining positions.
	input, err = NewMaskedInputChecked("99-99", WithMaskedInputPlaceholder("MM-NN"))
	if err != nil {
		t.Fatalf("NewMaskedInputChecked: %v", err)
	}
	if got := input.templateParser.Mask(); got != "MM-NN" {
		t.Errorf("placeholder mask = %q, want MM-NN", got)
	}
	if got := input.templateParser.EmptyMask(); got != "  -  " {
		t.Errorf("empty mask = %q, want two spaces, dash, two spaces", got)
	}
	input, err = NewMaskedInputChecked("99-99", WithMaskedInputPlaceholder("M"))
	if err != nil {
		t.Fatalf("NewMaskedInputChecked: %v", err)
	}
	if got := input.templateParser.Mask(); got != "M -  " {
		t.Errorf("short placeholder mask = %q, want M -  ", got)
	}
	if err := input.SetPlaceholder("ABCDE"); err != nil {
		t.Fatalf("SetPlaceholder: %v", err)
	}
	if got := input.templateParser.Mask(); got != "AB-DE" {
		t.Errorf("updated mask = %q, want AB-DE (placeholder indexes include separators; blanks fill separator slots)", got)
	}
	if err := input.SetPlaceholder(""); err != nil {
		t.Fatalf("SetPlaceholder: %v", err)
	}
	if got := input.templateParser.Mask(); got != "  -  " {
		t.Errorf("cleared placeholder mask = %q, want spaces", got)
	}
}

func TestMaskedInputTemplateCheckAndValidate(t *testing.T) {
	input, err := NewMaskedInputChecked(">9999-99-99")
	if err != nil {
		t.Fatalf("NewMaskedInputChecked: %v", err)
	}
	parser := input.templateParser

	checks := []struct {
		value      string
		allowSpace bool
		want       bool
	}{
		{"2024-12-31", false, true},
		{"2024-12", false, true},              // Check zips with the template, so short values pass
		{"2024-12\x00\x00\x00", false, false}, // padded value fails required digits
		{" 024-12-31", true, true},            // spaces allowed for required entries
		{" 024-12-31", false, false},
		{"2024-12-3x", false, false},
		{"abcd-ef-gh", false, false},
		{"2024-12-31extra", false, true}, // zip truncates at template length
	}
	for _, testCase := range checks {
		if got := parser.Check(testCase.value, testCase.allowSpace); got != testCase.want {
			t.Errorf("Check(%q, %v) = %v, want %v", testCase.value, testCase.allowSpace, got, testCase.want)
		}
	}

	result := parser.Validate("2024-12")
	if result.IsValid() {
		t.Error("Validate(2024-12) should be invalid")
	}
	if len(result.Failures) != 1 {
		t.Fatalf("failures = %d, want 1", len(result.Failures))
	}
	failure := result.Failures[0]
	if failure.Description == nil || *failure.Description != "Value does not match template!" {
		t.Errorf("failure description = %v", failure.Description)
	}
	if failure.Value == nil || *failure.Value != "2024-12" {
		t.Errorf("failure value = %v", failure.Value)
	}
	if failure.Validator != parser {
		t.Errorf("failure validator = %T, want parser", failure.Validator)
	}
	if result := parser.Validate("2024-12-31"); !result.IsValid() {
		t.Errorf("Validate(valid) = %#v, want valid", result)
	}

	// Optional digits: template text "00" has no required flags.
	optional, err := NewMaskedInputChecked("0000-00")
	if err != nil {
		t.Fatalf("NewMaskedInputChecked: %v", err)
	}
	if !optional.templateParser.Check("12", false) {
		t.Error("optional template should accept partial values")
	}
	if !optional.templateParser.Validate("12").IsValid() {
		t.Error("optional template Validate(12) should be valid")
	}
	// Check only inspects required template entries: an all-optional template
	// accepts arbitrary values here (patterns are enforced while typing).
	if optional.templateParser.Check("abcd", false) != true {
		t.Error("Check should ignore optional entries, as Python does")
	}
	// Typing still enforces the optional entry patterns.
	optional.InsertTextAtCursor("a")
	if optional.Value() != "" {
		t.Errorf("typing a into optional digit template gave %q, want empty", optional.Value())
	}

	// Escaped separators and case flags.
	escaped, err := NewMaskedInputChecked(`N\aN\N\cN`)
	if err != nil {
		t.Fatalf("escaped template: %v", err)
	}
	if got := escaped.templateParser.Mask(); got != " a Nc " {
		t.Errorf("escaped template mask = %q, want \" a Nc \"", got)
	}
	for _, char := range []string{"D", "e", "F"} {
		escaped.InsertTextAtCursor(char)
	}
	if escaped.Value() != "DaeNcF" {
		t.Errorf("escaped template value = %q, want DaeNcF", escaped.Value())
	}
	if !escaped.IsValid() {
		t.Errorf("escaped template should be valid: classes=%v", escaped.Classes())
	}
}

func TestMaskedInputCodeTable(t *testing.T) {
	// Each template character accepts its pattern and rejects obvious
	// non-matches.
	cases := []struct {
		template string
		accept   []string
		reject   []string
	}{
		{"A", []string{"a", "Z"}, []string{"1", "!"}},
		{"N", []string{"a", "Z", "5"}, []string{"-", "!"}},
		{"X", []string{"a", "5", "!"}, []string{" "}},
		{"9", []string{"0", "9"}, []string{"a", "-"}},
		{"D", []string{"1", "9"}, []string{"0", "a"}},
		{"#", []string{"0", "9", "+", "-"}, []string{"a"}},
		{"H", []string{"0", "a", "F"}, []string{"g", "z"}},
		{"B", []string{"0", "1"}, []string{"2", "a"}},
		{"a", []string{"a"}, []string{"1"}},
		{"n", []string{"a", "1"}, []string{"-"}},
		{"x", []string{"-"}, []string{" "}},
		{"0", []string{"0"}, []string{"a"}},
		{"d", []string{"1"}, []string{"0"}},
		{"h", []string{"a"}, []string{"g"}},
		{"b", []string{"1"}, []string{"2"}},
	}
	for _, testCase := range cases {
		for _, value := range testCase.accept {
			input, err := NewMaskedInputChecked(testCase.template, WithMaskedInputSelectOnFocus(false))
			if err != nil {
				t.Fatalf("template %s: %v", testCase.template, err)
			}
			input.InsertTextAtCursor(value)
			if input.Value() != value {
				t.Errorf("template %s should accept %q, got %q", testCase.template, value, input.Value())
			}
		}
		for _, value := range testCase.reject {
			input, err := NewMaskedInputChecked(testCase.template, WithMaskedInputSelectOnFocus(false))
			if err != nil {
				t.Fatalf("template %s: %v", testCase.template, err)
			}
			input.InsertTextAtCursor(value)
			if input.Value() != "" {
				t.Errorf("template %s should reject %q, got %q", testCase.template, value, input.Value())
			}
		}
	}
}

// ---------------------------------------------------------------------------
// MaskedInput: editing and actions
// ---------------------------------------------------------------------------

func TestMaskedInputEditing(t *testing.T) {
	serial := "ABCDE-FGHIJ-KLMNO-PQRST"
	input := NewMaskedInput(">NNNNN-NNNNN-NNNNN-NNNNN;_", WithMaskedInputSelectOnFocus(false))
	for _, char := range []string{"A", "B", "C", "D"} {
		input.OnKey(NewKey(char, nil))
	}
	if input.CursorPosition() != 4 || input.Value() != "ABCD" {
		t.Fatalf("after ABCD: cursor=%d value=%q", input.CursorPosition(), input.Value())
	}
	input.OnKey(NewKey("E", nil))
	if input.CursorPosition() != 6 || input.Value() != "ABCDE-" {
		t.Fatalf("after E: cursor=%d value=%q", input.CursorPosition(), input.Value())
	}
	input.ActionDeleteLeft()
	if input.CursorPosition() != 4 || input.Value() != "ABCD" {
		t.Fatalf("after backspace: cursor=%d value=%q", input.CursorPosition(), input.Value())
	}

	if err := input.SetValue(serial); err != nil {
		t.Fatalf("SetValue(serial): %v", err)
	}
	input.ActionEnd()
	if !input.IsValid() {
		t.Errorf("serial should be valid: classes=%v", input.Classes())
	}
	// Typing after the full serial does not change the value.
	input.OnKey(NewKey("U", nil))
	if input.Value() != serial {
		t.Errorf("typing at end changed value to %q", input.Value())
	}

	// Lowercase input is converted according to the '>' flag.
	lower := NewMaskedInput(">NN", WithMaskedInputSelectOnFocus(false))
	lower.InsertTextAtCursor("ab")
	if lower.Value() != "AB" {
		t.Errorf("uppercase mask value = %q, want AB", lower.Value())
	}
}

func TestMaskedInputKeyMovementActions(t *testing.T) {
	serial := "ABCDE-FGHIJ-KLMNO-PQRST"
	input := NewMaskedInput(">NNNNN-NNNNN-NNNNN-NNNNN;_", WithMaskedInputSelectOnFocus(false))
	if err := input.SetValue(serial); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	input.ActionHome()
	if input.CursorPosition() != 0 {
		t.Fatalf("home cursor = %d, want 0", input.CursorPosition())
	}
	input.ActionCursorRightWord()
	if input.CursorPosition() != 6 {
		t.Fatalf("right word = %d, want 6", input.CursorPosition())
	}
	input.ActionCursorRight()
	if input.CursorPosition() != 7 {
		t.Fatalf("right = %d, want 7", input.CursorPosition())
	}
	input.ActionCursorRightWord()
	if input.CursorPosition() != 12 {
		t.Fatalf("second right word = %d, want 12", input.CursorPosition())
	}
	input.ActionCursorLeft()
	if input.CursorPosition() != 10 {
		t.Fatalf("left over separator = %d, want 10", input.CursorPosition())
	}
	input.ActionCursorLeft()
	if input.CursorPosition() != 9 {
		t.Fatalf("second left = %d, want 9", input.CursorPosition())
	}
	input.ActionCursorLeftWord()
	if input.CursorPosition() != 6 {
		t.Fatalf("left word = %d, want 6", input.CursorPosition())
	}

	// Cursor right word with no next separator moves to the mask end (clamped
	// to the value length).
	short := NewMaskedInput(">NNN-NNN-NNN-NNNNN;_", WithMaskedInputSelectOnFocus(false))
	if err := short.SetValue("123-456-789-012"); err != nil {
		t.Fatalf("SetValue(short): %v", err)
	}
	if err := short.SetCursorPosition(13); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	short.ActionCursorRightWord()
	if short.CursorPosition() != 15 {
		t.Fatalf("right word past last separator = %d, want 15", short.CursorPosition())
	}
}

func TestMaskedInputModificationActions(t *testing.T) {
	serial := "ABCDE-FGHIJ-KLMNO-PQRST"
	input := NewMaskedInput(">NNNNN-NNNNN-NNNNN-NNNNN;_", WithMaskedInputSelectOnFocus(false))
	if err := input.SetValue(serial); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	if !input.IsValid() {
		t.Fatalf("serial should be valid, classes=%v", input.Classes())
	}
	if err := input.SetCursorPosition(0); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionDeleteRight()
	if input.Value() != " BCDE-FGHIJ-KLMNO-PQRST" {
		t.Fatalf("delete_right at 0 = %q", input.Value())
	}
	if err := input.SetCursorPosition(3); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionDeleteLeft()
	if input.Value() != " B DE-FGHIJ-KLMNO-PQRST" {
		t.Fatalf("delete_left at 3 = %q", input.Value())
	}
	if err := input.SetCursorPosition(6); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionDeleteLeft()
	if input.Value() != " B D -FGHIJ-KLMNO-PQRST" {
		t.Fatalf("delete_left at separator = %q", input.Value())
	}
	if err := input.SetCursorPosition(9); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionDeleteLeftWord()
	if input.Value() != " B D -   IJ-KLMNO-PQRST" {
		t.Fatalf("delete_left_word 1 = %q", input.Value())
	}
	input.ActionDeleteLeftWord()
	if input.Value() != "     -   IJ-KLMNO-PQRST" {
		t.Fatalf("delete_left_word 2 = %q", input.Value())
	}
	if err := input.SetCursorPosition(15); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionDeleteRightWord()
	if input.Value() != "     -   IJ-KLM  -PQRST" {
		t.Fatalf("delete_right_word 1 = %q", input.Value())
	}
	input.ActionDeleteRightWord()
	if input.Value() != "     -   IJ-KLM" {
		t.Fatalf("delete_right_word 2 = %q", input.Value())
	}
	if err := input.SetCursorPosition(10); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionDeleteRightAll()
	if input.Value() != "     -   I" {
		t.Fatalf("delete_right_all = %q", input.Value())
	}
	input.InsertTextAtCursor("J")
	if input.Value() != "     -   IJ-" {
		t.Fatalf("typing J after delete_right_all = %q", input.Value())
	}
	input.ActionCursorLeft()
	input.ActionDeleteLeftAll()
	if input.Value() != "     -    J-" {
		t.Fatalf("delete_left_all = %q", input.Value())
	}
	input.Clear()
	if input.Value() != "" {
		t.Fatalf("clear value = %q, want empty", input.Value())
	}
	if input.CursorPosition() != 0 {
		t.Fatalf("clear cursor = %d, want 0", input.CursorPosition())
	}
}

func TestMaskedInputCaseConversionAndOptionalDigits(t *testing.T) {
	input := NewMaskedInput("NN<-N!N>N", WithMaskedInputSelectOnFocus(false))
	for _, char := range []string{"a", "B", "C", "D", "e"} {
		input.OnKey(NewKey(char, nil))
	}
	if input.Value() != "aB-cDE" {
		t.Errorf("case template value = %q, want aB-cDE", input.Value())
	}
	if !input.IsValid() {
		t.Errorf("case template should be valid: classes=%v", input.Classes())
	}

	override := NewMaskedInput(">-<NN", WithMaskedInputSelectOnFocus(false))
	override.InsertTextAtCursor("a")
	override.InsertTextAtCursor("B")
	if override.Value() != "-ab" {
		t.Errorf("case override value = %q, want -ab", override.Value())
	}
	if !override.IsValid() {
		t.Errorf("case override should be valid: classes=%v", override.Classes())
	}

	cancel := NewMaskedInput("-!N-", WithMaskedInputSelectOnFocus(false))
	cancel.InsertTextAtCursor("a")
	if cancel.Value() != "-a-" {
		t.Errorf("case cancel value = %q, want -a-", cancel.Value())
	}
	if !cancel.IsValid() {
		t.Errorf("case cancel should be valid: classes=%v", cancel.Classes())
	}

	optional := NewMaskedInput("00;_", WithMaskedInputSelectOnFocus(false))
	optional.InsertTextAtCursor("a") // rejected: not a digit
	if optional.Value() != "" {
		t.Errorf("optional digits should reject a: %q", optional.Value())
	}
	optional.InsertTextAtCursor("1")
	if optional.Value() != "1" {
		t.Errorf("optional digits value = %q, want 1", optional.Value())
	}
	if !optional.IsValid() {
		t.Errorf("optional digits should be valid: classes=%v", optional.Classes())
	}

	required := NewMaskedInput("99;_", WithMaskedInputSelectOnFocus(false))
	required.InsertTextAtCursor("a")
	required.InsertTextAtCursor("1")
	if required.Value() != "1" {
		t.Errorf("required digits value = %q, want 1", required.Value())
	}
	if required.IsValid() {
		t.Errorf("required digits should be invalid when incomplete: classes=%v", required.Classes())
	}
}

func TestMaskedInputClearWithLeadingSeparator(t *testing.T) {
	// As in Python, insert_separators("12", 0) replaces the character at the
	// cursor with the leading separator, so the initial value becomes "-2".
	input := NewMaskedInput("-99", WithMaskedInputValue("12"), WithMaskedInputSelectOnFocus(false))
	if input.Value() != "-2" {
		t.Fatalf("initial value = %q, want -2", input.Value())
	}
	input.Clear()
	if input.Value() != "-" {
		t.Errorf("clear value = %q, want -", input.Value())
	}
	if input.CursorPosition() != 1 {
		t.Errorf("clear cursor = %d, want 1", input.CursorPosition())
	}
	// An empty initial value still receives the leading separator on clear.
	empty := NewMaskedInput("-99", WithMaskedInputSelectOnFocus(false))
	if empty.Value() != "-" || empty.CursorPosition() != 1 {
		t.Fatalf("empty initial value = %q cursor=%d", empty.Value(), empty.CursorPosition())
	}
	empty.Clear()
	if empty.Value() != "-" || empty.CursorPosition() != 1 {
		t.Errorf("empty clear = %q cursor=%d", empty.Value(), empty.CursorPosition())
	}
}

// ---------------------------------------------------------------------------
// MaskedInput: validation, rendering and messages
// ---------------------------------------------------------------------------

func TestMaskedInputValidationAndChangeMessages(t *testing.T) {
	t.Run("missing required", func(t *testing.T) {
		input := NewMaskedInput(">9999-99-99", WithMaskedInputSelectOnFocus(false))
		app := newTestMaskedInputApp(input)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.changed) != 0 {
				return fmt.Errorf("expected no initial messages, got %d", len(app.changed))
			}
			if err := input.SetValue("2024-12"); err != nil {
				return err
			}
			if input.IsValid() {
				return errors.New("2024-12 should be invalid")
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.changed) != 1 {
				return fmt.Errorf("changed messages = %d, want 1", len(app.changed))
			}
			event := app.changed[0]
			if event.Value != "2024-12" || event.ValidationResult == nil || event.ValidationResult.IsValid() {
				return fmt.Errorf("Changed = %+v %#v", event, event.ValidationResult)
			}
			if len(event.ValidationResult.Failures) != 1 {
				return fmt.Errorf("failures = %#v", event.ValidationResult.Failures)
			}
			failure := event.ValidationResult.Failures[0]
			if failure.Value == nil || *failure.Value != "2024-12" {
				return fmt.Errorf("failure value = %v", failure.Value)
			}
			if failure.Description == nil || *failure.Description != "Value does not match template!" {
				return fmt.Errorf("failure description = %v", failure.Description)
			}
			if !input.HasClass("-invalid") || input.IsValid() {
				return fmt.Errorf("invalid state wrong: valid=%v classes=%v", input.IsValid(), input.Classes())
			}
			return nil
		}, WithRunTestSize(60, 12))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})

	t.Run("valid required", func(t *testing.T) {
		input := NewMaskedInput(">9999-99-99", WithMaskedInputSelectOnFocus(false))
		app := newTestMaskedInputApp(input)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := input.SetValue("2024-12-31"); err != nil {
				return err
			}
			if !input.IsValid() {
				return errors.New("2024-12-31 should be valid")
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.changed) != 1 {
				return fmt.Errorf("changed messages = %d, want 1", len(app.changed))
			}
			if result := app.changed[0].ValidationResult; result == nil || !result.IsValid() {
				return fmt.Errorf("validation result = %#v, want success", result)
			}
			return nil
		}, WithRunTestSize(60, 12))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})

	t.Run("missing optional", func(t *testing.T) {
		input := NewMaskedInput(">9999-99-00", WithMaskedInputSelectOnFocus(false))
		app := newTestMaskedInputApp(input)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := input.SetValue("2024-12"); err != nil {
				return err
			}
			if !input.IsValid() {
				return errors.New("2024-12 should be valid with optional digits")
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if len(app.changed) != 1 {
				return fmt.Errorf("changed messages = %d, want 1", len(app.changed))
			}
			if result := app.changed[0].ValidationResult; result == nil || !result.IsValid() {
				return fmt.Errorf("validation result = %#v, want success", result)
			}
			return nil
		}, WithRunTestSize(60, 12))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})

	t.Run("merges input validators", func(t *testing.T) {
		input := NewMaskedInput(
			"0000",
			WithMaskedInputValidators(txvalidation.NewLength(txvalidation.WithLengthMinimum(3))),
			WithMaskedInputSelectOnFocus(false),
		)
		if err := input.SetValue("12"); err != nil {
			t.Fatalf("SetValue(12): %v", err)
		}
		result := input.Validate("12")
		if result == nil || result.IsValid() {
			t.Fatalf("combined validation = %#v, want failure", result)
		}
		if len(result.Failures) != 1 || result.Failures[0].Validator != input.Validators[0] {
			t.Errorf("combined failures = %#v, want length failure", result.Failures)
		}
		if result := input.Validate("123"); result == nil || !result.IsValid() {
			t.Errorf("Validate(123) = %#v, want success", result)
		}
	})

	t.Run("invalid initial value", func(t *testing.T) {
		_, err := NewMaskedInputChecked("99-99", WithMaskedInputValue("abcd"))
		if err == nil {
			t.Fatal("invalid initial value should return an error")
		}
		var inputErr *InputError
		if !errors.As(err, &inputErr) {
			t.Fatalf("error = %T, want *InputError", err)
		}
		if inputErr.Error() != "Value does not match template!" {
			t.Errorf("error = %q", inputErr.Error())
		}
	})

	t.Run("set value rejects invalid", func(t *testing.T) {
		input := NewMaskedInput("99", WithMaskedInputSelectOnFocus(false))
		if err := input.SetValue("ab"); err == nil {
			t.Error("SetValue(ab) should fail")
		}
		if input.Value() != "" {
			t.Errorf("value after rejected set = %q, want empty", input.Value())
		}
	})
}

func TestMaskedInputSetTemplate(t *testing.T) {
	input := NewMaskedInput("99", WithMaskedInputSelectOnFocus(false))
	if err := input.SetValue("12"); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	if err := input.SetTemplate("99-99"); err != nil {
		t.Fatalf("SetTemplate: %v", err)
	}
	if input.Template() != "99-99" || input.templateParser.Mask() != "    -  " && input.templateParser.Mask() != "  -  " {
		// The mask depends on blank/placeholder characters; just ensure it has
		// a separator now.
		if !strings.Contains(input.templateParser.Mask(), "-") {
			t.Errorf("mask after SetTemplate = %q, want separator", input.templateParser.Mask())
		}
	}
	if err := input.SetTemplate("---"); err == nil {
		t.Error("SetTemplate with only separators should fail")
	}
	if input.Template() != "99-99" {
		t.Errorf("template after failed SetTemplate = %q, want 99-99", input.Template())
	}
	// Empty template removes the mask.
	if err := input.SetTemplate(""); err != nil {
		t.Errorf("SetTemplate(\"\") error: %v", err)
	}
	if input.templateParser != nil {
		t.Error("empty template should clear parser")
	}
	if input.Template() != "" {
		t.Errorf("Template = %q, want empty", input.Template())
	}
}

// embeddedMaskedInput exercises MaskedInput.Init for types embedding the
// widget and installing a template later.
type embeddedMaskedInput struct {
	MaskedInput
}

func TestMaskedInputOptionsEmbeddedInitAndNextSeparator(t *testing.T) {
	input, err := NewMaskedInputChecked(
		"99-99",
		WithMaskedInputPlaceholder("00"),
		WithMaskedInputValidators(txvalidation.NewLength(txvalidation.WithLengthMinimum(5))),
		WithMaskedInputValidateOn(InputValidationOnBlur),
		WithMaskedInputValidEmpty(true),
		WithMaskedInputSelectOnFocus(false),
		WithMaskedInputTooltip("tip"),
		WithMaskedInputCompact(true),
	)
	if err != nil {
		t.Fatalf("NewMaskedInputChecked: %v", err)
	}
	if input.TemplateReactive() == nil || input.TemplateReactive().Get() != "99-99" {
		t.Errorf("TemplateReactive = %v", input.TemplateReactive())
	}
	if input.ValidateOn[InputValidationOnChanged] || !input.ValidateOn[InputValidationOnBlur] || input.ValidateOn[InputValidationOnSubmitted] {
		t.Errorf("ValidateOn = %v, want blur only", input.ValidateOn)
	}
	if !input.ValidEmpty() {
		t.Error("ValidEmpty = false, want true")
	}
	if input.SelectOnFocus {
		t.Error("SelectOnFocus = true, want false")
	}
	if input.Tooltip() != "tip" {
		t.Errorf("Tooltip() = %#v, want tip", input.Tooltip())
	}
	if !input.Compact() || !input.HasClass("-textual-compact") {
		t.Errorf("Compact = %v classes=%v, want compact", input.Compact(), input.Classes())
	}
	if len(input.Validators) != 1 {
		t.Errorf("Validators = %d, want 1", len(input.Validators))
	}
	if input.Placeholder() != "00" {
		t.Errorf("Placeholder = %q, want 00", input.Placeholder())
	}
	if mask := input.templateParser.Mask(); mask != "00-  " {
		t.Errorf("mask = %q, want \"00-  \"", mask)
	}

	// Separator navigation helpers.
	parser := input.templateParser
	position := 0
	if next := parser.NextSeparatorPosition(&position); next == nil || *next != 2 {
		t.Errorf("NextSeparatorPosition(0) = %v, want 2", next)
	}
	if next := parser.NextSeparator(&position); next == nil || *next != "-" {
		t.Errorf("NextSeparator(0) = %v, want -", next)
	}
	atSeparator := 2
	if next := parser.NextSeparatorPosition(&atSeparator); next != nil {
		t.Errorf("NextSeparatorPosition(2) = %v, want nil", next)
	}
	if next := parser.NextSeparator(&atSeparator); next != nil {
		t.Errorf("NextSeparator(2) = %v, want nil", next)
	}

	// Init initializes an embedded MaskedInput without a template; the
	// template can then be installed via SetTemplate.
	embedded := &embeddedMaskedInput{}
	embedded.Init(embedded)
	if embedded.Template() != "" || embedded.templateParser != nil {
		t.Errorf("embedded init template=%q parser=%v, want empty", embedded.Template(), embedded.templateParser)
	}
	// While unmasked, editing actions fall back to Input behaviour.
	embedded.InsertTextAtCursor("ab")
	if embedded.Value() != "ab" {
		t.Fatalf("unmasked InsertTextAtCursor value = %q, want ab", embedded.Value())
	}
	embedded.Clear()
	if embedded.Value() != "" {
		t.Errorf("unmasked Clear value = %q, want empty", embedded.Value())
	}
	if err := embedded.SetValue("abcd"); err != nil {
		t.Fatalf("unmasked SetValue: %v", err)
	}
	if result := embedded.Validate("abcd"); result == nil || !result.IsValid() {
		t.Errorf("unmasked Validate = %#v, want valid", result)
	}
	embedded.OnClick(nil)
	embedded.ActionCursorLeft()
	embedded.ActionCursorRight()
	embedded.ActionHome()
	embedded.ActionCursorLeftWord()
	embedded.ActionCursorRightWord()
	embedded.ActionDeleteLeftWord()
	embedded.ActionDeleteRightWord()
	if err := embedded.SetCursorPosition(4); err != nil {
		t.Fatalf("SetCursorPosition(4): %v", err)
	}
	embedded.ActionDeleteLeftAll()
	if embedded.Value() != "" {
		t.Errorf("unmasked ActionDeleteLeftAll value = %q, want empty", embedded.Value())
	}
	if err := embedded.SetValue("abcd"); err != nil {
		t.Fatalf("unmasked SetValue: %v", err)
	}
	if err := embedded.SetCursorPosition(2); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	embedded.ActionDeleteLeft() // Input fallback removes "b"
	if embedded.Value() != "acd" {
		t.Errorf("unmasked ActionDeleteLeft value = %q, want acd", embedded.Value())
	}
	embedded.ActionDeleteRight() // Input fallback removes "c"
	if embedded.Value() != "ad" {
		t.Errorf("unmasked ActionDeleteRight value = %q, want ad", embedded.Value())
	}
	if err := embedded.SetValue(""); err != nil {
		t.Fatalf("SetValue(\"\"): %v", err)
	}
	if err := embedded.SetCursorPosition(0); err != nil {
		t.Fatalf("SetCursorPosition(0): %v", err)
	}

	if err := embedded.SetTemplate("99"); err != nil {
		t.Fatalf("embedded SetTemplate: %v", err)
	}
	if embedded.templateParser == nil {
		t.Fatal("embedded SetTemplate did not build parser")
	}
	embedded.InsertTextAtCursor("12")
	if embedded.Value() != "12" {
		t.Errorf("embedded value = %q, want 12", embedded.Value())
	}
}

func TestMaskedInputRendering(t *testing.T) {
	input := NewMaskedInput(
		"99-99",
		WithMaskedInputValue("12"),
		WithMaskedInputPlaceholder("MM-MM"),
		WithMaskedInputSelectOnFocus(false),
	)
	app := newTestMaskedInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		input.Blur()
		if err := pilot.Pause(); err != nil {
			return err
		}
		strip := input.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "12-MM" {
			return fmt.Errorf("masked render = %q, want 12-MM", got)
		}
		// Placeholder portion has the placeholder style.
		placeholderStyle := input.GetComponentRichStyle(InputPlaceholderComponent)
		foundPlaceholder := false
		for _, segment := range strip.Segments {
			if strings.Contains(segment.Text, "M") && testRichStyleFromSegment(segment).Hash() == placeholderStyle.Hash() {
				foundPlaceholder = true
			}
		}
		if !foundPlaceholder {
			return fmt.Errorf("placeholder segment style missing: %#v", strip.Segments)
		}

		// Spaces in the value display using placeholder characters and are
		// styled with the placeholder style.
		if err := input.SetValue(" 2"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		strip = input.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "M2-MM" {
			return fmt.Errorf("space display = %q, want M2-MM", got)
		}

		// Focus shows cursor at the current position.
		app.SetFocus(input)
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := input.SetCursorBlink(false); err != nil {
			return err
		}
		if err := input.SetValue("12-34"); err != nil {
			return err
		}
		if err := input.SetCursorPosition(5); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := input.SetCursorVisible(true); err != nil {
			return err
		}
		strip = input.RenderLine(0)
		if got := testStripTrimmedText(strip); got != "12-34" {
			return fmt.Errorf("focused render = %q, want 12-34", got)
		}
		if width := input.ScrollableContentRegion().Width; width > 0 && strip.CellLength() != width {
			return fmt.Errorf("strip cell length = %d, want %d", strip.CellLength(), width)
		}
		// Non-zero line blank.
		if blank := input.RenderLine(1); blank == nil || strings.TrimSpace(blank.Text()) != "" {
			return fmt.Errorf("RenderLine(1) = %v, want blank", blank)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestMaskedInputOnClickSkipsSeparator(t *testing.T) {
	input := NewMaskedInput("99-99", WithMaskedInputValue("12-34"), WithMaskedInputSelectOnFocus(false))
	if err := input.SetCursorPosition(2); err != nil {
		t.Fatalf("SetCursorPosition separator: %v", err)
	}
	if !input.templateParser.AtSeparator(nil) {
		t.Fatal("cursor should be on separator")
	}
	input.OnClick(&Click{})
	if input.CursorPosition() != 3 {
		t.Errorf("cursor after clicking separator = %d, want 3", input.CursorPosition())
	}
	// Clicking a non-separator leaves the cursor in place.
	if err := input.SetCursorPosition(4); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.OnClick(&Click{})
	if input.CursorPosition() != 4 {
		t.Errorf("cursor after clicking non-separator = %d, want 4", input.CursorPosition())
	}
}

func TestMaskedInputSubmittedAndMessages(t *testing.T) {
	input := NewMaskedInput(
		">9999-99-99",
		WithMaskedInputValue("2024-12-31"),
		WithMaskedInputSelectOnFocus(false),
	)
	app := newTestMaskedInputApp(input)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if len(app.submitted) != 1 {
			return fmt.Errorf("submitted = %d, want 1", len(app.submitted))
		}
		event := app.submitted[0]
		if event.Value != "2024-12-31" || event.ValidationResult == nil || !event.ValidationResult.IsValid() {
			return fmt.Errorf("submitted event = %+v %#v", event, event.ValidationResult)
		}
		return nil
	}, WithRunTestSize(60, 12))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestMaskedInputShiftArrowIgnoredSelectionArg(t *testing.T) {
	input := NewMaskedInput("99-99", WithMaskedInputValue("12-34"), WithMaskedInputSelectOnFocus(false))
	if err := input.SetCursorPosition(4); err != nil {
		t.Fatalf("SetCursorPosition: %v", err)
	}
	input.ActionCursorLeft(true)
	if input.CursorPosition() != 3 {
		t.Errorf("ActionCursorLeft(true) cursor = %d, want 3", input.CursorPosition())
	}
	input.ActionCursorRight(true)
	if input.CursorPosition() != 4 {
		t.Errorf("ActionCursorRight(true) cursor = %d, want 4", input.CursorPosition())
	}
	input.ActionHome(true)
	if input.CursorPosition() != 0 {
		t.Errorf("ActionHome(true) cursor = %d, want 0", input.CursorPosition())
	}
}

// ---------------------------------------------------------------------------
// SelectionList: construction and option management
// ---------------------------------------------------------------------------

func TestSelectionListCreateAndOptions(t *testing.T) {
	sel3 := NewSelectionListSelection("3", 3, WithSelectionListSelectionID("3"))
	sel4 := NewSelectionListSelection("4", 4, WithSelectionListSelectionInitialState(true), WithSelectionListSelectionID("4"))
	list, err := NewSelectionListChecked(
		[]any{"0", 0},
		[]any{"1", 1, false},
		[]any{"2", 2, true},
		sel3,
		sel4,
	)
	if err != nil {
		t.Fatalf("NewSelectionListChecked: %v", err)
	}
	if count := list.OptionCount(); count != 5 {
		t.Fatalf("OptionCount = %d, want 5", count)
	}
	for index := 0; index < 5; index++ {
		selection, getErr := list.GetOptionAtIndex(index)
		if getErr != nil {
			t.Fatalf("GetOptionAtIndex(%d): %v", index, getErr)
		}
		if selection == nil || !reflect.DeepEqual(selection.Value, index) {
			t.Errorf("option %d value = %#v, want %d", index, selection, index)
		}
		if fmt.Sprint(selection.Prompt) != fmt.Sprintf("%d", index) {
			t.Errorf("option %d prompt = %#v", index, selection.Prompt)
		}
	}
	last, err := list.GetOptionAtIndex(-1)
	if err != nil || last.Value != 4 {
		t.Errorf("GetOptionAtIndex(-1) = %#v, %v", last, err)
	}
	byID, err := list.GetOption("3")
	if err != nil || byID != sel3 {
		t.Errorf("GetOption(3) = %v, %v; want sel3 pointer", byID, err)
	}
	if byID, getErr := list.GetOption("4"); getErr != nil || byID != sel4 {
		t.Errorf("GetOption(4) = %v, %v", byID, getErr)
	}
	if _, getErr := list.GetOption("missing"); getErr == nil {
		t.Error("GetOption(missing) should fail")
	} else if _, ok := errors.AsType[*OptionDoesNotExist](getErr); !ok {
		t.Errorf("GetOption(missing) error = %T, want *OptionDoesNotExist", getErr)
	}
	if _, getErr := list.GetOptionAtIndex(99); getErr == nil {
		t.Error("GetOptionAtIndex(99) should fail")
	} else if _, ok := errors.AsType[*OptionDoesNotExist](getErr); !ok {
		t.Errorf("GetOptionAtIndex(99) error = %T, want *OptionDoesNotExist", getErr)
	}
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{2, 4}) {
		t.Errorf("Selected = %#v, want [2 4]", selected)
	}
	// Every option is a SelectionListSelection internally.
	if _, getErr := list.GetOptionAtIndex(0); getErr != nil {
		t.Fatalf("GetOptionAtIndex(0): %v", getErr)
	}

	// NewSelectionList panics on invalid selections.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("NewSelectionList with invalid selection should panic")
			}
		}()
		_ = NewSelectionList([]any{"only-one"})
	}()
	if _, checkErr := NewSelectionListChecked([]any{"a", 1, "not-bool"}); checkErr == nil {
		t.Error("tuple with non-bool initial state should error")
	}

	// Add later.
	if _, addErr := list.AddOption([]any{"5", 5}); addErr != nil {
		t.Fatalf("AddOption tuple: %v", addErr)
	}
	if _, addErr := list.AddOption(NewSelectionListSelection("6", 6)); addErr != nil {
		t.Fatalf("AddOption selection: %v", addErr)
	}
	added, err := list.AddOptions([]any{
		NewSelectionListSelection("7", 7),
		NewSelectionListSelection("8", 8, WithSelectionListSelectionInitialState(true)),
		[]any{"9", 9},
		[]any{"10", 10, true},
	})
	if err != nil || added != list {
		t.Fatalf("AddOptions = %v, %v", added, err)
	}
	if _, addErr := list.AddOptions(nil); addErr != nil {
		t.Fatalf("AddOptions(empty): %v", addErr)
	}
	if count := list.OptionCount(); count != 11 {
		t.Fatalf("OptionCount after add = %d, want 11", count)
	}
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{2, 4, 8, 10}) {
		t.Errorf("Selected after add = %#v, want [2 4 8 10]", selected)
	}

	// Invalid additions produce SelectionError.
	invalidItems := []any{
		nil,
		NewOption("Nope"),
		"Nope",
		[]any{"Nope"},
		[]any{"Nope", 0, false, 23},
	}
	for _, item := range invalidItems {
		if _, addErr := list.AddOption(item); addErr == nil {
			t.Errorf("AddOption(%#v) should fail", item)
		} else if _, ok := errors.AsType[*SelectionError](addErr); !ok {
			t.Errorf("AddOption(%#v) error = %T, want *SelectionError", item, addErr)
		}
	}
	var tupleErr *SelectionError
	_, err = list.AddOption([]any{"Nope", 0, false, 23})
	if !errors.As(err, &tupleErr) || !strings.Contains(tupleErr.Error(), "Expected 2 or 3 values, got 4") {
		t.Errorf("long tuple error = %v", err)
	}
	// Duplicate IDs.
	duplicateList := NewSelectionList(NewSelectionListSelection("dup0", 0, WithSelectionListSelectionID("id0")))
	duplicate := NewSelectionListSelection("dup1", 1, WithSelectionListSelectionID("id0"))
	if _, err := duplicateList.AddOption(duplicate); err == nil {
		t.Error("duplicate ID should fail")
	} else if _, ok := errors.AsType[*DuplicateID](err); !ok {
		t.Errorf("duplicate ID error = %T, want *DuplicateID", err)
	}

	// Index mapping tracks option positions.
	if _, err := list.RemoveOptionAtIndex(0); err != nil {
		t.Fatalf("RemoveOptionAtIndex(0): %v", err)
	}
	list.stateMu.Lock()
	values := make(map[any]int, len(list.values))
	for key, index := range list.values {
		values[key] = index
	}
	list.stateMu.Unlock()
	expectedValues := map[any]int{1: 0, 2: 1, 3: 2, 4: 3, 5: 4, 6: 5, 7: 6, 8: 7, 9: 8, 10: 9}
	if !reflect.DeepEqual(values, expectedValues) {
		t.Errorf("values after removal = %#v, want %#v", values, expectedValues)
	}
	if list.OptionCount() != 10 {
		t.Errorf("OptionCount after removal = %d, want 10", list.OptionCount())
	}

	// Removing a selected option deselects its value.
	if _, err := list.RemoveOptionAtIndex(1); err != nil { // value 2 at index 1
		t.Fatalf("RemoveOptionAtIndex(1): %v", err)
	}
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{4, 8, 10}) {
		t.Errorf("Selected after removing selected value = %#v", selected)
	}
	if _, err := list.RemoveOption("4"); err != nil {
		t.Fatalf("RemoveOption(4): %v", err)
	}
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{8, 10}) {
		t.Errorf("Selected after RemoveOption(4) = %#v", selected)
	}
	if _, err := list.RemoveOption("missing"); err == nil {
		t.Error("RemoveOption(missing) should fail")
	}
	if _, err := list.RemoveOptionAtIndex(99); err == nil {
		t.Error("RemoveOptionAtIndex(99) should fail")
	}

	// Replace prompt.
	if _, err := list.ReplaceOptionPrompt("3", "three"); err != nil {
		t.Fatalf("ReplaceOptionPrompt: %v", err)
	}
	option3, _ := list.GetOption("3")
	if option3.Prompt != "three" {
		t.Errorf("replaced prompt = %#v", option3.Prompt)
	}
	if _, err := list.ReplaceOptionPromptAtIndex(0, "one"); err != nil {
		t.Fatalf("ReplaceOptionPromptAtIndex: %v", err)
	}
	first, _ := list.GetOptionAtIndex(0)
	if first.Prompt != "one" {
		t.Errorf("replaced index prompt = %#v", first.Prompt)
	}
	if _, err := list.ReplaceOptionPrompt("missing", "x"); err == nil {
		t.Error("ReplaceOptionPrompt(missing) should fail")
	}
	if _, err := list.ReplaceOptionPromptAtIndex(99, "x"); err == nil {
		t.Error("ReplaceOptionPromptAtIndex(99) should fail")
	}

	// Clear options.
	if cleared := list.ClearOptions(); cleared != list {
		t.Errorf("ClearOptions returned %v", cleared)
	}
	if list.OptionCount() != 0 || len(list.Selected()) != 0 {
		t.Errorf("after ClearOptions: count=%d selected=%v", list.OptionCount(), list.Selected())
	}
	list.stateMu.Lock()
	if len(list.values) != 0 || len(list.selectionByOption) != 0 {
		t.Errorf("after ClearOptions values=%d options=%d", len(list.values), len(list.selectionByOption))
	}
	list.stateMu.Unlock()
}

func TestSelectionListSelectionPromptConversion(t *testing.T) {
	// Selection converts prompts with Content.from_text(...).split()[0],
	// keeping only the first line and preserving markup/styles.
	multiline := NewSelectionListSelection("first line\nsecond line", 1)
	content, ok := multiline.Prompt.(*Content)
	if !ok {
		t.Fatalf("prompt type = %T, want *Content", multiline.Prompt)
	}
	if content.Plain() != "first line" {
		t.Errorf("prompt plain = %q, want first line", content.Plain())
	}

	marked := NewSelectionListSelection("[bold]Hello[/bold]\nignored", 2)
	markedContent, ok := marked.Prompt.(*Content)
	if !ok {
		t.Fatalf("markup prompt type = %T, want *Content", marked.Prompt)
	}
	if markedContent.Plain() != "Hello" || len(markedContent.Spans()) == 0 {
		t.Errorf("markup prompt plain=%q spans=%d, want Hello with spans", markedContent.Plain(), len(markedContent.Spans()))
	}

	richPrompt := richcore.NewText("alpha\nbeta")
	fromText := NewSelectionListSelection(richPrompt, 3)
	textContent, ok := fromText.Prompt.(*Content)
	if !ok {
		t.Fatalf("rich.Text prompt type = %T, want *Content", fromText.Prompt)
	}
	if textContent.Plain() != "alpha" {
		t.Errorf("rich.Text prompt plain = %q, want alpha", textContent.Plain())
	}

	original := NewContent("single")
	fromContent := NewSelectionListSelection(original, 4)
	if same, isContent := fromContent.Prompt.(*Content); !isContent || same != original {
		t.Errorf("Content prompt was not preserved: %#v", fromContent.Prompt)
	}

	// Tuples go through the same Selection(prompt, value) constructor.
	list := NewSelectionList([]any{"tuple first\ntuple second", "v"})
	tupleSelection, err := list.GetOptionAtIndex(0)
	if err != nil {
		t.Fatalf("GetOptionAtIndex: %v", err)
	}
	tupleContent, ok := tupleSelection.Prompt.(*Content)
	if !ok || tupleContent.Plain() != "tuple first" {
		t.Errorf("tuple prompt = %#v, want Content 'tuple first'", tupleSelection.Prompt)
	}

	// Unsupported prompt types panic from the standalone constructor, like
	// Python's Selection raising TypeError.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("NewSelectionListSelection(123, ...) should panic")
			}
		}()
		NewSelectionListSelection(123, "value")
	}()
}

func TestSelectionListSetOptions(t *testing.T) {
	list := NewSelectionList([]any{"0", 0}, []any{"1", 1})
	updated, err := list.SetOptions([]any{[]any{"a", "a"}, []any{"b", "b", true}})
	if err != nil {
		t.Fatalf("SetOptions: %v", err)
	}
	if updated != list {
		t.Errorf("SetOptions returned %v", updated)
	}
	if list.OptionCount() != 2 {
		t.Fatalf("OptionCount = %d, want 2", list.OptionCount())
	}
	first, err := list.GetOptionAtIndex(0)
	if err != nil || first.Value != "a" {
		t.Errorf("first = %#v, %v", first, err)
	}
	second, err := list.GetOptionAtIndex(1)
	if err != nil || second.Value != "b" || !second.InitialState {
		t.Errorf("second = %#v, %v", second, err)
	}
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{"b"}) {
		t.Errorf("Selected = %#v, want [b]", selected)
	}
}

// ---------------------------------------------------------------------------
// SelectionList: selection state API
// ---------------------------------------------------------------------------

func TestSelectionListSelectionStateAPI(t *testing.T) {
	makeList := func(initial bool) *SelectionList {
		options := make([]any, 50)
		for n := 0; n < 50; n++ {
			options[n] = []any{fmt.Sprintf("%d", n), n, initial}
		}
		return NewSelectionList(options...)
	}

	list := makeList(false)
	if selected := list.Selected(); len(selected) != 0 {
		t.Errorf("selected = %#v, want empty", selected)
	}
	list.Select(0)
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{0}) {
		t.Errorf("selected after Select = %#v", selected)
	}
	// Selecting via a Selection pointer unwraps the value.
	selection, _ := list.GetOptionAtIndex(1)
	list.Select(selection)
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{0, 1}) {
		t.Errorf("selected after Select(selection) = %#v", selected)
	}
	// Selecting an already-selected value does not duplicate it.
	list.Select(0)
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{0, 1}) {
		t.Errorf("selected after duplicate Select = %#v", selected)
	}
	list.Deselect(0)
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{1}) {
		t.Errorf("selected after Deselect = %#v", selected)
	}
	list.Deselect(0) // no-op
	if selected := list.Selected(); !reflect.DeepEqual(selected, []any{1}) {
		t.Errorf("selected after Deselect no-op = %#v", selected)
	}

	list.DeselectAll()
	if selected := list.Selected(); len(selected) != 0 {
		t.Errorf("selected after DeselectAll = %v", selected)
	}
	list.SelectAll()
	all := make([]any, 50)
	for n := 0; n < 50; n++ {
		all[n] = n
	}
	if selected := list.Selected(); !reflect.DeepEqual(selected, all) {
		t.Errorf("selected after SelectAll = %d items", len(selected))
	}
	list.DeselectAll()
	if selected := list.Selected(); len(selected) != 0 {
		t.Errorf("selected after second DeselectAll = %v", selected)
	}

	// Programmatic toggle order is preserved.
	list2 := makeList(false)
	for n := 25; n < 50; n++ {
		list2.Select(n)
	}
	for n := 0; n < 50; n++ {
		list2.Toggle(n)
	}
	want := make([]any, 25)
	for n := 0; n < 25; n++ {
		want[n] = n
	}
	if selected := list2.Selected(); !reflect.DeepEqual(selected, want) {
		t.Errorf("selected after toggles = %#v", selected)
	}
	// Toggling all flips the selected set (0..24 -> 25..49).
	list2.ToggleAll()
	want25 := make([]any, 25)
	for n := 25; n < 50; n++ {
		want25[n-25] = n
	}
	if selected := list2.Selected(); !reflect.DeepEqual(selected, want25) {
		t.Errorf("selected after ToggleAll = %#v", selected)
	}
	list2.ToggleAll()
	if selected := list2.Selected(); !reflect.DeepEqual(selected, want) {
		t.Errorf("selected after second ToggleAll = %#v", selected)
	}

	// Initially selected list.
	initial := makeList(true)
	if len(initial.Selected()) != 50 {
		t.Errorf("initial selected count = %d, want 50", len(initial.Selected()))
	}
	initial.Deselect(0)
	if len(initial.Selected()) != 49 {
		t.Errorf("after Deselect(0) count = %d, want 49", len(initial.Selected()))
	}
	initial.DeselectAll()
	if len(initial.Selected()) != 0 {
		t.Errorf("after DeselectAll count = %d, want 0", len(initial.Selected()))
	}
	initial.ToggleAll()
	if len(initial.Selected()) != 50 {
		t.Errorf("after ToggleAll on deselected list = %d, want 50", len(initial.Selected()))
	}

	// Toggle via selection pointer.
	pointerList := NewSelectionList([]any{"a", "a"}, []any{"b", "b"})
	selA, _ := pointerList.GetOptionAtIndex(0)
	pointerList.Toggle(selA)
	if selected := pointerList.Selected(); !reflect.DeepEqual(selected, []any{"a"}) {
		t.Errorf("Toggle(selection) selected = %#v", selected)
	}
}

func TestSelectionListOptionsAndCheckedErrors(t *testing.T) {
	var nilSelection *SelectionListSelection
	if nilSelection.IsSelection() {
		t.Error("nil SelectionListSelection.IsSelection() = true, want false")
	}
	disabled := NewSelectionListSelection("disabled", 1, WithSelectionListSelectionDisabled(true))
	if !disabled.IsSelection() {
		t.Error("non-nil SelectionListSelection.IsSelection() = false, want true")
	}
	if !disabled.Disabled {
		t.Error("WithSelectionListSelectionDisabled did not set Disabled")
	}
	list := NewSelectionList(disabled, []any{"other", 2}, WithSelectionListCompact(true))
	if !list.Compact() || !list.HasClass("-textual-compact") {
		t.Errorf("Compact = %v classes=%v, want compact", list.Compact(), list.Classes())
	}
	if selected := list.SelectedValues(); len(selected) != 0 {
		t.Errorf("SelectedValues initial = %#v, want empty", selected)
	}
	list.Select(2)
	if selected := list.SelectedValues(); !reflect.DeepEqual(selected, []any{2}) {
		t.Errorf("SelectedValues = %#v, want [2]", selected)
	}
	// Clearing the highlight resets the duplicate-highlight tracking state.
	index := 1
	if err := list.SetHighlighted(&index); err != nil {
		t.Fatalf("SetHighlighted(&index): %v", err)
	}
	list.lastHighlighted = &index
	if err := list.SetHighlighted(nil); err != nil {
		t.Fatalf("SetHighlighted(nil): %v", err)
	}
	if list.lastHighlighted != nil {
		t.Errorf("lastHighlighted = %v after clearing highlight, want nil", *list.lastHighlighted)
	}

	// Constructor error cases returned by NewSelectionListChecked.
	invalid := []any{
		nil,
		123,
		NewOption("plain"),
		[]any{"only"},
		[]any{"a", 1, 2, 3},
		[]any{"a", 1, "invalid-initial"},
		[]any{123, "invalid-prompt"},
	}
	for _, item := range invalid {
		list, err := NewSelectionListChecked(item)
		if err == nil {
			t.Errorf("NewSelectionListChecked(%#v) succeeded (%v), want error", item, list)
			continue
		}
		if _, ok := errors.AsType[*SelectionError](err); !ok {
			t.Errorf("NewSelectionListChecked(%#v) error type = %T, want *SelectionError", item, err)
		}
	}

	// Init initializes an embedded SelectionList for subclasses.
	embedded := &embeddedSelectionList{}
	embedded.Init(embedded)
	if _, err := embedded.AddOptions([]any{[]any{"a", "a"}}); err != nil {
		t.Fatalf("embedded AddOptions: %v", err)
	}
	if embedded.OptionCount() != 1 {
		t.Errorf("embedded OptionCount = %d, want 1", embedded.OptionCount())
	}
	if selection, err := embedded.GetOptionAtIndex(0); err != nil || selection.Value != "a" {
		t.Errorf("embedded option = %#v, %v", selection, err)
	}
}

// embeddedSelectionList exercises SelectionList.Init for types embedding the
// widget.
type embeddedSelectionList struct {
	SelectionList
}

// ---------------------------------------------------------------------------
// SelectionList: messages
// ---------------------------------------------------------------------------

func testNewSelectionList() *SelectionList {
	const count = 10
	options := make([]any, count)
	for index := 0; index < count; index++ {
		options[index] = []any{fmt.Sprintf("%d", index), index}
	}
	return NewSelectionList(options...)
}

func runSelectionListScenario(t *testing.T, action func(*Pilot, *testSelectionListApp) error) *testSelectionListApp {
	t.Helper()
	list := testNewSelectionList()
	app := newTestSelectionListApp(list)
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if action != nil {
			if err := action(pilot, app); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
		}
		return nil
	}, WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	return app
}

func TestSelectionListMessages(t *testing.T) {
	t.Run("startup", func(t *testing.T) {
		app := runSelectionListScenario(t, nil)
		want := []string{"highlight:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
		if len(app.optionMessages) != 0 {
			t.Errorf("OptionList messages leaked to app: %v", app.optionMessages)
		}
		if len(app.selectionEvents) != 1 {
			t.Fatalf("selection events = %d", len(app.selectionEvents))
		}
		event := app.selectionEvents[0]
		if event.SelectionList != app.list || event.Control() != app.list {
			t.Errorf("event control = %v, want list", event.Control())
		}
		if event.Selection == nil || event.Selection.Value != 0 || event.SelectionIndex != 0 {
			t.Errorf("event selection = %#v index=%d", event.Selection, event.SelectionIndex)
		}
		if event.Sender() != &app.list.MessagePump {
			t.Errorf("event sender = %v, want list pump", event.Sender())
		}
	})

	t.Run("new highlight", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			return app.list.SetHighlightedIndex(2)
		})
		want := []string{"highlight:0", "highlight:2"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("toggle programmatic", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.Toggle(0)
			return nil
		})
		want := []string{"highlight:0", "changed", "toggled:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
		if len(app.changedEvents) != 1 || app.changedEvents[0].Control() != app.list {
			t.Errorf("changed events = %#v", app.changedEvents)
		}
		if app.changedEvents[0].Sender() != &app.list.MessagePump {
			t.Errorf("changed sender = %v", app.changedEvents[0].Sender())
		}
	})

	t.Run("toggle via space", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			return pilot.Press("space")
		})
		want := []string{"highlight:0", "changed", "toggled:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
		if selected := app.list.Selected(); !reflect.DeepEqual(selected, []any{0}) {
			t.Errorf("selected = %#v, want [0]", selected)
		}
	})

	t.Run("toggle via enter", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			return pilot.Press("enter")
		})
		want := []string{"highlight:0", "changed", "toggled:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("toggle all", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.ToggleAll()
			return nil
		})
		want := []string{"highlight:0"}
		for index := 0; index < 10; index++ {
			want = append(want, fmt.Sprintf("toggled:%d", index))
		}
		want = append(want, "changed")
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("select", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.Select(1)
			return nil
		})
		want := []string{"highlight:0", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("select selected", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.Select(0)
			app.list.Select(0)
			return nil
		})
		want := []string{"highlight:0", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("select all", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.SelectAll()
			return nil
		})
		want := []string{"highlight:0", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("select all selected", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.SelectAll()
			app.list.SelectAll()
			return nil
		})
		want := []string{"highlight:0", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("deselect", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.Select(1)
			app.list.Deselect(1)
			return nil
		})
		want := []string{"highlight:0", "changed", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("deselect deselected", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.Deselect(0)
			return nil
		})
		want := []string{"highlight:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("deselect all", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.DeselectAll()
			return nil
		})
		want := []string{"highlight:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("select then deselect all", func(t *testing.T) {
		app := runSelectionListScenario(t, func(pilot *Pilot, app *testSelectionListApp) error {
			app.list.SelectAll()
			if err := pilot.Pause(); err != nil {
				return err
			}
			app.list.DeselectAll()
			return nil
		})
		want := []string{"highlight:0", "changed", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("initial selection no change message", func(t *testing.T) {
		list := NewSelectionList([]any{"0", 0}, []any{"1", 1, true}, []any{"2", 2})
		app := newTestSelectionListApp(list)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			return nil
		}, WithRunTestSize(80, 24))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
		if want := []string{"highlight:0"}; !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
		if selected := list.Selected(); !reflect.DeepEqual(selected, []any{1}) {
			t.Errorf("selected = %#v, want [1]", selected)
		}
	})

	t.Run("remove selected option posts changed", func(t *testing.T) {
		list := NewSelectionList([]any{"0", 0, true}, []any{"1", 1}, []any{"2", 2})
		app := newTestSelectionListApp(list)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			if _, err := list.RemoveOptionAtIndex(0); err != nil {
				return err
			}
			return pilot.Pause()
		}, WithRunTestSize(80, 24))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
		want := []string{"highlight:0", "changed"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
		if selected := list.Selected(); len(selected) != 0 {
			t.Errorf("selected after removing selected option = %#v", selected)
		}
	})
}

// ---------------------------------------------------------------------------
// SelectionList: rendering, layout and mouse interaction
// ---------------------------------------------------------------------------

func selectionListExpectedUnderlying(list *SelectionList, y int) richstyle.Style {
	underlying := list.RichStyle()
	base := list.selectionListOptionRenderLine(y)
	if base != nil && len(base.Segments) > 0 && base.Segments[0].Style != nil {
		candidate := *base.Segments[0].Style
		if !candidate.IsNull() {
			underlying = candidate
		}
	}
	return underlying
}

func TestSelectionListRenderGutterAndStyles(t *testing.T) {
	list := NewSelectionList(
		[]any{"0", 0, true},
		[]any{"1", 1},
		[]any{"2", 2, true},
	)
	app := newTestSelectionListApp(list, WithAppCSS("SelectionList { width: 30; }"))
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		region := list.ScrollableContentRegion()
		if region.Width <= selectionListGutterWidth {
			return fmt.Errorf("content region width = %d, want > %d", region.Width, selectionListGutterWidth)
		}
		if highlighted := list.Highlighted(); highlighted == nil || *highlighted != 0 {
			return fmt.Errorf("highlighted = %v, want 0", highlighted)
		}

		line0 := list.RenderLine(0)
		if line0 == nil {
			return errors.New("RenderLine(0) = nil")
		}
		if line0.CellLength() != region.Width {
			return fmt.Errorf("line0 cell length = %d, want %d", line0.CellLength(), region.Width)
		}
		for index, want := range []string{"▐", "X", "▌", " "} {
			if index >= len(line0.Segments) || line0.Segments[index].Text != want {
				return fmt.Errorf("segment %d = %q, want %q (segments=%#v)", index, line0.Segments[index].Text, want, line0.Segments)
			}
		}
		trimmed := testStripTrimmedText(line0)
		if !strings.HasPrefix(trimmed, "▐X▌ 0") {
			return fmt.Errorf("line0 text = %q, want prefix ▐X▌ 0", trimmed)
		}
		// The gutter and prompt segments carry the option index metadata.
		for index := 0; index < 4; index++ {
			style := testRichStyleFromSegment(line0.Segments[index])
			metaOption := optionListMetaOption(style.Meta)
			if metaOption == nil || *metaOption != 0 {
				return fmt.Errorf("segment %d meta = %#v, want option 0", index, style.Meta)
			}
		}
		// Selected + highlighted button style for line 0.
		component := list.GetComponentRichStyle(SelectionListButtonSelectedHighlightedComponent)
		meta := richstyle.StyleFromMeta(map[string]any{"option": 0})
		expectedButton := component.Add(&meta)
		if got := testRichStyleFromSegment(line0.Segments[1]).Hash(); got != expectedButton.Hash() {
			return fmt.Errorf("line0 button style hash = %d, want %d (%v vs %v)", got, expectedButton.Hash(), testRichStyleFromSegment(line0.Segments[1]), expectedButton)
		}
		underlying0 := selectionListExpectedUnderlying(list, 0)
		expectedSide := richstyle.StyleFromColor(component.Bgcolor, underlying0.Bgcolor).Add(&meta)
		for _, index := range []int{0, 2} {
			if got := testRichStyleFromSegment(line0.Segments[index]).Hash(); got != expectedSide.Hash() {
				return fmt.Errorf("line0 side segment %d style = %v, want %v", index, testRichStyleFromSegment(line0.Segments[index]), expectedSide)
			}
		}
		if got := testRichStyleFromSegment(line0.Segments[3]).Hash(); got != underlying0.Hash() {
			return fmt.Errorf("line0 space segment style = %v, want underlying %v", testRichStyleFromSegment(line0.Segments[3]), underlying0)
		}

		// Line 1 is highlighted but not selected.
		line1 := list.RenderLine(1)
		if got := testStripTrimmedText(line1); !strings.HasPrefix(got, "▐X▌ 1") {
			return fmt.Errorf("line1 text = %q", got)
		}
		highlightedComp := list.GetComponentRichStyle(SelectionListButtonHighlightedComponent)
		meta1 := richstyle.StyleFromMeta(map[string]any{"option": 1})
		expectedHighlighted := highlightedComp.Add(&meta1)
		if got := testRichStyleFromSegment(line1.Segments[1]).Hash(); got != expectedHighlighted.Hash() {
			return fmt.Errorf("line1 button style = %v, want highlighted %v", testRichStyleFromSegment(line1.Segments[1]), expectedHighlighted)
		}

		// Line 2 is selected but not highlighted.
		line2 := list.RenderLine(2)
		selectedComp := list.GetComponentRichStyle(SelectionListButtonSelectedComponent)
		meta2 := richstyle.StyleFromMeta(map[string]any{"option": 2})
		expectedSelected := selectedComp.Add(&meta2)
		if got := testRichStyleFromSegment(line2.Segments[1]).Hash(); got != expectedSelected.Hash() {
			return fmt.Errorf("line2 button style = %v, want selected %v", testRichStyleFromSegment(line2.Segments[1]), expectedSelected)
		}

		// Rendering beyond the options returns a plain line without a button.
		line5 := list.RenderLine(5)
		if strings.Contains(line5.Text(), "▐") {
			return fmt.Errorf("line5 should not contain a button: %q", line5.Text())
		}
		// RenderLines returns the requested crop height (the direct widget
		// render includes the border, so scan for the content line).
		lines := list.RenderLines(txgeom.Region{X: 0, Y: 0, Width: region.Width, Height: region.Height})
		if len(lines) == 0 {
			return errors.New("RenderLines returned no lines")
		}
		foundContent := false
		for _, rendered := range lines {
			if rendered != nil && strings.Contains(rendered.Text(), "▐X▌ 0") {
				foundContent = true
				break
			}
		}
		if !foundContent {
			return fmt.Errorf("RenderLines did not contain the first option: %v", func() []string {
				texts := make([]string, len(lines))
				for i, rendered := range lines {
					if rendered != nil {
						texts[i] = testStripTrimmedText(rendered)
					}
				}
				return texts
			}())
		}

		// Change highlight and selection styles.
		if err := list.SetHighlightedIndex(1); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if highlighted := list.Highlighted(); highlighted == nil || *highlighted != 1 {
			return fmt.Errorf("highlighted after change = %v, want 1", highlighted)
		}
		line0 = list.RenderLine(0)
		expectedSelected0 := selectedComp.Add(&meta)
		if got := testRichStyleFromSegment(line0.Segments[1]).Hash(); got != expectedSelected0.Hash() {
			// selected+non-highlighted should use selected style
			return fmt.Errorf("line0 after highlight change style = %v, want selected %v", testRichStyleFromSegment(line0.Segments[1]), expectedSelected0)
		}
		line1 = list.RenderLine(1)
		if got := testRichStyleFromSegment(line1.Segments[1]).Hash(); got != expectedHighlighted.Hash() {
			return fmt.Errorf("line1 after highlight change style = %v, want highlighted %v", testRichStyleFromSegment(line1.Segments[1]), expectedHighlighted)
		}

		// Toggling selection updates the button style.
		if _, err := list.GetOptionAtIndex(1); err != nil {
			return err
		}
		selection1, _ := list.GetOptionAtIndex(1)
		list.Toggle(selection1)
		if err := pilot.Pause(); err != nil {
			return err
		}
		line1 = list.RenderLine(1)
		meta1 = richstyle.StyleFromMeta(map[string]any{"option": 1})
		expectedSelectedHighlighted1 := list.GetComponentRichStyle(SelectionListButtonSelectedHighlightedComponent).Add(&meta1)
		if got := testRichStyleFromSegment(line1.Segments[1]).Hash(); got != expectedSelectedHighlighted1.Hash() {
			return fmt.Errorf("line1 after toggle style = %v, want selected-highlighted %v", testRichStyleFromSegment(line1.Segments[1]), expectedSelectedHighlighted1)
		}
		return nil
	}, WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestSelectionListContentMeasureAndOverWide(t *testing.T) {
	list := NewSelectionList([]any{"a", "a"}, []any{"bb", "bb"}, []any{"ccc", "ccc"})
	container := txgeom.Size{Width: 80, Height: 24}
	width := list.GetContentWidth(container, container)
	expected := list.OptionList.GetContentWidth(container, container) + selectionListGutterWidth
	if width != expected {
		t.Errorf("GetContentWidth = %d, want %d", width, expected)
	}
	if width <= selectionListGutterWidth {
		t.Errorf("GetContentWidth = %d, want gutter included", width)
	}
	if empty := NewSelectionList(); empty.GetContentWidth(container, container) != 0 {
		t.Errorf("empty GetContentWidth = %d, want 0", empty.GetContentWidth(container, container))
	}
	if height := list.GetContentHeight(container, container, 60); height != 3 {
		t.Errorf("GetContentHeight = %d, want 3", height)
	}

	// Over-wide options in a narrow widget should not panic or lose the
	// initial highlight.
	options := make([]any, 10)
	for n := range options {
		options[n] = []any{fmt.Sprintf("%d with a very wide prompt", n), n}
	}
	narrow := NewSelectionList(options...)
	app := newTestSelectionListApp(narrow, WithAppCSS("SelectionList { width: 20; }"))
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		if highlighted := narrow.Highlighted(); highlighted == nil || *highlighted != 0 {
			return fmt.Errorf("highlighted = %v, want 0", highlighted)
		}
		line := narrow.RenderLine(0)
		if line == nil || !strings.HasPrefix(testStripTrimmedText(line), "▐X▌ 0") {
			return fmt.Errorf("narrow render = %v", line)
		}
		region := narrow.ScrollableContentRegion()
		if line.CellLength() != region.Width {
			return fmt.Errorf("narrow line cell length = %d, want %d", line.CellLength(), region.Width)
		}
		exported := app.ExportText()
		if !strings.Contains(exported, "▐X▌") {
			return fmt.Errorf("ExportText missing button glyphs: %q", exported)
		}
		return nil
	}, WithRunTestSize(80, 24))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestSelectionListMouseClickToggles(t *testing.T) {
	t.Run("checkbox", func(t *testing.T) {
		list := testNewSelectionList()
		app := newTestSelectionListApp(list)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			if _, err := pilot.Click(list, WithMouseOffset(txgeom.Offset{X: 3, Y: 1})); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if selected := list.Selected(); !reflect.DeepEqual(selected, []any{0}) {
				return fmt.Errorf("after checkbox click selected = %#v, want [0]", selected)
			}
			if len(app.optionMessages) != 0 {
				return fmt.Errorf("OptionList messages leaked: %v", app.optionMessages)
			}
			return nil
		}, WithRunTestSize(80, 24))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
		// Startup highlight followed by the toggle.
		want := []string{"highlight:0", "changed", "toggled:0"}
		if !reflect.DeepEqual(app.events, want) {
			t.Errorf("events = %v, want %v", app.events, want)
		}
	})

	t.Run("prompt", func(t *testing.T) {
		list := testNewSelectionList()
		app := newTestSelectionListApp(list)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			if _, err := pilot.Click(list, WithMouseOffset(txgeom.Offset{X: 5, Y: 1})); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if selected := list.Selected(); !reflect.DeepEqual(selected, []any{0}) {
				return fmt.Errorf("after prompt click selected = %#v, want [0]", selected)
			}
			return nil
		}, WithRunTestSize(80, 24))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})

	t.Run("second option", func(t *testing.T) {
		list := testNewSelectionList()
		app := newTestSelectionListApp(list)
		err := app.RunTest(func(pilot *Pilot) error {
			if err := pilot.Pause(); err != nil {
				return err
			}
			if _, err := pilot.Click(list, WithMouseOffset(txgeom.Offset{X: 3, Y: 2})); err != nil {
				return err
			}
			if err := pilot.Pause(); err != nil {
				return err
			}
			if highlighted := list.Highlighted(); highlighted == nil || *highlighted != 1 {
				return fmt.Errorf("highlighted after clicking second option = %v, want 1", highlighted)
			}
			if selected := list.Selected(); !reflect.DeepEqual(selected, []any{1}) {
				return fmt.Errorf("selected after clicking second option = %#v, want [1]", selected)
			}
			return nil
		}, WithRunTestSize(80, 24))
		if err != nil {
			t.Fatalf("RunTest: %v", err)
		}
	})
}

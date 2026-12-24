package textual

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Shared test helpers (prefixed "osd" to avoid collisions with other files)
// ---------------------------------------------------------------------------

// osdScreen is the default screen for test apps. Its OnIdle behaves like
// Screen.OnIdle except that it never resumes the update timer; tests drive the
// screen's layout/render pass explicitly from osdFlush so timer callbacks can
// never race with widget pumps.
type osdScreen struct {
	Screen
}

func newOSDScreen() *osdScreen {
	screen := &osdScreen{}
	screen.Screen.Init(screen, WithID("_default"))
	return screen
}

func (s *osdScreen) OnIdle(event *Idle) {
	event.PreventDefault()
	s.invokeAndClearCallbacks()
}

// OnScreenResume skips the style refresh and layout that Screen.OnScreenResume
// performs while widget pumps may still be mounting and applying styles. Tests
// run layout and style application deterministically from osdFlush instead.
func (s *osdScreen) OnScreenResume(event *ScreenResume) {
	if event != nil {
		event.PreventDefault()
	}
	s.StackUpdates++
	s.watchStackUpdates()
	s.refreshSelf()
}

// OnResize defers layout until osdFlush instead of rendering inline while
// widget pumps may still be applying styles.
func (s *osdScreen) OnResize(event *Resize) {
	if event == nil {
		return
	}
	event.PreventDefault()
	s.layoutRequired = true
}

func osdScreenBase(screen any) *Screen {
	switch value := screen.(type) {
	case *Screen:
		return value
	case *osdScreen:
		return &value.Screen
	}
	return nil
}

func (a *osdApp) DOMDefaultScreen() any { return newOSDScreen() }

type osdApp struct {
	App
	widgets []any

	mu                sync.Mutex
	highlighted       []string
	selected          []string
	changedValues     []any
	selectDirMessages []string
	fileSelected      []string
	dirSelected       []string
}

func newOSDApp(widgets ...any) *osdApp {
	app := &osdApp{widgets: widgets}
	app.App.Init(app)
	// Pre-build and parse the app stylesheet before widget pumps start so
	// concurrent style lookups during startup do not race on the lazy parse.
	if err := app.appPreludeCSS(); err == nil && app.stylesheet != nil {
		if app.stylesheet.Parse() == nil {
			_, _ = app.stylesheet.RulesMap()
		}
	}
	return app
}

// AutoFocus disables automatic focusing during test startup; tests focus
// widgets explicitly once the app is mounted.
func (a *osdApp) AutoFocus() string { return "" }

func (a *osdApp) Compose() []any {
	// Stop the screen's update timer before startup layouts begin, so tests can
	// drive layout deterministically without racing timer layouts.
	if screen := osdScreenBase(a.Screen()); screen != nil {
		screen.updateTimerRef().Stop()
		// Give the screen its final size up front so ScreenResume does not run
		// a layout/render pass on its own while widget pumps are still starting.
		// Tests drive that layout explicitly from osdFlush instead.
		screen.Widget.size = a.Size()
	}
	return a.widgets
}

func osdOptionLabel(option *Option) string {
	if option == nil {
		return ""
	}
	if text, ok := option.Prompt.(string); ok {
		return text
	}
	if option.ID != nil {
		return *option.ID
	}
	return ""
}

func (a *osdApp) OnOptionListOptionHighlighted(event *OptionListOptionHighlighted) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.highlighted = append(a.highlighted, osdOptionLabel(event.Option))
}

func (a *osdApp) OnOptionListOptionSelected(event *OptionListOptionSelected) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.selected = append(a.selected, osdOptionLabel(event.Option))
}

func (a *osdApp) OnSelectChanged(event *SelectChanged) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.changedValues = append(a.changedValues, event.Value)
}

func (a *osdApp) recordedHighlighted() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.highlighted...)
}

func (a *osdApp) recordedSelected() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.selected...)
}

func (a *osdApp) recordedChanged() []any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]any(nil), a.changedValues...)
}

func (a *osdApp) OnDirectoryTreeFileSelected(event *DirectoryTreeFileSelected) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fileSelected = append(a.fileSelected, event.Path)
}

func (a *osdApp) OnDirectoryTreeDirectorySelected(event *DirectoryTreeDirectorySelected) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dirSelected = append(a.dirSelected, event.Path)
}

func (a *osdApp) recordedFileSelected() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.fileSelected...)
}

func (a *osdApp) recordedDirectorySelected() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.dirSelected...)
}

func (a *osdApp) recordedDirectoryMessages() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.selectDirMessages...)
}

func osdIntValue(value *int) int {
	if value == nil {
		return -1
	}
	return *value
}

func osdOptionPrompt(option *Option) string {
	if option == nil {
		return ""
	}
	if text, ok := option.Prompt.(string); ok {
		return text
	}
	return ""
}

func osdMetaStyle(meta map[string]any) rich.Style {
	return rich.StyleFromMeta(meta)
}

// osdRunApp runs an app composed of widgets and calls fn once mounted.
func osdRunApp(t *testing.T, widgets []any, fn func(app *osdApp, pilot *Pilot)) *osdApp {
	t.Helper()
	app := newOSDApp(widgets...)
	var fnErr error
	err := app.RunTest(func(pilot *Pilot) error {
		osdFlush(t, pilot)
		fn(app, pilot)
		// Drain any queued messages before RunTest shuts the app down.
		osdFlush(t, pilot)
		return fnErr
	}, WithRunTestSize(80, 24))
	if fnErr != nil {
		t.Fatalf("test callback: %v", fnErr)
	}
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	return app
}

// osdPauseScreenTimer stops the screen's update timer goroutine so its layout
// pass can never run concurrently with a test-induced style update. Layout is
// then driven explicitly on the screen pump (by Pilot.Pause/Click).
func osdPauseScreenTimer(pilot *Pilot) {
	if pilot == nil || pilot.App == nil {
		return
	}
	if screen := osdScreenBase(pilot.App.Screen()); screen != nil {
		screen.updateTimerRef().Stop()
	}
}

// osdWaitIdle lets any in-flight work and queued messages settle, then stops
// the screen update timer so future layouts are only performed on the screen
// pump.
func osdWaitIdle(t *testing.T, pilot *Pilot) {
	t.Helper()
	if err := WaitForIdle(pilot.Context(), WithMinSleep(0.05)); err != nil {
		t.Fatalf("wait for idle: %v", err)
	}
	osdPauseScreenTimer(pilot)
}

// osdPress presses keys and then waits for idle, letting any scheduled screen
// refresh finish before the next interaction.
func osdPress(t *testing.T, pilot *Pilot, keys ...string) error {
	t.Helper()
	osdPauseScreenTimer(pilot)
	if err := pilot.Press(keys...); err != nil {
		return err
	}
	osdWaitIdle(t, pilot)
	return nil
}

// osdPump runs fn on the screen's message pump goroutine. Direct widget
// mutations from the RunTest callback would otherwise race with the app's
// layout and render passes.
func osdPump(t *testing.T, pilot *Pilot, fn func()) {
	t.Helper()
	osdPauseScreenTimer(pilot)
	var panicValue any
	err := pilot.runOnScreenPump(pilot.App.Screen(), func() {
		defer func() { panicValue = recover() }()
		fn()
	})
	if panicValue != nil {
		panic(panicValue)
	}
	if err != nil {
		t.Fatalf("run on screen pump: %v", err)
	}
	osdWaitIdle(t, pilot)
}

// osdPumpWidget runs fn on source's own message pump goroutine. Widget
// mutations then serialize with that widget's messages and timers, and
// messages posted by fn carry the widget as sender just as they would when
// called from the main goroutine.
func osdPumpWidget(t *testing.T, pilot *Pilot, source any, fn func()) {
	t.Helper()
	osdPauseScreenTimer(pilot)
	dn := domNodeOf(source)
	if dn == nil {
		t.Fatal("osdPumpWidget: source is not a DOM node")
	}
	var panicValue any
	err := pilotRunOnPump(pilot.Context(), &dn.MessagePump, func() {
		defer func() { panicValue = recover() }()
		fn()
	})
	if panicValue != nil {
		panic(panicValue)
	}
	if err != nil {
		t.Fatalf("osdPumpWidget: %v", err)
	}
	osdWaitIdle(t, pilot)
}

// osdPumpApp runs fn on the app's message pump goroutine. Running widget
// mutations from the app pump serializes style updates with the screen pump
// while keeping messages posted from fn attributable to the app, so they
// bubble all the way to the test app's handlers.
func osdPumpApp(t *testing.T, pilot *Pilot, fn func()) {
	t.Helper()
	if pilot == nil || pilot.App == nil {
		t.Fatal("osdPumpApp: pilot has no app")
	}
	osdPauseScreenTimer(pilot)
	var panicValue any
	err := pilotRunOnPump(pilot.Context(), &pilot.App.MessagePump, func() {
		defer func() { panicValue = recover() }()
		pop := pushActiveMessagePump(&pilot.App.MessagePump)
		defer pop()
		fn()
	})
	if panicValue != nil {
		panic(panicValue)
	}
	if err != nil {
		t.Fatalf("run on app pump: %v", err)
	}
	osdWaitIdle(t, pilot)
}

// ---------------------------------------------------------------------------
// OptionList creation and options API
// ---------------------------------------------------------------------------

func TestOptionListCreationAndIDs(t *testing.T) {
	id3 := "3"
	id4 := "4"
	list := NewOptionList(
		"0",
		NewOption("1"),
		nil,
		NewOption("2", WithOptionDisabled(true)),
		nil,
		NewOption("3", WithOptionID(id3)),
		NewOption("4", WithOptionID(id4), WithOptionDisabled(true)),
	)
	if got := list.OptionCount(); got != 5 {
		t.Fatalf("OptionCount() = %d, want 5", got)
	}
	for index := 0; index < 5; index++ {
		if _, err := list.GetOptionAtIndex(index); err != nil {
			t.Fatalf("GetOptionAtIndex(%d) error: %v", index, err)
		}
	}
	// Negative indexing.
	last, err := list.GetOptionAtIndex(-1)
	if err != nil || osdOptionPrompt(last) != "4" {
		t.Fatalf("GetOptionAtIndex(-1) = %v, %v", last, err)
	}
	// IDs.
	withID, withoutID := 0, 0
	for index := 0; index < list.OptionCount(); index++ {
		option, _ := list.GetOptionAtIndex(index)
		if option.ID == nil {
			withoutID++
		} else {
			withID++
		}
	}
	if withID != 2 || withoutID != 3 {
		t.Fatalf("ids with=%d without=%d, want 2/3", withID, withoutID)
	}
	opt3, err := list.GetOption("3")
	if err != nil || osdOptionPrompt(opt3) != "3" {
		t.Fatalf("GetOption(3) = %v, %v", opt3, err)
	}
	idx, err := list.GetOptionIndex("4")
	if err != nil || idx != 4 {
		t.Fatalf("GetOptionIndex(4) = %d, %v", idx, err)
	}
	if _, err := list.GetOption("missing"); err == nil {
		t.Fatal("GetOption(missing) expected error")
	} else {
		var notExist *OptionDoesNotExist
		if !errors.As(err, &notExist) {
			t.Fatalf("GetOption error = %T, want *OptionDoesNotExist", err)
		}
		var base *OptionListError
		if !errors.As(err, &base) {
			t.Fatalf("GetOption error does not unwrap to *OptionListError")
		}
		if !strings.Contains(err.Error(), "There is no option with an ID of 'missing'") {
			t.Fatalf("unexpected error message: %v", err)
		}
	}
	if _, err := list.GetOptionAtIndex(42); err == nil {
		t.Fatal("GetOptionAtIndex(42) expected error")
	}
	if _, err := list.GetOptionAtIndex(-42); err == nil {
		t.Fatal("GetOptionAtIndex(-42) expected error")
	}
	// Separators mark the previous option as a divider.
	opt0, _ := list.GetOptionAtIndex(0)
	if opt0.IsDivider() {
		t.Error("option 0 should not have a divider")
	}
	opt1, _ := list.GetOptionAtIndex(1)
	if !opt1.IsDivider() {
		t.Error("option 1 should have a divider after separator")
	}
	opt2, _ := list.GetOptionAtIndex(2)
	if !opt2.IsDivider() {
		t.Error("option 2 should have a divider after the second separator")
	}
	// Initial highlight is the first enabled option.
	if got := osdIntValue(list.Highlighted()); got != 0 {
		t.Fatalf("Highlighted() = %d, want 0", got)
	}
	if option := list.HighlightedOption(); option == nil || osdOptionPrompt(option) != "0" {
		t.Fatalf("HighlightedOption() = %v", option)
	}
	if count := len(list.Options()); count != 5 {
		t.Fatalf("len(Options()) = %d, want 5", count)
	}
}

func TestOptionListEmptyAndInitialHighlightDisabled(t *testing.T) {
	empty := NewOptionList()
	if empty.OptionCount() != 0 || empty.Highlighted() != nil {
		t.Fatalf("empty list count=%d highlighted=%v", empty.OptionCount(), empty.Highlighted())
	}
	if empty.HighlightedOption() != nil {
		t.Fatal("HighlightedOption() should be nil for empty list")
	}
	if empty.GetContentWidth(Size{Width: 10, Height: 5}, Size{Width: 10, Height: 5}) != 0 {
		t.Fatal("empty GetContentWidth should be 0")
	}
	// First option disabled: highlight should land on the first enabled one.
	list := NewOptionList(
		NewOption("0", WithOptionDisabled(true)),
		NewOption("1"),
	)
	if got := osdIntValue(list.Highlighted()); got != 1 {
		t.Fatalf("Highlighted() = %d, want 1", got)
	}
	// All disabled: highlight is nil.
	disabled := NewOptionList(
		NewOption("0", WithOptionDisabled(true)),
		NewOption("1", WithOptionDisabled(true)),
	)
	if disabled.Highlighted() != nil {
		t.Fatalf("Highlighted() = %v, want nil", disabled.Highlighted())
	}
}

func TestOptionListAddOptionsAndDuplicates(t *testing.T) {
	list := NewOptionList(
		"0", NewOption("1"), nil, NewOption("2", WithOptionDisabled(true)), nil,
		NewOption("3", WithOptionID("3")), NewOption("4", WithOptionID("4"), WithOptionDisabled(true)),
	)
	if _, err := list.AddOption("more"); err != nil {
		t.Fatalf("AddOption: %v", err)
	}
	if list.OptionCount() != 6 {
		t.Fatalf("count = %d, want 6", list.OptionCount())
	}
	if _, err := list.AddOption(nil); err != nil {
		t.Fatalf("AddOption(nil): %v", err)
	}
	if list.OptionCount() != 6 {
		t.Fatalf("separator should not add an option: %d", list.OptionCount())
	}
	divider, _ := list.GetOptionAtIndex(5)
	if !divider.IsDivider() {
		t.Error("added separator should mark previous option as divider")
	}
	if _, err := list.AddOption(NewOption("even more")); err != nil {
		t.Fatalf("AddOption: %v", err)
	}
	if list.OptionCount() != 7 {
		t.Fatalf("count = %d, want 7", list.OptionCount())
	}
	if _, err := list.AddOptions([]OptionListContent{NewOption("more still"), "Yet more options", "so many options!"}); err != nil {
		t.Fatalf("AddOptions: %v", err)
	}
	if list.OptionCount() != 10 {
		t.Fatalf("count = %d, want 10", list.OptionCount())
	}
	if _, err := list.AddOptions(nil); err != nil {
		t.Fatalf("AddOptions(nil): %v", err)
	}
	if list.OptionCount() != 10 {
		t.Fatalf("count = %d, want 10", list.OptionCount())
	}

	// Duplicate with existing ID does not add the option.
	before := list.OptionCount()
	if _, err := list.AddOption(NewOption("dupe", WithOptionID("3"))); err == nil {
		t.Fatal("expected DuplicateID error")
	} else {
		var dupe *DuplicateID
		if !errors.As(err, &dupe) {
			t.Fatalf("error = %T, want *DuplicateID", err)
		}
		if !strings.Contains(err.Error(), "due to duplicate ID") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if list.OptionCount() != before {
		t.Fatalf("duplicate should not change option count: %d vs %d", list.OptionCount(), before)
	}
	// After the error, non-duplicate IDs can still be added.
	if _, err := list.AddOption(NewOption("Not a dupe", WithOptionID("6"))); err != nil {
		t.Fatalf("AddOption after duplicate: %v", err)
	}
	if _, err := list.AddOption(NewOption("Not a dupe", WithOptionID("7"))); err != nil {
		t.Fatalf("AddOption after duplicate: %v", err)
	}
	// Duplicates within a single batch are rejected before adding anything.
	before = list.OptionCount()
	if _, err := list.AddOptions([]OptionListContent{
		NewOption("dupe", WithOptionID("42")),
		NewOption("dupe", WithOptionID("42")),
	}); err == nil {
		t.Fatal("expected DuplicateID for batch duplicates")
	} else if !strings.Contains(err.Error(), "New options contain duplicated IDs") {
		t.Fatalf("unexpected error: %v", err)
	}
	if list.OptionCount() != before {
		t.Fatalf("batch duplicate should not add options: %d vs %d", list.OptionCount(), before)
	}
}

func TestOptionListOptionsAreAvailableBeforeMount(t *testing.T) {
	option := NewOption("", WithOptionID("some_id"))
	list := NewOptionList(option)
	got, err := list.GetOption("some_id")
	if err != nil {
		t.Fatalf("GetOption: %v", err)
	}
	if got != option {
		t.Fatal("GetOption should return the original option instance")
	}
}

func TestOptionListSetAndClearOptions(t *testing.T) {
	list := NewOptionList("0", "1", "2")
	if _, err := list.SetOptions([]OptionListContent{"foo", "bar"}); err != nil {
		t.Fatalf("SetOptions: %v", err)
	}
	if list.OptionCount() != 2 || osdOptionPrompt(list.options[0]) != "foo" || osdOptionPrompt(list.options[1]) != "bar" {
		t.Fatalf("unexpected options after SetOptions: %v", list.options)
	}
	if list.Highlighted() != nil {
		t.Fatalf("SetOptions should clear highlight, got %v", list.Highlighted())
	}
	if len(list.Options()) != 2 {
		t.Fatalf("Options() length = %d", len(list.Options()))
	}
	list.ClearOptions()
	if list.OptionCount() != 0 || list.Highlighted() != nil {
		t.Fatalf("ClearOptions: count=%d highlighted=%v", list.OptionCount(), list.Highlighted())
	}
	if _, err := list.GetOption("0"); err == nil {
		t.Fatal("old option IDs should be gone after ClearOptions")
	}
	// Adding an option after clear (id stability).
	if _, err := list.AddOption(NewOption("0", WithOptionID("0"))); err != nil {
		t.Fatalf("AddOption: %v", err)
	}
	if option, err := list.GetOption("0"); err != nil || option.ID == nil || *option.ID != "0" {
		t.Fatalf("GetOption after add = %v, %v", option, err)
	}
}

func TestOptionListDisabledOptions(t *testing.T) {
	options := make([]OptionListContent, 0, 10)
	for n := 0; n < 10; n++ {
		options = append(options, NewOption(fmt.Sprint(n), WithOptionID(fmt.Sprint(n))))
	}
	list := NewOptionList(options...)
	for n := 0; n < 10; n++ {
		if list.options[n].Disabled {
			t.Fatalf("option %d should start enabled", n)
		}
	}
	// disable/enable via index
	for n := 0; n < 10; n++ {
		if _, err := list.DisableOptionAtIndex(n); err != nil {
			t.Fatalf("DisableOptionAtIndex(%d): %v", n, err)
		}
		if !list.options[n].Disabled {
			t.Fatalf("option %d should be disabled", n)
		}
		if _, err := list.EnableOptionAtIndex(n); err != nil {
			t.Fatalf("EnableOptionAtIndex(%d): %v", n, err)
		}
		if list.options[n].Disabled {
			t.Fatalf("option %d should be enabled", n)
		}
	}
	// disable/enable via ID
	for n := 0; n < 10; n++ {
		id := fmt.Sprint(n)
		if _, err := list.DisableOption(id); err != nil {
			t.Fatalf("DisableOption(%s): %v", id, err)
		}
		option, _ := list.GetOption(id)
		if !option.Disabled {
			t.Fatalf("option %s should be disabled", id)
		}
		if _, err := list.EnableOption(id); err != nil {
			t.Fatalf("EnableOption(%s): %v", id, err)
		}
		option, _ = list.GetOption(id)
		if option.Disabled {
			t.Fatalf("option %s should be enabled", id)
		}
	}
	// Invalid ID / index.
	if _, err := list.DisableOption("does-not-exist"); err == nil {
		t.Error("DisableOption(unknown) expected error")
	}
	if _, err := list.EnableOption("does-not-exist"); err == nil {
		t.Error("EnableOption(unknown) expected error")
	}
	if _, err := list.DisableOptionAtIndex(4242); err == nil {
		t.Error("DisableOptionAtIndex(4242) expected error")
	}
	if _, err := list.EnableOptionAtIndex(4242); err == nil {
		t.Error("EnableOptionAtIndex(4242) expected error")
	}
	// Disabling the highlighted option moves the highlight to the next enabled.
	list2 := NewOptionList("0", "1", "2")
	if _, err := list2.DisableOptionAtIndex(0); err != nil {
		t.Fatalf("DisableOptionAtIndex: %v", err)
	}
	if got := osdIntValue(list2.Highlighted()); got != 1 {
		t.Fatalf("highlight after disabling index 0 = %d, want 1", got)
	}
}

func TestOptionListRemoveAndReplace(t *testing.T) {
	list := NewOptionList(
		NewOption("0", WithOptionID("0")),
		NewOption("1", WithOptionID("1")),
		NewOption("2", WithOptionID("2")),
	)
	if _, err := list.RemoveOption("1"); err != nil {
		t.Fatalf("RemoveOption: %v", err)
	}
	if list.OptionCount() != 2 {
		t.Fatalf("count = %d, want 2", list.OptionCount())
	}
	if _, err := list.GetOption("1"); err == nil {
		t.Error("removed option ID should be gone")
	}
	if index, err := list.GetOptionIndex("2"); err != nil || index != 1 {
		t.Fatalf("GetOptionIndex(2) = %d, %v; want 1", index, err)
	}
	if _, err := list.RemoveOption("missing"); err == nil {
		t.Error("RemoveOption(missing) expected error")
	}
	if _, err := list.RemoveOptionAtIndex(99); err == nil {
		t.Error("RemoveOptionAtIndex(99) expected error")
	}
	// Removing the highlighted option clamps the highlight.
	list2 := NewOptionList("0", "1", "2")
	_ = list2.SetHighlightedIndex(2)
	if _, err := list2.RemoveOptionAtIndex(2); err != nil {
		t.Fatalf("RemoveOptionAtIndex: %v", err)
	}
	if got := osdIntValue(list2.Highlighted()); got != 1 {
		t.Fatalf("highlight after removing last = %d, want 1", got)
	}
	// Replace prompt.
	if _, err := list.ReplaceOptionPrompt("0", "zero"); err != nil {
		t.Fatalf("ReplaceOptionPrompt: %v", err)
	}
	opt0, _ := list.GetOption("0")
	if osdOptionPrompt(opt0) != "zero" {
		t.Fatalf("prompt = %q, want zero", osdOptionPrompt(opt0))
	}
	if _, err := list.ReplaceOptionPromptAtIndex(1, "two"); err != nil {
		t.Fatalf("ReplaceOptionPromptAtIndex: %v", err)
	}
	opt2, _ := list.GetOptionAtIndex(1)
	if osdOptionPrompt(opt2) != "two" {
		t.Fatalf("prompt = %q, want two", osdOptionPrompt(opt2))
	}
	if _, err := list.ReplaceOptionPrompt("missing", "x"); err == nil {
		t.Error("ReplaceOptionPrompt(missing) expected error")
	}
	if _, err := list.ReplaceOptionPromptAtIndex(99, "x"); err == nil {
		t.Error("ReplaceOptionPromptAtIndex(99) expected error")
	}
}

// ---------------------------------------------------------------------------
// OptionList navigation and messages
// ---------------------------------------------------------------------------

func TestOptionListKeyboardMovement(t *testing.T) {
	list := NewOptionList("1", "2", "3", nil, "4", "5", "6")
	app := osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		if got := osdIntValue(list.Highlighted()); got != 0 {
			t.Errorf("initial highlight = %d, want 0", got)
		}
		osdPump(t, pilot, func() { app.SetFocus(list) })
		steps := []struct {
			key  string
			want int
		}{
			{"down", 1},
			{"end", 5},
			{"down", 0},
			{"up", 5},
			{"home", 0},
			{"pagedown", 5},
			{"pagedown", 5},
			{"pageup", 0},
			{"pageup", 0},
		}
		for _, step := range steps {
			if err := osdPress(t, pilot, step.key); err != nil {
				t.Errorf("press %s: %v", step.key, err)
				continue
			}
			if got := osdIntValue(list.Highlighted()); got != step.want {
				t.Errorf("after %s highlight = %d, want %d", step.key, got, step.want)
			}
		}
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Errorf("press enter: %v", err)
		}
	})
	selected := app.recordedSelected()
	if len(selected) != 1 || selected[0] != "1" {
		t.Fatalf("selected = %v, want [1]", selected)
	}
	highlighted := app.recordedHighlighted()
	if len(highlighted) == 0 || highlighted[0] != "1" {
		t.Fatalf("highlighted messages = %v, want first 1", highlighted)
	}
}

func TestOptionListMovementEmptyAndCleared(t *testing.T) {
	list := NewOptionList("a", "b")
	osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		list.ClearOptions()
		if list.Highlighted() != nil {
			t.Fatalf("highlight after clear = %v, want nil", list.Highlighted())
		}
		osdPump(t, pilot, func() { app.SetFocus(list) })
		for _, key := range []string{"tab", "down", "up", "pagedown", "pageup", "home", "end"} {
			if err := osdPress(t, pilot, key); err != nil {
				t.Fatalf("press %s: %v", key, err)
			}
			if list.Highlighted() != nil {
				t.Fatalf("highlight after %s on cleared list = %v, want nil", key, list.Highlighted())
			}
		}
	})

	// No highlight but options exist: movement selects an appropriate item.
	empty := NewOptionList()
	osdRunApp(t, []any{empty}, func(app *osdApp, pilot *Pilot) {
		for i := 0; i < 100; i++ {
			if _, err := empty.AddOption("test"); err != nil {
				t.Fatalf("AddOption: %v", err)
			}
		}
		osdPump(t, pilot, func() { app.SetFocus(empty) })
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		if got := osdIntValue(empty.Highlighted()); got != 0 {
			t.Errorf("down from no highlight = %d, want 0", got)
		}
		empty.ClearOptions()
		for i := 0; i < 100; i++ {
			_, _ = empty.AddOption("test")
		}
		if err := osdPress(t, pilot, "up"); err != nil {
			t.Fatalf("press up: %v", err)
		}
		if got := osdIntValue(empty.Highlighted()); got != 99 {
			t.Errorf("up from no highlight = %d, want 99", got)
		}
	})
}

func TestOptionListNavigationSkipsDisabled(t *testing.T) {
	list := NewOptionList(
		NewOption("0", WithOptionDisabled(true)),
		NewOption("1"),
		NewOption("2", WithOptionDisabled(true)),
		NewOption("3", WithOptionDisabled(true)),
		NewOption("4"),
		NewOption("5"),
		NewOption("6", WithOptionDisabled(true)),
		NewOption("7"),
		NewOption("8", WithOptionDisabled(true)),
	)
	app := osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(list) })
		for i := 0; i < 5; i++ {
			if err := osdPress(t, pilot, "down"); err != nil {
				t.Fatalf("press down: %v", err)
			}
		}
		for i := 0; i < 5; i++ {
			if err := osdPress(t, pilot, "up"); err != nil {
				t.Fatalf("press up: %v", err)
			}
		}
	})
	got := app.recordedHighlighted()
	want := []string{"1", "4", "5", "7", "1", "4", "1", "7", "5", "4", "1"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("highlighted messages = %v, want %v", got, want)
	}
}

func TestOptionListSelectDisabledOptionDoesNotPost(t *testing.T) {
	list := NewOptionList(
		NewOption("0", WithOptionDisabled(true)),
		NewOption("1"),
	)
	app := osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(list) })
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
	})
	if selected := app.recordedSelected(); len(selected) != 1 || selected[0] != "1" {
		t.Fatalf("selected = %v, want [1]", selected)
	}
	// Selecting with no highlight does nothing.
	empty := NewOptionList()
	app2 := osdRunApp(t, []any{empty}, func(app *osdApp, pilot *Pilot) {
		osdPumpWidget(t, pilot, empty, func() { empty.ActionSelect() })
	})
	if selected := app2.recordedSelected(); len(selected) != 0 {
		t.Fatalf("selected = %v, want empty", selected)
	}
}

func TestOptionListMessageControlAndFields(t *testing.T) {
	list := NewOptionList(NewOption("A", WithOptionID("a")), NewOption("B", WithOptionID("b")))
	selected := NewOptionListOptionSelected(list, list.options[0], 0)
	if selected.OptionID == nil || *selected.OptionID != "a" {
		t.Fatalf("OptionID = %v, want a", selected.OptionID)
	}
	if selected.OptionIndex != 0 || selected.Option != list.options[0] {
		t.Fatalf("unexpected fields: %+v", selected)
	}
	if selected.Control() != list {
		t.Fatal("Control() should return the option list")
	}
	if !selected.Bubble() {
		t.Fatal("OptionSelected should bubble")
	}
	if got := MessageMetaFor(selected).HandlerName; got != "on_option_list_option_selected" {
		t.Fatalf("handler name = %q", got)
	}
	highlighted := NewOptionListOptionHighlighted(list, list.options[1], 1)
	if highlighted.Control() != list {
		t.Fatal("Control() should return the option list")
	}
	if got := MessageMetaFor(highlighted).HandlerName; got != "on_option_list_option_highlighted" {
		t.Fatalf("handler name = %q", got)
	}
}

// ---------------------------------------------------------------------------
// OptionList mouse behavior
// ---------------------------------------------------------------------------

func TestOptionListMouseClickAndHover(t *testing.T) {
	list := NewOptionList(
		NewOption("0"),
		nil,
		NewOption("1"),
	)
	app := osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		contentTop := list.ContentRegion().Y - list.Region().Y
		x := list.ContentRegion().X - list.Region().X + 1
		// Line 0 is option 0; line 1 is the separator; line 2 is option 1.
		if _, err := pilot.Click(list, WithMouseOffsetXY(x, contentTop+2)); err != nil {
			t.Fatalf("Click option 1: %v", err)
		}
		if got := osdIntValue(list.Highlighted()); got != 1 {
			t.Errorf("highlight after click = %d, want 1", got)
		}
		// Clicking the separator should do nothing.
		if _, err := pilot.Click(list, WithMouseOffsetXY(x, contentTop+1)); err != nil {
			t.Fatalf("Click separator: %v", err)
		}
		if got := osdIntValue(list.Highlighted()); got != 1 {
			t.Errorf("highlight after separator click = %d, want 1", got)
		}
	})
	selected := app.recordedSelected()
	if len(selected) != 1 || selected[0] != "1" {
		t.Fatalf("selected = %v, want [1]", selected)
	}
}

func TestOptionListHoverAndLeave(t *testing.T) {
	list := NewOptionList("a", "b", "c")
	osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		contentTop := list.ContentRegion().Y - list.Region().Y
		x := list.ContentRegion().X - list.Region().X + 1
		if _, err := pilot.HoverWidget(list, WithMouseOffsetXY(x, contentTop+1)); err != nil {
			t.Fatalf("Hover option 1: %v", err)
		}
		if got := osdIntValue(list.MouseHoveringOver()); got != 1 {
			t.Errorf("MouseHoveringOver() = %d, want 1", got)
		}
		if _, err := pilot.HoverWidget(list, WithMouseOffsetXY(x, contentTop)); err != nil {
			t.Fatalf("Hover option 0: %v", err)
		}
		if got := osdIntValue(list.MouseHoveringOver()); got != 0 {
			t.Errorf("MouseHoveringOver() = %d, want 0", got)
		}
	})
	// Direct mouse move / leave events.
	list2 := NewOptionList("a", "b")
	osdRunApp(t, []any{list2}, func(app *osdApp, pilot *Pilot) {
		osdPumpWidget(t, pilot, list2, func() {
			style := osdMetaStyle(map[string]any{"option": 1})
			hover := NewMouseMove(list2, 0, 0, 0, 0, 0, false, false, false, nil, nil, &style)
			list2.OnMouseMove(hover)
		})
		if got := osdIntValue(list2.MouseHoveringOver()); got != 1 {
			t.Errorf("MouseHoveringOver() = %d, want 1", got)
		}
		osdPumpWidget(t, pilot, list2, func() {
			list2.OnLeave(NewLeave(list2))
		})
		if list2.MouseHoveringOver() != nil {
			t.Errorf("MouseHoveringOver() = %v after leave, want nil", list2.MouseHoveringOver())
		}
	})
}

func TestOptionListClickDisabledOption(t *testing.T) {
	list := NewOptionList(
		NewOption("0", WithOptionDisabled(true)),
		NewOption("1"),
	)
	app := osdRunApp(t, []any{list}, func(app *osdApp, pilot *Pilot) {
		osdPumpWidget(t, pilot, list, func() {
			style := osdMetaStyle(map[string]any{"option": 0})
			click := NewClick(list, 0, 0, 0, 0, 1, false, false, false, nil, nil, &style)
			list.OnClick(click)
		})
		if got := osdIntValue(list.Highlighted()); got != 1 {
			t.Errorf("highlight after clicking disabled = %d, want 1", got)
		}
	})
	if selected := app.recordedSelected(); len(selected) != 0 {
		t.Fatalf("clicking disabled option selected %v, want none", selected)
	}
}

// ---------------------------------------------------------------------------
// Select
// ---------------------------------------------------------------------------

func osdSelectLabelText(current *SelectCurrent) string {
	if current == nil {
		return ""
	}
	label := current.Label()
	if isSelectNull(label) {
		return "<NULL>"
	}
	return fmt.Sprint(label)
}

func osdSelectLabelViewText(current *SelectCurrent) string {
	if current == nil || current.labelView == nil {
		return ""
	}
	content := current.labelView.Content()
	switch value := content.(type) {
	case string:
		return value
	case *Content:
		return value.Plain()
	default:
		return fmt.Sprint(value)
	}
}

func TestSelectConstructionAndValues(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "One", Value: 1},
		{Prompt: "Two", Value: 2},
	})
	if !selectWidget.AllowBlank() {
		t.Error("AllowBlank() = false, want true")
	}
	if !selectWidget.TypeToSearch() {
		t.Error("TypeToSearch() = false, want true")
	}
	if selectWidget.Prompt() != "Select" {
		t.Errorf("Prompt() = %q, want Select", selectWidget.Prompt())
	}
	if !isSelectNull(selectWidget.Value()) || selectWidget.Selection() != nil {
		t.Errorf("initial Value() = %v, Selection() = %v", selectWidget.Value(), selectWidget.Selection())
	}
	if !selectWidget.IsBlank() {
		t.Error("new Select should be blank")
	}
	if selectWidget.Expanded() {
		t.Error("new Select should not be expanded")
	}
	if selectWidget.Compact() {
		t.Error("new Select should not be compact")
	}
	if SelectNULL != NULL {
		t.Fatal("NULL alias should equal SelectNULL")
	}
	if (&NoSelection{}).String() != "Select.NULL" {
		t.Errorf("NoSelection.String() = %q", (&NoSelection{}).String())
	}

	if err := selectWidget.SetValue(2); err != nil {
		t.Fatalf("SetValue(2): %v", err)
	}
	if selectWidget.Value() != 2 || selectWidget.Selection() != 2 {
		t.Errorf("Value() = %v, Selection() = %v, want 2", selectWidget.Value(), selectWidget.Selection())
	}
	if selectWidget.IsBlank() {
		t.Error("Select should not be blank after SetValue")
	}

	// Invalid values return InvalidSelectValueError.
	if err := selectWidget.SetValue(99); err == nil {
		t.Fatal("SetValue(99) expected error")
	} else {
		var invalid *InvalidSelectValueError
		if !errors.As(err, &invalid) {
			t.Fatalf("error = %T, want *InvalidSelectValueError", err)
		}
		if err.Error() != "Illegal select value 99." {
			t.Errorf("error = %q, want %q", err.Error(), "Illegal select value 99.")
		}
	}
	if selectWidget.Value() != 2 {
		t.Errorf("Value() after failed SetValue = %v, want 2", selectWidget.Value())
	}
	if err := selectWidget.SetValue(nil); err == nil {
		t.Fatal("SetValue(nil) expected error")
	} else if !strings.Contains(err.Error(), "Did you mean to use Select.clear()?") {
		t.Errorf("error = %q, want clear hint", err.Error())
	}
	if err := selectWidget.SetValue("two"); err == nil {
		t.Error("SetValue('two') expected error")
	}
	if err := selectWidget.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if !selectWidget.IsBlank() || selectWidget.Selection() != nil {
		t.Errorf("after Clear: Value=%v Selection=%v", selectWidget.Value(), selectWidget.Selection())
	}

	// Prompt reactive.
	if err := selectWidget.SetPrompt("Choose"); err != nil {
		t.Fatalf("SetPrompt: %v", err)
	}
	if selectWidget.Prompt() != "Choose" {
		t.Errorf("Prompt() = %q, want Choose", selectWidget.Prompt())
	}

	// Initial value option.
	other := NewSelect([]SelectOption{
		{Prompt: "A", Value: "a"},
		{Prompt: "B", Value: "b"},
	}, WithSelectValue("b"), WithSelectPrompt("Pick"))
	if other.Prompt() != "Pick" {
		t.Errorf("Prompt() = %q, want Pick", other.Prompt())
	}
}

func TestSelectAllowBlankFalseAndEmpty(t *testing.T) {
	// Clearing is not allowed when allow_blank is false.
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "One", Value: 1},
		{Prompt: "Two", Value: 2},
	}, WithSelectAllowBlank(false))
	if selectWidget.AllowBlank() {
		t.Error("AllowBlank() should be false")
	}
	if err := selectWidget.Clear(); err == nil {
		t.Fatal("Clear() expected error when allow_blank is false")
	} else {
		var invalid *InvalidSelectValueError
		if !errors.As(err, &invalid) {
			t.Fatalf("error = %T, want *InvalidSelectValueError", err)
		}
		if err.Error() != "Can't clear selection if allow_blank is set to False." {
			t.Errorf("unexpected error: %q", err.Error())
		}
	}

	// Empty options with allow_blank false is an error.
	if _, err := NewSelectChecked(nil, WithSelectAllowBlank(false)); err == nil {
		t.Fatal("NewSelectChecked empty with allow_blank=false expected error")
	} else {
		var empty *EmptySelectError
		if !errors.As(err, &empty) {
			t.Fatalf("error = %T, want *EmptySelectError", err)
		}
		if err.Error() != "Select options cannot be empty if selection can't be blank." {
			t.Errorf("unexpected error: %q", err.Error())
		}
	}
	func() {
		defer func() {
			recovered := recover()
			if recovered == nil {
				t.Fatal("NewSelect empty with allow_blank=false should panic")
			}
			if _, ok := recovered.(*EmptySelectError); !ok {
				t.Fatalf("panic = %T, want *EmptySelectError", recovered)
			}
		}()
		NewSelect(nil, WithSelectAllowBlank(false))
	}()

	// Empty options with allow_blank true is fine.
	empty := NewSelect(nil)
	if !empty.IsBlank() {
		t.Error("empty select with allow_blank should be blank")
	}
	if len(empty.options) != 1 {
		t.Errorf("empty select option count = %d, want 1 (blank)", len(empty.options))
	}
}

func TestSelectFromValues(t *testing.T) {
	selectWidget := NewSelectFromValues([]any{1, 2, 3})
	if len(selectWidget.options) != 4 { // blank + 3
		t.Fatalf("options length = %d, want 4", len(selectWidget.options))
	}
	if selectWidget.options[1].Prompt != "1" || selectWidget.options[3].Value != 3 {
		t.Fatalf("unexpected options: %+v", selectWidget.options)
	}
	if err := selectWidget.SetValue(3); err != nil {
		t.Fatalf("SetValue(3): %v", err)
	}
	if selectWidget.Selection() != 3 {
		t.Errorf("Selection() = %v, want 3", selectWidget.Selection())
	}
}

func TestSelectMountDisplayAndChangedMessages(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "One", Value: 1},
		{Prompt: "Two", Value: 2},
	}, WithID("my-select"))
	app := osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPumpWidget(t, pilot, selectWidget, func() {
			if selectWidget.Current() == nil || selectWidget.Overlay() == nil {
				t.Error("Select did not compose SelectCurrent and SelectOverlay")
				return
			}
			if selectWidget.Overlay().OptionCount() != 3 {
				t.Errorf("overlay option count = %d, want 3 (blank + 2)", selectWidget.Overlay().OptionCount())
			}
			if selectWidget.Overlay().OptionCount() > 0 {
				first, _ := selectWidget.Overlay().GetOptionAtIndex(0)
				if first != nil {
					text, ok := first.Prompt.(*rich.Text)
					if !ok || text.Plain() != "Select" {
						t.Errorf("blank overlay option prompt = %#v, want Text('Select')", first.Prompt)
					}
				}
			}
			current := selectWidget.Current()
			if current.HasValue() {
				t.Error("SelectCurrent should not have a value initially")
			}
			if got := osdSelectLabelViewText(current); got != "Select" {
				t.Errorf("label text = %q, want placeholder Select", got)
			}
			if selectWidget.HasClass("-textual-compact") {
				t.Error("compact class should not be present initially")
			}
			// Set value 2 -> label updates and blank class set, changed message posted.
			if err := selectWidget.SetValue(2); err != nil {
				t.Errorf("SetValue(2): %v", err)
				return
			}
			if got := osdSelectLabelText(current); got != "Two" {
				t.Errorf("current label = %q, want Two", got)
			}
			if got := osdSelectLabelViewText(current); got != "Two" {
				t.Errorf("label view text = %q, want Two", got)
			}
			if !current.HasValue() {
				t.Error("SelectCurrent should have a value")
			}
			if highlighted := selectWidget.Overlay().Highlighted(); highlighted == nil || *highlighted != 2 {
				t.Errorf("overlay highlighted = %v, want 2", highlighted)
			}
			if err := selectWidget.Clear(); err != nil {
				t.Errorf("Clear: %v", err)
				return
			}
			if current.HasValue() {
				t.Error("SelectCurrent should not have a value after Clear")
			}
			if got := osdSelectLabelViewText(current); got != "Select" {
				t.Errorf("label view after clear = %q, want placeholder", got)
			}
			// Prompt changes update the placeholder.
			if err := selectWidget.SetPrompt("Pick one"); err != nil {
				t.Errorf("SetPrompt: %v", err)
				return
			}
			if current.Placeholder() != "Pick one" {
				t.Errorf("placeholder = %q, want Pick one", current.Placeholder())
			}
			if got := osdSelectLabelViewText(current); got != "Pick one" {
				t.Errorf("label view after prompt = %q, want Pick one", got)
			}
			option, err := selectWidget.Overlay().GetOptionAtIndex(0)
			if err != nil {
				t.Errorf("overlay option 0: %v", err)
				return
			}
			if text, ok := option.Prompt.(*rich.Text); !ok || text.Plain() != "Pick one" {
				t.Errorf("overlay blank prompt = %#v, want Text('Pick one')", option.Prompt)
			}
		})
	})
	changed := app.recordedChanged()
	// SetValue(2), Clear() -> SelectNULL.
	if len(changed) != 2 {
		t.Fatalf("changed messages = %v, want 2 entries", changed)
	}
	if changed[0] != 2 || !isSelectNull(changed[1]) {
		t.Fatalf("changed messages = %v, want [2, NULL]", changed)
	}
}

func TestSelectSetOptionsInApp(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{{Prompt: "One", Value: 1}}, WithSelectValue(1))
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPumpWidget(t, pilot, selectWidget, func() {
			if selectWidget.IsBlank() {
				t.Error("expected initial value 1")
				return
			}
			if err := selectWidget.SetOptions([]SelectOption{{Prompt: "A", Value: "a"}, {Prompt: "B", Value: "b"}}); err != nil {
				t.Errorf("SetOptions: %v", err)
				return
			}
			if !selectWidget.IsBlank() {
				t.Errorf("SetOptions should reset selection to blank, got %v", selectWidget.Value())
			}
			if selectWidget.Overlay().OptionCount() != 3 {
				t.Errorf("overlay option count = %d, want 3", selectWidget.Overlay().OptionCount())
			}
			if err := selectWidget.SetValue("b"); err != nil {
				t.Errorf("SetValue(b): %v", err)
				return
			}
			if selectWidget.Selection() != "b" {
				t.Errorf("Selection() = %v, want b", selectWidget.Selection())
			}
		})
	})
}

func TestSelectExpandOverlayAndChoose(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "One", Value: 1},
		{Prompt: "Two", Value: 2},
	})
	app := osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(selectWidget) })
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		if !selectWidget.Expanded() {
			t.Fatal("Enter should expand the overlay")
		}
		if !selectWidget.HasClass("-expanded") {
			t.Error("expanded Select should have -expanded class")
		}
		overlay := selectWidget.Overlay()
		if !overlay.HasFocus() {
			t.Error("overlay should be focused when expanded")
		}
		// The first option (blank) is highlighted by ActionShowOverlay.
		if highlighted := overlay.Highlighted(); highlighted == nil || *highlighted != 0 {
			t.Errorf("overlay highlighted = %v, want 0", highlighted)
		}
		// Move down twice to "Two" (index 2) and select it.
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		if got := osdIntValue(overlay.Highlighted()); got != 1 {
			t.Fatalf("after down highlighted = %d, want 1", got)
		}
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		if got := osdIntValue(overlay.Highlighted()); got != 2 {
			t.Fatalf("after down highlighted = %d, want 2", got)
		}
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		if selectWidget.Value() != 2 {
			t.Errorf("Value() = %v, want 2", selectWidget.Value())
		}
		if selectWidget.Expanded() {
			t.Error("Select should collapse after choosing an option")
		}
		if selectWidget.HasClass("-expanded") {
			t.Error("-expanded class should be removed")
		}
		if !selectWidget.HasFocus() {
			t.Error("focus should return to the Select")
		}
	})
	if changed := app.recordedChanged(); len(changed) != 1 || changed[0] != 2 {
		t.Fatalf("changed = %v, want [2]", changed)
	}
	if selected := app.recordedSelected(); len(selected) != 0 {
		t.Fatalf("OptionList.OptionSelected leaked to app: %v", selected)
	}
}

func TestSelectEscapeDismissesOverlay(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{{Prompt: "One", Value: 1}})
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(selectWidget) })
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		if !selectWidget.Expanded() {
			t.Fatal("Down should expand the overlay")
		}
		if err := osdPress(t, pilot, "escape"); err != nil {
			t.Fatalf("press escape: %v", err)
		}
		if selectWidget.Expanded() {
			t.Error("Escape should dismiss the overlay")
		}
		if !selectWidget.HasFocus() {
			t.Error("focus should return to Select after Escape")
		}
	})
}

func TestSelectOverlayTypeToSearch(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "One", Value: 1},
		{Prompt: "Two", Value: 2},
	})
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(selectWidget) })
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		overlay := selectWidget.Overlay()
		if err := osdPress(t, pilot, "t"); err != nil {
			t.Fatalf("press t: %v", err)
		}
		if overlay.SearchQuery() != "t" {
			t.Errorf("search query = %q, want t", overlay.SearchQuery())
		}
		if got := osdIntValue(overlay.Highlighted()); got != 2 {
			t.Errorf("highlight after typing t = %d, want 2 (Two)", got)
		}
		// Characters are consumed.
		character := "a"
		if !overlay.CheckConsumeKey("a", &character) {
			t.Error("CheckConsumeKey('a') should be true")
		}
		control := "\x01"
		if overlay.CheckConsumeKey("ctrl+a", &control) {
			t.Error("CheckConsumeKey(control) should be false")
		}
		if overlay.CheckConsumeKey("a", nil) {
			t.Error("CheckConsumeKey(nil) should be false")
		}
	})
}

func TestSelectNoTypeToSearchOverlay(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "One", Value: 1},
		{Prompt: "Two", Value: 2},
	}, WithSelectTypeToSearch(false))
	if selectWidget.TypeToSearch() {
		t.Error("TypeToSearch() should be false")
	}
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(selectWidget) })
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		overlay := selectWidget.Overlay()
		if overlay.TypeToSearch() {
			t.Error("overlay TypeToSearch() should be false")
		}
		if err := osdPress(t, pilot, "t"); err != nil {
			t.Fatalf("press t: %v", err)
		}
		if overlay.SearchQuery() != "" {
			t.Errorf("search query = %q, want empty", overlay.SearchQuery())
		}
		character := "t"
		if overlay.CheckConsumeKey("t", &character) {
			t.Error("CheckConsumeKey should be false when type_to_search is disabled")
		}
	})
}

func TestSelectClickCurrentTogglesOverlay(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{{Prompt: "One", Value: 1}, {Prompt: "Two", Value: 2}})
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(selectWidget) })
		current := selectWidget.Current()
		x := current.ContentRegion().X - current.Region().X
		y := current.ContentRegion().Y - current.Region().Y
		if _, err := pilot.Click(current, WithMouseOffsetXY(x, y)); err != nil {
			t.Fatalf("Click SelectCurrent: %v", err)
		}
		if !selectWidget.Expanded() {
			t.Error("clicking SelectCurrent should expand the overlay")
		}
		if err := osdPress(t, pilot, "escape"); err != nil {
			t.Fatalf("press escape: %v", err)
		}
		if selectWidget.Expanded() {
			t.Error("Escape should collapse the overlay")
		}
		if _, err := pilot.Click(current, WithMouseOffsetXY(x, y)); err != nil {
			t.Fatalf("Click SelectCurrent: %v", err)
		}
		if !selectWidget.Expanded() {
			t.Error("clicking SelectCurrent again should expand the overlay")
		}
	})
	// Clicking directly on SelectCurrent while expanded toggles the overlay.
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		_ = pilot
		osdPump(t, pilot, func() {
			selectWidget.SetExpanded(false)
			event := NewClick(selectWidget.Current(), 0, 0, 0, 0, 1, false, false, false, nil, nil, nil)
			selectWidget.Current().OnClick(event)
		})
	})
}

func TestSelectClickSelectAndOption(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{
		{Prompt: "0", Value: 0},
		{Prompt: "1", Value: 1},
		{Prompt: "2", Value: 2},
	})
	app := osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		osdPump(t, pilot, func() { app.SetFocus(selectWidget) })
		if _, err := pilot.Click(selectWidget); err != nil {
			t.Fatalf("Click Select: %v", err)
		}
		if !selectWidget.Expanded() {
			t.Fatal("clicking Select should expand the overlay")
		}
		overlay := selectWidget.Overlay()
		if _, err := pilot.Click(overlay, WithMouseOffsetXY(2, 3)); err != nil {
			t.Fatalf("Click Overlay option 1: %v", err)
		}
		if got := osdIntValue(overlay.Highlighted()); got != 2 {
			t.Errorf("overlay highlight after click = %d, want 2", got)
		}
		if selectWidget.Value() != 1 {
			t.Errorf("Value after click = %v, want 1", selectWidget.Value())
		}
		if selectWidget.Expanded() {
			t.Error("Select should collapse after selecting an option with the mouse")
		}
		// Re-open and choose the next option.
		if _, err := pilot.Click(selectWidget); err != nil {
			t.Fatalf("Click Select: %v", err)
		}
		if _, err := pilot.Click(overlay, WithMouseOffsetXY(2, 4)); err != nil {
			t.Fatalf("Click Overlay option 2: %v", err)
		}
		if selectWidget.Value() != 2 {
			t.Errorf("Value after second click = %v, want 2", selectWidget.Value())
		}
	})
	changed := app.recordedChanged()
	if len(changed) != 2 || changed[0] != 1 || changed[1] != 2 {
		t.Fatalf("changed = %v, want [1 2]", changed)
	}
}

func TestSelectCompactPropagation(t *testing.T) {
	selectWidget := NewSelect([]SelectOption{{Prompt: "One", Value: 1}})
	osdRunApp(t, []any{selectWidget}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPumpWidget(t, pilot, selectWidget, func() {
			if selectWidget.HasClass("-textual-compact") {
				t.Error("compact class should not be present initially")
			}
			if err := selectWidget.SetCompact(true); err != nil {
				t.Errorf("SetCompact: %v", err)
				return
			}
			if !selectWidget.HasClass("-textual-compact") {
				t.Error("compact class should be present after SetCompact(true)")
			}
			if selectWidget.Overlay() == nil || !selectWidget.Overlay().Compact() {
				t.Error("overlay compact should follow Select.compact")
			}
			if err := selectWidget.SetCompact(false); err != nil {
				t.Errorf("SetCompact: %v", err)
				return
			}
			if selectWidget.HasClass("-textual-compact") {
				t.Error("compact class should be removed")
			}
			if selectWidget.Overlay().Compact() {
				t.Error("overlay compact should be false")
			}
		})
	})
	// Initial compact is propagated when composed.
	compact := NewSelect([]SelectOption{{Prompt: "One", Value: 1}}, WithSelectCompact(true))
	osdRunApp(t, []any{compact}, func(app *osdApp, pilot *Pilot) {
		_ = pilot
		if !compact.Compact() || !compact.HasClass("-textual-compact") {
			t.Error("initial compact should be applied")
		}
		if compact.Overlay() == nil || !compact.Overlay().Compact() {
			t.Error("overlay should start compact")
		}
	})
}

func TestSelectOverlayDismissMessageAndHandlers(t *testing.T) {
	list := make([]SelectOption, 0)
	selectWidget := NewSelect(list)
	changed := NewSelectChanged(selectWidget, 5)
	if changed.Control() != selectWidget || changed.Value != 5 {
		t.Fatalf("unexpected SelectChanged: %+v", changed)
	}
	if got := MessageMetaFor(changed).HandlerName; got != "on_select_changed" {
		t.Errorf("Changed handler name = %q", got)
	}
	if !changed.Bubble() {
		t.Error("SelectChanged should bubble")
	}
	if got := MessageMetaFor(NewSelectCurrentToggle()).HandlerName; got != "on_select_current_toggle" {
		t.Errorf("Toggle handler name = %q", got)
	}
	if got := MessageMetaFor(NewSelectOverlayDismiss(true)).HandlerName; got != "on_select_overlay_dismiss" {
		t.Errorf("Dismiss handler name = %q", got)
	}
	update := NewSelectOverlayUpdateSelection(3)
	if got := MessageMetaFor(update).HandlerName; got != "on_select_overlay_update_selection" {
		t.Errorf("UpdateSelection handler name = %q", got)
	}
	if update.OptionIndex != 3 {
		t.Errorf("OptionIndex = %d, want 3", update.OptionIndex)
	}
	dismiss := NewSelectOverlayDismiss(true)
	if !dismiss.LostFocus {
		t.Error("LostFocus should be true")
	}
	overlay := NewSelectOverlay()
	if got := overlay.DOMBindings(); len(got) != 1 {
		t.Errorf("SelectOverlay bindings = %v, want 1", got)
	}
	// Simulate messages updating the selection directly.
	app := newOSDApp(selectWidget)
	_ = app
	selectWidget.options = []SelectOption{{Prompt: "A", Value: "a"}, {Prompt: "B", Value: "b"}}
	selectWidget.legalValues = []any{"a", "b"}
	selectWidget.OnSelectOverlayUpdateSelection(NewSelectOverlayUpdateSelection(1))
	if selectWidget.Value() != "b" {
		t.Errorf("Value() after UpdateSelection = %v, want b", selectWidget.Value())
	}
	selectWidget.OnSelectOverlayDismiss(NewSelectOverlayDismiss(true))
	if selectWidget.Expanded() {
		t.Error("dismiss should collapse")
	}
}

func TestSelectCurrentDirectUpdateAndClick(t *testing.T) {
	current := NewSelectCurrent("Placeholder")
	if current.Placeholder() != "Placeholder" {
		t.Errorf("Placeholder() = %q", current.Placeholder())
	}
	if current.HasValue() {
		t.Error("new SelectCurrent should not have a value")
	}
	current.Update(SelectNULL)
	if current.HasValue() {
		t.Error("Update(NULL) should not have a value")
	}
	current.Update("hello")
	if !current.HasValue() {
		t.Error("Update('hello') should have a value")
	}
	if got := current.Label(); got != "hello" {
		t.Errorf("Label() = %v, want hello", got)
	}
	if err := current.SetHasValue(false); err != nil {
		t.Fatalf("SetHasValue: %v", err)
	}
	if current.HasValue() {
		t.Error("HasValue should be false")
	}
	toggle := NewSelectCurrentToggle()
	if toggle.Bubble() != true {
		t.Error("SelectCurrentToggle should bubble")
	}
}

// ---------------------------------------------------------------------------
// DirectoryTree
// ---------------------------------------------------------------------------

func osdWriteFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func osdMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

type osdBlockedPump struct {
	entered chan struct{}
	release chan struct{}
	done    chan struct{}
}

// osdBlockWidgetPumps parks every mounted widget pump while the screen
// performs a layout/render pass. Widget pumps run compose/mount/idle work (and
// apply styles) on their own goroutines; the screen pump's render pass reads
// and writes the same widget style caches. Parking the widget pumps around the
// render keeps those two passes from racing. The screen pump itself is never
// parked because it is the pump running the render pass.
func osdBlockWidgetPumps(t *testing.T, pilot *Pilot) []*osdBlockedPump {
	t.Helper()
	screen := pilot.App.Screen()
	if screen == nil {
		return nil
	}
	screenPump := screenPumpOf(screen)
	var pumps []*MessagePump
	seen := map[*MessagePump]bool{}
	for _, node := range screenWalkWithSelf(screen) {
		dn := domNodeOf(node)
		if dn == nil {
			continue
		}
		pump := &dn.MessagePump
		if pump == screenPump || !pump.IsRunning() || seen[pump] {
			continue
		}
		seen[pump] = true
		pumps = append(pumps, pump)
	}
	blocks := make([]*osdBlockedPump, 0, len(pumps))
	for _, pump := range pumps {
		block := &osdBlockedPump{
			entered: make(chan struct{}),
			release: make(chan struct{}),
			done:    make(chan struct{}),
		}
		blocks = append(blocks, block)
		go func(p *MessagePump, b *osdBlockedPump) {
			defer close(b.done)
			_ = pilotRunOnPump(pilot.Context(), p, func() {
				close(b.entered)
				<-b.release
			})
		}(pump, block)
	}
	for _, block := range blocks {
		select {
		case <-block.entered:
		case <-block.done:
			osdReleaseBlockedPumps(blocks)
			t.Fatal("widget pump exited before it could be parked")
		case <-time.After(5 * time.Second):
			osdReleaseBlockedPumps(blocks)
			t.Fatal("timed out parking widget pump")
		}
	}
	return blocks
}

func osdReleaseBlockedPumps(blocks []*osdBlockedPump) {
	for _, block := range blocks {
		close(block.release)
	}
	for _, block := range blocks {
		<-block.done
	}
}

// osdFlush waits until all widget message pumps (including the directory tree)
// have processed queued messages.
func osdFlush(t *testing.T, pilot *Pilot) {
	t.Helper()
	// Wait for queued messages, let widgets finish idle work (e.g. Tree's
	// on_idle line rebuild) before rendering, then run the screen timer update
	// on the screen pump and allow any follow-up idle work to settle.
	if _, err := pilot.WaitForScreen(PilotWaitForScreenTimeout); err != nil {
		t.Fatalf("wait for screen: %v", err)
	}
	if err := WaitForIdle(pilot.Context(), WithMinSleep(0.15)); err != nil {
		t.Fatalf("wait for idle: %v", err)
	}
	if screen := osdScreenBase(pilot.App.Screen()); screen != nil {
		appScreen := pilot.App.Screen()
		if err := pilot.runOnScreenPump(appScreen, func() { screen.layoutRequired = true }); err != nil {
			t.Fatalf("force layout: %v", err)
		}
	}
	blocks := osdBlockWidgetPumps(t, pilot)
	err := pilot.timerUpdate()
	osdReleaseBlockedPumps(blocks)
	if err != nil {
		t.Fatalf("timer update: %v", err)
	}
	if err := WaitForIdle(pilot.Context(), WithMinSleep(0.05)); err != nil {
		t.Fatalf("wait for idle: %v", err)
	}
}

func osdChildLabels(node *TreeNode) []string {
	if node == nil {
		return nil
	}
	children := node.Children()
	labels := make([]string, len(children))
	for index, child := range children {
		if label := child.Label(); label != nil {
			labels[index] = label.Plain()
		}
	}
	return labels
}

func osdFindChild(t *testing.T, node *TreeNode, label string) *TreeNode {
	t.Helper()
	for _, child := range node.Children() {
		if child.Label() != nil && child.Label().Plain() == label {
			return child
		}
	}
	t.Fatalf("child %q not found in %v", label, osdChildLabels(node))
	return nil
}

type osdFilterTree struct {
	DirectoryTree
	filter func([]string) []string
}

func (f *osdFilterTree) FilterPaths(paths []string) []string {
	if f.filter != nil {
		return f.filter(paths)
	}
	return paths
}

func TestDirectoryTreeBuildsSortedChildren(t *testing.T) {
	tmp := t.TempDir()
	osdMkdir(t, filepath.Join(tmp, "sub"))
	osdWriteFile(t, filepath.Join(tmp, "sub", "inside.txt"))
	osdWriteFile(t, filepath.Join(tmp, "b.txt"))
	osdWriteFile(t, filepath.Join(tmp, "A.txt"))
	osdWriteFile(t, filepath.Join(tmp, ".hidden"))

	tree := NewDirectoryTree(tmp, WithID("dirs"))
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		if tree.ID() != "dirs" {
			t.Errorf("ID() = %q, want dirs", tree.ID())
		}
		if tree.Path() != tmp {
			t.Errorf("Path() = %q, want %q", tree.Path(), tmp)
		}
		root := tree.Root
		if root == nil {
			t.Fatal("root is nil")
		}
		if !root.IsExpanded() {
			t.Error("root should be expanded after loading")
		}
		if !root.AllowExpand() {
			t.Error("root should allow expanding")
		}
		entry, ok := root.Data.(*DirEntry)
		if !ok || entry == nil {
			t.Fatalf("root.Data = %#v, want *DirEntry", root.Data)
		}
		if entry.Path != tmp || !entry.Loaded {
			t.Errorf("root entry = %+v, want path %q loaded", entry, tmp)
		}
		if got := root.Label().Plain(); got != filepath.Base(tmp) {
			t.Errorf("root label = %q, want %q", got, filepath.Base(tmp))
		}
		want := []string{"sub", ".hidden", "A.txt", "b.txt"}
		if got := osdChildLabels(root); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("children = %v, want %v", got, want)
		}
		sub := root.Children()[0]
		if !sub.AllowExpand() {
			t.Error("directory child should allow expanding")
		}
		if len(sub.Children()) != 0 {
			t.Errorf("directory child should not be loaded before expanding, got %v", osdChildLabels(sub))
		}
		file := root.Children()[1]
		if file.AllowExpand() {
			t.Error("file child should not allow expanding")
		}
		if got := tree.CursorLine(); got != 0 {
			t.Errorf("initial cursor line = %d, want 0", got)
		}
		if tree.CursorNode() != root {
			t.Errorf("initial cursor node = %v, want root", tree.CursorNode())
		}
		// Expanding the directory loads its children.
		osdPumpWidget(t, pilot, tree, func() { sub.Expand() })
		osdFlush(t, pilot)
		if got := osdChildLabels(sub); len(got) != 1 || got[0] != "inside.txt" {
			t.Errorf("sub children = %v, want [inside.txt]", got)
		}
		subEntry := sub.Data.(*DirEntry)
		if !subEntry.Loaded {
			t.Error("sub entry should be marked loaded")
		}
	})
}

func TestDirectoryTreeSelectionMessages(t *testing.T) {
	tmp := t.TempDir()
	hello := filepath.Join(tmp, "hello.txt")
	osdWriteFile(t, hello)
	tree := NewDirectoryTree(tmp)
	app := osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPump(t, pilot, func() { app.SetFocus(tree) })
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		if got := tree.CursorLine(); got != 1 {
			t.Fatalf("cursor line after down = %d, want 1", got)
		}
		node := tree.CursorNode()
		if node == nil || node.Label().Plain() != "hello.txt" {
			t.Fatalf("cursor node = %v, want hello.txt", node)
		}
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		osdFlush(t, pilot)
	})
	files := app.recordedFileSelected()
	if len(files) != 1 || files[0] != hello {
		t.Fatalf("file selected = %v, want [%s]", files, hello)
	}
	if dirs := app.recordedDirectorySelected(); len(dirs) != 0 {
		t.Fatalf("directory selected = %v, want none", dirs)
	}
}

func TestDirectoryTreeDirectorySelectedMessages(t *testing.T) {
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "subdir")
	osdMkdir(t, sub)
	osdWriteFile(t, filepath.Join(sub, "hello.txt"))
	tree := NewDirectoryTree(tmp)
	app := osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPump(t, pilot, func() { app.SetFocus(tree) })
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		osdFlush(t, pilot)
		// Selecting the subdirectory again posts another message.
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter again: %v", err)
		}
		osdFlush(t, pilot)
		node := tree.Root.Children()[0]
		if len(node.Children()) != 1 || node.Children()[0].Label().Plain() != "hello.txt" {
			t.Errorf("expanded subdir children = %v, want [hello.txt]", osdChildLabels(node))
		}
	})
	dirs := app.recordedDirectorySelected()
	want := []string{sub, sub}
	if len(dirs) != 2 || dirs[0] != want[0] || dirs[1] != want[1] {
		t.Fatalf("directory selected = %v, want %v", dirs, want)
	}
	if files := app.recordedFileSelected(); len(files) != 0 {
		t.Fatalf("file selected = %v, want none", files)
	}

	// Selecting the root posts a DirectorySelected message for the root path.
	rootTree := NewDirectoryTree(tmp)
	rootApp := osdRunApp(t, []any{rootTree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPump(t, pilot, func() { app.SetFocus(rootTree) })
		if err := osdPress(t, pilot, "enter"); err != nil {
			t.Fatalf("press enter: %v", err)
		}
		osdFlush(t, pilot)
	})
	if dirs := rootApp.recordedDirectorySelected(); len(dirs) != 1 || dirs[0] != tmp {
		t.Fatalf("root directory selected = %v, want [%s]", dirs, tmp)
	}
}

func TestDirectoryTreeSpaceTogglesNode(t *testing.T) {
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "subdir")
	osdMkdir(t, sub)
	osdWriteFile(t, filepath.Join(sub, "inside.txt"))
	tree := NewDirectoryTree(tmp)
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		osdPump(t, pilot, func() { app.SetFocus(tree) })
		if err := osdPress(t, pilot, "down"); err != nil {
			t.Fatalf("press down: %v", err)
		}
		node := tree.CursorNode()
		if node == nil || node.Label().Plain() != "subdir" {
			t.Fatalf("cursor node = %v, want subdir", node)
		}
		if err := osdPress(t, pilot, "space"); err != nil {
			t.Fatalf("press space: %v", err)
		}
		osdFlush(t, pilot)
		if !node.IsExpanded() {
			t.Error("space should expand the directory node")
		}
		if got := osdChildLabels(node); len(got) != 1 || got[0] != "inside.txt" {
			t.Errorf("node children = %v, want [inside.txt]", got)
		}
		if err := osdPress(t, pilot, "space"); err != nil {
			t.Fatalf("press space again: %v", err)
		}
		osdFlush(t, pilot)
		if node.IsExpanded() {
			t.Error("space again should collapse the node")
		}
	})
}

func TestDirectoryTreeReloadNode(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "parentdir")
	osdMkdir(t, parent)
	osdWriteFile(t, filepath.Join(parent, "log.txt"))
	tree := NewDirectoryTree(tmp)
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		if got := osdChildLabels(tree.Root); len(got) != 1 || got[0] != "parentdir" {
			t.Fatalf("root children = %v, want [parentdir]", got)
		}
		node := osdFindChild(t, tree.Root, "parentdir")
		osdPumpWidget(t, pilot, tree, func() { node.Expand() })
		osdFlush(t, pilot)
		if got := osdChildLabels(node); len(got) != 1 || got[0] != "log.txt" {
			t.Fatalf("parentdir children = %v, want [log.txt]", got)
		}
		// Add a new file after loading.
		osdWriteFile(t, filepath.Join(parent, "hello.txt"))
		// Collapsing and expanding without reloading must not pick up the new file.
		osdPumpWidget(t, pilot, tree, func() { node.Collapse() })
		osdFlush(t, pilot)
		osdPumpWidget(t, pilot, tree, func() { node.Expand() })
		osdFlush(t, pilot)
		if got := osdChildLabels(node); len(got) != 1 || got[0] != "log.txt" {
			t.Fatalf("without reload children = %v, want [log.txt]", got)
		}
		// Reloading the node picks up the new file and keeps it expanded.
		osdPumpWidget(t, pilot, tree, func() { tree.ReloadNode(node) })
		osdFlush(t, pilot)
		if got := osdChildLabels(node); strings.Join(got, ",") != "hello.txt,log.txt" {
			t.Errorf("after reload children = %v, want [hello.txt log.txt]", got)
		}
		if !node.IsExpanded() {
			t.Error("reload should preserve expanded state")
		}
	})
}

func TestDirectoryTreeReloadOtherNodeUnaffected(t *testing.T) {
	tmp := t.TempDir()
	reloaded := filepath.Join(tmp, "parentdir")
	other := filepath.Join(tmp, "otherdir")
	osdMkdir(t, reloaded)
	osdMkdir(t, other)
	osdWriteFile(t, filepath.Join(reloaded, "log.txt"))
	osdWriteFile(t, filepath.Join(other, "demo.txt"))
	tree := NewDirectoryTree(tmp)
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		if got := osdChildLabels(tree.Root); strings.Join(got, ",") != "otherdir,parentdir" {
			t.Fatalf("root children = %v, want [otherdir parentdir]", got)
		}
		otherNode := osdFindChild(t, tree.Root, "otherdir")
		node := osdFindChild(t, tree.Root, "parentdir")
		osdPumpWidget(t, pilot, tree, func() {
			otherNode.Expand()
			node.Expand()
		})
		osdFlush(t, pilot)
		if got := osdChildLabels(otherNode); len(got) != 1 || got[0] != "demo.txt" {
			t.Fatalf("otherdir children = %v, want [demo.txt]", got)
		}
		osdWriteFile(t, filepath.Join(other, "unseen.txt"))
		osdPumpWidget(t, pilot, tree, func() {
			tree.ReloadNode(node)
			node.Collapse()
			node.Expand()
			otherNode.Collapse()
			otherNode.Expand()
		})
		osdFlush(t, pilot)
		if got := osdChildLabels(otherNode); len(got) != 1 || got[0] != "demo.txt" {
			t.Errorf("otherdir children after reload = %v, want [demo.txt]", got)
		}
		if got := osdChildLabels(node); len(got) != 1 || got[0] != "log.txt" {
			t.Errorf("parentdir children after reload = %v, want [log.txt]", got)
		}
	})
}

func TestDirectoryTreeClearAndResetNode(t *testing.T) {
	tmp := t.TempDir()
	osdWriteFile(t, filepath.Join(tmp, "a.txt"))
	osdWriteFile(t, filepath.Join(tmp, "b.txt"))
	tree := NewDirectoryTree(tmp)
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		if got := osdChildLabels(tree.Root); len(got) != 2 {
			t.Fatalf("root children = %v, want 2", got)
		}
		osdPumpWidget(t, pilot, tree, func() { tree.ClearNode(tree.Root) })
		osdFlush(t, pilot)
		if children := tree.Root.Children(); len(children) != 0 {
			t.Fatalf("children after clear = %v, want none", osdChildLabels(tree.Root))
		}
		osdPumpWidget(t, pilot, tree, func() {
			tree.ResetNode(tree.Root, "renamed", DirEntry{Path: tmp})
		})
		osdFlush(t, pilot)
		if got := tree.Root.Label().Plain(); got != "renamed" {
			t.Errorf("root label after reset = %q, want renamed", got)
		}
		entry, ok := tree.Root.Data.(*DirEntry)
		if !ok || entry == nil || entry.Path != tmp {
			t.Errorf("root data after reset = %#v, want DirEntry path %q", tree.Root.Data, tmp)
		}
		// Reloading repopulates the reset node.
		osdPumpWidget(t, pilot, tree, func() { tree.Reload() })
		osdFlush(t, pilot)
		if got := osdChildLabels(tree.Root); strings.Join(got, ",") != "a.txt,b.txt" {
			t.Errorf("children after reload = %v, want [a.txt b.txt]", got)
		}
	})
}

func TestDirectoryTreeChangePathAndShowRoot(t *testing.T) {
	tmpA := t.TempDir()
	tmpB := t.TempDir()
	osdWriteFile(t, filepath.Join(tmpA, "a.txt"))
	osdWriteFile(t, filepath.Join(tmpB, "b.txt"))

	tree := NewDirectoryTree(tmpB)
	if err := tree.SetShowRoot(true); err != nil {
		t.Fatalf("SetShowRoot: %v", err)
	}
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		if !tree.ShowRoot() {
			t.Error("ShowRoot() should be true")
		}
		if tree.Path() != tmpB {
			t.Errorf("Path() = %q, want %q", tree.Path(), tmpB)
		}
		entry, ok := tree.Root.Data.(*DirEntry)
		if !ok || entry == nil || entry.Path != tmpB {
			t.Fatalf("root data = %#v, want path %q", tree.Root.Data, tmpB)
		}
		if got := osdChildLabels(tree.Root); len(got) != 1 || got[0] != "b.txt" {
			t.Fatalf("root children = %v, want [b.txt]", got)
		}
		var setErr error
		osdPumpWidget(t, pilot, tree, func() { setErr = tree.SetPath(tmpA) })
		if setErr != nil {
			t.Fatalf("SetPath: %v", setErr)
		}
		osdFlush(t, pilot)
		if tree.Path() != tmpA {
			t.Errorf("Path() after change = %q, want %q", tree.Path(), tmpA)
		}
		entry, ok = tree.Root.Data.(*DirEntry)
		if !ok || entry == nil || entry.Path != tmpA {
			t.Errorf("root data after change = %#v, want path %q", tree.Root.Data, tmpA)
		}
		if got := osdChildLabels(tree.Root); len(got) != 1 || got[0] != "a.txt" {
			t.Errorf("root children after change = %v, want [a.txt]", got)
		}
		if got := tree.CursorLine(); got != 0 {
			t.Errorf("cursor line after path change = %d, want 0", got)
		}
	})

	// Changing the path before mount uses the new path when loading.
	pre := NewDirectoryTree(tmpA)
	if err := pre.SetPath(tmpB); err != nil {
		t.Fatalf("pre-mount SetPath: %v", err)
	}
	osdRunApp(t, []any{pre}, func(app *osdApp, pilot *Pilot) {
		_ = app
		if pre.Path() != tmpB {
			t.Errorf("Path() before mount change = %q, want %q", pre.Path(), tmpB)
		}
		entry, ok := pre.Root.Data.(*DirEntry)
		if !ok || entry == nil || entry.Path != tmpB {
			t.Errorf("root data = %#v, want path %q", pre.Root.Data, tmpB)
		}
		if got := osdChildLabels(pre.Root); len(got) != 1 || got[0] != "b.txt" {
			t.Errorf("root children = %v, want [b.txt]", got)
		}
	})
}

func TestDirectoryTreeFilterPathsOverride(t *testing.T) {
	tmp := t.TempDir()
	osdWriteFile(t, filepath.Join(tmp, "keep.txt"))
	osdWriteFile(t, filepath.Join(tmp, "skip.txt"))
	tree := &osdFilterTree{filter: func(paths []string) []string {
		filtered := make([]string, 0, len(paths))
		for _, path := range paths {
			if filepath.Base(path) != "skip.txt" {
				filtered = append(filtered, path)
			}
		}
		return filtered
	}}
	tree.InitDirectoryTree(tree, tmp)
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		_ = pilot
		if got := osdChildLabels(tree.Root); len(got) != 1 || got[0] != "keep.txt" {
			t.Errorf("filtered children = %v, want [keep.txt]", got)
		}
	})
}

func TestDirectoryTreeLabelsAndRendering(t *testing.T) {
	tmp := t.TempDir()
	osdMkdir(t, filepath.Join(tmp, "sub"))
	osdWriteFile(t, filepath.Join(tmp, "file.txt"))
	osdWriteFile(t, filepath.Join(tmp, ".hidden"))
	osdWriteFile(t, filepath.Join(tmp, "[red]plain.txt"))

	// Unmounted rendering returns the label without an icon prefix.
	unmounted := NewDirectoryTree(tmp)
	unmountedLabel := unmounted.RenderLabel(unmounted.Root, rich.NullStyle(), rich.NullStyle())
	if unmountedLabel == nil {
		t.Fatal("unmounted RenderLabel returned nil")
	}
	if got := unmountedLabel.Plain(); !strings.Contains(got, filepath.Base(tmp)) {
		t.Errorf("unmounted root label = %q, want path %q", got, tmp)
	}

	tree := NewDirectoryTree(tmp)
	osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		_ = pilot
		root := tree.Root
		rootRendered := tree.RenderLabel(root, rich.NullStyle(), rich.NullStyle())
		if got := rootRendered.Plain(); got != DirectoryTreeIconNodeExpanded+filepath.Base(tmp) {
			t.Errorf("root render = %q, want expanded icon + name", got)
		}
		sub := osdFindChild(t, root, "sub")
		if got := tree.RenderLabel(sub, rich.NullStyle(), rich.NullStyle()).Plain(); got != DirectoryTreeIconNode+"sub" {
			t.Errorf("sub render = %q, want %q", got, DirectoryTreeIconNode+"sub")
		}
		file := osdFindChild(t, root, "file.txt")
		if got := tree.RenderLabel(file, rich.NullStyle(), rich.NullStyle()).Plain(); got != DirectoryTreeIconFile+"file.txt" {
			t.Errorf("file render = %q, want %q", got, DirectoryTreeIconFile+"file.txt")
		}
		hidden := osdFindChild(t, root, ".hidden")
		if got := tree.RenderLabel(hidden, rich.NullStyle(), rich.NullStyle()).Plain(); got != DirectoryTreeIconFile+".hidden" {
			t.Errorf("hidden render = %q, want %q", got, DirectoryTreeIconFile+".hidden")
		}
		// DirectoryTree.ProcessLabel treats strings as plain text, not markup.
		plain := osdFindChild(t, root, "[red]plain.txt")
		if got := plain.Label().Plain(); got != "[red]plain.txt" {
			t.Errorf("bracketed file label = %q, want literal text", got)
		}
		// Icons may be customised per instance.
		tree.IconFile = "* "
		if got := tree.RenderLabel(file, rich.NullStyle(), rich.NullStyle()).Plain(); got != "* file.txt" {
			t.Errorf("custom icon render = %q, want %q", got, "* file.txt")
		}
	})
}

func TestDirectoryTreeFileNodeExpandedPostsFileSelected(t *testing.T) {
	tmp := t.TempDir()
	filePath := filepath.Join(tmp, "manual.txt")
	osdWriteFile(t, filePath)
	tree := NewDirectoryTree(tmp)
	app := osdRunApp(t, []any{tree}, func(app *osdApp, pilot *Pilot) {
		_ = app
		file := osdFindChild(t, tree.Root, "manual.txt")
		osdPumpWidget(t, pilot, tree, func() { file.Expand() })
		osdFlush(t, pilot)
	})
	files := app.recordedFileSelected()
	if len(files) != 1 || files[0] != filePath {
		t.Fatalf("file selected = %v, want [%s]", files, filePath)
	}
}

func TestDirectoryTreeMessagesAndOptions(t *testing.T) {
	tmp := t.TempDir()
	osdWriteFile(t, filepath.Join(tmp, "x.txt"))
	tree := NewDirectoryTree(tmp,
		WithID("tree-id"),
		WithName("tree-name"),
		WithClasses("one two"),
		WithDisabled(true),
	)
	if tree.ID() != "tree-id" {
		t.Errorf("ID() = %q", tree.ID())
	}
	if tree.Name() != "tree-name" {
		t.Errorf("Name() = %q", tree.Name())
	}
	if !tree.HasClass("one") || !tree.HasClass("two") {
		t.Errorf("classes = %v", tree.Classes())
	}
	if !tree.Disabled() {
		t.Error("Disabled() = false, want true")
	}
	node := tree.Root.Children()
	_ = node
	fileMsg := NewDirectoryTreeFileSelected(tree.Root, filepath.Join(tmp, "x.txt"))
	if fileMsg.Node != tree.Root || fileMsg.Path != filepath.Join(tmp, "x.txt") {
		t.Errorf("unexpected FileSelected fields: %+v", fileMsg)
	}
	if fileMsg.Control() != tree.Root.Tree() {
		t.Error("FileSelected.Control() should be the tree")
	}
	if got := MessageMetaFor(fileMsg).HandlerName; got != "on_directory_tree_file_selected" {
		t.Errorf("FileSelected handler = %q", got)
	}
	if !fileMsg.Bubble() {
		t.Error("FileSelected should bubble")
	}
	dirMsg := NewDirectoryTreeDirectorySelected(tree.Root, tmp)
	if dirMsg.Control() != tree.Root.Tree() {
		t.Error("DirectorySelected.Control() should be the tree")
	}
	if got := MessageMetaFor(dirMsg).HandlerName; got != "on_directory_tree_directory_selected" {
		t.Errorf("DirectorySelected handler = %q", got)
	}
	if !dirMsg.Bubble() {
		t.Error("DirectorySelected should bubble")
	}
	if got := tree.DOMCSSTypeName(); got != "DirectoryTree" {
		t.Errorf("DOMCSSTypeName() = %q", got)
	}
	if !strings.Contains(tree.DOMDefaultCSS(), "directory-tree--folder") {
		t.Error("DOMDefaultCSS should include DirectoryTree CSS")
	}
	if _, ok := tree.GetComponentClasses()[DirectoryTreeFolderComponent]; !ok {
		t.Error("DirectoryTree component class missing")
	}
	if _, ok := tree.GetComponentClasses()[TreeCursorComponent]; !ok {
		t.Error("inherited Tree component class missing")
	}
}

package textual

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txrender "github.com/chhongzh/go-textualize/render"
)

// ---------------------------------------------------------------------------
// Shared helpers for TextArea tests (prefixed "ta" to avoid collisions)
// ---------------------------------------------------------------------------

type taTestApp struct {
	App
	widgets []any

	mu      sync.Mutex
	changed []string
	sel     []TextAreaSelection
}

func newTATestApp(widgets ...any) *taTestApp {
	app := &taTestApp{widgets: widgets}
	app.Init(app)
	return app
}

// taTestScreen performs screen updates synchronously on the screen pump
// instead of scheduling the screen update timer goroutine. This keeps tests
// deterministic while still exercising the same layout and render paths.
type taTestScreen struct {
	Screen
	renderMu    sync.Mutex
	renderOwner atomic.Uint64
	renderDepth int
}

func newTATestScreen() *taTestScreen {
	screen := &taTestScreen{}
	screen.Init(screen, WithID("_default"))
	return screen
}

func (s *taTestScreen) lockRender() {
	goroutine := currentGoroutineID()
	if goroutine != 0 && s.renderOwner.Load() == goroutine {
		s.renderDepth++
		return
	}
	s.renderMu.Lock()
	s.renderOwner.Store(goroutine)
	s.renderDepth = 1
}

func (s *taTestScreen) unlockRender() {
	s.renderDepth--
	if s.renderDepth <= 0 {
		s.renderDepth = 0
		s.renderOwner.Store(0)
		s.renderMu.Unlock()
	}
}

// Refresh serializes screen refreshes with screen rendering.
func (s *taTestScreen) Refresh(options ...DOMRefreshOption) *Widget {
	s.lockRender()
	defer s.unlockRender()
	return s.Widget.Refresh(options...)
}

// RefreshRegions serializes screen refreshes with screen rendering.
func (s *taTestScreen) RefreshRegions(regions []txgeom.Region, options ...DOMRefreshOption) *Widget {
	s.lockRender()
	defer s.unlockRender()
	return s.Widget.RefreshRegions(regions, options...)
}

// SetDirty serializes screen style cache mutations with screen rendering.
func (s *taTestScreen) SetDirty(regions ...txgeom.Region) {
	s.lockRender()
	defer s.unlockRender()
	s.Widget.SetDirty(regions...)
}

// ExchangeRepaintRegions serializes screen repaint map access with rendering.
func (s *taTestScreen) ExchangeRepaintRegions() []txgeom.Region {
	s.lockRender()
	defer s.unlockRender()
	return s.Widget.ExchangeRepaintRegions()
}

// SizeUpdated serializes screen size updates with screen rendering.
func (s *taTestScreen) SizeUpdated(size txgeom.Size, virtualSize txgeom.Size, containerSize txgeom.Size, layout ...bool) bool {
	s.lockRender()
	defer s.unlockRender()
	return s.Widget.SizeUpdated(size, virtualSize, containerSize, layout...)
}

// RenderLines serializes screen rendering with screen refreshes.
func (s *taTestScreen) RenderLines(crop txgeom.Region) []*txrender.Strip {
	s.lockRender()
	defer s.unlockRender()
	return s.Widget.RenderLines(crop)
}

// OnIdle performs pending screen updates synchronously. Calling
// PreventDefault stops Screen.OnIdle from resuming the background update
// timer.
func (s *taTestScreen) OnIdle(event *Idle) {
	if event != nil {
		event.PreventDefault()
	}
	app := s.appAny()
	if screenAppBatchCount(app) == 0 && s.IsCurrent() {
		s.screenMu.Lock()
		hasDirty := len(s.dirtyWidgets) > 0
		s.screenMu.Unlock()
		if s.layoutRequired || s.scrollRequired || s.repaintRequired || s.recomposeRequired || hasDirty {
			s.updateTimerRef().Pause()
			s.OnTimerUpdate()
			return
		}
	}
	s.invokeAndClearCallbacks()
}

// GetDefaultScreen returns the synchronous test screen.
func (a *taTestApp) GetDefaultScreen() any { return newTATestScreen() }

func (a *taTestApp) Compose() []any { return a.widgets }

func (a *taTestApp) OnTextAreaChanged(event *TextAreaChanged) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if event.TextArea != nil {
		a.changed = append(a.changed, event.TextArea.Text())
	} else {
		a.changed = append(a.changed, "")
	}
}

func (a *taTestApp) OnTextAreaSelectionChanged(event *TextAreaSelectionChanged) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sel = append(a.sel, event.Selection)
}

func (a *taTestApp) recordedChanged() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.changed...)
}

func (a *taTestApp) recordedSelections() []TextAreaSelection {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]TextAreaSelection(nil), a.sel...)
}

// taRunApp runs an app with the given widgets and invokes fn once mounted.
func taRunApp(t *testing.T, widgets []any, fn func(app *taTestApp, pilot *Pilot)) {
	t.Helper()
	taRunAppSize(t, 80, 24, widgets, fn)
}

// taRunAppSize runs an app with the given size and invokes fn once mounted.
func taRunAppSize(t *testing.T, width, height int, widgets []any, fn func(app *taTestApp, pilot *Pilot)) {
	t.Helper()
	app := newTATestApp(widgets...)
	var fnErr error
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		fn(app, pilot)
		return fnErr
	}, WithRunTestSize(width, height))
	if fnErr != nil {
		t.Fatalf("test callback: %v", fnErr)
	}
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func taLoc(row, col int) Location { return Location{Row: row, Column: col} }

func taSel(startRow, startCol, endRow, endCol int) TextAreaSelection {
	return TextAreaSelection{Start: taLoc(startRow, startCol), End: taLoc(endRow, endCol)}
}

func taRequireLoc(t *testing.T, got, want Location, label string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = (%d, %d), want (%d, %d)", label, got.Row, got.Column, want.Row, want.Column)
	}
}

// ---------------------------------------------------------------------------
// Pure helper tests
// ---------------------------------------------------------------------------

func TestTextAreaLocationAndSelection(t *testing.T) {
	a := taLoc(1, 2)
	b := taLoc(1, 3)
	c := taLoc(2, 0)

	if !a.Less(b) || a.Less(a) || b.Less(a) {
		t.Errorf("Less failed for %v %v", a, b)
	}
	if !a.LessEqual(a) || !a.LessEqual(b) || b.LessEqual(a) {
		t.Errorf("LessEqual failed")
	}
	if !b.Greater(a) || b.Greater(b) || a.Greater(b) {
		t.Errorf("Greater failed")
	}
	if !b.GreaterEqual(b) || !b.GreaterEqual(a) || a.GreaterEqual(b) {
		t.Errorf("GreaterEqual failed")
	}
	if got, want := a.String(), "(1, 2)"; got != want {
		t.Errorf("Location.String() = %q, want %q", got, want)
	}
	if taLocationMin(b, a) != a || taLocationMax(b, a) != b {
		t.Errorf("min/max failed")
	}
	lo, hi := taLocationSorted(c, a)
	if lo != a || hi != c {
		t.Errorf("sorted = %v, %v", lo, hi)
	}
	if taLocationMin(a, b) != a || taLocationMax(a, b) != b {
		t.Errorf("min/max failed")
	}

	sel := taSel(2, 1, 0, 3)
	if sel.IsEmpty() {
		t.Errorf("selection should not be empty")
	}
	if !sel.ContainsLine(0) || !sel.ContainsLine(1) || !sel.ContainsLine(2) || sel.ContainsLine(3) {
		t.Errorf("ContainsLine failed")
	}
	if sel.Min() != taLoc(0, 3) || sel.Max() != taLoc(2, 1) {
		t.Errorf("Min/Max failed: %v %v", sel.Min(), sel.Max())
	}
	s, e := sel.Sorted()
	if s != taLoc(0, 3) || e != taLoc(2, 1) {
		t.Errorf("Sorted failed: %v %v", s, e)
	}
	if got, want := sel.String(), "Selection(start=(2, 1), end=(0, 3))"; got != want {
		t.Errorf("Selection.String() = %q, want %q", got, want)
	}
	cursor := TextAreaSelectionCursor(taLoc(1, 1))
	if !cursor.IsEmpty() || cursor.Start != cursor.End {
		t.Errorf("cursor selection should be empty")
	}
	if got := NewTextAreaSelection(taLoc(1, 0), taLoc(1, 0)); !got.IsEmpty() {
		t.Errorf("empty selection")
	}
}

func TestTextAreaRuneAndStringHelpers(t *testing.T) {
	if taRuneLen("héllo") != 5 {
		t.Errorf("taRuneLen")
	}
	if got := taRuneSlice("héllo", 1, 3); got != "él" {
		t.Errorf("taRuneSlice = %q", got)
	}
	if got := taRuneSlice("héllo", -2, 99); got != "lo" {
		t.Errorf("taRuneSlice negative/overflow = %q", got)
	}
	if got := taRuneSlice("abc", 2, 1); got != "" {
		t.Errorf("taRuneSlice empty = %q", got)
	}
	if got := taRuneSliceFrom("héllo", 2); got != "llo" {
		t.Errorf("taRuneSliceFrom = %q", got)
	}
	if got := taRuneSliceFrom("héllo", -1); got != "o" {
		t.Errorf("taRuneSliceFrom negative = %q", got)
	}
	if taRuneAt("héllo", 1) != "é" || taRuneAt("héllo", 9) != "" || taRuneAt("héllo", -1) != "" {
		t.Errorf("taRuneAt failed")
	}
	if got := taSliceReplace([]int{1, 2, 3, 4}, 1, 3, []int{9, 8, 7}); fmt.Sprint(got) != "[1 9 8 7 4]" {
		t.Errorf("taSliceReplace = %v", got)
	}
	if got := taSliceReplace([]int{1, 2, 3}, 5, 6, []int{9}); fmt.Sprint(got) != "[1 2 3 9]" {
		t.Errorf("taSliceReplace append = %v", got)
	}
	if got := taStringSlice([]string{"a", "b", "c"}, 1, 10); fmt.Sprint(got) != "[b c]" {
		t.Errorf("taStringSlice = %v", got)
	}
	if got := taStringSlice([]string{"a", "b", "c"}, 2, 1); len(got) != 0 {
		t.Errorf("taStringSlice empty = %v", got)
	}

	if taRStripSpace("  a b \t\n") != "  a b" {
		t.Errorf("taRStripSpace")
	}
	if stripped, offset := taLStripSpace("\t a "); stripped != "a " || offset != 2 {
		t.Errorf("taLStripSpace = %q, %d", stripped, offset)
	}
	if !taIsPrintableString("") || !taIsPrintableString("abc") || taIsPrintableString("\x01") {
		t.Errorf("taIsPrintableString")
	}
	if !taEndsWithNewline("a\n") || !taEndsWithNewline("a\r\n") || !taEndsWithNewline("a\r") || taEndsWithNewline("a") {
		t.Errorf("taEndsWithNewline")
	}
	if got := taSliceLines("a\nb\r\nc\rd\n"); fmt.Sprint(got) != "[a b c d]" {
		t.Errorf("taSliceLines = %v", got)
	}
	if got := taSliceLines(""); len(got) != 0 {
		t.Errorf("taSliceLines empty = %v", got)
	}
	if got := taExpandTabs("a\tb", 4); got != "a   b" {
		t.Errorf("taExpandTabs = %q", got)
	}
	if got := taExpandTabs("\t\tx", 4); got != "        x" {
		t.Errorf("taExpandTabs2 = %q", got)
	}

	if got := taBisectLeft([]int{1, 3, 3, 5}, 3); got != 1 {
		t.Errorf("taBisectLeft = %d", got)
	}
	if got := taBisectRight([]int{1, 3, 3, 5}, 3); got != 3 {
		t.Errorf("taBisectRight = %d", got)
	}
	if taIndexInt([]int{1, 3, 5}, 3) != 1 || taIndexInt([]int{1, 3, 5}, 4) != -1 {
		t.Errorf("taIndexInt")
	}

	if !taIsWordRune('a') || !taIsWordRune('_') || !taIsWordRune('1') || taIsWordRune(' ') || taIsWordRune('-') {
		t.Errorf("taIsWordRune")
	}
	// Word boundaries: positions where word-ness differs.
	if got := fmt.Sprint(taWordBoundaries("foo bar")); got != "[3 4]" {
		t.Errorf("taWordBoundaries(foo bar) = %s", got)
	}
	if got := fmt.Sprint(taWordBoundaries("  foo")); got != "[2]" {
		t.Errorf("taWordBoundaries(  foo) = %s", got)
	}
	if got := fmt.Sprint(taWordBoundaries("abc")); got != "[]" {
		t.Errorf("taWordBoundaries(abc) = %s", got)
	}
	if got := taFirstWordMatchEnd("  hello world"); got != 7 {
		t.Errorf("taFirstWordMatchEnd = %d, want 7", got)
	}
	if got := taFirstWordMatchEnd("   "); got != -1 {
		t.Errorf("taFirstWordMatchEnd spaces = %d, want -1", got)
	}
	if got := taFirstWordMatchEnd(""); got != -1 {
		t.Errorf("taFirstWordMatchEnd empty = %d, want -1", got)
	}
	if got := taFirstWordMatchEnd("ab-cd"); got != 2 {
		t.Errorf("taFirstWordMatchEnd ab-cd = %d, want 2", got)
	}

	// Byte to codepoint dict.
	data := []byte("aé€𝄞")
	dict := buildByteToCodepointDict(data)
	want := map[int]int{0: 0, 1: 1, 3: 2, 6: 3, 10: 4}
	for k, v := range want {
		if dict[k] != v {
			t.Errorf("buildByteToCodepointDict[%d] = %d, want %d", k, dict[k], v)
		}
	}
	if len(dict) != len(want) {
		t.Errorf("buildByteToCodepointDict len = %d, want %d: %v", len(dict), len(want), dict)
	}
	if got := buildByteToCodepointDict(nil); len(got) != 1 || got[0] != 0 {
		t.Errorf("empty byte dict = %v", got)
	}
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Errorf("expected panic for invalid utf-8")
				return
			}
			if !strings.Contains(fmt.Sprint(r), "Invalid UTF-8 byte: 255") {
				t.Errorf("panic = %v", r)
			}
		}()
		buildByteToCodepointDict([]byte{0xff})
	}()

	if taBoolFlag(nil, 0, true) != true || taBoolFlag([]bool{false}, 0, true) != false || taBoolFlag([]bool{true, false}, 1, true) != false {
		t.Errorf("taBoolFlag")
	}
	nullStyle := richstyle.NullStyle()
	if taStyleTruthy(nil) || taStyleTruthy(&nullStyle) {
		t.Errorf("taStyleTruthy null")
	}
	style := richstyle.MustParseStyle("bold")
	if !taStyleTruthy(&style) {
		t.Errorf("taStyleTruthy style")
	}
}

// ---------------------------------------------------------------------------
// Document
// ---------------------------------------------------------------------------

func TestTextAreaDocument(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		d := NewDocument("")
		if d.LineCount() != 1 || len(d.Lines()) != 1 || d.At(0) != "" {
			t.Errorf("empty document lines = %#v", d.Lines())
		}
		if d.Text() != "" || d.Newline() != "\n" {
			t.Errorf("empty text/newline = %q %q", d.Text(), d.Newline())
		}
		if d.Start() != taLoc(0, 0) || d.End() != taLoc(0, 0) {
			t.Errorf("empty start/end = %v %v", d.Start(), d.End())
		}
		if size := d.GetSize(4); size.Width != 0 || size.Height != 1 {
			t.Errorf("empty size = %+v", size)
		}
	})

	t.Run("newlines", func(t *testing.T) {
		cases := []struct {
			text string
			nl   string
			line []string
		}{
			{"a\nb", "\n", []string{"a", "b"}},
			{"a\r\nb\r\n", "\r\n", []string{"a", "b", ""}},
			{"a\rb", "\r", []string{"a", "b"}},
			{"a\n", "\n", []string{"a", ""}},
			{"\n", "\n", []string{"", ""}},
			{"no newline", "\n", []string{"no newline"}},
			{"x\r\ny\nz", "\r\n", []string{"x", "y", "z"}},
		}
		for _, tc := range cases {
			d := NewDocument(tc.text)
			if d.Newline() != tc.nl {
				t.Errorf("%q newline = %q, want %q", tc.text, d.Newline(), tc.nl)
			}
			if fmt.Sprint(d.Lines()) != fmt.Sprint(tc.line) {
				t.Errorf("%q lines = %#v, want %#v", tc.text, d.Lines(), tc.line)
			}
		}
	})

	t.Run("size tabs and unicode", func(t *testing.T) {
		d := NewDocument("a\tb\n日本語\nx")
		size := d.GetSize(4)
		if size.Width != 6 || size.Height != 3 {
			t.Errorf("size = %+v, want width 6 height 3", size)
		}
		if got := d.GetSize(2); got.Width != 6 {
			t.Errorf("size tab 2 = %+v", got)
		}
	})

	t.Run("index conversions", func(t *testing.T) {
		d := NewDocument("ab\ncd\n")
		if d.LineCount() != 3 || d.End() != taLoc(2, 0) {
			t.Errorf("lines/end = %d %v", d.LineCount(), d.End())
		}
		if got := d.GetIndexFromLocation(taLoc(0, 0)); got != 0 {
			t.Errorf("index (0,0) = %d", got)
		}
		if got := d.GetIndexFromLocation(taLoc(0, 2)); got != 2 {
			t.Errorf("index (0,2) = %d", got)
		}
		if got := d.GetIndexFromLocation(taLoc(1, 1)); got != 4 {
			t.Errorf("index (1,1) = %d", got)
		}
		if got := d.GetIndexFromLocation(taLoc(2, 0)); got != 6 {
			t.Errorf("index (2,0) = %d", got)
		}
		// Newline length accounts for \r\n.
		crlf := NewDocument("ab\r\ncd")
		if got := crlf.GetIndexFromLocation(taLoc(1, 0)); got != 4 {
			t.Errorf("crlf index (1,0) = %d", got)
		}
		loc, err := d.GetLocationFromIndex(0)
		if err != nil || loc != taLoc(0, 0) {
			t.Errorf("loc 0 = %v %v", loc, err)
		}
		loc, err = d.GetLocationFromIndex(2)
		if err != nil || loc != taLoc(0, 2) {
			t.Errorf("loc 2 = %v %v", loc, err)
		}
		loc, err = d.GetLocationFromIndex(4)
		if err != nil || loc != taLoc(1, 1) {
			t.Errorf("loc 4 = %v %v", loc, err)
		}
		loc, err = d.GetLocationFromIndex(6)
		if err != nil || loc != taLoc(2, 0) {
			t.Errorf("loc 6 = %v %v", loc, err)
		}
		if _, err := d.GetLocationFromIndex(-1); err == nil {
			t.Errorf("expected error for -1")
		}
		if _, err := d.GetLocationFromIndex(7); err == nil {
			t.Errorf("expected error for 7")
		}
	})

	t.Run("at negative and panic", func(t *testing.T) {
		d := NewDocument("a\nb\nc")
		if d.At(-1) != "c" || d.GetLine(-2) != "b" {
			t.Errorf("negative index failed")
		}
		defer func() {
			if recover() == nil {
				t.Errorf("expected panic for out of range")
			}
		}()
		_ = d.At(3)
	})
}

func TestTextAreaDocumentReplaceRange(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		start, end Location
		insert     string
		wantText   string
		wantEnd    Location
		wantRepl   string
	}{
		{
			name: "insert middle", text: "hello world", start: taLoc(0, 5), end: taLoc(0, 5),
			insert: ",", wantText: "hello, world", wantEnd: taLoc(0, 6), wantRepl: "",
		},
		{
			name: "delete range", text: "hello world", start: taLoc(0, 5), end: taLoc(0, 11),
			insert: "", wantText: "hello", wantEnd: taLoc(0, 5), wantRepl: " world",
		},
		{
			name: "replace reversed range", text: "abcdef", start: taLoc(0, 4), end: taLoc(0, 1),
			insert: "X", wantText: "aXef", wantEnd: taLoc(0, 2), wantRepl: "bcd",
		},
		{
			name: "insert newline", text: "abcd", start: taLoc(0, 2), end: taLoc(0, 2),
			insert: "\n", wantText: "ab\ncd", wantEnd: taLoc(1, 0), wantRepl: "",
		},
		{
			name: "insert multi line", text: "abcd", start: taLoc(0, 2), end: taLoc(0, 2),
			insert: "X\nY\n", wantText: "abX\nY\ncd", wantEnd: taLoc(2, 0), wantRepl: "",
		},
		{
			name: "join lines delete newline", text: "ab\ncd", start: taLoc(0, 2), end: taLoc(1, 0),
			insert: "", wantText: "abcd", wantEnd: taLoc(0, 2), wantRepl: "\n",
		},
		{
			name: "replace across lines", text: "ab\ncd\nef", start: taLoc(0, 1), end: taLoc(2, 1),
			insert: "Z", wantText: "aZf", wantEnd: taLoc(0, 2), wantRepl: "b\ncd\ne",
		},
		{
			name: "insert at end", text: "abc", start: taLoc(0, 3), end: taLoc(0, 3),
			insert: "!", wantText: "abc!", wantEnd: taLoc(0, 4), wantRepl: "",
		},
		{
			name: "delete all", text: "abc\ndef", start: taLoc(0, 0), end: taLoc(1, 3),
			insert: "", wantText: "", wantEnd: taLoc(0, 0), wantRepl: "abc\ndef",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDocument(tc.text)
			res := d.ReplaceRange(tc.start, tc.end, tc.insert)
			if d.Text() != tc.wantText {
				t.Errorf("text = %q, want %q", d.Text(), tc.wantText)
			}
			if res.EndLocation != tc.wantEnd {
				t.Errorf("end = %v, want %v", res.EndLocation, tc.wantEnd)
			}
			if res.ReplacedText != tc.wantRepl {
				t.Errorf("replaced = %q, want %q", res.ReplacedText, tc.wantRepl)
			}
		})
	}

	t.Run("crlf preserved", func(t *testing.T) {
		d := NewDocument("a\r\nb\r\n")
		d.ReplaceRange(taLoc(0, 1), taLoc(0, 1), "X")
		if d.Text() != "aX\r\nb\r\n" {
			t.Errorf("text = %q", d.Text())
		}
		d.ReplaceRange(taLoc(0, 2), taLoc(1, 0), "")
		if d.Text() != "aXb\r\n" {
			t.Errorf("joined text = %q", d.Text())
		}
	})
}

func TestTextAreaDocumentGetTextRange(t *testing.T) {
	d := NewDocument("hello\nworld\nagain")
	cases := []struct {
		start, end Location
		want       string
	}{
		{taLoc(0, 0), taLoc(0, 0), ""},
		{taLoc(0, 1), taLoc(0, 4), "ell"},
		{taLoc(0, 4), taLoc(0, 1), "ell"},
		{taLoc(0, 3), taLoc(1, 2), "lo\nwo"},
		{taLoc(0, 0), taLoc(2, 5), "hello\nworld\nagain"},
		{taLoc(1, 5), taLoc(2, 0), "\n"},
		{taLoc(0, 2), taLoc(3, 0), "llo\nworld\nagain"},
	}
	for _, tc := range cases {
		if got := d.GetTextRange(tc.start, tc.end); got != tc.want {
			t.Errorf("GetTextRange(%v, %v) = %q, want %q", tc.start, tc.end, got, tc.want)
		}
	}

	crlf := NewDocument("ab\r\ncd")
	if got := crlf.GetTextRange(taLoc(0, 1), taLoc(1, 1)); got != "b\r\nc" {
		t.Errorf("crlf range = %q", got)
	}
}

func TestTextAreaSyntaxAwareDocument(t *testing.T) {
	if TreeSitter {
		t.Skip("tree-sitter is available in this build")
	}
	doc, err := NewSyntaxAwareDocument("x := 1", nil)
	if err == nil {
		// When tree-sitter is unavailable, constructing should fail.
		t.Errorf("expected SyntaxAwareDocumentError, got doc %v", doc)
	}
	if _, ok := errors.AsType[*SyntaxAwareDocumentError](err); !ok {
		t.Errorf("error type = %T, want *SyntaxAwareDocumentError", err)
	}
}

// ---------------------------------------------------------------------------
// WrappedDocument
// ---------------------------------------------------------------------------

func TestTextAreaWrappedDocument(t *testing.T) {
	t.Run("no wrap", func(t *testing.T) {
		d := NewDocument("abc\ndefgh")
		w := NewWrappedDocument(d, 0, 4)
		if !w.Wrapped() {
			t.Errorf("wrapped should be true when no line overflows")
		}
		if w.Height() != 2 {
			t.Errorf("height = %d", w.Height())
		}
		if got := w.Lines(); fmt.Sprint(got) != "[[abc] [defgh]]" {
			t.Errorf("lines = %v", got)
		}
		if got := w.GetSections(1); fmt.Sprint(got) != "[defgh]" {
			t.Errorf("sections = %v", got)
		}
		if got := w.GetOffsets(1); len(got) != 0 {
			t.Errorf("offsets = %v", got)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 2, Y: 1}); loc != taLoc(1, 2) {
			t.Errorf("offset to location = %v", loc)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: -5, Y: -5}); loc != taLoc(0, 0) {
			t.Errorf("negative offset = %v", loc)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 2, Y: 99}); loc != taLoc(1, 2) {
			t.Errorf("clamped y offset = %v", loc)
		}
		if off := w.LocationToOffset(taLoc(1, 2)); off != (txgeom.Offset{X: 2, Y: 1}) {
			t.Errorf("location to offset = %+v", off)
		}
		if got := w.GetTabWidths(1); fmt.Sprint(got) != "[0]" {
			t.Errorf("tab widths = %v", got)
		}
	})

	t.Run("wrap at width", func(t *testing.T) {
		d := NewDocument("abcdef\nxy")
		w := NewWrappedDocument(d, 3, 4)
		if w.Wrapped() {
			t.Errorf("wrapped should be false when lines overflow")
		}
		if w.Height() != 3 {
			t.Errorf("height = %d, want 3", w.Height())
		}
		if got := w.GetOffsets(0); fmt.Sprint(got) != "[3]" {
			t.Errorf("offsets = %v, want [3]", got)
		}
		if got := w.GetSections(0); fmt.Sprint(got) != "[abc def]" {
			t.Errorf("sections = %v", got)
		}
		if got := w.Lines(); fmt.Sprint(got) != "[[abc def] [xy]]" {
			t.Errorf("lines = %v", got)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 0, Y: 0}); loc != taLoc(0, 0) {
			t.Errorf("offset (0,0) = %v", loc)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 2, Y: 0}); loc != taLoc(0, 2) {
			t.Errorf("offset (2,0) = %v", loc)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 0, Y: 1}); loc != taLoc(0, 3) {
			t.Errorf("offset (0,1) = %v", loc)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 2, Y: 1}); loc != taLoc(0, 5) {
			t.Errorf("offset (2,1) = %v", loc)
		}
		if loc := w.OffsetToLocation(txgeom.Offset{X: 1, Y: 2}); loc != taLoc(1, 1) {
			t.Errorf("offset (1,2) = %v", loc)
		}
		if off := w.LocationToOffset(taLoc(0, 0)); off != (txgeom.Offset{X: 0, Y: 0}) {
			t.Errorf("loc->off (0,0) = %+v", off)
		}
		if off := w.LocationToOffset(taLoc(0, 3)); off != (txgeom.Offset{X: 0, Y: 1}) {
			t.Errorf("loc->off (0,3) = %+v", off)
		}
		if off := w.LocationToOffset(taLoc(0, 4)); off != (txgeom.Offset{X: 1, Y: 1}) {
			t.Errorf("loc->off (0,4) = %+v", off)
		}
		if off := w.LocationToOffset(taLoc(1, 2)); off != (txgeom.Offset{X: 2, Y: 2}) {
			t.Errorf("loc->off (1,2) = %+v", off)
		}
	})

	t.Run("wrap at spaces and tabs", func(t *testing.T) {
		d := NewDocument("foo bar baz\n\tab")
		w := NewWrappedDocument(d, 4, 4)
		sections := w.GetSections(0)
		if len(sections) < 2 {
			t.Fatalf("expected wrapped sections for %q, got %v", d.At(0), sections)
		}
		if strings.Join(sections, "") != "foo bar baz" {
			t.Errorf("sections do not reassemble line: %v", sections)
		}
		if got := w.GetTabWidths(1); fmt.Sprint(got) != "[4 0]" {
			t.Errorf("tab widths = %v, want [4 0]", got)
		}
	})

	t.Run("wrap range incremental", func(t *testing.T) {
		d := NewDocument("abcdefgh\nij")
		w := NewWrappedDocument(d, 3, 4)
		if w.Height() != 4 {
			t.Fatalf("initial height = %d, want 4", w.Height())
		}
		// Insert two characters at start of line 0; line 0 becomes 10 chars -> 4 sections.
		res := d.ReplaceRange(taLoc(0, 0), taLoc(0, 0), "XY")
		w.WrapRange(taLoc(0, 0), taLoc(0, 0), res.EndLocation)
		if got := w.GetSections(0); strings.Join(got, "") != "XYabcdefgh" {
			t.Errorf("sections after insert = %v", got)
		}
		if w.Height() != 5 {
			t.Errorf("height after insert = %d, want 5", w.Height())
		}
		// Round trip offsets still consistent.
		if loc := w.OffsetToLocation(w.LocationToOffset(taLoc(1, 1))); loc != taLoc(1, 1) {
			t.Errorf("roundtrip after insert = %v", loc)
		}
		// Delete the whole first line.
		res = d.ReplaceRange(taLoc(0, 0), taLoc(1, 0), "")
		w.WrapRange(taLoc(0, 0), taLoc(1, 0), res.EndLocation)
		if w.Height() != 1 {
			t.Errorf("height after delete = %d, want 1", w.Height())
		}
		if got := w.GetSections(0); fmt.Sprint(got) != "[ij]" {
			t.Errorf("sections after delete = %v", got)
		}
	})

	t.Run("out of bounds offsets panic", func(t *testing.T) {
		w := NewWrappedDocument(NewDocument("a"), 0, 4)
		defer func() {
			if recover() == nil {
				t.Errorf("expected panic for GetOffsets out of bounds")
			}
		}()
		_ = w.GetOffsets(2)
	})

	t.Run("get target document column", func(t *testing.T) {
		d := NewDocument("abcdef")
		w := NewWrappedDocument(d, 3, 4)
		if got := w.GetTargetDocumentColumn(0, 1, 0); got != 1 {
			t.Errorf("target col = %d, want 1", got)
		}
		if got := w.GetTargetDocumentColumn(0, 0, 1); got != 3 {
			t.Errorf("target col section 1 = %d, want 3", got)
		}
		if got := w.GetTargetDocumentColumn(0, 99, 0); got != 2 {
			t.Errorf("target col clamp = %d, want 2", got)
		}
		if got := w.GetTargetDocumentColumn(0, 99, -1); got != 6 {
			t.Errorf("target col final = %d, want 6", got)
		}
	})
}

// ---------------------------------------------------------------------------
// DocumentNavigator
// ---------------------------------------------------------------------------

func TestTextAreaDocumentNavigator(t *testing.T) {
	t.Run("unwrapped", func(t *testing.T) {
		d := NewDocument("abc\ndefgh\nx")
		w := NewWrappedDocument(d, 0, 4)
		n := NewDocumentNavigator(w)

		if !n.IsStartOfDocumentLine(taLoc(1, 0)) || n.IsStartOfDocumentLine(taLoc(1, 1)) {
			t.Errorf("IsStartOfDocumentLine")
		}
		if !n.IsStartOfWrappedLine(taLoc(1, 0)) || n.IsStartOfWrappedLine(taLoc(1, 1)) {
			t.Errorf("IsStartOfWrappedLine")
		}
		if !n.IsEndOfDocumentLine(taLoc(1, 5)) || n.IsEndOfDocumentLine(taLoc(1, 4)) {
			t.Errorf("IsEndOfDocumentLine")
		}
		if !n.IsEndOfWrappedLine(taLoc(1, 5)) || n.IsEndOfWrappedLine(taLoc(1, 4)) {
			t.Errorf("IsEndOfWrappedLine")
		}
		if !n.IsFirstDocumentLine(taLoc(0, 2)) || n.IsFirstDocumentLine(taLoc(1, 0)) {
			t.Errorf("IsFirstDocumentLine")
		}
		if !n.IsFirstWrappedLine(taLoc(0, 2)) || n.IsFirstWrappedLine(taLoc(1, 0)) {
			t.Errorf("IsFirstWrappedLine")
		}
		if !n.IsLastDocumentLine(taLoc(2, 0)) || n.IsLastDocumentLine(taLoc(1, 0)) {
			t.Errorf("IsLastDocumentLine")
		}
		if !n.IsLastWrappedLine(taLoc(2, 0)) || n.IsLastWrappedLine(taLoc(1, 0)) {
			t.Errorf("IsLastWrappedLine")
		}
		if !n.IsStartOfDocument(taLoc(0, 0)) || n.IsStartOfDocument(taLoc(0, 1)) {
			t.Errorf("IsStartOfDocument")
		}
		if !n.IsEndOfDocument(taLoc(2, 1)) || n.IsEndOfDocument(taLoc(1, 5)) {
			t.Errorf("IsEndOfDocument")
		}

		taRequireLoc(t, n.GetLocationLeft(taLoc(0, 0)), taLoc(0, 0), "left(0,0)")
		taRequireLoc(t, n.GetLocationLeft(taLoc(0, 2)), taLoc(0, 1), "left(0,2)")
		taRequireLoc(t, n.GetLocationLeft(taLoc(1, 0)), taLoc(0, 3), "left(1,0)")
		taRequireLoc(t, n.GetLocationRight(taLoc(0, 2)), taLoc(0, 3), "right(0,2)")
		taRequireLoc(t, n.GetLocationRight(taLoc(0, 3)), taLoc(1, 0), "right(0,3)")
		taRequireLoc(t, n.GetLocationRight(taLoc(2, 1)), taLoc(2, 1), "right(end)")
		taRequireLoc(t, n.GetLocationEnd(taLoc(1, 1)), taLoc(1, 5), "end(1,1)")
		taRequireLoc(t, n.GetLocationHome(taLoc(1, 2)), taLoc(1, 0), "home(1,2)")
		taRequireLoc(t, n.GetLocationAbove(taLoc(0, 1)), taLoc(0, 0), "above(0,1)")
		taRequireLoc(t, n.GetLocationAbove(taLoc(2, 1)), taLoc(1, 1), "above(2,1)")
		taRequireLoc(t, n.GetLocationBelow(taLoc(1, 1)), taLoc(2, 1), "below(1,1)")
		taRequireLoc(t, n.GetLocationBelow(taLoc(2, 1)), taLoc(2, 1), "below(end)")
	})

	t.Run("smart home", func(t *testing.T) {
		d := NewDocument("   abc\nxyz")
		n := NewDocumentNavigator(NewWrappedDocument(d, 0, 4))
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 5), true), taLoc(0, 3), "smart home from end")
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 5), false), taLoc(0, 0), "normal home from end")
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 4), true), taLoc(0, 3), "smart home from after indent")
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 2), true), taLoc(0, 0), "smart home inside indent")
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 0), true), taLoc(0, 3), "smart home at zero")
		taRequireLoc(t, n.GetLocationHome(taLoc(1, 2), true), taLoc(1, 0), "smart home no indent")
	})

	t.Run("wrapped navigation", func(t *testing.T) {
		d := NewDocument("abcdef")
		w := NewWrappedDocument(d, 3, 4)
		n := NewDocumentNavigator(w)

		if !n.IsStartOfWrappedLine(taLoc(0, 3)) || n.IsStartOfWrappedLine(taLoc(0, 2)) {
			t.Errorf("wrapped start detection failed")
		}
		if !n.IsEndOfWrappedLine(taLoc(0, 4)) || !n.IsEndOfWrappedLine(taLoc(0, 6)) || n.IsEndOfWrappedLine(taLoc(0, 2)) || n.IsEndOfWrappedLine(taLoc(0, 3)) {
			t.Errorf("wrapped end detection failed")
		}
		if !n.IsFirstWrappedLine(taLoc(0, 2)) || n.IsFirstWrappedLine(taLoc(0, 3)) {
			t.Errorf("first wrapped line detection failed")
		}
		if !n.IsLastWrappedLine(taLoc(0, 3)) || !n.IsLastWrappedLine(taLoc(0, 6)) || n.IsLastWrappedLine(taLoc(0, 2)) {
			t.Errorf("last wrapped line detection failed")
		}
		taRequireLoc(t, n.GetLocationEnd(taLoc(0, 0)), taLoc(0, 2), "end section 0")
		taRequireLoc(t, n.GetLocationEnd(taLoc(0, 3)), taLoc(0, 6), "end section 1")
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 4)), taLoc(0, 3), "home section 1")
		taRequireLoc(t, n.GetLocationHome(taLoc(0, 1)), taLoc(0, 0), "home section 0")
		taRequireLoc(t, n.GetLocationBelow(taLoc(0, 1)), taLoc(0, 4), "below wrapped")
		taRequireLoc(t, n.GetLocationAbove(taLoc(0, 4)), taLoc(0, 1), "above wrapped")
		taRequireLoc(t, n.GetLocationAbove(taLoc(0, 1)), taLoc(0, 0), "above first")
		taRequireLoc(t, n.GetLocationBelow(taLoc(0, 4)), taLoc(0, 6), "below last section")

		// LastXOffset is used when it is greater than current visual offset.
		n.LastXOffset = 2
		taRequireLoc(t, n.GetLocationBelow(taLoc(0, 0)), taLoc(0, 5), "below last x offset")
		taRequireLoc(t, n.GetLocationAbove(taLoc(0, 3)), taLoc(0, 2), "above last x offset")
	})

	t.Run("y offset and clamp", func(t *testing.T) {
		d := NewDocument("abcdef\ngh")
		n := NewDocumentNavigator(NewWrappedDocument(d, 3, 4))
		taRequireLoc(t, n.GetLocationAtYOffset(taLoc(0, 1), 1), taLoc(0, 4), "y offset down")
		taRequireLoc(t, n.GetLocationAtYOffset(taLoc(0, 4), -1), taLoc(0, 1), "y offset up")
		taRequireLoc(t, n.ClampReachable(taLoc(-1, -1)), taLoc(0, 0), "clamp top")
		taRequireLoc(t, n.ClampReachable(taLoc(99, 99)), taLoc(1, 2), "clamp bottom")
		taRequireLoc(t, n.ClampReachable(taLoc(0, 99)), taLoc(0, 6), "clamp column")
	})
}

// ---------------------------------------------------------------------------
// Edit and EditHistory
// ---------------------------------------------------------------------------

func TestTextAreaEdit(t *testing.T) {
	t.Run("insert and undo", func(t *testing.T) {
		ta := NewTextArea("hello")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 5)))

		edit := NewEdit(" world", taLoc(0, 5), taLoc(0, 5), true)
		res := edit.Do(ta)
		if res.EndLocation != taLoc(0, 11) || res.ReplacedText != "" {
			t.Errorf("do result = %+v", res)
		}
		if ta.Text() != "hello world" {
			t.Errorf("text = %q", ta.Text())
		}
		if edit.OriginalSelection == nil || *edit.OriginalSelection != TextAreaSelectionCursor(taLoc(0, 5)) {
			t.Errorf("original selection = %+v", edit.OriginalSelection)
		}
		if edit.UpdatedSelection == nil || *edit.UpdatedSelection != TextAreaSelectionCursor(taLoc(0, 11)) {
			t.Errorf("updated selection = %+v", edit.UpdatedSelection)
		}
		edit.After(ta)
		if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 11)) {
			t.Errorf("selection after = %+v", ta.Selection())
		}
		if ta.Navigator.LastXOffset != 11 {
			t.Errorf("last x offset = %d", ta.Navigator.LastXOffset)
		}

		undoRes := edit.Undo(ta)
		if ta.Text() != "hello" || undoRes.ReplacedText != " world" || undoRes.EndLocation != taLoc(0, 5) {
			t.Errorf("undo result = %+v text=%q", undoRes, ta.Text())
		}
		if edit.UpdatedSelection == nil || *edit.UpdatedSelection != TextAreaSelectionCursor(taLoc(0, 5)) {
			t.Errorf("updated selection after undo = %+v", edit.UpdatedSelection)
		}
		edit.After(ta)
		if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 5)) {
			t.Errorf("selection after undo = %+v", ta.Selection())
		}
	})

	t.Run("maintain selection offset", func(t *testing.T) {
		ta := NewTextArea("abc\ndef")
		// Cursor at (1,2); insert at start of line 0 shifts selection.
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 2)))
		edit := NewEdit("XY", taLoc(0, 0), taLoc(0, 0), true)
		edit.Do(ta)
		edit.After(ta)
		if ta.Selection() != TextAreaSelectionCursor(taLoc(1, 2)) {
			t.Errorf("maintained selection = %+v, want (1,2)", ta.Selection())
		}

		// Selection after the insertion point on the same line shifts by the
		// column offset.
		ta2 := NewTextArea("abc\ndef")
		_ = ta2.SetSelection(taSel(0, 3, 1, 2))
		e2 := NewEdit("Z", taLoc(0, 2), taLoc(0, 2), true)
		e2.Do(ta2)
		ta2.WrappedDocument.Wrap(0)
		e2.After(ta2)
		want := taSel(0, 4, 1, 2)
		if ta2.Selection() != want {
			t.Errorf("spanning selection = %+v, want %+v", ta2.Selection(), want)
		}

		// Multi-line insertion shifts rows and columns of a selection.
		ta3 := NewTextArea("abc\ndef")
		_ = ta3.SetSelection(taSel(0, 3, 1, 2))
		e3 := NewEdit("Q\nR", taLoc(0, 2), taLoc(0, 2), true)
		e3.Do(ta3)
		ta3.WrappedDocument.Wrap(0)
		e3.After(ta3)
		want3 := taSel(1, 2, 2, 2)
		if ta3.Selection() != want3 {
			t.Errorf("multi-line selection = %+v, want %+v", ta3.Selection(), want3)
		}
	})

	t.Run("maintain false moves cursor to end", func(t *testing.T) {
		ta := NewTextArea("hello")
		_ = ta.SetSelection(taSel(0, 0, 0, 2))
		edit := NewEdit("XYZ", taLoc(0, 1), taLoc(0, 3), false)
		edit.Do(ta)
		edit.After(ta)
		if ta.Text() != "hXYZlo" {
			t.Errorf("text = %q", ta.Text())
		}
		if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 4)) {
			t.Errorf("selection = %+v, want cursor (0,4)", ta.Selection())
		}
	})

	t.Run("record selection false", func(t *testing.T) {
		ta := NewTextArea("abc")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
		edit := NewEdit("X", taLoc(0, 1), taLoc(0, 1), true)
		edit.Do(ta, false)
		if edit.OriginalSelection != nil {
			t.Errorf("original selection should be nil")
		}
	})

	t.Run("reversed locations", func(t *testing.T) {
		ta := NewTextArea("abcdef")
		edit := NewEdit("X", taLoc(0, 4), taLoc(0, 1), true)
		if edit.Top() != taLoc(0, 1) || edit.Bottom() != taLoc(0, 4) {
			t.Errorf("top/bottom = %v %v", edit.Top(), edit.Bottom())
		}
		edit.Do(ta)
		if ta.Text() != "aXef" {
			t.Errorf("text = %q", ta.Text())
		}
	})
}

func TestTextAreaEditHistory(t *testing.T) {
	newEditDone := func(ta *TextArea, text string, loc Location) *Edit {
		e := NewEdit(text, loc, loc, false)
		e.Do(ta)
		return e
	}

	t.Run("record batching", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(100, 2.0, 100)
		// Three single-char insertions batch together.
		for i, ch := range []string{"a", "b", "c"} {
			e := newEditDone(ta, ch, taLoc(0, i))
			if err := h.Record(e); err != nil {
				t.Fatalf("record: %v", err)
			}
		}
		if len(h.UndoStack()) != 1 || len(h.UndoStack()[0]) != 3 {
			t.Errorf("undo stack = %d batches", len(h.UndoStack()))
		}
		// Newline forces a checkpoint.
		e := newEditDone(ta, "\n", taLoc(0, 3))
		if err := h.Record(e); err != nil {
			t.Fatalf("record newline: %v", err)
		}
		if len(h.UndoStack()) != 2 {
			t.Errorf("undo stack after newline = %d batches", len(h.UndoStack()))
		}
		// Next single char starts another batch due to forced checkpoint.
		e = newEditDone(ta, "d", taLoc(1, 0))
		_ = h.Record(e)
		if len(h.UndoStack()) != 3 {
			t.Errorf("undo stack after forced checkpoint = %d batches", len(h.UndoStack()))
		}
	})

	t.Run("multi char isolated", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(100, 2.0, 100)
		e1 := newEditDone(ta, "ab", taLoc(0, 0))
		_ = h.Record(e1)
		e2 := newEditDone(ta, "c", taLoc(0, 2))
		_ = h.Record(e2)
		if len(h.UndoStack()) != 2 {
			t.Errorf("expected 2 batches, got %d", len(h.UndoStack()))
		}
	})

	t.Run("replacement vs insertion", func(t *testing.T) {
		ta := NewTextArea("abc")
		h := NewEditHistory(100, 2.0, 100)
		e1 := NewEdit("X", taLoc(0, 0), taLoc(0, 1), false)
		e1.Do(ta)
		_ = h.Record(e1)
		e2 := NewEdit("Y", taLoc(0, 0), taLoc(0, 1), false)
		e2.Do(ta)
		_ = h.Record(e2)
		// Both replacements batch together.
		if len(h.UndoStack()) != 1 || len(h.UndoStack()[0]) != 2 {
			t.Errorf("replacement batching failed: %d", len(h.UndoStack()))
		}
		e3 := NewEdit("Z", taLoc(0, 0), taLoc(0, 0), false)
		e3.Do(ta)
		_ = h.Record(e3)
		// Insertion after replacement starts a new batch.
		if len(h.UndoStack()) != 2 {
			t.Errorf("insertion after replacement = %d batches", len(h.UndoStack()))
		}
	})

	t.Run("max checkpoints", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(2, 2.0, 100)
		for i := 0; i < 4; i++ {
			e := newEditDone(ta, fmt.Sprintf("%d", i), taLoc(0, i))
			h.Checkpoint()
			_ = h.Record(e)
		}
		stack := h.UndoStack()
		if len(stack) != 2 {
			t.Fatalf("undo stack len = %d, want 2", len(stack))
		}
		if stack[0][0].Text != "2" || stack[1][0].Text != "3" {
			t.Errorf("oldest batches not discarded: %q %q", stack[0][0].Text, stack[1][0].Text)
		}
	})

	t.Run("zero max checkpoints", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(0, 2.0, 100)
		e := newEditDone(ta, "a", taLoc(0, 0))
		_ = h.Record(e)
		if len(h.UndoStack()) != 0 {
			t.Errorf("undo stack should be empty with max 0")
		}
		if h.PopUndo() != nil {
			t.Errorf("PopUndo should return nil")
		}
	})

	t.Run("pop undo redo", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(10, 2.0, 100)
		e1 := newEditDone(ta, "a", taLoc(0, 0))
		_ = h.Record(e1)
		h.Checkpoint()
		e2 := newEditDone(ta, "b", taLoc(0, 1))
		_ = h.Record(e2)

		batch := h.PopUndo()
		if len(batch) != 1 || batch[0] != e2 {
			t.Errorf("popped undo = %v", batch)
		}
		if len(h.RedoStack()) != 1 || len(h.UndoStack()) != 1 {
			t.Errorf("stacks after undo = %d %d", len(h.UndoStack()), len(h.RedoStack()))
		}
		batch = h.PopUndo()
		if len(batch) != 1 || batch[0] != e1 {
			t.Errorf("second popped undo = %v", batch)
		}
		if len(h.UndoStack()) != 0 || len(h.RedoStack()) != 2 {
			t.Errorf("stacks after second undo = %d %d", len(h.UndoStack()), len(h.RedoStack()))
		}
		redoBatch := h.PopRedo()
		if len(redoBatch) != 1 || redoBatch[0] != e1 {
			t.Errorf("popped redo = %v", redoBatch)
		}
		if len(h.UndoStack()) != 1 || len(h.RedoStack()) != 1 {
			t.Errorf("stacks after redo = %d %d", len(h.UndoStack()), len(h.RedoStack()))
		}
		redoBatch = h.PopRedo()
		if len(redoBatch) != 1 || redoBatch[0] != e2 {
			t.Errorf("second popped redo = %v", redoBatch)
		}
		if len(h.UndoStack()) != 2 || len(h.RedoStack()) != 0 {
			t.Errorf("stacks after second redo = %d %d", len(h.UndoStack()), len(h.RedoStack()))
		}
		if h.PopRedo() != nil {
			t.Errorf("expected nil redo")
		}
	})

	t.Run("record before do", func(t *testing.T) {
		h := NewEditHistory(10, 2.0, 100)
		e := NewEdit("a", taLoc(0, 0), taLoc(0, 0), false)
		err := h.Record(e)
		if err == nil {
			t.Fatalf("expected HistoryException")
		}
		if _, ok := errors.AsType[*HistoryException](err); !ok {
			t.Errorf("error type = %T", err)
		}
	})

	t.Run("no-op edit", func(t *testing.T) {
		ta := NewTextArea("abc")
		h := NewEditHistory(10, 2.0, 100)
		e := NewEdit("", taLoc(0, 1), taLoc(0, 1), false)
		e.Do(ta)
		if err := h.Record(e); err != nil {
			t.Errorf("record no-op: %v", err)
		}
		if len(h.UndoStack()) != 0 {
			t.Errorf("no-op should not record")
		}
	})

	t.Run("character limit", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(10, 2.0, 2)
		e1 := newEditDone(ta, "a", taLoc(0, 0))
		_ = h.Record(e1)
		e2 := newEditDone(ta, "b", taLoc(0, 1))
		_ = h.Record(e2)
		// characterCount=2; next char exceeds max 2 -> new batch.
		e3 := newEditDone(ta, "c", taLoc(0, 2))
		_ = h.Record(e3)
		if len(h.UndoStack()) != 2 {
			t.Errorf("char limit batches = %d, want 2", len(h.UndoStack()))
		}
	})

	t.Run("clear and checkpoint", func(t *testing.T) {
		ta := NewTextArea("")
		h := NewEditHistory(10, 2.0, 100)
		e := newEditDone(ta, "a", taLoc(0, 0))
		_ = h.Record(e)
		h.Clear()
		if len(h.UndoStack()) != 0 || len(h.RedoStack()) != 0 {
			t.Errorf("clear failed")
		}
		e2 := newEditDone(ta, "b", taLoc(0, 1))
		_ = h.Record(e2)
		if len(h.UndoStack()) != 1 || len(h.UndoStack()[0]) != 1 {
			t.Errorf("post-clear record = %d", len(h.UndoStack()))
		}
	})

	t.Run("negative max checkpoints panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Errorf("expected panic")
			}
		}()
		NewEditHistory(-1, 1, 1)
	})
}

// ---------------------------------------------------------------------------
// Construction, options and reactives
// ---------------------------------------------------------------------------

func TestTextAreaConstruction(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		ta := NewTextArea("hello\nworld")
		if ta.Text() != "hello\nworld" {
			t.Errorf("Text = %q", ta.Text())
		}
		if ta.Language() != "" {
			t.Errorf("Language = %q", ta.Language())
		}
		if ta.Theme() != "css" {
			t.Errorf("Theme = %q", ta.Theme())
		}
		if ta.ThemeObject() == nil || ta.ThemeObject().Name != "css" {
			t.Errorf("ThemeObject = %+v", ta.ThemeObject())
		}
		if ta.Selection() != (TextAreaSelection{}) {
			t.Errorf("Selection = %+v", ta.Selection())
		}
		if ta.ShowLineNumbers() || ta.LineNumberStart() != 1 || ta.IndentWidth() != 4 {
			t.Errorf("line number/indent defaults wrong")
		}
		if !ta.MatchCursorBracket() || !ta.CursorBlink() || !ta.SoftWrap() {
			t.Errorf("bool reactive defaults wrong")
		}
		if ta.ReadOnly() || !ta.ShowCursor() || ta.Compact() || !ta.HighlightCursorLine() {
			t.Errorf("bool reactive defaults wrong (2)")
		}
		if ta.CursorVisible() || ta.Suggestion() != "" || !ta.HideSuggestionOnBlur() || ta.Placeholder() != "" {
			t.Errorf("misc reactive defaults wrong")
		}
		if ta.TabBehavior != TabBehaviorFocus || ta.IndentType != IndentTypeSpaces {
			t.Errorf("tab behavior/indent type = %q %q", ta.TabBehavior, ta.IndentType)
		}
		if ta.History == nil || ta.History.MaxCheckpoints != 50 || ta.History.CheckpointTimer != 2.0 || ta.History.CheckpointMaxCharacters != 100 {
			t.Errorf("history defaults wrong: %+v", ta.History)
		}
		if ta.Document == nil || ta.WrappedDocument == nil || ta.Navigator == nil {
			t.Fatalf("document model not initialized")
		}
		if ta.WrappedDocument.Height() != 2 {
			t.Errorf("wrapped height = %d", ta.WrappedDocument.Height())
		}
		if ta.HasClass("-read-only") || ta.HasClass("-textual-compact") {
			t.Errorf("unexpected classes: %v", ta.Classes())
		}
	})

	t.Run("options", func(t *testing.T) {
		ta := NewTextArea(
			"abc",
			WithTextAreaLanguage("python"),
			WithTextAreaTheme("monokai"),
			WithTextAreaSoftWrap(false),
			WithTextAreaTabBehavior(TabBehaviorIndent),
			WithTextAreaReadOnly(true),
			WithTextAreaShowCursor(false),
			WithTextAreaShowLineNumbers(true),
			WithTextAreaLineNumberStart(10),
			WithTextAreaMaxCheckpoints(5),
			WithTextAreaCompact(true),
			WithTextAreaHighlightCursorLine(false),
			WithTextAreaPlaceholder("type here"),
			WithTextAreaTooltip("tip"),
			WithID("editor"),
			WithClasses("foo bar"),
			WithName("my-editor"),
			WithDisabled(true),
		)
		if ta.Language() != "python" || ta.Theme() != "monokai" {
			t.Errorf("language/theme = %q %q", ta.Language(), ta.Theme())
		}
		if ta.ThemeObject() == nil || ta.ThemeObject().Name != "monokai" {
			t.Errorf("theme object = %+v", ta.ThemeObject())
		}
		if ta.SoftWrap() || ta.TabBehavior != TabBehaviorIndent || !ta.ReadOnly() || ta.ShowCursor() {
			t.Errorf("options not applied")
		}
		if !ta.ShowLineNumbers() || ta.LineNumberStart() != 10 || ta.IndentWidth() != 4 {
			t.Errorf("line number options not applied")
		}
		if ta.History.MaxCheckpoints != 5 {
			t.Errorf("max checkpoints = %d", ta.History.MaxCheckpoints)
		}
		if !ta.Compact() || ta.HighlightCursorLine() {
			t.Errorf("compact/highlight options not applied")
		}
		if !ta.HasClass("-textual-compact") {
			t.Errorf("compact class missing: %v", ta.Classes())
		}
		if ta.Placeholder() != "type here" {
			t.Errorf("placeholder = %#v", ta.Placeholder())
		}
		if ta.Tooltip() != "tip" {
			t.Errorf("tooltip = %#v", ta.Tooltip())
		}
		if ta.ID() != "editor" || ta.Name() != "my-editor" || !ta.Disabled() {
			t.Errorf("widget options not applied: id=%q name=%q disabled=%v", ta.ID(), ta.Name(), ta.Disabled())
		}
		if !ta.HasClass("foo") || !ta.HasClass("bar") {
			t.Errorf("classes = %v", ta.Classes())
		}
	})

	t.Run("code editor defaults", func(t *testing.T) {
		ta := NewTextAreaCodeEditor("package main")
		if ta.Theme() != "monokai" {
			t.Errorf("code editor theme = %q", ta.Theme())
		}
		if ta.SoftWrap() {
			t.Errorf("code editor soft wrap should be false")
		}
		if ta.TabBehavior != TabBehaviorIndent {
			t.Errorf("code editor tab behavior = %q", ta.TabBehavior)
		}
		if !ta.ShowLineNumbers() {
			t.Errorf("code editor should show line numbers")
		}
		ta2 := NewTextAreaCodeEditor("x", WithTextAreaTheme("css"), WithTextAreaShowLineNumbers(false))
		if ta2.Theme() != "css" || ta2.ShowLineNumbers() {
			t.Errorf("code editor options override failed")
		}
	})

	t.Run("unsupported option panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Errorf("expected panic for unsupported option")
			}
		}()
		NewTextArea("", 42)
	})

	t.Run("invalid theme panics", func(t *testing.T) {
		defer func() {
			r := recover()
			if r == nil {
				t.Errorf("expected panic for invalid theme")
				return
			}
			err, ok := r.(*ThemeDoesNotExistError)
			if !ok {
				t.Errorf("panic type = %T, want *ThemeDoesNotExistError", r)
				return
			}
			if !strings.Contains(err.Error(), "'does-not-exist' is not a builtin theme") {
				t.Errorf("error message = %q", err.Error())
			}
		}()
		NewTextArea("", WithTextAreaTheme("does-not-exist"))
	})

	t.Run("read only class only after change", func(t *testing.T) {
		ta := NewTextArea("x", WithTextAreaReadOnly(true))
		if ta.HasClass("-read-only") {
			t.Errorf("initial read-only class should not be set (matches Python set_reactive)")
		}
		_ = ta.SetReadOnly(false)
		if ta.HasClass("-read-only") {
			t.Errorf("read-only class should not be set when false")
		}
		_ = ta.SetReadOnly(true)
		if !ta.HasClass("-read-only") {
			t.Errorf("read-only class should be set when changed to true")
		}
	})
}

func TestTextAreaReactives(t *testing.T) {
	ta := NewTextArea("abc")
	_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))

	// Selection validation clamps out-of-range locations.
	_ = ta.SetSelection(taSel(0, 99, 0, -5))
	if ta.Selection() != (TextAreaSelection{Start: taLoc(0, 3), End: taLoc(0, 0)}) {
		t.Errorf("selection not clamped: %+v", ta.Selection())
	}
	// Invalid row clamps to a zero-width column when the row is out of range.
	_ = ta.SetSelection(taSel(99, 99, -5, -5))
	if ta.Selection() != (TextAreaSelection{Start: taLoc(0, 0), End: taLoc(0, 0)}) {
		t.Errorf("out-of-range rows = %+v", ta.Selection())
	}

	// Reactive accessors.
	if err := ta.SetShowLineNumbers(true); err != nil || !ta.ShowLineNumbers() {
		t.Errorf("SetShowLineNumbers failed: %v", err)
	}
	if err := ta.SetLineNumberStart(7); err != nil || ta.LineNumberStart() != 7 {
		t.Errorf("SetLineNumberStart failed")
	}
	if err := ta.SetIndentWidth(2); err != nil || ta.IndentWidth() != 2 {
		t.Errorf("SetIndentWidth failed")
	}
	if err := ta.SetMatchCursorBracket(false); err != nil || ta.MatchCursorBracket() {
		t.Errorf("SetMatchCursorBracket failed")
	}
	if err := ta.SetCursorBlink(false); err != nil || ta.CursorBlink() {
		t.Errorf("SetCursorBlink failed")
	}
	if err := ta.SetSoftWrap(false); err != nil || ta.SoftWrap() {
		t.Errorf("SetSoftWrap failed")
	}
	if err := ta.SetReadOnly(true); err != nil || !ta.ReadOnly() {
		t.Errorf("SetReadOnly failed")
	}
	if err := ta.SetShowCursor(false); err != nil || ta.ShowCursor() {
		t.Errorf("SetShowCursor failed")
	}
	if err := ta.SetCompact(true); err != nil || !ta.Compact() {
		t.Errorf("SetCompact failed")
	}
	if err := ta.SetHighlightCursorLine(false); err != nil || ta.HighlightCursorLine() {
		t.Errorf("SetHighlightCursorLine failed")
	}
	if err := ta.SetCursorVisible(true); err != nil || !ta.CursorVisible() {
		t.Errorf("SetCursorVisible failed")
	}
	if err := ta.SetSuggestion("gg"); err != nil || ta.Suggestion() != "gg" {
		t.Errorf("SetSuggestion failed")
	}
	if err := ta.SetHideSuggestionOnBlur(false); err != nil || ta.HideSuggestionOnBlur() {
		t.Errorf("SetHideSuggestionOnBlur failed")
	}
	if err := ta.SetPlaceholder("hello"); err != nil || ta.Placeholder() != "hello" {
		t.Errorf("SetPlaceholder failed")
	}

	// Getter pointers for reactive binding.
	if ta.LanguageReactive() == nil || ta.ThemeReactive() == nil || ta.SelectionReactive() == nil ||
		ta.ShowLineNumbersReactive() == nil || ta.LineNumberStartReactive() == nil ||
		ta.IndentWidthReactive() == nil || ta.MatchCursorBracketReactive() == nil ||
		ta.CursorBlinkReactive() == nil || ta.SoftWrapReactive() == nil || ta.ReadOnlyReactive() == nil ||
		ta.ShowCursorReactive() == nil || ta.CompactReactive() == nil || ta.HighlightCursorLineReactive() == nil ||
		ta.CursorVisibleReactive() == nil || ta.SuggestionReactive() == nil ||
		ta.HideSuggestionOnBlurReactive() == nil || ta.PlaceholderReactive() == nil {
		t.Errorf("nil reactive accessor")
	}
}

func TestTextAreaThemesAndLanguages(t *testing.T) {
	t.Run("available themes", func(t *testing.T) {
		ta := NewTextArea("")
		themes := ta.AvailableThemes()
		for _, name := range []string{"css", "monokai", "dracula", "vscode_dark", "github_light"} {
			if _, ok := themes[name]; !ok {
				t.Errorf("builtin theme %q missing", name)
			}
		}
		custom := NewTextAreaTheme("custom", WithTextAreaThemeBaseStyle(richstyle.MustParseStyle("white on blue")))
		ta.RegisterTheme(custom)
		if _, ok := ta.AvailableThemes()["custom"]; !ok {
			t.Errorf("custom theme not listed")
		}
		if err := ta.SetTheme("custom"); err != nil {
			t.Fatalf("SetTheme(custom): %v", err)
		}
		if ta.ThemeObject().Name != "custom" {
			t.Errorf("theme object name = %q", ta.ThemeObject().Name)
		}
		if ta.ThemeObject() == custom {
			t.Errorf("theme object should be a clone of the registered theme")
		}
		// Builtin themes are retrievable and cloned.
		builtin := GetBuiltinTextAreaTheme("monokai")
		if builtin == nil || builtin.Name != "monokai" {
			t.Errorf("GetBuiltinTextAreaTheme(monokai) = %+v", builtin)
		}
		if GetBuiltinTextAreaTheme("missing") != nil {
			t.Errorf("expected nil for missing builtin theme")
		}
		all := BuiltinTextAreaThemes()
		if len(all) != 5 || all[0].Name != "css" || all[4].Name != "github_light" {
			t.Errorf("BuiltinTextAreaThemes = %d", len(all))
		}
		// Unknown theme returns ThemeDoesNotExistError.
		err := ta.SetTheme("unknown-theme")
		if err == nil {
			t.Errorf("expected error for unknown theme")
		} else if _, ok := errors.AsType[*ThemeDoesNotExistError](err); !ok {
			t.Errorf("error type = %T, want *ThemeDoesNotExistError", err)
		}
	})

	t.Run("available languages and registration", func(t *testing.T) {
		ta := NewTextArea("x := 1")
		languages := ta.AvailableLanguages()
		for _, name := range BuiltinLanguages {
			if _, ok := languages[name]; !ok {
				t.Errorf("builtin language %q missing", name)
			}
		}
		if len(languages) != len(BuiltinLanguages) {
			t.Errorf("available languages = %d, want %d", len(languages), len(BuiltinLanguages))
		}
		ta.RegisterLanguage("mylang", "language-obj", "(identifier) @variable")
		if _, ok := ta.AvailableLanguages()["mylang"]; !ok {
			t.Errorf("registered language missing")
		}
		ta.UpdateHighlightQuery("mylang", "(number) @number")
		if ta.languages["mylang"].HighlightQuery != "(number) @number" {
			t.Errorf("update highlight query did not update existing language")
		}
		ta.UpdateHighlightQuery("other", "(string) @string")
		if ta.languages["other"].HighlightQuery != "(string) @string" {
			t.Errorf("update highlight query did not add new language")
		}
	})

	t.Run("language switching", func(t *testing.T) {
		ta := NewTextArea("abc\ndef")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 2)))
		if err := ta.SetLanguage("python"); err != nil {
			t.Fatalf("SetLanguage: %v", err)
		}
		if ta.Language() != "python" {
			t.Errorf("language = %q", ta.Language())
		}
		// Without tree-sitter, the document falls back to plain text, preserving
		// the text but resetting the cursor.
		if ta.IsSyntaxAware() {
			t.Errorf("should not be syntax aware without tree-sitter")
		}
		if ta.Text() != "abc\ndef" {
			t.Errorf("text after language change = %q", ta.Text())
		}
		if ta.CursorLocation() != taLoc(0, 0) {
			t.Errorf("cursor after language change = %v", ta.CursorLocation())
		}
		if ta.Theme() != "css" {
			t.Errorf("language change should not affect theme")
		}
	})

	t.Run("builtin highlight queries", func(t *testing.T) {
		ta := NewTextArea("")
		for _, lang := range []string{"python", "rust", "go", "markdown", "json"} {
			if query := ta.getBuiltinHighlightQuery(lang); query == "" {
				t.Errorf("builtin highlight query for %q is empty", lang)
			}
		}
		if query := ta.getBuiltinHighlightQuery("nonexistent-language"); query != "" {
			t.Errorf("unknown language query = %q, want empty", query)
		}
	})

	t.Run("app theme fallback", func(t *testing.T) {
		ta := NewTextArea("")
		theme := ta.appTheme()
		if theme == nil {
			t.Errorf("appTheme returned nil")
		}
	})

	t.Run("register language and update query reloads current language", func(t *testing.T) {
		ta := NewTextArea("abc")
		_ = ta.SetLanguage("custom")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 2)))
		ta.UpdateHighlightQuery("custom", "(identifier) @variable")
		if ta.CursorLocation() != taLoc(0, 0) {
			t.Errorf("updating current language query should reload document and reset cursor")
		}
	})
}

func TestTextAreaThemeAPI(t *testing.T) {
	base := richstyle.MustParseStyle("white on blue")
	cursor := richstyle.MustParseStyle("black on yellow")
	gutter := richstyle.MustParseStyle("#808080")
	cursorLine := richstyle.MustParseStyle("on #111111")
	cursorLineGutter := richstyle.MustParseStyle("bold")
	bracket := richstyle.MustParseStyle("underline")
	selection := richstyle.MustParseStyle("white on #333333")
	syntax := map[string]richstyle.Style{"keyword": richstyle.MustParseStyle("bold red")}

	theme := NewTextAreaTheme("my-theme",
		WithTextAreaThemeBaseStyle(base),
		WithTextAreaThemeCursorStyle(cursor),
		WithTextAreaThemeGutterStyle(gutter),
		WithTextAreaThemeCursorLineStyle(cursorLine),
		WithTextAreaThemeCursorLineGutterStyle(cursorLineGutter),
		WithTextAreaThemeBracketMatchingStyle(bracket),
		WithTextAreaThemeSelectionStyle(selection),
		WithTextAreaThemeSyntaxStyles(syntax),
	)
	if theme.Name != "my-theme" {
		t.Errorf("name = %q", theme.Name)
	}
	if theme.BaseStyle == nil || theme.CursorStyle == nil || theme.GutterStyle == nil ||
		theme.CursorLineStyle == nil || theme.CursorLineGutterStyle == nil ||
		theme.BracketMatchingStyle == nil || theme.SelectionStyle == nil {
		t.Errorf("theme styles not set: %+v", theme)
	}
	clone := theme.Clone()
	if clone == theme || clone.BaseStyle == theme.BaseStyle {
		t.Errorf("Clone should deep copy styles")
	}
	if clone.SyntaxStyles["keyword"].IsNull() {
		t.Errorf("clone syntax styles missing")
	}
	// Mutating the clone must not affect the original.
	*clone.BaseStyle = richstyle.MustParseStyle("bold")
	if (theme.BaseStyle.Bold != nil && *theme.BaseStyle.Bold) || clone.BaseStyle.Bold == nil || !*clone.BaseStyle.Bold {
		t.Errorf("clone base style aliased original")
	}

	if style := theme.GetHighlight("keyword"); style == nil || style.IsNull() {
		t.Errorf("GetHighlight(keyword) = %v", style)
	}
	if style := theme.GetHighlight("missing"); style != nil {
		t.Errorf("GetHighlight(missing) = %v", style)
	}
	if style := (*TextAreaTheme)(nil).GetHighlight("keyword"); style != nil {
		t.Errorf("nil theme GetHighlight = %v", style)
	}

	// Pointer style options.
	theme2 := NewTextAreaTheme("ptr",
		WithTextAreaThemeBaseStylePtr(nil),
		WithTextAreaThemeCursorStylePtr(&cursor),
		WithTextAreaThemeGutterStylePtr(&gutter),
		WithTextAreaThemeCursorLineStylePtr(&cursorLine),
		WithTextAreaThemeCursorLineGutterStylePtr(&cursorLineGutter),
		WithTextAreaThemeBracketMatchingStylePtr(&bracket),
		WithTextAreaThemeSelectionStylePtr(&selection),
	)
	if theme2.BaseStyle != nil {
		t.Errorf("nil base style should stay nil")
	}
	if theme2.CursorStyle == nil || theme2.CursorStyle == &cursor {
		t.Errorf("cursor style pointer option should copy")
	}

	// GetBuiltinTextAreaTheme returns the shared builtin; Clone isolates it.
	monokai := GetBuiltinTextAreaTheme("monokai")
	if monokai == nil || monokai.BaseStyle == nil || monokai.GetHighlight("keyword") == nil {
		t.Errorf("monokai builtin incomplete")
	}
	ta := NewTextArea("abc", WithTextAreaTheme("monokai"))
	if ta.ThemeObject() == monokai {
		t.Errorf("TextArea theme should be a clone of the builtin")
	}
	if ta.ThemeObject().GetHighlight("keyword") == nil {
		t.Errorf("cloned theme missing syntax styles")
	}
}

func TestTextAreaCheckConsumeKey(t *testing.T) {
	ta := NewTextArea("")
	a := "a"
	tab := "tab"
	// Not read only, focus behavior: printable characters consumed, tab not.
	if !ta.CheckConsumeKey("a", &a) {
		t.Errorf("printable char should be consumed")
	}
	if !ta.CheckConsumeKey("tab", &tab) {
		t.Errorf("tab string character should be printable and consumed")
	}
	if ta.CheckConsumeKey("tab", nil) {
		t.Errorf("tab without character should not be consumed with focus behavior")
	}
	if ta.CheckConsumeKey("enter", nil) {
		t.Errorf("nil character should not be consumed")
	}
	// Indent behavior consumes tab.
	ta.TabBehavior = TabBehaviorIndent
	if !ta.CheckConsumeKey("tab", &tab) {
		t.Errorf("tab should be consumed with indent behavior")
	}
	if !ta.CheckConsumeKey("tab", nil) {
		t.Errorf("tab should be consumed with indent behavior even with nil character")
	}
	// Read only consumes nothing.
	_ = ta.SetReadOnly(true)
	if ta.CheckConsumeKey("a", &a) || ta.CheckConsumeKey("tab", &tab) {
		t.Errorf("read only should not consume keys")
	}
	// Non-printable character is not consumed.
	ta2 := NewTextArea("")
	ctrl := "\x01"
	if ta2.CheckConsumeKey("x", &ctrl) {
		t.Errorf("non-printable character should not be consumed")
	}
}

// ---------------------------------------------------------------------------
// Editing API, undo/redo and keyboard editing
// ---------------------------------------------------------------------------

func TestTextAreaEditingAPI(t *testing.T) {
	t.Run("insert delete replace clear", func(t *testing.T) {
		ta := NewTextArea("hello")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 5)))
		res := ta.Insert(" world")
		if ta.Text() != "hello world" || res.EndLocation != taLoc(0, 11) {
			t.Errorf("insert: text=%q res=%+v", ta.Text(), res)
		}
		if ta.CursorLocation() != taLoc(0, 11) {
			t.Errorf("cursor after insert = %v", ta.CursorLocation())
		}

		// Insert at explicit location, maintaining selection offset.
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 11)))
		loc := taLoc(0, 0)
		res = ta.Insert("X", loc)
		if ta.Text() != "Xhello world" || res.EndLocation != taLoc(0, 1) {
			t.Errorf("insert at location: text=%q res=%+v", ta.Text(), res)
		}
		if ta.CursorLocation() != taLoc(0, 12) {
			t.Errorf("cursor after insert at start = %v", ta.CursorLocation())
		}

		// Insert with maintain_selection_offset false moves the cursor.
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 12)))
		_ = ta.Insert("Y", taLoc(0, 0), false)
		if ta.Text() != "YXhello world" || ta.CursorLocation() != taLoc(0, 1) {
			t.Errorf("insert maintain=false: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
		}

		// Delete range.
		res = ta.Delete(taLoc(0, 0), taLoc(0, 2), false)
		if ta.Text() != "hello world" || res.ReplacedText != "YX" || res.EndLocation != taLoc(0, 0) {
			t.Errorf("delete: text=%q res=%+v", ta.Text(), res)
		}

		// Replace range.
		res = ta.Replace("HI", taLoc(0, 0), taLoc(0, 5), false)
		if ta.Text() != "HI world" || res.ReplacedText != "hello" || res.EndLocation != taLoc(0, 2) {
			t.Errorf("replace: text=%q res=%+v", ta.Text(), res)
		}

		// Clear.
		res = ta.Clear()
		if ta.Text() != "" || res.ReplacedText != "HI world" {
			t.Errorf("clear: text=%q res=%+v", ta.Text(), res)
		}
		if ta.CursorLocation() != taLoc(0, 0) {
			t.Errorf("cursor after clear = %v", ta.CursorLocation())
		}
	})

	t.Run("multiline edit updates wrapped document", func(t *testing.T) {
		ta := NewTextArea("abcdef")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		ta.Insert("\n")
		if ta.Text() != "abc\ndef" || ta.Document.LineCount() != 2 {
			t.Errorf("text = %q", ta.Text())
		}
		if ta.WrappedDocument.Height() != 2 {
			t.Errorf("wrapped height = %d, want 2", ta.WrappedDocument.Height())
		}
		if ta.CursorLocation() != taLoc(1, 0) {
			t.Errorf("cursor = %v", ta.CursorLocation())
		}
	})

	t.Run("suggestion cleared or trimmed by edit", func(t *testing.T) {
		ta := NewTextArea("")
		_ = ta.SetSuggestion("hello")
		ta.Insert("he")
		if ta.Suggestion() != "llo" {
			t.Errorf("suggestion after prefix insert = %q, want llo", ta.Suggestion())
		}
		ta.Insert("x")
		if ta.Suggestion() != "" {
			t.Errorf("suggestion after non-prefix insert = %q, want empty", ta.Suggestion())
		}
	})

	t.Run("load text clears history and resets selection", func(t *testing.T) {
		ta := NewTextArea("abc")
		ta.Insert("x")
		if len(ta.History.UndoStack()) == 0 {
			t.Fatalf("expected history entry")
		}
		ta.LoadText("new\ntext")
		if ta.Text() != "new\ntext" || len(ta.History.UndoStack()) != 0 || len(ta.History.RedoStack()) != 0 {
			t.Errorf("load text: %q history=%d/%d", ta.Text(), len(ta.History.UndoStack()), len(ta.History.RedoStack()))
		}
		if ta.CursorLocation() != taLoc(0, 0) {
			t.Errorf("cursor after load = %v", ta.CursorLocation())
		}
		ta.SetText("other")
		if ta.Text() != "other" {
			t.Errorf("SetText failed: %q", ta.Text())
		}
	})

	t.Run("gutter width changes trigger full rewrap", func(t *testing.T) {
		ta := NewTextArea("1\n2\n3\n4\n5\n6\n7\n8")
		if ta.GutterWidth() != 0 {
			t.Errorf("gutter width without numbers = %d", ta.GutterWidth())
		}
		_ = ta.SetShowLineNumbers(true)
		if ta.GutterWidth() != 3 {
			t.Errorf("gutter width with numbers = %d, want 3", ta.GutterWidth())
		}
		ta.Insert("\n", taLoc(0, 0), false)
		if ta.Document.LineCount() != 9 {
			t.Errorf("line count = %d", ta.Document.LineCount())
		}
		if ta.GutterWidth() != 3 {
			t.Errorf("gutter width after edit = %d", ta.GutterWidth())
		}
		// Crossing into double digit line numbers widens the gutter.
		ta.Insert("\n", taLoc(0, 0), false)
		if ta.Document.LineCount() != 10 || ta.GutterWidth() != 4 {
			t.Errorf("line count/gutter = %d/%d, want 10/4", ta.Document.LineCount(), ta.GutterWidth())
		}
	})
}

func TestTextAreaUndoRedo(t *testing.T) {
	t.Run("single edits", func(t *testing.T) {
		ta := NewTextArea("")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta.Insert("a")
		ta.Insert("b")
		ta.Insert("c")
		if ta.Text() != "abc" {
			t.Fatalf("text = %q", ta.Text())
		}
		if len(ta.History.UndoStack()) != 1 {
			t.Fatalf("expected one batched undo, got %d", len(ta.History.UndoStack()))
		}
		ta.Undo()
		if ta.Text() != "" {
			t.Errorf("after undo text = %q, want empty", ta.Text())
		}
		if len(ta.History.RedoStack()) != 1 {
			t.Errorf("redo stack = %d", len(ta.History.RedoStack()))
		}
		ta.Redo()
		if ta.Text() != "abc" {
			t.Errorf("after redo text = %q, want abc", ta.Text())
		}
		ta.ActionUndo()
		if ta.Text() != "" {
			t.Errorf("after action undo text = %q", ta.Text())
		}
		ta.ActionRedo()
		if ta.Text() != "abc" {
			t.Errorf("after action redo text = %q", ta.Text())
		}
		// Redo with empty stack is a no-op.
		ta.Redo()
		if ta.Text() != "abc" {
			t.Errorf("extra redo changed text to %q", ta.Text())
		}
	})

	t.Run("multi line and cursor restoration", func(t *testing.T) {
		ta := NewTextArea("abc")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		ta.Insert("\ndef")
		if ta.Text() != "abc\ndef" || ta.CursorLocation() != taLoc(1, 3) {
			t.Fatalf("after insert text=%q cursor=%v", ta.Text(), ta.CursorLocation())
		}
		ta.Undo()
		if ta.Text() != "abc" {
			t.Errorf("after undo text = %q", ta.Text())
		}
		if ta.CursorLocation() != taLoc(0, 3) {
			t.Errorf("cursor after undo = %v, want (0,3)", ta.CursorLocation())
		}
		if ta.WrappedDocument.Height() != 1 {
			t.Errorf("wrapped height after undo = %d", ta.WrappedDocument.Height())
		}
		ta.Redo()
		if ta.Text() != "abc\ndef" || ta.CursorLocation() != taLoc(1, 3) {
			t.Errorf("after redo text=%q cursor=%v", ta.Text(), ta.CursorLocation())
		}
	})

	t.Run("undo with empty history", func(t *testing.T) {
		ta := NewTextArea("abc")
		ta.Undo()
		ta.Redo()
		if ta.Text() != "abc" {
			t.Errorf("text changed by empty undo/redo: %q", ta.Text())
		}
	})

	t.Run("replacement batch", func(t *testing.T) {
		ta := NewTextArea("abc")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		ta.Insert("X", taLoc(0, 0), false)
		ta.Insert("Y", taLoc(0, 0), false)
		if ta.Text() != "YXabc" {
			t.Fatalf("text = %q", ta.Text())
		}
		// Both are insertions so they batch; undo removes both.
		ta.Undo()
		if ta.Text() != "abc" {
			t.Errorf("after batched undo text = %q, want abc", ta.Text())
		}
		ta.Redo()
		if ta.Text() != "YXabc" {
			t.Errorf("after batched redo text = %q, want YXabc", ta.Text())
		}
	})
}

func TestTextAreaDeleteActions(t *testing.T) {
	t.Run("delete left and right", func(t *testing.T) {
		ta := NewTextArea("abc")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 2)))
		ta.ActionDeleteLeft()
		if ta.Text() != "ac" || ta.CursorLocation() != taLoc(0, 1) {
			t.Errorf("delete left: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
		}
		ta.ActionDeleteRight()
		if ta.Text() != "a" || ta.CursorLocation() != taLoc(0, 1) {
			t.Errorf("delete right: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
		}
		// At start, delete left does nothing.
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta.ActionDeleteLeft()
		if ta.Text() != "a" {
			t.Errorf("delete left at start changed text to %q", ta.Text())
		}
		// Delete left joins lines at column 0.
		ta2 := NewTextArea("ab\ncd")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(1, 0)))
		ta2.ActionDeleteLeft()
		if ta2.Text() != "abcd" || ta2.CursorLocation() != taLoc(0, 2) {
			t.Errorf("delete left join: text=%q cursor=%v", ta2.Text(), ta2.CursorLocation())
		}
		// Delete right at end of line joins next line.
		ta3 := NewTextArea("ab\ncd")
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 2)))
		ta3.ActionDeleteRight()
		if ta3.Text() != "abcd" || ta3.CursorLocation() != taLoc(0, 2) {
			t.Errorf("delete right join: text=%q cursor=%v", ta3.Text(), ta3.CursorLocation())
		}
	})

	t.Run("selection deletion", func(t *testing.T) {
		ta := NewTextArea("hello world")
		_ = ta.SetSelection(taSel(0, 0, 0, 5))
		ta.ActionDeleteLeft()
		if ta.Text() != " world" {
			t.Errorf("delete selected = %q", ta.Text())
		}
		ta2 := NewTextArea("hello world")
		_ = ta2.SetSelection(taSel(0, 0, 0, 5))
		ta2.ActionDeleteRight()
		if ta2.Text() != " world" {
			t.Errorf("delete right selected = %q", ta2.Text())
		}
	})

	t.Run("delete line", func(t *testing.T) {
		ta := NewTextArea("one\ntwo\nthree")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 1)))
		ta.ActionDeleteLine()
		if ta.Text() != "one\nthree" {
			t.Errorf("delete line = %q", ta.Text())
		}
		// Last line deletion.
		ta2 := NewTextArea("one\ntwo")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(1, 0)))
		ta2.ActionDeleteLine()
		if ta2.Text() != "one\n" {
			t.Errorf("delete last line = %q", ta2.Text())
		}
		// Selection ending at column 0 does not delete the end line.
		ta3 := NewTextArea("one\ntwo\nthree")
		_ = ta3.SetSelection(taSel(0, 1, 2, 0))
		ta3.ActionDeleteLine()
		if ta3.Text() != "three" {
			t.Errorf("delete line selection = %q", ta3.Text())
		}
	})

	t.Run("delete word left", func(t *testing.T) {
		ta := NewTextArea("foo bar baz")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 11)))
		ta.ActionDeleteWordLeft()
		if ta.Text() != "foo bar " {
			t.Errorf("delete word left = %q", ta.Text())
		}
		ta.ActionDeleteWordLeft()
		if ta.Text() != "foo " {
			t.Errorf("delete word left 2 = %q", ta.Text())
		}
		ta.ActionDeleteWordLeft()
		if ta.Text() != "" {
			t.Errorf("delete word left 3 = %q", ta.Text())
		}
		ta.ActionDeleteWordLeft()
		if ta.Text() != "" {
			t.Errorf("delete word left at start = %q", ta.Text())
		}
		// Deletes across lines.
		ta2 := NewTextArea("one\ntwo")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(1, 0)))
		ta2.ActionDeleteWordLeft()
		if ta2.Text() != "onetwo" {
			t.Errorf("delete word left across lines = %q", ta2.Text())
		}
	})

	t.Run("delete word right", func(t *testing.T) {
		ta := NewTextArea("foo bar baz")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta.ActionDeleteWordRight()
		if ta.Text() != " bar baz" {
			t.Errorf("delete word right = %q", ta.Text())
		}
		ta2 := NewTextArea("foo   bar")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta2.ActionDeleteWordRight()
		if ta2.Text() != "   bar" {
			t.Errorf("delete word right whitespace = %q", ta2.Text())
		}
		ta3 := NewTextArea("one\ntwo")
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		ta3.ActionDeleteWordRight()
		if ta3.Text() != "onetwo" {
			t.Errorf("delete word right join = %q", ta3.Text())
		}
		ta4 := NewTextArea("abc")
		_ = ta4.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		ta4.ActionDeleteWordRight()
		if ta4.Text() != "abc" {
			t.Errorf("delete word right at end = %q", ta4.Text())
		}
	})

	t.Run("delete to start and end of line", func(t *testing.T) {
		ta := NewTextArea("hello world")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 5)))
		ta.ActionDeleteToStartOfLine()
		if ta.Text() != " world" {
			t.Errorf("delete to start = %q", ta.Text())
		}
		ta2 := NewTextArea("hello world")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(0, 5)))
		ta2.ActionDeleteToEndOfLine()
		if ta2.Text() != "hello" {
			t.Errorf("delete to end = %q", ta2.Text())
		}
		// At column 0, delete to start removes the previous line's newline.
		ta3 := NewTextArea("ab\ncd")
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(1, 0)))
		ta3.ActionDeleteToStartOfLine()
		if ta3.Text() != "abcd" {
			t.Errorf("delete to start at col 0 = %q", ta3.Text())
		}
	})

	t.Run("delete to end of line or delete line", func(t *testing.T) {
		ta := NewTextArea("hello world\nnext")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 5)))
		ta.ActionDeleteToEndOfLineOrDeleteLine()
		if ta.Text() != "hello\nnext" {
			t.Errorf("delete to end or line (middle) = %q", ta.Text())
		}
		ta2 := NewTextArea("hello\n\nworld")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(1, 0)))
		ta2.ActionDeleteToEndOfLineOrDeleteLine()
		if ta2.Text() != "hello\nworld" {
			t.Errorf("delete to end or line (empty) = %q", ta2.Text())
		}
		ta3 := NewTextArea("hello\nworld")
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 5)))
		ta3.ActionDeleteToEndOfLineOrDeleteLine()
		if ta3.Text() != "helloworld" {
			t.Errorf("delete to end or line (at end) = %q", ta3.Text())
		}
	})

	t.Run("read only blocks edits", func(t *testing.T) {
		ta := NewTextArea("abc", WithTextAreaReadOnly(true))
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
		ta.ActionDeleteLeft()
		ta.ActionDeleteRight()
		ta.ActionDeleteLine()
		ta.ActionDeleteWordLeft()
		ta.ActionDeleteWordRight()
		ta.ActionDeleteToStartOfLine()
		ta.ActionDeleteToEndOfLine()
		ta.ActionDeleteToEndOfLineOrDeleteLine()
		ta.ActionCut()
		ta.ActionPaste()
		if ta.Text() != "abc" {
			t.Errorf("read only actions changed text to %q", ta.Text())
		}
		// Programmatic API still works.
		ta.Insert("X")
		if ta.Text() != "aXbc" {
			t.Errorf("programmatic insert in read only = %q", ta.Text())
		}
	})
}

func TestTextAreaClipboardActions(t *testing.T) {
	ta := NewTextArea("hello world")
	_ = ta.SetSelection(taSel(0, 0, 0, 5))
	if err := ta.ActionCopy(); err != nil {
		t.Errorf("ActionCopy error = %v", err)
	}
	// No selection: ActionCopy returns SkipAction.
	_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
	err := ta.ActionCopy()
	if _, ok := errors.AsType[*txbinding.SkipAction](err); !ok {
		t.Errorf("ActionCopy with no selection = %T, want *SkipAction", err)
	}
	// Cut with selection removes it.
	_ = ta.SetSelection(taSel(0, 0, 0, 5))
	ta.ActionCut()
	if ta.Text() != " world" {
		t.Errorf("cut selection text = %q", ta.Text())
	}
	// Cut with no selection deletes the line.
	ta2 := NewTextArea("one\ntwo")
	_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
	ta2.ActionCut()
	if ta2.Text() != "two" {
		t.Errorf("cut line text = %q", ta2.Text())
	}
	// Paste with no app is a no-op.
	ta3 := NewTextArea("abc")
	_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
	ta3.ActionPaste()
	if ta3.Text() != "abc" {
		t.Errorf("paste without app changed text to %q", ta3.Text())
	}
}

// ---------------------------------------------------------------------------
// Cursor movement
// ---------------------------------------------------------------------------

func TestTextAreaCursorMovement(t *testing.T) {
	t.Run("left right up down", func(t *testing.T) {
		ta := NewTextArea("foo bar\n  baz qux\nend")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 4)))
		ta.ActionCursorLeft()
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 3), "cursor left")
		ta.ActionCursorRight()
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 4), "cursor right")
		// Right at end of line goes to start of next line.
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 7)))
		ta.ActionCursorRight()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 0), "cursor right newline")
		// Left at start of line goes to end of previous line.
		ta.ActionCursorLeft()
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 7), "cursor left newline")
		// Down preserves visual column.
		ta.MoveCursor(taLoc(0, 4))
		ta.ActionCursorDown()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 4), "cursor down")
		ta.ActionCursorDown()
		taRequireLoc(t, ta.CursorLocation(), taLoc(2, 3), "cursor down clamped")
		ta.ActionCursorUp()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 4), "cursor up restores column")
		ta.ActionCursorUp()
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 4), "cursor up")
		// Up on first line stays at start.
		ta.ActionCursorUp()
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 0), "cursor up at top")
		// Left at start of document stays.
		ta.ActionCursorLeft()
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 0), "cursor left at start")
	})

	t.Run("line start and end", func(t *testing.T) {
		ta := NewTextArea("foo bar\n  baz qux\nend")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 8)))
		ta.ActionCursorLineStart()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 2), "smart home first press")
		ta.ActionCursorLineStart()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 0), "smart home second press")
		ta.ActionCursorLineStart()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 2), "smart home at zero")
		ta.ActionCursorLineEnd()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 9), "line end")
		ta.ActionCursorLineEnd()
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 9), "line end again")
		// Getters.
		taRequireLoc(t, ta.GetCursorLineStartLocation(), taLoc(1, 0), "GetCursorLineStartLocation")
		taRequireLoc(t, ta.GetCursorLineStartLocation(true), taLoc(1, 2), "GetCursorLineStartLocation smart")
		taRequireLoc(t, ta.GetCursorLineEndLocation(), taLoc(1, 9), "GetCursorLineEndLocation")
		taRequireLoc(t, ta.GetCursorLeftLocation(), taLoc(1, 8), "GetCursorLeftLocation")
		taRequireLoc(t, ta.GetCursorRightLocation(), taLoc(2, 0), "GetCursorRightLocation")
		taRequireLoc(t, ta.GetCursorUpLocation(), taLoc(0, 7), "GetCursorUpLocation")
		taRequireLoc(t, ta.GetCursorDownLocation(), taLoc(2, 3), "GetCursorDownLocation")
	})

	t.Run("selection movement", func(t *testing.T) {
		ta := NewTextArea("abcdef\nghijkl")
		_ = ta.SetSelection(taSel(0, 1, 0, 4))
		// Moving left without select collapses to min.
		ta.ActionCursorLeft()
		if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 1)) {
			t.Errorf("left collapse = %+v", ta.Selection())
		}
		// Moving right with select extends from anchor.
		_ = ta.SetSelection(taSel(0, 1, 0, 1))
		ta.ActionCursorRight(true)
		if ta.Selection() != taSel(0, 1, 0, 2) {
			t.Errorf("right select = %+v", ta.Selection())
		}
		ta.ActionCursorRight(true)
		if ta.Selection() != taSel(0, 1, 0, 3) {
			t.Errorf("right select 2 = %+v", ta.Selection())
		}
		// Moving right without select collapses to max.
		ta.ActionCursorRight()
		if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 3)) {
			t.Errorf("right collapse = %+v", ta.Selection())
		}
		// Shift+down selects.
		ta.MoveCursor(taLoc(0, 2))
		ta.ActionCursorDown(true)
		if ta.Selection() != taSel(0, 2, 1, 2) {
			t.Errorf("down select = %+v", ta.Selection())
		}
		// Shift+up from selection expands/collapses using anchor.
		ta.ActionCursorUp(true)
		if ta.Selection() != taSel(0, 2, 0, 2) {
			t.Errorf("up select = %+v", ta.Selection())
		}
		// Line end/start selection.
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta.ActionCursorLineEnd(true)
		if ta.Selection() != taSel(0, 0, 0, 6) {
			t.Errorf("line end select = %+v", ta.Selection())
		}
		ta.ActionCursorLineStart(true)
		if ta.Selection() != taSel(0, 0, 0, 0) {
			t.Errorf("line start select = %+v", ta.Selection())
		}
	})

	t.Run("word movement", func(t *testing.T) {
		ta := NewTextArea("foo bar  baz")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		want := []int{3, 7, 12, 12}
		for _, column := range want {
			ta.ActionCursorWordRight()
			taRequireLoc(t, ta.CursorLocation(), taLoc(0, column), "word right")
		}
		wantLeft := []int{9, 4, 0, 0}
		for _, column := range wantLeft {
			ta.ActionCursorWordLeft()
			taRequireLoc(t, ta.CursorLocation(), taLoc(0, column), "word left")
		}
		// Word left across lines.
		ta2 := NewTextArea("abc\ndef ghi")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(1, 0)))
		ta2.ActionCursorWordLeft()
		taRequireLoc(t, ta2.CursorLocation(), taLoc(0, 3), "word left across lines")
		// Word right across lines.
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		ta2.ActionCursorWordRight()
		taRequireLoc(t, ta2.CursorLocation(), taLoc(1, 0), "word right across lines")
		// Getter functions.
		ta3 := NewTextArea("hello world")
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 11)))
		taRequireLoc(t, ta3.GetCursorWordLeftLocation(), taLoc(0, 6), "word left location")
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 6)))
		taRequireLoc(t, ta3.GetCursorWordRightLocation(), taLoc(0, 11), "word right location")
		// Word select.
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta3.ActionCursorWordRight(true)
		if ta3.Selection() != taSel(0, 0, 0, 5) {
			t.Errorf("word right select = %+v", ta3.Selection())
		}
		ta3.ActionCursorWordLeft(true)
		if ta3.Selection() != taSel(0, 0, 0, 0) {
			t.Errorf("word left select = %+v", ta3.Selection())
		}
		// show_cursor false disables word movement.
		_ = ta3.SetShowCursor(false)
		_ = ta3.SetSelection(TextAreaSelectionCursor(taLoc(0, 0)))
		ta3.ActionCursorWordRight()
		if ta3.CursorLocation() != taLoc(0, 0) {
			t.Errorf("word right with show_cursor false moved cursor to %v", ta3.CursorLocation())
		}
	})

	t.Run("suggestion accept", func(t *testing.T) {
		ta := NewTextArea("hel")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 3)))
		_ = ta.SetSuggestion("lo")
		ta.ActionCursorRight()
		if ta.Text() != "hello" {
			t.Errorf("suggestion accept text = %q", ta.Text())
		}
		if ta.Suggestion() != "" {
			t.Errorf("suggestion after accept = %q", ta.Suggestion())
		}
		if ta.CursorLocation() != taLoc(0, 5) {
			t.Errorf("cursor after suggestion accept = %v", ta.CursorLocation())
		}
	})

	t.Run("select line and all", func(t *testing.T) {
		ta := NewTextArea("one\ntwo\nthree")
		ta.SelectLine(1)
		if ta.Selection() != taSel(1, 0, 1, 3) {
			t.Errorf("SelectLine(1) = %+v", ta.Selection())
		}
		ta.SelectLine(-1)
		if ta.Selection() != taSel(2, 0, 2, 5) {
			t.Errorf("SelectLine(-1) = %+v", ta.Selection())
		}
		ta.SelectLine(10)
		if ta.Selection() != taSel(2, 0, 2, 5) {
			t.Errorf("SelectLine out of range changed selection to %+v", ta.Selection())
		}
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
		ta.ActionSelectLine()
		if ta.Selection() != taSel(0, 0, 0, 3) {
			t.Errorf("ActionSelectLine = %+v", ta.Selection())
		}
		ta.ActionSelectAll()
		if ta.Selection() != taSel(0, 0, 2, 5) {
			t.Errorf("ActionSelectAll = %+v", ta.Selection())
		}
		if ta.SelectedText() != "one\ntwo\nthree" {
			t.Errorf("SelectedText = %q", ta.SelectedText())
		}
	})

	t.Run("cursor state properties", func(t *testing.T) {
		ta := NewTextArea("ab\ncd")
		if !ta.CursorAtFirstLine() || ta.CursorAtLastLine() || !ta.CursorAtStartOfLine() ||
			!ta.CursorAtStartOfText() || ta.CursorAtEndOfLine() || ta.CursorAtEndOfText() {
			t.Errorf("cursor state at start wrong")
		}
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 2)))
		if !ta.CursorAtEndOfLine() || ta.CursorAtEndOfText() || ta.CursorAtStartOfText() {
			t.Errorf("cursor state at (0,2) wrong")
		}
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 2)))
		if !ta.CursorAtLastLine() || !ta.CursorAtEndOfLine() || !ta.CursorAtEndOfText() || ta.CursorAtFirstLine() {
			t.Errorf("cursor state at end wrong")
		}
		if ta.CursorLocation() != taLoc(1, 2) {
			t.Errorf("CursorLocation = %v", ta.CursorLocation())
		}
	})

	t.Run("move cursor helpers", func(t *testing.T) {
		ta := NewTextArea("abc\ndefgh")
		ta.MoveCursor(taLoc(1, 3))
		if ta.CursorLocation() != taLoc(1, 3) {
			t.Errorf("MoveCursor = %v", ta.CursorLocation())
		}
		if ta.Navigator.LastXOffset != 3 {
			t.Errorf("LastXOffset = %d, want 3", ta.Navigator.LastXOffset)
		}
		ta.MoveCursor(taLoc(0, 1), true)
		if ta.Selection() != taSel(1, 3, 0, 1) {
			t.Errorf("MoveCursor select = %+v", ta.Selection())
		}
		ta.MoveCursorRelative(1, 1, false)
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 2), "MoveCursorRelative")
		ta.MoveCursorRelative(99, 99, false)
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 0), "MoveCursorRelative clamp")
		ta.MoveCursorRelative(-99, -99, false)
		taRequireLoc(t, ta.CursorLocation(), taLoc(0, 0), "MoveCursorRelative clamp top")
		ta.SetCursorLocation(taLoc(1, 2))
		taRequireLoc(t, ta.CursorLocation(), taLoc(1, 2), "SetCursorLocation")
		// SetCursorLocation keeps the anchor when a selection exists.
		_ = ta.SetSelection(taSel(0, 1, 0, 2))
		ta.SetCursorLocation(taLoc(1, 1))
		if ta.Selection() != taSel(0, 1, 1, 1) {
			t.Errorf("SetCursorLocation with selection = %+v", ta.Selection())
		}
		// ClampVisitable.
		taRequireLoc(t, ta.ClampVisitable(taLoc(99, 99)), taLoc(1, 0), "ClampVisitable bottom")
		taRequireLoc(t, ta.ClampVisitable(taLoc(-1, 2)), taLoc(0, 2), "ClampVisitable negative row")
		taRequireLoc(t, ta.ClampVisitable(taLoc(0, 99)), taLoc(0, 3), "ClampVisitable column")
		// Column width helpers.
		if got := ta.CellWidthToColumnIndex(2, 0); got != 2 {
			t.Errorf("CellWidthToColumnIndex = %d", got)
		}
		if got := ta.GetColumnWidth(0, 2); got != 2 {
			t.Errorf("GetColumnWidth = %d", got)
		}
		ta2 := NewTextArea("\tab")
		_ = ta2.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
		if got := ta2.GetColumnWidth(0, 1); got != 4 {
			t.Errorf("GetColumnWidth tab = %d, want 4", got)
		}
		if got := ta2.GetColumnWidth(0, 2); got != 5 {
			t.Errorf("GetColumnWidth tab+char = %d, want 5", got)
		}
	})

	t.Run("cursor screen offset", func(t *testing.T) {
		ta := NewTextArea("abc\ndef")
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 2)))
		ta.recomputeCursorOffset()
		// Without mounting, content region is zero and gutter is zero.
		off := ta.CursorScreenOffset()
		if off.X != 2 || off.Y != 1 {
			t.Errorf("CursorScreenOffset = %+v, want (2,1)", off)
		}
		_ = ta.SetShowLineNumbers(true)
		off = ta.CursorScreenOffset()
		if off.X != 2+3 || off.Y != 1-ta.ScrollOffset().Y {
			t.Errorf("CursorScreenOffset with gutter = %+v, want x=5 y=%d", off, 1-ta.ScrollOffset().Y)
		}
	})

	t.Run("page up down without cursor scrolls", func(t *testing.T) {
		ta := NewTextArea("abc", WithTextAreaReadOnly(true), WithTextAreaShowCursor(false))
		_ = ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 1)))
		// With no cursor, page actions scroll instead of moving the cursor.
		ta.ActionCursorLeft()
		ta.ActionCursorRight()
		ta.ActionCursorUp()
		ta.ActionCursorDown()
		ta.ActionCursorLineStart()
		ta.ActionCursorLineEnd()
		ta.ActionCursorPageUp()
		ta.ActionCursorPageDown()
		if ta.CursorLocation() != taLoc(0, 1) {
			t.Errorf("cursor moved despite no usable cursor: %v", ta.CursorLocation())
		}
	})
}

func TestTextAreaFindMatchingBracket(t *testing.T) {
	t.Run("pairs and nesting", func(t *testing.T) {
		ta := NewTextArea("([{}])")
		cases := []struct {
			bracket string
			from    Location
			want    *Location
		}{
			{"(", taLoc(0, 0), ptrLoc(5)},
			{")", taLoc(0, 5), ptrLoc(0)},
			{"[", taLoc(0, 1), ptrLoc(4)},
			{"]", taLoc(0, 4), ptrLoc(1)},
			{"{", taLoc(0, 2), ptrLoc(3)},
			{"}", taLoc(0, 3), ptrLoc(2)},
			{"a", taLoc(0, 0), nil},
			{"", taLoc(0, 0), nil},
		}
		for _, tc := range cases {
			got := ta.FindMatchingBracket(tc.bracket, tc.from)
			if tc.want == nil {
				if got != nil {
					t.Errorf("FindMatchingBracket(%q, %v) = %v, want nil", tc.bracket, tc.from, *got)
				}
			} else if got == nil || *got != *tc.want {
				t.Errorf("FindMatchingBracket(%q, %v) = %v, want %v", tc.bracket, tc.from, got, *tc.want)
			}
		}
	})

	t.Run("unmatched and mismatched", func(t *testing.T) {
		cases := []struct {
			text    string
			bracket string
			from    Location
		}{
			{"(abc", "(", taLoc(0, 0)},
			{"abc)", ")", taLoc(0, 3)},
			{"(]", "(", taLoc(0, 0)},
			{"([)]", "(", taLoc(0, 0)},
			{"([)]", ")", taLoc(0, 3)},
		}
		for _, tc := range cases {
			ta := NewTextArea(tc.text)
			if got := ta.FindMatchingBracket(tc.bracket, tc.from); got != nil {
				t.Errorf("FindMatchingBracket(%q, %q, %v) = %v, want nil", tc.text, tc.bracket, tc.from, *got)
			}
		}
	})

	t.Run("multiline and unicode", func(t *testing.T) {
		ta := NewTextArea("αβ(γ\nδ[ε]ζ\nη)")
		// Opening paren at (0,2) matches closing at (2,1).
		if got := ta.FindMatchingBracket("(", taLoc(0, 2)); got == nil || *got != taLoc(2, 1) {
			t.Errorf("multiline open match = %v", got)
		}
		if got := ta.FindMatchingBracket(")", taLoc(2, 1)); got == nil || *got != taLoc(0, 2) {
			t.Errorf("multiline close match = %v", got)
		}
		if got := ta.FindMatchingBracket("[", taLoc(1, 1)); got == nil || *got != taLoc(1, 3) {
			t.Errorf("unicode bracket match = %v", got)
		}
		if got := ta.FindMatchingBracket("]", taLoc(1, 3)); got == nil || *got != taLoc(1, 1) {
			t.Errorf("unicode bracket reverse match = %v", got)
		}
	})
}

func ptrLoc(column int) *Location {
	location := Location{Row: 0, Column: column}
	return &location
}

func taStripSegments(strip *txrender.Strip) []string {
	if strip == nil {
		return nil
	}
	parts := make([]string, 0, len(strip.Segments))
	for _, seg := range strip.Segments {
		style := ""
		if seg.Style != nil {
			style = seg.Style.String()
		}
		parts = append(parts, fmt.Sprintf("(%q, %q)", seg.Text, style))
	}
	return parts
}

func taRequireStrip(t *testing.T, got *txrender.Strip, wantText string, wantLen int, wantSegments []string) {
	t.Helper()
	if got == nil {
		t.Errorf("strip is nil, want %q", wantText)
		return
	}
	if got.Text() != wantText {
		t.Errorf("strip text = %q, want %q", got.Text(), wantText)
	}
	if got.CellLength() != wantLen {
		t.Errorf("strip cell length = %d, want %d", got.CellLength(), wantLen)
	}
	gotSegments := taStripSegments(got)
	if fmt.Sprint(gotSegments) != fmt.Sprint(wantSegments) {
		t.Errorf("strip segments =\n  %v\nwant:\n  %v", gotSegments, wantSegments)
	}
}

// Expected values in this test were generated from Python textual 8.2.8
// (TextArea.render_line with the default textual-dark theme).
func TestTextAreaRendering(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		ta := NewTextArea("hello\nworld")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"hello                                                                       ", 76,
				[]string{
					`("h", "#121212 on #e0e0e0")`,
					`("ello ", "#e0e0e0 on #262626")`,
					`("                                                                      ", "#e0e0e0 on #262626")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"world                                                                       ", 76,
				[]string{
					`("world ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                      ", "#e0e0e0 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(2),
				"                                                                            ", 76,
				[]string{
					`("                                                                            ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("line numbers", func(t *testing.T) {
		ta := NewTextArea("hello\nworld", WithTextAreaShowLineNumbers(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"1  hello                                                                    ", 76,
				[]string{
					`("1  ", "bold #959595 on #262626")`,
					`("h", "#121212 on #e0e0e0")`,
					`("ello ", "#e0e0e0 on #262626")`,
					`("                                                                   ", "#e0e0e0 on #262626")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"2  world                                                                    ", 76,
				[]string{
					`("2  ", "#6b6b6b on #1e1e1e")`,
					`("world ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                   ", "#e0e0e0 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(2),
				"                                                                            ", 76,
				[]string{
					`("                                                                            ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("line number start", func(t *testing.T) {
		ta := NewTextArea("a\nb\nc", WithTextAreaShowLineNumbers(true), WithTextAreaLineNumberStart(9))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				" 9  a                                                                       ", 76,
				[]string{
					`(" 9  ", "bold #959595 on #262626")`,
					`("a", "#121212 on #e0e0e0")`,
					`(" ", "#e0e0e0 on #262626")`,
					`("                                                                      ", "#e0e0e0 on #262626")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"10  b                                                                       ", 76,
				[]string{
					`("10  ", "#6b6b6b on #1e1e1e")`,
					`("b ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                      ", "#e0e0e0 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(2),
				"11  c                                                                       ", 76,
				[]string{
					`("11  ", "#6b6b6b on #1e1e1e")`,
					`("c ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                      ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("selection", func(t *testing.T) {
		ta := NewTextArea("hello\nworld")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			_ = ta.SetSelection(taSel(0, 1, 1, 2))
			_ = pilot.Pause()
			taRequireStrip(t, ta.RenderLine(0),
				"hello                                                                       ", 76,
				[]string{
					`("h", "#e0e0e0 on #1e1e1e")`,
					`("ello", "#e0e0e0 on #27496f")`,
					`(" ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                      ", "#e0e0e0 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"world                                                                       ", 76,
				[]string{
					`("wo", "#e0e0e0 on #27496f")`,
					`("r", "#121212 on #e0e0e0")`,
					`("ld ", "#e0e0e0 on #262626")`,
					`("                                                                      ", "#e0e0e0 on #262626")`,
				})
			taRequireStrip(t, ta.RenderLine(2),
				"                                                                            ", 76,
				[]string{
					`("                                                                            ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("suggestion", func(t *testing.T) {
		ta := NewTextArea("hel")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(0, 3))
			_ = ta.SetSuggestion("lo")
			_ = pilot.Pause()
			taRequireStrip(t, ta.RenderLine(0),
				"hello                                                                       ", 76,
				[]string{
					`("hel", "#e0e0e0 on #262626")`,
					`("l", "#121212 on #e0e0e0")`,
					`("o", "#a5a5a5 on #1e1e1e")`,
					`(" ", "#e0e0e0 on #262626")`,
					`("                                                                      ", "#e0e0e0 on #262626")`,
				})
		})
	})

	t.Run("suggestion hidden on blur", func(t *testing.T) {
		ta := NewTextArea("hello\nworld")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			_ = ta.SetSuggestion("zz")
			ta.Blur()
			_ = pilot.Pause()
			taRequireStrip(t, ta.RenderLine(0),
				"hello                                                                       ", 76,
				[]string{
					`("hello ", "#e0e0e0 on #262626")`,
					`("                                                                      ", "#e0e0e0 on #262626")`,
				})
		})
	})

	t.Run("placeholder", func(t *testing.T) {
		ta := NewTextArea("", WithTextAreaPlaceholder("Placeholder"))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"Placeholder", 11,
				[]string{
					`("P", "#121212 on #e0e0e0")`,
					`("laceholder", "#787878 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"                                                                            ", 76,
				[]string{
					`("                                                                            ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("long placeholder wraps", func(t *testing.T) {
		ta := NewTextArea("", WithTextAreaPlaceholder("A very long placeholder text that wraps"))
		taRunAppSize(t, 20, 6, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"A very long", 11,
				[]string{
					`("A", "#121212 on #e0e0e0")`,
					`(" very long", "#787878 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"placeholder text", 16,
				[]string{
					`("placeholder text", "#787878 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(2),
				"that wraps", 10,
				[]string{
					`("that wraps", "#787878 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(3),
				"                ", 16,
				[]string{
					`("                ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("soft wrap", func(t *testing.T) {
		ta := NewTextArea("abcdefghijklmnopqrstuvwxyz")
		taRunAppSize(t, 20, 6, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"abcdefghijklmno ", 16,
				[]string{
					`("a", "#121212 on #e0e0e0")`,
					`("bcdefghijklmno", "#e0e0e0 on #262626")`,
					`(" ", "#e0e0e0 on #262626")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"pqrstuvwxyz     ", 16,
				[]string{
					`("pqrstuvwxyz ", "#e0e0e0 on #262626")`,
					`("    ", "#e0e0e0 on #262626")`,
				})
			taRequireStrip(t, ta.RenderLine(2),
				"                ", 16,
				[]string{
					`("                ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("bracket matching", func(t *testing.T) {
		ta := NewTextArea("(abc)")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(0, 0))
			_ = pilot.Pause()
			taRequireStrip(t, ta.RenderLine(0),
				"(abc)                                                                       ", 76,
				[]string{
					`("(", "#121212 on #e0e0e0")`,
					`("abc", "#e0e0e0 on #262626")`,
					`(")", "#e0e0e0 on #585858")`,
					`(" ", "#e0e0e0 on #262626")`,
					`("                                                                      ", "#e0e0e0 on #262626")`,
				})
		})
	})

	t.Run("read only", func(t *testing.T) {
		ta := NewTextArea("abc", WithTextAreaReadOnly(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"abc                                                                         ", 76,
				[]string{
					`("a", "#121212 on #e0e0e0")`,
					`("bc ", "#e0e0e0 on #262626")`,
					`("                                                                        ", "#e0e0e0 on #262626")`,
				})
		})
	})

	t.Run("read only no cursor", func(t *testing.T) {
		ta := NewTextArea("abc", WithTextAreaReadOnly(true), WithTextAreaShowCursor(false))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"abc                                                                         ", 76,
				[]string{
					`("abc ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                        ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("monokai theme", func(t *testing.T) {
		ta := NewTextArea("abc", WithTextAreaTheme("monokai"))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"abc                                                                         ", 76,
				[]string{
					`("a", "#272822 on #f8f8f0")`,
					`("bc ", "#f8f8f2 on #3e3d32")`,
					`("                                                                        ", "#f8f8f2 on #3e3d32")`,
				})
		})
	})

	t.Run("highlight cursor line disabled", func(t *testing.T) {
		ta := NewTextArea("hello\nworld", WithTextAreaHighlightCursorLine(false))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			taRequireStrip(t, ta.RenderLine(0),
				"hello                                                                       ", 76,
				[]string{
					`("h", "#121212 on #e0e0e0")`,
					`("ello ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                      ", "#e0e0e0 on #1e1e1e")`,
				})
			taRequireStrip(t, ta.RenderLine(1),
				"world                                                                       ", 76,
				[]string{
					`("world ", "#e0e0e0 on #1e1e1e")`,
					`("                                                                      ", "#e0e0e0 on #1e1e1e")`,
				})
		})
	})

	t.Run("scrolled document", func(t *testing.T) {
		ta := NewTextArea("line0\nline1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9")
		taRunAppSize(t, 40, 8, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(9, 0))
			_ = pilot.Pause()
			scrollY := ta.ScrollOffset().Y
			if scrollY <= 0 {
				t.Fatalf("expected scrolling, scrollY = %d", scrollY)
			}
			strip := ta.RenderLine(0)
			if !strings.HasPrefix(strip.Text(), "line"+fmt.Sprint(scrollY)) {
				t.Errorf("first visible line = %q, want line%d", strip.Text(), scrollY)
			}
		})
	})

	t.Run("beyond document height", func(t *testing.T) {
		ta := NewTextArea("a")
		taRunAppSize(t, 20, 6, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			strip := ta.RenderLine(4)
			if strip.Text() != strings.Repeat(" ", strip.CellLength()) {
				t.Errorf("out of bounds strip = %q", strip.Text())
			}
			if strip.CellLength() != 16 {
				t.Errorf("out of bounds width = %d, want 16", strip.CellLength())
			}
		})
	})

	t.Run("line cache and style updates", func(t *testing.T) {
		ta := NewTextArea("hello")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			first := ta.RenderLine(0)
			second := ta.RenderLine(0)
			if first != second {
				t.Errorf("RenderLine should return cached strip for unchanged state")
			}
			ta.NotifyStyleUpdate()
			third := ta.RenderLine(0)
			if third == first {
				t.Errorf("NotifyStyleUpdate should clear the line cache")
			}
		})
	})

	t.Run("render lines applies css and crops", func(t *testing.T) {
		ta := NewTextArea("hello\nworld")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			strips := ta.RenderLines(txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24})
			if len(strips) == 0 {
				t.Fatalf("RenderLines returned no strips")
			}
			foundHello := false
			for _, strip := range strips {
				if strings.Contains(strip.Text(), "hello") {
					foundHello = true
				}
			}
			if !foundHello {
				t.Errorf("RenderLines output does not contain hello")
			}
			// GetLine returns the line as a rich Text.
			line := ta.GetLine(1)
			if line.Plain() != "world" || line.Len() != 5 {
				t.Errorf("GetLine(1) = %q len %d", line.Plain(), line.Len())
			}
		})
	})
}

type taTestNode struct {
	startRow, startCol int
	endRow, endCol     int
}

func (n taTestNode) StartPoint() (int, int) { return n.startRow, n.startCol }
func (n taTestNode) EndPoint() (int, int)   { return n.endRow, n.endCol }

type taTestDocument struct {
	*Document
	captures map[string][]SyntaxNode
	query    any
}

func (d *taTestDocument) QuerySyntaxTree(query any, startPoint, endPoint *Location) map[string][]SyntaxNode {
	d.query = query
	return d.captures
}

func (d *taTestDocument) PrepareQuery(query string) any { return "prepared:" + query }

func TestTextAreaSyntaxHighlighting(t *testing.T) {
	t.Run("build highlight map single and multiline", func(t *testing.T) {
		doc := &taTestDocument{
			Document: NewDocument("abc\ndef\nghi"),
			captures: map[string][]SyntaxNode{
				"keyword": {
					taTestNode{0, 1, 0, 2},
					taTestNode{1, 2, 2, 1},
				},
				"empty": {
					taTestNode{0, 0, 0, 0},
				},
			},
		}
		ta := NewTextArea("abc\ndef\nghi")
		ta.Document = doc
		ta.highlightQuery = "q"
		ta.buildHighlightMap()
		if doc.query != "q" {
			t.Errorf("query passed to document = %v", doc.query)
		}
		row0 := ta.highlights[0]
		if len(row0) != 2 {
			t.Fatalf("row0 highlights = %+v", row0)
		}
		// Capture names are processed in sorted order ("empty" then "keyword").
		if row0[0].Start != 0 || row0[0].End == nil || *row0[0].End != 0 || row0[0].Name != "empty" {
			t.Errorf("row0[0] = %+v", row0[0])
		}
		if row0[1].Start != 1 || row0[1].End == nil || *row0[1].End != 2 || row0[1].Name != "keyword" {
			t.Errorf("row0[1] = %+v", row0[1])
		}
		row1 := ta.highlights[1]
		if len(row1) != 1 || row1[0].Start != 2 || row1[0].End != nil || row1[0].Name != "keyword" {
			t.Errorf("row1 = %+v", row1)
		}
		row2 := ta.highlights[2]
		if len(row2) != 1 || row2[0].Start != 0 || row2[0].End == nil || *row2[0].End != 1 || row2[0].Name != "keyword" {
			t.Errorf("row2 = %+v", row2)
		}
		// No highlight query means empty map.
		ta.highlightQuery = nil
		ta.buildHighlightMap()
		if len(ta.highlights) != 0 {
			t.Errorf("highlights should be cleared when query is nil: %+v", ta.highlights)
		}
	})

	t.Run("rendering syntax styles with byte offsets", func(t *testing.T) {
		doc := &taTestDocument{
			Document: NewDocument("αβ foo\nline2"),
			captures: map[string][]SyntaxNode{
				"keyword": {taTestNode{0, 5, 0, 8}}, // bytes 5..8 = "foo" (cp 3..6)
				"greek":   {taTestNode{0, 0, 0, 2}}, // bytes 0..2 = "α" (cp 0..1)
				"unknown": {taTestNode{0, 0, 0, 1}},
			},
		}
		ta := NewTextArea("αβ foo\nline2")
		theme := NewTextAreaTheme("syntax-test",
			WithTextAreaThemeBaseStyle(richstyle.MustParseStyle("#ffffff on #000000")),
			WithTextAreaThemeCursorStyle(richstyle.MustParseStyle("#000000 on #ffffff")),
			WithTextAreaThemeCursorLineStyle(richstyle.MustParseStyle("on #000000")),
			WithTextAreaThemeSelectionStyle(richstyle.MustParseStyle("on #000000")),
			WithTextAreaThemeBracketMatchingStyle(richstyle.MustParseStyle("bold")),
			WithTextAreaThemeGutterStyle(richstyle.MustParseStyle("#808080 on #000000")),
			WithTextAreaThemeCursorLineGutterStyle(richstyle.MustParseStyle("bold #ffffff on #000000")),
			WithTextAreaThemeSyntaxStyles(map[string]richstyle.Style{
				"keyword": richstyle.MustParseStyle("bold red"),
				"greek":   richstyle.MustParseStyle("italic blue"),
			}),
		)
		ta.RegisterTheme(theme)
		if err := ta.SetTheme("syntax-test"); err != nil {
			t.Fatalf("SetTheme: %v", err)
		}
		ta.Document = doc
		ta.WrappedDocument = NewWrappedDocument(doc, 0, 4)
		ta.Navigator = NewDocumentNavigator(ta.WrappedDocument)
		ta.highlightQuery = "q"
		ta.buildHighlightMap()

		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(0, 6))
			_ = pilot.Pause()
			strip := ta.RenderLine(0)
			text := strip.Text()
			if !strings.HasPrefix(text, "αβ foo ") {
				t.Errorf("rendered line = %q", text)
			}
			segments := taStripSegments(strip)
			joined := strings.Join(segments, " ")
			if !strings.Contains(joined, `("α", "italic blue on #000000")`) {
				t.Errorf("greek style not applied; segments = %v", segments)
			}
			if !strings.Contains(joined, `("foo", "bold red on #000000")`) {
				t.Errorf("keyword style not applied; segments = %v", segments)
			}
		})
	})

	t.Run("syntax aware document detection", func(t *testing.T) {
		ta := NewTextArea("abc")
		if ta.IsSyntaxAware() {
			t.Errorf("plain document should not be syntax aware")
		}
		syntaxDoc := &SyntaxAwareDocument{Document: NewDocument("abc")}
		ta.Document = syntaxDoc
		if !ta.IsSyntaxAware() {
			t.Errorf("SyntaxAwareDocument should be detected")
		}
		if ta.Document.Text() != "abc" {
			t.Errorf("syntax document text = %q", ta.Document.Text())
		}
		res := ta.Document.ReplaceRange(taLoc(0, 1), taLoc(0, 1), "X")
		if ta.Document.Text() != "aXbc" || res.EndLocation != taLoc(0, 2) {
			t.Errorf("syntax document replace = %q %+v", ta.Document.Text(), res)
		}
		if got := ta.Document.QuerySyntaxTree(nil, nil, nil); len(got) != 0 {
			t.Errorf("syntax query result = %v", got)
		}
		if got := ta.Document.PrepareQuery("q"); got != nil {
			t.Errorf("PrepareQuery = %v", got)
		}
	})
}

// ---------------------------------------------------------------------------
// Mounted messages and keyboard interaction
// ---------------------------------------------------------------------------

func TestTextAreaMessages(t *testing.T) {
	t.Run("message constructors and control", func(t *testing.T) {
		ta := NewTextArea("abc")
		changed := NewTextAreaChanged(ta)
		if changed.TextArea != ta || changed.Control() != ta {
			t.Errorf("Changed text_area/control wrong")
		}
		selection := NewTextAreaSelectionChanged(taSel(0, 1, 0, 2), ta)
		if selection.Selection != taSel(0, 1, 0, 2) || selection.TextArea != ta || selection.Control() != ta {
			t.Errorf("SelectionChanged fields wrong")
		}
	})

	t.Run("changed and selection messages via api", func(t *testing.T) {
		ta := NewTextArea("123")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if got := app.recordedChanged(); len(got) != 0 {
				t.Errorf("unexpected initial changed messages: %v", got)
			}
			if got := app.recordedSelections(); len(got) != 0 {
				t.Errorf("unexpected initial selection messages: %v", got)
			}
			ta.Insert("A")
			_ = pilot.Pause()
			changed := app.recordedChanged()
			if len(changed) != 1 || changed[0] != "A123" {
				t.Errorf("changed after insert = %v", changed)
			}
			selections := app.recordedSelections()
			if len(selections) != 1 || selections[0] != TextAreaSelectionCursor(taLoc(0, 1)) {
				t.Errorf("selections after insert = %v", selections)
			}
		})
	})

	t.Run("changed and selection messages via typing", func(t *testing.T) {
		ta := NewTextArea("123")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Press("a"); err != nil {
				t.Fatal(err)
			}
			changed := app.recordedChanged()
			if len(changed) != 1 || changed[0] != "a123" {
				t.Errorf("changed after typing = %v", changed)
			}
			selections := app.recordedSelections()
			if len(selections) != 1 || selections[0] != TextAreaSelectionCursor(taLoc(0, 1)) {
				t.Errorf("selections after typing = %v", selections)
			}
		})
	})

	t.Run("text assignment posts changed only", func(t *testing.T) {
		ta := NewTextArea("123")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.SetText("")
			_ = pilot.Pause()
			changed := app.recordedChanged()
			if len(changed) != 1 || changed[0] != "" {
				t.Errorf("changed after text assignment = %v", changed)
			}
			if selections := app.recordedSelections(); len(selections) != 0 {
				t.Errorf("selection changed on text assignment = %v", selections)
			}
		})
	})

	t.Run("cursor move posts selection changed", func(t *testing.T) {
		ta := NewTextArea("123")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.SetCursorLocation(taLoc(0, 1))
			_ = pilot.Pause()
			selections := app.recordedSelections()
			if len(selections) != 1 || selections[0] != TextAreaSelectionCursor(taLoc(0, 1)) {
				t.Errorf("selections after cursor move = %v", selections)
			}
			// Same selection does not post another message.
			ta.SetCursorLocation(taLoc(0, 1))
			_ = pilot.Pause()
			if got := app.recordedSelections(); len(got) != 1 {
				t.Errorf("duplicate selection message posted: %v", got)
			}
		})
	})
}

func TestTextAreaKeyboardEditing(t *testing.T) {
	t.Run("typing enter and backspace", func(t *testing.T) {
		ta := NewTextArea("hello")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Press("x"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "xhello" || ta.CursorLocation() != taLoc(0, 1) {
				t.Errorf("after x: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
			if err := pilot.Press("enter"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "x\nhello" || ta.CursorLocation() != taLoc(1, 0) {
				t.Errorf("after enter: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
			if err := pilot.Press("backspace"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "xhello" || ta.CursorLocation() != taLoc(0, 1) {
				t.Errorf("after backspace: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
			ta.MoveCursor(taLoc(0, 6))
			if err := pilot.Press("backspace"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "xhell" || ta.CursorLocation() != taLoc(0, 5) {
				t.Errorf("after end backspace: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
		})
	})

	t.Run("delete key", func(t *testing.T) {
		ta := NewTextArea("hello")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(0, 1))
			if err := pilot.Press("delete"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "hllo" || ta.CursorLocation() != taLoc(0, 1) {
				t.Errorf("after delete: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
			// At end of line, delete joins next line.
			ta.SetText("hello\nworld")
			ta.MoveCursor(taLoc(0, 5))
			if err := pilot.Press("delete"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "helloworld" || ta.CursorLocation() != taLoc(0, 5) {
				t.Errorf("after delete join: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
		})
	})

	t.Run("tab with spaces and tabs", func(t *testing.T) {
		cases := []struct {
			content  string
			column   int
			expected int
		}{
			{"", 0, 4},
			{"x", 0, 4},
			{"x", 1, 4},
			{"xxx", 3, 4},
			{"xxxx", 4, 8},
			{"xxxxx", 5, 8},
			{"xxxxxx", 6, 8},
			{"💩", 1, 3},
			{"💩💩", 2, 6},
		}
		for _, tc := range cases {
			ta := NewTextAreaCodeEditor(tc.content)
			taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
				ta.SetIndentWidth(4)
				ta.MoveCursor(taLoc(0, tc.column))
				if err := pilot.Press("tab"); err != nil {
					t.Fatal(err)
				}
				if ta.CursorLocation().Column != tc.expected {
					t.Errorf("tab on %q col %d -> %d, want %d (text=%q)", tc.content, tc.column, ta.CursorLocation().Column, tc.expected, ta.Text())
				}
			})
		}
		// Indent type tabs inserts a tab character.
		ta := NewTextAreaCodeEditor("ab")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.IndentType = IndentTypeTabs
			ta.MoveCursor(taLoc(0, 1))
			if err := pilot.Press("tab"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "a\tb" || ta.CursorLocation() != taLoc(0, 2) {
				t.Errorf("tab indent type: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
		})
	})

	t.Run("tab behavior focus does not insert", func(t *testing.T) {
		ta1 := NewTextArea("one")
		ta2 := NewTextArea("two")
		taRunApp(t, []any{ta1, ta2}, func(app *taTestApp, pilot *Pilot) {
			if !ta1.HasFocus() {
				t.Fatalf("first TextArea should be focused")
			}
			if err := pilot.Press("tab"); err != nil {
				t.Fatal(err)
			}
			if ta1.Text() != "one" {
				t.Errorf("tab with focus behavior modified text to %q", ta1.Text())
			}
			if !ta2.HasFocus() {
				t.Errorf("tab with focus behavior should move focus to next widget")
			}
		})
	})

	t.Run("escape with indent focuses next", func(t *testing.T) {
		ta1 := NewTextAreaCodeEditor("one")
		ta2 := NewTextArea("two")
		taRunApp(t, []any{ta1, ta2}, func(app *taTestApp, pilot *Pilot) {
			if !ta1.HasFocus() {
				t.Fatalf("first TextArea should be focused")
			}
			if err := pilot.Press("escape"); err != nil {
				t.Fatal(err)
			}
			if ta1.Text() != "one" {
				t.Errorf("escape modified text to %q", ta1.Text())
			}
			if !ta2.HasFocus() {
				t.Errorf("escape with indent behavior should focus next widget")
			}
		})
	})

	t.Run("escape with focus behavior does not move focus", func(t *testing.T) {
		ta1 := NewTextArea("one")
		ta2 := NewTextArea("two")
		taRunApp(t, []any{ta1, ta2}, func(app *taTestApp, pilot *Pilot) {
			if !ta1.HasFocus() {
				t.Fatalf("first TextArea should be focused")
			}
			if err := pilot.Press("escape"); err != nil {
				t.Fatal(err)
			}
			if !ta1.HasFocus() || ta2.HasFocus() {
				t.Errorf("escape with focus behavior should not move focus")
			}
		})
	})

	t.Run("word delete bindings", func(t *testing.T) {
		ta := NewTextArea("foo bar baz")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(0, 11))
			if err := pilot.Press("ctrl+w"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "foo bar " {
				t.Errorf("ctrl+w text = %q", ta.Text())
			}
			if err := pilot.Press("ctrl+backspace"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "foo " {
				t.Errorf("ctrl+backspace text = %q", ta.Text())
			}
			ta.MoveCursor(taLoc(0, 0))
			if err := pilot.Press("alt+delete"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != " " {
				t.Errorf("alt+delete text = %q", ta.Text())
			}
		})
	})

	t.Run("delete to line start and end bindings", func(t *testing.T) {
		ta := NewTextArea("hello world")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(0, 5))
			if err := pilot.Press("ctrl+u"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != " world" {
				t.Errorf("ctrl+u text = %q", ta.Text())
			}
			if err := pilot.Press("ctrl+k"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "" {
				t.Errorf("ctrl+k text = %q", ta.Text())
			}
		})
	})

	t.Run("delete line binding", func(t *testing.T) {
		ta := NewTextArea("one\ntwo\nthree")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(1, 1))
			if err := pilot.Press("ctrl+shift+k"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "one\nthree" {
				t.Errorf("ctrl+shift+k text = %q", ta.Text())
			}
		})
	})

	t.Run("undo and redo bindings", func(t *testing.T) {
		ta := NewTextArea("")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Press("1", "2", "3"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "123" {
				t.Fatalf("text = %q", ta.Text())
			}
			if err := pilot.Press("ctrl+z"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "" {
				t.Errorf("after ctrl+z text = %q", ta.Text())
			}
			if err := pilot.Press("ctrl+y"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "123" {
				t.Errorf("after ctrl+y text = %q", ta.Text())
			}
		})
	})

	t.Run("undo selection restoration", func(t *testing.T) {
		ta := NewTextArea("ABCDE\nFGHIJ\nKLMNO\nPQRST\nUVWXY\nZ\n")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			_ = ta.SetSelection(taSel(0, 0, 2, 3))
			if err := pilot.Press("backspace"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "NO\nPQRST\nUVWXY\nZ\n" {
				t.Fatalf("after backspace text = %q", ta.Text())
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 0)) {
				t.Errorf("selection after delete = %+v", ta.Selection())
			}
			ta.Undo()
			if ta.Text() != "ABCDE\nFGHIJ\nKLMNO\nPQRST\nUVWXY\nZ\n" {
				t.Errorf("after undo text = %q", ta.Text())
			}
			if ta.Selection() != taSel(0, 0, 2, 3) {
				t.Errorf("selection restored on undo = %+v", ta.Selection())
			}
			ta.Redo()
			if ta.Text() != "NO\nPQRST\nUVWXY\nZ\n" {
				t.Errorf("after redo text = %q", ta.Text())
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 0)) {
				t.Errorf("selection after redo = %+v", ta.Selection())
			}
		})
	})

	t.Run("undo checkpoint on cursor move", func(t *testing.T) {
		ta := NewTextArea("ABCDE\nFGHIJ")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Press("1"); err != nil {
				t.Fatal(err)
			}
			afterOne := ta.Text()
			oneSelection := ta.Selection()
			initialText := "ABCDE\nFGHIJ"
			initialSelection := taSel(0, 0, 0, 0)
			if err := pilot.Press("down"); err != nil {
				t.Fatal(err)
			}
			afterMove := ta.Text()
			if afterMove != afterOne {
				t.Fatalf("moving cursor changed text: %q != %q", afterMove, afterOne)
			}
			moveSelection := ta.Selection()
			if err := pilot.Press("2"); err != nil {
				t.Fatal(err)
			}
			afterTwo := ta.Text()
			twoSelection := ta.Selection()

			ta.Undo()
			if ta.Text() != afterMove || ta.Selection() != moveSelection {
				t.Errorf("first undo: text=%q selection=%+v, want %q %+v", ta.Text(), ta.Selection(), afterMove, moveSelection)
			}
			ta.Undo()
			if ta.Text() != initialText || ta.Selection() != initialSelection {
				t.Errorf("second undo: text=%q selection=%+v, want %q %+v", ta.Text(), ta.Selection(), initialText, initialSelection)
			}
			ta.Redo()
			if ta.Text() != afterMove || ta.Selection() != oneSelection {
				t.Errorf("first redo: text=%q selection=%+v, want %q %+v", ta.Text(), ta.Selection(), afterMove, oneSelection)
			}
			ta.Redo()
			if ta.Text() != afterTwo || ta.Selection() != twoSelection {
				t.Errorf("second redo: text=%q selection=%+v, want %q %+v", ta.Text(), ta.Selection(), afterTwo, twoSelection)
			}
		})
	})

	t.Run("redo stack cleared on edit", func(t *testing.T) {
		ta := NewTextArea("")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Press("1"); err != nil {
				t.Fatal(err)
			}
			ta.History.Checkpoint()
			if err := pilot.Press("2"); err != nil {
				t.Fatal(err)
			}
			ta.History.Checkpoint()
			if err := pilot.Press("3"); err != nil {
				t.Fatal(err)
			}
			ta.Undo()
			ta.Undo()
			ta.Undo()
			if ta.Text() != "" {
				t.Fatalf("after undos text = %q", ta.Text())
			}
			if err := pilot.Press("f"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "f" {
				t.Fatalf("after f text = %q", ta.Text())
			}
			ta.Redo()
			if ta.Text() != "f" || ta.CursorLocation() != taLoc(0, 1) {
				t.Errorf("redo after new edit: text=%q cursor=%v", ta.Text(), ta.CursorLocation())
			}
		})
	})

	t.Run("inserts not batched with deletes", func(t *testing.T) {
		ta := NewTextArea("")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			for _, key := range []string{"1", "2", "3", "backspace", "backspace", "2", "3"} {
				if err := pilot.Press(key); err != nil {
					t.Fatal(err)
				}
			}
			if ta.Text() != "123" {
				t.Fatalf("text = %q", ta.Text())
			}
			ta.Undo()
			if ta.Text() != "1" {
				t.Errorf("undo 1 text = %q, want 1", ta.Text())
			}
			ta.Undo()
			if ta.Text() != "123" {
				t.Errorf("undo 2 text = %q, want 123", ta.Text())
			}
			ta.Undo()
			if ta.Text() != "" {
				t.Errorf("undo 3 text = %q, want empty", ta.Text())
			}
		})
	})

	t.Run("read only blocks typing and editing bindings", func(t *testing.T) {
		ta := NewTextArea("hello", WithTextAreaReadOnly(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			for _, key := range []string{"x", "enter", "tab", "backspace", "delete", "ctrl+w", "ctrl+x", "ctrl+v", "ctrl+u", "ctrl+k"} {
				if err := pilot.Press(key); err != nil {
					t.Fatal(err)
				}
			}
			if ta.Text() != "hello" {
				t.Errorf("read only text changed to %q", ta.Text())
			}
			// Cursor movement bindings still work.
			if err := pilot.Press("right"); err != nil {
				t.Fatal(err)
			}
			if ta.CursorLocation() != taLoc(0, 1) {
				t.Errorf("read only cursor movement = %v", ta.CursorLocation())
			}
		})
	})
}

func TestTextAreaSelectionBindings(t *testing.T) {
	t.Run("cursor movement keys", func(t *testing.T) {
		ta := NewTextArea("01234567\n012345\n0123456789")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			for _, key := range []string{"right", "down", "left", "up"} {
				if err := pilot.Press(key); err != nil {
					t.Fatal(err)
				}
			}
			if ta.CursorLocation() != taLoc(0, 0) {
				t.Errorf("cursor after loop = %v, want (0,0)", ta.CursorLocation())
			}
			if err := pilot.Press("right"); err != nil {
				t.Fatal(err)
			}
			taRequireLoc(t, ta.CursorLocation(), taLoc(0, 1), "after right")
		})
	})

	t.Run("shift arrows select", func(t *testing.T) {
		ta := NewTextArea("I must not fear.\nFear is the mind-killer.\nFear is the little-death.")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			for i := 0; i < 3; i++ {
				if err := pilot.Press("shift+right"); err != nil {
					t.Fatal(err)
				}
			}
			if ta.Selection() != taSel(0, 0, 0, 3) {
				t.Errorf("shift+right selection = %+v", ta.Selection())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(0, 15)))
			for i := 0; i < 4; i++ {
				if err := pilot.Press("shift+right"); err != nil {
					t.Fatal(err)
				}
			}
			if ta.Selection() != taSel(0, 15, 1, 2) {
				t.Errorf("shift+right across line = %+v", ta.Selection())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 5)))
			for i := 0; i < 3; i++ {
				if err := pilot.Press("shift+left"); err != nil {
					t.Fatal(err)
				}
			}
			if ta.Selection() != taSel(2, 5, 2, 2) {
				t.Errorf("shift+left selection = %+v", ta.Selection())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 2)))
			for i := 0; i < 3; i++ {
				if err := pilot.Press("shift+left"); err != nil {
					t.Fatal(err)
				}
			}
			endOfPrev := len("Fear is the mind-killer.")
			if ta.Selection() != taSel(2, 2, 1, endOfPrev) {
				t.Errorf("shift+left across line = %+v", ta.Selection())
			}
		})
	})

	t.Run("shift up down", func(t *testing.T) {
		ta := NewTextArea("I must not fear.\nFear is the mind-killer.\nFear is the little-death.")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(2, 3))
			if err := pilot.Press("shift+up"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(2, 3, 1, 3) {
				t.Errorf("shift+up selection = %+v", ta.Selection())
			}
			ta.MoveCursor(taLoc(0, 4))
			if err := pilot.Press("shift+up"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(0, 4, 0, 0) {
				t.Errorf("shift+up on first line = %+v", ta.Selection())
			}
			ta.MoveCursor(taLoc(2, 5))
			if err := pilot.Press("shift+down"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(2, 5, 2, 25) {
				t.Errorf("shift+down on last line = %+v", ta.Selection())
			}
		})
	})

	t.Run("shift down on last line clamps", func(t *testing.T) {
		ta := NewTextArea("ABCDEF\nGHIJK")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(1, 2))
			if err := pilot.Press("shift+down"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(1, 2, 1, 5) {
				t.Errorf("shift+down last line = %+v", ta.Selection())
			}
			if err := pilot.Press("shift+down"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(1, 2, 1, 5) {
				t.Errorf("shift+down last line repeat = %+v", ta.Selection())
			}
		})
	})

	t.Run("word movement and selection keys", func(t *testing.T) {
		ta := NewTextArea("ABC DEF\nGHIJK")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Press("ctrl+right"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 3)) {
				t.Errorf("ctrl+right = %+v", ta.Selection())
			}
			ta.MoveCursor(taLoc(0, 0))
			if err := pilot.Press("ctrl+shift+right"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(0, 0, 0, 3) {
				t.Errorf("ctrl+shift+right = %+v", ta.Selection())
			}
			ta.MoveCursor(taLoc(0, 7))
			if err := pilot.Press("ctrl+left"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(0, 4)) {
				t.Errorf("ctrl+left = %+v", ta.Selection())
			}
			ta.MoveCursor(taLoc(0, 7))
			if err := pilot.Press("ctrl+shift+left"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(0, 7, 0, 4) {
				t.Errorf("ctrl+shift+left = %+v", ta.Selection())
			}
		})
	})

	t.Run("home and end keys", func(t *testing.T) {
		ta := NewTextArea("I must not fear.\nFear is the mind-killer.\n  Fear is the little-death.")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 5)))
			if err := pilot.Press("end"); err != nil {
				t.Fatal(err)
			}
			if ta.CursorLocation() != taLoc(2, 27) || !ta.Selection().IsEmpty() {
				t.Errorf("end key: cursor=%v selection=%+v", ta.CursorLocation(), ta.Selection())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 5)))
			if err := pilot.Press("ctrl+e"); err != nil {
				t.Fatal(err)
			}
			if ta.CursorLocation() != taLoc(2, 27) {
				t.Errorf("ctrl+e cursor = %v", ta.CursorLocation())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 5)))
			if err := pilot.Press("home"); err != nil {
				t.Fatal(err)
			}
			if ta.CursorLocation() != taLoc(2, 2) {
				t.Errorf("home smart cursor = %v, want (2,2)", ta.CursorLocation())
			}
			if err := pilot.Press("home"); err != nil {
				t.Fatal(err)
			}
			if ta.CursorLocation() != taLoc(2, 0) {
				t.Errorf("home second cursor = %v, want (2,0)", ta.CursorLocation())
			}
			if err := pilot.Press("ctrl+a"); err != nil {
				t.Fatal(err)
			}
			if ta.CursorLocation() != taLoc(2, 2) {
				t.Errorf("ctrl+a smart cursor = %v, want (2,2)", ta.CursorLocation())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 5)))
			if err := pilot.Press("shift+home"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(2, 5, 2, 2) {
				t.Errorf("shift+home = %+v", ta.Selection())
			}
			ta.SetSelection(TextAreaSelectionCursor(taLoc(2, 5)))
			if err := pilot.Press("shift+end"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(2, 5, 2, 27) {
				t.Errorf("shift+end = %+v", ta.Selection())
			}
		})
	})

	t.Run("select line and all keys", func(t *testing.T) {
		ta := NewTextArea("one\ntwo\nthree")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(1, 1))
			if err := pilot.Press("f6"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(1, 0, 1, 3) {
				t.Errorf("f6 selection = %+v", ta.Selection())
			}
			if err := pilot.Press("f7"); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != taSel(0, 0, 2, 5) {
				t.Errorf("f7 selection = %+v", ta.Selection())
			}
		})
	})
}

func TestTextAreaClipboardAndPaste(t *testing.T) {
	t.Run("cut copy paste keys", func(t *testing.T) {
		ta := NewTextArea("")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			for _, key := range []string{"H", "e", "l", "l", "o", ",", " ", "W", "o", "r", "l", "d"} {
				if err := pilot.Press(key); err != nil {
					t.Fatal(err)
				}
			}
			if ta.Text() != "Hello, World" {
				t.Fatalf("typed text = %q", ta.Text())
			}
			if err := pilot.Press("left", "shift+left", "shift+left"); err != nil {
				t.Fatal(err)
			}
			if err := pilot.Press("ctrl+c"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "Hello, World" || app.Clipboard() != "rl" {
				t.Errorf("copy: text=%q clipboard=%q", ta.Text(), app.Clipboard())
			}
			if err := pilot.Press("ctrl+x"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "Hello, Wod" || app.Clipboard() != "rl" {
				t.Errorf("cut: text=%q clipboard=%q", ta.Text(), app.Clipboard())
			}
			if err := pilot.Press("ctrl+v"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "Hello, World" {
				t.Errorf("paste: text=%q", ta.Text())
			}
			// Paste again at the cursor (before the trailing "d").
			if err := pilot.Press("ctrl+v"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "Hello, Worlrld" {
				t.Errorf("paste again: text=%q", ta.Text())
			}
		})
	})

	t.Run("copy without selection returns skip action", func(t *testing.T) {
		ta := NewTextArea("abc")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			app.CopyToClipboard("keep")
			if err := pilot.Press("ctrl+c"); err != nil {
				t.Fatal(err)
			}
			if app.Clipboard() != "keep" {
				t.Errorf("clipboard changed on empty copy: %q", app.Clipboard())
			}
			if ta.Text() != "abc" {
				t.Errorf("text changed on empty copy: %q", ta.Text())
			}
		})
	})

	t.Run("cut cursor deletes line", func(t *testing.T) {
		ta := NewTextArea("012\n345\n678\n9\n")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.SetSelection(TextAreaSelectionCursor(taLoc(1, 1)))
			if err := pilot.Press("ctrl+x"); err != nil {
				t.Fatal(err)
			}
			if ta.Text() != "012\n678\n9\n" {
				t.Errorf("cut cursor line text = %q", ta.Text())
			}
			if app.Clipboard() != "345\n" {
				t.Errorf("cut cursor line clipboard = %q", app.Clipboard())
			}
		})
	})

	t.Run("paste event", func(t *testing.T) {
		ta := NewTextArea("hello")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			_ = ta.SetSelection(taSel(0, 1, 0, 4))
			app.PostMessage(NewPaste("ipp"))
			_ = pilot.Pause()
			if ta.Text() != "hippo" {
				t.Errorf("paste event text = %q", ta.Text())
			}
			if ta.CursorLocation() != taLoc(0, 4) {
				t.Errorf("paste event cursor = %v", ta.CursorLocation())
			}
			// Read only ignores paste events.
			_ = ta.SetReadOnly(true)
			app.PostMessage(NewPaste("XXX"))
			_ = pilot.Pause()
			if ta.Text() != "hippo" {
				t.Errorf("paste event in read only text = %q", ta.Text())
			}
		})
	})

	t.Run("direct paste event", func(t *testing.T) {
		ta := NewTextArea("abc")
		ta.OnPaste(nil)
		ta.OnPaste(NewPaste("X"))
		if ta.Text() != "Xabc" {
			t.Errorf("direct paste text = %q", ta.Text())
		}
		ta.OnPaste(nil)
		if ta.Text() != "Xabc" {
			t.Errorf("nil paste changed text = %q", ta.Text())
		}
	})
}

func TestTextAreaMouse(t *testing.T) {
	text := "I must not fear.\nFear is the mind-killer.\nFear is the little-death that brings total obliteration.\nI will face my fear.\n"
	t.Run("click positions", func(t *testing.T) {
		ta := NewTextArea(text, WithTextAreaShowLineNumbers(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if _, err := pilot.Click(ta, WithMouseOffsetXY(5, 2)); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(1, 0)) {
				t.Errorf("click (5,2) selection = %+v, want (1,0)", ta.Selection())
			}
			if _, err := pilot.Click(ta, WithMouseOffsetXY(8, 20)); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(4, 0)) {
				t.Errorf("click (8,20) selection = %+v, want (4,0)", ta.Selection())
			}
			if _, err := pilot.Click(ta, WithMouseOffsetXY(0, 3)); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(2, 0)) {
				t.Errorf("click gutter selection = %+v, want (2,0)", ta.Selection())
			}
		})
	})

	t.Run("click in read only", func(t *testing.T) {
		ta := NewTextArea(text, WithTextAreaShowLineNumbers(true), WithTextAreaReadOnly(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if _, err := pilot.Click(ta, WithMouseOffsetXY(5, 2)); err != nil {
				t.Fatal(err)
			}
			if ta.Selection() != TextAreaSelectionCursor(taLoc(1, 0)) {
				t.Errorf("read only click selection = %+v, want (1,0)", ta.Selection())
			}
		})
	})

	t.Run("drag selection", func(t *testing.T) {
		ta := NewTextArea("hello\nworld\nagain", WithTextAreaShowLineNumbers(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			down := &MouseDown{MouseEvent: MouseEvent{X: 5, Y: 1}}
			move := &MouseMove{MouseEvent: MouseEvent{X: 7, Y: 2}}
			up := &MouseUp{MouseEvent: MouseEvent{X: 7, Y: 2}}
			ta.OnMouseDown(down)
			if !ta.selecting {
				t.Errorf("selecting should be true after mouse down")
			}
			ta.OnMouseMove(move)
			start := ta.Selection().Start
			end := ta.Selection().End
			if start != taLoc(0, 0) || end != taLoc(1, 2) {
				t.Errorf("drag selection = %+v", ta.Selection())
			}
			ta.OnMouseUp(up)
			if ta.selecting {
				t.Errorf("selecting should be false after mouse up")
			}
			// Mouse move without a press does not change the selection.
			before := ta.Selection()
			ta.OnMouseMove(&MouseMove{MouseEvent: MouseEvent{X: 10, Y: 3}})
			if ta.Selection() != before {
				t.Errorf("hover changed selection: %+v -> %+v", before, ta.Selection())
			}
			// Nil events are ignored.
			ta.OnMouseDown(nil)
			ta.OnMouseMove(nil)
			ta.OnMouseUp(nil)
			ta.OnMouseUp(&MouseUp{})
		})
	})

	t.Run("on hide ends mouse selection", func(t *testing.T) {
		ta := NewTextArea("hello")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.OnMouseDown(&MouseDown{MouseEvent: MouseEvent{X: 5, Y: 1}})
			if !ta.selecting {
				t.Fatalf("selecting should be true")
			}
			ta.OnHide(nil)
			if ta.selecting {
				t.Errorf("OnHide should end mouse selection")
			}
		})
	})

	t.Run("get target document location", func(t *testing.T) {
		ta := NewTextArea("hello\nworld", WithTextAreaShowLineNumbers(true))
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			// Coordinates relative to the widget: account for border/padding/gutter.
			gutter := ta.Gutter()
			event := MouseEvent{X: 5, Y: 2}
			target := ta.GetTargetDocumentLocation(event)
			expectedX := event.X - ta.GutterWidth() - gutter.Left
			expectedY := event.Y - gutter.Top
			if target != ta.WrappedDocument.OffsetToLocation(txgeom.Offset{X: expectedX, Y: expectedY}) {
				t.Errorf("GetTargetDocumentLocation = %v", target)
			}
		})
	})
}

func TestTextAreaFocusAndCursor(t *testing.T) {
	t.Run("focus visibility and suggestion", func(t *testing.T) {
		ta := NewTextArea("hello")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if !ta.HasFocus() {
				t.Fatalf("TextArea should be focused on mount")
			}
			if !ta.CursorVisible() {
				t.Errorf("cursor should be visible when focused")
			}
			_ = ta.SetSuggestion("!")
			_ = pilot.Pause()
			if !strings.Contains(ta.RenderLine(0).Text(), "!") {
				t.Errorf("suggestion should be rendered while focused")
			}
			ta.Blur()
			_ = pilot.Pause()
			if ta.HasFocus() {
				t.Errorf("TextArea should not have focus after blur")
			}
			if ta.CursorVisible() {
				t.Errorf("cursor should be hidden after blur")
			}
			if strings.Contains(ta.RenderLine(0).Text(), "!") {
				t.Errorf("suggestion should be hidden after blur")
			}
			ta.Focus()
			_ = pilot.Pause()
			if !ta.HasFocus() || !ta.CursorVisible() {
				t.Errorf("focus should restore cursor visibility")
			}
			// hide_suggestion_on_blur false keeps the suggestion visible.
			_ = ta.SetHideSuggestionOnBlur(false)
			ta.Blur()
			_ = pilot.Pause()
			if !strings.Contains(ta.RenderLine(0).Text(), "!") {
				t.Errorf("suggestion should remain visible when hide_suggestion_on_blur is false")
			}
		})
	})

	t.Run("cursor blink toggling", func(t *testing.T) {
		ta := NewTextArea("abc")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if !ta.CursorVisible() {
				t.Fatalf("cursor should start visible")
			}
			ta.toggleCursorBlinkVisible()
			if ta.CursorVisible() {
				t.Errorf("toggle should hide cursor")
			}
			ta.toggleCursorBlinkVisible()
			if !ta.CursorVisible() {
				t.Errorf("toggle should show cursor")
			}
			// Disabling cursor blink keeps cursor visible while focused.
			if err := ta.SetCursorBlink(false); err != nil {
				t.Fatal(err)
			}
			_ = pilot.Pause()
			if !ta.CursorVisible() {
				t.Errorf("cursor should be visible when blinking is disabled")
			}
			if err := ta.SetCursorBlink(true); err != nil {
				t.Fatal(err)
			}
			_ = pilot.Pause()
			if !ta.CursorVisible() {
				t.Errorf("cursor should be visible after re-enabling blink")
			}
			ta.WatchCursorBlink(false)
			ta.WatchCursorBlink(true)
			ta.pauseBlink(true)
			ta.restartBlink()
			if !ta.CursorVisible() {
				t.Errorf("restartBlink should show cursor")
			}
		})
	})

	t.Run("cursor blink disabled on mount", func(t *testing.T) {
		ta := NewTextArea("abc")
		_ = ta.SetCursorBlink(false)
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.toggleCursorBlinkVisible()
			// toggle still toggles regardless of blink setting.
			if ta.CursorVisible() {
				t.Errorf("expected toggle to hide cursor")
			}
		})
	})

	t.Run("watch has focus checkpoints history", func(t *testing.T) {
		ta := NewTextArea("abc")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			// Focus is already active; blur and refocus creates a checkpoint.
			ta.Blur()
			_ = pilot.Pause()
			ta.Focus()
			_ = pilot.Pause()
			if !ta.HasFocus() {
				t.Errorf("expected focus")
			}
			ta.watchHasFocus(true)
			ta.watchHasFocus(false)
			if ta.CursorVisible() {
				t.Errorf("watchHasFocus(false) should hide cursor")
			}
			ta.watchHasFocus(true)
			if !ta.CursorVisible() {
				t.Errorf("watchHasFocus(true) should show cursor")
			}
		})
	})

	t.Run("scroll cursor visible", func(t *testing.T) {
		lines := make([]string, 0, 40)
		for i := 0; i < 40; i++ {
			lines = append(lines, fmt.Sprintf("line %d", i))
		}
		ta := NewTextArea(strings.Join(lines, "\n"))
		taRunAppSize(t, 40, 10, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(25, 0))
			_ = pilot.Pause()
			if ta.ScrollOffset().Y == 0 {
				t.Errorf("cursor move to line 25 should scroll")
			}
			offset := ta.ScrollCursorVisible(true, false)
			_ = offset
			// Cursor line should be visible.
			scrollY := ta.ScrollOffset().Y
			if 25 < scrollY || 25 >= scrollY+ta.ContentSize().Height {
				t.Errorf("cursor line 25 not visible with scrollY=%d height=%d", scrollY, ta.ContentSize().Height)
			}
			// Moving back to the top scrolls up.
			ta.MoveCursor(taLoc(0, 0))
			_ = pilot.Pause()
			if ta.ScrollOffset().Y != 0 {
				t.Errorf("scrollY after moving to top = %d, want 0", ta.ScrollOffset().Y)
			}
			// ScrollCursorVisible without a cursor returns zero offset.
			_ = ta.SetReadOnly(true)
			_ = ta.SetShowCursor(false)
			if got := ta.ScrollCursorVisible(); got != (txgeom.Offset{}) {
				t.Errorf("ScrollCursorVisible without cursor = %+v", got)
			}
		})
	})

	t.Run("page up and down", func(t *testing.T) {
		lines := make([]string, 0, 60)
		for i := 0; i < 60; i++ {
			lines = append(lines, fmt.Sprintf("line %d", i))
		}
		ta := NewTextArea(strings.Join(lines, "\n"))
		taRunAppSize(t, 40, 10, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(20, 0))
			_ = pilot.Pause()
			beforeRow := ta.CursorLocation().Row
			ta.ActionCursorPageDown()
			_ = pilot.Pause()
			afterDown := ta.CursorLocation().Row
			if afterDown <= beforeRow {
				t.Errorf("page down did not move cursor: %d -> %d", beforeRow, afterDown)
			}
			ta.ActionCursorPageUp()
			_ = pilot.Pause()
			afterUp := ta.CursorLocation().Row
			if afterUp >= afterDown {
				t.Errorf("page up did not move cursor: %d -> %d", afterDown, afterUp)
			}
			// Without a cursor, page actions scroll only.
			_ = ta.SetReadOnly(true)
			_ = ta.SetShowCursor(false)
			cursorBefore := ta.CursorLocation()
			ta.ActionCursorPageUp()
			ta.ActionCursorPageDown()
			_ = pilot.Pause()
			if ta.CursorLocation() != cursorBefore {
				t.Errorf("page actions moved cursor without usable cursor: %v -> %v", cursorBefore, ta.CursorLocation())
			}
		})
	})

	t.Run("move cursor center", func(t *testing.T) {
		lines := make([]string, 0, 40)
		for i := 0; i < 40; i++ {
			lines = append(lines, fmt.Sprintf("line %d", i))
		}
		ta := NewTextArea(strings.Join(lines, "\n"))
		taRunAppSize(t, 40, 10, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			ta.MoveCursor(taLoc(20, 0), false, true)
			_ = pilot.Pause()
			scrollY := ta.ScrollOffset().Y
			// The cursor should be roughly centered in the viewport.
			height := ta.ContentSize().Height
			if height > 0 {
				relative := 20 - scrollY
				if relative < 0 || relative >= height {
					t.Errorf("centered cursor not visible: row 20 scrollY %d height %d", scrollY, height)
				}
			}
		})
	})

	t.Run("resize rewarps", func(t *testing.T) {
		ta := NewTextArea("abcdefghijklmnopqrstuvwxyz0123456789")
		taRunAppSize(t, 20, 6, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			if err := pilot.Pause(); err != nil {
				t.Fatal(err)
			}
			heightNarrow := ta.WrappedDocument.Height()
			if err := pilot.ResizeTerminal(40, 6); err != nil {
				t.Fatal(err)
			}
			if err := pilot.Pause(); err != nil {
				t.Fatal(err)
			}
			heightWide := ta.WrappedDocument.Height()
			if heightWide >= heightNarrow {
				t.Errorf("expected fewer wrapped lines after widening: %d -> %d", heightNarrow, heightWide)
			}
		})
	})
}

// ---------------------------------------------------------------------------
// Coverage-oriented tests for theme and helper branches
// ---------------------------------------------------------------------------

func taRequirePanic(t *testing.T, label string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected panic", label)
		}
	}()
	fn()
}

func TestTextAreaThemeCoverageBranches(t *testing.T) {
	t.Run("nil receivers, options and parse helpers", func(t *testing.T) {
		var nilTheme *TextAreaTheme
		nilTheme.ApplyCSS(nil)
		NewTextAreaTheme("no-text-area").ApplyCSS(nil)
		if nilTheme.Clone() != nil {
			t.Errorf("nil theme Clone should be nil")
		}
		if nilTheme.taThemeConfigured("base_style") {
			t.Errorf("nil theme should not report configured attributes")
		}
		bare := &TextAreaTheme{}
		if bare.taThemeConfigured("base_style") {
			t.Errorf("bare theme should not report configured attributes")
		}
		bare.setConfiguredStyle("base_style", richstyle.MustParseStyle("red"))
		if !bare.taThemeConfigured("base_style") || bare.BaseStyle == nil {
			t.Errorf("bare theme setConfiguredStyle failed: %+v", bare)
		}
		unknown := &TextAreaTheme{}
		unknown.setConfiguredStyle("not-a-field", richstyle.MustParseStyle("red"))
		if unknown.BaseStyle != nil || !unknown.taThemeConfigured("not-a-field") {
			t.Errorf("unknown configured style should only be marked: %+v", unknown)
		}

		nilSyntax := NewTextAreaTheme("nil-syntax", nil, WithTextAreaThemeSyntaxStyles(nil))
		if nilSyntax.SyntaxStyles == nil {
			t.Errorf("nil syntax styles option should install an empty map")
		}
		if len(nilSyntax.SyntaxStyles) != 0 {
			t.Errorf("nil syntax styles should be empty: %v", nilSyntax.SyntaxStyles)
		}

		if color := taRichColorFromThemeString(""); color != nil {
			t.Errorf("empty rich color = %v, want nil", color)
		}
		if color := taRichColorFromThemeString("#0178D4"); color == nil {
			t.Errorf("valid rich color returned nil")
		}
		if color := taRichColorFromThemeString("not-a-color"); color != nil {
			t.Errorf("invalid rich color = %v, want nil", color)
		}

		fallback := txcolor.Color{R: 1, G: 2, B: 3, A: 4}
		if got := taColorFromThemeString("", fallback); got != fallback {
			t.Errorf("empty theme color = %+v, want fallback", got)
		}
		if got := taColorFromThemeString("#0178D4", fallback); got == fallback {
			t.Errorf("valid theme color should override fallback: %+v", got)
		}
		if got := taColorFromThemeString("not-a-color", fallback); got != fallback {
			t.Errorf("invalid theme color = %+v, want fallback", got)
		}
	})

	t.Run("apply css fallbacks on unmounted textarea", func(t *testing.T) {
		ta := NewTextArea("")
		theme := NewTextAreaTheme("fallback")
		theme.ApplyCSS(ta)
		styles := map[string]*richstyle.Style{
			"base":             theme.BaseStyle,
			"gutter":           theme.GutterStyle,
			"cursor":           theme.CursorStyle,
			"cursor_line":      theme.CursorLineStyle,
			"cursor_line_gut":  theme.CursorLineGutterStyle,
			"bracket_matching": theme.BracketMatchingStyle,
			"selection":        theme.SelectionStyle,
		}
		for name, style := range styles {
			if style == nil {
				t.Errorf("theme %s style is nil after ApplyCSS", name)
			}
		}
		if theme.BaseStyle == nil || theme.BaseStyle.Color == nil {
			t.Errorf("base style fallback missing color: %+v", theme.BaseStyle)
		}
	})

	t.Run("component rich style branches", func(t *testing.T) {
		if !taComponentRichStyle(nil, []string{TextAreaCursorComponent}, false).IsNull() {
			t.Errorf("nil textarea component style should be null")
		}
		ta := NewTextArea("x")
		if !taComponentRichStyle(ta, []string{"missing-component"}, false).IsNull() {
			t.Errorf("missing component style should be null")
		}
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			_ = taComponentRichStyle(ta, []string{TextAreaCursorComponent}, true)
			_ = taComponentRichStyle(ta, []string{TextAreaCursorComponent}, false)
			_ = taComponentRichStyle(ta, []string{TextAreaGutterComponent}, false)
		})
	})
}

func TestTextAreaHelperCoverageBranches(t *testing.T) {
	t.Run("errors and location", func(t *testing.T) {
		var themeErr *ThemeDoesNotExistError
		if themeErr.Error() != "" {
			t.Errorf("nil ThemeDoesNotExistError message = %q", themeErr.Error())
		}
		if NewThemeDoesNotExistError("x").Error() == "" {
			t.Errorf("ThemeDoesNotExistError message is empty")
		}
		var langErr *LanguageDoesNotExistError
		if langErr.Error() != "" {
			t.Errorf("nil LanguageDoesNotExistError message = %q", langErr.Error())
		}
		langMessage := NewLanguageDoesNotExistError("ruby").Error()
		if !strings.Contains(langMessage, "ruby") {
			t.Errorf("LanguageDoesNotExistError message = %q", langMessage)
		}
		var historyErr *HistoryException
		if historyErr.Error() != "" {
			t.Errorf("nil HistoryException message = %q", historyErr.Error())
		}
		if NewHistoryException("history").Error() != "history" {
			t.Errorf("HistoryException message wrong")
		}
		var syntaxErr *SyntaxAwareDocumentError
		if syntaxErr.Error() != "" {
			t.Errorf("nil SyntaxAwareDocumentError message = %q", syntaxErr.Error())
		}
		if NewSyntaxAwareDocumentError("syntax").Error() != "syntax" {
			t.Errorf("SyntaxAwareDocumentError message wrong")
		}
		if loc := NewLocation(3, 4); loc != (Location{Row: 3, Column: 4}) {
			t.Errorf("NewLocation = %+v", loc)
		}
	})

	t.Run("rune slicing", func(t *testing.T) {
		cases := []struct {
			text       string
			start, end int
			want       string
		}{
			{"abc", 0, 3, "abc"},
			{"abc", -10, 10, "abc"},
			{"abc", -10, -5, ""},
			{"abc", -2, -1, "b"},
			{"abc", 2, 1, ""},
			{"abc", 10, 20, ""},
			{"abc", 1, 3, "bc"},
			{"αβγ", -2, 3, "βγ"},
		}
		for _, testCase := range cases {
			if got := taRuneSlice(testCase.text, testCase.start, testCase.end); got != testCase.want {
				t.Errorf("taRuneSlice(%q, %d, %d) = %q, want %q", testCase.text, testCase.start, testCase.end, got, testCase.want)
			}
		}
	})

	t.Run("generic slice replace and string/int slices", func(t *testing.T) {
		base := []int{1, 2, 3}
		replaceCases := []struct {
			start, end  int
			replacement []int
			want        []int
		}{
			{-10, -5, []int{9}, []int{9, 1, 2, 3}},
			{2, 1, []int{8}, []int{1, 2, 8, 3}},
			{10, 20, []int{7}, []int{1, 2, 3, 7}},
			{1, -10, []int{4}, []int{1, 4, 2, 3}},
			{-2, -1, nil, []int{1, 3}},
		}
		for _, testCase := range replaceCases {
			got := taSliceReplace(base, testCase.start, testCase.end, testCase.replacement)
			if fmt.Sprint(got) != fmt.Sprint(testCase.want) {
				t.Errorf("taSliceReplace(%v, %d, %d, %v) = %v, want %v",
					base, testCase.start, testCase.end, testCase.replacement, got, testCase.want)
			}
		}

		strBase := []string{"a", "b", "c"}
		strCases := []struct {
			start, end int
			want       []string
		}{
			{-10, 10, []string{"a", "b", "c"}},
			{-10, -5, []string{}},
			{-2, -1, []string{"b"}},
			{2, 1, []string{}},
			{10, 20, []string{}},
			{1, 3, []string{"b", "c"}},
		}
		for _, testCase := range strCases {
			got := taStringSlice(strBase, testCase.start, testCase.end)
			if fmt.Sprint(got) != fmt.Sprint(testCase.want) {
				t.Errorf("taStringSlice(%v, %d, %d) = %v, want %v",
					strBase, testCase.start, testCase.end, got, testCase.want)
			}
		}

		intBase := []int{0, 1, 2, 3}
		intCases := []struct {
			start, end int
			want       []int
		}{
			{-10, 10, []int{0, 1, 2, 3}},
			{-10, -5, []int{}},
			{-2, -1, []int{2}},
			{3, 1, []int{}},
			{10, 20, []int{}},
			{1, 3, []int{1, 2}},
		}
		for _, testCase := range intCases {
			got := taIntSlice(intBase, testCase.start, testCase.end)
			if fmt.Sprint(got) != fmt.Sprint(testCase.want) {
				t.Errorf("taIntSlice(%v, %d, %d) = %v, want %v",
					intBase, testCase.start, testCase.end, got, testCase.want)
			}
		}
	})

	t.Run("expand tabs", func(t *testing.T) {
		cases := []struct {
			text    string
			tabSize int
			want    string
		}{
			{"abc", 4, "abc"},
			{"a\tb", 4, "a   b"},
			{"\t", 0, "        "},
			{"\t", -1, "        "},
			{"a\tb\nc\td\r\te", 4, "a   b\nc   d\r    e"},
		}
		for _, testCase := range cases {
			if got := taExpandTabs(testCase.text, testCase.tabSize); got != testCase.want {
				t.Errorf("taExpandTabs(%q, %d) = %q, want %q", testCase.text, testCase.tabSize, got, testCase.want)
			}
		}
	})
}

func TestTextAreaDocumentCoverageBranches(t *testing.T) {
	t.Run("plain document query hooks", func(t *testing.T) {
		doc := NewDocument("abc")
		if got := doc.QuerySyntaxTree(nil, nil, nil); len(got) != 0 {
			t.Errorf("plain document query = %v", got)
		}
		if got := doc.PrepareQuery("q"); got != nil {
			t.Errorf("plain document PrepareQuery = %v", got)
		}
	})

	t.Run("syntax aware document when tree-sitter enabled", func(t *testing.T) {
		originalTreeSitter := TreeSitter
		TreeSitter = true
		defer func() { TreeSitter = originalTreeSitter }()

		doc, err := NewSyntaxAwareDocument("abc", "test-language")
		if err != nil || doc == nil || doc.Language != "test-language" {
			t.Fatalf("NewSyntaxAwareDocument = %v, %v", doc, err)
		}

		ta := NewTextArea("")
		marker := struct{ name string }{name: "custom-language"}
		ta.languages["mylang"] = NewTextAreaLanguage("mylang", marker, "(id) @variable")
		ta.setDocument("a\nb", "mylang")
		if !ta.IsSyntaxAware() {
			t.Errorf("setDocument should create a syntax aware document")
		}
		if ta.Text() != "a\nb" {
			t.Errorf("syntax aware document text = %q", ta.Text())
		}
		if syntaxDoc, ok := ta.Document.(*SyntaxAwareDocument); !ok || syntaxDoc.Language != marker {
			t.Errorf("document language = %#v, want marker", ta.Document)
		}

		// A registered language with no tree-sitter language object falls back
		// to GetLanguage, which returns nil, and raises LanguageDoesNotExistError.
		ta.languages["nolang"] = NewTextAreaLanguage("nolang", nil, "q")
		taRequirePanic(t, "registered language without language object", func() {
			ta.setDocument("x", "nolang")
		})
		// An unknown built-in language also raises LanguageDoesNotExistError.
		taRequirePanic(t, "missing language", func() {
			ta.setDocument("x", "python")
		})
	})

	t.Run("wrapped document offset info lookup", func(t *testing.T) {
		wrapped := NewWrappedDocument(NewDocument("abcdef"), 2, 4)
		if _, _, ok := wrapped.offsetToLineInfoAt(-1); ok {
			t.Errorf("negative offset should not be found")
		}
		if _, _, ok := wrapped.offsetToLineInfoAt(wrapped.Height()); ok {
			t.Errorf("offset at height should not be found")
		}
		row, section, ok := wrapped.offsetToLineInfoAt(0)
		if !ok || row != 0 || section != 0 {
			t.Errorf("offsetToLineInfoAt(0) = (%d, %d, %v)", row, section, ok)
		}
		empty := &WrappedDocument{width: 2}
		if loc := empty.OffsetToLocation(txgeom.Offset{X: 1, Y: 1}); loc != (Location{}) {
			t.Errorf("empty offsetToLineInfo OffsetToLocation = %+v", loc)
		}
	})
}

func TestTextAreaOptionsAndInitCoverage(t *testing.T) {
	t.Run("constructor options and panics", func(t *testing.T) {
		ta := NewTextArea("abc", nil, WithID("ta-option-id"), WithTextAreaPlaceholder("p"))
		if ta.Text() != "abc" || ta.Placeholder() != "p" {
			t.Errorf("NewTextArea options: text=%q placeholder=%v", ta.Text(), ta.Placeholder())
		}
		taRequirePanic(t, "unsupported TextArea option", func() {
			_ = NewTextArea("", 123)
		})

		editor := NewTextAreaCodeEditor("code", nil, WithID("ce-id"), WithTextAreaSoftWrap(true))
		if editor.Text() != "code" {
			t.Errorf("code editor text = %q", editor.Text())
		}
		if !editor.ShowLineNumbers() || !editor.SoftWrap() || editor.TabBehavior != TabBehaviorIndent {
			t.Errorf("code editor defaults: line numbers=%v soft wrap=%v tab behavior=%q",
				editor.ShowLineNumbers(), editor.SoftWrap(), editor.TabBehavior)
		}
		if editor.Theme() != "monokai" {
			t.Errorf("code editor theme = %q", editor.Theme())
		}
		taRequirePanic(t, "unsupported code editor option", func() {
			_ = NewTextAreaCodeEditor("", 123)
		})
	})

	t.Run("embedded Init and reactive host", func(t *testing.T) {
		type embeddedTextArea struct {
			TextArea
		}
		widget := &embeddedTextArea{}
		widget.Init(widget, WithID("embedded-ta"))
		if widget.Text() != "" || widget.Theme() != "css" {
			t.Errorf("embedded Init: text=%q theme=%q", widget.Text(), widget.Theme())
		}
		widget.SetText("hello")
		if widget.Text() != "hello" {
			t.Errorf("embedded SetText = %q", widget.Text())
		}

		ta := NewTextArea("")
		if host := textAreaReactiveHost(ta, nil); any(host) != any(ta) {
			t.Errorf("textAreaReactiveHost(owner) = %v, want owner", host)
		}
		if host := textAreaReactiveHost(123, ta); any(host) != any(ta) {
			t.Errorf("textAreaReactiveHost(fallback) = %v, want fallback", host)
		}
		if host := textAreaReactiveHost(123, 456); host != nil {
			t.Errorf("textAreaReactiveHost(none) = %v, want nil", host)
		}
		if host := textAreaReactiveHost(nil, nil); host != nil {
			t.Errorf("textAreaReactiveHost(nil, nil) = %v, want nil", host)
		}

		reactive := txreactive.NewReactive[int](0, txreactive.WithReactiveInit(false))
		taRequirePanic(t, "mustBindReactive nil host", func() {
			ta.mustBindReactive(nil, reactive, "name")
		})
		taRequirePanic(t, "mustBindReactive duplicate attribute", func() {
			ta.mustBindReactive(ta, reactive, "language")
		})
	})
}

func TestTextAreaMiscCoverageBranches(t *testing.T) {
	t.Run("message controls with nil receiver", func(t *testing.T) {
		if (*TextAreaChanged)(nil).Control() != nil {
			t.Errorf("nil Changed control should be nil")
		}
		if (*TextAreaSelectionChanged)(nil).Control() != nil {
			t.Errorf("nil SelectionChanged control should be nil")
		}
	})

	t.Run("placeholder truthiness", func(t *testing.T) {
		ta := NewTextArea("")
		nonEmptyContent := NewContent("x")
		nonEmptyText := richcore.NewText("x")
		emptyText := richcore.NewText("")
		cases := []struct {
			value any
			want  bool
		}{
			{nil, false},
			{"", false},
			{"x", true},
			{(*Content)(nil), false},
			{nonEmptyContent, true},
			{*nonEmptyContent, true},
			{(*richcore.Text)(nil), false},
			{nonEmptyText, true},
			{emptyText, false},
			{123, true},
		}
		for _, testCase := range cases {
			ta.placeholderReactive.SetRaw(testCase.value)
			if got := ta.placeholderTruthy(); got != testCase.want {
				t.Errorf("placeholderTruthy(%#v) = %v, want %v", testCase.value, got, testCase.want)
			}
		}
	})

	t.Run("parse edit args", func(t *testing.T) {
		loc := taLoc(2, 3)
		config := parseTextAreaEditArgs([]any{nil, (*Location)(nil), &loc, false})
		if config.location == nil || *config.location != loc || config.maintainSelectionOffset {
			t.Errorf("parseTextAreaEditArgs pointer = %+v", config)
		}
		config = parseTextAreaEditArgs([]any{taLoc(4, 5), true})
		if config.location == nil || *config.location != taLoc(4, 5) || !config.maintainSelectionOffset {
			t.Errorf("parseTextAreaEditArgs value = %+v", config)
		}
		config = parseTextAreaEditArgs(nil)
		if config.location != nil || !config.maintainSelectionOffset {
			t.Errorf("parseTextAreaEditArgs defaults = %+v", config)
		}
	})

	t.Run("keyboard and edit helpers", func(t *testing.T) {
		ta := NewTextArea("hello world")
		ta.OnKey(nil)
		if ta.replaceViaKeyboard("x", taLoc(0, 0), taLoc(0, 0)) == nil {
			t.Errorf("replaceViaKeyboard should return a result")
		}
		readOnly := NewTextArea("abc", WithTextAreaReadOnly(true))
		if result := readOnly.replaceViaKeyboard("x", taLoc(0, 0), taLoc(0, 3)); result != nil {
			t.Errorf("read only replaceViaKeyboard result = %+v", result)
		}

		ta3 := NewTextArea("hello world")
		ta3.SetSelection(taSel(0, 0, 0, 5))
		ta3.ActionDeleteWordLeft()
		if ta3.Text() != " world" {
			t.Errorf("delete word left with selection = %q", ta3.Text())
		}
		ta2 := NewTextArea("hello world")
		ta2.SetSelection(taSel(0, 0, 0, 5))
		ta2.ActionDeleteWordRight()
		if ta2.Text() != " world" {
			t.Errorf("delete word right with selection = %q", ta2.Text())
		}

		noCursor := NewTextArea("abc", WithTextAreaReadOnly(true), WithTextAreaShowCursor(false))
		noCursor.ActionCursorWordLeft()
		noCursor.ActionCursorWordRight()
		if noCursor.Text() != "abc" {
			t.Errorf("word actions changed read only text: %q", noCursor.Text())
		}
	})

	t.Run("misc state hooks", func(t *testing.T) {
		ta := NewTextArea("")
		ta.appThemeChanged()
		ta.themeObject = nil
		ta.appThemeChanged()
		ta.UpdateSuggestion()
		ta.callUpdateSuggestion()
		ta.watchScrollX()
		ta.watchScrollY()
		if ta.MatchingBracketLocation() != nil {
			t.Errorf("initial matching bracket should be nil")
		}
		loc := taLoc(1, 2)
		ta.matchingBracketLocation = &loc
		if got := ta.MatchingBracketLocation(); got == nil || *got != loc {
			t.Errorf("MatchingBracketLocation = %v, want %+v", got, loc)
		}
		ta.OnMouseDown(nil)
		ta.OnMouseMove(nil)
		ta.OnPaste(nil)
	})

	t.Run("reverse character iteration and bracket reach", func(t *testing.T) {
		ta := NewTextArea("abc")
		count := 0
		var locations []Location
		ta.yieldCharacterLocationsReverse(taLoc(0, 10), func(character string, location Location) bool {
			count++
			locations = append(locations, location)
			return true
		})
		if count != 3 {
			t.Errorf("reverse iteration count = %d, want 3 (locations=%v)", count, locations)
		}
		if got := ta.FindMatchingBracket("(", taLoc(0, 0)); got != nil {
			t.Errorf("FindMatchingBracket on non-bracket = %v", got)
		}
	})

	t.Run("refresh and app helpers", func(t *testing.T) {
		ta := NewTextArea("")
		ta.RefreshRegions(nil)
		ta.WatchSoftWrap()
		ta.setAppCursorPosition(txgeom.Offset{X: 1, Y: 2})
		ta.appClearSelection()
		ta.appCopyToClipboard("text")
		if got := ta.appClipboard(); got != "" {
			t.Errorf("unmounted clipboard = %q", got)
		}

		var nilApp *App
		nilApp.textAreaSetCursorPosition(txgeom.Offset{X: 1, Y: 1})
		app := &App{}
		app.textAreaSetCursorPosition(txgeom.Offset{X: 3, Y: 4})
		if app.cursorPosition != (txgeom.Offset{X: 3, Y: 4}) {
			t.Errorf("app cursor position = %+v", app.cursorPosition)
		}
		taRunApp(t, []any{NewTextArea("x")}, func(app *taTestApp, pilot *Pilot) {
			ta.RefreshRegions(nil)
			ta.WatchSoftWrap()
			ta.watchScrollX()
			_ = pilot.Pause()
		})
	})
}

// ---------------------------------------------------------------------------
// Regressions ported from upstream textual tests
// ---------------------------------------------------------------------------

func TestTextAreaUpstreamRegressions(t *testing.T) {
	t.Run("insert newline normalization", func(t *testing.T) {
		ta := NewTextArea("")
		ta.Insert("\r\n\r\n\r\n")
		if ta.Text() != "\n\n\n" {
			t.Errorf("windows newlines normalized to %q, want \\n\\n\\n", ta.Text())
		}
		ta2 := NewTextArea("")
		ta2.Insert("\r\r\r")
		if ta2.Text() != "\n\n\n" {
			t.Errorf("old mac newlines normalized to %q, want \\n\\n\\n", ta2.Text())
		}
	})

	t.Run("insert and replace empty strings", func(t *testing.T) {
		ta := NewTextArea("0123456789")
		ta.Insert("", taLoc(0, 3))
		if ta.Text() != "0123456789" {
			t.Errorf("empty insert changed text to %q", ta.Text())
		}
		ta.Replace("", taLoc(0, 3), taLoc(0, 7))
		if ta.Text() != "012789" {
			t.Errorf("empty replace text = %q, want 012789", ta.Text())
		}
	})

	t.Run("api edits allowed in read only mode", func(t *testing.T) {
		ta := NewTextArea("0123456789", WithTextAreaReadOnly(true))
		ta.Replace("X", taLoc(0, 1), taLoc(0, 5))
		if ta.Text() != "0X56789" {
			t.Fatalf("replace in read only = %q", ta.Text())
		}
		ta.Insert("X")
		if ta.Text() != "X0X56789" {
			t.Fatalf("insert in read only = %q", ta.Text())
		}
		ta.Delete(taLoc(0, 0), taLoc(0, 2))
		if ta.Text() != "X56789" {
			t.Fatalf("delete in read only = %q", ta.Text())
		}
	})

	t.Run("insert near cursor maintains selection offset", func(t *testing.T) {
		cases := []struct {
			cursorLocation    Location
			insertLocation    Location
			cursorDestination Location
		}{
			{taLoc(0, 3), taLoc(0, 2), taLoc(0, 4)},
			{taLoc(0, 3), taLoc(0, 3), taLoc(0, 4)},
			{taLoc(0, 3), taLoc(0, 4), taLoc(0, 3)},
			{taLoc(0, 3), taLoc(0, 5), taLoc(0, 3)},
		}
		for _, testCase := range cases {
			ta := NewTextArea("012345")
			ta.MoveCursor(testCase.cursorLocation)
			ta.Insert("X", testCase.insertLocation)
			if ta.Selection() != TextAreaSelectionCursor(testCase.cursorDestination) {
				t.Errorf("insert X at %v from cursor %v: selection = %+v, want %v",
					testCase.insertLocation, testCase.cursorLocation, ta.Selection(), testCase.cursorDestination)
			}
		}
	})

	t.Run("issue 4301 selection replace delete undo then cursor down", func(t *testing.T) {
		text := strings.Join([]string{
			"01234567890 - 0",
			"01234567890 - 1",
			"01234567890 - 2",
			"01234567890 - 3",
			"01234567890 - 4",
			"01234567890 - 5",
			"01234567890 - 6",
			"01234567890 - 7",
			"01234567890 - 8",
			"01234567890 - 9",
		}, "\n")
		selected := "567890 - 0\n01234567890 - 1\n01234"
		selections := []TextAreaSelection{taSel(0, 5, 2, 5), taSel(2, 5, 0, 5)}
		for _, selection := range selections {
			for _, key := range []string{"A", "delete", "backspace"} {
				ta := NewTextArea(text)
				taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
					_ = ta.SetSelection(selection)
					if got := ta.SelectedText(); got != selected {
						t.Errorf("selected text = %q, want %q", got, selected)
					}
					if err := pilot.Press(key); err != nil {
						t.Fatal(err)
					}
					if err := pilot.Press("ctrl+z"); err != nil {
						t.Fatal(err)
					}
					if ta.Text() != text {
						t.Errorf("text after undo = %q, want original", ta.Text())
					}
					for i := 0; i < 10; i++ {
						if err := pilot.Press("down"); err != nil {
							t.Fatal(err)
						}
					}
				})
			}
		}
	})

	t.Run("paste is an isolated undo batch", func(t *testing.T) {
		ta := NewTextArea("")
		taRunApp(t, []any{ta}, func(app *taTestApp, pilot *Pilot) {
			app.PostMessage(NewPaste("hello "))
			app.PostMessage(NewPaste("world"))
			_ = pilot.Pause()
			if ta.Text() != "hello world" {
				t.Fatalf("text after pastes = %q", ta.Text())
			}
			if err := pilot.Press("!"); err != nil {
				t.Fatal(err)
			}
			ta.Undo()
			if ta.Text() != "hello world" {
				t.Errorf("undo 1 text = %q, want %q", ta.Text(), "hello world")
			}
			ta.Undo()
			if ta.Text() != "hello " {
				t.Errorf("undo 2 text = %q, want %q", ta.Text(), "hello ")
			}
			ta.Undo()
			if ta.Text() != "" {
				t.Errorf("undo 3 text = %q, want empty", ta.Text())
			}
		})
	})
}

package textual

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	txansi "github.com/chhongzh/go-textualize/ansi"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// -----------------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------------

func newTestParser() *XTermParser { return NewXTermParser(false) }

// mustFeed feeds data to the parser and fails the test on error.
func mustFeed(t *testing.T, p *XTermParser, data string) []TerminalEvent {
	t.Helper()
	events, err := p.Feed(data)
	if err != nil {
		t.Fatalf("Feed(%q) returned error: %v", data, err)
	}
	return events
}

// mustFeedEOF signals end of input to the parser.
func mustFeedEOF(t *testing.T, p *XTermParser) []TerminalEvent {
	t.Helper()
	return mustFeed(t, p, "")
}

// feedAndFlush feeds data and then signals EOF, returning all events.
func feedAndFlush(t *testing.T, p *XTermParser, data string) []TerminalEvent {
	t.Helper()
	events := mustFeed(t, p, data)
	return append(events, mustFeedEOF(t, p)...)
}

// keyOf asserts that event is a *Key.
func keyOf(t *testing.T, event TerminalEvent) *Key {
	t.Helper()
	key, ok := event.(*Key)
	if !ok {
		t.Fatalf("expected *Key event, got %T", event)
	}
	return key
}

// keysOf converts all events to *Key values.
func keysOf(t *testing.T, events []TerminalEvent) []*Key {
	t.Helper()
	keys := make([]*Key, len(events))
	for index, event := range events {
		keys[index] = keyOf(t, event)
	}
	return keys
}

// eventKeys returns the key names of all events (asserting they are keys).
// It returns nil when there are no events.
func eventKeys(t *testing.T, events []TerminalEvent) []string {
	t.Helper()
	if len(events) == 0 {
		return nil
	}
	keys := make([]string, len(events))
	for index, key := range keysOf(t, events) {
		keys[index] = key.Key
	}
	return keys
}

// characterOf returns the character of a key, or "<nil>" for None.
func characterOf(key *Key) string {
	if key.Character == nil {
		return "<nil>"
	}
	return *key.Character
}

// mouseEventOf extracts the event name and MouseEvent payload.
func mouseEventOf(t *testing.T, event TerminalEvent) (string, MouseEvent) {
	t.Helper()
	switch e := event.(type) {
	case *MouseDown:
		return "MouseDown", e.MouseEvent
	case *MouseUp:
		return "MouseUp", e.MouseEvent
	case *MouseMove:
		return "MouseMove", e.MouseEvent
	case *MouseScrollUp:
		return "MouseScrollUp", e.MouseEvent
	case *MouseScrollDown:
		return "MouseScrollDown", e.MouseEvent
	case *MouseScrollLeft:
		return "MouseScrollLeft", e.MouseEvent
	case *MouseScrollRight:
		return "MouseScrollRight", e.MouseEvent
	}
	t.Fatalf("expected a mouse event, got %T", event)
	return "", MouseEvent{}
}

// chunks splits data into chunks of size characters (size 0 yields data once).
func chunks(data string, size int) []string {
	if size == 0 {
		return []string{data}
	}
	var result []string
	for start := 0; start < len(data); start += size {
		end := start + size
		if end > len(data) {
			end = len(data)
		}
		result = append(result, data[start:end])
	}
	return result
}

// -----------------------------------------------------------------------------
// Ports of ref/textual/tests/test_xterm_parser.py
// -----------------------------------------------------------------------------

func TestVaryingParserChunkSizesNoMissingData(t *testing.T) {
	for _, chunkSize := range []int{2, 3, 4, 5, 6} {
		parser := newTestParser()
		end := "\x1b[8~"
		text := "ABCDEFGH"
		var events []TerminalEvent
		for _, chunk := range chunks(end+text, chunkSize) {
			events = append(events, mustFeed(t, parser, chunk)...)
		}
		if len(events) == 0 {
			t.Fatalf("chunk size %d: no events", chunkSize)
		}
		if got := keyOf(t, events[0]).Key; got != "end" {
			t.Errorf("chunk size %d: first key = %q, want end", chunkSize, got)
		}
		gotText := make([]string, 0, len(events)-1)
		for _, event := range events[1:] {
			gotText = append(gotText, keyOf(t, event).Key)
		}
		if strings.Join(gotText, "") != text {
			t.Errorf("chunk size %d: keys = %q, want %q", chunkSize, strings.Join(gotText, ""), text)
		}
	}
}

func TestBracketedPaste(t *testing.T) {
	parser := newTestParser()
	pastedText := "PASTED"
	events := feedAndFlush(t, parser, "\x1b[200~"+pastedText+"\x1b[201~")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	paste, ok := events[0].(*Paste)
	if !ok {
		t.Fatalf("expected *Paste, got %T", events[0])
	}
	if paste.Text != pastedText {
		t.Errorf("Paste.Text = %q, want %q", paste.Text, pastedText)
	}
}

func TestBracketedPasteContentContainsEscapeCodes(t *testing.T) {
	parser := newTestParser()
	pastedText := "PAS\x0fTED"
	events := feedAndFlush(t, parser, "\x1b[200~"+pastedText+"\x1b[201~")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if paste := events[0].(*Paste); paste.Text != pastedText {
		t.Errorf("Paste.Text = %q, want %q", paste.Text, pastedText)
	}
}

func TestBracketedPasteAmongstOtherCodes(t *testing.T) {
	parser := newTestParser()
	pastedText := "PASTED"
	events := feedAndFlush(t, parser, "\x1b[8~\x1b[200~"+pastedText+"\x1b[201~\x1b[8~")
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	if got := keyOf(t, events[0]).Key; got != "end" {
		t.Errorf("events[0].Key = %q, want end", got)
	}
	if paste, ok := events[1].(*Paste); !ok || paste.Text != pastedText {
		t.Errorf("events[1] = %#v, want Paste(%q)", events[1], pastedText)
	}
	if got := keyOf(t, events[2]).Key; got != "end" {
		t.Errorf("events[2].Key = %q, want end", got)
	}
}

func TestCantMatchEscapeSequenceTooLong(t *testing.T) {
	parser := newTestParser()
	sequence := "\x1b[123456789123456789123123456789123456789123"
	events := feedAndFlush(t, parser, sequence)
	if len(events) != utf8.RuneCountInString(sequence) {
		t.Fatalf("got %d events, want %d", len(events), utf8.RuneCountInString(sequence))
	}
	keys := keysOf(t, events)
	// When backtracking '\x1b' is translated to '^'.
	if keys[0].Key != "circumflex_accent" || characterOf(keys[0]) != "^" {
		t.Errorf("keys[0] = (%q, %q), want (circumflex_accent, ^)", keys[0].Key, characterOf(keys[0]))
	}
	for index, character := range []rune(sequence)[1:] {
		if got := characterOf(keys[index+1]); got != string(character) {
			t.Errorf("keys[%d].Character = %q, want %q", index+1, got, string(character))
		}
	}
}

func TestUnknownSequenceFollowedByKnownSequence(t *testing.T) {
	for _, chunkSize := range []int{2, 3, 4, 5, 6} {
		parser := newTestParser()
		sequence := "\x1b[?" + "\x1b[8~"
		var events []TerminalEvent
		for _, chunk := range chunks(sequence, chunkSize) {
			events = append(events, mustFeed(t, parser, chunk)...)
		}
		got := eventKeys(t, events)
		want := []string{"circumflex_accent", "left_square_bracket", "question_mark", "end"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("chunk size %d: keys = %v, want %v", chunkSize, got, want)
		}
	}
}

func TestSimpleKeyPressesAllDeliveredInOrder(t *testing.T) {
	parser := newTestParser()
	sequence := "123abc"
	events := mustFeed(t, parser, sequence)
	if got := strings.Join(eventKeys(t, events), ""); got != sequence {
		t.Errorf("keys = %q, want %q", got, sequence)
	}
}

func TestSimpleKeypressNonCharacterKey(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x09")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if got := keyOf(t, events[0]).Key; got != "tab" {
		t.Errorf("Key = %q, want tab", got)
	}
}

func TestKeyPressesAndEscapeSequenceMixed(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "abc\x1b[13~123")
	if len(events) != 7 {
		t.Fatalf("got %d events, want 7", len(events))
	}
	if got := strings.Join(eventKeys(t, events), ""); got != "abcf3123" {
		t.Errorf("keys = %q, want abcf3123", got)
	}
}

func TestSingleEscape(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b")
	events = append(events, mustFeedEOF(t, parser)...)
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"escape"}) {
		t.Errorf("keys = %v, want [escape]", got)
	}
	if characterOf(keyOf(t, events[0])) != "\x1b" {
		t.Errorf("escape character = %q", characterOf(keyOf(t, events[0])))
	}
}

func TestDoubleEscape(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b\x1b")
	events = append(events, mustFeedEOF(t, parser)...)
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"escape", "escape"}) {
		t.Errorf("keys = %v, want [escape escape]", got)
	}
}

func TestKeys(t *testing.T) {
	tests := []struct {
		sequence  string
		key       string
		character string // "<nil>" means None
	}{
		{"a", "a", "a"},
		{"B", "B", "B"},
		{"\x1b[97;;97u", "a", "a"},
		{"\x1b[97;2;65u", "A", "A"},
		{"\x1ba", "alt+a", "a"},
		{"\x1b[97;3u", "alt+a", "<nil>"},
		{"\x1b[97;4u", "alt+shift+a", "<nil>"},
		{"\x1bA", "alt+shift+a", "A"},
		{"\x1b[120;7u", "alt+ctrl+x", "<nil>"},
		{"\x1b[57443;3u", "left_alt", "<nil>"},
		{"\x1b[127;3u", "alt+backspace", "<nil>"},
		{"\x1b[27u", "escape", "<nil>"},
		{"\x1b[32;;32u", "space", " "},
		{"\x1b[32;2;32u", "shift+space", " "},
		{"\x1b[13u", "enter", "\r"},
		{"\x1b[9u", "tab", "\t"},
		{"\x1b[2~", "insert", "<nil>"},
		{"\x1b[1D", "left", "<nil>"},
		{"\x1b[5~", "pageup", "<nil>"},
		{"\x1b[57399u", "0", "0"},
		{"\x1b[57419u", "up", "<nil>"},
		{"\x1b[57358u", "caps_lock", "<nil>"},
		{"\x1b[57428u", "media_play", "<nil>"},
		{"\x1b[57441;3u", "left_shift", "<nil>"},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if len(events) == 0 {
			t.Errorf("%q: no events", test.sequence)
			continue
		}
		key := keyOf(t, events[0])
		if key.Key != test.key {
			t.Errorf("%q: Key = %q, want %q", test.sequence, key.Key, test.key)
		}
		if got := characterOf(key); got != test.character {
			t.Errorf("%q: Character = %q, want %q", test.sequence, got, test.character)
		}
	}
}

func TestExtendedKeys(t *testing.T) {
	parser := newTestParser()
	events := feedAndFlush(t, parser, "\x1b[58;2;126:47u")
	keys := keysOf(t, events)
	if len(keys) != 2 {
		t.Fatalf("got %d events, want 2", len(keys))
	}
	if got := characterOf(keys[0]) + characterOf(keys[1]); got != "~/" {
		t.Errorf("characters = %q, want ~/", got)
	}
	if keys[0].Key != "tilde" || keys[1].Key != "slash" {
		t.Errorf("keys = %q, %q, want tilde, slash", keys[0].Key, keys[1].Key)
	}

	// Non-decimal colon codepoints produce chr(1).
	tests := []struct {
		sequence   string
		keys       []string
		characters []string
	}{
		{"\x1b[97;5;1:2u", []string{"ctrl+\x01", "ctrl+\x02"}, []string{"\x01", "\x02"}},
		{"\x1b[97;5;:u", []string{"ctrl+\x01", "ctrl+\x01"}, []string{"\x01", "\x01"}},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if got := eventKeys(t, events); !reflect.DeepEqual(got, test.keys) {
			t.Errorf("%q: keys = %v, want %v", test.sequence, got, test.keys)
		}
		var characters []string
		for _, key := range keysOf(t, events) {
			characters = append(characters, characterOf(key))
		}
		if !reflect.DeepEqual(characters, test.characters) {
			t.Errorf("%q: characters = %v, want %v", test.sequence, characters, test.characters)
		}
	}
}

func TestExtendedKeyModifierCombinations(t *testing.T) {
	tests := []struct {
		sequence  string
		key       string
		character string
	}{
		// Kitty modifier bits: shift=1, alt=2, ctrl=4, super=8, hyper=16, meta=32.
		{"\x1b[97;1u", "a", "a"}, // modifiers == 1 -> modifier_bits == 0
		{"\x1b[97;2u", "shift+a", "<nil>"},
		{"\x1b[97;5u", "ctrl+a", "<nil>"},
		{"\x1b[97;6u", "ctrl+shift+a", "<nil>"},
		{"\x1b[97;9u", "super+a", "<nil>"},
		{"\x1b[97;17u", "hyper+a", "<nil>"},
		{"\x1b[97;33u", "meta+a", "<nil>"},
		{"\x1b[97;3;97u", "a", "a"}, // text present: alt modifier is redundant
		{"\x1b[97;5;97u", "ctrl+a", "a"},
		{"\x1b[97;7;97u", "ctrl+a", "a"},
		{"\x1b[97;2;32u", "shift+space", " "},
		{"\x1b[97;3;32u", "space", " "}, // text present: alt modifier is redundant
		{"\x1b[32;3;32u", "space", " "},
		{"\x1b[1;2P", "shift+f1", "<nil>"},
		{"\x1b[1;5P", "ctrl+f1", "<nil>"},
		{"\x1b[1;6P", "ctrl+shift+f1", "<nil>"},
		{"\x1b[3;2~", "shift+delete", "<nil>"},
		{"\x1b[3;5~", "ctrl+delete", "<nil>"},
		{"\x1b[3;6~", "ctrl+shift+delete", "<nil>"},
		{"\x1b[57376u", "f13", "<nil>"},
		{"\x1b[57409u", "decimal", "<nil>"},
		{"\x1b[57427~", "kp_begin", "<nil>"},
		{"\x1b[1E", "kp_begin", "<nil>"},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if len(events) == 0 {
			t.Errorf("%q: no events", test.sequence)
			continue
		}
		key := keyOf(t, events[0])
		if key.Key != test.key {
			t.Errorf("%q: Key = %q, want %q", test.sequence, key.Key, test.key)
		}
		if got := characterOf(key); got != test.character {
			t.Errorf("%q: Character = %q, want %q", test.sequence, got, test.character)
		}
	}
}

func TestMouseClick(t *testing.T) {
	tests := []struct {
		sequence string
		event    string
		shift    bool
		meta     bool
	}{
		{"\x1b[<0;50;25M", "MouseDown", false, false},
		{"\x1b[<4;50;25M", "MouseDown", true, false},
		{"\x1b[<8;50;25M", "MouseDown", false, true},
		{"\x1b[<12;50;25M", "MouseDown", true, true},
		{"\x1b[<0;50;25m", "MouseUp", false, false},
		{"\x1b[<4;50;25m", "MouseUp", true, false},
		{"\x1b[<8;50;25m", "MouseUp", false, true},
		{"\x1b[<12;50;25m", "MouseUp", true, true},
		{"\x1b[<16;50;25M", "MouseDown", false, false}, // ctrl
	}
	for _, test := range tests {
		parser := newTestParser()
		events := mustFeed(t, parser, test.sequence)
		if len(events) != 1 {
			t.Fatalf("%q: got %d events, want 1", test.sequence, len(events))
		}
		name, mouse := mouseEventOf(t, events[0])
		if name != test.event {
			t.Errorf("%q: event = %s, want %s", test.sequence, name, test.event)
		}
		if mouse.X != 49 || mouse.Y != 24 {
			t.Errorf("%q: x, y = %d, %d, want 49, 24", test.sequence, mouse.X, mouse.Y)
		}
		if mouse.ScreenX != 49 || mouse.ScreenY != 24 {
			t.Errorf("%q: screen_x, screen_y = %d, %d, want 49, 24", test.sequence, mouse.ScreenX, mouse.ScreenY)
		}
		if mouse.PointerX != 49 || mouse.PointerY != 24 || mouse.PointerScreenX != 49 || mouse.PointerScreenY != 24 {
			t.Errorf("%q: pointer coordinates unexpected: %#v", test.sequence, mouse)
		}
		if mouse.Meta != test.meta {
			t.Errorf("%q: meta = %t, want %t", test.sequence, mouse.Meta, test.meta)
		}
		if mouse.Shift != test.shift {
			t.Errorf("%q: shift = %t, want %t", test.sequence, mouse.Shift, test.shift)
		}
	}
}

func TestMouseMove(t *testing.T) {
	tests := []struct {
		sequence string
		shift    bool
		meta     bool
		button   int
	}{
		{"\x1b[<32;15;38M", false, false, 1},
		{"\x1b[<35;15;38M", false, false, 0},
		{"\x1b[<39;15;38M", true, false, 0},
		{"\x1b[<43;15;38M", false, true, 0},
		{"\x1b[<3;15;38M", false, false, 0},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := mustFeed(t, parser, test.sequence)
		if len(events) != 1 {
			t.Fatalf("%q: got %d events, want 1", test.sequence, len(events))
		}
		name, mouse := mouseEventOf(t, events[0])
		if name != "MouseMove" {
			t.Errorf("%q: event = %s, want MouseMove", test.sequence, name)
		}
		if mouse.X != 14 || mouse.Y != 37 {
			t.Errorf("%q: x, y = %d, %d, want 14, 37", test.sequence, mouse.X, mouse.Y)
		}
		if mouse.Shift != test.shift || mouse.Meta != test.meta || mouse.Button != test.button {
			t.Errorf("%q: shift=%t meta=%t button=%d, want %t %t %d", test.sequence, mouse.Shift, mouse.Meta, mouse.Button, test.shift, test.meta, test.button)
		}
	}
}

func TestMouseScroll(t *testing.T) {
	tests := []struct {
		sequence string
		event    string
		shift    bool
		meta     bool
	}{
		{"\x1b[<64;18;25M", "MouseScrollUp", false, false},
		{"\x1b[<68;18;25M", "MouseScrollUp", true, false},
		{"\x1b[<72;18;25M", "MouseScrollUp", false, true},
		{"\x1b[<65;18;25M", "MouseScrollDown", false, false},
		{"\x1b[<69;18;25M", "MouseScrollDown", true, false},
		{"\x1b[<73;18;25M", "MouseScrollDown", false, true},
		{"\x1b[<66;18;25M", "MouseScrollLeft", false, false},
		{"\x1b[<70;18;25M", "MouseScrollLeft", true, false},
		{"\x1b[<74;18;25M", "MouseScrollLeft", false, true},
		{"\x1b[<67;18;25M", "MouseScrollRight", false, false},
		{"\x1b[<71;18;25M", "MouseScrollRight", true, false},
		{"\x1b[<75;18;25M", "MouseScrollRight", false, true},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := mustFeed(t, parser, test.sequence)
		if len(events) != 1 {
			t.Fatalf("%q: got %d events, want 1", test.sequence, len(events))
		}
		name, mouse := mouseEventOf(t, events[0])
		if name != test.event {
			t.Errorf("%q: event = %s, want %s", test.sequence, name, test.event)
		}
		if mouse.X != 17 || mouse.Y != 24 {
			t.Errorf("%q: x, y = %d, %d, want 17, 24", test.sequence, mouse.X, mouse.Y)
		}
		if mouse.Button != 0 {
			t.Errorf("%q: button = %d, want 0", test.sequence, mouse.Button)
		}
		if mouse.Shift != test.shift || mouse.Meta != test.meta {
			t.Errorf("%q: shift=%t meta=%t, want %t %t", test.sequence, mouse.Shift, mouse.Meta, test.shift, test.meta)
		}
	}
}

func TestMouseEventDetectedButInfoNotParsed(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[<65;18;20;25M")
	if len(events) != 0 {
		t.Errorf("got %d events, want 0", len(events))
	}
}

func TestEscapeSequenceResultingInMultipleKeypresses(t *testing.T) {
	// Upstream marks this test xfail because the Kitty keyboard protocol
	// parses the sequence as a single modified key; when the Kitty protocol
	// is disabled the ANSI table maps it to two key events.
	parser := newTestParser()
	events := feedAndFlush(t, parser, "\x1b[2;4~")
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"alt+shift+insert"}) {
		t.Errorf("kitty enabled: keys = %v, want [alt+shift+insert]", got)
	}

	original := xtermDisableKittyKey
	xtermDisableKittyKey = true
	defer func() { xtermDisableKittyKey = original }()
	parser = newTestParser()
	events = feedAndFlush(t, parser, "\x1b[2;4~")
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"escape", "shift+insert"}) {
		t.Errorf("kitty disabled: keys = %v, want [escape shift+insert]", got)
	}
}

func TestTerminalModeReportingSynchronizedOutput(t *testing.T) {
	for parameter := 1; parameter <= 4; parameter++ {
		parser := newTestParser()
		sequence := "\x1b[?2026;" + strconv.Itoa(parameter) + "$y"
		events := mustFeed(t, parser, sequence)
		if len(events) != 1 {
			t.Fatalf("%q: got %d events, want 1", sequence, len(events))
		}
		if _, ok := events[0].(*TerminalSupportsSynchronizedOutput); !ok {
			t.Errorf("%q: event = %T, want *TerminalSupportsSynchronizedOutput", sequence, events[0])
		}
	}
	// Parameter 0 means "not supported": no event.
	parser := newTestParser()
	if events := mustFeed(t, parser, "\x1b[?2026;0$y"); len(events) != 0 {
		t.Errorf("parameter 0: got %d events, want 0", len(events))
	}
	// A different mode id is not reported.
	if events := mustFeed(t, parser, "\x1b[?2026;1$z"); len(events) != 0 {
		t.Errorf("bad terminator: got %d events, want 0", len(events))
	}
}

func TestInBandWindowResizeModeReport(t *testing.T) {
	tests := []struct {
		parameter int
		supported bool
		enabled   bool
	}{
		{0, false, false},
		{1, true, true},
		{2, true, false},
		{3, true, true},
		{4, false, false},
		{5, true, false},
		{9, true, false},
	}
	for _, test := range tests {
		parser := newTestParser()
		sequence := "\x1b[?2048;" + strconv.Itoa(test.parameter) + "$y"
		events := mustFeed(t, parser, sequence)
		if len(events) != 1 {
			t.Fatalf("%q: got %d events, want 1", sequence, len(events))
		}
		resize, ok := events[0].(*InBandWindowResize)
		if !ok {
			t.Fatalf("%q: event = %T, want *InBandWindowResize", sequence, events[0])
		}
		if resize.Supported != test.supported || resize.Enabled != test.enabled {
			t.Errorf("%q: supported=%t enabled=%t, want %t %t", sequence, resize.Supported, resize.Enabled, test.supported, test.enabled)
		}
	}
}

func TestModeReportConfiguration(t *testing.T) {
	// SMOOTH_SCROLL disabled: the 2048 mode report is ignored.
	originalSmooth := xtermSmoothScroll
	originalITerm := isITerm
	defer func() {
		xtermSmoothScroll = originalSmooth
		isITerm = originalITerm
	}()

	xtermSmoothScroll = false
	parser := newTestParser()
	if events := mustFeed(t, parser, "\x1b[?2048;1$y"); len(events) != 0 {
		t.Errorf("smooth scroll disabled: got %d events, want 0", len(events))
	}
	// 2026 is unaffected.
	parser = newTestParser()
	if events := mustFeed(t, parser, "\x1b[?2026;1$y"); len(events) != 1 {
		t.Errorf("2026 with smooth scroll disabled: got %d events, want 1", len(events))
	}

	xtermSmoothScroll = true
	isITerm = true
	parser = newTestParser()
	if events := mustFeed(t, parser, "\x1b[?2048;1$y"); len(events) != 0 {
		t.Errorf("iTerm: got %d events, want 0", len(events))
	}
}

func TestInBandWindowResize(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[48;10;20;300;400t")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	resize, ok := events[0].(*Resize)
	if !ok {
		t.Fatalf("event = %T, want *Resize", events[0])
	}
	if resize.Size != (txgeom.Size{Width: 20, Height: 10}) {
		t.Errorf("Size = %+v, want 20x10", resize.Size)
	}
	if resize.VirtualSize != resize.Size || resize.ContainerSize != resize.Size {
		t.Errorf("VirtualSize/ContainerSize = %+v / %+v, want equal to Size", resize.VirtualSize, resize.ContainerSize)
	}
	if resize.PixelSize == nil || *resize.PixelSize != (txgeom.Size{Width: 400, Height: 300}) {
		t.Errorf("PixelSize = %v, want 400x300", resize.PixelSize)
	}
	if parser.TerminalSize == nil || *parser.TerminalSize != (txgeom.Size{Width: 20, Height: 10}) {
		t.Errorf("TerminalSize = %v", parser.TerminalSize)
	}
	if parser.TerminalPixelSize == nil || *parser.TerminalPixelSize != (txgeom.Size{Width: 400, Height: 300}) {
		t.Errorf("TerminalPixelSize = %v", parser.TerminalPixelSize)
	}
	if !parser.MousePixels {
		t.Errorf("MousePixels = false, want true")
	}
	mustFeedEOF(t, parser)
}

func TestInBandWindowResizeColonFields(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[48;10:5;20:9;300:1;400:2t")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	resize := events[0].(*Resize)
	if resize.Size != (txgeom.Size{Width: 20, Height: 10}) {
		t.Errorf("Size = %+v, want 20x10", resize.Size)
	}
	if resize.PixelSize == nil || *resize.PixelSize != (txgeom.Size{Width: 400, Height: 300}) {
		t.Errorf("PixelSize = %v", resize.PixelSize)
	}
	mustFeedEOF(t, parser)
}

func TestMousePixelScaling(t *testing.T) {
	parser := newTestParser()
	if events := mustFeed(t, parser, "\x1b[48;10;20;300;400t"); len(events) != 1 {
		t.Fatalf("resize: got %d events, want 1", len(events))
	}
	events := mustFeed(t, parser, "\x1b[<0;5;3M")
	if len(events) != 1 {
		t.Fatalf("mouse: got %d events, want 1", len(events))
	}
	name, mouse := mouseEventOf(t, events[0])
	if name != "MouseDown" {
		t.Errorf("event = %s, want MouseDown", name)
	}
	// x = (5-1) / (400/20) = 0.2, y = (3-1) / (300/10) = 0.06666...
	if mouse.X != 0 || mouse.Y != 0 {
		t.Errorf("x, y = %d, %d, want 0, 0", mouse.X, mouse.Y)
	}
	if math.Abs(mouse.PointerX-0.2) > 1e-9 {
		t.Errorf("PointerX = %v, want 0.2", mouse.PointerX)
	}
	if math.Abs(mouse.PointerY-2.0/30.0) > 1e-9 {
		t.Errorf("PointerY = %v, want 0.0666...", mouse.PointerY)
	}
	events = mustFeed(t, parser, "\x1b[<65;18;25M")
	name, mouse = mouseEventOf(t, events[0])
	if name != "MouseScrollDown" {
		t.Errorf("event = %s, want MouseScrollDown", name)
	}
	if math.Abs(mouse.PointerX-0.85) > 1e-9 || math.Abs(mouse.PointerY-0.8) > 1e-9 {
		t.Errorf("pointer = (%v, %v), want (0.85, 0.8)", mouse.PointerX, mouse.PointerY)
	}
	mustFeedEOF(t, parser)
}

func TestMouseDeltaAccumulation(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[<0;50;25M")
	_, mouse := mouseEventOf(t, events[0])
	if mouse.DeltaX != 49 || mouse.DeltaY != 24 {
		t.Errorf("first delta = (%d, %d), want (49, 24)", mouse.DeltaX, mouse.DeltaY)
	}
	if parser.LastX != 49 || parser.LastY != 24 {
		t.Errorf("LastX, LastY = %v, %v, want 49, 24", parser.LastX, parser.LastY)
	}
	events = mustFeed(t, parser, "\x1b[<0;52;26M")
	_, mouse = mouseEventOf(t, events[0])
	if mouse.DeltaX != 2 || mouse.DeltaY != 1 {
		t.Errorf("second delta = (%d, %d), want (2, 1)", mouse.DeltaX, mouse.DeltaY)
	}
	events = mustFeed(t, parser, "\x1b[<0;1;1M")
	_, mouse = mouseEventOf(t, events[0])
	if mouse.DeltaX != -51 || mouse.DeltaY != -25 {
		t.Errorf("third delta = (%d, %d), want (-51, -25)", mouse.DeltaX, mouse.DeltaY)
	}
	mustFeedEOF(t, parser)
}

func TestMouseNegativeCoordinatesIgnored(t *testing.T) {
	parser := newTestParser()
	if events := mustFeed(t, parser, "\x1b[<0;0;0M"); len(events) != 0 {
		t.Errorf("got %d events, want 0", len(events))
	}
	if events := mustFeed(t, parser, "\x1b[<0;-5;3M"); len(events) != 0 {
		t.Errorf("got %d events, want 0", len(events))
	}
}

func TestParseMouseCodeDirect(t *testing.T) {
	parser := newTestParser()
	event := parser.ParseMouseCode("\x1b[<0;50;25M")
	if event == nil {
		t.Fatalf("ParseMouseCode returned nil")
	}
	name, mouse := mouseEventOf(t, event)
	// Python's button index is (buttons+1)&3, so button 0 reports index 1.
	if name != "MouseDown" || mouse.X != 49 || mouse.Y != 24 || mouse.Button != 1 {
		t.Errorf("event = %s %#v", name, mouse)
	}
	if got := parser.ParseMouseCode("garbage"); got != nil {
		t.Errorf("ParseMouseCode(garbage) = %#v, want nil", got)
	}
	if got := parser.ParseMouseCode(""); got != nil {
		t.Errorf("ParseMouseCode(\"\") = %#v, want nil", got)
	}
	if got := parser.ParseMouseCode("\x1b[<0;50;25"); got != nil {
		t.Errorf("ParseMouseCode(incomplete) = %#v, want nil", got)
	}
	// With pixel scaling enabled, coordinates are scaled.
	parser.MousePixels = true
	parser.TerminalSize = &txgeom.Size{Width: 20, Height: 10}
	parser.TerminalPixelSize = &txgeom.Size{Width: 300, Height: 200}
	event = parser.ParseMouseCode("\x1b[<0;11;6M")
	if event == nil {
		t.Fatalf("ParseMouseCode returned nil")
	}
	_, mouse = mouseEventOf(t, event)
	if math.Abs(mouse.PointerX-10.0/15.0) > 1e-9 || math.Abs(mouse.PointerY-5.0/20.0) > 1e-9 {
		t.Errorf("scaled pointer = (%v, %v)", mouse.PointerX, mouse.PointerY)
	}
}

func TestCursorPosition(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[10;20R")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	position, ok := events[0].(*CursorPosition)
	if !ok {
		t.Fatalf("event = %T, want *CursorPosition", events[0])
	}
	if position.X != 19 || position.Y != 9 {
		t.Errorf("CursorPosition = (%d, %d), want (19, 9)", position.X, position.Y)
	}
	events = mustFeed(t, parser, "\x1b[1;1R")
	position = events[0].(*CursorPosition)
	if position.X != 0 || position.Y != 0 {
		t.Errorf("CursorPosition = (%d, %d), want (0, 0)", position.X, position.Y)
	}
	mustFeedEOF(t, parser)
}

func TestFocusEvents(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[I")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if _, ok := events[0].(*AppFocus); !ok {
		t.Errorf("event = %T, want *AppFocus", events[0])
	}
	events = mustFeed(t, parser, "\x1b[O")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if _, ok := events[0].(*AppBlur); !ok {
		t.Errorf("event = %T, want *AppBlur", events[0])
	}
	mustFeedEOF(t, parser)
}

func TestIgnoreSequencesWithKittyDisabled(t *testing.T) {
	original := xtermDisableKittyKey
	xtermDisableKittyKey = true
	defer func() { xtermDisableKittyKey = original }()

	for _, sequence := range []string{"\x1b[E", "\x1b[G", "\x1b[3;13~", "\x1b[1;13H", "\x1b[1;13F", "\x1b[5;13~", "\x1b[6;13~", "\x1b[49;13u", "\x1b[92;13u", "\x1b[46;13u"} {
		parser := newTestParser()
		events := feedAndFlush(t, parser, sequence)
		if len(events) != 0 {
			t.Errorf("%q: got %v, want no events", sequence, eventKeys(t, events))
		}
	}
	xtermDisableKittyKey = original
	// With the Kitty protocol enabled, most of these sequences are parsed as
	// extended keys instead (the Kitty grammar matches them first).
	parser := newTestParser()
	events := feedAndFlush(t, parser, "\x1b[E")
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"kp_begin"}) {
		t.Errorf("kitty enabled \\x1b[E: keys = %v, want [kp_begin]", got)
	}
	events = feedAndFlush(t, newTestParser(), "\x1b[G")
	if len(events) != 0 {
		t.Errorf("kitty enabled \\x1b[G: got %v, want no events", eventKeys(t, events))
	}
}

// -----------------------------------------------------------------------------
// ANSI sequence tests
// -----------------------------------------------------------------------------

func TestANSIKeySequences(t *testing.T) {
	tests := []struct {
		sequence  string
		key       string
		character string // "<nil>" means None
	}{
		{"\x1b[A", "up", "<nil>"},
		{"\x1b[B", "down", "<nil>"},
		{"\x1b[C", "right", "<nil>"},
		{"\x1b[D", "left", "<nil>"},
		{"\x1b[H", "home", "<nil>"},
		{"\x1b[F", "end", "<nil>"},
		{"\x1bOA", "up", "<nil>"},
		{"\x1bOB", "down", "<nil>"},
		{"\x1bOC", "right", "<nil>"},
		{"\x1bOD", "left", "<nil>"},
		{"\x1bOH", "home", "<nil>"},
		{"\x1bOF", "end", "<nil>"},
		{"\x1b[1~", "home", "<nil>"},
		{"\x1b[2~", "insert", "<nil>"},
		{"\x1b[3~", "delete", "<nil>"},
		{"\x1b[4~", "end", "<nil>"},
		{"\x1b[5~", "pageup", "<nil>"},
		{"\x1b[6~", "pagedown", "<nil>"},
		{"\x1b[7~", "home", "<nil>"},
		{"\x1b[8~", "end", "<nil>"},
		{"\x1b[Z", "shift+tab", "<nil>"},
		{"\x1b\x09", "shift+tab", "<nil>"},
		{"\x1b[~", "home", "<nil>"},
		{"\x1bOP", "f1", "<nil>"},
		{"\x1bOQ", "f2", "<nil>"},
		{"\x1bOR", "f3", "<nil>"},
		{"\x1bOS", "f4", "<nil>"},
		{"\x1b[[A", "f1", "<nil>"},
		{"\x1b[[E", "f5", "<nil>"},
		{"\x1b[11~", "f1", "<nil>"},
		{"\x1b[15~", "f5", "<nil>"},
		{"\x1b[17~", "f6", "<nil>"},
		{"\x1b[21~", "f10", "<nil>"},
		{"\x1b[24~", "f12", "<nil>"},
		{"\x1b[25~", "\x19", "\x19"},
		{"\x1b[34~", "quotation_mark", "<nil>"},
		{"\x1b[1;2P", "shift+f1", "<nil>"},
		{"\x1b[15;2~", "shift+f5", "<nil>"},
		{"\x1b[24;2~", "shift+f12", "<nil>"},
		{"\x1b[23$", "f23", "<nil>"},
		{"\x1b[24$", "f24", "<nil>"},
		{"\x1b[1;5P", "ctrl+f1", "<nil>"},
		{"\x1b[15;5~", "ctrl+f5", "<nil>"},
		{"\x1b[24;5~", "ctrl+f12", "<nil>"},
		{"\x1b[1;6P", "ctrl+shift+f1", "<nil>"},
		{"\x1b[24;6~", "ctrl+shift+f12", "<nil>"},
		{"\x1b[11^", "ctrl+f1", "<nil>"},
		{"\x1b[24^", "ctrl+f12", "<nil>"},
		{"\x1b[25^", "ctrl+f13", "<nil>"},
		{"\x1b[34^", "ctrl+f20", "<nil>"},
		{"\x1b[23@", "ctrl+f21", "<nil>"},
		{"\x1b[24@", "ctrl+f22", "<nil>"},
		{"\x1b[62~", "greater_than_sign", "<nil>"},
		{"\x1b[63~", "question_mark", "<nil>"},
		{"\x1b[3;2~", "shift+delete", "<nil>"},
		{"\x1b[3$", "shift+delete", "<nil>"},
		{"\x1b[5;2~", "shift+pageup", "<nil>"},
		{"\x1b[6;2~", "shift+pagedown", "<nil>"},
		{"\x1b[3;5~", "ctrl+delete", "<nil>"},
		{"\x1b[3^", "ctrl+delete", "<nil>"},
		{"\x1b[5;5~", "ctrl+pageup", "<nil>"},
		{"\x1b[6;5~", "ctrl+pagedown", "<nil>"},
		{"\x1b[3;6~", "ctrl+shift+delete", "<nil>"},
		{"\x1b[5;6~", "ctrl+shift+pageup", "<nil>"},
		{"\x1b[6;6~", "ctrl+shift+pagedown", "<nil>"},
		{"\x1b[1;2A", "shift+up", "<nil>"},
		{"\x1b[1;2B", "shift+down", "<nil>"},
		{"\x1b[1;2C", "shift+right", "<nil>"},
		{"\x1b[1;2D", "shift+left", "<nil>"},
		{"\x1b[1;2F", "shift+end", "<nil>"},
		{"\x1b[1;2H", "shift+home", "<nil>"},
		{"\x1b[a", "shift+up", "<nil>"},
		{"\x1b[b", "shift+down", "<nil>"},
		{"\x1b[c", "shift+right", "<nil>"},
		{"\x1b[d", "shift+left", "<nil>"},
		{"\x1b[7$", "shift+home", "<nil>"},
		{"\x1b[8$", "shift+end", "<nil>"},
		{"\x1b[1;5A", "ctrl+up", "<nil>"},
		{"\x1b[1;5B", "ctrl+down", "<nil>"},
		{"\x1b[1;5C", "ctrl+right", "<nil>"},
		{"\x1b[1;5D", "ctrl+left", "<nil>"},
		{"\x1bf", "ctrl+right", "<nil>"},
		{"\x1bb", "ctrl+left", "<nil>"},
		{"\x1b[1;5F", "ctrl+end", "<nil>"},
		{"\x1b[1;5H", "ctrl+home", "<nil>"},
		{"\x1b[7^", "ctrl+end", "<nil>"},
		{"\x1b[8^", "ctrl+home", "<nil>"},
		{"\x1b[1;6A", "ctrl+shift+up", "<nil>"},
		{"\x1b[1;6B", "ctrl+shift+down", "<nil>"},
		{"\x1b[1;6C", "ctrl+shift+right", "<nil>"},
		{"\x1b[1;6D", "ctrl+shift+left", "<nil>"},
		{"\x1b[1;6F", "ctrl+shift+end", "<nil>"},
		{"\x1b[1;6H", "ctrl+shift+home", "<nil>"},
		{"\x1b[1;5p", "ctrl+0", "<nil>"},
		{"\x1b[1;5q", "ctrl+1", "<nil>"},
		{"\x1b[1;5y", "ctrl+9", "<nil>"},
		{"\x1b[1;6p", "ctrl+shift+0", "<nil>"},
		{"\x1b[1;6q", "ctrl+shift+1", "<nil>"},
		{"\x1b[1;6y", "ctrl+shift+9", "<nil>"},
		{"\x1bOj", "asterisk", "*"},
		{"\x1bOk", "plus", "+"},
		{"\x1bOm", "minus", "-"},
		{"\x1bOn", "full_stop", "."},
		{"\x1bOo", "slash", "/"},
		{"\x1bOp", "0", "0"},
		{"\x1bOq", "1", "1"},
		{"\x1bOr", "2", "2"},
		{"\x1bOs", "3", "3"},
		{"\x1bOt", "4", "4"},
		{"\x1bOu", "5", "5"},
		{"\x1bOv", "6", "6"},
		{"\x1bOw", "7", "7"},
		{"\x1bOx", "8", "8"},
		{"\x1bOy", "9", "9"},
		{"\x1bOM", "enter", "<nil>"},
		{"\x1b§", "section_sign", "§"},
		{"\x1b1", "inverted_exclamation_mark", "¡"},
		{"\x1b2", "trade_mark_sign", "™"},
		{"\x1b3", "pound_sign", "£"},
		{"\x1b4", "cent_sign", "¢"},
		{"\x1b5", "infinity", "∞"},
		{"\x1b6", "section_sign", "§"},
		{"\x1b7", "pilcrow_sign", "¶"},
		{"\x1b8", "bullet", "•"},
		{"\x1b9", "ª", "ª"},
		{"\x1b0", "º", "º"},
		{"\x1b-", "en_dash", "–"},
		{"\x1b=", "not_equal_to", "≠"},
		{"\t", "tab", "\t"},
		{"\r", "enter", "\r"},
		{" ", "space", " "},
		{"\x00", "ctrl+@", "\x00"},
		{"\x01", "ctrl+a", "\x01"},
		{"\x03", "ctrl+c", "\x03"},
		{"\x08", "backspace", "\x08"},
		{"\x0a", "ctrl+j", "\x0a"},
		{"\x1b\x7f", "ctrl+w", "<nil>"},
		{"\x7f", "backspace", "\x7f"},
		{"\u009b", "shift+escape", "\u009b"},
		{"\x1c", "ctrl+backslash", "\x1c"},
		{"\x1d", "ctrl+right_square_bracket", "\x1d"},
		{"\x1e", "ctrl+circumflex_accent", "\x1e"},
		{"\x1f", "ctrl+underscore", "\x1f"},
		{"a", "a", "a"},
		{"B", "B", "B"},
		{"1", "1", "1"},
		{"?", "question_mark", "?"},
		{"/", "slash", "/"},
		{"*", "asterisk", "*"},
		{"+", "plus", "+"},
		{"-", "minus", "-"},
		{".", "full_stop", "."},
		{"~", "tilde", "~"},
		{"é", "é", "é"},
		{"中", "中", "中"},
		{"💩", "pile_of_poo", "💩"},
		{"£", "pound_sign", "£"},
		{"\x1b[97;;97u", "a", "a"},
		{"\x1b[97;2;65u", "A", "A"},
		{"\x1b[97;3u", "alt+a", "<nil>"},
		{"\x1b[97;4u", "alt+shift+a", "<nil>"},
		{"\x1b[120;7u", "alt+ctrl+x", "<nil>"},
		{"\x1b[57443;3u", "left_alt", "<nil>"},
		{"\x1b[127;3u", "alt+backspace", "<nil>"},
		{"\x1b[27u", "escape", "<nil>"},
		{"\x1b[32;;32u", "space", " "},
		{"\x1b[32;2;32u", "shift+space", " "},
		{"\x1b[13u", "enter", "\r"},
		{"\x1b[9u", "tab", "\t"},
		{"\x1b[57399u", "0", "0"},
		{"\x1b[57419u", "up", "<nil>"},
		{"\x1b[E", "kp_begin", "<nil>"},
		{"\x1b[G", "", ""}, // ignored: no event
		{"\x1b[3;13~", "ctrl+super+delete", "<nil>"},
		{"\x1b[49;13u", "ctrl+super+1", "<nil>"},
		{"\x1b[92;13u", "ctrl+super+backslash", "<nil>"},
		{"\x1b[167;5u", "ctrl+section_sign", "<nil>"},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if test.key == "" {
			if len(events) != 0 {
				t.Errorf("%q: got %v, want no events", test.sequence, eventKeys(t, events))
			}
			continue
		}
		if len(events) == 0 {
			t.Errorf("%q: no events", test.sequence)
			continue
		}
		key := keyOf(t, events[0])
		if key.Key != test.key {
			t.Errorf("%q: Key = %q, want %q", test.sequence, key.Key, test.key)
		}
		if got := characterOf(key); got != test.character {
			t.Errorf("%q: Character = %q, want %q", test.sequence, got, test.character)
		}
	}
}

// TestANSIKeySequencesWithKittyDisabled verifies that when the Kitty keyboard
// protocol is disabled, every ANSI_SEQUENCES_KEYS entry is handled as declared
// by the table.
func TestANSIKeySequencesWithKittyDisabled(t *testing.T) {
	original := xtermDisableKittyKey
	xtermDisableKittyKey = true
	defer func() { xtermDisableKittyKey = original }()

	for sequence, entry := range txansi.ANSISequencesKeys {
		parser := newTestParser()
		events := feedAndFlush(t, parser, sequence)
		if match := reCursorPosition.FindStringSubmatch(sequence); match != nil {
			// Cursor position reports are checked before the key table.
			if len(events) != 1 {
				t.Errorf("%q: got %d events, want 1 CursorPosition", sequence, len(events))
				continue
			}
			position, ok := events[0].(*CursorPosition)
			row, _ := strconv.Atoi(match[1])
			column, _ := strconv.Atoi(match[2])
			if !ok || position.X != column-1 || position.Y != row-1 {
				t.Errorf("%q: event = %#v, want CursorPosition(%d, %d)", sequence, events[0], column-1, row-1)
			}
			continue
		}
		if sequence == "\x1b\x1b" {
			// ESC ESC is split by the state machine (the second ESC flushes
			// the first), producing two Escape key events.
			if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"escape", "escape"}) {
				t.Errorf("%q: keys = %v, want [escape escape]", sequence, got)
			}
			continue
		}
		switch entry.Kind {
		case txansi.ANSISequenceKindIgnore:
			if len(events) != 0 {
				t.Errorf("%q: got %v, want no events", sequence, eventKeys(t, events))
			}
		case txansi.ANSISequenceKindKeys:
			keys := keysOf(t, events)
			if len(keys) != len(entry.Keys) {
				t.Errorf("%q: got %d key events, want %d", sequence, len(keys), len(entry.Keys))
				continue
			}
			for index, key := range keys {
				if key.Key != string(entry.Keys[index]) {
					t.Errorf("%q: key[%d] = %q, want %q", sequence, index, key.Key, entry.Keys[index])
				}
				wantCharacter := "<nil>"
				if utf8.RuneCountInString(sequence) == 1 {
					wantCharacter = sequence
				}
				if got := characterOf(key); got != wantCharacter {
					t.Errorf("%q: key[%d].Character = %q, want %q", sequence, index, got, wantCharacter)
				}
			}
		case txansi.ANSISequenceKindText:
			keys := keysOf(t, events)
			if len(keys) != 1 {
				t.Errorf("%q: got %d events, want 1", sequence, len(keys))
				continue
			}
			if got := characterOf(keys[0]); got != entry.Text {
				t.Errorf("%q: character = %q, want %q", sequence, got, entry.Text)
			}
		}
	}
}

func TestDisableKittyKeySpotChecks(t *testing.T) {
	original := xtermDisableKittyKey
	xtermDisableKittyKey = true
	defer func() { xtermDisableKittyKey = original }()

	tests := []struct {
		sequence string
		keys     []string
	}{
		{"\x1b[1;2P", []string{"f13"}},
		{"\x1b[1;5P", []string{"ctrl+f1"}},
		{"\x1b[5A", []string{"ctrl+up"}},
		{"\x1b[1~", []string{"home"}},
		{"\x1b[~", []string{"shift+tab"}},
		{"\x1b[25~", []string{"f13"}},
		{"\x1b[62~", []string{"<scroll-up>"}},
		{"\x1b[63~", []string{"<scroll-down>"}},
		{"\x1b[2;3~", []string{"escape", "insert"}},
		{"\x1b[5;3~", []string{"escape", "pageup"}},
		{"\x1b[2;7~", []string{"escape", "ctrl+insert"}},
		{"\x1b[5;7~", []string{"escape", "ctrl+pagedown"}},
		{"\x1b[1;5A", []string{"ctrl+up"}},
		{"\x1bf", []string{"ctrl+right"}},
		{"\x1bOj", []string{"asterisk"}},
		{"\x1b§", []string{"section_sign"}},
		{"\x1b[167;5u", []string{"0"}},
		{"\x1b[24$", []string{"f24"}},
		{"\x1b[11^", []string{"ctrl+f1"}},
		{"\x1b[23@", []string{"ctrl+f21"}},
		{"\x1b[[A", []string{"f1"}},
		{"\x1b[Z", []string{"shift+tab"}},
		{"\x1b[3;3~", []string{"escape", "delete"}},
		{"\x1b[5;4~", []string{"escape", "shift+pageup"}},
		{"\x1b[2;8~", []string{"escape", "ctrl+shift+insert"}},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if got := eventKeys(t, events); !reflect.DeepEqual(got, test.keys) {
			t.Errorf("%q: keys = %v, want %v", test.sequence, got, test.keys)
		}
	}
}

func TestCursorPositionShadowsKeyTable(t *testing.T) {
	// With the Kitty protocol disabled the ANSI table maps "\x1b[1;2R" to
	// F15, but cursor position reports are matched first.
	original := xtermDisableKittyKey
	xtermDisableKittyKey = true
	defer func() { xtermDisableKittyKey = original }()
	tests := []struct {
		sequence string
		x, y     int
	}{
		{"\x1b[1;2R", 1, 0},
		{"\x1b[1;5R", 4, 0},
		{"\x1b[1;6R", 5, 0},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if len(events) != 1 {
			t.Fatalf("%q: got %d events, want 1", test.sequence, len(events))
		}
		position, ok := events[0].(*CursorPosition)
		if !ok || position.X != test.x || position.Y != test.y {
			t.Errorf("%q: event = %#v, want CursorPosition(%d, %d)", test.sequence, events[0], test.x, test.y)
		}
	}
}

// -----------------------------------------------------------------------------
// Escape timeout (Tick)
// -----------------------------------------------------------------------------

// newClockParser returns a parser with a controllable clock.
func newClockParser() (*XTermParser, *time.Time) {
	now := time.Unix(1700000000, 0)
	parser := newTestParser()
	parser.now = func() time.Time { return now }
	return parser, &now
}

func TestEscapeTimeout(t *testing.T) {
	parser, now := newClockParser()
	if events := mustFeed(t, parser, "\x1b"); len(events) != 0 {
		t.Fatalf("feed: got %d events, want 0", len(events))
	}
	// Tick before the deadline does nothing.
	if events := parser.Tick(); len(events) != 0 {
		t.Errorf("early tick: got %d events, want 0", len(events))
	}
	*now = now.Add(parser.escapeDelay())
	events := parser.Tick()
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"escape"}) {
		t.Errorf("tick keys = %v, want [escape]", got)
	}
	if characterOf(keyOf(t, events[0])) != "\x1b" {
		t.Errorf("escape character = %q", characterOf(keyOf(t, events[0])))
	}
	// A second tick does nothing.
	if events := parser.Tick(); len(events) != 0 {
		t.Errorf("second tick: got %d events, want 0", len(events))
	}
	// Feeding after the timeout reports keys normally.
	if got := eventKeys(t, mustFeed(t, parser, "a")); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("after timeout keys = %v, want [a]", got)
	}
	mustFeedEOF(t, parser)
}

func TestEscapeTimeoutReissue(t *testing.T) {
	tests := []struct {
		sequence string
		feedKeys []string
		tickKeys []string
	}{
		{"\x1b[", nil, []string{"left_square_bracket"}},
		{"\x1bO", nil, []string{"alt+shift+o"}},
		{"\x1b[1;2", nil, []string{"left_square_bracket", "1", "semicolon", "2"}},
		{"\x1b\x1b", []string{"escape"}, []string{"escape"}},
		{"\x1b[200~abc\x1b", nil, []string{"escape"}},
	}
	for _, test := range tests {
		parser, now := newClockParser()
		if got := eventKeys(t, mustFeed(t, parser, test.sequence)); !reflect.DeepEqual(got, test.feedKeys) {
			t.Errorf("%q: feed keys = %v, want %v", test.sequence, got, test.feedKeys)
		}
		*now = now.Add(parser.escapeDelay())
		if got := eventKeys(t, parser.Tick()); !reflect.DeepEqual(got, test.tickKeys) {
			t.Errorf("%q: tick keys = %v, want %v", test.sequence, got, test.tickKeys)
		}
		mustFeedEOF(t, parser)
	}
}

func TestTickResetsDeadlineWhenFeeding(t *testing.T) {
	parser, now := newClockParser()
	mustFeed(t, parser, "\x1b")
	// Advance most of the delay and feed another character: the deadline is
	// pushed back by the full delay again.
	*now = now.Add(parser.escapeDelay() - time.Millisecond)
	mustFeed(t, parser, "[")
	*now = now.Add(parser.escapeDelay() - time.Millisecond)
	if events := parser.Tick(); len(events) != 0 {
		t.Errorf("premature tick produced %v", eventKeys(t, events))
	}
	*now = now.Add(time.Millisecond)
	events := parser.Tick()
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"left_square_bracket"}) {
		t.Errorf("tick keys = %v, want [left_square_bracket]", got)
	}
	mustFeedEOF(t, parser)
}

func TestTickWithNoPendingTimeout(t *testing.T) {
	parser := newTestParser()
	if events := parser.Tick(); len(events) != 0 {
		t.Errorf("tick on fresh parser produced %d events", len(events))
	}
	mustFeed(t, parser, "a")
	if events := parser.Tick(); len(events) != 0 {
		t.Errorf("tick after key produced %d events", len(events))
	}
}

func TestEscapeDelayDefault(t *testing.T) {
	parser := newTestParser()
	if parser.EscapeDelay != xtermEscapeDelay {
		t.Errorf("EscapeDelay = %v, want %v", parser.EscapeDelay, xtermEscapeDelay)
	}
	if xtermEscapeDelay != 100*time.Millisecond {
		t.Errorf("xtermEscapeDelay = %v, want 100ms", xtermEscapeDelay)
	}
	// A zero-value parser falls back to the default delay.
	var zero XTermParser
	if got := zero.escapeDelay(); got != xtermEscapeDelay {
		t.Errorf("zero parser escapeDelay = %v, want %v", got, xtermEscapeDelay)
	}
	zero.EscapeDelay = time.Second
	if got := zero.escapeDelay(); got != time.Second {
		t.Errorf("explicit EscapeDelay = %v, want 1s", got)
	}
}

// -----------------------------------------------------------------------------
// EOF and lifecycle
// -----------------------------------------------------------------------------

func TestFeedAfterEOF(t *testing.T) {
	parser := newTestParser()
	if parser.IsEOF() {
		t.Errorf("IsEOF should be false before EOF")
	}
	mustFeed(t, parser, "a")
	mustFeedEOF(t, parser)
	if !parser.IsEOF() {
		t.Errorf("IsEOF should be true after EOF")
	}
	if _, err := parser.Feed("x"); !errors.Is(err, ErrFeedAfterEOF) {
		t.Errorf("Feed after EOF error = %v, want ErrFeedAfterEOF", err)
	}
	if _, err := parser.Feed(""); !errors.Is(err, ErrFeedAfterEOF) {
		t.Errorf("second EOF error = %v, want ErrFeedAfterEOF", err)
	}
	if events := parser.Tick(); len(events) != 0 {
		t.Errorf("Tick after EOF = %v", events)
	}
}

func TestIncompleteBracketedPasteDiscardedAtEOF(t *testing.T) {
	parser := newTestParser()
	if events := mustFeed(t, parser, "\x1b[200~abc"); len(events) != 0 {
		t.Errorf("feed produced %v, want none", events)
	}
	if events := mustFeedEOF(t, parser); len(events) != 0 {
		t.Errorf("EOF produced %v, want none", events)
	}
}

func TestBracketedPasteEdgeCases(t *testing.T) {
	tests := []struct {
		sequence string
		// keys are the Key events emitted before/after the paste.
		keys  []string
		paste string
	}{
		{"\x1b[200~a\x00b\x1b[201~", nil, "ab"},
		{"\x1b[200~\x1b[201~\x1b[201~", nil, ""},
		{"\x1b[200~a\x1bb\x1b[201~", []string{"circumflex_accent", "b"}, "a"},
		{"\x1b[200~a\x1b\x1bb\x1b[201~", []string{"escape", "circumflex_accent", "b"}, "a"},
		{"\x1b[200~a\x1b[8~b\x1b[201~", []string{"circumflex_accent", "left_square_bracket", "8", "tilde", "b"}, "a"},
		{"\x1b[200~a\x1b[200~b\x1b[201~", nil, "a\x1bb"},
		{"\x1b[200~a\x1bIb\x1b[201~", []string{"circumflex_accent", "I", "b"}, "a"},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		var keys []string
		var paste *Paste
		for _, event := range events {
			switch e := event.(type) {
			case *Key:
				keys = append(keys, e.Key)
			case *Paste:
				if paste != nil {
					t.Errorf("%q: multiple Paste events", test.sequence)
				}
				paste = e
			default:
				t.Errorf("%q: unexpected event %T", test.sequence, event)
			}
		}
		if !reflect.DeepEqual(keys, test.keys) {
			t.Errorf("%q: keys = %v, want %v", test.sequence, keys, test.keys)
		}
		if paste == nil {
			t.Errorf("%q: no Paste event", test.sequence)
		} else if paste.Text != test.paste {
			t.Errorf("%q: Paste.Text = %q, want %q", test.sequence, paste.Text, test.paste)
		}
	}
}

func TestPasteAcrossChunks(t *testing.T) {
	parser := newTestParser()
	events := make([]TerminalEvent, 0, 1)
	for _, chunk := range []string{"\x1b[200", "~hello ", "world\x1b[", "201~"} {
		events = append(events, mustFeed(t, parser, chunk)...)
	}
	events = append(events, mustFeedEOF(t, parser)...)
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if paste, ok := events[0].(*Paste); !ok || paste.Text != "hello world" {
		t.Errorf("events = %#v, want Paste(hello world)", events)
	}
}

// -----------------------------------------------------------------------------
// Sequences spanning multiple Feed calls, unicode, misc
// -----------------------------------------------------------------------------

func TestSequenceSplitAcrossFeeds(t *testing.T) {
	parser := newTestParser()
	if events := mustFeed(t, parser, "\x1b"); len(events) != 0 {
		t.Fatalf("first feed produced %v", events)
	}
	if events := mustFeed(t, parser, "["); len(events) != 0 {
		t.Fatalf("second feed produced %v", events)
	}
	events := mustFeed(t, parser, "A")
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"up"}) {
		t.Errorf("keys = %v, want [up]", got)
	}
	mustFeedEOF(t, parser)
}

func TestUnicodeInput(t *testing.T) {
	tests := []struct {
		input string
		keys  []string
	}{
		{"中文", []string{"中", "文"}},
		{"é", []string{"é"}},
		{"💩", []string{"pile_of_poo"}},
		{"a中b", []string{"a", "中", "b"}},
		{"£§¡", []string{"pound_sign", "section_sign", "inverted_exclamation_mark"}},
		{"\x1b中", []string{"alt+中"}},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.input)
		if got := eventKeys(t, events); !reflect.DeepEqual(got, test.keys) {
			t.Errorf("%q: keys = %v, want %v", test.input, got, test.keys)
		}
	}
}

func TestAltModifierOnPrintableKeys(t *testing.T) {
	tests := []struct {
		sequence  string
		key       string
		character string
	}{
		{"\x1ba", "alt+a", "a"},
		{"\x1bA", "alt+shift+a", "A"},
		{"\x1b1", "inverted_exclamation_mark", "¡"},
		{"\x1b§", "section_sign", "§"},
		{"\x1b[", "left_square_bracket", "["},
		{"\x1bO", "alt+shift+o", "O"},
		{"\x1b\\", "backslash", "\\"},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if len(events) == 0 {
			t.Errorf("%q: no events", test.sequence)
			continue
		}
		key := keyOf(t, events[0])
		if key.Key != test.key || characterOf(key) != test.character {
			t.Errorf("%q: = (%q, %q), want (%q, %q)", test.sequence, key.Key, characterOf(key), test.key, test.character)
		}
	}
}

func TestExtendedKeyCacheReuse(t *testing.T) {
	parser := newTestParser()
	first := mustFeed(t, parser, "\x1b[97;5u")
	// Feed the same sequence again on the same parser (hits the cache).
	parser2 := parser
	second := mustFeed(t, parser2, "\x1b[97;5u")
	if got := eventKeys(t, first); !reflect.DeepEqual(got, []string{"ctrl+a"}) {
		t.Errorf("first = %v", got)
	}
	if got := eventKeys(t, second); !reflect.DeepEqual(got, []string{"ctrl+a"}) {
		t.Errorf("second = %v", got)
	}
	// Mutating the returned event must not corrupt the cached result.
	keyOf(t, second[0]).Key = "mutated"
	third := mustFeed(t, parser2, "\x1b[97;5u")
	if got := eventKeys(t, third); !reflect.DeepEqual(got, []string{"ctrl+a"}) {
		t.Errorf("third = %v, want [ctrl+a]", got)
	}
	mustFeedEOF(t, parser)
}

func TestExtremelyLongSequenceIsReissued(t *testing.T) {
	parser := newTestParser()
	sequence := "\x1b[" + strings.Repeat("1", 40)
	events := feedAndFlush(t, parser, sequence)
	keys := keysOf(t, events)
	if len(keys) != utf8.RuneCountInString(sequence) {
		t.Fatalf("got %d keys, want %d", len(keys), utf8.RuneCountInString(sequence))
	}
	if keys[0].Key != "circumflex_accent" {
		t.Errorf("keys[0] = %q, want circumflex_accent", keys[0].Key)
	}
}

func TestNestedEscapeSequences(t *testing.T) {
	tests := []struct {
		sequence string
		keys     []string
	}{
		{"\x1b\x1b\x1b", []string{"escape", "escape", "escape"}},
		{"\x1b\x1bA", []string{"escape", "alt+shift+a"}},
		{"x\x1b\x1by", []string{"x", "escape", "alt+y"}},
		{"a\x1bAb", []string{"a", "alt+shift+a", "b"}},
	}
	for _, test := range tests {
		parser := newTestParser()
		events := feedAndFlush(t, parser, test.sequence)
		if got := eventKeys(t, events); !reflect.DeepEqual(got, test.keys) {
			t.Errorf("%q: keys = %v, want %v", test.sequence, got, test.keys)
		}
	}
}

func TestDebugLog(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	parser := NewXTermParser(true)
	if !parser.Debug {
		t.Fatalf("Debug should be true")
	}
	mustFeed(t, parser, "a")
	mustFeedEOF(t, parser)
	data, err := os.ReadFile(filepath.Join(dir, "keys.log"))
	if err != nil {
		t.Fatalf("reading keys.log: %v", err)
	}
	text := string(data)
	for _, want := range []string{"---", "FEED 'a'", "character='a'", "Key(key='a', character='a')"} {
		if !strings.Contains(text, want) {
			t.Errorf("keys.log does not contain %q:\n%s", want, text)
		}
	}
	// Debugging disabled writes no log file.
	dir2 := t.TempDir()
	t.Chdir(dir2)
	parser = newTestParser()
	mustFeed(t, parser, "b")
	mustFeedEOF(t, parser)
	if _, err := os.Stat(filepath.Join(dir2, "keys.log")); !os.IsNotExist(err) {
		t.Errorf("keys.log should not be created when Debug is false (err=%v)", err)
	}
}

func TestZeroValueParser(t *testing.T) {
	var parser XTermParser
	events := mustFeed(t, &parser, "a\x1b[A")
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"a", "up"}) {
		t.Errorf("keys = %v, want [a up]", got)
	}
	if events := mustFeedEOF(t, &parser); len(events) != 0 {
		t.Errorf("EOF events = %v", events)
	}
	if !parser.IsEOF() {
		t.Errorf("IsEOF should be true")
	}
}

func TestKeyEventHelpers(t *testing.T) {
	// NewKey normalizes a nil character for single-character keys.
	key := NewKey("a", nil)
	if key.Key != "a" || key.Character == nil || *key.Character != "a" {
		t.Errorf("NewKey(a, nil) = %#v", key)
	}
	key = NewKey("enter", nil)
	if key.Character != nil {
		t.Errorf("NewKey(enter, nil).Character = %q, want nil", *key.Character)
	}
	character := "x"
	key = NewKey("enter", &character)
	if key.Character == nil || *key.Character != "x" {
		t.Errorf("NewKey(enter, x) = %#v", key)
	}
	if !key.IsPrintable() {
		t.Errorf("IsPrintable should be true")
	}
	if NewKey("escape", nil).IsPrintable() {
		t.Errorf("escape should not be printable")
	}
	if (&Key{Key: "tab", Character: strPtr("\t")}).IsPrintable() {
		t.Errorf("tab should not be printable")
	}
	// Copy makes an independent copy.
	copied := key.Copy()
	if copied == key || copied.Key != key.Key || copied.Character == key.Character {
		t.Errorf("Copy did not make an independent copy")
	}
	*copied.Character = "y"
	if *key.Character != "x" {
		t.Errorf("mutating copy changed original")
	}
	nilChar := NewKey("enter", nil).Copy()
	if nilChar.Character != nil || nilChar.Key != "enter" {
		t.Errorf("Copy of key with nil character = %#v", nilChar)
	}
	if got := NewKey("tab", nil).Aliases(); !reflect.DeepEqual(got, []string{"tab", "ctrl+i"}) {
		t.Errorf("Aliases = %v", got)
	}
}

func TestInBandWindowResizeWithZeroWidthDoesNotPanic(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[48;10;0;300;400t")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if events := mustFeed(t, parser, "\x1b[<0;5;3M"); len(events) != 1 {
		t.Errorf("mouse after zero-width resize: got %d events, want 1", len(events))
	}
	mustFeedEOF(t, parser)
}

func TestTimeoutInsideBracketedPaste(t *testing.T) {
	parser, now := newClockParser()
	if events := mustFeed(t, parser, "\x1b[200~abc\x1b"); len(events) != 0 {
		t.Fatalf("feed produced %v, want none", events)
	}
	*now = now.Add(parser.escapeDelay())
	events := parser.Tick()
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"escape"}) {
		t.Errorf("tick keys = %v, want [escape]", got)
	}
	// The paste buffer is still active; finishing the paste emits it.
	events = feedAndFlush(t, parser, "def\x1b[201~")
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if paste, ok := events[0].(*Paste); !ok || paste.Text != "abc\x1bdef" {
		t.Errorf("events = %#v, want Paste(%q)", events, "abc\x1bdef")
	}
}

func TestSynchronizedOutputRoundTrip(t *testing.T) {
	parser := newTestParser()
	events := mustFeed(t, parser, "\x1b[?2026;1$y\x1b[?2048;1$y\x1b[?2048;2$y\x1b[?2048;3$y\x1b[?2048;4$y\x1b[?2048;0$y")
	if len(events) != 6 {
		t.Fatalf("got %d events, want 6", len(events))
	}
	if _, ok := events[0].(*TerminalSupportsSynchronizedOutput); !ok {
		t.Errorf("events[0] = %T", events[0])
	}
	want := []InBandWindowResize{
		{Supported: true, Enabled: true},
		{Supported: true, Enabled: false},
		{Supported: true, Enabled: true},
		{Supported: false, Enabled: false},
		{Supported: false, Enabled: false},
	}
	for index, w := range want {
		resize, ok := events[index+1].(*InBandWindowResize)
		if !ok {
			t.Fatalf("events[%d] = %T", index+1, events[index+1])
		}
		if resize.Supported != w.Supported || resize.Enabled != w.Enabled {
			t.Errorf("events[%d] = %+v, want %+v", index+1, *resize, w)
		}
	}
	mustFeedEOF(t, parser)
}

// unexpectedTerminalEvent is a TerminalEvent that XTermParser never emits; it
// exists to exercise the fallback branch of debugEventString and to verify the
// TerminalEvent interface is usable outside the parser.
type unexpectedTerminalEvent struct {
	Message
}

func TestTerminalEventInterface(t *testing.T) {
	events := []TerminalEvent{
		&Key{},
		&MouseEvent{},
		&MouseMove{},
		&MouseDown{},
		&MouseUp{},
		&MouseScrollDown{},
		&MouseScrollUp{},
		&MouseScrollRight{},
		&MouseScrollLeft{},
		&Paste{},
		&AppFocus{},
		&AppBlur{},
		&Resize{},
		&CursorPosition{},
		&TerminalSupportsSynchronizedOutput{},
		&InBandWindowResize{},
		&unexpectedTerminalEvent{},
	}
	for _, event := range events {
		if event.MessageBase() == nil {
			t.Errorf("event %T has nil MessageBase", event)
		}
	}
}

func TestDebugEventString(t *testing.T) {
	mouse := MouseEvent{X: 1, Y: 2, Button: 3}
	tests := []struct {
		event TerminalEvent
		want  string
	}{
		{NewKey("a", nil), "Key(key='a', character='a')"},
		{&Key{Key: "enter"}, "Key(key='enter', character=None)"},
		{&Paste{Text: "hi"}, "Paste(text='hi')"},
		{&MouseDown{MouseEvent: mouse}, "MouseDown(x=1, y=2, button=3)"},
		{&MouseUp{MouseEvent: mouse}, "MouseUp(x=1, y=2, button=3)"},
		{&MouseMove{MouseEvent: mouse}, "MouseMove(x=1, y=2, button=3)"},
		{&MouseScrollUp{MouseEvent: mouse}, "MouseScrollUp(x=1, y=2)"},
		{&MouseScrollDown{MouseEvent: mouse}, "MouseScrollDown(x=1, y=2)"},
		{&MouseScrollLeft{MouseEvent: mouse}, "MouseScrollLeft(x=1, y=2)"},
		{&MouseScrollRight{MouseEvent: mouse}, "MouseScrollRight(x=1, y=2)"},
		{&AppFocus{}, "AppFocus()"},
		{&AppBlur{}, "AppBlur()"},
		{&Resize{Size: txgeom.Size{Width: 80, Height: 24}}, "Resize(size=Size(width=80, height=24))"},
		{&CursorPosition{X: 4, Y: 5}, "CursorPosition(x=4, y=5)"},
		{&TerminalSupportsSynchronizedOutput{}, "TerminalSupportsSynchronizedOutput()"},
		{&InBandWindowResize{Supported: true, Enabled: false}, "InBandWindowResize(supported=true, enabled=false)"},
		{&unexpectedTerminalEvent{}, "*textual.unexpectedTerminalEvent"},
	}
	for _, test := range tests {
		if got := debugEventString(test.event); got != test.want {
			t.Errorf("debugEventString(%T) = %q, want %q", test.event, got, test.want)
		}
	}
}

func TestXTermEnvHelpers(t *testing.T) {
	const name = "TEXTUAL_GO_TEST_ENV_INT_UNSET"
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("Unsetenv: %v", err)
	}
	if got := xtermEnvInt(name, 7); got != 7 {
		t.Errorf("unset: got %d, want 7", got)
	}
	t.Setenv(name, "abc")
	if got := xtermEnvInt(name, 7); got != 7 {
		t.Errorf("invalid: got %d, want 7", got)
	}
	t.Setenv(name, "")
	if got := xtermEnvInt(name, 7); got != 7 {
		t.Errorf("empty: got %d, want 7", got)
	}
	t.Setenv(name, " 42 ")
	if got := xtermEnvInt(name, 7); got != 42 {
		t.Errorf("padded: got %d, want 42", got)
	}
	t.Setenv(name, "-5")
	if got := xtermEnvInt(name, 7); got != -5 {
		t.Errorf("negative: got %d, want -5", got)
	}

	delays := []struct {
		value string
		want  time.Duration
	}{
		{"250", 250 * time.Millisecond},
		{"1", time.Millisecond},
		{"0", time.Millisecond},
		{"-10", time.Millisecond},
		{"not-a-number", 100 * time.Millisecond},
		{"", 100 * time.Millisecond},
	}
	for _, test := range delays {
		t.Setenv("ESCDELAY", test.value)
		if got := xtermEnvEscapeDelay(); got != test.want {
			t.Errorf("ESCDELAY=%q: got %v, want %v", test.value, got, test.want)
		}
	}
}

func TestParserHelperFunctions(t *testing.T) {
	if isDecimalString("") || isDecimalString("1a") || isDecimalString("-1") || isDecimalString("1.0") {
		t.Errorf("isDecimalString accepted non-decimal input")
	}
	for _, s := range []string{"0", "123", "١٢٣", "１２"} {
		if !isDecimalString(s) {
			t.Errorf("isDecimalString(%q) = false, want true", s)
		}
	}

	if got := runeOrReplacement('a'); got != 'a' {
		t.Errorf("runeOrReplacement('a') = %q", got)
	}
	if got := runeOrReplacement(0x1F600); got != '😀' {
		t.Errorf("runeOrReplacement(0x1F600) = %U", got)
	}
	if got := runeOrReplacement(0xD800); got != rune(0xD800) {
		t.Errorf("runeOrReplacement(0xD800) = %U", got)
	}
	if got := runeOrReplacement(-1); got != utf8.RuneError {
		t.Errorf("runeOrReplacement(-1) = %U, want RuneError", got)
	}
	if got := runeOrReplacement(0x110000); got != utf8.RuneError {
		t.Errorf("runeOrReplacement(0x110000) = %U, want RuneError", got)
	}

	upperCases := []struct {
		in   string
		want bool
	}{
		{"A", true},
		{"É", true},
		{"a", false},
		{"1", false},
		{"AB", false},
		{"", false},
	}
	for _, test := range upperCases {
		if got := isUpperRuneString(test.in); got != test.want {
			t.Errorf("isUpperRuneString(%q) = %t, want %t", test.in, got, test.want)
		}
	}

	prefixCases := []struct {
		in   string
		want int
	}{
		{"12", 12},
		{"12:34", 12},
		{":34", 0},
		{"abc", 0},
		{"abc:1", 0},
		{"-3:5", -3},
		{"0", 0},
		{"", 0},
	}
	for _, test := range prefixCases {
		if got := parseIntColonPrefix(test.in); got != test.want {
			t.Errorf("parseIntColonPrefix(%q) = %d, want %d", test.in, got, test.want)
		}
	}

	if got := derefString(nil); got != "" {
		t.Errorf("derefString(nil) = %q, want empty", got)
	}
	if got := derefString(strPtr("abc")); got != "abc" {
		t.Errorf("derefString(abc) = %q", got)
	}

	reprCases := []struct {
		in   string
		want string
	}{
		{"abc", "'abc'"},
		{"it's", `"it's"`},
		{`a"b'c`, `'a"b\'c'`},
		{`a\b`, `'a\\b'`},
		{"a\nb\rc\td", `'a\nb\rc\td'`},
		{"\x00\x01\x1f\x7f", `'\x00\x01\x1f\x7f'`},
		{"é中", "'é中'"},
		{"\u0085", `'\x85'`},
		{"\u200b", `'\u200b'`},
		{"\U000e0001", `'\U000e0001'`},
	}
	for _, test := range reprCases {
		if got := pyRepr(test.in); got != test.want {
			t.Errorf("pyRepr(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestDebugLogOpenFailureIsIgnored(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// A directory named keys.log makes the log file impossible to open; the
	// parser must still work.
	if err := os.Mkdir("keys.log", 0o755); err != nil {
		t.Fatalf("mkdir keys.log: %v", err)
	}
	parser := NewXTermParser(true)
	events := mustFeed(t, parser, "a")
	if got := eventKeys(t, events); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("keys = %v, want [a]", got)
	}
	if events := mustFeedEOF(t, parser); len(events) != 0 {
		t.Errorf("EOF events = %v", events)
	}
}

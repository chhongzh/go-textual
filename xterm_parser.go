package textual

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	txansi "github.com/chhongzh/go-textualize/ansi"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// xterm_parser.go is a Go port of textual/_xterm_parser.py (together with the
// small tables from textual/_keyboard_protocol.py that the parser needs).
//
// XTermParser consumes the characters decoded from the terminal's input stream
// and turns them into events: key presses (including Kitty keyboard-protocol
// extended keys), SGR mouse events, bracketed paste, focus changes, cursor
// position reports, in-band window resize reports and terminal mode reports.
//
// The Python implementation is a generator coroutine suspended on `read1()`
// (with an optional escape-sequence timeout). This port implements the same
// state machine explicitly:
//
//   - Feed(data) feeds characters, returning the events they produced.
//   - Tick() fires the escape-sequence timeout once it has elapsed, returning
//     any events that produces (an Escape key press, or a re-issued sequence).
//   - Feed("") signals end of input and flushes any pending state.
//
// Callers should call Tick() regularly (e.g. every 10-100ms) so that a lone
// Escape key press is reported once ESCDELAY (default 100ms) has elapsed.

// When trying to determine whether the current sequence is a supported/valid
// escape sequence, at which length should we give up and consider our search
// to be unsuccessful?
const maxSequenceSearchThreshold = 32

// TerminalEvent is implemented by every event produced by XTermParser. All
// real event and message types in events.go implement MessageItem (and
// therefore TerminalEvent).
type TerminalEvent = MessageItem

// Sequences that are handled directly by the parser state machine.
const (
	// BracketedPasteStart is the sequence received when a bracketed paste event starts.
	BracketedPasteStart = "\x1b[200~"
	// BracketedPasteEnd is the sequence received when a bracketed paste event ends.
	BracketedPasteEnd = "\x1b[201~"
	// FocusIn is the sequence received when the terminal receives focus.
	FocusIn = "\x1b[I"
	// FocusOut is the sequence received when focus is lost from the terminal.
	FocusOut = "\x1b[O"
)

// SpecialSequences is the set of sequences handled directly by the parser.
var SpecialSequences = map[string]struct{}{
	BracketedPasteStart: {},
	BracketedPasteEnd:   {},
	FocusIn:             {},
	FocusOut:            {},
}

// Key names shared by the keyboard protocol tables and widget key handling.
const (
	keyNameEnter    = "enter"
	keyNameEscape   = "escape"
	keyNameDelete   = "delete"
	keyNameLeft     = "left"
	keyNameRight    = "right"
	keyNameDown     = "down"
	keyNamePageUp   = "pageup"
	keyNamePageDown = "pagedown"
	keyNameHome     = "home"
)

// xtermNoneLiteral is Python's None repr, used in debug output.
const xtermNoneLiteral = "None"

// SPECIAL_KEY_TO_CHARACTER gives explicit characters for keys, used in Kitty protocol parsing.
var specialKeyToCharacter = map[string]string{
	"backspace":  "\x7f",
	keyNameEnter: "\r",
	"tab":        "\t",
}

// MARK: keyboard-protocol.
var FunctionalKeys = map[string]string{
	"27u":    keyNameEscape,
	"13u":    keyNameEnter,
	"9u":     "tab",
	"127u":   "backspace",
	"2~":     "insert",
	"3~":     keyNameDelete,
	"1D":     keyNameLeft,
	"1C":     keyNameRight,
	"1A":     "up",
	"1B":     keyNameDown,
	"5~":     keyNamePageUp,
	"6~":     keyNamePageDown,
	"1H":     keyNameHome,
	"1~":     keyNameHome,
	"7~":     keyNameHome,
	"1F":     "end",
	"4~":     "end",
	"8~":     "end",
	"57358u": "caps_lock",
	"57359u": "scroll_lock",
	"57360u": "num_lock",
	"57361u": "print_screen",
	"57362u": "pause",
	"57363u": "menu",
	"1P":     "f1",
	"11~":    "f1",
	"1Q":     "f2",
	"12~":    "f2",
	"13~":    "f3",
	"1R":     "f3",
	"1S":     "f4",
	"14~":    "f4",
	"15~":    "f5",
	"17~":    "f6",
	"18~":    "f7",
	"19~":    "f8",
	"20~":    "f9",
	"21~":    "f10",
	"23~":    "f11",
	"24~":    "f12",
	"57376u": "f13",
	"57377u": "f14",
	"57378u": "f15",
	"57379u": "f16",
	"57380u": "f17",
	"57381u": "f18",
	"57382u": "f19",
	"57383u": "f20",
	"57384u": "f21",
	"57385u": "f22",
	"57386u": "f23",
	"57387u": "f24",
	"57388u": "f25",
	"57389u": "f26",
	"57390u": "f27",
	"57391u": "f28",
	"57392u": "f29",
	"57393u": "f30",
	"57394u": "f31",
	"57395u": "f32",
	"57396u": "f33",
	"57397u": "f34",
	"57398u": "f35",
	"57399u": "0",
	"57400u": "1",
	"57401u": "2",
	"57402u": "3",
	"57403u": "4",
	"57404u": "5",
	"57405u": "6",
	"57406u": "7",
	"57407u": "8",
	"57408u": "9",
	"57409u": "decimal",
	"57410u": "divide",
	"57411u": "multiply",
	"57412u": "subtract",
	"57413u": "add",
	"57414u": keyNameEnter,
	"57415u": "equal",
	"57416u": "separator",
	"57417u": keyNameLeft,
	"57418u": keyNameRight,
	"57419u": "up",
	"57420u": keyNameDown,
	"57421u": keyNamePageUp,
	"57422u": keyNamePageDown,
	"57423u": keyNameHome,
	"57424u": "end",
	"57425u": "insert",
	"57426u": keyNameDelete,
	"1E":     "kp_begin",
	"57427~": "kp_begin",
	"57428u": "media_play",
	"57429u": "media_pause",
	"57430u": "media_play_pause",
	"57431u": "media_reverse",
	"57432u": "media_stop",
	"57433u": "media_fast_forward",
	"57434u": "media_rewind",
	"57435u": "media_track_next",
	"57436u": "media_track_previous",
	"57437u": "media_record",
	"57438u": "lower_volume",
	"57439u": "raise_volume",
	"57440u": "mute_volume",
	"57441u": "left_shift",
	"57442u": "left_control",
	"57443u": "left_alt",
	"57444u": "left_super",
	"57445u": "left_hyper",
	"57446u": "left_meta",
	"57447u": "right_shift",
	"57448u": "right_control",
	"57449u": "right_alt",
	"57450u": "right_super",
	"57451u": "right_hyper",
	"57452u": "right_meta",
	"57453u": "iso_level3_shift",
	"57454u": "iso_level5_shift",
}

// ModifierFunctionalKeys is a sub-set of modifier keys.
var ModifierFunctionalKeys = map[string]struct{}{
	"iso_level3_shift": {},
	"iso_level5_shift": {},
	"left_alt":         {},
	"left_control":     {},
	"left_hyper":       {},
	"left_meta":        {},
	"left_shift":       {},
	"left_super":       {},
	"right_alt":        {},
	"right_control":    {},
	"right_hyper":      {},
	"right_meta":       {},
	"right_shift":      {},
	"right_super":      {},
}

// MARK: end keyboard-protocol

// Regexps mirroring the compiled patterns in _xterm_parser.py. Note that
// Python's \d also matches non-ASCII decimal digits; these patterns accept
// ASCII digits only, which is what terminals send.
var (
	reMouseEvent           = regexp.MustCompile("^\x1b\\[(<?[-0-9;]+[mM]|M...)\\z")
	reTerminalModeResponse = regexp.MustCompile("^\x1b\\[\\?([0-9]+);([0-9])\\$y")
	reCursorPosition       = regexp.MustCompile("^\x1b\\[([0-9]+);([0-9]+)R")
	reSGRMouse             = regexp.MustCompile("^\x1b\\[<([0-9]+);(-?[0-9]+);(-?[0-9]+)([Mm])")
	reExtendedKey          = regexp.MustCompile("^\x1b\\[((?:[0-9:]*;?){2,3})([u~ABCDEFHPQRS])$")
	reInBandWindowResize   = regexp.MustCompile("^\x1b\\[48;([0-9]+(?::.*?)?);([0-9]+(?::.*?)?);([0-9]+(?::.*?)?);([0-9]+(?::.*?)?)t$")
)

// isITerm mirrors textual._xterm_parser.IS_ITERM: iTerm is buggy in one or
// more of the protocols used for smooth scrolling.
var isITerm = os.Getenv("LC_TERMINAL") == "iTerm2" || os.Getenv("TERM_PROGRAM") == "iTerm.app"

// Configuration read from the environment, mirroring the constants in
// textual/constants.py that the parser consults. (If constants.go defines
// EscapeDelay / DisableKittyKey / SmoothScroll these can be switched over to
// use them.)
var (
	xtermEscapeDelay     = xtermEnvEscapeDelay()
	xtermDisableKittyKey = os.Getenv("TEXTUAL_DISABLE_KITTY_KEY") == "1"
	xtermSmoothScroll    = xtermEnvInt("TEXTUAL_SMOOTH_SCROLL", 1) == 1
)

// xtermEnvInt mirrors constants._get_environ_int (without minimum / maximum).
func xtermEnvInt(name string, defaultValue int) int {
	raw, ok := os.LookupEnv(name)
	if !ok {
		return defaultValue
	}
	if value, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return value
	}
	return defaultValue
}

// xtermEnvEscapeDelay returns ESCAPE_DELAY: ESCDELAY milliseconds (default
// 100, minimum 1) as a time.Duration.
func xtermEnvEscapeDelay() time.Duration {
	milliseconds := xtermEnvInt("ESCDELAY", 100)
	if milliseconds < 1 {
		milliseconds = 1
	}
	return time.Duration(milliseconds) * time.Millisecond
}

// ErrFeedAfterEOF is returned by Feed when the parser has already reached the
// end of its input (Python raises ParseError("end of file reached")).
var ErrFeedAfterEOF = errors.New("end of file reached")

// xtermParserMode is the point at which the parser's state machine is
// suspended, corresponding to the `yield read1(...)` points of the Python
// generator.
type xtermParserMode uint8

const (
	// parserModeTop awaits a character at the top of the parse loop (read1()).
	parserModeTop xtermParserMode = iota
	// parserModeSequence is inside an escape sequence, awaiting the next
	// character with the ESCAPE_DELAY timeout (read1(ESCAPE_DELAY)).
	parserModeSequence
	// parserModeDone means the parse loop has finished (after EOF).
	parserModeDone
)

// XTermParser parses terminal input into events.
//
// The zero value is a usable parser with debug logging disabled and the
// default escape delay; use NewXTermParser to enable debug logging.
type XTermParser struct {
	LastX float64 // Last mouse x coordinate (used to compute deltas).
	LastY float64 // Last mouse y coordinate (used to compute deltas).
	// MousePixels is true when the terminal reported mouse coordinates in
	// pixels (in-band window resize protocol).
	MousePixels bool
	// TerminalSize is the most recently reported terminal size in cells, or nil.
	TerminalSize *txgeom.Size
	// TerminalPixelSize is the most recently reported terminal size in pixels, or nil.
	TerminalPixelSize *txgeom.Size
	// Debug enables writing a debug log to "keys.log".
	Debug bool
	// EscapeDelay is how long to wait for the rest of an escape sequence
	// before reporting Escape. Zero means the ESCDELAY environment variable
	// (default 100ms, minimum 1ms).
	EscapeDelay time.Duration

	eof            bool
	mode           xtermParserMode
	sequence       string
	pasteBuffer    []rune
	bracketedPaste bool
	timeoutTime    time.Time
	debugFile      *os.File
	extendedKeys   map[string][]*Key
	now            func() time.Time
}

// NewXTermParser constructs an XTermParser.
func NewXTermParser(debug bool) *XTermParser {
	parser := &XTermParser{
		Debug:       debug,
		EscapeDelay: xtermEscapeDelay,
	}
	parser.debugLog("---")
	return parser
}

// nowTime returns the current time (overridable in tests).
func (p *XTermParser) nowTime() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// escapeDelay returns the configured escape sequence timeout.
func (p *XTermParser) escapeDelay() time.Duration {
	if p.EscapeDelay > 0 {
		return p.EscapeDelay
	}
	return xtermEscapeDelay
}

// IsEOF reports whether the parser has reached the end of its input.
func (p *XTermParser) IsEOF() bool { return p.eof }

// debugLog appends a line to keys.log when debug logging is enabled.
func (p *XTermParser) debugLog(args ...string) {
	if !p.Debug {
		return
	}
	if p.debugFile == nil {
		file, err := os.OpenFile("keys.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		p.debugFile = file
	}
	_, _ = p.debugFile.WriteString(strings.Join(args, " ") + "\n")
}

// closeDebugLog closes the debug log file, if open.
func (p *XTermParser) closeDebugLog() {
	if p.debugFile != nil {
		_ = p.debugFile.Close()
		p.debugFile = nil
	}
}

// Feed feeds data (decoded characters) to the parser, returning the events
// produced. Feeding an empty string signals end of input: pending escape
// sequences are flushed and the parser reaches EOF. Feeding data after EOF
// returns ErrFeedAfterEOF.
func (p *XTermParser) Feed(data string) ([]TerminalEvent, error) {
	if p.eof {
		return nil, ErrFeedAfterEOF
	}
	var events []TerminalEvent
	p.debugLog("FEED " + pyRepr(data))
	if data == "" {
		p.eof = true
		p.handleEOF(&events)
		p.mode = parserModeDone
		p.closeDebugLog()
		return events, nil
	}
	for _, character := range data {
		if p.mode == parserModeDone {
			break
		}
		// While waiting for a character the timeout is cleared; it is
		// re-armed below if the parser is awaiting a timed read again.
		p.timeoutTime = time.Time{}
		p.sendCharacter(character, &events)
		if p.mode == parserModeSequence {
			p.timeoutTime = p.nowTime().Add(p.escapeDelay())
		}
	}
	return events, nil
}

// Tick should be called at regular intervals to check for the escape sequence
// timeout. It returns the events produced by any timeout handling.
func (p *XTermParser) Tick() []TerminalEvent {
	var events []TerminalEvent
	if p.mode == parserModeSequence && !p.timeoutTime.IsZero() && !p.nowTime().Before(p.timeoutTime) {
		p.timeoutTime = time.Time{}
		// ParseTimeout thrown into the generator.
		p.sendSequence(&events, true)
		p.loopTop(&events)
		p.mode = parserModeTop
	}
	return events
}

// handleEOF throws ParseEOF into the state machine: a pending escape sequence
// is sent before the parse loop returns.
func (p *XTermParser) handleEOF(events *[]TerminalEvent) {
	if p.mode == parserModeSequence {
		p.sendSequence(events, true)
	}
}

// sendCharacter delivers one character to the suspended state machine and
// resumes it.
func (p *XTermParser) sendCharacter(character rune, events *[]TerminalEvent) {
	p.debugLog("character=" + pyRepr(string(character)))
	switch p.mode {
	case parserModeTop:
		p.handleTopCharacter(character, events)
	case parserModeSequence:
		p.handleSequenceCharacter(character, events)
	case parserModeDone:
		// The parse loop has finished; ignore any further characters.
	}
}

// handleTopCharacter resumes the parse loop after `character = yield read1()`.
func (p *XTermParser) handleTopCharacter(character rune, events *[]TerminalEvent) {
	if p.bracketedPaste {
		p.pasteBuffer = append(p.pasteBuffer, character)
	}
	if character != '\x1b' {
		if !p.bracketedPaste {
			for _, event := range p.sequenceToKeyEvents(string(character), false) {
				p.onKeyToken(event, events)
			}
		}
		// `continue` to the top of the loop.
		p.loopTop(events)
		p.mode = parserModeTop
		return
	}
	// Could be the escape key pressed OR the start of an escape sequence.
	p.sequence = "\x1b"
	p.mode = parserModeSequence
}

// handleSequenceCharacter resumes the escape-sequence loop after
// `new_character = yield read1(ESCAPE_DELAY)`.
func (p *XTermParser) handleSequenceCharacter(newCharacter rune, events *[]TerminalEvent) {
	if newCharacter == '\x1b' {
		p.sendSequence(events, false)
		p.sequence = "\x1b"
		return
	}
	p.sequence += string(newCharacter)
	if utf8.RuneCountInString(p.sequence) > maxSequenceSearchThreshold {
		p.reissueSequenceAsKeys(p.sequence, false, events)
		p.toTop(events)
		return
	}
	p.debugLog("sequence=" + pyRepr(p.sequence))
	if _, isSpecial := SpecialSequences[p.sequence]; isSpecial {
		switch p.sequence {
		case FocusIn:
			p.emit(events, NewAppFocus())
		case FocusOut:
			p.emit(events, NewAppBlur())
		case BracketedPasteStart:
			p.bracketedPaste = true
		case BracketedPasteEnd:
			p.bracketedPaste = false
		}
		p.toTop(events)
		return
	}
	if match := reInBandWindowResize.FindStringSubmatch(p.sequence); match != nil {
		// Groups are height, width, pixel height, pixel width; each may carry
		// a ":..." suffix which is discarded.
		height := parseIntColonPrefix(match[1])
		width := parseIntColonPrefix(match[2])
		pixelHeight := parseIntColonPrefix(match[3])
		pixelWidth := parseIntColonPrefix(match[4])
		pixelSize := txgeom.Size{Width: pixelWidth, Height: pixelHeight}
		resizeEvent := ResizeFromDimensions(txgeom.Size{Width: width, Height: height}, &pixelSize)
		p.TerminalSize = sizePtr(resizeEvent.Size)
		p.TerminalPixelSize = resizeEvent.PixelSize
		p.MousePixels = true
		p.emit(events, resizeEvent)
		p.toTop(events)
		return
	}
	if !p.bracketedPaste && p.handleSequenceWithoutPaste(events) {
		return
	}
	// No match yet: keep reading characters into the sequence.
}

// handleSequenceWithoutPaste tries to interpret the current escape sequence
// while no bracketed paste is active. It reports whether the sequence was
// consumed and the parser returned to the top of the loop.
func (p *XTermParser) handleSequenceWithoutPaste(events *[]TerminalEvent) bool {
	// Check cursor position report.
	if match := reCursorPosition.FindStringSubmatch(p.sequence); match != nil {
		row, _ := strconv.Atoi(match[1])
		column, _ := strconv.Atoi(match[2])
		p.emit(events, NewCursorPosition(column-1, row-1))
		p.toTop(events)
		return true
	}
	// Was it a pressed key event that we received?
	keyEvents := p.sequenceToKeyEvents(p.sequence, false)
	for _, keyEvent := range keyEvents {
		p.onKeyToken(keyEvent, events)
	}
	if len(keyEvents) > 0 {
		p.toTop(events)
		return true
	}
	// Or a mouse event?
	if match := reMouseEvent.FindString(p.sequence); match != "" {
		mouseEvent := p.ParseMouseCode(match)
		if mouseEvent != nil {
			p.emit(events, mouseEvent)
		}
		p.toTop(events)
		return true
	}
	// Or a mode report? (i.e. the terminal saying it supports a mode we requested)
	if match := reTerminalModeResponse.FindStringSubmatch(p.sequence); match != nil {
		modeID := match[1]
		settingParameter, _ := strconv.Atoi(match[2])
		if modeID == "2026" && settingParameter > 0 {
			p.emit(events, NewTerminalSupportsSynchronizedOutput())
		} else if modeID == "2048" && xtermSmoothScroll && !isITerm {
			p.emit(events, InBandWindowResizeFromSettingParameter(settingParameter))
		}
		p.toTop(events)
		return true
	}
	return false
}

// loopTop implements the top of the Python parse loop: flush a completed
// bracketed paste buffer.
func (p *XTermParser) loopTop(events *[]TerminalEvent) {
	if !p.bracketedPaste && len(p.pasteBuffer) > 0 {
		// We're at the end of the bracketed paste. The paste buffer has
		// content, but the bracketed paste has finished, so we flush the paste
		// buffer. We have to remove the final character since if bracketed
		// paste has come to an end, we'll have added the ESC from the opening
		// bracket, since at that point we didn't know what the full escape
		// code was.
		pastedText := string(p.pasteBuffer[:len(p.pasteBuffer)-1])
		// Note the removal of NUL characters:
		// https://github.com/Textualize/textual/issues/1661
		p.emit(events, NewPaste(strings.ReplaceAll(pastedText, "\x00", "")))
		p.pasteBuffer = p.pasteBuffer[:0]
	}
}

// toTop breaks out of the escape sequence loop and returns to the top of the
// parse loop.
func (p *XTermParser) toTop(events *[]TerminalEvent) {
	p.loopTop(events)
	p.mode = parserModeTop
}

// emit delivers an event to the consumer, logging it and keeping the parser's
// terminal size fields up to date (the Python on_token wrapper).
func (p *XTermParser) emit(events *[]TerminalEvent, event TerminalEvent) {
	if p.Debug {
		p.debugLog(debugEventString(event))
	}
	if resize, ok := event.(*Resize); ok {
		p.TerminalSize = sizePtr(resize.Size)
		p.TerminalPixelSize = resize.PixelSize
	}
	*events = append(*events, event)
}

// onKeyToken delivers a key event, filtering out keys that should be ignored.
func (p *XTermParser) onKeyToken(event *Key, events *[]TerminalEvent) {
	if event.Key == string(txkeys.KeysIgnore) {
		p.debugLog("ignored=" + pyRepr(derefString(event.Character)))
	} else {
		p.emit(events, event)
	}
}

// sendSequence sends the escape key and reissues the sequence as keys.
func (p *XTermParser) sendSequence(events *[]TerminalEvent, processAlt bool) {
	if p.sequence == "\x1b" {
		p.emit(events, NewKey(string(txkeys.KeysEscape), strPtr("\x1b")))
	} else {
		p.reissueSequenceAsKeys(p.sequence, processAlt, events)
	}
}

// reissueSequenceAsKeys is called when an escape sequence hasn't been
// understood: each character is reported as a key press.
func (p *XTermParser) reissueSequenceAsKeys(reissueSequence string, processAlt bool, events *[]TerminalEvent) {
	alt := false
	if reissueSequence != "" {
		p.debugLog("REISSUE", pyRepr(reissueSequence))
		for _, character := range reissueSequence {
			if processAlt && character == '\x1b' {
				alt = true
				continue
			}
			keyEvents := p.sequenceToKeyEvents(string(character), alt)
			for _, event := range keyEvents {
				if event.Key == keyNameEscape && !processAlt {
					// When backtracking, ESC is translated to ^.
					event = NewKey("circumflex_accent", strPtr("^"))
				}
				p.emit(events, event)
			}
			alt = false
		}
	}
}

// ParseMouseCode parses an SGR mouse sequence into a mouse event, or returns
// nil if the sequence could not be parsed.
func (p *XTermParser) ParseMouseCode(code string) TerminalEvent {
	match := reSGRMouse.FindStringSubmatch(code)
	if match == nil {
		return nil
	}
	buttons, _ := strconv.Atoi(match[1])
	rawX, _ := strconv.Atoi(match[2])
	rawY, _ := strconv.Atoi(match[3])
	state := match[4]
	x := float64(rawX - 1)
	y := float64(rawY - 1)
	if x < 0 || y < 0 {
		// TODO: Workaround for Ghostty erroneous negative coordinate bug
		return nil
	}
	if p.MousePixels && p.TerminalPixelSize != nil && p.TerminalSize != nil {
		pixelWidth, pixelHeight := p.TerminalPixelSize.Width, p.TerminalPixelSize.Height
		width, height := p.TerminalSize.Width, p.TerminalSize.Height
		if width > 0 && height > 0 && pixelWidth > 0 && pixelHeight > 0 {
			xRatio := float64(pixelWidth) / float64(width)
			yRatio := float64(pixelHeight) / float64(height)
			x /= xRatio
			y /= yRatio
		}
	}
	deltaX := int(x) - int(p.LastX)
	deltaY := int(y) - int(p.LastY)
	p.LastX = x
	p.LastY = y

	shift := buttons&4 != 0
	meta := buttons&8 != 0
	ctrl := buttons&16 != 0
	if buttons&64 != 0 {
		switch buttons & 3 {
		case 0:
			return NewMouseScrollUp(nil, x, y, deltaX, deltaY, 0, shift, meta, ctrl, &x, &y, nil)
		case 1:
			return NewMouseScrollDown(nil, x, y, deltaX, deltaY, 0, shift, meta, ctrl, &x, &y, nil)
		case 2:
			return NewMouseScrollLeft(nil, x, y, deltaX, deltaY, 0, shift, meta, ctrl, &x, &y, nil)
		default:
			return NewMouseScrollRight(nil, x, y, deltaX, deltaY, 0, shift, meta, ctrl, &x, &y, nil)
		}
	}
	button := (buttons + 1) & 3
	// XTerm events for mouse movement can look like mouse button down events.
	// But if there is no key pressed, it's a mouse move event.
	if buttons&32 != 0 || button == 0 {
		return NewMouseMove(nil, x, y, deltaX, deltaY, button, shift, meta, ctrl, &x, &y, nil)
	}
	if state == "M" {
		return NewMouseDown(nil, x, y, deltaX, deltaY, button, shift, meta, ctrl, &x, &y, nil)
	}
	return NewMouseUp(nil, x, y, deltaX, deltaY, button, shift, meta, ctrl, &x, &y, nil)
}

// colonCodepoint is an entry from _parse_colon_codepoints: either a character
// or Python's None (valid == false).
type colonCodepoint struct {
	r     rune
	valid bool
}

// parseColonCodepoints converts codepoints split on colons into a list of
// characters (the Go equivalent of XTermParser._parse_colon_codepoints).
// An empty string yields a single None entry. Non-decimal parts yield chr(1).
func parseColonCodepoints(text string) []colonCodepoint {
	if text == "" {
		return []colonCodepoint{{valid: false}}
	}
	parts := strings.Split(text, ":")
	characters := make([]colonCodepoint, 0, len(parts))
	for _, part := range parts {
		if isDecimalString(part) {
			if value, err := strconv.Atoi(part); err == nil && value >= 0 && value <= utf8.MaxRune {
				characters = append(characters, colonCodepoint{r: rune(value), valid: true})
				continue
			}
		}
		characters = append(characters, colonCodepoint{r: 1, valid: true})
	}
	return characters
}

// isDecimalString mirrors Python's str.isdecimal (Unicode decimal digits).
func isDecimalString(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// parseExtendedKey parses a Kitty keyboard-protocol sequence, returning the
// key events or nil if the sequence is not an extended key sequence. Results
// are cached per parser (the Python method is decorated with lru_cache).
func (p *XTermParser) parseExtendedKey(sequence string) []*Key {
	if cached, ok := p.extendedKeys[sequence]; ok {
		return cached
	}
	keyEvents := parseExtendedKeySequence(sequence)
	if p.extendedKeys == nil || len(p.extendedKeys) >= 1024 {
		p.extendedKeys = make(map[string][]*Key)
	}
	p.extendedKeys[sequence] = keyEvents
	return keyEvents
}

// parseExtendedKeySequence decodes a Kitty keyboard-protocol sequence.
func parseExtendedKeySequence(sequence string) []*Key {
	match := reExtendedKey.FindStringSubmatch(sequence)
	if match == nil {
		return nil
	}
	codes := match[1]
	end := match[2]
	parts := strings.Split(codes, ";")
	parts = append(parts, "", "", "")
	codepointString, modifiersString, textString := parts[0], parts[1], parts[2]
	codepoint := 1
	if codepointString != "" {
		if value, err := strconv.Atoi(codepointString); err == nil {
			codepoint = value
		}
	}
	modifiers := 0
	if modifiersString != "" {
		if value, err := strconv.Atoi(modifiersString); err == nil {
			modifiers = value
		}
	}

	var keyEvents []*Key
	for _, text := range parseColonCodepoints(textString) {
		key, ok := FunctionalKeys[strconv.Itoa(codepoint)+end]
		if !ok || key == "" {
			if text.valid {
				key = txkeys.CharacterToKey(string(text.r))
			} else {
				key = txkeys.CharacterToKey(string(runeOrReplacement(codepoint)))
			}
		}
		var keyTokens []string
		// The modifier is redundant on a modifier key.
		if modifiers != 0 && !isModifierFunctionalKey(key) {
			modifierBits := modifiers - 1
			// Not convinced of the utility in reporting caps_lock and num_lock.
			modifiersList := []string{"alt", "ctrl", "super", "hyper", "meta"}
			// Ignore caps_lock and num_lock modifiers.
			if modifierBits&1 != 0 && (!text.valid || pyIsSpace(text.r)) {
				keyTokens = append(keyTokens, "shift")
			}
			for index, modifier := range modifiersList {
				bit := index + 1
				if modifier == "alt" && text.valid {
					continue
				}
				if modifierBits&(1<<bit) != 0 {
					keyTokens = append(keyTokens, modifier)
				}
			}
		}
		sort.Strings(keyTokens)
		keyTokens = append(keyTokens, key)
		var character *string
		if text.valid {
			character = strPtr(string(text.r))
		} else if modifiers == 0 {
			if special, found := specialKeyToCharacter[key]; found {
				character = strPtr(special)
			}
		}
		keyEvents = append(keyEvents, NewKey(strings.Join(keyTokens, "+"), character))
	}
	return keyEvents
}

// isModifierFunctionalKey reports whether key is in ModifierFunctionalKeys.
func isModifierFunctionalKey(key string) bool {
	_, ok := ModifierFunctionalKeys[key]
	return ok
}

// runeOrReplacement returns rune(codepoint), or the replacement character for
// codepoints that are not valid runes.
func runeOrReplacement(codepoint int) rune {
	if codepoint < 0 || codepoint > utf8.MaxRune {
		return utf8.RuneError
	}
	return rune(codepoint)
}

// pyIsSpace mirrors Python's str.isspace for a single character.
func pyIsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x1c, 0x1d, 0x1e, 0x1f, 0x85, 0xa0:
		return true
	}
	return unicode.IsSpace(r)
}

// sequenceToKeyEvents maps a sequence of code points on to a sequence of keys
// (the Go equivalent of XTermParser._sequence_to_key_events).
func (p *XTermParser) sequenceToKeyEvents(sequence string, alt bool) []*Key {
	if !xtermDisableKittyKey {
		if keys := p.parseExtendedKey(sequence); keys != nil {
			copied := make([]*Key, len(keys))
			for index, key := range keys {
				copied[index] = key.Copy()
			}
			return copied
		}
	}

	entry, ok := txansi.ANSISequencesKeys[sequence]
	if ok {
		switch entry.Kind {
		case txansi.ANSISequenceKindIgnore:
			// Build a special ignore key event, which has the ignore name as
			// the key and the sequence that was ignored as the character.
			return []*Key{NewKey(string(txkeys.KeysIgnore), strPtr(sequence))}
		case txansi.ANSISequenceKindKeys:
			events := make([]*Key, 0, len(entry.Keys))
			for _, key := range entry.Keys {
				var character *string
				if utf8.RuneCountInString(sequence) == 1 {
					character = strPtr(sequence)
				}
				events = append(events, NewKey(string(key), character))
			}
			return events
		case txansi.ANSISequenceKindText:
			// A string mapping to a character is treated as the sequence for
			// the purposes of the next step.
			sequence = entry.Text
		}
	}

	// If the sequence is a single character, attempt to process it as a key.
	if utf8.RuneCountInString(sequence) == 1 {
		name := sequence
		r, _ := utf8.DecodeRuneInString(sequence)
		if !txkeys.IsAlnum(r) {
			name = txkeys.CharacterToKey(sequence)
		}
		if replaced, exists := txkeys.KeyNameReplacements[name]; exists {
			name = replaced
		}
		if utf8.RuneCountInString(name) == 1 && alt {
			if isUpperRuneString(name) {
				name = "shift+" + strings.ToLower(name)
			}
			name = "alt+" + name
		}
		return []*Key{NewKey(name, strPtr(sequence))}
	}
	return nil
}

// isUpperRuneString reports whether a single-cased-character string would be
// considered uppercase by Python's str.isupper.
func isUpperRuneString(s string) bool {
	r, size := utf8.DecodeRuneInString(s)
	if size != len(s) {
		return false
	}
	return unicode.IsUpper(r)
}

// parseIntColonPrefix mirrors int(group.partition(":")[0]).
func parseIntColonPrefix(group string) int {
	if index := strings.IndexByte(group, ':'); index >= 0 {
		group = group[:index]
	}
	value, err := strconv.Atoi(group)
	if err != nil {
		return 0
	}
	return value
}

// sizePtr returns a pointer to a copy of size.
func sizePtr(size txgeom.Size) *txgeom.Size {
	s := size
	return &s
}

// strPtr returns a pointer to s.
func strPtr(s string) *string {
	return &s
}

// derefString returns the string pointed to by s, or "" if s is nil.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// pyRepr formats a string like Python's repr() (used for debug logging only).
func pyRepr(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var builder strings.Builder
	builder.WriteByte(quote)
	for _, r := range s {
		switch r {
		case '\\':
			builder.WriteString(`\\`)
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		case rune(quote):
			builder.WriteByte('\\')
			builder.WriteByte(quote)
		default:
			switch {
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&builder, `\x%02x`, r)
			case unicode.IsPrint(r):
				builder.WriteRune(r)
			case r < 0x100:
				fmt.Fprintf(&builder, `\x%02x`, r)
			case r < 0x10000:
				fmt.Fprintf(&builder, `\u%04x`, r)
			default:
				fmt.Fprintf(&builder, `\U%08x`, r)
			}
		}
	}
	builder.WriteByte(quote)
	return builder.String()
}

// debugEventString returns a compact, Python-like representation of an event
// for the debug log.
func debugEventString(event TerminalEvent) string {
	switch e := event.(type) {
	case *Key:
		character := xtermNoneLiteral
		if e.Character != nil {
			character = pyRepr(*e.Character)
		}
		return "Key(key=" + pyRepr(e.Key) + ", character=" + character + ")"
	case *Paste:
		return "Paste(text=" + pyRepr(e.Text) + ")"
	case *MouseDown:
		return fmt.Sprintf("MouseDown(x=%d, y=%d, button=%d)", e.X, e.Y, e.Button)
	case *MouseUp:
		return fmt.Sprintf("MouseUp(x=%d, y=%d, button=%d)", e.X, e.Y, e.Button)
	case *MouseMove:
		return fmt.Sprintf("MouseMove(x=%d, y=%d, button=%d)", e.X, e.Y, e.Button)
	case *MouseScrollUp:
		return fmt.Sprintf("MouseScrollUp(x=%d, y=%d)", e.X, e.Y)
	case *MouseScrollDown:
		return fmt.Sprintf("MouseScrollDown(x=%d, y=%d)", e.X, e.Y)
	case *MouseScrollLeft:
		return fmt.Sprintf("MouseScrollLeft(x=%d, y=%d)", e.X, e.Y)
	case *MouseScrollRight:
		return fmt.Sprintf("MouseScrollRight(x=%d, y=%d)", e.X, e.Y)
	case *AppFocus:
		return "AppFocus()"
	case *AppBlur:
		return "AppBlur()"
	case *Resize:
		return fmt.Sprintf("Resize(size=%v)", e.Size)
	case *CursorPosition:
		return fmt.Sprintf("CursorPosition(x=%d, y=%d)", e.X, e.Y)
	case *TerminalSupportsSynchronizedOutput:
		return "TerminalSupportsSynchronizedOutput()"
	case *InBandWindowResize:
		return fmt.Sprintf("InBandWindowResize(supported=%t, enabled=%t)", e.Supported, e.Enabled)
	default:
		return fmt.Sprintf("%T", event)
	}
}

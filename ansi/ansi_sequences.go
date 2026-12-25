package ansi

import (
	txkeys "github.com/chhongzh/go-textual/keys"
)

// ansi_sequences.go is a Go port of textual/_ansi_sequences.py.
//
// It maps VT100/xterm escape sequences to key names, replacement text, or the
// special "ignore" marker consumed by XTermParser.

// ANSISequenceKind identifies what an ANSISequence entry represents.
//
//nolint:revive // exported name is part of the public API.
type ANSISequenceKind uint8

const (
	// ANSISequenceKindKeys means the sequence maps to one or more Keys.
	ANSISequenceKindKeys ANSISequenceKind = iota
	// ANSISequenceKindText means the sequence maps to a replacement string
	// (normally a single character) that is then processed as the key.
	ANSISequenceKindText
	// ANSISequenceKindIgnore means the sequence should be ignored.
	ANSISequenceKindIgnore
)

// ANSISequence is the Go equivalent of a value in ANSI_SEQUENCES_KEYS: either
// a tuple of Keys, a string, or the IgnoredSequence marker from the Python
// implementation.
//
//nolint:revive // exported name is part of the public API.
type ANSISequence struct {
	Kind ANSISequenceKind
	Keys []txkeys.Keys // set when Kind == ANSISequenceKindKeys
	Text string        // set when Kind == ANSISequenceKindText
}

// IgnoreSequence marks a sequence that should be ignored (the Go equivalent
// of IGNORE_SEQUENCE in the Python module).
var IgnoreSequence = ANSISequence{Kind: ANSISequenceKindIgnore}

func ansiKeys(keys ...txkeys.Keys) ANSISequence {
	return ANSISequence{Kind: ANSISequenceKindKeys, Keys: keys}
}

func ansiText(text string) ANSISequence {
	return ANSISequence{Kind: ANSISequenceKindText, Text: text}
}

// ANSISequencesKeys is a mapping of vt100 escape codes to Keys, replacement
// strings, or IgnoreSequence.
var ANSISequencesKeys = mergeANSISequences(
	ansiSequenceChunk1(),
	ansiSequenceChunk2(),
	ansiSequenceChunk3(),
	ansiSequenceChunk4(),
)

func mergeANSISequences(parts ...map[string]ANSISequence) map[string]ANSISequence {
	merged := make(map[string]ANSISequence, 340)
	for _, part := range parts {
		for sequence, value := range part {
			merged[sequence] = value
		}
	}
	return merged
}

func ansiSequenceChunk1() map[string]ANSISequence {
	return map[string]ANSISequence{
		// MARK: ansi-sequences
		" ":          ansiKeys(txkeys.KeysSpace),
		"\x0d":       ansiKeys(txkeys.KeysEnter),
		"\x00":       ansiKeys(txkeys.KeysControlAt),
		"\x01":       ansiKeys(txkeys.KeysControlA),
		"\x02":       ansiKeys(txkeys.KeysControlB),
		"\x03":       ansiKeys(txkeys.KeysControlC),
		"\x04":       ansiKeys(txkeys.KeysControlD),
		"\x05":       ansiKeys(txkeys.KeysControlE),
		"\x06":       ansiKeys(txkeys.KeysControlF),
		"\x07":       ansiKeys(txkeys.KeysControlG),
		"\x08":       ansiKeys(txkeys.KeysBackspace),
		"\x09":       ansiKeys(txkeys.KeysTab),
		"\x0a":       ansiKeys(txkeys.KeysControlJ),
		"\x0b":       ansiKeys(txkeys.KeysControlK),
		"\x0c":       ansiKeys(txkeys.KeysControlL),
		"\x0e":       ansiKeys(txkeys.KeysControlN),
		"\x0f":       ansiKeys(txkeys.KeysControlO),
		"\x10":       ansiKeys(txkeys.KeysControlP),
		"\x11":       ansiKeys(txkeys.KeysControlQ),
		"\x12":       ansiKeys(txkeys.KeysControlR),
		"\x13":       ansiKeys(txkeys.KeysControlS),
		"\x14":       ansiKeys(txkeys.KeysControlT),
		"\x15":       ansiKeys(txkeys.KeysControlU),
		"\x16":       ansiKeys(txkeys.KeysControlV),
		"\x17":       ansiKeys(txkeys.KeysControlW),
		"\x18":       ansiKeys(txkeys.KeysControlX),
		"\x19":       ansiKeys(txkeys.KeysControlY),
		"\x1a":       ansiKeys(txkeys.KeysControlZ),
		"\x1b":       ansiKeys(txkeys.KeysEscape),
		"\x1b\x1b":   ansiKeys(txkeys.KeysEscape),
		"\u009b":     ansiKeys(txkeys.KeysShiftEscape),
		"\x1c":       ansiKeys(txkeys.KeysControlBackslash),
		"\x1d":       ansiKeys(txkeys.KeysControlSquareClose),
		"\x1e":       ansiKeys(txkeys.KeysControlCircumflex),
		"\x1f":       ansiKeys(txkeys.KeysControlUnderscore),
		"\x7f":       ansiKeys(txkeys.KeysBackspace),
		"\x1b\x7f":   ansiKeys(txkeys.KeysControlW),
		"\x1b[1~":    ansiKeys(txkeys.KeysHome),
		"\x1b[2~":    ansiKeys(txkeys.KeysInsert),
		"\x1b[3~":    ansiKeys(txkeys.KeysDelete),
		"\x1b[4~":    ansiKeys(txkeys.KeysEnd),
		"\x1b[5~":    ansiKeys(txkeys.KeysPageUp),
		"\x1b[6~":    ansiKeys(txkeys.KeysPageDown),
		"\x1b[7~":    ansiKeys(txkeys.KeysHome),
		"\x1b[8~":    ansiKeys(txkeys.KeysEnd),
		"\x1b[Z":     ansiKeys(txkeys.KeysBackTab),
		"\x1b\x09":   ansiKeys(txkeys.KeysBackTab),
		"\x1b[~":     ansiKeys(txkeys.KeysBackTab),
		"\x1bOP":     ansiKeys(txkeys.KeysF1),
		"\x1bOQ":     ansiKeys(txkeys.KeysF2),
		"\x1bOR":     ansiKeys(txkeys.KeysF3),
		"\x1bOS":     ansiKeys(txkeys.KeysF4),
		"\x1b[[A":    ansiKeys(txkeys.KeysF1),
		"\x1b[[B":    ansiKeys(txkeys.KeysF2),
		"\x1b[[C":    ansiKeys(txkeys.KeysF3),
		"\x1b[[D":    ansiKeys(txkeys.KeysF4),
		"\x1b[[E":    ansiKeys(txkeys.KeysF5),
		"\x1b[11~":   ansiKeys(txkeys.KeysF1),
		"\x1b[12~":   ansiKeys(txkeys.KeysF2),
		"\x1b[13~":   ansiKeys(txkeys.KeysF3),
		"\x1b[14~":   ansiKeys(txkeys.KeysF4),
		"\x1b[15~":   ansiKeys(txkeys.KeysF5),
		"\x1b[17~":   ansiKeys(txkeys.KeysF6),
		"\x1b[18~":   ansiKeys(txkeys.KeysF7),
		"\x1b[19~":   ansiKeys(txkeys.KeysF8),
		"\x1b[20~":   ansiKeys(txkeys.KeysF9),
		"\x1b[21~":   ansiKeys(txkeys.KeysF10),
		"\x1b[23~":   ansiKeys(txkeys.KeysF11),
		"\x1b[24~":   ansiKeys(txkeys.KeysF12),
		"\x1b[25~":   ansiKeys(txkeys.KeysF13),
		"\x1b[26~":   ansiKeys(txkeys.KeysF14),
		"\x1b[28~":   ansiKeys(txkeys.KeysF15),
		"\x1b[29~":   ansiKeys(txkeys.KeysF16),
		"\x1b[31~":   ansiKeys(txkeys.KeysF17),
		"\x1b[32~":   ansiKeys(txkeys.KeysF18),
		"\x1b[33~":   ansiKeys(txkeys.KeysF19),
		"\x1b[34~":   ansiKeys(txkeys.KeysF20),
		"\x1b[1;2P":  ansiKeys(txkeys.KeysF13),
		"\x1b[1;2Q":  ansiKeys(txkeys.KeysF14),
		"\x1b[1;2R":  ansiKeys(txkeys.KeysF15),
		"\x1b[1;2S":  ansiKeys(txkeys.KeysF16),
		"\x1b[15;2~": ansiKeys(txkeys.KeysF17),
		"\x1b[17;2~": ansiKeys(txkeys.KeysF18),
		"\x1b[18;2~": ansiKeys(txkeys.KeysF19),
	}
}

func ansiSequenceChunk2() map[string]ANSISequence {
	return map[string]ANSISequence{
		"\x1b[19;2~": ansiKeys(txkeys.KeysF20),
		"\x1b[20;2~": ansiKeys(txkeys.KeysF21),
		"\x1b[21;2~": ansiKeys(txkeys.KeysF22),
		"\x1b[23;2~": ansiKeys(txkeys.KeysF23),
		"\x1b[24;2~": ansiKeys(txkeys.KeysF24),
		"\x1b[23$":   ansiKeys(txkeys.KeysF23),
		"\x1b[24$":   ansiKeys(txkeys.KeysF24),
		"\x1b[1;5P":  ansiKeys(txkeys.KeysControlF1),
		"\x1b[1;5Q":  ansiKeys(txkeys.KeysControlF2),
		"\x1b[1;5R":  ansiKeys(txkeys.KeysControlF3),
		"\x1b[1;5S":  ansiKeys(txkeys.KeysControlF4),
		"\x1b[15;5~": ansiKeys(txkeys.KeysControlF5),
		"\x1b[17;5~": ansiKeys(txkeys.KeysControlF6),
		"\x1b[18;5~": ansiKeys(txkeys.KeysControlF7),
		"\x1b[19;5~": ansiKeys(txkeys.KeysControlF8),
		"\x1b[20;5~": ansiKeys(txkeys.KeysControlF9),
		"\x1b[21;5~": ansiKeys(txkeys.KeysControlF10),
		"\x1b[23;5~": ansiKeys(txkeys.KeysControlF11),
		"\x1b[24;5~": ansiKeys(txkeys.KeysControlF12),
		"\x1b[1;6P":  ansiKeys(txkeys.KeysControlF13),
		"\x1b[1;6Q":  ansiKeys(txkeys.KeysControlF14),
		"\x1b[1;6R":  ansiKeys(txkeys.KeysControlF15),
		"\x1b[1;6S":  ansiKeys(txkeys.KeysControlF16),
		"\x1b[15;6~": ansiKeys(txkeys.KeysControlF17),
		"\x1b[17;6~": ansiKeys(txkeys.KeysControlF18),
		"\x1b[18;6~": ansiKeys(txkeys.KeysControlF19),
		"\x1b[19;6~": ansiKeys(txkeys.KeysControlF20),
		"\x1b[20;6~": ansiKeys(txkeys.KeysControlF21),
		"\x1b[21;6~": ansiKeys(txkeys.KeysControlF22),
		"\x1b[23;6~": ansiKeys(txkeys.KeysControlF23),
		"\x1b[24;6~": ansiKeys(txkeys.KeysControlF24),
		"\x1b[11^":   ansiKeys(txkeys.KeysControlF1),
		"\x1b[12^":   ansiKeys(txkeys.KeysControlF2),
		"\x1b[13^":   ansiKeys(txkeys.KeysControlF3),
		"\x1b[14^":   ansiKeys(txkeys.KeysControlF4),
		"\x1b[15^":   ansiKeys(txkeys.KeysControlF5),
		"\x1b[17^":   ansiKeys(txkeys.KeysControlF6),
		"\x1b[18^":   ansiKeys(txkeys.KeysControlF7),
		"\x1b[19^":   ansiKeys(txkeys.KeysControlF8),
		"\x1b[20^":   ansiKeys(txkeys.KeysControlF9),
		"\x1b[21^":   ansiKeys(txkeys.KeysControlF10),
		"\x1b[23^":   ansiKeys(txkeys.KeysControlF11),
		"\x1b[24^":   ansiKeys(txkeys.KeysControlF12),
		"\x1b[25^":   ansiKeys(txkeys.KeysControlF13),
		"\x1b[26^":   ansiKeys(txkeys.KeysControlF14),
		"\x1b[28^":   ansiKeys(txkeys.KeysControlF15),
		"\x1b[29^":   ansiKeys(txkeys.KeysControlF16),
		"\x1b[31^":   ansiKeys(txkeys.KeysControlF17),
		"\x1b[32^":   ansiKeys(txkeys.KeysControlF18),
		"\x1b[33^":   ansiKeys(txkeys.KeysControlF19),
		"\x1b[34^":   ansiKeys(txkeys.KeysControlF20),
		"\x1b[23@":   ansiKeys(txkeys.KeysControlF21),
		"\x1b[24@":   ansiKeys(txkeys.KeysControlF22),
		"\x1b[62~":   ansiKeys(txkeys.KeysScrollUp),
		"\x1b[63~":   ansiKeys(txkeys.KeysScrollDown),
		"\x1b[3;2~":  ansiKeys(txkeys.KeysShiftDelete),
		"\x1b[3$":    ansiKeys(txkeys.KeysShiftDelete),
		"\x1b[5;2~":  ansiKeys(txkeys.KeysShiftPageUp),
		"\x1b[6;2~":  ansiKeys(txkeys.KeysShiftPageDown),
		"\x1b[2;3~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysInsert),
		"\x1b[3;3~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysDelete),
		"\x1b[5;3~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysPageUp),
		"\x1b[6;3~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysPageDown),
		"\x1b[2;4~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftInsert),
		"\x1b[3;4~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftDelete),
		"\x1b[5;4~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftPageUp),
		"\x1b[6;4~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftPageDown),
		"\x1b[3;5~":  ansiKeys(txkeys.KeysControlDelete),
		"\x1b[3^":    ansiKeys(txkeys.KeysControlDelete),
		"\x1b[5;5~":  ansiKeys(txkeys.KeysControlPageUp),
		"\x1b[6;5~":  ansiKeys(txkeys.KeysControlPageDown),
		"\x1b[5^":    ansiKeys(txkeys.KeysControlPageUp),
		"\x1b[6^":    ansiKeys(txkeys.KeysControlPageDown),
		"\x1b[3;6~":  ansiKeys(txkeys.KeysControlShiftDelete),
		"\x1b[5;6~":  ansiKeys(txkeys.KeysControlShiftPageUp),
		"\x1b[6;6~":  ansiKeys(txkeys.KeysControlShiftPageDown),
		"\x1b[2;7~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysControlInsert),
		"\x1b[5;7~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysControlPageDown),
		"\x1b[6;7~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysControlPageDown),
		"\x1b[2;8~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftInsert),
		"\x1b[5;8~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftPageDown),
		"\x1b[6;8~":  ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftPageDown),
		"\x1b[A":     ansiKeys(txkeys.KeysUp),
		"\x1b[B":     ansiKeys(txkeys.KeysDown),
		"\x1b[C":     ansiKeys(txkeys.KeysRight),
	}
}

func ansiSequenceChunk3() map[string]ANSISequence {
	return map[string]ANSISequence{
		"\x1b[D":    ansiKeys(txkeys.KeysLeft),
		"\x1b[H":    ansiKeys(txkeys.KeysHome),
		"\x1b[F":    ansiKeys(txkeys.KeysEnd),
		"\x1bOA":    ansiKeys(txkeys.KeysUp),
		"\x1bOB":    ansiKeys(txkeys.KeysDown),
		"\x1bOC":    ansiKeys(txkeys.KeysRight),
		"\x1bOD":    ansiKeys(txkeys.KeysLeft),
		"\x1bOF":    ansiKeys(txkeys.KeysEnd),
		"\x1bOH":    ansiKeys(txkeys.KeysHome),
		"\x1b[1;2A": ansiKeys(txkeys.KeysShiftUp),
		"\x1b[1;2B": ansiKeys(txkeys.KeysShiftDown),
		"\x1b[1;2C": ansiKeys(txkeys.KeysShiftRight),
		"\x1b[1;2D": ansiKeys(txkeys.KeysShiftLeft),
		"\x1b[1;2F": ansiKeys(txkeys.KeysShiftEnd),
		"\x1b[1;2H": ansiKeys(txkeys.KeysShiftHome),
		"\x1b[a":    ansiKeys(txkeys.KeysShiftUp),
		"\x1b[b":    ansiKeys(txkeys.KeysShiftDown),
		"\x1b[c":    ansiKeys(txkeys.KeysShiftRight),
		"\x1b[d":    ansiKeys(txkeys.KeysShiftLeft),
		"\x1b[7$":   ansiKeys(txkeys.KeysShiftHome),
		"\x1b[8$":   ansiKeys(txkeys.KeysShiftEnd),
		"\x1b[1;3A": ansiKeys(txkeys.KeysEscape, txkeys.KeysUp),
		"\x1b[1;3B": ansiKeys(txkeys.KeysEscape, txkeys.KeysDown),
		"\x1b[1;3C": ansiKeys(txkeys.KeysEscape, txkeys.KeysRight),
		"\x1b[1;3D": ansiKeys(txkeys.KeysEscape, txkeys.KeysLeft),
		"\x1b[1;3F": ansiKeys(txkeys.KeysEscape, txkeys.KeysEnd),
		"\x1b[1;3H": ansiKeys(txkeys.KeysEscape, txkeys.KeysHome),
		"\x1b[1;4A": ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftUp),
		"\x1b[1;4B": ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftDown),
		"\x1b[1;4C": ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftRight),
		"\x1b[1;4D": ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftLeft),
		"\x1b[1;4F": ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftEnd),
		"\x1b[1;4H": ansiKeys(txkeys.KeysEscape, txkeys.KeysShiftHome),
		"\x1b[1;5A": ansiKeys(txkeys.KeysControlUp),
		"\x1b[1;5B": ansiKeys(txkeys.KeysControlDown),
		"\x1b[1;5C": ansiKeys(txkeys.KeysControlRight),
		"\x1b[1;5D": ansiKeys(txkeys.KeysControlLeft),
		"\x1bf":     ansiKeys(txkeys.KeysControlRight),
		"\x1bb":     ansiKeys(txkeys.KeysControlLeft),
		"\x1b[1;5F": ansiKeys(txkeys.KeysControlEnd),
		"\x1b[1;5H": ansiKeys(txkeys.KeysControlHome),
		"\x1b[7^":   ansiKeys(txkeys.KeysControlEnd),
		"\x1b[8^":   ansiKeys(txkeys.KeysControlHome),
		"\x1b[5A":   ansiKeys(txkeys.KeysControlUp),
		"\x1b[5B":   ansiKeys(txkeys.KeysControlDown),
		"\x1b[5C":   ansiKeys(txkeys.KeysControlRight),
		"\x1b[5D":   ansiKeys(txkeys.KeysControlLeft),
		"\x1bOa":    ansiKeys(txkeys.KeysControlUp),
		"\x1bOb":    ansiKeys(txkeys.KeysControlUp),
		"\x1bOc":    ansiKeys(txkeys.KeysControlRight),
		"\x1bOd":    ansiKeys(txkeys.KeysControlLeft),
		"\x1b[1;6A": ansiKeys(txkeys.KeysControlShiftUp),
		"\x1b[1;6B": ansiKeys(txkeys.KeysControlShiftDown),
		"\x1b[1;6C": ansiKeys(txkeys.KeysControlShiftRight),
		"\x1b[1;6D": ansiKeys(txkeys.KeysControlShiftLeft),
		"\x1b[1;6F": ansiKeys(txkeys.KeysControlShiftEnd),
		"\x1b[1;6H": ansiKeys(txkeys.KeysControlShiftHome),
		"\x1b[1;7A": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlUp),
		"\x1b[1;7B": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlDown),
		"\x1b[1;7C": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlRight),
		"\x1b[1;7D": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlLeft),
		"\x1b[1;7F": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlEnd),
		"\x1b[1;7H": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlHome),
		"\x1b[1;8A": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftUp),
		"\x1b[1;8B": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftDown),
		"\x1b[1;8C": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftRight),
		"\x1b[1;8D": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftLeft),
		"\x1b[1;8F": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftEnd),
		"\x1b[1;8H": ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShiftHome),
		"\x1b[1;9A": ansiKeys(txkeys.KeysEscape, txkeys.KeysUp),
		"\x1b[1;9B": ansiKeys(txkeys.KeysEscape, txkeys.KeysDown),
		"\x1b[1;9C": ansiKeys(txkeys.KeysEscape, txkeys.KeysRight),
		"\x1b[1;9D": ansiKeys(txkeys.KeysEscape, txkeys.KeysLeft),
		"\x1b[1;5p": ansiKeys(txkeys.KeysControl0),
		"\x1b[1;5q": ansiKeys(txkeys.KeysControl1),
		"\x1b[1;5r": ansiKeys(txkeys.KeysControl2),
		"\x1b[1;5s": ansiKeys(txkeys.KeysControl3),
		"\x1b[1;5t": ansiKeys(txkeys.KeysControl4),
		"\x1b[1;5u": ansiKeys(txkeys.KeysControl5),
		"\x1b[1;5v": ansiKeys(txkeys.KeysControl6),
		"\x1b[1;5w": ansiKeys(txkeys.KeysControl7),
		"\x1b[1;5x": ansiKeys(txkeys.KeysControl8),
		"\x1b[1;5y": ansiKeys(txkeys.KeysControl9),
		"\x1b[1;6p": ansiKeys(txkeys.KeysControlShift0),
		"\x1b[1;6q": ansiKeys(txkeys.KeysControlShift1),
	}
}

func ansiSequenceChunk4() map[string]ANSISequence {
	return map[string]ANSISequence{
		"\x1b[1;6r":   ansiKeys(txkeys.KeysControlShift2),
		"\x1b[1;6s":   ansiKeys(txkeys.KeysControlShift3),
		"\x1b[1;6t":   ansiKeys(txkeys.KeysControlShift4),
		"\x1b[1;6u":   ansiKeys(txkeys.KeysControlShift5),
		"\x1b[1;6v":   ansiKeys(txkeys.KeysControlShift6),
		"\x1b[1;6w":   ansiKeys(txkeys.KeysControlShift7),
		"\x1b[1;6x":   ansiKeys(txkeys.KeysControlShift8),
		"\x1b[1;6y":   ansiKeys(txkeys.KeysControlShift9),
		"\x1b[1;7p":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl0),
		"\x1b[1;7q":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl1),
		"\x1b[1;7r":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl2),
		"\x1b[1;7s":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl3),
		"\x1b[1;7t":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl4),
		"\x1b[1;7u":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl5),
		"\x1b[1;7v":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl6),
		"\x1b[1;7w":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl7),
		"\x1b[1;7x":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl8),
		"\x1b[1;7y":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControl9),
		"\x1b[1;8p":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift0),
		"\x1b[1;8q":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift1),
		"\x1b[1;8r":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift2),
		"\x1b[1;8s":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift3),
		"\x1b[1;8t":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift4),
		"\x1b[1;8u":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift5),
		"\x1b[1;8v":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift6),
		"\x1b[1;8w":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift7),
		"\x1b[1;8x":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift8),
		"\x1b[1;8y":   ansiKeys(txkeys.KeysEscape, txkeys.KeysControlShift9),
		"\x1bOj":      ansiText("*"),
		"\x1bOk":      ansiText("+"),
		"\x1bOm":      ansiText("-"),
		"\x1bOn":      ansiText("."),
		"\x1bOo":      ansiText("/"),
		"\x1bOp":      ansiText("0"),
		"\x1bOq":      ansiText("1"),
		"\x1bOr":      ansiText("2"),
		"\x1bOs":      ansiText("3"),
		"\x1bOt":      ansiText("4"),
		"\x1bOu":      ansiText("5"),
		"\x1bOv":      ansiText("6"),
		"\x1bOw":      ansiText("7"),
		"\x1bOx":      ansiText("8"),
		"\x1bOy":      ansiText("9"),
		"\x1bOM":      ansiKeys(txkeys.KeysEnter),
		"\x1b§":       ansiText("§"),
		"\x1b1":       ansiText("¡"),
		"\x1b2":       ansiText("™"),
		"\x1b3":       ansiText("£"),
		"\x1b4":       ansiText("¢"),
		"\x1b5":       ansiText("∞"),
		"\x1b6":       ansiText("§"),
		"\x1b7":       ansiText("¶"),
		"\x1b8":       ansiText("•"),
		"\x1b9":       ansiText("ª"),
		"\x1b0":       ansiText("º"),
		"\x1b-":       ansiText("–"),
		"\x1b=":       ansiText("≠"),
		"\x1b[167;5u": ansiText("0"),
		"\x1b[E":      IgnoreSequence,
		"\x1b[G":      IgnoreSequence,
		"\x1b[3;13~":  IgnoreSequence,
		"\x1b[1;13H":  IgnoreSequence,
		"\x1b[1;13F":  IgnoreSequence,
		"\x1b[5;13~":  IgnoreSequence,
		"\x1b[6;13~":  IgnoreSequence,
		"\x1b[49;13u": IgnoreSequence,
		"\x1b[50;13u": IgnoreSequence,
		"\x1b[51;13u": IgnoreSequence,
		"\x1b[52;13u": IgnoreSequence,
		"\x1b[53;13u": IgnoreSequence,
		"\x1b[54;13u": IgnoreSequence,
		"\x1b[55;13u": IgnoreSequence,
		"\x1b[56;13u": IgnoreSequence,
		"\x1b[57;13u": IgnoreSequence,
		"\x1b[48;13u": IgnoreSequence,
		"\x1b[45;13u": IgnoreSequence,
		"\x1b[61;13u": IgnoreSequence,
		"\x1b[91;13u": IgnoreSequence,
		"\x1b[93;13u": IgnoreSequence,
		"\x1b[92;13u": IgnoreSequence,
		"\x1b[39;13u": IgnoreSequence,
		"\x1b[59;13u": IgnoreSequence,
		"\x1b[47;13u": IgnoreSequence,
		"\x1b[46;13u": IgnoreSequence,
		// MARK: end ansi-sequences
	}
}

// SyncStart is the escape sequence that begins a synchronised update
// (SYNC_START in the Python module).
const SyncStart = "\x1b[?2026h"

// SyncEnd is the escape sequence that ends a synchronised update
// (SYNC_END in the Python module).
const SyncEnd = "\x1b[?2026l"

// SetPointerShape generates an escape sequence to set the pointer (cursor)
// shape using the Kitty protocol.
//
// shape is the pointer shape name (e.g. "default", "pointer", "text",
// "crosshair", etc.). The returned sequence is ESC ] 22 ; <shape> BEL.
//
// See: https://sw.kovidgoyal.net/kitty/pointer-shapes/
func SetPointerShape(shape string) string {
	return "\x1b]22;" + shape + "\x07"
}

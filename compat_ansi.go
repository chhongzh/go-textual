package textual

// Compatibility facade for package ansi.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txansi "github.com/chhongzh/go-textualize/ansi"
)

// ANSISequence is the Go equivalent of a value in ANSI_SEQUENCES_KEYS: either
// a tuple of Keys, a string, or the IgnoredSequence marker from the Python
// implementation.
type ANSISequence = txansi.ANSISequence

// ANSISequenceKind identifies what an ANSISequence entry represents.
type ANSISequenceKind = txansi.ANSISequenceKind

// ANSISequenceKindIgnore means the sequence should be ignored.
const ANSISequenceKindIgnore = txansi.ANSISequenceKindIgnore

// ANSISequenceKindKeys means the sequence maps to one or more Keys.
const ANSISequenceKindKeys = txansi.ANSISequenceKindKeys

// ANSISequenceKindText means the sequence maps to a replacement string
// (normally a single character) that is then processed as the key.
const ANSISequenceKindText = txansi.ANSISequenceKindText

// ANSISequencesKeys is a mapping of vt100 escape codes to Keys, replacement
// strings, or IgnoreSequence.
var ANSISequencesKeys = txansi.ANSISequencesKeys

// Alabaster is the Alabaster terminal theme (Python's _ansi_theme.ALABASTER).
var Alabaster = txansi.Alabaster

// DefaultTerminalTheme is the default terminal theme
// (Python's _ansi_theme.DEFAULT_TERMINAL_THEME).
var DefaultTerminalTheme = txansi.DefaultTerminalTheme

// IgnoreSequence marks a sequence that should be ignored (the Go equivalent
// of IGNORE_SEQUENCE in the Python module).
var IgnoreSequence = txansi.IgnoreSequence

// Monokai is the Monokai terminal theme (Python's _ansi_theme.MONOKAI).
var Monokai = txansi.Monokai

// RGB defines an RGB color.
//
// This exists mainly so that a VSCode extension can render the colors inline.
// It mirrors the rgb function in textual/_ansi_theme.py.
var RGB = txansi.RGB

// SetPointerShape generates an escape sequence to set the pointer (cursor)
// shape using the Kitty protocol.
//
// shape is the pointer shape name (e.g. "default", "pointer", "text",
// "crosshair", etc.). The returned sequence is ESC ] 22 ; <shape> BEL.
//
// See: https://sw.kovidgoyal.net/kitty/pointer-shapes/
var SetPointerShape = txansi.SetPointerShape

// SyncEnd is the escape sequence that ends a synchronised update
// (SYNC_END in the Python module).
const SyncEnd = txansi.SyncEnd

// SyncStart is the escape sequence that begins a synchronised update
// (SYNC_START in the Python module).
const SyncStart = txansi.SyncStart

package textual

// Compatibility facade for package selection.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txselection "github.com/chhongzh/go-textualize/selection"
)

// NewSelectState creates a SelectState.
var NewSelectState = txselection.NewSelectState

// NewSelection creates a Selection from optional start and end offsets.
var NewSelection = txselection.NewSelection

// SelectAll selects everything: a selection with no start or end
// (Python's SELECT_ALL).
var SelectAll = txselection.SelectAll

// SelectEnd describes the end of a select (Python's SelectEnd).
type SelectEnd = txselection.SelectEnd

// SelectStart describes the start of a select (Python's SelectStart).
type SelectStart = txselection.SelectStart

// SelectState describes the current select state (Python's SelectState).
type SelectState = txselection.SelectState

// Selection is a selected range of lines (Python's Selection NamedTuple).
//
// Start and End are character offsets within the text; nil means "start of
// text" / "end of text" respectively (Python's None).
type Selection = txselection.Selection

// SelectionFromOffsets creates a selection from two offsets, ordered so that
// the first comes before the second (Python's Selection.from_offsets).
var SelectionFromOffsets = txselection.SelectionFromOffsets

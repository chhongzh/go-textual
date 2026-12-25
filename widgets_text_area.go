package textual

import (
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcells "github.com/chhongzh/go-textualize/cells"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txkeys "github.com/chhongzh/go-textualize/keys"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txrender "github.com/chhongzh/go-textualize/render"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// textAreaHighlightQueries embeds the upstream tree-sitter highlight queries
// (Python's _HIGHLIGHTS_PATH). They are only used when a tree-sitter language
// loader has been registered (see tree_sitter.go).
//
//go:embed ref/textual/src/textual/tree-sitter/highlights/*.scm
var textAreaHighlightQueries embed.FS

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

// ValidNewlines is the set of valid line separator strings (Python's
// VALID_NEWLINES / Newline literal).
var ValidNewlines = map[string]struct{}{
	"\r\n": {},
	"\n":   {},
	"\r":   {},
}

// BuiltinLanguages lists the languages that are included in the `syntax`
// extras (Python's BUILTIN_LANGUAGES).
var BuiltinLanguages = []string{
	"python",
	"markdown",
	"json",
	"toml",
	"yaml",
	"html",
	"css",
	"javascript",
	"rust",
	"go",
	"regex",
	"sql",
	"java",
	"bash",
	"xml",
}

// The bracket pairs used for bracket matching (Python's _OPENING_BRACKETS).
var textAreaOpeningBrackets = map[string]string{"{": "}", "[": "]", "(": ")"}
var textAreaClosingBrackets = map[string]string{"}": "{", "]": "[", ")": "("}

// Tab behavior values (Python's Literal["focus", "indent"]).
const (
	TabBehaviorFocus  = "focus"
	TabBehaviorIndent = "indent"
)

// Indent type values (Python's Literal["tabs", "spaces"]).
const (
	IndentTypeTabs   = "tabs"
	IndentTypeSpaces = "spaces"
)

// TextAreaCursorBlinkInterval is the interval (in seconds) of the cursor blink
// timer.
const TextAreaCursorBlinkInterval = 0.5

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// ThemeDoesNotExistError is raised when the user tries to use a theme which
// does not exist: a theme which is not builtin, or has not been registered
// (Python's ThemeDoesNotExist).
type ThemeDoesNotExistError struct {
	Theme   string
	Message string
}

// NewThemeDoesNotExistError creates a ThemeDoesNotExistError for theme.
func NewThemeDoesNotExistError(theme string) *ThemeDoesNotExistError {
	return &ThemeDoesNotExistError{
		Theme: theme,
		Message: fmt.Sprintf(
			"%s is not a builtin theme, or it has not been registered. "+
				"To use a custom theme, register it first using `register_theme`, "+
				"then switch to that theme by setting the `TextArea.theme` attribute.",
			txpycompat.StrRepr(theme),
		),
	}
}

// Error implements the error interface.
func (e *ThemeDoesNotExistError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ThemeDoesNotExist is an alias for ThemeDoesNotExistError.
type ThemeDoesNotExist = ThemeDoesNotExistError

// LanguageDoesNotExistError is raised when the user tries to use a language
// which does not exist: a language which is not builtin, or has not been
// registered (Python's LanguageDoesNotExist).
type LanguageDoesNotExistError struct {
	Language string
	Message  string
}

// NewLanguageDoesNotExistError creates a LanguageDoesNotExistError.
func NewLanguageDoesNotExistError(language string) *LanguageDoesNotExistError {
	return &LanguageDoesNotExistError{
		Language: language,
		Message: fmt.Sprintf(
			"tree-sitter is available, but no built-in or user-registered language called %s.\n"+
				"Ensure the language is installed (e.g. `pip install tree-sitter-ruby`)\n"+
				"Falling back to plain text.",
			txpycompat.StrRepr(language),
		),
	}
}

// Error implements the error interface.
func (e *LanguageDoesNotExistError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// LanguageDoesNotExist is an alias for LanguageDoesNotExistError.
type LanguageDoesNotExist = LanguageDoesNotExistError

// HistoryException indicates misuse of the EditHistory API (Python's
// HistoryException). For example, trying to undo() an Edit that has yet to be
// done.
type HistoryException struct {
	Message string
}

// NewHistoryException creates a HistoryException.
func NewHistoryException(message string) *HistoryException {
	return &HistoryException{Message: message}
}

// Error implements the error interface.
func (e *HistoryException) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// SyntaxAwareDocumentError is the general error raised when
// SyntaxAwareDocument is used incorrectly (Python's SyntaxAwareDocumentError).
type SyntaxAwareDocumentError struct {
	Message string
}

// NewSyntaxAwareDocumentError creates a SyntaxAwareDocumentError.
func NewSyntaxAwareDocumentError(message string) *SyntaxAwareDocumentError {
	return &SyntaxAwareDocumentError{Message: message}
}

// Error implements the error interface.
func (e *SyntaxAwareDocumentError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// Location and TextAreaSelection
// ---------------------------------------------------------------------------

// Location is a (row, column) location within the document, zero-based
// (Python's Location = Tuple[int, int]). Columns are code point offsets.
type Location struct {
	Row    int
	Column int
}

// NewLocation creates a Location.
func NewLocation(row, column int) Location {
	return Location{Row: row, Column: column}
}

// Less reports whether l comes before other in Python tuple order.
func (l Location) Less(other Location) bool {
	return l.Row < other.Row || (l.Row == other.Row && l.Column < other.Column)
}

// LessEqual reports whether l comes before or equals other.
func (l Location) LessEqual(other Location) bool {
	return l.Row < other.Row || (l.Row == other.Row && l.Column <= other.Column)
}

// Greater reports whether l comes after other.
func (l Location) Greater(other Location) bool {
	return other.Less(l)
}

// GreaterEqual reports whether l comes after or equals other.
func (l Location) GreaterEqual(other Location) bool {
	return other.LessEqual(l)
}

// String returns the Python tuple representation, e.g. "(0, 0)".
func (l Location) String() string {
	return fmt.Sprintf("(%d, %d)", l.Row, l.Column)
}

// taLocationMin returns the earlier of two locations.
func taLocationMin(a, b Location) Location {
	if b.Less(a) {
		return b
	}
	return a
}

// taLocationMax returns the later of two locations.
func taLocationMax(a, b Location) Location {
	if a.Less(b) {
		return b
	}
	return a
}

// taLocationSorted returns (min, max) of two locations.
func taLocationSorted(a, b Location) (Location, Location) {
	if b.Less(a) {
		return b, a
	}
	return a, b
}

// TextAreaSelection is a range of characters within a document from a start
// point to the end point (Python's textual.document._document.Selection).
//
// The location of the cursor is always considered to be the End point of the
// selection. The selection is inclusive of the Start point and exclusive of the
// End point.
type TextAreaSelection struct {
	// Start is the start location of the selection.
	Start Location
	// End is the end location of the selection.
	End Location
}

// NewTextAreaSelection creates a selection from a start and end location.
func NewTextAreaSelection(start, end Location) TextAreaSelection {
	return TextAreaSelection{Start: start, End: end}
}

// TextAreaSelectionCursor creates a selection with the same start and end
// point - a "cursor" (Python's Selection.cursor).
func TextAreaSelectionCursor(location Location) TextAreaSelection {
	return TextAreaSelection{Start: location, End: location}
}

// IsEmpty reports whether the selection has 0 width, i.e. it's just a cursor.
func (s TextAreaSelection) IsEmpty() bool {
	return s.Start == s.End
}

// ContainsLine reports whether the given line is within the selection.
func (s TextAreaSelection) ContainsLine(y int) bool {
	top, bottom := s.Start.Row, s.End.Row
	if bottom < top {
		top, bottom = bottom, top
	}
	return y >= top && y <= bottom
}

// Sorted returns the selection locations in ascending order.
func (s TextAreaSelection) Sorted() (Location, Location) {
	return taLocationSorted(s.Start, s.End)
}

// Min returns the earlier of the selection locations (Python's min(*selection)).
func (s TextAreaSelection) Min() Location { return taLocationMin(s.Start, s.End) }

// Max returns the later of the selection locations (Python's max(*selection)).
func (s TextAreaSelection) Max() Location { return taLocationMax(s.Start, s.End) }

// String returns a Python-style representation.
func (s TextAreaSelection) String() string {
	return fmt.Sprintf("Selection(start=%s, end=%s)", s.Start, s.End)
}

// ---------------------------------------------------------------------------
// Highlight
// ---------------------------------------------------------------------------

// StartColumn is the starting column of a syntax highlight.
type StartColumn = int

// EndColumn is the optional ending column of a syntax highlight (Python's
// Optional[int]; nil means None).
type EndColumn = *int

// HighlightName is the name of a syntax highlight capture.
type HighlightName = string

// TextAreaHighlight represents a syntax highlight within one line (Python's
// Highlight = Tuple[StartColumn, EndColumn, HighlightName]). It is named
// TextAreaHighlight because the package already has a Highlight function
// (highlight.go).
type TextAreaHighlight struct {
	Start StartColumn
	End   EndColumn
	Name  HighlightName
}

// TextAreaLanguage is a container for a language which has been registered
// with the TextArea (Python's TextAreaLanguage dataclass).
type TextAreaLanguage struct {
	// Name is the name of the language.
	Name string
	// Language is the tree-sitter language object if it has been overridden,
	// or nil if it is a built-in language.
	Language any
	// HighlightQuery is the tree-sitter highlight query to use for syntax
	// highlighting.
	HighlightQuery string
}

// NewTextAreaLanguage creates a TextAreaLanguage.
func NewTextAreaLanguage(name string, language any, highlightQuery string) TextAreaLanguage {
	return TextAreaLanguage{Name: name, Language: language, HighlightQuery: highlightQuery}
}

// ---------------------------------------------------------------------------
// EditResult
// ---------------------------------------------------------------------------

// EditResult contains information about an edit that has occurred (Python's
// EditResult).
type EditResult struct {
	// EndLocation is the new end Location after the edit is complete.
	EndLocation Location
	// ReplacedText is the text that was replaced.
	ReplacedText string
}

// ---------------------------------------------------------------------------
// DocumentBase
// ---------------------------------------------------------------------------

// DocumentBase describes the minimum functionality a Document implementation
// must provide in order to be used by the TextArea widget (Python's
// DocumentBase ABC).
//
// Go has no `__getitem__`, so line access is exposed through At(index)
// (Python's document[index]); optional query arguments use pointers.
type DocumentBase interface {
	// ReplaceRange replaces the text at the given range and returns the edit
	// result.
	ReplaceRange(start, end Location, text string) EditResult
	// Text returns the text from the document as a string.
	Text() string
	// Newline returns the line separator used in the document.
	Newline() string
	// Lines returns the lines of the document as a list of strings, without
	// newline characters.
	Lines() []string
	// GetLine returns the line with the given index from the document.
	GetLine(index int) string
	// At returns the content of a line (Python's document[index]).
	At(index int) string
	// GetTextRange gets the text that falls between the start and end
	// locations.
	GetTextRange(start, end Location) string
	// GetSize gets the size of the document.
	GetSize(indentWidth int) txgeom.Size
	// QuerySyntaxTree queries the tree-sitter syntax tree. The default
	// implementation returns an empty map.
	QuerySyntaxTree(query any, startPoint, endPoint *Location) map[string][]SyntaxNode
	// PrepareQuery prepares a tree-sitter query for later execution.
	PrepareQuery(query string) any
	// LineCount returns the number of lines in the document.
	LineCount() int
	// Start returns the location of the start of the document (0, 0).
	Start() Location
	// End returns the location of the end of the document.
	End() Location
}

// SyntaxNode is a node captured by a tree-sitter highlight query (Python's
// tree_sitter.Node).
//
// Only the node's start and end points are required for syntax highlighting;
// they are (row, byte column) pairs, as in tree-sitter.
type SyntaxNode interface {
	StartPoint() (row, column int)
	EndPoint() (row, column int)
}

// ---------------------------------------------------------------------------
// String helpers
// ---------------------------------------------------------------------------

// taRuneLen returns the number of code points in s (Python's len(str)).
func taRuneLen(s string) int { return utf8.RuneCountInString(s) }

// taRuneSlice implements Python's s[start:end] for a step of 1 (negative
// indices supported; out-of-range bounds are clamped).
func taRuneSlice(s string, start, end int) string {
	runes := []rune(s)
	n := len(runes)
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += n
		if end < 0 {
			end = 0
		}
	}
	if start > n {
		start = n
	}
	if end > n {
		end = n
	}
	if end < start {
		return ""
	}
	return string(runes[start:end])
}

// taRuneSliceFrom implements Python's s[start:].
func taRuneSliceFrom(s string, start int) string {
	return taRuneSlice(s, start, taRuneLen(s))
}

// taRuneAt returns the single-character string at code point index, or "" when
// the index is out of range.
func taRuneAt(s string, index int) string {
	runes := []rune(s)
	if index < 0 || index >= len(runes) {
		return ""
	}
	return string(runes[index])
}

// taSliceReplace emulates Python slice assignment `s[start:end] = replacement`
// for a slice of values.
func taSliceReplace[T any](s []T, start, end int, replacement []T) []T {
	n := len(s)
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += n
		if end < 0 {
			end = 0
		}
	}
	if start > n {
		start = n
	}
	if end > n {
		end = n
	}
	if end < start {
		end = start
	}
	result := make([]T, 0, start+len(replacement)+(n-end))
	result = append(result, s[:start]...)
	result = append(result, replacement...)
	result = append(result, s[end:]...)
	return result
}

// taStringSlice emulates Python's list slice s[start:end] on a string slice.
func taStringSlice(s []string, start, end int) []string {
	n := len(s)
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += n
		if end < 0 {
			end = 0
		}
	}
	if start > n {
		start = n
	}
	if end > n {
		end = n
	}
	if end < start {
		end = start
	}
	return s[start:end]
}

// taIsWordRune reports whether r is a Python regular expression `\w` character
// (Unicode alphanumerics plus underscore).
func taIsWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// taWordBoundaries returns the positions at which Python's regular expression
// `(?<=\W)(?=\w)|(?<=\w)(?=\W)` matches in s.
//
// The former lookahead/lookbehind pattern matches a zero-width position
// between two adjacent characters whose word-ness differs; since Go's regexp
// package does not support lookaround the positions are computed directly.
// Positions are code point indices.
func taWordBoundaries(s string) []int {
	runes := []rune(s)
	boundaries := make([]int, 0)
	for index := 1; index < len(runes); index++ {
		if taIsWordRune(runes[index-1]) != taIsWordRune(runes[index]) {
			boundaries = append(boundaries, index)
		}
	}
	return boundaries
}

// taRStripSpace removes trailing characters for which Python's str.isspace
// is true (Python's str.rstrip() with no arguments).
func taRStripSpace(s string) string {
	runes := []rune(s)
	end := len(runes)
	for end > 0 && pyIsSpace(runes[end-1]) {
		end--
	}
	return string(runes[:end])
}

// taLStripSpace removes leading characters for which Python's str.isspace is
// true (Python's str.lstrip() with no arguments), returning the stripped
// string and the number of removed code points.
func taLStripSpace(s string) (string, int) {
	runes := []rune(s)
	start := 0
	for start < len(runes) && pyIsSpace(runes[start]) {
		start++
	}
	return string(runes[start:]), start
}

// taIsPrintableString reports whether s is a Python `str.isprintable()` string
// (the empty string is printable, as in Python).
func taIsPrintableString(s string) bool {
	return txkeys.IsPrintableString(s)
}

// taSliceLines splits text using Python's str.splitlines(keepends=False).
func taSliceLines(text string) []string {
	return txselection.SelectionSplitLines(text)
}

// taEndsWithNewline reports whether text ends with one of VALID_NEWLINES.
func taEndsWithNewline(text string) bool {
	return strings.HasSuffix(text, "\n") || strings.HasSuffix(text, "\r")
}

// taExpandTabs expands tabs in s the same way as Python's str.expandtabs:
// columns count code points, and tabs advance to the next multiple of tabSize.
func taExpandTabs(s string, tabSize int) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	if tabSize <= 0 {
		tabSize = 8
	}
	var builder strings.Builder
	column := 0
	for _, r := range s {
		switch r {
		case '\t':
			spaces := tabSize - (column % tabSize)
			builder.WriteString(strings.Repeat(" ", spaces))
			column += spaces
		case '\n', '\r':
			builder.WriteRune(r)
			column = 0
		default:
			builder.WriteRune(r)
			column++
		}
	}
	return builder.String()
}

// taBisectLeft returns the index of the first element >= value (Python's
// bisect.bisect_left).
func taBisectLeft(sequence []int, value int) int {
	return sort.SearchInts(sequence, value)
}

// taBisectRight returns the index of the first element > value (Python's
// bisect.bisect_right / bisect).
func taBisectRight(sequence []int, value int) int {
	return sort.Search(len(sequence), func(index int) bool { return sequence[index] > value })
}

// taIndexInt locates the leftmost item in sequence equal to value via
// bisection, returning -1 when not found (Python's DocumentNavigator index()).
func taIndexInt(sequence []int, value int) int {
	insertIndex := taBisectLeft(sequence, value)
	if insertIndex != len(sequence) && sequence[insertIndex] == value {
		return insertIndex
	}
	return -1
}

// ---------------------------------------------------------------------------
// Document
// ---------------------------------------------------------------------------

// documentDetectNewlineStyle returns the newline type used in text (Python's
// _detect_newline_style).
func documentDetectNewlineStyle(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	if strings.Contains(text, "\n") {
		return "\n"
	}
	if strings.Contains(text, "\r") {
		return "\r"
	}
	return "\n"
}

// Document is a document which can be opened in a TextArea (Python's
// textual.document._document.Document).
type Document struct {
	newline string
	lines   []string
}

// NewDocument creates a Document from text (Python's Document(text)).
func NewDocument(text string) *Document {
	document := &Document{newline: documentDetectNewlineStyle(text)}
	document.lines = taSliceLines(text)
	if taEndsWithNewline(text) || text == "" {
		document.lines = append(document.lines, "")
	}
	return document
}

// ensureDocumentBaseCompile asserts that *Document implements DocumentBase.
var _ DocumentBase = (*Document)(nil)

// Lines returns the document as a list of strings, where each string
// represents a line (Python's Document.lines).
func (d *Document) Lines() []string { return d.lines }

// Text returns the text from the document (Python's Document.text).
func (d *Document) Text() string { return strings.Join(d.lines, d.newline) }

// Newline returns the newline used in this document (Python's Document.newline).
func (d *Document) Newline() string { return d.newline }

// GetSize returns the Size of the document, taking into account the tab
// rendering width (Python's Document.get_size).
func (d *Document) GetSize(tabWidth int) txgeom.Size {
	maxCellLength := 0
	for _, line := range d.lines {
		cellLength := txcells.CellLen(taExpandTabs(line, tabWidth))
		if cellLength > maxCellLength {
			maxCellLength = cellLength
		}
	}
	return txgeom.Size{Width: maxCellLength, Height: len(d.lines)}
}

// ReplaceRange replaces text at the given range (Python's
// Document.replace_range). This is the only method by which a document may be
// updated.
func (d *Document) ReplaceRange(start, end Location, text string) EditResult {
	top, bottom := taLocationSorted(start, end)
	topRow, topColumn := top.Row, top.Column
	bottomRow, bottomColumn := bottom.Row, bottom.Column

	insertLines := taSliceLines(text)
	if taEndsWithNewline(text) {
		// Special case where a single newline character is inserted.
		insertLines = append(insertLines, "")
	}

	lines := d.lines

	replacedText := d.GetTextRange(top, bottom)
	afterSelection := ""
	if bottomRow < len(lines) {
		afterSelection = taRuneSliceFrom(lines[bottomRow], bottomColumn)
	}

	beforeSelection := ""
	if topRow < len(lines) {
		beforeSelection = taRuneSlice(lines[topRow], 0, topColumn)
	}

	destinationColumn := taRuneLen(beforeSelection)
	if len(insertLines) > 0 {
		if len(insertLines) == 1 {
			destinationColumn += taRuneLen(insertLines[0])
		} else {
			destinationColumn = taRuneLen(insertLines[len(insertLines)-1])
		}
		insertLines[0] = beforeSelection + insertLines[0]
		insertLines[len(insertLines)-1] = insertLines[len(insertLines)-1] + afterSelection
	} else {
		insertLines = []string{beforeSelection + afterSelection}
	}

	d.lines = taSliceReplace(lines, topRow, bottomRow+1, insertLines)
	destinationRow := topRow + len(insertLines) - 1
	return EditResult{
		EndLocation:  Location{Row: destinationRow, Column: destinationColumn},
		ReplacedText: replacedText,
	}
}

// GetTextRange gets the text that falls between the start and end locations,
// including the appropriate line separator characters (Python's
// Document.get_text_range).
func (d *Document) GetTextRange(start, end Location) string {
	if start == end {
		return ""
	}
	top, bottom := taLocationSorted(start, end)
	topRow, topColumn := top.Row, top.Column
	bottomRow, bottomColumn := bottom.Row, bottom.Column
	lines := d.lines
	if topRow == bottomRow {
		return taRuneSlice(lines[topRow], topColumn, bottomColumn)
	}
	startLine := lines[topRow]
	endLine := ""
	if bottomRow <= d.LineCount()-1 {
		endLine = lines[bottomRow]
	}
	var builder strings.Builder
	builder.WriteString(taRuneSliceFrom(startLine, topColumn))
	for row := topRow + 1; row < bottomRow; row++ {
		builder.WriteString(d.newline)
		builder.WriteString(lines[row])
	}
	if bottomRow < d.LineCount() {
		builder.WriteString(d.newline)
		builder.WriteString(taRuneSlice(endLine, 0, bottomColumn))
	}
	return builder.String()
}

// LineCount returns the number of lines in the document (Python's
// Document.line_count).
func (d *Document) LineCount() int { return len(d.lines) }

// Start returns the location of the start of the document (Python's
// Document.start).
func (d *Document) Start() Location { return Location{Row: 0, Column: 0} }

// End returns the location of the end of the document (Python's Document.end).
func (d *Document) End() Location {
	lastLine := d.lines[len(d.lines)-1]
	return Location{Row: d.LineCount() - 1, Column: taRuneLen(lastLine)}
}

// GetIndexFromLocation returns the index from the document's text for a
// location (Python's Document.get_index_from_location).
func (d *Document) GetIndexFromLocation(location Location) int {
	row, column := location.Row, location.Column
	index := row*len(d.newline) + column
	for lineIndex := 0; lineIndex < row; lineIndex++ {
		index += taRuneLen(d.GetLine(lineIndex))
	}
	return index
}

// GetLocationFromIndex returns the location for a code point index in the
// document's text (Python's Document.get_location_from_index).
func (d *Document) GetLocationFromIndex(index int) (Location, error) {
	errorMessage := fmt.Sprintf("Index %d does not correspond to a location in the document.", index)
	if index < 0 || index > taRuneLen(d.Text()) {
		return Location{}, fmt.Errorf("%s", errorMessage)
	}
	columnIndex := 0
	newlineLength := len(d.newline)
	for lineIndex := 0; lineIndex < d.LineCount(); lineIndex++ {
		nextColumnIndex := columnIndex + taRuneLen(d.GetLine(lineIndex)) + newlineLength
		if index < nextColumnIndex {
			return Location{Row: lineIndex, Column: index - columnIndex}, nil
		} else if index == nextColumnIndex {
			return Location{Row: lineIndex + 1, Column: 0}, nil
		}
		columnIndex = nextColumnIndex
	}
	return Location{}, fmt.Errorf("%s", errorMessage)
}

// GetLine returns the line with the given index from the document (Python's
// Document.get_line).
func (d *Document) GetLine(index int) string {
	return d.At(index)
}

// At returns the content of a line as a string, excluding newline characters
// (Python's Document.__getitem__). Negative indices count from the end; an
// out-of-range index panics, mirroring Python's IndexError.
func (d *Document) At(index int) string {
	if index < 0 {
		index += len(d.lines)
	}
	if index < 0 || index >= len(d.lines) {
		panic(fmt.Sprintf("textual: Document index out of range: %d", index))
	}
	return d.lines[index]
}

// QuerySyntaxTree queries the tree-sitter syntax tree; the default
// implementation always returns an empty map (Python's
// DocumentBase.query_syntax_tree).
func (d *Document) QuerySyntaxTree(_ any, _, _ *Location) map[string][]SyntaxNode {
	return map[string][]SyntaxNode{}
}

// PrepareQuery returns nil for a plain Document (Python's
// DocumentBase.prepare_query).
func (d *Document) PrepareQuery(_ string) any { return nil }

// ---------------------------------------------------------------------------
// SyntaxAwareDocument
// ---------------------------------------------------------------------------

// SyntaxAwareDocument is a subclass of Document which also maintains a
// tree-sitter syntax tree when the document is edited (Python's
// SyntaxAwareDocument).
//
// The Go port has no tree-sitter binding (see tree_sitter.go); a syntax aware
// document therefore keeps its document text and language but cannot produce
// highlight captures. PrepareQuery returns nil (no highlight query) unless a
// custom implementation embeds SyntaxAwareDocument and overrides it.
type SyntaxAwareDocument struct {
	*Document
	// Language is the tree-sitter Language object (Python's language).
	Language any
}

// NewSyntaxAwareDocument creates a SyntaxAwareDocument (Python's
// SyntaxAwareDocument(text, language)). It returns a
// *SyntaxAwareDocumentError when tree-sitter is not available, mirroring
// Python's RuntimeError.
func NewSyntaxAwareDocument(text string, language any) (*SyntaxAwareDocument, error) {
	if !TreeSitter {
		return nil, NewSyntaxAwareDocumentError("SyntaxAwareDocument unavailable - tree-sitter is not installed.")
	}
	return &SyntaxAwareDocument{Document: NewDocument(text), Language: language}, nil
}

// PrepareQuery prepares a tree-sitter query. Because no tree-sitter binding is
// available in this port, it returns nil.
func (d *SyntaxAwareDocument) PrepareQuery(_ string) any { return nil }

// QuerySyntaxTree queries the tree-sitter syntax tree (Python's
// SyntaxAwareDocument.query_syntax_tree). Without a tree-sitter binding it
// returns an empty map.
func (d *SyntaxAwareDocument) QuerySyntaxTree(_ any, _, _ *Location) map[string][]SyntaxNode {
	return map[string][]SyntaxNode{}
}

// ReplaceRange edits the document and updates the syntax tree (Python's
// SyntaxAwareDocument.replace_range). Without a tree-sitter binding only the
// document text is updated.
func (d *SyntaxAwareDocument) ReplaceRange(start, end Location, text string) EditResult {
	return d.Document.ReplaceRange(start, end, text)
}

// ---------------------------------------------------------------------------
// Edit
// ---------------------------------------------------------------------------

// Edit implements the Undoable protocol to replace text at some range within
// a document (Python's textual.document._edit.Edit).
type Edit struct {
	// Text is the text to insert. An empty string is equivalent to deletion.
	Text string
	// FromLocation is the start location of the insert.
	FromLocation Location
	// ToLocation is the end location of the insert.
	ToLocation Location
	// MaintainSelectionOffset indicates that the selection will maintain its
	// offset to the replacement range.
	MaintainSelectionOffset bool

	// OriginalSelection is the Selection when the edit was originally
	// performed, to be restored on undo (Python's _original_selection).
	OriginalSelection *TextAreaSelection
	// UpdatedSelection is where the selection should move to after the replace
	// happens (Python's _updated_selection).
	UpdatedSelection *TextAreaSelection
	// Result is the result of doing the edit (Python's _edit_result).
	Result *EditResult
}

// NewEdit creates an Edit.
func NewEdit(text string, fromLocation, toLocation Location, maintainSelectionOffset bool) *Edit {
	return &Edit{
		Text:                    text,
		FromLocation:            fromLocation,
		ToLocation:              toLocation,
		MaintainSelectionOffset: maintainSelectionOffset,
	}
}

// Top returns the Location impacted by this edit that is nearest the start of
// the document.
func (e *Edit) Top() Location {
	return taLocationMin(e.FromLocation, e.ToLocation)
}

// Bottom returns the Location impacted by this edit that is nearest the end of
// the document.
func (e *Edit) Bottom() Location {
	return taLocationMax(e.FromLocation, e.ToLocation)
}

// Do performs the edit operation (Python's Edit.do).
//
// recordSelection (default true) records the current selection in the
// TextArea so that it may be restored if this Edit is undone in the future.
func (e *Edit) Do(textArea *TextArea, recordSelection ...bool) EditResult {
	record := true
	if len(recordSelection) > 0 {
		record = recordSelection[0]
	}
	if record {
		selection := textArea.Selection()
		e.OriginalSelection = &selection
	}

	text := e.Text
	bottom := e.Bottom()
	editBottomRow, editBottomColumn := bottom.Row, bottom.Column

	selection := textArea.Selection()
	selectionStartRow, selectionStartColumn := selection.Start.Row, selection.Start.Column
	selectionEndRow, selectionEndColumn := selection.End.Row, selection.End.Column

	editResult := textArea.Document.ReplaceRange(e.Top(), bottom, text)
	newEditToRow, newEditToColumn := editResult.EndLocation.Row, editResult.EndLocation.Column

	columnOffset := newEditToColumn - editBottomColumn
	targetSelectionStartColumn := selectionStartColumn
	if editBottomRow == selectionStartRow && editBottomColumn <= selectionStartColumn {
		targetSelectionStartColumn = selectionStartColumn + columnOffset
	}
	targetSelectionEndColumn := selectionEndColumn
	if editBottomRow == selectionEndRow && editBottomColumn <= selectionEndColumn {
		targetSelectionEndColumn = selectionEndColumn + columnOffset
	}

	rowOffset := newEditToRow - editBottomRow
	targetSelectionStartRow := selectionStartRow
	if editBottomRow <= selectionStartRow {
		targetSelectionStartRow = selectionStartRow + rowOffset
	}
	targetSelectionEndRow := selectionEndRow
	if editBottomRow <= selectionEndRow {
		targetSelectionEndRow = selectionEndRow + rowOffset
	}

	if e.MaintainSelectionOffset {
		updated := NewTextAreaSelection(
			Location{Row: targetSelectionStartRow, Column: targetSelectionStartColumn},
			Location{Row: targetSelectionEndRow, Column: targetSelectionEndColumn},
		)
		e.UpdatedSelection = &updated
	} else {
		updated := TextAreaSelectionCursor(editResult.EndLocation)
		e.UpdatedSelection = &updated
	}

	result := editResult
	e.Result = &result
	return editResult
}

// Undo undoes the edit operation (Python's Edit.undo).
func (e *Edit) Undo(textArea *TextArea) EditResult {
	replacedText := e.Result.ReplacedText
	editEnd := e.Result.EndLocation

	// Replace the span of the edit with the text that was originally there.
	undoEditResult := textArea.Document.ReplaceRange(e.Top(), editEnd, replacedText)
	e.UpdatedSelection = e.OriginalSelection
	return undoEditResult
}

// After is a hook for running code after an Edit has been performed via Do
// and side effects such as re-wrapping the document and refreshing the display
// have completed (Python's Edit.after).
func (e *Edit) After(textArea *TextArea) {
	if e.UpdatedSelection != nil {
		_ = textArea.SetSelection(*e.UpdatedSelection)
	}
	textArea.RecordCursorWidth()
}

// ---------------------------------------------------------------------------
// EditHistory
// ---------------------------------------------------------------------------

// editHistoryBatch is a batch (checkpoint) of edits.
type editHistoryBatch = []*Edit

// EditHistory manages batching/checkpointing of Edits into groups that can be
// undone/redone in the TextArea (Python's EditHistory).
type EditHistory struct {
	// MaxCheckpoints is the maximum number of undo history checkpoints to
	// retain.
	MaxCheckpoints int
	// CheckpointTimer is the maximum number of seconds since last edit until a
	// new batch is created.
	CheckpointTimer float64
	// CheckpointMaxCharacters is the maximum number of characters that can
	// appear in a batch before a new batch is formed.
	CheckpointMaxCharacters int

	lastEditTime       float64
	characterCount     int
	forceEndBatch      bool
	previouslyReplaced bool
	undoStack          []editHistoryBatch
	redoStack          []editHistoryBatch
}

// NewEditHistory creates an EditHistory (Python's EditHistory dataclass).
func NewEditHistory(maxCheckpoints int, checkpointTimer float64, checkpointMaxCharacters int) *EditHistory {
	if maxCheckpoints < 0 {
		panic("textual: EditHistory maxCheckpoints must be non-negative")
	}
	return &EditHistory{
		MaxCheckpoints:          maxCheckpoints,
		CheckpointTimer:         checkpointTimer,
		CheckpointMaxCharacters: checkpointMaxCharacters,
		lastEditTime:            GetTime(),
	}
}

// Record records an Edit so that it may be undone and redone (Python's
// EditHistory.record).
//
// It returns a *HistoryException when the edit has not been performed with
// Edit.Do yet. Recording an edit that neither inserts nor replaces text is a
// no-op.
func (h *EditHistory) Record(edit *Edit) error {
	editResult := edit.Result
	if editResult == nil {
		return NewHistoryException("Cannot add an edit to history before it has been performed using `Edit.do`.")
	}

	if edit.Text == "" && editResult.ReplacedText == "" {
		return nil
	}

	isReplacement := editResult.ReplacedText != ""
	currentTime := GetTime()
	editCharacters := taRuneLen(edit.Text)
	containsNewline := strings.Contains(edit.Text, "\n") || strings.Contains(editResult.ReplacedText, "\n")

	// Determine whether to create a new batch, or add to the latest batch.
	if len(h.undoStack) == 0 ||
		h.forceEndBatch ||
		editCharacters > 1 ||
		containsNewline ||
		isReplacement != h.previouslyReplaced ||
		currentTime-h.lastEditTime > h.CheckpointTimer ||
		h.characterCount+editCharacters > h.CheckpointMaxCharacters {
		// Create a new batch (creating a "checkpoint").
		h.undoStack = append(h.undoStack, editHistoryBatch{edit})
		h.undoStack = h.trimUndoStack(h.undoStack)
		h.characterCount = editCharacters
		h.lastEditTime = currentTime
		h.forceEndBatch = false
	} else {
		// Update the latest batch.
		last := len(h.undoStack) - 1
		h.undoStack[last] = append(h.undoStack[last], edit)
		h.characterCount += editCharacters
		h.lastEditTime = currentTime
	}

	h.previouslyReplaced = isReplacement
	h.redoStack = nil

	// For some edits, we want to ensure the NEXT edit cannot be added to its
	// batch, so enforce a checkpoint now.
	if containsNewline || editCharacters > 1 {
		h.Checkpoint()
	}
	return nil
}

// PopUndo pops the latest batch from the undo stack and returns it, placing it
// on the redo stack (Python's EditHistory._pop_undo).
func (h *EditHistory) PopUndo() []*Edit {
	if len(h.undoStack) == 0 {
		return nil
	}
	batch := h.undoStack[len(h.undoStack)-1]
	h.undoStack = h.undoStack[:len(h.undoStack)-1]
	h.redoStack = append(h.redoStack, batch)
	return batch
}

// PopRedo pops the latest batch from the redo stack and returns it, placing it
// back on the undo stack with a forced checkpoint (Python's
// EditHistory._pop_redo).
func (h *EditHistory) PopRedo() []*Edit {
	if len(h.redoStack) == 0 {
		return nil
	}
	batch := h.redoStack[len(h.redoStack)-1]
	h.redoStack = h.redoStack[:len(h.redoStack)-1]
	h.undoStack = h.trimUndoStack(append(h.undoStack, batch))
	h.Checkpoint()
	return batch
}

// trimUndoStack enforces the undo stack's maximum length, mirroring Python's
// deque(maxlen=max_checkpoints): the oldest batches are discarded.
func (h *EditHistory) trimUndoStack(stack []editHistoryBatch) []editHistoryBatch {
	if len(stack) > h.MaxCheckpoints {
		overflow := len(stack) - h.MaxCheckpoints
		stack = append([]editHistoryBatch(nil), stack[overflow:]...)
	}
	return stack
}

// Clear completely clears the history (Python's EditHistory.clear).
func (h *EditHistory) Clear() {
	h.undoStack = nil
	h.redoStack = nil
	h.lastEditTime = GetTime()
	h.forceEndBatch = false
	h.previouslyReplaced = false
}

// Checkpoint ensures the next recorded edit starts a new batch (Python's
// EditHistory.checkpoint).
func (h *EditHistory) Checkpoint() {
	h.forceEndBatch = true
}

// UndoStack returns a copy of the undo stack, with references to the original
// Edits (Python's EditHistory.undo_stack).
func (h *EditHistory) UndoStack() [][]*Edit {
	return append([]editHistoryBatch(nil), h.undoStack...)
}

// RedoStack returns a copy of the redo stack, with references to the original
// Edits (Python's EditHistory.redo_stack).
func (h *EditHistory) RedoStack() [][]*Edit {
	return append([]editHistoryBatch(nil), h.redoStack...)
}

// ---------------------------------------------------------------------------
// WrappedDocument
// ---------------------------------------------------------------------------

// WrappedDocument is a view into a Document which wraps the document at a
// certain width and can be queried to retrieve lines from the *wrapped*
// version of the document (Python's WrappedDocument).
type WrappedDocument struct {
	// Document is the document wrapping is performed on.
	Document DocumentBase

	wrapOffsets        [][]int
	tabWidthCache      [][]int
	offsetToLineInfo   [][2]int
	lineIndexToOffsets [][]int
	width              int
	tabWidth           int
}

// NewWrappedDocument creates a WrappedDocument (Python's
// WrappedDocument(document, width=0, tab_width=4)).
func NewWrappedDocument(document DocumentBase, width int, tabWidth int) *WrappedDocument {
	wrapped := &WrappedDocument{Document: document, width: width, tabWidth: tabWidth}
	wrapped.Wrap(width, tabWidth)
	return wrapped
}

// Wrapped reports whether the content is wrapped (Python's WrappedDocument.wrapped).
func (w *WrappedDocument) Wrapped() bool {
	return len(w.lineIndexToOffsets) == len(w.offsetToLineInfo)
}

// Wrap wraps and caches all lines in the document (Python's
// WrappedDocument.wrap).
//
// tabWidth is optional; when omitted (or zero) the previous tab width is
// reused, mirroring Python's `if tab_width:`.
func (w *WrappedDocument) Wrap(width int, tabWidth ...int) {
	w.width = width
	if len(tabWidth) > 0 && tabWidth[0] != 0 {
		w.tabWidth = tabWidth[0]
	}

	// We're starting wrapping from scratch.
	documentLines := w.Document.Lines()
	newWrapOffsets := make([][]int, 0, len(documentLines))
	offsetToLineInfo := make([][2]int, 0)
	lineIndexToOffsets := make([][]int, 0, len(documentLines))
	lineTabWidths := make([][]int, 0, len(documentLines))

	currentOffset := 0
	tw := w.tabWidth
	for lineIndex, line := range documentLines {
		tabSections := txcells.GetTabWidths(line, tw)
		wrapOffsets := make([]int, 0)
		if width != 0 {
			wrapOffsets = ComputeWrapOffsets(line, width, tw, true, tabSections)
		}
		widths := make([]int, len(tabSections))
		for index, section := range tabSections {
			widths[index] = section.Width
		}
		lineTabWidths = append(lineTabWidths, widths)
		newWrapOffsets = append(newWrapOffsets, wrapOffsets)
		offsets := make([]int, 0, len(wrapOffsets)+1)
		for sectionYOffset := 0; sectionYOffset < len(wrapOffsets)+1; sectionYOffset++ {
			offsetToLineInfo = append(offsetToLineInfo, [2]int{lineIndex, sectionYOffset})
			offsets = append(offsets, currentOffset)
			currentOffset++
		}
		lineIndexToOffsets = append(lineIndexToOffsets, offsets)
	}

	w.wrapOffsets = newWrapOffsets
	w.offsetToLineInfo = offsetToLineInfo
	w.lineIndexToOffsets = lineIndexToOffsets
	w.tabWidthCache = lineTabWidths
}

// Lines returns the lines of the wrapped version of the Document (Python's
// WrappedDocument.lines). This is expensive to compute and is not cached.
func (w *WrappedDocument) Lines() [][]string {
	wrappedLines := make([][]string, 0, len(w.wrapOffsets))
	for lineIndex := range w.Document.Lines() {
		sections := w.GetSections(lineIndex)
		wrappedLines = append(wrappedLines, sections)
	}
	return wrappedLines
}

// Height returns the height of the wrapped document (Python's
// WrappedDocument.height).
func (w *WrappedDocument) Height() int {
	height := 0
	for _, offsets := range w.wrapOffsets {
		height += len(offsets) + 1
	}
	return height
}

// WrapRange incrementally recomputes wrapping based on a performed edit
// (Python's WrappedDocument.wrap_range). This must be called after the source
// document has been edited.
func (w *WrappedDocument) WrapRange(start, oldEnd, newEnd Location) {
	startLineIndex := start.Row
	oldEndLineIndex := oldEnd.Row
	newEndLineIndex := newEnd.Row

	oldMaxIndex := len(w.lineIndexToOffsets) - 1
	newMaxIndex := w.Document.LineCount() - 1

	minIndex := oldMaxIndex
	if newMaxIndex < minIndex {
		minIndex = newMaxIndex
	}
	startLineIndex = txgeom.Clamp(startLineIndex, 0, minIndex)
	oldEndLineIndex = txgeom.Clamp(oldEndLineIndex, 0, oldMaxIndex)
	newEndLineIndex = txgeom.Clamp(newEndLineIndex, 0, newMaxIndex)

	topLineIndex, oldBottomLineIndex := startLineIndex, oldEndLineIndex
	if oldBottomLineIndex < topLineIndex {
		topLineIndex, oldBottomLineIndex = oldBottomLineIndex, topLineIndex
	}
	newBottomLineIndex := startLineIndex
	if newEndLineIndex > newBottomLineIndex {
		newBottomLineIndex = newEndLineIndex
	}

	topYOffset := w.lineIndexToOffsets[topLineIndex][0]
	lastOldOffsets := w.lineIndexToOffsets[oldBottomLineIndex]
	oldBottomYOffset := lastOldOffsets[len(lastOldOffsets)-1]

	// Get the new range of the edit from top to bottom.
	newLines := taStringSlice(w.Document.Lines(), topLineIndex, newBottomLineIndex+1)

	newWrapOffsets := make([][]int, 0, len(newLines))
	newLineIndexToOffsets := make([][]int, 0, len(newLines))
	newOffsetToLineInfo := make([][2]int, 0)
	newTabWidths := make([][]int, 0, len(newLines))

	width := w.width
	tabWidth := w.tabWidth

	// Add the new offsets between the top and new bottom (the new post-edit
	// offsets).
	currentYOffset := topYOffset
	for lineOffset, line := range newLines {
		lineIndex := topLineIndex + lineOffset
		tabSections := txcells.GetTabWidths(line, tabWidth)
		wrapOffsets := make([]int, 0)
		if width != 0 {
			wrapOffsets = ComputeWrapOffsets(line, width, tabWidth, true, tabSections)
		}
		widths := make([]int, len(tabSections))
		for index, section := range tabSections {
			widths[index] = section.Width
		}
		newTabWidths = append(newTabWidths, widths)
		newWrapOffsets = append(newWrapOffsets, wrapOffsets)

		// Collect up the new y offsets for this document line.
		yOffsetsForLine := make([]int, 0, len(wrapOffsets)+1)
		for sectionOffset := 0; sectionOffset < len(wrapOffsets)+1; sectionOffset++ {
			yOffsetsForLine = append(yOffsetsForLine, currentYOffset)
			newOffsetToLineInfo = append(newOffsetToLineInfo, [2]int{lineIndex, sectionOffset})
			currentYOffset++
		}
		newLineIndexToOffsets = append(newLineIndexToOffsets, yOffsetsForLine)
	}

	// Replace the range start -> old with the new wrapped lines.
	w.offsetToLineInfo = taSliceReplace(w.offsetToLineInfo, topYOffset, oldBottomYOffset+1, newOffsetToLineInfo)
	w.lineIndexToOffsets = taSliceReplace(w.lineIndexToOffsets, topLineIndex, oldBottomLineIndex+1, newLineIndexToOffsets)
	w.tabWidthCache = taSliceReplace(w.tabWidthCache, topLineIndex, oldBottomLineIndex+1, newTabWidths)

	// How much did the edit/rewrap alter the offsets?
	oldHeight := oldBottomYOffset - topYOffset + 1
	newHeight := len(newOffsetToLineInfo)

	offsetShift := newHeight - oldHeight
	lineShift := newBottomLineIndex - oldBottomLineIndex

	// Update the line info at all offsets below the edit region.
	if lineShift != 0 {
		for yOffset := topYOffset + newHeight; yOffset < len(w.offsetToLineInfo); yOffset++ {
			oldLineIndex := w.offsetToLineInfo[yOffset][0]
			sectionOffset := w.offsetToLineInfo[yOffset][1]
			w.offsetToLineInfo[yOffset] = [2]int{oldLineIndex + lineShift, sectionOffset}
		}
	}

	// Update the offsets at all lines below the edit region.
	if offsetShift != 0 {
		for lineIndex := topLineIndex + len(newLines); lineIndex < len(w.lineIndexToOffsets); lineIndex++ {
			oldOffsets := w.lineIndexToOffsets[lineIndex]
			newOffsets := make([]int, len(oldOffsets))
			for index, offset := range oldOffsets {
				newOffsets[index] = offset + offsetShift
			}
			w.lineIndexToOffsets[lineIndex] = newOffsets
		}
	}

	w.wrapOffsets = taSliceReplace(w.wrapOffsets, topLineIndex, oldBottomLineIndex+1, newWrapOffsets)
}

// OffsetToLocation returns the Location in the document corresponding to an
// offset within the wrapped/visual display of the document (Python's
// WrappedDocument.offset_to_location).
func (w *WrappedDocument) OffsetToLocation(offset txgeom.Offset) Location {
	x, y := offset.X, offset.Y
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	if w.width == 0 {
		// No wrapping, so we directly map offset to location and clamp.
		lineIndex := y
		if last := len(w.wrapOffsets) - 1; lineIndex > last {
			lineIndex = last
		}
		columnIndex := txcells.CellWidthToColumnIndex(w.Document.GetLine(lineIndex), x, w.tabWidth)
		return Location{Row: lineIndex, Column: columnIndex}
	}

	// Find the line corresponding to the given y offset in the wrapped document.
	if len(w.offsetToLineInfo) == 0 {
		return Location{}
	}
	offsetData := w.offsetToLineInfo[len(w.offsetToLineInfo)-1]
	if y < len(w.offsetToLineInfo) {
		offsetData = w.offsetToLineInfo[y]
	}
	lineIndex := offsetData[0]
	sectionY := offsetData[1]
	column := w.GetTargetDocumentColumn(lineIndex, x, sectionY)
	return Location{Row: lineIndex, Column: column}
}

// LocationToOffset converts a location in the document to an offset within the
// wrapped/visual display of the document (Python's
// WrappedDocument.location_to_offset).
func (w *WrappedDocument) LocationToOffset(location Location) txgeom.Offset {
	lineIndex := location.Row
	columnIndex := location.Column

	// Clamp the line index to the bounds of the document.
	lineIndex = txgeom.Clamp(lineIndex, 0, len(w.lineIndexToOffsets))

	// Find the section index of this location, so that we know which y_offset
	// to use.
	wrapOffsets := w.GetOffsets(lineIndex)
	sectionStartColumns := make([]int, 0, len(wrapOffsets)+1)
	sectionStartColumns = append(sectionStartColumns, 0)
	sectionStartColumns = append(sectionStartColumns, wrapOffsets...)
	sectionIndex := taBisectRight(wrapOffsets, columnIndex)

	yOffsets := w.lineIndexToOffsets[lineIndex]
	sectionColumnIndex := columnIndex - sectionStartColumns[sectionIndex]

	sections := w.GetSections(lineIndex)
	section := sections[sectionIndex]
	xOffset := txcells.CellLen(txcells.ExpandTabsInline(taRuneSlice(section, 0, sectionColumnIndex), w.tabWidth))

	return txgeom.Offset{X: xOffset, Y: yOffsets[sectionIndex]}
}

// GetTargetDocumentColumn returns the column index corresponding to the line
// index and y offset (Python's WrappedDocument.get_target_document_column).
// yOffset supports negative indexing.
func (w *WrappedDocument) GetTargetDocumentColumn(lineIndex int, xOffset int, yOffset int) int {
	sections := w.GetSections(lineIndex)
	if yOffset < 0 {
		yOffset += len(sections)
	}
	targetSection := sections[yOffset]

	// Add the offsets from the wrapped sections above this one (from the same
	// raw document line).
	targetSectionStart := 0
	for _, wrappedSection := range sections[:yOffset] {
		targetSectionStart += taRuneLen(wrappedSection)
	}

	// Get the column index within this wrapped section of the line.
	targetColumnIndex := targetSectionStart + txcells.CellWidthToColumnIndex(targetSection, xOffset, w.tabWidth)

	// If we're on the final section of a line, the cursor can legally rest
	// beyond the end by a single cell. Otherwise, we'll need to ensure that
	// we're keeping the cursor within the bounds of the target section.
	if yOffset != len(sections)-1 && yOffset != -1 {
		limit := targetSectionStart + taRuneLen(targetSection) - 1
		if targetColumnIndex > limit {
			targetColumnIndex = limit
		}
	}

	return targetColumnIndex
}

// GetSections returns the sections for the given line index (Python's
// WrappedDocument.get_sections).
func (w *WrappedDocument) GetSections(lineIndex int) []string {
	lineOffsets := w.wrapOffsets[lineIndex]
	text := richcore.NewText(w.Document.At(lineIndex), richcore.WithTextEnd(""))
	lines := text.Divide(lineOffsets...)
	result := make([]string, 0, lines.Len())
	for _, line := range lines.All() {
		result = append(result, line.Plain())
	}
	return result
}

// GetOffsets returns the offsets within a line where wrapping should occur
// (Python's WrappedDocument.get_offsets). It panics when lineIndex is out of
// bounds, mirroring Python's ValueError.
func (w *WrappedDocument) GetOffsets(lineIndex int) []int {
	if lineIndex < 0 || lineIndex >= len(w.wrapOffsets) {
		panic(fmt.Sprintf(
			"The document line index %d is out of bounds. The document contains %d lines.",
			lineIndex, len(w.wrapOffsets),
		))
	}
	return w.wrapOffsets[lineIndex]
}

// GetTabWidths returns the expanded width of the tabs in a line (Python's
// WrappedDocument.get_tab_widths).
func (w *WrappedDocument) GetTabWidths(lineIndex int) []int {
	return w.tabWidthCache[lineIndex]
}

// offsetToLineInfoAt returns the (lineIndex, sectionOffset) pair for a y
// offset (Python's WrappedDocument._offset_to_line_info[y]).
func (w *WrappedDocument) offsetToLineInfoAt(y int) (int, int, bool) {
	if y < 0 || y >= len(w.offsetToLineInfo) {
		return 0, 0, false
	}
	info := w.offsetToLineInfo[y]
	return info[0], info[1], true
}

// ---------------------------------------------------------------------------
// DocumentNavigator
// ---------------------------------------------------------------------------

// DocumentNavigator implements cursor navigation in the TextArea as
// "wrapping-aware" (Python's DocumentNavigator).
type DocumentNavigator struct {
	wrappedDocument *WrappedDocument
	document        DocumentBase
	// LastXOffset remembers the last x offset (cell width) the cursor was
	// moved horizontally to, so that it can be restored on vertical movement
	// where possible.
	LastXOffset int
}

// NewDocumentNavigator creates a DocumentNavigator for a WrappedDocument.
func NewDocumentNavigator(wrappedDocument *WrappedDocument) *DocumentNavigator {
	return &DocumentNavigator{
		wrappedDocument: wrappedDocument,
		document:        wrappedDocument.Document,
	}
}

// IsStartOfDocumentLine reports whether the location is at column index 0.
func (n *DocumentNavigator) IsStartOfDocumentLine(location Location) bool {
	return location.Column == 0
}

// IsStartOfWrappedLine reports whether the location is at the start of a
// wrapped line.
func (n *DocumentNavigator) IsStartOfWrappedLine(location Location) bool {
	if n.IsStartOfDocumentLine(location) {
		return true
	}
	row, column := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(row)
	return taIndexInt(wrapOffsets, column) != -1
}

// IsEndOfDocumentLine reports whether the location is at the end of a line in
// the document.
func (n *DocumentNavigator) IsEndOfDocumentLine(location Location) bool {
	row, column := location.Row, location.Column
	rowLength := taRuneLen(n.document.At(row))
	return column == rowLength
}

// IsEndOfWrappedLine reports whether the location is at the end of a wrapped
// line.
func (n *DocumentNavigator) IsEndOfWrappedLine(location Location) bool {
	if n.IsEndOfDocumentLine(location) {
		return true
	}
	row, column := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(row)
	return taIndexInt(wrapOffsets, column-1) != -1
}

// IsFirstDocumentLine reports whether the location is on the first line.
func (n *DocumentNavigator) IsFirstDocumentLine(location Location) bool {
	return location.Row == 0
}

// IsFirstWrappedLine reports whether the location is on the first wrapped
// section of the first line.
func (n *DocumentNavigator) IsFirstWrappedLine(location Location) bool {
	if !n.IsFirstDocumentLine(location) {
		return false
	}
	row, column := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(row)
	if len(wrapOffsets) == 0 {
		return true
	}
	return column < wrapOffsets[0]
}

// IsLastDocumentLine reports whether the location is on the last line.
func (n *DocumentNavigator) IsLastDocumentLine(location Location) bool {
	return location.Row == n.document.LineCount()-1
}

// IsLastWrappedLine reports whether the location is on the last wrapped
// section of the last line.
func (n *DocumentNavigator) IsLastWrappedLine(location Location) bool {
	if !n.IsLastDocumentLine(location) {
		return false
	}
	row, column := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(row)
	if len(wrapOffsets) == 0 {
		return true
	}
	return column >= wrapOffsets[len(wrapOffsets)-1]
}

// IsStartOfDocument reports whether the location is at (0, 0).
func (n *DocumentNavigator) IsStartOfDocument(location Location) bool {
	return location.Row == 0 && location.Column == 0
}

// IsEndOfDocument reports whether the location is at the end of the document.
func (n *DocumentNavigator) IsEndOfDocument(location Location) bool {
	return n.IsLastDocumentLine(location) && n.IsEndOfDocumentLine(location)
}

// GetLocationLeft returns the location to the left of the given location.
func (n *DocumentNavigator) GetLocationLeft(location Location) Location {
	if location.Row == 0 && location.Column == 0 {
		return Location{Row: 0, Column: 0}
	}
	row, column := location.Row, location.Column
	targetRow := row
	targetColumn := column - 1
	if column == 0 {
		targetRow = row - 1
		targetColumn = taRuneLen(n.document.At(row - 1))
	}
	return Location{Row: targetRow, Column: targetColumn}
}

// GetLocationRight returns the location to the right of the given location.
func (n *DocumentNavigator) GetLocationRight(location Location) Location {
	if n.IsEndOfDocument(location) {
		return location
	}
	row, column := location.Row, location.Column
	if n.IsEndOfDocumentLine(location) {
		return Location{Row: row + 1, Column: 0}
	}
	return Location{Row: row, Column: column + 1}
}

// GetLocationAbove returns the location visually aligned with the cell above
// the given location.
func (n *DocumentNavigator) GetLocationAbove(location Location) Location {
	lineIndex, columnIndex := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(lineIndex)
	sectionStartColumns := make([]int, 0, len(wrapOffsets)+1)
	sectionStartColumns = append(sectionStartColumns, 0)
	sectionStartColumns = append(sectionStartColumns, wrapOffsets...)

	sectionIndex := taBisectRight(wrapOffsets, columnIndex)
	offsetWithinSection := columnIndex - sectionStartColumns[sectionIndex]
	wrappedLine := n.wrappedDocument.GetSections(lineIndex)
	section := wrappedLine[sectionIndex]

	// Convert that cursor offset to a cell (visual) offset.
	currentVisualOffset := txcells.CellLen(taRuneSlice(section, 0, offsetWithinSection))
	targetOffset := currentVisualOffset
	if n.LastXOffset > targetOffset {
		targetOffset = n.LastXOffset
	}

	if sectionIndex == 0 {
		// Moving up from a position on the first visual line moves us to the start.
		if n.IsFirstWrappedLine(location) {
			return Location{Row: 0, Column: 0}
		}
		// Get the last section from the line above, and find where to move in it.
		targetRow := lineIndex - 1
		targetColumn := n.wrappedDocument.GetTargetDocumentColumn(targetRow, targetOffset, -1)
		return Location{Row: targetRow, Column: targetColumn}
	}

	// Stay on the same document line, but move backwards.
	targetColumn := n.wrappedDocument.GetTargetDocumentColumn(lineIndex, targetOffset, sectionIndex-1)
	return Location{Row: lineIndex, Column: targetColumn}
}

// GetLocationBelow returns the location visually below the given location.
func (n *DocumentNavigator) GetLocationBelow(location Location) Location {
	lineIndex, columnIndex := location.Row, location.Column
	document := n.document

	wrapOffsets := n.wrappedDocument.GetOffsets(lineIndex)
	sectionStartColumns := make([]int, 0, len(wrapOffsets)+1)
	sectionStartColumns = append(sectionStartColumns, 0)
	sectionStartColumns = append(sectionStartColumns, wrapOffsets...)
	sectionIndex := taBisectRight(wrapOffsets, columnIndex)
	offsetWithinSection := columnIndex - sectionStartColumns[sectionIndex]
	wrappedLine := n.wrappedDocument.GetSections(lineIndex)
	section := wrappedLine[sectionIndex]
	currentVisualOffset := txcells.CellLen(taRuneSlice(section, 0, offsetWithinSection))
	targetOffset := currentVisualOffset
	if n.LastXOffset > targetOffset {
		targetOffset = n.LastXOffset
	}

	// If we're at the last section/row of a wrapped line.
	if sectionIndex == len(wrappedLine)-1 {
		// Last section of last line: go to end of file.
		if n.IsLastDocumentLine(location) {
			return Location{Row: lineIndex, Column: taRuneLen(document.At(lineIndex))}
		}
		// Go to the first section of the line below.
		targetRow := lineIndex + 1
		targetColumn := n.wrappedDocument.GetTargetDocumentColumn(targetRow, targetOffset, 0)
		return Location{Row: targetRow, Column: targetColumn}
	}

	// Stay on the same document line, but move forwards to the location on
	// the section below with the same visual offset.
	targetColumn := n.wrappedDocument.GetTargetDocumentColumn(lineIndex, targetOffset, sectionIndex+1)
	return Location{Row: lineIndex, Column: targetColumn}
}

// GetLocationEnd returns the location corresponding to the end of the current
// section (Python's DocumentNavigator.get_location_end).
func (n *DocumentNavigator) GetLocationEnd(location Location) Location {
	lineIndex, columnOffset := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(lineIndex)
	if len(wrapOffsets) > 0 {
		// Get the next wrap offset to the right.
		nextOffsetRight := taBisectRight(wrapOffsets, columnOffset)
		// There's no more wrapping to the right of this location - go to line end.
		if nextOffsetRight == len(wrapOffsets) {
			return Location{Row: lineIndex, Column: taRuneLen(n.document.At(lineIndex))}
		}
		// We've found a wrap point.
		return Location{Row: lineIndex, Column: wrapOffsets[nextOffsetRight] - 1}
	}
	// No wrapping to consider - go to the end of the document line.
	return Location{Row: lineIndex, Column: taRuneLen(n.document.At(lineIndex))}
}

// GetLocationHome returns the "home location" corresponding to the given
// location (Python's DocumentNavigator.get_location_home).
//
// smartHome enables "smart home" behavior; it is optional and defaults to
// false.
func (n *DocumentNavigator) GetLocationHome(location Location, smartHome ...bool) Location {
	smart := false
	if len(smartHome) > 0 {
		smart = smartHome[0]
	}
	lineIndex, columnOffset := location.Row, location.Column
	wrapOffsets := n.wrappedDocument.GetOffsets(lineIndex)
	if len(wrapOffsets) > 0 {
		nextOffsetLeft := taBisectRight(wrapOffsets, columnOffset)
		if nextOffsetLeft == 0 {
			return Location{Row: lineIndex, Column: 0}
		}
		return Location{Row: lineIndex, Column: wrapOffsets[nextOffsetLeft-1]}
	}
	// No wrapping to consider, go to the start of the document line.
	line := n.wrappedDocument.Document.At(lineIndex)
	targetColumn := 0
	if smart {
		for codePointIndex, codePoint := range []rune(line) {
			if !pyIsSpace(codePoint) {
				targetColumn = codePointIndex
				break
			}
		}
		if columnOffset == 0 || columnOffset > targetColumn {
			return Location{Row: lineIndex, Column: targetColumn}
		}
	}
	return Location{Row: lineIndex, Column: 0}
}

// GetLocationAtYOffset applies a visual vertical offset to a location and
// checks the resulting location (Python's
// DocumentNavigator.get_location_at_y_offset).
func (n *DocumentNavigator) GetLocationAtYOffset(location Location, verticalOffset int) Location {
	// Convert into offset-space to apply the offset.
	offset := n.wrappedDocument.LocationToOffset(location)
	xOffset, yOffset := offset.X, offset.Y
	return n.wrappedDocument.OffsetToLocation(txgeom.Offset{X: xOffset, Y: yOffset + verticalOffset})
}

// ClampReachable returns the nearest reachable location in the document
// (Python's DocumentNavigator.clamp_reachable).
func (n *DocumentNavigator) ClampReachable(location Location) Location {
	document := n.document
	row, column := location.Row, location.Column
	clampedRow := txgeom.Clamp(row, 0, document.LineCount()-1)
	rowText := document.At(clampedRow)
	clampedColumn := txgeom.Clamp(column, 0, taRuneLen(rowText))
	return Location{Row: clampedRow, Column: clampedColumn}
}

// ---------------------------------------------------------------------------
// TextArea CSS, bindings and class metadata
// ---------------------------------------------------------------------------

// TextAreaDefaultCSS is the DEFAULT_CSS of TextArea (Python's
// TextArea.DEFAULT_CSS).
const TextAreaDefaultCSS = `TextArea {
    width: 1fr;
    height: 1fr;
    border: tall $border-blurred;
    padding: 0 1;
    color: $foreground;
    background: $surface;
    pointer: text;
    &.-textual-compact {
        border: none !important;
    }
    & .text-area--cursor {
        text-style: $input-cursor-text-style;
    }
    & .text-area--gutter {
        color: $foreground 40%;
    }

    & .text-area--cursor-gutter {
        color: $foreground 60%;
        background: $boost;
        text-style: bold;
    }

    & .text-area--cursor-line {
       background: $boost;
    }

    & .text-area--selection {
        background: $input-selection-background;
        color: $input-selection-foreground;
    }

    & .text-area--matching-bracket {
        background: $foreground 30%;
    }

    & .text-area--suggestion {
        color: $text-muted;
    }

    & .text-area--placeholder {
        color: $text 40%;
    }

    &:focus {
        border: tall $border;
    }

    &:ansi {
        .text-area--cursor {
            color: $input-cursor-foreground;
            background: $input-cursor-background;
            text-style: reverse;
        }
        & .text-area--selection {
            background: transparent;
            text-style: reverse;
        }
    }

    &:dark {
        .text-area--cursor {
            color: $input-cursor-foreground;
            background: $input-cursor-background;
        }
        &.-read-only .text-area--cursor {
            background: $warning-darken-1;
        }
    }

    &:light {
        .text-area--cursor {
            color: $text 90%;
            background: $foreground 70%;
        }
        &.-read-only .text-area--cursor {
            background: $warning-darken-1;
        }
    }
}
`

// Component class names exposed by TextArea (Python's
// TextArea.COMPONENT_CLASSES).
const (
	TextAreaCursorComponent          = "text-area--cursor"
	TextAreaGutterComponent          = "text-area--gutter"
	TextAreaCursorGutterComponent    = "text-area--cursor-gutter"
	TextAreaCursorLineComponent      = "text-area--cursor-line"
	TextAreaSelectionComponent       = "text-area--selection"
	TextAreaMatchingBracketComponent = "text-area--matching-bracket"
	TextAreaSuggestionComponent      = "text-area--suggestion"
	TextAreaPlaceholderComponent     = "text-area--placeholder"
)

// TextAreaComponentClasses returns the COMPONENT_CLASSES of TextArea.
func TextAreaComponentClasses() []string {
	return []string{
		TextAreaCursorComponent,
		TextAreaGutterComponent,
		TextAreaCursorGutterComponent,
		TextAreaCursorLineComponent,
		TextAreaSelectionComponent,
		TextAreaMatchingBracketComponent,
		TextAreaSuggestionComponent,
		TextAreaPlaceholderComponent,
	}
}

// TextArea cursor movement actions.
const (
	textAreaActionCursorUp   = "cursor_up"
	textAreaActionCursorDown = "cursor_down"
)

// TextAreaBindings returns the BINDINGS of TextArea.
func TextAreaBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		// Cursor movement
		txbinding.Binding{Key: "up", Action: textAreaActionCursorUp, Description: "Cursor up", Show: false},
		txbinding.Binding{Key: "down", Action: textAreaActionCursorDown, Description: "Cursor down", Show: false},
		txbinding.Binding{Key: keyNameLeft, Action: "cursor_left", Description: "Cursor left", Show: false},
		txbinding.Binding{Key: keyNameRight, Action: "cursor_right", Description: "Cursor right", Show: false},
		txbinding.Binding{Key: "ctrl+left", Action: "cursor_word_left", Description: "Cursor word left", Show: false},
		txbinding.Binding{Key: "ctrl+right", Action: "cursor_word_right", Description: "Cursor word right", Show: false},
		txbinding.Binding{Key: "home,ctrl+a", Action: "cursor_line_start", Description: "Cursor line start", Show: false},
		txbinding.Binding{Key: "end,ctrl+e", Action: "cursor_line_end", Description: "Cursor line end", Show: false},
		txbinding.Binding{Key: keyNamePageUp, Action: "cursor_page_up", Description: "Cursor page up", Show: false},
		txbinding.Binding{Key: keyNamePageDown, Action: "cursor_page_down", Description: "Cursor page down", Show: false},
		// Making selections (generally holding the shift key and moving cursor)
		txbinding.Binding{Key: "ctrl+shift+left", Action: "cursor_word_left(True)", Description: "Cursor left word select", Show: false},
		txbinding.Binding{Key: "ctrl+shift+right", Action: "cursor_word_right(True)", Description: "Cursor right word select", Show: false},
		txbinding.Binding{Key: "shift+home", Action: "cursor_line_start(True)", Description: "Cursor line start select", Show: false},
		txbinding.Binding{Key: "shift+end", Action: "cursor_line_end(True)", Description: "Cursor line end select", Show: false},
		txbinding.Binding{Key: "shift+up", Action: "cursor_up(True)", Description: "Cursor up select", Show: false},
		txbinding.Binding{Key: "shift+down", Action: "cursor_down(True)", Description: "Cursor down select", Show: false},
		txbinding.Binding{Key: "shift+left", Action: "cursor_left(True)", Description: "Cursor left select", Show: false},
		txbinding.Binding{Key: "shift+right", Action: "cursor_right(True)", Description: "Cursor right select", Show: false},
		// Shortcut ways of making selections
		txbinding.Binding{Key: "f6", Action: "select_line", Description: "Select line", Show: false},
		txbinding.Binding{Key: "f7", Action: "select_all", Description: "Select all", Show: false},
		// Deletion
		txbinding.Binding{Key: "backspace", Action: "delete_left", Description: "Delete character left", Show: false},
		txbinding.Binding{Key: "ctrl+w,ctrl+backspace,alt+backspace", Action: "delete_word_left", Description: "Delete left to start of word", Show: false},
		txbinding.Binding{Key: "delete,ctrl+d", Action: "delete_right", Description: "Delete character right", Show: false},
		txbinding.Binding{Key: "alt+delete", Action: "delete_word_right", Description: "Delete right to start of word", Show: false},
		txbinding.Binding{Key: "ctrl+x,super+x", Action: "cut", Description: "Cut", Show: false},
		txbinding.Binding{Key: "ctrl+c,super+c", Action: "copy", Description: "Copy", Show: false},
		txbinding.Binding{Key: "ctrl+v", Action: "paste", Description: "Paste", Show: false},
		txbinding.Binding{Key: "ctrl+u,super+backspace", Action: "delete_to_start_of_line", Description: "Delete to line start", Show: false},
		txbinding.Binding{Key: "ctrl+k", Action: "delete_to_end_of_line_or_delete_line", Description: "Delete to line end", Show: false},
		txbinding.Binding{Key: "ctrl+shift+k", Action: "delete_line", Description: "Delete line", Show: false},
		txbinding.Binding{Key: "ctrl+z,super+z", Action: "undo", Description: "Undo", Show: false},
		txbinding.Binding{Key: "ctrl+y,super+y", Action: "redo", Description: "Redo", Show: false},
	}
}

func init() {
	css := TextAreaDefaultCSS
	RegisterWidgetClass(&TextArea{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         TextAreaBindings(),
		ComponentClasses: TextAreaComponentClasses(),
	})
}

// ---------------------------------------------------------------------------
// TextArea configuration options
// ---------------------------------------------------------------------------

// TextAreaOption configures a TextArea created with NewTextArea or
// NewTextAreaCodeEditor (the Go equivalent of the keyword-only arguments of
// Python's TextArea constructor).
type TextAreaOption func(*textAreaConfig)

type textAreaConfig struct {
	language            string
	theme               string
	softWrap            bool
	tabBehavior         string
	readOnly            bool
	showCursor          bool
	showLineNumbers     bool
	lineNumberStart     int
	maxCheckpoints      int
	compact             bool
	highlightCursorLine bool
	placeholder         any
	tooltip             any
	hasTooltip          bool
}

// defaultTextAreaConfig returns the defaults of Python's TextArea constructor.
func defaultTextAreaConfig() textAreaConfig {
	return textAreaConfig{
		language:            "",
		theme:               "css",
		softWrap:            true,
		tabBehavior:         TabBehaviorFocus,
		readOnly:            false,
		showCursor:          true,
		showLineNumbers:     false,
		lineNumberStart:     1,
		maxCheckpoints:      50,
		compact:             false,
		highlightCursorLine: true,
		placeholder:         "",
	}
}

// codeEditorTextAreaConfig returns the defaults of Python's
// TextArea.code_editor constructor.
func codeEditorTextAreaConfig() textAreaConfig {
	config := defaultTextAreaConfig()
	config.theme = "monokai"
	config.softWrap = false
	config.tabBehavior = TabBehaviorIndent
	config.showLineNumbers = true
	return config
}

// WithTextAreaLanguage sets the language used for syntax highlighting
// (Python's language= argument). An empty string means None (plain text).
func WithTextAreaLanguage(language string) TextAreaOption {
	return func(config *textAreaConfig) { config.language = language }
}

// WithTextAreaTheme sets the theme name (Python's theme= argument).
func WithTextAreaTheme(theme string) TextAreaOption {
	return func(config *textAreaConfig) { config.theme = theme }
}

// WithTextAreaSoftWrap sets whether text soft wraps (Python's soft_wrap=).
func WithTextAreaSoftWrap(softWrap bool) TextAreaOption {
	return func(config *textAreaConfig) { config.softWrap = softWrap }
}

// WithTextAreaTabBehavior sets the tab behavior ("focus" or "indent")
// (Python's tab_behavior=).
func WithTextAreaTabBehavior(tabBehavior string) TextAreaOption {
	return func(config *textAreaConfig) { config.tabBehavior = tabBehavior }
}

// WithTextAreaReadOnly sets read-only mode (Python's read_only=).
func WithTextAreaReadOnly(readOnly bool) TextAreaOption {
	return func(config *textAreaConfig) { config.readOnly = readOnly }
}

// WithTextAreaShowCursor sets whether the cursor is shown in read-only mode
// (Python's show_cursor=).
func WithTextAreaShowCursor(showCursor bool) TextAreaOption {
	return func(config *textAreaConfig) { config.showCursor = showCursor }
}

// WithTextAreaShowLineNumbers sets whether line numbers are shown (Python's
// show_line_numbers=).
func WithTextAreaShowLineNumbers(showLineNumbers bool) TextAreaOption {
	return func(config *textAreaConfig) { config.showLineNumbers = showLineNumbers }
}

// WithTextAreaLineNumberStart sets the line number of the first line
// (Python's line_number_start=).
func WithTextAreaLineNumberStart(lineNumberStart int) TextAreaOption {
	return func(config *textAreaConfig) { config.lineNumberStart = lineNumberStart }
}

// WithTextAreaMaxCheckpoints sets the maximum number of undo history
// checkpoints (Python's max_checkpoints=).
func WithTextAreaMaxCheckpoints(maxCheckpoints int) TextAreaOption {
	return func(config *textAreaConfig) { config.maxCheckpoints = maxCheckpoints }
}

// WithTextAreaCompact enables compact display without borders (Python's
// compact=).
func WithTextAreaCompact(compact bool) TextAreaOption {
	return func(config *textAreaConfig) { config.compact = compact }
}

// WithTextAreaHighlightCursorLine sets whether the cursor line is highlighted
// (Python's highlight_cursor_line=).
func WithTextAreaHighlightCursorLine(highlightCursorLine bool) TextAreaOption {
	return func(config *textAreaConfig) { config.highlightCursorLine = highlightCursorLine }
}

// WithTextAreaPlaceholder sets the placeholder content shown when the text
// area is empty (Python's placeholder=). placeholder may be a string, *Content
// or *richcore.Text.
func WithTextAreaPlaceholder(placeholder any) TextAreaOption {
	return func(config *textAreaConfig) { config.placeholder = placeholder }
}

// WithTextAreaTooltip sets the tooltip (Python's tooltip=).
func WithTextAreaTooltip(tooltip any) TextAreaOption {
	return func(config *textAreaConfig) {
		config.tooltip = tooltip
		config.hasTooltip = tooltip != nil
	}
}

// ---------------------------------------------------------------------------
// TextArea messages
// ---------------------------------------------------------------------------

// TextAreaChanged is posted when the content inside the TextArea changes
// (Python's TextArea.Changed).
//
// Handle this message with an OnTextAreaChanged method (Python:
// on_text_area_changed).
type TextAreaChanged struct {
	Message
	// TextArea is the TextArea that sent this message.
	TextArea *TextArea
}

// NewTextAreaChanged creates a TextAreaChanged message.
func NewTextAreaChanged(textArea *TextArea) *TextAreaChanged {
	message := &TextAreaChanged{TextArea: textArea}
	InitMessage(message)
	return message
}

// Control returns the TextArea that sent this message (Python's
// Changed.control).
func (m *TextAreaChanged) Control() any {
	if m == nil {
		return nil
	}
	return m.TextArea
}

// TextAreaSelectionChanged is posted when the selection changes. This
// includes when the cursor moves or when text is selected (Python's
// TextArea.SelectionChanged).
type TextAreaSelectionChanged struct {
	Message
	// Selection is the new selection.
	Selection TextAreaSelection
	// TextArea is the TextArea that sent this message.
	TextArea *TextArea
}

// NewTextAreaSelectionChanged creates a TextAreaSelectionChanged message.
func NewTextAreaSelectionChanged(selection TextAreaSelection, textArea *TextArea) *TextAreaSelectionChanged {
	message := &TextAreaSelectionChanged{Selection: selection, TextArea: textArea}
	InitMessage(message)
	return message
}

// Control returns the TextArea that sent this message (Python's
// SelectionChanged.control).
func (m *TextAreaSelectionChanged) Control() any {
	if m == nil {
		return nil
	}
	return m.TextArea
}

// ---------------------------------------------------------------------------
// TextArea
// ---------------------------------------------------------------------------

// textAreaLineCacheKey is the cache key used by TextArea.render_line. It
// mirrors the tuple used in Python.
type textAreaLineCacheKey struct {
	size                    txgeom.Size
	scrollX                 int
	absoluteY               int
	selection               TextAreaSelection
	selectionIsBool         bool
	selectionBool           bool
	cursorEnd               Location
	hasCursorEnd            bool
	theme                   string
	matchingBracketLocation Location
	hasMatchingBracket      bool
	matchCursorBracket      bool
	softWrap                bool
	showLineNumbers         bool
	readOnly                bool
	showCursor              bool
	suggestion              string
}

// TextArea is a widget for editing plain text / code (Python's TextArea).
type TextArea struct {
	ScrollView

	// TabBehavior controls what the tab key does: "focus" switches focus and
	// "indent" inserts indentation (Python's tab_behavior).
	TabBehavior string
	// IndentType is "spaces" or "tabs" (Python's indent_type).
	IndentType string
	// History tracks edits for undo/redo (Python's history).
	History *EditHistory
	// Document is the document this widget is currently editing (Python's
	// document).
	Document DocumentBase
	// WrappedDocument is the wrapped view of the document (Python's
	// wrapped_document).
	WrappedDocument *WrappedDocument
	// Navigator is used to determine cursor movement accounting for wrapping
	// (Python's navigator).
	Navigator *DocumentNavigator

	languageReactive             *txreactive.Reactive[string]
	themeReactive                *txreactive.Reactive[string]
	selectionReactive            *txreactive.Reactive[TextAreaSelection]
	showLineNumbersReactive      *txreactive.Reactive[bool]
	lineNumberStartReactive      *txreactive.Reactive[int]
	indentWidthReactive          *txreactive.Reactive[int]
	matchCursorBracketReactive   *txreactive.Reactive[bool]
	cursorBlinkReactive          *txreactive.Reactive[bool]
	softWrapReactive             *txreactive.Reactive[bool]
	readOnlyReactive             *txreactive.Reactive[bool]
	showCursorReactive           *txreactive.Reactive[bool]
	compactReactive              *txreactive.Reactive[bool]
	highlightCursorLineReactive  *txreactive.Reactive[bool]
	cursorVisibleReactive        *txreactive.Reactive[bool]
	suggestionReactive           *txreactive.Reactive[string]
	hideSuggestionOnBlurReactive *txreactive.Reactive[bool]
	placeholderReactive          *txreactive.Reactive[any]

	themes                  map[string]*TextAreaTheme
	languages               map[string]TextAreaLanguage
	themeObject             *TextAreaTheme
	selecting               bool
	matchingBracketLocation *Location
	highlights              map[int][]TextAreaHighlight
	highlightQuery          any
	cursorOffset            txgeom.Offset
	lineCache               *txpycompat.LRUCache[textAreaLineCacheKey, *txrender.Strip]
	blinkTimer              *Timer

	// renderMu serializes rendering with refresh requests and other style
	// cache mutations. In Python rendering and message handling share one
	// event loop; in this port the screen's update timer renders on its own
	// goroutine, so TextArea guards its render/refresh paths.
	renderMu sync.Mutex
	// renderOwner/renderDepth make renderMu reentrant for the owning
	// goroutine, because a size update or render can dispatch reactive
	// watchers (for example scroll position changes) that refresh the widget.
	renderOwner atomic.Uint64
	renderDepth int
	// lineCacheMu guards the line cache, which may be accessed by a direct
	// RenderLine call while the app renders.
	lineCacheMu sync.Mutex
}

// NewTextArea creates a TextArea (Python's TextArea(text="", **kwargs)).
//
// text is the initial text to load into the TextArea. options may be
// TextAreaOption values (e.g. WithTextAreaLanguage, WithTextAreaTheme) or
// WidgetOption values (e.g. WithID, WithClasses, WithName, WithDisabled).
func NewTextArea(text string, options ...any) *TextArea {
	config := defaultTextAreaConfig()
	widgetOptions := make([]WidgetOption, 0)
	for _, option := range options {
		switch value := option.(type) {
		case nil:
			continue
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case TextAreaOption:
			if value != nil {
				value(&config)
			}
		default:
			panic(fmt.Sprintf("textual: unsupported TextArea option %T", option))
		}
	}
	textArea := &TextArea{}
	textArea.initTextArea(textArea, text, config, widgetOptions)
	return textArea
}

// NewTextAreaCodeEditor creates a TextArea with sensible defaults for editing
// code (Python's TextArea.code_editor): line numbers enabled, soft wrapping
// disabled, "indent" tab behavior and the "monokai" theme.
func NewTextAreaCodeEditor(text string, options ...any) *TextArea {
	config := codeEditorTextAreaConfig()
	widgetOptions := make([]WidgetOption, 0)
	for _, option := range options {
		switch value := option.(type) {
		case nil:
			continue
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case TextAreaOption:
			if value != nil {
				value(&config)
			}
		default:
			panic(fmt.Sprintf("textual: unsupported TextArea option %T", option))
		}
	}
	textArea := &TextArea{}
	textArea.initTextArea(textArea, text, config, widgetOptions)
	return textArea
}

// Init initializes the embedded TextArea with default options. It is provided
// for types embedding TextArea (Python's constructor hook).
func (t *TextArea) Init(owner any, options ...WidgetOption) {
	t.initTextArea(owner, "", defaultTextAreaConfig(), options)
}

// textAreaReactiveHost returns the ReactiveHost for owner, falling back to
// fallback.
func textAreaReactiveHost(owner any, fallback any) txreactive.ReactiveHost {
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
func (t *TextArea) mustBindReactive(host txreactive.ReactiveHost, r interface {
	Bind(txreactive.ReactiveHost, string) error
}, name string) {
	if host == nil {
		panic(txreactive.NewReactiveError("TextArea has no reactive host"))
	}
	if err := r.Bind(host, name); err != nil {
		panic(err)
	}
}

// initTextArea initializes the embedded TextArea for the concrete widget
// owner (normally textArea itself, or a subclass embedding TextArea).
func (t *TextArea) initTextArea(owner any, text string, config textAreaConfig, widgetOptions []WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.ScrollView.Init(owner, widgetOptions...)
	host := textAreaReactiveHost(owner, t)

	// Python's plain attributes.
	t.IndentType = IndentTypeSpaces
	t.TabBehavior = config.tabBehavior
	t.themes = map[string]*TextAreaTheme{}
	t.languages = map[string]TextAreaLanguage{}
	t.selecting = false
	t.matchingBracketLocation = nil
	t.cursorOffset = txgeom.Offset{}
	t.highlights = map[int][]TextAreaHighlight{}
	t.History = NewEditHistory(config.maxCheckpoints, 2.0, 100)
	t.lineCache = txpycompat.NewLRUCache[textAreaLineCacheKey, *txrender.Strip](1024)

	// Bind reactive attributes to the outer widget (mirroring the class-level
	// Reactive descriptors of TextArea).
	t.languageReactive = txreactive.NewReactive[string]("", txreactive.WithReactiveAlwaysUpdate(true), txreactive.WithReactiveInit(false))
	_ = t.languageReactive.Watch(func(_, language string) {
		if o, ok := t.outerSelf().(interface{ WatchLanguage(string) }); ok {
			o.WatchLanguage(language)
		}
	})
	t.mustBindReactive(host, t.languageReactive, "language")

	t.themeReactive = txreactive.NewReactive[string]("css", txreactive.WithReactiveAlwaysUpdate(true), txreactive.WithReactiveInit(false))
	_ = t.themeReactive.Watch(func(_, theme string) {
		if o, ok := t.outerSelf().(interface{ WatchTheme(string) }); ok {
			o.WatchTheme(theme)
		}
	})
	t.mustBindReactive(host, t.themeReactive, "theme")

	t.selectionReactive = txreactive.NewReactive(TextAreaSelection{}, txreactive.WithReactiveInit(false), txreactive.WithReactiveAlwaysUpdate(true))
	t.selectionReactive.PrivateValidate(func(selection TextAreaSelection) TextAreaSelection {
		return t.dispatchValidateSelection(selection)
	})
	_ = t.selectionReactive.Watch(func(previous, selection TextAreaSelection) {
		if o, ok := t.outerSelf().(interface {
			WatchSelection(TextAreaSelection, TextAreaSelection)
		}); ok {
			o.WatchSelection(previous, selection)
		}
	})
	t.mustBindReactive(host, t.selectionReactive, "selection")

	t.showLineNumbersReactive = txreactive.NewReactive(false, txreactive.WithReactiveInit(false))
	_ = t.showLineNumbersReactive.Watch(func(_, _ bool) {
		if o, ok := t.outerSelf().(interface{ WatchShowLineNumbers() }); ok {
			o.WatchShowLineNumbers()
		}
	})
	t.mustBindReactive(host, t.showLineNumbersReactive, "show_line_numbers")

	t.lineNumberStartReactive = txreactive.NewReactive(1, txreactive.WithReactiveInit(false))
	_ = t.lineNumberStartReactive.Watch(func(_, _ int) {
		if o, ok := t.outerSelf().(interface{ WatchLineNumberStart() }); ok {
			o.WatchLineNumberStart()
		}
	})
	t.mustBindReactive(host, t.lineNumberStartReactive, "line_number_start")

	t.indentWidthReactive = txreactive.NewReactive(4, txreactive.WithReactiveInit(false))
	_ = t.indentWidthReactive.Watch(func(_, _ int) {
		if o, ok := t.outerSelf().(interface{ WatchIndentWidth() }); ok {
			o.WatchIndentWidth()
		}
	})
	t.mustBindReactive(host, t.indentWidthReactive, "indent_width")

	t.matchCursorBracketReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(false))
	t.mustBindReactive(host, t.matchCursorBracketReactive, "match_cursor_bracket")

	t.cursorBlinkReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(false))
	_ = t.cursorBlinkReactive.Watch(func(_, blink bool) {
		if o, ok := t.outerSelf().(interface{ WatchCursorBlink(bool) }); ok {
			o.WatchCursorBlink(blink)
		}
	})
	t.mustBindReactive(host, t.cursorBlinkReactive, "cursor_blink")

	t.softWrapReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(false))
	_ = t.softWrapReactive.Watch(func(_, _ bool) {
		if o, ok := t.outerSelf().(interface{ WatchSoftWrap() }); ok {
			o.WatchSoftWrap()
		}
	})
	t.mustBindReactive(host, t.softWrapReactive, "soft_wrap")

	t.readOnlyReactive = txreactive.NewReactive(false)
	_ = t.readOnlyReactive.Watch(func(_, readOnly bool) {
		if o, ok := t.outerSelf().(interface{ WatchReadOnly(bool) }); ok {
			o.WatchReadOnly(readOnly)
		}
	})
	t.mustBindReactive(host, t.readOnlyReactive, "read_only")

	t.showCursorReactive = txreactive.NewReactive(true)
	t.mustBindReactive(host, t.showCursorReactive, "show_cursor")

	t.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("-textual-compact"))
	t.mustBindReactive(host, t.compactReactive, "compact")

	t.highlightCursorLineReactive = txreactive.NewReactive(true)
	t.mustBindReactive(host, t.highlightCursorLineReactive, "highlight_cursor_line")

	t.cursorVisibleReactive = txreactive.NewReactive(false, txreactive.WithReactiveRepaint(false), txreactive.WithReactiveInit(false))
	_ = t.cursorVisibleReactive.Watch(func(_, _ bool) {
		if o, ok := t.outerSelf().(interface{ WatchCursorVisible() }); ok {
			o.WatchCursorVisible()
		}
	})
	t.mustBindReactive(host, t.cursorVisibleReactive, "_cursor_visible")

	t.suggestionReactive = txreactive.NewReactive("")
	t.mustBindReactive(host, t.suggestionReactive, "suggestion")

	t.hideSuggestionOnBlurReactive = txreactive.NewReactive(true)
	t.mustBindReactive(host, t.hideSuggestionOnBlurReactive, "hide_suggestion_on_blur")

	t.placeholderReactive = txreactive.NewReactive[any]("")
	t.mustBindReactive(host, t.placeholderReactive, "placeholder")

	// Additional watchers that run alongside the base Widget/ScrollView
	// watchers (Python's private watchers _watch_has_focus, _watch_scroll_x,
	// _watch_scroll_y and _watch_show_vertical_scrollbar).
	_ = t.HasFocusReactive().PrivateWatch(func(_, focus bool) { t.watchHasFocus(focus) })
	_ = t.ScrollXReactive().PrivateWatch(func(_, _ float64) { t.watchScrollX() })
	_ = t.ScrollYReactive().PrivateWatch(func(_, _ float64) { t.watchScrollY() })
	_ = t.ShowVerticalScrollbarReactive().PrivateWatch(func(_, _ bool) { t.WatchShowVerticalScrollbar() })

	// Initial document state (Python's __init__ creates a plain Document and
	// its WrappedDocument before setting reactives).
	t.Document = NewDocument(text)
	t.WrappedDocument = NewWrappedDocument(t.Document, 0, 4)
	t.Navigator = NewDocumentNavigator(t.WrappedDocument)

	// Python: self.set_reactive(...) for these attributes.
	_ = t.softWrapReactive.SetRaw(config.softWrap)
	_ = t.readOnlyReactive.SetRaw(config.readOnly)
	_ = t.showCursorReactive.SetRaw(config.showCursor)
	_ = t.showLineNumbersReactive.SetRaw(config.showLineNumbers)
	_ = t.lineNumberStartReactive.SetRaw(config.lineNumberStart)
	_ = t.highlightCursorLineReactive.SetRaw(config.highlightCursorLine)
	_ = t.placeholderReactive.SetRaw(config.placeholder)

	// Python: self._set_document(text, language)
	t.setDocument(text, config.language)

	// Python: self.language = language; self.theme = theme
	_ = t.languageReactive.Set(config.language)
	_ = t.themeReactive.Set(config.theme)

	t.TabBehavior = config.tabBehavior

	if config.hasTooltip {
		t.SetTooltip(config.tooltip)
	}

	// Python: self.compact = compact
	_ = t.SetCompact(config.compact)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (t *TextArea) DOMCSSTypeName() string { return "TextArea" }

// DOMDefaultCSS returns the DEFAULT_CSS of TextArea.
func (t *TextArea) DOMDefaultCSS() string { return TextAreaDefaultCSS }

// DOMBindings returns the keyboard bindings for TextArea.
func (t *TextArea) DOMBindings() []txbinding.BindingType { return TextAreaBindings() }

// DOMComponentClasses returns the COMPONENT_CLASSES of TextArea.
func (t *TextArea) DOMComponentClasses() []string { return TextAreaComponentClasses() }

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// Language returns the language used for syntax highlighting ("" means None)
// (Python's language reactive).
func (t *TextArea) Language() string { return t.languageReactive.Get() }

// SetLanguage sets the language (Python's language = ...).
func (t *TextArea) SetLanguage(language string) error { return t.languageReactive.Set(language) }

// LanguageReactive returns the bound language reactive.
func (t *TextArea) LanguageReactive() *txreactive.Reactive[string] { return t.languageReactive }

// Theme returns the name of the theme in use (Python's theme reactive).
func (t *TextArea) Theme() string { return t.themeReactive.Get() }

// SetTheme sets the theme by name (Python's theme = ...). It returns a
// *ThemeDoesNotExistError when the theme is not builtin and has not been
// registered.
func (t *TextArea) SetTheme(theme string) error {
	if _, err := t.findTheme(theme); err != nil {
		return err
	}
	return t.themeReactive.Set(theme)
}

// ThemeReactive returns the bound theme reactive.
func (t *TextArea) ThemeReactive() *txreactive.Reactive[string] { return t.themeReactive }

// ThemeObject returns the TextAreaTheme currently applied (Python's _theme).
func (t *TextArea) ThemeObject() *TextAreaTheme { return t.themeObject }

// Selection returns the current selection (Python's selection reactive).
func (t *TextArea) Selection() TextAreaSelection { return t.selectionReactive.Get() }

// SetSelection sets the selection (Python's selection = ...). The selection is
// clamped to valid locations.
func (t *TextArea) SetSelection(selection TextAreaSelection) error {
	return t.selectionReactive.Set(selection)
}

// SelectionReactive returns the bound selection reactive.
func (t *TextArea) SelectionReactive() *txreactive.Reactive[TextAreaSelection] {
	return t.selectionReactive
}

// ShowLineNumbers returns whether line numbers are shown (Python's
// show_line_numbers reactive).
func (t *TextArea) ShowLineNumbers() bool { return t.showLineNumbersReactive.Get() }

// SetShowLineNumbers sets whether line numbers are shown.
func (t *TextArea) SetShowLineNumbers(show bool) error {
	return t.showLineNumbersReactive.Set(show)
}

// ShowLineNumbersReactive returns the bound show_line_numbers reactive.
func (t *TextArea) ShowLineNumbersReactive() *txreactive.Reactive[bool] {
	return t.showLineNumbersReactive
}

// LineNumberStart returns the line number of the first line (Python's
// line_number_start reactive).
func (t *TextArea) LineNumberStart() int { return t.lineNumberStartReactive.Get() }

// SetLineNumberStart sets the line number of the first line.
func (t *TextArea) SetLineNumberStart(lineNumberStart int) error {
	return t.lineNumberStartReactive.Set(lineNumberStart)
}

// LineNumberStartReactive returns the bound line_number_start reactive.
func (t *TextArea) LineNumberStartReactive() *txreactive.Reactive[int] {
	return t.lineNumberStartReactive
}

// IndentWidth returns the width of tabs / multiple of spaces to align to
// (Python's indent_width reactive).
func (t *TextArea) IndentWidth() int { return t.indentWidthReactive.Get() }

// SetIndentWidth sets the indent width.
func (t *TextArea) SetIndentWidth(indentWidth int) error {
	return t.indentWidthReactive.Set(indentWidth)
}

// IndentWidthReactive returns the bound indent_width reactive.
func (t *TextArea) IndentWidthReactive() *txreactive.Reactive[int] { return t.indentWidthReactive }

// MatchCursorBracket returns whether the matching bracket is highlighted
// (Python's match_cursor_bracket reactive).
func (t *TextArea) MatchCursorBracket() bool { return t.matchCursorBracketReactive.Get() }

// SetMatchCursorBracket sets whether the matching bracket is highlighted.
func (t *TextArea) SetMatchCursorBracket(match bool) error {
	return t.matchCursorBracketReactive.Set(match)
}

// MatchCursorBracketReactive returns the bound match_cursor_bracket reactive.
func (t *TextArea) MatchCursorBracketReactive() *txreactive.Reactive[bool] {
	return t.matchCursorBracketReactive
}

// CursorBlink returns whether the cursor blinks (Python's cursor_blink
// reactive).
func (t *TextArea) CursorBlink() bool { return t.cursorBlinkReactive.Get() }

// SetCursorBlink sets whether the cursor blinks.
func (t *TextArea) SetCursorBlink(blink bool) error { return t.cursorBlinkReactive.Set(blink) }

// CursorBlinkReactive returns the bound cursor_blink reactive.
func (t *TextArea) CursorBlinkReactive() *txreactive.Reactive[bool] { return t.cursorBlinkReactive }

// SoftWrap returns whether text soft wraps (Python's soft_wrap reactive).
func (t *TextArea) SoftWrap() bool { return t.softWrapReactive.Get() }

// SetSoftWrap sets whether text soft wraps.
func (t *TextArea) SetSoftWrap(softWrap bool) error { return t.softWrapReactive.Set(softWrap) }

// SoftWrapReactive returns the bound soft_wrap reactive.
func (t *TextArea) SoftWrapReactive() *txreactive.Reactive[bool] { return t.softWrapReactive }

// ReadOnly returns whether the TextArea is read-only (Python's read_only
// reactive).
func (t *TextArea) ReadOnly() bool { return t.readOnlyReactive.Get() }

// SetReadOnly sets read-only mode.
func (t *TextArea) SetReadOnly(readOnly bool) error { return t.readOnlyReactive.Set(readOnly) }

// ReadOnlyReactive returns the bound read_only reactive.
func (t *TextArea) ReadOnlyReactive() *txreactive.Reactive[bool] { return t.readOnlyReactive }

// ShowCursor returns whether the cursor is shown in read-only mode (Python's
// show_cursor reactive).
func (t *TextArea) ShowCursor() bool { return t.showCursorReactive.Get() }

// SetShowCursor sets whether the cursor is shown in read-only mode.
func (t *TextArea) SetShowCursor(show bool) error { return t.showCursorReactive.Set(show) }

// ShowCursorReactive returns the bound show_cursor reactive.
func (t *TextArea) ShowCursorReactive() *txreactive.Reactive[bool] { return t.showCursorReactive }

// Compact returns whether compact display is enabled (Python's compact
// reactive).
func (t *TextArea) Compact() bool { return t.compactReactive.Get() }

// SetCompact enables or disables compact display.
func (t *TextArea) SetCompact(compact bool) error { return t.compactReactive.Set(compact) }

// CompactReactive returns the bound compact reactive.
func (t *TextArea) CompactReactive() *txreactive.Reactive[bool] { return t.compactReactive }

// HighlightCursorLine returns whether the cursor line is highlighted
// (Python's highlight_cursor_line reactive).
func (t *TextArea) HighlightCursorLine() bool { return t.highlightCursorLineReactive.Get() }

// SetHighlightCursorLine sets whether the cursor line is highlighted.
func (t *TextArea) SetHighlightCursorLine(highlight bool) error {
	return t.highlightCursorLineReactive.Set(highlight)
}

// HighlightCursorLineReactive returns the bound highlight_cursor_line reactive.
func (t *TextArea) HighlightCursorLineReactive() *txreactive.Reactive[bool] {
	return t.highlightCursorLineReactive
}

// CursorVisible returns where the cursor is in the blink cycle (Python's
// _cursor_visible reactive).
func (t *TextArea) CursorVisible() bool { return t.cursorVisibleReactive.Get() }

// SetCursorVisible sets the cursor visibility within the blink cycle.
func (t *TextArea) SetCursorVisible(visible bool) error {
	return t.cursorVisibleReactive.Set(visible)
}

// CursorVisibleReactive returns the bound _cursor_visible reactive.
func (t *TextArea) CursorVisibleReactive() *txreactive.Reactive[bool] {
	return t.cursorVisibleReactive
}

// Suggestion returns the auto-complete suggestion (Python's suggestion
// reactive).
func (t *TextArea) Suggestion() string { return t.suggestionReactive.Get() }

// SetSuggestion sets the auto-complete suggestion.
func (t *TextArea) SetSuggestion(suggestion string) error {
	return t.suggestionReactive.Set(suggestion)
}

// SuggestionReactive returns the bound suggestion reactive.
func (t *TextArea) SuggestionReactive() *txreactive.Reactive[string] { return t.suggestionReactive }

// HideSuggestionOnBlur returns whether the suggestion is hidden when the
// TextArea does not have focus (Python's hide_suggestion_on_blur reactive).
func (t *TextArea) HideSuggestionOnBlur() bool { return t.hideSuggestionOnBlurReactive.Get() }

// SetHideSuggestionOnBlur sets whether the suggestion is hidden on blur.
func (t *TextArea) SetHideSuggestionOnBlur(hide bool) error {
	return t.hideSuggestionOnBlurReactive.Set(hide)
}

// HideSuggestionOnBlurReactive returns the bound hide_suggestion_on_blur
// reactive.
func (t *TextArea) HideSuggestionOnBlurReactive() *txreactive.Reactive[bool] {
	return t.hideSuggestionOnBlurReactive
}

// Placeholder returns the placeholder shown when the TextArea is empty
// (Python's placeholder reactive). The value may be a string, *Content or
// *richcore.Text.
func (t *TextArea) Placeholder() any { return t.placeholderReactive.Get() }

// SetPlaceholder sets the placeholder.
func (t *TextArea) SetPlaceholder(placeholder any) error {
	return t.placeholderReactive.Set(placeholder)
}

// PlaceholderReactive returns the bound placeholder reactive.
func (t *TextArea) PlaceholderReactive() *txreactive.Reactive[any] { return t.placeholderReactive }

// dispatchValidateSelection invokes a subclass ValidateSelection override when
// present, otherwise ValidateSelection.
func (t *TextArea) dispatchValidateSelection(selection TextAreaSelection) TextAreaSelection {
	if override, ok := t.outerSelf().(interface {
		ValidateSelection(TextAreaSelection) TextAreaSelection
	}); ok {
		return override.ValidateSelection(selection)
	}
	return t.ValidateSelection(selection)
}

// ValidateSelection clamps the selection to valid locations (Python's
// _validate_selection).
func (t *TextArea) ValidateSelection(selection TextAreaSelection) TextAreaSelection {
	return NewTextAreaSelection(t.ClampVisitable(selection.Start), t.ClampVisitable(selection.End))
}

// ---------------------------------------------------------------------------
// Theme and language management
// ---------------------------------------------------------------------------

// findTheme looks up a registered or builtin theme by name (Python's
// TextArea._set_theme lookup).
func (t *TextArea) findTheme(theme string) (*TextAreaTheme, error) {
	if themeObject, ok := t.themes[theme]; ok {
		return themeObject, nil
	}
	if builtin := GetBuiltinTextAreaTheme(theme); builtin != nil {
		return builtin, nil
	}
	return nil, NewThemeDoesNotExistError(theme)
}

// setTheme applies the named theme (Python's TextArea._set_theme). It panics
// with a *ThemeDoesNotExistError for an unknown theme, mirroring Python's
// ThemeDoesNotExist exception.
func (t *TextArea) setTheme(theme string) {
	themeObject, err := t.findTheme(theme)
	if err != nil {
		panic(err)
	}
	t.themeObject = themeObject.Clone()
	if themeObject != nil {
		baseStyle := themeObject.BaseStyle
		if baseStyle != nil {
			if baseStyle.Color != nil {
				_ = t.Styles().SetColor(widgetColorFromRich(baseStyle.Color))
			}
			if baseStyle.Bgcolor != nil {
				_ = t.Styles().SetBackground(widgetColorFromRich(baseStyle.Bgcolor))
			}
		} else {
			// When the theme doesn't define a base style (e.g. the `css`
			// theme), the TextArea background/color should fall back to its
			// CSS colors. Since these styles may have already been changed by
			// another theme, reset them to the default values.
			_ = t.Styles().SetColor(nil)
			_ = t.Styles().SetBackground(nil)
		}
	}
}

// WatchTheme applies the theme when the theme reactive changes (Python's
// _watch_theme).
func (t *TextArea) WatchTheme(theme string) {
	t.setTheme(theme)
}

// appThemeChanged re-applies the current theme when the app theme changes
// (Python's _app_theme_changed).
func (t *TextArea) appThemeChanged() {
	if t.themeObject != nil {
		t.setTheme(t.themeObject.Name)
	}
}

// appTheme returns the app's current theme, falling back to textual-dark
// (Python's `self.app.current_theme`).
func (t *TextArea) appTheme() *Theme {
	app := t.App()
	if app != nil {
		if getter, ok := app.(interface{ CurrentTheme() *Theme }); ok {
			if theme := getter.CurrentTheme(); theme != nil {
				return theme
			}
		}
	}
	if theme := BuiltinThemes["textual-dark"]; theme != nil {
		return theme
	}
	return &Theme{Name: "textual-dark"}
}

// AvailableThemes returns the names of the themes available to this TextArea
// (Python's available_themes property).
func (t *TextArea) AvailableThemes() map[string]struct{} {
	themes := map[string]struct{}{}
	for _, theme := range BuiltinTextAreaThemes() {
		if theme != nil {
			themes[theme.Name] = struct{}{}
		}
	}
	for name := range t.themes {
		themes[name] = struct{}{}
	}
	return themes
}

// RegisterTheme registers a theme for use by this TextArea (Python's
// register_theme).
func (t *TextArea) RegisterTheme(theme *TextAreaTheme) {
	t.themes[theme.Name] = theme
}

// AvailableLanguages returns the names of languages available to this
// TextArea (Python's available_languages property).
func (t *TextArea) AvailableLanguages() map[string]struct{} {
	languages := make(map[string]struct{}, len(BuiltinLanguages)+len(t.languages))
	for _, name := range BuiltinLanguages {
		languages[name] = struct{}{}
	}
	for name := range t.languages {
		languages[name] = struct{}{}
	}
	return languages
}

// RegisterLanguage registers a language and corresponding highlight query
// (Python's register_language).
func (t *TextArea) RegisterLanguage(name string, language any, highlightQuery string) {
	t.languages[name] = NewTextAreaLanguage(name, language, highlightQuery)
}

// UpdateHighlightQuery updates the highlight query for an already registered
// language (Python's update_highlight_query).
func (t *TextArea) UpdateHighlightQuery(name string, highlightQuery string) {
	if language, ok := t.languages[name]; ok {
		language.HighlightQuery = highlightQuery
		t.languages[name] = language
	} else {
		t.languages[name] = NewTextAreaLanguage(name, nil, highlightQuery)
	}
	if name == t.Language() {
		t.setDocument(t.Text(), name)
	}
}

// getBuiltinHighlightQuery returns the highlight query for a builtin language
// (Python's _get_builtin_highlight_query). It returns "" when the query file
// cannot be read.
func (t *TextArea) getBuiltinHighlightQuery(languageName string) string {
	data, err := textAreaHighlightQueries.ReadFile("ref/textual/src/textual/tree-sitter/highlights/" + languageName + ".scm")
	if err != nil {
		return ""
	}
	return string(data)
}

// setDocument constructs and installs an appropriate document (Python's
// _set_document).
func (t *TextArea) setDocument(text string, language string) {
	t.highlightQuery = nil
	var document DocumentBase
	if TreeSitter && language != "" {
		document = t.createSyntaxDocument(text, language)
	} else {
		// Either tree-sitter is unavailable, or no language was supplied: use
		// a plain-text document.
		document = NewDocument(text)
	}

	t.Document = document
	tabWidth := t.IndentWidth()
	t.WrappedDocument = NewWrappedDocument(document, 0, tabWidth)
	t.Navigator = NewDocumentNavigator(t.WrappedDocument)
	t.buildHighlightMap()
	t.moveCursor(Location{}, false, false, true)
	t.rewrapAndRefreshVirtualSize()
}

// createSyntaxDocument creates a syntax-aware document for language, falling
// back to a plain document when tree-sitter is unavailable.
func (t *TextArea) createSyntaxDocument(text, language string) DocumentBase {
	highlightQuery, documentLanguage := t.resolveLanguageQuery(language)
	if documentLanguage == nil {
		panic(NewLanguageDoesNotExistError(language))
	}
	syntaxDocument, err := NewSyntaxAwareDocument(text, documentLanguage)
	if err != nil {
		return NewDocument(text)
	}
	t.highlightQuery = syntaxDocument.PrepareQuery(highlightQuery)
	return syntaxDocument
}

// resolveLanguageQuery returns the highlight query and tree-sitter language
// for language.
func (t *TextArea) resolveLanguageQuery(language string) (highlightQuery string, documentLanguage any) {
	if registered, ok := t.languages[language]; ok {
		// User-registered languages take priority.
		highlightQuery = registered.HighlightQuery
		documentLanguage = registered.Language
		if documentLanguage == nil {
			documentLanguage = GetLanguage(language)
		}
		return highlightQuery, documentLanguage
	}
	// No user-registered language, so attempt to use a built-in language.
	return t.getBuiltinHighlightQuery(language), GetLanguage(language)
}

// WatchLanguage rebuilds the document when the language changes (Python's
// _watch_language).
func (t *TextArea) WatchLanguage(language string) {
	t.setDocument(t.Document.Text(), language)
}

// buildHighlightMap queries the tree for ranges to highlight and updates the
// internal highlights mapping (Python's _build_highlight_map).
func (t *TextArea) buildHighlightMap() {
	t.lineCacheMu.Lock()
	t.lineCache.Clear()
	t.lineCacheMu.Unlock()
	clear(t.highlights)
	if t.highlightQuery == nil {
		return
	}
	captures := t.Document.QuerySyntaxTree(t.highlightQuery, nil, nil)
	// Go maps have no insertion order; sort capture names so highlight
	// processing (and therefore style stacking) is deterministic.
	highlightNames := make([]string, 0, len(captures))
	for highlightName := range captures {
		highlightNames = append(highlightNames, highlightName)
	}
	sort.Strings(highlightNames)
	for _, highlightName := range highlightNames {
		nodes := captures[highlightName]
		for _, node := range nodes {
			if node == nil {
				continue
			}
			nodeStartRow, nodeStartColumn := node.StartPoint()
			nodeEndRow, nodeEndColumn := node.EndPoint()
			if nodeStartRow == nodeEndRow {
				end := nodeEndColumn
				t.highlights[nodeStartRow] = append(t.highlights[nodeStartRow], TextAreaHighlight{
					Start: nodeStartColumn,
					End:   &end,
					Name:  highlightName,
				})
			} else {
				// Add the first line of the node range.
				t.highlights[nodeStartRow] = append(t.highlights[nodeStartRow], TextAreaHighlight{
					Start: nodeStartColumn,
					End:   nil,
					Name:  highlightName,
				})
				// Add the middle lines - entire row of this node is highlighted.
				for nodeRow := nodeStartRow + 1; nodeRow < nodeEndRow; nodeRow++ {
					t.highlights[nodeRow] = append(t.highlights[nodeRow], TextAreaHighlight{
						Start: 0,
						End:   nil,
						Name:  highlightName,
					})
				}
				// Add the last line of the node range.
				end := nodeEndColumn
				t.highlights[nodeEndRow] = append(t.highlights[nodeEndRow], TextAreaHighlight{
					Start: 0,
					End:   &end,
					Name:  highlightName,
				})
			}
		}
	}
}

// IsSyntaxAware reports whether the TextArea is currently parsing document
// content with tree-sitter (Python's is_syntax_aware property).
func (t *TextArea) IsSyntaxAware() bool {
	_, ok := t.Document.(*SyntaxAwareDocument)
	return ok
}

// ---------------------------------------------------------------------------
// Text content and document sizing
// ---------------------------------------------------------------------------

// Text returns the entire text content of the document (Python's text
// property).
func (t *TextArea) Text() string { return t.Document.Text() }

// SetText replaces the text currently in the TextArea (Python's text setter).
// This is an alias of LoadText and clears the edit history.
func (t *TextArea) SetText(value string) { t.LoadText(value) }

// LoadText loads text into the TextArea, replacing the current text and
// clearing the edit history (Python's load_text).
func (t *TextArea) LoadText(text string) {
	t.History.Clear()
	t.setDocument(text, t.Language())
	t.PostMessage(NewTextAreaChanged(t))
	t.callUpdateSuggestion()
}

// SelectedText returns the text between the start and end points of the
// current selection (Python's selected_text property).
func (t *TextArea) SelectedText() string {
	selection := t.Selection()
	return t.GetTextRange(selection.Start, selection.End)
}

// MatchingBracketLocation returns the location of the matching bracket, if
// there is one (Python's matching_bracket_location property).
func (t *TextArea) MatchingBracketLocation() *Location { return t.matchingBracketLocation }

// GetTextRange returns the text between a start and end location (Python's
// get_text_range).
func (t *TextArea) GetTextRange(start, end Location) string {
	top, bottom := taLocationSorted(start, end)
	return t.Document.GetTextRange(top, bottom)
}

// WrapWidth returns the width which gets used when the document wraps,
// accounting for gutter, scrollbars, etc. (Python's wrap_width property).
func (t *TextArea) WrapWidth() int {
	width := t.ScrollableContentRegion().Width
	cursorWidth := 1
	if t.SoftWrap() {
		return max(0, width-t.GutterWidth()-cursorWidth)
	}
	return 0
}

// GutterWidth returns the cell-width of the line number column, or 0 when
// line numbers are hidden (Python's gutter_width property).
func (t *TextArea) GutterWidth() int {
	gutterMargin := 2
	if t.ShowLineNumbers() {
		lastNumber := t.Document.LineCount() - 1 + t.LineNumberStart()
		return len(strconv.Itoa(lastNumber)) + gutterMargin
	}
	return 0
}

// rewrapAndRefreshVirtualSize wraps the document and refreshes the virtual
// size (Python's _rewrap_and_refresh_virtual_size).
func (t *TextArea) rewrapAndRefreshVirtualSize() {
	t.WrappedDocument.Wrap(t.WrapWidth(), t.IndentWidth())
	t.lineCacheMu.Lock()
	t.lineCache.Clear()
	t.lineCacheMu.Unlock()
	t.refreshSize()
}

// refreshSize updates the virtual size of the TextArea (Python's
// _refresh_size).
func (t *TextArea) refreshSize() {
	if t.SoftWrap() {
		_ = t.SetVirtualSize(txgeom.Size{Width: 0, Height: t.WrappedDocument.Height()})
	} else {
		// +1 width to make space for the cursor resting at the end of the line
		size := t.Document.GetSize(t.IndentWidth())
		_ = t.SetVirtualSize(txgeom.Size{Width: size.Width + t.GutterWidth() + 1, Height: size.Height})
	}
	t.RefreshScrollbars()
}

// OnResize rewraps the document and refreshes the virtual size when the widget
// is resized (Python's _on_resize).
func (t *TextArea) OnResize() {
	t.rewrapAndRefreshVirtualSize()
}

// WatchShowLineNumbers recalculates when line number visibility changes
// (Python's _watch_show_line_numbers).
func (t *TextArea) WatchShowLineNumbers() {
	t.rewrapAndRefreshVirtualSize()
	t.ScrollCursorVisible()
}

// WatchLineNumberStart recalculates when the first line number changes
// (Python's _watch_line_number_start).
func (t *TextArea) WatchLineNumberStart() {
	t.rewrapAndRefreshVirtualSize()
	t.ScrollCursorVisible()
}

// WatchIndentWidth recalculates when the indent width changes (Python's
// _watch_indent_width).
func (t *TextArea) WatchIndentWidth() {
	t.rewrapAndRefreshVirtualSize()
	t.ScrollCursorVisible()
}

// WatchShowVerticalScrollbar recalculates when the vertical scrollbar is
// shown or hidden (Python's _watch_show_vertical_scrollbar).
func (t *TextArea) WatchShowVerticalScrollbar() {
	if t.WrapWidth() != 0 {
		t.rewrapAndRefreshVirtualSize()
	}
	t.ScrollCursorVisible()
}

// WatchSoftWrap recalculates when soft wrapping is toggled (Python's
// _watch_soft_wrap).
func (t *TextArea) WatchSoftWrap() {
	t.rewrapAndRefreshVirtualSize()
	t.CallAfterRefresh(func() { t.ScrollCursorVisible(true) })
}

// drawCursor reports whether the cursor should be drawn (Python's _draw_cursor
// property).
func (t *TextArea) drawCursor() bool {
	if t.ReadOnly() {
		// If we are in read only mode, we don't want the cursor to blink.
		return t.ShowCursor() && t.HasFocus()
	}
	return t.HasFocus() && !t.CursorBlink() || (t.CursorBlink() && t.CursorVisible())
}

// hasCursor reports whether there is a usable cursor (Python's _has_cursor
// property).
func (t *TextArea) hasCursor() bool {
	return !t.ReadOnly() || t.ShowCursor()
}

// UpdateSuggestion is a hook to update the suggestion attribute (Python's
// update_suggestion).
func (t *TextArea) UpdateSuggestion() {}

// callUpdateSuggestion invokes a subclass UpdateSuggestion override when
// present, otherwise UpdateSuggestion.
func (t *TextArea) callUpdateSuggestion() {
	if override, ok := t.outerSelf().(interface{ UpdateSuggestion() }); ok {
		override.UpdateSuggestion()
		return
	}
	t.UpdateSuggestion()
}

// NotifyStyleUpdate clears the line cache and updates styles (Python's
// notify_style_update).
func (t *TextArea) NotifyStyleUpdate() {
	t.lockRender()
	defer t.unlockRender()
	t.lineCacheMu.Lock()
	t.lineCache.Clear()
	t.lineCacheMu.Unlock()
	t.Widget.NotifyStyleUpdate()
}

// lockRender acquires the render mutex, allowing the goroutine that already
// holds it to re-enter. This is required because a size update or render can
// dispatch reactive watchers (for example scroll position changes) that
// refresh the widget.
func (t *TextArea) lockRender() {
	goroutine := currentGoroutineID()
	if goroutine != 0 && t.renderOwner.Load() == goroutine {
		t.renderDepth++
		return
	}
	t.renderMu.Lock()
	t.renderOwner.Store(goroutine)
	t.renderDepth = 1
}

// unlockRender releases one level of the render mutex.
func (t *TextArea) unlockRender() {
	t.renderDepth--
	if t.renderDepth <= 0 {
		t.renderDepth = 0
		t.renderOwner.Store(0)
		t.renderMu.Unlock()
	}
}

// CheckConsumeKey reports whether the widget may consume the given key
// (Python's check_consume_key).
func (t *TextArea) CheckConsumeKey(key string, character *string) bool {
	if t.ReadOnly() {
		// In read only mode we don't consume any key events.
		return false
	}
	if t.TabBehavior == TabBehaviorIndent && key == "tab" {
		// If tab_behavior is indent, then we consume the tab.
		return true
	}
	// Otherwise we capture all printable keys.
	return character != nil && taIsPrintableString(*character)
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// GetLine retrieves the line at the given line index as a rich Text
// (Python's get_line).
func (t *TextArea) GetLine(lineIndex int) *richcore.Text {
	lineString := t.Document.GetLine(lineIndex)
	return richcore.NewText(lineString, richcore.WithTextEnd(""), richcore.WithTextNoWrap(true))
}

// Refresh requests a refresh of the widget (Python's Widget.refresh). It
// serializes with TextArea.RenderLines.
func (t *TextArea) Refresh(options ...DOMRefreshOption) *Widget {
	t.lockRender()
	defer t.unlockRender()
	return t.Widget.Refresh(options...)
}

// RefreshRegions requests a refresh of specific screen regions (Python's
// Widget.refresh(regions)). It serializes with TextArea.RenderLines.
func (t *TextArea) RefreshRegions(regions []txgeom.Region, options ...DOMRefreshOption) *Widget {
	t.lockRender()
	defer t.unlockRender()
	return t.Widget.RefreshRegions(regions, options...)
}

// RefreshLines requests a refresh of the given lines (Python's
// ScrollView.refresh_lines). It serializes with TextArea.RenderLines.
func (t *TextArea) RefreshLines(yStart int, lineCount ...int) {
	t.lockRender()
	defer t.unlockRender()
	t.ScrollView.RefreshLines(yStart, lineCount...)
}

// SetDirty marks the widget as needing a repaint. The embedded Widget's style
// caches are mutated here, so it serializes with rendering.
func (t *TextArea) SetDirty(regions ...txgeom.Region) {
	t.lockRender()
	defer t.unlockRender()
	t.Widget.SetDirty(regions...)
}

// ExchangeRepaintRegions returns the regions needing repaint. It serializes
// with rendering and refreshes because it reads and clears the repaint map.
func (t *TextArea) ExchangeRepaintRegions() []txgeom.Region {
	t.lockRender()
	defer t.unlockRender()
	return t.Widget.ExchangeRepaintRegions()
}

// SizeUpdated updates the TextArea's size (Python's ScrollView._size_updated).
// It serializes with rendering because ScrollView.SizeUpdated clears the
// style cache.
func (t *TextArea) SizeUpdated(size txgeom.Size, virtualSize txgeom.Size, containerSize txgeom.Size, layout ...bool) bool {
	t.lockRender()
	defer t.unlockRender()
	return t.ScrollView.SizeUpdated(size, virtualSize, containerSize, layout...)
}

// WatchScrollX is called when the horizontal scroll position changes
// (Python's ScrollView.watch_scroll_x followed by TextArea's private watcher).
// It serializes with rendering because ScrollView updates screen regions.
func (t *TextArea) WatchScrollX(oldValue, newValue float64) {
	t.lockRender()
	defer t.unlockRender()
	t.ScrollView.WatchScrollX(oldValue, newValue)
}

// WatchScrollY is called when the vertical scroll position changes
// (Python's ScrollView.watch_scroll_y followed by TextArea's private watcher).
// It serializes with rendering because ScrollView updates screen regions.
func (t *TextArea) WatchScrollY(oldValue, newValue float64) {
	t.lockRender()
	defer t.unlockRender()
	t.ScrollView.WatchScrollY(oldValue, newValue)
}

// RenderLines renders the widget into lines (Python's render_lines).
func (t *TextArea) RenderLines(crop txgeom.Region) []*txrender.Strip {
	t.lockRender()
	defer t.unlockRender()
	if theme := t.themeObject; theme != nil {
		theme.ApplyCSS(t)
	}
	return t.Widget.RenderLines(crop)
}

// placeholderTruthy reports whether the placeholder value is truthy in
// Python's sense.
func (t *TextArea) placeholderTruthy() bool {
	switch value := t.Placeholder().(type) {
	case nil:
		return false
	case string:
		return value != ""
	case *Content:
		return value != nil && value.Bool()
	case Content:
		return value.Bool()
	case *richcore.Text:
		return value != nil && value.Plain() != ""
	default:
		return true
	}
}

// taStyleTruthy reports whether a rich style pointer is truthy (a nil or null
// style is falsy, matching rich's Style.__bool__).
func taStyleTruthy(style *richstyle.Style) bool {
	return style != nil && !style.IsNull()
}

// RenderLine renders a single line of the TextArea (Python's render_line).
//
// y is the Y coordinate of the line relative to the widget region.
func (t *TextArea) RenderLine(y int) *txrender.Strip {
	t.lockRender()
	defer t.unlockRender()
	if line, ok := t.placeholderLine(y); ok {
		return line
	}

	scrollX, scrollY := t.ScrollOffset().X, t.ScrollOffset().Y
	absoluteY := scrollY + y
	selection := t.Selection()
	cursorY := t.cursorOffset.Y
	cacheKey := t.lineCacheKey(selection, scrollX, absoluteY, cursorY)
	t.lineCacheMu.Lock()
	cached, ok := t.lineCache.Get(cacheKey)
	t.lineCacheMu.Unlock()
	if ok {
		return cached
	}
	line := t.renderLineInternal(y)
	t.lineCacheMu.Lock()
	t.lineCache.Set(cacheKey, line)
	t.lineCacheMu.Unlock()
	return line
}

// placeholderLine renders the placeholder line at y when the text is empty and
// a placeholder is set. It reports whether a placeholder line was rendered.
func (t *TextArea) placeholderLine(y int) (*txrender.Strip, bool) {
	if t.Text() != "" || !t.placeholderTruthy() {
		return nil, false
	}
	placeholderContent, err := ContentFromText(t.Placeholder())
	if err != nil {
		panic(err)
	}
	placeholderLines := placeholderContent.Wrap(t.ContentSize().Width)
	if y < 0 || y >= len(placeholderLines) {
		return nil, false
	}
	style := t.GetVisualStyle(TextAreaPlaceholderComponent)
	content := t.stylizePlaceholderCursor(placeholderLines[y].Stylize(style), y)
	return txrender.NewStrip(content.RenderSegments(t.VisualStyle(), ""), content.CellLength()), true
}

// stylizePlaceholderCursor applies the cursor style to the placeholder's
// cursor cell when the cursor is drawn on the first line.
func (t *TextArea) stylizePlaceholderCursor(content *Content, y int) *Content {
	if !t.drawCursor() || y != 0 {
		return content
	}
	theme := t.themeObject
	if theme == nil || !taStyleTruthy(theme.CursorStyle) {
		return content
	}
	return content.Stylize(StyleFromRichStyle(*theme.CursorStyle), 0, 1)
}

// lineCacheKey builds the render_line cache key (Python's cache_key tuple).
func (t *TextArea) lineCacheKey(selection TextAreaSelection, scrollX, absoluteY, cursorY int) textAreaLineCacheKey {
	selectionKey := selection
	selectionIsBool := false
	selectionBool := false
	if !selection.ContainsLine(absoluteY) && !t.SoftWrap() {
		selectionIsBool = true
		selectionBool = selection.End.Row == absoluteY
		selectionKey = TextAreaSelection{}
	}

	var cursorEnd Location
	hasCursorEnd := false
	if t.CursorVisible() && t.CursorBlink() && absoluteY == cursorY {
		cursorEnd = selection.End
		hasCursorEnd = true
	}

	var matchLocation Location
	hasMatch := false
	if t.matchingBracketLocation != nil {
		matchLocation = *t.matchingBracketLocation
		hasMatch = true
	}

	return textAreaLineCacheKey{
		size:                    t.Size(),
		scrollX:                 scrollX,
		absoluteY:               absoluteY,
		selection:               selectionKey,
		selectionIsBool:         selectionIsBool,
		selectionBool:           selectionBool,
		cursorEnd:               cursorEnd,
		hasCursorEnd:            hasCursorEnd,
		theme:                   t.Theme(),
		matchingBracketLocation: matchLocation,
		hasMatchingBracket:      hasMatch,
		matchCursorBracket:      t.MatchCursorBracket(),
		softWrap:                t.SoftWrap(),
		showLineNumbers:         t.ShowLineNumbers(),
		readOnly:                t.ReadOnly(),
		showCursor:              t.ShowCursor(),
		suggestion:              t.Suggestion(),
	}
}

// renderLineInternal renders a single line without caching (Python's
// _render_line).
func (t *TextArea) renderLineInternal(y int) *txrender.Strip {
	theme := t.themeObject
	baseStyle := t.RichStyle()
	if theme != nil && theme.BaseStyle != nil {
		baseStyle = *theme.BaseStyle
	}

	wrappedDocument := t.WrappedDocument
	scrollX, scrollY := t.ScrollOffset().X, t.ScrollOffset().Y

	// Account for how much the TextArea is scrolled.
	yOffset := y + scrollY

	// If we're beyond the height of the document, render blank lines.
	if yOffset >= wrappedDocument.Height() {
		return txrender.BlankStrip(t.Size().Width, baseStyle)
	}

	lineIndex, sectionOffset, ok := wrappedDocument.offsetToLineInfoAt(yOffset)
	if !ok {
		return txrender.BlankStrip(t.Size().Width, baseStyle)
	}

	line := t.GetLine(lineIndex)
	lineCharacterCount := line.Len()
	line.SetTabSize(t.IndentWidth())
	line.SetLength(lineCharacterCount + 1) // space at end for cursor
	virtualWidth := t.VirtualSize().Width

	selection := t.Selection()
	start, end := selection.Start, selection.End
	cursorRow, cursorColumn := end.Row, end.Column

	selectionTop, selectionBottom := taLocationSorted(selection.Start, selection.End)
	selectionTopRow, selectionTopColumn := selectionTop.Row, selectionTop.Column
	selectionBottomRow, selectionBottomColumn := selectionBottom.Row, selectionBottom.Column

	highlightCursorLine := t.HighlightCursorLine() && t.hasCursor()
	var cursorLineStyle *richstyle.Style
	if theme != nil && highlightCursorLine {
		cursorLineStyle = theme.CursorLineStyle
	}
	hasCursor := t.hasCursor()
	if hasCursor && taStyleTruthy(cursorLineStyle) && cursorRow == lineIndex {
		line.Stylize(*cursorLineStyle)
	}

	// Selection styling.
	applySelectionStyle(line, theme, start, end, lineIndex,
		selectionTopRow, selectionTopColumn, selectionBottomRow, selectionBottomColumn, lineCharacterCount)

	// Syntax highlights.
	t.applySyntaxHighlights(line, theme, lineIndex)

	// Highlight the cursor.
	line = t.applyCursorHighlights(line, theme, lineIndex, cursorRow, cursorColumn, hasCursor, start == end)

	// Build the gutter text for this line.
	gutterWidth := t.GutterWidth()
	gutterSegments := t.gutterSegmentsForLine(theme, lineIndex, sectionOffset, gutterWidth, cursorRow, highlightCursorLine)

	line = t.wrapRenderedLine(line, wrappedDocument, lineIndex, sectionOffset)

	baseWidth := max(virtualWidth, t.Region().Width)
	if t.SoftWrap() {
		baseWidth = t.ScrollableContentRegion().Width
	}
	targetWidth := baseWidth - t.GutterWidth()

	// Crop the line to show only the visible part (some may be scrolled out of view).
	console := t.Console()
	textStrip := txrender.NewStrip(line.RenderSegments(console), line.CellLen())
	if !t.SoftWrap() {
		textStrip = textStrip.Crop(scrollX, scrollX+virtualWidth)
	}

	// Stylize the line the cursor is currently on.
	var lineStylePtr *richstyle.Style
	if cursorRow == lineIndex && t.HighlightCursorLine() {
		lineStylePtr = cursorLineStyle
	} else if theme != nil {
		lineStylePtr = theme.BaseStyle
	}

	textStrip = textStrip.ExtendCellLength(targetWidth, lineStylePtr)
	if len(gutterSegments) > 0 {
		gutterStrip := txrender.NewStrip(gutterSegments, gutterWidth)
		strip := txrender.JoinStrips([]*txrender.Strip{gutterStrip, textStrip})
		return strip.ApplyStyle(baseStyle)
	}
	return textStrip.ApplyStyle(baseStyle)
}

// applySelectionStyle applies the selection highlight to line when it
// intersects the selection range.
func applySelectionStyle(
	line *richcore.Text,
	theme *TextAreaTheme,
	start, end Location,
	lineIndex int,
	selectionTopRow, selectionTopColumn int,
	selectionBottomRow, selectionBottomColumn int,
	lineCharacterCount int,
) {
	if start == end || lineIndex < selectionTopRow || lineIndex > selectionBottomRow {
		return
	}
	selectionStyle := taThemeSelectionStyle(theme)
	if !taStyleTruthy(selectionStyle) {
		return
	}
	applySelectionRange(line, selectionStyle, lineIndex, end.Row, lineCharacterCount,
		selectionTopRow, selectionTopColumn, selectionBottomRow, selectionBottomColumn)
}

// taThemeSelectionStyle returns theme.SelectionStyle, if any.
func taThemeSelectionStyle(theme *TextAreaTheme) *richstyle.Style {
	if theme == nil {
		return nil
	}
	return theme.SelectionStyle
}

// applySelectionRange highlights line according to where it falls in the
// selection.
func applySelectionRange(
	line *richcore.Text,
	selectionStyle *richstyle.Style,
	lineIndex, cursorRow, lineCharacterCount int,
	selectionTopRow, selectionTopColumn int,
	selectionBottomRow, selectionBottomColumn int,
) {
	switch {
	case lineCharacterCount == 0 && lineIndex != cursorRow:
		// A simple highlight to show empty lines are included in the selection.
		line.SetPlain("▌")
		line.Stylize(richstyle.NewStyle(richstyle.WithColor(selectionStyle.Bgcolor)))
	case lineIndex == selectionTopRow && selectionTopRow == selectionBottomRow:
		// Selection within a single line.
		line.Stylize(*selectionStyle, selectionTopColumn, selectionBottomColumn)
	case lineIndex == selectionTopRow:
		// Selection spanning multiple lines.
		line.Stylize(*selectionStyle, selectionTopColumn, lineCharacterCount)
	case lineIndex == selectionBottomRow:
		line.Stylize(*selectionStyle, 0, selectionBottomColumn)
	default:
		line.Stylize(*selectionStyle, 0, lineCharacterCount)
	}
}

// applySyntaxHighlights applies tree-sitter syntax highlights to line.
func (t *TextArea) applySyntaxHighlights(line *richcore.Text, theme *TextAreaTheme, lineIndex int) {
	if len(t.highlights) == 0 || theme == nil {
		return
	}
	lineBytes := []byte(line.Plain())
	byteToCodepoint := buildByteToCodepointDict(lineBytes)
	lineHighlights := t.highlights[lineIndex]
	for _, highlight := range lineHighlights {
		nodeStyle, ok := theme.SyntaxStyles[highlight.Name]
		if !ok {
			continue
		}
		startCodepoint := byteToCodepoint[highlight.Start]
		endCodepoint, hasEnd := syntaxHighlightEndCodepoint(byteToCodepoint, highlight)
		if hasEnd {
			line.Stylize(nodeStyle, startCodepoint, endCodepoint)
		} else {
			line.Stylize(nodeStyle, startCodepoint)
		}
	}
}

// syntaxHighlightEndCodepoint resolves the end code point of highlight.
func syntaxHighlightEndCodepoint(byteToCodepoint map[int]int, highlight TextAreaHighlight) (int, bool) {
	if highlight.End == nil || *highlight.End == 0 {
		return 0, false
	}
	codepoint, ok := byteToCodepoint[*highlight.End]
	return codepoint, ok
}

// applyCursorHighlights applies bracket, suggestion and cursor highlighting
// for the line. It returns the (possibly rebuilt) line.
func (t *TextArea) applyCursorHighlights(
	line *richcore.Text,
	theme *TextAreaTheme,
	lineIndex, cursorRow, cursorColumn int,
	hasCursor, selectionEmpty bool,
) *richcore.Text {
	matchingBracket := t.matchingBracketLocation
	drawMatchedBrackets := hasCursor && t.MatchCursorBracket() && matchingBracket != nil && selectionEmpty
	if cursorRow == lineIndex {
		applyCursorBracketHighlight(line, theme, cursorColumn, drawMatchedBrackets)
		line = t.applyCursorSuggestion(line, cursorColumn)
		t.applyCursorStyle(line, theme, cursorColumn)
	}
	applyPartnerBracketHighlight(line, theme, lineIndex, matchingBracket, drawMatchedBrackets)
	return line
}

// applyCursorBracketHighlight highlights the bracket under the cursor.
func applyCursorBracketHighlight(line *richcore.Text, theme *TextAreaTheme, cursorColumn int, drawMatchedBrackets bool) {
	if !drawMatchedBrackets {
		return
	}
	var matchingBracketStyle *richstyle.Style
	if theme != nil {
		matchingBracketStyle = theme.BracketMatchingStyle
	}
	if taStyleTruthy(matchingBracketStyle) {
		line.Stylize(*matchingBracketStyle, cursorColumn, cursorColumn+1)
	}
}

// applyCursorSuggestion inserts the suggestion at the cursor position.
func (t *TextArea) applyCursorSuggestion(line *richcore.Text, cursorColumn int) *richcore.Text {
	if t.Suggestion() == "" || (!t.HasFocus() && t.HideSuggestionOnBlur()) {
		return line
	}
	suggestionStyle := taComponentRichStyle(t, []string{TextAreaSuggestionComponent}, false)
	return richcore.TextAssemble([]any{
		line.GetItemSlice(0, cursorColumn),
		richcore.TextPart{Text: t.Suggestion(), Style: suggestionStyle},
		line.GetItemSlice(cursorColumn, line.Len()),
	})
}

// applyCursorStyle styles the cursor cell.
func (t *TextArea) applyCursorStyle(line *richcore.Text, theme *TextAreaTheme, cursorColumn int) {
	if !t.drawCursor() {
		return
	}
	var cursorStyle *richstyle.Style
	if theme != nil {
		cursorStyle = theme.CursorStyle
	}
	if taStyleTruthy(cursorStyle) {
		line.Stylize(*cursorStyle, cursorColumn, cursorColumn+1)
	}
}

// applyPartnerBracketHighlight highlights the matching bracket when it is on
// the same line.
func applyPartnerBracketHighlight(
	line *richcore.Text,
	theme *TextAreaTheme,
	lineIndex int,
	matchingBracket *Location,
	drawMatchedBrackets bool,
) {
	if !drawMatchedBrackets || theme == nil || matchingBracket == nil {
		return
	}
	if matchingBracket.Row == lineIndex && taStyleTruthy(theme.BracketMatchingStyle) {
		line.Stylize(*theme.BracketMatchingStyle, matchingBracket.Column, matchingBracket.Column+1)
	}
}

// gutterSegmentsForLine builds the gutter text for this line.
func (t *TextArea) gutterSegmentsForLine(
	theme *TextAreaTheme,
	lineIndex, sectionOffset, gutterWidth, cursorRow int,
	highlightCursorLine bool,
) []richcore.Segment {
	if !t.ShowLineNumbers() {
		return nil
	}
	gutterStyle := taGutterStyle(theme, cursorRow == lineIndex && highlightCursorLine)
	gutterWidthNoMargin := gutterWidth - 2
	gutterContent := ""
	if sectionOffset == 0 {
		gutterContent = strconv.Itoa(lineIndex + t.LineNumberStart())
	}
	gutterText := fmt.Sprintf("%*s  ", gutterWidthNoMargin, gutterContent)
	return []richcore.Segment{{Text: gutterText, Style: gutterStyle}}
}

// taGutterStyle returns the gutter style for the given line.
func taGutterStyle(theme *TextAreaTheme, cursorLine bool) *richstyle.Style {
	if theme == nil {
		return nil
	}
	if cursorLine {
		return theme.CursorLineGutterStyle
	}
	return theme.GutterStyle
}

// wrapRenderedLine splits line into wrapped sections and expands tabs in the
// selected section.
func (t *TextArea) wrapRenderedLine(line *richcore.Text, wrappedDocument *WrappedDocument, lineIndex, sectionOffset int) *richcore.Text {
	wrapOffsets := wrappedDocument.GetOffsets(lineIndex)
	if len(wrapOffsets) == 0 {
		line.ExpandTabs(t.IndentWidth())
		return line
	}
	sections := line.Divide(wrapOffsets...)
	line = sections.GetItem(sectionOffset)
	lineTabWidths := wrappedDocument.GetTabWidths(lineIndex)
	line.SetEnd("")

	// Count the tabs before this section.
	tabsBefore := 0
	for sectionIndex := 0; sectionIndex < sectionOffset; sectionIndex++ {
		tabsBefore += strings.Count(sections.GetItem(sectionIndex).Plain(), "\t")
	}
	// Count the tabs in this section.
	tabsWithin := strings.Count(line.Plain(), "\t")
	sectionTabWidths := taIntSlice(lineTabWidths, tabsBefore, tabsBefore+tabsWithin)
	return txcells.ExpandTextTabsFromWidths(line, sectionTabWidths)
}

// taIntSlice implements Python's sequence[start:stop] slice semantics for
// integer slices.
func taIntSlice(sequence []int, start, end int) []int {
	n := len(sequence)
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += n
		if end < 0 {
			end = 0
		}
	}
	if start > n {
		start = n
	}
	if end > n {
		end = n
	}
	if end < start {
		end = start
	}
	return sequence[start:end]
}

// ---------------------------------------------------------------------------
// Editing and undo/redo
// ---------------------------------------------------------------------------

// Edit performs an Edit on the document (Python's edit).
func (t *TextArea) Edit(edit *Edit) EditResult {
	if strings.HasPrefix(t.Suggestion(), edit.Text) {
		_ = t.SetSuggestion(taRuneSliceFrom(t.Suggestion(), taRuneLen(edit.Text)))
	} else {
		_ = t.SetSuggestion("")
	}
	oldGutterWidth := t.GutterWidth()
	result := edit.Do(t)
	_ = t.History.Record(edit)
	newGutterWidth := t.GutterWidth()

	if oldGutterWidth != newGutterWidth {
		t.WrappedDocument.Wrap(t.WrapWidth(), t.IndentWidth())
	} else {
		t.WrappedDocument.WrapRange(edit.Top(), edit.Bottom(), result.EndLocation)
	}

	edit.After(t)
	t.buildHighlightMap()
	t.PostMessage(NewTextAreaChanged(t))
	t.callUpdateSuggestion()
	t.refreshSize()
	return result
}

// Undo undoes the edits since the last checkpoint (Python's undo).
func (t *TextArea) Undo() {
	if edits := t.History.PopUndo(); len(edits) > 0 {
		t.undoBatch(edits)
	}
}

// ActionUndo undoes the edits since the last checkpoint (Python's action_undo).
func (t *TextArea) ActionUndo() { t.Undo() }

// Redo redoes the most recently undone batch of edits (Python's redo).
func (t *TextArea) Redo() {
	if edits := t.History.PopRedo(); len(edits) > 0 {
		t.redoBatch(edits)
	}
}

// ActionRedo redoes the most recently undone batch of edits (Python's
// action_redo).
func (t *TextArea) ActionRedo() { t.Redo() }

// undoBatch undoes a batch of Edits (Python's _undo_batch).
func (t *TextArea) undoBatch(edits []*Edit) {
	if len(edits) == 0 {
		return
	}
	oldGutterWidth := t.GutterWidth()
	minimumTop := edits[len(edits)-1].Top()
	maximumOldBottom := Location{}
	maximumNewBottom := Location{}
	for index := len(edits) - 1; index >= 0; index-- {
		edit := edits[index]
		edit.Undo(t)
		endLocation := Location{}
		if edit.Result != nil {
			endLocation = edit.Result.EndLocation
		}
		if edit.Top().Less(minimumTop) {
			minimumTop = edit.Top()
		}
		if endLocation.Greater(maximumOldBottom) {
			maximumOldBottom = endLocation
		}
		if edit.Bottom().Greater(maximumNewBottom) {
			maximumNewBottom = edit.Bottom()
		}
	}

	newGutterWidth := t.GutterWidth()
	if oldGutterWidth != newGutterWidth {
		t.WrappedDocument.Wrap(t.WrapWidth(), t.IndentWidth())
	} else {
		t.WrappedDocument.WrapRange(minimumTop, maximumOldBottom, maximumNewBottom)
	}

	t.refreshSize()
	for index := len(edits) - 1; index >= 0; index-- {
		edits[index].After(t)
	}
	t.buildHighlightMap()
	t.PostMessage(NewTextAreaChanged(t))
	t.callUpdateSuggestion()
}

// redoBatch redoes a batch of Edits in order (Python's _redo_batch).
func (t *TextArea) redoBatch(edits []*Edit) {
	if len(edits) == 0 {
		return
	}
	oldGutterWidth := t.GutterWidth()
	minimumTop := edits[0].Top()
	maximumOldBottom := Location{}
	maximumNewBottom := Location{}
	for _, edit := range edits {
		edit.Do(t, false)
		endLocation := Location{}
		if edit.Result != nil {
			endLocation = edit.Result.EndLocation
		}
		if edit.Top().Less(minimumTop) {
			minimumTop = edit.Top()
		}
		if endLocation.Greater(maximumNewBottom) {
			maximumNewBottom = endLocation
		}
		if edit.Bottom().Greater(maximumOldBottom) {
			maximumOldBottom = edit.Bottom()
		}
	}

	newGutterWidth := t.GutterWidth()
	if oldGutterWidth != newGutterWidth {
		t.WrappedDocument.Wrap(t.WrapWidth(), t.IndentWidth())
	} else {
		t.WrappedDocument.WrapRange(minimumTop, maximumOldBottom, maximumNewBottom)
	}

	t.refreshSize()
	for _, edit := range edits {
		edit.After(t)
	}
	t.buildHighlightMap()
	t.PostMessage(NewTextAreaChanged(t))
	t.callUpdateSuggestion()
}

// ---------------------------------------------------------------------------
// Keyboard, mouse and paste handling
// ---------------------------------------------------------------------------

// OnKey handles key presses which correspond to document inserts (Python's
// _on_key).
func (t *TextArea) OnKey(event *Key) {
	if event == nil {
		return
	}
	t.restartBlink()

	if t.ReadOnly() {
		return
	}

	key := event.Key
	insertValues := map[string]string{keyNameEnter: "\n"}
	if t.TabBehavior == TabBehaviorIndent {
		if t.handleIndentKey(event, key) {
			return
		}
		insertValues["tab"] = t.tabInsertText()
	}

	_, isInsertValue := insertValues[key]
	if event.IsPrintable() || isInsertValue {
		event.Stop()
		event.PreventDefault()
		insert := insertValues[key]
		if !isInsertValue && event.Character != nil {
			insert = *event.Character
		}
		selection := t.Selection()
		t.replaceViaKeyboard(insert, selection.Start, selection.End)
	}
}

// handleIndentKey handles Escape when TabBehavior is TabBehaviorIndent,
// returning true when the key was consumed.
func (t *TextArea) handleIndentKey(event *Key, key string) bool {
	if key != keyNameEscape {
		return false
	}
	event.Stop()
	event.PreventDefault()
	if screen := t.Screen(); screen != nil {
		if focuser, ok := screen.(interface{ FocusNext(...any) any }); ok {
			_ = focuser.FocusNext()
		}
	}
	return true
}

// tabInsertText returns the text inserted for the Tab key.
func (t *TextArea) tabInsertText() string {
	if t.IndentType == IndentTypeTabs {
		return "\t"
	}
	return strings.Repeat(" ", t.findColumnsToNextTabStop())
}

// findColumnsToNextTabStop gets the number of cells to the next tab stop from
// the current cursor column (Python's _find_columns_to_next_tab_stop).
func (t *TextArea) findColumnsToNextTabStop() int {
	cursor := t.CursorLocation()
	lineText := t.Document.At(cursor.Row)
	indentWidth := t.IndentWidth()
	if lineText == "" {
		return indentWidth
	}
	widthBeforeCursor := t.GetColumnWidth(cursor.Row, cursor.Column)
	return indentWidth - ((indentWidth + widthBeforeCursor) % indentWidth)
}

// GetTargetDocumentLocation returns the row and column offset of a mouse event
// in document-space (Python's get_target_document_location).
func (t *TextArea) GetTargetDocumentLocation(event MouseEvent) Location {
	scrollX, scrollY := t.ScrollOffset().X, t.ScrollOffset().Y
	gutter := t.Gutter()
	targetX := event.X - t.GutterWidth() + scrollX - gutter.Left
	targetY := event.Y + scrollY - gutter.Top
	return t.WrappedDocument.OffsetToLocation(txgeom.Offset{X: targetX, Y: targetY})
}

// OnMount subscribes to the screen's text selection signal and starts the
// cursor blink timer (Python's _on_mount).
func (t *TextArea) OnMount(_ *Mount) {
	if screen := t.Screen(); screen != nil {
		if signal := inputTextSelectionSignal(screen); signal != nil {
			if node, ok := t.outerSelf().(txreactive.SignalNode); ok {
				_ = signal.Subscribe(node, func(any) {
					_ = t.SetSelection(TextAreaSelectionCursor(t.CursorLocation()))
				}, true)
			}
		}
	}

	// When `app.theme` reactive is changed, reset the theme to clear cached
	// styles. The watcher is registered on the app's message pump so it does
	// not race with the app's own reactive state.
	if app := t.App(); app != nil {
		watchTheme := func() {
			_ = t.Watch(app, "theme", func() { t.appThemeChanged() }, false)
		}
		if dn := domNodeOf(app); dn != nil && dn != domNodeOf(t) {
			dn.CallNext(watchTheme)
		} else {
			watchTheme()
		}
	}

	pause := !t.CursorBlink() || !t.HasFocus()
	t.blinkTimer = t.SetInterval(
		TextAreaCursorBlinkInterval,
		func() { t.toggleCursorBlinkVisible() },
		WithTimerPause(pause),
		WithTimerName("cursor blink"),
	)
}

// toggleCursorBlinkVisible toggles visibility of the cursor for the purposes
// of 'cursor blink' (Python's _toggle_cursor_blink_visible).
func (t *TextArea) toggleCursorBlinkVisible() {
	if !t.IsScreenActive() {
		return
	}
	_ = t.SetCursorVisible(!t.CursorVisible())
	cursorY := t.cursorOffset.Y
	t.RefreshLines(cursorY)
}

// WatchCursorVisible refreshes the cursor row when cursor visibility is
// toggled (Python's _watch__cursor_visible).
func (t *TextArea) WatchCursorVisible() {
	cursorY := t.cursorOffset.Y
	t.RefreshLines(cursorY)
}

// restartBlink resets the cursor blink timer (Python's _restart_blink).
func (t *TextArea) restartBlink() {
	if t.CursorBlink() {
		_ = t.SetCursorVisible(true)
		if t.IsMounted() && t.blinkTimer != nil {
			t.blinkTimer.Reset()
		}
	}
}

// pauseBlink pauses the cursor blinking but ensures it stays visible (Python's
// _pause_blink).
func (t *TextArea) pauseBlink(visible bool) {
	_ = t.SetCursorVisible(visible)
	if t.IsMounted() && t.blinkTimer != nil {
		t.blinkTimer.Pause()
	}
}

// OnMouseDown updates the cursor position, and begins a selection using the
// mouse (Python's _on_mouse_down).
func (t *TextArea) OnMouseDown(event *MouseDown) {
	if event == nil {
		return
	}
	target := t.GetTargetDocumentLocation(event.MouseEvent)
	_ = t.SetSelection(TextAreaSelectionCursor(target))
	t.selecting = true
	// Capture the mouse so that if the cursor moves outside the TextArea
	// widget while selecting, the widget still scrolls.
	t.CaptureMouse()
	t.pauseBlink(false)
	t.History.Checkpoint()
}

// OnMouseMove handles click and drag to expand and contract the selection
// (Python's _on_mouse_move).
func (t *TextArea) OnMouseMove(event *MouseMove) {
	if event == nil {
		return
	}
	if t.selecting {
		target := t.GetTargetDocumentLocation(event.MouseEvent)
		selectionStart := t.Selection().Start
		_ = t.SetSelection(NewTextAreaSelection(selectionStart, target))
	}
}

// endMouseSelection finalizes the selection that has been made using the mouse
// (Python's _end_mouse_selection).
func (t *TextArea) endMouseSelection() {
	if t.selecting {
		t.selecting = false
		t.ReleaseMouse()
		t.RecordCursorWidth()
		t.restartBlink()
	}
}

// OnMouseUp finalizes the selection that has been made using the mouse
// (Python's _on_mouse_up).
func (t *TextArea) OnMouseUp(_ *MouseUp) {
	t.endMouseSelection()
}

// OnHide finalizes a mouse selection when the widget is hidden (Python's
// _on_hide).
func (t *TextArea) OnHide(_ *Hide) {
	t.endMouseSelection()
}

// OnPaste inserts the text from a paste event into the document (Python's
// _on_paste).
func (t *TextArea) OnPaste(event *Paste) {
	if event == nil || t.ReadOnly() {
		return
	}
	selection := t.Selection()
	if result := t.replaceViaKeyboard(event.Text, selection.Start, selection.End); result != nil {
		t.MoveCursor(result.EndLocation)
		t.Focus()
	}
}

// WatchCursorBlink restarts or pauses blinking when the cursor_blink reactive
// changes (Python's _watch_cursor_blink).
func (t *TextArea) WatchCursorBlink(blink bool) {
	if !t.IsMounted() {
		return
	}
	if blink && t.HasFocus() {
		t.restartBlink()
	} else {
		t.pauseBlink(t.HasFocus())
	}
}

// WatchReadOnly updates the read-only class and theme when read_only changes
// (Python's _watch_read_only).
func (t *TextArea) WatchReadOnly(readOnly bool) {
	_ = t.SetClass(readOnly, "-read-only")
	if t.themeObject != nil {
		t.setTheme(t.themeObject.Name)
	}
}

// watchHasFocus handles focus changes (Python's _watch_has_focus). It runs in
// addition to Widget.WatchHasFocus.
func (t *TextArea) watchHasFocus(focus bool) {
	_ = t.SetCursorVisible(focus)
	if focus {
		t.restartBlink()
		t.setAppCursorPosition(t.CursorScreenOffset())
		t.History.Checkpoint()
	} else {
		t.pauseBlink(false)
	}
}

// watchScrollX updates the app cursor position when scrolling horizontally
// (Python's _watch_scroll_x). It runs in addition to ScrollView.WatchScrollX.
func (t *TextArea) watchScrollX() {
	t.setAppCursorPosition(t.CursorScreenOffset())
}

// watchScrollY updates the app cursor position when scrolling vertically
// (Python's _watch_scroll_y). It runs in addition to ScrollView.WatchScrollY.
func (t *TextArea) watchScrollY() {
	t.setAppCursorPosition(t.CursorScreenOffset())
}

// WatchSelection scrolls the cursor into view and updates bracket matching and
// the app cursor position when the selection changes (Python's
// _watch_selection).
func (t *TextArea) WatchSelection(previousSelection, selection TextAreaSelection) {
	if !t.IsMounted() {
		return
	}
	t.appClearSelection()

	cursorLocation := selection.End

	t.ScrollCursorVisible()

	cursorRow, cursorColumn := cursorLocation.Row, cursorLocation.Column

	character := ""
	if cursorRow >= 0 && cursorRow < t.Document.LineCount() {
		character = taRuneAt(t.Document.At(cursorRow), cursorColumn)
	}

	// Record the location of a matching closing/opening bracket.
	matchLocation := t.FindMatchingBracket(character, cursorLocation)
	t.matchingBracketLocation = matchLocation
	if matchLocation != nil {
		offsetY := t.cursorOffset.Y
		t.RefreshLines(offsetY)
	}

	t.setAppCursorPosition(t.CursorScreenOffset())
	if previousSelection != selection {
		t.PostMessage(NewTextAreaSelectionChanged(selection, t))
	}
}

// ---------------------------------------------------------------------------
// Cursor and selection utilities
// ---------------------------------------------------------------------------

// CellWidthToColumnIndex returns the column that the cell width corresponds to
// on the given row (Python's cell_width_to_column_index).
func (t *TextArea) CellWidthToColumnIndex(cellWidth int, rowIndex int) int {
	line := t.Document.At(rowIndex)
	return txcells.CellWidthToColumnIndex(line, cellWidth, t.IndentWidth())
}

// ClampVisitable clamps the given location to the nearest visitable location
// (Python's clamp_visitable).
func (t *TextArea) ClampVisitable(location Location) Location {
	document := t.Document
	row, column := location.Row, location.Column
	lineText := ""
	lineCount := document.LineCount()
	if row >= -lineCount && row < lineCount {
		lineText = document.At(row)
	}
	row = txgeom.Clamp(row, 0, lineCount-1)
	column = txgeom.Clamp(column, 0, taRuneLen(lineText))
	return Location{Row: row, Column: column}
}

// taBoolFlag returns flags[index] when present, otherwise defaultValue.
func taBoolFlag(flags []bool, index int, defaultValue bool) bool {
	if index < len(flags) {
		return flags[index]
	}
	return defaultValue
}

// ScrollCursorVisible scrolls the TextArea such that the cursor is visible on
// screen (Python's scroll_cursor_visible).
//
// Optional flags are center and animate (both default false).
func (t *TextArea) ScrollCursorVisible(flags ...bool) txgeom.Offset {
	center := taBoolFlag(flags, 0, false)
	animate := taBoolFlag(flags, 1, false)
	if !t.hasCursor() {
		return txgeom.Offset{}
	}
	t.recomputeCursorOffset()

	x, y := t.cursorOffset.X, t.cursorOffset.Y
	return t.ScrollToRegion(
		txgeom.Region{X: x, Y: y, Width: 3, Height: 1},
		WithScrollSpacing(txgeom.Spacing{Right: t.GutterWidth()}),
		WithScrollAnimate(animate),
		WithScrollForce(true),
		WithScrollCenter(center),
	)
}

// recomputeCursorOffset recomputes the (x, y) coordinate of the cursor in the
// wrapped document (Python's _recompute_cursor_offset).
func (t *TextArea) recomputeCursorOffset() {
	t.cursorOffset = t.WrappedDocument.LocationToOffset(t.CursorLocation())
}

// moveCursor moves the cursor to a location (Python's move_cursor).
func (t *TextArea) moveCursor(location Location, selectText bool, center bool, recordWidth bool) {
	if !t.hasCursor() {
		return
	}
	if selectText {
		start := t.Selection().Start
		_ = t.SetSelection(NewTextAreaSelection(start, location))
	} else {
		_ = t.SetSelection(TextAreaSelectionCursor(location))
	}

	if recordWidth {
		t.RecordCursorWidth()
	}

	if center {
		t.ScrollCursorVisible(true, false)
	}

	t.History.Checkpoint()
}

// MoveCursor moves the cursor to a location (Python's move_cursor).
//
// Optional flags are select, center and record_width (default true).
func (t *TextArea) MoveCursor(location Location, flags ...bool) {
	selectText := taBoolFlag(flags, 0, false)
	center := taBoolFlag(flags, 1, false)
	recordWidth := taBoolFlag(flags, 2, true)
	t.moveCursor(location, selectText, center, recordWidth)
}

// moveCursorRelative moves the cursor relative to its current location in
// document-space (Python's move_cursor_relative).
func (t *TextArea) moveCursorRelative(rows int, columns int, selectText bool, center bool, recordWidth bool) {
	end := t.Selection().End
	target := t.ClampVisitable(Location{Row: end.Row + rows, Column: end.Column + columns})
	t.moveCursor(target, selectText, center, recordWidth)
}

// MoveCursorRelative moves the cursor relative to its current location in
// document-space (Python's move_cursor_relative).
//
// Optional flags are select, center and record_width (default true).
func (t *TextArea) MoveCursorRelative(rows int, columns int, flags ...bool) {
	selectText := taBoolFlag(flags, 0, false)
	center := taBoolFlag(flags, 1, false)
	recordWidth := taBoolFlag(flags, 2, true)
	t.moveCursorRelative(rows, columns, selectText, center, recordWidth)
}

// SelectLine selects all the text in the specified line (Python's select_line).
func (t *TextArea) SelectLine(index int) {
	lineCount := t.Document.LineCount()
	if index < 0 {
		index += lineCount
	}
	if index < 0 || index >= lineCount {
		return
	}
	line := t.Document.At(index)
	_ = t.SetSelection(NewTextAreaSelection(
		Location{Row: index, Column: 0},
		Location{Row: index, Column: taRuneLen(line)},
	))
	t.RecordCursorWidth()
}

// ActionSelectLine selects all the text on the current line (Python's
// action_select_line).
func (t *TextArea) ActionSelectLine() {
	cursor := t.CursorLocation()
	t.SelectLine(cursor.Row)
}

// SelectAll selects all of the text in the TextArea (Python's select_all).
func (t *TextArea) SelectAll() {
	lastLine := t.Document.LineCount() - 1
	lengthOfLastLine := taRuneLen(t.Document.At(lastLine))
	_ = t.SetSelection(NewTextAreaSelection(
		Location{Row: 0, Column: 0},
		Location{Row: lastLine, Column: lengthOfLastLine},
	))
	t.RecordCursorWidth()
}

// ActionSelectAll selects all of the text in the document (Python's
// action_select_all).
func (t *TextArea) ActionSelectAll() { t.SelectAll() }

// CursorLocation returns the current location of the cursor in the document
// (Python's cursor_location property: the end of the selection).
func (t *TextArea) CursorLocation() Location { return t.Selection().End }

// SetCursorLocation sets the cursor location. If a selection is in progress,
// the anchor point will remain (Python's cursor_location setter).
func (t *TextArea) SetCursorLocation(location Location) error {
	t.moveCursor(location, !t.Selection().IsEmpty(), false, true)
	return nil
}

// CursorScreenOffset returns the offset of the cursor relative to the screen
// (Python's cursor_screen_offset property).
func (t *TextArea) CursorScreenOffset() txgeom.Offset {
	cursorX, cursorY := t.cursorOffset.X, t.cursorOffset.Y
	scrollX, scrollY := t.ScrollOffset().X, t.ScrollOffset().Y
	region := t.ContentRegion()
	offsetX := region.X + cursorX - scrollX + t.GutterWidth()
	offsetY := region.Y + cursorY - scrollY
	return txgeom.Offset{X: offsetX, Y: offsetY}
}

// CursorAtFirstLine reports whether the cursor is on the first line (Python's
// cursor_at_first_line property).
func (t *TextArea) CursorAtFirstLine() bool { return t.Selection().End.Row == 0 }

// CursorAtLastLine reports whether the cursor is on the last line (Python's
// cursor_at_last_line property).
func (t *TextArea) CursorAtLastLine() bool {
	return t.Selection().End.Row == t.Document.LineCount()-1
}

// CursorAtStartOfLine reports whether the cursor is at column 0 (Python's
// cursor_at_start_of_line property).
func (t *TextArea) CursorAtStartOfLine() bool { return t.Selection().End.Column == 0 }

// CursorAtEndOfLine reports whether the cursor is at the end of a row
// (Python's cursor_at_end_of_line property).
func (t *TextArea) CursorAtEndOfLine() bool {
	cursor := t.Selection().End
	rowLength := taRuneLen(t.Document.At(cursor.Row))
	return cursor.Column == rowLength
}

// CursorAtStartOfText reports whether the cursor is at location (0, 0)
// (Python's cursor_at_start_of_text property).
func (t *TextArea) CursorAtStartOfText() bool {
	return t.Selection().End == (Location{})
}

// CursorAtEndOfText reports whether the cursor is at the very end of the
// document (Python's cursor_at_end_of_text property).
func (t *TextArea) CursorAtEndOfText() bool {
	return t.CursorAtLastLine() && t.CursorAtEndOfLine()
}

// ---------------------------------------------------------------------------
// Cursor movement actions
// ---------------------------------------------------------------------------

// ActionCursorLeft moves the cursor one location to the left (Python's
// action_cursor_left). If the cursor is at the left edge of the document, it
// moves to the end of the previous line. If text is selected, the cursor moves
// to the start of the selection.
func (t *TextArea) ActionCursorLeft(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.hasCursor() {
		t.ScrollLeft()
		return
	}
	target := t.Selection().Min()
	if selectText || t.Selection().IsEmpty() {
		target = t.GetCursorLeftLocation()
	}
	t.moveCursor(target, selectText, false, true)
}

// GetCursorLeftLocation returns the location the cursor will move to if it
// moves left (Python's get_cursor_left_location).
func (t *TextArea) GetCursorLeftLocation() Location {
	return t.Navigator.GetLocationLeft(t.CursorLocation())
}

// ActionCursorRight moves the cursor one location to the right (Python's
// action_cursor_right). If the cursor is at the end of a line, it moves to the
// start of the next line. If text is selected, the cursor moves to the end of
// the selection. A pending suggestion is accepted instead.
func (t *TextArea) ActionCursorRight(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.hasCursor() {
		t.ScrollRight()
		return
	}
	if t.Suggestion() != "" {
		t.Insert(t.Suggestion())
		return
	}
	target := t.Selection().Max()
	if selectText || t.Selection().IsEmpty() {
		target = t.GetCursorRightLocation()
	}
	t.moveCursor(target, selectText, false, true)
}

// GetCursorRightLocation returns the location the cursor will move to if it
// moves right (Python's get_cursor_right_location).
func (t *TextArea) GetCursorRightLocation() Location {
	return t.Navigator.GetLocationRight(t.CursorLocation())
}

// ActionCursorDown moves the cursor down one cell (Python's action_cursor_down).
func (t *TextArea) ActionCursorDown(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.hasCursor() {
		t.ScrollDown()
		return
	}
	target := t.GetCursorDownLocation()
	t.moveCursor(target, selectText, false, false)
}

// GetCursorDownLocation returns the location the cursor will move to if it
// moves down (Python's get_cursor_down_location).
func (t *TextArea) GetCursorDownLocation() Location {
	return t.Navigator.GetLocationBelow(t.CursorLocation())
}

// ActionCursorUp moves the cursor up one cell (Python's action_cursor_up).
func (t *TextArea) ActionCursorUp(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.hasCursor() {
		t.ScrollUp()
		return
	}
	target := t.GetCursorUpLocation()
	t.moveCursor(target, selectText, false, false)
}

// GetCursorUpLocation returns the location the cursor will move to if it moves
// up (Python's get_cursor_up_location).
func (t *TextArea) GetCursorUpLocation() Location {
	return t.Navigator.GetLocationAbove(t.CursorLocation())
}

// ActionCursorLineEnd moves the cursor to the end of the line (Python's
// action_cursor_line_end).
func (t *TextArea) ActionCursorLineEnd(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.hasCursor() {
		t.ScrollEnd()
		return
	}
	location := t.GetCursorLineEndLocation()
	t.moveCursor(location, selectText, false, true)
}

// GetCursorLineEndLocation returns the location of the end of the current line
// (Python's get_cursor_line_end_location).
func (t *TextArea) GetCursorLineEndLocation() Location {
	return t.Navigator.GetLocationEnd(t.CursorLocation())
}

// ActionCursorLineStart moves the cursor to the start of the line (Python's
// action_cursor_line_start).
func (t *TextArea) ActionCursorLineStart(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.hasCursor() {
		t.ScrollHome()
		return
	}
	target := t.GetCursorLineStartLocation(true)
	t.moveCursor(target, selectText, false, true)
}

// GetCursorLineStartLocation returns the location of the start of the current
// line (Python's get_cursor_line_start_location).
//
// smartHome enables "smart home" behavior - go to the first non-whitespace
// character on the line, and if already there, go to offset 0. Smart home only
// works when wrapping is disabled.
func (t *TextArea) GetCursorLineStartLocation(smartHome ...bool) Location {
	smart := taBoolFlag(smartHome, 0, false)
	return t.Navigator.GetLocationHome(t.CursorLocation(), smart)
}

// ActionCursorWordLeft moves the cursor left by a single word, skipping
// trailing whitespace (Python's action_cursor_word_left).
func (t *TextArea) ActionCursorWordLeft(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.ShowCursor() {
		return
	}
	if t.CursorAtStartOfText() {
		return
	}
	target := t.GetCursorWordLeftLocation()
	t.moveCursor(target, selectText, false, true)
}

// GetCursorWordLeftLocation returns the location the cursor will jump to if it
// goes 1 word left (Python's get_cursor_word_left_location).
func (t *TextArea) GetCursorWordLeftLocation() Location {
	cursor := t.CursorLocation()
	cursorRow, cursorColumn := cursor.Row, cursor.Column
	if cursorRow > 0 && cursorColumn == 0 {
		// Going to the previous row.
		return Location{Row: cursorRow - 1, Column: taRuneLen(t.Document.At(cursorRow - 1))}
	}

	// Staying on the same row.
	line := taRuneSlice(t.Document.At(cursorRow), 0, cursorColumn)
	searchString := taRStripSpace(line)
	matches := taWordBoundaries(searchString)
	if len(matches) > 0 {
		cursorColumn = matches[len(matches)-1]
	} else {
		cursorColumn = 0
	}
	return Location{Row: cursorRow, Column: cursorColumn}
}

// ActionCursorWordRight moves the cursor right by a single word, skipping
// leading whitespace (Python's action_cursor_word_right).
func (t *TextArea) ActionCursorWordRight(selectArg ...bool) {
	selectText := taBoolFlag(selectArg, 0, false)
	if !t.ShowCursor() {
		return
	}
	if t.CursorAtEndOfText() {
		return
	}
	target := t.GetCursorWordRightLocation()
	t.moveCursor(target, selectText, false, true)
}

// GetCursorWordRightLocation returns the location the cursor will jump to if
// it goes 1 word right (Python's get_cursor_word_right_location).
func (t *TextArea) GetCursorWordRightLocation() Location {
	end := t.Selection().End
	cursorRow, cursorColumn := end.Row, end.Column
	line := t.Document.At(cursorRow)
	if cursorRow < t.Document.LineCount()-1 && cursorColumn == taRuneLen(line) {
		// Moving to the line below.
		return Location{Row: cursorRow + 1, Column: 0}
	}

	// Staying on the same line.
	searchString := taRuneSliceFrom(line, cursorColumn)
	stripped, stripOffset := taLStripSpace(searchString)
	matches := taWordBoundaries(stripped)
	if len(matches) > 0 {
		cursorColumn += matches[0] + stripOffset
	} else {
		cursorColumn = taRuneLen(line)
	}
	return Location{Row: cursorRow, Column: cursorColumn}
}

// ActionCursorPageUp moves the cursor and scrolls up one page (Python's
// action_cursor_page_up).
func (t *TextArea) ActionCursorPageUp() {
	if !t.ShowCursor() {
		t.ScrollPageUp()
		return
	}
	height := t.ContentSize().Height
	cursorLocation := t.Selection().End
	target := t.Navigator.GetLocationAtYOffset(cursorLocation, -height)
	delta := float64(-height)
	t.ScrollRelative(nil, &delta, WithScrollAnimate(false))
	t.MoveCursor(target)
}

// ActionCursorPageDown moves the cursor and scrolls down one page (Python's
// action_cursor_page_down).
func (t *TextArea) ActionCursorPageDown() {
	if !t.ShowCursor() {
		t.ScrollPageDown()
		return
	}
	height := t.ContentSize().Height
	cursorLocation := t.Selection().End
	target := t.Navigator.GetLocationAtYOffset(cursorLocation, height)
	delta := float64(height)
	t.ScrollRelative(nil, &delta, WithScrollAnimate(false))
	t.MoveCursor(target)
}

// GetColumnWidth gets the cell offset of the column from the start of the row
// (Python's get_column_width).
func (t *TextArea) GetColumnWidth(row int, column int) int {
	line := t.Document.At(row)
	return txcells.CellLen(txcells.ExpandTabsInline(taRuneSlice(line, 0, column), t.IndentWidth()))
}

// RecordCursorWidth records the current cell width of the cursor (Python's
// record_cursor_width). This is used when navigating up and down through rows.
func (t *TextArea) RecordCursorWidth() {
	offset := t.WrappedDocument.LocationToOffset(t.CursorLocation())
	t.Navigator.LastXOffset = offset.X
}

// ---------------------------------------------------------------------------
// Editor operations
// ---------------------------------------------------------------------------

// textAreaEditArgsConfig holds the parsed optional arguments of Insert,
// Delete and Replace.
type textAreaEditArgsConfig struct {
	location                *Location
	maintainSelectionOffset bool
}

// parseTextAreaEditArgs parses optional edit arguments: a Location or
// *Location (the insert location) and a bool (maintain_selection_offset).
func parseTextAreaEditArgs(args []any) textAreaEditArgsConfig {
	config := textAreaEditArgsConfig{maintainSelectionOffset: true}
	for _, arg := range args {
		switch value := arg.(type) {
		case nil:
			continue
		case Location:
			location := value
			config.location = &location
		case *Location:
			if value != nil {
				location := *value
				config.location = &location
			}
		case bool:
			config.maintainSelectionOffset = value
		}
	}
	return config
}

// Insert inserts text into the document (Python's insert).
//
// Optional arguments: a Location or *Location specifying where to insert
// (defaults to the cursor location), and a bool specifying
// maintain_selection_offset (default true).
func (t *TextArea) Insert(text string, args ...any) EditResult {
	if taRuneLen(text) > 1 {
		t.restartBlink()
	}
	config := parseTextAreaEditArgs(args)
	location := t.CursorLocation()
	if config.location != nil {
		location = *config.location
	}
	return t.Edit(NewEdit(text, location, location, config.maintainSelectionOffset))
}

// Delete deletes the text between two locations in the document (Python's
// delete).
//
// Optional arguments: a bool specifying maintain_selection_offset (default
// true).
func (t *TextArea) Delete(start Location, end Location, args ...any) EditResult {
	config := parseTextAreaEditArgs(args)
	return t.Edit(NewEdit("", start, end, config.maintainSelectionOffset))
}

// Replace replaces text in the document with new text (Python's replace).
//
// Optional arguments: a bool specifying maintain_selection_offset (default
// true).
func (t *TextArea) Replace(insert string, start Location, end Location, args ...any) EditResult {
	config := parseTextAreaEditArgs(args)
	return t.Edit(NewEdit(insert, start, end, config.maintainSelectionOffset))
}

// Clear deletes all text from the document (Python's clear).
func (t *TextArea) Clear() EditResult {
	return t.Delete(Location{}, t.Document.End(), false)
}

// deleteViaKeyboard handles a deletion performed using a keyboard (Python's
// _delete_via_keyboard). It returns nil in read-only mode.
func (t *TextArea) deleteViaKeyboard(start Location, end Location) *EditResult {
	if t.ReadOnly() {
		return nil
	}
	result := t.Delete(start, end, false)
	return &result
}

// replaceViaKeyboard handles a replacement performed using a keyboard
// (Python's _replace_via_keyboard). It returns nil in read-only mode.
func (t *TextArea) replaceViaKeyboard(insert string, start Location, end Location) *EditResult {
	if t.ReadOnly() {
		return nil
	}
	result := t.Replace(insert, start, end, false)
	return &result
}

// ActionDeleteLeft deletes the character to the left of the cursor and updates
// the cursor location. If there's a selection, then the selected range is
// deleted (Python's action_delete_left).
func (t *TextArea) ActionDeleteLeft() {
	if t.ReadOnly() {
		return
	}
	selection := t.Selection()
	start, end := selection.Start, selection.End
	if selection.IsEmpty() {
		end = t.GetCursorLeftLocation()
	}
	t.deleteViaKeyboard(start, end)
}

// ActionDeleteRight deletes the character to the right of the cursor and keeps
// the cursor at the same location. If there's a selection, then the selected
// range is deleted (Python's action_delete_right).
func (t *TextArea) ActionDeleteRight() {
	if t.ReadOnly() {
		return
	}
	selection := t.Selection()
	start, end := selection.Start, selection.End
	if selection.IsEmpty() {
		end = t.GetCursorRightLocation()
	}
	t.deleteViaKeyboard(start, end)
}

// ActionDeleteLine deletes the lines which intersect with the selection
// (Python's action_delete_line).
func (t *TextArea) ActionDeleteLine() {
	if t.ReadOnly() {
		return
	}
	t.deleteCursorLine()
}

// deleteCursorLine deletes the line (including the line terminator) that the
// cursor is on (Python's _delete_cursor_line).
func (t *TextArea) deleteCursorLine() *EditResult {
	start, end := taLocationSorted(t.Selection().Start, t.Selection().End)
	startRow, endRow, endColumn := start.Row, end.Row, end.Column

	// Generally editors will only delete line the end line of the selection if
	// the cursor is not at column 0 of that line.
	if startRow != endRow && endColumn == 0 && endRow >= 0 {
		endRow--
	}

	fromLocation := Location{Row: startRow, Column: 0}
	toLocation := Location{Row: endRow + 1, Column: 0}

	deletion := t.deleteViaKeyboard(fromLocation, toLocation)
	if deletion != nil {
		t.moveCursorRelative(0, endColumn, false, false, false)
	}
	return deletion
}

// ActionCut cuts text (removes and copies to clipboard) (Python's
// action_cut).
func (t *TextArea) ActionCut() {
	if t.ReadOnly() {
		return
	}
	selection := t.Selection()
	var editResult *EditResult
	if selection.Start == selection.End {
		editResult = t.deleteCursorLine()
	} else {
		editResult = t.deleteViaKeyboard(selection.Start, selection.End)
	}
	if editResult != nil {
		t.appCopyToClipboard(editResult.ReplacedText)
	}
}

// ActionCopy copies the selection to the clipboard (Python's action_copy). It
// returns a *SkipAction when there is no selected text.
func (t *TextArea) ActionCopy() error {
	selectedText := t.SelectedText()
	if selectedText != "" {
		t.appCopyToClipboard(selectedText)
		return nil
	}
	return txbinding.NewSkipAction()
}

// ActionPaste pastes from the local clipboard (Python's action_paste).
func (t *TextArea) ActionPaste() {
	if t.ReadOnly() {
		return
	}
	clipboard := t.appClipboard()
	selection := t.Selection()
	if result := t.replaceViaKeyboard(clipboard, selection.Start, selection.End); result != nil {
		t.MoveCursor(result.EndLocation)
	}
}

// ActionDeleteToStartOfLine deletes from the cursor location to the start of
// the line (Python's action_delete_to_start_of_line).
func (t *TextArea) ActionDeleteToStartOfLine() {
	if t.ReadOnly() {
		return
	}
	if t.CursorAtStartOfLine() {
		selection := t.Selection()
		start, end := selection.Start, selection.End
		if selection.IsEmpty() {
			end = t.GetCursorLeftLocation()
		}
		t.deleteViaKeyboard(start, end)
	} else {
		fromLocation := t.Selection().End
		toLocation := t.GetCursorLineStartLocation()
		t.deleteViaKeyboard(fromLocation, toLocation)
	}
}

// ActionDeleteToEndOfLine deletes from the cursor location to the end of the
// line (Python's action_delete_to_end_of_line).
func (t *TextArea) ActionDeleteToEndOfLine() {
	fromLocation := t.Selection().End
	toLocation := t.GetCursorLineEndLocation()
	t.deleteViaKeyboard(fromLocation, toLocation)
}

// ActionDeleteToEndOfLineOrDeleteLine deletes from the cursor location to the
// end of the line, or deletes the line if the line is empty, or joins the next
// line if the cursor is at the end of the line (Python's
// action_delete_to_end_of_line_or_delete_line).
func (t *TextArea) ActionDeleteToEndOfLineOrDeleteLine() {
	action := "delete_to_end_of_line"
	if t.GetCursorLineStartLocation() == t.GetCursorLineEndLocation() {
		// The line is empty, so we'll simply remove the line itself.
		action = "delete_line"
	} else if t.Selection().Start == t.Selection().End && t.Selection().End == t.GetCursorLineEndLocation() {
		// We're at the end of the line, so the kill delete operation should
		// join the next line to this.
		action = "delete_right"
	}
	switch action {
	case "delete_to_end_of_line":
		t.ActionDeleteToEndOfLine()
	case "delete_line":
		t.ActionDeleteLine()
	case "delete_right":
		t.ActionDeleteRight()
	}
}

// ActionDeleteWordLeft deletes the word to the left of the cursor and updates
// the cursor location (Python's action_delete_word_left).
func (t *TextArea) ActionDeleteWordLeft() {
	if t.CursorAtStartOfText() {
		return
	}

	// If there's a non-zero selection, then "delete word left" typically only
	// deletes the characters within the selection range, ignoring word
	// boundaries.
	selection := t.Selection()
	if selection.Start != selection.End {
		t.deleteViaKeyboard(selection.Start, selection.End)
		return
	}

	toLocation := t.GetCursorWordLeftLocation()
	t.deleteViaKeyboard(t.Selection().End, toLocation)
}

// ActionDeleteWordRight deletes the word to the right of the cursor and keeps
// the cursor at the same location (Python's action_delete_word_right).
func (t *TextArea) ActionDeleteWordRight() {
	if t.CursorAtEndOfText() {
		return
	}

	selection := t.Selection()
	if selection.Start != selection.End {
		t.deleteViaKeyboard(selection.Start, selection.End)
		return
	}

	end := selection.End
	cursorRow, cursorColumn := end.Row, end.Column

	// Check the current line for a word boundary.
	line := taRuneSliceFrom(t.Document.At(cursorRow), cursorColumn)
	matchEnd := taFirstWordMatchEnd(line)

	currentRowLength := taRuneLen(t.Document.At(cursorRow))
	var toLocation Location
	switch {
	case matchEnd >= 0:
		toLocation = Location{Row: cursorRow, Column: cursorColumn + matchEnd}
	case cursorRow < t.Document.LineCount()-1 && cursorColumn == currentRowLength:
		toLocation = Location{Row: cursorRow + 1, Column: 0}
	default:
		toLocation = Location{Row: cursorRow, Column: currentRowLength}
	}

	t.deleteViaKeyboard(end, toLocation)
}

// ---------------------------------------------------------------------------
// Bracket matching and word helpers
// ---------------------------------------------------------------------------

// FindMatchingBracket finds the matching bracket for bracket, searching from
// searchFrom (Python's find_matching_bracket). It returns nil when the
// character is not a bracket or no match is found.
func (t *TextArea) FindMatchingBracket(bracket string, searchFrom Location) *Location {
	if _, isOpening := textAreaOpeningBrackets[bracket]; isOpening {
		// Search forwards for a closing bracket.
		return t.findMatchingBracketForward(searchFrom)
	}
	if _, isClosing := textAreaClosingBrackets[bracket]; isClosing {
		// Search backwards for an opening bracket.
		return t.findMatchingBracketBackward(searchFrom)
	}
	return nil
}

// findMatchingBracketForward searches forwards from searchFrom for the
// closing bracket matching an opening bracket.
func (t *TextArea) findMatchingBracketForward(searchFrom Location) *Location {
	var matchLocation *Location
	bracketStack := make([]string, 0)
	t.yieldCharacterLocations(searchFrom, func(candidate string, location Location) bool {
		if _, ok := textAreaOpeningBrackets[candidate]; ok {
			bracketStack = append(bracketStack, candidate)
			return true
		}
		expectedOpening, ok := textAreaClosingBrackets[candidate]
		if !ok || len(bracketStack) == 0 || bracketStack[len(bracketStack)-1] != expectedOpening {
			return true
		}
		bracketStack = bracketStack[:len(bracketStack)-1]
		if len(bracketStack) == 0 {
			found := location
			matchLocation = &found
			return false
		}
		return true
	})
	return matchLocation
}

// findMatchingBracketBackward searches backwards from searchFrom for the
// opening bracket matching a closing bracket.
func (t *TextArea) findMatchingBracketBackward(searchFrom Location) *Location {
	var matchLocation *Location
	bracketStack := make([]string, 0)
	t.yieldCharacterLocationsReverse(searchFrom, func(candidate string, location Location) bool {
		if _, ok := textAreaClosingBrackets[candidate]; ok {
			bracketStack = append(bracketStack, candidate)
			return true
		}
		expectedClosing, ok := textAreaOpeningBrackets[candidate]
		if !ok || len(bracketStack) == 0 || bracketStack[len(bracketStack)-1] != expectedClosing {
			return true
		}
		bracketStack = bracketStack[:len(bracketStack)-1]
		if len(bracketStack) == 0 {
			found := location
			matchLocation = &found
			return false
		}
		return true
	})
	return matchLocation
}

// yieldCharacterLocations yields character locations starting from start,
// not including line separator characters (Python's _yield_character_locations).
// Iteration stops when visit returns false.
func (t *TextArea) yieldCharacterLocations(start Location, visit func(character string, location Location) bool) {
	row, column := start.Row, start.Column
	document := t.Document
	lineCount := document.LineCount()

	for row >= 0 && row < lineCount {
		runes := []rune(document.At(row))
		for column < len(runes) {
			if !visit(string(runes[column]), Location{Row: row, Column: column}) {
				return
			}
			column++
		}
		column = 0
		row++
	}
}

// yieldCharacterLocationsReverse yields character locations in reverse order
// starting from start (Python's _yield_character_locations_reverse). Iteration
// stops when visit returns false.
func (t *TextArea) yieldCharacterLocationsReverse(start Location, visit func(character string, location Location) bool) {
	row, column := start.Row, start.Column
	document := t.Document
	lineCount := document.LineCount()

	for lineCount > row && row >= 0 {
		runes := []rune(document.At(row))
		if column == -1 {
			column = len(runes) - 1
		}
		for column >= 0 {
			if column >= len(runes) {
				column--
				continue
			}
			if !visit(string(runes[column]), Location{Row: row, Column: column}) {
				return
			}
			column--
		}
		row--
	}
}

// taFirstWordMatchEnd returns the code point index of the end of the first
// match of Python's regular expression `\s*\w+` in s, or -1 when there is no
// match. The match's end is the end of the first contiguous word run.
func taFirstWordMatchEnd(s string) int {
	runes := []rune(s)
	index := 0
	for index < len(runes) && !taIsWordRune(runes[index]) {
		index++
	}
	if index >= len(runes) {
		return -1
	}
	end := index
	for end < len(runes) && taIsWordRune(runes[end]) {
		end++
	}
	return end
}

// buildByteToCodepointDict builds a mapping of utf-8 byte offsets to code
// point offsets for the given data (Python's build_byte_to_codepoint_dict).
// It panics with a ValueError-style message for invalid UTF-8.
func buildByteToCodepointDict(data []byte) map[int]int {
	byteToCodepoint := make(map[int]int)
	currentByteOffset := 0
	codePointOffset := 0

	for currentByteOffset < len(data) {
		byteToCodepoint[currentByteOffset] = codePointOffset
		firstByte := data[currentByteOffset]
		switch {
		case firstByte&0b10000000 == 0:
			// Single-byte character
			currentByteOffset++
		case firstByte&0b11100000 == 0b11000000:
			// 2-byte character
			currentByteOffset += 2
		case firstByte&0b11110000 == 0b11100000:
			// 3-byte character
			currentByteOffset += 3
		case firstByte&0b11111000 == 0b11110000:
			// 4-byte character
			currentByteOffset += 4
		default:
			panic(fmt.Sprintf("Invalid UTF-8 byte: %d", firstByte))
		}
		codePointOffset++
	}

	// Mapping for the end of the string.
	byteToCodepoint[currentByteOffset] = codePointOffset
	return byteToCodepoint
}

// ---------------------------------------------------------------------------
// App integration helpers
// ---------------------------------------------------------------------------

// textAreaSetCursorPosition sets the terminal cursor position on the app
// (Python's `app.cursor_position = offset`).
func (a *App) textAreaSetCursorPosition(offset txgeom.Offset) {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.cursorPosition = offset
	a.mu.Unlock()
}

// setAppCursorPosition sets the app's terminal cursor position.
func (t *TextArea) setAppCursorPosition(offset txgeom.Offset) {
	app := t.App()
	if app == nil {
		return
	}
	if setter, ok := app.(interface{ SetCursorPosition(txgeom.Offset) }); ok {
		setter.SetCursorPosition(offset)
		return
	}
	if a, ok := app.(*App); ok {
		a.textAreaSetCursorPosition(offset)
	}
}

// appClearSelection clears the app's screen text selection.
func (t *TextArea) appClearSelection() {
	app := t.App()
	if app == nil {
		return
	}
	if clearer, ok := app.(interface{ ClearSelection() }); ok {
		clearer.ClearSelection()
	}
}

// appCopyToClipboard copies text to the app's clipboard.
func (t *TextArea) appCopyToClipboard(text string) {
	app := t.App()
	if app == nil {
		return
	}
	if copier, ok := app.(interface{ CopyToClipboard(string) }); ok {
		copier.CopyToClipboard(text)
	}
}

// appClipboard returns the app's clipboard contents.
func (t *TextArea) appClipboard() string {
	app := t.App()
	if app == nil {
		return ""
	}
	if provider, ok := app.(interface{ Clipboard() string }); ok {
		return provider.Clipboard()
	}
	return ""
}

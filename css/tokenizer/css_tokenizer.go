package csstokenizer

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// This file is a faithful Go port of textual/css/tokenizer.py.
//
// It provides the low-level CSS tokenizer: Token, ReferencedBy, TokenError,
// UnexpectedEnd, Expect (a compiled expectation of token alternatives) and the
// Tokenizer which walks the lines of a CSS document one token at a time.
//
// Python's regex module is replaced by Go's regexp package (RE2). A small
// translation layer (cssTranslateRegex) rewrites the few Python-specific
// character classes (\s, \d, \w) so that they match exactly the same Unicode
// characters as Python's `re` module; the `(?m)` flag is added so `$` also
// matches just before a trailing newline, as it does in Python.
//
// Positions follow Python's conventions throughout: lines are 0-indexed,
// columns are 0-indexed character (rune) offsets, while Token.Start/End and
// error locations are 1-indexed.

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// TokenError is raised when the CSS cannot be tokenized (syntax error)
// (Python's TokenError).
type TokenError struct {
	// ReadFrom is the location where the CSS was read from.
	ReadFrom txcsstypes.CSSLocation
	// Code is the code being parsed.
	Code string
	// Start is the line and column number of the error (1-indexed).
	Start [2]int
	// End is the end location of the token (1-indexed); it defaults to Start.
	End [2]int
	// Message is a message associated with the error.
	Message string
}

// NewTokenError creates a TokenError. As in Python, when end is not supplied
// it defaults to start.
func NewTokenError(readFrom txcsstypes.CSSLocation, code string, start [2]int, message string, end ...[2]int) *TokenError {
	err := &TokenError{
		ReadFrom: readFrom,
		Code:     code,
		Start:    start,
		End:      start,
		Message:  message,
	}
	if len(end) > 0 {
		err.End = end[0]
	}
	return err
}

// Error implements the error interface.
func (e *TokenError) Error() string { return e.Message }

// UnexpectedEnd indicates that the text being tokenized ended prematurely
// (Python's UnexpectedEnd, a subclass of TokenError).
type UnexpectedEnd struct {
	TokenError
}

// NewUnexpectedEnd creates an UnexpectedEnd error.
func NewUnexpectedEnd(readFrom txcsstypes.CSSLocation, code string, start [2]int, message string, end ...[2]int) *UnexpectedEnd {
	return &UnexpectedEnd{TokenError: *NewTokenError(readFrom, code, start, message, end...)}
}

// Unwrap exposes the embedded TokenError so that errors.As can match both
// *UnexpectedEnd and *TokenError, mirroring the Python exception hierarchy.
func (e *UnexpectedEnd) Unwrap() error { return &e.TokenError }

// IsTokenError reports whether err is a CSS tokenisation error, either a
// *TokenError or an *UnresolvedVariableError (which subclasses TokenError in
// Python).
func IsTokenError(err error) bool {
	if err == nil {
		return false
	}
	var tokenErr *TokenError
	if errors.As(err, &tokenErr) {
		return true
	}
	var unresolved *txcsserrors.UnresolvedVariableError
	return errors.As(err, &unresolved)
}

// ---------------------------------------------------------------------------
// Python regular expression translation
// ---------------------------------------------------------------------------

// cssPySpaceClassBody matches exactly the characters Python's `re` module
// considers whitespace for \s (inside a character class).
const cssPySpaceClassBody = `\t\n\v\f\r \x{1c}-\x{1f}\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// cssTranslateRegex rewrites Python regular expression escape classes into
// their Unicode-exact Go RE2 counterparts:
//
//	\d -> \p{Nd}                      (Unicode decimal digits, like Python)
//	\s -> Python's Unicode whitespace  (see cssPySpaceClassBody)
//	\w -> [\p{L}\p{N}\p{Pc}]           (Unicode word characters, like Python)
//
// Everything else (including all other escapes and character classes) is left
// untouched. Go's RE2 already accepts Python's escapes of ASCII punctuation
// such as \#, \/, \! and \:.
func cssTranslateRegex(pattern string) string {
	var builder strings.Builder
	builder.Grow(len(pattern))
	inClass := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			next := pattern[i+1]
			switch next {
			case 'd':
				if inClass {
					builder.WriteString(`\p{Nd}`)
				} else {
					builder.WriteString(`[\p{Nd}]`)
				}
				i++
				continue
			case 's':
				if inClass {
					builder.WriteString(cssPySpaceClassBody)
				} else {
					builder.WriteByte('[')
					builder.WriteString(cssPySpaceClassBody)
					builder.WriteByte(']')
				}
				i++
				continue
			case 'w':
				if inClass {
					builder.WriteString(`\p{L}\p{N}\p{Pc}`)
				} else {
					builder.WriteString(`[\p{L}\p{N}\p{Pc}]`)
				}
				i++
				continue
			}
			builder.WriteByte(c)
			builder.WriteByte(next)
			i++
			continue
		}
		switch c {
		case '[':
			if !inClass {
				inClass = true
			}
		case ']':
			inClass = false
		}
		builder.WriteByte(c)
	}
	return builder.String()
}

// ---------------------------------------------------------------------------
// Expect
// ---------------------------------------------------------------------------

// ExpectToken is a named regular expression alternative of an Expect
// (the equivalent of one keyword argument of Python's Expect constructor).
type ExpectToken struct {
	Name  string
	Regex string
}

// Expect describes the format of the tokens that may be matched at a point in
// the input (Python's Expect).
type Expect struct {
	// Description describes this class of tokens, used in errors. As in Python
	// it is prefixed with "Expected ".
	Description string
	// Names are the token names, in alternation order.
	Names []string
	// Regexes are the token regular expressions, in alternation order.
	Regexes []string

	expectEOF       bool
	expectSemicolon bool
	extractText     bool
	anchored        *regexp.Regexp
	unanchored      *regexp.Regexp
}

// NewExpect creates an Expect object for the given ordered token alternatives.
// The description is used in errors and is prefixed with "Expected ".
//
// Like Python's re.compile, this panics if one of the regular expressions is
// invalid.
func NewExpect(description string, tokens ...ExpectToken) *Expect {
	expect := &Expect{
		Description:     "Expected " + description,
		expectSemicolon: true,
	}
	parts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		expect.Names = append(expect.Names, token.Name)
		expect.Regexes = append(expect.Regexes, token.Regex)
		parts = append(parts, "(?P<"+token.Name+">"+cssTranslateRegex(token.Regex)+")")
	}
	pattern := "(" + strings.Join(parts, "|") + ")"
	// Python's `$` also matches just before a trailing newline; (?m) gives Go
	// the same behaviour when matching a single line.
	expect.unanchored = regexp.MustCompile("(?m)" + pattern)
	expect.anchored = regexp.MustCompile(`(?m)\A` + pattern)
	return expect
}

// ExpectEOF sets whether an end of file is expected. It returns the receiver
// so calls can be chained (Python's Expect.expect_eof).
func (e *Expect) ExpectEOF(eof bool) *Expect {
	e.expectEOF = eof
	return e
}

// ExpectSemicolon sets whether the tokenizer expects text to be terminated
// with a semicolon. It returns the receiver (Python's Expect.expect_semicolon).
func (e *Expect) ExpectSemicolon(semicolon bool) *Expect {
	e.expectSemicolon = semicolon
	return e
}

// ExtractText sets whether unmatched text should be returned as "text" tokens.
// It returns the receiver (Python's Expect.extract_text).
func (e *Expect) ExtractText(extract bool) *Expect {
	e.extractText = extract
	return e
}

// ExpectsEOF reports whether an end of file is expected.
func (e *Expect) ExpectsEOF() bool { return e.expectEOF }

// ExpectsSemicolon reports whether a semicolon is expected.
func (e *Expect) ExpectsSemicolon() bool { return e.expectSemicolon }

// ExtractsText reports whether unmatched text is extracted as "text" tokens.
func (e *Expect) ExtractsText() bool { return e.extractText }

// ExpectMatch is the result of a successful Expect.Match or Expect.Search.
type ExpectMatch struct {
	// Line is the line the match was found in.
	Line string
	// Indices holds byte submatch indices into Line, in the same format as
	// regexp.FindStringSubmatchIndex: [start0, end0, start1, end1, ...].
	// Group 0 is the whole match; group 1 is the outer alternation group and
	// groups 2.. are the named token groups. Unmatched groups are -1.
	Indices []int
}

func newExpectMatch(line string, indices []int, base int) *ExpectMatch {
	absolute := make([]int, len(indices))
	for i, index := range indices {
		if index < 0 {
			absolute[i] = -1
		} else {
			absolute[i] = index + base
		}
	}
	return &ExpectMatch{Line: line, Indices: absolute}
}

// NumGroups returns the number of capturing groups, excluding group 0
// (the length of Python's Match.groups()).
func (m *ExpectMatch) NumGroups() int {
	if len(m.Indices) < 2 {
		return 0
	}
	return len(m.Indices)/2 - 1
}

// Group returns the text of capturing group i (0 is the whole match) and
// whether the group participated in the match (Python's Match.group returns
// None for unmatched groups).
func (m *ExpectMatch) Group(i int) (string, bool) {
	if i < 0 || 2*i+1 >= len(m.Indices) {
		return "", false
	}
	start, end := m.Indices[2*i], m.Indices[2*i+1]
	if start < 0 || end < 0 {
		return "", false
	}
	return m.Line[start:end], true
}

// Groups returns the text of every capturing group except group 0. Unmatched
// groups are returned as the empty string (use Group to distinguish them).
func (m *ExpectMatch) Groups() []string {
	count := m.NumGroups()
	groups := make([]string, count)
	for i := 0; i < count; i++ {
		groups[i], _ = m.Group(i + 1)
	}
	return groups
}

// Start returns the 0-indexed column (in characters) where the match starts
// (Python's Match.start()).
func (m *ExpectMatch) Start() int {
	if len(m.Indices) < 2 || m.Indices[0] < 0 {
		return -1
	}
	return utf8.RuneCountInString(m.Line[:m.Indices[0]])
}

// End returns the 0-indexed column (in characters) where the match ends
// (Python's Match.end()).
func (m *ExpectMatch) End() int {
	if len(m.Indices) < 2 || m.Indices[1] < 0 {
		return -1
	}
	return utf8.RuneCountInString(m.Line[:m.Indices[1]])
}

// Span returns Start and End (Python's Match.span()).
func (m *ExpectMatch) Span() (int, int) { return m.Start(), m.End() }

// Match tries to match the expectation at character column pos of line,
// returning nil if there is no match (Python's compiled regex match()).
func (e *Expect) Match(line string, pos int) *ExpectMatch {
	if e.anchored == nil {
		return nil
	}
	bytePos := CssRuneIndexToByte(line, pos)
	indices := e.anchored.FindStringSubmatchIndex(line[bytePos:])
	if indices == nil {
		return nil
	}
	return newExpectMatch(line, indices, bytePos)
}

// Search looks for the first match of the expectation at or after character
// column pos of line, returning nil if there is no match (Python's compiled
// regex search()).
func (e *Expect) Search(line string, pos int) *ExpectMatch {
	if e.unanchored == nil {
		return nil
	}
	bytePos := CssRuneIndexToByte(line, pos)
	indices := e.unanchored.FindStringSubmatchIndex(line[bytePos:])
	if indices == nil {
		return nil
	}
	return newExpectMatch(line, indices, bytePos)
}

// cssRuneIndexToByte converts a character (rune) offset in s to a byte offset.
// Offsets before the start of the string map to 0; offsets past the end map to
// len(s).
//
//nolint:revive // legacy exported name
func CssRuneIndexToByte(s string, index int) int {
	if index <= 0 {
		return 0
	}
	count := 0
	for i := range s {
		if count == index {
			return i
		}
		count++
	}
	return len(s)
}

// ---------------------------------------------------------------------------
// Token
// ---------------------------------------------------------------------------

// ReferencedBy describes where a substituted token was referenced from
// (Python's ReferencedBy NamedTuple). Location is 0-indexed.
type ReferencedBy struct {
	Name     string
	Location [2]int
	Length   int
	Code     string
}

// Token is a token produced by the tokenizer (Python's Token NamedTuple).
type Token struct {
	Name string
	// Value is the text of the token.
	Value string
	// ReadFrom is the location the CSS was read from.
	ReadFrom txcsstypes.CSSLocation
	// Code is the code the token came from.
	Code string
	// Location is the token starting location, 0-indexed (line, column in
	// characters).
	Location [2]int
	// ReferencedBy is set when this token was substituted for a CSS variable
	// reference; it records where the reference was made.
	ReferencedBy *ReferencedBy
}

// Start returns the start line and column (1-indexed).
func (t Token) Start() [2]int {
	return [2]int{t.Location[0] + 1, t.Location[1] + 1}
}

// End returns the end line and column (1-indexed). As in Python this does not
// account for newlines inside the token value.
func (t Token) End() [2]int {
	return [2]int{t.Location[0] + 1, t.Location[1] + utf8.RuneCountInString(t.Value) + 1}
}

// WithReference returns a copy of the Token with reference information
// attached. This is used for variable substitution, where a variable reference
// can refer to tokens which were defined elsewhere.
func (t Token) WithReference(by *ReferencedBy) Token {
	t.ReferencedBy = by
	return t
}

// HasReference reports whether the token was substituted for a variable
// reference.
func (t Token) HasReference() bool { return t.ReferencedBy != nil }

// Equal reports whether two tokens are equal, comparing the reference by value
// (Python's NamedTuple equality).
func (t Token) Equal(other Token) bool {
	if t.Name != other.Name ||
		t.Value != other.Value ||
		t.ReadFrom != other.ReadFrom ||
		t.Code != other.Code ||
		t.Location != other.Location {
		return false
	}
	if (t.ReferencedBy == nil) != (other.ReferencedBy == nil) {
		return false
	}
	return t.ReferencedBy == nil || *t.ReferencedBy == *other.ReferencedBy
}

// String returns the token value (Python's Token.__str__).
func (t Token) String() string { return t.Value }

// ---------------------------------------------------------------------------
// Line splitting
// ---------------------------------------------------------------------------

// cssIsPyLineBoundary reports whether r is a line boundary recognised by
// Python's str.splitlines().
//
//nolint:revive // legacy exported name
func CssIsPyLineBoundary(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// cssSplitLines splits text on Python's line boundaries, keeping the line
// endings (Python's str.splitlines(keepends=True)).
//
//nolint:revive // legacy exported name
func CssSplitLines(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if !CssIsPyLineBoundary(r) {
			i += size
			continue
		}
		end := i + size
		if r == '\r' && end < len(text) && text[end] == '\n' {
			end++
		}
		lines = append(lines, text[start:end])
		start = end
		i = end
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

// ---------------------------------------------------------------------------
// Tokenizer
// ---------------------------------------------------------------------------

// Tokenizer tokenizes Textual CSS (Python's Tokenizer).
type Tokenizer struct {
	// ReadFrom is the location the CSS was read from.
	ReadFrom txcsstypes.CSSLocation
	// Code is the text being tokenized.
	Code string
	// Lines holds the lines of Code, with line endings (Python's
	// str.splitlines(keepends=True)).
	Lines []string
	// LineNo is the current 0-indexed line number.
	LineNo int
	// ColNo is the current 0-indexed column (in characters).
	ColNo int
}

// NewTokenizer creates a Tokenizer for text. readFrom is the location the CSS
// was read from and defaults to the empty location.
func NewTokenizer(text string, readFrom ...txcsstypes.CSSLocation) *Tokenizer {
	location := txcsstypes.CSSLocation{}
	if len(readFrom) > 0 {
		location = readFrom[0]
	}
	return &Tokenizer{
		ReadFrom: location,
		Code:     text,
		Lines:    CssSplitLines(text),
	}
}

// GetToken gets the next token according to expect.
//
// It returns a *UnexpectedEnd if the input ends prematurely and a *TokenError
// if the input does not match the expectation.
func (t *Tokenizer) GetToken(expect *Expect) (Token, error) {
	lineNo := t.LineNo
	colNo := t.ColNo
	if lineNo >= len(t.Lines) {
		if expect.expectEOF {
			return Token{
				Name:     "eof",
				Value:    "",
				ReadFrom: t.ReadFrom,
				Code:     t.Code,
				Location: [2]int{lineNo, colNo},
			}, nil
		}
		message := "Unexpected end of text"
		if expect.expectSemicolon {
			message = "Unexpected end of file; did you forget a '}' ?"
		}
		return Token{}, NewUnexpectedEnd(t.ReadFrom, t.Code, [2]int{lineNo + 1, colNo + 1}, message)
	}
	line := t.Lines[lineNo]
	var precedingText string
	var match *ExpectMatch
	if expect.extractText {
		match = expect.Search(line, colNo)
		if match == nil {
			precedingText = line[CssRuneIndexToByte(line, t.ColNo):]
			t.LineNo++
			t.ColNo = 0
		} else {
			start, _ := match.Span()
			colNo = start
			precedingText = line[CssRuneIndexToByte(line, t.ColNo):CssRuneIndexToByte(line, colNo)]
			t.ColNo = colNo
		}
		if precedingText != "" {
			return Token{
				Name:     "text",
				Value:    precedingText,
				ReadFrom: t.ReadFrom,
				Code:     t.Code,
				Location: [2]int{lineNo, colNo},
			}, nil
		}
	} else {
		match = expect.Match(line, colNo)
	}

	if match == nil {
		errorLine := line[CssRuneIndexToByte(line, colNo):]
		found := errorLine
		if index := strings.IndexByte(found, ';'); index >= 0 {
			found = found[:index]
		}
		errorMessage := expect.Description + " (found " + txcssscalar.ScalarPyReprString(found) + ")."
		if expect.expectSemicolon && !strings.HasSuffix(errorLine, ";") {
			errorMessage += "; Did you forget a semicolon at the end of a line?"
		}
		return Token{}, NewTokenError(t.ReadFrom, t.Code, [2]int{lineNo + 1, colNo + 1}, errorMessage)
	}

	name := ""
	value := ""
	for index, groupName := range expect.Names {
		if groupValue, ok := match.Group(index + 2); ok {
			name = groupName
			value = groupValue
			break
		}
	}
	if name == "" {
		// Unreachable: the outer alternation group always matches one branch.
		panic("textual: css tokenizer matched no token group")
	}

	token := Token{
		Name:     name,
		Value:    value,
		ReadFrom: t.ReadFrom,
		Code:     t.Code,
		Location: [2]int{lineNo, colNo},
	}

	if token.Name == "pseudo_class" {
		pseudoClass := strings.Trim(token.Value, ":")
		if _, valid := txcssconstants.ValidPseudoClasses[pseudoClass]; !valid {
			validNames := CssSortedKeys(txcssconstants.ValidPseudoClasses)
			allValid := "must be one of " + CssFriendlyList(validNames, "or")
			suggestion := CssGetSuggestion(pseudoClass, validNames)
			var message string
			if suggestion != "" {
				message = fmt.Sprintf(
					"unknown pseudo-class %s; did you mean %s?; %s",
					txcssscalar.ScalarPyReprString(pseudoClass),
					txcssscalar.ScalarPyReprString(suggestion),
					allValid,
				)
			} else {
				message = fmt.Sprintf(
					"unknown pseudo-class %s; %s",
					txcssscalar.ScalarPyReprString(pseudoClass),
					allValid,
				)
			}
			return Token{}, NewTokenError(t.ReadFrom, t.Code, [2]int{lineNo + 1, colNo + 1}, message)
		}
	}

	colNo += utf8.RuneCountInString(value)
	if colNo >= utf8.RuneCountInString(line) {
		lineNo++
		colNo = 0
	}
	t.LineNo = lineNo
	t.ColNo = colNo
	return token, nil
}

// SkipTo skips tokens until expect matches, and returns that token
// (Python's Tokenizer.skip_to).
//
// It returns a *UnexpectedEnd if the end of the input is reached first.
func (t *Tokenizer) SkipTo(expect *Expect) (Token, error) {
	lineNo := t.LineNo
	colNo := t.ColNo
	for {
		if lineNo >= len(t.Lines) {
			message := "Unexpected end of markup"
			if expect.expectSemicolon {
				message = "Unexpected end of file; did you forget a '}' ?"
			}
			return Token{}, NewUnexpectedEnd(t.ReadFrom, t.Code, [2]int{lineNo, colNo}, message)
		}
		line := t.Lines[lineNo]
		match := expect.Search(line, colNo)
		if match == nil {
			lineNo++
			colNo = 0
		} else {
			start, _ := match.Span()
			t.LineNo = lineNo
			t.ColNo = start
			return t.GetToken(expect)
		}
	}
}

// ---------------------------------------------------------------------------
// Suggestion helpers (ports of textual/suggestions.py and
// textual/css/_error_tools.py used by the tokenizer)
// ---------------------------------------------------------------------------

// cssSortedKeys returns the keys of a string set sorted by lower case, then
// by value, for deterministic iteration (Python sets have no defined order).
//
//nolint:revive // legacy exported name
func CssSortedKeys(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		lowerI, lowerJ := strings.ToLower(keys[i]), strings.ToLower(keys[j])
		if lowerI != lowerJ {
			return lowerI < lowerJ
		}
		return keys[i] < keys[j]
	})
	return keys
}

// cssFriendlyList generates a readable list of words, e.g.
// "'foo', 'bar', or 'baz'" (Python's _error_tools.friendly_list).
//
//nolint:revive // legacy exported name
func CssFriendlyList(words []string, joiner string, omitEmpty ...bool) string {
	omit := true
	if len(omitEmpty) > 0 {
		omit = omitEmpty[0]
	}
	filtered := make([]string, 0, len(words))
	for _, word := range words {
		if word != "" || !omit {
			filtered = append(filtered, word)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return strings.ToLower(filtered[i]) < strings.ToLower(filtered[j])
	})
	quoted := make([]string, len(filtered))
	for index, word := range filtered {
		quoted[index] = txcssscalar.ScalarPyReprString(word)
	}
	switch len(quoted) {
	case 0:
		return ""
	case 1:
		return quoted[0]
	case 2:
		return quoted[0] + " " + joiner + " " + quoted[1]
	default:
		return strings.Join(quoted[:len(quoted)-1], ", ") + ", " + joiner + " " + quoted[len(quoted)-1]
	}
}

// cssGetSuggestion returns a close match of word amongst possibilities, or ""
// if no close matches could be found (Python's suggestions.get_suggestion).
//
// It reuses the difflib.SequenceMatcher port written for color suggestions,
// which reproduces difflib.get_close_matches(word, possible_words, n=1).
//
//nolint:revive // legacy exported name
func CssGetSuggestion(word string, possibilities []string) string {
	return txcolor.ColorGetSuggestion(word, possibilities)
}

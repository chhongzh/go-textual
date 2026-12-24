package csstokenizer

import (
	"sort"

	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// This file is a faithful Go port of textual/css/tokenize.py.
//
// It defines the regular expressions and Expect tables of the Textual CSS
// tokenizer, the TCSSTokenizerState state machines, the module level
// Tokenize/TokenizeDeclarations/TokenizeValue/TokenizeStyle/TokenizeValues
// functions and the generic TokenizerState base class.
//
// As in Python, tokenization is driven lazily: internal token streams yield one
// Token at a time, and the public functions collect the tokens into a slice.
// Lazy streams are what allow later stages (variable substitution and rule
// parsing) to report the first error in source order, exactly as Python's
// generator pipeline does.

// ---------------------------------------------------------------------------
// Regular expression building blocks (Python's module level constants)
// ---------------------------------------------------------------------------

// CSSPercent matches a percentage scalar, e.g. "50%" or "-1.5%".
const CSSPercent = `-?\d+\.?\d*%`

// CSSDecimal matches a decimal number.
const CSSDecimal = `-?\d+\.?\d*`

// CSSComma matches a comma surrounded by optional whitespace.
const CSSComma = `\s*,\s*`

// CSSOpenBrace matches an opening parenthesis followed by optional whitespace.
const CSSOpenBrace = `\(\s*`

// CSSCloseBrace matches optional whitespace followed by a closing parenthesis.
const CSSCloseBrace = `\s*\)`

// CSSHexColor matches a 3, 4, 6 or 8 digit hexadecimal colour.
const CSSHexColor = `\#[0-9a-fA-F]{8}|\#[0-9a-fA-F]{6}|\#[0-9a-fA-F]{4}|\#[0-9a-fA-F]{3}`

// CSSRGBColor matches the rgb(...) and rgba(...) colour functions.
const CSSRGBColor = `rgb` + CSSOpenBrace + CSSDecimal + CSSComma + CSSDecimal + CSSComma + CSSDecimal + CSSCloseBrace +
	`|rgba` + CSSOpenBrace + CSSDecimal + CSSComma + CSSDecimal + CSSComma + CSSDecimal + CSSComma + CSSDecimal + CSSCloseBrace

// CSSHSLColor matches the hsl(...) and hsla(...) colour functions.
const CSSHSLColor = `hsl` + CSSOpenBrace + CSSDecimal + CSSComma + CSSPercent + CSSComma + CSSPercent + CSSCloseBrace +
	`|hsla` + CSSOpenBrace + CSSDecimal + CSSComma + CSSPercent + CSSComma + CSSPercent + CSSComma + CSSDecimal + CSSCloseBrace

// CSSCommentLine matches a single line comment (a '#' followed by a space).
const CSSCommentLine = `\# .*$`

// CSSCommentStart matches the start of a block comment.
const CSSCommentStart = `\/\*`

// CSSScalar matches a number with a scalar unit.
const CSSScalar = CSSDecimal + `(?:fr|%|w|h|vw|vh)`

// CSSDuration matches a duration, e.g. "250ms" or "1s".
const CSSDuration = `\d+\.?\d*(?:ms|s)`

// CSSNumber matches a plain number.
const CSSNumber = `\-?\d+\.?\d*`

// CSSColor matches any colour literal: hex, rgb(a) or hsl(a).
const CSSColor = CSSHexColor + `|` + CSSRGBColor + `|` + CSSHSLColor

// CSSKeyValue matches a key=value token.
const CSSKeyValue = `[a-zA-Z_-][a-zA-Z0-9_-]*=[0-9a-zA-Z_\-\/]+`

// CSSToken matches a bare token such as an identifier or colour name.
const CSSToken = `[a-zA-Z_][a-zA-Z0-9_-]*` //nolint:gosec // regex pattern, not a credential

// CSSString matches a double quoted string.
const CSSString = `\".*?\"`

// CSSVariableRef matches a CSS variable reference, e.g. "$warning".
const CSSVariableRef = `\$[a-zA-Z0-9_\-]+`

// CSSIdentifier matches a CSS identifier.
const CSSIdentifier = `[a-zA-Z_\-][a-zA-Z0-9_\-]*`

// CSSSelectorTypeName matches a selector representing a Widget type name.
//
// Selectors representing Widget type names should start with upper case or '_'.
// The fact that a selector starts with an upper case letter or '_' is relevant
// in the context of nested CSS to help determine whether xxx:yyy is a
// declaration + value or a selector + pseudo-class.
const CSSSelectorTypeName = `[A-Z_][a-zA-Z0-9_]*`

// CSSDeclarationName matches the name of a TCSS declaration.
//
// Declaration of TCSS rules start with lowercase.
// The fact that a declaration starts with a lower case letter is relevant in
// the context of nested CSS to help determine whether xxx:yyy is a declaration
// + value or a selector + pseudo-class.
const CSSDeclarationName = `[a-z][a-zA-Z0-9_\-]*`

// CSSDeclarationValues are the named regular expressions permitted in variable
// and rule declarations, in the insertion order of Python's DECLARATION_VALUES
// dict (the order matters, it is the alternation order of the tokenizer).
var CSSDeclarationValues = []ExpectToken{
	{Name: "scalar", Regex: CSSScalar},
	{Name: "duration", Regex: CSSDuration},
	{Name: "number", Regex: CSSNumber},
	{Name: "color", Regex: CSSColor},
	{Name: "key_value", Regex: CSSKeyValue},
	{Name: "token", Regex: CSSToken},
	{Name: "string", Regex: CSSString},
	{Name: "variable_ref", Regex: CSSVariableRef},
}

// cssExpectTokens concatenates token lists in order.
func cssExpectTokens(groups ...[]ExpectToken) []ExpectToken {
	var tokens []ExpectToken
	for _, group := range groups {
		tokens = append(tokens, group...)
	}
	return tokens
}

// ---------------------------------------------------------------------------
// Expect tables
// ---------------------------------------------------------------------------

// Token names shared by several expectations and state transitions.
const (
	tokenWhitespace        = "whitespace"
	tokenCommentStart      = "comment_start"
	tokenCommentLine       = "comment_line"
	tokenDeclarationSetEnd = "declaration_set_end"
	tokenDeclarationName   = "declaration_name"
)

// ExpectRootScope is the tokenizer's expectation at the root / highest level
// of scope in the CSS file: selectors, comments, variable definitions, etc.
var ExpectRootScope = NewExpect(
	"selector or end of file",
	ExpectToken{Name: tokenWhitespace, Regex: `\s+`},
	ExpectToken{Name: tokenCommentStart, Regex: CSSCommentStart},
	ExpectToken{Name: tokenCommentLine, Regex: CSSCommentLine},
	ExpectToken{Name: "selector_start_id", Regex: `\#` + CSSIdentifier},
	ExpectToken{Name: "selector_start_class", Regex: `\.` + CSSIdentifier},
	ExpectToken{Name: "selector_start_universal", Regex: `\*`},
	ExpectToken{Name: "selector_start", Regex: CSSSelectorTypeName},
	ExpectToken{Name: "variable_name", Regex: CSSVariableRef + `:`},
	ExpectToken{Name: tokenDeclarationSetEnd, Regex: `\}`},
).ExpectEOF(true)

// ExpectRootNested is the expectation for a selector or end of file inside a
// nested rule set (it additionally accepts declarations and the nesting
// operator).
var ExpectRootNested = NewExpect(
	"selector or end of file",
	ExpectToken{Name: tokenWhitespace, Regex: `\s+`},
	ExpectToken{Name: tokenCommentStart, Regex: CSSCommentStart},
	ExpectToken{Name: tokenCommentLine, Regex: CSSCommentLine},
	ExpectToken{Name: tokenDeclarationName, Regex: CSSDeclarationName + `\:`},
	ExpectToken{Name: "selector_start_id", Regex: `\#` + CSSIdentifier},
	ExpectToken{Name: "selector_start_class", Regex: `\.` + CSSIdentifier},
	ExpectToken{Name: "selector_start_universal", Regex: `\*`},
	ExpectToken{Name: "selector_start", Regex: CSSSelectorTypeName},
	ExpectToken{Name: "variable_name", Regex: CSSVariableRef + `:`},
	ExpectToken{Name: tokenDeclarationSetEnd, Regex: `\}`},
	ExpectToken{Name: "nested", Regex: `\&`},
)

// ExpectVariableNameContinue is the expectation after a variable declaration,
// i.e. the variable's value, e.g. "$warning-text: TOKENS;".
var ExpectVariableNameContinue = NewExpect(
	"variable value",
	cssExpectTokens(
		[]ExpectToken{
			{Name: "variable_value_end", Regex: `\n|;`},
			{Name: tokenWhitespace, Regex: `\s+`},
			{Name: tokenCommentStart, Regex: CSSCommentStart},
			{Name: tokenCommentLine, Regex: CSSCommentLine},
		},
		CSSDeclarationValues,
	)...,
).ExpectEOF(true)

// ExpectCommentEnd is the expectation inside a block comment.
var ExpectCommentEnd = NewExpect(
	"comment end",
	ExpectToken{Name: "comment_end", Regex: `\*\/`},
)

// ExpectSelectorContinue is the expectation after a selector, e.g. after
// ".my-class" we may find pseudo-classes, other selectors, combinators, etc.
var ExpectSelectorContinue = NewExpect(
	"selector or {",
	ExpectToken{Name: tokenWhitespace, Regex: `\s+`},
	ExpectToken{Name: tokenCommentStart, Regex: CSSCommentStart},
	ExpectToken{Name: tokenCommentLine, Regex: CSSCommentLine},
	ExpectToken{Name: "pseudo_class", Regex: `\:[a-zA-Z_-]+`},
	ExpectToken{Name: "selector_id", Regex: `\#` + CSSIdentifier},
	ExpectToken{Name: "selector_class", Regex: `\.` + CSSIdentifier},
	ExpectToken{Name: "selector_universal", Regex: `\*`},
	ExpectToken{Name: "selector", Regex: CSSSelectorTypeName},
	ExpectToken{Name: "combinator_child", Regex: `>`},
	ExpectToken{Name: "new_selector", Regex: `,`},
	ExpectToken{Name: "declaration_set_start", Regex: `\{`},
	ExpectToken{Name: tokenDeclarationSetEnd, Regex: `\}`},
	ExpectToken{Name: "nested", Regex: `\&`},
).ExpectEOF(true)

// ExpectDeclaration is the expectation at the start of a rule declaration or
// nested selector, e.g. "text: red;" or ".child {".
var ExpectDeclaration = NewExpect(
	"rule or selector",
	ExpectToken{Name: "nested", Regex: `\&`},
	ExpectToken{Name: tokenWhitespace, Regex: `\s+`},
	ExpectToken{Name: tokenCommentStart, Regex: CSSCommentStart},
	ExpectToken{Name: tokenCommentLine, Regex: CSSCommentLine},
	ExpectToken{Name: tokenDeclarationName, Regex: CSSDeclarationName + `\:`},
	ExpectToken{Name: tokenDeclarationSetEnd, Regex: `\}`},
	ExpectToken{Name: "selector_start_id", Regex: `\#` + CSSIdentifier},
	ExpectToken{Name: "selector_start_class", Regex: `\.` + CSSIdentifier},
	ExpectToken{Name: "selector_start_universal", Regex: `\*`},
	ExpectToken{Name: "selector_start", Regex: CSSSelectorTypeName},
)

// ExpectDeclarationSolo is the expectation for a single declaration (used when
// tokenizing declarations on their own).
var ExpectDeclarationSolo = NewExpect(
	"rule declaration",
	ExpectToken{Name: tokenWhitespace, Regex: `\s+`},
	ExpectToken{Name: tokenCommentStart, Regex: CSSCommentStart},
	ExpectToken{Name: tokenCommentLine, Regex: CSSCommentLine},
	ExpectToken{Name: tokenDeclarationName, Regex: CSSDeclarationName + `\:`},
	ExpectToken{Name: tokenDeclarationSetEnd, Regex: `\}`},
).ExpectEOF(true)

// ExpectDeclarationContent is the expectation for the value(s)/content of a
// rule declaration, e.g. "text: red;".
var ExpectDeclarationContent = NewExpect(
	"rule value or end of declaration",
	cssExpectTokens(
		[]ExpectToken{
			{Name: "declaration_end", Regex: `;`},
			{Name: tokenWhitespace, Regex: `\s+`},
			{Name: tokenCommentStart, Regex: CSSCommentStart},
			{Name: tokenCommentLine, Regex: CSSCommentLine},
		},
		CSSDeclarationValues,
		[]ExpectToken{
			{Name: "important", Regex: `\!important`},
			{Name: "comma", Regex: `,`},
			{Name: tokenDeclarationSetEnd, Regex: `\}`},
		},
	)...,
)

// ExpectDeclarationContentSolo is like ExpectDeclarationContent but allows the
// end of the input.
var ExpectDeclarationContentSolo = NewExpect(
	"rule value or end of declaration",
	cssExpectTokens(
		[]ExpectToken{
			{Name: "declaration_end", Regex: `;`},
			{Name: tokenWhitespace, Regex: `\s+`},
			{Name: tokenCommentStart, Regex: CSSCommentStart},
			{Name: tokenCommentLine, Regex: CSSCommentLine},
		},
		CSSDeclarationValues,
		[]ExpectToken{
			{Name: "important", Regex: `\!important`},
			{Name: "comma", Regex: `,`},
			{Name: tokenDeclarationSetEnd, Regex: `\}`},
		},
	)...,
).ExpectEOF(true)

// expectStyleToken is the expectation of the style tokenizer (Python's
// StyleTokenizerState.EXPECT).
var ExpectStyleToken = NewExpect(
	"style token",
	ExpectToken{Name: "key_value", Regex: `[@a-zA-Z_-][a-zA-Z0-9_-]*=.*`},
	ExpectToken{Name: "key_value_quote", Regex: `[@a-zA-Z_-][a-zA-Z0-9_-]*='.*'`},
	ExpectToken{Name: "key_value_double_quote", Regex: `[@a-zA-Z_-][a-zA-Z0-9_-]*=".*\"`},
	ExpectToken{Name: "percent", Regex: CSSPercent},
	ExpectToken{Name: "color", Regex: CSSColor},
	ExpectToken{Name: "token", Regex: CSSToken},
	ExpectToken{Name: "variable_ref", Regex: CSSVariableRef},
	ExpectToken{Name: tokenWhitespace, Regex: `\s+`},
).ExpectEOF(true).ExpectSemicolon(false)

// ---------------------------------------------------------------------------
// Lazy token streams
// ---------------------------------------------------------------------------

// tokenStream is a lazy stream of tokens, mirroring Python's generator based
// tokenizers. next returns (token, true, nil) for each token, (Token{}, false,
// nil) once the stream is exhausted, or an error.
type TokenStream interface {
	Next() (Token, bool, error)
}

// sliceTokenStream iterates over a slice of tokens.
type sliceTokenStream struct {
	tokens []Token
	index  int
}

func NewSliceTokenStream(tokens []Token) TokenStream {
	return &sliceTokenStream{tokens: tokens}
}

func (s *sliceTokenStream) Next() (Token, bool, error) {
	if s.index >= len(s.tokens) {
		return Token{}, false, nil
	}
	token := s.tokens[s.index]
	s.index++
	return token, true, nil
}

// ---------------------------------------------------------------------------
// TokenizerState (generic pushdown state machine, used by markup)
// ---------------------------------------------------------------------------

// TokenizerState is a generic tokenizer state machine (Python's
// TokenizerState). Subclasses (or callers configuring a TokenizerState
// directly) provide the initial expectation and the state transition tables.
type TokenizerState struct {
	// InitialExpect is the expectation at the start of tokenization (Python's
	// EXPECT class variable). It defaults to ExpectRootScope.
	InitialExpect *Expect
	// StateMap maps token names to the next Expect (Python's STATE_MAP).
	StateMap map[string]*Expect
	// StatePush maps token names to an Expect to push on the state stack
	// (Python's STATE_PUSH).
	StatePush map[string]*Expect
	// StatePop is the set of token names that pop the state stack (Python's
	// STATE_POP).
	StatePop map[string]string
	// expect is the current expectation.
	CurrentExpect *Expect
}

// NewTokenizerState creates a TokenizerState with the given initial
// expectation (Python's TokenizerState.__init__). If initial is nil,
// ExpectRootScope is used.
func NewTokenizerState(initial *Expect) *TokenizerState {
	if initial == nil {
		initial = ExpectRootScope
	}
	return &TokenizerState{
		InitialExpect: initial,
		StateMap:      map[string]*Expect{},
		StatePush:     map[string]*Expect{},
		StatePop:      map[string]string{},
		CurrentExpect: initial,
	}
}

// Expect sets the current expectation (Python's TokenizerState.expect).
func (s *TokenizerState) Expect(expect *Expect) {
	s.CurrentExpect = expect
}

// Tokenize tokenizes code according to the state machine (Python's
// TokenizerState.__call__). On error the tokens produced so far are returned
// along with the error.
func (s *TokenizerState) Tokenize(code string, readFrom txcsstypes.CSSLocation) ([]Token, error) {
	stream := &pushdownTokenStream{
		state:     s,
		tokenizer: NewTokenizer(code, readFrom),
	}
	var tokens []Token
	for {
		token, ok, err := stream.Next()
		if err != nil {
			return tokens, err
		}
		if !ok {
			break
		}
		tokens = append(tokens, token)
	}
	return tokens, nil
}

// pushdownTokenStream implements the generic TokenizerState loop lazily.
type pushdownTokenStream struct {
	state     *TokenizerState
	tokenizer *Tokenizer
	stack     []*Expect
	done      bool
}

func (s *pushdownTokenStream) Next() (Token, bool, error) {
	if s.done {
		return Token{}, false, nil
	}
	expect := s.state.CurrentExpect
	if expect == nil {
		expect = s.state.InitialExpect
		s.state.CurrentExpect = expect
	}
	token, err := s.tokenizer.GetToken(expect)
	if err != nil {
		return Token{}, false, err
	}
	name := token.Name
	if next, ok := s.state.StateMap[name]; ok {
		s.state.CurrentExpect = next
	} else if push, ok := s.state.StatePush[name]; ok {
		s.state.CurrentExpect = push
		s.stack = append(s.stack, expect)
	} else if _, ok := s.state.StatePop[name]; ok {
		if len(s.stack) > 0 {
			s.state.CurrentExpect = s.stack[len(s.stack)-1]
			s.stack = s.stack[:len(s.stack)-1]
		} else {
			s.state.CurrentExpect = s.state.InitialExpect
			token.Name = "end_tag"
			return token, true, nil
		}
	}
	if name == "eof" {
		s.done = true
	}
	return token, true, nil
}

// ---------------------------------------------------------------------------
// TCSSTokenizerState
// ---------------------------------------------------------------------------

// TCSSTokenizerState is the state machine for the Textual CSS tokenizer
// (Python's TCSSTokenizerState).
type TCSSTokenizerState struct {
	// Expect is the initial expectation of the tokenizer (Python's EXPECT).
	Expect *Expect
	// StateMap maps token names to the Expects that follow them (Python's
	// STATE_MAP). Token names missing from the map leave the expectation
	// unchanged.
	StateMap map[string]*Expect
}

// tcssStateMap returns the default CSS tokenizer state transitions.
func TcssStateMap() map[string]*Expect {
	return map[string]*Expect{
		"variable_name":            ExpectVariableNameContinue,
		"variable_value_end":       ExpectRootScope,
		"selector_start":           ExpectSelectorContinue,
		"selector_start_id":        ExpectSelectorContinue,
		"selector_start_class":     ExpectSelectorContinue,
		"selector_start_universal": ExpectSelectorContinue,
		"selector_id":              ExpectSelectorContinue,
		"selector_class":           ExpectSelectorContinue,
		"selector_universal":       ExpectSelectorContinue,
		"declaration_set_start":    ExpectDeclaration,
		tokenDeclarationName:       ExpectDeclarationContent,
		"declaration_end":          ExpectDeclaration,
		tokenDeclarationSetEnd:     ExpectRootNested,
		"nested":                   ExpectSelectorContinue,
	}
}

// NewTCSSTokenizerState creates the standard TCSS tokenizer state (the state
// used by Tokenize).
func NewTCSSTokenizerState() *TCSSTokenizerState {
	return &TCSSTokenizerState{
		Expect:   ExpectRootScope,
		StateMap: TcssStateMap(),
	}
}

// Tokenize tokenizes code (Python's TCSSTokenizerState.__call__). On error the
// tokens produced so far are returned along with the error.
func (s *TCSSTokenizerState) Tokenize(code string, readFrom txcsstypes.CSSLocation) ([]Token, error) {
	stream := NewTCSSTokenStream(s, code, readFrom)
	var tokens []Token
	for {
		token, ok, err := stream.Next()
		if err != nil {
			return tokens, err
		}
		if !ok {
			break
		}
		tokens = append(tokens, token)
	}
	return tokens, nil
}

// DeclarationTokenizerState tokenizes declarations without a surrounding rule
// set (Python's DeclarationTokenizerState).
type DeclarationTokenizerState struct {
	TCSSTokenizerState
}

// NewDeclarationTokenizerState creates a DeclarationTokenizerState.
func NewDeclarationTokenizerState() *DeclarationTokenizerState {
	return &DeclarationTokenizerState{TCSSTokenizerState{
		Expect: ExpectDeclarationSolo,
		StateMap: map[string]*Expect{
			tokenDeclarationName: ExpectDeclarationContent,
			"declaration_end":    ExpectDeclarationSolo,
		},
	}}
}

// ValueTokenizerState tokenizes the value of a CSS variable (Python's
// ValueTokenizerState).
type ValueTokenizerState struct {
	TCSSTokenizerState
}

// NewValueTokenizerState creates a ValueTokenizerState.
func NewValueTokenizerState() *ValueTokenizerState {
	return &ValueTokenizerState{TCSSTokenizerState{
		Expect:   ExpectDeclarationContentSolo,
		StateMap: TcssStateMap(),
	}}
}

// StyleTokenizerState tokenizes inline visual styles (Python's
// StyleTokenizerState).
type StyleTokenizerState struct {
	TCSSTokenizerState
}

// NewStyleTokenizerState creates a StyleTokenizerState.
func NewStyleTokenizerState() *StyleTokenizerState {
	return &StyleTokenizerState{TCSSTokenizerState{
		Expect:   ExpectStyleToken,
		StateMap: TcssStateMap(),
	}}
}

// tcssTokenStream implements the TCSSTokenizerState loop lazily.
type tcssTokenStream struct {
	tokenizer *Tokenizer
	state     *TCSSTokenizerState
	expect    *Expect
	nestLevel int
	done      bool
}

func NewTCSSTokenStream(state *TCSSTokenizerState, code string, readFrom txcsstypes.CSSLocation) TokenStream {
	initial := state.Expect
	if initial == nil {
		initial = ExpectRootScope
	}
	return &tcssTokenStream{
		tokenizer: NewTokenizer(code, readFrom),
		state:     state,
		expect:    initial,
	}
}

func (s *tcssTokenStream) Next() (Token, bool, error) {
	if s.done {
		return Token{}, false, nil
	}
	for {
		token, err := s.tokenizer.GetToken(s.expect)
		if err != nil {
			return Token{}, false, err
		}
		name := token.Name
		switch name {
		case tokenCommentLine:
			continue
		case tokenCommentStart:
			if _, err := s.tokenizer.SkipTo(ExpectCommentEnd); err != nil {
				return Token{}, false, err
			}
			continue
		case "eof":
			s.done = true
			return Token{}, false, nil
		case "declaration_set_start":
			s.nestLevel++
		case tokenDeclarationSetEnd:
			s.nestLevel--
			if s.nestLevel != 0 {
				s.expect = ExpectDeclaration
			} else {
				s.expect = ExpectRootScope
			}
			return token, true, nil
		}
		if next, ok := s.state.StateMap[name]; ok {
			s.expect = next
		}
		return token, true, nil
	}
}

// ---------------------------------------------------------------------------
// Module level tokenize functions
// ---------------------------------------------------------------------------

var (
	DefaultTCSSState        = NewTCSSTokenizerState()
	DefaultDeclarationState = NewDeclarationTokenizerState()
	defaultValueState       = NewValueTokenizerState()
	defaultStyleState       = NewStyleTokenizerState()
)

// Tokenize tokenizes Textual CSS, returning its tokens
// (Python's tokenize).
func Tokenize(code string, readFrom txcsstypes.CSSLocation) ([]Token, error) {
	return DefaultTCSSState.Tokenize(code, readFrom)
}

// TokenizeDeclarations tokenizes a list of declarations, without a rule set
// (Python's tokenize_declarations).
func TokenizeDeclarations(code string, readFrom txcsstypes.CSSLocation) ([]Token, error) {
	return DefaultDeclarationState.Tokenize(code, readFrom)
}

// TokenizeValue tokenizes the value of a CSS variable (Python's
// tokenize_value).
func TokenizeValue(code string, readFrom txcsstypes.CSSLocation) ([]Token, error) {
	return defaultValueState.Tokenize(code, readFrom)
}

// TokenizeStyle tokenizes an inline visual style (Python's tokenize_style).
func TokenizeStyle(code string, readFrom txcsstypes.CSSLocation) ([]Token, error) {
	return defaultStyleState.Tokenize(code, readFrom)
}

// TokenizeValues tokenizes the values in a mapping of CSS variable names to
// strings (Python's tokenize_values).
//
// The returned mapping holds the tokens for each variable name. Keys are
// tokenized in sorted order so that an error is reported deterministically.
func TokenizeValues(values map[string]string) (map[string][]Token, error) {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	valueTokens := make(map[string][]Token, len(values))
	for _, name := range names {
		tokens, err := TokenizeValue(values[name], txcsstypes.CSSLocation{Path: "__name__", Variable: ""})
		if err != nil {
			return nil, err
		}
		valueTokens[name] = tokens
	}
	return valueTokens, nil
}

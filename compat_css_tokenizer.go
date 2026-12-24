package textual

// Compatibility facade for package csstokenizer.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

// CSSCloseBrace matches optional whitespace followed by a closing parenthesis.
const CSSCloseBrace = txcsstokenizer.CSSCloseBrace

// CSSColor matches any colour literal: hex, rgb(a) or hsl(a).
const CSSColor = txcsstokenizer.CSSColor

// CSSComma matches a comma surrounded by optional whitespace.
const CSSComma = txcsstokenizer.CSSComma

// CSSCommentLine matches a single line comment (a '#' followed by a space).
const CSSCommentLine = txcsstokenizer.CSSCommentLine

// CSSCommentStart matches the start of a block comment.
const CSSCommentStart = txcsstokenizer.CSSCommentStart

// CSSDecimal matches a decimal number.
const CSSDecimal = txcsstokenizer.CSSDecimal

// CSSDeclarationName matches the name of a TCSS declaration.
//
// Declaration of TCSS rules start with lowercase.
// The fact that a declaration starts with a lower case letter is relevant in
// the context of nested CSS to help determine whether xxx:yyy is a declaration
// + value or a selector + pseudo-class.
const CSSDeclarationName = txcsstokenizer.CSSDeclarationName

// CSSDeclarationValues are the named regular expressions permitted in variable
// and rule declarations, in the insertion order of Python's DECLARATION_VALUES
// dict (the order matters, it is the alternation order of the tokenizer).
var CSSDeclarationValues = txcsstokenizer.CSSDeclarationValues

// CSSDuration matches a duration, e.g. "250ms" or "1s".
const CSSDuration = txcsstokenizer.CSSDuration

// CSSHSLColor matches the hsl(...) and hsla(...) colour functions.
const CSSHSLColor = txcsstokenizer.CSSHSLColor

// CSSHexColor matches a 3, 4, 6 or 8 digit hexadecimal colour.
const CSSHexColor = txcsstokenizer.CSSHexColor

// CSSIdentifier matches a CSS identifier.
const CSSIdentifier = txcsstokenizer.CSSIdentifier

// CSSKeyValue matches a key=value token.
const CSSKeyValue = txcsstokenizer.CSSKeyValue

// CSSNumber matches a plain number.
const CSSNumber = txcsstokenizer.CSSNumber

// CSSOpenBrace matches an opening parenthesis followed by optional whitespace.
const CSSOpenBrace = txcsstokenizer.CSSOpenBrace

// CSSPercent matches a percentage scalar, e.g. "50%" or "-1.5%".
const CSSPercent = txcsstokenizer.CSSPercent

// CSSRGBColor matches the rgb(...) and rgba(...) colour functions.
const CSSRGBColor = txcsstokenizer.CSSRGBColor

// CSSScalar matches a number with a scalar unit.
const CSSScalar = txcsstokenizer.CSSScalar

// CSSSelectorTypeName matches a selector representing a Widget type name.
//
// Selectors representing Widget type names should start with upper case or '_'.
// The fact that a selector starts with an upper case letter or '_' is relevant
// in the context of nested CSS to help determine whether xxx:yyy is a
// declaration + value or a selector + pseudo-class.
const CSSSelectorTypeName = txcsstokenizer.CSSSelectorTypeName

// CSSString matches a double quoted string.
const CSSString = txcsstokenizer.CSSString

// CSSToken matches a bare token such as an identifier or colour name.
const CSSToken = txcsstokenizer.CSSToken

// CSSVariableRef matches a CSS variable reference, e.g. "$warning".
const CSSVariableRef = txcsstokenizer.CSSVariableRef

// DeclarationTokenizerState tokenizes declarations without a surrounding rule
// set (Python's DeclarationTokenizerState).
type DeclarationTokenizerState = txcsstokenizer.DeclarationTokenizerState

// Expect describes the format of the tokens that may be matched at a point in
// the input (Python's Expect).
type Expect = txcsstokenizer.Expect

// ExpectCommentEnd is the expectation inside a block comment.
var ExpectCommentEnd = txcsstokenizer.ExpectCommentEnd

// ExpectDeclaration is the expectation at the start of a rule declaration or
// nested selector, e.g. "text: red;" or ".child {".
var ExpectDeclaration = txcsstokenizer.ExpectDeclaration

// ExpectDeclarationContent is the expectation for the value(s)/content of a
// rule declaration, e.g. "text: red;".
var ExpectDeclarationContent = txcsstokenizer.ExpectDeclarationContent

// ExpectDeclarationContentSolo is like ExpectDeclarationContent but allows the
// end of the input.
var ExpectDeclarationContentSolo = txcsstokenizer.ExpectDeclarationContentSolo

// ExpectDeclarationSolo is the expectation for a single declaration (used when
// tokenizing declarations on their own).
var ExpectDeclarationSolo = txcsstokenizer.ExpectDeclarationSolo

// ExpectMatch is the result of a successful Expect.Match or Expect.Search.
type ExpectMatch = txcsstokenizer.ExpectMatch

// ExpectRootNested is the expectation for a selector or end of file inside a
// nested rule set (it additionally accepts declarations and the nesting
// operator).
var ExpectRootNested = txcsstokenizer.ExpectRootNested

// ExpectRootScope is the tokenizer's expectation at the root / highest level
// of scope in the CSS file: selectors, comments, variable definitions, etc.
var ExpectRootScope = txcsstokenizer.ExpectRootScope

// ExpectSelectorContinue is the expectation after a selector, e.g. after
// ".my-class" we may find pseudo-classes, other selectors, combinators, etc.
var ExpectSelectorContinue = txcsstokenizer.ExpectSelectorContinue

// ExpectToken is a named regular expression alternative of an Expect
// (the equivalent of one keyword argument of Python's Expect constructor).
type ExpectToken = txcsstokenizer.ExpectToken

// ExpectVariableNameContinue is the expectation after a variable declaration,
// i.e. the variable's value, e.g. "$warning-text: TOKENS;".
var ExpectVariableNameContinue = txcsstokenizer.ExpectVariableNameContinue

// FriendlyList generates a list of words as readable prose (Python's
// friendly_list).
//
// Words are sorted case-insensitively and formatted with Go's equivalent of
// Python's repr(), e.g. ["foo", "bar", "baz"] becomes "'bar', 'baz', or 'foo'".
// Empty words are omitted by default; joiner defaults to "or".
//
// As in Python, joiner is a keyword-style option; pass it positionally when a
// different joiner than "or" is required.
var FriendlyList = txcsstokenizer.FriendlyList

// FriendlyListWithOptions is FriendlyList with all of Python's keyword
// arguments exposed explicitly: joiner (default "or") and omitEmpty (default
// true).
var FriendlyListWithOptions = txcsstokenizer.FriendlyListWithOptions

// IsTokenError reports whether err is a CSS tokenisation error, either a
// *TokenError or an *UnresolvedVariableError (which subclasses TokenError in
// Python).
var IsTokenError = txcsstokenizer.IsTokenError

// NewDeclarationTokenizerState creates a DeclarationTokenizerState.
var NewDeclarationTokenizerState = txcsstokenizer.NewDeclarationTokenizerState

// NewExpect creates an Expect object for the given ordered token alternatives.
// The description is used in errors and is prefixed with "Expected ".
//
// Like Python's re.compile, this panics if one of the regular expressions is
// invalid.
var NewExpect = txcsstokenizer.NewExpect

// NewStyleTokenizerState creates a StyleTokenizerState.
var NewStyleTokenizerState = txcsstokenizer.NewStyleTokenizerState

// NewTCSSTokenizerState creates the standard TCSS tokenizer state (the state
// used by Tokenize).
var NewTCSSTokenizerState = txcsstokenizer.NewTCSSTokenizerState

// NewTokenError creates a TokenError. As in Python, when end is not supplied
// it defaults to start.
var NewTokenError = txcsstokenizer.NewTokenError

// NewTokenizer creates a Tokenizer for text. readFrom is the location the CSS
// was read from and defaults to the empty location.
var NewTokenizer = txcsstokenizer.NewTokenizer

// NewTokenizerState creates a TokenizerState with the given initial
// expectation (Python's TokenizerState.__init__). If initial is nil,
// ExpectRootScope is used.
var NewTokenizerState = txcsstokenizer.NewTokenizerState

// NewUnexpectedEnd creates an UnexpectedEnd error.
var NewUnexpectedEnd = txcsstokenizer.NewUnexpectedEnd

// NewValueTokenizerState creates a ValueTokenizerState.
var NewValueTokenizerState = txcsstokenizer.NewValueTokenizerState

// ReferencedBy describes where a substituted token was referenced from
// (Python's ReferencedBy NamedTuple). Location is 0-indexed.
type ReferencedBy = txcsstokenizer.ReferencedBy

// StyleTokenizerState tokenizes inline visual styles (Python's
// StyleTokenizerState).
type StyleTokenizerState = txcsstokenizer.StyleTokenizerState

// TCSSTokenizerState is the state machine for the Textual CSS tokenizer
// (Python's TCSSTokenizerState).
type TCSSTokenizerState = txcsstokenizer.TCSSTokenizerState

// Token is a token produced by the tokenizer (Python's Token NamedTuple).
type Token = txcsstokenizer.Token

// TokenError is raised when the CSS cannot be tokenized (syntax error)
// (Python's TokenError).
type TokenError = txcsstokenizer.TokenError

// Tokenize tokenizes Textual CSS, returning its tokens
// (Python's tokenize).
var Tokenize = txcsstokenizer.Tokenize

// TokenizeDeclarations tokenizes a list of declarations, without a rule set
// (Python's tokenize_declarations).
var TokenizeDeclarations = txcsstokenizer.TokenizeDeclarations

// TokenizeStyle tokenizes an inline visual style (Python's tokenize_style).
var TokenizeStyle = txcsstokenizer.TokenizeStyle

// TokenizeValue tokenizes the value of a CSS variable (Python's
// tokenize_value).
var TokenizeValue = txcsstokenizer.TokenizeValue

// TokenizeValues tokenizes the values in a mapping of CSS variable names to
// strings (Python's tokenize_values).
//
// The returned mapping holds the tokens for each variable name. Keys are
// tokenized in sorted order so that an error is reported deterministically.
var TokenizeValues = txcsstokenizer.TokenizeValues

// Tokenizer tokenizes Textual CSS (Python's Tokenizer).
type Tokenizer = txcsstokenizer.Tokenizer

// TokenizerState is a generic tokenizer state machine (Python's
// TokenizerState). Subclasses (or callers configuring a TokenizerState
// directly) provide the initial expectation and the state transition tables.
type TokenizerState = txcsstokenizer.TokenizerState

// UnexpectedEnd indicates that the text being tokenized ended prematurely
// (Python's UnexpectedEnd, a subclass of TokenError).
type UnexpectedEnd = txcsstokenizer.UnexpectedEnd

// ValueTokenizerState tokenizes the value of a CSS variable (Python's
// ValueTokenizerState).
type ValueTokenizerState = txcsstokenizer.ValueTokenizerState

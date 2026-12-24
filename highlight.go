package textual

import (
	"strings"
	"unicode"
	"unicode/utf8"

	txselection "github.com/chhongzh/go-textualize/selection"
)

// highlight.go is a faithful Go port of textual/highlight.py.
//
// Python's highlight module uses Pygments to tokenize source code. This port
// has no third-party dependency: it defines the same HighlightTheme style
// tables, GuessLanguage logic and Highlight function, backed by a small
// built-in lexer registry covering common languages (Python, JSON, XML/HTML,
// CSS/SCSS, JavaScript, Go, ...). Unknown languages fall back to plain text,
// like Python's fallback to Pygments' "text" lexer.

// Shared highlight theme style tokens and lexer keyword strings.
const (
	highlightStyleBold         = "bold"
	highlightStyleItalic       = "italic"
	highlightStyleANSIRed      = "ansi_red"
	highlightStyleANSIBlue     = "ansi_blue"
	highlightStyleANSICyan     = "ansi_cyan"
	highlightStyleANSIDefault  = "ansi_default"
	highlightLexerText         = "text"
	highlightLexerDefault      = "default"
	highlightKeywordTrue       = "true"
	highlightKeywordFalseUpper = "False"
	highlightKeywordFalse      = "false"
	highlightKeywordClass      = "class"
	highlightKeywordElse       = "else"
	highlightKeywordImport     = "import"
	highlightKeywordReturn     = "return"
	highlightKeywordWhile      = "while"
	highlightKeywordASCII      = "ascii"
	highlightKeywordFloat      = "float"
	highlightKeywordType       = "type"
	highlightKeywordLeft       = "left"
	highlightKeywordCase       = "case"
	highlightKeywordDelete     = "delete"
	highlightKeywordFunction   = "function"
	highlightKeywordSelect     = "select"
	highlightKeywordString     = "string"
	highlightKeywordTable      = "table"
	highlightKeywordDouble     = "double"
	highlightCSSBorder         = "border"
)

// TokenType identifies a Pygments-style token type, e.g. "Keyword.Namespace".
//
// Python's TokenType is a tuple of token names (Pygments' _TokenType, with the
// leading "Token" root omitted). The empty TokenType is the root token, whose
// parent is none.
type TokenType string

// Token types used by the highlight themes.
const (
	HighlightTokenText                  TokenType = "Text"
	HighlightTokenTextWhitespace        TokenType = "Text.Whitespace"
	HighlightTokenError                 TokenType = "Error"
	HighlightTokenComment               TokenType = "Comment"
	HighlightTokenCommentSingle         TokenType = "Comment.Single"
	HighlightTokenCommentMultiline      TokenType = "Comment.Multiline"
	HighlightTokenKeyword               TokenType = "Keyword"
	HighlightTokenKeywordConstant       TokenType = "Keyword.Constant"
	HighlightTokenKeywordNamespace      TokenType = "Keyword.Namespace" //nolint:gosec // Pygments token type name, not a credential
	HighlightTokenKeywordType           TokenType = "Keyword.Type"
	HighlightTokenLiteralNumber         TokenType = "Literal.Number"
	HighlightTokenLiteralNumberInteger  TokenType = "Literal.Number.Integer"
	HighlightTokenLiteralNumberFloat    TokenType = "Literal.Number.Float"
	HighlightTokenLiteralString         TokenType = "Literal.String"
	HighlightTokenLiteralStringBacktick TokenType = "Literal.String.Backtick"
	HighlightTokenLiteralStringDoc      TokenType = "Literal.String.Doc"
	HighlightTokenLiteralStringDouble   TokenType = "Literal.String.Double"
	HighlightTokenLiteralStringSingle   TokenType = "Literal.String.Single"
	HighlightTokenLiteralStringEscape   TokenType = "Literal.String.Escape"
	HighlightTokenName                  TokenType = "Name"
	HighlightTokenNameAttribute         TokenType = "Name.Attribute"
	HighlightTokenNameBuiltin           TokenType = "Name.Builtin"
	HighlightTokenNameBuiltinPseudo     TokenType = "Name.Builtin.Pseudo" //nolint:gosec // Pygments token type name, not a credential
	HighlightTokenNameClass             TokenType = "Name.Class"
	HighlightTokenNameConstant          TokenType = "Name.Constant"
	HighlightTokenNameDecorator         TokenType = "Name.Decorator"
	HighlightTokenNameFunction          TokenType = "Name.Function"
	HighlightTokenNameFunctionMagic     TokenType = "Name.Function.Magic"
	HighlightTokenNameNamespace         TokenType = "Name.Namespace"
	HighlightTokenNameTag               TokenType = "Name.Tag"
	HighlightTokenNameVariable          TokenType = "Name.Variable"
	HighlightTokenOperator              TokenType = "Operator"
	HighlightTokenOperatorWord          TokenType = "Operator.Word"
	HighlightTokenPunctuation           TokenType = "Punctuation"
	HighlightTokenGenericStrong         TokenType = "Generic.Strong"
	HighlightTokenGenericEmph           TokenType = "Generic.Emph" //nolint:gosec // Pygments token type name, not a credential
	HighlightTokenGenericError          TokenType = "Generic.Error"
	HighlightTokenGenericHeading        TokenType = "Generic.Heading"
	HighlightTokenGenericSubheading     TokenType = "Generic.Subheading"
	HighlightTokenWhitespace            TokenType = "Whitespace"
)

// Parent returns the parent token type of t and whether it has one.
//
// The root token (the empty TokenType, Pygments' Token) has no parent, just
// like Pygments' Token.parent is None.
func (t TokenType) Parent() (TokenType, bool) {
	if t == "" {
		return "", false
	}
	text := string(t)
	index := strings.LastIndexByte(text, '.')
	if index < 0 {
		return "", true
	}
	return TokenType(text[:index]), true
}

// HighlightTheme contains the style definitions used with the Highlight
// function (Python's HighlightTheme).
type HighlightTheme struct {
	// Styles maps token types to style definitions.
	Styles map[TokenType]string
}

// StyleFor returns the style definition for tokenType, walking up the token
// hierarchy like Python's highlight loop. The bool is false when no non-empty
// style applies.
func (t *HighlightTheme) StyleFor(tokenType TokenType) (string, bool) {
	if t == nil {
		return "", false
	}
	for {
		if style, ok := t.Styles[tokenType]; ok && style != "" {
			return style, true
		}
		parent, ok := tokenType.Parent()
		if !ok {
			return "", false
		}
		tokenType = parent
	}
}

// DefaultHighlightTheme is the default highlight theme (Python's
// HighlightTheme.STYLES).
var DefaultHighlightTheme = &HighlightTheme{Styles: map[TokenType]string{ //nolint:gosec // style table, not credentials
	HighlightTokenComment:               "$text 60%",
	HighlightTokenError:                 "$text-error on $error-muted",
	HighlightTokenGenericStrong:         highlightStyleBold,
	HighlightTokenGenericEmph:           highlightStyleItalic,
	HighlightTokenGenericError:          "$text-error on $error-muted",
	HighlightTokenGenericHeading:        "$text-primary underline",
	HighlightTokenGenericSubheading:     "$text-primary",
	HighlightTokenKeyword:               "$text-accent",
	HighlightTokenKeywordConstant:       "bold $text-success 80%",
	HighlightTokenKeywordNamespace:      "$text-error",
	HighlightTokenKeywordType:           highlightStyleBold,
	HighlightTokenLiteralNumber:         "$text-warning",
	HighlightTokenLiteralStringBacktick: "$text 60%",
	HighlightTokenLiteralString:         "$text-success",
	HighlightTokenLiteralStringDoc:      "$text-success 80% italic",
	HighlightTokenLiteralStringDouble:   "$text-success 90%",
	HighlightTokenName:                  "$text-primary",
	HighlightTokenNameAttribute:         "$text-warning",
	HighlightTokenNameBuiltin:           "$text-accent",
	HighlightTokenNameBuiltinPseudo:     highlightStyleItalic,
	HighlightTokenNameClass:             "$text-warning bold",
	HighlightTokenNameConstant:          "$text-error",
	HighlightTokenNameDecorator:         "$text-primary bold",
	HighlightTokenNameFunction:          "$text-warning underline",
	HighlightTokenNameFunctionMagic:     "$text-warning underline",
	HighlightTokenNameTag:               "$text-primary bold",
	HighlightTokenNameVariable:          "$text-secondary",
	HighlightTokenOperator:              highlightStyleBold,
	HighlightTokenOperatorWord:          "bold $text-error",
	HighlightTokenWhitespace:            "",
}}

// ANSIDarkHighlightTheme is the ANSI dark highlight theme (Python's
// ANSIDarkHighlightTheme.STYLES).
var ANSIDarkHighlightTheme = &HighlightTheme{Styles: map[TokenType]string{ //nolint:gosec // style table, not credentials
	HighlightTokenComment:               "dim italic",
	HighlightTokenError:                 highlightStyleANSIRed,
	HighlightTokenGenericStrong:         highlightStyleBold,
	HighlightTokenGenericEmph:           highlightStyleItalic,
	HighlightTokenGenericError:          highlightStyleANSIRed,
	HighlightTokenGenericHeading:        "ansi_blue underline",
	HighlightTokenGenericSubheading:     highlightStyleANSIBlue,
	HighlightTokenKeyword:               "bold ansi_magenta",
	HighlightTokenKeywordConstant:       highlightStyleANSICyan,
	HighlightTokenKeywordNamespace:      "ansi_magenta",
	HighlightTokenKeywordType:           highlightStyleANSICyan,
	HighlightTokenLiteralNumber:         "ansi_yellow",
	HighlightTokenLiteralStringBacktick: "ansi_bright_black",
	HighlightTokenLiteralString:         "ansi_greenb",
	HighlightTokenLiteralStringDoc:      "ansi_green italic",
	HighlightTokenLiteralStringDouble:   "ansi_green",
	HighlightTokenName:                  highlightStyleANSIDefault,
	HighlightTokenNameAttribute:         "ansi_yelllow",
	HighlightTokenNameBuiltin:           highlightStyleANSICyan,
	HighlightTokenNameBuiltinPseudo:     highlightStyleItalic,
	HighlightTokenNameClass:             "ansi_yellow",
	HighlightTokenNameConstant:          highlightStyleANSIRed,
	HighlightTokenNameDecorator:         "ansi_blue bold",
	HighlightTokenNameFunction:          highlightStyleANSIBlue,
	HighlightTokenNameFunctionMagic:     "ansi_blow",
	HighlightTokenNameTag:               "ansi_blue bold",
	HighlightTokenNameVariable:          highlightStyleANSIDefault,
	HighlightTokenOperator:              highlightStyleANSIDefault,
	HighlightTokenOperatorWord:          "ansi_magenta",
	HighlightTokenWhitespace:            "",
}}

// ANSILightHighlightTheme is the ANSI light highlight theme (Python's
// ANSILightHighlightTheme.STYLES).
var ANSILightHighlightTheme = &HighlightTheme{Styles: map[TokenType]string{ //nolint:gosec // style table, not credentials
	HighlightTokenComment:               "dim italic",
	HighlightTokenError:                 "ans_red",
	HighlightTokenGenericStrong:         highlightStyleBold,
	HighlightTokenGenericEmph:           highlightStyleItalic,
	HighlightTokenGenericError:          highlightStyleANSIRed,
	HighlightTokenGenericHeading:        "ansi_blue underline",
	HighlightTokenGenericSubheading:     highlightStyleANSIBlue,
	HighlightTokenKeyword:               "bold ansi_magenta",
	HighlightTokenKeywordConstant:       highlightStyleANSICyan,
	HighlightTokenKeywordNamespace:      "ansi_magenta",
	HighlightTokenKeywordType:           highlightStyleANSICyan,
	HighlightTokenLiteralNumber:         "bold ansi_blue",
	HighlightTokenLiteralStringBacktick: "ansi_bright_black",
	HighlightTokenLiteralString:         "ansi_greenb",
	HighlightTokenLiteralStringDoc:      "ansi_green italic",
	HighlightTokenLiteralStringDouble:   "ansi_green",
	HighlightTokenName:                  highlightStyleANSIDefault,
	HighlightTokenNameAttribute:         "ansi_yelllow",
	HighlightTokenNameBuiltin:           highlightStyleANSICyan,
	HighlightTokenNameBuiltinPseudo:     highlightStyleItalic,
	HighlightTokenNameClass:             "bold ansi_blue",
	HighlightTokenNameConstant:          highlightStyleANSIRed,
	HighlightTokenNameDecorator:         "ansi_blue bold",
	HighlightTokenNameFunction:          highlightStyleANSIBlue,
	HighlightTokenNameFunctionMagic:     "ansi_blow",
	HighlightTokenNameTag:               "ansi_blue bold",
	HighlightTokenNameVariable:          highlightStyleANSIDefault,
	HighlightTokenOperator:              highlightStyleANSIDefault,
	HighlightTokenOperatorWord:          "ansi_magenta",
	HighlightTokenWhitespace:            "",
}}

// ---------------------------------------------------------------------------
// Lexers
// ---------------------------------------------------------------------------

// highlightToken is a token produced by a highlight lexer.
type highlightToken struct {
	tokenType TokenType
	value     string
}

// highlightLexer describes a lexer in the built-in registry.
type highlightLexer struct {
	name       string
	aliases    []string
	extensions []string
	tokenize   func(code string) []highlightToken
}

var (
	highlightLexers      []*highlightLexer
	highlightLexerByName = map[string]*highlightLexer{}
	highlightLexerByExt  = map[string]*highlightLexer{}
)

func registerHighlightLexer(lexer *highlightLexer) {
	highlightLexers = append(highlightLexers, lexer)
	for _, alias := range lexer.aliases {
		highlightLexerByName[strings.ToLower(alias)] = lexer
	}
	for _, extension := range lexer.extensions {
		highlightLexerByExt[strings.ToLower(extension)] = lexer
	}
}

func init() {
	registerHighlightLexer(&highlightLexer{
		name:       "Text only",
		aliases:    []string{highlightLexerText, "txt"},
		extensions: []string{".txt"},
		tokenize: func(code string) []highlightToken {
			if code == "" {
				return nil
			}
			return []highlightToken{{HighlightTokenText, code}}
		},
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Python",
		aliases:    []string{"python", "py", "python3", "py3", "pyi"},
		extensions: []string{".py", ".pyw", ".pyi", ".py3"},
		tokenize:   tokenizePython,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "JSON",
		aliases:    []string{"json", "json-object"},
		extensions: []string{".json"},
		tokenize:   tokenizeJSON,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "XML",
		aliases:    []string{"xml"},
		extensions: []string{".xml", ".xsl", ".rss", ".xsd", ".wsdl", ".xslt", ".svg"},
		tokenize:   tokenizeMarkupLang,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "HTML",
		aliases:    []string{"html"},
		extensions: []string{".html", ".htm", ".xhtml"},
		tokenize:   tokenizeMarkupLang,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "SCSS",
		aliases:    []string{"scss"},
		extensions: []string{".scss"},
		tokenize:   tokenizeCSS,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "CSS",
		aliases:    []string{"css"},
		extensions: []string{".css"},
		tokenize:   tokenizeCSS,
	})
	jsLexer := &highlightLexer{
		name:       "JavaScript",
		aliases:    []string{"javascript", "js"},
		extensions: []string{".js", ".mjs", ".cjs", ".jsx"},
		tokenize:   tokenizeJavaScript,
	}
	registerHighlightLexer(jsLexer)
	registerHighlightLexer(&highlightLexer{
		name:       "TypeScript",
		aliases:    []string{"typescript", "ts"},
		extensions: []string{".ts", ".tsx"},
		tokenize:   tokenizeJavaScript,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Go",
		aliases:    []string{"go", "golang"},
		extensions: []string{".go"},
		tokenize:   tokenizeGo,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Bash",
		aliases:    []string{"bash", "sh", "ksh", "zsh", "shell"},
		extensions: []string{".sh", ".bash", ".zsh"},
		tokenize:   tokenizeShell,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Ruby",
		aliases:    []string{"ruby", "rb"},
		extensions: []string{".rb"},
		tokenize:   tokenizeRuby,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "YAML",
		aliases:    []string{"yaml", "yml"},
		extensions: []string{".yaml", ".yml"},
		tokenize:   tokenizeTextLines,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "TOML",
		aliases:    []string{"toml"},
		extensions: []string{".toml"},
		tokenize:   tokenizeTextLines,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Markdown",
		aliases:    []string{"markdown", "md", "mkd"},
		extensions: []string{".md", ".markdown", ".mkd"},
		tokenize:   tokenizeMarkdown,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "SQL",
		aliases:    []string{"sql"},
		extensions: []string{".sql"},
		tokenize:   tokenizeSQL,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "C",
		aliases:    []string{"c"},
		extensions: []string{".c", ".h"},
		tokenize:   tokenizeCLike,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "C++",
		aliases:    []string{"cpp", "c++"},
		extensions: []string{".cpp", ".cc", ".cxx", ".hpp", ".hxx"},
		tokenize:   tokenizeCLike,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Java",
		aliases:    []string{"java"},
		extensions: []string{".java"},
		tokenize:   tokenizeCLike,
	})
	registerHighlightLexer(&highlightLexer{
		name:       "Rust",
		aliases:    []string{"rust", "rs"},
		extensions: []string{".rs"},
		tokenize:   tokenizeCLike,
	})
}

func highlightGetLexerByName(name string) *highlightLexer {
	return highlightLexerByName[strings.ToLower(strings.TrimSpace(name))]
}

// pythonSplitext mirrors Python's os.path.splitext.
func pythonSplitext(path string) (string, string) { //nolint:unparam // keeps os.path.splitext's (root, ext) signature
	separatorIndex := strings.LastIndexAny(path, `/\`)
	baseStart := separatorIndex + 1
	base := path[baseStart:]
	dotIndex := strings.LastIndexByte(base, '.')
	if dotIndex <= 0 {
		return path, ""
	}
	return path[:baseStart+dotIndex], base[dotIndex:]
}

// highlightShebangLanguage guesses a language from a "#!" line.
func highlightShebangLanguage(code string) string {
	line, _, _ := strings.Cut(code, "\n")
	line = strings.TrimRight(line, "\r")
	if !strings.HasPrefix(line, "#!") {
		return ""
	}
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "python"):
		return "python"
	case strings.Contains(lower, "node"):
		return "javascript"
	case strings.Contains(lower, "ruby"):
		return "ruby"
	case strings.Contains(lower, "perl"):
		return "perl"
	case strings.Contains(lower, "bash"), strings.Contains(lower, "sh "), strings.HasSuffix(lower, "/sh"), strings.Contains(lower, "zsh"):
		return "bash"
	}
	return ""
}

// highlightGuessLexerFromCode implements a small heuristic equivalent of
// Pygments' guess_lexer.
func highlightGuessLexerFromCode(code string) *highlightLexer {
	if language := highlightShebangLanguage(code); language != "" {
		if lexer := highlightGetLexerByName(language); lexer != nil {
			return lexer
		}
	}
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		if strings.Contains(trimmed, `"`) {
			return highlightGetLexerByName("json")
		}
	}
	if strings.HasPrefix(trimmed, "<") {
		if strings.HasPrefix(strings.ToLower(trimmed), "<!doctype html") || strings.Contains(strings.ToLower(trimmed), "<html") {
			return highlightGetLexerByName("html")
		}
		return highlightGetLexerByName("xml")
	}
	if strings.Contains(code, "package main") || strings.Contains(code, "func ") {
		return highlightGetLexerByName("go")
	}
	if strings.Contains(code, "def ") || strings.Contains(code, "import ") || strings.Contains(code, "class ") {
		return highlightGetLexerByName("python")
	}
	if strings.Contains(code, "function ") || strings.Contains(code, "const ") || strings.Contains(code, "=>") {
		return highlightGetLexerByName("javascript")
	}
	return nil
}

// GuessLanguage guesses the language based on the code and path. The result
// may be used in the Highlight function (Python's highlight.guess_language).
//
// path is optional (Python's path=None); an empty path is treated as None.
func GuessLanguage(code string, path ...string) string {
	filePath := ""
	if len(path) > 0 {
		filePath = path[0]
	}
	if filePath != "" {
		if _, extension := pythonSplitext(filePath); extension == ".tcss" {
			// A special case for TCSS files which aren't known outside Textual.
			return "scss"
		}
	}

	var lexer *highlightLexer
	lexerName := highlightLexerDefault
	if code != "" {
		if filePath != "" {
			if _, extension := pythonSplitext(filePath); extension != "" {
				lexer = highlightLexerByExt[strings.ToLower(extension)]
			}
		}
		if lexer == nil {
			lexer = highlightGuessLexerFromCode(code)
		}
	}
	if lexer == nil && filePath != "" {
		if _, extension := pythonSplitext(filePath); extension != "" {
			name := strings.ToLower(strings.TrimLeft(extension, "."))
			lexer = highlightGetLexerByName(name)
		}
	}
	if lexer != nil {
		if len(lexer.aliases) > 0 {
			lexerName = lexer.aliases[0]
		} else {
			lexerName = lexer.name
		}
	}
	return lexerName
}

// HighlightOptions holds the options of Highlight.
type HighlightOptions struct {
	// Language is the language to highlight ("" to guess).
	Language string
	// Path is an optional path used to guess the language.
	Path string
	// Theme is the highlight theme (nil uses DefaultHighlightTheme).
	Theme *HighlightTheme
	// TabSize is the number of spaces in a tab (default 8).
	TabSize int
}

// HighlightOption configures Highlight.
type HighlightOption func(*HighlightOptions)

// WithHighlightLanguage sets the language to highlight.
func WithHighlightLanguage(language string) HighlightOption {
	return func(options *HighlightOptions) { options.Language = language }
}

// WithHighlightPath sets the path used to guess the language.
func WithHighlightPath(path string) HighlightOption {
	return func(options *HighlightOptions) { options.Path = path }
}

// WithHighlightTheme sets the highlight theme.
func WithHighlightTheme(theme *HighlightTheme) HighlightOption {
	return func(options *HighlightOptions) { options.Theme = theme }
}

// WithHighlightTabSize sets the number of spaces in a tab.
func WithHighlightTabSize(tabSize int) HighlightOption {
	return func(options *HighlightOptions) { options.TabSize = tabSize }
}

// Highlight applies syntax highlighting to a string (Python's
// highlight.highlight).
//
// It returns a Content instance which may be used in a widget.
func Highlight(code string, options ...HighlightOption) *Content {
	config := HighlightOptions{
		Theme:   DefaultHighlightTheme,
		TabSize: 8,
	}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	language := config.Language
	if language == "" {
		language = GuessLanguage(code, config.Path)
	}
	theme := config.Theme
	if theme == nil {
		theme = DefaultHighlightTheme
	}

	// Python: code = "\n".join(code.splitlines())
	code = strings.Join(txselection.SelectionSplitLines(code), "\n")

	lexer := highlightGetLexerByName(language)
	if lexer == nil {
		lexer = highlightGetLexerByName(highlightLexerText)
	}

	lexerCode := code
	if !strings.HasSuffix(lexerCode, "\n") {
		lexerCode += "\n"
	}
	tokens := lexer.tokenize(lexerCode)

	tokenStart := 0
	spans := make([]Span, 0)
	for _, token := range tokens {
		tokenEnd := tokenStart + utf8.RuneCountInString(token.value)
		if style, ok := theme.StyleFor(token.tokenType); ok {
			spans = append(spans, Span{Start: tokenStart, End: tokenEnd, Style: style})
		}
		tokenStart = tokenEnd
	}
	content := NewContent(code, WithContentSpans(spans...))
	return content.StylizeBefore("$text")
}

// ---------------------------------------------------------------------------
// Lexer helpers
// ---------------------------------------------------------------------------

type highlightRuneScanner struct {
	runes []rune
	index int
}

func newHighlightScanner(code string) *highlightRuneScanner {
	return &highlightRuneScanner{runes: []rune(code)}
}

func (s *highlightRuneScanner) eof() bool { return s.index >= len(s.runes) }

func (s *highlightRuneScanner) peek() rune {
	if s.index >= len(s.runes) {
		return 0
	}
	return s.runes[s.index]
}

func (s *highlightRuneScanner) peekAt(offset int) rune {
	index := s.index + offset
	if index < 0 || index >= len(s.runes) {
		return 0
	}
	return s.runes[index]
}

func (s *highlightRuneScanner) hasPrefix(prefix string) bool {
	prefixRunes := []rune(prefix)
	if s.index+len(prefixRunes) > len(s.runes) {
		return false
	}
	for i, r := range prefixRunes {
		if s.runes[s.index+i] != r {
			return false
		}
	}
	return true
}

func (s *highlightRuneScanner) take(count int) string {
	if count <= 0 {
		return ""
	}
	end := s.index + count
	if end > len(s.runes) {
		end = len(s.runes)
	}
	value := string(s.runes[s.index:end])
	s.index = end
	return value
}

func (s *highlightRuneScanner) takeWhile(predicate func(rune) bool) string {
	start := s.index
	for s.index < len(s.runes) && predicate(s.runes[s.index]) {
		s.index++
	}
	return string(s.runes[start:s.index])
}

func highlightIsWordStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func highlightIsWordChar(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func highlightIsDigit(r rune) bool { return r >= '0' && r <= '9' }

func highlightIsWhitespace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v'
}

func highlightScanString(scanner *highlightRuneScanner, quote rune) string {
	start := scanner.index
	scanner.take(1)
	for !scanner.eof() {
		r := scanner.peek()
		if r == '\\' {
			scanner.take(2)
			continue
		}
		scanner.take(1)
		if r == quote {
			break
		}
		if r == '\n' {
			break
		}
	}
	return string(scanner.runes[start:scanner.index])
}

func highlightScanNumber(scanner *highlightRuneScanner) string {
	start := scanner.index
	scanner.takeWhile(func(r rune) bool {
		return highlightIsDigit(r) || r == '.' || r == '_' || r == 'x' || r == 'X' ||
			(r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') || r == 'o' || r == 'O' ||
			r == 'b' || r == 'B' || r == 'e' || r == 'E'
	})
	// Consume an exponent sign, e.g. 1e+5.
	if scanner.index > start {
		last := scanner.runes[scanner.index-1]
		if last == 'e' || last == 'E' {
			if next := scanner.peek(); next == '+' || next == '-' {
				scanner.take(1)
				scanner.takeWhile(highlightIsDigit)
			}
		}
	}
	return string(scanner.runes[start:scanner.index])
}

// tokenizeTextLines emits each line as a Text token.
func tokenizeTextLines(code string) []highlightToken {
	if code == "" {
		return nil
	}
	return []highlightToken{{HighlightTokenText, code}}
}

var highlightPythonKeywords = map[string]TokenType{
	highlightKeywordFalseUpper: HighlightTokenKeywordConstant, "None": HighlightTokenKeywordConstant, "True": HighlightTokenKeywordConstant,
	"and": HighlightTokenOperatorWord, "as": HighlightTokenKeyword, "assert": HighlightTokenKeyword, "async": HighlightTokenKeyword,
	"await": HighlightTokenKeyword, "break": HighlightTokenKeyword, highlightKeywordClass: HighlightTokenKeyword, "continue": HighlightTokenKeyword,
	"def": HighlightTokenKeyword, "del": HighlightTokenKeyword, "elif": HighlightTokenKeyword, highlightKeywordElse: HighlightTokenKeyword,
	"except": HighlightTokenKeyword, "finally": HighlightTokenKeyword, "for": HighlightTokenKeyword, "from": HighlightTokenKeyword,
	"global": HighlightTokenKeyword, "if": HighlightTokenKeyword, highlightKeywordImport: HighlightTokenKeywordNamespace,
	"in": HighlightTokenOperatorWord, "is": HighlightTokenOperatorWord, "lambda": HighlightTokenKeyword,
	"nonlocal": HighlightTokenKeyword, "not": HighlightTokenOperatorWord, "or": HighlightTokenOperatorWord,
	"pass": HighlightTokenKeyword, "raise": HighlightTokenKeyword, highlightKeywordReturn: HighlightTokenKeyword, "try": HighlightTokenKeyword,
	highlightKeywordWhile: HighlightTokenKeyword, "with": HighlightTokenKeyword, "yield": HighlightTokenKeyword,
}

var highlightPythonBuiltins = map[string]struct{}{
	"abs": {}, "all": {}, "any": {}, highlightKeywordASCII: {}, "bin": {}, "bool": {}, "bytearray": {},
	"bytes": {}, "callable": {}, "chr": {}, "classmethod": {}, "compile": {}, "complex": {},
	"delattr": {}, "dict": {}, "dir": {}, "divmod": {}, "enumerate": {}, "eval": {},
	"exec": {}, "filter": {}, highlightKeywordFloat: {}, "format": {}, "frozenset": {}, "getattr": {},
	"globals": {}, "hasattr": {}, "hash": {}, "help": {}, "hex": {}, "id": {}, "input": {},
	"int": {}, "isinstance": {}, "issubclass": {}, "iter": {}, "len": {}, "list": {},
	"locals": {}, "map": {}, "max": {}, "memoryview": {}, "min": {}, "next": {}, "object": {},
	"oct": {}, "open": {}, "ord": {}, "pow": {}, "print": {}, "property": {}, "range": {},
	"repr": {}, "reversed": {}, "round": {}, "set": {}, "setattr": {}, "slice": {},
	"sorted": {}, "staticmethod": {}, "str": {}, "sum": {}, "super": {}, "tuple": {},
	highlightKeywordType: {}, "vars": {}, "zip": {}, "__import__": {},
}

// highlightScanLineComment consumes and returns the rest of the current line.
func highlightScanLineComment(scanner *highlightRuneScanner) string {
	start := scanner.index
	for !scanner.eof() && scanner.peek() != '\n' {
		scanner.take(1)
	}
	return string(scanner.runes[start:scanner.index])
}

// highlightScanTripleString consumes a triple-quoted string.
func highlightScanTripleString(scanner *highlightRuneScanner, quote rune) string {
	triple := string([]rune{quote, quote, quote})
	start := scanner.index
	scanner.take(3)
	for !scanner.eof() {
		if scanner.peek() == '\\' {
			scanner.take(2)
			continue
		}
		if scanner.hasPrefix(triple) {
			scanner.take(3)
			break
		}
		scanner.take(1)
	}
	return string(scanner.runes[start:scanner.index])
}

// highlightScanPythonString scans a single- or triple-quoted Python string.
func highlightScanPythonString(scanner *highlightRuneScanner) (TokenType, string) {
	r := scanner.peek()
	if scanner.hasPrefix(string([]rune{r, r, r})) {
		return HighlightTokenLiteralStringDoc, highlightScanTripleString(scanner, r)
	}
	if r == '"' {
		return HighlightTokenLiteralStringDouble, highlightScanString(scanner, r)
	}
	return HighlightTokenLiteralStringSingle, highlightScanString(scanner, r)
}

// pythonPendingName returns the token type to apply to the name following a
// Python keyword (e.g. `def name`, `class Name`, `import module`).
func pythonPendingName(word string) TokenType {
	switch word {
	case "def":
		return HighlightTokenNameFunction
	case highlightKeywordClass:
		return HighlightTokenNameClass
	case highlightKeywordImport, "from":
		return HighlightTokenNameNamespace
	default:
		return ""
	}
}

// tokenizePythonWord classifies a Python word and returns its token type plus
// the pending name token state for the next word.
func tokenizePythonWord(word string, pendingName TokenType) (TokenType, TokenType) {
	if tokenType, ok := highlightPythonKeywords[word]; ok {
		return tokenType, pythonPendingName(word)
	}
	if pendingName != "" {
		return pendingName, ""
	}
	if _, ok := highlightPythonBuiltins[word]; ok {
		return HighlightTokenNameBuiltin, pendingName
	}
	if word == "self" || word == "cls" {
		return HighlightTokenNameBuiltinPseudo, pendingName
	}
	return HighlightTokenName, pendingName
}

func tokenizePython(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0, len(scanner.runes)/2+1)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	pendingName := TokenType("")
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case r == '#':
			emit(HighlightTokenCommentSingle, highlightScanLineComment(scanner))
		case r == '"' || r == '\'':
			tokenType, value := highlightScanPythonString(scanner)
			emit(tokenType, value)
			pendingName = ""
		case r == '@' && highlightIsWordStart(scanner.peekAt(1)):
			scanner.take(1)
			name := scanner.takeWhile(func(r rune) bool { return highlightIsWordChar(r) || r == '.' })
			emit(HighlightTokenNameDecorator, "@"+name)
			pendingName = ""
		case highlightIsDigit(r) || (r == '.' && highlightIsDigit(scanner.peekAt(1))):
			emit(HighlightTokenLiteralNumberInteger, highlightScanNumber(scanner))
			pendingName = ""
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			tokenType, nextPending := tokenizePythonWord(word, pendingName)
			emit(tokenType, word)
			pendingName = nextPending
		case strings.ContainsRune("+-*/%=<>!&|^~", r):
			start := scanner.index
			scanner.takeWhile(func(r rune) bool { return strings.ContainsRune("+-*/%=<>!&|^~", r) })
			emit(HighlightTokenOperator, string(scanner.runes[start:scanner.index]))
			pendingName = ""
		case strings.ContainsRune("()[]{},.;:", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
			pendingName = ""
		default:
			emit(HighlightTokenError, scanner.take(1))
			pendingName = ""
		}
	}
	return tokens
}

func tokenizeJSON(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case r == '"':
			value := highlightScanString(scanner, r)
			// A string followed by a colon is an object key (Pygments
			// tokenizes JSON keys as Name.Tag).
			lookahead := scanner.index
			for lookahead < len(scanner.runes) && highlightIsWhitespace(scanner.runes[lookahead]) {
				lookahead++
			}
			if lookahead < len(scanner.runes) && scanner.runes[lookahead] == ':' {
				emit(HighlightTokenNameTag, value)
			} else {
				emit(HighlightTokenLiteralStringDouble, value)
			}
		case highlightIsDigit(r) || r == '-':
			start := scanner.index
			scanner.takeWhile(func(r rune) bool {
				return highlightIsDigit(r) || r == '-' || r == '+' || r == '.' || r == 'e' || r == 'E'
			})
			emit(HighlightTokenLiteralNumberInteger, string(scanner.runes[start:scanner.index]))
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			switch word {
			case highlightKeywordTrue, highlightKeywordFalse, "null":
				emit(HighlightTokenKeywordConstant, word)
			default:
				emit(HighlightTokenError, word)
			}
		case strings.ContainsRune("{}[],:", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenError, scanner.take(1))
		}
	}
	return tokens
}

// tokenizeMarkupTag scans a single XML/HTML tag starting at '<'.
func tokenizeMarkupTag(scanner *highlightRuneScanner) []highlightToken {
	tokens := make([]highlightToken, 0, 8)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	closing := scanner.hasPrefix("</")
	emit(HighlightTokenPunctuation, scanner.take(1))
	if closing {
		emit(HighlightTokenPunctuation, scanner.take(1))
	}
	name := scanner.takeWhile(func(r rune) bool {
		return highlightIsWordChar(r) || r == '-' || r == ':' || r == '.'
	})
	emit(HighlightTokenNameTag, name)
	for !scanner.eof() {
		r := scanner.peek()
		if r == '>' {
			emit(HighlightTokenPunctuation, scanner.take(1))
			break
		}
		if r == '/' && scanner.peekAt(1) == '>' {
			emit(HighlightTokenPunctuation, scanner.take(2))
			break
		}
		if highlightIsWhitespace(r) {
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
			continue
		}
		if r == '"' || r == '\'' {
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
			continue
		}
		if r == '=' {
			emit(HighlightTokenOperator, scanner.take(1))
			continue
		}
		attr := scanner.takeWhile(func(r rune) bool {
			return highlightIsWordChar(r) || r == '-' || r == ':' || r == '.'
		})
		if attr != "" {
			emit(HighlightTokenNameAttribute, attr)
		} else {
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

func tokenizeMarkupLang(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		switch {
		case scanner.hasPrefix("<!--"):
			start := scanner.index
			for !scanner.eof() && !scanner.hasPrefix("-->") {
				scanner.take(1)
			}
			scanner.take(3)
			emit(HighlightTokenCommentMultiline, string(scanner.runes[start:scanner.index]))
		case scanner.peek() == '<':
			tokens = append(tokens, tokenizeMarkupTag(scanner)...)
		default:
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '<' {
				scanner.take(1)
			}
			emit(HighlightTokenText, string(scanner.runes[start:scanner.index]))
		}
	}
	return tokens
}

var highlightCSSProperties = map[string]struct{}{
	"color": {}, "background": {}, "background-color": {}, highlightCSSBorder: {}, "margin": {},
	"padding": {}, "width": {}, "height": {}, "display": {}, "position": {}, "font-size": {},
	"font-family": {}, "font-weight": {}, "text-align": {}, "opacity": {}, "overflow": {},
	"flex": {}, "grid": {}, "gap": {}, "top": {}, highlightKeywordLeft: {}, "right": {}, "bottom": {},
	"align-items": {}, "justify-content": {}, "z-index": {}, "cursor": {}, "content": {},
}

func tokenizeCSS(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case scanner.hasPrefix("/*"):
			start := scanner.index
			for !scanner.eof() && !scanner.hasPrefix("*/") {
				scanner.take(1)
			}
			scanner.take(2)
			emit(HighlightTokenCommentMultiline, string(scanner.runes[start:scanner.index]))
		case scanner.hasPrefix("//"):
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case r == '"' || r == '\'':
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
		case r == '#':
			emit(HighlightTokenLiteralNumber, scanner.takeWhile(func(r rune) bool {
				return highlightIsWordChar(r) || r == '#'
			}))
		case r == '$' && highlightIsWordStart(scanner.peekAt(1)):
			emit(HighlightTokenNameVariable, scanner.takeWhile(func(r rune) bool { return highlightIsWordChar(r) || r == '$' || r == '-' }))
		case r == '@' && highlightIsWordStart(scanner.peekAt(1)):
			emit(HighlightTokenKeyword, scanner.takeWhile(func(r rune) bool { return highlightIsWordChar(r) || r == '@' || r == '-' }))
		case highlightIsDigit(r):
			emit(HighlightTokenLiteralNumber, scanner.takeWhile(func(r rune) bool {
				return highlightIsDigit(r) || r == '.' || r == '%' || r == 'p' || r == 'x' || r == 'e' || r == 'm' || r == 's'
			}))
		case highlightIsWordStart(r) || r == '-':
			word := scanner.takeWhile(func(r rune) bool { return highlightIsWordChar(r) || r == '-' })
			if _, ok := highlightCSSProperties[word]; ok {
				emit(HighlightTokenNameAttribute, word)
			} else {
				emit(HighlightTokenNameTag, word)
			}
		case strings.ContainsRune("{}():;,>+~*=", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

var highlightJSKeywords = map[string]TokenType{
	"break": HighlightTokenKeyword, highlightKeywordCase: HighlightTokenKeyword, "catch": HighlightTokenKeyword, highlightKeywordClass: HighlightTokenKeyword,
	"const": HighlightTokenKeyword, "continue": HighlightTokenKeyword, "debugger": HighlightTokenKeyword,
	highlightLexerDefault: HighlightTokenKeyword, highlightKeywordDelete: HighlightTokenKeyword, "do": HighlightTokenKeyword, highlightKeywordElse: HighlightTokenKeyword,
	"export": HighlightTokenKeyword, "extends": HighlightTokenKeyword, "finally": HighlightTokenKeyword, "for": HighlightTokenKeyword,
	highlightKeywordFunction: HighlightTokenKeyword, "if": HighlightTokenKeyword, highlightKeywordImport: HighlightTokenKeywordNamespace,
	"in": HighlightTokenOperatorWord, "instanceof": HighlightTokenOperatorWord, "let": HighlightTokenKeyword,
	"new": HighlightTokenKeyword, highlightKeywordReturn: HighlightTokenKeyword, "super": HighlightTokenKeyword, "switch": HighlightTokenKeyword,
	"this": HighlightTokenKeyword, "throw": HighlightTokenKeyword, "try": HighlightTokenKeyword, "typeof": HighlightTokenKeyword,
	"var": HighlightTokenKeyword, "void": HighlightTokenKeyword, highlightKeywordWhile: HighlightTokenKeyword, "with": HighlightTokenKeyword,
	"yield": HighlightTokenKeyword, highlightKeywordTrue: HighlightTokenKeywordConstant, highlightKeywordFalse: HighlightTokenKeywordConstant,
	"null": HighlightTokenKeywordConstant, "undefined": HighlightTokenKeywordConstant,
}

func tokenizeJavaScript(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case scanner.hasPrefix("//"):
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case scanner.hasPrefix("/*"):
			start := scanner.index
			for !scanner.eof() && !scanner.hasPrefix("*/") {
				scanner.take(1)
			}
			scanner.take(2)
			emit(HighlightTokenCommentMultiline, string(scanner.runes[start:scanner.index]))
		case r == '"':
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
		case r == '\'':
			emit(HighlightTokenLiteralStringSingle, highlightScanString(scanner, r))
		case r == '`':
			emit(HighlightTokenLiteralStringBacktick, highlightScanString(scanner, r))
		case highlightIsDigit(r):
			emit(HighlightTokenLiteralNumberInteger, highlightScanNumber(scanner))
		case highlightIsWordStart(r) || r == '$':
			word := scanner.takeWhile(highlightIsWordChar)
			if tokenType, ok := highlightJSKeywords[word]; ok {
				emit(tokenType, word)
			} else {
				emit(HighlightTokenName, word)
			}
		case strings.ContainsRune("+-*/%=<>!&|^~?", r):
			emit(HighlightTokenOperator, scanner.takeWhile(func(r rune) bool { return strings.ContainsRune("+-*/%=<>!&|^~?", r) }))
		case strings.ContainsRune("()[]{},.;:", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

var highlightGoKeywords = map[string]TokenType{
	"break": HighlightTokenKeyword, highlightKeywordCase: HighlightTokenKeyword, "chan": HighlightTokenKeyword, "const": HighlightTokenKeyword,
	"continue": HighlightTokenKeyword, highlightLexerDefault: HighlightTokenKeyword, "defer": HighlightTokenKeyword, highlightKeywordElse: HighlightTokenKeyword,
	"fallthrough": HighlightTokenKeyword, "for": HighlightTokenKeyword, "func": HighlightTokenKeyword, "go": HighlightTokenKeyword,
	"goto": HighlightTokenKeyword, "if": HighlightTokenKeyword, highlightKeywordImport: HighlightTokenKeywordNamespace,
	"interface": HighlightTokenKeyword, "map": HighlightTokenKeyword, "package": HighlightTokenKeyword, "range": HighlightTokenKeyword,
	highlightKeywordReturn: HighlightTokenKeyword, highlightKeywordSelect: HighlightTokenKeyword, "struct": HighlightTokenKeyword, "switch": HighlightTokenKeyword,
	highlightKeywordType: HighlightTokenKeyword, "var": HighlightTokenKeyword, highlightKeywordTrue: HighlightTokenKeywordConstant,
	highlightKeywordFalse: HighlightTokenKeywordConstant, "nil": HighlightTokenKeywordConstant, "iota": HighlightTokenKeywordConstant,
	"int": HighlightTokenKeywordType, "int8": HighlightTokenKeywordType, "int16": HighlightTokenKeywordType,
	"int32": HighlightTokenKeywordType, "int64": HighlightTokenKeywordType, "uint": HighlightTokenKeywordType,
	"uint8": HighlightTokenKeywordType, "uint16": HighlightTokenKeywordType, "uint32": HighlightTokenKeywordType,
	"uint64": HighlightTokenKeywordType, "float32": HighlightTokenKeywordType, "float64": HighlightTokenKeywordType,
	highlightKeywordString: HighlightTokenKeywordType, "bool": HighlightTokenKeywordType, "byte": HighlightTokenKeywordType,
	"rune": HighlightTokenKeywordType, "error": HighlightTokenKeywordType, "any": HighlightTokenKeywordType,
	"len": HighlightTokenNameBuiltin, "cap": HighlightTokenNameBuiltin, "make": HighlightTokenNameBuiltin,
	"new": HighlightTokenNameBuiltin, "append": HighlightTokenNameBuiltin, "copy": HighlightTokenNameBuiltin,
	highlightKeywordDelete: HighlightTokenNameBuiltin, "panic": HighlightTokenNameBuiltin, "recover": HighlightTokenNameBuiltin,
	"print": HighlightTokenNameBuiltin, "println": HighlightTokenNameBuiltin, "close": HighlightTokenNameBuiltin,
}

func tokenizeGo(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case scanner.hasPrefix("//"):
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case scanner.hasPrefix("/*"):
			start := scanner.index
			for !scanner.eof() && !scanner.hasPrefix("*/") {
				scanner.take(1)
			}
			scanner.take(2)
			emit(HighlightTokenCommentMultiline, string(scanner.runes[start:scanner.index]))
		case r == '"':
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
		case r == '`':
			emit(HighlightTokenLiteralStringBacktick, highlightScanString(scanner, r))
		case r == '\'':
			emit(HighlightTokenLiteralStringSingle, highlightScanString(scanner, r))
		case highlightIsDigit(r):
			emit(HighlightTokenLiteralNumberInteger, highlightScanNumber(scanner))
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			if tokenType, ok := highlightGoKeywords[word]; ok {
				emit(tokenType, word)
			} else {
				emit(HighlightTokenName, word)
			}
		case strings.ContainsRune("+-*/%=<>!&|^~", r):
			emit(HighlightTokenOperator, scanner.takeWhile(func(r rune) bool { return strings.ContainsRune("+-*/%=<>!&|^~", r) }))
		case strings.ContainsRune("()[]{},.;:", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

func tokenizeShell(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case r == '#':
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case r == '"':
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
		case r == '\'':
			emit(HighlightTokenLiteralStringSingle, highlightScanString(scanner, r))
		case r == '$' && highlightIsWordStart(scanner.peekAt(1)):
			emit(HighlightTokenNameVariable, scanner.takeWhile(func(r rune) bool { return highlightIsWordChar(r) || r == '$' || r == '{' || r == '}' }))
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			switch word {
			case "if", "then", highlightKeywordElse, "elif", "fi", "for", "do", "done", highlightKeywordWhile, highlightKeywordCase, "esac", highlightKeywordFunction, "in", highlightKeywordReturn, "local", "export", "echo":
				emit(HighlightTokenKeyword, word)
			default:
				emit(HighlightTokenName, word)
			}
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

var highlightRubyKeywords = map[string]TokenType{
	"def": HighlightTokenKeyword, "end": HighlightTokenKeyword, highlightKeywordClass: HighlightTokenKeyword, "module": HighlightTokenKeyword,
	"if": HighlightTokenKeyword, "elsif": HighlightTokenKeyword, highlightKeywordElse: HighlightTokenKeyword, "unless": HighlightTokenKeyword,
	highlightKeywordWhile: HighlightTokenKeyword, "until": HighlightTokenKeyword, "for": HighlightTokenKeyword, "in": HighlightTokenOperatorWord,
	"do": HighlightTokenKeyword, "begin": HighlightTokenKeyword, "rescue": HighlightTokenKeyword, "ensure": HighlightTokenKeyword,
	highlightKeywordReturn: HighlightTokenKeyword, "yield": HighlightTokenKeyword, "require": HighlightTokenKeyword,
	highlightKeywordTrue: HighlightTokenKeywordConstant, highlightKeywordFalse: HighlightTokenKeywordConstant, "nil": HighlightTokenKeywordConstant,
}

func tokenizeRuby(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case r == '#':
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case r == '"':
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
		case r == '\'':
			emit(HighlightTokenLiteralStringSingle, highlightScanString(scanner, r))
		case r == ':' && highlightIsWordStart(scanner.peekAt(1)):
			emit(HighlightTokenNameConstant, scanner.takeWhile(func(r rune) bool { return highlightIsWordChar(r) || r == ':' }))
		case highlightIsDigit(r):
			emit(HighlightTokenLiteralNumberInteger, highlightScanNumber(scanner))
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			if tokenType, ok := highlightRubyKeywords[word]; ok {
				emit(tokenType, word)
			} else {
				emit(HighlightTokenName, word)
			}
		case strings.ContainsRune("+-*/%=<>!&|^~", r):
			emit(HighlightTokenOperator, scanner.takeWhile(func(r rune) bool { return strings.ContainsRune("+-*/%=<>!&|^~", r) }))
		case strings.ContainsRune("()[]{},.;:", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

var highlightSQLKeywords = map[string]struct{}{
	highlightKeywordSelect: {}, "from": {}, "where": {}, "insert": {}, "into": {}, "values": {},
	"update": {}, "set": {}, highlightKeywordDelete: {}, "create": {}, highlightKeywordTable: {}, "drop": {},
	"alter": {}, "join": {}, highlightKeywordLeft: {}, "right": {}, "inner": {}, "outer": {},
	"on": {}, "group": {}, "by": {}, "order": {}, "having": {}, "limit": {},
	"offset": {}, "as": {}, "and": {}, "or": {}, "not": {}, "null": {}, "is": {},
	"in": {}, "like": {}, "distinct": {}, "union": {}, "all": {}, highlightKeywordCase: {},
	"when": {}, "then": {}, highlightKeywordElse: {}, "end": {}, "primary": {}, "key": {},
	"foreign": {}, "references": {}, "index": {}, highlightLexerDefault: {}, highlightKeywordTrue: {}, highlightKeywordFalse: {},
}

func tokenizeSQL(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case scanner.hasPrefix("--"):
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case r == '\'':
			emit(HighlightTokenLiteralStringSingle, highlightScanString(scanner, r))
		case highlightIsDigit(r):
			emit(HighlightTokenLiteralNumberInteger, highlightScanNumber(scanner))
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			if _, ok := highlightSQLKeywords[strings.ToLower(word)]; ok {
				emit(HighlightTokenKeyword, word)
			} else {
				emit(HighlightTokenName, word)
			}
		case strings.ContainsRune("=<>!+-*/", r):
			emit(HighlightTokenOperator, scanner.take(1))
		case strings.ContainsRune("(),.;", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

var highlightCLikeKeywords = map[string]TokenType{
	"if": HighlightTokenKeyword, highlightKeywordElse: HighlightTokenKeyword, "for": HighlightTokenKeyword, highlightKeywordWhile: HighlightTokenKeyword,
	"do": HighlightTokenKeyword, "switch": HighlightTokenKeyword, highlightKeywordCase: HighlightTokenKeyword, highlightLexerDefault: HighlightTokenKeyword,
	"break": HighlightTokenKeyword, "continue": HighlightTokenKeyword, highlightKeywordReturn: HighlightTokenKeyword, "goto": HighlightTokenKeyword,
	"sizeof": HighlightTokenKeyword, "struct": HighlightTokenKeyword, "union": HighlightTokenKeyword, "enum": HighlightTokenKeyword,
	"typedef": HighlightTokenKeyword, "const": HighlightTokenKeyword, "static": HighlightTokenKeyword, "extern": HighlightTokenKeyword,
	"volatile": HighlightTokenKeyword, "unsigned": HighlightTokenKeyword, "signed": HighlightTokenKeyword, "void": HighlightTokenKeyword,
	"int": HighlightTokenKeywordType, "char": HighlightTokenKeywordType, highlightKeywordFloat: HighlightTokenKeywordType,
	highlightKeywordDouble: HighlightTokenKeywordType, "long": HighlightTokenKeywordType, "short": HighlightTokenKeywordType,
	"bool": HighlightTokenKeywordType, highlightKeywordClass: HighlightTokenKeyword, "public": HighlightTokenKeyword, "private": HighlightTokenKeyword,
	"protected": HighlightTokenKeyword, "virtual": HighlightTokenKeyword, "new": HighlightTokenKeyword, highlightKeywordDelete: HighlightTokenKeyword,
	"namespace": HighlightTokenKeyword, "using": HighlightTokenKeyword, "template": HighlightTokenKeyword, "typename": HighlightTokenKeyword,
	highlightKeywordTrue: HighlightTokenKeywordConstant, highlightKeywordFalse: HighlightTokenKeywordConstant, "null": HighlightTokenKeywordConstant,
	"nullptr": HighlightTokenKeywordConstant, "fn": HighlightTokenKeyword, "let": HighlightTokenKeyword, "mut": HighlightTokenKeyword,
	"impl": HighlightTokenKeyword, "trait": HighlightTokenKeyword, "pub": HighlightTokenKeyword, "use": HighlightTokenKeyword,
	"mod": HighlightTokenKeyword, "match": HighlightTokenKeyword, "loop": HighlightTokenKeyword, "in": HighlightTokenOperatorWord,
	"package": HighlightTokenKeyword, highlightKeywordImport: HighlightTokenKeywordNamespace, "func": HighlightTokenKeyword,
	"var": HighlightTokenKeyword, highlightKeywordType: HighlightTokenKeyword, "interface": HighlightTokenKeyword, "map": HighlightTokenKeyword,
	"range": HighlightTokenKeyword, "defer": HighlightTokenKeyword, "go": HighlightTokenKeyword, highlightKeywordSelect: HighlightTokenKeyword,
	"chan": HighlightTokenKeyword, "final": HighlightTokenKeyword, "throws": HighlightTokenKeyword, "try": HighlightTokenKeyword,
	"catch": HighlightTokenKeyword, "finally": HighlightTokenKeyword, "extends": HighlightTokenKeyword, "implements": HighlightTokenKeyword,
}

func tokenizeCLike(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		r := scanner.peek()
		switch {
		case highlightIsWhitespace(r):
			emit(HighlightTokenTextWhitespace, scanner.takeWhile(highlightIsWhitespace))
		case scanner.hasPrefix("//"):
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenCommentSingle, string(scanner.runes[start:scanner.index]))
		case scanner.hasPrefix("/*"):
			start := scanner.index
			for !scanner.eof() && !scanner.hasPrefix("*/") {
				scanner.take(1)
			}
			scanner.take(2)
			emit(HighlightTokenCommentMultiline, string(scanner.runes[start:scanner.index]))
		case r == '"':
			emit(HighlightTokenLiteralStringDouble, highlightScanString(scanner, r))
		case r == '\'':
			emit(HighlightTokenLiteralStringSingle, highlightScanString(scanner, r))
		case highlightIsDigit(r):
			emit(HighlightTokenLiteralNumberInteger, highlightScanNumber(scanner))
		case highlightIsWordStart(r):
			word := scanner.takeWhile(highlightIsWordChar)
			if tokenType, ok := highlightCLikeKeywords[word]; ok {
				emit(tokenType, word)
			} else {
				emit(HighlightTokenName, word)
			}
		case strings.ContainsRune("+-*/%=<>!&|^~", r):
			emit(HighlightTokenOperator, scanner.takeWhile(func(r rune) bool { return strings.ContainsRune("+-*/%=<>!&|^~", r) }))
		case strings.ContainsRune("()[]{},.;:", r):
			emit(HighlightTokenPunctuation, scanner.take(1))
		default:
			emit(HighlightTokenText, scanner.take(1))
		}
	}
	return tokens
}

func tokenizeMarkdown(code string) []highlightToken {
	scanner := newHighlightScanner(code)
	tokens := make([]highlightToken, 0)
	emit := func(tokenType TokenType, value string) {
		if value != "" {
			tokens = append(tokens, highlightToken{tokenType, value})
		}
	}
	for !scanner.eof() {
		if scanner.peek() == '#' {
			start := scanner.index
			for !scanner.eof() && scanner.peek() != '\n' {
				scanner.take(1)
			}
			emit(HighlightTokenGenericHeading, string(scanner.runes[start:scanner.index]))
			continue
		}
		start := scanner.index
		for !scanner.eof() && scanner.peek() != '\n' && scanner.peek() != '#' {
			scanner.take(1)
		}
		// Always make progress: a line break is consumed as part of the text
		// token, otherwise the scanner would stall on '\n'.
		if scanner.index == start && scanner.peek() == '\n' {
			scanner.take(1)
		}
		emit(HighlightTokenText, string(scanner.runes[start:scanner.index]))
	}
	return tokens
}

// ensure utf8 is used (lexer token lengths are counted in runes elsewhere).
var _ = utf8.RuneCountInString

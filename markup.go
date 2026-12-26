package textual

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	txcolor "github.com/chhongzh/go-textual/color"
	txcss "github.com/chhongzh/go-textual/css"
	txcsstokenizer "github.com/chhongzh/go-textual/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textual/css/types"
)

// markup.go is a faithful Go port of textual/markup.py.
//
// It defines MarkupError, the markup tokenizer and style tokenizer (built on
// the CSS tokenizer state machine), Escape, parseStyle and ToContent.
//
// Python's regular expressions for markup use a negative lookbehind
// (`(?<!\\)\]`) to distinguish escaped brackets. Go's regexp package (RE2) does
// not support lookbehind, so before tokenizing we replace any bracket
// immediately preceded by a backslash with a private-use sentinel rune (the
// same rune length, so token locations are unchanged) and restore the
// brackets in the token values afterwards. This reproduces Python's
// single-character lookbehind exactly.

// MarkupError is an error that occurred parsing content markup (Python's
// MarkupError exception).
type MarkupError struct {
	// Message is the error message.
	Message string
}

// NewMarkupError creates a MarkupError.
func NewMarkupError(message string) *MarkupError {
	return &MarkupError{Message: message}
}

// Error implements the error interface.
func (e *MarkupError) Error() string { return e.Message }

// ---------------------------------------------------------------------------
// Tokenizer expectations
// ---------------------------------------------------------------------------

func init() {
	// Register the visual style parser used by Stylesheet.ParseStyle.
	RegisterVisualStyleParser(func(text string) (any, error) {
		return ParseStyle(text)
	})
}

// Token names, style names and literal values used by the markup tokenizer
// and style parser.
const (
	markupTokenEndTag      = "end_tag"
	markupTokenText        = "text"
	markupTokenAuto        = "auto"
	markupTokenRoundStart  = "round_start"
	markupTokenSquareStart = "square_start"
	markupTokenCurlyStart  = "curly_start"

	markupStyleBold    = "bold"
	markupStyleItalic  = "italic"
	markupStyleReverse = "reverse"
	markupStyleStrike  = "strike"

	markupPyNone       = "None"
	markupPyTrue       = "True"
	markupPyFalse      = "False"
	markupInlineSource = "inline"
)

// expectMarkupTag is the expectation inside a markup tag (Python's
// expect_markup_tag).
var expectMarkupTag = txcsstokenizer.NewExpect(
	"markup style value",
	txcsstokenizer.ExpectToken{Name: markupTokenEndTag, Regex: `\]`},
	txcsstokenizer.ExpectToken{Name: "key", Regex: `[@a-zA-Z_-][a-zA-Z0-9_-]*=`},
	txcsstokenizer.ExpectToken{Name: "percent", Regex: txcsstokenizer.CSSPercent},
	txcsstokenizer.ExpectToken{Name: "color", Regex: txcsstokenizer.CSSColor},
	txcsstokenizer.ExpectToken{Name: "token", Regex: txcsstokenizer.CSSToken},
	txcsstokenizer.ExpectToken{Name: "variable_ref", Regex: txcsstokenizer.CSSVariableRef},
	txcsstokenizer.ExpectToken{Name: "whitespace", Regex: `\s+`},
).ExpectEOF(true).ExpectSemicolon(false).ExtractText(true)

// expectMarkup is the top-level markup expectation (Python's expect_markup).
var expectMarkup = txcsstokenizer.NewExpect(
	"markup tag",
	txcsstokenizer.ExpectToken{Name: "open_closing_tag", Regex: `\[/`},
	txcsstokenizer.ExpectToken{Name: "open_tag", Regex: `\[`},
).ExtractText(true)

// expectMarkupExpression is the expectation inside a markup expression
// (Python's expect_markup_expression).
var expectMarkupExpression = txcsstokenizer.NewExpect(
	"markup value",
	txcsstokenizer.ExpectToken{Name: markupTokenEndTag, Regex: `\]`},
	txcsstokenizer.ExpectToken{Name: "word", Regex: `[\w\.]+`},
	txcsstokenizer.ExpectToken{Name: markupTokenRoundStart, Regex: `\(`},
	txcsstokenizer.ExpectToken{Name: "round_end", Regex: `\)`},
	txcsstokenizer.ExpectToken{Name: markupTokenSquareStart, Regex: `\[`},
	txcsstokenizer.ExpectToken{Name: "square_end", Regex: `\]`},
	txcsstokenizer.ExpectToken{Name: markupTokenCurlyStart, Regex: `\{`},
	txcsstokenizer.ExpectToken{Name: "curly_end", Regex: `\}`},
	txcsstokenizer.ExpectToken{Name: "comma", Regex: `,`},
	txcsstokenizer.ExpectToken{Name: "whitespace", Regex: `\s+`},
	txcsstokenizer.ExpectToken{Name: "double_string", Regex: `\".*?\"`},
	txcsstokenizer.ExpectToken{Name: "single_string", Regex: `'.*?'`},
).ExpectEOF(true).ExpectSemicolon(false)

// expectStyle is the expectation at the top level of a style token stream
// (Python's expect_style).
var expectStyle = txcsstokenizer.NewExpect(
	"style token",
	txcsstokenizer.ExpectToken{Name: markupTokenEndTag, Regex: `\]`},
	txcsstokenizer.ExpectToken{Name: "key", Regex: `[@a-zA-Z_-][a-zA-Z0-9_-]*=`},
	txcsstokenizer.ExpectToken{Name: "percent", Regex: txcsstokenizer.CSSPercent},
	txcsstokenizer.ExpectToken{Name: "color", Regex: txcsstokenizer.CSSColor},
	txcsstokenizer.ExpectToken{Name: "token", Regex: txcsstokenizer.CSSToken},
	txcsstokenizer.ExpectToken{Name: "variable_ref", Regex: txcsstokenizer.CSSVariableRef},
	txcsstokenizer.ExpectToken{Name: "whitespace", Regex: `\s+`},
	txcsstokenizer.ExpectToken{Name: "double_string", Regex: `\".*?\"`},
	txcsstokenizer.ExpectToken{Name: "single_string", Regex: `'.*?'`},
).ExpectSemicolon(false)

// newMarkupTokenizer creates the state machine that tokenizes content markup
// (Python's MarkupTokenizer).
func newMarkupTokenizer() *txcsstokenizer.TokenizerState {
	state := txcsstokenizer.NewTokenizerState(expectMarkup.ExpectEOF(true))
	state.StateMap = map[string]*txcsstokenizer.Expect{
		"open_tag":         expectMarkupTag,
		"open_closing_tag": expectMarkupTag,
		markupTokenEndTag:  expectMarkup,
		"key":              expectMarkupExpression,
	}
	state.StatePush = map[string]*txcsstokenizer.Expect{
		markupTokenRoundStart:  expectMarkupExpression,
		markupTokenSquareStart: expectMarkupExpression,
		markupTokenCurlyStart:  expectMarkupExpression,
	}
	state.StatePop = map[string]string{
		"round_end":  markupTokenRoundStart,
		"square_end": markupTokenSquareStart,
		"curly_end":  markupTokenCurlyStart,
	}
	return state
}

// newStyleTokenizer creates the state machine that tokenizes a style
// (Python's StyleTokenizer).
func newStyleTokenizer() *txcsstokenizer.TokenizerState {
	state := txcsstokenizer.NewTokenizerState(expectStyle.ExpectEOF(true))
	state.StateMap = map[string]*txcsstokenizer.Expect{
		"key": expectMarkupExpression,
	}
	state.StatePush = map[string]*txcsstokenizer.Expect{
		markupTokenRoundStart:  expectMarkupExpression,
		markupTokenSquareStart: expectMarkupExpression,
		markupTokenCurlyStart:  expectMarkupExpression,
	}
	return state
}

// markupTransformEscapedBrackets replaces brackets that are immediately
// preceded by a backslash with sentinel runes, so that the lookbehind patterns
// of Python's markup tokenizer can be expressed with Go's regexp package.
// It returns the transformed text and the two sentinel runes used for "["
// and "]" respectively.
func markupTransformEscapedBrackets(text string) (string, rune, rune) {
	openSentinel := rune(0xE000)
	for strings.ContainsRune(text, openSentinel) {
		openSentinel++
	}
	closeSentinel := openSentinel + 1
	for strings.ContainsRune(text, closeSentinel) {
		closeSentinel++
	}
	var builder strings.Builder
	builder.Grow(len(text))
	runes := []rune(text)
	for i := 0; i < len(runes); {
		if runes[i] != '\\' {
			builder.WriteRune(runes[i])
			i++
			continue
		}
		j := i
		for j < len(runes) && runes[j] == '\\' {
			j++
		}
		if j < len(runes) && runes[j] == '[' {
			count := j - i
			if count%2 == 1 {
				for k := i; k < j; k++ {
					builder.WriteRune('\\')
				}
				builder.WriteRune(openSentinel)
			} else {
				for k := 0; k < count/2; k++ {
					builder.WriteRune('\\')
				}
				builder.WriteRune('[')
			}
			i = j + 1
			continue
		}
		if j < len(runes) && runes[j] == ']' {
			for k := i; k < j; k++ {
				builder.WriteRune('\\')
			}
			builder.WriteRune(closeSentinel)
			i = j + 1
			continue
		}
		for k := i; k < j; k++ {
			builder.WriteRune(runes[k])
		}
		i = j
	}
	return builder.String(), openSentinel, closeSentinel
}

// markupRestoreBrackets restores sentinel runes back to brackets.
func markupRestoreBrackets(text string, openSentinel, closeSentinel rune) string {
	if !strings.ContainsRune(text, openSentinel) && !strings.ContainsRune(text, closeSentinel) {
		return text
	}
	return strings.Map(func(r rune) rune {
		switch r {
		case openSentinel:
			return '['
		case closeSentinel:
			return ']'
		}
		return r
	}, text)
}

// markupTokenize tokenizes markup (or a style) with state, restoring escaped
// brackets in token values.
func markupTokenize(state *txcsstokenizer.TokenizerState, code string, readFrom txcsstypes.CSSLocation) ([]txcsstokenizer.Token, error) {
	transformed, openSentinel, closeSentinel := markupTransformEscapedBrackets(code)
	tokens, err := state.Tokenize(transformed, readFrom)
	for i := range tokens {
		tokens[i].Value = markupRestoreBrackets(tokens[i].Value, openSentinel, closeSentinel)
	}
	return tokens, err
}

// ---------------------------------------------------------------------------
// Style constants
// ---------------------------------------------------------------------------

// MarkupStyleNames are the style names recognised in markup (Python's STYLES).
var MarkupStyleNames = map[string]struct{}{
	markupStyleBold:    {},
	"dim":              {},
	markupStyleItalic:  {},
	"underline":        {},
	"underline2":       {},
	markupStyleReverse: {},
	markupStyleStrike:  {},
	"blink":            {},
}

// StyleAbbreviations maps style abbreviations to their full names (Python's
// STYLE_ABBREVIATIONS).
var StyleAbbreviations = map[string]string{
	"b":  markupStyleBold,
	"d":  "dim",
	"i":  markupStyleItalic,
	"u":  "underline",
	"uu": "underline2",
	"r":  markupStyleReverse,
	"s":  markupStyleStrike,
}

// ---------------------------------------------------------------------------
// Escape
// ---------------------------------------------------------------------------

var markupEscapePattern = regexp.MustCompile(`(\\*)(\[[a-z#/@][^[]*?\])`)

// EscapeMarkup escapes text so that it won't be interpreted as markup
// (Python's markup.escape).
func EscapeMarkup(markup string) string {
	escaped := markupEscapePattern.ReplaceAllStringFunc(markup, func(match string) string {
		groups := markupEscapePattern.FindStringSubmatch(match)
		if len(groups) < 3 {
			return match
		}
		backslashes, text := groups[1], groups[2]
		return backslashes + backslashes + `\` + text
	})
	if strings.HasSuffix(escaped, `\`) && !strings.HasSuffix(escaped, `\\`) {
		return escaped + `\`
	}
	return escaped
}

// Escape is an alias for EscapeMarkup.
func Escape(markup string) string { return EscapeMarkup(markup) }

// ---------------------------------------------------------------------------
// Style parsing
// ---------------------------------------------------------------------------

// styleTokenStream is a lazy token stream implementing Python's
// StyleTokenizer. It allows the parser to reset the expectation to EXPECT
// after reading a meta value (via setExpect), as Python's parse_style does.
type styleTokenStream struct {
	tokenizer     *txcsstokenizer.Tokenizer
	expect        *txcsstokenizer.Expect
	initialExpect *txcsstokenizer.Expect
	stack         []*txcsstokenizer.Expect
	openSentinel  rune
	closeSentinel rune
	done          bool
}

func newStyleTokenStream(code string, readFrom txcsstypes.CSSLocation) *styleTokenStream {
	transformed, openSentinel, closeSentinel := markupTransformEscapedBrackets(code)
	initial := expectStyle.ExpectEOF(true)
	return &styleTokenStream{
		tokenizer:     txcsstokenizer.NewTokenizer(transformed, readFrom),
		expect:        initial,
		initialExpect: initial,
		openSentinel:  openSentinel,
		closeSentinel: closeSentinel,
	}
}

func (s *styleTokenStream) setExpect(expect *txcsstokenizer.Expect) {
	s.expect = expect
}

func (s *styleTokenStream) Next() (txcsstokenizer.Token, bool, error) {
	if s.done {
		return txcsstokenizer.Token{}, false, nil
	}
	expect := s.expect
	token, err := s.tokenizer.GetToken(expect)
	if err != nil {
		return txcsstokenizer.Token{}, false, err
	}
	name := token.Name
	switch name {
	case "key":
		s.expect = expectMarkupExpression
	case markupTokenRoundStart, markupTokenSquareStart, markupTokenCurlyStart:
		s.stack = append(s.stack, expect)
		s.expect = expectMarkupExpression
	}
	if name == "eof" {
		s.done = true
	}
	token.Value = markupRestoreBrackets(token.Value, s.openSentinel, s.closeSentinel)
	return token, true, nil
}

// styleParser holds the state of parseStyle while consuming style tokens.
type styleParser struct {
	styles       map[string]bool
	meta         map[string]any
	color        *txcolor.Color
	background   *txcolor.Color
	isBackground bool
	styleState   bool
	styleStream  *styleTokenStream
	nextToken    func() (txcsstokenizer.Token, bool, error)
}

// parseStyle parses a style with substituted variables (Python's
// markup.parse_style).
//
// variables is an optional mapping of CSS variables. If nil, no variables are
// available (Python would use the active app's stylesheet variables).
func parseStyle(style string, variables map[string]string) (Style, error) {
	parser := &styleParser{
		styles:     map[string]bool{},
		meta:       map[string]any{},
		styleState: true,
	}
	var referenceTokens map[string][]txcsstokenizer.Token
	if variables != nil {
		tokens, err := txcsstokenizer.TokenizeValues(variables)
		if err != nil {
			return NullStyle, err
		}
		referenceTokens = tokens
	}

	parser.styleStream = newStyleTokenStream(style, txcsstypes.CSSLocation{Path: "inline style", Variable: ""})
	stream := txcss.NewSubstituteTokenStream(parser.styleStream, referenceTokens)
	parser.nextToken = stream.Next

	for {
		token, ok, err := parser.nextToken()
		if err != nil {
			return NullStyle, err
		}
		if !ok {
			break
		}
		done, err := parser.consume(token)
		if err != nil {
			return NullStyle, err
		}
		if done {
			break
		}
	}
	return parser.build(), nil
}

// consume handles a single style token, reporting whether the token loop
// should stop.
func (p *styleParser) consume(token txcsstokenizer.Token) (bool, error) {
	switch token.Name {
	case "key":
		return p.consumeKey(token.Value)
	case "color":
		return false, p.consumeColor(token.Value)
	case "token":
		return false, p.consumeToken(token.Value)
	case "percent":
		return false, p.consumePercent(token.Value)
	}
	return false, nil
}

// consumeKey handles a meta-data key token. It reports whether parsing should
// stop (Python breaks out of the token loop after a quoted meta value).
func (p *styleParser) consumeKey(rawKey string) (bool, error) {
	key := strings.TrimRight(rawKey, "=")
	firstToken, ok, err := p.nextToken()
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	if firstToken.Name == "double_string" || firstToken.Name == "single_string" {
		value := firstToken.Value
		if len(value) >= 2 {
			p.meta[key] = value[1 : len(value)-1]
		} else {
			p.meta[key] = ""
		}
		return true, nil
	}
	var valueText strings.Builder
	valueText.WriteString(firstToken.Value)
	if collectErr := p.collectMetaValue(&valueText); collectErr != nil {
		return false, collectErr
	}
	p.styleStream.setExpect(p.styleStream.initialExpect)
	p.meta[key] = valueText.String()
	return false, nil
}

// collectMetaValue appends meta value tokens until whitespace at the top
// level, EOF, or the closing bracket of the outermost group.
func (p *styleParser) collectMetaValue(valueText *strings.Builder) error {
	depth := 0
	for {
		next, ok, err := p.nextToken()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		if next.Name == "whitespace" && depth == 0 {
			return nil
		}
		valueText.WriteString(next.Value)
		switch next.Name {
		case markupTokenRoundStart, markupTokenSquareStart, markupTokenCurlyStart:
			depth++
		case "round_end", "square_end", "curly_end":
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				return nil
			}
		}
	}
}

// consumeColor parses a color token and assigns it to the foreground or
// background.
func (p *styleParser) consumeColor(tokenValue string) error {
	parsed, err := txcolor.ParseColor(tokenValue)
	if err != nil {
		return err
	}
	p.assignColor(parsed)
	return nil
}

// assignColor assigns a parsed color according to the current background
// state.
func (p *styleParser) assignColor(value txcolor.Color) {
	if p.isBackground {
		p.background = &value
	} else {
		p.color = &value
	}
}

// consumeToken handles a style token value (Python's token case).
func (p *styleParser) consumeToken(tokenValue string) error {
	switch tokenValue {
	case "link":
		if _, ok := p.meta["link"]; !ok {
			p.meta["link"] = ""
		}
	case "on":
		p.isBackground = true
	case markupTokenAuto:
		p.assignColor(txcolor.Automatic())
	case "not":
		p.styleState = false
	default:
		return p.consumeStyleToken(tokenValue)
	}
	return nil
}

// consumeStyleToken handles an unrecognized style token: a style name, a
// style abbreviation, or a color.
func (p *styleParser) consumeStyleToken(tokenValue string) error {
	if _, ok := MarkupStyleNames[tokenValue]; ok {
		p.styles[tokenValue] = p.styleState
		p.styleState = true
		return nil
	}
	if fullName, ok := StyleAbbreviations[tokenValue]; ok {
		p.styles[fullName] = p.styleState
		p.styleState = true
		return nil
	}
	parsed, err := txcolor.ParseColor(tokenValue)
	if err != nil {
		return err
	}
	p.assignColor(parsed)
	return nil
}

// consumePercent multiplies the current background or foreground alpha by a
// percentage token.
func (p *styleParser) consumePercent(tokenValue string) error {
	percentText := strings.TrimSuffix(tokenValue, "%")
	percentInt, err := parseIntStrict(percentText)
	if err != nil {
		return err
	}
	percent := float64(percentInt) / 100.0
	switch {
	case p.isBackground && p.background != nil:
		multiplied := p.background.MultiplyAlpha(percent)
		p.background = &multiplied
	case !p.isBackground && p.color != nil:
		multiplied := p.color.MultiplyAlpha(percent)
		p.color = &multiplied
	}
	return nil
}

// build assembles the parsed Style from the accumulated parser state.
func (p *styleParser) build() Style {
	parsedStyle := Style{Background: p.background, Foreground: p.color}
	if link, ok := p.meta["link"]; ok {
		delete(p.meta, "link")
		if text, ok := link.(string); ok {
			parsedStyle.Link = &text
		}
	}
	for name, value := range p.styles {
		switch name {
		case markupStyleBold:
			parsedStyle.Bold = &value
		case "dim":
			parsedStyle.Dim = &value
		case markupStyleItalic:
			parsedStyle.Italic = &value
		case "underline":
			parsedStyle.Underline = &value
		case "underline2":
			parsedStyle.Underline2 = &value
		case markupStyleReverse:
			parsedStyle.Reverse = &value
		case markupStyleStrike:
			parsedStyle.Strike = &value
		case "blink":
			parsedStyle.Blink = &value
		}
	}
	if len(p.meta) > 0 {
		parsedStyle = parsedStyle.Add(StyleFromMeta(p.meta))
	}
	return parsedStyle
}

// parseIntStrict parses a base-10 integer like Python's int(str).
func parseIntStrict(text string) (int, error) {
	text = strings.TrimSpace(text)
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("invalid literal for int() with base 10: %s", txcolor.ColorPyRepr(text))
	}
	return value, nil
}

// ---------------------------------------------------------------------------
// Template substitution (string.Template.safe_substitute)
// ---------------------------------------------------------------------------

func markupIsIdentifierStart(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func markupIsIdentifierChar(r rune) bool {
	return markupIsIdentifierStart(r) || (r >= '0' && r <= '9')
}

func markupTemplateValueString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case nil:
		return markupPyNone
	case bool:
		if v {
			return markupPyTrue
		}
		return markupPyFalse
	default:
		return fmt.Sprint(v)
	}
}

// markupSafeSubstitute implements Python's string.Template.safe_substitute.
func markupSafeSubstitute(template string, variables map[string]any) string {
	var builder strings.Builder
	runes := []rune(template)
	i := 0
	for i < len(runes) {
		if runes[i] != '$' {
			builder.WriteRune(runes[i])
			i++
			continue
		}
		if i+1 >= len(runes) {
			builder.WriteRune('$')
			i++
			continue
		}
		next := runes[i+1]
		switch {
		case next == '$':
			builder.WriteRune('$')
			i += 2
		case next == '{':
			// Find closing brace.
			end := -1
			for j := i + 2; j < len(runes); j++ {
				if runes[j] == '}' {
					end = j
					break
				}
			}
			if end == -1 {
				// Invalid placeholder: leave as-is.
				builder.WriteRune('$')
				i++
				continue
			}
			nameRunes := runes[i+2 : end]
			valid := len(nameRunes) > 0 && markupIsIdentifierStart(nameRunes[0])
			if valid {
				for _, r := range nameRunes[1:] {
					if !markupIsIdentifierChar(r) {
						valid = false
						break
					}
				}
			}
			if !valid {
				// Invalid placeholder: leave the '$' and continue after it.
				builder.WriteRune('$')
				i++
				continue
			}
			name := string(nameRunes)
			if value, ok := variables[name]; ok {
				builder.WriteString(markupTemplateValueString(value))
			} else {
				builder.WriteString(string(runes[i : end+1]))
			}
			i = end + 1
		case markupIsIdentifierStart(next):
			j := i + 2
			for j < len(runes) && markupIsIdentifierChar(runes[j]) {
				j++
			}
			name := string(runes[i+1 : j])
			if value, ok := variables[name]; ok {
				builder.WriteString(markupTemplateValueString(value))
			} else {
				builder.WriteString(string(runes[i:j]))
			}
			i = j
		default:
			builder.WriteRune('$')
			i++
		}
	}
	return builder.String()
}

// ---------------------------------------------------------------------------
// ToContent
// ---------------------------------------------------------------------------

// markupStyleValue converts a base style argument (string or Style) into
// the style stored in a span. It mirrors Python's `style: str | Style`.
func markupStyleValue(style any) (any, bool) {
	switch value := style.(type) {
	case nil:
		return nil, false
	case string:
		if value == "" {
			return nil, false
		}
		return value, true
	case Style:
		if value.IsNull() {
			return nil, false
		}
		return value, true
	case *Style:
		if value == nil || value.IsNull() {
			return nil, false
		}
		return *value, true
	default:
		return value, true
	}
}

// ToContent converts markup to Content (Python's markup.to_content).
//
// style is an optional base style: a string, a Style, or nil.
// templateVariables is an optional mapping of string.Template variables.
//
// A *MarkupError is returned if the markup is invalid.
func ToContent(markup string, style any, templateVariables map[string]any) (*Content, error) {
	content, err := toContent(markup, style, templateVariables)
	if err != nil {
		if _, ok := errors.AsType[*txcsstokenizer.UnexpectedEnd](err); ok {
			return nil, NewMarkupError("Unexpected end of markup; are you missing a closing square bracket?")
		}
		return nil, NewMarkupError(err.Error())
	}
	return content, nil
}

// contentStyleStackEntry is an open markup tag tracked by toContent.
type contentStyleStackEntry struct {
	position      int
	tagBody       string
	normalizedTag string
}

// toContentParser accumulates state while converting markup tokens to
// content.
type toContentParser struct {
	text        strings.Builder
	styleStack  []contentStyleStackEntry
	spans       []Span
	position    int
	processText func(string) string
}

// toContent is the internal implementation of ToContent (Python's
// _to_content).
func toContent(markup string, style any, templateVariables map[string]any) (*Content, error) {
	tokens, err := markupTokenize(newMarkupTokenizer(), markup, txcsstypes.CSSLocation{Path: markupInlineSource, Variable: ""})
	if err != nil {
		return nil, err
	}
	parser := &toContentParser{processText: markupTextProcessor(templateVariables)}
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		switch token.Name {
		case markupTokenText:
			parser.addText(token.Value)
		case "open_tag":
			index = parser.openTag(tokens, index)
		case "open_closing_tag":
			next, closeErr := parser.closeTag(tokens, index)
			if closeErr != nil {
				return nil, closeErr
			}
			index = next
		}
	}
	return parser.content(style), nil
}

// markupTextProcessor returns the function applied to markup text tokens: it
// substitutes template variables when they are supplied.
func markupTextProcessor(templateVariables map[string]any) func(string) string {
	if templateVariables == nil {
		return func(value string) string { return value }
	}
	return func(value string) string {
		if strings.Contains(value, "$") {
			return markupSafeSubstitute(value, templateVariables)
		}
		return value
	}
}

// addText appends a markup text token to the output.
func (p *toContentParser) addText(tokenValue string) {
	value := p.processText(markupResolveTextEscapes(tokenValue))
	p.text.WriteString(value)
	p.position += utf8.RuneCountInString(value)
}

// markupResolveTextEscapes resolves escaped brackets in a text token: a run of
// n backslashes before a literal '[' becomes floor(n/2) backslashes plus '['.
// Backslashes elsewhere (including before ']') stay literal.
func markupResolveTextEscapes(text string) string {
	if !strings.Contains(text, "[") || !strings.Contains(text, "\\") {
		return text
	}
	runes := []rune(text)
	var builder strings.Builder
	builder.Grow(len(text))
	for i := 0; i < len(runes); {
		if runes[i] != '\\' {
			builder.WriteRune(runes[i])
			i++
			continue
		}
		j := i
		for j < len(runes) && runes[j] == '\\' {
			j++
		}
		if j < len(runes) && runes[j] == '[' {
			for k := 0; k < (j-i)/2; k++ {
				builder.WriteRune('\\')
			}
			builder.WriteRune('[')
			i = j + 1
			continue
		}
		for k := i; k < j; k++ {
			builder.WriteRune('\\')
		}
		i = j
	}
	return builder.String()
}

// openTag processes an open_tag token at tokens[index] and returns the index
// of the token ending the tag.
func (p *toContentParser) openTag(tokens []txcsstokenizer.Token, index int) int {
	tagIndex, openingTag, eof, containsText := markupTagBody(tokens, index)
	if containsText || eof {
		// "tag" was unparsable.
		textContent := "[" + openingTag
		if !eof {
			textContent += "]"
		}
		p.text.WriteString(textContent)
		p.position += utf8.RuneCountInString(textContent)
		return tagIndex
	}
	if strings.TrimSpace(openingTag) == "" {
		blankTag := "[" + openingTag + "]"
		p.text.WriteString(blankTag)
		p.position += utf8.RuneCountInString(blankTag)
		return tagIndex
	}
	p.styleStack = append(p.styleStack, contentStyleStackEntry{
		position:      p.position,
		tagBody:       openingTag,
		normalizedTag: styleNormalizeMarkupTag(strings.TrimSpace(openingTag)),
	})
	return tagIndex
}

// markupTagBody reads tokens from index until the closing end_tag token,
// returning that token's index, the concatenated body, and whether the tag
// hit EOF or contained text tokens.
func markupTagBody(tokens []txcsstokenizer.Token, index int) (int, string, bool, bool) {
	var tagText strings.Builder
	eof := false
	containsText := false
	for index++; index < len(tokens); index++ {
		inner := tokens[index]
		if inner.Name == markupTokenEndTag {
			break
		}
		switch inner.Name {
		case markupTokenText:
			containsText = true
		case "eof":
			eof = true
		}
		tagText.WriteString(inner.Value)
	}
	return index, tagText.String(), eof, containsText
}

// markupClosingTagBody reads tokens from index until the closing end_tag
// token, returning that token's index and the concatenated body.
func markupClosingTagBody(tokens []txcsstokenizer.Token, index int) (int, string) {
	var tagText strings.Builder
	for index++; index < len(tokens); index++ {
		inner := tokens[index]
		if inner.Name == markupTokenEndTag {
			break
		}
		tagText.WriteString(inner.Value)
	}
	return index, tagText.String()
}

// closeTag processes an open_closing_tag token at tokens[index] and returns
// the index of the token ending the tag.
func (p *toContentParser) closeTag(tokens []txcsstokenizer.Token, index int) (int, error) {
	tagIndex, tagBody := markupClosingTagBody(tokens, index)
	closingTag := strings.TrimSpace(tagBody)
	normalizedClosingTag := styleNormalizeMarkupTag(closingTag)
	if normalizedClosingTag == "" {
		if len(p.styleStack) == 0 {
			return tagIndex, NewMarkupError("auto closing tag ('[/]') has nothing to close")
		}
		entry := p.styleStack[len(p.styleStack)-1]
		p.styleStack = p.styleStack[:len(p.styleStack)-1]
		p.addSpan(entry)
		return tagIndex, nil
	}
	for offset := 1; offset <= len(p.styleStack); offset++ {
		entry := p.styleStack[len(p.styleStack)-offset]
		if entry.normalizedTag == normalizedClosingTag {
			stackIndex := len(p.styleStack) - offset
			p.styleStack = append(p.styleStack[:stackIndex], p.styleStack[stackIndex+1:]...)
			p.addSpan(entry)
			return tagIndex, nil
		}
	}
	return tagIndex, NewMarkupError(fmt.Sprintf("closing tag '[/%s]' does not match any open tag", closingTag))
}

// addSpan records a span for a closed tag when it covers any text.
func (p *toContentParser) addSpan(entry contentStyleStackEntry) {
	if entry.position != p.position {
		p.spans = append(p.spans, Span{Start: entry.position, End: p.position, Style: entry.tagBody})
	}
}

// content builds the resulting Content from the accumulated parser state.
func (p *toContentParser) content(style any) *Content {
	contentText := p.text.String()
	textLength := utf8.RuneCountInString(contentText)
	if len(p.styleStack) > 0 && textLength > 0 {
		for i := len(p.styleStack) - 1; i >= 0; i-- {
			entry := p.styleStack[i]
			if entry.position != textLength {
				p.spans = append(p.spans, Span{Start: entry.position, End: textLength, Style: entry.tagBody})
			}
		}
	}
	// Reverse spans, then stable sort by start offset (Python: spans.reverse();
	// spans.sort(key=itemgetter(0))).
	for i, j := 0, len(p.spans)-1; i < j; i, j = i+1, j-1 {
		p.spans[i], p.spans[j] = p.spans[j], p.spans[i]
	}
	sortSpansByStart(p.spans)

	if styleValue, ok := markupStyleValue(style); ok && textLength > 0 {
		p.spans = append([]Span{{Start: 0, End: textLength, Style: styleValue}}, p.spans...)
	}
	return NewContent(contentText, WithContentSpans(p.spans...))
}

// sortSpansByStart stably sorts spans by their Start offset.
func sortSpansByStart(spans []Span) {
	slices.SortStableFunc(spans, func(a, b Span) int { return cmp.Compare(a.Start, b.Start) })
}

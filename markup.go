package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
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

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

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

// expectMarkupTag is the expectation inside a markup tag (Python's
// expect_markup_tag).
var expectMarkupTag = txcsstokenizer.NewExpect(
	"markup style value",
	txcsstokenizer.ExpectToken{Name: "end_tag", Regex: `\]`},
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
	txcsstokenizer.ExpectToken{Name: "end_tag", Regex: `\]`},
	txcsstokenizer.ExpectToken{Name: "word", Regex: `[\w\.]+`},
	txcsstokenizer.ExpectToken{Name: "round_start", Regex: `\(`},
	txcsstokenizer.ExpectToken{Name: "round_end", Regex: `\)`},
	txcsstokenizer.ExpectToken{Name: "square_start", Regex: `\[`},
	txcsstokenizer.ExpectToken{Name: "square_end", Regex: `\]`},
	txcsstokenizer.ExpectToken{Name: "curly_start", Regex: `\{`},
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
	txcsstokenizer.ExpectToken{Name: "end_tag", Regex: `\]`},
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
		"end_tag":          expectMarkup,
		"key":              expectMarkupExpression,
	}
	state.StatePush = map[string]*txcsstokenizer.Expect{
		"round_start":  expectMarkupExpression,
		"square_start": expectMarkupExpression,
		"curly_start":  expectMarkupExpression,
	}
	state.StatePop = map[string]string{
		"round_end":  "round_start",
		"square_end": "square_start",
		"curly_end":  "curly_start",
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
		"round_start":  expectMarkupExpression,
		"square_start": expectMarkupExpression,
		"curly_start":  expectMarkupExpression,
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
	previous := rune(-1)
	for _, r := range text {
		if previous == '\\' {
			switch r {
			case '[':
				r = openSentinel
			case ']':
				r = closeSentinel
			}
		}
		builder.WriteRune(r)
		previous = r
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
	"bold":       {},
	"dim":        {},
	"italic":     {},
	"underline":  {},
	"underline2": {},
	"reverse":    {},
	"strike":     {},
	"blink":      {},
}

// StyleAbbreviations maps style abbreviations to their full names (Python's
// STYLE_ABBREVIATIONS).
var StyleAbbreviations = map[string]string{
	"b":  "bold",
	"d":  "dim",
	"i":  "italic",
	"u":  "underline",
	"uu": "underline2",
	"r":  "reverse",
	"s":  "strike",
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
	case "round_start", "square_start", "curly_start":
		s.stack = append(s.stack, expect)
		s.expect = expectMarkupExpression
	}
	if name == "eof" {
		s.done = true
	}
	token.Value = markupRestoreBrackets(token.Value, s.openSentinel, s.closeSentinel)
	return token, true, nil
}

// parseStyle parses a style with substituted variables (Python's
// markup.parse_style).
//
// variables is an optional mapping of CSS variables. If nil, no variables are
// available (Python would use the active app's stylesheet variables).
func parseStyle(style string, variables map[string]string) (Style, error) {
	styles := map[string]bool{}
	var color, background *txcolor.Color
	isBackground := false
	styleState := true
	meta := map[string]any{}

	var referenceTokens map[string][]txcsstokenizer.Token
	if variables != nil {
		tokens, err := txcsstokenizer.TokenizeValues(variables)
		if err != nil {
			return NullStyle, err
		}
		referenceTokens = tokens
	} else {
		referenceTokens = map[string][]txcsstokenizer.Token{}
	}

	styleStream := newStyleTokenStream(style, txcsstypes.CSSLocation{Path: "inline style", Variable: ""})
	stream := txcss.NewSubstituteTokenStream(styleStream, referenceTokens)
	nextToken := func() (txcsstokenizer.Token, bool, error) {
		return stream.Next()
	}

	for {
		token, ok, err := nextToken()
		if err != nil {
			return NullStyle, err
		}
		if !ok {
			break
		}
		tokenName := token.Name
		tokenValue := token.Value
		switch tokenName {
		case "key":
			key := strings.TrimRight(tokenValue, "=")
			var parenthesis []string
			var valueText strings.Builder
			firstToken, ok, err := nextToken()
			if err != nil {
				return NullStyle, err
			}
			if !ok {
				break
			}
			if firstToken.Name == "double_string" || firstToken.Name == "single_string" {
				value := firstToken.Value
				if len(value) >= 2 {
					meta[key] = value[1 : len(value)-1]
				} else {
					meta[key] = ""
				}
				// Python breaks out of the token loop here.
				goto styleLoopDone
			}
			valueText.WriteString(firstToken.Value)
			for {
				next, ok, err := nextToken()
				if err != nil {
					return NullStyle, err
				}
				if !ok {
					break
				}
				if next.Name == "whitespace" && len(parenthesis) == 0 {
					break
				}
				valueText.WriteString(next.Value)
				switch next.Name {
				case "round_start", "square_start", "curly_start":
					parenthesis = append(parenthesis, next.Value)
				case "round_end", "square_end", "curly_end":
					if len(parenthesis) > 0 {
						parenthesis = parenthesis[:len(parenthesis)-1]
					}
					if len(parenthesis) == 0 {
						goto valueDone
					}
				}
			}
		valueDone:
			styleStream.setExpect(styleStream.initialExpect)
			meta[key] = valueText.String()

		case "color":
			parsed, err := txcolor.ParseColor(tokenValue)
			if err != nil {
				return NullStyle, err
			}
			if isBackground {
				background = &parsed
			} else {
				color = &parsed
			}

		case "token":
			switch {
			case tokenValue == "link":
				if _, ok := meta["link"]; !ok {
					meta["link"] = ""
				}
			case tokenValue == "on":
				isBackground = true
			case tokenValue == "auto":
				automatic := txcolor.Automatic()
				if isBackground {
					background = &automatic
				} else {
					color = &automatic
				}
			case tokenValue == "not":
				styleState = false
			default:
				if _, ok := MarkupStyleNames[tokenValue]; ok {
					styles[tokenValue] = styleState
					styleState = true
				} else if fullName, ok := StyleAbbreviations[tokenValue]; ok {
					styles[fullName] = styleState
					styleState = true
				} else {
					parsed, err := txcolor.ParseColor(tokenValue)
					if err != nil {
						return NullStyle, err
					}
					if isBackground {
						background = &parsed
					} else {
						color = &parsed
					}
				}
			}

		case "percent":
			percentText := strings.TrimSuffix(tokenValue, "%")
			percentInt, err := parseIntStrict(percentText)
			if err != nil {
				return NullStyle, err
			}
			percent := float64(percentInt) / 100.0
			if isBackground {
				if background != nil {
					multiplied := background.MultiplyAlpha(percent)
					background = &multiplied
				}
			} else {
				if color != nil {
					multiplied := color.MultiplyAlpha(percent)
					color = &multiplied
				}
			}
		}
	}
styleLoopDone:

	parsedStyle := Style{Background: background, Foreground: color}
	if link, ok := meta["link"]; ok {
		delete(meta, "link")
		if text, ok := link.(string); ok {
			parsedStyle.Link = &text
		}
	}
	for name, value := range styles {
		v := value
		switch name {
		case "bold":
			parsedStyle.Bold = &v
		case "dim":
			parsedStyle.Dim = &v
		case "italic":
			parsedStyle.Italic = &v
		case "underline":
			parsedStyle.Underline = &v
		case "underline2":
			parsedStyle.Underline2 = &v
		case "reverse":
			parsedStyle.Reverse = &v
		case "strike":
			parsedStyle.Strike = &v
		case "blink":
			parsedStyle.Blink = &v
		}
	}
	if len(meta) > 0 {
		parsedStyle = parsedStyle.Add(StyleFromMeta(meta))
	}
	return parsedStyle, nil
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
		return "None"
	case bool:
		if v {
			return "True"
		}
		return "False"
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

// markupStyleSpanStyle converts a base style argument (string or Style) into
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

// markupSpanStyleFromString normalizes a style string for a Span, matching
// Python's span style strings.
func markupSpanStyleFromString(style string) string { return style }

// ToContent converts markup to Content (Python's markup.to_content).
//
// style is an optional base style: a string, a Style, or nil.
// templateVariables is an optional mapping of string.Template variables.
//
// A *MarkupError is returned if the markup is invalid.
func ToContent(markup string, style any, templateVariables map[string]any) (*Content, error) {
	content, err := toContent(markup, style, templateVariables)
	if err != nil {
		if _, ok := err.(*txcsstokenizer.UnexpectedEnd); ok {
			return nil, NewMarkupError("Unexpected end of markup; are you missing a closing square bracket?")
		}
		return nil, NewMarkupError(err.Error())
	}
	return content, nil
}

// toContent is the internal implementation of ToContent (Python's
// _to_content).
func toContent(markup string, style any, templateVariables map[string]any) (*Content, error) {
	tokens, err := markupTokenize(newMarkupTokenizer(), markup, txcsstypes.CSSLocation{Path: "inline", Variable: ""})
	if err != nil {
		return nil, err
	}

	var text strings.Builder
	type styleStackEntry struct {
		position      int
		tagBody       string
		normalizedTag string
	}
	var styleStack []styleStackEntry
	var spans []Span

	position := 0
	processText := func(value string) string { return value }
	if templateVariables != nil {
		processText = func(value string) string {
			if strings.Contains(value, "$") {
				return markupSafeSubstitute(value, templateVariables)
			}
			return value
		}
	}

	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		switch token.Name {
		case "text":
			value := processText(strings.ReplaceAll(token.Value, `\[`, `[`))
			text.WriteString(value)
			position += utf8.RuneCountInString(value)

		case "open_tag":
			var tagText strings.Builder
			eof := false
			containsText := false
			for index++; index < len(tokens); index++ {
				inner := tokens[index]
				if inner.Name == "end_tag" {
					break
				}
				if inner.Name == "text" {
					containsText = true
				} else if inner.Name == "eof" {
					eof = true
				}
				tagText.WriteString(inner.Value)
			}
			if containsText || eof {
				// "tag" was unparsable.
				textContent := "[" + tagText.String()
				if !eof {
					textContent += "]"
				}
				text.WriteString(textContent)
				position += utf8.RuneCountInString(textContent)
			} else {
				openingTag := tagText.String()
				if strings.TrimSpace(openingTag) == "" {
					blankTag := "[" + openingTag + "]"
					text.WriteString(blankTag)
					position += utf8.RuneCountInString(blankTag)
				} else {
					styleStack = append(styleStack, styleStackEntry{
						position:      position,
						tagBody:       openingTag,
						normalizedTag: styleNormalizeMarkupTag(strings.TrimSpace(openingTag)),
					})
				}
			}

		case "open_closing_tag":
			var tagText strings.Builder
			for index++; index < len(tokens); index++ {
				inner := tokens[index]
				if inner.Name == "end_tag" {
					break
				}
				tagText.WriteString(inner.Value)
			}
			closingTag := strings.TrimSpace(tagText.String())
			normalizedClosingTag := styleNormalizeMarkupTag(closingTag)
			if normalizedClosingTag != "" {
				found := false
				for offset := 1; offset <= len(styleStack); offset++ {
					entry := styleStack[len(styleStack)-offset]
					if entry.normalizedTag == normalizedClosingTag {
						styleStack = append(styleStack[:len(styleStack)-offset], styleStack[len(styleStack)-offset+1:]...)
						if entry.position != position {
							spans = append(spans, Span{Start: entry.position, End: position, Style: entry.tagBody})
						}
						found = true
						break
					}
				}
				if !found {
					return nil, NewMarkupError(fmt.Sprintf("closing tag '[/%s]' does not match any open tag", closingTag))
				}
			} else {
				if len(styleStack) == 0 {
					return nil, NewMarkupError("auto closing tag ('[/]') has nothing to close")
				}
				entry := styleStack[len(styleStack)-1]
				styleStack = styleStack[:len(styleStack)-1]
				if entry.position != position {
					spans = append(spans, Span{Start: entry.position, End: position, Style: entry.tagBody})
				}
			}
		}
	}

	contentText := text.String()
	textLength := utf8.RuneCountInString(contentText)
	if len(styleStack) > 0 && textLength > 0 {
		for i := len(styleStack) - 1; i >= 0; i-- {
			entry := styleStack[i]
			if entry.position != textLength {
				spans = append(spans, Span{Start: entry.position, End: textLength, Style: entry.tagBody})
			}
		}
	}
	// Reverse spans, then stable sort by start offset (Python: spans.reverse();
	// spans.sort(key=itemgetter(0))).
	for i, j := 0, len(spans)-1; i < j; i, j = i+1, j-1 {
		spans[i], spans[j] = spans[j], spans[i]
	}
	sortSpansByStart(spans)

	if styleValue, ok := markupStyleValue(style); ok && textLength > 0 {
		spans = append([]Span{{Start: 0, End: textLength, Style: styleValue}}, spans...)
	}
	return NewContent(contentText, WithContentSpans(spans...)), nil
}

// sortSpansByStart stably sorts spans by their Start offset.
func sortSpansByStart(spans []Span) {
	for i := 1; i < len(spans); i++ {
		current := spans[i]
		j := i - 1
		for j >= 0 && spans[j].Start > current.Start {
			spans[j+1] = spans[j]
			j--
		}
		spans[j+1] = current
	}
}

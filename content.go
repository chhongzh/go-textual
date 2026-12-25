package textual

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txrender "github.com/chhongzh/go-textualize/render"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// StyleOrString is a style value: either a textual Style (or *Style) or a
// string containing a style definition (Python's `Style | str`).
type StyleOrString = any

// ANSIDefaultStyle is a Style for ANSI default background and foreground
// (Python's ANSI_DEFAULT).
var ANSIDefaultStyle = func() Style {
	background := txcolor.Color{R: 0, G: 0, B: 0, A: 0, ANSI: txcolor.ANSIIndex{Set: true, Index: -1}}
	foreground := background
	return Style{Background: &background, Foreground: &foreground}
}()

// TransparentStyle is a null style (Python's TRANSPARENT_STYLE).
var TransparentStyle = NullStyle

// ---------------------------------------------------------------------------
// String helpers (Python str semantics, rune based)
// ---------------------------------------------------------------------------

// contentIsSpace reports whether r is whitespace according to Python's
// str.isspace() / regex \s. Go's unicode.IsSpace misses the file, group,
// record and unit separators (U+001C..U+001F) which Python treats as space.
func contentIsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// contentStripControlCodes removes control codes from text (Python's
// _strip_control_codes: bell, backspace, vertical tab, form feed and carriage
// return are removed).
func contentStripControlCodes(text string) string {
	if !strings.ContainsAny(text, "\a\b\v\f\r") {
		return text
	}
	var builder strings.Builder
	builder.Grow(len(text))
	for _, r := range text {
		switch r {
		case 7, 8, 11, 12, 13:
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

// contentRuneCount returns the number of Unicode code points in text
// (Python's len(str)).
func contentRuneCount(text string) int {
	return utf8.RuneCountInString(text)
}

// contentRuneSlice returns text[start:stop] using Python slice semantics
// (negative indices count from the end, out-of-range indices are clamped).
func contentRuneSlice(text string, start, stop int) string {
	runes := []rune(text)
	length := len(runes)
	if start < 0 {
		start += length
		if start < 0 {
			start = 0
		}
	} else if start > length {
		start = length
	}
	if stop < 0 {
		stop += length
		if stop < 0 {
			stop = 0
		}
	} else if stop > length {
		stop = length
	}
	if stop <= start {
		return ""
	}
	return string(runes[start:stop])
}

// contentByteIndexToRune converts a byte offset into text to a rune offset.
func contentByteIndexToRune(text string, byteIndex int) int {
	if byteIndex <= 0 {
		return 0
	}
	if byteIndex >= len(text) {
		return utf8.RuneCountInString(text)
	}
	return utf8.RuneCountInString(text[:byteIndex])
}

// contentFloorDiv computes Python's floor division a // 2.
func contentFloorDiv(a int) int {
	q := a / 2
	if a%2 != 0 && a < 0 {
		q--
	}
	return q
}

// contentTrimRightWhitespaceCount returns the number of trailing runes that
// Python's `re.search(r"\s+$", text)` would match (the trailing whitespace
// run at the end of the text).
func contentTrimRightWhitespaceCount(text string) int {
	runes := []rune(text)
	count := 0
	for index := len(runes) - 1; index >= 0; index-- {
		if !contentIsSpace(runes[index]) {
			break
		}
		count++
	}
	return count
}

// contentSplitLines mirrors Python's str.splitlines() (without line endings).
func contentSplitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	runes := []rune(text)
	lines := make([]string, 0, 4)
	start := 0
	for index := 0; index < len(runes); index++ {
		switch runes[index] {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, '\u2028', '\u2029':
			lines = append(lines, string(runes[start:index]))
			start = index + 1
		case '\r':
			lines = append(lines, string(runes[start:index]))
			if index+1 < len(runes) && runes[index+1] == '\n' {
				index++
			}
			start = index + 1
		}
	}
	if start < len(runes) {
		lines = append(lines, string(runes[start:]))
	}
	return lines
}

// contentSplitWhitespace mirrors Python's str.split() with no arguments.
func contentSplitWhitespace(text string) []string {
	runes := []rune(text)
	words := make([]string, 0)
	position := 0
	for position < len(runes) {
		for position < len(runes) && contentIsSpace(runes[position]) {
			position++
		}
		if position >= len(runes) {
			break
		}
		start := position
		for position < len(runes) && !contentIsSpace(runes[position]) {
			position++
		}
		words = append(words, string(runes[start:position]))
	}
	return words
}

// contentTrimWhitespace mirrors Python's str.strip() / str.rstrip().
func contentTrimWhitespace(text string) string {
	return strings.TrimFunc(text, contentIsSpace)
}

func contentRTrimWhitespace(text string) string {
	return strings.TrimRightFunc(text, contentIsSpace)
}

// contentRStrip mirrors Python's str.rstrip(chars). When chars is empty, no
// characters are stripped; when chars is omitted the caller should use
// contentRTrimWhitespace.
func contentRStrip(text, chars string) string {
	if chars == "" {
		return text
	}
	return strings.TrimRightFunc(text, func(r rune) bool {
		return strings.ContainsRune(chars, r)
	})
}

// contentExpandTabs mirrors Python's str.expandtabs(tabSize).
func contentExpandTabs(text string, tabSize int) string {
	if !strings.ContainsRune(text, '\t') {
		return text
	}
	var builder strings.Builder
	builder.Grow(len(text))
	column := 0
	for _, r := range text {
		switch r {
		case '\t':
			if tabSize > 0 {
				spaces := tabSize - (column % tabSize)
				builder.WriteString(strings.Repeat(" ", spaces))
				column += spaces
			}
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

// ---------------------------------------------------------------------------
// Style helpers
// ---------------------------------------------------------------------------

// contentStyleTruthy mirrors Python's `bool(style)` for `Style | str`.
func contentStyleTruthy(style StyleOrString) bool {
	switch value := style.(type) {
	case nil:
		return false
	case string:
		return value != ""
	case Style:
		return !value.IsNull()
	case *Style:
		return value != nil && !value.IsNull()
	}
	return true
}

// contentResolveStyle converts a StyleOrString to a Style, parsing strings
// and returning the null style on failure.
func contentResolveStyle(style StyleOrString) Style {
	switch value := style.(type) {
	case Style:
		return value
	case *Style:
		if value != nil {
			return *value
		}
		return NullStyle
	case string:
		parsed, err := ParseStyle(value)
		if err != nil {
			return NullStyle
		}
		return parsed
	case nil:
		return NullStyle
	}
	return NullStyle
}

// contentStyleString mirrors Python's str(style) / f"{style}" for Style | str.
func contentStyleString(style StyleOrString) string {
	switch value := style.(type) {
	case string:
		return value
	case Style:
		return value.String()
	case *Style:
		if value == nil {
			return ""
		}
		return value.String()
	case nil:
		return ""
	}
	return fmt.Sprint(style)
}

// contentDefaultGetStyle is the default style parser used when rendering:
// Style instances are returned unchanged, strings are parsed with Style.parse
// and parsing errors resolve to the null style (Python's default _get_style).
func contentDefaultGetStyle(style StyleOrString) Style {
	switch value := style.(type) {
	case Style:
		return value
	case *Style:
		if value != nil {
			return *value
		}
		return NullStyle
	}
	if style == nil {
		return NullStyle
	}
	parsed, err := ParseStyle(fmt.Sprint(style))
	if err != nil {
		return NullStyle
	}
	return parsed
}

// contentSpanStyleEqual compares two span styles using Style equality for
// Style values (Style contains a map and is not comparable with ==).
func contentSpanStyleEqual(a, b StyleOrString) bool {
	switch left := a.(type) {
	case nil:
		return b == nil
	case string:
		right, ok := b.(string)
		return ok && left == right
	case Style:
		switch right := b.(type) {
		case Style:
			return left.Equal(right)
		case *Style:
			return right != nil && left.Equal(*right)
		}
		return false
	case *Style:
		switch right := b.(type) {
		case Style:
			return left != nil && left.Equal(right)
		case *Style:
			if left == nil || right == nil {
				return left == nil && right == nil
			}
			return left.Equal(*right)
		}
		return false
	}
	return reflect.DeepEqual(a, b)
}

// contentSpansEqual compares two span slices for equality.
func contentSpansEqual(a, b []Span) bool {
	return slices.EqualFunc(a, b, func(left, right Span) bool {
		return left.Start == right.Start && left.End == right.End && contentSpanStyleEqual(left.Style, right.Style)
	})
}

// contentRulesString reads a string rule from a RulesMap with a default.
func contentRulesString(rules txcss.RulesMap, key, defaultValue string) string {
	if rules == nil {
		return defaultValue
	}
	value, ok := rules[key]
	if !ok || value == nil {
		return defaultValue
	}
	if text, ok := value.(string); ok {
		return text
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.String {
		return rv.String()
	}
	return defaultValue
}

// contentRulesInt reads an integer rule from a RulesMap with a default.
func contentRulesInt(rules txcss.RulesMap, key string, defaultValue int) int {
	if rules == nil {
		return defaultValue
	}
	value, ok := rules[key]
	if !ok || value == nil {
		return defaultValue
	}
	switch number := value.(type) {
	case int:
		return number
	case int8:
		return int(number)
	case int16:
		return int(number)
	case int32:
		return int(number)
	case int64:
		return int(number)
	case uint:
		return int(number)
	case uint8:
		return int(number)
	case uint16:
		return int(number)
	case uint32:
		return int(number)
	case uint64:
		if number > uint64(math.MaxInt) {
			return math.MaxInt
		}
		return int(number)
	case float64:
		return int(number)
	case float32:
		return int(number)
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value := rv.Uint()
		if value > uint64(math.MaxInt) {
			return math.MaxInt
		}
		return int(value)
	case reflect.Float32, reflect.Float64:
		return int(rv.Float())
	}
	return defaultValue
}

// ---------------------------------------------------------------------------
// Span
// ---------------------------------------------------------------------------

// Span is a style applied to a range of character offsets (Python's Span
// NamedTuple).
type Span struct {
	// Start is the start offset (inclusive, in characters).
	Start int
	// End is the end offset (exclusive, in characters).
	End int
	// Style is the style applied to the span: a Style (or *Style) or a string
	// style definition.
	Style StyleOrString
}

// NewSpan creates a Span.
func NewSpan(start, end int, style StyleOrString) Span {
	return Span{Start: start, End: end, Style: style}
}

// Extend extends the span by the given number of cells (Python's
// Span.extend).
func (s Span) Extend(cells int) Span {
	if cells != 0 {
		return Span{Start: s.Start, End: s.End + cells, Style: s.Style}
	}
	return s
}

// shift shifts a span a given distance (Python's Span._shift). The start
// offset is clamped to 0; the end offset is not clamped.
func (s Span) shift(distance int) Span {
	if distance < 0 {
		start := s.Start + distance
		if start < 0 {
			start = 0
		}
		return Span{Start: start, End: s.End + distance, Style: s.Style}
	}
	return Span{Start: s.Start + distance, End: s.End + distance, Style: s.Style}
}

// ---------------------------------------------------------------------------
// Content options
// ---------------------------------------------------------------------------

type contentOptions struct {
	spans             []Span
	cellLength        *int
	stripControlCodes bool
}

// ContentOption configures a Content created with NewContent (the Go
// equivalent of the optional constructor arguments of Python's Content).
type ContentOption func(*contentOptions)

// WithContentSpans sets the spans of a new Content.
func WithContentSpans(spans ...Span) ContentOption {
	return func(options *contentOptions) {
		options.spans = append([]Span(nil), spans...)
	}
}

// WithContentCellLength sets a known cell length for a new Content.
func WithContentCellLength(cellLength int) ContentOption {
	return func(options *contentOptions) {
		value := cellLength
		options.cellLength = &value
	}
}

// WithContentCellLengthPtr sets a known cell length (or nil for unknown).
func WithContentCellLengthPtr(cellLength *int) ContentOption {
	return func(options *contentOptions) {
		if cellLength == nil {
			options.cellLength = nil
			return
		}
		value := *cellLength
		options.cellLength = &value
	}
}

// WithContentStripControlCodes controls whether control codes are stripped
// from the text (default true).
func WithContentStripControlCodes(strip bool) ContentOption {
	return func(options *contentOptions) {
		options.stripControlCodes = strip
	}
}

// ---------------------------------------------------------------------------
// Content
// ---------------------------------------------------------------------------

// contentHeightCacheKey is the cache key of Content.GetHeight.
type contentHeightCacheKey struct {
	width    int
	overflow string
	noWrap   bool
}

// contentSplitCacheKey is the cache key of Content.Split.
type contentSplitCacheKey struct {
	separator        string
	includeSeparator bool
	allowBlank       bool
}

// contentDividedSpan is a span and the line range it covers, as returned by
// Content.divideSpans.
type contentDividedSpan struct {
	span      Span
	startLine int
	endLine   int
}

// Content is text content with marked up spans.
//
// This object can be considered immutable, although it might update its
// internal state (caches) in a way that is consistent with immutability.
type Content struct {
	text  string
	spans []Span

	cellLength *int // nil means "calculate on demand" (Python's None)

	markupCache       *string
	optimalWidthCache *int
	minimalWidthCache *int

	heightCacheKey   contentHeightCacheKey
	heightCacheValid bool
	heightCache      int

	divideCache *txpycompat.FIFOCache[string, []contentDividedSpan]
	splitCache  *txpycompat.FIFOCache[contentSplitCacheKey, []*Content]

	// simplified is true if there are 1 or 0 spans (can't be simplified).
	simplified bool
}

// emptyContent is the shared empty Content instance (Python's EMPTY_CONTENT).
var emptyContent = newContent("", nil, nil, true)

// EmptyContent gets an empty (blank) Content (Python's Content.empty()).
func EmptyContent() *Content {
	return emptyContent
}

// Empty gets an empty (blank) Content (Python's Content.empty classmethod).
func (Content) Empty() *Content {
	return emptyContent
}

// newContent constructs a Content, mirroring Content.__init__.
func newContent(text string, spans []Span, cellLength *int, stripControlCodes bool) *Content {
	if stripControlCodes && text != "" {
		text = contentStripControlCodes(text)
	}
	var spanCopy []Span
	if spans != nil {
		spanCopy = make([]Span, len(spans))
		copy(spanCopy, spans)
	}
	content := &Content{
		text:       text,
		spans:      spanCopy,
		simplified: len(spanCopy) <= 1,
	}
	if cellLength != nil {
		value := *cellLength
		content.cellLength = &value
	}
	return content
}

// NewContent creates a Content object (Python's Content.__init__).
//
// Optional arguments are supplied with ContentOption values:
//
//	NewContent("hello", WithContentSpans(Span{Start: 0, End: 5, Style: "bold"}))
//	NewContent("hello", WithContentCellLength(5), WithContentStripControlCodes(false))
func NewContent(text string, opts ...ContentOption) *Content {
	options := contentOptions{stripControlCodes: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	return newContent(text, options.spans, options.cellLength, options.stripControlCodes)
}

// String returns the text of the Content (Python's __str__).
func (c *Content) String() string {
	if c == nil {
		return ""
	}
	return c.text
}

// Plain gets the text as a single string (Python's plain property).
func (c *Content) Plain() string {
	return c.text
}

// Len returns the number of characters (runes) in the content (Python's
// __len__).
func (c *Content) Len() int {
	return contentRuneCount(c.text)
}

// Bool reports whether the content is non-empty (Python's __bool__).
func (c *Content) Bool() bool {
	return c.text != ""
}

// Hash returns a hash of the text (Python's __hash__).
func (c *Content) Hash() uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(c.text))
	return hasher.Sum64()
}

// isRegular checks if the content is regular (span.End > span.Start for all
// spans). This is a debugging aid (Python's _is_regular).
func (c *Content) isRegular() bool {
	for _, span := range c.spans {
		if span.End <= span.Start {
			return false
		}
	}
	return true
}

// Spans returns a sequence of spans used to markup regions of the content
// (Python's spans property).
//
// Warning: the returned slice shares the internal storage. Do not mutate it.
func (c *Content) Spans() []Span {
	if c.spans == nil {
		return []Span{}
	}
	return c.spans
}

// CellLength returns the cell length of the content (Python's cell_length
// property). The value is calculated on demand.
func (c *Content) CellLength() int {
	if c.cellLength == nil {
		value := richcells.CellLen(c.text)
		c.cellLength = &value
	}
	return *c.cellLength
}

// WithoutSpans returns the content with no spans (Python's without_spans
// property).
func (c *Content) WithoutSpans() *Content {
	if len(c.spans) > 0 {
		return newContent(c.text, nil, c.cellLength, false)
	}
	return c
}

// FirstLine returns the first line of the content (Python's first_line
// property).
func (c *Content) FirstLine() *Content {
	newlineIndex := strings.IndexByte(c.text, '\n')
	if newlineIndex < 0 {
		return c
	}
	return c.Slice(0, utf8.RuneCountInString(c.text[:newlineIndex]))
}

// Markup gets the content markup that would create this Content instance
// (Python's markup cached property). This is essentially the inverse of
// ContentFromMarkup.
func (c *Content) Markup() string {
	if c.markupCache != nil {
		return *c.markupCache
	}
	type markupSpan struct {
		offset  int
		closing bool
		style   StyleOrString
	}
	plain := c.Plain()
	markupSpans := make([]markupSpan, 0, len(c.spans)*2+2)
	markupSpans = append(markupSpans, markupSpan{0, false, nil})
	for _, span := range c.spans {
		markupSpans = append(markupSpans, markupSpan{span.Start, false, span.Style})
	}
	for _, span := range c.spans {
		markupSpans = append(markupSpans, markupSpan{span.End, true, span.Style})
	}
	markupSpans = append(markupSpans, markupSpan{contentRuneCount(plain), true, nil})
	sort.SliceStable(markupSpans, func(i, j int) bool {
		if markupSpans[i].offset != markupSpans[j].offset {
			return markupSpans[i].offset < markupSpans[j].offset
		}
		return !markupSpans[i].closing && markupSpans[j].closing
	})
	var output strings.Builder
	position := 0
	for _, span := range markupSpans {
		if span.offset > position {
			output.WriteString(contentEscapeMarkup(contentRuneSlice(plain, position, span.offset)))
			position = span.offset
		}
		if contentStyleTruthy(span.style) {
			styleText := contentStyleString(span.style)
			if span.closing {
				output.WriteString("[/")
				output.WriteString(styleText)
				output.WriteString("]")
			} else {
				output.WriteString("[")
				output.WriteString(styleText)
				output.WriteString("]")
			}
		}
	}
	markup := output.String()
	c.markupCache = &markup
	return markup
}

// contentMarkupEscapeRe is the regex of textual.markup.escape. Note that the
// pattern matches a complete tag-like sequence (ending in "]"), so partial
// tags such as "[re" are left unchanged.
var contentMarkupEscapeRe = regexp.MustCompile(`(\\*)(\[[a-z#/@][^[]*?])`)

// contentEscapeMarkup escapes text so that it won't be interpreted as markup
// (Python's textual.markup.escape).
func contentEscapeMarkup(markup string) string {
	result := contentMarkupEscapeRe.ReplaceAllStringFunc(markup, func(match string) string {
		groups := contentMarkupEscapeRe.FindStringSubmatch(match)
		if len(groups) < 3 {
			return match
		}
		backslashes, text := groups[1], groups[2]
		return backslashes + backslashes + `\` + text
	})
	if strings.HasSuffix(result, `\`) && !strings.HasSuffix(result, `\\`) {
		return result + `\`
	}
	return result
}

// ContentFromText constructs content from Text or str (Python's
// Content.from_text). If the argument is already Content, it is returned
// unmodified.
//
// markup is optional and defaults to true. When true, str values are parsed
// as markup; otherwise they are considered literals.
func ContentFromText(markupContentOrText any, markup ...bool) (*Content, error) {
	useMarkup := true
	if len(markup) > 0 {
		useMarkup = markup[0]
	}
	switch value := markupContentOrText.(type) {
	case *Content:
		return value, nil
	case Content:
		copied := value
		return &copied, nil
	case string:
		if useMarkup {
			return ContentFromMarkup(value)
		}
		return NewContent(value), nil
	case *richcore.Text:
		return ContentFromRichText(value)
	}
	return nil, errors.New("this method expects a str, a Text instance, or a Content instance")
}

// RichTextOption configures ContentFromRichText.
type RichTextOption func(*richTextOptions)

type richTextOptions struct {
	console *richconsole.Console
	ctx     context.Context
}

// WithRichTextConsole supplies the Rich Console used to resolve style names
// and ANSI themes.
func WithRichTextConsole(console *richconsole.Console) RichTextOption {
	return func(options *richTextOptions) { options.console = console }
}

// WithRichTextContext supplies a context carrying the active app (Python's
// active_app context variable).
func WithRichTextContext(ctx context.Context) RichTextOption {
	return func(options *richTextOptions) { options.ctx = ctx }
}

// ContentFromMarkup creates content from markup, optionally combined with
// template variables (Python's Content.from_markup).
//
// If markup is already a Content instance, it will be returned unmodified
// (an error is returned if variables are also supplied).
func ContentFromMarkup(markup any, variables ...map[string]any) (*Content, error) {
	var templateVariables map[string]any
	if len(variables) > 0 {
		templateVariables = variables[0]
	}
	switch value := markup.(type) {
	case *Content:
		if len(templateVariables) > 0 {
			return nil, errors.New("a literal string is require to substitute variables")
		}
		return value, nil
	case Content:
		if len(templateVariables) > 0 {
			return nil, errors.New("a literal string is require to substitute variables")
		}
		copied := value
		return &copied, nil
	case string:
		value = contentStripControlCodes(value)
		if !strings.Contains(value, "[") && len(templateVariables) == 0 {
			return NewContent(value), nil
		}
		var vars map[string]any
		if len(templateVariables) > 0 {
			vars = templateVariables
		}
		return ToContent(value, "", vars)
	}
	return nil, errors.New("a literal string is require to substitute variables")
}

// ContentFromRichText creates equivalent Visual Content for str or Rich Text
// (Python's Content.from_rich_text).
//
// text may be a string (parsed as Rich console markup) or a *richcore.Text.
// console is optional; when omitted the active app's console (if available
// through the context) is used.
func ContentFromRichText(text any, opts ...RichTextOption) (*Content, error) {
	options := richTextOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	var richText *richcore.Text
	switch value := text.(type) {
	case string:
		parsed, err := richcore.TextFromMarkup(value)
		if err != nil {
			return nil, err
		}
		richText = parsed
	case *richcore.Text:
		richText = value
	default:
		return nil, errors.New("ContentFromRichText expects a str or *richcore.Text")
	}

	getStyle := richTextGetStyle(options)
	var spans []Span
	if richSpans := richText.Spans(); len(richSpans) > 0 {
		spans = richTextContentSpans(richSpans, getStyle, richTextTheme(options.ctx))
	}

	content := newContent(richText.Plain(), spans, nil, true)
	if baseStyle := richText.Style(); richTextStyleTruthy(baseStyle) {
		var theme *richcolor.TerminalTheme
		if _, isString := baseStyle.(string); !isString {
			theme = richTextTheme(options.ctx)
		}
		if converted := richTextBaseStyle(baseStyle, theme); converted != nil {
			content = content.StylizeBefore(converted)
		}
	}
	return content, nil
}

// richTextGetStyle returns the style lookup used by ContentFromRichText,
// preferring the explicit console and otherwise the active app's console.
func richTextGetStyle(options richTextOptions) func(any) richstyle.Style {
	console := options.console
	if console == nil {
		if app := richTextActiveApp(options.ctx); app != nil {
			console = richTextAppConsole(app)
		}
	}
	if console != nil {
		return func(style any) richstyle.Style { return console.GetStyle(style) }
	}
	return richTextDefaultGetStyle
}

// richTextDefaultGetStyle resolves a Rich style without a console.
func richTextDefaultGetStyle(style any) richstyle.Style {
	switch value := style.(type) {
	case richstyle.Style:
		return value
	case *richstyle.Style:
		if value != nil {
			return *value
		}
		return richstyle.NullStyle()
	case string:
		parsed, err := richstyle.ParseStyle(value)
		if err != nil {
			return richstyle.NullStyle()
		}
		return parsed
	}
	return richstyle.NullStyle()
}

// richTextTheme returns the ANSI theme for the active app, if any.
func richTextTheme(ctx context.Context) *richcolor.TerminalTheme {
	if app := richTextActiveApp(ctx); app != nil {
		return richTextAppAnsiTheme(app)
	}
	return nil
}

// richTextContentSpans converts Rich Text spans into Content spans.
func richTextContentSpans(richSpans []richcore.Span, getStyle func(any) richstyle.Style, theme *richcolor.TerminalTheme) []Span {
	spans := make([]Span, 0, len(richSpans))
	for _, richSpan := range richSpans {
		spans = append(spans, Span{
			Start: richSpan.Start,
			End:   richSpan.End,
			Style: richTextSpanStyle(richSpan.Style, getStyle, theme),
		})
	}
	return spans
}

// richTextSpanStyle converts a Rich span style into a Content style.
func richTextSpanStyle(richStyle any, getStyle func(any) richstyle.Style, theme *richcolor.TerminalTheme) Style {
	if styleName, ok := richStyle.(string); ok {
		return StyleFromRichStyle(getStyle(styleName), theme)
	}
	switch value := richStyle.(type) {
	case richstyle.Style:
		return StyleFromRichStyle(value, theme)
	case *richstyle.Style:
		if value != nil {
			return StyleFromRichStyle(*value, theme)
		}
	}
	return NullStyle
}

// richTextBaseStyle converts a Rich Text base style into a Content style
// value (Style, *Style or string), returning nil when there is none.
func richTextBaseStyle(baseStyle any, theme *richcolor.TerminalTheme) any {
	if styleName, ok := baseStyle.(string); ok {
		return styleName
	}
	switch value := baseStyle.(type) {
	case richstyle.Style:
		return StyleFromRichStyle(value, theme)
	case *richstyle.Style:
		if value != nil {
			return StyleFromRichStyle(*value, theme)
		}
	}
	return nil
}

// richTextStyleTruthy mirrors Python's `if text.style:` for a Rich Text base
// style (str | richstyle.Style | nil).
func richTextStyleTruthy(style any) bool {
	switch value := style.(type) {
	case nil:
		return false
	case string:
		return value != ""
	case richstyle.Style:
		return !value.IsNull()
	case *richstyle.Style:
		return value != nil && !value.IsNull()
	}
	return true
}

// richTextActiveApp returns the active app from ctx (if any).
func richTextActiveApp(ctx context.Context) any {
	if ctx == nil {
		return nil
	}
	app, ok := txappctx.ActiveApp.Get(ctx)
	if !ok {
		return nil
	}
	return app
}

// richTextAppConsole extracts the console from an app-like value.
func richTextAppConsole(app any) *richconsole.Console {
	if app == nil {
		return nil
	}
	switch value := app.(type) {
	case interface{ Console() *richconsole.Console }:
		return value.Console()
	case interface{ GetConsole() *richconsole.Console }:
		return value.GetConsole()
	}
	return nil
}

// richTextAppAnsiTheme extracts the ANSI terminal theme from an app-like
// value.
func richTextAppAnsiTheme(app any) *richcolor.TerminalTheme {
	if app == nil {
		return nil
	}
	switch value := app.(type) {
	case interface {
		AnsiTheme() *richcolor.TerminalTheme
	}:
		return value.AnsiTheme()
	case interface {
		ANSITheme() *richcolor.TerminalTheme
	}:
		return value.ANSITheme()
	case interface {
		AnsiTheme() richcolor.TerminalTheme
	}:
		theme := value.AnsiTheme()
		return &theme
	}
	return nil
}

// ContentStyled creates a Content instance from text and an optional style
// (Python's Content.styled).
func ContentStyled(text string, style StyleOrString, opts ...ContentOption) *Content {
	if text == "" {
		return emptyContent
	}
	var spans []Span
	if contentStyleTruthy(style) {
		spans = []Span{{Start: 0, End: contentRuneCount(text), Style: style}}
	}
	options := contentOptions{
		spans:             spans,
		stripControlCodes: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	return newContent(text, options.spans, options.cellLength, options.stripControlCodes)
}

// ContentBlank gets a Content instance consisting of spaces (Python's
// Content.blank).
func ContentBlank(width int, style ...StyleOrString) *Content {
	if width == 0 {
		return emptyContent
	}
	text := ""
	if width > 0 {
		text = strings.Repeat(" ", width)
	}
	var spans []Span
	if len(style) > 0 && contentStyleTruthy(style[0]) {
		spans = []Span{{Start: 0, End: width, Style: style[0]}}
	}
	cellLength := width
	return newContent(text, spans, &cellLength, true)
}

// ContentTuple is a (text, style) part for ContentAssemble.
type ContentTuple struct {
	Text  string
	Style StyleOrString
}

// ContentAssembleOption configures ContentAssemble.
type ContentAssembleOption func(*contentAssembleOptions)

type contentAssembleOptions struct {
	end               string
	stripControlCodes bool
}

// WithAssembleEnd sets an optional end to the assembled Content.
func WithAssembleEnd(end string) ContentAssembleOption {
	return func(options *contentAssembleOptions) { options.end = end }
}

// WithAssembleStripControlCodes controls whether control codes are stripped
// from the assembled content (default true).
func WithAssembleStripControlCodes(strip bool) ContentAssembleOption {
	return func(options *contentAssembleOptions) { options.stripControlCodes = strip }
}

// ContentAssemble constructs new content from strings, content, or
// ContentTuple values of (text, style) (Python's Content.assemble).
func ContentAssemble(parts []any, opts ...ContentAssembleOption) *Content {
	options := contentAssembleOptions{stripControlCodes: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	var text strings.Builder
	var spans []Span
	position := 0
	for _, part := range parts {
		switch value := part.(type) {
		case string:
			text.WriteString(value)
			position += contentRuneCount(value)
		case ContentTuple:
			text.WriteString(value.Text)
			if contentStyleTruthy(value.Style) {
				spans = append(spans, Span{
					Start: position,
					End:   position + contentRuneCount(value.Text),
					Style: value.Style,
				})
			}
			position += contentRuneCount(value.Text)
		case *ContentTuple:
			if value == nil {
				continue
			}
			text.WriteString(value.Text)
			if contentStyleTruthy(value.Style) {
				spans = append(spans, Span{
					Start: position,
					End:   position + contentRuneCount(value.Text),
					Style: value.Style,
				})
			}
			position += contentRuneCount(value.Text)
		case *Content:
			if value == nil {
				continue
			}
			text.WriteString(value.Plain())
			for _, span := range value.Spans() {
				spans = append(spans, Span{
					Start: span.Start + position,
					End:   span.End + position,
					Style: span.Style,
				})
			}
			position += value.Len()
		case Content:
			text.WriteString(value.Plain())
			for _, span := range value.Spans() {
				spans = append(spans, Span{
					Start: span.Start + position,
					End:   span.End + position,
					Style: span.Style,
				})
			}
			position += value.Len()
		}
	}
	if options.end != "" {
		text.WriteString(options.end)
	}
	return newContent(text.String(), spans, nil, options.stripControlCodes)
}

// Simplify simplifies spans by joining contiguous spans together (Python's
// Content.simplify).
//
// Note that this modifies the Content instance in-place, which might appear
// to violate the immutability constraints, but it will not change the
// rendered output.
func (c *Content) Simplify() *Content {
	if len(c.spans) == 0 || c.simplified {
		return c
	}
	lastSpan := Span{Start: -1, End: -1, Style: ""}
	newSpans := make([]Span, 0, len(c.spans))
	changed := false
	for _, span := range c.spans {
		if span.Start == lastSpan.End && contentSpanStyleEqual(span.Style, lastSpan.Style) && len(newSpans) > 0 {
			merged := Span{Start: lastSpan.Start, End: span.End, Style: span.Style}
			newSpans[len(newSpans)-1] = merged
			lastSpan = merged
			changed = true
		} else {
			newSpans = append(newSpans, span)
			lastSpan = span
		}
	}
	if changed {
		c.spans = newSpans
	}
	c.simplified = true
	return c
}

// AddSpans adds spans to this Content instance (Python's Content.add_spans).
func (c *Content) AddSpans(spans []Span) *Content {
	if len(spans) > 0 {
		combined := make([]Span, 0, len(c.spans)+len(spans))
		combined = append(combined, c.spans...)
		combined = append(combined, spans...)
		return newContent(c.text, combined, c.cellLength, false)
	}
	return c
}

// Equal compares text only, so that markup doesn't affect sorting (Python's
// __eq__). other may be a string, *Content or Content.
func (c *Content) Equal(other any) bool {
	switch value := other.(type) {
	case string:
		return c.Plain() == value
	case *Content:
		return value != nil && c.Plain() == value.Plain()
	case Content:
		return c.Plain() == value.Plain()
	}
	return false
}

// Less compares content by plain text (Python's __lt__). other may be a
// string, *Content or Content.
func (c *Content) Less(other any) bool {
	switch value := other.(type) {
	case string:
		return c.Plain() < value
	case *Content:
		return value != nil && c.Plain() < value.Plain()
	case Content:
		return c.Plain() < value.Plain()
	}
	return false
}

// Compare compares content by plain text, returning -1, 0 or 1. It completes
// Python's total_ordering (<=, >, >=) derived from __eq__ and __lt__.
func (c *Content) Compare(other any) int {
	switch value := other.(type) {
	case string:
		return strings.Compare(c.Plain(), value)
	case *Content:
		if value == nil {
			return 1
		}
		return strings.Compare(c.Plain(), value.Plain())
	case Content:
		return strings.Compare(c.Plain(), value.Plain())
	}
	return 0
}

// IsSame compares this Content to another Content. Two Content objects are
// the same if their text and spans match (Python's Content.is_same).
func (c *Content) IsSame(content *Content) bool {
	if c == content {
		return true
	}
	if content == nil {
		return false
	}
	if c.Plain() != content.Plain() {
		return false
	}
	return contentSpansEqual(c.spans, content.spans)
}

// GetOptimalWidth gets the optimal width of the Visual to display its
// content (Python's Content.get_optimal_width).
func (c *Content) GetOptimalWidth(rules txcss.RulesMap, _ int) int {
	var width int
	if c.optimalWidthCache == nil {
		for index, line := range strings.Split(c.Plain(), "\n") {
			lineLength := richcells.CellLen(line)
			if index == 0 || lineLength > width {
				width = lineLength
			}
		}
		value := width
		c.optimalWidthCache = &value
	} else {
		width = *c.optimalWidthCache
	}
	return width + contentRulesInt(rules, "line_pad", 0)*2
}

// GetMinimalWidth gets the minimal width: the largest single word (Python's
// Content.get_minimal_width).
func (c *Content) GetMinimalWidth(rules txcss.RulesMap) int {
	if contentTrimWhitespace(c.Plain()) == "" {
		return 0
	}
	var width int
	if c.minimalWidthCache == nil {
		first := true
		for _, line := range contentSplitLines(c.Plain()) {
			for _, word := range contentSplitWhitespace(line) {
				if contentTrimWhitespace(word) == "" {
					continue
				}
				wordLength := richcells.CellLen(word)
				if first || wordLength > width {
					width = wordLength
					first = false
				}
			}
		}
		value := width
		c.minimalWidthCache = &value
	} else {
		width = *c.minimalWidthCache
	}
	return width + contentRulesInt(rules, "line_pad", 0)*2
}

// GetHeight gets the height of the Visual if rendered at the given width
// (Python's Content.get_height).
func (c *Content) GetHeight(rules txcss.RulesMap, width int) int {
	linePad := contentRulesInt(rules, "line_pad", 0) * 2
	overflow := contentRulesString(rules, "text_overflow", "fold")
	noWrap := contentRulesString(rules, "text_wrap", "wrap") == "nowrap"
	cacheKey := contentHeightCacheKey{width: width + linePad, overflow: overflow, noWrap: noWrap}
	if c.heightCacheValid && c.heightCacheKey == cacheKey {
		return c.heightCache
	}
	lines := c.WithoutSpans().wrapAndFormat(contentWrapConfig{
		width:    width - linePad,
		align:    txcsstypes.TextAlignLeft,
		overflow: txcsstypes.TextOverflow(overflow),
		noWrap:   noWrap,
		tabSize:  8,
		getStyle: contentDefaultGetStyle,
	})
	height := len(lines)
	c.heightCacheKey = cacheKey
	c.heightCache = height
	c.heightCacheValid = true
	return height
}

// formattedLine is a line of content with additional formatting information
// (Python's _FormattedLine).
type formattedLine struct {
	getStyle func(StyleOrString) Style
	content  *Content
	width    int
	x        int
	y        int
	align    txcsstypes.TextAlign
	lineEnd  bool
}

// newFormattedLine creates a formatted line. The final argument mirrors
// Python's line_end parameter; callers currently always pass false and
// wrapAndFormat marks the last wrapped line explicitly.
func newFormattedLine(getStyle func(StyleOrString) Style, content *Content, width, x, y int, align txcsstypes.TextAlign, _ bool) *formattedLine {
	if getStyle == nil {
		getStyle = contentDefaultGetStyle
	}
	return &formattedLine{
		getStyle: getStyle,
		content:  content,
		width:    width,
		x:        x,
		y:        y,
		align:    align,
	}
}

// plain returns the content plain text (Python's _FormattedLine.plain).
func (line *formattedLine) plain() string {
	return line.content.Plain()
}

// contentWrapConfig holds the arguments of Content._wrap_and_format.
type contentWrapConfig struct {
	width          int
	align          txcsstypes.TextAlign
	overflow       txcsstypes.TextOverflow
	noWrap         bool
	linePad        int
	tabSize        int
	selection      any
	selectionStyle *Style
	postStyle      *Style
	getStyle       func(StyleOrString) Style
}

// contentSelectionGetSpan calls GetSpan on a selection-like value, returning
// (start, end, ok).
func contentSelectionGetSpan(selection any, y int) (int, int, bool) {
	if selection == nil {
		return 0, 0, false
	}
	switch value := selection.(type) {
	case *txselection.Selection:
		if value == nil {
			return 0, 0, false
		}
		return value.GetSpan(y)
	case txselection.Selection:
		return value.GetSpan(y)
	}
	switch value := selection.(type) {
	case interface {
		GetSpan(y int) (int, int, bool)
	}:
		return value.GetSpan(y)
	case interface {
		GetSpan(y int) (int, int)
	}:
		start, end := value.GetSpan(y)
		return start, end, true
	case interface {
		GetSpan(y int) (*Span, bool)
	}:
		span, ok := value.GetSpan(y)
		if !ok || span == nil {
			return 0, 0, false
		}
		return span.Start, span.End, true
	case interface {
		GetSpan(y int) *Span
	}:
		span := value.GetSpan(y)
		if span == nil {
			return 0, 0, false
		}
		return span.Start, span.End, true
	}
	// Reflection fallback for selection types with other return shapes.
	return contentSelectionReflectSpan(selection, y)
}

// contentSelectionReflectSpan calls a reflected GetSpan method for selection
// types with other return shapes.
func contentSelectionReflectSpan(selection any, y int) (int, int, bool) {
	method := reflect.ValueOf(selection).MethodByName("GetSpan")
	if !method.IsValid() || method.Type().NumIn() != 1 || method.Type().NumOut() < 2 {
		return 0, 0, false
	}
	results := method.Call([]reflect.Value{reflect.ValueOf(y)})
	first := results[0]
	second := results[1]
	if first.Kind() == reflect.Bool {
		if !first.Bool() {
			return 0, 0, false
		}
		return int(second.Int()), int(results[2].Int()), true
	}
	switch first.Kind() {
	case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func:
		if first.IsNil() {
			return 0, 0, false
		}
	}
	if first.Kind() == reflect.Pointer {
		elem := first.Elem()
		if elem.Kind() == reflect.Struct && elem.NumField() >= 2 {
			return int(elem.Field(0).Int()), int(elem.Field(1).Int()), true
		}
	}
	if second.Kind() == reflect.Bool && second.Bool() {
		return int(first.Int()), int(results[2].Int()), true
	}
	return int(first.Int()), int(second.Int()), true
}

// wrapAndFormat wraps the text and applies formatting (Python's
// Content._wrap_and_format).
func (c *Content) wrapAndFormat(config contentWrapConfig) []*formattedLine {
	if config.getStyle == nil {
		config.getStyle = contentDefaultGetStyle
	}
	if config.tabSize == 0 {
		config.tabSize = 8
	}
	outputLines := make([]*formattedLine, 0)

	for y, line := range c.Split("\n", WithSplitAllowBlank(true)) {
		if config.postStyle != nil {
			line = line.Stylize(*config.postStyle)
		}
		if config.selectionStyle != nil {
			if start, end, ok := contentSelectionGetSpan(config.selection, y); ok {
				if end == -1 {
					end = line.Len()
				}
				line = line.Stylize(*config.selectionStyle, start, end)
			}
		}
		line = line.ExpandTabs(config.tabSize)

		var newLines []*formattedLine
		if config.noWrap {
			newLines = contentFormatNoWrap(line, y, config)
		} else {
			newLines = contentFormatWrapped(line, y, config)
		}
		outputLines = append(outputLines, newLines...)
	}
	return outputLines
}

// contentFormatNoWrap formats a line without wrapping (the nowrap branch of
// Content.wrapAndFormat).
func contentFormatNoWrap(line *Content, y int, config contentWrapConfig) []*formattedLine {
	if config.overflow != txcsstypes.TextOverflowFold {
		line = line.Truncate(config.width, WithTruncateEllipsis(config.overflow == txcsstypes.TextOverflowEllipsis))
		return []*formattedLine{newFormattedLine(config.getStyle, line, config.width, 0, y, config.align, false)}
	}
	cuts := make([]int, 0)
	if config.width > 0 {
		for cut := config.width; cut < line.CellLength(); cut += config.width {
			cuts = append(cuts, cut)
		}
	}
	newLines := make([]*formattedLine, 0, len(cuts)+1)
	for _, part := range line.Divide(cuts) {
		newLines = append(newLines, newFormattedLine(config.getStyle, part, config.width, 0, y, config.align, false))
	}
	return newLines
}

// contentFormatWrapped formats a wrapped line (the wrapping branch of
// Content.wrapAndFormat).
func contentFormatWrapped(line *Content, y int, config contentWrapConfig) []*formattedLine {
	contentLine := newFormattedLine(config.getStyle, line, config.width, 0, y, config.align, false)
	offsets := richcells.DivideLine(line.Plain(), config.width-config.linePad*2, config.overflow == txcsstypes.TextOverflowFold)
	dividedLines := contentLine.content.Divide(offsets)
	ellipsis := config.overflow == txcsstypes.TextOverflowEllipsis
	truncatedLines := make([]*Content, len(dividedLines))
	for index, item := range richcells.LoopLast(dividedLines) {
		if item.Last {
			truncatedLines[index] = item.Value.Truncate(config.width, WithTruncateEllipsis(ellipsis))
		} else {
			truncatedLines[index] = item.Value.RStrip().Truncate(config.width, WithTruncateEllipsis(ellipsis))
		}
	}
	newLines := make([]*formattedLine, 0, len(truncatedLines))
	for index, content := range truncatedLines {
		offset := 0
		if index == 0 {
			offset = 0
		} else if index-1 < len(offsets) {
			offset = offsets[index-1]
		}
		formatted := content.RStripEnd(config.width).Pad(config.linePad, config.linePad)
		newLines = append(newLines, newFormattedLine(config.getStyle, formatted, config.width, offset, y, config.align, false))
	}
	if len(newLines) > 0 {
		newLines[len(newLines)-1].lineEnd = true
	}
	return newLines
}

// RenderStrips renders the Visual into a list of strips (Python's
// Content.render_strips). Part of the Visual protocol.
func (c *Content) RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip {
	if width == 0 {
		return []*txrender.Strip{}
	}
	getRule := func(key, defaultValue string) string {
		return contentRulesString(options.Rules, key, defaultValue)
	}
	lines := c.wrapAndFormat(contentWrapConfig{
		width:          width,
		align:          txcsstypes.TextAlign(getRule("text_align", string(txcsstypes.TextAlignLeft))),
		overflow:       txcsstypes.TextOverflow(getRule("text_overflow", "fold")),
		noWrap:         getRule("text_wrap", "wrap") == "nowrap",
		linePad:        contentRulesInt(options.Rules, "line_pad", 0),
		tabSize:        8,
		selection:      options.Selection,
		selectionStyle: options.SelectionStyle,
		postStyle:      options.PostStyle,
		getStyle:       options.GetStyle,
	})
	if height != nil {
		if *height < 0 {
			limit := len(lines) + *height
			if limit < 0 {
				limit = 0
			}
			lines = lines[:limit]
		} else if *height < len(lines) {
			lines = lines[:*height]
		}
	}
	stripLines := make([]*txrender.Strip, 0, len(lines))
	for _, line := range lines {
		segments, cellLength := line.toStrip(style)
		stripLines = append(stripLines, txrender.NewStrip(segments, cellLength))
	}
	return stripLines
}

// toStrip renders the formatted line into segments and a cell length
// (Python's _FormattedLine.to_strip).
func (line *formattedLine) toStrip(style Style) ([]richcore.Segment, int) {
	align := line.align
	width := line.width
	padLeft, padRight := 0, 0
	content := line.content
	x := line.x
	y := line.y
	getStyle := line.getStyle
	if getStyle == nil {
		getStyle = contentDefaultGetStyle
	}

	switch {
	case align == txcsstypes.TextAlignStart || align == txcsstypes.TextAlignLeft || (align == txcsstypes.TextAlignJustify && line.lineEnd):
		// No padding.
	case align == txcsstypes.TextAlignCenter:
		excessSpace := width - content.CellLength()
		padLeft = contentFloorDiv(excessSpace)
		padRight = excessSpace - padLeft
	case align == txcsstypes.TextAlignEnd || align == txcsstypes.TextAlignRight:
		padLeft = width - content.CellLength()
	case align == txcsstypes.TextAlignJustify:
		words := content.Split(" ", WithSplitIncludeSeparator(false))
		wordsSize := 0
		for _, word := range words {
			wordsSize += richcells.CellLen(strings.TrimRight(word.Plain(), " "))
		}
		numSpaces := len(words) - 1
		spaces := make([]int, numSpaces)
		for index := range spaces {
			spaces[index] = 1
		}
		index := 0
		if len(spaces) > 0 {
			for wordsSize+numSpaces < width {
				spaces[len(spaces)-index-1]++
				numSpaces++
				index = (index + 1) % len(spaces)
			}
		}
		segments := make([]richcore.Segment, 0)
		x = line.x
		var textStyle Style
		for wordIndex, word := range words {
			for _, part := range word.Render(style, "", getStyle) {
				richStyle := style.Add(part.Style).RichStyleWithOffset(x, y)
				segments = append(segments, richcore.Segment{Text: part.Text, Style: &richStyle})
				x += contentRuneCount(part.Text) + 1
				textStyle = part.Style
			}
			if wordIndex < len(spaces) && spaces[wordIndex] != 0 {
				pad := spaces[wordIndex]
				richStyle := style.Add(textStyle).RichStyle()
				segments = append(segments, richcore.Segment{Text: strings.Repeat(" ", pad), Style: &richStyle})
			}
		}
		return segments, width
	}

	segments := make([]richcore.Segment, 0)
	if padLeft != 0 {
		richStyle := style.BackgroundStyle().RichStyle()
		spaces := 0
		if padLeft > 0 {
			spaces = padLeft
		}
		segments = append(segments, richcore.Segment{Text: strings.Repeat(" ", spaces), Style: &richStyle})
	}
	for _, part := range content.Render(style, "", getStyle) {
		richStyle := style.Add(part.Style).RichStyleWithOffset(x, y)
		segments = append(segments, richcore.Segment{Text: part.Text, Style: &richStyle})
		x += contentRuneCount(part.Text)
	}
	if padRight != 0 {
		richStyle := style.BackgroundStyle().RichStyle()
		spaces := 0
		if padRight > 0 {
			spaces = padRight
		}
		segments = append(segments, richcore.Segment{Text: strings.Repeat(" ", spaces), Style: &richStyle})
	}
	return segments, content.CellLength() + padLeft + padRight
}

// applyLinkStyle applies the link style to segments which carry "@click"
// meta data (Python's _FormattedLine._apply_link_style).
func (line *formattedLine) applyLinkStyle(linkStyle richstyle.Style, segments []richcore.Segment) []richcore.Segment {
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		if segment.Style == nil {
			continue
		}
		style := *segment.Style
		if style.Meta != nil {
			if _, isClick := style.Meta["@click"]; isClick {
				style = style.Add(&linkStyle)
			}
		}
		result = append(result, richcore.Segment{Text: segment.Text, Style: &style, Control: segment.Control})
	}
	return result
}

// SplitOption configures Content.Split.
type SplitOption func(*splitOptions)

type splitOptions struct {
	includeSeparator bool
	allowBlank       bool
}

// WithSplitIncludeSeparator includes the separator in the split lines
// (default false).
func WithSplitIncludeSeparator(include bool) SplitOption {
	return func(options *splitOptions) { options.includeSeparator = include }
}

// WithSplitAllowBlank returns a blank line if the text ends with a separator
// (default false).
func WithSplitAllowBlank(allow bool) SplitOption {
	return func(options *splitOptions) { options.allowBlank = allow }
}

// Split splits rich text into lines, preserving styles (Python's
// Content.split).
func (c *Content) Split(separator string, opts ...SplitOption) []*Content {
	if separator == "" {
		panic("separator must not be empty")
	}
	options := splitOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	text := c.Plain()
	if !strings.Contains(text, separator) {
		return []*Content{c}
	}
	cacheKey := contentSplitCacheKey{
		separator:        separator,
		includeSeparator: options.includeSeparator,
		allowBlank:       options.allowBlank,
	}
	if c.splitCache == nil {
		c.splitCache = txpycompat.NewFIFOCache[contentSplitCacheKey, []*Content](4)
	}
	if cached, ok := c.splitCache.Get(cacheKey); ok {
		return append([]*Content(nil), cached...)
	}

	matches := contentFindAll(text, separator)
	var lines []*Content
	if options.includeSeparator {
		offsets := make([]int, len(matches))
		for index, match := range matches {
			offsets[index] = match[1]
		}
		lines = c.Divide(offsets)
	} else {
		offsets := make([]int, 0, len(matches)*2)
		for _, match := range matches {
			offsets = append(offsets, match[0], match[1])
		}
		divided := c.Divide(offsets)
		lines = make([]*Content, 0, len(divided))
		for _, line := range divided {
			if line.Plain() != separator {
				lines = append(lines, line)
			}
		}
	}
	if !options.allowBlank && strings.HasSuffix(text, separator) && len(lines) > 0 {
		lines = lines[:len(lines)-1]
	}
	c.splitCache.Set(cacheKey, lines)
	return lines
}

// contentFindAll finds all non-overlapping occurrences of sep in text,
// returning [start, end) rune offsets (mirroring re.finditer(re.escape(sep))).
func contentFindAll(text, sep string) [][2]int {
	if sep == "" {
		return nil
	}
	var matches [][2]int
	offset := 0
	for {
		index := strings.Index(text[offset:], sep)
		if index < 0 {
			break
		}
		startByte := offset + index
		endByte := startByte + len(sep)
		matches = append(matches, [2]int{
			utf8.RuneCountInString(text[:startByte]),
			utf8.RuneCountInString(text[:endByte]),
		})
		offset = endByte
	}
	return matches
}

// At returns the Content for a single character at the given offset (Python's
// content[index]).
func (c *Content) At(index int) *Content {
	length := c.Len()
	if index < 0 {
		index += length
	}
	if index < 0 || index >= length {
		panic(fmt.Sprintf("Content index out of range: %d", index))
	}
	runes := []rune(c.text)
	spans := make([]Span, 0)
	for _, span := range c.spans {
		if span.End > index && index >= span.Start {
			spans = append(spans, Span{Start: 0, End: 1, Style: span.Style})
		}
	}
	return newContent(string(runes[index]), spans, nil, false)
}

// Slice returns the Content for a slice of characters (Python's
// content[start:stop]). Negative indices count from the end.
func (c *Content) Slice(start, stop int) *Content {
	length := c.Len()
	normalizedStart, normalizedStop := contentNormalizeSlice(start, stop, length)
	if normalizedStart == 0 {
		if normalizedStop >= length {
			return c
		}
		text := contentRuneSlice(c.text, 0, normalizedStop)
		return newContent(text, contentTrimSpans(text, c.spans), nil, false)
	}
	text := contentRuneSlice(c.text, normalizedStart, normalizedStop)
	shifted := make([]Span, 0, len(c.spans))
	for _, span := range c.spans {
		if span.End-normalizedStart > 0 {
			shifted = append(shifted, span.shift(-normalizedStart))
		}
	}
	return newContent(text, contentTrimSpans(text, shifted), nil, false)
}

// contentNormalizeSlice mirrors Python's slice(start, stop).indices(length)
// for a step of 1.
func contentNormalizeSlice(start, stop, length int) (int, int) {
	if start < 0 {
		start += length
		if start < 0 {
			start = 0
		}
	} else if start > length {
		start = length
	}
	if stop < 0 {
		stop += length
		if stop < 0 {
			stop = 0
		}
	} else if stop > length {
		stop = length
	}
	if stop < start {
		stop = start
	}
	return start, stop
}

// Add adds another Content or string to this content (Python's __add__).
func (c *Content) Add(other any) *Content {
	switch value := other.(type) {
	case string:
		return newContent(c.text+value, c.spans, nil, false)
	case *Content:
		if value == nil {
			return c
		}
		return c.addContent(value)
	case Content:
		return c.addContent(&value)
	}
	panic(fmt.Sprintf("unsupported operand type(s) for +: 'Content' and '%T'", other))
}

func (c *Content) addContent(other *Content) *Content {
	offset := c.Len()
	spans := make([]Span, 0, len(c.spans)+len(other.spans))
	spans = append(spans, c.spans...)
	for _, span := range other.spans {
		spans = append(spans, Span{Start: span.Start + offset, End: span.End + offset, Style: span.Style})
	}
	var cellLength *int
	if c.cellLength == nil {
		value := c.CellLength() + other.CellLength()
		cellLength = &value
	}
	return newContent(c.Plain()+other.Plain(), spans, cellLength, true)
}

// RAdd implements Python's __radd__ for str + Content: the string is treated
// as unstyled text prepended to the content.
func (c *Content) RAdd(other any) *Content {
	text, ok := other.(string)
	if !ok {
		panic(fmt.Sprintf("unsupported operand type(s) for +: '%T' and 'Content'", other))
	}
	return NewContent(text).Add(c)
}

// contentTrimSpans removes or modifies any spans that are over the end of
// the text (Python's Content._trim_spans).
func contentTrimSpans(text string, spans []Span) []Span {
	maxOffset := contentRuneCount(text)
	result := make([]Span, 0, len(spans))
	for _, span := range spans {
		if span.Start >= maxOffset {
			continue
		}
		if span.End < maxOffset {
			result = append(result, span)
		} else {
			end := span.End
			if maxOffset < end {
				end = maxOffset
			}
			result = append(result, Span{Start: span.Start, End: end, Style: span.Style})
		}
	}
	return result
}

// Append appends text or content to this content (Python's Content.append).
// content may be a string, *Content or Content.
func (c *Content) Append(content any) *Content {
	switch value := content.(type) {
	case string:
		var cellLength *int
		if c.cellLength != nil {
			computed := *c.cellLength + richcells.CellLen(value)
			cellLength = &computed
		}
		return newContent(c.Plain()+value, c.spans, cellLength, false)
	case *Content:
		return emptyContent.Join([]any{c, value})
	case Content:
		return emptyContent.Join([]any{c, &value})
	}
	panic(fmt.Sprintf("Content.Append expects a string or Content, got %T", content))
}

// AppendText appends text given as a string, with an optional style (Python's
// Content.append_text).
func (c *Content) AppendText(text string, style ...StyleOrString) *Content {
	var textStyle StyleOrString
	if len(style) > 0 {
		textStyle = style[0]
	}
	return c.Append(ContentStyled(text, textStyle))
}

// Join joins an iterable of content or strings (Python's Content.join). The
// receiver is the separator placed between each string or Content.
//
// Each element of lines may be a *Content, Content or string.
func (c *Content) Join(lines []any) *Content {
	var text strings.Builder
	spans := make([]Span, 0)
	offset := 0
	totalCellLength := c.cellLength

	process := func(content *Content) {
		if content == nil || !content.Bool() {
			return
		}
		text.WriteString(content.text)
		for _, span := range content.spans {
			if contentStyleTruthy(span.Style) {
				spans = append(spans, Span{Start: offset + span.Start, End: offset + span.End, Style: span.Style})
			}
		}
		offset += content.Len()
		if totalCellLength != nil {
			if content.cellLength == nil {
				totalCellLength = nil
			} else {
				value := *totalCellLength + *content.cellLength
				totalCellLength = &value
			}
		}
	}

	toContent := func(line any) *Content {
		switch value := line.(type) {
		case *Content:
			return value
		case Content:
			return &value
		case string:
			return newContent(value, nil, nil, false)
		}
		panic(fmt.Sprintf("Content.Join expects Content or string, got %T", line))
	}

	if c.Plain() != "" {
		for index, line := range lines {
			process(toContent(line))
			if index != len(lines)-1 {
				process(c)
			}
		}
	} else {
		for _, line := range lines {
			process(toContent(line))
		}
	}
	return newContent(text.String(), spans, totalCellLength, true)
}

// WrapOption configures Content.Wrap.
type WrapOption func(*contentWrapConfig)

// WithWrapAlign sets the alignment of wrapped lines (default "left").
func WithWrapAlign(align txcsstypes.TextAlign) WrapOption {
	return func(config *contentWrapConfig) { config.align = align }
}

// WithWrapOverflow sets the overflow method of wrapped lines (default "fold").
func WithWrapOverflow(overflow txcsstypes.TextOverflow) WrapOption {
	return func(config *contentWrapConfig) { config.overflow = overflow }
}

// Wrap wraps text so that it fits within the given dimensions (Python's
// Content.wrap).
func (c *Content) Wrap(width int, opts ...WrapOption) []*Content {
	config := contentWrapConfig{
		width:    width,
		align:    txcsstypes.TextAlignLeft,
		overflow: txcsstypes.TextOverflowFold,
		tabSize:  8,
		getStyle: contentDefaultGetStyle,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	lines := c.wrapAndFormat(config)
	contentLines := make([]*Content, len(lines))
	for index, line := range lines {
		contentLines[index] = line.content
	}
	return contentLines
}

// Fold folds this line into a list of lines which have a cell length no less
// than 2 and no greater than width (Python's Content.fold).
//
// Folded lines may be 1 less than the width if they contain double width
// characters (which may not be subdivided). This method will not do any word
// wrapping.
func (c *Content) Fold(width int) []*Content {
	if !c.Bool() {
		return []*Content{c}
	}
	runes := []rune(c.text)
	lines := make([]*Content, 0)
	position := 0
	if width < 2 {
		width = 2
	}
	for {
		end := position + width
		if end > len(runes) {
			end = len(runes)
		}
		snipRunes := runes[position:end]
		if len(snipRunes) == 0 {
			break
		}
		snip := string(snipRunes)
		snipCellLength := richcells.CellLen(snip)
		if snipCellLength < width {
			lines = append(lines, c.Slice(position, position+width))
			break
		}
		if snipCellLength == width {
			lines = append(lines, c.Slice(position, position+width))
			position += len(snipRunes)
			continue
		}
		extraCells := snipCellLength - width
		if startSnip := contentFloorDiv(extraCells); startSnip != 0 {
			snipCellLength -= richcells.CellLen(string(snipRunes[len(snipRunes)-startSnip:]))
			snipRunes = snipRunes[:len(snipRunes)-startSnip]
		}
		for snipCellLength > width && len(snipRunes) > 0 {
			snipCellLength -= richcells.CellLen(string(snipRunes[len(snipRunes)-1]))
			snipRunes = snipRunes[:len(snipRunes)-1]
		}
		lines = append(lines, c.Slice(position, position+len(snipRunes)))
		position += len(snipRunes)
	}
	return lines
}

// GetStyleAtOffset gets the style of a character at the given offset
// (Python's Content.get_style_at_offset). Negative indexing is supported.
func (c *Content) GetStyleAtOffset(offset int) Style {
	if offset < 0 {
		offset = c.Len() + offset
	}
	style := NullStyle
	for _, span := range c.spans {
		if span.End > offset && offset >= span.Start {
			style = style.Add(contentResolveStyle(span.Style))
		}
	}
	return style
}

// TruncateOption configures Content.Truncate.
type TruncateOption func(*truncateOptions)

type truncateOptions struct {
	ellipsis bool
	pad      bool
}

// WithTruncateEllipsis inserts an ellipsis when cropped.
func WithTruncateEllipsis(ellipsis bool) TruncateOption {
	return func(options *truncateOptions) { options.ellipsis = ellipsis }
}

// WithTruncatePad pads the content if less than the maximum width.
func WithTruncatePad(pad bool) TruncateOption {
	return func(options *truncateOptions) { options.pad = pad }
}

// Truncate truncates the content at a given cell width (Python's
// Content.truncate).
func (c *Content) Truncate(maxWidth int, opts ...TruncateOption) *Content {
	options := truncateOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	length := c.CellLength()
	if length == maxWidth {
		return c
	}
	spans := c.spans
	if options.pad && length < maxWidth {
		text := c.Plain() + strings.Repeat(" ", maxWidth-length)
		cellLength := maxWidth
		return newContent(text, spans, &cellLength, false)
	}
	if length > maxWidth {
		var text string
		if options.ellipsis && maxWidth != 0 {
			text = richcells.SetCellSize(c.Plain(), maxWidth-1) + "…"
		} else {
			text = richcells.SetCellSize(c.Plain(), maxWidth)
		}
		spans = contentTrimSpans(text, c.spans)
		cellLength := maxWidth
		return newContent(text, spans, &cellLength, false)
	}
	return c
}

// PadLeft pads the left with a given character (Python's Content.pad_left).
func (c *Content) PadLeft(count int, character ...string) *Content {
	char := " "
	if len(character) > 0 {
		char = character[0]
	}
	if contentRuneCount(char) != 1 {
		panic("Character must be a string of length 1")
	}
	if count != 0 {
		prefix := ""
		if count > 0 {
			prefix = strings.Repeat(char, count)
		}
		text := prefix + c.Plain()
		spans := make([]Span, 0, len(c.spans))
		for _, span := range c.spans {
			spans = append(spans, Span{Start: span.Start + count, End: span.End + count, Style: span.Style})
		}
		var cellLength *int
		if c.cellLength != nil {
			value := *c.cellLength + count
			cellLength = &value
		}
		return newContent(text, spans, cellLength, false)
	}
	return c
}

// ExtendRight adds repeating characters (typically spaces) to the content
// with the style(s) of the last character (Python's Content.extend_right).
func (c *Content) ExtendRight(count int, character ...string) *Content {
	char := " "
	if len(character) > 0 {
		char = character[0]
	}
	if count != 0 {
		plain := c.Plain()
		plainLen := contentRuneCount(plain)
		suffix := ""
		if count > 0 {
			suffix = strings.Repeat(char, count)
		}
		spans := make([]Span, 0, len(c.spans))
		for _, span := range c.spans {
			if span.End == plainLen {
				spans = append(spans, span.Extend(count))
			} else {
				spans = append(spans, span)
			}
		}
		var cellLength *int
		if c.cellLength != nil {
			value := *c.cellLength + count
			cellLength = &value
		}
		return newContent(plain+suffix, spans, cellLength, false)
	}
	return c
}

// PadRight pads the right with a given character (Python's Content.pad_right).
func (c *Content) PadRight(count int, character ...string) *Content {
	char := " "
	if len(character) > 0 {
		char = character[0]
	}
	if contentRuneCount(char) != 1 {
		panic("Character must be a string of length 1")
	}
	if count != 0 {
		suffix := ""
		if count > 0 {
			suffix = strings.Repeat(char, count)
		}
		var cellLength *int
		if c.cellLength != nil {
			value := *c.cellLength + count
			cellLength = &value
		}
		return newContent(c.Plain()+suffix, c.spans, cellLength, false)
	}
	return c
}

// Pad pads both the left and right edges with a given number of characters
// (Python's Content.pad).
func (c *Content) Pad(left, right int, character ...string) *Content {
	char := " "
	if len(character) > 0 {
		char = character[0]
	}
	if contentRuneCount(char) != 1 {
		panic("Character must be a string of length 1")
	}
	if left != 0 || right != 0 {
		leftText, rightText := "", ""
		if left > 0 {
			leftText = strings.Repeat(char, left)
		}
		if right > 0 {
			rightText = strings.Repeat(char, right)
		}
		text := leftText + c.Plain() + rightText
		spans := c.spans
		if left != 0 {
			spans = make([]Span, 0, len(c.spans))
			for _, span := range c.spans {
				spans = append(spans, Span{Start: span.Start + left, End: span.End + left, Style: span.Style})
			}
		}
		var cellLength *int
		if c.cellLength != nil {
			value := *c.cellLength + left + right
			cellLength = &value
		}
		return newContent(text, spans, cellLength, false)
	}
	return c
}

// Center aligns a line to the center (Python's Content.center).
func (c *Content) Center(width int, ellipsis ...bool) *Content {
	useEllipsis := false
	if len(ellipsis) > 0 {
		useEllipsis = ellipsis[0]
	}
	content := c.RStrip().Truncate(width, WithTruncateEllipsis(useEllipsis))
	left := contentFloorDiv(width - content.CellLength())
	right := width - left
	return content.Pad(left, right)
}

// Right aligns a line to the right (Python's Content.right).
func (c *Content) Right(width int, ellipsis ...bool) *Content {
	useEllipsis := false
	if len(ellipsis) > 0 {
		useEllipsis = ellipsis[0]
	}
	content := c.RStrip().Truncate(width, WithTruncateEllipsis(useEllipsis))
	return content.PadLeft(width - content.CellLength())
}

// RightCrop removes a number of characters from the end of the text
// (Python's Content.right_crop).
func (c *Content) RightCrop(amount ...int) *Content {
	crop := 1
	if len(amount) > 0 {
		crop = amount[0]
	}
	runes := []rune(c.text)
	maxOffset := len(runes) - crop
	spans := make([]Span, 0, len(c.spans))
	for _, span := range c.spans {
		if span.Start >= maxOffset {
			continue
		}
		if span.End < maxOffset {
			spans = append(spans, span)
		} else {
			end := span.End
			if maxOffset < end {
				end = maxOffset
			}
			spans = append(spans, Span{Start: span.Start, End: end, Style: span.Style})
		}
	}
	stop := -crop
	if stop < 0 {
		stop += len(runes)
		if stop < 0 {
			stop = 0
		}
	} else if stop > len(runes) {
		stop = len(runes)
	}
	text := string(runes[:stop])
	var cellLength *int
	if c.cellLength != nil {
		value := *c.cellLength - crop
		cellLength = &value
	}
	return newContent(text, spans, cellLength, false)
}

// Stylize applies a style to the text, or a portion of the text (Python's
// Content.stylize).
//
// rangeArgs are optional start and end offsets. Negative indexing is
// supported. When end is omitted, the end of the text is used.
func (c *Content) Stylize(style StyleOrString, rangeArgs ...int) *Content {
	if !contentStyleTruthy(style) {
		return c
	}
	length := c.Len()
	start := 0
	if len(rangeArgs) > 0 {
		start = rangeArgs[0]
	}
	end := length
	hasEnd := false
	if len(rangeArgs) > 1 {
		end = rangeArgs[1]
		hasEnd = true
	}
	if start < 0 {
		start = length + start
	}
	if !hasEnd {
		end = length
	}
	if end < 0 {
		end = length + end
	}
	if start >= length || end <= start {
		return c
	}
	spanEnd := end
	if length < end {
		spanEnd = length
	}
	spans := make([]Span, 0, len(c.spans)+1)
	spans = append(spans, c.spans...)
	spans = append(spans, Span{Start: start, End: spanEnd, Style: style})
	return newContent(c.Plain(), spans, c.cellLength, false)
}

// StylizeBefore applies a style to the text, or a portion of the text, before
// other styles already present (Python's Content.stylize_before).
func (c *Content) StylizeBefore(style StyleOrString, rangeArgs ...int) *Content {
	if !contentStyleTruthy(style) {
		return c
	}
	length := c.Len()
	start := 0
	if len(rangeArgs) > 0 {
		start = rangeArgs[0]
	}
	end := length
	hasEnd := false
	if len(rangeArgs) > 1 {
		end = rangeArgs[1]
		hasEnd = true
	}
	if start < 0 {
		start = length + start
	}
	if !hasEnd {
		end = length
	}
	if end < 0 {
		end = length + end
	}
	if start >= length || end <= start {
		return c
	}
	spanEnd := end
	if length < end {
		spanEnd = length
	}
	spans := make([]Span, 0, len(c.spans)+1)
	spans = append(spans, Span{Start: start, End: spanEnd, Style: style})
	spans = append(spans, c.spans...)
	return newContent(c.Plain(), spans, c.cellLength, false)
}

// RenderedSpan is a piece of rendered content: text and its resolved style.
type RenderedSpan struct {
	Text  string
	Style Style
}

// renderSpanEvent is a span start or end event used by Content.Render.
type renderSpanEvent struct {
	offset  int
	leaving bool
	styleID int
}

// contentRenderStyleResolver returns the style lookup used by Content.Render.
func contentRenderStyleResolver(parseStyle func(StyleOrString) Style) func(StyleOrString) Style {
	if parseStyle == nil {
		return contentRenderDefaultStyle
	}
	cache := make(map[string]Style)
	return func(style StyleOrString) Style {
		if styleName, ok := style.(string); ok {
			if cached, found := cache[styleName]; found {
				return cached
			}
			parsed := parseStyle(style)
			cache[styleName] = parsed
			return parsed
		}
		return parseStyle(style)
	}
}

// contentRenderDefaultStyle parses a style without CSS variables applied.
func contentRenderDefaultStyle(style StyleOrString) Style {
	if value, ok := style.(Style); ok {
		return value
	}
	if value, ok := style.(*Style); ok {
		if value != nil {
			return *value
		}
		return NullStyle
	}
	parsed, err := ParseStyle(fmt.Sprint(style))
	if err != nil {
		return NullStyle
	}
	return parsed
}

// contentRenderStyleMap resolves each span's style into a map keyed by style
// ID (span index + 1).
func contentRenderStyleMap(c *Content, getStyle func(StyleOrString) Style) map[int]Style {
	styleMap := make(map[int]Style, len(c.spans)+1)
	for index, span := range c.spans {
		styleID := index + 1
		if styleName, ok := span.Style.(string); ok {
			styleMap[styleID] = getStyle(styleName)
			continue
		}
		switch value := span.Style.(type) {
		case Style:
			styleMap[styleID] = value
		case *Style:
			if value != nil {
				styleMap[styleID] = *value
			} else {
				styleMap[styleID] = NullStyle
			}
		}
	}
	return styleMap
}

// contentRenderEvents builds the sorted span start and end events for Render.
func contentRenderEvents(spans []Span, textLength int) []renderSpanEvent {
	events := make([]renderSpanEvent, 0, len(spans)*2+2)
	events = append(events, renderSpanEvent{0, false, 0})
	for index, span := range spans {
		events = append(events, renderSpanEvent{span.Start, false, index + 1})
	}
	for index, span := range spans {
		events = append(events, renderSpanEvent{span.End, true, index + 1})
	}
	events = append(events, renderSpanEvent{textLength, true, 0})
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].offset != events[j].offset {
			return events[i].offset < events[j].offset
		}
		return !events[i].leaving && events[j].leaving
	})
	return events
}

// contentRenderCurrentStyle combines the styles currently active on stack.
func contentRenderCurrentStyle(styleMap map[int]Style, stack []int, styleCache map[string]Style) Style {
	keySlice := make([]int, len(stack))
	copy(keySlice, stack)
	sort.Ints(keySlice)
	var builder strings.Builder
	for index, styleID := range keySlice {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(styleID))
	}
	key := builder.String()
	if cached, found := styleCache[key]; found {
		return cached
	}
	styles := make([]Style, len(keySlice))
	for index, styleID := range keySlice {
		styles[index] = styleMap[styleID]
	}
	current := CombineStyles(styles)
	styleCache[key] = current
	return current
}

// Render renders Content into a sequence of strings and styles (Python's
// Content.render).
//
// baseStyle is the style used as a base (the style of the widget underneath
// the content). end is text to end the output, such as a newline. parseStyle
// is an optional method to parse a style (use App.parse_style to apply CSS
// variables in styles); pass nil for the default parser.
func (c *Content) Render(baseStyle Style, end string, parseStyle func(StyleOrString) Style) []RenderedSpan {
	result := make([]RenderedSpan, 0)
	if len(c.spans) == 0 {
		result = append(result, RenderedSpan{Text: c.text, Style: baseStyle})
		if end != "" {
			result = append(result, RenderedSpan{Text: end, Style: baseStyle})
		}
		return result
	}

	getStyle := contentRenderStyleResolver(parseStyle)
	styleMap := contentRenderStyleMap(c, getStyle)
	styleMap[0] = baseStyle
	text := c.Plain()
	events := contentRenderEvents(c.spans, contentRuneCount(text))
	stack := make([]int, 0, len(c.spans)+1)
	styleCache := make(map[string]Style)

	for index := 0; index+1 < len(events); index++ {
		event := events[index]
		nextOffset := events[index+1].offset
		if event.leaving {
			for stackIndex, styleID := range stack {
				if styleID == event.styleID {
					stack = append(stack[:stackIndex], stack[stackIndex+1:]...)
					break
				}
			}
		} else {
			stack = append(stack, event.styleID)
		}
		if nextOffset > event.offset {
			result = append(result, RenderedSpan{
				Text:  contentRuneSlice(text, event.offset, nextOffset),
				Style: contentRenderCurrentStyle(styleMap, stack, styleCache),
			})
		}
	}
	if end != "" {
		result = append(result, RenderedSpan{Text: end, Style: baseStyle})
	}
	return result
}

// RenderSegments renders the Content into a list of rich Segments (Python's
// Content.render_segments).
func (c *Content) RenderSegments(baseStyle Style, end string) []richcore.Segment {
	parts := c.Render(baseStyle, end, nil)
	segments := make([]richcore.Segment, 0, len(parts))
	for _, part := range parts {
		var style *richstyle.Style
		if !part.Style.IsNull() {
			richStyle := part.Style.RichStyle()
			style = &richStyle
		}
		segments = append(segments, richcore.Segment{Text: part.Text, Style: style})
	}
	return segments
}

// Rich allows Content to be rendered with the console (Python's __rich__).
func (c *Content) Rich() richgeometry.RenderableType {
	return richcore.NewSegments(c.RenderSegments(NullStyle, "\n"))
}

// contentOffsetsKey encodes offsets as a cache key.
func contentOffsetsKey(offsets []int) string {
	var builder strings.Builder
	for index, offset := range offsets {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(offset))
	}
	return builder.String()
}

// divideSpans divides content from a list of offsets to cut (Python's
// Content._divide_spans).
func (c *Content) divideSpans(offsets []int) []contentDividedSpan {
	if c.divideCache == nil {
		c.divideCache = txpycompat.NewFIFOCache[string, []contentDividedSpan](4)
	}
	key := contentOffsetsKey(offsets)
	if cached, ok := c.divideCache.Get(key); ok {
		return cached
	}

	lineCount := len(offsets) - 1
	if lineCount < 0 {
		lineCount = 0
	}
	textLength := c.Len()
	spanRanges := make([]contentDividedSpan, 0, len(c.spans))
	for _, span := range c.spans {
		spanStart, spanEnd := span.Start, span.End
		if spanStart >= textLength {
			continue
		}
		if spanEnd > textLength {
			spanEnd = textLength
		}
		startLineNo, lineEnd := contentFindSpanLine(offsets, spanStart, 0, lineCount)
		endLineNo := startLineNo
		if spanEnd >= lineEnd {
			endLineNo, _ = contentFindSpanLine(offsets, spanEnd, startLineNo, lineCount)
		}
		spanRanges = append(spanRanges, contentDividedSpan{span: span, startLine: startLineNo, endLine: endLineNo + 1})
	}
	c.divideCache.Set(key, spanRanges)
	return spanRanges
}

// contentFindSpanLine binary searches offsets for the line containing
// position, returning the line index and its end offset.
func contentFindSpanLine(offsets []int, position, lowerBound, upperBound int) (int, int) {
	lineNo := contentFloorDiv(lowerBound + upperBound)
	for {
		lineStart, lineEnd := offsets[lineNo], offsets[lineNo+1]
		switch {
		case position < lineStart:
			upperBound = lineNo - 1
		case position > lineEnd:
			lowerBound = lineNo + 1
		default:
			return lineNo, lineEnd
		}
		lineNo = contentFloorDiv(lowerBound + upperBound)
	}
}

// Divide divides the content at the given offsets (Python's Content.divide).
//
// This cuts the content into pieces and returns those pieces. The number of
// pieces returned is one greater than the number of cuts.
func (c *Content) Divide(offsets []int) []*Content {
	if len(offsets) == 0 {
		return []*Content{c}
	}
	sortedOffsets := append([]int(nil), offsets...)
	sort.Ints(sortedOffsets)
	text := c.Plain()
	divideOffsets := make([]int, 0, len(sortedOffsets)+2)
	divideOffsets = append(divideOffsets, 0)
	divideOffsets = append(divideOffsets, sortedOffsets...)
	divideOffsets = append(divideOffsets, contentRuneCount(text))

	lineCount := len(divideOffsets) - 1
	newLines := make([]*Content, lineCount)
	for lineNo := 0; lineNo < lineCount; lineNo++ {
		lineStart := divideOffsets[lineNo]
		lineEnd := divideOffsets[lineNo+1]
		lineText := contentRuneSlice(text, lineStart, lineEnd)
		newLines[lineNo] = newContent(lineText, nil, nil, true)
	}
	if len(c.spans) == 0 {
		return newLines
	}

	for _, divided := range c.divideSpans(divideOffsets) {
		span := divided.span
		for lineNo := divided.startLine; lineNo < divided.endLine; lineNo++ {
			lineStart := divideOffsets[lineNo]
			lineEnd := divideOffsets[lineNo+1]
			newStart := span.Start - lineStart
			if newStart < 0 {
				newStart = 0
			}
			newEnd := span.End - lineStart
			if lineEnd-lineStart < newEnd {
				newEnd = lineEnd - lineStart
			}
			if newEnd > newStart {
				newLines[lineNo].spans = append(newLines[lineNo].spans, Span{Start: newStart, End: newEnd, Style: span.Style})
			}
		}
	}
	return newLines
}

// RStrip strips characters from the end of the text (Python's
// Content.rstrip). When chars is omitted, whitespace is stripped.
func (c *Content) RStrip(chars ...string) *Content {
	var text string
	if len(chars) > 0 {
		text = contentRStrip(c.Plain(), chars[0])
	} else {
		text = contentRTrimWhitespace(c.Plain())
	}
	return newContent(text, contentTrimSpans(text, c.spans), nil, true)
}

// RStripEnd removes whitespace beyond a certain width at the end of the text
// (Python's Content.rstrip_end).
func (c *Content) RStripEnd(size int) *Content {
	textLength := c.Len()
	if textLength > size {
		excess := textLength - size
		whitespaceCount := contentTrimRightWhitespaceCount(c.Plain())
		if whitespaceCount > 0 {
			crop := whitespaceCount
			if excess < crop {
				crop = excess
			}
			return c.RightCrop(crop)
		}
	}
	return c
}

// ExtendStyle extends the Content the given number of spaces where the spaces
// have the same style as the last character (Python's Content.extend_style).
func (c *Content) ExtendStyle(spaces int) *Content {
	if spaces <= 0 {
		return c
	}
	newSpaces := strings.Repeat(" ", spaces)
	if len(c.spans) > 0 {
		endOffset := c.Len()
		spans := make([]Span, 0, len(c.spans))
		for _, span := range c.spans {
			if span.End >= endOffset {
				spans = append(spans, span.Extend(spaces))
			} else {
				spans = append(spans, span)
			}
		}
		cellLength := c.CellLength() + spaces
		return newContent(c.text+newSpaces, spans, &cellLength, true)
	}
	return newContent(c.text+newSpaces, c.spans, c.cellLength, true)
}

// ExpandTabs converts tabs to spaces (Python's Content.expand_tabs).
func (c *Content) ExpandTabs(tabSize ...int) *Content {
	size := 8
	if len(tabSize) > 0 {
		size = tabSize[0]
	}
	if !strings.ContainsRune(c.Plain(), '\t') {
		return c
	}
	if len(c.spans) == 0 {
		return NewContent(contentExpandTabs(c.Plain(), size))
	}

	newText := make([]*Content, 0)
	for _, line := range c.Split("\n", WithSplitIncludeSeparator(true)) {
		if !strings.ContainsRune(line.Plain(), '\t') {
			newText = append(newText, line)
			continue
		}
		cellPosition := 0
		for _, part := range line.Split("\t", WithSplitIncludeSeparator(true)) {
			if strings.HasSuffix(part.Plain(), "\t") {
				partText := contentRuneSlice(part.text, 0, part.Len()-1) + " "
				part = newContent(partText, part.spans, part.cellLength, true)
				cellPosition += part.CellLength()
				tabRemainder := cellPosition % size
				if tabRemainder != 0 {
					spaces := size - tabRemainder
					part = part.ExtendStyle(spaces)
					cellPosition += spaces
				}
			} else {
				cellPosition += part.CellLength()
			}
			newText = append(newText, part)
		}
	}
	return emptyContent.Join(contentToAnySlice(newText))
}

// contentToAnySlice converts a []*Content to []any for Join.
func contentToAnySlice(values []*Content) []any {
	result := make([]any, len(values))
	for index, value := range values {
		result[index] = value
	}
	return result
}

// HighlightRegex applies a style to text that matches a regular expression
// (Python's Content.highlight_regex).
//
// pattern may be a string or a *regexp.Regexp. Note that Go's regexp package
// implements RE2 syntax, which does not support look-around or backreferences.
func (c *Content) HighlightRegex(pattern any, style StyleOrString, maximumHighlights ...int) (*Content, error) {
	spans := make([]Span, 0, len(c.spans))
	spans = append(spans, c.spans...)
	plain := c.Plain()
	var reHighlight *regexp.Regexp
	switch value := pattern.(type) {
	case string:
		compiled, err := regexp.Compile(value)
		if err != nil {
			return nil, fmt.Errorf("highlight_regex: %w", err)
		}
		reHighlight = compiled
	case *regexp.Regexp:
		reHighlight = value
	default:
		return nil, fmt.Errorf("highlight_regex expects a string or *regexp.Regexp, got %T", pattern)
	}
	hasMaximum := len(maximumHighlights) > 0
	maximum := 0
	if hasMaximum {
		maximum = maximumHighlights[0]
	}
	count := 0
	for _, match := range reHighlight.FindAllStringIndex(plain, -1) {
		start := contentByteIndexToRune(plain, match[0])
		end := contentByteIndexToRune(plain, match[1])
		if end > start {
			spans = append(spans, Span{Start: start, End: end, Style: style})
		}
		if hasMaximum {
			count++
			if count >= maximum {
				break
			}
		}
	}
	return newContent(c.text, spans, c.cellLength, true), nil
}

// Repr returns a representation of the Content.
func (c *Content) Repr() string {
	var builder strings.Builder
	builder.WriteString("Content(")
	builder.WriteString(contentPyReprString(c.text))
	if len(c.spans) > 0 {
		builder.WriteString(", spans=[")
		for index, span := range c.spans {
			if index > 0 {
				builder.WriteString(", ")
			}
			builder.WriteString("Span(")
			builder.WriteString(strconv.Itoa(span.Start))
			builder.WriteString(", ")
			builder.WriteString(strconv.Itoa(span.End))
			builder.WriteString(", style=")
			builder.WriteString(contentPyReprStyle(span.Style))
			builder.WriteString(")")
		}
		builder.WriteString("]")
	}
	builder.WriteString(")")
	return builder.String()
}

// contentPyReprString formats a Go string like a Python repr.
func contentPyReprString(value string) string {
	quote := byte('\'')
	if strings.ContainsRune(value, '\'') && !strings.ContainsRune(value, '"') {
		quote = '"'
	}
	var builder strings.Builder
	builder.WriteByte(quote)
	for _, r := range value {
		switch r {
		case '\\':
			builder.WriteString(`\\`)
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		default:
			if r == rune(quote) {
				builder.WriteByte('\\')
			}
			builder.WriteRune(r)
		}
	}
	builder.WriteByte(quote)
	return builder.String()
}

// contentPyReprStyle formats a span style for Repr.
func contentPyReprStyle(style StyleOrString) string {
	switch value := style.(type) {
	case string:
		return "style=" + contentPyReprString(value)
	case Style:
		return "style=" + value.String()
	case *Style:
		if value == nil {
			return "style=None"
		}
		return "style=" + value.String()
	case nil:
		return "style=None"
	}
	return fmt.Sprintf("style=%v", style)
}

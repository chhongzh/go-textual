package textual

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// ---------------------------------------------------------------------------
// Errors and error rendering
// ---------------------------------------------------------------------------

// StylesheetParseError is raised when the stylesheet could not be parsed
// (Python's StylesheetParseError, a StylesheetError subclass).
type StylesheetParseError struct {
	txcsserrors.StylesheetError
	// Errors is the renderable containing the rule sets that failed to parse
	// (Python's StylesheetParseError.errors).
	Errors *StylesheetErrors
}

// NewStylesheetParseError creates a StylesheetParseError.
func NewStylesheetParseError(errs *StylesheetErrors) *StylesheetParseError {
	message := ""
	if errs != nil {
		message = errs.Summary()
	}
	return &StylesheetParseError{
		StylesheetError: txcsserrors.StylesheetError{Message: message},
		Errors:          errs,
	}
}

// Error implements the error interface. Python's str() of this exception is
// the unhelpful default object representation; Go returns the summary line
// rendered by StylesheetErrors instead.
func (e *StylesheetParseError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Errors != nil {
		return e.Errors.Summary()
	}
	return ""
}

// Unwrap exposes the embedded StylesheetError.
func (e *StylesheetParseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.StylesheetError
}

// Render implements richcore.Renderable by rendering the stylesheet errors
// (Python's StylesheetParseError.__rich__).
func (e *StylesheetParseError) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	if e == nil || e.Errors == nil {
		return nil
	}
	return e.Errors.Render(console, options)
}

// StylesheetErrorEntry is a single stylesheet error: the token and its message.
// It is an alias of RuleError, the corresponding type in css_model.go.
type StylesheetErrorEntry = txcss.RuleError

// StylesheetErrors is a renderable for stylesheet errors (Python's
// StylesheetErrors).
type StylesheetErrors struct {
	// Rules are the rule sets that contained errors.
	Rules []txcss.RuleSet
	// Variables are CSS variables associated with the errors (always empty
	// in upstream, but part of the public object).
	Variables map[string]string
}

// NewStylesheetErrors creates a StylesheetErrors for the given rule sets.
func NewStylesheetErrors(rules []txcss.RuleSet) *StylesheetErrors {
	return &StylesheetErrors{Rules: rules, Variables: map[string]string{}}
}

// stylesheetErrorDedupKey uniquely identifies an error for de-duplication
// (Python's dict.fromkeys over (token, message) tuples).
type stylesheetErrorDedupKey struct {
	token   txcsstokenizer.Token
	message string
}

func stylesheetErrorMessageIdentity(message any) string {
	switch value := message.(type) {
	case string:
		return "str:" + value
	case *txcss.HelpText:
		return fmt.Sprintf("help:%p", value)
	case fmt.Stringer:
		return "str:" + value.String()
	case error:
		return "err:" + value.Error()
	default:
		return fmt.Sprintf("val:%v", value)
	}
}

// Errors returns the unique errors of the rule sets, in order of appearance
// (Python's `list(dict.fromkeys(chain.from_iterable(_rule.errors ...)))`).
func (e *StylesheetErrors) Errors() []txcss.RuleError {
	if e == nil {
		return nil
	}
	seen := make(map[stylesheetErrorDedupKey]struct{})
	var result []txcss.RuleError
	for _, rule := range e.Rules {
		for _, ruleError := range rule.Errors {
			key := stylesheetErrorDedupKey{
				token:   ruleError.Token,
				message: stylesheetErrorMessageIdentity(ruleError.Message),
			}
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, ruleError)
		}
	}
	return result
}

// ErrorCount returns the number of unique errors.
func (e *StylesheetErrors) ErrorCount() int {
	return len(e.Errors())
}

// Summary returns the final summary line without markup, e.g.
// "CSS parsing failed: 1 error found in stylesheet".
func (e *StylesheetErrors) Summary() string {
	count := e.ErrorCount()
	plural := "s"
	if count == 1 {
		plural = ""
	}
	return fmt.Sprintf("CSS parsing failed: %d error%s found in stylesheet", count, plural)
}

// summaryMarkup returns the markup of the final summary line.
func (e *StylesheetErrors) summaryMarkup() string {
	count := e.ErrorCount()
	plural := "s"
	if count == 1 {
		plural = ""
	}
	return fmt.Sprintf(" [b][red]CSS parsing failed:[/] %d error%s found in stylesheet", count, plural)
}

// stylesheetErrorLocation returns the 1-indexed line and column and the code
// for an error token, following any variable reference.
func stylesheetErrorLocation(token txcsstokenizer.Token) (lineNo, colNo int, code string) {
	if token.ReferencedBy != nil {
		return token.ReferencedBy.Location[0] + 1, token.ReferencedBy.Location[1] + 1, token.ReferencedBy.Code
	}
	return token.Location[0] + 1, token.Location[1] + 1, token.Code
}

// stylesheetErrorPath returns the path and widget/variable suffix strings shown
// in the error title.
func stylesheetErrorPath(token txcsstokenizer.Token, lineNo, colNo int) (pathString, widgetString string) {
	displayPath := token.ReadFrom.Path
	widgetVar := token.ReadFrom.Variable

	linkPath := ""
	filename := "<unknown>"
	if displayPath != "" {
		absolute, err := filepath.Abs(displayPath)
		if err != nil {
			absolute = displayPath
		}
		linkPath = absolute
		filename = filepath.Base(linkPath)
	}

	if widgetVar != "" {
		if linkPath != "" {
			pathString = linkPath
		} else {
			pathString = filename
		}
		widgetString = fmt.Sprintf(" in %s:%d:%d", widgetVar, lineNo, colNo)
		return pathString, widgetString
	}
	if linkPath != "" {
		pathString = linkPath
	} else {
		pathString = filename
	}
	return fmt.Sprintf("%s:%d:%d", pathString, lineNo, colNo), ""
}

// stylesheetSnippetLines returns the numbered source lines around lineNo
// (1-indexed), covering max(1, lineNo-2) through lineNo+2.
func stylesheetSnippetLines(code string, lineNo int) []string {
	rawLines := txcsstokenizer.CssSplitLines(code)
	lines := make([]string, len(rawLines))
	for index, line := range rawLines {
		lines[index] = strings.TrimRight(line, "\r\n\v\f\x1c\x1d\x1e\u0085\u2028\u2029")
	}
	start := lineNo - 2
	if start < 1 {
		start = 1
	}
	end := lineNo + 2
	if end > len(lines) {
		end = len(lines)
	}
	snippet := make([]string, 0, end-start+1)
	for number := start; number <= end; number++ {
		marker := "  "
		if number == lineNo {
			marker = "> "
		}
		snippet = append(snippet, fmt.Sprintf("%s%4d %s", marker, number, lines[number-1]))
	}
	return snippet
}

// cssPyNone is Python's None repr, used in CSS error and query formatting.
const cssPyNone = "None"

// stylesheetErrorMessageText renders an error message to plain text.
func stylesheetErrorMessageText(message any) string {
	switch value := message.(type) {
	case nil:
		return cssPyNone
	case string:
		return value
	case *txcss.HelpText:
		return value.PlainText()
	case fmt.Stringer:
		return value.String()
	case error:
		return value.Error()
	default:
		return fmt.Sprint(message)
	}
}

// PlainText returns a plain-text rendering of the errors (see Render for the
// rich rendering).
func (e *StylesheetErrors) PlainText() string {
	if e == nil {
		return ""
	}
	var builder strings.Builder
	for _, ruleError := range e.Errors() {
		lineNo, colNo, code := stylesheetErrorLocation(ruleError.Token)
		pathString, widgetString := stylesheetErrorPath(ruleError.Token, lineNo, colNo)
		builder.WriteByte('\n')
		builder.WriteString("Error at ")
		builder.WriteString(pathString)
		builder.WriteString(widgetString)
		builder.WriteByte('\n')
		for _, line := range stylesheetSnippetLines(code, lineNo) {
			builder.WriteString(line)
			builder.WriteByte('\n')
		}
		builder.WriteByte('\n')
		for _, line := range strings.Split(stylesheetErrorMessageText(ruleError.Message), "\n") {
			builder.WriteString("   ")
			builder.WriteString(line)
			builder.WriteByte('\n')
		}
	}
	builder.WriteByte('\n')
	builder.WriteString(e.Summary())
	builder.WriteByte('\n')
	return builder.String()
}

// String returns the plain-text rendering of the errors.
func (e *StylesheetErrors) String() string {
	return e.PlainText()
}

// helpIndentSegments prefixes every line of segments with prefix.
func helpIndentSegments(segments []richcore.Segment, prefix string) []richcore.Segment {
	var result []richcore.Segment
	atLineStart := true
	for _, segment := range segments {
		if segment.Control != nil {
			result = append(result, segment)
			continue
		}
		parts := strings.Split(segment.Text, "\n")
		for index, part := range parts {
			if index > 0 {
				result = append(result, richcore.Segment{Text: "\n"})
				atLineStart = true
			}
			if part != "" {
				if atLineStart {
					result = append(result, richcore.Segment{Text: prefix})
					atLineStart = false
				}
				result = append(result, richcore.Segment{Text: part, Style: segment.Style})
			}
		}
	}
	return result
}

// Render implements richcore.Renderable (Python's StylesheetErrors.__rich_console__).
//
// rich's Panel, Syntax and Padding widgets are not yet part of go-rich, so the
// title, source snippet and message are rendered directly instead of being
// wrapped in a panel.
func (e *StylesheetErrors) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	if e == nil {
		return nil
	}
	console = txcss.HelpConsole(console)
	options = txcss.HelpNormalizeOptions(console, options)

	var segments []richcore.Segment
	appendLine := func(line []richcore.Segment) {
		segments = append(segments, line...)
		segments = append(segments, richcore.SegmentLine())
	}

	for _, ruleError := range e.Errors() {
		lineNo, colNo, code := stylesheetErrorLocation(ruleError.Token)
		pathString, widgetString := stylesheetErrorPath(ruleError.Token, lineNo, colNo)
		segments = append(segments, richcore.SegmentLine())

		title := richcore.NewText("Error at "+pathString+widgetString, richcore.WithTextStyle("bold red"))
		appendLine(console.Render(title, &options))

		for _, line := range stylesheetSnippetLines(code, lineNo) {
			appendLine(console.Render(richcore.NewText(line), &options))
		}

		segments = append(segments, richcore.SegmentLine())
		switch message := ruleError.Message.(type) {
		case *txcss.HelpText:
			if message != nil {
				messageOptions := options
				if messageOptions.MaxWidth > 3 {
					messageOptions.MaxWidth -= 3
					messageOptions.Size.Width = messageOptions.MaxWidth
				}
				rendered := message.Render(console, messageOptions)
				segments = append(segments, helpIndentSegments(rendered, "   ")...)
			}
		default:
			text := stylesheetErrorMessageText(ruleError.Message)
			for _, line := range strings.Split(text, "\n") {
				appendLine(console.Render(richcore.NewText("   "+line), &options))
			}
		}
		segments = append(segments, richcore.SegmentLine())
	}

	segments = append(segments, richcore.SegmentLine())
	summary := txcss.HelpMarkupAndHighlight(e.summaryMarkup())
	segments = append(segments, console.Render(summary, &options)...)
	return segments
}

// ---------------------------------------------------------------------------
// CssSource
// ---------------------------------------------------------------------------

// CssSource contains the CSS content and whether or not the CSS comes from
// user defined stylesheets vs widget-level stylesheets (Python's CssSource).
type CssSource struct { //nolint:revive // established exported name kept for API compatibility
	// Content is the CSS as a string.
	Content string
	// IsDefaults is true if the CSS is default (i.e. that defined at the
	// widget level). False if it's user CSS (which overrides the defaults).
	IsDefaults bool
	// TieBreaker is the specificity tie breaker.
	TieBreaker int
	// Scope is the scope of the CSS ("" for global scope).
	Scope string
}

// CssSourceOption configures NewCssSource.
type CssSourceOption func(*CssSource) //nolint:revive // established exported name kept for API compatibility

// WithCssSourceTieBreaker sets the tie breaker.
func WithCssSourceTieBreaker(tieBreaker int) CssSourceOption { //nolint:revive // established exported name kept for API compatibility
	return func(source *CssSource) { source.TieBreaker = tieBreaker }
}

// WithCssSourceScope sets the scope.
func WithCssSourceScope(scope string) CssSourceOption { //nolint:revive // established exported name kept for API compatibility
	return func(source *CssSource) { source.Scope = scope }
}

// NewCssSource creates a CssSource with Python's default tie_breaker 0 and
// scope "".
func NewCssSource(content string, isDefaults bool, options ...CssSourceOption) CssSource { //nolint:revive // established exported name kept for API compatibility
	source := CssSource{Content: content, IsDefaults: isDefaults}
	for _, option := range options {
		if option != nil {
			option(&source)
		}
	}
	return source
}

// ---------------------------------------------------------------------------
// Stylesheet
// ---------------------------------------------------------------------------

// stylesheetParseCacheKey is the key of Stylesheet._parse_cache.
type stylesheetParseCacheKey struct {
	css            string
	readFrom       txcsstypes.CSSLocation
	isDefaultRules bool
	tieBreaker     int
	scope          string
}

// VisualStyleParser parses a visual style string (such as
// "bold white 90% on $primary") into the port's Style value. It is the
// counterpart of textual.markup.parse_style, which is ported separately.
type VisualStyleParser func(styleText string) (any, error)

var (
	visualStyleParserMu sync.RWMutex
	visualStyleParser   VisualStyleParser
)

// RegisterVisualStyleParser registers the parser used by
// Stylesheet.ParseStyle. Passing nil clears it.
func RegisterVisualStyleParser(parser VisualStyleParser) {
	visualStyleParserMu.Lock()
	defer visualStyleParserMu.Unlock()
	visualStyleParser = parser
}

// Stylesheet is a Stylesheet generated from Textual CSS (Python's Stylesheet).
type Stylesheet struct {
	// mu guards all stylesheet state below. In Python the asyncio event loop
	// serializes stylesheet access, but in Go widget message pumps mount
	// children (PostRegister -> AddSource) on separate goroutines while other
	// pumps and the screen pump apply styles (RulesMap / Parse), so every
	// access must be synchronized.
	mu sync.Mutex

	// Source holds the CSS sources in insertion order (Python's source dict;
	// the order of keys is tracked separately because Go maps are unordered).
	Source map[txcsstypes.CSSLocation]CssSource
	// sourceOrder tracks the insertion order of Source keys.
	sourceOrder []txcsstypes.CSSLocation

	// fsys is the filesystem used by Read/ReadAll (nil means the OS
	// filesystem). See WithStylesheetFS and Stylesheet.SetFS in fs.go.
	fsys fs.FS

	rules    []txcss.RuleSet
	rulesMap map[string][]*txcss.RuleSet

	variables           map[string]string
	variableTokensCache map[string][]txcsstokenizer.Token

	requireParse bool
	invalidCSS   map[string]struct{}

	parseCache      *txpycompat.LRUCache[stylesheetParseCacheKey, []txcss.RuleSet]
	styleParseCache *txpycompat.LRUCache[string, any]

	// applyLock serializes style application. Unlike Python's single event
	// loop, Go widget pumps and the screen pump may apply styles concurrently;
	// RulesMap lazy initialization, component styles and node rule replacement
	// all mutate shared node/stylesheet state. Re-entrant because Apply calls
	// itself for component-class virtual nodes.
	applyLock *RLock
}

// StylesheetOption configures NewStylesheet.
type StylesheetOption func(*Stylesheet)

// WithStylesheetVariables sets CSS variables (Python's variables keyword
// argument).
func WithStylesheetVariables(variables map[string]string) StylesheetOption {
	return func(stylesheet *Stylesheet) {
		if variables == nil {
			variables = map[string]string{}
		}
		stylesheet.variables = variables
	}
}

// NewStylesheet creates an empty Stylesheet (Python's Stylesheet()).
func NewStylesheet(options ...StylesheetOption) *Stylesheet {
	stylesheet := &Stylesheet{
		Source:          map[txcsstypes.CSSLocation]CssSource{},
		rules:           make([]txcss.RuleSet, 0),
		variables:       map[string]string{},
		invalidCSS:      map[string]struct{}{},
		parseCache:      txpycompat.NewLRUCache[stylesheetParseCacheKey, []txcss.RuleSet](64),
		styleParseCache: txpycompat.NewLRUCache[string, any](1024 * 4),
		applyLock:       NewRLock(),
	}
	for _, option := range options {
		if option != nil {
			option(stylesheet)
		}
	}
	return stylesheet
}

func (s *Stylesheet) ensureCaches() {
	if s.parseCache == nil {
		s.parseCache = txpycompat.NewLRUCache[stylesheetParseCacheKey, []txcss.RuleSet](64)
	}
	if s.styleParseCache == nil {
		s.styleParseCache = txpycompat.NewLRUCache[string, any](1024 * 4)
	}
	if s.invalidCSS == nil {
		s.invalidCSS = map[string]struct{}{}
	}
}

// setSourceLocked adds or replaces a CSS source. Callers must hold s.mu.
func (s *Stylesheet) setSourceLocked(location txcsstypes.CSSLocation, source CssSource) {
	if s.Source == nil {
		s.Source = map[txcsstypes.CSSLocation]CssSource{}
	}
	if _, exists := s.Source[location]; !exists {
		s.sourceOrder = append(s.sourceOrder, location)
	}
	s.Source[location] = source
}

// sourceLocations returns the keys of Source in insertion order, with any
// keys added directly to the map appended in sorted order for determinism.
// Callers must hold s.mu.
func (s *Stylesheet) sourceLocations() []txcsstypes.CSSLocation {
	seen := make(map[txcsstypes.CSSLocation]struct{}, len(s.Source))
	locations := make([]txcsstypes.CSSLocation, 0, len(s.Source))
	for _, location := range s.sourceOrder {
		if _, ok := s.Source[location]; !ok {
			continue
		}
		if _, duplicate := seen[location]; duplicate {
			continue
		}
		seen[location] = struct{}{}
		locations = append(locations, location)
	}
	var remaining []txcsstypes.CSSLocation
	for location := range s.Source {
		if _, ok := seen[location]; !ok {
			remaining = append(remaining, location)
		}
	}
	sort.Slice(remaining, func(i, j int) bool {
		if remaining[i].Path != remaining[j].Path {
			return remaining[i].Path < remaining[j].Path
		}
		return remaining[i].Variable < remaining[j].Variable
	})
	return append(locations, remaining...)
}

// variableTokens returns the tokenized CSS variables (Python's
// _variable_tokens property). Callers must hold s.mu.
func (s *Stylesheet) variableTokens() (map[string][]txcsstokenizer.Token, error) {
	if s.variableTokensCache != nil {
		return s.variableTokensCache, nil
	}
	tokens, err := txcsstokenizer.TokenizeValues(s.variables)
	if err != nil {
		return nil, err
	}
	s.variableTokensCache = tokens
	return tokens, nil
}

// ensureRulesLocked triggers a lazy parse if required (Python's rules
// property). Callers must hold s.mu.
func (s *Stylesheet) ensureRulesLocked() ([]txcss.RuleSet, error) {
	if s.requireParse {
		if err := s.parseLocked(); err != nil {
			return nil, err
		}
	}
	if s.rules == nil {
		s.rules = make([]txcss.RuleSet, 0)
	}
	return s.rules, nil
}

// Rules returns the list of rule sets, parsing the source if required
// (Python's rules property). Errors from the lazy parse are returned.
func (s *Stylesheet) Rules() ([]txcss.RuleSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureRulesLocked()
}

// rulesMapLocked builds or returns the selector -> rules map. Callers must
// hold s.mu.
func (s *Stylesheet) rulesMapLocked() (map[string][]*txcss.RuleSet, error) {
	if s.rulesMap != nil {
		return s.rulesMap, nil
	}
	if _, err := s.ensureRulesLocked(); err != nil {
		return nil, err
	}
	rulesMap := make(map[string][]*txcss.RuleSet)
	for index := range s.rules {
		rule := &s.rules[index]
		for name := range rule.SelectorNames {
			rulesMap[name] = append(rulesMap[name], rule)
		}
	}
	s.rulesMap = rulesMap
	return rulesMap, nil
}

// RulesMap returns a structure mapping a selector on to a list of rules
// (Python's rules_map property).
func (s *Stylesheet) RulesMap() (map[string][]*txcss.RuleSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rulesMapLocked()
}

// stylesheetRulesSnapshot is a consistent view of the parsed rules and their
// selector map, taken under the stylesheet lock.
type stylesheetRulesSnapshot struct {
	rules    []txcss.RuleSet
	rulesMap map[string][]*txcss.RuleSet
}

// rulesMapAndRules returns a consistent snapshot of the rules and selector
// map. The rules slice is replaced (never mutated in place) when the
// stylesheet is reparsed, so the snapshot stays valid without the lock.
func (s *Stylesheet) rulesMapAndRules() (stylesheetRulesSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rulesMap, err := s.rulesMapLocked()
	if err != nil {
		return stylesheetRulesSnapshot{}, err
	}
	return stylesheetRulesSnapshot{rules: s.rules, rulesMap: rulesMap}, nil
}

// CSS returns the equivalent TCSS for this stylesheet (Python's css property).
func (s *Stylesheet) CSS() (string, error) {
	rules, err := s.Rules()
	if err != nil {
		return "", err
	}
	parts := make([]string, len(rules))
	for index := range rules {
		parts[index] = rules[index].CSS()
	}
	return strings.Join(parts, "\n\n"), nil
}

// Copy creates a copy of this stylesheet (Python's Stylesheet.copy). As in
// Python, the copy does not carry the parsed rules or the require-parse flag,
// so its Rules() returns an empty list until sources are added or parsed.
func (s *Stylesheet) Copy() *Stylesheet {
	s.mu.Lock()
	variables := make(map[string]string, len(s.variables))
	for name, value := range s.variables {
		variables[name] = value
	}
	source := make(map[txcsstypes.CSSLocation]CssSource, len(s.Source))
	for location, value := range s.Source {
		source[location] = value
	}
	sourceOrder := append([]txcsstypes.CSSLocation(nil), s.sourceOrder...)
	fsys := s.fsys
	s.mu.Unlock()

	stylesheet := NewStylesheet(WithStylesheetVariables(variables))
	stylesheet.Source = source
	stylesheet.sourceOrder = sourceOrder
	stylesheet.fsys = fsys
	return stylesheet
}

// SetVariables sets CSS variables (Python's Stylesheet.set_variables).
func (s *Stylesheet) SetVariables(variables map[string]string) {
	if variables == nil {
		variables = map[string]string{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.variables = variables
	s.variableTokensCache = nil
	s.invalidCSS = map[string]struct{}{}
	s.ensureCaches()
	s.parseCache.Clear()
	s.styleParseCache.Clear()
}

// ParseStyle parses a visual Style (Python's Stylesheet.parse_style). A
// non-string value is returned unchanged (Python: an existing Style instance).
// String values are parsed with the parser registered via
// RegisterVisualStyleParser and cached.
func (s *Stylesheet) ParseStyle(styleText any) (any, error) {
	text, isString := styleText.(string)
	if !isString {
		return styleText, nil
	}
	s.mu.Lock()
	s.ensureCaches()
	cache := s.styleParseCache
	s.mu.Unlock()
	if cached, ok := cache.Get(text); ok {
		return cached, nil
	}
	visualStyleParserMu.RLock()
	parser := visualStyleParser
	visualStyleParserMu.RUnlock()
	if parser == nil {
		return nil, txcsserrors.NewStylesheetError("visual style parser is not registered")
	}
	style, err := parser(text)
	if err != nil {
		return nil, err
	}
	cache.Set(text, style)
	return style, nil
}

// parseRules parses CSS and returns rules (Python's _parse_rules). Callers
// must hold s.mu.
func (s *Stylesheet) parseRules(css string, readFrom txcsstypes.CSSLocation, isDefaultRules bool, tieBreaker int, scope string) ([]txcss.RuleSet, error) {
	s.ensureCaches()
	cacheKey := stylesheetParseCacheKey{
		css:            css,
		readFrom:       readFrom,
		isDefaultRules: isDefaultRules,
		tieBreaker:     tieBreaker,
		scope:          scope,
	}
	if cached, ok := s.parseCache.Get(cacheKey); ok {
		return cached, nil
	}
	variableTokens, err := s.variableTokens()
	if err != nil {
		if txcsstokenizer.IsTokenError(err) {
			return nil, err
		}
		return nil, txcsserrors.NewStylesheetError("failed to parse css; " + err.Error())
	}
	rules, err := txcss.Parse(
		scope,
		css,
		readFrom,
		txcss.WithVariableTokens(variableTokens),
		txcss.WithIsDefaultRules(isDefaultRules),
		txcss.WithTieBreaker(tieBreaker),
	)
	if err != nil {
		if txcsstokenizer.IsTokenError(err) {
			return nil, err
		}
		return nil, txcsserrors.NewStylesheetError("failed to parse css; " + err.Error())
	}
	s.parseCache.Set(cacheKey, rules)
	return rules, nil
}

// stylesheetExpandUser expands a leading "~" like os.path.expanduser.
func stylesheetExpandUser(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// Read reads a Textual CSS file (Python's Stylesheet.read).
func (s *Stylesheet) Read(filename string) error {
	s.mu.Lock()
	fsys := s.fsys
	s.mu.Unlock()
	var data []byte
	var locationPath string
	if fsys != nil {
		name, ok := cssFSValidPath(filename)
		if !ok {
			return txcsserrors.NewStylesheetError("unable to read CSS file " + txcssscalar.ScalarPyReprString(filename))
		}
		read, err := fs.ReadFile(fsys, name)
		if err != nil || !utf8.Valid(read) {
			return txcsserrors.NewStylesheetError("unable to read CSS file " + txcssscalar.ScalarPyReprString(filename))
		}
		data = read
		locationPath = name
	} else {
		filename = stylesheetExpandUser(filename)
		read, err := os.ReadFile(filename)
		if err != nil || !utf8.Valid(read) {
			return txcsserrors.NewStylesheetError("unable to read CSS file " + txcssscalar.ScalarPyReprString(filename))
		}
		absolute, err := filepath.Abs(filename)
		if err != nil {
			return txcsserrors.NewStylesheetError("unable to read CSS file " + txcssscalar.ScalarPyReprString(filename))
		}
		data = read
		locationPath = absolute
	}
	// Python opens the file in text mode, which translates universal
	// newlines (\r\n and \r) to \n.
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	location := txcsstypes.CSSLocation{Path: locationPath, Variable: ""}
	s.mu.Lock()
	s.setSourceLocked(location, CssSource{Content: content, IsDefaults: false, TieBreaker: 0, Scope: ""})
	s.requireParse = true
	s.mu.Unlock()
	return nil
}

// ReadAll reads multiple CSS files, in order (Python's Stylesheet.read_all).
func (s *Stylesheet) ReadAll(paths ...string) error {
	for _, path := range paths {
		if err := s.Read(path); err != nil {
			return err
		}
	}
	return nil
}

// HasSource checks if the stylesheet has this CSS source already (Python's
// Stylesheet.has_source).
func (s *Stylesheet) HasSource(path string, classVar ...string) bool {
	variable := ""
	if len(classVar) > 0 {
		variable = classVar[0]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.Source[txcsstypes.CSSLocation{Path: path, Variable: variable}]
	return ok
}

// AddSourceOption configures AddSource.
type AddSourceOption func(*addSourceConfig)

type addSourceConfig struct {
	readFrom     txcsstypes.CSSLocation
	hasReadFrom  bool
	isDefaultCSS bool
	tieBreaker   int
	scope        string
}

// WithSourceReadFrom sets the original source location of the CSS.
func WithSourceReadFrom(readFrom txcsstypes.CSSLocation) AddSourceOption {
	return func(config *addSourceConfig) {
		config.readFrom = readFrom
		config.hasReadFrom = true
	}
}

// WithSourceIsDefaultCSS marks the CSS as defined at the widget level.
func WithSourceIsDefaultCSS(isDefaultCSS bool) AddSourceOption {
	return func(config *addSourceConfig) { config.isDefaultCSS = isDefaultCSS }
}

// WithSourceTieBreaker sets the priority of this source.
func WithSourceTieBreaker(tieBreaker int) AddSourceOption {
	return func(config *addSourceConfig) { config.tieBreaker = tieBreaker }
}

// WithSourceScope sets the CSS type name scope ("" for no scope).
func WithSourceScope(scope string) AddSourceOption {
	return func(config *addSourceConfig) { config.scope = scope }
}

// stylesheetSourceHash returns a deterministic stand-in for Python's
// str(hash(css)) used when no read_from location is given.
func stylesheetSourceHash(css string) string {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(css))
	return strconv.FormatInt(int64(hasher.Sum64()), 10) //nolint:gosec // G115 intentional two's-complement reinterpretation for a signed hash
}

// AddSource adds CSS from a string (Python's Stylesheet.add_source).
func (s *Stylesheet) AddSource(css string, options ...AddSourceOption) {
	config := addSourceConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	readFrom := config.readFrom
	if !config.hasReadFrom {
		readFrom = txcsstypes.CSSLocation{Path: "", Variable: stylesheetSourceHash(css)}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, exists := s.Source[readFrom]; exists && existing.Content == css {
		if existing.TieBreaker > config.tieBreaker {
			existing.TieBreaker = config.tieBreaker
			s.Source[readFrom] = existing
		}
		return
	}
	s.setSourceLocked(readFrom, CssSource{
		Content:    css,
		IsDefaults: config.isDefaultCSS,
		TieBreaker: config.tieBreaker,
		Scope:      config.scope,
	})
	s.requireParse = true
	s.rulesMap = nil
}

// Parse parses the source in the stylesheet (Python's Stylesheet.parse).
func (s *Stylesheet) Parse() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parseLocked()
}

// parseLocked implements Parse; callers must hold s.mu.
func (s *Stylesheet) parseLocked() error {
	s.ensureCaches()
	rules := make([]txcss.RuleSet, 0)
	for _, readFrom := range s.sourceLocations() {
		source := s.Source[readFrom]
		if _, invalid := s.invalidCSS[source.Content]; invalid {
			continue
		}
		cssRules, err := s.parseRules(source.Content, readFrom, source.IsDefaults, source.TieBreaker, source.Scope)
		if err != nil {
			s.invalidCSS[source.Content] = struct{}{}
			return err
		}
		hasErrors := false
		for index := range cssRules {
			if len(cssRules[index].Errors) > 0 {
				hasErrors = true
				break
			}
		}
		if hasErrors {
			errorRenderable := NewStylesheetErrors(cssRules)
			s.invalidCSS[source.Content] = struct{}{}
			return NewStylesheetParseError(errorRenderable)
		}
		rules = append(rules, cssRules...)
	}
	s.rules = rules
	s.requireParse = false
	s.rulesMap = nil
	return nil
}

// Reparse re-parses the source, applying new variables (Python's
// Stylesheet.reparse).
func (s *Stylesheet) Reparse() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	variables := make(map[string]string, len(s.variables))
	for name, value := range s.variables {
		variables[name] = value
	}
	stylesheet := NewStylesheet(WithStylesheetVariables(variables))
	for _, readFrom := range s.sourceLocations() {
		source := s.Source[readFrom]
		stylesheet.AddSource(
			source.Content,
			WithSourceReadFrom(readFrom),
			WithSourceIsDefaultCSS(source.IsDefaults),
			WithSourceTieBreaker(source.TieBreaker),
			WithSourceScope(source.Scope),
		)
	}
	if err := stylesheet.Parse(); err != nil {
		for css := range stylesheet.invalidCSS {
			s.ensureCaches()
			s.invalidCSS[css] = struct{}{}
		}
		return err
	}
	s.rules = stylesheet.rules
	s.rulesMap = nil
	s.Source = stylesheet.Source
	s.sourceOrder = stylesheet.sourceOrder
	s.requireParse = false
	return nil
}

// ---------------------------------------------------------------------------
// Applying styles to DOM nodes
// ---------------------------------------------------------------------------

// StylesheetCacheKey is the key used by the apply cache. It captures the
// attributes used by Python's cache key: parent, id (when a rule exists for
// it), classes, pseudo classes and CSS type name.
type StylesheetCacheKey struct {
	Parent        string
	ID            string
	Classes       string
	PseudoClasses string
	CSSTypeName   string
}

// StylesheetCache caches computed rule maps across a group of nodes
// (Python's `cache: dict[tuple, RulesMap]`).
type StylesheetCache map[StylesheetCacheKey]txcss.RulesMap

// StylesheetPseudoFlags records which pseudo-class related styles a node has
// (Python's DOMNode._has_hover_style, _has_focus_within, _has_order_style and
// _has_odd_or_even).
type StylesheetPseudoFlags struct {
	HasHoverStyle  bool
	HasFocusWithin bool
	HasOrderStyle  bool
	HasOddOrEven   bool
}

// StylesheetPseudoFlagNode is optionally implemented by nodes that store the
// pseudo-class style flags computed by Stylesheet.Apply.
type StylesheetPseudoFlagNode interface {
	SetPseudoStyleFlags(flags StylesheetPseudoFlags)
}

// StylesheetNotifyNode is optionally implemented by nodes notified when their
// styles are replaced (Python's DOMNode.notify_style_update).
type StylesheetNotifyNode interface {
	NotifyStyleUpdate()
}

// StylesheetAnimator is the subset of an App's animator used by animated rule
// replacement (Python's node.app.animator).
type StylesheetAnimator interface {
	// IsBeingAnimated reports whether a previous animation is scheduled for
	// the key on the target styles.
	IsBeingAnimated(target *txcss.Styles, key string) bool
	// Animate animates the attribute on the target styles.
	Animate(target *txcss.Styles, key string, value any, options ...txcss.AnimateOption)
}

// StylesheetAnimatorNode is optionally implemented by nodes that expose an
// animator for CSS transitions.
type StylesheetAnimatorNode interface {
	StylesheetAnimator() StylesheetAnimator
}

// StylesheetScrollableNode is optionally implemented by scrollable widgets so
// that UpdateNodes can apply styles to their scrollbar nodes.
type StylesheetScrollableNode interface {
	IsScrollable() bool
	ShowVerticalScrollbar() bool
	ShowHorizontalScrollbar() bool
	ScrollbarSizeVertical() int
	ScrollbarSizeHorizontal() int
	VerticalScrollbar() any
	HorizontalScrollbar() any
	ScrollbarCorner() any
}

// StylesheetComponentNodeFactory creates a virtual node with the given CSS
// classes attached to parent, used to resolve component class styles (Python's
// `DOMNode(classes=component)` followed by `virtual_node._attach(node)`).
type StylesheetComponentNodeFactory func(parent any, component string) any

var (
	stylesheetComponentFactoryMu sync.RWMutex
	stylesheetComponentFactory   StylesheetComponentNodeFactory
)

// RegisterStylesheetComponentNodeFactory registers the factory used to create
// virtual component class nodes. Passing nil clears it.
func RegisterStylesheetComponentNodeFactory(factory StylesheetComponentNodeFactory) {
	stylesheetComponentFactoryMu.Lock()
	defer stylesheetComponentFactoryMu.Unlock()
	stylesheetComponentFactory = factory
}

// stylesheetPseudoClassesExcludedFromCache are pseudo classes which iterate
// over multiple nodes and therefore cannot be used in a cache key (Python's
// _EXCLUDE_PSEUDO_CLASSES_FROM_CACHE).
var stylesheetPseudoClassesExcludedFromCache = map[string]struct{}{
	"first-of-type": {},
	"last-of-type":  {},
	"first-child":   {},
	"last-child":    {},
	"odd":           {},
	"even":          {},
	"focus-within":  {},
	"empty":         {},
}

// ApplyOption configures Stylesheet.Apply.
type ApplyOption func(*applyConfig)

type applyConfig struct {
	animate bool
	cache   StylesheetCache
}

// WithApplyAnimate enables CSS animation for changed rules.
func WithApplyAnimate(animate bool) ApplyOption {
	return func(config *applyConfig) { config.animate = animate }
}

// WithApplyCache supplies a cache shared across a group of nodes.
func WithApplyCache(cache StylesheetCache) ApplyOption {
	return func(config *applyConfig) { config.cache = cache }
}

// stylesheetCheckRule returns the specificities of the selector sets of a rule
// set that match the CSS path (Python's Stylesheet._check_rule).
func (s *Stylesheet) checkRule(ruleSet *txcss.RuleSet, cssPathNodes []txcss.SelectorNode) []txcsstypes.Specificity3 {
	var specificities []txcsstypes.Specificity3
	for _, selectorSet := range ruleSet.SelectorSet {
		if txcss.CheckSelectors(selectorSet.Selectors, cssPathNodes) {
			specificities = append(specificities, selectorSet.Specificity)
		}
	}
	return specificities
}

// stylesheetNodeIdentity returns a comparable identity for a node.
func stylesheetNodeIdentity(node any) string {
	if node == nil {
		return ""
	}
	value := reflect.ValueOf(node)
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		if value.IsNil() {
			return ""
		}
		if value.Kind() == reflect.Pointer {
			return fmt.Sprintf("%T:%x", node, value.Pointer())
		}
		return fmt.Sprintf("%T:%x", node, value.Pointer())
	default:
		return fmt.Sprintf("%T:%v", node, node)
	}
}

// stylesheetReflectStringSet converts a reflected value to a sorted, unique
// list of strings. Supported shapes: slice/array of strings, map with string
// keys, or a space-separated string.
func stylesheetReflectStringSet(value reflect.Value) ([]string, bool) {
	if !value.IsValid() {
		return nil, false
	}
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	var result []string
	switch value.Kind() {
	case reflect.Slice, reflect.Array:
		result = make([]string, 0, value.Len())
		for index := 0; index < value.Len(); index++ {
			item := value.Index(index)
			for item.Kind() == reflect.Interface && !item.IsNil() {
				item = item.Elem()
			}
			if item.Kind() != reflect.String {
				return nil, false
			}
			result = append(result, item.String())
		}
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return nil, false
		}
		result = make([]string, 0, value.Len())
		iter := value.MapRange()
		for iter.Next() {
			result = append(result, iter.Key().String())
		}
	case reflect.String:
		result = strings.Fields(value.String())
	default:
		return nil, false
	}
	sort.Strings(result)
	unique := result[:0]
	for _, item := range result {
		if len(unique) == 0 || unique[len(unique)-1] != item {
			unique = append(unique, item)
		}
	}
	return unique, true
}

// stylesheetCallStringSet calls a zero-argument method returning a string set.
func stylesheetCallStringSet(node any, methodNames ...string) ([]string, bool) {
	if node == nil {
		return nil, false
	}
	value := reflect.ValueOf(node)
	for _, name := range methodNames {
		method := value.MethodByName(name)
		if !method.IsValid() || method.Type().NumIn() != 0 || method.Type().NumOut() != 1 {
			continue
		}
		if values, ok := stylesheetReflectStringSet(method.Call(nil)[0]); ok {
			return values, true
		}
	}
	return nil, false
}

// stylesheetCallString calls a zero-argument method returning a string.
func stylesheetCallString(node any, methodNames ...string) (string, bool) {
	if node == nil {
		return "", false
	}
	value := reflect.ValueOf(node)
	for _, name := range methodNames {
		method := value.MethodByName(name)
		if !method.IsValid() || method.Type().NumIn() != 0 || method.Type().NumOut() != 1 {
			continue
		}
		result := method.Call(nil)[0]
		for result.Kind() == reflect.Interface || result.Kind() == reflect.Pointer {
			if result.IsNil() {
				return "", false
			}
			result = result.Elem()
		}
		if result.Kind() == reflect.String {
			return result.String(), true
		}
	}
	return "", false
}

// stylesheetNodeSelectorNames returns Python's DOMNode._selector_names.
func (s *Stylesheet) nodeSelectorNames(node any) ([]string, bool) {
	if names, ok := stylesheetCallStringSet(node, "SelectorNames", "CSSSelectorNames"); ok {
		return names, true
	}
	classes, hasClasses := stylesheetCallStringSet(node, "Classes", "ClassNames", "CSSClasses", "ClassList")
	typeNames, hasTypes := stylesheetCallStringSet(node, "CSSTypeNames", "CSSTypes", "CSSNodeTypeNames")
	if !hasTypes {
		if typeName, ok := stylesheetCallString(node, "CSSTypeName", "CSSNodeTypeName"); ok {
			typeNames = []string{typeName}
			hasTypes = true
		}
	}
	if !hasClasses || !hasTypes {
		return nil, false
	}
	seen := map[string]struct{}{}
	names := make([]string, 0, 1+len(classes)+len(typeNames))
	add := func(name string) {
		if _, exists := seen[name]; exists {
			return
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	add("*")
	for _, className := range classes {
		add("." + className)
	}
	for _, typeName := range typeNames {
		add(typeName)
	}
	if selectorNode, ok := node.(txcss.SelectorNode); ok {
		if id := selectorNode.CSSNodeID(); id != "" {
			add("#" + id)
		}
	}
	return names, true
}

// stylesheetNodeClasses returns a deterministic key for a node's classes.
func (s *Stylesheet) nodeClassesKey(node any) (string, bool) {
	if classes, ok := stylesheetCallStringSet(node, "Classes", "ClassNames", "CSSClasses", "ClassList"); ok {
		return strings.Join(classes, "\x00"), true
	}
	if names, ok := s.nodeSelectorNames(node); ok {
		var classes []string
		for _, name := range names {
			if strings.HasPrefix(name, ".") {
				classes = append(classes, name[1:])
			}
		}
		sort.Strings(classes)
		return strings.Join(classes, "\x00"), true
	}
	return "", false
}

// stylesheetNodeTypeName returns a deterministic key for a node's CSS type
// names (Python's _css_type_name).
func (s *Stylesheet) nodeTypeNameKey(node any) (string, bool) {
	if name, ok := stylesheetCallString(node, "CSSTypeName", "CSSNodeTypeName"); ok {
		return name, true
	}
	if names, ok := stylesheetCallStringSet(node, "CSSTypeNames", "CSSTypes", "CSSNodeTypeNames"); ok {
		return strings.Join(names, "\x00"), true
	}
	if selectorNames, ok := s.nodeSelectorNames(node); ok {
		var types []string
		for _, name := range selectorNames {
			if name == "*" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "#") {
				continue
			}
			types = append(types, name)
		}
		sort.Strings(types)
		return strings.Join(types, "\x00"), true
	}
	return "", false
}

// stylesheetNodePseudoKey returns a deterministic key for a node's pseudo
// classes (Python's _pseudo_classes_cache_key). It prefers an explicit
// PseudoClassesCacheKey method and otherwise probes the known pseudo classes
// through SelectorNode.HasPseudoClasses.
func stylesheetNodePseudoKey(node any) string {
	if provider, ok := node.(interface{ PseudoClassesCacheKey() any }); ok {
		return fmt.Sprint(provider.PseudoClassesCacheKey())
	}
	if provider, ok := node.(interface{ PseudoClassesCacheKey() string }); ok {
		return provider.PseudoClassesCacheKey()
	}
	selectorNode, ok := node.(txcss.SelectorNode)
	if !ok {
		return ""
	}
	var present []string
	for name := range txcssconstants.ValidPseudoClasses {
		if selectorNode.HasPseudoClasses(map[string]struct{}{name: {}}) {
			present = append(present, name)
		}
	}
	sort.Strings(present)
	return strings.Join(present, "\x00")
}

// cacheKeyForNode builds the apply cache key, or reports false when the node
// does not expose enough information to build one safely.
func (s *Stylesheet) cacheKeyForNode(node any, rulesMap map[string][]*txcss.RuleSet) (StylesheetCacheKey, bool) {
	classes, ok := s.nodeClassesKey(node)
	if !ok {
		return StylesheetCacheKey{}, false
	}
	typeName, ok := s.nodeTypeNameKey(node)
	if !ok {
		return StylesheetCacheKey{}, false
	}
	id := ""
	if selectorNode, ok := node.(txcss.SelectorNode); ok {
		id = selectorNode.CSSNodeID()
	} else if value, ok := stylesheetCallString(node, "CSSNodeID", "ID"); ok {
		id = value
	}
	keyID := ""
	if id != "" {
		if _, exists := rulesMap["#"+id]; exists {
			keyID = id
		}
	}
	return StylesheetCacheKey{
		Parent:        stylesheetNodeIdentity(txcss.CssNodeParent(node)),
		ID:            keyID,
		Classes:       classes,
		PseudoClasses: stylesheetNodePseudoKey(node),
		CSSTypeName:   typeName,
	}, true
}

// stylesheetSpecificityValue is a specificity and rule value pair used while
// applying a stylesheet.
type stylesheetSpecificityValue struct {
	specificity txcsstypes.Specificity6
	value       any
}

// stylesheetMaxValue returns the value with the highest specificity, keeping
// the first value on ties (Python's max(..., key=itemgetter(0))).
func stylesheetMaxValue(values []stylesheetSpecificityValue) any {
	best := values[0]
	for _, value := range values[1:] {
		if value.specificity.Compare(best.specificity) > 0 {
			best = value
		}
	}
	return best.value
}

// Apply applies the stylesheet to a DOM node (Python's Stylesheet.apply).
func (s *Stylesheet) Apply(node any, options ...ApplyOption) error {
	if s.applyLock != nil {
		s.applyLock.Acquire()
		defer func() { _ = s.applyLock.Release() }()
	}
	config := applyConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	snapshot, err := s.rulesMapAndRules()
	if err != nil {
		return err
	}
	rules := s.applyRules(snapshot, node)
	allPseudoClasses := applyPseudoStyleFlags(node, rules)

	cacheKey, applied, err := s.applyCachedRules(node, &config, snapshot.rulesMap, allPseudoClasses)
	if err != nil || applied {
		return err
	}

	collections := s.collectRuleAttributes(rules, txcss.CssPathNodes(node))
	if len(collections.ruleAttributes) > 0 {
		nodeRules := collections.resolveNodeRules()
		if cacheKey != nil {
			config.cache[*cacheKey] = nodeRules
		}
		if err := s.ReplaceRules(node, nodeRules, config.animate); err != nil {
			return err
		}
	}
	return s.processComponentClasses(node)
}

// applyRules returns the rules that apply to node, in reverse declaration
// order.
func (s *Stylesheet) applyRules(snapshot stylesheetRulesSnapshot, node any) []*txcss.RuleSet {
	selectorNames, hasSelectorNames := s.nodeSelectorNames(node)
	limitRules := make(map[*txcss.RuleSet]struct{})
	if hasSelectorNames {
		for _, name := range selectorNames {
			for _, rule := range snapshot.rulesMap[name] {
				limitRules[rule] = struct{}{}
			}
		}
	}
	rules := make([]*txcss.RuleSet, 0, len(snapshot.rules))
	for index := len(snapshot.rules) - 1; index >= 0; index-- {
		rule := &snapshot.rules[index]
		if hasSelectorNames {
			if _, ok := limitRules[rule]; !ok {
				continue
			}
		}
		rules = append(rules, rule)
	}
	return rules
}

// applyPseudoStyleFlags computes the pseudo-class flags for node and records
// them on it when it supports StylesheetPseudoFlagNode.
func applyPseudoStyleFlags(node any, rules []*txcss.RuleSet) map[string]struct{} {
	allPseudoClasses := make(map[string]struct{})
	for _, rule := range rules {
		for pseudoClass := range rule.PseudoClasses {
			allPseudoClasses[pseudoClass] = struct{}{}
		}
	}

	flags := StylesheetPseudoFlags{}
	if _, ok := allPseudoClasses["hover"]; ok {
		flags.HasHoverStyle = true
	}
	if _, ok := allPseudoClasses["focus-within"]; ok {
		flags.HasFocusWithin = true
	}
	for _, name := range []string{"first-of-type", "last-of-type", "first-child", "last-child", "empty"} {
		if _, ok := allPseudoClasses[name]; ok {
			flags.HasOrderStyle = true
			break
		}
	}
	if _, ok := allPseudoClasses["odd"]; ok {
		flags.HasOddOrEven = true
	}
	if _, ok := allPseudoClasses["even"]; ok {
		flags.HasOddOrEven = true
	}
	if flagNode, ok := node.(StylesheetPseudoFlagNode); ok {
		flagNode.SetPseudoStyleFlags(flags)
	}
	return allPseudoClasses
}

// applyCachedRules looks up a cached rule map for node and applies it when
// present. It returns the cache key to store newly computed rules under, and
// whether a cached rule map was applied.
func (s *Stylesheet) applyCachedRules(node any, config *applyConfig, rulesMap map[string][]*txcss.RuleSet, allPseudoClasses map[string]struct{}) (*StylesheetCacheKey, bool, error) {
	if config.cache == nil {
		return nil, false, nil
	}
	if !stylesheetCacheablePseudoClasses(allPseudoClasses) {
		return nil, false, nil
	}
	key, ok := s.cacheKeyForNode(node, rulesMap)
	if !ok {
		return nil, false, nil
	}
	cached, exists := config.cache[key]
	if !exists || cached == nil {
		return &key, false, nil
	}
	if err := s.ReplaceRules(node, cached, config.animate); err != nil {
		return nil, false, err
	}
	return nil, true, s.processComponentClasses(node)
}

// stylesheetCacheablePseudoClasses reports whether all pseudo-classes may be
// cached.
func stylesheetCacheablePseudoClasses(allPseudoClasses map[string]struct{}) bool {
	for pseudoClass := range allPseudoClasses {
		if _, excluded := stylesheetPseudoClassesExcludedFromCache[pseudoClass]; excluded {
			return false
		}
	}
	return true
}

// stylesheetRuleCollections holds the per-node rule attributes gathered while
// applying a stylesheet.
type stylesheetRuleCollections struct {
	ruleAttributes  map[string][]stylesheetSpecificityValue
	initial         map[string]struct{}
	initialDefaults map[string]struct{}
}

// collectRuleAttributes gathers the extracted rules from rules, keyed by style
// attribute name, along with the rules set to the special value `initial`.
func (s *Stylesheet) collectRuleAttributes(rules []*txcss.RuleSet, cssPath []txcss.SelectorNode) *stylesheetRuleCollections {
	collections := &stylesheetRuleCollections{
		ruleAttributes:  make(map[string][]stylesheetSpecificityValue),
		initial:         make(map[string]struct{}),
		initialDefaults: make(map[string]struct{}),
	}
	for _, rule := range rules {
		if rule.Styles == nil {
			continue
		}
		isDefaultRules := rule.IsDefaultRules
		tieBreaker := rule.TieBreaker
		for _, baseSpecificity := range s.checkRule(rule, cssPath) {
			for _, extracted := range rule.Styles.ExtractRules(baseSpecificity, isDefaultRules, tieBreaker) {
				if extracted.Value == nil {
					if isDefaultRules {
						collections.initialDefaults[extracted.Name] = struct{}{}
					} else {
						collections.initial[extracted.Name] = struct{}{}
					}
				}
				collections.ruleAttributes[extracted.Name] = append(
					collections.ruleAttributes[extracted.Name],
					stylesheetSpecificityValue{
						specificity: extracted.Specificity,
						value:       extracted.Value,
					},
				)
			}
		}
	}
	return collections
}

// resolveNodeRules resolves the winning value for each rule attribute,
// including the special `initial` handling.
func (collections *stylesheetRuleCollections) resolveNodeRules() txcss.RulesMap {
	nodeRules := make(txcss.RulesMap, len(collections.ruleAttributes))
	for name, specificityRules := range collections.ruleAttributes {
		nodeRules[name] = stylesheetMaxValue(specificityRules)
	}

	// Set initial values.
	for initialRuleName := range collections.initial {
		if nodeRules[initialRuleName] != nil {
			continue
		}
		if value, ok := collections.highestSpecificity(initialRuleName, func(specificity txcsstypes.Specificity6) bool {
			return specificity[0] == 0
		}); ok {
			nodeRules[initialRuleName] = value
		} else {
			collections.initialDefaults[initialRuleName] = struct{}{}
		}
	}

	// Rules in DEFAULT_CSS set to initial.
	for initialRuleName := range collections.initialDefaults {
		if nodeRules[initialRuleName] != nil {
			continue
		}
		var ruleValue any
		if value, ok := collections.highestSpecificity(initialRuleName, func(specificity txcsstypes.Specificity6) bool {
			return specificity[0] != 0
		}); ok {
			ruleValue = value
		} else if property, exists := txcss.LookupStyleProperty(initialRuleName); exists {
			ruleValue = property.GetProperty(stylesheetDefaultStyles)
		}
		nodeRules[initialRuleName] = ruleValue
	}
	return nodeRules
}

// highestSpecificity returns the highest-specificity value for name among
// those whose specificity satisfies match.
func (collections *stylesheetRuleCollections) highestSpecificity(name string, match func(txcsstypes.Specificity6) bool) (any, bool) {
	var matching []stylesheetSpecificityValue
	for _, rule := range collections.ruleAttributes[name] {
		if match(rule.specificity) {
			matching = append(matching, rule)
		}
	}
	if len(matching) == 0 {
		return nil, false
	}
	return stylesheetMaxValue(matching), true
}

// stylesheetDefaultStyles is the equivalent of upstream's module-level
// _DEFAULT_STYLES, used to look up default style property values.
var stylesheetDefaultStyles = txcss.NewStyles()

// stylesheetNodeRenderStyles returns the RenderStyles of a node and its base
// Styles, using optional accessors and reflection.
func stylesheetNodeRenderStyles(node any) (*txcss.RenderStyles, *txcss.Styles, bool) {
	if node == nil {
		return nil, nil, false
	}
	value := reflect.ValueOf(node)
	if value.Kind() == reflect.Pointer && value.IsNil() {
		return nil, nil, false
	}
	if styles, base, ok := stylesheetNodeRenderStylesInterfaces(node); ok {
		return styles, base, true
	}
	return stylesheetNodeRenderStylesReflect(node, value)
}

// stylesheetNodeRenderStylesInterfaces resolves RenderStyles through the
// optional accessor interfaces a node may implement.
func stylesheetNodeRenderStylesInterfaces(node any) (*txcss.RenderStyles, *txcss.Styles, bool) {
	if provider, ok := node.(interface{ Styles() *txcss.RenderStyles }); ok {
		if styles := provider.Styles(); styles != nil {
			base := styles.Base()
			if base == nil {
				base = styles.StyleBase()
			}
			return styles, base, true
		}
	}
	if provider, ok := node.(interface{ RenderStyles() *txcss.RenderStyles }); ok {
		if styles := provider.RenderStyles(); styles != nil {
			return styles, styles.Base(), true
		}
	}
	if provider, ok := node.(interface{ GetStyles() *txcss.RenderStyles }); ok {
		if styles := provider.GetStyles(); styles != nil {
			return styles, styles.Base(), true
		}
	}
	if provider, ok := node.(interface{ BaseStyles() *txcss.Styles }); ok {
		if base := provider.BaseStyles(); base != nil {
			return txcss.NewRenderStyles(node, base, nil), base, true
		}
	}
	if provider, ok := node.(interface{ GetBaseStyles() *txcss.Styles }); ok {
		if base := provider.GetBaseStyles(); base != nil {
			return txcss.NewRenderStyles(node, base, nil), base, true
		}
	}
	return nil, nil, false
}

// stylesheetNodeRenderStylesReflect resolves RenderStyles through reflected
// method calls and struct fields.
func stylesheetNodeRenderStylesReflect(node any, value reflect.Value) (*txcss.RenderStyles, *txcss.Styles, bool) {
	if method := value.MethodByName("Styles"); method.IsValid() &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
		if styles, ok := txcss.CssReflectNodeValue(method.Call(nil)[0]).(*txcss.RenderStyles); ok && styles != nil {
			return styles, styles.Base(), true
		}
	}
	if method := value.MethodByName("BaseStyles"); method.IsValid() &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
		if base, ok := txcss.CssReflectNodeValue(method.Call(nil)[0]).(*txcss.Styles); ok && base != nil {
			return txcss.NewRenderStyles(node, base, nil), base, true
		}
	}

	structValue := value
	if structValue.Kind() == reflect.Pointer {
		if structValue.IsNil() {
			return nil, nil, false
		}
		structValue = structValue.Elem()
	}
	if structValue.Kind() != reflect.Struct {
		return nil, nil, false
	}
	if styles, base, ok := stylesheetRenderStylesFromStructFields(node, structValue); ok {
		return styles, base, true
	}
	return nil, nil, false
}

// stylesheetRenderStylesFromStructFields inspects a struct node's Styles and
// base style fields.
func stylesheetRenderStylesFromStructFields(node any, structValue reflect.Value) (*txcss.RenderStyles, *txcss.Styles, bool) {
	if field := structValue.FieldByName("Styles"); field.IsValid() && field.CanInterface() {
		if styles, base, ok := stylesheetRenderStylesFromFieldValue(field); ok {
			return styles, base, true
		}
	}
	for _, name := range []string{"BaseStyles", "CSSStyles", "CssStyles"} {
		if field := structValue.FieldByName(name); field.IsValid() && field.CanInterface() {
			if base, ok := field.Interface().(*txcss.Styles); ok && base != nil {
				return txcss.NewRenderStyles(node, base, nil), base, true
			}
		}
	}
	return nil, nil, false
}

// stylesheetRenderStylesFromFieldValue extracts RenderStyles from a Styles
// field value.
func stylesheetRenderStylesFromFieldValue(field reflect.Value) (*txcss.RenderStyles, *txcss.Styles, bool) {
	switch typed := field.Interface().(type) {
	case *txcss.RenderStyles:
		if typed != nil {
			return typed, typed.Base(), true
		}
	case txcss.RenderStyles:
		// Avoid copying the embedded mutex: prefer the address of
		// the field; otherwise allocate and copy through reflection.
		if field.CanAddr() {
			if pointer, ok := field.Addr().Interface().(*txcss.RenderStyles); ok && pointer != nil {
				return pointer, pointer.Base(), true
			}
		}
		pointer := reflect.New(field.Type())
		pointer.Elem().Set(field)
		if styles, ok := pointer.Interface().(*txcss.RenderStyles); ok && styles != nil {
			return styles, styles.Base(), true
		}
	}
	return nil, nil, false
}

// stylesheetNotifyStyleUpdate calls node.notify_style_update if available.
func stylesheetNotifyStyleUpdate(node any) {
	if notifier, ok := node.(StylesheetNotifyNode); ok {
		notifier.NotifyStyleUpdate()
		return
	}
	if node == nil {
		return
	}
	value := reflect.ValueOf(node)
	if method := value.MethodByName("NotifyStyleUpdate"); method.IsValid() &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 0 {
		method.Call(nil)
	}
}

// stylesheetNodeAnimator returns a node's style animator, if any.
func stylesheetNodeAnimator(node any) StylesheetAnimator {
	if provider, ok := node.(StylesheetAnimatorNode); ok {
		return provider.StylesheetAnimator()
	}
	if provider, ok := node.(interface{ StyleAnimator() StylesheetAnimator }); ok {
		return provider.StyleAnimator()
	}
	if provider, ok := node.(interface{ Animator() StylesheetAnimator }); ok {
		return provider.Animator()
	}
	return nil
}

// stylesheetSetStyleAttribute assigns a style attribute through its property
// descriptor, matching Python's setattr(base_styles, key, value). Unknown rule
// names are ignored (in Python they become arbitrary attributes).
func stylesheetSetStyleAttribute(base *txcss.Styles, key string, value any) error {
	if base == nil {
		return nil
	}
	property, ok := txcss.LookupStyleProperty(key)
	if !ok {
		return nil
	}
	return property.SetProperty(base, value)
}

// ReplaceRules replaces style rules on a node, animating as required
// (Python's Stylesheet.replace_rules classmethod).
func (s *Stylesheet) ReplaceRules(node any, rules txcss.RulesMap, animate ...bool) error {
	animated := len(animate) > 0 && animate[0]

	styles, base, ok := stylesheetNodeRenderStyles(node)
	if !ok || base == nil {
		return txcsserrors.NewStyleTypeError("node does not expose styles")
	}

	modifiedRuleKeys := make(map[string]struct{})
	for key := range base.GetRules() {
		modifiedRuleKeys[key] = struct{}{}
	}
	for key := range rules {
		modifiedRuleKeys[key] = struct{}{}
	}

	if animated {
		return stylesheetReplaceAnimatedRules(node, styles, base, rules, modifiedRuleKeys)
	}

	for key := range modifiedRuleKeys {
		if err := stylesheetSetStyleAttribute(base, key, rules[key]); err != nil {
			return err
		}
	}
	stylesheetNotifyStyleUpdate(node)
	return nil
}

// stylesheetReplaceAnimatedRules replaces rules on node, animating changed
// values that have transitions.
func stylesheetReplaceAnimatedRules(node any, styles *txcss.RenderStyles, base *txcss.Styles, rules txcss.RulesMap, modifiedRuleKeys map[string]struct{}) error {
	newStyles := txcss.NewStyles(txcss.WithStylesRules(rules))
	if newStyles.Equal(base) {
		// Nothing to animate, return early.
		return nil
	}
	currentRenderRules := styles.GetRenderRules()
	newRenderRules := newStyles.GetRenderRules()
	animator := stylesheetNodeAnimator(node)
	for key := range modifiedRuleKeys {
		if stylesheetTryAnimateRule(node, styles, base, newStyles, animator, key, currentRenderRules[key], newRenderRules[key], rules[key]) {
			continue
		}
		if err := stylesheetSetStyleAttribute(base, key, rules[key]); err != nil {
			return err
		}
	}
	stylesheetNotifyStyleUpdate(node)
	return nil
}

// stylesheetTryAnimateRule starts an animation for key when the value changed
// (or is already animating) and a transition applies. It reports whether the
// value is handled by an animation instead of being set directly.
func stylesheetTryAnimateRule(
	node any,
	styles *txcss.RenderStyles,
	base *txcss.Styles,
	newStyles *txcss.Styles,
	animator StylesheetAnimator,
	key string,
	oldRenderValue, newRenderValue, newValue any,
) bool {
	if !txcss.IsAnimatable(key) {
		return false
	}
	beingAnimated := false
	if animator != nil {
		beingAnimated = animator.IsBeingAnimated(base, key)
	} else if provider, ok := node.(interface {
		IsBeingAnimated(target *txcss.Styles, key string) bool
	}); ok {
		beingAnimated = provider.IsBeingAnimated(base, key)
	}
	if txcss.StyleRuleValuesEqual(newRenderValue, oldRenderValue) && !beingAnimated {
		return false
	}
	transition, hasTransition := newStyles.GetTransition(key)
	if !hasTransition {
		return false
	}
	if animator != nil {
		animator.Animate(
			base,
			key,
			newRenderValue,
			txcss.WithAnimateFinalValue(newValue),
			txcss.WithAnimateDuration(transition.Duration),
			txcss.WithAnimateDelay(transition.Delay),
			txcss.WithAnimateEasing(transition.Easing),
		)
		return true
	}
	// Fall back to RenderStyles.Animate, which binds the node's animator
	// through StyleAnimatorProvider.
	if animateErr := styles.Animate(
		key,
		newRenderValue,
		txcss.WithAnimateFinalValue(newValue),
		txcss.WithAnimateDuration(transition.Duration),
		txcss.WithAnimateDelay(transition.Delay),
		txcss.WithAnimateEasing(transition.Easing),
	); animateErr == nil {
		return true
	}
	return false
}

// stylesheetNodeRefresh refreshes a node (Python's node.refresh()).
func stylesheetNodeRefresh(node any) {
	if refresher, ok := node.(interface{ RefreshNodeSimple() }); ok {
		refresher.RefreshNodeSimple()
		return
	}
	if refresher, ok := node.(interface{ Refresh() }); ok {
		refresher.Refresh()
		return
	}
	txcss.StyleRefreshNode(node, false, true)
}

// stylesheetNodeComponentStyles returns the live component styles map of a
// node (Python's node._component_styles).
func stylesheetNodeComponentStyles(node any) (map[string]*txcss.RenderStyles, bool) {
	if provider, ok := node.(interface {
		ComponentStyles() map[string]*txcss.RenderStyles
	}); ok {
		if styles := provider.ComponentStyles(); styles != nil {
			return styles, true
		}
	}
	value := reflect.ValueOf(node)
	if !value.IsValid() {
		return nil, false
	}
	if method := value.MethodByName("ComponentStyles"); method.IsValid() &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
		result := method.Call(nil)[0]
		if !result.IsNil() {
			if styles, ok := result.Interface().(map[string]*txcss.RenderStyles); ok {
				return styles, true
			}
		}
	}
	structValue := value
	if structValue.Kind() == reflect.Pointer {
		if structValue.IsNil() {
			return nil, false
		}
		structValue = structValue.Elem()
	}
	if structValue.Kind() == reflect.Struct {
		for _, name := range []string{"ComponentStyles", "componentStyles"} {
			field := structValue.FieldByName(name)
			if field.IsValid() && field.CanInterface() {
				if styles, ok := field.Interface().(map[string]*txcss.RenderStyles); ok && styles != nil {
					return styles, true
				}
			}
		}
	}
	return nil, false
}

// stylesheetNewComponentNode creates a virtual component node attached to
// parent.
func stylesheetNewComponentNode(parent any, component string) any {
	if provider, ok := parent.(interface{ NewComponentNode(component string) any }); ok {
		virtual := provider.NewComponentNode(component)
		if virtual != nil {
			return virtual
		}
	}
	stylesheetComponentFactoryMu.RLock()
	factory := stylesheetComponentFactory
	stylesheetComponentFactoryMu.RUnlock()
	if factory == nil {
		return nil
	}
	virtual := factory(parent, component)
	if virtual == nil {
		return nil
	}
	if attacher, ok := virtual.(interface{ AttachNode(parent any) }); ok {
		attacher.AttachNode(parent)
	} else if attacher, ok := virtual.(interface{ Attach(parent any) }); ok {
		attacher.Attach(parent)
	}
	return virtual
}

// renderStylesValuesEqual compares two optional RenderStyles (Python's != on
// node._component_styles values).
func renderStylesValuesEqual(first, second *txcss.RenderStyles) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return first.Equal(second)
}

// componentStylesDOMNode returns the DOMNode backing node, if node embeds one.
// Widget, Screen and App all promote DOMNodeBase, so component styles for DOM
// nodes can be synchronized with DOMNode.mu.
func componentStylesDOMNode(node any) *DOMNode {
	if provider, ok := node.(interface{ DOMNodeBase() *DOMNode }); ok {
		if base := provider.DOMNodeBase(); base != nil {
			return base
		}
	}
	return nil
}

// snapshotComponentStyles returns a copy of the node's component styles taken
// under DOMNode.mu. Reading a copy is safe while another goroutine publishes a
// new map.
func (d *DOMNode) snapshotComponentStyles() (map[string]*txcss.RenderStyles, bool) {
	if d == nil {
		return nil, false
	}
	d.ensureDOMInit()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.componentStyles == nil {
		return nil, false
	}
	return maps.Clone(d.componentStyles), true
}

// publishComponentStyles replaces the node's component styles map under
// DOMNode.mu. Existing maps are never mutated, so a reader holding an older
// snapshot cannot race with the writer and never observes a partial map.
func (d *DOMNode) publishComponentStyles(styles map[string]*txcss.RenderStyles) {
	if d == nil {
		return
	}
	d.ensureDOMInit()
	d.mu.Lock()
	d.componentStyles = styles
	d.mu.Unlock()
}

// clearComponentStyles publishes an empty component styles map (called by
// Widget.Unmount).
func (d *DOMNode) clearComponentStyles() {
	if d == nil {
		return
	}
	d.ensureDOMInit()
	d.mu.Lock()
	d.componentStyles = map[string]*txcss.RenderStyles{}
	d.mu.Unlock()
}

// processComponentClasses processes component classes for the given node
// (Python's Stylesheet._process_component_classes).
func (s *Stylesheet) processComponentClasses(node any) error {
	componentClasses, ok := stylesheetCallStringSet(node, "GetComponentClasses", "ComponentClasses")
	if !ok || len(componentClasses) == 0 {
		return nil
	}
	domNode := componentStylesDOMNode(node)
	var componentStyles map[string]*txcss.RenderStyles
	if domNode != nil {
		componentStyles, ok = domNode.snapshotComponentStyles()
	} else {
		componentStyles, ok = stylesheetNodeComponentStyles(node)
	}
	if !ok {
		return nil
	}
	oldComponentStyles := componentStyles
	if domNode == nil {
		// Lightweight test nodes expose a live map; snapshot it so the merge
		// below can diff against the previous state.
		oldComponentStyles = maps.Clone(componentStyles)
	}

	// Compute the new component styles off to the side and only publish the
	// differences. Component styles are read concurrently by render passes on
	// other pumps (for example a Tree's OnIdle builds labels from its component
	// styles); for DOM nodes the map is replaced under DOMNode.mu rather than
	// mutated in place, so readers never see an empty or partial map and never
	// race with the writer. When a component's styles did not change, keep the
	// existing pointer so an unchanged apply publishes nothing.
	newComponentStyles := make(map[string]*txcss.RenderStyles, len(componentClasses))
	refreshNode := false
	sort.Strings(componentClasses)
	for _, component := range componentClasses {
		virtualNode := stylesheetNewComponentNode(node, component)
		if virtualNode == nil {
			continue
		}
		if err := s.Apply(virtualNode); err != nil {
			return err
		}
		virtualStyles, _, _ := stylesheetNodeRenderStyles(virtualNode)
		if oldStyles, existed := oldComponentStyles[component]; existed && renderStylesValuesEqual(oldStyles, virtualStyles) {
			newComponentStyles[component] = oldStyles
		} else {
			newComponentStyles[component] = virtualStyles
			refreshNode = true
		}
	}
	if domNode != nil {
		if !maps.EqualFunc(oldComponentStyles, newComponentStyles, func(first, second *txcss.RenderStyles) bool {
			return first == second
		}) {
			domNode.publishComponentStyles(newComponentStyles)
		}
		for component, oldStyles := range oldComponentStyles {
			if _, exists := newComponentStyles[component]; !exists && oldStyles != nil {
				refreshNode = true
			}
		}
	} else {
		for component, oldStyles := range oldComponentStyles {
			if _, exists := newComponentStyles[component]; !exists {
				if oldStyles != nil {
					refreshNode = true
				}
				delete(componentStyles, component)
			}
		}
		for component, styles := range newComponentStyles {
			if oldStyles, exists := componentStyles[component]; exists && oldStyles == styles {
				continue
			}
			componentStyles[component] = styles
		}
	}
	if refreshNode {
		stylesheetNodeRefresh(node)
	}
	return nil
}

// stylesheetWalkChildrenWithSelf returns the node and its descendants in
// depth-first order (Python's root.walk_children(with_self=True)).
func stylesheetWalkChildrenWithSelf(root any) []any {
	if root == nil {
		return nil
	}
	if walker, ok := root.(interface {
		WalkChildren(withSelf bool, reverse bool) []any
	}); ok {
		return walker.WalkChildren(true, false)
	}
	if walker, ok := root.(interface{ WalkChildrenWithSelf() []any }); ok {
		return walker.WalkChildrenWithSelf()
	}
	result := []any{root}
	seen := map[string]struct{}{}
	if key := stylesheetNodeIdentity(root); key != "" {
		seen[key] = struct{}{}
	}
	var visit func(node any)
	visit = func(node any) {
		for _, child := range txcss.StyleWalkChildren(node, false) {
			if child == nil {
				continue
			}
			key := stylesheetNodeIdentity(child)
			if key != "" {
				if _, duplicate := seen[key]; duplicate {
					continue
				}
				seen[key] = struct{}{}
			}
			result = append(result, child)
			visit(child)
		}
	}
	visit(root)
	return result
}

// Update updates styles on a node and its children (Python's
// Stylesheet.update).
func (s *Stylesheet) Update(root any, animate ...bool) error {
	return s.UpdateNodes(stylesheetWalkChildrenWithSelf(root), animate...)
}

// UpdateNodes updates styles for nodes (Python's Stylesheet.update_nodes).
func (s *Stylesheet) UpdateNodes(nodes []any, animate ...bool) error {
	if s.applyLock != nil {
		s.applyLock.Acquire()
		defer func() { _ = s.applyLock.Release() }()
	}
	animated := len(animate) > 0 && animate[0]
	cache := StylesheetCache{}
	for _, node := range nodes {
		if err := s.Apply(node, WithApplyAnimate(animated), WithApplyCache(cache)); err != nil {
			return err
		}
		scrollable, ok := node.(StylesheetScrollableNode)
		if !ok || !scrollable.IsScrollable() {
			continue
		}
		showVertical := scrollable.ShowVerticalScrollbar() && scrollable.ScrollbarSizeVertical() != 0
		showHorizontal := scrollable.ShowHorizontalScrollbar() && scrollable.ScrollbarSizeHorizontal() != 0
		if showVertical {
			if err := s.Apply(scrollable.VerticalScrollbar(), WithApplyCache(cache)); err != nil {
				return err
			}
		}
		if showHorizontal {
			if err := s.Apply(scrollable.HorizontalScrollbar(), WithApplyCache(cache)); err != nil {
				return err
			}
		}
		if showHorizontal && showVertical {
			if err := s.Apply(scrollable.ScrollbarCorner(), WithApplyCache(cache)); err != nil {
				return err
			}
		}
	}
	return nil
}

// errStylesheetUnused is a compile-time guard to keep errors imported for
// callers relying on errors.As with *StylesheetParseError.
var _ = errors.As

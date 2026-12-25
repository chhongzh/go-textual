package textual

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	richcore "github.com/chhongzh/go-rich/core"
	txpycompat "github.com/chhongzh/go-textual/internal/pycompat"
	txreactive "github.com/chhongzh/go-textual/reactive"
	txselection "github.com/chhongzh/go-textual/selection"
)

// markdownMutationLock serializes DOM/style mutations performed by markdown
// widgets across goroutines (Python runs all of this on its event loop). The
// lock is re-entrant for the same goroutine so nested markdown operations can
// compose safely.
type markdownMutationMutex struct {
	mu    sync.Mutex
	token chan struct{}
	owner uint64
	depth int
}

var markdownMutationLock = func() *markdownMutationMutex {
	lock := &markdownMutationMutex{token: make(chan struct{}, 1)}
	lock.token <- struct{}{}
	return lock
}()

func (m *markdownMutationMutex) Lock() {
	id := currentGoroutineID()
	m.mu.Lock()
	if m.depth > 0 && m.owner == id {
		m.depth++
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	<-m.token
	m.mu.Lock()
	m.owner = id
	m.depth = 1
	m.mu.Unlock()
}

func (m *markdownMutationMutex) Unlock() {
	id := currentGoroutineID()
	m.mu.Lock()
	if m.depth == 0 || m.owner != id {
		m.mu.Unlock()
		return
	}
	m.depth--
	if m.depth > 0 {
		m.mu.Unlock()
		return
	}
	m.owner = 0
	m.mu.Unlock()
	m.token <- struct{}{}
}

// ---------------------------------------------------------------------------
// Tokens
// ---------------------------------------------------------------------------

// MarkdownToken is a token produced by the Markdown parser. It mirrors
// markdown_it.token.Token, which textual's Markdown widget consumes.
type MarkdownToken struct {
	// Type is the token type, e.g. "heading_open", "inline", "text".
	Type string
	// Tag is the HTML tag name, e.g. "h1", "p", "em".
	Tag string
	// Nesting is 1 for opening tokens, -1 for closing tokens and 0 otherwise.
	Nesting int
	// Level is the nesting depth of the token.
	Level int
	// Map is the [start, end) line range in the source, or nil.
	Map *[2]int
	// Children are the child tokens of an inline token (or image).
	Children []*MarkdownToken
	// Content is the raw text content of the token.
	Content string
	// Info is the info string of a fence, or the item number of an ordered
	// list item.
	Info string
	// Markup is the markup source of the token (e.g. "##", "~~").
	Markup string
	// Attrs are the HTML attributes of the token.
	Attrs map[string]any
	// Hidden is the hidden flag (used for tight list paragraphs).
	Hidden bool
	// Meta holds token metadata.
	Meta map[string]any
}

// Attr returns an attribute value, or nil when it is not set.
func (t *MarkdownToken) Attr(name string) any {
	if t == nil {
		return nil
	}
	return t.Attrs[name]
}

// AttrString returns a string attribute value, or "" when it is not set.
func (t *MarkdownToken) AttrString(name string) string {
	if t == nil {
		return ""
	}
	value, ok := t.Attrs[name]
	if !ok {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprintf("%v", value)
}

func mdMapRange(start, end int) *[2]int {
	r := [2]int{start, end}
	return &r
}

// ---------------------------------------------------------------------------
// Parser (markdown-it gfm-like subset)
// ---------------------------------------------------------------------------

// markdownTableName is the markdown-it "table" rule name and HTML table tag.
const markdownTableName = "table"

// markdownStrikethroughRule is the markdown-it "strikethrough" rule name.
const markdownStrikethroughRule = "strikethrough"

// markdownPresetDefault is the markdown-it "default" preset name.
const markdownPresetDefault = "default"

// Markdown-it token types used repeatedly.
const (
	markdownTokenInline        = "inline"
	markdownTokenText          = "text"
	markdownTokenLinkOpen      = "link_open"
	markdownTokenParagraphOpen = "paragraph_open"
)

// Markdown table column alignments.
const (
	markdownAlignLeft   = "left"
	markdownAlignRight  = "right"
	markdownAlignCenter = "center"
)

// markdownLinkInfoAuto is the Info value of an autolink token.
const markdownLinkInfoAuto = "auto"

// MarkdownIt is a configurable Markdown parser producing MarkdownToken values.
// It is the Go equivalent of the MarkdownIt instance used by textual's
// Markdown widget (configured with the "gfm-like" preset).
type MarkdownIt struct {
	// Preset is the preset name used to construct the parser.
	Preset string

	tables        bool
	strikethrough bool
}

// NewMarkdownIt creates a Markdown parser. The optional preset defaults to
// "gfm-like" (tables and strikethrough enabled, as in markdown-it-py).
func NewMarkdownIt(preset ...string) *MarkdownIt {
	name := "gfm-like"
	if len(preset) > 0 && preset[0] != "" {
		name = preset[0]
	}
	parser := &MarkdownIt{Preset: name}
	switch name {
	case "commonmark", markdownPresetDefault, "zero":
		parser.tables = false
		parser.strikethrough = false
	default:
		parser.tables = true
		parser.strikethrough = true
	}
	return parser
}

// Enable enables parser rules (currently "table" and "strikethrough").
func (m *MarkdownIt) Enable(rules ...string) *MarkdownIt {
	if m == nil {
		return nil
	}
	for _, rule := range rules {
		switch strings.ToLower(strings.TrimSpace(rule)) {
		case markdownTableName:
			m.tables = true
		case markdownStrikethroughRule:
			m.strikethrough = true
		}
	}
	return m
}

// Disable disables parser rules (currently "table" and "strikethrough").
func (m *MarkdownIt) Disable(rules ...string) *MarkdownIt {
	if m == nil {
		return nil
	}
	for _, rule := range rules {
		switch strings.ToLower(strings.TrimSpace(rule)) {
		case markdownTableName:
			m.tables = false
		case markdownStrikethroughRule:
			m.strikethrough = false
		}
	}
	return m
}

// Parse parses markdown and returns the token stream.
func (m *MarkdownIt) Parse(markdown string) []*MarkdownToken {
	if m == nil {
		m = NewMarkdownIt()
	}
	src := strings.ReplaceAll(markdown, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	src = strings.ReplaceAll(src, "\x00", "\uFFFD")
	rawLines := strings.Split(src, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}
	endsWithLF := strings.HasSuffix(src, "\n")
	lines := make([]mdLine, len(rawLines))
	for index, text := range rawLines {
		lines[index] = mdLine{text: text, num: index, hasLF: index < len(rawLines)-1 || endsWithLF}
	}
	state := &mdParseState{
		tables:        m.tables,
		strikethrough: m.strikethrough,
		defs:          map[string]mdRefDef{},
	}
	tokens := mdParseBlocks(lines, 0, state)
	for _, token := range tokens {
		if token.Type == markdownTokenInline {
			token.Children = mdParseInline(token.Content, state, false)
		}
	}
	return tokens
}

// mdLine is a source line paired with its original line number.
type mdLine struct {
	text  string
	num   int
	hasLF bool
}

// mdRefDef is a link reference definition.
type mdRefDef struct {
	href  string
	title string
}

// mdParseState is shared state for a single Parse call.
type mdParseState struct {
	tables        bool
	strikethrough bool
	defs          map[string]mdRefDef
}

// mdIsBlank reports whether a line contains only spaces and tabs.
func mdIsBlank(line string) bool {
	for i := 0; i < len(line); i++ {
		if line[i] != ' ' && line[i] != '\t' {
			return false
		}
	}
	return true
}

// mdLineIndent returns the indentation of line in columns (tabs advance to the
// next multiple of 4) and the byte index of the first non-space character.
func mdLineIndent(line string) (int, int) {
	col := 0
	i := 0
	for i < len(line) {
		switch line[i] {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
		default:
			return col, i
		}
		i++
	}
	return col, i
}

// mdStripColumns removes up to cols columns of leading whitespace from line.
func mdStripColumns(line string, cols int) string {
	col := 0
	i := 0
	for i < len(line) && col < cols {
		switch line[i] {
		case ' ':
			col++
			i++
		case '\t':
			next := col + 4 - col%4
			i++
			if next > cols {
				return strings.Repeat(" ", next-cols) + line[i:]
			}
			col = next
		default:
			return line[i:]
		}
	}
	return line[i:]
}

// mdStripFrom strips whitespace starting at byte fromByte (currently at column
// fromCol) until column toCol is reached.
func mdStripFrom(line string, fromByte int, fromCol int, toCol int) string {
	col := fromCol
	i := fromByte
	for i < len(line) && col < toCol {
		switch line[i] {
		case ' ':
			col++
			i++
		case '\t':
			next := col + 4 - col%4
			i++
			if next > toCol {
				return strings.Repeat(" ", next-toCol) + line[i:]
			}
			col = next
		default:
			return line[i:]
		}
	}
	return line[i:]
}

// mdLinesEndLine returns the line number immediately after the last consumed
// line index (exclusive line index into lines).
func mdLinesEndLine(lines []mdLine, next int) int {
	if next <= 0 {
		return 0
	}
	if next > len(lines) {
		next = len(lines)
	}
	if next <= 0 {
		return 0
	}
	return lines[next-1].num + 1
}

// mdParseBlocks parses a sequence of block-level lines.
func mdParseBlocks(lines []mdLine, level int, st *mdParseState) []*MarkdownToken {
	tokens := make([]*MarkdownToken, 0)
	i := 0
	for i < len(lines) {
		line := lines[i].text
		if mdIsBlank(line) {
			i++
			continue
		}
		indent, idx := mdLineIndent(line)
		if indent >= 4 {
			block, next := mdParseIndentedCode(lines, i, level)
			tokens = append(tokens, block)
			i = next
			continue
		}
		if block, next, ok := mdParseFence(lines, i, level); ok {
			tokens = append(tokens, block...)
			i = next
			continue
		}
		if block, next, ok := mdParseATXHeading(lines, i, level); ok {
			tokens = append(tokens, block...)
			i = next
			continue
		}
		if mdIsThematicBreak(line[idx:]) {
			tokens = append(tokens, &MarkdownToken{
				Type: "hr", Tag: "hr", Level: level,
				Map: mdMapRange(lines[i].num, lines[i].num+1),
			})
			i++
			continue
		}
		if idx < len(line) && line[idx] == '>' {
			block, next := mdParseBlockQuote(lines, i, level, st)
			tokens = append(tokens, block...)
			i = next
			continue
		}
		if _, ok := mdParseListMarker(line); ok {
			block, next := mdParseList(lines, i, level, st)
			tokens = append(tokens, block...)
			i = next
			continue
		}
		if block, next, ok := mdParseHTMLBlock(lines, i, level); ok {
			tokens = append(tokens, block...)
			i = next
			continue
		}
		if st.tables {
			if block, next, ok := mdParseTable(lines, i, level, st); ok {
				tokens = append(tokens, block...)
				i = next
				continue
			}
		}
		block, next := mdParseParagraph(lines, i, level, st)
		tokens = append(tokens, block...)
		i = next
	}
	return tokens
}

// mdParseIndentedCode parses an indented code block.
func mdParseIndentedCode(lines []mdLine, start, level int) (*MarkdownToken, int) {
	parts := make([]string, 0)
	lastNonBlank := start
	i := start
	for i < len(lines) {
		line := lines[i].text
		if mdIsBlank(line) {
			parts = append(parts, "")
			i++
			continue
		}
		indent, _ := mdLineIndent(line)
		if indent >= 4 {
			parts = append(parts, mdStripColumns(line, 4))
			lastNonBlank = i
			i++
			continue
		}
		break
	}
	used := parts[:lastNonBlank-start+1]
	content := strings.Join(used, "\n") + "\n"
	token := &MarkdownToken{
		Type: "code_block", Tag: "code", Level: level, Content: content,
		Map: mdMapRange(lines[start].num, lines[lastNonBlank].num+1),
	}
	return token, lastNonBlank + 1
}

// mdFenceOpen inspects line for an opening fence, returning the fence
// character, run length, info string and indentation.
func mdFenceOpen(line string) (marker byte, run int, info string, indent int, ok bool) {
	indent, idx := mdLineIndent(line)
	if indent > 3 || idx >= len(line) {
		return 0, 0, "", 0, false
	}
	ch := line[idx]
	if ch != '`' && ch != '~' {
		return 0, 0, "", 0, false
	}
	j := idx
	for j < len(line) && line[j] == ch {
		j++
	}
	run = j - idx
	if run < 3 {
		return 0, 0, "", 0, false
	}
	info = line[j:]
	if ch == '`' && strings.Contains(info, "`") {
		return 0, 0, "", 0, false
	}
	return ch, run, info, indent, true
}

// mdParseFence parses a fenced code block.
func mdParseFence(lines []mdLine, start, level int) ([]*MarkdownToken, int, bool) {
	marker, run, info, indent, ok := mdFenceOpen(lines[start].text)
	if !ok {
		return nil, start, false
	}
	end := len(lines)
	closed := false
	for j := start + 1; j < len(lines); j++ {
		line := lines[j].text
		ind, idx := mdLineIndent(line)
		if ind > 3 || idx >= len(line) || line[idx] != marker {
			continue
		}
		k := idx
		for k < len(line) && line[k] == marker {
			k++
		}
		if k-idx < run {
			continue
		}
		if strings.Trim(line[k:], " \t") != "" {
			continue
		}
		end = j
		closed = true
		break
	}
	next := end
	if closed {
		next = end + 1
	}
	parts := make([]string, 0, end-(start+1))
	for j := start + 1; j < end; j++ {
		parts = append(parts, mdStripColumns(lines[j].text, indent))
	}
	content := ""
	if len(parts) > 0 {
		var builder strings.Builder
		for index, part := range parts {
			builder.WriteString(part)
			if index < len(parts)-1 || lines[end-1].hasLF {
				builder.WriteByte('\n')
			}
		}
		content = builder.String()
	}
	blockEnd := mdLinesEndLine(lines, next)
	token := &MarkdownToken{
		Type: "fence", Tag: "code", Level: level, Info: info, Content: content,
		Markup: strings.Repeat(string(marker), run),
		Map:    mdMapRange(lines[start].num, blockEnd),
	}
	return []*MarkdownToken{token}, next, true
}

// mdATXHeadingHeader parses an ATX heading line.
func mdATXHeadingHeader(line string) (level int, content string, ok bool) {
	indent, idx := mdLineIndent(line)
	if indent > 3 || idx >= len(line) || line[idx] != '#' {
		return 0, "", false
	}
	j := idx
	for j < len(line) && line[j] == '#' && j-idx <= 6 {
		j++
	}
	level = j - idx
	if level > 6 {
		return 0, "", false
	}
	if j < len(line) && line[j] != ' ' && line[j] != '\t' {
		return 0, "", false
	}
	content = line[j:]
	content = strings.TrimRight(content, " \t")
	// Strip an optional closing sequence of #s.
	k := len(content)
	for k > 0 && content[k-1] == '#' {
		k--
	}
	if k < len(content) {
		if k == 0 {
			content = ""
		} else if content[k-1] == ' ' || content[k-1] == '\t' {
			content = content[:k]
		}
	}
	content = strings.Trim(content, " \t")
	return level, content, true
}

// mdParseATXHeading parses an ATX heading.
func mdParseATXHeading(lines []mdLine, start, level int) ([]*MarkdownToken, int, bool) {
	headingLevel, content, ok := mdATXHeadingHeader(lines[start].text)
	if !ok {
		return nil, start, false
	}
	tag := "h" + strconv.Itoa(headingLevel)
	lineMap := mdMapRange(lines[start].num, lines[start].num+1)
	return []*MarkdownToken{
		{Type: "heading_open", Tag: tag, Nesting: 1, Level: level, Markup: strings.Repeat("#", headingLevel), Map: lineMap},
		{Type: markdownTokenInline, Level: level + 1, Content: content, Map: lineMap, Children: []*MarkdownToken{}},
		{Type: "heading_close", Tag: tag, Nesting: -1, Level: level, Markup: strings.Repeat("#", headingLevel)},
	}, start + 1, true
}

// mdIsThematicBreak reports whether s (trimmed of indentation) is a thematic
// break.
func mdIsThematicBreak(s string) bool {
	if s == "" {
		return false
	}
	ch := s[0]
	if ch != '*' && ch != '-' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ch {
			count++
		} else if c != ' ' && c != '\t' {
			return false
		}
	}
	return count >= 3
}

// mdSetextUnderline returns the heading level for a setext underline, or 0.
func mdSetextUnderline(s string) int {
	if s == "" || (s[0] != '=' && s[0] != '-') {
		return 0
	}
	ch := s[0]
	i := 0
	for i < len(s) && s[i] == ch {
		i++
	}
	if i == 0 {
		return 0
	}
	for ; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return 0
		}
	}
	if ch == '=' {
		return 1
	}
	return 2
}

// mdParseBlockQuote parses a block quote.
func mdParseBlockQuote(lines []mdLine, start, level int, st *mdParseState) ([]*MarkdownToken, int) {
	inner := make([]mdLine, 0)
	i := start
	for i < len(lines) {
		line := lines[i].text
		indent, idx := mdLineIndent(line)
		if indent <= 3 && idx < len(line) && line[idx] == '>' {
			rest := line[idx+1:]
			if strings.HasPrefix(rest, " ") {
				rest = rest[1:]
			} else if strings.HasPrefix(rest, "\t") {
				rest = "   " + rest[1:]
			}
			inner = append(inner, mdLine{text: rest, num: lines[i].num, hasLF: lines[i].hasLF})
			i++
			continue
		}
		if mdIsBlank(line) {
			break
		}
		if len(inner) == 0 || mdIsBlank(inner[len(inner)-1].text) {
			break
		}
		if mdLineStartsLazyTerminator(line) {
			break
		}
		if !mdLinesEndWithParagraph(inner, st) {
			break
		}
		inner = append(inner, mdLine{text: line, num: lines[i].num, hasLF: lines[i].hasLF})
		i++
	}
	if len(inner) == 0 {
		inner = append(inner, mdLine{text: "", num: lines[start].num, hasLF: lines[start].hasLF})
	}
	blockEnd := mdLinesEndLine(lines, i)
	content := mdParseBlocks(inner, level+1, st)
	tokens := make([]*MarkdownToken, 0, len(content)+2)
	tokens = append(tokens, &MarkdownToken{
		Type: "blockquote_open", Tag: "blockquote", Nesting: 1, Level: level,
		Map: mdMapRange(lines[start].num, blockEnd),
	})
	tokens = append(tokens, content...)
	tokens = append(tokens, &MarkdownToken{Type: "blockquote_close", Tag: "blockquote", Nesting: -1, Level: level})
	return tokens, i
}

// mdListMarker describes a list item marker.
type mdListMarker struct {
	indent        int
	ordered       bool
	markerChar    byte
	number        string
	contentIndent int
	content       string
	empty         bool
}

// mdParseListMarker parses a list marker at the start of line.
func mdParseListMarker(line string) (mdListMarker, bool) {
	var m mdListMarker
	indent, idx := mdLineIndent(line)
	if indent > 3 || idx >= len(line) {
		return m, false
	}
	i := idx
	ch := line[i]
	switch {
	case ch == '-' || ch == '+' || ch == '*':
		m.ordered = false
		m.markerChar = ch
		i++
	case ch >= '0' && ch <= '9':
		start := i
		for i < len(line) && line[i] >= '0' && line[i] <= '9' && i-start < 10 {
			i++
		}
		digits := i - start
		if digits == 0 || digits > 9 || i >= len(line) || (line[i] != '.' && line[i] != ')') {
			return m, false
		}
		m.ordered = true
		m.number = line[start:i]
		m.markerChar = line[i]
		i++
	default:
		return m, false
	}
	markerEnd := i
	if markerEnd < len(line) && line[markerEnd] != ' ' && line[markerEnd] != '\t' {
		return m, false
	}
	markerCol := indent + (markerEnd - idx)
	col := markerCol
	j := markerEnd
	// Consume whitespace after the marker, expanding tabs to the next
	// multiple of 4 columns.
scanWhitespace:
	for j < len(line) {
		switch line[j] {
		case ' ':
			col++
			j++
		case '\t':
			col += 4 - col%4
			j++
		default:
			break scanWhitespace
		}
	}
	spaces := col - markerCol
	indentAfter := spaces
	if j >= len(line) || indentAfter == 0 || indentAfter > 4 {
		if j >= len(line) || indentAfter == 0 {
			indentAfter = 1
		} else if indentAfter > 4 {
			indentAfter = 1
		}
	}
	m.indent = indent
	m.contentIndent = markerCol + indentAfter
	m.content = mdStripFrom(line, markerEnd, markerCol, m.contentIndent)
	m.empty = strings.Trim(m.content, " \t") == ""
	return m, true
}

// mdParseList parses a bullet or ordered list.
func mdParseList(lines []mdLine, start, level int, st *mdParseState) ([]*MarkdownToken, int) {
	first, ok := mdParseListMarker(lines[start].text)
	if !ok {
		return nil, start
	}
	ordered := first.ordered
	markerChar := first.markerChar

	openType, tag, closeType := "bullet_list_open", "ul", "bullet_list_close"
	if ordered {
		openType, tag, closeType = "ordered_list_open", "ol", "ordered_list_close"
	}
	listOpen := &MarkdownToken{Type: openType, Tag: tag, Nesting: 1, Level: level, Markup: string(markerChar)}
	if ordered && first.number != "1" {
		if number, err := strconv.Atoi(first.number); err == nil {
			listOpen.Attrs = map[string]any{"start": number}
		}
	}
	tokens := []*MarkdownToken{listOpen}
	i := start
	listEndNum := lines[start].num + 1
	for i < len(lines) {
		m, ok := mdParseListMarker(lines[i].text)
		if !ok || m.ordered != ordered || m.markerChar != markerChar {
			break
		}
		itemStartNum := lines[i].num
		itemLines := []mdLine{{text: m.content, num: itemStartNum, hasLF: lines[i].hasLF}}
		i++
		if m.empty && i < len(lines) && mdIsBlank(lines[i].text) {
			i++
		} else {
			for i < len(lines) {
				line := lines[i].text
				if mdIsBlank(line) {
					itemLines = append(itemLines, mdLine{text: "", num: lines[i].num, hasLF: lines[i].hasLF})
					i++
					continue
				}
				indent, _ := mdLineIndent(line)
				if indent >= m.contentIndent {
					itemLines = append(itemLines, mdLine{text: mdStripColumns(line, m.contentIndent), num: lines[i].num, hasLF: lines[i].hasLF})
					i++
					continue
				}
				if nextMarker, ok := mdParseListMarker(line); ok && nextMarker.ordered == ordered && nextMarker.markerChar == markerChar {
					break
				}
				if !mdIsBlank(itemLines[len(itemLines)-1].text) &&
					!mdLineStartsLazyTerminator(line) &&
					mdLinesEndWithParagraph(itemLines, st) {
					itemLines = append(itemLines, mdLine{text: strings.TrimLeft(line, " \t"), num: lines[i].num, hasLF: lines[i].hasLF})
					i++
					continue
				}
				break
			}
		}
		itemEndNum := mdLinesEndLine(lines, i)
		if i == 0 {
			itemEndNum = itemStartNum + 1
		}
		itemOpen := &MarkdownToken{
			Type: "list_item_open", Tag: "li", Nesting: 1, Level: level + 1,
			Markup: string(markerChar), Map: mdMapRange(itemStartNum, itemEndNum),
		}
		if ordered {
			itemOpen.Info = m.number
		}
		tokens = append(tokens, itemOpen)
		tokens = append(tokens, mdParseBlocks(itemLines, level+2, st)...)
		tokens = append(tokens, &MarkdownToken{Type: "list_item_close", Tag: "li", Nesting: -1, Level: level + 1, Markup: string(markerChar)})
		listEndNum = itemEndNum
	}
	listOpen.Map = mdMapRange(lines[start].num, listEndNum)
	tokens = append(tokens, &MarkdownToken{Type: closeType, Tag: tag, Nesting: -1, Level: level, Markup: string(markerChar)})
	return tokens, i
}

// mdParagraphInterrupts reports whether line starts a block which can interrupt
// a paragraph.
func mdParagraphInterrupts(line string) bool {
	indent, idx := mdLineIndent(line)
	if indent >= 4 || idx >= len(line) {
		return false
	}
	s := line[idx:]
	if mdIsATXHeadingLine(line) || mdIsThematicBreak(s) {
		return true
	}
	if s[0] == '>' {
		return true
	}
	if _, _, _, _, ok := mdFenceOpen(line); ok {
		return true
	}
	if mdHTMLBlockKind(line, false) > 0 {
		return true
	}
	if m, ok := mdParseListMarker(line); ok {
		if m.empty {
			return false
		}
		if m.ordered && m.number != "1" {
			return false
		}
		return true
	}
	return false
}

// mdIsATXHeadingLine reports whether line is an ATX heading.
func mdIsATXHeadingLine(line string) bool {
	_, _, ok := mdATXHeadingHeader(line)
	return ok
}

// mdLineStartsInterruptingBlock reports whether line starts a block which
// terminates a paragraph (and therefore ends a lazy continuation).
func mdLineStartsInterruptingBlock(line string) bool {
	if mdIsBlank(line) {
		return false
	}
	return mdParagraphInterrupts(line)
}

// mdLineStartsLazyTerminator reports whether line terminates a lazy
// continuation inside a container (blockquote or list item). Unlike a
// top-level paragraph, any list marker terminates a lazy line.
func mdLineStartsLazyTerminator(line string) bool {
	if mdIsBlank(line) {
		return false
	}
	indent, idx := mdLineIndent(line)
	if indent >= 4 || idx >= len(line) {
		return false
	}
	if _, ok := mdParseListMarker(line); ok {
		return true
	}
	return mdParagraphInterrupts(line)
}

// mdLineTerminatesTable reports whether line terminates a table body.
func mdLineTerminatesTable(line string) bool {
	indent, idx := mdLineIndent(line)
	if mdIsBlank(line) {
		return true
	}
	if indent >= 4 || idx >= len(line) {
		return indent >= 4
	}
	s := line[idx:]
	if mdIsThematicBreak(s) || s[0] == '>' || mdIsATXHeadingLine(line) {
		return true
	}
	if _, _, _, _, ok := mdFenceOpen(line); ok {
		return true
	}
	if mdHTMLBlockKind(line, false) > 0 {
		return true
	}
	if _, ok := mdParseListMarker(line); ok {
		return true
	}
	return false
}

// mdParseHTMLBlock parses an HTML block.
func mdParseHTMLBlock(lines []mdLine, start, level int) ([]*MarkdownToken, int, bool) {
	kind := mdHTMLBlockKind(lines[start].text, true)
	if kind == 0 {
		return nil, start, false
	}
	end := start + 1
	switch kind {
	case 1, 2, 3, 4, 5:
		check := func(line string) bool { return mdHTMLBlockEnds(kind, line) }
		if !check(lines[start].text) {
			for end < len(lines) {
				if check(lines[end].text) {
					end++
					break
				}
				end++
			}
		}
	default:
		for end < len(lines) && !mdIsBlank(lines[end].text) {
			end++
		}
	}
	var builder strings.Builder
	for j := start; j < end; j++ {
		builder.WriteString(lines[j].text)
		if j < end-1 || lines[j].hasLF {
			builder.WriteByte('\n')
		}
	}
	content := builder.String()
	token := &MarkdownToken{
		Type: "html_block", Level: level, Content: content,
		Map: mdMapRange(lines[start].num, mdLinesEndLine(lines, end)),
	}
	return []*MarkdownToken{token}, end, true
}

var mdHTMLBlockTags = map[string]struct{}{
	"address": {}, "article": {}, "aside": {}, "base": {}, "basefont": {},
	"blockquote": {}, "body": {}, "caption": {}, "center": {}, "col": {},
	"colgroup": {}, "dd": {}, "details": {}, "dialog": {}, "dir": {}, "div": {},
	"dl": {}, "dt": {}, "fieldset": {}, "figcaption": {}, "figure": {},
	"footer": {}, "form": {}, "frame": {}, "frameset": {}, "h1": {}, "h2": {},
	"h3": {}, "h4": {}, "h5": {}, "h6": {}, "head": {}, "header": {}, "hr": {},
	"html": {}, "iframe": {}, "legend": {}, "li": {}, "link": {}, "main": {},
	"menu": {}, "menuitem": {}, "nav": {}, "noframes": {}, "ol": {}, "optgroup": {},
	"option": {}, "p": {}, "param": {}, "search": {}, "section": {}, "summary": {},
	markdownTableName: {}, "tbody": {}, "td": {}, "tfoot": {}, "th": {}, "thead": {},
	"title": {}, "tr": {}, "track": {}, "ul": {},
}

var mdHTMLType1Tags = []string{"script", "pre", "style", "textarea"}

// mdHTMLBlockKind returns the HTML block type (1-7) starting at line, or 0.
func mdHTMLBlockKind(line string, allowType7 bool) int {
	indent, idx := mdLineIndent(line)
	if indent > 3 || idx >= len(line) {
		return 0
	}
	s := line[idx:]
	if s[0] != '<' {
		return 0
	}
	lower := strings.ToLower(s)
	for _, tag := range mdHTMLType1Tags {
		prefix := "<" + tag
		if strings.HasPrefix(lower, prefix) {
			rest := lower[len(prefix):]
			if rest == "" || rest[0] == '>' || rest[0] == ' ' || rest[0] == '\t' {
				return 1
			}
		}
	}
	if strings.HasPrefix(s, "<!--") {
		return 2
	}
	if strings.HasPrefix(s, "<?") {
		return 3
	}
	if len(s) >= 3 && s[0] == '<' && s[1] == '!' && mdIsASCIILetter(s[2]) {
		return 4
	}
	if strings.HasPrefix(s, "<![CDATA[") {
		return 5
	}
	// Type 6: block-level tag name.
	rest := strings.TrimPrefix(s[1:], "/")
	nameEnd := 0
	for nameEnd < len(rest) && (mdIsASCIIAlnum(rest[nameEnd]) || rest[nameEnd] == '-') {
		nameEnd++
	}
	if nameEnd > 0 {
		name := strings.ToLower(rest[:nameEnd])
		if _, ok := mdHTMLBlockTags[name]; ok {
			tail := rest[nameEnd:]
			if tail == "" || tail[0] == ' ' || tail[0] == '\t' || tail[0] == '>' || strings.HasPrefix(tail, "/>") {
				return 6
			}
		}
	}
	if allowType7 {
		trimmed := strings.TrimRight(s, " \t")
		if end, ok := mdHTMLTagAt(s, 0); ok && end == len(trimmed) {
			return 7
		}
	}
	return 0
}

// mdHTMLBlockEnds reports whether line satisfies the end condition for an HTML
// block of the given kind.
func mdHTMLBlockEnds(kind int, line string) bool {
	lower := strings.ToLower(line)
	switch kind {
	case 1:
		for _, tag := range mdHTMLType1Tags {
			if strings.Contains(lower, "</"+tag+">") {
				return true
			}
		}
		return false
	case 2:
		return strings.Contains(line, "-->")
	case 3:
		return strings.Contains(line, "?>")
	case 4:
		return strings.Contains(line, ">")
	case 5:
		return strings.Contains(line, "]]>")
	}
	return false
}

// mdEscapedSplit splits a table row on unescaped pipes, like markdown-it's
// escapedSplit.
func mdEscapedSplit(line string) []string {
	result := make([]string, 0)
	current := ""
	lastPos := 0
	escaped := false
	for pos := 0; pos < len(line); pos++ {
		ch := line[pos]
		if ch == '|' {
			if !escaped {
				result = append(result, current+line[lastPos:pos])
				current = ""
				lastPos = pos + 1
			} else {
				current += line[lastPos : pos-1]
				lastPos = pos
			}
		}
		escaped = ch == '\\'
	}
	result = append(result, current+line[lastPos:])
	return result
}

var mdTableDelimiterCellRE = regexp.MustCompile(`^:?-+:?$`)

// mdTableDelimiterAligns parses a table delimiter row, returning the
// alignments ("left", "right", "center" or "").
func mdTableDelimiterAligns(line string) ([]string, bool) {
	indent, idx := mdLineIndent(line)
	if indent > 3 || idx >= len(line) {
		return nil, false
	}
	s := line[idx:]
	if len(s) < 2 {
		return nil, false
	}
	first := s[0]
	second := s[1]
	if first != '|' && first != '-' && first != ':' {
		return nil, false
	}
	if second != '|' && second != '-' && second != ':' && second != ' ' && second != '\t' {
		return nil, false
	}
	if first == '-' && (second == ' ' || second == '\t') {
		return nil, false
	}
	for i := 2; i < len(s); i++ {
		c := s[i]
		if c != '|' && c != '-' && c != ':' && c != ' ' && c != '\t' {
			return nil, false
		}
	}
	columns := strings.Split(strings.TrimRight(s, " \t"), "|")
	aligns := make([]string, 0, len(columns))
	for i, column := range columns {
		cell := strings.Trim(column, " \t")
		if cell == "" {
			if i == 0 || i == len(columns)-1 {
				continue
			}
			return nil, false
		}
		if !mdTableDelimiterCellRE.MatchString(cell) {
			return nil, false
		}
		align := ""
		if strings.HasSuffix(cell, ":") {
			if strings.HasPrefix(cell, ":") {
				align = markdownAlignCenter
			} else {
				align = markdownAlignRight
			}
		} else if strings.HasPrefix(cell, ":") {
			align = markdownAlignLeft
		}
		aligns = append(aligns, align)
	}
	return aligns, true
}

// mdTableHeaderCells returns the header cells if lines form a table header.
func mdTableHeaderCells(headerLine, delimiterLine string) ([]string, []string, bool) {
	aligns, ok := mdTableDelimiterAligns(delimiterLine)
	if !ok {
		return nil, nil, false
	}
	header := strings.TrimSpace(headerLine)
	if !strings.Contains(header, "|") {
		return nil, nil, false
	}
	columns := mdEscapedSplit(header)
	if len(columns) > 0 && columns[0] == "" {
		columns = columns[1:]
	}
	if len(columns) > 0 && columns[len(columns)-1] == "" {
		columns = columns[:len(columns)-1]
	}
	if len(columns) == 0 || len(columns) != len(aligns) {
		return nil, nil, false
	}
	return columns, aligns, true
}

// mdParseTable parses a GFM table starting at start.
func mdParseTable(lines []mdLine, start, level int, _ *mdParseState) ([]*MarkdownToken, int, bool) {
	if start+1 >= len(lines) {
		return nil, start, false
	}
	columns, aligns, ok := mdTableHeaderCells(lines[start].text, lines[start+1].text)
	if !ok {
		return nil, start, false
	}
	columnCount := len(columns)
	headerNum := lines[start].num
	headerLineMap := mdMapRange(headerNum, headerNum+1)
	tableOpen := &MarkdownToken{Type: "table_open", Tag: markdownTableName, Nesting: 1, Level: level}
	tokens := []*MarkdownToken{
		tableOpen,
		{Type: "thead_open", Tag: "thead", Nesting: 1, Level: level + 1, Map: headerLineMap},
		{Type: "tr_open", Tag: "tr", Nesting: 1, Level: level + 2, Map: headerLineMap},
	}
	for i := 0; i < columnCount; i++ {
		thOpen := &MarkdownToken{Type: "th_open", Tag: "th", Nesting: 1, Level: level + 3}
		if aligns[i] != "" {
			thOpen.Attrs = map[string]any{"style": "text-align:" + aligns[i]}
		}
		tokens = append(tokens,
			thOpen,
			&MarkdownToken{Type: markdownTokenInline, Level: level + 4, Content: strings.Trim(columns[i], " \t"), Map: headerLineMap, Children: []*MarkdownToken{}},
			&MarkdownToken{Type: "th_close", Tag: "th", Nesting: -1, Level: level + 3},
		)
	}
	tokens = append(tokens,
		&MarkdownToken{Type: "tr_close", Tag: "tr", Nesting: -1, Level: level + 2},
		&MarkdownToken{Type: "thead_close", Tag: "thead", Nesting: -1, Level: level + 1},
	)
	j := start + 2
	var tbodyOpen *MarkdownToken
	autocompleted := 0
	for j < len(lines) {
		line := lines[j].text
		if mdLineTerminatesTable(line) {
			break
		}
		row := strings.TrimSpace(line)
		cells := mdEscapedSplit(row)
		if len(cells) > 0 && cells[0] == "" {
			cells = cells[1:]
		}
		if len(cells) > 0 && cells[len(cells)-1] == "" {
			cells = cells[:len(cells)-1]
		}
		autocompleted += columnCount - len(cells)
		if autocompleted > 0x10000 {
			break
		}
		rowNum := lines[j].num
		rowMap := mdMapRange(rowNum, rowNum+1)
		if tbodyOpen == nil {
			tbodyOpen = &MarkdownToken{Type: "tbody_open", Tag: "tbody", Nesting: 1, Level: level + 1}
			tokens = append(tokens, tbodyOpen)
		}
		tokens = append(tokens, &MarkdownToken{Type: "tr_open", Tag: "tr", Nesting: 1, Level: level + 2, Map: rowMap})
		for i := 0; i < columnCount; i++ {
			cell := ""
			if i < len(cells) {
				cell = cells[i]
			}
			tdOpen := &MarkdownToken{Type: "td_open", Tag: "td", Nesting: 1, Level: level + 3}
			if aligns[i] != "" {
				tdOpen.Attrs = map[string]any{"style": "text-align:" + aligns[i]}
			}
			tokens = append(tokens,
				tdOpen,
				&MarkdownToken{Type: markdownTokenInline, Level: level + 4, Content: strings.Trim(cell, " \t"), Map: rowMap, Children: []*MarkdownToken{}},
				&MarkdownToken{Type: "td_close", Tag: "td", Nesting: -1, Level: level + 3},
			)
		}
		tokens = append(tokens, &MarkdownToken{Type: "tr_close", Tag: "tr", Nesting: -1, Level: level + 2})
		j++
	}
	endNum := mdLinesEndLine(lines, j)
	if tbodyOpen != nil {
		tbodyOpen.Map = mdMapRange(lines[start+2].num, endNum)
		tokens = append(tokens, &MarkdownToken{Type: "tbody_close", Tag: "tbody", Nesting: -1, Level: level + 1})
	}
	tokens = append(tokens, &MarkdownToken{Type: "table_close", Tag: markdownTableName, Nesting: -1, Level: level})
	tableOpen.Map = mdMapRange(headerNum, endNum)
	return tokens, j, true
}

// mdParseParagraph parses a paragraph (possibly a setext heading or a group of
// reference definitions).
func mdParseParagraph(lines []mdLine, start, level int, st *mdParseState) ([]*MarkdownToken, int) {
	para := make([]mdLine, 0, 4)
	i := start
	headingLevel := 0
	var setextLine mdLine
	for i < len(lines) {
		line := lines[i].text
		if mdIsBlank(line) {
			break
		}
		indent, idx := mdLineIndent(line)
		if heading, setext, stop := mdParagraphStops(lines, i, indent, idx, len(para) > 0, st); stop {
			if heading > 0 {
				headingLevel = heading
				setextLine = setext
				i++
			}
			break
		}
		para = append(para, mdLine{text: line, num: lines[i].num, hasLF: lines[i].hasLF})
		i++
	}
	if len(para) == 0 {
		// Defensive fallback: consume the line to guarantee progress.
		return []*MarkdownToken{{
			Type: markdownTokenParagraphOpen, Tag: "p", Nesting: 1, Level: level,
			Map: mdMapRange(lines[start].num, lines[start].num+1),
		}}, start + 1
	}
	if headingLevel > 0 {
		texts := make([]string, len(para))
		for index, pl := range para {
			texts[index] = mdStripColumns(pl.text, 0)
		}
		content := strings.TrimSpace(strings.Join(texts, "\n"))
		tag := "h" + strconv.Itoa(headingLevel)
		marker := "="
		if headingLevel == 2 {
			marker = "-"
		}
		headingMap := mdMapRange(para[0].num, setextLine.num+1)
		inlineMap := mdMapRange(para[0].num, setextLine.num)
		return []*MarkdownToken{
			{Type: "heading_open", Tag: tag, Nesting: 1, Level: level, Markup: marker, Map: headingMap},
			{Type: markdownTokenInline, Level: level + 1, Content: content, Map: inlineMap, Children: []*MarkdownToken{}},
			{Type: "heading_close", Tag: tag, Nesting: -1, Level: level, Markup: marker},
		}, i
	}
	// Strip leading link reference definitions.
	consumedDefs := 0
	for consumedDefs < len(para) {
		used, ok := mdParseRefDef(para[consumedDefs:], st.defs)
		if !ok || used <= 0 {
			break
		}
		consumedDefs += used
	}
	para = para[consumedDefs:]
	if len(para) == 0 {
		return nil, i
	}
	texts := make([]string, len(para))
	for index, pl := range para {
		texts[index] = pl.text
	}
	content := strings.TrimSpace(strings.Join(texts, "\n"))
	paraMap := mdMapRange(para[0].num, para[len(para)-1].num+1)
	return []*MarkdownToken{
		{Type: markdownTokenParagraphOpen, Tag: "p", Nesting: 1, Level: level, Map: paraMap},
		{Type: markdownTokenInline, Level: level + 1, Content: content, Map: paraMap, Children: []*MarkdownToken{}},
		{Type: "paragraph_close", Tag: "p", Nesting: -1, Level: level},
	}, i
}

// mdParagraphStops reports whether line stops the paragraph currently being
// parsed. It returns the setext heading level and underline line when line is
// a setext underline.
func mdParagraphStops(lines []mdLine, i, indent, idx int, hasContent bool, st *mdParseState) (headingLevel int, setextLine mdLine, stop bool) {
	if !hasContent {
		return 0, mdLine{}, false
	}
	line := lines[i].text
	if indent <= 3 {
		if h := mdSetextUnderline(line[idx:]); h > 0 {
			return h, lines[i], true
		}
		if mdStartsTable(lines, i, line, st) {
			return 0, mdLine{}, true
		}
	}
	return 0, mdLine{}, mdParagraphInterrupts(line)
}

// mdStartsTable reports whether line begins a table that interrupts a
// paragraph.
func mdStartsTable(lines []mdLine, i int, line string, st *mdParseState) bool {
	if !st.tables || i+1 >= len(lines) {
		return false
	}
	_, _, ok := mdTableHeaderCells(line, lines[i+1].text)
	return ok
}

// ---------------------------------------------------------------------------
// Block helpers for lazy continuation
// ---------------------------------------------------------------------------

// mdTopLevelGroups splits a token stream into groups of tokens at level.
func mdTopLevelGroups(tokens []*MarkdownToken, level int) [][]*MarkdownToken {
	groups := make([][]*MarkdownToken, 0)
	i := 0
	for i < len(tokens) {
		token := tokens[i]
		if token.Level != level || token.Nesting < 0 {
			i++
			continue
		}
		if token.Nesting == 0 {
			groups = append(groups, []*MarkdownToken{token})
			i++
			continue
		}
		start := i
		depth := 0
		for i < len(tokens) {
			depth += tokens[i].Nesting
			i++
			if depth == 0 {
				break
			}
		}
		groups = append(groups, tokens[start:i])
	}
	return groups
}

// mdBlockEndsWithParagraph reports whether the block group ends with an open
// paragraph (at any nesting level).
func mdBlockEndsWithParagraph(group []*MarkdownToken) bool {
	if len(group) == 0 {
		return false
	}
	base := group[0].Level
	switch group[0].Type {
	case markdownTokenParagraphOpen:
		return true
	case "bullet_list_open", "ordered_list_open":
		inner := mdTopLevelGroups(group, base+2)
		if len(inner) == 0 {
			return false
		}
		return mdBlockEndsWithParagraph(inner[len(inner)-1])
	case "blockquote_open":
		inner := mdTopLevelGroups(group, base+1)
		if len(inner) == 0 {
			return false
		}
		return mdBlockEndsWithParagraph(inner[len(inner)-1])
	}
	return false
}

// mdLinesEndWithParagraph reports whether parsing lines would end with an open
// paragraph.
func mdLinesEndWithParagraph(lines []mdLine, st *mdParseState) bool {
	if len(lines) == 0 || mdIsBlank(lines[len(lines)-1].text) {
		return false
	}
	scratch := &mdParseState{
		tables:        st.tables,
		strikethrough: st.strikethrough,
		defs:          make(map[string]mdRefDef, len(st.defs)),
	}
	for key, value := range st.defs {
		scratch.defs[key] = value
	}
	tokens := mdParseBlocks(lines, 0, scratch)
	if len(tokens) == 0 {
		return false
	}
	groups := mdTopLevelGroups(tokens, tokens[0].Level)
	if len(groups) == 0 {
		return false
	}
	return mdBlockEndsWithParagraph(groups[len(groups)-1])
}

// ---------------------------------------------------------------------------
// Reference definitions
// ---------------------------------------------------------------------------

// mdNormalizeReference normalizes a link label for reference lookup.
func mdNormalizeReference(label string) string {
	decoded := mdUnescapeString(label)
	var builder strings.Builder
	space := false
	for _, r := range decoded {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && builder.Len() > 0 {
			builder.WriteByte(' ')
		}
		space = false
		builder.WriteRune(unicode.ToLower(r))
	}
	return builder.String()
}

// mdParseLinkDestination parses a link destination at the start of s.
func mdParseLinkDestination(s string) (dest string, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	if s[0] == '<' {
		i := 1
		var builder strings.Builder
		for i < len(s) {
			c := s[i]
			if c == '\\' && i+1 < len(s) {
				builder.WriteByte(c)
				builder.WriteByte(s[i+1])
				i += 2
				continue
			}
			if c == '\n' || c == '<' {
				return "", "", false
			}
			if c == '>' {
				return builder.String(), s[i+1:], true
			}
			builder.WriteByte(c)
			i++
		}
		return "", "", false
	}
	i := 0
	depth := 0
	for i < len(s) {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			if s[i+1] == ' ' {
				break
			}
			i += 2
			continue
		}
		if c <= 0x20 || c == 0x7f {
			break
		}
		if c == '(' {
			depth++
			if depth > 32 {
				return "", "", false
			}
			i++
			continue
		}
		if c == ')' {
			if depth == 0 {
				break
			}
			depth--
			i++
			continue
		}
		i++
	}
	if i == 0 || depth != 0 {
		return "", "", false
	}
	return s[:i], s[i:], true
}

// mdParseLinkTitle parses a link title at the start of s.
func mdParseLinkTitle(s string) (title string, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	var closer byte
	switch s[0] {
	case '"', '\'':
		closer = s[0]
	case '(':
		closer = ')'
	default:
		return "", "", false
	}
	var builder strings.Builder
	i := 1
	for i < len(s) {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			builder.WriteByte(c)
			builder.WriteByte(s[i+1])
			i += 2
			continue
		}
		if c == closer {
			return builder.String(), s[i+1:], true
		}
		if closer == ')' && c == '(' {
			return "", "", false
		}
		builder.WriteByte(c)
		i++
	}
	return "", "", false
}

// mdParseRefDef parses one link reference definition at the start of lines.
func mdParseRefDef(lines []mdLine, defs map[string]mdRefDef) (int, bool) {
	if len(lines) == 0 {
		return 0, false
	}
	indent, idx := mdLineIndent(lines[0].text)
	if indent > 3 {
		return 0, false
	}
	s := lines[0].text[idx:]
	if !strings.HasPrefix(s, "[") {
		return 0, false
	}
	j := 1
	for j < len(s) {
		if s[j] == '\\' && j+1 < len(s) {
			j += 2
			continue
		}
		if s[j] == '[' {
			return 0, false
		}
		if s[j] == ']' {
			break
		}
		j++
	}
	if j >= len(s) {
		return 0, false
	}
	label := s[1:j]
	if strings.TrimSpace(label) == "" {
		return 0, false
	}
	rest := s[j+1:]
	if !strings.HasPrefix(rest, ":") {
		return 0, false
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	consumed := 1
	if rest == "" {
		if len(lines) < 2 {
			return 0, false
		}
		next := lines[1].text
		ind, id := mdLineIndent(next)
		if ind > 3 {
			return 0, false
		}
		rest = next[id:]
		consumed = 2
	}
	dest, remainder, ok := mdParseLinkDestination(rest)
	if !ok || dest == "" {
		return 0, false
	}
	title := ""
	trimmedRest := strings.TrimLeft(remainder, " \t")
	switch {
	case trimmedRest == "":
		if len(lines) > consumed {
			candidate := lines[consumed].text
			ind, id := mdLineIndent(candidate)
			if ind <= 3 {
				candRest := candidate[id:]
				if strings.HasPrefix(candRest, "\"") || strings.HasPrefix(candRest, "'") || strings.HasPrefix(candRest, "(") {
					if parsedTitle, after, okTitle := mdParseLinkTitle(candRest); okTitle && strings.TrimSpace(after) == "" {
						title = parsedTitle
						consumed++
					}
				}
			}
		}
	case strings.HasPrefix(trimmedRest, "\"") || strings.HasPrefix(trimmedRest, "'") || strings.HasPrefix(trimmedRest, "("):
		parsedTitle, after, okTitle := mdParseLinkTitle(trimmedRest)
		if !okTitle || strings.TrimSpace(after) != "" {
			return 0, false
		}
		title = parsedTitle
	default:
		return 0, false
	}
	key := mdNormalizeReference(label)
	if _, exists := defs[key]; !exists {
		defs[key] = mdRefDef{
			href:  mdNormalizeLink(mdUnescapeString(dest)),
			title: mdUnescapeString(title),
		}
	}
	return consumed, true
}

// ---------------------------------------------------------------------------
// Inline parsing
// ---------------------------------------------------------------------------

// mdIsASCIILetter reports whether c is an ASCII letter.
func mdIsASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// mdIsASCIIDigit reports whether c is an ASCII digit.
func mdIsASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// mdIsASCIIAlnum reports whether c is an ASCII letter or digit.
func mdIsASCIIAlnum(c byte) bool {
	return mdIsASCIILetter(c) || mdIsASCIIDigit(c)
}

// mdIsASCIIPunct reports whether c is ASCII punctuation.
func mdIsASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// mdIsPunct reports whether r is a punctuation character per CommonMark.
func mdIsPunct(r rune) bool {
	if r >= 0 && r < utf8.RuneSelf {
		return mdIsASCIIPunct(byte(r)) //nolint:gosec // r is bounded to ASCII.
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func mdIsHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// mdDelimiter is an emphasis delimiter record (markdown-it Delimiter).
type mdDelimiter struct {
	marker byte
	length int
	token  int
	open   bool
	close  bool
	end    int
}

// mdInlineParser holds the inline parsing state.
type mdInlineParser struct {
	src    string
	st     *mdParseState
	inLink bool
	nodes  []*MarkdownToken
	delims []mdDelimiter
}

// mdParseInline parses inline markdown into tokens.
func mdParseInline(text string, st *mdParseState, inLink bool) []*MarkdownToken {
	parser := &mdInlineParser{src: text, st: st, inLink: inLink}
	parser.parse()
	return parser.nodes
}

func (p *mdInlineParser) addText(text string) {
	if text == "" {
		return
	}
	p.nodes = append(p.nodes, &MarkdownToken{Type: markdownTokenText, Content: text})
}

func (p *mdInlineParser) addToken(token *MarkdownToken) {
	p.nodes = append(p.nodes, token)
}

func (p *mdInlineParser) parse() {
	src := p.src
	var buf strings.Builder
	i := 0
	for i < len(src) {
		c := src[i]
		switch c {
		case '\n':
			i = p.parseNewline(src, i, &buf)
		case '\\':
			i = p.parseBackslash(src, i, &buf)
		case '`':
			i = p.parseCodeSpan(src, i, &buf)
		case '~':
			i = p.parseTilde(src, i, &buf)
		case '*', '_':
			i = p.parseEmphasisDelims(src, i, c, &buf)
		case '[':
			i = p.parseBracket(src, i, &buf)
		case '!':
			i = p.parseBang(src, i, &buf)
		case '<':
			i = p.parseLessThan(src, i, &buf)
		case '&':
			i = p.parseAmpersand(src, i, &buf)
		default:
			buf.WriteByte(c)
			i++
		}
	}
	p.flushText(&buf)
	p.processEmphasis()
	p.joinFragments()
}

// flushText emits any buffered text as a text token.
func (p *mdInlineParser) flushText(buf *strings.Builder) {
	if buf.Len() > 0 {
		p.addText(buf.String())
		buf.Reset()
	}
}

// parseNewline handles a newline at i, skipping indentation on the next line.
func (p *mdInlineParser) parseNewline(src string, i int, buf *strings.Builder) int {
	p.flushText(buf)
	p.handleNewline()
	i++
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i
}

// parseBackslash handles a backslash escape at i.
func (p *mdInlineParser) parseBackslash(src string, i int, buf *strings.Builder) int {
	p.flushText(buf)
	if i+1 < len(src) && src[i+1] == '\n' {
		p.addToken(&MarkdownToken{Type: "hardbreak", Tag: "br"})
		i += 2
		for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
		return i
	}
	if i+1 < len(src) && mdIsASCIIPunct(src[i+1]) {
		buf.WriteByte(src[i+1])
		return i + 2
	}
	buf.WriteByte('\\')
	return i + 1
}

// parseCodeSpan handles a backtick run at i.
func (p *mdInlineParser) parseCodeSpan(src string, i int, buf *strings.Builder) int {
	p.flushText(buf)
	end, content, ok := mdScanCodeSpan(src, i)
	if ok {
		p.addToken(&MarkdownToken{Type: "code_inline", Tag: "code", Content: content})
		return end
	}
	j := i
	for j < len(src) && src[j] == '`' {
		j++
	}
	buf.WriteString(src[i:j])
	return j
}

// parseTilde handles a tilde run at i.
func (p *mdInlineParser) parseTilde(src string, i int, buf *strings.Builder) int {
	if p.st == nil || !p.st.strikethrough {
		buf.WriteByte('~')
		return i + 1
	}
	p.flushText(buf)
	run := 0
	for i+run < len(src) && src[i+run] == '~' {
		run++
	}
	if run < 2 {
		buf.WriteString(src[i : i+run])
		return i + run
	}
	canOpen, canClose := mdScanDelims(src, i, run, true)
	if run%2 == 1 {
		// The odd tilde is left as text (markdown-it splits odd runs).
		p.addText("~")
	}
	// markdown-it puts the lone "~" at the start of the run.
	for k := 0; k < run/2; k++ {
		token := &MarkdownToken{Type: markdownTokenText, Content: "~~"}
		p.nodes = append(p.nodes, token)
		p.delims = append(p.delims, mdDelimiter{
			marker: '~', length: 0, token: len(p.nodes) - 1,
			open: canOpen, close: canClose, end: -1,
		})
	}
	return i + run
}

// parseEmphasisDelims handles an emphasis delimiter run of c at i.
func (p *mdInlineParser) parseEmphasisDelims(src string, i int, c byte, buf *strings.Builder) int {
	p.flushText(buf)
	run := 0
	for i+run < len(src) && src[i+run] == c {
		run++
	}
	canOpen, canClose := mdScanDelims(src, i, run, c == '*')
	for k := 0; k < run; k++ {
		token := &MarkdownToken{Type: markdownTokenText, Content: string(c)}
		p.nodes = append(p.nodes, token)
		p.delims = append(p.delims, mdDelimiter{
			marker: c, length: run, token: len(p.nodes) - 1,
			open: canOpen, close: canClose, end: -1,
		})
	}
	return i + run
}

// parseBracket handles a '[' at i.
func (p *mdInlineParser) parseBracket(_ string, i int, buf *strings.Builder) int {
	if !p.inLink {
		p.flushText(buf)
		if end, ok := p.tryLink(i, false); ok {
			return end
		}
	}
	buf.WriteByte('[')
	return i + 1
}

// parseBang handles a '!' at i.
func (p *mdInlineParser) parseBang(src string, i int, buf *strings.Builder) int {
	if i+1 < len(src) && src[i+1] == '[' {
		p.flushText(buf)
		if end, ok := p.tryLink(i, true); ok {
			return end
		}
	}
	buf.WriteByte('!')
	return i + 1
}

// parseLessThan handles a '<' at i (autolinks and inline HTML).
func (p *mdInlineParser) parseLessThan(src string, i int, buf *strings.Builder) int {
	p.flushText(buf)
	if end, tokens, ok := mdScanAutolink(src, i); ok {
		p.nodes = append(p.nodes, tokens...)
		return end
	}
	if content, end, ok := mdScanHTMLInline(src, i); ok {
		p.addToken(&MarkdownToken{Type: "html_inline", Content: content})
		return end
	}
	buf.WriteByte('<')
	return i + 1
}

// parseAmpersand handles an '&' at i (HTML entities).
func (p *mdInlineParser) parseAmpersand(src string, i int, buf *strings.Builder) int {
	p.flushText(buf)
	if decoded, end, ok := mdDecodeEntity(src, i); ok {
		buf.WriteString(decoded)
		return end
	}
	buf.WriteByte('&')
	return i + 1
}

func (p *mdInlineParser) handleNewline() {
	hard := false
	if n := len(p.nodes); n > 0 {
		last := p.nodes[n-1]
		if last.Type == markdownTokenText && strings.HasSuffix(last.Content, " ") {
			trimmed := strings.TrimRight(last.Content, " ")
			spaces := len(last.Content) - len(trimmed)
			last.Content = trimmed
			if spaces >= 2 {
				hard = true
			}
			if last.Content == "" {
				p.nodes = p.nodes[:n-1]
			}
		}
	}
	if hard {
		p.addToken(&MarkdownToken{Type: "hardbreak", Tag: "br"})
	} else {
		p.addToken(&MarkdownToken{Type: "softbreak", Tag: "br"})
	}
}

// tryLink tries to parse a link (or image) starting at openIdx.
func (p *mdInlineParser) tryLink(openIdx int, image bool) (int, bool) {
	src := p.src
	bracketIdx := openIdx
	labelStart := openIdx + 1
	if image {
		bracketIdx = openIdx + 1
		labelStart = openIdx + 2
	}
	closeIdx := mdFindMatchingBracket(src, bracketIdx)
	if closeIdx < 0 {
		return 0, false
	}
	labelRaw := src[labelStart:closeIdx]
	after := closeIdx + 1
	var href, title string
	var hasTitle bool
	var end int

	switch {
	case after < len(src) && src[after] == '(':
		h, t, ht, targetEnd, ok := mdParseInlineLinkTarget(src, after)
		if !ok {
			return 0, false
		}
		href, title, hasTitle, end = h, t, ht, targetEnd
	case after < len(src) && src[after] == '[':
		// Full or collapsed reference link.
		j := after + 1
		for j < len(src) {
			if src[j] == '\\' && j+1 < len(src) {
				j += 2
				continue
			}
			if src[j] == '[' {
				return 0, false
			}
			if src[j] == ']' {
				break
			}
			j++
		}
		if j >= len(src) {
			return 0, false
		}
		refLabel := src[after+1 : j]
		if refLabel == "" {
			refLabel = labelRaw
		}
		if p.st == nil {
			return 0, false
		}
		def, ok := p.st.defs[mdNormalizeReference(refLabel)]
		if !ok {
			return 0, false
		}
		href, title, hasTitle = def.href, def.title, def.title != ""
		end = j + 1
	default:
		// Shortcut reference link.
		if p.st == nil {
			return 0, false
		}
		def, ok := p.st.defs[mdNormalizeReference(labelRaw)]
		if !ok {
			return 0, false
		}
		href, title, hasTitle = def.href, def.title, def.title != ""
		end = after
	}
	if !image {
		// Links may not contain other links; if the label contains a link,
		// the outer bracket is plain text (the inner link wins).
		if mdInlineContainsLink(labelRaw, p.st) {
			return 0, false
		}
	}
	var children []*MarkdownToken
	if image {
		children = mdParseInline(labelRaw, p.st, false)
		attrs := map[string]any{"src": href, "alt": ""}
		if hasTitle {
			attrs["title"] = title
		}
		p.addToken(&MarkdownToken{Type: "image", Tag: "img", Content: labelRaw, Attrs: attrs, Children: children})
		return end, true
	}
	children = mdParseInline(labelRaw, p.st, true)
	attrs := map[string]any{"href": href}
	if hasTitle {
		attrs["title"] = title
	}
	p.addToken(&MarkdownToken{Type: markdownTokenLinkOpen, Tag: "a", Nesting: 1, Attrs: attrs})
	p.nodes = append(p.nodes, children...)
	p.addToken(&MarkdownToken{Type: "link_close", Tag: "a", Nesting: -1})
	return end, true
}

// mdInlineContainsLink reports whether inline markdown contains a link.
func mdInlineContainsLink(text string, st *mdParseState) bool {
	if !strings.Contains(text, "[") {
		return false
	}
	for _, token := range mdParseInline(text, st, false) {
		if token.Type == markdownTokenLinkOpen {
			return true
		}
	}
	return false
}

// mdFindMatchingBracket finds the ']' matching the '[' at openIdx.
func mdFindMatchingBracket(src string, openIdx int) int {
	depth := 1
	i := openIdx + 1
	for i < len(src) {
		c := src[i]
		if c == '\\' && i+1 < len(src) {
			i += 2
			continue
		}
		if c == '`' {
			run := 0
			for i+run < len(src) && src[i+run] == '`' {
				run++
			}
			if end, ok := mdFindCodeSpanEnd(src, i, run); ok {
				i = end
				continue
			}
			i += run
			continue
		}
		switch c {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return -1
}

// mdFindCodeSpanEnd finds the end of a code span whose opening backtick run
// starts at start and has length run.
func mdFindCodeSpanEnd(src string, start, run int) (int, bool) {
	i := start + run
	for i < len(src) {
		if src[i] == '`' {
			j := i
			for j < len(src) && src[j] == '`' {
				j++
			}
			if j-i == run {
				return j, true
			}
			i = j
			continue
		}
		i++
	}
	return 0, false
}

// mdScanCodeSpan scans a code span starting at start.
func mdScanCodeSpan(src string, start int) (end int, content string, ok bool) {
	run := 0
	for start+run < len(src) && src[start+run] == '`' {
		run++
	}
	i := start + run
	for i < len(src) {
		if src[i] == '`' {
			j := i
			for j < len(src) && src[j] == '`' {
				j++
			}
			if j-i == run {
				raw := src[start+run : i]
				raw = strings.ReplaceAll(raw, "\n", " ")
				if len(raw) >= 2 && raw[0] == ' ' && raw[len(raw)-1] == ' ' && strings.Trim(raw, " ") != "" {
					raw = raw[1 : len(raw)-1]
				}
				return j, raw, true
			}
			i = j
			continue
		}
		i++
	}
	return start + run, "", false
}

// mdScanDelims scans a delimiter run and determines whether it can open and/or
// close emphasis (markdown-it StateInline.scanDelims).
func mdScanDelims(src string, start, run int, canSplitWord bool) (canOpen, canClose bool) {
	lastChar := ' '
	if start > 0 {
		lastChar, _ = utf8.DecodeLastRuneInString(src[:start])
	}
	nextChar := ' '
	if start+run < len(src) {
		nextChar, _ = utf8.DecodeRuneInString(src[start+run:])
	}
	isLastPunct := mdIsPunct(lastChar)
	isNextPunct := mdIsPunct(nextChar)
	isLastSpace := unicode.IsSpace(lastChar)
	isNextSpace := unicode.IsSpace(nextChar)
	leftFlanking := !isNextSpace && (!isNextPunct || isLastSpace || isLastPunct)
	rightFlanking := !isLastSpace && (!isLastPunct || isNextSpace || isNextPunct)
	canOpen = leftFlanking && (canSplitWord || !rightFlanking || isLastPunct)
	canClose = rightFlanking && (canSplitWord || !leftFlanking || isNextPunct)
	return canOpen, canClose
}

// mdSkipLinkSpace skips spaces, tabs and newlines in an inline link target.
func mdSkipLinkSpace(src string, i int) int {
	for i < len(src) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\n') {
		i++
	}
	return i
}

// mdScanAngleLinkDestination scans a "<...>" link destination starting at i
// (the '<'), returning the raw destination and the index just after the '>'.
func mdScanAngleLinkDestination(src string, i int) (string, int, bool) {
	start := i + 1
	j := start
	for j < len(src) {
		switch src[j] {
		case '\\':
			if j+1 < len(src) {
				j += 2
				continue
			}
		case '\n', '<':
			return "", 0, false
		case '>':
			return src[start:j], j + 1, true
		}
		j++
	}
	return "", 0, false
}

// mdScanLinkDestination scans a link destination in an inline link target
// starting at i. It returns the raw destination, the index just after it and
// whether it is valid.
func mdScanLinkDestination(src string, i int) (dest string, next int, ok bool) {
	if i < len(src) && src[i] == '<' {
		return mdScanAngleLinkDestination(src, i)
	}
	start := i
	depth := 0
	for i < len(src) {
		c := src[i]
		if c == '\\' && i+1 < len(src) {
			if src[i+1] == ' ' {
				break
			}
			i += 2
			continue
		}
		if c <= 0x20 || c == 0x7f {
			break
		}
		if c == '(' {
			depth++
			if depth > 32 {
				return "", 0, false
			}
			i++
			continue
		}
		if c == ')' {
			if depth == 0 {
				break
			}
			depth--
			i++
			continue
		}
		i++
	}
	if depth != 0 {
		return "", 0, false
	}
	return src[start:i], i, true
}

// mdParseInlineLinkTarget parses "(dest 'title')" at pos.
func mdParseInlineLinkTarget(src string, pos int) (href, title string, hasTitle bool, end int, ok bool) {
	i := mdSkipLinkSpace(src, pos+1)
	if i < len(src) && src[i] == ')' {
		return "", "", false, i + 1, true
	}
	dest, i, ok := mdScanLinkDestination(src, i)
	if !ok {
		return "", "", false, 0, false
	}
	wsStart := i
	i = mdSkipLinkSpace(src, i)
	if i < len(src) && i > wsStart && (src[i] == '\'' || src[i] == '"' || src[i] == '(') {
		parsedTitle, after, okTitle := mdParseLinkTitle(src[i:])
		if !okTitle {
			return "", "", false, 0, false
		}
		title = parsedTitle
		hasTitle = true
		i = mdSkipLinkSpace(src, len(src)-len(after))
	}
	if i >= len(src) || src[i] != ')' {
		return "", "", false, 0, false
	}
	return mdNormalizeLink(mdUnescapeString(dest)), mdUnescapeString(title), hasTitle, i + 1, true
}

// mdNormalizeLink percent-encodes a link destination like markdown-it's
// normalizeLink.
func mdNormalizeLink(dest string) string {
	var builder strings.Builder
	for i := 0; i < len(dest); {
		c := dest[i]
		if c >= 0x80 {
			_, size := utf8.DecodeRuneInString(dest[i:])
			for j := 0; j < size; j++ {
				fmt.Fprintf(&builder, "%%%02X", dest[i+j])
			}
			i += size
			continue
		}
		if c == '%' {
			if i+2 < len(dest) && mdIsHexDigit(dest[i+1]) && mdIsHexDigit(dest[i+2]) {
				builder.WriteString(dest[i : i+3])
				i += 3
				continue
			}
			// A stray percent sign is encoded as %25, like markdown-it's
			// mdurl.encode.
			builder.WriteString("%25")
			i++
			continue
		}
		if mdIsURICharacter(c) {
			builder.WriteByte(c)
		} else {
			fmt.Fprintf(&builder, "%%%02X", c)
		}
		i++
	}
	return builder.String()
}

func mdIsHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func mdIsURICharacter(c byte) bool {
	if mdIsASCIIAlnum(c) {
		return true
	}
	return strings.IndexByte("-_.~:/?#[]@!$&'()*+,;=%", c) >= 0
}

// mdUnescapeString decodes backslash escapes and entities in a string.
func mdUnescapeString(s string) string {
	if !strings.ContainsAny(s, "\\&") {
		return s
	}
	var builder strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\\' && i+1 < len(s) && mdIsASCIIPunct(s[i+1]) {
			builder.WriteByte(s[i+1])
			i += 2
			continue
		}
		if c == '&' {
			if decoded, end, ok := mdDecodeEntity(s, i); ok {
				builder.WriteString(decoded)
				i = end
				continue
			}
		}
		builder.WriteByte(c)
		i++
	}
	return builder.String()
}

// mdUnquotePercent decodes percent escapes like Python's urllib.parse.unquote.
func mdUnquotePercent(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	decoded, err := url.PathUnescape(s)
	if err != nil {
		return s
	}
	return decoded
}

var mdURIAutolinkRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]{1,31}:[^\s<>]*$`)
var mdEmailAutolinkRE = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")

// mdScanAutolink scans an autolink at pos ('<').
func mdScanAutolink(src string, pos int) (int, []*MarkdownToken, bool) {
	j := pos + 1
	for j < len(src) && src[j] != '>' {
		if src[j] == '<' || src[j] == '\n' || src[j] == ' ' || src[j] == '\t' {
			return 0, nil, false
		}
		j++
	}
	if j >= len(src) {
		return 0, nil, false
	}
	inner := src[pos+1 : j]
	if mdURIAutolinkRE.MatchString(inner) && !strings.Contains(inner, "\n") {
		href := mdNormalizeLink(inner)
		return j + 1, []*MarkdownToken{
			{Type: markdownTokenLinkOpen, Tag: "a", Nesting: 1, Info: markdownLinkInfoAuto, Attrs: map[string]any{"href": href}},
			{Type: markdownTokenText, Content: inner},
			{Type: "link_close", Tag: "a", Nesting: -1, Info: markdownLinkInfoAuto},
		}, true
	}
	if mdEmailAutolinkRE.MatchString(inner) {
		return j + 1, []*MarkdownToken{
			{Type: markdownTokenLinkOpen, Tag: "a", Nesting: 1, Info: markdownLinkInfoAuto, Attrs: map[string]any{"href": "mailto:" + inner}},
			{Type: markdownTokenText, Content: inner},
			{Type: "link_close", Tag: "a", Nesting: -1, Info: markdownLinkInfoAuto},
		}, true
	}
	return 0, nil, false
}

// mdHTMLTagAt scans an open or closing HTML tag at s[pos] == '<', returning
// the index just after the tag.
func mdHTMLTagAt(s string, pos int) (int, bool) {
	if pos >= len(s) || s[pos] != '<' {
		return 0, false
	}
	i := pos + 1
	if i < len(s) && s[i] == '/' {
		return mdHTMLClosingTagAt(s, i)
	}
	if i >= len(s) || !mdIsASCIILetter(s[i]) {
		return 0, false
	}
	i++
	for i < len(s) && (mdIsASCIIAlnum(s[i]) || s[i] == '-') {
		i++
	}
	return mdHTMLTagAttributesEnd(s, i)
}

// mdHTMLClosingTagAt scans the remainder of a closing HTML tag, starting at
// the slash character.
func mdHTMLClosingTagAt(s string, i int) (int, bool) {
	i++
	if i >= len(s) || !mdIsASCIILetter(s[i]) {
		return 0, false
	}
	i++
	for i < len(s) && (mdIsASCIIAlnum(s[i]) || s[i] == '-') {
		i++
	}
	for i < len(s) && mdIsHTMLSpace(s[i]) {
		i++
	}
	if i < len(s) && s[i] == '>' {
		return i + 1, true
	}
	return 0, false
}

// mdHTMLTagAttributesEnd scans the attributes of an opening HTML tag starting
// at i, returning the index just after the tag.
func mdHTMLTagAttributesEnd(s string, i int) (int, bool) {
	for {
		ws := 0
		for i < len(s) && mdIsHTMLSpace(s[i]) {
			i++
			ws++
		}
		if i >= len(s) {
			return 0, false
		}
		if s[i] == '>' {
			return i + 1, true
		}
		if s[i] == '/' && i+1 < len(s) && s[i+1] == '>' {
			return i + 2, true
		}
		if ws == 0 {
			return 0, false
		}
		if !mdIsHTMLAttrNameStart(s[i]) {
			return 0, false
		}
		i++
		for i < len(s) && mdIsHTMLAttrNameChar(s[i]) {
			i++
		}
		var ok bool
		if i, ok = mdHTMLAttrValueEnd(s, i); !ok {
			return 0, false
		}
	}
}

// mdIsHTMLAttrNameStart reports whether c may start an HTML attribute name.
func mdIsHTMLAttrNameStart(c byte) bool {
	return mdIsASCIILetter(c) || c == '_' || c == ':'
}

// mdIsHTMLAttrNameChar reports whether c may continue an HTML attribute name.
func mdIsHTMLAttrNameChar(c byte) bool {
	return mdIsASCIIAlnum(c) || c == '_' || c == '.' || c == ':' || c == '-'
}

// mdHTMLAttrValueEnd skips an optional "= value" after an attribute name at i,
// returning the index after the attribute value (or i when there is none).
func mdHTMLAttrValueEnd(s string, i int) (int, bool) {
	k := i
	for k < len(s) && mdIsHTMLSpace(s[k]) {
		k++
	}
	if k >= len(s) || s[k] != '=' {
		return i, true
	}
	k++
	for k < len(s) && mdIsHTMLSpace(s[k]) {
		k++
	}
	if k >= len(s) {
		return 0, false
	}
	if s[k] == '"' || s[k] == '\'' {
		quote := s[k]
		k++
		for k < len(s) && s[k] != quote {
			k++
		}
		if k >= len(s) {
			return 0, false
		}
		return k + 1, true
	}
	start := k
	for k < len(s) && !mdIsHTMLSpace(s[k]) && s[k] != '"' && s[k] != '\'' &&
		s[k] != '=' && s[k] != '<' && s[k] != '>' && s[k] != '`' {
		k++
	}
	if k == start {
		return 0, false
	}
	return k, true
}

// mdScanHTMLInline scans an inline HTML tag or comment at pos ('<').
func mdScanHTMLInline(src string, pos int) (string, int, bool) {
	rest := src[pos:]
	switch {
	case strings.HasPrefix(rest, "<!--"):
		if end := strings.Index(rest[4:], "-->"); end >= 0 {
			total := pos + 4 + end + 3
			return src[pos:total], total, true
		}
		return "", 0, false
	case strings.HasPrefix(rest, "<?"):
		if end := strings.Index(rest[2:], "?>"); end >= 0 {
			total := pos + 2 + end + 2
			return src[pos:total], total, true
		}
		return "", 0, false
	case strings.HasPrefix(rest, "<![CDATA["):
		if end := strings.Index(rest[9:], "]]>"); end >= 0 {
			total := pos + 9 + end + 3
			return src[pos:total], total, true
		}
		return "", 0, false
	case len(rest) >= 3 && rest[1] == '!' && mdIsASCIILetter(rest[2]):
		if end := strings.IndexByte(rest, '>'); end >= 0 {
			total := pos + end + 1
			return src[pos:total], total, true
		}
		return "", 0, false
	}
	if end, ok := mdHTMLTagAt(src, pos); ok {
		return src[pos:end], end, true
	}
	return "", 0, false
}

// mdNamedEntities maps common HTML named entities to their values.
var mdNamedEntities = map[string]string{
	"amp": "&", "lt": "<", "gt": ">", "quot": "\"", "apos": "'",
	"nbsp": "\u00a0", "iexcl": "¡", "cent": "¢", "pound": "£", "curren": "¤",
	"yen": "¥", "brvbar": "¦", "sect": "§", "uml": "¨", "copy": "©",
	"ordf": "ª", "laquo": "«", "not": "¬", "shy": "\u00ad", "reg": "®",
	"macr": "¯", "deg": "°", "plusmn": "±", "sup2": "²", "sup3": "³",
	"acute": "´", "micro": "µ", "para": "¶", "middot": "·", "cedil": "¸",
	"sup1": "¹", "ordm": "º", "raquo": "»", "frac14": "¼", "frac12": "½",
	"frac34": "¾", "iquest": "¿", "times": "×", "divide": "÷",
	"Agrave": "À", "Aacute": "Á", "Acirc": "Â", "Atilde": "Ã", "Auml": "Ä",
	"Aring": "Å", "AElig": "Æ", "Ccedil": "Ç", "Egrave": "È", "Eacute": "É",
	"Ecirc": "Ê", "Euml": "Ë", "Igrave": "Ì", "Iacute": "Í", "Icirc": "Î",
	"Iuml": "Ï", "ETH": "Ð", "Ntilde": "Ñ", "Ograve": "Ò", "Oacute": "Ó",
	"Ocirc": "Ô", "Otilde": "Õ", "Ouml": "Ö", "Oslash": "Ø", "Ugrave": "Ù",
	"Uacute": "Ú", "Ucirc": "Û", "Uuml": "Ü", "Yacute": "Ý", "THORN": "Þ",
	"szlig": "ß", "agrave": "à", "aacute": "á", "acirc": "â", "atilde": "ã",
	"auml": "ä", "aring": "å", "aelig": "æ", "ccedil": "ç", "egrave": "è",
	"eacute": "é", "ecirc": "ê", "euml": "ë", "igrave": "ì", "iacute": "í",
	"icirc": "î", "iuml": "ï", "eth": "ð", "ntilde": "ñ", "ograve": "ò",
	"oacute": "ó", "ocirc": "ô", "otilde": "õ", "ouml": "ö", "oslash": "ø",
	"ugrave": "ù", "uacute": "ú", "ucirc": "û", "uuml": "ü", "yacute": "ý",
	"thorn": "þ", "yuml": "ÿ",
	"OElig": "Œ", "oelig": "œ", "Scaron": "Š", "scaron": "š", "Yuml": "Ÿ",
	"fnof": "ƒ", "circ": "ˆ", "tilde": "˜",
	"Alpha": "Α", "Beta": "Β", "Gamma": "Γ", "Delta": "Δ", "Epsilon": "Ε",
	"Zeta": "Ζ", "Eta": "Η", "Theta": "Θ", "Iota": "Ι", "Kappa": "Κ",
	"Lambda": "Λ", "Mu": "Μ", "Nu": "Ν", "Xi": "Ξ", "Omicron": "Ο",
	"Pi": "Π", "Rho": "Ρ", "Sigma": "Σ", "Tau": "Τ", "Upsilon": "Υ",
	"Phi": "Φ", "Chi": "Χ", "Psi": "Ψ", "Omega": "Ω",
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "omicron": "ο",
	"pi": "π", "rho": "ρ", "sigmaf": "ς", "sigma": "σ", "tau": "τ",
	"upsilon": "υ", "phi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"thetasym": "ϑ", "upsih": "ϒ", "piv": "ϖ",
	"ensp": "\u2002", "emsp": "\u2003", "thinsp": "\u2009", "zwnj": "\u200c",
	"zwj": "\u200d", "lrm": "\u200e", "rlm": "\u200f", "ndash": "–",
	"mdash": "—", "lsquo": "‘", "rsquo": "’", "sbquo": "‚", "ldquo": "“",
	"rdquo": "”", "bdquo": "„", "dagger": "†", "Dagger": "‡", "bull": "•",
	"hellip": "…", "permil": "‰", "prime": "′", "Prime": "″", "lsaquo": "‹",
	"rsaquo": "›", "oline": "‾", "frasl": "⁄", "euro": "€",
	"image": "ℑ", "weierp": "℘", "real": "ℜ", "trade": "™", "alefsym": "ℵ",
	"larr": "←", "uarr": "↑", "rarr": "→", "darr": "↓", "harr": "↔",
	"crarr": "↵", "lArr": "⇐", "uArr": "⇑", "rArr": "⇒", "dArr": "⇓",
	"hArr": "⇔", "forall": "∀", "part": "∂", "exist": "∃", "empty": "∅",
	"nabla": "∇", "isin": "∈", "notin": "∉", "ni": "∋", "prod": "∏",
	"sum": "∑", "minus": "−", "lowast": "∗", "radic": "√", "prop": "∝",
	"infin": "∞", "ang": "∠", "and": "∧", "or": "∨", "cap": "∩", "cup": "∪",
	"int": "∫", "there4": "∴", "sim": "∼", "cong": "≅", "asymp": "≈",
	"ne": "≠", "equiv": "≡", "le": "≤", "ge": "≥", "sub": "⊂", "sup": "⊃",
	"nsub": "⊄", "sube": "⊆", "supe": "⊇", "oplus": "⊕", "otimes": "⊗",
	"perp": "⊥", "sdot": "⋅", "lceil": "⌈", "rceil": "⌉", "lfloor": "⌊",
	"rfloor": "⌋", "lang": "〈", "rang": "〉", "loz": "◊", "spades": "♠",
	"clubs": "♣", "hearts": "♥", "diams": "♦",
	"Tab": "\t", "NewLine": "\n", "nbsp_": "\u00a0",
}

// mdDecodeEntity decodes an HTML entity at pos ('&').
func mdDecodeEntity(src string, pos int) (string, int, bool) {
	if pos >= len(src) || src[pos] != '&' {
		return "", 0, false
	}
	maxEnd := pos + 34
	if maxEnd > len(src) {
		maxEnd = len(src)
	}
	semi := -1
	for i := pos + 1; i < maxEnd; i++ {
		c := src[i]
		if c == ';' {
			semi = i
			break
		}
		if c == '&' || c == ' ' || c == '\n' || c == '\t' {
			break
		}
	}
	if semi < 0 {
		return "", 0, false
	}
	body := src[pos+1 : semi]
	if body == "" {
		return "", 0, false
	}
	if body[0] == '#' {
		return mdDecodeNumericEntity(body, semi+1)
	}
	value, ok := mdNamedEntities[body]
	if !ok {
		return "", 0, false
	}
	return value, semi + 1, true
}

// mdDecodeNumericEntity decodes a numeric character reference body such as
// "#123" or "#x1F", returning the replacement text, the index after the
// entity and whether the reference is syntactically valid.
func mdDecodeNumericEntity(body string, next int) (string, int, bool) {
	digits := body[1:]
	base := 10
	maxDigits := 7
	if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
		digits = digits[1:]
		base = 16
		maxDigits = 6
	}
	if len(digits) == 0 || len(digits) > maxDigits {
		return "", 0, false
	}
	code, err := strconv.ParseInt(digits, base, 64)
	if err != nil {
		return "", 0, false
	}
	if code == 0 || code > 0x10FFFF || (code >= 0xD800 && code <= 0xDFFF) {
		return "\uFFFD", next, true
	}
	return string(rune(code)), next, true //nolint:gosec // code is bounded to valid Unicode scalar values.
}

// processEmphasis matches emphasis delimiters and rewrites tokens (a port of
// markdown-it's balance_pairs, emphasis and strikethrough post-processing).
func (p *mdInlineParser) processEmphasis() {
	if len(p.delims) == 0 {
		return
	}
	p.balanceDelimiters()
	// Emphasis post-processing.
	for i := len(p.delims) - 1; i >= 0; {
		startDelim := &p.delims[i]
		if startDelim.marker != '_' && startDelim.marker != '*' {
			i--
			continue
		}
		if startDelim.end == -1 {
			i--
			continue
		}
		endDelim := &p.delims[startDelim.end]
		isStrong := i > 0 &&
			p.delims[i-1].end == startDelim.end+1 &&
			p.delims[i-1].marker == startDelim.marker &&
			p.delims[i-1].token == startDelim.token-1 &&
			p.delims[startDelim.end+1].token == endDelim.token+1
		ch := string(startDelim.marker)
		openType, openTag, markup := "em_open", "em", ch
		closeType, closeTag := "em_close", "em"
		if isStrong {
			openType, openTag, markup = "strong_open", "strong", ch+ch
			closeType, closeTag = "strong_close", "strong"
		}
		openToken := p.nodes[startDelim.token]
		openToken.Type = openType
		openToken.Tag = openTag
		openToken.Nesting = 1
		openToken.Markup = markup
		openToken.Content = ""
		closeToken := p.nodes[endDelim.token]
		closeToken.Type = closeType
		closeToken.Tag = closeTag
		closeToken.Nesting = -1
		closeToken.Markup = markup
		closeToken.Content = ""
		if isStrong {
			p.nodes[p.delims[i-1].token].Content = ""
			p.nodes[p.delims[startDelim.end+1].token].Content = ""
			i--
		}
		i--
	}
	// Strikethrough post-processing.
	loneMarkers := make([]int, 0)
	for i := 0; i < len(p.delims); i++ {
		startDelim := &p.delims[i]
		if startDelim.marker != '~' || startDelim.end == -1 {
			continue
		}
		endDelim := &p.delims[startDelim.end]
		openToken := p.nodes[startDelim.token]
		openToken.Type = "s_open"
		openToken.Tag = "s"
		openToken.Nesting = 1
		openToken.Markup = "~~"
		openToken.Content = ""
		closeToken := p.nodes[endDelim.token]
		closeToken.Type = "s_close"
		closeToken.Tag = "s"
		closeToken.Nesting = -1
		closeToken.Markup = "~~"
		closeToken.Content = ""
		if endDelim.token-1 >= 0 {
			prev := p.nodes[endDelim.token-1]
			if prev.Type == markdownTokenText && prev.Content == "~" {
				loneMarkers = append(loneMarkers, endDelim.token-1)
			}
		}
	}
	for len(loneMarkers) > 0 {
		i := loneMarkers[len(loneMarkers)-1]
		loneMarkers = loneMarkers[:len(loneMarkers)-1]
		j := i + 1
		for j < len(p.nodes) && p.nodes[j].Type == "s_close" {
			j++
		}
		j--
		if i != j {
			p.nodes[i], p.nodes[j] = p.nodes[j], p.nodes[i]
		}
	}
}

// balanceDelimiters is a port of markdown-it's balance_pairs.processDelimiters.
func (p *mdInlineParser) balanceDelimiters() {
	delimiters := p.delims
	maxLen := len(delimiters)
	openersBottom := map[byte][6]int{}
	headerIdx := 0
	lastTokenIdx := -2
	jumps := make([]int, 0, maxLen)
	for closerIdx := 0; closerIdx < maxLen; closerIdx++ {
		closer := &delimiters[closerIdx]
		jumps = append(jumps, 0)
		if delimiters[headerIdx].marker != closer.marker || lastTokenIdx != closer.token-1 {
			headerIdx = closerIdx
		}
		lastTokenIdx = closer.token
		if !closer.close {
			continue
		}
		bounds, ok := openersBottom[closer.marker]
		if !ok {
			bounds = [6]int{-1, -1, -1, -1, -1, -1}
		}
		key := closer.length % 3
		if closer.open {
			key += 3
		}
		minOpenerIdx := bounds[key]
		openerIdx := headerIdx - jumps[headerIdx] - 1
		newMinOpenerIdx := openerIdx
		for openerIdx > minOpenerIdx {
			opener := &delimiters[openerIdx]
			if opener.marker != closer.marker {
				openerIdx -= jumps[openerIdx] + 1
				continue
			}
			if opener.open && opener.end < 0 {
				oddMatch := false
				if (opener.close || closer.open) &&
					(opener.length+closer.length)%3 == 0 &&
					(opener.length%3 != 0 || closer.length%3 != 0) {
					oddMatch = true
				}
				if !oddMatch {
					lastJump := 0
					if openerIdx > 0 && !delimiters[openerIdx-1].open {
						lastJump = jumps[openerIdx-1] + 1
					}
					jumps[closerIdx] = closerIdx - openerIdx + lastJump
					jumps[openerIdx] = lastJump
					closer.open = false
					opener.end = closerIdx
					opener.close = false
					newMinOpenerIdx = -1
					lastTokenIdx = -2
					break
				}
			}
			openerIdx -= jumps[openerIdx] + 1
		}
		if newMinOpenerIdx != -1 {
			bounds[key] = newMinOpenerIdx
			openersBottom[closer.marker] = bounds
		}
	}
}

// joinFragments merges adjacent text tokens and recalculates token levels
// (markdown-it fragments_join).
func (p *mdInlineParser) joinFragments() {
	level := 0
	last := 0
	curr := 0
	tokens := p.nodes
	maximum := len(tokens)
	for curr < maximum {
		if tokens[curr].Nesting < 0 {
			level--
		}
		tokens[curr].Level = level
		if tokens[curr].Nesting > 0 {
			level++
		}
		if tokens[curr].Type == markdownTokenText && curr+1 < maximum && tokens[curr+1].Type == markdownTokenText {
			var builder strings.Builder
			builder.WriteString(tokens[curr].Content)
			curr++
			for curr < maximum && tokens[curr].Type == markdownTokenText {
				builder.WriteString(tokens[curr].Content)
				curr++
			}
			merged := tokens[curr-1]
			merged.Content = builder.String()
			merged.Level = level
			tokens[last] = merged
			last++
			continue
		}
		if curr != last {
			tokens[last] = tokens[curr]
		}
		last++
		curr++
	}
	p.nodes = tokens[:last]
}

// ---------------------------------------------------------------------------
// Python string / path helpers
// ---------------------------------------------------------------------------

// markdownIsLineBreak reports whether r is a line boundary in Python's
// str.splitlines.
func markdownIsLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// markdownSplitLines is a port of Python's str.splitlines(keepends).
func markdownSplitLines(s string, keepEnds bool) []string {
	lines := make([]string, 0)
	start := 0
	index := 0
	for index < len(s) {
		r, size := utf8.DecodeRuneInString(s[index:])
		if markdownIsLineBreak(r) {
			end := index + size
			if r == '\r' && end < len(s) && s[end] == '\n' {
				end++
			}
			if keepEnds {
				lines = append(lines, s[start:end])
			} else {
				lines = append(lines, s[start:index])
			}
			index = end
			start = end
			continue
		}
		index += size
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// mdIsPyWhitespace reports whether r matches Python's re \s class.
func mdIsPyWhitespace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x1f, 0x85, 0xa0:
		return true
	}
	return unicode.IsSpace(r)
}

// mdCollapseWhitespace is a port of re.sub(r"\s+", " ", s).
func mdCollapseWhitespace(s string) string {
	var builder strings.Builder
	builder.Grow(len(s))
	inSpace := false
	for _, r := range s {
		if mdIsPyWhitespace(r) {
			if !inSpace {
				builder.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		builder.WriteRune(r)
		inSpace = false
	}
	return builder.String()
}

// mdCleanPath mimics the string form of Python's pathlib.Path for the current
// platform: redundant separators and "." components are removed, ".." is
// preserved, and an empty path becomes ".".
func mdCleanPath(p string) string {
	if p == "" {
		return "."
	}
	if os.PathSeparator == '\\' {
		p = strings.ReplaceAll(p, "/", "\\")
	}
	volume := filepath.VolumeName(p)
	rest := p[len(volume):]
	separator := string(os.PathSeparator)
	absolute := strings.HasPrefix(rest, separator)
	parts := make([]string, 0)
	for _, part := range strings.Split(rest, separator) {
		if part == "" || part == "." {
			continue
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		if volume != "" {
			if absolute {
				return volume + separator
			}
			return volume
		}
		if absolute {
			return separator
		}
		return "."
	}
	var builder strings.Builder
	builder.WriteString(volume)
	if absolute {
		builder.WriteString(separator)
	}
	builder.WriteString(strings.Join(parts, separator))
	return builder.String()
}

// mdPathParent mimics Python's Path.parent.
func mdPathParent(p string) string {
	clean := mdCleanPath(p)
	if clean == "." {
		return "."
	}
	separator := string(os.PathSeparator)
	volume := filepath.VolumeName(clean)
	rest := clean[len(volume):]
	if rest == separator {
		return clean
	}
	index := strings.LastIndex(rest, separator)
	if index < 0 {
		if volume != "" {
			return volume
		}
		return "."
	}
	prefix := rest[:index]
	if prefix == "" {
		if volume != "" {
			return volume + separator
		}
		return separator
	}
	return mdCleanPath(volume + prefix)
}

// mdPathIsAbsolute reports whether p is an absolute path (has a root or a
// drive).
func mdPathIsAbsolute(p string) bool {
	if filepath.IsAbs(p) {
		return true
	}
	if filepath.VolumeName(p) != "" {
		return true
	}
	return false
}

// mdPathJoin mimics Python's Path(base) / Path(other).
func mdPathJoin(base string, other string) string {
	separator := string(os.PathSeparator)
	cleanedOther := mdCleanPath(other)
	if cleanedOther == "." {
		return mdCleanPath(base)
	}
	volume := filepath.VolumeName(cleanedOther)
	if volume != "" {
		return cleanedOther
	}
	rest := cleanedOther
	if os.PathSeparator == '\\' {
		rest = strings.ReplaceAll(rest, "/", "\\")
	}
	if strings.HasPrefix(rest, separator) {
		if os.PathSeparator == '\\' {
			if baseVolume := filepath.VolumeName(base); baseVolume != "" {
				return mdCleanPath(baseVolume + rest)
			}
		}
		return rest
	}
	cleanedBase := mdCleanPath(base)
	if cleanedBase == "." {
		return cleanedOther
	}
	return mdCleanPath(cleanedBase + separator + cleanedOther)
}

// mdPathAbsolute mimics Python's Path.absolute(): relative paths are joined to
// the working directory without resolving "..".
func mdPathAbsolute(p string) string {
	clean := mdCleanPath(p)
	if mdPathIsAbsolute(clean) {
		return clean
	}
	separator := string(os.PathSeparator)
	if os.PathSeparator == '\\' && strings.HasPrefix(clean, separator) {
		cwd, err := os.Getwd()
		if err == nil {
			if volume := filepath.VolumeName(cwd); volume != "" {
				return mdCleanPath(volume + clean)
			}
		}
		return clean
	}
	if clean == "." {
		cwd, err := os.Getwd()
		if err != nil {
			return clean
		}
		return cwd
	}
	cwd, err := os.Getwd()
	if err != nil {
		return clean
	}
	return mdCleanPath(cwd + separator + clean)
}

// mdRJust right-justifies s in a field of the given width (Python's
// str.rjust).
func mdRJust(s string, width int) string {
	length := utf8.RuneCountInString(s)
	if length >= width {
		return s
	}
	return strings.Repeat(" ", width-length) + s
}

// ---------------------------------------------------------------------------
// MarkdownBlock
// ---------------------------------------------------------------------------

// markdownBlockIDCounter supplies unique suffixes for heading IDs (Python uses
// id(block)).
var markdownBlockIDCounter atomic.Int64

// markdownBlockConfig holds MarkdownBlock constructor options that are not
// WidgetOption/StaticOption values.
type markdownBlockConfig struct {
	sourceRange *[2]int
}

// MarkdownBlockOption configures a MarkdownBlock.
type MarkdownBlockOption func(*markdownBlockConfig)

// WithMarkdownSourceRange sets the source range of a MarkdownBlock (Python's
// source_range argument).
func WithMarkdownSourceRange(start, end int) MarkdownBlockOption {
	return func(config *markdownBlockConfig) {
		config.sourceRange = &[2]int{start, end}
	}
}

// markdownInitBlock initialises the embedded MarkdownBlock state for owner.
func markdownInitBlock(owner any, block *MarkdownBlock, markdown *Markdown, token *MarkdownToken, options []any) {
	config := markdownBlockConfig{}
	staticCfg := staticConfig{expand: true}
	widgetOptions := make([]WidgetOption, 0, len(options)+2)
	if token != nil {
		widgetOptions = append(widgetOptions,
			WithName(token.Type),
			WithClasses(fmt.Sprintf("level-%d", token.Level)),
		)
	}
	for _, option := range options {
		switch value := option.(type) {
		case MarkdownBlockOption:
			if value != nil {
				value(&config)
			}
		case StaticOption:
			if value != nil {
				value(&staticCfg)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		}
	}
	block.markdown = markdown
	block._content = NewContent("")
	block.token = token
	block.blocks = nil
	block.inlineToken = nil
	switch {
	case config.sourceRange != nil:
		block.SourceRange = *config.sourceRange
	case token != nil && token.Map != nil:
		block.SourceRange = *token.Map
	default:
		block.SourceRange = [2]int{}
	}
	initStaticWidget(owner, &block.Static, "", staticCfg, widgetOptions)
}

// MarkdownBlock is the base class for a Markdown element (Python's
// MarkdownBlock).
type MarkdownBlock struct {
	Static

	markdown    *Markdown
	_content    *Content
	token       *MarkdownToken
	blocks      []any
	inlineToken *MarkdownToken

	// SourceRange is the [start, end) line range in the document source
	// (Python's source_range).
	SourceRange [2]int
}

// Init initializes the embedded MarkdownBlock for a type that embeds it (Python's
// MarkdownBlock.__init__ hook for subclasses).
func (b *MarkdownBlock) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = b
	}
	markdownInitBlock(owner, b, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownBlock creates a MarkdownBlock.
func NewMarkdownBlock(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownBlock {
	block := &MarkdownBlock{}
	markdownInitBlock(block, block, markdown, token, options)
	return block
}

// DOMComponentClasses returns the component classes of MarkdownBlock (Python's
// COMPONENT_CLASSES).
func (b *MarkdownBlock) DOMComponentClasses() []string {
	return []string{"em", "strong", "s", "code_inline"}
}

// markdownBlockBase returns the embedded MarkdownBlock (used to map outer
// block widgets back to their base state).
func (b *MarkdownBlock) markdownBlockBase() *MarkdownBlock { return b }

// markdownBlockOf returns the embedded MarkdownBlock for a block widget (or
// nil if node is not a MarkdownBlock).
func markdownBlockOf(node any) *MarkdownBlock {
	if node == nil {
		return nil
	}
	if block, ok := node.(*MarkdownBlock); ok {
		return block
	}
	if provider, ok := node.(interface{ markdownBlockBase() *MarkdownBlock }); ok {
		return provider.markdownBlockBase()
	}
	return nil
}

// markdownBlockOwner returns the outer widget that owns a MarkdownBlock.
func markdownBlockOwner(block *MarkdownBlock) any {
	if block == nil {
		return nil
	}
	return block.outerSelf()
}

// Markdown returns the Markdown document that contains this block (Python's
// _markdown property).
func (b *MarkdownBlock) Markdown() *Markdown {
	if b == nil {
		return nil
	}
	return b.markdown
}

// Token returns the token from which this block was built.
func (b *MarkdownBlock) Token() *MarkdownToken { return b.token }

// InlineToken returns the inline token used to build the block's content.
func (b *MarkdownBlock) InlineToken() *MarkdownToken { return b.inlineToken }

// BlockContent returns the block's content (Python's _content).
func (b *MarkdownBlock) BlockContent() *Content { return b._content }

// OnCompose composes the block's children while holding the markdown mutation
// lock, serializing DOM/style changes across widget pumps.
func (b *MarkdownBlock) OnCompose(event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	resumeTimer := markdownPauseScreenUpdateTimer(b.Screen())
	markdownMutationLock.Lock()
	b.ComposeInternal()
	markdownMutationLock.Unlock()
	markdownFlushCallbacks(b)
	resumeTimer()
}

// SelectContainer returns the Markdown document ancestor (Python's
// select_container property).
func (b *MarkdownBlock) SelectContainer() any {
	if b == nil {
		return nil
	}
	node, err := b.QueryAncestor("Markdown")
	if err != nil {
		return nil
	}
	return node
}

// Source returns the source of this block (Python's source property).
func (b *MarkdownBlock) Source() string {
	markdown := b.Markdown()
	if markdown == nil {
		return ""
	}
	lines := markdownSplitLines(markdown.Source(), true)
	start := b.SourceRange[0]
	end := b.SourceRange[1]
	if start < 0 {
		start = 0
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start > end {
		return ""
	}
	return strings.Join(lines[start:end], "")
}

// CopyContext copies the context from another block (Python's _copy_context).
func (b *MarkdownBlock) CopyContext(block *MarkdownBlock) {
	if block != nil {
		b.token = block.token
	}
}

// Compose yields the block's children (Python's MarkdownBlock.compose).
func (b *MarkdownBlock) Compose() []any {
	blocks := b.blocks
	b.blocks = nil
	if blocks == nil {
		return nil
	}
	return blocks
}

// SetContent sets the block's content (Python's MarkdownBlock.set_content).
func (b *MarkdownBlock) SetContent(content *Content) {
	b._content = content
	_ = b.Update(content)
}

// UpdateFromBlock updates this block from another block, removing this block
// and mounting the replacement (Python's MarkdownBlock._update_from_block).
func (b *MarkdownBlock) UpdateFromBlock(block any) error {
	if b.IsMounted() {
		if outer := widgetOf(b.outerSelf()); outer != nil {
			markdownMutationLock.Lock()
			markdownPruneWidget(outer)
			markdownMutationLock.Unlock()
		}
	}
	markdown := b.Markdown()
	if markdown == nil {
		return nil
	}
	return markdownMountBlocks(markdown, []any{block})
}

// ActionLink is called when a link in the block is clicked (Python's
// action_link).
func (b *MarkdownBlock) ActionLink(href string) {
	markdown := b.Markdown()
	if markdown == nil {
		return
	}
	b.PostMessage(NewMarkdownLinkClicked(markdown, href))
}

// BuildFromToken builds the block's content from its inline token (Python's
// build_from_token).
func (b *MarkdownBlock) BuildFromToken(token *MarkdownToken) {
	b.inlineToken = token
	b.SetContent(b.TokenToContent(token))
}

// TokenToContent converts an inline token to Content (Python's
// _token_to_content).
func (b *MarkdownBlock) TokenToContent(token *MarkdownToken) *Content {
	if token == nil || token.Children == nil {
		return NewContent("")
	}
	tokens := make([]string, 0, len(token.Children))
	spans := make([]Span, 0)
	type styleEntry struct {
		style StyleOrString
		pos   int
	}
	styleStack := make([]styleEntry, 0, 4)
	position := 0
	addContent := func(text string) {
		tokens = append(tokens, text)
		position += utf8.RuneCountInString(text)
	}
	addStyle := func(style StyleOrString) {
		styleStack = append(styleStack, styleEntry{style: style, pos: position})
	}
	closeTag := func() {
		if len(styleStack) == 0 {
			return
		}
		entry := styleStack[len(styleStack)-1]
		styleStack = styleStack[:len(styleStack)-1]
		spans = append(spans, Span{Start: entry.pos, End: position, Style: entry.style})
	}
	for _, child := range token.Children {
		childType := child.Type
		switch {
		case childType == markdownTokenText:
			addContent(mdCollapseWhitespace(child.Content))
		case childType == "hardbreak":
			addContent("\n")
		case childType == "softbreak":
			addContent(" ")
		case childType == "code_inline":
			addStyle(".code_inline")
			addContent(child.Content)
			closeTag()
		case childType == "em_open":
			addStyle(".em")
		case childType == "strong_open":
			addStyle(".strong")
		case childType == "s_open":
			addStyle(".s")
		case childType == markdownTokenLinkOpen:
			href := child.AttrString("href")
			addStyle(StyleFromMeta(map[string]any{"@click": "link(" + pyRepr(href) + ")"}))
		case childType == "image":
			href := child.AttrString("src")
			alt := child.AttrString("alt")
			addStyle(StyleFromMeta(map[string]any{"@click": "link(" + pyRepr(href) + ")"}))
			addContent("🖼  ")
			if alt != "" {
				addContent("(" + alt + ")")
			}
			for _, grandchild := range child.Children {
				addContent(grandchild.Content)
			}
			closeTag()
		case strings.HasSuffix(childType, "_close"):
			closeTag()
		}
	}
	return NewContent(strings.Join(tokens, ""), WithContentSpans(spans...))
}

// ---------------------------------------------------------------------------
// MarkdownBlock subclasses
// ---------------------------------------------------------------------------

const markdownBlockDefaultCSS = `
    MarkdownBlock {
        width: 1fr;
        height: auto;
    }
    `

const markdownHeaderDefaultCSS = `
    MarkdownHeader {
        color: $text;
        margin: 2 0 1 0;

    }
    `

const markdownH1DefaultCSS = `
    MarkdownH1 {
        content-align: center middle;
        color: $markdown-h1-color;
        background: $markdown-h1-background;
        text-style: $markdown-h1-text-style;
    }
    `

const markdownH2DefaultCSS = `
    MarkdownH2 {
        color: $markdown-h2-color;
        background: $markdown-h2-background;
        text-style: $markdown-h2-text-style;
    }
    `

const markdownH3DefaultCSS = `
    MarkdownH3 {
        color: $markdown-h3-color;
        background: $markdown-h3-background;
        text-style: $markdown-h3-text-style;
        margin: 1 0;
        width: auto;
    }
    `

const markdownH4DefaultCSS = `
    MarkdownH4 {
        color: $markdown-h4-color;
        background: $markdown-h4-background;
        text-style: $markdown-h4-text-style;
        margin: 1 0;
    }
    `

const markdownH5DefaultCSS = `
    MarkdownH5 {
        color: $markdown-h5-color;
        background: $markdown-h5-background;
        text-style: $markdown-h5-text-style;
        margin: 1 0;
    }
    `

const markdownH6DefaultCSS = `
    MarkdownH6 {
        color: $markdown-h6-color;
        background: $markdown-h6-background;
        text-style: $markdown-h6-text-style;
        margin: 1 0;
    }
    `

const markdownHorizontalRuleDefaultCSS = `
    MarkdownHorizontalRule {
        border-bottom: solid $secondary;
        height: 1;
        padding-top: 1;
        margin-bottom: 1;
    }
    `

const markdownParagraphDefaultCSS = `
    Markdown > MarkdownParagraph {
         margin: 0 0 1 0;
    }
    `

const markdownBlockQuoteDefaultCSS = `
    MarkdownBlockQuote {
        background: $boost;
        border-left: outer $text-primary 50%;
        margin: 1 0;
        padding: 0 1;
    }
    MarkdownBlockQuote:light {
        border-left: outer $text-secondary;
    }
    MarkdownBlockQuote > BlockQuote {
        margin-left: 2;
        margin-top: 1;
    }
    `

const markdownListDefaultCSS = `

    MarkdownList {
        width: 1fr;
    }

    MarkdownList MarkdownList {
        margin: 0;
        padding-top: 0;
    }
    `

const markdownBulletListDefaultCSS = `
    MarkdownBulletList {
        margin: 0 0 1 0;
        padding: 0 0;
    }

    MarkdownBulletList Horizontal {
        height: auto;
        width: 1fr;
    }

    MarkdownBulletList Vertical {
        height: auto;
        width: 1fr;
    }
    `

const markdownOrderedListDefaultCSS = `
    MarkdownOrderedList {
        margin: 0 0 1 0;
        padding: 0 0;
    }

    MarkdownOrderedList Horizontal {
        height: auto;
        width: 1fr;
    }

    MarkdownOrderedList Vertical {
        height: auto;
        width: 1fr;
    }
    `

const markdownTableContentDefaultCSS = `
    MarkdownTableContent {
        width: 1fr;
        height: auto;
        layout: grid;
        grid-columns: auto;
        grid-rows: auto;
        grid-gutter: 1 1;

        & > .cell {
            margin: 0 0;
            height: auto;
            padding: 0 1;
            text-overflow: ellipsis;
        }
        & > .header {
            height: auto;
            margin: 0 0;
            padding: 0 1;
            color: $primary;
            text-overflow: ellipsis;
            content-align: left bottom;
        }
        keyline: thin $foreground 20%;
    }
    MarkdownTableContent > .markdown-table--header {
        text-style: bold;
    }
    `

const markdownTableDefaultCSS = `
    MarkdownTable {
        width: 1fr;
        margin-bottom: 1;
        &:light {
            background: white 30%;
        }
    }
    `

const markdownBulletDefaultCSS = `
    MarkdownBullet {
        width: auto;
        color: $text-primary;
        &:light {
            color: $text-secondary;
        }
    }
    `

const markdownListItemDefaultCSS = `
    MarkdownListItem {
        layout: horizontal;
        margin-right: 1;
        height: auto;
    }

    MarkdownListItem > Vertical {
        width: 1fr;
        height: auto;
    }
    `

const markdownFenceDefaultCSS = `
    MarkdownFence {
        padding: 0;
        margin: 1 0;
        overflow: scroll hidden;
        scrollbar-size-horizontal: 0;
        scrollbar-size-vertical: 0;
        width: 1fr;
        height: auto;
        color: rgb(210,210,210);
        background: black 10%;
        &:light {
            background: white 30%;
        }
        & > Label {
            padding: 1 2;
        }
    }
    MarkdownFence:ansi {
        background: transparent;

        margin: 0;
        & > Label {
            padding: 1 0;
        }
        
    }
    `

// MarkdownHeader is the base class for a Markdown header.
type MarkdownHeader struct {
	MarkdownBlock
}

// Level returns the header level (Python's LEVEL class variable).
func (h *MarkdownHeader) Level() int { return 0 }

// Init initializes the embedded MarkdownHeader for a type that embeds it (Python's
// MarkdownHeader.__init__ hook for subclasses).
func (h *MarkdownHeader) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownHeader creates a MarkdownHeader.
func NewMarkdownHeader(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownHeader {
	header := &MarkdownHeader{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownH1 is an H1 Markdown header.
type MarkdownH1 struct {
	MarkdownHeader
}

// Level returns the header level (1).
func (h *MarkdownH1) Level() int { return 1 }

// Init initializes the embedded MarkdownH1 for a type that embeds it (Python's
// MarkdownH1.__init__ hook for subclasses).
func (h *MarkdownH1) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownH1 creates a MarkdownH1.
func NewMarkdownH1(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownH1 {
	header := &MarkdownH1{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownH2 is an H2 Markdown header.
type MarkdownH2 struct {
	MarkdownHeader
}

// Level returns the header level (2).
func (h *MarkdownH2) Level() int { return 2 }

// Init initializes the embedded MarkdownH2 for a type that embeds it (Python's
// MarkdownH2.__init__ hook for subclasses).
func (h *MarkdownH2) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownH2 creates a MarkdownH2.
func NewMarkdownH2(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownH2 {
	header := &MarkdownH2{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownH3 is an H3 Markdown header.
type MarkdownH3 struct {
	MarkdownHeader
}

// Level returns the header level (3).
func (h *MarkdownH3) Level() int { return 3 }

// Init initializes the embedded MarkdownH3 for a type that embeds it (Python's
// MarkdownH3.__init__ hook for subclasses).
func (h *MarkdownH3) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownH3 creates a MarkdownH3.
func NewMarkdownH3(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownH3 {
	header := &MarkdownH3{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownH4 is an H4 Markdown header.
type MarkdownH4 struct {
	MarkdownHeader
}

// Level returns the header level (4).
func (h *MarkdownH4) Level() int { return 4 }

// Init initializes the embedded MarkdownH4 for a type that embeds it (Python's
// MarkdownH4.__init__ hook for subclasses).
func (h *MarkdownH4) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownH4 creates a MarkdownH4.
func NewMarkdownH4(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownH4 {
	header := &MarkdownH4{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownH5 is an H5 Markdown header.
type MarkdownH5 struct {
	MarkdownHeader
}

// Level returns the header level (5).
func (h *MarkdownH5) Level() int { return 5 }

// Init initializes the embedded MarkdownH5 for a type that embeds it (Python's
// MarkdownH5.__init__ hook for subclasses).
func (h *MarkdownH5) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownH5 creates a MarkdownH5.
func NewMarkdownH5(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownH5 {
	header := &MarkdownH5{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownH6 is an H6 Markdown header.
type MarkdownH6 struct {
	MarkdownHeader
}

// Level returns the header level (6).
func (h *MarkdownH6) Level() int { return 6 }

// Init initializes the embedded MarkdownH6 for a type that embeds it (Python's
// MarkdownH6.__init__ hook for subclasses).
func (h *MarkdownH6) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownH6 creates a MarkdownH6.
func NewMarkdownH6(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownH6 {
	header := &MarkdownH6{}
	markdownInitBlock(header, &header.MarkdownBlock, markdown, token, options)
	return header
}

// MarkdownHorizontalRule is a horizontal rule block.
type MarkdownHorizontalRule struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownHorizontalRule for a type that embeds it (Python's
// MarkdownHorizontalRule.__init__ hook for subclasses).
func (r *MarkdownHorizontalRule) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	markdownInitBlock(owner, &r.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownHorizontalRule creates a MarkdownHorizontalRule.
func NewMarkdownHorizontalRule(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownHorizontalRule {
	rule := &MarkdownHorizontalRule{}
	markdownInitBlock(rule, &rule.MarkdownBlock, markdown, token, options)
	return rule
}

// MarkdownParagraph is a paragraph Markdown block.
type MarkdownParagraph struct {
	MarkdownBlock
}

// DOMScopedCSS returns SCOPED_CSS=False for MarkdownParagraph.
func (p *MarkdownParagraph) DOMScopedCSS() bool { return false }

// Init initializes the embedded MarkdownParagraph for a type that embeds it (Python's
// MarkdownParagraph.__init__ hook for subclasses).
func (p *MarkdownParagraph) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = p
	}
	markdownInitBlock(owner, &p.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownParagraph creates a MarkdownParagraph.
func NewMarkdownParagraph(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownParagraph {
	paragraph := &MarkdownParagraph{}
	markdownInitBlock(paragraph, &paragraph.MarkdownBlock, markdown, token, options)
	return paragraph
}

// UpdateFromBlock updates a paragraph in place when the new block is also a
// paragraph (Python's MarkdownParagraph._update_from_block).
func (p *MarkdownParagraph) UpdateFromBlock(block any) error {
	if other := markdownBlockOf(block); other != nil {
		if _, ok := markdownBlockOwner(other).(*MarkdownParagraph); ok {
			markdownMutationLock.Lock()
			p.SetContent(other._content)
			p.CopyContext(other)
			markdownMutationLock.Unlock()
			return nil
		}
	}
	return p.MarkdownBlock.UpdateFromBlock(block)
}

// MarkdownBlockQuote is a block quote Markdown block.
type MarkdownBlockQuote struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownBlockQuote for a type that embeds it (Python's
// MarkdownBlockQuote.__init__ hook for subclasses).
func (q *MarkdownBlockQuote) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = q
	}
	markdownInitBlock(owner, &q.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownBlockQuote creates a MarkdownBlockQuote.
func NewMarkdownBlockQuote(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownBlockQuote {
	quote := &MarkdownBlockQuote{}
	markdownInitBlock(quote, &quote.MarkdownBlock, markdown, token, options)
	return quote
}

// MarkdownList is the base class for Markdown lists.
type MarkdownList struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownList for a type that embeds it (Python's
// MarkdownList.__init__ hook for subclasses).
func (l *MarkdownList) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	markdownInitBlock(owner, &l.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownList creates a MarkdownList.
func NewMarkdownList(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownList {
	list := &MarkdownList{}
	markdownInitBlock(list, &list.MarkdownBlock, markdown, token, options)
	return list
}

// MarkdownBulletList is a bullet list Markdown block.
type MarkdownBulletList struct {
	MarkdownList
}

// Init initializes the embedded MarkdownBulletList for a type that embeds it (Python's
// MarkdownBulletList.__init__ hook for subclasses).
func (l *MarkdownBulletList) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	markdownInitBlock(owner, &l.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownBulletList creates a MarkdownBulletList.
func NewMarkdownBulletList(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownBulletList {
	list := &MarkdownBulletList{}
	markdownInitBlock(list, &list.MarkdownBlock, markdown, token, options)
	return list
}

// Compose composes each list item as a Horizontal containing a MarkdownBullet
// and a Vertical of the item's blocks (Python's MarkdownBulletList.compose).
func (l *MarkdownBulletList) Compose() []any {
	widgets := make([]any, 0, len(l.blocks))
	for _, block := range l.blocks {
		if block == nil || !domNodeOf(block).HasCSSTypeName("MarkdownListItem") {
			continue
		}
		bullet := NewMarkdownBullet()
		if provider, ok := block.(interface{ BulletValue() string }); ok {
			_ = bullet.SetSymbol(provider.BulletValue())
		}
		itemBlock := markdownBlockOf(block)
		var children []any
		if itemBlock != nil {
			children = itemBlock.blocks
		}
		widgets = append(widgets, NewHorizontal(WithChildren(
			bullet,
			NewVertical(WithChildren(children...)),
		)))
	}
	l.blocks = nil
	return widgets
}

// MarkdownOrderedList is an ordered list Markdown block.
type MarkdownOrderedList struct {
	MarkdownList
}

// Init initializes the embedded MarkdownOrderedList for a type that embeds it (Python's
// MarkdownOrderedList.__init__ hook for subclasses).
func (l *MarkdownOrderedList) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	markdownInitBlock(owner, &l.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownOrderedList creates a MarkdownOrderedList.
func NewMarkdownOrderedList(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownOrderedList {
	list := &MarkdownOrderedList{}
	markdownInitBlock(list, &list.MarkdownBlock, markdown, token, options)
	return list
}

// Compose composes each ordered list item (Python's
// MarkdownOrderedList.compose).
func (l *MarkdownOrderedList) Compose() []any {
	const suffix = ". "
	start := 1
	if len(l.blocks) > 0 && domNodeOf(l.blocks[0]).HasCSSTypeName("MarkdownOrderedListItem") {
		if provider, ok := l.blocks[0].(interface{ BulletValue() string }); ok {
			if number, err := strconv.Atoi(provider.BulletValue()); err == nil {
				start = number
			}
		}
	}
	symbolSize := 0
	for index, block := range l.blocks {
		if block == nil || !domNodeOf(block).HasCSSTypeName("MarkdownListItem") {
			continue
		}
		length := utf8.RuneCountInString(fmt.Sprintf("%d%s", start+index, suffix))
		if length > symbolSize {
			symbolSize = length
		}
	}
	widgets := make([]any, 0, len(l.blocks))
	for index, block := range l.blocks {
		if block == nil || !domNodeOf(block).HasCSSTypeName("MarkdownListItem") {
			continue
		}
		bullet := NewMarkdownBullet()
		symbol := fmt.Sprintf("%d%s", start+index, suffix)
		_ = bullet.SetSymbol(mdRJust(symbol, symbolSize+1))
		itemBlock := markdownBlockOf(block)
		var children []any
		if itemBlock != nil {
			children = itemBlock.blocks
		}
		widgets = append(widgets, NewHorizontal(WithChildren(
			bullet,
			NewVertical(WithChildren(children...)),
		)))
	}
	l.blocks = nil
	return widgets
}

// MarkdownTableCellContents is a Static used for table cells that responds to
// links (Python's MarkdownTableCellContents).
type MarkdownTableCellContents struct {
	Static
}

// Init initializes the embedded MarkdownTableCellContents for a type that
// embeds it (Python's MarkdownTableCellContents.__init__ hook for subclasses).
func (c *MarkdownTableCellContents) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	initStaticWidget(owner, &c.Static, "", staticConfig{}, options)
}

// NewMarkdownTableCellContents creates a MarkdownTableCellContents.
func NewMarkdownTableCellContents(content any, options ...any) *MarkdownTableCellContents {
	config, widgetOptions := applyStaticOptions(options)
	cell := &MarkdownTableCellContents{}
	initStaticWidget(cell, &cell.Static, content, config, widgetOptions)
	return cell
}

// ActionLink passes a link action on to the Markdown document (Python's
// MarkdownTableCellContents.action_link).
func (c *MarkdownTableCellContents) ActionLink(href string) {
	node, err := c.QueryAncestor("Markdown")
	if err != nil {
		return
	}
	if markdown, ok := node.(*Markdown); ok && markdown != nil {
		c.PostMessage(NewMarkdownLinkClicked(markdown, href))
	}
}

// MarkdownTableContent renders a Markdown table (Python's
// MarkdownTableContent).
type MarkdownTableContent struct {
	Widget

	headers []*Content
	rows    [][]*Content
	lastRow int
}

// Init initializes the embedded MarkdownTableContent for a type that embeds it
// (Python's MarkdownTableContent.__init__ hook for subclasses).
func (mc *MarkdownTableContent) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = mc
	}
	mc.Widget.Init(owner, options...)
	_ = mc.SetShrink(true)
	mc.lastRow = 0
}

// NewMarkdownTableContent creates a MarkdownTableContent.
func NewMarkdownTableContent(headers []*Content, rows [][]*Content) *MarkdownTableContent {
	content := &MarkdownTableContent{
		headers: append([]*Content(nil), headers...),
		rows:    append([][]*Content(nil), rows...),
	}
	content.Widget.Init(content)
	_ = content.SetShrink(true)
	content.lastRow = 0
	return content
}

// DOMComponentClasses returns the component classes of MarkdownTableContent
// (Python's COMPONENT_CLASSES).
func (mc *MarkdownTableContent) DOMComponentClasses() []string {
	return []string{"markdown-table--header", "markdown-table--lines"}
}

// Headers returns the table headers.
func (mc *MarkdownTableContent) Headers() []*Content { return mc.headers }

// Rows returns the table rows.
func (mc *MarkdownTableContent) Rows() [][]*Content { return mc.rows }

// LastRow returns the index of the last row mounted.
func (mc *MarkdownTableContent) LastRow() int { return mc.lastRow }

// PreLayout configures the grid layout (Python's
// MarkdownTableContent.pre_layout).
func (mc *MarkdownTableContent) PreLayout(layout Layout) {
	grid, ok := layout.(*GridLayout)
	if !ok {
		return
	}
	grid.AutoMinimum = true
	expand := true
	if node, err := mc.QueryAncestor("MarkdownTable"); err == nil {
		if widget := widgetOf(node); widget != nil && widget.Styles() != nil {
			expand = !widget.Styles().IsAutoWidth()
		}
	}
	grid.Expand = expand
	grid.Shrink = true
	grid.StretchHeight = true
}

// Compose composes the table cells (Python's MarkdownTableContent.compose).
func (mc *MarkdownTableContent) Compose() []any {
	widgets := make([]any, 0, len(mc.headers)+len(mc.rows))
	for _, header := range mc.headers {
		cell := NewMarkdownTableCellContents(header, WithClasses("header"))
		cell.SetTooltip(header)
		widgets = append(widgets, cell)
	}
	for rowIndex, row := range mc.rows {
		index := rowIndex + 1
		for cellIndex, cell := range row {
			cellWidget := NewMarkdownTableCellContents(
				cell,
				WithClasses(fmt.Sprintf("row%d cell", index)),
				WithName(fmt.Sprintf("cell%d.%d", index, cellIndex+1)),
			)
			cellWidget.SetTooltip(cell.Plain())
			widgets = append(widgets, cellWidget)
		}
		mc.lastRow = index
	}
	return widgets
}

// UpdateContent updates the existing cells with new headers and rows (Python's
// MarkdownTableContent._update_content).
func (mc *MarkdownTableContent) UpdateContent(headers []*Content, rows [][]*Content) {
	markdownMutationLock.Lock()
	defer markdownMutationLock.Unlock()
	mc.headers = headers
	mc.rows = rows
	cells := make([]*Content, 0, len(headers))
	cells = append(cells, headers...)
	for _, row := range rows {
		cells = append(cells, row...)
	}
	query, err := mc.Query("MarkdownTableCellContents")
	if err != nil {
		return
	}
	for index, node := range query.Nodes() {
		if index >= len(cells) {
			break
		}
		if cell, ok := node.(*MarkdownTableCellContents); ok {
			_ = cell.Update(cells[index], false)
		}
	}
}

// UpdateRows appends new rows, replacing the last existing row (Python's
// MarkdownTableContent._update_rows).
func (mc *MarkdownTableContent) UpdateRows(updatedRows [][]*Content) error {
	markdownMutationLock.Lock()
	defer markdownMutationLock.Unlock()
	if styles := mc.Styles(); styles != nil {
		_ = styles.SetGridSizeColumns(len(mc.headers))
	}
	if query, err := mc.QueryChildren(fmt.Sprintf(".cell.row%d", mc.lastRow)); err == nil {
		if nodes := query.Nodes(); len(nodes) > 0 {
			if app := mc.App(); app != nil {
				markdownPruneNodes(app, nodes, mc)
			}
		}
	}
	newCells := make([]any, 0, len(updatedRows))
	lastRow := mc.lastRow
	for rowIndex, row := range updatedRows {
		index := lastRow + rowIndex
		for _, cell := range row {
			cellWidget := NewStatic(cell, WithClasses(fmt.Sprintf("row%d cell", index)))
			cellWidget.SetTooltip(cell)
			newCells = append(newCells, cellWidget)
		}
		lastRow = index
	}
	if len(updatedRows) > 0 {
		mc.lastRow = lastRow
	}
	if len(newCells) == 0 {
		return nil
	}
	if _, err := mc.MountAll(newCells); err != nil {
		return err
	}
	markdownWaitMounted(newCells)
	resumeTimer := markdownPauseScreenUpdateTimer(mc.Screen())
	markdownFlushCallbacks(mc)
	mc.Refresh(WithDOMRefreshLayout(true))
	resumeTimer()
	return nil
}

// OnCompose composes the table cells while holding the markdown mutation lock.
func (mc *MarkdownTableContent) OnCompose(event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	resumeTimer := markdownPauseScreenUpdateTimer(mc.Screen())
	markdownMutationLock.Lock()
	mc.ComposeInternal()
	markdownMutationLock.Unlock()
	markdownFlushCallbacks(mc)
	resumeTimer()
}

// OnMount sets the number of grid columns (Python's
// MarkdownTableContent.on_mount).
func (mc *MarkdownTableContent) OnMount(_ *Mount) {
	if styles := mc.Styles(); styles != nil {
		_ = styles.SetGridSizeColumns(len(mc.headers))
	}
}

// ActionLink passes a link action on to the parent MarkdownTable (Python's
// MarkdownTableContent.action_link).
func (mc *MarkdownTableContent) ActionLink(href string) {
	if table, ok := mc.ParentNode().(*MarkdownTable); ok && table != nil {
		table.ActionLink(href)
	}
}

// MarkdownTable is a table markdown block (Python's MarkdownTable).
type MarkdownTable struct {
	MarkdownBlock

	headers []*Content
	rows    [][]*Content
}

// Init initializes the embedded MarkdownTable for a type that embeds it (Python's
// MarkdownTable.__init__ hook for subclasses).
func (t *MarkdownTable) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	markdownInitBlock(owner, &t.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownTable creates a MarkdownTable.
func NewMarkdownTable(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownTable {
	table := &MarkdownTable{}
	markdownInitBlock(table, &table.MarkdownBlock, markdown, token, options)
	table.headers = nil
	table.rows = nil
	return table
}

// Headers returns the table headers collected by Compose.
func (t *MarkdownTable) Headers() []*Content { return t.headers }

// Rows returns the table rows collected by Compose.
func (t *MarkdownTable) Rows() [][]*Content { return t.rows }

// Compose composes the table content (Python's MarkdownTable.compose).
func (t *MarkdownTable) Compose() []any {
	headers, rows := t.getHeadersAndRows()
	t.headers = headers
	t.rows = rows
	return []any{NewMarkdownTableContent(headers, rows)}
}

// getHeadersAndRows collects headers and rows from the table blocks (Python's
// MarkdownTable._get_headers_and_rows).
func (t *MarkdownTable) getHeadersAndRows() ([]*Content, [][]*Content) {
	headers := make([]*Content, 0)
	rows := make([][]*Content, 0)
	var flatten func(block *MarkdownBlock, out *[]*MarkdownBlock)
	flatten = func(block *MarkdownBlock, out *[]*MarkdownBlock) {
		if block == nil {
			return
		}
		for _, child := range block.blocks {
			childBlock := markdownBlockOf(child)
			if childBlock == nil {
				continue
			}
			if len(childBlock.blocks) > 0 {
				flatten(childBlock, out)
			}
			*out = append(*out, childBlock)
		}
	}
	blocks := make([]*MarkdownBlock, 0)
	flatten(&t.MarkdownBlock, &blocks)
	for _, block := range blocks {
		owner := markdownBlockOwner(block)
		dn := domNodeOf(owner)
		if dn == nil {
			continue
		}
		switch {
		case dn.HasCSSTypeName("MarkdownTH"):
			headers = append(headers, block._content)
		case dn.HasCSSTypeName("MarkdownTR"):
			rows = append(rows, []*Content{})
		case dn.HasCSSTypeName("MarkdownTD"):
			if len(rows) > 0 {
				rows[len(rows)-1] = append(rows[len(rows)-1], block._content)
			}
		}
	}
	if len(rows) > 0 && len(rows[len(rows)-1]) == 0 {
		rows = rows[:len(rows)-1]
	}
	return headers, rows
}

// mdSliceRowsFrom implements Python's rows[start:] slicing (including negative
// start).
func mdSliceRowsFrom(rows [][]*Content, start int) [][]*Content {
	if start < 0 {
		start += len(rows)
		if start < 0 {
			start = 0
		}
	}
	if start >= len(rows) {
		return nil
	}
	return rows[start:]
}

// UpdateFromBlock updates the table's rows when the new block is also a table
// (Python's MarkdownTable._update_from_block).
func (t *MarkdownTable) UpdateFromBlock(block any) error {
	if other, ok := markdownBlockOwner(markdownBlockOf(block)).(*MarkdownTable); ok {
		if node, err := t.QueryOne("MarkdownTableContent"); err == nil {
			if tableContent, ok := node.(*MarkdownTableContent); ok {
				if len(tableContent.rows) > 0 {
					markdownMutationLock.Lock()
					currentRows := t.rows
					_, newRows := other.getHeadersAndRows()
					updatedRows := mdSliceRowsFrom(newRows, len(currentRows)-1)
					t.rows = newRows
					err := tableContent.UpdateRows(updatedRows)
					markdownMutationLock.Unlock()
					return err
				}
			}
		}
	}
	return t.MarkdownBlock.UpdateFromBlock(block)
}

// MarkdownTBody is a table body Markdown block.
type MarkdownTBody struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownTBody for a type that embeds it (Python's
// MarkdownTBody.__init__ hook for subclasses).
func (b *MarkdownTBody) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = b
	}
	markdownInitBlock(owner, &b.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownTBody creates a MarkdownTBody.
func NewMarkdownTBody(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownTBody {
	body := &MarkdownTBody{}
	markdownInitBlock(body, &body.MarkdownBlock, markdown, token, options)
	return body
}

// MarkdownTHead is a table head Markdown block.
type MarkdownTHead struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownTHead for a type that embeds it (Python's
// MarkdownTHead.__init__ hook for subclasses).
func (h *MarkdownTHead) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	markdownInitBlock(owner, &h.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownTHead creates a MarkdownTHead.
func NewMarkdownTHead(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownTHead {
	head := &MarkdownTHead{}
	markdownInitBlock(head, &head.MarkdownBlock, markdown, token, options)
	return head
}

// MarkdownTR is a table row Markdown block.
type MarkdownTR struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownTR for a type that embeds it (Python's
// MarkdownTR.__init__ hook for subclasses).
func (r *MarkdownTR) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	markdownInitBlock(owner, &r.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownTR creates a MarkdownTR.
func NewMarkdownTR(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownTR {
	row := &MarkdownTR{}
	markdownInitBlock(row, &row.MarkdownBlock, markdown, token, options)
	return row
}

// MarkdownTH is a table header Markdown block.
type MarkdownTH struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownTH for a type that embeds it (Python's
// MarkdownTH.__init__ hook for subclasses).
func (c *MarkdownTH) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	markdownInitBlock(owner, &c.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownTH creates a MarkdownTH.
func NewMarkdownTH(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownTH {
	cell := &MarkdownTH{}
	markdownInitBlock(cell, &cell.MarkdownBlock, markdown, token, options)
	return cell
}

// MarkdownTD is a table data Markdown block.
type MarkdownTD struct {
	MarkdownBlock
}

// Init initializes the embedded MarkdownTD for a type that embeds it (Python's
// MarkdownTD.__init__ hook for subclasses).
func (c *MarkdownTD) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	markdownInitBlock(owner, &c.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownTD creates a MarkdownTD.
func NewMarkdownTD(markdown *Markdown, token *MarkdownToken, options ...any) *MarkdownTD {
	cell := &MarkdownTD{}
	markdownInitBlock(cell, &cell.MarkdownBlock, markdown, token, options)
	return cell
}

// MarkdownBullet is a bullet widget (Python's MarkdownBullet).
type MarkdownBullet struct {
	Widget

	symbolReactive *txreactive.Reactive[string]
}

// Init initializes the embedded MarkdownBullet for a type that embeds it
// (Python's MarkdownBullet.__init__ hook for subclasses).
func (b *MarkdownBullet) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = b
	}
	b.Widget.Init(owner, options...)
	host := widgetReactiveHost(owner, &b.Widget)
	b.symbolReactive = txreactive.NewReactive("\u25cf")
	_ = b.symbolReactive.Bind(host, "symbol")
}

// NewMarkdownBullet creates a MarkdownBullet.
func NewMarkdownBullet() *MarkdownBullet {
	bullet := &MarkdownBullet{}
	bullet.Widget.Init(bullet)
	bullet.symbolReactive = txreactive.NewReactive("\u25cf")
	_ = bullet.symbolReactive.Bind(bullet, "symbol")
	return bullet
}

// Symbol returns the bullet symbol (Python's symbol reactive).
func (b *MarkdownBullet) Symbol() string {
	if b == nil || b.symbolReactive == nil {
		return "\u25cf"
	}
	return b.symbolReactive.Get()
}

// SetSymbol sets the bullet symbol.
func (b *MarkdownBullet) SetSymbol(symbol string) error {
	return b.symbolReactive.Set(symbol)
}

// SymbolReactive returns the bound symbol reactive.
func (b *MarkdownBullet) SymbolReactive() *txreactive.Reactive[string] { return b.symbolReactive }

// GetSelection returns the bullet symbol as the selectable text (Python's
// MarkdownBullet.get_selection).
func (b *MarkdownBullet) GetSelection(_ txselection.Selection) (string, string, bool) {
	return b.Symbol(), " ", true
}

// Render renders the bullet symbol (Python's MarkdownBullet.render).
func (b *MarkdownBullet) Render() any {
	return NewContent(b.Symbol())
}

// MarkdownListItem is a list item Markdown block.
type MarkdownListItem struct {
	MarkdownBlock

	// Bullet is the bullet string for this item (Python's bullet attribute).
	Bullet string
}

// BulletValue returns the bullet string (used by list composition).
func (i *MarkdownListItem) BulletValue() string { return i.Bullet }

// Init initializes the embedded MarkdownListItem for a type that embeds it
// (Python's MarkdownListItem.__init__ hook for subclasses).
func (i *MarkdownListItem) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = i
	}
	i.Bullet = ""
	markdownInitBlock(owner, &i.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownListItem creates a MarkdownListItem.
func NewMarkdownListItem(markdown *Markdown, token *MarkdownToken, bullet string, options ...any) *MarkdownListItem {
	item := &MarkdownListItem{Bullet: bullet}
	markdownInitBlock(item, &item.MarkdownBlock, markdown, token, options)
	return item
}

// MarkdownOrderedListItem is an ordered list item Markdown block.
type MarkdownOrderedListItem struct {
	MarkdownListItem
}

// Init initializes the embedded MarkdownOrderedListItem for a type that embeds it
// (Python's MarkdownOrderedListItem.__init__ hook for subclasses).
func (x *MarkdownOrderedListItem) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = x
	}
	x.Bullet = ""
	markdownInitBlock(owner, &x.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownOrderedListItem creates a MarkdownOrderedListItem.
func NewMarkdownOrderedListItem(markdown *Markdown, token *MarkdownToken, bullet string, options ...any) *MarkdownOrderedListItem {
	item := &MarkdownOrderedListItem{}
	item.Bullet = bullet
	markdownInitBlock(item, &item.MarkdownBlock, markdown, token, options)
	return item
}

// MarkdownUnorderedListItem is an unordered list item Markdown block.
type MarkdownUnorderedListItem struct {
	MarkdownListItem
}

// Init initializes the embedded MarkdownUnorderedListItem for a type that embeds it
// (Python's MarkdownUnorderedListItem.__init__ hook for subclasses).
func (x *MarkdownUnorderedListItem) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = x
	}
	x.Bullet = ""
	markdownInitBlock(owner, &x.MarkdownBlock, nil, nil, widgetOptionsAny(options))
}

// NewMarkdownUnorderedListItem creates a MarkdownUnorderedListItem.
func NewMarkdownUnorderedListItem(markdown *Markdown, token *MarkdownToken, bullet string, options ...any) *MarkdownUnorderedListItem {
	item := &MarkdownUnorderedListItem{}
	item.Bullet = bullet
	markdownInitBlock(item, &item.MarkdownBlock, markdown, token, options)
	return item
}

// MarkdownFence is a fence Markdown block (Python's MarkdownFence).
type MarkdownFence struct {
	MarkdownBlock

	// Code is the code in the fence.
	Code string
	// Lexer is the fence's language (token.info).
	Lexer string

	highlightedCode *Content
}

// Init initializes the embedded MarkdownFence for a type that embeds it
// (Python's MarkdownFence.__init__ hook for subclasses).
func (f *MarkdownFence) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = f
	}
	markdownInitBlock(owner, &f.MarkdownBlock, nil, nil, widgetOptionsAny(options))
	f.highlightedCode = f.highlightCurrent()
	_ = f.SetAutoLinks(false)
}

// NewMarkdownFence creates a MarkdownFence.
func NewMarkdownFence(markdown *Markdown, token *MarkdownToken, code string, options ...any) *MarkdownFence {
	fence := &MarkdownFence{}
	markdownInitBlock(fence, &fence.MarkdownBlock, markdown, token, options)
	fence.Code = code
	if token != nil {
		fence.Lexer = token.Info
	}
	fence.highlightedCode = fence.highlightCurrent()
	_ = fence.SetAutoLinks(false)
	return fence
}

// MarkdownFenceHighlight highlights code for a fence (Python's
// MarkdownFence.highlight classmethod).
func MarkdownFenceHighlight(code string, language string, ansi bool, dark bool) *Content {
	theme := DefaultHighlightTheme
	if ansi {
		if dark {
			theme = ANSIDarkHighlightTheme
		} else {
			theme = ANSILightHighlightTheme
		}
	}
	return Highlight(code, WithHighlightLanguage(language), WithHighlightTheme(theme))
}

func (f *MarkdownFence) highlightCurrent() *Content {
	var app any
	if f.markdown != nil {
		app = f.markdown.App()
	}
	ansi := widgetAppBoolOption(app, "NativeANSIColor", "NativeAnsiColor", "native_ansi_color")
	dark := widgetAppThemeDark(app)
	return MarkdownFenceHighlight(f.Code, f.Lexer, ansi, dark)
}

// HighlightedCode returns the highlighted code content.
func (f *MarkdownFence) HighlightedCode() *Content { return f.highlightedCode }

// NotifyStyleUpdate re-highlights the code when the app theme changes
// (Python's MarkdownFence.notify_style_update).
func (f *MarkdownFence) NotifyStyleUpdate() {
	f.highlightedCode = f.highlightCurrent()
	f.SetContent(f.highlightedCode)
	f.Widget.NotifyStyleUpdate()
}

// AllowHorizontalScroll returns True for fences (Python's
// allow_horizontal_scroll property).
func (f *MarkdownFence) AllowHorizontalScroll() bool { return true }

// CopyContext copies fence context from another block (Python's
// MarkdownFence._copy_context).
func (f *MarkdownFence) CopyContext(block *MarkdownBlock) {
	if other, ok := markdownBlockOwner(block).(*MarkdownFence); ok {
		f.Code = other.Code
		f.Lexer = other.Lexer
		f.highlightedCode = other.highlightedCode
	}
	f.MarkdownBlock.CopyContext(block)
}

// UpdateFromBlock updates a fence in place when the new block is also a fence
// (Python's MarkdownFence._update_from_block).
func (f *MarkdownFence) UpdateFromBlock(block any) error {
	newBlock := markdownBlockOf(block)
	if other, ok := markdownBlockOwner(newBlock).(*MarkdownFence); ok {
		markdownMutationLock.Lock()
		f.CopyContext(newBlock)
		f.SetContent(other.highlightedCode)
		markdownMutationLock.Unlock()
		return nil
	}
	return f.MarkdownBlock.UpdateFromBlock(block)
}

// SetContent sets the fence content and updates the code label if present
// (Python's MarkdownFence.set_content).
func (f *MarkdownFence) SetContent(content *Content) {
	f._content = content
	if node, err := f.QueryOne("#code-content"); err == nil {
		if label, ok := node.(*Label); ok {
			_ = label.Update(content)
		}
	}
}

// Compose composes the fence's Label (Python's MarkdownFence.compose).
func (f *MarkdownFence) Compose() []any {
	return []any{NewLabel(f.highlightedCode, WithID("code-content"), WithStaticExpand(true))}
}

// ---------------------------------------------------------------------------
// MarkdownStream
// ---------------------------------------------------------------------------

// MarkdownStream manages streaming markdown (Python's MarkdownStream).
//
// Fragments written while a render is in progress are accumulated and appended
// in batches.
type MarkdownStream struct {
	// MarkdownWidget is the Markdown widget to update.
	MarkdownWidget *Markdown

	mu      sync.Mutex
	pending []string
	stopped bool
	started bool
	wake    chan struct{}
	stopCh  chan struct{}
	done    chan struct{}
}

// NewMarkdownStream creates a MarkdownStream for markdown.
func NewMarkdownStream(markdown *Markdown) *MarkdownStream {
	return &MarkdownStream{
		MarkdownWidget: markdown,
		wake:           make(chan struct{}, 1),
		stopCh:         make(chan struct{}),
		done:           make(chan struct{}),
	}
}

// Start starts the updater running in the background.
func (s *MarkdownStream) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()
	go s.run()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Stop stops the stream and awaits its finish.
func (s *MarkdownStream) Stop() error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	started := s.started
	if !started {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	close(s.stopCh)
	s.mu.Unlock()
	<-s.done
	return nil
}

// Write appends or enqueues a markdown fragment.
func (s *MarkdownStream) Write(markdownFragment string) error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return errors.New("Can't write to the stream after it has stopped.") //nolint:revive,staticcheck // preserves Python's error message.
	}
	if markdownFragment == "" {
		s.mu.Unlock()
		return nil
	}
	s.pending = append(s.pending, markdownFragment)
	started := s.started
	s.mu.Unlock()
	if started {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return nil
}

func (s *MarkdownStream) run() {
	defer close(s.done)
	for {
		select {
		case <-s.wake:
			s.flushPending()
		case <-s.stopCh:
			s.flushPending()
			return
		}
	}
}

func (s *MarkdownStream) flushPending() {
	s.mu.Lock()
	if len(s.pending) == 0 {
		s.mu.Unlock()
		return
	}
	text := strings.Join(s.pending, "")
	s.pending = nil
	s.mu.Unlock()
	if s.MarkdownWidget != nil {
		_ = s.MarkdownWidget.Append(text).Await()
	}
}

// ---------------------------------------------------------------------------
// Markdown messages and types
// ---------------------------------------------------------------------------

// TableOfContentsEntry is a single entry in a Markdown table of contents:
// Python's (level, name, block_id) triple.
type TableOfContentsEntry struct {
	// Level is the heading level (1 to 6).
	Level int
	// Name is the heading's plain text.
	Name string
	// BlockID is the heading block's id ("" when the header has no id).
	BlockID string
}

// TableOfContentsType is information about the table of contents of a markdown
// document (Python's TableOfContentsType). A nil slice represents None.
type TableOfContentsType = []TableOfContentsEntry

// MarkdownTableOfContentsUpdated is posted when the table of contents is
// updated (Python's Markdown.TableOfContentsUpdated).
type MarkdownTableOfContentsUpdated struct {
	Message

	// Markdown is the Markdown widget associated with the table of contents.
	Markdown *Markdown
	// TableOfContents is the table of contents.
	TableOfContents TableOfContentsType
}

// NewMarkdownTableOfContentsUpdated creates a MarkdownTableOfContentsUpdated
// message.
func NewMarkdownTableOfContentsUpdated(markdown *Markdown, tableOfContents TableOfContentsType) *MarkdownTableOfContentsUpdated {
	message := &MarkdownTableOfContentsUpdated{
		Markdown:        markdown,
		TableOfContents: tableOfContents,
	}
	InitMessage(message)
	return message
}

// Control returns the Markdown widget associated with the table of contents.
func (m *MarkdownTableOfContentsUpdated) Control() any {
	if m == nil {
		return nil
	}
	return m.Markdown
}

// MarkdownTableOfContentsSelected is posted when an item in the TOC is
// selected (Python's Markdown.TableOfContentsSelected).
type MarkdownTableOfContentsSelected struct {
	Message

	// Markdown is the Markdown widget where the selected item is.
	Markdown *Markdown
	// BlockID is the id of the block that was selected.
	BlockID string
}

// NewMarkdownTableOfContentsSelected creates a
// MarkdownTableOfContentsSelected message.
func NewMarkdownTableOfContentsSelected(markdown *Markdown, blockID string) *MarkdownTableOfContentsSelected {
	message := &MarkdownTableOfContentsSelected{Markdown: markdown, BlockID: blockID}
	InitMessage(message)
	return message
}

// Control returns the Markdown widget where the selected item is.
func (m *MarkdownTableOfContentsSelected) Control() any {
	if m == nil {
		return nil
	}
	return m.Markdown
}

// MarkdownLinkClicked is posted when a link in the document is clicked
// (Python's Markdown.LinkClicked).
type MarkdownLinkClicked struct {
	Message

	// Markdown is the Markdown widget containing the link clicked.
	Markdown *Markdown
	// Href is the link that was selected (percent-decoded).
	Href string
}

// NewMarkdownLinkClicked creates a MarkdownLinkClicked message. href is
// percent-decoded like Python's urllib.parse.unquote.
func NewMarkdownLinkClicked(markdown *Markdown, href string) *MarkdownLinkClicked {
	message := &MarkdownLinkClicked{Markdown: markdown, Href: mdUnquotePercent(href)}
	InitMessage(message)
	return message
}

// Control returns the Markdown widget containing the link clicked.
func (m *MarkdownLinkClicked) Control() any {
	if m == nil {
		return nil
	}
	return m.Markdown
}

// ---------------------------------------------------------------------------
// Markdown
// ---------------------------------------------------------------------------

// MarkdownBullets are the unicode bullets used for unordered lists (Python's
// Markdown.BULLETS).
var MarkdownBullets = []string{"• ", "▪ ", "‣ ", "⭑ ", "◦ "}

// MarkdownNumerals are the numerals used in the table of contents (Python's
// NUMERALS).
var MarkdownNumerals = " ⅠⅡⅢⅣⅤⅥ"

// MarkdownBlockFactory creates a MarkdownBlock widget from a token.
type MarkdownBlockFactory func(markdown *Markdown, token *MarkdownToken, args ...string) any

// MarkdownBlocks maps block names to widget factories (Python's
// Markdown.BLOCKS).
var MarkdownBlocks = map[string]MarkdownBlockFactory{
	"h1": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownH1(markdown, token)
	},
	"h2": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownH2(markdown, token)
	},
	"h3": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownH3(markdown, token)
	},
	"h4": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownH4(markdown, token)
	},
	"h5": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownH5(markdown, token)
	},
	"h6": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownH6(markdown, token)
	},
	"hr": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownHorizontalRule(markdown, token)
	},
	markdownTokenParagraphOpen: func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownParagraph(markdown, token)
	},
	"blockquote_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownBlockQuote(markdown, token)
	},
	"bullet_list_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownBulletList(markdown, token)
	},
	"ordered_list_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownOrderedList(markdown, token)
	},
	"list_item_ordered_open": func(markdown *Markdown, token *MarkdownToken, args ...string) any {
		bullet := ""
		if len(args) > 0 {
			bullet = args[0]
		}
		return NewMarkdownOrderedListItem(markdown, token, bullet)
	},
	"list_item_unordered_open": func(markdown *Markdown, token *MarkdownToken, args ...string) any {
		bullet := ""
		if len(args) > 0 {
			bullet = args[0]
		}
		return NewMarkdownUnorderedListItem(markdown, token, bullet)
	},
	"table_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownTable(markdown, token)
	},
	"tbody_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownTBody(markdown, token)
	},
	"thead_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownTHead(markdown, token)
	},
	"tr_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownTR(markdown, token)
	},
	"th_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownTH(markdown, token)
	},
	"td_open": func(markdown *Markdown, token *MarkdownToken, _ ...string) any {
		return NewMarkdownTD(markdown, token)
	},
	"fence": func(markdown *Markdown, token *MarkdownToken, args ...string) any {
		code := ""
		if len(args) > 0 {
			code = args[0]
		}
		return NewMarkdownFence(markdown, token, code)
	},
	"code_block": func(markdown *Markdown, token *MarkdownToken, args ...string) any {
		code := ""
		if len(args) > 0 {
			code = args[0]
		}
		return NewMarkdownFence(markdown, token, code)
	},
}

const markdownDefaultCSS = `
    Markdown {
        height: auto;
        padding: 0 2 0 2;
        layout: vertical;
        color: $foreground;
        overflow-y: hidden;

        &:ansi {
            MarkdownBlock > .code_inline {
                background: ansi_default !important;
            }
        }

        MarkdownBlock {
            &:dark > .code_inline {
                background: $warning 10%;
                color: $text-warning 95%;
            }
            &:light > .code_inline {
                background: $error 5%;
                color: $text-error 95%;
            }
            & > .em {
                text-style: italic;
            }
            & > .strong {
                text-style: bold;
            }
            & > .s {
                text-style: strike;
            }
        }
    }
    `

// markdownConfig holds the keyword arguments of Markdown.__init__ that are not
// Widget options.
type markdownConfig struct {
	parserFactory func() *MarkdownIt
	openLinks     bool
	sourceFS      fs.FS
}

// MarkdownOption configures a Markdown widget.
type MarkdownOption func(*markdownConfig)

// WithMarkdownParserFactory sets a factory function returning a configured
// MarkdownIt parser (Python's parser_factory argument).
func WithMarkdownParserFactory(factory func() *MarkdownIt) MarkdownOption {
	return func(config *markdownConfig) { config.parserFactory = factory }
}

// WithMarkdownOpenLinks sets whether links open automatically (Python's
// open_links argument, default true).
func WithMarkdownOpenLinks(openLinks bool) MarkdownOption {
	return func(config *markdownConfig) { config.openLinks = openLinks }
}

// parseMarkdownOptions splits constructor options into Markdown options, the
// optional initial markdown string, and Widget options.
func parseMarkdownOptions(options []any) (markdownConfig, *string, []WidgetOption) {
	config := markdownConfig{openLinks: true}
	var initial *string
	initialSeen := false
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case MarkdownOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case string:
			if !initialSeen {
				text := value
				initial = &text
				initialSeen = true
			}
		case *string:
			if !initialSeen {
				initial = value
				initialSeen = true
			}
		}
	}
	return config, initial, widgetOptions
}

// Markdown is a Markdown widget (Python's Markdown).
//
// The constructor accepts options of type string (the initial markdown, or
// *string for an optional value), MarkdownOption and WidgetOption:
//
//	NewMarkdown("# Hello", WithID("doc"), WithMarkdownOpenLinks(false))
//	NewMarkdown()          // blank; the document can be updated later
//	NewMarkdown(nil)       // Python's Markdown(None)
type Markdown struct {
	Widget

	initialMarkdown *string
	markdown        string
	parserFactory   func() *MarkdownIt
	tableOfContents TableOfContentsType
	tocComputed     bool
	openLinks       bool
	sourceFS        fs.FS
	lastParsedLine  int
	theme           string

	stateMu sync.Mutex
}

// InitMarkdown initialises an embedded Markdown widget for owner (the Go
// equivalent of Markdown.__init__ for subclasses).
func (m *Markdown) InitMarkdown(owner any, options ...any) {
	if owner == nil {
		owner = m
	}
	config, initial, widgetOptions := parseMarkdownOptions(options)
	m.Widget.Init(owner, widgetOptions...)
	m.initialMarkdown = initial
	m.markdown = ""
	m.parserFactory = config.parserFactory
	m.tableOfContents = nil
	m.tocComputed = false
	m.openLinks = config.openLinks
	m.sourceFS = config.sourceFS
	m.lastParsedLine = 0
	m.theme = ""
}

// Init initializes the embedded Markdown for a type that embeds it (Python's
// Markdown.__init__ hook for subclasses). It uses the default configuration.
func (m *Markdown) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = m
	}
	m.InitMarkdown(owner, widgetOptionsAny(options)...)
}

// NewMarkdown creates a Markdown widget.
func NewMarkdown(options ...any) *Markdown {
	markdown := &Markdown{}
	markdown.InitMarkdown(markdown, options...)
	return markdown
}

// TableOfContents returns the document's table of contents (Python's
// table_of_contents property).
func (m *Markdown) TableOfContents() TableOfContentsType {
	m.stateMu.Lock()
	if m.tocComputed {
		toc := m.tableOfContents
		m.stateMu.Unlock()
		return toc
	}
	m.stateMu.Unlock()
	toc := make(TableOfContentsType, 0)
	for _, child := range m.Children() {
		dn := domNodeOf(child)
		if dn == nil || !dn.HasCSSTypeName("MarkdownHeader") {
			continue
		}
		level := 0
		if leveler, ok := child.(interface{ Level() int }); ok {
			level = leveler.Level()
		}
		name := ""
		if block := markdownBlockOf(child); block != nil && block._content != nil {
			name = block._content.Plain()
		}
		blockID := ""
		if dn.HasID() {
			blockID = dn.ID()
		}
		toc = append(toc, TableOfContentsEntry{Level: level, Name: name, BlockID: blockID})
	}
	m.stateMu.Lock()
	m.tableOfContents = toc
	m.tocComputed = true
	m.stateMu.Unlock()
	return toc
}

// Source returns the markdown source (Python's source property).
func (m *Markdown) Source() string {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return m.markdown
}

// GetBlockClass returns the block widget factory for blockName (Python's
// get_block_class).
func (m *Markdown) GetBlockClass(blockName string) MarkdownBlockFactory {
	return MarkdownBlocks[blockName]
}

func (m *Markdown) callGetBlockClass(blockName string) MarkdownBlockFactory {
	if override, ok := m.outerSelf().(interface {
		GetBlockClass(string) MarkdownBlockFactory
	}); ok {
		// An override that returns nil explicitly skips the block (Python:
		// get_block_class() returning None means no widget is created). It must
		// not fall back to the base mapping.
		return override.GetBlockClass(blockName)
	}
	return m.GetBlockClass(blockName)
}

// Bullets returns the unicode bullets used for unordered lists.
func (m *Markdown) Bullets() []string { return MarkdownBullets }

func (m *Markdown) callBullets() []string {
	if override, ok := m.outerSelf().(interface{ Bullets() []string }); ok {
		return override.Bullets()
	}
	return MarkdownBullets
}

// OnMount loads the initial markdown (Python's Markdown._on_mount).
func (m *Markdown) OnMount(_ *Mount) {
	initial := m.initialMarkdown
	m.initialMarkdown = nil
	text := ""
	if initial != nil {
		text = *initial
	}
	_ = m.Update(text).Await()
	if initial == nil {
		message := NewMarkdownTableOfContentsUpdated(m, m.TableOfContents())
		message.SetSender(&m.MessagePump)
		m.PostMessage(message)
	}
}

// GetStream returns a MarkdownStream instance to stream Markdown in the
// background (Python's Markdown.get_stream).
func (m *Markdown) GetStream() *MarkdownStream {
	updater := NewMarkdownStream(m)
	updater.Start()
	return updater
}

// MarkdownGetStream is the classmethod form of Markdown.GetStream (Python's
// Markdown.get_stream).
func MarkdownGetStream(markdown *Markdown) *MarkdownStream {
	return markdown.GetStream()
}

// OnMarkdownLinkClicked opens the clicked link when open_links is true
// (Python's on_markdown_link_clicked).
func (m *Markdown) OnMarkdownLinkClicked(event *MarkdownLinkClicked) {
	if event == nil || !m.openLinks {
		return
	}
	if opener, ok := m.App().(interface{ OpenURL(string, bool) }); ok {
		opener.OpenURL(event.Href, true)
	}
}

// MarkdownSanitizeLocation breaks a location into its path and anchor (Python's
// Markdown.sanitize_location staticmethod).
func MarkdownSanitizeLocation(location string) (string, string) {
	pathPart, anchor, _ := strings.Cut(location, "#")
	return mdCleanPath(pathPart), anchor
}

// SanitizeLocation breaks a location into its path and anchor.
func (m *Markdown) SanitizeLocation(location string) (string, string) {
	return MarkdownSanitizeLocation(location)
}

// GoToAnchor scrolls to the heading matching anchor, returning true when found
// (Python's goto_anchor).
func (m *Markdown) GoToAnchor(anchor string) bool {
	found := false
	complete := markdownRunOnScreenPump(m.Screen(), func() error {
		found = m.goToAnchorNow(anchor)
		return nil
	})
	_ = complete.Await()
	return found
}

// goToAnchorNow implements GoToAnchor; callers must be serialized with the
// screen pump.
func (m *Markdown) goToAnchorNow(anchor string) bool {
	m.stateMu.Lock()
	toc := m.tableOfContents
	computed := m.tocComputed
	m.stateMu.Unlock()
	if !computed || len(toc) == 0 {
		return false
	}
	if widgetOf(m.ParentNode()) == nil {
		return false
	}
	unique := txpycompat.NewTrackedSlugs()
	for _, entry := range toc {
		if unique.Slug(entry.Name) != anchor {
			continue
		}
		if entry.BlockID == "" {
			continue
		}
		node, err := m.QueryOne("#" + entry.BlockID)
		if err != nil {
			continue
		}
		if widget := widgetOf(node); widget != nil {
			widget.ScrollVisible(WithScrollTop(true))
			return true
		}
	}
	return false
}

// Load loads a new Markdown document from path (Python's load).
func (m *Markdown) Load(path string) error {
	cleanPath, anchor := m.SanitizeLocation(path)
	m.stateMu.Lock()
	fsys := m.sourceFS
	m.stateMu.Unlock()
	var text string
	if fsys != nil {
		source, err := MarkdownSourceFromFS(fsys, cleanPath)
		if err != nil {
			return err
		}
		text = source
	} else {
		data, err := os.ReadFile(cleanPath)
		if err != nil {
			return fmt.Errorf("reading markdown file %q: %w", cleanPath, err)
		}
		text = string(data)
		text = strings.ReplaceAll(text, "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
	}
	_ = m.Update(text).Await()
	if anchor != "" {
		m.GoToAnchor(anchor)
	}
	return nil
}

// UnhandledToken processes an unhandled token (Python's unhandled_token).
// Override this in an embedded Markdown type to add custom blocks.
func (m *Markdown) UnhandledToken(_ *MarkdownToken) any { return nil }

func (m *Markdown) callUnhandledToken(token *MarkdownToken) any {
	if override, ok := m.outerSelf().(interface{ UnhandledToken(*MarkdownToken) any }); ok {
		return override.UnhandledToken(token)
	}
	return m.UnhandledToken(token)
}

func (m *Markdown) makeParser() *MarkdownIt {
	if m.parserFactory != nil {
		return m.parserFactory()
	}
	return NewMarkdownIt("gfm-like")
}

// parseMarkdown creates MarkdownBlock widgets from tokens (Python's
// _parse_markdown).
func (m *Markdown) parseMarkdown(tokens []*MarkdownToken) []any {
	stack := make([]any, 0, 16)
	output := make([]any, 0)
	push := func(widget any) {
		if widget != nil {
			stack = append(stack, widget)
		}
	}
	appendBlock := func(widget any) {
		if widget == nil {
			return
		}
		if len(stack) > 0 {
			if parent := markdownBlockOf(stack[len(stack)-1]); parent != nil {
				parent.blocks = append(parent.blocks, widget)
				return
			}
		}
		output = append(output, widget)
	}
	pushNamed := func(name string, token *MarkdownToken) {
		if factory := m.callGetBlockClass(name); factory != nil {
			push(factory(m, token))
		}
	}
	for _, token := range tokens {
		if token == nil {
			continue
		}
		kind := token.Type
		switch kind {
		case "heading_open":
			pushNamed(token.Tag, token)
		case "hr":
			if factory := m.callGetBlockClass("hr"); factory != nil {
				output = append(output, factory(m, token))
			}
		case "list_item_open":
			m.pushListItem(stack, push, token)
		case markdownTokenInline:
			m.buildInlineToken(stack, token)
		case "fence", "code_block":
			factory := m.callGetBlockClass(kind)
			if factory == nil {
				continue
			}
			code := strings.TrimRightFunc(token.Content, unicode.IsSpace)
			appendBlock(factory(m, token, code))
		default:
			switch {
			case markdownIsOpeningBlock(kind):
				pushNamed(kind, token)
			case strings.HasSuffix(kind, "_close"):
				markdownCloseBlock(&stack, appendBlock, token)
			default:
				if external := m.callUnhandledToken(token); external != nil {
					appendBlock(external)
				}
			}
		}
	}
	return output
}

// markdownIsOpeningBlock reports whether tokenType is one of the opening block
// token types whose block class name matches the token type.
func markdownIsOpeningBlock(tokenType string) bool {
	switch tokenType {
	case markdownTokenParagraphOpen, "blockquote_open", "bullet_list_open", "ordered_list_open",
		"table_open", "tbody_open", "thead_open", "tr_open", "th_open", "td_open":
		return true
	}
	return false
}

// pushListItem pushes the block widget for a list item token onto the stack.
func (m *Markdown) pushListItem(stack []any, push func(any), token *MarkdownToken) {
	if token.Info != "" {
		if factory := m.callGetBlockClass("list_item_ordered_open"); factory != nil {
			push(factory(m, token, token.Info))
		}
		return
	}
	itemCount := 0
	for _, entry := range stack {
		if domNodeOf(entry).HasCSSTypeName("MarkdownUnorderedListItem") {
			itemCount++
		}
	}
	bullets := m.callBullets()
	if len(bullets) == 0 {
		bullets = MarkdownBullets
	}
	if factory := m.callGetBlockClass("list_item_unordered_open"); factory != nil {
		push(factory(m, token, bullets[itemCount%len(bullets)]))
	}
}

// buildInlineToken builds the current block from an inline token.
func (m *Markdown) buildInlineToken(stack []any, token *MarkdownToken) {
	if len(stack) == 0 {
		return
	}
	if block := markdownBlockOf(stack[len(stack)-1]); block != nil {
		block.BuildFromToken(token)
	}
}

// markdownCloseBlock pops the current block for a closing token, assigns
// heading IDs and appends the block to its parent or the output.
func markdownCloseBlock(stack *[]any, appendBlock func(any), token *MarkdownToken) {
	if len(*stack) == 0 {
		return
	}
	blockWidget := (*stack)[len(*stack)-1]
	*stack = (*stack)[:len(*stack)-1]
	if token.Type == "heading_close" {
		markdownAssignHeadingID(blockWidget)
	}
	appendBlock(blockWidget)
}

// markdownAssignHeadingID sets the generated ID on a heading block widget.
func markdownAssignHeadingID(blockWidget any) {
	block := markdownBlockOf(blockWidget)
	if block == nil {
		return
	}
	plain := ""
	if block._content != nil {
		plain = block._content.Plain()
	}
	id := fmt.Sprintf("heading-%s-%d", txpycompat.SlugForTCSSID(plain), markdownBlockIDCounter.Add(1))
	if dn := domNodeOf(blockWidget); dn != nil {
		_ = dn.SetID(id)
	}
}

// BuildFromSource builds blocks from markdown source (Python's
// _build_from_source).
func (m *Markdown) BuildFromSource(markdown string) []any {
	parser := m.makeParser()
	tokens := parser.Parse(markdown)
	return m.parseMarkdown(tokens)
}

func (m *Markdown) runBatch(fn func()) {
	if fn == nil {
		return
	}
	if app := m.App(); app != nil {
		if batcher, ok := app.(interface{ Batch(func()) }); ok {
			batcher.Batch(fn)
			return
		}
	}
	fn()
}

// markdownUnderlyingScreen returns the embedded *Screen for a screen-like
// value (which may be a user type embedding Screen).
func markdownUnderlyingScreen(screen any) *Screen {
	if screen == nil {
		return nil
	}
	if typed, ok := screen.(*Screen); ok {
		return typed
	}
	screenType := reflect.TypeOf((*Screen)(nil))
	for _, node := range buildTypeChain(screen) {
		if node.typ != screenType || !node.val.IsValid() || !node.val.CanInterface() {
			continue
		}
		switch typed := node.val.Interface().(type) {
		case *Screen:
			return typed
		case Screen:
			if node.val.CanAddr() {
				if ptr, ok := node.val.Addr().Interface().(*Screen); ok {
					return ptr
				}
			}
		}
	}
	return nil
}

// markdownPauseScreenUpdateTimer stops the screen's update timer and waits for
// any in-flight timer callback to finish, returning a function which restarts
// the timer in a paused state (the screen's idle handler resumes it once the
// resulting layout/repaint work is queued). In Python timer callbacks and
// widget updates share the event loop; in Go the update timer runs on its own
// goroutine and can otherwise render concurrently with DOM mutations.
func markdownPauseScreenUpdateTimer(screen any) func() {
	base := markdownUnderlyingScreen(screen)
	if base == nil {
		return func() {}
	}
	timer := base.updateTimer
	if timer == nil {
		return func() {}
	}
	timer.mu.Lock()
	wasRunning := timer.running
	timer.mu.Unlock()
	if !wasRunning {
		return func() {}
	}
	timer.Stop()
	timer.Wait()
	timer.mu.Lock()
	running := timer.running
	timer.active = false
	timer.mu.Unlock()
	if running {
		return func() {}
	}
	return func() {
		if app := base.App(); app != nil && (app.IsClosing() || app.IsClosed()) {
			return
		}
		timer.Start()
	}
}

// markdownScreenPumpReady reports whether the screen pump is running and has
// finished its pre-process. If the pump is still pre-processing, it waits up
// to wait for the pump to finish (it may be blocked waiting for widgets to
// mount). It returns false when the pump is not usable.
func markdownScreenPumpReady(pump *MessagePump, wait time.Duration) bool {
	if pump == nil || !pump.IsRunning() {
		return false
	}
	if pump.IsMounted() {
		return true
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-pump.MountedEvent():
		return true
	case <-pump.Done():
		return pump.IsMounted()
	case <-timer.C:
		return pump.IsMounted()
	}
}

// markdownRunOnScreenPump runs fn on the screen's message pump goroutine
// (when it is running and the caller is on another goroutine), returning an
// AwaitComplete for its result. Python's Markdown.update / append are async
// workers that run on the event loop; in Go each widget has its own message
// pump goroutine, so DOM mutations (which read/write the app stylesheet and
// widget tree) are serialized with the screen's layout and render work.
func markdownRunOnScreenPump(screen any, fn func() error) *AwaitComplete {
	complete := &AwaitComplete{done: make(chan struct{})}
	finish := func(err error) {
		complete.mu.Lock()
		complete.err = err
		complete.mu.Unlock()
		close(complete.done)
	}
	if fn == nil {
		finish(nil)
		return complete
	}
	runInline := func() {
		// If the screen hasn't finished its pre-process it may be waiting
		// for this widget to mount; running inline avoids a deadlock (the
		// screen pump cannot refresh while it is waiting for mounts).
		resumeTimer := markdownPauseScreenUpdateTimer(screen)
		err := fn()
		resumeTimer()
		finish(err)
	}
	pump := screenPumpOf(screen)
	if pump == nil || !pump.IsRunning() || currentActiveMessagePump() == pump {
		runInline()
		return complete
	}
	if !markdownScreenPumpReady(pump, 100*time.Millisecond) {
		runInline()
		return complete
	}
	go func() {
		done := make(chan struct{})
		var ran atomic.Bool
		var err error
		callback := func() {
			ran.Store(true)
			defer close(done)
			resumeTimer := markdownPauseScreenUpdateTimer(screen)
			err = fn()
			resumeTimer()
		}
		if !pump.CallLater(callback) {
			runInline()
			return
		}
		select {
		case <-done:
			finish(err)
		case <-pump.Done():
			if ran.Load() {
				<-done
				finish(err)
			} else {
				runInline()
			}
		case <-time.After(10 * time.Second):
			finish(errors.New("markdown update timed out waiting for the screen message pump"))
		}
	}()
	return complete
}

// removeBlocks removes all existing MarkdownBlock descendants and waits for
// their message pumps to finish.
func (m *Markdown) removeBlocks() {
	query, err := m.Query("MarkdownBlock")
	if err != nil {
		return
	}
	nodes := query.Nodes()
	if len(nodes) == 0 {
		return
	}
	app := m.App()
	if app == nil {
		return
	}
	markdownPruneNodes(app, nodes, m.outerSelf())
}

// markdownWaitMounted waits for newly mounted widgets to finish their mount
// processing without invoking AwaitMount.Await (which refreshes the parent and
// can run concurrently with a screen refresh).
func markdownWaitMounted(widgets []any) {
	for _, widget := range widgets {
		dn := domNodeOf(widget)
		if dn == nil || dn.IsMounted() {
			continue
		}
		task := dn.Task()
		if task == nil {
			continue
		}
		select {
		case <-dn.MountedEvent():
		case <-task:
		case <-time.After(5 * time.Second):
		}
	}
}

// markdownWaitRemoved waits for the pumps of removed widgets to finish.
func markdownWaitRemoved(nodes []any) {
	for _, node := range nodes {
		dn := domNodeOf(node)
		if dn == nil {
			continue
		}
		task := dn.Task()
		if task == nil {
			continue
		}
		select {
		case <-task:
		case <-time.After(5 * time.Second):
		}
	}
}

// markdownPruneNodes prunes nodes from app and waits for their pumps to stop.
func markdownPruneNodes(app any, nodes []any, parent any) {
	if len(nodes) == 0 {
		return
	}
	switch pruner := app.(type) {
	case interface {
		Prune([]any, ...any) *AwaitRemove
	}:
		pruner.Prune(nodes, parent)
	case interface {
		Prune([]any, any) *AwaitRemove
	}:
		pruner.Prune(nodes, parent)
	}
	markdownWaitRemoved(nodes)
}

// markdownPruneWidget removes a widget and waits for its pump to stop.
func markdownPruneWidget(widget *Widget) {
	if widget == nil {
		return
	}
	app := widget.App()
	if app == nil {
		return
	}
	nodes := []any{widget.outerSelf()}
	markdownPruneNodes(app, nodes, widget.ParentDOMNode())
}

func (m *Markdown) postTOCUpdated() {
	message := NewMarkdownTableOfContentsUpdated(m, m.TableOfContents())
	message.SetSender(&m.MessagePump)
	m.PostMessage(message)
}

// markdownUpdateFromBlock invokes the (possibly overridden) UpdateFromBlock
// method of target.
func markdownUpdateFromBlock(target any, block any) error {
	if updater, ok := target.(interface{ UpdateFromBlock(any) error }); ok {
		return updater.UpdateFromBlock(block)
	}
	return nil
}

// markdownUnderlyingApp returns the embedded *App for an app host (which may
// be a user type embedding App).
func markdownUnderlyingApp(app any) *App {
	if app == nil {
		return nil
	}
	if typed, ok := app.(*App); ok {
		return typed
	}
	appType := reflect.TypeOf((*App)(nil))
	for _, node := range buildTypeChain(app) {
		if node.typ != appType || !node.val.IsValid() || !node.val.CanInterface() {
			continue
		}
		switch typed := node.val.Interface().(type) {
		case *App:
			return typed
		case App:
			if node.val.CanAddr() {
				if ptr, ok := node.val.Addr().Interface().(*App); ok {
					return ptr
				}
			}
		}
	}
	return nil
}

// markdownMountBlocks mounts Markdown block widgets while starting their
// message pumps one at a time. Each widget pump composes and registers its
// children when it starts; running those compositions concurrently would
// mutate the app's stylesheet and DOM from several goroutines at once (the
// core structures are not safe for concurrent mutation). Python runs all of
// this on its event loop, so we serialize the starts to mirror that.
func markdownMountBlocks(m *Markdown, widgets []any) error {
	if len(widgets) == 0 {
		return nil
	}
	app := markdownUnderlyingApp(m.App())
	if app == nil {
		if _, err := m.MountAll(widgets); err != nil {
			return err
		}
		markdownWaitMounted(widgets)
		return nil
	}
	var mountErr error
	resumeTimer := markdownPauseScreenUpdateTimer(m.Screen())
	markdownDeferredStarts(app, func() {
		_, mountErr = m.MountAll(widgets)
	})
	if mountErr == nil {
		// Run the Mount callbacks (AwaitMount.Await) and refresh the parent
		// with layout while the screen timer is paused.
		markdownFlushCallbacks(m)
		m.Refresh(WithDOMRefreshLayout(true))
	}
	resumeTimer()
	return mountErr
}

// markdownFlushCallbacks flushes pending next-callbacks (for example the
// AwaitMount callbacks queued by Widget.Mount) for root and all of its
// descendants. Callers should pause the screen update timer first.
func markdownFlushCallbacks(root any) {
	dn := domNodeOf(root)
	if dn == nil {
		return
	}
	for _, node := range dn.WalkChildren(true, false) {
		if nd := domNodeOf(node); nd != nil {
			nd.flushNextCallbacks()
		}
	}
}

// markdownDeferredStarts runs fn with widget pump starts deferred, then starts
// the queued widget pumps one at a time (waiting for each to finish mounting
// before starting the next). This serializes compose/mount work across the
// markdown widget tree.
func markdownDeferredStarts(app *App, fn func()) {
	if app == nil {
		if fn != nil {
			fn()
		}
		return
	}
	app.beginDeferredStarts()
	defer app.endDeferredStarts()
	if fn != nil {
		markdownMutationLock.Lock()
		fn()
		markdownMutationLock.Unlock()
	}
	for {
		app.deferredStartMu.Lock()
		if len(app.deferredStarts) == 0 {
			app.deferredStartMu.Unlock()
			return
		}
		widget := app.deferredStarts[0]
		app.deferredStarts = app.deferredStarts[1:]
		app.deferredStartMu.Unlock()
		app.startWidgetMessages(widget)
		markdownWaitMounted([]any{widget})
	}
}

// Update updates the document with new Markdown (Python's Markdown.update).
func (m *Markdown) Update(markdown string) *AwaitComplete {
	theme := ""
	if app := m.App(); app != nil {
		if provider, ok := app.(interface{ Theme() string }); ok {
			theme = provider.Theme()
		}
	}
	parser := m.makeParser()
	m.stateMu.Lock()
	m.theme = theme
	m.markdown = markdown
	m.tableOfContents = nil
	m.tocComputed = false
	m.stateMu.Unlock()

	return markdownRunOnScreenPump(m.Screen(), func() error {
		const batchSize = 200
		batch := make([]any, 0, batchSize)
		removed := false
		m.lock.Acquire()
		defer func() { _ = m.lock.Release() }()
		tokens := parser.Parse(markdown)
		blocks := m.parseMarkdown(tokens)
		var firstErr error
		mountBatch := func(batch []any) error {
			if removed {
				return markdownMountBlocks(m, batch)
			}
			var mountErr error
			m.runBatch(func() {
				markdownMutationLock.Lock()
				m.removeBlocks()
				markdownMutationLock.Unlock()
				mountErr = markdownMountBlocks(m, batch)
			})
			removed = true
			return mountErr
		}
		for _, block := range blocks {
			batch = append(batch, block)
			if len(batch) == batchSize {
				if err := mountBatch(batch); err != nil && firstErr == nil {
					firstErr = err
				}
				batch = batch[:0]
			}
		}
		if len(batch) > 0 {
			if err := mountBatch(batch); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if !removed {
			m.removeBlocks()
		}
		lines := markdownSplitLines(markdown, false)
		last := len(lines)
		if last > 0 && lines[last-1] != "" {
			last--
		}
		m.stateMu.Lock()
		m.lastParsedLine = last
		m.stateMu.Unlock()
		m.postTOCUpdated()
		return firstErr
	})
}

// Append appends to the markdown document (Python's Markdown.append).
func (m *Markdown) Append(markdown string) *AwaitComplete {
	parser := m.makeParser()
	m.stateMu.Lock()
	m.markdown += markdown
	full := m.markdown
	sliceStart := m.lastParsedLine
	m.stateMu.Unlock()
	lines := markdownSplitLines(full, true)
	updatedSource := ""
	if sliceStart < len(lines) {
		updatedSource = strings.Join(lines[sliceStart:], "")
	}

	return markdownRunOnScreenPump(m.Screen(), func() error {
		m.lock.Acquire()
		defer func() { _ = m.lock.Release() }()
		tokens := parser.Parse(updatedSource)
		existingBlocks := make([]any, 0)
		for _, child := range m.Children() {
			if markdownBlockOf(child) != nil {
				existingBlocks = append(existingBlocks, child)
			}
		}
		m.stateMu.Lock()
		startLine := m.lastParsedLine
		m.stateMu.Unlock()
		for index := len(tokens) - 1; index >= 0; index-- {
			token := tokens[index]
			if token != nil && token.Map != nil && token.Level == 0 {
				m.stateMu.Lock()
				m.lastParsedLine += token.Map[0]
				m.stateMu.Unlock()
				break
			}
		}
		newBlocks := m.parseMarkdown(tokens)
		anyHeaders := false
		for _, block := range newBlocks {
			if domNodeOf(block).HasCSSTypeName("MarkdownHeader") {
				anyHeaders = true
			}
			if blockBase := markdownBlockOf(block); blockBase != nil {
				blockBase.SourceRange[0] += startLine
				blockBase.SourceRange[1] += startLine
			}
		}
		var appendErr error
		m.runBatch(func() {
			if len(existingBlocks) > 0 && len(newBlocks) > 0 {
				lastBlock := existingBlocks[len(existingBlocks)-1]
				if lastBase := markdownBlockOf(lastBlock); lastBase != nil {
					if newBase := markdownBlockOf(newBlocks[0]); newBase != nil {
						lastBase.SourceRange = newBase.SourceRange
					}
				}
				err := markdownUpdateFromBlock(lastBlock, newBlocks[0])
				if err == nil {
					newBlocks = newBlocks[1:]
				}
			}
			if len(newBlocks) > 0 {
				appendErr = markdownMountBlocks(m, newBlocks)
			}
		})
		if anyHeaders {
			m.stateMu.Lock()
			m.tableOfContents = nil
			m.tocComputed = false
			m.stateMu.Unlock()
			m.postTOCUpdated()
		}
		return appendErr
	})
}

// ---------------------------------------------------------------------------
// MarkdownTableOfContents
// ---------------------------------------------------------------------------

const markdownTOCDefaultCSS = `
    MarkdownTableOfContents {
        width: auto;
        height: 1fr;
        background: $panel;
        &:focus-within {
            background-tint: $foreground 5%;
        }
    }
    MarkdownTableOfContents > Tree {
        padding: 1;
        width: auto;
        height: 1fr;
        background: $panel;
    }
    `

// MarkdownTableOfContents displays a table of contents for a markdown document
// (Python's MarkdownTableOfContents).
type MarkdownTableOfContents struct {
	Widget

	// Markdown is the Markdown document associated with this table of contents.
	Markdown *Markdown

	tableOfContentsReactive *txreactive.Reactive[TableOfContentsType]
}

// Init initializes the embedded MarkdownTableOfContents for a type that
// embeds it (Python's MarkdownTableOfContents.__init__ hook for subclasses).
func (t *MarkdownTableOfContents) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.Widget.Init(owner, options...)
	host := widgetReactiveHost(owner, &t.Widget)
	t.tableOfContentsReactive = txreactive.NewReactiveDescriptor[TableOfContentsType](nil)
	_ = t.tableOfContentsReactive.Watch(func(_, value TableOfContentsType) {
		if override, ok := t.outerSelf().(interface {
			WatchTableOfContents(TableOfContentsType)
		}); ok {
			override.WatchTableOfContents(value)
			return
		}
		t.WatchTableOfContents(value)
	})
	_ = t.tableOfContentsReactive.Bind(host, "table_of_contents")
}

// NewMarkdownTableOfContents creates a MarkdownTableOfContents.
func NewMarkdownTableOfContents(markdown *Markdown, options ...any) *MarkdownTableOfContents {
	toc := &MarkdownTableOfContents{Markdown: markdown}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	toc.Widget.Init(toc, widgetOptions...)
	toc.tableOfContentsReactive = txreactive.NewReactiveDescriptor[TableOfContentsType](nil)
	_ = toc.tableOfContentsReactive.Watch(func(_, value TableOfContentsType) {
		if override, ok := toc.outerSelf().(interface {
			WatchTableOfContents(TableOfContentsType)
		}); ok {
			override.WatchTableOfContents(value)
			return
		}
		toc.WatchTableOfContents(value)
	})
	_ = toc.tableOfContentsReactive.Bind(toc, "table_of_contents")
	return toc
}

// DOMCanFocusChildren returns can_focus_children=True.
func (t *MarkdownTableOfContents) DOMCanFocusChildren() bool { return true }

// OnCompose composes the TOC's Tree (Python's Widget._on_compose). The
// composition is serialized with the screen pump when possible so that the
// Tree's registration does not race with Markdown document updates.
func (t *MarkdownTableOfContents) OnCompose(event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	screen := t.Screen()
	compose := func() {
		resumeTimer := markdownPauseScreenUpdateTimer(screen)
		if app := markdownUnderlyingApp(t.App()); app != nil {
			markdownDeferredStarts(app, func() { t.ComposeInternal() })
		} else {
			t.ComposeInternal()
		}
		markdownFlushCallbacks(t)
		resumeTimer()
	}
	pump := screenPumpOf(screen)
	if pump != nil && pump.IsRunning() && currentActiveMessagePump() != pump &&
		markdownScreenPumpReady(pump, 100*time.Millisecond) {
		markdownRunOnWidgetPump(screen, compose)
		return
	}
	compose()
}

// TableOfContents returns the table of contents data.
func (t *MarkdownTableOfContents) TableOfContents() TableOfContentsType {
	if t == nil || t.tableOfContentsReactive == nil {
		return nil
	}
	return t.tableOfContentsReactive.Get()
}

// SetTableOfContents sets the table of contents data, rebuilding the tree.
func (t *MarkdownTableOfContents) SetTableOfContents(value TableOfContentsType) error {
	return t.tableOfContentsReactive.Set(value)
}

// TableOfContentsReactive returns the bound table_of_contents reactive.
func (t *MarkdownTableOfContents) TableOfContentsReactive() *txreactive.Reactive[TableOfContentsType] {
	return t.tableOfContentsReactive
}

// Compose composes the TOC's Tree (Python's
// MarkdownTableOfContents.compose).
func (t *MarkdownTableOfContents) Compose() []any {
	tree := NewTree("TOC", nil)
	_ = tree.SetShowRoot(false)
	_ = tree.SetShowGuides(true)
	_ = tree.SetGuideDepth(4)
	_ = tree.SetAutoExpand(false)
	return []any{tree}
}

// WatchTableOfContents rebuilds the tree when the table of contents changes
// (Python's watch_table_of_contents).
func (t *MarkdownTableOfContents) WatchTableOfContents(tableOfContents TableOfContentsType) {
	t.RebuildTableOfContents(tableOfContents)
}

// markdownRunOnWidgetPump runs fn on a widget's own message pump goroutine
// (when it is running and the caller is on another goroutine) and waits for it
// to finish.
func markdownRunOnWidgetPump(widget any, fn func()) {
	if fn == nil {
		return
	}
	dn := domNodeOf(widget)
	if dn == nil {
		fn()
		return
	}
	pump := &dn.MessagePump
	if !pump.IsRunning() || currentActiveMessagePump() == pump {
		fn()
		return
	}
	done := make(chan struct{})
	var ran atomic.Bool
	callback := func() {
		ran.Store(true)
		defer close(done)
		fn()
	}
	if !pump.CallLater(callback) {
		fn()
		return
	}
	select {
	case <-done:
	case <-pump.Done():
		if !ran.Load() {
			fn()
		}
	case <-time.After(10 * time.Second):
	}
}

// RebuildTableOfContents rebuilds the tree representation of the table of
// contents (Python's rebuild_table_of_contents).
func (t *MarkdownTableOfContents) RebuildTableOfContents(tableOfContents TableOfContentsType) {
	complete := markdownRunOnScreenPump(t.Screen(), func() error {
		rebuild := func() {
			markdownMutationLock.Lock()
			node, err := t.QueryOne("Tree")
			if err == nil {
				if tree, ok := node.(*Tree); ok && tree != nil {
					markdownRunOnWidgetPump(tree, func() {
						t.rebuildTableOfContentsNow(tableOfContents)
					})
				}
			}
			markdownMutationLock.Unlock()
		}
		if app := markdownUnderlyingApp(t.App()); app != nil {
			app.Batch(rebuild)
		} else {
			rebuild()
		}
		return nil
	})
	_ = complete.Await()
}

// rebuildTableOfContentsNow mutates the Tree; callers must be serialized with
// the screen pump (see RebuildTableOfContents).
func (t *MarkdownTableOfContents) rebuildTableOfContentsNow(tableOfContents TableOfContentsType) {
	node, err := t.QueryOne("Tree")
	if err != nil {
		return
	}
	tree, ok := node.(*Tree)
	if !ok || tree == nil {
		return
	}
	tree.Clear()
	root := tree.Root
	numerals := []rune(MarkdownNumerals)
	for _, entry := range tableOfContents {
		level := entry.Level
		if level < 0 {
			level = 0
		}
		if level >= len(numerals) {
			level = len(numerals) - 1
		}
		numeral := string(numerals[level])
		current := root
		for step := 0; step < level-1; step++ {
			children := current.Children()
			if len(children) > 0 {
				current = children[len(children)-1]
				current.Expand()
				current.SetAllowExpand(true)
			} else {
				current = current.Add(numeral, nil, WithNodeExpand(true))
			}
		}
		label := richcore.NewText("")
		label.Append(numeral+" ", "dim")
		label.Append(entry.Name)
		current.AddLeaf(label, map[string]any{"block_id": entry.BlockID})
	}
}

// OnTreeNodeSelected posts a TableOfContentsSelected message when a node is
// selected (Python's MarkdownTableOfContents._on_tree_node_selected).
func (t *MarkdownTableOfContents) OnTreeNodeSelected(event *TreeNodeSelected) {
	if event == nil {
		return
	}
	if event.Node != nil {
		if data, ok := event.Node.Data.(map[string]any); ok {
			if blockID, ok := data["block_id"].(string); ok {
				t.PostMessage(NewMarkdownTableOfContentsSelected(t.Markdown, blockID))
			}
		}
	}
	event.Stop()
}

func builtinWidgetConfigMarkdownBlock() *WidgetClassConfig {
	value := markdownBlockDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: []string{"em", "strong", "s", "code_inline"}}
}

func builtinWidgetConfigMarkdownHeader() *WidgetClassConfig {
	value := markdownHeaderDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownH1() *WidgetClassConfig {
	value := markdownH1DefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownH2() *WidgetClassConfig {
	value := markdownH2DefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownH3() *WidgetClassConfig {
	value := markdownH3DefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownH4() *WidgetClassConfig {
	value := markdownH4DefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownH5() *WidgetClassConfig {
	value := markdownH5DefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownH6() *WidgetClassConfig {
	value := markdownH6DefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownHorizontalRule() *WidgetClassConfig {
	value := markdownHorizontalRuleDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownParagraph() *WidgetClassConfig {
	value := markdownParagraphDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownBlockQuote() *WidgetClassConfig {
	value := markdownBlockQuoteDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownList() *WidgetClassConfig {
	value := markdownListDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownBulletList() *WidgetClassConfig {
	value := markdownBulletListDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownOrderedList() *WidgetClassConfig {
	value := markdownOrderedListDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownTableContent() *WidgetClassConfig {
	value := markdownTableContentDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: []string{"markdown-table--header", "markdown-table--lines"}}
}

func builtinWidgetConfigMarkdownTable() *WidgetClassConfig {
	value := markdownTableDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownBullet() *WidgetClassConfig {
	value := markdownBulletDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownListItem() *WidgetClassConfig {
	value := markdownListItemDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdownFence() *WidgetClassConfig {
	value := markdownFenceDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &value, ComponentClasses: nil}
}

func builtinWidgetConfigMarkdown() *WidgetClassConfig {
	css := markdownDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinWidgetConfigMarkdownTableOfContents() *WidgetClassConfig {
	css := markdownTOCDefaultCSS
	canFocusChildren := true
	return &WidgetClassConfig{
		DefaultCSS:       &css,
		CanFocusChildren: &canFocusChildren,
	}
}

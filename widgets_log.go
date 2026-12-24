package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txselection "github.com/chhongzh/go-textualize/selection"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_log.go is a faithful Go port of textual/widgets/_log.py.
//
// Log is a scrollable widget to log plain text (with optional Rich
// highlighting). It renders its own lines via RenderLine, caching rendered
// strips and pruning to max_lines.
//
// Go conventions:
//   - Log embeds ScrollView. max_lines and auto_scroll are reactive vars
//     accessed with MaxLines()/SetMaxLines and AutoScroll()/SetAutoScroll.
//   - The plain attributes `highlight` and `highlighter` are exported fields
//     (Highlight, Highlighter) as they are plain Python instance attributes.
//   - scroll_end arguments (Python's bool | None) are optional *bool values;
//     nil or omitted means "use auto_scroll".

import (
	"strings"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Class-level configuration
// ---------------------------------------------------------------------------

// LogDefaultCSS is the DEFAULT_CSS of Log (Python's Log.DEFAULT_CSS).
const LogDefaultCSS = `
    Log {
        background: $surface;
        color: $text;
        overflow: scroll;
        &:focus {
            background-tint: $foreground 5%;
        }
    }
    `

func init() {
	css := LogDefaultCSS
	canFocus := true
	RegisterWidgetClass(&Log{}, WidgetClassConfig{
		DefaultCSS: &css,
		CanFocus:   &canFocus,
	})
}

// ---------------------------------------------------------------------------
// Python str helpers used by Log
// ---------------------------------------------------------------------------

// logExpandTabs mirrors Python's str.expandtabs(tabsize=8). Tabs expand to the
// next multiple of tabsize characters; "\n" and "\r" reset the column.
func logExpandTabs(line string) string {
	const tabSize = 8
	var builder strings.Builder
	column := 0
	for _, r := range line {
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

// LogProcessLine processes a line before it is rendered to remove control
// codes (Python's Log._process_line).
//
// It expands tabs and replaces characters in the range U+0000-U+0014 with the
// replacement character U+FFFD.
func LogProcessLine(line string) string {
	expanded := logExpandTabs(line)
	var builder strings.Builder
	builder.Grow(len(expanded))
	for _, r := range expanded {
		if r >= 0x00 && r <= 0x14 {
			builder.WriteRune('\uFFFD')
		} else {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// ProcessLine processes a line before it is rendered (Python's
// Log._process_line).
func (l *Log) ProcessLine(line string) string { return LogProcessLine(line) }

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

// logConfig holds the keyword arguments of Log.__init__.
type logConfig struct {
	highlight  bool
	maxLines   *int
	autoScroll *bool
}

// LogOption configures a Log created with NewLog.
type LogOption func(*logConfig)

// WithLogHighlight enables or disables Rich highlighting.
func WithLogHighlight(highlight bool) LogOption {
	return func(config *logConfig) { config.highlight = highlight }
}

// WithLogMaxLines sets the maximum number of lines to display.
func WithLogMaxLines(maxLines int) LogOption {
	return func(config *logConfig) {
		value := maxLines
		config.maxLines = &value
	}
}

// WithLogAutoScroll enables or disables automatic scrolling to new lines.
func WithLogAutoScroll(autoScroll bool) LogOption {
	return func(config *logConfig) {
		value := autoScroll
		config.autoScroll = &value
	}
}

// ---------------------------------------------------------------------------
// Log
// ---------------------------------------------------------------------------

// Log is a widget to log text (Python's Log).
type Log struct {
	ScrollView

	// Highlight enables Rich highlighting of lines (Python's highlight
	// attribute).
	Highlight bool
	// Highlighter is the Rich highlighter used when Highlight is true
	// (Python's highlighter attribute).
	Highlighter rich.Highlighter

	maxLinesReactive   *txreactive.Reactive[widgetOptInt]
	autoScrollReactive *txreactive.Reactive[bool]

	lines           []string
	width           int
	updates         int
	renderLineCache *txpycompat.LRUCache[int, *txrender.Strip]
	clearY          int
}

// NewLog creates a Log widget.
//
// Arguments may be LogOption values (WithLogHighlight, WithLogMaxLines,
// WithLogAutoScroll) or WidgetOption values (name, id, classes, disabled).
func NewLog(options ...any) *Log {
	log := &Log{}
	log.initLog(log, options...)
	return log
}

// Init initializes the embedded Log for a type that embeds it (Python's
// Log.__init__ hook for subclasses).
func (l *Log) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	l.initLog(owner, widgetOptionsAny(options)...)
}

// initLog initialises a Log (or a type embedding it).
func (l *Log) initLog(owner any, options ...any) {
	config := logConfig{autoScroll: widgetBoolPointer(true)}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case LogOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case nil:
			// Ignore nil arguments.
		}
	}
	l.Widget.Init(owner, widgetOptions...)
	l.Highlight = config.highlight
	l.lines = []string{}
	l.renderLineCache = txpycompat.NewLRUCache[int, *txrender.Strip](1024)
	l.Highlighter = rich.NewReprHighlighter()

	l.maxLinesReactive = txreactive.NewVar(widgetOptInt{})
	l.autoScrollReactive = txreactive.NewVar(true)
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = l.maxLinesReactive.Bind(host, "max_lines")
		_ = l.autoScrollReactive.Bind(host, "auto_scroll")
	}
	if config.maxLines != nil {
		_ = l.SetMaxLines(config.maxLines)
	}
	if config.autoScroll != nil {
		_ = l.SetAutoScroll(*config.autoScroll)
	}
}

// widgetBoolPointer returns a pointer to value.
func widgetBoolPointer(value bool) *bool {
	return &value
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (l *Log) DOMCSSTypeName() string { return "Log" }

// PostRegister defers the Log pump until the screen pump has processed its
// startup messages.
func (l *Log) PostRegister(app any) {
	l.Widget.PostRegister(app)
	_, _ = listViewPostRegisterMount(l, app)
}

// OnCompose composes and mounts any children of the Log.
func (l *Log) OnCompose(event *Compose) {
	widgetComposeDirect(l, event)
}

// DOMDefaultCSS returns the DEFAULT_CSS of Log.
func (l *Log) DOMDefaultCSS() string { return LogDefaultCSS }

// DOMCanFocus returns can_focus=True.
func (l *Log) DOMCanFocus() bool { return true }

// DOMAllowSelect returns ALLOW_SELECT=True.
func (l *Log) DOMAllowSelect() bool { return true }

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// MaxLines returns the maximum number of lines to show, or nil for no limit
// (Python's max_lines var).
func (l *Log) MaxLines() *int {
	if l == nil || l.maxLinesReactive == nil {
		return nil
	}
	return l.maxLinesReactive.Get().pointer()
}

// SetMaxLines sets the maximum number of lines to show (nil means no limit).
func (l *Log) SetMaxLines(maxLines *int) error {
	if l == nil || l.maxLinesReactive == nil {
		return nil
	}
	return l.maxLinesReactive.Set(widgetOptIntOfPtr(maxLines))
}

// MaxLinesReactive returns the bound max_lines reactive descriptor.
func (l *Log) MaxLinesReactive() *txreactive.Reactive[widgetOptInt] { return l.maxLinesReactive }

// AutoScroll reports whether new lines automatically scroll into view
// (Python's auto_scroll var).
func (l *Log) AutoScroll() bool {
	if l == nil || l.autoScrollReactive == nil {
		return false
	}
	return l.autoScrollReactive.Get()
}

// SetAutoScroll enables or disables automatic scrolling.
func (l *Log) SetAutoScroll(autoScroll bool) error {
	if l == nil || l.autoScrollReactive == nil {
		return nil
	}
	return l.autoScrollReactive.Set(autoScroll)
}

// AutoScrollReactive returns the bound auto_scroll reactive descriptor.
func (l *Log) AutoScrollReactive() *txreactive.Reactive[bool] { return l.autoScrollReactive }

// ---------------------------------------------------------------------------
// Lines
// ---------------------------------------------------------------------------

// Lines returns the raw lines in the Log (Python's lines property).
//
// The returned slice is a copy; changing it will not update the Log contents.
func (l *Log) Lines() []string {
	if l == nil {
		return nil
	}
	return append([]string(nil), l.lines...)
}

// LineCount returns the number of lines of content (Python's line_count).
func (l *Log) LineCount() int {
	if l == nil || len(l.lines) == 0 {
		return 0
	}
	count := len(l.lines)
	if l.lines[count-1] == "" {
		count--
	}
	return count
}

// NotifyStyleUpdate clears the line cache when styles change (Python's
// notify_style_update).
func (l *Log) NotifyStyleUpdate() {
	if l.renderLineCache != nil {
		l.renderLineCache.Clear()
	}
	l.Widget.NotifyStyleUpdate()
}

// updateMaximumWidth updates the virtual size width (Python's
// _update_maximum_width).
func (l *Log) updateMaximumWidth(updates int, size int) {
	if updates != l.updates {
		return
	}
	if size > l.width {
		l.width = size
	}
	_ = l.SetVirtualSize(txgeom.Size{Width: l.width, Height: l.LineCount()})
}

// updateSize updates the maximum width from newly added lines (Python's
// _update_size worker, performed synchronously).
func (l *Log) updateSize(updates int, lines []string) {
	if len(lines) == 0 {
		return
	}
	maxLength := 0
	for _, line := range lines {
		if length := rich.CellLen(LogProcessLine(line)); length > maxLength {
			maxLength = length
		}
	}
	l.updateMaximumWidth(updates, maxLength)
}

// pruneMaxLines prunes lines if there are more than the maximum (Python's
// _prune_max_lines).
func (l *Log) pruneMaxLines() {
	maxLines := l.MaxLines()
	if maxLines == nil {
		return
	}
	removeLines := len(l.lines) - *maxLines
	if removeLines <= 0 {
		return
	}
	// Lines have been removed, so the y values in the cache are out of sync.
	// Calculate the shifted cache values, clear the cache, then restore them.
	updatedCache := make(map[int]*txrender.Strip)
	for _, y := range l.renderLineCache.Keys() {
		if y > removeLines {
			if strip, ok := l.renderLineCache.Get(y); ok {
				updatedCache[y-removeLines] = strip
			}
		}
	}
	l.renderLineCache.Clear()
	for y, strip := range updatedCache {
		l.renderLineCache.Set(y, strip)
	}
	l.lines = l.lines[removeLines:]
}

// Write writes to the log (Python's write).
//
// scrollEnd is an optional *bool; nil (or omitted) uses AutoScroll.
func (l *Log) Write(data string, scrollEnd ...*bool) *Log {
	if data != "" {
		if len(l.lines) == 0 {
			l.lines = append(l.lines, "")
		}
		for _, line := range txpycompat.LineSplit(data) {
			last := len(l.lines) - 1
			l.lines[last] += line.Line
			if width := rich.CellLen(LogProcessLine(l.lines[last])); width > l.width {
				l.width = width
			}
			l.RefreshLines(last)
			if line.Ending != "" {
				l.lines = append(l.lines, "")
			}
		}
		_ = l.SetVirtualSize(txgeom.Size{Width: l.width, Height: l.LineCount()})
	}

	if maxLines := l.MaxLines(); maxLines != nil && len(l.lines) > *maxLines {
		l.pruneMaxLines()
	}

	autoScroll := l.AutoScroll()
	if len(scrollEnd) > 0 && scrollEnd[0] != nil {
		autoScroll = *scrollEnd[0]
	}
	if autoScroll {
		l.ScrollEnd(WithScrollAnimate(false), WithScrollImmediate(true), WithScrollXAxis(false))
	}
	return l
}

// WriteLine writes content on a new line (Python's write_line).
func (l *Log) WriteLine(line string, scrollEnd ...*bool) *Log {
	l.WriteLines([]string{line}, scrollEnd...)
	return l
}

// WriteLines writes an iterable of lines (Python's write_lines).
func (l *Log) WriteLines(lines []string, scrollEnd ...*bool) *Log {
	isVerticalScrollEnd := l.IsVerticalScrollEnd()
	autoScroll := l.AutoScroll()
	if len(scrollEnd) > 0 && scrollEnd[0] != nil {
		autoScroll = *scrollEnd[0]
	}
	newLines := make([]string, 0, len(lines))
	for _, line := range lines {
		newLines = append(newLines, contentSplitLines(line)...)
	}
	startLine := len(l.lines)
	l.lines = append(l.lines, newLines...)
	if maxLines := l.MaxLines(); maxLines != nil && len(l.lines) > *maxLines {
		l.pruneMaxLines()
	}
	_ = l.SetVirtualSize(txgeom.Size{Width: l.width, Height: len(l.lines)})
	l.updateSize(l.updates, newLines)
	l.RefreshLines(startLine, len(newLines))
	if autoScroll && !l.IsVerticalScrollbarGrabbed() && isVerticalScrollEnd {
		l.ScrollEnd(WithScrollAnimate(false), WithScrollImmediate(true), WithScrollXAxis(false))
	} else {
		l.Refresh()
	}
	return l
}

// Clear clears the Log (Python's clear).
func (l *Log) Clear() *Log {
	l.lines = l.lines[:0]
	l.width = 0
	l.renderLineCache.Clear()
	l.updates++
	_ = l.SetVirtualSize(txgeom.Size{})
	l.clearY = 0
	return l
}

// ---------------------------------------------------------------------------
// Selection
// ---------------------------------------------------------------------------

// GetSelection gets the text under the selection (Python's get_selection).
//
// It returns the extracted text and the ending ("\n").
func (l *Log) GetSelection(selection txselection.Selection) (string, string) {
	text := strings.Join(l.lines, "\n")
	return selection.Extract(text), "\n"
}

// SelectionUpdated clears the line cache when the selection changes (Python's
// selection_updated).
func (l *Log) SelectionUpdated(selection *txselection.Selection) {
	if l.renderLineCache != nil {
		l.renderLineCache.Clear()
	}
	l.Refresh()
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// logFallbackConsole returns a console for rendering when the Log is not
// attached to an app.
var (
	logFallbackConsoleOnce sync.Once
	logFallbackConsole     *rich.Console
)

func (l *Log) logConsole() *rich.Console {
	if console := l.Console(); console != nil {
		return console
	}
	logFallbackConsoleOnce.Do(func() {
		logFallbackConsole = rich.NewConsole()
		logFallbackConsole.SetWidth(80)
	})
	return logFallbackConsole
}

// RenderLine renders a line of content (Python's render_line).
func (l *Log) RenderLine(y int) *txrender.Strip {
	scroll := l.ScrollOffset()
	return l.renderLineAt(scroll.Y+y, scroll.X, l.Size().Width)
}

// renderLineAt renders a line into a cropped strip (Python's _render_line).
func (l *Log) renderLineAt(y, scrollX, width int) *txrender.Strip {
	richStyle := l.RichStyle()
	if y < 0 || y >= len(l.lines) {
		return txrender.StripBlank(width, richStyle)
	}
	line := l.renderLineStrip(y, richStyle)
	line = line.CropExtend(scrollX, scrollX+width, richStyle)
	line = line.ApplyOffsets(scrollX, y)
	return line
}

// renderLineStrip renders a line into an uncropped Strip (Python's
// _render_line_strip).
func (l *Log) renderLineStrip(y int, richStyle rich.Style) *txrender.Strip {
	selection := l.TextSelection()
	if selection == nil {
		if cached, ok := l.renderLineCache.Get(y); ok {
			return cached
		}
	}
	if y < 0 || y >= len(l.lines) {
		return txrender.StripBlank(l.Size().Width, richStyle)
	}

	processed := LogProcessLine(l.lines[y])
	lineText := rich.NewText(processed, rich.WithTextNoWrap(true))
	lineText.Stylize(richStyle)

	if l.Highlight && l.Highlighter != nil {
		if highlighted, err := rich.Highlight(l.Highlighter, lineText); err == nil && highlighted != nil {
			lineText = highlighted
		}
	}
	if selection != nil {
		if start, end, ok := selection.GetSpan(y - l.clearY); ok {
			if end == -1 {
				end = lineText.Len()
			}
			lineText.Stylize(l.SelectionStyle(), start, end)
		}
	}

	line := txrender.NewStrip(lineText.RenderSegments(l.logConsole()), rich.CellLen(processed))

	if selection != nil {
		l.renderLineCache.Set(y, line)
	}
	return line
}

// RefreshLines refreshes one or more lines (Python's refresh_lines).
func (l *Log) RefreshLines(yStart int, lineCount ...int) {
	count := 1
	if len(lineCount) > 0 {
		count = lineCount[0]
	}
	for y := yStart; y < yStart+count; y++ {
		l.renderLineCache.Discard(y)
	}
	l.ScrollView.RefreshLines(yStart, count)
}

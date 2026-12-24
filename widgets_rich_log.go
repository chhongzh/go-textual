package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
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

// widgets_rich_log.go is a faithful Go port of textual/widgets/_rich_log.py.
//
// RichLog is a scrollable widget for logging Rich renderables and text. Writes
// issued before the widget's size is known are deferred until the first
// resize event.
//
// Go conventions:
//   - RichLog embeds ScrollView. The reactive vars (max_lines, min_width,
//     wrap, highlight, markup, auto_scroll) are accessed with methods and
//     exposed via *Reactive() accessors.
//   - Write options (width, expand, shrink, scroll_end, animate) are supplied
//     with RichLogWriteOption functional options.
//   - `highlighter` is an exported field (Highlighter).
//   - The `lines` attribute is available through Lines() and LineCount().

import (
	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Class-level configuration
// ---------------------------------------------------------------------------

// RichLogDefaultCSS is the DEFAULT_CSS of RichLog (Python's RichLog.DEFAULT_CSS).
const RichLogDefaultCSS = `
    RichLog{
        background: $surface;
        color: $foreground;
        overflow-y: scroll;
        &:focus {
            background-tint: $foreground 5%;
        }
    }
    `

func init() {
	css := RichLogDefaultCSS
	canFocus := true
	RegisterWidgetClass(&RichLog{}, WidgetClassConfig{
		DefaultCSS: &css,
		CanFocus:   &canFocus,
	})
}

// ---------------------------------------------------------------------------
// Deferred render
// ---------------------------------------------------------------------------

// DeferredRender is a renderable awaiting rendering because a write occurred
// before the width was known (Python's DeferredRender).
type DeferredRender struct {
	// Content is the content to render.
	Content any
	// Width is the width to render, or nil to use optimal width.
	Width *int
	// Expand enables expanding content to the widget width.
	Expand bool
	// Shrink enables shrinking content to fit the width.
	Shrink bool
	// ScrollEnd enables automatic scroll to end, or nil for auto_scroll.
	ScrollEnd *bool
}

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

// richLogConfig holds the keyword arguments of RichLog.__init__.
type richLogConfig struct {
	maxLines   *int
	minWidth   int
	wrap       bool
	highlight  bool
	markup     bool
	autoScroll bool
}

// RichLogOption configures a RichLog created with NewRichLog.
type RichLogOption func(*richLogConfig)

// WithRichLogMaxLines sets the maximum number of lines in the log.
func WithRichLogMaxLines(maxLines int) RichLogOption {
	return func(config *richLogConfig) {
		value := maxLines
		config.maxLines = &value
	}
}

// WithRichLogMinWidth sets the width used for writes with no specified width
// (default 78).
func WithRichLogMinWidth(minWidth int) RichLogOption {
	return func(config *richLogConfig) { config.minWidth = minWidth }
}

// WithRichLogWrap enables or disables word wrapping (default false).
func WithRichLogWrap(wrap bool) RichLogOption {
	return func(config *richLogConfig) { config.wrap = wrap }
}

// WithRichLogHighlight enables or disables automatic highlighting.
func WithRichLogHighlight(highlight bool) RichLogOption {
	return func(config *richLogConfig) { config.highlight = highlight }
}

// WithRichLogMarkup enables or disables Rich console markup for strings.
func WithRichLogMarkup(markup bool) RichLogOption {
	return func(config *richLogConfig) { config.markup = markup }
}

// WithRichLogAutoScroll enables or disables automatic scrolling to the end.
func WithRichLogAutoScroll(autoScroll bool) RichLogOption {
	return func(config *richLogConfig) { config.autoScroll = autoScroll }
}

// richLogWriteConfig holds the options of RichLog.write.
type richLogWriteConfig struct {
	width     *int
	expand    bool
	shrink    bool
	scrollEnd *bool
	animate   bool
}

// RichLogWriteOption configures RichLog.Write (the keyword arguments of
// RichLog.write).
type RichLogWriteOption func(*richLogWriteConfig)

// WithRichLogWriteWidth sets the width to render at. If specified, expand and
// shrink are ignored.
func WithRichLogWriteWidth(width int) RichLogWriteOption {
	return func(config *richLogWriteConfig) {
		value := width
		config.width = &value
	}
}

// WithRichLogWriteExpand permits expanding of content to the width of the
// content region (default false).
func WithRichLogWriteExpand(expand bool) RichLogWriteOption {
	return func(config *richLogWriteConfig) { config.expand = expand }
}

// WithRichLogWriteShrink permits shrinking content to fit the content region
// (default true).
func WithRichLogWriteShrink(shrink bool) RichLogWriteOption {
	return func(config *richLogWriteConfig) { config.shrink = shrink }
}

// WithRichLogWriteScrollEnd enables or disables automatic scroll to end for
// this write.
func WithRichLogWriteScrollEnd(scrollEnd bool) RichLogWriteOption {
	return func(config *richLogWriteConfig) {
		value := scrollEnd
		config.scrollEnd = &value
	}
}

// WithRichLogWriteAnimate enables animation when the log scrolls.
func WithRichLogWriteAnimate(animate bool) RichLogWriteOption {
	return func(config *richLogWriteConfig) { config.animate = animate }
}

// ---------------------------------------------------------------------------
// RichLog
// ---------------------------------------------------------------------------

// richLogLineCacheKey is the cache key of a rendered RichLog line.
type richLogLineCacheKey struct {
	y       int
	scrollX int
	width   int
	widest  int
}

// RichLog is a widget for logging Rich renderables and text (Python's
// RichLog).
type RichLog struct {
	ScrollView

	// Highlighter is the Rich highlighter used when Highlight is true.
	Highlighter rich.Highlighter

	maxLinesReactive   *txreactive.Reactive[widgetOptInt]
	minWidthReactive   *txreactive.Reactive[int]
	wrapReactive       *txreactive.Reactive[bool]
	highlightReactive  *txreactive.Reactive[bool]
	markupReactive     *txreactive.Reactive[bool]
	autoScrollReactive *txreactive.Reactive[bool]

	lines           []*txrender.Strip
	startLine       int
	lineCache       *txpycompat.LRUCache[richLogLineCacheKey, *txrender.Strip]
	deferredRenders []DeferredRender
	widestLineWidth int
	sizeKnown       bool
}

// NewRichLog creates a RichLog widget.
//
// Arguments may be RichLogOption values (WithRichLogMaxLines,
// WithRichLogMinWidth, WithRichLogWrap, WithRichLogHighlight,
// WithRichLogMarkup, WithRichLogAutoScroll) or WidgetOption values.
func NewRichLog(options ...any) *RichLog {
	log := &RichLog{}
	log.initRichLog(log, options...)
	return log
}

// Init initializes the embedded RichLog for a type that embeds it (Python's
// RichLog.__init__ hook for subclasses).
func (r *RichLog) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	r.initRichLog(owner, widgetOptionsAny(options)...)
}

// initRichLog initialises a RichLog (or a type embedding it).
func (r *RichLog) initRichLog(owner any, options ...any) {
	config := richLogConfig{minWidth: 78, autoScroll: true}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case RichLogOption:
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
	r.Widget.Init(owner, widgetOptions...)

	r.lines = []*txrender.Strip{}
	r.lineCache = txpycompat.NewLRUCache[richLogLineCacheKey, *txrender.Strip](1024)
	r.deferredRenders = []DeferredRender{}
	r.Highlighter = rich.NewReprHighlighter()

	r.maxLinesReactive = txreactive.NewVar(widgetOptInt{})
	r.minWidthReactive = txreactive.NewVar(78)
	r.wrapReactive = txreactive.NewVar(false)
	r.highlightReactive = txreactive.NewVar(false)
	r.markupReactive = txreactive.NewVar(false)
	r.autoScrollReactive = txreactive.NewVar(true)
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = r.maxLinesReactive.Bind(host, "max_lines")
		_ = r.minWidthReactive.Bind(host, "min_width")
		_ = r.wrapReactive.Bind(host, "wrap")
		_ = r.highlightReactive.Bind(host, "highlight")
		_ = r.markupReactive.Bind(host, "markup")
		_ = r.autoScrollReactive.Bind(host, "auto_scroll")
	}
	if config.maxLines != nil {
		_ = r.SetMaxLines(config.maxLines)
	}
	_ = r.SetMinWidth(config.minWidth)
	_ = r.SetWrap(config.wrap)
	_ = r.SetHighlight(config.highlight)
	_ = r.SetMarkup(config.markup)
	_ = r.SetAutoScroll(config.autoScroll)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (r *RichLog) DOMCSSTypeName() string { return "RichLog" }

// PostRegister defers the RichLog pump until the screen pump has processed
// its startup messages.
func (r *RichLog) PostRegister(app any) {
	r.Widget.PostRegister(app)
	_, _ = listViewPostRegisterMount(r, app)
}

// OnCompose composes and mounts any children of the RichLog.
func (r *RichLog) OnCompose(event *Compose) {
	widgetComposeDirect(r, event)
}

// DOMDefaultCSS returns the DEFAULT_CSS of RichLog.
func (r *RichLog) DOMDefaultCSS() string { return RichLogDefaultCSS }

// DOMCanFocus returns can_focus=True.
func (r *RichLog) DOMCanFocus() bool { return true }

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// MaxLines returns the maximum number of lines in the log, or nil for no
// maximum (Python's max_lines var).
func (r *RichLog) MaxLines() *int {
	if r == nil || r.maxLinesReactive == nil {
		return nil
	}
	return r.maxLinesReactive.Get().pointer()
}

// SetMaxLines sets the maximum number of lines in the log.
func (r *RichLog) SetMaxLines(maxLines *int) error {
	if r == nil || r.maxLinesReactive == nil {
		return nil
	}
	return r.maxLinesReactive.Set(widgetOptIntOfPtr(maxLines))
}

// MaxLinesReactive returns the bound max_lines reactive descriptor.
func (r *RichLog) MaxLinesReactive() *txreactive.Reactive[widgetOptInt] { return r.maxLinesReactive }

// MinWidth returns the minimum width of renderables (Python's min_width var).
func (r *RichLog) MinWidth() int {
	if r == nil || r.minWidthReactive == nil {
		return 0
	}
	return r.minWidthReactive.Get()
}

// SetMinWidth sets the minimum width of renderables.
func (r *RichLog) SetMinWidth(minWidth int) error {
	if r == nil || r.minWidthReactive == nil {
		return nil
	}
	return r.minWidthReactive.Set(minWidth)
}

// MinWidthReactive returns the bound min_width reactive descriptor.
func (r *RichLog) MinWidthReactive() *txreactive.Reactive[int] { return r.minWidthReactive }

// Wrap reports whether word wrapping is enabled (Python's wrap var).
func (r *RichLog) Wrap() bool {
	if r == nil || r.wrapReactive == nil {
		return false
	}
	return r.wrapReactive.Get()
}

// SetWrap enables or disables word wrapping.
func (r *RichLog) SetWrap(wrap bool) error {
	if r == nil || r.wrapReactive == nil {
		return nil
	}
	return r.wrapReactive.Set(wrap)
}

// WrapReactive returns the bound wrap reactive descriptor.
func (r *RichLog) WrapReactive() *txreactive.Reactive[bool] { return r.wrapReactive }

// Highlight reports whether automatic highlighting is enabled (Python's
// highlight var).
func (r *RichLog) Highlight() bool {
	if r == nil || r.highlightReactive == nil {
		return false
	}
	return r.highlightReactive.Get()
}

// SetHighlight enables or disables automatic highlighting.
func (r *RichLog) SetHighlight(highlight bool) error {
	if r == nil || r.highlightReactive == nil {
		return nil
	}
	return r.highlightReactive.Set(highlight)
}

// HighlightReactive returns the bound highlight reactive descriptor.
func (r *RichLog) HighlightReactive() *txreactive.Reactive[bool] { return r.highlightReactive }

// Markup reports whether Rich console markup is applied to strings (Python's
// markup var).
func (r *RichLog) Markup() bool {
	if r == nil || r.markupReactive == nil {
		return false
	}
	return r.markupReactive.Get()
}

// SetMarkup enables or disables Rich console markup.
func (r *RichLog) SetMarkup(markup bool) error {
	if r == nil || r.markupReactive == nil {
		return nil
	}
	return r.markupReactive.Set(markup)
}

// MarkupReactive returns the bound markup reactive descriptor.
func (r *RichLog) MarkupReactive() *txreactive.Reactive[bool] { return r.markupReactive }

// AutoScroll reports whether the log automatically scrolls to the end on
// write (Python's auto_scroll var).
func (r *RichLog) AutoScroll() bool {
	if r == nil || r.autoScrollReactive == nil {
		return false
	}
	return r.autoScrollReactive.Get()
}

// SetAutoScroll enables or disables automatic scrolling.
func (r *RichLog) SetAutoScroll(autoScroll bool) error {
	if r == nil || r.autoScrollReactive == nil {
		return nil
	}
	return r.autoScrollReactive.Set(autoScroll)
}

// AutoScrollReactive returns the bound auto_scroll reactive descriptor.
func (r *RichLog) AutoScrollReactive() *txreactive.Reactive[bool] { return r.autoScrollReactive }

// ---------------------------------------------------------------------------
// Lifecycle and rendering hooks
// ---------------------------------------------------------------------------

// NotifyStyleUpdate clears the line cache when styles change (Python's
// notify_style_update).
func (r *RichLog) NotifyStyleUpdate() {
	if r.lineCache != nil {
		r.lineCache.Clear()
	}
	r.Widget.NotifyStyleUpdate()
}

// OnResize renders deferred writes once the size is known (Python's
// on_resize).
func (r *RichLog) OnResize(event *Resize) {
	if event == nil || event.Size.Width == 0 || r.sizeKnown {
		return
	}
	r.sizeKnown = true
	for len(r.deferredRenders) > 0 {
		deferred := r.deferredRenders[0]
		r.deferredRenders = r.deferredRenders[1:]
		config := richLogWriteConfig{
			width:     deferred.Width,
			expand:    deferred.Expand,
			shrink:    deferred.Shrink,
			scrollEnd: deferred.ScrollEnd,
		}
		r.writeInternal(deferred.Content, config)
	}
}

// GetContentWidth returns the content width (Python's get_content_width).
func (r *RichLog) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	if r.sizeKnown {
		return r.VirtualSize().Width
	}
	return container.Width
}

// Lines returns a copy of the lines currently in the log (Python's lines
// attribute).
func (r *RichLog) Lines() []*txrender.Strip {
	if r == nil {
		return nil
	}
	return append([]*txrender.Strip(nil), r.lines...)
}

// LineCount returns the number of lines in the log.
func (r *RichLog) LineCount() int {
	if r == nil {
		return 0
	}
	return len(r.lines)
}

// MakeRenderable makes content renderable (Python's _make_renderable).
func (r *RichLog) MakeRenderable(content any) any {
	if !rich.IsRenderable(content) {
		return rich.NewPretty(content)
	}
	var renderable any
	if text, ok := content.(string); ok {
		if r.Markup() {
			parsed, err := rich.TextFromMarkup(text)
			if err != nil {
				panic(err)
			}
			renderable = parsed
		} else {
			renderable = rich.NewText(text)
		}
		if r.Highlight() && r.Highlighter != nil {
			if highlighted, err := rich.Highlight(r.Highlighter, renderable); err == nil && highlighted != nil {
				renderable = highlighted
			}
		}
	} else {
		renderable = content
	}
	if text, ok := renderable.(*rich.Text); ok && text != nil {
		text.ExpandTabs()
	}
	return renderable
}

// ---------------------------------------------------------------------------
// Writing
// ---------------------------------------------------------------------------

// Write writes a string or a Rich renderable to the bottom of the log
// (Python's write).
//
// Writes made before the size of the RichLog is known are deferred until the
// first resize event.
func (r *RichLog) Write(content any, options ...RichLogWriteOption) *RichLog {
	config := richLogWriteConfig{shrink: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if !r.sizeKnown {
		// The size isn't known yet, so defer all writes to preserve order.
		if text, ok := content.(*rich.Text); ok && text != nil {
			content = text.Copy()
		}
		r.deferredRenders = append(r.deferredRenders, DeferredRender{
			Content:   content,
			Width:     config.width,
			Expand:    config.expand,
			Shrink:    config.shrink,
			ScrollEnd: config.scrollEnd,
		})
		return r
	}
	return r.writeInternal(content, config)
}

// writeInternal writes content once the size is known.
func (r *RichLog) writeInternal(content any, config richLogWriteConfig) *RichLog {
	renderable := r.MakeRenderable(content)
	autoScroll := r.AutoScroll()
	if config.scrollEnd != nil {
		autoScroll = *config.scrollEnd
	}

	console := r.Console()
	if console == nil {
		logFallbackConsoleOnce.Do(func() {
			logFallbackConsole = rich.NewConsole()
			logFallbackConsole.SetWidth(80)
		})
		console = logFallbackConsole
	}
	renderOptions := console.Options()

	if _, isText := renderable.(*rich.Text); isText && !r.Wrap() {
		overflow := rich.OverflowIgnore
		noWrap := true
		renderOptions = renderOptions.Update(
			rich.WithOptionsOverflow(&overflow),
			rich.WithOptionsNoWrap(&noWrap),
		)
	}

	var renderWidth int
	if config.width != nil {
		// Use the width specified by the caller.
		renderWidth = *config.width
	} else {
		// Compute the width based on available information.
		renderableWidth := rich.MeasureRenderables(console, renderOptions, renderable).Maximum
		renderWidth = renderableWidth
		scrollableContentWidth := r.ScrollableContentRegion().Width
		if config.expand && renderableWidth < scrollableContentWidth {
			if renderableWidth > scrollableContentWidth {
				renderWidth = renderableWidth
			} else {
				renderWidth = scrollableContentWidth
			}
		}
		if config.shrink && renderableWidth > scrollableContentWidth {
			if renderableWidth < scrollableContentWidth {
				renderWidth = renderableWidth
			} else {
				renderWidth = scrollableContentWidth
			}
		}
		if minWidth := r.MinWidth(); renderWidth < minWidth {
			renderWidth = minWidth
		}
	}

	renderOptions = renderOptions.UpdateWidth(renderWidth)

	// Render into (possibly) wrapped lines.
	segments := console.Render(renderable, &renderOptions)
	lines := rich.SplitLines(segments)

	if len(lines) == 0 {
		if renderWidth > r.widestLineWidth {
			r.widestLineWidth = renderWidth
		}
		r.lines = append(r.lines, txrender.StripBlank(renderWidth))
	} else {
		strips := txrender.StripsFromLines(lines)
		for index, strip := range strips {
			strips[index] = strip.AdjustCellLength(renderWidth)
		}
		r.lines = append(r.lines, strips...)

		if maxLines := r.MaxLines(); maxLines != nil && len(r.lines) > *maxLines {
			r.startLine += len(r.lines) - *maxLines
			r.Refresh()
			if *maxLines == 0 {
				// Python's self.lines[-0:] keeps every line.
			} else {
				r.lines = r.lines[len(r.lines)-*maxLines:]
			}
		}

		// Compute the width after wrapping and trimming.
		widest := 0
		for _, line := range lines {
			width := 0
			for _, segment := range line {
				width += segment.CellLength()
			}
			if width > widest {
				widest = width
			}
		}
		if widest > r.widestLineWidth {
			r.widestLineWidth = widest
		}
	}

	// Update the virtual size.
	_ = r.SetVirtualSize(txgeom.Size{Width: r.widestLineWidth, Height: len(r.lines)})

	if autoScroll {
		r.ScrollEnd(WithScrollAnimate(config.animate), WithScrollImmediate(false), WithScrollXAxis(false))
	}
	return r
}

// Clear clears the text log (Python's clear).
func (r *RichLog) Clear() *RichLog {
	r.lines = []*txrender.Strip{}
	r.lineCache.Clear()
	r.startLine = 0
	r.widestLineWidth = 0
	r.deferredRenders = nil
	_ = r.SetVirtualSize(txgeom.Size{Width: 0, Height: len(r.lines)})
	r.Refresh()
	return r
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// RenderLine renders a line of the log (Python's render_line).
func (r *RichLog) RenderLine(y int) *txrender.Strip {
	scroll := r.ScrollOffset()
	line := r.renderLineAt(scroll.Y+y, scroll.X, r.ScrollableContentRegion().Width)
	return line.ApplyStyle(r.RichStyle())
}

// renderLineAt renders a cached cropped line (Python's _render_line).
func (r *RichLog) renderLineAt(y, scrollX, width int) *txrender.Strip {
	richStyle := r.RichStyle()
	if y < 0 || y >= len(r.lines) {
		return txrender.StripBlank(width, richStyle)
	}
	key := richLogLineCacheKey{
		y:       y + r.startLine,
		scrollX: scrollX,
		width:   width,
		widest:  r.widestLineWidth,
	}
	if cached, ok := r.lineCache.Get(key); ok {
		return cached
	}
	line := r.lines[y].CropExtend(scrollX, scrollX+width, richStyle)
	r.lineCache.Set(key, line)
	return line
}

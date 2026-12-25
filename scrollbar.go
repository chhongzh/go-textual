package textual

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// ---------------------------------------------------------------------------
// Scrollbar messages
// ---------------------------------------------------------------------------

// ScrollMessage is the base class for all scrollbar messages (Python's
// ScrollMessage, bubble=False).
type ScrollMessage struct {
	Message
}

// NewScrollMessage creates a ScrollMessage.
func NewScrollMessage() *ScrollMessage {
	message := &ScrollMessage{}
	InitMessage(message)
	return message
}

// String returns the Python rich repr, "ScrollMessage()".
func (m *ScrollMessage) String() string { return "ScrollMessage()" }

// ScrollUp is sent when clicking above the handle (Python's ScrollUp,
// verbose=True).
type ScrollUp struct {
	ScrollMessage
}

// NewScrollUp creates a ScrollUp message.
func NewScrollUp() *ScrollUp {
	message := &ScrollUp{}
	InitMessage(message)
	return message
}

// String returns the Python rich repr, "ScrollUp()".
func (m *ScrollUp) String() string { return "ScrollUp()" }

// ScrollDown is sent when clicking below the handle (Python's ScrollDown,
// verbose=True).
type ScrollDown struct {
	ScrollMessage
}

// NewScrollDown creates a ScrollDown message.
func NewScrollDown() *ScrollDown {
	message := &ScrollDown{}
	InitMessage(message)
	return message
}

// String returns the Python rich repr, "ScrollDown()".
func (m *ScrollDown) String() string { return "ScrollDown()" }

// ScrollLeft is sent when clicking left of the handle (Python's ScrollLeft,
// verbose=True).
type ScrollLeft struct {
	ScrollMessage
}

// NewScrollLeft creates a ScrollLeft message.
func NewScrollLeft() *ScrollLeft {
	message := &ScrollLeft{}
	InitMessage(message)
	return message
}

// String returns the Python rich repr, "ScrollLeft()".
func (m *ScrollLeft) String() string { return "ScrollLeft()" }

// ScrollRight is sent when clicking right of the handle (Python's ScrollRight,
// verbose=True).
type ScrollRight struct {
	ScrollMessage
}

// NewScrollRight creates a ScrollRight message.
func NewScrollRight() *ScrollRight {
	message := &ScrollRight{}
	InitMessage(message)
	return message
}

// String returns the Python rich repr, "ScrollRight()".
func (m *ScrollRight) String() string { return "ScrollRight()" }

// ScrollTo is sent when clicking and dragging the handle (Python's ScrollTo,
// verbose=True).
type ScrollTo struct {
	ScrollMessage
	// X is the new horizontal scroll position, or nil if unchanged.
	X *float64
	// Y is the new vertical scroll position, or nil if unchanged.
	Y *float64
	// Animate indicates whether the scroll should be animated.
	Animate bool
}

// NewScrollTo creates a ScrollTo message. animate defaults to true when
// omitted (Python: animate=True).
func NewScrollTo(x, y *float64, animate ...bool) *ScrollTo {
	shouldAnimate := true
	if len(animate) > 0 {
		shouldAnimate = animate[0]
	}
	message := &ScrollTo{X: x, Y: y, Animate: shouldAnimate}
	InitMessage(message)
	return message
}

// scrollbarNoneLiteral is Python's repr of a missing value.
const scrollbarNoneLiteral = "None"

// Repr returns the Python rich repr of the message, e.g.
// "ScrollTo(x=1.0, animate=False)".
func (m *ScrollTo) Repr() string {
	if m == nil {
		return scrollbarNoneLiteral
	}
	parts := make([]string, 0, 3)
	if m.X != nil {
		parts = append(parts, "x="+txcolor.ColorPyFloatStr(*m.X))
	}
	if m.Y != nil {
		parts = append(parts, "y="+txcolor.ColorPyFloatStr(*m.Y))
	}
	if !m.Animate {
		parts = append(parts, "animate=False")
	}
	return "ScrollTo(" + strings.Join(parts, ", ") + ")"
}

// String returns the Python rich repr of the message.
func (m *ScrollTo) String() string { return m.Repr() }

func init() {
	// Class metadata for the scrollbar messages (Python:
	// ScrollMessage(Message, bubble=False), ScrollUp(ScrollMessage,
	// verbose=True), ...). Note that Python's __init_subclass__ resets bubble to
	// its default (True) on subclasses that do not pass bubble=False, so the
	// subclasses bubble.
	RegisterMessageMeta(&ScrollMessage{}, MessageMeta{Bubble: false})
	RegisterMessageMeta(&ScrollUp{}, MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta(&ScrollDown{}, MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta(&ScrollLeft{}, MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta(&ScrollRight{}, MessageMeta{Bubble: true, Verbose: true})
	RegisterMessageMeta(&ScrollTo{}, MessageMeta{Bubble: true, Verbose: true})
}

// ---------------------------------------------------------------------------
// ScrollBarRender
// ---------------------------------------------------------------------------

// ScrollBarRenderVerticalBars are the glyphs used for vertical scrollbar ends,
// for smoother display (Python: ScrollBarRender.VERTICAL_BARS).
var ScrollBarRenderVerticalBars = []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", " "}

// ScrollBarRenderHorizontalBars are the glyphs used for horizontal scrollbar
// ends (Python: ScrollBarRender.HORIZONTAL_BARS).
var ScrollBarRenderHorizontalBars = []string{"▉", "▊", "▋", "▌", "▍", "▎", "▏", " "}

// ScrollBarRenderBlankGlyph is the glyph used for the main body of the
// scrollbar (Python: ScrollBarRender.BLANK_GLYPH).
const ScrollBarRenderBlankGlyph = " "

// ScrollBarRender renders a scrollbar (Python's ScrollBarRender).
type ScrollBarRender struct {
	// VirtualSize is the total size of the scrollable content.
	VirtualSize int
	// WindowSize is the size of the visible window.
	WindowSize int
	// Position is the scroll position.
	Position float64
	// Thickness is the scrollbar thickness in cells.
	Thickness int
	// Vertical indicates a vertical scrollbar (horizontal when false).
	Vertical bool
	// Style is the scrollbar style (a Rich style or style definition string).
	Style any
}

// ScrollBarRenderOption configures a ScrollBarRender created with
// NewScrollBarRender.
type ScrollBarRenderOption func(*ScrollBarRender)

// WithScrollBarRenderVirtualSize sets the virtual size (default 100).
func WithScrollBarRenderVirtualSize(virtualSize int) ScrollBarRenderOption {
	return func(render *ScrollBarRender) { render.VirtualSize = virtualSize }
}

// WithScrollBarRenderWindowSize sets the window size (default 0).
func WithScrollBarRenderWindowSize(windowSize int) ScrollBarRenderOption {
	return func(render *ScrollBarRender) { render.WindowSize = windowSize }
}

// WithScrollBarRenderPosition sets the scroll position (default 0).
func WithScrollBarRenderPosition(position float64) ScrollBarRenderOption {
	return func(render *ScrollBarRender) { render.Position = position }
}

// WithScrollBarRenderThickness sets the scrollbar thickness (default 1).
func WithScrollBarRenderThickness(thickness int) ScrollBarRenderOption {
	return func(render *ScrollBarRender) { render.Thickness = thickness }
}

// WithScrollBarRenderVertical sets whether the scrollbar is vertical (default
// true).
func WithScrollBarRenderVertical(vertical bool) ScrollBarRenderOption {
	return func(render *ScrollBarRender) { render.Vertical = vertical }
}

// WithScrollBarRenderStyle sets the scrollbar style (default
// "bright_magenta on #555555").
func WithScrollBarRenderStyle(style any) ScrollBarRenderOption {
	return func(render *ScrollBarRender) { render.Style = style }
}

// NewScrollBarRender creates a ScrollBarRender with Python's defaults:
// virtual_size=100, window_size=0, position=0, thickness=1, vertical=true and
// style="bright_magenta on #555555".
func NewScrollBarRender(options ...ScrollBarRenderOption) *ScrollBarRender {
	render := &ScrollBarRender{
		VirtualSize: 100,
		WindowSize:  0,
		Position:    0,
		Thickness:   1,
		Vertical:    true,
		Style:       "bright_magenta on #555555",
	}
	for _, option := range options {
		if option != nil {
			option(render)
		}
	}
	return render
}

// ScrollBarBarConfig holds the arguments of ScrollBarRender.render_bar
// (Python's render_bar keyword arguments and defaults).
type ScrollBarBarConfig struct {
	Size        int
	VirtualSize float64
	WindowSize  float64
	Position    float64
	Thickness   int
	Vertical    bool
	BackColor   richcolor.Color
	BarColor    richcolor.Color
}

// ScrollBarBarOption configures ScrollBarRenderBar.
type ScrollBarBarOption func(*ScrollBarBarConfig)

// DefaultScrollBarBarConfig returns the defaults of
// ScrollBarRender.render_bar: size=25, virtual_size=50, window_size=20,
// position=0, thickness=1, vertical=true, back_color=Color.parse("#555555"),
// bar_color=Color.parse("bright_magenta").
func DefaultScrollBarBarConfig() ScrollBarBarConfig {
	backColor, _ := richcolor.ParseColor("#555555")
	barColor, _ := richcolor.ParseColor("bright_magenta")
	return ScrollBarBarConfig{
		Size:        25,
		VirtualSize: 50,
		WindowSize:  20,
		Position:    0,
		Thickness:   1,
		Vertical:    true,
		BackColor:   backColor,
		BarColor:    barColor,
	}
}

// WithScrollBarBarSize sets the size of the bar (default 25).
func WithScrollBarBarSize(size int) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.Size = size }
}

// WithScrollBarBarVirtualSize sets the virtual size (default 50).
func WithScrollBarBarVirtualSize(virtualSize float64) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.VirtualSize = virtualSize }
}

// WithScrollBarBarWindowSize sets the window size (default 20).
func WithScrollBarBarWindowSize(windowSize float64) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.WindowSize = windowSize }
}

// WithScrollBarBarPosition sets the scroll position (default 0).
func WithScrollBarBarPosition(position float64) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.Position = position }
}

// WithScrollBarBarThickness sets the thickness (default 1).
func WithScrollBarBarThickness(thickness int) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.Thickness = thickness }
}

// WithScrollBarBarVertical sets whether the bar is vertical (default true).
func WithScrollBarBarVertical(vertical bool) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.Vertical = vertical }
}

// WithScrollBarBarBackColor sets the background (track) color.
func WithScrollBarBarBackColor(color richcolor.Color) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.BackColor = color }
}

// WithScrollBarBarBarColor sets the bar (thumb) color.
func WithScrollBarBarBarColor(color richcolor.Color) ScrollBarBarOption {
	return func(config *ScrollBarBarConfig) { config.BarColor = color }
}

// pyDivMod returns Python's divmod for a non-negative dividend and a positive
// divisor.
func pyDivMod(dividend, divisor int) (int, int) {
	quotient := dividend / divisor
	remainder := dividend % divisor
	if remainder < 0 {
		remainder += divisor
		quotient--
	}
	return quotient, remainder
}

// pySliceAssign performs Python list slice assignment segments[start:end] =
// replacement (step 1), including list growth/shrinking.
func pySliceAssign(segments []richcore.Segment, start, end int, replacement []richcore.Segment) []richcore.Segment {
	length := len(segments)
	if start < 0 {
		start += length
		if start < 0 {
			start = 0
		}
	}
	if start > length {
		start = length
	}
	if end < 0 {
		end += length
		if end < 0 {
			end = 0
		}
	}
	if end > length {
		end = length
	}
	if end < start {
		end = start
	}
	result := make([]richcore.Segment, 0, start+len(replacement)+(length-end))
	result = append(result, segments[:start]...)
	result = append(result, replacement...)
	result = append(result, segments[end:]...)
	return result
}

// scrollBarRepeated returns a slice containing count copies of segment.
func scrollBarRepeated(segment richcore.Segment, count int) []richcore.Segment {
	if count <= 0 {
		return nil
	}
	result := make([]richcore.Segment, count)
	for index := range result {
		result[index] = segment
	}
	return result
}

// scrollBarStylePtr returns a pointer to style.
func scrollBarStylePtr(style richstyle.Style) *richstyle.Style { return &style }

// ScrollBarRenderBar renders a scrollbar as segments (Python's
// ScrollBarRender.render_bar classmethod).
//
// For a vertical scrollbar it returns a *richcore.Segments with NewLines=true; for
// a horizontal scrollbar NewLines=false and the bar is repeated thickness
// times, each followed by a newline segment.
func ScrollBarRenderBar(options ...ScrollBarBarOption) *richcore.Segments {
	config := DefaultScrollBarBarConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return scrollBarRenderBarConfig(config)
}

// RenderBar renders a scrollbar (Python's ScrollBarRender.render_bar
// classmethod, accessible on an instance). Like the Python classmethod it
// always starts from the classmethod defaults; pass options to override them.
func (r *ScrollBarRender) RenderBar(options ...ScrollBarBarOption) *richcore.Segments {
	return ScrollBarRenderBar(options...)
}

// scrollBarRenderBarConfig implements ScrollBarRender.render_bar.
func scrollBarRenderBarConfig(config ScrollBarBarConfig) *richcore.Segments {
	bars := ScrollBarRenderVerticalBars
	if !config.Vertical {
		bars = ScrollBarRenderHorizontalBars
	}
	back := config.BackColor
	widthThickness := 1
	if config.Vertical {
		widthThickness = config.Thickness
	}
	if widthThickness < 0 {
		// Python's str * negative is "", not an error.
		widthThickness = 0
	}
	blank := strings.Repeat(ScrollBarRenderBlankGlyph, widthThickness)
	foregroundMeta := map[string]any{"@mouse.down": "grab"}
	size := config.Size

	var segments []richcore.Segment
	if config.WindowSize != 0 && size != 0 && config.VirtualSize != 0 &&
		float64(size) != config.VirtualSize {
		segments = scrollBarRenderThumbSegments(config, bars, blank, foregroundMeta, size, widthThickness)
	} else {
		style := richstyle.NewStyle(richstyle.WithBgcolor(back))
		segments = scrollBarRepeated(richcore.Segment{Text: blank, Style: scrollBarStylePtr(style)}, size)
	}

	if config.Vertical {
		return richcore.NewSegments(segments, true)
	}
	combined := append(append([]richcore.Segment(nil), segments...), richcore.SegmentLine())
	result := make([]richcore.Segment, 0, len(combined)*config.Thickness)
	for index := 0; index < config.Thickness; index++ {
		result = append(result, combined...)
	}
	return richcore.NewSegments(result, false)
}

// scrollBarRenderThumbSegments renders the thumb, bar ends and background for
// a non-empty scrollbar track.
func scrollBarRenderThumbSegments(
	config ScrollBarBarConfig,
	bars []string,
	blank string,
	foregroundMeta map[string]any,
	size, widthThickness int,
) []richcore.Segment {
	back := config.BackColor
	bar := config.BarColor
	lenBars := len(bars)

	barRatio := config.VirtualSize / float64(size)
	thumbSize := math.Max(1, config.WindowSize/barRatio)
	denominator := config.VirtualSize - config.WindowSize
	if denominator == 0 {
		// Python raises ZeroDivisionError here.
		panic("float division by zero")
	}
	positionRatio := config.Position / denominator
	position := (float64(size) - thumbSize) * positionRatio

	start := int(position * float64(lenBars))
	end := start + int(math.Ceil(thumbSize*float64(lenBars)))

	startNonNegative := start
	if startNonNegative < 0 {
		startNonNegative = 0
	}
	endNonNegative := end
	if endNonNegative < 0 {
		endNonNegative = 0
	}
	startIndex, startBar := pyDivMod(startNonNegative, lenBars)
	endIndex, endBar := pyDivMod(endNonNegative, lenBars)

	upperBack := richcore.Segment{
		Text: blank,
		Style: scrollBarStylePtr(richstyle.NewStyle(
			richstyle.WithBgcolor(back),
			richstyle.WithMeta(map[string]any{"@mouse.down": "scroll_up"}),
		)),
	}
	lowerBack := richcore.Segment{
		Text: blank,
		Style: scrollBarStylePtr(richstyle.NewStyle(
			richstyle.WithBgcolor(back),
			richstyle.WithMeta(map[string]any{"@mouse.down": "scroll_down"}),
		)),
	}

	segments := scrollBarRepeated(upperBack, size)
	if lowerCount := size - endIndex; lowerCount > 0 {
		segments = pySliceAssign(segments, endIndex, len(segments), scrollBarRepeated(lowerBack, lowerCount))
	}

	barSegment := richcore.Segment{
		Text: blank,
		Style: scrollBarStylePtr(richstyle.NewStyle(
			richstyle.WithColor(bar),
			richstyle.WithReverse(true),
			richstyle.WithMeta(foregroundMeta),
		)),
	}
	if barCount := endIndex - startIndex; barCount > 0 {
		segments = pySliceAssign(segments, startIndex, endIndex, scrollBarRepeated(barSegment, barCount))
	}

	// Apply the smaller bar characters to head and tail of scrollbar for
	// more "granularity".
	if startIndex < len(segments) {
		barCharacter := bars[lenBars-1-startBar]
		if barCharacter != " " {
			var style richstyle.Style
			if config.Vertical {
				style = richstyle.NewStyle(
					richstyle.WithBgcolor(back),
					richstyle.WithColor(bar),
					richstyle.WithMeta(foregroundMeta),
				)
			} else {
				style = richstyle.NewStyle(
					richstyle.WithBgcolor(back),
					richstyle.WithColor(bar),
					richstyle.WithReverse(true),
					richstyle.WithMeta(foregroundMeta),
				)
			}
			segments[startIndex] = richcore.Segment{
				Text:  strings.Repeat(barCharacter, widthThickness),
				Style: scrollBarStylePtr(style),
			}
		}
	}
	if endIndex < len(segments) {
		barCharacter := bars[lenBars-1-endBar]
		if barCharacter != " " {
			var style richstyle.Style
			if config.Vertical {
				style = richstyle.NewStyle(
					richstyle.WithBgcolor(back),
					richstyle.WithColor(bar),
					richstyle.WithReverse(true),
					richstyle.WithMeta(foregroundMeta),
				)
			} else {
				style = richstyle.NewStyle(
					richstyle.WithBgcolor(back),
					richstyle.WithColor(bar),
					richstyle.WithMeta(foregroundMeta),
				)
			}
			segments[endIndex] = richcore.Segment{
				Text:  strings.Repeat(barCharacter, widthThickness),
				Style: scrollBarStylePtr(style),
			}
		}
	}
	return segments
}

// Render renders the scrollbar (Python's ScrollBarRender.__rich_console__).
func (r *ScrollBarRender) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	if r == nil {
		return nil
	}
	width, height := 0, 0
	if console != nil {
		width = console.Width()
		height = console.Height()
	}
	var size, thickness int
	if r.Vertical {
		size = height
		if options.Height != nil && *options.Height != 0 {
			size = *options.Height
		}
		thickness = width
		if options.MaxWidth != 0 {
			thickness = options.MaxWidth
		}
	} else {
		size = width
		if options.MaxWidth != 0 {
			size = options.MaxWidth
		}
		thickness = height
		if options.Height != nil && *options.Height != 0 {
			thickness = *options.Height
		}
	}

	style := scrollBarResolveStyle(console, r.Style)
	backColor, _ := richcolor.ParseColor("#555555")
	if style.Bgcolor != nil {
		backColor = *style.Bgcolor
	}
	barColor, _ := richcolor.ParseColor("bright_magenta")
	if style.Color != nil {
		barColor = *style.Color
	}

	bar := ScrollBarRenderBar(
		WithScrollBarBarSize(size),
		WithScrollBarBarVirtualSize(float64(r.VirtualSize)),
		WithScrollBarBarWindowSize(float64(r.WindowSize)),
		WithScrollBarBarPosition(r.Position),
		WithScrollBarBarThickness(thickness),
		WithScrollBarBarVertical(r.Vertical),
		WithScrollBarBarBackColor(backColor),
		WithScrollBarBarBarColor(barColor),
	)
	return bar.Render(console, options)
}

// scrollBarResolveStyle resolves a style value with a console.
func scrollBarResolveStyle(console richcore.Console, style any) richstyle.Style {
	if console != nil {
		return console.GetStyle(style)
	}
	switch typed := style.(type) {
	case richstyle.Style:
		return typed
	case *richstyle.Style:
		if typed != nil {
			return *typed
		}
	case string:
		if parsed, err := richstyle.ParseStyle(typed); err == nil {
			return parsed
		}
	}
	return richstyle.Style{}
}

// ---------------------------------------------------------------------------
// ScrollBar rendering factory
// ---------------------------------------------------------------------------

// ScrollBarRenderConfig holds the arguments used to construct a scrollbar
// renderable. It is the Go counterpart of the keyword arguments accepted by
// Python's ScrollBar.renderer (a ScrollBarRender class or subclass).
type ScrollBarRenderConfig struct {
	VirtualSize int
	WindowSize  int
	Position    float64
	Thickness   int
	Vertical    bool
	Style       any
}

// ScrollBarRendererFactory builds a scrollbar renderable from a config. It is
// the Go counterpart of Python's ScrollBar.renderer class variable.
type ScrollBarRendererFactory func(config ScrollBarRenderConfig) richgeometry.RenderableType

// DefaultScrollBarRendererFactory creates a *ScrollBarRender from config.
func DefaultScrollBarRendererFactory(config ScrollBarRenderConfig) richgeometry.RenderableType {
	style := config.Style
	if style == nil {
		style = "bright_magenta on #555555"
	}
	return &ScrollBarRender{
		VirtualSize: config.VirtualSize,
		WindowSize:  config.WindowSize,
		Position:    config.Position,
		Thickness:   config.Thickness,
		Vertical:    config.Vertical,
		Style:       style,
	}
}

// ScrollBarDefaultRenderer is the class-level default renderer (Python's
// ScrollBar.renderer = ScrollBarRender). Individual scrollbars may override
// it with their Renderer field.
var ScrollBarDefaultRenderer ScrollBarRendererFactory = DefaultScrollBarRendererFactory

// ---------------------------------------------------------------------------
// ScrollBar
// ---------------------------------------------------------------------------

// ScrollBarDefaultClasses is the DEFAULT_CLASSES of ScrollBar.
const ScrollBarDefaultClasses = "-textual-system"

// scrollBarConfig holds the options accepted by NewScrollBar.
type scrollBarConfig struct {
	vertical  bool
	name      *string
	thickness int
	parent    *MessagePump
}

// ScrollBarOption configures a ScrollBar created with NewScrollBar.
type ScrollBarOption func(*scrollBarConfig)

// WithScrollBarVertical sets whether the scrollbar is vertical (default true).
func WithScrollBarVertical(vertical bool) ScrollBarOption {
	return func(config *scrollBarConfig) { config.vertical = vertical }
}

// WithScrollBarName sets the widget name (Python's name argument, default
// None).
func WithScrollBarName(name string) ScrollBarOption {
	return func(config *scrollBarConfig) {
		value := name
		config.name = &value
	}
}

// WithScrollBarThickness sets the scrollbar thickness (default 1).
func WithScrollBarThickness(thickness int) ScrollBarOption {
	return func(config *scrollBarConfig) { config.thickness = thickness }
}

// WithScrollBarParent sets the parent widget (or message pump) of the
// scrollbar. parent may be a *MessagePump, a *DOMNode or any type embedding
// DOMNode.
func WithScrollBarParent(parent any) ScrollBarOption {
	return func(config *scrollBarConfig) {
		switch typed := parent.(type) {
		case *MessagePump:
			config.parent = typed
		case nil:
			config.parent = nil
		default:
			if node := domNodeOf(parent); node != nil {
				config.parent = &node.MessagePump
			}
		}
	}
}

// ScrollBar is a scrollbar widget (Python's ScrollBar).
type ScrollBar struct {
	Widget

	// Vertical is true for a vertical scrollbar.
	Vertical bool
	// Thickness is the scrollbar thickness in cells.
	Thickness int
	// GrabbedPosition is the scroll position when the scrollbar was grabbed.
	GrabbedPosition float64
	// Renderer builds the scrollbar renderable. When nil,
	// ScrollBarDefaultRenderer is used.
	Renderer ScrollBarRendererFactory

	windowVirtualSize *txreactive.Reactive[int]
	windowSize        *txreactive.Reactive[int]
	position          *txreactive.Reactive[float64]
	mouseOver         *txreactive.Reactive[bool]
	grabbed           *txreactive.Reactive[*txgeom.Offset]
}

// NewScrollBar creates a ScrollBar (Python's ScrollBar(vertical=True,
// name=None, *, thickness=1)).
func NewScrollBar(options ...ScrollBarOption) *ScrollBar {
	config := scrollBarConfig{vertical: true, thickness: 1}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	scrollbar := &ScrollBar{
		Vertical:          config.vertical,
		Thickness:         config.thickness,
		GrabbedPosition:   0,
		windowVirtualSize: txreactive.NewReactive(100),
		windowSize:        txreactive.NewReactive(0),
		position:          txreactive.NewReactive(0.0),
		mouseOver:         txreactive.NewReactive(false),
		grabbed:           txreactive.NewReactive[*txgeom.Offset](nil),
	}
	// Python's validate_position: position has a granularity of 1/8 of a cell.
	scrollbar.position.Validate(func(value float64) float64 {
		return float64(int(value*8)) / 8
	})
	widgetOptions := []WidgetOption{WithClasses(ScrollBarDefaultClasses)}
	if config.name != nil {
		widgetOptions = append(widgetOptions, WithName(*config.name))
	}
	if config.parent != nil {
		widgetOptions = append(widgetOptions, WithWidgetParent(config.parent))
	}
	scrollbar.Init(scrollbar, widgetOptions...)
	bindings := []struct {
		name     string
		reactive interface {
			Bind(txreactive.ReactiveHost, string) error
		}
	}{
		{"window_virtual_size", scrollbar.windowVirtualSize},
		{"window_size", scrollbar.windowSize},
		{"position", scrollbar.position},
		{"mouse_over", scrollbar.mouseOver},
		{"grabbed", scrollbar.grabbed},
	}
	for _, binding := range bindings {
		if err := binding.reactive.Bind(scrollbar, binding.name); err != nil {
			panic(err)
		}
	}
	// Python: self.set_reactive(ScrollBar.auto_links, False)
	if err := scrollbar.SetReactive(scrollbar.AutoLinksReactive(), false); err != nil {
		panic(err)
	}
	return scrollbar
}

// NewVerticalScrollBar creates a vertical ScrollBar.
func NewVerticalScrollBar(options ...ScrollBarOption) *ScrollBar {
	all := append([]ScrollBarOption{WithScrollBarVertical(true)}, options...)
	return NewScrollBar(all...)
}

// NewHorizontalScrollBar creates a horizontal ScrollBar.
func NewHorizontalScrollBar(options ...ScrollBarOption) *ScrollBar {
	all := append([]ScrollBarOption{WithScrollBarVertical(false)}, options...)
	return NewScrollBar(all...)
}

// WindowVirtualSize returns the virtual size reactive (Python's
// window_virtual_size, default 100).
func (s *ScrollBar) WindowVirtualSize() int {
	if s == nil || s.windowVirtualSize == nil {
		return 100
	}
	return s.windowVirtualSize.Get()
}

// SetWindowVirtualSize sets window_virtual_size.
func (s *ScrollBar) SetWindowVirtualSize(value int) error {
	if s == nil || s.windowVirtualSize == nil {
		return nil
	}
	return s.windowVirtualSize.Set(value)
}

// WindowSize returns the window size reactive (Python's window_size, default
// 0).
func (s *ScrollBar) WindowSize() int {
	if s == nil || s.windowSize == nil {
		return 0
	}
	return s.windowSize.Get()
}

// SetWindowSize sets window_size.
func (s *ScrollBar) SetWindowSize(value int) error {
	if s == nil || s.windowSize == nil {
		return nil
	}
	return s.windowSize.Set(value)
}

// Position returns the scroll position reactive (Python's position, default 0).
func (s *ScrollBar) Position() float64 {
	if s == nil || s.position == nil {
		return 0
	}
	return s.position.Get()
}

// SetPosition sets position, validating it to a granularity of 1/8 of a cell
// (Python's validate_position).
func (s *ScrollBar) SetPosition(value float64) error {
	if s == nil || s.position == nil {
		return nil
	}
	return s.position.Set(value)
}

// MouseOver returns whether the mouse is over the scrollbar (Python's
// mouse_over reactive).
func (s *ScrollBar) MouseOver() bool {
	if s == nil || s.mouseOver == nil {
		return false
	}
	return s.mouseOver.Get()
}

// SetMouseOver sets mouse_over.
func (s *ScrollBar) SetMouseOver(value bool) error {
	if s == nil || s.mouseOver == nil {
		return nil
	}
	return s.mouseOver.Set(value)
}

// Grabbed returns the position where the scrollbar was grabbed, or nil
// (Python's grabbed reactive).
func (s *ScrollBar) Grabbed() *txgeom.Offset {
	if s == nil || s.grabbed == nil {
		return nil
	}
	return s.grabbed.Get()
}

// IsGrabbed reports whether the scrollbar is grabbed.
func (s *ScrollBar) IsGrabbed() bool {
	grabbed := s.Grabbed()
	// Python's Offset is falsy at (0, 0), and ScrollBar tests self.grabbed
	// for truthiness.
	return grabbed != nil && (grabbed.X != 0 || grabbed.Y != 0)
}

// SetGrabbed sets the grabbed position.
func (s *ScrollBar) SetGrabbed(value *txgeom.Offset) error {
	if s == nil || s.grabbed == nil {
		return nil
	}
	return s.grabbed.Set(value)
}

// AllowSelect reports that scrollbars contain nothing selectable (Python's
// ALLOW_SELECT = False).
func (s *ScrollBar) AllowSelect() bool { return false }

// ScrollbarFloatRepr formats a float like Python's repr (0 -> "0", 1 -> "1.0").
func scrollbarFloatRepr(value float64) string {
	if value == 0 {
		return "0"
	}
	return txcolor.ColorPyFloatStr(value)
}

// Repr returns the rich repr of the scrollbar (Python's ScrollBar.__rich_repr__
// combined with DOMNode's).
func (s *ScrollBar) Repr() string {
	if s == nil {
		return scrollbarNoneLiteral
	}
	parts := make([]string, 0, 7)
	if s.HasName() {
		parts = append(parts, "name="+txpycompat.StrRepr(s.Name()))
	}
	if s.HasID() {
		parts = append(parts, "id="+txpycompat.StrRepr(s.ID()))
	}
	if classes := s.classNamesSorted(); len(classes) > 0 {
		parts = append(parts, "classes="+txpycompat.StrRepr(strings.Join(classes, " ")))
	}
	parts = append(parts,
		fmt.Sprintf("window_virtual_size=%d", s.WindowVirtualSize()),
		fmt.Sprintf("window_size=%d", s.WindowSize()),
		"position="+scrollbarFloatRepr(s.Position()),
	)
	if s.Thickness > 1 {
		parts = append(parts, fmt.Sprintf("thickness=%d", s.Thickness))
	}
	return "ScrollBar(" + strings.Join(parts, ", ") + ")"
}

// String returns the rich repr of the scrollbar.
func (s *ScrollBar) String() string { return s.Repr() }

// rendererFactory returns the renderer factory to use.
func (s *ScrollBar) rendererFactory() ScrollBarRendererFactory {
	if s.Renderer != nil {
		return s.Renderer
	}
	return ScrollBarDefaultRenderer
}

// Render renders the scrollbar (Python's ScrollBar.render).
func (s *ScrollBar) Render() any {
	parent := s.ParentDOMNode()
	if parent == nil {
		blank, _ := NewBlank(txcolor.Transparent)
		return blank
	}
	styles := parent.Styles()
	var background, color txcolor.Color
	switch {
	case s.IsGrabbed():
		background = styles.ScrollbarBackgroundActive()
		color = styles.ScrollbarColorActive()
	case s.MouseOver():
		background = styles.ScrollbarBackgroundHover()
		color = styles.ScrollbarColorHover()
	default:
		background = styles.ScrollbarBackground()
		color = styles.ScrollbarColor()
	}
	if background.A < 1 {
		baseBackground, _ := parent.BackgroundColors()
		background = baseBackground.Add(background)
	}
	color = background.Add(color)
	scrollbarStyle := richstyle.StyleFromColor(richColorFromTextual(color), richColorFromTextual(background))
	if screen := s.Screen(); screen != nil {
		if screenNode := domNodeOf(screen); screenNode != nil && screenNode.Styles().ScrollbarColor().A == 0 {
			return s.rendererFactory()(ScrollBarRenderConfig{
				VirtualSize: 100,
				WindowSize:  0,
				Position:    0,
				Thickness:   1,
				Vertical:    s.Vertical,
				Style:       scrollbarStyle,
			})
		}
	}
	return s.renderBar(scrollbarStyle)
}

// renderBar gets a renderable for the scrollbar with the given style
// (Python's ScrollBar._render_bar).
func (s *ScrollBar) renderBar(scrollbarStyle richstyle.Style) any {
	virtualSize := s.WindowVirtualSize()
	windowSize := s.WindowSize()
	if windowSize >= virtualSize {
		windowSize = 0
	}
	return s.rendererFactory()(ScrollBarRenderConfig{
		VirtualSize: virtualSize,
		WindowSize:  windowSize,
		Position:    s.Position(),
		Thickness:   s.Thickness,
		Vertical:    s.Vertical,
		Style:       scrollbarStyle,
	})
}

// scrollbarApp returns the outer app object for the scrollbar, or nil.
func (s *ScrollBar) scrollbarApp() any {
	app := s.App()
	if app == nil {
		return nil
	}
	return any(app)
}

// scrollbarIsNil reports whether value is nil or a typed nil pointer.
func scrollbarIsNil(value any) bool {
	if value == nil {
		return true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

// scrollbarCaptureMouse calls app.capture_mouse(widget).
func scrollbarCaptureMouse(app any, widget any) bool {
	if app == nil {
		return false
	}
	if host, ok := app.(interface{ CaptureMouse(any) }); ok {
		host.CaptureMouse(widget)
		return true
	}
	method, ok := animatorLookupMethod(app, "CaptureMouse", "capture_mouse")
	if !ok || method.Type().NumIn() != 1 {
		return false
	}
	argument, err := animatorConvertValue(widget, method.Type().In(0))
	if err != nil {
		return false
	}
	_, err = animatorSafeCall(method, []reflect.Value{argument})
	return err == nil
}

// scrollbarAppMouseCaptured returns app.mouse_captured and whether the app
// exposes it.
func scrollbarAppMouseCaptured(app any) (any, bool) {
	if app == nil {
		return nil, false
	}
	if provider, ok := app.(interface{ MouseCaptured() any }); ok {
		return provider.MouseCaptured(), true
	}
	if value, ok := animatorMemberValue(app, "MouseCaptured", "GetMouseCaptured"); ok {
		if !value.IsValid() || !value.CanInterface() {
			return nil, false
		}
		return value.Interface(), true
	}
	return nil, false
}

// captureMouse begins capturing the mouse cursor (Python's
// Widget.capture_mouse).
func (s *ScrollBar) captureMouse() {
	app := s.scrollbarApp()
	if app == nil {
		return
	}
	scrollbarCaptureMouse(app, s)
}

// releaseMouse releases the mouse if this scrollbar holds the capture
// (Python's Widget.release_mouse).
func (s *ScrollBar) releaseMouse() {
	app := s.scrollbarApp()
	if app == nil {
		return
	}
	captured, known := scrollbarAppMouseCaptured(app)
	if known && !querySameNode(captured, s) {
		return
	}
	scrollbarCaptureMouse(app, nil)
}

// scrollbarSupportsSmoothScrolling returns app.supports_smooth_scrolling.
func scrollbarSupportsSmoothScrolling(app any) bool {
	if app == nil {
		return false
	}
	if provider, ok := app.(interface{ SupportsSmoothScrolling() bool }); ok {
		return provider.SupportsSmoothScrolling()
	}
	if value, ok := animatorMemberValue(app, "SupportsSmoothScrolling"); ok && value.IsValid() && value.CanInterface() {
		if supported, ok := value.Interface().(bool); ok {
			return supported
		}
	}
	return false
}

// OnHide hides the scrollbar: releases the mouse when grabbed (Python's
// _on_hide).
func (s *ScrollBar) OnHide(_ *Hide) {
	if s.IsGrabbed() {
		s.releaseMouse()
		_ = s.SetGrabbed(nil)
	}
}

// OnEnter marks the mouse as over the scrollbar (Python's _on_enter).
func (s *ScrollBar) OnEnter(event *Enter) {
	if event != nil && querySameNode(event.Node, s) {
		_ = s.SetMouseOver(true)
	}
}

// OnLeave marks the mouse as no longer over the scrollbar (Python's
// _on_leave).
func (s *ScrollBar) OnLeave(event *Leave) {
	if event != nil && querySameNode(event.Node, s) {
		_ = s.SetMouseOver(false)
	}
}

// ActionScrollDown scrolls vertical scrollbars down and horizontal scrollbars
// right (Python's action_scroll_down).
func (s *ScrollBar) ActionScrollDown() {
	if !s.IsGrabbed() {
		if s.Vertical {
			s.PostMessage(NewScrollDown())
		} else {
			s.PostMessage(NewScrollRight())
		}
	}
}

// ActionScrollUp scrolls vertical scrollbars up and horizontal scrollbars left
// (Python's action_scroll_up).
func (s *ScrollBar) ActionScrollUp() {
	if !s.IsGrabbed() {
		if s.Vertical {
			s.PostMessage(NewScrollUp())
		} else {
			s.PostMessage(NewScrollLeft())
		}
	}
}

// ActionGrab begins capturing the mouse cursor (Python's action_grab).
func (s *ScrollBar) ActionGrab() {
	s.captureMouse()
}

// OnMouseDown stops mouse down events from bubbling (Python's _on_mouse_down).
func (s *ScrollBar) OnMouseDown(event *MouseDown) {
	if event != nil {
		event.Stop()
	}
}

// OnMouseUp releases the mouse and stops the event (Python's _on_mouse_up).
func (s *ScrollBar) OnMouseUp(event *MouseUp) {
	if s.IsGrabbed() {
		s.releaseMouse()
		_ = s.SetGrabbed(nil)
	}
	if event != nil {
		event.Stop()
	}
}

// OnMouseCapture starts dragging the scrollbar (Python's _on_mouse_capture).
func (s *ScrollBar) OnMouseCapture(event *MouseCapture) {
	if event == nil {
		return
	}
	app := s.scrollbarApp()
	animatorCallVoidMethod(app, "RealtimeAnimationBegin", "BeginRealtimeAnimation", "_realtime_animation_begin")
	_ = s.Styles().SetPointer("grabbing")
	if parent := s.ParentDOMNode(); parent != nil {
		animatorCallVoidMethod(domOuterOf(parent), "ReleaseAnchor", "_release_anchor", "release_anchor")
	}
	position := event.MousePosition
	_ = s.SetGrabbed(&position)
	s.GrabbedPosition = s.Position()
}

// OnMouseRelease finishes dragging the scrollbar (Python's _on_mouse_release).
func (s *ScrollBar) OnMouseRelease(event *MouseRelease) {
	app := s.scrollbarApp()
	animatorCallVoidMethod(app, "RealtimeAnimationComplete", "CompleteRealtimeAnimation", "_realtime_animation_complete")
	_ = s.Styles().SetPointer("default")
	_ = s.SetGrabbed(nil)
	if s.Vertical {
		if parent := s.ParentDOMNode(); parent != nil {
			animatorCallVoidMethod(domOuterOf(parent), "CheckAnchor", "_check_anchor", "check_anchor")
		}
	}
	if event != nil {
		event.Stop()
	}
}

// OnMouseMove posts a ScrollTo message while the scrollbar is dragged
// (Python's _on_mouse_move).
func (s *ScrollBar) OnMouseMove(event *MouseMove) {
	if event == nil {
		return
	}
	if grabbed := s.Grabbed(); s.IsGrabbed() && s.WindowSize() != 0 {
		_, _, rawScreenX, rawScreenY := event.rawCoordinates()
		virtualSize := float64(s.WindowVirtualSize())
		windowSize := float64(s.WindowSize())
		var x, y *float64
		if s.Vertical {
			value := s.GrabbedPosition + (rawScreenY-float64(grabbed.Y))*(virtualSize/windowSize)
			y = &value
		} else {
			value := s.GrabbedPosition + (rawScreenX-float64(grabbed.X))*(virtualSize/windowSize)
			x = &value
		}
		animate := !scrollbarSupportsSmoothScrolling(s.scrollbarApp())
		s.PostMessage(NewScrollTo(x, y, animate))
	}
	event.Stop()
}

// OnClick stops click events from bubbling (Python's _on_click).
func (s *ScrollBar) OnClick(event *Click) {
	if event != nil {
		event.Stop()
	}
}

// ---------------------------------------------------------------------------
// ScrollBarCorner
// ---------------------------------------------------------------------------

// ScrollBarCorner fills the gap between horizontal and vertical scrollbars,
// should they both be present (Python's ScrollBarCorner).
type ScrollBarCorner struct {
	Widget
}

// NewScrollBarCorner creates a ScrollBarCorner. Options are Widget options
// (name, id, classes, parent).
func NewScrollBarCorner(options ...WidgetOption) *ScrollBarCorner {
	corner := &ScrollBarCorner{}
	corner.Init(corner, options...)
	return corner
}

// Render renders the corner as a blank filled with the scrollbar corner color
// (Python's ScrollBarCorner.render).
func (c *ScrollBarCorner) Render() any {
	parent := c.ParentDOMNode()
	if parent == nil {
		blank, _ := NewBlank(txcolor.Transparent)
		return blank
	}
	color := parent.Styles().ScrollbarCornerColor()
	blank, err := NewBlank(color)
	if err != nil {
		return nil
	}
	return blank
}

// Compile-time interface checks.
var (
	_ MessageItem         = (*ScrollMessage)(nil)
	_ MessageItem         = (*ScrollUp)(nil)
	_ MessageItem         = (*ScrollDown)(nil)
	_ MessageItem         = (*ScrollLeft)(nil)
	_ MessageItem         = (*ScrollRight)(nil)
	_ MessageItem         = (*ScrollTo)(nil)
	_ richcore.Renderable = (*ScrollBarRender)(nil)
)

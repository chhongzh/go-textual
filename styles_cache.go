package textual

import (
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
)

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txansi "github.com/chhongzh/go-textualize/ansi"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// styles_cache.go is a faithful Go port of textual/_styles_cache.py.
//
// StylesCache is responsible for rendering CSS styles and keeping a cache of
// rendered lines. The render method applies border, outline, and padding set
// in the styles object to widget content.

import (
	"context"
	"fmt"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// BorderLabelInfo is the tuple (Content, Color, Color, Style) passed to
// StylesCache.Render for border titles and subtitles (Python's
// `(Content, Color, Color, Style)` tuple).
type BorderLabelInfo struct {
	// Content is the label content.
	Content *Content
	// Color is the label foreground color.
	Color txcolor.Color
	// Background is the label background color.
	Background txcolor.Color
	// Style is the label style.
	Style Style
}

// StylesCache is responsible for rendering CSS Styles and keeping a cache of
// rendered lines (Python's StylesCache).
type StylesCache struct {
	// mu guards the cache maps. A widget's cache may be invalidated from one
	// message pump goroutine while another reads it during rendering.
	mu          sync.Mutex
	cache       map[int]*txrender.Strip
	dirtyLines  map[int]struct{}
	width       int
	simpleStrip *txrender.Strip
}

// NewStylesCache creates a StylesCache.
func NewStylesCache() *StylesCache {
	return &StylesCache{
		cache:      make(map[int]*txrender.Strip),
		dirtyLines: make(map[int]struct{}),
		width:      1,
	}
}

// SetDirty adds dirty regions (Python's StylesCache.set_dirty). With no
// regions the cache is cleared.
func (c *StylesCache) SetDirty(regions ...txgeom.Region) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(regions) > 0 {
		for _, region := range regions {
			for y := region.Y; y < region.Y+region.Height; y++ {
				c.dirtyLines[y] = struct{}{}
			}
		}
	} else {
		c.clearLocked()
	}
}

// IsDirty checks if a given line is dirty (needs to be rendered again)
// (Python's StylesCache.is_dirty).
func (c *StylesCache) IsDirty(y int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, dirty := c.dirtyLines[y]
	return dirty
}

// Clear clears the styles cache (will cause the content to re-render)
// (Python's StylesCache.clear).
func (c *StylesCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clearLocked()
}

// clearLocked resets the cache; the caller must hold c.mu.
func (c *StylesCache) clearLocked() {
	clear(c.cache)
	clear(c.dirtyLines)
}

// stylesCacheRenderConfig holds the optional keyword arguments of Render.
type stylesCacheRenderConfig struct {
	contentSize *txgeom.Size
	padding     *txgeom.Spacing
	crop        *txgeom.Region
	opacity     float64
	ansiTheme   *rich.TerminalTheme
	nativeANSI  bool
	ctx         context.Context
}

// StylesCacheRenderOption configures StylesCache.Render.
type StylesCacheRenderOption func(*stylesCacheRenderConfig)

// WithStylesCacheContentSize sets the size of the content (Python's
// content_size).
func WithStylesCacheContentSize(size txgeom.Size) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) { config.contentSize = &size }
}

// WithStylesCachePadding overrides the padding from the styles (Python's
// padding).
func WithStylesCachePadding(padding txgeom.Spacing) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) { config.padding = &padding }
}

// WithStylesCacheCrop sets the region to crop to (Python's crop).
func WithStylesCacheCrop(crop txgeom.Region) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) { config.crop = &crop }
}

// WithStylesCacheOpacity sets the widget opacity (Python's opacity).
func WithStylesCacheOpacity(opacity float64) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) { config.opacity = opacity }
}

// WithStylesCacheANSITheme sets the theme for ANSI colors (Python's
// ansi_theme).
func WithStylesCacheANSITheme(theme *rich.TerminalTheme) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) {
		if theme != nil {
			config.ansiTheme = theme
		}
	}
}

// WithStylesCacheNativeANSI sets whether native ANSI colors are used
// (Python's native_ansi).
func WithStylesCacheNativeANSI(native bool) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) { config.nativeANSI = native }
}

// WithStylesCacheContext sets a context used to look up the active app's ANSI
// theme during post-processing (Python's `active_app.get()`).
func WithStylesCacheContext(ctx context.Context) StylesCacheRenderOption {
	return func(config *stylesCacheRenderConfig) { config.ctx = ctx }
}

// RenderWidget renders the content for a widget (Python's
// StylesCache.render_widget).
func (c *StylesCache) RenderWidget(widget any, crop txgeom.Region) ([]*txrender.Strip, error) {
	borderTitle := layoutWidgetBorderTitle(widget)
	borderSubtitle := layoutWidgetBorderSubtitle(widget)
	c.mu.Lock()
	c.simpleStrip = nil
	c.mu.Unlock()

	baseBackground, background := layoutWidgetBackgroundColors(widget)
	styles := layoutWidgetStyles(widget)
	if styles == nil {
		return nil, fmt.Errorf("widget has no styles")
	}
	app := layoutWidgetApp(widget)

	var titleInfo *BorderLabelInfo
	if borderTitle != nil {
		color, bg, style := layoutWidgetTitleStyleInformation(widget, baseBackground)
		titleInfo = &BorderLabelInfo{Content: borderTitle, Color: color, Background: bg, Style: style}
	}
	var subtitleInfo *BorderLabelInfo
	if borderSubtitle != nil {
		color, bg, style := layoutWidgetSubtitleStyleInformation(widget, baseBackground)
		subtitleInfo = &BorderLabelInfo{Content: borderSubtitle, Color: color, Background: bg, Style: style}
	}

	var renderErr error
	renderContentLine := func(y int) *txrender.Strip {
		strip, err := layoutWidgetRenderLine(widget, y)
		if err != nil {
			if renderErr == nil {
				renderErr = err
			}
			return txrender.NewStrip(nil)
		}
		return strip
	}

	strips, err := c.Render(
		styles,
		layoutWidgetRegion(widget).Size(),
		baseBackground,
		background,
		renderContentLine,
		layoutWidgetGetLineFilters(widget),
		titleInfo,
		subtitleInfo,
		WithStylesCacheContentSize(layoutWidgetContentRegion(widget).Size()),
		WithStylesCachePadding(styles.Padding()),
		WithStylesCacheCrop(crop),
		WithStylesCacheOpacity(layoutWidgetOpacity(widget)),
		WithStylesCacheANSITheme(layoutAppANSITheme(app)),
		WithStylesCacheNativeANSI(layoutAppNativeANSIColor(app)),
	)
	if err != nil {
		return nil, err
	}
	if renderErr != nil {
		return nil, renderErr
	}

	if layoutWidgetAutoLinks(widget) {
		hoverStyle := layoutWidgetHoverStyle(widget)
		hoverRich := hoverStyle.RichStyle()
		linkID := hoverRich.LinkID()
		meta := hoverStyle.MetaMap()
		if linkID != "" && len(meta) > 0 {
			if _, hasClick := meta["@click"]; hasClick {
				if linkStyleHover, ok := layoutWidgetLinkStyleHover(widget); ok && !linkStyleHover.IsNull() {
					for index, strip := range strips {
						strips[index] = strip.StyleLinks(linkID, linkStyleHover)
					}
				}
			}
		}
	}

	return strips, nil
}

// Render renders a widget content plus CSS styles (Python's
// StylesCache.render).
func (c *StylesCache) Render(
	styles *txcss.RenderStyles,
	size txgeom.Size,
	baseBackground txcolor.Color,
	background txcolor.Color,
	renderContentLine func(int) *txrender.Strip,
	filters []Filter,
	borderTitle *BorderLabelInfo,
	borderSubtitle *BorderLabelInfo,
	options ...StylesCacheRenderOption,
) ([]*txrender.Strip, error) {
	config := stylesCacheRenderConfig{
		opacity:   1.0,
		ansiTheme: txansi.DefaultTerminalTheme,
	}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if styles == nil {
		return nil, fmt.Errorf("styles is nil")
	}
	contentSize := size
	if config.contentSize != nil {
		contentSize = *config.contentSize
	}
	padding := styles.Padding()
	if config.padding != nil {
		padding = *config.padding
	}
	crop := size.Region()
	if config.crop != nil {
		crop = *config.crop
	}

	width := size.Width
	c.mu.Lock()
	if width != c.width {
		c.clearLocked()
		c.width = width
	}
	c.mu.Unlock()
	strips := make([]*txrender.Strip, 0, max(0, crop.Height))

	for y := crop.Y; y < crop.Y+crop.Height; y++ {
		c.mu.Lock()
		strip, cached := c.cache[y]
		_, dirty := c.dirtyLines[y]
		c.mu.Unlock()
		if dirty || !cached {
			strip = c.renderLineWithContext(
				config.ctx,
				styles,
				y,
				size,
				contentSize,
				padding,
				baseBackground,
				background,
				renderContentLine,
				borderTitle,
				borderSubtitle,
				config.opacity,
				config.ansiTheme,
				config.nativeANSI,
			)
			c.mu.Lock()
			c.cache[y] = strip
			c.mu.Unlock()
		}

		for _, filter := range filters {
			if filter == nil {
				continue
			}
			strip = strip.ApplyFilter(filter, background)
		}

		strips = append(strips, strip)
	}

	c.mu.Lock()
	for y := crop.Y; y < crop.Y+crop.Height; y++ {
		delete(c.dirtyLines, y)
	}
	c.mu.Unlock()

	if x1, x2 := crop.ColumnSpan(); x1 != 0 || x2 != width {
		for index, strip := range strips {
			strips[index] = strip.Crop(x1, x2)
		}
	}

	return strips, nil
}

// stylesCacheInnerOuterCache caches the inner and outer background styles
// (Python's StylesCache.get_inner_outer @lru_cache(1024)).
var stylesCacheInnerOuterCache = txpycompat.NewLRUCache[[2]txcolor.Color, [2]Style](1024)

// GetInnerOuter gets inner and outer background styles (Python's
// StylesCache.get_inner_outer).
func (c *StylesCache) GetInnerOuter(baseBackground txcolor.Color, background txcolor.Color) (Style, Style) {
	key := [2]txcolor.Color{baseBackground, background}
	if cached, ok := stylesCacheInnerOuterCache.Get(key); ok {
		return cached[0], cached[1]
	}
	inner := NewStyle(WithStyleBackground(baseBackground.Add(background)))
	outer := NewStyle(WithStyleBackground(baseBackground))
	stylesCacheInnerOuterCache.Set(key, [2]Style{inner, outer})
	return inner, outer
}

// RenderLine renders a styled line (Python's StylesCache.render_line).
func (c *StylesCache) RenderLine(
	styles *txcss.RenderStyles,
	y int,
	size txgeom.Size,
	contentSize txgeom.Size,
	padding txgeom.Spacing,
	baseBackground txcolor.Color,
	background txcolor.Color,
	renderContentLine func(int) *txrender.Strip,
	borderTitle *BorderLabelInfo,
	borderSubtitle *BorderLabelInfo,
	opacity float64,
	ansiTheme *rich.TerminalTheme,
	nativeANSI bool,
) *txrender.Strip {
	return c.renderLineWithContext(
		nil,
		styles,
		y,
		size,
		contentSize,
		padding,
		baseBackground,
		background,
		renderContentLine,
		borderTitle,
		borderSubtitle,
		opacity,
		ansiTheme,
		nativeANSI,
	)
}

// renderLineWithContext implements StylesCache.render_line. ctx is optional
// and mirrors Python's active_app lookup for the ANSI theme used by post
// processing.
func (c *StylesCache) renderLineWithContext(
	ctx context.Context,
	styles *txcss.RenderStyles,
	y int,
	size txgeom.Size,
	contentSize txgeom.Size,
	padding txgeom.Spacing,
	baseBackground txcolor.Color,
	background txcolor.Color,
	renderContentLine func(int) *txrender.Strip,
	borderTitle *BorderLabelInfo,
	borderSubtitle *BorderLabelInfo,
	opacity float64,
	ansiTheme *rich.TerminalTheme,
	nativeANSI bool,
) *txrender.Strip {
	gutter := styles.Gutter()
	width, height := size.Width, size.Height
	contentWidth, contentHeight := contentSize.Width, contentSize.Height
	padTop, padRight, padBottom, padLeft := padding.Top, padding.Right, padding.Bottom, padding.Left

	border := styles.Border()
	borderTop, borderTopColor := border.Top.Edge, border.Top.Color
	borderRight, borderRightColor := border.Right.Edge, border.Right.Color
	borderBottom, borderBottomColor := border.Bottom.Edge, border.Bottom.Color
	borderLeft, borderLeftColor := border.Left.Edge, border.Left.Color

	outline := styles.Outline()
	outlineTop, outlineTopColor := outline.Top.Edge, outline.Top.Color
	outlineRight, outlineRightColor := outline.Right.Edge, outline.Right.Color
	outlineBottom, outlineBottomColor := outline.Bottom.Edge, outline.Bottom.Color
	outlineLeft, outlineLeftColor := outline.Left.Edge, outline.Left.Color

	inner, outer := c.GetInnerOuter(baseBackground, background)

	// linePost applies effects to segments inside the border.
	linePost := func(segments []rich.Segment) []rich.Segment {
		if styles.HasRule("hatch") {
			switch hatch := styles.Hatch().(type) {
			case txcss.HatchStyle:
				if hatch.Character != " " && hatch.Color.A > 0 {
					hatchStyle := rich.StyleFromColor(
						txrender.StripRichColor(background.Add(hatch.Color)),
						txrender.StripRichColor(background),
					)
					return txrender.ApplyHatch(segments, hatch.Character, hatchStyle)
				}
			case *txcss.HatchStyle:
				if hatch != nil && hatch.Character != " " && hatch.Color.A > 0 {
					hatchStyle := rich.StyleFromColor(
						txrender.StripRichColor(background.Add(hatch.Color)),
						txrender.StripRichColor(background),
					)
					return txrender.ApplyHatch(segments, hatch.Character, hatchStyle)
				}
			}
		}
		return segments
	}

	// post post-processes segments to apply opacity and tint.
	post := func(segments []rich.Segment) []rich.Segment {
		theme := ansiTheme
		if ctx != nil {
			if app, ok := txappctx.ActiveAppOf(ctx); ok && app != nil {
				theme = layoutAppANSITheme(app)
			}
		}
		if theme == nil {
			theme = txansi.DefaultTerminalTheme
		}
		if tint := styles.Tint(); tint.A != 0 {
			segments = TintProcessSegments(segments, tint, theme, background)
		}
		if opacity != 1.0 {
			segments = txrender.ApplyOpacity(segments, baseBackground, opacity)
		}
		return segments
	}

	cacheSimpleStrip := false
	var segments []rich.Segment

	switch {
	case (borderTop != "" && y == 0) || (borderBottom != "" && y == height-1):
		// Draw top or bottom borders (A).
		isTop := y == 0
		borderEdge := borderBottom
		borderColor := borderBottomColor
		if isTop {
			borderEdge = borderTop
			borderColor = borderTopColor
		}
		borderColor = baseBackground.Add(borderColor.MultiplyAlpha(opacity))
		borderColorAsStyle := NewStyle(WithStyleForeground(borderColor))
		hasLeft := borderLeft != ""
		hasRight := borderRight != ""
		borderLabel := borderSubtitle
		if isTop {
			borderLabel = borderTitle
		}
		var labelSegments []rich.Segment
		if borderLabel != nil && borderLabel.Content != nil {
			baseLabelBackground := baseBackground.Add(background)
			labelBackground := txcolor.Transparent
			if borderLabel.Background.A != 0 {
				labelBackground = baseLabelBackground.Add(borderLabel.Background)
			}
			labelColor := txcolor.Transparent
			if borderLabel.Color.A != 0 {
				labelColor = baseLabelBackground.Add(borderLabel.Color)
			}
			labelStyle := borderLabel.Style.Add(NewStyle(
				WithStyleBackground(labelBackground),
				WithStyleForeground(labelColor),
			))
			labelSegments = RenderBorderLabel(
				BorderLabel{Content: borderLabel.Content, Style: labelStyle},
				isTop,
				borderEdge,
				width-2,
				inner,
				outer,
				borderColorAsStyle,
				hasLeft,
				hasRight,
			)
		}
		boxSegments := GetBox(borderEdge, inner, outer, borderColorAsStyle)
		row := boxSegments[2]
		if isTop {
			row = boxSegments[0]
		}
		alignment := styles.BorderSubtitleAlign()
		if isTop {
			alignment = styles.BorderTitleAlign()
		}
		segments = RenderRow(row, width, hasLeft, hasRight, labelSegments, alignment)

	case (padTop != 0 && y < gutter.Top) || (padBottom != 0 && y >= height-gutter.Bottom):
		// Draw padding (B).
		c.mu.Lock()
		simple := c.simpleStrip
		c.mu.Unlock()
		if simple != nil {
			return simple
		}
		cacheSimpleStrip = true
		backgroundRichStyle := inner.RichStyle()
		leftStyle := NewStyle(WithStyleForeground(baseBackground.Add(borderLeftColor.MultiplyAlpha(opacity))))
		left := GetBox(borderLeft, inner, outer, leftStyle)[1][0]
		rightStyle := NewStyle(WithStyleForeground(baseBackground.Add(borderRightColor.MultiplyAlpha(opacity))))
		right := GetBox(borderRight, inner, outer, rightStyle)[1][2]
		switch {
		case borderLeft != "" && borderRight != "":
			segments = []rich.Segment{left, txrender.MakeBlank(width-2, backgroundRichStyle), right}
		case borderLeft != "":
			segments = []rich.Segment{left, txrender.MakeBlank(width-1, backgroundRichStyle)}
		case borderRight != "":
			segments = []rich.Segment{txrender.MakeBlank(width-1, backgroundRichStyle), right}
		default:
			segments = []rich.Segment{txrender.MakeBlank(width, backgroundRichStyle)}
		}
		segments = linePost(segments)

	default:
		// Content with border and padding (C).
		contentY := y - gutter.Top
		if contentY < contentHeight {
			var line *txrender.Strip
			if renderContentLine != nil {
				line = renderContentLine(y - gutter.Top)
			}
			if line == nil {
				line = txrender.NewStrip(nil)
			}
			line = line.AdjustCellLength(contentWidth, inner.RichStyle())
			segments = append([]rich.Segment(nil), line.Segments...)
		} else {
			segments = append([]rich.Segment(nil), txrender.BlankStrip(contentWidth, inner.RichStyle()).Segments...)
		}

		if textOpacity := styles.TextOpacity(); textOpacity != 1.0 {
			segments = TextOpacityProcessSegments(segments, textOpacity, ansiTheme, nativeANSI)
		}
		if padLeft != 0 || padRight != 0 {
			segments = linePost(txrender.LinePad(segments, padLeft, padRight, inner.RichStyle()))
		} else {
			segments = linePost(segments)
		}

		if borderLeft != "" || borderRight != "" {
			// Add left / right border.
			leftStyle := NewStyle(WithStyleForeground(baseBackground.Add(borderLeftColor.MultiplyAlpha(opacity))))
			left := GetBox(borderLeft, inner, outer, leftStyle)[1][0]
			rightStyle := NewStyle(WithStyleForeground(baseBackground.Add(borderRightColor.MultiplyAlpha(opacity))))
			right := GetBox(borderRight, inner, outer, rightStyle)[1][2]
			switch {
			case borderLeft != "" && borderRight != "":
				segments = append(append([]rich.Segment{left}, segments...), right)
			case borderLeft != "":
				segments = append([]rich.Segment{left}, segments...)
			default:
				segments = append(segments, right)
			}
		}
	}

	// Draw any outline.
	if (outlineTop != "" && y == 0) || (outlineBottom != "" && y == height-1) {
		// Top or bottom outlines.
		outlineEdge := outlineBottom
		outlineColor := outlineBottomColor
		if y == 0 {
			outlineEdge = outlineTop
			outlineColor = outlineTopColor
		}
		boxSegments := GetBox(
			outlineEdge,
			inner,
			outer,
			NewStyle(WithStyleForeground(baseBackground.Add(outlineColor))),
		)
		row := boxSegments[2]
		if y == 0 {
			row = boxSegments[0]
		}
		segments = RenderRow(row, width, outlineLeft != "", outlineRight != "", nil)
	} else if outlineLeft != "" || outlineRight != "" {
		// Lines in side outline.
		leftStyle := NewStyle(WithStyleForeground(baseBackground.Add(outlineLeftColor)))
		left := GetBox(outlineLeft, inner, outer, leftStyle)[1][0]
		rightStyle := NewStyle(WithStyleForeground(baseBackground.Add(outlineRightColor)))
		right := GetBox(outlineRight, inner, outer, rightStyle)[1][2]
		segments = txrender.LineTrim(segments, outlineLeft != "", outlineRight != "")
		switch {
		case outlineLeft != "" && outlineRight != "":
			segments = append(append([]rich.Segment{left}, segments...), right)
		case outlineLeft != "":
			segments = append([]rich.Segment{left}, segments...)
		default:
			segments = append(segments, right)
		}
	}

	strip := txrender.NewStrip(post(segments), width)
	if cacheSimpleStrip {
		c.mu.Lock()
		c.simpleStrip = strip
		c.mu.Unlock()
	}
	return strip
}

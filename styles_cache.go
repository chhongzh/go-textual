package textual

import (
	"context"
	"fmt"
	"sync"

	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txrender "github.com/chhongzh/go-textualize/render"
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
	ansiTheme   *richcolor.TerminalTheme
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
func WithStylesCacheANSITheme(theme *richcolor.TerminalTheme) StylesCacheRenderOption {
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
	ansiTheme *richcolor.TerminalTheme,
	nativeANSI bool,
) *txrender.Strip {
	return c.renderLineWithContext(
		context.Background(),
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

// stylesCacheRowContext bundles the per-line inputs of renderLineWithContext
// for the row-rendering helper methods.
type stylesCacheRowContext struct {
	styles            *txcss.RenderStyles
	border            txcss.Edges
	outline           txcss.Edges
	y                 int
	width             int
	height            int
	contentWidth      int
	contentHeight     int
	padding           txgeom.Spacing
	gutter            txgeom.Spacing
	baseBackground    txcolor.Color
	background        txcolor.Color
	inner             Style
	outer             Style
	renderContentLine func(int) *txrender.Strip
	borderTitle       *BorderLabelInfo
	borderSubtitle    *BorderLabelInfo
	opacity           float64
	ansiTheme         *richcolor.TerminalTheme
	nativeANSI        bool
	linePost          func([]richcore.Segment) []richcore.Segment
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
	ansiTheme *richcolor.TerminalTheme,
	nativeANSI bool,
) *txrender.Strip {
	gutter := styles.Gutter()
	inner, outer := c.GetInnerOuter(baseBackground, background)
	rc := stylesCacheRowContext{
		styles:            styles,
		border:            styles.Border(),
		outline:           styles.Outline(),
		y:                 y,
		width:             size.Width,
		height:            size.Height,
		contentWidth:      contentSize.Width,
		contentHeight:     contentSize.Height,
		padding:           padding,
		gutter:            gutter,
		baseBackground:    baseBackground,
		background:        background,
		inner:             inner,
		outer:             outer,
		renderContentLine: renderContentLine,
		borderTitle:       borderTitle,
		borderSubtitle:    borderSubtitle,
		opacity:           opacity,
		ansiTheme:         ansiTheme,
		nativeANSI:        nativeANSI,
	}
	// linePost applies hatch effects to segments inside the border.
	rc.linePost = func(segments []richcore.Segment) []richcore.Segment {
		return stylesCacheLinePost(styles, background, segments)
	}
	// post post-processes segments to apply opacity and tint.
	post := func(segments []richcore.Segment) []richcore.Segment {
		return stylesCachePostProcess(ctx, ansiTheme, styles, background, baseBackground, opacity, segments)
	}

	cacheSimpleStrip := false
	var segments []richcore.Segment
	switch {
	case (rc.border.Top.Edge != "" && y == 0) || (rc.border.Bottom.Edge != "" && y == rc.height-1):
		// Draw top or bottom borders (A).
		segments = rc.renderBorderRow()
	case (padding.Top != 0 && y < gutter.Top) || (padding.Bottom != 0 && y >= rc.height-gutter.Bottom):
		// Draw padding (B).
		if simple := c.cachedSimpleStrip(); simple != nil {
			return simple
		}
		cacheSimpleStrip = true
		segments = rc.renderPaddingRow()
	default:
		// Content with border and padding (C).
		segments = rc.renderContentRow()
	}

	// Draw any outline.
	if (rc.outline.Top.Edge != "" && y == 0) || (rc.outline.Bottom.Edge != "" && y == rc.height-1) {
		segments = rc.renderOutlineRow()
	} else if rc.outline.Left.Edge != "" || rc.outline.Right.Edge != "" {
		segments = rc.renderOutlineSides(segments)
	}

	strip := txrender.NewStrip(post(segments), rc.width)
	if cacheSimpleStrip {
		c.storeSimpleStrip(strip)
	}
	return strip
}

// cachedSimpleStrip returns the cached simple (padding) strip, if any.
func (c *StylesCache) cachedSimpleStrip() *txrender.Strip {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.simpleStrip
}

// storeSimpleStrip caches the simple (padding) strip.
func (c *StylesCache) storeSimpleStrip(strip *txrender.Strip) {
	c.mu.Lock()
	c.simpleStrip = strip
	c.mu.Unlock()
}

// stylesCacheLinePost applies the hatch effect to segments inside the border.
func stylesCacheLinePost(
	styles *txcss.RenderStyles,
	background txcolor.Color,
	segments []richcore.Segment,
) []richcore.Segment {
	if !styles.HasRule("hatch") {
		return segments
	}
	var hatch txcss.HatchStyle
	switch value := styles.Hatch().(type) {
	case txcss.HatchStyle:
		hatch = value
	case *txcss.HatchStyle:
		if value == nil {
			return segments
		}
		hatch = *value
	default:
		return segments
	}
	if hatch.Character == " " || hatch.Color.A <= 0 {
		return segments
	}
	hatchStyle := richstyle.StyleFromColor(
		txrender.StripRichColor(background.Add(hatch.Color)),
		txrender.StripRichColor(background),
	)
	return txrender.ApplyHatch(segments, hatch.Character, hatchStyle)
}

// stylesCachePostProcess applies tint and opacity to rendered segments.
func stylesCachePostProcess(
	ctx context.Context,
	ansiTheme *richcolor.TerminalTheme,
	styles *txcss.RenderStyles,
	background txcolor.Color,
	baseBackground txcolor.Color,
	opacity float64,
	segments []richcore.Segment,
) []richcore.Segment {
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

// renderBorderRow renders a top or bottom border line (case A).
func (rc *stylesCacheRowContext) renderBorderRow() []richcore.Segment {
	isTop := rc.y == 0
	borderEdge := rc.border.Bottom.Edge
	borderColor := rc.border.Bottom.Color
	if isTop {
		borderEdge = rc.border.Top.Edge
		borderColor = rc.border.Top.Color
	}
	borderColor = rc.baseBackground.Add(borderColor.MultiplyAlpha(rc.opacity))
	borderColorAsStyle := NewStyle(WithStyleForeground(borderColor))
	hasLeft := rc.border.Left.Edge != ""
	hasRight := rc.border.Right.Edge != ""
	borderLabel := rc.borderSubtitle
	if isTop {
		borderLabel = rc.borderTitle
	}
	var labelSegments []richcore.Segment
	if borderLabel != nil && borderLabel.Content != nil {
		labelSegments = rc.borderLabelSegments(borderLabel, isTop, borderEdge, borderColorAsStyle, hasLeft, hasRight)
	}
	boxSegments := GetBox(borderEdge, rc.inner, rc.outer, borderColorAsStyle)
	row := boxSegments[2]
	if isTop {
		row = boxSegments[0]
	}
	alignment := rc.styles.BorderSubtitleAlign()
	if isTop {
		alignment = rc.styles.BorderTitleAlign()
	}
	return RenderRow(row, rc.width, hasLeft, hasRight, labelSegments, alignment)
}

// borderLabelSegments builds the title or subtitle label segments of a border.
func (rc *stylesCacheRowContext) borderLabelSegments(
	borderLabel *BorderLabelInfo,
	isTop bool,
	borderEdge txcsstypes.EdgeType,
	borderColorAsStyle Style,
	hasLeft, hasRight bool,
) []richcore.Segment {
	baseLabelBackground := rc.baseBackground.Add(rc.background)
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
	return RenderBorderLabel(
		BorderLabel{Content: borderLabel.Content, Style: labelStyle},
		isTop,
		borderEdge,
		rc.width-2,
		rc.inner,
		rc.outer,
		borderColorAsStyle,
		hasLeft,
		hasRight,
	)
}

// renderPaddingRow renders a padding line (case B).
func (rc *stylesCacheRowContext) renderPaddingRow() []richcore.Segment {
	backgroundRichStyle := rc.inner.RichStyle()
	leftStyle := NewStyle(WithStyleForeground(
		rc.baseBackground.Add(rc.border.Left.Color.MultiplyAlpha(rc.opacity)),
	))
	left := GetBox(rc.border.Left.Edge, rc.inner, rc.outer, leftStyle)[1][0]
	rightStyle := NewStyle(WithStyleForeground(
		rc.baseBackground.Add(rc.border.Right.Color.MultiplyAlpha(rc.opacity)),
	))
	right := GetBox(rc.border.Right.Edge, rc.inner, rc.outer, rightStyle)[1][2]
	var segments []richcore.Segment
	switch {
	case rc.border.Left.Edge != "" && rc.border.Right.Edge != "":
		segments = []richcore.Segment{left, txrender.MakeBlank(rc.width-2, backgroundRichStyle), right}
	case rc.border.Left.Edge != "":
		segments = []richcore.Segment{left, txrender.MakeBlank(rc.width-1, backgroundRichStyle)}
	case rc.border.Right.Edge != "":
		segments = []richcore.Segment{txrender.MakeBlank(rc.width-1, backgroundRichStyle), right}
	default:
		segments = []richcore.Segment{txrender.MakeBlank(rc.width, backgroundRichStyle)}
	}
	return rc.linePost(segments)
}

// renderContentRow renders a content line with borders and padding (case C).
func (rc *stylesCacheRowContext) renderContentRow() []richcore.Segment {
	contentY := rc.y - rc.gutter.Top
	var segments []richcore.Segment
	if contentY < rc.contentHeight {
		line := rc.contentLine()
		line = line.AdjustCellLength(rc.contentWidth, rc.inner.RichStyle())
		segments = append([]richcore.Segment(nil), line.Segments...)
	} else {
		segments = append(
			[]richcore.Segment(nil),
			txrender.BlankStrip(rc.contentWidth, rc.inner.RichStyle()).Segments...,
		)
	}

	if textOpacity := rc.styles.TextOpacity(); textOpacity != 1.0 {
		segments = TextOpacityProcessSegments(segments, textOpacity, rc.ansiTheme, rc.nativeANSI)
	}
	if rc.padding.Left != 0 || rc.padding.Right != 0 {
		segments = rc.linePost(txrender.LinePad(segments, rc.padding.Left, rc.padding.Right, rc.inner.RichStyle()))
	} else {
		segments = rc.linePost(segments)
	}
	return rc.addContentSideBorders(segments)
}

// contentLine returns the content line for the current y, or an empty strip.
func (rc *stylesCacheRowContext) contentLine() *txrender.Strip {
	var line *txrender.Strip
	if rc.renderContentLine != nil {
		line = rc.renderContentLine(rc.y - rc.gutter.Top)
	}
	if line == nil {
		line = txrender.NewStrip(nil)
	}
	return line
}

// addContentSideBorders adds the left and right border segments to a row.
func (rc *stylesCacheRowContext) addContentSideBorders(segments []richcore.Segment) []richcore.Segment {
	if rc.border.Left.Edge == "" && rc.border.Right.Edge == "" {
		return segments
	}
	leftStyle := NewStyle(WithStyleForeground(
		rc.baseBackground.Add(rc.border.Left.Color.MultiplyAlpha(rc.opacity)),
	))
	left := GetBox(rc.border.Left.Edge, rc.inner, rc.outer, leftStyle)[1][0]
	rightStyle := NewStyle(WithStyleForeground(
		rc.baseBackground.Add(rc.border.Right.Color.MultiplyAlpha(rc.opacity)),
	))
	right := GetBox(rc.border.Right.Edge, rc.inner, rc.outer, rightStyle)[1][2]
	switch {
	case rc.border.Left.Edge != "" && rc.border.Right.Edge != "":
		return append(append([]richcore.Segment{left}, segments...), right)
	case rc.border.Left.Edge != "":
		return append([]richcore.Segment{left}, segments...)
	default:
		return append(segments, right)
	}
}

// renderOutlineRow renders a top or bottom outline line.
func (rc *stylesCacheRowContext) renderOutlineRow() []richcore.Segment {
	outlineEdge := rc.outline.Bottom.Edge
	outlineColor := rc.outline.Bottom.Color
	if rc.y == 0 {
		outlineEdge = rc.outline.Top.Edge
		outlineColor = rc.outline.Top.Color
	}
	boxSegments := GetBox(
		outlineEdge,
		rc.inner,
		rc.outer,
		NewStyle(WithStyleForeground(rc.baseBackground.Add(outlineColor))),
	)
	row := boxSegments[2]
	if rc.y == 0 {
		row = boxSegments[0]
	}
	return RenderRow(row, rc.width, rc.outline.Left.Edge != "", rc.outline.Right.Edge != "", nil)
}

// renderOutlineSides renders a left or right outline line.
func (rc *stylesCacheRowContext) renderOutlineSides(segments []richcore.Segment) []richcore.Segment {
	leftStyle := NewStyle(WithStyleForeground(rc.baseBackground.Add(rc.outline.Left.Color)))
	left := GetBox(rc.outline.Left.Edge, rc.inner, rc.outer, leftStyle)[1][0]
	rightStyle := NewStyle(WithStyleForeground(rc.baseBackground.Add(rc.outline.Right.Color)))
	right := GetBox(rc.outline.Right.Edge, rc.inner, rc.outer, rightStyle)[1][2]
	segments = txrender.LineTrim(segments, rc.outline.Left.Edge != "", rc.outline.Right.Edge != "")
	switch {
	case rc.outline.Left.Edge != "" && rc.outline.Right.Edge != "":
		return append(append([]richcore.Segment{left}, segments...), right)
	case rc.outline.Left.Edge != "":
		return append([]richcore.Segment{left}, segments...)
	default:
		return append(segments, right)
	}
}

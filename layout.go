package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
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

// layout.go is a faithful Go port of textual/layout.py.
//
// It defines WidgetPlacement, DockArrangeResult and the Layout interface
// (Python's Layout ABC). Python's Layout provides concrete default
// implementations of get_content_width, get_content_height and render_keyline
// which are shared by all layouts; in Go these are provided by BaseLayout,
// which the concrete layouts embed.
//
// Widgets are being ported in parallel, so references to widgets in this file
// (and in the layout implementations, arrange.go, styles_cache.go and
// compositor.go) are `any`. The small reflection helpers in this file accept
// both Go methods (e.g. Styles() *RenderStyles) and exported fields (e.g.
// Styles *RenderStyles), matching the convention used by selection.go and
// visual.go.

import (
	"fmt"
	"math/big"
	"reflect"
	"sort"

	rich "github.com/chhongzh/go-rich"
)

// ArrangeResult is the result of Layout.Arrange: a placement for every widget
// (Python's ArrangeResult).
type ArrangeResult = []WidgetPlacement

// DockArrangeResult is the result of Layout.Arrange (Python's
// DockArrangeResult dataclass).
type DockArrangeResult struct {
	// Placements is a WidgetPlacement for every widget to describe its
	// location on screen.
	Placements []WidgetPlacement
	// Widgets is the set of widgets in the arrangement.
	Widgets map[any]struct{}
	// ScrollSpacing is spacing to reduce the scrollable area.
	ScrollSpacing txgeom.Spacing

	spatialMap *txgeom.SpatialMap[*WidgetPlacement]
}

// SpatialMap returns a lazily-calculated spatial map of the placements
// (Python's DockArrangeResult.spatial_map).
func (r *DockArrangeResult) SpatialMap() *txgeom.SpatialMap[*WidgetPlacement] {
	if r.spatialMap == nil {
		spatialMap := txgeom.NewSpatialMap[*WidgetPlacement]()
		entries := make([]txgeom.SpatialEntry[*WidgetPlacement], 0, len(r.Placements))
		for index := range r.Placements {
			placement := &r.Placements[index]
			entries = append(entries, txgeom.SpatialEntry[*WidgetPlacement]{
				Region:  placement.Region.Grow(placement.Margin),
				Offset:  placement.Offset,
				Fixed:   placement.Fixed,
				Overlay: placement.Overlay,
				Value:   placement,
			})
		}
		spatialMap.Insert(entries)
		r.spatialMap = spatialMap
	}
	return r.spatialMap
}

// TotalRegion returns the total area occupied by the arrangement (Python's
// DockArrangeResult.total_region).
func (r *DockArrangeResult) TotalRegion() txgeom.Region {
	return r.SpatialMap().TotalRegion.Grow(txgeom.Spacing{
		Right:  r.ScrollSpacing.Right,
		Bottom: r.ScrollSpacing.Bottom,
	})
}

// GetVisiblePlacements returns the placements visible within the given region
// (Python's DockArrangeResult.get_visible_placements).
func (r *DockArrangeResult) GetVisiblePlacements(region txgeom.Region) []WidgetPlacement {
	if region.ContainsRegion(r.TotalRegion()) {
		// Short circuit for when we want all the placements.
		return r.Placements
	}
	visiblePlacements := r.SpatialMap().GetValuesInRegion(region)
	culled := make([]WidgetPlacement, 0, len(visiblePlacements))
	for _, placement := range visiblePlacements {
		if placement == nil {
			continue
		}
		if placement.Fixed || region.Overlaps(placement.Region.Add(placement.Offset)) {
			culled = append(culled, *placement)
		}
	}
	return culled
}

// WidgetPlacement is the position, size, and relative order of a widget within
// its parent (Python's WidgetPlacement NamedTuple).
type WidgetPlacement struct {
	// Region is the region (relative to the container).
	Region txgeom.Region
	// Offset is the offset of the widget.
	Offset txgeom.Offset
	// Margin is the margin around the widget.
	Margin txgeom.Spacing
	// Widget is the widget being placed.
	Widget any
	// Order is the z-order of the widget within its layer.
	Order int
	// Fixed indicates the widget is fixed (does not scroll).
	Fixed bool
	// Overlay indicates the widget overlays the screen.
	Overlay bool
	// Absolute indicates the widget is absolutely positioned.
	Absolute bool
}

// ResetOrigin resets the origin in the placement (moves it to (0, 0))
// (Python's WidgetPlacement.reset_origin).
func (p WidgetPlacement) ResetOrigin() WidgetPlacement {
	p.Region = p.Region.ResetOffset()
	return p
}

// Translate moves all non-absolute placements by a given offset (Python's
// WidgetPlacement.translate classmethod).
//
// It returns placements with an adjusted region, or the same slice when the
// offset is null.
func (WidgetPlacement) Translate(placements []WidgetPlacement, translateOffset txgeom.Offset) []WidgetPlacement {
	if translateOffset.IsZero() {
		return placements
	}
	translated := make([]WidgetPlacement, len(placements))
	for index, placement := range placements {
		region := placement.Region
		if layoutWidgetAbsoluteOffset(placement.Widget) == nil {
			region = region.Add(translateOffset)
		}
		translated[index] = WidgetPlacement{
			Region:   region,
			Offset:   placement.Offset,
			Margin:   placement.Margin,
			Widget:   placement.Widget,
			Order:    placement.Order,
			Fixed:    placement.Fixed,
			Overlay:  placement.Overlay,
			Absolute: placement.Absolute,
		}
	}
	return translated
}

// ApplyAbsolute applies absolute offsets in place (Python's
// WidgetPlacement.apply_absolute classmethod).
func (WidgetPlacement) ApplyAbsolute(placements []WidgetPlacement) {
	for index := range placements {
		if placements[index].Absolute {
			placements[index] = placements[index].ResetOrigin()
		}
	}
}

// GetBounds gets a bounding region around all placements (Python's
// WidgetPlacement.get_bounds classmethod).
//
// It returns ErrEmptyUnion when placements is empty (Python raises ValueError).
func (WidgetPlacement) GetBounds(placements []WidgetPlacement) (txgeom.Region, error) {
	regions := make([]txgeom.Region, len(placements))
	for index, placement := range placements {
		regions[index] = placement.Region.Grow(placement.Margin)
	}
	return txgeom.RegionFromUnion(regions)
}

// ProcessOffset applies any absolute offset or constrain rules to the
// placement (Python's WidgetPlacement.process_offset).
//
// constrainRegion is the container region when applying constrain rules and
// absoluteOffset is the default absolute offset that moves a widget into
// screen coordinates. The returned placement may be the same value.
func (p WidgetPlacement) ProcessOffset(constrainRegion txgeom.Region, absoluteOffset txgeom.Offset) WidgetPlacement {
	widget := p.Widget
	styles := layoutWidgetStyles(widget)
	if styles == nil {
		return p
	}
	absoluteOffsetValue := layoutWidgetAbsoluteOffset(widget)
	if (absoluteOffsetValue == nil || absoluteOffsetValue.IsZero()) &&
		!styles.HasAnyRules("constrain_x", "constrain_y") {
		// Bail early if there is nothing to do.
		return p
	}
	region := p.Region
	margin := p.Margin
	if absoluteOffsetValue != nil {
		left, top := margin.TopLeft()
		region = region.AtOffset(absoluteOffsetValue.Add(txgeom.Offset{X: left, Y: top}).Sub(absoluteOffset))
	}
	region = region.Add(p.Offset).Constrain(
		styles.ConstrainX(),
		styles.ConstrainY(),
		p.Margin,
		constrainRegion.Sub(absoluteOffset),
	)
	offset := region.Offset().Sub(p.Region.Offset())
	if offset != p.Offset {
		return WidgetPlacement{
			Region:   region,
			Offset:   offset,
			Margin:   p.Margin,
			Widget:   p.Widget,
			Order:    p.Order,
			Fixed:    p.Fixed,
			Overlay:  p.Overlay,
			Absolute: p.Absolute,
		}
	}
	return p
}

// String returns the Python-style representation of the placement.
func (p WidgetPlacement) String() string {
	return fmt.Sprintf(
		"WidgetPlacement(region=%s, offset=%s, margin=%s, widget=%v, order=%d, fixed=%t, overlay=%t, absolute=%t)",
		p.Region.String(), p.Offset.String(), p.Margin.String(), p.Widget, p.Order, p.Fixed, p.Overlay, p.Absolute,
	)
}

// Layout is the base interface of the object responsible for arranging Widgets
// within a container (Python's Layout ABC).
//
// Python's Layout also defines the concrete methods get_content_width,
// get_content_height and render_keyline; those are implemented by BaseLayout
// which the concrete layouts embed.
type Layout interface {
	// LayoutName returns the layout name (Python's Layout.name class variable).
	LayoutName() string
	// Arrange generates a layout map that defines where on the screen the
	// widgets will be drawn.
	Arrange(parent any, children []any, size txgeom.Size, greedy bool) (ArrangeResult, error)
	// GetContentWidth gets the optimal content width by arranging children.
	GetContentWidth(widget any, container txgeom.Size, viewport txgeom.Size) (int, error)
	// GetContentHeight gets the content height.
	GetContentHeight(widget any, container txgeom.Size, viewport txgeom.Size, width int) (int, error)
	// RenderKeyline renders keylines around all widgets.
	RenderKeyline(container any) (*txrender.StripRenderable, error)
}

// BaseLayout provides the concrete methods of Python's Layout base class.
// Concrete layouts embed BaseLayout and override Arrange (and, for
// StreamLayout, the content size methods).
type BaseLayout struct {
	// Name is the layout name (Python's Layout.name class variable).
	Name string
}

// LayoutName returns the layout name.
func (l BaseLayout) LayoutName() string { return l.Name }

// String returns the Python-style representation (Python's Layout.__repr__).
func (l BaseLayout) String() string { return "<" + l.Name + ">" }

// Repr returns the Python-style representation.
func (l BaseLayout) Repr() string { return l.String() }

// GetContentWidth gets the optimal content width by arranging children
// (Python's Layout.get_content_width).
func (BaseLayout) GetContentWidth(widget any, container txgeom.Size, viewport txgeom.Size) (int, error) {
	if len(layoutWidgetNodes(widget)) == 0 {
		return 0, nil
	}
	width := container.Width
	if layoutWidgetShrink(widget) {
		width = 0
	}
	arrangement, err := layoutWidgetArrange(widget, txgeom.Size{Width: width, Height: 0}, true)
	if err != nil {
		return 0, err
	}
	return arrangement.TotalRegion().Right(), nil
}

// GetContentHeight gets the content height (Python's Layout.get_content_height).
func (BaseLayout) GetContentHeight(widget any, container txgeom.Size, viewport txgeom.Size, width int) (int, error) {
	if len(layoutWidgetNodes(widget)) == 0 {
		return 0, nil
	}
	styles := layoutWidgetStyles(widget)
	allDynamic := true
	for _, child := range layoutWidgetDisplayedChildren(widget) {
		childStyles := layoutWidgetStyles(child)
		if childStyles == nil || !childStyles.IsDynamicHeight() {
			allDynamic = false
			break
		}
	}
	var arrangement DockArrangeResult
	var err error
	if (styles == nil || !styles.IsDocked()) && allDynamic {
		// An exception for containers with all dynamic height widgets.
		arrangement, err = layoutWidgetArrange(widget, txgeom.Size{Width: width, Height: container.Height}, false)
	} else {
		arrangement, err = layoutWidgetArrange(widget, txgeom.Size{Width: width, Height: 0}, false)
	}
	if err != nil {
		return 0, err
	}
	return arrangement.TotalRegion().Height, nil
}

// RenderKeyline renders keylines around all widgets (Python's
// Layout.render_keyline).
func (BaseLayout) RenderKeyline(container any) (*txrender.StripRenderable, error) {
	outerSize := layoutWidgetOuterSize(container)
	canvas := txrender.NewCanvas(outerSize.Width, outerSize.Height)

	styles := layoutWidgetStyles(container)
	var keyline txcsstypes.EdgeStyle
	if styles != nil {
		keyline = styles.Keyline()
	}
	lineStyle := keyline.Edge
	keylineColor := keyline.Color
	baseBackground, _ := layoutWidgetBackgroundColors(container)
	keylineColor = baseBackground.Add(keylineColor)

	if lineStyle != "" && lineStyle != txcsstypes.EdgeType("thin") && lineStyle != txcsstypes.EdgeType("heavy") && lineStyle != txcsstypes.EdgeType("double") {
		return nil, fmt.Errorf("KeyError: %q", string(lineStyle))
	}

	containerOffset := layoutWidgetContentRegion(container).Offset()

	children := layoutWidgetChildren(container)
	primitives := make([]txrender.Primitive, 0, len(children))
	for _, child := range children {
		if !layoutWidgetVisible(child) {
			continue
		}
		region := layoutWidgetRegion(child)
		offset := region.Offset().Sub(containerOffset).Sub(txgeom.Offset{X: 1, Y: 1})
		primitives = append(primitives, txrender.NewRectangle(
			offset,
			region.Width+2,
			region.Height+2,
			keylineColor,
			txrender.CanvasLineType(lineStyle),
		))
	}
	canvasRenderable := canvas.Render(primitives, layoutWidgetRichStyle(container))
	return canvasRenderable, nil
}

// ---------------------------------------------------------------------------
// Typed widget accessors
// ---------------------------------------------------------------------------

// layoutWidgetStyles returns widget.styles (or nil).
func layoutWidgetStyles(widget any) *txcss.RenderStyles {
	if w := widgetOf(widget); w != nil {
		return w.Styles()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.Styles()
	}
	if provider, ok := widget.(interface{ Styles() *txcss.RenderStyles }); ok {
		return provider.Styles()
	}
	return nil
}

// layoutWidgetApp returns widget.app (or nil).
func layoutWidgetApp(widget any) any {
	if w := widgetOf(widget); w != nil {
		return w.App()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.App()
	}
	if provider, ok := widget.(interface{ App() any }); ok {
		return provider.App()
	}
	return nil
}

// layoutWidgetScreen returns widget.screen (or nil).
func layoutWidgetScreen(widget any) any {
	if w := widgetOf(widget); w != nil {
		return w.Screen()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.Screen()
	}
	if provider, ok := widget.(interface{ Screen() any }); ok {
		return provider.Screen()
	}
	return nil
}

// layoutAppViewportSize returns app.viewport_size.
func layoutAppViewportSize(app any) txgeom.Size {
	if a := appOf(app); a != nil {
		return a.ViewportSize()
	}
	return txgeom.Size{}
}

// layoutAppSize returns app.size.
func layoutAppSize(app any) txgeom.Size {
	if a := appOf(app); a != nil {
		return a.Size()
	}
	if provider, ok := app.(interface{ Size() txgeom.Size }); ok {
		return provider.Size()
	}
	return txgeom.Size{}
}

// layoutAppANSITheme returns app.ansi_theme.
func layoutAppANSITheme(app any) *rich.TerminalTheme {
	if a := appOf(app); a != nil {
		if theme := a.ANSITheme(); theme != nil {
			return theme
		}
	}
	if provider, ok := app.(interface{ ANSITheme() *rich.TerminalTheme }); ok {
		if theme := provider.ANSITheme(); theme != nil {
			return theme
		}
	}
	if provider, ok := app.(interface{ ANSITheme() rich.TerminalTheme }); ok {
		theme := provider.ANSITheme()
		return &theme
	}
	return txansi.DefaultTerminalTheme
}

// layoutAppNativeANSIColor returns app.native_ansi_color.
func layoutAppNativeANSIColor(app any) bool {
	if a := appOf(app); a != nil {
		return a.NativeANSIColor()
	}
	return false
}

// layoutAppBackgroundScreens returns app._background_screens.
func layoutAppBackgroundScreens(app any) []any {
	if a := appOf(app); a != nil {
		return a.BackgroundScreens()
	}
	if provider, ok := app.(interface{ BackgroundScreens() []any }); ok {
		return provider.BackgroundScreens()
	}
	return nil
}

// layoutScreenLayoutWidgets returns the widgets registered for parent in
// screen._layout_widgets (used by StreamLayout).
func layoutScreenLayoutWidgets(screen any, parent any) map[any]struct{} {
	empty := map[any]struct{}{}
	if s := screenOf(screen); s != nil {
		if widgets := s.LayoutWidgetsFor(parent); widgets != nil {
			return widgets
		}
		return empty
	}
	if provider, ok := screen.(interface {
		LayoutWidgetsFor(any) map[any]struct{}
	}); ok {
		if widgets := provider.LayoutWidgetsFor(parent); widgets != nil {
			return widgets
		}
	}
	return empty
}

// layoutWidgetIsMounted reports whether the widget is mounted
// (Python's Widget._is_mounted).
func layoutWidgetIsMounted(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.IsMounted()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.IsMounted()
	}
	if provider, ok := widget.(interface{ IsMounted() bool }); ok {
		return provider.IsMounted()
	}
	return false
}

// layoutWidgetChildren returns widget.children (or nil).
func layoutWidgetChildren(widget any) []any {
	if w := widgetOf(widget); w != nil {
		return w.Children()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.Children()
	}
	if provider, ok := widget.(interface{ Children() []any }); ok {
		return provider.Children()
	}
	return nil
}

// layoutWidgetDisplayedChildren returns widget.displayed_children.
func layoutWidgetDisplayedChildren(widget any) []any {
	if w := widgetOf(widget); w != nil {
		return w.DisplayedChildren()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.DisplayedChildren()
	}
	if provider, ok := widget.(interface{ DisplayedChildren() []any }); ok {
		return provider.DisplayedChildren()
	}
	return nil
}

// layoutWidgetNodes returns widget._nodes (or the children).
func layoutWidgetNodes(widget any) []any {
	return layoutWidgetChildren(widget)
}

// layoutWidgetDisplay returns widget.display (a bool).
func layoutWidgetDisplay(widget any) bool {
	if hook, ok := domOverride[interface{ Display() bool }](widget); ok {
		return hook.Display()
	}
	if w := widgetOf(widget); w != nil {
		return w.Display()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.Display()
	}
	if provider, ok := widget.(interface{ Display() bool }); ok {
		return provider.Display()
	}
	return true
}

// layoutWidgetVisible returns widget.visible.
func layoutWidgetVisible(widget any) bool {
	if hook, ok := domOverride[interface{ Visible() bool }](widget); ok {
		return hook.Visible()
	}
	if w := widgetOf(widget); w != nil {
		return w.Visible()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.Visible()
	}
	if provider, ok := widget.(interface{ Visible() bool }); ok {
		return provider.Visible()
	}
	return true
}

// layoutWidgetShrink returns widget.shrink (default true, as in Python).
func layoutWidgetShrink(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.Shrink()
	}
	if provider, ok := widget.(interface{ Shrink() bool }); ok {
		return provider.Shrink()
	}
	return true
}

// layoutWidgetLayer returns widget.layer.
func layoutWidgetLayer(widget any) string {
	if w := widgetOf(widget); w != nil {
		if layer := w.Layer(); layer != "" {
			return layer
		}
	}
	if provider, ok := widget.(interface{ Layer() string }); ok {
		if layer := provider.Layer(); layer != "" {
			return layer
		}
	}
	return "default"
}

// layoutWidgetLayers returns widget.layers (the layer names from the parent).
func layoutWidgetLayers(widget any) []string {
	if w := widgetOf(widget); w != nil {
		if layers := w.Layers(); len(layers) > 0 {
			return layers
		}
	}
	if provider, ok := widget.(interface{ Layers() []string }); ok {
		if layers := provider.Layers(); len(layers) > 0 {
			return layers
		}
	}
	return []string{"default"}
}

// layoutWidgetIsDocked returns widget.styles.is_docked.
func layoutWidgetIsDocked(widget any) bool {
	styles := layoutWidgetStyles(widget)
	return styles != nil && styles.IsDocked()
}

// layoutWidgetAbsoluteOffset returns widget.absolute_offset (nil when unset).
func layoutWidgetAbsoluteOffset(widget any) *txgeom.Offset {
	if w := widgetOf(widget); w != nil {
		return w.AbsoluteOffset
	}
	if provider, ok := widget.(interface{ AbsoluteOffset() *txgeom.Offset }); ok {
		return provider.AbsoluteOffset()
	}
	return nil
}

// layoutWidgetPreLayout calls widget.pre_layout(layout) if present.
func layoutWidgetPreLayout(widget any, layout Layout) {
	if hook, ok := domOverride[interface{ PreLayout(Layout) }](widget); ok {
		hook.PreLayout(layout)
		return
	}
	if provider, ok := widget.(interface{ PreLayout(Layout) }); ok {
		provider.PreLayout(layout)
		return
	}
	if w := widgetOf(widget); w != nil {
		w.callPreLayout(layout)
	}
}

// layoutWidgetGetContentWidth calls widget.get_content_width(container, viewport).
func layoutWidgetGetContentWidth(widget any, container txgeom.Size, viewport txgeom.Size) (int, error) {
	if provider, ok := widget.(interface {
		GetContentWidth(txgeom.Size, txgeom.Size) (int, error)
	}); ok {
		return provider.GetContentWidth(container, viewport)
	}
	if provider, ok := domOverride[interface {
		GetContentWidth(txgeom.Size, txgeom.Size) int
	}](widget); ok {
		return provider.GetContentWidth(container, viewport), nil
	}
	if provider, ok := widget.(interface {
		GetContentWidth(txgeom.Size, txgeom.Size) int
	}); ok {
		return provider.GetContentWidth(container, viewport), nil
	}
	return 0, nil
}

// layoutWidgetGetContentHeight calls widget.get_content_height(container, viewport, width).
func layoutWidgetGetContentHeight(widget any, container txgeom.Size, viewport txgeom.Size, width int) (int, error) {
	if provider, ok := widget.(interface {
		GetContentHeight(txgeom.Size, txgeom.Size, int) (int, error)
	}); ok {
		return provider.GetContentHeight(container, viewport, width)
	}
	if provider, ok := domOverride[interface {
		GetContentHeight(txgeom.Size, txgeom.Size, int) int
	}](widget); ok {
		return provider.GetContentHeight(container, viewport, width), nil
	}
	if provider, ok := widget.(interface {
		GetContentHeight(txgeom.Size, txgeom.Size, int) int
	}); ok {
		return provider.GetContentHeight(container, viewport, width), nil
	}
	return 0, nil
}

// layoutWidgetArrange calls widget.arrange(size, optimal).
func layoutWidgetArrange(widget any, size txgeom.Size, optimal bool) (DockArrangeResult, error) {
	if widget == nil {
		return DockArrangeResult{}, nil
	}
	if hook, ok := domOverride[interface {
		Arrange(txgeom.Size, bool) (DockArrangeResult, error)
	}](widget); ok {
		return hook.Arrange(size, optimal)
	}
	w := widgetOf(widget)
	if w == nil {
		return DockArrangeResult{}, nil
	}
	if hook, ok := domOverride[interface {
		Arrange(txgeom.Size, bool) DockArrangeResult
	}](widget); ok {
		return hook.Arrange(size, optimal), nil
	}
	return w.Arrange(size, optimal), nil
}

// layoutWidgetProcessLayout calls widget.process_layout(placements).
func layoutWidgetProcessLayout(widget any, placements []WidgetPlacement) ([]WidgetPlacement, error) {
	if hook, ok := domOverride[interface {
		ProcessLayout([]WidgetPlacement) ([]WidgetPlacement, error)
	}](widget); ok {
		return hook.ProcessLayout(placements)
	}
	if provider, ok := widget.(interface {
		ProcessLayout([]WidgetPlacement) ([]WidgetPlacement, error)
	}); ok {
		return provider.ProcessLayout(placements)
	}
	if hook, ok := domOverride[interface {
		ProcessLayout([]WidgetPlacement) []WidgetPlacement
	}](widget); ok {
		return hook.ProcessLayout(placements), nil
	}
	if provider, ok := widget.(interface {
		ProcessLayout([]WidgetPlacement) []WidgetPlacement
	}); ok {
		return provider.ProcessLayout(placements), nil
	}
	return placements, nil
}

// layoutWidgetExtrema returns widget._extrema (Python's Widget._extrema).
func layoutWidgetExtrema(widget any) txrender.Extrema {
	if w := widgetOf(widget); w != nil {
		return w.Extrema
	}
	if provider, ok := widget.(interface{ Extrema() txrender.Extrema }); ok {
		return provider.Extrema()
	}
	return txrender.Extrema{}
}

// layoutSetWidgetExtrema stores extrema on widget (Python's `self._extrema = ...`).
func layoutSetWidgetExtrema(widget any, extrema txrender.Extrema) {
	if w := widgetOf(widget); w != nil {
		w.SetExtrema(extrema)
		return
	}
	if provider, ok := widget.(interface{ SetExtrema(txrender.Extrema) }); ok {
		provider.SetExtrema(extrema)
	}
}

// layoutWidgetHasRelativeChildrenWidth reports whether any child (or progeny)
// has a relative width (Python's Widget._has_relative_children_width).
func layoutWidgetHasRelativeChildrenWidth(widget any) bool {
	if !layoutWidgetIsContainer(widget) {
		return false
	}
	for _, child := range layoutWidgetChildren(widget) {
		styles := layoutWidgetStyles(child)
		if styles == nil {
			continue
		}
		if styles.Expand() == txcsstypes.Expand("optimal") {
			continue
		}
		if styles.Display() == txcsstypes.DisplayNone {
			continue
		}
		width := styles.Width()
		if width == nil {
			continue
		}
		if styles.IsRelativeWidth() || (width.IsAuto() && layoutWidgetHasRelativeChildrenWidth(child)) {
			return true
		}
	}
	return false
}

// layoutWidgetHasRelativeChildrenHeight reports whether any child (or progeny)
// has a relative height (Python's Widget._has_relative_children_height).
func layoutWidgetHasRelativeChildrenHeight(widget any) bool {
	if !layoutWidgetIsContainer(widget) {
		return false
	}
	for _, child := range layoutWidgetChildren(widget) {
		styles := layoutWidgetStyles(child)
		if styles == nil {
			continue
		}
		if styles.Display() == txcsstypes.DisplayNone {
			continue
		}
		height := styles.Height()
		if height == nil {
			continue
		}
		if styles.IsRelativeHeight() || (height.IsAuto() && layoutWidgetHasRelativeChildrenHeight(child)) {
			return true
		}
	}
	return false
}

// layoutWidgetIsContainer returns widget.is_container.
func layoutWidgetIsContainer(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.callIsContainer()
	}
	if provider, ok := widget.(interface{ IsContainer() bool }); ok {
		return provider.IsContainer()
	}
	if children := layoutWidgetChildren(widget); len(children) > 0 {
		return true
	}
	return false
}

// layoutWidgetIsScrollable returns widget.is_scrollable.
func layoutWidgetIsScrollable(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.callIsScrollable()
	}
	if provider, ok := widget.(interface{ IsScrollable() bool }); ok {
		return provider.IsScrollable()
	}
	return layoutWidgetIsContainer(widget)
}

// layoutWidgetLoading returns widget.loading (default false).
func layoutWidgetLoading(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.Loading()
	}
	if provider, ok := widget.(interface{ Loading() bool }); ok {
		return provider.Loading()
	}
	return false
}

// layoutWidgetShowVerticalScrollbar returns widget.show_vertical_scrollbar.
func layoutWidgetShowVerticalScrollbar(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.ShowVerticalScrollbar()
	}
	if provider, ok := widget.(interface{ ShowVerticalScrollbar() bool }); ok {
		return provider.ShowVerticalScrollbar()
	}
	return false
}

// layoutWidgetShowHorizontalScrollbar returns widget.show_horizontal_scrollbar.
func layoutWidgetShowHorizontalScrollbar(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.ShowHorizontalScrollbar()
	}
	if provider, ok := widget.(interface{ ShowHorizontalScrollbar() bool }); ok {
		return provider.ShowHorizontalScrollbar()
	}
	return false
}

// layoutWidgetOuterSize returns widget.outer_size.
func layoutWidgetOuterSize(widget any) txgeom.Size {
	if w := widgetOf(widget); w != nil {
		return w.OuterSize()
	}
	if provider, ok := widget.(interface{ OuterSize() txgeom.Size }); ok {
		return provider.OuterSize()
	}
	return txgeom.Size{}
}

// layoutWidgetContainerSize returns widget.container_size.
func layoutWidgetContainerSize(widget any) txgeom.Size {
	if w := widgetOf(widget); w != nil {
		return w.ContainerSize()
	}
	if provider, ok := widget.(interface{ ContainerSize() txgeom.Size }); ok {
		return provider.ContainerSize()
	}
	return txgeom.Size{}
}

// layoutWidgetVirtualSize returns widget.virtual_size.
func layoutWidgetVirtualSize(widget any) txgeom.Size {
	if w := widgetOf(widget); w != nil {
		return w.VirtualSize()
	}
	if provider, ok := widget.(interface{ VirtualSize() txgeom.Size }); ok {
		return provider.VirtualSize()
	}
	return txgeom.Size{}
}

// layoutWidgetRegion returns widget.region.
func layoutWidgetRegion(widget any) txgeom.Region {
	if hook, ok := domOverride[interface{ Region() txgeom.Region }](widget); ok {
		return hook.Region()
	}
	if w := widgetOf(widget); w != nil {
		return w.Region()
	}
	if provider, ok := widget.(interface{ Region() txgeom.Region }); ok {
		return provider.Region()
	}
	return txgeom.Region{}
}

// layoutWidgetContentRegion returns widget.content_region.
func layoutWidgetContentRegion(widget any) txgeom.Region {
	if hook, ok := domOverride[interface{ ContentRegion() txgeom.Region }](widget); ok {
		return hook.ContentRegion()
	}
	if w := widgetOf(widget); w != nil {
		return w.ContentRegion()
	}
	if provider, ok := widget.(interface{ ContentRegion() txgeom.Region }); ok {
		return provider.ContentRegion()
	}
	region := layoutWidgetRegion(widget)
	if styles := layoutWidgetStyles(widget); styles != nil {
		return region.Shrink(styles.Gutter())
	}
	return txgeom.Region{}
}

// layoutWidgetScrollableContentRegion returns widget.scrollable_content_region.
func layoutWidgetScrollableContentRegion(widget any) txgeom.Region {
	if hook, ok := domOverride[interface{ ScrollableContentRegion() txgeom.Region }](widget); ok {
		return hook.ScrollableContentRegion()
	}
	if w := widgetOf(widget); w != nil {
		return w.ScrollableContentRegion()
	}
	if provider, ok := widget.(interface{ ScrollableContentRegion() txgeom.Region }); ok {
		return provider.ScrollableContentRegion()
	}
	region := layoutWidgetRegion(widget)
	if styles := layoutWidgetStyles(widget); styles != nil {
		return region.Shrink(styles.Gutter()).Shrink(layoutWidgetScrollbarGutter(widget))
	}
	return txgeom.Region{}
}

// layoutWidgetScrollbarSizeVertical returns widget.scrollbar_size_vertical.
func layoutWidgetScrollbarSizeVertical(widget any) int {
	if w := widgetOf(widget); w != nil {
		return w.ScrollbarSizeVertical()
	}
	if provider, ok := widget.(interface{ ScrollbarSizeVertical() int }); ok {
		return provider.ScrollbarSizeVertical()
	}
	if styles := layoutWidgetStyles(widget); styles != nil {
		if (styles.ScrollbarGutter() == txcsstypes.ScrollbarGutterStable && styles.OverflowY() == txcsstypes.OverflowAuto) ||
			layoutWidgetShowVerticalScrollbar(widget) {
			return styles.ScrollbarSizeVertical()
		}
	}
	return 0
}

// layoutWidgetScrollbarSizeHorizontal returns widget.scrollbar_size_horizontal.
func layoutWidgetScrollbarSizeHorizontal(widget any) int {
	if w := widgetOf(widget); w != nil {
		return w.ScrollbarSizeHorizontal()
	}
	if provider, ok := widget.(interface{ ScrollbarSizeHorizontal() int }); ok {
		return provider.ScrollbarSizeHorizontal()
	}
	if styles := layoutWidgetStyles(widget); styles != nil && layoutWidgetShowHorizontalScrollbar(widget) {
		return styles.ScrollbarSizeHorizontal()
	}
	return 0
}

// layoutWidgetScrollbarGutter returns widget.scrollbar_gutter.
func layoutWidgetScrollbarGutter(widget any) txgeom.Spacing {
	if w := widgetOf(widget); w != nil {
		return w.ScrollbarGutterSpacing()
	}
	if provider, ok := widget.(interface{ ScrollbarGutter() txgeom.Spacing }); ok {
		return provider.ScrollbarGutter()
	}
	if provider, ok := widget.(interface{ ScrollbarGutterSpacing() txgeom.Spacing }); ok {
		return provider.ScrollbarGutterSpacing()
	}
	return txgeom.Spacing{Right: layoutWidgetScrollbarSizeVertical(widget), Bottom: layoutWidgetScrollbarSizeHorizontal(widget)}
}

// layoutWidgetGutter returns widget.gutter (styles gutter plus scrollbar gutter).
func layoutWidgetGutter(widget any) txgeom.Spacing {
	if w := widgetOf(widget); w != nil {
		return w.Gutter()
	}
	if provider, ok := widget.(interface{ Gutter() txgeom.Spacing }); ok {
		return provider.Gutter()
	}
	if styles := layoutWidgetStyles(widget); styles != nil {
		return styles.Gutter().Add(layoutWidgetScrollbarGutter(widget))
	}
	return txgeom.Spacing{}
}

// layoutWidgetScrollbarsEnabled returns widget.scrollbars_enabled.
func layoutWidgetScrollbarsEnabled(widget any) (bool, bool) {
	if w := widgetOf(widget); w != nil {
		return w.ScrollbarsEnabled()
	}
	if provider, ok := widget.(interface{ ScrollbarsEnabled() (bool, bool) }); ok {
		return provider.ScrollbarsEnabled()
	}
	if !layoutWidgetIsScrollable(widget) {
		return false, false
	}
	return layoutWidgetShowVerticalScrollbar(widget), layoutWidgetShowHorizontalScrollbar(widget)
}

// layoutWidgetScrollOffset returns widget.scroll_offset.
func layoutWidgetScrollOffset(widget any) txgeom.Offset {
	if w := widgetOf(widget); w != nil {
		return w.ScrollOffset()
	}
	if provider, ok := widget.(interface{ ScrollOffset() txgeom.Offset }); ok {
		return provider.ScrollOffset()
	}
	return txgeom.Offset{}
}

// layoutWidgetGetScrollableRegion calls widget._get_scrollable_region(region).
func layoutWidgetGetScrollableRegion(widget any, region txgeom.Region) (txgeom.Region, error) {
	if hook, ok := domOverride[interface {
		GetScrollableRegion(txgeom.Region) (txgeom.Region, error)
	}](widget); ok {
		return hook.GetScrollableRegion(region)
	}
	if provider, ok := widget.(interface {
		GetScrollableRegion(txgeom.Region) (txgeom.Region, error)
	}); ok {
		return provider.GetScrollableRegion(region)
	}
	if w := widgetOf(widget); w != nil {
		return w.GetScrollableRegion(region), nil
	}
	if provider, ok := widget.(interface {
		GetScrollableRegion(txgeom.Region) txgeom.Region
	}); ok {
		return provider.GetScrollableRegion(region), nil
	}
	showVertical, showHorizontal := layoutWidgetScrollbarsEnabled(widget)
	styles := layoutWidgetStyles(widget)
	if styles == nil {
		return region, nil
	}
	scrollbarSizeHorizontal := styles.ScrollbarSizeHorizontal()
	scrollbarSizeVertical := styles.ScrollbarSizeVertical()
	if !showVertical || scrollbarSizeVertical == 0 {
		showVertical = false
	}
	if !showHorizontal || scrollbarSizeHorizontal == 0 {
		showHorizontal = false
	}
	if styles.ScrollbarGutter() == txcsstypes.ScrollbarGutterStable {
		showVertical = true
		scrollbarSizeVertical = styles.ScrollbarSizeVertical()
	}
	switch {
	case showHorizontal && showVertical:
		region, _, _, _ = region.Split(-scrollbarSizeVertical, -scrollbarSizeHorizontal)
	case showVertical:
		region, _ = region.SplitVertical(-scrollbarSizeVertical)
	case showHorizontal:
		region, _ = region.SplitHorizontal(-scrollbarSizeHorizontal)
	}
	return region, nil
}

// ScrollbarPlacement is a chrome widget (typically a scrollbar) paired with
// its region (Python's tuple returned by Widget._arrange_scrollbars).
type ScrollbarPlacement struct {
	Widget any
	Region txgeom.Region
}

// layoutWidgetArrangeScrollbars calls widget._arrange_scrollbars(region),
// returning the chrome widgets and regions.
func layoutWidgetArrangeScrollbars(widget any, region txgeom.Region) ([]ScrollbarPlacement, error) {
	if hook, ok := domOverride[interface {
		ArrangeScrollbars(txgeom.Region) ([]ScrollbarPlacement, error)
	}](widget); ok {
		return hook.ArrangeScrollbars(region)
	}
	if provider, ok := widget.(interface {
		ArrangeScrollbars(txgeom.Region) ([]ScrollbarPlacement, error)
	}); ok {
		return provider.ArrangeScrollbars(region)
	}
	if w := widgetOf(widget); w != nil {
		return w.ArrangeScrollbars(region), nil
	}
	if provider, ok := widget.(interface {
		ArrangeScrollbars(txgeom.Region) []ScrollbarPlacement
	}); ok {
		return provider.ArrangeScrollbars(region), nil
	}
	showVertical, showHorizontal := layoutWidgetScrollbarsEnabled(widget)
	scrollbarSizeHorizontal := layoutWidgetScrollbarSizeHorizontal(widget)
	scrollbarSizeVertical := layoutWidgetScrollbarSizeVertical(widget)
	if !showVertical || scrollbarSizeVertical == 0 {
		showVertical = false
	}
	if !showHorizontal || scrollbarSizeHorizontal == 0 {
		showHorizontal = false
	}
	var placements []ScrollbarPlacement
	setScrollbarWindow := func(scrollbar any, virtualSize, windowSize int) {
		if scrollbar == nil {
			return
		}
		if sb, ok := scrollbar.(interface{ SetWindowVirtualSize(int) error }); ok {
			_ = sb.SetWindowVirtualSize(virtualSize)
		}
		if sb, ok := scrollbar.(interface{ SetWindowSize(int) error }); ok {
			_ = sb.SetWindowSize(windowSize)
		}
	}
	switch {
	case showHorizontal && showVertical:
		windowRegion, verticalRegion, horizontalRegion, cornerGap := region.Split(
			region.Width-scrollbarSizeVertical,
			region.Height-scrollbarSizeHorizontal,
		)
		if !cornerGap.IsZero() {
			placements = append(placements, ScrollbarPlacement{
				Widget: layoutWidgetScrollbarCorner(widget),
				Region: cornerGap,
			})
		}
		if !verticalRegion.IsZero() {
			scrollbar := layoutWidgetVerticalScrollbar(widget)
			setScrollbarWindow(scrollbar, layoutWidgetVirtualSize(widget).Height, windowRegion.Height)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: verticalRegion})
		}
		if !horizontalRegion.IsZero() {
			scrollbar := layoutWidgetHorizontalScrollbar(widget)
			setScrollbarWindow(scrollbar, layoutWidgetVirtualSize(widget).Width, windowRegion.Width)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: horizontalRegion})
		}
	case showVertical:
		windowRegion, scrollbarRegion := region.SplitVertical(region.Width - scrollbarSizeVertical)
		if !scrollbarRegion.IsZero() {
			scrollbar := layoutWidgetVerticalScrollbar(widget)
			setScrollbarWindow(scrollbar, layoutWidgetVirtualSize(widget).Height, windowRegion.Height)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: scrollbarRegion})
		}
	case showHorizontal:
		windowRegion, scrollbarRegion := region.SplitHorizontal(region.Height - scrollbarSizeHorizontal)
		if !scrollbarRegion.IsZero() {
			scrollbar := layoutWidgetHorizontalScrollbar(widget)
			setScrollbarWindow(scrollbar, layoutWidgetVirtualSize(widget).Width, windowRegion.Width)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: scrollbarRegion})
		}
	}
	return placements, nil
}

// layoutWidgetVerticalScrollbar returns widget.vertical_scrollbar.
func layoutWidgetVerticalScrollbar(widget any) any {
	if w := widgetOf(widget); w != nil {
		return w.VerticalScrollbar()
	}
	if provider, ok := widget.(interface{ VerticalScrollbar() any }); ok {
		return provider.VerticalScrollbar()
	}
	return nil
}

// layoutWidgetHorizontalScrollbar returns widget.horizontal_scrollbar.
func layoutWidgetHorizontalScrollbar(widget any) any {
	if w := widgetOf(widget); w != nil {
		return w.HorizontalScrollbar()
	}
	if provider, ok := widget.(interface{ HorizontalScrollbar() any }); ok {
		return provider.HorizontalScrollbar()
	}
	return nil
}

// layoutWidgetScrollbarCorner returns widget.scrollbar_corner.
func layoutWidgetScrollbarCorner(widget any) any {
	if w := widgetOf(widget); w != nil {
		return w.ScrollbarCorner()
	}
	if provider, ok := widget.(interface{ ScrollbarCorner() any }); ok {
		return provider.ScrollbarCorner()
	}
	return nil
}

// layoutWidgetRenderWidget returns widget._render_widget (the cover widget if
// set, otherwise the widget itself).
func layoutWidgetRenderWidget(widget any) any {
	if cover := layoutWidgetCoverWidget(widget); cover != nil {
		return cover
	}
	return widget
}

// layoutWidgetCoverWidget returns widget._cover_widget (or nil).
func layoutWidgetCoverWidget(widget any) any {
	if w := widgetOf(widget); w != nil {
		return w.CoverWidget()
	}
	if provider, ok := widget.(interface{ CoverWidget() any }); ok {
		return provider.CoverWidget()
	}
	return nil
}

// layoutWidgetAnchored returns widget._anchored.
func layoutWidgetAnchored(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.IsAnchored()
	}
	if provider, ok := widget.(interface{ Anchored() bool }); ok {
		return provider.Anchored()
	}
	return false
}

// layoutWidgetAnchorReleased returns widget._anchor_released.
func layoutWidgetAnchorReleased(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.AnchorReleased()
	}
	if provider, ok := widget.(interface{ AnchorReleased() bool }); ok {
		return provider.AnchorReleased()
	}
	return false
}

// layoutWidgetSetScrollY sets the widget's scroll_y reactive.
func layoutWidgetSetScrollY(widget any, value float64) {
	if w := widgetOf(widget); w != nil {
		_ = w.SetScrollY(value)
		return
	}
	if hook, ok := domOverride[interface{ SetScrollY(float64) error }](widget); ok {
		_ = hook.SetScrollY(value)
		return
	}
	if setter, ok := widget.(interface{ SetScrollY(float64) error }); ok {
		_ = setter.SetScrollY(value)
	}
}

// layoutWidgetSetScrollTargetY sets the widget's scroll_target_y reactive.
func layoutWidgetSetScrollTargetY(widget any, value float64) {
	if w := widgetOf(widget); w != nil {
		_ = w.SetScrollTargetY(value)
		return
	}
	if hook, ok := domOverride[interface{ SetScrollTargetY(float64) error }](widget); ok {
		_ = hook.SetScrollTargetY(value)
		return
	}
	if setter, ok := widget.(interface{ SetScrollTargetY(float64) error }); ok {
		_ = setter.SetScrollTargetY(value)
	}
}

// layoutWidgetSetScrollbarPosition sets the position on a scrollbar widget.
func layoutWidgetSetScrollbarPosition(scrollbar any, value float64) {
	if scrollbar == nil {
		return
	}
	if sb, ok := scrollbar.(interface{ SetPosition(float64) error }); ok {
		_ = sb.SetPosition(value)
		return
	}
	if sb, ok := domOverride[interface{ SetPosition(float64) error }](scrollbar); ok {
		_ = sb.SetPosition(value)
	}
}

// layoutWidgetExchangeRepaintRegions calls widget._exchange_repaint_regions().
func layoutWidgetExchangeRepaintRegions(widget any) []txgeom.Region {
	if w := widgetOf(widget); w != nil {
		return w.ExchangeRepaintRegions()
	}
	if provider, ok := widget.(interface{ ExchangeRepaintRegions() []txgeom.Region }); ok {
		return provider.ExchangeRepaintRegions()
	}
	return nil
}

// layoutWidgetRenderLines calls widget.render_lines(crop).
func layoutWidgetRenderLines(widget any, crop txgeom.Region) ([]*txrender.Strip, error) {
	if provider, ok := widget.(interface {
		RenderLines(txgeom.Region) ([]*txrender.Strip, error)
	}); ok {
		return provider.RenderLines(crop)
	}
	if hook, ok := domOverride[interface {
		RenderLines(txgeom.Region) []*txrender.Strip
	}](widget); ok {
		return hook.RenderLines(crop), nil
	}
	if provider, ok := widget.(interface {
		RenderLines(txgeom.Region) []*txrender.Strip
	}); ok {
		return provider.RenderLines(crop), nil
	}
	if w := widgetOf(widget); w != nil {
		return w.RenderLines(crop), nil
	}
	return nil, nil
}

// layoutWidgetRenderLine calls widget.render_line(y).
func layoutWidgetRenderLine(widget any, y int) (*txrender.Strip, error) {
	if provider, ok := widget.(interface {
		RenderLine(int) (*txrender.Strip, error)
	}); ok {
		return provider.RenderLine(y)
	}
	if hook, ok := domOverride[interface{ RenderLine(int) *txrender.Strip }](widget); ok {
		return hook.RenderLine(y), nil
	}
	if provider, ok := widget.(interface{ RenderLine(int) *txrender.Strip }); ok {
		return provider.RenderLine(y), nil
	}
	if w := widgetOf(widget); w != nil {
		return w.RenderLine(y), nil
	}
	return nil, nil
}

// layoutWidgetRichStyle returns widget.rich_style.
func layoutWidgetRichStyle(widget any) rich.Style {
	if w := widgetOf(widget); w != nil {
		return w.RichStyle()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.RichStyle()
	}
	if provider, ok := widget.(interface{ RichStyle() rich.Style }); ok {
		return provider.RichStyle()
	}
	return rich.NullStyle()
}

// layoutWidgetBackgroundColors returns widget.background_colors.
func layoutWidgetBackgroundColors(widget any) (txcolor.Color, txcolor.Color) {
	if w := widgetOf(widget); w != nil {
		return w.BackgroundColors()
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.BackgroundColors()
	}
	if provider, ok := widget.(interface {
		BackgroundColors() (txcolor.Color, txcolor.Color)
	}); ok {
		return provider.BackgroundColors()
	}
	styles := layoutWidgetStyles(widget)
	if styles != nil {
		return txcolor.Transparent, styles.Background()
	}
	return txcolor.Transparent, txcolor.Transparent
}

// layoutWidgetOpacity returns widget.opacity (Python's Widget.opacity, which
// multiplies the opacity of ancestors).
func layoutWidgetOpacity(widget any) float64 {
	if w := widgetOf(widget); w != nil {
		return w.Opacity()
	}
	return 1.0
}

// layoutWidgetParent returns widget.parent (or nil).
func layoutWidgetParent(widget any) any {
	if w := widgetOf(widget); w != nil {
		if parent := w.ParentNode(); parent != nil {
			return parent
		}
		return nil
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.ParentNode()
	}
	if provider, ok := widget.(interface{ Parent() any }); ok {
		return provider.Parent()
	}
	return nil
}

// layoutWidgetAutoLinks returns widget.auto_links (default true).
func layoutWidgetAutoLinks(widget any) bool {
	if w := widgetOf(widget); w != nil {
		return w.AutoLinks()
	}
	if provider, ok := widget.(interface{ AutoLinks() bool }); ok {
		return provider.AutoLinks()
	}
	if widget == nil {
		return false
	}
	return true
}

// layoutWidgetHoverStyle returns widget.hover_style as a textual Style.
func layoutWidgetHoverStyle(widget any) Style {
	if w := widgetOf(widget); w != nil {
		return StyleFromRichStyle(w.HoverStyle())
	}
	if provider, ok := widget.(interface{ HoverStyle() Style }); ok {
		return provider.HoverStyle()
	}
	if provider, ok := widget.(interface{ HoverStyle() *rich.Style }); ok {
		if style := provider.HoverStyle(); style != nil {
			return StyleFromRichStyle(*style)
		}
	}
	return NullStyle
}

// layoutWidgetLinkStyleHover returns widget.link_style_hover as a rich Style.
func layoutWidgetLinkStyleHover(widget any) (rich.Style, bool) {
	if w := widgetOf(widget); w != nil {
		return w.LinkStyleHover(), true
	}
	if provider, ok := widget.(interface{ LinkStyleHover() *rich.Style }); ok {
		if style := provider.LinkStyleHover(); style != nil {
			return *style, true
		}
		return rich.NullStyle(), false
	}
	return rich.NullStyle(), false
}

// layoutWidgetBorderTitle returns widget._border_title (or nil).
func layoutWidgetBorderTitle(widget any) *Content {
	if w := widgetOf(widget); w != nil {
		return w.BorderTitle()
	}
	if provider, ok := widget.(interface{ BorderTitle() *Content }); ok {
		return provider.BorderTitle()
	}
	return nil
}

// layoutWidgetBorderSubtitle returns widget._border_subtitle (or nil).
func layoutWidgetBorderSubtitle(widget any) *Content {
	if w := widgetOf(widget); w != nil {
		return w.BorderSubtitle()
	}
	if provider, ok := widget.(interface{ BorderSubtitle() *Content }); ok {
		return provider.BorderSubtitle()
	}
	return nil
}

// layoutWidgetTitleStyleInformation returns
// widget._get_title_style_information(background) as (color, background,
// style).
func layoutWidgetTitleStyleInformation(widget any, background txcolor.Color) (txcolor.Color, txcolor.Color, Style) {
	return layoutWidgetLabelStyleInformation(widget, background, true)
}

// layoutWidgetSubtitleStyleInformation returns
// widget._get_subtitle_style_information(background).
func layoutWidgetSubtitleStyleInformation(widget any, background txcolor.Color) (txcolor.Color, txcolor.Color, Style) {
	return layoutWidgetLabelStyleInformation(widget, background, false)
}

// layoutWidgetLabelStyleInformation implements the title/subtitle style
// information lookup, falling back to the styles rules.
func layoutWidgetLabelStyleInformation(widget any, background txcolor.Color, title bool) (txcolor.Color, txcolor.Color, Style) {
	if title {
		if hook, ok := domOverride[interface {
			GetTitleStyleInformation(txcolor.Color) (txcolor.Color, txcolor.Color, Style)
		}](widget); ok {
			return hook.GetTitleStyleInformation(background)
		}
	} else {
		if hook, ok := domOverride[interface {
			GetSubtitleStyleInformation(txcolor.Color) (txcolor.Color, txcolor.Color, Style)
		}](widget); ok {
			return hook.GetSubtitleStyleInformation(background)
		}
	}
	styles := layoutWidgetStyles(widget)
	if styles == nil {
		return txcolor.Transparent, txcolor.Transparent, NullStyle
	}
	var color, bg txcolor.Color
	var textStyle rich.Style
	if title {
		if styles.AutoBorderTitleColor() {
			color = background.GetContrastText(styles.BorderTitleColor().A)
		} else {
			color = styles.BorderTitleColor()
		}
		bg = styles.BorderTitleBackground()
		textStyle = styles.BorderTitleStyle()
	} else {
		if styles.AutoBorderSubtitleColor() {
			color = background.GetContrastText(styles.BorderSubtitleColor().A)
		} else {
			color = styles.BorderSubtitleColor()
		}
		bg = styles.BorderSubtitleBackground()
		textStyle = styles.BorderSubtitleStyle()
	}
	return color, bg, StyleFromRichStyle(textStyle)
}

// layoutWidgetGetLineFilters returns widget.get_line_filters().
func layoutWidgetGetLineFilters(widget any) []Filter {
	if w := widgetOf(widget); w != nil {
		return w.GetLineFilters()
	}
	if a := appOf(layoutWidgetApp(widget)); a != nil {
		return a.GetLineFilters()
	}
	if provider, ok := widget.(interface{ GetLineFilters() []Filter }); ok {
		return provider.GetLineFilters()
	}
	if provider, ok := layoutWidgetApp(widget).(interface{ GetLineFilters() []Filter }); ok {
		return provider.GetLineFilters()
	}
	return nil
}

// filterAdapter adapts a LineFilterApplier to the Filter interface.
type filterAdapter struct {
	applier txrender.LineFilterApplier
}

func (f filterAdapter) Apply(segments []rich.Segment, background txcolor.Color) []rich.Segment {
	return f.applier.Apply(segments, background)
}

func (f filterAdapter) IsEnabled() bool { return true }

// ---------------------------------------------------------------------------
// Box model resolution (Widget._get_box_model fallback)
// ---------------------------------------------------------------------------

// boxModelConstrainProvider is implemented by widgets that can resolve their
// box model with the constrain_width option (used by GridLayout).
type boxModelConstrainProvider interface {
	GetBoxModelConstrain(container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) (txrender.BoxModel, error)
}

// layoutWidgetGetBoxModel resolves widget._get_box_model(...).
//
// It prefers the widget's own implementation (BoxModelProvider or a
// constrain-aware method) and falls back to a faithful port of
// Widget._get_box_model.
func layoutWidgetGetBoxModel(widget any, container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) (txrender.BoxModel, error) {
	if widget == nil {
		return txrender.NewBoxModel(txcss.ResolveRatFromInt(0), txcss.ResolveRatFromInt(0), txgeom.Spacing{}), nil
	}
	if provider, ok := domOverride[boxModelConstrainProvider](widget); ok {
		return provider.GetBoxModelConstrain(container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
	}
	if provider, ok := widget.(interface {
		GetBoxModelConstrain(txgeom.Size, txgeom.Size, *big.Rat, *big.Rat, bool, bool) (txrender.BoxModel, error)
	}); ok {
		return provider.GetBoxModelConstrain(container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
	}
	if provider, ok := domOverride[interface {
		GetBoxModelWithConstrain(txgeom.Size, txgeom.Size, *big.Rat, *big.Rat, bool, bool) (txrender.BoxModel, error)
	}](widget); ok {
		return provider.GetBoxModelWithConstrain(container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
	}
	if provider, ok := widget.(interface {
		GetBoxModelWithConstrain(txgeom.Size, txgeom.Size, *big.Rat, *big.Rat, bool, bool) (txrender.BoxModel, error)
	}); ok {
		return provider.GetBoxModelWithConstrain(container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
	}
	if constrainWidth {
		return layoutDefaultBoxModel(widget, container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
	}
	if provider, ok := domOverride[txcss.BoxModelProvider](widget); ok {
		return provider.GetBoxModel(container, viewport, widthFraction, heightFraction, greedy)
	}
	if provider, ok := widget.(interface {
		GetBoxModel(txgeom.Size, txgeom.Size, *big.Rat, *big.Rat, bool) (txrender.BoxModel, error)
	}); ok {
		return provider.GetBoxModel(container, viewport, widthFraction, heightFraction, greedy)
	}
	if provider, ok := widget.(interface {
		GetBoxModel(txgeom.Size, txgeom.Size, *big.Rat, *big.Rat, bool) (*txrender.BoxModel, error)
	}); ok {
		model, err := provider.GetBoxModel(container, viewport, widthFraction, heightFraction, greedy)
		if err != nil || model == nil {
			return txrender.BoxModel{}, err
		}
		return *model, nil
	}
	if w := widgetOf(widget); w != nil {
		return w.GetBoxModel(container, viewport, widthFraction, heightFraction, greedy)
	}
	return layoutDefaultBoxModel(widget, container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
}

// layoutResolveExtrema is a port of Widget._resolve_extrema.
func layoutResolveExtrema(styles *txcss.RenderStyles, container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat) (txrender.Extrema, error) {
	margin := styles.Margin()
	container = container.Sub(txgeom.Size{Width: margin.Width(), Height: margin.Height()})
	var gutterWidth, gutterHeight int
	if styles.BoxSizing() == txcsstypes.BoxSizingBorderBox {
		gutterWidth, gutterHeight = styles.Gutter().Totals()
	}
	resolve := func(scalar *txcssscalar.Scalar, fraction *big.Rat, gutter int) (*big.Rat, error) {
		if scalar == nil {
			return nil, nil
		}
		value, err := scalar.Resolve(container, viewport, fraction)
		if err != nil {
			return nil, err
		}
		return new(big.Rat).Sub(value, txcss.ResolveRatFromInt(gutter)), nil
	}
	minWidth, err := resolve(styles.MinWidth(), widthFraction, gutterWidth)
	if err != nil {
		return txrender.Extrema{}, err
	}
	maxWidth, err := resolve(styles.MaxWidth(), widthFraction, gutterWidth)
	if err != nil {
		return txrender.Extrema{}, err
	}
	minHeight, err := resolve(styles.MinHeight(), heightFraction, gutterHeight)
	if err != nil {
		return txrender.Extrema{}, err
	}
	maxHeight, err := resolve(styles.MaxHeight(), heightFraction, gutterHeight)
	if err != nil {
		return txrender.Extrema{}, err
	}
	return txrender.NewExtrema(minWidth, maxWidth, minHeight, maxHeight), nil
}

// layoutDefaultBoxModel is a faithful port of Widget._get_box_model, used when
// a widget does not provide its own implementation.
func layoutDefaultBoxModel(widget any, container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) (txrender.BoxModel, error) {
	styles := layoutWidgetStyles(widget)
	if styles == nil {
		width := txrender.RatClone(widthFraction)
		if width == nil {
			width = txcss.ResolveRatFromInt(container.Width)
		}
		height := txrender.RatClone(heightFraction)
		if height == nil {
			height = txcss.ResolveRatFromInt(container.Height)
		}
		return txrender.NewBoxModel(width, height, txgeom.Spacing{}), nil
	}
	isBorderBox := styles.BoxSizing() == txcsstypes.BoxSizingBorderBox
	gutter := styles.Gutter()
	margin := styles.Margin()
	gutterWidth, gutterHeight := gutter.Totals()

	stylesWidth := styles.Width()
	if !greedy && stylesWidth != nil && stylesWidth.IsFraction() {
		auto := txcssscalar.NewScalar(1, txcssscalar.UnitAuto, txcssscalar.UnitWidth)
		stylesWidth = &auto
	}
	isAutoWidth := stylesWidth != nil && stylesWidth.IsAuto()
	stylesHeight := styles.Height()
	isAutoHeight := stylesHeight != nil && stylesHeight.IsAuto()

	contentContainer := container.Sub(txgeom.Size{Width: gutterWidth, Height: gutterHeight})
	extrema, err := layoutResolveExtrema(styles, container, viewport, widthFraction, heightFraction)
	if err != nil {
		return txrender.BoxModel{}, err
	}
	layoutSetWidgetExtrema(widget, extrema)

	marginSize := txgeom.Size{Width: margin.Width(), Height: margin.Height()}
	containerMinusMargin := container.Sub(marginSize)
	contentMinusMargin := contentContainer.Sub(marginSize)

	var contentWidth *big.Rat
	switch {
	case stylesWidth == nil:
		// No width specified, fill available space.
		contentWidth = txcss.ResolveRatFromInt(contentContainer.Width - margin.Width())
	case isAutoWidth:
		width, err := layoutWidgetGetContentWidth(widget, contentMinusMargin, viewport)
		if err != nil {
			return txrender.BoxModel{}, err
		}
		contentWidth = txcss.ResolveRatFromInt(width)
		if (styles.OverflowX() == txcsstypes.OverflowAuto && styles.ScrollbarGutter() == txcsstypes.ScrollbarGutterStable) ||
			layoutWidgetShowVerticalScrollbar(widget) {
			contentWidth.Add(contentWidth, txcss.ResolveRatFromInt(styles.ScrollbarSizeVertical()))
		}
		if contentWidth.Cmp(txcss.ResolveRatFromInt(contentContainer.Width)) < 0 && layoutWidgetHasRelativeChildrenWidth(widget) {
			contentWidth = txcss.ResolveRatFromInt(contentContainer.Width)
		}
	default:
		width, err := stylesWidth.Resolve(containerMinusMargin, viewport, widthFraction)
		if err != nil {
			return txrender.BoxModel{}, err
		}
		contentWidth = width
		if isBorderBox {
			contentWidth.Sub(contentWidth, txcss.ResolveRatFromInt(gutterWidth))
		}
	}

	if extrema.MinWidth != nil {
		if contentWidth.Cmp(extrema.MinWidth) < 0 {
			contentWidth = txrender.RatClone(extrema.MinWidth)
		}
		if contentWidth.Sign() < 0 {
			contentWidth = new(big.Rat)
		}
	}
	if extrema.MaxWidth != nil && !(container.Width == 0 && !layoutScalarIsCells(styles.MaxWidth()) && layoutWidgetParentAutoWidth(widget)) {
		if contentWidth.Cmp(extrema.MaxWidth) > 0 {
			contentWidth = txrender.RatClone(extrema.MaxWidth)
		}
	}
	if contentWidth.Sign() < 0 {
		contentWidth = new(big.Rat)
	}
	if constrainWidth {
		maxWidth := txcss.ResolveRatFromInt(container.Width - gutterWidth)
		if contentWidth.Cmp(maxWidth) > 0 {
			contentWidth = maxWidth
		}
	}

	var contentHeight *big.Rat
	switch {
	case stylesHeight == nil:
		contentHeight = txcss.ResolveRatFromInt(contentContainer.Height - margin.Height())
	case isAutoHeight:
		height, err := layoutWidgetGetContentHeight(widget, contentMinusMargin, viewport, txrender.RatTruncInt(contentWidth))
		if err != nil {
			return txrender.BoxModel{}, err
		}
		contentHeight = txcss.ResolveRatFromInt(height)
		if (styles.OverflowY() == txcsstypes.OverflowAuto && styles.ScrollbarGutter() == txcsstypes.ScrollbarGutterStable) ||
			layoutWidgetShowHorizontalScrollbar(widget) {
			contentHeight.Add(contentHeight, txcss.ResolveRatFromInt(styles.ScrollbarSizeHorizontal()))
		}
		if contentHeight.Cmp(txcss.ResolveRatFromInt(contentContainer.Height)) < 0 && layoutWidgetHasRelativeChildrenHeight(widget) {
			contentHeight = txcss.ResolveRatFromInt(contentContainer.Height)
		}
	default:
		height, err := stylesHeight.Resolve(containerMinusMargin, viewport, heightFraction)
		if err != nil {
			return txrender.BoxModel{}, err
		}
		contentHeight = height
		if isBorderBox {
			contentHeight.Sub(contentHeight, txcss.ResolveRatFromInt(gutterHeight))
		}
	}

	if extrema.MinHeight != nil {
		if contentHeight.Cmp(extrema.MinHeight) < 0 {
			contentHeight = txrender.RatClone(extrema.MinHeight)
		}
		if contentHeight.Sign() < 0 {
			contentHeight = new(big.Rat)
		}
	}
	if extrema.MaxHeight != nil && !(container.Height == 0 && !layoutScalarIsCells(styles.MaxHeight()) && layoutWidgetParentAutoHeight(widget)) {
		if contentHeight.Cmp(extrema.MaxHeight) > 0 {
			contentHeight = txrender.RatClone(extrema.MaxHeight)
		}
	}
	if contentHeight.Sign() < 0 {
		contentHeight = new(big.Rat)
	}

	modelWidth := new(big.Rat).Add(contentWidth, txcss.ResolveRatFromInt(gutterWidth))
	modelHeight := new(big.Rat).Add(contentHeight, txcss.ResolveRatFromInt(gutterHeight))
	return txrender.NewBoxModel(modelWidth, modelHeight, margin), nil
}

// layoutScalarIsCells reports whether scalar is non-nil and uses the cells
// unit.
func layoutScalarIsCells(scalar *txcssscalar.Scalar) bool {
	return scalar != nil && scalar.IsCells()
}

// layoutWidgetParentAutoWidth reports whether the widget's parent has auto
// width (used for max_width resolution).
func layoutWidgetParentAutoWidth(widget any) bool {
	parent := layoutWidgetParent(widget)
	if parent == nil {
		return false
	}
	styles := layoutWidgetStyles(parent)
	return styles != nil && styles.IsAutoWidth()
}

// layoutWidgetParentAutoHeight reports whether the widget's parent has auto
// height.
func layoutWidgetParentAutoHeight(widget any) bool {
	parent := layoutWidgetParent(widget)
	if parent == nil {
		return false
	}
	styles := layoutWidgetStyles(parent)
	return styles != nil && styles.IsAutoHeight()
}

// ---------------------------------------------------------------------------
// Sorting helpers
// ---------------------------------------------------------------------------

// layoutComparePaintOrder compares two painting order tuples lexicographically
// (Python tuple comparison). It returns -1, 0 or 1.
func layoutComparePaintOrder(a, b []txgeom.PaintOrder) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for index := 0; index < limit; index++ {
		for component := 0; component < 3; component++ {
			if a[index][component] < b[index][component] {
				return -1
			}
			if a[index][component] > b[index][component] {
				return 1
			}
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}

// layoutSortByPaintOrderDesc sorts entries by painting order, descending,
// preserving insertion order for equal keys (Python's sorted(..., reverse=True)
// is stable).
func layoutSortByPaintOrderDesc(orders [][]txgeom.PaintOrder, indices []int) {
	sort.SliceStable(indices, func(i, j int) bool {
		return layoutComparePaintOrder(orders[indices[i]], orders[indices[j]]) > 0
	})
}

// ---------------------------------------------------------------------------
// Box model provider adapters
// ---------------------------------------------------------------------------

// layoutBoxWidget adapts a widget (referenced as any) to BoxModelProvider.
type layoutBoxWidget struct {
	widget any
}

// Styles returns the widget's render styles.
func (w layoutBoxWidget) Styles() *txcss.RenderStyles { return layoutWidgetStyles(w.widget) }

// GetBoxModel resolves the widget's box model.
func (w layoutBoxWidget) GetBoxModel(size txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
	return layoutWidgetGetBoxModel(w.widget, size, viewport, widthFraction, heightFraction, false, greedy)
}

// layoutBoxWidgets wraps a slice of widgets as BoxModelProviders.
func layoutBoxWidgets(widgets []any) []txcss.BoxModelProvider {
	providers := make([]txcss.BoxModelProvider, len(widgets))
	for index, widget := range widgets {
		providers[index] = layoutBoxWidget{widget: widget}
	}
	return providers
}

// layoutSameWidget reports whether a and b refer to the same widget
// (Python's `a is b`).
func layoutSameWidget(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	da, db := domNodeOf(a), domNodeOf(b)
	if da != nil || db != nil {
		return da != nil && da == db
	}
	aType, bType := reflect.TypeOf(a), reflect.TypeOf(b)
	if aType != bType || !aType.Comparable() {
		return false
	}
	return a == b
}

// layoutWidgetRender calls widget.render().
func layoutWidgetRender(widget any) (any, bool) {
	if w := widgetOf(widget); w != nil {
		return w.callRender(), true
	}
	if provider, ok := widget.(interface{ Render() any }); ok {
		return provider.Render(), true
	}
	if provider, ok := widget.(interface{ Render() (any, error) }); ok {
		value, _ := provider.Render()
		return value, true
	}
	return nil, false
}

// layoutWidgetVisual gets the Visual for a widget by calling
// visualize(widget, widget.render()) (Python's GridLayout auto_minimum).
func layoutWidgetVisual(widget any) (Visual, error) {
	renderable, _ := layoutWidgetRender(widget)
	return Visualize(widget, renderable)
}

// layoutWidgetIsSplit reports whether the widget is split
// (Python's Widget.styles.is_split).
func layoutWidgetIsSplit(widget any) bool {
	styles := layoutWidgetStyles(widget)
	return styles != nil && styles.IsSplit()
}

// layoutWidgetLayout returns the layout object for a widget (Python's
// Widget.layout: the styles layout, or the default VerticalLayout).
func layoutWidgetLayout(widget any) Layout {
	if w := widgetOf(widget); w != nil {
		if layout := w.Layout(); layout != nil {
			return layout
		}
	}
	if provider, ok := widget.(interface{ Layout() Layout }); ok {
		if layout := provider.Layout(); layout != nil {
			return layout
		}
	}
	if styles := layoutWidgetStyles(widget); styles != nil {
		switch layout := styles.Layout().(type) {
		case Layout:
			return layout
		case interface{ LayoutName() string }:
			if typed, err := GetLayout(layout.LayoutName()); err == nil {
				return typed
			}
		}
	}
	return NewVerticalLayout()
}

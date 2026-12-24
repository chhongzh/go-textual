package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txselection "github.com/chhongzh/go-textualize/selection"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// visual.go is a faithful Go port of textual/visual.py.
//
// A Visual is a Textual "Visual" object: analogous to a Rich renderable, but
// with support for transparency. Content, RichVisual and Padding are the
// concrete Visual implementations in Textual.
//
// Python's Visual is an abstract base class. In Go it is represented by the
// Visual interface, which Content, RichVisual and Padding (and any custom
// visual, such as renderables.Blank) implement. Python's `Visual.to_strips`
// classmethod is the package-level function VisualToStrips.

import (
	"fmt"
	"reflect"
	"strings"

	rich "github.com/chhongzh/go-rich"
)

// IsVisual checks if the given object is a Visual or supports the Visual
// protocol (Python's is_visual).
//
// Note: as in Python, the protocol check looks for a "textualize" attribute
// (exposed in Go as a Textualize method).
func IsVisual(obj any) bool {
	if obj == nil {
		return false
	}
	if _, ok := obj.(Visual); ok {
		return true
	}
	if _, ok := obj.(interface{ Textualize() }); ok {
		return true
	}
	return false
}

// RenderOptions holds additional options passed to Visual.RenderStrips
// (Python's RenderOptions dataclass).
type RenderOptions struct {
	// GetStyle is a callable to get a style (Python's get_style).
	GetStyle func(StyleOrString) Style
	// Rules is a mapping of style rules (Python's rules).
	Rules txcss.RulesMap
	// Selection is text selection information, or nil.
	Selection *txselection.Selection
	// SelectionStyle is the style of text selection, or nil.
	SelectionStyle *Style
	// PostStyle is an optional style to apply post render, or nil.
	PostStyle *Style
}

// SupportsVisual is an object that supports the visual protocol (Python's
// SupportsVisual protocol).
//
// Python's protocol declares visualize(widget, obj), although Visualize()
// invokes the method with no arguments; Go implementations normally expose a
// zero-argument Visualize method, but Visualize also supports the two argument
// form.
type SupportsVisual interface {
	Visualize(widget any, obj any) Visual
}

// VisualError is an error with the visual protocol (Python's VisualError).
type VisualError struct {
	Message string
}

// NewVisualError creates a VisualError.
func NewVisualError(message string) *VisualError {
	return &VisualError{Message: message}
}

// Error implements the error interface.
func (e *VisualError) Error() string { return e.Message }

// VisualType is any type accepted by Visualize: a Rich renderable, a
// SupportsVisual object or a Visual (Python's VisualType).
type VisualType = any

// Visualize gets a Visual instance from an object (Python's visualize).
//
// If the object does not support the Visual protocol and is a Rich renderable,
// it will be wrapped in a RichVisual.
//
// widget is the parent widget. markup is optional and defaults to true.
// A *VisualError is returned when no Visual could be returned to render obj.
func Visualize(widget any, obj any, markup ...bool) (Visual, error) {
	useMarkup := true
	if len(markup) > 0 {
		useMarkup = markup[0]
	}
	if obj == nil {
		return nil, NewVisualError(fmt.Sprintf(
			"unable to display '%s' type; must be a str, Rich renderable, or Textual Visual object",
			visualTypeName(obj),
		))
	}
	if visual, ok := obj.(Visual); ok {
		return visual, nil
	}

	// The visualize method should return a Visual if present.
	if result, _, found := visualCallVisualize(obj, widget); found {
		if result == nil {
			return nil, nil
		}
		if visual, ok := result.(Visual); ok {
			return visual, nil
		}
		if rich.IsRenderable(result) {
			return NewRichVisual(widget, rich.RichCastValue(result)), nil
		}
		return nil, nil
	}

	if text, ok := obj.(string); ok {
		if useMarkup {
			return ContentFromMarkup(text)
		}
		return NewContent(text), nil
	}

	if rich.IsRenderable(obj) {
		if richText, ok := obj.(*rich.Text); ok {
			opts := make([]RichTextOption, 0, 1)
			if console := visualWidgetConsole(widget); console != nil {
				opts = append(opts, WithRichTextConsole(console))
			}
			return ContentFromRichText(richText, opts...)
		}
		return NewRichVisual(widget, rich.RichCastValue(obj)), nil
	}

	return nil, NewVisualError(fmt.Sprintf(
		"unable to display '%s' type; must be a str, Rich renderable, or Textual Visual object",
		visualTypeName(obj),
	))
}

// visualTypeName returns the class name of obj, like Python's
// `obj.__class__.__name__`.
func visualTypeName(obj any) string {
	if obj == nil {
		return "NoneType"
	}
	value := reflect.ValueOf(obj)
	valueType := value.Type()
	if valueType.Kind() == reflect.Pointer && valueType.Elem().Name() != "" {
		return valueType.Elem().Name()
	}
	if valueType.Name() != "" {
		return valueType.Name()
	}
	return valueType.String()
}

// visualCallVisualize calls obj.Visualize using a typed protocol interface:
// Visualize() Visual (or any), or Visualize(widget, obj) Visual (SupportsVisual).
func visualCallVisualize(obj any, widget any) (result any, ok bool, found bool) {
	if obj == nil {
		return nil, false, false
	}
	switch value := obj.(type) {
	case interface{ Visualize() Visual }:
		return visualNormalizeNil(value.Visualize()), true, true
	case interface{ Visualize() any }:
		return visualNormalizeNil(value.Visualize()), true, true
	case SupportsVisual:
		return visualNormalizeNil(value.Visualize(widget, obj)), true, true
	case interface{ Visualize(widget any, obj any) any }:
		return visualNormalizeNil(value.Visualize(widget, obj)), true, true
	}
	return nil, false, false
}

// visualNormalizeNil converts a typed nil pointer result to a nil interface.
func visualNormalizeNil(result any) any {
	if result == nil {
		return nil
	}
	value := reflect.ValueOf(result)
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func:
		if value.IsNil() {
			return nil
		}
	}
	return result
}

// Visual is a Textual "Visual" object (Python's Visual ABC).
//
// It is analogous to a Rich renderable, but with support for transparency.
type Visual interface {
	// RenderStrips renders the Visual into a list of strips.
	//
	// width is the width of the desired render, height the height of the
	// desired render or nil for any height, style the base style to render on
	// top of, and options additional render options.
	RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip

	// GetOptimalWidth gets the optimal width of the Visual to display its
	// content. The exact definition of "optimal width" is dependent on the
	// Visual, but will typically be wide enough to display output without
	// cropping or wrapping, and without superfluous space.
	GetOptimalWidth(rules txcss.RulesMap, containerWidth int) int

	// GetMinimalWidth gets a minimal width (the smallest width before data
	// loss occurs). The default implementation returns 1.
	GetMinimalWidth(rules txcss.RulesMap) int

	// GetHeight gets the height of the Visual if rendered at the given width.
	GetHeight(rules txcss.RulesMap, width int) int
}

// visualDefaultMinimalWidth returns the default minimal width (1), matching
// Visual.get_minimal_width in Python.
func visualDefaultMinimalWidth(rules txcss.RulesMap) int {
	return 1
}

// ToStripsOption configures VisualToStrips.
type ToStripsOption func(*toStripsOptions)

type toStripsOptions struct {
	applySelection bool
	pad            bool
	postStyle      *Style
}

// WithToStripsApplySelection controls whether selection styles are applied
// automatically (default true).
func WithToStripsApplySelection(applySelection bool) ToStripsOption {
	return func(options *toStripsOptions) { options.applySelection = applySelection }
}

// WithToStripsPad controls whether strips are padded to the desired width
// (default false).
func WithToStripsPad(pad bool) ToStripsOption {
	return func(options *toStripsOptions) { options.pad = pad }
}

// WithToStripsPostStyle sets an optional style to apply to strips after
// rendering.
func WithToStripsPostStyle(postStyle Style) ToStripsOption {
	return func(options *toStripsOptions) {
		value := postStyle
		options.postStyle = &value
	}
}

// VisualToStrips is a high level function to render a visual to strips
// (Python's Visual.to_strips classmethod).
//
// widget is the widget that produced the visual, visual the Visual instance,
// width the desired width (in cells), height the desired height (in lines) or
// nil for no limit, and style the visual style.
func VisualToStrips(widget any, visual Visual, width int, height *int, style Style, opts ...ToStripsOption) []*txrender.Strip {
	options := toStripsOptions{applySelection: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	selection := visualWidgetSelection(widget)
	var selectionStyle *Style
	if selection != nil {
		if styles := visualScreenSelectionStyles(widget); styles != nil {
			converted := StyleFromStyles(&styles.StylesBase)
			selectionStyle = &converted
		}
	}

	renderSelection := (*txselection.Selection)(nil)
	if options.applySelection {
		renderSelection = selection
	}
	renderOptions := RenderOptions{
		GetStyle:       visualWidgetGetStyle(widget),
		Rules:          visualWidgetRules(widget),
		Selection:      renderSelection,
		SelectionStyle: selectionStyle,
	}
	strips := visual.RenderStrips(width, height, style, renderOptions)

	if visualWidgetAutoLinks(widget) && !visualWidgetIsContainer(widget) && !visualWidgetSelecting(widget) {
		linkStyle := visualWidgetLinkStyle(widget)
		linked := make([]*txrender.Strip, len(strips))
		for index, strip := range strips {
			if strip == nil {
				continue
			}
			linked[index] = strip.ApplyLinkStyle(linkStyle)
		}
		strips = linked
	}

	heightValue := 0
	if height == nil {
		heightValue = len(strips)
	} else {
		heightValue = *height
	}
	reverseFalse := false
	combined := style.Add(Style{Reverse: &reverseFalse})
	richStyle := combined.RichStyle()
	if options.pad {
		padded := make([]*txrender.Strip, len(strips))
		for index, strip := range strips {
			if strip == nil {
				padded[index] = nil
				continue
			}
			padded[index] = strip.ExtendCellLength(width, richStyle)
		}
		strips = padded
	}
	horizontal, vertical := visualWidgetContentAlign(widget)
	if horizontal != txcsstypes.AlignHorizontalLeft || vertical != txcsstypes.AlignVerticalTop {
		strips = txrender.AlignStrips(strips, richStyle, width, &heightValue, horizontal, vertical)
	}
	return strips
}

// ---------------------------------------------------------------------------
// Widget duck-typing helpers
// ---------------------------------------------------------------------------

// visualWidgetSelection returns widget.text_selection (or nil).
func visualWidgetSelection(widget any) *txselection.Selection {
	if widget == nil {
		return nil
	}
	switch value := widget.(type) {
	case interface{ TextSelection() *txselection.Selection }:
		return value.TextSelection()
	case interface{ TextSelection() txselection.Selection }:
		selection := value.TextSelection()
		return &selection
	}
	return nil
}

// visualScreen returns widget.screen (or nil).
func visualScreen(widget any) any {
	if widget == nil {
		return nil
	}
	provider, ok := widget.(interface{ Screen() any })
	if !ok {
		return nil
	}
	result := provider.Screen()
	// Normalize typed nil pointers to a nil interface (matching Python None).
	if result != nil {
		value := reflect.ValueOf(result)
		switch value.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func:
			if value.IsNil() {
				return nil
			}
		}
	}
	return result
}

// visualScreenSelectionStyles returns the component styles for the
// "screen--selection" component of the widget's screen.
func visualScreenSelectionStyles(widget any) *txcss.RenderStyles {
	screen := visualScreen(widget)
	if screen == nil {
		return nil
	}
	switch value := screen.(type) {
	case interface {
		GetComponentStyles(names ...string) (*txcss.RenderStyles, error)
	}:
		styles, err := value.GetComponentStyles("screen--selection")
		if err != nil {
			return nil
		}
		return styles
	}
	if provider, ok := screen.(interface {
		GetComponentStyles(names ...string) *txcss.RenderStyles
	}); ok {
		return provider.GetComponentStyles("screen--selection")
	}
	return nil
}

// visualWidgetStyles returns widget.styles (or nil).
func visualWidgetStyles(widget any) *txcss.RenderStyles {
	if widget == nil {
		return nil
	}
	if provider, ok := widget.(interface{ Styles() *txcss.RenderStyles }); ok {
		return provider.Styles()
	}
	return nil
}

// visualWidgetRules returns the rules of widget.styles.
func visualWidgetRules(widget any) txcss.RulesMap {
	styles := visualWidgetStyles(widget)
	if styles == nil {
		return nil
	}
	return styles.GetRenderRules()
}

// visualWidgetContentAlign returns widget.styles.content_align.
func visualWidgetContentAlign(widget any) (txcsstypes.AlignHorizontal, txcsstypes.AlignVertical) {
	styles := visualWidgetStyles(widget)
	if styles == nil {
		return txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop
	}
	horizontal, vertical := styles.ContentAlign()
	return txcsstypes.AlignHorizontal(horizontal), txcsstypes.AlignVertical(vertical)
}

// visualWidgetGetStyle returns widget._get_style as a callable.
func visualWidgetGetStyle(widget any) func(StyleOrString) Style {
	if provider, ok := widget.(interface{ GetStyle(StyleOrString) Style }); ok {
		return provider.GetStyle
	}
	return contentDefaultGetStyle
}

// visualWidgetAutoLinks returns widget.auto_links (default true, as in
// Python's Widget.auto_links reactive).
func visualWidgetAutoLinks(widget any) bool {
	if widget == nil {
		return false
	}
	if provider, ok := widget.(interface{ AutoLinks() bool }); ok {
		return provider.AutoLinks()
	}
	return true
}

// visualWidgetIsContainer returns widget.is_container (default false).
func visualWidgetIsContainer(widget any) bool {
	if widget == nil {
		return false
	}
	if provider, ok := widget.(interface{ IsContainer() bool }); ok {
		return provider.IsContainer()
	}
	return false
}

// visualWidgetSelecting returns widget's screen selection state (default
// false).
func visualWidgetSelecting(widget any) bool {
	screen := visualScreen(widget)
	if screen == nil {
		return false
	}
	if provider, ok := screen.(interface{ IsSelecting() bool }); ok {
		return provider.IsSelecting()
	}
	if provider, ok := screen.(interface{ Selecting() bool }); ok {
		return provider.Selecting()
	}
	return false
}

// visualWidgetLinkStyle returns widget.link_style as a rich Style.
func visualWidgetLinkStyle(widget any) rich.Style {
	if widget == nil {
		return rich.NullStyle()
	}
	switch value := widget.(type) {
	case interface{ LinkStyle() rich.Style }:
		return value.LinkStyle()
	case interface{ LinkStyle() *rich.Style }:
		if style := value.LinkStyle(); style != nil {
			return *style
		}
		return rich.NullStyle()
	}
	return rich.NullStyle()
}

// visualWidgetConsole returns the console of widget.app (or nil).
func visualWidgetConsole(widget any) *rich.Console {
	app := visualWidgetApp(widget)
	if app == nil {
		return nil
	}
	return richTextAppConsole(app)
}

// visualWidgetApp returns widget.app (or nil).
func visualWidgetApp(widget any) any {
	if widget == nil {
		return nil
	}
	switch value := widget.(type) {
	case interface{ App() AppHost }:
		return value.App()
	case interface{ App() any }:
		return value.App()
	}
	return nil
}

// ---------------------------------------------------------------------------
// RichVisual
// ---------------------------------------------------------------------------

// RichVisual is a Visual to wrap a Rich renderable (Python's RichVisual).
type RichVisual struct {
	widget      any
	renderable  any
	measurement *rich.Measurement
}

// NewRichVisual creates a RichVisual.
//
// widget is the associated Widget and renderable a Rich renderable.
func NewRichVisual(widget any, renderable any) *RichVisual {
	return &RichVisual{widget: widget, renderable: renderable}
}

// Widget returns the associated widget.
func (r *RichVisual) Widget() any { return r.widget }

// Renderable returns the wrapped rich renderable.
func (r *RichVisual) Renderable() any { return r.renderable }

// console returns the console to render with (the active app's console, or a
// default console when no app is available).
func (r *RichVisual) console() *rich.Console {
	if console := visualWidgetConsole(r.widget); console != nil {
		return console
	}
	return rich.NewConsole()
}

// consoleOptions returns the app's console options, or the console's default
// options when no app is available.
func (r *RichVisual) consoleOptions(console *rich.Console) rich.ConsoleOptions {
	app := visualWidgetApp(r.widget)
	if app != nil {
		switch value := app.(type) {
		case interface{ ConsoleOptions() rich.ConsoleOptions }:
			return value.ConsoleOptions()
		case interface{ ConsoleOptions() *rich.ConsoleOptions }:
			if options := value.ConsoleOptions(); options != nil {
				return *options
			}
		}
	}
	return console.Options()
}

// measure gets a measurement of the wrapped renderable (Python's
// RichVisual._measure).
func (r *RichVisual) measure(console *rich.Console, options rich.ConsoleOptions) rich.Measurement {
	if r.measurement == nil {
		renderable := visualWidgetPostRender(r.widget, r.renderable, rich.NullStyle())
		measurement := rich.Measurement{}.Get(console, options, renderable)
		r.measurement = &measurement
	}
	return *r.measurement
}

// GetOptimalWidth gets the optimal width of the Rich renderable (Python's
// RichVisual.get_optimal_width).
func (r *RichVisual) GetOptimalWidth(rules txcss.RulesMap, containerWidth int) int {
	console := r.console()
	return visualMeasureRich(console, r.renderable, containerWidth, &containerWidth)
}

// GetMinimalWidth returns 1 (inherited from Visual in Python).
func (r *RichVisual) GetMinimalWidth(rules txcss.RulesMap) int {
	return visualDefaultMinimalWidth(rules)
}

// GetHeight gets the height of the Rich renderable at the given width
// (Python's RichVisual.get_height).
func (r *RichVisual) GetHeight(rules txcss.RulesMap, width int) int {
	console := r.console()
	if richText, ok := r.renderable.(*rich.Text); ok {
		tabSize := 8
		if size := richText.TabSize(); size != nil && *size != 0 {
			tabSize = *size
		}
		newText := rich.NewText(richText.Plain())
		lines := newText.Wrap(console, width, rich.WrapOptions{
			NoWrap:  richText.NoWrap(),
			TabSize: tabSize,
		})
		return lines.Len()
	}
	options := r.consoleOptions(console)
	options = options.WithWidth(width)
	highlight := false
	options.Highlight = &highlight
	segments := console.Render(r.renderable, &options)
	height := 0
	for _, segment := range segments {
		height += strings.Count(segment.Text, "\n")
	}
	return height
}

// RenderStrips renders the Rich renderable into a list of strips (Python's
// RichVisual.render_strips). Part of the Visual protocol.
func (r *RichVisual) RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip {
	console := r.console()
	consoleOptions := r.consoleOptions(console)
	highlight := false
	consoleOptions.Highlight = &highlight
	consoleOptions = consoleOptions.WithWidth(width)
	consoleOptions = consoleOptions.WithHeight(height)
	consoleOptions = consoleOptions.WithWidth(width)
	richStyle := style.RichStyle()
	renderable := visualWidgetPostRender(r.widget, r.renderable, richStyle)
	segments := console.Render(renderable, &consoleOptions)
	lines := rich.SplitAndCropLines(
		segments,
		width,
		rich.WithSegmentIncludeNewLines(false),
		rich.WithSegmentPad(false),
	)
	if height != nil {
		limit := *height
		if limit < 0 {
			limit = 0
		}
		if limit < len(lines) {
			lines = lines[:limit]
		}
	}
	strips := make([]*txrender.Strip, len(lines))
	for index, line := range lines {
		strips[index] = txrender.NewStrip(line)
	}
	return strips
}

// visualWidgetPostRender calls widget.post_render(renderable, baseStyle),
// returning renderable unchanged when the widget does not implement it.
func visualWidgetPostRender(widget any, renderable any, baseStyle rich.Style) any {
	if widget == nil {
		return renderable
	}
	switch value := widget.(type) {
	case interface {
		PostRender(renderable any, baseStyle rich.Style) any
	}:
		return value.PostRender(renderable, baseStyle)
	case interface {
		PostRender(renderable any, baseStyle *rich.Style) any
	}:
		style := baseStyle
		return value.PostRender(renderable, &style)
	}
	return renderable
}

// visualMeasureRich mirrors textual.render.measure for a Rich renderable.
func visualMeasureRich(console *rich.Console, renderable any, defaultWidth int, containerWidth *int) int {
	if text, ok := renderable.(string); ok {
		return rich.CellLen(text)
	}
	width := defaultWidth
	renderable = rich.RichCastValue(renderable)
	if measurable, ok := renderable.(rich.Measurable); ok {
		options := console.Options()
		if containerWidth != nil {
			options = options.WithWidth(*containerWidth)
		}
		measurement := measurable.Measure(console, options)
		renderWidth := measurement.Maximum
		if renderWidth < 0 {
			renderWidth = 0
		}
		width = renderWidth
	}
	return width
}

// ---------------------------------------------------------------------------
// Padding
// ---------------------------------------------------------------------------

// Padding is a Visual to pad another visual (Python's Padding).
type Padding struct {
	visual  Visual
	spacing txgeom.Spacing
}

// NewPadding creates a Padding visual.
//
// visual is the Visual to pad and spacing a Spacing containing the desired
// padding dimensions.
func NewPadding(visual Visual, spacing txgeom.Spacing) *Padding {
	return &Padding{visual: visual, spacing: spacing}
}

// Visual returns the padded visual.
func (p *Padding) Visual() Visual { return p.visual }

// Spacing returns the padding spacing.
func (p *Padding) Spacing() txgeom.Spacing { return p.spacing }

// GetOptimalWidth gets the optimal width of the padded visual (Python's
// Padding.get_optimal_width).
func (p *Padding) GetOptimalWidth(rules txcss.RulesMap, containerWidth int) int {
	return p.visual.GetOptimalWidth(rules, containerWidth) + p.spacing.Width()
}

// GetMinimalWidth returns 1 (inherited from Visual in Python).
func (p *Padding) GetMinimalWidth(rules txcss.RulesMap) int {
	return visualDefaultMinimalWidth(rules)
}

// GetHeight gets the height of the padded visual (Python's Padding.get_height).
func (p *Padding) GetHeight(rules txcss.RulesMap, width int) int {
	return p.visual.GetHeight(rules, width-p.spacing.Width()) + p.spacing.Height()
}

// RenderStrips renders the padded visual into a list of strips (Python's
// Padding.render_strips). Part of the Visual protocol.
func (p *Padding) RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip {
	padding := p.spacing
	top, right, bottom, left := padding.Top, padding.Right, padding.Bottom, padding.Left
	renderWidth := width - (left + right)
	if renderWidth <= 0 {
		return []*txrender.Strip{}
	}

	var renderHeight *int
	if height != nil {
		value := *height - padding.Height()
		renderHeight = &value
	}
	strips := p.visual.RenderStrips(renderWidth, renderHeight, style, options)

	if !padding.IsZero() {
		richStyle := style.RichStyle()
		cropped := make([]*txrender.Strip, len(strips))
		for index, strip := range strips {
			if strip == nil {
				cropped[index] = nil
				continue
			}
			cropped[index] = strip.CropPad(renderWidth, left, right, richStyle)
		}
		strips = cropped
		if top > 0 {
			blank := txrender.BlankStrip(width, richStyle)
			topPadding := make([]*txrender.Strip, top)
			for index := range topPadding {
				topPadding[index] = blank
			}
			strips = append(topPadding, strips...)
		}
		if bottom > 0 {
			blank := txrender.BlankStrip(width, richStyle)
			bottomPadding := make([]*txrender.Strip, bottom)
			for index := range bottomPadding {
				bottomPadding[index] = blank
			}
			strips = append(strips, bottomPadding...)
		}
	}

	return strips
}

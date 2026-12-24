package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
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
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widget.go is a faithful Go port of textual/widget.py.
//
// Widget is the base class for every Textual widget. In Go it embeds DOMNode
// by value, mirroring Python's `class Widget(DOMNode)`:
//
//	type MyWidget struct {
//	    textual.Widget
//	}
//
//	type MyWidget struct {
//	    textual.Widget
//	}
//
// Subclasses initialise the embedded widget in their constructor:
//
//	func NewMyWidget(options ...textual.WidgetOption) *MyWidget {
//	    m := &MyWidget{}
//	    m.Init(m, options...)
//	    return m
//	}
//
// Class-level attributes that Python keeps as class variables (DEFAULT_CSS,
// DEFAULT_CLASSES, COMPONENT_CLASSES, BINDINGS, ALLOW_MAXIMIZE, ALLOW_SELECT,
// FOCUS_ON_CLICK, BLANK, BORDER_TITLE, BORDER_SUBTITLE, can_focus,
// can_focus_children) are resolved from the dynamic type in one of two ways:
//
//   - declared methods on the widget type (checked first):
//     DOMDefaultCSS() string, DOMDefaultClasses() string,
//     DOMComponentClasses() []string, DOMBindings() []BindingType,
//     DOMPseudoClasses() map[string]func(*DOMNode) bool, DOMCanFocus() bool,
//     DOMCanFocusChildren() bool, DOMAllowMaximize() *bool,
//     DOMAllowSelect() bool, DOMFocusOnClick() bool, DOMBlank() bool,
//     DOMBorderTitle() string, DOMBorderSubtitle() string.
//   - a registry populated with RegisterWidgetClass(prototype, config).
//
// Reactive attributes (Python's class-level Reactive descriptors) are bound
// per instance in Init; read them with the accessor matching the Python
// attribute name (w.Expand(), w.ScrollX(), ...) and set them with SetExpand,
// SetScrollX, ... The bound *Reactive[T] values are available via the
// ExpandReactive(), ScrollXReactive(), ... methods for data binding.
//
// Python calls that dynamically dispatch to subclass overrides
// (`self.get_content_width(...)`, `self.render()`, ...) are resolved through
// widgetOverride, which finds a method declared on a type between the
// concrete widget type and Widget in the embedding hierarchy.
//
// Cross-module integration (Screen, App, Layout, ScrollBar, StylesCache and
// the animator) is performed through optional interfaces and reflective
// dispatch so that widget.go can be built and tested in isolation.

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// WidgetError is the base widget error (Python's WidgetError).
type WidgetError struct {
	Message string
}

// NewWidgetError creates a WidgetError.
func NewWidgetError(message string) *WidgetError { return &WidgetError{Message: message} }

// Error implements the error interface.
func (e *WidgetError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// MountError is returned when there was a problem with a mount request
// (Python's MountError, a subclass of WidgetError).
type MountError struct {
	Message string
}

// NewMountError creates a MountError.
func NewMountError(message string) *MountError { return &MountError{Message: message} }

// Error implements the error interface.
func (e *MountError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// Unwrap exposes a WidgetError so errors.As matches the Python hierarchy.
func (e *MountError) Unwrap() error { return NewWidgetError(e.Error()) }

// BadWidgetName is raised when widget class names do not satisfy the required
// restrictions (Python's BadWidgetName).
type BadWidgetName struct {
	Message string
}

// NewBadWidgetName creates a BadWidgetName error.
func NewBadWidgetName(message string) *BadWidgetName {
	return &BadWidgetName{Message: message}
}

// Error implements the error interface.
func (e *BadWidgetName) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// PseudoClasses is used for render/render_line based widgets that use caching
// (Python's PseudoClasses NamedTuple).
type PseudoClasses struct {
	// Enabled is true when the "enabled" pseudo class is applied.
	Enabled bool
	// Focus is true when the widget has focus.
	Focus bool
	// Hover is true when the mouse is over the widget.
	Hover bool
}

// WidgetRenderCache stores the results of a previous render (Python's
// _RenderCache NamedTuple).
type WidgetRenderCache struct {
	// Size is the size of the render.
	Size txgeom.Size
	// Lines are the contents of the render.
	Lines []*txrender.Strip
}

// widgetPseudoCache caches a boolean pseudo-class state keyed by the parent's
// node list update counter (Python's `_first_of_type` style tuples).
type widgetPseudoCache struct {
	updates int
	value   bool
}

// ---------------------------------------------------------------------------
// Class-level metadata
// ---------------------------------------------------------------------------

const widgetDefaultCSS = `
    Widget{
        scrollbar-background: $scrollbar-background;
        scrollbar-background-hover: $scrollbar-background-hover;
        scrollbar-background-active: $scrollbar-background-active;
        scrollbar-color: $scrollbar;
        scrollbar-color-active: $scrollbar-active;
        scrollbar-color-hover: $scrollbar-hover;
        scrollbar-corner-color: $scrollbar-corner-color;
        scrollbar-size-vertical: 2;
        scrollbar-size-horizontal: 1;
        link-background: $link-background;
        link-color: $link-color;
        link-style: $link-style;
        link-background-hover: $link-background-hover;
        link-color-hover: $link-color-hover;
        link-style-hover: $link-style-hover;
        background: transparent;
    }
    `

// DOMDefaultCSS returns the DEFAULT_CSS class variable.
func (w *Widget) DOMDefaultCSS() string { return widgetDefaultCSS }

// GetDefaultCSS returns the default CSS for this widget type and its
// inherited bases (Python's _get_default_css).
//
// It extends DOMNode.GetDefaultCSS with DEFAULT_CSS values registered through
// RegisterWidgetClass, which are stored in the widget class registry rather
// than the DOM node class registry.
func (w *Widget) GetDefaultCSS() []DefaultCSSRule {
	chain := w.DOMNode.classChain()
	rules := make([]DefaultCSSRule, 0, len(chain))
	for tieBreaker, node := range chain {
		css, ok := domTypeDefaultCSS(node)
		if (!ok || css == "") && widgetClassRegistryHasDefaultCSS(node.typ) {
			if config, found := widgetLookupClassConfig(node.typ); found && config.DefaultCSS != nil {
				css, ok = *config.DefaultCSS, true
			}
		}
		if !ok || css == "" {
			continue
		}
		scoped := true
		if value, ok := domTypeScopedCSS(node); ok {
			scoped = value
		}
		scope := ""
		if scoped {
			scope = domTypeCSSTypeNameFor(node)
		}
		rules = append(rules, DefaultCSSRule{
			Location:    domTypeCSSLocation(node, "DEFAULT_CSS"),
			CSS:         css,
			Specificity: -tieBreaker,
			Scope:       scope,
		})
	}
	return rules
}

// widgetClassRegistryHasDefaultCSS reports whether the widget class registry
// holds a non-empty DEFAULT_CSS for nodeType.
func widgetClassRegistryHasDefaultCSS(nodeType reflect.Type) bool {
	config, ok := widgetLookupClassConfig(nodeType)
	return ok && config.DefaultCSS != nil && *config.DefaultCSS != ""
}

// DOMComponentClasses returns the COMPONENT_CLASSES class variable (empty for
// the base Widget).
func (w *Widget) DOMComponentClasses() []string { return nil }

// DOMPseudoClasses returns the _PSEUDO_CLASSES class variable.
func (w *Widget) DOMPseudoClasses() map[string]func(*DOMNode) bool {
	return widgetPseudoClasses()
}

// WidgetClassConfig holds the class-level configuration of a widget type (the
// Go equivalent of Python's widget class variables and __init_subclass__
// keyword arguments).
//
// Nil pointer fields mean "not set", so defaults and inheritance rules apply.
type WidgetClassConfig struct {
	// DefaultCSS is the DEFAULT_CSS class variable.
	DefaultCSS *string
	// DefaultClasses is the DEFAULT_CLASSES class variable.
	DefaultClasses *string
	// ComponentClasses is the COMPONENT_CLASSES class variable.
	ComponentClasses []string
	// Bindings is the BINDINGS class variable.
	Bindings []txbinding.BindingType
	// CanFocus is the can_focus class attribute (default false).
	CanFocus *bool
	// CanFocusChildren is the can_focus_children class attribute (default true).
	CanFocusChildren *bool
	// AllowMaximize is the ALLOW_MAXIMIZE class attribute (nil uses the default
	// logic: focusable widgets may be maximized).
	AllowMaximize *bool
	// AllowSelect is the ALLOW_SELECT class attribute (default true).
	AllowSelect *bool
	// FocusOnClick is the FOCUS_ON_CLICK class attribute (default true).
	FocusOnClick *bool
	// Blank is the BLANK class attribute (default false).
	Blank *bool
	// BorderTitle is the BORDER_TITLE class attribute.
	BorderTitle *string
	// BorderSubtitle is the BORDER_SUBTITLE class attribute.
	BorderSubtitle *string
}

// Widget class option providers. Each option is either declared as a typed
// method on the concrete widget type (checked first, walking the embedding
// chain) or registered in the widget class registry.

type domCanFocusProvider interface{ DOMCanFocus() bool }
type domCanFocusChildrenProvider interface{ DOMCanFocusChildren() bool }
type domAllowMaximizeProvider interface{ DOMAllowMaximize() bool }
type domAllowSelectProvider interface{ DOMAllowSelect() bool }
type domFocusOnClickProvider interface{ DOMFocusOnClick() bool }
type domBlankProvider interface{ DOMBlank() bool }
type domDefaultClassesProvider interface{ DOMDefaultClasses() string }
type domBorderTitleProvider interface{ DOMBorderTitle() string }
type domBorderSubtitleProvider interface{ DOMBorderSubtitle() string }

// widgetClassOption resolves a class option across the full class chain of
// owner (most derived first), preferring declared DOM* methods over registry
// configuration.
func widgetClassOption[T any, V any](owner any, extract func(T) V, registry func(WidgetClassConfig) *V) (V, bool) {
	var zero V
	for _, node := range domFullClassChain(owner) {
		if provider, ok := domNodeProvider[T](node); ok {
			return extract(provider), true
		}
		if config, ok := widgetLookupClassConfig(node.typ); ok {
			if value := registry(config); value != nil {
				return *value, true
			}
		}
	}
	return zero, false
}

func widgetClassBoolOption[T any](owner any, extract func(T) bool, registry func(WidgetClassConfig) *bool, fallback bool) bool {
	if value, ok := widgetClassOption(owner, extract, registry); ok {
		return value
	}
	return fallback
}

func widgetClassStringOption[T any](owner any, extract func(T) string, registry func(WidgetClassConfig) *string) string {
	value, _ := widgetClassOption(owner, extract, registry)
	return value
}

func widgetOwnerCanFocus(owner any, fallback bool) bool {
	return widgetClassBoolOption(owner,
		func(p domCanFocusProvider) bool { return p.DOMCanFocus() },
		func(c WidgetClassConfig) *bool { return c.CanFocus },
		fallback,
	)
}

func widgetOwnerCanFocusChildren(owner any, fallback bool) bool {
	return widgetClassBoolOption(owner,
		func(p domCanFocusChildrenProvider) bool { return p.DOMCanFocusChildren() },
		func(c WidgetClassConfig) *bool { return c.CanFocusChildren },
		fallback,
	)
}

func widgetOwnerBlank(owner any, fallback bool) bool {
	return widgetClassBoolOption(owner,
		func(p domBlankProvider) bool { return p.DOMBlank() },
		func(c WidgetClassConfig) *bool { return c.Blank },
		fallback,
	)
}

func widgetOwnerAllowMaximize(owner any) (bool, bool) {
	return widgetClassOption(owner,
		func(p domAllowMaximizeProvider) bool { return p.DOMAllowMaximize() },
		func(c WidgetClassConfig) *bool { return c.AllowMaximize },
	)
}

func widgetOwnerAllowSelect(owner any, fallback bool) bool {
	return widgetClassBoolOption(owner,
		func(p domAllowSelectProvider) bool { return p.DOMAllowSelect() },
		func(c WidgetClassConfig) *bool { return c.AllowSelect },
		fallback,
	)
}

func widgetOwnerFocusOnClick(owner any, fallback bool) bool {
	return widgetClassBoolOption(owner,
		func(p domFocusOnClickProvider) bool { return p.DOMFocusOnClick() },
		func(c WidgetClassConfig) *bool { return c.FocusOnClick },
		fallback,
	)
}

func widgetOwnerDefaultClasses(owner any) string {
	return widgetClassStringOption(owner,
		func(p domDefaultClassesProvider) string { return p.DOMDefaultClasses() },
		func(c WidgetClassConfig) *string { return c.DefaultClasses },
	)
}

func widgetOwnerBorderTitle(owner any) string {
	return widgetClassStringOption(owner,
		func(p domBorderTitleProvider) string { return p.DOMBorderTitle() },
		func(c WidgetClassConfig) *string { return c.BorderTitle },
	)
}

func widgetOwnerBorderSubtitle(owner any) string {
	return widgetClassStringOption(owner,
		func(p domBorderSubtitleProvider) string { return p.DOMBorderSubtitle() },
		func(c WidgetClassConfig) *string { return c.BorderSubtitle },
	)
}

// widgetClassAllowMaximize resolves ALLOW_MAXIMIZE: (value, true) when the
// class sets it, otherwise (false, false) meaning "use the default logic".
func (w *Widget) widgetClassAllowMaximize() (bool, bool) {
	return widgetOwnerAllowMaximize(w.outerSelf())
}

// widgetDefaultClasses returns the DEFAULT_CLASSES class variable.
func (w *Widget) widgetDefaultClasses() string {
	return widgetOwnerDefaultClasses(w.outerSelf())
}

var (
	widgetClassRegistryMu sync.RWMutex
	widgetClassRegistry   = map[reflect.Type]WidgetClassConfig{}
)

// RegisterWidgetClass registers class-level configuration for a widget type.
//
// prototype may be a pointer to (or value of) a struct embedding Widget, or a
// reflect.Type. Registering a type replaces any previous configuration.
func RegisterWidgetClass(prototype any, config WidgetClassConfig) {
	var nodeType reflect.Type
	switch value := prototype.(type) {
	case reflect.Type:
		nodeType = value
	case nil:
		return
	default:
		nodeType = reflect.TypeOf(prototype)
	}
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return
	}
	widgetClassRegistryMu.Lock()
	widgetClassRegistry[nodeType] = config
	widgetClassRegistryMu.Unlock()
}

// LookupWidgetClass returns the registered configuration for a widget type.
func LookupWidgetClass(prototype any) (WidgetClassConfig, bool) {
	var nodeType reflect.Type
	switch value := prototype.(type) {
	case reflect.Type:
		nodeType = value
	case nil:
		return WidgetClassConfig{}, false
	default:
		nodeType = reflect.TypeOf(prototype)
	}
	nodeType = domDerefType(nodeType)
	widgetClassRegistryMu.RLock()
	config, ok := widgetClassRegistry[nodeType]
	widgetClassRegistryMu.RUnlock()
	return config, ok
}

func widgetLookupClassConfig(nodeType reflect.Type) (WidgetClassConfig, bool) {
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return WidgetClassConfig{}, false
	}
	widgetClassRegistryMu.RLock()
	config, ok := widgetClassRegistry[nodeType]
	widgetClassRegistryMu.RUnlock()
	return config, ok
}

// widgetPseudoClasses returns Python's Widget._PSEUDO_CLASSES checks.
func widgetPseudoClasses() map[string]func(*DOMNode) bool {
	return map[string]func(*DOMNode) bool{
		"hover":     func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.MouseHover() },
		"focus":     func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.HasFocus() },
		"blur":      func(d *DOMNode) bool { w := widgetOfNode(d); return w == nil || !w.HasFocus() },
		"can-focus": func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.AllowFocus() },
		"disabled":  func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.IsDisabled() },
		"enabled":   func(d *DOMNode) bool { w := widgetOfNode(d); return w == nil || !w.IsDisabled() },
		"dark":      func(d *DOMNode) bool { return widgetAppThemeDark(d.App()) },
		"light":     func(d *DOMNode) bool { return !widgetAppThemeDark(d.App()) },
		"focus-within": func(d *DOMNode) bool {
			w := widgetOfNode(d)
			return w != nil && w.HasFocusWithin()
		},
		"inline":        func(d *DOMNode) bool { return widgetAppBool(d.App(), (*App).IsInline) },
		"ansi":          func(d *DOMNode) bool { return widgetAppBool(d.App(), (*App).NativeANSIColor) },
		"nocolor":       func(d *DOMNode) bool { return widgetAppBool(d.App(), (*App).NoColor) },
		"first-of-type": func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.FirstOfType() },
		"last-of-type":  func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.LastOfType() },
		"first-child":   func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.FirstChild() },
		"last-child":    func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.LastChild() },
		"odd":           func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.IsOdd() },
		"even":          func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.IsEven() },
		"empty":         func(d *DOMNode) bool { w := widgetOfNode(d); return w != nil && w.IsEmpty() },
	}
}

// widgetAppThemeDark reports whether the app's current theme is dark.
func widgetAppThemeDark(app any) bool {
	if a := appOf(app); a != nil {
		if theme := a.CurrentTheme(); theme != nil {
			return theme.Dark
		}
		return true
	}
	if theme, ok := BuiltinThemes["textual-dark"]; ok && theme != nil {
		return theme.Dark
	}
	return true
}

// widgetAppBool resolves an app flag through a typed *App method. It returns
// false when no *App can be recovered from host.
func widgetAppBool(host any, getter func(*App) bool) bool {
	if a := appOf(host); a != nil {
		return getter(a)
	}
	return false
}

// widgetAppBoolOption is a temporary compatibility shim for
// widgets_markdown.go (owned by another refactor); replace its call with
// widgetAppBool and delete this helper.
func widgetAppBoolOption(app any, names ...string) bool {
	a := appOf(app)
	if a == nil {
		return false
	}
	for _, name := range names {
		switch name {
		case "IsInline":
			return a.IsInline()
		case "NativeAnsiColor", "NativeANSIColor", "native_ansi_color":
			return a.NativeANSIColor()
		case "NoColor", "no_color":
			return a.NoColor()
		case "AllowSelect", "ALLOW_SELECT":
			return a.AllowSelect()
		case "DisableNotifications", "disable_notifications":
			return a.DisableNotifications()
		case "DisableTooltips", "disable_tooltips":
			return a.DisableTooltips()
		case "AppFocus", "app_focus":
			return a.AppFocus()
		case "Debug", "debug":
			return a.Debug()
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

// widgetConfig holds the keyword arguments of Widget.__init__.
type widgetConfig struct {
	name             *string
	id               *string
	classes          *string
	disabled         bool
	markup           bool
	children         []any
	parent           *MessagePump
	canFocus         *bool
	canFocusChildren *bool
	canMaximize      *bool
}

// WidgetOption configures a Widget (Python's Widget.__init__ keyword
// arguments and positional children).
type WidgetOption func(*widgetConfig)

// WithID sets the widget's id (Python's id=...).
func WithID(id string) WidgetOption {
	return func(config *widgetConfig) {
		value := id
		config.id = &value
	}
}

// WithClasses sets the widget's CSS classes as a space separated string
// (Python's classes=...).
func WithClasses(classes string) WidgetOption {
	return func(config *widgetConfig) {
		value := classes
		config.classes = &value
	}
}

// WithName sets the widget's name (Python's name=...).
func WithName(name string) WidgetOption {
	return func(config *widgetConfig) {
		value := name
		config.name = &value
	}
}

// WithDisabled sets whether the widget is disabled (Python's disabled=...).
func WithDisabled(disabled bool) WidgetOption {
	return func(config *widgetConfig) { config.disabled = disabled }
}

// WithMarkup enables or disables content markup (Python's markup=...; default
// true).
func WithMarkup(markup bool) WidgetOption {
	return func(config *widgetConfig) { config.markup = markup }
}

// WithChildren sets the widget's initial children (Python's *children
// positional arguments).
func WithChildren(children ...any) WidgetOption {
	return func(config *widgetConfig) {
		config.children = append(config.children, children...)
	}
}

// WithWidgetParent sets the message pump parent used when the widget is
// initialised (a Go convenience; Python sets the parent when mounting).
func WithWidgetParent(parent *MessagePump) WidgetOption {
	return func(config *widgetConfig) { config.parent = parent }
}

// WithCanFocus sets the widget's can_focus attribute (Python's
// ScrollableContainer(can_focus=...) argument).
func WithCanFocus(canFocus bool) WidgetOption {
	return func(config *widgetConfig) {
		value := canFocus
		config.canFocus = &value
	}
}

// WithCanFocusChildren sets the widget's can_focus_children attribute
// (Python's ScrollableContainer(can_focus_children=...) argument).
func WithCanFocusChildren(canFocusChildren bool) WidgetOption {
	return func(config *widgetConfig) {
		value := canFocusChildren
		config.canFocusChildren = &value
	}
}

// WithCanMaximize sets the widget's can_maximize attribute (Python's
// ScrollableContainer(can_maximize=...) argument).
func WithCanMaximize(canMaximize bool) WidgetOption {
	return func(config *widgetConfig) {
		value := canMaximize
		config.canMaximize = &value
	}
}

func applyWidgetOptions(options []WidgetOption) widgetConfig {
	config := widgetConfig{markup: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// ---------------------------------------------------------------------------
// Widget
// ---------------------------------------------------------------------------

// widgetStructType is the reflect type of the Widget struct, used to stop the
// owner override search at the Widget base type.
var widgetStructType = reflect.TypeOf(Widget{})

// widgetSortOrder is the class-level counter behind Widget._sort_order.
var widgetSortOrder atomic.Int64

// Widget is the base class for all Textual widgets (Python's Widget).
type Widget struct {
	DOMNode

	// Reactive attributes (Python's class-level Reactive descriptors).
	expandReactive                  *txreactive.Reactive[bool]
	shrinkReactive                  *txreactive.Reactive[bool]
	autoLinksReactive               *txreactive.Reactive[bool]
	disabledReactive                *txreactive.Reactive[bool]
	hoverStyleReactive              *txreactive.Reactive[rich.Style]
	highlightLinkIDReactive         *txreactive.Reactive[string]
	loadingReactive                 *txreactive.Reactive[bool]
	virtualSizeReactive             *txreactive.Reactive[txgeom.Size]
	hasFocusReactive                *txreactive.Reactive[bool]
	mouseHoverReactive              *txreactive.Reactive[bool]
	scrollXReactive                 *txreactive.Reactive[float64]
	scrollYReactive                 *txreactive.Reactive[float64]
	scrollTargetXReactive           *txreactive.Reactive[float64]
	scrollTargetYReactive           *txreactive.Reactive[float64]
	showVerticalScrollbarReactive   *txreactive.Reactive[bool]
	showHorizontalScrollbarReactive *txreactive.Reactive[bool]

	// Class attributes / instance state.
	renderMarkup     bool
	CanFocus         bool
	CanFocusChildren bool
	CanMaximize      *bool
	// Blank is the BLANK class attribute: a blank widget has no border and no
	// content (used for very large scrolling containers).
	Blank          bool
	sortOrder      int
	highlightStyle *rich.Style

	size          txgeom.Size
	containerSize txgeom.Size

	// refreshMu guards the refresh request flags below. A widget's Refresh /
	// RefreshStyles / RefreshScroll may be called from any message pump (or
	// the update timer), while CheckRefresh and CheckRecompose run on the
	// widget's own pump.
	refreshMu         sync.Mutex
	layoutRequired    bool
	layoutUpdates     int
	repaintRequired   bool
	scrollRequired    bool
	recomposeRequired bool
	refreshStylesReq  bool

	animator txcss.BoundAnimator

	verticalScrollbar   any
	horizontalScrollbar any
	scrollbarCorner     any

	borderTitle    *Content
	borderSubtitle *Content

	layoutCache         map[string]any
	visualStyle         *Style
	visualStyleCacheKey int
	renderCache         WidgetRenderCache

	dirtyRegions   map[txgeom.Region]struct{}
	repaintRegions map[txgeom.Region]struct{}
	// dirtyMu guards dirtyRegions/repaintRegions. Widget pumps, the screen
	// pump and the update timer may refresh and render concurrently in Go.
	dirtyMu sync.Mutex
	// cacheMu guards layoutCache, richStyleCache and visualStyleCache, which
	// may be read during rendering while another pump clears them.
	cacheMu sync.Mutex

	boxModelCache      *txpycompat.LRUCache[widgetBoxModelKey, txrender.BoxModel]
	contentWidthCache  widgetContentSizeCache
	contentHeightCache widgetContentSizeCache
	arrangementCache   *txpycompat.FIFOCache[widgetArrangeKey, DockArrangeResult]

	stylesCache      *StylesCache
	richStyleCache   map[string][2]rich.Style
	visualStyleCache map[widgetVisualStyleKey]Style

	tooltip any
	// AbsoluteOffset forces an absolute offset for the widget (used by
	// tooltips; Python's absolute_offset).
	AbsoluteOffset *txgeom.Offset

	scrollbarChanges map[[2]bool]struct{}

	lock           *RLock
	anchored       bool
	anchorReleased bool
	coverWidget    *Widget

	firstOfType widgetPseudoCache
	lastOfType  widgetPseudoCache
	firstChild  widgetPseudoCache
	lastChild   widgetPseudoCache
	odd         widgetPseudoCache

	lastScrollTime float64
	// Extrema holds the optional minimum and maximum values for width and
	// height resolved by the last box model calculation (Python's _extrema).
	Extrema txrender.Extrema

	defaultLayout Layout

	pendingChildren []any
}

// widgetBoxModelKey is the cache key of Widget._get_box_model.
type widgetBoxModelKey struct {
	container      txgeom.Size
	viewport       txgeom.Size
	widthFraction  string
	heightFraction string
	constrainWidth bool
	greedy         bool
	layoutUpdates  int
	stylesCacheKey int
}

// widgetContentSizeCache is Python's `(cache_key, value)` tuple used for
// cached content dimensions.
type widgetContentSizeCache struct {
	valid bool
	key   int
	value int
}

// widgetArrangeKey is the cache key of Widget.arrange.
type widgetArrangeKey struct {
	size    txgeom.Size
	updates int
	optimal bool
}

// widgetVisualStyleKey is the cache key of Widget.get_visual_style.
type widgetVisualStyleKey struct {
	pseudoKey        string
	componentClasses string
	partial          bool
}

// widgetInitOnce guards repeated initialisation of the same embedded Widget.

// WidgetBase returns the embedded *Widget. It is promoted to every widget type
// and lets helpers recover the Widget from an outer value.
func (w *Widget) WidgetBase() *Widget { return w }

// IsWidget reports that this node is a Widget (used by query filtering).
func (w *Widget) IsWidget() bool { return true }

// NewWidget creates a Widget (Python's Widget(*children, name=..., id=...,
// classes=..., disabled=..., markup=...)).
func NewWidget(options ...WidgetOption) *Widget {
	w := &Widget{}
	w.Init(w, options...)
	return w
}

// NewWidgetChecked creates a Widget, returning an error for an invalid id or
// class name instead of panicking.
func NewWidgetChecked(options ...WidgetOption) (*Widget, error) {
	config := applyWidgetOptions(options)
	if config.id != nil {
		if err := CheckIdentifiers("id", *config.id); err != nil {
			return nil, err
		}
	}
	if config.classes != nil {
		if err := CheckIdentifiers("class name", strings.Fields(*config.classes)...); err != nil {
			return nil, err
		}
	}
	for _, child := range config.children {
		if child == nil {
			return nil, NewWidgetError("widget positional arguments must be Widget subclasses; not None")
		}
		if domNodeOf(child) == nil {
			return nil, NewDOMTypeError(fmt.Sprintf(
				"Widget positional arguments must be Widget subclasses; not %T", child,
			))
		}
	}
	w := &Widget{}
	w.Init(w, options...)
	return w, nil
}

// widgetReactiveHost returns owner when it is a ReactiveHost, otherwise the
// fallback widget (used when binding reactives for embedded widgets).
func widgetReactiveHost(owner any, fallback txreactive.ReactiveHost) txreactive.ReactiveHost {
	if host, ok := owner.(txreactive.ReactiveHost); ok && host != nil {
		return host
	}
	return fallback
}

// widgetOptionsAny widens a []WidgetOption to []any, for widget init helpers
// that accept mixed option types (Python's *args constructor parameters).
func widgetOptionsAny(options []WidgetOption) []any {
	result := make([]any, len(options))
	for index, option := range options {
		result[index] = option
	}
	return result
}

// Init initializes the embedded Widget for a type that embeds Widget.
//
// owner is the outer object (for example *Button); when nil, w is used. The
// widget is initialised with no parent message pump (mounting attaches it);
// use WithWidgetParent to supply one. Invalid identifiers panic with a
// *BadIdentifier, mirroring Python's constructor; use NewWidgetChecked to
// receive an error instead.
func (w *Widget) Init(owner any, options ...WidgetOption) {
	config := applyWidgetOptions(options)
	if owner == nil {
		owner = w
	}

	w.renderMarkup = config.markup
	w.size = txgeom.Size{}
	w.containerSize = txgeom.Size{}
	w.sortOrder = int(widgetSortOrder.Add(1))
	w.layoutCache = map[string]any{}
	w.visualStyleCacheKey = -1
	w.renderCache = WidgetRenderCache{Size: txgeom.Size{}}
	w.dirtyRegions = map[txgeom.Region]struct{}{}
	w.repaintRegions = map[txgeom.Region]struct{}{}
	w.boxModelCache = txpycompat.NewLRUCache[widgetBoxModelKey, txrender.BoxModel](16)
	w.arrangementCache = txpycompat.NewFIFOCache[widgetArrangeKey, DockArrangeResult](4)
	w.richStyleCache = map[string][2]rich.Style{}
	w.visualStyleCache = map[widgetVisualStyleKey]Style{}
	w.scrollbarChanges = map[[2]bool]struct{}{}
	w.firstOfType = widgetPseudoCache{updates: -1}
	w.lastOfType = widgetPseudoCache{updates: -1}
	w.firstChild = widgetPseudoCache{updates: -1}
	w.lastChild = widgetPseudoCache{updates: -1}
	w.odd = widgetPseudoCache{updates: -1}
	w.lastScrollTime = GetTime()
	w.stylesCache = NewStylesCache()
	w.defaultLayout = NewVerticalLayout()

	// Class-level attributes (resolved from owner before DOMNode.Init, which
	// attaches the owner chain used for class lookups).
	w.CanFocus = widgetOwnerCanFocus(owner, false)
	w.CanFocusChildren = widgetOwnerCanFocusChildren(owner, true)
	if config.canFocus != nil {
		w.CanFocus = *config.canFocus
	}
	if config.canFocusChildren != nil {
		w.CanFocusChildren = *config.canFocusChildren
	}
	if config.canMaximize != nil {
		value := *config.canMaximize
		w.CanMaximize = &value
	}
	w.Blank = widgetOwnerBlank(owner, false)

	// DOMNode.__init__(name=..., id=..., classes=DEFAULT_CLASSES if None else ...)
	domOptions := make([]DOMNodeOption, 0, 3)
	if config.name != nil {
		domOptions = append(domOptions, WithDOMName(*config.name))
	}
	if config.id != nil {
		domOptions = append(domOptions, WithDOMID(*config.id))
	}
	if config.classes != nil {
		domOptions = append(domOptions, WithDOMClasses(*config.classes))
	} else if defaultClasses := widgetOwnerDefaultClasses(owner); defaultClasses != "" {
		domOptions = append(domOptions, WithDOMClasses(defaultClasses))
	}
	w.DOMNode.Init(owner, config.parent, domOptions...)

	// Children validation.
	for _, child := range config.children {
		if widgetSame(child, w.outerSelf()) {
			panic(NewWidgetError("A widget can't be its own parent"))
		}
		if domNodeOf(child) == nil {
			panic(NewDOMTypeError(fmt.Sprintf(
				"Widget positional arguments must be Widget subclasses; not %T", child,
			)))
		}
	}
	w.pendingChildren = append([]any(nil), config.children...)

	w.bindWidgetReactives()
	_ = w.disabledReactive.SetRaw(config.disabled)

	if title := widgetOwnerBorderTitle(owner); title != "" {
		_ = w.SetBorderTitle(title)
	}
	if subtitle := widgetOwnerBorderSubtitle(owner); subtitle != "" {
		_ = w.SetBorderSubtitle(subtitle)
	}

	w.lock = NewRLock()
}

// PendingChildren returns children supplied to the constructor that have not
// yet been mounted (Python's `_pending_children`). It is used by
// DOMNode.AddChildren when registering a widget tree.
func (w *Widget) PendingChildren() []any {
	return w.pendingChildren
}

// bindWidgetReactives creates and binds the widget's reactive attributes,
// mirroring the class-level Reactive descriptors of widget.py.
func (w *Widget) bindWidgetReactives() {
	bind := func(reactive any, name string) {
		type binder interface {
			Bind(txreactive.ReactiveHost, string) error
		}
		if b, ok := reactive.(binder); ok {
			_ = b.Bind(w, name)
		}
	}

	w.expandReactive = txreactive.NewReactiveDescriptor(false)
	bind(w.expandReactive, "expand")

	w.shrinkReactive = txreactive.NewReactiveDescriptor(true)
	bind(w.shrinkReactive, "shrink")

	w.autoLinksReactive = txreactive.NewReactiveDescriptor(true)
	bind(w.autoLinksReactive, "auto_links")

	w.disabledReactive = txreactive.NewReactiveDescriptor(false)
	w.disabledReactive.Watch(func(disabled bool) { w.dispatchWatchDisabled(disabled) })
	bind(w.disabledReactive, "disabled")

	w.hoverStyleReactive = txreactive.NewReactiveDescriptorFunc(func() rich.Style { return rich.NullStyle() }, txreactive.WithReactiveRepaint(false))
	w.hoverStyleReactive.Watch(func(previous, current rich.Style) { w.dispatchWatchHoverStyle(previous, current) })
	bind(w.hoverStyleReactive, "hover_style")

	w.highlightLinkIDReactive = txreactive.NewReactiveDescriptor("")
	bind(w.highlightLinkIDReactive, "highlight_link_id")

	w.loadingReactive = txreactive.NewReactiveDescriptor(false)
	w.loadingReactive.Watch(func(loading bool) { w.WatchLoading(loading) })
	bind(w.loadingReactive, "loading")

	w.virtualSizeReactive = txreactive.NewReactiveDescriptor(txgeom.Size{}, txreactive.WithReactiveLayout(true))
	bind(w.virtualSizeReactive, "virtual_size")

	w.hasFocusReactive = txreactive.NewReactiveDescriptor(false, txreactive.WithReactiveRepaint(false))
	w.hasFocusReactive.Watch(func(hasFocus bool) { w.dispatchWatchHasFocus(hasFocus) })
	bind(w.hasFocusReactive, "has_focus")

	w.mouseHoverReactive = txreactive.NewReactiveDescriptor(false, txreactive.WithReactiveRepaint(false))
	bind(w.mouseHoverReactive, "mouse_hover")

	w.scrollXReactive = txreactive.NewReactiveDescriptor(0.0, txreactive.WithReactiveRepaint(false), txreactive.WithReactiveLayout(false))
	w.scrollXReactive.Validate(func(value float64) float64 { return w.dispatchValidateScrollX(value) })
	w.scrollXReactive.Watch(func(oldValue, newValue float64) { w.dispatchWatchScrollX(oldValue, newValue) })
	bind(w.scrollXReactive, "scroll_x")

	w.scrollYReactive = txreactive.NewReactiveDescriptor(0.0, txreactive.WithReactiveRepaint(false), txreactive.WithReactiveLayout(false))
	w.scrollYReactive.Validate(func(value float64) float64 { return w.dispatchValidateScrollY(value) })
	w.scrollYReactive.Watch(func(oldValue, newValue float64) { w.dispatchWatchScrollY(oldValue, newValue) })
	bind(w.scrollYReactive, "scroll_y")

	w.scrollTargetXReactive = txreactive.NewReactiveDescriptor(0.0, txreactive.WithReactiveRepaint(false))
	w.scrollTargetXReactive.Validate(func(value float64) float64 { return w.dispatchValidateScrollTargetX(value) })
	bind(w.scrollTargetXReactive, "scroll_target_x")

	w.scrollTargetYReactive = txreactive.NewReactiveDescriptor(0.0, txreactive.WithReactiveRepaint(false))
	w.scrollTargetYReactive.Validate(func(value float64) float64 { return w.dispatchValidateScrollTargetY(value) })
	bind(w.scrollTargetYReactive, "scroll_target_y")

	w.showVerticalScrollbarReactive = txreactive.NewReactiveDescriptor(false, txreactive.WithReactiveLayout(true))
	bind(w.showVerticalScrollbarReactive, "show_vertical_scrollbar")

	w.showHorizontalScrollbarReactive = txreactive.NewReactiveDescriptor(false, txreactive.WithReactiveLayout(true))
	bind(w.showHorizontalScrollbarReactive, "show_horizontal_scrollbar")
}

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// Expand returns the expand reactive (Python's Widget.expand).
func (w *Widget) Expand() bool { return w.expandReactive.Get() }

// SetExpand sets the expand reactive.
func (w *Widget) SetExpand(value bool) error { return w.expandReactive.Set(value) }

// ExpandReactive returns the bound expand reactive descriptor.
func (w *Widget) ExpandReactive() *txreactive.Reactive[bool] { return w.expandReactive }

// Shrink returns the shrink reactive (Python's Widget.shrink).
func (w *Widget) Shrink() bool { return w.shrinkReactive.Get() }

// SetShrink sets the shrink reactive.
func (w *Widget) SetShrink(value bool) error { return w.shrinkReactive.Set(value) }

// ShrinkReactive returns the bound shrink reactive descriptor.
func (w *Widget) ShrinkReactive() *txreactive.Reactive[bool] { return w.shrinkReactive }

// AutoLinks returns the auto_links reactive (Python's Widget.auto_links).
func (w *Widget) AutoLinks() bool { return w.autoLinksReactive.Get() }

// SetAutoLinks sets the auto_links reactive.
func (w *Widget) SetAutoLinks(value bool) error { return w.autoLinksReactive.Set(value) }

// AutoLinksReactive returns the bound auto_links reactive descriptor.
func (w *Widget) AutoLinksReactive() *txreactive.Reactive[bool] { return w.autoLinksReactive }

// Disabled returns the disabled reactive (Python's Widget.disabled).
func (w *Widget) Disabled() bool { return w.disabledReactive.Get() }

// SetDisabled sets the disabled reactive.
func (w *Widget) SetDisabled(value bool) error { return w.disabledReactive.Set(value) }

// DisabledReactive returns the bound disabled reactive descriptor.
func (w *Widget) DisabledReactive() *txreactive.Reactive[bool] { return w.disabledReactive }

// HoverStyle returns the hover_style reactive (Python's Widget.hover_style,
// a rich Style).
func (w *Widget) HoverStyle() rich.Style { return w.hoverStyleReactive.Get() }

// SetHoverStyle sets the hover_style reactive.
func (w *Widget) SetHoverStyle(value rich.Style) error { return w.hoverStyleReactive.Set(value) }

// HoverStyleReactive returns the bound hover_style reactive descriptor.
func (w *Widget) HoverStyleReactive() *txreactive.Reactive[rich.Style] { return w.hoverStyleReactive }

// HighlightLinkID returns the highlight_link_id reactive (Python's
// Widget.highlight_link_id).
func (w *Widget) HighlightLinkID() string { return w.highlightLinkIDReactive.Get() }

// SetHighlightLinkID sets the highlight_link_id reactive.
func (w *Widget) SetHighlightLinkID(value string) error {
	return w.highlightLinkIDReactive.Set(value)
}

// HighlightLinkIDReactive returns the bound highlight_link_id reactive
// descriptor.
func (w *Widget) HighlightLinkIDReactive() *txreactive.Reactive[string] {
	return w.highlightLinkIDReactive
}

// Loading returns the loading reactive (Python's Widget.loading).
func (w *Widget) Loading() bool { return w.loadingReactive.Get() }

// SetLoading sets the loading reactive (Python's `widget.loading = value`).
// The watcher puts the widget into the loading state when mounted.
func (w *Widget) SetLoading(value bool) error { return w.loadingReactive.Set(value) }

// LoadingReactive returns the bound loading reactive descriptor.
func (w *Widget) LoadingReactive() *txreactive.Reactive[bool] { return w.loadingReactive }

// VirtualSize returns the virtual_size reactive (Python's Widget.virtual_size).
func (w *Widget) VirtualSize() txgeom.Size { return w.virtualSizeReactive.Get() }

// SetVirtualSize sets the virtual_size reactive.
func (w *Widget) SetVirtualSize(value txgeom.Size) error { return w.virtualSizeReactive.Set(value) }

// VirtualSizeReactive returns the bound virtual_size reactive descriptor.
func (w *Widget) VirtualSizeReactive() *txreactive.Reactive[txgeom.Size] {
	return w.virtualSizeReactive
}

// HasFocus returns the has_focus reactive (Python's Widget.has_focus).
func (w *Widget) HasFocus() bool { return w.hasFocusReactive.Get() }

// SetHasFocus sets the has_focus reactive.
func (w *Widget) SetHasFocus(value bool) error { return w.hasFocusReactive.Set(value) }

// HasFocusReactive returns the bound has_focus reactive descriptor.
func (w *Widget) HasFocusReactive() *txreactive.Reactive[bool] { return w.hasFocusReactive }

// MouseHover returns the mouse_hover reactive (Python's Widget.mouse_hover).
func (w *Widget) MouseHover() bool { return w.mouseHoverReactive.Get() }

// SetMouseHover sets the mouse_hover reactive.
func (w *Widget) SetMouseHover(value bool) error { return w.mouseHoverReactive.Set(value) }

// MouseHoverReactive returns the bound mouse_hover reactive descriptor.
func (w *Widget) MouseHoverReactive() *txreactive.Reactive[bool] { return w.mouseHoverReactive }

// ScrollX returns the scroll_x reactive (Python's Widget.scroll_x).
func (w *Widget) ScrollX() float64 { return w.scrollXReactive.Get() }

// SetScrollX sets the scroll_x reactive (validated against max_scroll_x).
func (w *Widget) SetScrollX(value float64) error { return w.scrollXReactive.Set(value) }

// ScrollXReactive returns the bound scroll_x reactive descriptor.
func (w *Widget) ScrollXReactive() *txreactive.Reactive[float64] { return w.scrollXReactive }

// ScrollY returns the scroll_y reactive (Python's Widget.scroll_y).
func (w *Widget) ScrollY() float64 { return w.scrollYReactive.Get() }

// SetScrollY sets the scroll_y reactive (validated against max_scroll_y).
func (w *Widget) SetScrollY(value float64) error { return w.scrollYReactive.Set(value) }

// ScrollYReactive returns the bound scroll_y reactive descriptor.
func (w *Widget) ScrollYReactive() *txreactive.Reactive[float64] { return w.scrollYReactive }

// ScrollTargetX returns the scroll_target_x reactive.
func (w *Widget) ScrollTargetX() float64 { return w.scrollTargetXReactive.Get() }

// SetScrollTargetX sets the scroll_target_x reactive.
func (w *Widget) SetScrollTargetX(value float64) error {
	return w.scrollTargetXReactive.Set(value)
}

// ScrollTargetXReactive returns the bound scroll_target_x reactive descriptor.
func (w *Widget) ScrollTargetXReactive() *txreactive.Reactive[float64] {
	return w.scrollTargetXReactive
}

// ScrollTargetY returns the scroll_target_y reactive.
func (w *Widget) ScrollTargetY() float64 { return w.scrollTargetYReactive.Get() }

// SetScrollTargetY sets the scroll_target_y reactive.
func (w *Widget) SetScrollTargetY(value float64) error {
	return w.scrollTargetYReactive.Set(value)
}

// ScrollTargetYReactive returns the bound scroll_target_y reactive descriptor.
func (w *Widget) ScrollTargetYReactive() *txreactive.Reactive[float64] {
	return w.scrollTargetYReactive
}

// ShowVerticalScrollbar returns the show_vertical_scrollbar reactive.
func (w *Widget) ShowVerticalScrollbar() bool { return w.showVerticalScrollbarReactive.Get() }

// SetShowVerticalScrollbar sets the show_vertical_scrollbar reactive.
func (w *Widget) SetShowVerticalScrollbar(value bool) error {
	return w.showVerticalScrollbarReactive.Set(value)
}

// ShowVerticalScrollbarReactive returns the bound show_vertical_scrollbar
// reactive descriptor.
func (w *Widget) ShowVerticalScrollbarReactive() *txreactive.Reactive[bool] {
	return w.showVerticalScrollbarReactive
}

// ShowHorizontalScrollbar returns the show_horizontal_scrollbar reactive.
func (w *Widget) ShowHorizontalScrollbar() bool {
	return w.showHorizontalScrollbarReactive.Get()
}

// SetShowHorizontalScrollbar sets the show_horizontal_scrollbar reactive.
func (w *Widget) SetShowHorizontalScrollbar(value bool) error {
	return w.showHorizontalScrollbarReactive.Set(value)
}

// ShowHorizontalScrollbarReactive returns the bound show_horizontal_scrollbar
// reactive descriptor.
func (w *Widget) ShowHorizontalScrollbarReactive() *txreactive.Reactive[bool] {
	return w.showHorizontalScrollbarReactive
}

// ---------------------------------------------------------------------------
// Reactive watchers and validators (Python watch_* / validate_* methods)
// ---------------------------------------------------------------------------

// WatchHoverStyle is called when the hover style changes (Python's
// watch_hover_style).
func (w *Widget) WatchHoverStyle(previousHoverStyle, hoverStyle rich.Style) {
	if w.AutoLinks() && !widgetAppMouseCaptured(w.App()) {
		_ = w.SetHighlightLinkID(hoverStyle.LinkID())
	}
}

// widgetAppMouseCaptured reports whether app.mouse_captured is not None.
func widgetAppMouseCaptured(app any) bool {
	if a := appOf(app); a != nil {
		return a.MouseCaptured() != nil
	}
	if provider, ok := app.(interface{ MouseCaptured() any }); ok {
		return provider.MouseCaptured() != nil
	}
	return false
}

func (w *Widget) dispatchWatchHoverStyle(previous, current rich.Style) {
	if hook, ok := w.widgetHookOuter().(interface {
		WatchHoverStyle(rich.Style, rich.Style)
	}); ok {
		hook.WatchHoverStyle(previous, current)
		return
	}
	w.WatchHoverStyle(previous, current)
}

// WatchScrollX is called when the horizontal scroll position changes (Python's
// watch_scroll_x).
func (w *Widget) WatchScrollX(oldValue, newValue float64) {
	if w.ShowHorizontalScrollbar() {
		widgetSetScrollbarPosition(w.HorizontalScrollbar(), newValue)
	}
	if math.Round(oldValue) != math.Round(newValue) {
		w.RefreshScroll()
	}
}

func (w *Widget) dispatchWatchScrollX(oldValue, newValue float64) {
	if hook, ok := w.widgetHookOuter().(interface{ WatchScrollX(float64, float64) }); ok {
		hook.WatchScrollX(oldValue, newValue)
		return
	}
	w.WatchScrollX(oldValue, newValue)
}

// WatchScrollY is called when the vertical scroll position changes (Python's
// watch_scroll_y).
func (w *Widget) WatchScrollY(oldValue, newValue float64) {
	if w.ShowVerticalScrollbar() {
		widgetSetScrollbarPosition(w.VerticalScrollbar(), newValue)
	}
	if w.anchored && w.anchorReleased {
		w.CheckAnchor()
	}
	if math.Round(oldValue) != math.Round(newValue) {
		w.RefreshScroll()
	}
}

func (w *Widget) dispatchWatchScrollY(oldValue, newValue float64) {
	if hook, ok := w.widgetHookOuter().(interface{ WatchScrollY(float64, float64) }); ok {
		hook.WatchScrollY(oldValue, newValue)
		return
	}
	w.WatchScrollY(oldValue, newValue)
}

// ValidateScrollX validates a scroll_x value (Python's validate_scroll_x).
func (w *Widget) ValidateScrollX(value float64) float64 {
	return txgeom.Clamp(value, 0, float64(w.MaxScrollX()))
}

func (w *Widget) dispatchValidateScrollX(value float64) float64 {
	if hook, ok := w.widgetHookOuter().(interface{ ValidateScrollX(float64) float64 }); ok {
		return hook.ValidateScrollX(value)
	}
	return w.ValidateScrollX(value)
}

// ValidateScrollTargetX validates a scroll_target_x value (Python's
// validate_scroll_target_x).
func (w *Widget) ValidateScrollTargetX(value float64) float64 {
	return math.Round(txgeom.Clamp(value, 0, float64(w.MaxScrollX())))
}

func (w *Widget) dispatchValidateScrollTargetX(value float64) float64 {
	if hook, ok := w.widgetHookOuter().(interface{ ValidateScrollTargetX(float64) float64 }); ok {
		return hook.ValidateScrollTargetX(value)
	}
	return w.ValidateScrollTargetX(value)
}

// ValidateScrollY validates a scroll_y value (Python's validate_scroll_y).
func (w *Widget) ValidateScrollY(value float64) float64 {
	return txgeom.Clamp(value, 0, float64(w.MaxScrollY()))
}

func (w *Widget) dispatchValidateScrollY(value float64) float64 {
	if hook, ok := w.widgetHookOuter().(interface{ ValidateScrollY(float64) float64 }); ok {
		return hook.ValidateScrollY(value)
	}
	return w.ValidateScrollY(value)
}

// ValidateScrollTargetY validates a scroll_target_y value (Python's
// validate_scroll_target_y).
func (w *Widget) ValidateScrollTargetY(value float64) float64 {
	return math.Round(txgeom.Clamp(value, 0, float64(w.MaxScrollY())))
}

func (w *Widget) dispatchValidateScrollTargetY(value float64) float64 {
	if hook, ok := w.widgetHookOuter().(interface{ ValidateScrollTargetY(float64) float64 }); ok {
		return hook.ValidateScrollTargetY(value)
	}
	return w.ValidateScrollTargetY(value)
}

// WatchHasFocus updates styles when focus changes (Python's watch_has_focus).
func (w *Widget) WatchHasFocus(hasFocus bool) {
	w.UpdateNodeStyles()
}

func (w *Widget) dispatchWatchHasFocus(hasFocus bool) {
	if hook, ok := w.widgetHookOuter().(interface{ WatchHasFocus(bool) }); ok {
		hook.WatchHasFocus(hasFocus)
		return
	}
	w.WatchHasFocus(hasFocus)
}

// WatchDisabled updates the styles of the widget and its children when
// disabled is toggled (Python's watch_disabled).
func (w *Widget) WatchDisabled(disabled bool) {
	if disabled && w.MouseHover() {
		var mouseOver any
		if app := appOf(w.App()); app != nil {
			mouseOver = app.MouseOver()
		} else if provider, ok := w.App().(interface{ MouseOver() any }); ok {
			mouseOver = provider.MouseOver()
		}
		if mouseOver != nil {
			// Ensure the widget gets a Leave if it is disabled while hovered.
			w.MessagePump.queue.put(NewLeave(mouseOver))
		}
	}
	if disabled {
		if focused := widgetScreenFocused(w.Screen()); focused != nil {
			focusedNode := domNodeOf(focused)
			for _, ancestor := range w.AncestorsWithSelf() {
				if domNodeOf(ancestor) == focusedNode {
					if blurrer, ok := focused.(interface{ Blur() *Widget }); ok {
						blurrer.Blur()
					} else if screen := screenOf(w.Screen()); screen != nil {
						screen.ResetFocus(focused)
					} else if provider, ok := w.Screen().(interface{ ResetFocus(any, ...[]any) }); ok {
						provider.ResetFocus(focused)
					}
					break
				}
			}
		}
	}
	w.UpdateNodeStyles()
}

func (w *Widget) dispatchWatchDisabled(disabled bool) {
	if hook, ok := w.widgetHookOuter().(interface{ WatchDisabled(bool) }); ok {
		hook.WatchDisabled(disabled)
		return
	}
	w.WatchDisabled(disabled)
}

// WatchLoading is called when the loading reactive changes (Python's
// _watch_loading).
func (w *Widget) WatchLoading(loading bool) {
	if !w.IsMounted() {
		w.MessagePump.CallLater(func() { w.SetLoadingState(loading) })
	} else {
		w.SetLoadingState(loading)
	}
}

// ---------------------------------------------------------------------------
// widget helpers
// ---------------------------------------------------------------------------

// widgetOfNode returns the outer Widget for a DOMNode, or nil.
func widgetOfNode(d *DOMNode) *Widget {
	if d == nil {
		return nil
	}
	if w, ok := domOuterOf(d).(interface{ WidgetBase() *Widget }); ok {
		return w.WidgetBase()
	}
	return nil
}

// widgetOf returns the Widget for a value, or nil.
func widgetOf(value any) *Widget {
	if value == nil {
		return nil
	}
	if w, ok := value.(interface{ WidgetBase() *Widget }); ok {
		return w.WidgetBase()
	}
	if d := domNodeOf(value); d != nil {
		if w, ok := domOuterOf(d).(interface{ WidgetBase() *Widget }); ok {
			return w.WidgetBase()
		}
	}
	return nil
}

// widgetSame reports whether two values refer to the same widget/node.
func widgetSame(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	da, db := domNodeOf(a), domNodeOf(b)
	if da != nil && db != nil {
		return da == db
	}
	return querySameNode(a, b)
}

// widgetOuter returns the outer widget value (the concrete widget type).
func (w *Widget) widgetOuter() any {
	return w.outerSelf()
}

// widgetHookOuter returns the concrete widget value when w is embedded in a
// larger type, or nil for a standalone *Widget.
func (w *Widget) widgetHookOuter() any {
	if w == nil {
		return nil
	}
	outer := w.outerSelf()
	if outer == nil || outer == any(w) {
		return nil
	}
	return outer
}

// widgetOverride returns the most-derived override of interface T declared by
// a widget subclass in the embedding chain. Base types (Widget and DOMNode)
// are never matched, so callers can safely fall back to their own
// implementation.
func widgetOverride[T any](w *Widget) (T, bool) {
	var zero T
	if w == nil {
		return zero, false
	}
	for _, node := range buildTypeChain(w.outerSelf()) {
		if isMessagePumpType(node.typ) || domIsBaseDOMNodeType(node.typ) {
			continue
		}
		if domDerefType(node.typ) == widgetStructType {
			break
		}
		if provider, ok := domNodeProvider[T](node); ok {
			return provider, true
		}
	}
	return zero, false
}

// widgetCallLater schedules callback on the app when possible, otherwise on
// the widget's own message pump.
func (w *Widget) widgetCallLater(callback func()) {
	if callback == nil {
		return
	}
	if scheduler, ok := w.App().(interface {
		CallLater(func()) bool
	}); ok {
		scheduler.CallLater(callback)
		return
	}
	w.MessagePump.CallLater(callback)
}

// widgetApp returns the app host as an interface value (nil when absent).
func (w *Widget) widgetApp() any {
	if app := w.App(); app != nil {
		return app
	}
	return nil
}

// widgetScreen returns the screen as an interface value (nil when absent).
func (w *Widget) widgetScreen() any {
	if screen := w.Screen(); screen != nil {
		return screen
	}
	return nil
}

// CallLater schedules a callback to run after all messages currently queued in
// this widget have been processed (Python's MessagePump.call_later). It
// shadows MessagePump.CallLater to satisfy the ScalarAnimationWidget
// interface; use w.MessagePump.CallLater(callback, args...) for arguments.
func (w *Widget) CallLater(callback func()) {
	if callback == nil {
		return
	}
	w.MessagePump.CallLater(callback)
}

// AppSize returns the app's viewport size (Python's widget.app.size), used by
// scalar animations.
func (w *Widget) AppSize() txgeom.Size {
	appValue := w.App()
	if app := appOf(appValue); app != nil {
		return app.Size()
	}
	if provider, ok := appValue.(interface{ Size() txgeom.Size }); ok {
		return provider.Size()
	}
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		return screen.Size()
	}
	if provider, ok := screenValue.(interface{ Size() txgeom.Size }); ok {
		return provider.Size()
	}
	return txgeom.Size{}
}

// ---------------------------------------------------------------------------
// Screen and app reflection helpers
// ---------------------------------------------------------------------------

// widgetScreenPost posts a message to screen, if possible.
func widgetScreenPost(screen any, message any) bool {
	if s := screenOf(screen); s != nil {
		return s.PostMessage(message)
	}
	if poster, ok := screen.(interface{ PostMessage(any) bool }); ok {
		return poster.PostMessage(message)
	}
	return false
}

// widgetScreenFocused returns the focused widget for a screen value.
func widgetScreenFocused(screenValue any) any {
	if screen := screenOf(screenValue); screen != nil {
		return screen.Focused
	}
	if provider, ok := screenValue.(interface{ FocusedWidget() any }); ok {
		return provider.FocusedWidget()
	}
	return nil
}

// widgetScreenMaximized returns the maximized widget for a screen value.
func widgetScreenMaximized(screenValue any) any {
	if screen := screenOf(screenValue); screen != nil {
		return screen.Maximized
	}
	if provider, ok := screenValue.(interface{ MaximizedWidget() any }); ok {
		return provider.MaximizedWidget()
	}
	return nil
}

// widgetScreenSize returns the screen size (Python's self.screen.size).
func (w *Widget) widgetScreenSize() txgeom.Size {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		return screen.Size()
	}
	if provider, ok := screenValue.(interface{ Size() txgeom.Size }); ok {
		return provider.Size()
	}
	return w.AppSize()
}

// appScrollSensitivityX returns the app's horizontal scroll sensitivity, or
// nil when there is no app.
func appScrollSensitivityX(host AppHost) *float64 {
	if a := appOf(host); a != nil {
		value := a.scrollSensitivityX
		return &value
	}
	return nil
}

// appScrollSensitivityY returns the app's vertical scroll sensitivity, or
// nil when there is no app.
func appScrollSensitivityY(host AppHost) *float64 {
	if a := appOf(host); a != nil {
		value := a.scrollSensitivityY
		return &value
	}
	return nil
}

// floatOrDefault returns pointer value, or fallback when nil.
func floatOrDefault(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}

// widgetAppStylesheet returns the app's stylesheet, if available.
func widgetAppStylesheet(app any) *Stylesheet {
	if a := appOf(app); a != nil {
		return a.Stylesheet()
	}
	return nil
}

// widgetScreenFindWidget calls screen.find_widget(widget) and extracts the
// placement region, virtual region and dock gutter. found is false when there
// is no screen, the widget is not in the layout, or the screen has no
// compositor.
func (w *Widget) widgetScreenFindWidget() (region txgeom.Region, virtualRegion txgeom.Region, dockGutter txgeom.Spacing, found bool) {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		geometry, err := screen.FindWidget(w.outerSelf())
		if err != nil {
			return txgeom.Region{}, txgeom.Region{}, txgeom.Spacing{}, false
		}
		return geometry.Region, geometry.VirtualRegion, geometry.DockGutter, true
	}
	if finder, ok := screenValue.(interface {
		FindWidget(any) (txgeom.Region, error)
	}); ok {
		region, err := finder.FindWidget(w.outerSelf())
		if err != nil {
			return txgeom.Region{}, txgeom.Region{}, txgeom.Spacing{}, false
		}
		return region, region, txgeom.Spacing{}, true
	}
	return txgeom.Region{}, txgeom.Region{}, txgeom.Spacing{}, false
}

// widgetScreenSelection returns the current text selection for this widget
// (Python's self.screen.selections.get(self, None)).
func (w *Widget) widgetScreenSelection() *txselection.Selection {
	screen := screenOf(w.Screen())
	if screen == nil || screen.Selections == nil {
		return nil
	}
	if selection, ok := screen.Selections[w.outerSelf()]; ok {
		copied := selection
		return &copied
	}
	if dn := domNodeOf(w.outerSelf()); dn != nil {
		if selection, ok := screen.Selections[dn]; ok {
			copied := selection
			return &copied
		}
	}
	return nil
}

// widgetCompositorHasVisible reports whether the screen's compositor lists
// target as a visible widget. known is false when the compositor is not
// accessible.
func (w *Widget) widgetCompositorHasVisible(target any) (visible bool, known bool) {
	screen := screenOf(w.Screen())
	if screen == nil {
		return false, false
	}
	return screen.compositorHasVisible(target)
}

// ---------------------------------------------------------------------------
// Properties: siblings and scrolling permissions
// ---------------------------------------------------------------------------

// Siblings returns the widget's siblings, excluding itself (Python's
// siblings).
func (w *Widget) Siblings() []any {
	parent := w.ParentDOMNode()
	if parent == nil || parent.nodes == nil {
		return nil
	}
	values := parent.nodes.Values()
	siblings := make([]any, 0, len(values))
	for _, sibling := range values {
		if widgetSame(sibling, w.outerSelf()) {
			continue
		}
		siblings = append(siblings, sibling)
	}
	return siblings
}

// VisibleSiblings returns the siblings which are visible and displayed
// (Python's visible_siblings).
func (w *Widget) VisibleSiblings() []any {
	siblings := w.Siblings()
	visible := make([]any, 0, len(siblings))
	for _, sibling := range siblings {
		dn := domNodeOf(sibling)
		if dn == nil {
			continue
		}
		if dn.Visible() && dn.Display() {
			visible = append(visible, sibling)
		}
	}
	return visible
}

// AllowVerticalScroll reports whether vertical scrolling is permitted
// (Python's allow_vertical_scroll).
func (w *Widget) AllowVerticalScroll() bool {
	if w.CheckDisabled() {
		return false
	}
	return w.callIsScrollable() && w.ShowVerticalScrollbar()
}

func (w *Widget) callAllowVerticalScroll() bool {
	if hook, ok := w.widgetHookOuter().(interface{ AllowVerticalScroll() bool }); ok {
		return hook.AllowVerticalScroll()
	}
	return w.AllowVerticalScroll()
}

// AllowHorizontalScroll reports whether horizontal scrolling is permitted
// (Python's allow_horizontal_scroll).
func (w *Widget) AllowHorizontalScroll() bool {
	if w.CheckDisabled() {
		return false
	}
	return w.callIsScrollable() && w.ShowHorizontalScrollbar()
}

func (w *Widget) callAllowHorizontalScroll() bool {
	if hook, ok := w.widgetHookOuter().(interface{ AllowHorizontalScroll() bool }); ok {
		return hook.AllowHorizontalScroll()
	}
	return w.AllowHorizontalScroll()
}

// AllowScroll reports whether both axis may be scrolled (Python's
// _allow_scroll).
func (w *Widget) AllowScroll() bool {
	return w.callIsScrollable() &&
		(w.callAllowHorizontalScroll() || w.callAllowVerticalScroll())
}

// AllowMaximize reports whether the widget may be maximized (Python's
// allow_maximize).
func (w *Widget) AllowMaximize() bool {
	if w.CanMaximize != nil {
		return *w.CanMaximize
	}
	if value, set := w.widgetClassAllowMaximize(); set {
		return value
	}
	return w.CanFocus
}

func (w *Widget) callAllowMaximize() bool {
	if hook, ok := w.widgetHookOuter().(interface{ AllowMaximize() bool }); ok {
		return hook.AllowMaximize()
	}
	return w.AllowMaximize()
}

// Offset returns the widget offset from the origin (Python's offset property).
func (w *Widget) Offset() txgeom.Offset {
	offset, err := w.Styles().Offset().Resolve(w.Size(), w.widgetScreenSize())
	if err != nil {
		return txgeom.Offset{}
	}
	return offset
}

// SetOffset sets the widget offset (Python's offset setter).
func (w *Widget) SetOffset(offset txgeom.Offset) error {
	return w.Styles().SetOffset(txcssscalar.ScalarOffsetFromOffset(offset))
}

// Opacity returns the total opacity of the widget, multiplied with all
// ancestors (Python's opacity).
func (w *Widget) Opacity() float64 {
	opacity := 1.0
	ancestors := w.AncestorsWithSelf()
	for index := len(ancestors) - 1; index >= 0; index-- {
		dn := domNodeOf(ancestors[index])
		if dn == nil || dn.Styles() == nil {
			continue
		}
		opacity *= dn.Styles().Opacity()
		if opacity == 0 {
			break
		}
	}
	return opacity
}

// IsAnchored reports whether the widget is anchored (Python's is_anchored).
func (w *Widget) IsAnchored() bool { return w.anchored }

// Anchor anchors a scrollable widget so it stays scrolled to the bottom when
// new content is added (Python's anchor).
func (w *Widget) Anchor(anchor ...bool) {
	value := true
	if len(anchor) > 0 {
		value = anchor[0]
	}
	w.anchored = value
	if value {
		w.ScrollEnd(WithScrollImmediate(true), WithScrollAnimate(false))
	}
}

// ReleaseAnchor releases the anchor (Python's release_anchor).
func (w *Widget) ReleaseAnchor() {
	_ = w.SetScrollTargetY(w.ScrollY())
	w.anchorReleased = true
}

// AnchorReleased reports whether the anchor has been released (Python's
// _anchor_released).
func (w *Widget) AnchorReleased() bool { return w.anchorReleased }

// CheckAnchor restores the anchor when scrolled back to the bottom (Python's
// _check_anchor).
func (w *Widget) CheckAnchor() {
	if w.anchored && w.anchorReleased && w.ScrollY() >= float64(w.MaxScrollY()) {
		w.anchorReleased = false
	}
}

// IsMouseOver reports whether the mouse is currently over this widget
// (Python's is_mouse_over).
func (w *Widget) IsMouseOver() bool {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		if !screen.IsActive() {
			return false
		}
		app := appOf(w.App())
		if app == nil {
			if provider, ok := w.App().(interface{ MousePosition() txgeom.Offset }); ok {
				position := provider.MousePosition()
				for _, region := range screen.GetWidgetsAt(position.X, position.Y) {
					if widgetSame(region.Widget, w.outerSelf()) {
						return true
					}
				}
			}
			return false
		}
		position := app.MousePosition()
		for _, region := range screen.GetWidgetsAt(position.X, position.Y) {
			if widgetSame(region.Widget, w.outerSelf()) {
				return true
			}
		}
		return false
	}
	if provider, ok := screenValue.(interface {
		IsActive() bool
		GetWidgetsAt(int, int) []any
	}); ok {
		if !provider.IsActive() {
			return false
		}
		position := txgeom.Offset{}
		if app := appOf(w.App()); app != nil {
			position = app.MousePosition()
		} else if appProvider, ok := w.App().(interface{ MousePosition() txgeom.Offset }); ok {
			position = appProvider.MousePosition()
		} else {
			return false
		}
		for _, widget := range provider.GetWidgetsAt(position.X, position.Y) {
			if widgetSame(widget, w.outerSelf()) {
				return true
			}
		}
	}
	return false
}

// IsMaximized reports whether this widget is maximized (Python's is_maximized).
func (w *Widget) IsMaximized() bool {
	maximized := widgetScreenMaximized(w.Screen())
	return maximized != nil && widgetSame(maximized, w.outerSelf())
}

// IsInMaximizedView reports whether this widget, or a parent, is maximized
// (Python's is_in_maximized_view).
func (w *Widget) IsInMaximizedView() bool {
	maximized := widgetScreenMaximized(w.Screen())
	if maximized == nil {
		return false
	}
	for _, node := range w.AncestorsWithSelf() {
		if widgetSame(node, maximized) {
			return true
		}
	}
	return false
}

// RenderWidget returns the widget the compositor should render: the cover
// widget if one is set, otherwise the widget itself (Python's _render_widget).
func (w *Widget) RenderWidget() any {
	if w.coverWidget != nil {
		return w.coverWidget
	}
	return w.outerSelf()
}

// CoverWidget returns the widget covering this widget, or nil (Python's
// _cover_widget). It returns an untyped nil when unset so reflective layout
// helpers detect the absence correctly.
func (w *Widget) CoverWidget() any {
	if w.coverWidget == nil {
		return nil
	}
	return w.coverWidget
}

// TextSelection returns the text selection for this widget, or nil (Python's
// text_selection).
func (w *Widget) TextSelection() *txselection.Selection { return w.widgetScreenSelection() }

// GetCommonAncestor returns the nearest common ancestor widget of this widget
// and other (Python's Widget.get_common_ancestor). It returns nil when there is
// no common ancestor.
func (w *Widget) GetCommonAncestor(other any) any {
	otherWidget := widgetOf(other)
	if otherWidget == nil {
		return nil
	}
	otherAncestors := otherWidget.Ancestors()
	otherSet := make(map[*DOMNode]struct{}, len(otherAncestors))
	for _, ancestor := range otherAncestors {
		if dn := domNodeOf(ancestor); dn != nil {
			otherSet[dn] = struct{}{}
		}
	}
	for _, node := range w.Ancestors() {
		if dn := domNodeOf(node); dn != nil {
			if _, ok := otherSet[dn]; ok {
				if wd := widgetOf(node); wd != nil {
					return node
				}
			}
		}
	}
	return nil
}

// GetCommonAncestor finds the common ancestor of widget1 and widget2
// (Python's Widget.get_common_ancestor classmethod). When there is no common
// ancestor, defaultWidget is returned if provided, otherwise nil.
func GetCommonAncestor(widget1, widget2 any, defaultWidget ...any) any {
	w1 := widgetOf(widget1)
	if w1 != nil {
		if ancestor := w1.GetCommonAncestor(widget2); ancestor != nil {
			return ancestor
		}
	}
	if len(defaultWidget) > 0 {
		return defaultWidget[0]
	}
	return nil
}

// FocusOnClick reports whether the widget should be focused automatically on
// click (Python's focus_on_click).
func (w *Widget) FocusOnClick() bool {
	return widgetOwnerFocusOnClick(w.outerSelf(), true)
}

func (w *Widget) callFocusOnClick() bool {
	if hook, ok := w.widgetHookOuter().(interface{ FocusOnClick() bool }); ok {
		return hook.FocusOnClick()
	}
	return w.FocusOnClick()
}

// GetLineFilters returns the line filters enabled for this widget (Python's
// get_line_filters).
func (w *Widget) GetLineFilters() []Filter {
	if app := appOf(w.App()); app != nil {
		return app.GetLineFilters()
	}
	return nil
}

// callPostRegister invokes the outer widget's PostRegister override, or the
// base implementation when not overridden.
func (w *Widget) callPostRegister(app any) {
	if hook, ok := w.widgetHookOuter().(interface{ PostRegister(any) }); ok {
		hook.PostRegister(app)
		return
	}
	w.PostRegister(app)
}

// PreflightChecks is called in debug mode to perform preflight checks
// (Python's preflight_checks). The base implementation does nothing.
func (w *Widget) PreflightChecks() {}

// PreRender is called prior to rendering (Python's pre_render).
func (w *Widget) PreRender() {
	w.cacheMu.Lock()
	w.visualStyle = nil
	w.cacheMu.Unlock()
}

func (w *Widget) callPreRender() {
	if hook, ok := w.widgetHookOuter().(interface{ PreRender() }); ok {
		hook.PreRender()
		return
	}
	w.PreRender()
}

// Cover sets a widget used to replace the visuals of this widget (used for the
// loading indicator; Python's _cover).
func (w *Widget) Cover(widget any) {
	w.Uncover()
	w.coverWidget = widgetOf(widget)
	if w.coverWidget == nil {
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.MessagePump.Attach(&w.MessagePump)
		if w.App() != nil {
			dn.StartMessages()
		}
		if app := w.App(); app != nil {
			if wd := widgetOf(widget); wd != nil {
				wd.callPostRegister(app)
			} else {
				dn.PostRegister(app)
			}
			if sheet := widgetAppStylesheet(app); sheet != nil {
				_ = sheet.Apply(widget)
			}
		}
	}
	w.Refresh(WithDOMRefreshLayout(true))
}

// Uncover removes any widget previously set via Cover (Python's _uncover).
func (w *Widget) Uncover() {
	if w.coverWidget != nil {
		_ = w.coverWidget.Remove()
		w.coverWidget = nil
		w.Refresh(WithDOMRefreshLayout(true))
	}
}

// ProcessLayout is a hook to allow manipulation of widget placements before
// rendering (Python's process_layout).
func (w *Widget) ProcessLayout(placements []WidgetPlacement) []WidgetPlacement {
	return placements
}

func (w *Widget) callProcessLayout(placements []WidgetPlacement) []WidgetPlacement {
	if hook, ok := w.widgetHookOuter().(interface {
		ProcessLayout([]WidgetPlacement) []WidgetPlacement
	}); ok {
		return hook.ProcessLayout(placements)
	}
	return w.ProcessLayout(placements)
}

// CheckDisabled reports whether the widget is disabled either explicitly or
// because it is loading (Python's _check_disabled).
func (w *Widget) CheckDisabled() bool {
	return w.Disabled() || w.Loading()
}

// Tooltip returns the tooltip for the widget, or nil (Python's tooltip).
func (w *Widget) Tooltip() any { return w.tooltip }

// SetTooltip sets the tooltip and notifies the screen (Python's tooltip
// setter).
func (w *Widget) SetTooltip(tooltip any) {
	w.tooltip = tooltip
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		screen.UpdateTooltip(w.outerSelf())
		return
	}
	if provider, ok := screenValue.(interface{ UpdateTooltip(any) }); ok {
		provider.UpdateTooltip(w.outerSelf())
	}
}

// WithTooltip sets the tooltip and returns the widget for chaining (Python's
// with_tooltip).
func (w *Widget) WithTooltip(tooltip any) *Widget {
	w.SetTooltip(tooltip)
	return w
}

// AllowFocus reports whether the widget is permitted to focus (Python's
// allow_focus).
func (w *Widget) AllowFocus() bool { return w.CanFocus }

func (w *Widget) callAllowFocus() bool {
	if hook, ok := w.widgetHookOuter().(interface{ AllowFocus() bool }); ok {
		return hook.AllowFocus()
	}
	return w.AllowFocus()
}

// AllowFocusChildren reports whether the widget's children may be focused
// (Python's allow_focus_children).
func (w *Widget) AllowFocusChildren() bool { return w.CanFocusChildren }

func (w *Widget) callAllowFocusChildren() bool {
	if hook, ok := w.widgetHookOuter().(interface{ AllowFocusChildren() bool }); ok {
		return hook.AllowFocusChildren()
	}
	return w.AllowFocusChildren()
}

// AllowSelect reports whether this widget permits text selection (Python's
// allow_select).
func (w *Widget) AllowSelect() bool {
	return widgetOwnerAllowSelect(w.outerSelf(), true)
}

func (w *Widget) callAllowSelect() bool {
	if hook, ok := w.widgetHookOuter().(interface{ AllowSelect() bool }); ok {
		return hook.AllowSelect()
	}
	return w.AllowSelect()
}

// ComposeAddChild adds a widget to the pending children during composition
// (Python's compose_add_child).
func (w *Widget) ComposeAddChild(widget any) {
	w.pendingChildren = append(w.pendingChildren, widget)
}

// IsDisabled reports whether the widget is disabled because it or an ancestor
// has disabled=true (Python's is_disabled).
func (w *Widget) IsDisabled() bool {
	node := any(w.outerSelf())
	for {
		wd := widgetOf(node)
		if wd == nil {
			return false
		}
		if wd.Disabled() {
			return true
		}
		parent := wd.ParentNode()
		if parent == nil {
			return false
		}
		node = parent
	}
}

// HasFocusWithin reports whether any descendant is focused (Python's
// has_focus_within).
func (w *Widget) HasFocusWithin() bool {
	focused := widgetScreenFocused(w.Screen())
	if focused == nil {
		return false
	}
	target := domNodeOf(w.outerSelf())
	node := domNodeOf(focused)
	for node != nil {
		if node == target {
			return true
		}
		node = node.ParentDOMNode()
	}
	return false
}

// widgetPseudoScan returns the parent's node list update counter and displayed
// children, or (0, nil, false) when there is no parent.
func (w *Widget) widgetPseudoParent() (parent *DOMNode, updates int, displayed []any, displayedReverse []any, ok bool) {
	parent = w.ParentDOMNode()
	if parent == nil || parent.nodes == nil {
		return nil, 0, nil, nil, false
	}
	updates = parent.nodes.Updates()
	displayed = parent.nodes.Displayed()
	displayedReverse = make([]any, 0, len(displayed))
	for node := range parent.nodes.DisplayedReverse() {
		displayedReverse = append(displayedReverse, node)
	}
	return parent, updates, displayed, displayedReverse, true
}

// widgetIsInstanceOf reports whether node is an instance of the same widget
// type as self (Python's isinstance(node, type(self))).
func (w *Widget) widgetIsInstanceOf(node any) bool {
	selfType := reflect.TypeOf(w.outerSelf())
	nodeType := reflect.TypeOf(node)
	if selfType == nil || nodeType == nil {
		return false
	}
	if nodeType.AssignableTo(selfType) {
		return true
	}
	for _, typeNode := range buildTypeChain(node) {
		if domDerefType(typeNode.typ) == domDerefType(selfType) {
			return true
		}
	}
	return false
}

// FirstOfType reports whether this is the first widget of its type in its
// siblings (Python's first_of_type).
func (w *Widget) FirstOfType() bool {
	_, updates, displayed, _, ok := w.widgetPseudoParent()
	if !ok {
		return true
	}
	if updates == w.firstOfType.updates {
		return w.firstOfType.value
	}
	for _, node := range displayed {
		if w.widgetIsInstanceOf(node) {
			w.firstOfType = widgetPseudoCache{updates: updates, value: widgetSame(node, w.outerSelf())}
			return w.firstOfType.value
		}
	}
	return false
}

// LastOfType reports whether this is the last widget of its type in its
// siblings (Python's last_of_type).
func (w *Widget) LastOfType() bool {
	_, updates, _, displayedReverse, ok := w.widgetPseudoParent()
	if !ok {
		return true
	}
	if updates == w.lastOfType.updates {
		return w.lastOfType.value
	}
	for _, node := range displayedReverse {
		if w.widgetIsInstanceOf(node) {
			w.lastOfType = widgetPseudoCache{updates: updates, value: widgetSame(node, w.outerSelf())}
			return w.lastOfType.value
		}
	}
	return false
}

// FirstChild reports whether this is the first widget in its siblings
// (Python's first_child).
func (w *Widget) FirstChild() bool {
	_, updates, displayed, _, ok := w.widgetPseudoParent()
	if !ok {
		return true
	}
	if updates == w.firstChild.updates {
		return w.firstChild.value
	}
	for _, node := range displayed {
		w.firstChild = widgetPseudoCache{updates: updates, value: widgetSame(node, w.outerSelf())}
		return w.firstChild.value
	}
	return false
}

// LastChild reports whether this is the last widget in its siblings (Python's
// last_child).
func (w *Widget) LastChild() bool {
	_, updates, _, displayedReverse, ok := w.widgetPseudoParent()
	if !ok {
		return true
	}
	if updates == w.lastChild.updates {
		return w.lastChild.value
	}
	for _, node := range displayedReverse {
		w.lastChild = widgetPseudoCache{updates: updates, value: widgetSame(node, w.outerSelf())}
		return w.lastChild.value
	}
	return false
}

// IsOdd reports whether this widget is at an oddly numbered position within
// its siblings (Python's is_odd).
func (w *Widget) IsOdd() bool {
	parent, updates, _, _, ok := w.widgetPseudoParent()
	if !ok {
		return true
	}
	if updates == w.odd.updates {
		return w.odd.value
	}
	displayed := parent.nodes.DisplayedAndVisible()
	for index, node := range displayed {
		if widgetSame(node, w.outerSelf()) {
			isOdd := index%2 == 0
			w.odd = widgetPseudoCache{updates: updates, value: isOdd}
			return isOdd
		}
	}
	return false
}

// IsEven reports whether this widget is at an evenly numbered position within
// its siblings (Python's is_even).
func (w *Widget) IsEven() bool { return !w.IsOdd() }

// ClearCachedDimensions clears cached results of GetContentWidth and
// GetContentHeight (Python's clear_cached_dimensions).
func (w *Widget) ClearCachedDimensions() {
	w.cacheMu.Lock()
	w.contentWidthCache = widgetContentSizeCache{}
	w.contentHeightCache = widgetContentSizeCache{}
	w.cacheMu.Unlock()
}

// GetLoadingWidget returns a widget to display a loading indicator (Python's
// get_loading_widget).
func (w *Widget) GetLoadingWidget() any {
	screen := screenOf(w.Screen())
	if screen == nil {
		return nil
	}
	return screen.GetLoadingWidget()
}

func (w *Widget) callGetLoadingWidget() any {
	if hook, ok := w.widgetHookOuter().(interface{ GetLoadingWidget() any }); ok {
		return hook.GetLoadingWidget()
	}
	return w.GetLoadingWidget()
}

// SetLoadingState puts the widget into or out of the loading state (Python's
// set_loading). Use SetLoading to change the loading reactive.
func (w *Widget) SetLoadingState(loading bool) {
	if loading {
		indicator := w.callGetLoadingWidget()
		if indicator != nil {
			if classer, ok := indicator.(interface{ AddClass(...string) error }); ok {
				_ = classer.AddClass("-textual-loading-indicator")
			} else if dn := domNodeOf(indicator); dn != nil {
				_ = dn.AddClass("-textual-loading-indicator")
			}
			w.Cover(indicator)
		}
	} else {
		w.Uncover()
	}
	if screen := screenOf(w.Screen()); screen != nil {
		screen.UpdatePointerShape()
	}
}

// ---------------------------------------------------------------------------
// Component and visual styles
// ---------------------------------------------------------------------------

// widgetComponentRichStyle computes (and caches) the rich styles for the named
// component classes. It returns (full, partial, error).
func (w *Widget) widgetComponentRichStyle(names []string, partial bool) (rich.Style, rich.Style, error) {
	key := strings.Join(names, "\x00")
	w.cacheMu.Lock()
	cached, ok := w.richStyleCache[key]
	w.cacheMu.Unlock()
	if !ok {
		componentStyles, err := w.GetComponentStyles(names...)
		if err != nil {
			return rich.NullStyle(), rich.NullStyle(), err
		}
		style := componentStyles.RichStyle()
		textOpacity := componentStyles.TextOpacity()
		if textOpacity < 1 && style.Bgcolor != nil {
			background := widgetColorFromRich(style.Bgcolor)
			color := background.Add(componentStyles.Color().MultiplyAlpha(textOpacity))
			added := rich.StyleFromColor(richColorFromTextual(color))
			style = style.Add(&added)
		}
		partialStyle := componentStyles.PartialRichStyle()
		cached = [2]rich.Style{style, partialStyle}
		w.cacheMu.Lock()
		w.richStyleCache[key] = cached
		w.cacheMu.Unlock()
	}
	return cached[0], cached[1], nil
}

// GetComponentRichStyle returns the Rich style for a component class (Python's
// get_component_rich_style). When the component style does not exist the
// optional default is returned; without a default it panics with a
// *DOMKeyError, mirroring Python's KeyError.
func (w *Widget) GetComponentRichStyle(name string, defaultStyle ...rich.Style) rich.Style {
	style, _, err := w.widgetComponentRichStyle([]string{name}, false)
	if err != nil {
		if len(defaultStyle) > 0 {
			return defaultStyle[0]
		}
		panic(err)
	}
	return style
}

// GetComponentRichStylePartial returns the partial (not combined with parent)
// Rich style for a component class, or the default if it does not exist.
func (w *Widget) GetComponentRichStylePartial(name string, defaultStyle ...rich.Style) rich.Style {
	_, partialStyle, err := w.widgetComponentRichStyle([]string{name}, true)
	if err != nil {
		if len(defaultStyle) > 0 {
			return defaultStyle[0]
		}
		panic(err)
	}
	return partialStyle
}

// GetComponentRichStyleNames returns the full or partial Rich style for a
// tuple of component class names (Python's get_component_rich_style with
// *names).
func (w *Widget) GetComponentRichStyleNames(names []string, partial bool, defaultStyle ...rich.Style) (rich.Style, error) {
	style, partialStyle, err := w.widgetComponentRichStyle(names, partial)
	if err != nil {
		if len(defaultStyle) > 0 {
			return defaultStyle[0], nil
		}
		return rich.NullStyle(), err
	}
	if partial {
		return partialStyle, nil
	}
	return style, nil
}

// pseudoClassesCacheKey returns Python's _pseudo_classes_cache_key.
func (w *Widget) pseudoClassesCacheKey() string {
	return fmt.Sprintf("%t,%t,%t", w.MouseHover(), w.HasFocus(), w.IsDisabled())
}

// getVisualStyle computes the visual style, optionally partial and including
// component classes (Python's get_visual_style).
func (w *Widget) getVisualStyle(partial bool, componentClasses ...string) Style {
	key := widgetVisualStyleKey{
		pseudoKey:        w.pseudoClassesCacheKey(),
		componentClasses: strings.Join(componentClasses, "\x00"),
		partial:          partial,
	}
	w.cacheMu.Lock()
	cached, ok := w.visualStyleCache[key]
	w.cacheMu.Unlock()
	if ok {
		return cached
	}
	background := txcolor.NewColorAlpha(0, 0, 0, 0)
	color := txcolor.NewColorAlpha(255, 255, 255, 0)
	style := rich.NullStyle()
	opacity := 1.0

	process := func(styles *txcss.RenderStyles) {
		if styles == nil {
			return
		}
		opacity *= styles.Opacity()
		var textBackground txcolor.Color
		if styles.HasRule("background") {
			tinted := styles.Background().Tint(styles.BackgroundTint())
			textBackground = background.Add(tinted)
			if partial {
				background = background.Blend(tinted, 1-tinted.A).MultiplyAlpha(opacity)
			} else {
				background = background.Add(tinted.MultiplyAlpha(opacity))
			}
		} else {
			textBackground = background
		}
		if styles.HasRule("color") {
			color = styles.Color().MultiplyAlpha(styles.TextOpacity())
		}
		textStyle := styles.TextStyle()
		style = style.Add(&textStyle)
		if styles.HasRule("auto_color") && styles.AutoColor() {
			color = textBackground.GetContrastText(color.A)
		}
	}

	var lastNode *DOMNode
	if partial {
		lastNode = &w.DOMNode
		process(w.Styles())
	} else {
		ancestors := w.AncestorsWithSelf()
		for index := len(ancestors) - 1; index >= 0; index-- {
			dn := domNodeOf(ancestors[index])
			if dn == nil {
				continue
			}
			process(dn.Styles())
			lastNode = dn
		}
	}
	if lastNode != nil {
		for _, name := range componentClasses {
			componentStyles, err := lastNode.GetComponentStyles(name)
			if err != nil {
				continue
			}
			process(componentStyles)
		}
	}

	visual := Style{
		Background: &background,
		Foreground: &color,
		Bold:       style.Bold,
		Dim:        style.Dim,
		Italic:     style.Italic,
		Underline:  style.Underline,
		Strike:     style.Strike,
	}
	w.cacheMu.Lock()
	w.visualStyleCache[key] = visual
	w.cacheMu.Unlock()
	return visual
}

// GetVisualStyle returns the visual style for the widget, including any
// component styles (Python's get_visual_style).
func (w *Widget) GetVisualStyle(componentClasses ...string) Style {
	return w.getVisualStyle(false, componentClasses...)
}

// GetVisualStylePartial returns the partial visual style for the widget
// (Python's get_visual_style(..., partial=True)).
func (w *Widget) GetVisualStylePartial(componentClasses ...string) Style {
	return w.getVisualStyle(true, componentClasses...)
}

// GetStyle returns a visual style for a style string, resolving component
// classes prefixed with "." against this widget and its ancestors (Python's
// _get_style). It implements the get_style callback used by Content.
func (w *Widget) GetStyle(style StyleOrString) Style {
	switch typed := style.(type) {
	case Style:
		return typed
	case *Style:
		if typed != nil {
			return *typed
		}
		return NullStyle
	case nil:
		return NullStyle
	}
	text, ok := style.(string)
	if !ok {
		return NullStyle
	}
	if strings.HasPrefix(text, ".") {
		styleName := text[1:]
		completed := false
		for _, node := range w.AncestorsWithSelf() {
			wd := widgetOf(node)
			if wd == nil {
				break
			}
			if _, err := wd.GetComponentStyles(styleName); err != nil {
				continue
			}
			completed = true
			return wd.getVisualStyle(true, styleName)
		}
		if !completed {
			panic(NewDOMKeyError(fmt.Sprintf(
				"No matching component class found for %s", txpycompat.StrRepr(text),
			)))
		}
		return NullStyle
	}
	parsed, err := ParseStyle(text)
	if err != nil {
		return NullStyle
	}
	return parsed
}

// RenderStr converts a string into a Content instance (Python's render_str).
// Existing Content instances are returned unaltered.
func (w *Widget) RenderStr(textContent any) *Content {
	if content, ok := textContent.(*Content); ok {
		return content
	}
	if content, ok := textContent.(Content); ok {
		return &content
	}
	if _, ok := textContent.(*rich.Text); ok {
		content, err := ContentFromRichText(textContent)
		if err != nil {
			panic(err)
		}
		return content
	}
	content, err := ContentFromMarkup(textContent)
	if err != nil {
		panic(err)
	}
	return content
}

// widgetColorFromRich converts a rich Color to a textual Color (Python's
// Color.from_rich_color).
func widgetColorFromRich(richColor *rich.Color) txcolor.Color {
	if richColor == nil {
		return txcolor.Transparent
	}
	r, g, b := 0, 0, 0
	if richColor.HasTriplet {
		r = int(richColor.Triplet.Red)
		g = int(richColor.Triplet.Green)
		b = int(richColor.Triplet.Blue)
	}
	switch richColor.Type {
	case rich.ColorTypeDefault:
		return txcolor.Color{R: r, G: g, B: b, ANSI: txcolor.ANSIIndex{Set: true, Index: -1}}
	case rich.ColorTypeStandard:
		return txcolor.Color{R: r, G: g, B: b, ANSI: txcolor.ANSIIndex{Set: true, Index: richColor.Number}}
	}
	triplet := richColor.GetTruecolor(nil, true)
	return txcolor.NewColor(int(triplet.Red), int(triplet.Green), int(triplet.Blue))
}

// ---------------------------------------------------------------------------
// Arrangement
// ---------------------------------------------------------------------------

// Arrange arranges child widgets (Python's arrange).
func (w *Widget) Arrange(size txgeom.Size, optimal bool) DockArrangeResult {
	if w.nodes == nil {
		return DockArrangeResult{}
	}
	key := widgetArrangeKey{size: size, updates: w.nodes.Updates(), optimal: optimal}
	if cached, ok := w.arrangementCache.Get(key); ok {
		return cached
	}
	viewport := w.widgetScreenSize()
	result, err := Arrange(w.outerSelf(), w.Children(), size, viewport, optimal)
	if err != nil {
		result = DockArrangeResult{}
	}
	w.arrangementCache.Set(key, result)
	return result
}

// ClearArrangementCache clears the arrangement cache, forcing a new arrange
// operation (Python's _clear_arrangement_cache).
func (w *Widget) ClearArrangementCache() {
	if w.arrangementCache != nil {
		w.arrangementCache.Clear()
	}
	// Screen keeps its own arrangement cache (with a specialized key), which
	// must be cleared too when the screen is invalidated as an ancestor.
	if owner := w.Owner(); owner != nil {
		if clearer, ok := owner.(interface{ clearScreenArrangeCache() }); ok {
			clearer.clearScreenArrangeCache()
		}
	}
}

// VirtualDOM returns the widgets that are not part of the DOM (scrollbars and
// the scrollbar corner; Python's _get_virtual_dom).
func (w *Widget) VirtualDOM() []any {
	virtual := make([]any, 0, 3)
	if w.horizontalScrollbar != nil {
		virtual = append(virtual, w.horizontalScrollbar)
	}
	if w.verticalScrollbar != nil {
		virtual = append(virtual, w.verticalScrollbar)
	}
	if w.scrollbarCorner != nil {
		virtual = append(virtual, w.scrollbarCorner)
	}
	return virtual
}

// FindMountPoint attempts to locate the point where the caller wants to mount
// something (Python's _find_mount_point). spot may be an int, a string query,
// or a widget. It returns the parent widget and the index in its child list.
func (w *Widget) FindMountPoint(spot any) (any, int, error) {
	// A numeric location means at that point in our child list.
	if index, ok := spot.(int); ok {
		return w.outerSelf(), index, nil
	}
	// A string is a query for exactly one widget.
	if selector, ok := spot.(string); ok {
		found, err := w.QueryExactlyOne(selector, widgetStructType)
		if err != nil {
			return nil, 0, err
		}
		spot = found
	}
	// The spot must have a parent.
	spotNode := domNodeOf(spot)
	if spotNode == nil {
		return nil, 0, NewMountError(fmt.Sprintf(
			"Unable to find relative location of %s because it has no parent", widgetRepr(spot),
		))
	}
	parentDOM := spotNode.ParentDOMNode()
	if parentDOM == nil {
		return nil, 0, NewMountError(fmt.Sprintf(
			"Unable to find relative location of %s because it has no parent", widgetRepr(spot),
		))
	}
	parent := domOuterOf(parentDOM)
	if parentDOM.nodes == nil {
		return nil, 0, NewMountError(fmt.Sprintf("%s is not a child of %s", widgetRepr(spot), widgetRepr(w.outerSelf())))
	}
	index := parentDOM.nodes.Index(spot)
	if index < 0 {
		return nil, 0, NewMountError(fmt.Sprintf("%s is not a child of %s", widgetRepr(spot), widgetRepr(w.outerSelf())))
	}
	return parent, index, nil
}

// ---------------------------------------------------------------------------
// Mounting
// ---------------------------------------------------------------------------

// AwaitMount is an optional awaitable returned by Mount and MountAll (Python's
// AwaitMount).
type AwaitMount struct {
	// Parent is the widget the children are mounted to.
	Parent *Widget
	// Widgets are the widgets being mounted.
	Widgets []any
	// Caller records the caller file and line (Python's _caller).
	Caller string
}

// NewAwaitMount creates an AwaitMount for parent and widgets.
func NewAwaitMount(parent *Widget, widgets []any) *AwaitMount {
	return &AwaitMount{
		Parent:  parent,
		Widgets: append([]any(nil), widgets...),
		Caller:  GetCallerFileAndLine(),
	}
}

// Await waits for the widgets to be mounted, then refreshes the parent
// (Python's AwaitMount.__await__). Widgets that are not running are skipped so
// awaiting outside a running app cannot block forever.
func (a *AwaitMount) Await() error {
	if a == nil || len(a.Widgets) == 0 {
		return nil
	}
	for _, widget := range a.Widgets {
		dn := domNodeOf(widget)
		if dn == nil {
			continue
		}
		if dn.IsMounted() || !dn.IsRunning() {
			continue
		}
		select {
		case <-dn.MountedEvent():
		case <-dn.Done():
		}
	}
	if a.Parent != nil {
		a.Parent.Refresh(WithDOMRefreshLayout(true))
		if app := appOf(a.Parent.App()); app != nil {
			if screen := screenOf(a.Parent.Screen()); screen != nil {
				app.UpdateMouseOver(screen)
			}
		}
	}
	return nil
}

// Call awaits the mount (Python's AwaitMount.__call__).
func (a *AwaitMount) Call() error { return a.Await() }

// MountOptions holds the keyword arguments of Widget.Mount.
type MountOptions struct {
	// Before is a location to mount before (int, string query or widget).
	Before any
	// After is a location to mount after (int, string query or widget).
	After any
}

// MountOption configures Mount, MountAll and MountCompose.
type MountOption func(*MountOptions)

// WithMountBefore mounts the new widgets before the given location.
func WithMountBefore(spot any) MountOption {
	return func(options *MountOptions) { options.Before = spot }
}

// WithMountAfter mounts the new widgets after the given location.
func WithMountAfter(spot any) MountOption {
	return func(options *MountOptions) { options.After = spot }
}

// WidgetRegistrar is implemented by apps that can register widgets
// (Python's App._register).
type WidgetRegistrar interface {
	Register(parent any, widgets []any, before *int, after *int) ([]any, error)
}

// WidgetRegisterHook, when non-nil, is used to register widgets with the app
// when the app does not implement WidgetRegistrar.
var WidgetRegisterHook func(app any, parent any, widgets []any, before *int, after *int) ([]any, error)

// widgetAnySlice converts a reflected slice to []any.
func widgetAnySlice(value reflect.Value) ([]any, bool) {
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	if !value.IsValid() || (value.Kind() != reflect.Slice && value.Kind() != reflect.Array) {
		return nil, false
	}
	items := make([]any, 0, value.Len())
	for index := 0; index < value.Len(); index++ {
		item := value.Index(index)
		if !item.IsValid() || !item.CanInterface() {
			return nil, false
		}
		items = append(items, item.Interface())
	}
	return items, true
}

// widgetLocalRegister is a fallback implementation of App._register used when
// no app registrar is available (for example in tests without an App).
func widgetLocalRegister(app any, parent any, widgets []any, before *int, after *int) ([]any, error) {
	if len(widgets) == 0 {
		return []any{}, nil
	}
	parentDOM := domNodeOf(parent)
	if parentDOM == nil {
		return nil, NewMountError(fmt.Sprintf("Can't register %s; expected a DOM node", widgetRepr(parent)))
	}
	list := widgets
	if before != nil || after != nil {
		list = make([]any, len(widgets))
		for index := range widgets {
			list[index] = widgets[len(widgets)-1-index]
		}
	}
	var registerOne func(widget any) error
	registerOne = func(widget any) error {
		wd := widgetOf(widget)
		if wd == nil {
			return NewWidgetError(fmt.Sprintf("Can't register %s; expected a Widget instance", widgetRepr(widget)))
		}
		wd.SetClosing(false)
		wd.SetClosed(false)
		wd.SetPruning(false)
		if parentDOM.nodes == nil || parentDOM.nodes.Index(widget) < 0 {
			index := 0
			if parentDOM.nodes != nil {
				index = parentDOM.nodes.Len()
			}
			if before != nil {
				index = *before
			} else if after != nil && *after != -1 {
				index = *after + 1
			}
			if parentDOM.nodes != nil {
				if err := parentDOM.nodes.Insert(index, widget); err != nil {
					return err
				}
			}
			wd.DOMNode.MessagePump.Attach(&parentDOM.MessagePump)
			if app != nil {
				wd.callPostRegister(app)
			}
		}
		for _, child := range wd.Children() {
			if err := registerOne(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, widget := range list {
		if err := registerOne(widget); err != nil {
			return nil, err
		}
	}
	return append([]any(nil), widgets...), nil
}

// registerWidgets registers widgets with the app (Python's App._register).
func (w *Widget) registerWidgets(parent any, widgets []any, before *int, after *int) ([]any, error) {
	app := w.App()
	if app != nil {
		if registrar, ok := app.(WidgetRegistrar); ok {
			return registrar.Register(parent, widgets, before, after)
		}
		if WidgetRegisterHook != nil {
			return WidgetRegisterHook(app, parent, widgets, before, after)
		}
		if a := appOf(app); a != nil {
			return a.RegisterWidgets(parent, widgets, before, after)
		}
	}
	return widgetLocalRegister(app, parent, widgets, before, after)
}

// Mount mounts widgets below this widget, making it a container (Python's
// mount).
func (w *Widget) Mount(widgets []any, options ...MountOption) (*AwaitMount, error) {
	config := MountOptions{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if w.IsClosing() || w.IsPruning() {
		return NewAwaitMount(w, nil), nil
	}
	if !w.IsAttached() {
		return nil, NewMountError(fmt.Sprintf("Can't mount widget(s) before %s is mounted", widgetRepr(w)))
	}
	// Check for duplicate IDs in the incoming widgets.
	counts := map[string]int{}
	order := make([]string, 0, len(widgets))
	for _, widget := range widgets {
		wd := widgetOf(widget)
		if wd == nil || !wd.HasID() {
			continue
		}
		id := wd.ID()
		if counts[id] == 0 {
			order = append(order, id)
		}
		counts[id]++
	}
	for _, id := range order {
		if count := counts[id]; count > 1 {
			return nil, NewMountError(fmt.Sprintf(
				"Tried to insert %d widgets with the same ID %s. Widget IDs must be unique.",
				count, txpycompat.StrRepr(id),
			))
		}
	}
	// Saying you want to mount before *and* after something is an error.
	if config.Before != nil && config.After != nil {
		return nil, NewMountError("Only one of `before` or `after` can be handled -- not both")
	}
	var insertBefore, insertAfter *int
	var parent any = w.outerSelf()
	if config.Before != nil {
		foundParent, index, err := w.FindMountPoint(config.Before)
		if err != nil {
			return nil, err
		}
		parent = foundParent
		insertBefore = &index
	} else if config.After != nil {
		foundParent, index, err := w.FindMountPoint(config.After)
		if err != nil {
			return nil, err
		}
		parent = foundParent
		insertAfter = &index
	}
	mounted, err := w.registerWidgets(parent, widgets, insertBefore, insertAfter)
	if err != nil {
		return nil, err
	}
	children := w.DisplayedChildren()
	hasPosition := config.Before != nil || config.After != nil
	w.MessagePump.CallLater(func() {
		for _, child := range children {
			dn := domNodeOf(child)
			if dn == nil {
				continue
			}
			if hasPosition {
				if dn.HasOrderStyle() || dn.HasOddOrEvenStyle() {
					dn.UpdateNodeStyles()
				}
			} else if dn.HasOrderStyle() {
				dn.UpdateNodeStyles()
			}
		}
	})
	awaitMount := NewAwaitMount(w, mounted)
	w.MessagePump.CallNext(func() { _ = awaitMount.Await() })
	return awaitMount, nil
}

// MountAll mounts widgets from a slice (Python's mount_all).
func (w *Widget) MountAll(widgets []any, options ...MountOption) (*AwaitMount, error) {
	appValue := w.App()
	if app := appOf(appValue); app != nil {
		if app.IsExit() {
			return NewAwaitMount(w, nil), nil
		}
	} else if provider, ok := appValue.(interface{ IsExit() bool }); ok && provider.IsExit() {
		return NewAwaitMount(w, nil), nil
	}
	return w.Mount(widgets, options...)
}

// MountCompose mounts widgets from the result of a compose method (Python's
// mount_compose).
func (w *Widget) MountCompose(composeResult []any, options ...MountOption) (*AwaitMount, error) {
	nodes, err := ComposeWidgets(w.outerSelf(), composeResult)
	if err != nil {
		return nil, err
	}
	return w.MountAll(nodes, options...)
}

// MoveChild moves a child widget within this widget's list of children
// (Python's move_child). Exactly one of before or after must be provided.
func (w *Widget) MoveChild(child any, before any, after any) error {
	if before == nil && after == nil {
		return NewWidgetError("One of `before` or `after` is required.")
	}
	if before != nil && after != nil {
		return NewWidgetError("Only one of `before` or `after` can be handled.")
	}
	if w.nodes == nil {
		return NewWidgetError(fmt.Sprintf("%s is not a child of %s", widgetRepr(child), widgetRepr(w.outerSelf())))
	}
	toWidget := func(ref any, called string) (any, error) {
		if index, ok := ref.(int); ok {
			length := w.nodes.Len()
			original := index
			if index < 0 {
				index += length
			}
			if index < 0 || index >= length {
				return nil, NewWidgetError(fmt.Sprintf(
					"An index of %d for the child to %s is out of bounds", original, called,
				))
			}
			return w.nodes.At(index), nil
		}
		if w.nodes.Index(ref) < 0 {
			return nil, NewWidgetError(fmt.Sprintf(
				"%s is not a child of %s", widgetRepr(ref), widgetRepr(w.outerSelf()),
			))
		}
		return ref, nil
	}
	resolvedChild, err := toWidget(child, "move")
	if err != nil {
		return err
	}
	targetRef := before
	if targetRef == nil {
		targetRef = after
	}
	target, err := toWidget(targetRef, "move towards")
	if err != nil {
		return err
	}
	if widgetSame(resolvedChild, target) {
		return nil
	}
	w.nodes.Remove(resolvedChild)
	if before != nil {
		index := w.nodes.Index(target)
		if index < 0 {
			index = 0
		}
		if err := w.nodes.Insert(index, resolvedChild); err != nil {
			return err
		}
	} else {
		index := w.nodes.Index(target)
		if err := w.nodes.Insert(index+1, resolvedChild); err != nil {
			return err
		}
	}
	w.Refresh(WithDOMRefreshLayout(true))
	return nil
}

// Compose creates child widgets (Python's Widget.compose). The base
// implementation returns no widgets; override it in a widget type to compose
// children.
func (w *Widget) Compose() ComposeResult { return nil }

// CheckRecompose checks if a recompose is required (Python's _check_recompose).
func (w *Widget) CheckRecompose() {
	if w.takeRecomposeRequired() {
		if err := w.Recompose(); err != nil {
			w.handleException(err)
		}
	}
}

// Recompose removes children and calls Compose again to remount them (Python's
// recompose).
func (w *Widget) Recompose() error {
	if !w.IsAttached() || w.IsPruning() {
		return nil
	}
	query, err := w.QueryChildren("*")
	if err != nil {
		return err
	}
	query, err = query.Exclude(".-textual-system")
	if err != nil {
		return err
	}
	if err := query.Remove(); err != nil {
		return err
	}
	if w.IsAttached() {
		nodes, err := ComposeWidgets(w.outerSelf())
		if err != nil {
			return err
		}
		_, err = w.MountAll(nodes)
		return err
	}
	return nil
}

// PostRegister adds this widget's default CSS to the app stylesheet when the
// widget is registered (Python's _post_register).
func (w *Widget) PostRegister(app any) {
	if app == nil {
		app = w.App()
	}
	if app == nil {
		return
	}
	if sheet := widgetAppStylesheet(app); sheet != nil {
		for _, rule := range w.GetDefaultCSS() {
			sheet.AddSource(
				rule.CSS,
				WithSourceReadFrom(rule.Location),
				WithSourceIsDefaultCSS(true),
				WithSourceTieBreaker(rule.Specificity),
				WithSourceScope(rule.Scope),
			)
		}
	}
	debugMode := Debug
	if a := appOf(app); a != nil {
		debugMode = a.Debug()
	}
	if debugMode {
		if a := appOf(app); a != nil {
			a.CallNext(func() { w.PreflightChecks() })
		}
	}
}

// handleException reports an error to the app, or panics in debug mode when
// there is no app.
func (w *Widget) handleException(err error) {
	if err == nil {
		return
	}
	if app := w.App(); app != nil {
		app.HandleException(err)
		return
	}
	if Debug {
		panic(err)
	}
}

// ---------------------------------------------------------------------------
// Layout, box model and content dimensions
// ---------------------------------------------------------------------------

// Layout returns the layout object if set in styles, or the default vertical
// layout (Python's layout).
func (w *Widget) Layout() Layout {
	if styles := w.Styles(); styles != nil {
		if layout := styles.Layout(); layout != nil {
			if typed, ok := layout.(Layout); ok {
				return typed
			}
		}
	}
	if w.defaultLayout == nil {
		w.defaultLayout = NewVerticalLayout()
	}
	return w.defaultLayout
}

// IsContainer reports whether this widget is a container (contains other
// widgets; Python's is_container).
func (w *Widget) IsContainer() bool {
	if styles := w.Styles(); styles != nil && styles.Layout() != nil {
		return true
	}
	return w.nodes != nil && w.nodes.Len() > 0
}

func (w *Widget) callIsContainer() bool {
	if hook, ok := w.widgetHookOuter().(interface{ IsContainer() bool }); ok {
		return hook.IsContainer()
	}
	return w.IsContainer()
}

// IsScrollable reports whether this widget can be scrolled (Python's
// is_scrollable).
func (w *Widget) IsScrollable() bool {
	if styles := w.Styles(); styles != nil && styles.Layout() != nil {
		return true
	}
	return w.nodes != nil && w.nodes.Len() > 0
}

func (w *Widget) callIsScrollable() bool {
	if hook, ok := w.widgetHookOuter().(interface{ IsScrollable() bool }); ok {
		return hook.IsScrollable()
	}
	return w.IsScrollable()
}

// ratKey converts an optional rational to a comparable cache key component.
func ratKey(value *big.Rat) string {
	if value == nil {
		return ""
	}
	return value.RatString()
}

// GetBoxModel processes the box model for this widget (Python's
// _get_box_model). It implements BoxModelProvider.
func (w *Widget) GetBoxModel(container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, greedy bool) (txrender.BoxModel, error) {
	return w.getBoxModel(container, viewport, widthFraction, heightFraction, false, greedy), nil
}

// GetBoxModelConstrain processes the box model with the constrain_width option
// (Python's _get_box_model with constrain_width).
func (w *Widget) GetBoxModelConstrain(container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) (txrender.BoxModel, error) {
	return w.getBoxModel(container, viewport, widthFraction, heightFraction, constrainWidth, greedy), nil
}

// getBoxModel implements the cached box model calculation.
func (w *Widget) getBoxModel(container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) txrender.BoxModel {
	styles := w.Styles()
	key := widgetBoxModelKey{
		container:      container,
		viewport:       viewport,
		widthFraction:  ratKey(widthFraction),
		heightFraction: ratKey(heightFraction),
		constrainWidth: constrainWidth,
		greedy:         greedy,
		layoutUpdates:  w.layoutUpdateCount(),
		stylesCacheKey: styles.CacheKey(),
	}
	if cached, ok := w.boxModelCache.Get(key); ok {
		return cached
	}
	model, err := layoutDefaultBoxModel(w.outerSelf(), container, viewport, widthFraction, heightFraction, constrainWidth, greedy)
	if err != nil {
		model = txrender.NewBoxModel(txcss.ResolveRatFromInt(0), txcss.ResolveRatFromInt(0), styles.Margin())
	}
	w.boxModelCache.Set(key, model)
	return model
}

// ResolveExtrema resolves minimum and maximum values for width and height
// (Python's _resolve_extrema).
func (w *Widget) ResolveExtrema(container txgeom.Size, viewport txgeom.Size, widthFraction, heightFraction *big.Rat) txrender.Extrema {
	extrema, err := layoutResolveExtrema(w.Styles(), container, viewport, widthFraction, heightFraction)
	if err != nil {
		return txrender.Extrema{}
	}
	w.Extrema = extrema
	return extrema
}

// GetContentWidth returns the optimal width of the content (Python's
// get_content_width).
func (w *Widget) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	if w.callIsContainer() {
		width, err := w.Layout().GetContentWidth(w.outerSelf(), container, viewport)
		if err != nil {
			return 0
		}
		return width
	}
	cacheKey := container.Width
	w.cacheMu.Lock()
	if w.contentWidthCache.valid && w.contentWidthCache.key == cacheKey {
		width := w.contentWidthCache.value
		w.cacheMu.Unlock()
		return width
	}
	w.cacheMu.Unlock()
	visual := w.RenderVisual()
	width := visual.GetOptimalWidth(w.Styles().GetRenderRules(), container.Width)
	if w.Expand() {
		width = widgetMaxInt(container.Width, width)
	}
	if w.Shrink() {
		width = widgetMinInt(width, container.Width)
	}
	w.cacheMu.Lock()
	w.contentWidthCache = widgetContentSizeCache{valid: true, key: cacheKey, value: width}
	w.cacheMu.Unlock()
	return width
}

func (w *Widget) callGetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	if hook, ok := w.widgetHookOuter().(interface {
		GetContentWidth(txgeom.Size, txgeom.Size) int
	}); ok {
		return hook.GetContentWidth(container, viewport)
	}
	return w.GetContentWidth(container, viewport)
}

// GetContentHeight returns the height of the content at the given width
// (Python's get_content_height).
func (w *Widget) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	if width == 0 {
		return 0
	}
	if w.callIsContainer() {
		height, err := w.Layout().GetContentHeight(w.outerSelf(), container, viewport, width)
		if err != nil {
			return 0
		}
		return height
	}
	cacheKey := width
	w.cacheMu.Lock()
	if w.contentHeightCache.valid && w.contentHeightCache.key == cacheKey {
		height := w.contentHeightCache.value
		w.cacheMu.Unlock()
		return height
	}
	w.cacheMu.Unlock()
	visual := w.RenderVisual()
	height := visual.GetHeight(w.Styles().GetRenderRules(), width)
	w.cacheMu.Lock()
	w.contentHeightCache = widgetContentSizeCache{valid: true, key: cacheKey, value: height}
	w.cacheMu.Unlock()
	return height
}

func (w *Widget) callGetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	if hook, ok := w.widgetHookOuter().(interface {
		GetContentHeight(txgeom.Size, txgeom.Size, int) int
	}); ok {
		return hook.GetContentHeight(container, viewport, width)
	}
	return w.GetContentHeight(container, viewport, width)
}

func widgetMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func widgetMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// HasRelativeChildrenWidth reports whether any children (or progeny) have a
// relative width (Python's _has_relative_children_width).
func (w *Widget) HasRelativeChildrenWidth() bool {
	if !w.callIsContainer() {
		return false
	}
	for _, child := range w.Children() {
		childWidget := widgetOf(child)
		dn := domNodeOf(child)
		if childWidget == nil || dn == nil {
			continue
		}
		styles := dn.Styles()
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
		if styles.IsRelativeWidth() || (width.IsAuto() && childWidget.callHasRelativeChildrenWidth()) {
			return true
		}
	}
	return false
}

func (w *Widget) callHasRelativeChildrenWidth() bool {
	if hook, ok := w.widgetHookOuter().(interface{ HasRelativeChildrenWidth() bool }); ok {
		return hook.HasRelativeChildrenWidth()
	}
	return w.HasRelativeChildrenWidth()
}

// HasRelativeChildrenHeight reports whether any children (or progeny) have a
// relative height (Python's _has_relative_children_height).
func (w *Widget) HasRelativeChildrenHeight() bool {
	if !w.callIsContainer() {
		return false
	}
	for _, child := range w.Children() {
		childWidget := widgetOf(child)
		dn := domNodeOf(child)
		if childWidget == nil || dn == nil {
			continue
		}
		styles := dn.Styles()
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
		if styles.IsRelativeHeight() || (height.IsAuto() && childWidget.callHasRelativeChildrenHeight()) {
			return true
		}
	}
	return false
}

func (w *Widget) callHasRelativeChildrenHeight() bool {
	if hook, ok := w.widgetHookOuter().(interface{ HasRelativeChildrenHeight() bool }); ok {
		return hook.HasRelativeChildrenHeight()
	}
	return w.HasRelativeChildrenHeight()
}

// ---------------------------------------------------------------------------
// Scrollbars and scroll limits
// ---------------------------------------------------------------------------

// MaxScrollX is the maximum value of scroll_x (Python's max_scroll_x).
func (w *Widget) MaxScrollX() int {
	return widgetMaxInt(0, w.VirtualSize().Width-(w.containerSize.Width-w.ScrollbarSizeVertical()))
}

// MaxScrollY is the maximum value of scroll_y (Python's max_scroll_y).
func (w *Widget) MaxScrollY() int {
	return widgetMaxInt(0, w.VirtualSize().Height-(w.containerSize.Height-w.ScrollbarSizeHorizontal()))
}

// IsVerticalScrollEnd reports whether the vertical scroll position is at the
// maximum (Python's is_vertical_scroll_end).
func (w *Widget) IsVerticalScrollEnd() bool {
	return w.ScrollOffset().Y == w.MaxScrollY() || w.Size().IsZero()
}

// IsHorizontalScrollEnd reports whether the horizontal scroll position is at
// the maximum (Python's is_horizontal_scroll_end).
func (w *Widget) IsHorizontalScrollEnd() bool {
	return w.ScrollOffset().X == w.MaxScrollX() || w.Size().IsZero()
}

// widgetScrollbarGrabbed reports whether a scrollbar is being dragged.
func widgetScrollbarGrabbed(scrollbar any) bool {
	if scrollbar == nil {
		return false
	}
	if sb, ok := scrollbar.(*ScrollBar); ok {
		return sb != nil && sb.IsGrabbed()
	}
	if grabbed, ok := scrollbar.(interface{ IsGrabbed() bool }); ok {
		return grabbed.IsGrabbed()
	}
	return false
}

// IsVerticalScrollbarGrabbed reports whether the user is dragging the vertical
// scrollbar (Python's is_vertical_scrollbar_grabbed).
func (w *Widget) IsVerticalScrollbarGrabbed() bool {
	return widgetScrollbarGrabbed(w.verticalScrollbar)
}

// IsHorizontalScrollbarGrabbed reports whether the user is dragging the
// horizontal scrollbar (Python's is_horizontal_scrollbar_grabbed).
func (w *Widget) IsHorizontalScrollbarGrabbed() bool {
	return widgetScrollbarGrabbed(w.horizontalScrollbar)
}

// startWidget starts a chrome widget (scrollbar) under this widget (Python's
// App._start_widget).
func (w *Widget) startWidget(widget any) {
	if app := appOf(w.App()); app != nil {
		app.StartWidget(w.outerSelf(), widget)
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.MessagePump.Attach(&w.MessagePump)
	}
}

// ScrollbarCorner returns the scrollbar corner, creating it if necessary
// (Python's scrollbar_corner).
func (w *Widget) ScrollbarCorner() any {
	if w.scrollbarCorner != nil {
		return w.scrollbarCorner
	}
	corner := NewScrollBarCorner()
	w.scrollbarCorner = corner
	w.startWidget(corner)
	return corner
}

// VerticalScrollbar returns the vertical scrollbar, creating it if necessary
// (Python's vertical_scrollbar).
func (w *Widget) VerticalScrollbar() any {
	if w.verticalScrollbar != nil {
		return w.verticalScrollbar
	}
	scrollbar := NewScrollBar(
		WithScrollBarVertical(true),
		WithScrollBarName("vertical"),
		WithScrollBarThickness(w.ScrollbarSizeVertical()),
	)
	w.verticalScrollbar = scrollbar
	scrollbar.SetDisplay(false)
	w.startWidget(scrollbar)
	return scrollbar
}

// HorizontalScrollbar returns the horizontal scrollbar, creating it if
// necessary (Python's horizontal_scrollbar).
func (w *Widget) HorizontalScrollbar() any {
	if w.horizontalScrollbar != nil {
		return w.horizontalScrollbar
	}
	scrollbar := NewScrollBar(
		WithScrollBarVertical(false),
		WithScrollBarName("horizontal"),
		WithScrollBarThickness(w.ScrollbarSizeHorizontal()),
	)
	w.horizontalScrollbar = scrollbar
	scrollbar.SetDisplay(false)
	w.startWidget(scrollbar)
	return scrollbar
}

// setScrollbarDisplay sets the display property of a scrollbar widget.
func widgetSetDisplay(widget any, display bool) {
	if widget == nil {
		return
	}
	if wd := widgetOf(widget); wd != nil {
		wd.SetDisplay(display)
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.SetDisplay(display)
	}
}

// widgetRefresh requests a refresh on a widget-like value.
func widgetRefresh(widget any) {
	if widget == nil {
		return
	}
	if wd := widgetOf(widget); wd != nil {
		wd.Refresh()
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.requestRefresh()
	}
}

// RefreshScrollbars refreshes scrollbar visibility (Python's
// _refresh_scrollbars).
func (w *Widget) RefreshScrollbars() {
	if !w.callIsScrollable() || w.containerSize.IsZero() {
		return
	}
	styles := w.Styles()
	overflowX := styles.OverflowX()
	overflowY := styles.OverflowY()
	width, height := w.containerSize.Width, w.containerSize.Height
	virtualSize := w.VirtualSize()

	showHorizontal := false
	switch overflowX {
	case txcsstypes.OverflowHidden:
		showHorizontal = false
	case txcsstypes.OverflowScroll:
		showHorizontal = true
	case txcsstypes.OverflowAuto:
		showHorizontal = virtualSize.Width > width
	}

	showVertical := false
	switch overflowY {
	case txcsstypes.OverflowHidden:
		showVertical = false
	case txcsstypes.OverflowScroll:
		showVertical = true
	case txcsstypes.OverflowAuto:
		showVertical = virtualSize.Height > height
	}

	originalHorizontal, originalVertical := showHorizontal, showVertical
	_, seen := w.scrollbarChanges[[2]bool{originalHorizontal, originalVertical}]
	if !(overflowX == txcsstypes.OverflowAuto && overflowY == txcsstypes.OverflowAuto && seen) {
		// When a single scrollbar is shown, the other dimension changes, so we
		// need to recalculate.
		if overflowX == txcsstypes.OverflowAuto && showVertical && !showHorizontal {
			showHorizontal = virtualSize.Width > (width - styles.ScrollbarSizeVertical())
		}
		if overflowY == txcsstypes.OverflowAuto && showHorizontal && !showVertical {
			showVertical = virtualSize.Height > (height - styles.ScrollbarSizeHorizontal())
		}
	}

	if w.ShowHorizontalScrollbar() != showHorizontal || w.ShowVerticalScrollbar() != showVertical {
		w.scrollbarChanges[[2]bool{originalHorizontal, originalVertical}] = struct{}{}
	} else {
		clear(w.scrollbarChanges)
	}

	_ = w.SetShowHorizontalScrollbar(showHorizontal)
	_ = w.SetShowVerticalScrollbar(showVertical)

	if w.horizontalScrollbar != nil || showHorizontal {
		widgetSetDisplay(w.HorizontalScrollbar(), showHorizontal)
	}
	if w.verticalScrollbar != nil || showVertical {
		widgetSetDisplay(w.VerticalScrollbar(), showVertical)
	}
}

// RefreshVerticalScrollbar refreshes the vertical scrollbar widget, if present.
func (w *Widget) RefreshVerticalScrollbar() {
	if w.verticalScrollbar != nil {
		widgetRefresh(w.verticalScrollbar)
	}
}

// RefreshHorizontalScrollbar refreshes the horizontal scrollbar widget, if
// present.
func (w *Widget) RefreshHorizontalScrollbar() {
	if w.horizontalScrollbar != nil {
		widgetRefresh(w.horizontalScrollbar)
	}
}

// ScrollbarsEnabled returns (vertical, horizontal) scrollbar visibility
// (Python's scrollbars_enabled).
func (w *Widget) ScrollbarsEnabled() (bool, bool) {
	if !w.callIsScrollable() {
		return false, false
	}
	return w.ShowVerticalScrollbar(), w.ShowHorizontalScrollbar()
}

// ScrollbarsSpace returns the number of cells occupied by scrollbars for width
// and height (Python's scrollbars_space).
func (w *Widget) ScrollbarsSpace() (int, int) {
	return w.ScrollbarSizeVertical(), w.ScrollbarSizeHorizontal()
}

// ScrollbarSizeVertical returns the width used by the vertical scrollbar
// (Python's scrollbar_size_vertical).
func (w *Widget) ScrollbarSizeVertical() int {
	styles := w.Styles()
	if styles.ScrollbarGutter() == txcsstypes.ScrollbarGutterStable && styles.OverflowY() == txcsstypes.OverflowAuto {
		return styles.ScrollbarSizeVertical()
	}
	if w.ShowVerticalScrollbar() {
		return styles.ScrollbarSizeVertical()
	}
	return 0
}

// ScrollbarSizeHorizontal returns the height used by the horizontal scrollbar
// (Python's scrollbar_size_horizontal).
func (w *Widget) ScrollbarSizeHorizontal() int {
	styles := w.Styles()
	if w.ShowHorizontalScrollbar() {
		return styles.ScrollbarSizeHorizontal()
	}
	return 0
}

// ScrollbarGutter returns the spacing required to fit scrollbars (Python's
// scrollbar_gutter).
func (w *Widget) ScrollbarGutter() txgeom.Spacing {
	return txgeom.Spacing{Top: 0, Right: w.ScrollbarSizeVertical(), Bottom: w.ScrollbarSizeHorizontal(), Left: 0}
}

// ScrollbarGutterSpacing is an alias of ScrollbarGutter used by the layout
// reflection helpers.
func (w *Widget) ScrollbarGutterSpacing() txgeom.Spacing { return w.ScrollbarGutter() }

// Gutter returns the spacing for padding, border and scrollbars (Python's
// gutter).
func (w *Widget) Gutter() txgeom.Spacing {
	return w.Styles().Gutter().Add(w.ScrollbarGutter())
}

// Size returns the size of the content area (Python's size).
func (w *Widget) Size() txgeom.Size { return w.ContentRegion().Size() }

// ScrollableSize returns the size of the scrollable content (Python's
// scrollable_size).
func (w *Widget) ScrollableSize() txgeom.Size { return w.ScrollableContentRegion().Size() }

// OuterSize returns the size of the widget including padding and border
// (Python's outer_size).
func (w *Widget) OuterSize() txgeom.Size { return w.size }

// ContainerSize returns the size of the container (Python's container_size).
func (w *Widget) ContainerSize() txgeom.Size { return w.containerSize }

// ContentRegion returns the absolute region containing the content minus
// padding and border (Python's content_region).
func (w *Widget) ContentRegion() txgeom.Region {
	return w.Region().Shrink(w.Styles().Gutter())
}

// ScrollableContentRegion returns the absolute region containing the
// scrollable content minus padding, border and scrollbars (Python's
// scrollable_content_region).
func (w *Widget) ScrollableContentRegion() txgeom.Region {
	return w.Region().Shrink(w.Styles().Gutter()).Shrink(w.ScrollbarGutter())
}

// ContentOffset returns the offset from the widget origin where content begins
// (Python's content_offset).
func (w *Widget) ContentOffset() txgeom.Offset {
	x, y := w.Gutter().TopLeft()
	return txgeom.Offset{X: x, Y: y}
}

// ContentSize returns the size of the content area (Python's content_size).
func (w *Widget) ContentSize() txgeom.Size {
	return w.Region().Shrink(w.Styles().Gutter()).Size()
}

// ---------------------------------------------------------------------------
// Regions and misc properties
// ---------------------------------------------------------------------------

// SelectionOrder returns a (y, x) key used to sort widgets in selection order
// (Python's _selection_order).
func (w *Widget) SelectionOrder() [2]int {
	region, _, _, found := w.widgetScreenFindWidget()
	if !found {
		return [2]int{0, 0}
	}
	return [2]int{region.Y, region.X}
}

// Region returns the region occupied by this widget relative to the screen
// (Python's region).
func (w *Widget) Region() txgeom.Region {
	region, _, _, found := w.widgetScreenFindWidget()
	if !found {
		return txgeom.NullRegion
	}
	return region
}

// DockGutter returns the space allocated to docks in the parent (Python's
// dock_gutter).
func (w *Widget) DockGutter() txgeom.Spacing {
	_, _, dockGutter, found := w.widgetScreenFindWidget()
	if !found {
		return txgeom.NullSpacing
	}
	return dockGutter
}

// ContainerViewport returns the viewport region of the container (Python's
// container_viewport).
func (w *Widget) ContainerViewport() txgeom.Region {
	parent := w.ParentNode()
	if parent == nil {
		return w.Size().Region()
	}
	if parentWidget := widgetOf(parent); parentWidget != nil {
		return parentWidget.Region()
	}
	return w.Size().Region()
}

// VirtualRegion returns the widget region relative to its container (Python's
// virtual_region).
func (w *Widget) VirtualRegion() txgeom.Region {
	_, virtualRegion, _, found := w.widgetScreenFindWidget()
	if !found {
		return txgeom.Region{}
	}
	return virtualRegion
}

// WindowRegion returns the region within the scrollable area that is currently
// visible (Python's window_region).
func (w *Widget) WindowRegion() txgeom.Region {
	return w.Region().AtOffset(w.ScrollOffset())
}

// VirtualRegionWithMargin returns the virtual region of the widget inclusive of
// its margin (Python's virtual_region_with_margin).
func (w *Widget) VirtualRegionWithMargin() txgeom.Region {
	return w.VirtualRegion().Grow(w.Styles().Margin())
}

// ContainerScrollOffset returns the scroll offset of the nearest scrollable
// ancestor (Python's container_scroll_offset).
func (w *Widget) ContainerScrollOffset() txgeom.Offset {
	for _, node := range w.Ancestors() {
		ancestor := widgetOf(node)
		if ancestor != nil && ancestor.callIsScrollable() {
			return ancestor.ScrollOffset()
		}
	}
	return txgeom.Offset{}
}

// SelfOrAncestorsDisabled reports whether this widget or any of its ancestors
// is disabled (Python's _self_or_ancestors_disabled).
func (w *Widget) SelfOrAncestorsDisabled() bool {
	node := any(w.outerSelf())
	for {
		wd := widgetOf(node)
		if wd == nil {
			return false
		}
		if wd.IsDOMRoot() {
			return false
		}
		if wd.Disabled() {
			return true
		}
		parent := wd.ParentNode()
		if parent == nil {
			return false
		}
		node = parent
	}
}

// Focusable reports whether this widget can currently be focused (Python's
// focusable).
func (w *Widget) Focusable() bool {
	return !w.Loading() &&
		w.callAllowFocus() &&
		w.Visible() &&
		!w.SelfOrAncestorsDisabled()
}

// FocusSortKey returns the key used to sort widgets into focus order (Python's
// _focus_sort_key).
func (w *Widget) FocusSortKey() (int, int) {
	region := w.VirtualRegion()
	margin := w.Styles().Margin()
	return region.Y - margin.Top, region.X - margin.Left
}

// ScrollOffset returns the current scroll offset (Python's scroll_offset).
func (w *Widget) ScrollOffset() txgeom.Offset {
	return txgeom.Offset{X: int(math.Round(w.ScrollX())), Y: int(math.Round(w.ScrollY()))}
}

// Console returns the app console (Python's _console).
func (w *Widget) Console() *rich.Console {
	if app := appOf(w.App()); app != nil {
		return app.Console()
	}
	if provider, ok := w.App().(interface{ Console() *rich.Console }); ok {
		return provider.Console()
	}
	return nil
}

// IsOnScreen reports whether the widget was displayed in the last screen
// update (Python's is_on_screen).
func (w *Widget) IsOnScreen() bool {
	_, _, _, found := w.widgetScreenFindWidget()
	return found
}

// IsScrolling reports whether this widget or an ancestor is currently
// scrolling (Python's is_scrolling).
func (w *Widget) IsScrolling() bool {
	currentTime := GetTime()
	for _, node := range w.Ancestors() {
		ancestor := widgetOf(node)
		if ancestor == nil {
			break
		}
		if ancestor.ScrollX() != ancestor.ScrollTargetX() || ancestor.ScrollY() != ancestor.ScrollTargetY() {
			return true
		}
		if currentTime-ancestor.lastScrollTime < 0.1 {
			return true
		}
	}
	return false
}

// Layer returns the name of this widget's layer (Python's layer).
func (w *Widget) Layer() string {
	if layer := w.Styles().Layer(); layer != "" {
		return layer
	}
	return "default"
}

// Layers returns the layer names from the parent (Python's layers).
func (w *Widget) Layers() []string {
	layers := []string{"default"}
	for _, node := range w.AncestorsWithSelf() {
		wd := widgetOf(node)
		if wd == nil {
			break
		}
		if wd.Styles().HasRule("layers") {
			layers = append([]string(nil), wd.Styles().Layers()...)
		}
	}
	return layers
}

// LinkStyle returns the Rich style of links (Python's link_style).
func (w *Widget) LinkStyle() rich.Style {
	styles := w.Styles()
	_, background := w.BackgroundColors()
	linkBackground := background.Add(styles.LinkBackground())
	var linkColor txcolor.Color
	if styles.AutoLinkColor() {
		linkColor = linkBackground.Add(linkBackground.GetContrastText(styles.LinkColor().A))
	} else {
		linkColor = linkBackground.Add(styles.LinkColor())
	}
	var fromColor rich.Style
	if styles.LinkBackground().A != 0 {
		fromColor = rich.StyleFromColor(richColorFromTextual(linkColor), richColorFromTextual(linkBackground))
	} else {
		fromColor = rich.StyleFromColor(richColorFromTextual(linkColor))
	}
	return styles.LinkStyle().Add(&fromColor)
}

// LinkStyleHover returns the Rich style of links under the mouse cursor
// (Python's link_style_hover).
func (w *Widget) LinkStyleHover() rich.Style {
	styles := w.Styles()
	_, background := w.BackgroundColors()
	hoverBackground := background.Add(styles.LinkBackgroundHover())
	var hoverColor txcolor.Color
	if styles.AutoLinkColorHover() {
		hoverColor = hoverBackground.Add(hoverBackground.GetContrastText(styles.LinkColorHover().A))
	} else {
		hoverColor = hoverBackground.Add(styles.LinkColorHover())
	}
	fromColor := rich.StyleFromColor(richColorFromTextual(hoverColor), richColorFromTextual(hoverBackground))
	return styles.LinkStyleHover().Add(&fromColor)
}

// SelectContainer returns the widget's container used when selecting text
// (Python's select_container).
func (w *Widget) SelectContainer() any {
	for _, node := range w.Ancestors() {
		ancestor := widgetOf(node)
		if ancestor != nil && ancestor.callIsScrollable() {
			return node
		}
	}
	return w.outerSelf()
}

// ---------------------------------------------------------------------------
// Hooks and integration points
// ---------------------------------------------------------------------------

// WidgetAnimatorHook, when set, provides the Animator for an app that does not
// expose one through an Animator() *Animator method (or the App.animator
// field).
var WidgetAnimatorHook func(app any) *Animator

// WidgetNotifyHook, when set, is called by Widget.Notify when the app does not
// implement a compatible Notify method.
var WidgetNotifyHook func(widget *Widget, message, title, severity string, timeout *float64, markup bool)

// WidgetSuppressClickHook, when set, is called by Widget.SuppressClick when the
// app does not expose a compatible suppression mechanism.
var WidgetSuppressClickHook func(app any)

// ---------------------------------------------------------------------------
// Border titles
// ---------------------------------------------------------------------------

// BorderTitle returns the title shown in the top border (Python's
// border_title private Content value).
func (w *Widget) BorderTitle() *Content { return w.borderTitle }

// BorderSubtitle returns the subtitle shown in the bottom border.
func (w *Widget) BorderSubtitle() *Content { return w.borderSubtitle }

// BorderTitleMarkup returns the border title as console markup, and whether a
// title is set (Python's border_title getter returns str | None).
func (w *Widget) BorderTitleMarkup() (string, bool) {
	if w.borderTitle == nil {
		return "", false
	}
	return w.borderTitle.Markup(), true
}

// BorderSubtitleMarkup returns the border subtitle as console markup, and
// whether a subtitle is set.
func (w *Widget) BorderSubtitleMarkup() (string, bool) {
	if w.borderSubtitle == nil {
		return "", false
	}
	return w.borderSubtitle.Markup(), true
}

// SetBorderTitle sets the title shown in the top border (Python's
// border_title setter). title may be a string, *rich.Text, Content, *Content or
// nil to clear the title.
func (w *Widget) SetBorderTitle(title any) *Widget {
	w.setBorderLabel(&w.borderTitle, title)
	return w
}

// SetBorderSubtitle sets the subtitle shown in the bottom border.
func (w *Widget) SetBorderSubtitle(subtitle any) *Widget {
	w.setBorderLabel(&w.borderSubtitle, subtitle)
	return w
}

// setBorderLabel implements the _BorderTitle descriptor setter.
func (w *Widget) setBorderLabel(field **Content, title any) {
	if title == nil {
		*field = nil
		w.Refresh()
		return
	}
	if richText, ok := title.(*rich.Text); ok {
		content, err := ContentFromRichText(richText)
		if err != nil {
			panic(err)
		}
		title = content
	}
	content := w.RenderStr(title).ExpandTabs(4)
	lines := content.Split("\n")
	if len(lines) > 0 {
		*field = lines[0]
	} else {
		*field = content
	}
	w.Refresh()
}

// ---------------------------------------------------------------------------
// Scrollable region and scrollbar arrangement
// ---------------------------------------------------------------------------

// GetScrollableRegion adjusts the widget region to accommodate scrollbars
// (Python's _get_scrollable_region).
func (w *Widget) GetScrollableRegion(region txgeom.Region) txgeom.Region {
	showVertical, showHorizontal := w.ScrollbarsEnabled()
	styles := w.Styles()
	if styles == nil {
		return region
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
		// Always reserve space, whether the scrollbar is displayed or not.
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
	return region
}

// ArrangeScrollbars arranges the chrome widgets (typically scrollbars) for a
// layout element (Python's _arrange_scrollbars).
func (w *Widget) ArrangeScrollbars(region txgeom.Region) []ScrollbarPlacement {
	showVertical, showHorizontal := w.ScrollbarsEnabled()
	scrollbarSizeHorizontal := w.ScrollbarSizeHorizontal()
	scrollbarSizeVertical := w.ScrollbarSizeVertical()
	if !showVertical || scrollbarSizeVertical == 0 {
		showVertical = false
	}
	if !showHorizontal || scrollbarSizeHorizontal == 0 {
		showHorizontal = false
	}
	var placements []ScrollbarPlacement
	setWindow := func(scrollbar any, virtualSize, windowSize int) {
		if scrollbar == nil {
			return
		}
		if sb, ok := scrollbar.(*ScrollBar); ok && sb != nil {
			_ = sb.SetWindowVirtualSize(virtualSize)
			_ = sb.SetWindowSize(windowSize)
			return
		}
		if setter, ok := scrollbar.(interface{ SetWindowVirtualSize(int) error }); ok {
			_ = setter.SetWindowVirtualSize(virtualSize)
		}
		if setter, ok := scrollbar.(interface{ SetWindowSize(int) error }); ok {
			_ = setter.SetWindowSize(windowSize)
		}
	}
	switch {
	case showHorizontal && showVertical:
		windowRegion, verticalRegion, horizontalRegion, cornerGap := region.Split(
			region.Width-scrollbarSizeVertical,
			region.Height-scrollbarSizeHorizontal,
		)
		if !cornerGap.IsZero() {
			placements = append(placements, ScrollbarPlacement{Widget: w.ScrollbarCorner(), Region: cornerGap})
		}
		if !verticalRegion.IsZero() {
			scrollbar := w.VerticalScrollbar()
			setWindow(scrollbar, w.VirtualSize().Height, windowRegion.Height)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: verticalRegion})
		}
		if !horizontalRegion.IsZero() {
			scrollbar := w.HorizontalScrollbar()
			setWindow(scrollbar, w.VirtualSize().Width, windowRegion.Width)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: horizontalRegion})
		}
	case showVertical:
		windowRegion, scrollbarRegion := region.SplitVertical(region.Width - scrollbarSizeVertical)
		if !scrollbarRegion.IsZero() {
			scrollbar := w.VerticalScrollbar()
			setWindow(scrollbar, w.VirtualSize().Height, windowRegion.Height)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: scrollbarRegion})
		}
	case showHorizontal:
		windowRegion, scrollbarRegion := region.SplitHorizontal(region.Height - scrollbarSizeHorizontal)
		if !scrollbarRegion.IsZero() {
			scrollbar := w.HorizontalScrollbar()
			setWindow(scrollbar, w.VirtualSize().Width, windowRegion.Width)
			placements = append(placements, ScrollbarPlacement{Widget: scrollbar, Region: scrollbarRegion})
		}
	}
	return placements
}

// GetPseudoClassState returns a PseudoClasses describing whether each pseudo
// class is present on this widget (Python's get_pseudo_class_state).
func (w *Widget) GetPseudoClassState() PseudoClasses {
	disabled := false
	node := widgetOf(w.outerSelf())
	for node != nil {
		if node.Disabled() {
			disabled = true
			break
		}
		node = widgetOf(node.ParentNode())
	}
	return PseudoClasses{
		Enabled: !disabled,
		Hover:   w.MouseHover(),
		Focus:   w.HasFocus(),
	}
}

// PseudoClassesCacheKey returns a cache key that changes when the pseudo
// classes change (Python's _pseudo_classes_cache_key).
func (w *Widget) PseudoClassesCacheKey() string { return w.pseudoClassesCacheKey() }

// SetExtrema stores the resolved extrema (Python's `_extrema = ...`).
func (w *Widget) SetExtrema(extrema txrender.Extrema) { w.Extrema = extrema }

// PreLayout is called prior to a layout operation (Python's pre_layout).
func (w *Widget) PreLayout(layout Layout) {}

// callPreLayout dispatches to a subclass PreLayout override if present.
func (w *Widget) callPreLayout(layout Layout) {
	if hook, ok := w.widgetHookOuter().(interface{ PreLayout(Layout) }); ok {
		hook.PreLayout(layout)
		return
	}
	w.PreLayout(layout)
}

// ---------------------------------------------------------------------------
// Dirty regions and refresh
// ---------------------------------------------------------------------------

// SetDirty marks the widget as needing a repaint (Python's _set_dirty). With
// no regions the entire widget is marked dirty.
func (w *Widget) SetDirty(regions ...txgeom.Region) {
	if w.stylesCache == nil {
		w.stylesCache = NewStylesCache()
	}
	if len(regions) > 0 {
		contentOffset := w.ContentOffset()
		widgetRegions := make([]txgeom.Region, len(regions))
		w.dirtyMu.Lock()
		for index, region := range regions {
			widgetRegions[index] = region.Translate(contentOffset)
			w.dirtyRegions[widgetRegions[index]] = struct{}{}
			w.repaintRegions[widgetRegions[index]] = struct{}{}
		}
		w.dirtyMu.Unlock()
		w.stylesCache.SetDirty(widgetRegions...)
		return
	}
	w.dirtyMu.Lock()
	clear(w.dirtyRegions)
	clear(w.repaintRegions)
	outerSize := w.OuterSize()
	w.dirtyRegions[outerSize.Region()] = struct{}{}
	if !outerSize.IsZero() {
		w.repaintRegions[outerSize.Region()] = struct{}{}
	}
	w.dirtyMu.Unlock()
	w.stylesCache.Clear()
	w.stylesCache.SetDirty(w.Size().Region())
}

// MarkDirty marks the entire widget as dirty (a zero-argument alias used by
// DOM style updates).
func (w *Widget) MarkDirty() { w.SetDirty() }

// ExchangeRepaintRegions returns a copy of the regions needing a repaint and
// clears the internal set (Python's _exchange_repaint_regions).
func (w *Widget) ExchangeRepaintRegions() []txgeom.Region {
	w.dirtyMu.Lock()
	defer w.dirtyMu.Unlock()
	if len(w.repaintRegions) == 0 {
		return nil
	}
	regions := make([]txgeom.Region, 0, len(w.repaintRegions))
	for region := range w.repaintRegions {
		regions = append(regions, region)
	}
	clear(w.repaintRegions)
	return regions
}

// refreshFlagState returns a consistent snapshot of the pending refresh flags.
func (w *Widget) refreshFlagState() (layout, scroll, repaint, recompose bool) {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	return w.layoutRequired, w.scrollRequired, w.repaintRequired, w.recomposeRequired
}

// markLayoutRequired sets the layout flag and increments layoutUpdates when
// the flag was not already set. It reports whether the flag changed.
func (w *Widget) markLayoutRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	if w.layoutRequired {
		return false
	}
	w.layoutRequired = true
	w.layoutUpdates++
	return true
}

// setLayoutRequiredOnly sets the layout flag without bumping layoutUpdates
// (Python's Screen._on_layout assigns _layout_required directly). It reports
// whether the flag changed.
func (w *Widget) setLayoutRequiredOnly() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	if w.layoutRequired {
		return false
	}
	w.layoutRequired = true
	return true
}

// clearLayoutRequired clears the layout flag.
func (w *Widget) clearLayoutRequired() {
	w.refreshMu.Lock()
	w.layoutRequired = false
	w.refreshMu.Unlock()
}

// takeLayoutRequired reports whether a layout was required and clears the flag.
func (w *Widget) takeLayoutRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	required := w.layoutRequired
	w.layoutRequired = false
	return required
}

// layoutIsRequired reports whether a layout is pending.
func (w *Widget) layoutIsRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	return w.layoutRequired
}

// layoutUpdateCount returns the number of layout invalidations.
func (w *Widget) layoutUpdateCount() int {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	return w.layoutUpdates
}

// bumpLayoutUpdates increments layoutUpdates unconditionally.
func (w *Widget) bumpLayoutUpdates() {
	w.refreshMu.Lock()
	w.layoutUpdates++
	w.refreshMu.Unlock()
}

// setRepaintRequired requests a repaint.
func (w *Widget) setRepaintRequired() {
	w.refreshMu.Lock()
	w.repaintRequired = true
	w.refreshMu.Unlock()
}

// takeRepaintRequired reports whether a repaint was requested and clears it.
func (w *Widget) takeRepaintRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	required := w.repaintRequired
	w.repaintRequired = false
	return required
}

// setScrollRequired requests a scroll refresh.
func (w *Widget) setScrollRequired() {
	w.refreshMu.Lock()
	w.scrollRequired = true
	w.refreshMu.Unlock()
}

// takeScrollRequired reports whether a scroll refresh was requested and clears
// it.
func (w *Widget) takeScrollRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	required := w.scrollRequired
	w.scrollRequired = false
	return required
}

// setRecomposeRequired requests a recompose.
func (w *Widget) setRecomposeRequired() {
	w.refreshMu.Lock()
	w.recomposeRequired = true
	w.refreshMu.Unlock()
}

// takeRecomposeRequired reports whether a recompose was requested and clears it.
func (w *Widget) takeRecomposeRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	required := w.recomposeRequired
	w.recomposeRequired = false
	return required
}

// setRefreshStylesRequired requests a style refresh.
func (w *Widget) setRefreshStylesRequired() {
	w.refreshMu.Lock()
	w.refreshStylesReq = true
	w.refreshMu.Unlock()
}

// takeRefreshStylesRequired reports whether a style refresh was requested and
// clears it.
func (w *Widget) takeRefreshStylesRequired() bool {
	w.refreshMu.Lock()
	defer w.refreshMu.Unlock()
	required := w.refreshStylesReq
	w.refreshStylesReq = false
	return required
}

// SetLayoutRequired sets whether a layout is required (Python's
// `_layout_required = True` / `_layout_updates += 1`).
func (w *Widget) SetLayoutRequired(required bool) {
	if required {
		w.markLayoutRequired()
		return
	}
	w.clearLayoutRequired()
}

// Refresh requests a refresh of the widget (Python's refresh). Regions may be
// supplied with RefreshRegions.
func (w *Widget) Refresh(options ...DOMRefreshOption) *Widget {
	config := DefaultDOMRefreshOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return w.refreshConfig(nil, config)
}

// RefreshRegions requests a refresh of specific screen regions (Python's
// refresh(*regions, ...)).
func (w *Widget) RefreshRegions(regions []txgeom.Region, options ...DOMRefreshOption) *Widget {
	config := DefaultDOMRefreshOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return w.refreshConfig(regions, config)
}

func (w *Widget) refreshConfig(regions []txgeom.Region, config DOMRefreshOptions) *Widget {
	if config.Layout {
		w.markLayoutRequired()
	}
	if config.Recompose {
		w.setRecomposeRequired()
		w.CallNext(w.CheckRecompose)
		return w
	}
	if !w.IsMounted() {
		w.setRepaintRequired()
		w.CheckIdle()
		return w
	}
	w.cacheMu.Lock()
	clear(w.layoutCache)
	w.cacheMu.Unlock()
	if config.Repaint {
		w.SetDirty(regions...)
		w.ClearCachedDimensions()
		w.cacheMu.Lock()
		clear(w.richStyleCache)
		w.cacheMu.Unlock()
		w.setRepaintRequired()
	}
	w.CheckIdle()
	return w
}

// RefreshScroll requests a refresh of the scroll position on idle (Python's
// _refresh_scroll).
func (w *Widget) RefreshScroll() {
	w.setScrollRequired()
	w.CheckIdle()
}

// RefreshStyles requests a refresh of styles on idle (Python's
// _refresh_styles).
func (w *Widget) RefreshStyles() {
	w.setRefreshStylesRequired()
	w.CheckIdle()
}

// CheckRefresh performs any pending refresh requests (Python's _check_refresh).
func (w *Widget) CheckRefresh() {
	if w.ParentDOMNode() == nil || w.IsClosing() {
		return
	}
	screen := w.Screen()
	if screen == nil {
		return
	}
	if w.takeRefreshStylesRequired() {
		w.CallLater(func() { w.UpdateNodeStyles() })
	}
	if w.takeScrollRequired() {
		if !w.layoutIsRequired() {
			if styles := w.Styles(); styles != nil && styles.Keyline().Edge != txcsstypes.EdgeTypeNone {
				w.SetDirty()
			}
			widgetScreenPost(screen, NewUpdateScroll())
		}
	}
	if w.takeRepaintRequired() {
		if w.Display() {
			widgetScreenPost(screen, NewUpdate(w.outerSelf()))
		}
	}
	if w.takeLayoutRequired() {
		for _, node := range w.Ancestors() {
			ancestor := widgetOf(node)
			if ancestor == nil {
				break
			}
			ancestor.ClearArrangementCache()
			ancestor.bumpLayoutUpdates()
			styles := ancestor.Styles()
			if styles == nil || !styles.AutoDimensions() {
				break
			}
		}
		widgetScreenPost(screen, NewLayoutMessage(w.outerSelf()))
	}
}

// ---------------------------------------------------------------------------
// Size updates
// ---------------------------------------------------------------------------

// SizeUpdated is called when the widget's size is updated (Python's
// _size_updated). layout defaults to true.
func (w *Widget) SizeUpdated(size txgeom.Size, virtualSize txgeom.Size, containerSize txgeom.Size, layout ...bool) bool {
	doLayout := true
	if len(layout) > 0 {
		doLayout = layout[0]
	}
	w.cacheMu.Lock()
	clear(w.layoutCache)
	w.cacheMu.Unlock()
	if w.size != size || w.VirtualSize() != virtualSize || w.containerSize != containerSize {
		if w.size != size {
			w.SetDirty()
		}
		w.size = size
		if doLayout {
			_ = w.SetVirtualSize(virtualSize)
		} else {
			_ = w.SetReactive(w.virtualSizeReactive, virtualSize)
		}
		w.containerSize = containerSize
		if w.callIsScrollable() {
			w.ScrollUpdate(virtualSize)
		}
		return true
	}
	return false
}

// ScrollUpdate updates scrollbar visibility and dimensions (Python's
// _scroll_update).
func (w *Widget) ScrollUpdate(virtualSize txgeom.Size) {
	w.RefreshScrollbars()
	width, height := w.containerSize.Width, w.containerSize.Height
	styles := w.Styles()
	if styles == nil {
		return
	}
	if w.ShowVerticalScrollbar() && styles.ScrollbarSizeVertical() > 0 {
		if sb, ok := w.VerticalScrollbar().(*ScrollBar); ok && sb != nil {
			_ = sb.SetWindowVirtualSize(virtualSize.Height)
			_ = sb.SetWindowSize(height - w.ScrollbarSizeHorizontal())
			sb.Refresh()
		}
	}
	if w.ShowHorizontalScrollbar() && styles.ScrollbarSizeHorizontal() > 0 {
		if sb, ok := w.HorizontalScrollbar().(*ScrollBar); ok && sb != nil {
			_ = sb.SetWindowVirtualSize(virtualSize.Width)
			_ = sb.SetWindowSize(width - w.ScrollbarSizeVertical())
			sb.Refresh()
		}
	}
	_ = w.SetScrollX(w.dispatchValidateScrollX(w.ScrollX()))
	_ = w.SetScrollY(w.dispatchValidateScrollY(w.ScrollY()))
}

// ---------------------------------------------------------------------------
// Visual style
// ---------------------------------------------------------------------------

// VisualStyle returns the widget's current style (Python's visual_style).
func (w *Widget) VisualStyle() Style {
	styles := w.Styles()
	if styles == nil {
		return NullStyle
	}
	cacheKey := styles.CacheKey()
	w.cacheMu.Lock()
	cached := w.visualStyle
	cachedKey := w.visualStyleCacheKey
	w.cacheMu.Unlock()
	if cached == nil || cachedKey != cacheKey {
		background := txcolor.NewColorAlpha(0, 0, 0, 0)
		color := txcolor.NewColorAlpha(255, 255, 255, 0)
		style := rich.NullStyle()
		opacity := 1.0
		ancestors := w.AncestorsWithSelf()
		for index := len(ancestors) - 1; index >= 0; index-- {
			dn := domNodeOf(ancestors[index])
			if dn == nil {
				continue
			}
			nodeStyles := dn.Styles()
			if nodeStyles == nil {
				continue
			}
			opacity *= nodeStyles.Opacity()
			var textBackground txcolor.Color
			if nodeStyles.HasRule("background") {
				tinted := nodeStyles.Background().Tint(nodeStyles.BackgroundTint())
				textBackground = background.Add(tinted)
				background = background.Add(tinted.MultiplyAlpha(opacity))
			} else {
				textBackground = background
			}
			if nodeStyles.HasRule("color") {
				color = nodeStyles.Color()
			}
			textStyle := nodeStyles.TextStyle()
			style = style.Add(&textStyle)
			if nodeStyles.HasRule("auto_color") && nodeStyles.AutoColor() {
				color = textBackground.GetContrastText(color.A)
			}
		}
		visual := Style{
			Background: &background,
			Foreground: &color,
			Bold:       style.Bold,
			Dim:        style.Dim,
			Italic:     style.Italic,
			Reverse:    style.Reverse,
			Underline:  style.Underline,
			Strike:     style.Strike,
		}
		stored := visual
		w.cacheMu.Lock()
		w.visualStyle = &stored
		w.visualStyleCacheKey = cacheKey
		w.cacheMu.Unlock()
		return visual
	}
	return *cached
}

// ---------------------------------------------------------------------------
// Render pipeline
// ---------------------------------------------------------------------------

// Render returns content for the widget (Python's render). Override this
// method in a widget type for custom content.
func (w *Widget) Render() any {
	if w.callIsContainer() {
		styles := w.Styles()
		if styles != nil && styles.Layout() != nil && styles.Keyline().Edge != txcsstypes.EdgeTypeNone {
			if keyline, err := w.Layout().RenderKeyline(w.outerSelf()); err == nil && keyline != nil {
				return keyline
			}
		}
		_, background := w.BackgroundColors()
		blank, err := NewBlank(background)
		if err == nil {
			return blank
		}
		blank, _ = NewBlank()
		return blank
	}
	return w.CSSIdentifierStyled()
}

// callRender dispatches to a subclass Render override if present.
func (w *Widget) callRender() any {
	if hook, ok := w.widgetHookOuter().(interface{ Render() any }); ok {
		return hook.Render()
	}
	return w.Render()
}

// RenderVisual returns the Visual for the widget's render result, promoting
// strings to Content as required (Python's _render).
func (w *Widget) RenderVisual() Visual {
	const cacheKey = "_render.visual"
	w.cacheMu.Lock()
	if w.layoutCache != nil {
		if cached, ok := w.layoutCache[cacheKey]; ok {
			if visual, ok := cached.(Visual); ok && visual != nil {
				w.cacheMu.Unlock()
				return visual
			}
		}
	}
	w.cacheMu.Unlock()
	visual, err := Visualize(w.outerSelf(), w.callRender(), w.renderMarkup)
	if err != nil {
		return nil
	}
	if visual == nil {
		return nil
	}
	w.cacheMu.Lock()
	if w.layoutCache == nil {
		w.layoutCache = map[string]any{}
	}
	w.layoutCache[cacheKey] = visual
	w.cacheMu.Unlock()
	return visual
}

// RenderContent renders all lines of content (Python's _render_content).
func (w *Widget) RenderContent() {
	size := w.Size()
	visual := w.RenderVisual()
	if visual == nil {
		w.cacheMu.Lock()
		w.renderCache = WidgetRenderCache{Size: size}
		w.cacheMu.Unlock()
		w.dirtyMu.Lock()
		clear(w.dirtyRegions)
		w.dirtyMu.Unlock()
		return
	}
	height := size.Height
	strips := VisualToStrips(w.outerSelf(), visual, size.Width, &height, w.VisualStyle())
	w.cacheMu.Lock()
	w.renderCache = WidgetRenderCache{Size: size, Lines: strips}
	w.cacheMu.Unlock()
	w.dirtyMu.Lock()
	clear(w.dirtyRegions)
	w.dirtyMu.Unlock()
}

// RenderLine renders a single line of content (Python's render_line).
func (w *Widget) RenderLine(y int) *txrender.Strip {
	visualStyle := w.VisualStyle()
	if w.Blank {
		return txrender.StripBlank(w.Size().Width, visualStyle.RichStyle())
	}
	w.dirtyMu.Lock()
	hasDirty := len(w.dirtyRegions) > 0
	w.dirtyMu.Unlock()
	if hasDirty {
		w.RenderContent()
	}
	w.cacheMu.Lock()
	lines := w.renderCache.Lines
	w.cacheMu.Unlock()
	if y >= 0 && y < len(lines) {
		if line := lines[y]; line != nil {
			return line
		}
	}
	return txrender.StripBlank(w.Size().Width, visualStyle.RichStyle())
}

// RenderLines renders the widget into lines (Python's render_lines).
func (w *Widget) RenderLines(crop txgeom.Region) []*txrender.Strip {
	if w.Blank {
		style := w.VisualStyle().RichStyle()
		strips := make([]*txrender.Strip, max(0, crop.Height))
		for index := range strips {
			strips[index] = txrender.StripBlank(crop.Width, style)
		}
		return strips
	}
	if w.stylesCache == nil {
		w.stylesCache = NewStylesCache()
	}
	strips, err := w.stylesCache.RenderWidget(w.outerSelf(), crop)
	if err != nil {
		return nil
	}
	return strips
}

// GetStyleAt returns the Rich style in a widget at a given relative offset
// (Python's get_style_at).
func (w *Widget) GetStyleAt(x, y int) rich.Style {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		region := w.Region()
		screenX, screenY := x+region.X, y+region.Y
		widgetAt, _, err := screen.GetWidgetAt(screenX, screenY)
		if err != nil || !widgetSame(widgetAt, w.outerSelf()) {
			return rich.NullStyle()
		}
		return screen.GetStyleAt(screenX, screenY)
	}
	if provider, ok := screenValue.(interface {
		GetWidgetAt(int, int) (any, txgeom.Region, error)
		GetStyleAt(int, int) rich.Style
	}); ok {
		region := w.Region()
		screenX, screenY := x+region.X, y+region.Y
		widgetAt, _, err := provider.GetWidgetAt(screenX, screenY)
		if err != nil || !widgetSame(widgetAt, w.outerSelf()) {
			return rich.NullStyle()
		}
		return provider.GetStyleAt(screenX, screenY)
	}
	return rich.NullStyle()
}

// SuppressClick suppresses a click event (Python's suppress_click).
func (w *Widget) SuppressClick() {
	app := w.App()
	if app == nil {
		return
	}
	if a := appOf(app); a != nil {
		a.SuppressClick()
		return
	}
	if provider, ok := app.(interface{ SuppressClick() }); ok {
		provider.SuppressClick()
		return
	}
	if WidgetSuppressClickHook != nil {
		WidgetSuppressClickHook(app)
	}
}

// ForwardEvent forwards an event to this widget (Python's _forward_event).
func (w *Widget) ForwardEvent(event any) {
	if item, ok := messageItemFromAny(event); ok {
		item.MessageBase().SetForwarded()
	}
	w.PostMessage(event)
}

// GetSelection extracts the text under a selection (Python's get_selection).
// It returns (text, ending, ok); ok is false when the widget's visual cannot
// provide text.
func (w *Widget) GetSelection(selection txselection.Selection) (string, string, bool) {
	visual := w.RenderVisual()
	var text string
	switch value := visual.(type) {
	case *Content:
		if value == nil {
			return "", "", false
		}
		text = value.Plain()
	default:
		return "", "", false
	}
	return selection.Extract(text), "\n", true
}

// SelectionUpdated is called when the selection is updated (Python's
// selection_updated).
func (w *Widget) SelectionUpdated(selection *txselection.Selection) {
	w.Refresh()
}

// getJustifyMethod returns the justify method that may be passed to a Rich
// renderable (Python's _get_justify_method).
func (w *Widget) getJustifyMethod() *rich.JustifyMethod {
	styles := w.Styles()
	if styles == nil || !styles.HasRule("text_align") {
		return nil
	}
	var method rich.JustifyMethod
	switch align := styles.TextAlign(); align {
	case txcsstypes.TextAlignStart:
		method = rich.JustifyLeft
	case txcsstypes.TextAlignEnd:
		method = rich.JustifyRight
	case txcsstypes.TextAlignJustify:
		method = rich.JustifyFull
	case txcsstypes.TextAlignLeft:
		method = rich.JustifyLeft
	case txcsstypes.TextAlignCenter:
		method = rich.JustifyCenter
	case txcsstypes.TextAlignRight:
		method = rich.JustifyRight
	default:
		method = rich.JustifyMethod(string(align))
	}
	return &method
}

// GetJustifyMethod is the exported form of _get_justify_method.
func (w *Widget) GetJustifyMethod() *rich.JustifyMethod { return w.getJustifyMethod() }

// PostRender applies style attributes to the default renderable (Python's
// post_render).
func (w *Widget) PostRender(renderable any, baseStyle rich.Style) any {
	textJustify := w.getJustifyMethod()
	if text, ok := renderable.(string); ok {
		options := make([]rich.TextOption, 0, 1)
		if textJustify != nil {
			options = append(options, rich.WithTextJustify(*textJustify))
		}
		if parsed, err := rich.TextFromMarkup(text, options...); err == nil {
			renderable = parsed
		}
	}
	if text, ok := renderable.(*rich.Text); ok && text != nil && textJustify != nil {
		current := text.Justify()
		if current == nil || *current != *textJustify {
			copied := text.Copy()
			copied.SetJustify(textJustify)
			renderable = copied
		}
	}
	var linkStyle *rich.Style
	if w.AutoLinks() {
		style := w.LinkStyle()
		linkStyle = &style
	}
	return newStyledRenderable(renderable, baseStyle, linkStyle)
}

// styledRenderable applies a base style to a Rich renderable (Python's
// _Styled).
type styledRenderable struct {
	renderable any
	style      rich.Style
	linkStyle  *rich.Style
}

func newStyledRenderable(renderable any, style rich.Style, linkStyle *rich.Style) *styledRenderable {
	return &styledRenderable{renderable: renderable, style: style, linkStyle: linkStyle}
}

// Render implements rich.Renderable (Python's _Styled.__rich_console__).
func (s *styledRenderable) Render(console *rich.Console, options rich.ConsoleOptions) []rich.Segment {
	if console == nil {
		return nil
	}
	baseStyle := console.GetStyle(s.style)
	segments := console.Render(s.renderable, &options)
	result := make([]rich.Segment, 0, len(segments))
	for _, segment := range segments {
		combined := baseStyle.Add(segment.Style)
		result = append(result, rich.Segment{Text: segment.Text, Style: &combined})
	}
	if s.linkStyle != nil {
		linkStyle := *s.linkStyle
		linked := make([]rich.Segment, 0, len(result))
		for _, segment := range result {
			if segment.Style == nil {
				continue
			}
			style := *segment.Style
			if style.Meta != nil {
				if _, hasClick := style.Meta["@click"]; hasClick {
					style = style.Add(&linkStyle)
				}
			}
			linked = append(linked, rich.Segment{Text: segment.Text, Style: &style, Control: segment.Control})
		}
		result = linked
	}
	return result
}

// Measure implements rich.Measurable (Python's _Styled.__rich_measure__).
func (s *styledRenderable) Measure(console *rich.Console, options rich.ConsoleOptions) rich.Measurement {
	return rich.Measurement{}.Get(console, options, s.renderable)
}

// ---------------------------------------------------------------------------
// Animation
// ---------------------------------------------------------------------------

// widgetAnimator returns the app's animator, if available.
func (w *Widget) widgetAnimator() *Animator {
	app := w.App()
	if app == nil {
		return nil
	}
	if WidgetAnimatorHook != nil {
		return WidgetAnimatorHook(app)
	}
	if a := appOf(app); a != nil {
		return a.Animator()
	}
	if provider, ok := app.(interface{ Animator() *Animator }); ok {
		return provider.Animator()
	}
	return nil
}

// animatorBinding returns the bound animator for this widget.
func (w *Widget) animatorBinding(animator *Animator) *AnimatorBinding {
	if animator == nil {
		return nil
	}
	if w.animator == nil {
		w.animator = animator.Bind(w.outerSelf())
	}
	if binding, ok := w.animator.(*AnimatorBinding); ok {
		return binding
	}
	return animator.Bind(w.outerSelf())
}

// Animate animates an attribute (Python's animate).
func (w *Widget) Animate(attribute string, value any, options ...txcss.AnimateOption) {
	animator := w.widgetAnimator()
	if animator == nil {
		return
	}
	config := txcss.DefaultAnimateOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	binding := w.animatorBinding(animator)
	if binding == nil {
		return
	}
	binding.Animate(attribute, value, config)
}

// StopAnimation stops an animation on an attribute (Python's stop_animation).
func (w *Widget) StopAnimation(attribute string, complete ...bool) error {
	animator := w.widgetAnimator()
	if animator == nil {
		return nil
	}
	return animator.StopAnimation(w.outerSelf(), attribute, complete...)
}

// realtimeAnimationBegin notifies the app that a smooth animation has begun
// (Python's app._realtime_animation_begin).
func (w *Widget) realtimeAnimationBegin() {
	app := w.App()
	if app == nil {
		return
	}
	if a := appOf(app); a != nil {
		a.RealtimeAnimationBegin()
		return
	}
	if provider, ok := app.(interface{ RealtimeAnimationBegin() }); ok {
		provider.RealtimeAnimationBegin()
	}
}

// realtimeAnimationComplete notifies the app that a smooth animation has
// completed (Python's app._realtime_animation_complete).
func (w *Widget) realtimeAnimationComplete() {
	app := w.App()
	if app == nil {
		return
	}
	if a := appOf(app); a != nil {
		a.RealtimeAnimationComplete()
		return
	}
	if provider, ok := app.(interface{ RealtimeAnimationComplete() }); ok {
		provider.RealtimeAnimationComplete()
	}
}

// ---------------------------------------------------------------------------
// Scroll options
// ---------------------------------------------------------------------------

// scrollConfig holds the keyword arguments shared by the scrolling methods.
type scrollConfig struct {
	animate       bool
	speed         *float64
	duration      *float64
	easing        any
	force         bool
	onComplete    func()
	level         txcontracts.AnimationLevel
	immediate     bool
	releaseAnchor bool
	xAxis         bool
	yAxis         bool
	center        bool
	top           bool
	originVisible bool
	spacing       *txgeom.Spacing
}

// ScrollOption configures a scrolling method (Python's keyword arguments).
type ScrollOption func(*scrollConfig)

func defaultScrollConfig() scrollConfig {
	return scrollConfig{
		animate:       true,
		level:         txcontracts.AnimationLevelBasic,
		releaseAnchor: true,
		xAxis:         true,
		yAxis:         true,
		originVisible: true,
	}
}

// WithScrollAnimate sets whether the scroll is animated (Python's animate=).
func WithScrollAnimate(animate bool) ScrollOption {
	return func(config *scrollConfig) { config.animate = animate }
}

// WithScrollSpeed sets the animation speed (Python's speed=).
func WithScrollSpeed(speed float64) ScrollOption {
	return func(config *scrollConfig) { value := speed; config.speed = &value }
}

// WithScrollDuration sets the animation duration (Python's duration=).
func WithScrollDuration(duration float64) ScrollOption {
	return func(config *scrollConfig) { value := duration; config.duration = &value }
}

// WithScrollEasing sets the easing function or name (Python's easing=).
func WithScrollEasing(easing any) ScrollOption {
	return func(config *scrollConfig) { config.easing = easing }
}

// WithScrollForce forces scrolling even when prohibited by overflow styling.
func WithScrollForce(force bool) ScrollOption {
	return func(config *scrollConfig) { config.force = force }
}

// WithScrollOnComplete sets a callback invoked when the scroll completes.
func WithScrollOnComplete(onComplete func()) ScrollOption {
	return func(config *scrollConfig) { config.onComplete = onComplete }
}

// WithScrollLevel sets the minimum animation level required.
func WithScrollLevel(level txcontracts.AnimationLevel) ScrollOption {
	return func(config *scrollConfig) { config.level = level }
}

// WithScrollImmediate scrolls immediately rather than after the next refresh.
func WithScrollImmediate(immediate bool) ScrollOption {
	return func(config *scrollConfig) { config.immediate = immediate }
}

// WithScrollReleaseAnchor sets whether to release an anchor before scrolling.
func WithScrollReleaseAnchor(releaseAnchor bool) ScrollOption {
	return func(config *scrollConfig) { config.releaseAnchor = releaseAnchor }
}

// WithScrollXAxis enables or disables scrolling on the X axis.
func WithScrollXAxis(xAxis bool) ScrollOption {
	return func(config *scrollConfig) { config.xAxis = xAxis }
}

// WithScrollYAxis enables or disables scrolling on the Y axis.
func WithScrollYAxis(yAxis bool) ScrollOption {
	return func(config *scrollConfig) { config.yAxis = yAxis }
}

// WithScrollCenter scrolls the region to the center of the container.
func WithScrollCenter(center bool) ScrollOption {
	return func(config *scrollConfig) { config.center = center }
}

// WithScrollTop scrolls the region to the top of the container.
func WithScrollTop(top bool) ScrollOption {
	return func(config *scrollConfig) { config.top = top }
}

// WithScrollOriginVisible ensures the top left of the region stays visible.
func WithScrollOriginVisible(originVisible bool) ScrollOption {
	return func(config *scrollConfig) { config.originVisible = originVisible }
}

// WithScrollSpacing sets optional spacing around the region.
func WithScrollSpacing(spacing txgeom.Spacing) ScrollOption {
	return func(config *scrollConfig) { value := spacing; config.spacing = &value }
}

func applyScrollOptions(options []ScrollOption) scrollConfig {
	config := defaultScrollConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// parseScrollOptionsAny accepts ScrollOption values and, for compatibility
// with positional calls from other modules, bools (animate, center).
func parseScrollOptionsAny(options []any) scrollConfig {
	config := defaultScrollConfig()
	boolIndex := 0
	for _, option := range options {
		switch value := option.(type) {
		case ScrollOption:
			if value != nil {
				value(&config)
			}
		case func(*scrollConfig):
			if value != nil {
				value(&config)
			}
		case bool:
			if boolIndex == 0 {
				config.animate = value
			} else if boolIndex == 1 {
				config.center = value
			}
			boolIndex++
		}
	}
	return config
}

func scrollConfigOptions(config scrollConfig) []ScrollOption {
	options := []ScrollOption{WithScrollAnimate(config.animate)}
	if config.speed != nil {
		options = append(options, WithScrollSpeed(*config.speed))
	}
	if config.duration != nil {
		options = append(options, WithScrollDuration(*config.duration))
	}
	if config.easing != nil {
		options = append(options, WithScrollEasing(config.easing))
	}
	if config.force {
		options = append(options, WithScrollForce(true))
	}
	if config.onComplete != nil {
		options = append(options, WithScrollOnComplete(config.onComplete))
	}
	if config.level != "" {
		options = append(options, WithScrollLevel(config.level))
	}
	if config.immediate {
		options = append(options, WithScrollImmediate(true))
	}
	if !config.releaseAnchor {
		options = append(options, WithScrollReleaseAnchor(false))
	}
	if !config.xAxis {
		options = append(options, WithScrollXAxis(false))
	}
	if !config.yAxis {
		options = append(options, WithScrollYAxis(false))
	}
	if config.center {
		options = append(options, WithScrollCenter(true))
	}
	if config.top {
		options = append(options, WithScrollTop(true))
	}
	if !config.originVisible {
		options = append(options, WithScrollOriginVisible(false))
	}
	if config.spacing != nil {
		options = append(options, WithScrollSpacing(*config.spacing))
	}
	return options
}

func scrollConfigNoAnimate() scrollConfig {
	config := defaultScrollConfig()
	config.animate = false
	return config
}

// ---------------------------------------------------------------------------
// Scrolling
// ---------------------------------------------------------------------------

// SetScroll sets the scroll position without any validation (Python's
// set_scroll).
func (w *Widget) SetScroll(x *float64, y *float64) {
	if x != nil {
		_ = w.SetReactive(w.scrollXReactive, math.Round(*x))
	}
	if y != nil {
		_ = w.SetReactive(w.scrollYReactive, math.Round(*y))
	}
}

// ScrollTo scrolls to a given absolute coordinate, optionally animating
// (Python's scroll_to).
func (w *Widget) ScrollTo(x *float64, y *float64, options ...ScrollOption) {
	w.dispatchScrollTo(x, y, applyScrollOptions(options))
}

func (w *Widget) scrollTo(x *float64, y *float64, config scrollConfig) {
	if config.releaseAnchor {
		w.ReleaseAnchor()
	}
	animator := w.widgetAnimator()
	if animator != nil {
		if x != nil {
			animator.ForceStopAnimation(w.outerSelf(), "scroll_x")
		}
		if y != nil {
			animator.ForceStopAnimation(w.outerSelf(), "scroll_y")
		}
	}
	var xCopy, yCopy *float64
	if x != nil {
		value := *x
		xCopy = &value
	}
	if y != nil {
		value := *y
		yCopy = &value
	}
	if config.immediate {
		w.scrollToInternal(xCopy, yCopy, config)
		return
	}
	w.CallAfterRefresh(func() { w.scrollToInternal(xCopy, yCopy, config) })
}

// dispatchScrollTo calls a subclass ScrollTo override when present, otherwise
// the base scroll scheduling (Python's dynamic `self.scroll_to(...)`).
func (w *Widget) dispatchScrollTo(x *float64, y *float64, config scrollConfig) {
	if hook, ok := widgetOverride[interface {
		ScrollTo(*float64, *float64, ...ScrollOption)
	}](w); ok {
		hook.ScrollTo(x, y, scrollConfigOptions(config)...)
		return
	}
	w.scrollTo(x, y, config)
}

// scrollToInternal implements Python's _scroll_to.
func (w *Widget) scrollToInternal(x *float64, y *float64, config scrollConfig) bool {
	if config.releaseAnchor {
		w.ReleaseAnchor()
	}
	maybeScrollX := x != nil && (w.callAllowHorizontalScroll() || config.force)
	maybeScrollY := y != nil && (w.callAllowVerticalScroll() || config.force)
	scrolledX, scrolledY := false, false

	animator := w.widgetAnimator()
	if animator != nil {
		animator.ForceStopAnimation(w.outerSelf(), "scroll_x")
		animator.ForceStopAnimation(w.outerSelf(), "scroll_y")
	}

	onComplete := func() {
		w.realtimeAnimationComplete()
		w.lastScrollTime = GetTime()
		if config.onComplete != nil {
			w.CallNext(config.onComplete)
		}
	}

	binding := w.animatorBinding(animator)
	if config.animate && animator != nil && binding != nil {
		speed := config.speed
		duration := config.duration
		easing := config.easing
		if duration == nil && speed == nil {
			value := 50.0
			speed = &value
		}
		if easing == nil {
			easing = txpycompat.DefaultScrollEasing
		}
		if maybeScrollX {
			_ = w.SetScrollTargetX(*x)
			if *x != w.ScrollX() {
				w.realtimeAnimationBegin()
				binding.Animate("scroll_x", w.ScrollTargetX(), txcss.AnimateOptions{
					FinalValue:    w.ScrollTargetX(),
					HasFinalValue: true,
					Duration:      duration,
					Speed:         speed,
					Easing:        easing,
					OnComplete:    onComplete,
					Level:         config.level,
				})
				scrolledX = true
			}
		}
		if maybeScrollY {
			_ = w.SetScrollTargetY(*y)
			if *y != w.ScrollY() {
				w.realtimeAnimationBegin()
				binding.Animate("scroll_y", w.ScrollTargetY(), txcss.AnimateOptions{
					FinalValue:    w.ScrollTargetY(),
					HasFinalValue: true,
					Duration:      duration,
					Speed:         speed,
					Easing:        easing,
					OnComplete:    onComplete,
					Level:         config.level,
				})
				scrolledY = true
			}
		}
		return scrolledX || scrolledY
	}

	if maybeScrollX {
		scrollX := w.ScrollX()
		_ = w.SetScrollTargetX(*x)
		_ = w.SetScrollX(*x)
		scrolledX = scrollX != w.ScrollX()
	}
	if maybeScrollY {
		scrollY := w.ScrollY()
		_ = w.SetScrollTargetY(*y)
		_ = w.SetScrollY(*y)
		scrolledY = scrollY != w.ScrollY()
	}
	w.lastScrollTime = GetTime()
	if config.onComplete != nil {
		w.CallAfterRefresh(config.onComplete)
	}
	return scrolledX || scrolledY
}

// ScrollRelative scrolls relative to the current position (Python's
// scroll_relative).
func (w *Widget) ScrollRelative(x *float64, y *float64, options ...ScrollOption) {
	config := applyScrollOptions(options)
	var newX, newY *float64
	if x != nil {
		value := w.ScrollX() + *x
		newX = &value
	}
	if y != nil {
		value := w.ScrollY() + *y
		newY = &value
	}
	w.dispatchScrollTo(newX, newY, config)
}

// ScrollHome scrolls to the home position (Python's scroll_home).
func (w *Widget) ScrollHome(options ...ScrollOption) {
	config := applyScrollOptions(options)
	if config.speed == nil && config.duration == nil {
		value := 1.0
		config.duration = &value
	}
	var x, y *float64
	if config.xAxis {
		value := 0.0
		x = &value
	}
	if config.yAxis {
		value := 0.0
		y = &value
	}
	w.dispatchScrollTo(x, y, config)
}

// ScrollEnd scrolls to the end of the container (Python's scroll_end).
func (w *Widget) ScrollEnd(options ...ScrollOption) {
	config := applyScrollOptions(options)
	if config.speed == nil && config.duration == nil {
		value := 1.0
		config.duration = &value
	}
	userOnComplete := config.onComplete
	var wrappedOnComplete func()
	if userOnComplete != nil {
		wrappedOnComplete = func() { w.CallNext(userOnComplete) }
	}
	if w.anchored && w.anchorReleased {
		w.anchorReleased = false
	}
	lazilyScrollEnd := func() {
		var x, y *float64
		if config.xAxis {
			value := 0.0
			x = &value
		}
		if config.yAxis {
			value := float64(w.MaxScrollY())
			y = &value
		}
		inner := config
		inner.releaseAnchor = false
		inner.onComplete = wrappedOnComplete
		w.scrollToInternal(x, y, inner)
	}
	if config.immediate {
		lazilyScrollEnd()
		return
	}
	w.CallAfterRefresh(lazilyScrollEnd)
}

// ScrollLeft scrolls one cell left (Python's scroll_left).
func (w *Widget) ScrollLeft(options ...ScrollOption) {
	config := applyScrollOptions(options)
	value := w.ScrollTargetX() - 1
	w.dispatchScrollTo(&value, nil, config)
}

// scrollLeftForPointer scrolls left taking scroll sensitivity into account.
func (w *Widget) scrollLeftForPointer(config scrollConfig) bool {
	value := w.ScrollTargetX() - floatOrDefault(appScrollSensitivityX(w.App()), 4.0)
	return w.scrollToInternal(&value, nil, config)
}

// ScrollRight scrolls one cell right (Python's scroll_right).
func (w *Widget) ScrollRight(options ...ScrollOption) {
	config := applyScrollOptions(options)
	value := w.ScrollTargetX() + 1
	w.dispatchScrollTo(&value, nil, config)
}

// scrollRightForPointer scrolls right taking scroll sensitivity into account.
func (w *Widget) scrollRightForPointer(config scrollConfig) bool {
	value := w.ScrollTargetX() + floatOrDefault(appScrollSensitivityX(w.App()), 4.0)
	return w.scrollToInternal(&value, nil, config)
}

// ScrollDown scrolls one line down (Python's scroll_down).
func (w *Widget) ScrollDown(options ...ScrollOption) {
	config := applyScrollOptions(options)
	value := w.ScrollTargetY() + 1
	w.dispatchScrollTo(nil, &value, config)
}

// scrollDownForPointer scrolls down taking scroll sensitivity into account.
func (w *Widget) scrollDownForPointer(config scrollConfig) bool {
	config.releaseAnchor = false
	value := w.ScrollTargetY() + floatOrDefault(appScrollSensitivityY(w.App()), 2.0)
	return w.scrollToInternal(nil, &value, config)
}

// ScrollUp scrolls one line up (Python's scroll_up).
func (w *Widget) ScrollUp(options ...ScrollOption) {
	config := applyScrollOptions(options)
	value := w.ScrollTargetY() - 1
	w.dispatchScrollTo(nil, &value, config)
}

// scrollUpForPointer scrolls up taking scroll sensitivity into account.
func (w *Widget) scrollUpForPointer(config scrollConfig) bool {
	value := w.ScrollTargetY() - floatOrDefault(appScrollSensitivityY(w.App()), 2.0)
	return w.scrollToInternal(nil, &value, config)
}

// ScrollPageUp scrolls one page up (Python's scroll_page_up).
func (w *Widget) ScrollPageUp(options ...ScrollOption) {
	config := applyScrollOptions(options)
	value := w.ScrollY() - float64(w.ScrollableContentRegion().Height)
	w.dispatchScrollTo(nil, &value, config)
}

// ScrollPageDown scrolls one page down (Python's scroll_page_down).
func (w *Widget) ScrollPageDown(options ...ScrollOption) {
	config := applyScrollOptions(options)
	value := w.ScrollY() + float64(w.ScrollableContentRegion().Height)
	w.dispatchScrollTo(nil, &value, config)
}

// ScrollPageLeft scrolls one page left (Python's scroll_page_left).
func (w *Widget) ScrollPageLeft(options ...ScrollOption) {
	config := applyScrollOptions(options)
	if config.speed == nil && config.duration == nil {
		value := 0.3
		config.duration = &value
	}
	value := w.ScrollX() - float64(w.ScrollableContentRegion().Width)
	w.dispatchScrollTo(&value, nil, config)
}

// ScrollPageRight scrolls one page right (Python's scroll_page_right).
func (w *Widget) ScrollPageRight(options ...ScrollOption) {
	config := applyScrollOptions(options)
	if config.speed == nil && config.duration == nil {
		value := 0.3
		config.duration = &value
	}
	value := w.ScrollX() + float64(w.ScrollableContentRegion().Width)
	w.dispatchScrollTo(&value, nil, config)
}

// ScrollToWidget scrolls scrolling containers to bring a descendant widget
// into view (Python's scroll_to_widget). It accepts ScrollOption values; for
// compatibility with positional callers a leading bool sets animate and a
// second bool sets center.
func (w *Widget) ScrollToWidget(widget any, options ...any) bool {
	return w.scrollToWidget(widget, parseScrollOptionsAny(options))
}

func (w *Widget) scrollToWidget(widget any, config scrollConfig) bool {
	target := widgetOf(widget)
	if target == nil {
		if config.onComplete != nil {
			w.CallAfterRefresh(config.onComplete)
		}
		return false
	}
	region := target.VirtualRegionWithMargin()
	scrolled := false
	if region.Size().IsZero() {
		if config.onComplete != nil {
			w.CallAfterRefresh(config.onComplete)
		}
		return false
	}
	current := target
	for current != nil && !widgetSame(current.outerSelf(), w.outerSelf()) {
		if region.IsZero() {
			break
		}
		container := widgetOf(current.ParentNode())
		if container == nil {
			break
		}
		var scrollOffset txgeom.Offset
		currentStyles := current.Styles()
		if currentStyles != nil && currentStyles.Dock() != txcsstypes.DockEdgeNone {
			scrollOffset = txgeom.Offset{}
		} else {
			opts := scrollConfigOptions(config)
			opts = append(opts, WithScrollSpacing(current.DockGutter()))
			scrollOffset = container.ScrollToRegion(region, opts...)
			if scrollOffset != (txgeom.Offset{}) {
				scrolled = true
			}
		}
		marginLeft, marginTop := container.Styles().Margin().TopLeft()
		borderLeft, borderTop := container.Styles().Border().Spacing().TopLeft()
		region = region.
			Translate(scrollOffset.Negate()).
			Translate(txgeom.Offset{X: marginLeft, Y: marginTop}).
			Translate(txgeom.Offset{X: borderLeft, Y: borderTop}).
			Translate(container.VirtualRegionWithMargin().Offset()).
			Grow(container.Styles().Margin()).
			Intersection(container.VirtualRegionWithMargin())
		current = container
	}
	return scrolled
}

func scrollOptionsFromAny(options []any) []ScrollOption {
	result := make([]ScrollOption, 0, len(options))
	for _, option := range options {
		if typed, ok := option.(ScrollOption); ok {
			result = append(result, typed)
		}
	}
	return result
}

// ScrollToRegion scrolls a given region into view if required (Python's
// scroll_to_region).
func (w *Widget) ScrollToRegion(region txgeom.Region, options ...ScrollOption) txgeom.Offset {
	config := applyScrollOptions(options)
	window := w.ScrollableContentRegion().AtOffset(w.ScrollOffset())
	if config.spacing != nil {
		window = window.Shrink(*config.spacing)
	}
	if window.ContainsRegion(region) && !(config.top || config.center) {
		if config.onComplete != nil {
			w.CallAfterRefresh(config.onComplete)
		}
		return txgeom.Offset{}
	}
	clampDelta := func(delta txgeom.Offset) txgeom.Offset {
		scrollX, scrollY := w.ScrollOffset().X, w.ScrollOffset().Y
		return txgeom.Offset{
			X: txgeom.Clamp(scrollX+delta.X, 0, w.MaxScrollX()) - scrollX,
			Y: txgeom.Clamp(scrollY+delta.Y, 0, w.MaxScrollY()) - scrollY,
		}
	}
	var delta txgeom.Offset
	if config.center {
		regionCenterX, regionCenterY := region.Center()
		windowCenterX, windowCenterY := window.Center()
		delta = clampDelta(txgeom.Offset{
			X: int(regionCenterX - windowCenterX + 0.5),
			Y: int(regionCenterY - windowCenterY + 0.5),
		})
		if config.originVisible && !window.Translate(delta).ContainsRegion(region) {
			delta = clampDelta(window.GetScrollToVisible(region, true))
		}
	} else {
		delta = clampDelta(window.GetScrollToVisible(region, config.top))
	}
	if !w.callAllowHorizontalScroll() && !config.force {
		delta = txgeom.Offset{X: 0, Y: delta.Y}
	}
	if !w.callAllowVerticalScroll() && !config.force {
		delta = txgeom.Offset{X: delta.X, Y: 0}
	}
	if delta != (txgeom.Offset{}) {
		var deltaX, deltaY *float64
		if config.xAxis && delta.X != 0 {
			value := float64(delta.X)
			deltaX = &value
		}
		if config.yAxis && delta.Y != 0 {
			value := float64(delta.Y)
			deltaY = &value
		}
		if config.speed == nil && config.duration == nil {
			value := 0.2
			config.duration = &value
		}
		var newX, newY *float64
		if deltaX != nil {
			value := w.ScrollX() + *deltaX
			newX = &value
		}
		if deltaY != nil {
			value := w.ScrollY() + *deltaY
			newY = &value
		}
		w.dispatchScrollTo(newX, newY, config)
	} else if config.onComplete != nil {
		w.CallAfterRefresh(config.onComplete)
	}
	return delta
}

// ScrollVisible scrolls the container to make this widget visible (Python's
// scroll_visible).
func (w *Widget) ScrollVisible(options ...ScrollOption) {
	config := applyScrollOptions(options)
	if w.ParentDOMNode() == nil {
		return
	}
	screen := w.Screen()
	if screen == nil {
		return
	}
	scroll := func() {
		options := scrollConfigOptions(config)
		args := make([]any, len(options))
		for index, option := range options {
			args[index] = option
		}
		if s := screenOf(screen); s != nil {
			s.ScrollToWidget(w.outerSelf(), args...)
			return
		}
		if provider, ok := screen.(interface {
			ScrollToWidget(any, ...any) bool
		}); ok {
			provider.ScrollToWidget(w.outerSelf(), args...)
		}
	}
	if !w.size.IsZero() {
		scroll()
		return
	}
	parent := widgetOf(w.ParentDOMNode())
	if parent != nil {
		parent.CallAfterRefresh(scroll)
	} else {
		w.CallAfterRefresh(scroll)
	}
}

// ScrollToCenter scrolls a widget to the center of this widget (Python's
// scroll_to_center).
func (w *Widget) ScrollToCenter(widget any, options ...any) {
	config := parseScrollOptionsAny(options)
	config.center = true
	w.scrollToWidget(widget, config)
}

// CanViewEntire reports whether a widget is fully within the current view
// (Python's can_view_entire).
func (w *Widget) CanViewEntire(widget any) bool {
	if widgetSame(widget, w.outerSelf()) {
		return true
	}
	if visible, known := w.widgetCompositorHasVisible(widget); known && !visible {
		return false
	}
	target := widgetOf(widget)
	if target == nil {
		return false
	}
	region := target.Region()
	node := target
	for node != nil && !widgetSame(node.outerSelf(), w.outerSelf()) {
		parent := widgetOf(node.ParentNode())
		if parent == nil {
			break
		}
		if !parent.ScrollableContentRegion().ContainsRegion(region) {
			return false
		}
		node = parent
	}
	return true
}

// CanViewPartial reports whether a widget is at least partially visible
// (Python's can_view_partial).
func (w *Widget) CanViewPartial(widget any) bool {
	if widgetSame(widget, w.outerSelf()) {
		return true
	}
	if visible, known := w.widgetCompositorHasVisible(widget); known && !visible {
		return false
	}
	target := widgetOf(widget)
	if target == nil || !target.Display() {
		return false
	}
	region := target.Region()
	node := target
	for node != nil && !widgetSame(node.outerSelf(), w.outerSelf()) {
		parent := widgetOf(node.ParentNode())
		if parent == nil {
			break
		}
		if !region.Overlaps(parent.ScrollableContentRegion()) {
			return false
		}
		node = parent
	}
	return true
}

// ---------------------------------------------------------------------------
// Notifications
// ---------------------------------------------------------------------------

type notifyConfig struct {
	title    string
	severity string
	timeout  *float64
	markup   bool
}

// NotifyOption configures Widget.Notify (Python's keyword arguments).
type NotifyOption func(*notifyConfig)

func defaultNotifyConfig() notifyConfig {
	return notifyConfig{severity: "information", markup: true}
}

// WithNotifyTitle sets the notification title.
func WithNotifyTitle(title string) NotifyOption {
	return func(config *notifyConfig) { config.title = title }
}

// WithNotifySeverity sets the notification severity ("information",
// "warning" or "error").
func WithNotifySeverity(severity string) NotifyOption {
	return func(config *notifyConfig) { config.severity = severity }
}

// WithNotifyTimeout sets the notification timeout in seconds.
func WithNotifyTimeout(timeout float64) NotifyOption {
	return func(config *notifyConfig) { value := timeout; config.timeout = &value }
}

// WithNotifyMarkup sets whether the message is rendered as markup.
func WithNotifyMarkup(markup bool) NotifyOption {
	return func(config *notifyConfig) { config.markup = markup }
}

// Notify creates a notification (Python's notify).
func (w *Widget) Notify(message string, options ...NotifyOption) {
	config := defaultNotifyConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	w.notifyConfig(message, config)
}

func (w *Widget) notifyConfig(message string, config notifyConfig) {
	var timeout any
	if config.timeout != nil {
		timeout = *config.timeout
	}
	if app := appOf(w.App()); app != nil {
		app.Notify(message, config.title, config.severity, timeout, config.markup)
		return
	}
	if provider, ok := w.App().(interface {
		Notify(string, string, string, any, bool)
	}); ok {
		provider.Notify(message, config.title, config.severity, timeout, config.markup)
		return
	}
	if WidgetNotifyHook != nil {
		WidgetNotifyHook(w, message, config.title, config.severity, config.timeout, config.markup)
	}
}

// ---------------------------------------------------------------------------
// Focus, mouse capture and misc helpers
// ---------------------------------------------------------------------------

// Focus gives focus to this widget (Python's focus).
func (w *Widget) Focus(scrollVisible ...bool) *Widget {
	visible := true
	if len(scrollVisible) > 0 {
		visible = scrollVisible[0]
	}
	w.Refresh()
	setFocus := func() {
		screenValue := w.Screen()
		if screen := screenOf(screenValue); screen != nil {
			screen.SetFocus(w.outerSelf(), visible)
			return
		}
		if provider, ok := screenValue.(interface{ SetFocus(any, ...bool) }); ok {
			provider.SetFocus(w.outerSelf(), visible)
		}
	}
	w.widgetCallLater(setFocus)
	return w
}

// Blur removes focus from the widget (Python's blur).
func (w *Widget) Blur() *Widget {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		screen.ResetFocus(w.outerSelf())
		return w
	}
	if provider, ok := screenValue.(interface{ ResetFocus(any, ...[]any) }); ok {
		provider.ResetFocus(w.outerSelf())
	}
	return w
}

// CaptureMouse captures (or releases) the mouse (Python's capture_mouse).
func (w *Widget) CaptureMouse(capture ...bool) {
	shouldCapture := true
	if len(capture) > 0 {
		shouldCapture = capture[0]
	}
	appValue := w.App()
	if app := appOf(appValue); app != nil {
		if shouldCapture {
			app.CaptureMouse(w.outerSelf())
		} else {
			app.CaptureMouse(nil)
		}
		return
	}
	if provider, ok := appValue.(interface{ CaptureMouse(any) }); ok {
		if shouldCapture {
			provider.CaptureMouse(w.outerSelf())
		} else {
			provider.CaptureMouse(nil)
		}
	}
}

// ReleaseMouse releases the mouse if captured by this widget (Python's
// release_mouse).
func (w *Widget) ReleaseMouse() {
	appValue := w.App()
	if app := appOf(appValue); app != nil {
		if !widgetSame(app.MouseCaptured(), w.outerSelf()) {
			return
		}
		app.CaptureMouse(nil)
		return
	}
	if provider, ok := appValue.(interface {
		MouseCaptured() any
		CaptureMouse(any)
	}); ok {
		if widgetSame(provider.MouseCaptured(), w.outerSelf()) {
			provider.CaptureMouse(nil)
		}
	}
}

// TextSelectAll selects the entire widget (Python's text_select_all).
func (w *Widget) TextSelectAll() {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		screen.SelectAllInWidget(w.outerSelf())
		return
	}
	if provider, ok := screenValue.(interface{ SelectAllInWidget(any) }); ok {
		provider.SelectAllInWidget(w.outerSelf())
	}
}

// BeginCapturePrint captures text from print statements / stdout / stderr
// (Python's begin_capture_print).
func (w *Widget) BeginCapturePrint(stdout bool, stderr bool) {
	if app := appOf(w.App()); app != nil {
		app.BeginCapturePrint(w.outerSelf(), stdout, stderr)
		return
	}
	if provider, ok := w.App().(interface {
		BeginCapturePrint(any, bool, bool)
	}); ok {
		provider.BeginCapturePrint(w.outerSelf(), stdout, stderr)
	}
}

// EndCapturePrint ends print capture (Python's end_capture_print).
func (w *Widget) EndCapturePrint() {
	if app := appOf(w.App()); app != nil {
		app.EndCapturePrint(w.outerSelf())
		return
	}
	if provider, ok := w.App().(interface{ EndCapturePrint(any) }); ok {
		provider.EndCapturePrint(w.outerSelf())
	}
}

// CheckMessageEnabled checks if a message is enabled (Python's
// check_message_enabled).
func (w *Widget) CheckMessageEnabled(message any) bool {
	item, ok := messageItemFromAny(message)
	if !ok {
		return false
	}
	if !w.MessagePump.CheckMessageEnabled(item) || w.MessagePump.IsPrevented(reflect.TypeOf(message)) {
		return false
	}
	switch message.(type) {
	case *MouseScrollDown, *MouseScrollUp, *MouseScrollRight, *MouseScrollLeft:
		return true
	}
	switch message.(type) {
	case *MouseEvent, *MouseMove, *MouseDown, *MouseUp, *Click, *Enter, *Leave:
		return !w.SelfOrAncestorsDisabled()
	}
	return true
}

// BrokerEvent brokers an event to the app (Python's broker_event).
func (w *Widget) BrokerEvent(eventName string, event any) bool {
	appValue := w.App()
	if app := appOf(appValue); app != nil {
		return app.BrokerEvent(eventName, event, w.outerSelf())
	}
	if provider, ok := appValue.(interface {
		BrokerEvent(string, any, any) bool
	}); ok {
		return provider.BrokerEvent(eventName, event, w.outerSelf())
	}
	return false
}

// RunAction performs an action with this widget as the default namespace
// (Python's run_action).
func (w *Widget) RunAction(action string, namespaces ...map[string]any) error {
	var opts []map[string]any
	if len(namespaces) > 0 && namespaces[0] != nil {
		opts = []map[string]any{namespaces[0]}
	}
	appValue := w.App()
	if app := appOf(appValue); app != nil {
		_, err := app.RunAction(action, w.outerSelf(), opts...)
		return err
	}
	if provider, ok := appValue.(interface {
		RunAction(string, any, ...map[string]any) error
	}); ok {
		return provider.RunAction(action, w.outerSelf(), opts...)
	}
	return nil
}

// NotifyStyleUpdate is called after styles are updated (Python's
// notify_style_update).
func (w *Widget) NotifyStyleUpdate() {
	w.cacheMu.Lock()
	clear(w.richStyleCache)
	clear(w.visualStyleCache)
	w.visualStyle = nil
	w.cacheMu.Unlock()
	w.DOMNode.NotifyStyleUpdate()
}

// ---------------------------------------------------------------------------
// Key handling
// ---------------------------------------------------------------------------

// widgetPascalCase converts a snake_case key name to PascalCase.
func widgetPascalCase(name string) string {
	var builder strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		builder.WriteString(strings.ToUpper(part[:1]))
		builder.WriteString(part[1:])
	}
	return builder.String()
}

// KeyHandler returns the key handler registered for keyName, if any (Python's
// key_<name> / _key_<name> methods). It implements KeyDispatchNode.
func (w *Widget) KeyHandler(keyName string) (txbinding.KeyHandler, bool) {
	if keyName == "" {
		return txbinding.KeyHandler{}, false
	}
	outer := w.widgetHookOuter()
	if outer == nil {
		return txbinding.KeyHandler{}, false
	}
	value := reflect.ValueOf(outer)
	method := value.MethodByName("Key" + widgetPascalCase(keyName))
	if !method.IsValid() || method.Kind() != reflect.Func {
		return txbinding.KeyHandler{}, false
	}
	return txbinding.KeyHandler{
		Name: "key_" + keyName,
		Func: func(event txbinding.KeyDispatchEvent) any {
			var args []reflect.Value
			if method.Type().NumIn() > 0 {
				arg := reflect.ValueOf(event)
				if arg.IsValid() && arg.Type().AssignableTo(method.Type().In(0)) {
					args = []reflect.Value{arg}
				} else if method.Type().In(0).Kind() == reflect.Interface && arg.IsValid() && arg.Type().Implements(method.Type().In(0)) {
					args = []reflect.Value{arg}
				}
			}
			results, err := appReflectCall(method, args)
			if err != nil {
				return err
			}
			if len(results) > 0 && results[0].IsValid() && results[0].CanInterface() {
				return results[0].Interface()
			}
			return nil
		},
	}, true
}

// IsScreenActive reports whether the widget's screen is active. It implements
// KeyScreenActiveChecker.
func (w *Widget) IsScreenActive() bool {
	screenValue := w.Screen()
	if screen := screenOf(screenValue); screen != nil {
		return screen.IsActive()
	}
	if provider, ok := screenValue.(interface{ IsActive() bool }); ok {
		return provider.IsActive()
	}
	return true
}

// HandleKey dispatches a key event to key_<name> methods (Python's
// handle_key).
func (w *Widget) HandleKey(event *Key) bool {
	if event == nil {
		return false
	}
	handled, err := txbinding.DispatchKey(w, event)
	if err != nil {
		w.handleException(err)
		return false
	}
	return handled
}

// ---------------------------------------------------------------------------
// Event handlers
// ---------------------------------------------------------------------------

// OnIdle checks for pending refresh requests (Python's _on_idle).
func (w *Widget) OnIdle(event *Idle) { w.CheckRefresh() }

// OnMouseDown brokers the mouse.down event (Python's _on_mouse_down).
func (w *Widget) OnMouseDown(event *MouseDown) {
	w.BrokerEvent("mouse.down", event)
}

// OnMouseUp brokers the mouse.up event (Python's _on_mouse_up).
func (w *Widget) OnMouseUp(event *MouseUp) {
	w.BrokerEvent("mouse.up", event)
}

// OnClick handles click events (Python's _on_click).
func (w *Widget) OnClick(event *Click) {
	if event != nil && widgetSame(event.Widget, w.outerSelf()) {
		if w.callAllowSelect() {
			screenAllow := true
			if screen := screenOf(w.Screen()); screen != nil {
				screenAllow = screen.AllowSelect()
			} else if provider, ok := w.Screen().(interface{ AllowSelect() bool }); ok {
				screenAllow = provider.AllowSelect()
			}
			appAllow := true
			if app := appOf(w.App()); app != nil {
				appAllow = app.AllowSelect()
			} else if provider, ok := w.App().(interface{ AllowSelect() bool }); ok {
				appAllow = provider.AllowSelect()
			}
			if screenAllow && appAllow {
				if event.Chain == 2 {
					w.TextSelectAll()
				} else if event.Chain == 3 && w.ParentDOMNode() != nil {
					if container := widgetOf(w.SelectContainer()); container != nil {
						container.TextSelectAll()
					}
				}
			}
		}
	}
	w.BrokerEvent("click", event)
}

// OnKey handles key events (Python's _on_key).
func (w *Widget) OnKey(event *Key) {
	w.HandleKey(event)
}

// OnCompose composes the widget's children (Python's _on_compose).
func (w *Widget) OnCompose(event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	w.ComposeInternal()
}

// ComposeInternal composes and mounts child widgets (Python's _compose).
func (w *Widget) ComposeInternal() {
	widgets := make([]any, 0, len(w.pendingChildren))
	widgets = append(widgets, w.pendingChildren...)
	w.pendingChildren = nil
	composed, err := ComposeWidgets(w.outerSelf())
	if err != nil {
		w.handleException(fmt.Errorf("%s compose() method returned an invalid result; %w", widgetRepr(w), err))
		return
	}
	widgets = append(widgets, composed...)
	w.ExtendCompose(widgets)
	w.MountComposedWidgets(widgets)
}

// ExtendCompose is a hook to extend composed widgets (Python's
// _extend_compose).
func (w *Widget) ExtendCompose(widgets []any) {}

// MountComposedWidgets mounts widgets produced by compose (Python's
// mount_composed_widgets).
func (w *Widget) MountComposedWidgets(widgets []any) {
	if len(widgets) == 0 {
		return
	}
	if _, err := w.MountAll(widgets); err != nil {
		w.handleException(err)
	}
}

// OnMount handles the mount event (Python's _on_mount).
func (w *Widget) OnMount(event *Mount) {
	styles := w.Styles()
	if styles == nil {
		return
	}
	if styles.OverflowY() == txcsstypes.OverflowScroll {
		_ = w.SetShowVerticalScrollbar(true)
	}
	if styles.OverflowX() == txcsstypes.OverflowScroll {
		_ = w.SetShowHorizontalScrollbar(true)
	}
}

// OnLeave handles the leave event (Python's _on_leave).
func (w *Widget) OnLeave(event *Leave) {
	if event != nil && widgetSame(event.Node, w.outerSelf()) {
		_ = w.SetMouseHover(false)
		_ = w.SetHoverStyle(rich.NullStyle())
	}
}

// OnEnter handles the enter event (Python's _on_enter).
func (w *Widget) OnEnter(event *Enter) {
	if event != nil && widgetSame(event.Node, w.outerSelf()) {
		_ = w.SetMouseHover(true)
	}
}

// OnFocus handles the focus event (Python's _on_focus).
func (w *Widget) OnFocus(event *Focus) {
	_ = w.SetHasFocus(true)
	w.Refresh()
	if parent := w.ParentDOMNode(); parent != nil {
		parent.PostMessage(NewDescendantFocus(w.outerSelf()))
	}
}

// OnBlur handles the blur event (Python's _on_blur).
func (w *Widget) OnBlur(event *Blur) {
	_ = w.SetHasFocus(false)
	w.Refresh()
	if parent := w.ParentDOMNode(); parent != nil {
		parent.PostMessage(NewDescendantBlur(w.outerSelf()))
	}
}

// OnMouseScrollDown handles mouse wheel down (Python's _on_mouse_scroll_down).
func (w *Widget) OnMouseScrollDown(event *MouseScrollDown) {
	if event == nil {
		return
	}
	if event.Ctrl || event.Shift {
		if w.callAllowHorizontalScroll() {
			if w.scrollRightForPointer(scrollConfigNoAnimate()) {
				event.Stop()
			}
		}
		return
	}
	if w.callAllowVerticalScroll() {
		if w.scrollDownForPointer(scrollConfigNoAnimate()) {
			event.Stop()
		}
	}
}

// OnMouseScrollUp handles mouse wheel up (Python's _on_mouse_scroll_up).
func (w *Widget) OnMouseScrollUp(event *MouseScrollUp) {
	if event == nil {
		return
	}
	if event.Ctrl || event.Shift {
		if w.callAllowHorizontalScroll() {
			if w.scrollLeftForPointer(scrollConfigNoAnimate()) {
				event.Stop()
			}
		}
		return
	}
	if w.callAllowVerticalScroll() {
		if w.scrollUpForPointer(scrollConfigNoAnimate()) {
			event.Stop()
		}
	}
}

// OnMouseScrollRight handles horizontal mouse wheel right.
func (w *Widget) OnMouseScrollRight(event *MouseScrollRight) {
	if event == nil {
		return
	}
	if w.callAllowHorizontalScroll() {
		if w.scrollRightForPointer(defaultScrollConfig()) {
			event.Stop()
		}
	}
}

// OnMouseScrollLeft handles horizontal mouse wheel left.
func (w *Widget) OnMouseScrollLeft(event *MouseScrollLeft) {
	if event == nil {
		return
	}
	if w.callAllowHorizontalScroll() {
		if w.scrollLeftForPointer(defaultScrollConfig()) {
			event.Stop()
		}
	}
}

// OnScrollTo handles the ScrollTo message (Python's _on_scroll_to).
func (w *Widget) OnScrollTo(message *ScrollTo) {
	if message == nil {
		return
	}
	if w.AllowScroll() {
		w.ScrollTo(message.X, message.Y, WithScrollAnimate(message.Animate), WithScrollDuration(0.1))
		message.Stop()
	}
}

// OnScrollUp handles the ScrollUp message (Python's _on_scroll_up).
func (w *Widget) OnScrollUp(event *ScrollUp) {
	if w.callAllowVerticalScroll() {
		w.ScrollPageUp()
		if event != nil {
			event.Stop()
		}
	}
}

// OnScrollDown handles the ScrollDown message (Python's _on_scroll_down).
func (w *Widget) OnScrollDown(event *ScrollDown) {
	if w.callAllowVerticalScroll() {
		w.ScrollPageDown()
		if event != nil {
			event.Stop()
		}
	}
}

// OnScrollLeft handles the ScrollLeft message (Python's _on_scroll_left).
func (w *Widget) OnScrollLeft(event *ScrollLeft) {
	if w.callAllowHorizontalScroll() {
		w.ScrollPageLeft()
		if event != nil {
			event.Stop()
		}
	}
}

// OnScrollRight handles the ScrollRight message (Python's _on_scroll_right).
func (w *Widget) OnScrollRight(event *ScrollRight) {
	if w.callAllowHorizontalScroll() {
		w.ScrollPageRight()
		if event != nil {
			event.Stop()
		}
	}
}

// widgetPostMessage posts a message to a widget-like value.
func widgetPostMessage(widget any, message any) {
	if dn := domNodeOf(widget); dn != nil {
		dn.PostMessage(message)
	}
}

// OnShow forwards the show event to scrollbars (Python's _on_show).
func (w *Widget) OnShow(event *Show) {
	if w.ShowHorizontalScrollbar() {
		widgetPostMessage(w.HorizontalScrollbar(), event)
	}
	if w.ShowVerticalScrollbar() {
		widgetPostMessage(w.VerticalScrollbar(), event)
	}
}

// OnHide forwards the hide event to scrollbars and blurs (Python's _on_hide).
func (w *Widget) OnHide(event *Hide) {
	if w.ShowHorizontalScrollbar() {
		widgetPostMessage(w.HorizontalScrollbar(), event)
	}
	if w.ShowVerticalScrollbar() {
		widgetPostMessage(w.VerticalScrollbar(), event)
	}
	if w.HasFocus() {
		w.Blur()
	}
}

// OnScrollToRegion handles the ScrollToRegion message (Python's
// _on_scroll_to_region).
func (w *Widget) OnScrollToRegion(message *ScrollToRegion) {
	if message == nil {
		return
	}
	w.ScrollToRegion(message.Region, WithScrollAnimate(true))
}

// OnUnmount cleans up when the widget is unmounted (Python's _on_unmount).
func (w *Widget) OnUnmount() {
	w.Uncover()
	if workers := w.Workers(); workers != nil {
		workers.CancelNode(w.outerSelf())
	}
}

// OnPrune closes the message loop when asked to prune (Python's on_prune).
func (w *Widget) OnPrune(event *Prune) {
	w.CloseMessages(false)
}

// MessageLoopExit cleans up the DOM tree when the message loop exits
// (Python's _message_loop_exit).
func (w *Widget) MessageLoopExit() {
	parent := w.ParentDOMNode()
	children := make([]any, 0, w.nodes.Len()+len(w.VirtualDOM()))
	children = append(children, w.Children()...)
	children = append(children, w.VirtualDOM()...)
	for _, child := range children {
		if dn := domNodeOf(child); dn != nil {
			dn.PostMessage(NewPrune())
		}
	}
	for _, child := range children {
		dn := domNodeOf(child)
		if dn == nil {
			continue
		}
		if task := dn.Task(); task != nil {
			<-task
		}
	}
	_ = w.DispatchMessage(NewUnmount())
	if parent != nil && parent.nodes != nil {
		parent.nodes.Remove(w.outerSelf())
	}
	if app := appOf(w.App()); app != nil {
		app.Unregister(w.outerSelf())
	}
	w.MessagePump.Detach()
	if w.arrangementCache != nil {
		w.arrangementCache.Clear()
	}
	if w.nodes != nil {
		w.nodes.Clear()
	}
	w.cacheMu.Lock()
	w.renderCache = WidgetRenderCache{Size: txgeom.Size{}}
	w.cacheMu.Unlock()
	w.clearComponentStyles()
	if w.queryOneCache != nil {
		w.queryOneCache.Clear()
	}
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

// ActionScrollHome scrolls to the home position (Python's action_scroll_home).
func (w *Widget) ActionScrollHome() error {
	if !w.AllowScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollHome(WithScrollXAxis(w.ScrollY() == 0))
	return nil
}

// ActionScrollEnd scrolls to the end (Python's action_scroll_end).
func (w *Widget) ActionScrollEnd() error {
	if !w.AllowScroll() {
		return txbinding.NewSkipAction()
	}
	// Python compares scroll_y (float) with is_vertical_scroll_end (bool),
	// where True == 1.0 and False == 0.0.
	xAxis := w.ScrollY() == 0
	if w.IsVerticalScrollEnd() {
		xAxis = w.ScrollY() == 1
	}
	w.ScrollEnd(WithScrollXAxis(xAxis))
	return nil
}

// ActionScrollLeft scrolls left (Python's action_scroll_left).
func (w *Widget) ActionScrollLeft() error {
	if !w.callAllowHorizontalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollLeft()
	return nil
}

// ActionScrollRight scrolls right (Python's action_scroll_right).
func (w *Widget) ActionScrollRight() error {
	if !w.callAllowHorizontalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollRight()
	return nil
}

// ActionScrollUp scrolls up (Python's action_scroll_up).
func (w *Widget) ActionScrollUp() error {
	if !w.callAllowVerticalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollUp()
	return nil
}

// ActionScrollDown scrolls down (Python's action_scroll_down).
func (w *Widget) ActionScrollDown() error {
	if !w.callAllowVerticalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollDown()
	return nil
}

// ActionPageDown scrolls a page down (Python's action_page_down).
func (w *Widget) ActionPageDown() error {
	if !w.callAllowVerticalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollPageDown()
	return nil
}

// ActionPageUp scrolls a page up (Python's action_page_up).
func (w *Widget) ActionPageUp() error {
	if !w.callAllowVerticalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollPageUp()
	return nil
}

// ActionPageLeft scrolls a page left (Python's action_page_left).
func (w *Widget) ActionPageLeft() error {
	if !w.callAllowHorizontalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollPageLeft()
	return nil
}

// ActionPageRight scrolls a page right (Python's action_page_right).
func (w *Widget) ActionPageRight() error {
	if !w.callAllowHorizontalScroll() {
		return txbinding.NewSkipAction()
	}
	w.ScrollPageRight()
	return nil
}

// ActionNotify creates a notification from an action (Python's action_notify).
func (w *Widget) ActionNotify(message string, args ...any) {
	config := defaultNotifyConfig()
	stringIndex := 0
	for _, arg := range args {
		switch value := arg.(type) {
		case NotifyOption:
			if value != nil {
				value(&config)
			}
		case string:
			if stringIndex == 0 {
				config.title = value
			} else if stringIndex == 1 {
				config.severity = value
			}
			stringIndex++
		case bool:
			config.markup = value
		}
	}
	w.notifyConfig(message, config)
}

// ---------------------------------------------------------------------------
// Messages and lifecycle
// ---------------------------------------------------------------------------

// PostMessage posts a message to this widget (Python's post_message).
func (w *Widget) PostMessage(message any) bool {
	if _, ok := messageItemFromAny(message); !ok {
		typeName := "<class 'NoneType'>"
		if message != nil {
			typeName = fmt.Sprintf("%v", reflect.TypeOf(message))
		}
		panic(fmt.Sprintf("%s is missing expected attributes; did you forget to call super().__init__() in the constructor?", typeName))
	}
	return w.MessagePump.PostMessage(message)
}

// Remove removes the widget from the DOM (Python's remove).
func (w *Widget) Remove() *AwaitRemove {
	app := w.App()
	if app == nil {
		return NewAwaitRemove(nil, nil)
	}
	nodes := []any{w.outerSelf()}
	if a := appOf(app); a != nil {
		if parent := w.ParentNode(); parent != nil {
			return a.Prune(nodes, parent)
		}
		return a.Prune(nodes)
	}
	if provider, ok := app.(interface {
		Prune([]any, any) *AwaitRemove
	}); ok {
		if parent := w.ParentNode(); parent != nil {
			return provider.Prune(nodes, parent)
		}
		return provider.Prune(nodes, nil)
	}
	return NewAwaitRemove(nil, nil)
}

// RemoveChildren removes immediate children of this widget (Python's
// remove_children). selector may be a CSS selector string (default "*"), a
// []any / []*Widget of children, or a reflect.Type.
func (w *Widget) RemoveChildren(selector ...any) *AwaitRemove {
	var selection any = "*"
	if len(selector) > 0 && selector[0] != nil {
		selection = selector[0]
	}
	var toRemove []any
	switch value := selection.(type) {
	case string:
		if value == "*" {
			toRemove = w.Children()
		} else if sets, err := txcss.ParseSelectors(value); err == nil {
			for _, child := range w.Children() {
				if txcss.Match(sets, child) {
					toRemove = append(toRemove, child)
				}
			}
		}
	case []any:
		toRemove = append(toRemove, value...)
	case []*Widget:
		for _, child := range value {
			toRemove = append(toRemove, child)
		}
	case reflect.Type:
		for _, child := range w.Children() {
			if reflect.TypeOf(child) == value {
				toRemove = append(toRemove, child)
			}
		}
	default:
		rv := reflect.ValueOf(selection)
		if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) {
			for index := 0; index < rv.Len(); index++ {
				toRemove = append(toRemove, rv.Index(index).Interface())
			}
		}
	}
	if len(toRemove) == 0 {
		return NewAwaitRemove(nil, nil)
	}
	app := w.App()
	if app == nil {
		return NewAwaitRemove(nil, nil)
	}
	if a := appOf(app); a != nil {
		return a.Prune(toRemove, w.outerSelf())
	}
	if provider, ok := app.(interface {
		Prune([]any, any) *AwaitRemove
	}); ok {
		return provider.Prune(toRemove, w.outerSelf())
	}
	return NewAwaitRemove(nil, nil)
}

// Batch runs fn while holding the widget lock and batching app updates
// (Python's batch async context manager, as a callback).
func (w *Widget) Batch(fn func()) {
	if fn == nil {
		return
	}
	run := fn
	if w.lock != nil {
		run = func() { w.lock.WithLock(fn) }
	}
	if app := appOf(w.App()); app != nil {
		app.Batch(run)
		return
	}
	run()
}

// widgetRepr formats a value like Python's repr for error messages.
func widgetRepr(value any) string {
	if value == nil {
		return "None"
	}
	if text, ok := value.(string); ok {
		return txpycompat.StrRepr(text)
	}
	return fmt.Sprintf("%v", value)
}

// widgetSetScrollbarPosition updates the position of a scrollbar widget
// (Python's `scrollbar.position = new_scroll_y`).
func widgetSetScrollbarPosition(scrollbar any, value float64) {
	if scrollbar == nil {
		return
	}
	if sb, ok := scrollbar.(*ScrollBar); ok && sb != nil {
		_ = sb.SetPosition(value)
		return
	}
	layoutWidgetSetScrollbarPosition(scrollbar, value)
}

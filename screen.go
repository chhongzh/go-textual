package textual

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"sync"

	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txkeys "github.com/chhongzh/go-textualize/keys"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txselection "github.com/chhongzh/go-textualize/selection"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// UpdatePeriod is the maximum rate at which a screen updates: Python's
// UPDATE_PERIOD = 1 / constants.MAX_FPS.
var UpdatePeriod = 1.0 / float64(MaxFPS)

// ScreenDefaultCSS is Screen.DEFAULT_CSS (Python textual/screen.py).
const ScreenDefaultCSS = `
    Screen {
        layout: vertical;
        overflow-y: auto;
        background: $background;        
        
        &:inline {
            height: auto;
            min-height: 1;
            border-top: tall $background;
            border-bottom: tall $background;
        }
        & > .screen--selection {
            background: $screen-selection-background;
            color: $screen-selection-foreground;           
        }
        &:ansi {
            background: ansi_default;
            color: ansi_default;
            &.-screen-suspended {
                text-style: dim;
                ScrollBar {
                    text-style: not dim;
                }
            }
            &:inline {
                border-top: tall $ansi-background;
                border-bottom: tall $ansi-background;
            }
        }
    }
    
    `

// ModalScreenDefaultCSS is ModalScreen.DEFAULT_CSS.
const ModalScreenDefaultCSS = `
    ModalScreen {
        layout: vertical;
        overflow-y: auto;
        background: $background 60%;
        &:ansi {
            background: transparent;                   
        }
    }
    `

// ---------------------------------------------------------------------------
// Supporting types
// ---------------------------------------------------------------------------

// HoverWidgets is the result of Screen.GetHoverWidgetsAt (Python's
// HoverWidgets NamedTuple).
type HoverWidgets struct {
	// MouseOver is the widget and region directly under the mouse.
	MouseOver WidgetRegion
	// HoverOver is the widget with a hover style under the mouse, or nil.
	HoverOver *WidgetRegion
}

// Widgets returns just the widgets (Python's HoverWidgets.widgets).
func (h HoverWidgets) Widgets() (any, any) {
	var hover any
	if h.HoverOver != nil {
		hover = h.HoverOver.Widget
	}
	return h.MouseOver.Widget, hover
}

// MouseOverWidget returns the widget directly under the mouse.
func (h HoverWidgets) MouseOverWidget() any { return h.MouseOver.Widget }

// HoverOverWidget returns the widget with a hover style, or nil.
func (h HoverWidgets) HoverOverWidget() any {
	if h.HoverOver == nil {
		return nil
	}
	return h.HoverOver.Widget
}

// ResultCallback holds the details of a callback passed to App.push_screen
// (Python's ResultCallback).
type ResultCallback struct {
	// Requester is the object in the DOM that requested the callback.
	Requester any
	// Callback receives the screen's dismiss result (may be nil).
	Callback func(any)
	// Future is a future for the result (may be nil). Supported types are a
	// chan any, a value implementing SetResult(any), or a func(any).
	Future any
}

// Call invokes the callback with the given result (Python's
// ResultCallback.__call__).
func (r *ResultCallback) Call(result any) {
	if r == nil {
		return
	}
	if r.Future != nil {
		screenResolveFuture(r.Future, result)
	}
	if r.Requester != nil && r.Callback != nil {
		if pump := screenPumpOf(r.Requester); pump != nil {
			callback := r.Callback
			resultValue := result
			pump.CallNext(func() { callback(resultValue) })
		}
	}
	r.Callback = nil
}

// screenResolveFuture resolves a future-like value with result.
func screenResolveFuture(future any, result any) {
	switch f := future.(type) {
	case interface{ SetResult(any) }:
		f.SetResult(result)
	case interface{ SetResult(any) error }:
		_ = f.SetResult(result)
	case chan any:
		select {
		case f <- result:
		default:
		}
	case func(any):
		f(result)
	case func(any) error:
		_ = f(result)
	}
}

// screenPumpOf returns the MessagePump of a node, if any.
func screenPumpOf(value any) *MessagePump {
	if value == nil {
		return nil
	}
	if pump, ok := value.(*MessagePump); ok {
		return pump
	}
	if dn := domNodeOf(value); dn != nil {
		return &dn.MessagePump
	}
	return nil
}

// ScreenBreakpoint is a (dimension, class name) breakpoint pair (Python's
// `tuple[int, str]` in HORIZONTAL_BREAKPOINTS / VERTICAL_BREAKPOINTS).
//
// The type is named ScreenBreakpoint to avoid clashing with App's breakpoint
// type; app breakpoints are converted by reflection.
type ScreenBreakpoint struct {
	// Dimension is the size in cells.
	Dimension int
	// ClassName is the class added when the breakpoint matches.
	ClassName string
}

// NewScreenBreakpoint creates a ScreenBreakpoint.
func NewScreenBreakpoint(dimension int, className string) ScreenBreakpoint {
	return ScreenBreakpoint{Dimension: dimension, ClassName: className}
}

// ScreenBinding is one entry of a screen's binding chain (Python's
// `tuple[DOMNode, BindingsMap]`).
type ScreenBinding struct {
	// Node is the namespace node (screen, widget or app).
	Node any
	// Bindings is a copy of the node's bindings.
	Bindings *txbinding.BindingsMap
}

// ScreenClassConfig is the optional class-level configuration of a Screen,
// mirroring the class variables of Python's Screen. It may be supplied with
// RegisterScreenClass (methods named DOM* take precedence).
type ScreenClassConfig struct {
	Title                 *string
	SubTitle              *string
	AutoFocus             *string
	CSS                   *string
	CSSPath               any
	HorizontalBreakpoints []ScreenBreakpoint
	VerticalBreakpoints   []ScreenBreakpoint
	Commands              []any
	AllowInMaximizedView  *string
	EscapeToMinimize      *bool
	DefaultCSS            *string
	Bindings              []txbinding.BindingType
	Modal                 *bool
	InheritCSS            *bool
}

var (
	screenClassRegistryMu sync.RWMutex
	screenClassRegistry   = map[reflect.Type]ScreenClassConfig{}
)

// RegisterScreenClass registers class-level configuration for a screen type.
//
// prototype may be a pointer to (or value of) a struct embedding Screen, or a
// reflect.Type. Registering a type replaces any previous configuration.
//
// DefaultCSS, Bindings and InheritCSS are also mirrored into the DOM node
// class registry (see RegisterDOMNodeClass) because the DOM class-variable
// lookup reads those three from there. Existing DOM node configuration for
// the type is preserved.
func RegisterScreenClass(prototype any, config ScreenClassConfig) {
	if prototype == nil {
		return
	}
	var nodeType reflect.Type
	switch value := prototype.(type) {
	case reflect.Type:
		nodeType = value
	default:
		nodeType = reflect.TypeOf(prototype)
	}
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return
	}
	screenClassRegistryMu.Lock()
	screenClassRegistry[nodeType] = config
	screenClassRegistryMu.Unlock()

	if config.DefaultCSS != nil || config.Bindings != nil || config.InheritCSS != nil {
		domConfig, _ := LookupDOMNodeClass(nodeType)
		if config.DefaultCSS != nil {
			css := *config.DefaultCSS
			domConfig.DefaultCSS = &css
		}
		if config.Bindings != nil {
			domConfig.Bindings = append([]txbinding.BindingType(nil), config.Bindings...)
		}
		if config.InheritCSS != nil {
			inherit := *config.InheritCSS
			domConfig.InheritCSS = &inherit
		}
		RegisterDOMNodeClass(nodeType, domConfig)
	}
}

func screenLookupClassConfig(nodeType reflect.Type) (ScreenClassConfig, bool) {
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return ScreenClassConfig{}, false
	}
	screenClassRegistryMu.RLock()
	config, ok := screenClassRegistry[nodeType]
	screenClassRegistryMu.RUnlock()
	return config, ok
}

// screenClassRegistryEntry returns the registered config of a class-chain
// node.
func screenClassRegistryEntry(node typeNode) (ScreenClassConfig, bool) {
	return screenLookupClassConfig(node.typ)
}

// screenErrorFactory builds the error raised when a Screen.Dismiss is awaited
// from the screen's own message handler (Python: textual.app.ScreenError).
var screenErrorFactory = func(message string) error { return NewScreenError(message) }

// screenTooltipFactory creates the internal tooltip widget with id
// "textual-tooltip" (Python's Tooltip). widgets_tooltip.go wires this.
var screenTooltipFactory = func() any { return nil }

// screenToastRackFactory creates the internal toast rack widget with id
// "textual-toastrack" (Python's ToastRack). widgets_toast.go wires this.
var screenToastRackFactory = func() any { return nil }

// ScreenVisibleStack returns the stack of visible screens used by
// Screen.Render (Python's visible_screen_stack context variable). The
// compositor may replace it.
var ScreenVisibleStack = func() []any { return nil }

// ---------------------------------------------------------------------------
// Screen
// ---------------------------------------------------------------------------

// Screen is the base class for screens (Python's Screen).
type Screen struct {
	Widget

	// ---- Class configuration (Python class variables) ----
	//
	// These fields are defaults used when the concrete type does not declare a
	// DOM* method. Nil pointers mean Python's None.

	// AutoFocus is a selector for the widget to focus automatically
	// (Python AUTO_FOCUS). Nil inherits App.AUTO_FOCUS; "" disables auto focus.
	AutoFocus *string
	// CSS is inline CSS (Python CSS).
	CSS string
	// CSSPath is one or more CSS files (Python CSS_PATH).
	CSSPath any
	// HorizontalBreakpoints overrides App.HORIZONTAL_BREAKPOINTS when non-nil.
	HorizontalBreakpoints []ScreenBreakpoint
	// VerticalBreakpoints overrides App.VERTICAL_BREAKPOINTS when non-nil.
	VerticalBreakpoints []ScreenBreakpoint
	// Commands are command providers used by the command palette (Python
	// COMMANDS).
	Commands []any
	// AllowInMaximizedView is a selector for widgets displayed in the
	// maximized view (Python ALLOW_IN_MAXIMIZED_VIEW).
	AllowInMaximizedView *string
	// EscapeToMinimize controls whether escape minimizes (Python
	// ESCAPE_TO_MINIMIZE).
	EscapeToMinimize *bool

	// ---- Reactive state ----
	//
	// Set Focused with SetFocus, Maximized with SetMaximized and Selections
	// with SetSelections so that watchers run.

	// Focused is the focused widget, or nil (Python focused).
	Focused any
	// StackUpdates is incremented when the screen is resumed or suspended
	// (Python stack_updates).
	StackUpdates int
	// Title overrides the app title (Python title: str | None; nil or string).
	Title any
	// SubTitle overrides the app sub-title (Python sub_title: str | None; nil
	// or string).
	SubTitle any
	// Maximized is the currently maximized widget, or nil (Python maximized).
	Maximized any
	// Selections maps widgets to their selected ranges (Python selections).
	Selections map[any]txselection.Selection
	// Selecting indicates mouse selection is in progress (Python _selecting).
	Selecting bool
	// SelectState is the current select state, if selecting (Python
	// _select_state).
	SelectState *txselection.SelectState
	// MouseDownOffset is the last mouse down screen offset, or nil (Python
	// _mouse_down_offset).
	MouseDownOffset *txgeom.Offset
	// PointerShape is the current mouse pointer shape (Python _pointer_shape).
	PointerShape txcsstypes.PointerShape

	// CSSPaths are the CSS paths resolved relative to this screen (Python
	// css_path).
	CSSPaths []string
	// CSSUpdateCount tracks updates to CSS (Python _css_update_count).
	CSSUpdateCount int
	// LayoutWidgets maps widgets whose layout may have changed (Python
	// _layout_widgets).
	LayoutWidgets map[any]map[any]struct{}

	// ScreenLayoutRefreshSignal is published when the screen's layout is
	// refreshed (Python screen_layout_refresh_signal).
	ScreenLayoutRefreshSignal *txreactive.Signal[any]
	// BindingsUpdatedSignal is published when bindings are refreshed (Python
	// bindings_updated_signal).
	BindingsUpdatedSignal *txreactive.Signal[any]
	// TextSelectionStartedSignal is published when text selection starts
	// (Python text_selection_started_signal).
	TextSelectionStartedSignal *txreactive.Signal[any]

	// ---- Internal state ----

	modal bool

	compositor       screenCompositor
	updateTimer      *Timer
	callbacks        []screenCallback
	resultCallbacks  []*ResultCallback
	tooltipWidgetRef any
	tooltipTimer     *Timer
	selectionOrder   []any
	autoScrollTimer  *Timer
	arrangeCache     *txpycompat.FIFOCache[screenArrangeKey, DockArrangeResult]
	dirtyWidgets     map[any]struct{}
	screenMu         sync.Mutex
}

// screenCallback is a callback scheduled to run after the screen is repainted
// (Python's `_callbacks` entry `(callback, message_pump)`).
type screenCallback struct {
	callback func() error
	sender   *MessagePump
}

// screenArrangeKey is the cache key of Screen.Arrange.
type screenArrangeKey struct {
	size      txgeom.Size
	updates   int
	maximized *DOMNode
}

// screenCompositor is the subset of the compositor used by Screen. The real
// Compositor (compositor.go) is adapted to this interface by
// screenCompositorFactory; a built-in fallback is used until it is wired.
type screenCompositor interface {
	Clear()
	UpdateWidgets(widgets map[any]struct{})
	Reflow(parent any, size txgeom.Size) (screenReflowResult, error)
	ReflowVisible(parent any, size txgeom.Size) (map[any]struct{}, error)
	Layers() []screenLayer
	GetOffset(widget any) txgeom.Offset
	GetWidgetAt(x, y int) (any, txgeom.Region, error)
	GetWidgetsAt(x, y int) []WidgetRegion
	GetStyleAt(x, y int) richstyle.Style
	GetWidgetAndOffsetAt(x, y int) (any, *txgeom.Offset)
	FindWidget(widget any) (txgeom.MapGeometry, error)
	Contains(widget any) bool
	VisibleWidgets() map[any]struct{}
	DirtyRegions() []txgeom.Region
	ClearDirtyRegions()
	RenderUpdate(screenStack []any) any
	RenderInline(size txgeom.Size, screenStack []any, clearScreen bool) any
}

// screenReflowResult is the result of a compositor reflow (Python's
// ReflowResult).
type screenReflowResult struct {
	Hidden  map[any]struct{}
	Shown   map[any]struct{}
	Resized map[any]struct{}
}

// screenLayer is one entry of the compositor's layers list.
type screenLayer struct {
	Widget        any
	Region        txgeom.Region
	Order         []txgeom.PaintOrder
	Clip          txgeom.Region
	VirtualSize   txgeom.Size
	ContainerSize txgeom.Size
	VirtualRegion txgeom.Region
	DockGutter    txgeom.Spacing
}

// screenCompositorFactory creates the compositor for a new Screen.
var screenCompositorFactory = func() screenCompositor {
	return &screenCompositorAdapter{Compositor: NewCompositor()}
}

// NewScreen creates a Screen (Python's Screen(name=None, id=None, classes=None)).
func NewScreen(options ...WidgetOption) *Screen {
	screen := &Screen{}
	screen.Init(screen, options...)
	return screen
}

// NewScreenChecked creates a Screen, returning an error for invalid
// identifiers instead of panicking.
func NewScreenChecked(options ...WidgetOption) (*Screen, error) {
	if _, err := NewWidgetChecked(options...); err != nil {
		return nil, err
	}
	return NewScreen(options...), nil
}

// Init initializes the embedded Screen for a type that embeds Screen.
func (s *Screen) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.Widget.Init(owner, options...)
	s.modal = s.classModal()
	s.compositor = screenCompositorFactory()
	s.dirtyWidgets = map[any]struct{}{}
	s.callbacks = nil
	s.resultCallbacks = nil
	s.selectionOrder = nil
	s.selectionsInit()
	s.updateTimer = nil
	s.tooltipWidgetRef = nil
	s.tooltipTimer = nil
	s.autoScrollTimer = nil
	s.arrangeCache = txpycompat.NewFIFOCache[screenArrangeKey, DockArrangeResult](4)
	s.LayoutWidgets = map[any]map[any]struct{}{}
	s.CSSUpdateCount = -1
	s.PointerShape = txcsstypes.PointerShapeDefault
	s.StackUpdates = 0
	s.Focused = nil
	s.Maximized = nil
	s.Selecting = false
	s.SelectState = nil
	s.MouseDownOffset = nil
	s.initCSSPaths()
	s.Title = s.classTitle()
	s.SubTitle = s.classSubTitle()
	if s.CSS == "" {
		if css, ok := s.classCSS(); ok {
			s.CSS = css
		}
	}
	if s.Commands == nil {
		if value, ok := s.classCommands(); ok && value != nil {
			s.Commands = value
		}
	}
	if s.EscapeToMinimize == nil {
		if value, ok := s.classEscapeToMinimize(); ok && value != nil {
			flag := *value
			s.EscapeToMinimize = &flag
		}
	}
	if s.AllowInMaximizedView == nil {
		if value, ok := s.classAllowInMaximizedView(); ok && value != nil {
			selector := *value
			s.AllowInMaximizedView = &selector
		}
	}
	s.ScreenLayoutRefreshSignal = txreactive.NewSignal[any](s, "layout-refresh")
	s.BindingsUpdatedSignal = txreactive.NewSignal[any](s, "bindings_updated")
	s.TextSelectionStartedSignal = txreactive.NewSignal[any](s, "selection_started")
}

func (s *Screen) selectionsInit() {
	if s.Selections == nil {
		s.Selections = map[any]txselection.Selection{}
	}
}

// IsScreen reports that this node is a Screen (used by DOMNode.Screen and CSS
// matching).
func (s *Screen) IsScreen() bool { return true }

// ScreenBase returns the base *Screen. It lets App helpers and Pilot reach the
// embedded Screen of any user screen type without reflection.
func (s *Screen) ScreenBase() *Screen { return s }

// DOMDefaultCSS returns Screen.DEFAULT_CSS.
func (s *Screen) DOMDefaultCSS() string { return ScreenDefaultCSS }

// DOMComponentClasses returns Screen.COMPONENT_CLASSES.
func (s *Screen) DOMComponentClasses() []string {
	return []string{"screen--selection"}
}

// DOMBindings returns Screen.BINDINGS.
func (s *Screen) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("tab", "app.focus_next", txbinding.WithBindingDescription("Focus Next"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("shift+tab", "app.focus_previous", txbinding.WithBindingDescription("Focus Previous"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+c,super+c", "screen.copy_text", txbinding.WithBindingDescription("Copy selected text"), txbinding.WithBindingShow(false)),
	}
}

// self returns the outer screen object (the concrete type embedding Screen).
func (s *Screen) self() any {
	return s.outerSelf()
}

// ---------------------------------------------------------------------------
// Class-level configuration resolution
// ---------------------------------------------------------------------------

// screenClassNodes returns the class chain used to resolve class variables,
// most derived first.
func (s *Screen) screenClassNodes() []typeNode {
	chain := domFullClassChain(s.self())
	nodes := make([]typeNode, 0, len(chain))
	for _, node := range chain {
		if isMessagePumpType(node.typ) || domIsBaseDOMNodeType(node.typ) {
			continue
		}
		if domDerefType(node.typ) == widgetStructType {
			break
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// Screen class option providers. Each option is a typed method on the
// concrete screen type (DOMTitle, DOMCSS, DOMModal, ...) or registered in the
// ScreenClassConfig registry.

type domTitlePtrProvider interface{ DOMTitle() *string }
type domTitleStringProvider interface{ DOMTitle() string }
type domSubTitlePtrProvider interface{ DOMSubTitle() *string }
type domSubTitleStringProvider interface{ DOMSubTitle() string }
type domAutoFocusPtrProvider interface{ DOMAutoFocus() *string }
type domAutoFocusStringProvider interface{ DOMAutoFocus() string }
type domAllowInMaximizedViewPtrProvider interface{ DOMAllowInMaximizedView() *string }
type domAllowInMaximizedViewStringProvider interface{ DOMAllowInMaximizedView() string }
type domCSSProvider interface{ DOMCSS() string }
type domCSSPathProvider interface{ DOMCSSPath() any }
type domCommandsProvider interface{ DOMCommands() []any }
type domHorizontalBreakpointsProvider interface{ DOMHorizontalBreakpoints() []ScreenBreakpoint }
type domVerticalBreakpointsProvider interface{ DOMVerticalBreakpoints() []ScreenBreakpoint }
type domEscapeToMinimizeBoolPtrProvider interface{ DOMEscapeToMinimize() *bool }
type domEscapeToMinimizeBoolProvider interface{ DOMEscapeToMinimize() bool }
type domModalBoolPtrProvider interface{ DOMModal() *bool }
type domModalBoolProvider interface{ DOMModal() bool }

// screenClassOptionalString resolves an Optional[str] class variable across
// the screen's class chain. The second result reports whether the class
// declared the attribute (a declared nil means an explicit None).
func screenClassOptionalString[Tp any, Ts any](
	s *Screen,
	fromPtr func(Tp) *string,
	fromString func(Ts) string,
	registry func(ScreenClassConfig) *string,
) (*string, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && registry != nil {
			if value := registry(config); value != nil {
				copied := *value
				return &copied, true
			}
		}
		if provider, ok := domNodeProvider[Tp](node); ok {
			if value := fromPtr(provider); value != nil {
				copied := *value
				return &copied, true
			}
			return nil, true
		}
		if provider, ok := domNodeProvider[Ts](node); ok {
			value := fromString(provider)
			return &value, true
		}
	}
	return nil, false
}

// screenClassOptionalBool resolves an Optional[bool] class variable across
// the screen's class chain.
func screenClassOptionalBool[Tp any, Ts any](
	s *Screen,
	fromPtr func(Tp) *bool,
	fromBool func(Ts) bool,
	registry func(ScreenClassConfig) *bool,
) (*bool, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && registry != nil {
			if value := registry(config); value != nil {
				copied := *value
				return &copied, true
			}
		}
		if provider, ok := domNodeProvider[Tp](node); ok {
			if value := fromPtr(provider); value != nil {
				copied := *value
				return &copied, true
			}
			return nil, true
		}
		if provider, ok := domNodeProvider[Ts](node); ok {
			value := fromBool(provider)
			return &value, true
		}
	}
	return nil, false
}

// classTitle resolves Python Screen.TITLE.
func (s *Screen) classTitle() any {
	value, ok := screenClassOptionalString(s,
		func(p domTitlePtrProvider) *string { return p.DOMTitle() },
		func(p domTitleStringProvider) string { return p.DOMTitle() },
		func(c ScreenClassConfig) *string { return c.Title },
	)
	if ok && value != nil {
		return *value
	}
	return nil
}

// classSubTitle resolves Python Screen.SUB_TITLE.
func (s *Screen) classSubTitle() any {
	value, ok := screenClassOptionalString(s,
		func(p domSubTitlePtrProvider) *string { return p.DOMSubTitle() },
		func(p domSubTitleStringProvider) string { return p.DOMSubTitle() },
		func(c ScreenClassConfig) *string { return c.SubTitle },
	)
	if ok && value != nil {
		return *value
	}
	return nil
}

// classAutoFocus resolves Python Screen.AUTO_FOCUS.
func (s *Screen) classAutoFocus() (*string, bool) {
	return screenClassOptionalString(s,
		func(p domAutoFocusPtrProvider) *string { return p.DOMAutoFocus() },
		func(p domAutoFocusStringProvider) string { return p.DOMAutoFocus() },
		func(c ScreenClassConfig) *string { return c.AutoFocus },
	)
}

// classAllowInMaximizedView resolves Python Screen.ALLOW_IN_MAXIMIZED_VIEW.
func (s *Screen) classAllowInMaximizedView() (*string, bool) {
	return screenClassOptionalString(s,
		func(p domAllowInMaximizedViewPtrProvider) *string { return p.DOMAllowInMaximizedView() },
		func(p domAllowInMaximizedViewStringProvider) string { return p.DOMAllowInMaximizedView() },
		func(c ScreenClassConfig) *string { return c.AllowInMaximizedView },
	)
}

// classCSS resolves Python Screen.CSS.
func (s *Screen) classCSS() (string, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && config.CSS != nil {
			return *config.CSS, true
		}
		if provider, ok := domNodeProvider[domCSSProvider](node); ok {
			return provider.DOMCSS(), true
		}
	}
	return "", false
}

// classCSSPath resolves Python Screen.CSS_PATH.
func (s *Screen) classCSSPath() (any, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && config.CSSPath != nil {
			return config.CSSPath, true
		}
		if provider, ok := domNodeProvider[domCSSPathProvider](node); ok {
			return provider.DOMCSSPath(), true
		}
	}
	return nil, false
}

// classCommands resolves Python Screen.COMMANDS.
func (s *Screen) classCommands() ([]any, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && config.Commands != nil {
			return append([]any(nil), config.Commands...), true
		}
		if provider, ok := domNodeProvider[domCommandsProvider](node); ok {
			return provider.DOMCommands(), true
		}
	}
	return nil, false
}

// classHorizontalBreakpoints resolves HORIZONTAL_BREAKPOINTS for a screen.
func (s *Screen) classHorizontalBreakpoints() ([]ScreenBreakpoint, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && config.HorizontalBreakpoints != nil {
			return append([]ScreenBreakpoint(nil), config.HorizontalBreakpoints...), true
		}
		if provider, ok := domNodeProvider[domHorizontalBreakpointsProvider](node); ok {
			return provider.DOMHorizontalBreakpoints(), true
		}
	}
	return nil, false
}

// classVerticalBreakpoints resolves VERTICAL_BREAKPOINTS for a screen.
func (s *Screen) classVerticalBreakpoints() ([]ScreenBreakpoint, bool) {
	for _, node := range s.screenClassNodes() {
		if config, ok := screenClassRegistryEntry(node); ok && config.VerticalBreakpoints != nil {
			return append([]ScreenBreakpoint(nil), config.VerticalBreakpoints...), true
		}
		if provider, ok := domNodeProvider[domVerticalBreakpointsProvider](node); ok {
			return provider.DOMVerticalBreakpoints(), true
		}
	}
	return nil, false
}

// classModal resolves Python Screen.MODAL.
func (s *Screen) classModal() bool {
	value, ok := screenClassOptionalBool(s,
		func(p domModalBoolPtrProvider) *bool { return p.DOMModal() },
		func(p domModalBoolProvider) bool { return p.DOMModal() },
		func(c ScreenClassConfig) *bool { return c.Modal },
	)
	return ok && value != nil && *value
}

// classEscapeToMinimize resolves Python Screen.ESCAPE_TO_MINIMIZE.
func (s *Screen) classEscapeToMinimize() (*bool, bool) {
	return screenClassOptionalBool(s,
		func(p domEscapeToMinimizeBoolPtrProvider) *bool { return p.DOMEscapeToMinimize() },
		func(p domEscapeToMinimizeBoolProvider) bool { return p.DOMEscapeToMinimize() },
		func(c ScreenClassConfig) *bool { return c.EscapeToMinimize },
	)
}

func (s *Screen) initCSSPaths() {
	paths := []string{}
	cssPath := s.CSSPath
	declared := cssPath != nil
	if !declared {
		if value, ok := s.classCSSPath(); ok && value != nil {
			cssPath = value
			declared = true
		}
	}
	if declared && cssPath != nil {
		list, err := CSSPathTypeAsList(cssPath)
		if err == nil {
			for _, path := range list {
				if rel, err := MakePathObjectRelative(path, s.self()); err == nil {
					paths = append(paths, rel)
				} else {
					paths = append(paths, path)
				}
			}
		}
	}
	s.CSSPaths = paths
}

// ---------------------------------------------------------------------------
// Properties
// ---------------------------------------------------------------------------

// IsModal reports whether the screen is modal (Python Screen.is_modal).
func (s *Screen) IsModal() bool { return s.modal }

// IsCurrent reports whether the screen is current (i.e. visible to the user).
func (s *Screen) IsCurrent() bool {
	if screenSameWidget(s.safeAppScreen(), s.self()) {
		return true
	}
	for _, bg := range layoutAppBackgroundScreens(s.appAny()) {
		if screenSameWidget(bg, s.self()) {
			return true
		}
	}
	return false
}

// IsActive reports whether the screen is active (visible and top of the
// stack).
func (s *Screen) IsActive() bool {
	return screenSameWidget(s.safeAppScreen(), s.self())
}

// AllowSelect reports whether this widget permits text selection.
// IsSelecting reports whether a mouse selection is in progress (Python's
// _selecting).
func (s *Screen) IsSelecting() bool { return s != nil && s.Selecting }

func (s *Screen) AllowSelect() bool {
	if a := appOf(s.appAny()); a != nil {
		return a.AllowSelect()
	}
	return true
}

// Size returns the size of the screen: the app size minus the screen's gutter
// (Python Screen.size).
func (s *Screen) Size() txgeom.Size {
	size := s.appSize()
	if styles := s.Styles(); styles != nil {
		width, height := styles.Gutter().Totals()
		size = txgeom.Size{Width: size.Width - width, Height: size.Height - height}
	}
	return size
}

// Layers returns the screen layers, including the internal layers (Python
// Screen.layers).
func (s *Screen) Layers() []string {
	layers := append([]string(nil), s.widgetLayers()...)
	extras := []string{"_loading"}
	if !screenAppDisableNotifications(s.appAny()) {
		extras = append(extras, "_toastrack")
	}
	if !screenAppDisableTooltips(s.appAny()) {
		extras = append(extras, "_tooltips")
	}
	return append(layers, extras...)
}

// widgetLayers implements Widget.layers (Python's super().layers).
func (s *Screen) widgetLayers() []string {
	layers := []string{ButtonVariantDefault}
	for _, node := range s.AncestorsWithSelf() {
		if widgetOf(node) == nil {
			break
		}
		if styles := layoutWidgetStyles(node); styles != nil && styles.HasRule("layers") {
			if value := styles.Layers(); len(value) > 0 {
				layers = value
			}
		}
	}
	return layers
}

// LayoutWidgetsFor returns the set of widgets whose layout may have changed
// for parent (used by StreamLayout). It is nil-safe.
func (s *Screen) LayoutWidgetsFor(parent any) map[any]struct{} {
	if s.LayoutWidgets == nil {
		return map[any]struct{}{}
	}
	return s.LayoutWidgets[parent]
}

// GetLoadingWidget returns a widget to display a loading indicator (deferred
// to App.GetLoadingWidget).
func (s *Screen) GetLoadingWidget() any {
	if app := appOf(s.appAny()); app != nil {
		return app.GetLoadingWidget()
	}
	return nil
}

// updateTimerRef returns (creating it on first use) the update timer.
func (s *Screen) updateTimerRef() *Timer {
	if s.updateTimer == nil {
		s.updateTimer = s.SetInterval(
			UpdatePeriod,
			func() { s.OnTimerUpdate() },
			WithTimerName("screen_update"),
			WithTimerPause(true),
		)
	}
	return s.updateTimer
}

// ---------------------------------------------------------------------------
// Signals / watchers
// ---------------------------------------------------------------------------

// RefreshBindings requests a refresh of bindings (Python refresh_bindings).
func (s *Screen) RefreshBindings() {
	if s.BindingsUpdatedSignal != nil {
		s.BindingsUpdatedSignal.Publish(s.self())
	}
}

// watchFocused implements _watch_focused.
func (s *Screen) watchFocused() { s.RefreshBindings() }

// watchStackUpdates implements _watch_stack_updates.
func (s *Screen) watchStackUpdates() { s.RefreshBindings() }

// SetSelections sets the selections and notifies widgets (Python's
// `selections` watcher). order optionally preserves widget order for
// GetSelectedText.
func (s *Screen) SetSelections(selections map[any]txselection.Selection) {
	s.assignSelections(selections, nil)
}

func (s *Screen) assignSelections(selections map[any]txselection.Selection, order []any) {
	if selections == nil {
		selections = map[any]txselection.Selection{}
	}
	old := s.Selections
	s.Selections = selections
	if order != nil {
		s.selectionOrder = append([]any(nil), order...)
	} else {
		s.selectionOrder = screenOrderedSelectionKeys(selections, old)
	}
	seen := map[any]struct{}{}
	for widget := range old {
		seen[widget] = struct{}{}
	}
	for widget := range selections {
		seen[widget] = struct{}{}
	}
	for widget := range seen {
		var selection *txselection.Selection
		if value, ok := selections[widget]; ok {
			copied := value
			selection = &copied
		}
		screenSelectionUpdated(widget, selection)
	}
}

// screenOrderedSelectionKeys returns widget keys in a stable order, keeping
// the previous order where possible.
func screenOrderedSelectionKeys(selections, _ map[any]txselection.Selection) []any {
	keys := make([]any, 0, len(selections))
	seen := map[any]struct{}{}
	orderKey := func(widget any) (int, int) {
		region := layoutWidgetRegion(widget)
		return region.Y, region.X
	}
	sorted := make([]any, 0, len(selections))
	for widget := range selections {
		sorted = append(sorted, widget)
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		yi, xi := orderKey(sorted[i])
		yj, xj := orderKey(sorted[j])
		if yi != yj {
			return yi < yj
		}
		return xi < xj
	})
	for _, widget := range sorted {
		if _, ok := seen[widget]; !ok {
			seen[widget] = struct{}{}
			keys = append(keys, widget)
		}
	}
	return keys
}

// screenSelectionUpdated calls widget.selection_updated(selection).
func screenSelectionUpdated(widget any, selection *txselection.Selection) {
	w := widgetOf(widget)
	if w == nil {
		return
	}
	if hook, ok := domOverride[interface{ SelectionUpdated(*txselection.Selection) }](widget); ok {
		hook.SelectionUpdated(selection)
		return
	}
	var value txselection.Selection
	if selection != nil {
		value = *selection
	}
	if hook, ok := domOverride[interface{ SelectionUpdated(txselection.Selection) }](widget); ok {
		hook.SelectionUpdated(value)
		return
	}
	w.SelectionUpdated(selection)
}

// SetMaximized sets the maximized widget and updates the related CSS classes
// (Python's `maximized` watcher).
func (s *Screen) SetMaximized(widget any) {
	previous := s.Maximized
	s.Maximized = widget
	_ = s.SetClass(widget != nil, "-maximized-view")
	if previous != nil {
		screenRemoveClass(previous, "-maximized")
	}
	if widget != nil {
		screenAddClass(widget, "-maximized")
	}
}

// setPointerShape updates the pointer shape and notifies the app.
func (s *Screen) setPointerShape(shape txcsstypes.PointerShape) {
	s.PointerShape = shape
	screenAppSetPointerShape(s.appAny(), shape)
}

// ---------------------------------------------------------------------------
// Binding chain / active bindings
// ---------------------------------------------------------------------------

// BindingChain returns the binding chain from this screen (Python
// _binding_chain).
func (s *Screen) BindingChain() []ScreenBinding {
	focused := s.Focused
	if focused != nil && layoutWidgetLoading(focused) {
		focused = nil
	}
	var namespaceBindings []ScreenBinding
	if focused == nil {
		namespaceBindings = []ScreenBinding{
			{Node: s.self(), Bindings: s.Bindings().Copy()},
			{Node: s.appAny(), Bindings: screenAppBindings(s.appAny())},
		}
	} else {
		for _, node := range screenAncestorsWithSelf(focused) {
			var bindings *txbinding.BindingsMap
			if dn := domNodeOf(node); dn != nil {
				bindings = dn.Bindings()
			} else {
				continue
			}
			namespaceBindings = append(namespaceBindings, ScreenBinding{
				Node:     node,
				Bindings: bindings.Copy(),
			})
		}
	}

	// Filter out bindings that could be captured by widgets (such as Input or
	// TextArea).
	filterNamespaces := make([]any, 0, len(namespaceBindings))
	for _, namespace := range namespaceBindings {
		for _, filterNamespace := range filterNamespaces {
			for _, key := range namespace.Bindings.Keys() {
				var character *string
				if ch, ok := txkeys.KeyToCharacter(key); ok {
					copied := ch
					character = &copied
				}
				if screenCheckConsumeKey(filterNamespace, key, character) {
					delete(namespace.Bindings.KeyToBindings, key)
				}
			}
		}
		filterNamespaces = append(filterNamespaces, namespace.Node)
	}

	keymap := screenAppKeymap(s.appAny())
	if len(keymap) > 0 {
		for _, namespace := range namespaceBindings {
			result := namespace.Bindings.ApplyKeymap(keymap)
			if len(result.ClashedBindings) > 0 {
				screenAppHandleBindingsClash(s.appAny(), result.ClashedBindings, namespace.Node)
			}
		}
	}
	return namespaceBindings
}

// screenCheckConsumeKey calls node.check_consume_key(key, character).
func screenCheckConsumeKey(node any, key string, character *string) bool {
	if node == nil {
		return false
	}
	if hook, ok := domOverride[interface {
		CheckConsumeKey(string, *string) bool
	}](node); ok {
		return hook.CheckConsumeKey(key, character)
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.CheckConsumeKey(key, character)
	}
	return false
}

// ModalBindingChain returns the binding chain, ignoring everything before the
// last modal (Python _modal_binding_chain).
func (s *Screen) ModalBindingChain() []ScreenBinding {
	chain := s.BindingChain()
	for index, entry := range chain {
		if screenNodeIsModal(entry.Node) {
			return chain[:index+1]
		}
	}
	return chain
}

// ActiveBindings returns the currently active bindings for this screen
// (Python active_bindings).
func (s *Screen) ActiveBindings() map[string]txbinding.ActiveBinding {
	bindingsMap := map[string]txbinding.ActiveBinding{}
	app := s.appAny()
	for _, namespace := range s.ModalBindingChain() {
		for _, pair := range namespace.Bindings.Iter() {
			state := screenCheckActionState(app, pair.Binding.Action, namespace.Node)
			if state != nil && !*state {
				// An action_state of False indicates the action is disabled and
				// not shown.
				continue
			}
			enabled := state != nil && *state
			if existing, ok := bindingsMap[pair.Key]; ok {
				if pair.Binding.Priority && !existing.Binding.Priority {
					bindingsMap[pair.Key] = txbinding.ActiveBinding{
						Node:    namespace.Node,
						Binding: pair.Binding,
						Enabled: enabled,
						Tooltip: pair.Binding.Tooltip,
					}
				}
			} else {
				bindingsMap[pair.Key] = txbinding.ActiveBinding{
					Node:    namespace.Node,
					Binding: pair.Binding,
					Enabled: enabled,
					Tooltip: pair.Binding.Tooltip,
				}
			}
		}
	}
	return bindingsMap
}

// screenCheckActionState calls app._check_action_state(action, namespace),
// falling back to namespace.check_action. A nil result means Python's None.
func screenCheckActionState(app any, action string, namespace any) *bool {
	if a := appOf(app); a != nil {
		return a.CheckActionState(action, namespace)
	}
	if provider, ok := app.(interface {
		CheckActionState(string, any) *bool
	}); ok {
		return provider.CheckActionState(action, namespace)
	}
	if w := widgetOf(namespace); w != nil {
		if hook, ok := domOverride[interface{ CheckAction(string, ...any) *bool }](namespace); ok {
			return hook.CheckAction(action)
		}
		return w.CheckAction(action)
	}
	if dn := domNodeOf(namespace); dn != nil {
		return dn.CheckAction(action)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Arrange
// ---------------------------------------------------------------------------

// clearScreenArrangeCache clears the screen's specialized arrangement cache.
// It is invoked via Widget.ClearArrangementCache when the screen is cleared as
// an ancestor (Go mirrors Python's single _arrangement_cache dict here).
func (s *Screen) clearScreenArrangeCache() {
	if s != nil && s.arrangeCache != nil {
		s.arrangeCache.Clear()
	}
}

// Arrange arranges children (Python Screen.arrange). The optimal flag is
// ignored on Screen, as in Python.
func (s *Screen) Arrange(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
	_ = optimal
	updates := 0
	if s.nodes != nil {
		updates = s.nodes.Updates()
	}
	key := screenArrangeKey{
		size:      size,
		updates:   updates,
		maximized: domNodeOf(s.Maximized),
	}
	if s.arrangeCache != nil {
		if cached, ok := s.arrangeCache.Get(key); ok {
			return cached, nil
		}
	}
	var children []any
	if s.Maximized != nil {
		children = s.maximizeWidgets(s.Maximized)
	} else {
		children = s.Children()
	}
	arrangement, err := Arrange(s.self(), children, size, s.Size(), false)
	if err != nil {
		return DockArrangeResult{}, err
	}
	if s.arrangeCache != nil {
		s.arrangeCache.Set(key, arrangement)
	}
	return arrangement, nil
}

// maximizeWidgets returns the widgets to display in the maximized view.
func (s *Screen) maximizeWidgets(maximized any) []any {
	selector := screenAppAllowInMaximizedView(s.appAny())
	if s.AllowInMaximizedView != nil {
		selector = *s.AllowInMaximizedView
	} else if value, ok := s.classAllowInMaximizedView(); ok {
		if value == nil {
			selector = screenAppAllowInMaximizedView(s.appAny())
		} else {
			selector = *value
		}
	}
	widgets := map[any]struct{}{maximized: {}}
	if selector != "" {
		if query, err := s.QueryChildren(selector); err == nil {
			for _, widget := range query.Nodes() {
				widgets[widget] = struct{}{}
			}
		}
	}
	if query, err := s.QueryChildren(".-textual-system"); err == nil {
		for _, widget := range query.Nodes() {
			widgets[widget] = struct{}{}
		}
	}
	maximizeWidgets := make([]any, 0, len(widgets))
	for _, child := range s.Children() {
		if _, ok := widgets[child]; ok {
			maximizeWidgets = append(maximizeWidgets, child)
		}
	}
	found := false
	for _, widget := range maximizeWidgets {
		if screenSameWidget(widget, maximized) {
			found = true
			break
		}
	}
	if !found {
		maximizeWidgets = append([]any{maximized}, maximizeWidgets...)
	}
	return maximizeWidgets
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// Render renders the screen's background (Python Screen.render).
func (s *Screen) Render() any {
	var background txcolor.Color
	if styles := s.Styles(); styles != nil {
		background = styles.Background()
	}
	var baseScreen any
	if stack := ScreenVisibleStack(); len(stack) > 0 {
		baseScreen = stack[len(stack)-1]
	} else if backgrounds := layoutAppBackgroundScreens(s.appAny()); len(backgrounds) > 0 {
		baseScreen = backgrounds[len(backgrounds)-1]
	}
	if baseScreen != nil && !screenSameWidget(baseScreen, s.self()) && background.A < 1 {
		return NewBackgroundScreen(baseScreen, background)
	}
	if background.IsTransparent() {
		if a := appOf(s.appAny()); a != nil {
			return a.Render()
		}
	}
	blank, err := NewBlank(background)
	if err != nil {
		return blank
	}
	return blank
}

// compositorHasVisible reports whether the compositor lists target as a
// visible widget. known is false when no compositor is available.
func (s *Screen) compositorHasVisible(target any) (visible bool, known bool) {
	if s == nil || s.compositor == nil {
		return false, false
	}
	visibleWidgets := s.compositor.VisibleWidgets()
	if visibleWidgets == nil {
		return false, false
	}
	_, visible = visibleWidgets[target]
	return visible, true
}

// Compositor returns the screen's compositor (used by BackgroundScreen).
func (s *Screen) Compositor() any {
	if adapter, ok := s.compositor.(*screenCompositorAdapter); ok {
		return adapter.Compositor
	}
	return s.compositor
}

// GetOffset returns the absolute offset of widget (Python get_offset).
func (s *Screen) GetOffset(widget any) txgeom.Offset {
	if s.compositor == nil {
		return txgeom.Offset{}
	}
	return s.compositor.GetOffset(widget)
}

// GetWidgetAt returns the widget and screen region at a coordinate (Python
// get_widget_at). It returns a *NoWidget error when nothing is under the
// coordinate.
func (s *Screen) GetWidgetAt(x, y int) (any, txgeom.Region, error) {
	if s.compositor == nil {
		return nil, txgeom.Region{}, txtexterrors.NewNoWidget(fmt.Sprintf("No widget under screen coordinate (%d, %d)", x, y))
	}
	return s.compositor.GetWidgetAt(x, y)
}

// GetHoverWidgetsAt returns the widget under the mouse and the first widget
// with a hover style (Python get_hover_widgets_at).
func (s *Screen) GetHoverWidgetsAt(x, y int) (*HoverWidgets, error) {
	var widgets []WidgetRegion
	if s.compositor != nil {
		widgets = s.compositor.GetWidgetsAt(x, y)
	}
	if len(widgets) == 0 {
		return nil, txtexterrors.NewNoWidget(fmt.Sprintf("No hover widget under screen coordinate (%d, %d)", x, y))
	}
	top := widgets[0]
	if !screenHasHoverStyle(top.Widget) {
		for _, item := range widgets[1:] {
			if screenHasHoverStyle(item.Widget) {
				hover := item
				return &HoverWidgets{MouseOver: top, HoverOver: &hover}, nil
			}
		}
		return &HoverWidgets{MouseOver: top}, nil
	}
	hover := top
	return &HoverWidgets{MouseOver: top, HoverOver: &hover}, nil
}

// GetWidgetsAt returns all widgets under a coordinate (Python get_widgets_at).
func (s *Screen) GetWidgetsAt(x, y int) []WidgetRegion {
	if s.compositor == nil {
		return nil
	}
	return s.compositor.GetWidgetsAt(x, y)
}

// GetFocusableWidgetAt returns the focusable widget under a coordinate
// (Python get_focusable_widget_at).
func (s *Screen) GetFocusableWidgetAt(x, y int) any {
	widget, _, err := s.GetWidgetAt(x, y)
	if err != nil || widget == nil {
		return nil
	}
	if screenHasClass(widget, "-textual-system") || layoutWidgetLoading(widget) {
		// Clicking Textual system widgets should not focus anything.
		return nil
	}
	for _, node := range screenAncestorsWithSelf(widget) {
		if widgetOf(node) != nil && screenFocusable(node) {
			return node
		}
	}
	return nil
}

// GetStyleAt returns the style under a coordinate (Python get_style_at).
func (s *Screen) GetStyleAt(x, y int) richstyle.Style {
	if s.compositor == nil {
		return richstyle.NullStyle()
	}
	return s.compositor.GetStyleAt(x, y)
}

// GetWidgetAndOffsetAt returns the widget under a coordinate and the offset
// within its original content (Python get_widget_and_offset_at).
func (s *Screen) GetWidgetAndOffsetAt(x, y int) (any, *txgeom.Offset) {
	if s.compositor == nil {
		return nil, nil
	}
	return s.compositor.GetWidgetAndOffsetAt(x, y)
}

// FindWidget returns the screen region of a widget (Python find_widget).
func (s *Screen) FindWidget(widget any) (txgeom.MapGeometry, error) {
	if s.compositor == nil {
		return txgeom.MapGeometry{}, txtexterrors.NewNoWidget("Widget is not in layout")
	}
	return s.compositor.FindWidget(widget)
}

// ---------------------------------------------------------------------------
// Selection
// ---------------------------------------------------------------------------

// ClearSelection clears any selected text (Python clear_selection).
func (s *Screen) ClearSelection() {
	s.assignSelections(map[any]txselection.Selection{}, []any{})
	s.SelectState = nil
	s.watchSelectState(nil)
}

// SelectAllInWidget selects a widget and all its children (Python
// _select_all_in_widget).
func (s *Screen) SelectAllInWidget(widget any) {
	selections := map[any]txselection.Selection{widget: txselection.SelectAll}
	order := []any{widget}
	if query, err := screenQuery(widget, "*"); err == nil {
		for _, child := range query.Nodes() {
			if _, exists := selections[child]; !exists {
				selections[child] = txselection.SelectAll
				order = append(order, child)
			}
		}
	}
	s.assignSelections(selections, order)
}

// screenQuery runs node.query(selector) when node supports it.
func screenQuery(node any, selector string) (*DOMQuery, error) {
	if node == nil {
		return nil, NewNoMatches(selector)
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.Query(selector)
	}
	if provider, ok := node.(interface {
		Query(string) (*DOMQuery, error)
	}); ok {
		return provider.Query(selector)
	}
	return nil, NewNoMatches(selector)
}

// GetSelectedText returns the text under the selection, or nil if no text was
// selected (Python get_selected_text).
func (s *Screen) GetSelectedText() *string {
	if len(s.Selections) == 0 {
		return nil
	}
	var builder strings.Builder
	for _, widget := range s.selectionWidgets() {
		selection, ok := s.Selections[widget]
		if !ok {
			continue
		}
		if attached, ok := txselection.SelectionGetBool(widget, "IsAttached"); !ok || !attached {
			// Filter out widgets that may have been removed since the text was
			// selected.
			continue
		}
		text, ending, found := screenWidgetSelection(widget, selection)
		if !found {
			continue
		}
		builder.WriteString(text)
		builder.WriteString(ending)
	}
	result := strings.TrimRight(builder.String(), "\n")
	return &result
}

// selectionWidgets returns the selected widgets in order.
func (s *Screen) selectionWidgets() []any {
	if len(s.selectionOrder) > 0 {
		result := make([]any, 0, len(s.selectionOrder))
		seen := map[any]struct{}{}
		for _, widget := range s.selectionOrder {
			if _, exists := s.Selections[widget]; exists {
				if _, dup := seen[widget]; !dup {
					seen[widget] = struct{}{}
					result = append(result, widget)
				}
			}
		}
		if len(result) == len(s.Selections) {
			return result
		}
	}
	return screenOrderedSelectionKeys(s.Selections, nil)
}

// screenWidgetSelection calls widget.get_selection(selection) and returns the
// extracted text and ending.
func screenWidgetSelection(widget any, selection txselection.Selection) (string, string, bool) {
	w := widgetOf(widget)
	if w == nil {
		return "", "", false
	}
	if hook, ok := domOverride[interface {
		GetSelection(txselection.Selection) (string, string, bool)
	}](widget); ok {
		return hook.GetSelection(selection)
	}
	if hook, ok := domOverride[interface {
		GetSelection(txselection.Selection) (string, string)
	}](widget); ok {
		text, ending := hook.GetSelection(selection)
		return text, ending, true
	}
	return w.GetSelection(selection)
}

// ActionCopyText copies selected text to the clipboard (Python
// action_copy_text). It returns a *SkipAction error when there is no
// selection.
func (s *Screen) ActionCopyText() error {
	selection := s.GetSelectedText()
	if selection == nil {
		return txbinding.NewSkipAction()
	}
	screenAppCopyToClipboard(s.appAny(), *selection)
	return nil
}

// ---------------------------------------------------------------------------
// Focus
// ---------------------------------------------------------------------------

// FocusChain returns a list of widgets that may receive focus, in focus order
// (Python focus_chain).
func (s *Screen) FocusChain() []any {
	widgets := make([]any, 0)
	rootNode := s.self()
	if focused := s.Focused; focused != nil {
		for _, node := range screenAncestorsWithSelf(focused) {
			if dn := domNodeOf(node); dn != nil && dn.IsFocusTrapped() {
				rootNode = node
				break
			}
		}
	}
	type stackEntry struct {
		children []any
		index    int
		visible  bool
	}
	sortedChildren := func(node any) []any {
		children := append([]any(nil), layoutWidgetDisplayedChildren(node)...)
		sort.SliceStable(children, func(i, j int) bool {
			yi, xi := screenFocusSortKey(children[i])
			yj, xj := screenFocusSortKey(children[j])
			if yi != yj {
				return yi < yj
			}
			return xi < xj
		})
		return children
	}
	stack := []stackEntry{{
		children: sortedChildren(rootNode),
		visible:  layoutWidgetVisible(s.self()),
	}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.index >= len(top.children) {
			stack = stack[:len(stack)-1]
			continue
		}
		node := top.children[top.index]
		top.index++
		if screenCheckDisabled(node) {
			continue
		}
		nodeIsVisible := top.visible
		if styles := layoutWidgetStyles(node); styles != nil {
			if rule := styles.GetRule("visibility"); rule != nil {
				if text, ok := rule.(string); ok {
					nodeIsVisible = text != string(LineStyleHidden)
				}
			}
		}
		if layoutWidgetIsContainer(node) && screenAllowFocusChildren(node) {
			stack = append(stack, stackEntry{
				children: sortedChildren(node),
				visible:  nodeIsVisible,
			})
		}
		if nodeIsVisible && screenAllowFocus(node) {
			widgets = append(widgets, node)
		}
	}
	return widgets
}

// screenFocusSortKey returns Widget._focus_sort_key: (y - margin.top, x -
// margin.left) of the widget's virtual region.
func screenFocusSortKey(node any) (int, int) {
	if hook, ok := domOverride[interface {
		FocusSortKey() (int, int)
	}](node); ok {
		return hook.FocusSortKey()
	}
	if hook, ok := domOverride[interface {
		FocusSortKey() [2]int
	}](node); ok {
		key := hook.FocusSortKey()
		return key[0], key[1]
	}
	if hook, ok := domOverride[interface {
		FocusSortKey() txgeom.Offset
	}](node); ok {
		key := hook.FocusSortKey()
		return key.Y, key.X
	}
	w := widgetOf(node)
	if w == nil {
		if provider, ok := node.(interface {
			FocusSortKey() (int, int)
		}); ok {
			return provider.FocusSortKey()
		}
		if provider, ok := node.(interface {
			VirtualRegion() txgeom.Region
		}); ok {
			region := provider.VirtualRegion()
			if styles := layoutWidgetStyles(node); styles != nil {
				margin := styles.Margin()
				return region.Y - margin.Top, region.X - margin.Left
			}
			return region.Y, region.X
		}
		region := layoutWidgetRegion(node)
		if styles := layoutWidgetStyles(node); styles != nil {
			margin := styles.Margin()
			return region.Y - margin.Top, region.X - margin.Left
		}
		return region.Y, region.X
	}
	return w.FocusSortKey()
}

// screenCheckDisabled implements Widget._check_disabled.
func screenCheckDisabled(node any) bool {
	if w := widgetOf(node); w != nil {
		if hook, ok := domOverride[interface{ CheckDisabled() bool }](node); ok {
			return hook.CheckDisabled()
		}
		return w.CheckDisabled()
	}
	if provider, ok := node.(interface{ Disabled() bool }); ok && provider.Disabled() {
		return true
	}
	if provider, ok := node.(interface{ Loading() bool }); ok {
		return provider.Loading()
	}
	return layoutWidgetLoading(node)
}

// screenAllowFocus implements Widget.allow_focus.
func screenAllowFocus(node any) bool {
	if w := widgetOf(node); w != nil {
		return w.callAllowFocus()
	}
	if provider, ok := node.(interface{ AllowFocus() bool }); ok {
		return provider.AllowFocus()
	}
	return false
}

// screenAllowFocusChildren implements Widget.allow_focus_children.
func screenAllowFocusChildren(node any) bool {
	if w := widgetOf(node); w != nil {
		return w.callAllowFocusChildren()
	}
	if provider, ok := node.(interface{ AllowFocusChildren() bool }); ok {
		return provider.AllowFocusChildren()
	}
	return true
}

// screenFocusable implements Widget.focusable.
func screenFocusable(node any) bool {
	if node == nil {
		return false
	}
	if w := widgetOf(node); w != nil {
		if hook, ok := domOverride[interface{ Focusable() bool }](node); ok {
			return hook.Focusable()
		}
		return w.Focusable()
	}
	if provider, ok := node.(interface{ Focusable() bool }); ok {
		return provider.Focusable()
	}
	if provider, ok := node.(interface{ AllowFocus() bool }); ok {
		if !provider.AllowFocus() {
			return false
		}
		if loading, ok := node.(interface{ Loading() bool }); ok && loading.Loading() {
			return false
		}
		if visible, ok := node.(interface{ Visible() bool }); ok && !visible.Visible() {
			return false
		}
		if disabled, ok := node.(interface{ Disabled() bool }); ok && disabled.Disabled() {
			return false
		}
		return true
	}
	return false
}

// screenSelfOrAncestorsDisabled implements Widget._self_or_ancestors_disabled.
func screenSelfOrAncestorsDisabled(node any) bool {
	if w := widgetOf(node); w != nil {
		if hook, ok := domOverride[interface{ SelfOrAncestorsDisabled() bool }](node); ok {
			return hook.SelfOrAncestorsDisabled()
		}
		return w.SelfOrAncestorsDisabled()
	}
	if provider, ok := node.(interface{ SelfOrAncestorsDisabled() bool }); ok {
		return provider.SelfOrAncestorsDisabled()
	}
	return false
}

// screenAllowMaximize implements Widget.allow_maximize.
func screenAllowMaximize(node any) bool {
	if w := widgetOf(node); w != nil {
		return w.callAllowMaximize()
	}
	if provider, ok := node.(interface{ AllowMaximize() bool }); ok {
		return provider.AllowMaximize()
	}
	return false
}

// screenFocusOnClick implements Widget.focus_on_click.
func screenFocusOnClick(node any) bool {
	if w := widgetOf(node); w != nil {
		return w.callFocusOnClick()
	}
	if provider, ok := node.(interface{ FocusOnClick() bool }); ok {
		return provider.FocusOnClick()
	}
	return true
}

// screenAllowSelectWidget implements Widget.allow_select.
func screenAllowSelectWidget(node any) bool {
	if w := widgetOf(node); w != nil {
		return w.callAllowSelect()
	}
	if provider, ok := node.(interface{ AllowSelect() bool }); ok {
		return provider.AllowSelect()
	}
	return true
}

// MoveFocus moves the focus in the given direction (Python _move_focus).
// direction is 1 to move forward, -1 to move backward, or 0 to keep the
// current focus. selector may be a CSS selector string, a type, or nil ("*").
func (s *Screen) MoveFocus(direction int, selector any) any {
	selectorSet, err := txcss.ParseSelectors(screenSelectorString(selector))
	if err != nil {
		selectorSet = nil
	}
	matches := func(node any) bool {
		if selectorSet == nil {
			return true
		}
		return txcss.Match(selectorSet, node)
	}
	focusChain := s.FocusChain()
	if s.Maximized != nil {
		focusable := map[any]struct{}{}
		for _, widget := range screenWalkWithSelf(s.Maximized) {
			focusable[widget] = struct{}{}
		}
		filtered := make([]any, 0, len(focusChain))
		for _, widget := range focusChain {
			if _, ok := focusable[widget]; ok {
				filtered = append(filtered, widget)
			}
		}
		focusChain = filtered
	}
	if len(focusChain) == 0 {
		return s.Focused
	}
	if s.Focused == nil {
		var toFocus any
		for _, node := range focusChain {
			if matches(node) {
				toFocus = node
				break
			}
		}
		s.SetFocus(toFocus)
		return s.Focused
	}
	if direction == 0 && !matches(s.Focused) {
		direction = 1
	}
	currentIndex := -1
	for index, node := range focusChain {
		if screenSameWidget(node, s.Focused) {
			currentIndex = index
			break
		}
	}
	if currentIndex < 0 {
		var toFocus any
		for _, node := range focusChain {
			if matches(node) {
				toFocus = node
				break
			}
		}
		s.SetFocus(toFocus)
	} else if direction != 0 {
		var toFocus any
		chainLength := len(focusChain)
		for step := 1; step <= chainLength; step++ {
			index := ((currentIndex+direction*step)%chainLength + chainLength) % chainLength
			node := focusChain[index]
			if matches(node) {
				toFocus = node
				break
			}
		}
		s.SetFocus(toFocus)
	}
	return s.Focused
}

// screenSelectorString converts a selector (string, reflect.Type, or widget
// type value) to a CSS selector string.
func screenSelectorString(selector any) string {
	switch value := selector.(type) {
	case nil:
		return "*"
	case string:
		return value
	case reflect.Type:
		return domClassName(value)
	}
	rv := reflect.ValueOf(selector)
	if rv.IsValid() && rv.Kind() == reflect.Pointer && rv.IsNil() {
		return domClassName(rv.Type().Elem())
	}
	return domClassName(reflect.TypeOf(selector))
}

// FocusNext focuses the next widget, optionally filtered by a selector
// (Python focus_next).
func (s *Screen) FocusNext(selector ...any) any {
	return s.MoveFocus(1, screenFirstSelector(selector))
}

// FocusPrevious focuses the previous widget, optionally filtered by a
// selector (Python focus_previous).
func (s *Screen) FocusPrevious(selector ...any) any {
	return s.MoveFocus(-1, screenFirstSelector(selector))
}

func screenFirstSelector(selector []any) any {
	if len(selector) == 0 {
		return "*"
	}
	return selector[0]
}

// Maximize maximizes a widget so it fills the screen (Python maximize).
func (s *Screen) Maximize(widget any, container ...bool) bool {
	if !screenAllowMaximize(widget) {
		return false
	}
	useContainer := true
	if len(container) > 0 {
		useContainer = container[0]
	}
	if useContainer {
		for _, maximizeWidget := range screenAncestors(widget) {
			if widgetOf(maximizeWidget) == nil {
				break
			}
			if screenAllowMaximize(maximizeWidget) {
				s.SetMaximized(maximizeWidget)
				return true
			}
		}
	}
	s.SetMaximized(widget)
	return true
}

// Minimize restores any maximized widget to normal state (Python minimize).
func (s *Screen) Minimize() {
	s.SetMaximized(nil)
	if focused := s.Focused; focused != nil {
		s.CallAfterRefresh(func() {
			s.scrollToWidget(focused, false, true)
		})
	}
}

// ActionMaximize maximizes the currently focused widget (Python
// action_maximize).
func (s *Screen) ActionMaximize() error {
	if s.Focused != nil {
		s.Maximize(s.Focused)
	}
	return nil
}

// ActionMinimize minimizes the currently maximized widget (Python
// action_minimize).
func (s *Screen) ActionMinimize() error {
	s.Minimize()
	return nil
}

// ActionBlur removes focus if set (Python action_blur).
func (s *Screen) ActionBlur() error {
	s.SetFocus(nil)
	return nil
}

// ActionFocus focuses the first widget matching selector (Python
// action_focus).
func (s *Screen) ActionFocus(selector string) error {
	query, err := s.Query(selector)
	if err != nil {
		return screenOptionalError(err)
	}
	node, err := query.First()
	if err != nil {
		return screenOptionalError(err)
	}
	if widgetOf(node) != nil {
		s.SetFocus(node)
	}
	return nil
}

// screenOptionalError converts a *NoMatches error to nil, mirroring Python's
// `except NoMatches: pass` handling, and returns any other error unchanged.
func screenOptionalError(err error) error {
	var noMatches *NoMatches
	if errorsAsNoMatches(err, &noMatches) {
		return nil
	}
	return err
}

// ResetFocus resets the focus when a widget is removed (Python _reset_focus).
// avoiding is optional and may be supplied as a []any (or not at all).
func (s *Screen) ResetFocus(widget any, avoiding ...[]any) {
	var avoid []any
	if len(avoiding) > 0 {
		avoid = avoiding[0]
	}
	// Make this a NOP if we're being asked to deal with a widget that isn't
	// actually the currently-focused widget.
	if !screenSameWidget(s.Focused, widget) {
		return
	}
	focusableWidgets := s.FocusChain()
	if len(focusableWidgets) == 0 {
		s.SetFocus(nil)
		return
	}
	inAvoiding := func(candidate any) bool {
		for _, item := range avoid {
			if screenSameWidget(candidate, item) {
				return true
			}
		}
		return false
	}
	widgetIndex := -1
	for index, candidate := range focusableWidgets {
		if screenSameWidget(candidate, widget) {
			widgetIndex = index
			break
		}
	}
	if widgetIndex < 0 {
		// widget is not in focusable widgets: it may have been made invisible.
		// Move to a sibling if possible.
		siblings := screenVisibleSiblings(widget)
		for _, sibling := range siblings {
			if !inAvoiding(sibling) && screenFocusable(sibling) {
				s.SetFocus(sibling)
				return
			}
		}
		s.SetFocus(nil)
		return
	}
	// Now go looking for something before it, that isn't about to be removed,
	// and which can receive focus, and go focus that.
	rest := append([]any(nil), focusableWidgets[widgetIndex+1:]...)
	rest = append(rest, focusableWidgets[:widgetIndex]...)
	var chosen any
	for index := len(rest) - 1; index >= 0; index-- {
		candidate := rest[index]
		if !inAvoiding(candidate) {
			chosen = candidate
			break
		}
	}
	s.SetFocus(chosen)
}

// screenVisibleSiblings returns widget.visible_siblings.
func screenVisibleSiblings(widget any) []any {
	if w := widgetOf(widget); w != nil {
		if hook, ok := domOverride[interface{ VisibleSiblings() []any }](widget); ok {
			return hook.VisibleSiblings()
		}
		return w.VisibleSiblings()
	}
	if provider, ok := widget.(interface{ VisibleSiblings() []any }); ok {
		return provider.VisibleSiblings()
	}
	if widget == nil {
		return nil
	}
	parent := layoutWidgetParent(widget)
	if parent == nil {
		return nil
	}
	children := layoutWidgetDisplayedChildren(parent)
	if children == nil {
		children = layoutWidgetChildren(parent)
	}
	var visible []any
	for _, child := range children {
		if screenSameWidget(child, widget) {
			continue
		}
		if layoutWidgetDisplay(child) && layoutWidgetVisible(child) {
			visible = append(visible, child)
		}
	}
	return visible
}

// updateFocusStyles updates CSS for focus changes (Python
// _update_focus_styles).
func (s *Screen) updateFocusStyles(focused, blurred any) {
	widgets := map[any]struct{}{}
	collect := func(node any) {
		if node == nil {
			return
		}
		ancestors := screenAncestorsWithSelf(node)
		for index := len(ancestors) - 1; index >= 0; index-- {
			ancestor := ancestors[index]
			if screenHasFocusWithinStyle(ancestor) {
				for _, widget := range screenWalkWithSelf(ancestor) {
					widgets[widget] = struct{}{}
				}
				break
			}
		}
	}
	collect(focused)
	collect(blurred)
	if len(widgets) == 0 {
		return
	}
	nodes := make([]any, 0, len(widgets))
	for widget := range widgets {
		nodes = append(nodes, widget)
	}
	if stylesheet := screenAppStylesheet(s.appAny()); stylesheet != nil {
		_ = stylesheet.UpdateNodes(nodes, true)
	}
}

func screenHasFocusWithinStyle(node any) bool {
	if node == nil {
		return false
	}
	if dn := domNodeOf(node); dn != nil {
		if hook, ok := domOverride[interface{ HasFocusWithinStyle() bool }](node); ok {
			return hook.HasFocusWithinStyle()
		}
		return dn.HasFocusWithinStyle()
	}
	if provider, ok := node.(interface{ HasFocusWithinStyle() bool }); ok {
		return provider.HasFocusWithinStyle()
	}
	return false
}

// SetFocus focuses (or un-focuses) a widget (Python set_focus).
//
// The optional flags are scrollVisible (default true) and fromAppFocus
// (default false), so SetFocus(widget), SetFocus(widget, false) and
// SetFocus(widget, false, true) are all accepted.
func (s *Screen) SetFocus(widget any, flags ...bool) {
	scrollVisible := true
	fromAppFocus := false
	if len(flags) > 0 {
		scrollVisible = flags[0]
	}
	if len(flags) > 1 {
		fromAppFocus = flags[1]
	}
	if screenSameWidget(widget, s.Focused) {
		// Widget is already focused.
		return
	}
	focused, blurred := s.applyFocus(widget, scrollVisible, fromAppFocus)
	s.updateFocusStyles(focused, blurred)
	s.CallAfterRefresh(func() { s.RefreshBindings() })
}

// applyFocus updates the focused widget and posts blur/focus events. It
// returns the widgets that were focused and blurred.
func (s *Screen) applyFocus(widget any, scrollVisible, fromAppFocus bool) (focused, blurred any) {
	if widget == nil {
		// No focus, so blur currently focused widget if it exists.
		if s.Focused != nil {
			s.postToWidget(s.Focused, NewBlur())
			blurred = s.Focused
			s.Focused = nil
			s.watchFocused()
		}
		return focused, blurred
	}
	if !screenFocusable(widget) || screenSameWidget(s.Focused, widget) {
		return focused, blurred
	}
	if s.Focused != nil {
		s.postToWidget(s.Focused, NewBlur())
		blurred = s.Focused
	}
	s.Focused = widget
	s.watchFocused()
	s.postToWidget(widget, NewFocus(fromAppFocus))
	focused = widget
	if scrollVisible {
		target := widget
		s.CallLater(func() {
			if screenSameWidget(s.Focused, target) && !s.CanViewEntire(target) {
				s.scrollToCenter(target, true)
			}
		})
	}
	return focused, blurred
}

// SetFocusWithOptions focuses a widget using functional options.
func (s *Screen) SetFocusWithOptions(widget any, options ...SetFocusOption) {
	config := SetFocusConfig{ScrollVisible: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	s.SetFocus(widget, config.ScrollVisible, config.FromAppFocus)
}

// SetFocusConfig holds the keyword arguments of SetFocus.
type SetFocusConfig struct {
	// ScrollVisible scrolls the widget into view (default true).
	ScrollVisible bool
	// FromAppFocus is true when the app itself regained focus.
	FromAppFocus bool
}

// SetFocusOption configures SetFocusWithOptions.
type SetFocusOption func(*SetFocusConfig)

// WithScrollVisible sets scroll_visible (Python scroll_visible=...).
func WithScrollVisible(value bool) SetFocusOption {
	return func(config *SetFocusConfig) { config.ScrollVisible = value }
}

// WithFromAppFocus sets from_app_focus (Python from_app_focus=...).
func WithFromAppFocus(value bool) SetFocusOption {
	return func(config *SetFocusConfig) { config.FromAppFocus = value }
}

// ---------------------------------------------------------------------------
// Composition helpers
// ---------------------------------------------------------------------------

// Compose returns the widgets to compose. Override on the screen type to add
// widgets (Python compose).
func (s *Screen) Compose() []any { return nil }

// ExtendCompose inserts Textual's own internal widgets into widgets (Python
// _extend_compose): the tooltip and the toast rack.
func (s *Screen) ExtendCompose(widgets []any) []any {
	app := s.appAny()
	if !screenAppDisableTooltips(app) {
		if tooltip := screenTooltipFactory(); tooltip != nil {
			widgets = append([]any{tooltip}, widgets...)
		}
	}
	if !screenAppDisableNotifications(app) {
		if toastRack := screenToastRackFactory(); toastRack != nil {
			widgets = append([]any{toastRack}, widgets...)
		}
	}
	return widgets
}

// UpdateAutoFocus focuses the widget matched by AUTO_FOCUS if nothing is
// focused (Python _update_auto_focus).
func (s *Screen) UpdateAutoFocus() {
	app := s.appAny()
	if !screenAppAppFocus(app) {
		return
	}
	var autoFocus string
	if s.AutoFocus != nil {
		autoFocus = *s.AutoFocus
	} else if value, ok := s.classAutoFocus(); ok {
		if value != nil {
			autoFocus = *value
		} else {
			autoFocus = screenAppAutoFocus(app)
		}
	} else {
		autoFocus = screenAppAutoFocus(app)
	}
	if autoFocus != "" && s.Focused == nil {
		query, err := s.Query(autoFocus)
		if err != nil {
			return
		}
		for _, widget := range query.Nodes() {
			if screenFocusable(widget) {
				if w := widgetOf(widget); w != nil {
					_ = w.SetHasFocus(true)
				}
				s.SetFocus(widget)
				break
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Event handlers
// ---------------------------------------------------------------------------

// PreProcess runs the screen's initial Compose/Mount prelude. During app
// startup the Mount event is gated until App.OnMount has run so the order is
// child OnMount -> App.OnMount -> Screen.OnMount -> ScreenResume.
func (s *Screen) PreProcess() bool {
	app := appOf(s.appAny())
	if app != nil {
		if gate, _ := app.startupScreenGateChannels(); gate != nil {
			return s.preProcessDuringStartup(app, gate)
		}
	}
	return s.MessagePump.PreProcess()
}

func (s *Screen) preProcessDuringStartup(app *App, gate chan struct{}) (ok bool) {
	p := &s.MessagePump
	p.ensureInit()
	defer p.setMounted()
	if err := p.DispatchMessage(NewCompose()); err != nil {
		p.handleException(err)
		return false
	}
	app.signalStartupScreenComposed()
	<-gate
	p.mu.Lock()
	mountPrevented := append([]reflect.Type(nil), p.preventedOnMount...)
	p.mu.Unlock()
	restore := p.pushPreventTypes(mountPrevented)
	err := p.DispatchMessage(NewMount())
	restore()
	if err != nil {
		p.handleException(err)
		return false
	}
	p.callPostMount()
	return true
}

// OnMount sets up the tooltip-clearing signal when the screen mounts (Python
// _on_mount).
func (s *Screen) OnMount(_ *Mount) {
	if s.ScreenLayoutRefreshSignal != nil {
		_ = s.ScreenLayoutRefreshSignal.Subscribe(s, func(_ any) { s.MaybeClearTooltip(nil) }, true)
	}
}

// OnIdle checks for widgets marked as dirty and schedules an update (Python
// _on_idle).
func (s *Screen) OnIdle(event *Idle) {
	event.PreventDefault()
	if screenAppBatchCount(s.appAny()) == 0 && s.IsCurrent() {
		s.screenMu.Lock()
		hasDirty := len(s.dirtyWidgets) > 0
		s.screenMu.Unlock()
		layout, scroll, repaint, recompose := s.refreshFlagState()
		if layout || scroll || repaint || recompose || hasDirty {
			s.updateTimerRef().Resume()
			return
		}
	}
	s.invokeAndClearCallbacks()
}

// OnTimerUpdate is called by the update timer (Python _on_timer_update).
func (s *Screen) OnTimerUpdate() {
	s.updateTimerRef().Pause()
	if s.IsCurrent() && screenAppBatchCount(s.appAny()) == 0 {
		if s.takeLayoutRequired() {
			s.refreshLayout(nil, s.takeScrollRequired())
			s.clearDirtyWidgets()
		} else if s.takeScrollRequired() {
			s.refreshLayout(nil, true)
		}

		if s.takeRepaintRequired() {
			s.clearDirtyWidgets()
			s.addDirtyWidget(s.self())
		}

		s.screenMu.Lock()
		dirty := s.dirtyWidgetsCopyLocked()
		s.screenMu.Unlock()
		if len(dirty) > 0 {
			if s.compositor != nil {
				s.compositor.UpdateWidgets(dirty)
			}
			s.compositorRefresh()
		}

		if s.takeRecomposeRequired() {
			s.CallNext(func() { s.recomposeSelf() })
		}
	}

	s.screenMu.Lock()
	hasCallbacks := len(s.callbacks) > 0
	s.screenMu.Unlock()
	if hasCallbacks {
		s.CallNext(func() { s.invokeAndClearCallbacks() })
	}
}

// recomposeSelf requests a recompose of the screen.
func (s *Screen) recomposeSelf() {
	if hook, ok := domOverride[interface{ Recompose() error }](s.self()); ok {
		_ = hook.Recompose()
		return
	}
	if w := widgetOf(s.self()); w != nil {
		_ = w.Recompose()
		return
	}
	s.setRecomposeRequired()
	s.CheckIdle()
}

// invokeAndClearCallbacks runs and clears queued callbacks (Python
// _invoke_and_clear_callbacks).
func (s *Screen) invokeAndClearCallbacks() {
	s.screenMu.Lock()
	if len(s.callbacks) == 0 {
		s.screenMu.Unlock()
		return
	}
	callbacks := s.callbacks
	s.callbacks = nil
	s.screenMu.Unlock()
	for _, entry := range callbacks {
		pump := entry.sender
		if pump == nil {
			pump = &s.MessagePump
		}
		pop := pushActiveMessagePump(pump)
		err := runTypedCallback(entry.callback)
		pop()
		if err != nil {
			// Use the base pump error handler so callback failures are always
			// surfaced (Widget.handleException silently swallows them when
			// there is no attached app).
			s.MessagePump.handleException(err)
		}
	}
}

// InvokeLater enqueues a callback to be invoked after the screen is repainted
// (Python _invoke_later). It implements InvokeLaterHost.
func (s *Screen) InvokeLater(callback func() error, sender *MessagePump) {
	s.screenMu.Lock()
	s.callbacks = append(s.callbacks, screenCallback{callback: callback, sender: sender})
	s.screenMu.Unlock()
	s.CheckIdle()
}

// PushResultCallback adds a result callback to the screen (Python
// _push_result_callback).
func (s *Screen) PushResultCallback(requester any, callback func(any), future any) {
	s.screenMu.Lock()
	s.resultCallbacks = append(s.resultCallbacks, &ResultCallback{
		Requester: requester,
		Callback:  callback,
		Future:    future,
	})
	s.screenMu.Unlock()
}

// PopResultCallback removes the latest result callback (Python
// _pop_result_callback).
func (s *Screen) PopResultCallback() {
	s.screenMu.Lock()
	if count := len(s.resultCallbacks); count > 0 {
		s.resultCallbacks = s.resultCallbacks[:count-1]
	}
	s.screenMu.Unlock()
}

// compositorRefresh performs a compositor refresh (Python _compositor_refresh).
func (s *Screen) compositorRefresh() {
	app := s.appAny()
	if app == nil || s.compositor == nil {
		return
	}
	activeScreen := s.safeAppScreen()
	if screenAppIsInline(app) {
		if screenSameWidget(s.self(), activeScreen) {
			inlineHeight := screenAppGetInlineHeight(app)
			previous, hasPrevious := screenAppPreviousInlineHeight(app)
			clearScreen := hasPrevious && inlineHeight < previous
			update := s.compositor.RenderInline(
				s.appSize().WithHeight(inlineHeight),
				layoutAppBackgroundScreens(app),
				clearScreen,
			)
			screenAppDisplay(app, s.self(), update)
			screenAppSetPreviousInlineHeight(app, inlineHeight)
			s.clearDirtyWidgets()
			s.compositor.ClearDirtyRegions()
		} else if screenInBackground(app, s.self()) && len(s.compositor.DirtyRegions()) > 0 {
			regions := s.compositor.DirtyRegions()
			screenRefreshRegions(activeScreen, regions)
			s.compositor.ClearDirtyRegions()
			s.clearDirtyWidgets()
		}
	} else {
		if screenSameWidget(s.self(), activeScreen) {
			update := s.compositor.RenderUpdate(layoutAppBackgroundScreens(app))
			screenAppDisplay(app, s.self(), update)
			s.clearDirtyWidgets()
		} else if screenInBackground(app, s.self()) && len(s.compositor.DirtyRegions()) > 0 {
			regions := s.compositor.DirtyRegions()
			s.addDirtyRegions(regions)
			screenRefreshRegions(activeScreen, regions)
			s.setRepaintRequired()
			s.compositor.ClearDirtyRegions()
			s.clearDirtyWidgets()
		}
	}
	screenAppUpdateMouseOver(app, s.self())
}

// screenRefreshRegions refreshes regions of a widget (Python
// widget.refresh(*regions)).
func screenRefreshRegions(widget any, regions []txgeom.Region) {
	if widget == nil {
		return
	}
	if hook, ok := domOverride[interface {
		RefreshRegions([]txgeom.Region, ...DOMRefreshOption) *Widget
	}](widget); ok {
		hook.RefreshRegions(regions)
		return
	}
	if hook, ok := domOverride[interface{ RefreshRegions([]txgeom.Region) }](widget); ok {
		hook.RefreshRegions(regions)
		return
	}
	if w := widgetOf(widget); w != nil {
		w.dirtyMu.Lock()
		for _, region := range regions {
			w.dirtyRegions[region] = struct{}{}
		}
		w.dirtyMu.Unlock()
		w.setRepaintRequired()
		w.CheckIdle()
		return
	}
	if provider, ok := widget.(interface{ RefreshRegions([]txgeom.Region) }); ok {
		provider.RefreshRegions(regions)
		return
	}
	if provider, ok := widget.(interface{ Refresh(...DOMRefreshOption) }); ok {
		provider.Refresh()
	}
}

// addDirtyRegions marks regions as dirty on the screen (Python _set_dirty).
func (s *Screen) addDirtyRegions(regions []txgeom.Region) {
	if len(regions) == 0 {
		return
	}
	s.dirtyMu.Lock()
	for _, region := range regions {
		s.dirtyRegions[region] = struct{}{}
	}
	s.dirtyMu.Unlock()
}

// RefreshLayout refreshes the layout with the given outer size (Python
// _refresh_layout).
func (s *Screen) RefreshLayout(size txgeom.Size) {
	s.refreshLayout(&size, false)
}

// RefreshLayoutScroll refreshes the layout with the given size, optionally
// only scrolling (Python _refresh_layout(size, scroll=True)).
func (s *Screen) RefreshLayoutScroll(size txgeom.Size, scroll bool) {
	s.refreshLayout(&size, scroll)
}

// refreshLayout implements Python _refresh_layout(size=None, scroll=False).
func (s *Screen) refreshLayout(size *txgeom.Size, scroll bool) {
	var layoutSize txgeom.Size
	if size != nil {
		layoutSize = *size
	} else {
		layoutSize = s.outerSize()
	}
	if screenAppIsInline(s.appAny()) {
		layoutSize = layoutSize.WithHeight(screenAppGetInlineHeight(s.appAny()))
	}
	if layoutSize.IsZero() {
		return
	}
	if s.compositor == nil {
		return
	}
	s.screenMu.Lock()
	dirty := s.dirtyWidgetsCopyLocked()
	s.screenMu.Unlock()
	s.compositor.UpdateWidgets(dirty)
	s.updateTimerRef().Pause()

	if scroll && len(s.LayoutWidgets) == 0 {
		if !s.reflowVisible(layoutSize) {
			return
		}
	} else if !s.reflowAll(layoutSize) {
		return
	}

	if s.IsCurrent() {
		if screenAppBatchCount(s.appAny()) > 0 {
			s.CallLater(func() { s.compositorRefresh() })
		} else {
			s.compositorRefresh()
		}
	}

	if screenAppDOMReady(s.appAny()) {
		if s.ScreenLayoutRefreshSignal != nil {
			s.ScreenLayoutRefreshSignal.Publish(s.self())
		}
	} else {
		screenAppPostMessage(s.appAny(), NewReady())
		screenAppSetDOMReady(s.appAny())
	}
}

// reflowVisible reflows only the visible widgets, posting resize events for
// exposed layers. It returns false when an error was handled.
func (s *Screen) reflowVisible(layoutSize txgeom.Size) bool {
	exposed, err := s.compositor.ReflowVisible(s.self(), layoutSize)
	if err != nil {
		screenAppHandleException(s.appAny(), err)
		return false
	}
	if len(exposed) == 0 {
		return true
	}
	for _, layer := range s.compositor.Layers() {
		if _, ok := exposed[layer.Widget]; !ok {
			continue
		}
		regionSize := layer.Region.Size()
		containerSize := layer.ContainerSize
		if screenSizeUpdated(layer.Widget, regionSize, layer.VirtualSize, containerSize, false) {
			s.postToWidget(layer.Widget, NewResize(regionSize, layer.VirtualSize, &containerSize, nil))
		}
	}
	return true
}

// reflowAll reflows the layout and posts hide, resize and show events. It
// returns false when an error was handled.
func (s *Screen) reflowAll(layoutSize txgeom.Size) bool {
	result, err := s.compositor.Reflow(s.self(), layoutSize)
	if err != nil {
		screenAppHandleException(s.appAny(), err)
		return false
	}
	s.LayoutWidgets = map[any]map[any]struct{}{}
	for widget := range result.Hidden {
		s.postToWidget(widget, NewHide())
	}
	sendResize := make(map[any]struct{}, len(result.Shown)+len(result.Resized))
	for widget := range result.Shown {
		sendResize[widget] = struct{}{}
	}
	for widget := range result.Resized {
		sendResize[widget] = struct{}{}
	}
	for _, layer := range s.compositor.Layers() {
		regionSize := layer.Region.Size()
		containerSize := layer.ContainerSize
		screenSizeUpdated(layer.Widget, regionSize, layer.VirtualSize, containerSize, true)
		if _, ok := sendResize[layer.Widget]; ok {
			s.postToWidget(layer.Widget, NewResize(regionSize, layer.VirtualSize, &containerSize, nil))
		}
	}
	for widget := range result.Shown {
		s.postToWidget(widget, NewShow())
	}
	return true
}

// GetInlineHeight returns the inline height: the number of lines to display
// when running in inline mode (Python _get_inline_height).
func (s *Screen) GetInlineHeight(size txgeom.Size) int {
	styles := s.Styles()
	var inlineHeight int
	heightScalar := (*txcssscalar.Scalar)(nil)
	if styles != nil {
		heightScalar = styles.Height()
	}
	if heightScalar == nil || heightScalar.IsAuto() {
		inlineHeight, _ = layoutWidgetGetContentHeight(s.self(), size, size, size.Width)
	} else {
		resolved, err := heightScalar.ResolveFloat(size, size)
		if err != nil {
			resolved = 0
		}
		inlineHeight = int(resolved)
	}
	if styles != nil {
		inlineHeight += styles.Gutter().Height()
		if minHeight := styles.MinHeight(); minHeight != nil {
			if value, err := minHeight.ResolveInt(size, size); err == nil && value > inlineHeight {
				inlineHeight = value
			}
		}
		if maxHeight := styles.MaxHeight(); maxHeight != nil {
			if value, err := maxHeight.ResolveInt(size, size); err == nil && value < inlineHeight {
				inlineHeight = value
			}
		}
	}
	if appHeight := s.appSize().Height; appHeight < inlineHeight {
		inlineHeight = appHeight
	}
	return inlineHeight
}

// ScreenResized is called by App when the screen is resized (Python
// _screen_resized).
func (s *Screen) ScreenResized(size txgeom.Size) {
	if s.StackUpdates != 0 && s.IsAttached() {
		s.refreshLayout(&size, false)
	}
}

// OnScreenResume handles a ScreenResume event (Python _on_screen_resume).
func (s *Screen) OnScreenResume(event *ScreenResume) {
	app := s.appAny()
	if class := screenAppSuspendedScreenClass(app); class != "" {
		_ = s.RemoveClass(class)
	}
	s.StackUpdates++
	s.watchStackUpdates()
	screenAppRefreshNotifications(app)
	size := s.appSize()
	s.UpdateAutoFocus()
	if s.IsAttached() {
		if event != nil && event.RefreshStyles {
			s.UpdateNodeStyles(false)
		}
		if s.size != size {
			s.refreshLayout(&size, false)
		}
		s.refreshSelf()
	}
}

// OnScreenSuspend handles a ScreenSuspend event (Python _on_screen_suspend).
func (s *Screen) OnScreenSuspend() {
	app := s.appAny()
	if class := screenAppSuspendedScreenClass(app); class != "" {
		_ = s.AddClass(class)
	}
	screenAppSetMouseOver(app, nil, nil)
	s.ClearTooltip()
	s.StackUpdates++
	s.watchStackUpdates()
}

// OnResize handles a Resize event (Python _on_resize).
func (s *Screen) OnResize(event *Resize) {
	if event == nil {
		return
	}
	event.Stop()
	s.ScreenResized(event.Size)
	for _, background := range layoutAppBackgroundScreens(s.appAny()) {
		screenCallScreenResized(background, event.Size)
	}

	horizontal, horizontalDeclared := s.horizontalBreakpoints()
	if !horizontalDeclared {
		horizontal = screenAppHorizontalBreakpoints(s.appAny())
	}
	vertical, verticalDeclared := s.verticalBreakpoints()
	if !verticalDeclared {
		vertical = screenAppVerticalBreakpoints(s.appAny())
	}
	if len(horizontal) > 0 || len(vertical) > 0 {
		width, height := event.Size.Width, event.Size.Height
		breakpoints := map[string]bool{}
		for _, item := range horizontal {
			breakpoints[item.ClassName] = false
		}
		for _, item := range vertical {
			breakpoints[item.ClassName] = false
		}
		for _, class := range screenBreakpointClasses(width, horizontal) {
			breakpoints[class] = true
		}
		for _, class := range screenBreakpointClasses(height, vertical) {
			breakpoints[class] = true
		}
		s.UpdateClasses(breakpoints, WithUpdateClassesAnimate(false))
	}
}

// horizontalBreakpoints resolves HORIZONTAL_BREAKPOINTS; declared is true
// when the screen (or its class) sets a value (including an empty list).
func (s *Screen) horizontalBreakpoints() ([]ScreenBreakpoint, bool) {
	if s.HorizontalBreakpoints != nil {
		return s.HorizontalBreakpoints, true
	}
	if value, ok := s.classHorizontalBreakpoints(); ok {
		return value, true
	}
	return nil, false
}

// verticalBreakpoints resolves VERTICAL_BREAKPOINTS.
func (s *Screen) verticalBreakpoints() ([]ScreenBreakpoint, bool) {
	if s.VerticalBreakpoints != nil {
		return s.VerticalBreakpoints, true
	}
	if value, ok := s.classVerticalBreakpoints(); ok {
		return value, true
	}
	return nil, false
}

// screenBreakpointClasses returns the breakpoint classes for a dimension
// (Python _get_breakpoint_classes).
func screenBreakpointClasses(dimension int, breakpoints []ScreenBreakpoint) []string {
	sorted := append([]ScreenBreakpoint(nil), breakpoints...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Dimension != sorted[j].Dimension {
			return sorted[i].Dimension > sorted[j].Dimension
		}
		return sorted[i].ClassName > sorted[j].ClassName
	})
	for _, item := range sorted {
		if dimension >= item.Dimension {
			return []string{item.ClassName}
		}
	}
	return nil
}

// OnUpdate handles an Update message (Python _on_update).
func (s *Screen) OnUpdate(message *Update) {
	message.Stop()
	message.PreventDefault()
	if s.compositor != nil && s.compositor.Contains(s.self()) {
		s.addDirtyWidget(message.Widget)
		s.CheckIdle()
	}
}

// OnLayoutMessage handles a LayoutMessage (Python _on_layout).
func (s *Screen) OnLayoutMessage(message *LayoutMessage) {
	message.Stop()
	message.PreventDefault()
	layoutRequired := false
	widget := message.Widget
	for _, ancestor := range screenAncestors(widget) {
		if widgetOf(ancestor) == nil {
			break
		}
		if s.LayoutWidgets == nil {
			s.LayoutWidgets = map[any]map[any]struct{}{}
		}
		if _, ok := s.LayoutWidgets[ancestor]; !ok {
			s.LayoutWidgets[ancestor] = map[any]struct{}{}
		}
		// Note: upstream checks `widget not in self._layout_widgets` (the
		// outer mapping), which is reproduced faithfully.
		if _, ok := s.LayoutWidgets[widget]; !ok {
			s.LayoutWidgets[ancestor][widget] = struct{}{}
			layoutRequired = true
		}
		if styles := layoutWidgetStyles(ancestor); styles == nil || !styles.AutoDimensions() {
			break
		}
		widget = ancestor
	}
	if layoutRequired && s.setLayoutRequiredOnly() {
		s.CheckIdle()
	}
}

// OnUpdateScroll handles an UpdateScroll message (Python _on_update_scroll).
func (s *Screen) OnUpdateScroll(message *UpdateScroll) {
	message.Stop()
	message.PreventDefault()
	s.setScrollRequired()
	s.CheckIdle()
}

// ---------------------------------------------------------------------------
// Tooltip
// ---------------------------------------------------------------------------

// tooltipWidget returns the internal Tooltip child, or nil.
func (s *Screen) tooltipWidget() any {
	if widget, err := s.GetChildByID("textual-tooltip"); err == nil && widget != nil {
		return widget
	}
	for _, child := range s.Children() {
		if dn := domNodeOf(child); dn != nil && dn.HasCSSTypeName("Tooltip") {
			return child
		}
	}
	return nil
}

// UpdateTooltip updates the content of the tooltip (Python _update_tooltip).
func (s *Screen) UpdateTooltip(widget any) {
	tooltip := s.tooltipWidget()
	if tooltip == nil {
		return
	}
	if screenDisplay(tooltip) && screenSameWidget(s.tooltipWidgetRef, widget) {
		s.handleTooltipTimer(widget)
	}
}

// ClearTooltip unconditionally clears any existing tooltip (Python
// _clear_tooltip).
func (s *Screen) ClearTooltip() {
	tooltip := s.tooltipWidget()
	if tooltip == nil {
		return
	}
	if screenDisplay(tooltip) {
		if s.tooltipTimer != nil {
			s.tooltipTimer.Stop()
		}
		screenSetDisplay(tooltip, false)
	}
}

// MaybeClearTooltip checks if the widget under the mouse cursor still pertains
// to the tooltip, and removes it otherwise (Python _maybe_clear_tooltip).
func (s *Screen) MaybeClearTooltip(_ any) {
	if s.tooltipWidgetRef == nil {
		return
	}
	position := screenAppMousePosition(s.appAny())
	underMouse, _, err := s.GetWidgetAt(position.X, position.Y)
	if err != nil {
		return
	}
	if !screenSameWidget(underMouse, s.tooltipWidgetRef) {
		s.ClearTooltip()
	}
}

// handleTooltipTimer updates the tooltip from the widget under the mouse
// (Python _handle_tooltip_timer).
func (s *Screen) handleTooltipTimer(widget any) {
	tooltip := s.tooltipWidget()
	if tooltip == nil {
		return
	}
	var content any
	for _, node := range screenAncestorsWithSelf(widget) {
		w := widgetOf(node)
		if w == nil {
			break
		}
		if w.tooltip != nil {
			content = w.tooltip
			break
		}
	}
	if content == nil {
		screenSetDisplay(tooltip, false)
		return
	}
	screenSetDisplay(tooltip, true)
	screenSetAbsoluteOffset(tooltip, screenAppMousePosition(s.appAny()))
	if hook, ok := domOverride[interface {
		Update(any, ...bool) error
	}](tooltip); ok {
		_ = hook.Update(content)
		return
	}
	if hook, ok := domOverride[interface{ Update(any) }](tooltip); ok {
		hook.Update(content)
		return
	}
	if hook, ok := domOverride[interface{ Update(any) error }](tooltip); ok {
		_ = hook.Update(content)
		return
	}
	if hook, ok := domOverride[interface{ SetContent(any) error }](tooltip); ok {
		_ = hook.SetContent(content)
		return
	}
	if hook, ok := domOverride[interface{ SetContent(any) }](tooltip); ok {
		hook.SetContent(content)
	}
}

// ---------------------------------------------------------------------------
// Mouse handling
// ---------------------------------------------------------------------------

// handleMouseMove handles a MouseMove event (Python _handle_mouse_move).
func (s *Screen) handleMouseMove(event *MouseMove) {
	if event == nil {
		return
	}
	app := s.appAny()
	me := &event.MouseEvent
	widget, hoverWidget, region, err := s.mouseMoveTarget(app, me)
	if err != nil {
		s.handleMouseMoveError(app)
	} else {
		s.handleMouseMoveTarget(event, app, me, widget, hoverWidget, region)
	}
	s.UpdatePointerShape()
}

// mouseMoveTarget resolves the widget under the mouse (or the mouse-captured
// widget) for a mouse move event.
func (s *Screen) mouseMoveTarget(app any, me *MouseEvent) (widget, hoverWidget any, region txgeom.Region, err error) {
	if captured := screenAppMouseCaptured(app); captured != nil {
		widget = captured
		geometry, findErr := s.FindWidget(widget)
		if findErr != nil {
			return nil, nil, txgeom.Region{}, findErr
		}
		return widget, nil, geometry.Region, nil
	}
	hover, err := s.GetHoverWidgetsAt(me.X, me.Y)
	if err != nil || hover == nil {
		return nil, nil, txgeom.Region{}, err
	}
	widget = hover.MouseOver.Widget
	region = hover.MouseOver.Region
	if hover.HoverOver != nil {
		hoverWidget = hover.HoverOver.Widget
	}
	return widget, hoverWidget, region, nil
}

// handleMouseMoveError clears mouse-over state and hides any tooltip.
func (s *Screen) handleMouseMoveError(app any) {
	screenAppSetMouseOver(app, nil, nil)
	if s.tooltipTimer != nil {
		s.tooltipTimer.Stop()
	}
	if screenAppDisableTooltips(app) {
		return
	}
	if tooltip := s.tooltipWidget(); tooltip != nil {
		screenSetDisplay(tooltip, false)
	}
}

// handleMouseMoveTarget dispatches a mouse move event to the hovered widget.
func (s *Screen) handleMouseMoveTarget(event *MouseMove, app any, me *MouseEvent, widget, hoverWidget any, region txgeom.Region) {
	screenAppSetMouseOver(app, widget, hoverWidget)
	s.UpdatePointerShape()
	screenSetHoverStyle(widget, me.Style, app)
	if screenSameWidget(widget, s.self()) {
		s.PostMessage(event)
	} else {
		mouseEvent := translateMouseMoveEvent(event, widget, region)
		mouseEvent.SetForwarded()
		screenForwardEventTo(widget, mouseEvent)
	}
	s.updateTooltipForMouseMove(app, widget)
}

// updateTooltipForMouseMove shows, hides or schedules the widget tooltip
// after a mouse move.
func (s *Screen) updateTooltipForMouseMove(app any, widget any) {
	if screenAppDisableTooltips(app) {
		return
	}
	tooltip := s.tooltipWidget()
	if tooltip == nil {
		return
	}
	if screenSameWidget(s.tooltipWidgetRef, widget) && screenDisplay(tooltip) {
		screenSetDisplay(tooltip, false)
		return
	}
	s.tooltipWidgetRef = widget
	if s.tooltipTimer != nil {
		s.tooltipTimer.Stop()
	}
	target := widget
	s.tooltipTimer = s.SetTimer(
		screenAppTooltipDelay(app),
		func() { s.handleTooltipTimer(target) },
		WithTimerName("tooltip-timer"),
	)
}

// translateMouseMoveEvent returns a mouse move event whose relative
// coordinates are translated to the origin of region (Python
// _translate_mouse_move_event).
func translateMouseMoveEvent(event *MouseMove, widget any, region txgeom.Region) *MouseMove {
	rawX, rawY, rawScreenX, rawScreenY := event.rawCoordinates()
	style := event.Style
	return NewMouseMove(
		widget,
		rawX-float64(region.X),
		rawY-float64(region.Y),
		event.DeltaX,
		event.DeltaY,
		event.Button,
		event.Shift,
		event.Meta,
		event.Ctrl,
		&rawScreenX,
		&rawScreenY,
		&style,
	)
}

// startAutoScroll starts (or updates) auto scrolling (Python
// _start_auto_scroll).
func (s *Screen) startAutoScroll(widget any, direction int, speed float64) {
	if speed <= 0 {
		panic("Speed should be positive and non-zero")
	}
	s.stopAutoScroll()
	linesToScroll := float64(direction) * (screenAppSelectAutoScrollSpeed(s.appAny()) / float64(MaxFPS)) * speed
	scrollCallback := func() {
		if s.SelectState == nil {
			return
		}
		if w := widgetOf(widget); w != nil {
			_ = w.SetScrollY(w.ScrollY() + linesToScroll)
			_ = w.SetScrollTargetY(w.ScrollY())
		}
		s.UpdateSelect()
	}
	scrollCallback()
	s.autoScrollTimer = s.SetInterval(1.0/float64(MaxFPS), scrollCallback)
}

// stopAutoScroll stops any auto scrolling (Python _stop_auto_scroll).
func (s *Screen) stopAutoScroll() {
	if s.autoScrollTimer != nil {
		s.autoScrollTimer.Stop()
		s.autoScrollTimer = nil
	}
}

// checkAutoScroll checks auto-scrolling when selecting (Python
// _check_auto_scroll).
func (s *Screen) checkAutoScroll(selectWidget any, mouseX, mouseY, deltaY float64) {
	app := s.appAny()
	if !screenAppEnableSelectAutoScroll(app) {
		return
	}
	if s.autoScrollTimer == nil && math.Abs(deltaY) < 1 {
		return
	}
	mouseOffset := txgeom.Offset{X: int(mouseX), Y: int(mouseY)}
	scrollLines := screenAppSelectAutoScrollLines(app)
	for _, ancestor := range screenAncestorsWithSelf(selectWidget) {
		if widgetOf(ancestor) == nil {
			break
		}
		if !screenAllowVerticalScroll(ancestor) {
			continue
		}
		ancestorRegion := screenAutoScrollContentRegion(ancestor)
		upRegion, downRegion := GetAutoScrollRegions(ancestorRegion, scrollLines)
		scrollY, maxScrollY := screenScrollYAndMax(ancestor)
		if upRegion.ContainsPoint(mouseOffset) {
			if scrollY > 0 {
				speed := (float64(scrollLines) - (mouseY - float64(upRegion.Y))) / float64(scrollLines)
				if speed != 0 {
					s.startAutoScroll(ancestor, -1, speed)
					return
				}
			}
		} else if downRegion.ContainsPoint(mouseOffset) {
			if scrollY < maxScrollY {
				speed := (mouseY - float64(downRegion.Y)) / float64(scrollLines)
				if speed != 0 {
					s.startAutoScroll(ancestor, 1, speed)
					return
				}
			}
		}
	}
	s.stopAutoScroll()
}

func screenAutoScrollContentRegion(node any) txgeom.Region {
	if hook, ok := domOverride[interface{ ContentRegion() txgeom.Region }](node); ok {
		return hook.ContentRegion()
	}
	return layoutWidgetContentRegion(node)
}

// screenAllowVerticalScroll implements Widget.allow_vertical_scroll.
func screenAllowVerticalScroll(node any) bool {
	if w := widgetOf(node); w != nil {
		return w.callAllowVerticalScroll()
	}
	if provider, ok := node.(interface{ AllowVerticalScroll() bool }); ok {
		return provider.AllowVerticalScroll()
	}
	return false
}

// screenScrollYAndMax returns widget.scroll_y and widget.max_scroll_y.
func screenScrollYAndMax(node any) (float64, float64) {
	if w := widgetOf(node); w != nil {
		scrollY := w.ScrollY()
		if hook, ok := domOverride[interface{ ScrollY() float64 }](node); ok {
			scrollY = hook.ScrollY()
		}
		var maxScrollY float64
		if hook, ok := domOverride[interface{ MaxScrollY() float64 }](node); ok {
			maxScrollY = hook.MaxScrollY()
		} else if hook, ok := domOverride[interface{ MaxScrollY() int }](node); ok {
			maxScrollY = float64(hook.MaxScrollY())
		} else {
			maxScrollY = float64(w.MaxScrollY())
		}
		if maxScrollY < 0 {
			maxScrollY = 0
		}
		return scrollY, maxScrollY
	}
	scrollY := 0.0
	if provider, ok := node.(interface{ ScrollY() float64 }); ok {
		scrollY = provider.ScrollY()
	}
	maxScrollY := 0.0
	if provider, ok := node.(interface{ MaxScrollY() int }); ok {
		maxScrollY = float64(provider.MaxScrollY())
	} else if provider, ok := node.(interface{ MaxScrollY() float64 }); ok {
		maxScrollY = provider.MaxScrollY()
	}
	if maxScrollY < 0 {
		maxScrollY = 0
	}
	return scrollY, maxScrollY
}

// UpdateSelect updates the selection for the current select state (Python
// _update_select).
func (s *Screen) UpdateSelect() {
	s.watchSelectState(s.SelectState)
}

// watchSelectState responds to a user-initiated selection change (Python
// _watch__select_state).
func (s *Screen) watchSelectState(selectState *txselection.SelectState) {
	if selectState == nil {
		s.Selecting = false
		s.refreshSelf()
		return
	}
	s.Selecting = true
	if selectState.End == nil {
		// Pointer hasn't yet moved.
		return
	}
	if !selectState.IsAttachedToDOM() {
		// Widgets may have been removed in the interim.
		s.SelectState = nil
		return
	}
	if selectState.IsSingleContentWidget() {
		startIndex, endOffset, ok := selectState.ContentOffsets()
		if !ok {
			return
		}
		if selectState.Start.ContentWidget == nil {
			return
		}
		selection := txselection.SelectionFromOffsets(startIndex, endOffset.Add(txgeom.Offset{X: 1}))
		s.assignSelections(
			map[any]txselection.Selection{selectState.Start.ContentWidget: selection},
			[]any{selectState.Start.ContentWidget},
		)
		return
	}
	selections := map[any]txselection.Selection{}
	order := make([]any, 0)
	for _, widget := range selectState.WalkSelectedWidgets() {
		selections[widget] = txselection.SelectAll
		order = append(order, widget)
	}
	selectState.ApplyContentSelections(selections)
	s.assignSelections(selections, order)
}

// ForwardEvent forwards an event to the screen or the widget under the mouse
// (Python _forward_event).
func (s *Screen) ForwardEvent(event MessageItem) {
	if event == nil {
		return
	}
	if event.IsForwarded() {
		return
	}
	event.SetForwarded()
	app := s.appAny()

	switch typed := event.(type) {
	case *Enter, *Leave:
		s.PostMessage(event)

	case *MouseMove:
		me := &typed.MouseEvent
		me.Style = s.GetStyleAt(me.ScreenX, me.ScreenY)
		s.handleMouseMove(typed)
		s.updateSelectionEnd(typed)

	case *MouseUp:
		me := &typed.MouseEvent
		if s.MouseDownOffset != nil && *s.MouseDownOffset == me.ScreenOffset() {
			// A click elsewhere should clear the selection.
			selectWidget, _ := s.GetWidgetAndOffsetAt(me.X, me.Y)
			// Exclude scrollbars, so the user may navigate without clearing
			// the selection.
			if selectWidget == nil || !screenHasClass(selectWidget, "-textual-system") {
				s.ClearSelection()
			}
		}
		s.MouseDownOffset = nil
		s.Selecting = false
		s.PostMessage(NewTextSelected())
		s.forwardMouseEventToTarget(typed, &typed.MouseEvent, app)

	case *MouseDown:
		me := &typed.MouseEvent
		if screenAppMouseCaptured(app) == nil {
			s.beginSelection(typed, app)
		}
		s.forwardMouseEventToTarget(typed, me, app)

	case *Click, *MouseScrollDown, *MouseScrollUp, *MouseScrollLeft, *MouseScrollRight:
		me := screenMouseEventOf(event)
		if me != nil {
			s.forwardMouseEventToTarget(event, me, app)
		}

	default:
		s.PostMessage(event)
	}
	s.UpdatePointerShape()
}

// updateSelectionEnd extends the active selection to a mouse move position.
func (s *Screen) updateSelectionEnd(move *MouseMove) {
	if !s.Selecting || s.SelectState == nil {
		return
	}
	me := &move.MouseEvent
	selectWidget, selectOffset := s.GetWidgetAndOffsetAt(me.X, me.Y)
	if selectWidget == nil {
		s.stopAutoScroll()
		return
	}
	container, contentWidget, contentOffset := selectionMouseTarget(selectWidget, selectOffset)
	updated := s.SelectState.UpdateEnd(
		me.ScreenOffset(),
		txselection.SelectEnd{Container: container, ContentWidget: contentWidget, ContentOffset: contentOffset},
	)
	s.SelectState = &updated
	s.watchSelectState(s.SelectState)
	s.checkAutoScroll(selectWidget, me.PointerScreenX, me.PointerScreenY, float64(me.DeltaY))
}

// beginSelection starts a text selection for a mouse down event.
func (s *Screen) beginSelection(down *MouseDown, app any) {
	me := &down.MouseEvent
	offset := me.ScreenOffset()
	s.MouseDownOffset = &offset
	selectWidget, selectOffset := s.GetWidgetAndOffsetAt(me.X, me.Y)
	if selectWidget == nil ||
		!screenAllowSelectWidget(selectWidget) ||
		!screenAllowSelectWidget(s.self()) ||
		!screenAppAllowSelect(app) {
		s.SelectState = nil
		return
	}
	container, contentWidget, contentOffset := selectionMouseTarget(selectWidget, selectOffset)
	containerRegion := layoutWidgetRegion(container)
	containerScrollOffset := layoutWidgetScrollOffset(container)
	state := txselection.NewSelectState(
		me.ScreenOffset(),
		txselection.SelectStart{
			Container:                    container,
			ContainerPointerDelta:        me.ScreenOffset().Sub(containerRegion.Offset()),
			ContainerInitialOffset:       containerRegion.Offset(),
			ContainerInitialScrollOffset: containerScrollOffset,
			ContentWidget:                contentWidget,
			ContentOffset:                contentOffset,
		},
		nil,
	)
	s.SelectState = &state
}

// selectionMouseTarget resolves the selection container, content widget and
// content offset for a widget under the mouse.
func selectionMouseTarget(selectWidget any, selectOffset *txgeom.Offset) (container, contentWidget any, contentOffset *txgeom.Offset) {
	if selectOffset == nil {
		return selectWidget, nil, nil
	}
	contentWidget = selectWidget
	contentOffset = selectOffset
	if domIsScreenNode(contentWidget) {
		container = contentWidget
	} else {
		container = screenParent(contentWidget)
	}
	return container, contentWidget, contentOffset
}

// forwardMouseEventToTarget implements the common MouseEvent branch of
// _forward_event.
func (s *Screen) forwardMouseEventToTarget(event MessageItem, me *MouseEvent, app any) {
	if me == nil {
		s.PostMessage(event)
		return
	}
	var widget any
	var region txgeom.Region
	var err error
	if captured := screenAppMouseCaptured(app); captured != nil {
		widget = captured
		var geometry txgeom.MapGeometry
		geometry, err = s.FindWidget(widget)
		region = geometry.Region
	} else {
		widget, region, err = s.GetWidgetAt(me.X, me.Y)
	}
	if err != nil {
		s.SetFocus(nil)
		return
	}
	if _, isDown := event.(*MouseDown); isDown {
		focusableWidget := s.GetFocusableWidgetAt(me.X, me.Y)
		if focusableWidget != nil && screenFocusOnClick(focusableWidget) {
			s.SetFocus(focusableWidget, false)
		}
	}
	me.Style = s.GetStyleAt(me.ScreenX, me.ScreenY)
	if layoutWidgetLoading(widget) {
		return
	}
	if screenSameWidget(widget, s.self()) {
		event.SetForwarded()
		s.PostMessage(event)
		return
	}
	translated := ApplyMouseOffsetEvent(event, -region.X, -region.Y)
	screenForwardEventTo(widget, translated)
}

// screenForwardEventTo calls widget._forward_event(event).
func screenForwardEventTo(widget any, event MessageItem) {
	if widget == nil {
		return
	}
	if w := widgetOf(widget); w != nil {
		if hook, ok := domOverride[interface{ ForwardEvent(any) }](widget); ok {
			hook.ForwardEvent(event)
			return
		}
		w.ForwardEvent(event)
		return
	}
	if provider, ok := widget.(interface{ ForwardEvent(any) }); ok {
		provider.ForwardEvent(event)
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.PostMessage(event)
	}
}

// screenMouseEventOf returns the embedded MouseEvent of a mouse event.
func screenMouseEventOf(event MessageItem) *MouseEvent {
	switch typed := event.(type) {
	case *MouseMove:
		return &typed.MouseEvent
	case *MouseDown:
		return &typed.MouseEvent
	case *MouseUp:
		return &typed.MouseEvent
	case *Click:
		return &typed.MouseEvent
	case *MouseScrollDown:
		return &typed.MouseEvent
	case *MouseScrollUp:
		return &typed.MouseEvent
	case *MouseScrollLeft:
		return &typed.MouseEvent
	case *MouseScrollRight:
		return &typed.MouseEvent
	case *MouseEvent:
		return typed
	}
	return nil
}

// KeyEscape clears the selection (Python _key_escape).
func (s *Screen) KeyEscape() {
	s.ClearSelection()
}

// updatePointerShape computes and sets the pointer shape (Python
// update_pointer_shape).
func (s *Screen) UpdatePointerShape() {
	if s.Selecting {
		s.setPointerShape(txcsstypes.PointerShapeText)
		return
	}
	widget := s.self()
	if over := screenAppMouseOver(s.appAny()); over != nil {
		widget = over
	}
	pointerShape := txcsstypes.PointerShapeDefault
	for _, node := range screenAncestorsWithSelf(widget) {
		if widgetOf(node) == nil {
			continue
		}
		if layoutWidgetLoading(node) {
			pointerShape = txcsstypes.PointerShapeWait
			break
		}
		if styles := layoutWidgetStyles(node); styles != nil {
			pointerShape = styles.Pointer()
			if pointerShape != txcsstypes.PointerShapeDefault {
				break
			}
		}
	}
	s.setPointerShape(pointerShape)
}

// ---------------------------------------------------------------------------
// Dismiss
// ---------------------------------------------------------------------------

// Dismiss dismisses the screen, optionally with a result (Python dismiss).
func (s *Screen) Dismiss(result ...any) *AwaitComplete {
	var value any
	if len(result) > 0 {
		value = result[0]
	}
	s.screenMu.Lock()
	var callback *ResultCallback
	if count := len(s.resultCallbacks); count > 0 {
		callback = s.resultCallbacks[count-1]
	}
	s.screenMu.Unlock()
	if callback != nil {
		callback.Call(value)
	}
	awaitPop := screenAppPopScreen(s.appAny())
	if awaitPop == nil {
		awaitPop = NothingAwaitComplete()
	}
	awaitPop.SetPreAwaitCallback(func() error {
		if currentActiveMessagePump() == &s.MessagePump {
			return screenErrorFactory(
				"Can't await screen.dismiss() from the screen's message handler; try removing the await keyword.",
			)
		}
		return nil
	})
	return awaitPop
}

// PopUntilActive pops any screens on top of this one until this screen is
// active (Python pop_until_active).
func (s *Screen) PopUntilActive() error {
	if err := screenAppPopToScreen(s.appAny(), s.self()); err != nil {
		return screenErrorFactory(fmt.Sprintf(
			"Can't make %s active as it is not in the current stack.", s.Repr(),
		))
	}
	return nil
}

// ActionDismiss is a wrapper around Dismiss that can be called as an action
// (Python action_dismiss).
func (s *Screen) ActionDismiss(result ...any) error {
	s.flushNextCallbacks()
	s.Dismiss(result...)
	return nil
}

// ---------------------------------------------------------------------------
// View checks
// ---------------------------------------------------------------------------

// CanViewEntire checks if a given widget is fully within the current screen
// (Python can_view_entire).
func (s *Screen) CanViewEntire(widget any) bool {
	if !s.compositorWidgetVisible(widget) {
		return false
	}
	if styles := layoutWidgetStyles(widget); styles != nil && styles.Overlay() == txcsstypes.OverlayScreen {
		return s.Region().ContainsRegion(layoutWidgetRegion(widget))
	}
	return screenWidgetCanViewEntire(s.self(), widget, s)
}

// CanViewPartial checks if a given widget is at least partially within the
// current view (Python can_view_partial).
func (s *Screen) CanViewPartial(widget any) bool {
	if !s.compositorWidgetVisible(widget) {
		return false
	}
	if styles := layoutWidgetStyles(widget); styles != nil && styles.Overlay() == txcsstypes.OverlayScreen {
		return s.Region().ContainsRegion(layoutWidgetRegion(widget))
	}
	return screenWidgetCanViewPartial(s.self(), widget, s)
}

func (s *Screen) compositorWidgetVisible(widget any) bool {
	if s.compositor == nil {
		return false
	}
	_, ok := s.compositor.VisibleWidgets()[widget]
	return ok
}

// screenWidgetCanViewEntire implements Widget.can_view_entire.
func screenWidgetCanViewEntire(root any, widget any, screen *Screen) bool {
	if screenSameWidget(widget, root) {
		return true
	}
	if screen == nil {
		if dn := domNodeOf(widget); dn != nil {
			if sc, ok := dn.Screen().(*Screen); ok {
				screen = sc
			}
		}
	}
	if screen != nil && !screen.compositorWidgetVisible(widget) {
		return false
	}
	region := layoutWidgetRegion(widget)
	node := widget
	for !screenSameWidget(node, root) {
		parent := layoutWidgetParent(node)
		if parent == nil || widgetOf(parent) == nil {
			break
		}
		if !layoutWidgetScrollableContentRegion(parent).ContainsRegion(region) {
			return false
		}
		node = parent
	}
	return true
}

// screenWidgetCanViewPartial implements Widget.can_view_partial.
func screenWidgetCanViewPartial(root any, widget any, screen *Screen) bool {
	if screenSameWidget(widget, root) {
		return true
	}
	if screen == nil {
		if dn := domNodeOf(widget); dn != nil {
			if sc, ok := dn.Screen().(*Screen); ok {
				screen = sc
			}
		}
	}
	if screen != nil && !screen.compositorWidgetVisible(widget) {
		return false
	}
	if !layoutWidgetDisplay(widget) {
		return false
	}
	region := layoutWidgetRegion(widget)
	node := widget
	for !screenSameWidget(node, root) {
		parent := layoutWidgetParent(node)
		if parent == nil || widgetOf(parent) == nil {
			break
		}
		if !region.Overlaps(layoutWidgetScrollableContentRegion(parent)) {
			return false
		}
		node = parent
	}
	return true
}

// ---------------------------------------------------------------------------
// Title validation
// ---------------------------------------------------------------------------

// ValidateTitle ensures the title is a string or nil (Python validate_title).
func (s *Screen) ValidateTitle(title any) any {
	if title == nil {
		return nil
	}
	switch value := title.(type) {
	case string:
		return value
	case *string:
		if value == nil {
			return nil
		}
		return *value
	}
	return fmt.Sprint(title)
}

// ValidateSubTitle ensures the sub-title is a string or nil (Python
// validate_sub_title).
func (s *Screen) ValidateSubTitle(subTitle any) any {
	return s.ValidateTitle(subTitle)
}

// SetTitle sets the title, applying validation.
func (s *Screen) SetTitle(title any) {
	s.Title = s.ValidateTitle(title)
}

// SetSubTitle sets the sub-title, applying validation.
func (s *Screen) SetSubTitle(subTitle any) {
	s.SubTitle = s.ValidateSubTitle(subTitle)
}

// ---------------------------------------------------------------------------
// ModalScreen / SystemModalScreen
// ---------------------------------------------------------------------------

// ModalScreen is a screen with bindings that take precedence over the App's
// key bindings (Python ModalScreen).
type ModalScreen struct {
	Screen
}

// NewModalScreen creates a ModalScreen.
func NewModalScreen(options ...WidgetOption) *ModalScreen {
	screen := &ModalScreen{}
	screen.Init(screen, options...)
	return screen
}

// Init initializes the embedded ModalScreen.
func (m *ModalScreen) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = m
	}
	m.Screen.Init(owner, options...)
	m.modal = true
}

// DOMDefaultCSS returns ModalScreen.DEFAULT_CSS.
func (m *ModalScreen) DOMDefaultCSS() string { return ModalScreenDefaultCSS }

// SystemModalScreen is a variant of ModalScreen for internal use which does
// not inherit CSS (Python SystemModalScreen).
type SystemModalScreen struct {
	ModalScreen
}

// NewSystemModalScreen creates a SystemModalScreen.
func NewSystemModalScreen(options ...WidgetOption) *SystemModalScreen {
	screen := &SystemModalScreen{}
	screen.Init(screen, options...)
	return screen
}

// Init initializes the embedded SystemModalScreen.
func (m *SystemModalScreen) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = m
	}
	m.ModalScreen.Init(owner, options...)
}

// DOMInheritCSS reports that SystemModalScreen does not inherit CSS.
func (m *SystemModalScreen) DOMInheritCSS() bool { return false }

// ---------------------------------------------------------------------------
// Screen helper methods
// ---------------------------------------------------------------------------

// appAny returns the app as an interface value (nil when absent).
func (s *Screen) appAny() any {
	if app := s.App(); app != nil {
		return app
	}
	return nil
}

// appSize returns app.size.
func (s *Screen) appSize() txgeom.Size {
	return layoutAppSize(s.appAny())
}

// safeAppScreen returns app.screen, recovering from panics (Python catches
// ScreenStackError).
func (s *Screen) safeAppScreen() (screen any) {
	app := s.App()
	if app == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			screen = nil
		}
	}()
	return app.Screen()
}

// outerSize returns the screen's outer size (Python Widget.outer_size).
func (s *Screen) outerSize() txgeom.Size {
	if w := widgetOf(s.self()); w != nil {
		if hook, ok := domOverride[interface{ OuterSize() txgeom.Size }](s.self()); ok {
			return hook.OuterSize()
		}
		return w.OuterSize()
	}
	return s.size
}

// refreshSelf requests a repaint of the screen (Python self.refresh()).
func (s *Screen) refreshSelf() {
	if hook, ok := domOverride[interface {
		Refresh(...DOMRefreshOption) *Widget
	}](s.self()); ok {
		hook.Refresh()
		return
	}
	if hook, ok := domOverride[interface{ Refresh() }](s.self()); ok {
		hook.Refresh()
		return
	}
	if w := widgetOf(s.self()); w != nil {
		w.Refresh()
		return
	}
	s.setRepaintRequired()
	s.CheckIdle()
}

// postToWidget posts a message to a widget.
func (s *Screen) postToWidget(widget any, message any) {
	if widget == nil || message == nil {
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.PostMessage(message)
	}
}

// addDirtyWidget marks a widget as dirty.
func (s *Screen) addDirtyWidget(widget any) {
	s.screenMu.Lock()
	if s.dirtyWidgets == nil {
		s.dirtyWidgets = map[any]struct{}{}
	}
	s.dirtyWidgets[widget] = struct{}{}
	s.screenMu.Unlock()
}

// clearDirtyWidgets clears the dirty widgets set.
func (s *Screen) clearDirtyWidgets() {
	s.screenMu.Lock()
	s.dirtyWidgets = map[any]struct{}{}
	s.screenMu.Unlock()
}

// dirtyWidgetsCopyLocked copies dirtyWidgets; caller must hold screenMu.
func (s *Screen) dirtyWidgetsCopyLocked() map[any]struct{} {
	copied := make(map[any]struct{}, len(s.dirtyWidgets))
	for widget := range s.dirtyWidgets {
		copied[widget] = struct{}{}
	}
	return copied
}

// scrollToCenter calls self.scroll_to_center(widget, origin_visible=...).
func (s *Screen) scrollToCenter(widget any, originVisible bool) {
	if hook, ok := domOverride[interface {
		ScrollToCenter(any, ...any)
	}](s.self()); ok {
		hook.ScrollToCenter(widget, WithScrollCenter(true), WithScrollOriginVisible(originVisible))
		return
	}
	if hook, ok := domOverride[interface{ ScrollToCenter(any) }](s.self()); ok {
		hook.ScrollToCenter(widget)
		return
	}
	if w := widgetOf(s.self()); w != nil {
		w.ScrollToCenter(widget, WithScrollCenter(true), WithScrollOriginVisible(originVisible))
	}
}

// scrollToWidget calls self.scroll_to_widget(widget, animate=..., center=...).
func (s *Screen) scrollToWidget(widget any, animate, center bool) {
	if hook, ok := domOverride[interface {
		ScrollToWidget(any, ...any) bool
	}](s.self()); ok {
		hook.ScrollToWidget(widget, WithScrollAnimate(animate), WithScrollCenter(center))
		return
	}
	if hook, ok := domOverride[interface{ ScrollToWidget(any, bool) }](s.self()); ok {
		hook.ScrollToWidget(widget, animate)
		return
	}
	if hook, ok := domOverride[interface{ ScrollToWidget(any) }](s.self()); ok {
		hook.ScrollToWidget(widget)
		return
	}
	if w := widgetOf(s.self()); w != nil {
		w.ScrollToWidget(widget, WithScrollAnimate(animate), WithScrollCenter(center))
	}
}

// ---------------------------------------------------------------------------
// Generic node helpers
// ---------------------------------------------------------------------------

// screenSameWidget compares two widget/node values by identity.
func screenSameWidget(a, b any) bool { return widgetSame(a, b) }

// screenAncestorsWithSelf returns node and its ancestors, nearest first.
func screenAncestorsWithSelf(node any) []any {
	if node == nil {
		return nil
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.AncestorsWithSelf()
	}
	return []any{node}
}

// screenAncestors returns the ancestors of node, nearest first (excluding
// node).
func screenAncestors(node any) []any {
	if node == nil {
		return nil
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.Ancestors()
	}
	return nil
}

// screenParent returns node.parent.
func screenParent(node any) any {
	if node == nil {
		return nil
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.ParentNode()
	}
	return nil
}

// screenWalkWithSelf returns node and all of its descendants.
func screenWalkWithSelf(node any) []any {
	if node == nil {
		return nil
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.WalkChildren(true, false)
	}
	return []any{node}
}

// screenAddClass adds a class to a node.
func screenAddClass(node any, class string) {
	if dn := domNodeOf(node); dn != nil {
		_ = dn.AddClass(class)
		return
	}
	if provider, ok := node.(interface{ AddClass(string) }); ok {
		provider.AddClass(class)
	}
}

// screenRemoveClass removes a class from a node.
func screenRemoveClass(node any, class string) {
	if dn := domNodeOf(node); dn != nil {
		_ = dn.RemoveClass(class)
		return
	}
	if provider, ok := node.(interface{ RemoveClass(string) }); ok {
		provider.RemoveClass(class)
	}
}

// screenHasClass reports whether node has the given class.
func screenHasClass(node any, class string) bool {
	if dn := domNodeOf(node); dn != nil {
		return dn.HasClass(class)
	}
	if provider, ok := node.(interface{ HasClass(string) bool }); ok {
		return provider.HasClass(class)
	}
	return false
}

// screenDisplay reports whether node is displayed.
func screenDisplay(node any) bool {
	if node == nil {
		return false
	}
	if hook, ok := domOverride[interface{ Display() bool }](node); ok {
		return hook.Display()
	}
	if w := widgetOf(node); w != nil {
		return w.Display()
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.Display()
	}
	if provider, ok := node.(interface{ Display() bool }); ok {
		return provider.Display()
	}
	return false
}

// screenSetDisplay sets node.display.
func screenSetDisplay(node any, value bool) {
	if node == nil {
		return
	}
	if w := widgetOf(node); w != nil {
		w.SetDisplay(value)
		return
	}
	if dn := domNodeOf(node); dn != nil {
		dn.SetDisplay(value)
		return
	}
	if provider, ok := node.(interface{ SetDisplay(bool) }); ok {
		provider.SetDisplay(value)
	}
}

// screenSetAbsoluteOffset sets widget.absolute_offset.
func screenSetAbsoluteOffset(node any, offset txgeom.Offset) {
	if node == nil {
		return
	}
	if w := widgetOf(node); w != nil {
		copied := offset
		w.AbsoluteOffset = &copied
		return
	}
	if dn := domNodeOf(node); dn != nil {
		if hook, ok := domOverride[interface{ SetAbsoluteOffset(*txgeom.Offset) }](node); ok {
			copied := offset
			hook.SetAbsoluteOffset(&copied)
			return
		}
	}
	if provider, ok := node.(interface{ SetAbsoluteOffset(*txgeom.Offset) }); ok {
		copied := offset
		provider.SetAbsoluteOffset(&copied)
		return
	}
	if provider, ok := node.(interface{ SetAbsoluteOffset(txgeom.Offset) }); ok {
		provider.SetAbsoluteOffset(offset)
	}
}

// screenSetHoverStyle sets widget.hover_style from a rich style.
func screenSetHoverStyle(node any, richStyle richstyle.Style, _ any) {
	if node == nil {
		return
	}
	if w := widgetOf(node); w != nil {
		if hook, ok := domOverride[interface{ SetHoverStyle(richstyle.Style) error }](node); ok {
			_ = hook.SetHoverStyle(richStyle)
			return
		}
		_ = w.SetHoverStyle(richStyle)
		return
	}
	if dn := domNodeOf(node); dn != nil {
		if hook, ok := domOverride[interface{ SetHoverStyle(richstyle.Style) error }](node); ok {
			_ = hook.SetHoverStyle(richStyle)
			return
		}
	}
	if provider, ok := node.(interface{ SetHoverStyle(richstyle.Style) error }); ok {
		_ = provider.SetHoverStyle(richStyle)
		return
	}
	if provider, ok := node.(interface{ SetHoverStyle(richstyle.Style) }); ok {
		provider.SetHoverStyle(richStyle)
		return
	}
	if provider, ok := node.(interface{ SetHoverStyle(Style) error }); ok {
		_ = provider.SetHoverStyle(StyleFromRichStyle(richStyle))
		return
	}
	if provider, ok := node.(interface{ SetHoverStyle(Style) }); ok {
		provider.SetHoverStyle(StyleFromRichStyle(richStyle))
	}
}

// screenHasHoverStyle reports whether node has a hover style.
func screenHasHoverStyle(node any) bool {
	if node == nil {
		return false
	}
	if dn := domNodeOf(node); dn != nil {
		if hook, ok := domOverride[interface{ HasHoverStyle() bool }](node); ok {
			return hook.HasHoverStyle()
		}
		return dn.HasHoverStyle()
	}
	if provider, ok := node.(interface{ HasHoverStyle() bool }); ok {
		return provider.HasHoverStyle()
	}
	return false
}

// screenNodeIsModal reports whether node.is_modal.
func screenNodeIsModal(node any) bool {
	if node == nil {
		return false
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.IsModal()
	}
	if provider, ok := node.(interface{ IsModal() bool }); ok {
		return provider.IsModal()
	}
	return false
}

// ---------------------------------------------------------------------------
// App integration helpers
// ---------------------------------------------------------------------------

func screenAppAs[T any](app any) (T, bool) {
	var zero T
	if a := appOf(app); a != nil {
		if value, ok := any(a).(T); ok {
			return value, true
		}
	}
	if app != nil {
		if value, ok := app.(T); ok {
			return value, true
		}
	}
	return zero, false
}

func screenAppIsInline(app any) bool {
	if a := appOf(app); a != nil {
		return a.IsInline()
	}
	if provider, ok := app.(interface{ IsInline() bool }); ok {
		return provider.IsInline()
	}
	if provider, ok := app.(interface{ Driver() any }); ok {
		if driver, ok := provider.Driver().(interface{ IsInline() bool }); ok {
			return driver.IsInline()
		}
	}
	return false
}

func screenAppDisableNotifications(app any) bool {
	if provider, ok := screenAppAs[interface{ DisableNotifications() bool }](app); ok {
		return provider.DisableNotifications()
	}
	return false
}

func screenAppDisableTooltips(app any) bool {
	if provider, ok := screenAppAs[interface{ DisableTooltips() bool }](app); ok {
		return provider.DisableTooltips()
	}
	return false
}

func screenAppAllowInMaximizedView(app any) string {
	if provider, ok := screenAppAs[interface{ AllowInMaximizedView() string }](app); ok {
		return provider.AllowInMaximizedView()
	}
	return ""
}

func screenAppSuspendedScreenClass(app any) string {
	if provider, ok := screenAppAs[interface{ SuspendedScreenClass() string }](app); ok {
		return provider.SuspendedScreenClass()
	}
	return ""
}

func screenAppAutoFocus(app any) string {
	if provider, ok := screenAppAs[interface{ AutoFocus() string }](app); ok {
		return provider.AutoFocus()
	}
	return ""
}

func screenAppAppFocus(app any) bool {
	if provider, ok := screenAppAs[interface{ AppFocus() bool }](app); ok {
		return provider.AppFocus()
	}
	return true
}

func screenAppBatchCount(app any) int {
	if provider, ok := screenAppAs[interface{ BatchCount() int }](app); ok {
		return provider.BatchCount()
	}
	return 0
}

func screenAppDOMReady(app any) bool {
	if provider, ok := screenAppAs[interface{ DOMReady() bool }](app); ok {
		return provider.DOMReady()
	}
	return false
}

func screenAppSetDOMReady(app any) {
	if a := appOf(app); a != nil {
		a.SetDOMReady()
		return
	}
	if provider, ok := app.(interface{ SetDOMReady(...bool) }); ok {
		provider.SetDOMReady()
		return
	}
	if provider, ok := app.(interface{ SetDOMReady(bool) }); ok {
		provider.SetDOMReady(true)
	}
}

func screenAppHandleException(app any, err error) {
	if err == nil {
		return
	}
	if a := appOf(app); a != nil {
		a.HandleException(err)
		return
	}
	if host, ok := app.(AppHost); ok {
		host.HandleException(err)
		return
	}
	if provider, ok := app.(interface{ HandleException(error) }); ok {
		provider.HandleException(err)
	}
}

func screenAppPostMessage(app any, message any) {
	if app == nil || message == nil {
		return
	}
	if dn := domNodeOf(app); dn != nil {
		dn.PostMessage(message)
		return
	}
	if provider, ok := app.(interface{ PostMessage(any) bool }); ok {
		provider.PostMessage(message)
	}
}

func screenAppGetInlineHeight(app any) int {
	if provider, ok := screenAppAs[interface{ GetInlineHeight() int }](app); ok {
		return provider.GetInlineHeight()
	}
	return screenAppSize(app).Height
}

func screenAppSize(app any) txgeom.Size { return layoutAppSize(app) }

func screenAppPreviousInlineHeight(app any) (int, bool) {
	if a := appOf(app); a != nil {
		value := a.PreviousInlineHeight()
		if value == nil {
			return 0, false
		}
		return *value, true
	}
	if provider, ok := app.(interface{ PreviousInlineHeight() *int }); ok {
		value := provider.PreviousInlineHeight()
		if value == nil {
			return 0, false
		}
		return *value, true
	}
	if provider, ok := app.(interface{ PreviousInlineHeight() int }); ok {
		return provider.PreviousInlineHeight(), true
	}
	return 0, false
}

func screenAppSetPreviousInlineHeight(app any, height int) {
	if a := appOf(app); a != nil {
		a.SetPreviousInlineHeight(height)
		return
	}
	if provider, ok := app.(interface{ SetPreviousInlineHeight(int) }); ok {
		provider.SetPreviousInlineHeight(height)
	}
}

func screenAppDisplay(app any, screen any, update any) {
	if a := appOf(app); a != nil {
		a.Display(screen, update)
		return
	}
	if provider, ok := app.(interface{ Display(any, any) }); ok {
		provider.Display(screen, update)
	}
}

func screenAppUpdateMouseOver(app any, screen any) {
	if a := appOf(app); a != nil {
		a.UpdateMouseOver(screen)
		return
	}
	if provider, ok := app.(interface{ UpdateMouseOver(any) }); ok {
		provider.UpdateMouseOver(screen)
	}
}

func screenAppSetMouseOver(app any, widget any, hover any) {
	if a := appOf(app); a != nil {
		a.SetMouseOver(widget, hover)
		return
	}
	if provider, ok := app.(interface{ SetMouseOver(any, any) }); ok {
		provider.SetMouseOver(widget, hover)
	}
}

func screenAppSetPointerShape(app any, shape txcsstypes.PointerShape) {
	if a := appOf(app); a != nil {
		a.SetPointerShape(shape)
		return
	}
	if provider, ok := app.(interface{ SetPointerShape(any) }); ok {
		provider.SetPointerShape(shape)
		return
	}
	if provider, ok := app.(interface{ SetPointerShape(txcsstypes.PointerShape) }); ok {
		provider.SetPointerShape(shape)
	}
}

func screenAppMouseCaptured(app any) any {
	if provider, ok := screenAppAs[interface{ MouseCaptured() any }](app); ok {
		return provider.MouseCaptured()
	}
	return nil
}

func screenAppMouseOver(app any) any {
	if provider, ok := screenAppAs[interface{ MouseOver() any }](app); ok {
		return provider.MouseOver()
	}
	return nil
}

func screenAppMousePosition(app any) txgeom.Offset {
	if provider, ok := screenAppAs[interface{ MousePosition() txgeom.Offset }](app); ok {
		return provider.MousePosition()
	}
	return txgeom.Offset{}
}

func screenAppTooltipDelay(app any) float64 {
	if provider, ok := screenAppAs[interface{ TooltipDelay() float64 }](app); ok {
		return provider.TooltipDelay()
	}
	return 0.5
}

func screenAppSelectAutoScrollSpeed(app any) float64 {
	if provider, ok := screenAppAs[interface{ SelectAutoScrollSpeed() float64 }](app); ok {
		return provider.SelectAutoScrollSpeed()
	}
	return 60.0
}

func screenAppEnableSelectAutoScroll(app any) bool {
	if provider, ok := screenAppAs[interface{ EnableSelectAutoScroll() bool }](app); ok {
		return provider.EnableSelectAutoScroll()
	}
	return true
}

func screenAppSelectAutoScrollLines(app any) int {
	if provider, ok := screenAppAs[interface{ SelectAutoScrollLines() int }](app); ok {
		return provider.SelectAutoScrollLines()
	}
	return 3
}

func screenAppAllowSelect(app any) bool {
	if provider, ok := screenAppAs[interface{ AllowSelect() bool }](app); ok {
		return provider.AllowSelect()
	}
	return true
}

func screenAppRefreshNotifications(app any) {
	if a := appOf(app); a != nil {
		a.RefreshNotifications()
		return
	}
	if provider, ok := app.(interface{ RefreshNotifications() }); ok {
		provider.RefreshNotifications()
	}
}

func screenAppCopyToClipboard(app any, text string) {
	if a := appOf(app); a != nil {
		a.CopyToClipboard(text)
		return
	}
	if provider, ok := app.(interface{ CopyToClipboard(string) }); ok {
		provider.CopyToClipboard(text)
	}
}

func screenAppStylesheet(app any) *Stylesheet {
	if provider, ok := screenAppAs[interface{ Stylesheet() *Stylesheet }](app); ok {
		return provider.Stylesheet()
	}
	return nil
}

func screenAppKeymap(app any) txbinding.Keymap {
	if provider, ok := screenAppAs[interface{ Keymap() txbinding.Keymap }](app); ok {
		return provider.Keymap()
	}
	return nil
}

func screenAppBindings(app any) *txbinding.BindingsMap {
	if a := appOf(app); a != nil {
		if bindings := a.Bindings(); bindings != nil {
			return bindings.Copy()
		}
		return txbinding.NewBindingsMapFromBindings()
	}
	if provider, ok := app.(interface{ Bindings() *txbinding.BindingsMap }); ok {
		if bindings := provider.Bindings(); bindings != nil {
			return bindings.Copy()
		}
	}
	return txbinding.NewBindingsMapFromBindings()
}

func screenAppHandleBindingsClash(app any, clashed []txbinding.Binding, node any) {
	if a := appOf(app); a != nil {
		a.HandleBindingsClash(clashed, node)
		return
	}
	if provider, ok := app.(interface {
		HandleBindingsClash([]txbinding.Binding, any)
	}); ok {
		provider.HandleBindingsClash(clashed, node)
	}
}

func screenAppHorizontalBreakpoints(app any) []ScreenBreakpoint {
	if a := appOf(app); a != nil {
		return a.HorizontalBreakpoints()
	}
	if provider, ok := app.(interface{ HorizontalBreakpoints() []ScreenBreakpoint }); ok {
		return provider.HorizontalBreakpoints()
	}
	return nil
}

func screenAppVerticalBreakpoints(app any) []ScreenBreakpoint {
	if a := appOf(app); a != nil {
		return a.VerticalBreakpoints()
	}
	if provider, ok := app.(interface{ VerticalBreakpoints() []ScreenBreakpoint }); ok {
		return provider.VerticalBreakpoints()
	}
	return nil
}

// screenCallScreenResized calls screen._screen_resized(size).
func screenCallScreenResized(screen any, size txgeom.Size) {
	if screen == nil {
		return
	}
	if provider, ok := screen.(interface{ ScreenResized(txgeom.Size) }); ok {
		provider.ScreenResized(size)
		return
	}
	if s := screenOf(screen); s != nil {
		s.ScreenResized(size)
	}
}

// screenAppPopScreen calls app.pop_screen() and returns an AwaitComplete.
func screenAppPopScreen(app any) *AwaitComplete {
	if a := appOf(app); a != nil {
		await, err := a.PopScreen()
		if err != nil {
			return NewAwaitComplete(func() error { return err })
		}
		if await != nil {
			return await
		}
		return NothingAwaitComplete()
	}
	if provider, ok := app.(interface {
		PopScreen() (*AwaitComplete, error)
	}); ok {
		await, err := provider.PopScreen()
		if err != nil {
			return NewAwaitComplete(func() error { return err })
		}
		if await != nil {
			return await
		}
		return NothingAwaitComplete()
	}
	if provider, ok := app.(interface{ PopScreen() *AwaitComplete }); ok {
		if await := provider.PopScreen(); await != nil {
			return await
		}
	}
	return NothingAwaitComplete()
}

// screenAppPopToScreen calls app._pop_to_screen(screen).
func screenAppPopToScreen(app any, screen any) error {
	if a := appOf(app); a != nil {
		return a.PopToScreen(screen)
	}
	if provider, ok := app.(interface{ PopToScreen(any) error }); ok {
		return provider.PopToScreen(screen)
	}
	return nil
}

// screenInBackground reports whether screen is in app._background_screens.
func screenInBackground(app any, screen any) bool {
	for _, background := range layoutAppBackgroundScreens(app) {
		if screenSameWidget(background, screen) {
			return true
		}
	}
	return false
}

// screenSizeUpdated calls widget._size_updated(size, virtual_size,
// container_size, layout).
func screenSizeUpdated(widget any, size, virtualSize, containerSize txgeom.Size, layout bool) bool {
	if widget == nil {
		return false
	}
	if hook, ok := domOverride[interface {
		SizeUpdated(txgeom.Size, txgeom.Size, txgeom.Size, ...bool) bool
	}](widget); ok {
		return hook.SizeUpdated(size, virtualSize, containerSize, layout)
	}
	if hook, ok := domOverride[interface {
		SizeUpdated(txgeom.Size, txgeom.Size, txgeom.Size) bool
	}](widget); ok {
		return hook.SizeUpdated(size, virtualSize, containerSize)
	}
	if w := widgetOf(widget); w != nil {
		return w.SizeUpdated(size, virtualSize, containerSize, layout)
	}
	if provider, ok := widget.(interface {
		SizeUpdated(txgeom.Size, txgeom.Size, txgeom.Size) bool
	}); ok {
		return provider.SizeUpdated(size, virtualSize, containerSize)
	}
	if provider, ok := widget.(interface {
		SizeUpdated(txgeom.Size, txgeom.Size, txgeom.Size, bool) bool
	}); ok {
		return provider.SizeUpdated(size, virtualSize, containerSize, layout)
	}
	return false
}

// ---------------------------------------------------------------------------
// Compositor adapter
// ---------------------------------------------------------------------------

// screenCompositorAdapter adapts the Compositor (compositor.go) to the
// screenCompositor interface used by Screen.
type screenCompositorAdapter struct {
	*Compositor
}

func (a *screenCompositorAdapter) Reflow(parent any, size txgeom.Size) (screenReflowResult, error) {
	result, err := a.Compositor.Reflow(parent, size)
	if err != nil {
		return screenReflowResult{}, err
	}
	return screenReflowResult(result), nil
}

func (a *screenCompositorAdapter) Layers() []screenLayer {
	layers := a.Compositor.Layers()
	result := make([]screenLayer, 0, len(layers))
	for _, layer := range layers {
		result = append(result, screenLayer{
			Widget:        layer.Widget,
			Region:        layer.Geometry.Region,
			Order:         layer.Geometry.Order,
			Clip:          layer.Geometry.Clip,
			VirtualSize:   layer.Geometry.VirtualSize,
			ContainerSize: layer.Geometry.ContainerSize,
			VirtualRegion: layer.Geometry.VirtualRegion,
			DockGutter:    layer.Geometry.DockGutter,
		})
	}
	return result
}

func (a *screenCompositorAdapter) GetOffset(widget any) txgeom.Offset {
	offset, err := a.Compositor.GetOffset(widget)
	if err != nil {
		return txgeom.Offset{}
	}
	return offset
}

func (a *screenCompositorAdapter) GetWidgetsAt(x, y int) []WidgetRegion {
	result := make([]WidgetRegion, 0, 4)
	for item := range a.Compositor.GetWidgetsAt(x, y) {
		result = append(result, item)
	}
	return result
}

func (a *screenCompositorAdapter) VisibleWidgets() map[any]struct{} {
	widgets := a.Compositor.VisibleWidgets().Widgets()
	result := make(map[any]struct{}, len(widgets))
	for _, widget := range widgets {
		result[widget] = struct{}{}
	}
	return result
}

func (a *screenCompositorAdapter) DirtyRegions() []txgeom.Region {
	dirty := a.Compositor.DirtyRegions()
	regions := make([]txgeom.Region, 0, len(dirty))
	for region := range dirty {
		regions = append(regions, region)
	}
	sort.Slice(regions, func(i, j int) bool {
		if regions[i].Y != regions[j].Y {
			return regions[i].Y < regions[j].Y
		}
		if regions[i].X != regions[j].X {
			return regions[i].X < regions[j].X
		}
		if regions[i].Width != regions[j].Width {
			return regions[i].Width < regions[j].Width
		}
		return regions[i].Height < regions[j].Height
	})
	return regions
}

func (a *screenCompositorAdapter) ClearDirtyRegions() { a.Compositor.ClearDirtyRegions() }

func (a *screenCompositorAdapter) RenderUpdate(screenStack []any) any {
	update, err := a.Compositor.RenderUpdate(false, screenStack, false)
	if err != nil || update == nil {
		return nil
	}
	return update
}

func (a *screenCompositorAdapter) RenderInline(size txgeom.Size, screenStack []any, clearScreen bool) any {
	update, err := a.Compositor.RenderInline(size, screenStack, clearScreen)
	if err != nil || update == nil {
		return nil
	}
	return update
}

// Compile-time checks.
var (
	_ InvokeLaterHost        = (*Screen)(nil)
	_ txreactive.SignalOwner = (*Screen)(nil)
)

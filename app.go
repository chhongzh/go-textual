package textual

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txkeys "github.com/chhongzh/go-textualize/keys"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// String literals shared within this file.
const (
	appActionTargetScreen = "screen"
	appDefaultModeName    = "_default"
	appNoneLiteral        = "None"
	appPseudoInline       = "inline"
	appOSWindows          = "windows"
)

// ---------------------------------------------------------------------------
// Logging
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Exceptions
// ---------------------------------------------------------------------------

// AppError is the base class for general App related exceptions.
type AppError struct{ Message string }

// NewAppError creates an AppError.
func NewAppError(message string) *AppError { return &AppError{Message: message} }

// Error implements the error interface.
func (e *AppError) Error() string { return e.Message }

// ScreenError is the base class for exceptions that relate to screens.
type ScreenError struct{ Message string }

// NewScreenError creates a ScreenError.
func NewScreenError(message string) *ScreenError { return &ScreenError{Message: message} }

// Error implements the error interface.
func (e *ScreenError) Error() string { return e.Message }

// ScreenStackError is raised when trying to manipulate the screen stack
// incorrectly.
type ScreenStackError struct{ Message string }

// NewScreenStackError creates a ScreenStackError.
func NewScreenStackError(message string) *ScreenStackError {
	return &ScreenStackError{Message: message}
}

// Error implements the error interface.
func (e *ScreenStackError) Error() string { return e.Message }

// ModeError is the base class for exceptions related to modes.
type ModeError struct{ Message string }

// NewModeError creates a ModeError.
func NewModeError(message string) *ModeError { return &ModeError{Message: message} }

// Error implements the error interface.
func (e *ModeError) Error() string { return e.Message }

// InvalidModeError is raised if there is an issue with a mode name.
type InvalidModeError struct{ Message string }

// NewInvalidModeError creates an InvalidModeError.
func NewInvalidModeError(message string) *InvalidModeError {
	return &InvalidModeError{Message: message}
}

// Error implements the error interface.
func (e *InvalidModeError) Error() string { return e.Message }

// UnknownModeError is raised when attempting to use a mode that is not known.
type UnknownModeError struct{ Message string }

// NewUnknownModeError creates an UnknownModeError.
func NewUnknownModeError(message string) *UnknownModeError {
	return &UnknownModeError{Message: message}
}

// Error implements the error interface.
func (e *UnknownModeError) Error() string { return e.Message }

// ActiveModeError is raised when attempting to remove the currently active
// mode.
type ActiveModeError struct{ Message string }

// NewActiveModeError creates an ActiveModeError.
func NewActiveModeError(message string) *ActiveModeError {
	return &ActiveModeError{Message: message}
}

// Error implements the error interface.
func (e *ActiveModeError) Error() string { return e.Message }

// SuspendNotSupported is raised if suspending the application is not supported.
type SuspendNotSupported struct{ Message string }

// NewSuspendNotSupported creates a SuspendNotSupported error.
func NewSuspendNotSupported(message string) *SuspendNotSupported {
	return &SuspendNotSupported{Message: message}
}

// Error implements the error interface.
func (e *SuspendNotSupported) Error() string { return e.Message }

// InvalidThemeError is raised when an invalid theme is set.
type InvalidThemeError struct{ Message string }

// NewInvalidThemeError creates an InvalidThemeError.
func NewInvalidThemeError(message string) *InvalidThemeError {
	return &InvalidThemeError{Message: message}
}

// Error implements the error interface.
func (e *InvalidThemeError) Error() string { return e.Message }

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// SystemCommand is the Go name of Python's app.SystemCommand named tuple. The
// SystemCommandEntry type is defined in system_commands.go.
type SystemCommand = SystemCommandEntry

// ComposeResult is the type returned by App.Compose (Python's ComposeResult).
type ComposeResult = []any

// RenderResult is the result of a render method (Python's RenderResult).
type RenderResult = any

// AutopilotCallbackType is the signature of callbacks that drive a Pilot
// (Python's AutopilotCallbackType). It accepts any so that it may be satisfied
// by func(*Pilot) error without app.go depending on pilot.go.
type AutopilotCallbackType = any

// AppBreakpoint is a responsive breakpoint (minimum size and CSS class).
//
// It mirrors a Python breakpoint tuple such as (80, "wide") in
// HORIZONTAL_BREAKPOINTS / VERTICAL_BREAKPOINTS. Use NewAppBreakpoint to
// construct one, or set DOMHorizontalBreakpoints / DOMVerticalBreakpoints on
// the embedding type (returning []ScreenBreakpoint or []AppBreakpoint).
type AppBreakpoint struct {
	// Minimum is the minimum terminal dimension (width for horizontal
	// breakpoints, height for vertical breakpoints).
	Minimum int
	// Class is the CSS class added when the breakpoint matches.
	Class string
}

// NewAppBreakpoint creates an AppBreakpoint.
func NewAppBreakpoint(minimum int, class string) AppBreakpoint {
	return AppBreakpoint{Minimum: minimum, Class: class}
}

// appBreakpoint is the legacy internal name for AppBreakpoint.
type appBreakpoint = AppBreakpoint

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

type appConfig struct {
	driverClass               DriverFactory
	hasDriverClass            bool
	cssPath                   any
	hasCSSPath                bool
	watchCSS                  bool
	ansiColor                 *bool
	title                     *string
	subTitle                  *string
	css                       *string
	defaultCSS                *string
	bindings                  []txbinding.BindingType
	hasBindings               bool
	screens                   map[string]any
	modes                     map[string]any
	defaultMode               *string
	enableCommandPalette      *bool
	commandPaletteBind        *string
	commandPaletteDisp        *string
	notificationTimeout       *float64
	compose                   func() []any
	autoFocus                 *string
	allowSelect               *bool
	escapeToMinimize          *bool
	inlinePadding             *int
	closeTimeout              *float64
	hasCloseTimeout           bool
	tooltipDelay              *float64
	bindingGroupTitle         *string
	suspendedScreenClass      *string
	clickChainThreshold       *float64
	pauseGCOnScroll           *bool
	enableSelectAutoScr       *bool
	selectAutoScrollLine      *int
	selectAutoScrollSpd       *float64
	allowInMaximizedView      *string
	horizontalBreakpoints     []appBreakpoint
	hasHorizontalBP           bool
	verticalBreakpoints       []appBreakpoint
	hasVerticalBP             bool
	commands                  []any
	hasCommands               bool
	animationLevel            *txcontracts.AnimationLevel
	defaultModeValue          string
	enableCommandPaletteValue bool
	slogLogger                *slog.Logger
	logWriter                 io.Writer
	logLevel                  *slog.Level
}

// AppOption configures an App constructed with NewApp or Init.
type AppOption func(*appConfig)

// WithAppDriverClass sets the driver class (Python driver_class).
func WithAppDriverClass(factory DriverFactory) AppOption {
	return func(c *appConfig) { c.driverClass = factory; c.hasDriverClass = true }
}

// WithAppCSSPath sets the CSS file path(s) (Python css_path). path may be a
// string, []string, or fmt.Stringer.
func WithAppCSSPath(path any) AppOption {
	return func(c *appConfig) { c.cssPath = path; c.hasCSSPath = true }
}

// WithAppCSSPaths sets multiple CSS file paths.
func WithAppCSSPaths(paths ...string) AppOption {
	copied := append([]string(nil), paths...)
	return func(c *appConfig) { c.cssPath = copied; c.hasCSSPath = true }
}

// WithAppWatchCSS enables watching CSS files for changes (Python watch_css).
func WithAppWatchCSS(watch bool) AppOption {
	return func(c *appConfig) { c.watchCSS = watch }
}

// WithAppAnsiColor sets whether ANSI colors are allowed (Python ansi_color).
func WithAppAnsiColor(ansiColor bool) AppOption {
	return func(c *appConfig) { c.ansiColor = &ansiColor }
}

// WithAppTitle sets the initial title.
func WithAppTitle(title string) AppOption {
	return func(c *appConfig) { c.title = &title }
}

// WithAppSubTitle sets the initial sub-title.
func WithAppSubTitle(subTitle string) AppOption {
	return func(c *appConfig) { c.subTitle = &subTitle }
}

// WithAppCSS sets the inline CSS (Python CSS).
func WithAppCSS(css string) AppOption {
	return func(c *appConfig) { c.css = &css }
}

// WithAppDefaultCSS sets the DEFAULT_CSS (Python DEFAULT_CSS).
func WithAppDefaultCSS(css string) AppOption {
	return func(c *appConfig) { c.defaultCSS = &css }
}

// WithAppBindings sets the app bindings (Python BINDINGS).
func WithAppBindings(bindings ...txbinding.BindingType) AppOption {
	return func(c *appConfig) {
		c.bindings = append([]txbinding.BindingType(nil), bindings...)
		c.hasBindings = true
	}
}

// WithAppScreens sets the installed screens (Python SCREENS).
func WithAppScreens(screens map[string]any) AppOption {
	return func(c *appConfig) { c.screens = screens }
}

// WithAppModes sets the app modes (Python MODES).
func WithAppModes(modes map[string]any) AppOption {
	return func(c *appConfig) { c.modes = modes }
}

// WithAppDefaultMode sets the default mode name (Python DEFAULT_MODE).
func WithAppDefaultMode(mode string) AppOption {
	return func(c *appConfig) { c.defaultMode = &mode }
}

// WithAppEnableCommandPalette sets whether the command palette is enabled.
func WithAppEnableCommandPalette(enabled bool) AppOption {
	return func(c *appConfig) { c.enableCommandPalette = &enabled }
}

// WithAppCommandPaletteBinding sets the command palette key binding.
func WithAppCommandPaletteBinding(key string) AppOption {
	return func(c *appConfig) { c.commandPaletteBind = &key }
}

// WithAppCommandPaletteDisplay sets the command palette key display.
func WithAppCommandPaletteDisplay(display string) AppOption {
	return func(c *appConfig) { c.commandPaletteDisp = &display }
}

// WithAppNotificationTimeout sets the default notification timeout.
func WithAppNotificationTimeout(timeout float64) AppOption {
	return func(c *appConfig) { c.notificationTimeout = &timeout }
}

// WithAppCompose sets the app's Compose function (useful when not embedding
// App in a named type).
func WithAppCompose(compose func() []any) AppOption {
	return func(c *appConfig) { c.compose = compose }
}

// WithAppAutoFocus sets the auto focus selector (Python AUTO_FOCUS).
func WithAppAutoFocus(selector string) AppOption {
	return func(c *appConfig) { c.autoFocus = &selector }
}

// WithAppAllowSelect sets ALLOW_SELECT.
func WithAppAllowSelect(allow bool) AppOption {
	return func(c *appConfig) { c.allowSelect = &allow }
}

// WithAppEscapeToMinimize sets ESCAPE_TO_MINIMIZE.
func WithAppEscapeToMinimize(escape bool) AppOption {
	return func(c *appConfig) { c.escapeToMinimize = &escape }
}

// WithAppInlinePadding sets INLINE_PADDING.
func WithAppInlinePadding(padding int) AppOption {
	return func(c *appConfig) { c.inlinePadding = &padding }
}

// WithAppCloseTimeout sets CLOSE_TIMEOUT (a negative value means no timeout).
func WithAppCloseTimeout(timeout float64) AppOption {
	return func(c *appConfig) { c.closeTimeout = &timeout; c.hasCloseTimeout = true }
}

// WithAppTooltipDelay sets TOOLTIP_DELAY.
func WithAppTooltipDelay(delay float64) AppOption {
	return func(c *appConfig) { c.tooltipDelay = &delay }
}

// WithAppBindingGroupTitle sets BINDING_GROUP_TITLE.
func WithAppBindingGroupTitle(title string) AppOption {
	return func(c *appConfig) { c.bindingGroupTitle = &title }
}

// WithAppSuspendedScreenClass sets SUSPENDED_SCREEN_CLASS.
func WithAppSuspendedScreenClass(class string) AppOption {
	return func(c *appConfig) { c.suspendedScreenClass = &class }
}

// WithAppClickChainTimeThreshold sets CLICK_CHAIN_TIME_THRESHOLD.
func WithAppClickChainTimeThreshold(threshold float64) AppOption {
	return func(c *appConfig) { c.clickChainThreshold = &threshold }
}

// WithAppAnimationLevel sets the animation level.
func WithAppAnimationLevel(level txcontracts.AnimationLevel) AppOption {
	return func(c *appConfig) { c.animationLevel = &level }
}

// WithAppBreakpoints sets horizontal and vertical breakpoints.
func WithAppBreakpoints(horizontal, vertical []AppBreakpoint) AppOption {
	return func(c *appConfig) {
		c.horizontalBreakpoints = horizontal
		c.hasHorizontalBP = true
		c.verticalBreakpoints = vertical
		c.hasVerticalBP = true
	}
}

// WithAppHorizontalBreakpoints sets horizontal breakpoints only.
func WithAppHorizontalBreakpoints(horizontal []AppBreakpoint) AppOption {
	return func(c *appConfig) {
		c.horizontalBreakpoints = horizontal
		c.hasHorizontalBP = true
	}
}

// WithAppVerticalBreakpoints sets vertical breakpoints only.
func WithAppVerticalBreakpoints(vertical []AppBreakpoint) AppOption {
	return func(c *appConfig) {
		c.verticalBreakpoints = vertical
		c.hasVerticalBP = true
	}
}

// WithAppSlogLogger sets the slog.Logger used by the app (instead of the
// default handler that writes to the log writer, TEXTUAL_LOG and devtools).
func WithAppSlogLogger(logger *slog.Logger) AppOption {
	return func(c *appConfig) { c.slogLogger = logger }
}

// WithAppLogWriter sets the io.Writer that receives Textual-formatted log
// records written by the app's slog logger.
func WithAppLogWriter(writer io.Writer) AppOption {
	return func(c *appConfig) { c.logWriter = writer }
}

// WithAppLogLevel sets the minimum slog level handled by the app's default
// logger. The default is slog.LevelDebug (all app records are written).
func WithAppLogLevel(level slog.Level) AppOption {
	return func(c *appConfig) { c.logLevel = &level }
}

// WithAppScreenBreakpoints sets horizontal and vertical breakpoints using
// ScreenBreakpoint values (the same shape returned by
// DOMHorizontalBreakpoints / DOMVerticalBreakpoints).
func WithAppScreenBreakpoints(horizontal, vertical []ScreenBreakpoint) AppOption {
	return func(c *appConfig) {
		c.horizontalBreakpoints = appBreakpointsFromScreen(horizontal)
		c.hasHorizontalBP = true
		c.verticalBreakpoints = appBreakpointsFromScreen(vertical)
		c.hasVerticalBP = true
	}
}

// appBreakpointsFromScreen converts ScreenBreakpoint values to AppBreakpoint.
func appBreakpointsFromScreen(values []ScreenBreakpoint) []AppBreakpoint {
	if values == nil {
		return nil
	}
	result := make([]AppBreakpoint, len(values))
	for index, value := range values {
		result[index] = AppBreakpoint{Minimum: value.Dimension, Class: value.ClassName}
	}
	return result
}

// ---------------------------------------------------------------------------
// App
// ---------------------------------------------------------------------------

// App is the base class for Textual applications.
//
// To subclass the app, embed App in your own struct and call Init:
//
//	type MyApp struct {
//	    textual.App
//	}
//
//	func NewMyApp() *MyApp {
//	    app := &MyApp{}
//	    app.App.Init(app)
//	    return app
//	}
type App struct {
	DOMNode

	mu sync.Mutex

	// Options / class configuration.
	config        appConfig
	classTitle    *string
	classSubTitle *string

	// Features.
	features      map[txpycompat.FeatureFlag]struct{}
	featuresMap   map[string]bool
	startTime     float64
	driverFactory DriverFactory

	// Themes & filters.
	registeredThemes     map[string]*Theme
	themeVariables       map[string]string
	themeValidationError error
	filters              []Filter
	noColor              bool

	// Console.
	console      *richconsole.Console
	errorConsole *richconsole.Console

	// Driver.
	driver DriverInterface

	// Screens & modes.
	screenStacks     map[string][]any
	currentMode      string
	installedScreens map[string]any
	modes            map[string]any
	composeScreen    any

	// Lifecycle.
	exitRenderables   []any
	registry          map[any]struct{}
	registryMu        sync.Mutex
	exception         error
	exceptionEvent    chan struct{}
	exceptionOnce     sync.Once
	returnValue       any
	returnCode        *int
	exit              bool
	domReady          bool
	batchCount        int
	exitRenderablesMu sync.Mutex
	runConfig         runConfig
	shuttingDown      atomic.Bool
	shutdownOnce      sync.Once
	runMu             sync.Mutex
	loopDone          chan struct{}

	// Messaging / input state.
	mouseOver                   any
	hoverOver                   any
	mouseCaptured               any
	mousePosition               txgeom.Offset
	mousePositionHighResolution [2]float64
	mouseDownWidget             any
	clickChainLastOffset        *txgeom.Offset
	clickChainLastTime          *float64
	chainedClicks               int
	previousCursorPosition      txgeom.Offset
	cursorPosition              txgeom.Offset

	// Actions & bindings.
	actionTargets map[string]bool
	keymap        txbinding.Keymap

	// Animation.
	animator *Animator
	animate  *AnimatorBinding

	// Workers.
	workers *WorkerManager

	// CSS.
	stylesheet     *Stylesheet
	cssPath        []string
	cssHasErrors   bool
	cssUpdateCount int
	watchCSS       bool

	// Reactives.
	titleReactive          *txreactive.Reactive[string]
	subTitleReactive       *txreactive.Reactive[string]
	appFocusReactive       *txreactive.Reactive[bool]
	themeReactive          *txreactive.Reactive[string]
	ansiThemeDarkReactive  *txreactive.Reactive[*richcolor.TerminalTheme]
	ansiThemeLightReactive *txreactive.Reactive[*richcolor.TerminalTheme]
	ansiColorReactive      *txreactive.Reactive[*bool]

	// Signals.
	themeChangedSignal *txreactive.Signal[*Theme]
	appSuspendSignal   *txreactive.Signal[*App]
	appResumeSignal    *txreactive.Signal[*App]
	modeChangeSignal   *txreactive.Signal[string]
	screenChangeSignal *txreactive.Signal[any]

	// Misc state.
	useCommandPalette       bool
	commandPalette          any
	slogLogger              atomic.Pointer[slog.Logger]
	logSinkMu               sync.Mutex
	logSinkValue            LogSink
	scrollSensitivityX      float64
	scrollSensitivityY      float64
	animationLevel          txcontracts.AnimationLevel
	disableTooltips         bool
	disableNotifications    bool
	lastFocusedOnAppBlur    any
	previousInlineHeight    *int
	resizeEvent             *Resize
	sizeValue               *txgeom.Size
	clipboard               string
	supportsSmoothScrolling bool
	syncAvailable           atomic.Bool
	realtimeAnimationCount  int
	resizeTimer             *Timer
	capturePrint            map[any][2]bool
	capturePrintMu          sync.Mutex
	originalStdout          io.Writer
	originalStderr          io.Writer
	notifications           []any
	notificationsMu         sync.Mutex
	recomposeRequired       bool
	devtools                any
	devtoolsRedirector      any
	_startTimeSet           bool

	// Widget message pump start scheduling. During app startup (and while an
	// app operation such as pushing a screen is in progress) widget pumps are
	// started after the operation completes so that stylesheet updates never
	// race with the widget's own message loop.
	deferredStartMu sync.Mutex
	deferredStarts  []any
	deferStartDepth int
	startupFinished bool

	// startupGateMu guards the initial screen's Mount gate. During startup,
	// the screen's Mount event is held until App.OnMount has run, matching
	// Python's child -> App.on_mount -> Screen -> ScreenResume order.
	startupGateMu         sync.Mutex
	startupScreenGate     chan struct{}
	startupScreenComposed chan struct{}
	startupScreenOnce     sync.Once
}

// appStructType is the reflect type of App, used to stop scanning the user's
// embedding chain for overrides.
var appStructType = reflect.TypeOf(App{})

// appNullFile is a file-like object where writes go nowhere (Python's
// _NullFile). It is used by the app's internal console.
type appNullFile struct{}

func (appNullFile) Write(data []byte) (int, error) { return len(data), nil }

// NewTextualApp creates and initializes an App.
//
// Note: the name NewApp is taken by getters.NewApp (the Go port of
// textual.getters.app), so the App constructor uses this name instead.
func NewTextualApp(options ...AppOption) *App {
	app := &App{}
	app.Init(app, options...)
	return app
}

// NewApplication is an alias for NewTextualApp.
func NewApplication(options ...AppOption) *App { return NewTextualApp(options...) }

// Init initializes a zero-value App. When App is embedded in a user struct,
// owner should be the outer struct pointer (so that handler discovery and
// overrides work); when owner is nil the app itself is used.
func (a *App) Init(owner any, options ...AppOption) {
	if owner == nil {
		owner = a
	}
	a.startTime = GetTime()
	a._startTimeSet = true

	// Default configuration.
	config := appConfig{
		watchCSS: false,
	}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	a.config = config

	// Read class-level configuration from the user's type.
	a.applyClassConfig(owner)

	// Features.
	a.features = txpycompat.ParseFeatures(os.Getenv("TEXTUAL"))
	a.featuresMap = make(map[string]bool, len(a.features))
	for flag := range a.features {
		a.featuresMap[string(flag)] = true
	}

	// Initialize basic maps before DOMNode.Init (which merges bindings, which
	// may consult class metadata).
	a.registeredThemes = map[string]*Theme{}
	a.screenStacks = map[string][]any{}
	if a.installedScreens == nil {
		a.installedScreens = map[string]any{}
	}
	a.registry = map[any]struct{}{}
	a.actionTargets = map[string]bool{"app": true, appActionTargetScreen: true, "focused": true}
	a.capturePrint = map[any][2]bool{}
	a.originalStdout = os.Stdout
	a.originalStderr = os.Stderr
	a.exceptionEvent = make(chan struct{})

	// DOMNode.__init__(classes=self.DEFAULT_CLASSES)
	classes := a.defaultClasses(owner)
	domOptions := make([]DOMNodeOption, 0, 1)
	if classes != "" {
		domOptions = append(domOptions, WithDOMClasses(classes))
	}
	a.DOMNode.Init(owner, nil, domOptions...)

	// Bind reactives.
	a.bindReactives(owner)

	// Register built-in themes.
	for _, theme := range BuiltinThemes {
		a.registerThemeInternal(theme)
	}
	themeName := a.themeReactive.Get()
	if themeName == "" {
		themeName = DefaultTheme
	}
	_ = a.themeReactive.SetRaw(themeName)
	_ = a.ansiThemeDarkReactive.SetRaw(txansi.Monokai)
	_ = a.ansiThemeLightReactive.SetRaw(txansi.Alabaster)

	// ansi_color reactive and filters.
	_ = a.ansiColorReactive.SetRaw(a.config.ansiColor)
	environ := appEnvironWithoutNoColor()
	a.initFilters()

	// Console.
	a.initConsoles(environ)

	// Workers.
	a.workers = NewWorkerManager(a)

	// Driver factory.
	if a.config.hasDriverClass && a.config.driverClass != nil {
		a.driverFactory = a.config.driverClass
	} else {
		a.driverFactory = a.getDriverClass()
	}

	// Screen stacks and modes.
	a.currentMode = a.config.defaultModeValue
	if a.currentMode == "" {
		a.currentMode = appDefaultModeName
	}
	a.screenStacks[a.currentMode] = []any{}
	for name, screen := range a.installedScreens {
		_ = name
		_ = screen
	}
	// Modes working copy.
	a.modes = map[string]any{}
	for name, mode := range a.config.modes {
		a.modes[name] = mode
	}
	a.mouseOver = nil
	a.scrollSensitivityX = 4.0
	a.scrollSensitivityY = 2.0

	// Animator.
	a.animator = NewAnimator(a)
	a.animate = a.animator.Bind(a)

	// Title and sub-title.
	var title string
	switch {
	case a.config.title != nil:
		title = *a.config.title
	case a.classTitle != nil:
		title = *a.classTitle
	default:
		title = domClassName(reflect.TypeOf(owner))
	}
	_ = a.titleReactive.Set(title)
	subTitle := ""
	if a.config.subTitle != nil {
		subTitle = *a.config.subTitle
	} else if a.classSubTitle != nil {
		subTitle = *a.classSubTitle
	}
	_ = a.subTitleReactive.Set(subTitle)

	// Command palette.
	a.useCommandPalette = a.config.enableCommandPaletteValue
	if a.useCommandPalette {
		a.addCommandPaletteBinding()
	}

	// Logger: build the app's default slog logger up front.
	a.initSlogLogger()

	// Stylesheet variables come from the current theme.
	variables := a.GetCSSVariables()
	a.stylesheet = NewStylesheet(WithStylesheetVariables(variables))

	// CSS paths.
	cssPaths := appCSSPaths(a.config.cssPath, a)
	a.cssPath = cssPaths
	a.watchCSS = a.config.watchCSS || a.Debug()

	// Animation level.
	if a.config.animationLevel != nil {
		a.animationLevel = *a.config.animationLevel
	} else {
		a.animationLevel = TextualAnimations
	}

	// Signals.
	a.initSignals()

	// Initial dark/light classes.
	a.initThemeClasses()
}

// initFilters configures the app's output filters from the active ANSI theme
// and the environment.
func (a *App) initFilters() {
	a.noColor = environHasNoColor()
	filters := []Filter{NewANSIToTruecolor(a.ANSITheme(), !a.NativeANSIColor())}
	if a.noColor {
		if a.NativeANSIColor() {
			filters = append(filters, NewNoColor())
		} else {
			filters = append(filters, NewMonochrome())
		}
	}
	for _, filterName := range strings.Split(Filters, ",") {
		if strings.ToLower(strings.TrimSpace(filterName)) == "dim" {
			filters = append(filters, NewDimFilter())
		}
	}
	a.filters = filters
}

// initConsoles builds the app's main and error consoles.
func (a *App) initConsoles(environ map[string]string) {
	a.console = richconsole.NewConsole(
		richconsole.WithColorSystem(ColorSystem),
		richconsole.WithFile(appNullFile{}),
		richconsole.WithMarkup(true),
		richconsole.WithHighlight(false),
		richconsole.WithEmoji(false),
		richconsole.WithLegacyWindows(false),
		richconsole.WithEnviron(environ),
		richconsole.WithForceTerminal(true),
		richconsole.WithSafeBox(false),
		richconsole.WithSoftWrap(false),
	)
	a.errorConsole = richconsole.NewConsole(
		richconsole.WithMarkup(false),
		richconsole.WithHighlight(false),
		richconsole.WithStderr(true),
	)
}

// initSignals creates the app's built-in signals.
func (a *App) initSignals() {
	a.themeChangedSignal = txreactive.NewSignal[*Theme](a, "theme-changed")
	a.appSuspendSignal = txreactive.NewSignal[*App](a, "app-suspend")
	a.appResumeSignal = txreactive.NewSignal[*App](a, "app-resume")
	a.modeChangeSignal = txreactive.NewSignal[string](a, "mode-change")
	a.screenChangeSignal = txreactive.NewSignal[any](a, "screen-change")
}

// initThemeClasses applies the initial dark/light and theme classes.
func (a *App) initThemeClasses() {
	currentTheme := a.CurrentTheme()
	_ = a.SetClass(currentTheme.Dark, "-dark-mode")
	_ = a.SetClass(!currentTheme.Dark, "-light-mode")
	_ = a.UpdateClasses(map[string]bool{
		"-theme-" + currentTheme.Name: true,
	}, WithUpdateClassesUpdate(false))
}

// appEnvironWithoutNoColor copies os.Environ into a map (Python's
// environ=dict(os.environ) with NO_COLOR popped).
func appEnvironWithoutNoColor() map[string]string {
	environ := map[string]string{}
	for _, entry := range os.Environ() {
		if index := strings.IndexByte(entry, '='); index >= 0 {
			environ[entry[:index]] = entry[index+1:]
		}
	}
	delete(environ, "NO_COLOR")
	return environ
}

func environHasNoColor() bool {
	_, ok := os.LookupEnv("NO_COLOR")
	return ok
}

// appCSSPaths converts a CSS path value to relative path strings.
func appCSSPaths(cssPath any, app *App) []string {
	list, err := CSSPathTypeAsList(cssPath)
	if err != nil {
		return nil
	}
	result := make([]string, 0, len(list))
	for _, path := range list {
		relative, err := MakePathObjectRelative(path, app)
		if err != nil {
			result = append(result, path)
			continue
		}
		result = append(result, relative)
	}
	return result
}

// ---------------------------------------------------------------------------
// Class configuration resolution
// ---------------------------------------------------------------------------

// classTitle etc. store values read from the user's embedding type.
// (Declared on App so they can be populated in Init.)

// App class option providers. Each option is a typed DOM* method declared on
// the user's embedding type; appOwnerProvider walks only the user's types
// (stopping before App itself) so base implementations are never selected.

type appDefaultModeProvider interface{ DOMDefaultMode() string }
type appTitleProvider interface{ DOMTitle() string }
type appSubTitleProvider interface{ DOMSubTitle() string }
type appCSSPathProvider interface{ DOMCSSPath() any }
type appCSSProvider interface{ DOMCSS() string }
type appDefaultCSSProvider interface{ DOMDefaultCSS() string }
type appBindingsProvider interface {
	DOMBindings() []txbinding.BindingType
}
type appScreensProvider interface{ DOMScreens() map[string]any }
type appModesProvider interface{ DOMModes() map[string]any }
type appEnableCommandPaletteProvider interface{ DOMEnableCommandPalette() bool }
type appCommandPaletteBindingProvider interface{ DOMCommandPaletteBinding() string }
type appCommandPaletteDisplayProvider interface{ DOMCommandPaletteDisplay() string }
type appNotificationTimeoutProvider interface{ DOMNotificationTimeout() float64 }
type appAutoFocusProvider interface{ DOMAutoFocus() string }
type appAllowSelectProvider interface{ DOMAllowSelect() bool }
type appEscapeToMinimizeProvider interface{ DOMEscapeToMinimize() bool }
type appEscapeToMinimizePtrProvider interface{ DOMEscapeToMinimize() *bool }
type appInlinePaddingProvider interface{ DOMInlinePadding() int }
type appCloseTimeoutProvider interface{ DOMCloseTimeout() float64 }
type appTooltipDelayProvider interface{ DOMTooltipDelay() float64 }
type appBindingGroupTitleProvider interface{ DOMBindingGroupTitle() string }
type appSuspendedScreenClassProvider interface{ DOMSuspendedScreenClass() string }
type appClickChainTimeThresholdProvider interface{ DOMClickChainTimeThreshold() float64 }
type appPauseGCOnScrollProvider interface{ DOMPauseGCOnScroll() bool }
type appEnableSelectAutoScrollProvider interface{ DOMEnableSelectAutoScroll() bool }
type appSelectAutoScrollLinesProvider interface{ DOMSelectAutoScrollLines() int }
type appSelectAutoScrollSpeedProvider interface{ DOMSelectAutoScrollSpeed() float64 }
type appAllowInMaximizedViewProvider interface{ DOMAllowInMaximizedView() string }
type appHorizontalBreakpointsProvider interface{ DOMHorizontalBreakpoints() []AppBreakpoint }
type appHorizontalBreakpointsScreenProvider interface{ DOMHorizontalBreakpoints() []ScreenBreakpoint }
type appVerticalBreakpointsProvider interface{ DOMVerticalBreakpoints() []AppBreakpoint }
type appVerticalBreakpointsScreenProvider interface{ DOMVerticalBreakpoints() []ScreenBreakpoint }
type appCommandsProvider interface{ DOMCommands() []any }
type appDefaultClassesProvider interface{ DOMDefaultClasses() string }

// appOuterNodes returns the type nodes of the user's embedding types, stopping
// before the base App type.
func appOuterNodes(owner any) []typeNode {
	if owner == nil {
		return nil
	}
	chain := buildTypeChain(owner)
	nodes := make([]typeNode, 0, len(chain))
	for _, node := range chain {
		if domDerefType(node.typ) == appStructType || isMessagePumpType(node.typ) || domIsBaseDOMNodeType(node.typ) {
			break
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// appOwnerProvider returns the first T declared on one of the user's embedding
// types.
func appOwnerProvider[T any](owner any) (T, bool) {
	var zero T
	for _, node := range appOuterNodes(owner) {
		if provider, ok := domNodeProvider[T](node); ok {
			return provider, true
		}
	}
	return zero, false
}

// appApplyOwnerValue looks up provider T on owner and, when target is nil and
// the provider exists, stores a pointer to fetch(provider)'s result.
func appApplyOwnerValue[T any, V any](owner any, target **V, fetch func(T) V) {
	if *target != nil {
		return
	}
	if provider, ok := appOwnerProvider[T](owner); ok {
		value := fetch(provider)
		*target = &value
	}
}

// appApplyEscapeToMinimize reads ESCAPE_TO_MINIMIZE from the owner, preferring
// the nullable provider form.
func appApplyEscapeToMinimize(owner any, config *appConfig) {
	if config.escapeToMinimize != nil {
		return
	}
	if provider, ok := appOwnerProvider[appEscapeToMinimizePtrProvider](owner); ok {
		if value := provider.DOMEscapeToMinimize(); value != nil {
			copied := *value
			config.escapeToMinimize = &copied
		}
		return
	}
	appApplyOwnerValue(owner, &config.escapeToMinimize, appEscapeToMinimizeProvider.DOMEscapeToMinimize)
}

func (a *App) applyClassConfig(owner any) {
	appApplyOwnerValue(owner, &a.config.defaultMode, appDefaultModeProvider.DOMDefaultMode)
	if a.config.defaultMode != nil {
		a.config.defaultModeValue = *a.config.defaultMode
	} else {
		a.config.defaultModeValue = appDefaultModeName
	}
	appApplyOwnerValue(owner, &a.config.title, appTitleProvider.DOMTitle)
	if a.config.title != nil {
		value := *a.config.title
		a.classTitle = &value
	}
	appApplyOwnerValue(owner, &a.config.subTitle, appSubTitleProvider.DOMSubTitle)
	if a.config.subTitle != nil {
		value := *a.config.subTitle
		a.classSubTitle = &value
	}
	if !a.config.hasCSSPath {
		if provider, ok := appOwnerProvider[appCSSPathProvider](owner); ok {
			a.config.cssPath = provider.DOMCSSPath()
			a.config.hasCSSPath = true
		}
	}
	appApplyOwnerValue(owner, &a.config.css, appCSSProvider.DOMCSS)
	appApplyOwnerValue(owner, &a.config.defaultCSS, appDefaultCSSProvider.DOMDefaultCSS)
	if !a.config.hasBindings {
		if provider, ok := appOwnerProvider[appBindingsProvider](owner); ok {
			a.config.bindings = append([]txbinding.BindingType(nil), provider.DOMBindings()...)
			a.config.hasBindings = true
		}
	}
	if a.config.screens == nil {
		if provider, ok := appOwnerProvider[appScreensProvider](owner); ok {
			a.config.screens = provider.DOMScreens()
		}
	}
	if a.config.modes == nil {
		if provider, ok := appOwnerProvider[appModesProvider](owner); ok {
			a.config.modes = provider.DOMModes()
		}
	}
	appApplyOwnerValue(owner, &a.config.enableCommandPalette, appEnableCommandPaletteProvider.DOMEnableCommandPalette)
	if a.config.enableCommandPalette != nil {
		a.config.enableCommandPaletteValue = *a.config.enableCommandPalette
	} else {
		a.config.enableCommandPaletteValue = true
	}
	appApplyOwnerValue(owner, &a.config.commandPaletteBind, appCommandPaletteBindingProvider.DOMCommandPaletteBinding)
	appApplyOwnerValue(owner, &a.config.commandPaletteDisp, appCommandPaletteDisplayProvider.DOMCommandPaletteDisplay)
	appApplyOwnerValue(owner, &a.config.notificationTimeout, appNotificationTimeoutProvider.DOMNotificationTimeout)
	appApplyOwnerValue(owner, &a.config.autoFocus, appAutoFocusProvider.DOMAutoFocus)
	appApplyOwnerValue(owner, &a.config.allowSelect, appAllowSelectProvider.DOMAllowSelect)
	appApplyEscapeToMinimize(owner, &a.config)
	appApplyOwnerValue(owner, &a.config.inlinePadding, appInlinePaddingProvider.DOMInlinePadding)
	if !a.config.hasCloseTimeout {
		if provider, ok := appOwnerProvider[appCloseTimeoutProvider](owner); ok {
			value := provider.DOMCloseTimeout()
			a.config.closeTimeout = &value
			a.config.hasCloseTimeout = true
		}
	}
	appApplyOwnerValue(owner, &a.config.tooltipDelay, appTooltipDelayProvider.DOMTooltipDelay)
	appApplyOwnerValue(owner, &a.config.bindingGroupTitle, appBindingGroupTitleProvider.DOMBindingGroupTitle)
	appApplyOwnerValue(owner, &a.config.suspendedScreenClass, appSuspendedScreenClassProvider.DOMSuspendedScreenClass)
	appApplyOwnerValue(owner, &a.config.clickChainThreshold, appClickChainTimeThresholdProvider.DOMClickChainTimeThreshold)
	appApplyOwnerValue(owner, &a.config.pauseGCOnScroll, appPauseGCOnScrollProvider.DOMPauseGCOnScroll)
	appApplyOwnerValue(owner, &a.config.enableSelectAutoScr, appEnableSelectAutoScrollProvider.DOMEnableSelectAutoScroll)
	appApplyOwnerValue(owner, &a.config.selectAutoScrollLine, appSelectAutoScrollLinesProvider.DOMSelectAutoScrollLines)
	appApplyOwnerValue(owner, &a.config.selectAutoScrollSpd, appSelectAutoScrollSpeedProvider.DOMSelectAutoScrollSpeed)
	appApplyOwnerValue(owner, &a.config.allowInMaximizedView, appAllowInMaximizedViewProvider.DOMAllowInMaximizedView)
	if !a.config.hasHorizontalBP {
		a.config.horizontalBreakpoints, a.config.hasHorizontalBP = appOwnerHorizontalBreakpoints(owner)
	}
	if !a.config.hasVerticalBP {
		a.config.verticalBreakpoints, a.config.hasVerticalBP = appOwnerVerticalBreakpoints(owner)
	}
	if !a.config.hasCommands {
		if provider, ok := appOwnerProvider[appCommandsProvider](owner); ok {
			a.config.commands = append([]any(nil), provider.DOMCommands()...)
			a.config.hasCommands = true
		}
	}

	// SCREENS / MODES populate installed screens and modes, unless
	// overwritten by explicit options.
	a.installedScreens = map[string]any{}
	for name, screen := range a.config.screens {
		a.installedScreens[name] = screen
	}
}

func appOwnerHorizontalBreakpoints(owner any) ([]appBreakpoint, bool) {
	if provider, ok := appOwnerProvider[appHorizontalBreakpointsProvider](owner); ok {
		return append([]appBreakpoint(nil), provider.DOMHorizontalBreakpoints()...), true
	}
	if provider, ok := appOwnerProvider[appHorizontalBreakpointsScreenProvider](owner); ok {
		return appScreenBreakpointsToApp(provider.DOMHorizontalBreakpoints()), true
	}
	return nil, false
}

func appOwnerVerticalBreakpoints(owner any) ([]appBreakpoint, bool) {
	if provider, ok := appOwnerProvider[appVerticalBreakpointsProvider](owner); ok {
		return append([]appBreakpoint(nil), provider.DOMVerticalBreakpoints()...), true
	}
	if provider, ok := appOwnerProvider[appVerticalBreakpointsScreenProvider](owner); ok {
		return appScreenBreakpointsToApp(provider.DOMVerticalBreakpoints()), true
	}
	return nil, false
}

func appScreenBreakpointsToApp(values []ScreenBreakpoint) []appBreakpoint {
	result := make([]appBreakpoint, len(values))
	for i, value := range values {
		result[i] = appBreakpoint{Minimum: value.Dimension, Class: value.ClassName}
	}
	return result
}

// defaultClasses returns DEFAULT_CLASSES for the app.
func (a *App) defaultClasses(owner any) string {
	if provider, ok := appOwnerProvider[appDefaultClassesProvider](owner); ok {
		return provider.DOMDefaultClasses()
	}
	return ""
}

// ---------------------------------------------------------------------------
// Reactive binding and accessors
// ---------------------------------------------------------------------------

func (a *App) bindReactives(owner any) {
	bind := func(reactive any, name string) {
		if binder, ok := reactive.(interface {
			Bind(txreactive.ReactiveHost, string) error
		}); ok {
			_ = binder.Bind(a, name)
		}
	}

	a.titleReactive = txreactive.NewReactiveDescriptor("")
	a.titleReactive.PrivateValidate(func(value string) string {
		if provider, ok := appOwnerProvider[interface{ DOMValidateTitle(string) string }](owner); ok {
			return provider.DOMValidateTitle(value)
		}
		if provider, ok := appOwnerProvider[interface{ ValidateTitle(string) string }](owner); ok {
			return provider.ValidateTitle(value)
		}
		return value
	})
	bind(a.titleReactive, "title")

	a.subTitleReactive = txreactive.NewReactiveDescriptor("")
	a.subTitleReactive.PrivateValidate(func(value string) string {
		if provider, ok := appOwnerProvider[interface{ DOMValidateSubTitle(string) string }](owner); ok {
			return provider.DOMValidateSubTitle(value)
		}
		if provider, ok := appOwnerProvider[interface{ ValidateSubTitle(string) string }](owner); ok {
			return provider.ValidateSubTitle(value)
		}
		return value
	})
	bind(a.subTitleReactive, "sub_title")

	a.appFocusReactive = txreactive.NewReactiveDescriptor(true)
	_ = a.appFocusReactive.PrivateWatch(func(focus bool) { a.watchAppFocus(focus) })
	bind(a.appFocusReactive, "app_focus")

	a.themeReactive = txreactive.NewReactiveDescriptor(DefaultTheme)
	a.themeReactive.PrivateValidate(func(name string) string { return a.validateTheme(name) })
	_ = a.themeReactive.PrivateWatch(func(name string) { a.watchTheme(name) })
	bind(a.themeReactive, "theme")

	a.ansiThemeDarkReactive = txreactive.NewReactiveDescriptor(txansi.Monokai)
	_ = a.ansiThemeDarkReactive.PrivateWatch(func(theme *richcolor.TerminalTheme) { a.watchAnsiThemeDark(theme) })
	bind(a.ansiThemeDarkReactive, "ansi_theme_dark")

	a.ansiThemeLightReactive = txreactive.NewReactiveDescriptor(txansi.Alabaster)
	_ = a.ansiThemeLightReactive.PrivateWatch(func(theme *richcolor.TerminalTheme) { a.watchAnsiThemeLight(theme) })
	bind(a.ansiThemeLightReactive, "ansi_theme_light")

	a.ansiColorReactive = txreactive.NewReactiveDescriptor[*bool](nil)
	_ = a.ansiColorReactive.PrivateWatch(func(ansiColor *bool) { a.watchAnsiColor(ansiColor) })
	bind(a.ansiColorReactive, "ansi_color")
}

// Title returns the title of the app (Python's title reactive).
func (a *App) Title() string {
	if a == nil || a.titleReactive == nil {
		return ""
	}
	return a.titleReactive.Get()
}

// SetTitle sets the title of the app (Python's `app.title = value`).
func (a *App) SetTitle(value any) error {
	var text string
	switch typed := value.(type) {
	case string:
		text = typed
	case nil:
		text = appNoneLiteral
	default:
		text = fmt.Sprint(typed)
	}
	if a == nil || a.titleReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	return a.titleReactive.Set(text)
}

// TitleReactive returns the bound title reactive descriptor.
func (a *App) TitleReactive() *txreactive.Reactive[string] { return a.titleReactive }

// SubTitle returns the sub-title of the app (Python's sub_title reactive).
func (a *App) SubTitle() string {
	if a == nil || a.subTitleReactive == nil {
		return ""
	}
	return a.subTitleReactive.Get()
}

// SetSubTitle sets the sub-title of the app (Python's `app.sub_title = value`).
func (a *App) SetSubTitle(value any) error {
	var text string
	switch typed := value.(type) {
	case string:
		text = typed
	case nil:
		text = appNoneLiteral
	default:
		text = fmt.Sprint(typed)
	}
	if a == nil || a.subTitleReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	return a.subTitleReactive.Set(text)
}

// SubTitleReactive returns the bound sub_title reactive descriptor.
func (a *App) SubTitleReactive() *txreactive.Reactive[string] { return a.subTitleReactive }

// AppFocus reports whether the app has focus (Python's app_focus reactive).
func (a *App) AppFocus() bool {
	if a == nil || a.appFocusReactive == nil {
		return true
	}
	return a.appFocusReactive.Get()
}

// SetAppFocus sets the app focus reactive.
func (a *App) SetAppFocus(value bool) error {
	if a == nil || a.appFocusReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	return a.appFocusReactive.Set(value)
}

// AppFocusReactive returns the bound app_focus reactive descriptor.
func (a *App) AppFocusReactive() *txreactive.Reactive[bool] { return a.appFocusReactive }

// Theme returns the name of the currently active theme (Python's theme
// reactive).
func (a *App) Theme() string {
	if a == nil || a.themeReactive == nil {
		return DefaultTheme
	}
	return a.themeReactive.Get()
}

// SetTheme sets the current theme by name (Python's `app.theme = name`).
// It returns an *InvalidThemeError for unknown themes.
func (a *App) SetTheme(name string) error {
	if a == nil || a.themeReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	if err := a.validateThemeChecked(name); err != nil {
		return err
	}
	return a.themeReactive.Set(name)
}

// ThemeReactive returns the bound theme reactive descriptor.
func (a *App) ThemeReactive() *txreactive.Reactive[string] { return a.themeReactive }

// AnsiThemeDark returns the dark ANSI terminal theme reactive.
func (a *App) AnsiThemeDark() *richcolor.TerminalTheme {
	if a == nil || a.ansiThemeDarkReactive == nil {
		return txansi.Monokai
	}
	if theme := a.ansiThemeDarkReactive.Get(); theme != nil {
		return theme
	}
	return txansi.Monokai
}

// SetAnsiThemeDark sets the dark ANSI terminal theme.
func (a *App) SetAnsiThemeDark(theme *richcolor.TerminalTheme) error {
	if a == nil || a.ansiThemeDarkReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	return a.ansiThemeDarkReactive.Set(theme)
}

// AnsiThemeLight returns the light ANSI terminal theme reactive.
func (a *App) AnsiThemeLight() *richcolor.TerminalTheme {
	if a == nil || a.ansiThemeLightReactive == nil {
		return txansi.Alabaster
	}
	if theme := a.ansiThemeLightReactive.Get(); theme != nil {
		return theme
	}
	return txansi.Alabaster
}

// SetAnsiThemeLight sets the light ANSI terminal theme.
func (a *App) SetAnsiThemeLight(theme *richcolor.TerminalTheme) error {
	if a == nil || a.ansiThemeLightReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	return a.ansiThemeLightReactive.Set(theme)
}

// AnsiColor returns the ansi_color reactive (nil means use the theme default).
func (a *App) AnsiColor() *bool {
	if a == nil || a.ansiColorReactive == nil {
		return nil
	}
	return a.ansiColorReactive.Get()
}

// SetAnsiColor sets the ansi_color reactive.
func (a *App) SetAnsiColor(value *bool) error {
	if a == nil || a.ansiColorReactive == nil {
		return txreactive.NewReactiveError("app is not initialized")
	}
	return a.ansiColorReactive.Set(value)
}

// ---------------------------------------------------------------------------
// Themes
// ---------------------------------------------------------------------------

func (a *App) registerThemeInternal(theme *Theme) {
	if theme == nil {
		return
	}
	if a.registeredThemes == nil {
		a.registeredThemes = map[string]*Theme{}
	}
	a.registeredThemes[theme.Name] = theme
}

// RegisterTheme registers a theme with the app (Python's register_theme).
func (a *App) RegisterTheme(theme *Theme) {
	a.registerThemeInternal(theme)
}

// UnregisterTheme unregisters a registered theme (Python's
// unregister_theme).
func (a *App) UnregisterTheme(themeName string) {
	if a == nil || a.registeredThemes == nil {
		return
	}
	delete(a.registeredThemes, themeName)
}

// AvailableThemes returns all available themes (built-in plus registered),
// as a copy (Python's available_themes).
func (a *App) AvailableThemes() map[string]*Theme {
	result := map[string]*Theme{}
	if a == nil || a.registeredThemes == nil {
		return result
	}
	for name, theme := range a.registeredThemes {
		result[name] = theme
	}
	return result
}

// GetTheme gets a theme by name. themeName may be a comma separated list of
// names, in which case the first available theme is returned (Python's
// get_theme).
func (a *App) GetTheme(themeName string) *Theme {
	if a == nil || a.registeredThemes == nil {
		return nil
	}
	for _, token := range strings.Split(themeName, ",") {
		name := strings.TrimSpace(token)
		if theme, ok := a.registeredThemes[name]; ok {
			return theme
		}
	}
	return nil
}

// CurrentTheme returns the active theme, falling back to textual-dark (Python's
// current_theme).
func (a *App) CurrentTheme() *Theme {
	theme := a.GetTheme(a.Theme())
	if theme == nil {
		theme = a.GetTheme("textual-dark")
	}
	if theme == nil {
		if builtin, ok := BuiltinThemes["textual-dark"]; ok {
			return builtin
		}
		return &Theme{Name: "textual-dark", Dark: true}
	}
	return theme
}

// validateTheme raises an InvalidThemeError for an unregistered theme.
func (a *App) validateTheme(themeName string) string {
	if a.registeredThemes != nil {
		if _, ok := a.registeredThemes[themeName]; ok {
			return themeName
		}
	}
	// Reactive validators cannot return errors directly; store the error and
	// let SetTheme pick it up.
	a.mu.Lock()
	a.themeValidationError = NewInvalidThemeError(fmt.Sprintf(
		"Theme '%s' has not been registered. Call 'App.register_theme' before setting the 'App.theme' attribute.",
		themeName,
	))
	a.mu.Unlock()
	return themeName
}

// validateThemeChecked validates a theme name for SetTheme.
func (a *App) validateThemeChecked(themeName string) error {
	if a.registeredThemes == nil {
		return NewInvalidThemeError(fmt.Sprintf(
			"Theme '%s' has not been registered. Call 'App.register_theme' before setting the 'App.theme' attribute.",
			themeName,
		))
	}
	if _, ok := a.registeredThemes[themeName]; !ok {
		return NewInvalidThemeError(fmt.Sprintf(
			"Theme '%s' has not been registered. Call 'App.register_theme' before setting the 'App.theme' attribute.",
			themeName,
		))
	}
	return nil
}

// watchTheme applies a theme when the theme reactive changes (Python's
// _watch_theme).
func (a *App) watchTheme(_ string) {
	apply := func() {
		theme := a.CurrentTheme()
		dark := theme.Dark
		classes := map[string]bool{}
		for name := range a.Classes() {
			if strings.HasPrefix(name, "-theme-") {
				classes[name] = false
			}
		}
		classes["-theme-"+theme.Name] = true
		classes["-dark-mode"] = dark
		classes["-light-mode"] = !dark
		_ = a.UpdateClasses(classes, WithUpdateClassesUpdate(false))
		a.refreshTruecolorFilter(a.ANSITheme())
		a.invalidateCSS()
		a.CallNext(func() { a.RefreshCSS(false) })
		a.CallNext(func() { a.themeChangedSignal.Publish(theme) })
	}
	if screen := a.Screen(); screen != nil {
		appRunOnScreenPump(screen, apply)
		return
	}
	apply()
}

func (a *App) invalidateCSS() {
	a.mu.Lock()
	a.cssUpdateCount++
	a.mu.Unlock()
}

func (a *App) watchAnsiThemeDark(theme *richcolor.TerminalTheme) {
	if a.CurrentTheme().Dark {
		a.refreshTruecolorFilter(theme)
		a.invalidateCSS()
		a.CallNext(func() { a.RefreshCSS() })
	}
}

func (a *App) watchAnsiThemeLight(theme *richcolor.TerminalTheme) {
	if !a.CurrentTheme().Dark {
		a.refreshTruecolorFilter(theme)
		a.invalidateCSS()
		a.CallNext(func() { a.RefreshCSS() })
	}
}

// ANSITheme returns the ANSI TerminalTheme currently being used (Python's
// ansi_theme).
func (a *App) ANSITheme() *richcolor.TerminalTheme {
	if a.CurrentTheme().Dark {
		return a.AnsiThemeDark()
	}
	return a.AnsiThemeLight()
}

// NativeANSIColor reports whether native ANSI colors are used (Python's
// native_ansi_color).
func (a *App) NativeANSIColor() bool {
	if ansiColor := a.AnsiColor(); ansiColor != nil {
		return *ansiColor
	}
	return a.CurrentTheme().ANSI
}

// NoColor reports whether NO_COLOR is set in the environment (Python's
// no_color).
func (a *App) NoColor() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.noColor
}

// SetNoColor sets no_color and updates the monochrome filter.
func (a *App) SetNoColor(value bool) {
	if a == nil {
		return
	}
	a.mu.Lock()
	changed := a.noColor != value
	a.noColor = value
	filters := a.filters
	a.mu.Unlock()
	if !changed {
		return
	}
	for _, filter := range filters {
		switch filter.(type) {
		case *NoColor, *Monochrome:
			if lf, ok := filter.(interface{ SetEnabled(bool) }); ok {
				lf.SetEnabled(value)
			}
		}
	}
	if value {
		// Append the appropriate filter if not already present.
		hasColorFilter := false
		for _, filter := range filters {
			switch filter.(type) {
			case *NoColor, *Monochrome:
				hasColorFilter = true
			}
		}
		if !hasColorFilter {
			a.mu.Lock()
			if a.NativeANSIColor() {
				a.filters = append(a.filters, NewNoColor())
			} else {
				a.filters = append(a.filters, NewMonochrome())
			}
			a.mu.Unlock()
		}
	}
}

// refreshTruecolorFilter updates the ANSI to Truecolor filter with a new theme
// mapping (Python's _refresh_truecolor_filter).
func (a *App) refreshTruecolorFilter(theme *richcolor.TerminalTheme) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ansiColor := a.NativeANSIColor()
	for index, filter := range a.filters {
		if _, ok := filter.(*ANSIToTruecolor); ok {
			a.filters[index] = NewANSIToTruecolor(theme, !ansiColor)
			return
		}
	}
}

// watchAnsiColor enables or disables the truecolor filter when the reactive
// changes (Python's _watch_ansi_color).
func (a *App) watchAnsiColor(ansiColor *bool) {
	if ansiColor == nil {
		if theme := a.GetTheme(a.Theme()); theme != nil {
			value := theme.ANSI
			ansiColor = &value
		}
	}
	enabled := ansiColor != nil && *ansiColor
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, filter := range a.filters {
		if truecolor, ok := filter.(*ANSIToTruecolor); ok {
			truecolor.Enabled = !enabled
		}
	}
}

// GetLineFilters returns the currently enabled line filters (Python's
// get_line_filters).
func (a *App) GetLineFilters() []Filter {
	result := make([]Filter, 0)
	a.mu.Lock()
	filters := append([]Filter(nil), a.filters...)
	a.mu.Unlock()
	for _, filter := range filters {
		if filter != nil && filter.IsEnabled() {
			result = append(result, filter)
		}
	}
	return result
}

// GetThemeVariableDefaults returns the default theme variables (Python's
// get_theme_variable_defaults). Subclasses may override via DOMThemeVariableDefaults.
func (a *App) GetThemeVariableDefaults() map[string]string {
	if provider, ok := appOwnerProvider[interface{ DOMThemeVariableDefaults() map[string]string }](a.outerSelf()); ok {
		return provider.DOMThemeVariableDefaults()
	}
	if provider, ok := appOwnerProvider[interface{ GetThemeVariableDefaults() map[string]string }](a.outerSelf()); ok {
		return provider.GetThemeVariableDefaults()
	}
	return map[string]string{}
}

// GetCSSVariables returns the mapping of variables used to pre-populate CSS
// (Python's get_css_variables).
func (a *App) GetCSSVariables() map[string]string {
	if provider, ok := appOwnerProvider[interface{ DOMCSSVariables() map[string]string }](a.outerSelf()); ok {
		values := provider.DOMCSSVariables()
		a.mu.Lock()
		a.themeVariables = values
		a.mu.Unlock()
		return values
	}
	if provider, ok := appOwnerProvider[interface{ GetCSSVariables() map[string]string }](a.outerSelf()); ok {
		values := provider.GetCSSVariables()
		a.mu.Lock()
		a.themeVariables = values
		a.mu.Unlock()
		return values
	}
	theme := a.CurrentTheme()
	variables := map[string]string{}
	if design, err := theme.ToColorSystem(); err == nil && design != nil {
		variables = design.Generate()
	}
	combined := map[string]string{}
	for key, value := range variables {
		combined[key] = value
	}
	for key, value := range theme.Variables {
		combined[key] = value
	}
	themeVariables := a.GetThemeVariableDefaults()
	result := map[string]string{}
	for key, value := range themeVariables {
		result[key] = value
	}
	for key, value := range combined {
		result[key] = value
	}
	a.mu.Lock()
	a.themeVariables = result
	a.mu.Unlock()
	return result
}

// FormatTitle formats the title for display (Python's format_title).
func (a *App) FormatTitle(title, subTitle string) *Content {
	if provider, ok := appOwnerProvider[interface{ DOMFormatTitle(string, string) *Content }](a.outerSelf()); ok {
		return provider.DOMFormatTitle(title, subTitle)
	}
	if provider, ok := appOwnerProvider[interface{ FormatTitle(string, string) *Content }](a.outerSelf()); ok {
		return provider.FormatTitle(title, subTitle)
	}
	titleContent := NewContent(title)
	subTitleContent := NewContent(subTitle)
	if subTitleContent.Len() > 0 {
		return ContentAssemble([]any{
			titleContent,
			ContentTuple{Text: " — ", Style: "dim"},
			subTitleContent.Stylize("dim"),
		})
	}
	return titleContent
}

// ---------------------------------------------------------------------------
// Run configuration
// ---------------------------------------------------------------------------

// runConfig holds the arguments of run / run_async / run_test.
type runConfig struct {
	headless      bool
	inline        bool
	inlineNoClear bool
	mouse         bool
	size          *txgeom.Size
	autoPilot     func(*Pilot) error
	readyCallback func()
	tooltips      bool
	notifications bool
	messageHook   func(any)
}

// RunOption configures Run, RunAsync and RunTest.
type RunOption func(*runConfig)

// WithRunHeadless requests the headless driver.
func WithRunHeadless(headless bool) RunOption {
	return func(c *runConfig) { c.headless = headless }
}

// WithRunInline runs the app inline.
func WithRunInline(inline bool) RunOption {
	return func(c *runConfig) { c.inline = inline }
}

// WithRunInlineNoClear keeps the inline output on exit.
func WithRunInlineNoClear(noClear bool) RunOption {
	return func(c *runConfig) { c.inlineNoClear = noClear }
}

// WithRunMouse enables or disables mouse support.
func WithRunMouse(mouse bool) RunOption {
	return func(c *runConfig) { c.mouse = mouse }
}

// WithRunSize forces the terminal size (width, height).
func WithRunSize(width, height int) RunOption {
	return func(c *runConfig) { c.size = &txgeom.Size{Width: width, Height: height} }
}

// WithRunSizeValue forces the terminal size from a Size.
func WithRunSizeValue(size txgeom.Size) RunOption {
	return func(c *runConfig) {
		copied := size
		c.size = &copied
	}
}

// WithRunAutoPilot sets an autopilot callback for the run.
func WithRunAutoPilot(autoPilot func(*Pilot) error) RunOption {
	return func(c *runConfig) { c.autoPilot = autoPilot }
}

// WithRunTooltips enables tooltips while testing.
func WithRunTooltips(enabled bool) RunOption {
	return func(c *runConfig) { c.tooltips = enabled }
}

// WithRunNotifications enables notifications while testing.
func WithRunNotifications(enabled bool) RunOption {
	return func(c *runConfig) { c.notifications = enabled }
}

// WithRunMessageHook sets a message hook called for every message.
func WithRunMessageHook(hook func(any)) RunOption {
	return func(c *runConfig) { c.messageHook = hook }
}

// RunTestOption is an alias for RunOption.
type RunTestOption = RunOption

// WithRunTestHeadless requests the headless driver (default true for RunTest).
func WithRunTestHeadless(headless bool) RunOption { return WithRunHeadless(headless) }

// WithRunTestSize forces the terminal size (default 80x24 for RunTest).
func WithRunTestSize(width, height int) RunOption { return WithRunSize(width, height) }

// WithRunTestTooltips enables tooltips while testing.
func WithRunTestTooltips(enabled bool) RunOption { return WithRunTooltips(enabled) }

// WithRunTestNotifications enables notifications while testing.
func WithRunTestNotifications(enabled bool) RunOption { return WithRunNotifications(enabled) }

// WithRunTestMessageHook sets a message hook for the test run.
func WithRunTestMessageHook(hook func(any)) RunOption { return WithRunMessageHook(hook) }

// ---------------------------------------------------------------------------
// Basic accessors
// ---------------------------------------------------------------------------

// Console returns the app's console (logical console used for rendering).
func (a *App) Console() *richconsole.Console {
	if a == nil {
		return nil
	}
	return a.console
}

// ErrorConsole returns the console used to print error renderables.
func (a *App) ErrorConsole() *richconsole.Console {
	if a == nil {
		return nil
	}
	return a.errorConsole
}

// ConsoleOptions returns the options for the Rich console (Python's
// console_options).
func (a *App) ConsoleOptions() richgeometry.ConsoleOptions {
	size := a.Size()
	dimensions := richgeometry.Size{Width: size.Width, Height: size.Height}
	var console *richconsole.Console
	if a != nil {
		console = a.console
	}
	legacyWindows := false
	encoding := "utf-8"
	isTerminal := true
	if console != nil {
		legacyWindows = console.LegacyWindows()
		encoding = console.Encoding()
		isTerminal = console.IsTerminal()
	}
	return richgeometry.ConsoleOptions{
		Size:          dimensions,
		LegacyWindows: legacyWindows,
		MinWidth:      1,
		MaxWidth:      dimensions.Width,
		IsTerminal:    isTerminal,
		Encoding:      encoding,
		MaxHeight:     dimensions.Height,
	}
}

// Workers returns the worker manager (Python's workers property).
func (a *App) Workers() *WorkerManager {
	if a == nil {
		return nil
	}
	return a.workers
}

// ReturnValue returns the return value of the app (Python's return_value).
func (a *App) ReturnValue() any {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.returnValue
}

// ReturnCode returns the return code of the app, or nil if it has not exited
// (Python's return_code).
func (a *App) ReturnCode() *int {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.returnCode == nil {
		return nil
	}
	value := *a.returnCode
	return &value
}

// Exception returns the unhandled exception recorded by HandleException, or
// nil. Reading and writing the field is guarded by a.mu so concurrent message
// pumps observe a consistent value.
func (a *App) Exception() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.exception
}

// Children returns a view onto the app's immediate children (Python's
// children property: the active non-system-modal screen).
func (a *App) Children() []any {
	screens := a.screenStackRef()
	for index := len(screens) - 1; index >= 0; index-- {
		screen := screens[index]
		if !appIsSystemModalScreen(screen) {
			return []any{screen}
		}
	}
	return nil
}

// Clipboard returns the app's local clipboard contents (Python's clipboard).
func (a *App) Clipboard() string {
	if a == nil {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.clipboard
}

// IsDOMRoot reports whether this is the root node (Python's is_dom_root).
func (a *App) IsDOMRoot() bool { return true }

// IsAttached reports whether this node is linked to the app (Python's
// is_attached). An app is always attached.
func (a *App) IsAttached() bool { return true }

// Debug reports whether debug mode is enabled (Python's debug property).
func (a *App) Debug() bool {
	if a == nil {
		return Debug
	}
	if a.featuresMap != nil && a.featuresMap["debug"] {
		return true
	}
	return Debug
}

// IsHeadless reports whether the app is running in headless mode.
func (a *App) IsHeadless() bool {
	return a != nil && a.driver != nil && a.driver.IsHeadless()
}

// IsInline reports whether the app is running in inline mode.
func (a *App) IsInline() bool {
	return a != nil && a.driver != nil && a.driver.IsInline()
}

// IsWeb reports whether the app is running in web mode.
func (a *App) IsWeb() bool {
	return a != nil && a.driver != nil && a.driver.IsWeb()
}

// Features returns the app's feature flags as a map of names to true,
// mirroring Python's frozenset membership tests.
func (a *App) Features() map[string]bool {
	result := map[string]bool{}
	if a == nil {
		return result
	}
	for flag := range a.features {
		result[string(flag)] = true
	}
	return result
}

// IsExit reports whether the app has been asked to exit (Python's _exit).
func (a *App) IsExit() bool {
	if a == nil {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.exit
}

// ScreenStack returns a snapshot of the current screen stack (Python's
// screen_stack).
func (a *App) ScreenStack() []any {
	return append([]any(nil), a.screenStackRef()...)
}

// screenStackRef returns a reference to the current mode's stack (Python's
// _screen_stack).
func (a *App) screenStackRef() []any {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.screenStacks[a.currentMode]
}

func (a *App) setScreenStack(stack []any) {
	a.mu.Lock()
	a.screenStacks[a.currentMode] = stack
	a.mu.Unlock()
}

// CurrentMode returns the name of the currently active mode.
func (a *App) CurrentMode() string {
	if a == nil {
		return appDefaultModeName
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.currentMode
}

// GetScreenStack returns a copy of the screen stack for mode (or the current
// mode if mode is empty). It returns an error if there is no such mode.
func (a *App) GetScreenStack(mode ...string) ([]any, error) {
	if a == nil {
		return nil, txtexterrors.NewDOMKeyError("No mode called ''")
	}
	var current string
	a.mu.Lock()
	if len(mode) == 0 || mode[0] == "" {
		current = a.currentMode
	} else {
		current = mode[0]
	}
	stack, ok := a.screenStacks[current]
	a.mu.Unlock()
	if !ok {
		return nil, txtexterrors.NewDOMKeyError("No mode called " + txpycompat.StrRepr(current))
	}
	return append([]any(nil), stack...), nil
}

// DefaultScreen returns the default screen instance (Python's default_screen).
func (a *App) DefaultScreen() any {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	composeScreen := a.composeScreen
	a.mu.Unlock()
	if composeScreen != nil {
		return composeScreen
	}
	return a.Screen()
}

// Screen returns the current active screen (Python's screen property). The
// return type is any so that App satisfies AppHost.
func (a *App) Screen() any {
	if a == nil {
		return nil
	}
	stack := a.screenStackRef()
	if len(stack) == 0 {
		return nil
	}
	return stack[len(stack)-1]
}

// ScreenNode returns the current screen, or a *NoScreen error.
func (a *App) ScreenNode() (any, error) {
	if screen := a.Screen(); screen != nil {
		return screen, nil
	}
	return nil, txtexterrors.NewNoScreen("No screens on stack")
}

// BackgroundScreens returns screens that may be visible due to background
// opacity, top-most first, excluding the current screen (Python's
// _background_screens).
func (a *App) BackgroundScreens() []any {
	stack := a.screenStackRef()
	if len(stack) <= 1 {
		return nil
	}
	screens := make([]any, 0, len(stack)-1)
	for index := len(stack) - 2; index >= 0; index-- {
		screen := stack[index]
		screens = append(screens, screen)
		if appScreenBackgroundAlpha(screen) >= 1 {
			break
		}
	}
	// Reverse.
	for left, right := 0, len(screens)-1; left < right; left, right = left+1, right-1 {
		screens[left], screens[right] = screens[right], screens[left]
	}
	return screens
}

// Size returns the size of the terminal (Python's size property).
func (a *App) Size() txgeom.Size {
	if a == nil {
		return txgeom.Size{Width: 80, Height: 24}
	}
	a.mu.Lock()
	if a.sizeValue != nil {
		size := *a.sizeValue
		a.mu.Unlock()
		return size
	}
	driver := a.driver
	a.mu.Unlock()
	if driver != nil {
		if size := driver.Size(); size != nil {
			return *size
		}
	}
	width, height := 80, 24
	if a.console != nil {
		size := a.console.Size()
		width, height = size.Width, size.Height
	}
	size := txgeom.Size{Width: width, Height: height}
	if driver != nil {
		driver.SetSize(&size)
	}
	return size
}

// ViewportSize returns the viewport size (size of the screen) (Python's
// viewport_size).
func (a *App) ViewportSize() txgeom.Size {
	if s := screenOf(a.Screen()); s != nil {
		return s.Size()
	}
	return a.Size()
}

// GetInlineHeight returns the inline height (Python's _get_inline_height).
func (a *App) GetInlineHeight() int {
	size := a.Size()
	result := 0
	for _, screen := range a.screenStackRef() {
		height := appScreenInlineHeight(screen, size)
		if height > result {
			result = height
		}
	}
	return result
}

// Animator returns the app's animator, or nil.
func (a *App) Animator() *Animator {
	if a == nil {
		return nil
	}
	return a.animator
}

// SuppressClick prevents the pending click event from being sent (Python's
// Widget.suppress_click sets app._mouse_down_widget = None).
func (a *App) SuppressClick() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.mouseDownWidget = nil
	a.mu.Unlock()
}

// AppBase returns the base *App. It lets DOM helpers recover the embedded App
// from a user app type without reflection.
func (a *App) AppBase() *App { return a }

// initSlogLogger builds the app's default slog.Logger when none was injected.
func (a *App) initSlogLogger() {
	if a == nil {
		return
	}
	if a.config.slogLogger != nil {
		a.slogLogger.Store(a.config.slogLogger)
		return
	}
	level := slog.LevelDebug
	if a.config.logLevel != nil {
		level = *a.config.logLevel
	}
	a.slogLogger.Store(slog.New(NewAppLogHandler(a, a.config.logWriter, level)))
}

// SlogLogger returns the app's structured logger. It returns nil for a nil
// app.
func (a *App) SlogLogger() *slog.Logger {
	if a == nil {
		return nil
	}
	if logger := a.slogLogger.Load(); logger != nil {
		return logger
	}
	a.initSlogLogger()
	return a.slogLogger.Load()
}

// SetSlogLogger replaces the app's logger (for example after the app has been
// constructed).
func (a *App) SetSlogLogger(logger *slog.Logger) {
	if a == nil || logger == nil {
		return
	}
	a.slogLogger.Store(logger)
}

// SetLogSink sets the sink that receives formatted log records (for example a
// devtools client), or nil to clear it. A connected devtools value that
// implements LogSink is forwarded to automatically.
func (a *App) SetLogSink(sink LogSink) {
	if a == nil {
		return
	}
	a.logSinkMu.Lock()
	a.logSinkValue = sink
	a.logSinkMu.Unlock()
}

// logSink returns the active LogSink, if any. A connected devtools value that
// implements LogSink takes precedence over the explicit sink.
func (a *App) logSink() LogSink {
	if a == nil {
		return nil
	}
	if a.isDevtoolsConnected() {
		if sink, ok := a.devtools.(LogSink); ok {
			return sink
		}
	}
	a.logSinkMu.Lock()
	defer a.logSinkMu.Unlock()
	return a.logSinkValue
}

// Logging forwards a standard-library style log message to the app's slog
// logger at info level.
func (a *App) Logging(message string) {
	if a == nil {
		return
	}
	a.SlogLogger().Info(message)
}

func (a *App) isDevtoolsConnected() bool {
	if a == nil || a.devtools == nil {
		return false
	}
	if provider, ok := a.devtools.(interface{ IsConnected() bool }); ok {
		return provider.IsConnected()
	}
	return false
}

func (a *App) initDevtools() {
	if a == nil || a.devtools == nil {
		return
	}
	if provider, ok := a.devtools.(interface{ Connect() error }); ok {
		if err := provider.Connect(); err == nil {
			a.SlogLogger().Info("Connected to devtools")
		} else {
			a.SlogLogger().Info("Couldn't connect to devtools")
		}
	}
}

// appLoadingWidgetFactory creates the loading indicator widget. It is
// assigned by the widgets package once LoadingIndicator is available.
var appLoadingWidgetFactory func() any

// GetLoadingWidget returns a widget used as a loading indicator (Python's
// get_loading_widget).
func (a *App) GetLoadingWidget() any {
	if provider, ok := appOwnerProvider[interface{ DOMLoadingWidget() any }](a.outerSelf()); ok {
		if widget := provider.DOMLoadingWidget(); widget != nil {
			return widget
		}
	}
	if provider, ok := appOwnerProvider[interface{ GetLoadingWidget() any }](a.outerSelf()); ok {
		if widget := provider.GetLoadingWidget(); widget != nil {
			return widget
		}
	}
	if appLoadingWidgetFactory != nil {
		return appLoadingWidgetFactory()
	}
	return nil
}

// CopyToClipboard copies text to the clipboard (Python's copy_to_clipboard).
func (a *App) CopyToClipboard(text string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.clipboard = text
	driver := a.driver
	a.mu.Unlock()
	if driver == nil {
		return
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	driver.Write("\x1b]52;c;" + encoded + "\a")
}

// CallFromThread runs fn on the app's message loop goroutine from another
// goroutine and waits for it to finish (Python's call_from_thread).
//
// It returns an error when the app is not running, when called from the loop
// goroutine itself, or when fn panics (the panic is returned as a
// *richtraceback.PanicError).
func (a *App) CallFromThread(fn func()) error {
	_, err := callFromThread(a, func() (struct{}, error) {
		if fn != nil {
			fn()
		}
		return struct{}{}, nil
	})
	return err
}

// CallFromThreadE is like CallFromThread for callbacks that return an error.
func (a *App) CallFromThreadE(fn func() error) error {
	_, err := callFromThread(a, func() (struct{}, error) {
		if fn == nil {
			return struct{}{}, nil
		}
		return struct{}{}, fn()
	})
	return err
}

// CallFromThreadResult runs fn on the app's message loop goroutine from
// another goroutine and returns its typed result.
func (a *App) CallFromThreadResult[R any](fn func() R) (R, error) {
	return callFromThread(a, func() (R, error) {
		var zero R
		if fn == nil {
			return zero, nil
		}
		return fn(), nil
	})
}

func callFromThread[R any](a *App, fn func() (R, error)) (R, error) {
	var zero R
	if a == nil {
		return zero, errors.New("App is not running")
	}
	if a.loopGoroutine.Load() == 0 || !a.IsRunning() {
		return zero, errors.New("App is not running")
	}
	if loopID := a.loopGoroutine.Load(); currentGoroutineID() == loopID {
		return zero, errors.New("The `call_from_thread` method must run in a different thread from the app") //nolint:staticcheck // mirrors Python's error message
	}
	type callResult struct {
		value R
		err   error
	}
	done := make(chan callResult, 1)
	posted := a.CallLater(func() {
		var result callResult
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					result.err = txtexterrors.TextualPanicError(recovered)
				}
			}()
			result.value, result.err = fn()
		}()
		done <- result
	})
	if !posted {
		return zero, errors.New("App is not running")
	}
	result := <-done
	return result.value, result.err
}

// ---------------------------------------------------------------------------
// Small conversion helpers
// ---------------------------------------------------------------------------

func appReflectIsNil(value reflect.Value) bool {
	if !value.IsValid() {
		return true
	}
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}

func appAnyString(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case []byte:
		return string(typed), true
	case fmt.Stringer:
		if typed != nil {
			return typed.String(), true
		}
	}
	return "", false
}

func appAnyBool(value any) (bool, bool) {
	switch typed := value.(type) {
	case bool:
		return typed, true
	case *bool:
		if typed != nil {
			return *typed, true
		}
	}
	return false, false
}

func appAnyFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	}
	return 0, false
}

// appAnySlice converts known slice types to []any, returning nil for unknown
// types.
func appAnySlice(value any) []any {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		return typed
	case []string:
		items := make([]any, len(typed))
		for i, item := range typed {
			items[i] = item
		}
		return items
	case []int:
		items := make([]any, len(typed))
		for i, item := range typed {
			items[i] = item
		}
		return items
	default:
		return nil
	}
}

// ---------------------------------------------------------------------------
// Configuration accessors expected by Screen / Widget
// ---------------------------------------------------------------------------

// AutoFocus returns the auto focus selector (Python's AUTO_FOCUS).
func (a *App) AutoFocus() string {
	if a != nil && a.config.autoFocus != nil {
		return *a.config.autoFocus
	}
	return "*"
}

// AllowInMaximizedView returns ALLOW_IN_MAXIMIZED_VIEW.
func (a *App) AllowInMaximizedView() string {
	if a != nil && a.config.allowInMaximizedView != nil {
		return *a.config.allowInMaximizedView
	}
	return "Footer"
}

// SuspendedScreenClass returns SUSPENDED_SCREEN_CLASS.
func (a *App) SuspendedScreenClass() string {
	if a != nil && a.config.suspendedScreenClass != nil {
		return *a.config.suspendedScreenClass
	}
	return ""
}

// NotificationTimeout returns NOTIFICATION_TIMEOUT.
func (a *App) NotificationTimeout() float64 {
	if a != nil && a.config.notificationTimeout != nil {
		return *a.config.notificationTimeout
	}
	return 5
}

// CloseTimeout returns CLOSE_TIMEOUT (nil means no timeout).
func (a *App) CloseTimeout() *float64 {
	value := 5.0
	if a != nil && a.config.hasCloseTimeout {
		if a.config.closeTimeout == nil {
			return nil
		}
		value = *a.config.closeTimeout
		if value < 0 {
			return nil
		}
	}
	return &value
}

// TooltipDelay returns TOOLTIP_DELAY.
func (a *App) TooltipDelay() float64 {
	if a != nil && a.config.tooltipDelay != nil {
		return *a.config.tooltipDelay
	}
	return 0.5
}

// BindingGroupTitle returns BINDING_GROUP_TITLE.
func (a *App) BindingGroupTitle() string {
	if a != nil && a.config.bindingGroupTitle != nil {
		return *a.config.bindingGroupTitle
	}
	return ""
}

// ClickChainTimeThreshold returns CLICK_CHAIN_TIME_THRESHOLD.
func (a *App) ClickChainTimeThreshold() float64 {
	if a != nil && a.config.clickChainThreshold != nil {
		return *a.config.clickChainThreshold
	}
	return 0.5
}

// PauseGCOnScroll returns PAUSE_GC_ON_SCROLL.
func (a *App) PauseGCOnScroll() bool {
	return a != nil && a.config.pauseGCOnScroll != nil && *a.config.pauseGCOnScroll
}

// EnableSelectAutoScroll returns ENABLE_SELECT_AUTO_SCROLL.
func (a *App) EnableSelectAutoScroll() bool {
	if a != nil && a.config.enableSelectAutoScr != nil {
		return *a.config.enableSelectAutoScr
	}
	return true
}

// SelectAutoScrollLines returns SELECT_AUTO_SCROLL_LINES.
func (a *App) SelectAutoScrollLines() int {
	if a != nil && a.config.selectAutoScrollLine != nil {
		return *a.config.selectAutoScrollLine
	}
	return 3
}

// SelectAutoScrollSpeed returns SELECT_AUTO_SCROLL_SPEED.
func (a *App) SelectAutoScrollSpeed() float64 {
	if a != nil && a.config.selectAutoScrollSpd != nil {
		return *a.config.selectAutoScrollSpd
	}
	return 60.0
}

// AllowSelect returns ALLOW_SELECT.
func (a *App) AllowSelect() bool {
	if a != nil && a.config.allowSelect != nil {
		return *a.config.allowSelect
	}
	return true
}

// InlinePadding returns INLINE_PADDING.
func (a *App) InlinePadding() int {
	if a != nil && a.config.inlinePadding != nil {
		return *a.config.inlinePadding
	}
	return 1
}

// EscapeToMinimize returns the app's ESCAPE_TO_MINIMIZE setting.
func (a *App) EscapeToMinimize() bool {
	if a != nil && a.config.escapeToMinimize != nil {
		return *a.config.escapeToMinimize
	}
	return true
}

// escapeToMinimize resolves the effective setting considering the active
// screen's ESCAPE_TO_MINIMIZE class variable (Python's escape_to_minimize).
func (a *App) escapeToMinimizeEffective() bool {
	if s := screenOf(a.Screen()); s != nil {
		if s.EscapeToMinimize != nil {
			return *s.EscapeToMinimize
		}
		if value, ok := s.classEscapeToMinimize(); ok && value != nil {
			return *value
		}
	}
	return a.EscapeToMinimize()
}

// HorizontalBreakpoints returns HORIZONTAL_BREAKPOINTS.
func (a *App) HorizontalBreakpoints() []ScreenBreakpoint {
	if a == nil {
		return nil
	}
	return appBreakpointsToScreen(a.config.horizontalBreakpoints)
}

// VerticalBreakpoints returns VERTICAL_BREAKPOINTS.
func (a *App) VerticalBreakpoints() []ScreenBreakpoint {
	if a == nil {
		return nil
	}
	return appBreakpointsToScreen(a.config.verticalBreakpoints)
}

func appBreakpointsToScreen(values []appBreakpoint) []ScreenBreakpoint {
	if values == nil {
		return nil
	}
	result := make([]ScreenBreakpoint, 0, len(values))
	for _, value := range values {
		result = append(result, ScreenBreakpoint{Dimension: value.Minimum, ClassName: value.Class})
	}
	return result
}

// DisableTooltips reports whether tooltips are disabled (used by tests).
func (a *App) DisableTooltips() bool { return a != nil && a.disableTooltips }

// SetDisableTooltips sets whether tooltips are disabled.
func (a *App) SetDisableTooltips(value bool) { a.disableTooltips = value }

// DisableNotifications reports whether notifications are disabled (tests).
func (a *App) DisableNotifications() bool { return a != nil && a.disableNotifications }

// SetDisableNotifications sets whether notifications are disabled.
func (a *App) SetDisableNotifications(value bool) { a.disableNotifications = value }

// BatchCount returns the current batch update depth (Python's _batch_count).
func (a *App) BatchCount() int {
	if a == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.batchCount
}

// DOMReady reports whether the DOM is ready (Python's _dom_ready).
func (a *App) DOMReady() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.domReady
}

// SetDOMReady marks the DOM as ready (Python's _dom_ready = True).
func (a *App) SetDOMReady(value ...bool) {
	valueTrue := true
	if len(value) > 0 {
		valueTrue = value[0]
	}
	if a == nil {
		return
	}
	a.mu.Lock()
	a.domReady = valueTrue
	a.mu.Unlock()
}

// PreviousInlineHeight returns the previous inline height, if any.
func (a *App) PreviousInlineHeight() *int {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.previousInlineHeight == nil {
		return nil
	}
	value := *a.previousInlineHeight
	return &value
}

// SetPreviousInlineHeight sets the previous inline height.
func (a *App) SetPreviousInlineHeight(height int) {
	if a == nil {
		return
	}
	a.mu.Lock()
	value := height
	a.previousInlineHeight = &value
	a.mu.Unlock()
}

// MouseOver returns the widget directly under the mouse (Python's mouse_over).
func (a *App) MouseOver() any {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mouseOver
}

// SetMouseOver sets mouse_over and hover_over (Python's _set_mouse_over).
func (a *App) SetMouseOver(widget any, hoverWidget any) {
	a.setMouseOver(widget, hoverWidget)
}

// MouseCaptured returns the widget capturing mouse events (Python's
// mouse_captured).
func (a *App) MouseCaptured() any {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mouseCaptured
}

// MousePosition returns the current screen-space mouse position.
func (a *App) MousePosition() txgeom.Offset {
	if a == nil {
		return txgeom.Offset{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mousePosition
}

// Keymap returns the app's keymap (Python's _keymap).
func (a *App) Keymap() txbinding.Keymap {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.keymap == nil {
		return nil
	}
	result := make(txbinding.Keymap, len(a.keymap))
	for key, value := range a.keymap {
		result[key] = value
	}
	return result
}

// Stylesheet returns the app's stylesheet (Python's stylesheet attribute).
func (a *App) Stylesheet() *Stylesheet {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stylesheet
}

// CSSPaths returns the app's resolved CSS paths (Python's css_path).
func (a *App) CSSPaths() []string {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.cssPath...)
}

// InlineCSS returns the app's inline CSS (Python's CSS class variable).
func (a *App) InlineCSS() string {
	if a != nil && a.config.css != nil {
		return *a.config.css
	}
	return ""
}

// SetPointerShape writes the Kitty pointer shape escape sequence (Python's
// _set_pointer_shape).
func (a *App) SetPointerShape(shape any) {
	a.setPointerShape(shape)
}

func (a *App) setPointerShape(shape any) {
	name := ""
	switch typed := shape.(type) {
	case string:
		name = typed
	case fmt.Stringer:
		name = typed.String()
	default:
		if text, ok := appAnyString(shape); ok {
			name = text
		}
	}
	if a.driver != nil {
		a.driver.Write("\x1b]22;" + name + "\a")
	}
}

// EscapeToMinimizeScreen returns the escape-to-minimize setting for the
// current screen.
func (a *App) EscapeToMinimizeScreen() bool { return a.escapeToMinimizeEffective() }

// HandleBindingsClash handles a clash between bindings (Python's
// handle_bindings_clash; intended to be overridden).
func (a *App) HandleBindingsClash(clashedBindings []txbinding.Binding, node any) {
	if provider, ok := appOwnerProvider[interface {
		DOMHandleBindingsClash([]txbinding.Binding, any)
	}](a.outerSelf()); ok {
		provider.DOMHandleBindingsClash(clashedBindings, node)
	}
}

// UpdateMouseOver updates the mouse over after the next refresh (Python's
// _update_mouse_over).
func (a *App) UpdateMouseOver(screen any) {
	a.updateMouseOver(screen)
}

func (a *App) updateMouseOver(screen any) {
	if a == nil || screen == nil {
		return
	}
	if a.MouseOver() == nil || !appScreenIsActive(screen) {
		return
	}
	a.CallAfterRefresh(func() {
		hoverWidgets, err := appScreenGetHoverWidgetsAt(screen, a.MousePosition())
		if err != nil || hoverWidgets == nil {
			return
		}
		mouseOver, hoverOver := hoverWidgets.Widgets()
		if !appSameWidget(mouseOver, a.MouseOver()) || !appSameWidget(hoverOver, a.hoverOverValue()) {
			a.setMouseOver(mouseOver, hoverOver)
		}
	})
}

func (a *App) hoverOverValue() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hoverOver
}

func appSameWidget(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return screenSameWidget(first, second)
}

// setMouseOver implements Python's _set_mouse_over.
func (a *App) setMouseOver(widget any, hoverWidget any) {
	a.mu.Lock()
	currentMouseOver := a.mouseOver
	currentHoverOver := a.hoverOver
	a.mu.Unlock()

	if widget == nil {
		if currentMouseOver != nil {
			appPostToWidget(currentMouseOver, NewLeave(currentMouseOver))
			a.mu.Lock()
			a.mouseOver = nil
			a.mu.Unlock()
		}
	} else if !appSameWidget(a.MouseOver(), widget) {
		if currentMouseOver != nil {
			appPostToWidget(currentMouseOver, NewLeave(currentMouseOver))
		}
		appPostToWidget(widget, NewEnter(widget))
		a.mu.Lock()
		a.mouseOver = widget
		a.mu.Unlock()
	}

	if currentHoverOver != nil {
		appSetMouseHover(currentHoverOver, false)
	}
	if hoverWidget != nil {
		appSetMouseHover(hoverWidget, true)
		if appWidgetHasHoverStyle(hoverWidget) {
			if dn := domNodeOf(hoverWidget); dn != nil {
				dn.UpdateNodeStyles()
			}
		}
	}
	if currentHoverOver != nil && !appSameWidget(currentHoverOver, hoverWidget) && appWidgetHasHoverStyle(currentHoverOver) {
		if dn := domNodeOf(currentHoverOver); dn != nil {
			dn.UpdateNodeStyles()
		}
	}
	a.mu.Lock()
	a.hoverOver = hoverWidget
	a.mu.Unlock()
}

func appPostToWidget(widget any, message any) {
	if widget == nil || message == nil {
		return
	}
	if poster, ok := widget.(interface{ PostMessage(any) bool }); ok {
		poster.PostMessage(message)
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		dn.PostMessage(message)
	}
}

func appSetMouseHover(widget any, value bool) {
	if widget == nil {
		return
	}
	if dn := domNodeOf(widget); dn != nil {
		if w := widgetOf(dn.outerSelf()); w != nil {
			_ = w.SetMouseHover(value)
			return
		}
	}
	if w := widgetOf(widget); w != nil {
		_ = w.SetMouseHover(value)
	}
}

func appWidgetHasHoverStyle(widget any) bool {
	if dn := domNodeOf(widget); dn != nil {
		return dn.hasHoverStyle
	}
	return false
}

// appWidgetBase returns the embedded *Widget for a widget-like value.
func appWidgetBase(widget any) *Widget {
	if w, ok := widget.(*Widget); ok {
		return w
	}
	if w := widgetOf(widget); w != nil {
		return w
	}
	return nil
}

// CaptureMouse sends all mouse events to the given widget (Python's
// capture_mouse).
func (a *App) CaptureMouse(widget any) {
	a.captureMouse(widget)
}

func (a *App) captureMouse(widget any) {
	if a == nil {
		return
	}
	a.mu.Lock()
	current := a.mouseCaptured
	if appSameWidget(widget, current) {
		a.mu.Unlock()
		return
	}
	position := a.mousePosition
	if current != nil {
		appPostToWidget(current, NewMouseRelease(position))
	}
	a.mouseCaptured = widget
	a.mu.Unlock()
	if widget != nil {
		appPostToWidget(widget, NewMouseCapture(position))
	}
	if screen := a.Screen(); screen != nil {
		appScreenUpdatePointerShape(screen)
	}
}

// SetFocus focuses (or unfocuses) a widget (Python's set_focus).
func (a *App) SetFocus(widget any, scrollVisible ...bool) {
	scroll := true
	if len(scrollVisible) > 0 {
		scroll = scrollVisible[0]
	}
	if screen := a.Screen(); screen != nil {
		appRunOnScreenPump(screen, func() {
			appScreenSetFocus(screen, widget, scroll, false)
		})
	}
}

// appRunOnScreenPump runs fn on the screen's message pump goroutine and waits
// for it to finish (when the pump is running and the caller is on another
// goroutine). This serializes style mutations triggered by app-level methods
// called from outside the message loop (for example by tests) with the
// screen's layout and render work, which reads widget styles.
func appRunOnScreenPump(screen any, fn func()) {
	if fn == nil {
		return
	}
	pump := screenPumpOf(screen)
	if pump == nil || !pump.IsRunning() || currentActiveMessagePump() == pump {
		fn()
		return
	}
	// During startup the initial screen's pump is gated inside
	// Screen.PreProcess until App.OnMount runs; the gate is released later by
	// this goroutine (the app pump) in runStartupSequence. A callback posted
	// now cannot run until then, so waiting would only hit the 10s fallback
	// and drop fn. The gated screen pump is idle, so run inline instead.
	if app := appOf(pump.App()); app != nil &&
		currentActiveMessagePump() == &app.MessagePump &&
		app.startupScreenGated() && pump == screenPumpOf(app.Screen()) {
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
		// Avoid running concurrently with the pump if it is merely slow.
	}
}

// appScreenBase returns the embedded *Screen for a screen-like value, or nil.
func appScreenBase(screen any) *Screen {
	if screen == nil {
		return nil
	}
	if base, ok := screen.(*Screen); ok {
		return base
	}
	if provider, ok := screen.(interface{ ScreenBase() *Screen }); ok {
		return provider.ScreenBase()
	}
	return nil
}

func appIsSystemModalScreen(screen any) bool {
	if screen == nil {
		return false
	}
	if _, ok := screen.(*SystemModalScreen); ok {
		return true
	}
	for _, node := range buildTypeChain(screen) {
		if domClassName(node.typ) == "SystemModalScreen" {
			return true
		}
	}
	return false
}

func appIsScreenValue(value any) bool {
	if value == nil {
		return false
	}
	if domIsScreenNode(value) {
		return true
	}
	return appScreenBase(value) != nil
}

// appScreen adapters -------------------------------------------------------

func appScreenIsActive(screen any) bool {
	if provider, ok := screen.(interface{ IsActive() bool }); ok {
		return provider.IsActive()
	}
	if s := screenOf(screen); s != nil {
		return s.IsActive()
	}
	return false
}

func appScreenIsCurrent(screen any) bool {
	if provider, ok := screen.(interface{ IsCurrent() bool }); ok {
		return provider.IsCurrent()
	}
	if s := screenOf(screen); s != nil {
		return s.IsCurrent()
	}
	return false
}

func appScreenIsRunning(screen any) bool {
	if provider, ok := screen.(interface{ IsRunning() bool }); ok {
		return provider.IsRunning()
	}
	if dn := domNodeOf(screen); dn != nil {
		return dn.IsRunning()
	}
	return false
}

func appScreenIsMounted(screen any) bool {
	if provider, ok := screen.(interface{ IsMounted() bool }); ok {
		return provider.IsMounted()
	}
	if dn := domNodeOf(screen); dn != nil {
		return dn.IsMounted()
	}
	return false
}

func appScreenPostMessage(screen any, message any) bool {
	if screen == nil || message == nil {
		return false
	}
	if provider, ok := screen.(interface{ PostMessage(any) bool }); ok {
		return provider.PostMessage(message)
	}
	if dn := domNodeOf(screen); dn != nil {
		return dn.PostMessage(message)
	}
	return false
}

func appScreenForwardEvent(screen any, event any) {
	if screen == nil || event == nil {
		return
	}
	if message, ok := event.(MessageItem); ok {
		if provider, ok := screen.(interface{ ForwardEvent(MessageItem) }); ok {
			provider.ForwardEvent(message)
			return
		}
	}
	if provider, ok := screen.(interface{ ForwardEvent(any) }); ok {
		provider.ForwardEvent(event)
		return
	}
	if s := screenOf(screen); s != nil {
		if message, ok := event.(MessageItem); ok {
			s.ForwardEvent(message)
		}
		return
	}
	if w := widgetOf(screen); w != nil {
		w.ForwardEvent(event)
	}
}

func appScreenClearTooltip(screen any) {
	if provider, ok := screen.(interface{ ClearTooltip() }); ok {
		provider.ClearTooltip()
		return
	}
	if s := screenOf(screen); s != nil {
		s.ClearTooltip()
	}
}

func appScreenUpdateAutoFocus(screen any) {
	if provider, ok := screen.(interface{ UpdateAutoFocus() }); ok {
		provider.UpdateAutoFocus()
		return
	}
	if s := screenOf(screen); s != nil {
		s.UpdateAutoFocus()
	}
}

func appScreenScreenResized(screen any, size txgeom.Size) {
	if provider, ok := screen.(interface{ ScreenResized(txgeom.Size) }); ok {
		provider.ScreenResized(size)
		return
	}
	if s := screenOf(screen); s != nil {
		s.ScreenResized(size)
	}
}

func appScreenRefresh(screen any, repaint bool, layout bool) {
	if dn := domNodeOf(screen); dn != nil {
		options := make([]DOMRefreshOption, 0, 2)
		if repaint {
			options = append(options, WithDOMRefreshRepaint(true))
		}
		if layout {
			options = append(options, WithDOMRefreshLayout(true))
		}
		dn.Refresh(options...)
	}
}

func appScreenUpdateNodeStyles(screen any, animate bool) {
	if dn := domNodeOf(screen); dn != nil {
		dn.UpdateNodeStyles(animate)
	}
}

func appScreenSetFocus(screen any, widget any, scrollVisible bool, fromAppFocus bool) {
	if provider, ok := screen.(interface{ SetFocus(any, ...bool) }); ok {
		provider.SetFocus(widget, scrollVisible, fromAppFocus)
		return
	}
	if provider, ok := screen.(interface{ SetFocus(any, bool, bool) }); ok {
		provider.SetFocus(widget, scrollVisible, fromAppFocus)
		return
	}
	if provider, ok := screen.(interface{ SetFocus(any, bool) }); ok {
		provider.SetFocus(widget, scrollVisible)
		return
	}
	if provider, ok := screen.(interface{ SetFocus(any) }); ok {
		provider.SetFocus(widget)
		return
	}
	if s := screenOf(screen); s != nil {
		s.SetFocus(widget, scrollVisible, fromAppFocus)
	}
}

func appScreenFocused(screen any) any {
	if provider, ok := screen.(interface{ Focused() any }); ok {
		return provider.Focused()
	}
	if s := screenOf(screen); s != nil {
		return s.Focused
	}
	return nil
}

func appScreenMaximized(screen any) any {
	if provider, ok := screen.(interface{ Maximized() any }); ok {
		return provider.Maximized()
	}
	if s := screenOf(screen); s != nil {
		return s.Maximized
	}
	return nil
}

func appScreenMinimize(screen any) {
	if provider, ok := screen.(interface{ Minimize() }); ok {
		provider.Minimize()
		return
	}
	if s := screenOf(screen); s != nil {
		s.Minimize()
	}
}

func appScreenActionMaximize(screen any) error {
	if provider, ok := screen.(interface{ ActionMaximize() error }); ok {
		return provider.ActionMaximize()
	}
	if s := screenOf(screen); s != nil {
		return s.ActionMaximize()
	}
	return nil
}

func appScreenActionMinimize(screen any) error {
	if provider, ok := screen.(interface{ ActionMinimize() error }); ok {
		return provider.ActionMinimize()
	}
	if s := screenOf(screen); s != nil {
		return s.ActionMinimize()
	}
	return nil
}

func appScreenResetFocus(screen any, widget any, avoiding []any) {
	if provider, ok := screen.(interface{ ResetFocus(any, ...[]any) }); ok {
		provider.ResetFocus(widget, avoiding)
		return
	}
	if provider, ok := screen.(interface{ ResetFocus(any, []any) }); ok {
		provider.ResetFocus(widget, avoiding)
		return
	}
	if s := screenOf(screen); s != nil {
		s.ResetFocus(widget, avoiding)
	}
}

func appScreenPushResultCallback(screen any, requester any, callback func(any), future any) {
	if provider, ok := screen.(interface{ PushResultCallback(any, func(any), any) }); ok {
		provider.PushResultCallback(requester, callback, future)
		return
	}
	if s := screenOf(screen); s != nil {
		s.PushResultCallback(requester, callback, future)
	}
}

func appScreenPopResultCallback(screen any) {
	if provider, ok := screen.(interface{ PopResultCallback() }); ok {
		provider.PopResultCallback()
		return
	}
	if s := screenOf(screen); s != nil {
		s.PopResultCallback()
	}
}

func appScreenGetWidgetAt(screen any, x, y int) (any, txgeom.Region, error) {
	if provider, ok := screen.(interface {
		GetWidgetAt(int, int) (any, txgeom.Region, error)
	}); ok {
		return provider.GetWidgetAt(x, y)
	}
	if s := screenOf(screen); s != nil {
		return s.GetWidgetAt(x, y)
	}
	return nil, txgeom.Region{}, txtexterrors.NewNoWidget()
}

func appScreenGetHoverWidgetsAt(screen any, position txgeom.Offset) (*HoverWidgets, error) {
	if provider, ok := screen.(interface {
		GetHoverWidgetsAt(int, int) (*HoverWidgets, error)
	}); ok {
		return provider.GetHoverWidgetsAt(position.X, position.Y)
	}
	if s := screenOf(screen); s != nil {
		return s.GetHoverWidgetsAt(position.X, position.Y)
	}
	return nil, txtexterrors.NewNoWidget()
}

func appScreenUpdatePointerShape(screen any) {
	if provider, ok := screen.(interface{ UpdatePointerShape() }); ok {
		provider.UpdatePointerShape()
		return
	}
	if s := screenOf(screen); s != nil {
		s.UpdatePointerShape()
	}
}

func appScreenClearSelection(screen any) {
	if provider, ok := screen.(interface{ ClearSelection() }); ok {
		provider.ClearSelection()
		return
	}
	if s := screenOf(screen); s != nil {
		s.ClearSelection()
	}
}

func appScreenBackgroundAlpha(screen any) float64 {
	if dn := domNodeOf(screen); dn != nil {
		if styles := dn.Styles(); styles != nil {
			return styles.Background().A
		}
	}
	return 1
}

func appScreenInlineHeight(screen any, size txgeom.Size) int {
	if provider, ok := screen.(interface{ GetInlineHeight(txgeom.Size) int }); ok {
		return provider.GetInlineHeight(size)
	}
	if s := screenOf(screen); s != nil {
		return s.GetInlineHeight(size)
	}
	return size.Height
}

func appScreenSize(screen any) (txgeom.Size, bool) {
	if provider, ok := screen.(interface{ Size() txgeom.Size }); ok {
		return provider.Size(), true
	}
	if s := screenOf(screen); s != nil {
		return s.Size(), true
	}
	return txgeom.Size{}, false
}

func appScreenCssPaths(screen any) []string { //nolint:revive // legacy name referenced by tests
	if provider, ok := screen.(interface{ CSSPaths() []string }); ok {
		return append([]string(nil), provider.CSSPaths()...)
	}
	if s := screenOf(screen); s != nil {
		return append([]string(nil), s.CSSPaths...)
	}
	return nil
}

func appScreenInlineCSS(screen any) string {
	if provider, ok := screen.(interface{ CSS() string }); ok {
		return provider.CSS()
	}
	if s := screenOf(screen); s != nil {
		return s.CSS
	}
	return ""
}

func appScreenScopedCSS(screen any) bool {
	if dn := domNodeOf(screen); dn != nil {
		return dn.ScopedCSS()
	}
	return true
}

func appScreenCssTypeName(screen any) string { //nolint:revive // legacy name referenced by tests
	if dn := domNodeOf(screen); dn != nil {
		return dn.CSSTypeName()
	}
	return ""
}

func appScreenClassName(screen any) string {
	if dn := domNodeOf(screen); dn != nil {
		return domClassName(reflect.TypeOf(dn.outerSelf()))
	}
	return domClassName(reflect.TypeOf(screen))
}

func appScreenCssUpdateCount(screen any) int { //nolint:revive // legacy name referenced by tests
	if provider, ok := screen.(interface{ CSSUpdateCount() int }); ok {
		return provider.CSSUpdateCount()
	}
	if s := screenOf(screen); s != nil {
		return s.CSSUpdateCount
	}
	return -1
}

func appScreenSetCssUpdateCount(screen any, count int) { //nolint:revive // legacy name referenced by tests
	if provider, ok := screen.(interface{ SetCSSUpdateCount(int) }); ok {
		provider.SetCSSUpdateCount(count)
		return
	}
	if s := screenOf(screen); s != nil {
		s.CSSUpdateCount = count
	}
}

func appScreenMarkCssUpdated(screen any, count int) { //nolint:revive // legacy name referenced by tests
	appScreenSetCssUpdateCount(screen, count)
}

// ---------------------------------------------------------------------------
// Registration / mounting
// ---------------------------------------------------------------------------

// isRegistered reports whether widget (outer identity) is in the app registry.
func (a *App) isRegistered(widget any) bool {
	if a == nil || widget == nil {
		return false
	}
	a.registryMu.Lock()
	defer a.registryMu.Unlock()
	_, ok := a.registry[appRegistryKey(widget)]
	return ok
}

func appRegistryKey(widget any) any {
	if dn := domNodeOf(widget); dn != nil {
		return domOuterOf(dn)
	}
	return widget
}

func (a *App) addRegistry(widget any) {
	if a == nil || widget == nil {
		return
	}
	a.registryMu.Lock()
	a.registry[appRegistryKey(widget)] = struct{}{}
	a.registryMu.Unlock()
}

func (a *App) removeRegistry(widget any) {
	if a == nil || widget == nil {
		return
	}
	a.registryMu.Lock()
	delete(a.registry, appRegistryKey(widget))
	a.registryMu.Unlock()
}

// IsMounted reports whether a widget is mounted (Python's is_mounted).
func (a *App) IsMounted(widget any) bool { return a.isRegistered(widget) }

// RegisterWidgets is an alias for Register used by reflective registration.
func (a *App) RegisterWidgets(parent any, widgets []any, before *int, after *int) ([]any, error) {
	return a.Register(parent, widgets, before, after)
}

// Register registers widget(s) so they may receive events (Python's
// _register). It implements WidgetRegistrar.
func (a *App) Register(parent any, widgets []any, before *int, after *int) ([]any, error) {
	if len(widgets) == 0 {
		return []any{}, nil
	}
	parentDOM := domNodeOf(parent)
	if parentDOM == nil {
		return nil, NewAppError(fmt.Sprintf("Can't register %s; expected a DOM node", txpycompat.StrRepr(fmt.Sprintf("%v", parent))))
	}
	widgetList := widgets
	if before != nil || after != nil {
		widgetList = make([]any, len(widgets))
		for index := range widgets {
			widgetList[index] = widgets[len(widgets)-1-index]
		}
	}
	newWidgets := make([]any, 0, len(widgets))
	for _, widget := range widgetList {
		if appWidgetBase(widget) == nil {
			return nil, NewAppError(fmt.Sprintf("Can't register %v; expected a Widget instance", widget))
		}
		dn := domNodeOf(widget)
		if dn == nil {
			return nil, NewAppError(fmt.Sprintf("Can't register %v; expected a Widget instance", widget))
		}
		dn.SetClosing(false)
		dn.SetClosed(false)
		dn.SetPruning(false)
		if !a.isRegistered(widget) {
			newWidgets = append(newWidgets, widget)
			if err := a.registerChild(parent, widget, before, after); err != nil {
				return nil, err
			}
			if dn.nodes != nil && dn.nodes.Len() > 0 {
				children := dn.nodes.Values()
				if _, err := a.Register(widget, children, nil, nil); err != nil {
					return nil, err
				}
			}
		}
	}
	stylesheet := a.Stylesheet()
	for _, widget := range newWidgets {
		if stylesheet != nil {
			_ = stylesheet.Apply(widget)
		}
		a.scheduleStartWidgetMessages(widget)
	}
	if !a.IsRunning() {
		// If the app is not running, prevent awaiting of the widget tasks.
		return []any{}, nil
	}
	return append([]any(nil), widgets...), nil
}

// startWidgetMessages starts a widget's message pump (Python's
// _start_messages).
func (a *App) startWidgetMessages(widget any) {
	dn := domNodeOf(widget)
	if dn == nil {
		return
	}
	dn.StartMessages()
}

// scheduleStartWidgetMessages starts a widget's message pump immediately,
// unless the app is still in its startup sequence or an app operation has
// deferred starts. Deferring avoids concurrent reads of widget styles while
// the app goroutine is still applying CSS.
func (a *App) scheduleStartWidgetMessages(widget any) {
	if a == nil || widget == nil {
		return
	}
	a.deferredStartMu.Lock()
	if !a.startupFinished || a.deferStartDepth > 0 {
		a.deferredStarts = append(a.deferredStarts, widget)
		a.deferredStartMu.Unlock()
		return
	}
	a.deferredStartMu.Unlock()
	a.startWidgetMessages(widget)
}

// beginDeferredStarts enters a scope in which new widget pumps are not started
// until endDeferredStarts.
func (a *App) beginDeferredStarts() {
	a.deferredStartMu.Lock()
	a.deferStartDepth++
	a.deferredStartMu.Unlock()
}

// endDeferredStarts leaves a deferred-start scope, starting queued widget
// pumps when the outermost scope ends.
func (a *App) endDeferredStarts() {
	a.deferredStartMu.Lock()
	if a.deferStartDepth > 0 {
		a.deferStartDepth--
	}
	if a.deferStartDepth > 0 || !a.startupFinished {
		a.deferredStartMu.Unlock()
		return
	}
	widgets := a.deferredStarts
	a.deferredStarts = nil
	a.deferredStartMu.Unlock()
	for _, widget := range widgets {
		a.startWidgetMessages(widget)
	}
}

// drainStartupStarts starts the widget pumps queued during startup and waits
// for them to complete their Compose/Mount preludes. Newly registered child
// pumps are appended to deferredStarts while startupFinished is false, so the
// loop walks the whole composed widget tree.
//
// Widget pumps are started in batches (concurrently, as Python's mount_all
// does).
func (a *App) drainStartupStarts() {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	screenPump := screenPumpOf(a.Screen())
	for {
		a.deferredStartMu.Lock()
		if len(a.deferredStarts) == 0 {
			a.deferredStartMu.Unlock()
			return
		}
		batch := append([]any(nil), a.deferredStarts...)
		a.deferredStarts = nil
		a.deferredStartMu.Unlock()
		for _, widget := range batch {
			a.startWidgetMessages(widget)
		}
		for _, widget := range batch {
			pump := screenPumpOf(widget)
			if pump == nil {
				continue
			}
			if pump == screenPump && screenPump != nil && a.startupScreenGated() {
				// The initial screen's PreProcess composes children then waits
				// for App.OnMount before dispatching Mount. Wait only for its
				// Compose to finish here.
				composed := a.startupScreenComposedChan()
				if composed != nil {
					select {
					case <-composed:
					case <-pump.Done():
					case <-timer.C:
						return
					}
				}
				continue
			}
			select {
			case <-pump.MountedEvent():
			case <-pump.Done():
			case <-timer.C:
				return
			}
		}
	}
}

// beginStartupScreenGate arms the initial screen Mount gate.
func (a *App) beginStartupScreenGate() {
	a.startupGateMu.Lock()
	a.startupScreenGate = make(chan struct{})
	a.startupScreenComposed = make(chan struct{})
	a.startupScreenOnce = sync.Once{}
	a.startupGateMu.Unlock()
}

// startupScreenGateChannels returns the screen Mount gate and Compose-done
// channel when the gate is armed.
func (a *App) startupScreenGateChannels() (gate chan struct{}, composed chan struct{}) {
	if a == nil {
		return nil, nil
	}
	a.startupGateMu.Lock()
	defer a.startupGateMu.Unlock()
	return a.startupScreenGate, a.startupScreenComposed
}

func (a *App) startupScreenGated() bool {
	gate, _ := a.startupScreenGateChannels()
	return gate != nil
}

func (a *App) startupScreenComposedChan() chan struct{} {
	_, composed := a.startupScreenGateChannels()
	return composed
}

// signalStartupScreenComposed reports that the initial screen finished its
// Compose step.
func (a *App) signalStartupScreenComposed() {
	if a == nil {
		return
	}
	a.startupScreenOnce.Do(func() {
		a.startupGateMu.Lock()
		composed := a.startupScreenComposed
		a.startupGateMu.Unlock()
		if composed != nil {
			close(composed)
		}
	})
}

// releaseStartupScreenGate allows the initial screen to dispatch Mount.
func (a *App) releaseStartupScreenGate() {
	if a == nil {
		return
	}
	a.startupGateMu.Lock()
	gate := a.startupScreenGate
	a.startupScreenGate = nil
	a.startupGateMu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// flushDeferredStarts marks startup finished and starts any widget pumps that
// were deferred during startup.
func (a *App) flushDeferredStarts() {
	a.deferredStartMu.Lock()
	a.startupFinished = true
	a.deferredStartMu.Unlock()
	a.endDeferredStarts()
}

// waitForStartupMounts blocks until every widget pump started for the initial
// screen has completed its pre-process (compose and Mount), then re-applies
// the screen's styles.
//
// Python's App._on_compose awaits mount_all, so composed widgets receive their
// Mount event (and run OnMount) before the screen processes its queued
// ScreenResume. Go widget pumps run on separate goroutines, so without this
// barrier a widget's OnMount (which may toggle classes such as `-selected`)
// can race with the screen's ScreenResume style update and leave the widget
// rendered with stale styles. The final style update guarantees all classes
// changed during mount are reflected.
func (a *App) waitForStartupMounts() {
	screen := a.Screen()
	if screen == nil {
		return
	}
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		pending := make([]*MessagePump, 0)
		for _, node := range screenWalkWithSelf(screen) {
			pump := screenPumpOf(node)
			if pump == nil || pump == &a.MessagePump {
				continue
			}
			if !pump.IsStarted() || pump.IsMounted() || pump.IsClosed() {
				continue
			}
			pending = append(pending, pump)
		}
		if len(pending) == 0 {
			break
		}
		for _, pump := range pending {
			select {
			case <-pump.MountedEvent():
			case <-pump.Done():
			case <-timer.C:
				return
			}
		}
	}
	appRunOnScreenPump(screen, func() { a.updateStylesNow(screen, false) })
}

// registerChild adds child to parent's node list, attaches it and notifies it
// of registration (Python's _register_child).
func (a *App) registerChild(parent any, child any, before *int, after *int) error {
	if before != nil && after != nil {
		return NewAppError("Only one of 'before' and 'after' may be specified.")
	}
	parentDOM := domNodeOf(parent)
	childDOM := domNodeOf(child)
	if parentDOM == nil || childDOM == nil {
		return NewAppError(fmt.Sprintf("Can't register %v", child))
	}
	if parentDOM.nodes == nil {
		parentDOM.ensureDOMInit()
	}
	childOuter := domOuterOf(childDOM)
	if parentDOM.nodes.Index(childOuter) < 0 {
		var err error
		switch {
		case before != nil:
			err = parentDOM.nodes.Insert(*before, childOuter)
		case after != nil && *after != -1:
			err = parentDOM.nodes.Insert(*after+1, childOuter)
		default:
			err = parentDOM.nodes.Append(childOuter)
		}
		if err != nil {
			return err
		}
	}
	a.addRegistry(child)
	childDOM.Attach(&parentDOM.MessagePump)
	// Python: child._post_register(self)
	if poster, ok := child.(interface{ PostRegister(any) }); ok {
		poster.PostRegister(a)
	} else {
		childDOM.PostRegister(a)
	}
	return nil
}

// Unregister unregisters a widget (Python's _unregister).
func (a *App) Unregister(widget any) {
	if a == nil || widget == nil {
		return
	}
	if w := widgetOf(widget); w != nil {
		w.Blur()
	}
	dn := domNodeOf(widget)
	if dn == nil {
		return
	}
	if parent := dn.ParentDOMNode(); parent != nil && parent != &a.DOMNode {
		if parent.nodes != nil {
			parent.nodes.Remove(domOuterOf(dn))
		}
		dn.Detach()
	}
	a.removeRegistry(widget)
}

// StartWidget starts a widget (Python's _start_widget).
func (a *App) StartWidget(parent any, widget any) {
	dn := domNodeOf(widget)
	if dn == nil {
		return
	}
	if parentDOM := domNodeOf(parent); parentDOM != nil {
		dn.Attach(&parentDOM.MessagePump)
	}
	dn.StartMessages()
	a.addRegistry(widget)
}

// Mount mounts widgets relative to the app's current screen (Python's
// mount).
func (a *App) Mount(widgets []any, options ...MountOption) (*AwaitMount, error) {
	screen := a.Screen()
	if screen == nil {
		return nil, NewMountError("No screens on stack")
	}
	return appScreenMount(screen, widgets, options...)
}

// MountAll mounts widgets from a slice (Python's mount_all).
func (a *App) MountAll(widgets []any, options ...MountOption) (*AwaitMount, error) {
	return a.Mount(widgets, options...)
}

// MountWidgets is a convenience wrapper accepting variadic widgets.
func (a *App) MountWidgets(widgets ...any) (*AwaitMount, error) {
	return a.Mount(widgets)
}

func appScreenMount(screen any, widgets []any, options ...MountOption) (*AwaitMount, error) {
	filtered := make([]MountOption, 0, len(options))
	for _, option := range options {
		if option != nil {
			filtered = append(filtered, option)
		}
	}
	options = filtered
	if base := appScreenBase(screen); base != nil {
		return base.Mount(widgets, options...)
	}
	if s := screenOf(screen); s != nil {
		return s.Mount(widgets, options...)
	}
	if provider, ok := screen.(interface {
		MountAll([]any, ...MountOption) (*AwaitMount, error)
	}); ok {
		return provider.MountAll(widgets, options...)
	}
	if provider, ok := screen.(interface {
		Mount([]any, ...MountOption)
	}); ok {
		provider.Mount(widgets, options...)
		return NewAwaitMount(nil, widgets), nil
	}
	return nil, NewMountError(fmt.Sprintf("Can't mount widgets on %v", screen))
}

// Compose returns the widgets to compose (Python's App.compose). Override on
// the app type to add widgets; apps may also supply a composition through
// WithAppCompose.
func (a *App) Compose() []any { return nil }

// collectCompose invokes the app's compose method and returns the widgets.
func (a *App) collectCompose() ([]any, error) {
	if a != nil && a.config.compose != nil {
		widgets := a.config.compose()
		return appNormalizeComposeResult(widgets)
	}
	owner := a.outerSelf()
	if provider, ok := appOwnerProvider[interface {
		Compose() ([]any, error)
	}](owner); ok {
		widgets, err := provider.Compose()
		if err != nil {
			return nil, NewAppError(fmt.Sprintf("%v compose() method raised an error; %v", a, err))
		}
		return appNormalizeComposeResult(widgets)
	}
	if provider, ok := appOwnerProvider[interface{ Compose() []any }](owner); ok {
		return appNormalizeComposeResult(provider.Compose())
	}
	if provider, ok := appOwnerProvider[interface{ Compose() error }](owner); ok {
		if err := provider.Compose(); err != nil {
			return nil, NewAppError(fmt.Sprintf("%v compose() method raised an error; %v", a, err))
		}
		return nil, nil
	}
	return appNormalizeComposeResult(a.Compose())
}

// appNormalizeComposeResult flattens an App.compose result into widgets.
//
// Like Widget/Screen compose (Python's compose() in compose.py), the result
// may contain ComposeBlock / ComposeWith values, nested slices of widgets, or
// plain widgets. ComposeBlock children are attached to their container via
// ComposeAddChild and every child is validated.
func appNormalizeComposeResult(result []any) ([]any, error) {
	if result == nil {
		return nil, nil
	}
	return composeFlatten(result)
}

// OnCompose handles the Compose event by composing and mounting the app's
// widgets on the current screen (Python's App._on_compose).
func (a *App) OnCompose(_ *Compose) error {
	screen := a.Screen()
	if screen == nil {
		return nil
	}
	a.mu.Lock()
	a.composeScreen = screen
	a.mu.Unlock()
	widgets, err := a.collectCompose()
	if err != nil {
		return err
	}
	nodes := []any{}
	if dn := domNodeOf(screen); dn != nil {
		nodes = append(nodes, dn.Children()...)
	}
	nodes = append(nodes, widgets...)
	if len(nodes) == 0 {
		return nil
	}
	_, err = appScreenMount(screen, nodes)
	return err
}

// CheckRecompose checks if a recompose is required (Python's
// _check_recompose).
func (a *App) CheckRecompose() {
	a.mu.Lock()
	required := a.recomposeRequired
	if required {
		a.recomposeRequired = false
	}
	a.mu.Unlock()
	if required {
		_ = a.Recompose()
	}
}

// Recompose removes children and calls Compose again (Python's recompose).
func (a *App) Recompose() error {
	if a.IsExit() {
		return nil
	}
	screen := a.Screen()
	if screen == nil {
		return nil
	}
	a.beginDeferredStarts()
	defer a.endDeferredStarts()
	a.BeginBatch()
	defer a.EndBatch()
	if dn := domNodeOf(screen); dn != nil {
		if query, err := dn.Query("*"); err == nil && query != nil {
			if excluded, exErr := query.Exclude(".-textual-system"); exErr == nil {
				query = excluded
			}
			_ = query.Remove()
		}
	}
	widgets, err := a.collectCompose()
	if err != nil {
		return err
	}
	if len(widgets) > 0 {
		_, err = appScreenMount(screen, widgets)
		return err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Modes and screens
// ---------------------------------------------------------------------------

// appResolveFactory resolves a screen factory/callable or returns the value.
func appResolveFactory(value any) (any, bool) {
	if value == nil {
		return nil, false
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Func {
		return value, true
	}
	if rv.Type().NumIn() != 0 {
		return value, true
	}
	results, err := appReflectCall(rv, nil)
	if err != nil {
		return err, false
	}
	for _, result := range results {
		if result.IsValid() && result.CanInterface() {
			if errValue, ok := result.Interface().(error); ok {
				if errValue != nil {
					return errValue, false
				}
				continue
			}
			if appReflectIsNil(result) {
				continue
			}
			return result.Interface(), true
		}
	}
	return nil, false
}

// IsScreenInstalled reports whether a screen has been installed (Python's
// is_screen_installed).
func (a *App) IsScreenInstalled(screen any) bool {
	if a == nil || screen == nil {
		return false
	}
	a.mu.Lock()
	installed := make(map[string]any, len(a.installedScreens))
	for name, candidate := range a.installedScreens {
		installed[name] = candidate
	}
	a.mu.Unlock()
	if name, ok := screen.(string); ok {
		_, exists := installed[name]
		return exists
	}
	for _, candidate := range installed {
		resolved := candidate
		if reflect.ValueOf(candidate).Kind() == reflect.Func {
			resolved, _ = appResolveFactory(candidate)
		}
		if resolved != nil && appScreenIdentity(resolved, screen) {
			return true
		}
	}
	return false
}

// appPascalCase converts a snake_case identifier ("focus_next") to PascalCase
// ("FocusNext"), matching the Go method naming convention for action and key
// handlers.
func appPascalCase(name string) string {
	var builder strings.Builder
	for _, part := range strings.FieldsFunc(name, func(r rune) bool {
		return r == '_' || r == '-' || r == ' ' || r == '.'
	}) {
		if part == "" {
			continue
		}
		r, size := utf8.DecodeRuneInString(part)
		builder.WriteRune(unicode.ToUpper(r))
		builder.WriteString(part[size:])
	}
	return builder.String()
}

func appScreenIdentity(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	if screenSameWidget(first, second) {
		return true
	}
	firstBase, secondBase := appScreenBase(first), appScreenBase(second)
	if firstBase != nil && secondBase != nil {
		return firstBase == secondBase
	}
	if dnFirst, dnSecond := domNodeOf(first), domNodeOf(second); dnFirst != nil && dnSecond != nil {
		return dnFirst == dnSecond
	}
	return querySameNode(first, second)
}

// appResolveScreenFactory resolves a screen factory to a screen instance,
// returning other values unchanged.
func appResolveScreenFactory(candidate any, missingMessage string) (any, error) {
	if reflect.ValueOf(candidate).Kind() != reflect.Func {
		return candidate, nil
	}
	resolved, ok := appResolveFactory(candidate)
	if !ok {
		if err, isErr := resolved.(error); isErr && err != nil {
			return nil, err
		}
		return nil, NewScreenError(missingMessage)
	}
	return resolved, nil
}

// appNamedScreen resolves an installed screen by name, caching the instance
// produced by a factory.
func (a *App) appNamedScreen(name string) (any, error) {
	a.mu.Lock()
	candidate, exists := a.installedScreens[name]
	a.mu.Unlock()
	if !exists {
		return nil, txtexterrors.NewDOMKeyError("No screen called " + txpycompat.StrRepr(name) + " installed")
	}
	if reflect.ValueOf(candidate).Kind() != reflect.Func {
		return candidate, nil
	}
	resolved, err := appResolveScreenFactory(candidate, "screen factory returned no screen")
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.installedScreens[name] = resolved
	a.mu.Unlock()
	return resolved, nil
}

// GetScreen gets an installed screen (Python's get_screen). screen may be a
// screen instance or the name of an installed screen. Optional screenClass is
// a reflect.Type which the screen must satisfy.
func (a *App) GetScreen(screen any, screenClass ...reflect.Type) (any, error) {
	if a == nil {
		return nil, NewUnknownModeError("app is nil")
	}
	var nextScreen any
	if name, ok := screen.(string); ok {
		resolved, err := a.appNamedScreen(name)
		if err != nil {
			return nil, err
		}
		nextScreen = resolved
	} else {
		resolved, err := appResolveScreenFactory(screen, "screen factory returned no screen")
		if err != nil {
			return nil, err
		}
		nextScreen = resolved
	}
	if len(screenClass) > 0 && screenClass[0] != nil && !domNodeIsInstance(nextScreen, screenClass[0]) {
		return nil, txtexterrors.NewDOMTypeError(fmt.Sprintf("Expected a screen of type %s, got %T", domTypeName(screenClass[0]), nextScreen))
	}
	return nextScreen, nil
}

// getScreenInternal gets an installed screen and an AwaitMount (Python's
// _get_screen).
func (a *App) getScreenInternal(screen any) (any, *AwaitMount, error) {
	a.beginDeferredStarts()
	defer a.endDeferredStarts()
	nextScreen, err := a.GetScreen(screen)
	if err != nil {
		return nil, nil, err
	}
	dn := domNodeOf(nextScreen)
	if dn == nil {
		return nil, nil, txtexterrors.NewDOMTypeError(fmt.Sprintf("Expected a Screen, got %T", nextScreen))
	}
	parentWidget := appWidgetBase(nextScreen)
	if !dn.IsRunning() {
		widgets, registerErr := a.Register(a, []any{nextScreen}, nil, nil)
		if registerErr != nil {
			return nil, nil, registerErr
		}
		awaitMount := NewAwaitMount(parentWidget, widgets)
		a.CallNext(func() { _ = awaitMount.Await() })
		return nextScreen, awaitMount, nil
	}
	awaitMount := NewAwaitMount(parentWidget, nil)
	a.CallNext(func() { _ = awaitMount.Await() })
	return nextScreen, awaitMount, nil
}

// loadScreenCSS loads CSS associated with a screen (Python's _load_screen_css).
func (a *App) loadScreenCSS(screen any) error {
	stylesheet := a.Stylesheet()
	if stylesheet == nil {
		return nil
	}
	update := false
	for _, path := range appScreenCssPaths(screen) {
		if !stylesheet.HasSource(path, "") {
			if err := stylesheet.Read(path); err != nil {
				return err
			}
			update = true
		}
	}
	if css := appScreenInlineCSS(screen); css != "" {
		className := appScreenClassName(screen)
		classVar := className + ".CSS"
		if !stylesheet.HasSource("", classVar) {
			scope := ""
			if appScreenScopedCSS(screen) {
				scope = appScreenCssTypeName(screen)
			}
			stylesheet.AddSource(
				css,
				WithSourceReadFrom(txcsstypes.CSSLocation{Path: "", Variable: classVar}),
				WithSourceIsDefaultCSS(false),
				WithSourceScope(scope),
			)
			update = true
		}
	}
	if update {
		if err := stylesheet.Reparse(); err != nil {
			return err
		}
		if err := stylesheet.Update(a); err != nil {
			return err
		}
	}
	return nil
}

// resolveModeScreen resolves the screen configured for a MODES entry.
func (a *App) resolveModeScreen(mode string, modeValue any) (any, *AwaitMount, error) {
	if appIsScreenValue(modeValue) {
		return nil, nil, txtexterrors.NewDOMTypeError(fmt.Sprintf(
			"MODES cannot contain instances, use a type instead (got instance for %s)", txpycompat.StrRepr(mode)),
		)
	}
	newScreen, err := appResolveScreenFactory(modeValue, "mode screen factory returned no screen")
	if err != nil {
		return nil, nil, err
	}
	return a.getScreenInternal(newScreen)
}

// activateModeScreen loads the screen's CSS and resumes it.
func (a *App) activateModeScreen(screen any) error {
	if err := a.loadScreenCSS(screen); err != nil {
		return err
	}
	a.mu.Lock()
	cssUpdateCount := a.cssUpdateCount
	a.mu.Unlock()
	if appScreenCssUpdateCount(screen) != cssUpdateCount {
		a.RefreshCSS()
	}
	appScreenPostMessage(screen, NewScreenResume())
	return nil
}

// InitMode initializes a new screen stack mode (Python's _init_mode).
func (a *App) InitMode(mode string) (*AwaitMount, error) {
	a.beginDeferredStarts()
	defer a.endDeferredStarts()
	a.mu.Lock()
	stack := a.screenStacks[mode]
	a.mu.Unlock()
	if len(stack) > 0 {
		return NewAwaitMount(appWidgetBase(stack[0]), nil), nil
	}
	a.mu.Lock()
	modeValue, modeDefined := a.modes[mode]
	a.mu.Unlock()
	var screen any
	var awaitMount *AwaitMount
	if modeDefined {
		resolved, await, err := a.resolveModeScreen(mode, modeValue)
		if err != nil {
			return nil, err
		}
		screen = resolved
		awaitMount = await
		stack = append(stack, screen)
		if err := a.activateModeScreen(screen); err != nil {
			return nil, err
		}
	} else {
		screen = a.GetDefaultScreen()
		stack = append(stack, screen)
		if _, err := a.Register(a, []any{screen}, nil, nil); err != nil {
			return nil, err
		}
		appScreenPostMessage(screen, NewScreenResume())
		awaitMount = NewAwaitMount(appWidgetBase(screen), nil)
	}
	appScreenScreenResized(screen, a.Size())
	a.mu.Lock()
	a.screenStacks[mode] = stack
	a.mu.Unlock()
	return awaitMount, nil
}

// initCurrentMode initializes the current mode during Compose processing.
func (a *App) initCurrentMode() error {
	_, err := a.InitMode(a.CurrentMode())
	return err
}

// SwitchMode switches to a given mode (Python's switch_mode).
func (a *App) SwitchMode(mode string) (*AwaitMount, error) {
	if a == nil {
		return nil, NewUnknownModeError("No known mode " + txpycompat.StrRepr(mode))
	}
	if mode == a.CurrentMode() {
		return NewAwaitMount(appWidgetBase(a.Screen()), nil), nil
	}
	a.mu.Lock()
	_, known := a.modes[mode]
	a.mu.Unlock()
	if !known {
		return nil, NewUnknownModeError("No known mode " + txpycompat.StrRepr(mode))
	}
	a.beginDeferredStarts()
	defer a.endDeferredStarts()
	a.DelayUpdate()
	current := a.Screen()
	if current != nil {
		appScreenPostMessage(current, NewScreenSuspend())
		appScreenRefresh(current, true, false)
	}

	a.mu.Lock()
	_, exists := a.screenStacks[mode]
	a.mu.Unlock()
	var awaitMount *AwaitMount
	var err error
	if !exists {
		awaitMount, err = a.InitMode(mode)
		if err != nil {
			return nil, err
		}
	} else {
		awaitMount = NewAwaitMount(appWidgetBase(a.Screen()), nil)
	}
	a.mu.Lock()
	a.currentMode = mode
	a.mu.Unlock()
	screen := a.Screen()
	a.mu.Lock()
	cssUpdateCount := a.cssUpdateCount
	a.mu.Unlock()
	if appScreenCssUpdateCount(screen) != cssUpdateCount {
		a.RefreshCSS()
	}
	if a.modeChangeSignal != nil {
		a.modeChangeSignal.Publish(mode)
	}
	if a.screenChangeSignal != nil {
		a.screenChangeSignal.Publish(screen)
	}
	appScreenScreenResized(screen, a.Size())
	appScreenPostMessage(screen, NewScreenResume())
	a.SlogLogger().Info(fmt.Sprintf("%s is the current mode", txpycompat.StrRepr(mode)))
	a.SlogLogger().Info(fmt.Sprintf("%v is active", screen))
	return awaitMount, nil
}

// AddMode adds a mode and its base screen (Python's add_mode).
func (a *App) AddMode(mode string, baseScreen any) error {
	if mode == appDefaultModeName {
		return NewInvalidModeError("Cannot use '_default' as a custom mode.")
	}
	a.mu.Lock()
	_, exists := a.modes[mode]
	a.mu.Unlock()
	if exists {
		return NewInvalidModeError(fmt.Sprintf("Duplicated mode name %s.", txpycompat.StrRepr(mode)))
	}
	if appIsScreenValue(baseScreen) {
		return txtexterrors.NewDOMTypeError(fmt.Sprintf(
			"add_mode() must be called with a Screen type, not an instance (got instance of %s)",
			domClassName(reflect.TypeOf(baseScreen)),
		))
	}
	a.mu.Lock()
	a.modes[mode] = baseScreen
	a.mu.Unlock()
	return nil
}

// RemoveMode removes a mode and its screens (Python's remove_mode).
func (a *App) RemoveMode(mode string) (*AwaitComplete, error) {
	if mode == a.CurrentMode() {
		return nil, NewActiveModeError(fmt.Sprintf("Can't remove active mode %s", txpycompat.StrRepr(mode)))
	}
	a.mu.Lock()
	_, known := a.modes[mode]
	if known {
		delete(a.modes, mode)
	}
	stack, hasStack := a.screenStacks[mode]
	if hasStack {
		delete(a.screenStacks, mode)
	}
	a.mu.Unlock()
	if !known {
		return nil, NewUnknownModeError(fmt.Sprintf("Unknown mode %s", txpycompat.StrRepr(mode)))
	}
	if !hasStack {
		return NothingAwaitComplete(), nil
	}
	screens := append([]any(nil), stack...)
	removeScreens := func() error {
		for index := len(screens) - 1; index >= 0; index-- {
			if err := a.replaceScreen(screens[index]); err != nil {
				return err
			}
		}
		return nil
	}
	return NewAwaitComplete(removeScreens).CallNext(&a.MessagePump), nil
}

// replaceScreen handles a replaced screen (Python's _replace_screen).
func (a *App) replaceScreen(screen any) error {
	if screen == nil {
		return nil
	}
	if current := a.Screen(); current != nil && current != screen {
		appScreenRefresh(current, true, false)
	}
	appScreenPostMessage(screen, NewScreenSuspend())
	a.SlogLogger().Info(fmt.Sprintf("%v SUSPENDED", screen))
	if !a.IsScreenInstalled(screen) && !a.screenInAnyStack(screen) {
		a.CaptureMouse(nil)
		if err := a.removeScreen(screen); err != nil {
			return err
		}
		a.SlogLogger().Info(fmt.Sprintf("%v REMOVED", screen))
	}
	return nil
}

func (a *App) screenInAnyStack(screen any) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, stack := range a.screenStacks {
		for _, candidate := range stack {
			if appScreenIdentity(candidate, screen) {
				return true
			}
		}
	}
	return false
}

// removeScreen removes a screen from the DOM.
func (a *App) removeScreen(screen any) error {
	if a == nil || screen == nil {
		return nil
	}
	await := a.Prune([]any{screen}, a)
	if await != nil {
		return await.Await()
	}
	return nil
}

// pushScreenInternal implements push_screen and returns the await mount plus
// a future channel that receives the dismiss result.
func (a *App) pushScreenInternal(screen any, callback func(any), mode string, waitForDismiss bool) (*AwaitMount, chan any, error) {
	a.beginDeferredStarts()
	defer a.endDeferredStarts()
	if !appIsScreenValue(screen) {
		if _, ok := screen.(string); !ok {
			return nil, nil, txtexterrors.NewDOMTypeError(fmt.Sprintf("push_screen requires a Screen instance or str; not %v", screen))
		}
	}
	if mode == "" {
		mode = a.CurrentMode()
	}
	a.mu.Lock()
	stack, exists := a.screenStacks[mode]
	a.mu.Unlock()
	if !exists {
		return nil, nil, NewUnknownModeError(fmt.Sprintf("No such mode %s", txpycompat.StrRepr(mode)))
	}
	if len(stack) > 0 && appScreenIsActive(stack[len(stack)-1]) {
		a.CaptureMouse(nil)
		modeScreen := stack[len(stack)-1]
		appScreenPostMessage(modeScreen, NewScreenSuspend())
		appScreenRefresh(modeScreen, true, false)
	}
	nextScreen, awaitMount, err := a.getScreenInternal(screen)
	if err != nil {
		return nil, nil, err
	}
	requester := any(&a.MessagePump)
	if pump := currentActiveMessagePump(); pump != nil {
		requester = pump
	}
	future := make(chan any, 1)
	appScreenPushResultCallback(nextScreen, requester, callback, future)
	if err := a.loadScreenCSS(nextScreen); err != nil {
		return nil, nil, err
	}
	appScreenUpdateAutoFocus(nextScreen)
	a.mu.Lock()
	stack = a.screenStacks[mode]
	stack = append(stack, nextScreen)
	a.screenStacks[mode] = stack
	a.mu.Unlock()
	if appScreenIsActive(nextScreen) {
		appScreenPostMessage(nextScreen, NewScreenResume())
	}
	if a.screenChangeSignal != nil {
		a.screenChangeSignal.Publish(nextScreen)
	}
	_ = waitForDismiss
	return awaitMount, future, nil
}

// PushScreen pushes a new screen on the screen stack (Python's push_screen).
func (a *App) PushScreen(screen any, callback func(any), waitForDismiss bool, mode ...string) (*AwaitMount, error) {
	modeName := ""
	if len(mode) > 0 {
		modeName = mode[0]
	}
	awaitMount, _, err := a.pushScreenInternal(screen, callback, modeName, waitForDismiss)
	return awaitMount, err
}

// PushScreenFuture pushes a screen and returns a channel which receives the
// screen's dismiss result (the Go equivalent of awaiting Python's
// push_screen with wait_for_dismiss=True).
func (a *App) PushScreenFuture(screen any, mode ...string) (<-chan any, error) {
	modeName := ""
	if len(mode) > 0 {
		modeName = mode[0]
	}
	_, future, err := a.pushScreenInternal(screen, nil, modeName, true)
	if err != nil {
		return nil, err
	}
	return future, nil
}

// PushScreenWait pushes a screen and waits for its result (Python's
// push_screen_wait). It blocks until the screen is dismissed; call it from a
// worker goroutine.
func (a *App) PushScreenWait(screen any, mode ...string) (any, error) {
	modeName := ""
	if len(mode) > 0 {
		modeName = mode[0]
	}
	_, future, err := a.pushScreenInternal(screen, nil, modeName, true)
	if err != nil {
		return nil, err
	}
	result, ok := <-future
	if !ok {
		return nil, nil //nolint:nilnil // mirrors Python returning None when the screen dismisses without a result
	}
	if errResult, ok := result.(error); ok && errResult != nil {
		return nil, errResult
	}
	return result, nil
}

// SwitchScreen replaces the top of the screen stack with a new screen
// (Python's switch_screen).
func (a *App) SwitchScreen(screen any) (*AwaitComplete, error) {
	a.beginDeferredStarts()
	defer a.endDeferredStarts()
	if !appIsScreenValue(screen) {
		if _, ok := screen.(string); !ok {
			return nil, txtexterrors.NewDOMTypeError(fmt.Sprintf("switch_screen requires a Screen instance or str; not %v", screen))
		}
	}
	nextScreen, awaitMount, err := a.getScreenInternal(screen)
	if err != nil {
		return nil, err
	}
	current := a.Screen()
	if appScreenIdentity(screen, current) || appScreenIdentity(nextScreen, current) {
		a.SlogLogger().Info(fmt.Sprintf("Screen %v is already current.", screen))
		return NothingAwaitComplete(), nil
	}
	a.CaptureMouse(nil)
	stack := append([]any(nil), a.screenStackRef()...)
	if len(stack) == 0 {
		return nil, NewScreenStackError("No screens on stack")
	}
	topScreen := stack[len(stack)-1]
	stack = stack[:len(stack)-1]
	a.setScreenStack(stack)
	appScreenPopResultCallback(topScreen)
	if err := a.loadScreenCSS(nextScreen); err != nil {
		return nil, err
	}
	stack = append(a.screenStackRef(), nextScreen)
	a.setScreenStack(stack)
	if newCurrent := a.Screen(); newCurrent != nil {
		appScreenPostMessage(newCurrent, NewScreenResume())
		appScreenPushResultCallback(newCurrent, newCurrent, nil, nil)
		if a.screenChangeSignal != nil {
			a.screenChangeSignal.Publish(newCurrent)
		}
		a.SlogLogger().Info(fmt.Sprintf("%v is current (SWITCHED)", newCurrent))
	}
	doSwitch := func() error {
		_ = awaitMount.Await()
		return a.replaceScreen(topScreen)
	}
	return NewAwaitComplete(doSwitch).CallNext(&a.MessagePump), nil
}

// InstallScreen installs a screen (Python's install_screen).
func (a *App) InstallScreen(screen any, name string) error {
	a.mu.Lock()
	_, exists := a.installedScreens[name]
	a.mu.Unlock()
	if exists {
		return NewScreenError(fmt.Sprintf("Can't install screen; %s is already installed", txpycompat.StrRepr(name)))
	}
	a.mu.Lock()
	for _, installed := range a.installedScreens {
		if appScreenIdentity(installed, screen) {
			a.mu.Unlock()
			return NewScreenError(fmt.Sprintf("Can't install screen; %v has already been installed", screen))
		}
	}
	a.installedScreens[name] = screen
	a.mu.Unlock()
	a.SlogLogger().Info(fmt.Sprintf("%v INSTALLED name=%s", screen, txpycompat.StrRepr(name)))
	return nil
}

// UninstallScreen uninstalls a screen (Python's uninstall_screen).
func (a *App) UninstallScreen(screen any) (string, error) {
	if a == nil {
		return "", nil
	}
	if name, ok := screen.(string); ok {
		a.mu.Lock()
		installed, exists := a.installedScreens[name]
		a.mu.Unlock()
		if !exists {
			return "", nil
		}
		if a.screenInAnyStack(installed) {
			return "", NewScreenStackError("Can't uninstall screen in screen stack")
		}
		a.mu.Lock()
		delete(a.installedScreens, name)
		a.mu.Unlock()
		a.SlogLogger().Info(fmt.Sprintf("%v UNINSTALLED name=%s", installed, txpycompat.StrRepr(name)))
		return name, nil
	}
	if a.screenInAnyStack(screen) {
		return "", NewScreenStackError("Can't uninstall screen in screen stack")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for name, installed := range a.installedScreens {
		if appScreenIdentity(installed, screen) {
			delete(a.installedScreens, name)
			a.SlogLogger().Info(fmt.Sprintf("%v UNINSTALLED name=%s", screen, txpycompat.StrRepr(name)))
			return name, nil
		}
	}
	return "", nil
}

// popScreenInternal removes the top screen and returns an AwaitComplete for
// replacement.
func (a *App) popScreenInternal() (*AwaitComplete, error) {
	stack := append([]any(nil), a.screenStackRef()...)
	if len(stack) <= 1 {
		return nil, NewScreenStackError("Can't pop screen; there must be at least one screen on the stack")
	}
	previousScreen := stack[len(stack)-1]
	stack = stack[:len(stack)-1]
	a.setScreenStack(stack)
	appScreenPopResultCallback(previousScreen)
	current := a.Screen()
	refreshStyles := appScreenBackgroundAlpha(previousScreen) < 0
	appScreenPostMessage(current, NewScreenResume(refreshStyles))
	if a.screenChangeSignal != nil {
		a.screenChangeSignal.Publish(current)
	}
	a.SlogLogger().Info(fmt.Sprintf("%v is active", current))
	doPop := func() error {
		return a.replaceScreen(previousScreen)
	}
	return NewAwaitComplete(doPop).CallNext(&a.MessagePump), nil
}

// PopScreen pops the current screen from the stack (Python's pop_screen).
func (a *App) PopScreen() (*AwaitComplete, error) {
	return a.popScreenInternal()
}

// PopToScreen pops screens until the given screen is active (Python's
// _pop_to_screen).
func (a *App) PopToScreen(screen any) error {
	stack := a.ScreenStack()
	screensToPop := make([]any, 0)
	found := false
	for index := len(stack) - 1; index >= 0; index-- {
		if appScreenIdentity(stack[index], screen) {
			found = true
			break
		}
		screensToPop = append(screensToPop, stack[index])
	}
	if !found {
		return NewScreenError(fmt.Sprintf("Screen %v not in screen stack", screen))
	}
	if len(screensToPop) == 0 {
		return nil
	}
	a.CallLater(func() {
		a.BeginBatch()
		defer a.EndBatch()
		for _, candidate := range screensToPop {
			if base := appScreenBase(candidate); base != nil {
				await := base.Dismiss()
				if await != nil {
					_ = await.Await()
				}
				if appScreenIdentity(a.Screen(), candidate) {
					if awaitPop, err := a.popScreenInternal(); err == nil && awaitPop != nil {
						_ = awaitPop.Await()
					}
				}
				continue
			}
			if appScreenIdentity(a.Screen(), candidate) {
				if awaitPop, err := a.popScreenInternal(); err == nil && awaitPop != nil {
					_ = awaitPop.Await()
				}
			}
		}
	})
	return nil
}

// GetDefaultScreen returns the default screen (Python's get_default_screen).
func (a *App) GetDefaultScreen() any {
	if provider, ok := appOwnerProvider[interface{ DOMDefaultScreen() any }](a.outerSelf()); ok {
		if screen := provider.DOMDefaultScreen(); screen != nil {
			return screen
		}
	}
	if provider, ok := appOwnerProvider[interface{ GetDefaultScreen() any }](a.outerSelf()); ok {
		if screen := provider.GetDefaultScreen(); screen != nil {
			return screen
		}
	}
	return NewScreen(WithID(appDefaultModeName))
}

// ---------------------------------------------------------------------------
// Class metadata (CSS, bindings, pseudo classes)
// ---------------------------------------------------------------------------

// AppDefaultCSS is the default CSS of App (Python's App.DEFAULT_CSS).
const AppDefaultCSS = `
    App {
        background: $background;
        color: $foreground;

        &:ansi {
            background: ansi_default;
            color: ansi_default;

            .-ansi-scrollbar {
                scrollbar-background: ansi_default;
                scrollbar-background-hover: ansi_default;
                scrollbar-background-active: ansi_default;
                scrollbar-color: ansi_blue;
                scrollbar-color-active: ansi_bright_blue;
                scrollbar-color-hover: ansi_bright_blue;
                scrollbar-corner-color: ansi_default;
            }

            .bindings-table--key {
                color: ansi_magenta;
            }
            .bindings-table--description {
                color: ansi_default;
            }

            .bindings-table--header {
                color: ansi_default;
            }

            .bindings-table--divider {
                color: transparent;
                text-style: dim;
            }
        }

        /* When a widget is maximized */
        Screen.-maximized-view {
            layout: vertical !important;
            hatch: right $panel;
            overflow-y: auto !important;
            align: center middle;
            .-maximized {
                dock: initial !important;
            }
        }
        /* Fade the header title when app is blurred */
        &:blur HeaderTitle {
            text-opacity: 50%;
        }
    }
    *:disabled:can-focus {
        opacity: 0.7;
    }
    `

// AppDefaultBindings returns the default App bindings (Python's App.BINDINGS).
func AppDefaultBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding(
			"ctrl+q",
			"quit",
			txbinding.WithBindingDescription("Quit"),
			txbinding.WithBindingTooltip("Quit the app and return to the command prompt."),
			txbinding.WithBindingShow(false),
			txbinding.WithBindingPriority(true),
		),
		txbinding.NewBinding("ctrl+c", "help_quit", txbinding.WithBindingShow(false), txbinding.WithBindingSystem(true)),
	}
}

// DOMDefaultCSS returns the default CSS for App (Python's App.DEFAULT_CSS).
func (a *App) DOMDefaultCSS() string {
	if a != nil && a.config.defaultCSS != nil {
		return *a.config.defaultCSS
	}
	return AppDefaultCSS
}

// GetDefaultCSS returns the default CSS rules for the app (Python's
// DOMNode._get_default_css). Unlike the generic DOMNode implementation, it
// attributes a DEFAULT_CSS declared on the user's app type (field or method)
// to that type rather than to the embedded App type. The configured CSS gets
// a tie-breaker of 1 to compensate for the parser assigning zero specificity
// to scope selectors (Python gives the scope type selector specificity 1).
func (a *App) GetDefaultCSS() []DefaultCSSRule {
	if a == nil {
		return nil
	}
	rules := a.DOMNode.GetDefaultCSS()
	if a.config.defaultCSS == nil {
		return rules
	}
	css := *a.config.defaultCSS
	userTypeName := "App"
	if owner := a.outerSelf(); owner != nil {
		if typ := domDerefType(reflect.TypeOf(owner)); typ != nil && typ != appStructType {
			if name := domClassName(typ); name != "" {
				userTypeName = name
			}
		}
	}
	hasCSS := func(list []DefaultCSSRule, source string) bool {
		for _, rule := range list {
			if rule.CSS == source {
				return true
			}
		}
		return false
	}
	result := make([]DefaultCSSRule, 0, len(rules)+2)
	userRuleIndex := -1
	for _, rule := range rules {
		if rule.Location.Variable == "App.DEFAULT_CSS" {
			// The embedded App type resolves DOMDefaultCSS() to the configured
			// CSS; replace it with the inherited App default and the user rule.
			continue
		}
		if rule.CSS == css && userRuleIndex < 0 {
			userRuleIndex = len(result)
		}
		result = append(result, rule)
	}
	if !hasCSS(result, AppDefaultCSS) {
		result = append(result, DefaultCSSRule{
			Location:    txcsstypes.CSSLocation{Path: "", Variable: "App.DEFAULT_CSS"},
			CSS:         AppDefaultCSS,
			Specificity: -1,
			Scope:       "App",
		})
	}
	if css == "" {
		return result
	}
	if userRuleIndex >= 0 {
		result[userRuleIndex].Specificity = 1
		return result
	}
	if !hasCSS(result, css) {
		result = append(result, DefaultCSSRule{
			Location:    txcsstypes.CSSLocation{Path: "", Variable: userTypeName + ".DEFAULT_CSS"},
			CSS:         css,
			Specificity: 1,
			Scope:       userTypeName,
		})
	}
	return result
}

// DOMBindings returns the bindings for App (Python's App.BINDINGS).
func (a *App) DOMBindings() []txbinding.BindingType {
	if a != nil && a.config.hasBindings {
		return append([]txbinding.BindingType(nil), a.config.bindings...)
	}
	return AppDefaultBindings()
}

// DOMPseudoClasses returns the pseudo class checks for App (Python's
// App._PSEUDO_CLASSES).
func (a *App) DOMPseudoClasses() map[string]func(*DOMNode) bool {
	return map[string]func(*DOMNode) bool{
		"focus":         func(*DOMNode) bool { return a.AppFocus() },
		"blur":          func(*DOMNode) bool { return !a.AppFocus() },
		"dark":          func(*DOMNode) bool { return a.CurrentTheme() != nil && a.CurrentTheme().Dark },
		"light":         func(*DOMNode) bool { return a.CurrentTheme() != nil && !a.CurrentTheme().Dark },
		appPseudoInline: func(*DOMNode) bool { return a.IsInline() },
		"ansi":          func(*DOMNode) bool { return a.NativeANSIColor() },
		"nocolor":       func(*DOMNode) bool { return a.NoColor() },
	}
}

// addCommandPaletteBinding adds the default command palette binding when the
// palette is enabled and no binding exists yet (Python's App.__init__).
func (a *App) addCommandPaletteBinding() {
	if !a.useCommandPalette {
		return
	}
	bindings := a.Bindings()
	if bindings != nil {
		for _, key := range bindings.Keys() {
			for _, binding := range bindings.KeyToBindings[key] {
				if binding.Action == "command_palette" || binding.Action == "app.command_palette" {
					return
				}
			}
		}
	}
	key := "ctrl+p"
	if a.config.commandPaletteBind != nil && *a.config.commandPaletteBind != "" {
		key = *a.config.commandPaletteBind
	}
	options := []txbinding.BindingOption{
		txbinding.WithBindingDescription("palette"),
		txbinding.WithBindingShow(false),
		txbinding.WithBindingPriority(true),
		txbinding.WithBindingTooltip("Open the command palette"),
	}
	if a.config.commandPaletteDisp != nil && *a.config.commandPaletteDisp != "" {
		options = append(options, txbinding.WithBindingKeyDisplay(*a.config.commandPaletteDisp))
	}
	if bindings == nil {
		bindings = txbinding.NewBindingsMapFromBindings()
	}
	bindings.Bind(key, "command_palette", options...)
}

// getDriverClass returns the default driver factory for this platform
// (Python's get_driver_class).
func (a *App) getDriverClass() DriverFactory {
	if platformDriverFactory != nil {
		return platformDriverFactory
	}
	// Fallback for platforms without a native full-screen driver (for
	// example macOS): the platform-neutral inline driver.
	return func(app *App, options ...DriverOption) DriverInterface {
		return NewLinuxInlineDriver(app, options...)
	}
}

// ---------------------------------------------------------------------------
// Animation
// ---------------------------------------------------------------------------

// BindStyleAnimator returns an animator bound to target (used by
// RenderStyles.Animate).
func (a *App) BindStyleAnimator(target *txcss.RenderStyles) txcss.BoundAnimator {
	if a == nil || a.animator == nil {
		return nil
	}
	return a.animator.BindStyleAnimator(target)
}

// StylesheetAnimator returns the stylesheet animator for this app.
func (a *App) StylesheetAnimator() StylesheetAnimator {
	if a == nil || a.animator == nil {
		return nil
	}
	return a.animator.StylesheetAnimator()
}

// AnimationLevel returns the animation level of the app (Python's
// animation_level).
func (a *App) AnimationLevel() txcontracts.AnimationLevel {
	if a == nil {
		return txcontracts.AnimationLevelFull
	}
	return a.animationLevel
}

// Animate animates an attribute of the app (Python's App.animate). Options
// correspond to final_value, duration, speed, delay, easing, on_complete and
// level.
func (a *App) Animate(attribute string, value any, options ...txcss.AnimateOption) error {
	if a == nil || a.animate == nil {
		return NewAnimationError("app has no animator")
	}
	return a.animate.Call(attribute, value, options...)
}

// StopAnimation stops an animation on an attribute (Python's
// App.stop_animation).
func (a *App) StopAnimation(attribute string, complete ...bool) error {
	if a == nil || a.animator == nil {
		return nil
	}
	completeValue := true
	if len(complete) > 0 {
		completeValue = complete[0]
	}
	return a.animator.StopAnimation(a, attribute, completeValue)
}

// RealtimeAnimationBegin marks the beginning of a realtime animation (such as
// scrolling). Python's _realtime_animation_begin.
func (a *App) RealtimeAnimationBegin() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.realtimeAnimationCount++
	a.mu.Unlock()
}

// RealtimeAnimationComplete marks the end of a realtime animation.
func (a *App) RealtimeAnimationComplete() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.realtimeAnimationCount > 0 {
		a.realtimeAnimationCount--
	}
	a.mu.Unlock()
}

// ---------------------------------------------------------------------------
// Batches, refresh, CSS
// ---------------------------------------------------------------------------

// BeginBatch begins a batch update (Python's _begin_batch).
func (a *App) BeginBatch() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.batchCount++
	a.mu.Unlock()
}

// EndBatch ends a batch update (Python's _end_batch).
func (a *App) EndBatch() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.batchCount--
	count := a.batchCount
	a.mu.Unlock()
	if count < 0 {
		panic("This won't happen if you use `batch_update`")
	}
	if count == 0 {
		a.CheckIdle()
	}
}

// Batch runs fn inside a batch update (the Go equivalent of Python's
// batch_update context manager).
func (a *App) Batch(fn func()) {
	a.BeginBatch()
	defer a.EndBatch()
	if fn != nil {
		fn()
	}
}

// DelayUpdate delays updates for a short period (Python's delay_update).
func (a *App) DelayUpdate(delay ...float64) {
	seconds := 0.05
	if len(delay) > 0 {
		seconds = delay[0]
	}
	a.BeginBatch()
	endBatch := func() {
		a.EndBatch()
		a.mu.Lock()
		count := a.batchCount
		a.mu.Unlock()
		if count == 0 {
			if screen := a.Screen(); screen != nil {
				appScreenRefresh(screen, true, false)
			}
		}
	}
	a.SetTimer(seconds, endBatch, WithTimerName("delay_update"))
}

// Refresh refreshes the entire screen (Python's App.refresh). The options
// correspond to repaint, layout and recompose.
func (a *App) Refresh(options ...DOMRefreshOption) *App {
	if a == nil {
		return a
	}
	config := DefaultDOMRefreshOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.Recompose {
		a.mu.Lock()
		a.recomposeRequired = true
		a.mu.Unlock()
		a.CallNext(a.CheckRecompose)
		return a
	}
	if screen := a.Screen(); screen != nil {
		appScreenRefresh(screen, config.Repaint, config.Layout)
	}
	a.CheckIdle()
	return a
}

// appScreenRefreshLayout calls Screen.RefreshLayout (or a compatible method).
func appScreenRefreshLayout(screen any, size txgeom.Size) {
	if screen == nil {
		return
	}
	if provider, ok := screen.(interface{ RefreshLayout(txgeom.Size) }); ok {
		provider.RefreshLayout(size)
		return
	}
	if base := appScreenBase(screen); base != nil {
		base.RefreshLayout(size)
		return
	}
	if s := screenOf(screen); s != nil {
		s.RefreshLayout(size)
	}
}

// RefreshCSS refreshes CSS from the stylesheet (Python's refresh_css).
func (a *App) RefreshCSS(animate ...bool) {
	if a == nil {
		return
	}
	if screen := a.Screen(); screen != nil {
		appRunOnScreenPump(screen, func() { a.refreshCSSNow(animate...) })
		return
	}
	a.refreshCSSNow(animate...)
}

func (a *App) refreshCSSNow(animate ...bool) {
	animateValue := true
	if len(animate) > 0 {
		animateValue = animate[0]
	}
	stylesheet := a.Stylesheet()
	if stylesheet == nil {
		return
	}
	stylesheet.SetVariables(a.GetCSSVariables())
	if err := stylesheet.Reparse(); err != nil {
		a.SlogLogger().Error(err.Error())
	}
	if err := stylesheet.Update(a, animateValue); err != nil {
		a.SlogLogger().Error(err.Error())
	}
	current := a.Screen()
	if current != nil && appScreenIsMounted(current) {
		appScreenRefreshLayout(current, a.Size())
		a.mu.Lock()
		count := a.cssUpdateCount
		a.mu.Unlock()
		appScreenSetCssUpdateCount(current, count)
	}
	for _, screen := range a.ScreenStack() {
		if screen == current || screen == nil {
			continue
		}
		_ = stylesheet.Update(screen, animateValue)
		a.mu.Lock()
		count := a.cssUpdateCount
		a.mu.Unlock()
		appScreenSetCssUpdateCount(screen, count)
	}
}

// watchAppFocus responds to changes in app focus (Python's _watch_app_focus).
func (a *App) watchAppFocus(focus bool) {
	screen := a.Screen()
	if screen == nil {
		return
	}
	appRunOnScreenPump(screen, func() {
		appScreenUpdateNodeStyles(screen, true)
		if focus {
			lastFocused := a.lastFocusedOnAppBlur
			if lastFocused != nil {
				widgetScreen := appScreenOfWidget(lastFocused)
				if appScreenIdentity(widgetScreen, screen) && appScreenFocused(screen) == nil {
					appScreenSetFocus(screen, lastFocused, false, true)
				}
			}
			a.lastFocusedOnAppBlur = nil
		} else {
			a.lastFocusedOnAppBlur = appScreenFocused(screen)
			appScreenSetFocus(screen, nil, true, false)
		}
	})
}

func appScreenOfWidget(widget any) any {
	if widget == nil {
		return nil
	}
	if dn := domNodeOf(widget); dn != nil {
		return dn.Screen()
	}
	return nil
}

// ---------------------------------------------------------------------------
// Input handling & lifecycle handlers
// ---------------------------------------------------------------------------

// Bell plays the terminal bell (Python's App.bell).
func (a *App) Bell() {
	if a == nil || a.IsHeadless() || a.driver == nil {
		return
	}
	a.driver.Write("\a")
}

// SimulateKey simulates a key press (Python's simulate_key).
func (a *App) SimulateKey(key string) {
	a.PostMessage(NewKey(key, nil))
}

// OnExitApp handles ExitApp by stopping the message loop (Python's
// _on_exit_app).
func (a *App) OnExitApp(_ *ExitApp) {
	a.BeginBatch()
	a.queue.putSentinel()
}

// OnUpdate stops Update messages (Python's _on_update).
func (a *App) OnUpdate(message *Update) {
	message.Stop()
}

// OnLayoutMessage stops Layout messages (Python's _on_layout).
func (a *App) OnLayoutMessage(message *LayoutMessage) {
	message.Stop()
}

// OnIdle checks for a pending resize (Python's _on_idle).
func (a *App) OnIdle(_ *Idle) {
	a.mu.Lock()
	hasResize := a.resizeEvent != nil
	hasTimer := a.resizeTimer != nil
	a.mu.Unlock()
	if hasResize && !hasTimer {
		a.CheckResize()
	}
}

// OnResize handles Resize events (Python's _on_resize).
func (a *App) OnResize(event *Resize) {
	if event == nil {
		return
	}
	event.Stop()
	a.mu.Lock()
	a.resizeEvent = event
	if a.sizeValue == nil {
		size := event.Size
		a.sizeValue = &size
		a.mu.Unlock()
		a.CheckResize()
		return
	}
	if *a.sizeValue == event.Size {
		a.mu.Unlock()
		return
	}
	size := event.Size
	a.sizeValue = &size
	needTimer := a.resizeTimer == nil
	a.mu.Unlock()
	if needTimer {
		timer := a.SetTimer(1.0/120.0, a.CheckResize, WithTimerName("resize"))
		a.mu.Lock()
		a.resizeTimer = timer
		a.mu.Unlock()
	}
}

// CheckResize sends the pending resize event to the screens (Python's
// _check_resize).
func (a *App) CheckResize() {
	a.mu.Lock()
	event := a.resizeEvent
	timer := a.resizeTimer
	a.resizeTimer = nil
	a.mu.Unlock()
	if timer != nil {
		timer.Stop()
	}
	if event == nil {
		return
	}
	screen := a.Screen()
	if screen == nil {
		return
	}
	a.mu.Lock()
	a.resizeEvent = nil
	a.mu.Unlock()
	appScreenPostMessage(screen, event)
	for _, background := range a.BackgroundScreens() {
		appScreenPostMessage(background, event)
	}
}

// OnAppFocus handles AppFocus events (Python's _on_app_focus).
func (a *App) OnAppFocus(_ *AppFocus) {
	_ = a.SetAppFocus(true)
	if s := screenOf(a.Screen()); s != nil {
		s.RefreshBindings()
	}
}

// OnAppBlur handles AppBlur events (Python's _on_app_blur).
func (a *App) OnAppBlur(_ *AppBlur) {
	_ = a.SetAppFocus(false)
	if s := screenOf(a.Screen()); s != nil {
		s.RefreshBindings()
	}
}

// OnKey handles Key events (Python's _on_key).
func (a *App) OnKey(event *Key) {
	if event == nil {
		return
	}
	if handled, _ := a.CheckBindings(event.Key, false); handled {
		return
	}
	target := a.outerSelf()
	if target == nil {
		target = a
	}
	if err := appDispatchKey(target, event); err != nil {
		a.HandleException(err)
	}
}

// appDispatchKey dispatches a key event to Key<Name> handlers on node.
func appDispatchKey(node any, event *Key) error {
	if node == nil || event == nil {
		return nil
	}
	if dispatchNode, ok := node.(txbinding.KeyDispatchNode); ok {
		_, err := txbinding.DispatchKey(dispatchNode, event)
		return err
	}
	value := reflect.ValueOf(node)
	seenNames := map[string]bool{}
	for _, alias := range event.NameAliases() {
		identifier := keyToIdentifier(alias)
		for _, name := range []string{
			"Key" + appPascalCase(identifier),
			"Key" + appPascalCase(alias),
		} {
			if seenNames[name] {
				continue
			}
			seenNames[name] = true
			method := value.MethodByName(name)
			if !method.IsValid() || method.Kind() != reflect.Func {
				continue
			}
			var args []reflect.Value
			if method.Type().NumIn() == 1 {
				args = []reflect.Value{reflect.ValueOf(event)}
			}
			results, err := appReflectCall(method, args)
			if err != nil {
				return err
			}
			if err := firstErrorResult(results); err != nil {
				return err
			}
			handled := true
			if len(results) > 0 && results[0].Kind() == reflect.Bool {
				handled = results[0].Bool()
			}
			if handled {
				return nil
			}
		}
	}
	return nil
}

// appReflectCall calls fn, converting panics to errors.
func appReflectCall(fn reflect.Value, args []reflect.Value) (results []reflect.Value, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
		}
	}()
	if fn.Type().IsVariadic() {
		return fn.CallSlice(args), nil
	}
	return fn.Call(args), nil
}

// OnTerminalSupportsSynchronizedOutput handles the terminal support message.
func (a *App) OnTerminalSupportsSynchronizedOutput(_ *TerminalSupportsSynchronizedOutput) {
	a.SlogLogger().Info("SynchronizedOutput mode is supported")
	if a.driver != nil && !a.driver.IsInline() {
		a.syncAvailable.Store(true)
	}
}

// OnInBandWindowResize handles InBandWindowResize messages (Python's
// _on_in_band_window_resize).
func (a *App) OnInBandWindowResize(message *InBandWindowResize) {
	if message == nil {
		return
	}
	a.supportsSmoothScrolling = message.Enabled
	a.SlogLogger().Debug(fmt.Sprint(message))
}

// OnSignalResume publishes the resume signal (Python's _resume_signal).
func (a *App) OnSignalResume(_ *DriverSignalResume) {
	a.ResumeSignal()
}

// SuspendSignal publishes the suspend signal (Python's _suspend_signal).
func (a *App) SuspendSignal() {
	if a.appSuspendSignal != nil {
		a.appSuspendSignal.Publish(a)
	}
}

// ResumeSignal publishes the resume signal (Python's _resume_signal).
func (a *App) ResumeSignal() {
	if a.appResumeSignal != nil {
		a.appResumeSignal.Publish(a)
	}
}

// OnDeliveryComplete handles DeliveryComplete events.
func (a *App) OnDeliveryComplete(event *DeliveryComplete) {
	if event == nil || event.Name == nil || *event.Name != "screenshot" {
		return
	}
	if event.Path == nil {
		a.notifyInternal("Saved screenshot", "Screenshot", "information", nil, true)
	} else {
		a.notifyInternal(fmt.Sprintf("Saved screenshot to [$text-success]%s", txpycompat.StrRepr(*event.Path)), "Screenshot", "information", nil, true)
	}
}

// OnDeliveryFailed handles DeliveryFailed events.
func (a *App) OnDeliveryFailed(event *DeliveryFailed) {
	if event == nil || event.Name == nil || *event.Name != "screenshot" {
		return
	}
	a.notifyInternal("Failed to save screenshot", "Screenshot", "error", nil, true)
}

// GetWidgetAt returns the widget at the given screen coordinates (Python's
// get_widget_at).
func (a *App) GetWidgetAt(x, y int) (any, txgeom.Region, error) {
	screen := a.Screen()
	if screen == nil {
		return nil, txgeom.Region{}, txtexterrors.NewNoScreen("No screens on stack")
	}
	return appScreenGetWidgetAt(screen, x, y)
}

// beginUpdate begins a synchronized terminal update (Python's _begin_update).
func (a *App) beginUpdate() {
	if a == nil {
		return
	}
	if a.syncAvailable.Load() {
		if driver := a.currentDriver(); driver != nil {
			driver.Write(txansi.SyncStart)
		}
	}
}

// endUpdate ends a synchronized terminal update (Python's _end_update).
func (a *App) endUpdate() {
	if a == nil {
		return
	}
	if a.syncAvailable.Load() {
		if driver := a.currentDriver(); driver != nil {
			driver.Write(txansi.SyncEnd)
		}
	}
}

// currentDriver returns the app's driver.
func (a *App) currentDriver() DriverInterface {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.driver
}

// Display writes a compositor update (or a renderable) to the application
// driver (Python's App._display).
func (a *App) Display(screen any, update any) {
	defer a.PostDisplayHook()
	if a == nil || update == nil {
		return
	}
	a.mu.Lock()
	batchCount := a.batchCount
	a.mu.Unlock()
	if batchCount > 0 {
		return
	}
	driver := a.currentDriver()
	if driver == nil || driver.IsHeadless() || !a.IsRunning() || a.IsClosed() {
		return
	}
	console := a.console
	if console == nil {
		return
	}

	var terminalSequence string
	displayFailed := false
	render := func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				displayFailed = true
				a.HandleException(txtexterrors.TextualPanicError(recovered))
			}
		}()
		if compositorUpdate, ok := update.(CompositorUpdate); ok {
			a.mu.Lock()
			cursorPosition := a.cursorPosition
			previousCursorPosition := a.previousCursorPosition
			a.mu.Unlock()
			if base := appScreenBase(screen); base != nil {
				cursorPosition = base.outerSize().ClampOffset(cursorPosition)
			}
			if driver.IsInline() {
				terminalSequence = richcore.ControlMove(-previousCursorPosition.X, -previousCursorPosition.Y).String()
				terminalSequence += compositorUpdate.RenderSegments(console)
				terminalSequence += richcore.ControlMove(cursorPosition.X, cursorPosition.Y).String()
			} else {
				terminalSequence = compositorUpdate.RenderSegments(console)
				terminalSequence += richcore.ControlMoveTo(cursorPosition.X, cursorPosition.Y).String()
			}
			a.mu.Lock()
			a.previousCursorPosition = cursorPosition
			a.mu.Unlock()
		} else {
			segments := console.Render(update, nil)
			terminalSequence = console.RenderBuffer(segments)
		}
	}

	a.beginUpdate()
	render()
	a.endUpdate()

	if !displayFailed {
		if Windows {
			// Combat a problem with Python on Windows (Textualize/textual#2548).
			const chunkSize = 8192
			for _, chunk := range appSplitChunks(terminalSequence, chunkSize) {
				driver.Write(chunk)
			}
		} else {
			driver.Write(terminalSequence)
		}
	}
	driver.Flush()
}

// appSplitChunks splits text into chunks of at most size bytes.
func appSplitChunks(text string, size int) []string {
	if size <= 0 || len(text) <= size {
		return []string{text}
	}
	chunks := make([]string, 0, (len(text)+size-1)/size)
	for len(text) > size {
		chunks = append(chunks, text[:size])
		text = text[size:]
	}
	if len(text) > 0 {
		chunks = append(chunks, text)
	}
	return chunks
}

// PostDisplayHook is called immediately after a display (Python's
// post_display_hook).
func (a *App) PostDisplayHook() {}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// HandleException handles an unhandled error.
// Errors that render themselves are displayed as-is; other errors, including
// recovered panics wrapped by TextualPanicError, are rendered as a Go
// traceback with their frames and source lines.
func (a *App) HandleException(err error) {
	if err == nil {
		return
	}
	code := 1
	a.mu.Lock()
	a.returnCode = &code
	a.mu.Unlock()
	a.exceptionOnce.Do(func() {
		a.mu.Lock()
		a.exception = err
		a.mu.Unlock()
		close(a.exceptionEvent)
	})
	if renderable := txtexterrors.AppErrorRenderable(err); renderable != nil {
		a.Panic(renderable)
		return
	}
	a.Panic(err)
}

// Panic exits the app and displays error renderables.
func (a *App) Panic(renderables ...any) {
	for _, renderable := range renderables {
		if renderable == nil {
			continue
		}
		a.exitRenderablesMu.Lock()
		a.exitRenderables = append(a.exitRenderables, renderable)
		a.exitRenderablesMu.Unlock()
	}
	a.CloseMessagesNoWait()
}

// FatalError exits the app after an unhandled error. When an error was
// recorded with HandleException it is rendered as a Go traceback; otherwise a
// generic error message is shown.
func (a *App) FatalError() {
	a.Bell()
	a.mu.Lock()
	err := a.exception
	a.mu.Unlock()
	if err != nil {
		if renderable := txtexterrors.AppErrorRenderable(err); renderable != nil {
			a.Panic(renderable)
			return
		}
	}
	a.Panic("An unrecoverable error occurred")
}

// PrintErrorRenderables prints and clears exit renderables.
func (a *App) PrintErrorRenderables() {
	a.exitRenderablesMu.Lock()
	renderables := append([]any(nil), a.exitRenderables...)
	a.exitRenderables = nil
	a.exitRenderablesMu.Unlock()
	if len(renderables) == 0 {
		return
	}
	errorCount := len(renderables)
	debug := a.Debug()
	if debug {
		for _, renderable := range renderables {
			if a.errorConsole != nil {
				a.errorConsole.Print(renderable)
			}
		}
		if errorCount > 1 && a.errorConsole != nil {
			a.errorConsole.Print(fmt.Sprintf("\n[b]NOTE:[/b] %d errors shown above.", errorCount))
		}
		return
	}
	if a.errorConsole != nil {
		a.errorConsole.Print(renderables[0])
		if errorCount > 1 {
			a.errorConsole.Print(fmt.Sprintf("\n[b]NOTE:[/b] 1 of %d errors shown. Run with [b]textual run --dev[/] to see all errors.", errorCount))
		}
	}
}

// ---------------------------------------------------------------------------
// DOM helpers and rendering
// ---------------------------------------------------------------------------

// GetDOMBase returns the default screen, so that queries made from the app
// target the active screen (Python's App._get_dom_base).
func (a *App) GetDOMBase() *DOMNode {
	if a == nil {
		return nil
	}
	if screen := a.DefaultScreen(); screen != nil {
		if dn := domNodeOf(screen); dn != nil {
			return dn
		}
	}
	return &a.DOMNode
}

// UpdateStyles immediately updates the styles of node and its descendants
// (Python's update_styles).
func (a *App) UpdateStyles(node any, animate ...bool) {
	if screen := a.Screen(); screen != nil {
		appRunOnScreenPump(screen, func() { a.updateStylesNow(node, animate...) })
		return
	}
	a.updateStylesNow(node, animate...)
}

func (a *App) updateStylesNow(node any, animate ...bool) {
	animateValue := true
	if len(animate) > 0 {
		animateValue = animate[0]
	}
	stylesheet := a.Stylesheet()
	if node == nil || node == a || appSameWidget(node, a) {
		for _, screen := range reverseAnySlice(a.ScreenStack()) {
			appScreenUpdateNodeStyles(screen, animateValue)
			modal := false
			if base := appScreenBase(screen); base != nil {
				modal = base.IsModal()
			} else if s := screenOf(screen); s != nil {
				modal = s.IsModal()
			}
			if !(modal && appScreenBackgroundAlpha(screen) < 1) {
				break
			}
		}
		return
	}
	if stylesheet == nil {
		return
	}
	descendants := []any{node}
	if dn := domNodeOf(node); dn != nil {
		descendants = dn.WalkChildren(true, false)
	}
	_ = stylesheet.UpdateNodes(descendants, animateValue)
}

func reverseAnySlice(values []any) []any {
	reversed := make([]any, len(values))
	for index := range values {
		reversed[len(values)-1-index] = values[index]
	}
	return reversed
}

// Render returns the background renderable for the app (Python's App.render).
func (a *App) Render() any {
	var background txcolor.Color
	if styles := a.Styles(); styles != nil {
		background = styles.Background()
	}
	blank, err := NewBlank(background)
	if err != nil {
		return nil
	}
	return blank
}

// ActiveBindings returns the currently active bindings (Python's
// active_bindings).
func (a *App) ActiveBindings() map[string]txbinding.ActiveBinding {
	screen := a.Screen()
	if screen == nil {
		return map[string]txbinding.ActiveBinding{}
	}
	if provider, ok := screen.(interface {
		ActiveBindings() map[string]txbinding.ActiveBinding
	}); ok {
		return provider.ActiveBindings()
	}
	if s := screenOf(screen); s != nil {
		return s.ActiveBindings()
	}
	return map[string]txbinding.ActiveBinding{}
}

// Focused returns the widget that is focused on the current screen (Python's
// focused property), or nil when nothing is focused or the focused widget is
// loading.
func (a *App) Focused() any {
	if a == nil {
		return nil
	}
	screen := a.Screen()
	if screen == nil {
		return nil
	}
	focused := appScreenFocused(screen)
	if focused == nil {
		return nil
	}
	if wd := appWidgetBase(focused); wd != nil && wd.Loading() {
		return nil
	}
	if w := widgetOf(focused); w != nil && w.Loading() {
		return nil
	}
	if provider, ok := focused.(interface{ Loading() bool }); ok && provider.Loading() {
		return nil
	}
	return focused
}

// ---------------------------------------------------------------------------
// Bindings and actions
// ---------------------------------------------------------------------------

// BindingChain returns the namespace binding chain for the current screen
// (Python's _binding_chain).
func (a *App) BindingChain() []ScreenBinding {
	if s := screenOf(a.Screen()); s != nil {
		return s.BindingChain()
	}
	return nil
}

// CheckBindings handles a key press via bindings (Python's _check_bindings).
func (a *App) CheckBindings(key string, priority bool) (bool, error) {
	screen := a.Screen()
	if screen == nil {
		return false, nil
	}
	var chain []ScreenBinding
	if s := screenOf(screen); s != nil {
		if priority {
			chain = reverseScreenBindings(s.BindingChain())
		} else {
			chain = s.ModalBindingChain()
		}
	}
	for _, entry := range chain {
		if entry.Bindings == nil {
			continue
		}
		keyBindings := entry.Bindings.KeyToBindings[key]
		for _, binding := range keyBindings {
			if binding.Priority != priority {
				continue
			}
			handled, err := a.RunAction(binding.Action, entry.Node)
			if err != nil {
				return false, err
			}
			if handled {
				return true, nil
			}
		}
	}
	return false, nil
}

func reverseScreenBindings(chain []ScreenBinding) []ScreenBinding {
	reversed := make([]ScreenBinding, len(chain))
	for index := range chain {
		reversed[len(chain)-1-index] = chain[index]
	}
	return reversed
}

// SetKeymap sets the keymap (Python's set_keymap).
func (a *App) SetKeymap(keymap txbinding.Keymap) {
	a.keymap = a.normalizeKeymap(keymap)
	a.RefreshBindings()
}

// UpdateKeymap merges keymap into the app's keymap (Python's update_keymap).
func (a *App) UpdateKeymap(keymap txbinding.Keymap) {
	merged := make(txbinding.Keymap, len(a.keymap)+len(keymap))
	for id, keys := range a.keymap {
		merged[id] = keys
	}
	for id, keys := range a.normalizeKeymap(keymap) {
		merged[id] = keys
	}
	a.keymap = merged
	a.RefreshBindings()
}

// normalizeKeymap normalizes the keys in a keymap (Python's _normalize_keymap).
func (a *App) normalizeKeymap(keymap txbinding.Keymap) txbinding.Keymap {
	normalized := make(txbinding.Keymap, len(keymap))
	for id, keys := range keymap {
		normalized[id] = txkeys.NormalizeKeyList(keys)
	}
	return normalized
}

// Bind binds a key to an action dynamically (Python's App.bind).
func (a *App) Bind(keys string, action string, options ...txbinding.BindingOption) {
	config := txbinding.Binding{Show: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	bindings := a.Bindings()
	if bindings == nil {
		return
	}
	for _, rawKey := range strings.Split(keys, ",") {
		key := strings.TrimSpace(rawKey)
		binding := txbinding.Binding{
			Key:         key,
			Action:      action,
			Description: config.Description,
			Show:        config.Show,
			KeyDisplay:  config.KeyDisplay,
			Priority:    config.Priority,
			Tooltip:     config.Tooltip,
			ID:          config.ID,
			System:      config.System,
			Group:       config.Group,
		}
		bindings.AddBinding(binding)
	}
	a.RefreshBindings()
}

// GetKeyDisplay formats a binding's key for display (Python's get_key_display).
func (a *App) GetKeyDisplay(binding txbinding.Binding) string {
	if binding.KeyDisplay != nil && *binding.KeyDisplay != "" {
		return *binding.KeyDisplay
	}
	modifiers, key := binding.ParseKey()
	key = txkeys.FormatKey(key)
	for index, modifier := range modifiers {
		if modifier == "ctrl" {
			modifiers = append(modifiers[:index], modifiers[index+1:]...)
			key = "^" + key
			break
		}
	}
	tokens := append(append([]string(nil), modifiers...), key)
	return strings.Join(tokens, "+")
}

// parseActionTarget resolves an action into its target node, action name and
// parameters (Python's _parse_action).
func (a *App) parseActionTarget(action any, defaultNamespace any, namespaces map[string]any) (any, string, []any, error) {
	var destination string
	var actionName string
	var params []any
	switch typed := action.(type) {
	case string:
		parsed, err := txbinding.ParseAction(typed)
		if err != nil {
			return nil, "", nil, err
		}
		destination = parsed.Namespace
		actionName = parsed.Name
		params = parsed.Arguments
	case txbinding.ActionParseResult:
		destination = typed.Namespace
		actionName = typed.Name
		params = typed.Arguments
	case *txbinding.ActionParseResult:
		if typed == nil {
			return nil, "", nil, txbinding.NewActionError("Invalid action: nil")
		}
		destination = typed.Namespace
		actionName = typed.Name
		params = typed.Arguments
	case txbinding.ActionTuple:
		if len(typed) < 3 {
			return nil, "", nil, txbinding.NewActionError(fmt.Sprintf("Invalid action tuple: %v", typed))
		}
		destination = fmt.Sprint(typed[0])
		actionName = fmt.Sprint(typed[1])
		params = appAnySlice(typed[2])
	default:
		return nil, "", nil, txbinding.NewActionError(fmt.Sprintf("Invalid action: %v", action))
	}
	var target any
	if namespaces != nil && destination != "" {
		target = namespaces[destination]
	}
	if destination != "" && target == nil {
		if !a.actionTargets[destination] {
			return nil, "", nil, txbinding.NewActionError(fmt.Sprintf("Action namespace %s is not known", destination))
		}
		switch destination {
		case "app":
			target = a.outerSelf()
		case appActionTargetScreen:
			target = a.Screen()
		case "focused":
			target = a.Focused()
		}
		if target == nil {
			return nil, "", nil, txbinding.NewActionError(fmt.Sprintf("Action target %s not available", txpycompat.StrRepr(destination)))
		}
	}
	if target == nil {
		target = defaultNamespace
	}
	if target == nil {
		target = a
	}
	return target, actionName, params, nil
}

// CheckActionState checks if an action is enabled (Python's
// _check_action_state).
func (a *App) CheckActionState(action string, defaultNamespace any) *bool {
	target, actionName, params, err := a.parseActionTarget(action, defaultNamespace, nil)
	if err != nil {
		return nil
	}
	return appTargetCheckAction(target, actionName, params)
}

func appTargetCheckAction(target any, actionName string, params []any) *bool {
	if target == nil {
		return nil
	}
	if dn := domNodeOf(target); dn != nil {
		return dn.CheckAction(actionName, params...)
	}
	if hook, ok := domOverride[interface {
		CheckAction(string, ...any) *bool
	}](target); ok {
		return hook.CheckAction(actionName, params...)
	}
	if provider, ok := target.(interface {
		CheckAction(string, ...any) *bool
	}); ok {
		return provider.CheckAction(actionName, params...)
	}
	if provider, ok := target.(interface {
		CheckAction(string, ...any) bool
	}); ok {
		enabled := provider.CheckAction(actionName, params...)
		return &enabled
	}
	enabled := true
	return &enabled
}

// RunAction performs an action (Python's run_action).
func (a *App) RunAction(action any, defaultNamespace any, namespaces ...map[string]any) (bool, error) {
	var namespaceMap map[string]any
	if len(namespaces) > 0 {
		namespaceMap = namespaces[0]
	}
	if defaultNamespace == nil {
		defaultNamespace = a
	}
	target, actionName, params, err := a.parseActionTarget(action, defaultNamespace, namespaceMap)
	if err != nil {
		return false, err
	}
	state := appTargetCheckAction(target, actionName, params)
	if state != nil && !*state {
		return false, nil
	}
	return a.DispatchAction(target, actionName, params)
}

// DispatchAction dispatches an action to an action method (Python's
// _dispatch_action).
func (a *App) DispatchAction(namespace any, actionName string, params []any) (bool, error) {
	if namespace == nil {
		return false, nil
	}
	value := reflect.ValueOf(namespace)
	names := []string{
		"Action" + appPascalCase(actionName),
		"Action" + appPascalCase(keyToIdentifier(actionName)),
	}
	for _, name := range names {
		method := value.MethodByName(name)
		if !method.IsValid() || method.Kind() != reflect.Func {
			continue
		}
		results, err := appCallMethodWithParams(method, params)
		if err != nil {
			if _, isSkip := errors.AsType[*txbinding.SkipAction](err); isSkip {
				return false, nil
			}
			return false, err
		}
		if err := firstErrorResult(results); err != nil {
			if _, isSkip := errors.AsType[*txbinding.SkipAction](err); isSkip {
				return false, nil
			}
			return false, err
		}
		return true, nil
	}
	a.SlogLogger().Info(fmt.Sprintf("<action> %s has no target. Could not find method 'Action%s'", txpycompat.StrRepr(actionName), appPascalCase(actionName)))
	return false, nil
}

func appConvertArg(value any, target reflect.Type) (reflect.Value, bool) {
	if value == nil {
		switch target.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
			return reflect.Zero(target), true
		}
		return reflect.Value{}, false
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return reflect.Value{}, false
	}
	if rv.Type().AssignableTo(target) {
		return rv, true
	}
	if target.Kind() == reflect.Interface && rv.Type().Implements(target) {
		return rv, true
	}
	if rv.Type().ConvertibleTo(target) {
		if target.Kind() == reflect.String && rv.Kind() != reflect.String {
			return reflect.Value{}, false
		}
		return rv.Convert(target), true
	}
	return reflect.Value{}, false
}

// appCallMethodWithParams calls method with params converted to its parameter
// types. A trailing error result is returned as err.
func appCallMethodWithParams(method reflect.Value, params []any) ([]reflect.Value, error) {
	methodType := method.Type()
	errorType := reflect.TypeOf((*error)(nil)).Elem()
	call := func(args []reflect.Value) ([]reflect.Value, error) {
		results, err := appReflectCall(method, args)
		if err != nil {
			return nil, err
		}
		for _, result := range results {
			if result.Type().Implements(errorType) && !appReflectIsNil(result) {
				if errValue, ok := result.Interface().(error); ok {
					return results, errValue
				}
			}
		}
		return results, nil
	}
	if methodType.IsVariadic() {
		fixed := methodType.NumIn() - 1
		if len(params) < fixed {
			return call(nil)
		}
		args := make([]reflect.Value, 0, len(params))
		for index := 0; index < fixed; index++ {
			converted, ok := appConvertArg(params[index], methodType.In(index))
			if !ok {
				return call(nil)
			}
			args = append(args, converted)
		}
		elemType := methodType.In(fixed).Elem()
		variadic := reflect.MakeSlice(methodType.In(fixed), 0, len(params)-fixed)
		for _, param := range params[fixed:] {
			converted, ok := appConvertArg(param, elemType)
			if !ok {
				continue
			}
			variadic = reflect.Append(variadic, converted)
		}
		args = append(args, variadic)
		return call(args)
	}
	if len(params) > methodType.NumIn() {
		params = params[:methodType.NumIn()]
	}
	if len(params) < methodType.NumIn() {
		return call(nil)
	}
	args := make([]reflect.Value, 0, len(params))
	for index, param := range params {
		converted, ok := appConvertArg(param, methodType.In(index))
		if !ok {
			return call(nil)
		}
		args = append(args, converted)
	}
	return call(args)
}

// BrokerEvent allows the app to dispatch events to the action system (Python's
// _broker_event).
func (a *App) BrokerEvent(eventName string, event any, defaultNamespace any) bool {
	if event == nil {
		return false
	}
	style, ok := appEventStyle(event)
	if !ok {
		return false
	}
	meta := style.Meta
	if len(meta) == 0 {
		return false
	}
	arguments, err := txbinding.ExtractHandlerActionsFromMap(eventName, meta)
	if err != nil {
		return false
	}
	if item, ok := event.(MessageItem); ok {
		item.Stop()
	}
	action := arguments.Action
	switch typed := action.(type) {
	case string:
		_, _ = a.RunAction(typed, defaultNamespace)
		return true
	case txbinding.ActionTuple:
		if len(typed) != 2 {
			return false
		}
		actionName := fmt.Sprint(typed[0])
		actionParams := appAnySlice(typed[1])
		parsed, err := txbinding.ParseAction(actionName)
		if err != nil {
			return false
		}
		parsed.Arguments = actionParams
		_, _ = a.RunAction(parsed, defaultNamespace)
		return true
	case []any:
		if len(typed) != 2 {
			return false
		}
		actionName := fmt.Sprint(typed[0])
		actionParams := appAnySlice(typed[1])
		parsed, err := txbinding.ParseAction(actionName)
		if err != nil {
			return false
		}
		parsed.Arguments = actionParams
		_, _ = a.RunAction(parsed, defaultNamespace)
		return true
	}
	return false
}

func appEventStyle(event any) (richstyle.Style, bool) {
	if mouse := appMouseEventOf(event); mouse != nil {
		return mouse.Style, true
	}
	value := reflect.ValueOf(event)
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return richstyle.Style{}, false
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		field := value.FieldByName("Style")
		if field.IsValid() && field.CanInterface() {
			if style, ok := field.Interface().(richstyle.Style); ok {
				return style, true
			}
		}
	}
	if method := value.MethodByName("Style"); method.IsValid() && method.Type().NumIn() == 0 {
		results := method.Call(nil)
		if len(results) > 0 && results[0].CanInterface() {
			if style, ok := results[0].Interface().(richstyle.Style); ok {
				return style, true
			}
		}
	}
	return richstyle.Style{}, false
}

// ---------------------------------------------------------------------------
// Event handling
// ---------------------------------------------------------------------------

// OnEvent handles input events and forwards them (Python's App.on_event).
func (a *App) OnEvent(event MessageItem) error {
	if event == nil {
		return nil
	}
	if _, ok := event.(*Compose); ok {
		if err := a.initCurrentMode(); err != nil {
			return err
		}
		return a.MessagePump.OnEvent(event)
	}
	if MessageEmbeds(event, (*InputEvent)(nil)) && !event.IsForwarded() {
		a.handleInputEvent(event)
		return nil
	}
	if paste, ok := event.(*Paste); ok && !paste.IsForwarded() {
		a.forwardPaste(paste)
		return nil
	}
	return a.MessagePump.OnEvent(event)
}

// handleInputEvent dispatches a non-forwarded input event.
func (a *App) handleInputEvent(event MessageItem) {
	if key, ok := event.(*Key); ok {
		a.handleKeyEvent(key)
		return
	}
	if mouse := appMouseEventOf(event); mouse != nil {
		a.handleMouseEvent(event, mouse)
		return
	}
	if paste, ok := event.(*Paste); ok {
		a.forwardPaste(paste)
		return
	}
	appForwardEvent(a.Screen(), event)
}

// handleKeyEvent handles a key press at the app level.
func (a *App) handleKeyEvent(key *Key) {
	if !a.AppFocus() {
		_ = a.SetAppFocus(true)
	}
	screen := a.Screen()
	if screen != nil {
		if appScreenMaximized(screen) != nil && key.Key == string(txkeys.KeysEscape) && a.escapeToMinimizeEffective() {
			appScreenMinimize(screen)
			return
		}
		if a.Focused() != nil {
			appScreenClearTooltip(screen)
		}
	}
	if handled, err := a.CheckBindings(key.Key, true); err != nil {
		a.HandleException(err)
	} else if !handled {
		forwardTarget := a.Focused()
		if forwardTarget == nil {
			forwardTarget = screen
		}
		appForwardEvent(forwardTarget, key)
	}
}

// handleMouseEvent handles a mouse event and synthesizes chained clicks.
func (a *App) handleMouseEvent(event MessageItem, mouse *MouseEvent) {
	if !a.AppFocus() {
		_ = a.SetAppFocus(true)
	}
	a.mousePosition = txgeom.Offset{X: mouse.X, Y: mouse.Y}
	a.mousePositionHighResolution = [2]float64{mouse.PointerScreenX, mouse.PointerScreenY}
	if MessageEmbeds(event, (*MouseDown)(nil)) {
		widget, _, err := a.GetWidgetAt(mouse.X, mouse.Y)
		if err != nil {
			a.mouseDownWidget = nil
		} else {
			a.mouseDownWidget = widget
		}
	}
	screen := a.Screen()
	appForwardEvent(screen, event)
	if MessageEmbeds(event, (*MouseUp)(nil)) && a.mouseDownWidget != nil {
		a.handleMouseUp(screen, mouse)
	}
}

// handleMouseUp synthesizes a click when the mouse is released on the widget
// that received the matching mouse down.
func (a *App) handleMouseUp(screen any, mouse *MouseEvent) {
	screenOffset := mouse.ScreenOffset()
	mouseUpWidget, _, err := a.GetWidgetAt(screenOffset.X, screenOffset.Y)
	if err != nil || !appSameWidget(mouseUpWidget, a.mouseDownWidget) {
		return
	}
	sameOffset := a.clickChainLastOffset != nil && *a.clickChainLastOffset == screenOffset
	withinTime := a.clickChainLastTime != nil && mouse.Time-*a.clickChainLastTime <= a.ClickChainTimeThreshold()
	if sameOffset && withinTime {
		a.chainedClicks++
	} else {
		a.chainedClicks = 1
	}
	clickEvent := ClickFromEvent(a.mouseDownWidget, mouse, a.chainedClicks)
	now := mouse.Time
	offset := screenOffset
	a.clickChainLastTime = &now
	a.clickChainLastOffset = &offset
	appForwardEvent(screen, clickEvent)
}

// forwardPaste forwards a paste event to the focused widget or active screen.
func (a *App) forwardPaste(paste *Paste) {
	target := a.Focused()
	if target == nil {
		target = a.Screen()
	}
	appForwardEvent(target, paste)
}

func appForwardEvent(target any, event any) {
	if target == nil || event == nil {
		return
	}
	if s := screenOf(target); s != nil {
		if message, ok := event.(MessageItem); ok {
			s.ForwardEvent(message)
		}
		return
	}
	if w := widgetOf(target); w != nil {
		w.ForwardEvent(event)
	}
}

func appMouseEventOf(event any) *MouseEvent {
	switch typed := event.(type) {
	case *MouseEvent:
		return typed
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
	}
	return nil
}

// ---------------------------------------------------------------------------
// System commands and command palette
// ---------------------------------------------------------------------------

// GetSystemCommands returns the system commands used in the command palette
// (Python's get_system_commands).
func (a *App) GetSystemCommands(screen any) []SystemCommandEntry {
	commands := []SystemCommandEntry{
		{Title: "Theme", Help: "Change the current theme", Callback: a.ActionChangeTheme},
		{Title: "Quit", Help: "Quit the application as soon as possible", Callback: a.ActionQuit},
	}
	hasHelpPanel := false
	if dn := domNodeOf(screen); dn != nil {
		if query, err := dn.Query("HelpPanel"); err == nil && query != nil && query.Len() > 0 {
			hasHelpPanel = true
		}
	}
	if hasHelpPanel {
		commands = append(commands, SystemCommandEntry{
			Title: "Keys", Help: "Hide the keys and widget help panel", Callback: a.ActionHideHelpPanel,
		})
	} else {
		commands = append(commands, SystemCommandEntry{
			Title: "Keys", Help: "Show help for the focused widget and a summary of available keys", Callback: a.ActionShowHelpPanel,
		})
	}
	if entry, ok := a.systemCommandResize(screen); ok {
		commands = append(commands, entry)
	}
	commands = append(commands, SystemCommandEntry{
		Title: "Screenshot",
		Help:  "Save an SVG 'screenshot' of the current screen",
		Callback: func() {
			a.SetTimer(0.1, func() {
				_, _ = a.DeliverScreenshot(nil, nil, nil)
			})
		},
	})
	return commands
}

// systemCommandResize returns the Minimize or Maximize system command for
// the screen, if available.
func (a *App) systemCommandResize(screen any) (SystemCommandEntry, bool) {
	if appScreenMaximized(screen) != nil {
		var callback any = a.ActionMinimizeScreen
		if base := appScreenBase(screen); base != nil {
			callback = base.ActionMinimize
		}
		return SystemCommandEntry{
			Title: "Minimize", Help: "Minimize the widget and restore to normal size", Callback: callback,
		}, true
	}
	focused := appScreenFocused(screen)
	if focused == nil {
		return SystemCommandEntry{}, false
	}
	w := widgetOf(focused)
	if w == nil {
		return SystemCommandEntry{}, false
	}
	var allowMaximize bool
	if hook, ok := domOverride[interface{ AllowMaximize() bool }](focused); ok {
		allowMaximize = hook.AllowMaximize()
	} else {
		allowMaximize = w.AllowMaximize()
	}
	if !allowMaximize {
		return SystemCommandEntry{}, false
	}
	var callback any = a.ActionMaximizeScreen
	if base := appScreenBase(screen); base != nil {
		callback = base.ActionMaximize
	}
	return SystemCommandEntry{
		Title: "Maximize", Help: "Maximize the focused widget", Callback: callback,
	}, true
}

// ActionMinimizeScreen minimizes the current screen.
func (a *App) ActionMinimizeScreen() error {
	if screen := a.Screen(); screen != nil {
		appScreenMinimize(screen)
	}
	return nil
}

// ActionMaximizeScreen maximizes the focused widget on the current screen.
func (a *App) ActionMaximizeScreen() error {
	if screen := a.Screen(); screen != nil {
		return appScreenActionMaximize(screen)
	}
	return nil
}

// SearchCommands shows a command palette searching commands (Python's
// search_commands).
func (a *App) SearchCommands(commands []CommandListItem, placeholder ...string) (*AwaitMount, error) {
	text := "Search for commands…"
	if len(placeholder) > 0 {
		text = placeholder[0]
	}
	provider, err := NewSimpleProvider(a.Screen(), commands)
	if err != nil {
		return nil, err
	}
	palette := NewCommandPalette(
		WithCommandPaletteProviders([]any{provider}),
		WithCommandPalettePlaceholder(text),
	)
	return a.pushCommandPalette(palette)
}

// pushCommandPalette pushes a command palette on to the screen stack when the
// palette is a Screen (it is in Python). In this port CommandPalette is a
// DOMNode-based widget that may not be mountable as a screen; in that case the
// palette is recorded and a completed AwaitMount is returned rather than
// failing the command.
func (a *App) pushCommandPalette(palette any) (*AwaitMount, error) {
	if appIsScreenValue(palette) {
		return a.PushScreen(palette, nil, false)
	}
	a.mu.Lock()
	a.commandPalette = palette
	a.mu.Unlock()
	return NewAwaitMount(nil, nil), nil
}

// SearchThemes shows a command palette searching themes (Python's
// search_themes).
func (a *App) SearchThemes() error {
	palette := NewCommandPalette(
		WithCommandPaletteProviders([]any{NewThemeProvider(a)}),
		WithCommandPalettePlaceholder("Search for themes…"),
	)
	_, err := a.pushCommandPalette(palette)
	return err
}

// ---------------------------------------------------------------------------
// Action methods
// ---------------------------------------------------------------------------

// ActionChangeTheme changes the current theme (Python's action_change_theme).
func (a *App) ActionChangeTheme() {
	_ = a.SearchThemes()
}

// ActionQuit quits the app (Python's action_quit).
func (a *App) ActionQuit() { a.Exit(nil) }

// ActionBell rings the terminal bell (Python's action_bell).
func (a *App) ActionBell() { a.Bell() }

// ActionFocus focuses the widget with the given id (Python's action_focus).
func (a *App) ActionFocus(widgetID string) error {
	dn := domNodeOf(a)
	if dn == nil {
		if screen := a.Screen(); screen != nil {
			dn = domNodeOf(screen)
		}
	}
	if dn == nil {
		return nil
	}
	query, err := dn.Query("#" + widgetID)
	if err != nil {
		return err
	}
	node, err := query.First()
	if err == nil {
		if appWidgetBase(node) != nil {
			a.SetFocus(node)
		}
		return nil
	}
	if _, isNoMatches := errors.AsType[*NoMatches](err); !isNoMatches {
		return err
	}
	return nil
}

// ActionSwitchScreen switches to the named screen (Python's
// action_switch_screen).
func (a *App) ActionSwitchScreen(screen string) error {
	_, err := a.SwitchScreen(screen)
	return err
}

// ActionPushScreen pushes the named screen (Python's action_push_screen).
func (a *App) ActionPushScreen(screen string) error {
	_, err := a.PushScreen(screen, nil, false)
	return err
}

// ActionPopScreen pops the current screen (Python's action_pop_screen).
func (a *App) ActionPopScreen() error {
	_, err := a.PopScreen()
	return err
}

// ActionSwitchMode switches to the named mode (Python's action_switch_mode).
func (a *App) ActionSwitchMode(mode string) error {
	_, err := a.SwitchMode(mode)
	return err
}

// ActionBack pops the current screen, if possible (Python's action_back).
func (a *App) ActionBack() {
	_, _ = a.PopScreen()
}

// ActionAddClass adds a class to widgets matching selector (Python's
// action_add_class).
func (a *App) ActionAddClass(selector string, className string) error {
	screen := a.Screen()
	if screen == nil {
		return nil
	}
	dn := domNodeOf(screen)
	if dn == nil {
		return nil
	}
	query, err := dn.Query(selector)
	if err != nil {
		return err
	}
	query.AddClass(className)
	return nil
}

// ActionRemoveClass removes a class from widgets matching selector (Python's
// action_remove_class).
func (a *App) ActionRemoveClass(selector string, className string) error {
	screen := a.Screen()
	if screen == nil {
		return nil
	}
	dn := domNodeOf(screen)
	if dn == nil {
		return nil
	}
	query, err := dn.Query(selector)
	if err != nil {
		return err
	}
	query.RemoveClass(className)
	return nil
}

// ActionToggleClass toggles a class on widgets matching selector (Python's
// action_toggle_class).
func (a *App) ActionToggleClass(selector string, className string) error {
	screen := a.Screen()
	if screen == nil {
		return nil
	}
	dn := domNodeOf(screen)
	if dn == nil {
		return nil
	}
	query, err := dn.Query(selector)
	if err != nil {
		return err
	}
	query.ToggleClass(className)
	return nil
}

// ActionToggleDark toggles between the textual-light and textual-dark themes
// (Python's action_toggle_dark).
func (a *App) ActionToggleDark() {
	if a.Theme() == "textual-light" {
		_ = a.SetTheme("textual-dark")
	} else {
		_ = a.SetTheme("textual-light")
	}
}

// ActionFocusNext focuses the next widget (Python's action_focus_next).
func (a *App) ActionFocusNext() {
	if screen := a.Screen(); screen != nil {
		if base := appScreenBase(screen); base != nil {
			base.FocusNext()
		} else {
			if s := screenOf(screen); s != nil {
				s.FocusNext()
			}
		}
	}
}

// ActionFocusPrevious focuses the previous widget (Python's
// action_focus_previous).
func (a *App) ActionFocusPrevious() {
	if screen := a.Screen(); screen != nil {
		if base := appScreenBase(screen); base != nil {
			base.FocusPrevious()
		} else {
			if s := screenOf(screen); s != nil {
				s.FocusPrevious()
			}
		}
	}
}

// ActionHideHelpPanel hides the keys panel (Python's action_hide_help_panel).
func (a *App) ActionHideHelpPanel() {
	if screen := a.Screen(); screen != nil {
		if dn := domNodeOf(screen); dn != nil {
			if query, err := dn.Query("HelpPanel"); err == nil {
				_ = query.Remove()
			}
		}
	}
}

// ActionShowHelpPanel shows the keys panel (Python's action_show_help_panel).
func (a *App) ActionShowHelpPanel() {
	// The HelpPanel widget is provided by the widgets package; if a factory
	// has been registered via appHelpPanelFactory it will be mounted.
	if appHelpPanelFactory == nil {
		return
	}
	screen := a.Screen()
	if screen == nil {
		return
	}
	if dn := domNodeOf(screen); dn != nil {
		if query, err := dn.Query("HelpPanel"); err == nil && query.Len() > 0 {
			return
		}
	}
	panel := appHelpPanelFactory()
	if panel != nil {
		_, _ = appScreenMount(screen, []any{panel})
	}
}

// appHelpPanelFactory may be set by the widgets package to construct a
// HelpPanel.
var appHelpPanelFactory func() any

// ActionNotify shows a notification (Python's action_notify).
func (a *App) ActionNotify(message string, args ...string) {
	title := ""
	severity := "information"
	if len(args) > 0 {
		title = args[0]
	}
	if len(args) > 1 {
		severity = args[1]
	}
	a.notifyInternal(message, title, severity, nil, true)
}

// ActionCommandPalette shows the command palette (Python's
// action_command_palette).
func (a *App) ActionCommandPalette() {
	if a.useCommandPalette && !CommandPaletteIsOpen(a) {
		palette := NewCommandPalette(WithCommandPaletteID("--command-palette"))
		_, _ = a.pushCommandPalette(palette)
	}
}

// ActionSimulateKey simulates a key press (Python's action_simulate_key).
func (a *App) ActionSimulateKey(key string) {
	a.SimulateKey(key)
}

// ActionSuspendProcess suspends the process into the background (Python's
// action_suspend_process).
func (a *App) ActionSuspendProcess() {
	if runtime.GOOS != appOSWindows && a.driver != nil && a.driver.CanSuspend() {
		a.SuspendSignal()
		platformSuspendProcess()
	}
}

// ActionHelpQuit notifies the user how to quit the app (Python's
// action_help_quit).
func (a *App) ActionHelpQuit() {
	for key, activeBinding := range a.ActiveBindings() {
		if activeBinding.Binding.Action == "quit" || activeBinding.Binding.Action == "app.quit" {
			a.notifyInternal(fmt.Sprintf("Press [b]%s[/b] to quit the app", key), "Do you want to quit?", "information", nil, true)
			return
		}
	}
}

// ActionScreenshot saves an SVG screenshot (Python's action_screenshot).
func (a *App) ActionScreenshot(args ...string) {
	var filename, path *string
	if len(args) > 0 {
		value := args[0]
		filename = &value
	}
	if len(args) > 1 {
		value := args[1]
		path = &value
	}
	_, _ = a.DeliverScreenshot(filename, path, nil)
}

// ---------------------------------------------------------------------------
// Notifications
// ---------------------------------------------------------------------------

type appNotification struct {
	Message  string
	Title    string
	Severity string
	Timeout  float64
	Markup   bool
}

// Notify creates an application notification (Python's App.notify).
//
// Arguments may be NotifyOption values (from the widget package) or the
// positional form (title string, severity string, timeout float64, markup
// bool) used by Widget.Notify through reflection.
func (a *App) Notify(message string, args ...any) {
	config := defaultNotifyConfig()
	if len(args) > 0 {
		if _, positional := args[0].(string); positional {
			applyNotifyPositional(&config, args)
		} else {
			for _, arg := range args {
				if option, ok := arg.(NotifyOption); ok && option != nil {
					option(&config)
				}
			}
		}
	}
	severity := config.severity
	if severity == "" {
		severity = "information"
	}
	a.notifyInternal(message, config.title, severity, config.timeout, config.markup)
}

// applyNotifyPositional fills config from positional arguments: title,
// severity, timeout and markup.
func applyNotifyPositional(config *notifyConfig, args []any) {
	config.title, _ = appAnyString(args[0])
	if len(args) > 1 {
		if value, ok := appAnyString(args[1]); ok {
			config.severity = value
		}
	}
	if len(args) > 2 {
		if value, ok := appAnyFloat(args[2]); ok {
			config.timeout = &value
		}
	}
	if len(args) > 3 {
		if value, ok := appAnyBool(args[3]); ok {
			config.markup = value
		}
	}
}

func (a *App) notifyInternal(message string, title string, severity string, timeout *float64, markup bool) {
	if a == nil {
		return
	}
	timeoutValue := a.NotificationTimeout()
	if timeout != nil {
		timeoutValue = *timeout
	}
	notification := &appNotification{
		Message:  message,
		Title:    title,
		Severity: severity,
		Timeout:  timeoutValue,
		Markup:   markup,
	}
	a.notificationsMu.Lock()
	a.notifications = append(a.notifications, notification)
	a.notificationsMu.Unlock()
	a.RefreshNotifications()
}

// Notifications returns a copy of the current notifications.
func (a *App) Notifications() []any {
	if a == nil {
		return nil
	}
	a.notificationsMu.Lock()
	defer a.notificationsMu.Unlock()
	return append([]any(nil), a.notifications...)
}

// Unnotify removes a notification (Python's _unnotify).
func (a *App) Unnotify(notification any, refresh ...bool) {
	if a == nil || notification == nil {
		return
	}
	a.notificationsMu.Lock()
	for index, candidate := range a.notifications {
		if candidate == notification || appSameWidget(candidate, notification) {
			a.notifications = append(a.notifications[:index], a.notifications[index+1:]...)
			break
		}
	}
	a.notificationsMu.Unlock()
	refreshValue := true
	if len(refresh) > 0 {
		refreshValue = refresh[0]
	}
	if refreshValue {
		a.RefreshNotifications()
	}
}

// ClearNotifications clears all notifications (Python's clear_notifications).
func (a *App) ClearNotifications() {
	if a == nil {
		return
	}
	a.notificationsMu.Lock()
	a.notifications = nil
	a.notificationsMu.Unlock()
	a.RefreshNotifications()
}

// RefreshNotifications refreshes the notifications on the current screen
// (Python's _refresh_notifications).
func (a *App) RefreshNotifications() {
	if a == nil {
		return
	}
	screen := a.Screen()
	if screen == nil {
		return
	}
	dn := domNodeOf(screen)
	if dn == nil {
		return
	}
	query, err := dn.Query("ToastRack")
	if err != nil || query == nil || query.Len() == 0 {
		return
	}
	toastRack, err := query.First()
	if err != nil || toastRack == nil {
		return
	}
	notifications := a.Notifications()
	a.CallLater(func() {
		if w := widgetOf(toastRack); w != nil {
			if hook, ok := domOverride[interface{ Update([]any) }](toastRack); ok {
				hook.Update(notifications)
				return
			}
			if hook, ok := domOverride[interface{ Show([]any) }](toastRack); ok {
				hook.Show(notifications)
			}
			_ = w
		}
	})
}

// ClearSelection clears text selection on the active screen (Python's
// clear_selection).
func (a *App) ClearSelection() {
	if a == nil {
		return
	}
	if screen := a.Screen(); screen != nil {
		appScreenClearSelection(screen)
	}
}

// ---------------------------------------------------------------------------
// Print capture
// ---------------------------------------------------------------------------

// printCaptured handles captured print output (Python's _print).
func (a *App) printCaptured(text string, stderr bool) {
	if a == nil {
		return
	}
	if a.IsHeadless() {
		if stderr {
			if a.originalStderr != nil {
				_, _ = io.WriteString(a.originalStderr, text)
			}
		} else if a.originalStdout != nil {
			_, _ = io.WriteString(a.originalStdout, text)
		}
	}
	type captureTarget struct {
		target any
		flags  [2]bool
	}
	a.capturePrintMu.Lock()
	targets := make([]captureTarget, 0, len(a.capturePrint))
	for target, flags := range a.capturePrint {
		targets = append(targets, captureTarget{target: target, flags: flags})
	}
	a.capturePrintMu.Unlock()
	for _, entry := range targets {
		if (entry.flags[1] && stderr) || (entry.flags[0] && !stderr) {
			message := NewPrint(text, stderr)
			if poster, ok := entry.target.(interface{ PostMessage(any) bool }); ok {
				poster.PostMessage(message)
				continue
			}
			if poster, ok := entry.target.(interface{ PostMessage(any) }); ok {
				poster.PostMessage(message)
				continue
			}
			if dn := domNodeOf(entry.target); dn != nil {
				dn.PostMessage(message)
			}
		}
	}
}

// BeginCapturePrint captures output printed to stdout/stderr and sends it to
// target as Print events (Python's begin_capture_print). flags are stdout and
// stderr (both default true).
func (a *App) BeginCapturePrint(target any, flags ...bool) {
	if a == nil || target == nil {
		return
	}
	stdout, stderr := true, true
	if len(flags) > 0 {
		stdout = flags[0]
	}
	if len(flags) > 1 {
		stderr = flags[1]
	}
	if !stdout && !stderr {
		a.EndCapturePrint(target)
		return
	}
	a.capturePrintMu.Lock()
	a.capturePrint[target] = [2]bool{stdout, stderr}
	a.capturePrintMu.Unlock()
}

// EndCapturePrint stops capturing prints for target (Python's
// end_capture_print).
func (a *App) EndCapturePrint(target any) {
	if a == nil || target == nil {
		return
	}
	a.capturePrintMu.Lock()
	delete(a.capturePrint, target)
	a.capturePrintMu.Unlock()
}

// Flush is called when captured stdout or stderr is flushed (Python's _flush).
func (a *App) Flush(_ ...bool) {
	if a != nil && a.devtoolsRedirector != nil {
		if flusher, ok := a.devtoolsRedirector.(interface{ Flush() }); ok {
			flusher.Flush()
		}
	}
}

// ---------------------------------------------------------------------------
// Clipboard, URLs, suspension, delivery
// ---------------------------------------------------------------------------

// OpenURL opens a URL in the default web browser (Python's open_url).
func (a *App) OpenURL(url string, newTab bool) {
	if a != nil && a.driver != nil {
		a.driver.OpenURL(url, newTab)
	}
}

// Suspend temporarily suspends the app, running fn while the terminal is
// restored (the Go equivalent of Python's suspend context manager).
func (a *App) Suspend(fn func()) error {
	if a == nil || a.driver == nil {
		return nil
	}
	if !a.driver.CanSuspend() {
		return NewSuspendNotSupported("App.suspend is not supported in this environment.")
	}
	a.SuspendSignal()
	a.driver.SuspendApplicationMode()
	a.driver.WithNoAutomaticRestart(func() {
		if fn != nil {
			fn()
		}
	})
	a.driver.ResumeApplicationMode()
	a.ResumeSignal()
	a.Refresh(WithDOMRefreshLayout(true))
	return nil
}

type deliverOptions struct {
	saveDirectory *string
	saveFilename  *string
	openMethod    string
	encoding      *string
	mimeType      *string
	name          *string
}

// DeliverOption configures DeliverText and DeliverBinary.
type DeliverOption func(*deliverOptions)

// WithDeliverSaveDirectory sets the directory to save the file to.
func WithDeliverSaveDirectory(directory string) DeliverOption {
	return func(options *deliverOptions) { options.saveDirectory = &directory }
}

// WithDeliverSaveFilename sets the filename to save the file as.
func WithDeliverSaveFilename(filename string) DeliverOption {
	return func(options *deliverOptions) { options.saveFilename = &filename }
}

// WithDeliverOpenMethod sets the open method ("browser" or "download").
func WithDeliverOpenMethod(method string) DeliverOption {
	return func(options *deliverOptions) { options.openMethod = method }
}

// WithDeliverEncoding sets the text encoding (web only).
func WithDeliverEncoding(encoding string) DeliverOption {
	return func(options *deliverOptions) { options.encoding = &encoding }
}

// WithDeliverMimeType sets the MIME type.
func WithDeliverMimeType(mimeType string) DeliverOption {
	return func(options *deliverOptions) { options.mimeType = &mimeType }
}

// WithDeliverName sets a user-defined name returned in DeliveryComplete and
// DeliveryFailed.
func WithDeliverName(name string) DeliverOption {
	return func(options *deliverOptions) { options.name = &name }
}

func parseDeliverOptions(options []DeliverOption) deliverOptions {
	config := deliverOptions{openMethod: "download"}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

func appGuessMimeType(fileName string) string {
	if fileName == "" {
		return ""
	}
	guessed := mime.TypeByExtension(filepath.Ext(fileName))
	if guessed == "" {
		return ""
	}
	if index := strings.IndexByte(guessed, ';'); index >= 0 {
		guessed = guessed[:index]
	}
	return strings.TrimSpace(guessed)
}

func appOpenDeliverySource(pathOrFile any, config deliverOptions) (io.Reader, *string, error) {
	if path, ok := pathOrFile.(string); ok {
		file, err := os.Open(path)
		if err != nil {
			return nil, nil, fmt.Errorf("deliver: open %s: %w", path, err)
		}
		fileName := filepath.Base(path)
		if config.saveFilename != nil && *config.saveFilename != "" {
			fileName = *config.saveFilename
		}
		return file, &fileName, nil
	}
	if reader, ok := pathOrFile.(io.Reader); ok {
		var fileName string
		if config.saveFilename != nil && *config.saveFilename != "" {
			fileName = *config.saveFilename
		} else if named, ok := pathOrFile.(interface{ Name() string }); ok {
			fileName = filepath.Base(named.Name())
		}
		var namePtr *string
		if fileName != "" {
			namePtr = &fileName
		}
		return reader, namePtr, nil
	}
	return nil, nil, fmt.Errorf("deliver: unsupported source type %T", pathOrFile)
}

// DeliverText delivers a text file to the user (Python's deliver_text).
func (a *App) DeliverText(pathOrFile any, options ...DeliverOption) (string, error) {
	config := parseDeliverOptions(options)
	binary, fileName, err := appOpenDeliverySource(pathOrFile, config)
	if err != nil {
		return "", err
	}
	encoding := "utf-8"
	if config.encoding != nil && *config.encoding != "" {
		encoding = *config.encoding
	}
	mimeType := ""
	if config.mimeType != nil {
		mimeType = *config.mimeType
	}
	if mimeType == "" && fileName != nil {
		mimeType = appGuessMimeType(*fileName)
	}
	if mimeType == "" {
		mimeType = "text/plain"
	}
	return a.deliverBinaryInternal(binary, config, fileName, encoding, mimeType)
}

// DeliverBinary delivers a binary file to the user (Python's deliver_binary).
func (a *App) DeliverBinary(pathOrFile any, options ...DeliverOption) (string, error) {
	config := parseDeliverOptions(options)
	binary, fileName, err := appOpenDeliverySource(pathOrFile, config)
	if err != nil {
		return "", err
	}
	mimeType := ""
	if config.mimeType != nil {
		mimeType = *config.mimeType
	}
	if mimeType == "" && fileName != nil {
		mimeType = appGuessMimeType(*fileName)
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return a.deliverBinaryInternal(binary, config, fileName, "", mimeType)
}

func (a *App) deliverBinaryInternal(binary io.Reader, config deliverOptions, fileName *string, encoding string, mimeType string) (string, error) {
	driver := a.driver
	if driver == nil {
		return "", nil
	}
	saveFilename := ""
	if fileName != nil && *fileName != "" {
		saveFilename = *fileName
	} else if config.saveFilename != nil {
		saveFilename = *config.saveFilename
	}
	if saveFilename == "" {
		saveFilename = txpycompat.GenerateDatetimeFilename(a.Title(), "", "")
	}
	deliveryKey := appUUIDHex()
	options := DeliverBinaryOptions{
		DeliveryKey: deliveryKey,
		SavePath:    filepath.Join(appDeliveryDirectory(config), saveFilename),
		OpenMethod:  config.openMethod,
		Encoding:    encoding,
		MimeType:    mimeType,
		Name:        config.name,
	}
	driver.DeliverBinary(binary, options)
	return deliveryKey, nil
}

// appDeliveryDirectory returns the directory where delivered files are saved.
func appDeliveryDirectory(config deliverOptions) string {
	if config.saveDirectory != nil && *config.saveDirectory != "" {
		return *config.saveDirectory
	}
	return appUserDownloadsPath()
}

func appUserDownloadsPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return filepath.Join(home, "Downloads")
}

var appFallbackUUIDCounter atomic.Uint64

func appUUIDHex() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err == nil {
		return hex.EncodeToString(buffer)
	}
	counter := appFallbackUUIDCounter.Add(1)
	return fmt.Sprintf("%x%x", time.Now().UnixNano(), counter)
}

// ---------------------------------------------------------------------------
// Screenshots and export
// ---------------------------------------------------------------------------

func appScreenCompositor(screen any) any {
	if screen == nil {
		return nil
	}
	if provider, ok := screen.(interface{ Compositor() any }); ok {
		return provider.Compositor()
	}
	if base := appScreenBase(screen); base != nil {
		return base.Compositor()
	}
	if s := screenOf(screen); s != nil {
		return s.Compositor()
	}
	return nil
}

func (a *App) screenshotRenderable(screen any, simplify bool) any {
	if screen == nil {
		return nil
	}
	if compositor, ok := appScreenCompositor(screen).(*Compositor); ok {
		update, err := compositor.RenderUpdate(true, a.BackgroundScreens(), simplify)
		if err == nil && update != nil {
			return update
		}
	}
	if w := widgetOf(screen); w != nil {
		return w.callRender()
	}
	if provider, ok := screen.(interface{ Render() any }); ok {
		return provider.Render()
	}
	return nil
}

// ExportScreenshot exports an SVG screenshot of the current screen (Python's
// export_screenshot).
func (a *App) ExportScreenshot(title string, simplify bool) string {
	if a == nil {
		return ""
	}
	screen := a.Screen()
	if screen == nil {
		return a.exportScreenshotNow(title, simplify, nil)
	}
	var result string
	appRunOnScreenPump(screen, func() { result = a.exportScreenshotNow(title, simplify, screen) })
	return result
}

func (a *App) exportScreenshotNow(title string, simplify bool, screen any) string {
	if screen == nil {
		screen = a.Screen()
	}
	size := a.Size()
	width, height := size.Width, size.Height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	buffer := &bytes.Buffer{}
	console := richconsole.NewConsole(
		richconsole.WithWidth(width),
		richconsole.WithHeight(height),
		richconsole.WithFile(buffer),
		richconsole.WithForceTerminal(true),
		richconsole.WithColorSystem("truecolor"),
		richconsole.WithRecord(true),
		richconsole.WithLegacyWindows(false),
		richconsole.WithSafeBox(false),
	)
	if renderable := a.screenshotRenderable(screen, simplify); renderable != nil {
		console.Print(renderable)
	}
	titleText := title
	if titleText == "" {
		titleText = a.Title()
	}
	return console.ExportSVG(richconsole.WithExportSVGTitle(titleText))
}

// ExportText exports the current screen as plain text.
func (a *App) ExportText(clearOutput ...bool) string {
	if a == nil {
		return ""
	}
	screen := a.Screen()
	if screen == nil {
		return a.exportTextNow(clearOutput...)
	}
	var result string
	appRunOnScreenPump(screen, func() { result = a.exportTextNow(clearOutput...) })
	return result
}

func (a *App) exportTextNow(clearOutput ...bool) string {
	screen := a.Screen()
	size := a.Size()
	width, height := size.Width, size.Height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	console := richconsole.NewConsole(
		richconsole.WithWidth(width),
		richconsole.WithHeight(height),
		richconsole.WithFile(&bytes.Buffer{}),
		richconsole.WithForceTerminal(true),
		richconsole.WithColorSystem("truecolor"),
		richconsole.WithRecord(true),
		richconsole.WithLegacyWindows(false),
		richconsole.WithSafeBox(false),
	)
	if renderable := a.screenshotRenderable(screen, false); renderable != nil {
		console.Print(renderable)
	}
	clearValue := true
	if len(clearOutput) > 0 {
		clearValue = clearOutput[0]
	}
	return console.ExportText(richconsole.WithExportTextClear(clearValue), richconsole.WithExportTextStyles(false))
}

func appExpandUser(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func appDerefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// SaveScreenshot saves an SVG screenshot of the current screen (Python's
// save_screenshot). filename, path and timeFormat may be nil.
func (a *App) SaveScreenshot(filename *string, path *string, timeFormat *string) (string, error) {
	directory := "./"
	if path != nil && *path != "" {
		directory = *path
	}
	var svgFilename string
	if filename != nil && *filename != "" {
		svgFilename = *filename
	} else {
		svgFilename = txpycompat.GenerateDatetimeFilename(a.Title(), ".svg", appDerefString(timeFormat))
	}
	svgPath := appExpandUser(filepath.Join(directory, svgFilename))
	svg := a.ExportScreenshot("", false)
	if err := os.WriteFile(svgPath, []byte(svg), 0o600); err != nil {
		return "", fmt.Errorf("save screenshot: %w", err)
	}
	return svgPath, nil
}

// DeliverScreenshot delivers a screenshot of the app (Python's
// deliver_screenshot).
func (a *App) DeliverScreenshot(filename *string, path *string, timeFormat *string) (string, error) {
	var svgFilename string
	if filename != nil && *filename != "" {
		svgFilename = *filename
	} else {
		svgFilename = txpycompat.GenerateDatetimeFilename(a.Title(), ".svg", appDerefString(timeFormat))
	}
	svg := a.ExportScreenshot("", false)
	options := []DeliverOption{
		WithDeliverSaveFilename(svgFilename),
		WithDeliverOpenMethod("browser"),
		WithDeliverMimeType("image/svg+xml"),
		WithDeliverName("screenshot"),
	}
	if path != nil && *path != "" {
		options = append(options, WithDeliverSaveDirectory(*path))
	}
	return a.DeliverText(strings.NewReader(svg), options...)
}

// RunScreenshot runs the app headless, calls autoPilot, and returns an SVG
// screenshot (implements ScreenshotRunner).
func (a *App) RunScreenshot(size txgeom.Size, autoPilot func(ScreenshotPilot) error) (string, error) {
	err := a.RunTest(func(pilot *Pilot) error {
		if autoPilot != nil {
			if err := autoPilot(pilot); err != nil {
				return err
			}
		}
		if !a.IsExit() {
			svg := a.ExportScreenshot("", false)
			a.Exit(svg)
		}
		return nil
	}, WithRunHeadless(true), WithRunSizeValue(size))
	if err != nil {
		return "", err
	}
	if value, ok := a.ReturnValue().(string); ok {
		return value, nil
	}
	return "", nil
}

// ---------------------------------------------------------------------------
// Exit, running and shutdown
// ---------------------------------------------------------------------------

// Exit exits the app and returns the supplied result (Python's App.exit; the
// signature matches ScreenshotExiter).
func (a *App) Exit(result any) {
	a.ExitWith(result, 0, nil)
}

// ExitWith exits the app with a result, return code and optional exit message
// (Python's App.exit).
func (a *App) ExitWith(result any, returnCode int, message any) {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.exit = true
	a.returnValue = result
	code := returnCode
	a.returnCode = &code
	a.mu.Unlock()
	a.PostMessage(NewExitApp())
	if message != nil {
		a.exitRenderablesMu.Lock()
		a.exitRenderables = append(a.exitRenderables, message)
		a.exitRenderablesMu.Unlock()
	}
}

// SetExit sets the exit flag without posting a message (convenience for
// tests).
func (a *App) SetExit(value bool) {
	a.mu.Lock()
	a.exit = value
	a.mu.Unlock()
}

func defaultRunConfig() runConfig {
	return runConfig{mouse: true, tooltips: true, notifications: true}
}

func defaultTestRunConfig() runConfig {
	size := txgeom.Size{Width: 80, Height: 24}
	return runConfig{
		headless:      true,
		mouse:         true,
		size:          &size,
		tooltips:      false,
		notifications: false,
	}
}

// Run runs the app (Python's App.run).
func (a *App) Run(options ...RunOption) error {
	config := defaultRunConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return a.runWithConfig(config, nil)
}

// RunAsync runs the app, blocking until it exits (the Go equivalent of
// Python's await App.run_async).
func (a *App) RunAsync(options ...RunOption) error {
	config := defaultRunConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return a.runWithConfig(config, nil)
}

// RunTest runs the app in headless mode and drives it with a Pilot (Python's
// App.run_test).
func (a *App) RunTest(fn func(*Pilot) error, options ...RunTestOption) error {
	config := defaultTestRunConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	a.disableTooltips = !config.tooltips
	a.disableNotifications = !config.notifications
	return a.runWithConfig(config, fn)
}

// prepareRun resets the app state for a new run with config.
func (a *App) prepareRun(config runConfig) {
	a.mu.Lock()
	a.runConfig = config
	a.exit = false
	a.returnValue = nil
	a.returnCode = nil
	a.exception = nil
	a.exceptionEvent = make(chan struct{})
	a.exceptionOnce = sync.Once{}
	a.driver = nil
	a.resizeEvent = nil
	a.resizeTimer = nil
	a.composeScreen = nil
	a.exitRenderables = nil
	a.shutdownOnce = sync.Once{}
	a.currentMode = a.config.defaultModeValue
	if a.currentMode == "" {
		a.currentMode = appDefaultModeName
	}
	a.screenStacks = map[string][]any{a.currentMode: {}}
	a.deferredStartMu.Lock()
	a.deferredStarts = nil
	a.deferStartDepth = 0
	a.startupFinished = false
	a.deferredStartMu.Unlock()
	a.mu.Unlock()
	a.SetClosed(false)
	a.SetClosing(false)
	a.SetRunning(false)
	a.queue = newMessageQueue()

	if config.messageHook != nil {
		hook := config.messageHook
		a.SetMessageHook(func(item MessageItem) { hook(item) })
	} else {
		a.SetMessageHook(nil)
	}
}

// runPilot waits for the app to be ready and runs pilotFn on it.
func (a *App) runPilot(pilotFn func(*Pilot) error, ready <-chan struct{}, done chan error) error {
	select {
	case <-ready:
	case loopErr := <-done:
		_ = loopErr
	case <-a.exceptionEvent:
	}
	a.mu.Lock()
	startupErr := a.exception
	a.mu.Unlock()
	if startupErr != nil {
		// HandleException has already asked the loop to close (Panic calls
		// CloseMessagesNoWait). Let the loop unwind before Shutdown marks
		// the app as closing: callbacks queued on the screen pump by the
		// startup sequence are skipped once the app is closing, which would
		// stall the loop until the pump timeout.
		select {
		case loopErr := <-done:
			_ = loopErr
		case <-time.After(5 * time.Second):
		}
		a.Shutdown()
		return startupErr
	}
	pilot := NewPilot(a)
	var pilotErr error
	if _, err := pilot.WaitForScreen(); err != nil {
		pilotErr = err
	} else {
		pilotErr = pilotFn(pilot)
	}
	a.Shutdown()
	loopErr := <-done
	if pilotErr != nil {
		return pilotErr
	}
	if err := a.Exception(); err != nil {
		return err
	}
	return loopErr
}

// runWithConfig starts the app message loop and, when pilotFn is non-nil,
// runs pilotFn once the app is ready before shutting the app down.
func (a *App) runWithConfig(config runConfig, pilotFn func(*Pilot) error) error {
	a.runMu.Lock()
	defer a.runMu.Unlock()

	a.prepareRun(config)

	ready := make(chan struct{})
	var readyOnce sync.Once
	signalReady := func() { readyOnce.Do(func() { close(ready) }) }
	a.mu.Lock()
	a.runConfig.readyCallback = signalReady
	a.mu.Unlock()

	done := make(chan error, 1)
	a.loopDone = make(chan struct{})
	go func() {
		err := a.ProcessMessages()
		close(a.loopDone)
		if err != nil {
			// Mirror Python's run_process_messages: an error escaping the
			// message loop is handled like any other unhandled exception.
			a.HandleException(err)
		}
		done <- err
	}()

	var autoPilotErr error
	var autoPilotDone chan struct{}

	if pilotFn != nil {
		return a.runPilot(pilotFn, ready, done)
	}

	if config.autoPilot != nil || Press != "" {
		autoPilot := config.autoPilot
		if autoPilot == nil && Press != "" {
			keys := strings.Split(Press, ",")
			autoPilot = func(pilot *Pilot) error {
				return pilot.Press(keys...)
			}
		}
		autoPilotDone = make(chan struct{})
		go func() {
			defer close(autoPilotDone)
			defer func() {
				if recovered := recover(); recovered != nil {
					panicErr := txtexterrors.TextualPanicError(recovered)
					autoPilotErr = panicErr
					a.HandleException(panicErr)
				}
			}()
			select {
			case <-ready:
			case loopErr := <-done:
				_ = loopErr
				return
			case <-a.exceptionEvent:
				return
			}
			// The app may already be failing or exiting when ready fires (for
			// example a panic in OnMount/OnReady): drive the Pilot no further,
			// just let the loop finish and Shutdown show the traceback.
			a.mu.Lock()
			aborted := a.exception != nil || a.exit
			a.mu.Unlock()
			if aborted {
				return
			}
			pilot := NewPilot(a)
			if _, err := pilot.WaitForScreen(); err != nil {
				autoPilotErr = err
				a.Exit(nil)
				return
			}
			if err := autoPilot(pilot); err != nil {
				autoPilotErr = err
				a.Exit(nil)
			}
		}()
	}

	loopErr := <-done
	if autoPilotDone != nil {
		<-autoPilotDone
	}
	a.Shutdown()
	if autoPilotErr != nil {
		return autoPilotErr
	}
	if err := a.Exception(); err != nil {
		return err
	}
	return loopErr
}

// appPreludeCSS loads CSS files, default CSS and inline CSS (Python's
// app_prelude CSS handling).
func (a *App) appPreludeCSS() error {
	if a.stylesheet == nil {
		a.stylesheet = NewStylesheet(WithStylesheetVariables(a.GetCSSVariables()))
	}
	if len(a.cssPath) > 0 {
		if err := a.stylesheet.ReadAll(a.cssPath...); err != nil {
			return err
		}
	}
	for _, rule := range a.GetDefaultCSS() {
		if rule.CSS == "" {
			continue
		}
		a.stylesheet.AddSource(
			rule.CSS,
			WithSourceReadFrom(rule.Location),
			WithSourceIsDefaultCSS(true),
			WithSourceTieBreaker(rule.Specificity),
			WithSourceScope(rule.Scope),
		)
	}
	if a.config.css != nil && *a.config.css != "" {
		className := domClassName(reflect.TypeOf(a.outerSelf()))
		readFrom := txcsstypes.CSSLocation{Path: "", Variable: className + ".CSS"}
		a.stylesheet.AddSource(*a.config.css, WithSourceReadFrom(readFrom), WithSourceIsDefaultCSS(false))
	}
	if a.watchCSS {
		a.SetInterval(0.25, a.cssMonitor, WithTimerName("css monitor"))
		a.SlogLogger().Info("STARTED css monitor")
	}
	return nil
}

// cssMonitor checks CSS files for changes (Python's _on_css_change).
func (a *App) cssMonitor() {
	_ = a.OnCSSChange()
}

// OnCSSChange reloads CSS files if they have changed (Python's
// _on_css_change).
func (a *App) OnCSSChange() error {
	if a == nil || len(a.cssPath) == 0 || a.stylesheet == nil {
		return nil
	}
	if screen := a.Screen(); screen != nil {
		var err error
		appRunOnScreenPump(screen, func() { err = a.onCSSChangeNow() })
		return err
	}
	return a.onCSSChangeNow()
}

func (a *App) onCSSChangeNow() error {
	start := GetTime()
	stylesheet := a.stylesheet.Copy()
	if err := stylesheet.ReadAll(a.cssPath...); err != nil {
		a.SlogLogger().Warn(err.Error())
		return nil
	}
	if err := stylesheet.Parse(); err != nil {
		a.cssHasErrors = true
		a.SlogLogger().Error(err.Error())
		a.Bell()
		return err
	}
	elapsed := (GetTime() - start) * 1000
	a.SlogLogger().Info(fmt.Sprintf("<stylesheet> loaded %d CSS files in %.0f ms", len(a.cssPath), elapsed))
	a.cssHasErrors = false
	a.mu.Lock()
	a.stylesheet = stylesheet
	a.mu.Unlock()
	_ = stylesheet.Update(a)
	for _, screen := range a.ScreenStack() {
		_ = stylesheet.Update(screen)
	}
	return nil
}

// buildDriver constructs the driver for a run (Python's _build_driver).
func (a *App) buildDriver(config runConfig) DriverInterface {
	options := []DriverOption{
		WithDriverDebug(Debug),
		WithDriverMouse(config.mouse),
		WithDriverSizeValue(config.size),
	}
	var driver DriverInterface
	switch {
	case config.headless:
		driver = NewHeadlessDriver(a, options...)
	case config.inline && runtime.GOOS != appOSWindows:
		driver = NewLinuxInlineDriver(a, options...)
	default:
		factory := a.driverFactory
		if factory == nil {
			factory = a.getDriverClass()
		}
		driver = factory(a, options...)
	}
	a.mu.Lock()
	a.driver = driver
	a.mu.Unlock()
	return driver
}

// runStartupSequence dispatches Compose/Resize/Mount, applies styles, starts
// the animator and invokes the ready callback (Python's run_process_messages
// startup).
func (a *App) runStartupSequence() error {
	a.BeginBatch()
	defer a.EndBatch()
	mounted := false
	defer func() {
		if !mounted {
			a.setMounted()
		}
	}()

	a.beginStartupScreenGate()
	defer a.releaseStartupScreenGate()
	if err := a.DispatchMessage(NewCompose()); err != nil {
		return err
	}
	// Python's App._on_compose awaits mount_all, so every widget composed by
	// the app (and recursively by those widgets) has finished its Compose and
	// Mount prelude before Resize, the stylesheet apply and the App Mount
	// event. Start the deferred widget pumps one at a time and wait for each to
	// finish mounting so App.OnMount can query the composed widget tree.
	a.drainStartupStarts()
	// The screen pump may have processed ScreenResume while nested composed
	// widgets were still registering their children, so auto focus could have
	// found nothing to focus. Retry now that the composed tree is complete.
	appScreenUpdateAutoFocus(a.Screen())
	if err := a.DispatchMessage(ResizeFromDimensions(a.Size(), nil)); err != nil {
		return err
	}
	defaultScreen := a.Screen()
	if a.stylesheet != nil {
		_ = a.stylesheet.Apply(a)
	}
	if err := a.DispatchMessage(NewMount()); err != nil {
		return err
	}
	a.CheckIdle()
	a.setMounted()
	mounted = true
	// App.OnMount has run; release the screen Mount gate and wait for the
	// screen to finish mounting before ScreenResume.
	a.releaseStartupScreenGate()
	if screen := a.Screen(); screen != nil {
		if pump := screenPumpOf(screen); pump != nil {
			timer := time.NewTimer(30 * time.Second)
			select {
			case <-pump.MountedEvent():
			case <-pump.Done():
			case <-timer.C:
			}
			timer.Stop()
		}
	}

	if host, ok := any(a).(txreactive.ReactiveHost); ok {
		txreactive.InitializeReactives(host)
	}
	if defaultScreen != nil && a.Screen() != defaultScreen && a.stylesheet != nil {
		_ = a.stylesheet.Apply(defaultScreen)
	}
	if a.animator != nil {
		a.animator.Start()
	}
	a.flushDeferredStarts()
	a.waitForStartupMounts()
	a.SetRunning(true)
	a.onReady()
	if callback := a.runConfig.readyCallback; callback != nil {
		callback()
	}
	return nil
}

// onReady runs the ready hook (Python's _ready).
func (a *App) onReady() {
	readyTime := (GetTime() - a.startTime) * 1000
	a.SlogLogger().Info(fmt.Sprintf("ready in %.0f milliseconds", readyTime))
	if ScreenshotDelay >= 0 {
		delay := float64(ScreenshotDelay)
		a.SetTimer(delay, func() {
			_, _ = a.SaveScreenshot(ScreenshotLocation, ScreenshotFilename, nil)
			a.Exit(nil)
		}, WithTimerName("screenshot timer"))
	}
}

// PreProcess runs the app prelude before processing messages (Python's
// App._process_messages prelude). It implements the MessagePump PreProcess
// hook.
func (a *App) PreProcess() bool {
	a.initDevtools()
	a.SlogLogger().Info("---")
	a.SlogLogger().Info(fmt.Sprintf("features=%v", a.Features()))
	if LogFile != nil && *LogFile != "" {
		if path, err := filepath.Abs(*LogFile); err == nil {
			a.SlogLogger().Info(fmt.Sprintf("Writing logs to %s", txpycompat.StrRepr(path)))
		}
	}
	if err := a.appPreludeCSS(); err != nil {
		a.HandleException(err)
		a.PrintErrorRenderables()
		return false
	}
	_ = a.DispatchMessage(NewLoad())
	if a.IsExit() {
		return true
	}
	driver := a.buildDriver(a.runConfig)
	if a.IsExit() {
		return true
	}
	driver.StartApplicationMode()
	if err := a.runStartupSequence(); err != nil {
		a.HandleException(err)
	}
	return true
}

// MessageLoopExit stops the workers and animator when the app loop exits.
func (a *App) MessageLoopExit() {
	if a.workers != nil {
		a.workers.CancelAll()
	}
	if a.animator != nil {
		a.animator.Stop()
	}
}

// Shutdown cleanly shuts the app down (Python's _shutdown). It is idempotent.
func (a *App) Shutdown() {
	if a == nil {
		return
	}
	a.shutdownOnce.Do(func() {
		a.shuttingDown.Store(true)
		a.BeginBatch()
		a.SetRunning(false)
		driver := a.currentDriver()
		if driver != nil {
			driver.DisableInput()
		}
		a.CloseMessages(false)
		if a.loopDone != nil && a.loopGoroutine.Load() != currentGoroutineID() {
			select {
			case <-a.loopDone:
			case <-time.After(5 * time.Second):
			}
		}
		a.closeAll()
		_ = a.DispatchMessage(NewUnmount())
		if driver != nil {
			driver.StopApplicationMode()
			driver.Close()
		}
		if a.nodes != nil {
			a.nodes.Clear()
		}
		if a.devtools != nil {
			if disconnector, ok := a.devtools.(interface{ Disconnect() error }); ok {
				_ = disconnector.Disconnect()
			}
		}
		a.PrintErrorRenderables()
		if ShowReturn && a.console != nil {
			returnValue := a.ReturnValue()
			a.console.Print("[b]The app returned:")
			a.console.Print(returnValue)
		}
		a.shuttingDown.Store(false)
	})
}

// closeAll closes all screens and remaining widget pumps (Python's
// _close_all).
func (a *App) closeAll() {
	a.mu.Lock()
	stacks := make([][]any, 0, len(a.screenStacks))
	for _, stack := range a.screenStacks {
		stacks = append(stacks, append([]any(nil), stack...))
	}
	a.screenStacks = map[string][]any{}
	a.installedScreens = map[string]any{}
	a.modes = map[string]any{}
	a.mu.Unlock()

	for _, stack := range stacks {
		for index := len(stack) - 1; index >= 0; index-- {
			screen := stack[index]
			if screen == nil {
				continue
			}
			dn := domNodeOf(screen)
			if dn != nil {
				if a.nodes != nil {
					a.nodes.Remove(domOuterOf(dn))
				}
				dn.Detach()
				appClosePump(dn)
			}
			a.removeRegistry(screen)
		}
	}

	a.registryMu.Lock()
	remaining := make([]any, 0, len(a.registry))
	for widget := range a.registry {
		remaining = append(remaining, widget)
	}
	a.registry = map[any]struct{}{}
	a.registryMu.Unlock()
	for _, widget := range remaining {
		if dn := domNodeOf(widget); dn != nil {
			appClosePump(dn)
		}
	}
}

func appClosePump(dn *DOMNode) {
	if dn == nil {
		return
	}
	dn.CloseMessages(false)
	if task := dn.Task(); task != nil && dn.loopGoroutine.Load() != currentGoroutineID() {
		select {
		case <-task:
		case <-time.After(2 * time.Second):
		}
	}
}

// PressKeys sends key events to the driver and waits for idle (Python's
// _press_keys).
func (a *App) PressKeys(keys []string) error {
	for _, key := range keys {
		if strings.HasPrefix(key, "wait:") {
			parts := strings.SplitN(key, ":", 2)
			milliseconds, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
			time.Sleep(time.Duration(milliseconds / 1000 * float64(time.Second)))
			if a.animator != nil {
				a.animator.WaitUntilComplete()
			}
			continue
		}
		if utf8.RuneCountInString(key) == 1 {
			runes := []rune(key)
			if !txkeys.IsAlnum(runes[0]) {
				key = txkeys.CharacterToKey(key)
			}
		}
		originalKey := key
		if replaced, ok := txkeys.ReplacedKeys[key]; ok {
			originalKey = replaced
		}
		var character *string
		if value, ok := txkeys.KeyToCharacter(originalKey); ok {
			copied := value
			character = &copied
		} else if utf8.RuneCountInString(key) == 1 {
			copied := key
			character = &copied
		}
		event := NewKey(key, character)
		event.SetSender(&a.MessagePump)
		if a.driver != nil {
			a.driver.SendMessage(event)
		} else {
			a.PostMessage(event)
		}
		_ = WaitForIdle(context.Background())
		if a.animator != nil {
			a.animator.WaitUntilComplete()
		}
		_ = WaitForIdle(context.Background())
	}
	return nil
}

// ---------------------------------------------------------------------------
// Pruning
// ---------------------------------------------------------------------------

// appPruneRegistry posts Prune messages and returns the registry keys of
// every node being pruned.
func appPruneRegistry(nodes []any) map[any]struct{} {
	pruning := map[any]struct{}{}
	for _, node := range nodes {
		dn := domNodeOf(node)
		if dn == nil {
			continue
		}
		dn.PostMessage(NewPrune())
		for _, child := range dn.WalkChildren(true, false) {
			pruning[appRegistryKey(child)] = struct{}{}
		}
	}
	return pruning
}

// appPruneResetFocus moves focus away from a focused widget that is being
// pruned.
func appPruneResetFocus(node any, pruning map[any]struct{}) {
	dn := domNodeOf(node)
	if dn == nil {
		return
	}
	screen := dn.Screen()
	if screen == nil {
		return
	}
	focused := appScreenFocused(screen)
	if focused == nil {
		return
	}
	if _, ok := pruning[appRegistryKey(focused)]; !ok {
		return
	}
	avoiding := make([]any, 0, len(pruning))
	for key := range pruning {
		avoiding = append(avoiding, key)
	}
	appScreenResetFocus(screen, focused, avoiding)
}

// appPruneRefreshParent refreshes the parent after pruning has completed.
func (a *App) appPruneRefreshParent(parentNode any) {
	if parentNode == nil {
		return
	}
	pdn := domNodeOf(parentNode)
	if pdn == nil {
		return
	}
	if screen := pdn.Screen(); screen != nil && appScreenIsRunning(screen) {
		a.updateMouseOver(screen)
	}
	if wd := appWidgetBase(parentNode); wd != nil {
		wd.Refresh(WithDOMRefreshLayout(true))
	} else {
		if w := widgetOf(parentNode); w != nil {
			w.Refresh(WithDOMRefreshLayout(true))
		}
	}
}

// appPruneTasks waits for each pruned node's task to finish.
func appPruneTasks(nodes []any) []txreactive.Awaitable {
	tasks := make([]txreactive.Awaitable, 0, len(nodes))
	for _, node := range nodes {
		dn := domNodeOf(node)
		if dn == nil {
			continue
		}
		task := dn.Task()
		if task == nil {
			continue
		}
		tasks = append(tasks, AwaitableFunc(func() error {
			select {
			case <-task:
			case <-time.After(5 * time.Second):
			}
			return nil
		}))
	}
	return tasks
}

// Prune prunes nodes from the DOM (Python's App._prune). parent is optional.
func (a *App) Prune(nodes []any, parent ...any) *AwaitRemove {
	if len(nodes) == 0 {
		return NewAwaitRemove(nil, nil)
	}
	pruning := appPruneRegistry(nodes)
	appPruneResetFocus(nodes[0], pruning)
	for key := range pruning {
		if dn := domNodeOf(key); dn != nil {
			dn.SetPruning(true)
		}
	}
	var parentNode any
	if len(parent) > 0 {
		parentNode = parent[0]
	}
	postMount := func() error {
		a.appPruneRefreshParent(parentNode)
		return nil
	}
	awaitComplete := NewAwaitRemove(appPruneTasks(nodes), postMount)
	a.CallNextErr(awaitComplete.Call)
	return awaitComplete
}

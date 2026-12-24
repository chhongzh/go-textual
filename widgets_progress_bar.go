package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// widgets_progress_bar.go is a faithful Go port of
// textual/widgets/_progress_bar.py (and the re-export shim
// textual/widgets/progress_bar.py).
//
// ProgressBar displays the progress of a task, optionally with a bar, a
// percentage and an ETA. The three parts are widgets:
//
//   - ProgressBarBar (Python's Bar, CSS type name "Bar") is the bar portion.
//   - PercentageStatus (a Label) shows the percentage.
//   - ETAStatus (a Label) shows the estimated time remaining.
//
// Go conventions used by this port:
//
//   - Python's optional numbers (float | None) are represented by the
//     comparable structs widgetOptFloat / widgetOptInt internally and exposed
//     as *float64 / *int from the public accessors.
//   - Reactive attributes are bound in the constructor and read/written with
//     accessors (e.g. Progress()/SetProgress, Total()/SetTotal,
//     Percentage()). The bound descriptors are available via the *Reactive
//     accessors for data binding.
//   - Python's UNUSED sentinel in ProgressBar.update is represented by the
//     functional options ProgressBarUpdateOption.
//   - Python's clock objects are accepted as any; *Clock and *MockClock are
//     cloned like their Python counterparts.

import (
	"fmt"
	"math"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Clocks
// ---------------------------------------------------------------------------

// progressClock is the clock interface needed by the progress bar widgets. Both
// *Clock and *MockClock implement it.
type progressClock interface {
	Time() float64
	Reset()
}

// cloneProgressClock clones a clock like Python's Clock.clone / MockClock.clone.
func cloneProgressClock(clock any) progressClock {
	switch typed := clock.(type) {
	case nil:
		return nil
	case *Clock:
		if typed == nil {
			return nil
		}
		return typed.Clone()
	case *MockClock:
		if typed == nil {
			return nil
		}
		return typed.Clone()
	case progressClock:
		return typed
	}
	return nil
}

// progressClockOrDefault returns a new clock if clock is nil, otherwise a clone
// of clock (Python's `(clock or Clock()).clone()`).
func progressClockOrDefault(clock any) progressClock {
	if clock == nil {
		return NewClock()
	}
	if cloned := cloneProgressClock(clock); cloned != nil {
		return cloned
	}
	return NewClock()
}

// widgetAnimationLevel returns the app's animation level for app (which may be
// an AppHost wrapping a user App type). It defaults to full.
func widgetAnimationLevel(app any) txcontracts.AnimationLevel {
	if app == nil {
		return txcontracts.AnimationLevelFull
	}
	if provider, ok := app.(interface {
		AnimationLevel() txcontracts.AnimationLevel
	}); ok {
		return provider.AnimationLevel()
	}
	if provider, ok := app.(interface{ AnimationLevel() string }); ok {
		return txcontracts.AnimationLevel(provider.AnimationLevel())
	}
	return txcontracts.AnimationLevelFull
}

// ---------------------------------------------------------------------------
// ProgressBarBar (Python's Bar)
// ---------------------------------------------------------------------------

// ProgressBarBarDefaultCSS is the DEFAULT_CSS of Python's Bar widget.
const ProgressBarBarDefaultCSS = `
    Bar {
        width: 32;
        height: 1;

        &> .bar--bar {
            color: $primary;
            background: $surface;
        }
        &> .bar--indeterminate {
            color: $error;
            background: $surface;
        }
        &> .bar--complete {
            color: $success;
            background: $surface;
        }
    }
    `

// progressBarBarComponentClasses is the COMPONENT_CLASSES of Python's Bar.
func progressBarBarComponentClasses() []string {
	return []string{"bar--bar", "bar--complete", "bar--indeterminate"}
}

func init() {
	css := ProgressBarBarDefaultCSS
	canFocus := false
	RegisterWidgetClass(&ProgressBarBar{}, WidgetClassConfig{
		DefaultCSS:       &css,
		CanFocus:         &canFocus,
		ComponentClasses: progressBarBarComponentClasses(),
	})
}

// progressBarBarConfig holds the keyword arguments of Python's Bar.__init__.
type progressBarBarConfig struct {
	clock         any
	gradient      *txcolor.Gradient
	barRenderable func(...BarOption) *Bar
}

// ProgressBarBarOption configures a ProgressBarBar created with
// NewProgressBarBar.
type ProgressBarBarOption func(*progressBarBarConfig)

// WithProgressBarBarClock sets the clock used for the indeterminate animation.
func WithProgressBarBarClock(clock any) ProgressBarBarOption {
	return func(config *progressBarBarConfig) { config.clock = clock }
}

// WithProgressBarBarGradient sets the gradient of the bar.
func WithProgressBarBarGradient(gradient *txcolor.Gradient) ProgressBarBarOption {
	return func(config *progressBarBarConfig) { config.gradient = gradient }
}

// WithProgressBarBarRenderable sets the factory used to create the Bar
// renderable (Python's bar_renderable argument).
func WithProgressBarBarRenderable(factory func(...BarOption) *Bar) ProgressBarBarOption {
	return func(config *progressBarBarConfig) { config.barRenderable = factory }
}

// ProgressBarBar is the bar portion of a ProgressBar (Python's
// _progress_bar.Bar).
type ProgressBarBar struct {
	Widget

	// BarRenderable is the factory used to create the underlying Bar
	// renderable (Python's bar_renderable class attribute).
	BarRenderable func(...BarOption) *Bar

	clock  progressClock
	period float64

	percentageReactive *txreactive.Reactive[widgetOptFloat]
	gradientReactive   *txreactive.Reactive[*txcolor.Gradient]
}

// Init initializes the embedded ProgressBarBar for a type that embeds it
// (Python's Bar.__init__ hook for subclasses).
func (b *ProgressBarBar) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = b
	}
	b.initProgressBarBar(owner, widgetOptionsAny(options)...)
}

// NewProgressBarBar creates a bar widget.
func NewProgressBarBar(options ...any) *ProgressBarBar {
	bar := &ProgressBarBar{}
	bar.initProgressBarBar(bar, options...)
	return bar
}

// initProgressBarBar initialises a ProgressBarBar (or a type embedding it).
func (b *ProgressBarBar) initProgressBarBar(owner any, options ...any) {
	config := progressBarBarConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case ProgressBarBarOption:
			if value != nil {
				value(&config)
			}
		}
	}
	b.Widget.Init(owner, widgetOptions...)

	b.BarRenderable = config.barRenderable
	if b.BarRenderable == nil {
		b.BarRenderable = NewBar
	}
	b.clock = progressClockOrDefault(config.clock)

	b.percentageReactive = txreactive.NewReactive(widgetOptFloat{}, txreactive.WithReactiveInit(true))
	b.percentageReactive.PrivateValidate(b.validatePercentageValue)
	b.percentageReactive.PrivateWatch(func(oldValue, value widgetOptFloat) {
		b.dispatchWatchPercentage(oldValue, value)
	})
	b.gradientReactive = txreactive.NewReactive[*txcolor.Gradient](nil)
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = b.percentageReactive.Bind(host, "percentage")
		_ = b.gradientReactive.Bind(host, "gradient")
	}
	if config.gradient != nil {
		_ = b.SetGradient(config.gradient)
	}
}

// DOMCSSTypeName returns Python's class name ("Bar") used for CSS selectors.
func (b *ProgressBarBar) DOMCSSTypeName() string { return "Bar" }

// DOMDefaultCSS returns the DEFAULT_CSS of the bar.
func (b *ProgressBarBar) DOMDefaultCSS() string { return ProgressBarBarDefaultCSS }

// DOMCanFocus returns can_focus=False.
func (b *ProgressBarBar) DOMCanFocus() bool { return false }

// DOMComponentClasses returns the COMPONENT_CLASSES of the bar.
func (b *ProgressBarBar) DOMComponentClasses() []string { return progressBarBarComponentClasses() }

// Percentage returns the fraction of progress completed, or nil for an
// indeterminate bar (Python's percentage reactive).
func (b *ProgressBarBar) Percentage() *float64 {
	if b == nil || b.percentageReactive == nil {
		return nil
	}
	return b.percentageReactive.Get().pointer()
}

// SetPercentage sets the fraction of progress completed; nil makes the bar
// indeterminate.
func (b *ProgressBarBar) SetPercentage(percentage *float64) error {
	if b == nil || b.percentageReactive == nil {
		return nil
	}
	return b.percentageReactive.Set(widgetOptFloatOfPtr(percentage))
}

// PercentageReactive returns the bound percentage reactive descriptor.
func (b *ProgressBarBar) PercentageReactive() *txreactive.Reactive[widgetOptFloat] {
	return b.percentageReactive
}

// Gradient returns the optional gradient of the bar (Python's gradient
// reactive).
func (b *ProgressBarBar) Gradient() *txcolor.Gradient {
	if b == nil || b.gradientReactive == nil {
		return nil
	}
	return b.gradientReactive.Get()
}

// SetGradient sets the optional gradient of the bar.
func (b *ProgressBarBar) SetGradient(gradient *txcolor.Gradient) error {
	if b == nil || b.gradientReactive == nil {
		return nil
	}
	return b.gradientReactive.Set(gradient)
}

// GradientReactive returns the bound gradient reactive descriptor.
func (b *ProgressBarBar) GradientReactive() *txreactive.Reactive[*txcolor.Gradient] {
	return b.gradientReactive
}

// validatePercentageValue implements Python's Bar._validate_percentage.
func (b *ProgressBarBar) validatePercentageValue(percentage widgetOptFloat) widgetOptFloat {
	if !percentage.valid {
		return widgetOptFloat{}
	}
	width := b.Size().Width * 2
	if width == 0 {
		return percentage
	}
	value := math.Trunc(percentage.value*float64(width)) / float64(width)
	return widgetOptFloatOf(value)
}

// dispatchWatchPercentage calls a subclass WatchPercentage override when
// present, otherwise the base WatchPercentage.
func (b *ProgressBarBar) dispatchWatchPercentage(oldValue, value widgetOptFloat) {
	owner := b.outerSelf()
	if o, ok := owner.(interface{ WatchPercentage(*float64) }); ok {
		o.WatchPercentage(value.pointer())
		return
	}
	if o, ok := owner.(interface{ WatchPercentage(*float64, *float64) }); ok {
		o.WatchPercentage(oldValue.pointer(), value.pointer())
		return
	}
	b.WatchPercentage(value.pointer())
}

// WatchPercentage manages the timer that enables the indeterminate bar
// animation (Python's Bar.watch_percentage).
func (b *ProgressBarBar) WatchPercentage(percentage *float64) {
	if percentage != nil {
		b.SetAutoRefresh(nil)
	} else {
		interval := 1.0 / 15.0
		b.SetAutoRefresh(&interval)
	}
}

// Render renders the bar with the correct portion filled (Python's
// Bar.render).
func (b *ProgressBarBar) Render() any {
	percentage := b.Percentage()
	if percentage == nil {
		return b.RenderIndeterminate()
	}
	component := "bar--bar"
	if *percentage >= 1 {
		component = "bar--complete"
	}
	barStyle := b.GetComponentRichStyle(component, rich.NullStyle())
	width := float64(b.Size().Width)
	options := []BarOption{
		WithBarHighlightRange(0, width*(*percentage)),
		WithBarHighlightStyle(rich.StyleFromColor(barStyle.Color)),
		WithBarBackgroundStyle(rich.StyleFromColor(barStyle.Bgcolor)),
		WithBarGradient(b.Gradient()),
	}
	return b.newBarRenderable(options...)
}

// RenderIndeterminate renders a frame of the indeterminate progress bar
// animation (Python's Bar.render_indeterminate).
func (b *ProgressBarBar) RenderIndeterminate() any {
	width := b.Size().Width
	highlightedBarWidth := 0.25 * float64(width)
	// Width used to enable the visual effect of the bar going into the corners.
	totalImaginaryWidth := float64(width) + highlightedBarWidth
	var start, end float64
	if widgetAnimationLevel(b.App()) == txcontracts.AnimationLevelNone {
		start = 0
		end = float64(width)
	} else {
		const speed = 30.0 // Cells per second.
		if totalImaginaryWidth != 0 {
			clockTime := 0.0
			if b.clock != nil {
				clockTime = b.clock.Time()
			}
			start = math.Mod(speed*clockTime, 2*totalImaginaryWidth)
		} else {
			start = 0
		}
		if start > totalImaginaryWidth {
			// If the bar is to the right of its width, wrap it back from
			// right to left.
			start = 2*totalImaginaryWidth - start
		}
		start -= highlightedBarWidth
		end = start + highlightedBarWidth
	}
	barStyle := b.GetComponentRichStyle("bar--indeterminate", rich.NullStyle())
	return b.newBarRenderable(
		WithBarHighlightRange(math.Max(0, start), math.Min(end, float64(width))),
		WithBarHighlightStyle(rich.StyleFromColor(barStyle.Color)),
		WithBarBackgroundStyle(rich.StyleFromColor(barStyle.Bgcolor)),
	)
}

// newBarRenderable builds the underlying Bar renderable.
func (b *ProgressBarBar) newBarRenderable(options ...BarOption) *Bar {
	if b.BarRenderable != nil {
		return b.BarRenderable(options...)
	}
	return NewBar(options...)
}

// ---------------------------------------------------------------------------
// PercentageStatus
// ---------------------------------------------------------------------------

// PercentageStatusDefaultCSS is the DEFAULT_CSS of PercentageStatus.
const PercentageStatusDefaultCSS = `
    PercentageStatus {
        width: 5;
        content-align-horizontal: right;
    }
    `

func init() {
	css := PercentageStatusDefaultCSS
	RegisterWidgetClass(&PercentageStatus{}, WidgetClassConfig{DefaultCSS: &css})
}

// PercentageStatus is a label displaying the percentage of the progress bar
// (Python's PercentageStatus).
type PercentageStatus struct {
	Label

	percentageReactive *txreactive.Reactive[widgetOptFloat]
}

// Init initializes the embedded PercentageStatus for a type that embeds it
// (Python's PercentageStatus.__init__ hook for subclasses).
func (s *PercentageStatus) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.initPercentageStatus(owner, widgetOptionsAny(options)...)
}

// NewPercentageStatus creates a PercentageStatus label.
func NewPercentageStatus(options ...any) *PercentageStatus {
	status := &PercentageStatus{}
	status.initPercentageStatus(status, options...)
	return status
}

// initPercentageStatus initialises a PercentageStatus (or a type embedding it).
func (s *PercentageStatus) initPercentageStatus(owner any, options ...any) {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	initStaticWidget(owner, &s.Label.Static, "", staticConfig{}, widgetOptions)
	s.percentageReactive = txreactive.NewReactive(widgetOptFloat{}, txreactive.WithReactiveInit(true))
	s.percentageReactive.PrivateValidate(s.ValidatePercentage)
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = s.percentageReactive.Bind(host, "percentage")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (s *PercentageStatus) DOMCSSTypeName() string { return "PercentageStatus" }

// DOMDefaultCSS returns the DEFAULT_CSS of PercentageStatus.
func (s *PercentageStatus) DOMDefaultCSS() string { return PercentageStatusDefaultCSS }

// ValidatePercentage rounds a fraction to a whole percentage (Python's
// PercentageStatus._validate_percentage).
func (s *PercentageStatus) ValidatePercentage(percentage widgetOptFloat) widgetOptFloat {
	if !percentage.valid {
		return widgetOptFloat{}
	}
	// Python's round uses banker's rounding.
	return widgetOptFloatOf(math.RoundToEven(percentage.value * 100))
}

// Percentage returns the whole percentage, or nil (Python's percentage
// reactive).
func (s *PercentageStatus) Percentage() *int {
	if s == nil || s.percentageReactive == nil {
		return nil
	}
	value := s.percentageReactive.Get()
	if !value.valid {
		return nil
	}
	rounded := int(value.value)
	return &rounded
}

// SetPercentage sets the percentage from a fraction in the range 0 to 1 (or
// nil). The value is rounded by ValidatePercentage.
func (s *PercentageStatus) SetPercentage(percentage *float64) error {
	if s == nil || s.percentageReactive == nil {
		return nil
	}
	return s.percentageReactive.Set(widgetOptFloatOfPtr(percentage))
}

// PercentageReactive returns the bound percentage reactive descriptor.
func (s *PercentageStatus) PercentageReactive() *txreactive.Reactive[widgetOptFloat] {
	return s.percentageReactive
}

// Render renders the percentage status (Python's PercentageStatus.render).
func (s *PercentageStatus) Render() any {
	percentage := s.Percentage()
	if percentage == nil {
		return "--%"
	}
	return fmt.Sprintf("%d%%", *percentage)
}

// ---------------------------------------------------------------------------
// ETAStatus
// ---------------------------------------------------------------------------

// ETAStatusDefaultCSS is the DEFAULT_CSS of ETAStatus.
const ETAStatusDefaultCSS = `
    ETAStatus {
        width: 9;
        content-align-horizontal: right;
    }
    `

func init() {
	css := ETAStatusDefaultCSS
	RegisterWidgetClass(&ETAStatus{}, WidgetClassConfig{DefaultCSS: &css})
}

// ETAStatus is a label displaying the estimated time until completion of the
// progress bar (Python's ETAStatus).
type ETAStatus struct {
	Label

	etaReactive *txreactive.Reactive[widgetOptFloat]
}

// Init initializes the embedded ETAStatus for a type that embeds it (Python's
// ETAStatus.__init__ hook for subclasses).
func (s *ETAStatus) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.initETAStatus(owner, widgetOptionsAny(options)...)
}

// NewETAStatus creates an ETAStatus label.
func NewETAStatus(options ...any) *ETAStatus {
	status := &ETAStatus{}
	status.initETAStatus(status, options...)
	return status
}

// initETAStatus initialises an ETAStatus (or a type embedding it).
func (s *ETAStatus) initETAStatus(owner any, options ...any) {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	initStaticWidget(owner, &s.Label.Static, "", staticConfig{}, widgetOptions)
	s.etaReactive = txreactive.NewReactive(widgetOptFloat{}, txreactive.WithReactiveInit(true))
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = s.etaReactive.Bind(host, "eta")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (s *ETAStatus) DOMCSSTypeName() string { return "ETAStatus" }

// DOMDefaultCSS returns the DEFAULT_CSS of ETAStatus.
func (s *ETAStatus) DOMDefaultCSS() string { return ETAStatusDefaultCSS }

// ETA returns the estimated number of seconds till completion, or nil
// (Python's eta reactive).
func (s *ETAStatus) ETA() *float64 {
	if s == nil || s.etaReactive == nil {
		return nil
	}
	return s.etaReactive.Get().pointer()
}

// SetETA sets the estimated number of seconds till completion.
func (s *ETAStatus) SetETA(eta *float64) error {
	if s == nil || s.etaReactive == nil {
		return nil
	}
	return s.etaReactive.Set(widgetOptFloatOfPtr(eta))
}

// ETAReactive returns the bound eta reactive descriptor.
func (s *ETAStatus) ETAReactive() *txreactive.Reactive[widgetOptFloat] { return s.etaReactive }

// Render renders the ETA display (Python's ETAStatus.render).
func (s *ETAStatus) Render() any {
	eta := s.ETA()
	if eta == nil {
		return "--:--:--"
	}
	rounded := int(math.RoundToEven(*eta))
	minutes, seconds := rounded/60, rounded%60
	hours, minutes := minutes/60, minutes%60
	if hours > 999999 {
		return "+999999h"
	} else if hours > 99 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

// ---------------------------------------------------------------------------
// ProgressBar
// ---------------------------------------------------------------------------

// ProgressBarDefaultCSS is the DEFAULT_CSS of ProgressBar.
const ProgressBarDefaultCSS = `
    ProgressBar {
        width: auto;
        height: 1;
        layout: horizontal;
    }
    `

func init() {
	css := ProgressBarDefaultCSS
	canFocus := false
	RegisterWidgetClass(&ProgressBar{}, WidgetClassConfig{
		DefaultCSS: &css,
		CanFocus:   &canFocus,
	})
}

// progressBarConfig holds the keyword arguments of ProgressBar.__init__.
type progressBarConfig struct {
	total          *float64
	showBar        bool
	showPercentage bool
	showEta        bool
	clock          any
	gradient       *txcolor.Gradient
	barRenderable  func(...BarOption) *Bar
}

// ProgressBarOption configures a ProgressBar created with NewProgressBar.
type ProgressBarOption func(*progressBarConfig)

// WithProgressBarTotal sets the initial total number of steps.
func WithProgressBarTotal(total float64) ProgressBarOption {
	return func(config *progressBarConfig) {
		value := total
		config.total = &value
	}
}

// WithProgressBarShowBar sets whether the bar portion is shown.
func WithProgressBarShowBar(show bool) ProgressBarOption {
	return func(config *progressBarConfig) { config.showBar = show }
}

// WithProgressBarShowPercentage sets whether the percentage is shown.
func WithProgressBarShowPercentage(show bool) ProgressBarOption {
	return func(config *progressBarConfig) { config.showPercentage = show }
}

// WithProgressBarShowETA sets whether the ETA is shown.
func WithProgressBarShowETA(show bool) ProgressBarOption {
	return func(config *progressBarConfig) { config.showEta = show }
}

// WithProgressBarClock sets the clock (a *Clock, *MockClock or compatible
// value).
func WithProgressBarClock(clock any) ProgressBarOption {
	return func(config *progressBarConfig) { config.clock = clock }
}

// WithProgressBarGradient sets the optional gradient.
func WithProgressBarGradient(gradient *txcolor.Gradient) ProgressBarOption {
	return func(config *progressBarConfig) { config.gradient = gradient }
}

// WithProgressBarRenderable sets the factory used to create the Bar
// renderable of the bar portion.
func WithProgressBarRenderable(factory func(...BarOption) *Bar) ProgressBarOption {
	return func(config *progressBarConfig) { config.barRenderable = factory }
}

// progressBarUpdateConfig holds the keyword arguments of ProgressBar.update;
// the _Set flags distinguish an omitted argument from a provided one
// (Python's UNUSED sentinel).
type progressBarUpdateConfig struct {
	totalSet    bool
	total       widgetOptFloat
	progressSet bool
	progress    float64
	advanceSet  bool
	advance     float64
}

// ProgressBarUpdateOption configures ProgressBar.Update.
type ProgressBarUpdateOption func(*progressBarUpdateConfig)

// WithProgressBarUpdateTotal sets the total number of steps (nil clears it and
// makes the bar indeterminate).
func WithProgressBarUpdateTotal(total *float64) ProgressBarUpdateOption {
	return func(config *progressBarUpdateConfig) {
		config.totalSet = true
		config.total = widgetOptFloatOfPtr(total)
	}
}

// WithProgressBarUpdateProgress sets the progress to the given number of
// steps.
func WithProgressBarUpdateProgress(progress float64) ProgressBarUpdateOption {
	return func(config *progressBarUpdateConfig) {
		config.progressSet = true
		config.progress = progress
	}
}

// WithProgressBarUpdateAdvance advances the progress by the given number of
// steps.
func WithProgressBarUpdateAdvance(advance float64) ProgressBarUpdateOption {
	return func(config *progressBarUpdateConfig) {
		config.advanceSet = true
		config.advance = advance
	}
}

// ProgressBar is a progress bar widget (Python's ProgressBar).
type ProgressBar struct {
	Widget

	// ShowBar reports whether the bar portion is displayed.
	ShowBar bool
	// ShowPercentage reports whether the percentage status is displayed.
	ShowPercentage bool
	// ShowETA reports whether the ETA status is displayed.
	ShowETA bool

	// BarRenderable is the factory used to create the Bar renderable
	// (Python's BAR_RENDERABLE).
	BarRenderable func(...BarOption) *Bar

	clock progressClock
	eta   *ETA

	progressReactive   *txreactive.Reactive[float64]
	totalReactive      *txreactive.Reactive[widgetOptFloat]
	percentageReactive *txreactive.Reactive[widgetOptFloat]
	displayEtaReactive *txreactive.Reactive[widgetOptInt]
	gradientReactive   *txreactive.Reactive[*txcolor.Gradient]

	barWidget        *ProgressBarBar
	percentageWidget *PercentageStatus
	etaWidget        *ETAStatus
}

// Init initializes the embedded ProgressBar for a type that embeds it
// (Python's ProgressBar.__init__ hook for subclasses).
func (p *ProgressBar) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = p
	}
	p.initProgressBar(owner, widgetOptionsAny(options)...)
}

// NewProgressBar creates a progress bar widget.
//
// Options may be ProgressBarOption values, WidgetOption values, or a
// positional numeric initial total (float64, float32, int or *float64).
func NewProgressBar(options ...any) *ProgressBar {
	bar := &ProgressBar{}
	bar.initProgressBar(bar, options...)
	return bar
}

// initProgressBar initialises a ProgressBar (or a type embedding it).
func (p *ProgressBar) initProgressBar(owner any, options ...any) {
	config := progressBarConfig{
		showBar:        true,
		showPercentage: true,
		showEta:        true,
	}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case ProgressBarOption:
			if value != nil {
				value(&config)
			}
		case float64:
			total := value
			config.total = &total
		case float32:
			total := float64(value)
			config.total = &total
		case int:
			total := float64(value)
			config.total = &total
		case *float64:
			config.total = cloneFloatPointer(value)
		}
	}
	p.Widget.Init(owner, widgetOptions...)

	p.ShowBar = config.showBar
	p.ShowPercentage = config.showPercentage
	p.ShowETA = config.showEta
	// Python: self._clock = clock or Clock() (the ProgressBar uses the
	// supplied clock directly; Bar clones it in its own constructor).
	switch clock := config.clock.(type) {
	case nil:
		p.clock = NewClock()
	case *Clock:
		if clock == nil {
			p.clock = NewClock()
		} else {
			p.clock = clock
		}
	case *MockClock:
		if clock == nil {
			p.clock = NewClock()
		} else {
			p.clock = clock
		}
	case progressClock:
		p.clock = clock
	default:
		p.clock = NewClock()
	}
	p.eta = NewETA()
	p.BarRenderable = config.barRenderable
	if p.BarRenderable == nil {
		p.BarRenderable = NewBar
	}

	p.progressReactive = txreactive.NewReactive(0.0, txreactive.WithReactiveInit(true))
	p.progressReactive.PrivateWatch(func(oldValue, value float64) {
		p.dispatchWatchProgress(oldValue, value)
	})
	p.totalReactive = txreactive.NewReactive(widgetOptFloat{}, txreactive.WithReactiveInit(true))
	p.totalReactive.PrivateValidate(p.dispatchValidateTotal)
	p.totalReactive.PrivateWatch(func(oldValue, value widgetOptFloat) {
		p.dispatchWatchTotal(oldValue, value)
	})
	p.percentageReactive = txreactive.NewReactive(widgetOptFloat{}, txreactive.WithReactiveInit(true))
	p.displayEtaReactive = txreactive.NewReactive(widgetOptInt{}, txreactive.WithReactiveInit(true))
	p.displayEtaReactive.PrivateWatch(func(value widgetOptInt) {
		p.syncEtaChild()
	})
	p.gradientReactive = txreactive.NewReactive[*txcolor.Gradient](nil, txreactive.WithReactiveInit(true))
	p.gradientReactive.PrivateWatch(func(gradient *txcolor.Gradient) {
		p.syncGradientChild()
		if override, ok := p.outerSelf().(interface{ WatchGradient(*txcolor.Gradient) }); ok {
			override.WatchGradient(gradient)
		}
	})
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = p.progressReactive.Bind(host, "progress")
		_ = p.totalReactive.Bind(host, "total")
		_ = p.percentageReactive.Bind(host, "percentage")
		_ = p.percentageReactive.PrivateCompute(func() widgetOptFloat {
			return widgetOptFloatOfPtr(p.computePercentage())
		})
		_ = p.displayEtaReactive.Bind(host, "_display_eta")
		_ = p.gradientReactive.Bind(host, "gradient")
	}

	if config.total != nil {
		_ = p.SetTotal(config.total)
	}
	if config.gradient != nil {
		_ = p.SetGradient(config.gradient)
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (p *ProgressBar) DOMCSSTypeName() string { return "ProgressBar" }

// PostRegister defers the ProgressBar pump until the screen pump has
// processed its startup messages.
func (p *ProgressBar) PostRegister(app any) {
	p.Widget.PostRegister(app)
	_, _ = listViewPostRegisterMount(p, app)
}

// OnCompose composes and mounts the ProgressBar's children.
func (p *ProgressBar) OnCompose(event *Compose) {
	widgetComposeDirect(p, event)
}

// DOMDefaultCSS returns the DEFAULT_CSS of ProgressBar.
func (p *ProgressBar) DOMDefaultCSS() string { return ProgressBarDefaultCSS }

// DOMCanFocus returns can_focus=False.
func (p *ProgressBar) DOMCanFocus() bool { return false }

// Progress returns the progress so far in number of steps (Python's progress
// reactive).
func (p *ProgressBar) Progress() float64 {
	if p == nil || p.progressReactive == nil {
		return 0
	}
	return p.progressReactive.Get()
}

// SetProgress sets the progress so far in number of steps.
func (p *ProgressBar) SetProgress(progress float64) error {
	if p == nil || p.progressReactive == nil {
		return nil
	}
	return p.progressReactive.Set(progress)
}

// ProgressReactive returns the bound progress reactive descriptor.
func (p *ProgressBar) ProgressReactive() *txreactive.Reactive[float64] { return p.progressReactive }

// Total returns the total number of steps, or nil when unknown (Python's total
// reactive).
func (p *ProgressBar) Total() *float64 {
	if p == nil || p.totalReactive == nil {
		return nil
	}
	return p.totalReactive.Get().pointer()
}

// SetTotal sets the total number of steps (nil makes the bar indeterminate).
func (p *ProgressBar) SetTotal(total *float64) error {
	if p == nil || p.totalReactive == nil {
		return nil
	}
	return p.totalReactive.Set(widgetOptFloatOfPtr(total))
}

// TotalReactive returns the bound total reactive descriptor.
func (p *ProgressBar) TotalReactive() *txreactive.Reactive[widgetOptFloat] { return p.totalReactive }

// Percentage returns the fraction of progress completed, or nil if the total
// is not known (Python's percentage computed reactive).
func (p *ProgressBar) Percentage() *float64 {
	if p == nil || p.percentageReactive == nil {
		return nil
	}
	return p.percentageReactive.Get().pointer()
}

// PercentageReactive returns the bound percentage reactive descriptor.
func (p *ProgressBar) PercentageReactive() *txreactive.Reactive[widgetOptFloat] {
	return p.percentageReactive
}

// DisplayETA returns the displayed ETA in seconds, or nil (Python's
// _display_eta reactive).
func (p *ProgressBar) DisplayETA() *int {
	if p == nil || p.displayEtaReactive == nil {
		return nil
	}
	return p.displayEtaReactive.Get().pointer()
}

// Gradient returns the optional gradient (Python's gradient reactive).
func (p *ProgressBar) Gradient() *txcolor.Gradient {
	if p == nil || p.gradientReactive == nil {
		return nil
	}
	return p.gradientReactive.Get()
}

// SetGradient sets the optional gradient.
func (p *ProgressBar) SetGradient(gradient *txcolor.Gradient) error {
	if p == nil || p.gradientReactive == nil {
		return nil
	}
	return p.gradientReactive.Set(gradient)
}

// GradientReactive returns the bound gradient reactive descriptor.
func (p *ProgressBar) GradientReactive() *txreactive.Reactive[*txcolor.Gradient] {
	return p.gradientReactive
}

// ValidateTotal ensures the total is not negative (Python's
// ProgressBar._validate_total).
func (p *ProgressBar) ValidateTotal(total *float64) *float64 {
	if total == nil {
		return nil
	}
	value := *total
	if value < 0 {
		value = 0
	}
	return &value
}

// dispatchValidateTotal applies a subclass ValidateTotal override when present,
// otherwise the base ValidateTotal.
func (p *ProgressBar) dispatchValidateTotal(value widgetOptFloat) widgetOptFloat {
	total := value.pointer()
	if override, ok := p.outerSelf().(interface{ ValidateTotal(*float64) *float64 }); ok {
		return widgetOptFloatOfPtr(override.ValidateTotal(total))
	}
	return widgetOptFloatOfPtr(p.ValidateTotal(total))
}

// dispatchWatchTotal calls a subclass WatchTotal override when present,
// otherwise the base WatchTotal.
func (p *ProgressBar) dispatchWatchTotal(oldValue, value widgetOptFloat) {
	oldTotal := oldValue.pointer()
	newTotal := value.pointer()
	owner := p.outerSelf()
	if o, ok := owner.(interface{ WatchTotal(*float64) }); ok {
		o.WatchTotal(newTotal)
		return
	}
	if o, ok := owner.(interface{ WatchTotal(*float64, *float64) }); ok {
		o.WatchTotal(oldTotal, newTotal)
		return
	}
	p.WatchTotal(oldTotal, newTotal)
}

// WatchTotal updates the progress bar when the total changes (Python's
// ProgressBar._watch_total).
func (p *ProgressBar) WatchTotal(oldTotal, total *float64) {
	p.Update(WithProgressBarUpdateTotal(total))
}

// dispatchWatchProgress calls a subclass WatchProgress override when present,
// otherwise the base WatchProgress.
func (p *ProgressBar) dispatchWatchProgress(oldValue, value float64) {
	owner := p.outerSelf()
	if o, ok := owner.(interface{ WatchProgress(float64) }); ok {
		o.WatchProgress(value)
		return
	}
	if o, ok := owner.(interface{ WatchProgress(float64, float64) }); ok {
		o.WatchProgress(oldValue, value)
		return
	}
	p.WatchProgress(oldValue, value)
}

// WatchProgress updates the progress bar when progress changes (Python's
// ProgressBar._watch_progress).
func (p *ProgressBar) WatchProgress(oldProgress, progress float64) {
	p.Update(WithProgressBarUpdateProgress(progress))
}

// ComputePercentage computes the percentage of progress completed (Python's
// ProgressBar._compute_percentage). It reports 1 if the total is zero, and nil
// when the total is unknown.
func (p *ProgressBar) ComputePercentage() *float64 {
	total := p.totalReactive.Get()
	if total.valid {
		if total.value != 0 {
			value := p.progressReactive.Get() / total.value
			if value < 0 {
				value = 0
			} else if value > 1 {
				value = 1
			}
			return &value
		}
		one := 1.0
		return &one
	}
	return nil
}

// computePercentage calls a subclass ComputePercentage override when present,
// otherwise the base ComputePercentage.
func (p *ProgressBar) computePercentage() *float64 {
	if override, ok := p.outerSelf().(interface{ ComputePercentage() *float64 }); ok {
		return override.ComputePercentage()
	}
	return p.ComputePercentage()
}

// Compose yields the child widgets of the progress bar (Python's compose).
func (p *ProgressBar) Compose() []any {
	p.barWidget = nil
	p.percentageWidget = nil
	p.etaWidget = nil

	children := make([]any, 0, 3)
	percentage := p.Percentage()

	if p.ShowBar {
		options := []any{
			WithID("bar"),
			WithProgressBarBarClock(p.clock),
			WithProgressBarBarRenderable(p.BarRenderable),
		}
		if gradient := p.Gradient(); gradient != nil {
			options = append(options, WithProgressBarBarGradient(gradient))
		}
		bar := NewProgressBarBar(options...)
		_ = bar.SetPercentage(percentage)
		p.barWidget = bar
		children = append(children, bar)
	}
	if p.ShowPercentage {
		status := NewPercentageStatus(WithID("percentage"))
		_ = status.SetPercentage(percentage)
		p.percentageWidget = status
		children = append(children, status)
	}
	if p.ShowETA {
		eta := NewETAStatus(WithID("eta"))
		if displayEta := p.DisplayETA(); displayEta != nil {
			value := float64(*displayEta)
			_ = eta.SetETA(&value)
		}
		p.etaWidget = eta
		children = append(children, eta)
	}
	return children
}

// OnMount updates the progress bar and starts the ETA timer (Python's
// ProgressBar.on_mount).
func (p *ProgressBar) OnMount(event *Mount) {
	p.Update()
	p.SetInterval(1, func() { p.Update() }, WithTimerName("ProgressBar ETA"))
	if p.clock != nil {
		p.clock.Reset()
	}
}

// Advance advances the progress of the progress bar by the given amount,
// defaulting to 1 (Python's ProgressBar.advance).
func (p *ProgressBar) Advance(advance ...float64) {
	value := 1.0
	if len(advance) > 0 {
		value = advance[0]
	}
	p.Update(WithProgressBarUpdateAdvance(value))
}

// Update updates the progress bar with the given options (Python's
// ProgressBar.update).
func (p *ProgressBar) Update(options ...ProgressBarUpdateOption) {
	config := progressBarUpdateConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	currentTime := 0.0
	if p.clock != nil {
		currentTime = p.clock.Time()
	}
	if config.totalSet {
		currentTotal := p.totalReactive.Get()
		if !config.total.valid || !currentTotal.valid || config.total.value != currentTotal.value {
			p.eta.Reset()
		}
		_ = p.totalReactive.Set(config.total)
	}

	addSample := func() {
		total := p.totalReactive.Get()
		if total.valid && total.value != 0 {
			p.eta.AddSample(currentTime, p.progressReactive.Get()/total.value)
		}
	}

	if config.progressSet {
		_ = p.SetProgress(config.progress)
		addSample()
	}
	if config.advanceSet {
		_ = p.SetProgress(p.Progress() + config.advance)
		addSample()
	}

	var display widgetOptInt
	if total := p.totalReactive.Get(); total.valid {
		if eta, ok := p.eta.GetETA(currentTime); ok {
			display = widgetOptIntOf(eta)
		}
	}
	_ = p.displayEtaReactive.Set(display)

	p.syncChildren()
}

// syncChildren pushes percentage, ETA and gradient to the composed children
// (the Go equivalent of the data_bind connections in Python's compose).
func (p *ProgressBar) syncChildren() {
	percentage := p.Percentage()
	if p.barWidget != nil {
		_ = p.barWidget.SetPercentage(percentage)
	}
	if p.percentageWidget != nil {
		_ = p.percentageWidget.SetPercentage(percentage)
	}
	p.syncEtaChild()
}

// syncEtaChild pushes the displayed ETA to the ETAStatus child.
func (p *ProgressBar) syncEtaChild() {
	if p.etaWidget == nil {
		return
	}
	if eta := p.DisplayETA(); eta != nil {
		value := float64(*eta)
		_ = p.etaWidget.SetETA(&value)
	} else {
		_ = p.etaWidget.SetETA(nil)
	}
}

// syncGradientChild pushes the gradient to the bar child.
func (p *ProgressBar) syncGradientChild() {
	if p.barWidget == nil {
		return
	}
	_ = p.barWidget.SetGradient(p.Gradient())
}

// OnCompose composes and mounts any children of the ProgressBarBar.
func (b *ProgressBarBar) OnCompose(event *Compose) { widgetComposeDirect(b, event) }

// OnCompose composes and mounts any children of the PercentageStatus.
func (p *PercentageStatus) OnCompose(event *Compose) { widgetComposeDirect(p, event) }

// OnCompose composes and mounts any children of the ETAStatus.
func (e *ETAStatus) OnCompose(event *Compose) { widgetComposeDirect(e, event) }

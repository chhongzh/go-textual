package textual

import (
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textual/color"
	txcontracts "github.com/chhongzh/go-textual/contracts"
)

// loadingIndicatorDefaultCSS is LoadingIndicator's DEFAULT_CSS (Python:
// LoadingIndicator.DEFAULT_CSS).
const loadingIndicatorDefaultCSS = `
    LoadingIndicator {
        width: 100%;
        height: 100%;
        min-height: 1;
        content-align: center middle;
        color: $primary;
        text-style: not reverse;
    }
    LoadingIndicator.-textual-loading-indicator {
        layer: _loading;
        background: $boost;
        dock: top;
    }
    `

// LoadingIndicator is a widget which displays an animated loading indicator
// (Python's LoadingIndicator).
type LoadingIndicator struct {
	Widget

	startTime float64
}

// Init initializes the embedded LoadingIndicator for a type that embeds it
// (Python's LoadingIndicator.__init__ hook for subclasses).
func (l *LoadingIndicator) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	l.Widget.Init(owner, options...)
}

// NewLoadingIndicator creates a LoadingIndicator.
//
// Options may be WidgetOption values (name, id, classes, disabled).
func NewLoadingIndicator(options ...any) *LoadingIndicator {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	indicator := &LoadingIndicator{}
	indicator.Widget.Init(indicator, widgetOptions...)
	return indicator
}

// StartTime returns the time the indicator was mounted, in seconds on the
// package clock (Python's `_start_time`, a Unix timestamp).
func (l *LoadingIndicator) StartTime() float64 { return l.startTime }

// SetStartTime sets the start time (useful for tests).
func (l *LoadingIndicator) SetStartTime(startTime float64) { l.startTime = startTime }

// OnMount records the start time and schedules an automatic refresh at 16fps
// (Python's _on_mount).
func (l *LoadingIndicator) OnMount(_ *Mount) {
	l.startTime = GetTime()
	interval := 1.0 / 16.0
	l.SetAutoRefresh(&interval)
}

// OnEvent prevents all input events from bubbling, thus disabling widgets in a
// loading state (Python's `@on(InputEvent) def on_input`).
func (l *LoadingIndicator) OnEvent(event MessageItem) error {
	if event != nil && event.IsInputEvent() {
		event.MessageBase().Stop()
		event.MessageBase().PreventDefault()
		return nil
	}
	return l.Widget.OnEvent(event)
}

// Render renders the animated indicator (Python's LoadingIndicator.render).
func (l *LoadingIndicator) Render() any {
	if animatorAppAnimationLevel(l.App()) == txcontracts.AnimationLevelNone {
		return richcore.NewText("Loading...")
	}
	elapsed := GetTime() - l.startTime
	const speed = 0.8
	const dot = "\u25cf"
	_, _, background, color := l.Colors()

	gradient, err := txcolor.NewGradient([]txcolor.GradientStop{
		{Position: 0.0, Color: background.Blend(color, 0.1)},
		{Position: 0.7, Color: color},
		{Position: 1.0, Color: color.Lighten(0.1)},
	})
	if err != nil {
		return richcore.NewText("Loading...")
	}

	indicator := richcore.NewText("")
	for dotNumber := 0; dotNumber < 5; dotNumber++ {
		blend := txcolor.ColorPyMod(elapsed*speed-float64(dotNumber)/8, 1)
		dotColor := gradient.GetColor((1 - blend) * (1 - blend))
		style := richstyle.StyleFromColor(richColorFromTextual(dotColor))
		indicator.Append(dot+" ", style)
	}
	indicator.RStrip()
	return indicator
}

func builtinWidgetConfigLoadingIndicator() *WidgetClassConfig {
	css := loadingIndicatorDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigLoadingIndicator() *DOMNodeClassConfig {
	css := loadingIndicatorDefaultCSS
	return &DOMNodeClassConfig{DefaultCSS: &css}
}

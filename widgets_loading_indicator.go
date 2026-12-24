package textual

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// widgets_loading_indicator.go is a faithful Go port of
// textual/widgets/_loading_indicator.py (and the re-export shim
// textual/widgets/loading_indicator.py).
//
// LoadingIndicator displays an animated loading indicator: five dots whose
// brightness gradient rotates over time. While it is mounted it captures all
// input events so that widgets underneath a loading widget are disabled.
//
// The Python widget uses the `@on(InputEvent)` decorator to catch every
// InputEvent subclass. Go's message pump dispatches handlers by message type
// name (Key -> OnKey, ...), so this port overrides OnEvent instead and stops
// and prevents default for any event whose IsInputEvent is true. That has the
// same effect: the event goes no further and nothing beneath the indicator
// receives it.

import (
	"math"

	rich "github.com/chhongzh/go-rich"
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

func init() {
	css := loadingIndicatorDefaultCSS
	RegisterWidgetClass(&LoadingIndicator{}, WidgetClassConfig{DefaultCSS: &css})
	RegisterDOMNodeClass(&LoadingIndicator{}, DOMNodeClassConfig{DefaultCSS: &css})
}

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
func (l *LoadingIndicator) OnMount(event *Mount) {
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
		return rich.NewText("Loading...")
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
		return rich.NewText("Loading...")
	}

	indicator := rich.NewText("")
	for dotNumber := 0; dotNumber < 5; dotNumber++ {
		blend := txcolor.ColorPyMod(elapsed*speed-float64(dotNumber)/8, 1)
		dotColor := gradient.GetColor(math.Pow(1-blend, 2))
		style := rich.StyleFromColor(richColorFromTextual(dotColor))
		indicator.Append(dot+" ", style)
	}
	indicator.RStrip()
	return indicator
}

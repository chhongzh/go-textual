// Port of ref/textual/examples/merlin.py
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strconv"
	"time"

	textual "github.com/chhongzh/go-textualize"
	txcolor "github.com/chhongzh/go-textualize/color"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// merlinColors is a nice rainbow of colors (Python: COLORS).
var merlinColors = []string{
	"#881177",
	"#aa3355",
	"#cc6666",
	"#ee9944",
	"#eedd00",
	"#99dd55",
	"#44dd88",
	"#22ccbb",
	"#00bbcc",
	"#0099cc",
	"#3366bb",
	"#663399",
}

// merlinToggles maps a switch number on to other switch numbers, which should
// be toggled (Python: TOGGLES).
var merlinToggles = map[int][]int{
	1: {2, 4, 5},
	2: {1, 3},
	3: {2, 5, 6},
	4: {1, 7},
	5: {2, 4, 6, 8},
	6: {3, 9},
	7: {4, 5, 8},
	8: {7, 9},
	9: {5, 6, 8},
}

// labelSwitchDefaultCSS is LabelSwitch.DEFAULT_CSS.
const labelSwitchDefaultCSS = `
    LabelSwitch Label {
        text-align: center;
        width: 1fr;
        text-style: bold;
    }

    LabelSwitch Label#label-5 {
        color: $text-disabled;
    }
    `

// LabelSwitch is a switch with a numeric label (Python: LabelSwitch).
type LabelSwitch struct {
	textual.Widget
	switchNo int
}

// NewLabelSwitch creates a LabelSwitch for switchNo.
func NewLabelSwitch(switchNo int) *LabelSwitch {
	labelSwitch := &LabelSwitch{switchNo: switchNo}
	labelSwitch.Init(labelSwitch)
	return labelSwitch
}

// DOMDefaultCSS returns the DEFAULT_CSS of LabelSwitch.
func (l *LabelSwitch) DOMDefaultCSS() string { return labelSwitchDefaultCSS }

// Compose composes the label and a switch (Python: compose).
func (l *LabelSwitch) Compose() []any {
	return []any{
		textual.NewLabel(strconv.Itoa(l.switchNo), textual.WithID(fmt.Sprintf("label-%d", l.switchNo))),
		textual.NewSwitch(
			textual.WithID(fmt.Sprintf("switch-%d", l.switchNo)),
			textual.WithName(strconv.Itoa(l.switchNo)),
		),
	}
}

// timerDefaultCSS is Timer.DEFAULT_CSS.
//
// Note: a Go subclass's CSS type names include the Go struct name of its
// embedded base ("DigitsWidget") rather than the base's CSS type name
// ("Digits"), so Digits' DEFAULT_CSS rules (height: auto; box-sizing:
// border-box) do not cascade to the Timer subclass. Those inherited
// declarations are repeated here so the effective styles match Python.
const timerDefaultCSS = `
    Timer {
        text-align: center;
        width: auto;
        height: auto;
        box-sizing: border-box;
        margin: 2 8;
        color: $warning;
        &:light {
            color: $secondary;
        }
    }
    `

// TimerWidget displays a timer that stops when you win (Python: Timer, a
// Digits subclass). It is named TimerWidget because the package already
// defines textual.Timer (the timer.go Timer class).
type TimerWidget struct {
	textual.DigitsWidget
	startTime *txreactive.Reactive[float64]
	running   *txreactive.Reactive[bool]
}

// NewTimerWidget creates the timer Digits widget.
func NewTimerWidget() *TimerWidget {
	timer := &TimerWidget{}
	timer.Init(timer)
	timer.startTime = txreactive.NewVar(0.0)
	_ = timer.startTime.Bind(timer, "start_time")
	timer.running = txreactive.NewVar(true)
	_ = timer.running.Bind(timer, "running")
	return timer
}

// DOMCSSTypeName returns the CSS type name of the timer ("Timer", matching
// the Python class name).
func (t *TimerWidget) DOMCSSTypeName() string { return "Timer" }

// DOMDefaultCSS returns the DEFAULT_CSS of the timer.
func (t *TimerWidget) DOMDefaultCSS() string { return timerDefaultCSS }

// OnMount starts the timer on mount (Python: on_mount).
func (t *TimerWidget) OnMount(_ *textual.Mount) {
	_ = t.startTime.Set(monotonicSeconds())
	t.SetInterval(1, t.Tick)
	t.Tick()
}

// Tick updates the clock (Python: tick).
func (t *TimerWidget) Tick() {
	if t.startTime.Get() == 0 || !t.running.Get() {
		return
	}
	elapsed := int(monotonicSeconds() - t.startTime.Get())
	t.Update(formatTimeDelta(elapsed))
}

// Running returns the running reactive value.
func (t *TimerWidget) Running() bool { return t.running.Get() }

// SetRunning sets the running reactive value (Python: timer.running = value).
func (t *TimerWidget) SetRunning(running bool) error { return t.running.Set(running) }

// monotonicSeconds is Python's time.monotonic.
func monotonicSeconds() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

// formatTimeDelta formats seconds like Python's str(timedelta(seconds=n)).
func formatTimeDelta(seconds int) string {
	days := seconds / 86400
	remainder := seconds - days*86400
	hours := remainder / 3600
	minutes := (remainder % 3600) / 60
	secs := remainder % 60
	clock := fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	if days == 0 {
		return clock
	}
	suffix := "days"
	if days == 1 || days == -1 {
		suffix = "day"
	}
	return fmt.Sprintf("%d %s, %s", days, suffix, clock)
}

// merlinCSS is MerlinApp.CSS.
const merlinCSS = `
    Screen {
        align: center middle;
    }

    Screen.-win {
        background: transparent;
    }

    Screen.-win Timer {
        color: $success;
    }

    Grid {
        width: auto;
        height: auto;
        border: thick $border;
        padding: 1 2;
        grid-size: 3 3;
        grid-rows: auto;
        grid-columns: auto;
        grid-gutter: 1 1;
        background: $surface;
    }
    `

// MerlinApp is a simple reproduction of one game on the Merlin hand held
// console (Python: MerlinApp).
type MerlinApp struct {
	textual.App
}

// NewMerlinApp creates the Merlin app.
func NewMerlinApp() *MerlinApp {
	app := &MerlinApp{}
	app.Init(app, textual.WithAppCSS(merlinCSS))
	return app
}

// Render renders a gradient, when the background is transparent
// (Python: render).
func (a *MerlinApp) Render() any {
	stops := make([]txcolor.GradientStop, 0, len(merlinColors))
	last := float64(len(merlinColors) - 1)
	for i, color := range merlinColors {
		stop, err := txcolor.ParseGradientStop(float64(i)/last, color)
		if err != nil {
			continue
		}
		stops = append(stops, stop)
	}
	gradient, err := textual.NewLinearGradient(30.0, stops)
	if err != nil {
		return nil
	}
	return gradient
}

// Compose composes a timer, and a grid of 9 switches (Python: compose).
func (a *MerlinApp) Compose() []any {
	switches := make([]any, 0, 9)
	for _, switchNo := range []int{7, 8, 9, 4, 5, 6, 1, 2, 3} {
		switches = append(switches, NewLabelSwitch(switchNo))
	}
	// Python: with Grid(): for switch in (7, 8, 9, 4, 5, 6, 1, 2, 3): ...
	return []any{
		NewTimerWidget(),
		textual.ComposeWith(textual.NewGrid(), switches...),
	}
}

// OnMount randomizes the switches on startup (Python: on_mount).
func (a *MerlinApp) OnMount(_ *textual.Mount) {
	for switchNo := 1; switchNo <= 9; switchNo++ {
		if rand.Intn(2) == 1 { //nolint:gosec // game switch randomization does not need cryptographic randomness.
			if sw := a.switchWidget(switchNo); sw != nil {
				sw.Toggle()
			}
		}
	}
}

// switchWidget returns the Switch with the given number (query_one(f"#switch-{n}")).
func (a *MerlinApp) switchWidget(switchNo int) *textual.Switch {
	node, err := a.QueryOne(fmt.Sprintf("#switch-%d", switchNo), textual.QueryTypeOf[*textual.Switch]())
	if err != nil {
		return nil
	}
	sw, _ := node.(*textual.Switch)
	return sw
}

// checkWin checks for a win (Python: check_win).
func (a *MerlinApp) checkWin() bool {
	query, err := a.Query(textual.QueryTypeOf[*textual.Switch]())
	if err != nil {
		return false
	}
	onSwitches := map[int]struct{}{}
	for widget := range query.Results(textual.QueryTypeOf[*textual.Switch]()) {
		sw, ok := widget.(*textual.Switch)
		if !ok || sw == nil || !sw.Value() {
			continue
		}
		number, err := strconv.Atoi(sw.Name())
		if err != nil {
			number = 0
		}
		onSwitches[number] = struct{}{}
	}
	want := map[int]struct{}{1: {}, 2: {}, 3: {}, 4: {}, 6: {}, 7: {}, 8: {}, 9: {}}
	if len(onSwitches) != len(want) {
		return false
	}
	for number := range want {
		if _, ok := onSwitches[number]; !ok {
			return false
		}
	}
	return true
}

// OnSwitchChanged is called when a switch is toggled (Python: on_switch_changed).
func (a *MerlinApp) OnSwitchChanged(event *textual.SwitchChanged) {
	if event == nil || event.Switch == nil {
		return
	}
	// The switch that was pressed.
	switchNo, err := strconv.Atoi(event.Switch.Name())
	if err != nil {
		switchNo = 0
	}
	// Also toggle corresponding switches.
	restore := a.Prevent(reflect.TypeOf(&textual.SwitchChanged{}))
	for _, toggleNo := range merlinToggles[switchNo] {
		if sw := a.switchWidget(toggleNo); sw != nil {
			sw.Toggle()
		}
	}
	restore()
	// Check the win.
	if a.checkWin() {
		if screen, ok := a.Screen().(interface{ AddClass(...string) error }); ok {
			_ = screen.AddClass("-win")
		}
		// Python: self.query_one(Timer).running = False. The Go type is
		// TimerWidget but its CSS type name (Python class name) is "Timer".
		if node, err := a.QueryOne("Timer", textual.QueryTypeOf[*TimerWidget]()); err == nil {
			if timer, ok := node.(*TimerWidget); ok {
				_ = timer.SetRunning(false)
			}
		}
		a.Notify("You win!",
			textual.WithNotifyTitle("congratulations"),
			textual.WithNotifySeverity("information"),
		)
	}
}

// OnKey maps switches to keys, so we can use the keyboard as well
// (Python: on_key).
func (a *MerlinApp) OnKey(event *textual.Key) {
	if event == nil || event.Character == nil {
		return
	}
	character := *event.Character
	if len(character) != 1 || character[0] < '0' || character[0] > '9' {
		return
	}
	if character == "0" {
		return
	}
	switchNo := int(character[0] - '0')
	if sw := a.switchWidget(switchNo); sw != nil {
		sw.Toggle()
	}
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewMerlinApp()
	if *testMode {
		if err := app.RunTest(func(pilot *textual.Pilot) error {
			if err := pilot.Pause(0.2); err != nil {
				return err
			}
			fmt.Print(app.ExportText())
			return nil
		}, textual.WithRunTestSize(80, 24)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

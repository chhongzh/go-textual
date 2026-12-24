// Port of ref/textual/examples/clock.py
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	textual "github.com/chhongzh/go-textualize"
)

const clockCSS = `
    Screen { align: center middle; }
    Digits { width: auto; }
    `

// ClockApp is the Go port of ClockApp: an app to show the current time.
type ClockApp struct {
	textual.App
}

// NewClockApp creates a ClockApp.
func NewClockApp() *ClockApp {
	app := &ClockApp{}
	app.App.Init(app, textual.WithAppCSS(clockCSS))
	return app
}

// Compose builds the app's widgets (Python: compose).
func (a *ClockApp) Compose() []any {
	return []any{textual.NewDigitsWidget("")}
}

// OnReady updates the clock and starts the 1 second interval (Python: on_ready).
func (a *ClockApp) OnReady() {
	a.UpdateClock()
	a.SetInterval(1, a.UpdateClock)
}

// UpdateClock updates the Digits widget with the local time (Python: update_clock).
func (a *ClockApp) UpdateClock() {
	node, err := a.QueryOne("Digits")
	if err != nil {
		return
	}
	digits, ok := node.(*textual.DigitsWidget)
	if !ok {
		return
	}
	digits.Update(time.Now().Format("15:04:05"))
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewClockApp()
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

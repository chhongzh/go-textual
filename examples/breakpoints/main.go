// Port of ref/textual/examples/breakpoints.py
package main

import (
	"flag"
	"fmt"
	"os"

	textual "github.com/chhongzh/go-textualize"
)

const help = `## Breakpoints

A demonstration of how to make an app respond to the dimensions of the terminal.

Try resizing the terminal, then have a look at the source to see how it works!
`

const breakpointsCSS = `
    Screen {
        Placeholder { padding: 2; }
        Grid { grid-rows: auto; height: auto; }
        # Change the styles according to the breakpoint classes
        &.-narrow {
            Grid { grid-size: 1; }
        }
        &.-normal {
            Grid { grid-size: 2; }
        }
        &.-wide {
            Grid { grid-size: 4; }
        }
        &.-very-wide {
            Grid { grid-size: 6; }
        }
    }
    `

// BreakpointApp is the Go port of BreakpointApp.
type BreakpointApp struct {
	textual.App
}

// horizontalBreakpoints mirrors Python's HORIZONTAL_BREAKPOINTS class
// attribute. Go's App reads DOMHorizontalBreakpoints from the outer type
// during Init (the equivalent of HORIZONTAL_BREAKPOINTS).
var horizontalBreakpoints = []textual.ScreenBreakpoint{
	{Dimension: 0, ClassName: "-narrow"},
	{Dimension: 40, ClassName: "-normal"},
	{Dimension: 80, ClassName: "-wide"},
	{Dimension: 120, ClassName: "-very-wide"},
}

// DOMHorizontalBreakpoints returns the app's horizontal breakpoints
// (Python: HORIZONTAL_BREAKPOINTS).
func (a *BreakpointApp) DOMHorizontalBreakpoints() []textual.ScreenBreakpoint {
	return horizontalBreakpoints
}

// NewBreakpointApp creates a BreakpointApp.
func NewBreakpointApp() *BreakpointApp {
	app := &BreakpointApp{}
	app.App.Init(app, textual.WithAppCSS(breakpointsCSS))
	return app
}

// Compose builds the app's widgets (Python: compose).
func (a *BreakpointApp) Compose() []any {
	// Python: with Grid(): for n in range(16): yield Placeholder(...)
	placeholders := make([]any, 0, 16)
	for n := 0; n < 16; n++ {
		placeholders = append(placeholders, textual.NewPlaceholder(fmt.Sprintf("Placeholder %d", n+1)))
	}
	return []any{
		textual.NewMarkdown(help),
		textual.ComposeWith(textual.NewGrid(), placeholders...),
		textual.NewFooter(),
	}
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewBreakpointApp()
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

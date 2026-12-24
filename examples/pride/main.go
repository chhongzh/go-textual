// Port of ref/textual/examples/pride.py
package main

import (
	"flag"
	"fmt"
	"os"

	textual "github.com/chhongzh/go-textualize"
)

var prideColors = []string{"red", "orange", "yellow", "green", "blue", "purple"}

// PrideApp displays a pride flag.
type PrideApp struct {
	textual.App
}

// NewPrideApp creates a PrideApp.
func NewPrideApp() *PrideApp {
	app := &PrideApp{}
	app.App.Init(app)
	return app
}

// Compose builds the flag's stripes (Python: compose).
func (a *PrideApp) Compose() []any {
	stripes := make([]any, 0, len(prideColors))
	for _, color := range prideColors {
		stripe := textual.NewStatic("")
		_ = stripe.Styles().SetHeight("1fr")
		_ = stripe.Styles().SetBackground(color)
		stripes = append(stripes, stripe)
	}
	return stripes
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewPrideApp()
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

// Port of ref/textual/examples/splash.py
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	textual "github.com/chhongzh/go-textualize"
	txcolor "github.com/chhongzh/go-textualize/color"
)

var splashColors = []string{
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

// splashStops is STOPS = [(i / (len(COLORS) - 1), color) for i, color in enumerate(COLORS)].
var splashStops = func() []txcolor.GradientStop {
	stops := make([]txcolor.GradientStop, len(splashColors))
	for i, color := range splashColors {
		stop, err := txcolor.ParseGradientStop(float64(i)/(float64(len(splashColors))-1), color)
		if err != nil {
			panic(err)
		}
		stops[i] = stop
	}
	return stops
}()

const splashDefaultCSS = `
    Splash {
        align: center middle;
    }
    Static {
        width: 40;
        padding: 2 4;
    }
    `

// Splash is a custom widget that extends Container.
type Splash struct {
	textual.Container
}

// NewSplash creates a Splash.
func NewSplash() *Splash {
	splash := &Splash{}
	splash.Init(splash)
	return splash
}

// DOMDefaultCSS returns the Splash DEFAULT_CSS.
func (s *Splash) DOMDefaultCSS() string { return splashDefaultCSS }

// OnMount enables automatic refresh at 30fps (Python: on_mount).
func (s *Splash) OnMount(_ *textual.Mount) {
	s.SetAutoRefresh(ptr(1.0 / 30))
}

// Compose builds the splash content (Python: compose).
func (s *Splash) Compose() []any {
	return []any{textual.NewStatic("Making a splash with Textual!")}
}

// Render returns a rotating linear gradient (Python: render).
func (s *Splash) Render() any {
	seconds := float64(time.Now().UnixNano()) / 1e9
	gradient, err := textual.NewLinearGradient(seconds*90, splashStops)
	if err != nil {
		return ""
	}
	return gradient
}

// ptr returns a pointer to value.
func ptr[T any](value T) *T { return &value }

// SplashApp is a simple app to show our custom widget.
type SplashApp struct {
	textual.App
}

// NewSplashApp creates a SplashApp.
func NewSplashApp() *SplashApp {
	app := &SplashApp{}
	app.Init(app)
	return app
}

// Compose builds the app's widgets (Python: compose).
func (a *SplashApp) Compose() []any {
	return []any{NewSplash()}
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewSplashApp()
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
	fmt.Println("https://textual.textualize.io/how-to/render-and-compose/")
}

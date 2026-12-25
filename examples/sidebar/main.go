// Port of ref/textual/examples/sidebar.py
package main

import (
	"flag"
	"fmt"
	"os"

	textual "github.com/chhongzh/go-textualize"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

const sidebarText = `I must not fear.
Fear is the mind-killer.
Fear is the little-death that brings total obliteration.
I will face my fear.
I will permit it to pass over me and through me.
And when it has gone past, I will turn the inner eye to see its path.
Where the fear has gone there will be nothing. Only I will remain.`

const sidebarDefaultCSS = `
    Sidebar {
        width: 30;
        /* Needs to go in its own layer to sit above content */
        layer: sidebar;
        /* Dock the sidebar to the appropriate side */
        dock: left;
        /* Offset x to be -100% to move it out of view by default */
        offset-x: -100%;

        background: $primary;
        border-right: vkey $background;

        /* Enable animation */
        transition: offset 200ms;

        &.-visible {
            /* Set offset.x to 0 to make it visible when the class is applied */
            offset-x: 0;
        }

        & > Vertical {
            margin: 1 2;
        }
    }
    `

// Sidebar is our sidebar widget. Add desired content to Compose().
type Sidebar struct {
	textual.Widget
}

// NewSidebar creates a Sidebar.
func NewSidebar() *Sidebar {
	sidebar := &Sidebar{}
	sidebar.Init(sidebar)
	return sidebar
}

// DOMDefaultCSS returns the Sidebar DEFAULT_CSS.
func (s *Sidebar) DOMDefaultCSS() string { return sidebarDefaultCSS }

// Compose builds the sidebar's content (Python: compose).
func (s *Sidebar) Compose() []any {
	return []any{
		textual.ComposeWith(textual.NewVertical(), textual.NewLabel("Your sidebar here!")),
	}
}

const sidebarAppDefaultCSS = `
    Screen {
        layers: sidebar;
    }

    `

// SidebarApp is a test app to show our sidebar.
type SidebarApp struct {
	textual.App

	// ShowSidebar mirrors Python's `show_sidebar = reactive(False)`.
	ShowSidebar *txreactive.Reactive[bool]
}

// NewSidebarApp creates a SidebarApp.
func NewSidebarApp() *SidebarApp {
	app := &SidebarApp{}
	app.Init(app)

	app.ShowSidebar = txreactive.NewReactive(false)
	if err := app.ShowSidebar.Bind(app, "show_sidebar"); err != nil {
		panic(err)
	}
	if err := app.ShowSidebar.Watch(func(oldValue, showSidebar bool) {
		app.WatchShowSidebar(showSidebar)
	}); err != nil {
		panic(err)
	}
	// Python's reactive(False) initializes the attribute and calls the
	// watcher with the default value.
	if err := app.ShowSidebar.Set(false); err != nil {
		panic(err)
	}
	return app
}

// DOMDefaultCSS returns the app's DEFAULT_CSS.
func (a *SidebarApp) DOMDefaultCSS() string { return sidebarAppDefaultCSS }

// DOMBindings returns the app's key bindings (Python: BINDINGS).
func (a *SidebarApp) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.BindingTuple3{"s", "toggle_sidebar", "Toggle Sidebar"},
	}
}

// Compose builds the app's widgets (Python: compose).
func (a *SidebarApp) Compose() []any {
	return []any{
		NewSidebar(),
		textual.NewLabel(sidebarText),
		textual.NewFooter(),
	}
}

// ActionToggleSidebar toggles the sidebar visibility (Python: action_toggle_sidebar).
func (a *SidebarApp) ActionToggleSidebar() {
	if err := a.ShowSidebar.Set(!a.ShowSidebar.Get()); err != nil {
		panic(err)
	}
}

// WatchShowSidebar sets or unsets the visible class when the reactive changes
// (Python: watch_show_sidebar).
func (a *SidebarApp) WatchShowSidebar(showSidebar bool) {
	node, err := a.QueryOne("Sidebar")
	if err != nil {
		return
	}
	sidebar, ok := node.(*Sidebar)
	if !ok {
		return
	}
	_ = sidebar.SetClass(showSidebar, "-visible")
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewSidebarApp()
	if *testMode {
		err := app.RunTest(func(pilot *textual.Pilot) error {
			if err := pilot.Pause(0.2); err != nil {
				return err
			}
			// Exercise the "s" binding (toggle_sidebar) before exporting.
			if err := pilot.Press("s"); err != nil {
				return err
			}
			if err := pilot.Pause(0.4); err != nil {
				return err
			}
			fmt.Print(app.ExportText())
			return nil
		}, textual.WithRunTestSize(80, 24))
		if err != nil {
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

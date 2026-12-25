// Port of ref/textual/examples/color_command.py
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"

	textual "github.com/chhongzh/go-textualize"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// SwitchColor is a message to tell the app to switch color (Python:
// @dataclass class SwitchColor(Message, bubble=False)).
type SwitchColor struct {
	textual.Message
	Color string
}

func init() {
	textual.RegisterMessageMeta(&SwitchColor{}, textual.MessageMeta{Bubble: false})
}

// newSwitchColor creates a SwitchColor message.
func newSwitchColor(color string) *SwitchColor {
	message := &SwitchColor{Color: color}
	textual.InitMessage(message, textual.MessageWithBubble(false))
	return message
}

// colorNames are the keys of COLOR_NAME_TO_RGB. Python iterates the dict in
// insertion order; the Go map is unordered, so the names are sorted to keep
// search results deterministic.
var colorNames = func() []string {
	names := make([]string, 0, len(txcolor.ColorNameToRGB))
	for name := range txcolor.ColorNameToRGB {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}()

// ColorCommands is a command provider to select colors (Python:
// class ColorCommands(Provider)).
type ColorCommands struct {
	*textual.ProviderBase
}

// NewColorCommands creates a ColorCommands provider.
func NewColorCommands(screen any, matchStyle *textual.Style) *ColorCommands {
	return &ColorCommands{ProviderBase: textual.NewProviderBase(screen, matchStyle)}
}

// postSwitchColor posts a SwitchColor message to the app (Python:
// partial(self.app.post_message, SwitchColor(color))).
func (c *ColorCommands) postSwitchColor(color string) {
	app := c.App()
	if app == nil {
		return
	}
	if poster, ok := app.(interface{ PostMessage(any) bool }); ok {
		poster.PostMessage(newSwitchColor(color))
	}
}

// Search is called for each key (Python: async def search).
func (c *ColorCommands) Search(ctx context.Context, query string) textual.Hits {
	return func(yield func(textual.CommandHit) bool) {
		matcher := c.Matcher(query)
		for _, color := range colorNames {
			score := matcher.Match(color)
			if score > 0 {
				name := color
				hit := textual.NewHit(score, matcher.Highlight(color), func() {
					c.postSwitchColor(name)
				})
				if !yield(hit) {
					return
				}
			}
		}
	}
}

// ColorBlock is a simple block of color (Python: class ColorBlock(Static)).
type ColorBlock struct {
	textual.Static
}

// DOMDefaultCSS returns ColorBlock's DEFAULT_CSS.
func (c *ColorBlock) DOMDefaultCSS() string {
	return `
    ColorBlock{
        padding: 3 6;
        margin: 1 2;
        color: auto;
    }
    `
}

// NewColorBlock creates a ColorBlock displaying content.
func NewColorBlock(content any, options ...any) *ColorBlock {
	block := &ColorBlock{}
	widgetOptions := make([]textual.WidgetOption, 0, len(options))
	for _, option := range options {
		if widgetOption, ok := option.(textual.WidgetOption); ok && widgetOption != nil {
			widgetOptions = append(widgetOptions, widgetOption)
		}
	}
	block.Init(block, widgetOptions...)
	if err := block.SetContent(content); err != nil {
		panic(err)
	}
	return block
}

// ColorApp experiments with the command palette (Python: class ColorApp(App)).
type ColorApp struct {
	textual.App
}

// NewColorApp creates the ColorApp.
func NewColorApp() *ColorApp {
	app := &ColorApp{}
	app.Init(app, textual.WithAppTitle("Press ctrl + p and type a color"))
	// Python registers this handler with @on(SwitchColor); Go uses typed
	// registration.
	app.OnMessage(app.OnSwitchColor)
	return app
}

// COMMANDS returns the command providers: App.COMMANDS (system commands)
// plus ColorCommands (Python: COMMANDS = App.COMMANDS | {ColorCommands}).
func (a *ColorApp) COMMANDS() []any {
	return []any{
		textual.NewSystemCommandsProviderFactory(),
		textual.ProviderFactory(func(screen any, matchStyle *textual.Style) textual.Provider {
			return NewColorCommands(screen, matchStyle)
		}),
	}
}

// Compose yields the header (Python: compose).
func (a *ColorApp) Compose() []any {
	return []any{textual.NewHeader()}
}

// OnSwitchColor adds a color block on demand (Python: @on(SwitchColor)
// def switch_color).
func (a *ColorApp) OnSwitchColor(event *SwitchColor) {
	colorBlock := NewColorBlock(event.Color)
	if err := colorBlock.Styles().SetBackground(event.Color); err != nil {
		panic(err)
	}
	if _, err := a.Mount([]any{colorBlock}); err != nil {
		panic(err)
	}
	if scroller, ok := a.Screen().(interface {
		ScrollEnd(options ...textual.ScrollOption)
	}); ok {
		scroller.ScrollEnd()
	}
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewColorApp()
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

# go-textual

A Go port of [Textual](https://github.com/Textualize/textual), the Python terminal UI framework.

`go-textual` brings Textual's programming model to Go: an `App` made of `Screen`s and widgets, styled with TCSS (Textual CSS), driven by reactive attributes, messages, timers and workers, and rendered through pluggable drivers. A headless driver runs apps in tests and prints the rendered screen as plain text.

The port tracks upstream Textual 8.2.8 (`ref/textual`, a git submodule). Layout, CSS resolution, events and messages, focus and rendered output are aligned with the Python implementation. Go APIs use idiomatic Go names and types; see [PORTING.md](PORTING.md).

## Install

Requires Go 1.27.5 or newer.

```bash
go get github.com/chhongzh/go-textual@latest
```

The module path is `github.com/chhongzh/go-textual`, and the root package is `textual`. It depends on `github.com/chhongzh/go-rich` for Rich-style rendering primitives.

## Quick start

```go
package main

import (
	"fmt"
	"os"

	textual "github.com/chhongzh/go-textual"
)

type HelloApp struct {
	textual.App
}

func NewHelloApp() *HelloApp {
	app := &HelloApp{}
	app.Init(app, textual.WithAppCSS(`
		Screen { align: center middle; }
	`))
	return app
}

func (a *HelloApp) Compose() []any {
	return []any{textual.NewLabel("Hello from go-textual")}
}

func main() {
	app := NewHelloApp()
	err := app.RunTest(func(pilot *textual.Pilot) error {
		if err := pilot.Pause(0.2); err != nil {
			return err
		}
		fmt.Print(app.ExportText())
		return nil
	}, textual.WithRunTestSize(80, 24))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

`RunTest` runs the app on the headless driver at 80x24 and prints the rendered screen. Call `app.Run()` to start the interactive terminal app instead. Complete programs live in [examples/](examples/), including [clock](examples/clock/main.go), [calculator](examples/calculator/main.go) and [five_by_five](examples/five_by_five/main.go).

## What is included

- **Runtime**: `App`, `Screen`, `DOMNode`, `Widget`, message pump, timers, workers, reactive attributes, bindings and actions.
- **TCSS**: stylesheet parsing, selectors, pseudo-classes, variables, nested CSS, style caching and CSS queries.
- **Layout and compositing**: horizontal, vertical, grid and stream layouts, docking, layers, scrollbars and auto-scroll.
- **Built-in widgets**: Button, Checkbox, Input, MaskedInput, TextArea, Select, SelectionList, OptionList, DataTable, Tree, DirectoryTree, Tabs, TabbedContent, Collapsible, Markdown, RichLog, Log, ListView, ProgressBar, Sparkline, Digits, Footer, Header, Toast, Tooltip, HelpPanel and others.
- **Drivers**: inline terminal driver (Linux, macOS, Windows), Win32 console driver, web driver and a headless driver for tests.
- **Go-native tracebacks**: panics and errors render through `go-rich/traceback` as Go stack traces and `Unwrap` chains (`texterrors`). There is no Python exception emulation.

## Packages

The root package `textual` holds the runtime core. Supporting APIs live in subpackages and are imported directly; the root package provides no compatibility facade:

```go
import (
	"github.com/chhongzh/go-textual/css"
	"github.com/chhongzh/go-textual/geometry"
	"github.com/chhongzh/go-textual/keys"
	"github.com/chhongzh/go-textual/reactive"
)
```

Subpackages never import the root package. See [PACKAGES.md](PACKAGES.md) for the package map and dependency direction.

## Examples

Each directory under [examples/](examples/) is a standalone `main` package ported from `ref/textual/examples`:

```bash
go run ./examples/clock          # interactive
go run ./examples/clock -test    # headless: print the first frame and exit
```

The `-test` flag drives the app through `RunTest` and prints the rendered screen, which makes examples usable in CI and for diffing against the Python oracle. See [examples/README.md](examples/README.md).

## Development

```bash
go build ./...
go test ./...                      # large suite; prefer package-scoped runs
go test ./geometry ./color ./css   # targeted packages
go test ./... -coverprofile=cover.out
golangci-lint run ./...            # strict config in .golangci.yml; must report 0 issues
golangci-lint fmt                  # gofmt + goimports + gci
```

## License

MIT. Textual is a separate project by Textualize, also licensed under the MIT License.

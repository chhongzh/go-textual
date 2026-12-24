# Textual Examples (Go port)

This directory contains Go ports of the examples from
`ref/textual/examples/`. Each example is a standalone `package main` and uses
only the Go standard library plus the local `textual` (and `rich`) packages.

## Running an example

Run an example directly with `go run`:

```sh
go run ./examples/pride
go run ./examples/code_browser ./examples
go run ./examples/markdown ref/textual/examples/demo.md
```

Or build a standalone binary and run it:

```sh
go build -o breakpoints ./examples/breakpoints
./breakpoints
```

`code_browser` and `markdown` accept an optional path argument. `mother`
reads `OPENAI_API_KEY` (and optionally `OPENAI_BASE_URL`) and talks to an
OpenAI-compatible chat completions endpoint.

## Headless `-test` mode

Every example's `main` accepts a `-test` flag. When it is set, the app is not
started in the terminal; instead it is driven through `App.RunTest`:

1. the app runs headlessly at 80x24 (`textual.WithRunTestSize(80, 24)`);
2. the test callback pauses briefly so timers, workers and the first layout
   settle (0.2 s; 0.4 s for `sidebar`);
3. `app.ExportText()` is printed to stdout - the rendered screen as plain
   text - and the process exits with status 0.

This needs no TTY or raw mode and is suitable for CI smoke tests and for
diffing against the Python oracle (`ref/textual/examples/<name>.py`, rendered
with `run_test` and the compositor's full update).

```sh
go run ./examples/breakpoints -test
go run ./examples/five_by_five -test
go run ./examples/code_browser -test .
go run ./examples/markdown -test ref/textual/examples/demo.md
```

For convenience when taking snapshots, `json_tree` presses `a` (its "add"
binding) and `sidebar` presses `s` (toggle sidebar) before exporting, so the
output shows populated content. All other examples export the initial screen.

## Example mapping

| Go example | Python source (`ref/textual/examples/`) | Assets |
| --- | --- | --- |
| `examples/breakpoints` | `breakpoints.py` | none |
| `examples/calculator` | `calculator.py` | `calculator/calculator.tcss` |
| `examples/clock` | `clock.py` | none |
| `examples/code_browser` | `code_browser.py` | `code_browser/code_browser.tcss` |
| `examples/color_command` | `color_command.py` | none |
| `examples/dictionary` | `dictionary.py` | `dictionary/dictionary.tcss` |
| `examples/five_by_five` | `five_by_five.py` | `five_by_five/five_by_five.tcss`, `five_by_five/five_by_five.md` |
| `examples/json_tree` | `json_tree.py` | `json_tree/food.json` |
| `examples/markdown` | `markdown.py` | `markdown/demo.md` |
| `examples/merlin` | `merlin.py` | none |
| `examples/mother` | `mother.py` | none |
| `examples/pride` | `pride.py` | none |
| `examples/sidebar` | `sidebar.py` | none |
| `examples/splash` | `splash.py` | none |
| `examples/theme_sandbox` | `theme_sandbox.py` | none |

### Assets

All assets are copied byte-for-byte from `ref/textual/examples/`:

- `calculator/calculator.tcss` <- `ref/textual/examples/calculator.tcss`
- `code_browser/code_browser.tcss` <- `ref/textual/examples/code_browser.tcss`
- `dictionary/dictionary.tcss` <- `ref/textual/examples/dictionary.tcss`
- `five_by_five/five_by_five.tcss` <- `ref/textual/examples/five_by_five.tcss`
- `five_by_five/five_by_five.md` <- `ref/textual/examples/five_by_five.md`
- `json_tree/food.json` <- `ref/textual/examples/food.json`
- `markdown/demo.md` <- `ref/textual/examples/demo.md`

The stylesheets and documents are embedded with `//go:embed` (so each binary
is self-contained). `markdown` writes its embedded `demo.md` to a temporary
file when no path argument is given, mirroring Python reading
`Path(__file__).parent / "demo.md"`. `ref/textual/examples/example.md` is
documentation-only and is not used by any example.

## Notable porting details

- **Custom widgets.** Python subclasses are ported as Go structs embedding the
  base widget, initialized with the exported `Init(owner, options...)` hook
  (for example `five_by_five`'s `GameCell(Button)`, `GameGrid(Widget)` and
  `WinnerMessage(Label)`, `theme_sandbox`'s `ThemeList(OptionList)` and
  `ColorSample(Label)`, `merlin`'s `LabelSwitch(Widget)` and
  `TimerWidget(Digits)`, `mother`'s `Prompt`/`Response(Markdown)`,
  `color_command`'s `ColorBlock(Static)`, `sidebar`'s `Sidebar(Widget)` and
  `splash`'s `Splash(Container)`). CSS type selectors (`GameCell`,
  `WinnerMessage`, `ThemeList`, `ColorSample`, `Timer`, ...) match the Python
  class names, so the embedded `.tcss` files and inline `CSS` /
  `DEFAULT_CSS` strings are kept verbatim.
- **`calculator`** uses a small `decimal.go` implementing the subset of
  Python's `decimal.Decimal` used by the example (28 significant digits,
  `ROUND_HALF_EVEN`), and runs inline like Python's `run(inline=True)`.
- **`dictionary`** uses `net/http` and a textual thread worker
  (`WithWorkThread`, `CallFromThread`) instead of `httpx` and an async worker.
- **`mother`** replaces the `llm` package with a streaming OpenAI chat
  completions client written with the standard library.
- **`color_command`** sorts the CSS colour names for deterministic search
  results because Go map iteration is unordered (Python iterates the
  `COLOR_NAME_TO_RGB` dict in insertion order).
- **`merlin`** repeats `height: auto; box-sizing: border-box` from `Digits`'
  default CSS in `Timer`'s stylesheet, because a Go subclass's CSS type names
  currently include the embedded base's Go struct name (`DigitsWidget`) rather
  than its CSS type name (`Digits`).
- **`five_by_five`** starts its initial game from `GameGrid.OnMount` (guarded
  by `startInitialGame`) because the screen's `Mount` event is raised before
  its composed `GameGrid` has created the `GameCell` buttons; this matches
  Python's `Game.on_mount` result. Its `GameHeader` labels are also seeded
  with the initial `Moves: 0` / `Filled: 0` text, because Go's initial
  reactive watcher run can happen before the header's composed labels exist.

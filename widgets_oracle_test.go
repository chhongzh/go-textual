package textual

// widgets_oracle_test.go compares widget class metadata and rendered output
// against Python textual (ref/textual/src).
//
// Covered:
//   - widget CSS type names (_css_type_name / CSSTypeName)
//   - DEFAULT_CSS presence (_get_default_css / GetDefaultCSS)
//   - render snapshots (plain text + styled ANSI export) for DataTable, Tree,
//     Button, Footer, Header, ProgressBar and Input editing basics.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	richconsole "github.com/chhongzh/go-rich/console"
	txbinding "github.com/chhongzh/go-textualize/binding"
)

// ---------------------------------------------------------------------------
// CSS type names and DEFAULT_CSS presence
// ---------------------------------------------------------------------------

// woPyPlatformStub defines the platformdirs stub shared by the oracle scripts
// (Python's textual imports platformdirs lazily).
const woPyPlatformStub = `
import sys, types
try:
    import platformdirs
except Exception:
    _pd = types.ModuleType("platformdirs")
    for _n in ("user_downloads_path", "user_documents_dir", "user_data_dir", "user_cache_dir", "user_config_dir"):
        setattr(_pd, _n, lambda *a, **k: ".")
    sys.modules["platformdirs"] = _pd
`

// woCSSWidgetNames are the Python widget class names whose CSS metadata is
// compared.
var woCSSWidgetNames = []string{
	"Button",
	"Checkbox",
	"Collapsible",
	"CollapsibleTitle",
	"ContentSwitcher",
	"DataTable",
	"Digits",
	"DirectoryTree",
	"Footer",
	"Header",
	"HelpPanel",
	"Input",
	"KeyPanel",
	"Label",
	"Link",
	"ListItem",
	"ListView",
	"LoadingIndicator",
	"Log",
	"Markdown",
	"MarkdownViewer",
	"MaskedInput",
	"OptionList",
	"Placeholder",
	"Pretty",
	"ProgressBar",
	"RadioButton",
	"RadioSet",
	"RichLog",
	"Rule",
	"Select",
	"SelectionList",
	"Sparkline",
	"Static",
	"Switch",
	"Tab",
	"TabPane",
	"TabbedContent",
	"Tabs",
	"TextArea",
	"ToastRack",
	"ToggleButton",
	"Tooltip",
	"Tree",
	"Welcome",
}

// woCSSWidgetInstances returns a constructed instance for every widget in
// woCSSWidgetNames.
func woCSSWidgetInstances() []any {
	return []any{
		NewButton("x"),
		NewCheckbox("x"),
		NewCollapsible(),
		NewCollapsibleTitle("x"),
		NewContentSwitcher(),
		NewDataTable(),
		NewDigitsWidget("0"),
		NewDirectoryTree("."),
		NewFooter(),
		NewHeader(),
		NewHelpPanel(),
		NewInput(),
		NewKeyPanel(),
		NewLabel("x"),
		NewLink("x"),
		NewListItem(),
		NewListView(),
		NewLoadingIndicator(),
		NewLog(),
		NewMarkdown(),
		NewMarkdownViewer(),
		NewMaskedInput("999"),
		NewOptionList(),
		NewPlaceholder("x"),
		NewPretty("x"),
		NewProgressBar(),
		NewRadioButton("x"),
		NewRadioSet(),
		NewRichLog(),
		NewRule(),
		NewSelect([]SelectOption{{Prompt: "A", Value: "a"}}),
		NewSelectionList(),
		NewSparklineWidget([]float64{1, 2, 3}),
		NewStatic("x"),
		NewSwitch(),
		NewTab("x"),
		NewTabPane("x"),
		NewTabbedContent(),
		NewTabs(),
		NewTextArea(""),
		NewToastRack(),
		NewToggleButton("x"),
		NewTooltip(),
		NewTree("root", nil),
		NewWelcome(),
	}
}

const woCSSPythonScript = woPyPlatformStub + `
import json
import textual.widgets as widgets_module
from textual.widgets._collapsible import CollapsibleTitle
from textual.widgets._toast import ToastRack
from textual.widgets._toggle_button import ToggleButton

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
extra = {
    "CollapsibleTitle": CollapsibleTitle,
    "ToastRack": ToastRack,
    "ToggleButton": ToggleButton,
}
out = {}
for name in data["widgets"]:
    cls = getattr(widgets_module, name, None) or extra.get(name)
    if cls is None:
        out[name] = {"missing": True}
        continue
    out[name] = {
        "css_type_name": cls._css_type_name,
        "has_default_css": bool(cls.DEFAULT_CSS.strip()),
    }
print(json.dumps(out))
`

type woCSSOracleEntry struct {
	CSSTypeName   string `json:"css_type_name"`
	HasDefaultCSS bool   `json:"has_default_css"`
	Missing       bool   `json:"missing"`
}

// TestWidgetOracleCSSTypeNamesAndDefaultCSS checks every widget's CSS type
// name and whether it has default CSS against Python textual.
func TestWidgetOracleCSSTypeNamesAndDefaultCSS(t *testing.T) {
	python := oracleCall[map[string]woCSSOracleEntry](t, woCSSPythonScript, map[string]any{
		"widgets": woCSSWidgetNames,
	})

	seen := make(map[string]bool, len(woCSSWidgetNames))
	for _, instance := range woCSSWidgetInstances() {
		widget := widgetOf(instance)
		if widget == nil {
			t.Errorf("%T is not a *Widget", instance)
			continue
		}
		gotName := widget.CSSTypeName()
		entry, ok := python[gotName]
		if !ok {
			t.Errorf("%T CSSTypeName() = %q, which is not a Python widget name", instance, gotName)
			continue
		}
		seen[gotName] = true
		if entry.Missing {
			t.Errorf("%q missing in the Python oracle", gotName)
			continue
		}
		if gotName != entry.CSSTypeName {
			t.Errorf("%T CSSTypeName() = %q, Python _css_type_name = %q", instance, gotName, entry.CSSTypeName)
		}
		gotDefaultCSS := len(widget.GetDefaultCSS()) > 0
		if gotDefaultCSS != entry.HasDefaultCSS {
			t.Errorf("%s GetDefaultCSS() present = %v, Python DEFAULT_CSS present = %v", gotName, gotDefaultCSS, entry.HasDefaultCSS)
		}
	}
	for _, name := range woCSSWidgetNames {
		if !seen[name] {
			t.Errorf("Python widget %q has no matching Go widget instance", name)
		}
	}
}

// ---------------------------------------------------------------------------
// Render snapshots
// ---------------------------------------------------------------------------

const woSnapshotPythonScript = woPyPlatformStub + `
import asyncio, io, json
from rich.console import Console
from textual.app import App
from textual.widgets import DataTable, Tree, Button, Footer, Header, ProgressBar, Input

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
width, height = data.get("size", [40, 10])

class OracleApp(App):
    TITLE = "Oracle"
    ENABLE_COMMAND_PALETTE = False
    BINDINGS = [("a", "alpha", "Alpha"), ("b", "beta", "Beta")]

    def __init__(self, scenario):
        super().__init__()
        self.scenario = scenario

    def compose(self):
        scenario = self.scenario
        if scenario == "datatable":
            table = DataTable()
            table.add_columns("Name", "Age")
            table.add_rows([("Alice", 30), ("Bob", 25)])
            yield table
        elif scenario == "tree":
            tree = Tree("root")
            tree.root.expand()
            child = tree.root.add("Child 1")
            child.add_leaf("Grand 1")
            tree.root.add_leaf("Child 2")
            yield tree
        elif scenario == "button":
            yield Button("Hello")
        elif scenario == "footer":
            yield Footer()
        elif scenario == "header":
            yield Header(show_clock=False)
        elif scenario == "progress":
            bar = ProgressBar(total=100, show_eta=False)
            bar.advance(25)
            yield bar
        elif scenario == "input":
            yield Input(value="hello")

    def action_alpha(self):
        pass

    def action_beta(self):
        pass

async def run_scenario(name):
    app = OracleApp(name)
    async with app.run_test(size=(width, height)) as pilot:
        await pilot.pause()
        if name == "input":
            await pilot.press("x", "backspace", "left", "y")
            await pilot.pause()
        update = app.screen._compositor.render_update(
            full=True, screen_stack=app._background_screens, simplify=False
        )

        def export(styles):
            console = Console(
                width=width,
                height=height,
                file=io.StringIO(),
                force_terminal=True,
                color_system="truecolor",
                record=True,
                legacy_windows=False,
                safe_box=False,
            )
            console.print(update)
            return console.export_text(clear=True, styles=styles)

        result = {"text": export(False), "styled": export(True)}
        if name == "input":
            result["value"] = app.query_one(Input).value
        app.exit()
        return result

async def main():
    results = {}
    for scenario in data.get("scenarios", []):
        results[scenario] = await run_scenario(scenario)
    print(json.dumps(results))

asyncio.run(main())
`

// woSnapshotOutput is the snapshot produced for one scenario.
type woSnapshotOutput struct {
	Text   string `json:"text"`
	Styled string `json:"styled"`
	Value  string `json:"value"`
}

// woSnapshotApp is the test app used for widget oracle snapshots.
type woSnapshotApp struct {
	App
	items []any
}

func (a *woSnapshotApp) Compose() []any { return a.items }

func (a *woSnapshotApp) ActionAlpha() {}
func (a *woSnapshotApp) ActionBeta()  {}

func woNewSnapshotApp(items ...any) *woSnapshotApp {
	app := &woSnapshotApp{items: items}
	app.Init(app,
		WithAppTitle("Oracle"),
		WithAppEnableCommandPalette(false),
		WithAppBindings(
			txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
			txbinding.NewBinding("b", "beta", txbinding.WithBindingDescription("Beta")),
		),
	)
	return app
}

// woSnapshotScenario builds the widgets for a named snapshot scenario.
func woSnapshotScenario(t *testing.T, scenario string) ([]any, *Input) {
	t.Helper()
	var input *Input
	switch scenario {
	case "datatable":
		table := NewDataTable()
		if _, err := table.AddColumns("Name", "Age"); err != nil {
			t.Fatalf("AddColumns: %v", err)
		}
		if _, err := table.AddRows([][]any{{"Alice", 30}, {"Bob", 25}}); err != nil {
			t.Fatalf("AddRows: %v", err)
		}
		return []any{table}, nil
	case "tree":
		tree := NewTree("root", nil)
		tree.Root.Expand()
		child := tree.Root.Add("Child 1", nil)
		child.AddLeaf("Grand 1", nil)
		tree.Root.AddLeaf("Child 2", nil)
		return []any{tree}, nil
	case "button":
		return []any{NewButton("Hello")}, nil
	case "footer":
		return []any{NewFooter()}, nil
	case "header":
		return []any{NewHeader(WithHeaderShowClock(false))}, nil
	case "progress":
		bar := NewProgressBar(WithProgressBarTotal(100), WithProgressBarShowETA(false))
		bar.Advance(25)
		return []any{bar}, nil
	case "input":
		input = NewInput(WithInputValue("hello"))
		return []any{input}, input
	}
	t.Fatalf("unknown snapshot scenario %q", scenario)
	return nil, nil
}

// woSnapshotAction performs the scenario's pilot action, if any.
func woSnapshotAction(scenario string, pilot *Pilot) error {
	if scenario == "input" {
		return pilot.Press("x", "backspace", "left", "y")
	}
	return nil
}

// woStyledExport renders the compositor update as a styled text export.
func woStyledExport(compositor *Compositor, app *App, width, height int) (string, error) {
	update, err := compositor.RenderUpdate(true, app.BackgroundScreens(), false)
	if err != nil {
		return "", err
	}
	console := richconsole.NewConsole(
		richconsole.WithWidth(width),
		richconsole.WithHeight(height),
		richconsole.WithFile(&bytes.Buffer{}),
		richconsole.WithForceTerminal(true),
		richconsole.WithColorSystem("truecolor"),
		richconsole.WithRecord(true),
		richconsole.WithLegacyWindows(false),
		richconsole.WithSafeBox(false),
	)
	console.Print(update)
	return console.ExportText(richconsole.WithExportTextClear(true), richconsole.WithExportTextStyles(true)), nil
}

// woSnapshotRun runs one scenario in Go and captures its snapshot.
func woSnapshotRun(t *testing.T, scenario string, width, height int) woSnapshotOutput {
	t.Helper()
	items, input := woSnapshotScenario(t, scenario)
	app := woNewSnapshotApp(items...)
	var out woSnapshotOutput
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if err := woSnapshotAction(scenario, pilot); err != nil {
			return err
		}
		if err := pilot.Pause(); err != nil {
			return err
		}
		screen := app.Screen().(*Screen)
		compositor := screen.Compositor().(*Compositor)
		var snapErr error
		if err := pilot.runOnScreenPump(screen, func() {
			out.Text = app.ExportText()
			styled, err := woStyledExport(compositor, &app.App, width, height)
			if err != nil {
				snapErr = err
				return
			}
			out.Styled = styled
			if input != nil {
				out.Value = input.Value()
			}
		}); err != nil {
			return err
		}
		return snapErr
	}, WithRunTestSize(width, height))
	if err != nil {
		t.Fatalf("snapshot %s: %v", scenario, err)
	}
	return out
}

// TestWidgetOracleRenderSnapshots compares rendered widget snapshots with the
// Python textual oracle.
func TestWidgetOracleRenderSnapshots(t *testing.T) {
	const width, height = 40, 10
	scenarios := []string{"datatable", "tree", "button", "footer", "header", "progress", "input"}
	python := oracleCall[map[string]woSnapshotOutput](t, woSnapshotPythonScript, map[string]any{
		"size":      []int{width, height},
		"scenarios": scenarios,
	})
	for _, scenario := range scenarios {
		t.Run(scenario, func(t *testing.T) {
			want, ok := python[scenario]
			if !ok {
				t.Fatalf("Python oracle did not produce scenario %q", scenario)
			}
			got := woSnapshotRun(t, scenario, width, height)
			if got.Text != want.Text {
				t.Errorf("plain text mismatch for %s:\nGo:\n%q\nPython:\n%q", scenario, got.Text, want.Text)
			}
			if got.Styled != want.Styled {
				t.Errorf("styled export mismatch for %s:\nGo:\n%q\nPython:\n%q", scenario, got.Styled, want.Styled)
			}
			if scenario == "input" && got.Value != want.Value {
				t.Errorf("Input value = %q, Python = %q", got.Value, want.Value)
			}
		})
	}
}

// TestWidgetOracleSnapshotScenarioCoverage guards against a scenario being
// added to one side of the comparison only.
func TestWidgetOracleSnapshotScenarioCoverage(t *testing.T) {
	// Ensure the scenario list is unique and reflected in the Python script.
	seen := map[string]bool{}
	for _, name := range []string{"datatable", "tree", "button", "footer", "header", "progress", "input"} {
		if seen[name] {
			t.Fatalf("duplicate scenario %q", name)
		}
		seen[name] = true
		if !strings.Contains(woSnapshotPythonScript, fmt.Sprintf("%q", name)) {
			t.Errorf("scenario %q missing from Python snapshot script", name)
		}
	}
}

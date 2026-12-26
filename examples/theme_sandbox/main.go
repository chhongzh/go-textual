// Port of ref/textual/examples/theme_sandbox.py
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	textual "github.com/chhongzh/go-textual"
	txbinding "github.com/chhongzh/go-textual/binding"
)

// HEADERS, ROWS, LOREM_IPSUM and EXAMPLE_MARKDOWN are copied verbatim from
// theme_sandbox.py.

var headers = []string{"lane", "swimmer", "country", "time"}

var rows = [][]any{
	{4, "Joseph Schooling", "Singapore", 50.39},
	{2, "Michael Phelps", "United States", 51.14},
	{5, "Chad le Clos", "South Africa", 51.14},
	{6, "László Cseh", "Hungary", 51.14},
	{3, "Li Zhuhao", "China", 51.26},
	{8, "Mehdy Metella", "France", 51.58},
	{7, "Tom Shields", "United States", 51.73},
	{1, "Aleksandr Sadovnikov", "Russia", 51.84},
	{10, "Darren Burns", "Scotland", 51.84},
}

const loremIpsum = `Lorem ipsum dolor sit amet, consectetur adipiscing elit. Nulla facilities. Sed euismod, nunc sit amet aliquam lacinia, nisl nisl aliquam nisl, nec aliquam nisl nisl sit amet lorem. Sed euismod, nunc sit amet aliquam lacinia, nisl nisl aliquam nisl, nec aliquam nisl nisl sit amet lorem. Sed euismod, nunc sit amet aliquam lacinia, nisl nisl aliquam nisl, nec aliquam nisl nisl sit amet lorem.
`

const exampleMarkdown = `# Markdown Viewer

This is an example of Textual's ` + "`MarkdownViewer`" + ` widget.


## Features

Markdown syntax and extensions are supported.

- Typography *emphasis*, **strong**, ` + "`inline code`" + ` etc.
- Headers
- Lists (bullet and ordered)
- Syntax highlighted code blocks
- Tables!
`

// changingThemeCSS is ChangingThemeApp.CSS from theme_sandbox.py.
const changingThemeCSS = `
    #buttons {
        height: 3;
        & > Button {
            width: 10;
            margin-right: 1;
        }
    }
    ThemeList {
        height: 1fr;
        width: auto;
        dock: left;
        margin-bottom: 1;
    }
    TextArea {
        height: 8;
        scrollbar-gutter: stable;
    }
    DataTable {
        height: 8;
    }
    ColorSample {
        width: 1fr;
        color: $text;
        padding: 0 1;
        &.hover-surface {
            &:hover {
                background: $surface;
            }
        }
        &.primary {
            background: $primary;   
        }
        &.secondary {
            background: $secondary;
        }
        &.accent {
            background: $accent;
        }
        &.warning {
            background: $warning;
        }
        &.error {
            background: $error;
        }
        &.success {
            background: $success;
        }
        &.foreground, &.background {
            color: $foreground;
            background: $background;
        }
        &.surface {
            background: $surface;
        }
        &.panel {
            background: $panel;
        }
        &.text-primary {
            color: $text-primary;
        }
        &.text-secondary {
            color: $text-secondary;
        }
        &.text-success {
            color: $text-success;
        }
        &.text-warning {
            color: $text-warning;
        }
        &.text-error {
            color: $text-error;
        }
        &.text-accent {
            color: $text-accent;
        }
        &.text-muted {
            color: $text-muted;
        }
        &.text-disabled {
            color: $text-disabled;
        }
        &.primary-muted {
            color: $text-primary;
            background: $primary-muted;
        }
        &.secondary-muted {
            color: $text-secondary;
            background: $secondary-muted;
        }
        &.accent-muted {
            color: $text-accent;
            background: $accent-muted;
        }
        &.warning-muted {
            color: $text-warning;
            background: $warning-muted;
        }
        &.error-muted {
            color: $text-error;
            background: $error-muted;
        }
        &.success-muted {
            color: $text-success;
            background: $success-muted;
        }
    }
    ListView { 
        height: auto;

    }
    Tree {
        height: 5;
    }
    MarkdownViewer {
        height: 8;
    }
    LoadingIndicator {
        height: 3;
    }
    RichLog {
        height: 4;
    }
    TabbedContent {
        width: 34;
    }
    #label-variants {
        & > Label {
            padding: 0 1;
            margin-right: 1;
        }
    }

    #palette {
        height: auto;
        grid-size: 3;
        border-bottom: solid $border;
    }
    #widget-list {
        & > OptionList {
            height: 6;
        }
        & > RadioSet {
            height: 6;
        }
    }
    #widget-list {
    }
    #widget-list > * {
        margin: 1 2;
    }
    .panel {
        background: $panel;
    }
    .no-border {
        border: none;
    }
    #menu {
        height: auto;
        width: auto;
        border: round $border;

        & OptionList {
            background: transparent;
            padding: 0;
            border: none;
        }
    }
    `

// ThemeList is an OptionList whose options are the app's available themes
// (Python: class ThemeList(OptionList)).
type ThemeList struct {
	textual.OptionList
}

// NewThemeList creates a ThemeList; the options are added on mount (Python:
// ThemeList(id="theme-list")).
func NewThemeList(options ...textual.WidgetOption) *ThemeList {
	list := &ThemeList{}
	list.Init(list, options...)
	return list
}

// OnMount populates the list with the app's available themes (Python:
// ThemeList.on_mount).
func (t *ThemeList) OnMount(_ *textual.Mount) {
	available := map[string]*textual.Theme{}
	if app, ok := t.App().(interface {
		AvailableThemes() map[string]*textual.Theme
	}); ok {
		available = app.AvailableThemes()
	}
	// Python iterates self.app.available_themes.keys(): the built-in themes
	// first (in BUILTIN_THEMES order), then any registered themes. The Go map
	// is unordered, so registered extras are sorted for determinism.
	names := make([]string, 0, len(available))
	seen := make(map[string]bool, len(available))
	for _, name := range textual.BuiltinThemeNames {
		if _, ok := available[name]; ok {
			names = append(names, name)
			seen[name] = true
		}
	}
	extras := make([]string, 0)
	for name := range available {
		if !seen[name] {
			extras = append(extras, name)
		}
	}
	sort.Strings(extras)
	names = append(names, extras...)

	options := make([]textual.OptionListContent, len(names))
	for index, name := range names {
		options[index] = textual.NewOption(name, textual.WithOptionID(name))
	}
	_, _ = t.AddOptions(options)
}

// ColorSample is a Label used to display a theme colour sample (Python:
// class ColorSample(Label)).
type ColorSample struct {
	textual.Label
}

// NewColorSample creates a ColorSample displaying content.
func NewColorSample(content any, options ...any) *ColorSample {
	sample := &ColorSample{}
	widgetOptions := make([]textual.WidgetOption, 0, len(options))
	for _, option := range options {
		if widgetOption, ok := option.(textual.WidgetOption); ok && widgetOption != nil {
			widgetOptions = append(widgetOptions, widgetOption)
		}
	}
	sample.Init(sample, widgetOptions...)
	// Python: Label(content, classes=...); Label.Init has no content argument,
	// so set the content after initializing the embedded Label.
	if err := sample.SetContent(content); err != nil {
		panic(err)
	}
	return sample
}

// paletteVariables is the order of the Theme dataclass fields yielded by
// vars(current_theme) in compose (with name, dark, luminosity_spread,
// text_alpha and variables filtered out).
var paletteVariables = []string{
	"primary", "secondary", "warning", "error", "success", "accent",
	"foreground", "background", "surface", "panel", "boost", "ansi",
}

// ChangingThemeApp is the theme sandbox app (Python: ChangingThemeApp).
type ChangingThemeApp struct {
	textual.App
}

// NewChangingThemeApp creates the theme sandbox app.
func NewChangingThemeApp() *ChangingThemeApp {
	app := &ChangingThemeApp{}
	app.Init(app,
		textual.WithAppCSS(changingThemeCSS),
		textual.WithAppBindings(
			txbinding.NewBinding("ctrl+d", "toggle_dark",
				txbinding.WithBindingDescription("Toggle Dark"),
				txbinding.WithBindingTooltip("Switch between light and dark themes")),
			txbinding.NewBinding("ctrl+a", "toggle_panel",
				txbinding.WithBindingDescription("Toggle panel"),
				txbinding.WithBindingTooltip("Add or remove the panel class from the widget gallery")),
			txbinding.NewBinding("ctrl+b", "toggle_border",
				txbinding.WithBindingDescription("Toggle border"),
				txbinding.WithBindingTooltip("Add or remove the borders from widgets")),
			txbinding.NewBinding("ctrl+i", "invalid_theme",
				txbinding.WithBindingDescription("Invalid theme"),
				txbinding.WithBindingTooltip("Set an invalid theme (to test exceptions)")),
			txbinding.NewBinding("ctrl+o", "widget_search",
				txbinding.WithBindingDescription("Widget search"),
				txbinding.WithBindingTooltip("Search for a widget")),
		),
	)
	// Python: def watch_theme(self, theme_name): print(theme_name).
	_ = app.ThemeReactive().Watch(func(themeName string) {
		fmt.Println(themeName)
	})
	return app
}

// Compose composes the UI (Python: compose).
func (a *ChangingThemeApp) Compose() []any {
	_ = a.SetTitle("Theme Sandbox")

	// Palette: a ColorSample for every theme variable, then the text colours on
	// background and on muted backgrounds.
	paletteChildren := make([]any, 0, 25)
	for _, variable := range paletteVariables {
		paletteChildren = append(paletteChildren, NewColorSample(
			variable,
			textual.WithClasses(variable),
		))
	}
	for _, colorName := range []string{
		"muted", "primary", "secondary", "accent", "warning", "error", "success",
	} {
		paletteChildren = append(paletteChildren, NewColorSample(
			fmt.Sprintf("text-%s on background", colorName),
			textual.WithClasses(fmt.Sprintf("text-%s background hover-surface", colorName)),
		))
	}
	for _, colorName := range []string{
		"primary", "secondary", "accent", "warning", "error", "success",
	} {
		paletteChildren = append(paletteChildren, NewColorSample(
			fmt.Sprintf("text-%s on %s-muted", colorName, colorName),
			textual.WithClasses(fmt.Sprintf("text-%s %s-muted", colorName, colorName)),
		))
	}
	palette := textual.NewGrid(
		textual.WithID("palette"),
		textual.WithChildren(paletteChildren...),
	)

	// Python: ThemeList(id="theme-list") — an OptionList subclass whose
	// options are the app's available themes (added in ThemeList.OnMount).
	themeList := NewThemeList(textual.WithID("theme-list"))

	selectionList := textual.NewSelectionList(
		[]any{"Falken's Maze", 0, true},
		[]any{"Black Jack", 1},
		[]any{"Gin Rummy", 2},
		[]any{"Hearts", 3},
		[]any{"Bridge", 4},
		[]any{"Checkers", 5},
		[]any{"Chess", 6, true},
		[]any{"Poker", 7},
		[]any{"Fighter Combat", 8, true},
	)
	radioSet := textual.NewRadioSet(
		"Amanda",
		"Connor MacLeod",
		"Duncan MacLeod",
		"Heather MacLeod",
		"Joe Dawson",
		"Kurgan, [bold italic red]The[/]",
		"Methos",
		"Rachel Ellenstein",
		"Ramírez",
	)
	selectWidget := textual.NewSelect([]textual.SelectOption{
		{Prompt: "foo", Value: "foo"},
		{Prompt: "bar", Value: "bar"},
		{Prompt: "baz", Value: "baz"},
		{Prompt: "qux", Value: "qux"},
	})
	collapsible := textual.NewCollapsible(
		textual.WithCollapsibleTitle("An interesting story."),
		textual.WithCollapsibleChildren(textual.NewLabel("Interesting but verbose story.")),
	)

	progress := textual.NewProgressBar(textual.WithProgressBarTotal(100))
	progress.Advance(70)

	richLog := textual.NewRichLog(
		textual.WithRichLogHighlight(true),
		textual.WithRichLogMarkup(true),
	)
	richLog.Write("Hello, world!")

	markdownViewer := textual.NewMarkdownViewer(exampleMarkdown)

	buttons := textual.NewHorizontal(
		textual.WithID("buttons"),
		textual.WithChildren(
			textual.NewButton("Button 0"),
			textual.NewButton("Button 1", textual.WithButtonVariant("primary")),
			textual.NewButtonSuccess("Success 2"),
			textual.NewButtonError("Error 3"),
			textual.NewButtonWarning("Warning 4"),
		),
	)
	labelVariants := textual.NewHorizontal(
		textual.WithID("label-variants"),
		textual.WithChildren(
			textual.NewLabel("Primary", textual.WithLabelVariant("primary")),
			textual.NewLabel("Secondary", textual.WithLabelVariant("secondary")),
			textual.NewLabel("Accent", textual.WithLabelVariant("accent")),
			textual.NewLabel("Warning", textual.WithLabelVariant("warning")),
			textual.NewLabel("Error", textual.WithLabelVariant("error")),
			textual.NewLabel("Success", textual.WithLabelVariant("success")),
		),
	)

	tabbed := textual.NewTabbedContent(
		"Foods", "Drinks", "Desserts", "Extras",
		textual.WithChildren(
			textual.NewOptionList("Pizza", "Pasta", "Salad", "Soup"),
			textual.NewOptionList("Coke", "Sprite", "Fanta", "Root Beer"),
			textual.NewOptionList("Ice Cream", "Chocolate", "Cake", "Pie"),
			textual.NewOptionList("Extra 1", "Extra 2", "Extra 3", "Extra 4"),
		),
	)
	menu := textual.NewContainer(textual.WithID("menu"), textual.WithChildren(tabbed))
	menu.SetBorderTitle("Menu")

	maskedInput := textual.NewMaskedInput("9999-9999-9999-9999;0")
	input := textual.NewInput(textual.WithInputPlaceholder("Hello, world!"))
	textArea := textual.NewTextArea(loremIpsum)

	tree := textual.NewTree("Dune", nil)
	tree.Root.Expand()
	characters := tree.Root.Add("Characters", nil, textual.WithNodeExpand(true))
	characters.AddLeaf("Paul", nil)
	characters.AddLeaf("Jessica", nil)
	characters.AddLeaf("Chani", nil)

	table := textual.NewDataTable(
		textual.WithDataTableZebraStripes(true),
		textual.WithDataTableFixedColumns(1),
		textual.WithDataTableCursorType(textual.CursorTypeRow),
	)
	columnHeaders := make([]any, len(headers))
	for index, header := range headers {
		columnHeaders[index] = header
	}
	if _, err := table.AddColumns(columnHeaders...); err != nil {
		panic(err)
	}
	if _, err := table.AddRows(rows); err != nil {
		panic(err)
	}

	listView := textual.NewListView(
		textual.NewListItem(textual.NewLabel("One")),
		textual.NewListItem(textual.NewLabel("Two")),
		textual.NewListItem(textual.NewLabel("Three")),
	)

	fruitList := textual.NewOptionList(
		"Aerilon",
		"Aquaria",
		"Canceron",
		"Caprica",
		"Gemenon",
		"Leonis",
		"Libran",
		"Picon",
		"Sagittaron",
		"Scorpia",
		"Tauron",
		"Virgon",
	)

	widgetList := textual.NewVerticalScroll(
		textual.WithID("widget-list"),
		textual.WithCanFocus(false),
		textual.WithChildren(
			textual.NewSwitch(),
			textual.NewToggleButton("Toggle Button"),
			selectionList,
			radioSet,
			selectWidget,
			collapsible,
			progress,
			richLog,
			markdownViewer,
			buttons,
			labelVariants,
			menu,
			maskedInput,
			input,
			textArea,
			tree,
			table,
			listView,
			fruitList,
		),
	)

	return []any{
		palette,
		textual.NewHeader(
			textual.WithHeaderShowClock(true),
			textual.WithHeaderIcon("🐟"),
		),
		themeList,
		widgetList,
		textual.NewFooter(),
	}
}

// OnMount sets the light theme and selects some TextArea text (Python:
// on_mount).
func (a *ChangingThemeApp) OnMount(_ *textual.Mount) {
	_ = a.SetTheme("textual-light")

	node, err := a.QueryOne(textual.QueryTypeOf[*textual.TextArea]())
	if err != nil {
		return
	}
	textArea, ok := node.(*textual.TextArea)
	if !ok {
		return
	}
	_ = textArea.SetSelection(textual.NewTextAreaSelection(
		textual.NewLocation(0, 0),
		textual.NewLocation(1, 10),
	))
}

// OnOptionListOptionHighlighted changes the app theme when a theme is
// highlighted in the theme list (Python: @on(ThemeList.OptionHighlighted,
// selector="#theme-list")).
func (a *ChangingThemeApp) OnOptionListOptionHighlighted(event *textual.OptionListOptionHighlighted) {
	if event == nil || event.OptionList == nil || event.OptionList.ID() != "theme-list" {
		return
	}
	themeName := "textual-dark"
	if event.OptionID != nil {
		themeName = *event.OptionID
	} else if event.Option != nil && event.Option.ID != nil {
		themeName = *event.Option.ID
	}
	_ = a.SetTheme(themeName)
}

// ActionToggleDark toggles between the textual-light and textual-dark themes
// (Python: action_toggle_dark).
func (a *ChangingThemeApp) ActionToggleDark() {
	if a.Theme() == "textual-dark" {
		_ = a.SetTheme("textual-light")
	} else {
		_ = a.SetTheme("textual-dark")
	}
}

// ActionTogglePanel toggles the panel class on the widget gallery (Python:
// action_toggle_panel).
func (a *ChangingThemeApp) ActionTogglePanel() {
	if query, err := a.Query("#widget-list"); err == nil {
		query.ToggleClass("panel")
	}
}

// ActionToggleBorder toggles the border on the widgets in the gallery
// (Python: action_toggle_border).
func (a *ChangingThemeApp) ActionToggleBorder() {
	if query, err := a.Query("#widget-list > *"); err == nil {
		query.ToggleClass("no-border")
	}
}

// ActionInvalidTheme sets an invalid theme to test exception handling
// (Python: action_invalid_theme).
func (a *ChangingThemeApp) ActionInvalidTheme() error {
	return a.SetTheme("not-a-theme")
}

// ActionWidgetSearch opens the command palette listing every widget in the
// gallery (Python: action_widget_search).
func (a *ChangingThemeApp) ActionWidgetSearch() {
	query, err := a.Query("#widget-list > *")
	if err != nil {
		return
	}
	widgets := query.Nodes()
	commands := make([]textual.CommandListItem, 0, len(widgets))
	for _, widget := range widgets {
		name := ""
		if namer, ok := widget.(interface{ CSSTypeName() string }); ok {
			name = namer.CSSTypeName()
		}
		var callback any = func() {}
		if focusable, ok := widget.(interface{ AllowFocus() bool }); ok && focusable.AllowFocus() {
			target := widget
			callback = func() { a.SetFocus(target) }
		}
		commands = append(commands, textual.SimpleCommandTuple3{
			Name:     name,
			Callback: callback,
			HelpText: "Focus on " + name,
		})
	}
	_, _ = a.SearchCommands(commands, "Search for a widget...")
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewChangingThemeApp()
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

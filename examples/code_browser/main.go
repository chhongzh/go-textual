// Port of ref/textual/examples/code_browser.py
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"unicode/utf8"

	richtraceback "github.com/chhongzh/go-rich/traceback"
	textual "github.com/chhongzh/go-textualize"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// codeBrowserCSS is code_browser.tcss, embedded verbatim.
//
//go:embed code_browser.tcss
var codeBrowserCSS string

// CodeBrowser is the Textual code browser app (Python: CodeBrowser).
type CodeBrowser struct {
	textual.App

	showTree *txreactive.Reactive[bool]
	path     *txreactive.Reactive[*string]

	// root is the path passed to compose (Python: sys.argv[1] or "./").
	root string
}

// NewCodeBrowser creates the CodeBrowser app, rooted at path.
func NewCodeBrowser(path string) *CodeBrowser {
	app := &CodeBrowser{}
	app.Init(app,
		textual.WithAppCSS(codeBrowserCSS),
		textual.WithAppBindings(
			txbinding.NewBinding("f", "toggle_files", txbinding.WithBindingDescription("Toggle Files")),
			txbinding.NewBinding("q", "quit", txbinding.WithBindingDescription("Quit")),
		),
	)

	// show_tree = var(True); watch_show_tree calls set_class(show_tree, "-show-tree").
	app.showTree = txreactive.NewVar(true, txreactive.WithReactiveToggleClass("-show-tree"))
	if err := app.showTree.Bind(app, "show_tree"); err != nil {
		panic(err)
	}
	// Initialise the reactive now so the "-show-tree" class is present before
	// the app starts (Python's initial watcher run happens on mount).
	if err := app.showTree.Initialize(); err != nil {
		panic(err)
	}

	// path: reactive[str | None] = reactive(None).
	app.path = txreactive.NewReactive[*string](nil, txreactive.WithReactiveInit(false))
	if err := app.path.Bind(app, "path"); err != nil {
		panic(err)
	}
	_ = app.path.Watch(func(value *string) {
		app.watchPath(value)
	})

	app.root = path
	return app
}

// Compose composes the UI (Python: compose).
func (a *CodeBrowser) Compose() []any {
	path := a.root
	if path == "" {
		path = "./"
	}
	codeView := textual.NewVerticalScroll(
		textual.WithID("code-view"),
		textual.WithChildren(
			textual.NewStatic("", textual.WithID("code"), textual.WithStaticExpand(true)),
		),
	)
	container := textual.NewContainer(
		textual.WithChildren(
			textual.NewDirectoryTree(path, textual.WithID("tree-view")),
			codeView,
		),
	)
	return []any{
		textual.NewHeader(),
		container,
		textual.NewFooter(),
	}
}

// OnMount focuses the directory tree and subscribes to theme changes
// (Python: on_mount).
func (a *CodeBrowser) OnMount(_ *textual.Mount) {
	if node, err := a.QueryOne(textual.QueryTypeOf[*textual.DirectoryTree]()); err == nil {
		if tree, ok := node.(*textual.DirectoryTree); ok {
			tree.Focus()
		}
	}
	// Python subscribes to theme_changed_signal; the Go port exposes the theme
	// reactive instead. The signal is published with call_next in Python, so
	// the re-highlight is also deferred via CallNext.
	_ = a.ThemeReactive().Watch(func(oldName, newName string) {
		a.CallNext(func() { a.watchPath(a.pathValue()) })
	})
	// Python's reactive watcher runs watch_path(None) on mount.
	a.watchPath(a.pathValue())
}

// pathValue returns the current path value (nil before a file is selected).
func (a *CodeBrowser) pathValue() *string {
	if a.path == nil {
		return nil
	}
	return a.path.Get()
}

// OnDirectoryTreeFileSelected is called when the user clicks a file in the
// directory tree (Python: on_directory_tree_file_selected).
func (a *CodeBrowser) OnDirectoryTreeFileSelected(event *textual.DirectoryTreeFileSelected) {
	if event == nil {
		return
	}
	event.Stop()
	selected := event.Path
	_ = a.path.Set(&selected)
}

func (a *CodeBrowser) codeStatic() *textual.Static {
	node, err := a.QueryOne("#code", textual.QueryTypeOf[*textual.Static]())
	if err != nil {
		return nil
	}
	codeView, _ := node.(*textual.Static)
	return codeView
}

// watchPath is called when the selected path changes (Python: watch_path).
func (a *CodeBrowser) watchPath(path *string) {
	codeView := a.codeStatic()
	if codeView == nil {
		return
	}
	if path == nil {
		_ = codeView.Update("")
		return
	}
	data, err := os.ReadFile(*path)
	if err == nil && !utf8.Valid(data) {
		err = fmt.Errorf("'utf-8' codec can't decode file %s: invalid UTF-8", *path)
	}
	if err != nil {
		traceback := richtraceback.TracebackFromError(err,
			richtraceback.WithTracebackTheme("github-dark"),
			richtraceback.WithTracebackWidth(-1), // width=None
		)
		_ = codeView.Update(traceback)
		_ = a.SetSubTitle("ERROR")
		return
	}
	syntax := textual.Highlight(string(data), textual.WithHighlightPath(*path))
	_ = codeView.Update(syntax)
	if node, err := a.QueryOne("#code-view"); err == nil {
		if scroller, ok := node.(interface {
			ScrollHome(options ...textual.ScrollOption)
		}); ok {
			scroller.ScrollHome(textual.WithScrollAnimate(false))
		}
	}
	_ = a.SetSubTitle(*path)
}

// ActionToggleFiles is called in response to the "f" key binding
// (Python: action_toggle_files).
func (a *CodeBrowser) ActionToggleFiles() {
	_ = a.showTree.Set(!a.showTree.Get())
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	path := "./"
	if flag.NArg() > 0 {
		path = flag.Arg(0)
	}
	app := NewCodeBrowser(path)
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

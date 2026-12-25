// Port of ref/textual/examples/markdown.py
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	textual "github.com/chhongzh/go-textualize"
	txbinding "github.com/chhongzh/go-textualize/binding"
)

// exampleAssets embeds the documents from ref/textual/examples so relative
// links (demo.md -> ./example.md) resolve without touching the OS filesystem.
//
//go:embed demo.md example.md
var exampleAssets embed.FS

// MarkdownApp is a simple Markdown viewer application.
type MarkdownApp struct {
	textual.App

	// Path is the document to display (Python: path = var(...)).
	Path string
	// FS holds the documents and serves relative links (defaults to
	// exampleAssets).
	FS fs.FS
}

// NewMarkdownApp creates a MarkdownApp that opens path from the embedded
// example assets.
func NewMarkdownApp(path string) *MarkdownApp {
	return NewMarkdownAppFS(path, exampleAssets)
}

// NewMarkdownAppFS creates a MarkdownApp that opens path from filesystem fsys.
func NewMarkdownAppFS(path string, fsys fs.FS) *MarkdownApp {
	app := &MarkdownApp{Path: path, FS: fsys}
	app.Init(app)
	return app
}

// DOMBindings returns the app's key bindings (Python: BINDINGS).
func (a *MarkdownApp) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding(
			"t",
			"toggle_table_of_contents",
			txbinding.WithBindingDescription("TOC"),
			txbinding.WithBindingTooltip("Toggle the Table of Contents Panel"),
		),
		txbinding.NewBinding(
			"b",
			"back",
			txbinding.WithBindingDescription("Back"),
			txbinding.WithBindingTooltip("Navigate back"),
		),
		txbinding.NewBinding(
			"f",
			"forward",
			txbinding.WithBindingDescription("Forward"),
			txbinding.WithBindingTooltip("Navigate forward"),
		),
	}
}

// markdownViewer returns the Markdown widget (Python: markdown_viewer property).
func (a *MarkdownApp) markdownViewer() *textual.MarkdownViewer {
	node, err := a.QueryOne("MarkdownViewer")
	if err != nil {
		return nil
	}
	viewer, _ := node.(*textual.MarkdownViewer)
	return viewer
}

// Compose builds the app's widgets (Python: compose).
func (a *MarkdownApp) Compose() []any {
	return []any{
		textual.NewFooter(),
		textual.NewMarkdownViewer(textual.WithMarkdownViewerFS(a.FS)),
	}
}

// OnMount goes to the first path when the app starts (Python: async on_mount).
//
// Python awaits markdown_viewer.go(path) inside async on_mount. The Go port is
// synchronous: Go dispatches the app's Mount event after the composed widget
// tree has finished mounting, so the viewer can be queried directly.
func (a *MarkdownApp) OnMount(_ *textual.Mount) {
	viewer := a.markdownViewer()
	if viewer == nil {
		return
	}
	if err := viewer.Go(a.Path); err != nil {
		a.ExitWith(nil, 0, "Unable to load "+strconv.Quote(a.Path))
	}
}

// OnMarkdownViewerNavigatorUpdated refreshes bindings for forward / back when
// the document changes (Python: on_markdown_viewer_navigator_updated).
func (a *MarkdownApp) OnMarkdownViewerNavigatorUpdated() {
	a.RefreshBindings()
}

// ActionToggleTableOfContents toggles display of the table of contents
// (Python: action_toggle_table_of_contents).
func (a *MarkdownApp) ActionToggleTableOfContents() {
	viewer := a.markdownViewer()
	if viewer == nil {
		return
	}
	_ = viewer.SetShowTableOfContents(!viewer.ShowTableOfContents())
}

// ActionBack navigates backwards (Python: async action_back).
func (a *MarkdownApp) ActionBack() {
	if viewer := a.markdownViewer(); viewer != nil {
		_ = viewer.Back()
	}
}

// ActionForward navigates forwards (Python: async action_forward).
func (a *MarkdownApp) ActionForward() {
	if viewer := a.markdownViewer(); viewer != nil {
		_ = viewer.Forward()
	}
}

// CheckAction checks if certain actions can be performed (Python: check_action).
func (a *MarkdownApp) CheckAction(action string, _ ...any) *bool {
	viewer := a.markdownViewer()
	if viewer == nil {
		enabled := true
		return &enabled
	}
	navigator := viewer.Navigator()
	if action == "forward" && navigator.End() {
		// Disable footer link if we can't go forward.
		return nil
	}
	if action == "back" && navigator.Start() {
		// Disable footer link if we can't go backward.
		return nil
	}
	// All other keys display as normal.
	enabled := true
	return &enabled
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	// Python:
	//   app = MarkdownApp()
	//   if len(argv) > 1 and Path(argv[1]).exists():
	//       app.path = Path(argv[1])
	//
	// The embedded assets serve the default documents; when an existing file
	// is supplied on the command line its directory becomes the filesystem so
	// relative links resolve next to that file.
	path := "demo.md"
	var fsys fs.FS = exampleAssets
	if flag.NArg() > 0 {
		if info, err := os.Stat(flag.Arg(0)); err == nil && !info.IsDir() {
			absolute, err := filepath.Abs(flag.Arg(0))
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fsys = os.DirFS(filepath.Dir(absolute))
			path = filepath.Base(absolute)
		}
	}

	app := NewMarkdownAppFS(path, fsys)
	if *testMode {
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
		return
	}
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

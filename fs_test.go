package textual

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

func TestCSSFSSource(t *testing.T) {
	assets := fstest.MapFS{
		"app.tcss":    &fstest.MapFile{Data: []byte("Screen {\r\n    background: red;\r\n}\r\n")},
		"extra.tcss":  &fstest.MapFile{Data: []byte("Static {\r\n    color: green;\r\n}\r\n")},
		"bad.tcss":    &fstest.MapFile{Data: []byte{0xff, 0xfe}},
		"sub/deep.md": &fstest.MapFile{Data: []byte("sub")},
	}

	t.Run("CSSPathFS", func(t *testing.T) {
		value := CSSFS{FS: assets, Paths: []string{"app.tcss", "extra.tcss"}}
		if got := value.CSSPaths(); len(got) != 2 || got[0] != "app.tcss" || got[1] != "extra.tcss" {
			t.Errorf("CSSPaths() = %v", got)
		}
		got, err := CSSPathTypeAsList(value)
		if err != nil || len(got) != 2 || got[0] != "app.tcss" {
			t.Errorf("CSSPathTypeAsList(CSSFS) = (%v, %v)", got, err)
		}
		got, err = CSSPathTypeAsList(&CSSFS{FS: assets, Paths: []string{"app.tcss"}})
		if err != nil || len(got) != 1 || got[0] != "app.tcss" {
			t.Errorf("CSSPathTypeAsList(*CSSFS) = (%v, %v)", got, err)
		}
		if got, err := CSSPathTypeAsList((*CSSFS)(nil)); err == nil {
			t.Errorf("CSSPathTypeAsList(nil *CSSFS) = %v, want error", got)
		}
		if got, err := CSSPathTypeAsList(CSSFS{}); err != nil || len(got) != 0 {
			t.Errorf("CSSPathTypeAsList(empty CSSFS) = (%v, %v)", got, err)
		}
		if got := value.String(); got != "app.tcss,extra.tcss" {
			t.Errorf("String() = %q", got)
		}

		fsys, paths, ok := CSSPathFS(value)
		if !ok || fsys == nil || len(paths) != 2 || paths[0] != "app.tcss" {
			t.Errorf("CSSPathFS(CSSFS) = (%v, %v, %v)", fsys, paths, ok)
		}
		paths[0] = "mutated"
		if value.Paths[0] != "app.tcss" {
			t.Error("CSSPathFS returned the internal paths slice")
		}
		fsys, paths, ok = CSSPathFS(&value)
		if !ok || fsys == nil || len(paths) != 2 {
			t.Errorf("CSSPathFS(*CSSFS) = (%v, %v, %v)", fsys, paths, ok)
		}
		if _, _, valid := CSSPathFS((*CSSFS)(nil)); valid {
			t.Error("CSSPathFS(nil *CSSFS) ok = true")
		}
		if _, _, valid := CSSPathFS(CSSFS{Paths: []string{"a.tcss"}}); valid {
			t.Error("CSSPathFS(CSSFS with nil FS) ok = true")
		}
		if _, _, valid := CSSPathFS("app.tcss"); valid {
			t.Error("CSSPathFS(string) ok = true")
		}
		if _, _, valid := CSSPathFS(nil); valid {
			t.Error("CSSPathFS(nil) ok = true")
		}
		provider := cssTestFSSource{fsys: assets, paths: []string{"app.tcss"}}
		fsys, paths, ok = CSSPathFS(provider)
		if !ok || fsys == nil || len(paths) != 1 {
			t.Errorf("CSSPathFS(provider) = (%v, %v, %v)", fsys, paths, ok)
		}
		if _, _, ok := CSSPathFS(cssTestNilFSSource{}); ok {
			t.Error("CSSPathFS(provider without FS) ok = true")
		}
	})

	t.Run("WithAppCSSFS", func(t *testing.T) {
		config := appConfig{}
		option := WithAppCSSFS(assets, "app.tcss", "extra.tcss")
		option(&config)
		if !config.hasCSSPath {
			t.Error("hasCSSPath = false")
		}
		fsys, paths, ok := CSSPathFS(config.cssPath)
		if !ok || fsys == nil || len(paths) != 2 {
			t.Errorf("config.cssPath = (%v, %v, %v)", fsys, paths, ok)
		}
	})

	t.Run("Stylesheet FS", func(t *testing.T) {
		stylesheet := NewStylesheet(WithStylesheetFS(assets))
		if stylesheet.FS() == nil {
			t.Fatal("FS() = nil")
		}
		if err := stylesheet.Read("app.tcss"); err != nil {
			t.Fatalf("Read: %v", err)
		}
		if !stylesheet.HasSource("app.tcss", "") {
			t.Error("HasSource(app.tcss) = false")
		}
		source := stylesheet.Source[txcsstypes.CSSLocation{Path: "app.tcss"}]
		if source.Content != "Screen {\n    background: red;\n}\n" {
			t.Errorf("Content = %q", source.Content)
		}
		// Leading ./ and / and backslashes are normalised.
		for _, name := range []string{"./extra.tcss", "/extra.tcss", "sub/../extra.tcss"} {
			if err := stylesheet.Read(name); err != nil {
				t.Errorf("Read(%q): %v", name, err)
			}
		}
		if !stylesheet.HasSource("extra.tcss", "") {
			t.Error("normalised path did not record extra.tcss")
		}
		if err := stylesheet.Read("missing.tcss"); err == nil {
			t.Error("Read(missing) returned no error")
		} else if !strings.Contains(err.Error(), "unable to read CSS file 'missing.tcss'") {
			t.Errorf("missing error = %q", err.Error())
		}
		if err := stylesheet.Read("bad.tcss"); err == nil {
			t.Error("Read(invalid UTF-8) returned no error")
		}
		if err := stylesheet.Read(""); err == nil {
			t.Error("Read(empty) returned no error")
		}
		if err := stylesheet.Read("../escape.tcss"); err == nil {
			t.Error("Read(../escape) returned no error")
		}
		if err := stylesheet.ReadAll("app.tcss", "extra.tcss"); err != nil {
			t.Errorf("ReadAll: %v", err)
		}
		if err := stylesheet.ReadAll("app.tcss", "missing.tcss"); err == nil {
			t.Error("ReadAll with missing returned no error")
		}
		if err := stylesheet.Reparse(); err != nil {
			t.Errorf("Reparse: %v", err)
		}

		// Copy keeps the filesystem.
		copied := stylesheet.Copy()
		if copied.FS() == nil {
			t.Error("copied FS() = nil")
		}
		if err := copied.Read("app.tcss"); err != nil {
			t.Errorf("copied Read: %v", err)
		}
		if err := copied.Read("missing.tcss"); err == nil {
			t.Error("copied Read(missing) returned no error")
		}

		// SetFS(nil) restores OS reads.
		stylesheet.SetFS(nil)
		if stylesheet.FS() != nil {
			t.Error("FS() after SetFS(nil) != nil")
		}
		if err := stylesheet.Read("does-not-exist.tcss"); err == nil {
			t.Error("OS Read(missing) returned no error")
		}
		var nilStylesheet *Stylesheet
		nilStylesheet.SetFS(assets)
		if nilStylesheet.FS() != nil {
			t.Error("nil Stylesheet.FS() != nil")
		}
	})
}

type cssTestFSSource struct {
	fsys  fs.FS
	paths []string
}

func (c cssTestFSSource) StylesheetFS() fs.FS { return c.fsys }
func (c cssTestFSSource) CSSPaths() []string  { return append([]string(nil), c.paths...) }

type cssTestNilFSSource struct{}

func (cssTestNilFSSource) StylesheetFS() fs.FS { return nil }
func (cssTestNilFSSource) CSSPaths() []string  { return nil }

func TestMarkdownSourceFromFS(t *testing.T) {
	assets := fstest.MapFS{
		"demo.md":     &fstest.MapFile{Data: []byte("# Demo\r\n\r\nText\rLine\r\n")},
		"sub/doc.md":  &fstest.MapFile{Data: []byte("# Sub\n")},
		"empty.md":    &fstest.MapFile{Data: nil},
		"bad-path.md": &fstest.MapFile{Data: []byte("x")},
	}
	tests := []struct {
		name     string
		fsys     fs.FS
		filename string
		want     string
		wantErr  bool
	}{
		{"plain", assets, "demo.md", "# Demo\n\nText\nLine\n", false},
		{"leading dot slash", assets, "./demo.md", "# Demo\n\nText\nLine\n", false},
		{"leading slash", assets, "/demo.md", "# Demo\n\nText\nLine\n", false},
		{"backslash", assets, "sub\\doc.md", "# Sub\n", false},
		{"clean", assets, "sub/../demo.md", "# Demo\n\nText\nLine\n", false},
		{"empty", assets, "empty.md", "", false},
		{"missing", assets, "missing.md", "", true},
		{"invalid path", assets, "../demo.md", "", true},
		{"empty path", assets, "", "", true},
		{"dot path", assets, ".", "", true},
		{"nil fs", nil, "demo.md", "", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := MarkdownSourceFromFS(test.fsys, test.filename)
			if test.wantErr {
				if err == nil {
					t.Fatalf("MarkdownSourceFromFS(%q) = %q, want error", test.filename, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("MarkdownSourceFromFS(%q): %v", test.filename, err)
			}
			if got != test.want {
				t.Errorf("MarkdownSourceFromFS(%q) = %q, want %q", test.filename, got, test.want)
			}
		})
	}
}

func TestWithMarkdownFSLoad(t *testing.T) {
	assets := fstest.MapFS{
		"demo.md": &fstest.MapFile{Data: []byte("# First\r\n\r\nBody text\r\n")},
		"two.md":  &fstest.MapFile{Data: []byte("# First\n\n## Second\n\nText\n")},
	}
	markdown := NewMarkdown("", WithMarkdownFS(assets))
	if markdown.SourceFS() == nil {
		t.Fatal("SourceFS() = nil")
	}
	app := mdNewApp(markdown)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		if err := markdown.Load("missing.md"); err == nil {
			t.Errorf("Load(missing) returned no error")
		}
		if err := markdown.Load("demo.md"); err != nil {
			t.Fatalf("Load(demo.md): %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := markdown.Source(); got != "# First\n\nBody text\n" {
			t.Errorf("Source() = %q", got)
		}
		if len(markdown.Children()) == 0 {
			t.Error("no blocks rendered from FS document")
		}
		// Anchor loading under the FS source.
		if err := markdown.Load("two.md#second"); err != nil {
			t.Fatalf("Load(two.md#second): %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := markdown.Source(); !strings.Contains(got, "## Second") {
			t.Errorf("Source() after anchored load = %q", got)
		}
		// WithMarkdownFS(nil) falls back to the OS filesystem and fails for
		// embedded paths.
		markdown.SetSourceFS(nil)
		if markdown.SourceFS() != nil {
			t.Error("SourceFS() after SetSourceFS(nil) != nil")
		}
		if err := markdown.Load("demo.md"); err == nil {
			t.Error("Load(demo.md) with OS fallback returned no error in temp cwd")
		}
		return nil
	})
}

func TestWithMarkdownViewerFS(t *testing.T) {
	assets := fstest.MapFS{
		"demo.md":    &fstest.MapFile{Data: []byte("# Demo\n\nSee [example](./example.md).\n")},
		"example.md": &fstest.MapFile{Data: []byte("# Example\n\nSome examples.\n")},
	}
	viewer := NewMarkdownViewer(WithMarkdownViewerFS(assets))
	if viewer.SourceFS() == nil {
		t.Fatal("viewer SourceFS() = nil")
	}
	var nilViewer *MarkdownViewer
	if nilViewer.SourceFS() != nil {
		t.Error("nil viewer SourceFS() != nil")
	}
	app := mdNewApp(viewer)
	mdRunApp(t, app, func(pilot *Pilot) error {
		if err := mdPause(pilot); err != nil {
			return err
		}
		document := viewer.Document()
		if document == nil {
			t.Fatal("Document() = nil")
		}
		if document.SourceFS() == nil {
			t.Error("Document().SourceFS() = nil (WithMarkdownViewerFS not passed through)")
		}
		if err := viewer.Go("demo.md"); err != nil {
			t.Fatalf("Go(demo.md): %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := document.Source(); !strings.Contains(got, "# Demo") {
			t.Errorf("document source after Go(demo.md) = %q", got)
		}
		if err := viewer.Go("example.md"); err != nil {
			t.Fatalf("Go(example.md): %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := document.Source(); !strings.Contains(got, "# Example") {
			t.Errorf("document source after Go(example.md) = %q", got)
		}
		if err := viewer.Back(); err != nil {
			t.Fatalf("Back: %v", err)
		}
		if err := mdPause(pilot); err != nil {
			return err
		}
		if got := document.Source(); !strings.Contains(got, "# Demo") {
			t.Errorf("document source after Back = %q", got)
		}
		if err := viewer.Go("missing.md"); err == nil {
			t.Error("Go(missing.md) returned no error")
		}
		var nilMarkdown *Markdown
		nilMarkdown.SetSourceFS(assets)
		if nilMarkdown.SourceFS() != nil {
			t.Error("nil Markdown.SourceFS() != nil")
		}
		return nil
	})
}

func TestMarkdownFSStillUsesOSWhenUnset(t *testing.T) {
	markdown := NewMarkdown("")
	if markdown.SourceFS() != nil {
		t.Error("default SourceFS() != nil")
	}
	// A nil fs.FS passed to WithMarkdownFS behaves as the OS filesystem.
	markdown = NewMarkdown("", WithMarkdownFS(nil))
	if markdown.SourceFS() != nil {
		t.Error("WithMarkdownFS(nil) SourceFS() != nil")
	}
}

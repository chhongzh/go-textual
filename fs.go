package textual

// fs.go adds io/fs based sources for CSS stylesheets and Markdown documents.
//
// Go programs commonly embed assets with embed.FS (or read them from an
// arbitrary fs.FS). Python rich/textual reads CSS and Markdown from the OS
// filesystem via pathlib; the helpers here provide the idiomatic Go
// equivalent:
//
//   - CSSFS pairs an fs.FS with the paths of CSS files inside it.
//   - WithAppCSSFS sets the app CSS path from an fs.FS (an AppOption).
//   - WithStylesheetFS / Stylesheet.SetFS configure a Stylesheet to read CSS
//     from an fs.FS.
//   - WithMarkdownFS / WithMarkdownViewerFS configure Markdown and
//     MarkdownViewer to load documents from an fs.FS.
//   - MarkdownSourceFromFS reads and normalises a Markdown document from an
//     fs.FS.
//
// App wiring note: App currently resolves its cssPath through
// appCSSPaths/CSSPathTypeAsList and reads files with Stylesheet.ReadAll. To
// complete WithAppCSSFS support, app init/prelude (app.go) should detect a
// CSSFS value (CSSPathFS) and call Stylesheet.SetFS with the embedded
// filesystem before loading its paths. CSSFS also implements CSSPaths() so
// CSSPathTypeAsList can extract the paths without further changes.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// CSSFS pairs an fs.FS with the CSS file paths inside it.
//
// Paths are slash-separated names relative to the root of FS (the format
// accepted by embed.FS and fs.ReadFile). The zero value has a nil FS and no
// paths.
type CSSFS struct {
	FS    fs.FS
	Paths []string
}

// CSSPaths returns the CSS paths contained in the filesystem source.
func (c CSSFS) CSSPaths() []string { return append([]string(nil), c.Paths...) }

// StylesheetFS returns the filesystem holding the CSS files.
func (c CSSFS) StylesheetFS() fs.FS { return c.FS }

// String implements fmt.Stringer for diagnostics (the paths joined with
// commas).
func (c CSSFS) String() string { return strings.Join(c.Paths, ",") }

// CSSPathFS extracts the filesystem and paths from a CSS path value.
//
// It recognises CSSFS, *CSSFS and values implementing
//
//	interface {
//	    StylesheetFS() fs.FS
//	    CSSPaths() []string
//	}
//
// The boolean result reports whether value carried an fs.FS source.
func CSSPathFS(value any) (fs.FS, []string, bool) {
	switch typed := value.(type) {
	case CSSFS:
		return typed.FS, append([]string(nil), typed.Paths...), typed.FS != nil
	case *CSSFS:
		if typed == nil || typed.FS == nil {
			return nil, nil, false
		}
		return typed.FS, append([]string(nil), typed.Paths...), true
	case interface {
		StylesheetFS() fs.FS
		CSSPaths() []string
	}:
		if typed == nil {
			return nil, nil, false
		}
		fsys := typed.StylesheetFS()
		if fsys == nil {
			return nil, typed.CSSPaths(), false
		}
		return fsys, typed.CSSPaths(), true
	}
	return nil, nil, false
}

// WithAppCSSFS sets the app CSS filesystem and the CSS file paths inside it.
//
// It is the io/fs counterpart of WithAppCSSPath(s) and is intended for
// embedded assets:
//
//	//go:embed *.tcss
//	var cssFiles embed.FS
//
//	app := &MyApp{}
//	app.App.Init(app, textual.WithAppCSSFS(cssFiles, "app.tcss"))
//
// Note: full support requires app.go to recognise CSSFS (using CSSPathFS)
// and call Stylesheet.SetFS before loading the paths; see the file comment.
func WithAppCSSFS(fsys fs.FS, paths ...string) AppOption {
	copied := append([]string(nil), paths...)
	return func(config *appConfig) {
		config.cssPath = CSSFS{FS: fsys, Paths: copied}
		config.hasCSSPath = true
	}
}

// WithStylesheetFS configures a Stylesheet to read CSS files from fsys.
//
// When fsys is non-nil, Stylesheet.Read and ReadAll resolve paths against
// fsys (slash-separated, relative to its root) instead of the OS filesystem.
// Passing nil restores OS filesystem reads.
func WithStylesheetFS(fsys fs.FS) StylesheetOption {
	return func(stylesheet *Stylesheet) {
		stylesheet.SetFS(fsys)
	}
}

// SetFS sets the filesystem used to read CSS files (nil for the OS
// filesystem).
func (s *Stylesheet) SetFS(fsys fs.FS) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.fsys = fsys
	s.mu.Unlock()
}

// FS returns the filesystem used to read CSS files, or nil for the OS
// filesystem.
func (s *Stylesheet) FS() fs.FS {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fsys
}

// cssFSValidPath normalises a CSS path for use with fs.FS and reports whether
// it is valid. Leading "./" and "/" are stripped and backslashes are treated
// as path separators.
func cssFSValidPath(filename string) (string, bool) {
	name := strings.ReplaceAll(filename, "\\", "/")
	name = strings.TrimLeft(name, "/")
	name = path.Clean(name)
	if name == "." || name == "" || !fs.ValidPath(name) {
		return "", false
	}
	return name, true
}

// fsCleanAssetPath normalises a document path for use with fs.FS.
func fsCleanAssetPath(filename string) (string, bool) {
	name := strings.ReplaceAll(filename, "\\", "/")
	name = strings.TrimLeft(name, "/")
	name = path.Clean(name)
	if name == "." || name == "" || !fs.ValidPath(name) {
		return "", false
	}
	return name, true
}

// MarkdownSourceFromFS reads a Markdown document from fsys and normalises its
// line endings to "\n" (matching Markdown.Load's text-mode read).
//
// filename is slash-separated and relative to the root of fsys; a leading
// "./" or "/" is ignored.
func MarkdownSourceFromFS(fsys fs.FS, filename string) (string, error) {
	if fsys == nil {
		return "", errors.New("textual: nil filesystem")
	}
	name, ok := fsCleanAssetPath(filename)
	if !ok {
		return "", &fs.PathError{Op: "read", Path: filename, Err: fs.ErrInvalid}
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return "", fmt.Errorf("read markdown source %s: %w", name, err)
	}
	text := string(data)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text, nil
}

// WithMarkdownFS sets the filesystem used by Markdown.Load to read Markdown
// documents (nil for the OS filesystem).
//
// It is the io/fs counterpart of the path argument to Markdown.Load:
//
//	//go:embed *.md
//	var docs embed.FS
//
//	markdown := textual.NewMarkdown(textual.WithMarkdownFS(docs))
//	_ = markdown.Load("demo.md")
func WithMarkdownFS(fsys fs.FS) MarkdownOption {
	return func(config *markdownConfig) { config.sourceFS = fsys }
}

// WithMarkdownViewerFS sets the filesystem used by the MarkdownViewer's
// document to read Markdown files (and therefore by Viewer.Go / Back /
// Forward). The viewer passes it on to the composed Markdown widget.
func WithMarkdownViewerFS(fsys fs.FS) MarkdownViewerOption {
	return func(config *markdownViewerConfig) { config.sourceFS = fsys }
}

// SourceFS returns the filesystem used by Markdown.Load, or nil for the OS
// filesystem.
func (m *Markdown) SourceFS() fs.FS {
	if m == nil {
		return nil
	}
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	return m.sourceFS
}

// SetSourceFS sets (or clears, with nil) the filesystem used by
// Markdown.Load.
func (m *Markdown) SetSourceFS(fsys fs.FS) {
	if m == nil {
		return
	}
	m.stateMu.Lock()
	m.sourceFS = fsys
	m.stateMu.Unlock()
}

// SourceFS returns the filesystem passed to WithMarkdownViewerFS, or nil for
// the OS filesystem.
func (v *MarkdownViewer) SourceFS() fs.FS {
	if v == nil {
		return nil
	}
	return v.sourceFS
}

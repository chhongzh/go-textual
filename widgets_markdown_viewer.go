package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// widgets_markdown_viewer.go is a faithful Go port of textual/widgets/_markdown_viewer.py
// and the MarkdownViewer / Navigator parts of textual/widgets/_markdown.py.

// ---------------------------------------------------------------------------
// Navigator
// ---------------------------------------------------------------------------

// Navigator manages a stack of paths like a browser (Python's Navigator).
type Navigator struct {
	// Stack is the history of visited locations.
	Stack []string
	// Index is the current position in the stack.
	Index int
}

// NewNavigator creates a Navigator.
func NewNavigator() *Navigator {
	return &Navigator{Stack: []string{}, Index: 0}
}

// Location returns the current location (Python's location property).
func (n *Navigator) Location() string {
	if n == nil || len(n.Stack) == 0 {
		return "."
	}
	index := n.Index
	if index < 0 {
		index = 0
	}
	if index >= len(n.Stack) {
		index = len(n.Stack) - 1
	}
	return n.Stack[index]
}

// Start reports whether the current location is at the start of the stack
// (Python's start property).
func (n *Navigator) Start() bool {
	if n == nil {
		return true
	}
	return n.Index == 0
}

// End reports whether the current location is at the end of the stack
// (Python's end property).
func (n *Navigator) End() bool {
	if n == nil {
		return true
	}
	return n.Index >= len(n.Stack)-1
}

// Go goes to a new document and returns the new location (Python's go).
func (n *Navigator) Go(path string) string {
	location, anchor := MarkdownSanitizeLocation(path)
	if location == "." && anchor != "" {
		currentFile, _ := MarkdownSanitizeLocation(n.Location())
		path = currentFile + "#" + anchor
	}
	newPath := mdPathJoin(mdPathParent(n.Location()), path)
	if n.Index+1 < len(n.Stack) {
		truncated := make([]string, n.Index+1)
		copy(truncated, n.Stack[:n.Index+1])
		n.Stack = truncated
	}
	newPath = mdPathAbsolute(newPath)
	n.Stack = append(n.Stack, newPath)
	n.Index = len(n.Stack) - 1
	return newPath
}

// Back goes back in the stack, returning true if the location changed
// (Python's back).
func (n *Navigator) Back() bool {
	if n != nil && n.Index != 0 {
		n.Index--
		return true
	}
	return false
}

// Forward goes forward in the stack, returning true if the location changed
// (Python's forward).
func (n *Navigator) Forward() bool {
	if n != nil && n.Index < len(n.Stack)-1 {
		n.Index++
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// MarkdownViewer messages
// ---------------------------------------------------------------------------

// MarkdownViewerNavigatorUpdated is posted when the navigator changes
// (Python's MarkdownViewer.NavigatorUpdated).
type MarkdownViewerNavigatorUpdated struct {
	Message
}

// NewMarkdownViewerNavigatorUpdated creates a MarkdownViewerNavigatorUpdated
// message.
func NewMarkdownViewerNavigatorUpdated() *MarkdownViewerNavigatorUpdated {
	message := &MarkdownViewerNavigatorUpdated{}
	InitMessage(message)
	return message
}

// ---------------------------------------------------------------------------
// MarkdownViewer
// ---------------------------------------------------------------------------

const markdownViewerDefaultCSS = `
    MarkdownViewer {
        height: 1fr;
        scrollbar-gutter: stable;
        background: $surface;
        & > MarkdownTableOfContents {
            display: none;
            dock:left;
        }
    }

    MarkdownViewer.-show-table-of-contents > MarkdownTableOfContents {
        display: block;
    }
    `

// markdownViewerConfig holds the keyword arguments of MarkdownViewer.__init__
// that are not Widget options.
type markdownViewerConfig struct {
	showTableOfContents bool
	parserFactory       func() *MarkdownIt
	openLinks           bool
	sourceFS            fs.FS
}

// MarkdownViewerOption configures a MarkdownViewer.
type MarkdownViewerOption func(*markdownViewerConfig)

// WithMarkdownViewerShowTableOfContents sets whether the table of contents is
// shown (Python's show_table_of_contents argument, default true).
func WithMarkdownViewerShowTableOfContents(show bool) MarkdownViewerOption {
	return func(config *markdownViewerConfig) { config.showTableOfContents = show }
}

// WithMarkdownViewerParserFactory sets the MarkdownIt parser factory (Python's
// parser_factory argument).
func WithMarkdownViewerParserFactory(factory func() *MarkdownIt) MarkdownViewerOption {
	return func(config *markdownViewerConfig) { config.parserFactory = factory }
}

// WithMarkdownViewerOpenLinks sets whether links open automatically (Python's
// open_links argument, default true).
func WithMarkdownViewerOpenLinks(openLinks bool) MarkdownViewerOption {
	return func(config *markdownViewerConfig) { config.openLinks = openLinks }
}

// MarkdownViewer is a Markdown viewer widget (Python's MarkdownViewer).
//
// The constructor accepts options of type string (the markdown document, or
// *string for an optional value), MarkdownViewerOption and WidgetOption:
//
//	NewMarkdownViewer("# Hello", WithMarkdownViewerOpenLinks(false))
//	NewMarkdownViewer()
type MarkdownViewer struct {
	VerticalScroll

	initialMarkdown *string
	parserFactory   func() *MarkdownIt
	openLinks       bool
	sourceFS        fs.FS

	showTableOfContentsReactive *txreactive.Reactive[bool]
	topBlockReactive            *txreactive.Reactive[string]
	navigatorReactive           *txreactive.Reactive[*Navigator]
}

// InitMarkdownViewer initialises an embedded MarkdownViewer for owner.
func (v *MarkdownViewer) InitMarkdownViewer(owner any, options ...any) {
	if owner == nil {
		owner = v
	}
	config := markdownViewerConfig{showTableOfContents: true, openLinks: true}
	var initial *string
	initialSeen := false
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case MarkdownViewerOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case string:
			if !initialSeen {
				text := value
				initial = &text
				initialSeen = true
			}
		case *string:
			if !initialSeen {
				initial = value
				initialSeen = true
			}
		}
	}
	v.Widget.Init(owner, widgetOptions...)
	v.initReactives()
	_ = v.SetShowTableOfContents(config.showTableOfContents)
	v.initialMarkdown = initial
	v.parserFactory = config.parserFactory
	v.openLinks = config.openLinks
	v.sourceFS = config.sourceFS
}

func (v *MarkdownViewer) initReactives() {
	v.showTableOfContentsReactive = txreactive.NewReactive(true)
	v.showTableOfContentsReactive.Watch(func(oldValue, value bool) {
		if override, ok := v.outerSelf().(interface{ WatchShowTableOfContents(bool) }); ok {
			override.WatchShowTableOfContents(value)
			return
		}
		v.WatchShowTableOfContents(value)
	})
	_ = v.showTableOfContentsReactive.Bind(v, "show_table_of_contents")

	v.topBlockReactive = txreactive.NewReactive("")
	_ = v.topBlockReactive.Bind(v, "top_block")

	v.navigatorReactive = txreactive.NewVarFunc(func() *Navigator { return NewNavigator() })
	_ = v.navigatorReactive.Bind(v, "navigator")
}

// Init initializes the embedded MarkdownViewer for a type that embeds it
// (Python's MarkdownViewer.__init__ hook for subclasses).
func (v *MarkdownViewer) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = v
	}
	v.InitMarkdownViewer(owner, widgetOptionsAny(options)...)
}

// NewMarkdownViewer creates a MarkdownViewer.
func NewMarkdownViewer(options ...any) *MarkdownViewer {
	viewer := &MarkdownViewer{}
	viewer.InitMarkdownViewer(viewer, options...)
	return viewer
}

// DOMDefaultCSS returns the MarkdownViewer DEFAULT_CSS.
func (v *MarkdownViewer) DOMDefaultCSS() string { return markdownViewerDefaultCSS }

// DOMScopedCSS returns SCOPED_CSS=False for MarkdownViewer.
func (v *MarkdownViewer) DOMScopedCSS() bool { return false }

// DOMCanFocus returns can_focus=False for MarkdownViewer.
func (v *MarkdownViewer) DOMCanFocus() bool { return false }

// DOMCanFocusChildren returns can_focus_children=True for MarkdownViewer.
func (v *MarkdownViewer) DOMCanFocusChildren() bool { return true }

// ShowTableOfContents returns whether the table of contents is shown (Python's
// show_table_of_contents reactive).
func (v *MarkdownViewer) ShowTableOfContents() bool {
	return v.showTableOfContentsReactive.Get()
}

// SetShowTableOfContents shows or hides the table of contents.
func (v *MarkdownViewer) SetShowTableOfContents(show bool) error {
	return v.showTableOfContentsReactive.Set(show)
}

// ShowTableOfContentsReactive returns the bound show_table_of_contents
// reactive.
func (v *MarkdownViewer) ShowTableOfContentsReactive() *txreactive.Reactive[bool] {
	return v.showTableOfContentsReactive
}

// TopBlock returns the top block id (Python's top_block reactive).
func (v *MarkdownViewer) TopBlock() string { return v.topBlockReactive.Get() }

// SetTopBlock sets the top block id.
func (v *MarkdownViewer) SetTopBlock(value string) error {
	return v.topBlockReactive.Set(value)
}

// TopBlockReactive returns the bound top_block reactive.
func (v *MarkdownViewer) TopBlockReactive() *txreactive.Reactive[string] { return v.topBlockReactive }

// Navigator returns the viewer's Navigator (Python's navigator var).
func (v *MarkdownViewer) Navigator() *Navigator { return v.navigatorReactive.Get() }

// SetNavigator sets the viewer's Navigator.
func (v *MarkdownViewer) SetNavigator(navigator *Navigator) error {
	return v.navigatorReactive.Set(navigator)
}

// NavigatorReactive returns the bound navigator reactive.
func (v *MarkdownViewer) NavigatorReactive() *txreactive.Reactive[*Navigator] {
	return v.navigatorReactive
}

// Document returns the Markdown document widget (Python's document property).
func (v *MarkdownViewer) Document() *Markdown {
	node, err := v.QueryOne("Markdown")
	if err != nil {
		return nil
	}
	if document, ok := node.(*Markdown); ok {
		return document
	}
	return nil
}

// TableOfContents returns the table of contents widget (Python's
// table_of_contents property).
func (v *MarkdownViewer) TableOfContents() *MarkdownTableOfContents {
	node, err := v.QueryOne("MarkdownTableOfContents")
	if err != nil {
		return nil
	}
	if toc, ok := node.(*MarkdownTableOfContents); ok {
		return toc
	}
	return nil
}

// OnMount updates the document with the viewer's markdown (Python's
// MarkdownViewer._on_mount).
func (v *MarkdownViewer) OnMount(event *Mount) {
	document := v.Document()
	if document == nil {
		return
	}
	// The Markdown widget runs its own OnMount (which updates it with ""),
	// so wait for it to finish mounting before applying the viewer's
	// document. This mirrors Python, where composed children are mounted
	// before the parent's mount handler runs.
	if dn := domNodeOf(document); dn != nil && !dn.IsMounted() {
		if task := dn.Task(); task != nil {
			select {
			case <-dn.MountedEvent():
			case <-task:
			}
		}
	}
	text := ""
	if v.initialMarkdown != nil {
		text = *v.initialMarkdown
	}
	document.Update(text).Await()
}

// markdownViewerFSLocation converts an absolute navigator location into a
// path relative to the working directory when a filesystem source is in use.
func markdownViewerFSLocation(fsys fs.FS, location string) string {
	if fsys == nil || !mdPathIsAbsolute(location) {
		return location
	}
	cwd, err := os.Getwd()
	if err != nil {
		return location
	}
	relative, err := filepath.Rel(cwd, location)
	if err != nil || relative == "" || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || relative == ".." {
		return location
	}
	return strings.ReplaceAll(relative, "\\", "/")
}

// Go navigates to a new document path (Python's MarkdownViewer.go).
func (v *MarkdownViewer) Go(location string) error {
	document := v.Document()
	if document == nil {
		return nil
	}
	path, anchor := document.SanitizeLocation(location)
	if path == "." && anchor != "" {
		document.GoToAnchor(anchor)
		return nil
	}
	navigatorLocation := markdownViewerFSLocation(document.SourceFS(), v.Navigator().Go(location))
	if err := document.Load(navigatorLocation); err != nil {
		return err
	}
	v.PostMessage(NewMarkdownViewerNavigatorUpdated())
	return nil
}

// Back goes back one level in the history (Python's MarkdownViewer.back).
func (v *MarkdownViewer) Back() error {
	navigator := v.Navigator()
	if navigator == nil || !navigator.Back() {
		return nil
	}
	document := v.Document()
	if document == nil {
		return nil
	}
	if err := document.Load(markdownViewerFSLocation(document.SourceFS(), navigator.Location())); err != nil {
		return err
	}
	v.PostMessage(NewMarkdownViewerNavigatorUpdated())
	return nil
}

// Forward goes forward one level in the history (Python's
// MarkdownViewer.forward).
func (v *MarkdownViewer) Forward() error {
	navigator := v.Navigator()
	if navigator == nil || !navigator.Forward() {
		return nil
	}
	document := v.Document()
	if document == nil {
		return nil
	}
	if err := document.Load(markdownViewerFSLocation(document.SourceFS(), navigator.Location())); err != nil {
		return err
	}
	v.PostMessage(NewMarkdownViewerNavigatorUpdated())
	return nil
}

// OnMarkdownLinkClicked navigates to clicked links (Python's
// MarkdownViewer._on_markdown_link_clicked).
func (v *MarkdownViewer) OnMarkdownLinkClicked(message *MarkdownLinkClicked) {
	if message == nil {
		return
	}
	message.Stop()
	if err := v.Go(message.Href); err != nil {
		v.handleException(err)
	}
}

// WatchShowTableOfContents toggles the TOC class (Python's
// watch_show_table_of_contents).
func (v *MarkdownViewer) WatchShowTableOfContents(show bool) {
	_ = v.SetClass(show, "-show-table-of-contents")
}

// OnCompose composes the viewer's children, starting their widget pumps one
// at a time so that the Markdown document and TOC tree don't mount
// concurrently.
func (v *MarkdownViewer) OnCompose(event *Compose) {
	if event != nil {
		event.PreventDefault()
	}
	resumeTimer := markdownPauseScreenUpdateTimer(v.Screen())
	if app := markdownUnderlyingApp(v.App()); app != nil {
		markdownDeferredStarts(app, func() { v.ComposeInternal() })
	} else {
		v.ComposeInternal()
	}
	markdownFlushCallbacks(v)
	resumeTimer()
}

// Compose composes the Markdown document and table of contents (Python's
// MarkdownViewer.compose).
func (v *MarkdownViewer) Compose() []any {
	markdown := NewMarkdown(nil,
		WithMarkdownParserFactory(v.parserFactory),
		WithMarkdownOpenLinks(v.openLinks),
		WithMarkdownFS(v.sourceFS))
	markdown.CanFocus = true
	return []any{markdown, NewMarkdownTableOfContents(markdown)}
}

// OnMarkdownTableOfContentsUpdated updates the TOC widget (Python's
// MarkdownViewer._on_markdown_table_of_contents_updated).
func (v *MarkdownViewer) OnMarkdownTableOfContentsUpdated(message *MarkdownTableOfContentsUpdated) {
	if message == nil {
		return
	}
	complete := markdownRunOnScreenPump(v.Screen(), func() error {
		update := func() {
			markdownMutationLock.Lock()
			if toc := v.TableOfContents(); toc != nil {
				_ = toc.SetTableOfContents(message.TableOfContents)
			}
			markdownMutationLock.Unlock()
		}
		if app := markdownUnderlyingApp(v.App()); app != nil {
			app.Batch(update)
		} else {
			update()
		}
		return nil
	})
	_ = complete.Await()
	message.Stop()
}

// OnMarkdownTableOfContentsSelected scrolls to the selected block (Python's
// MarkdownViewer._on_markdown_table_of_contents_selected).
func (v *MarkdownViewer) OnMarkdownTableOfContentsSelected(message *MarkdownTableOfContentsSelected) {
	if message == nil {
		return
	}
	blockID := message.BlockID
	complete := markdownRunOnScreenPump(v.Screen(), func() error {
		scroll := func() {
			if blockID == "" {
				return
			}
			if node, err := v.QueryOne("#" + blockID); err == nil {
				if block := widgetOf(node); block != nil {
					v.ScrollToWidget(block, WithScrollTop(true))
				}
			}
		}
		if app := markdownUnderlyingApp(v.App()); app != nil {
			app.Batch(scroll)
		} else {
			scroll()
		}
		return nil
	})
	_ = complete.Await()
	message.Stop()
}

package textual

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// ---------------------------------------------------------------------------
// DirEntry
// ---------------------------------------------------------------------------

// DirEntry attaches directory information to a DirectoryTree node (Python's
// textual.widgets._directory_tree.DirEntry).
type DirEntry struct {
	// Path is the path of the directory entry.
	Path string
	// Loaded reports whether this directory has been loaded.
	Loaded bool
}

// ---------------------------------------------------------------------------
// DirectoryTree messages
// ---------------------------------------------------------------------------

// DirectoryTreeFileSelected is posted when a file is selected (Python's
// DirectoryTree.FileSelected).
//
// It can be handled with an OnDirectoryTreeFileSelected method on a subclass of
// DirectoryTree or on a parent widget in the DOM.
type DirectoryTreeFileSelected struct {
	Message
	// Node is the tree node for the file that was selected.
	Node *TreeNode
	// Path is the path of the file that was selected.
	Path string
}

// NewDirectoryTreeFileSelected creates a DirectoryTreeFileSelected message.
func NewDirectoryTreeFileSelected(node *TreeNode, path string) *DirectoryTreeFileSelected {
	message := &DirectoryTreeFileSelected{Node: node, Path: path}
	InitMessage(message, MessageWithBubble(true), MessageWithHandlerName("on_directory_tree_file_selected"))
	return message
}

// Control returns the tree that had a file selected.
func (m *DirectoryTreeFileSelected) Control() any {
	if m == nil || m.Node == nil {
		return nil
	}
	return m.Node.Tree()
}

// DirectoryTreeDirectorySelected is posted when a directory is selected
// (Python's DirectoryTree.DirectorySelected).
//
// It can be handled with an OnDirectoryTreeDirectorySelected method on a
// subclass of DirectoryTree or on a parent widget in the DOM.
type DirectoryTreeDirectorySelected struct {
	Message
	// Node is the tree node for the directory that was selected.
	Node *TreeNode
	// Path is the path of the directory that was selected.
	Path string
}

// NewDirectoryTreeDirectorySelected creates a DirectoryTreeDirectorySelected
// message.
func NewDirectoryTreeDirectorySelected(node *TreeNode, path string) *DirectoryTreeDirectorySelected {
	message := &DirectoryTreeDirectorySelected{Node: node, Path: path}
	InitMessage(message, MessageWithBubble(true), MessageWithHandlerName("on_directory_tree_directory_selected"))
	return message
}

// Control returns the tree that had a directory selected.
func (m *DirectoryTreeDirectorySelected) Control() any {
	if m == nil || m.Node == nil {
		return nil
	}
	return m.Node.Tree()
}

// ---------------------------------------------------------------------------
// Constants and CSS
// ---------------------------------------------------------------------------

// DirectoryTree icon constants (Python's DirectoryTree.ICON_*).
const (
	DirectoryTreeIconNodeExpanded = "📂 "
	DirectoryTreeIconNode         = "📁 "
	DirectoryTreeIconFile         = "📄 "
)

// DirectoryTree component class names.
const (
	DirectoryTreeExtensionComponent = "directory-tree--extension"
	DirectoryTreeFileComponent      = "directory-tree--file"
	DirectoryTreeFolderComponent    = "directory-tree--folder"
	DirectoryTreeHiddenComponent    = "directory-tree--hidden"
)

// directoryTreeComponentClasses returns the COMPONENT_CLASSES of DirectoryTree.
func directoryTreeComponentClasses() []string {
	return []string{
		DirectoryTreeExtensionComponent,
		DirectoryTreeFileComponent,
		DirectoryTreeFolderComponent,
		DirectoryTreeHiddenComponent,
	}
}

// DirectoryTreeDefaultCSS is the DEFAULT_CSS of DirectoryTree (Python's
// DirectoryTree.DEFAULT_CSS).
const DirectoryTreeDefaultCSS = `
    DirectoryTree {

        & > .directory-tree--folder {
            text-style: bold;
        }

        & > .directory-tree--extension {
            text-style: italic;
        }

        & > .directory-tree--hidden {
            text-style: dim;
        }

        &:ansi {

            & > .tree--guides {
               color: ansi_bright_black;
            }

            & > .directory-tree--folder {
                text-style: bold;
            }

            & > .directory-tree--extension {
                text-style: italic;
            }

            & > .directory-tree--hidden {
                color: ansi_default;
                text-style: dim;
            }
        }

    }

    `

func init() {
	RegisterMessageMeta(&DirectoryTreeFileSelected{}, MessageMeta{
		Bubble:      true,
		HandlerName: "on_directory_tree_file_selected",
	})
	RegisterMessageMeta(&DirectoryTreeDirectorySelected{}, MessageMeta{
		Bubble:      true,
		HandlerName: "on_directory_tree_directory_selected",
	})
	css := DirectoryTreeDefaultCSS
	RegisterWidgetClass(&DirectoryTree{}, WidgetClassConfig{
		DefaultCSS:       &css,
		ComponentClasses: directoryTreeComponentClasses(),
	})
}

// ---------------------------------------------------------------------------
// DirectoryTree
// ---------------------------------------------------------------------------

// DirectoryTree is a Tree widget that presents files and directories (Python's
// DirectoryTree).
type DirectoryTree struct {
	Tree

	pathReactive *txreactive.Reactive[string]

	// IconFile is the unicode "icon" to represent a file (Python's ICON_FILE).
	IconFile string
}

// NewDirectoryTree creates a DirectoryTree rooted at path. Options may be
// TreeOption or WidgetOption values.
func NewDirectoryTree(path string, options ...any) *DirectoryTree {
	tree := &DirectoryTree{}
	tree.initDirectoryTree(tree, path, options)
	return tree
}

// Init initializes the embedded DirectoryTree for a type that embeds it
// (Python's DirectoryTree.__init__ hook for subclasses). The path defaults to
// ".".
func (d *DirectoryTree) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = d
	}
	d.initDirectoryTree(owner, ".", widgetOptionsAny(options))
}

// InitDirectoryTree initialises an embedded DirectoryTree for owner (the Go
// equivalent of Python's DirectoryTree.__init__ for subclasses).
func (d *DirectoryTree) InitDirectoryTree(owner any, path string, options ...any) {
	d.initDirectoryTree(owner, path, options)
}

func (d *DirectoryTree) initDirectoryTree(owner any, path string, options []any) {
	if owner == nil {
		owner = d
	}
	// Inspect WidgetOption values for "disabled" so that InitTree's trailing
	// WithDisabled(default false) does not overwrite an explicit true.
	widgetCfg := widgetConfig{}
	for _, option := range options {
		if widgetOption, ok := option.(WidgetOption); ok && widgetOption != nil {
			widgetOption(&widgetCfg)
		}
	}
	treeOptions := append([]any(nil), options...)
	if widgetCfg.disabled {
		treeOptions = append(treeOptions, WithTreeDisabled(true))
	}

	d.InitTree(owner, path, &DirEntry{Path: path}, treeOptions...)
	d.IconNode = DirectoryTreeIconNode
	d.IconNodeExpanded = DirectoryTreeIconNodeExpanded
	d.IconFile = DirectoryTreeIconFile
	d.bindDirectoryTreeReactives()
	_ = d.pathReactive.SetRaw(path)
}

func (d *DirectoryTree) bindDirectoryTreeReactives() {
	d.pathReactive = txreactive.NewVar("", txreactive.WithReactiveInit(false), txreactive.WithReactiveAlwaysUpdate(true))
	d.pathReactive.Validate(func(value string) string {
		return d.dispatchValidatePath(value)
	})
	_ = d.pathReactive.Watch(func(_, value string) {
		d.dispatchWatchPath(value)
	})
	_ = d.pathReactive.Bind(d, "path")
}

// DOMCSSTypeName returns the CSS type name.
func (d *DirectoryTree) DOMCSSTypeName() string { return "DirectoryTree" }

// DOMDefaultCSS returns the DEFAULT_CSS of DirectoryTree.
func (d *DirectoryTree) DOMDefaultCSS() string { return DirectoryTreeDefaultCSS }

// DOMBindings returns the bindings inherited from Tree.
func (d *DirectoryTree) DOMBindings() []txbinding.BindingType { return treeBindings() }

// DOMComponentClasses returns the COMPONENT_CLASSES of DirectoryTree.
func (d *DirectoryTree) DOMComponentClasses() []string { return directoryTreeComponentClasses() }

// DOMCanFocus returns can_focus=True.
func (d *DirectoryTree) DOMCanFocus() bool { return true }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (d *DirectoryTree) DOMAllowSelect() bool { return false }

// ---------------------------------------------------------------------------
// Path reactive
// ---------------------------------------------------------------------------

// Path returns the path that is the root of the directory tree (Python's path
// var).
func (d *DirectoryTree) Path() string {
	if d == nil || d.pathReactive == nil {
		return ""
	}
	return d.pathReactive.Get()
}

// SetPath sets the root path of the directory tree. The tree repopulates using
// the new path as the root.
func (d *DirectoryTree) SetPath(path string) error {
	return d.pathReactive.Set(path)
}

// PathReactive returns the bound path reactive descriptor.
func (d *DirectoryTree) PathReactive() *txreactive.Reactive[string] { return d.pathReactive }

// ValidatePath ensures the path is suitable for use as the root path (Python's
// validate_path).
func (d *DirectoryTree) ValidatePath(path string) string { return path }

func (d *DirectoryTree) dispatchValidatePath(path string) string {
	if override, ok := domOverride[interface{ ValidatePath(string) string }](d.outerSelf()); ok {
		return override.ValidatePath(path)
	}
	return d.ValidatePath(path)
}

func (d *DirectoryTree) dispatchWatchPath(value string) {
	if !d.IsMounted() {
		// The path changed before mount; OnMount will reload with the latest
		// path. Keep the root node data in sync in the meantime.
		if d.Root != nil {
			d.ResetNode(d.Root, value, &DirEntry{Path: value})
		}
		return
	}
	if override, ok := domOverride[interface{ WatchPath() }](d.outerSelf()); ok {
		override.WatchPath()
		return
	}
	d.WatchPath()
}

// WatchPath watches for changes to the path of the directory tree. If the path
// is changed the directory tree is repopulated using the new value as the root
// (Python's watch_path).
func (d *DirectoryTree) WatchPath() {
	d.watchPathNow()
}

func (d *DirectoryTree) watchPathNow() {
	if d.Root == nil {
		return
	}
	hasCursor := d.CursorNode() != nil
	path := d.Path()
	d.ResetNode(d.Root, path, &DirEntry{Path: path})
	_ = d.Reload()
	if hasCursor {
		_ = d.SetCursorLine(0)
	}
	zero := 0.0
	d.ScrollTo(&zero, &zero,
		WithScrollAnimate(false),
		WithScrollForce(true),
		WithScrollImmediate(true),
	)
}

// OnMount loads the root directory (Python's initial path watcher).
func (d *DirectoryTree) OnMount(_ *Mount) {
	d.watchPathNow()
	if d.CursorNode() == nil {
		_ = d.SetCursorLine(0)
	}
}

// ---------------------------------------------------------------------------
// Loading and populating
// ---------------------------------------------------------------------------

// directoryTreePathName returns the equivalent of Python's Path.name.
func directoryTreePathName(path string) string {
	if path == "" {
		return ""
	}
	cleaned := filepath.Clean(path)
	if cleaned == "." {
		return ""
	}
	volume := filepath.VolumeName(cleaned)
	rest := cleaned[len(volume):]
	if rest == "" || rest == string(filepath.Separator) {
		return ""
	}
	base := filepath.Base(cleaned)
	if base == "." || base == string(filepath.Separator) {
		return ""
	}
	return base
}

// directoryTreeExpandUser expands a leading "~" like Python's Path.expanduser.
func directoryTreeExpandUser(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func directoryTreeResolve(path string) string {
	expanded := directoryTreeExpandUser(path)
	if absolute, err := filepath.Abs(expanded); err == nil {
		return absolute
	}
	return expanded
}

// directoryTreeSafeIsDir safely checks whether path is a directory (Python's
// _safe_is_dir).
func directoryTreeSafeIsDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// directoryTreeContent lists the entries in location (Python's
// _directory_content). Unreadable directories return nil.
func directoryTreeContent(location string) []string {
	entries, err := os.ReadDir(location)
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, filepath.Join(location, entry.Name()))
	}
	return paths
}

func (d *DirectoryTree) dispatchFilterPaths(paths []string) []string {
	if override, ok := domOverride[interface{ FilterPaths([]string) []string }](d.outerSelf()); ok {
		return override.FilterPaths(paths)
	}
	return d.FilterPaths(paths)
}

// FilterPaths filters the paths before adding them to the tree (Python's
// filter_paths). By default all paths are returned; subclasses may override it.
func (d *DirectoryTree) FilterPaths(paths []string) []string { return paths }

// loadDirectory loads and sorts the contents of the directory associated with
// node (Python's _load_directory).
func (d *DirectoryTree) loadDirectory(node *TreeNode) []string {
	entry := directoryTreeEntry(node)
	if entry == nil {
		return nil
	}
	location := directoryTreeResolve(entry.Path)
	paths := d.dispatchFilterPaths(directoryTreeContent(location))
	sort.SliceStable(paths, func(i, j int) bool {
		left, right := paths[i], paths[j]
		leftDir, rightDir := directoryTreeSafeIsDir(left), directoryTreeSafeIsDir(right)
		if leftDir != rightDir {
			return leftDir
		}
		leftName := strings.ToLower(directoryTreePathName(left))
		rightName := strings.ToLower(directoryTreePathName(right))
		if leftName != rightName {
			return leftName < rightName
		}
		return left < right
	})
	return paths
}

// populateNode populates node with content and expands it (Python's
// _populate_node).
func (d *DirectoryTree) populateNode(node *TreeNode, content []string) {
	node.RemoveChildren()
	for _, path := range content {
		node.Add(
			directoryTreePathName(path),
			&DirEntry{Path: path},
			WithNodeAllowExpand(directoryTreeSafeIsDir(path)),
		)
	}
	node.Expand()
}

// directoryTreeEntry returns the DirEntry data attached to node, if any.
func directoryTreeEntry(node *TreeNode) *DirEntry {
	if node == nil {
		return nil
	}
	switch value := node.Data.(type) {
	case *DirEntry:
		return value
	case DirEntry:
		copied := value
		return &copied
	}
	return nil
}

// AddToLoadQueue loads node's directory if it has not been loaded yet (Python's
// _add_to_load_queue). Loading is synchronous, so the returned AwaitComplete is
// already complete.
func (d *DirectoryTree) AddToLoadQueue(node *TreeNode) *AwaitComplete {
	d.addToLoadQueue(node)
	return NothingAwaitComplete()
}

func (d *DirectoryTree) addToLoadQueue(node *TreeNode) {
	entry := directoryTreeEntry(node)
	if entry == nil || entry.Loaded {
		return
	}
	entry.Loaded = true
	cursorNode := d.CursorNode()
	content := d.loadDirectory(node)
	if len(content) > 0 {
		d.populateNode(node, content)
		if cursorNode != nil {
			d.MoveCursor(cursorNode, false)
		}
	}
}

// ---------------------------------------------------------------------------
// Reloading
// ---------------------------------------------------------------------------

// ClearNode clears all nodes under the given node (Python's clear_node).
func (d *DirectoryTree) ClearNode(node *TreeNode) *DirectoryTree {
	if node == nil {
		return d
	}
	d.clearLineCache()
	node.RemoveChildren()
	d.updates++
	d.Refresh()
	return d
}

// ResetNode clears the subtree and resets the given node (Python's reset_node).
func (d *DirectoryTree) ResetNode(node *TreeNode, label any, data ...any) *DirectoryTree {
	if node == nil {
		return d
	}
	d.ClearNode(node)
	node.SetLabel(label)
	var value any
	if len(data) > 0 {
		value = data[0]
	}
	if entry, ok := value.(DirEntry); ok {
		value = &entry
	}
	node.Data = value
	return d
}

// Reload reloads the DirectoryTree contents (Python's reload). Loading is
// synchronous, so the returned AwaitComplete is already complete.
func (d *DirectoryTree) Reload() *AwaitComplete {
	if d.Root != nil {
		d.reloadNode(d.Root)
	}
	return NothingAwaitComplete()
}

// ReloadNode reloads the given node's contents while preserving expanded nodes
// and the highlighted node where possible (Python's reload_node).
func (d *DirectoryTree) ReloadNode(node *TreeNode) *AwaitComplete {
	d.reloadNode(node)
	return NothingAwaitComplete()
}

func (d *DirectoryTree) reloadNode(node *TreeNode) {
	if node == nil {
		return
	}
	// Track nodes that were expanded before reloading.
	currentlyOpen := map[string]bool{}
	toCheck := []*TreeNode{node}
	for len(toCheck) > 0 {
		checking := toCheck[len(toCheck)-1]
		toCheck = toCheck[:len(toCheck)-1]
		if checking.AllowExpand() && checking.IsExpanded() {
			if entry := directoryTreeEntry(checking); entry != nil {
				currentlyOpen[filepath.Clean(entry.Path)] = true
			}
			toCheck = append(toCheck, checking.Children()...)
		}
	}

	// Track node that was highlighted before reloading.
	highlightedPath := ""
	cursorLine := d.CursorLine()
	if cursorLine > -1 {
		highlightedNode := d.GetNodeAtLine(cursorLine)
		if entry := directoryTreeEntry(highlightedNode); entry != nil {
			highlightedPath = entry.Path
		}
	}

	if entry := directoryTreeEntry(node); entry != nil {
		d.ResetNode(node, directoryTreePathName(entry.Path), &DirEntry{Path: entry.Path})
	}

	// Reopen nodes that were expanded and still exist.
	toReopen := []*TreeNode{node}
	for len(toReopen) > 0 {
		reopening := toReopen[len(toReopen)-1]
		toReopen = toReopen[:len(toReopen)-1]
		entry := directoryTreeEntry(reopening)
		if entry == nil {
			continue
		}
		if reopening.AllowExpand() && (currentlyOpen[filepath.Clean(entry.Path)] || reopening == node) {
			content := d.loadDirectory(reopening)
			entry.Loaded = true
			d.populateNode(reopening, content)
			toReopen = append(toReopen, reopening.Children()...)
			reopening.Expand()
		}
	}

	if highlightedPath == "" {
		return
	}

	// Restore the highlighted path and consider the parents as fallbacks.
	highlightedClean := filepath.Clean(highlightedPath)
	parents := map[string]bool{}
	for parent := filepath.Dir(highlightedClean); ; parent = filepath.Dir(parent) {
		parents[parent] = true
		next := filepath.Dir(parent)
		if next == parent {
			break
		}
	}
	candidates := map[string]bool{highlightedClean: true}
	for parent := range parents {
		candidates[parent] = true
	}

	looking := []*TreeNode{node}
	var bestFound *TreeNode
	for len(looking) > 0 {
		checking := looking[len(looking)-1]
		looking = looking[:len(looking)-1]
		entry := directoryTreeEntry(checking)
		checkingPath := ""
		if entry != nil {
			checkingPath = filepath.Clean(entry.Path)
		}
		if checkingPath != "" && candidates[checkingPath] {
			bestFound = checking
			if checkingPath == highlightedClean {
				break
			}
		}
		if checking.AllowExpand() && checking.IsExpanded() && parents[checkingPath] {
			looking = append(looking, checking.Children()...)
		}
	}
	if bestFound != nil {
		// Make sure the tree lines have been computed so line is valid.
		_ = d.treeLines()
		_ = d.SetCursorLine(bestFound.Line())
	}
}

// ---------------------------------------------------------------------------
// Labels and rendering
// ---------------------------------------------------------------------------

// ProcessLabel processes a string or Text into a label (Python's
// DirectoryTree.process_label). Strings are treated as plain text, not markup.
func (d *DirectoryTree) ProcessLabel(label any) *richcore.Text {
	var textLabel *richcore.Text
	switch value := label.(type) {
	case string:
		textLabel = richcore.NewText(value)
	case *richcore.Text:
		if value == nil {
			panic("label must be a str or Text, not None")
		}
		textLabel = value
	case richcore.Text:
		textLabel = &value
	default:
		panic("label must be a str or Text, not " + reflect.TypeOf(label).String())
	}
	return textLabel.Split("\n").GetItem(0)
}

// RenderLabel renders a label for the given node (Python's
// DirectoryTree.render_label).
func (d *DirectoryTree) RenderLabel(node *TreeNode, baseStyle, style richstyle.Style) *richcore.Text {
	if node == nil {
		return richcore.NewText("")
	}
	nodeLabel := node.label.Copy()
	nodeLabel.Stylize(style)

	// If the tree isn't mounted yet we can't use component classes to stylize
	// the label fully, so we return early.
	if !d.IsMounted() {
		return nodeLabel
	}

	var prefix string
	prefixStyle := baseStyle
	if node.allowExpand {
		if node.expanded {
			prefix = d.IconNodeExpanded
		} else {
			prefix = d.IconNode
		}
		prefixStyle = baseStyle.Add(&TreeToggleStyle)
		nodeLabel.StylizeBefore(d.GetComponentRichStylePartial(DirectoryTreeFolderComponent))
	} else {
		prefix = d.IconFile
		nodeLabel.StylizeBefore(d.GetComponentRichStylePartial(DirectoryTreeFileComponent))
		nodeLabel.HighlightRegex(`\..+$`, d.GetComponentRichStylePartial(DirectoryTreeExtensionComponent))
	}

	if strings.HasPrefix(nodeLabel.Plain(), ".") {
		nodeLabel.StylizeBefore(d.GetComponentRichStylePartial(DirectoryTreeHiddenComponent))
	}

	return richcore.TextAssemble([]any{
		richcore.TextPart{Text: prefix, Style: prefixStyle},
		nodeLabel,
	})
}

// ---------------------------------------------------------------------------
// Tree message handlers
// ---------------------------------------------------------------------------

// OnTreeNodeExpanded loads a directory node or posts FileSelected when a file
// is expanded (Python's _on_tree_node_expanded).
func (d *DirectoryTree) OnTreeNodeExpanded(event *TreeNodeExpanded) {
	if event == nil {
		return
	}
	event.Stop()
	node := event.Node
	entry := directoryTreeEntry(node)
	if entry == nil {
		return
	}
	if directoryTreeSafeIsDir(entry.Path) {
		d.addToLoadQueue(node)
	} else {
		d.PostMessage(NewDirectoryTreeFileSelected(node, entry.Path))
	}
}

// OnTreeNodeSelected posts DirectorySelected or FileSelected when a node is
// selected (Python's _on_tree_node_selected).
func (d *DirectoryTree) OnTreeNodeSelected(event *TreeNodeSelected) {
	if event == nil {
		return
	}
	event.Stop()
	node := event.Node
	entry := directoryTreeEntry(node)
	if entry == nil {
		return
	}
	if directoryTreeSafeIsDir(entry.Path) {
		d.PostMessage(NewDirectoryTreeDirectorySelected(node, entry.Path))
	} else {
		d.PostMessage(NewDirectoryTreeFileSelected(node, entry.Path))
	}
}

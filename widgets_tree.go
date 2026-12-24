package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_tree.go is a faithful Go port of textual/widgets/_tree.py and the
// re-export shim textual/widgets/tree.py.
//
// Tree is a widget for displaying and navigating data in a tree. The Python
// module is generic over the node data type (TreeDataType). Go has no need for
// the type parameter in this port: the data associated with a node is stored as
// `any` (Python's `TreeDataType | None`); the TreeDataType and EventTreeDataType
// aliases are provided for documentation and source compatibility.
//
// Go conventions used by this port:
//
//   - Tree embeds ScrollView. The class-level configuration (DEFAULT_CSS,
//     COMPONENT_CLASSES, BINDINGS, can_focus, ALLOW_SELECT) is registered with
//     RegisterWidgetClass and also exposed through the DOM* class methods read
//     by the framework.
//   - Reactive attributes are bound in the constructor and read/written with
//     accessors: ShowRoot()/SetShowRoot, HoverLine()/SetHoverLine,
//     CursorLine()/SetCursorLine, ShowGuides()/SetShowGuides,
//     GuideDepth()/SetGuideDepth, AutoExpand()/SetAutoExpand and
//     CenterScroll()/SetCenterScroll. The bound *Reactive values are available
//     from the matching *Reactive() methods for data binding.
//   - Python's `TreeNode.data` is the exported field TreeNode.Data, and
//     `Tree.root` is the exported field Tree.Root.
//   - Node labels accept the same TextType as Python: a string (parsed as
//     console markup) or a *rich.Text.
//   - Methods whose Python version raises on bad arguments (TreeNode.Add and
//     TreeNode.Remove) panic with a typed error (*AddNodeError,
//     *RemoveRootError). Lookups return error values (Tree.GetNodeByID,
//     Tree.MoveCursorToLine), like the other widgets in this package.
//   - Python keyword-only arguments are Go functional options (TreeNodeOption,
//     TreeNodeInitOption, TreeOption) and optional plain arguments are variadic
//     (for example MoveCursor(node, animate...)).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Types and errors
// ---------------------------------------------------------------------------

// NodeID is the type of an ID applied to a TreeNode (Python's NodeID NewType).
type NodeID int

// TreeDataType documents the data type associated with a tree node. In this Go
// port node data is stored as `any` (Python's TreeDataType TypeVar).
type TreeDataType = any

// EventTreeDataType documents the data type carried by Tree messages. In this
// Go port messages carry `any` node data (Python's EventTreeDataType TypeVar).
type EventTreeDataType = any

// TreeNodes is a collection of TreeNode values (Python's TreeNodes). In Go
// children and siblings are returned as a freshly copied slice, so modifying
// the returned slice never modifies the tree.
type TreeNodes = []*TreeNode

// RemoveRootError is raised when trying to remove the root of a Tree (Python's
// RemoveRootError).
type RemoveRootError struct {
	Message string
}

// NewRemoveRootError creates a RemoveRootError.
func NewRemoveRootError(message string) *RemoveRootError {
	return &RemoveRootError{Message: message}
}

// Error implements the error interface.
func (e *RemoveRootError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// UnknownNodeID is returned when referring to an unknown TreeNode ID (Python's
// UnknownNodeID).
type UnknownNodeID struct {
	// NodeID is the ID that was looked up.
	NodeID  NodeID
	Message string
}

// NewUnknownNodeID creates an UnknownNodeID error for nodeID.
func NewUnknownNodeID(nodeID NodeID) *UnknownNodeID {
	return &UnknownNodeID{
		NodeID:  nodeID,
		Message: fmt.Sprintf("Unknown NodeID (%d) in tree", int(nodeID)),
	}
}

// Error implements the error interface.
func (e *UnknownNodeID) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("Unknown NodeID (%d) in tree", int(e.NodeID))
}

// AddNodeError is raised when there is an error with a request to add a node
// (Python's AddNodeError).
type AddNodeError struct {
	Message string
}

// NewAddNodeError creates an AddNodeError.
func NewAddNodeError(message string) *AddNodeError {
	return &AddNodeError{Message: message}
}

// Error implements the error interface.
func (e *AddNodeError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// TreeIndexError is returned by Tree.MoveCursorToLine when the line does not
// exist (the Go equivalent of the IndexError raised by Python).
type TreeIndexError struct {
	Line    int
	Message string
}

// NewTreeIndexError creates a TreeIndexError for line.
func NewTreeIndexError(line int) *TreeIndexError {
	return &TreeIndexError{Line: line, Message: fmt.Sprintf("No line no. %d in the tree", line)}
}

// Error implements the error interface.
func (e *TreeIndexError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("No line no. %d in the tree", e.Line)
}

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

// TreeIconNode is the unicode "icon" to use for an expandable node (Python's
// Tree.ICON_NODE).
const TreeIconNode = "▶ "

// TreeIconNodeExpanded is the unicode "icon" to use for an expanded node
// (Python's Tree.ICON_NODE_EXPANDED).
const TreeIconNodeExpanded = "▼ "

// Component class names (Python's Tree.COMPONENT_CLASSES).
const (
	TreeCursorComponent         = "tree--cursor"
	TreeGuidesComponent         = "tree--guides"
	TreeGuidesHoverComponent    = "tree--guides-hover"
	TreeGuidesSelectedComponent = "tree--guides-selected"
	TreeHighlightComponent      = "tree--highlight"
	TreeHighlightLineComponent  = "tree--highlight-line"
	TreeLabelComponent          = "tree--label"
)

// TreeLines holds the guide characters for each guide style (Python's
// Tree.LINES). Each entry is (space, vertical, terminator, cross).
var TreeLines = map[string][4]string{
	"default": {"  ", "│ ", "└─", "├─"},
	"bold":    {"  ", "┃ ", "┗━", "┣━"},
	"double":  {"  ", "║ ", "╚═", "╠═"},
}

// TreeToggleStyle is the style applied to the expand/collapse icon (Python's
// module-level TOGGLE_STYLE = Style.from_meta({"toggle": True})).
var TreeToggleStyle = rich.StyleFromMeta(map[string]any{"toggle": true})

// treesLines returns the guide character lines for name, falling back to the
// default style.
func treeGuideLines(name string) [4]string {
	if lines, ok := TreeLines[name]; ok {
		return lines
	}
	return TreeLines["default"]
}

// treeComponentClasses returns the COMPONENT_CLASSES of Tree.
func treeComponentClasses() []string {
	return []string{
		TreeCursorComponent,
		TreeGuidesComponent,
		TreeGuidesHoverComponent,
		TreeGuidesSelectedComponent,
		TreeHighlightComponent,
		TreeHighlightLineComponent,
		TreeLabelComponent,
	}
}

// treeBindings returns the BINDINGS of Tree.
func treeBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "shift+left", Action: "cursor_parent", Description: "Cursor to parent", Show: false},
		txbinding.Binding{Key: "shift+right", Action: "cursor_parent_next_sibling", Description: "Cursor to next ancestor", Show: false},
		txbinding.Binding{Key: "shift+up", Action: "cursor_previous_sibling", Description: "Cursor to previous sibling", Show: false},
		txbinding.Binding{Key: "shift+down", Action: "cursor_next_sibling", Description: "Cursor to next sibling", Show: false},
		txbinding.Binding{Key: "enter", Action: "select_cursor", Description: "Select", Show: false},
		txbinding.Binding{Key: "space", Action: "toggle_node", Description: "Toggle", Show: false},
		txbinding.Binding{Key: "shift+space", Action: "toggle_expand_all", Description: "Expand or collapse all", Show: false},
		txbinding.Binding{Key: "up", Action: "cursor_up", Description: "Cursor Up", Show: false},
		txbinding.Binding{Key: "down", Action: "cursor_down", Description: "Cursor Down", Show: false},
	}
}

// TreeDefaultCSS is the DEFAULT_CSS of Tree (Python's Tree.DEFAULT_CSS).
const TreeDefaultCSS = `
    Tree {
        background: $surface;
        color: $foreground;

        & > .tree--label {}
        & > .tree--guides {
            color: $surface-lighten-2;
        }
        & > .tree--guides-hover {
            color: $surface-lighten-2;
        }
        & > .tree--guides-selected {
            color: $block-cursor-blurred-background;
        }
        & > .tree--cursor {
            text-style: $block-cursor-blurred-text-style;
            background: $block-cursor-blurred-background;
        }
        & > .tree--highlight {}
        & > .tree--highlight-line {
            background: $block-hover-background;
        }

        &:focus {
            background-tint: $foreground 5%;
            & > .tree--cursor {
                color: $block-cursor-foreground;
                background: $block-cursor-background;
                text-style: $block-cursor-text-style;
            }
            & > .tree--guides {
                color: $surface-lighten-3;
            }
            & > .tree--guides-hover {
                color: $surface-lighten-3;
            }
            & > .tree--guides-selected {
                color: $block-cursor-background;
            }
        }

        &:light {
            /* In light mode the guides are darker*/
            & > .tree--guides {
                color: $surface-darken-1;
            }
            & > .tree--guides-hover {
                color: $block-cursor-background;
            }
            & > .tree--guides-selected {
                color: $block-cursor-background;
            }
        }


    }
    Tree:ansi {
        color: ansi_default;
        & > .tree--guides {
            color: $ansi-background;
        }
        &:nocolor > .tree--cursor{
            text-style: reverse;
        }
    }

`

func init() {
	// Class-level message metadata (Python's Message.__init_subclass__ for
	// the nested classes Tree.NodeCollapsed, Tree.NodeExpanded,
	// Tree.NodeHighlighted and Tree.NodeSelected).
	RegisterMessageMeta(&TreeNodeCollapsed{}, MessageMeta{Bubble: true, HandlerName: "on_tree_node_collapsed"})
	RegisterMessageMeta(&TreeNodeExpanded{}, MessageMeta{Bubble: true, HandlerName: "on_tree_node_expanded"})
	RegisterMessageMeta(&TreeNodeHighlighted{}, MessageMeta{Bubble: true, HandlerName: "on_tree_node_highlighted"})
	RegisterMessageMeta(&TreeNodeSelected{}, MessageMeta{Bubble: true, HandlerName: "on_tree_node_selected"})

	css := TreeDefaultCSS
	canFocus := true
	allowSelect := false
	RegisterWidgetClass(&Tree{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         treeBindings(),
		ComponentClasses: treeComponentClasses(),
		CanFocus:         &canFocus,
		AllowSelect:      &allowSelect,
	})
}

// ---------------------------------------------------------------------------
// Tree messages
// ---------------------------------------------------------------------------

func treeMessageControl(node *TreeNode) any {
	if node == nil {
		return nil
	}
	return node.tree
}

// TreeNodeCollapsed is sent when a node is collapsed (Python's
// Tree.NodeCollapsed).
//
// It can be handled with an OnTreeNodeCollapsed method on a subclass of Tree or
// on a parent node in the DOM.
type TreeNodeCollapsed struct {
	Message
	// Node is the node that was collapsed.
	Node *TreeNode
}

// NewTreeNodeCollapsed creates a TreeNodeCollapsed message for node.
func NewTreeNodeCollapsed(node *TreeNode) *TreeNodeCollapsed {
	message := &TreeNodeCollapsed{Node: node}
	InitMessage(message, MessageWithBubble(true), MessageWithHandlerName("on_tree_node_collapsed"))
	return message
}

// Control returns the tree that sent the message.
func (m *TreeNodeCollapsed) Control() any {
	if m == nil {
		return nil
	}
	return treeMessageControl(m.Node)
}

// TreeNodeExpanded is sent when a node is expanded (Python's
// Tree.NodeExpanded).
//
// It can be handled with an OnTreeNodeExpanded method on a subclass of Tree or
// on a parent node in the DOM.
type TreeNodeExpanded struct {
	Message
	// Node is the node that was expanded.
	Node *TreeNode
}

// NewTreeNodeExpanded creates a TreeNodeExpanded message for node.
func NewTreeNodeExpanded(node *TreeNode) *TreeNodeExpanded {
	message := &TreeNodeExpanded{Node: node}
	InitMessage(message, MessageWithBubble(true), MessageWithHandlerName("on_tree_node_expanded"))
	return message
}

// Control returns the tree that sent the message.
func (m *TreeNodeExpanded) Control() any {
	if m == nil {
		return nil
	}
	return treeMessageControl(m.Node)
}

// TreeNodeHighlighted is sent when a node is highlighted (Python's
// Tree.NodeHighlighted).
//
// It can be handled with an OnTreeNodeHighlighted method on a subclass of Tree
// or on a parent node in the DOM.
type TreeNodeHighlighted struct {
	Message
	// Node is the node that was highlighted.
	Node *TreeNode
}

// NewTreeNodeHighlighted creates a TreeNodeHighlighted message for node.
func NewTreeNodeHighlighted(node *TreeNode) *TreeNodeHighlighted {
	message := &TreeNodeHighlighted{Node: node}
	InitMessage(message, MessageWithBubble(true), MessageWithHandlerName("on_tree_node_highlighted"))
	return message
}

// Control returns the tree that sent the message.
func (m *TreeNodeHighlighted) Control() any {
	if m == nil {
		return nil
	}
	return treeMessageControl(m.Node)
}

// TreeNodeSelected is sent when a node is selected (Python's
// Tree.NodeSelected).
//
// It can be handled with an OnTreeNodeSelected method on a subclass of Tree or
// on a parent node in the DOM.
type TreeNodeSelected struct {
	Message
	// Node is the node that was selected.
	Node *TreeNode
}

// NewTreeNodeSelected creates a TreeNodeSelected message for node.
func NewTreeNodeSelected(node *TreeNode) *TreeNodeSelected {
	message := &TreeNodeSelected{Node: node}
	InitMessage(message, MessageWithBubble(true), MessageWithHandlerName("on_tree_node_selected"))
	return message
}

// Control returns the tree that sent the message.
func (m *TreeNodeSelected) Control() any {
	if m == nil {
		return nil
	}
	return treeMessageControl(m.Node)
}

// ---------------------------------------------------------------------------
// TreeLine
// ---------------------------------------------------------------------------

// treeLine is a single visible line of the tree (Python's _TreeLine): the
// path of nodes from the (possibly hidden) root to the node on this line, and
// whether the node is the last child of its parent.
type treeLine struct {
	path []*TreeNode
	last bool
}

// node returns the node associated with this line.
func (l treeLine) node() *TreeNode { return l.path[len(l.path)-1] }

// guideWidth returns the cell width of the line's indentation guides (Python's
// _TreeLine._get_guide_width).
func (l treeLine) guideWidth(guideDepth int, showRoot bool) int {
	if showRoot {
		depth := len(l.path) - 1
		if depth < 0 {
			depth = 0
		}
		return depth * guideDepth
	}
	width := 0
	if len(l.path) > 1 {
		width += (len(l.path) - 1) * guideDepth
	}
	return width
}

// treeLinePathContains reports whether node is in the line's path (identity
// comparison, matching Python's `node in path`).
func treeLinePathContains(path []*TreeNode, node *TreeNode) bool {
	for _, candidate := range path {
		if candidate == node {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// TreeNode
// ---------------------------------------------------------------------------

// TreeNode is an object that represents a "node" in a Tree (Python's TreeNode).
type TreeNode struct {
	tree *Tree

	parent *TreeNode
	id     NodeID
	label  *rich.Text

	// Data is the optional data associated with the tree node (Python's
	// TreeNode.data).
	Data any

	expanded bool

	children []*TreeNode

	hover    bool
	selected bool

	allowExpand bool
	updates     int
	line        int
}

// treeNodeInitConfig holds the keyword-only arguments of TreeNode.__init__.
type treeNodeInitConfig struct {
	expanded    bool
	allowExpand bool
}

// TreeNodeInitOption configures a TreeNode created with NewTreeNode.
type TreeNodeInitOption func(*treeNodeInitConfig)

// WithTreeNodeExpanded sets whether the node starts expanded (Python's
// expanded= keyword argument; default true).
func WithTreeNodeExpanded(expanded bool) TreeNodeInitOption {
	return func(config *treeNodeInitConfig) { config.expanded = expanded }
}

// WithTreeNodeAllowExpand sets whether the node may be expanded (Python's
// allow_expand= keyword argument; default true).
func WithTreeNodeAllowExpand(allowExpand bool) TreeNodeInitOption {
	return func(config *treeNodeInitConfig) { config.allowExpand = allowExpand }
}

// NewTreeNode creates a TreeNode attached to tree (Python's TreeNode.__init__).
//
// label is processed with tree.ProcessLabel. expanded and allowExpand default to
// true, matching Python.
func NewTreeNode(tree *Tree, parent *TreeNode, id NodeID, label any, data any, options ...TreeNodeInitOption) *TreeNode {
	config := treeNodeInitConfig{expanded: true, allowExpand: true}
	for _, apply := range options {
		if apply != nil {
			apply(&config)
		}
	}
	if tree == nil {
		panic("TreeNode requires a Tree")
	}
	node := &TreeNode{
		tree:        tree,
		parent:      parent,
		id:          id,
		label:       tree.callProcessLabel(label),
		Data:        data,
		expanded:    config.expanded,
		children:    make([]*TreeNode, 0),
		hover:       false,
		selected:    false,
		allowExpand: config.allowExpand,
		updates:     0,
		line:        -1,
	}
	return node
}

// Tree returns the tree that this node is attached to (Python's
// TreeNode.tree).
func (n *TreeNode) Tree() *Tree {
	if n == nil {
		return nil
	}
	return n.tree
}

// Children returns a copy of the child nodes of this node (Python's
// TreeNode.children, an immutable sequence).
func (n *TreeNode) Children() []*TreeNode {
	if n == nil {
		return nil
	}
	children := make([]*TreeNode, len(n.children))
	copy(children, n.children)
	return children
}

// Siblings returns the siblings of this node, including the node itself
// (Python's TreeNode.siblings).
func (n *TreeNode) Siblings() []*TreeNode {
	if n == nil {
		return nil
	}
	if n.parent == nil {
		return []*TreeNode{n}
	}
	return n.parent.Children()
}

// treeNodeIndex returns the index of node in children (identity comparison),
// or -1 when it is not present.
func treeNodeIndex(children []*TreeNode, node *TreeNode) int {
	for index, child := range children {
		if child == node {
			return index
		}
	}
	return -1
}

// Line returns the line number for this node, or -1 if it is not displayed
// (Python's TreeNode.line).
func (n *TreeNode) Line() int {
	if n == nil {
		return -1
	}
	return n.line
}

// ID returns the ID of this node (Python's TreeNode.id).
func (n *TreeNode) ID() NodeID {
	if n == nil {
		return 0
	}
	return n.id
}

// Parent returns the parent of this node, or nil (Python's TreeNode.parent).
func (n *TreeNode) Parent() *TreeNode {
	if n == nil {
		return nil
	}
	return n.parent
}

// NextSibling returns the next sibling after this node, or nil (Python's
// TreeNode.next_sibling).
func (n *TreeNode) NextSibling() *TreeNode {
	if n == nil {
		return nil
	}
	siblings := n.Siblings()
	index := treeNodeIndex(siblings, n)
	if index < 0 {
		panic(fmt.Sprintf("ValueError: %v is not in list", n))
	}
	index++
	if index >= len(siblings) {
		return nil
	}
	return siblings[index]
}

// PreviousSibling returns the previous sibling before this node, or nil
// (Python's TreeNode.previous_sibling).
func (n *TreeNode) PreviousSibling() *TreeNode {
	if n == nil {
		return nil
	}
	siblings := n.Siblings()
	index := treeNodeIndex(siblings, n)
	if index < 0 {
		panic(fmt.Sprintf("ValueError: %v is not in list", n))
	}
	index--
	if index < 0 || index >= len(siblings) {
		return nil
	}
	return siblings[index]
}

// IsExpanded reports whether this node is expanded (Python's
// TreeNode.is_expanded).
func (n *TreeNode) IsExpanded() bool { return n != nil && n.expanded }

// IsCollapsed reports whether this node is collapsed (Python's
// TreeNode.is_collapsed).
func (n *TreeNode) IsCollapsed() bool { return n == nil || !n.expanded }

// IsLast reports whether this node is the last child of its parent (Python's
// TreeNode.is_last).
func (n *TreeNode) IsLast() bool {
	if n == nil {
		return true
	}
	if n.parent == nil {
		return true
	}
	parentChildren := n.parent.children
	return len(parentChildren) > 0 && parentChildren[len(parentChildren)-1] == n
}

// IsRoot reports whether this node is the root of its tree (Python's
// TreeNode.is_root).
func (n *TreeNode) IsRoot() bool {
	return n != nil && n.tree != nil && n == n.tree.Root
}

// AllowExpand reports whether this node is allowed to expand (Python's
// TreeNode.allow_expand).
func (n *TreeNode) AllowExpand() bool { return n != nil && n.allowExpand }

// SetAllowExpand sets whether the node may be expanded, bumping the node's
// update counter (Python's allow_expand setter).
func (n *TreeNode) SetAllowExpand(allowExpand bool) {
	if n == nil {
		return
	}
	n.allowExpand = allowExpand
	n.updates++
}

// setHover updates the private hover state (Python's _hover setter).
func (n *TreeNode) setHover(hover bool) {
	n.updates++
	n.hover = hover
}

// setSelected updates the private selected state (Python's _selected setter).
func (n *TreeNode) setSelected(selected bool) {
	n.updates++
	n.selected = selected
}

// reset clears the transient hover/selected state and bumps the update counter
// (Python's TreeNode._reset).
func (n *TreeNode) reset() {
	n.hover = false
	n.selected = false
	n.updates++
}

// expandInternal marks the node and optionally all descendants as expanded and
// posts the NodeExpanded message (Python's TreeNode._expand).
func (n *TreeNode) expandInternal(expandAll bool) {
	n.expanded = true
	n.updates++
	message := NewTreeNodeExpanded(n)
	message.SetSender(&n.tree.MessagePump)
	n.tree.PostMessage(message)
	if expandAll {
		for _, child := range n.Children() {
			child.expandInternal(expandAll)
		}
	}
}

// Expand expands the node, showing its children (Python's TreeNode.expand).
// It returns the node for chaining.
func (n *TreeNode) Expand() *TreeNode {
	if n == nil {
		return n
	}
	n.expandInternal(false)
	n.tree.invalidate()
	return n
}

// ExpandAll expands the node and all nodes below it (Python's
// TreeNode.expand_all). It returns the node for chaining.
func (n *TreeNode) ExpandAll() *TreeNode {
	if n == nil {
		return n
	}
	n.expandInternal(true)
	n.tree.invalidate()
	return n
}

// collapseInternal marks the node and optionally all descendants as collapsed
// and posts the NodeCollapsed message (Python's TreeNode._collapse).
func (n *TreeNode) collapseInternal(collapseAll bool) {
	n.expanded = false
	n.updates++
	message := NewTreeNodeCollapsed(n)
	message.SetSender(&n.tree.MessagePump)
	n.tree.PostMessage(message)
	if collapseAll {
		for _, child := range n.Children() {
			child.collapseInternal(collapseAll)
		}
	}
}

// Collapse collapses the node, hiding its children (Python's
// TreeNode.collapse). It returns the node for chaining.
func (n *TreeNode) Collapse() *TreeNode {
	if n == nil {
		return n
	}
	n.collapseInternal(false)
	n.tree.invalidate()
	return n
}

// CollapseAll collapses the node and all nodes below it (Python's
// TreeNode.collapse_all). It returns the node for chaining.
func (n *TreeNode) CollapseAll() *TreeNode {
	if n == nil {
		return n
	}
	n.collapseInternal(true)
	n.tree.invalidate()
	return n
}

// Toggle toggles the node's expanded state (Python's TreeNode.toggle). It
// returns the node for chaining.
func (n *TreeNode) Toggle() *TreeNode {
	if n == nil {
		return n
	}
	if n.expanded {
		n.Collapse()
	} else {
		n.Expand()
	}
	return n
}

// ToggleAll toggles the node's expanded state and makes all nodes below it
// match (Python's TreeNode.toggle_all). It returns the node for chaining.
func (n *TreeNode) ToggleAll() *TreeNode {
	if n == nil {
		return n
	}
	if n.expanded {
		n.CollapseAll()
	} else {
		n.ExpandAll()
	}
	return n
}

// Label returns the label for the node (Python's TreeNode.label).
func (n *TreeNode) Label() *rich.Text {
	if n == nil {
		return nil
	}
	return n.label
}

// SetLabel sets a new label for the node (Python's TreeNode.set_label and the
// label property setter). label may be a string (parsed as markup) or a
// *rich.Text.
func (n *TreeNode) SetLabel(label any) {
	if n == nil {
		return
	}
	n.updates++
	textLabel := n.tree.callProcessLabel(label)
	n.label = textLabel
	tree := n.tree
	tree.CallLater(func() { tree.refreshNode(n) })
}

// ---------------------------------------------------------------------------
// TreeNode add options
// ---------------------------------------------------------------------------

// treeNodeAddConfig holds the keyword-only arguments of TreeNode.add.
type treeNodeAddConfig struct {
	hasBefore   bool
	beforeNode  *TreeNode
	beforeIdx   int
	hasAfter    bool
	afterNode   *TreeNode
	afterIdx    int
	expand      bool
	allowExpand bool
}

// TreeNodeOption configures a node created with TreeNode.Add or
// TreeNode.AddLeaf (the Go equivalent of the keyword-only arguments before,
// after, expand and allow_expand).
type TreeNodeOption func(*treeNodeAddConfig)

// WithNodeBeforeIndex inserts the new node before the given child index.
func WithNodeBeforeIndex(index int) TreeNodeOption {
	return func(config *treeNodeAddConfig) {
		config.hasBefore = true
		config.beforeNode = nil
		config.beforeIdx = index
	}
}

// WithNodeBefore inserts the new node before the given child node.
func WithNodeBefore(node *TreeNode) TreeNodeOption {
	return func(config *treeNodeAddConfig) {
		if node == nil {
			return
		}
		config.hasBefore = true
		config.beforeNode = node
	}
}

// WithNodeAfterIndex inserts the new node after the given child index.
func WithNodeAfterIndex(index int) TreeNodeOption {
	return func(config *treeNodeAddConfig) {
		config.hasAfter = true
		config.afterNode = nil
		config.afterIdx = index
	}
}

// WithNodeAfter inserts the new node after the given child node.
func WithNodeAfter(node *TreeNode) TreeNodeOption {
	return func(config *treeNodeAddConfig) {
		if node == nil {
			return
		}
		config.hasAfter = true
		config.afterNode = node
	}
}

// WithNodeExpand sets whether the new node is expanded (Python's expand=
// keyword argument; default false).
func WithNodeExpand(expand bool) TreeNodeOption {
	return func(config *treeNodeAddConfig) { config.expand = expand }
}

// WithNodeAllowExpand sets whether the user may expand the new node (Python's
// allow_expand= keyword argument; default true).
func WithNodeAllowExpand(allowExpand bool) TreeNodeOption {
	return func(config *treeNodeAddConfig) { config.allowExpand = allowExpand }
}

// pyInsert inserts value into slice at index with Python list.insert semantics
// (negative indexes count from the end; out of range indexes clamp).
func pyInsert[T any](slice []T, index int, value T) []T {
	if index < 0 {
		index += len(slice)
		if index < 0 {
			index = 0
		}
	}
	if index > len(slice) {
		index = len(slice)
	}
	slice = append(slice, value)
	copy(slice[index+1:], slice[index:])
	slice[index] = value
	return slice
}

// Add adds a node to the sub-tree (Python's TreeNode.add).
//
// label may be a string (parsed as markup) or a *rich.Text. data is the
// optional data associated with the node. Options configure before/after
// insertion (before/after may be an index or a child node), expand and
// allow_expand.
//
// Add panics with an *AddNodeError if both before and after are provided, or if
// a node given to before/after is not a child of this node (mirroring Python's
// AddNodeError). It returns the new node.
func (n *TreeNode) Add(label any, data any, options ...TreeNodeOption) *TreeNode {
	if n == nil {
		panic("TreeNode.Add called on nil node")
	}
	config := treeNodeAddConfig{allowExpand: true}
	for _, apply := range options {
		if apply != nil {
			apply(&config)
		}
	}
	if config.hasBefore && config.hasAfter {
		panic(NewAddNodeError("Unable to add a node both before and after a node"))
	}

	insertIndex := len(n.children)

	if config.hasBefore {
		if config.beforeNode != nil {
			index := treeNodeIndex(n.children, config.beforeNode)
			if index < 0 {
				panic(NewAddNodeError("The node specified for `before` is not a child of this node"))
			}
			insertIndex = index
		} else {
			insertIndex = config.beforeIdx
		}
	}

	if config.hasAfter {
		if config.afterNode != nil {
			index := treeNodeIndex(n.children, config.afterNode)
			if index < 0 {
				panic(NewAddNodeError("The node specified for `after` is not a child of this node"))
			}
			insertIndex = index + 1
		} else {
			insertIndex = config.afterIdx + 1
			if config.afterIdx < 0 {
				insertIndex += len(n.children)
			}
		}
	}

	textLabel := n.tree.callProcessLabel(label)
	node := n.tree.addNode(n, textLabel, data, false)
	node.expanded = config.expand
	node.allowExpand = config.allowExpand
	n.updates++
	n.children = pyInsert(n.children, insertIndex, node)
	n.tree.invalidate()

	return node
}

// AddLeaf adds a "leaf" node (a node that cannot be expanded) (Python's
// TreeNode.add_leaf). It returns the new node.
func (n *TreeNode) AddLeaf(label any, data any, options ...TreeNodeOption) *TreeNode {
	// Python: self.add(label, data, before=before, after=after, expand=False,
	// allow_expand=False)
	node := n.Add(label, data, options...)
	node.expanded = false
	node.allowExpand = false
	return node
}

// removeChildrenInternal removes all child nodes of this node (Python's
// TreeNode._remove_children).
func (n *TreeNode) removeChildrenInternal() {
	for index := len(n.children) - 1; index >= 0; index-- {
		if index < len(n.children) {
			n.children[index].removeInternal()
		}
	}
}

// removeInternal removes this node and all its children from the tree (Python's
// TreeNode._remove).
func (n *TreeNode) removeInternal() {
	n.removeChildrenInternal()
	if n.parent == nil {
		panic("AssertionError: node has no parent")
	}
	index := treeNodeIndex(n.parent.children, n)
	if index >= 0 {
		n.parent.children = append(n.parent.children[:index], n.parent.children[index+1:]...)
	}
	delete(n.tree.treeNodes, n.id)
}

// Remove removes this node from the tree (Python's TreeNode.remove).
//
// It returns a *RemoveRootError if called on the root of the tree.
func (n *TreeNode) Remove() error {
	if n == nil {
		return nil
	}
	if n.IsRoot() {
		return NewRemoveRootError("Attempt to remove the root node of a Tree.")
	}
	n.removeInternal()
	n.tree.invalidate()
	return nil
}

// RemoveChildren removes any child nodes of this node (Python's
// TreeNode.remove_children).
func (n *TreeNode) RemoveChildren() {
	if n == nil {
		return
	}
	n.removeChildrenInternal()
	n.tree.invalidate()
}

// Refresh initiates a refresh (repaint) of this node (Python's
// TreeNode.refresh).
func (n *TreeNode) Refresh() {
	if n == nil {
		return
	}
	n.updates++
	n.tree.refreshLine(n.line)
}

// ---------------------------------------------------------------------------
// Tree class configuration and constructor
// ---------------------------------------------------------------------------

// treeConfig holds the keyword arguments of Tree.__init__.
type treeConfig struct {
	name     *string
	id       *string
	classes  *string
	disabled bool
}

// TreeOption configures a Tree created with NewTree (Python's name=, id=,
// classes= and disabled= keyword arguments). WidgetOption values are also
// accepted by NewTree, so the common widget options may be used directly.
type TreeOption func(*treeConfig)

// WithTreeName sets the widget name (Python's name= argument).
func WithTreeName(name string) TreeOption {
	return func(config *treeConfig) {
		value := name
		config.name = &value
	}
}

// WithTreeID sets the widget ID (Python's id= argument).
func WithTreeID(id string) TreeOption {
	return func(config *treeConfig) {
		value := id
		config.id = &value
	}
}

// WithTreeClasses sets the widget CSS classes (Python's classes= argument).
func WithTreeClasses(classes string) TreeOption {
	return func(config *treeConfig) {
		value := classes
		config.classes = &value
	}
}

// WithTreeDisabled sets whether the tree is disabled (Python's disabled=
// argument).
func WithTreeDisabled(disabled bool) TreeOption {
	return func(config *treeConfig) { config.disabled = disabled }
}

// treeLineCacheKey is the key used by the line cache (Python's LineCacheKey
// tuple: y, is_hover, width, _updates, _pseudo_class_state and the tuple of
// node updates along the line's path).
type treeLineCacheKey struct {
	y           int
	isHover     bool
	width       int
	updates     int
	pseudo      PseudoClasses
	pathUpdates string
}

// Tree is a widget for displaying and navigating data in a tree (Python's
// Tree).
type Tree struct {
	ScrollView

	// Root is the root node of the tree (Python's Tree.root).
	Root *TreeNode

	// IconNode is the unicode "icon" used for an expandable node (Python's
	// ICON_NODE class attribute).
	IconNode string
	// IconNodeExpanded is the unicode "icon" used for an expanded node
	// (Python's ICON_NODE_EXPANDED class attribute).
	IconNodeExpanded string

	showRootReactive     *txreactive.Reactive[bool]
	hoverLineReactive    *txreactive.Reactive[int]
	cursorLineReactive   *txreactive.Reactive[int]
	showGuidesReactive   *txreactive.Reactive[bool]
	guideDepthReactive   *txreactive.Reactive[int]
	autoExpandReactive   *txreactive.Reactive[bool]
	centerScrollReactive *txreactive.Reactive[bool]

	updates          int
	treeNodes        map[NodeID]*TreeNode
	currentID        int
	lineCache        *txpycompat.LRUCache[treeLineCacheKey, *txrender.Strip]
	treeLinesCached  []treeLine
	cursorNode       *TreeNode
	pseudoClassState PseudoClasses
}

// NewTree creates a Tree (Python's Tree(label, data=None, *, name=None,
// id=None, classes=None, disabled=False)).
//
// label may be a string (parsed as markup) or a *rich.Text. data is the optional
// data associated with the root node. Options may be TreeOption or WidgetOption
// values.
func NewTree(label any, data any, options ...any) *Tree {
	tree := &Tree{}
	tree.InitTree(tree, label, data, options...)
	return tree
}

// Init initializes the embedded Tree for a type that embeds it (Python's
// Tree.__init__ hook for subclasses). The label defaults to empty and data to
// nil.
func (t *Tree) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = t
	}
	t.InitTree(owner, "", nil, widgetOptionsAny(options)...)
}

// InitTree initialises an embedded Tree for owner (the Go equivalent of
// Python's Tree.__init__ for subclasses such as DirectoryTree). Most callers
// should use NewTree instead.
func (t *Tree) InitTree(owner any, label any, data any, options ...any) {
	if owner == nil {
		owner = t
	}
	config := treeConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options)+4)
	for _, option := range options {
		switch value := option.(type) {
		case TreeOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		}
	}
	if config.name != nil {
		widgetOptions = append(widgetOptions, WithName(*config.name))
	}
	if config.id != nil {
		widgetOptions = append(widgetOptions, WithID(*config.id))
	}
	if config.classes != nil {
		widgetOptions = append(widgetOptions, WithClasses(*config.classes))
	}
	widgetOptions = append(widgetOptions, WithDisabled(config.disabled))

	t.Root = nil
	t.IconNode = TreeIconNode
	t.IconNodeExpanded = TreeIconNodeExpanded
	t.updates = 0
	t.treeNodes = map[NodeID]*TreeNode{}
	t.currentID = 0
	t.lineCache = txpycompat.NewLRUCache[treeLineCacheKey, *txrender.Strip](1024)
	t.treeLinesCached = nil
	t.cursorNode = nil
	t.pseudoClassState = PseudoClasses{}

	t.Widget.Init(owner, widgetOptions...)
	t.bindTreeReactives()

	textLabel := t.callProcessLabel(label)
	t.Root = t.addNode(nil, textLabel, data, false)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (t *Tree) DOMCSSTypeName() string { return "Tree" }

// DOMDefaultCSS returns the DEFAULT_CSS of Tree.
func (t *Tree) DOMDefaultCSS() string { return TreeDefaultCSS }

// DOMBindings returns the keyboard bindings of Tree.
func (t *Tree) DOMBindings() []txbinding.BindingType { return treeBindings() }

// DOMComponentClasses returns the COMPONENT_CLASSES of Tree.
func (t *Tree) DOMComponentClasses() []string { return treeComponentClasses() }

// DOMCanFocus returns can_focus=True.
func (t *Tree) DOMCanFocus() bool { return true }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (t *Tree) DOMAllowSelect() bool { return false }

// ---------------------------------------------------------------------------
// Reactive attributes
// ---------------------------------------------------------------------------

// bindTreeReactives creates and binds the reactive attributes of Tree,
// mirroring the class-level reactive descriptors in _tree.py.
func (t *Tree) bindTreeReactives() {
	bind := func(reactive any, name string) {
		if binder, ok := reactive.(interface {
			Bind(txreactive.ReactiveHost, string) error
		}); ok {
			_ = binder.Bind(t, name)
		}
	}

	t.showRootReactive = txreactive.NewReactive(true)
	t.showRootReactive.Watch(func(_, value bool) { t.dispatchWatchShowRoot(value) })
	bind(t.showRootReactive, "show_root")

	t.hoverLineReactive = txreactive.NewVar(-1)
	t.hoverLineReactive.Watch(func(previous, value int) { t.dispatchWatchHoverLine(previous, value) })
	bind(t.hoverLineReactive, "hover_line")

	t.cursorLineReactive = txreactive.NewVar(-1, txreactive.WithReactiveAlwaysUpdate(true))
	t.cursorLineReactive.Validate(func(value int) int { return t.dispatchValidateCursorLine(value) })
	t.cursorLineReactive.Watch(func(previous, value int) { t.dispatchWatchCursorLine(previous, value) })
	bind(t.cursorLineReactive, "cursor_line")

	t.showGuidesReactive = txreactive.NewReactive(true)
	bind(t.showGuidesReactive, "show_guides")

	t.guideDepthReactive = txreactive.NewReactiveDescriptor(4)
	t.guideDepthReactive.Validate(func(value int) int { return t.dispatchValidateGuideDepth(value) })
	t.guideDepthReactive.Watch(func(_, value int) { t.dispatchWatchGuideDepth(value) })
	bind(t.guideDepthReactive, "guide_depth")

	t.autoExpandReactive = txreactive.NewVar(true)
	bind(t.autoExpandReactive, "auto_expand")

	t.centerScrollReactive = txreactive.NewVar(false)
	bind(t.centerScrollReactive, "center_scroll")
}

// ShowRoot returns whether the root of the tree is shown (Python's show_root
// reactive).
func (t *Tree) ShowRoot() bool { return t.showRootReactive.Get() }

// SetShowRoot sets whether the root of the tree is shown.
func (t *Tree) SetShowRoot(showRoot bool) error { return t.showRootReactive.Set(showRoot) }

// ShowRootReactive returns the bound show_root reactive descriptor.
func (t *Tree) ShowRootReactive() *txreactive.Reactive[bool] { return t.showRootReactive }

// HoverLine returns the line number under the mouse pointer, or -1 if not
// under the mouse pointer (Python's hover_line var).
func (t *Tree) HoverLine() int { return t.hoverLineReactive.Get() }

// SetHoverLine sets the line number under the mouse pointer.
func (t *Tree) SetHoverLine(hoverLine int) error { return t.hoverLineReactive.Set(hoverLine) }

// HoverLineReactive returns the bound hover_line reactive descriptor.
func (t *Tree) HoverLineReactive() *txreactive.Reactive[int] { return t.hoverLineReactive }

// CursorLine returns the line with the cursor, or -1 if no cursor (Python's
// cursor_line var).
func (t *Tree) CursorLine() int { return t.cursorLineReactive.Get() }

// SetCursorLine sets the line with the cursor.
func (t *Tree) SetCursorLine(cursorLine int) error { return t.cursorLineReactive.Set(cursorLine) }

// CursorLineReactive returns the bound cursor_line reactive descriptor.
func (t *Tree) CursorLineReactive() *txreactive.Reactive[int] { return t.cursorLineReactive }

// ShowGuides returns whether display of tree guide lines is enabled (Python's
// show_guides reactive).
func (t *Tree) ShowGuides() bool { return t.showGuidesReactive.Get() }

// SetShowGuides enables or disables the display of tree guide lines.
func (t *Tree) SetShowGuides(showGuides bool) error { return t.showGuidesReactive.Set(showGuides) }

// ShowGuidesReactive returns the bound show_guides reactive descriptor.
func (t *Tree) ShowGuidesReactive() *txreactive.Reactive[bool] { return t.showGuidesReactive }

// GuideDepth returns the indent depth of tree nodes (Python's guide_depth
// reactive).
func (t *Tree) GuideDepth() int { return t.guideDepthReactive.Get() }

// SetGuideDepth sets the indent depth of tree nodes (validated to 2..10).
func (t *Tree) SetGuideDepth(guideDepth int) error { return t.guideDepthReactive.Set(guideDepth) }

// GuideDepthReactive returns the bound guide_depth reactive descriptor.
func (t *Tree) GuideDepthReactive() *txreactive.Reactive[int] { return t.guideDepthReactive }

// AutoExpand returns whether tree nodes are auto-expanded when selected
// (Python's auto_expand var).
func (t *Tree) AutoExpand() bool { return t.autoExpandReactive.Get() }

// SetAutoExpand sets whether tree nodes are auto-expanded when selected.
func (t *Tree) SetAutoExpand(autoExpand bool) error { return t.autoExpandReactive.Set(autoExpand) }

// AutoExpandReactive returns the bound auto_expand reactive descriptor.
func (t *Tree) AutoExpandReactive() *txreactive.Reactive[bool] { return t.autoExpandReactive }

// CenterScroll returns whether the selected node is kept in the center of the
// control where possible (Python's center_scroll var).
func (t *Tree) CenterScroll() bool { return t.centerScrollReactive.Get() }

// SetCenterScroll sets whether scrolling centers the selected node.
func (t *Tree) SetCenterScroll(centerScroll bool) error {
	return t.centerScrollReactive.Set(centerScroll)
}

// CenterScrollReactive returns the bound center_scroll reactive descriptor.
func (t *Tree) CenterScrollReactive() *txreactive.Reactive[bool] { return t.centerScrollReactive }

// dispatchWatchShowRoot invokes a subclass WatchShowRoot override when present.
func (t *Tree) dispatchWatchShowRoot(showRoot bool) {
	if override, ok := t.outerSelf().(interface{ WatchShowRoot(bool) }); ok {
		override.WatchShowRoot(showRoot)
		return
	}
	t.WatchShowRoot(showRoot)
}

// dispatchWatchGuideDepth invokes a subclass WatchGuideDepth override when
// present.
func (t *Tree) dispatchWatchGuideDepth(guideDepth int) {
	if override, ok := t.outerSelf().(interface{ WatchGuideDepth(int) }); ok {
		override.WatchGuideDepth(guideDepth)
		return
	}
	t.WatchGuideDepth(guideDepth)
}

// dispatchWatchHoverLine invokes a subclass WatchHoverLine override when
// present.
func (t *Tree) dispatchWatchHoverLine(previousHoverLine, hoverLine int) {
	if override, ok := t.outerSelf().(interface{ WatchHoverLine(int, int) }); ok {
		override.WatchHoverLine(previousHoverLine, hoverLine)
		return
	}
	t.WatchHoverLine(previousHoverLine, hoverLine)
}

// dispatchWatchCursorLine invokes a subclass WatchCursorLine override when
// present.
func (t *Tree) dispatchWatchCursorLine(previousLine, line int) {
	if override, ok := t.outerSelf().(interface{ WatchCursorLine(int, int) }); ok {
		override.WatchCursorLine(previousLine, line)
		return
	}
	t.WatchCursorLine(previousLine, line)
}

// dispatchValidateCursorLine invokes a subclass ValidateCursorLine override
// when present.
func (t *Tree) dispatchValidateCursorLine(value int) int {
	if override, ok := t.outerSelf().(interface{ ValidateCursorLine(int) int }); ok {
		return override.ValidateCursorLine(value)
	}
	return t.ValidateCursorLine(value)
}

// dispatchValidateGuideDepth invokes a subclass ValidateGuideDepth override
// when present.
func (t *Tree) dispatchValidateGuideDepth(value int) int {
	if override, ok := t.outerSelf().(interface{ ValidateGuideDepth(int) int }); ok {
		return override.ValidateGuideDepth(value)
	}
	return t.ValidateGuideDepth(value)
}

// ValidateCursorLine prevents the cursor line from going outside of range
// (Python's validate_cursor_line).
func (t *Tree) ValidateCursorLine(value int) int {
	return txgeom.Clamp(value, 0, len(t.treeLines())-1)
}

// ValidateGuideDepth restricts the guide depth to a reasonable range (Python's
// validate_guide_depth: 2..10).
func (t *Tree) ValidateGuideDepth(value int) int {
	return txgeom.Clamp(value, 2, 10)
}

// WatchShowRoot resets the cursor and invalidates caches when show_root changes
// (Python's watch_show_root).
func (t *Tree) WatchShowRoot(showRoot bool) {
	_ = t.SetCursorLine(-1)
	t.invalidate()
}

// WatchGuideDepth invalidates caches when guide_depth changes (Python's
// watch_guide_depth).
func (t *Tree) WatchGuideDepth(guideDepth int) {
	t.invalidate()
}

// WatchHoverLine updates the hovered nodes when hover_line changes (Python's
// watch_hover_line).
func (t *Tree) WatchHoverLine(previousHoverLine, hoverLine int) {
	if previousNode := t.getNode(previousHoverLine); previousNode != nil {
		t.refreshNode(previousNode)
		previousNode.setHover(false)
	}
	if node := t.getNode(hoverLine); node != nil {
		t.refreshNode(node)
		node.setHover(true)
	}
}

// WatchCursorLine updates the selected nodes and posts NodeHighlighted when
// cursor_line changes (Python's watch_cursor_line).
func (t *Tree) WatchCursorLine(previousLine, line int) {
	previousNode := t.getNode(previousLine)
	node := t.getNode(line)

	if t.cursorNode != nil {
		t.cursorNode.setSelected(false)
	}
	if previousNode != nil {
		previousNode.setSelected(false)
	}
	if node != nil {
		node.setSelected(true)
		t.cursorNode = node
	} else {
		t.cursorNode = nil
	}

	if previousLine == line {
		// No change, so no need for refresh
		return
	}

	if previousNode != nil {
		t.refreshNode(previousNode)
	}
	if node != nil {
		t.refreshNode(node)
		if previousNode != node {
			t.PostMessage(NewTreeNodeHighlighted(node))
		}
	}
}

// ---------------------------------------------------------------------------
// Labels
// ---------------------------------------------------------------------------

// treeTextFromAny converts a label argument to a *rich.Text. It accepts a
// string, *rich.Text or rich.Text.
func treeTextFromAny(label any) *rich.Text {
	switch value := label.(type) {
	case *rich.Text:
		if value == nil {
			panic("label must be a str or Text, not None")
		}
		return value
	case rich.Text:
		return &value
	case string:
		text, err := rich.TextFromMarkup(value)
		if err != nil {
			panic(err)
		}
		return text
	default:
		panic(fmt.Sprintf("label must be a str or Text, not %T", label))
	}
}

// callProcessLabel calls the ProcessLabel method, dispatching to a subclass
// override when present. Overrides may return either *rich.Text or rich.Text,
// matching Go implementations that return a Text value.
func (t *Tree) callProcessLabel(label any) *rich.Text {
	switch override := t.outerSelf().(type) {
	case interface{ ProcessLabel(any) *rich.Text }:
		return override.ProcessLabel(label)
	case interface{ ProcessLabel(any) rich.Text }:
		text := override.ProcessLabel(label)
		return &text
	}
	return t.ProcessLabel(label)
}

// callRenderLabel calls the RenderLabel method, dispatching to a subclass
// override when present. Overrides may return either *rich.Text or rich.Text.
func (t *Tree) callRenderLabel(node *TreeNode, baseStyle, style rich.Style) *rich.Text {
	switch override := t.outerSelf().(type) {
	case interface {
		RenderLabel(*TreeNode, rich.Style, rich.Style) *rich.Text
	}:
		return override.RenderLabel(node, baseStyle, style)
	case interface {
		RenderLabel(*TreeNode, rich.Style, rich.Style) rich.Text
	}:
		text := override.RenderLabel(node, baseStyle, style)
		return &text
	}
	return t.RenderLabel(node, baseStyle, style)
}

// callGetLabelWidth calls the GetLabelWidth method, dispatching to a subclass
// override when present.
func (t *Tree) callGetLabelWidth(node *TreeNode) int {
	if override, ok := t.outerSelf().(interface{ GetLabelWidth(*TreeNode) int }); ok {
		return override.GetLabelWidth(node)
	}
	return t.GetLabelWidth(node)
}

// ProcessLabel processes a string or Text value into a label (Python's
// Tree.process_label). A string is parsed as console markup. Only the first
// line is kept. May be overridden in a subclass to change how labels are
// rendered.
func (t *Tree) ProcessLabel(label any) *rich.Text {
	textLabel := treeTextFromAny(label)
	return textLabel.Split("\n").GetItem(0)
}

// RenderLabel renders a label for the given node (Python's Tree.render_label).
// Override this to modify how labels are rendered.
func (t *Tree) RenderLabel(node *TreeNode, baseStyle, style rich.Style) *rich.Text {
	nodeLabel := node.label.Copy()
	nodeLabel.Stylize(style)

	prefix := ""
	prefixStyle := baseStyle
	if node.allowExpand {
		if node.expanded {
			prefix = t.IconNodeExpanded
		} else {
			prefix = t.IconNode
		}
		prefixStyle = baseStyle.Add(&TreeToggleStyle)
	}

	return rich.TextAssemble([]any{
		rich.TextPart{Text: prefix, Style: prefixStyle},
		nodeLabel,
	})
}

// GetLabelWidth returns the width of the node's label (Python's
// Tree.get_label_width). The default calls RenderLabel and returns the cell
// length; override this in a subclass for efficiency.
func (t *Tree) GetLabelWidth(node *TreeNode) int {
	label := t.callRenderLabel(node, rich.NullStyle(), rich.NullStyle())
	return label.CellLen()
}

// ---------------------------------------------------------------------------
// Internal node management
// ---------------------------------------------------------------------------

// newID creates a new node ID (Python's Tree._new_id).
func (t *Tree) newID() NodeID {
	id := t.currentID
	t.currentID++
	return NodeID(id)
}

// addNode adds a node to the tree's ID map and bumps the tree's update counter
// (Python's Tree._add_node).
func (t *Tree) addNode(parent *TreeNode, label *rich.Text, data any, expand bool) *TreeNode {
	node := NewTreeNode(t, parent, t.newID(), label, data, WithTreeNodeExpanded(expand))
	t.treeNodes[node.id] = node
	t.updates++
	return node
}

// clearLineCache clears the line cache and the cached tree lines (Python's
// Tree._clear_line_cache).
func (t *Tree) clearLineCache() {
	if t.lineCache != nil {
		t.lineCache.Clear()
	}
	t.treeLinesCached = nil
}

// invalidate invalidates caches and requests a layout refresh (Python's
// Tree._invalidate).
func (t *Tree) invalidate() {
	t.clearLineCache()
	t.updates++
	if t.Root != nil {
		t.Root.reset()
	}
	t.Refresh(WithDOMRefreshLayout(true))
}

// Clear clears all nodes under root (Python's Tree.clear). The root's label,
// data and expanded state are preserved.
func (t *Tree) Clear() *Tree {
	t.clearLineCache()
	t.currentID = 0
	rootLabel := t.Root.label
	rootData := t.Root.Data
	rootExpanded := t.Root.IsExpanded()
	t.Root = NewTreeNode(t, nil, t.newID(), rootLabel, rootData, WithTreeNodeExpanded(rootExpanded))
	t.updates++
	t.Refresh()
	return t
}

// Reset clears the tree and resets the root node (Python's Tree.reset).
func (t *Tree) Reset(label any, data ...any) *Tree {
	t.Clear()
	t.Root.SetLabel(label)
	var rootData any
	if len(data) > 0 {
		rootData = data[0]
	}
	t.Root.Data = rootData
	return t
}

// ---------------------------------------------------------------------------
// Cursor and selection
// ---------------------------------------------------------------------------

// CursorNode returns the currently selected node, or nil if there is no
// selection (Python's Tree.cursor_node).
func (t *Tree) CursorNode() *TreeNode {
	if t == nil {
		return nil
	}
	return t.cursorNode
}

// LastLine returns the index of the last line (Python's Tree.last_line).
func (t *Tree) LastLine() int {
	return len(t.treeLines()) - 1
}

// treeBoolOption returns the first bool from options, or fallback.
func treeBoolOption(options []bool, fallback bool) bool {
	if len(options) > 0 {
		return options[0]
	}
	return fallback
}

// MoveCursor moves the cursor to the given node, or resets the cursor when node
// is nil (Python's Tree.move_cursor). animate enables scrolling animation.
func (t *Tree) MoveCursor(node *TreeNode, animate ...bool) {
	previousCursorLine := t.CursorLine()
	if node == nil {
		_ = t.SetCursorLine(-1)
	} else {
		_ = t.SetCursorLine(node.line)
	}
	if node != nil && t.CursorNode() != nil {
		difference := t.CursorLine() - previousCursorLine
		if difference < 0 {
			difference = -difference
		}
		animateScroll := treeBoolOption(animate, false) && difference > 1
		t.ScrollToNode(t.CursorNode(), animateScroll)
	}
}

// MoveCursorToLine moves the cursor to the given line (Python's
// Tree.move_cursor_to_line). Negative indexes are offsets from the last line.
// animate enables scrolling animation. It returns a *TreeIndexError if the line
// does not exist.
func (t *Tree) MoveCursorToLine(line int, animate ...bool) error {
	if t.CursorLine() == line {
		return nil
	}
	treeLine, ok := t.treeLineAt(line)
	if !ok {
		return NewTreeIndexError(line)
	}
	t.MoveCursor(treeLine.node(), animate...)
	return nil
}

// SelectNode moves the cursor to the given node and selects it, or resets the
// cursor when node is nil (Python's Tree.select_node).
func (t *Tree) SelectNode(node *TreeNode) {
	t.MoveCursor(node)
	if node != nil {
		t.PostMessage(NewTreeNodeSelected(node))
	}
}

// Unselect hides and resets the cursor (Python's Tree.unselect). As in Python,
// the reactive value is set without running the validator or watchers.
func (t *Tree) Unselect() {
	_ = t.cursorLineReactive.SetRaw(-1)
	t.invalidate()
}

// OnTreeNodeSelected expands the selected node when auto_expand is true
// (Python's @on(NodeSelected) handler _expand_node_on_select).
func (t *Tree) OnTreeNodeSelected(event *TreeNodeSelected) {
	if event == nil || event.Node == nil {
		return
	}
	if t.AutoExpand() {
		t.toggleNode(event.Node)
	}
}

// ---------------------------------------------------------------------------
// Node lookups
// ---------------------------------------------------------------------------

// treeLineAt returns the tree line at index with Python list indexing
// semantics (negative indexes count from the end).
func (t *Tree) treeLineAt(index int) (treeLine, bool) {
	lines := t.treeLines()
	if index < 0 {
		index += len(lines)
	}
	if index < 0 || index >= len(lines) {
		return treeLine{}, false
	}
	return lines[index], true
}

// GetNodeAtLine returns the node for a given line, or nil if there is no node
// at that line (Python's Tree.get_node_at_line).
func (t *Tree) GetNodeAtLine(lineNo int) *TreeNode {
	if line, ok := t.treeLineAt(lineNo); ok {
		return line.node()
	}
	return nil
}

// getNode returns the node at line, with -1 meaning "no node" (Python's
// Tree._get_node).
func (t *Tree) getNode(line int) *TreeNode {
	if line == -1 {
		return nil
	}
	if treeLine, ok := t.treeLineAt(line); ok {
		return treeLine.node()
	}
	return nil
}

// GetNodeByID returns the tree node with the given ID (Python's
// Tree.get_node_by_id). It returns an *UnknownNodeID error when the ID is
// unknown.
func (t *Tree) GetNodeByID(nodeID NodeID) (*TreeNode, error) {
	if node, ok := t.treeNodes[nodeID]; ok {
		return node, nil
	}
	return nil, NewUnknownNodeID(nodeID)
}

// getLabelRegion returns the region occupied by the label of the node at line,
// or nil if the line is not in the tree (Python's Tree._get_label_region).
func (t *Tree) getLabelRegion(line int) *txgeom.Region {
	treeLine, ok := t.treeLineAt(line)
	if !ok {
		return nil
	}
	regionX := treeLine.guideWidth(t.GuideDepth(), t.ShowRoot())
	regionWidth := t.callGetLabelWidth(treeLine.node())
	region := txgeom.Region{X: regionX, Y: line, Width: regionWidth, Height: 1}
	return &region
}

// ---------------------------------------------------------------------------
// Scrolling
// ---------------------------------------------------------------------------

// ScrollToLine scrolls to the given line (Python's Tree.scroll_to_line).
func (t *Tree) ScrollToLine(line int, animate ...bool) {
	region := t.getLabelRegion(line)
	if region == nil {
		return
	}
	t.ScrollToRegion(
		*region,
		WithScrollAnimate(treeBoolOption(animate, true)),
		WithScrollForce(true),
		WithScrollCenter(t.CenterScroll()),
		WithScrollOriginVisible(false),
		WithScrollXAxis(false),
	)
}

// ScrollToNode scrolls to the given node (Python's Tree.scroll_to_node).
func (t *Tree) ScrollToNode(node *TreeNode, animate ...bool) {
	if node == nil {
		return
	}
	line := node.line
	if line != -1 {
		t.ScrollToLine(line, treeBoolOption(animate, true))
	}
}

// refreshLine refreshes (repaints) a given line in the tree (Python's
// Tree._refresh_line).
func (t *Tree) refreshLine(line int) {
	size := t.Size()
	region := txgeom.Region{X: 0, Y: line - t.ScrollOffset().Y, Width: size.Width, Height: 1}
	t.RefreshRegions([]txgeom.Region{region})
}

// refreshNodeLine refreshes the node at line (Python's Tree._refresh_node_line).
func (t *Tree) refreshNodeLine(line int) {
	if node := t.getNode(line); node != nil {
		t.refreshNode(node)
	}
}

// refreshNode refreshes the given node and all lines whose path includes it
// (Python's Tree._refresh_node).
func (t *Tree) refreshNode(node *TreeNode) {
	if node == nil {
		return
	}
	scrollY := t.ScrollOffset().Y
	height := t.Size().Height
	lines := t.treeLines()
	start := scrollY
	if start < 0 {
		start = 0
	}
	if start > len(lines) {
		start = len(lines)
	}
	end := scrollY + height
	if end < start {
		end = start
	}
	if end > len(lines) {
		end = len(lines)
	}
	for lineNo := start; lineNo < end; lineNo++ {
		if treeLinePathContains(lines[lineNo].path, node) {
			t.refreshLine(lineNo)
		}
	}
}

// ---------------------------------------------------------------------------
// Building the tree lines
// ---------------------------------------------------------------------------

// treeLines returns the cached tree lines, building them if necessary (Python's
// Tree._tree_lines property).
func (t *Tree) treeLines() []treeLine {
	if t.treeLinesCached == nil {
		t.build()
	}
	return t.treeLinesCached
}

// build traverses the nodes and creates the tree lines (Python's Tree._build).
func (t *Tree) build() {
	lines := make([]treeLine, 0)

	var addNode func(path []*TreeNode, node *TreeNode, last bool)
	addNode = func(path []*TreeNode, node *TreeNode, last bool) {
		childPath := make([]*TreeNode, len(path)+1)
		copy(childPath, path)
		childPath[len(path)] = node
		node.line = len(lines)
		lines = append(lines, treeLine{path: childPath, last: last})
		if node.expanded {
			for index, child := range node.children {
				addNode(childPath, child, index == len(node.children)-1)
			}
		}
	}

	root := t.Root
	if t.ShowRoot() {
		addNode(nil, root, true)
	} else {
		for _, node := range root.children {
			addNode(nil, node, true)
		}
	}
	t.treeLinesCached = lines

	guideDepth := t.GuideDepth()
	showRoot := t.ShowRoot()

	width := 0
	if len(lines) > 0 {
		for index, line := range lines {
			lineWidth := t.callGetLabelWidth(line.node()) + line.guideWidth(guideDepth, showRoot)
			if index == 0 || lineWidth > width {
				width = lineWidth
			}
		}
	} else {
		width = t.Size().Width
	}

	_ = t.SetVirtualSize(txgeom.Size{Width: width, Height: len(lines)})
	if t.CursorLine() != -1 {
		if cursorNode := t.CursorNode(); cursorNode != nil {
			_ = t.SetCursorLine(cursorNode.line)
		}
		if t.CursorLine() >= len(lines) {
			_ = t.SetCursorLine(-1)
		}
	}
}

// OnIdle checks that the tree lines are built on idle (Python's Tree._on_idle).
func (t *Tree) OnIdle(event *Idle) {
	if t.lock != nil {
		t.lock.WithLock(func() { _ = t.treeLines() })
	} else {
		_ = t.treeLines()
	}
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// RenderLines renders the tree into lines, refreshing the cached pseudo class
// state (Python's Tree.render_lines).
func (t *Tree) RenderLines(crop txgeom.Region) []*txrender.Strip {
	t.pseudoClassState = t.GetPseudoClassState()
	return t.ScrollView.RenderLines(crop)
}

// RenderLine renders a single line of the tree (Python's Tree.render_line).
func (t *Tree) RenderLine(y int) *txrender.Strip {
	width := t.Size().Width
	scrollOffset := t.ScrollOffset()
	style := t.RichStyle()
	return t.renderLine(y+scrollOffset.Y, scrollOffset.X, scrollOffset.X+width, style)
}

// treeGuideChars formats the guide strings for a style: returns (space,
// vertical, terminator, cross) expanded to the current guide depth.
func (t *Tree) treeGuideChars(style rich.Style, hidden bool) [4]string {
	lines := [4]string{"  ", "  ", "  ", "  "}
	if t.ShowGuides() && !hidden {
		lines = treeGuideLines("default")
		if style.Bold != nil && *style.Bold {
			lines = treeGuideLines("bold")
		} else if style.Underline2 != nil && *style.Underline2 {
			lines = treeGuideLines("double")
		}
	}
	guideDepth := t.GuideDepth() - 2
	if guideDepth < 0 {
		guideDepth = 0
	}
	var result [4]string
	for index, characters := range lines {
		runes := []rune(characters)
		if len(runes) == 0 {
			result[index] = " "
			continue
		}
		first := string(runes[0])
		repeated := ""
		if len(runes) > 1 {
			repeated = strings.Repeat(string(runes[1]), guideDepth)
		}
		result[index] = first + repeated + " "
	}
	return result
}

// treePathUpdates encodes the update counters of the nodes in a path for the
// line cache key.
func treePathUpdates(path []*TreeNode) string {
	var builder strings.Builder
	for index, node := range path {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(node.updates))
	}
	return builder.String()
}

// renderLine renders a single tree line within the cell range x1..x2, using a
// cache keyed by line, hover state, width, update counters and pseudo class
// state (Python's Tree._render_line).
func (t *Tree) renderLine(y, x1, x2 int, baseStyle rich.Style) *txrender.Strip {
	treeLines := t.treeLines()
	width := t.Size().Width

	if y >= len(treeLines) {
		return txrender.StripBlank(width, baseStyle)
	}

	line := treeLines[y]

	isHover := false
	if t.HoverLine() >= 0 {
		for _, node := range line.path {
			if node.hover {
				isHover = true
				break
			}
		}
	}

	cacheKey := treeLineCacheKey{
		y:           y,
		isHover:     isHover,
		width:       width,
		updates:     t.updates,
		pseudo:      t.pseudoClassState,
		pathUpdates: treePathUpdates(line.path),
	}
	strip, cached := t.lineCache.Get(cacheKey)
	if !cached {
		baseHidden := true
		if styles, err := t.GetComponentStyles(TreeGuidesComponent); err == nil && styles != nil {
			baseHidden = styles.Color().A == 0
		}
		hoverHidden := true
		if styles, err := t.GetComponentStyles(TreeGuidesHoverComponent); err == nil && styles != nil {
			hoverHidden = styles.Color().A == 0
		}
		selectedHidden := true
		if styles, err := t.GetComponentStyles(TreeGuidesSelectedComponent); err == nil && styles != nil {
			selectedHidden = styles.Color().A == 0
		}

		baseGuideStyle := t.GetComponentRichStylePartial(TreeGuidesComponent)
		hoverPartial := t.GetComponentRichStylePartial(TreeGuidesHoverComponent)
		guideHoverStyle := baseGuideStyle.Add(&hoverPartial)
		selectedPartial := t.GetComponentRichStylePartial(TreeGuidesSelectedComponent)
		guideSelectedStyle := baseGuideStyle.Add(&selectedPartial)

		hover := line.path[0].hover
		selected := line.path[0].selected && t.HasFocus()

		var lineStyle rich.Style
		if isHover {
			lineStyle = t.GetComponentRichStyle(TreeHighlightLineComponent)
		} else {
			lineStyle = baseStyle
		}
		lineMetaStyle := rich.StyleFromMeta(map[string]any{"line": y})
		lineStyle = lineStyle.Add(&lineMetaStyle)

		guides := rich.NewText("", rich.WithTextStyle(lineStyle))

		guideStyle := baseGuideStyle
		hidden := true
		for _, node := range line.path[1:] {
			hidden = baseHidden
			if hover {
				guideStyle = guideHoverStyle
				hidden = hoverHidden
			}
			if selected {
				guideStyle = guideSelectedStyle
				hidden = selectedHidden
			}

			guideCharacters := t.treeGuideChars(guideStyle, hidden)
			space, vertical := guideCharacters[0], guideCharacters[1]
			guide := space
			if !node.IsLast() {
				guide = vertical
			}
			if node != line.path[len(line.path)-1] {
				guides.Append(guide, guideStyle)
			}
			hover = hover || node.hover
			selected = (selected || node.selected) && t.HasFocus()
		}

		if len(line.path) > 1 {
			guideCharacters := t.treeGuideChars(guideStyle, hidden)
			terminator, cross := guideCharacters[2], guideCharacters[3]
			if line.last {
				guides.Append(terminator, guideStyle)
			} else {
				guides.Append(cross, guideStyle)
			}
		}

		labelStyle := t.GetComponentRichStylePartial(TreeLabelComponent)
		if t.HoverLine() == y {
			highlightPartial := t.GetComponentRichStylePartial(TreeHighlightComponent)
			labelStyle = labelStyle.Add(&highlightPartial)
		}
		if t.CursorLine() == y {
			cursorStyle := t.GetComponentRichStyle(TreeCursorComponent)
			labelStyle = labelStyle.Add(&cursorStyle)
		}

		nodeLabel := t.callRenderLabel(line.node(), lineStyle, labelStyle).Copy()
		nodeMetaStyle := rich.StyleFromMeta(map[string]any{"node": int(line.node().id)})
		nodeLabel.Stylize(nodeMetaStyle)
		guides.Append(nodeLabel)

		segments := guides.RenderSegments(t.Console())
		padWidth := t.VirtualSize().Width
		if width > padWidth {
			padWidth = width
		}
		segments = txrender.LinePad(segments, 0, padWidth-guides.CellLen(), lineStyle)
		strip = txrender.NewStrip(segments)
		t.lineCache.Set(cacheKey, strip)
	}

	return strip.Crop(x1, x2)
}

// ---------------------------------------------------------------------------
// Event handlers
// ---------------------------------------------------------------------------

// treeMetaInt extracts an integer value from event style meta.
func treeMetaInt(meta map[string]any, key string) (int, bool) {
	if meta == nil {
		return 0, false
	}
	value, ok := meta[key]
	if !ok || value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case int:
		return typed, true
	case NodeID:
		return int(typed), true
	case int8:
		return int(typed), true
	case int16:
		return int(typed), true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case uint:
		return int(typed), true
	case uint8:
		return int(typed), true
	case uint16:
		return int(typed), true
	case uint32:
		return int(typed), true
	case uint64:
		return int(typed), true
	case float32:
		return int(typed), true
	case float64:
		return int(typed), true
	}
	return 0, false
}

// treeMetaBool extracts a boolean-ish value from event style meta.
func treeMetaBool(meta map[string]any, key string) bool {
	if meta == nil {
		return false
	}
	value, ok := meta[key]
	if !ok || value == nil {
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case int:
		return typed != 0
	case float64:
		return typed != 0
	}
	return true
}

// OnMouseMove updates the hover line from the mouse position (Python's
// Tree._on_mouse_move).
func (t *Tree) OnMouseMove(event *MouseMove) {
	if event == nil {
		_ = t.SetHoverLine(-1)
		return
	}
	if line, ok := treeMetaInt(event.Style.Meta, "line"); ok {
		_ = t.SetHoverLine(line)
	} else {
		_ = t.SetHoverLine(-1)
	}
}

// OnLeave clears the hover line when the mouse leaves the tree (Python's
// Tree._on_leave).
func (t *Tree) OnLeave(event *Leave) {
	_ = t.SetHoverLine(-1)
}

// OnClick reacts to a mouse click on a tree line (Python's Tree._on_click).
func (t *Tree) OnClick(event *Click) {
	if event == nil {
		return
	}
	toggle := func() {
		meta := event.Style.Meta
		cursorLine, ok := treeMetaInt(meta, "line")
		if !ok {
			return
		}
		if treeMetaBool(meta, "toggle") {
			node := t.GetNodeAtLine(cursorLine)
			if node != nil {
				t.toggleNode(node)
			}
		} else {
			_ = t.SetCursorLine(cursorLine)
			_ = t.RunAction("select_cursor")
		}
	}
	if t.lock != nil {
		t.lock.WithLock(toggle)
	} else {
		toggle()
	}
}

// OnResize grows the line cache and invalidates caches when the tree is resized
// (Python's Tree._on_resize).
func (t *Tree) OnResize(event *Resize) {
	if event != nil && t.lineCache != nil {
		t.lineCache.Grow(event.Size.Height)
	}
	t.invalidate()
}

// NotifyStyleUpdate invalidates caches and refreshes the tree when styles are
// updated (Python's Tree.notify_style_update).
func (t *Tree) NotifyStyleUpdate() {
	t.Widget.NotifyStyleUpdate()
	t.invalidate()
}

// toggleNode toggles a node's expanded state if it allows expansion (Python's
// Tree._toggle_node).
func (t *Tree) toggleNode(node *TreeNode) {
	if node == nil || !node.allowExpand {
		return
	}
	if node.expanded {
		node.Collapse()
	} else {
		node.Expand()
	}
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

// ActionCursorUp moves the cursor up one node (Python's action_cursor_up).
func (t *Tree) ActionCursorUp() {
	if t.CursorLine() == -1 {
		_ = t.SetCursorLine(t.LastLine())
	} else {
		_ = t.SetCursorLine(t.CursorLine() - 1)
	}
	t.ScrollToLine(t.CursorLine(), false)
}

// ActionCursorDown moves the cursor down one node (Python's action_cursor_down).
func (t *Tree) ActionCursorDown() {
	if t.CursorLine() == -1 {
		_ = t.SetCursorLine(0)
	} else {
		_ = t.SetCursorLine(t.CursorLine() + 1)
	}
	t.ScrollToLine(t.CursorLine(), false)
}

// ActionPageDown moves the cursor down a page's-worth of nodes (Python's
// action_page_down).
func (t *Tree) ActionPageDown() {
	if t.CursorLine() == -1 {
		_ = t.SetCursorLine(0)
	}
	_ = t.SetCursorLine(t.CursorLine() + t.ScrollableContentRegion().Height - 1)
	t.ScrollToLine(t.CursorLine())
}

// ActionPageUp moves the cursor up a page's-worth of nodes (Python's
// action_page_up).
func (t *Tree) ActionPageUp() {
	if t.CursorLine() == -1 {
		_ = t.SetCursorLine(t.LastLine())
	}
	_ = t.SetCursorLine(t.CursorLine() - t.ScrollableContentRegion().Height + 1)
	t.ScrollToLine(t.CursorLine())
}

// ActionScrollHome moves the cursor to the top of the tree (Python's
// action_scroll_home).
func (t *Tree) ActionScrollHome() {
	_ = t.SetCursorLine(0)
	t.ScrollToLine(t.CursorLine())
}

// ActionScrollEnd moves the cursor to the bottom of the tree (Python's
// action_scroll_end).
func (t *Tree) ActionScrollEnd() {
	_ = t.SetCursorLine(t.LastLine())
	t.ScrollToLine(t.CursorLine())
}

// ActionToggleNode toggles the expanded state of the target node (Python's
// action_toggle_node).
func (t *Tree) ActionToggleNode() {
	if line, ok := t.treeLineAt(t.CursorLine()); ok {
		t.toggleNode(line.node())
	}
}

// ActionSelectCursor causes a NodeSelected event for the target node (Python's
// action_select_cursor).
func (t *Tree) ActionSelectCursor() {
	if t.CursorLine() < 0 {
		return
	}
	if line, ok := t.treeLineAt(t.CursorLine()); ok {
		node := line.node()
		t.PostMessage(NewTreeNodeSelected(node))
	}
}

// ActionCursorParent moves the cursor to the parent node (Python's
// action_cursor_parent).
func (t *Tree) ActionCursorParent() {
	cursorNode := t.CursorNode()
	if cursorNode != nil && cursorNode.parent != nil {
		t.MoveCursor(cursorNode.parent, true)
	}
}

// ActionCursorParentNextSibling moves the cursor to the parent's next sibling
// (Python's action_cursor_parent_next_sibling).
func (t *Tree) ActionCursorParentNextSibling() {
	cursorNode := t.CursorNode()
	if cursorNode != nil && cursorNode.parent != nil {
		t.MoveCursor(cursorNode.parent.NextSibling(), true)
	}
}

// ActionCursorPreviousSibling moves the cursor to the previous sibling, or to
// the parent if there are no more siblings (Python's
// action_cursor_previous_sibling).
func (t *Tree) ActionCursorPreviousSibling() {
	cursorNode := t.CursorNode()
	if cursorNode == nil {
		return
	}
	if previousSibling := cursorNode.PreviousSibling(); previousSibling == nil {
		t.MoveCursor(cursorNode.parent, true)
	} else {
		t.MoveCursor(previousSibling, true)
	}
}

// ActionCursorNextSibling moves the cursor to the next sibling, or to the
// parent's sibling if there are no more siblings (Python's
// action_cursor_next_sibling).
func (t *Tree) ActionCursorNextSibling() {
	cursorNode := t.CursorNode()
	if cursorNode == nil {
		return
	}
	if nextSibling := cursorNode.NextSibling(); nextSibling == nil {
		if cursorNode.parent != nil {
			t.MoveCursor(cursorNode.parent.NextSibling(), true)
		}
	} else {
		t.MoveCursor(nextSibling, true)
	}
}

// ActionToggleExpandAll expands or collapses all siblings of the cursor node
// (Python's action_toggle_expand_all): if all siblings are collapsed they are
// expanded, otherwise they are all collapsed.
func (t *Tree) ActionToggleExpandAll() {
	cursorNode := t.CursorNode()
	if cursorNode == nil || cursorNode.parent == nil {
		return
	}
	siblings := cursorNode.Siblings()
	allCollapsed := true
	for _, child := range siblings {
		if !child.IsCollapsed() {
			allCollapsed = false
			break
		}
	}
	for _, child := range siblings {
		if !child.AllowExpand() {
			continue
		}
		if allCollapsed {
			child.Expand()
		} else {
			child.Collapse()
		}
	}
	t.CallAfterRefresh(func() { t.MoveCursor(cursorNode, false) })
}

// ---------------------------------------------------------------------------
// JSON helpers
// ---------------------------------------------------------------------------

// treeJSONObject is an ordered JSON object used by Tree.AddJSON when decoding
// raw JSON documents (Go maps do not preserve insertion order).
type treeJSONObject struct {
	keys   []string
	values []any
}

// treeJSONNumber converts a json.Number to the Go value Python's json would
// produce for the literal (int or float).
func treeJSONNumber(number json.Number) any {
	text := number.String()
	if strings.ContainsAny(text, ".eE") {
		if value, err := strconv.ParseFloat(text, 64); err == nil {
			return value
		}
	}
	if value, err := strconv.Atoi(text); err == nil {
		return value
	}
	if value, err := strconv.ParseFloat(text, 64); err == nil {
		return value
	}
	return text
}

// decodeTreeJSONValue decodes one JSON value from decoder, preserving object
// key order.
func decodeTreeJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		if number, ok := token.(json.Number); ok {
			return treeJSONNumber(number), nil
		}
		return token, nil
	}
	switch delimiter {
	case '{':
		object := &treeJSONObject{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, _ := keyToken.(string)
			value, err := decodeTreeJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			object.keys = append(object.keys, key)
			object.values = append(object.values, value)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return object, nil
	case '[':
		items := make([]any, 0)
		for decoder.More() {
			value, err := decodeTreeJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return items, nil
	}
	return token, nil
}

// decodeTreeJSON decodes a JSON document preserving object key order.
func decodeTreeJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decodeTreeJSONValue(decoder)
}

// treeJSONMapping returns the keys and values of a dict-like value.
func treeJSONMapping(value any) ([]string, []any, bool) {
	switch typed := value.(type) {
	case *treeJSONObject:
		if typed == nil {
			return nil, nil, false
		}
		return typed.keys, typed.values, true
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		values := make([]any, len(keys))
		for index, key := range keys {
			values[index] = typed[key]
		}
		return keys, values, true
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() || rv.Kind() != reflect.Map {
		return nil, nil, false
	}
	byKey := make(map[string]any, rv.Len())
	keys := make([]string, 0, rv.Len())
	iterator := rv.MapRange()
	for iterator.Next() {
		key := fmt.Sprint(iterator.Key().Interface())
		keys = append(keys, key)
		byKey[key] = iterator.Value().Interface()
	}
	sort.Strings(keys)
	values := make([]any, len(keys))
	for index, key := range keys {
		values[index] = byKey[key]
	}
	return keys, values, true
}

// treeJSONSequence returns the items of a list-like value.
func treeJSONSequence(value any) ([]any, bool) {
	if items, ok := value.([]any); ok {
		return items, true
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return nil, false
	}
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	if rv.Type().Elem().Kind() == reflect.Uint8 {
		return nil, false
	}
	items := make([]any, rv.Len())
	for index := 0; index < rv.Len(); index++ {
		items[index] = rv.Index(index).Interface()
	}
	return items, true
}

// treeJSONRepr formats a JSON-decoded value like Python's repr, which is used
// for leaf labels by AddJSON.
func treeJSONRepr(value any) string {
	switch typed := value.(type) {
	case nil:
		return "None"
	case bool:
		if typed {
			return "True"
		}
		return "False"
	case string:
		return txpycompat.StrRepr(typed)
	case int:
		return strconv.Itoa(typed)
	case int8:
		return strconv.FormatInt(int64(typed), 10)
	case int16:
		return strconv.FormatInt(int64(typed), 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case uint:
		return strconv.FormatUint(uint64(typed), 10)
	case uint8:
		return strconv.FormatUint(uint64(typed), 10)
	case uint16:
		return strconv.FormatUint(uint64(typed), 10)
	case uint32:
		return strconv.FormatUint(uint64(typed), 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case float32:
		return txcssscalar.ScalarFormatFloat(float64(typed))
	case float64:
		return txcssscalar.ScalarFormatFloat(typed)
	case json.Number:
		return typed.String()
	}
	if keys, values, ok := treeJSONMapping(value); ok {
		parts := make([]string, len(keys))
		for index, key := range keys {
			parts[index] = txpycompat.StrRepr(key) + ": " + treeJSONRepr(values[index])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	if items, ok := treeJSONSequence(value); ok {
		parts := make([]string, len(items))
		for index, item := range items {
			parts[index] = treeJSONRepr(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return fmt.Sprint(value)
}

// AddJSON adds JSON data to a node (Python's Tree.add_json).
//
// jsonData may be a decoded JSON value (map[string]any, []any, string, bool,
// number or nil) or raw JSON bytes ([]byte or json.RawMessage), in which case
// object key order is preserved. When node is omitted the tree root is used.
func (t *Tree) AddJSON(jsonData any, node ...*TreeNode) {
	target := t.Root
	if len(node) > 0 && node[0] != nil {
		target = node[0]
	}

	switch raw := jsonData.(type) {
	case json.RawMessage:
		decoded, err := decodeTreeJSON(raw)
		if err != nil {
			panic(err)
		}
		jsonData = decoded
	case []byte:
		decoded, err := decodeTreeJSON(raw)
		if err != nil {
			panic(err)
		}
		jsonData = decoded
	}

	highlighter := rich.NewReprHighlighter()

	var addNode func(name string, target *TreeNode, data any)
	addNode = func(name string, target *TreeNode, data any) {
		if keys, values, ok := treeJSONMapping(data); ok {
			target.SetLabel(rich.NewText("{} " + name))
			for index, key := range keys {
				newNode := target.Add("", nil)
				addNode(key, newNode, values[index])
			}
			return
		}
		if items, ok := treeJSONSequence(data); ok {
			target.SetLabel(rich.NewText("[] " + name))
			for index, value := range items {
				newNode := target.Add("", nil)
				addNode(strconv.Itoa(index), newNode, value)
			}
			return
		}
		target.SetAllowExpand(false)
		repr := treeJSONRepr(data)
		if name != "" {
			markup, err := rich.TextFromMarkup("[b]" + name + "[/b]=")
			if err != nil {
				panic(err)
			}
			highlighted, err := rich.ApplyHighlighter(highlighter, repr)
			if err != nil {
				panic(err)
			}
			target.SetLabel(rich.TextAssemble([]any{markup, highlighted}))
		} else {
			target.SetLabel(rich.NewText(repr))
		}
	}

	addNode("", target, jsonData)
}

// AddJson is an alias of AddJSON (the Python name add_json converted to
// PascalCase).
func (t *Tree) AddJson(jsonData any, node ...*TreeNode) {
	t.AddJSON(jsonData, node...)
}

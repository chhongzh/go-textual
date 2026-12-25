package textual

// widgets_tree_test.go tests the Tree widget port (widgets_tree.go).
//
// The tests cover:
//   - class configuration (CSS, bindings, component classes, message metadata)
//   - TreeNode construction, labels, ordering options, removal
//   - expansion / collapse / toggling and the messages they post
//   - cursor, hover, selection, reactive validation and watchers
//   - Clear / Reset / AddJSON
//   - label processing and subclass override dispatch
//   - rendering snapshots, line cache behavior, mouse and keyboard interaction
//   - app-level integration through Pilot and comparisons against the Python
//     textual oracle under ref/textual/src

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Test helpers (prefixed "wt" to avoid collisions with other test files)
// ---------------------------------------------------------------------------

// wtDrainQueue removes and returns all messages queued on tree's own pump.
func wtDrainQueue(tree *Tree) []MessageItem {
	var items []MessageItem
	for {
		item, ok := tree.queue.tryGet()
		if !ok {
			break
		}
		if item.closeSentinel {
			break
		}
		if item.message != nil {
			items = append(items, item.message)
		}
	}
	return items
}

// wtRecover runs fn and returns the recovered panic value (nil when fn did
// not panic).
func wtRecover(fn func()) (recovered any) {
	defer func() { recovered = recover() }()
	fn()
	return nil
}

// treePump runs fn on the screen's message pump goroutine. Mutating widgets from
// the RunTest callback would otherwise race with layout and render passes.
func treePump(t *testing.T, pilot *Pilot, fn func()) {
	t.Helper()
	var panicValue any
	err := pilot.runOnScreenPump(pilot.App.Screen(), func() {
		defer func() { panicValue = recover() }()
		fn()
	})
	if panicValue != nil {
		panic(panicValue)
	}
	if err != nil {
		t.Fatalf("run on screen pump: %v", err)
	}
}

// treePumpFrom runs fn on the screen's message pump goroutine while treating
// tree's pump as the active pump, so messages posted during fn carry the same
// sender (and bubble the same way) as messages posted from the main goroutine.
func treePumpFrom(t *testing.T, pilot *Pilot, tree *Tree, fn func()) {
	t.Helper()
	treePump(t, pilot, func() {
		pop := pushActiveMessagePump(&tree.MessagePump)
		defer pop()
		fn()
	})
}

// wtPause pauses the pilot, failing the test on error.
func wtPause(t *testing.T, pilot *Pilot) {
	t.Helper()
	if err := pilot.Pause(); err != nil {
		t.Fatalf("Pause: %v", err)
	}
}

// treeTestApp is a test app that composes a Tree and records the tree messages it
// receives.
type treeTestApp struct {
	App
	tree *Tree

	makeTree func() *Tree
	onMount  func(app *treeTestApp)

	mu       sync.Mutex
	recorded []string
}

func newTreeTestApp(makeTree func() *Tree, onMount func(app *treeTestApp)) *treeTestApp {
	app := &treeTestApp{makeTree: makeTree, onMount: onMount}
	app.Init(app)
	return app
}

func (a *treeTestApp) Compose() []any {
	if a.makeTree == nil {
		return nil
	}
	a.tree = a.makeTree()
	return []any{a.tree}
}

func (a *treeTestApp) OnMount(event *Mount) {
	if a.onMount != nil {
		a.onMount(a)
	}
}

func (a *treeTestApp) rec(kind string, node *TreeNode) {
	if node == nil {
		return
	}
	a.mu.Lock()
	a.recorded = append(a.recorded, fmt.Sprintf("%s:%d", kind, node.ID()))
	a.mu.Unlock()
}

func (a *treeTestApp) OnTreeNodeHighlighted(event *TreeNodeHighlighted) {
	a.rec("H", event.Node)
}

func (a *treeTestApp) OnTreeNodeSelected(event *TreeNodeSelected) {
	a.rec("S", event.Node)
}

func (a *treeTestApp) OnTreeNodeExpanded(event *TreeNodeExpanded) {
	a.rec("E", event.Node)
}

func (a *treeTestApp) OnTreeNodeCollapsed(event *TreeNodeCollapsed) {
	a.rec("C", event.Node)
}

// takeRecorded returns the recorded messages and resets the record.
func (a *treeTestApp) takeRecorded() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := append([]string(nil), a.recorded...)
	a.recorded = nil
	return out
}

// wtSortedCopy returns a sorted copy of items.
func wtSortedCopy(items []string) []string {
	out := append([]string(nil), items...)
	sort.Strings(out)
	return out
}

// wtRunApp runs app with the given size, pausing once before calling fn.
func wtRunApp(t *testing.T, app *treeTestApp, width int, fn func(pilot *Pilot)) {
	t.Helper()
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		fn(pilot)
		return nil
	}, WithRunTestSize(width, 10))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// wtBuildOracleTree builds the tree used by the Python render oracle: root
// with Child 1 (Grand 1, Grand 2), Child 2 and Child 3 (Grand 3 (Great
// Grand)), all expanded.
func wtBuildOracleTree(tree *Tree) (c1, c3, g3 *TreeNode) {
	c1 = tree.Root.Add("Child 1", nil)
	c1.AddLeaf("Grand 1", nil)
	c1.AddLeaf("Grand 2", nil)
	tree.Root.AddLeaf("Child 2", nil)
	c3 = tree.Root.Add("Child 3", nil)
	g3 = c3.Add("Grand 3", nil)
	g3.AddLeaf("Great Grand", nil)
	tree.Root.Expand()
	c1.Expand()
	c3.Expand()
	g3.Expand()
	return c1, c3, g3
}

// wtOracleSegment mirrors the segment dictionaries produced by the Python
// render oracle script.
type wtOracleSegment struct {
	Text  string `json:"text"`
	Style string `json:"style"`
	Meta  string `json:"meta"`
}

// wtOracleScenario mirrors one scenario result produced by the Python render
// oracle script.
type wtOracleScenario struct {
	Lines       [][]wtOracleSegment `json:"lines"`
	CursorLine  int                 `json:"cursor_line"`
	VirtualSize [2]int              `json:"virtual_size"`
}

// wtSeg builds an expected segment.
func wtSeg(text, style, meta string) wtOracleSegment {
	return wtOracleSegment{Text: text, Style: style, Meta: meta}
}

// wtOracleMeta formats a style's meta map the same way the Python oracle does:
// sorted keys joined by commas, booleans lowercased.
func wtOracleMeta(style *richstyle.Style) string {
	if style == nil || len(style.Meta) == 0 {
		return ""
	}
	keys := make([]string, 0, len(style.Meta))
	for key := range style.Meta {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		value := style.Meta[key]
		if flag, ok := value.(bool); ok {
			parts = append(parts, fmt.Sprintf("%s=%t", key, flag))
		} else {
			parts = append(parts, fmt.Sprintf("%s=%v", key, value))
		}
	}
	return strings.Join(parts, ",")
}

// wtRenderDump renders tree exactly like the Python oracle script's dump().
func wtRenderDump(tree *Tree) wtOracleScenario {
	scenario := wtOracleScenario{CursorLine: tree.CursorLine()}
	virtualSize := tree.VirtualSize()
	scenario.VirtualSize = [2]int{virtualSize.Width, virtualSize.Height}
	strips := tree.RenderLines(tree.Region())
	scenario.Lines = make([][]wtOracleSegment, 0, len(strips))
	for _, strip := range strips {
		segments := make([]wtOracleSegment, 0, len(strip.Segments))
		for _, segment := range strip.Segments {
			styleText := ""
			if segment.Style != nil {
				styleText = segment.Style.String()
			}
			segments = append(segments, wtOracleSegment{
				Text:  segment.Text,
				Style: styleText,
				Meta:  wtOracleMeta(segment.Style),
			})
		}
		scenario.Lines = append(scenario.Lines, segments)
	}
	return scenario
}

// wtScenarioLines lists the rendered line text for every render scenario, as
// produced by Python textual 8.2.8 (size 30x10).
var wtScenarioLines = map[string][]string{
	"base": {
		"▼ Root                        ",
		"├── ▼ Child 1                 ",
		"│   ├── Grand 1               ",
		"│   └── Grand 2               ",
		"├── Child 2                   ",
		"└── ▼ Child 3                 ",
		"    └── ▼ Grand 3             ",
		"        └── Great Grand       ",
		"                              ",
		"                              ",
	},
	"root_only": {
		"▼ Root                        ",
		"├── ▼ Child 1                 ",
		"│   ├── Grand 1               ",
		"│   └── Grand 2               ",
		"├── Child 2                   ",
		"└── ▼ Child 3                 ",
		"    └── ▼ Grand 3             ",
		"        └── Great Grand       ",
		"                              ",
		"                              ",
	},
	"noroot": {
		"▼ Child 1                     ",
		"├── Grand 1                   ",
		"└── Grand 2                   ",
		"Child 2                       ",
		"▼ Child 3                     ",
		"└── ▼ Grand 3                 ",
		"    └── Great Grand           ",
		"                              ",
		"                              ",
		"                              ",
	},
	"noguides": {
		"▼ Root                        ",
		"├── ▼ Child 1                 ",
		"│   ├── Grand 1               ",
		"│   └── Grand 2               ",
		"├── Child 2                   ",
		"└── ▼ Child 3                 ",
		"    └── ▼ Grand 3             ",
		"        └── Great Grand       ",
		"                              ",
		"                              ",
	},
	"depth2": {
		"▼ Root                        ",
		"├ ▼ Child 1                   ",
		"│ ├ Grand 1                   ",
		"│ └ Grand 2                   ",
		"├ Child 2                     ",
		"└ ▼ Child 3                   ",
		"  └ ▼ Grand 3                 ",
		"    └ Great Grand             ",
		"                              ",
		"                              ",
	},
	"depth6": {
		"▼ Root                        ",
		"├──── ▼ Child 1               ",
		"│     ├──── Grand 1           ",
		"│     └──── Grand 2           ",
		"├──── Child 2                 ",
		"└──── ▼ Child 3               ",
		"      └──── ▼ Grand 3         ",
		"            └──── Great Grand ",
		"                              ",
		"                              ",
	},
	"hover": {
		"▼ Root                        ",
		"├── ▼ Child 1                 ",
		"│   ├── Grand 1               ",
		"│   └── Grand 2               ",
		"├── Child 2                   ",
		"└── ▼ Child 3                 ",
		"    └── ▼ Grand 3             ",
		"        └── Great Grand       ",
		"                              ",
		"                              ",
	},
	"selected_guides": {
		"▼ Root                        ",
		"├── ▼ Child 1                 ",
		"│   ├── Grand 1               ",
		"│   └── Grand 2               ",
		"├── Child 2                   ",
		"└── ▼ Child 3                 ",
		"    └── ▼ Grand 3             ",
		"        └── Great Grand       ",
		"                              ",
		"                              ",
	},
	"blur": {
		"▼ Root                        ",
		"├── ▼ Child 1                 ",
		"│   ├── Grand 1               ",
		"│   └── Grand 2               ",
		"├── Child 2                   ",
		"└── ▼ Child 3                 ",
		"    └── ▼ Grand 3             ",
		"        └── Great Grand       ",
		"                              ",
		"                              ",
	},
	"noroot_depth2": {
		"▼ Child 1                     ",
		"├ Grand 1                     ",
		"└ Grand 2                     ",
		"Child 2                       ",
		"▼ Child 3                     ",
		"└ ▼ Grand 3                   ",
		"  └ Great Grand               ",
		"                              ",
		"                              ",
		"                              ",
	},
}

// wtScenarioExpect records the cursor line and virtual size for each render
// scenario (Python textual 8.2.8, size 30x10).
type wtScenarioExpect struct {
	cursorLine  int
	virtualSize [2]int
}

var wtScenarioExpects = map[string]wtScenarioExpect{
	"base":            {3, [2]int{23, 8}},
	"root_only":       {0, [2]int{23, 8}},
	"noroot":          {0, [2]int{19, 7}},
	"noguides":        {3, [2]int{23, 8}},
	"depth2":          {3, [2]int{17, 8}},
	"depth6":          {6, [2]int{29, 8}},
	"hover":           {3, [2]int{23, 8}},
	"selected_guides": {6, [2]int{23, 8}},
	"blur":            {6, [2]int{23, 8}},
	"noroot_depth2":   {0, [2]int{15, 7}},
}

// wtRenderApp composes a Tree used by the render scenario tests.
type wtRenderApp struct {
	App
	tree       *Tree
	c1, c3, g3 *TreeNode
	scenario   string
}

func (a *wtRenderApp) Compose() []any {
	a.tree = NewTree("Root", nil, WithTreeID("tree"))
	return []any{a.tree}
}

// wtRunRenderScenario runs one render scenario against Go's Tree and returns
// its dump.
func wtRunRenderScenario(t *testing.T, name string) wtOracleScenario {
	t.Helper()
	app := &wtRenderApp{scenario: name}
	app.Init(app)
	var dump wtOracleScenario
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		tree := app.tree
		treePumpFrom(t, pilot, tree, func() {
			app.c1, app.c3, app.g3 = wtBuildOracleTree(tree)
		})
		if err := pilot.Pause(); err != nil {
			return err
		}
		action := func(fn func()) {
			treePumpFrom(t, pilot, tree, fn)
			if err := pilot.Pause(); err != nil {
				t.Fatalf("Pause: %v", err)
			}
		}
		switch name {
		case "root_only":
			// no further actions
		case "base":
			action(func() { tree.MoveCursor(app.c1.Children()[1]) })
		case "noroot":
			action(func() { tree.MoveCursor(app.c1.Children()[1]) })
			action(func() { _ = tree.SetShowRoot(false) })
		case "noguides":
			action(func() { tree.MoveCursor(app.c1.Children()[1]) })
			action(func() { _ = tree.SetShowGuides(false) })
		case "depth2":
			action(func() { tree.MoveCursor(app.c1.Children()[1]) })
			action(func() { _ = tree.SetGuideDepth(2) })
		case "depth6":
			action(func() { tree.MoveCursor(app.g3) })
			action(func() { _ = tree.SetGuideDepth(6) })
		case "hover":
			action(func() { tree.MoveCursor(app.c1.Children()[1]) })
			action(func() { _ = tree.SetHoverLine(2) })
		case "selected_guides":
			action(func() { tree.MoveCursor(app.g3) })
			action(func() { _ = tree.SetHoverLine(2) })
		case "blur":
			action(func() { tree.MoveCursor(app.g3) })
			action(func() { tree.Blur() })
		case "noroot_depth2":
			action(func() { tree.MoveCursor(app.g3) })
			action(func() { _ = tree.SetShowRoot(false) })
			action(func() { _ = tree.SetGuideDepth(2) })
		default:
			t.Fatalf("unknown render scenario %q", name)
		}
		treePump(t, pilot, func() {
			dump = wtRenderDump(tree)
		})
		return nil
	}, WithRunTestSize(30, 10))
	if err != nil {
		t.Fatalf("RunTest(%s): %v", name, err)
	}
	return dump
}

// ---------------------------------------------------------------------------
// Class configuration and messages
// ---------------------------------------------------------------------------

func TestTreeClassConfiguration(t *testing.T) {
	tree := NewTree("Root", nil)

	if got := tree.DOMCSSTypeName(); got != "Tree" {
		t.Errorf("DOMCSSTypeName() = %q, want %q", got, "Tree")
	}
	if got := tree.DOMDefaultCSS(); got != TreeDefaultCSS {
		t.Errorf("DOMDefaultCSS() does not match TreeDefaultCSS")
	}
	for _, snippet := range []string{
		"Tree {",
		"background: $surface;",
		"color: $foreground;",
		"& > .tree--label {}",
		"& > .tree--guides {",
		"& > .tree--guides-hover {",
		"& > .tree--guides-selected {",
		"& > .tree--cursor {",
		"& > .tree--highlight {}",
		"& > .tree--highlight-line {",
		"&:focus {",
		"&:light {",
		"Tree:ansi {",
		"&:nocolor > .tree--cursor{",
	} {
		if !strings.Contains(TreeDefaultCSS, snippet) {
			t.Errorf("TreeDefaultCSS missing %q", snippet)
		}
	}
	if !tree.DOMCanFocus() {
		t.Error("DOMCanFocus() = false, want true")
	}
	if tree.DOMAllowSelect() {
		t.Error("DOMAllowSelect() = true, want false")
	}
	if TreeIconNode != "▶ " || tree.IconNode != "▶ " {
		t.Errorf("IconNode = %q, want %q", tree.IconNode, "▶ ")
	}
	if TreeIconNodeExpanded != "▼ " || tree.IconNodeExpanded != "▼ " {
		t.Errorf("IconNodeExpanded = %q, want %q", tree.IconNodeExpanded, "▼ ")
	}

	// Component classes.
	wantComponents := []string{
		"tree--cursor",
		"tree--guides",
		"tree--guides-hover",
		"tree--guides-selected",
		"tree--highlight",
		"tree--highlight-line",
		"tree--label",
	}
	if got := tree.DOMComponentClasses(); !slices.Equal(got, wantComponents) {
		t.Errorf("DOMComponentClasses() = %v, want %v", got, wantComponents)
	}
	if TreeCursorComponent != "tree--cursor" || TreeGuidesComponent != "tree--guides" ||
		TreeGuidesHoverComponent != "tree--guides-hover" ||
		TreeGuidesSelectedComponent != "tree--guides-selected" ||
		TreeHighlightComponent != "tree--highlight" ||
		TreeHighlightLineComponent != "tree--highlight-line" ||
		TreeLabelComponent != "tree--label" {
		t.Error("component class constants do not match expected names")
	}

	// Bindings in Python's BINDINGS order.
	type bindingWant struct {
		key, action, description string
		show                     bool
	}
	wantBindings := []bindingWant{
		{"shift+left", "cursor_parent", "Cursor to parent", false},
		{"shift+right", "cursor_parent_next_sibling", "Cursor to next ancestor", false},
		{"shift+up", "cursor_previous_sibling", "Cursor to previous sibling", false},
		{"shift+down", "cursor_next_sibling", "Cursor to next sibling", false},
		{"enter", "select_cursor", "Select", false},
		{"space", "toggle_node", "Toggle", false},
		{"shift+space", "toggle_expand_all", "Expand or collapse all", false},
		{"up", "cursor_up", "Cursor Up", false},
		{"down", "cursor_down", "Cursor Down", false},
	}
	gotBindings := tree.DOMBindings()
	if len(gotBindings) != len(wantBindings) {
		t.Fatalf("DOMBindings() returned %d bindings, want %d", len(gotBindings), len(wantBindings))
	}
	for index, want := range wantBindings {
		binding, ok := gotBindings[index].(txbinding.Binding)
		if !ok {
			t.Fatalf("DOMBindings()[%d] is %T, want Binding", index, gotBindings[index])
		}
		if binding.Key != want.key || binding.Action != want.action ||
			binding.Description != want.description || binding.Show != want.show {
			t.Errorf("DOMBindings()[%d] = %+v, want %+v", index, binding, want)
		}
	}

	// Widget class registry.
	config, ok := LookupWidgetClass(&Tree{})
	if !ok {
		t.Fatal("LookupWidgetClass(&Tree{}) returned ok=false")
	}
	if config.DefaultCSS == nil || *config.DefaultCSS != TreeDefaultCSS {
		t.Error("registered DefaultCSS does not match TreeDefaultCSS")
	}
	if config.CanFocus == nil || !*config.CanFocus {
		t.Error("registered CanFocus is not true")
	}
	if config.AllowSelect == nil || *config.AllowSelect {
		t.Error("registered AllowSelect is not false")
	}
	if !slices.Equal(config.ComponentClasses, wantComponents) {
		t.Errorf("registered ComponentClasses = %v", config.ComponentClasses)
	}
	if len(config.Bindings) != len(wantBindings) {
		t.Errorf("registered Bindings count = %d, want %d", len(config.Bindings), len(wantBindings))
	}

	// Merged bindings include the Tree bindings plus ScrollView's inherited
	// scrolling bindings.
	merged := tree.MergedBindings()
	if merged == nil {
		t.Fatal("MergedBindings() = nil")
	}
	for _, want := range wantBindings {
		bindings := merged.KeyToBindings[want.key]
		if len(bindings) == 0 {
			t.Errorf("merged bindings missing key %q", want.key)
			continue
		}
		if bindings[0].Action != want.action {
			t.Errorf("merged binding %q action = %q, want %q", want.key, bindings[0].Action, want.action)
		}
	}
	for key, action := range map[string]string{
		"pageup":   "page_up",
		"pagedown": "page_down",
		"home":     "scroll_home",
		"end":      "scroll_end",
	} {
		bindings := merged.KeyToBindings[key]
		if len(bindings) == 0 || bindings[0].Action != action {
			t.Errorf("merged inherited binding %q = %+v, want action %q", key, bindings, action)
		}
	}
}

func TestTreeMessageTypes(t *testing.T) {
	tree := NewTree("Root", nil)
	node := tree.Root.Add("Child", nil)

	tests := []struct {
		name        string
		message     MessageItem
		handlerName string
		control     any
		node        *TreeNode
	}{
		{"collapsed", NewTreeNodeCollapsed(node), "on_tree_node_collapsed", tree, node},
		{"expanded", NewTreeNodeExpanded(node), "on_tree_node_expanded", tree, node},
		{"highlighted", NewTreeNodeHighlighted(node), "on_tree_node_highlighted", tree, node},
		{"selected", NewTreeNodeSelected(node), "on_tree_node_selected", tree, node},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.message.HandlerName(); got != test.handlerName {
				t.Errorf("HandlerName() = %q, want %q", got, test.handlerName)
			}
			if !test.message.Bubble() {
				t.Error("Bubble() = false, want true")
			}
			if test.message.IsEvent() {
				t.Error("IsEvent() = true, want false")
			}
			if test.message.IsInputEvent() {
				t.Error("IsInputEvent() = true, want false")
			}
			if got := test.message.Control(); got != test.control {
				t.Errorf("Control() = %v, want tree", got)
			}
			if test.message.Sender() != nil {
				t.Errorf("Sender() = %v, want nil", test.message.Sender())
			}
			sender := &MessagePump{}
			test.message.SetSender(sender)
			if test.message.Sender() != sender {
				t.Error("Sender() did not return the sender passed to SetSender")
			}
			meta := MessageMetaFor(test.message)
			if meta.HandlerName != test.handlerName || !meta.Bubble {
				t.Errorf("MessageMetaFor() = %+v, want handler %q bubble true", meta, test.handlerName)
			}
			// Node accessors on the concrete messages.
			switch typed := test.message.(type) {
			case *TreeNodeCollapsed:
				if typed.Node != test.node {
					t.Error("TreeNodeCollapsed.Node mismatch")
				}
			case *TreeNodeExpanded:
				if typed.Node != test.node {
					t.Error("TreeNodeExpanded.Node mismatch")
				}
			case *TreeNodeHighlighted:
				if typed.Node != test.node {
					t.Error("TreeNodeHighlighted.Node mismatch")
				}
			case *TreeNodeSelected:
				if typed.Node != test.node {
					t.Error("TreeNodeSelected.Node mismatch")
				}
			}
		})
	}

	// Nil messages and nil nodes.
	if got := (*TreeNodeCollapsed)(nil).Control(); got != nil {
		t.Errorf("nil TreeNodeCollapsed.Control() = %v, want nil", got)
	}
	if got := (*TreeNodeExpanded)(nil).Control(); got != nil {
		t.Errorf("nil TreeNodeExpanded.Control() = %v, want nil", got)
	}
	if got := (*TreeNodeHighlighted)(nil).Control(); got != nil {
		t.Errorf("nil TreeNodeHighlighted.Control() = %v, want nil", got)
	}
	if got := (*TreeNodeSelected)(nil).Control(); got != nil {
		t.Errorf("nil TreeNodeSelected.Control() = %v, want nil", got)
	}
	if got := NewTreeNodeSelected(nil).Control(); got != nil {
		t.Errorf("TreeNodeSelected(nil).Control() = %v, want nil", got)
	}
	if got := NewTreeNodeExpanded(nil).Control(); got != nil {
		t.Errorf("TreeNodeExpanded(nil).Control() = %v, want nil", got)
	}
	if got := NewTreeNodeCollapsed(nil).Control(); got != nil {
		t.Errorf("TreeNodeCollapsed(nil).Control() = %v, want nil", got)
	}
	if got := NewTreeNodeHighlighted(nil).Control(); got != nil {
		t.Errorf("TreeNodeHighlighted(nil).Control() = %v, want nil", got)
	}
}

// ---------------------------------------------------------------------------
// TreeNode basics, labels and ordering
// ---------------------------------------------------------------------------

func TestTreeRootAndNodeBasics(t *testing.T) {
	tree := NewTree("Root", "root-data")
	root := tree.Root
	if root == nil {
		t.Fatal("Root is nil")
	}
	if root.ID() != 0 {
		t.Errorf("root.ID() = %d, want 0", root.ID())
	}
	if got := root.Label().Plain(); got != "Root" {
		t.Errorf("root.Label().Plain() = %q, want %q", got, "Root")
	}
	if root.Data != "root-data" {
		t.Errorf("root.Data = %v, want root-data", root.Data)
	}
	if root.IsExpanded() {
		t.Error("new root should be collapsed")
	}
	if !root.IsCollapsed() {
		t.Error("new root IsCollapsed() = false")
	}
	if !root.AllowExpand() {
		t.Error("new root AllowExpand() = false, want true")
	}
	if root.Line() != -1 {
		t.Errorf("root.Line() = %d, want -1 before build", root.Line())
	}
	if root.Parent() != nil {
		t.Errorf("root.Parent() = %v, want nil", root.Parent())
	}
	if !root.IsRoot() {
		t.Error("root.IsRoot() = false")
	}
	if !root.IsLast() {
		t.Error("root.IsLast() = false")
	}
	if root.Tree() != tree {
		t.Error("root.Tree() != tree")
	}
	if children := root.Children(); len(children) != 0 {
		t.Errorf("root.Children() = %v, want empty", children)
	}
	if siblings := root.Siblings(); len(siblings) != 1 || siblings[0] != root {
		t.Errorf("root.Siblings() = %v, want [root]", siblings)
	}
	if root.NextSibling() != nil || root.PreviousSibling() != nil {
		t.Error("root siblings should be nil")
	}
	if tree.CursorLine() != -1 {
		t.Errorf("initial CursorLine() = %d, want -1", tree.CursorLine())
	}
	if tree.CursorNode() != nil {
		t.Errorf("initial CursorNode() = %v, want nil", tree.CursorNode())
	}
	if got := tree.LastLine(); got != 0 {
		t.Errorf("LastLine() = %d, want 0", got)
	}
	if got := tree.LastLine(); got != 0 {
		t.Errorf("LastLine() after build = %d, want 0", got)
	}
	if root.Line() != 0 {
		t.Errorf("root.Line() after build = %d, want 0", root.Line())
	}

	// Children are added with sequential IDs.
	a := root.Add("A", 1)
	b := root.Add("B", 2)
	if a.ID() != 1 || b.ID() != 2 {
		t.Errorf("child IDs = %d, %d; want 1, 2", a.ID(), b.ID())
	}
	if a.Parent() != root || b.Parent() != root {
		t.Error("child Parent() mismatch")
	}
	if a.Tree() != tree || b.Tree() != tree {
		t.Error("child Tree() mismatch")
	}
	if a.Data != 1 || b.Data != 2 {
		t.Errorf("child Data = %v, %v; want 1, 2", a.Data, b.Data)
	}
	if a.IsRoot() || b.IsRoot() {
		t.Error("children should not be root")
	}
	if a.IsLast() {
		t.Error("A.IsLast() = true, want false")
	}
	if !b.IsLast() {
		t.Error("B.IsLast() = false, want true")
	}
	if a.NextSibling() != b || b.PreviousSibling() != a {
		t.Error("sibling links incorrect")
	}
	if a.PreviousSibling() != nil || b.NextSibling() != nil {
		t.Error("boundary sibling links should be nil")
	}
	if got := a.Siblings(); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("A.Siblings() = %v, want [A B]", got)
	}

	// Children returns a copy.
	children := root.Children()
	children[0] = nil
	if root.Children()[0] != a {
		t.Error("mutating the slice returned by Children() changed the node")
	}

	// A nil node is handled safely.
	var nilNode *TreeNode
	if nilNode.Tree() != nil || nilNode.Children() != nil || nilNode.Siblings() != nil {
		t.Error("nil node accessors should return nil")
	}
	if nilNode.Line() != -1 {
		t.Errorf("nil.Line() = %d, want -1", nilNode.Line())
	}
	if nilNode.ID() != 0 {
		t.Errorf("nil.ID() = %d, want 0", nilNode.ID())
	}
	if nilNode.Parent() != nil || nilNode.NextSibling() != nil || nilNode.PreviousSibling() != nil {
		t.Error("nil node links should be nil")
	}
	if nilNode.IsExpanded() || !nilNode.IsCollapsed() {
		t.Error("nil node expanded/collapsed state wrong")
	}
	if !nilNode.IsLast() || nilNode.IsRoot() || nilNode.AllowExpand() {
		t.Error("nil node predicates wrong")
	}
	if nilNode.Label() != nil {
		t.Error("nil.Label() should be nil")
	}
	if nilNode.Expand() != nil || nilNode.ExpandAll() != nil ||
		nilNode.Collapse() != nil || nilNode.CollapseAll() != nil ||
		nilNode.Toggle() != nil || nilNode.ToggleAll() != nil {
		t.Error("nil node mutation methods should return nil")
	}
	nilNode.SetLabel("x")
	nilNode.SetAllowExpand(true)
	nilNode.Refresh()
	nilNode.RemoveChildren()
	if err := nilNode.Remove(); err != nil {
		t.Errorf("nil.Remove() = %v, want nil", err)
	}
}

func TestTreeLabelsProcessing(t *testing.T) {
	tree := NewTree("Root", nil)

	// Markup strings are parsed.
	markup := tree.ProcessLabel("[bold red]Hello[/bold red] world")
	if got := markup.Plain(); got != "Hello world" {
		t.Errorf("ProcessLabel(markup).Plain() = %q", got)
	}
	if spans := markup.Spans(); len(spans) != 1 || spans[0].Start != 0 || spans[0].End != 5 {
		t.Errorf("ProcessLabel(markup) spans = %+v", spans)
	}

	// Only the first line is kept.
	multiline := tree.ProcessLabel("First\nSecond\nThird")
	if got := multiline.Plain(); got != "First" {
		t.Errorf("ProcessLabel(multiline).Plain() = %q, want First", got)
	}

	// rich.Text values are accepted (both pointer and value forms).
	text := richcore.NewText("Hello")
	text.Stylize("bold")
	fromPointer := tree.ProcessLabel(text)
	if got := fromPointer.Plain(); got != "Hello" {
		t.Errorf("ProcessLabel(*rich.Text).Plain() = %q", got)
	}
	if spans := fromPointer.Spans(); len(spans) != 1 {
		t.Errorf("ProcessLabel(*rich.Text) spans = %+v", spans)
	}
	if fromPointer == text {
		t.Error("ProcessLabel(*rich.Text) should return a split copy, not the input pointer")
	}
	fromValue := tree.ProcessLabel(*richcore.NewText("ByValue"))
	if got := fromValue.Plain(); got != "ByValue" {
		t.Errorf("ProcessLabel(rich.Text).Plain() = %q", got)
	}
	// Multi-line Text input keeps the first line.
	multiText := richcore.NewText("Line A\nLine B")
	if got := tree.ProcessLabel(multiText).Plain(); got != "Line A" {
		t.Errorf("ProcessLabel(multiline Text).Plain() = %q", got)
	}

	// Invalid label types panic.
	for _, invalid := range []any{123, nil, (*richcore.Text)(nil), []string{"x"}} {
		if recovered := wtRecover(func() { tree.ProcessLabel(invalid) }); recovered == nil {
			t.Errorf("ProcessLabel(%#v) did not panic", invalid)
		}
	}
	if recovered := wtRecover(func() { NewTree(42, nil) }); recovered == nil {
		t.Error("NewTree with invalid label type did not panic")
	}

	// Node labels.
	root := tree.Root
	if got := root.Label().Plain(); got != "Root" {
		t.Errorf("root label = %q", got)
	}
	root.SetLabel("[italic]New Root[/italic]")
	if got := root.Label().Plain(); got != "New Root" {
		t.Errorf("root label after SetLabel = %q", got)
	}
	if root.updates != 1 {
		t.Errorf("root.updates after SetLabel = %d, want 1", root.updates)
	}
	if spans := root.Label().Spans(); len(spans) != 1 || spans[0].Style != "italic" {
		t.Errorf("root label spans after SetLabel = %+v", spans)
	}
	root.SetLabel(richcore.NewText("Text Label"))
	if got := root.Label().Plain(); got != "Text Label" {
		t.Errorf("root label after Text SetLabel = %q", got)
	}
	if root.updates != 2 {
		t.Errorf("root.updates after second SetLabel = %d, want 2", root.updates)
	}

	// NewTreeNode defaults and options.
	standalone := NewTreeNode(tree, nil, 7, "Facehugger", "d")
	if standalone.ID() != 7 || standalone.Label().Plain() != "Facehugger" ||
		standalone.Data != "d" || !standalone.IsExpanded() || !standalone.AllowExpand() ||
		standalone.updates != 0 || standalone.Line() != -1 {
		t.Errorf("NewTreeNode defaults wrong: %+v", standalone)
	}
	configured := NewTreeNode(tree, nil, 8, "Configured", nil,
		WithTreeNodeExpanded(false), WithTreeNodeAllowExpand(false))
	if configured.IsExpanded() || configured.AllowExpand() {
		t.Error("NewTreeNode options were not applied")
	}
	configured.SetAllowExpand(true)
	if !configured.AllowExpand() || configured.updates != 1 {
		t.Errorf("SetAllowExpand: allow=%v updates=%d, want true/1", configured.AllowExpand(), configured.updates)
	}
	if recovered := wtRecover(func() { NewTreeNode(nil, nil, 0, "x", nil) }); recovered == nil {
		t.Error("NewTreeNode(nil tree) did not panic")
	}
}

func TestTreeAddOrdering(t *testing.T) {
	type step struct {
		label   string
		options func(nodes map[string]*TreeNode) []TreeNodeOption
	}
	labels := func(node *TreeNode) []string {
		out := make([]string, 0, len(node.Children()))
		for _, child := range node.Children() {
			out = append(out, child.Label().Plain())
		}
		return out
	}

	tests := []struct {
		name  string
		steps []step
		want  []string
	}{
		{
			name:  "append default",
			steps: []step{{label: "A"}, {label: "B"}, {label: "C"}},
			want:  []string{"A", "B", "C"},
		},
		{
			name: "before index 0",
			steps: []step{
				{label: "A"}, {label: "B"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBeforeIndex(0)}
				}},
			},
			want: []string{"X", "A", "B"},
		},
		{
			name: "before index middle",
			steps: []step{
				{label: "A"}, {label: "B"}, {label: "C"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBeforeIndex(1)}
				}},
			},
			want: []string{"A", "X", "B", "C"},
		},
		{
			name: "before negative index",
			steps: []step{
				{label: "A"}, {label: "B"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBeforeIndex(-1)}
				}},
			},
			want: []string{"A", "X", "B"},
		},
		{
			name: "before out of range index",
			steps: []step{
				{label: "A"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBeforeIndex(99)}
				}},
			},
			want: []string{"A", "X"},
		},
		{
			name: "after index",
			steps: []step{
				{label: "A"}, {label: "B"}, {label: "C"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeAfterIndex(0)}
				}},
			},
			want: []string{"A", "X", "B", "C"},
		},
		{
			name: "after negative index appends",
			steps: []step{
				{label: "A"}, {label: "B"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeAfterIndex(-1)}
				}},
			},
			want: []string{"A", "B", "X"},
		},
		{
			name: "after out of range index appends",
			steps: []step{
				{label: "A"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeAfterIndex(99)}
				}},
			},
			want: []string{"A", "X"},
		},
		{
			name: "before node",
			steps: []step{
				{label: "A"}, {label: "B"}, {label: "C"},
				{label: "X", options: func(nodes map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBefore(nodes["B"])}
				}},
			},
			want: []string{"A", "X", "B", "C"},
		},
		{
			name: "after node",
			steps: []step{
				{label: "A"}, {label: "B"}, {label: "C"},
				{label: "X", options: func(nodes map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeAfter(nodes["B"])}
				}},
			},
			want: []string{"A", "B", "X", "C"},
		},
		{
			name: "nil before node option ignored",
			steps: []step{
				{label: "A"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBefore(nil)}
				}},
			},
			want: []string{"A", "X"},
		},
		{
			name: "nil after node option ignored",
			steps: []step{
				{label: "A"},
				{label: "X", options: func(map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeAfter(nil)}
				}},
			},
			want: []string{"A", "X"},
		},
		{
			name: "multiple before options last wins",
			steps: []step{
				{label: "A"}, {label: "B"}, {label: "C"},
				{label: "X", options: func(nodes map[string]*TreeNode) []TreeNodeOption {
					return []TreeNodeOption{WithNodeBeforeIndex(0), WithNodeBefore(nodes["C"])}
				}},
			},
			want: []string{"A", "B", "X", "C"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tree := NewTree("Root", nil)
			nodes := map[string]*TreeNode{}
			for _, entry := range test.steps {
				var options []TreeNodeOption
				if entry.options != nil {
					options = entry.options(nodes)
				}
				nodes[entry.label] = tree.Root.Add(entry.label, nil, options...)
			}
			if got := labels(tree.Root); !slices.Equal(got, test.want) {
				t.Errorf("children = %v, want %v", got, test.want)
			}
			// Every node has a unique ID and is registered in the tree map.
			seen := map[NodeID]bool{}
			for _, child := range tree.Root.Children() {
				if seen[child.ID()] {
					t.Errorf("duplicate ID %d", child.ID())
				}
				seen[child.ID()] = true
				if byID, err := tree.GetNodeByID(child.ID()); err != nil || byID != child {
					t.Errorf("GetNodeByID(%d) = %v, %v", child.ID(), byID, err)
				}
				if child.Parent() != tree.Root {
					t.Errorf("child %s parent mismatch", child.Label().Plain())
				}
				if child.IsExpanded() || !child.AllowExpand() {
					t.Errorf("child %s defaults: expanded=%v allowExpand=%v", child.Label().Plain(), child.IsExpanded(), child.AllowExpand())
				}
			}
		})
	}

	// IDs continue incrementing across nested adds.
	tree := NewTree("Root", nil)
	a := tree.Root.Add("A", nil)
	a1 := a.Add("A1", nil)
	b := tree.Root.Add("B", nil)
	if a.ID() != 1 || a1.ID() != 2 || b.ID() != 3 {
		t.Errorf("nested IDs = %d, %d, %d; want 1, 2, 3", a.ID(), a1.ID(), b.ID())
	}

	// Add options expand and allow_expand.
	expanded := tree.Root.Add("Expanded", nil, WithNodeExpand(true))
	if !expanded.IsExpanded() || !expanded.AllowExpand() {
		t.Errorf("WithNodeExpand(true): expanded=%v allow=%v", expanded.IsExpanded(), expanded.AllowExpand())
	}
	noExpand := tree.Root.Add("NoExpand", nil, WithNodeAllowExpand(false))
	if noExpand.IsExpanded() || noExpand.AllowExpand() {
		t.Errorf("WithNodeAllowExpand(false): expanded=%v allow=%v", noExpand.IsExpanded(), noExpand.AllowExpand())
	}

	// AddLeaf produces a non-expandable, collapsed node and honours before/after.
	leaf := tree.Root.AddLeaf("Leaf", "leaf-data")
	if leaf.IsExpanded() || leaf.AllowExpand() || leaf.Data != "leaf-data" {
		t.Errorf("AddLeaf: expanded=%v allow=%v data=%v", leaf.IsExpanded(), leaf.AllowExpand(), leaf.Data)
	}
	leafBefore := tree.Root.AddLeaf("LeafBefore", nil, WithNodeBefore(leaf))
	if got := labels(tree.Root); got[len(got)-2] != "LeafBefore" || got[len(got)-1] != "Leaf" {
		t.Errorf("AddLeaf before ordering = %v", got)
	}
	if leafBefore.IsExpanded() || leafBefore.AllowExpand() {
		t.Error("AddLeaf with before should still be non-expandable")
	}
	// AddLeaf forces allow_expand false even if an option asks otherwise.
	forced := tree.Root.AddLeaf("Forced", nil, WithNodeAllowExpand(true), WithNodeExpand(true))
	if forced.IsExpanded() || forced.AllowExpand() {
		t.Error("AddLeaf should force expanded=false and allowExpand=false")
	}

	// Add panic conditions.
	other := NewTree("Other", nil)
	notChild := other.Root.Add("NotChild", nil)
	testsPanic := []struct {
		name    string
		fn      func()
		message string
	}{
		{
			name: "before and after",
			fn: func() {
				tree.Root.Add("X", nil, WithNodeBeforeIndex(0), WithNodeAfterIndex(0))
			},
			message: "Unable to add a node both before and after a node",
		},
		{
			name: "before not a child",
			fn: func() {
				tree.Root.Add("X", nil, WithNodeBefore(notChild))
			},
			message: "The node specified for `before` is not a child of this node",
		},
		{
			name: "after not a child",
			fn: func() {
				tree.Root.Add("X", nil, WithNodeAfter(notChild))
			},
			message: "The node specified for `after` is not a child of this node",
		},
	}
	for _, test := range testsPanic {
		t.Run("panic "+test.name, func(t *testing.T) {
			recovered := wtRecover(test.fn)
			if recovered == nil {
				t.Fatal("Add did not panic")
			}
			addErr, ok := recovered.(*AddNodeError)
			if !ok {
				t.Fatalf("panic value = %T, want *AddNodeError", recovered)
			}
			if addErr.Error() != test.message {
				t.Errorf("AddNodeError = %q, want %q", addErr.Error(), test.message)
			}
			if addErr.Message != test.message {
				t.Errorf("AddNodeError.Message = %q", addErr.Message)
			}
		})
	}
	// Add on a nil node panics.
	if recovered := wtRecover(func() { (*TreeNode)(nil).Add("x", nil) }); recovered == nil {
		t.Error("nil node Add did not panic")
	}
}

func TestTreeRemoveAndRemoveChildren(t *testing.T) {
	tree := NewTree("Root", nil)
	a := tree.Root.Add("A", nil)
	a1 := a.Add("A1", nil)
	a2 := a.Add("A2", nil)
	b := tree.Root.Add("B", nil)

	if _, err := tree.GetNodeByID(a1.ID()); err != nil {
		t.Fatalf("GetNodeByID(a1): %v", err)
	}

	// Remove a child node removes it and all of its descendants.
	if err := a.Remove(); err != nil {
		t.Fatalf("a.Remove(): %v", err)
	}
	if got := len(tree.Root.Children()); got != 1 {
		t.Errorf("root children after remove = %d, want 1", got)
	}
	if tree.Root.Children()[0] != b {
		t.Error("remaining child should be B")
	}
	for _, removed := range []*TreeNode{a, a1, a2} {
		if _, err := tree.GetNodeByID(removed.ID()); err == nil {
			t.Errorf("node %d still registered after remove", removed.ID())
		} else {
			var unknown *UnknownNodeID
			if !errors.As(err, &unknown) {
				t.Errorf("GetNodeByID error = %T, want *UnknownNodeID", err)
			}
			if unknown.NodeID != removed.ID() {
				t.Errorf("UnknownNodeID.NodeID = %d, want %d", unknown.NodeID, removed.ID())
			}
			want := fmt.Sprintf("Unknown NodeID (%d) in tree", removed.ID())
			if err.Error() != want || unknown.Message != want {
				t.Errorf("UnknownNodeID message = %q / %q, want %q", err.Error(), unknown.Message, want)
			}
		}
	}

	// Removing the root fails.
	err := tree.Root.Remove()
	if err == nil {
		t.Fatal("root.Remove() returned nil")
	}
	var removeRoot *RemoveRootError
	if !errors.As(err, &removeRoot) {
		t.Fatalf("root.Remove() error = %T, want *RemoveRootError", err)
	}
	if err.Error() != "Attempt to remove the root node of a Tree." {
		t.Errorf("RemoveRootError = %q", err.Error())
	}
	if len(tree.Root.Children()) != 1 {
		t.Error("failed root removal should leave children intact")
	}

	// RemoveChildren removes all descendants.
	c := tree.Root.Add("C", nil)
	c1 := c.Add("C1", nil)
	c2 := c.Add("C2", nil)
	tree.Root.RemoveChildren()
	if got := len(tree.Root.Children()); got != 0 {
		t.Errorf("root children after RemoveChildren = %d, want 0", got)
	}
	for _, removed := range []*TreeNode{b, c, c1, c2} {
		if _, err := tree.GetNodeByID(removed.ID()); err == nil {
			t.Errorf("node %d still registered after RemoveChildren", removed.ID())
		}
	}
	if _, err := tree.GetNodeByID(tree.Root.ID()); err != nil {
		t.Errorf("root should remain registered: %v", err)
	}

	// UnknownNodeID errors and nil receivers.
	if got := NewUnknownNodeID(42); got.NodeID != 42 || got.Error() != "Unknown NodeID (42) in tree" {
		t.Errorf("NewUnknownNodeID(42) = %+v", got)
	}
	if got := (&UnknownNodeID{NodeID: 7}).Error(); got != "Unknown NodeID (7) in tree" {
		t.Errorf("UnknownNodeID fallback message = %q", got)
	}
	if got := (*UnknownNodeID)(nil).Error(); got != "" {
		t.Errorf("nil UnknownNodeID.Error() = %q", got)
	}
	if got := NewRemoveRootError("custom").Error(); got != "custom" {
		t.Errorf("NewRemoveRootError = %q", got)
	}
	if got := (*RemoveRootError)(nil).Error(); got != "" {
		t.Errorf("nil RemoveRootError.Error() = %q", got)
	}
	if got := NewAddNodeError("x").Error(); got != "x" {
		t.Errorf("NewAddNodeError = %q", got)
	}
	if got := (*AddNodeError)(nil).Error(); got != "" {
		t.Errorf("nil AddNodeError.Error() = %q", got)
	}
	if got := NewTreeIndexError(3).Error(); got != "No line no. 3 in the tree" {
		t.Errorf("NewTreeIndexError = %q", got)
	}
	if got := (&TreeIndexError{Line: 4}).Error(); got != "No line no. 4 in the tree" {
		t.Errorf("TreeIndexError fallback = %q", got)
	}
	if got := (*TreeIndexError)(nil).Error(); got != "" {
		t.Errorf("nil TreeIndexError.Error() = %q", got)
	}
}

func TestTreeClearAndReset(t *testing.T) {
	tree := NewTree("Root", "D")
	a := tree.Root.Add("A", nil)
	b := a.Add("B", nil)
	tree.Root.Expand()

	if tree.Root.ID() != 0 || a.ID() != 1 || b.ID() != 2 {
		t.Fatalf("initial IDs = %d, %d, %d", tree.Root.ID(), a.ID(), b.ID())
	}
	if tree.updates != 6 {
		t.Errorf("initial updates = %d, want 6", tree.updates)
	}
	if got := tree.treeNodes; len(got) != 3 {
		t.Errorf("treeNodes size = %d, want 3", len(got))
	}

	// Clear resets the root (preserving label, data and expanded) and IDs,
	// but (like Python) leaves the old nodes in the _tree_nodes map.
	if got := tree.Clear(); got != tree {
		t.Error("Clear() did not return the tree")
	}
	if tree.Root.ID() != 0 {
		t.Errorf("root ID after Clear = %d, want 0", tree.Root.ID())
	}
	if len(tree.Root.Children()) != 0 {
		t.Errorf("root children after Clear = %d, want 0", len(tree.Root.Children()))
	}
	if got := tree.Root.Label().Plain(); got != "Root" {
		t.Errorf("root label after Clear = %q", got)
	}
	if tree.Root.Data != "D" {
		t.Errorf("root data after Clear = %v", tree.Root.Data)
	}
	if !tree.Root.IsExpanded() {
		t.Error("root should stay expanded after Clear")
	}
	if tree.updates != 7 {
		t.Errorf("updates after Clear = %d, want 7", tree.updates)
	}
	if tree.treeNodes[0] == tree.Root {
		t.Error("Clear should not register the new root in _tree_nodes (Python quirk)")
	}
	if tree.treeLinesCached != nil {
		t.Error("Clear should clear the cached tree lines")
	}

	c := tree.Root.Add("C", nil)
	if c.ID() != 1 {
		t.Errorf("new child ID after Clear = %d, want 1", c.ID())
	}
	if len(tree.treeNodes) != 3 {
		t.Errorf("treeNodes size after re-add = %d, want 3", len(tree.treeNodes))
	}

	// Reset clears, then sets label and data.
	if got := tree.Reset("New", 123); got != tree {
		t.Error("Reset() did not return the tree")
	}
	if tree.Root.ID() != 0 || tree.Root.Label().Plain() != "New" || tree.Root.Data != 123 {
		t.Errorf("after Reset: id=%d label=%q data=%v", tree.Root.ID(), tree.Root.Label().Plain(), tree.Root.Data)
	}
	if len(tree.Root.Children()) != 0 {
		t.Errorf("root children after Reset = %d, want 0", len(tree.Root.Children()))
	}
	if tree.updates != 10 {
		t.Errorf("updates after Reset = %d, want 10", tree.updates)
	}

	// Reset without data clears the data.
	if got := tree.Reset("OnlyLabel"); got != tree {
		t.Error("Reset(label) did not return the tree")
	}
	if tree.Root.Label().Plain() != "OnlyLabel" || tree.Root.Data != nil {
		t.Errorf("Reset(label): label=%q data=%v", tree.Root.Label().Plain(), tree.Root.Data)
	}

	// Clear preserves a collapsed root.
	tree2 := NewTree("Collapsed", nil)
	tree2.Root.Add("Child", nil)
	tree2.Clear()
	if tree2.Root.IsExpanded() {
		t.Error("Clear should preserve collapsed root state")
	}
	if tree2.Root.AllowExpand() == false {
		t.Error("new root after Clear should allow expanding")
	}
}

// ---------------------------------------------------------------------------
// Expand / collapse / messages
// ---------------------------------------------------------------------------

func TestTreeExpandCollapse(t *testing.T) {
	tree := NewTree("Root", nil)
	a := tree.Root.Add("A", nil)
	a1 := a.Add("A1", nil)
	b := tree.Root.AddLeaf("B", nil)
	c := tree.Root.Add("C", nil)

	// No messages queued at construction.
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Fatalf("pending messages after construction = %v", pending)
	}

	// Expand posts a NodeExpanded message with the tree as sender.
	beforeUpdates := tree.updates
	if got := tree.Root.Expand(); got != tree.Root {
		t.Error("Expand() did not return the node")
	}
	if !tree.Root.IsExpanded() {
		t.Error("root should be expanded")
	}
	if tree.updates <= beforeUpdates {
		t.Error("Expand() did not invalidate the tree")
	}
	queued := wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("queued messages after root.Expand() = %d, want 1", len(queued))
	}
	expanded, ok := queued[0].(*TreeNodeExpanded)
	if !ok {
		t.Fatalf("queued message = %T, want *TreeNodeExpanded", queued[0])
	}
	if expanded.Node != tree.Root {
		t.Error("NodeExpanded.Node mismatch")
	}
	if expanded.Sender() != &tree.MessagePump {
		t.Error("NodeExpanded sender should be the tree's message pump")
	}
	if expanded.Control() != tree {
		t.Error("NodeExpanded.Control() should be the tree")
	}

	// Expanding a child posts only that child's message.
	a.Expand()
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeExpanded).Node != a {
		t.Errorf("queued after a.Expand() = %v", queued)
	}

	// ExpandAll expands every descendant (pre-order), even leaves, and posts
	// one message per node.
	tree.Root.CollapseAll()
	wtDrainQueue(tree)
	if tree.Root.IsExpanded() || a.IsExpanded() || a1.IsExpanded() || b.IsExpanded() || c.IsExpanded() {
		t.Error("CollapseAll should collapse every node")
	}
	if got := tree.Root.ExpandAll(); got != tree.Root {
		t.Error("ExpandAll() did not return the node")
	}
	for _, node := range []*TreeNode{tree.Root, a, a1, b, c} {
		if !node.IsExpanded() {
			t.Errorf("node %s should be expanded after ExpandAll", node.Label().Plain())
		}
	}
	if b.AllowExpand() {
		t.Error("leaf B should still not allow expansion after ExpandAll")
	}
	queued = wtDrainQueue(tree)
	wantOrder := []*TreeNode{tree.Root, a, a1, b, c}
	if len(queued) != len(wantOrder) {
		t.Fatalf("ExpandAll queued %d messages, want %d", len(queued), len(wantOrder))
	}
	for index, want := range wantOrder {
		message, ok := queued[index].(*TreeNodeExpanded)
		if !ok {
			t.Fatalf("message[%d] = %T, want *TreeNodeExpanded", index, queued[index])
		}
		if message.Node != want {
			t.Errorf("message[%d] node = %s, want %s", index, message.Node.Label().Plain(), want.Label().Plain())
		}
		if message.Sender() != &tree.MessagePump {
			t.Errorf("message[%d] sender mismatch", index)
		}
	}

	// CollapseAll posts NodeCollapsed in pre-order for every node.
	tree.Root.CollapseAll()
	for _, node := range []*TreeNode{tree.Root, a, a1, b, c} {
		if node.IsExpanded() {
			t.Errorf("node %s should be collapsed after CollapseAll", node.Label().Plain())
		}
	}
	queued = wtDrainQueue(tree)
	if len(queued) != len(wantOrder) {
		t.Fatalf("CollapseAll queued %d messages, want %d", len(queued), len(wantOrder))
	}
	for index, want := range wantOrder {
		message, ok := queued[index].(*TreeNodeCollapsed)
		if !ok {
			t.Fatalf("message[%d] = %T, want *TreeNodeCollapsed", index, queued[index])
		}
		if message.Node != want {
			t.Errorf("collapsed message[%d] node mismatch", index)
		}
		if message.Sender() != &tree.MessagePump {
			t.Errorf("collapsed message[%d] sender mismatch", index)
		}
		if message.Control() != tree {
			t.Errorf("collapsed message[%d] Control() mismatch", index)
		}
	}

	// Toggle.
	if got := a.Toggle(); got != a || !a.IsExpanded() {
		t.Error("Toggle() on collapsed node should expand it")
	}
	wtDrainQueue(tree)
	if got := a.Toggle(); got != a || a.IsExpanded() {
		t.Error("Toggle() on expanded node should collapse it")
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("Toggle queued %d messages, want 1", len(queued))
	}
	if _, ok := queued[0].(*TreeNodeCollapsed); !ok {
		t.Errorf("Toggle message = %T, want *TreeNodeCollapsed", queued[0])
	}

	// ToggleAll on a leaf expands/collapses it (even though allow_expand is
	// false), matching Python.
	if got := b.ToggleAll(); got != b || !b.IsExpanded() {
		t.Error("leaf ToggleAll() should expand the node")
	}
	if got := b.ToggleAll(); got != b || b.IsExpanded() {
		t.Error("leaf ToggleAll() should collapse the node")
	}
	if b.AllowExpand() {
		t.Error("leaf allow_expand should remain false")
	}
	b.Expand()
	if !b.IsExpanded() {
		t.Error("Expand() should work even when allow_expand is false")
	}
}

func TestTreeToggleNodeAndAutoExpand(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	a := tree.Root.Add("A", nil)
	leaf := tree.Root.AddLeaf("Leaf", nil)
	tree.Root.Expand()
	a.Expand()
	tree.LastLine()
	wtDrainQueue(tree)

	// toggleNode expands and collapses nodes that allow expanding.
	tree.toggleNode(a)
	if a.IsExpanded() {
		t.Error("toggleNode should collapse expanded node")
	}
	tree.toggleNode(a)
	if !a.IsExpanded() {
		t.Error("toggleNode should expand collapsed node")
	}
	wtDrainQueue(tree)

	// Leaves and nil are ignored.
	tree.toggleNode(leaf)
	if leaf.IsExpanded() {
		t.Error("toggleNode should not expand leaves")
	}
	tree.toggleNode(nil)
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("toggleNode on leaf/nil posted messages: %v", pending)
	}

	// OnTreeNodeSelected expands/collapses when auto_expand is true.
	if !tree.AutoExpand() {
		t.Error("auto_expand should default to true")
	}
	tree.OnTreeNodeSelected(NewTreeNodeSelected(a))
	if a.IsExpanded() {
		t.Error("OnTreeNodeSelected with auto_expand=true should toggle the node")
	}
	queued := wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("queued after auto toggle = %d, want 1", len(queued))
	}
	if _, ok := queued[0].(*TreeNodeCollapsed); !ok {
		t.Errorf("auto toggle message = %T, want *TreeNodeCollapsed", queued[0])
	}

	// With auto_expand false the node is left untouched.
	if err := tree.SetAutoExpand(false); err != nil {
		t.Fatalf("SetAutoExpand: %v", err)
	}
	tree.OnTreeNodeSelected(NewTreeNodeSelected(a))
	if a.IsExpanded() {
		t.Error("OnTreeNodeSelected with auto_expand=false should not toggle")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("auto_expand=false posted messages: %v", pending)
	}

	// Nil events and nil nodes are ignored.
	tree.OnTreeNodeSelected(nil)
	tree.OnTreeNodeSelected(NewTreeNodeSelected(nil))
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("nil event posted messages: %v", pending)
	}

	// SelectNode posts NodeSelected; ActionSelectCursor posts it for the
	// cursor line; Unselect (cursor -1) suppresses it.
	tree.SelectNode(leaf)
	queued = wtDrainQueue(tree)
	if len(queued) != 2 {
		t.Fatalf("SelectNode queued %d messages, want 2 (highlighted + selected)", len(queued))
	}
	if highlighted, ok := queued[0].(*TreeNodeHighlighted); !ok || highlighted.Node != leaf {
		t.Errorf("first SelectNode message = %#v", queued[0])
	}
	if selected, ok := queued[1].(*TreeNodeSelected); !ok || selected.Node != leaf {
		t.Errorf("second SelectNode message = %#v", queued[1])
	}
	tree.ActionSelectCursor()
	queued = wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("ActionSelectCursor queued %d messages, want 1", len(queued))
	}
	if selected, ok := queued[0].(*TreeNodeSelected); !ok || selected.Node != leaf {
		t.Errorf("ActionSelectCursor message = %#v", queued[0])
	}
	tree.Unselect()
	wtDrainQueue(tree)
	tree.ActionSelectCursor()
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("ActionSelectCursor with cursor -1 posted messages: %v", pending)
	}

	// SelectNode(nil) resets the cursor (clamped to 0) and posts no message.
	tree.SetCursorLine(0)
	wtDrainQueue(tree)
	tree.SelectNode(nil)
	if tree.CursorLine() != 0 {
		t.Errorf("SelectNode(nil) cursor line = %d, want 0", tree.CursorLine())
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("SelectNode(nil) posted messages: %v", pending)
	}

	// ActionToggleNode toggles the node at the cursor line.
	tree.MoveCursorToLine(1) // A
	wtDrainQueue(tree)
	tree.ActionToggleNode()
	if !a.IsExpanded() {
		t.Error("ActionToggleNode should expand A")
	}
	wtDrainQueue(tree)
	tree.ActionToggleNode()
	if a.IsExpanded() {
		t.Error("ActionToggleNode should collapse A")
	}
	wtDrainQueue(tree)

	// ActionToggleNode on a leaf does nothing.
	tree.MoveCursor(leaf)
	wtDrainQueue(tree)
	tree.ActionToggleNode()
	if leaf.IsExpanded() {
		t.Error("ActionToggleNode should not expand a leaf")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("ActionToggleNode on leaf posted messages: %v", pending)
	}
}

func TestTreeOnIdleBuildsLines(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.Root.Add("A", nil)
	if tree.treeLinesCached != nil {
		t.Fatal("lines should not be built before OnIdle")
	}
	tree.OnIdle(nil)
	if tree.treeLinesCached == nil {
		t.Error("OnIdle should build the tree lines")
	}
	if got := len(tree.treeLines()); got != 1 {
		t.Errorf("tree lines = %d, want 1", got)
	}
	// A second OnIdle is a no-op.
	tree.OnIdle(nil)
}

// ---------------------------------------------------------------------------
// Standalone cursor, reactives and watchers
// ---------------------------------------------------------------------------

func TestTreeStandaloneCursor(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()

	// After post-mount the show_root watcher resets cursor_line (-1 clamped
	// to 0) and highlights the root.
	if tree.CursorLine() != 0 {
		t.Errorf("cursor after PostMount = %d, want 0", tree.CursorLine())
	}
	if tree.CursorNode() != tree.Root {
		t.Errorf("cursor node after PostMount = %v, want root", tree.CursorNode())
	}
	// WatchShowRoot selects the root via the cursor watcher, then invalidates
	// the tree, which resets the root's transient selected flag (Python
	// quirk).
	if tree.Root.selected {
		t.Error("root.selected should be reset by invalidate after PostMount")
	}
	if tree.updates != 2 {
		t.Errorf("updates after PostMount = %d, want 2", tree.updates)
	}
	if got := len(tree.treeLines()); got != 1 {
		t.Errorf("tree lines after PostMount = %d, want 1", got)
	}
	wtDrainQueue(tree)

	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.Add("B", nil)
	tree.Root.Expand()
	a.Expand()

	// MoveCursor before the lines are built reads node.line == -1; the
	// validator builds the lines and clamps -1 to 0, so the cursor ends up on
	// line 0 (root), matching Python.
	tree.MoveCursor(b)
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("MoveCursor before build: line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	wtDrainQueue(tree)

	// Lines are built now: root(0), a(1), aa(2), b(3).
	lines := tree.treeLines()
	if len(lines) != 4 {
		t.Fatalf("tree lines = %d, want 4", len(lines))
	}
	wantIDs := []NodeID{0, 1, 2, 3}
	for index, line := range lines {
		if got := line.node().ID(); got != wantIDs[index] {
			t.Errorf("line %d node ID = %d, want %d", index, got, wantIDs[index])
		}
		if got := line.node().Line(); got != index {
			t.Errorf("node Line() = %d, want %d", got, index)
		}
	}
	if a.Line() != 1 || aa.Line() != 2 || b.Line() != 3 {
		t.Errorf("node lines = %d, %d, %d; want 1, 2, 3", a.Line(), aa.Line(), b.Line())
	}
	if !lines[0].last || lines[1].last || !lines[2].last || !lines[3].last {
		t.Error("treeLine last flags wrong")
	}
	if got := len(lines[2].path); got != 3 {
		t.Errorf("aa path length = %d, want 3", got)
	}
	if lines[2].path[0] != tree.Root || lines[2].path[1] != a || lines[2].path[2] != aa {
		t.Error("aa path contents wrong")
	}
	if !treeLinePathContains(lines[2].path, a) || treeLinePathContains(lines[2].path, b) {
		t.Error("treeLinePathContains wrong")
	}
	if got := tree.LastLine(); got != 3 {
		t.Errorf("LastLine() = %d, want 3", got)
	}

	// MoveCursor to a and b posts highlighted messages and updates selection.
	tree.MoveCursor(a)
	if tree.CursorLine() != 1 || tree.CursorNode() != a {
		t.Errorf("MoveCursor(a): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	if !a.selected || tree.Root.selected || aa.selected {
		t.Error("selection flags after MoveCursor(a) wrong")
	}
	queued := wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("MoveCursor(a) queued %d messages, want 1", len(queued))
	}
	if highlighted, ok := queued[0].(*TreeNodeHighlighted); !ok || highlighted.Node != a {
		t.Errorf("MoveCursor(a) message = %#v", queued[0])
	}

	tree.MoveCursor(b)
	if tree.CursorLine() != 3 || tree.CursorNode() != b {
		t.Errorf("MoveCursor(b): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	if b.selected != true || a.selected != false {
		t.Error("selection flags after MoveCursor(b) wrong")
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != b {
		t.Errorf("MoveCursor(b) messages = %v", queued)
	}

	// MoveCursorToLine supports negative indices.
	if err := tree.MoveCursorToLine(2); err != nil {
		t.Fatalf("MoveCursorToLine(2): %v", err)
	}
	if tree.CursorLine() != 2 || tree.CursorNode() != aa {
		t.Errorf("MoveCursorToLine(2): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	wtDrainQueue(tree)
	if err := tree.MoveCursorToLine(-1); err != nil {
		t.Fatalf("MoveCursorToLine(-1): %v", err)
	}
	if tree.CursorLine() != 3 || tree.CursorNode() != b {
		t.Errorf("MoveCursorToLine(-1): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	wtDrainQueue(tree)
	if err := tree.MoveCursorToLine(-4); err != nil {
		t.Fatalf("MoveCursorToLine(-4): %v", err)
	}
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("MoveCursorToLine(-4): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	wtDrainQueue(tree)

	// Moving to the current line is a no-op.
	if err := tree.MoveCursorToLine(0); err != nil {
		t.Fatalf("MoveCursorToLine(0) same line: %v", err)
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("MoveCursorToLine same line posted %v", pending)
	}

	// Out-of-range lines return *TreeIndexError and leave the cursor alone.
	for _, badLine := range []int{99, -99} {
		err := tree.MoveCursorToLine(badLine)
		if err == nil {
			t.Fatalf("MoveCursorToLine(%d) returned nil", badLine)
		}
		var indexErr *TreeIndexError
		if !errors.As(err, &indexErr) {
			t.Fatalf("MoveCursorToLine(%d) error = %T, want *TreeIndexError", badLine, err)
		}
		if indexErr.Line != badLine {
			t.Errorf("TreeIndexError.Line = %d, want %d", indexErr.Line, badLine)
		}
		if got, want := err.Error(), fmt.Sprintf("No line no. %d in the tree", badLine); got != want {
			t.Errorf("error = %q, want %q", got, want)
		}
		if tree.CursorLine() != 0 {
			t.Errorf("cursor changed after failed MoveCursorToLine(%d)", badLine)
		}
	}

	// MoveCursor(nil) sets cursor_line to -1, which the validator clamps to
	// 0, so the cursor moves to line 0 (Python quirk).
	tree.MoveCursor(b)
	wtDrainQueue(tree)
	tree.MoveCursor(nil)
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("MoveCursor(nil) from b: line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != tree.Root {
		t.Errorf("MoveCursor(nil) messages = %v", queued)
	}
	// From line 0, MoveCursor(nil) is a no-op (no new message).
	tree.MoveCursor(nil)
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("MoveCursor(nil) from root: line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("MoveCursor(nil) from root posted %v", pending)
	}

	// Unselect sets cursor_line to -1 without validation or watchers; the
	// cursor node stays selected.
	tree.MoveCursor(b)
	wtDrainQueue(tree)
	beforeUpdates := tree.updates
	tree.Unselect()
	if tree.CursorLine() != -1 {
		t.Errorf("Unselect cursor line = %d, want -1", tree.CursorLine())
	}
	if tree.CursorNode() != b {
		t.Errorf("Unselect cursor node = %v, want b", tree.CursorNode())
	}
	if !b.selected {
		t.Error("Unselect should not clear selected state (Python quirk)")
	}
	if tree.updates <= beforeUpdates {
		t.Error("Unselect should invalidate")
	}
	if tree.treeLinesCached != nil {
		t.Error("Unselect should clear cached tree lines")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("Unselect posted messages: %v", pending)
	}
	// Setting a cursor line after Unselect clears the old node's selection.
	if err := tree.SetCursorLine(0); err != nil {
		t.Fatalf("SetCursorLine(0): %v", err)
	}
	if tree.CursorNode() != tree.Root || tree.Root.selected != true || b.selected != false {
		t.Errorf("after SetCursorLine(0) post-Unselect: node=%v rootSel=%v bSel=%v", tree.CursorNode(), tree.Root.selected, b.selected)
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != tree.Root {
		t.Errorf("SetCursorLine(0) post-Unselect messages = %v", queued)
	}

	// Lookups.
	lookupTests := []struct {
		line int
		want *TreeNode
	}{
		{0, tree.Root}, {1, a}, {2, aa}, {3, b}, {-1, b}, {-4, tree.Root},
		{-5, nil}, {4, nil}, {99, nil},
	}
	for _, test := range lookupTests {
		if got := tree.GetNodeAtLine(test.line); got != test.want {
			t.Errorf("GetNodeAtLine(%d) = %v, want %v", test.line, got, test.want)
		}
	}
	if got := tree.getNode(-1); got != nil {
		t.Errorf("getNode(-1) = %v, want nil", got)
	}
	if got := tree.getNode(0); got != tree.Root {
		t.Errorf("getNode(0) = %v, want root", got)
	}
	if got := tree.getNode(99); got != nil {
		t.Errorf("getNode(99) = %v, want nil", got)
	}
	if got := tree.getNode(-2); got != aa {
		t.Errorf("getNode(-2) = %v, want aa", got)
	}
	if got, err := tree.GetNodeByID(a.ID()); err != nil || got != a {
		t.Errorf("GetNodeByID(a) = %v, %v", got, err)
	}
	if _, err := tree.GetNodeByID(99); err == nil {
		t.Error("GetNodeByID(99) should fail")
	} else {
		var unknown *UnknownNodeID
		if !errors.As(err, &unknown) || unknown.NodeID != 99 {
			t.Errorf("GetNodeByID(99) error = %#v", err)
		}
	}

	// MoveCursor with explicit animate arguments does not panic.
	tree.MoveCursor(a, false)
	tree.MoveCursor(b, true)
	tree.MoveCursor(a, false, true)

	var nilTree *Tree
	if nilTree.CursorNode() != nil {
		t.Error("(*Tree)(nil).CursorNode() should be nil")
	}
}

func TestTreeCursorLineWatcher(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.Add("B", nil)
	tree.Root.Expand()
	a.Expand()
	tree.LastLine()
	wtDrainQueue(tree)

	// ValidateCursorLine clamps to the available lines.
	for _, test := range []struct{ in, want int }{
		{-5, 0}, {-1, 0}, {0, 0}, {1, 1}, {2, 2}, {3, 3}, {4, 3}, {99, 3},
	} {
		if got := tree.ValidateCursorLine(test.in); got != test.want {
			t.Errorf("ValidateCursorLine(%d) = %d, want %d", test.in, got, test.want)
		}
	}

	// SetCursorLine updates selection and posts NodeHighlighted.
	if err := tree.SetCursorLine(1); err != nil {
		t.Fatalf("SetCursorLine(1): %v", err)
	}
	if tree.CursorLine() != 1 || tree.CursorNode() != a {
		t.Errorf("SetCursorLine(1): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	if !a.selected || tree.Root.selected || aa.selected || b.selected {
		t.Error("selection flags after SetCursorLine(1) wrong")
	}
	queued := wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("SetCursorLine(1) queued %d messages, want 1", len(queued))
	}
	if highlighted, ok := queued[0].(*TreeNodeHighlighted); !ok || highlighted.Node != a {
		t.Errorf("SetCursorLine(1) message = %#v", queued[0])
	}

	// Setting the same line again runs the watcher (always_update) but posts
	// no message and keeps selection.
	if err := tree.SetCursorLine(1); err != nil {
		t.Fatalf("SetCursorLine(1) again: %v", err)
	}
	if tree.CursorLine() != 1 || tree.CursorNode() != a || !a.selected {
		t.Error("SetCursorLine same line changed state")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("SetCursorLine same line posted %v", pending)
	}

	// Out-of-range values are clamped.
	if err := tree.SetCursorLine(99); err != nil {
		t.Fatalf("SetCursorLine(99): %v", err)
	}
	if tree.CursorLine() != 3 || tree.CursorNode() != b || !b.selected || a.selected {
		t.Errorf("SetCursorLine(99): line=%d node=%v bSel=%v aSel=%v", tree.CursorLine(), tree.CursorNode(), b.selected, a.selected)
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != b {
		t.Errorf("SetCursorLine(99) messages = %v", queued)
	}

	if err := tree.SetCursorLine(-5); err != nil {
		t.Fatalf("SetCursorLine(-5): %v", err)
	}
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root || !tree.Root.selected || b.selected {
		t.Errorf("SetCursorLine(-5): line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != tree.Root {
		t.Errorf("SetCursorLine(-5) messages = %v", queued)
	}

	// Calling the watcher directly with the same node does not post a message.
	tree.WatchCursorLine(1, 1)
	if tree.CursorNode() != a || !a.selected || tree.Root.selected {
		t.Error("direct WatchCursorLine(1,1) selection wrong")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("direct WatchCursorLine(1,1) posted %v", pending)
	}
	tree.WatchCursorLine(0, 2)
	if tree.CursorNode() != aa || !aa.selected || a.selected {
		t.Error("direct WatchCursorLine(0,2) selection wrong")
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != aa {
		t.Errorf("direct WatchCursorLine(0,2) messages = %v", queued)
	}
	// Unknown lines clear cursorNode.
	tree.WatchCursorLine(2, 99)
	if tree.CursorNode() != nil || aa.selected {
		t.Errorf("WatchCursorLine(2,99): cursorNode=%v aaSel=%v", tree.CursorNode(), aa.selected)
	}
}

func TestTreeHoverLineWatcher(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.Add("B", nil)
	tree.Root.Expand()
	a.Expand()
	tree.LastLine()
	wtDrainQueue(tree)

	if got := tree.HoverLine(); got != -1 {
		t.Errorf("initial HoverLine() = %d, want -1", got)
	}
	if err := tree.SetHoverLine(1); err != nil {
		t.Fatalf("SetHoverLine(1): %v", err)
	}
	if tree.HoverLine() != 1 {
		t.Errorf("HoverLine() = %d, want 1", tree.HoverLine())
	}
	if !a.hover || tree.Root.hover || aa.hover || b.hover {
		t.Error("hover flags after SetHoverLine(1) wrong")
	}
	// Moving hover clears the previous node.
	if err := tree.SetHoverLine(2); err != nil {
		t.Fatalf("SetHoverLine(2): %v", err)
	}
	if a.hover || !aa.hover || b.hover {
		t.Error("hover flags after SetHoverLine(2) wrong")
	}
	// -1 clears everything.
	if err := tree.SetHoverLine(-1); err != nil {
		t.Fatalf("SetHoverLine(-1): %v", err)
	}
	if a.hover || aa.hover || b.hover {
		t.Error("hover flags after SetHoverLine(-1) wrong")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("hover changes posted messages: %v", pending)
	}
	// Same value is a no-op.
	if err := tree.SetHoverLine(-1); err != nil {
		t.Fatalf("SetHoverLine(-1) again: %v", err)
	}
	// Unknown lines are stored without validation and affect no node.
	if err := tree.SetHoverLine(99); err != nil {
		t.Fatalf("SetHoverLine(99): %v", err)
	}
	if tree.HoverLine() != 99 {
		t.Errorf("HoverLine() = %d, want 99", tree.HoverLine())
	}
	if a.hover || aa.hover || b.hover || tree.Root.hover {
		t.Error("out-of-range hover should not mark nodes")
	}
	// Direct watcher calls.
	if err := tree.SetHoverLine(-1); err != nil {
		t.Fatalf("SetHoverLine(-1): %v", err)
	}
	tree.WatchHoverLine(-1, 3)
	if !b.hover {
		t.Error("WatchHoverLine(-1,3) should hover b")
	}
	tree.WatchHoverLine(3, -1)
	if b.hover {
		t.Error("WatchHoverLine(3,-1) should clear hover")
	}
}

func TestTreeGuideDepthAndShowRoot(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()

	// Defaults and reactive accessors.
	if tree.ShowRoot() != true || tree.HoverLine() != -1 || tree.CursorLine() != 0 ||
		tree.ShowGuides() != true || tree.GuideDepth() != 4 ||
		tree.AutoExpand() != true || tree.CenterScroll() != false {
		t.Error("unexpected reactive defaults")
	}
	if tree.ShowRootReactive() == nil || tree.HoverLineReactive() == nil ||
		tree.CursorLineReactive() == nil || tree.ShowGuidesReactive() == nil ||
		tree.GuideDepthReactive() == nil || tree.AutoExpandReactive() == nil ||
		tree.CenterScrollReactive() == nil {
		t.Fatal("reactive accessors returned nil")
	}
	showRoot := tree.ShowRootReactive()
	if showRoot != tree.ShowRootReactive() {
		t.Error("ShowRootReactive should return the same descriptor")
	}

	// ValidateGuideDepth clamps to 2..10.
	for _, test := range []struct{ in, want int }{
		{-5, 2}, {0, 2}, {1, 2}, {2, 2}, {3, 3}, {4, 4}, {9, 9}, {10, 10}, {11, 10}, {99, 10},
	} {
		if got := tree.ValidateGuideDepth(test.in); got != test.want {
			t.Errorf("ValidateGuideDepth(%d) = %d, want %d", test.in, got, test.want)
		}
	}

	// Changing guide_depth invalidates; setting the same value does not.
	beforeUpdates := tree.updates
	if err := tree.SetGuideDepth(1); err != nil {
		t.Fatalf("SetGuideDepth(1): %v", err)
	}
	if tree.GuideDepth() != 2 {
		t.Errorf("GuideDepth() = %d, want 2", tree.GuideDepth())
	}
	if tree.updates != beforeUpdates+1 {
		t.Errorf("updates after SetGuideDepth(1) = %d, want %d", tree.updates, beforeUpdates+1)
	}
	beforeUpdates = tree.updates
	if err := tree.SetGuideDepth(2); err != nil {
		t.Fatalf("SetGuideDepth(2): %v", err)
	}
	if tree.updates != beforeUpdates {
		t.Errorf("setting the same guide depth should not invalidate (updates %d -> %d)", beforeUpdates, tree.updates)
	}
	if err := tree.SetGuideDepth(99); err != nil {
		t.Fatalf("SetGuideDepth(99): %v", err)
	}
	if tree.GuideDepth() != 10 {
		t.Errorf("GuideDepth() = %d, want 10", tree.GuideDepth())
	}
	if err := tree.SetGuideDepth(6); err != nil {
		t.Fatalf("SetGuideDepth(6): %v", err)
	}
	if tree.GuideDepth() != 6 {
		t.Errorf("GuideDepth() = %d, want 6", tree.GuideDepth())
	}

	// show_root watcher resets the cursor (clamped to 0) and invalidates.
	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.Add("B", nil)
	tree.Root.Expand()
	a.Expand()
	tree.LastLine()
	beforeUpdates = tree.updates
	if err := tree.SetShowRoot(false); err != nil {
		t.Fatalf("SetShowRoot(false): %v", err)
	}
	if tree.ShowRoot() {
		t.Error("ShowRoot() should be false")
	}
	if tree.updates <= beforeUpdates {
		t.Error("SetShowRoot(false) should invalidate")
	}
	if tree.CursorLine() != 0 {
		t.Errorf("cursor line after SetShowRoot(false) = %d, want 0", tree.CursorLine())
	}
	// The rebuild assigns line 0 to A and updates cursor_node through the
	// always-update cursor watcher.
	lines := tree.treeLines()
	if len(lines) != 3 || lines[0].node() != a || lines[1].node() != aa || lines[2].node() != b {
		t.Errorf("lines after SetShowRoot(false) wrong: %d", len(lines))
	}
	if tree.CursorNode() != a {
		t.Errorf("cursor node after SetShowRoot(false) = %v, want A", tree.CursorNode())
	}
	if err := tree.SetShowRoot(true); err != nil {
		t.Fatalf("SetShowRoot(true): %v", err)
	}
	lines = tree.treeLines()
	if len(lines) != 4 || lines[0].node() != tree.Root {
		t.Errorf("lines after SetShowRoot(true) wrong: %d", len(lines))
	}
	if tree.CursorLine() != 1 || tree.CursorNode() != a {
		t.Errorf("after SetShowRoot(true): line=%d node=%v, want 1/A", tree.CursorLine(), tree.CursorNode())
	}

	// show_guides has no watcher and does not invalidate or clear the lines.
	beforeUpdates = tree.updates
	if err := tree.SetShowGuides(false); err != nil {
		t.Fatalf("SetShowGuides(false): %v", err)
	}
	if tree.ShowGuides() {
		t.Error("ShowGuides() should be false")
	}
	if tree.updates != beforeUpdates || tree.treeLinesCached == nil {
		t.Error("SetShowGuides should not invalidate or clear cached lines (Python quirk)")
	}

	// auto_expand and center_scroll are plain vars without watchers.
	beforeUpdates = tree.updates
	if err := tree.SetAutoExpand(false); err != nil {
		t.Fatalf("SetAutoExpand(false): %v", err)
	}
	if tree.AutoExpand() {
		t.Error("AutoExpand() should be false")
	}
	if err := tree.SetCenterScroll(true); err != nil {
		t.Fatalf("SetCenterScroll(true): %v", err)
	}
	if !tree.CenterScroll() {
		t.Error("CenterScroll() should be true")
	}
	if tree.updates != beforeUpdates {
		t.Error("SetAutoExpand/SetCenterScroll should not invalidate")
	}
	if err := tree.SetCursorLine(1); err != nil {
		t.Fatalf("SetCursorLine(1): %v", err)
	}
	if tree.CursorLine() != 1 {
		t.Errorf("SetCursorLine(1) = %d", tree.CursorLine())
	}
}

func TestTreeLabelRegionAndLines(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.AddLeaf("B", nil)
	tree.Root.Expand()
	a.Expand()

	lines := tree.treeLines()
	if len(lines) != 4 {
		t.Fatalf("lines = %d, want 4", len(lines))
	}
	// guideWidth for show_root true/false and different depths.
	guideTests := []struct {
		line       int
		guideDepth int
		showRoot   bool
		want       int
	}{
		{0, 4, true, 0}, {1, 4, true, 4}, {2, 4, true, 8}, {3, 4, true, 4},
		// Paths always include the root, so both branches of Python's
		// _get_guide_width produce the same value for these lines.
		{0, 4, false, 0}, {1, 4, false, 4}, {2, 4, false, 8}, {3, 4, false, 4},
		{2, 2, true, 4}, {2, 10, true, 20}, {2, 2, false, 4},
	}
	for _, test := range guideTests {
		if got := lines[test.line].guideWidth(test.guideDepth, test.showRoot); got != test.want {
			t.Errorf("line %d guideWidth(%d, %v) = %d, want %d", test.line, test.guideDepth, test.showRoot, got, test.want)
		}
	}

	// Label widths: expandable nodes include the 2-cell icon, leaves do not.
	widthTests := []struct {
		node *TreeNode
		want int
	}{
		{tree.Root, 6}, // "▼ " + "Root" (root is expanded)
		{a, 3},         // "▼ " + "A"
		{aa, 4},        // "▶ " + "AA"
		{b, 1},         // "B" (AddLeaf: not expandable)
	}
	for _, test := range widthTests {
		if got := tree.GetLabelWidth(test.node); got != test.want {
			t.Errorf("GetLabelWidth(%s) = %d, want %d", test.node.Label().Plain(), got, test.want)
		}
	}

	// _get_label_region.
	if region := tree.getLabelRegion(0); region == nil {
		t.Error("getLabelRegion(0) = nil")
	} else if region.X != 0 || region.Y != 0 || region.Width != 6 || region.Height != 1 {
		t.Errorf("getLabelRegion(0) = %+v", region)
	}
	if region := tree.getLabelRegion(2); region == nil {
		t.Error("getLabelRegion(2) = nil")
	} else if region.X != 8 || region.Y != 2 || region.Width != 4 || region.Height != 1 {
		t.Errorf("getLabelRegion(2) = %+v", region)
	}
	if region := tree.getLabelRegion(-1); region == nil {
		t.Error("getLabelRegion(-1) = nil")
	} else if region.Y != -1 || region.X != 4 || region.Width != 1 {
		// Python indexes _tree_lines with the negative line but keeps the
		// negative value in the returned Region's Y coordinate.
		t.Errorf("getLabelRegion(-1) = %+v", region)
	}
	if tree.getLabelRegion(99) != nil || tree.getLabelRegion(-99) != nil {
		t.Error("out-of-range getLabelRegion should be nil")
	}

	// Without the root the guide width of top-level nodes is zero.
	if err := tree.SetShowRoot(false); err != nil {
		t.Fatalf("SetShowRoot(false): %v", err)
	}
	lines = tree.treeLines()
	if len(lines) != 3 {
		t.Fatalf("lines without root = %d, want 3", len(lines))
	}
	if region := tree.getLabelRegion(0); region == nil || region.X != 0 {
		t.Errorf("getLabelRegion(0) without root = %+v", region)
	}
	if region := tree.getLabelRegion(1); region == nil || region.X != 4 {
		t.Errorf("getLabelRegion(1) without root = %+v", region)
	}
	if region := tree.getLabelRegion(2); region == nil || region.X != 0 {
		t.Errorf("getLabelRegion(2) without root = %+v", region)
	}
}

func TestTreeGuideChars(t *testing.T) {
	// TreeLines table matches Python's Tree.LINES.
	wantLines := map[string][4]string{
		"default": {"  ", "│ ", "└─", "├─"},
		"bold":    {"  ", "┃ ", "┗━", "┣━"},
		"double":  {"  ", "║ ", "╚═", "╠═"},
	}
	for name, want := range wantLines {
		if got, ok := TreeLines[name]; !ok || got != want {
			t.Errorf("TreeLines[%q] = %v, want %v", name, got, want)
		}
	}
	if got := treeGuideLines("unknown"); got != TreeLines["default"] {
		t.Errorf("treeGuideLines(unknown) = %v, want default", got)
	}
	if got := treeGuideLines("bold"); got != TreeLines["bold"] {
		t.Errorf("treeGuideLines(bold) = %v", got)
	}
	if !TreeToggleStyle.Meta["toggle"].(bool) {
		t.Error("TreeToggleStyle should have toggle meta")
	}

	tree := NewTree("Root", nil)
	tree.PostMount()
	plain := richstyle.Style{}

	bold := true
	underline2 := true
	tests := []struct {
		name       string
		guideDepth int
		showGuides bool
		style      richstyle.Style
		hidden     bool
		want       [4]string
	}{
		{"depth 4 default", 4, true, plain, false, [4]string{"    ", "│   ", "└── ", "├── "}},
		{"depth 2 default", 2, true, plain, false, [4]string{"  ", "│ ", "└ ", "├ "}},
		{"depth 3 default", 3, true, plain, false, [4]string{"   ", "│  ", "└─ ", "├─ "}},
		{"depth 10 default", 10, true, plain, false, [4]string{
			"          ", "│         ", "└──────── ", "├──────── ",
		}},
		{"hidden", 4, true, plain, true, [4]string{"    ", "    ", "    ", "    "}},
		{"guides disabled", 4, false, plain, false, [4]string{"    ", "    ", "    ", "    "}},
		{"bold", 4, true, richstyle.Style{Bold: &bold}, false, [4]string{"    ", "┃   ", "┗━━ ", "┣━━ "}},
		{"double", 4, true, richstyle.Style{Underline2: &underline2}, false, [4]string{"    ", "║   ", "╚══ ", "╠══ "}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := tree.SetGuideDepth(test.guideDepth); err != nil {
				t.Fatalf("SetGuideDepth: %v", err)
			}
			if err := tree.SetShowGuides(test.showGuides); err != nil {
				t.Fatalf("SetShowGuides: %v", err)
			}
			if got := tree.treeGuideChars(test.style, test.hidden); got != test.want {
				t.Errorf("treeGuideChars = %q, want %q", got, test.want)
			}
		})
	}
}

func TestTreeDirectEvents(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.AddLeaf("B", nil)
	tree.Root.Expand()
	a.Expand()
	tree.LastLine()
	wtDrainQueue(tree)

	move := func(meta map[string]any) {
		var style *richstyle.Style
		if meta != nil {
			s := richstyle.StyleFromMeta(meta)
			style = &s
		}
		tree.OnMouseMove(NewMouseMove(tree, 0, 0, 0, 0, 0, false, false, false, nil, nil, style))
	}

	move(map[string]any{"line": 2, "node": 1})
	if tree.HoverLine() != 2 || !aa.hover || a.hover {
		t.Errorf("OnMouseMove line=2: hover=%d aa=%v a=%v", tree.HoverLine(), aa.hover, a.hover)
	}
	move(map[string]any{"line": float64(1), "node": 1})
	if tree.HoverLine() != 1 || !a.hover || aa.hover {
		t.Errorf("OnMouseMove float line: hover=%d a=%v aa=%v", tree.HoverLine(), a.hover, aa.hover)
	}
	move(map[string]any{"line": NodeID(3), "node": 3})
	if tree.HoverLine() != 3 || !b.hover || a.hover {
		t.Errorf("OnMouseMove NodeID line: hover=%d b=%v a=%v", tree.HoverLine(), b.hover, a.hover)
	}
	move(map[string]any{"node": 1})
	if tree.HoverLine() != -1 || b.hover {
		t.Errorf("OnMouseMove without line: hover=%d b=%v", tree.HoverLine(), b.hover)
	}
	move(map[string]any{"line": 1})
	tree.OnMouseMove(nil)
	if tree.HoverLine() != -1 || a.hover {
		t.Errorf("OnMouseMove(nil): hover=%d a=%v", tree.HoverLine(), a.hover)
	}
	move(map[string]any{"line": 1})
	tree.OnLeave(nil)
	if tree.HoverLine() != -1 || a.hover {
		t.Errorf("OnLeave: hover=%d a=%v", tree.HoverLine(), a.hover)
	}

	// Nil click and clicks without a line are ignored.
	tree.OnClick(nil)
	click := func(meta map[string]any) {
		var style *richstyle.Style
		if meta != nil {
			s := richstyle.StyleFromMeta(meta)
			style = &s
		}
		tree.OnClick(NewClick(tree, 0, 0, 0, 0, 0, false, false, false, nil, nil, style))
	}
	click(nil)
	click(map[string]any{"node": 1})
	click(map[string]any{"line": 99, "toggle": true})
	if a.IsExpanded() == false || tree.CursorLine() != 0 {
		t.Error("clicks without valid line/toggle should not change state")
	}

	// Clicking the toggle of A collapses it.
	click(map[string]any{"line": 1, "node": 1, "toggle": true})
	if a.IsExpanded() {
		t.Error("toggle click on A should collapse it")
	}
	queued := wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("toggle click queued %d messages, want 1", len(queued))
	}
	if collapsed, ok := queued[0].(*TreeNodeCollapsed); !ok || collapsed.Node != a {
		t.Errorf("toggle click message = %#v", queued[0])
	}
	// Clicking the toggle again expands it.
	click(map[string]any{"line": 1, "node": 1, "toggle": true})
	if !a.IsExpanded() {
		t.Error("second toggle click should expand A")
	}
	wtDrainQueue(tree)
	// Rebuild the lines so B's cached line number reflects the expanded tree.
	tree.LastLine()

	// Clicking the toggle of a leaf does nothing.
	leafLine := b.Line()
	if leafLine != 3 {
		t.Fatalf("leaf B line = %d, want 3", leafLine)
	}
	click(map[string]any{"line": leafLine, "node": int(b.ID()), "toggle": true})
	if b.IsExpanded() {
		t.Error("toggle click on leaf should not expand")
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("leaf toggle click posted %v", pending)
	}

	// Clicking a label moves the cursor. select_cursor is dispatched through
	// the app when the tree is mounted and focused (see the Pilot mouse test);
	// standalone, RunAction is a no-op so only the highlighted message is
	// posted.
	click(map[string]any{"line": 2, "node": 1})
	if tree.CursorLine() != 2 || tree.CursorNode() != aa {
		t.Errorf("label click: line=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 {
		t.Fatalf("label click queued %d messages, want 1", len(queued))
	}
	if highlighted, ok := queued[0].(*TreeNodeHighlighted); !ok || highlighted.Node != aa {
		t.Errorf("label click message = %#v", queued[0])
	}

	// OnResize grows the line cache (only when height exceeds the current
	// maximum) and invalidates.
	beforeUpdates := tree.updates
	tree.OnResize(NewResize(txgeom.Size{Width: 30, Height: 2048}, txgeom.Size{}, nil, nil))
	if tree.lineCache.MaxSize != 2048 {
		t.Errorf("lineCache.MaxSize = %d, want 2048", tree.lineCache.MaxSize)
	}
	if tree.updates != beforeUpdates+1 {
		t.Errorf("updates after OnResize = %d, want %d", tree.updates, beforeUpdates+1)
	}
	if tree.treeLinesCached != nil {
		t.Error("OnResize should clear cached lines")
	}
	beforeUpdates = tree.updates
	tree.OnResize(NewResize(txgeom.Size{Width: 30, Height: 10}, txgeom.Size{}, nil, nil))
	if tree.lineCache.MaxSize != 2048 {
		t.Errorf("OnResize smaller height shrank the cache to %d", tree.lineCache.MaxSize)
	}
	if tree.updates != beforeUpdates+1 {
		t.Errorf("OnResize small updates = %d, want %d", tree.updates, beforeUpdates+1)
	}
	beforeUpdates = tree.updates
	tree.OnResize(nil)
	if tree.updates != beforeUpdates+1 {
		t.Errorf("OnResize(nil) updates = %d, want %d", tree.updates, beforeUpdates+1)
	}

	// NotifyStyleUpdate invalidates.
	beforeUpdates = tree.updates
	tree.NotifyStyleUpdate()
	if tree.updates != beforeUpdates+1 {
		t.Errorf("NotifyStyleUpdate updates = %d, want %d", tree.updates, beforeUpdates+1)
	}
	if tree.treeLinesCached != nil {
		t.Error("NotifyStyleUpdate should clear cached lines")
	}

	// treeMetaInt / treeMetaBool conversions.
	intCases := []struct {
		value any
		want  int
		ok    bool
	}{
		{1, 1, true},
		{int64(2), 2, true},
		{float64(3), 3, true},
		{NodeID(4), 4, true},
		{uint(5), 5, true},
		{"6", 0, false},
		{nil, 0, false},
	}
	for _, test := range intCases {
		got, ok := treeMetaInt(map[string]any{"line": test.value}, "line")
		if got != test.want || ok != test.ok {
			t.Errorf("treeMetaInt(%#v) = %d, %v; want %d, %v", test.value, got, ok, test.want, test.ok)
		}
	}
	if got, ok := treeMetaInt(nil, "line"); got != 0 || ok {
		t.Errorf("treeMetaInt(nil) = %d, %v", got, ok)
	}
	boolCases := []struct {
		value any
		want  bool
	}{
		{true, true},
		{false, false},
		{1, true},
		{0, false},
		{float64(1), true},
		{"x", true},
		{nil, false},
	}
	for _, test := range boolCases {
		if got := treeMetaBool(map[string]any{"toggle": test.value}, "toggle"); got != test.want {
			t.Errorf("treeMetaBool(%#v) = %v, want %v", test.value, got, test.want)
		}
	}
	if treeMetaBool(nil, "toggle") {
		t.Error("treeMetaBool(nil) = true")
	}
}

// ---------------------------------------------------------------------------
// Subclass overrides
// ---------------------------------------------------------------------------

type wtSubTree struct {
	Tree

	mu    sync.Mutex
	calls []string
}

func newWTSubTree() *wtSubTree {
	sub := &wtSubTree{}
	sub.InitTree(sub, "Root", nil)
	return sub
}

func (t *wtSubTree) record(call string) {
	t.mu.Lock()
	t.calls = append(t.calls, call)
	t.mu.Unlock()
}

func (t *wtSubTree) takeCalls() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := append([]string(nil), t.calls...)
	t.calls = nil
	return out
}

func (t *wtSubTree) ProcessLabel(label any) *richcore.Text {
	t.record("ProcessLabel")
	plain := ""
	switch value := label.(type) {
	case string:
		plain = value
	case *richcore.Text:
		plain = value.Plain()
	case richcore.Text:
		plain = value.Plain()
	}
	return richcore.NewText("P[" + plain + "]")
}

func (t *wtSubTree) RenderLabel(node *TreeNode, baseStyle, style richstyle.Style) *richcore.Text {
	t.record("RenderLabel")
	return richcore.NewText("R:" + node.Label().Plain())
}

func (t *wtSubTree) GetLabelWidth(node *TreeNode) int {
	t.record("GetLabelWidth")
	return 99
}

func (t *wtSubTree) ValidateCursorLine(value int) int {
	t.record(fmt.Sprintf("ValidateCursorLine(%d)", value))
	if value < 0 {
		return 0
	}
	return value
}

func (t *wtSubTree) ValidateGuideDepth(value int) int {
	t.record(fmt.Sprintf("ValidateGuideDepth(%d)", value))
	return t.Tree.ValidateGuideDepth(value)
}

func (t *wtSubTree) WatchCursorLine(previousLine, line int) {
	t.record(fmt.Sprintf("WatchCursorLine(%d,%d)", previousLine, line))
	t.Tree.WatchCursorLine(previousLine, line)
}

func (t *wtSubTree) WatchShowRoot(showRoot bool) {
	t.record(fmt.Sprintf("WatchShowRoot(%v)", showRoot))
	t.Tree.WatchShowRoot(showRoot)
}

func (t *wtSubTree) WatchGuideDepth(guideDepth int) {
	t.record(fmt.Sprintf("WatchGuideDepth(%d)", guideDepth))
	t.Tree.WatchGuideDepth(guideDepth)
}

func (t *wtSubTree) WatchHoverLine(previousHoverLine, hoverLine int) {
	t.record(fmt.Sprintf("WatchHoverLine(%d,%d)", previousHoverLine, hoverLine))
	t.Tree.WatchHoverLine(previousHoverLine, hoverLine)
}

func TestTreeSubclassOverrides(t *testing.T) {
	sub := newWTSubTree()
	// ProcessLabel is called twice for the root (TreeNode.__init__ processes
	// the label again, matching Python).
	if got := sub.takeCalls(); !slices.Equal(got, []string{"ProcessLabel", "ProcessLabel"}) {
		t.Errorf("calls after InitTree = %v", got)
	}
	if got := sub.Root.Label().Plain(); got != "P[P[Root]]" {
		t.Errorf("root label = %q, want P[P[Root]]", got)
	}

	sub.PostMount()
	wantPostMount := []string{
		"WatchShowRoot(true)",
		"WatchCursorLine(-1,-1)",
		"ValidateCursorLine(-1)",
		"WatchCursorLine(-1,0)",
		"GetLabelWidth",
		"WatchHoverLine(-1,-1)",
	}
	if got := sub.takeCalls(); !slices.Equal(got, wantPostMount) {
		t.Errorf("calls after PostMount =\n  %v\nwant\n  %v", got, wantPostMount)
	}
	if sub.CursorLine() != 0 {
		t.Errorf("cursor line after PostMount = %d", sub.CursorLine())
	}

	child := sub.Root.Add("child", nil)
	if got := sub.takeCalls(); !slices.Equal(got, []string{"ProcessLabel", "ProcessLabel"}) {
		t.Errorf("calls after Add = %v", got)
	}
	if got := child.Label().Plain(); got != "P[P[child]]" {
		t.Errorf("child label = %q", got)
	}

	// Expand does not call overrides.
	sub.Root.Expand()
	if got := sub.takeCalls(); len(got) != 0 {
		t.Errorf("calls after Expand = %v", got)
	}

	// ValidateGuideDepth and WatchGuideDepth are dispatched.
	if err := sub.SetGuideDepth(6); err != nil {
		t.Fatalf("SetGuideDepth: %v", err)
	}
	if got := sub.takeCalls(); !slices.Equal(got, []string{"ValidateGuideDepth(6)", "WatchGuideDepth(6)"}) {
		t.Errorf("calls after SetGuideDepth = %v", got)
	}
	if sub.GuideDepth() != 6 {
		t.Errorf("GuideDepth = %d, want 6", sub.GuideDepth())
	}

	// WatchHoverLine is dispatched (and building lines calls GetLabelWidth and
	// the cursor fixup dispatches Validate/WatchCursorLine).
	if err := sub.SetHoverLine(1); err != nil {
		t.Fatalf("SetHoverLine: %v", err)
	}
	calls := sub.takeCalls()
	if len(calls) == 0 || calls[0] != "WatchHoverLine(-1,1)" {
		t.Errorf("calls after SetHoverLine = %v", calls)
	}
	if !slices.Contains(calls, "GetLabelWidth") || !slices.Contains(calls, "WatchCursorLine(0,0)") {
		t.Errorf("calls after SetHoverLine missing build/cursor fixup: %v", calls)
	}

	// SetShowRoot dispatches WatchShowRoot.
	if err := sub.SetShowRoot(false); err != nil {
		t.Fatalf("SetShowRoot: %v", err)
	}
	calls = sub.takeCalls()
	if len(calls) == 0 || calls[0] != "WatchShowRoot(false)" {
		t.Errorf("calls after SetShowRoot = %v", calls)
	}
	if !slices.Contains(calls, "ValidateCursorLine(-1)") {
		t.Errorf("calls after SetShowRoot missing ValidateCursorLine: %v", calls)
	}

	// GetLabelWidth override controls the virtual size.
	if got := sub.GetLabelWidth(sub.Root); got != 99 {
		t.Errorf("GetLabelWidth override = %d, want 99", got)
	}
	if got := sub.takeCalls(); len(got) != 1 || got[0] != "GetLabelWidth" {
		t.Errorf("calls after GetLabelWidth = %v", got)
	}
	lines := sub.treeLines()
	if len(lines) != 1 {
		t.Fatalf("lines without root = %d, want 1", len(lines))
	}
	if vs := sub.VirtualSize(); vs.Width != 99 || vs.Height != 1 {
		t.Errorf("virtual size = %v, want width 99 height 1", vs)
	}
}

type wtSubApp struct {
	App
	tree *wtSubTree
}

func (a *wtSubApp) Compose() []any {
	sub := newWTSubTree()
	sub.Root.Add("child", nil)
	sub.Root.Expand()
	a.tree = sub
	return []any{sub}
}

func TestTreeSubclassRendering(t *testing.T) {
	app := &wtSubApp{}
	app.Init(app)
	var dump wtOracleScenario
	err := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		treePump(t, pilot, func() {
			dump = wtRenderDump(&app.tree.Tree)
		})
		return nil
	}, WithRunTestSize(40, 5))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if dump.CursorLine != 0 {
		t.Errorf("cursor line = %d, want 0", dump.CursorLine)
	}
	if dump.VirtualSize != [2]int{103, 2} {
		// GetLabelWidth override returns 99; the child's label adds a 4-cell
		// guide, giving a virtual width of 103.
		t.Errorf("virtual size = %v, want [103 2]", dump.VirtualSize)
	}
	if len(dump.Lines) != 5 {
		t.Fatalf("rendered lines = %d, want 5", len(dump.Lines))
	}
	texts := make([]string, len(dump.Lines))
	for index, segments := range dump.Lines {
		var builder strings.Builder
		for _, segment := range segments {
			builder.WriteString(segment.Text)
		}
		texts[index] = builder.String()
	}
	wantTexts := []string{
		"R:P[P[Root]]" + strings.Repeat(" ", 28),
		"└── R:P[P[child]]" + strings.Repeat(" ", 23),
		strings.Repeat(" ", 40),
		strings.Repeat(" ", 40),
		strings.Repeat(" ", 40),
	}
	if !slices.Equal(texts, wantTexts) {
		t.Errorf("rendered texts =\n%q\nwant\n%q", texts, wantTexts)
	}
	// RenderLabel and GetLabelWidth overrides were used by the build/render.
	calls := app.tree.takeCalls()
	if !slices.Contains(calls, "RenderLabel") {
		t.Errorf("RenderLabel override was not called: %v", calls)
	}
	if !slices.Contains(calls, "GetLabelWidth") {
		t.Errorf("GetLabelWidth override was not called: %v", calls)
	}
}

// ---------------------------------------------------------------------------
// AddJSON
// ---------------------------------------------------------------------------

type wtNodeRow struct {
	depth       int
	id          NodeID
	plain       string
	spans       []string
	allowExpand bool
}

func wtDumpNodeRows(node *TreeNode, depth int) []wtNodeRow {
	spans := make([]string, 0, len(node.Label().Spans()))
	for _, span := range node.Label().Spans() {
		spans = append(spans, fmt.Sprintf("(%d,%d,%v)", span.Start, span.End, span.Style))
	}
	rows := make([]wtNodeRow, 0, 1+len(node.Children()))
	rows = append(rows, wtNodeRow{
		depth:       depth,
		id:          node.ID(),
		plain:       node.Label().Plain(),
		spans:       spans,
		allowExpand: node.AllowExpand(),
	})
	for _, child := range node.Children() {
		rows = append(rows, wtDumpNodeRows(child, depth+1)...)
	}
	return rows
}

func wtCompareRows(t *testing.T, got, want []wtNodeRow) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("row count = %d, want %d\ngot:  %+v\nwant: %+v", len(got), len(want), got, want)
	}
	for index := range want {
		g, w := got[index], want[index]
		if g.depth != w.depth || g.id != w.id || g.plain != w.plain || g.allowExpand != w.allowExpand || !slices.Equal(g.spans, w.spans) {
			t.Errorf("row %d mismatch:\n  got:  %+v\n  want: %+v", index, g, w)
		}
	}
}

const wtJSONSample = `{"count": 1, "items": ["a", true, null, 2.5], "nested": {"k": {"deep": "v"}}, "flag": false, "text": "hello\nworld"}`

func TestTreeAddJSONRaw(t *testing.T) {
	want := []wtNodeRow{
		{0, 0, "{} ", nil, true},
		{1, 1, "count=1", []string{"(0,5,bold)", "(6,7,repr.number)"}, false},
		{1, 2, "[] items", nil, true},
		{2, 3, "0='a'", []string{"(0,1,bold)", "(2,5,repr.str)"}, false},
		{2, 4, "1=True", []string{"(0,1,bold)", "(2,6,repr.bool_true)"}, false},
		{2, 5, "2=None", []string{"(0,1,bold)", "(2,6,repr.none)"}, false},
		{2, 6, "3=2.5", []string{"(0,1,bold)", "(2,5,repr.number)"}, false},
		{1, 7, "{} nested", nil, true},
		{2, 8, "{} k", nil, true},
		{3, 9, "deep='v'", []string{"(0,4,bold)", "(5,8,repr.str)"}, false},
		{1, 10, "flag=False", []string{"(0,4,bold)", "(5,10,repr.bool_false)"}, false},
		{1, 11, `text='hello\nworld'`, []string{"(0,4,bold)", "(5,19,repr.str)"}, false},
	}

	tests := []struct {
		name  string
		input func() any
	}{
		{"json.RawMessage", func() any { return json.RawMessage(wtJSONSample) }},
		{"bytes", func() any { return []byte(wtJSONSample) }},
		{"decoded map", func() any {
			// UseNumber preserves integer literals as json.Number so the
			// labels match Python's json.loads output.
			decoder := json.NewDecoder(strings.NewReader(wtJSONSample))
			decoder.UseNumber()
			var decoded map[string]any
			if err := decoder.Decode(&decoded); err != nil {
				t.Fatalf("decode: %v", err)
			}
			return decoded
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tree := NewTree("Root", nil)
			tree.AddJSON(test.input())
			rows := wtDumpNodeRows(tree.Root, 0)
			if test.name == "decoded map" {
				// Go maps do not preserve key order; check the rows as a set
				// of labels by sorting by plain text after the root.
				if len(rows) != len(want) {
					t.Fatalf("row count = %d, want %d", len(rows), len(want))
				}
				gotPlains := make([]string, 0, len(rows))
				wantPlains := make([]string, 0, len(want))
				for index := range rows {
					gotPlains = append(gotPlains, rows[index].plain)
					wantPlains = append(wantPlains, want[index].plain)
				}
				sort.Strings(gotPlains)
				sort.Strings(wantPlains)
				if !slices.Equal(gotPlains, wantPlains) {
					t.Errorf("map labels = %v, want %v", gotPlains, wantPlains)
				}
				// The root label and allow_expand flags are still checked.
				if rows[0].plain != "{} " || !rows[0].allowExpand || rows[0].id != 0 {
					t.Errorf("root row = %+v", rows[0])
				}
				return
			}
			wtCompareRows(t, rows, want)
			if len(tree.treeNodes) != len(want) {
				t.Errorf("treeNodes size = %d, want %d", len(tree.treeNodes), len(want))
			}
			if tree.Root.IsExpanded() {
				t.Error("AddJSON should not expand the root")
			}
			// Every node has nil data.
			for _, child := range tree.Root.Children() {
				if child.Data != nil {
					t.Errorf("node %s data = %v, want nil", child.Label().Plain(), child.Data)
				}
			}
		})
	}

	// AddJson is an alias of AddJSON.
	tree := NewTree("Root", nil)
	tree.AddJson(json.RawMessage(wtJSONSample))
	wtCompareRows(t, wtDumpNodeRows(tree.Root, 0), want)

	// Invalid raw JSON panics.
	for _, bad := range []any{json.RawMessage(`{bad`), []byte(`[1,`)} {
		if recovered := wtRecover(func() { NewTree("Root", nil).AddJSON(bad) }); recovered == nil {
			t.Errorf("AddJSON(%#v) did not panic", bad)
		}
	}
}

func TestTreeAddJSONNodeAndMaps(t *testing.T) {
	// Adding JSON to a specific node replaces its label and adds children.
	tree := NewTree("Root", nil)
	container := tree.Root.Add("Container", nil)
	tree.AddJSON(map[string]any{"x": []any{1, 2}}, container)
	want := []wtNodeRow{
		{0, 1, "{} ", nil, true},
		{1, 2, "[] x", nil, true},
		{2, 3, "0=1", []string{"(0,1,bold)", "(2,3,repr.number)"}, false},
		{2, 4, "1=2", []string{"(0,1,bold)", "(2,3,repr.number)"}, false},
	}
	wtCompareRows(t, wtDumpNodeRows(container, 0), want)
	if got := tree.Root.Label().Plain(); got != "Root" {
		t.Errorf("root label changed to %q", got)
	}
	if container.IsExpanded() {
		t.Error("container should not be expanded by AddJSON")
	}

	// Explicit nil node targets the root.
	tree2 := NewTree("Root", nil)
	tree2.AddJSON(map[string]any{"a": 1}, nil)
	wtCompareRows(t, wtDumpNodeRows(tree2.Root, 0), []wtNodeRow{
		{0, 0, "{} ", nil, true},
		{1, 1, "a=1", []string{"(0,1,bold)", "(2,3,repr.number)"}, false},
	})

	// Map keys are sorted (Go map iteration order is random).
	tree3 := NewTree("Root", nil)
	tree3.AddJSON(map[string]any{"zeta": 3, "alpha": 1, "mid": 2})
	wtCompareRows(t, wtDumpNodeRows(tree3.Root, 0), []wtNodeRow{
		{0, 0, "{} ", nil, true},
		{1, 1, "alpha=1", []string{"(0,5,bold)", "(6,7,repr.number)"}, false},
		{1, 2, "mid=2", []string{"(0,3,bold)", "(4,5,repr.number)"}, false},
		{1, 3, "zeta=3", []string{"(0,4,bold)", "(5,6,repr.number)"}, false},
	})

	// Scalar root values: Python uses Text(repr(data)) without a highlighter,
	// so there are no spans.
	scalarTree := NewTree("Root", nil)
	scalarTree.AddJSON(json.RawMessage(`"hi"`))
	wtCompareRows(t, wtDumpNodeRows(scalarTree.Root, 0), []wtNodeRow{
		{0, 0, "'hi'", nil, false},
	})
	boolTree := NewTree("Root", nil)
	boolTree.AddJSON(true)
	wtCompareRows(t, wtDumpNodeRows(boolTree.Root, 0), []wtNodeRow{
		{0, 0, "True", nil, false},
	})
	nullTree := NewTree("Root", nil)
	nullTree.AddJSON(nil)
	wtCompareRows(t, wtDumpNodeRows(nullTree.Root, 0), []wtNodeRow{
		{0, 0, "None", nil, false},
	})

	// List root values.
	listTree := NewTree("Root", nil)
	listTree.AddJSON(json.RawMessage(`[1, {"a": 2}]`))
	wtCompareRows(t, wtDumpNodeRows(listTree.Root, 0), []wtNodeRow{
		{0, 0, "[] ", nil, true},
		{1, 1, "0=1", []string{"(0,1,bold)", "(2,3,repr.number)"}, false},
		{1, 2, "{} 1", nil, true},
		{2, 3, "a=2", []string{"(0,1,bold)", "(2,3,repr.number)"}, false},
	})

	// Empty containers.
	emptyTree := NewTree("Root", nil)
	emptyTree.AddJSON(map[string]any{})
	wtCompareRows(t, wtDumpNodeRows(emptyTree.Root, 0), []wtNodeRow{
		{0, 0, "{} ", nil, true},
	})
	emptyListTree := NewTree("Root", nil)
	emptyListTree.AddJSON([]any{})
	wtCompareRows(t, wtDumpNodeRows(emptyListTree.Root, 0), []wtNodeRow{
		{0, 0, "[] ", nil, true},
	})
}

func TestTreeJSONHelpers(t *testing.T) {
	// treeJSONNumber.
	numberCases := []struct {
		in   string
		want any
	}{
		{"1", 1},
		{"-4", -4},
		{"2.5", 2.5},
		{"1e3", 1000.0},
		{"0.0", 0.0},
	}
	for _, test := range numberCases {
		got := treeJSONNumber(json.Number(test.in))
		if got != test.want {
			t.Errorf("treeJSONNumber(%q) = %#v, want %#v", test.in, got, test.want)
		}
	}
	if got := treeJSONNumber(json.Number("not-a-number")); got != "not-a-number" {
		t.Errorf("treeJSONNumber(invalid) = %#v", got)
	}

	// treeJSONRepr.
	reprCases := []struct {
		in   any
		want string
	}{
		{nil, "None"},
		{true, "True"},
		{false, "False"},
		{"hello", "'hello'"},
		{"hello\nworld", `'hello\nworld'`},
		{1, "1"},
		{int64(-3), "-3"},
		{uint8(7), "7"},
		{1.5, "1.5"},
		{float32(2.5), "2.5"},
		{json.Number("12"), "12"},
		{[]any{}, "[]"},
		{[]any{1, "a", true, nil}, "[1, 'a', True, None]"},
		{map[string]any{"a": 1}, "{'a': 1}"},
		{map[string]any{"b": []any{1, 2}, "a": nil}, "{'a': None, 'b': [1, 2]}"},
	}
	for _, test := range reprCases {
		if got := treeJSONRepr(test.in); got != test.want {
			t.Errorf("treeJSONRepr(%#v) = %q, want %q", test.in, got, test.want)
		}
	}

	// decodeTreeJSON preserves object key order.
	decoded, err := decodeTreeJSON([]byte(`{"b": 1, "a": {"d": 2, "c": [3, 4]}}`))
	if err != nil {
		t.Fatalf("decodeTreeJSON: %v", err)
	}
	if got := treeJSONRepr(decoded); got != "{'b': 1, 'a': {'d': 2, 'c': [3, 4]}}" {
		t.Errorf("decoded repr = %q", got)
	}
	if _, err := decodeTreeJSON([]byte(`{bad`)); err == nil {
		t.Error("decodeTreeJSON(invalid) returned nil error")
	}

	// treeJSONMapping.
	keys, values, ok := treeJSONMapping(map[string]any{"b": 2, "a": 1})
	if !ok || !slices.Equal(keys, []string{"a", "b"}) || values[0] != 1 || values[1] != 2 {
		t.Errorf("treeJSONMapping(map) = %v, %v, %v", keys, values, ok)
	}
	obj := &treeJSONObject{keys: []string{"z", "a"}, values: []any{1, 2}}
	keys, values, ok = treeJSONMapping(obj)
	if !ok || !slices.Equal(keys, []string{"z", "a"}) || values[0] != 1 || values[1] != 2 {
		t.Errorf("treeJSONMapping(ordered) = %v, %v, %v", keys, values, ok)
	}
	keys, values, ok = treeJSONMapping(map[int]string{2: "two", 1: "one"})
	if !ok || !slices.Equal(keys, []string{"1", "2"}) || values[0] != "one" || values[1] != "two" {
		t.Errorf("treeJSONMapping(int map) = %v, %v, %v", keys, values, ok)
	}
	if _, _, mapped := treeJSONMapping([]any{1}); mapped {
		t.Error("treeJSONMapping(slice) should be false")
	}
	if _, _, mapped := treeJSONMapping((*treeJSONObject)(nil)); mapped {
		t.Error("treeJSONMapping(nil object) should be false")
	}
	if _, _, mapped := treeJSONMapping(nil); mapped {
		t.Error("treeJSONMapping(nil) should be false")
	}

	// treeJSONSequence.
	items, ok := treeJSONSequence([]any{1, 2})
	if !ok || len(items) != 2 {
		t.Errorf("treeJSONSequence([]any) = %v, %v", items, ok)
	}
	items, ok = treeJSONSequence([]int{3, 4})
	if !ok || len(items) != 2 || items[0] != 3 {
		t.Errorf("treeJSONSequence([]int) = %v, %v", items, ok)
	}
	items, ok = treeJSONSequence([2]string{"a", "b"})
	if !ok || len(items) != 2 {
		t.Errorf("treeJSONSequence([2]string) = %v, %v", items, ok)
	}
	if _, ok := treeJSONSequence([]byte("hi")); ok {
		t.Error("treeJSONSequence([]byte) should be false")
	}
	if _, ok := treeJSONSequence("abc"); ok {
		t.Error("treeJSONSequence(string) should be false")
	}
	if _, ok := treeJSONSequence(nil); ok {
		t.Error("treeJSONSequence(nil) should be false")
	}
}

// ---------------------------------------------------------------------------
// App-level integration tests
// ---------------------------------------------------------------------------

// wtState is a snapshot of the tree's observable state.
type wtState struct {
	cursor       int
	node         NodeID
	hasNode      bool
	hover        int
	lines        []int
	expanded     []bool
	virtual      txgeom.Size
	offset       txgeom.Offset
	scrollHeight int
	focus        bool
}

// wtSnapshot reads tree state on the screen pump goroutine.
func wtSnapshot(t *testing.T, pilot *Pilot, tree *Tree) wtState {
	t.Helper()
	var state wtState
	treePump(t, pilot, func() {
		state.cursor = tree.CursorLine()
		if node := tree.CursorNode(); node != nil {
			state.node = node.ID()
			state.hasNode = true
		}
		state.hover = tree.HoverLine()
		for _, line := range tree.treeLines() {
			state.lines = append(state.lines, int(line.node().ID()))
			state.expanded = append(state.expanded, line.node().IsExpanded())
		}
		state.virtual = tree.VirtualSize()
		state.offset = tree.ScrollOffset()
		state.scrollHeight = tree.ScrollableContentRegion().Height
		state.focus = tree.HasFocus()
	})
	return state
}

// wtLineFlags formats lines as "id:true"/"id:false" strings.
func wtLineFlags(state wtState) []string {
	out := make([]string, len(state.lines))
	for index := range state.lines {
		out[index] = fmt.Sprintf("%d:%t", state.lines[index], state.expanded[index])
	}
	return out
}

func TestTreeAppComposeMessages(t *testing.T) {
	app := newTreeTestApp(func() *Tree {
		tree := NewTree("tree", nil)
		tree.Root.AddLeaf("leaf", nil)
		tree.Root.Expand()
		return tree
	}, nil)
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		leaf := tree.Root.Children()[0]

		if got := app.takeRecorded(); !slices.Equal(got, []string{"E:0", "H:0"}) {
			t.Errorf("initial messages = %v, want [E:0 H:0]", got)
		}
		state := wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 || !state.focus {
			t.Errorf("initial state: cursor=%d node=%d focus=%v", state.cursor, state.node, state.focus)
		}
		if got := wtLineFlags(state); !slices.Equal(got, []string{"0:true", "1:false"}) {
			t.Errorf("initial lines = %v", got)
		}

		// move_cursor posts NodeHighlighted.
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(leaf) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:1"}) {
			t.Errorf("move leaf messages = %v, want [H:1]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 1 || state.node != 1 {
			t.Errorf("after move leaf: cursor=%d node=%d", state.cursor, state.node)
		}

		// select_node posts NodeSelected; selecting the same node posts only
		// the selection.
		treePumpFrom(t, pilot, tree, func() { tree.SelectNode(leaf) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"S:1"}) {
			t.Errorf("select leaf messages = %v, want [S:1]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 1 || state.node != 1 {
			t.Errorf("after select leaf: cursor=%d node=%d", state.cursor, state.node)
		}

		// Selecting the root moves the cursor (H:0), selects it (S:0), and
		// auto_expand collapses it (C:0).
		treePumpFrom(t, pilot, tree, func() { tree.SelectNode(tree.Root) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:0", "S:0", "C:0"}) {
			t.Errorf("select root messages = %v, want [H:0 S:0 C:0]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("after select root: cursor=%d node=%d", state.cursor, state.node)
		}
		if got := wtLineFlags(state); !slices.Equal(got, []string{"0:false"}) {
			t.Errorf("lines after selecting root = %v, want [0:false]", got)
		}

		// move_cursor(None) from line 0 does not post a highlight.
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(nil) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("move nil from root messages = %v, want []", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("after move nil from root: cursor=%d node=%d", state.cursor, state.node)
		}

		// Re-expand the root and move to the leaf, then move_cursor(None)
		// moves back to line 0 and posts H:0.
		treePumpFrom(t, pilot, tree, func() { tree.Root.Expand() })
		wtPause(t, pilot)
		app.takeRecorded()
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(leaf) })
		wtPause(t, pilot)
		app.takeRecorded()
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(nil) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:0"}) {
			t.Errorf("move nil from leaf messages = %v, want [H:0]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("after move nil from leaf: cursor=%d node=%d", state.cursor, state.node)
		}

		// select_node(None) posts nothing.
		treePumpFrom(t, pilot, tree, func() { tree.SelectNode(nil) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("select nil messages = %v, want []", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("after select nil: cursor=%d node=%d", state.cursor, state.node)
		}

		// unselect sets cursor_line to -1 without changing cursor_node.
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(leaf) })
		wtPause(t, pilot)
		app.takeRecorded()
		treePumpFrom(t, pilot, tree, func() { tree.Unselect() })
		wtPause(t, pilot)
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("unselect messages = %v, want []", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != -1 || state.node != 1 {
			t.Errorf("after unselect: cursor=%d node=%d, want -1/1", state.cursor, state.node)
		}

		// Out-of-range line returns TreeIndexError and leaves the cursor.
		var moveErr error
		treePumpFrom(t, pilot, tree, func() { moveErr = tree.MoveCursorToLine(99) })
		wtPause(t, pilot)
		var indexErr *TreeIndexError
		if !errors.As(moveErr, &indexErr) || indexErr.Line != 99 {
			t.Errorf("MoveCursorToLine(99) error = %#v", moveErr)
		}
		if got, want := moveErr.Error(), "No line no. 99 in the tree"; got != want {
			t.Errorf("MoveCursorToLine(99) message = %q, want %q", got, want)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != -1 || state.node != 1 {
			t.Errorf("after failed move: cursor=%d node=%d", state.cursor, state.node)
		}

		// move_cursor_to_line(-1) early-returns because cursor_line is already
		// -1 (Python quirk).
		treePumpFrom(t, pilot, tree, func() { moveErr = tree.MoveCursorToLine(-1) })
		wtPause(t, pilot)
		if moveErr != nil {
			t.Errorf("MoveCursorToLine(-1) error = %v", moveErr)
		}
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("MoveCursorToLine(-1) messages = %v, want []", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != -1 || state.node != 1 {
			t.Errorf("after MoveCursorToLine(-1): cursor=%d node=%d, want -1/1", state.cursor, state.node)
		}

		// Moving to line 1 now works and highlights the leaf.
		treePumpFrom(t, pilot, tree, func() { moveErr = tree.MoveCursorToLine(1) })
		wtPause(t, pilot)
		if moveErr != nil {
			t.Errorf("MoveCursorToLine(1) error = %v", moveErr)
		}
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:1"}) {
			t.Errorf("MoveCursorToLine(1) messages = %v, want [H:1]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 1 || state.node != 1 {
			t.Errorf("after MoveCursorToLine(1): cursor=%d node=%d", state.cursor, state.node)
		}

		// From unselect, moving to line 0 highlights the root.
		treePumpFrom(t, pilot, tree, func() { tree.Unselect() })
		wtPause(t, pilot)
		app.takeRecorded()
		treePumpFrom(t, pilot, tree, func() { moveErr = tree.MoveCursorToLine(0) })
		wtPause(t, pilot)
		if moveErr != nil {
			t.Errorf("MoveCursorToLine(0) error = %v", moveErr)
		}
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:0"}) {
			t.Errorf("MoveCursorToLine(0) messages = %v, want [H:0]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("after MoveCursorToLine(0): cursor=%d node=%d", state.cursor, state.node)
		}
	})
}

func TestTreeAppCursorUnselect(t *testing.T) {
	var a, aa, b *TreeNode
	app := newTreeTestApp(func() *Tree {
		return NewTree("Root", nil)
	}, func(app *treeTestApp) {
		tree := app.tree
		a = tree.Root.Add("A", nil)
		aa = a.Add("AA", nil)
		b = tree.Root.Add("B", nil)
		tree.Root.Expand()
		a.Expand()
		tree.Focus()
	})
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		app.takeRecorded()

		// move_cursor to B (line 3).
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(b) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:3"}) {
			t.Errorf("move b messages = %v, want [H:3]", got)
		}
		state := wtSnapshot(t, pilot, tree)
		if state.cursor != 3 || state.node != 3 {
			t.Errorf("move b: cursor=%d node=%d", state.cursor, state.node)
		}
		var aSelected, bSelected bool
		treePump(t, pilot, func() { aSelected, bSelected = a.selected, b.selected })
		if aSelected || !bSelected {
			t.Errorf("selection after move b: a=%v b=%v", aSelected, bSelected)
		}

		// unselect.
		treePumpFrom(t, pilot, tree, func() { tree.Unselect() })
		wtPause(t, pilot)
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("unselect messages = %v, want []", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != -1 || state.node != 3 {
			t.Errorf("unselect: cursor=%d node=%d, want -1/3", state.cursor, state.node)
		}
		treePump(t, pilot, func() { bSelected = b.selected })
		if !bSelected {
			t.Error("unselect should leave B selected")
		}

		// move_cursor(None) after unselect: -1 validates to 0, highlighting
		// the root.
		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(nil) })
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:0"}) {
			t.Errorf("move nil messages = %v, want [H:0]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("move nil: cursor=%d node=%d", state.cursor, state.node)
		}

		// Error and negative indexing.
		var moveErr error
		treePumpFrom(t, pilot, tree, func() { moveErr = tree.MoveCursorToLine(99) })
		wtPause(t, pilot)
		var indexErr *TreeIndexError
		if !errors.As(moveErr, &indexErr) || indexErr.Error() != "No line no. 99 in the tree" {
			t.Errorf("MoveCursorToLine(99) error = %#v", moveErr)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 {
			t.Errorf("after failed move: cursor=%d node=%d", state.cursor, state.node)
		}

		treePumpFrom(t, pilot, tree, func() { moveErr = tree.MoveCursorToLine(-1) })
		wtPause(t, pilot)
		if moveErr != nil {
			t.Errorf("MoveCursorToLine(-1) error = %v", moveErr)
		}
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:3"}) {
			t.Errorf("MoveCursorToLine(-1) messages = %v, want [H:3]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 3 || state.node != 3 {
			t.Errorf("MoveCursorToLine(-1): cursor=%d node=%d", state.cursor, state.node)
		}
		_ = aa
	})
}

func TestTreeAppMessagesTable(t *testing.T) {
	type messageCase struct {
		keys     []string
		recorded []string
		cursor   int
		node     NodeID
		lines    []string
	}
	collapsedLines := []string{"0:true", "1:false", "3:false"}
	expandedLines := []string{"0:true", "1:true", "2:false", "3:false"}
	cases := []struct {
		auto  bool
		cases []messageCase
	}{
		{true, []messageCase{
			{nil, nil, 0, 0, collapsedLines},
			{[]string{"enter"}, []string{"S:0", "C:0"}, 0, 0, []string{"0:false"}},
			{[]string{"space"}, []string{"C:0"}, 0, 0, []string{"0:false"}},
			{[]string{"down", "enter"}, []string{"H:1", "S:1", "E:1"}, 1, 1, expandedLines},
			{[]string{"down", "space"}, []string{"H:1", "E:1"}, 1, 1, expandedLines},
			{[]string{"enter", "down"}, []string{"S:0", "C:0"}, 0, 0, []string{"0:false"}},
		}},
		{false, []messageCase{
			{nil, nil, 0, 0, collapsedLines},
			{[]string{"enter"}, []string{"S:0"}, 0, 0, collapsedLines},
			{[]string{"space"}, []string{"C:0"}, 0, 0, []string{"0:false"}},
			{[]string{"down", "enter"}, []string{"H:1", "S:1"}, 1, 1, collapsedLines},
			{[]string{"down", "space"}, []string{"H:1", "E:1"}, 1, 1, expandedLines},
			{[]string{"enter", "down"}, []string{"S:0", "H:1"}, 1, 1, collapsedLines},
		}},
	}

	for _, group := range cases {
		auto := group.auto
		for _, test := range group.cases {
			name := fmt.Sprintf("auto=%v keys=%v", auto, test.keys)
			t.Run(name, func(t *testing.T) {
				app := newTreeTestApp(func() *Tree {
					return NewTree("Root", nil, WithTreeID("t"))
				}, func(app *treeTestApp) {
					tree := app.tree
					_ = tree.SetAutoExpand(auto)
					a := tree.Root.Add("A", nil)
					a.AddLeaf("A1", nil)
					tree.Root.AddLeaf("B", nil)
					tree.Root.Expand()
					tree.Focus()
				})
				wtRunApp(t, app, 30, func(pilot *Pilot) {
					// OnMount-built trees post E:0 and H:0 in an order that
					// depends on the mount scheduling; both messages are
					// always delivered.
					if got := wtSortedCopy(app.takeRecorded()); !slices.Equal(got, []string{"E:0", "H:0"}) {
						t.Errorf("initial messages = %v, want [E:0 H:0]", got)
					}
					for _, key := range test.keys {
						if err := pilot.Press(key); err != nil {
							t.Fatalf("Press(%q): %v", key, err)
						}
					}
					wtPause(t, pilot)
					if got := app.takeRecorded(); !slices.Equal(got, test.recorded) {
						t.Errorf("messages = %v, want %v", got, test.recorded)
					}
					state := wtSnapshot(t, pilot, app.tree)
					if state.cursor != test.cursor || state.node != test.node {
						t.Errorf("cursor=%d node=%d, want %d/%d", state.cursor, state.node, test.cursor, test.node)
					}
					if got := wtLineFlags(state); !slices.Equal(got, test.lines) {
						t.Errorf("lines = %v, want %v", got, test.lines)
					}
				})
			})
		}
	}
}

func TestTreeAppKeyNavigationTable(t *testing.T) {
	type navCase struct {
		keys     []string
		cursor   int
		node     NodeID
		recorded []string
		lines    []string
	}
	defaultLines := []string{"0:true", "1:true", "2:false", "3:false", "4:true", "5:false", "6:false"}
	rootCollapsed := []string{"0:false"}
	sequences := []navCase{
		{[]string{"down"}, 1, 1, []string{"H:1"}, defaultLines},
		{[]string{"down", "down", "down", "down"}, 4, 4, []string{"H:1", "H:2", "H:3", "H:4"}, defaultLines},
		{[]string{"down", "up"}, 0, 0, []string{"H:1", "H:0"}, defaultLines},
		{[]string{"down", "down", "down", "down", "down"}, 5, 5, []string{"H:1", "H:2", "H:3", "H:4", "H:5"}, defaultLines},
		{[]string{"up"}, 0, 0, nil, defaultLines},
		{[]string{"down", "shift+left"}, 0, 0, []string{"H:1", "H:0"}, defaultLines},
		{[]string{"down", "down", "shift+left"}, 1, 1, []string{"H:1", "H:2", "H:1"}, defaultLines},
		{[]string{"down", "down", "down", "down", "shift+left"}, 0, 0, []string{"H:1", "H:2", "H:3", "H:4", "H:0"}, defaultLines},
		{[]string{"down", "down", "down", "down", "down", "shift+left"}, 4, 4, []string{"H:1", "H:2", "H:3", "H:4", "H:5", "H:4"}, defaultLines},
		{[]string{"down", "down", "shift+right"}, 4, 4, []string{"H:1", "H:2", "H:4"}, defaultLines},
		{[]string{"down", "down", "down", "down", "shift+right"}, 0, 0, []string{"H:1", "H:2", "H:3", "H:4", "H:0"}, defaultLines},
		{[]string{"down", "down", "down", "down", "down", "shift+right"}, 6, 6, []string{"H:1", "H:2", "H:3", "H:4", "H:5", "H:6"}, defaultLines},
		{[]string{"down", "down", "down", "shift+up"}, 2, 2, []string{"H:1", "H:2", "H:3", "H:2"}, defaultLines},
		{[]string{"down", "down", "down", "shift+down"}, 4, 4, []string{"H:1", "H:2", "H:3", "H:4"}, defaultLines},
		{[]string{"down", "shift+space"}, 1, 1, []string{"H:1", "C:1", "C:4"}, []string{"0:true", "1:false", "4:false", "6:false"}},
		{[]string{"down", "down", "shift+space"}, 2, 2, []string{"H:1", "H:2"}, defaultLines},
		{[]string{"enter"}, 0, 0, []string{"S:0", "C:0"}, rootCollapsed},
		{[]string{"space"}, 0, 0, []string{"C:0"}, rootCollapsed},
		{[]string{"enter", "down"}, 0, 0, []string{"S:0", "C:0"}, rootCollapsed},
		{[]string{"end"}, 6, 6, []string{"H:6"}, defaultLines},
		{[]string{"home"}, 0, 0, nil, defaultLines},
		{[]string{"pagedown"}, 6, 6, []string{"H:6"}, defaultLines},
		{[]string{"pageup"}, 0, 0, nil, defaultLines},
	}

	for _, test := range sequences {
		name := strings.Join(test.keys, "+")
		t.Run(name, func(t *testing.T) {
			app := newTreeTestApp(func() *Tree {
				return NewTree("Root", nil, WithTreeID("t"))
			}, func(app *treeTestApp) {
				tree := app.tree
				a := tree.Root.Add("A", nil)
				a.AddLeaf("A1", nil)
				a.AddLeaf("A2", nil)
				b := tree.Root.Add("B", nil)
				b.AddLeaf("B1", nil)
				tree.Root.AddLeaf("C", nil)
				tree.Root.Expand()
				a.Expand()
				b.Expand()
				tree.Focus()
			})
			wtRunApp(t, app, 40, func(pilot *Pilot) {
				app.takeRecorded()
				for _, key := range test.keys {
					if err := pilot.Press(key); err != nil {
						t.Fatalf("Press(%q): %v", key, err)
					}
				}
				wtPause(t, pilot)
				if got := app.takeRecorded(); !slices.Equal(got, test.recorded) {
					t.Errorf("messages = %v, want %v", got, test.recorded)
				}
				state := wtSnapshot(t, pilot, app.tree)
				if state.cursor != test.cursor || state.node != test.node {
					t.Errorf("cursor=%d node=%d, want %d/%d", state.cursor, state.node, test.cursor, test.node)
				}
				if got := wtLineFlags(state); !slices.Equal(got, test.lines) {
					t.Errorf("lines = %v, want %v", got, test.lines)
				}
			})
		})
	}
}

func TestTreeAppMouse(t *testing.T) {
	var a *TreeNode
	app := newTreeTestApp(func() *Tree {
		return NewTree("Root", nil, WithTreeID("t"))
	}, func(app *treeTestApp) {
		tree := app.tree
		a = tree.Root.Add("A", nil)
		a.AddLeaf("A1", nil)
		a.AddLeaf("A2", nil)
		tree.Root.AddLeaf("B", nil)
		tree.Root.Expand()
		tree.Focus()
	})
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		if got := wtSortedCopy(app.takeRecorded()); !slices.Equal(got, []string{"E:0", "H:0"}) {
			t.Errorf("initial messages = %v", got)
		}

		// Hovering over line 1 sets hover_line but does not move the cursor.
		if _, err := pilot.HoverWidget(tree, WithMouseOffsetXY(6, 1)); err != nil {
			t.Fatalf("HoverWidget: %v", err)
		}
		wtPause(t, pilot)
		state := wtSnapshot(t, pilot, tree)
		if state.hover != 1 || state.cursor != 0 {
			t.Errorf("after hover: hover=%d cursor=%d, want 1/0", state.hover, state.cursor)
		}
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("hover messages = %v, want []", got)
		}

		// Clicking the toggle icon at (4,1) expands A without moving the
		// cursor.
		if _, err := pilot.Click(tree, WithMouseOffsetXY(4, 1)); err != nil {
			t.Fatalf("Click toggle: %v", err)
		}
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"E:1"}) {
			t.Errorf("toggle click messages = %v, want [E:1]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.hover != 1 {
			t.Errorf("after toggle click: cursor=%d hover=%d", state.cursor, state.hover)
		}
		var expanded bool
		treePump(t, pilot, func() { expanded = a.IsExpanded() })
		if !expanded {
			t.Error("A should be expanded after toggle click")
		}

		// Clicking the label of A1 (line 2, x=10) moves the cursor and selects
		// the node (highlighted + selected).
		if _, err := pilot.Click(tree, WithMouseOffsetXY(10, 2)); err != nil {
			t.Fatalf("Click label: %v", err)
		}
		wtPause(t, pilot)
		if got := app.takeRecorded(); !slices.Equal(got, []string{"H:2", "S:2"}) {
			t.Errorf("label click messages = %v, want [H:2 S:2]", got)
		}
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 2 || state.node != 2 || state.hover != 1 {
			t.Errorf("after label click: cursor=%d node=%d hover=%d", state.cursor, state.node, state.hover)
		}

		// Hovering over a blank line clears hover_line.
		app.takeRecorded()
		if _, err := pilot.HoverWidget(tree, WithMouseOffsetXY(0, 8)); err != nil {
			t.Fatalf("HoverWidget blank: %v", err)
		}
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.hover != -1 {
			t.Errorf("hover over blank line = %d, want -1", state.hover)
		}
		if got := app.takeRecorded(); len(got) != 0 {
			t.Errorf("hover blank messages = %v, want []", got)
		}
	})
}

func TestTreeAppShowRootCursor(t *testing.T) {
	app := newTreeTestApp(func() *Tree {
		return NewTree("Root", nil)
	}, func(app *treeTestApp) {
		tree := app.tree
		a := tree.Root.Add("A", nil)
		a.AddLeaf("A1", nil)
		tree.Root.Add("B", nil)
		tree.Root.Expand()
		tree.Focus()
	})
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		app.takeRecorded()
		b := tree.Root.Children()[1]

		state := wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 0 || !slices.Equal(wtLineFlags(state), []string{"0:true", "1:false", "3:false"}) {
			t.Errorf("initial: cursor=%d node=%d lines=%v", state.cursor, state.node, wtLineFlags(state))
		}

		treePumpFrom(t, pilot, tree, func() { _ = tree.SetShowRoot(false) })
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 1 || !slices.Equal(wtLineFlags(state), []string{"1:false", "3:false"}) {
			t.Errorf("show_root=false: cursor=%d node=%d lines=%v", state.cursor, state.node, wtLineFlags(state))
		}

		treePumpFrom(t, pilot, tree, func() { _ = tree.SetShowRoot(true) })
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 1 || state.node != 1 || !slices.Equal(wtLineFlags(state), []string{"0:true", "1:false", "3:false"}) {
			t.Errorf("show_root=true: cursor=%d node=%d lines=%v", state.cursor, state.node, wtLineFlags(state))
		}

		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(b) })
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 2 || state.node != 3 {
			t.Errorf("move b: cursor=%d node=%d, want 2/3", state.cursor, state.node)
		}

		treePumpFrom(t, pilot, tree, func() { _ = tree.SetShowRoot(false) })
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 0 || state.node != 1 || !slices.Equal(wtLineFlags(state), []string{"1:false", "3:false"}) {
			t.Errorf("show_root=false from b: cursor=%d node=%d lines=%v", state.cursor, state.node, wtLineFlags(state))
		}
	})
}

func TestTreeAppScroll(t *testing.T) {
	app := newTreeTestApp(func() *Tree {
		return NewTree("Root", nil, WithTreeID("t"))
	}, func(app *treeTestApp) {
		tree := app.tree
		for index := 0; index < 30; index++ {
			tree.Root.AddLeaf(fmt.Sprintf("Item %02d", index), nil)
		}
		tree.Root.Expand()
		tree.Focus()
	})
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		state := wtSnapshot(t, pilot, tree)
		if state.virtual != (txgeom.Size{Width: 11, Height: 31}) {
			t.Errorf("initial virtual size = %v, want 11x31", state.virtual)
		}
		if state.offset != (txgeom.Offset{X: 0, Y: 0}) || state.cursor != 0 || state.scrollHeight != 10 {
			t.Errorf("initial: offset=%v cursor=%d scrollHeight=%d", state.offset, state.cursor, state.scrollHeight)
		}

		keyCases := []struct {
			key    string
			cursor int
			offset int
		}{
			{"end", 30, 21},
			{"pageup", 21, 21},
			{"pagedown", 30, 21},
			{"home", 0, 0},
			{"down", 1, 0},
			{"up", 0, 0},
		}
		for _, test := range keyCases {
			if err := pilot.Press(test.key); err != nil {
				t.Fatalf("Press(%q): %v", test.key, err)
			}
			wtPause(t, pilot)
			state = wtSnapshot(t, pilot, tree)
			if state.cursor != test.cursor || state.offset.Y != test.offset || state.offset.X != 0 {
				t.Errorf("after %q: cursor=%d offset=%v, want %d/%d", test.key, state.cursor, state.offset, test.cursor, test.offset)
			}
		}

		treePumpFrom(t, pilot, tree, func() { tree.MoveCursor(tree.Root.Children()[20], false) })
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.cursor != 21 || state.offset.Y != 12 {
			t.Errorf("move cursor 20: cursor=%d offset=%v, want 21/12", state.cursor, state.offset)
		}

		treePumpFrom(t, pilot, tree, func() { tree.ScrollToNode(tree.Root.Children()[3], false) })
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.offset.Y != 4 || state.cursor != 21 {
			t.Errorf("scroll to node 3: cursor=%d offset=%v, want 21/4", state.cursor, state.offset)
		}

		treePumpFrom(t, pilot, tree, func() {
			_ = tree.SetCenterScroll(true)
			tree.ScrollToNode(tree.Root.Children()[15], false)
		})
		wtPause(t, pilot)
		state = wtSnapshot(t, pilot, tree)
		if state.offset.Y != 12 {
			t.Errorf("center scroll to node 15: offset=%v, want 12", state.offset)
		}
	})
}

func TestTreeAppRenderLineAndCache(t *testing.T) {
	var a *TreeNode
	app := newTreeTestApp(func() *Tree {
		return NewTree("Root", nil)
	}, func(app *treeTestApp) {
		tree := app.tree
		a = tree.Root.Add("A", nil)
		a.AddLeaf("A1", nil)
		tree.Root.AddLeaf("B", nil)
		tree.Root.Expand()
		a.Expand()
		tree.Focus()
	})
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		var (
			stats         [][3]int
			line0Text     string
			line0Again    string
			blankText     string
			fullTexts     []string
			cropTexts     []string
			missDelta     int
			cacheAfterAdd int
		)
		treePumpFrom(t, pilot, tree, func() {
			tree.clearLineCache()
			baseHits, baseMisses := tree.lineCache.Hits, tree.lineCache.Misses
			record := func() {
				stats = append(stats, [3]int{
					tree.lineCache.Len(),
					tree.lineCache.Hits - baseHits,
					tree.lineCache.Misses - baseMisses,
				})
			}
			record()
			line0Text = tree.RenderLine(0).Text()
			record()
			line0Again = tree.RenderLine(0).Text()
			record()
			blankText = tree.RenderLine(50).Text()
			record()

			full := tree.RenderLines(tree.Region())
			for _, strip := range full {
				fullTexts = append(fullTexts, strip.Text())
			}
			crop := tree.RenderLines(txgeom.Region{X: 2, Y: 0, Width: 5, Height: 2})
			for _, strip := range crop {
				cropTexts = append(cropTexts, strip.Text())
			}

			tree.MoveCursor(a.Children()[0])
			missesBefore := tree.lineCache.Misses
			_ = tree.RenderLine(0)
			missDelta = tree.lineCache.Misses - missesBefore

			tree.Root.AddLeaf("C", nil)
			cacheAfterAdd = tree.lineCache.Len()
		})

		wantStats := [][3]int{
			{0, 0, 0},
			{1, 0, 1},
			{1, 1, 1},
			{1, 1, 1},
		}
		if !slices.Equal(stats, wantStats) {
			t.Errorf("cache stats = %v, want %v", stats, wantStats)
		}
		if line0Text != "▼ Root                        " {
			t.Errorf("RenderLine(0) = %q", line0Text)
		}
		if line0Again != line0Text {
			t.Errorf("second RenderLine(0) = %q, want %q", line0Again, line0Text)
		}
		if blankText != strings.Repeat(" ", 30) {
			t.Errorf("RenderLine(50) = %q, want 30 spaces", blankText)
		}
		wantFull := []string{
			"▼ Root                        ",
			"├── ▼ A                       ",
			"│   └── A1                    ",
			"└── B                         ",
			"                              ",
			"                              ",
			"                              ",
			"                              ",
			"                              ",
			"                              ",
		}
		if !slices.Equal(fullTexts, wantFull) {
			t.Errorf("RenderLines texts =\n%q\nwant\n%q", fullTexts, wantFull)
		}
		if !slices.Equal(cropTexts, []string{"Root ", "─ ▼ A"}) {
			t.Errorf("cropped texts = %q, want [Root   ─ ▼ A]", cropTexts)
		}
		if missDelta != 1 {
			t.Errorf("RenderLine(0) after MoveCursor miss delta = %d, want 1", missDelta)
		}
		if cacheAfterAdd != 0 {
			t.Errorf("line cache after Add = %d entries, want 0", cacheAfterAdd)
		}
	})
}

func TestTreeAppResizeAndStyleUpdate(t *testing.T) {
	app := newTreeTestApp(func() *Tree {
		return NewTree("Root", nil)
	}, func(app *treeTestApp) {
		app.tree.Root.AddLeaf("A", nil)
		app.tree.Root.Expand()
		app.tree.Focus()
	})
	wtRunApp(t, app, 30, func(pilot *Pilot) {
		tree := app.tree
		var (
			resizeDelta   int
			resizeMaxSize int
			resizeLen     int
			notifyDelta   int
			notifyLen     int
		)
		treePumpFrom(t, pilot, tree, func() {
			tree.clearLineCache()
			before := tree.updates
			tree.OnResize(NewResize(txgeom.Size{Width: 30, Height: 2048}, txgeom.Size{}, nil, nil))
			resizeDelta = tree.updates - before
			resizeMaxSize = tree.lineCache.MaxSize
			resizeLen = tree.lineCache.Len()

			before = tree.updates
			tree.NotifyStyleUpdate()
			notifyDelta = tree.updates - before
			notifyLen = tree.lineCache.Len()
		})
		if resizeDelta != 1 {
			t.Errorf("OnResize updates delta = %d, want 1", resizeDelta)
		}
		if resizeMaxSize != 2048 {
			t.Errorf("OnResize lineCache.MaxSize = %d, want 2048", resizeMaxSize)
		}
		if resizeLen != 0 {
			t.Errorf("OnResize lineCache.Len() = %d, want 0", resizeLen)
		}
		if notifyDelta != 1 {
			t.Errorf("NotifyStyleUpdate updates delta = %d, want 1", notifyDelta)
		}
		if notifyLen != 0 {
			t.Errorf("NotifyStyleUpdate lineCache.Len() = %d, want 0", notifyLen)
		}
	})
}

func TestTreeConstructionOptions(t *testing.T) {
	tree := NewTree("Root", nil,
		WithTreeName("mytree"),
		WithTreeID("tid"),
		WithTreeClasses("foo bar"),
		WithTreeDisabled(true),
	)
	if got := tree.ID(); got != "tid" {
		t.Errorf("ID() = %q, want tid", got)
	}
	if got := tree.Name(); got != "mytree" {
		t.Errorf("Name() = %q, want mytree", got)
	}
	if !tree.HasClass("foo") || !tree.HasClass("bar") || tree.HasClass("baz") {
		t.Errorf("Classes() = %v", tree.Classes())
	}
	if !tree.Disabled() {
		t.Error("Disabled() = false, want true")
	}

	// WidgetOption values are accepted as well.
	tree2 := NewTree("Root", nil,
		WithID("wid"),
		WithName("wname"),
		WithClasses("c1 c2"),
		WithDisabled(false),
	)
	if tree2.ID() != "wid" || tree2.Name() != "wname" || !tree2.HasClass("c1") || !tree2.HasClass("c2") || tree2.Disabled() {
		t.Errorf("widget options not applied: id=%q name=%q classes=%v disabled=%v", tree2.ID(), tree2.Name(), tree2.Classes(), tree2.Disabled())
	}

	// Nil options are ignored.
	_ = NewTree("Root", nil, nil)

	// InitTree accepts TreeOption values for embedded trees.
	sub := &wtSubTree{}
	sub.InitTree(sub, "Root", nil, WithTreeID("sub"), WithTreeClasses("cls"))
	if sub.ID() != "sub" || !sub.HasClass("cls") {
		t.Errorf("InitTree options: id=%q classes=%v", sub.ID(), sub.Classes())
	}
}

// ---------------------------------------------------------------------------
// Action edge cases and refresh helpers
// ---------------------------------------------------------------------------

func TestTreeActionEdgeCases(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	a := tree.Root.Add("A", nil)
	aa := a.Add("AA", nil)
	b := tree.Root.Add("B", nil)
	leaf := tree.Root.AddLeaf("Leaf", nil)
	tree.Root.Expand()
	a.Expand()
	tree.LastLine()
	wtDrainQueue(tree)

	// Actions that require a cursor node do nothing when there is none.
	tree.cursorNode = nil
	_ = tree.cursorLineReactive.SetRaw(-1)
	tree.ActionCursorParent()
	tree.ActionCursorParentNextSibling()
	tree.ActionCursorPreviousSibling()
	tree.ActionCursorNextSibling()
	tree.ActionToggleExpandAll()
	if tree.CursorLine() != -1 || tree.CursorNode() != nil {
		t.Errorf("no-cursor actions changed state: cursor=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("no-cursor actions posted %v", pending)
	}

	// cursor_up with cursor -1 moves to the last line.
	tree.ActionCursorUp()
	if tree.CursorLine() != leaf.Line() || tree.CursorNode() != leaf {
		t.Errorf("ActionCursorUp from -1: cursor=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued := wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != leaf {
		t.Errorf("ActionCursorUp from -1 messages = %v", queued)
	}

	// cursor_down with cursor -1 moves to line 0.
	tree.cursorNode = nil
	_ = tree.cursorLineReactive.SetRaw(-1)
	tree.ActionCursorDown()
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("ActionCursorDown from -1: cursor=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != tree.Root {
		t.Errorf("ActionCursorDown from -1 messages = %v", queued)
	}

	// page_down / page_up with cursor -1 exercise their -1 branches (the
	// standalone tree has a zero-height scrollable region).
	tree.cursorNode = nil
	_ = tree.cursorLineReactive.SetRaw(-1)
	tree.ActionPageDown()
	if tree.CursorLine() != 0 {
		t.Errorf("ActionPageDown from -1: cursor=%d, want 0", tree.CursorLine())
	}
	wtDrainQueue(tree)
	tree.cursorNode = nil
	_ = tree.cursorLineReactive.SetRaw(-1)
	tree.ActionPageUp()
	if tree.CursorLine() != leaf.Line() {
		t.Errorf("ActionPageUp from -1: cursor=%d, want %d", tree.CursorLine(), leaf.Line())
	}
	wtDrainQueue(tree)

	// scroll_home / scroll_end.
	tree.ActionScrollHome()
	if tree.CursorLine() != 0 {
		t.Errorf("ActionScrollHome cursor = %d", tree.CursorLine())
	}
	tree.ActionScrollEnd()
	if tree.CursorLine() != leaf.Line() {
		t.Errorf("ActionScrollEnd cursor = %d, want %d", tree.CursorLine(), leaf.Line())
	}
	wtDrainQueue(tree)

	// Root cursor: parent and sibling navigation are no-ops.
	tree.MoveCursor(tree.Root)
	wtDrainQueue(tree)
	tree.ActionCursorParent()
	tree.ActionCursorParentNextSibling()
	tree.ActionCursorPreviousSibling()
	tree.ActionCursorNextSibling()
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("root navigation actions changed cursor: %d/%v", tree.CursorLine(), tree.CursorNode())
	}
	if pending := wtDrainQueue(tree); len(pending) != 0 {
		t.Errorf("root navigation actions posted %v", pending)
	}

	// Previous sibling on the first child moves to the parent.
	tree.MoveCursor(aa)
	wtDrainQueue(tree)
	tree.ActionCursorPreviousSibling()
	if tree.CursorNode() != a || tree.CursorLine() != a.Line() {
		t.Errorf("ActionCursorPreviousSibling on first child: cursor=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != a {
		t.Errorf("previous sibling messages = %v", queued)
	}

	// Next sibling on the last child moves to the parent's next sibling.
	tree.MoveCursor(aa)
	wtDrainQueue(tree)
	tree.ActionCursorNextSibling()
	if tree.CursorNode() != b || tree.CursorLine() != b.Line() {
		t.Errorf("ActionCursorNextSibling on last child: cursor=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	queued = wtDrainQueue(tree)
	if len(queued) != 1 || queued[0].(*TreeNodeHighlighted).Node != b {
		t.Errorf("next sibling messages = %v", queued)
	}

	// Parent's next sibling missing resets the cursor (clamped to 0).
	tree.MoveCursor(a)
	wtDrainQueue(tree)
	tree.ActionCursorParentNextSibling()
	if tree.CursorLine() != 0 || tree.CursorNode() != tree.Root {
		t.Errorf("ActionCursorParentNextSibling with no uncle: cursor=%d node=%v", tree.CursorLine(), tree.CursorNode())
	}
	wtDrainQueue(tree)

	// toggle_expand_all: with one expanded sibling it collapses all expandable
	// siblings (leaves are skipped); with all collapsed it expands them.
	tree.MoveCursor(a)
	wtDrainQueue(tree)
	tree.ActionToggleExpandAll()
	if a.IsExpanded() || b.IsExpanded() || leaf.IsExpanded() {
		t.Errorf("toggle_expand_all collapse: a=%v b=%v leaf=%v", a.IsExpanded(), b.IsExpanded(), leaf.IsExpanded())
	}
	queued = wtDrainQueue(tree)
	collapsedIDs := []NodeID{}
	for _, message := range queued {
		if collapsed, ok := message.(*TreeNodeCollapsed); ok {
			collapsedIDs = append(collapsedIDs, collapsed.Node.ID())
		}
	}
	if !slices.Equal(collapsedIDs, []NodeID{a.ID(), b.ID()}) {
		t.Errorf("toggle_expand_all collapsed nodes = %v, want [%d %d]", collapsedIDs, a.ID(), b.ID())
	}
	tree.ActionToggleExpandAll()
	if !a.IsExpanded() || !b.IsExpanded() || leaf.IsExpanded() {
		t.Errorf("toggle_expand_all expand: a=%v b=%v leaf=%v", a.IsExpanded(), b.IsExpanded(), leaf.IsExpanded())
	}
	queued = wtDrainQueue(tree)
	expandedIDs := []NodeID{}
	for _, message := range queued {
		if expanded, ok := message.(*TreeNodeExpanded); ok {
			expandedIDs = append(expandedIDs, expanded.Node.ID())
		}
	}
	if !slices.Equal(expandedIDs, []NodeID{a.ID(), b.ID()}) {
		t.Errorf("toggle_expand_all expanded nodes = %v, want [%d %d]", expandedIDs, a.ID(), b.ID())
	}

	// TreeNode.Refresh bumps the node's update counter.
	before := b.updates
	b.Refresh()
	if b.updates != before+1 {
		t.Errorf("Refresh() updates = %d, want %d", b.updates, before+1)
	}
	// Refresh helpers tolerate unknown lines and nil nodes.
	tree.refreshNodeLine(1)
	tree.refreshNodeLine(99)
	tree.refreshNodeLine(-1)
	tree.refreshNode(nil)
	tree.refreshNode(a)
	tree.refreshLine(0)
}

func TestTreeEmptyTreeWithoutRoot(t *testing.T) {
	tree := NewTree("Root", nil)
	tree.PostMount()
	if err := tree.SetShowRoot(false); err != nil {
		t.Fatalf("SetShowRoot(false): %v", err)
	}
	if got := len(tree.treeLines()); got != 0 {
		t.Errorf("lines = %d, want 0", got)
	}
	if got := tree.VirtualSize(); got != (txgeom.Size{}) {
		t.Errorf("virtual size = %v, want 0x0", got)
	}
	if got := tree.LastLine(); got != -1 {
		t.Errorf("LastLine() = %d, want -1", got)
	}
	if got := tree.CursorLine(); got != -1 {
		t.Errorf("CursorLine() = %d, want -1", got)
	}
	if got := tree.GetNodeAtLine(0); got != nil {
		t.Errorf("GetNodeAtLine(0) = %v, want nil", got)
	}
	if got := tree.getLabelRegion(0); got != nil {
		t.Errorf("getLabelRegion(0) = %v, want nil", got)
	}
}

type wtValueTree struct {
	Tree
}

func (t *wtValueTree) ProcessLabel(label any) richcore.Text {
	plain := fmt.Sprint(label)
	if text, ok := label.(*richcore.Text); ok {
		plain = text.Plain()
	}
	return *richcore.NewText("V:" + plain)
}

func (t *wtValueTree) RenderLabel(node *TreeNode, baseStyle, style richstyle.Style) richcore.Text {
	return *richcore.NewText("RV:" + node.Label().Plain())
}

func TestTreeValueReturningOverrides(t *testing.T) {
	sub := &wtValueTree{}
	sub.InitTree(sub, "Root", nil)
	if got := sub.Root.Label().Plain(); got != "V:V:Root" {
		t.Errorf("root label = %q, want V:V:Root", got)
	}
	child := sub.Root.Add("child", nil)
	if got := child.Label().Plain(); got != "V:V:child" {
		t.Errorf("child label = %q, want V:V:child", got)
	}
	// GetLabelWidth calls the RenderLabel override (which returns a rich.Text
	// value rather than a pointer) through callRenderLabel/treeTextResult.
	wantWidth := len("RV:V:V:Root")
	if got := sub.GetLabelWidth(sub.Root); got != wantWidth {
		t.Errorf("GetLabelWidth = %d, want %d", got, wantWidth)
	}
	rendered := sub.RenderLabel(sub.Root, richstyle.NullStyle(), richstyle.NullStyle())
	if got := rendered.Plain(); got != "RV:V:V:Root" {
		t.Errorf("RenderLabel plain = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Rendering snapshots and Python oracle comparison
// ---------------------------------------------------------------------------

// wtRenderScenarios lists the render scenarios in a stable order.
var wtRenderScenarios = []string{
	"base", "root_only", "noroot", "noguides", "depth2",
	"depth6", "hover", "selected_guides", "blur", "noroot_depth2",
}

func wtSegmentsText(segments []wtOracleSegment) string {
	var builder strings.Builder
	for _, segment := range segments {
		builder.WriteString(segment.Text)
	}
	return builder.String()
}

func TestTreeRenderSnapshots(t *testing.T) {
	dumps := make(map[string]wtOracleScenario, len(wtRenderScenarios))
	for _, name := range wtRenderScenarios {
		dump := wtRunRenderScenario(t, name)
		dumps[name] = dump

		expect := wtScenarioExpects[name]
		if dump.CursorLine != expect.cursorLine {
			t.Errorf("%s: cursor line = %d, want %d", name, dump.CursorLine, expect.cursorLine)
		}
		if dump.VirtualSize != expect.virtualSize {
			t.Errorf("%s: virtual size = %v, want %v", name, dump.VirtualSize, expect.virtualSize)
		}
		gotLines := make([]string, len(dump.Lines))
		for index, segments := range dump.Lines {
			gotLines[index] = wtSegmentsText(segments)
		}
		if wantLines := wtScenarioLines[name]; !slices.Equal(gotLines, wantLines) {
			t.Errorf("%s: rendered lines mismatch:\ngot:\n%q\nwant:\n%q", name, gotLines, wantLines)
		}
	}

	const (
		styleBase     = "#e0e0e0 on #272727"
		styleGuide    = "#4f4f4f on #272727"
		styleSelected = "bold #ddedf9 on #0178d4"
		styleBlurBase = "#e0e0e0 on #1e1e1e"
		styleBlurGuid = "#3e3e3e on #1e1e1e"
		styleHoverBg  = "#3c3c3c"
	)
	pad := func(count int) string { return strings.Repeat(" ", count) }
	equalLines := func(a, b [][]wtOracleSegment) bool {
		return slices.EqualFunc(a, b, slices.Equal)
	}

	// Full segment snapshot for the base scenario.
	baseLines := [][]wtOracleSegment{
		{
			wtSeg("▼ ", styleBase, "line=0,node=0,toggle=true"),
			wtSeg("Root", styleBase, "line=0,node=0"),
			wtSeg(pad(24), styleBase, "line=0"),
		},
		{
			wtSeg("├── ", styleGuide, "line=1"),
			wtSeg("▼ ", styleBase, "line=1,node=1,toggle=true"),
			wtSeg("Child 1", styleBase, "line=1,node=1"),
			wtSeg(pad(17), styleBase, "line=1"),
		},
		{
			wtSeg("│   ", styleGuide, "line=2"),
			wtSeg("├── ", styleGuide, "line=2"),
			wtSeg("Grand 1", styleBase, "line=2,node=2"),
			wtSeg(pad(15), styleBase, "line=2"),
		},
		{
			wtSeg("│   ", styleGuide, "line=3"),
			wtSeg("└── ", styleGuide, "line=3"),
			wtSeg("Grand 2", styleSelected, "line=3,node=3"),
			wtSeg(pad(15), styleBase, "line=3"),
		},
		{
			wtSeg("├── ", styleGuide, "line=4"),
			wtSeg("Child 2", styleBase, "line=4,node=4"),
			wtSeg(pad(19), styleBase, "line=4"),
		},
		{
			wtSeg("└── ", styleGuide, "line=5"),
			wtSeg("▼ ", styleBase, "line=5,node=5,toggle=true"),
			wtSeg("Child 3", styleBase, "line=5,node=5"),
			wtSeg(pad(17), styleBase, "line=5"),
		},
		{
			wtSeg("    ", styleGuide, "line=6"),
			wtSeg("└── ", styleGuide, "line=6"),
			wtSeg("▼ ", styleBase, "line=6,node=6,toggle=true"),
			wtSeg("Grand 3", styleBase, "line=6,node=6"),
			wtSeg(pad(13), styleBase, "line=6"),
		},
		{
			wtSeg("    ", styleGuide, "line=7"),
			wtSeg("    ", styleGuide, "line=7"),
			wtSeg("└── ", styleGuide, "line=7"),
			wtSeg("Great Grand", styleBase, "line=7,node=7"),
			wtSeg(pad(7), styleBase, "line=7"),
		},
		{wtSeg(pad(30), styleBase, "")},
		{wtSeg(pad(30), styleBase, "")},
	}
	if base := dumps["base"]; !equalLines(base.Lines, baseLines) {
		t.Errorf("base scenario segments mismatch:\ngot:\n%+v\nwant:\n%+v", base.Lines, baseLines)
	}

	// noguides renders identically to base because show_guides is not part of
	// the cache key (Python quirk): the cached strips are returned unchanged.
	if !equalLines(dumps["noguides"].Lines, dumps["base"].Lines) {
		t.Error("noguides should reuse the cached base strips (show_guides quirk)")
	}

	// hover: line 2 gets the highlight-line background.
	hoverLine2 := []wtOracleSegment{
		wtSeg("│   ", "#4f4f4f on "+styleHoverBg, "line=2"),
		wtSeg("├── ", "#4f4f4f on "+styleHoverBg, "line=2"),
		wtSeg("Grand 1", "#e0e0e0 on "+styleHoverBg, "line=2,node=2"),
		wtSeg(pad(15), "#e0e0e0 on "+styleHoverBg, "line=2"),
	}
	if got := dumps["hover"].Lines[2]; !slices.Equal(got, hoverLine2) {
		t.Errorf("hover line 2 mismatch:\ngot:  %+v\nwant: %+v", got, hoverLine2)
	}
	if got := dumps["hover"].Lines[3]; !slices.Equal(got, baseLines[3]) {
		t.Errorf("hover line 3 should be unchanged: %+v", got)
	}

	// selected_guides: the selected node's label is highlighted, and its
	// guides (terminator for the selected node and descendants' guide slots)
	// use the selected guide colour.
	wantSelectedLine6 := []wtOracleSegment{
		wtSeg("    ", styleGuide, "line=6"),
		wtSeg("└── ", styleGuide, "line=6"),
		wtSeg("▼ ", styleBase, "line=6,node=6,toggle=true"),
		wtSeg("Grand 3", styleSelected, "line=6,node=6"),
		wtSeg(pad(13), styleBase, "line=6"),
	}
	if got := dumps["selected_guides"].Lines[6]; !slices.Equal(got, wantSelectedLine6) {
		t.Errorf("selected_guides line 6 mismatch:\ngot:  %+v\nwant: %+v", got, wantSelectedLine6)
	}
	wantSelectedLine7 := []wtOracleSegment{
		wtSeg("    ", styleGuide, "line=7"),
		wtSeg("    ", styleGuide, "line=7"),
		wtSeg("└── ", "#0178d4 on #272727", "line=7"),
		wtSeg("Great Grand", styleBase, "line=7,node=7"),
		wtSeg(pad(7), styleBase, "line=7"),
	}
	if got := dumps["selected_guides"].Lines[7]; !slices.Equal(got, wantSelectedLine7) {
		t.Errorf("selected_guides line 7 mismatch:\ngot:  %+v\nwant: %+v", got, wantSelectedLine7)
	}

	// blur: blurred tree uses the blurred background and muted guides; the
	// selected label uses the blurred cursor background.
	wantBlurLine1 := []wtOracleSegment{
		wtSeg("├── ", styleBlurGuid, "line=1"),
		wtSeg("▼ ", styleBlurBase, "line=1,node=1,toggle=true"),
		wtSeg("Child 1", styleBlurBase, "line=1,node=1"),
		wtSeg(pad(17), styleBlurBase, "line=1"),
	}
	if got := dumps["blur"].Lines[1]; !slices.Equal(got, wantBlurLine1) {
		t.Errorf("blur line 1 mismatch:\ngot:  %+v\nwant: %+v", got, wantBlurLine1)
	}
	wantBlurLine6 := []wtOracleSegment{
		wtSeg("    ", styleBlurGuid, "line=6"),
		wtSeg("└── ", styleBlurGuid, "line=6"),
		wtSeg("▼ ", styleBlurBase, "line=6,node=6,toggle=true"),
		wtSeg("Grand 3", "#e0e0e0 on #153854", "line=6,node=6"),
		wtSeg(pad(13), styleBlurBase, "line=6"),
	}
	if got := dumps["blur"].Lines[6]; !slices.Equal(got, wantBlurLine6) {
		t.Errorf("blur line 6 mismatch:\ngot:  %+v\nwant: %+v", got, wantBlurLine6)
	}

	// depth6: guide strings are expanded to six cells.
	wantDepth6Line1 := []wtOracleSegment{
		wtSeg("├──── ", styleGuide, "line=1"),
		wtSeg("▼ ", styleBase, "line=1,node=1,toggle=true"),
		wtSeg("Child 1", styleBase, "line=1,node=1"),
		wtSeg(pad(15), styleBase, "line=1"),
	}
	if got := dumps["depth6"].Lines[1]; !slices.Equal(got, wantDepth6Line1) {
		t.Errorf("depth6 line 1 mismatch:\ngot:  %+v\nwant: %+v", got, wantDepth6Line1)
	}
	wantDepth6Line7 := []wtOracleSegment{
		wtSeg("      ", styleGuide, "line=7"),
		wtSeg("      ", styleGuide, "line=7"),
		wtSeg("└──── ", "#0178d4 on #272727", "line=7"),
		wtSeg("Great Grand", styleBase, "line=7,node=7"),
		wtSeg(" ", styleBase, "line=7"),
	}
	if got := dumps["depth6"].Lines[7]; !slices.Equal(got, wantDepth6Line7) {
		t.Errorf("depth6 line 7 mismatch:\ngot:  %+v\nwant: %+v", got, wantDepth6Line7)
	}

	// depth2: guide strings are two cells wide.
	wantDepth2Line1 := []wtOracleSegment{
		wtSeg("├ ", styleGuide, "line=1"),
		wtSeg("▼ ", styleBase, "line=1,node=1,toggle=true"),
		wtSeg("Child 1", styleBase, "line=1,node=1"),
		wtSeg(pad(19), styleBase, "line=1"),
	}
	if got := dumps["depth2"].Lines[1]; !slices.Equal(got, wantDepth2Line1) {
		t.Errorf("depth2 line 1 mismatch:\ngot:  %+v\nwant: %+v", got, wantDepth2Line1)
	}
	wantDepth2Line7 := []wtOracleSegment{
		wtSeg("  ", styleGuide, "line=7"),
		wtSeg("  ", styleGuide, "line=7"),
		wtSeg("└ ", styleGuide, "line=7"),
		wtSeg("Great Grand", styleBase, "line=7,node=7"),
		wtSeg(pad(13), styleBase, "line=7"),
	}
	if got := dumps["depth2"].Lines[7]; !slices.Equal(got, wantDepth2Line7) {
		t.Errorf("depth2 line 7 mismatch:\ngot:  %+v\nwant: %+v", got, wantDepth2Line7)
	}

	// root_only: the root is selected; its guides propagate the selected
	// colour to all descendants' guides.
	wantRootOnlyLine0 := []wtOracleSegment{
		wtSeg("▼ ", styleBase, "line=0,node=0,toggle=true"),
		wtSeg("Root", styleSelected, "line=0,node=0"),
		wtSeg(pad(24), styleBase, "line=0"),
	}
	if got := dumps["root_only"].Lines[0]; !slices.Equal(got, wantRootOnlyLine0) {
		t.Errorf("root_only line 0 mismatch:\ngot:  %+v\nwant: %+v", got, wantRootOnlyLine0)
	}
	if got := dumps["root_only"].Lines[1][0]; got != wtSeg("├── ", "#0178d4 on #272727", "line=1") {
		t.Errorf("root_only line 1 guide = %+v, want selected guide colour", got)
	}

	// noroot: line 0 is Child 1, selected.
	wantNorootLine0 := []wtOracleSegment{
		wtSeg("▼ ", styleBase, "line=0,node=1,toggle=true"),
		wtSeg("Child 1", styleSelected, "line=0,node=1"),
		wtSeg(pad(21), styleBase, "line=0"),
	}
	if got := dumps["noroot"].Lines[0]; !slices.Equal(got, wantNorootLine0) {
		t.Errorf("noroot line 0 mismatch:\ngot:  %+v\nwant: %+v", got, wantNorootLine0)
	}
}

// wtTreeRenderOracleScript is the Python oracle used by TestTreeRenderOracle.
// It builds the same tree and applies the same scenario actions as
// wtRunRenderScenario and dumps every strip segment (text, style, meta).
const wtTreeRenderOracleScript = `
import sys, types, importlib.metadata as md, json
_orig_version = md.version
def _version(name):
    if name == "textual":
        return "8.2.8"
    return _orig_version(name)
md.version = _version
platformdirs = types.ModuleType("platformdirs")
platformdirs.user_downloads_path = lambda: "/tmp"
sys.modules.setdefault("platformdirs", platformdirs)

import asyncio
from textual.app import App
from textual.widgets import Tree

class TreeApp(App[None]):
    def __init__(self):
        super().__init__()
        self.mytree = None
    def compose(self):
        tree = Tree("Root", id="tree")
        self.mytree = tree
        yield tree

def build(tree):
    c1 = tree.root.add("Child 1")
    c1.add_leaf("Grand 1")
    c1.add_leaf("Grand 2")
    tree.root.add_leaf("Child 2")
    c3 = tree.root.add("Child 3")
    g3 = c3.add("Grand 3")
    g3.add_leaf("Great Grand")
    tree.root.expand(); c1.expand(); c3.expand(); g3.expand()
    return c1, c3, g3

def dump(tree):
    lines = []
    for strip in tree.render_lines(tree.region):
        segs = []
        for seg in strip._segments:
            style = seg.style
            if style is None:
                style_text = ""
                meta = ""
            else:
                style_text = str(style)
                meta_map = style.meta
                if meta_map:
                    parts = []
                    for key in sorted(meta_map):
                        value = meta_map[key]
                        if isinstance(value, bool):
                            parts.append(f"{key}={str(value).lower()}")
                        else:
                            parts.append(f"{key}={value}")
                    meta = ",".join(parts)
                else:
                    meta = ""
            segs.append({"text": seg.text, "style": style_text, "meta": meta})
        lines.append(segs)
    return lines

async def run_scenario(name):
    app = TreeApp()
    async with app.run_test(size=(30, 10)) as pilot:
        tree = app.mytree
        c1, c3, g3 = build(tree)
        await pilot.pause()
        if name == "root_only":
            pass
        elif name == "base":
            tree.move_cursor(c1.children[1]); await pilot.pause()
        elif name == "noroot":
            tree.move_cursor(c1.children[1]); await pilot.pause()
            tree.show_root = False; await pilot.pause()
        elif name == "noguides":
            tree.move_cursor(c1.children[1]); await pilot.pause()
            tree.show_guides = False; await pilot.pause()
        elif name == "depth2":
            tree.move_cursor(c1.children[1]); await pilot.pause()
            tree.guide_depth = 2; await pilot.pause()
        elif name == "depth6":
            tree.move_cursor(g3); await pilot.pause()
            tree.guide_depth = 6; await pilot.pause()
        elif name == "hover":
            tree.move_cursor(c1.children[1]); await pilot.pause()
            tree.hover_line = 2; await pilot.pause()
        elif name == "selected_guides":
            tree.move_cursor(g3); await pilot.pause()
            tree.hover_line = 2; await pilot.pause()
        elif name == "blur":
            tree.move_cursor(g3); await pilot.pause()
            tree.blur(); await pilot.pause()
        elif name == "noroot_depth2":
            tree.move_cursor(g3); await pilot.pause()
            tree.show_root = False; await pilot.pause()
            tree.guide_depth = 2; await pilot.pause()
        else:
            raise ValueError(name)
        return {
            "lines": dump(tree),
            "cursor_line": tree.cursor_line,
            "virtual_size": [tree.virtual_size.width, tree.virtual_size.height],
        }

async def main():
    scenarios = json.loads(sys.stdin.buffer.read().decode("utf-8"))
    result = {}
    for name in scenarios:
        result[name] = await run_scenario(name)
    print(json.dumps(result, ensure_ascii=False))

asyncio.run(main())
`

func TestTreeRenderOracle(t *testing.T) {
	want := oracleCall[map[string]wtOracleScenario](t, wtTreeRenderOracleScript, wtRenderScenarios)
	for _, name := range wtRenderScenarios {
		expected, ok := want[name]
		if !ok {
			t.Fatalf("Python oracle output missing scenario %q", name)
		}
		got := wtRunRenderScenario(t, name)
		if got.CursorLine != expected.CursorLine {
			t.Errorf("%s: cursor line = %d, Python oracle = %d", name, got.CursorLine, expected.CursorLine)
		}
		if got.VirtualSize != expected.VirtualSize {
			t.Errorf("%s: virtual size = %v, Python oracle = %v", name, got.VirtualSize, expected.VirtualSize)
		}
		if len(got.Lines) != len(expected.Lines) {
			t.Errorf("%s: rendered %d lines, Python oracle rendered %d", name, len(got.Lines), len(expected.Lines))
			continue
		}
		for index := range expected.Lines {
			if !slices.Equal(got.Lines[index], expected.Lines[index]) {
				t.Errorf("%s line %d mismatch:\n  Go:   %+v\n  Py:   %+v", name, index, got.Lines[index], expected.Lines[index])
			}
		}
	}
}

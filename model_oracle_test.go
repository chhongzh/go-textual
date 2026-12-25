package textual

// model_oracle_test.go contains Python oracle comparisons for the core model
// layer: CSS declaration parsing and the styles builder, stylesheet rule
// parsing and selector matching, message dispatch/bubbling, reactive
// validation/watchers, bindings and the cache/timer/slug utilities.
//
// Each test runs a small Python script against ref/textual/src and compares
// its output with the Go implementation. Tests skip when Python or the
// textual sources are unavailable (see oracleRun in oracle_test.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	txbinding "github.com/chhongzh/go-textualize/binding"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// ---------------------------------------------------------------------------
// CSS declarations / StylesBuilder
// ---------------------------------------------------------------------------

const oracleDeclarationsScript = `
import json, sys
from textual.css.parse import parse_declarations

data = json.load(sys.stdin)
results = []
for css in data:
    try:
        styles = parse_declarations(css, ("test.tcss", ""))
    except Exception as error:
        results.append({
            "ok": False,
            "error": type(error).__name__,
            "message": str(error),
        })
        continue
    results.append({
        "ok": True,
        "css": styles.css,
        "keys": sorted(styles.get_rules().keys()),
        "important": sorted(styles.important),
    })
print(json.dumps(results))
`

type oracleDeclarationResult struct {
	OK        bool     `json:"ok"`
	CSS       string   `json:"css"`
	Keys      []string `json:"keys"`
	Important []string `json:"important"`
	Error     string   `json:"error"`
	Message   string   `json:"message"`
}

func oracleDeclarationInputs() []string {
	return []string{
		"color: red;",
		"background: blue; color: #ff0000;",
		"padding: 1 2 3 4;",
		"padding: 1 2;",
		"margin: 1; margin: 2 3;",
		"border: solid green;",
		"border: heavy red;",
		"border-top: dashed blue;",
		"outline: solid magenta;",
		"text-style: bold italic underline;",
		"text-align: center;",
		"text-align: right;",
		"content-align: center middle;",
		"width: 50%;",
		"height: 10;",
		"min-width: 20; max-width: 80%;",
		"display: none;",
		"display: block;",
		"visibility: hidden;",
		"layout: grid;",
		"layout: vertical;",
		"grid-columns: 1fr 2fr;",
		"grid-rows: 1fr 2fr;",
		"grid-size: 2 3;",
		"grid-gutter: 1 2;",
		"column-span: 2;",
		"row-span: 3;",
		"layer: above;",
		"layers: below above;",
		"dock: top;",
		"offset: 1 2;",
		"offset-x: 10%; offset-y: -2;",
		"position: absolute;",
		"overflow-x: hidden; overflow-y: scroll;",
		"scrollbar-size-vertical: 2;",
		"scrollbar-visibility: hidden;",
		"opacity: 0.5;",
		"text-opacity: 75%;",
		"tint: red 20%;",
		"background-tint: blue 50%;",
		"auto-color: false;",
		"keyline: thin red;",
		"transition: offset 1s, background 2.5s in_out_cubic 0.5;",
		"transition: color 200ms linear;",
		"color: red !important; background: blue;",
		"padding: 1 2 !important;",
		"text-wrap: nowrap;",
		"text-overflow: ellipsis;",
		"box-sizing: content-box;",
		"split: vertical;",
		"visibility: visible; display: none; visibility: hidden;",
		// Invalid declarations (both sides must report an error).
		"color: notacolor;",
		"unknown-property: 123;",
		"width: banana;",
		"layout: diagonal;",
		"padding: red;",
		"color: red;",
		"",
	}
}

func TestOracleStylesDeclarations(t *testing.T) {
	inputs := oracleDeclarationInputs()
	want := oracleCall[[]oracleDeclarationResult](t, oracleDeclarationsScript, inputs)
	if len(want) != len(inputs) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(inputs))
	}
	for index, css := range inputs {
		styles, err := txcss.ParseDeclarations(css, txcsstypes.CSSLocation{Path: "test.tcss"})
		expected := want[index]
		if err != nil {
			if expected.OK {
				t.Errorf("ParseDeclarations(%q) failed: %v; Python succeeded", css, err)
				continue
			}
			continue
		}
		if !expected.OK {
			t.Errorf("ParseDeclarations(%q) succeeded; Python failed with %s: %s", css, expected.Error, expected.Message)
			continue
		}
		if got := styles.CSS(); got != expected.CSS {
			t.Errorf("ParseDeclarations(%q) CSS mismatch:\n  Go: %q\n  Py: %q", css, got, expected.CSS)
		}
		gotKeys := make([]string, 0, len(styles.GetRules()))
		for key := range styles.GetRules() {
			gotKeys = append(gotKeys, key)
		}
		sort.Strings(gotKeys)
		if !reflect.DeepEqual(gotKeys, expected.Keys) {
			t.Errorf("ParseDeclarations(%q) rule keys mismatch:\n  Go: %v\n  Py: %v", css, gotKeys, expected.Keys)
		}
		gotImportant := make([]string, 0, len(styles.Important))
		for name := range styles.Important {
			gotImportant = append(gotImportant, name)
		}
		sort.Strings(gotImportant)
		if !reflect.DeepEqual(gotImportant, expected.Important) {
			t.Errorf("ParseDeclarations(%q) important mismatch:\n  Go: %v\n  Py: %v", css, gotImportant, expected.Important)
		}
	}
}

// ---------------------------------------------------------------------------
// Selector matching
// ---------------------------------------------------------------------------

const oracleSelectorMatchScript = `
import json, sys
from textual.css.parse import parse_selectors
from textual.css.match import match

data = json.load(sys.stdin)

class Node:
    def __init__(self, spec):
        self._id = spec["id"] or None
        self._classes = set(spec["classes"] or [])
        self._css_type_names = frozenset(spec["types"] or [])
        self.pseudo = set(spec["pseudo"] or [])
        self.parent = None
    @property
    def id(self):
        return self._id
    @property
    def css_path_nodes(self):
        path = []
        node = self
        while node is not None:
            path.append(node)
            node = node.parent
        return path[::-1]
    def has_pseudo_classes(self, pseudo_classes):
        return set(pseudo_classes) <= self.pseudo
    def has_class(self, *class_names):
        return set(class_names) <= self._classes

nodes = {}
for spec in data["nodes"]:
    node = Node(spec)
    if spec["parent"]:
        node.parent = nodes[spec["parent"]]
    nodes[spec["name"]] = node

results = []
for case in data["cases"]:
    try:
        selector_sets = parse_selectors(case["selector"])
    except Exception as error:
        results.append({"ok": False, "match": False, "error": type(error).__name__})
        continue
    matched = match(selector_sets, nodes[case["node"]])
    results.append({"ok": True, "match": bool(matched), "error": ""})
print(json.dumps(results))
`

type oracleSelectorNode struct {
	name     string
	id       string
	classes  []string
	types    []string
	pseudo   map[string]struct{}
	parent   *oracleSelectorNode
	children []*oracleSelectorNode
}

func (n *oracleSelectorNode) HasClass(classNames ...string) bool {
	for _, name := range classNames {
		found := false
		for _, existing := range n.classes {
			if existing == name {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (n *oracleSelectorNode) HasCSSTypeName(name string) bool {
	for _, existing := range n.types {
		if existing == name {
			return true
		}
	}
	return false
}

func (n *oracleSelectorNode) CSSNodeID() string { return n.id }

func (n *oracleSelectorNode) HasPseudoClasses(pseudoClasses map[string]struct{}) bool {
	for name := range pseudoClasses {
		if _, ok := n.pseudo[name]; !ok {
			return false
		}
	}
	return true
}

func (n *oracleSelectorNode) CSSPathNodes() []txcss.SelectorNode {
	var chain []txcss.SelectorNode
	for current := n; current != nil; current = current.parent {
		chain = append(chain, current)
	}
	for left, right := 0, len(chain)-1; left < right; left, right = left+1, right-1 {
		chain[left], chain[right] = chain[right], chain[left]
	}
	return chain
}

type oracleSelectorNodeSpec struct {
	Name    string   `json:"name"`
	ID      string   `json:"id"`
	Classes []string `json:"classes"`
	Types   []string `json:"types"`
	Pseudo  []string `json:"pseudo"`
	Parent  string   `json:"parent"`
}

type oracleSelectorCase struct {
	Selector string `json:"selector"`
	Node     string `json:"node"`
}

type oracleSelectorResult struct {
	OK    bool   `json:"ok"`
	Match bool   `json:"match"`
	Error string `json:"error"`
}

func oracleSelectorNodes() ([]*oracleSelectorNode, []oracleSelectorNodeSpec) {
	type nodeDef struct {
		name    string
		id      string
		classes []string
		types   []string
		pseudo  []string
		parent  string
	}
	defs := []nodeDef{
		{"app", "app", nil, []string{"App", "Widget"}, nil, ""},
		{"screen", "screen", nil, []string{"Screen", "Widget"}, nil, "app"},
		{"view", "main", []string{"view", "scroll"}, []string{"View", "Widget"}, nil, "screen"},
		{"item1", "item1", []string{"float", "active"}, []string{"Item", "Widget"}, []string{"hover"}, "view"},
		{"item2", "", []string{"float"}, []string{"Item", "Widget"}, nil, "view"},
		{"nested", "nested", []string{"float"}, []string{"Nested", "Widget"}, []string{"focus"}, "item1"},
		{"deep", "deep", []string{"x", "y"}, []string{"Widget"}, []string{"hover", "focus"}, "nested"},
		{"system", "system", []string{"-textual-system"}, []string{"Widget"}, nil, "screen"},
	}
	byName := make(map[string]*oracleSelectorNode, len(defs))
	nodes := make([]*oracleSelectorNode, 0, len(defs))
	specs := make([]oracleSelectorNodeSpec, 0, len(defs))
	for _, def := range defs {
		node := &oracleSelectorNode{
			name:    def.name,
			id:      def.id,
			classes: def.classes,
			types:   def.types,
			pseudo:  map[string]struct{}{},
		}
		for _, pseudo := range def.pseudo {
			node.pseudo[pseudo] = struct{}{}
		}
		if def.parent != "" {
			parent := byName[def.parent]
			node.parent = parent
			parent.children = append(parent.children, node)
		}
		byName[def.name] = node
		nodes = append(nodes, node)
		specs = append(specs, oracleSelectorNodeSpec{
			Name:    def.name,
			ID:      def.id,
			Classes: def.classes,
			Types:   def.types,
			Pseudo:  def.pseudo,
			Parent:  def.parent,
		})
	}
	return nodes, specs
}

func TestOracleSelectorMatching(t *testing.T) {
	nodes, specs := oracleSelectorNodes()
	byName := make(map[string]*oracleSelectorNode, len(nodes))
	for _, node := range nodes {
		byName[node.name] = node
	}
	selectors := []string{
		"*", "App", "Screen", "View", "Item", "Nested", "Widget", "Missing",
		".float", ".active", ".view", ".x.y", ".float.active", "#main", "#item1", "#missing",
		"View#main.view", "Widget:hover", "Widget:focus", "Item:hover", "Item:focus",
		"App > Screen", "Screen > View", "App > View", "App View", "App .float",
		"App > Screen > View > Item", "App > Screen > View > Item > Nested",
		"App > Screen > View > Item > Nested > Widget", "View .float", "View > .float",
		".float > .x", "Item > Nested", "Nested Widget", "Nested > Widget",
		"Screen > Widget", "Screen Widget", "Screen > Widget.float",
		"#main, #item1", "#missing, #deep", ".float, .view", "App, Missing",
		"*:hover", "Widget:hover:focus", "* > *", "* *", "Screen > *", "App > * > View",
		"Item:hover > Nested", "Nested:focus > Widget", "View > Item.float",
		".-textual-system", "Widget.-textual-system",
		// Invalid selectors.
		"", "   ", "App >", "> View", "..float", "#", "App > > View", ":hover",
	}
	cases := make([]oracleSelectorCase, 0, len(nodes)*len(selectors))
	for _, selector := range selectors {
		for _, node := range nodes {
			cases = append(cases, oracleSelectorCase{Selector: selector, Node: node.name})
		}
	}
	input := struct {
		Nodes []oracleSelectorNodeSpec `json:"nodes"`
		Cases []oracleSelectorCase     `json:"cases"`
	}{Nodes: specs, Cases: cases}
	want := oracleCall[[]oracleSelectorResult](t, oracleSelectorMatchScript, input)
	if len(want) != len(cases) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(cases))
	}

	parsed := make(map[string][]txcss.SelectorSet, len(selectors))
	parseErrors := make(map[string]bool, len(selectors))
	for _, selector := range selectors {
		sets, err := txcss.ParseSelectors(selector)
		if err != nil {
			parseErrors[selector] = true
			continue
		}
		parsed[selector] = sets
	}

	for index, testCase := range cases {
		expected := want[index]
		if parseErrors[testCase.Selector] {
			if expected.OK {
				t.Errorf("ParseSelectors(%q) failed; Python parsed it", testCase.Selector)
			}
			continue
		}
		sets := parsed[testCase.Selector]
		if !expected.OK {
			t.Errorf("ParseSelectors(%q) succeeded; Python failed with %s", testCase.Selector, expected.Error)
			continue
		}
		got := txcss.Match(sets, byName[testCase.Node])
		if got != expected.Match {
			t.Errorf("Match(%q, %s) = %v, want %v", testCase.Selector, testCase.Node, got, expected.Match)
		}
		gotPath := false
		for _, set := range sets {
			if txcss.CheckSelectors(set.Selectors, byName[testCase.Node].CSSPathNodes()) {
				gotPath = true
				break
			}
		}
		if gotPath != expected.Match {
			t.Errorf("CheckSelectors(%q, %s) = %v, want %v", testCase.Selector, testCase.Node, gotPath, expected.Match)
		}
	}
}

// ---------------------------------------------------------------------------
// Stylesheet parsing and application
// ---------------------------------------------------------------------------

const oracleStylesheetScript = `
import json, sys
from textual.dom import DOMNode
from textual.css.stylesheet import Stylesheet

data = json.load(sys.stdin)

class Node(DOMNode):
    def __init__(self, spec):
        super().__init__()
        self._id = spec["id"] or None
        self._classes = set(spec["classes"] or [])
        self._css_types = set(spec["types"] or [])
        self._css_type_names = frozenset(spec["types"] or [])
        self.pseudo = set(spec["pseudo"] or [])
    def get_pseudo_classes(self):
        return set(self.pseudo)
    def has_pseudo_classes(self, names):
        return set(names) <= self.pseudo

nodes = {}
for spec in data["nodes"]:
    node = Node(spec)
    if spec["parent"]:
        node._parent = nodes[spec["parent"]]
    nodes[spec["name"]] = node

stylesheet = Stylesheet(variables=data.get("variables") or {})
for source in data["sources"]:
    stylesheet.add_source(
        source["css"],
        read_from=(source["path"], ""),
        is_default_css=source.get("is_default", False),
        tie_breaker=source.get("tie_breaker", 0),
        scope=source.get("scope", ""),
    )
try:
    stylesheet.parse()
except Exception as error:
    print(json.dumps({"ok": False, "error": type(error).__name__}))
    sys.exit(0)

results = []
for spec in data["nodes"]:
    node = nodes[spec["name"]]
    stylesheet.apply(node)
    styles = node._css_styles
    results.append({
        "name": spec["name"],
        "css": styles.css,
        "keys": sorted(styles.get_rules().keys()),
        "important": sorted(styles.important),
        "pseudo": sorted(node.pseudo),
    })
print(json.dumps({
    "ok": True,
    "css": stylesheet.css,
    "rules_map": sorted(stylesheet.rules_map.keys()),
    "rules": [rule.css for rule in stylesheet.rules],
    "nodes": results,
}))
`

type oracleStylesheetSource struct {
	CSS        string `json:"css"`
	Path       string `json:"path"`
	IsDefault  bool   `json:"is_default"`
	TieBreaker int    `json:"tie_breaker"`
	Scope      string `json:"scope"`
}

type oracleStylesheetNodeResult struct {
	Name      string   `json:"name"`
	CSS       string   `json:"css"`
	Keys      []string `json:"keys"`
	Important []string `json:"important"`
	Pseudo    []string `json:"pseudo"`
}

type oracleStylesheetResult struct {
	OK       bool                         `json:"ok"`
	Error    string                       `json:"error"`
	CSS      string                       `json:"css"`
	RulesMap []string                     `json:"rules_map"`
	Rules    []string                     `json:"rules"`
	Nodes    []oracleStylesheetNodeResult `json:"nodes"`
}

func oracleStylesheetNodes() ([]*sheetTestNode, []oracleSelectorNodeSpec) {
	type nodeDef struct {
		name    string
		id      string
		classes []string
		types   []string
		pseudo  []string
		parent  string
	}
	defs := []nodeDef{
		{"app", "app", nil, []string{"App", "DOMNode"}, nil, ""},
		{"screen", "screen", nil, []string{"Screen", "DOMNode"}, nil, "app"},
		{"view", "main", []string{"view", "scroll"}, []string{"View", "DOMNode"}, nil, "screen"},
		{"item1", "item1", []string{"float", "active"}, []string{"Item", "DOMNode"}, []string{"hover"}, "view"},
		{"item2", "", []string{"float"}, []string{"Item", "DOMNode"}, nil, "view"},
		{"nested", "nested", []string{"float", "inner"}, []string{"Nested", "DOMNode"}, []string{"focus"}, "item1"},
		{"deep", "deep", []string{"x", "y", "inner"}, []string{"DOMNode"}, []string{"hover", "focus"}, "nested"},
		{"system", "system", []string{"-textual-system"}, []string{"DOMNode"}, nil, "screen"},
	}
	byName := make(map[string]*sheetTestNode, len(defs))
	nodes := make([]*sheetTestNode, 0, len(defs))
	specs := make([]oracleSelectorNodeSpec, 0, len(defs))
	for _, def := range defs {
		node := newSheetTestNode(def.id, def.classes...)
		node.types = append([]string(nil), def.types...)
		node.pseudo = map[string]struct{}{}
		for _, pseudo := range def.pseudo {
			node.pseudo[pseudo] = struct{}{}
		}
		if def.parent != "" {
			node.parent = byName[def.parent]
			node.parent.children = append(node.parent.children, node)
		}
		byName[def.name] = node
		nodes = append(nodes, node)
		specs = append(specs, oracleSelectorNodeSpec{
			Name:    def.name,
			ID:      def.id,
			Classes: def.classes,
			Types:   def.types,
			Pseudo:  def.pseudo,
			Parent:  def.parent,
		})
	}
	return nodes, specs
}

func TestOracleStylesheetParsingAndApply(t *testing.T) {
	withRealStylesBuilder(t)
	nodes, specs := oracleStylesheetNodes()
	sources := []oracleStylesheetSource{
		{CSS: "App { color: red; } Widget { color: blue; } .view { background: green; }", Path: "defaults.tcss", IsDefault: true},
		{CSS: "#main { color: lime; padding: 1 2; } App > .view { background: yellow; } View .float:hover { background: magenta; } Item { text-style: bold; } .float:focus { color: white; }", Path: "user.tcss"},
		{CSS: ".inner { color: aqua; }", Path: "scoped.tcss", Scope: "View"},
		{CSS: ".float { color: orange !important; } .active { display: none; }", Path: "important.tcss"},
		{CSS: "Nested { padding: 1; } Item { margin: 1; }", Path: "defaults2.tcss", IsDefault: true},
		{CSS: "App { text-align: center; } .float { text-align: right; }", Path: "tie.tcss", TieBreaker: 2},
	}
	input := struct {
		Nodes     []oracleSelectorNodeSpec `json:"nodes"`
		Sources   []oracleStylesheetSource `json:"sources"`
		Variables map[string]string        `json:"variables"`
	}{Nodes: specs, Sources: sources}
	want := oracleCall[oracleStylesheetResult](t, oracleStylesheetScript, input)
	if !want.OK {
		t.Fatalf("Python stylesheet failed: %s", want.Error)
	}

	stylesheet := NewStylesheet()
	for _, source := range sources {
		options := []AddSourceOption{WithSourceReadFrom(txcsstypes.CSSLocation{Path: source.Path})}
		if source.IsDefault {
			options = append(options, WithSourceIsDefaultCSS(true))
		}
		if source.TieBreaker != 0 {
			options = append(options, WithSourceTieBreaker(source.TieBreaker))
		}
		if source.Scope != "" {
			options = append(options, WithSourceScope(source.Scope))
		}
		stylesheet.AddSource(source.CSS, options...)
	}
	if err := stylesheet.Parse(); err != nil {
		t.Fatalf("Go Stylesheet.Parse: %v", err)
	}
	gotCSS, err := stylesheet.CSS()
	if err != nil {
		t.Fatalf("Go Stylesheet.CSS: %v", err)
	}
	if gotCSS != want.CSS {
		t.Errorf("Stylesheet.CSS mismatch:\n--- Go ---\n%s\n--- Python ---\n%s", gotCSS, want.CSS)
	}
	rulesMap, err := stylesheet.RulesMap()
	if err != nil {
		t.Fatalf("Go RulesMap: %v", err)
	}
	gotMapKeys := make([]string, 0, len(rulesMap))
	for key := range rulesMap {
		gotMapKeys = append(gotMapKeys, key)
	}
	sort.Strings(gotMapKeys)
	if !reflect.DeepEqual(gotMapKeys, want.RulesMap) {
		t.Errorf("RulesMap keys mismatch:\n  Go: %v\n  Py: %v", gotMapKeys, want.RulesMap)
	}
	rules, err := stylesheet.Rules()
	if err != nil {
		t.Fatalf("Go Rules: %v", err)
	}
	gotRules := make([]string, len(rules))
	for index := range rules {
		gotRules[index] = rules[index].CSS()
	}
	if !reflect.DeepEqual(gotRules, want.Rules) {
		t.Errorf("Rules CSS mismatch:\n  Go: %v\n  Py: %v", gotRules, want.Rules)
	}

	if len(want.Nodes) != len(nodes) {
		t.Fatalf("oracle returned %d node results, want %d", len(want.Nodes), len(nodes))
	}
	for index, node := range nodes {
		expected := want.Nodes[index]
		if err := stylesheet.Apply(node); err != nil {
			t.Fatalf("Apply(%s): %v", expected.Name, err)
		}
		if got := node.base.CSS(); got != expected.CSS {
			t.Errorf("Apply(%s) CSS mismatch:\n  Go: %q\n  Py: %q", expected.Name, got, expected.CSS)
		}
		gotKeys := make([]string, 0, len(node.base.GetRules()))
		for key := range node.base.GetRules() {
			gotKeys = append(gotKeys, key)
		}
		sort.Strings(gotKeys)
		if !reflect.DeepEqual(gotKeys, expected.Keys) {
			t.Errorf("Apply(%s) keys mismatch:\n  Go: %v\n  Py: %v", expected.Name, gotKeys, expected.Keys)
		}
		gotImportant := make([]string, 0, len(node.base.Important))
		for name := range node.base.Important {
			gotImportant = append(gotImportant, name)
		}
		sort.Strings(gotImportant)
		if !reflect.DeepEqual(gotImportant, expected.Important) {
			t.Errorf("Apply(%s) important mismatch:\n  Go: %v\n  Py: %v", expected.Name, gotImportant, expected.Important)
		}
	}
}

// ---------------------------------------------------------------------------
// Message dispatch and bubbling
// ---------------------------------------------------------------------------

const oracleDispatchScript = `
import asyncio, json, sys
from types import SimpleNamespace
from textual.message_pump import MessagePump
from textual import events
from textual.message import Message
from textual._context import active_app

class Ping(Message):
    bubble = True
    def __init__(self, value):
        super().__init__()
        self.value = value

class Base(MessagePump):
    def __init__(self, label):
        super().__init__()
        self.label = label
        self.calls = []
    def on_key(self, event):
        self.calls.append(f"base:{self.label}:key:{event.key}")
    def on_ping(self, event):
        self.calls.append(f"base:{self.label}:ping:{event.value}")

class Mid(Base):
    def on_key(self, event):
        self.calls.append(f"mid:{self.label}:key:{event.key}")
    def on_ping(self, event):
        self.calls.append(f"mid:{self.label}:ping:{event.value}")

class Leaf(Mid):
    def __init__(self, label):
        super().__init__(label)
        self.stop_on_key = False
        self.prevent_on_key = False
        self.stop_on_ping = False
        self.prevent_on_ping = False
    def on_key(self, event):
        self.calls.append(f"leaf:{self.label}:key:{event.key}")
        if self.stop_on_key:
            event.stop()
        if self.prevent_on_key:
            event.prevent_default()
    def on_ping(self, event):
        self.calls.append(f"leaf:{self.label}:ping:{event.value}")
        if self.stop_on_ping:
            event.stop()
        if self.prevent_on_ping:
            event.prevent_default()

class Root(Base):
    is_dom_root = True

async def drain(pump):
    while True:
        try:
            message = pump._message_queue.get_nowait()
        except Exception:
            break
        await pump._dispatch_message(message)

async def main():
    data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
    token = active_app.set(SimpleNamespace(_exit=False, _is_devtools_connected=False, features=frozenset()))
    try:
        results = []
        for case in data["cases"]:
            root = Root("root")
            mid = Mid("mid")
            leaf = Leaf("leaf")
            leaf._parent = mid
            mid._parent = root
            if case["kind"] == "key":
                message = events.Key(case["key"], case["key"])
                leaf.stop_on_key = case.get("stop", False)
                leaf.prevent_on_key = case.get("prevent", False)
            else:
                message = Ping(case["value"])
                leaf.stop_on_ping = case.get("stop", False)
                leaf.prevent_on_ping = case.get("prevent", False)
            sender = case.get("sender", "")
            if sender == "mid":
                message.set_sender(mid)
            elif sender == "root":
                message.set_sender(root)
            elif sender == "leaf":
                message.set_sender(leaf)
            await leaf._dispatch_message(message)
            await drain(mid)
            await drain(root)
            results.append({"leaf": leaf.calls, "mid": mid.calls, "root": root.calls})
        print(json.dumps(results))
    finally:
        active_app.reset(token)

asyncio.run(main())
`

type oracleDispatchCase struct {
	Kind    string `json:"kind"`
	Key     string `json:"key"`
	Value   int    `json:"value"`
	Stop    bool   `json:"stop"`
	Prevent bool   `json:"prevent"`
	Sender  string `json:"sender"`
}

type oracleDispatchResult struct {
	Leaf []string `json:"leaf"`
	Mid  []string `json:"mid"`
	Root []string `json:"root"`
}

type oraclePingMessage struct {
	Message
	Value int
}

type oracleDispatchBase struct {
	MessagePump
	label string
	calls *[]string
}

func (b *oracleDispatchBase) OnKey(event *Key) {
	*b.calls = append(*b.calls, "base:"+b.label+":key:"+event.Key)
}

func (b *oracleDispatchBase) OnPing(event *oraclePingMessage) {
	*b.calls = append(*b.calls, "base:"+b.label+":ping:"+strconvItoa(event.Value))
}

type oracleDispatchMid struct {
	oracleDispatchBase
}

func (m *oracleDispatchMid) OnKey(event *Key) {
	*m.calls = append(*m.calls, "mid:"+m.label+":key:"+event.Key)
}

func (m *oracleDispatchMid) OnPing(event *oraclePingMessage) {
	*m.calls = append(*m.calls, "mid:"+m.label+":ping:"+strconvItoa(event.Value))
}

type oracleDispatchLeaf struct {
	oracleDispatchMid
	stopOnKey    bool
	preventOnKey bool
	stopOnPing   bool
	preventPing  bool
}

func (l *oracleDispatchLeaf) OnKey(event *Key) {
	*l.calls = append(*l.calls, "leaf:"+l.label+":key:"+event.Key)
	if l.stopOnKey {
		event.Stop()
	}
	if l.preventOnKey {
		event.PreventDefault()
	}
}

func (l *oracleDispatchLeaf) OnPing(event *oraclePingMessage) {
	*l.calls = append(*l.calls, "leaf:"+l.label+":ping:"+strconvItoa(event.Value))
	if l.stopOnPing {
		event.Stop()
	}
	if l.preventPing {
		event.PreventDefault()
	}
}

type oracleDispatchRoot struct {
	oracleDispatchBase
}

func (r *oracleDispatchRoot) IsDOMRoot() bool { return true }

func strconvItoa(value int) string {
	return strconv.Itoa(value)
}

// equalStringSlices compares two string slices, treating nil and empty slices
// as equal (JSON round-tripping turns nil Go slices into empty Python lists).
func equalStringSlices(first, second []string) bool {
	if len(first) != len(second) {
		return false
	}
	for index := range first {
		if first[index] != second[index] {
			return false
		}
	}
	return true
}

func oracleDrainQueue(pump *MessagePump) error {
	for {
		item, ok := pump.queue.tryGet()
		if !ok || item.closeSentinel {
			return nil
		}
		if err := pump.DispatchMessage(item.message); err != nil {
			return err
		}
	}
}

func TestOracleMessageDispatchAndBubbling(t *testing.T) {
	cases := []oracleDispatchCase{
		{Kind: "key", Key: "a"},
		{Kind: "key", Key: "b", Stop: true},
		{Kind: "key", Key: "c", Prevent: true},
		{Kind: "key", Key: "d", Sender: "mid"},
		{Kind: "key", Key: "e", Sender: "root"},
		{Kind: "key", Key: "f", Sender: "leaf"},
		{Kind: "key", Key: "g", Stop: true, Prevent: true},
		{Kind: "ping", Value: 1},
		{Kind: "ping", Value: 2, Stop: true},
		{Kind: "ping", Value: 3, Prevent: true},
		{Kind: "ping", Value: 4, Sender: "mid"},
		{Kind: "ping", Value: 5, Sender: "root"},
		{Kind: "ping", Value: 6, Sender: "leaf"},
		{Kind: "ping", Value: 7, Stop: true, Prevent: true},
	}
	want := oracleCall[[]oracleDispatchResult](t, oracleDispatchScript, struct {
		Cases []oracleDispatchCase `json:"cases"`
	}{Cases: cases})
	if len(want) != len(cases) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(cases))
	}

	for index, testCase := range cases {
		var rootCalls, midCalls, leafCalls []string
		root := &oracleDispatchRoot{oracleDispatchBase: oracleDispatchBase{label: "root", calls: &rootCalls}}
		root.Init(root, nil)
		mid := &oracleDispatchMid{oracleDispatchBase: oracleDispatchBase{label: "mid", calls: &midCalls}}
		mid.Init(mid, &root.MessagePump)
		leaf := &oracleDispatchLeaf{oracleDispatchMid: oracleDispatchMid{oracleDispatchBase: oracleDispatchBase{label: "leaf", calls: &leafCalls}}}
		leaf.Init(leaf, &mid.MessagePump)
		leaf.stopOnKey = testCase.Stop
		leaf.preventOnKey = testCase.Prevent
		leaf.stopOnPing = testCase.Stop
		leaf.preventPing = testCase.Prevent

		// oraclePingMessage is a custom message type: Go dispatches it through
		// typed registration and invokes the embedding chain explicitly to
		// mirror Python's on_ping MRO order.
		leaf.OnMessage(func(message *oraclePingMessage) {
			leaf.OnPing(message)
			if message.PreventedDefault() {
				return
			}
			leaf.oracleDispatchMid.OnPing(message)
			if message.PreventedDefault() {
				return
			}
			leaf.oracleDispatchBase.OnPing(message)
		})
		mid.OnMessage(func(message *oraclePingMessage) {
			mid.OnPing(message)
			if message.PreventedDefault() {
				return
			}
			mid.oracleDispatchBase.OnPing(message)
		})
		root.OnMessage(func(message *oraclePingMessage) {
			root.OnPing(message)
		})

		var message MessageItem
		if testCase.Kind == "key" {
			character := testCase.Key
			message = NewKey(testCase.Key, &character)
		} else {
			ping := &oraclePingMessage{Value: testCase.Value}
			InitMessage(ping, MessageWithName("ping"), MessageWithBubble(true))
			message = ping
		}
		switch testCase.Sender {
		case "mid":
			message.SetSender(&mid.MessagePump)
		case "root":
			message.SetSender(&root.MessagePump)
		case "leaf":
			message.SetSender(&leaf.MessagePump)
		}
		if err := leaf.DispatchMessage(message); err != nil {
			t.Fatalf("case %d: DispatchMessage: %v", index, err)
		}
		if err := oracleDrainQueue(&mid.MessagePump); err != nil {
			t.Fatalf("case %d: drain mid: %v", index, err)
		}
		if err := oracleDrainQueue(&root.MessagePump); err != nil {
			t.Fatalf("case %d: drain root: %v", index, err)
		}

		got := oracleDispatchResult{Leaf: leafCalls, Mid: midCalls, Root: rootCalls}
		expected := want[index]
		if !equalStringSlices(got.Leaf, expected.Leaf) ||
			!equalStringSlices(got.Mid, expected.Mid) ||
			!equalStringSlices(got.Root, expected.Root) {
			t.Errorf("case %d (%+v):\n  Go: %+v\n  Py: %+v", index, testCase, got, expected)
		}
	}
}

// ---------------------------------------------------------------------------
// Reactive validation, watchers and compute
// ---------------------------------------------------------------------------

const oracleReactiveScript = `
import json, sys
from contextlib import nullcontext
from textual.reactive import reactive, var, Reactive

class Host:
    _id = "host"
    _closing = False
    _prevent_message_types_stack = [set()]

    value = reactive(0, init=False, toggle_class="has-value")
    other = var(10, init=True)
    name = reactive("", init=True, toggle_class="named")
    always = reactive("x", init=False, always_update=True, repaint=False, layout=True)
    bound = reactive(0, init=False, bindings=True)
    computed = reactive(0, init=False, repaint=False)
    initialized = reactive(0, init=False)

    def __init__(self):
        self.__dict__["__watchers"] = {}
        self.__dict__["__computes"] = getattr(type(self), "__computes", [])
        self.calls = []

    @property
    def id(self):
        return self._id

    def _context(self):
        return nullcontext()

    def set_class(self, add, *classes):
        self.calls.append(f"set_class:{bool(add)}:{' '.join(classes)}")

    def refresh(self, *, repaint=True, layout=False, recompose=False):
        self.calls.append(f"refresh:{bool(repaint)}:{bool(layout)}:{bool(recompose)}")

    def refresh_bindings(self):
        self.calls.append("refresh_bindings")

    def validate_value(self, value):
        self.calls.append(f"validate_value:{value}")
        return max(0, min(100, value))

    def _validate_value(self, value):
        self.calls.append(f"_validate_value:{value}")
        return value + 1

    def watch_value(self, old, new):
        self.calls.append(f"watch_value:{old}->{new}")

    def _watch_value(self, value):
        self.calls.append(f"_watch_value:{value}")

    def watch_other(self, old, new):
        self.calls.append(f"watch_other:{old}->{new}")

    def validate_other(self, value):
        self.calls.append(f"validate_other:{value}")
        return value * 2

    def watch_name(self, value):
        self.calls.append(f"watch_name:{value}")

    def compute_computed(self):
        self.calls.append("compute_computed")
        return self._reactive_value * 3

    def watch_computed(self, old, new):
        self.calls.append(f"watch_computed:{old}->{new}")

    def validate_initialized(self, value):
        self.calls.append(f"validate_initialized:{value}")
        return value

    def watch_initialized(self, value):
        self.calls.append(f"watch_initialized:{value}")

Host._reactives = {k: v for k, v in vars(Host).items() if isinstance(v, Reactive)}
Host._computes = frozenset(
    name.lstrip("_")[8:]
    for name in dir(Host)
    if name.startswith(("_compute_", "compute_"))
)

data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
host = Host()
out = []

def record():
    out.append(list(host.calls))
    host.calls.clear()

for op in data:
    kind = op["op"]
    if kind == "init":
        Reactive._initialize_object(host)
    elif kind == "set":
        setattr(host, op["attr"], op["value"])
    elif kind == "set_always":
        getattr(Host, op["attr"])._set(host, op["value"], always=True)
    elif kind == "get":
        getattr(host, op["attr"])
    elif kind == "set_computed":
        try:
            setattr(host, op["attr"], op["value"])
        except Exception as error:
            host.calls.append("error:" + type(error).__name__)
    record()
print(json.dumps(out))
`

type oracleReactiveOp struct {
	Op    string `json:"op"`
	Attr  string `json:"attr"`
	Value any    `json:"value"`
}

type oracleReactiveHost struct {
	txreactive.ReactiveHostBase
	state       txreactive.ReactiveState
	initialized bool
	calls       []string
}

func (h *oracleReactiveHost) ReactiveNodeName() string                 { return "host" }
func (h *oracleReactiveHost) ReactiveInitialized() bool                { return h.initialized }
func (h *oracleReactiveHost) ReactiveState() *txreactive.ReactiveState { return &h.state }
func (h *oracleReactiveHost) ReactiveRefreshBindings()                 { h.calls = append(h.calls, "refresh_bindings") }
func (h *oracleReactiveHost) ReactiveCallNext(callback func())         {}
func (h *oracleReactiveHost) ReactiveClosing() bool                    { return false }

func (h *oracleReactiveHost) ReactiveSetClass(add bool, classNames ...string) {
	h.calls = append(h.calls, "set_class:"+pyBoolString(add)+":"+strings.Join(classNames, " "))
}

func (h *oracleReactiveHost) ReactiveRefresh(repaint, layout, recompose bool) {
	h.calls = append(h.calls, "refresh:"+pyBoolString(repaint)+":"+pyBoolString(layout)+":"+pyBoolString(recompose))
}

func pyBoolString(value bool) string {
	if value {
		return "True"
	}
	return "False"
}

func TestOracleReactiveWatchValidate(t *testing.T) {
	ops := []oracleReactiveOp{
		{Op: "init"},
		{Op: "set", Attr: "value", Value: 5},
		{Op: "set", Attr: "value", Value: 5},
		{Op: "set", Attr: "value", Value: 200},
		{Op: "set", Attr: "value", Value: -3},
		{Op: "get", Attr: "value"},
		{Op: "set", Attr: "other", Value: 10},
		{Op: "set", Attr: "other", Value: 11},
		{Op: "set", Attr: "name", Value: ""},
		{Op: "set", Attr: "name", Value: "abc"},
		{Op: "set", Attr: "name", Value: ""},
		{Op: "set_always", Attr: "value", Value: 7},
		{Op: "get", Attr: "computed"},
		{Op: "set", Attr: "bound", Value: 1},
		{Op: "set", Attr: "always", Value: "y"},
		{Op: "set", Attr: "always", Value: "y"},
		{Op: "set_computed", Attr: "computed", Value: 1},
		{Op: "set", Attr: "initialized", Value: 9},
	}
	want := oracleCall[[][]string](t, oracleReactiveScript, ops)
	if len(want) != len(ops) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(ops))
	}

	host := &oracleReactiveHost{initialized: true}

	valueReactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveToggleClass("has-value"))
	otherReactive := txreactive.NewVar(10)
	nameReactive := txreactive.NewReactive("", txreactive.WithReactiveInit(true), txreactive.WithReactiveToggleClass("named"))
	alwaysReactive := txreactive.NewReactive("x", txreactive.WithReactiveInit(false), txreactive.WithReactiveAlwaysUpdate(true), txreactive.WithReactiveRepaint(false), txreactive.WithReactiveLayout(true))
	boundReactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveBindings(true))
	computedReactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveRepaint(false))
	initializedReactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))

	// Bind in the same order the attributes are declared in the Python class
	// so initialization visits them in the same order.
	bindReactive(t, host, valueReactive, "value")
	bindReactive(t, host, otherReactive, "other")
	bindReactive(t, host, nameReactive, "name")
	bindReactive(t, host, alwaysReactive, "always")
	bindReactive(t, host, boundReactive, "bound")
	bindReactive(t, host, computedReactive, "computed")
	bindReactive(t, host, initializedReactive, "initialized")

	logf := func(format string, args ...any) {
		host.calls = append(host.calls, fmt.Sprintf(format, args...))
	}

	valueReactive.PrivateValidate(func(v int) int {
		logf("_validate_value:%d", v)
		return v + 1
	})
	valueReactive.Validate(func(v int) int {
		logf("validate_value:%d", v)
		if v > 100 {
			return 100
		}
		if v < 0 {
			return 0
		}
		return v
	})
	valueReactive.PrivateWatch(func(v int) {
		logf("_watch_value:%d", v)
	})
	if err := valueReactive.Watch(func(oldValue, newValue int) {
		logf("watch_value:%d->%d", oldValue, newValue)
	}); err != nil {
		t.Fatal(err)
	}
	otherReactive.Validate(func(v int) int {
		logf("validate_other:%d", v)
		return v * 2
	})
	if err := otherReactive.Watch(func(oldValue, newValue int) {
		logf("watch_other:%d->%d", oldValue, newValue)
	}); err != nil {
		t.Fatal(err)
	}
	if err := nameReactive.Watch(func(v string) {
		logf("watch_name:%s", v)
	}); err != nil {
		t.Fatal(err)
	}
	if err := computedReactive.Compute(func() int {
		logf("compute_computed")
		return valueReactive.Get() * 3
	}); err != nil {
		t.Fatal(err)
	}
	if err := computedReactive.Watch(func(oldValue, newValue int) {
		logf("watch_computed:%d->%d", oldValue, newValue)
	}); err != nil {
		t.Fatal(err)
	}
	initializedReactive.Validate(func(v int) int {
		logf("validate_initialized:%d", v)
		return v
	})
	if err := initializedReactive.Watch(func(v int) {
		logf("watch_initialized:%d", v)
	}); err != nil {
		t.Fatal(err)
	}

	setAttribute := func(attr string, value any) error {
		switch attr {
		case "value":
			return valueReactive.Set(value.(int))
		case "other":
			return otherReactive.Set(value.(int))
		case "name":
			return nameReactive.Set(value.(string))
		case "always":
			return alwaysReactive.Set(value.(string))
		case "bound":
			return boundReactive.Set(value.(int))
		case "initialized":
			return initializedReactive.Set(value.(int))
		default:
			return fmt.Errorf("unknown reactive %q", attr)
		}
	}

	for index, op := range ops {
		switch op.Op {
		case "init":
			txreactive.InitializeReactives(host)
		case "set":
			if err := setAttribute(op.Attr, op.Value); err != nil {
				t.Fatalf("op %d set %s: %v", index, op.Attr, err)
			}
		case "set_always":
			if err := valueReactive.SetAlways(op.Value.(int)); err != nil {
				t.Fatalf("op %d set_always: %v", index, err)
			}
		case "get":
			switch op.Attr {
			case "value":
				valueReactive.Get()
			case "computed":
				computedReactive.Get()
			default:
				t.Fatalf("op %d: unknown get attribute %q", index, op.Attr)
			}
		case "set_computed":
			if err := computedReactive.Set(op.Value.(int)); err != nil {
				host.calls = append(host.calls, "error:AttributeError")
			}
		default:
			t.Fatalf("op %d: unknown op %q", index, op.Op)
		}
		if !equalStringSlices(host.calls, want[index]) {
			t.Errorf("op %d (%+v) calls mismatch:\n  Go: %v\n  Py: %v", index, op, host.calls, want[index])
		}
		host.calls = nil
	}
}

// ---------------------------------------------------------------------------
// Bindings
// ---------------------------------------------------------------------------

const oracleMakeBindingsScript = `
import json, sys
from textual.binding import Binding

data = json.load(sys.stdin)

def convert(item):
    if isinstance(item, list):
        return tuple(item)
    kwargs = dict(item)
    group = kwargs.get("group")
    if group is not None:
        kwargs["group"] = Binding.Group(**group)
    return Binding(**kwargs)

def to_dict(binding):
    return {
        "key": binding.key,
        "action": binding.action,
        "description": binding.description,
        "show": binding.show,
        "key_display": binding.key_display,
        "priority": binding.priority,
        "tooltip": binding.tooltip,
        "id": binding.id,
        "system": binding.system,
        "group": None if binding.group is None else {
            "description": binding.group.description,
            "compact": binding.group.compact,
        },
    }

results = []
for item in data:
    try:
        bindings = list(Binding.make_bindings([convert(item)]))
    except Exception as error:
        results.append({"ok": False, "error": type(error).__name__, "message": str(error)})
    else:
        results.append({"ok": True, "bindings": [to_dict(binding) for binding in bindings]})
print(json.dumps(results))
`

type oracleMakeBindingsResult struct {
	OK       bool             `json:"ok"`
	Error    string           `json:"error"`
	Message  string           `json:"message"`
	Bindings []map[string]any `json:"bindings"`
}

func oracleBindingFromMap(spec map[string]any) txbinding.Binding {
	key, _ := spec["key"].(string)
	action, _ := spec["action"].(string)
	var options []txbinding.BindingOption
	if value, ok := spec["description"].(string); ok {
		options = append(options, txbinding.WithBindingDescription(value))
	}
	if value, ok := spec["show"].(bool); ok {
		options = append(options, txbinding.WithBindingShow(value))
	}
	if value, ok := spec["key_display"].(string); ok {
		options = append(options, txbinding.WithBindingKeyDisplay(value))
	}
	if value, ok := spec["priority"].(bool); ok {
		options = append(options, txbinding.WithBindingPriority(value))
	}
	if value, ok := spec["tooltip"].(string); ok {
		options = append(options, txbinding.WithBindingTooltip(value))
	}
	if value, ok := spec["id"].(string); ok {
		options = append(options, txbinding.WithBindingID(value))
	}
	if value, ok := spec["system"].(bool); ok {
		options = append(options, txbinding.WithBindingSystem(value))
	}
	if group, ok := spec["group"].(map[string]any); ok {
		description, _ := group["description"].(string)
		compact, _ := group["compact"].(bool)
		options = append(options, txbinding.WithBindingGroup(txbinding.NewBindingGroup(description, compact)))
	}
	return txbinding.NewBinding(key, action, options...)
}

func oracleBindingType(entry any) txbinding.BindingType {
	switch value := entry.(type) {
	case []string:
		return value
	case map[string]any:
		return oracleBindingFromMap(value)
	default:
		panic("unsupported binding entry")
	}
}

func oracleBindingToMap(binding txbinding.Binding) map[string]any {
	var keyDisplay any
	if binding.KeyDisplay != nil {
		keyDisplay = *binding.KeyDisplay
	}
	var id any
	if binding.ID != nil {
		id = *binding.ID
	}
	var group any
	if binding.Group != nil {
		group = map[string]any{
			"description": binding.Group.Description,
			"compact":     binding.Group.Compact,
		}
	}
	return map[string]any{
		"key":         binding.Key,
		"action":      binding.Action,
		"description": binding.Description,
		"show":        binding.Show,
		"key_display": keyDisplay,
		"priority":    binding.Priority,
		"tooltip":     binding.Tooltip,
		"id":          id,
		"system":      binding.System,
		"group":       group,
	}
}

func oracleBindingEntries() []any {
	return []any{
		[]string{"q", "quit"},
		[]string{"q", "quit", "Quit"},
		[]string{"j,down", "cursor_down", "Down"},
		[]string{"a", "left", "Left"},
		[]string{"A", "up", "Up"},
		[]string{"?", "help", "Help"},
		[]string{" ", "space_action", "Space"},
		[]string{"ctrl+a", "select_all", "All"},
		[]string{"ctrl+shift+a", "x", "X"},
		[]string{"j, down , k", "move", "Move"},
		[]string{"", "noop", "Noop"},
		[]string{"a,,b", "noop", "Noop"},
		[]string{"only"},
		[]string{"a", "b", "c", "d"},
		map[string]any{
			"key": "d", "action": "delete", "description": "Delete", "show": true,
			"key_display": "Del", "priority": true, "tooltip": "tooltip", "id": "delete",
			"system": true, "group": map[string]any{"description": "Editing", "compact": true},
		},
		map[string]any{"key": "e", "action": "edit", "description": "", "show": true},
		map[string]any{"key": "f", "action": "find", "description": "Find", "show": false},
		map[string]any{"key": "g", "action": "goto", "description": "Goto"},
		map[string]any{"key": "g, G", "action": "goto", "id": "goto", "group": map[string]any{"description": "Nav"}},
	}
}

func TestOracleBindingsMakeBindings(t *testing.T) {
	entries := oracleBindingEntries()
	want := oracleCall[[]oracleMakeBindingsResult](t, oracleMakeBindingsScript, entries)
	if len(want) != len(entries) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(entries))
	}
	for index, entry := range entries {
		expected := want[index]
		bindings, err := txbinding.MakeBindings([]txbinding.BindingType{oracleBindingType(entry)})
		if err != nil {
			if expected.OK {
				t.Errorf("MakeBindings(%v) failed: %v; Python succeeded", entry, err)
				continue
			}
			errorName := "BindingError"
			if _, ok := errors.AsType[*txbinding.InvalidBinding](err); ok {
				errorName = "InvalidBinding"
			}
			if errorName != expected.Error {
				t.Errorf("MakeBindings(%v) error type = %s, want %s", entry, errorName, expected.Error)
			}
			if err.Error() != expected.Message {
				t.Errorf("MakeBindings(%v) error message = %q, want %q", entry, err.Error(), expected.Message)
			}
			continue
		}
		if !expected.OK {
			t.Errorf("MakeBindings(%v) succeeded; Python failed with %s: %s", entry, expected.Error, expected.Message)
			continue
		}
		got := make([]map[string]any, len(bindings))
		for bindingIndex, binding := range bindings {
			got[bindingIndex] = oracleBindingToMap(binding)
		}
		if !reflect.DeepEqual(got, expected.Bindings) {
			t.Errorf("MakeBindings(%v) mismatch:\n  Go: %v\n  Py: %v", entry, got, expected.Bindings)
		}
	}
}

const oracleBindingsMapScript = `
import json, sys
from textual.binding import Binding, BindingsMap

data = json.load(sys.stdin)

def convert(item):
    if isinstance(item, list):
        return tuple(item)
    kwargs = dict(item)
    group = kwargs.get("group")
    if group is not None:
        kwargs["group"] = Binding.Group(**group)
    return Binding(**kwargs)

def to_dict(binding):
    return {
        "key": binding.key,
        "action": binding.action,
        "description": binding.description,
        "show": binding.show,
        "key_display": binding.key_display,
        "priority": binding.priority,
        "tooltip": binding.tooltip,
        "id": binding.id,
        "system": binding.system,
        "group": None if binding.group is None else {
            "description": binding.group.description,
            "compact": binding.group.compact,
        },
    }

def canonical(binding):
    return json.dumps(to_dict(binding), sort_keys=True, separators=(",", ":"))

def state(bm):
    return [f"{key}|{canonical(binding)}" for key, binding in bm]

results = {}

results["parse_key"] = [list(Binding(key, "action").parse_key()) for key in data["parse_keys"]]

with_key = []
for item in data["with_key"]:
    binding = Binding(item["key"], "action", key_display=item.get("key_display"))
    updated = binding.with_key(item["new_key"], item.get("new_key_display"))
    with_key.append(to_dict(updated))
results["with_key"] = with_key

maps = [BindingsMap([convert(entry) for entry in entries]) for entries in data["maps"]]
merged = BindingsMap.merge(maps)
results["merged"] = state(merged)

bm = BindingsMap([convert(entry) for entry in data["bindings"]])
keymap_result = bm.apply_keymap(data["keymap"])
results["keymap_state"] = state(bm)
results["keymap_clashed"] = sorted(canonical(binding) for binding in keymap_result.clashed_bindings)

bm.bind(
    data["bind_keys"],
    data["bind_action"],
    description=data["bind_description"],
    show=data["bind_show"],
    key_display=data.get("bind_key_display"),
    priority=data["bind_priority"],
)
results["after_bind"] = state(bm)
results["shown"] = [canonical(binding) for binding in bm.shown_keys]
try:
    bm.get_bindings_for_key(data["missing_key"])
    results["missing"] = None
except Exception as error:
    results["missing"] = type(error).__name__
results["get_present"] = [canonical(binding) for binding in bm.get_bindings_for_key(data["present_key"])]
print(json.dumps(results))
`

type oracleBindingsMapResult struct {
	ParseKey      [][]any          `json:"parse_key"`
	WithKey       []map[string]any `json:"with_key"`
	Merged        []string         `json:"merged"`
	KeymapState   []string         `json:"keymap_state"`
	KeymapClashed []string         `json:"keymap_clashed"`
	AfterBind     []string         `json:"after_bind"`
	Shown         []string         `json:"shown"`
	Missing       string           `json:"missing"`
	GetPresent    []string         `json:"get_present"`
}

func oracleBindingCanonical(binding txbinding.Binding) string {
	data, err := json.Marshal(oracleBindingToMap(binding))
	if err != nil {
		panic(err)
	}
	return string(data)
}

func oracleBindingsMapState(bm *txbinding.BindingsMap) []string {
	pairs := bm.Iter()
	state := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		state = append(state, pair.Key+"|"+oracleBindingCanonical(pair.Binding))
	}
	return state
}

func TestOracleBindingsMap(t *testing.T) {
	parseKeys := []string{"a", "ctrl+a", "ctrl+shift+a", "ctrl++", "+", "a+b+c", ""}
	withKeyItems := []map[string]any{
		{"key": "a", "key_display": "A", "new_key": "b", "new_key_display": "B"},
		{"key": "a", "key_display": "A", "new_key": "b"},
		{"key": "a", "new_key": "b", "new_key_display": nil},
	}
	maps := [][]any{
		{
			[]string{"q", "quit", "Quit"},
			map[string]any{"key": "ctrl+c", "action": "quit", "description": "Quit", "id": "quit"},
			map[string]any{"key": "a", "action": "left", "description": "Left", "id": "left"},
		},
		{
			map[string]any{"key": "b", "action": "right", "description": "Right", "id": "right"},
			[]string{"x", "noop", "Noop"},
			[]string{"j,down", "cursor_down", "Down"},
		},
	}
	bindings := []any{
		map[string]any{"key": "q", "action": "quit", "description": "Quit", "id": "quit"},
		map[string]any{"key": "ctrl+c", "action": "quit", "description": "Quit", "id": "quit"},
		map[string]any{"key": "a", "action": "left", "description": "Left", "id": "left"},
		map[string]any{"key": "b", "action": "right", "description": "Right", "id": "right"},
		map[string]any{"key": "x", "action": "noop", "description": "Noop"},
		map[string]any{"key": "j", "action": "cursor_down", "description": "Down", "id": "down"},
		map[string]any{"key": "down", "action": "cursor_down", "description": "Down", "id": "down"},
		map[string]any{"key": "k", "action": "cursor_up", "description": "Up", "id": "up"},
		map[string]any{"key": "up", "action": "cursor_up", "description": "Up", "id": "up"},
		map[string]any{
			"key": "d", "action": "delete", "description": "Delete", "id": "delete",
			"priority": true, "key_display": "Del", "tooltip": "Delete it", "system": true,
			"group": map[string]any{"description": "Editing", "compact": true},
		},
	}
	keymap := map[string]string{
		"quit":   "ctrl+q",
		"left":   "h",
		"right":  "h",
		"down":   "j,k",
		"delete": "backspace",
	}
	input := struct {
		ParseKeys       []string          `json:"parse_keys"`
		WithKey         []map[string]any  `json:"with_key"`
		Maps            [][]any           `json:"maps"`
		Bindings        []any             `json:"bindings"`
		Keymap          map[string]string `json:"keymap"`
		BindKeys        string            `json:"bind_keys"`
		BindAction      string            `json:"bind_action"`
		BindDescription string            `json:"bind_description"`
		BindShow        bool              `json:"bind_show"`
		BindKeyDisplay  string            `json:"bind_key_display"`
		BindPriority    bool              `json:"bind_priority"`
		MissingKey      string            `json:"missing_key"`
		PresentKey      string            `json:"present_key"`
	}{
		ParseKeys: parseKeys, WithKey: withKeyItems, Maps: maps, Bindings: bindings, Keymap: keymap,
		BindKeys: "f,shift+f", BindAction: "find", BindDescription: "Find", BindShow: true,
		BindKeyDisplay: "F", BindPriority: true, MissingKey: "zzz", PresentKey: "h",
	}
	want := oracleCall[oracleBindingsMapResult](t, oracleBindingsMapScript, input)

	// Binding.parse_key / with_key.
	for index, key := range parseKeys {
		modifiers, actual := txbinding.NewBinding(key, "action").ParseKey()
		if modifiers == nil {
			modifiers = []string{}
		}
		expected := want.ParseKey[index]
		expectedModifiers := make([]string, 0)
		if rawModifiers, ok := expected[0].([]any); ok {
			for _, raw := range rawModifiers {
				expectedModifiers = append(expectedModifiers, raw.(string))
			}
		}
		expectedKey, _ := expected[1].(string)
		if !equalStringSlices(modifiers, expectedModifiers) || actual != expectedKey {
			t.Errorf("ParseKey(%q) = (%v, %q), want (%v, %q)", key, modifiers, actual, expectedModifiers, expectedKey)
		}
	}
	for index, item := range withKeyItems {
		binding := txbinding.NewBinding(item["key"].(string), "action")
		if keyDisplay, ok := item["key_display"].(string); ok {
			binding = txbinding.NewBinding(item["key"].(string), "action", txbinding.WithBindingKeyDisplay(keyDisplay))
		}
		var newDisplay *string
		if value, ok := item["new_key_display"].(string); ok {
			newDisplay = &value
		}
		updated := binding.WithKey(item["new_key"].(string), newDisplay)
		got := oracleBindingToMap(updated)
		if !reflect.DeepEqual(got, want.WithKey[index]) {
			t.Errorf("WithKey(%v) mismatch:\n  Go: %v\n  Py: %v", item, got, want.WithKey[index])
		}
	}

	// Merge.
	goMaps := make([]*txbinding.BindingsMap, 0, len(maps))
	for _, entries := range maps {
		bm, err := txbinding.NewBindingsMap(oracleBindingTypes(entries)...)
		if err != nil {
			t.Fatalf("NewBindingsMap: %v", err)
		}
		goMaps = append(goMaps, bm)
	}
	merged := txbinding.BindingsMapMerge(goMaps)
	if got := oracleBindingsMapState(merged); !equalStringSlices(got, want.Merged) {
		t.Errorf("Merge state mismatch:\n  Go: %v\n  Py: %v", got, want.Merged)
	}

	// ApplyKeymap.
	bm, err := txbinding.NewBindingsMap(oracleBindingTypes(bindings)...)
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	keymapResult := bm.ApplyKeymap(keymap)
	if got := oracleBindingsMapState(bm); !equalStringSlices(got, want.KeymapState) {
		t.Errorf("ApplyKeymap state mismatch:\n  Go: %v\n  Py: %v", got, want.KeymapState)
	}
	clashed := make([]string, 0, len(keymapResult.ClashedBindings))
	for _, binding := range keymapResult.ClashedBindings {
		clashed = append(clashed, oracleBindingCanonical(binding))
	}
	sort.Strings(clashed)
	if !equalStringSlices(clashed, want.KeymapClashed) {
		t.Errorf("ApplyKeymap clashed mismatch:\n  Go: %v\n  Py: %v", clashed, want.KeymapClashed)
	}

	// Bind, ShownKeys, GetBindingsForKey.
	bm.Bind("f,shift+f", "find",
		txbinding.WithBindingDescription("Find"),
		txbinding.WithBindingShow(true),
		txbinding.WithBindingKeyDisplay("F"),
		txbinding.WithBindingPriority(true),
	)
	if got := oracleBindingsMapState(bm); !equalStringSlices(got, want.AfterBind) {
		t.Errorf("after Bind state mismatch:\n  Go: %v\n  Py: %v", got, want.AfterBind)
	}
	shown := make([]string, 0, len(bm.ShownKeys()))
	for _, binding := range bm.ShownKeys() {
		shown = append(shown, oracleBindingCanonical(binding))
	}
	if !equalStringSlices(shown, want.Shown) {
		t.Errorf("ShownKeys mismatch:\n  Go: %v\n  Py: %v", shown, want.Shown)
	}
	if _, keyErr := bm.GetBindingsForKey("zzz"); keyErr == nil {
		t.Errorf("GetBindingsForKey(zzz) should fail")
	} else if _, ok := errors.AsType[*txbinding.NoBinding](keyErr); !ok {
		t.Errorf("GetBindingsForKey(zzz) error = %T, want *NoBinding", keyErr)
	}
	present, err := bm.GetBindingsForKey("h")
	if err != nil {
		t.Fatalf("GetBindingsForKey(h): %v", err)
	}
	gotPresent := make([]string, 0, len(present))
	for _, binding := range present {
		gotPresent = append(gotPresent, oracleBindingCanonical(binding))
	}
	if !equalStringSlices(gotPresent, want.GetPresent) {
		t.Errorf("GetBindingsForKey(h) mismatch:\n  Go: %v\n  Py: %v", gotPresent, want.GetPresent)
	}
}

func oracleBindingTypes(entries []any) []txbinding.BindingType {
	result := make([]txbinding.BindingType, len(entries))
	for index, entry := range entries {
		result[index] = oracleBindingType(entry)
	}
	return result
}

// ---------------------------------------------------------------------------
// Cache (LRUCache / FIFOCache)
// ---------------------------------------------------------------------------

const oracleCacheScript = `
import json, sys
from textual.cache import LRUCache, FIFOCache

data = json.load(sys.stdin)

def run(cache_class, scenario):
    cache = cache_class(scenario["maxsize"])
    out = []
    for op in scenario["ops"]:
        kind = op[0]
        if kind == "set":
            cache.set(int(op[1]), op[2])
            out.append("None")
        elif kind == "get":
            out.append(str(cache.get(int(op[1]), "DEFAULT")))
        elif kind == "getitem":
            try:
                out.append(str(cache[int(op[1])]))
            except KeyError:
                out.append("KeyError")
        elif kind == "contains":
            out.append(str(int(op[1]) in cache))
        elif kind == "discard":
            if not hasattr(cache, "discard"):
                out.append("SKIP")
                continue
            cache.discard(int(op[1]))
            out.append("None")
        elif kind == "clear":
            cache.clear()
            out.append("None")
        elif kind == "grow":
            if not hasattr(cache, "grow"):
                out.append("SKIP")
                continue
            cache.grow(int(op[1]))
            out.append("None")
        elif kind == "len":
            out.append(str(len(cache)))
        elif kind == "keys":
            out.append(",".join(str(key) for key in cache.keys()))
        elif kind == "maxsize":
            if not hasattr(cache, "maxsize"):
                out.append("SKIP")
                continue
            out.append(str(cache.maxsize))
        elif kind == "bool":
            out.append(str(bool(cache)))
    return {
        "out": out,
        "keys": [int(key) for key in cache.keys()],
        "len": len(cache),
        "hits": cache.hits,
        "misses": cache.misses,
        "maxsize": cache.maxsize if hasattr(cache, "maxsize") else None,
    }

print(json.dumps([
    {"lru": run(LRUCache, scenario), "fifo": run(FIFOCache, scenario)}
    for scenario in data
]))
`

type oracleCacheState struct {
	Out     []string `json:"out"`
	Keys    []int    `json:"keys"`
	Len     int      `json:"len"`
	Hits    int      `json:"hits"`
	Misses  int      `json:"misses"`
	Maxsize *int     `json:"maxsize"`
}

type oracleCacheScenarioResult struct {
	LRU  oracleCacheState `json:"lru"`
	FIFO oracleCacheState `json:"fifo"`
}

func oracleCacheScenarios() []map[string]any {
	return []map[string]any{
		{
			"maxsize": 3,
			"ops": []any{
				[]any{"set", 1, "a"},
				[]any{"set", 2, "b"},
				[]any{"set", 3, "c"},
				[]any{"keys"},
				[]any{"get", 1},
				[]any{"set", 4, "d"},
				[]any{"keys"},
				[]any{"contains", 2},
				[]any{"get", 3},
				[]any{"set", 3, "z"},
				[]any{"get", 3},
				[]any{"keys"},
				[]any{"get", 99},
				[]any{"getitem", 99},
				[]any{"getitem", 1},
				[]any{"discard", 1},
				[]any{"keys"},
				[]any{"len"},
				[]any{"bool"},
				[]any{"set", 5, "e"},
				[]any{"set", 6, "f"},
				[]any{"keys"},
				[]any{"clear"},
				[]any{"keys"},
				[]any{"bool"},
				[]any{"grow", 5},
				[]any{"maxsize"},
				[]any{"set", 7, "g"},
				[]any{"set", 8, "h"},
				[]any{"set", 9, "i"},
				[]any{"set", 10, "j"},
				[]any{"set", 11, "k"},
				[]any{"keys"},
				[]any{"len"},
				[]any{"set", 11, "z"},
				[]any{"get", 11},
				[]any{"discard", 7},
				[]any{"discard", 7},
				[]any{"keys"},
			},
		},
		{
			"maxsize": 1,
			"ops": []any{
				[]any{"set", 1, "a"},
				[]any{"set", 2, "b"},
				[]any{"keys"},
				[]any{"get", 1},
				[]any{"get", 2},
				[]any{"len"},
				[]any{"bool"},
			},
		},
		{
			"maxsize": 0,
			"ops": []any{
				[]any{"keys"},
				[]any{"len"},
				[]any{"bool"},
				[]any{"get", 1},
				[]any{"set", 1, "a"},
				[]any{"keys"},
				[]any{"len"},
				[]any{"maxsize"},
			},
		},
	}
}

func oracleRunLRU(scenario map[string]any) oracleCacheState {
	maxsize := scenario["maxsize"].(int)
	cache := txpycompat.NewLRUCache[int, string](maxsize)
	state := oracleCacheState{}
	for _, rawOp := range scenario["ops"].([]any) {
		op := rawOp.([]any)
		kind := op[0].(string)
		switch kind {
		case "set":
			cache.Set(op[1].(int), op[2].(string))
			state.Out = append(state.Out, "None")
		case "get":
			if value, ok := cache.Get(op[1].(int)); ok {
				state.Out = append(state.Out, value)
			} else {
				state.Out = append(state.Out, "DEFAULT")
			}
		case "getitem":
			if value, ok := cache.Get(op[1].(int)); ok {
				state.Out = append(state.Out, value)
			} else {
				state.Out = append(state.Out, "KeyError")
			}
		case "contains":
			state.Out = append(state.Out, pyBoolString(cache.Contains(op[1].(int))))
		case "discard":
			cache.Discard(op[1].(int))
			state.Out = append(state.Out, "None")
		case "clear":
			cache.Clear()
			state.Out = append(state.Out, "None")
		case "grow":
			cache.Grow(op[1].(int))
			state.Out = append(state.Out, "None")
		case "len":
			state.Out = append(state.Out, strconv.Itoa(cache.Len()))
		case "keys":
			state.Out = append(state.Out, oracleIntKeysString(cache.Keys()))
		case "maxsize":
			state.Out = append(state.Out, strconv.Itoa(cache.MaxSize))
		case "bool":
			state.Out = append(state.Out, pyBoolString(!cache.IsEmpty()))
		default:
			panic("unknown cache op " + kind)
		}
	}
	state.Keys = cache.Keys()
	state.Len = cache.Len()
	state.Hits = cache.Hits
	state.Misses = cache.Misses
	state.Maxsize = &cache.MaxSize
	return state
}

func oracleRunFIFO(scenario map[string]any) oracleCacheState {
	maxsize := scenario["maxsize"].(int)
	cache := txpycompat.NewFIFOCache[int, string](maxsize)
	state := oracleCacheState{}
	for _, rawOp := range scenario["ops"].([]any) {
		op := rawOp.([]any)
		kind := op[0].(string)
		switch kind {
		case "set":
			cache.Set(op[1].(int), op[2].(string))
			state.Out = append(state.Out, "None")
		case "get":
			if value, ok := cache.Get(op[1].(int)); ok {
				state.Out = append(state.Out, value)
			} else {
				state.Out = append(state.Out, "DEFAULT")
			}
		case "getitem":
			if value, ok := cache.Get(op[1].(int)); ok {
				state.Out = append(state.Out, value)
			} else {
				state.Out = append(state.Out, "KeyError")
			}
		case "contains":
			state.Out = append(state.Out, pyBoolString(cache.Contains(op[1].(int))))
		case "discard", "grow":
			// Python's FIFOCache has no discard or grow method.
			state.Out = append(state.Out, "SKIP")
		case "clear":
			cache.Clear()
			state.Out = append(state.Out, "None")
		case "len":
			state.Out = append(state.Out, strconv.Itoa(cache.Len()))
		case "keys":
			state.Out = append(state.Out, oracleIntKeysString(cache.Keys()))
		case "maxsize":
			state.Out = append(state.Out, "SKIP")
		case "bool":
			state.Out = append(state.Out, pyBoolString(!cache.IsEmpty()))
		default:
			panic("unknown cache op " + kind)
		}
	}
	state.Keys = cache.Keys()
	state.Len = cache.Len()
	state.Hits = cache.Hits
	state.Misses = cache.Misses
	state.Maxsize = nil
	return state
}

func oracleIntKeysString(keys []int) string {
	parts := make([]string, len(keys))
	for index, key := range keys {
		parts[index] = strconv.Itoa(key)
	}
	return strings.Join(parts, ",")
}

func TestOracleCache(t *testing.T) {
	scenarios := oracleCacheScenarios()
	// Python's FIFOCache has no discard/grow/maxsize attribute, so the FIFO
	// oracle script would fail on those operations. Run the full scenarios
	// against LRUCache and a reduced operation set against FIFOCache.
	want := oracleCall[[]oracleCacheScenarioResult](t, oracleCacheScript, scenarios)
	if len(want) != len(scenarios) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(scenarios))
	}
	for index, scenario := range scenarios {
		gotLRU := oracleRunLRU(scenario)
		if !reflect.DeepEqual(gotLRU, want[index].LRU) {
			t.Errorf("scenario %d LRU mismatch:\n  Go: %+v\n  Py: %+v", index, gotLRU, want[index].LRU)
		}
		gotFIFO := oracleRunFIFO(scenario)
		if !reflect.DeepEqual(gotFIFO, want[index].FIFO) {
			t.Errorf("scenario %d FIFO mismatch:\n  Go: %+v\n  Py: %+v", index, gotFIFO, want[index].FIFO)
		}
	}
}

// ---------------------------------------------------------------------------
// Slugs
// ---------------------------------------------------------------------------

const oracleSlugScript = `
import json, sys
from textual._slug import slug, TrackedSlugs, slug_for_tcss_id

data = json.load(sys.stdin)
tracked = TrackedSlugs()
print(json.dumps({
    "slug": [slug(text) for text in data["texts"]],
    "tracked": [tracked.slug(text) for text in data["tracked"]],
    "tcss": [slug_for_tcss_id(text) for text in data["tcss"]],
}))
`

type oracleSlugResult struct {
	Slug    []string `json:"slug"`
	Tracked []string `json:"tracked"`
	TCSS    []string `json:"tcss"`
}

func TestOracleSlug(t *testing.T) {
	texts := []string{
		"", "  Hello World  ", "Hello, World!", "foo_bar-baz", "Café au lait",
		"a/b?c=d&e", "100% done", "naïve", "A  B\tC\nD", "hello 😀 world",
		"über", "İstanbul", "Straße", "multiple---dashes", " leading and trailing ",
		"CAPS", "a.b~c_d-e/f", "x y z", "ΑΒΓ αβγ", "日本語 テスト", "ﬁ ligature",
		"① ②", "foo\tbar", "a\u200db", "❤️ love", "1+1=2", "~/.config", "already-slug",
	}
	tracked := []string{"Hello World", "Hello World", "Hello World", "Other", "Hello World", "Hello World"}
	tcss := []string{
		"", "Hello World", "hello world", "Foo Bar Baz", "123abc", "-dash", "a_b",
		"A.B", "Café", "über", "日本語", "😀", "Straße", "foo/bar", "foo  bar",
		"1", "a1-b2", "ẞ", "Mixed CASE 123", "a-b_c", "!", "0", "9lives",
	}
	input := struct {
		Texts   []string `json:"texts"`
		Tracked []string `json:"tracked"`
		TCSS    []string `json:"tcss"`
	}{Texts: texts, Tracked: tracked, TCSS: tcss}
	want := oracleCall[oracleSlugResult](t, oracleSlugScript, input)

	for index, text := range texts {
		if got := txpycompat.Slug(text); got != want.Slug[index] {
			t.Errorf("Slug(%q) = %q, want %q", text, got, want.Slug[index])
		}
	}
	trackedSlugs := txpycompat.NewTrackedSlugs()
	for index, text := range tracked {
		if got := trackedSlugs.Slug(text); got != want.Tracked[index] {
			t.Errorf("TrackedSlugs.Slug(%q) = %q, want %q", text, got, want.Tracked[index])
		}
	}
	for index, text := range tcss {
		if got := txpycompat.SlugForTCSSID(text); got != want.TCSS[index] {
			t.Errorf("SlugForTCSSID(%q) = %q, want %q", text, got, want.TCSS[index])
		}
	}
}

// ---------------------------------------------------------------------------
// Timers
// ---------------------------------------------------------------------------

const oracleTimerScript = `
import asyncio, json, sys
from types import SimpleNamespace
from textual.timer import Timer
from textual._context import active_app

class Target:
    def __init__(self):
        self.events = []
    def post_message(self, message):
        self.events.append(message)
        return True
    def __repr__(self):
        return "Target()"

async def run_case(case):
    calls = []
    target = Target()
    holder = {}
    repeat = case.get("repeat")
    def callback():
        calls.append(1)
        if repeat is None and len(calls) >= case.get("stop_after", 3):
            holder["timer"].stop()
    kwargs = {"callback": callback, "repeat": repeat, "skip": False}
    if case.get("name") is not None:
        kwargs["name"] = case["name"]
    timer = Timer(target, float(case["interval"]), **kwargs)
    holder["timer"] = timer
    timer._start()
    task = timer._task
    if task is not None:
        await asyncio.gather(task, return_exceptions=True)
    return {"count": len(calls), "name": timer.name}

async def run_event_case(case):
    target = Target()
    timer = Timer(target, float(case["interval"]), repeat=case.get("repeat"), skip=False, name=case.get("name"))
    timer._start()
    task = timer._task
    if task is not None:
        await asyncio.gather(task, return_exceptions=True)
    return {
        "counts": [event.count for event in target.events],
        "name": timer.name,
        "event_names": [event.timer.name for event in target.events],
    }

async def main():
    data = json.loads(sys.stdin.buffer.read().decode("utf-8"))
    token = active_app.set(SimpleNamespace(_exit=False, _handle_exception=lambda e: None, features=frozenset(), _is_devtools_connected=False))
    try:
        results = {"repr": [], "callbacks": [], "events": []}
        for item in data["repr"]:
            kwargs = {}
            if item.get("name") is not None:
                kwargs["name"] = item["name"]
            if item.get("repeat") is not None:
                kwargs["repeat"] = item["repeat"]
            timer = Timer(Target(), float(item["interval"]), **kwargs)
            results["repr"].append(repr(timer))
        for case in data["callbacks"]:
            results["callbacks"].append(await run_case(case))
        for case in data["events"]:
            results["events"].append(await run_event_case(case))
        print(json.dumps(results))
    finally:
        active_app.reset(token)

asyncio.run(main())
`

type oracleTimerReprCase struct {
	Interval float64 `json:"interval"`
	Name     *string `json:"name"`
	Repeat   *int    `json:"repeat"`
}

type oracleTimerCallbackCase struct {
	Interval  float64 `json:"interval"`
	Name      *string `json:"name"`
	Repeat    *int    `json:"repeat"`
	StopAfter int     `json:"stop_after,omitempty"`
}

type oracleTimerCallbackResult struct {
	Count int    `json:"count"`
	Name  string `json:"name"`
}

type oracleTimerEventResult struct {
	Counts     []int    `json:"counts"`
	Name       string   `json:"name"`
	EventNames []string `json:"event_names"`
}

type oracleTimerResult struct {
	Repr      []string                    `json:"repr"`
	Callbacks []oracleTimerCallbackResult `json:"callbacks"`
	Events    []oracleTimerEventResult    `json:"events"`
}

type oracleTimerTarget struct {
	events []*TimerEvent
}

func (t *oracleTimerTarget) PostMessage(message any) bool {
	if event, ok := message.(*TimerEvent); ok {
		t.events = append(t.events, event)
	}
	return true
}

func TestOracleTimer(t *testing.T) {
	nameX := "x"
	nameN := "n"
	nameCustom := "custom"
	nameEvent := "ev"
	repeat0 := 0
	repeat1 := 1
	repeat2 := 2
	reprCases := []oracleTimerReprCase{
		{Interval: 0.5},
		{Interval: 0.5, Name: &nameX},
		{Interval: 0.5, Repeat: &repeat2},
		{Interval: 1.0, Name: &nameN, Repeat: &repeat0},
		{Interval: 0.25},
	}
	callbackCases := []oracleTimerCallbackCase{
		{Interval: 0.005, Repeat: &repeat0},
		{Interval: 0.005, Repeat: &repeat1},
		{Interval: 0.005, Repeat: &repeat2},
		{Interval: 0.005, StopAfter: 3},
		{Interval: 0.005, Repeat: &repeat1, Name: &nameCustom},
	}
	eventCases := []oracleTimerCallbackCase{
		{Interval: 0.005, Repeat: &repeat2},
		{Interval: 0.005, Repeat: &repeat0, Name: &nameEvent},
	}
	input := struct {
		Repr      []oracleTimerReprCase     `json:"repr"`
		Callbacks []oracleTimerCallbackCase `json:"callbacks"`
		Events    []oracleTimerCallbackCase `json:"events"`
	}{Repr: reprCases, Callbacks: callbackCases, Events: eventCases}
	want := oracleCall[oracleTimerResult](t, oracleTimerScript, input)

	for index, testCase := range reprCases {
		options := []TimerOption{}
		if testCase.Name != nil {
			options = append(options, WithTimerName(*testCase.Name))
		}
		if testCase.Repeat != nil {
			options = append(options, WithTimerRepeat(*testCase.Repeat))
		}
		timer := NewTimer(nil, testCase.Interval, options...)
		if got := timer.String(); got != want.Repr[index] {
			t.Errorf("Timer.String(%+v) = %q, want %q", testCase, got, want.Repr[index])
		}
	}

	for index, testCase := range callbackCases {
		calls := 0
		var timer *Timer
		options := []TimerOption{
			WithTimerSkip(false),
			WithTimerCallback(func() {
				calls++
				if testCase.Repeat == nil && calls >= testCase.StopAfter {
					timer.Stop()
				}
			}),
		}
		if testCase.Name != nil {
			options = append(options, WithTimerName(*testCase.Name))
		}
		if testCase.Repeat != nil {
			options = append(options, WithTimerRepeat(*testCase.Repeat))
		}
		timer = NewTimer(nil, testCase.Interval, options...)
		timer.Start()
		timer.Wait()
		got := oracleTimerCallbackResult{Count: calls, Name: timer.Name}
		if got != want.Callbacks[index] {
			t.Errorf("timer callback case %d (%+v): Go %+v, Python %+v", index, testCase, got, want.Callbacks[index])
		}
	}

	for index, testCase := range eventCases {
		target := &oracleTimerTarget{}
		options := []TimerOption{WithTimerSkip(false)}
		if testCase.Name != nil {
			options = append(options, WithTimerName(*testCase.Name))
		}
		if testCase.Repeat != nil {
			options = append(options, WithTimerRepeat(*testCase.Repeat))
		}
		timer := NewTimer(target, testCase.Interval, options...)
		timer.Start()
		timer.Wait()
		counts := make([]int, len(target.events))
		eventNames := make([]string, len(target.events))
		for eventIndex, event := range target.events {
			counts[eventIndex] = event.Count
			eventNames[eventIndex] = event.Timer.Name
		}
		got := oracleTimerEventResult{Counts: counts, Name: timer.Name, EventNames: eventNames}
		expected := want.Events[index]
		if !equalIntSlices(got.Counts, expected.Counts) || got.Name != expected.Name || !equalStringSlices(got.EventNames, expected.EventNames) {
			t.Errorf("timer event case %d (%+v): Go %+v, Python %+v", index, testCase, got, expected)
		}
	}
}

func equalIntSlices(first, second []int) bool {
	if len(first) != len(second) {
		return false
	}
	for index := range first {
		if first[index] != second[index] {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Message metadata (handler names, bubble/verbose flags, event categories)
// ---------------------------------------------------------------------------

const oracleMessageMetaScript = `
import json, sys
from textual import events, messages
from textual.message import Message

classes = {}
for module in (events, messages):
    for name in dir(module):
        value = getattr(module, name)
        if isinstance(value, type) and issubclass(value, Message):
            classes.setdefault(name, value)

names = json.load(sys.stdin)
results = []
for name in names:
    cls = classes[name]
    results.append({
        "name": name,
        "handler_name": cls.handler_name,
        "bubble": bool(cls.bubble),
        "verbose": bool(cls.verbose),
        "no_dispatch": bool(cls.no_dispatch),
        "namespace": cls.namespace,
        "allow_selector_match": sorted(cls.ALLOW_SELECTOR_MATCH),
        "is_event": issubclass(cls, events.Event),
        "is_input_event": issubclass(cls, events.InputEvent),
        "is_mouse_event": issubclass(cls, events.MouseEvent),
    })
print(json.dumps(results))
`

type oracleMessageMetaResult struct {
	Name               string   `json:"name"`
	HandlerName        string   `json:"handler_name"`
	Bubble             bool     `json:"bubble"`
	Verbose            bool     `json:"verbose"`
	NoDispatch         bool     `json:"no_dispatch"`
	Namespace          string   `json:"namespace"`
	AllowSelectorMatch []string `json:"allow_selector_match"`
	IsEvent            bool     `json:"is_event"`
	IsInputEvent       bool     `json:"is_input_event"`
	IsMouseEvent       bool     `json:"is_mouse_event"`
}

// oracleEmbedsType reports whether struct type t embeds target directly or
// transitively (approximating Python's issubclass for the event hierarchy).
func oracleEmbedsType(t, target reflect.Type) bool {
	if t == nil {
		return false
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == target {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for index := 0; index < t.NumField(); index++ {
		field := t.Field(index)
		if !field.Anonymous {
			continue
		}
		if oracleEmbedsType(field.Type, target) {
			return true
		}
	}
	return false
}

func TestOracleMessageMetadata(t *testing.T) {
	type metaEntry struct {
		name string
		typ  reflect.Type
	}
	entries := []metaEntry{
		{"Event", reflect.TypeOf((*Event)(nil))},
		{"Callback", reflect.TypeOf((*Callback)(nil))},
		{"CursorPosition", reflect.TypeOf((*CursorPosition)(nil))},
		{"Load", reflect.TypeOf((*LoadEvent)(nil))},
		{"Idle", reflect.TypeOf((*Idle)(nil))},
		{"Action", reflect.TypeOf((*Action)(nil))},
		{"Resize", reflect.TypeOf((*Resize)(nil))},
		{"Compose", reflect.TypeOf((*Compose)(nil))},
		{"Mount", reflect.TypeOf((*Mount)(nil))},
		{"Unmount", reflect.TypeOf((*Unmount)(nil))},
		{"Show", reflect.TypeOf((*Show)(nil))},
		{"Hide", reflect.TypeOf((*Hide)(nil))},
		{"Ready", reflect.TypeOf((*Ready)(nil))},
		{"MouseCapture", reflect.TypeOf((*MouseCapture)(nil))},
		{"MouseRelease", reflect.TypeOf((*MouseRelease)(nil))},
		{"InputEvent", reflect.TypeOf((*InputEvent)(nil))},
		{"Key", reflect.TypeOf((*Key)(nil))},
		{"MouseEvent", reflect.TypeOf((*MouseEvent)(nil))},
		{"MouseMove", reflect.TypeOf((*MouseMove)(nil))},
		{"MouseDown", reflect.TypeOf((*MouseDown)(nil))},
		{"MouseUp", reflect.TypeOf((*MouseUp)(nil))},
		{"MouseScrollDown", reflect.TypeOf((*MouseScrollDown)(nil))},
		{"MouseScrollUp", reflect.TypeOf((*MouseScrollUp)(nil))},
		{"MouseScrollRight", reflect.TypeOf((*MouseScrollRight)(nil))},
		{"MouseScrollLeft", reflect.TypeOf((*MouseScrollLeft)(nil))},
		{"Click", reflect.TypeOf((*Click)(nil))},
		{"Timer", reflect.TypeOf((*timerEventMessage)(nil))},
		{"Enter", reflect.TypeOf((*Enter)(nil))},
		{"Leave", reflect.TypeOf((*Leave)(nil))},
		{"Focus", reflect.TypeOf((*Focus)(nil))},
		{"Blur", reflect.TypeOf((*Blur)(nil))},
		{"AppFocus", reflect.TypeOf((*AppFocus)(nil))},
		{"AppBlur", reflect.TypeOf((*AppBlur)(nil))},
		{"DescendantFocus", reflect.TypeOf((*DescendantFocus)(nil))},
		{"DescendantBlur", reflect.TypeOf((*DescendantBlur)(nil))},
		{"Paste", reflect.TypeOf((*Paste)(nil))},
		{"ScreenResume", reflect.TypeOf((*ScreenResume)(nil))},
		{"ScreenSuspend", reflect.TypeOf((*ScreenSuspend)(nil))},
		{"Print", reflect.TypeOf((*Print)(nil))},
		{"DeliveryComplete", reflect.TypeOf((*DeliveryComplete)(nil))},
		{"DeliveryFailed", reflect.TypeOf((*DeliveryFailed)(nil))},
		{"TextSelected", reflect.TypeOf((*TextSelected)(nil))},
		{"CloseMessages", reflect.TypeOf((*closeMessagesMessage)(nil))},
		{"InvokeLater", reflect.TypeOf((*invokeLaterMessage)(nil))},
		{"Prompt", reflect.TypeOf((*promptMessage)(nil))},
		{"TerminalSupportsSynchronizedOutput", reflect.TypeOf((*TerminalSupportsSynchronizedOutput)(nil))},
		{"InBandWindowResize", reflect.TypeOf((*InBandWindowResize)(nil))},
	}
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.name
	}
	want := oracleCall[[]oracleMessageMetaResult](t, oracleMessageMetaScript, names)
	if len(want) != len(entries) {
		t.Fatalf("oracle returned %d results, want %d", len(want), len(entries))
	}

	eventType := reflect.TypeOf(Event{})
	inputEventType := reflect.TypeOf(InputEvent{})
	mouseEventType := reflect.TypeOf(MouseEvent{})

	// The internal message types register their metadata when constructed.
	newCloseMessagesMessage()
	newInvokeLaterMessage(func() error { return nil })
	newPromptMessage()

	for index, entry := range entries {
		meta := MessageMetaFor(entry.typ)
		expected := want[index]
		allow := append([]string(nil), meta.AllowSelectorMatch...)
		if allow == nil {
			allow = []string{}
		}
		got := oracleMessageMetaResult{
			Name:               entry.name,
			HandlerName:        meta.HandlerName,
			Bubble:             meta.Bubble,
			Verbose:            meta.Verbose,
			NoDispatch:         meta.NoDispatch,
			Namespace:          meta.Namespace,
			AllowSelectorMatch: allow,
			IsEvent:            oracleEmbedsType(entry.typ, eventType),
			IsInputEvent:       oracleEmbedsType(entry.typ, inputEventType),
			IsMouseEvent:       oracleEmbedsType(entry.typ, mouseEventType),
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("%s metadata mismatch:\n  Go: %+v\n  Py: %+v", entry.name, got, expected)
		}
	}
}

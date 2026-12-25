package textual

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	richcolor "github.com/chhongzh/go-rich/color"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
	txvalidation "github.com/chhongzh/go-textualize/validation"
)

// ---------------------------------------------------------------------------
// Test types and helpers
// ---------------------------------------------------------------------------

// DomTestNode is a minimal DOMNode subclass, the Go equivalent of
// `class TestNode(DOMNode): pass`.
type DomTestNode struct {
	DOMNode
}

func newDOMTestNode(options ...DOMNodeOption) *DomTestNode {
	node := &DomTestNode{}
	node.Init(node, nil, options...)
	return node
}

func domTestMustAdd(t *testing.T, parent *DomTestNode, children ...any) {
	t.Helper()
	for _, child := range children {
		if err := parent.AddChild(child); err != nil {
			t.Fatalf("AddChild(%s): %v", domRepr(child), err)
		}
	}
}

func domTestIDs(nodes []any) []string {
	ids := make([]string, len(nodes))
	for index, node := range nodes {
		if child := domNodeOf(node); child != nil {
			ids[index] = child.ID()
		}
	}
	return ids
}

// DomTestScreen is recognised as a Screen by DOMNode.Screen via IsScreen.
type DomTestScreen struct {
	DOMNode
}

func newDOMTestScreen() *DomTestScreen {
	screen := &DomTestScreen{}
	screen.Init(screen, nil)
	return screen
}

func (s *DomTestScreen) IsScreen() bool { return true }

// DomTestOrderNode has a sort order used by SortChildren.
type DomTestOrderNode struct {
	DOMNode
	Order int
}

func newDOMTestOrderNode(order int, id string) *DomTestOrderNode {
	node := &DomTestOrderNode{Order: order}
	options := []DOMNodeOption{}
	if id != "" {
		options = append(options, WithDOMID(id))
	}
	node.Init(node, nil, options...)
	return node
}

func (n *DomTestOrderNode) SortOrder() int { return n.Order }

// DomTestPseudoNode defines pseudo classes depending on CSS classes.
type DomTestPseudoNode struct {
	DOMNode
}

func newDOMTestPseudoNode(options ...DOMNodeOption) *DomTestPseudoNode {
	node := &DomTestPseudoNode{}
	node.Init(node, nil, options...)
	return node
}

func (n *DomTestPseudoNode) DOMPseudoClasses() map[string]func(*DOMNode) bool {
	return map[string]func(*DOMNode) bool{
		"focus":    func(d *DOMNode) bool { return d.HasClass("focused") },
		"disabled": func(d *DOMNode) bool { return d.HasClass("disabled") },
	}
}

// DomTestA / DomTestB / DomTestC form a CSS metadata hierarchy.
type DomTestA struct {
	DOMNode
}

func (n *DomTestA) DOMDefaultCSS() string { return "DomTestA { color: red; }" }

func (n *DomTestA) DOMComponentClasses() []string {
	return []string{"a--one", "a--two"}
}

func (n *DomTestA) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "a", Action: "action_a", Description: "A"},
	}
}

type DomTestB struct {
	DomTestA
}

func (n *DomTestB) DOMDefaultCSS() string { return "DomTestB { color: blue; }" }

func (n *DomTestB) DOMComponentClasses() []string { return []string{"b--one"} }

func (n *DomTestB) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: "b", Action: "action_b", Description: "B"},
		txbinding.Binding{Key: "a", Action: "action_a2", Description: "A2"},
	}
}

type DomTestC struct {
	DomTestB
}

func newDOMTestC() *DomTestC {
	node := &DomTestC{}
	node.Init(node, nil)
	return node
}

type DomTestD struct {
	DomTestC
}

func (n *DomTestD) DOMDefaultCSS() string         { return "DomTestD { color: green; }" }
func (n *DomTestD) DOMComponentClasses() []string { return []string{"d--one"} }
func (n *DomTestD) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{txbinding.Binding{Key: "d", Action: "action_d", Description: "D"}}
}
func (n *DomTestD) DOMInheritCSS() bool              { return false }
func (n *DomTestD) DOMInheritBindings() bool         { return false }
func (n *DomTestD) DOMInheritComponentClasses() bool { return false }

func newDOMTestD() *DomTestD {
	node := &DomTestD{}
	node.Init(node, nil)
	return node
}

type DomTestE struct {
	DomTestD
}

func newDOMTestE() *DomTestE {
	node := &DomTestE{}
	node.Init(node, nil)
	return node
}

// DomTestRefreshWidget records refresh calls dispatched by DOMNode.
type DomTestRefreshWidget struct {
	DOMNode
	refreshCalls    []DOMRefreshOptions
	refreshBindings int
}

func newDOMTestRefreshWidget() *DomTestRefreshWidget {
	widget := &DomTestRefreshWidget{}
	widget.Init(widget, nil)
	return widget
}

func (w *DomTestRefreshWidget) Refresh(options ...DOMRefreshOption) *DOMNode {
	config := DefaultDOMRefreshOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	w.refreshCalls = append(w.refreshCalls, config)
	return &w.DOMNode
}

func (w *DomTestRefreshWidget) RefreshBindings() { w.refreshBindings++ }

// DomTestBaseWidget overrides GetDOMBase (like the App does).
type DomTestBaseWidget struct {
	DOMNode
	base *DOMNode
}

func newDOMTestBaseWidget(base *DOMNode) *DomTestBaseWidget {
	widget := &DomTestBaseWidget{base: base}
	widget.Init(widget, nil)
	return widget
}

func (w *DomTestBaseWidget) GetDOMBase() *DOMNode { return w.base }

// DomTestReactiveWidget holds reactive attributes and a plain bool field.
type DomTestReactiveWidget struct {
	DOMNode
	count   *txreactive.Reactive[int]
	label   *txreactive.Reactive[string]
	enabled *txreactive.Reactive[bool]
	items   *txreactive.Reactive[[]string]
	Flag    bool
}

func newDOMTestReactiveWidget() *DomTestReactiveWidget {
	widget := &DomTestReactiveWidget{
		count:   txreactive.NewReactive(0),
		label:   txreactive.NewReactive("none"),
		enabled: txreactive.NewReactive(false),
		items:   txreactive.NewReactive([]string{}),
	}
	widget.Init(widget, nil)
	for name, reactive := range map[string]interface {
		Bind(txreactive.ReactiveHost, string) error
	}{
		"count":   widget.count,
		"label":   widget.label,
		"enabled": widget.enabled,
		"items":   widget.items,
	} {
		if err := reactive.Bind(widget, name); err != nil {
			panic(err)
		}
	}
	return widget
}

// DomTestApp is a minimal App: it embeds DOMNode, satisfies AppHost and
// records style updates.
type domTestUpdateCall struct {
	node    any
	animate bool
}

type DomTestApp struct {
	DOMNode
	manager *WorkerManager
	updated []domTestUpdateCall
	handled []error
	exit    bool
	count   *txreactive.Reactive[int]
}

func newDOMTestApp() *DomTestApp {
	app := &DomTestApp{count: txreactive.NewReactive(0)}
	app.Init(app, nil)
	app.SetDOMRoot(true)
	app.manager = NewWorkerManager(app)
	if err := app.count.Bind(app, "count"); err != nil {
		panic(err)
	}
	return app
}

func (a *DomTestApp) IsExit() bool              { return a.exit }
func (a *DomTestApp) Features() map[string]bool { return nil }
func (a *DomTestApp) Workers() *WorkerManager   { return a.manager }
func (a *DomTestApp) UpdateStyles(node any, animate bool) {
	a.updated = append(a.updated, domTestUpdateCall{node: node, animate: animate})
}
func (a *DomTestApp) HandleException(err error) { a.handled = append(a.handled, err) }

// DomTestPostNode records the messages posted to its pump.
type DomTestPostNode struct {
	DOMNode
	mu     sync.Mutex
	posted []any
}

func newDOMTestPostNode(options ...DOMNodeOption) *DomTestPostNode {
	node := &DomTestPostNode{}
	node.Init(node, nil, options...)
	return node
}

func (n *DomTestPostNode) PostMessage(message any) bool {
	n.mu.Lock()
	n.posted = append(n.posted, message)
	n.mu.Unlock()
	return true
}

func (n *DomTestPostNode) postedMessages() []any {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]any(nil), n.posted...)
}

func domTestStringsFromSet(set map[string]struct{}) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ---------------------------------------------------------------------------
// DOMNode basics
// ---------------------------------------------------------------------------

func TestDOMNodeReprAndIdentity(t *testing.T) {
	node := NewDOMNode()
	if got := node.Repr(); got != "DOMNode()" {
		t.Fatalf("Repr() = %q, want DOMNode()", got)
	}
	if node.HasName() || node.Name() != "" {
		t.Fatalf("new node should have no name, got %q", node.Name())
	}
	if node.HasID() || node.ID() != "" {
		t.Fatalf("new node should have no id, got %q", node.ID())
	}
	if len(node.Classes()) != 0 {
		t.Fatalf("new node should have no classes, got %v", node.Classes())
	}
	if node.Parent() != nil || node.ParentDOMNode() != nil {
		t.Fatalf("new node should have no parent")
	}
	if node.ParentMessagePump() != nil {
		t.Fatalf("new node should have no parent pump")
	}

	named := NewDOMNode(WithDOMName("hello"), WithDOMID("a"), WithDOMClasses("foo bar"))
	if got := named.Repr(); got != "DOMNode(name='hello', id='a', classes='bar foo')" {
		t.Fatalf("Repr() = %q", got)
	}
	if got := named.String(); got != named.Repr() {
		t.Fatalf("String() = %q, want %q", got, named.Repr())
	}
	if !named.HasName() || named.Name() != "hello" {
		t.Fatalf("Name() = %q, HasName=%v", named.Name(), named.HasName())
	}
	if !named.HasID() || named.ID() != "a" || named.CSSNodeID() != "a" {
		t.Fatalf("ID() = %q, HasID=%v, CSSNodeID=%q", named.ID(), named.HasID(), named.CSSNodeID())
	}
	if !named.HasClass("foo") || !named.HasClass("bar") || !named.HasClass("foo", "bar") {
		t.Fatalf("HasClass should match foo and bar")
	}
	if named.HasClass("foo", "baz") || named.HasClass("baz") {
		t.Fatalf("HasClass matched missing classes")
	}
	if got := domTestStringsFromSet(named.Classes()); !reflect.DeepEqual(got, []string{"bar", "foo"}) {
		t.Fatalf("Classes() = %v", got)
	}

	// Bare DOMNode reports no CSS type names in matching (upstream quirk) but
	// includes DOMNode in its selector names.
	if named.CSSTypeName() != "" {
		t.Fatalf("bare DOMNode CSSTypeName() = %q, want empty", named.CSSTypeName())
	}
	if len(named.CSSTypeNames()) != 0 {
		t.Fatalf("bare DOMNode CSSTypeNames() = %v, want empty", named.CSSTypeNames())
	}
	if named.HasCSSTypeName("DOMNode") {
		t.Fatalf("bare DOMNode HasCSSTypeName(DOMNode) should be false")
	}
	wantSelectors := map[string]struct{}{
		"*": {}, ".foo": {}, ".bar": {}, "DOMNode": {}, "#a": {},
	}
	if got := named.SelectorNames(); !reflect.DeepEqual(got, wantSelectors) {
		t.Fatalf("SelectorNames() = %v, want %v", got, wantSelectors)
	}

	// A Go subclass uses its own type name.
	widget := newDOMTestNode(WithDOMID("w"), WithDOMClasses("x"))
	if widget.CSSTypeName() != "DomTestNode" {
		t.Fatalf("widget CSSTypeName() = %q", widget.CSSTypeName())
	}
	if got := domTestStringsFromSet(widget.CSSTypeNames()); !reflect.DeepEqual(got, []string{"DOMNode", "DomTestNode"}) {
		t.Fatalf("widget CSSTypeNames() = %v", got)
	}
	if !widget.HasCSSTypeName("DomTestNode") || !widget.HasCSSTypeName("DOMNode") || widget.HasCSSTypeName("other") {
		t.Fatalf("widget HasCSSTypeName results unexpected")
	}
	wantWidgetSelectors := map[string]struct{}{
		"*": {}, ".x": {}, "DOMNode": {}, "DomTestNode": {}, "#w": {},
	}
	if got := widget.SelectorNames(); !reflect.DeepEqual(got, wantWidgetSelectors) {
		t.Fatalf("widget SelectorNames() = %v, want %v", got, wantWidgetSelectors)
	}
	if got := widget.Repr(); got != "DomTestNode(id='w', classes='x')" {
		t.Fatalf("widget Repr() = %q", got)
	}
}

func TestDOMNodeIdentifierValidation(t *testing.T) {
	const idSuffix = "is an invalid id; identifiers must contain only letters, numbers, underscores, or hyphens, and must not begin with a number."
	const classSuffix = "is an invalid class name; identifiers must contain only letters, numbers, underscores, or hyphens, and must not begin with a number."

	if err := CheckIdentifiers("id", "good", "_under", "-dash", "a-b_c9"); err != nil {
		t.Fatalf("CheckIdentifiers(valid) = %v", err)
	}
	invalid := []struct {
		name        string
		description string
		want        string
	}{
		{"23", "id", "'23' " + idSuffix},
		{"", "id", "'' " + idSuffix},
		{"a b", "id", "'a b' " + idSuffix},
		{"1bad", "class name", "'1bad' " + classSuffix},
		{"has.dot", "class name", "'has.dot' " + classSuffix},
		{"é", "class name", "'é' " + classSuffix},
	}
	for _, testCase := range invalid {
		err := CheckIdentifiers(testCase.description, testCase.name)
		var bad *BadIdentifier
		if !errors.As(err, &bad) {
			t.Fatalf("CheckIdentifiers(%q) = %v, want *BadIdentifier", testCase.name, err)
		}
		if bad.Error() != testCase.want {
			t.Errorf("CheckIdentifiers(%q) message = %q, want %q", testCase.name, bad.Error(), testCase.want)
		}
	}

	// Constructor validation.
	if _, err := NewDOMNodeChecked(WithDOMID("23")); err == nil || err.Error() != "'23' "+idSuffix {
		t.Fatalf("NewDOMNodeChecked(id=23) = %v", err)
	}
	if _, err := NewDOMNodeChecked(WithDOMClasses("1bad")); err == nil || err.Error() != "'1bad' "+classSuffix {
		t.Fatalf("NewDOMNodeChecked(classes=1bad) = %v", err)
	}
	// Empty classes string is valid (no classes).
	empty, err := NewDOMNodeChecked(WithDOMClasses(""))
	if err != nil || len(empty.Classes()) != 0 {
		t.Fatalf("NewDOMNodeChecked(classes='') = %v, %v", empty, err)
	}
	// NewDOMNode panics with *BadIdentifier.
	func() {
		defer func() {
			recovered := recover()
			if _, ok := recovered.(*BadIdentifier); !ok {
				t.Fatalf("NewDOMNode(invalid id) panic = %v, want *BadIdentifier", recovered)
			}
		}()
		_ = NewDOMNode(WithDOMID("23"))
	}()

	// Configure returns errors instead of panicking.
	node := &DomTestNode{}
	node.Init(node, nil)
	if err := node.Configure(WithDOMName("nm"), WithDOMID("id1"), WithDOMClasses("c1 c2")); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if !node.HasName() || node.Name() != "nm" || node.ID() != "id1" || !node.HasClass("c1", "c2") {
		t.Fatalf("Configure did not apply options: %s", node.Repr())
	}
	if err := node.Configure(WithDOMID("bad id")); err == nil || err.Error() != "'bad id' "+idSuffix {
		t.Fatalf("Configure invalid id = %v", err)
	}
	// The failed Configure must not have changed the id.
	if node.ID() != "id1" {
		t.Fatalf("failed Configure changed id to %q", node.ID())
	}
}

func TestDOMNodeSetID(t *testing.T) {
	node := newDOMTestNode()
	if node.HasID() {
		t.Fatalf("new widget should have no id")
	}
	if err := node.SetID("bad id"); err == nil {
		t.Fatalf("SetID(invalid) should fail")
	}
	if node.HasID() {
		t.Fatalf("failed SetID should not set id")
	}
	if err := node.SetID("first"); err != nil {
		t.Fatalf("SetID(first): %v", err)
	}
	if node.ID() != "first" {
		t.Fatalf("ID() = %q", node.ID())
	}
	err := node.SetID("second")
	var valueErr *txtexterrors.DOMValueError
	if !errors.As(err, &valueErr) {
		t.Fatalf("SetID(second) = %v, want *DOMValueError", err)
	}
	if want := "Node 'id' attribute may not be changed once set (current id='first')"; err.Error() != want {
		t.Fatalf("SetID(second) message = %q, want %q", err.Error(), want)
	}
	if node.ID() != "first" {
		t.Fatalf("ID changed to %q", node.ID())
	}
}

func TestDOMNodeClassesOperations(t *testing.T) {
	node := newDOMTestNode()
	if err := node.AddClass("foo", "bar"); err != nil {
		t.Fatalf("AddClass: %v", err)
	}
	if got := domTestStringsFromSet(node.Classes()); !reflect.DeepEqual(got, []string{"bar", "foo"}) {
		t.Fatalf("Classes = %v", got)
	}
	// Adding existing classes is a no-op.
	if err := node.AddClass("foo"); err != nil {
		t.Fatalf("AddClass(existing): %v", err)
	}
	if err := node.AddClass("1bad"); err == nil {
		t.Fatalf("AddClass(invalid) should fail")
	}
	if err := node.RemoveClass("foo"); err != nil {
		t.Fatalf("RemoveClass: %v", err)
	}
	if node.HasClass("foo") || !node.HasClass("bar") {
		t.Fatalf("RemoveClass(foo) failed: %v", node.Classes())
	}
	if err := node.RemoveClass("missing"); err != nil {
		t.Fatalf("RemoveClass(missing) should be a no-op: %v", err)
	}
	if err := node.RemoveClass("bad name"); err == nil {
		t.Fatalf("RemoveClass(invalid) should fail")
	}
	if err := node.ToggleClass("bar", "baz"); err != nil {
		t.Fatalf("ToggleClass: %v", err)
	}
	if node.HasClass("bar") || !node.HasClass("baz") {
		t.Fatalf("ToggleClass(bar, baz) = %v", node.Classes())
	}
	if err := node.ToggleClass("bad name"); err == nil {
		t.Fatalf("ToggleClass(invalid) should fail")
	}
	if err := node.SetClass(true, "added"); err != nil {
		t.Fatalf("SetClass(true): %v", err)
	}
	if !node.HasClass("added") {
		t.Fatalf("SetClass(true, added) failed")
	}
	if err := node.SetClass(false, "added"); err != nil {
		t.Fatalf("SetClass(false): %v", err)
	}
	if node.HasClass("added") {
		t.Fatalf("SetClass(false, added) failed")
	}
	if err := node.SetClassWithUpdate(true, false, "quiet"); err != nil {
		t.Fatalf("SetClassWithUpdate: %v", err)
	}
	if !node.HasClass("quiet") {
		t.Fatalf("SetClassWithUpdate did not add class")
	}
	if err := node.AddClassWithUpdate(false, "extra"); err != nil || !node.HasClass("extra") {
		t.Fatalf("AddClassWithUpdate = %v, classes=%v", err, node.Classes())
	}
	if err := node.RemoveClassWithUpdate(false, "extra"); err != nil || node.HasClass("extra") {
		t.Fatalf("RemoveClassWithUpdate = %v, classes=%v", err, node.Classes())
	}

	// SetClasses replaces everything.
	for _, classes := range []any{"one two", []string{"three", "four"}, []any{"five"}} {
		if err := node.SetClasses(classes); err != nil {
			t.Fatalf("SetClasses(%v): %v", classes, err)
		}
	}
	if got := domTestStringsFromSet(node.Classes()); !reflect.DeepEqual(got, []string{"five"}) {
		t.Fatalf("SetClasses([]any{five}) = %v", got)
	}
	if err := node.SetClasses("1bad"); err == nil {
		t.Fatalf("SetClasses(invalid) should fail")
	}
	if got := domTestStringsFromSet(node.Classes()); !reflect.DeepEqual(got, []string{"five"}) {
		t.Fatalf("failed SetClasses changed classes to %v", got)
	}
	if err := node.SetClasses(123); err == nil {
		t.Fatalf("SetClasses(123) should fail")
	}

	// Classes() returns a copy.
	copied := node.Classes()
	copied["mutated"] = struct{}{}
	if node.HasClass("mutated") {
		t.Fatalf("Classes() should return a copy")
	}

	// UpdateClasses.
	ret := node.UpdateClasses(map[string]bool{"five": false, "six": true})
	if ret != &node.DOMNode {
		t.Fatalf("UpdateClasses should return self")
	}
	if got := domTestStringsFromSet(node.Classes()); !reflect.DeepEqual(got, []string{"six"}) {
		t.Fatalf("UpdateClasses = %v", got)
	}
	if err := node.SetClasses(""); err != nil || len(node.Classes()) != 0 {
		t.Fatalf("SetClasses('') = %v, classes=%v", err, node.Classes())
	}
}

func TestDOMNodeCSSIdentifier(t *testing.T) {
	node := NewDOMNode(WithDOMID("x"), WithDOMClasses("a b"), WithDOMName("nm"))
	if got := node.CSSIdentifier(); got != "DOMNode#x" {
		t.Fatalf("CSSIdentifier() = %q", got)
	}
	if got := NewDOMNode().CSSIdentifier(); got != "DOMNode" {
		t.Fatalf("CSSIdentifier() = %q", got)
	}

	styled := node.CSSIdentifierStyled()
	if got := styled.Plain(); got != "DOMNode#x.a.b[name=nm]" {
		t.Fatalf("CSSIdentifierStyled().Plain() = %q", got)
	}
	type spanExpectation struct {
		start int
		end   int
		style string
	}
	wantSpans := []spanExpectation{
		{7, 9, "bold"},
		{10, 13, "italic"},
		{13, 22, "underline"},
	}
	spans := styled.Spans()
	if len(spans) != len(wantSpans) {
		t.Fatalf("CSSIdentifierStyled() spans = %#v, want %d spans", spans, len(wantSpans))
	}
	for index, want := range wantSpans {
		span := spans[index]
		if span.Start != want.start || span.End != want.end || span.Style != want.style {
			t.Errorf("span %d = %+v, want %+v", index, span, want)
		}
	}

	// Without id/classes/name only the type remains and no spans are added.
	plain := newDOMTestNode().CSSIdentifierStyled()
	if got := plain.Plain(); got != "DomTestNode" {
		t.Fatalf("plain CSSIdentifierStyled = %q", got)
	}
	if len(plain.Spans()) != 0 {
		t.Fatalf("plain CSSIdentifierStyled spans = %v", plain.Spans())
	}
}

// ---------------------------------------------------------------------------
// Pseudo classes and selector matching
// ---------------------------------------------------------------------------

func TestDOMNodePseudoClassesAndMatching(t *testing.T) {
	node := newDOMTestPseudoNode(WithDOMID("p"), WithDOMClasses("focused"))
	if !node.HasPseudoClass("focus") {
		t.Fatalf("HasPseudoClass(focus) should be true")
	}
	if node.HasPseudoClass("disabled") || node.HasPseudoClass("unknown") {
		t.Fatalf("HasPseudoClass(disabled/unknown) should be false")
	}
	if got := domTestStringsFromSet(node.GetPseudoClasses()); !reflect.DeepEqual(got, []string{"focus"}) {
		t.Fatalf("GetPseudoClasses() = %v", got)
	}
	if got := domTestStringsFromSet(node.PseudoClasses()); !reflect.DeepEqual(got, []string{"focus"}) {
		t.Fatalf("PseudoClasses() = %v", got)
	}
	if !node.HasPseudoClasses(map[string]struct{}{"focus": {}}) {
		t.Fatalf("HasPseudoClasses({focus}) should be true")
	}
	if node.HasPseudoClasses(map[string]struct{}{"focus": {}, "disabled": {}}) {
		t.Fatalf("HasPseudoClasses({focus, disabled}) should be false")
	}
	if !node.HasPseudoClasses(nil) {
		t.Fatalf("HasPseudoClasses(nil) should be true")
	}
	if got := node.PseudoClassesCacheKey(); got != "focus" {
		t.Fatalf("PseudoClassesCacheKey() = %q", got)
	}
	_ = node.AddClass("disabled")
	if got := node.PseudoClassesCacheKey(); got != "disabled\x00focus" {
		t.Fatalf("PseudoClassesCacheKey() = %q", got)
	}
	_ = node.RemoveClass("focused", "disabled")
	if got := node.PseudoClassesCacheKey(); got != "" {
		t.Fatalf("PseudoClassesCacheKey() after removal = %q", got)
	}

	// Selector matching via css_match.
	matchCases := []struct {
		selector string
		node     any
		want     bool
	}{
		{".foo", node, false},
		{"DomTestPseudoNode", node, true},
		{"DOMNode", node, true},
		{"#p", node, true},
		{"#other", node, false},
		{"DomTestPseudoNode#p", node, true},
		{"*:disabled", node, false},
		{"DomTestPseudoNode:disabled", node, false},
	}
	for _, testCase := range matchCases {
		sets, err := txcss.ParseSelectors(testCase.selector)
		if err != nil {
			t.Fatalf("ParseSelectors(%q): %v", testCase.selector, err)
		}
		if got := txcss.Match(sets, testCase.node); got != testCase.want {
			t.Errorf("Match(%q, %s) = %v, want %v", testCase.selector, domRepr(testCase.node), got, testCase.want)
		}
	}

	if err := node.AddClass("focused", "disabled"); err != nil {
		t.Fatalf("AddClass: %v", err)
	}
	for _, selector := range []string{"*:disabled", "DomTestPseudoNode:disabled:focus"} {
		sets, err := txcss.ParseSelectors(selector)
		if err != nil {
			t.Fatalf("ParseSelectors(%q): %v", selector, err)
		}
		if !txcss.Match(sets, node) {
			t.Errorf("Match(%q) should be true after adding classes", selector)
		}
	}

	// Bare DOMNode does not match the DOMNode type selector (upstream quirk),
	// but matches the universal selector.
	bare := NewDOMNode()
	if sets, err := txcss.ParseSelectors("DOMNode"); err != nil || txcss.Match(sets, bare) {
		t.Errorf("bare DOMNode should not match DOMNode selector (err=%v)", err)
	}
	if sets, err := txcss.ParseSelectors("*"); err != nil || !txcss.Match(sets, bare) {
		t.Errorf("bare DOMNode should match * selector (err=%v)", err)
	}

	// Descendant combinator uses the CSS path.
	parent := newDOMTestNode(WithDOMID("parent"), WithDOMClasses("outer"))
	child := newDOMTestNode(WithDOMID("child"))
	domTestMustAdd(t, parent, child)
	for _, selector := range []string{"DomTestNode DomTestNode", ".outer #child", "DomTestNode > DomTestNode", ".outer DomTestNode"} {
		sets, err := txcss.ParseSelectors(selector)
		if err != nil {
			t.Fatalf("ParseSelectors(%q): %v", selector, err)
		}
		if !txcss.Match(sets, child) {
			t.Errorf("Match(%q, child) should be true", selector)
		}
	}
	if sets, err := txcss.ParseSelectors("DomTestNode > DomTestNode"); err != nil || txcss.Match(sets, parent) {
		t.Errorf("parent should not match child combinator")
	}
}

// ---------------------------------------------------------------------------
// Tree structure, children, walking
// ---------------------------------------------------------------------------

func TestDOMNodeTreeAndAncestors(t *testing.T) {
	a := newDOMTestNode(WithDOMID("a"))
	b := newDOMTestNode(WithDOMID("b"))
	c := newDOMTestNode(WithDOMID("c"))
	d := newDOMTestNode(WithDOMID("d"))
	domTestMustAdd(t, a, b, c)
	domTestMustAdd(t, b, d)

	if b.Parent() != b.ParentNode() {
		t.Fatalf("Parent() and ParentNode() disagree")
	}
	if b.ParentNode() != any(a) {
		t.Fatalf("b.ParentNode() = %v, want a", b.ParentNode())
	}
	if b.ParentDOMNode() != &a.DOMNode {
		t.Fatalf("b.ParentDOMNode() = %p, want %p", b.ParentDOMNode(), &a.DOMNode)
	}
	if b.ParentMessagePump() != &a.MessagePump {
		t.Fatalf("b.ParentMessagePump() = %p, want a's pump", b.ParentMessagePump())
	}
	if c.ParentDOMNode() != &a.DOMNode {
		t.Fatalf("c.ParentDOMNode() = %p, want a", c.ParentDOMNode())
	}
	if d.ParentDOMNode() != &b.DOMNode {
		t.Fatalf("d.ParentDOMNode() = %p, want b", d.ParentDOMNode())
	}
	if a.ParentDOMNode() != nil || a.ParentNode() != nil {
		t.Fatalf("root should have no parent")
	}

	if got := domTestIDs(a.Children()); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Fatalf("a.Children() = %v", got)
	}
	if got := domTestIDs(b.Children()); !reflect.DeepEqual(got, []string{"d"}) {
		t.Fatalf("b.Children() = %v", got)
	}
	if len(d.Children()) != 0 || !d.IsEmpty() {
		t.Fatalf("leaf should have no children and be empty")
	}
	if a.IsEmpty() {
		t.Fatalf("a should not be empty")
	}

	// Children returns a copy: mutating it does not affect the node.
	children := a.Children()
	children[0] = nil
	if got := domTestIDs(a.Children()); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Fatalf("mutating Children() result affected node: %v", got)
	}

	if got := domTestIDs(d.Ancestors()); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Fatalf("d.Ancestors() = %v", got)
	}
	if got := domTestIDs(d.AncestorsWithSelf()); !reflect.DeepEqual(got, []string{"d", "b", "a"}) {
		t.Fatalf("d.AncestorsWithSelf() = %v", got)
	}
	if got := domTestIDs(a.Ancestors()); len(got) != 0 {
		t.Fatalf("a.Ancestors() = %v, want empty", got)
	}

	// CSS path nodes are root first and implement SelectorNode.
	path := d.CSSPathNodes()
	pathIDs := make([]string, 0, len(path))
	for _, pathNode := range path {
		pathIDs = append(pathIDs, pathNode.CSSNodeID())
	}
	if !reflect.DeepEqual(pathIDs, []string{"a", "b", "d"}) {
		t.Fatalf("d.CSSPathNodes() ids = %v", pathIDs)
	}
	if got := domTestIDs(d.CSSPathDOMNodes()); !reflect.DeepEqual(got, []string{"a", "b", "d"}) {
		t.Fatalf("d.CSSPathDOMNodes() = %v", got)
	}

	// Screen detection and NoScreen.
	if _, err := d.ScreenNode(); err == nil {
		t.Fatalf("d.ScreenNode() should fail without a screen")
	} else {
		var noScreen *txtexterrors.NoScreen
		if !errors.As(err, &noScreen) {
			t.Fatalf("ScreenNode error = %T, want *NoScreen", err)
		}
	}
	if d.Screen() != nil {
		t.Fatalf("d.Screen() should be nil")
	}
	screen := newDOMTestScreen()
	screenChild := newDOMTestNode(WithDOMID("sc"))
	if err := screen.AddChild(screenChild); err != nil {
		t.Fatal(err)
	}
	if screen.Screen() != screen {
		t.Fatalf("screen.Screen() should return itself")
	}
	if screenChild.Screen() != any(screen) {
		t.Fatalf("screenChild.Screen() = %v, want screen", screenChild.Screen())
	}
	if got, err := screenChild.ScreenNode(); err != nil || got != any(screen) {
		t.Fatalf("screenChild.ScreenNode() = (%v, %v)", got, err)
	}

	// Displayed / visible children filters.
	hidden := newDOMTestNode(WithDOMID("hidden"))
	_ = hidden.SetDisplayValue(false)
	visible := newDOMTestNode(WithDOMID("visible"))
	_ = visible.SetDisplayValue(true)
	invisible := newDOMTestNode(WithDOMID("invisible"))
	_ = invisible.SetVisibleValue(false)
	mixed := newDOMTestNode(WithDOMID("mixed"))
	domTestMustAdd(t, mixed, hidden, visible, invisible)
	if got := domTestIDs(mixed.DisplayedChildren()); !reflect.DeepEqual(got, []string{"visible", "invisible"}) {
		t.Fatalf("DisplayedChildren() = %v", got)
	}
	if got := domTestIDs(mixed.DisplayedAndVisibleChildren()); !reflect.DeepEqual(got, []string{"visible"}) {
		t.Fatalf("DisplayedAndVisibleChildren() = %v", got)
	}
}

func TestDOMNodeAddChildEdgeCases(t *testing.T) {
	parent := newDOMTestNode(WithDOMID("parent"))

	// Duplicate IDs: Append keeps the node (matching Python) and returns
	// *DuplicateIDs; the child is not attached.
	first := newDOMTestNode(WithDOMID("dup"))
	second := newDOMTestNode(WithDOMID("dup"))
	domTestMustAdd(t, parent, first)
	err := parent.AddChild(second)
	var duplicate *DuplicateIDs
	if !errors.As(err, &duplicate) {
		t.Fatalf("AddChild(duplicate id) = %v, want *DuplicateIDs", err)
	}
	if duplicate.WidgetID != "dup" {
		t.Fatalf("DuplicateIDs.WidgetID = %q", duplicate.WidgetID)
	}
	if second.Parent() != nil {
		// The DOMNode.ParentNode() walks the MessagePump parent, which was not
		// set because Attach is skipped on duplicate IDs.
		t.Fatalf("duplicate child should not be attached, parent = %v", second.Parent())
	}
	// Adding the same node twice is a no-op.
	if err := parent.AddChild(first); err != nil {
		t.Fatalf("AddChild(existing) = %v", err)
	}
	if got := len(parent.Children()); got != 2 {
		t.Fatalf("children count = %d, want 2 (Python appends before duplicate check)", got)
	}

	// Non-DOM values are rejected.
	if err := parent.AddChild("not a node"); err == nil {
		t.Fatalf("AddChild(string) should fail")
	}

	// ComposeAddChild appends without attaching.
	composed := newDOMTestNode(WithDOMID("composed"))
	if err := parent.ComposeAddChild(composed); err != nil {
		t.Fatalf("ComposeAddChild: %v", err)
	}
	if composed.ParentDOMNode() != nil {
		t.Fatalf("ComposeAddChild should not attach the child")
	}
	if parent.Children()[len(parent.Children())-1] != any(composed) {
		t.Fatalf("ComposeAddChild did not append at the end")
	}

	// AddChildren attaches each child and recurses into PendingChildren.
	extra := newDOMTestNode(WithDOMID("extra"))
	if err := parent.AddChildren(extra); err != nil {
		t.Fatalf("AddChildren: %v", err)
	}
	if extra.ParentNode() != any(parent) {
		t.Fatalf("AddChildren did not attach child")
	}
}

func TestDOMNodeWalkChildren(t *testing.T) {
	a := newDOMTestNode(WithDOMID("a"))
	b := newDOMTestNode(WithDOMID("b"))
	c := newDOMTestNode(WithDOMID("c"))
	d := newDOMTestNode(WithDOMID("d"))
	e := newDOMTestNode(WithDOMID("e"))
	f := newDOMTestNode(WithDOMID("f"))
	domTestMustAdd(t, a, b, c)
	domTestMustAdd(t, b, d)
	domTestMustAdd(t, c, e, f)

	// Values match the Python oracle for the same tree.
	cases := []struct {
		name    string
		options WalkChildrenOptions
		want    []string
	}{
		{"depth", WalkChildrenOptions{}, []string{"b", "d", "c", "e", "f"}},
		{"depth with self", WalkChildrenOptions{WithSelf: true}, []string{"a", "b", "d", "c", "e", "f"}},
		{"breadth", WalkChildrenOptions{Method: WalkMethodBreadth}, []string{"b", "c", "d", "e", "f"}},
		{"breadth with self", WalkChildrenOptions{Method: WalkMethodBreadth, WithSelf: true}, []string{"a", "b", "c", "d", "e", "f"}},
		{"depth reverse", WalkChildrenOptions{Reverse: true}, []string{"f", "e", "c", "d", "b"}},
		{"depth with self reverse", WalkChildrenOptions{WithSelf: true, Reverse: true}, []string{"f", "e", "c", "d", "b", "a"}},
		{"breadth reverse", WalkChildrenOptions{Method: WalkMethodBreadth, Reverse: true}, []string{"f", "e", "d", "c", "b"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := domTestIDs(a.WalkChildrenWithOptions(testCase.options))
			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("WalkChildrenWithOptions = %v, want %v", got, testCase.want)
			}
		})
	}

	// Convenience wrapper matches the default depth walk.
	if got := domTestIDs(a.WalkChildren(false, false)); !reflect.DeepEqual(got, []string{"b", "d", "c", "e", "f"}) {
		t.Fatalf("WalkChildren(false, false) = %v", got)
	}
	if got := domTestIDs(a.WalkChildren(true, false)); !reflect.DeepEqual(got, []string{"a", "b", "d", "c", "e", "f"}) {
		t.Fatalf("WalkChildren(true, false) = %v", got)
	}
	// StyleChildren excludes self.
	if got := domTestIDs(a.StyleChildren(false)); !reflect.DeepEqual(got, []string{"b", "d", "c", "e", "f"}) {
		t.Fatalf("StyleChildren(false) = %v", got)
	}
	if got := domTestIDs(a.StyleChildren(true)); !reflect.DeepEqual(got, []string{"f", "e", "c", "d", "b"}) {
		t.Fatalf("StyleChildren(true) = %v", got)
	}

	// FilterType restricts the walk to matching types.
	filtered := a.WalkChildrenWithOptions(WalkChildrenOptions{FilterType: reflect.TypeOf(&DomTestNode{})})
	if len(filtered) != 5 {
		t.Fatalf("filtered walk returned %d nodes, want 5", len(filtered))
	}
	// A filter that no node matches yields nothing (and still walks).
	none := a.WalkChildrenWithOptions(WalkChildrenOptions{FilterType: reflect.TypeOf(&DomTestPseudoNode{})})
	if len(none) != 0 {
		t.Fatalf("filtered walk by unrelated type returned %v", none)
	}
	// WithSelf respects the filter too.
	noneWithSelf := a.WalkChildrenWithOptions(WalkChildrenOptions{FilterType: reflect.TypeOf(&DomTestPseudoNode{}), WithSelf: true})
	if len(noneWithSelf) != 0 {
		t.Fatalf("filtered walk with self by unrelated type returned %v", noneWithSelf)
	}
}

func TestDOMNodeSortChildren(t *testing.T) {
	parent := newDOMTestNode(WithDOMID("parent"))
	// Use a wrapper with an integer key that doesn't implement SortOrder, to
	// exercise the key function.
	type keyedNode struct {
		DOMNode
		key int
	}
	makeKeyed := func(id string, key int) *keyedNode {
		node := &keyedNode{key: key}
		node.Init(node, nil, WithDOMID(id))
		return node
	}
	first := makeKeyed("first", 3)
	second := makeKeyed("second", 1)
	third := makeKeyed("third", 2)
	if err := parent.AddChild(first); err != nil {
		t.Fatal(err)
	}
	if err := parent.AddChild(second); err != nil {
		t.Fatal(err)
	}
	if err := parent.AddChild(third); err != nil {
		t.Fatal(err)
	}
	parent.SortChildren(WithSortChildrenKey(func(node any) any {
		if node == nil {
			return 0
		}
		return node.(*keyedNode).key
	}))
	if got := domTestIDs(parent.Children()); !reflect.DeepEqual(got, []string{"second", "third", "first"}) {
		t.Fatalf("SortChildren by key = %v", got)
	}
	parent.SortChildren(WithSortChildrenKey(func(node any) any {
		return node.(*keyedNode).key
	}), WithSortChildrenReverse(true))
	if got := domTestIDs(parent.Children()); !reflect.DeepEqual(got, []string{"first", "third", "second"}) {
		t.Fatalf("SortChildren by key reverse = %v", got)
	}

	// Without a key, children sort by sort_order (implicitly 0 for plain
	// nodes, ascending). Build a fresh parent with ordered nodes.
	ordered := newDOMTestNode(WithDOMID("ordered"))
	one := newDOMTestOrderNode(2, "two")
	two := newDOMTestOrderNode(1, "one")
	plain := newDOMTestNode(WithDOMID("plain"))
	domTestMustAdd(t, ordered, one, two)
	domTestMustAdd(t, ordered, plain)
	ordered.SortChildren()
	got := domTestIDs(ordered.Children())
	// plain has sort order 0, so it comes first; then "one" (1), "two" (2).
	if !reflect.DeepEqual(got, []string{"plain", "one", "two"}) {
		t.Fatalf("SortChildren by sort_order = %v", got)
	}
	ordered.SortChildren(WithSortChildrenReverse(true))
	if got := domTestIDs(ordered.Children()); !reflect.DeepEqual(got, []string{"two", "one", "plain"}) {
		t.Fatalf("SortChildren reverse = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Queries
// ---------------------------------------------------------------------------

func TestDOMNodeQueries(t *testing.T) {
	root := newDOMTestNode(WithDOMID("root"), WithDOMClasses("top"))
	alpha := newDOMTestNode(WithDOMID("alpha"), WithDOMClasses("item"))
	beta := newDOMTestNode(WithDOMID("beta"), WithDOMClasses("item special"))
	gamma := newDOMTestNode(WithDOMID("gamma"), WithDOMClasses("other"))
	delta := newDOMTestPseudoNode(WithDOMID("delta"))
	domTestMustAdd(t, root, alpha, beta, gamma)
	domTestMustAdd(t, gamma, delta)

	// query_one by selector and ID.
	node, err := root.QueryOne("#beta")
	if err != nil || node != any(beta) {
		t.Fatalf("QueryOne(#beta) = (%v, %v)", node, err)
	}
	node, err = root.QueryOne(".special")
	if err != nil || node != any(beta) {
		t.Fatalf("QueryOne(.special) = (%v, %v)", node, err)
	}
	node, err = root.QueryOne("DomTestNode.item")
	if err != nil || node != any(alpha) {
		t.Fatalf("QueryOne(DomTestNode.item) = (%v, %v)", node, err)
	}
	// Type selector (reflect.Type and sample value).
	node, err = root.QueryOne(reflect.TypeOf(&DomTestPseudoNode{}))
	if err != nil || node != any(delta) {
		t.Fatalf("QueryOne(type pseudo) = (%v, %v)", node, err)
	}
	node, err = root.QueryOne(&DomTestPseudoNode{})
	if err != nil || node != any(delta) {
		t.Fatalf("QueryOne(value pseudo) = (%v, %v)", node, err)
	}
	// expectType matching.
	node, err = root.QueryOne("#beta", reflect.TypeOf(&DomTestNode{}))
	if err != nil || node != any(beta) {
		t.Fatalf("QueryOne(#beta, DomTestNode) = (%v, %v)", node, err)
	}
	// expectType mismatch produces WrongType with the Python message.
	_, err = root.QueryOne("#beta", reflect.TypeOf(&DomTestPseudoNode{}))
	var wrongType *WrongType
	if !errors.As(err, &wrongType) {
		t.Fatalf("QueryOne(#beta, pseudo) = %v, want *WrongType", err)
	}
	if want := "Node matching '#beta' is the wrong type; expected type 'DomTestPseudoNode', found DomTestNode(id='beta', classes='item special')"; err.Error() != want {
		t.Fatalf("WrongType message = %q, want %q", err.Error(), want)
	}

	// NoMatches message.
	_, err = root.QueryOne("Zzz")
	var noMatches *NoMatches
	if !errors.As(err, &noMatches) {
		t.Fatalf("QueryOne(Zzz) = %v, want *NoMatches", err)
	}
	if want := "No nodes match 'Zzz' on DomTestNode(id='root', classes='top')"; err.Error() != want {
		t.Fatalf("NoMatches message = %q, want %q", err.Error(), want)
	}

	// Invalid query format.
	_, err = root.QueryOne("!!!")
	var invalidFormat *InvalidQueryFormat
	if !errors.As(err, &invalidFormat) {
		t.Fatalf("QueryOne(!!!) = %v, want *InvalidQueryFormat", err)
	}
	if want := "Unable to parse '!!!' as a query; check for syntax errors"; err.Error() != want {
		t.Fatalf("InvalidQueryFormat message = %q, want %q", err.Error(), want)
	}

	// QueryOneOptional returns nil for no match, propagates other errors.
	optional, err := root.QueryOneOptional("Zzz")
	if err != nil || optional != nil {
		t.Fatalf("QueryOneOptional(Zzz) = (%v, %v), want (nil, nil)", optional, err)
	}
	optional, err = root.QueryOneOptional("#beta")
	if err != nil || optional != any(beta) {
		t.Fatalf("QueryOneOptional(#beta) = (%v, %v)", optional, err)
	}
	if _, err = root.QueryOneOptional("#beta", reflect.TypeOf(&DomTestPseudoNode{})); err == nil {
		t.Fatalf("QueryOneOptional wrong type should return WrongType")
	}

	// QueryExactlyOne: unique match returns; multiple matches raise
	// TooManyMatches; no match raises NoMatches.
	node, err = root.QueryExactlyOne("#gamma")
	if err != nil || node != any(gamma) {
		t.Fatalf("QueryExactlyOne(#gamma) = (%v, %v)", node, err)
	}
	_, err = root.QueryExactlyOne(".item")
	var tooMany *TooManyMatches
	if !errors.As(err, &tooMany) {
		t.Fatalf("QueryExactlyOne(.item) = %v, want *TooManyMatches", err)
	}
	if want := "Call to query_one resulted in more than one matched node"; err.Error() != want {
		t.Fatalf("TooManyMatches message = %q, want %q", err.Error(), want)
	}
	_, err = root.QueryExactlyOne("Zzz")
	if !errors.As(err, &noMatches) {
		t.Fatalf("QueryExactlyOne(Zzz) = %v, want *NoMatches", err)
	}

	// QueryAncestor.
	node, err = delta.QueryAncestor("#root")
	if err != nil || node != any(root) {
		t.Fatalf("delta.QueryAncestor(#root) = (%v, %v)", node, err)
	}
	node, err = delta.QueryAncestor(".top")
	if err != nil || node != any(root) {
		t.Fatalf("delta.QueryAncestor(.top) = (%v, %v), want root", node, err)
	}
	node, err = delta.QueryAncestor("DomTestNode", reflect.TypeOf(&DomTestNode{}))
	if err != nil || node != any(gamma) {
		t.Fatalf("delta.QueryAncestor(DomTestNode) = (%v, %v), want gamma (nearest first)", node, err)
	}
	// The expectation type filters candidates rather than raising WrongType.
	node, err = delta.QueryAncestor("#gamma", reflect.TypeOf(&DomTestPseudoNode{}))
	if !errors.As(err, &noMatches) {
		t.Fatalf("delta.QueryAncestor(#gamma, pseudo) = (%v, %v), want *NoMatches", node, err)
	}
	if want := "No ancestor matches '#gamma' on DomTestPseudoNode(id='delta')"; err.Error() != want {
		t.Fatalf("QueryAncestor NoMatches message = %q, want %q", err.Error(), want)
	}
	_, err = root.QueryAncestor("#root")
	if !errors.As(err, &noMatches) {
		t.Fatalf("root.QueryAncestor(#root) = %v, want *NoMatches", err)
	}
	if want := "No ancestor matches '#root' on DomTestNode(id='root', classes='top')"; err.Error() != want {
		t.Fatalf("QueryAncestor root message = %q, want %q", err.Error(), want)
	}

	// QueryChildren only looks at immediate children.
	query, err := root.QueryChildren(".item")
	if err != nil {
		t.Fatalf("QueryChildren: %v", err)
	}
	if got := domTestIDs(query.Nodes()); !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Fatalf("QueryChildren(.item) = %v", got)
	}
	// Query looks at all descendants.
	query, err = root.Query(".item")
	if err != nil {
		t.Fatalf("Query(.item): %v", err)
	}
	if got := domTestIDs(query.Nodes()); !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Fatalf("Query(.item) = %v", got)
	}
	query, err = root.Query("#delta")
	if err != nil {
		t.Fatalf("Query(#delta): %v", err)
	}
	if got := domTestIDs(query.Nodes()); !reflect.DeepEqual(got, []string{"delta"}) {
		t.Fatalf("Query(#delta) = %v", got)
	}
	// Query(nil) returns every descendant.
	query, err = root.Query(nil)
	if err != nil {
		t.Fatalf("Query(nil): %v", err)
	}
	if got := domTestIDs(query.Nodes()); !reflect.DeepEqual(got, []string{"alpha", "beta", "gamma", "delta"}) {
		t.Fatalf("Query(nil) = %v", got)
	}

	// Query results are cached by node list update counter: after adding a
	// matching node the same query finds it.
	cachedQuery, err := root.QueryOne("#newchild")
	if err == nil || cachedQuery != nil {
		t.Fatalf("QueryOne(#newchild) before adding = (%v, %v)", cachedQuery, err)
	}
	newChild := newDOMTestNode(WithDOMID("newchild"))
	domTestMustAdd(t, root, newChild)
	node, err = root.QueryOne("#newchild")
	if err != nil || node != any(newChild) {
		t.Fatalf("QueryOne(#newchild) after adding = (%v, %v)", node, err)
	}

	// GetChildByID.
	child, err := root.GetChildByID("newchild")
	if err != nil || child != any(newChild) {
		t.Fatalf("GetChildByID(newchild) = (%v, %v)", child, err)
	}
	_, err = root.GetChildByID("delta") // delta is a grandchild, not a child
	if want := "No child found with id='delta'"; err == nil || err.Error() != want {
		t.Fatalf("GetChildByID(delta) = %v, want NoMatches %q", err, want)
	}
	_, err = root.GetChildByID("newchild", reflect.TypeOf(&DomTestPseudoNode{}))
	if want := "Child with id='newchild' is the wrong type; expected type 'DomTestPseudoNode', found DomTestNode(id='newchild')"; err == nil || err.Error() != want {
		t.Fatalf("GetChildByID wrong type = %v, want %q", err, want)
	}
	child, err = root.GetChildByID("newchild", reflect.TypeOf(&DomTestNode{}))
	if err != nil || child != any(newChild) {
		t.Fatalf("GetChildByID(newchild, DomTestNode) = (%v, %v)", child, err)
	}

	// GetWidgetByID.
	widget, err := root.GetWidgetByID("delta")
	if err != nil || widget != any(delta) {
		t.Fatalf("GetWidgetByID(delta) = (%v, %v)", widget, err)
	}
	_, err = root.GetWidgetByID("missing")
	if !errors.As(err, &noMatches) {
		t.Fatalf("GetWidgetByID(missing) = %v, want *NoMatches", err)
	}
	if want := "No nodes match '#missing' on DomTestNode(id='root', classes='top')"; err.Error() != want {
		t.Fatalf("GetWidgetByID missing message = %q, want %q", err.Error(), want)
	}
	_, err = root.GetWidgetByID("delta", reflect.TypeOf(&DomTestNode{}))
	if want := "Descendant with id='delta' is the wrong type; expected type 'DomTestNode', found DomTestPseudoNode(id='delta')"; err == nil || err.Error() != want {
		t.Fatalf("GetWidgetByID wrong type = %v, want %q", err, want)
	}

	// A widget overriding GetDOMBase redirects queries.
	otherRoot := newDOMTestNode(WithDOMID("other"))
	otherChild := newDOMTestNode(WithDOMID("otherchild"))
	domTestMustAdd(t, otherRoot, otherChild)
	redirect := newDOMTestBaseWidget(&otherRoot.DOMNode)
	if redirect.GetDOMBase() != &otherRoot.DOMNode {
		t.Fatalf("GetDOMBase override not returned")
	}
	node, err = redirect.QueryOne("#otherchild")
	if err != nil || node != any(otherChild) {
		t.Fatalf("redirect.QueryOne(#otherchild) = (%v, %v)", node, err)
	}
	// The query error mentions the base node, not the redirecting widget.
	_, err = redirect.QueryOne("Zzz")
	if want := "No nodes match 'Zzz' on DomTestNode(id='other')"; err == nil || err.Error() != want {
		t.Fatalf("redirect.QueryOne(Zzz) = %v, want %q", err, want)
	}
	redirectChild, err := redirect.GetChildByID("otherchild")
	if err != nil || redirectChild != any(otherChild) {
		t.Fatalf("redirect.GetChildByID = (%v, %v)", redirectChild, err)
	}
}

// ---------------------------------------------------------------------------
// display / visible / screen
// ---------------------------------------------------------------------------

func TestDOMNodeDisplayAndVisibility(t *testing.T) {
	node := newDOMTestNode()
	if !node.Display() || !node.Visible() {
		t.Fatalf("fresh node should be displayed and visible")
	}
	if err := node.SetDisplayValue(true); err != nil || !node.Display() {
		t.Fatalf("SetDisplayValue(true) = %v, displayed=%v", err, node.Display())
	}
	if got := node.Styles().Display(); got != txcsstypes.DisplayBlock {
		t.Fatalf("styles.Display() = %q, want block", got)
	}
	if err := node.SetDisplayValue(false); err != nil || node.Display() {
		t.Fatalf("SetDisplayValue(false) = %v, displayed=%v", err, node.Display())
	}
	if err := node.SetDisplayValue("none"); err != nil || node.Display() {
		t.Fatalf("SetDisplayValue(none) = %v, displayed=%v", err, node.Display())
	}
	if err := node.SetDisplayValue("block"); err != nil || !node.Display() {
		t.Fatalf("SetDisplayValue(block) = %v, displayed=%v", err, node.Display())
	}
	if err := node.SetDisplayValue(txcsstypes.Display("none")); err != nil || node.Display() {
		t.Fatalf("SetDisplayValue(Display(none)) = %v, displayed=%v", err, node.Display())
	}

	invalid := []struct {
		value any
		want  string
	}{
		{"blah", "invalid value for display (received 'blah', expected 'block' or 'none')"},
		{123, "invalid value for display (received 123, expected 'block' or 'none')"},
	}
	for _, testCase := range invalid {
		err := node.SetDisplayValue(testCase.value)
		if err == nil || err.Error() != testCase.want {
			t.Errorf("SetDisplayValue(%#v) = %v, want %q", testCase.value, err, testCase.want)
		}
	}

	// Display() is false while closing, closed or pruning.
	node.SetDisplay(true)
	if !node.Display() {
		t.Fatalf("node should be displayed")
	}
	node.SetPruning(true)
	if !node.IsPruning() || node.Display() {
		t.Fatalf("pruning node should not be displayed")
	}
	node.SetPruning(false)
	if !node.Display() {
		t.Fatalf("node should be displayed after pruning cleared")
	}
	node.SetClosing(true)
	if node.Display() {
		t.Fatalf("closing node should not be displayed")
	}
	node.SetClosing(false)
	node.SetClosed(true)
	if node.Display() {
		t.Fatalf("closed node should not be displayed")
	}
	node.SetClosed(false)

	// Visibility values.
	for _, testCase := range []struct {
		value  any
		hidden bool
	}{
		{false, true},
		{true, false},
		{"hidden", true},
		{"visible", false},
		{txcsstypes.Visibility("hidden"), true},
		{txcsstypes.Visibility("visible"), false},
	} {
		if err := node.SetVisibleValue(testCase.value); err != nil {
			t.Fatalf("SetVisibleValue(%#v): %v", testCase.value, err)
		}
		if got := node.Visible(); got == testCase.hidden {
			t.Errorf("SetVisibleValue(%#v) visible = %v", testCase.value, got)
		}
	}
	invalidVisible := []struct {
		value any
		want  string
	}{
		{"blah", "invalid value for visibility (received 'blah', expected 'hidden' or 'visible')"},
		{1.5, "invalid value for visibility (received 1.5, expected 'hidden' or 'visible')"},
	}
	for _, testCase := range invalidVisible {
		err := node.SetVisibleValue(testCase.value)
		if err == nil || err.Error() != testCase.want {
			t.Errorf("SetVisibleValue(%#v) = %v, want %q", testCase.value, err, testCase.want)
		}
	}

	// Visibility is inherited unless explicitly set.
	parent := newDOMTestNode(WithDOMID("parent"))
	child := newDOMTestNode(WithDOMID("child"))
	domTestMustAdd(t, parent, child)
	if !child.Visible() {
		t.Fatalf("child should inherit visible")
	}
	if err := parent.SetVisibleValue(false); err != nil {
		t.Fatal(err)
	}
	if parent.Visible() || child.Visible() {
		t.Fatalf("child should inherit hidden visibility")
	}
	if err := child.SetVisibleValue(true); err != nil {
		t.Fatal(err)
	}
	if !child.Visible() || parent.Visible() {
		t.Fatalf("explicit visible child should override hidden parent")
	}
}

// ---------------------------------------------------------------------------
// Styles, default CSS, component classes, bindings
// ---------------------------------------------------------------------------

func TestDOMNodeDefaultCSSAndHierarchy(t *testing.T) {
	// C inherits from B which inherits from A.
	c := newDOMTestC()
	rules := c.GetDefaultCSS()
	if len(rules) != 2 {
		t.Fatalf("C.GetDefaultCSS() returned %d rules, want 2: %+v", len(rules), rules)
	}
	wantCSS := []string{"DomTestB { color: blue; }", "DomTestA { color: red; }"}
	wantSpec := []int{-1, -2}
	wantScope := []string{"DomTestB", "DomTestA"}
	for index, rule := range rules {
		if rule.CSS != wantCSS[index] || rule.Specificity != wantSpec[index] || rule.Scope != wantScope[index] {
			t.Errorf("rule %d = %+v, want CSS=%q spec=%d scope=%q", index, rule, wantCSS[index], wantSpec[index], wantScope[index])
		}
		if rule.Location.Variable != wantScope[index]+".DEFAULT_CSS" {
			t.Errorf("rule %d location variable = %q", index, rule.Location.Variable)
		}
		if rule.Location.Path == "" {
			t.Errorf("rule %d location path should be populated from the method file", index)
		}
	}

	// D stops CSS inheritance: only its own CSS is included (specificity 0).
	d := newDOMTestD()
	rules = d.GetDefaultCSS()
	if len(rules) != 1 || rules[0].CSS != "DomTestD { color: green; }" || rules[0].Specificity != 0 || rules[0].Scope != "DomTestD" {
		t.Fatalf("D.GetDefaultCSS() = %+v", rules)
	}
	// Types after an inherit_css=False class keep the shortened chain.
	if got := domTestStringsFromSet(d.CSSTypeNames()); !reflect.DeepEqual(got, []string{"DomTestD"}) {
		t.Fatalf("D.CSSTypeNames() = %v", got)
	}
	if got := domTestStringsFromSet(d.SelectorNames()); !reflect.DeepEqual(got, []string{"*", "DomTestD"}) {
		t.Fatalf("D.SelectorNames() = %v", got)
	}
	e := newDOMTestE()
	rules = e.GetDefaultCSS()
	if len(rules) != 1 || rules[0].CSS != "DomTestD { color: green; }" || rules[0].Specificity != -1 || rules[0].Scope != "DomTestD" {
		t.Fatalf("E.GetDefaultCSS() = %+v", rules)
	}
	if got := domTestStringsFromSet(e.CSSTypeNames()); !reflect.DeepEqual(got, []string{"DomTestD", "DomTestE"}) {
		t.Fatalf("E.CSSTypeNames() = %v", got)
	}
	if e.CSSTypeName() != "DomTestE" {
		t.Fatalf("E.CSSTypeName() = %q", e.CSSTypeName())
	}

	// Component classes.
	if got := domTestStringsFromSet(c.GetComponentClasses()); !reflect.DeepEqual(got, []string{"a--one", "a--two", "b--one"}) {
		t.Fatalf("C.GetComponentClasses() = %v", got)
	}
	if got := domTestStringsFromSet(d.GetComponentClasses()); !reflect.DeepEqual(got, []string{"d--one"}) {
		t.Fatalf("D.GetComponentClasses() = %v", got)
	}
	if got := domTestStringsFromSet(e.GetComponentClasses()); !reflect.DeepEqual(got, []string{"d--one"}) {
		t.Fatalf("E.GetComponentClasses() = %v", got)
	}

	// Bindings.
	cBindings := c.MergedBindings()
	if got := cBindings.Keys(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("C binding keys = %v", got)
	}
	// B's "a" binding overwrites A's.
	aBindings := cBindings.KeyToBindings["a"]
	if len(aBindings) != 1 || aBindings[0].Action != "action_a2" || aBindings[0].Description != "A2" {
		t.Fatalf("C binding 'a' = %+v", aBindings)
	}
	dKeys := d.MergedBindings().Keys()
	if !reflect.DeepEqual(dKeys, []string{"d"}) {
		t.Fatalf("D binding keys = %v, want [d]", dKeys)
	}
	eKeys := e.MergedBindings().Keys()
	if !reflect.DeepEqual(eKeys, []string{"d"}) {
		t.Fatalf("E binding keys = %v, want [d]", eKeys)
	}
	if c.Bindings() != c.MergedBindings() {
		// The instance bindings map is computed once per Init.
		if c.Bindings().Keys()[0] != "a" {
			t.Fatalf("C.Bindings() keys = %v", c.Bindings().Keys())
		}
	}

	// A registry-registered type resolves metadata too.
	type registeredNode struct {
		DOMNode
	}
	css := "registeredNode { color: purple; }"
	inherited := false
	RegisterDOMNodeClass(&registeredNode{}, DOMNodeClassConfig{
		DefaultCSS:        &css,
		InheritCSS:        &inherited,
		LocationPath:      "registered.go",
		ComponentClasses:  []string{"reg--one"},
		Bindings:          []txbinding.BindingType{txbinding.Binding{Key: "r", Action: "action_r"}},
		PseudoClasses:     map[string]func(*DOMNode) bool{"pressed": func(d *DOMNode) bool { return d.HasClass("pressed") }},
		CSSTypeName:       txvalidation.StringPtr("registered-node"),
		Help:              txvalidation.StringPtr("registered help"),
		BindingGroupTitle: txvalidation.StringPtr("Registered"),
	})
	reg := &registeredNode{}
	reg.Init(reg, nil, WithDOMClasses("pressed"))
	if got := reg.CSSTypeName(); got != "registered-node" {
		t.Fatalf("registered CSSTypeName() = %q", got)
	}
	if !reg.HasCSSTypeName("registered-node") {
		t.Fatalf("registered HasCSSTypeName failed")
	}
	regRules := reg.GetDefaultCSS()
	if len(regRules) != 1 || regRules[0].CSS != css || regRules[0].Scope != "registered-node" || regRules[0].Location.Path != "registered.go" {
		t.Fatalf("registered GetDefaultCSS() = %+v", regRules)
	}
	if reg.InheritCSS() {
		t.Fatalf("registered InheritCSS() should be false")
	}
	if got := domTestStringsFromSet(reg.GetComponentClasses()); !reflect.DeepEqual(got, []string{"reg--one"}) {
		t.Fatalf("registered component classes = %v", got)
	}
	if keys := reg.Bindings().Keys(); !reflect.DeepEqual(keys, []string{"r"}) {
		t.Fatalf("registered bindings = %v", keys)
	}
	if !reg.HasPseudoClass("pressed") {
		t.Fatalf("registered pseudo class should be evaluated")
	}
	if reg.Help() != "registered help" || reg.BindingGroupTitle() != "Registered" {
		t.Fatalf("registered Help/BindingGroupTitle = %q/%q", reg.Help(), reg.BindingGroupTitle())
	}
	if got := reg.NodeBases(); len(got) != 1 || got[0] != reflect.TypeOf(registeredNode{}) {
		// inherit_css=false stops the CSS base chain at the type itself.
		t.Fatalf("registered NodeBases() = %v", got)
	}

	// Default helpers on plain DOMNode.
	plain := NewDOMNode()
	if plain.DefaultCSS() != "" || !plain.ScopedCSS() || !plain.InheritCSS() || !plain.InheritBindings() || !plain.InheritComponentClasses() {
		t.Fatalf("plain metadata defaults unexpected")
	}
	if plain.Help() != "" || plain.BindingGroupTitle() != "" {
		t.Fatalf("plain Help/BindingGroupTitle should be empty")
	}
	if len(plain.Bindings().Keys()) != 0 {
		t.Fatalf("plain bindings should be empty")
	}
	if len(plain.NodeBases()) != 1 || plain.NodeBases()[0] != domNodeStructType {
		t.Fatalf("plain NodeBases() = %v", plain.NodeBases())
	}
}

func TestDOMNodeComponentStylesAndStylesheets(t *testing.T) {
	widget := newDOMTestC()
	component := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
	_ = component.Base().SetStyleProperty("color", "red")
	widget.ComponentStyles()["a--one"] = component

	styles, err := widget.GetComponentStyles("a--one")
	if err != nil {
		t.Fatalf("GetComponentStyles: %v", err)
	}
	if got := styles.Color(); got != (txcolor.Color{R: 255, G: 0, B: 0, A: 1}) {
		t.Fatalf("component styles color = %+v", got)
	}
	if _, err = widget.GetComponentStyles("missing"); err == nil {
		t.Fatalf("GetComponentStyles(missing) should fail")
	} else if want := "No 'missing' key in COMPONENT_CLASSES"; err.Error() != want {
		t.Fatalf("GetComponentStyles(missing) = %q, want %q", err.Error(), want)
	}
	// Multiple components combine.
	other := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
	_ = other.Inline().SetStyleProperty("background", "blue")
	widget.ComponentStyles()["a--two"] = other
	combined, err := widget.GetComponentStyles("a--one", "a--two")
	if err != nil {
		t.Fatalf("GetComponentStyles(a--one, a--two): %v", err)
	}
	if got := combined.Background(); got != (txcolor.Color{R: 0, G: 0, B: 255, A: 1}) {
		t.Fatalf("combined background = %+v", got)
	}

	// NewComponentNode produces a virtual node with the component class.
	virtualAny := widget.NewComponentNode("a--one")
	virtual := domNodeOf(virtualAny)
	if virtual == nil || !virtual.HasClass("a--one") {
		t.Fatalf("NewComponentNode did not create a node with class a--one")
	}
	if virtual.ParentDOMNode() != &widget.DOMNode {
		t.Fatalf("NewComponentNode parent = %v, want widget", virtual.ParentNode())
	}
	// The virtual node participates in selector matching with the widget as
	// its parent.
	if sets, err := txcss.ParseSelectors("DomTestC .a--one"); err != nil || !txcss.Match(sets, virtualAny) {
		t.Fatalf("virtual node should match descendant selector (err=%v)", err)
	}
}

// ensureRealDeclarationBuilder restores the real StylesBuilder factory.
//
// css_styles_test.go's TestParseStyles installs a test builder and defers
// RegisterDeclarationBuilder(nil), which resets the factory to the no-op
// placeholder rather than the real builder registered by
// css_styles_builder.go's init. Tests that parse TCSS and run after it must
// restore the real factory.
func ensureRealDeclarationBuilder(t *testing.T) {
	t.Helper()
	txcss.RegisterDeclarationBuilder(func() txcss.DeclarationBuilder { return txcss.NewStylesBuilder() })
}

func TestDOMNodeStylesheetIntegration(t *testing.T) {
	ensureRealDeclarationBuilder(t)
	sheet := NewStylesheet()
	sheet.AddSource(`
		DomTestPseudoNode { color: red; }
		DomTestPseudoNode.focused { background: blue; }
		#target { color: green; }
		.outer > .inner { color: yellow; }
	`)
	if err := sheet.Parse(); err != nil {
		t.Fatalf("Stylesheet.Parse: %v", err)
	}

	node := newDOMTestPseudoNode(WithDOMID("target"), WithDOMClasses("focused"))
	if err := sheet.Apply(node); err != nil {
		t.Fatalf("Apply(node): %v", err)
	}
	if got := node.Styles().Color(); got != (txcolor.Color{R: 0, G: 128, B: 0, A: 1}) {
		t.Fatalf("ID rule color = %+v, want green", got)
	}
	if got := node.Styles().Background(); got != (txcolor.Color{R: 0, G: 0, B: 255, A: 1}) {
		t.Fatalf("class rule background = %+v, want blue", got)
	}
	// Pseudo class styles are applied through the selector node hooks.
	if !node.HasPseudoClass("focus") {
		t.Fatalf("node should have :focus pseudo class")
	}

	// The descendant selector works through CSSPathNodes.
	outer := newDOMTestNode(WithDOMID("outer"), WithDOMClasses("outer"))
	inner := newDOMTestNode(WithDOMID("inner"), WithDOMClasses("inner"))
	domTestMustAdd(t, outer, inner)
	if err := sheet.Apply(inner); err != nil {
		t.Fatalf("Apply(inner): %v", err)
	}
	if got := inner.Styles().Color(); got != (txcolor.Color{R: 255, G: 255, B: 0, A: 1}) {
		t.Fatalf("inner color = %+v, want yellow", got)
	}

	// Custom styles via SetStyles.
	if _, err := node.SetStyles("color: purple; padding: 1 2;"); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	if got := node.Styles().Color(); got != (txcolor.Color{R: 128, G: 0, B: 128, A: 1}) {
		t.Fatalf("SetStyles color = %+v, want purple", got)
	}
	if got := node.InlineStyles().GetRule("padding"); got == nil {
		t.Fatalf("SetStyles padding not applied")
	}
	if _, err := node.SetStyles("this is not css"); err == nil {
		t.Fatalf("SetStyles(invalid) should fail")
	}
	if _, err := node.SetStyles("", map[string]any{"color": "notacolor"}); err == nil {
		t.Fatalf("SetStyles invalid property value should fail")
	}
}

// ---------------------------------------------------------------------------
// Refresh hooks, update styles, auto refresh
// ---------------------------------------------------------------------------

func TestDOMNodeRefreshDispatch(t *testing.T) {
	widget := newDOMTestRefreshWidget()
	// Base DOMNode.refresh is a no-op returning self.
	bare := NewDOMNode()
	if bare.Refresh() != bare {
		t.Fatalf("DOMNode.Refresh should return self")
	}
	// Calling Refresh with options on a plain node returns self.
	if bare.Refresh(WithDOMRefreshLayout(true)) != bare {
		t.Fatalf("Refresh should return self")
	}
	// requestRefresh dispatches to the owner's Refresh override.
	widget.requestRefresh(WithDOMRefreshLayout(true))
	if len(widget.refreshCalls) != 1 {
		t.Fatalf("requestRefresh called override %d times, want 1", len(widget.refreshCalls))
	}
	if got := widget.refreshCalls[0]; got != (DOMRefreshOptions{Repaint: true, Layout: true, Recompose: false}) {
		t.Fatalf("Refresh options = %+v", got)
	}
	widget.RefreshNodeFull(false, true, true)
	if len(widget.refreshCalls) != 2 || widget.refreshCalls[1] != (DOMRefreshOptions{Repaint: false, Layout: true, Recompose: true}) {
		t.Fatalf("RefreshNodeFull options = %+v", widget.refreshCalls)
	}
	widget.RefreshNodeSimple()
	if len(widget.refreshCalls) != 3 || widget.refreshCalls[2] != (DOMRefreshOptions{Repaint: true}) {
		t.Fatalf("RefreshNodeSimple options = %+v", widget.refreshCalls)
	}
	_ = widget.Refresh()
	if len(widget.refreshCalls) != 4 {
		t.Fatalf("direct Rewfresh call not recorded")
	}

	// RefreshBindings override is dispatched.
	widget.RefreshBindings()
	if widget.refreshBindings != 1 {
		t.Fatalf("RefreshBindings override called %d times", widget.refreshBindings)
	}

	// Auto refresh timers.
	if widget.AutoRefresh() != nil {
		t.Fatalf("AutoRefresh should default to nil")
	}
	interval := 0.05
	widget.SetAutoRefresh(&interval)
	if got := widget.AutoRefresh(); got == nil || *got != interval {
		t.Fatalf("AutoRefresh() = %v, want %v", got, interval)
	}
	widget.SetAutoRefresh(nil)
	if widget.AutoRefresh() != nil {
		t.Fatalf("AutoRefresh should be nil after reset")
	}
}

func TestDOMNodeUpdateNodeStylesAndClassUpdates(t *testing.T) {
	app := newDOMTestApp()
	widget := newDOMTestRefreshWidget()
	if err := app.AddChild(widget); err != nil {
		t.Fatal(err)
	}
	// App is resolved through the parent chain: widget.App() returns the app's
	// embedded AppHost interface. The test App's Screen is nil, so just verify
	// App() is non-nil.
	if widget.App() == nil {
		t.Fatalf("widget.App() should find the app through its parent chain")
	}

	widget.UpdateNodeStyles()
	if len(app.updated) != 1 || app.updated[0].node != any(widget) || !app.updated[0].animate {
		t.Fatalf("UpdateNodeStyles() = %+v", app.updated)
	}
	widget.UpdateNodeStyles(false)
	if len(app.updated) != 2 || app.updated[1].animate {
		t.Fatalf("UpdateNodeStyles(false) = %+v", app.updated)
	}

	// Class mutations trigger style updates with animate=true.
	if err := widget.AddClass("foo"); err != nil {
		t.Fatal(err)
	}
	if len(app.updated) != 3 || app.updated[2].node != any(widget) || !app.updated[2].animate {
		t.Fatalf("AddClass update = %+v", app.updated)
	}
	// No-op class mutations should not trigger updates.
	if err := widget.AddClass("foo"); err != nil {
		t.Fatal(err)
	}
	if len(app.updated) != 3 {
		t.Fatalf("no-op AddClass triggered an update: %+v", app.updated)
	}
	// Update with update=false should not call the app.
	if err := widget.AddClassWithUpdate(false, "silent"); err != nil {
		t.Fatal(err)
	}
	if len(app.updated) != 3 {
		t.Fatalf("AddClassWithUpdate(false) triggered an update: %+v", app.updated)
	}
	// UpdateClasses with animate=false forwards animate=false.
	widget.UpdateClasses(map[string]bool{"foo": false, "bar": true}, WithUpdateClassesAnimate(false))
	if len(app.updated) != 4 || app.updated[3].animate {
		t.Fatalf("UpdateClasses(animate=false) = %+v", app.updated)
	}
	// UpdateClasses with update=false skips the app.
	widget.UpdateClasses(map[string]bool{"baz": true}, WithUpdateClassesUpdate(false))
	if len(app.updated) != 4 {
		t.Fatalf("UpdateClasses(update=false) triggered an update: %+v", app.updated)
	}
	if !widget.HasClass("bar", "baz") {
		t.Fatalf("UpdateClasses did not update classes: %v", widget.Classes())
	}
	// RemoveClass/ToggleClass/SetClasses all trigger updates.
	before := len(app.updated)
	if err := widget.RemoveClass("bar"); err != nil {
		t.Fatal(err)
	}
	if err := widget.ToggleClass("toggled"); err != nil {
		t.Fatal(err)
	}
	if err := widget.SetClasses("clean"); err != nil {
		t.Fatal(err)
	}
	if len(app.updated) != before+3 {
		t.Fatalf("class operations triggered %d updates, want 3", len(app.updated)-before)
	}
	// SetClasses to the same value does not trigger an update.
	if err := widget.SetClasses("clean"); err != nil {
		t.Fatal(err)
	}
	if len(app.updated) != before+3 {
		t.Fatalf("no-op SetClasses triggered an update")
	}

	// ResetStyles resets base CSS styles on the subtree.
	root := newDOMTestNode(WithDOMID("r"))
	child := newDOMTestNode(WithDOMID("ch"))
	domTestMustAdd(t, root, child)
	root.BaseStyles().SetRule("color", "red")
	child.BaseStyles().SetRule("background", "blue")
	if got := root.Styles().Color(); got != (txcolor.Color{R: 255, G: 0, B: 0, A: 1}) {
		t.Fatalf("root color = %+v, want red", got)
	}
	if got := child.Styles().Background(); got != (txcolor.Color{R: 0, G: 0, B: 255, A: 1}) {
		t.Fatalf("child background = %+v, want blue", got)
	}
	root.ResetStyles()
	if got := root.BaseStyles().GetRule("color"); got != nil {
		t.Fatalf("ResetStyles did not reset root base styles: %v", got)
	}
	if got := child.BaseStyles().GetRule("background"); got != nil {
		t.Fatalf("ResetStyles did not reset child base styles: %v", got)
	}
	if got := root.Styles().Color(); got != (txcolor.Color{R: 255, G: 255, B: 255, A: 1}) {
		t.Fatalf("root color after reset = %+v, want default white", got)
	}
	if got := child.Styles().Background(); got != (txcolor.Color{}) {
		t.Fatalf("child background after reset = %+v, want zero", got)
	}

	// A node without an app does not panic on style updates.
	orphan := newDOMTestRefreshWidget()
	orphan.UpdateNodeStyles()
	orphan.RefreshBindings()
	orphan.NotifyStyleUpdate()
	orphan.NodesUpdated()
	if got := orphan.StylesheetAnimator(); got != nil {
		t.Fatalf("orphan StylesheetAnimator() = %v, want nil", got)
	}
	if got := orphan.BindStyleAnimator(orphan.Styles()); got != nil {
		t.Fatalf("orphan BindStyleAnimator() = %v, want nil", got)
	}
}

func TestDOMNodePseudoStyleFlagsAndSignal(t *testing.T) {
	node := newDOMTestNode()
	node.SetPseudoStyleFlags(StylesheetPseudoFlags{
		HasHoverStyle:  true,
		HasFocusWithin: true,
		HasOrderStyle:  true,
		HasOddOrEven:   true,
	})
	if !node.HasHoverStyle() || !node.HasFocusWithinStyle() || !node.HasOrderStyle() || !node.HasOddOrEvenStyle() {
		t.Fatalf("pseudo style flags were not stored")
	}

	// SignalOwner integration.
	parent := newDOMTestNode(WithDOMID("parent"))
	child := newDOMTestNode(WithDOMID("child"))
	domTestMustAdd(t, parent, child)
	parent.SetPruning(true)
	ancestors := child.SignalAncestorsWithSelf()
	if len(ancestors) != 2 {
		t.Fatalf("SignalAncestorsWithSelf() returned %d nodes, want 2", len(ancestors))
	}
	if ancestors[0].SignalIsPruning() {
		t.Fatalf("child should not be pruning")
	}
	if !ancestors[1].SignalIsPruning() {
		t.Fatalf("parent should report pruning")
	}
	if !child.SignalIsRunning() {
		// MessagePump running defaults to false; just exercise the method.
		_ = child.SignalIsRunning()
	}
	child.SignalIsAttached()
	child.SignalCallNext(func() {})
}

func TestDOMNodeModalOnScreenFocusHelpers(t *testing.T) {
	node := newDOMTestNode()
	if node.IsModal() || node.IsOnScreen() {
		t.Fatalf("base node IsModal/IsOnScreen should be false")
	}
	node.TrapFocus()
	if !node.IsFocusTrapped() {
		t.Fatalf("TrapFocus() should default to true")
	}
	node.TrapFocus(false)
	if node.IsFocusTrapped() {
		t.Fatalf("TrapFocus(false) should disable trapping")
	}
	character := "a"
	if node.CheckConsumeKey("a", &character) {
		t.Fatalf("base CheckConsumeKey should return false")
	}
	enabled := node.CheckAction("toggle")
	if enabled == nil || !*enabled {
		t.Fatalf("base CheckAction should return enabled=true")
	}
}

// ---------------------------------------------------------------------------
// Colors and rich styles
// ---------------------------------------------------------------------------

func TestDOMNodeColorsAndRichStyle(t *testing.T) {
	ensureRealDeclarationBuilder(t)
	node := NewDOMNode()
	// Bare node defaults match the Python oracle.
	baseBackground, background := node.BackgroundColors()
	if baseBackground != (txcolor.Color{}) || background != (txcolor.Color{}) {
		t.Fatalf("BackgroundColors() = %+v, %+v", baseBackground, background)
	}
	parentBackground, parentColor, nodeBackground, nodeColor := node.Colors()
	if parentBackground != txcolor.White || parentColor != txcolor.Black || nodeBackground != txcolor.White || nodeColor != txcolor.Black {
		t.Fatalf("Colors() = %+v, %+v, %+v, %+v", parentBackground, parentColor, nodeBackground, nodeColor)
	}
	if got := node.RichStyle(); !reflect.DeepEqual(got, richstyle.NullStyle()) {
		t.Fatalf("bare RichStyle() = %+v, want null style", got)
	}
	if got := node.TextStyle(); !reflect.DeepEqual(got, richstyle.NullStyle()) {
		t.Fatalf("bare TextStyle() = %+v, want null style", got)
	}
	if got := node.SelectionStyle(); !reflect.DeepEqual(got, richstyle.NullStyle()) {
		t.Fatalf("bare SelectionStyle() = %+v, want null style", got)
	}

	// Apply real styles to the node.
	if _, err := node.SetStyles("color: red; background: blue;"); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	if err := node.InlineStyles().SetTextStyle("bold"); err != nil {
		t.Fatalf("SetTextStyle: %v", err)
	}
	// StylesBase.text_style only carries style flags; colors live in Colors().
	textStyle := node.TextStyle()
	if textStyle.Color != nil {
		t.Fatalf("TextStyle().Color = %v, want nil (flags only)", textStyle.Color)
	}
	if textStyle.Bold == nil || !*textStyle.Bold {
		t.Fatalf("TextStyle().Bold = %v, want true", textStyle.Bold)
	}

	parentBackground, background = node.BackgroundColors()
	if parentBackground != (txcolor.Color{}) || background != (txcolor.Color{R: 0, G: 0, B: 255, A: 1}) {
		t.Fatalf("BackgroundColors() = %+v, %+v", parentBackground, background)
	}
	parentBackground, parentColor, nodeBackground, nodeColor = node.Colors()
	if parentBackground != txcolor.White || parentColor != txcolor.Black {
		t.Fatalf("Colors() parent = %+v, %+v", parentBackground, parentColor)
	}
	if nodeBackground != (txcolor.Color{R: 0, G: 0, B: 255, A: 1}) {
		t.Fatalf("Colors() background = %+v", nodeBackground)
	}
	if nodeColor != (txcolor.Color{R: 255, G: 0, B: 0, A: 1}) {
		t.Fatalf("Colors() color = %+v", nodeColor)
	}

	style := node.RichStyle()
	if style.Color == nil || !style.Color.HasTriplet || style.Color.Triplet != (richcolor.ColorTriplet{Red: 255, Green: 0, Blue: 0}) {
		t.Fatalf("RichStyle().Color = %v, want red triplet", style.Color)
	}
	if style.Bgcolor == nil || !style.Bgcolor.HasTriplet || style.Bgcolor.Triplet != (richcolor.ColorTriplet{Red: 0, Green: 0, Blue: 255}) {
		t.Fatalf("RichStyle().Bgcolor = %v, want blue triplet", style.Bgcolor)
	}
	if style.Bold == nil || !*style.Bold {
		t.Fatalf("RichStyle().Bold = %v, want true", style.Bold)
	}

	// Child inherits parent styles.
	parent := newDOMTestNode(WithDOMID("p"))
	child := newDOMTestNode(WithDOMID("c"))
	domTestMustAdd(t, parent, child)
	if _, err := parent.SetStyles("color: green; background: yellow; opacity: 0.5;"); err != nil {
		t.Fatalf("parent SetStyles: %v", err)
	}
	if err := parent.InlineStyles().SetTextStyle("italic"); err != nil {
		t.Fatalf("parent SetTextStyle: %v", err)
	}
	childText := child.TextStyle()
	if childText.Italic == nil || !*childText.Italic {
		t.Fatalf("child TextStyle().Italic = %v, want true (inherited)", childText.Italic)
	}
	_, childBackground := child.BackgroundColors()
	// BackgroundColors blends the opacity-multiplied background over the
	// transparent base (Python oracle: Color(127, 127, 0) with alpha 1).
	if childBackground != (txcolor.Color{R: 127, G: 127, B: 0, A: 1}) {
		t.Fatalf("child background = %+v, want (127,127,0)", childBackground)
	}

	// richColorFromTextual handles ANSI and default colors.
	ansi := txcolor.Color{ANSI: txcolor.ANSIIndex{Set: true, Index: 3}}
	if got := richColorFromTextual(ansi); got == nil || got.Name != richcolor.ColorFromAnsi(3).Name {
		t.Fatalf("richColorFromTextual(ansi 3) = %+v", got)
	}
	defaultColor := txcolor.Color{ANSI: txcolor.ANSIIndex{Set: true, Index: -1}}
	if got := richColorFromTextual(defaultColor); got == nil || *got != richcolor.DefaultColor() {
		t.Fatalf("richColorFromTextual(default) = %+v", got)
	}
}

// ---------------------------------------------------------------------------
// Reactive integration
// ---------------------------------------------------------------------------

func TestDOMNodeReactiveIntegration(t *testing.T) {
	widget := newDOMTestReactiveWidget()
	if widget.ReactiveNodeName() != "DomTestReactiveWidget" {
		t.Fatalf("ReactiveNodeName() = %q", widget.ReactiveNodeName())
	}
	if !widget.ReactiveInitialized() {
		t.Fatalf("widget should report initialized after Init")
	}
	if widget.ReactiveState() == nil {
		t.Fatalf("ReactiveState() should not be nil")
	}
	if widget.ReactiveClosing() {
		t.Fatalf("widget should not be closing")
	}
	// Reactive attributes are lazy until initialized.
	if widget.count.IsInitialized() {
		t.Fatalf("count should not be initialized before PostMount/Get")
	}
	widget.PostMount()
	if !widget.count.IsInitialized() {
		t.Fatalf("PostMount should initialize reactive attributes")
	}
	if got := widget.count.Get(); got != 0 {
		t.Fatalf("count default = %d, want 0", got)
	}

	// SetReactive sets without invoking watchers.
	var watched []int
	if err := widget.count.Watch(func(value int) { watched = append(watched, value) }); err != nil {
		t.Fatal(err)
	}
	if err := widget.SetReactive(widget.count, 7); err != nil {
		t.Fatalf("SetReactive: %v", err)
	}
	if got := widget.count.Get(); got != 7 {
		t.Fatalf("SetReactive did not set value: %d", got)
	}
	if len(watched) != 0 {
		t.Fatalf("SetReactive should not invoke watchers, got %v", watched)
	}
	// Errors.
	var typeErr *txtexterrors.DOMTypeError
	if err := widget.SetReactive(42, 1); !errors.As(err, &typeErr) {
		t.Fatalf("SetReactive(non-reactive) = %v, want *DOMTypeError", err)
	}
	unbound := txreactive.NewReactive(0)
	if err := widget.SetReactive(unbound, 1); err == nil {
		t.Fatalf("SetReactive(unbound reactive) should fail")
	} else if !strings.Contains(err.Error(), "No reactive called") {
		t.Fatalf("SetReactive(unbound) message = %q", err.Error())
	}
	foreign := &DomTestReactiveWidget{count: txreactive.NewReactive(0)}
	foreign.Init(foreign, nil)
	if err := foreign.count.Bind(foreign, "other"); err != nil {
		t.Fatal(err)
	}
	if err := widget.SetReactive(foreign.count, 1); err == nil || !strings.Contains(err.Error(), "No reactive called 'other'") {
		t.Fatalf("SetReactive(foreign) = %v", err)
	}

	// Reactive Refresh/CallNext/SetClass adapters.
	widget.ReactiveSetClass(true, "reactive-class")
	if !widget.HasClass("reactive-class") {
		t.Fatalf("ReactiveSetClass did not add class")
	}
	widget.ReactiveRefresh(true, false, false)
	widget.ReactiveRefreshBindings()
	widget.ReactiveCallNext(func() {})

	// MutateReactive invokes watchers even for an unchanged value.
	watched = nil
	if err := widget.MutateReactive(widget.count); err != nil {
		t.Fatalf("MutateReactive: %v", err)
	}
	if len(watched) != 1 || watched[0] != 7 {
		t.Fatalf("MutateReactive watchers = %v, want [7]", watched)
	}
	if err := widget.MutateReactive(nil); err == nil {
		t.Fatalf("MutateReactive(nil) should fail")
	}
	// Reading a slice reactive works and returns its default.
	if got := widget.items.Get(); !reflect.DeepEqual(got, []string{}) {
		t.Fatalf("items default = %v", got)
	}

	// Watching reactive attributes on another node.
	other := newDOMTestReactiveWidget()
	other.PostMount()
	var calls [][2]int
	if err := widget.Watch(other, "count", func(oldValue, newValue int) {
		calls = append(calls, [2]int{oldValue, newValue})
	}, false); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if err := other.count.Set(3); err != nil {
		t.Fatal(err)
	}
	if err := other.count.Set(5); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, [][2]int{{0, 3}, {3, 5}}) {
		t.Fatalf("Watch calls = %v, want [[0 3] [3 5]]", calls)
	}
	// Duplicate watches are ignored.
	duplicateCalls := 0
	callback := func(oldValue, newValue int) { duplicateCalls++ }
	if err := widget.Watch(other, "count", callback, false); err != nil {
		t.Fatal(err)
	}
	if err := widget.Watch(other, "count", callback, false); err != nil {
		t.Fatal(err)
	}
	if err := other.count.Set(6); err != nil {
		t.Fatal(err)
	}
	if duplicateCalls != 1 {
		t.Fatalf("duplicate watch callback called %d times, want 1", duplicateCalls)
	}
	// Invalid watches.
	if err := widget.Watch(other, "count", 42); err == nil {
		t.Fatalf("Watch(non-function callback) should fail")
	}
	if err := widget.Watch("not a node", "count", callback); err == nil {
		t.Fatalf("Watch(non-node) should fail")
	}

	// ActionToggle on reactive and plain bool fields.
	if widget.enabled.Get() {
		t.Fatalf("enabled should default to false")
	}
	if err := widget.ActionToggle("enabled"); err != nil {
		t.Fatalf("ActionToggle(enabled): %v", err)
	}
	if !widget.enabled.Get() {
		t.Fatalf("ActionToggle(enabled) did not toggle to true")
	}
	if widget.Flag {
		t.Fatalf("Flag should default to false")
	}
	if err := widget.ActionToggle("Flag"); err != nil {
		t.Fatalf("ActionToggle(Flag): %v", err)
	}
	if !widget.Flag {
		t.Fatalf("ActionToggle(Flag) did not toggle to true")
	}
	if err := widget.ActionToggle("flag"); err != nil {
		t.Fatalf("ActionToggle(lowercase flag): %v", err)
	}
	if widget.Flag {
		t.Fatalf("ActionToggle(lowercase flag) did not toggle back to false")
	}
	if err := widget.ActionToggle("missing"); err == nil {
		t.Fatalf("ActionToggle(missing) should fail")
	}

	// ResetReactive / ClearWatchers clear state.
	widget.ClearWatchers()
	state := widget.ReactiveState()
	if len(state.Watchers) != 0 {
		t.Fatalf("ClearWatchers left %d watchers", len(state.Watchers))
	}
	widget.ResetReactive()
	if state.Watchers != nil || state.Computes != nil {
		t.Fatalf("ResetReactive did not reset watchers/computes")
	}
}

func TestDOMNodeDataBind(t *testing.T) {
	app := newDOMTestApp()
	if err := app.count.Set(10); err != nil {
		t.Fatal(err)
	}
	child := newDOMTestReactiveWidget()
	child.setMounted()
	// Bind while the app is the active message pump (as in compose).
	pop := pushActiveMessagePump(&app.MessagePump)
	err := child.DataBind(app.count)
	pop()
	if err != nil {
		t.Fatalf("DataBind: %v", err)
	}
	if got := child.count.Get(); got != 10 {
		t.Fatalf("DataBind init value = %d, want 10", got)
	}
	if err = app.count.Set(11); err != nil {
		t.Fatal(err)
	}
	if got := child.count.Get(); got != 11 {
		t.Fatalf("DataBind updated value = %d, want 11", got)
	}

	// Literal bindings are applied via CallLater once the message loop runs.
	literal := newDOMTestReactiveWidget()
	startPump(t, &literal.MessagePump)
	pop = pushActiveMessagePump(&app.MessagePump)
	err = literal.DataBindVars(map[string]any{"label": "bound!"})
	pop()
	if err != nil {
		stopPump(t, &literal.MessagePump)
		t.Fatalf("DataBindVars: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool { return literal.label.Get() == "bound!" }, "literal data bind")
	stopPump(t, &literal.MessagePump)
	if got := literal.label.Get(); got != "bound!" {
		t.Fatalf("label = %q, want bound!", got)
	}

	// Binding a non-reactive attribute fails.
	pop = pushActiveMessagePump(&app.MessagePump)
	err = child.DataBindVars(map[string]any{"nonexistent": 1})
	pop()
	if err == nil || !strings.Contains(err.Error(), "Unable to bind non-reactive attribute 'nonexistent'") {
		t.Fatalf("DataBindVars(nonexistent) = %v", err)
	}
	// Binding a reactive owned by an unrelated type fails.
	other := newDOMTestReactiveWidget()
	pop = pushActiveMessagePump(&app.MessagePump)
	err = child.DataBindVars(map[string]any{"label": other.label})
	pop()
	if err == nil || !strings.Contains(err.Error(), "Unable to bind data; DomTestReactiveWidget is not defined on DomTestApp.") {
		t.Fatalf("DataBindVars(foreign reactive) = %v", err)
	}
	// DataBind positional reactives resolve their own name.
	positional := newDOMTestReactiveWidget()
	positional.setMounted()
	pop = pushActiveMessagePump(&app.MessagePump)
	err = positional.DataBind(app.count)
	pop()
	if err != nil {
		t.Fatalf("DataBind(positional count): %v", err)
	}
	if got := positional.count.Get(); got != 11 {
		t.Fatalf("positional DataBind value = %d, want 11", got)
	}
	if err = positional.DataBind(42); err == nil {
		t.Fatalf("DataBind(non-reactive) should fail")
	}
	// With no active pump, DataBind fails.
	err = child.DataBind(app.count)
	if err == nil {
		t.Fatalf("DataBind without active pump should fail")
	}
}

// ---------------------------------------------------------------------------
// Workers from a DOMNode
// ---------------------------------------------------------------------------

func TestDOMNodeWorkersAndRunWorker(t *testing.T) {
	app := newDOMTestApp()
	widget := newDOMTestNode(WithDOMID("w"))
	if err := app.AddChild(widget); err != nil {
		t.Fatal(err)
	}
	if widget.Workers() != app.manager {
		t.Fatalf("widget.Workers() should return the app's WorkerManager")
	}
	// Standalone node has no app.
	orphan := newDOMTestNode(WithDOMID("orphan"))
	if orphan.Workers() != nil {
		t.Fatalf("orphan.Workers() should be nil")
	}
	if _, err := orphan.RunWorker(func() {}); err == nil {
		t.Fatalf("orphan.RunWorker should fail")
	}

	// RunWorker starts a worker by default and stores it in the manager.
	worker, err := widget.RunWorker(func() int { return 42 }, WithRunWorkerName("answer"))
	if err != nil {
		t.Fatalf("RunWorker: %v", err)
	}
	if worker.Name() != "answer" {
		t.Fatalf("worker name = %q", worker.Name())
	}
	if worker.Node() != any(widget) {
		t.Fatalf("worker node = %v, want widget", worker.Node())
	}
	result, err := worker.Wait()
	if err != nil {
		t.Fatalf("worker.Wait: %v", err)
	}
	if result != 42 {
		t.Fatalf("worker result = %v, want 42", result)
	}
	if err := app.manager.WaitForComplete(worker); err != nil {
		t.Fatalf("WaitForComplete: %v", err)
	}
	// The worker is removed from the manager by its done callback.
	if !waitForWorkerCondition(func() bool { return !app.manager.Contains(worker) }, 2*time.Second) {
		t.Fatalf("worker was not removed from manager after completion")
	}
}

// ---------------------------------------------------------------------------
// Registry cleanup helpers used by tests
// ---------------------------------------------------------------------------

func TestDOMNodeRegistryIsolation(t *testing.T) {
	// Registering a type should not leak into other types.
	type isolatedNode struct {
		DOMNode
	}
	inherited := false
	RegisterDOMNodeClass(&isolatedNode{}, DOMNodeClassConfig{InheritCSS: &inherited})
	node := &isolatedNode{}
	node.Init(node, nil)
	if node.InheritCSS() {
		t.Fatalf("isolatedNode should inherit CSS=false")
	}
	if newDOMTestNode().InheritCSS() != true {
		t.Fatalf("DomTestNode inherit CSS changed")
	}
	config, ok := LookupDOMNodeClass(&isolatedNode{})
	if !ok || config.InheritCSS == nil || *config.InheritCSS {
		t.Fatalf("LookupDOMNodeClass = %+v, %v", config, ok)
	}
	if _, ok := LookupDOMNodeClass(&DomTestNode{}); ok {
		t.Fatalf("LookupDOMNodeClass(DomTestNode) should not be registered")
	}
}

func TestDOMNodeContextAndErrors(t *testing.T) {
	// DOMError / NoScreen basics.
	base := txtexterrors.NewDOMError("boom")
	if base.Error() != "boom" {
		t.Fatalf("DOMError.Error() = %q", base.Error())
	}
	noScreen := txtexterrors.NewNoScreen()
	if noScreen.Error() == "" {
		t.Fatalf("NoScreen should have a default message")
	}
	if custom := txtexterrors.NewNoScreen("custom"); custom.Error() != "custom" {
		t.Fatalf("NoScreen(custom) = %q", custom.Error())
	}
	var domErr *txtexterrors.DOMError
	if !errors.As(noScreen, &domErr) {
		t.Fatalf("NoScreen should unwrap to DOMError")
	}
	// Error types implement error.
	var _ error = (*BadIdentifier)(nil)
	var _ error = (*txtexterrors.DOMError)(nil)
	var _ error = (*txtexterrors.NoScreen)(nil)
	var _ error = (*txtexterrors.DOMValueError)(nil)
	var _ error = (*txtexterrors.DOMAttributeError)(nil)
	var _ error = (*txtexterrors.DOMTypeError)(nil)
	var _ error = (*txtexterrors.DOMKeyError)(nil)
	// Event ordering unaffected; context import used by worker tests below.
	_ = context.Background()
}

// ---------------------------------------------------------------------------
// Validation (validation.go)
// ---------------------------------------------------------------------------

func domIntPtr(value int) *int { return &value }

// domTestDescribeValidator is a custom validator that only overrides
// DescribeFailure (equivalent to upstream's ValidatorWithDescribeFailure).
type domTestDescribeValidator struct {
	txvalidation.ValidatorBase
}

func newDomTestDescribeValidator(description *string) *domTestDescribeValidator {
	return &domTestDescribeValidator{ValidatorBase: txvalidation.NewValidatorBase(description)}
}

func (v *domTestDescribeValidator) Validate(value string) txvalidation.ValidationResult {
	return txvalidation.ValidatorFailure(v, nil, nil)
}

func (v *domTestDescribeValidator) DescribeFailure(failure txvalidation.Failure) *string {
	return txvalidation.StringPtr("describe_failure")
}

// domTestInlineDescriptionValidator supplies an explicit description inside
// Validate (upstream's ValidatorWithFailureMessageAndDescribe).
type domTestInlineDescriptionValidator struct {
	txvalidation.ValidatorBase
}

func (v *domTestInlineDescriptionValidator) Validate(value string) txvalidation.ValidationResult {
	return txvalidation.ValidatorFailure(v, txvalidation.StringPtr("ABC"), txvalidation.StringPtr(value))
}

func (v *domTestInlineDescriptionValidator) DescribeFailure(failure txvalidation.Failure) *string {
	return txvalidation.StringPtr("describe_failure")
}

func TestValidationResultAndFailure(t *testing.T) {
	validator := txvalidation.NewFunction(func(value string) bool { return true })
	failureOne := txvalidation.NewFailure(validator, txvalidation.WithFailureValue("1"))
	failureTwo := txvalidation.NewFailure(validator, txvalidation.WithFailureValue("2"))

	if !txvalidation.SuccessValidationResult().IsValid() {
		t.Fatalf("SuccessValidationResult should be valid")
	}
	if (txvalidation.ValidationResult{}).IsValid() != true {
		t.Fatalf("zero ValidationResult should be valid")
	}

	// Merge successes.
	if merged := txvalidation.MergeValidationResults(txvalidation.SuccessValidationResult(), txvalidation.SuccessValidationResult()); !merged.IsValid() {
		t.Fatalf("merging successes = %+v", merged)
	}
	// Merge failures (and drop the empty failure result, as in Python).
	merged := txvalidation.MergeValidationResults(
		txvalidation.FailureValidationResult(failureOne),
		txvalidation.FailureValidationResult(),
		txvalidation.FailureValidationResult(failureTwo),
		txvalidation.SuccessValidationResult(),
	)
	if merged.IsValid() || len(merged.Failures) != 2 {
		t.Fatalf("merged = %+v, want two failures", merged)
	}
	if merged.Failures[0] != failureOne || merged.Failures[1] != failureTwo {
		t.Fatalf("merged failure order = %+v", merged.Failures)
	}

	// FailureDescriptions returns descriptions in order and skips nil.
	withDescriptions := txvalidation.FailureValidationResult(
		txvalidation.NewFailure(validator, txvalidation.WithFailureDescription("One")),
		txvalidation.NewFailure(validator, txvalidation.WithFailureDescription("Two")),
		txvalidation.NewFailure(validator),
		txvalidation.NewFailure(validator, txvalidation.WithFailureDescription("Three")),
	)
	if got := withDescriptions.FailureDescriptions(); !reflect.DeepEqual(got, []string{"One", "Two", "Three"}) {
		t.Fatalf("FailureDescriptions() = %v", got)
	}

	// NewFailure description priority: explicit option, then validator
	// failure_description, then validator describe_failure.
	described := newDomTestDescribeValidator(txvalidation.StringPtr("ABC"))
	failure := txvalidation.NewFailure(described, txvalidation.WithFailureValue("x"))
	if failure.Description == nil || *failure.Description != "ABC" {
		t.Fatalf("NewFailure with failure_description = %v, want ABC", failure.Description)
	}
	if failure.Validator != txvalidation.Validator(described) {
		t.Fatalf("Failure.Validator = %v, want described validator", failure.Validator)
	}
	if failure.Value == nil || *failure.Value != "x" {
		t.Fatalf("Failure.Value = %v, want x", failure.Value)
	}
	describedNoDescription := newDomTestDescribeValidator(nil)
	failure = txvalidation.NewFailure(describedNoDescription)
	if failure.Description == nil || *failure.Description != "describe_failure" {
		t.Fatalf("NewFailure describe_failure = %v, want describe_failure", failure.Description)
	}
	failure = txvalidation.NewFailure(described, txvalidation.WithFailureDescription("explicit"))
	if failure.Description == nil || *failure.Description != "explicit" {
		t.Fatalf("NewFailure explicit = %v, want explicit", failure.Description)
	}

	// Pointer options.
	failure = txvalidation.NewFailure(validator, txvalidation.WithFailureValuePtr(nil), txvalidation.WithFailureDescriptionPtr(nil))
	if failure.Value != nil || failure.Description != nil {
		t.Fatalf("nil pointer options should leave fields nil: %+v", failure)
	}

	// Kind constructors.
	kindCases := []struct {
		failure txvalidation.Failure
		kind    txvalidation.FailureKind
	}{
		{txvalidation.NewRegexNoResults(validator, "v"), txvalidation.FailureKindRegexNoResults},
		{txvalidation.NewNumberNotANumber(validator, "v"), txvalidation.FailureKindNumberNotANumber},
		{txvalidation.NewNumberNotInRange(validator, "v"), txvalidation.FailureKindNumberNotInRange},
		{txvalidation.NewIntegerNotAnInteger(validator, "v"), txvalidation.FailureKindIntegerNotAnInteger},
		{txvalidation.NewLengthIncorrect(validator, "v"), txvalidation.FailureKindLengthIncorrect},
		{txvalidation.NewFunctionReturnedFalse(validator, "v"), txvalidation.FailureKindFunctionReturnedFalse},
		{txvalidation.NewURLInvalid(validator, "v"), txvalidation.FailureKindURLInvalid},
	}
	for _, testCase := range kindCases {
		if testCase.failure.Kind != testCase.kind || !testCase.failure.IsKind(testCase.kind) {
			t.Errorf("failure kind = %q, want %q", testCase.failure.Kind, testCase.kind)
		}
		if testCase.failure.Value == nil || *testCase.failure.Value != "v" {
			t.Errorf("failure value = %v, want v", testCase.failure.Value)
		}
	}
	if (txvalidation.Failure{}).IsKind(txvalidation.FailureKindURLInvalid) {
		t.Fatalf("zero Failure should not match URL kind")
	}

	// ValidatorBase helpers.
	base := txvalidation.NewValidatorBase(txvalidation.StringPtr("base desc"))
	if got := base.FailureDescription(); got == nil || *got != "base desc" {
		t.Fatalf("FailureDescription() = %v", got)
	}
	base.SetFailureDescription(nil)
	if base.FailureDescription() != nil {
		t.Fatalf("SetFailureDescription(nil) did not clear")
	}
	if !base.Success().IsValid() {
		t.Fatalf("ValidatorBase.Success() should be valid")
	}
	if got := base.DescribeFailure(txvalidation.Failure{}); got != nil {
		t.Fatalf("ValidatorBase.DescribeFailure() = %v, want nil", got)
	}
	var nilBase *txvalidation.ValidatorBase
	nilBase.SetFailureDescription(txvalidation.StringPtr("ignored"))
	if nilBase.FailureDescription() != nil {
		t.Fatalf("nil ValidatorBase should be safe")
	}
}

func TestValidationDescriptionPriority(t *testing.T) {
	// Inline failure_description on the validator takes priority over
	// describe_failure.
	numberValidator := txvalidation.NewNumber(txvalidation.WithNumberFailureDescription("ABC"))
	result := numberValidator.Validate("x")
	if len(result.Failures) != 1 {
		t.Fatalf("Number failure count = %d", len(result.Failures))
	}
	failure := result.Failures[0]
	if failure.Description == nil || *failure.Description != "ABC" {
		t.Fatalf("description = %v, want ABC", failure.Description)
	}
	if failure.Validator != txvalidation.Validator(numberValidator) {
		t.Fatalf("failure validator = %v, want number validator", failure.Validator)
	}
	if failure.Value == nil || *failure.Value != "x" {
		t.Fatalf("failure value = %v, want x", failure.Value)
	}

	// describe_failure only.
	describeOnly := newDomTestDescribeValidator(nil)
	result = describeOnly.Validate("x")
	failure = result.Failures[0]
	if failure.Description == nil || *failure.Description != "describe_failure" {
		t.Fatalf("describe-only description = %v", failure.Description)
	}
	if failure.Validator != txvalidation.Validator(describeOnly) {
		t.Fatalf("describe-only failure validator = %v", failure.Validator)
	}

	// failure_description plus describe_failure: failure_description wins.
	withDescription := newDomTestDescribeValidator(txvalidation.StringPtr("ABC"))
	result = withDescription.Validate("x")
	failure = result.Failures[0]
	if failure.Description == nil || *failure.Description != "ABC" {
		t.Fatalf("failure_description priority = %v, want ABC", failure.Description)
	}

	// Inline description inside Validate wins over describe_failure.
	inline := &domTestInlineDescriptionValidator{}
	result = inline.Validate("x")
	failure = result.Failures[0]
	if failure.Description == nil || *failure.Description != "ABC" {
		t.Fatalf("inline description = %v, want ABC", failure.Description)
	}
	if failure.Value == nil || *failure.Value != "x" {
		t.Fatalf("inline failure value = %v, want x", failure.Value)
	}
	if failure.Validator != txvalidation.Validator(inline) {
		t.Fatalf("inline failure validator = %v", failure.Validator)
	}

	// Upstream regression: Integer's NotANumber describes as an integer.
	integerResult := txvalidation.NewInteger().Validate("x")
	if integerResult.IsValid() || len(integerResult.FailureDescriptions()) != 1 || integerResult.FailureDescriptions()[0] != "Must be a valid integer." {
		t.Fatalf("Integer(x) descriptions = %v", integerResult.FailureDescriptions())
	}
}

func TestNumberValidation(t *testing.T) {
	cases := []struct {
		value     string
		minimum   any
		maximum   any
		wantValid bool
	}{
		{"123", nil, nil, true},
		{"-123", nil, nil, true},
		{"123.45", nil, nil, true},
		{"1.23e-4", nil, nil, true},
		{"abc", nil, nil, false},
		{"123", 100, 200, true},
		{"99", 100, 200, false},
		{"201", 100, 200, false},
		{"1.23e4", 0, 50000, true},
		{"inf", nil, nil, false},
		{"nan", nil, nil, false},
		{"-inf", nil, nil, false},
		{"-4", 0, 5, false},
		{"2", -3, 0, false},
		{"-2", -3, 0, true},
		{" 5 ", 0, 10, true},
		{"1_0", nil, nil, true},
		{"0x10", nil, nil, false},
		{"1e999", nil, nil, false},
		{"٣", 0, 10, true},
		{"３.５", 0, 10, true},
		{"", nil, nil, false},
		{"1_0.5", nil, nil, true},
		{"1._5", nil, nil, false},
		{"1e_2", nil, nil, false},
	}
	for _, testCase := range cases {
		options := []txvalidation.NumberOption{}
		if testCase.minimum != nil {
			options = append(options, txvalidation.WithNumberMinimum(testCase.minimum))
		}
		if testCase.maximum != nil {
			options = append(options, txvalidation.WithNumberMaximum(testCase.maximum))
		}
		validator := txvalidation.NewNumber(options...)
		result := validator.Validate(testCase.value)
		if result.IsValid() != testCase.wantValid {
			t.Errorf("Number(%v, %v).Validate(%q) valid = %v, want %v (failures=%v)",
				testCase.minimum, testCase.maximum, testCase.value, result.IsValid(), testCase.wantValid, result.Failures)
			continue
		}
		if !testCase.wantValid {
			if len(result.Failures) != 1 {
				t.Errorf("Number.Validate(%q) failures = %d", testCase.value, len(result.Failures))
				continue
			}
			failure := result.Failures[0]
			if failure.Validator != txvalidation.Validator(validator) || failure.Value == nil || *failure.Value != testCase.value {
				t.Errorf("Number failure metadata = %+v", failure)
			}
			if failure.Description == nil {
				t.Errorf("Number failure description is nil for %q", testCase.value)
			}
		}
	}

	descriptionCases := []struct {
		name      string
		validator *txvalidation.Number
		value     string
		want      string
		wantKind  txvalidation.FailureKind
	}{
		{"not a number", txvalidation.NewNumber(), "abc", "Must be a valid number.", txvalidation.FailureKindNumberNotANumber},
		{"bounded low", txvalidation.NewNumber(txvalidation.WithNumberMinimum(0), txvalidation.WithNumberMaximum(10)), "-1", "Must be between 0 and 10.", txvalidation.FailureKindNumberNotInRange},
		{"bounded high", txvalidation.NewNumber(txvalidation.WithNumberMinimum(0), txvalidation.WithNumberMaximum(10)), "11", "Must be between 0 and 10.", txvalidation.FailureKindNumberNotInRange},
		{"minimum only", txvalidation.NewNumber(txvalidation.WithNumberMinimum(0)), "-1", "Must be greater than or equal to 0.", txvalidation.FailureKindNumberNotInRange},
		{"maximum only", txvalidation.NewNumber(txvalidation.WithNumberMaximum(10)), "11", "Must be less than or equal to 10.", txvalidation.FailureKindNumberNotInRange},
		{"float bounds", txvalidation.NewNumber(txvalidation.WithNumberMinimum(0.5), txvalidation.WithNumberMaximum(1.5)), "2", "Must be between 0.5 and 1.5.", txvalidation.FailureKindNumberNotInRange},
		{"infinity", txvalidation.NewNumber(), "inf", "Must be a valid number.", txvalidation.FailureKindNumberNotANumber},
	}
	for _, testCase := range descriptionCases {
		result := testCase.validator.Validate(testCase.value)
		if result.IsValid() {
			t.Errorf("%s: expected failure", testCase.name)
			continue
		}
		failure := result.Failures[0]
		if failure.Description == nil || *failure.Description != testCase.want {
			t.Errorf("%s: description = %v, want %q", testCase.name, failure.Description, testCase.want)
		}
		if !failure.IsKind(testCase.wantKind) {
			t.Errorf("%s: kind = %q, want %q", testCase.name, failure.Kind, testCase.wantKind)
		}
	}
}

func TestIntegerValidation(t *testing.T) {
	cases := []struct {
		value     string
		minimum   any
		maximum   any
		wantValid bool
	}{
		{"123", nil, nil, true},
		{"-123", nil, nil, true},
		{"123.45", nil, nil, false},
		{"1.23e-4", nil, nil, false},
		{"abc", nil, nil, false},
		{"123", 100, 200, true},
		{"99", 100, 200, false},
		{"201", 100, 200, false},
		{"1.23e4", nil, nil, false},
		{"123.", nil, nil, false},
		{"123_456", nil, nil, true},
		{"_123_456", nil, nil, false},
		{"-123", -123, -123, true},
		{"+3", nil, nil, true},
		{" 2 ", nil, nil, true},
		{"٣", nil, nil, true},
		{"x", nil, nil, false},
		{"1_0", 0, 20, true},
	}
	for _, testCase := range cases {
		options := []txvalidation.NumberOption{}
		if testCase.minimum != nil {
			options = append(options, txvalidation.WithNumberMinimum(testCase.minimum))
		}
		if testCase.maximum != nil {
			options = append(options, txvalidation.WithNumberMaximum(testCase.maximum))
		}
		validator := txvalidation.NewInteger(options...)
		result := validator.Validate(testCase.value)
		if result.IsValid() != testCase.wantValid {
			t.Errorf("Integer(%v, %v).Validate(%q) valid = %v, want %v (failures=%v)",
				testCase.minimum, testCase.maximum, testCase.value, result.IsValid(), testCase.wantValid, result.Failures)
		}
	}

	// Kinds and descriptions.
	integerValidator := txvalidation.NewInteger()
	result := integerValidator.Validate("1.0")
	if result.IsValid() || !result.Failures[0].IsKind(txvalidation.FailureKindIntegerNotAnInteger) {
		t.Fatalf("Integer(1.0) = %+v", result)
	}
	if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be a valid integer."}) {
		t.Fatalf("Integer(1.0) descriptions = %v", got)
	}
	result = integerValidator.Validate("abc")
	if !result.Failures[0].IsKind(txvalidation.FailureKindNumberNotANumber) {
		t.Fatalf("Integer(abc) kind = %q, want Number.NotANumber", result.Failures[0].Kind)
	}
	if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be a valid integer."}) {
		t.Fatalf("Integer(abc) descriptions = %v", got)
	}
	bounded := txvalidation.NewInteger(txvalidation.WithNumberMinimum(1), txvalidation.WithNumberMaximum(5))
	result = bounded.Validate("6")
	if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be between 1 and 5."}) {
		t.Fatalf("Integer(6) descriptions = %v", got)
	}
	if failure := result.Failures[0]; failure.Validator != txvalidation.Validator(bounded) {
		t.Fatalf("Integer failure validator = %v", failure.Validator)
	}
	if got := txvalidation.NewInteger(txvalidation.WithNumberMinimum(1)).Validate("0").FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be greater than or equal to 1."}) {
		t.Fatalf("Integer(min=1) descriptions = %v", got)
	}
	if got := txvalidation.NewInteger(txvalidation.WithNumberMaximum(5)).Validate("6").FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be less than or equal to 5."}) {
		t.Fatalf("Integer(max=5) descriptions = %v", got)
	}
	// An out-of-range failure reports the range description, not the integer
	// message.
	if got := bounded.Validate("0").FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be between 1 and 5."}) {
		t.Fatalf("Integer(0) descriptions = %v", got)
	}
}

func TestRegexValidation(t *testing.T) {
	cases := []struct {
		pattern   string
		value     string
		flags     int
		wantValid bool
	}{
		{`\d+`, "123", 0, true},
		{`\d+`, "abc", 0, false},
		{`[a-z]+`, "abc", 0, true},
		{`[a-z]+`, "ABC", 0, false},
		{`[a-z]+`, "ABC", 2, true}, // re.IGNORECASE
		{`\w+`, "abc123", 0, true},
		{`\w+`, "!@#", 0, false},
		{`abc`, "abcd", 0, false}, // fullmatch, not search
		{`a.c`, "a\nc", 0, false},
		{`a.c`, "a\nc", 16, true}, // re.DOTALL
		{``, "", 0, true},
	}
	for _, testCase := range cases {
		options := []txvalidation.RegexOption{}
		if testCase.flags != 0 {
			options = append(options, txvalidation.WithRegexFlags(testCase.flags))
		}
		validator := txvalidation.NewRegex(testCase.pattern, options...)
		result := validator.Validate(testCase.value)
		if result.IsValid() != testCase.wantValid {
			t.Errorf("Regex(%q, flags=%d).Validate(%q) = %v, want %v",
				testCase.pattern, testCase.flags, testCase.value, result.IsValid(), testCase.wantValid)
		}
		if !result.IsValid() && !result.Failures[0].IsKind(txvalidation.FailureKindRegexNoResults) {
			t.Errorf("Regex failure kind = %q", result.Failures[0].Kind)
		}
	}

	validator := txvalidation.NewRegex(`\d+`)
	result := validator.Validate("abc")
	if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{`Must match regular expression '\\d+' (flags=0).`}) {
		t.Fatalf("Regex description = %v", got)
	}
	if result.Failures[0].Validator != txvalidation.Validator(validator) {
		t.Fatalf("Regex failure validator = %v", result.Failures[0].Validator)
	}
	flagsValidator := txvalidation.NewRegex("abc", txvalidation.WithRegexFlags(2))
	if got := flagsValidator.Validate("xyz").FailureDescriptions(); len(got) != 1 || !strings.Contains(got[0], "(flags=2)") {
		t.Fatalf("Regex flags description = %v", got)
	}
	custom := txvalidation.NewRegex(`\d+`, txvalidation.WithRegexFailureDescription("digits only"))
	if got := custom.Validate("abc").FailureDescriptions(); !reflect.DeepEqual(got, []string{"digits only"}) {
		t.Fatalf("Regex custom description = %v", got)
	}
	// Invalid regex fails validation rather than panicking.
	if result := txvalidation.NewRegex("(").Validate("x"); result.IsValid() {
		t.Fatalf("invalid regex should not validate")
	}
}

func TestLengthValidation(t *testing.T) {
	cases := []struct {
		value     string
		minimum   *int
		maximum   *int
		wantValid bool
	}{
		{"", nil, nil, true},
		{"test", nil, nil, true},
		{"test", domIntPtr(5), nil, false},
		{"test", nil, domIntPtr(3), false},
		{"test", domIntPtr(4), domIntPtr(4), true},
		{"test", domIntPtr(2), domIntPtr(6), true},
		{"héllo", domIntPtr(5), domIntPtr(5), true}, // unicode code points
	}
	for _, testCase := range cases {
		options := []txvalidation.LengthOption{}
		if testCase.minimum != nil {
			options = append(options, txvalidation.WithLengthMinimum(*testCase.minimum))
		}
		if testCase.maximum != nil {
			options = append(options, txvalidation.WithLengthMaximum(*testCase.maximum))
		}
		validator := txvalidation.NewLength(options...)
		result := validator.Validate(testCase.value)
		if result.IsValid() != testCase.wantValid {
			t.Errorf("Length(min=%v, max=%v).Validate(%q) = %v, want %v",
				testCase.minimum, testCase.maximum, testCase.value, result.IsValid(), testCase.wantValid)
		}
		if !result.IsValid() {
			failure := result.Failures[0]
			if !failure.IsKind(txvalidation.FailureKindLengthIncorrect) || failure.Validator != txvalidation.Validator(validator) {
				t.Errorf("Length failure = %+v", failure)
			}
			if failure.Value == nil || *failure.Value != testCase.value {
				t.Errorf("Length failure value = %v", failure.Value)
			}
		}
	}

	descriptionCases := []struct {
		name      string
		validator *txvalidation.Length
		value     string
		want      string
	}{
		{"both", txvalidation.NewLength(txvalidation.WithLengthMinimum(2), txvalidation.WithLengthMaximum(4)), "a", "Must be between 2 and 4 characters."},
		{"max", txvalidation.NewLength(txvalidation.WithLengthMaximum(4)), "abcde", "Must be shorter than 4 characters."},
		{"min", txvalidation.NewLength(txvalidation.WithLengthMinimum(2)), "a", "Must be longer than 2 characters."},
	}
	for _, testCase := range descriptionCases {
		result := testCase.validator.Validate(testCase.value)
		if result.IsValid() {
			t.Errorf("%s: expected failure", testCase.name)
			continue
		}
		if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{testCase.want}) {
			t.Errorf("%s: description = %v, want %q", testCase.name, got, testCase.want)
		}
	}
	customLength := txvalidation.NewLength(txvalidation.WithLengthMinimum(10), txvalidation.WithLengthFailureDescription("bad length"))
	if got := customLength.Validate("a").FailureDescriptions(); !reflect.DeepEqual(got, []string{"bad length"}) {
		t.Fatalf("Length custom description = %v", got)
	}
}

func TestFunctionAndURLValidation(t *testing.T) {
	valid := txvalidation.NewFunction(func(value string) bool { return value == "ok" }, "must be ok")
	if result := valid.Validate("ok"); !result.IsValid() {
		t.Fatalf("Function(ok) should be valid")
	}
	result := valid.Validate("no")
	if result.IsValid() {
		t.Fatalf("Function(no) should be invalid")
	}
	if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{"must be ok"}) {
		t.Fatalf("Function description = %v", got)
	}
	failure := result.Failures[0]
	if failure.Validator != txvalidation.Validator(valid) || !failure.IsKind(txvalidation.FailureKindFunctionReturnedFalse) {
		t.Fatalf("Function failure = %+v", failure)
	}
	if failure.Value == nil || *failure.Value != "no" {
		t.Fatalf("Function failure value = %v", failure.Value)
	}

	// No failure description: the failure has a nil description and
	// FailureDescriptions is empty.
	noDescription := txvalidation.NewFunction(func(value string) bool { return false })
	result = noDescription.Validate("x")
	if result.IsValid() || result.Failures[0].Description != nil || len(result.FailureDescriptions()) != 0 {
		t.Fatalf("Function without description = %+v", result)
	}
	if validationResult := txvalidation.NewFunction(nil).Validate("x"); validationResult.IsValid() {
		t.Fatalf("Function with nil function should be invalid")
	}

	// URL validation matches the Python oracle.
	urlCases := []struct {
		url  string
		want bool
	}{
		{"http://example.com", true},
		{"https://example.com", true},
		{"www.example.com", false},
		{"://example.com", false},
		{"https:///path", false},
		{"redis://username:pass[word@localhost:6379/0", false},
		{"", false},
		{"foo://bar", true},
		{"mailto:user@example.com", false},
		{"//example.com", false},
		{"https://[::1]:80/x", true},
		{"https://[::1", false},
		{"ftp://a b", true},
	}
	urlValidator := txvalidation.NewURL()
	for _, testCase := range urlCases {
		result := urlValidator.Validate(testCase.url)
		if result.IsValid() != testCase.want {
			t.Errorf("URL.Validate(%q) = %v, want %v", testCase.url, result.IsValid(), testCase.want)
		}
		if !testCase.want {
			failure := result.Failures[0]
			if failure.Validator != txvalidation.Validator(urlValidator) || !failure.IsKind(txvalidation.FailureKindURLInvalid) {
				t.Errorf("URL failure metadata = %+v", failure)
			}
			if got := result.FailureDescriptions(); !reflect.DeepEqual(got, []string{"Must be a valid URL."}) {
				t.Errorf("URL description = %v", got)
			}
		}
	}
	customURL := txvalidation.NewURL("not a url")
	if got := customURL.Validate("notaurl").FailureDescriptions(); !reflect.DeepEqual(got, []string{"not a url"}) {
		t.Fatalf("URL custom description = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Workers (worker.go)
// ---------------------------------------------------------------------------

func domWorkerStates(messages []any) []WorkerState {
	states := make([]WorkerState, 0, len(messages))
	for _, message := range messages {
		if stateChanged, ok := message.(*WorkerStateChanged); ok {
			states = append(states, stateChanged.State)
		}
	}
	return states
}

func TestWorkerLifecycleAndMessages(t *testing.T) {
	node := newDOMTestPostNode(WithDOMID("worker-node"))
	started := make(chan struct{})
	release := make(chan struct{})
	work := func(ctx context.Context) (int, error) {
		close(started)
		<-release
		return 7, nil
	}
	worker := NewWorker(node, work, WithWorkerName("named"), WithWorkerGroup("grp"), WithWorkerDescription("desc"))
	if worker.Node() != any(node) {
		t.Fatalf("Node() = %v", worker.Node())
	}
	if worker.Name() != "named" || worker.Group() != "grp" || worker.Description() != "desc" {
		t.Fatalf("worker metadata = (%q, %q, %q)", worker.Name(), worker.Group(), worker.Description())
	}
	if !worker.ExitOnError() || worker.IsThreadWorker() {
		t.Fatalf("worker flags = exitOnError:%v thread:%v", worker.ExitOnError(), worker.IsThreadWorker())
	}
	if worker.State() != WorkerStatePending {
		t.Fatalf("initial state = %v, want PENDING", worker.State())
	}
	if worker.IsRunning() || worker.IsFinished() || worker.IsCancelled() {
		t.Fatalf("fresh worker status flags unexpected")
	}
	if worker.CompletedSteps() != 0 || worker.TotalSteps() != nil || worker.Progress() != 0 {
		t.Fatalf("fresh progress unexpected")
	}
	if worker.Result() != nil || worker.Error() != nil {
		t.Fatalf("fresh result/error should be nil")
	}
	if worker.CreatedTime() <= 0 {
		t.Fatalf("CreatedTime() = %v", worker.CreatedTime())
	}

	posted := node.postedMessages()
	if len(posted) != 1 {
		t.Fatalf("constructor posted %d messages, want 1", len(posted))
	}
	stateChanged, ok := posted[0].(*WorkerStateChanged)
	if !ok {
		t.Fatalf("posted message type = %T, want *WorkerStateChanged", posted[0])
	}
	if stateChanged.Worker != worker || stateChanged.State != WorkerStatePending {
		t.Fatalf("pending message = %+v", stateChanged)
	}
	if stateChanged.Namespace() != "worker" || stateChanged.HandlerName() != "on_worker_state_changed" || stateChanged.Bubble() {
		t.Fatalf("message metadata = ns:%q handler:%q bubble:%v", stateChanged.Namespace(), stateChanged.HandlerName(), stateChanged.Bubble())
	}

	// Waiting before start is an error.
	if _, err := worker.Wait(); err == nil {
		t.Fatalf("Wait before Start should fail")
	} else {
		var workerErr *WorkerError
		if !errors.As(err, &workerErr) {
			t.Fatalf("Wait before Start = %T, want *WorkerError", err)
		}
		if want := "Worker must be started before calling this method."; err.Error() != want {
			t.Fatalf("Wait before Start message = %q, want %q", err.Error(), want)
		}
	}

	// Start and complete.
	doneStates := make(chan WorkerState, 1)
	worker.Start(nil, func(finished *Worker) { doneStates <- finished.State() })
	if worker.State() != WorkerStateRunning || !worker.IsRunning() {
		t.Fatalf("state after Start = %v", worker.State())
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start")
	}
	close(release)
	result, err := worker.Wait()
	if err != nil || result != 7 {
		t.Fatalf("Wait() = (%v, %v), want (7, nil)", result, err)
	}
	select {
	case state := <-doneStates:
		if state != WorkerStateSuccess {
			t.Fatalf("done callback state = %v, want SUCCESS", state)
		}
	default:
		t.Fatalf("done callback was not called before Wait returned")
	}
	if worker.State() != WorkerStateSuccess || !worker.IsFinished() {
		t.Fatalf("final state = %v", worker.State())
	}
	if worker.Result() != 7 || worker.Error() != nil {
		t.Fatalf("Result/Error = %v/%v", worker.Result(), worker.Error())
	}
	// Waiting again returns the stored result.
	if result, err := worker.Wait(); err != nil || result != 7 {
		t.Fatalf("second Wait() = (%v, %v)", result, err)
	}
	// Starting again is a no-op.
	messageCount := len(node.postedMessages())
	worker.Start(nil)
	if len(node.postedMessages()) != messageCount || worker.State() != WorkerStateSuccess {
		t.Fatalf("Start on completed worker should be a no-op")
	}
	wantStates := []WorkerState{WorkerStatePending, WorkerStateRunning, WorkerStateSuccess}
	if got := domWorkerStates(node.postedMessages()); !reflect.DeepEqual(got, wantStates) {
		t.Fatalf("state change messages = %v, want %v", got, wantStates)
	}
}

func TestWorkerErrorsAndExitOnError(t *testing.T) {
	boom := errors.New("boom")

	// Error worker with exit_on_error=true forwards WorkerFailed to the app.
	app := newDOMTestApp()
	node := newDOMTestPostNode()
	worker := NewWorker(node, func() error { return boom })
	worker.Start(app)
	_, err := worker.Wait()
	var failed *WorkerFailed
	if !errors.As(err, &failed) {
		t.Fatalf("Wait() = %v, want *WorkerFailed", err)
	}
	if !errors.Is(err, boom) || !errors.Is(failed.Err, boom) {
		t.Fatalf("WorkerFailed error wrapping failed: %v", err)
	}
	if want := "Worker raised exception: boom"; err.Error() != want {
		t.Fatalf("WorkerFailed message = %q, want %q", err.Error(), want)
	}
	if worker.State() != WorkerStateError || !errors.Is(worker.Error(), boom) {
		t.Fatalf("error worker state = %v error=%v", worker.State(), worker.Error())
	}
	if len(app.handled) != 1 {
		t.Fatalf("app handled %d errors, want 1", len(app.handled))
	}
	handledFailed := &WorkerFailed{}
	ok := errors.As(app.handled[0], &handledFailed)
	if !ok || !errors.Is(handledFailed, boom) {
		t.Fatalf("handled error = %#v", app.handled[0])
	}
	if got := domWorkerStates(node.postedMessages()); !reflect.DeepEqual(got, []WorkerState{WorkerStatePending, WorkerStateRunning, WorkerStateError}) {
		t.Fatalf("error state messages = %v", got)
	}

	// exit_on_error=false suppresses the app notification, but Wait still
	// reports WorkerFailed.
	quietApp := newDOMTestApp()
	quiet := NewWorker(newDOMTestPostNode(), func() error { return boom }, WithWorkerExitOnError(false))
	quiet.Start(quietApp)
	_, err = quiet.Wait()
	var quietFailed *WorkerFailed
	if !errors.As(err, &quietFailed) || !errors.Is(err, boom) {
		t.Fatalf("quiet worker Wait() = %v", err)
	}
	if len(quietApp.handled) != 0 {
		t.Fatalf("exit_on_error=false should not notify the app, got %v", quietApp.handled)
	}

	// A panic in the work function is reported as a worker failure.
	panicWorker := NewWorker(newDOMTestPostNode(), func() { panic("kaboom") })
	panicWorker.Start(nil)
	_, err = panicWorker.Wait()
	var panicFailed *WorkerFailed
	if !errors.As(err, &panicFailed) || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("panic worker Wait() = %v", err)
	}
	if panicWorker.State() != WorkerStateError {
		t.Fatalf("panic worker state = %v", panicWorker.State())
	}

	// Unsupported work types.
	badWorker := NewWorker(newDOMTestPostNode(), 42)
	badWorker.Start(nil)
	_, err = badWorker.Wait()
	if !errors.As(err, &failed) || !strings.Contains(err.Error(), "Unsupported attempt to run an async worker") {
		t.Fatalf("bad worker Wait() = %v", err)
	}
	badThread := NewWorker(newDOMTestPostNode(), nil, WithWorkerThread(true))
	badThread.Start(nil)
	_, err = badThread.Wait()
	if !strings.Contains(fmtError(err), "Unsupported attempt to run a thread worker") {
		t.Fatalf("bad thread worker Wait() = %v", err)
	}

	// Thread workers still run Go functions.
	threadWorker := NewWorker(newDOMTestPostNode(), func() string { return "thread" }, WithWorkerThread(true))
	if !threadWorker.IsThreadWorker() {
		t.Fatalf("IsThreadWorker() should be true")
	}
	threadWorker.Start(nil)
	if result, err := threadWorker.Wait(); err != nil || result != "thread" {
		t.Fatalf("thread worker = (%v, %v)", result, err)
	}

	// Awaitable work values.
	awaitable := NewWorker(newDOMTestPostNode(), AwaitableResult{Fn: func() (any, error) { return "awaited", nil }})
	awaitable.Start(nil)
	if result, err := awaitable.Wait(); err != nil || result != "awaited" {
		t.Fatalf("awaitable worker = (%v, %v)", result, err)
	}
	awaitableError := NewWorker(newDOMTestPostNode(), AwaitableResult{Fn: func() (any, error) { return nil, boom }})
	awaitableError.Start(nil)
	if _, err := awaitableError.Wait(); !errors.Is(err, boom) {
		t.Fatalf("awaitable error worker = %v", err)
	}
	errorAwaitable := NewWorker(newDOMTestPostNode(), AwaitableError{Awaitable: domTestAwaitableFunc(func() error { return boom })})
	errorAwaitable.Start(nil)
	if _, err := errorAwaitable.Wait(); !errors.Is(err, boom) {
		t.Fatalf("AwaitableError worker = %v", err)
	}

	// Run can be called directly without starting a goroutine.
	direct := NewWorker(newDOMTestPostNode(), func() int { return 5 })
	if result, err := direct.Run(); err != nil || result != 5 {
		t.Fatalf("Run() = (%v, %v)", result, err)
	}
	if direct.State() != WorkerStatePending {
		t.Fatalf("Run() should not change the worker state, got %v", direct.State())
	}
}

type domTestAwaitableFunc func() error

func (f domTestAwaitableFunc) Await() error { return f() }

func fmtError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestWorkerCancelDeadlockAndStatus(t *testing.T) {
	node := newDOMTestPostNode()
	started := make(chan struct{})
	cancelWorker := NewWorker(node, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	cancelWorker.Start(nil)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not start")
	}
	cancelWorker.Cancel()
	select {
	case <-cancelWorker.CancelledEvent():
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled event was not set")
	}
	_, err := cancelWorker.Wait()
	var cancelled *WorkerCancelled
	if !errors.As(err, &cancelled) {
		t.Fatalf("cancelled Wait() = %v, want *WorkerCancelled", err)
	}
	if want := "Worker was cancelled, and did not complete."; err.Error() != want {
		t.Fatalf("WorkerCancelled message = %q, want %q", err.Error(), want)
	}
	if !cancelWorker.IsCancelled() || !cancelWorker.IsFinished() || cancelWorker.State() != WorkerStateCancelled {
		t.Fatalf("cancelled worker status = state:%v cancelled:%v finished:%v",
			cancelWorker.State(), cancelWorker.IsCancelled(), cancelWorker.IsFinished())
	}
	if got := domWorkerStates(node.postedMessages()); !reflect.DeepEqual(got, []WorkerState{WorkerStatePending, WorkerStateRunning, WorkerStateCancelled}) {
		t.Fatalf("cancel state messages = %v", got)
	}

	// Cancelling a pending worker sets the event; Wait before Start is still an
	// error.
	pending := NewWorker(newDOMTestPostNode(), func() {})
	pending.Cancel()
	select {
	case <-pending.CancelledEvent():
	default:
		t.Fatalf("Cancel on pending worker should set CancelledEvent")
	}
	if _, err := pending.Wait(); err == nil {
		t.Fatalf("Wait on cancelled pending worker should fail")
	}
	// Cancelling while pending does not cancel the task created later (Python
	// only cancels an existing task); the worker still runs to completion.
	pending.Start(nil)
	if _, err := pending.Wait(); err != nil {
		t.Fatalf("cancelled-while-pending worker Wait() = %v, want success", err)
	}
	if pending.State() != WorkerStateSuccess || !pending.IsCancelled() {
		t.Fatalf("pending-cancelled worker state = %v cancelled=%v", pending.State(), pending.IsCancelled())
	}

	// Deadlock detection when waiting from inside the worker.
	var deadlockErr error
	var selfWorker *Worker
	selfWorker = NewWorker(newDOMTestPostNode(), func() error {
		_, deadlockErr = selfWorker.Wait()
		return nil
	})
	selfWorker.Start(nil)
	if _, err := selfWorker.Wait(); err != nil {
		t.Fatalf("self worker Wait() = %v", err)
	}
	var deadlock *DeadlockError
	if !errors.As(deadlockErr, &deadlock) {
		t.Fatalf("inner Wait() = %v, want *DeadlockError", deadlockErr)
	}
	if want := "Can't call worker.wait from within the worker function!"; deadlockErr.Error() != want {
		t.Fatalf("DeadlockError message = %q, want %q", deadlockErr.Error(), want)
	}

	// WaitContext returns early when its context expires.
	blocked := NewWorker(newDOMTestPostNode(), func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	blocked.Start(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := blocked.WaitContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WaitContext() = %v, want DeadlineExceeded", err)
	}
	blocked.Cancel()
	if _, err := blocked.Wait(); err == nil {
		t.Fatalf("blocked worker Wait after cancel should fail")
	}

	// GetCurrentWorker outside and inside a worker.
	if _, err := GetCurrentWorker(); err == nil {
		t.Fatalf("GetCurrentWorker outside a worker should fail")
	} else {
		var noActive *NoActiveWorker
		if !errors.As(err, &noActive) {
			t.Fatalf("GetCurrentWorker error = %T, want *NoActiveWorker", err)
		}
		if want := "There is no active worker in this task or thread."; err.Error() != want {
			t.Fatalf("NoActiveWorker message = %q, want %q", err.Error(), want)
		}
	}
	var seenWorker *Worker
	var seenErr error
	currentWorker := NewWorker(newDOMTestPostNode(), func() {
		seenWorker, seenErr = GetCurrentWorker()
	})
	currentWorker.Start(nil)
	if _, err := currentWorker.Wait(); err != nil {
		t.Fatalf("current worker Wait() = %v", err)
	}
	if seenErr != nil || seenWorker != currentWorker {
		t.Fatalf("GetCurrentWorker inside worker = (%v, %v)", seenWorker, seenErr)
	}
}

func TestWorkerProgressDescriptionAndDefaults(t *testing.T) {
	node := newDOMTestPostNode()
	worker := NewWorker(node, func() {})
	if worker.Name() != "" || worker.Group() != "default" || worker.Description() != "" {
		t.Fatalf("default metadata = (%q, %q, %q)", worker.Name(), worker.Group(), worker.Description())
	}
	if !worker.ExitOnError() || worker.IsThreadWorker() {
		t.Fatalf("default flags unexpected")
	}
	worker.Update(nil)
	if worker.CompletedSteps() != 0 || worker.TotalSteps() != nil || worker.Progress() != 0 {
		t.Fatalf("Update(nil) changed progress")
	}
	worker.Update(domIntPtr(3), domIntPtr(10))
	if worker.CompletedSteps() != 3 || worker.TotalSteps() == nil || *worker.TotalSteps() != 10 {
		t.Fatalf("steps = %d/%v", worker.CompletedSteps(), worker.TotalSteps())
	}
	if math.Abs(worker.Progress()-30) > 1e-9 {
		t.Fatalf("Progress() = %v, want 30", worker.Progress())
	}
	worker.Advance()
	if worker.CompletedSteps() != 4 {
		t.Fatalf("Advance() completed = %d", worker.CompletedSteps())
	}
	if math.Abs(worker.Progress()-40) > 1e-9 {
		t.Fatalf("Progress() = %v, want 40", worker.Progress())
	}
	worker.Advance(6)
	if worker.CompletedSteps() != 10 || worker.Progress() != 100 {
		t.Fatalf("Advance(6) = %d / %v", worker.CompletedSteps(), worker.Progress())
	}
	worker.Advance(5)
	if worker.CompletedSteps() != 15 || worker.Progress() != 100 {
		t.Fatalf("Progress should clamp to 100, got %v", worker.Progress())
	}
	// total_steps=-1 leaves the total unchanged.
	worker.Update(nil, domIntPtr(-1))
	if worker.TotalSteps() == nil || *worker.TotalSteps() != 10 {
		t.Fatalf("total after -1 = %v", worker.TotalSteps())
	}
	// nil total is indeterminate.
	worker.Update(nil, nil)
	if worker.TotalSteps() != nil || worker.Progress() != 0 {
		t.Fatalf("indeterminate progress = %v, total = %v", worker.Progress(), worker.TotalSteps())
	}
	// Zero and negative totals clamp to zero.
	worker.Update(nil, domIntPtr(0))
	if worker.TotalSteps() == nil || *worker.TotalSteps() != 0 || worker.Progress() != 0 {
		t.Fatalf("zero total = %v", worker.TotalSteps())
	}
	worker.Update(nil, domIntPtr(-5))
	if worker.TotalSteps() == nil || *worker.TotalSteps() != 0 || worker.Progress() != 0 {
		t.Fatalf("negative total = %v", worker.TotalSteps())
	}
	// Negative completed steps clamp progress to 0.
	worker.Update(domIntPtr(-100), domIntPtr(10))
	if worker.Progress() != 0 {
		t.Fatalf("negative progress = %v", worker.Progress())
	}

	// Description truncation at 1000 runes.
	long := strings.Repeat("x", 1005)
	truncated := NewWorker(node, func() {}, WithWorkerDescription(long))
	if got := truncated.Description(); got != strings.Repeat("x", 1000)+"..." {
		t.Fatalf("truncated description length = %d", len(got))
	}
	exact := strings.Repeat("y", 1000)
	if got := NewWorker(node, func() {}, WithWorkerDescription(exact)).Description(); got != exact {
		t.Fatalf("exact 1000-rune description was modified")
	}

	// State names.
	stateNames := map[WorkerState]string{
		WorkerStatePending:   "PENDING",
		WorkerStateRunning:   "RUNNING",
		WorkerStateCancelled: "CANCELLED",
		WorkerStateError:     "ERROR",
		WorkerStateSuccess:   "SUCCESS",
	}
	for state, want := range stateNames {
		if state.String() != want || state.Name() != want {
			t.Errorf("state %d = %q/%q, want %q", int(state), state.String(), state.Name(), want)
		}
	}
	if got := WorkerState(99).String(); !strings.Contains(got, "99") {
		t.Errorf("unknown state String() = %q", got)
	}

	// String representation.
	if got := worker.String(); !strings.Contains(got, "Worker(") || !strings.Contains(got, "PENDING") {
		t.Errorf("Worker.String() = %q", got)
	}

	// Message constructor metadata.
	message := NewWorkerStateChanged(worker, WorkerStateRunning)
	if message.Worker != worker || message.State != WorkerStateRunning {
		t.Fatalf("NewWorkerStateChanged fields unexpected")
	}
	if message.Namespace() != "worker" || message.HandlerName() != "on_worker_state_changed" || message.Bubble() {
		t.Fatalf("NewWorkerStateChanged metadata unexpected")
	}
}

func TestWorkerManager(t *testing.T) {
	app := newDOMTestApp()
	manager := NewWorkerManager(app)
	if manager.App() != any(app) {
		t.Fatalf("Manager.App() = %v", manager.App())
	}
	if manager.Len() != 0 || manager.Bool() || !manager.IsEmpty() || manager.String() != "WorkerManager()" {
		t.Fatalf("empty manager state unexpected: len=%d bool=%v str=%q", manager.Len(), manager.Bool(), manager.String())
	}

	node := newDOMTestPostNode(WithDOMID("node"))
	otherNode := newDOMTestPostNode(WithDOMID("other"))

	// _new_worker defaults: name from function, description from repr, started.
	first := manager.NewWorker(func() int { return 1 }, node)
	if first.Name() == "" || first.Description() == "" {
		t.Fatalf("default name/description = (%q, %q)", first.Name(), first.Description())
	}
	if !strings.Contains(first.Description(), "function") {
		t.Fatalf("default description = %q", first.Description())
	}
	if !manager.Contains(first) || manager.Len() != 1 || !manager.Bool() || manager.IsEmpty() {
		t.Fatalf("manager state after NewWorker unexpected")
	}
	if first.Node() != any(node) {
		t.Fatalf("worker node = %v", first.Node())
	}
	if result, err := first.Wait(); err != nil || result != 1 {
		t.Fatalf("first result = (%v, %v)", result, err)
	}
	if err := manager.WaitForComplete(first); err != nil {
		t.Fatalf("WaitForComplete(first): %v", err)
	}
	if !waitForWorkerCondition(func() bool { return !manager.Contains(first) }, 2*time.Second) {
		t.Fatalf("completed worker was not removed from the manager")
	}

	// Options are forwarded.
	custom := manager.NewWorker(func() {}, node,
		WithRunWorkerName("named"),
		WithRunWorkerGroup("grp"),
		WithRunWorkerDescription("desc"),
		WithRunWorkerExitOnError(false),
		WithRunWorkerStart(false),
		WithRunWorkerThread(true),
	)
	if custom.Name() != "named" || custom.Group() != "grp" || custom.Description() != "desc" {
		t.Fatalf("custom metadata = (%q, %q, %q)", custom.Name(), custom.Group(), custom.Description())
	}
	if custom.ExitOnError() || !custom.IsThreadWorker() {
		t.Fatalf("custom flags unexpected")
	}
	if custom.State() != WorkerStatePending || !manager.Contains(custom) {
		t.Fatalf("start=false worker state = %v", custom.State())
	}
	if _, err := custom.Wait(); err == nil {
		t.Fatalf("Wait before StartAll should fail")
	}
	manager.StartAll()
	if _, err := custom.Wait(); err != nil {
		t.Fatalf("StartAll worker Wait() = %v", err)
	}
	if !waitForWorkerCondition(func() bool { return !manager.Contains(custom) }, 2*time.Second) {
		t.Fatalf("StartAll worker was not removed")
	}

	// Manual AddWorker.
	manualManager := NewWorkerManager(app)
	manual := NewWorker(node, func() int { return 9 })
	if manualManager.Contains(manual) {
		t.Fatalf("manual worker should not be managed before AddWorker")
	}
	manualManager.AddWorker(manual, true, false)
	if !manualManager.Contains(manual) || manualManager.Len() != 1 {
		t.Fatalf("AddWorker did not add the worker")
	}
	if result, err := manual.Wait(); err != nil || result != 9 {
		t.Fatalf("manual worker result = (%v, %v)", result, err)
	}

	// Creation ordering and removal.
	ordered := NewWorkerManager(app)
	w1 := ordered.NewWorker(func() {}, node, WithRunWorkerStart(false), WithRunWorkerGroup("order"))
	w2 := ordered.NewWorker(func() {}, node, WithRunWorkerStart(false), WithRunWorkerGroup("order"))
	workers := ordered.Workers()
	if len(workers) != 2 || workers[0] != w1 || workers[1] != w2 {
		t.Fatalf("Workers() order = %v, want [w1 w2]", workers)
	}
	reversed := ordered.ReverseWorkers()
	if len(reversed) != 2 || reversed[0] != w2 || reversed[1] != w1 {
		t.Fatalf("ReverseWorkers() order = %v, want [w2 w1]", reversed)
	}
	ordered.RemoveWorker(w1)
	if ordered.Contains(w1) || ordered.Len() != 1 {
		t.Fatalf("RemoveWorker failed")
	}
	ordered.RemoveWorker(w2)
	if ordered.Len() != 0 {
		t.Fatalf("RemoveWorker(w2) failed")
	}

	// Exclusive workers cancel other workers in the same group on the same node.
	groupManager := NewWorkerManager(app)
	ctxWork := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	g1 := groupManager.NewWorker(ctxWork, node, WithRunWorkerGroup("g"))
	if !waitForWorkerCondition(func() bool { return g1.State() == WorkerStateRunning }, 2*time.Second) {
		t.Fatalf("g1 did not start")
	}
	otherGroup := groupManager.NewWorker(ctxWork, node, WithRunWorkerGroup("h"))
	if !waitForWorkerCondition(func() bool { return otherGroup.State() == WorkerStateRunning }, 2*time.Second) {
		t.Fatalf("otherGroup did not start")
	}
	// CancelGroup only affects the requested group.
	cancelledGroup := groupManager.CancelGroup(node, "h")
	if len(cancelledGroup) != 1 || cancelledGroup[0] != otherGroup {
		t.Fatalf("CancelGroup(h) = %v", cancelledGroup)
	}
	var cancelledErr *WorkerCancelled
	if _, err := otherGroup.Wait(); !errors.As(err, &cancelledErr) {
		t.Fatalf("otherGroup Wait() = %v", err)
	}
	if g1.State() != WorkerStateRunning {
		t.Fatalf("CancelGroup(h) affected g1: %v", g1.State())
	}
	// An exclusive worker in group "g" cancels g1.
	g2 := groupManager.NewWorker(func() int { return 2 }, node, WithRunWorkerGroup("g"), WithRunWorkerExclusive(true))
	select {
	case <-g1.CancelledEvent():
	case <-time.After(2 * time.Second):
		t.Fatal("exclusive worker did not cancel g1")
	}
	if _, err := g1.Wait(); !errors.As(err, &cancelledErr) {
		t.Fatalf("g1 Wait() = %v, want *WorkerCancelled", err)
	}
	if result, err := g2.Wait(); err != nil || result != 2 {
		t.Fatalf("g2 = (%v, %v)", result, err)
	}

	// CancelNode only cancels workers on the given node.
	n1 := groupManager.NewWorker(ctxWork, node, WithRunWorkerGroup("n"))
	n2 := groupManager.NewWorker(ctxWork, otherNode, WithRunWorkerGroup("n"))
	if !waitForWorkerCondition(func() bool { return n1.State() == WorkerStateRunning && n2.State() == WorkerStateRunning }, 2*time.Second) {
		t.Fatalf("node workers did not start")
	}
	cancelledNode := groupManager.CancelNode(node)
	if len(cancelledNode) != 1 || cancelledNode[0] != n1 {
		t.Fatalf("CancelNode(node) = %v", cancelledNode)
	}
	if _, err := n1.Wait(); !errors.As(err, &cancelledErr) {
		t.Fatalf("n1 Wait() = %v, want *WorkerCancelled", err)
	}
	if n2.State() != WorkerStateRunning {
		t.Fatalf("CancelNode(node) affected n2: %v", n2.State())
	}
	groupManager.CancelAll()
	select {
	case <-n2.CancelledEvent():
	case <-time.After(2 * time.Second):
		t.Fatal("CancelAll did not cancel n2")
	}
	if _, err := n2.Wait(); !errors.As(err, &cancelledErr) {
		t.Fatalf("n2 Wait() = %v, want *WorkerCancelled", err)
	}

	// WaitForComplete returns the first error and waits for all workers when
	// called without arguments.
	errorManager := NewWorkerManager(app)
	okWorker := errorManager.NewWorker(func() int { return 3 }, node, WithRunWorkerGroup("ok"))
	failWorker := errorManager.NewWorker(func() error { return errors.New("nope") }, otherNode, WithRunWorkerGroup("fail"))
	err := errorManager.WaitForComplete(okWorker, failWorker)
	var failed *WorkerFailed
	if !errors.As(err, &failed) || failed.Err.Error() != "nope" {
		t.Fatalf("WaitForComplete(ok, fail) = %v, want *WorkerFailed(nope)", err)
	}
	if err := errorManager.WaitForComplete(okWorker); err != nil {
		t.Fatalf("WaitForComplete(ok) = %v", err)
	}
	allManager := NewWorkerManager(app)
	aWorker := allManager.NewWorker(func() int { return 1 }, node, WithRunWorkerGroup("a"))
	bWorker := allManager.NewWorker(func() int { return 2 }, node, WithRunWorkerGroup("b"))
	if err := allManager.WaitForComplete(); err != nil {
		t.Fatalf("WaitForComplete() = %v", err)
	}
	if result, err := aWorker.Wait(); err != nil || result != 1 {
		t.Fatalf("aWorker = (%v, %v)", result, err)
	}
	if result, err := bWorker.Wait(); err != nil || result != 2 {
		t.Fatalf("bWorker = (%v, %v)", result, err)
	}

	// String representation includes state counts.
	reprManager := NewWorkerManager(app)
	pending := reprManager.NewWorker(func() {}, node, WithRunWorkerStart(false), WithRunWorkerGroup("pending"))
	if got := reprManager.String(); !strings.Contains(got, "PENDING=1") {
		t.Fatalf("String() = %q, want PENDING=1", got)
	}
	if reprManager.Contains(pending) != true {
		t.Fatalf("pending worker should be managed")
	}
	// Nil manager receivers are safe.
	var nilManager *WorkerManager
	if nilManager.Len() != 0 || nilManager.Bool() || !nilManager.IsEmpty() || nilManager.App() != nil || nilManager.String() != "WorkerManager()" {
		t.Fatalf("nil manager behavior unexpected")
	}
	nilManager.CancelAll()
	nilManager.StartAll()
	nilManager.RemoveWorker(nil)
	if nilManager.Contains(nil) {
		t.Fatalf("nil manager should not contain nil worker")
	}
	if workers := nilManager.Workers(); workers != nil {
		t.Fatalf("nil manager Workers() = %v", workers)
	}
	if workers := nilManager.ReverseWorkers(); workers != nil {
		t.Fatalf("nil manager ReverseWorkers() = %v", workers)
	}
	if cancelled := nilManager.CancelGroup(node, "g"); cancelled != nil {
		t.Fatalf("nil manager CancelGroup() = %v", cancelled)
	}
	if cancelled := nilManager.CancelNode(node); cancelled != nil {
		t.Fatalf("nil manager CancelNode() = %v", cancelled)
	}
	if err := nilManager.WaitForComplete(); err != nil {
		t.Fatalf("nil manager WaitForComplete() = %v", err)
	}
}

// ---------------------------------------------------------------------------
// Additional hooks and helpers
// ---------------------------------------------------------------------------

type domTestActionWidget struct {
	DOMNode
	actionCalls []string
}

func newDomTestActionWidget() *domTestActionWidget {
	widget := &domTestActionWidget{}
	widget.Init(widget, nil)
	return widget
}

func (w *domTestActionWidget) CheckAction(action string, parameters ...any) *bool {
	w.actionCalls = append(w.actionCalls, action)
	switch action {
	case "enabled":
		value := true
		return &value
	case "disabled":
		value := false
		return &value
	}
	return nil
}

type domTestOnScreenWidget struct {
	DomTestRefreshWidget
	onScreen bool
}

func newDomTestOnScreenWidget() *domTestOnScreenWidget {
	widget := &domTestOnScreenWidget{}
	widget.Init(widget, nil)
	return widget
}

func (w *domTestOnScreenWidget) IsOnScreen() bool { return w.onScreen }

type domTestVariadicStylesApp struct {
	DomTestApp
	variadicCalls int
	lastAnimate   bool
}

func (a *domTestVariadicStylesApp) UpdateStyles(node any, animate ...bool) {
	a.variadicCalls++
	if len(animate) > 0 {
		a.lastAnimate = animate[0]
	}
}

type domTestSingleArgStylesApp struct {
	DomTestApp
	singleCalls int
}

func (a *domTestSingleArgStylesApp) UpdateStyles(node any) { a.singleCalls++ }

type domTestPlainApp struct {
	DOMNode
}

func newDomTestPlainApp() *domTestPlainApp {
	app := &domTestPlainApp{}
	app.Init(app, nil)
	return app
}

func (a *domTestPlainApp) IsExit() bool              { return false }
func (a *domTestPlainApp) Features() map[string]bool { return nil }

func TestDOMNodeExtraHooksAndHelpers(t *testing.T) {
	// Nil selector errors mimic Python's AttributeError.
	node := newDOMTestNode(WithDOMID("n"))
	if _, err := node.QueryOne(nil); err == nil || err.Error() != "'NoneType' object has no attribute '__name__'" {
		t.Fatalf("QueryOne(nil) = %v", err)
	} else {
		var attrErr *txtexterrors.DOMAttributeError
		if !errors.As(err, &attrErr) {
			t.Fatalf("QueryOne(nil) error type = %T, want *DOMAttributeError", err)
		}
	}
	if _, err := node.QueryExactlyOne(nil); err == nil {
		t.Fatalf("QueryExactlyOne(nil) should fail")
	}
	if _, err := node.QueryAncestor(nil); err == nil {
		t.Fatalf("QueryAncestor(nil) should fail")
	}

	// Query accepts a reflect.Type or a sample value as a type selector.
	child := newDOMTestPseudoNode(WithDOMID("child"))
	if err := node.AddChild(child); err != nil {
		t.Fatal(err)
	}
	query, err := node.Query(reflect.TypeOf(&DomTestPseudoNode{}))
	if err != nil {
		t.Fatalf("Query(type): %v", err)
	}
	if got := domTestIDs(query.Nodes()); !reflect.DeepEqual(got, []string{"child"}) {
		t.Fatalf("Query(type) = %v", got)
	}
	query, err = node.QueryChildren(&DomTestPseudoNode{})
	if err != nil || len(query.Nodes()) != 1 {
		t.Fatalf("QueryChildren(value) = (%v, %v)", query, err)
	}

	// RefreshNode(layout, repaint) hook signature.
	widget := newDOMTestRefreshWidget()
	widget.RefreshNode(true, false)
	if len(widget.refreshCalls) != 1 || widget.refreshCalls[0] != (DOMRefreshOptions{Repaint: false, Layout: true}) {
		t.Fatalf("RefreshNode(true, false) = %+v", widget.refreshCalls)
	}

	// ComponentClasses alias and PostRegister.
	c := newDOMTestC()
	if !reflect.DeepEqual(c.ComponentClasses(), c.GetComponentClasses()) {
		t.Fatalf("ComponentClasses() alias differs from GetComponentClasses()")
	}
	c.PostRegister(nil)

	// CheckAction override dispatch.
	actions := newDomTestActionWidget()
	if enabled := actions.CheckAction("enabled"); enabled == nil || !*enabled {
		t.Fatalf("CheckAction(enabled) = %v", enabled)
	}
	if enabled := actions.CheckAction("disabled"); enabled == nil || *enabled {
		t.Fatalf("CheckAction(disabled) = %v", enabled)
	}
	if enabled := actions.CheckAction("hidden", 1, "param"); enabled != nil {
		t.Fatalf("CheckAction(hidden) = %v, want nil", enabled)
	}
	if !reflect.DeepEqual(actions.actionCalls, []string{"enabled", "disabled", "hidden"}) {
		t.Fatalf("CheckAction calls = %v", actions.actionCalls)
	}

	// AutomaticRefresh only refreshes when on screen.
	onScreen := newDomTestOnScreenWidget()
	onScreen.AutomaticRefresh()
	if len(onScreen.refreshCalls) != 0 {
		t.Fatalf("off-screen AutomaticRefresh called Refresh")
	}
	onScreen.onScreen = true
	onScreen.AutomaticRefresh()
	if len(onScreen.refreshCalls) != 1 || onScreen.refreshCalls[0] != DefaultDOMRefreshOptions() {
		t.Fatalf("on-screen AutomaticRefresh = %+v", onScreen.refreshCalls)
	}

	// UpdateStyles dispatch with a variadic and a single-argument app hook.
	variadicApp := &domTestVariadicStylesApp{}
	variadicApp.Init(variadicApp, nil)
	variadicWidget := newDOMTestRefreshWidget()
	if err = variadicApp.AddChild(variadicWidget); err != nil {
		t.Fatal(err)
	}
	variadicWidget.UpdateNodeStyles(false)
	if variadicApp.variadicCalls != 1 || variadicApp.lastAnimate {
		t.Fatalf("variadic UpdateStyles calls = %d, lastAnimate = %v", variadicApp.variadicCalls, variadicApp.lastAnimate)
	}
	singleApp := &domTestSingleArgStylesApp{}
	singleApp.Init(singleApp, nil)
	singleWidget := newDOMTestRefreshWidget()
	if err = singleApp.AddChild(singleWidget); err != nil {
		t.Fatal(err)
	}
	singleWidget.UpdateNodeStyles()
	if singleApp.singleCalls != 1 {
		t.Fatalf("single-argument UpdateStyles calls = %d", singleApp.singleCalls)
	}

	// WorkersForApp caches managers per app and DOMNode.Workers uses it when
	// the app does not implement Workers() itself.
	if WorkersForApp(nil) != nil {
		t.Fatalf("WorkersForApp(nil) should be nil")
	}
	plainApp := newDomTestPlainApp()
	managerOne := WorkersForApp(plainApp)
	managerTwo := WorkersForApp(plainApp)
	if managerOne == nil || managerOne != managerTwo || managerOne.App() != any(plainApp) {
		t.Fatalf("WorkersForApp caching failed")
	}
	plainChild := newDOMTestNode(WithDOMID("plainchild"))
	if err = plainApp.AddChild(plainChild); err != nil {
		t.Fatal(err)
	}
	if plainChild.Workers() != managerOne {
		t.Fatalf("DOMNode.Workers() should use WorkersForApp")
	}
	plainWorker, err := plainChild.RunWorker(func() int { return 4 })
	if err != nil {
		t.Fatalf("RunWorker on plain app: %v", err)
	}
	if result, err := plainWorker.Wait(); err != nil || result != 4 {
		t.Fatalf("plain app worker = (%v, %v)", result, err)
	}

	// Workers with a nil node still run.
	nilNodeWorker := NewWorker(nil, func() int { return 8 })
	if nilNodeWorker.Node() != nil {
		t.Fatalf("nil node worker Node() = %v", nilNodeWorker.Node())
	}
	nilNodeWorker.Start(nil)
	if result, err := nilNodeWorker.Wait(); err != nil || result != 8 {
		t.Fatalf("nil node worker = (%v, %v)", result, err)
	}

	// Worker error types unwrap to WorkerError.
	var workerErr *WorkerError
	if !errors.As(NewDeadlockError("dead"), &workerErr) {
		t.Fatalf("DeadlockError should unwrap to WorkerError")
	}
	workerErr = nil
	if !errors.As(NewWorkerCancelled("cancelled"), &workerErr) {
		t.Fatalf("WorkerCancelled should unwrap to WorkerError")
	}
}

func TestValidationCoverageEdges(t *testing.T) {
	// Numeric bound conversion and formatting helpers accept all Go numeric
	// types (and fall back to fmt.Sprint for anything else).
	numbers := []struct {
		value any
		asF   float64
		text  string
	}{
		{int(1), 1, "1"},
		{int8(-2), -2, "-2"},
		{int16(3), 3, "3"},
		{int32(-4), -4, "-4"},
		{int64(5), 5, "5"},
		{uint(6), 6, "6"},
		{uint8(7), 7, "7"},
		{uint16(8), 8, "8"},
		{uint32(9), 9, "9"},
		{uint64(10), 10, "10"},
		{float32(1.5), 1.5, "1.5"},
		{float64(2), 2, "2.0"},
	}
	for _, test := range numbers {
		got, ok := txvalidation.ValidationNumberAsFloat(test.value)
		if !ok || got != test.asF {
			t.Fatalf("validationNumberAsFloat(%#v) = (%v, %v), want (%v, true)", test.value, got, ok, test.asF)
		}
		if text := txvalidation.ValidationFormatNumber(test.value); text != test.text {
			t.Fatalf("validationFormatNumber(%#v) = %q, want %q", test.value, text, test.text)
		}
	}
	if _, ok := txvalidation.ValidationNumberAsFloat("nope"); ok {
		t.Fatalf("validationNumberAsFloat(string) should fail")
	}
	if text := txvalidation.ValidationFormatNumber(struct{}{}); text != "{}" {
		t.Fatalf("validationFormatNumber(fallback) = %q", text)
	}
	if text := txvalidation.ValidationFormatFloat(math.NaN()); text != "nan" {
		t.Fatalf("validationFormatFloat(NaN) = %q", text)
	}
	if text := txvalidation.ValidationFormatFloat(math.Inf(1)); text != "inf" {
		t.Fatalf("validationFormatFloat(+Inf) = %q", text)
	}
	if text := txvalidation.ValidationFormatFloat(math.Inf(-1)); text != "-inf" {
		t.Fatalf("validationFormatFloat(-Inf) = %q", text)
	}

	// Number and Integer range descriptions for all bound combinations and
	// unknown failure kinds.
	upperOnly := &txvalidation.Number{Maximum: 10}
	if got := upperOnly.DescribeFailure(txvalidation.Failure{Kind: txvalidation.FailureKindNumberNotInRange}); got == nil || *got != "Must be less than or equal to 10." {
		t.Fatalf("upper-only range description = %v", got)
	}
	lowerOnly := &txvalidation.Number{Minimum: 1.5}
	if got := lowerOnly.DescribeFailure(txvalidation.Failure{Kind: txvalidation.FailureKindNumberNotInRange}); got == nil || *got != "Must be greater than or equal to 1.5." {
		t.Fatalf("lower-only range description = %v", got)
	}
	if got := upperOnly.DescribeFailure(txvalidation.Failure{}); got != nil {
		t.Fatalf("Number.DescribeFailure(unknown) = %v, want nil", got)
	}
	if got := (&txvalidation.Integer{Minimum: 0, Maximum: 5}).DescribeFailure(txvalidation.Failure{Kind: txvalidation.FailureKindNumberNotInRange}); got == nil || *got != "Must be between 0 and 5." {
		t.Fatalf("Integer range description = %v", got)
	}
	if got := (&txvalidation.Integer{}).DescribeFailure(txvalidation.Failure{}); got != nil {
		t.Fatalf("Integer.DescribeFailure(unknown) = %v, want nil", got)
	}

	// Python float() accepts non-ASCII Unicode decimal digits.
	for _, test := range []struct {
		value string
		want  float64
		ok    bool
	}{
		{"١٢٣", 123, true}, // Arabic-Indic digits
		{"１２３", 123, true}, // fullwidth digits
		{"𝟏𝟐𝟑", 123, true}, // mathematical bold digits (R32 table)
		{"1٢3", 123, true}, // mixed ASCII and Unicode digits
		{"1a3", 0, false},  // non-digit rejected
		{"１２a", 0, false},  // non-digit after Unicode digit rejected
	} {
		got, ok := txvalidation.ValidationPythonFloat(test.value)
		if ok != test.ok || (ok && got != test.want) {
			t.Fatalf("validationPythonFloat(%q) = (%v, %v), want (%v, %v)", test.value, got, ok, test.want, test.ok)
		}
	}
	if digit, ok := txvalidation.ValidationDigitValue('5'); !ok || digit != 5 {
		t.Fatalf("validationDigitValue('5') = (%d, %v)", digit, ok)
	}
	if digit, ok := txvalidation.ValidationDigitValue('a'); ok || digit != 0 {
		t.Fatalf("validationDigitValue('a') = (%d, %v)", digit, ok)
	}

	// A plain ValidatorBase (not a full Validator) still produces a failure.
	base := &txvalidation.ValidatorBase{}
	result := base.Failure(nil, nil)
	if result.IsValid() || len(result.Failures) != 1 || result.Failures[0].Validator != nil {
		t.Fatalf("ValidatorBase.Failure() = %+v", result)
	}

	// URL bracketed host validation covers IPv6, IPvFuture, IPv4 and malformed
	// hosts.
	for _, test := range []struct {
		netloc string
		ok     bool
	}{
		{"user@[::1]:8080", true},
		{"[::1]", true},
		{"[v1.x]", true},
		{"foo[::1]", false},
		{"[::1]x", false},
		{"[vzz]", false},
		{"[127.0.0.1]", false},
		{"[notip]", false},
	} {
		err := txvalidation.ValidationCheckBracketedNetloc(test.netloc)
		if (err == nil) != test.ok {
			t.Fatalf("validationCheckBracketedNetloc(%q) = %v, ok=%v", test.netloc, err, test.ok)
		}
	}
	if err := txvalidation.ValidationCheckBracketedHost("V1.abc"); err != nil {
		t.Fatalf("validationCheckBracketedHost(V1.abc) = %v", err)
	}
	if err := txvalidation.ValidationCheckBracketedHost("v.abc"); err == nil {
		t.Fatalf("validationCheckBracketedHost(v.abc) should fail")
	}
}

func TestWorkerCoverageEdges(t *testing.T) {
	// Nil receivers are safe and return zero values.
	var nilWorker *Worker
	if nilWorker.Node() != nil || nilWorker.Name() != "" || nilWorker.Group() != "" ||
		nilWorker.Description() != "" || nilWorker.ExitOnError() || nilWorker.IsThreadWorker() ||
		nilWorker.State() != WorkerStatePending || nilWorker.IsCancelled() || nilWorker.IsRunning() ||
		nilWorker.IsFinished() || nilWorker.Error() != nil || nilWorker.CreatedTime() != 0 ||
		nilWorker.CompletedSteps() != 0 || nilWorker.TotalSteps() != nil || nilWorker.Progress() != 0 ||
		nilWorker.String() != "Worker()" {
		t.Fatalf("nil worker accessors returned unexpected values")
	}
	select {
	case <-nilWorker.CancelledEvent():
	default:
		t.Fatalf("nil worker CancelledEvent should be closed")
	}
	nilWorker.Update(nil)
	nilWorker.Advance()
	nilWorker.Cancel()
	if nilWorker.Context() != context.Background() {
		t.Fatalf("nil worker Context should be Background")
	}
	if _, err := nilWorker.Run(); err == nil {
		t.Fatalf("nil worker Run should fail")
	}
	if _, err := nilWorker.Wait(); err == nil {
		t.Fatalf("nil worker Wait should fail")
	}
	if _, err := nilWorker.WaitContext(context.Background()); err == nil {
		t.Fatalf("nil worker WaitContext should fail")
	}

	// Error helpers handle nil receivers.
	var noActive *NoActiveWorker
	if noActive.Error() != "There is no active worker in this task or thread." {
		t.Fatalf("nil NoActiveWorker.Error() = %q", noActive.Error())
	}
	if NewNoActiveWorker().Error() != "There is no active worker in this task or thread." {
		t.Fatalf("empty NoActiveWorker.Error() = %q", NewNoActiveWorker().Error())
	}
	var workerErr *WorkerError
	if workerErr.Error() != "" {
		t.Fatalf("nil WorkerError.Error() = %q", workerErr.Error())
	}
	var workerFailed *WorkerFailed
	if workerFailed.Error() != "Worker raised exception" || workerFailed.Unwrap() != nil {
		t.Fatalf("nil WorkerFailed helpers returned unexpected values")
	}
	var deadlock *DeadlockError
	if deadlock.Unwrap() != nil {
		t.Fatalf("nil DeadlockError.Unwrap() should be nil")
	}
	var cancelled *WorkerCancelled
	if cancelled.Unwrap() != nil {
		t.Fatalf("nil WorkerCancelled.Unwrap() should be nil")
	}

	// Awaitable adapters handle nil functions/awaitables.
	if result, err := (AwaitableResult{}).Await(); result != nil || err != nil {
		t.Fatalf("zero AwaitableResult.Await() = (%v, %v)", result, err)
	}
	if result, err := (AwaitableResult{Fn: func() (any, error) { return 5, nil }}).Await(); result != 5 || err != nil {
		t.Fatalf("AwaitableResult.Await() = (%v, %v)", result, err)
	}
	if result, err := (AwaitableError{}).Await(); result != nil || err != nil {
		t.Fatalf("zero AwaitableError.Await() = (%v, %v)", result, err)
	}
	if _, err := (AwaitableError{Awaitable: domTestAwaitableFunc(func() error { return errors.New("await boom") })}).Await(); err == nil || err.Error() != "await boom" {
		t.Fatalf("AwaitableError.Await() = %v", err)
	}

	// Function name and repr helpers for non-callables and nil.
	if workerFuncName(nil) != "" || workerFuncName(42) != "" {
		t.Fatalf("workerFuncName non-function should be empty")
	}
	if workerRepr(nil) != "None" || workerRepr("hi") != "'hi'" || workerRepr(42) != "42" {
		t.Fatalf("workerRepr values = %q, %q, %q", workerRepr(nil), workerRepr("hi"), workerRepr(42))
	}

	// workerPostMessage ignores nil nodes, nil messages and unsupported nodes.
	stateMessage := NewWorkerStateChanged(nil, WorkerStatePending)
	if workerPostMessage(nil, stateMessage) {
		t.Fatalf("workerPostMessage(nil node) should be false")
	}
	if workerPostMessage(newDOMTestNode(), nil) {
		t.Fatalf("workerPostMessage(nil message) should be false")
	}
	if workerPostMessage(struct{}{}, stateMessage) {
		t.Fatalf("workerPostMessage(unsupported node) should be false")
	}
	pumpNode := newDOMTestNode()
	if !workerPostMessage(&pumpNode.MessagePump, stateMessage) {
		t.Fatalf("workerPostMessage(*MessagePump) should be true")
	}

	// Run executes work without starting a goroutine; WaitContext respects a
	// cancelled context.
	pending := NewWorker(nil, func() int { return 3 })
	if result, err := pending.Run(); err != nil || result != 3 {
		t.Fatalf("Worker.Run() = (%v, %v)", result, err)
	}
	release := make(chan struct{})
	blocking := NewWorker(nil, func() int {
		<-release
		return 9
	})
	if _, err := blocking.WaitContext(context.Background()); err == nil {
		t.Fatalf("WaitContext before Start should fail")
	}
	blocking.Start(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := blocking.WaitContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("WaitContext(cancelled) = %v, want context.Canceled", err)
	}
	close(release)
	if result, err := blocking.Wait(); err != nil || result != 9 {
		t.Fatalf("blocking worker Wait() = (%v, %v)", result, err)
	}
}

type domTestDirtyWidget struct {
	DOMNode
	dirty bool
}

func (w *domTestDirtyWidget) SetDirty() { w.dirty = true }

type domTestSetLayoutWidget struct {
	DOMNode
	layoutRequired bool
}

func (w *domTestSetLayoutWidget) SetLayoutRequired(value bool) { w.layoutRequired = value }

type domTestModalNode struct {
	DomTestNode
}

func (n *domTestModalNode) IsModal() bool { return true }

type domTestPendingParent struct {
	DOMNode
	pending []any
}

func (p *domTestPendingParent) PendingChildren() []any { return p.pending }

func TestDOMNodeHelperCoverageEdges(t *testing.T) {
	// Nil error receivers are safe.
	var badIdentifier *BadIdentifier
	var domErr *txtexterrors.DOMError
	var noScreen *txtexterrors.NoScreen
	var valueErr *txtexterrors.DOMValueError
	var attrErr *txtexterrors.DOMAttributeError
	var typeErr *txtexterrors.DOMTypeError
	var keyErr *txtexterrors.DOMKeyError
	if badIdentifier.Error() != "" || domErr.Error() != "" || valueErr.Error() != "" ||
		attrErr.Error() != "" || typeErr.Error() != "" || keyErr.Error() != "" || noScreen.Unwrap() != nil {
		t.Fatalf("nil DOM error helpers returned unexpected values")
	}
	if got := (&txtexterrors.NoScreen{}).Error(); got != "" {
		t.Fatalf("empty NoScreen.Error() = %q", got)
	}

	// Registry and type helpers.
	RegisterDOMNodeClass(nil, DOMNodeClassConfig{})
	RegisterDOMNodeClass(reflect.TypeOf((*domTestDirtyWidget)(nil)), DOMNodeClassConfig{Help: txvalidation.StringPtr("dirty help")})
	if config, ok := LookupDOMNodeClass(reflect.TypeOf(domTestDirtyWidget{})); !ok || config.Help == nil || *config.Help != "dirty help" {
		t.Fatalf("LookupDOMNodeClass(value) = (%+v, %v)", config, ok)
	}
	if _, ok := LookupDOMNodeClass(nil); ok {
		t.Fatalf("LookupDOMNodeClass(nil) should be false")
	}
	if domClassName(nil) != "DOMNode" || domTypeName(nil) != "" {
		t.Fatalf("nil type names = %q, %q", domClassName(nil), domTypeName(nil))
	}
	if domTypeContainsDOMNode(nil) || domTypeContainsDOMNode(reflect.TypeOf(0)) ||
		!domTypeContainsDOMNode(reflect.TypeOf(DOMNode{})) ||
		!domTypeContainsDOMNode(reflect.TypeOf(&DomTestNode{})) {
		t.Fatalf("domTypeContainsDOMNode results unexpected")
	}

	// Reflection and conversion helpers.
	if domNodeOf(nil) != nil || domNodeOf((*DOMNode)(nil)) != nil {
		t.Fatalf("domNodeOf nil cases should be nil")
	}
	var nilNode *DOMNode
	if nilNode.outerSelf() != nil || domOuterOf(nil) != nil {
		t.Fatalf("nil outerSelf/domOuterOf should be nil")
	}
	node := newDOMTestNode()
	if domNodeFromReflect(reflect.Value{}) != nil ||
		domNodeFromReflect(reflect.ValueOf((*DOMNode)(nil))) != nil ||
		domNodeFromReflect(reflect.ValueOf(42)) != nil {
		t.Fatalf("domNodeFromReflect nil/non-node cases should be nil")
	}
	if domNodeFromReflect(reflect.ValueOf(node)) != &node.DOMNode {
		t.Fatalf("domNodeFromReflect(pointer) did not return node")
	}
	if domNodeFromReflect(reflect.ValueOf(node).Elem()) != &node.DOMNode {
		t.Fatalf("domNodeFromReflect(addressable value) did not return node")
	}
	if domSelectorRepr("ignored", ".foo") != "'.foo'" ||
		domSelectorRepr(reflect.TypeOf(0), "int") != "<class 'int'>" ||
		domSelectorRepr(nil, "None") != "None" ||
		domSelectorRepr(struct{}{}, "struct {}") != "<class 'struct {}'>" {
		t.Fatalf("domSelectorRepr results unexpected")
	}

	// domStringsFromAny accepts strings, slices and maps.
	for _, test := range []struct {
		value any
		want  []string
		ok    bool
	}{
		{nil, []string{}, true},
		{"  a  b ", []string{"a", "b"}, true},
		{(*string)(nil), []string{}, true},
		{[]string{"a", "b"}, []string{"a", "b"}, true},
		{[]any{"a", "b"}, []string{"a", "b"}, true},
		{[]any{"a", 1}, nil, false},
		{map[string]int{"k": 1}, []string{"k"}, true},
		{map[int]string{1: "a"}, nil, false},
		{42, nil, false},
	} {
		got, ok := domStringsFromAny(test.value)
		if ok != test.ok || (ok && !reflect.DeepEqual(got, test.want)) {
			t.Fatalf("domStringsFromAny(%#v) = (%v, %v), want (%v, %v)", test.value, got, ok, test.want, test.ok)
		}
	}

	// domCompareValues and domValueAsFloat.
	if domCompareValues(nil, nil) != 0 ||
		domCompareValues("b", "a") != 1 ||
		domCompareValues(2, 10) != -1 ||
		domCompareValues(uint(2), uint(10)) != -1 ||
		domCompareValues(1.5, 1.5) != 0 ||
		domCompareValues(true, false) != 1 ||
		domCompareValues(false, true) != -1 ||
		domCompareValues(false, false) != 0 ||
		domCompareValues("10", 2) != strings.Compare("10", "2") {
		t.Fatalf("domCompareValues results unexpected")
	}
	if _, ok := domValueAsFloat(reflect.ValueOf((*int)(nil))); ok {
		t.Fatalf("domValueAsFloat(nil pointer) should fail")
	}
	if got, ok := domValueAsFloat(reflect.ValueOf(int8(-2))); !ok || got != -2 {
		t.Fatalf("domValueAsFloat(int8) = (%v, %v)", got, ok)
	}
	if got, ok := domValueAsFloat(reflect.ValueOf(uint16(3))); !ok || got != 3 {
		t.Fatalf("domValueAsFloat(uint16) = (%v, %v)", got, ok)
	}
	if got, ok := domValueAsFloat(reflect.ValueOf(float32(1.5))); !ok || got != 1.5 {
		t.Fatalf("domValueAsFloat(float32) = (%v, %v)", got, ok)
	}
	if _, ok := domValueAsFloat(reflect.ValueOf("x")); ok {
		t.Fatalf("domValueAsFloat(string) should fail")
	}

	// domStyleValueIsString handles strings, Stringers and other values.
	if !domStyleValueIsString("hidden", "hidden") || domStyleValueIsString("hidden", "visible") ||
		!domStyleValueIsString(time.Second, "1s") || domStyleValueIsString(time.Second, "2s") ||
		domStyleValueIsString(nil, "x") || domStyleValueIsString(1, "1") {
		t.Fatalf("domStyleValueIsString results unexpected")
	}

	// domMarkDirty calls SetDirty, SetLayoutRequired or sets LayoutRequired.
	dirty := &domTestDirtyWidget{}
	dirty.Init(dirty, nil)
	domMarkDirty(dirty)
	if !dirty.dirty {
		t.Fatalf("domMarkDirty did not call SetDirty")
	}
	setLayoutWidget := &domTestSetLayoutWidget{}
	setLayoutWidget.Init(setLayoutWidget, nil)
	domMarkDirty(setLayoutWidget)
	if !setLayoutWidget.layoutRequired {
		t.Fatalf("domMarkDirty did not call SetLayoutRequired")
	}
	domMarkDirty(nil)
	domMarkDirty(node)

	// Error conversion helper.
	var declarationErr *txcsserrors.DeclarationError
	if errorsAsDeclarationError(errors.New("plain"), &declarationErr) {
		t.Fatalf("errorsAsDeclarationError should reject non-DeclarationError")
	}
	if !errorsAsDeclarationError(&txcsserrors.DeclarationError{}, &declarationErr) || declarationErr == nil {
		t.Fatalf("errorsAsDeclarationError should accept *DeclarationError")
	}

	// Tree and screen helpers on orphan / standalone nodes.
	if got := node.Ancestors(); len(got) != 0 {
		t.Fatalf("orphan Ancestors() = %v, want empty", got)
	}
	if domIsScreenNode(nil) || domIsScreenNode(node) || !domIsScreenNode(newDOMTestScreen()) {
		t.Fatalf("domIsScreenNode results unexpected")
	}
	modal := &domTestModalNode{}
	modal.Init(modal, nil)
	if !modal.DOMNode.IsModal() {
		t.Fatalf("modal override IsModal() should be true")
	}
	if node.IsModal() {
		t.Fatalf("plain node IsModal() should be false")
	}

	// AddChildren skips nil entries and recurses into PendingChildren.
	root := newDOMTestNode()
	pendingChild := newDOMTestNode(WithDOMID("pending"))
	parent := &domTestPendingParent{pending: []any{pendingChild}}
	parent.Init(parent, nil)
	if err := root.AddChildren(nil, parent); err != nil {
		t.Fatalf("AddChildren: %v", err)
	}
	if got := domTestIDs(root.Children()); !reflect.DeepEqual(got, []string{"", "pending"}) {
		t.Fatalf("AddChildren children = %v", got)
	}

	// NotifyStyleUpdate is a no-op hook; CheckAction defaults to enabled.
	node.NotifyStyleUpdate()
	if enabled := node.CheckAction("anything"); enabled == nil || !*enabled {
		t.Fatalf("plain CheckAction = %v, want true", enabled)
	}

	// Standalone nodes have no app animator and no screen selection style.
	if node.BindStyleAnimator(&txcss.RenderStyles{}) != nil {
		t.Fatalf("standalone BindStyleAnimator should be nil")
	}
	if node.StylesheetAnimator() != nil {
		t.Fatalf("standalone StylesheetAnimator should be nil")
	}

	// Reactive conversion and raw setter helpers.
	if value, ok := txreactive.ReactiveCastValue[*int](nil); !ok || value != nil {
		t.Fatalf("reactiveCastValue[*int](nil) = (%v, %v)", value, ok)
	}
	if _, ok := txreactive.ReactiveCastValue[int](nil); ok {
		t.Fatalf("reactiveCastValue[int](nil) should fail")
	}
	if value, ok := txreactive.ReactiveCastValue[int](1); !ok || value != 1 {
		t.Fatalf("reactiveCastValue[int](1) = (%v, %v)", value, ok)
	}
	if _, ok := txreactive.ReactiveCastValue[int](struct{}{}); ok {
		t.Fatalf("reactiveCastValue[int](struct) should fail")
	}
	if _, ok := txreactive.ReactiveCastValue[int64](1); ok {
		t.Fatalf("reactiveCastValue[int64](int) should fail (no implicit conversion)")
	}
	if err := domSetReactiveRaw(&struct{}{}, 1); err == nil {
		t.Fatalf("domSetReactiveRaw(non-reactive) should fail")
	}
	if err := domSetReactiveRaw(txreactive.NewReactive(0), "bad"); err == nil {
		t.Fatalf("domSetReactiveRaw(type mismatch) should fail")
	}
	if err := domSetReactiveRaw(txreactive.NewReactive(0), 5); err == nil {
		t.Fatalf("domSetReactiveRaw(unbound) should fail")
	}
	if err := setReactiveAlwaysByName(&node.DOMNode, "missing", 1); err == nil {
		t.Fatalf("setReactiveAlwaysByName(missing) should fail")
	}
	if host, ok := domReactiveHost(nil); ok || host != nil {
		t.Fatalf("domReactiveHost(nil) = (%v, %v)", host, ok)
	}
	if _, ok := domReactiveHost(node); !ok {
		t.Fatalf("domReactiveHost(node) should succeed")
	}
	if _, ok := domReactiveHost(struct{}{}); ok {
		t.Fatalf("domReactiveHost(struct) should fail")
	}
	if err := domWatchForDataBind(node, nil, "x", func(any) {}); err == nil {
		t.Fatalf("domWatchForDataBind(nil obj) should fail")
	}
}

// ---------------------------------------------------------------------------
// Generic typed queries and CSS type chain decoding
// ---------------------------------------------------------------------------

type domTestTimerDigits struct {
	DigitsWidget
}

func (d *domTestTimerDigits) DOMCSSTypeName() string { return "DomTestTimer" }

func newDOMTestTimerDigits(options ...WidgetOption) *domTestTimerDigits {
	digits := &domTestTimerDigits{}
	digits.Init(digits, options...)
	return digits
}

func TestDOMNodeEmbeddedCSSTypeNames(t *testing.T) {
	digits := newDOMTestTimerDigits(WithID("timer"))
	if got := digits.CSSTypeName(); got != "DomTestTimer" {
		t.Fatalf("CSSTypeName() = %q, want DomTestTimer", got)
	}
	names := digits.CSSTypeNames()
	for _, want := range []string{"DomTestTimer", "Digits", "Widget", "DOMNode"} {
		if _, ok := names[want]; !ok {
			t.Errorf("CSSTypeNames() = %v, missing %q", names, want)
		}
	}
	for _, want := range []string{"DomTestTimer", "Digits", "Widget", "DOMNode"} {
		if !digits.HasCSSTypeName(want) {
			t.Errorf("HasCSSTypeName(%q) = false", want)
		}
	}
	if digits.HasCSSTypeName("NotAType") {
		t.Error("HasCSSTypeName(NotAType) = true")
	}
	// The embedded CSS type name participates in selector matching.
	root := newDOMTestNode(WithDOMID("root"))
	if err := root.AddChild(digits); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	for _, selector := range []string{"Digits", "DomTestTimer", "Widget"} {
		matches, err := root.Query(selector)
		if err != nil {
			t.Fatalf("Query(%q): %v", selector, err)
		}
		nodes := matches.Nodes()
		if len(nodes) != 1 || !widgetSame(nodes[0], digits) {
			t.Errorf("Query(%q) = %v, want timer digits", selector, nodes)
		}
	}
}

func TestDOMNodeGenericQueries(t *testing.T) {
	root := newDOMTestNode(WithDOMID("root"))
	first := newDOMTestNode(WithDOMID("first"), WithDOMClasses("item"))
	second := newDOMTestNode(WithDOMID("second"), WithDOMClasses("item"))
	pseudo := newDOMTestPseudoNode(WithDOMID("pseudo"), WithDOMClasses("other"))
	domTestMustAdd(t, root, first, pseudo, second)

	// QueryOneAs with an explicit selector.
	got, err := root.QueryOneAs[*DomTestNode]("#first")
	if err != nil || got != first {
		t.Fatalf("QueryOneAs(#first) = (%v, %v), want first", got, err)
	}
	// A nil selector derives the CSS type selector from T.
	pseudoGot, err := root.QueryOneAs[*DomTestPseudoNode](nil)
	if err != nil || pseudoGot != pseudo {
		t.Fatalf("QueryOneAs(nil) = (%v, %v), want pseudo", pseudoGot, err)
	}
	nodeGot, err := root.QueryOneAs[*DomTestNode](nil)
	if err != nil || nodeGot != first {
		t.Fatalf("QueryOneAs(DomTestNode, nil) = (%v, %v), want first", nodeGot, err)
	}
	// Type mismatch returns *WrongType.
	if _, err = root.QueryOneAs[*DomTestPseudoNode]("#first"); err == nil {
		t.Fatal("QueryOneAs wrong type expected error")
	} else {
		var wrong *WrongType
		if !errors.As(err, &wrong) {
			t.Fatalf("QueryOneAs wrong type error = %T %v, want *WrongType", err, err)
		}
	}
	// Missing node returns *NoMatches.
	if _, err = root.QueryOneAs[*DomTestNode]("#missing"); err == nil {
		t.Fatal("QueryOneAs missing expected error")
	} else {
		var missing *NoMatches
		if !errors.As(err, &missing) {
			t.Fatalf("QueryOneAs missing error = %T %v, want *NoMatches", err, err)
		}
	}
	// Invalid selector propagates its parse error.
	if _, err = root.QueryOneAs[*DomTestNode]("!!!"); err == nil {
		t.Fatal("QueryOneAs invalid selector expected error")
	}

	// QueryAs returns only values assignable to T.
	nodes, err := root.QueryAs[*DomTestNode](".item")
	if err != nil || len(nodes) != 2 || nodes[0] != first || nodes[1] != second {
		t.Fatalf("QueryAs(.item) = (%v, %v), want [first second]", nodes, err)
	}
	empty, err := root.QueryAs[*DomTestPseudoNode](".item")
	if err != nil || len(empty) != 0 {
		t.Fatalf("QueryAs wrong type = (%v, %v), want empty", empty, err)
	}
	pseudos, err := root.QueryAs[*DomTestPseudoNode](".other")
	if err != nil || len(pseudos) != 1 || pseudos[0] != pseudo {
		t.Fatalf("QueryAs(.other) = (%v, %v), want [pseudo]", pseudos, err)
	}

	// GetChildByType only inspects immediate children.
	child, err := root.GetChildByType[*DomTestNode]()
	if err != nil || child != first {
		t.Fatalf("GetChildByType(DomTestNode) = (%v, %v), want first", child, err)
	}
	childPseudo, err := root.GetChildByType[*DomTestPseudoNode]()
	if err != nil || childPseudo != pseudo {
		t.Fatalf("GetChildByType(DomTestPseudoNode) = (%v, %v), want pseudo", childPseudo, err)
	}
	if _, err := root.GetChildByType[*DomTestA](); err == nil {
		t.Fatal("GetChildByType missing expected error")
	} else {
		var missing *NoMatches
		if !errors.As(err, &missing) {
			t.Fatalf("GetChildByType missing error = %T %v, want *NoMatches", err, err)
		}
		if !strings.Contains(err.Error(), "No immediate child of type DomTestA") {
			t.Errorf("GetChildByType error = %q", err.Error())
		}
	}

	nestedRoot := newDOMTestNode(WithDOMID("nested-root"))
	outerPseudo := newDOMTestPseudoNode(WithDOMID("outer-pseudo"))
	domTestMustAdd(t, nestedRoot, outerPseudo)
	grandchild := newDOMTestNode(WithDOMID("grandchild"))
	if err := outerPseudo.AddChild(grandchild); err != nil {
		t.Fatalf("AddChild grandchild: %v", err)
	}
	if _, err := nestedRoot.GetChildByType[*DomTestNode](); err == nil {
		t.Error("GetChildByType should not return descendants")
	}
}

package textual

import (
	"context"
	"errors"
	"iter"
	"reflect"
	"testing"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
)

// These tests cover the reflection-heavy fallback paths in css_query.go.

type ccwQTypedChildren struct{}

func (n *ccwQTypedChildren) DirectChildren() []string { return []string{"x"} }

type ccwQDirectChildrenNode struct {
	kids []any
}

func (n *ccwQDirectChildrenNode) DirectChildren() []any { return n.kids }

type ccwQErrInt int

func (e ccwQErrInt) Error() string { return "int-error" }

var _ error = ccwQErrInt(0)

type ccwQHiddenErr struct{ err ccwQErrInt }

type ccwQClassesBool struct{ Classes map[string]bool }

func (n *ccwQClassesBool) GetClassesMap() map[string]bool { return n.Classes }

type ccwQClassesInt struct{ Classes map[string]int }

type ccwQClassesStruct struct{ Classes map[string]struct{} }

type ccwQClassesAny struct{ Classes map[string]any }

type ccwQClassesBadKey struct{ Classes map[int]string }

type ccwQClassesSlice struct{ Classes []string }

type ccwQClassesBadSlice struct{ Classes []int }

type ccwQClassesNone struct{ Other int }

type ccwQAddRemove struct{ calls []string }

func (n *ccwQAddRemove) AddClass(names ...string) {
	n.calls = append(n.calls, "add:"+joinStringsSpace(names))
}

func (n *ccwQAddRemove) RemoveClass(names ...string) {
	n.calls = append(n.calls, "remove:"+joinStringsSpace(names))
}

func joinStringsSpace(values []string) string {
	result := ""
	for index, value := range values {
		if index > 0 {
			result += " "
		}
		result += value
	}
	return result
}

type ccwQSetClassVariadicInt struct{}

func (n *ccwQSetClassVariadicInt) SetClass(add bool, names ...int) {}

type ccwQSetClassesVariadic struct{ names []string }

func (n *ccwQSetClassesVariadic) SetClasses(names ...string) {
	n.names = append([]string(nil), names...)
}

type ccwQSetClassesVariadicInt struct{}

func (n *ccwQSetClassesVariadicInt) SetClasses(names ...int) {}

type ccwQSetClassesZero struct{}

func (n *ccwQSetClassesZero) SetClasses() {}

type ccwQSetClassesTwoArgs struct{}

func (n *ccwQSetClassesTwoArgs) SetClasses(a, b string) {}

type ccwQGetInline struct{ styles *txcss.Styles }

func (n *ccwQGetInline) GetInlineStyles() *txcss.Styles { return n.styles }

type ccwQInlineOnly struct{ styles *txcss.Styles }

func (n *ccwQInlineOnly) Inline() *txcss.Styles { return n.styles }

type ccwQRenderStylesNode struct{ render *txcss.RenderStyles }

func (n *ccwQRenderStylesNode) Styles() *txcss.RenderStyles { return n.render }

type ccwQInlinePtrField struct{ InlineStyles *txcss.Styles }

type ccwQInlineValField struct{ InlineStyle txcss.Styles }

type ccwQInlineBadField struct{ InlineStyles int }

type ccwQAllowMethod struct{ value any }

func (n *ccwQAllowMethod) AllowFocus() any { return n.value }

type ccwQBadAllowFocus struct{}

func (n *ccwQBadAllowFocus) AllowFocus(x int) bool { return true }

type ccwQFocusBool struct {
	called  bool
	visible bool
}

func (n *ccwQFocusBool) Focus(visible bool) {
	n.called = true
	n.visible = visible
}

type ccwQFocusBad struct{}

func (n *ccwQFocusBad) Focus(x int) {}

type ccwQScreenString struct{}

func (n *ccwQScreenString) Screen() string { return "screen-string" }

type ccwQResetBadInt struct{}

func (n *ccwQResetBadInt) ResetFocus(focused int, avoiding []any) bool { return true }

type ccwQResetInterfaceBadSlice struct{}

func (n *ccwQResetInterfaceBadSlice) ResetFocus(focused interface{ Foo() }, avoiding []int) bool {
	return true
}

type ccwQResetOneAny struct{ called bool }

func (n *ccwQResetOneAny) ResetFocus(focused any) { n.called = true }

type ccwQResetOneBad struct{}

func (n *ccwQResetOneBad) ResetFocus(focused int) {}

type ccwQResetTwoAny struct {
	focused  any
	avoiding []any
	called   bool
}

func (n *ccwQResetTwoAny) ResetFocus(focused any, avoiding []any) {
	n.focused = focused
	n.avoiding = avoiding
	n.called = true
}

type ccwQBlurNode struct {
	screen  any
	blurred bool
}

func (n *ccwQBlurNode) Screen() any { return n.screen }
func (n *ccwQBlurNode) Blur()       { n.blurred = true }

type ccwQFocusedScreen struct{ focused any }

func (n *ccwQFocusedScreen) FocusedNode() any { return n.focused }

type ccwQAppField struct{ App any }

type ccwQPruneBadFirst struct{}

func (n *ccwQPruneBadFirst) Prune(a int, b any) error { return nil }

type ccwQPruneIntParent struct {
	called bool
	parent int
}

func (n *ccwQPruneIntParent) Prune(nodes []any, parent int) error {
	n.called = true
	n.parent = parent
	return nil
}

type ccwQPruneNoResult struct{ called bool }

func (n *ccwQPruneNoResult) Prune(nodes []any) { n.called = true }

type ccwQPruneInterfaceParent struct {
	called bool
	parent interface{ Foo() }
}

func (n *ccwQPruneInterfaceParent) Prune(nodes []any, parent interface{ Foo() }) error {
	n.called = true
	n.parent = parent
	return nil
}

type ccwQPruneVariadicInt struct{}

func (n *ccwQPruneVariadicInt) Prune(nodes ...int) error { return nil }

type ccwQPruneNodesParent struct {
	called bool
	err    error
}

func (n *ccwQPruneNodesParent) PruneNodes(nodes []any, parent any) error {
	n.called = true
	return n.err
}

type ccwQPruneParent struct {
	called bool
	err    error
}

func (n *ccwQPruneParent) Prune(nodes []any, parent any) error {
	n.called = true
	return n.err
}

type ccwQPruneErrorNode struct {
	called bool
	err    error
}

func (n *ccwQPruneErrorNode) QueryPrune(nodes []any) error {
	n.called = true
	return n.err
}

var _ = (*ccwQClassesBool)(nil).GetClassesMap

func TestCoverageQueryBasics(t *testing.T) {
	node := &ccwQDirectChildrenNode{kids: []any{"a", "b"}}
	query, err := NewDOMQuery(node)
	if err != nil {
		t.Fatalf("NewDOMQuery: %v", err)
	}
	if query.Node() != any(node) || !query.Deep() {
		t.Errorf("Node/Deep = (%v, %v)", query.Node(), query.Deep())
	}
	shallow, err := NewDOMQuery(node, WithQueryDeep(false))
	if err != nil || shallow.Deep() {
		t.Errorf("shallow query = (%v, %v)", shallow, err)
	}
	if got := query.QueryExpression(); got != "" {
		t.Errorf("empty QueryExpression = %q", got)
	}
	if got := query.ExcludeExpression(); got != "" {
		t.Errorf("empty ExcludeExpression = %q", got)
	}
	var nilQuery *DOMQuery
	if got := nilQuery.QueryExpression(); got != "" {
		t.Errorf("nil QueryExpression = %q", got)
	}
	if got := nilQuery.ExcludeExpression(); got != "" {
		t.Errorf("nil ExcludeExpression = %q", got)
	}
	if got := nilQuery.Node(); got != nil {
		t.Errorf("nil Node = %v", got)
	}
	if nilQuery.Deep() {
		t.Errorf("nil Deep = true")
	}
	// NewDOMQuery non-token errors propagate from selector parsing.
	if _, err := NewDOMQuery(node, WithQueryFilter("A, :hover")); err == nil {
		t.Errorf("filter :hover should error")
	}
	if _, err := NewDOMQuery(node, WithQueryExclude("A, :hover")); err == nil {
		t.Errorf("exclude :hover should error")
	}

	// DOMQuery iteration helpers on nil and precomputed queries.
	for range nilQuery.All() {
		t.Errorf("nil All yielded")
	}
	for range nilQuery.Reverse() {
		t.Errorf("nil Reverse yielded")
	}
	for range nilQuery.Results() {
		t.Errorf("nil Results yielded")
	}
	pre := &DOMQuery{node: node, nodes: []any{"a", "b"}, nodesComputed: true}
	count := 0
	for value := range pre.All() {
		count++
		if value == "a" {
			break
		}
	}
	if count != 1 {
		t.Errorf("All early stop count = %d", count)
	}
	count = 0
	for value := range pre.Reverse() {
		count++
		if value == "b" {
			break
		}
	}
	if count != 1 {
		t.Errorf("Reverse early stop count = %d", count)
	}
	var filtered []any
	for value := range pre.Results(QueryTypeOf[string]()) {
		filtered = append(filtered, value)
	}
	if len(filtered) != 2 {
		t.Errorf("Results filter = %v", filtered)
	}
	count = 0
	for range pre.Results() {
		count++
		break
	}
	if count != 1 {
		t.Errorf("Results early stop count = %d", count)
	}
	if got := pre.At(-1); got != "b" {
		t.Errorf("At(-1) = %v", got)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("nil query At should panic")
			}
		}()
		_ = nilQuery.At(0)
	}()
}

func TestCoverageQueryReflectionHelpers(t *testing.T) {
	if _, ok := queryMethodValue(nil, "Foo"); ok {
		t.Errorf("nil method lookup should fail")
	}
	var nilPtr *ccwQDirectChildrenNode
	if _, ok := queryMethodValue(nilPtr, "DirectChildren"); ok {
		t.Errorf("nil pointer method lookup should fail")
	}

	// Interface-typed reflect values for slice and iter.Seq helpers.
	var nilIface any
	ifaceNil := reflect.ValueOf(&nilIface).Elem()
	if _, ok := queryReflectAnySlice(ifaceNil); ok {
		t.Errorf("nil interface slice should fail")
	}
	if _, ok := queryReflectIterSeq(ifaceNil); ok {
		t.Errorf("nil interface iter seq should fail")
	}
	var sliceIface any = []any{"x", "y"}
	sliceValue := reflect.ValueOf(&sliceIface).Elem()
	if nodes, ok := queryReflectAnySlice(sliceValue); !ok || !reflect.DeepEqual(nodes, []any{"x", "y"}) {
		t.Errorf("interface slice = (%v, %v)", nodes, ok)
	}
	if _, ok := queryReflectAnySlice(reflect.Value{}); ok {
		t.Errorf("invalid reflect.Value slice should fail")
	}
	if _, ok := queryReflectIterSeq(reflect.Value{}); ok {
		t.Errorf("invalid reflect.Value iter seq should fail")
	}
	if _, ok := queryReflectAnySlice(reflect.ValueOf(5)); ok {
		t.Errorf("non-slice should fail")
	}
	seq := iter.Seq[any](func(yield func(any) bool) { yield("s") })
	var seqIface any = seq
	if nodes, ok := queryReflectIterSeq(reflect.ValueOf(&seqIface).Elem()); !ok || !reflect.DeepEqual(nodes, []any{"s"}) {
		t.Errorf("interface iter seq = (%v, %v)", nodes, ok)
	}
	badYields := []any{
		func(yield int) {},
		func(yield func() bool) {},
		func(yield func(int) string) {},
		func(yield func(int) int) {},
		func(a, b func(int) bool) {},
		func() {},
	}
	for index, bad := range badYields {
		if _, ok := queryReflectIterSeq(reflect.ValueOf(bad)); ok {
			t.Errorf("bad iter seq %d should fail", index)
		}
	}

	// queryDirectChildren reflection fallback for a concrete slice return.
	if got := queryDirectChildren(&ccwQTypedChildren{}); !reflect.DeepEqual(got, []any{"x"}) {
		t.Errorf("typed DirectChildren = %v", got)
	}

	// queryAllDescendants nil and duplicate identity handling.
	if got := queryAllDescendants(nil); got != nil {
		t.Errorf("queryAllDescendants(nil) = %v", got)
	}
	child := &ccwQDirectChildrenNode{}
	root := &ccwQDirectChildrenNode{kids: []any{child, child}}
	descendants := queryAllDescendants(root)
	if len(descendants) != 1 || descendants[0] != child {
		t.Errorf("deduped descendants = %v", descendants)
	}
}

func TestCoverageQueryClassesFallbacks(t *testing.T) {
	if _, ok := queryClassesField(nil); ok {
		t.Errorf("nil classes field should fail")
	}
	var nilPtr *ccwQClassesBool
	if _, ok := queryClassesField(nilPtr); ok {
		t.Errorf("nil pointer classes field should fail")
	}
	if _, ok := queryClassesField("not-a-struct"); ok {
		t.Errorf("string classes field should fail")
	}
	if _, ok := queryClassesField(&ccwQClassesNone{}); ok {
		t.Errorf("missing classes field should fail")
	}

	// Non-string map key and slice element are ignored.
	badKeyField, ok := queryClassesField(&ccwQClassesBadKey{Classes: map[int]string{1: "a"}})
	if !ok {
		t.Fatalf("bad key map should be found")
	}
	if got := queryFieldClassSet(badKeyField); len(got) != 0 {
		t.Errorf("bad key class set = %v", got)
	}
	badSliceField, ok := queryClassesField(&ccwQClassesBadSlice{Classes: []int{1}})
	if !ok {
		t.Fatalf("bad slice should be found")
	}
	if got := queryFieldClassSet(badSliceField); len(got) != 0 {
		t.Errorf("bad slice class set = %v", got)
	}
	sliceField, ok := queryClassesField(&ccwQClassesSlice{Classes: []string{"a", "b"}})
	if !ok {
		t.Fatalf("slice field should be found")
	}
	if got := queryFieldClassSet(sliceField); len(got) != 2 {
		t.Errorf("slice class set = %v", got)
	}

	// Write classes to maps with various value types and slices.
	boolMap := &ccwQClassesBool{}
	boolField, _ := queryClassesField(boolMap)
	queryFieldWriteClasses(boolField, map[string]struct{}{"a": {}})
	if !boolMap.Classes["a"] {
		t.Errorf("bool map write = %v", boolMap.Classes)
	}
	structMap := &ccwQClassesStruct{}
	structField, _ := queryClassesField(structMap)
	queryFieldWriteClasses(structField, map[string]struct{}{"s": {}})
	if _, exists := structMap.Classes["s"]; !exists {
		t.Errorf("struct map write = %v", structMap.Classes)
	}
	anyMap := &ccwQClassesAny{}
	anyField, _ := queryClassesField(anyMap)
	queryFieldWriteClasses(anyField, map[string]struct{}{"i": {}})
	if _, exists := anyMap.Classes["i"]; !exists {
		t.Errorf("any map write = %v", anyMap.Classes)
	}
	intMap := &ccwQClassesInt{}
	intField, _ := queryClassesField(intMap)
	queryFieldWriteClasses(intField, map[string]struct{}{"n": {}})
	if _, exists := intMap.Classes["n"]; !exists {
		t.Errorf("int map write = %v", intMap.Classes)
	}
	sliceTarget := &ccwQClassesSlice{}
	sliceTargetField, _ := queryClassesField(sliceTarget)
	queryFieldWriteClasses(sliceTargetField, map[string]struct{}{"b": {}, "a": {}})
	if !reflect.DeepEqual(sliceTarget.Classes, []string{"a", "b"}) {
		t.Errorf("slice write = %v", sliceTarget.Classes)
	}
	// Early returns: non-settable, bad key, bad slice element.
	nonSet, _ := queryClassesField(ccwQClassesSlice{Classes: []string{"x"}})
	queryFieldWriteClasses(nonSet, map[string]struct{}{"a": {}})
	queryFieldWriteClasses(badKeyField, map[string]struct{}{"a": {}})
	queryFieldWriteClasses(badSliceField, map[string]struct{}{"a": {}})

	if queryMutateClasses(nil, "add", true, []string{"a"}) {
		t.Errorf("nil mutate should fail")
	}
	if queryMutateClasses(ccwQClassesSlice{Classes: []string{"x"}}, "add", true, []string{"a"}) {
		t.Errorf("non-settable mutate should fail")
	}

	// Mutate add/remove/set through pointer fields, including nil nodes.
	node := &ccwQClassesBool{}
	q := &DOMQuery{node: node, nodes: []any{nil, node}, nodesComputed: true}
	q.AddClass("a")
	if !node.Classes["a"] {
		t.Errorf("AddClass field fallback = %v", node.Classes)
	}
	q.RemoveClass("a")
	if _, exists := node.Classes["a"]; exists {
		t.Errorf("RemoveClass field fallback = %v", node.Classes)
	}
	q.ToggleClass("t")
	if !node.Classes["t"] {
		t.Errorf("ToggleClass add fallback = %v", node.Classes)
	}
	q.ToggleClass("t")
	if _, exists := node.Classes["t"]; exists {
		t.Errorf("ToggleClass remove fallback = %v", node.Classes)
	}
	typeNames := &ccwQClassesSlice{}
	qSlice := &DOMQuery{node: typeNames, nodes: []any{nil, typeNames}, nodesComputed: true}
	qSlice.AddClass("b", "a")
	if !reflect.DeepEqual(typeNames.Classes, []string{"a", "b"}) {
		t.Errorf("AddClass slice field = %v", typeNames.Classes)
	}
	qSlice.RemoveClass("a")
	if !reflect.DeepEqual(typeNames.Classes, []string{"b"}) {
		t.Errorf("RemoveClass slice field = %v", typeNames.Classes)
	}
	qSlice.ToggleClass("b", "c")
	if !reflect.DeepEqual(typeNames.Classes, []string{"c"}) {
		t.Errorf("ToggleClass slice field = %v", typeNames.Classes)
	}

	// querySetClass fallback to AddClass/RemoveClass string methods.
	addRemove := &ccwQAddRemove{}
	querySetClass(addRemove, true, "a", "b")
	querySetClass(addRemove, false, "c")
	querySetClass(nil, true, "ignored")
	if !reflect.DeepEqual(addRemove.calls, []string{"add:a b", "remove:c"}) {
		t.Errorf("AddRemove calls = %v", addRemove.calls)
	}

	// SetClass method shape failures and SetClasses variants.
	if queryCallSetClass(&ccwQSetClassVariadicInt{}, true, []string{"a"}) {
		t.Errorf("variadic int SetClass should fail")
	}
	if queryCallSetClasses(&ccwQSetClassesZero{}, "a", []string{"a"}) {
		t.Errorf("zero arg SetClasses should fail")
	}
	if queryCallSetClasses(&ccwQSetClassesTwoArgs{}, "a", []string{"a"}) {
		t.Errorf("two arg SetClasses should fail")
	}
	if queryCallSetClasses(&ccwQSetClassesVariadicInt{}, "a", []string{"a"}) {
		t.Errorf("variadic int SetClasses should fail")
	}
	variadic := &ccwQSetClassesVariadic{}
	if !queryCallSetClasses(variadic, "x y", []string{"x", "y"}) || !reflect.DeepEqual(variadic.names, []string{"x", "y"}) {
		t.Errorf("variadic string SetClasses = %+v", variadic)
	}

	// SetClasses through slices, interface slices, nil, strings and bad input.
	target := &ccwQClassesSlice{}
	qs := &DOMQuery{node: target, nodes: []any{nil, target}, nodesComputed: true}
	qs.SetClasses([]string{"b", "a"})
	if !reflect.DeepEqual(target.Classes, []string{"a", "b"}) {
		t.Errorf("SetClasses []string = %v", target.Classes)
	}
	qs.SetClasses([]any{any("d"), "c"})
	if !reflect.DeepEqual(target.Classes, []string{"c", "d"}) {
		t.Errorf("SetClasses []any strings = %v", target.Classes)
	}
	qs.SetClasses([]any{"e", 5})
	if len(target.Classes) != 0 {
		t.Errorf("SetClasses invalid []any = %v", target.Classes)
	}
	qs.SetClasses("f g")
	if !reflect.DeepEqual(target.Classes, []string{"f", "g"}) {
		t.Errorf("SetClasses string = %v", target.Classes)
	}
	qs.SetClasses(nil)
	if len(target.Classes) != 0 {
		t.Errorf("SetClasses nil = %v", target.Classes)
	}
	qs.SetClasses(42)
	if len(target.Classes) != 0 {
		t.Errorf("SetClasses int = %v", target.Classes)
	}
	customSlice := ccwQNamedStrings{"m", "n"}
	qs.SetClasses(customSlice)
	if !reflect.DeepEqual(target.Classes, []string{"m", "n"}) {
		t.Errorf("SetClasses named slice = %v", target.Classes)
	}
}

type ccwQNamedStrings []string

func TestCoverageQueryInlineStyles(t *testing.T) {
	if queryNodeInlineStyles(nil) != nil {
		t.Errorf("nil inline styles should be nil")
	}
	styles := txcss.NewStyles()
	if got := queryNodeInlineStyles(&ccwQGetInline{styles: styles}); got != styles {
		t.Errorf("GetInlineStyles = %v", got)
	}
	if got := queryNodeInlineStyles(&ccwQInlineOnly{styles: styles}); got != styles {
		t.Errorf("Inline = %v", got)
	}
	render := txcss.NewRenderStyles(nil, txcss.NewStyles(), styles)
	if got := queryNodeInlineStyles(&ccwQRenderStylesNode{render: render}); got != styles {
		t.Errorf("RenderStyles Inline = %v", got)
	}
	if got := queryNodeInlineStyles((*ccwQInlinePtrField)(nil)); got != nil {
		t.Errorf("nil inline pointer field = %v", got)
	}
	if got := queryNodeInlineStyles(&ccwQInlinePtrField{InlineStyles: styles}); got != styles {
		t.Errorf("InlineStyles field = %v", got)
	}
	if got := queryNodeInlineStyles(&ccwQInlineValField{}); got == nil {
		t.Errorf("InlineStyle addressable field = nil")
	}
	if got := queryNodeInlineStyles(ccwQInlineValField{}); got == nil {
		t.Errorf("InlineStyle value field = nil")
	}
	if got := queryNodeInlineStyles(&ccwQInlineBadField{InlineStyles: 5}); got != nil {
		t.Errorf("bad inline field = %v", got)
	}

	// querySetStyleProperty falls back to inline styles.
	inlineOnly := txcss.NewStyles()
	getInline := &ccwQGetInline{styles: inlineOnly}
	if err := querySetStyleProperty(getInline, "color", "red"); err != nil {
		t.Errorf("inline SetStyleProperty error = %v", err)
	}
	if got := inlineOnly.Color(); got != txcolor.NewColor(255, 0, 0) {
		t.Errorf("inline color = %v", got)
	}

	// queryMergeInlineStyles nil, missing and successful cases.
	if err := queryMergeInlineStyles(&ccwQGetInline{}, nil); err != nil {
		t.Errorf("nil merge error = %v", err)
	}
	if err := queryMergeInlineStyles(&ccwQGetInline{}, txcss.NewStyles()); err == nil {
		t.Errorf("missing inline merge should error")
	}
	provided := txcss.NewStyles()
	if err := queryMergeInlineStyles(getInline, provided); err != nil {
		t.Errorf("merge error = %v", err)
	}

	// cssReflectError unexported non-interface value.
	hidden := reflect.ValueOf(ccwQHiddenErr{err: ccwQErrInt(1)}).FieldByName("err")
	if err := cssReflectError(hidden); err != nil {
		t.Errorf("unexported cssReflectError = %v", err)
	}
	if err := cssReflectError(reflect.ValueOf(5)); err != nil {
		t.Errorf("cssReflectError(non-error) = %v", err)
	}

	// SetStyles/UpdateStyles error and nil paths.
	sentinel := errors.New("update style failed")
	setter := &qStyleSetter{result: sentinel}
	q := &DOMQuery{node: setter, nodes: []any{setter}, nodesComputed: true}
	if _, err := q.SetStyles("", map[string]any{"color": "red"}); !errors.Is(err, sentinel) {
		t.Errorf("SetStyles update error = %v", err)
	}
	if _, err := q.SetStyles("color: red;", nil); err == nil {
		t.Errorf("SetStyles missing inline should error")
	}
	if _, err := q.SetStyles("not-a-property: 1;", nil); err == nil {
		t.Errorf("SetStyles invalid declaration should error")
	}
	var nilQuery *DOMQuery
	if _, err := nilQuery.UpdateStyles(map[string]any{"color": "red"}); err != nil {
		t.Errorf("nil UpdateStyles error = %v", err)
	}
	if _, err := q.UpdateStyles(nil); err != nil {
		t.Errorf("nil map UpdateStyles error = %v", err)
	}
	if got := nilQuery.RefreshWith(true, false, false); got != nil {
		t.Errorf("nil RefreshWith = %v", got)
	}
}

func TestCoverageQueryFocusAndScreenFallbacks(t *testing.T) {
	// AllowFocus method shapes.
	if !queryNodeAllowFocus(&qSetFieldNode{}) {
		t.Errorf("missing AllowFocus should default true")
	}
	if !queryNodeAllowFocus(&ccwQBadAllowFocus{}) {
		t.Errorf("bad AllowFocus signature should default true")
	}
	if queryNodeAllowFocus(&ccwQAllowMethod{value: nil}) {
		t.Errorf("nil AllowFocus result should be false")
	}
	if !queryNodeAllowFocus(&ccwQAllowMethod{value: true}) {
		t.Errorf("true AllowFocus result should be true")
	}
	if !queryNodeAllowFocus(&ccwQAllowMethod{value: 5}) {
		t.Errorf("non-bool AllowFocus result should default true")
	}

	// Focus dispatch variants and nil node skipping.
	queryCallFocus(struct{}{})
	focusNode := &ccwQFocusBool{}
	focusQuery := &DOMQuery{node: focusNode, nodes: []any{nil, focusNode}, nodesComputed: true}
	focusQuery.Focus()
	if !focusNode.called || !focusNode.visible {
		t.Errorf("Focus(bool) = %+v", focusNode)
	}
	queryCallFocus(&ccwQFocusBad{})
	queryCallFocus(&ccwQFocusBool{called: false})

	// Screen lookup variants.
	if queryNodeScreen(nil) != nil {
		t.Errorf("nil node screen should be nil")
	}
	if got := queryNodeScreen(&ccwQScreenString{}); got != "screen-string" {
		t.Errorf("typed Screen() = %v", got)
	}
	if got := queryNodeScreen((*qNodeScreenField)(nil)); got != nil {
		t.Errorf("nil pointer screen = %v", got)
	}
	if got := queryScreenFocused(nil); got != nil {
		t.Errorf("nil screen focused = %v", got)
	}
	if got := queryScreenFocused((*qScreenFieldNode)(nil)); got != nil {
		t.Errorf("nil pointer focused = %v", got)
	}

	// querySameNode nil and deep equality paths.
	if !querySameNode(nil, nil) {
		t.Errorf("nil == nil should be true")
	}
	if querySameNode(nil, "x") || querySameNode("x", nil) {
		t.Errorf("nil vs value should be false")
	}
	if !querySameNode([]int{1, 2}, []int{1, 2}) {
		t.Errorf("deep equal slices should match")
	}
	if querySameNode([]int{1}, []int{2}) {
		t.Errorf("different slices should not match")
	}

	// ResetFocus signature variants.
	if queryScreenResetFocus(&struct{}{}, "focused", nil) {
		t.Errorf("screen without reset should return false")
	}
	if queryScreenResetFocus(&ccwQResetBadInt{}, "focused", nil) {
		t.Errorf("bad first param should skip")
	}
	if queryScreenResetFocus(&ccwQResetInterfaceBadSlice{}, "focused", []any{"x"}) {
		t.Errorf("bad avoiding slice should skip")
	}
	oneAny := &ccwQResetOneAny{}
	if !queryScreenResetFocus(oneAny, "focused", nil) || !oneAny.called {
		t.Errorf("one-arg any reset = %+v", oneAny)
	}
	if queryScreenResetFocus(&ccwQResetOneBad{}, "focused", nil) {
		t.Errorf("one-arg bad reset should return false")
	}
	twoAny := &ccwQResetTwoAny{}
	if !queryScreenResetFocus(twoAny, "focused", []any{nil, "x"}) || !twoAny.called {
		t.Errorf("two-arg reset = %+v", twoAny)
	}
	if got := twoAny.avoiding; len(got) != 2 || got[0] != nil || got[1] != "x" {
		t.Errorf("two-arg avoiding = %v", got)
	}
	if _, ok := queryConvertNodeSlice([]any{"x"}, reflect.TypeOf(0)); ok {
		t.Errorf("non-slice target should fail")
	}
	if _, ok := queryConvertNodeSlice([]any{42}, reflect.TypeOf([]string{})); ok {
		t.Errorf("incompatible node slice should fail")
	}

	// Blur fallback to focused.Blur() when the screen has no ResetFocus.
	focusedNode := &ccwQBlurNode{}
	screen := &ccwQFocusedScreen{focused: focusedNode}
	root := &ccwQBlurNode{screen: screen}
	blurQuery := &DOMQuery{node: root, nodes: []any{focusedNode}, nodesComputed: true}
	blurQuery.Blur()
	if !focusedNode.blurred {
		t.Errorf("fallback Blur was not called")
	}
}

func TestCoverageQuerySetPruneAndRemoveFallbacks(t *testing.T) {
	// Set common attributes on a nil pointer node.
	var nilField *qSetFieldNode
	querySetBoolAttribute(nilField, "Display", true)

	// App lookup variants.
	if queryNodeApp(nil) != nil {
		t.Errorf("nil node app should be nil")
	}
	if queryNodeApp((*ccwQAppField)(nil)) != nil {
		t.Errorf("nil pointer app should be nil")
	}
	if got := queryNodeApp(&ccwQAppField{App: "app-value"}); got != "app-value" {
		t.Errorf("App field = %v", got)
	}

	nodes := []any{"n1"}
	// Variadic prune with unsupported element type is skipped.
	if handled, err := queryCallPrune(&ccwQPruneVariadicInt{}, nodes, "parent"); handled || err != nil {
		t.Errorf("bad variadic prune = (%v, %v)", handled, err)
	}
	// Two-arg method whose first parameter is not a slice is skipped.
	if handled, err := queryCallPrune(&ccwQPruneBadFirst{}, nodes, "parent"); handled || err != nil {
		t.Errorf("bad first prune = (%v, %v)", handled, err)
	}
	// Two-arg method with a non-assignable concrete parent gets the zero value.
	intParent := &ccwQPruneIntParent{}
	if handled, err := queryCallPrune(intParent, nodes, "not-an-int"); !handled || err != nil || !intParent.called || intParent.parent != 0 {
		t.Errorf("int parent prune = (%v, %v, %+v)", handled, err, intParent)
	}
	// Non-assignable interface parent receives the nil interface instead of
	// panicking.
	ifaceParent := &ccwQPruneInterfaceParent{}
	if handled, err := queryCallPrune(ifaceParent, nodes, "not-foo"); !handled || err != nil || !ifaceParent.called || ifaceParent.parent != nil {
		t.Errorf("interface parent prune = (%v, %v, %+v)", handled, err, ifaceParent)
	}
	// Method returning no results reports handled without error.
	noResult := &ccwQPruneNoResult{}
	if handled, err := queryCallPrune(noResult, nodes, "parent"); !handled || err != nil || !noResult.called {
		t.Errorf("no-result prune = (%v, %v, %+v)", handled, err, noResult)
	}

	// Remove dispatch via PruneNodes, Prune, QueryPrune hooks.
	pruneNodes := &ccwQPruneNodesParent{}
	q := &DOMQuery{node: pruneNodes, nodesComputed: true}
	if err := q.Remove(); err != nil || !pruneNodes.called {
		t.Errorf("Remove PruneNodes = (%v, %+v)", err, pruneNodes)
	}
	sentinel := errors.New("prune nodes error")
	pruneNodes = &ccwQPruneNodesParent{err: sentinel}
	q = &DOMQuery{node: pruneNodes, nodesComputed: true}
	if err := q.Remove(); !errors.Is(err, sentinel) {
		t.Errorf("Remove PruneNodes error = %v", err)
	}
	pruneParent := &ccwQPruneParent{}
	q = &DOMQuery{node: pruneParent, nodesComputed: true}
	if err := q.Remove(); err != nil || !pruneParent.called {
		t.Errorf("Remove Prune = (%v, %+v)", err, pruneParent)
	}
	pruneParent = &ccwQPruneParent{err: sentinel}
	q = &DOMQuery{node: pruneParent, nodesComputed: true}
	if err := q.Remove(); !errors.Is(err, sentinel) {
		t.Errorf("Remove Prune error = %v", err)
	}
	queryPrune := &qPruneOneArg{}
	q = &DOMQuery{node: queryPrune, nodes: []any{"a"}, nodesComputed: true}
	if err := q.Remove(); err != nil || len(queryPrune.nodes) != 1 {
		t.Errorf("Remove QueryPrune = (%v, %+v)", err, queryPrune)
	}
	pruneErrNode := &ccwQPruneErrorNode{err: sentinel}
	q = &DOMQuery{node: pruneErrNode, nodes: []any{"a"}, nodesComputed: true}
	if err := q.Remove(); !errors.Is(err, sentinel) {
		t.Errorf("Remove QueryPrune error = %v", err)
	}

	// RemoveContext with an active app that lacks a prune method.
	q = &DOMQuery{node: &ccwQDirectChildrenNode{}, nodesComputed: true}
	ctx := txappctx.WithActiveApp(context.Background(), struct{}{})
	if err := q.RemoveContext(ctx); err == nil {
		t.Errorf("RemoveContext app without prune should error")
	}
}

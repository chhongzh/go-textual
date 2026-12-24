package textual

import (
	"context"
	"fmt"
	"iter"
	"reflect"
	"sort"
	"strings"

	txcss "github.com/chhongzh/go-textualize/css"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// This file is a faithful Go port of textual/css/query.py.
//
// DOMQuery holds a set of DOM nodes returned by a query, and supports
// filtering, excluding and applying actions to the matched nodes.
//
// DOMNode and Widget are ported separately. Like the other CSS modules,
// DOMQuery interacts with nodes through small optional interfaces and
// reflection-friendly fallbacks:
//
//   - QueryChildrenProvider (QueryChildren(deep bool) []any) for child
//     traversal, with WalkChildren / StyleChildren fallbacks
//   - SelectorNode / CSSPathProvider (css_model.go, css_match.go) for matching
//   - class methods (SetClass, SetClasses, AddClass, RemoveClass, ToggleClass)
//     or a Classes field
//   - Styles() *RenderStyles (or BaseStyles()/Styles field) and
//     InlineStyles() for SetStyles
//   - RefreshNode(layout, repaint bool) / Refresh(...) for Refresh
//   - AllowFocus()/Focus() for Focus, and Screen().Focused/ResetFocus(...)
//     for Blur
//   - SetDisplay/SetVisible/SetDisabled/SetLoading (or fields) for Set
//   - Prune/PruneNodes (on the node or its App) for Remove

// cssQueryScreenField is the lower-case field/method name used to look up a
// node's screen via reflection.
const cssQueryScreenField = "screen"

// ---------------------------------------------------------------------------
// Query errors
// ---------------------------------------------------------------------------

// QueryError is the base class for a query related error (Python's QueryError).
type QueryError struct {
	Message string
}

// NewQueryError creates a QueryError.
func NewQueryError(message string) *QueryError { return &QueryError{Message: message} }

// Error implements the error interface.
func (e *QueryError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// InvalidQueryFormat is raised when a query did not parse correctly
// (Python's InvalidQueryFormat).
type InvalidQueryFormat struct {
	QueryError
}

// NewInvalidQueryFormat creates an InvalidQueryFormat.
func NewInvalidQueryFormat(message string) *InvalidQueryFormat {
	return &InvalidQueryFormat{QueryError: QueryError{Message: message}}
}

// Unwrap exposes the embedded QueryError.
func (e *InvalidQueryFormat) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.QueryError
}

// NoMatches is raised when no nodes matched the query (Python's NoMatches).
type NoMatches struct {
	QueryError
}

// NewNoMatches creates a NoMatches error.
func NewNoMatches(message string) *NoMatches {
	return &NoMatches{QueryError: QueryError{Message: message}}
}

// Unwrap exposes the embedded QueryError.
func (e *NoMatches) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.QueryError
}

// TooManyMatches is raised when too many nodes matched the query (Python's
// TooManyMatches).
type TooManyMatches struct {
	QueryError
}

// NewTooManyMatches creates a TooManyMatches error.
func NewTooManyMatches(message string) *TooManyMatches {
	return &TooManyMatches{QueryError: QueryError{Message: message}}
}

// Unwrap exposes the embedded QueryError.
func (e *TooManyMatches) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.QueryError
}

// WrongType is raised when a query result was not of the correct type
// (Python's WrongType).
type WrongType struct {
	QueryError
}

// NewWrongType creates a WrongType error.
func NewWrongType(message string) *WrongType {
	return &WrongType{QueryError: QueryError{Message: message}}
}

// Unwrap exposes the embedded QueryError.
func (e *WrongType) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.QueryError
}

// ---------------------------------------------------------------------------
// Query construction options
// ---------------------------------------------------------------------------

// DOMQueryOption configures NewDOMQuery.
type DOMQueryOption func(*domQueryConfig)

type domQueryConfig struct {
	filter     string
	hasFilter  bool
	exclude    string
	hasExclude bool
	deep       bool
	parent     *DOMQuery
}

// WithQueryFilter filters children in the node by a CSS selector.
func WithQueryFilter(filter string) DOMQueryOption {
	return func(config *domQueryConfig) {
		config.filter = filter
		config.hasFilter = true
	}
}

// WithQueryExclude excludes children in the node by a CSS selector.
func WithQueryExclude(exclude string) DOMQueryOption {
	return func(config *domQueryConfig) {
		config.exclude = exclude
		config.hasExclude = true
	}
}

// WithQueryDeep sets whether the query is deep (recursive). The default is
// true, matching Python's deep=True.
func WithQueryDeep(deep bool) DOMQueryOption {
	return func(config *domQueryConfig) { config.deep = deep }
}

// WithQueryParent supplies the parent query when this query is the result of
// filtering another query. The parent's filters and excludes are copied.
func WithQueryParent(parent *DOMQuery) DOMQueryOption {
	return func(config *domQueryConfig) { config.parent = parent }
}

// DOMQuery is a set of DOM nodes returned by a query (Python's DOMQuery).
type DOMQuery struct {
	node          any
	nodes         []any
	nodesComputed bool
	filters       [][]txcss.SelectorSet
	excludes      [][]txcss.SelectorSet
	deep          bool
}

// queryInvalidFilterMessage builds Python's InvalidQueryFormat message. Note
// that upstream uses `filter!r` for both filter and exclude parse errors,
// which is reproduced here (so an exclude-only error mentions None).
func queryInvalidFilterMessage(filter string, hasFilter bool) string {
	if !hasFilter {
		return "Unable to parse filter None as query"
	}
	return "Unable to parse filter " + txcssscalar.ScalarPyReprString(filter) + " as query"
}

// NewDOMQuery creates a DOMQuery (Python's DOMQuery.__init__).
func NewDOMQuery(node any, options ...DOMQueryOption) (*DOMQuery, error) {
	config := domQueryConfig{deep: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	query := &DOMQuery{node: node, deep: config.deep}
	if config.parent != nil {
		query.filters = append([][]txcss.SelectorSet(nil), config.parent.filters...)
		query.excludes = append([][]txcss.SelectorSet(nil), config.parent.excludes...)
	}
	if config.hasFilter {
		selectorSets, err := txcss.ParseSelectors(config.filter)
		if err != nil {
			if txcsstokenizer.IsTokenError(err) {
				return nil, NewInvalidQueryFormat(queryInvalidFilterMessage(config.filter, true))
			}
			return nil, err
		}
		query.filters = append(query.filters, selectorSets)
	}
	if config.hasExclude {
		selectorSets, err := txcss.ParseSelectors(config.exclude)
		if err != nil {
			if txcsstokenizer.IsTokenError(err) {
				// Upstream bug: mentions `filter` rather than `exclude`.
				return nil, NewInvalidQueryFormat(queryInvalidFilterMessage(config.filter, config.hasFilter))
			}
			return nil, err
		}
		query.excludes = append(query.excludes, selectorSets)
	}
	return query, nil
}

// Node returns the node being queried (Python's node property).
func (q *DOMQuery) Node() any {
	if q == nil {
		return nil
	}
	return q.node
}

// Deep reports whether the query traverses descendants recursively.
func (q *DOMQuery) Deep() bool {
	if q == nil {
		return false
	}
	return q.deep
}

// ---------------------------------------------------------------------------
// Node traversal
// ---------------------------------------------------------------------------

// queryMethodValue returns the named method of node, unwrapping interfaces.
func queryMethodValue(node any, name string) (reflect.Value, bool) {
	if node == nil {
		return reflect.Value{}, false
	}
	value := reflect.ValueOf(node)
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return reflect.Value{}, false
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Pointer && value.IsNil() {
		return reflect.Value{}, false
	}
	method := value.MethodByName(name)
	if !method.IsValid() {
		return reflect.Value{}, false
	}
	return method, true
}

// queryReflectAnySlice converts a reflected slice or array to []any.
func queryReflectAnySlice(value reflect.Value) ([]any, bool) {
	if !value.IsValid() {
		return nil, false
	}
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Slice && value.Kind() != reflect.Array {
		return nil, false
	}
	nodes := make([]any, 0, value.Len())
	for index := 0; index < value.Len(); index++ {
		nodes = append(nodes, txcss.CssReflectNodeValue(value.Index(index)))
	}
	return nodes, true
}

// queryReflectIterSeq collects an iter.Seq-like value (a function taking a
// yield callback and returning nothing) into []any.
func queryReflectIterSeq(value reflect.Value) ([]any, bool) {
	if !value.IsValid() {
		return nil, false
	}
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Func || value.Type().NumIn() != 1 || value.Type().NumOut() != 0 {
		return nil, false
	}
	yieldType := value.Type().In(0)
	if yieldType.Kind() != reflect.Func || yieldType.NumIn() != 1 || yieldType.NumOut() != 1 ||
		yieldType.Out(0).Kind() != reflect.Bool {
		return nil, false
	}
	var collected []any
	yield := reflect.MakeFunc(yieldType, func(args []reflect.Value) []reflect.Value {
		if len(args) > 0 {
			collected = append(collected, txcss.CssReflectNodeValue(args[0]))
		}
		return []reflect.Value{reflect.ValueOf(true)}
	})
	value.Call([]reflect.Value{yield})
	return collected, true
}

// queryReflectNodes converts a reflected child collection into []any. It
// accepts slices/arrays, iter.Seq values, and values exposing a Values() or
// All() method.
func queryReflectNodes(value reflect.Value) ([]any, bool) {
	if nodes, ok := queryReflectAnySlice(value); ok {
		return nodes, true
	}
	if nodes, ok := queryReflectIterSeq(value); ok {
		return nodes, true
	}
	if !value.IsValid() {
		return nil, false
	}
	item := txcss.CssReflectNodeValue(value)
	if item == nil {
		return nil, false
	}
	for _, methodName := range []string{"Values", "Items", "Nodes", "All"} {
		method, ok := queryMethodValue(item, methodName)
		if !ok || method.Type().NumIn() != 0 || method.Type().NumOut() != 1 {
			continue
		}
		result := method.Call(nil)[0]
		if nodes, ok := queryReflectAnySlice(result); ok {
			return nodes, true
		}
		if nodes, ok := queryReflectIterSeq(result); ok {
			return nodes, true
		}
	}
	return nil, false
}

// QueryChildrenProvider is optionally implemented by nodes that can provide
// their children directly. The returned nodes should be widgets (or be
// filtered by IsWidget).
type QueryChildrenProvider interface {
	QueryChildren(deep bool) []any
}

// queryCallChildMethod invokes a method returning a child collection.
func queryCallChildMethod(node any, name string, args ...reflect.Value) ([]any, bool) {
	method, ok := queryMethodValue(node, name)
	if !ok {
		return nil, false
	}
	methodType := method.Type()
	if methodType.NumIn() != len(args) || methodType.NumOut() != 1 {
		return nil, false
	}
	for index, arg := range args {
		if !arg.Type().AssignableTo(methodType.In(index)) {
			if arg.Type().ConvertibleTo(methodType.In(index)) {
				args[index] = arg.Convert(methodType.In(index))
			} else {
				return nil, false
			}
		}
	}
	results := method.Call(args)
	return queryReflectNodes(results[0])
}

// queryWalkChildren calls a node's WalkChildren(withSelf, reverse) method and
// returns the resulting nodes.
func queryWalkChildren(node any, withSelf bool) ([]any, bool) {
	method, ok := queryMethodValue(node, "WalkChildren")
	if !ok {
		return nil, false
	}
	methodType := method.Type()
	switch {
	case methodType.NumIn() == 2 && methodType.NumOut() == 1:
		if methodType.In(0).Kind() != reflect.Bool || methodType.In(1).Kind() != reflect.Bool {
			return nil, false
		}
		results := method.Call([]reflect.Value{
			reflect.ValueOf(withSelf).Convert(methodType.In(0)),
			reflect.ValueOf(false).Convert(methodType.In(1)),
		})
		return queryReflectNodes(results[0])
	case methodType.NumIn() == 1 && methodType.NumOut() == 1 && methodType.In(0).Kind() == reflect.Bool:
		results := method.Call([]reflect.Value{reflect.ValueOf(withSelf).Convert(methodType.In(0))})
		return queryReflectNodes(results[0])
	}
	return nil, false
}

// queryFilterWidgets removes nodes that explicitly report they are not
// widgets (Python's walk_children(Widget) only yields Widget instances).
func queryFilterWidgets(nodes []any) []any {
	filtered := make([]any, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if widget, ok := node.(interface{ IsWidget() bool }); ok && !widget.IsWidget() {
			continue
		}
		if widget, ok := node.(interface{ IsWidgetNode() bool }); ok && !widget.IsWidgetNode() {
			continue
		}
		filtered = append(filtered, node)
	}
	return filtered
}

// queryDirectChildren returns the direct children of a node.
func queryDirectChildren(node any) []any {
	if node == nil {
		return nil
	}
	if provider, ok := node.(QueryChildrenProvider); ok {
		return provider.QueryChildren(false)
	}
	if provider, ok := node.(interface{ DirectChildren() []any }); ok {
		return provider.DirectChildren()
	}
	if provider, ok := node.(interface{ ChildNodes() []any }); ok {
		return provider.ChildNodes()
	}
	if provider, ok := node.(interface{ Children() []any }); ok {
		return provider.Children()
	}
	if nodes, ok := queryCallChildMethod(node, "QueryChildren", reflect.ValueOf(false)); ok {
		return nodes
	}
	for _, name := range []string{"DirectChildren", "ChildNodes", "Children"} {
		if nodes, ok := queryCallChildMethod(node, name); ok {
			return nodes
		}
	}
	// Fall back to a deep walker, retaining only direct children when parent
	// links allow us to identify them.
	if nodes, ok := queryWalkChildren(node, false); ok {
		var direct []any
		haveParentInfo := false
		for _, child := range nodes {
			parent := txcss.CssNodeParent(child)
			if parent != nil {
				haveParentInfo = true
				if querySameNode(parent, node) {
					direct = append(direct, child)
				}
			}
		}
		if haveParentInfo {
			return direct
		}
		return nodes
	}
	children := txcss.StyleWalkChildren(node, false)
	var direct []any
	haveParentInfo := false
	for _, child := range children {
		parent := txcss.CssNodeParent(child)
		if parent != nil {
			haveParentInfo = true
			if querySameNode(parent, node) {
				direct = append(direct, child)
			}
		}
	}
	if haveParentInfo {
		return direct
	}
	return children
}

// queryAllDescendants returns all descendants of a node in depth-first order.
func queryAllDescendants(node any) []any {
	if node == nil {
		return nil
	}
	if provider, ok := node.(QueryChildrenProvider); ok {
		return provider.QueryChildren(true)
	}
	if nodes, ok := queryWalkChildren(node, false); ok {
		return nodes
	}
	// Recursively traverse direct children, guarding against cycles and
	// duplicate objects.
	var result []any
	seen := map[string]struct{}{}
	var visit func(current any)
	visit = func(current any) {
		for _, child := range queryDirectChildren(current) {
			key := stylesheetNodeIdentity(child)
			if key != "" {
				if _, duplicate := seen[key]; duplicate {
					continue
				}
				seen[key] = struct{}{}
			}
			result = append(result, child)
			visit(child)
		}
	}
	visit(node)
	return result
}

// ---------------------------------------------------------------------------
// Nodes evaluation
// ---------------------------------------------------------------------------

// querySelectorSetsMatch reports whether node matches any selector set. An
// empty collection never matches (Python's match returns any(...)).
func querySelectorSetsMatch(selectorSets []txcss.SelectorSet, node any) bool {
	if len(selectorSets) == 0 {
		return false
	}
	return txcss.Match(selectorSets, node)
}

// Nodes lazily evaluates and returns the matching nodes (Python's nodes
// property). The returned slice is a copy; use At for indexing.
func (q *DOMQuery) Nodes() []any {
	if q == nil {
		return nil
	}
	if !q.nodesComputed {
		q.computeNodes()
	}
	result := make([]any, len(q.nodes))
	copy(result, q.nodes)
	return result
}

// computeNodes evaluates the query's filters and exclusions.
func (q *DOMQuery) computeNodes() {
	var initial []any
	if q.deep {
		initial = queryFilterWidgets(queryAllDescendants(q.node))
	} else {
		initial = queryFilterWidgets(queryDirectChildren(q.node))
	}
	nodes := make([]any, 0, len(initial))
	for _, node := range initial {
		if queryNodeMatchesFilters(node, q.filters) {
			nodes = append(nodes, node)
		}
	}
	if len(q.excludes) > 0 {
		filtered := nodes[:0]
		for _, node := range nodes {
			if !queryNodeMatchesAnyFilters(node, q.excludes) {
				filtered = append(filtered, node)
			}
		}
		nodes = filtered
	}
	q.nodes = nodes
	q.nodesComputed = true
}

// queryNodeMatchesFilters reports whether node matches every selector set
// group (filters are ANDed).
func queryNodeMatchesFilters(node any, filters [][]txcss.SelectorSet) bool {
	for _, filter := range filters {
		if !querySelectorSetsMatch(filter, node) {
			return false
		}
	}
	return true
}

// queryNodeMatchesAnyFilters reports whether node matches at least one
// selector set group (excludes are ORed).
func queryNodeMatchesAnyFilters(node any, filters [][]txcss.SelectorSet) bool {
	for _, filter := range filters {
		if querySelectorSetsMatch(filter, node) {
			return true
		}
	}
	return false
}

// Len returns the number of matched nodes (Python's __len__).
func (q *DOMQuery) Len() int {
	if q == nil {
		return 0
	}
	return len(q.Nodes())
}

// IsEmpty reports whether the query matched no nodes (Python's not query).
func (q *DOMQuery) IsEmpty() bool {
	return q.Len() == 0
}

// Bool reports whether the query is non-empty (Python's __bool__).
func (q *DOMQuery) Bool() bool {
	return q.Len() > 0
}

// All returns an iterator over the matched nodes (Python's __iter__).
func (q *DOMQuery) All() iter.Seq[any] {
	return func(yield func(any) bool) {
		if q == nil {
			return
		}
		for _, node := range q.Nodes() {
			if !yield(node) {
				return
			}
		}
	}
}

// Iter is an alias of All.
func (q *DOMQuery) Iter() iter.Seq[any] { return q.All() }

// Reverse returns an iterator over the matched nodes in reverse order
// (Python's __reversed__).
func (q *DOMQuery) Reverse() iter.Seq[any] {
	return func(yield func(any) bool) {
		if q == nil {
			return
		}
		nodes := q.Nodes()
		for index := len(nodes) - 1; index >= 0; index-- {
			if !yield(nodes[index]) {
				return
			}
		}
	}
}

// At returns the node at index, supporting negative indexes. It panics if the
// index is out of range, mirroring Python's IndexError.
func (q *DOMQuery) At(index int) any {
	if q == nil {
		panic("DOMQuery index out of range")
	}
	nodes := q.Nodes()
	original := index
	if index < 0 {
		index += len(nodes)
	}
	if index < 0 || index >= len(nodes) {
		panic(fmt.Sprintf("DOMQuery index out of range: %d", original))
	}
	return nodes[index]
}

// Slice returns the matched nodes from start (inclusive) to stop (exclusive)
// using Python slice semantics (Python's __getitem__ with a slice).
func (q *DOMQuery) Slice(start, stop int) []any {
	if q == nil {
		return nil
	}
	nodes := q.Nodes()
	length := len(nodes)
	start = txpycompat.NormalizeSliceBound(start, length)
	stop = txpycompat.NormalizeSliceBound(stop, length)
	if stop < start {
		stop = start
	}
	result := make([]any, stop-start)
	copy(result, nodes[start:stop])
	return result
}

// ---------------------------------------------------------------------------
// Repr
// ---------------------------------------------------------------------------

func (q *DOMQuery) queryExpression() string {
	if q == nil || len(q.filters) == 0 {
		return ""
	}
	parts := make([]string, len(q.filters))
	for index, selectorSets := range q.filters {
		css := make([]string, len(selectorSets))
		for setIndex, selectorSet := range selectorSets {
			css[setIndex] = selectorSet.CSS()
		}
		parts[index] = strings.Join(css, ",")
	}
	return strings.Join(parts, " AND ")
}

func (q *DOMQuery) excludeExpression() string {
	if q == nil || len(q.excludes) == 0 {
		return ""
	}
	parts := make([]string, len(q.excludes))
	for index, selectorSets := range q.excludes {
		css := make([]string, len(selectorSets))
		for setIndex, selectorSet := range selectorSets {
			css[setIndex] = selectorSet.CSS()
		}
		parts[index] = strings.Join(css, ",")
	}
	return strings.Join(parts, " OR ")
}

// QueryExpression returns the filter expression (Python's __rich_repr__ query).
func (q *DOMQuery) QueryExpression() string { return q.queryExpression() }

// ExcludeExpression returns the exclude expression (Python's __rich_repr__
// exclude).
func (q *DOMQuery) ExcludeExpression() string { return q.excludeExpression() }

// Repr returns the rich repr of the query, e.g. "<DOMQuery query='.a'>".
func (q *DOMQuery) Repr() string {
	var builder strings.Builder
	builder.WriteString("<DOMQuery ")
	wroteAttribute := false
	if q != nil {
		if len(q.filters) > 0 {
			builder.WriteString("query=")
			builder.WriteString(txcssscalar.ScalarPyReprString(q.queryExpression()))
			wroteAttribute = true
		}
		if len(q.excludes) > 0 {
			if wroteAttribute {
				builder.WriteByte(' ')
			}
			builder.WriteString("exclude=")
			builder.WriteString(txcssscalar.ScalarPyReprString(q.excludeExpression()))
		}
	}
	builder.WriteString(">")
	return builder.String()
}

// String returns the rich repr of the query.
func (q *DOMQuery) String() string { return q.Repr() }

// PythonRepr returns the rich repr of the query (used in error messages).
func (q *DOMQuery) PythonRepr() string { return q.Repr() }

// ---------------------------------------------------------------------------
// Filtering / excluding
// ---------------------------------------------------------------------------

// Filter returns a new query filtered by the given CSS selector (Python's
// filter).
func (q *DOMQuery) Filter(selector string) (*DOMQuery, error) {
	if q == nil {
		return nil, NewQueryError("nil DOMQuery")
	}
	return NewDOMQuery(
		q.node,
		WithQueryFilter(selector),
		WithQueryDeep(q.deep),
		WithQueryParent(q),
	)
}

// Exclude returns a new query excluding nodes that match the given selector
// (Python's exclude).
func (q *DOMQuery) Exclude(selector string) (*DOMQuery, error) {
	if q == nil {
		return nil, NewQueryError("nil DOMQuery")
	}
	return NewDOMQuery(
		q.node,
		WithQueryExclude(selector),
		WithQueryDeep(q.deep),
		WithQueryParent(q),
	)
}

// ---------------------------------------------------------------------------
// Result accessors
// ---------------------------------------------------------------------------

// QueryTypeOf returns the reflect.Type of a type parameter, useful with First,
// OnlyOne, Last and Results.
func QueryTypeOf[T any]() reflect.Type {
	var zero T
	return reflect.TypeOf(&zero).Elem()
}

func queryTypeName(expectType reflect.Type) string {
	if expectType == nil {
		return ""
	}
	if name := expectType.Name(); name != "" {
		return name
	}
	if expectType.Kind() == reflect.Pointer && expectType.Elem().Name() != "" {
		return expectType.Elem().Name()
	}
	return expectType.String()
}

func queryIsInstance(node any, expectType reflect.Type) bool {
	if expectType == nil || node == nil {
		return false
	}
	nodeType := reflect.TypeOf(node)
	if expectType.Kind() == reflect.Interface {
		return nodeType.Implements(expectType)
	}
	if nodeType.AssignableTo(expectType) {
		return true
	}
	if nodeType.Kind() == reflect.Pointer && nodeType.Elem().AssignableTo(expectType) {
		return true
	}
	return false
}

func queryNodeRepr(node any) string {
	if node == nil {
		return cssPyNone
	}
	if repr, ok := node.(interface{ PythonRepr() string }); ok {
		return repr.PythonRepr()
	}
	if repr, ok := node.(interface{ RichRepr() string }); ok {
		return repr.RichRepr()
	}
	if stringer, ok := node.(fmt.Stringer); ok {
		return stringer.String()
	}
	return fmt.Sprintf("%v", node)
}

func queryNodeString(node any) string {
	if node == nil {
		return cssPyNone
	}
	if stringer, ok := node.(interface{ PythonStr() string }); ok {
		return stringer.PythonStr()
	}
	if stringer, ok := node.(fmt.Stringer); ok {
		return stringer.String()
	}
	return fmt.Sprintf("%v", node)
}

// First returns the first matching node (Python's first).
func (q *DOMQuery) First(expectType ...reflect.Type) (any, error) {
	nodes := q.Nodes()
	if len(nodes) == 0 {
		return nil, NewNoMatches(fmt.Sprintf("No nodes match %s on %s", q.Repr(), queryNodeRepr(q.node)))
	}
	first := nodes[0]
	if len(expectType) > 0 && expectType[0] != nil && !queryIsInstance(first, expectType[0]) {
		return nil, NewWrongType(fmt.Sprintf(
			"Query value is the wrong type; expected type %s, found %s",
			txcssscalar.ScalarPyReprString(queryTypeName(expectType[0])),
			queryNodeString(first),
		))
	}
	return first, nil
}

// OnlyOne returns the only matching node (Python's only_one).
func (q *DOMQuery) OnlyOne(expectType ...reflect.Type) (any, error) {
	theOne, err := q.First(expectType...)
	if err != nil {
		return nil, err
	}
	if len(q.Nodes()) > 1 {
		return nil, NewTooManyMatches("Call to only_one resulted in more than one matched node")
	}
	return theOne, nil
}

// Last returns the last matching node (Python's last).
func (q *DOMQuery) Last(expectType ...reflect.Type) (any, error) {
	nodes := q.Nodes()
	if len(nodes) == 0 {
		return nil, NewNoMatches(fmt.Sprintf("No nodes match %s on dom%s", q.Repr(), queryNodeRepr(q.node)))
	}
	last := nodes[len(nodes)-1]
	if len(expectType) > 0 && expectType[0] != nil && !queryIsInstance(last, expectType[0]) {
		return nil, NewWrongType(fmt.Sprintf(
			"Query value is the wrong type; expected type %s, found %s",
			txcssscalar.ScalarPyReprString(queryTypeName(expectType[0])),
			queryNodeString(last),
		))
	}
	return last, nil
}

// Results returns an iterator of query results, optionally filtered by type
// (Python's results).
func (q *DOMQuery) Results(filterType ...reflect.Type) iter.Seq[any] {
	var expected reflect.Type
	if len(filterType) > 0 {
		expected = filterType[0]
	}
	return func(yield func(any) bool) {
		if q == nil {
			return
		}
		for _, node := range q.Nodes() {
			if expected != nil && !queryIsInstance(node, expected) {
				continue
			}
			if !yield(node) {
				return
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Node actions: classes
// ---------------------------------------------------------------------------

// queryConvertStringSlice converts a []string into the method's slice type.
func queryConvertStringSlice(names []string, target reflect.Type) (reflect.Value, bool) {
	if target.Kind() != reflect.Slice || target.Elem().Kind() != reflect.String {
		return reflect.Value{}, false
	}
	slice := reflect.MakeSlice(target, len(names), len(names))
	for index, name := range names {
		slice.Index(index).SetString(name)
	}
	return slice, true
}

// queryCallVariadicStrings invokes a method taking ...string with names.
func queryCallVariadicStrings(method reflect.Value, names []string) bool {
	methodType := method.Type()
	if methodType.IsVariadic() && methodType.NumIn() == 1 {
		last := methodType.In(0)
		slice, ok := queryConvertStringSlice(names, last)
		if !ok {
			return false
		}
		method.CallSlice([]reflect.Value{slice})
		return true
	}
	if methodType.NumIn() == 1 {
		param := methodType.In(0)
		switch param.Kind() {
		case reflect.Slice:
			slice, ok := queryConvertStringSlice(names, param)
			if !ok {
				return false
			}
			method.Call([]reflect.Value{slice})
			return true
		case reflect.String:
			method.Call([]reflect.Value{reflect.ValueOf(strings.Join(names, " ")).Convert(param)})
			return true
		}
	}
	if methodType.NumIn() == len(names) {
		args := make([]reflect.Value, len(names))
		for index, name := range names {
			param := methodType.In(index)
			if param.Kind() != reflect.String {
				return false
			}
			args[index] = reflect.ValueOf(name).Convert(param)
		}
		method.Call(args)
		return true
	}
	return false
}

// queryCallSetClass invokes SetClass(add, names...) if available.
func queryCallSetClass(node any, add bool, names []string) bool {
	method, ok := queryMethodValue(node, "SetClass")
	if !ok {
		return false
	}
	methodType := method.Type()
	if methodType.NumIn() < 1 || methodType.In(0).Kind() != reflect.Bool {
		return false
	}
	boolArg := reflect.ValueOf(add).Convert(methodType.In(0))
	if methodType.IsVariadic() && methodType.NumIn() == 2 {
		slice, ok := queryConvertStringSlice(names, methodType.In(1))
		if !ok {
			return false
		}
		method.CallSlice([]reflect.Value{boolArg, slice})
		return true
	}
	if methodType.NumIn() == 2 {
		param := methodType.In(1)
		if param.Kind() == reflect.Slice {
			slice, ok := queryConvertStringSlice(names, param)
			if !ok {
				return false
			}
			method.Call([]reflect.Value{boolArg, slice})
			return true
		}
	}
	if methodType.NumIn() == 1+len(names) {
		args := make([]reflect.Value, 1+len(names))
		args[0] = boolArg
		for index, name := range names {
			param := methodType.In(index + 1)
			if param.Kind() != reflect.String {
				return false
			}
			args[index+1] = reflect.ValueOf(name).Convert(param)
		}
		method.Call(args)
		return true
	}
	return false
}

// queryCallStringMethod invokes a class method such as AddClass(...string).
func queryCallStringMethod(node any, name string, names []string) bool {
	method, ok := queryMethodValue(node, name)
	if !ok {
		return false
	}
	return queryCallVariadicStrings(method, names)
}

// queryCallSetClasses invokes SetClasses with either a string or a list.
func queryCallSetClasses(node any, classesString string, names []string) bool {
	method, ok := queryMethodValue(node, "SetClasses")
	if !ok {
		return false
	}
	methodType := method.Type()
	if methodType.NumIn() == 1 {
		if methodType.IsVariadic() {
			return queryCallVariadicStrings(method, names)
		}
		param := methodType.In(0)
		switch param.Kind() {
		case reflect.String:
			method.Call([]reflect.Value{reflect.ValueOf(classesString).Convert(param)})
			return true
		case reflect.Slice:
			slice, ok := queryConvertStringSlice(names, param)
			if !ok {
				return false
			}
			method.Call([]reflect.Value{slice})
			return true
		case reflect.Interface:
			// Prefer the string form if the input was a string (i.e. names
			// joined equals the input); otherwise pass []string.
			if strings.Join(names, " ") == classesString && classesString != "" {
				method.Call([]reflect.Value{reflect.ValueOf(classesString)})
			} else {
				method.Call([]reflect.Value{reflect.ValueOf(names)})
			}
			return true
		}
	}
	return false
}

// queryClassesField returns a settable/exported Classes field on a node.
func queryClassesField(node any) (reflect.Value, bool) {
	if node == nil {
		return reflect.Value{}, false
	}
	value := reflect.ValueOf(node)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	for _, name := range []string{"Classes", "ClassList", "classNames"} {
		field := value.FieldByName(name)
		if !field.IsValid() {
			continue
		}
		switch field.Kind() {
		case reflect.Map, reflect.Slice:
			return field, true
		}
	}
	return reflect.Value{}, false
}

func queryFieldClassSet(field reflect.Value) map[string]struct{} {
	result := map[string]struct{}{}
	switch field.Kind() {
	case reflect.Map:
		if field.Type().Key().Kind() != reflect.String {
			return result
		}
		iter := field.MapRange()
		for iter.Next() {
			result[iter.Key().String()] = struct{}{}
		}
	case reflect.Slice:
		if field.Type().Elem().Kind() != reflect.String {
			return result
		}
		for index := 0; index < field.Len(); index++ {
			result[field.Index(index).String()] = struct{}{}
		}
	}
	return result
}

func queryFieldWriteClasses(field reflect.Value, classes map[string]struct{}) {
	if !field.IsValid() || !field.CanSet() {
		return
	}
	switch field.Kind() {
	case reflect.Map:
		if field.Type().Key().Kind() != reflect.String {
			return
		}
		valueType := field.Type().Elem()
		if field.IsNil() {
			field.Set(reflect.MakeMap(field.Type()))
		}
		cleared := reflect.MakeMap(field.Type())
		field.Set(cleared)
		keys := make([]string, 0, len(classes))
		for name := range classes {
			keys = append(keys, name)
		}
		sort.Strings(keys)
		for _, name := range keys {
			var value reflect.Value
			switch valueType.Kind() {
			case reflect.Bool:
				value = reflect.ValueOf(true).Convert(valueType)
			case reflect.Struct:
				value = reflect.New(valueType).Elem()
			case reflect.Interface:
				value = reflect.ValueOf(struct{}{})
			default:
				value = reflect.Zero(valueType)
			}
			field.SetMapIndex(reflect.ValueOf(name).Convert(field.Type().Key()), value)
		}
	case reflect.Slice:
		if field.Type().Elem().Kind() != reflect.String {
			return
		}
		keys := make([]string, 0, len(classes))
		for name := range classes {
			keys = append(keys, name)
		}
		sort.Strings(keys)
		slice, ok := queryConvertStringSlice(keys, field.Type())
		if ok {
			field.Set(slice)
		}
	}
}

// queryMutateClasses applies add/remove/toggle/set to a node's Classes field.
func queryMutateClasses(node any, operation string, add bool, names []string) bool {
	field, ok := queryClassesField(node)
	if !ok || !field.CanSet() {
		return false
	}
	classes := queryFieldClassSet(field)
	switch operation {
	case "set_class":
		for _, name := range names {
			if add {
				classes[name] = struct{}{}
			} else {
				delete(classes, name)
			}
		}
	case "add":
		for _, name := range names {
			classes[name] = struct{}{}
		}
	case "remove":
		for _, name := range names {
			delete(classes, name)
		}
	case "toggle":
		for _, name := range names {
			if _, exists := classes[name]; exists {
				delete(classes, name)
			} else {
				classes[name] = struct{}{}
			}
		}
	case "set":
		classes = make(map[string]struct{}, len(names))
		for _, name := range names {
			classes[name] = struct{}{}
		}
	}
	queryFieldWriteClasses(field, classes)
	return true
}

// querySetClass applies set_class to a node.
func querySetClass(node any, add bool, classNames ...string) {
	if node == nil {
		return
	}
	if queryCallSetClass(node, add, classNames) {
		return
	}
	if queryMutateClasses(node, "set_class", add, classNames) {
		return
	}
	if add {
		queryCallStringMethod(node, "AddClass", classNames)
	} else {
		queryCallStringMethod(node, "RemoveClass", classNames)
	}
}

// SetClass sets the given class names according to a condition (Python's
// set_class).
func (q *DOMQuery) SetClass(add bool, classNames ...string) *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		querySetClass(node, add, classNames...)
	}
	return q
}

// SetClasses sets the classes on nodes to exactly the given set (Python's
// set_classes). classes may be a space separated string or a []string (or any
// slice of strings).
func (q *DOMQuery) SetClasses(classes any) *DOMQuery {
	if q == nil {
		return q
	}
	var classString string
	var names []string
	switch value := classes.(type) {
	case nil:
		names = nil
	case string:
		classString = value
		names = strings.Fields(value)
	case []string:
		names = append([]string(nil), value...)
		classString = strings.Join(names, " ")
	default:
		reflected := reflect.ValueOf(classes)
		if reflected.Kind() == reflect.Slice || reflected.Kind() == reflect.Array {
			names = make([]string, 0, reflected.Len())
			valid := true
			for index := 0; index < reflected.Len(); index++ {
				item := reflected.Index(index)
				for item.Kind() == reflect.Interface && !item.IsNil() {
					item = item.Elem()
				}
				if item.Kind() != reflect.String {
					valid = false
					break
				}
				names = append(names, item.String())
			}
			if !valid {
				names = nil
			}
			classString = strings.Join(names, " ")
		}
	}
	for _, node := range q.Nodes() {
		if node == nil {
			continue
		}
		if queryCallSetClasses(node, classString, names) {
			continue
		}
		queryMutateClasses(node, "set", false, names)
	}
	return q
}

// AddClass adds the given class names to nodes (Python's add_class).
func (q *DOMQuery) AddClass(classNames ...string) *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		if node == nil {
			continue
		}
		if !queryCallStringMethod(node, "AddClass", classNames) {
			queryMutateClasses(node, "add", true, classNames)
		}
	}
	return q
}

// RemoveClass removes the given class names from nodes (Python's
// remove_class).
func (q *DOMQuery) RemoveClass(classNames ...string) *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		if node == nil {
			continue
		}
		if !queryCallStringMethod(node, "RemoveClass", classNames) {
			queryMutateClasses(node, "remove", false, classNames)
		}
	}
	return q
}

// ToggleClass toggles the given class names on matched nodes (Python's
// toggle_class).
func (q *DOMQuery) ToggleClass(classNames ...string) *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		if node == nil {
			continue
		}
		if !queryCallStringMethod(node, "ToggleClass", classNames) {
			queryMutateClasses(node, "toggle", false, classNames)
		}
	}
	return q
}

// ---------------------------------------------------------------------------
// Node actions: styles
// ---------------------------------------------------------------------------

// queryNodeInlineStyles returns the inline Styles of a node, if exposed.
func queryNodeInlineStyles(node any) *txcss.Styles {
	if node == nil {
		return nil
	}
	if provider, ok := node.(interface{ InlineStyles() *txcss.Styles }); ok {
		if styles := provider.InlineStyles(); styles != nil {
			return styles
		}
	}
	if provider, ok := node.(interface{ GetInlineStyles() *txcss.Styles }); ok {
		if styles := provider.GetInlineStyles(); styles != nil {
			return styles
		}
	}
	if provider, ok := node.(interface{ Inline() *txcss.Styles }); ok {
		if styles := provider.Inline(); styles != nil {
			return styles
		}
	}
	if renderStyles, _, ok := stylesheetNodeRenderStyles(node); ok && renderStyles != nil {
		if inline := renderStyles.Inline(); inline != nil {
			return inline
		}
	}
	value := reflect.ValueOf(node)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, name := range []string{"InlineStyles", "InlineStyle"} {
			field := value.FieldByName(name)
			if !field.IsValid() || !field.CanInterface() {
				continue
			}
			switch typed := field.Interface().(type) {
			case *txcss.Styles:
				if typed != nil {
					return typed
				}
			case txcss.Styles:
				// Avoid copying the embedded mutex.
				if field.CanAddr() {
					if pointer, ok := field.Addr().Interface().(*txcss.Styles); ok && pointer != nil {
						return pointer
					}
				}
				pointer := reflect.New(field.Type())
				pointer.Elem().Set(field)
				if styles, ok := pointer.Interface().(*txcss.Styles); ok {
					return styles
				}
				return nil
			}
		}
	}
	return nil
}

// querySetStyleProperty sets a single style property on a node's RenderStyles
// or inline styles.
func querySetStyleProperty(node any, name string, value any) error {
	if renderStyles, _, ok := stylesheetNodeRenderStyles(node); ok && renderStyles != nil {
		return renderStyles.SetStyleProperty(name, value)
	}
	if inline := queryNodeInlineStyles(node); inline != nil {
		return inline.SetStyleProperty(name, value)
	}
	if handled, err := queryCallSetStyleProperty(node, name, value); handled {
		return err
	}
	return txcsserrors.NewStyleTypeError("node does not expose styles")
}

// queryCallSetStyleProperty invokes node.SetStyleProperty(name, value) via
// reflection when the node exposes a compatible method. It reports whether
// the method was called and any error it returned.
func queryCallSetStyleProperty(node any, name string, value any) (bool, error) {
	if node == nil {
		return false, nil
	}
	method, ok := queryMethodValue(node, "SetStyleProperty")
	if !ok || method.Type().NumIn() != 2 || method.Type().NumOut() != 1 {
		return false, nil
	}
	paramName := method.Type().In(0)
	if paramName.Kind() != reflect.String {
		return false, nil
	}
	valueArg := reflect.ValueOf(value)
	paramValue := method.Type().In(1)
	if !valueArg.IsValid() || !valueArg.Type().AssignableTo(paramValue) {
		return false, nil
	}
	results := method.Call([]reflect.Value{
		reflect.ValueOf(name).Convert(paramName),
		valueArg,
	})
	if err := cssReflectError(results[0]); err != nil {
		return true, err
	}
	return true, nil
}

func cssReflectError(value reflect.Value) error {
	if !value.IsValid() {
		return nil
	}
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Pointer && value.Kind() != reflect.Interface && !value.CanInterface() {
		return nil
	}
	if value.CanInterface() {
		if err, ok := value.Interface().(error); ok && err != nil {
			return err
		}
	}
	return nil
}

// queryRefreshNode calls a node's refresh implementation.
func queryRefreshNode(node any, repaint, layout, recompose bool) {
	if node == nil {
		return
	}
	if refresher, ok := node.(interface {
		RefreshNodeFull(repaint, layout, recompose bool)
	}); ok {
		refresher.RefreshNodeFull(repaint, layout, recompose)
		return
	}
	if refresher, ok := node.(txcss.StylesRefreshNode); ok {
		refresher.RefreshNode(layout, repaint)
		return
	}
	if refresher, ok := node.(interface {
		RefreshWithOptions(repaint, layout, recompose bool)
	}); ok {
		refresher.RefreshWithOptions(repaint, layout, recompose)
		return
	}
	if method, ok := queryMethodValue(node, "RefreshNode"); ok {
		methodType := method.Type()
		if methodType.NumIn() == 2 && methodType.In(0).Kind() == reflect.Bool && methodType.In(1).Kind() == reflect.Bool {
			method.Call([]reflect.Value{
				reflect.ValueOf(layout).Convert(methodType.In(0)),
				reflect.ValueOf(repaint).Convert(methodType.In(1)),
			})
			return
		}
	}
	if method, ok := queryMethodValue(node, "Refresh"); ok {
		methodType := method.Type()
		switch {
		case methodType.NumIn() == 3 && methodType.In(0).Kind() == reflect.Bool &&
			methodType.In(1).Kind() == reflect.Bool && methodType.In(2).Kind() == reflect.Bool:
			method.Call([]reflect.Value{
				reflect.ValueOf(repaint).Convert(methodType.In(0)),
				reflect.ValueOf(layout).Convert(methodType.In(1)),
				reflect.ValueOf(recompose).Convert(methodType.In(2)),
			})
			return
		case methodType.NumIn() == 2 && methodType.In(0).Kind() == reflect.Bool && methodType.In(1).Kind() == reflect.Bool:
			method.Call([]reflect.Value{
				reflect.ValueOf(repaint).Convert(methodType.In(0)),
				reflect.ValueOf(layout).Convert(methodType.In(1)),
			})
			return
		case methodType.NumIn() == 1 && methodType.In(0).Kind() == reflect.Bool:
			method.Call([]reflect.Value{reflect.ValueOf(repaint).Convert(methodType.In(0))})
			return
		case methodType.NumIn() == 0:
			method.Call(nil)
			return
		}
	}
	txcss.StyleRefreshNode(node, layout, repaint)
}

// queryMergeInlineStyles merges parsed styles into a node's inline styles.
func queryMergeInlineStyles(node any, styles *txcss.Styles) error {
	if styles == nil {
		return nil
	}
	inline := queryNodeInlineStyles(node)
	if inline == nil {
		return txcsserrors.NewStyleTypeError("node does not expose inline styles")
	}
	inline.Merge(styles)
	return nil
}

// SetStyles sets styles on matched nodes (Python's set_styles).
//
// css is parsed as declarations (an empty string behaves like Python's
// css="", parsing no declarations and refreshing the nodes). updateStyles is
// the Go counterpart of Python's **update_styles keyword arguments; each map
// entry sets a style property on node.styles. Pass no map to only apply CSS.
func (q *DOMQuery) SetStyles(css string, updateStyles ...map[string]any) (*DOMQuery, error) {
	if q == nil {
		return q, nil
	}
	nodes := q.Nodes()
	if len(updateStyles) > 0 && updateStyles[0] != nil {
		keys := make([]string, 0, len(updateStyles[0]))
		for key := range updateStyles[0] {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, node := range nodes {
			for _, key := range keys {
				if err := querySetStyleProperty(node, key, updateStyles[0][key]); err != nil {
					return q, err
				}
			}
		}
	}

	newStyles, err := txcss.ParseDeclarations(css, txcsstypes.CSSLocation{Path: "set_styles", Variable: ""})
	if err != nil {
		return q, err
	}
	for _, node := range nodes {
		if err := queryMergeInlineStyles(node, newStyles); err != nil {
			return q, err
		}
		queryRefreshNode(node, true, true, false)
	}
	return q, nil
}

// UpdateStyles sets style properties (Python's set_styles(**update_styles)
// with css=None).
func (q *DOMQuery) UpdateStyles(updateStyles map[string]any) (*DOMQuery, error) {
	if q == nil {
		return q, nil
	}
	if updateStyles == nil {
		return q, nil
	}
	keys := make([]string, 0, len(updateStyles))
	for key := range updateStyles {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, node := range q.Nodes() {
		for _, key := range keys {
			if err := querySetStyleProperty(node, key, updateStyles[key]); err != nil {
				return q, err
			}
		}
	}
	return q, nil
}

// ---------------------------------------------------------------------------
// Node actions: refresh / focus / blur / set / remove
// ---------------------------------------------------------------------------

// DOMQueryRefreshOption configures DOMQuery.Refresh.
type DOMQueryRefreshOption func(*domQueryRefreshConfig)

type domQueryRefreshConfig struct {
	repaint   bool
	layout    bool
	recompose bool
}

// WithQueryRefreshRepaint sets whether nodes are repainted (default true).
func WithQueryRefreshRepaint(repaint bool) DOMQueryRefreshOption {
	return func(config *domQueryRefreshConfig) { config.repaint = repaint }
}

// WithQueryRefreshLayout sets whether nodes are laid out (default false).
func WithQueryRefreshLayout(layout bool) DOMQueryRefreshOption {
	return func(config *domQueryRefreshConfig) { config.layout = layout }
}

// WithQueryRefreshRecompose sets whether nodes are recomposed (default false).
func WithQueryRefreshRecompose(recompose bool) DOMQueryRefreshOption {
	return func(config *domQueryRefreshConfig) { config.recompose = recompose }
}

// Refresh refreshes matched nodes (Python's refresh).
func (q *DOMQuery) Refresh(options ...DOMQueryRefreshOption) *DOMQuery {
	config := domQueryRefreshConfig{repaint: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		queryRefreshNode(node, config.repaint, config.layout, config.recompose)
	}
	return q
}

// RefreshWith refreshes matched nodes with explicit repaint, layout and
// recompose flags.
func (q *DOMQuery) RefreshWith(repaint, layout, recompose bool) *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		queryRefreshNode(node, repaint, layout, recompose)
	}
	return q
}

// queryNodeAllowFocus calls node.AllowFocus() if available, defaulting to true.
func queryNodeAllowFocus(node any) bool {
	method, ok := queryMethodValue(node, "AllowFocus")
	if !ok {
		return true
	}
	methodType := method.Type()
	if methodType.NumIn() != 0 || methodType.NumOut() < 1 {
		return true
	}
	result := method.Call(nil)[0]
	for result.Kind() == reflect.Interface {
		if result.IsNil() {
			return false
		}
		result = result.Elem()
	}
	if result.Kind() == reflect.Bool {
		return result.Bool()
	}
	return true
}

// queryCallFocus calls node.Focus(), optionally passing scroll_visible=true.
func queryCallFocus(node any) {
	method, ok := queryMethodValue(node, "Focus")
	if !ok {
		return
	}
	methodType := method.Type()
	switch {
	case methodType.NumIn() == 0:
		method.Call(nil)
	case methodType.NumIn() == 1 && methodType.In(0).Kind() == reflect.Bool:
		method.Call([]reflect.Value{reflect.ValueOf(true).Convert(methodType.In(0))})
	}
}

// Focus focuses the first matching node that permits focus (Python's focus).
func (q *DOMQuery) Focus() *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		if node == nil {
			continue
		}
		if queryNodeAllowFocus(node) {
			queryCallFocus(node)
			break
		}
	}
	return q
}

// queryNodeScreen returns a node's screen, if exposed.
func queryNodeScreen(node any) any {
	if node == nil {
		return nil
	}
	if provider, ok := node.(txcss.StylesScreenProvider); ok {
		return provider.Screen()
	}
	if provider, ok := node.(interface{ Screen() any }); ok {
		return provider.Screen()
	}
	if method, ok := queryMethodValue(node, "Screen"); ok &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
		return txcss.CssReflectNodeValue(method.Call(nil)[0])
	}
	value := reflect.ValueOf(node)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, name := range []string{"Screen", cssQueryScreenField} {
			field := value.FieldByName(name)
			if field.IsValid() && field.CanInterface() {
				return txcss.CssReflectNodeValue(field)
			}
		}
	}
	return nil
}

// queryScreenFocused returns the focused node of a screen, if exposed.
func queryScreenFocused(screen any) any {
	if screen == nil {
		return nil
	}
	for _, name := range []string{"FocusedNode", "Focused"} {
		if method, ok := queryMethodValue(screen, name); ok &&
			method.Type().NumIn() == 0 && method.Type().NumOut() >= 1 {
			return txcss.CssReflectNodeValue(method.Call(nil)[0])
		}
	}
	value := reflect.ValueOf(screen)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, name := range []string{"Focused", "focused"} {
			field := value.FieldByName(name)
			if field.IsValid() && field.CanInterface() {
				return txcss.CssReflectNodeValue(field)
			}
		}
	}
	return nil
}

// querySameNode compares two nodes for identity/equality.
func querySameNode(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	firstValue := reflect.ValueOf(first)
	secondValue := reflect.ValueOf(second)
	if firstValue.Type() != secondValue.Type() {
		return false
	}
	if firstValue.Type().Comparable() {
		return first == second
	}
	return reflect.DeepEqual(first, second)
}

// queryScreenResetFocus resets focus on a screen, avoiding the given nodes.
func queryScreenResetFocus(screen any, focused any, avoiding []any) bool {
	for _, name := range []string{"ResetFocus", "ResetFocusAvoiding", "_reset_focus"} {
		method, ok := queryMethodValue(screen, name)
		if !ok {
			continue
		}
		methodType := method.Type()
		if methodType.NumIn() == 2 {
			firstArg := reflect.ValueOf(focused)
			paramFocused := methodType.In(0)
			if !firstArg.IsValid() || !firstArg.Type().AssignableTo(paramFocused) {
				if paramFocused.Kind() == reflect.Interface {
					firstArg = reflect.ValueOf(focused)
				} else {
					continue
				}
			}
			secondArg, ok := queryConvertNodeSlice(avoiding, methodType.In(1))
			if !ok {
				continue
			}
			method.Call([]reflect.Value{firstArg, secondArg})
			return true
		}
		if methodType.NumIn() == 1 {
			firstArg := reflect.ValueOf(focused)
			if firstArg.Type().AssignableTo(methodType.In(0)) || methodType.In(0).Kind() == reflect.Interface {
				method.Call([]reflect.Value{firstArg})
				return true
			}
		}
	}
	return false
}

// queryConvertNodeSlice converts []any to a method's slice type.
func queryConvertNodeSlice(nodes []any, target reflect.Type) (reflect.Value, bool) {
	if target.Kind() != reflect.Slice {
		return reflect.Value{}, false
	}
	slice := reflect.MakeSlice(target, len(nodes), len(nodes))
	for index, node := range nodes {
		if node == nil {
			continue
		}
		value := reflect.ValueOf(node)
		elem := target.Elem()
		if !value.Type().AssignableTo(elem) {
			return reflect.Value{}, false
		}
		slice.Index(index).Set(value)
	}
	return slice, true
}

// Blur blurs the first matching node that is focused (Python's blur).
func (q *DOMQuery) Blur() *DOMQuery {
	if q == nil {
		return q
	}
	screen := queryNodeScreen(q.node)
	if screen == nil {
		return q
	}
	focused := queryScreenFocused(screen)
	if focused == nil {
		return q
	}
	nodes := q.Nodes()
	contains := false
	for _, node := range nodes {
		if querySameNode(focused, node) {
			contains = true
			break
		}
	}
	if !contains {
		return q
	}
	if !queryScreenResetFocus(screen, focused, nodes) {
		// Best-effort fallback: call Blur() on the focused node.
		if method, ok := queryMethodValue(focused, "Blur"); ok && method.Type().NumIn() == 0 {
			method.Call(nil)
		}
	}
	return q
}

// QuerySetOptions selects common attributes to set on matched nodes
// (Python's set keyword arguments). A nil field means no change.
type QuerySetOptions struct {
	Display  *bool
	Visible  *bool
	Disabled *bool
	Loading  *bool
}

// querySetBoolAttribute sets a common attribute on a node via SetX method or
// an exported field.
func querySetBoolAttribute(node any, attribute string, value bool) {
	if node == nil {
		return
	}
	if method, ok := queryMethodValue(node, "Set"+attribute); ok {
		methodType := method.Type()
		if methodType.NumIn() == 1 && methodType.In(0).Kind() == reflect.Bool {
			method.Call([]reflect.Value{reflect.ValueOf(value).Convert(methodType.In(0))})
			return
		}
	}
	reflectValue := reflect.ValueOf(node)
	if reflectValue.Kind() == reflect.Pointer {
		if reflectValue.IsNil() {
			return
		}
		reflectValue = reflectValue.Elem()
	}
	if reflectValue.Kind() == reflect.Struct {
		field := reflectValue.FieldByName(attribute)
		if field.IsValid() && field.CanSet() && field.Kind() == reflect.Bool {
			field.SetBool(value)
		}
	}
}

// Set sets common attributes on matched nodes (Python's set).
func (q *DOMQuery) Set(options QuerySetOptions) *DOMQuery {
	if q == nil {
		return q
	}
	for _, node := range q.Nodes() {
		if options.Display != nil {
			querySetBoolAttribute(node, "Display", *options.Display)
		}
		if options.Visible != nil {
			querySetBoolAttribute(node, "Visible", *options.Visible)
		}
		if options.Disabled != nil {
			querySetBoolAttribute(node, "Disabled", *options.Disabled)
		}
		if options.Loading != nil {
			querySetBoolAttribute(node, "Loading", *options.Loading)
		}
	}
	return q
}

// queryNodeApp returns a node's app, if exposed.
func queryNodeApp(node any) any {
	if node == nil {
		return nil
	}
	for _, name := range []string{"App", "Application"} {
		if method, ok := queryMethodValue(node, name); ok &&
			method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
			if app := txcss.CssReflectNodeValue(method.Call(nil)[0]); app != nil {
				return app
			}
		}
	}
	value := reflect.ValueOf(node)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, name := range []string{"App", "app"} {
			field := value.FieldByName(name)
			if field.IsValid() && field.CanInterface() {
				if app := txcss.CssReflectNodeValue(field); app != nil {
					return app
				}
			}
		}
	}
	return nil
}

// queryCallPrune invokes a prune method on a target (an app or a node).
func queryCallPrune(target any, nodes []any, parent any) (bool, error) {
	if target == nil {
		return false, nil
	}
	for _, name := range []string{"Prune", "PruneNodes", "QueryPrune", "_prune"} {
		method, ok := queryMethodValue(target, name)
		if !ok {
			continue
		}
		methodType := method.Type()
		if methodType.IsVariadic() {
			last := methodType.In(methodType.NumIn() - 1)
			if last.Kind() == reflect.Slice && last.Elem().Kind() == reflect.Interface && methodType.NumIn() == 1 {
				slice := reflect.MakeSlice(last, len(nodes), len(nodes))
				for index, node := range nodes {
					if node != nil {
						slice.Index(index).Set(reflect.ValueOf(node))
					}
				}
				results := method.CallSlice([]reflect.Value{slice})
				return true, queryReflectResultError(results)
			}
			continue
		}
		switch methodType.NumIn() {
		case 2:
			first, okFirst := queryConvertNodeSlice(nodes, methodType.In(0))
			if !okFirst {
				// Maybe the first parameter is a single node list? Skip.
				continue
			}
			second := reflect.ValueOf(parent)
			paramParent := methodType.In(1)
			if !second.IsValid() || !second.Type().AssignableTo(paramParent) {
				second = reflect.Zero(paramParent)
			}
			results := method.Call([]reflect.Value{first, second})
			return true, queryReflectResultError(results)
		case 1:
			if first, okFirst := queryConvertNodeSlice(nodes, methodType.In(0)); okFirst {
				results := method.Call([]reflect.Value{first})
				return true, queryReflectResultError(results)
			}
		}
	}
	return false, nil
}

// queryReflectResultError extracts an error from the results of a reflected
// call, if the last result is an error.
func queryReflectResultError(results []reflect.Value) error {
	if len(results) == 0 {
		return nil
	}
	return cssReflectError(results[len(results)-1])
}

// Remove removes matched nodes from the DOM (Python's remove, which returns
// an awaitable AwaitRemove). The port performs the prune synchronously and
// returns any error. It uses the node's App (or Prune hook), falling back to
// the active app in context when using RemoveContext.
func (q *DOMQuery) Remove() error {
	if q == nil {
		return nil
	}
	nodes := q.Nodes()
	parent := q.node
	if target, ok := parent.(interface {
		PruneNodes(nodes []any, parent any) error
	}); ok {
		return target.PruneNodes(nodes, parent)
	}
	if target, ok := parent.(interface {
		Prune(nodes []any, parent any) error
	}); ok {
		return target.Prune(nodes, parent)
	}
	app := queryNodeApp(parent)
	if app != nil {
		if handled, err := queryCallPrune(app, nodes, parent); handled {
			return err
		}
	}
	if handled, err := queryCallPrune(parent, nodes, parent); handled {
		return err
	}
	return NewQueryError("unable to remove nodes: node has no app")
}

// RemoveContext removes matched nodes using the active app stored in ctx
// (Python's active_app.get()._prune(...)).
func (q *DOMQuery) RemoveContext(ctx context.Context) error {
	if q == nil {
		return nil
	}
	app, ok := txappctx.ActiveApp.Get(ctx)
	if !ok || app == nil {
		return txappctx.NewNoActiveAppError()
	}
	if handled, err := queryCallPrune(app, q.Nodes(), q.node); handled {
		return err
	}
	return NewQueryError("unable to remove nodes: app has no prune method")
}

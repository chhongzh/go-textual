package textual

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

// css_query_generics.go provides typed, generic accessors for DOMQuery.
//
// Python's query results are dynamically typed (DOMQuery.first() returns Any);
// callers either pass expect_type or isinstance-check the result. These helpers
// provide the same checks with Go generics, avoiding reflection at the call
// site:
//
//	label, err := node.QueryOneAs[*Label]("#title")
//	buttons := node.Query("Button").NodesAs[*Button]()
//	for label := range node.Query("Label").AllAs[*Label]() { ... }
//
// FirstAs/OnlyOneAs/LastAs validate the returned node against T and return a
// *WrongType error on mismatch. ResultsAs/AllAs filter to nodes of type T
// (like Results(QueryTypeOf[T]())). AtAs panics on an out-of-range index like
// At and returns *WrongType for a mismatched node.

import (
	"fmt"
	"iter"
	"reflect"
)

// queryAs converts node to T, returning a *WrongType error when it does not
// implement/equal T.
func queryAs[T any](node any, context string) (T, error) {
	var zero T
	targetType := queryTypeName(reflect.TypeFor[T]())
	if node == nil {
		return zero, NewWrongType(fmt.Sprintf(
			"%s is the wrong type; expected type %s, found None",
			context, txcssscalar.ScalarPyReprString(targetType),
		))
	}
	if value, ok := node.(T); ok {
		return value, nil
	}
	return zero, NewWrongType(fmt.Sprintf(
		"%s is the wrong type; expected type %s, found %s",
		context, txcssscalar.ScalarPyReprString(targetType), queryNodeString(node),
	))
}

// FirstAs returns the first matching node as T (Python's first with a type
// check).
func (q *DOMQuery) FirstAs[T any]() (T, error) {
	var zero T
	if q == nil {
		return zero, NewQueryError("nil DOMQuery")
	}
	node, err := q.First()
	if err != nil {
		return zero, err
	}
	return queryAs[T](node, fmt.Sprintf("Node matching %s", q.Repr()))
}

// OnlyOneAs returns the only matching node as T (Python's only_one with a
// type check).
func (q *DOMQuery) OnlyOneAs[T any]() (T, error) {
	var zero T
	if q == nil {
		return zero, NewQueryError("nil DOMQuery")
	}
	node, err := q.OnlyOne()
	if err != nil {
		return zero, err
	}
	return queryAs[T](node, fmt.Sprintf("Node matching %s", q.Repr()))
}

// LastAs returns the last matching node as T (Python's last with a type
// check).
func (q *DOMQuery) LastAs[T any]() (T, error) {
	var zero T
	if q == nil {
		return zero, NewQueryError("nil DOMQuery")
	}
	node, err := q.Last()
	if err != nil {
		return zero, err
	}
	return queryAs[T](node, fmt.Sprintf("Node matching %s", q.Repr()))
}

// ResultsAs iterates over the matched nodes of type T, equivalent to
// Results(QueryTypeOf[T]()) but yielding T values.
func (q *DOMQuery) ResultsAs[T any]() iter.Seq[T] {
	return func(yield func(T) bool) {
		if q == nil {
			return
		}
		for node := range q.Results(QueryTypeOf[T]()) {
			if value, ok := node.(T); ok {
				if !yield(value) {
					return
				}
			}
		}
	}
}

// AllAs is an alias of ResultsAs: it iterates over the matched nodes of type
// T.
func (q *DOMQuery) AllAs[T any]() iter.Seq[T] { return q.ResultsAs[T]() }

// NodesAs returns the matched nodes of type T as a slice.
func (q *DOMQuery) NodesAs[T any]() []T {
	if q == nil {
		return nil
	}
	nodes := q.Nodes()
	result := make([]T, 0, len(nodes))
	for _, node := range nodes {
		if value, ok := node.(T); ok {
			result = append(result, value)
		}
	}
	return result
}

// AtAs returns the node at index as T, supporting negative indexes. It panics
// when the index is out of range (like At) and returns *WrongType when the
// node is not a T.
func (q *DOMQuery) AtAs[T any](index int) (T, error) {
	var zero T
	node := q.At(index)
	if value, ok := node.(T); ok {
		return value, nil
	}
	return zero, NewWrongType(fmt.Sprintf(
		"Node at index %d is the wrong type; expected type %s, found %s",
		index, txcssscalar.ScalarPyReprString(queryTypeName(reflect.TypeFor[T]())), queryNodeString(node),
	))
}

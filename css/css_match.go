package css

// This file is a faithful Go port of textual/css/match.py.
//
// Selector matching operates on SelectorNodes (css_model.go). The CSS path of
// a node (Python's DOMNode.css_path_nodes, the nodes from the root down to the
// node itself) is obtained through CSSPathProvider; nodes that do not implement
// it fall back to walking their parent links.

import (
	"reflect"
)

// CSSPathProvider is implemented by DOM nodes that expose their CSS path,
// i.e. the list of nodes from the root to this node (Python's
// DOMNode.css_path_nodes).
//
//nolint:revive // legacy exported name
type CSSPathProvider interface {
	CSSPathNodes() []SelectorNode
}

// CssNodeParent returns the parent of a node, or nil (a reflection-friendly
// fallback for DOMNode.parent).
//
//nolint:revive // legacy exported name
func CssNodeParent(node any) any {
	if node == nil {
		return nil
	}
	if parent := StyleNodeParent(node); parent != nil {
		return parent
	}
	original := reflect.ValueOf(node)
	if method := original.MethodByName("Parent"); method.IsValid() &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
		result := method.Call(nil)[0]
		return CssReflectNodeValue(result)
	}
	value := original
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	if field := value.FieldByName("Parent"); field.IsValid() && field.CanInterface() {
		return CssReflectNodeValue(field)
	}
	return nil
}

// CssReflectNodeValue converts a reflection value holding a node pointer or
// interface into an ordinary interface value, returning nil for nil pointers.
//
//nolint:revive // legacy exported name
func CssReflectNodeValue(value reflect.Value) any {
	if !value.IsValid() {
		return nil
	}
	if (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) && value.IsNil() {
		return nil
	}
	if value.CanInterface() {
		return value.Interface()
	}
	return nil
}

// cssSelectorNodeSlice converts a reflected slice value into []SelectorNode.
func cssSelectorNodeSlice(value reflect.Value) ([]SelectorNode, bool) {
	if value.Kind() != reflect.Slice && value.Kind() != reflect.Array {
		return nil, false
	}
	nodes := make([]SelectorNode, 0, value.Len())
	for index := 0; index < value.Len(); index++ {
		item := CssReflectNodeValue(value.Index(index))
		selectorNode, ok := item.(SelectorNode)
		if !ok {
			return nil, false
		}
		nodes = append(nodes, selectorNode)
	}
	return nodes, true
}

// CssPathNodes returns the CSS path of a node, from the root to the node.
//
//nolint:revive // legacy exported name
func CssPathNodes(node any) []SelectorNode {
	if node == nil {
		return nil
	}
	if provider, ok := node.(CSSPathProvider); ok {
		return provider.CSSPathNodes()
	}
	if provider, ok := node.(interface{ CSSPathNodes() []any }); ok {
		items := provider.CSSPathNodes()
		nodes := make([]SelectorNode, 0, len(items))
		for _, item := range items {
			selectorNode, ok := item.(SelectorNode)
			if !ok {
				return nil
			}
			nodes = append(nodes, selectorNode)
		}
		return nodes
	}
	// Reflection fallback for methods named CSSPathNodes returning another
	// slice type (e.g. []*DOMNode).
	value := reflect.ValueOf(node)
	if method := value.MethodByName("CSSPathNodes"); method.IsValid() &&
		method.Type().NumIn() == 0 && method.Type().NumOut() == 1 {
		if nodes, ok := cssSelectorNodeSlice(method.Call(nil)[0]); ok {
			return nodes
		}
	}

	// Fall back to walking parent links.
	var reversed []SelectorNode
	current := node
	for current != nil {
		selectorNode, ok := current.(SelectorNode)
		if !ok {
			break
		}
		reversed = append(reversed, selectorNode)
		current = CssNodeParent(current)
	}
	nodes := make([]SelectorNode, len(reversed))
	for index := range reversed {
		nodes[len(reversed)-1-index] = reversed[index]
	}
	return nodes
}

// SelectorNodeSame reports whether two selector nodes refer to the same DOM
// node (Python's `path_node is node`).
func SelectorNodeSame(first, second SelectorNode) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	firstValue := reflect.ValueOf(first)
	secondValue := reflect.ValueOf(second)
	if firstValue.Type() != secondValue.Type() {
		return false
	}
	if !firstValue.Type().Comparable() {
		return false
	}
	return first == second
}

// Match reports whether a given node matches any of the given selector sets
// (Python's match).
//
// node may be any value exposing its CSS path via CSSPathProvider, or a
// SelectorNode whose parent links can be walked.
func Match(selectorSets []SelectorSet, node any) bool {
	path := CssPathNodes(node)
	for _, selectorSet := range selectorSets {
		if CheckSelectors(selectorSet.Selectors, path) {
			return true
		}
	}
	return false
}

// CheckSelectors matches a list of selectors against DOM nodes (Python's
// _check_selectors). cssPathNodes are the nodes from the root to the node being
// matched, with the node itself last.
//
// It returns true if the path matches the selectors.
func CheckSelectors(selectors []Selector, cssPathNodes []SelectorNode) bool {
	if len(cssPathNodes) == 0 {
		return false
	}
	node := cssPathNodes[len(cssPathNodes)-1]
	pathCount := len(cssPathNodes)
	selectorCount := len(selectors)

	type matchFrame struct {
		selectorIndex int
		nodeIndex     int
	}
	stack := []matchFrame{{0, 0}}

	for len(stack) > 0 {
		frame := stack[len(stack)-1]
		selectorIndex, nodeIndex := frame.selectorIndex, frame.nodeIndex
		if selectorIndex == selectorCount || nodeIndex == pathCount {
			stack = stack[:len(stack)-1]
			continue
		}
		pathNode := cssPathNodes[nodeIndex]
		selector := selectors[selectorIndex]
		if selector.Combinator != CombinatorDescendent {
			// Match the next node.
			if !selector.Check(pathNode) {
				stack = stack[:len(stack)-1]
				continue
			}
			if SelectorNodeSame(pathNode, node) && selectorIndex == selectorCount-1 {
				return true
			}
			stack[len(stack)-1] = matchFrame{selectorIndex + 1, nodeIndex + selector.Advance}
			continue
		}
		// Find a matching descendent.
		if !selector.Check(pathNode) {
			stack[len(stack)-1] = matchFrame{selectorIndex, nodeIndex + 1}
			continue
		}
		if SelectorNodeSame(pathNode, node) && selectorIndex == selectorCount-1 {
			return true
		}
		stack[len(stack)-1] = matchFrame{selectorIndex + 1, nodeIndex + selector.Advance}
		stack = append(stack, matchFrame{selectorIndex, nodeIndex + 1})
	}
	return false
}

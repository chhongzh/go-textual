package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// walk.go is a Go port of textual/walk.py.
//
// Functions for walking the DOM. For most purposes you would be better off
// using query, which uses these functions internally.

import (
	"iter"
	"reflect"
	"sort"
)

// walkFilter matches values against an optional type filter.
type walkFilter struct {
	typ reflect.Type
	fn  func(any) bool
}

// newWalkFilter converts a filter argument into a walkFilter.
//
// filterType may be nil (no filter), a reflect.Type, an exemplar value whose
// type is used, or a func(any) bool predicate.
func newWalkFilter(filterType any) walkFilter {
	if filterType == nil {
		return walkFilter{}
	}
	if typ, ok := filterType.(reflect.Type); ok {
		return walkFilter{typ: typ}
	}
	if fn, ok := filterType.(func(any) bool); ok {
		return walkFilter{fn: fn}
	}
	return walkFilter{typ: reflect.TypeOf(filterType)}
}

// match reports whether value passes the filter.
func (f walkFilter) match(value any) bool {
	if f.fn != nil {
		return f.fn(value)
	}
	if f.typ == nil {
		return true
	}
	if domNodeOf(value) != nil {
		return domNodeIsInstance(value, f.typ)
	}
	if value == nil {
		return false
	}
	valueType := reflect.TypeOf(value)
	if f.typ.Kind() == reflect.Interface {
		return valueType.Implements(f.typ)
	}
	return valueType.AssignableTo(f.typ) || domDerefType(valueType) == domNormalizeType(f.typ)
}

// walkWithRoot resolves the optional with_root argument (default true).
func walkWithRoot(withRoot []bool) bool {
	if len(withRoot) == 0 {
		return true
	}
	return withRoot[0]
}

// WalkDepthFirst walks the tree depth first (parents first). It is a port of
// textual.walk.walk_depth_first.
//
// root is a DOMNode (or wrapper embedding one). filterType is an optional
// reflect.Type (or exemplar value, or func(any) bool predicate) to filter
// results, or nil for no filter. withRoot controls whether the root is
// included in the walk (default true).
func WalkDepthFirst(root any, filterType any, withRoot ...bool) iter.Seq[any] {
	includeRoot := walkWithRoot(withRoot)
	filter := newWalkFilter(filterType)
	return func(yield func(any) bool) {
		rootNode := domNodeOf(root)
		if rootNode == nil {
			return
		}
		rootOuter := domOuterOf(rootNode)
		if filterType == nil {
			if includeRoot {
				if !yield(rootOuter) {
					return
				}
			}
		} else if includeRoot && filter.match(rootOuter) {
			if !yield(rootOuter) {
				return
			}
		}

		type frame struct {
			children []any
			index    int
		}
		var stack []frame
		pushChildren := func(node *DOMNode) {
			if node == nil || node.nodes == nil {
				return
			}
			if children := node.nodes.Values(); len(children) > 0 {
				stack = append(stack, frame{children: children})
			}
		}
		pushChildren(rootNode)
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.index >= len(top.children) {
				stack = stack[:len(stack)-1]
				continue
			}
			node := top.children[top.index]
			top.index++
			if filter.match(node) {
				if !yield(node) {
					return
				}
			}
			if childNode := domNodeOf(node); childNode != nil {
				pushChildren(childNode)
			}
		}
	}
}

// WalkBreadthFirst walks the tree breadth first (children first). It is a
// port of textual.walk.walk_breadth_first.
//
// root is a DOMNode (or wrapper embedding one). filterType is an optional
// reflect.Type (or exemplar value, or func(any) bool predicate) to filter
// results, or nil for no filter. withRoot controls whether the root is
// included in the walk (default true).
func WalkBreadthFirst(root any, filterType any, withRoot ...bool) iter.Seq[any] {
	includeRoot := walkWithRoot(withRoot)
	filter := newWalkFilter(filterType)
	if filterType == nil {
		// Python defaults to checking DOMNode when no filter type given.
		filter = walkFilter{typ: reflect.TypeOf(&DOMNode{})}
	}
	return func(yield func(any) bool) {
		rootNode := domNodeOf(root)
		if rootNode == nil {
			return
		}
		rootOuter := domOuterOf(rootNode)
		if includeRoot && filter.match(rootOuter) {
			if !yield(rootOuter) {
				return
			}
		}
		var queue []any
		appendChildren := func(node *DOMNode) {
			if node == nil || node.nodes == nil {
				return
			}
			queue = append(queue, node.nodes.Values()...)
		}
		appendChildren(rootNode)
		for len(queue) > 0 {
			node := queue[0]
			queue = queue[1:]
			if filter.match(node) {
				if !yield(node) {
					return
				}
			}
			if childNode := domNodeOf(node); childNode != nil {
				appendChildren(childNode)
			}
		}
	}
}

// WalkBreadthSearchID walks breadth first searching for a node with a given
// id (a port of textual.walk.walk_breadth_search_id). It returns the node or
// nil if none found.
func WalkBreadthSearchID(root any, nodeID string, withRoot ...bool) any {
	rootNode := domNodeOf(root)
	if rootNode == nil {
		return nil
	}
	return domWalkBreadthSearchID(rootNode, nodeID, walkWithRoot(withRoot))
}

// WalkSelectableWidgets walks the tree depth first in select order (top to
// bottom, then left to right). It is a port of
// textual.walk.walk_selectable_widgets.
//
// root is the root widget. bounds defines the selection bounds. containers is
// the set of container widgets that require a bounds check.
func WalkSelectableWidgets(root any, bounds txgeom.Shape, containers map[*DOMNode]struct{}) iter.Seq[any] {
	return func(yield func(any) bool) {
		if root == nil {
			return
		}
		getChildren := func(node any) []any {
			// displayed_and_visible_children sorted by _selection_order
			var displayed []any
			if nodeDom := domNodeOf(node); nodeDom != nil {
				displayed = nodeDom.DisplayedAndVisibleChildren()
			} else {
				displayed = walkChildrenOf(node)
			}
			children := make([]any, 0, len(displayed))
			for _, child := range displayed {
				if child != nil {
					children = append(children, child)
				}
			}
			sort.SliceStable(children, func(left, right int) bool {
				return walkSelectionLess(walkSelectionOrder(children[left]), walkSelectionOrder(children[right]))
			})
			if nodeDom := domNodeOf(node); nodeDom != nil {
				if _, isContainer := containers[nodeDom]; isContainer {
					filtered := children[:0]
					for _, child := range children {
						if region, ok := walkContentRegion(child); ok && bounds.Overlaps(region) {
							filtered = append(filtered, child)
						}
					}
					children = filtered
				}
			} else if containers != nil {
				// Containers passed as interface values perhaps; match by equality.
				for container := range containers {
					if walkNodesEqual(node, container) {
						filtered := children[:0]
						for _, child := range children {
							if region, ok := walkContentRegion(child); ok && bounds.Overlaps(region) {
								filtered = append(filtered, child)
							}
						}
						children = filtered
						break
					}
				}
			}
			return children
		}

		type frame struct {
			nodes []any
			index int
		}
		stack := []frame{{nodes: []any{root}}}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.index >= len(top.nodes) {
				stack = stack[:len(stack)-1]
				continue
			}
			node := top.nodes[top.index]
			top.index++
			if !walkIsContainer(node) && walkAllowSelect(node) {
				if !yield(node) {
					return
				}
			}
			if children := getChildren(node); len(children) > 0 {
				stack = append(stack, frame{nodes: children})
			}
		}
	}
}

// walkSelectableNode is implemented by nodes that can be walked by
// WalkSelectableWidgets. *Widget implements it.
type walkSelectableNode interface {
	IsContainer() bool
	AllowSelect() bool
	ContentRegion() txgeom.Region
}

// walkSelectionOrdered is implemented by nodes sorted in selection order
// (top to bottom, then left to right). The pair is (y, x).
type walkSelectionOrdered interface {
	SelectionOrder() [2]int
}

// walkSelectionOrderInt is implemented by test or adapter nodes that expose a
// single scalar selection order. The value is treated as the y coordinate.
type walkSelectionOrderInt interface {
	SelectionOrder() int
}

// walkChildrenOf returns the displayed and visible children of a node.
func walkChildrenOf(node any) []any {
	if provider, ok := node.(interface{ DisplayedAndVisibleChildren() []any }); ok {
		return provider.DisplayedAndVisibleChildren()
	}
	if provider, ok := node.(interface{ Children() []any }); ok {
		return provider.Children()
	}
	return nil
}

// walkSelectionOrder returns the node's selection order key, or the zero pair
// when the node does not expose one.
func walkSelectionOrder(node any) [2]int {
	switch typed := node.(type) {
	case walkSelectionOrdered:
		return typed.SelectionOrder()
	case walkSelectionOrderInt:
		return [2]int{typed.SelectionOrder(), 0}
	}
	return [2]int{}
}

// walkSelectionLess reports whether a sorts before b in (y, x) order.
func walkSelectionLess(a, b [2]int) bool {
	if a[0] != b[0] {
		return a[0] < b[0]
	}
	return a[1] < b[1]
}

// walkIsContainer reports whether a node is a container (Python is_container).
func walkIsContainer(node any) bool {
	if provider, ok := node.(interface{ IsContainer() bool }); ok {
		return provider.IsContainer()
	}
	return false
}

// walkAllowSelect reports whether a node may be selected (Python allow_select).
func walkAllowSelect(node any) bool {
	if provider, ok := node.(interface{ AllowSelect() bool }); ok {
		return provider.AllowSelect()
	}
	return true
}

// walkContentRegion returns a node's content region.
func walkContentRegion(node any) (txgeom.Region, bool) {
	if provider, ok := node.(interface{ ContentRegion() txgeom.Region }); ok {
		return provider.ContentRegion(), true
	}
	return txgeom.Region{}, false
}

// walkNodesEqual reports whether two node values refer to the same DOM node.
func walkNodesEqual(left, right any) bool {
	if left == nil || right == nil {
		return left == right
	}
	leftNode := domNodeOf(left)
	rightNode := domNodeOf(right)
	if leftNode != nil && rightNode != nil {
		return leftNode == rightNode
	}
	return reflect.DeepEqual(left, right)
}

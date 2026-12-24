package textual

import (
	"fmt"
	"iter"
	"slices"
	"sync"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// This file is a faithful Go port of textual/_node_list.py.
//
// NodeList is generic over the node type T. The Python implementation reads
// the `id`, `display`, `visible` and `sort_order` attributes of each Widget
// and walks `parent` links to invalidate ancestor caches. Because the Widget
// / DOMNode port is a separate file, those accessors are supplied through
// NodeListAccessors (all optional: absent ID means the node is not indexed by
// ID, absent Display/Visible means true, absent SortOrder means 0, and
// OnUpdated is how the owning node propagates update counts to ancestors).
//
// As in Python, `append`, `insert`, `remove`, `clear`, `sort` and `get_by_id`
// are implemented as exported methods (Append, Insert, Remove, Clear, Sort,
// SortFunc, GetByID, ...).

// DuplicateIDs is returned when attempting to add a node with an ID that
// already exists in the list (Python's DuplicateIds).
type DuplicateIDs struct {
	// WidgetID is the duplicated ID.
	WidgetID string
	// Existing is the node already registered with that ID.
	Existing any
}

// DuplicateIds is an alias for DuplicateIDs using the Python class spelling.
type DuplicateIds = DuplicateIDs //nolint:revive // exported alias preserves Python's DuplicateIds spelling

// Error implements the error interface.
func (e *DuplicateIDs) Error() string {
	return fmt.Sprintf(
		"Tried to insert a widget with ID %s, but a widget already exists with that ID (%v); ensure all child widgets have a unique ID.",
		pyRepr(e.WidgetID), e.Existing,
	)
}

// ChildrenReadOnlyMessage is the message of the ReadOnlyError raised when
// trying to mutate the children view through a list-like method.
const ChildrenReadOnlyMessage = "Widget.children is read-only: use Widget.mount(...) or Widget.remove(...) to add or remove widgets"

// ReadOnlyError is raised if you try to mutate the list.
//
// Python raises this from NodeList.__getattr__ when accessing list-mutating
// attribute names; Go has no attribute hooks, so this error type is provided
// for API parity and use by callers that need it.
type ReadOnlyError struct {
	Message string
}

// NewReadOnlyError creates a ReadOnlyError.
func NewReadOnlyError(message ...string) *ReadOnlyError {
	if len(message) == 0 {
		return &ReadOnlyError{Message: ChildrenReadOnlyMessage}
	}
	return &ReadOnlyError{Message: message[0]}
}

// Error implements the error interface.
func (e *ReadOnlyError) Error() string { return e.Message }

// NodeListAccessors provides NodeList with access to the properties of its
// node type. Zero-valued function fields have the following defaults: no ID
// (ID returns ("", false)), Display true, Visible true, SortOrder 0, and no
// OnUpdated callback.
type NodeListAccessors[T comparable] struct {
	// ID returns the node's ID and whether it has one.
	ID func(T) (string, bool)
	// Display reports whether the node is displayed (Python's widget.display).
	Display func(T) bool
	// Visible reports whether the node is visible (Python's widget.visible).
	Visible func(T) bool
	// SortOrder returns the sort key used by Sort (Python's
	// widget.sort_order).
	SortOrder func(T) int
	// OnUpdated, when set, is invoked after the NodeList's update counter has
	// been incremented. The owner can use it to increment the update counters
	// of ancestor node lists, as NodeList.updated does in Python.
	OnUpdated func()
}

func (a NodeListAccessors[T]) nodeID(node T) (string, bool) {
	if a.ID == nil {
		return "", false
	}
	return a.ID(node)
}

func (a NodeListAccessors[T]) isDisplayed(node T) bool {
	if a.Display == nil {
		return true
	}
	return a.Display(node)
}

func (a NodeListAccessors[T]) isVisible(node T) bool {
	if a.Visible == nil {
		return true
	}
	return a.Visible(node)
}

func (a NodeListAccessors[T]) sortOrder(node T) int {
	if a.SortOrder == nil {
		return 0
	}
	return a.SortOrder(node)
}

// NodeList is a container for widgets that forms one level of hierarchy.
//
// Although named a list, widgets may appear only once, making them more like
// a set.
type NodeList[T comparable] struct {
	// mu guards the list, its maps and caches. Widgets run on independent
	// message pump goroutines, so nodes may be removed concurrently while the
	// parent list is read.
	mu sync.RWMutex

	accessors NodeListAccessors[T]

	// nodes are the nodes in the list.
	nodes []T
	// nodesSet mirrors Python's set of nodes.
	nodesSet map[T]struct{}
	// displayedNodes caches nodes where display == true.
	displayedNodes       []T
	displayedNodesUpdate int
	// displayedVisibleNodesUpdate mirrors Python's _displayed_visible_nodes
	// cache marker (which upstream never actually updates; see
	// DisplayedAndVisible).
	displayedVisibleNodesUpdate int

	// nodesByID caches nodes by their IDs for quick lookup.
	nodesByID map[string]T

	// updates increments when the list is updated (used for caching).
	updates int
}

// NewNodeList initialises a node list.
//
// An optional NodeListAccessors may be supplied to describe how to read node
// IDs, display/visibility flags and sort order from T.
func NewNodeList[T comparable](accessors ...NodeListAccessors[T]) *NodeList[T] {
	var resolved NodeListAccessors[T]
	if len(accessors) > 0 {
		resolved = accessors[0]
	}
	return &NodeList[T]{
		accessors:                   resolved,
		nodesSet:                    make(map[T]struct{}),
		displayedNodesUpdate:        -1,
		displayedVisibleNodesUpdate: -1,
		nodesByID:                   make(map[string]T),
	}
}

// ensure initialises maps in a zero-value NodeList.
func (l *NodeList[T]) ensure() {
	if l.nodesSet == nil {
		l.nodesSet = make(map[T]struct{})
	}
	if l.nodesByID == nil {
		l.nodesByID = make(map[string]T)
	}
}

// Len returns the number of nodes in the list.
func (l *NodeList[T]) Len() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.nodes)
}

// LenHint returns the length hint (Python's __length_hint__).
func (l *NodeList[T]) LenHint() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.nodes)
}

// IsEmpty reports whether the list contains no nodes.
func (l *NodeList[T]) IsEmpty() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.nodes) == 0
}

// Updated marks the nodes as having been updated.
//
// The OnUpdated hook (if any) is invoked after the local update counter has
// been incremented.
func (l *NodeList[T]) Updated() {
	l.mu.Lock()
	l.updates++
	notify := l.accessors.OnUpdated
	l.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// Updates returns the list's update counter (Python's _updates, used as a
// cache key by the DOM).
func (l *NodeList[T]) Updates() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.updates
}

// Sort sorts nodes by their sort order (ascending, or descending when reverse
// is true).
func (l *NodeList[T]) Sort(reverse bool) {
	order := l.accessors.sortOrder
	l.sortCompare(func(a, b T) int {
		left, right := order(a), order(b)
		switch {
		case left < right:
			return -1
		case left > right:
			return 1
		default:
			return 0
		}
	}, reverse)
}

// SortFunc sorts nodes using a comparison function (equivalent to Python's
// _sort(key=...) composed with a comparison function). A nil compare sorts by
// sort order via Sort.
func (l *NodeList[T]) SortFunc(compare func(a, b T) int, reverse bool) {
	if compare == nil {
		l.Sort(reverse)
		return
	}
	l.sortCompare(compare, reverse)
}

// sortCompare performs a stable sort with the given comparison function.
func (l *NodeList[T]) sortCompare(compare func(a, b T) int, reverse bool) {
	if reverse {
		original := compare
		compare = func(a, b T) int { return original(b, a) }
	}
	l.mu.Lock()
	slices.SortStableFunc(l.nodes, compare)
	l.updates++
	notify := l.accessors.OnUpdated
	l.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// Index returns the index of the given node, or -1 if it is not in the list.
//
// Optional bounds mirror Python's Sequence.index(start=0, stop=maxsize):
// pass zero, one (start) or two (start, stop) values. Python raises
// ValueError when the widget is not found; the Go-idiomatic -1 is returned.
func (l *NodeList[T]) Index(widget T, bounds ...int) int {
	if len(bounds) > 2 {
		panic("Index accepts at most start and stop bounds")
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	length := len(l.nodes)
	start, stop := 0, length
	if len(bounds) > 0 {
		start = txpycompat.NormalizeSliceBound(bounds[0], length)
	}
	if len(bounds) > 1 {
		stop = txpycompat.NormalizeSliceBound(bounds[1], length)
	}
	for index := start; index < stop; index++ {
		if l.nodes[index] == widget {
			return index
		}
	}
	return -1
}

// GetByID gets the node for the given widgetID, or (zero, false) if there
// are no matches in this list (Python's _get_by_id).
func (l *NodeList[T]) GetByID(widgetID string) (T, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	node, ok := l.nodesByID[widgetID]
	return node, ok
}

// ensureUniqueID ensures a new widget ID would be unique.
func (l *NodeList[T]) ensureUniqueID(widgetID string) error {
	if existing, ok := l.nodesByID[widgetID]; ok {
		return &DuplicateIDs{WidgetID: widgetID, Existing: existing}
	}
	return nil
}

// Append appends a node (Python's _append).
//
// Appending a node that is already present is a no-op. If the node has an ID
// that is already used, a *DuplicateIDs error is returned; as in Python the
// node has already been appended at that point and remains in the list.
func (l *NodeList[T]) Append(widget T) error {
	l.mu.Lock()
	l.ensure()
	if _, exists := l.nodesSet[widget]; exists {
		l.mu.Unlock()
		return nil
	}
	l.nodes = append(l.nodes, widget)
	l.nodesSet[widget] = struct{}{}
	if widgetID, hasID := l.accessors.nodeID(widget); hasID {
		if err := l.ensureUniqueID(widgetID); err != nil {
			l.mu.Unlock()
			return err
		}
		l.nodesByID[widgetID] = widget
	}
	l.updates++
	notify := l.accessors.OnUpdated
	l.mu.Unlock()
	if notify != nil {
		notify()
	}
	return nil
}

// Insert inserts a node at index (Python's _insert).
//
// The index follows Python's list.insert semantics (negative indexes count
// from the end and out-of-range indexes clamp). Inserting a node that is
// already present is a no-op. On a duplicate ID the node remains inserted
// and a *DuplicateIDs error is returned, matching Python.
func (l *NodeList[T]) Insert(index int, widget T) error {
	l.mu.Lock()
	l.ensure()
	if _, exists := l.nodesSet[widget]; exists {
		l.mu.Unlock()
		return nil
	}
	length := len(l.nodes)
	if index < 0 {
		index += length
		if index < 0 {
			index = 0
		}
	} else if index > length {
		index = length
	}
	l.nodes = append(l.nodes, widget)
	copy(l.nodes[index+1:], l.nodes[index:])
	l.nodes[index] = widget
	l.nodesSet[widget] = struct{}{}
	if widgetID, hasID := l.accessors.nodeID(widget); hasID {
		if err := l.ensureUniqueID(widgetID); err != nil {
			l.mu.Unlock()
			return err
		}
		l.nodesByID[widgetID] = widget
	}
	l.updates++
	notify := l.accessors.OnUpdated
	l.mu.Unlock()
	if notify != nil {
		notify()
	}
	return nil
}

// Remove removes a widget from the list. Removing a widget not in the list is
// a null-op.
func (l *NodeList[T]) Remove(widget T) {
	l.mu.Lock()
	if _, exists := l.nodesSet[widget]; !exists {
		l.mu.Unlock()
		return
	}
	for index, candidate := range l.nodes {
		if candidate == widget {
			l.nodes = append(l.nodes[:index], l.nodes[index+1:]...)
			break
		}
	}
	delete(l.nodesSet, widget)
	if widgetID, hasID := l.accessors.nodeID(widget); hasID {
		delete(l.nodesByID, widgetID)
	}
	l.updates++
	notify := l.accessors.OnUpdated
	l.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// Clear clears the node list.
func (l *NodeList[T]) Clear() {
	l.mu.Lock()
	changed := len(l.nodes) > 0
	if changed {
		l.nodes = nil
		clear(l.nodesSet)
		clear(l.nodesByID)
		l.updates++
	}
	notify := l.accessors.OnUpdated
	l.mu.Unlock()
	if changed && notify != nil {
		notify()
	}
}

// All returns an iterator over the nodes (Python's __iter__).
func (l *NodeList[T]) All() iter.Seq[T] {
	nodes := l.Values()
	return func(yield func(T) bool) {
		for _, node := range nodes {
			if !yield(node) {
				return
			}
		}
	}
}

// Reverse returns an iterator over the nodes in reverse order (Python's
// __reversed__).
func (l *NodeList[T]) Reverse() iter.Seq[T] {
	nodes := l.Values()
	return func(yield func(T) bool) {
		for index := len(nodes) - 1; index >= 0; index-- {
			if !yield(nodes[index]) {
				return
			}
		}
	}
}

// Values returns a copy of the nodes in list order (Python's list(nodes)).
func (l *NodeList[T]) Values() []T {
	l.mu.RLock()
	defer l.mu.RUnlock()
	result := make([]T, len(l.nodes))
	copy(result, l.nodes)
	return result
}

// At returns the node at index, supporting negative indexes.
//
// It panics if index is out of range, mirroring Python's IndexError.
func (l *NodeList[T]) At(index int) T {
	l.mu.RLock()
	defer l.mu.RUnlock()
	original := index
	if index < 0 {
		index += len(l.nodes)
	}
	if index < 0 || index >= len(l.nodes) {
		panic(fmt.Sprintf("NodeList index out of range: %d", original))
	}
	return l.nodes[index]
}

// Slice returns a copy of the nodes from start (inclusive) to stop
// (exclusive) using Python slice semantics.
func (l *NodeList[T]) Slice(start int, stop int) []T {
	l.mu.RLock()
	defer l.mu.RUnlock()
	length := len(l.nodes)
	start = txpycompat.NormalizeSliceBound(start, length)
	stop = txpycompat.NormalizeSliceBound(stop, length)
	if stop < start {
		stop = start
	}
	result := make([]T, stop-start)
	copy(result, l.nodes[start:stop])
	return result
}

// Contains reports whether the widget is in the node list.
func (l *NodeList[T]) Contains(widget T) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, ok := l.nodesSet[widget]
	return ok
}

// Displayed returns just the nodes where display == true.
//
// The result is cached until the list's update counter changes. As in Python
// the cached slice itself is returned.
func (l *NodeList[T]) Displayed() []T {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.displayedLocked()
}

// displayedLocked implements Displayed; the caller must hold l.mu.
func (l *NodeList[T]) displayedLocked() []T {
	if l.displayedNodesUpdate != l.updates {
		l.displayedNodesUpdate = l.updates
		l.displayedNodes = l.filterDisplayed()
	}
	return l.displayedNodes
}

// filterDisplayed builds the displayed-nodes list.
func (l *NodeList[T]) filterDisplayed() []T {
	result := make([]T, 0, len(l.nodes))
	for _, node := range l.nodes {
		if l.accessors.isDisplayed(node) {
			result = append(result, node)
		}
	}
	return result
}

// DisplayedAndVisible returns nodes with both display == true and
// visible == true.
//
// NOTE: this reproduces an upstream Python bug verbatim: the result is
// stored into the `_displayed_nodes` cache (and `_displayed_visible_nodes`
// is never updated), so calling this method overwrites the cache used by
// Displayed. This is intentional, to keep rendering behaviour identical to
// Python Textual.
func (l *NodeList[T]) DisplayedAndVisible() []T {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.displayedVisibleNodesUpdate != l.updates {
		visible := l.accessors.isVisible
		displayed := l.displayedLocked()
		result := make([]T, 0, len(displayed))
		for _, node := range displayed {
			if visible(node) {
				result = append(result, node)
			}
		}
		l.displayedNodes = result
		l.displayedNodesUpdate = l.updates
	}
	return l.displayedNodes
}

// DisplayedReverse returns an iterator over the nodes where display == true,
// in reverse order (Python's displayed_reverse property).
func (l *NodeList[T]) DisplayedReverse() iter.Seq[T] {
	nodes := l.Values()
	return func(yield func(T) bool) {
		for index := len(nodes) - 1; index >= 0; index-- {
			node := nodes[index]
			if l.accessors.isDisplayed(node) {
				if !yield(node) {
					return
				}
			}
		}
	}
}

// String returns the rich repr of the node list.
func (l *NodeList[T]) String() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return fmt.Sprintf("<NodeList %v>", l.nodes)
}

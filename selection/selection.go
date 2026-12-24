package selection

import (
	"math"
	"reflect"
	"strings"
	"unicode/utf8"

	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// selection.go is a faithful Go port of textual/selection.py.
//
// It defines Selection (a selected range of lines), SELECT_ALL and the
// SelectStart / SelectEnd / SelectState structures used while dragging a text
// selection with the mouse.
//
// Widgets are not yet available as a concrete Go type when this module is
// compiled, so the widget references in SelectStart, SelectEnd and SelectState
// are `any`. Widget attributes (region, scroll_offset, is_attached, ...) are
// read through small reflection helpers which accept both Go methods (e.g.
// Region() Region) and exported fields (e.g. Region Region).

// Selection is a selected range of lines (Python's Selection NamedTuple).
//
// Start and End are character offsets within the text; nil means "start of
// text" / "end of text" respectively (Python's None).
type Selection struct {
	// Start is the start offset, or nil.
	Start *txgeom.Offset
	// End is the end offset, or nil.
	End *txgeom.Offset
}

// NewSelection creates a Selection from optional start and end offsets.
func NewSelection(start, end *txgeom.Offset) Selection {
	return Selection{Start: start, End: end}
}

// SelectionFromOffsets creates a selection from two offsets, ordered so that
// the first comes before the second (Python's Selection.from_offsets).
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionFromOffsets(offset1, offset2 txgeom.Offset) Selection {
	first, second := offset1, offset2
	if selectionOffsetLess(second, first) {
		first, second = second, first
	}
	start := first
	end := second
	return Selection{Start: &start, End: &end}
}

// SelectAll selects everything: a selection with no start or end
// (Python's SELECT_ALL).
var SelectAll = Selection{}

// selectionOffsetLess compares offsets in (y, x) order (Python's
// `offset.transpose` tuple comparison).
func selectionOffsetLess(a, b txgeom.Offset) bool {
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.X < b.X
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionOffsetLessEqual(a, b txgeom.Offset) bool {
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.X <= b.X
}

// SelectionSplitLines splits text on Python's line boundaries, discarding the
// line endings (Python's str.splitlines()).
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionSplitLines(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if !txcsstokenizer.CssIsPyLineBoundary(r) {
			i += size
			continue
		}
		end := i + size
		if r == '\r' && end < len(text) && text[end] == '\n' {
			end++
		}
		lines = append(lines, text[start:i])
		start = end
		i = end
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

// SelectionRuneSlice implements Python string slicing s[start:end] on runes.
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionRuneSlice(s string, start, end int) string {
	runes := []rune(s)
	n := len(runes)
	if start < 0 {
		start += n
		if start < 0 {
			start = 0
		}
	}
	if end < 0 {
		end += n
		if end < 0 {
			end = 0
		}
	}
	if start > n {
		start = n
	}
	if end > n {
		end = n
	}
	if end < start {
		return ""
	}
	return string(runes[start:end])
}

// Extract extracts the selection from text (Python's Selection.extract).
//
// text is the raw text pulled from a widget. The returned text joins selected
// lines with "\n".
func (s Selection) Extract(text string) string {
	lines := SelectionSplitLines(text)
	if len(lines) == 0 {
		return ""
	}
	var startLineIndex, startOffset int
	if s.Start == nil {
		startLineIndex = 0
		startOffset = 0
	} else {
		startLineIndex, startOffset = s.Start.Y, s.Start.X
	}
	var endLine, endOffset int
	if s.End == nil {
		endLine = len(lines)
		endOffset = utf8.RuneCountInString(lines[len(lines)-1])
	} else {
		endLine, endOffset = s.End.Y, s.End.X
	}
	if endLine > len(lines) {
		endLine = len(lines)
	}

	if startLineIndex == endLine {
		if startLineIndex < 0 || startLineIndex >= len(lines) {
			return ""
		}
		return SelectionRuneSlice(lines[startLineIndex], startOffset, endOffset)
	}

	var selection []string
	selStart := startLineIndex
	if selStart < 0 {
		selStart = 0
	}
	if selStart > len(lines) {
		selStart = len(lines)
	}
	selEnd := endLine + 1
	if selEnd < 0 {
		selEnd = 0
	}
	if selEnd > len(lines) {
		selEnd = len(lines)
	}
	if selEnd < selStart {
		selEnd = selStart
	}
	selectedLines := lines[selStart:selEnd]
	if len(selectedLines) >= 2 {
		firstLine := selectedLines[0]
		midLines := selectedLines[1 : len(selectedLines)-1]
		lastLine := selectedLines[len(selectedLines)-1]
		selection = append(selection, SelectionRuneSlice(firstLine, startOffset, utf8.RuneCountInString(firstLine)))
		selection = append(selection, midLines...)
		selection = append(selection, SelectionRuneSlice(lastLine, 0, endOffset))
	} else if startLineIndex >= 0 && startLineIndex < len(lines) {
		selection = append(selection, SelectionRuneSlice(lines[startLineIndex], startOffset, endOffset))
	}
	return strings.Join(selection, "\n")
}

// GetSpan gets the selected span in a given line (Python's Selection.get_span).
//
// ok is false when there is no selection on the line (Python's None). A span
// ending at -1 extends to the end of the line.
func (s Selection) GetSpan(y int) (start, end int, ok bool) {
	if s.Start == nil && s.End == nil {
		// Selection covers everything.
		return 0, -1, true
	}
	if s.Start != nil && s.End != nil {
		if y < s.Start.Y || y > s.End.Y {
			return 0, 0, false
		}
		if y == s.Start.Y && s.Start.Y == s.End.Y {
			return s.Start.X, s.End.X, true
		}
		if y == s.End.Y {
			return 0, s.End.X, true
		}
		if y == s.Start.Y {
			return s.Start.X, -1, true
		}
		return 0, -1, true
	}
	if s.Start == nil && s.End != nil {
		if y == s.End.Y {
			return 0, s.End.X, true
		}
		if y > s.End.Y {
			return 0, 0, false
		}
		return 0, -1, true
	}
	if s.End == nil && s.Start != nil {
		if y == s.Start.Y {
			return s.Start.X, -1, true
		}
		if y > s.Start.Y {
			return 0, -1, true
		}
		return 0, 0, false
	}
	return 0, -1, true
}

// ---------------------------------------------------------------------------
// Selection state (mouse drag)
// ---------------------------------------------------------------------------

// SelectStart describes the start of a select (Python's SelectStart).
type SelectStart struct {
	// Container is the container under the cursor.
	Container any
	// ContainerPointerDelta is the delta between the initial container offset
	// and the pointer.
	ContainerPointerDelta txgeom.Offset
	// ContainerInitialOffset is the initial offset of the container.
	ContainerInitialOffset txgeom.Offset
	// ContainerInitialScrollOffset is the initial scroll offset of the
	// container.
	ContainerInitialScrollOffset txgeom.Offset
	// ContentWidget is the content widget under the pointer (if any).
	ContentWidget any
	// ContentOffset is the content offset of the widget under the pointer.
	ContentOffset *txgeom.Offset
}

// PointerStartOffset returns the pointer start offset adjusted for scroll
// (Python's SelectStart.pointer_start_offset).
func (s SelectStart) PointerStartOffset() txgeom.Offset {
	region, _ := SelectionGetRegion(s.Container, "Region")
	scrollOffset, _ := SelectionGetOffset(s.Container, "ScrollOffset")
	return region.Offset().
		Add(s.ContainerPointerDelta).
		Add(scrollOffset.Sub(s.ContainerInitialScrollOffset))
}

// SelectEnd describes the end of a select (Python's SelectEnd).
type SelectEnd struct {
	// Container is the container widget under the pointer.
	Container any
	// ContentWidget is the content widget under the pointer (if any).
	ContentWidget any
	// ContentOffset is the content offset of the widget under the pointer.
	ContentOffset *txgeom.Offset
}

// SelectState describes the current select state (Python's SelectState).
type SelectState struct {
	// ScreenOffset is the current mouse position, in screen space.
	ScreenOffset txgeom.Offset
	// Start describes the select start.
	Start SelectStart
	// End describes the select end, or nil if there is none.
	End *SelectEnd
}

// NewSelectState creates a SelectState.
func NewSelectState(screenOffset txgeom.Offset, start SelectStart, end *SelectEnd) SelectState {
	return SelectState{ScreenOffset: screenOffset, Start: start, End: end}
}

// IsAttachedToDOM reports whether the widgets involved are attached to the
// DOM (Python's SelectState.is_attached_to_dom).
func (s SelectState) IsAttachedToDOM() bool {
	if attached, ok := SelectionGetBool(s.Start.Container, "IsAttached"); !ok || !attached {
		return false
	}
	if s.End != nil {
		if attached, ok := SelectionGetBool(s.End.Container, "IsAttached"); !ok || !attached {
			return false
		}
	}
	return true
}

// IsSingleContentWidget reports whether the start and end fall on the same
// widget (Python's SelectState.is_single_content_widget).
func (s SelectState) IsSingleContentWidget() bool {
	if s.End == nil {
		return false
	}
	return s.Start.ContentWidget != nil &&
		SelectionSameWidget(s.Start.ContentWidget, s.End.ContentWidget) &&
		s.Start.ContentOffset != nil &&
		s.End.ContentOffset != nil
}

// ContentOffsets gets the content offset in select order (Python's
// SelectState.content_offsets). ok is false if the selection has no end or
// the offsets are not set.
func (s SelectState) ContentOffsets() (startOffset, endOffset txgeom.Offset, ok bool) {
	if s.End == nil || s.Start.ContentOffset == nil || s.End.ContentOffset == nil {
		return txgeom.Offset{}, txgeom.Offset{}, false
	}
	start := *s.Start.ContentOffset
	end := *s.End.ContentOffset
	if selectionOffsetLess(end, start) {
		start, end = end, start
	}
	return start, end, true
}

// SelectContainer gets a widget that contains both ends of the select
// (Python's SelectState.select_container).
func (s SelectState) SelectContainer() any {
	widgets := make([]any, 0, 2)
	if s.Start.ContentWidget != nil {
		widgets = append(widgets, s.Start.ContentWidget)
	} else {
		widgets = append(widgets, s.Start.Container)
	}
	if s.End != nil {
		if s.End.ContentWidget != nil {
			widgets = append(widgets, s.End.ContentWidget)
		} else {
			widgets = append(widgets, s.End.Container)
		}
	}
	if len(widgets) == 2 {
		widget1, widget2 := widgets[0], widgets[1]
		if SelectionIsScreen(widget1) {
			return widget1
		}
		if SelectionIsScreen(widget2) {
			return widget2
		}
		return SelectionCommonAncestor(widget1, widget2)
	}
	return widgets[0]
}

// SelectionBounds gets a shape which overlays the area of selected text
// (Python's SelectState.selection_bounds).
func (s SelectState) SelectionBounds() txgeom.Shape {
	container := s.SelectContainer()
	region, _ := SelectionGetRegion(container, "Region")
	return txgeom.ShapeSelectionBounds(region, s.Start.PointerStartOffset(), s.ScreenOffset)
}

// OrderedOffsets returns the offsets used in selection bounds, in selection
// order (Python's SelectState.ordered_offsets).
func (s SelectState) OrderedOffsets() (txgeom.Offset, txgeom.Offset) {
	startOffset := s.Start.PointerStartOffset()
	endOffset := s.ScreenOffset
	if selectionOffsetLess(endOffset, startOffset) {
		startOffset, endOffset = endOffset, startOffset
	}
	return startOffset, endOffset
}

// UpdateEnd updates the state with the selection end (Python's
// SelectState.update_end).
func (s SelectState) UpdateEnd(pointerOffset txgeom.Offset, selectEnd SelectEnd) SelectState {
	end := selectEnd
	return SelectState{ScreenOffset: pointerOffset, Start: s.Start, End: &end}
}

// ApplyContentSelections applies the content selections for the widgets at
// each end of the selection (Python's SelectState._apply_content_selections).
func (s SelectState) ApplyContentSelections(selections map[any]Selection) {
	if s.End == nil {
		return
	}
	startWidget := s.Start.ContentWidget
	startContentOffset := s.Start.ContentOffset
	startOffset := s.Start.PointerStartOffset()

	endWidget := s.End.ContentWidget
	endContentOffset := s.End.ContentOffset
	endOffset := s.ScreenOffset

	if selectionOffsetLess(endOffset, startOffset) {
		startWidget, endWidget = endWidget, startWidget
		startContentOffset, endContentOffset = endContentOffset, startContentOffset
	}
	if startWidget != nil && startContentOffset != nil {
		offset := *startContentOffset
		selections[startWidget] = Selection{Start: &offset}
	}
	if endWidget != nil && endContentOffset != nil {
		offset := *endContentOffset
		selections[endWidget] = Selection{End: &offset}
	}
}

// WalkSelectedWidgets returns the selectable widgets covered by the selection
// (Python's SelectState._walk_selected_widgets).
func (s SelectState) WalkSelectedWidgets() []any {
	if s.End == nil {
		return nil
	}
	walk := &selectionWalkContext{
		bounds: s.SelectionBounds(),
	}
	selectContainer := s.SelectContainer()

	orderedStart, orderedEnd := s.OrderedOffsets()
	walk.startY = orderedStart.Y
	walk.endY = orderedEnd.Y

	pointerStart := s.Start.PointerStartOffset()
	if SelectionOffsetLessEqual(pointerStart, s.ScreenOffset) {
		walk.firstContentWidget = s.Start.ContentWidget
		walk.lastContentWidget = s.End.ContentWidget
	} else {
		walk.firstContentWidget = s.End.ContentWidget
		walk.lastContentWidget = s.Start.ContentWidget
	}

	walk.walk(selectContainer)
	return walk.selected
}

// selectionWalkContext holds the state used while walking the widgets covered
// by a selection.
type selectionWalkContext struct {
	bounds             txgeom.Shape
	startY             int
	endY               int
	firstContentWidget any
	lastContentWidget  any
	selected           []any
}

// walk collects the selectable descendants of container.
func (c *selectionWalkContext) walk(container any) {
	for _, child := range selectionSortedChildren(container) {
		if isContainer, _ := SelectionGetBool(child, "IsContainer"); isContainer {
			c.visitContainer(child)
			continue
		}
		allowSelect, _ := SelectionGetBool(child, "AllowSelect")
		contentRegion, _ := SelectionGetRegion(child, "ContentRegion")
		if allowSelect && c.bounds.Overlaps(contentRegion) {
			c.selected = append(c.selected, child)
		}
	}
}

// visitContainer handles a container child: scrollable containers that extend
// beyond the selection are collected by range instead of being descended into.
func (c *selectionWalkContext) visitContainer(child any) {
	childRegion, _ := SelectionGetRegion(child, "Region")
	if childRegion.IsZero() || !c.bounds.Overlaps(childRegion) {
		return
	}
	if c.collectHiddenContent(child, childRegion) {
		return
	}
	c.walk(child)
}

// collectHiddenContent collects the visible range of a scrollable container
// whose hidden content intersects the selection. It reports whether the
// container was handled by range collection.
func (c *selectionWalkContext) collectHiddenContent(child any, childRegion txgeom.Region) bool {
	isScrollable, _ := SelectionGetBool(child, "IsScrollable")
	maxScrollY, _ := SelectionGetInt(child, "MaxScrollY")
	maxScrollX, _ := SelectionGetInt(child, "MaxScrollX")
	if !isScrollable || (maxScrollY <= 0 && maxScrollX <= 0) {
		return false
	}
	childTop := childRegion.Y
	childBottom := childRegion.Bottom()
	extendsAbove := c.startY < childTop
	extendsBelow := c.endY >= childBottom
	switch {
	case extendsAbove && extendsBelow:
		c.collectRange(child, nil, nil, nil, nil)
	case extendsAbove:
		if c.lastContentWidget != nil {
			c.collectRange(child, nil, c.lastContentWidget, nil, nil)
		} else {
			endY := c.endY
			c.collectRange(child, nil, nil, nil, &endY)
		}
	case extendsBelow:
		if c.firstContentWidget != nil {
			c.collectRange(child, c.firstContentWidget, nil, nil, nil)
		} else {
			startY := c.startY
			c.collectRange(child, nil, nil, &startY, nil)
		}
	default:
		return false
	}
	return true
}

// collectRange appends the selectable descendants of container between
// fromWidget/fromY and toWidget/toY.
func (c *selectionWalkContext) collectRange(container, fromWidget, toWidget any, fromY, toY *int) {
	started := fromWidget == nil && fromY == nil
	for _, descendant := range selectionDescendantsInSelectOrder(container) {
		if !selectionSelectableDescendant(descendant) {
			continue
		}
		contentRegion, _ := SelectionGetRegion(descendant, "ContentRegion")
		widgetY := contentRegion.Y
		if !started {
			if !selectionStartsAt(descendant, widgetY, fromWidget, fromY) {
				continue
			}
			started = true
		}
		if toWidget == nil && toY != nil && widgetY > *toY {
			return
		}
		c.selected = append(c.selected, descendant)
		if toWidget != nil && SelectionSameWidget(descendant, toWidget) {
			return
		}
	}
}

// selectionSelectableDescendant reports whether descendant is a selectable
// non-container widget.
func selectionSelectableDescendant(descendant any) bool {
	if isContainer, _ := SelectionGetBool(descendant, "IsContainer"); isContainer {
		return false
	}
	allowSelect, _ := SelectionGetBool(descendant, "AllowSelect")
	return allowSelect
}

// selectionStartsAt reports whether descendant marks the start of a range
// collection given a start widget or a start Y coordinate.
func selectionStartsAt(descendant any, widgetY int, fromWidget any, fromY *int) bool {
	if fromWidget != nil {
		return SelectionSameWidget(descendant, fromWidget)
	}
	return fromY != nil && widgetY >= *fromY
}

// selectionDescendantsInSelectOrder returns all descendants of root in
// selection order (depth first, pre-order).
func selectionDescendantsInSelectOrder(root any) []any {
	var result []any
	var visit func(node any)
	visit = func(node any) {
		for _, child := range selectionSortedChildren(node) {
			result = append(result, child)
			visit(child)
		}
	}
	visit(root)
	return result
}

// ---------------------------------------------------------------------------
// Widget access via reflection
// ---------------------------------------------------------------------------

// selectionSafeCall calls m, recovering from any panic.
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionSafeCall(m reflect.Value, args []reflect.Value) (results []reflect.Value, ok bool) {
	defer func() {
		if recover() != nil {
			results = nil
			ok = false
		}
	}()
	return m.Call(args), true
}

// selectionMethod returns a zero-argument method named name on w, if any.
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionMethod(w any, name string) (reflect.Value, bool) {
	if w == nil {
		return reflect.Value{}, false
	}
	rv := reflect.ValueOf(w)
	if !rv.IsValid() {
		return reflect.Value{}, false
	}
	if m := rv.MethodByName(name); m.IsValid() {
		return m, true
	}
	if rv.Kind() != reflect.Pointer && rv.CanInterface() {
		ptr := reflect.New(rv.Type())
		ptr.Elem().Set(rv)
		if m := ptr.MethodByName(name); m.IsValid() {
			return m, true
		}
	}
	return reflect.Value{}, false
}

// selectionField returns the field named name of w (dereferencing pointers and
// interfaces), if any.
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionField(w any, name string) (reflect.Value, bool) {
	if w == nil {
		return reflect.Value{}, false
	}
	rv := reflect.ValueOf(w)
	for rv.IsValid() {
		switch rv.Kind() {
		case reflect.Interface:
			if rv.IsNil() {
				return reflect.Value{}, false
			}
			rv = rv.Elem()
		case reflect.Pointer:
			if rv.IsNil() {
				return reflect.Value{}, false
			}
			rv = rv.Elem()
		case reflect.Struct:
			field := rv.FieldByName(name)
			if field.IsValid() && field.CanInterface() {
				return field, true
			}
			return reflect.Value{}, false
		default:
			return reflect.Value{}, false
		}
	}
	return reflect.Value{}, false
}

// selectionGet resolves a widget attribute, accepting either a method
// (e.g. Region() Region) or an exported field (e.g. Region Region).
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionGet(w any, name string) (reflect.Value, bool) {
	if method, ok := SelectionMethod(w, name); ok {
		if method.Type().NumIn() == 0 {
			results, ok := SelectionSafeCall(method, nil)
			if ok && len(results) >= 1 {
				return results[0], true
			}
		}
	}
	return SelectionField(w, name)
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionDeref(v reflect.Value) (reflect.Value, bool) {
	for v.IsValid() {
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		default:
			return v, true
		}
	}
	return reflect.Value{}, false
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionGetBool(w any, name string) (bool, bool) {
	value, ok := SelectionGet(w, name)
	if !ok {
		return false, false
	}
	value, ok = SelectionDeref(value)
	if !ok || value.Kind() != reflect.Bool {
		return false, false
	}
	return value.Bool(), true
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionGetInt(w any, name string) (int, bool) {
	value, ok := SelectionGet(w, name)
	if !ok {
		return 0, false
	}
	value, ok = SelectionDeref(value)
	if !ok {
		return 0, false
	}
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(value.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		unsigned := value.Uint()
		if unsigned > math.MaxInt {
			return 0, false
		}
		return int(unsigned), true
	case reflect.Float32, reflect.Float64:
		return int(value.Float()), true
	}
	return 0, false
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionGetRegion(w any, name string) (txgeom.Region, bool) {
	value, ok := SelectionGet(w, name)
	if !ok {
		return txgeom.Region{}, false
	}
	value, ok = SelectionDeref(value)
	if !ok {
		return txgeom.Region{}, false
	}
	if value.Type() == reflect.TypeOf(txgeom.Region{}) {
		region, ok := value.Interface().(txgeom.Region)
		return region, ok
	}
	return txgeom.Region{}, false
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionGetOffset(w any, name string) (txgeom.Offset, bool) {
	value, ok := SelectionGet(w, name)
	if !ok {
		return txgeom.Offset{}, false
	}
	value, ok = SelectionDeref(value)
	if !ok {
		return txgeom.Offset{}, false
	}
	if value.Type() == reflect.TypeOf(txgeom.Offset{}) {
		offset, ok := value.Interface().(txgeom.Offset)
		return offset, ok
	}
	return txgeom.Offset{}, false
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionGetChildren(w any) []any {
	value, ok := SelectionGet(w, "DisplayedAndVisibleChildren")
	if !ok {
		return nil
	}
	value, ok = SelectionDeref(value)
	if !ok {
		return nil
	}
	if value.Kind() != reflect.Slice && value.Kind() != reflect.Array {
		return nil
	}
	children := make([]any, 0, value.Len())
	for i := 0; i < value.Len(); i++ {
		item := value.Index(i)
		if item.IsValid() && item.CanInterface() {
			children = append(children, item.Interface())
		}
	}
	return children
}

// selectionOrderKey extracts a comparable (y, x) selection order key from a
// widget's _selection_order (Python's Widget._selection_order).
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionOrderKey(w any) (int, int) {
	value, ok := SelectionGet(w, "SelectionOrder")
	if !ok {
		return 0, 0
	}
	value, ok = SelectionDeref(value)
	if !ok {
		return 0, 0
	}
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(value.Int()), 0
	case reflect.Array, reflect.Slice:
		if value.Len() >= 2 {
			first, ok1 := SelectionIntAt(value.Index(0))
			second, ok2 := SelectionIntAt(value.Index(1))
			if ok1 && ok2 {
				return first, second
			}
		}
	}
	if value.Type() == reflect.TypeOf(txgeom.Offset{}) {
		offset, ok := value.Interface().(txgeom.Offset)
		if ok {
			return offset.Y, offset.X
		}
	}
	return 0, 0
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionIntAt(v reflect.Value) (int, bool) {
	v, ok := SelectionDeref(v)
	if !ok {
		return 0, false
	}
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(v.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		unsigned := v.Uint()
		if unsigned > math.MaxInt {
			return 0, false
		}
		return int(unsigned), true
	}
	return 0, false
}

// selectionSortedChildren returns the displayed and visible children of root,
// sorted stably in selection order.
func selectionSortedChildren(root any) []any {
	children := SelectionGetChildren(root)
	if len(children) < 2 {
		return children
	}
	keysY := make([]int, len(children))
	keysX := make([]int, len(children))
	for i, child := range children {
		keysY[i], keysX[i] = SelectionOrderKey(child)
	}
	// Insertion sort (stable), which is enough for small child lists.
	for i := 1; i < len(children); i++ {
		child := children[i]
		y, x := keysY[i], keysX[i]
		j := i - 1
		for j >= 0 && (keysY[j] > y || (keysY[j] == y && keysX[j] > x)) {
			children[j+1] = children[j]
			keysY[j+1] = keysY[j]
			keysX[j+1] = keysX[j]
			j--
		}
		children[j+1] = child
		keysY[j+1] = y
		keysX[j+1] = x
	}
	return children
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionSameWidget(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if va.Type() != vb.Type() {
		return false
	}
	switch va.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return va.Pointer() == vb.Pointer()
	}
	if va.Type().Comparable() {
		return a == b
	}
	return false
}

//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionIsScreen(w any) bool {
	if w == nil {
		return false
	}
	if provider, ok := w.(interface{ IsScreen() bool }); ok && provider.IsScreen() {
		return true
	}
	rv := reflect.ValueOf(w)
	for rv.IsValid() && (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) {
		if rv.IsNil() {
			return false
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() || rv.Kind() != reflect.Struct {
		return false
	}
	name := rv.Type().Name()
	return name == "Screen" || strings.HasSuffix(name, "Screen")
}

// selectionCommonAncestor mirrors Widget.get_common_ancestor(widget1, widget2),
// returning widget1 when no common ancestor can be found.
//
//nolint:revive // exported name is part of the public API and re-exported by the root package.
func SelectionCommonAncestor(widget1, widget2 any) any {
	result := widget1
	call := func(candidate any) (any, bool) {
		method, ok := SelectionMethod(candidate, "GetCommonAncestor")
		if !ok || method.Type().NumIn() != 1 {
			return nil, false
		}
		argType := method.Type().In(0)
		arg := reflect.ValueOf(widget2)
		if argType.Kind() == reflect.Interface {
			// An interface argument must be implemented by widget2, unless it
			// is the empty interface (which accepts anything).
			argMatches := arg.IsValid() && arg.Type().Implements(argType)
			if !argMatches && argType.NumMethod() != 0 {
				return nil, false
			}
		} else if !arg.IsValid() || !arg.Type().AssignableTo(argType) {
			return nil, false
		}
		results, ok := SelectionSafeCall(method, []reflect.Value{arg})
		if !ok || len(results) == 0 {
			return nil, false
		}
		first := results[0]
		if len(results) >= 2 {
			second := results[1]
			if second.IsValid() && (second.Kind() == reflect.Interface || second.Kind() == reflect.Pointer) && !second.IsNil() {
				// An error result means no common ancestor.
				return nil, false
			}
		}
		if !first.IsValid() || ((first.Kind() == reflect.Interface || first.Kind() == reflect.Pointer) && first.IsNil()) {
			return nil, false
		}
		return first.Interface(), true
	}
	if ancestor, ok := call(widget1); ok {
		return ancestor
	}
	if ancestor, ok := call(widget2); ok {
		return ancestor
	}
	return result
}

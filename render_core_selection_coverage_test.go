package textual

// render_core_selection_coverage_test.go contains coverage tests for the
// selection helpers, SelectState methods and widget reflection helpers.

import (
	"reflect"
	"testing"

	txgeom "github.com/chhongzh/go-textualize/geometry"
	txselection "github.com/chhongzh/go-textualize/selection"
)

type rcPointerMethodWidget struct {
	region txgeom.Region
}

func (w *rcPointerMethodWidget) Region() txgeom.Region        { return w.region }
func (w *rcPointerMethodWidget) ContentRegion() txgeom.Region { return w.region }
func (w *rcPointerMethodWidget) IsAttached() bool             { return true }

type rcPanicWidget struct{}

func (rcPanicWidget) Region() txgeom.Region { panic("boom") }

type rcArityWidget struct{}

func (rcArityWidget) Region(x int) txgeom.Region { return txgeom.Region{} }

type rcZeroResultWidget struct{}

func (rcZeroResultWidget) Region() {}

type rcFieldWidget struct {
	Region                      txgeom.Region
	ContentRegion               txgeom.Region
	IsAttached                  *bool
	IsContainer                 bool
	AllowSelect                 bool
	IsScrollable                bool
	MaxScrollY                  int8
	MaxScrollX                  uint16
	SelectionOrder              any
	DisplayedAndVisibleChildren any
	OffsetPtr                   *txgeom.Offset
}

type rcInterfaceWidget struct {
	Region any
}

type rcNilPtrWidget struct {
	Region *txgeom.Region
}

type rcUnexportedWidget struct {
	region txgeom.Region
}

type rcFakeScreen struct {
	Region txgeom.Region
}

func (w *rcFakeScreen) IsScreen() bool { return true }

type rcPlainWidget struct {
	Region txgeom.Region
}

type rcAncestorMethodWidget struct {
	Region txgeom.Region
}

func (w *rcAncestorMethodWidget) GetCommonAncestor(other any) any { return other }

type rcAncestorErrorWidget struct{}

func (rcAncestorErrorWidget) GetCommonAncestor(other any) (any, error) {
	return nil, &VisualError{Message: "no ancestor"}
}

type rcAncestorNilWidget struct{}

func (rcAncestorNilWidget) GetCommonAncestor(other any) any { return nil }

type rcAncestorWrongArgWidget struct{}

func (rcAncestorWrongArgWidget) GetCommonAncestor(other int) any { return other }

type rcAncestorPanicWidget struct{}

func (rcAncestorPanicWidget) GetCommonAncestor(other any) any { panic("boom") }

type rcNonComparableWidget struct {
	Values []int
}

func TestRenderCoreSelectionCoverage(t *testing.T) {
	// Constructors and small helpers.
	start := txgeom.Offset{X: 1, Y: 2}
	end := txgeom.Offset{X: 3, Y: 4}
	selection := txselection.NewSelection(&start, &end)
	if selection.Start == nil || *selection.Start != start || selection.End == nil || *selection.End != end {
		t.Errorf("NewSelection = %#v", selection)
	}
	if !txselection.SelectionOffsetLessEqual(txgeom.Offset{X: 1, Y: 2}, txgeom.Offset{X: 1, Y: 2}) || txselection.SelectionOffsetLessEqual(txgeom.Offset{X: 1, Y: 2}, txgeom.Offset{X: 0, Y: 2}) {
		t.Errorf("selectionOffsetLessEqual is wrong")
	}

	runeSliceTests := []struct {
		text       string
		start, end int
		want       string
	}{
		{"abcdef", -3, -1, "de"},
		{"abc", -10, 2, "ab"},
		{"abc", 1, 100, "bc"},
		{"abc", 5, 2, ""},
		{"abc", 2, 1, ""},
		{"abc", -10, -5, ""},
		{"abc", 0, -10, ""},
	}
	for _, test := range runeSliceTests {
		if got := txselection.SelectionRuneSlice(test.text, test.start, test.end); got != test.want {
			t.Errorf("selectionRuneSlice(%q, %d, %d) = %q, want %q", test.text, test.start, test.end, got, test.want)
		}
	}

	// Extract edge cases that are safe in Go.
	extractCases := []struct {
		text string
		sel  txselection.Selection
		want string
	}{
		{"abc", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 5}, End: &txgeom.Offset{X: 2, Y: 5}}, ""},
		{"abc", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: -1}, End: &txgeom.Offset{X: 2, Y: -1}}, ""},
		{"abc", txselection.Selection{Start: &txgeom.Offset{X: 1, Y: -2}, End: &txgeom.Offset{X: 2, Y: 0}}, ""},
		{"abc", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}, End: &txgeom.Offset{X: 2, Y: 0}}, "ab"},
		{"abc", txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 0}, End: &txgeom.Offset{X: 0, Y: 0}}, ""},
		{"a\nb\nc", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 1}}, "b\nc"},
		{"a\nb\nc", txselection.Selection{End: &txgeom.Offset{X: 1, Y: 1}}, "a\nb"},
	}
	for _, test := range extractCases {
		if got := test.sel.Extract(test.text); got != test.want {
			t.Errorf("Selection%v.Extract(%q) = %q, want %q", test.sel, test.text, got, test.want)
		}
	}

	// GetSpan: start nil/end set and start set/end nil.
	spanCases := []struct {
		sel       txselection.Selection
		y         int
		wantStart int
		wantEnd   int
		wantOK    bool
	}{
		{txselection.Selection{End: &txgeom.Offset{X: 5, Y: 0}}, 0, 0, 5, true},
		{txselection.Selection{End: &txgeom.Offset{X: 5, Y: 0}}, 1, 0, 0, false},
		{txselection.Selection{End: &txgeom.Offset{X: 5, Y: 2}}, 1, 0, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 5, Y: 2}}, 2, 5, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 5, Y: 2}}, 3, 0, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 5, Y: 2}}, 1, 0, 0, false},
	}
	for _, test := range spanCases {
		gotStart, gotEnd, gotOK := test.sel.GetSpan(test.y)
		if gotOK != test.wantOK || (gotOK && (gotStart != test.wantStart || gotEnd != test.wantEnd)) {
			t.Errorf("Selection%v.GetSpan(%d) = (%d,%d,%v), want (%d,%d,%v)", test.sel, test.y, gotStart, gotEnd, gotOK, test.wantStart, test.wantEnd, test.wantOK)
		}
	}

	// NewSelectState.
	state := txselection.NewSelectState(txgeom.Offset{X: 1, Y: 1}, txselection.SelectStart{}, nil)
	if state.ScreenOffset != (txgeom.Offset{X: 1, Y: 1}) || state.End != nil {
		t.Errorf("NewSelectState = %#v", state)
	}
}

func TestRenderCoreSelectionStateCoverage(t *testing.T) {
	attached := true
	detached := false
	w1 := &rcFieldWidget{Region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}, IsAttached: &attached}
	w2 := &rcFieldWidget{Region: txgeom.Region{X: 0, Y: 10, Width: 10, Height: 10}, IsAttached: &attached}

	// IsAttachedToDOM with a missing attribute and a detached end container.
	missing := &rcFieldWidget{}
	state := txselection.SelectState{Start: txselection.SelectStart{Container: missing}}
	if state.IsAttachedToDOM() {
		t.Errorf("missing IsAttached should be treated as detached")
	}
	state = txselection.SelectState{Start: txselection.SelectStart{Container: w1}, End: &txselection.SelectEnd{Container: &rcFieldWidget{IsAttached: &detached}}}
	if state.IsAttachedToDOM() {
		t.Errorf("detached end container should make state detached")
	}
	state = txselection.SelectState{Start: txselection.SelectStart{Container: w1}, End: &txselection.SelectEnd{Container: w2}}
	if !state.IsAttachedToDOM() {
		t.Errorf("attached state reported detached")
	}

	// IsSingleContentWidget / ContentOffsets guards.
	offsetA := txgeom.Offset{X: 1, Y: 0}
	offsetB := txgeom.Offset{X: 2, Y: 0}
	state = txselection.SelectState{Start: txselection.SelectStart{ContentWidget: w1, ContentOffset: &offsetA}}
	if state.IsSingleContentWidget() {
		t.Errorf("IsSingleContentWidget without end should be false")
	}
	if _, _, ok := state.ContentOffsets(); ok {
		t.Errorf("ContentOffsets without end should be false")
	}
	state.End = &txselection.SelectEnd{ContentWidget: w1}
	if state.IsSingleContentWidget() {
		t.Errorf("IsSingleContentWidget without offsets should be false")
	}
	state.End = &txselection.SelectEnd{ContentWidget: w1, ContentOffset: &offsetB}
	if !state.IsSingleContentWidget() {
		t.Errorf("IsSingleContentWidget should be true")
	}
	if first, second, ok := state.ContentOffsets(); !ok || first != offsetA || second != offsetB {
		t.Errorf("ContentOffsets = (%v, %v, %v)", first, second, ok)
	}
	state.Start.ContentOffset = nil
	if _, _, ok := state.ContentOffsets(); ok {
		t.Errorf("ContentOffsets with nil start offset should be false")
	}
	state.Start.ContentOffset = &offsetA
	state.End.ContentOffset = nil
	if _, _, ok := state.ContentOffsets(); ok {
		t.Errorf("ContentOffsets with nil end offset should be false")
	}

	// SelectContainer variants.
	noEnd := txselection.SelectState{Start: txselection.SelectStart{Container: w1}}
	if got := noEnd.SelectContainer(); got != w1 {
		t.Errorf("SelectContainer without end = %v", got)
	}
	noEnd.Start.ContentWidget = w2
	if got := noEnd.SelectContainer(); got != w2 {
		t.Errorf("SelectContainer with content widget = %v", got)
	}
	screenWidget := &rcFakeScreen{Region: txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}}
	screenStart := txselection.SelectState{
		Start: txselection.SelectStart{Container: w1, ContentWidget: screenWidget},
		End:   &txselection.SelectEnd{Container: w2, ContentWidget: w2},
	}
	if got := screenStart.SelectContainer(); got != screenWidget {
		t.Errorf("SelectContainer start screen = %v", got)
	}
	screenEnd := txselection.SelectState{
		Start: txselection.SelectStart{Container: w1, ContentWidget: w1},
		End:   &txselection.SelectEnd{Container: w2, ContentWidget: screenWidget},
	}
	if got := screenEnd.SelectContainer(); got != screenWidget {
		t.Errorf("SelectContainer end screen = %v", got)
	}
	ancestorState := txselection.SelectState{
		Start: txselection.SelectStart{Container: w1, ContentWidget: w1},
		End:   &txselection.SelectEnd{Container: w2, ContentWidget: w2},
	}
	if got := ancestorState.SelectContainer(); got != w1 {
		t.Errorf("SelectContainer common ancestor = %v", got)
	}
	// End container fallback when End.ContentWidget is nil.
	endContainerState := txselection.SelectState{
		Start: txselection.SelectStart{Container: w1},
		End:   &txselection.SelectEnd{Container: w2},
	}
	if got := endContainerState.SelectContainer(); got != w1 {
		t.Errorf("SelectContainer end container fallback = %v", got)
	}

	// SelectionBounds uses the region method of a non-pointer widget.
	methodWidget := rcPointerMethodWidget{region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}}
	boundsState := txselection.SelectState{
		ScreenOffset: txgeom.Offset{X: 5, Y: 3},
		Start: txselection.SelectStart{
			Container:             methodWidget,
			ContainerPointerDelta: txgeom.Offset{X: 1, Y: 1},
		},
	}
	if bounds := boundsState.SelectionBounds(); len(bounds.Regions()) == 0 {
		t.Errorf("SelectionBounds produced no regions")
	}
	startOffset, endOffset := boundsState.OrderedOffsets()
	if startOffset != (txgeom.Offset{X: 1, Y: 1}) || endOffset != (txgeom.Offset{X: 5, Y: 3}) {
		t.Errorf("OrderedOffsets = (%v, %v)", startOffset, endOffset)
	}

	// ApplyContentSelections with no end is a no-op.
	selections := map[any]txselection.Selection{}
	txselection.SelectState{Start: txselection.SelectStart{Container: w1}}.ApplyContentSelections(selections)
	if len(selections) != 0 {
		t.Errorf("ApplyContentSelections without end modified map")
	}
	// Reversed offsets swap the widgets; nil content widgets are skipped.
	startOffset = txgeom.Offset{X: 5, Y: 5}
	endOffset = txgeom.Offset{X: 1, Y: 1}
	reversed := txselection.SelectState{
		ScreenOffset: endOffset,
		Start: txselection.SelectStart{
			Container:             w1,
			ContainerPointerDelta: startOffset,
			ContentWidget:         w1,
			ContentOffset:         &startOffset,
		},
		End: &txselection.SelectEnd{Container: w2, ContentWidget: w2, ContentOffset: &endOffset},
	}
	reversed.ApplyContentSelections(selections)
	if sel := selections[w2]; sel.Start == nil || *sel.Start != endOffset {
		t.Errorf("reversed start selection = %#v", sel)
	}
	if sel := selections[w1]; sel.End == nil || *sel.End != startOffset {
		t.Errorf("reversed end selection = %#v", sel)
	}
	selections = map[any]txselection.Selection{}
	noContent := txselection.SelectState{
		ScreenOffset: txgeom.Offset{X: 1, Y: 1},
		Start:        txselection.SelectStart{Container: w1},
		End:          &txselection.SelectEnd{Container: w2},
	}
	noContent.ApplyContentSelections(selections)
	if len(selections) != 0 {
		t.Errorf("ApplyContentSelections with nil content widgets = %#v", selections)
	}
}

func TestRenderCoreSelectionWalkCoverage(t *testing.T) {
	makeWidget := func(region txgeom.Region, contentRegion txgeom.Region, order int) *selTestWidget {
		return &selTestWidget{
			Region:         region,
			ContentRegion:  contentRegion,
			AllowSelect:    true,
			SelectionOrder: order,
		}
	}
	makeState := func(root *selTestWidget, startWidget, endWidget any, startOffset, endOffset txgeom.Offset, screen txgeom.Offset) txselection.SelectState {
		return txselection.SelectState{
			ScreenOffset: screen,
			Start: txselection.SelectStart{
				Container:                    root,
				ContainerPointerDelta:        startOffset,
				ContainerInitialScrollOffset: txgeom.Offset{},
				ContentWidget:                startWidget,
				ContentOffset:                &startOffset,
			},
			End: &txselection.SelectEnd{
				Container:     root,
				ContentWidget: endWidget,
				ContentOffset: &endOffset,
			},
		}
	}

	// No end returns nil.
	noEnd := txselection.SelectState{Start: txselection.SelectStart{Container: &selTestWidget{}}}
	if got := noEnd.WalkSelectedWidgets(); got != nil {
		t.Errorf("WalkSelectedWidgets without end = %v", got)
	}

	// Nested containers, zero regions, non-overlapping containers,
	// non-selectable children and non-scrollable containers.
	child1 := makeWidget(txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}, 1)
	child2 := makeWidget(txgeom.Region{X: 0, Y: 1, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 1, Width: 10, Height: 1}, 2)
	child3 := makeWidget(txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, 3)
	hidden := &selTestWidget{Region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}, ContentRegion: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}, AllowSelect: false, SelectionOrder: 0}
	subContainer := &selTestWidget{Region: txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, ContentRegion: txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, IsContainer: true, DisplayedAndVisibleChildren: []any{child3}, SelectionOrder: 4}
	innerContainer := &selTestWidget{
		Region:                      txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		ContentRegion:               txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		IsContainer:                 true,
		DisplayedAndVisibleChildren: []any{hidden, child1, child2, subContainer},
		SelectionOrder:              1,
	}
	zeroContainer := &selTestWidget{IsContainer: true, SelectionOrder: 2}
	outsideContainer := &selTestWidget{Region: txgeom.Region{X: 100, Y: 100, Width: 5, Height: 5}, IsContainer: true, SelectionOrder: 3}
	root := &selTestWidget{
		Region:                      txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		ContentRegion:               txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		DisplayedAndVisibleChildren: []any{zeroContainer, outsideContainer, innerContainer},
	}
	child1.CommonAncestor = root
	state := makeState(root, child1, child2, txgeom.Offset{X: 0, Y: 0}, txgeom.Offset{X: 5, Y: 1}, txgeom.Offset{X: 5, Y: 1})
	selected := state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != child1 || selected[1] != child2 {
		t.Errorf("nested WalkSelectedWidgets = %v, want [child1 child2]", selected)
	}

	// Scrollable container with children.
	s1 := makeWidget(txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, 1)
	s2 := makeWidget(txgeom.Region{X: 0, Y: 3, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 3, Width: 10, Height: 1}, 2)
	s3 := makeWidget(txgeom.Region{X: 0, Y: 4, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 4, Width: 10, Height: 1}, 3)
	nestedChild := makeWidget(txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, 0)
	nestedChild.AllowSelect = false
	sNestedContainer := &selTestWidget{Region: txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, IsContainer: true, DisplayedAndVisibleChildren: []any{nestedChild}, SelectionOrder: 0}
	sHidden := &selTestWidget{Region: txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, ContentRegion: txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, AllowSelect: false, SelectionOrder: 0}
	scrollContainer := &selTestWidget{
		Region:                      txgeom.Region{X: 0, Y: 2, Width: 10, Height: 3},
		ContentRegion:               txgeom.Region{X: 0, Y: 2, Width: 10, Height: 3},
		IsContainer:                 true,
		IsScrollable:                true,
		MaxScrollY:                  5,
		DisplayedAndVisibleChildren: []any{sNestedContainer, sHidden, s1, s2, s3},
	}
	scrollRoot := &selTestWidget{
		Region:                      txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		ContentRegion:               txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		DisplayedAndVisibleChildren: []any{scrollContainer},
	}
	for _, widget := range []*selTestWidget{s1, s2, s3} {
		widget.CommonAncestor = scrollRoot
	}

	// Selection passes through the whole scrollable container.
	state = makeState(scrollRoot, nil, nil, txgeom.Offset{X: 0, Y: 0}, txgeom.Offset{X: 5, Y: 6}, txgeom.Offset{X: 5, Y: 6})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 3 || selected[0] != s1 || selected[1] != s2 || selected[2] != s3 {
		t.Errorf("pass-through WalkSelectedWidgets = %v, want [s1 s2 s3]", selected)
	}

	// Selection enters the container from above, ending on a content widget.
	state = makeState(scrollRoot, nil, s2, txgeom.Offset{X: 0, Y: 0}, txgeom.Offset{X: 5, Y: 3}, txgeom.Offset{X: 5, Y: 3})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != s1 || selected[1] != s2 {
		t.Errorf("extends-above WalkSelectedWidgets = %v, want [s1 s2]", selected)
	}
	// Same, but the pointer ends on a gap (no content widget).
	state = makeState(scrollRoot, nil, nil, txgeom.Offset{X: 0, Y: 0}, txgeom.Offset{X: 5, Y: 3}, txgeom.Offset{X: 5, Y: 3})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != s1 || selected[1] != s2 {
		t.Errorf("extends-above gap WalkSelectedWidgets = %v, want [s1 s2]", selected)
	}

	// Selection exits the container below, starting on a content widget.
	state = makeState(scrollRoot, s2, nil, txgeom.Offset{X: 5, Y: 3}, txgeom.Offset{X: 5, Y: 6}, txgeom.Offset{X: 5, Y: 6})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != s2 || selected[1] != s3 {
		t.Errorf("extends-below WalkSelectedWidgets = %v, want [s2 s3]", selected)
	}
	// Same, but the pointer starts on a gap.
	state = makeState(scrollRoot, nil, nil, txgeom.Offset{X: 5, Y: 3}, txgeom.Offset{X: 5, Y: 6}, txgeom.Offset{X: 5, Y: 6})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != s2 || selected[1] != s3 {
		t.Errorf("extends-below gap WalkSelectedWidgets = %v, want [s2 s3]", selected)
	}

	// Both endpoints inside the scrollable container: fall back to the
	// standard visual walk.
	state = makeState(scrollRoot, s1, s2, txgeom.Offset{X: 5, Y: 2}, txgeom.Offset{X: 5, Y: 3}, txgeom.Offset{X: 5, Y: 3})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != s1 || selected[1] != s2 {
		t.Errorf("inside-scrollable WalkSelectedWidgets = %v, want [s1 s2]", selected)
	}

	// Reversed selection (pointer start after the screen offset) uses the
	// swapped first/last content widgets.
	c1 := makeWidget(txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}, 1)
	c2 := makeWidget(txgeom.Region{X: 0, Y: 1, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 1, Width: 10, Height: 1}, 2)
	c3 := makeWidget(txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1}, 3)
	c4 := makeWidget(txgeom.Region{X: 0, Y: 3, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 3, Width: 10, Height: 1}, 4)
	c5 := makeWidget(txgeom.Region{X: 0, Y: 4, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 4, Width: 10, Height: 1}, 5)
	c6 := makeWidget(txgeom.Region{X: 0, Y: 5, Width: 10, Height: 1}, txgeom.Region{X: 0, Y: 5, Width: 10, Height: 1}, 6)
	plainRoot := &selTestWidget{
		Region:                      txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		ContentRegion:               txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		DisplayedAndVisibleChildren: []any{c1, c2, c3, c4, c5, c6},
	}
	for _, widget := range []*selTestWidget{c1, c2, c3, c4, c5, c6} {
		widget.CommonAncestor = plainRoot
	}
	state = makeState(plainRoot, c6, c2, txgeom.Offset{X: 5, Y: 5}, txgeom.Offset{X: 5, Y: 1}, txgeom.Offset{X: 5, Y: 1})
	selected = state.WalkSelectedWidgets()
	if len(selected) != 5 || selected[0] != c2 || selected[4] != c6 {
		t.Errorf("reversed WalkSelectedWidgets = %v, want [c2 c3 c4 c5 c6]", selected)
	}
}

func TestRenderCoreSelectionReflectionCoverage(t *testing.T) {
	// selectionMethod: nil, pointer-receiver method on a value, missing method.
	if _, ok := txselection.SelectionMethod(nil, "Region"); ok {
		t.Errorf("selectionMethod(nil) should fail")
	}
	if method, ok := txselection.SelectionMethod(rcPointerMethodWidget{region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}, "Region"); !ok || !method.IsValid() {
		t.Errorf("selectionMethod on value with pointer receiver failed")
	}
	if _, ok := txselection.SelectionMethod(rcPointerMethodWidget{}, "Missing"); ok {
		t.Errorf("selectionMethod(missing) should fail")
	}
	var nilPointer *rcPointerMethodWidget
	if _, ok := txselection.SelectionGetRegion(nilPointer, "Region"); ok {
		t.Errorf("selectionGetRegion on nil receiver should recover and fail")
	}

	// selectionField: nil, nil pointers/interfaces, missing, non-struct,
	// unexported field.
	if _, ok := txselection.SelectionField(nil, "Region"); ok {
		t.Errorf("selectionField(nil) should fail")
	}
	if _, ok := txselection.SelectionField((*rcFieldWidget)(nil), "Region"); ok {
		t.Errorf("selectionField(nil pointer) should fail")
	}
	if field, ok := txselection.SelectionField(rcInterfaceWidget{}, "Region"); !ok || !field.IsValid() {
		t.Errorf("selectionField(interface field) should succeed")
	}
	if _, ok := txselection.SelectionField(rcFieldWidget{}, "Missing"); ok {
		t.Errorf("selectionField(missing) should fail")
	}
	if _, ok := txselection.SelectionField(42, "Region"); ok {
		t.Errorf("selectionField(non-struct) should fail")
	}
	unexported := rcUnexportedWidget{region: txgeom.Region{X: 1, Y: 1, Width: 1, Height: 1}}
	if unexported.region.Width != 1 {
		t.Errorf("rcUnexportedWidget region width = %d, want 1", unexported.region.Width)
	}
	if _, ok := txselection.SelectionField(unexported, "region"); ok {
		t.Errorf("selectionField(unexported) should fail")
	}
	if field, ok := txselection.SelectionField(rcFieldWidget{Region: txgeom.Region{X: 1, Y: 1, Width: 1, Height: 1}}, "Region"); !ok || !field.IsValid() {
		t.Errorf("selectionField(Region) failed")
	}

	// selectionGet: panic and arity handling.
	if _, ok := txselection.SelectionGet(rcPanicWidget{}, "Region"); ok {
		t.Errorf("panicking method should be treated as missing")
	}
	if _, ok := txselection.SelectionGet(rcArityWidget{}, "Region"); ok {
		t.Errorf("method with arguments should be skipped")
	}
	if _, ok := txselection.SelectionGet(rcZeroResultWidget{}, "Region"); ok {
		t.Errorf("zero-result method should be skipped")
	}
	if value, ok := txselection.SelectionGet(rcPointerMethodWidget{region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}, "Region"); !ok || value.Interface().(txgeom.Region) != (txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}) {
		t.Errorf("selectionGet pointer method = (%v, %v)", value, ok)
	}

	// selectionDeref.
	if _, ok := txselection.SelectionDeref(reflect.ValueOf((*int)(nil))); ok {
		t.Errorf("selectionDeref(nil pointer) should fail")
	}
	if _, ok := txselection.SelectionDeref(reflect.ValueOf((*any)(nil))); ok {
		t.Errorf("selectionDeref(nil interface pointer) should fail")
	}
	value := 7
	if got, ok := txselection.SelectionDeref(reflect.ValueOf(&value)); !ok || got.Int() != 7 {
		t.Errorf("selectionDeref(pointer) = (%v, %v)", got, ok)
	}

	// selectionGetBool.
	attached := true
	if got, ok := txselection.SelectionGetBool(&rcFieldWidget{IsAttached: &attached}, "IsAttached"); !ok || !got {
		t.Errorf("selectionGetBool pointer = (%v, %v)", got, ok)
	}
	if _, ok := txselection.SelectionGetBool(&rcFieldWidget{}, "IsAttached"); ok {
		t.Errorf("selectionGetBool nil pointer should fail")
	}
	if _, ok := txselection.SelectionGetBool(&rcFieldWidget{}, "Missing"); ok {
		t.Errorf("selectionGetBool missing should fail")
	}
	if _, ok := txselection.SelectionGetBool(&rcFieldWidget{IsAttached: &attached}, "Region"); ok {
		t.Errorf("selectionGetBool wrong type should fail")
	}

	// selectionGetInt.
	intWidget := &rcFieldWidget{MaxScrollY: -3, MaxScrollX: 7}
	if got, ok := txselection.SelectionGetInt(intWidget, "MaxScrollY"); !ok || got != -3 {
		t.Errorf("selectionGetInt int8 = (%d, %v)", got, ok)
	}
	if got, ok := txselection.SelectionGetInt(intWidget, "MaxScrollX"); !ok || got != 7 {
		t.Errorf("selectionGetInt uint16 = (%d, %v)", got, ok)
	}
	if got, ok := txselection.SelectionGetInt(struct{ A int64 }{A: 9}, "A"); !ok || got != 9 {
		t.Errorf("selectionGetInt int64 = (%d, %v)", got, ok)
	}
	if got, ok := txselection.SelectionGetInt(struct{ A uint64 }{A: 10}, "A"); !ok || got != 10 {
		t.Errorf("selectionGetInt uint64 = (%d, %v)", got, ok)
	}
	if got, ok := txselection.SelectionGetInt(struct{ A float32 }{A: 2.9}, "A"); !ok || got != 2 {
		t.Errorf("selectionGetInt float32 = (%d, %v)", got, ok)
	}
	if got, ok := txselection.SelectionGetInt(struct{ A float64 }{A: 3.9}, "A"); !ok || got != 3 {
		t.Errorf("selectionGetInt float64 = (%d, %v)", got, ok)
	}
	if _, ok := txselection.SelectionGetInt(struct{ A string }{A: "x"}, "A"); ok {
		t.Errorf("selectionGetInt string should fail")
	}
	if _, ok := txselection.SelectionGetInt(intWidget, "Missing"); ok {
		t.Errorf("selectionGetInt missing should fail")
	}

	// selectionGetRegion.
	if got, ok := txselection.SelectionGetRegion(&rcFieldWidget{Region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}, "Region"); !ok || got != (txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}) {
		t.Errorf("selectionGetRegion = (%v, %v)", got, ok)
	}
	if _, ok := txselection.SelectionGetRegion(&rcFieldWidget{}, "Missing"); ok {
		t.Errorf("selectionGetRegion missing should fail")
	}
	if _, ok := txselection.SelectionGetRegion(struct{ Region string }{Region: "x"}, "Region"); ok {
		t.Errorf("selectionGetRegion wrong type should fail")
	}
	if got, ok := txselection.SelectionGetRegion(rcInterfaceWidget{Region: txgeom.Region{X: 5, Y: 6, Width: 7, Height: 8}}, "Region"); !ok || got != (txgeom.Region{X: 5, Y: 6, Width: 7, Height: 8}) {
		t.Errorf("selectionGetRegion interface = (%v, %v)", got, ok)
	}
	if _, ok := txselection.SelectionGetRegion(rcInterfaceWidget{}, "Region"); ok {
		t.Errorf("selectionGetRegion nil interface should fail")
	}
	if got, ok := txselection.SelectionGetRegion(rcNilPtrWidget{Region: &txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}, "Region"); !ok || got != (txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}) {
		t.Errorf("selectionGetRegion pointer = (%v, %v)", got, ok)
	}
	if _, ok := txselection.SelectionGetRegion(rcNilPtrWidget{}, "Region"); ok {
		t.Errorf("selectionGetRegion nil pointer should fail")
	}

	// selectionGetOffset.
	offset := txgeom.Offset{X: 3, Y: 4}
	if got, ok := txselection.SelectionGetOffset(&rcFieldWidget{OffsetPtr: &offset}, "OffsetPtr"); !ok || got != offset {
		t.Errorf("selectionGetOffset = (%v, %v)", got, ok)
	}
	if _, ok := txselection.SelectionGetOffset(&rcFieldWidget{}, "OffsetPtr"); ok {
		t.Errorf("selectionGetOffset nil pointer should fail")
	}
	if _, ok := txselection.SelectionGetOffset(&rcFieldWidget{}, "Missing"); ok {
		t.Errorf("selectionGetOffset missing should fail")
	}
	if _, ok := txselection.SelectionGetOffset(struct{ Offset string }{Offset: "x"}, "Offset"); ok {
		t.Errorf("selectionGetOffset wrong type should fail")
	}

	// selectionGetChildren.
	children := []any{1, 2}
	if got := txselection.SelectionGetChildren(struct{ DisplayedAndVisibleChildren []any }{children}); len(got) != 2 {
		t.Errorf("selectionGetChildren slice = %v", got)
	}
	if got := txselection.SelectionGetChildren(struct{ DisplayedAndVisibleChildren [2]any }{[2]any{1, 2}}); len(got) != 2 {
		t.Errorf("selectionGetChildren array = %v", got)
	}
	if got := txselection.SelectionGetChildren(struct{ DisplayedAndVisibleChildren string }{"ab"}); got != nil {
		t.Errorf("selectionGetChildren string = %v", got)
	}
	if got := txselection.SelectionGetChildren(struct{}{}); got != nil {
		t.Errorf("selectionGetChildren missing = %v", got)
	}
	if got := txselection.SelectionGetChildren(struct{ DisplayedAndVisibleChildren *[]any }{}); got != nil {
		t.Errorf("selectionGetChildren nil pointer = %v", got)
	}

	// selectionOrderKey and selectionIntAt.
	orderCases := []struct {
		value any
		wantY int
		wantX int
	}{
		{struct{ SelectionOrder int }{5}, 5, 0},
		{struct{ SelectionOrder [2]int }{[2]int{3, 4}}, 3, 4},
		{struct{ SelectionOrder []int }{[]int{7, 8}}, 7, 8},
		{struct{ SelectionOrder []int }{[]int{7}}, 0, 0},
		{struct{ SelectionOrder txgeom.Offset }{txgeom.Offset{X: 9, Y: 10}}, 10, 9},
		{struct{ SelectionOrder *txgeom.Offset }{&txgeom.Offset{X: 1, Y: 2}}, 2, 1},
		{struct{ SelectionOrder *txgeom.Offset }{}, 0, 0},
		{struct{ SelectionOrder string }{"x"}, 0, 0},
		{struct{}{}, 0, 0},
		{struct{ SelectionOrder [2]any }{[2]any{int8(1), uint16(2)}}, 1, 2},
		{struct{ SelectionOrder []int }{nil}, 0, 0},
		{struct{ SelectionOrder [2]int64 }{[2]int64{11, 12}}, 11, 12},
	}
	for index, test := range orderCases {
		gotY, gotX := txselection.SelectionOrderKey(test.value)
		if gotY != test.wantY || gotX != test.wantX {
			t.Errorf("selectionOrderKey case %d = (%d, %d), want (%d, %d)", index, gotY, gotX, test.wantY, test.wantX)
		}
	}
	intAtCases := []struct {
		value  any
		want   int
		wantOK bool
	}{
		{int8(-1), -1, true},
		{uint32(4), 4, true},
		{(*int)(nil), 0, false},
		{"x", 0, false},
	}
	for index, test := range intAtCases {
		got, ok := txselection.SelectionIntAt(reflect.ValueOf(test.value))
		if ok != test.wantOK || got != test.want {
			t.Errorf("selectionIntAt case %d = (%d, %v), want (%d, %v)", index, got, ok, test.want, test.wantOK)
		}
	}

	// selectionSameWidget.
	a := &rcFieldWidget{}
	b := &rcFieldWidget{}
	if !txselection.SelectionSameWidget(nil, nil) || txselection.SelectionSameWidget(nil, a) || txselection.SelectionSameWidget(a, nil) {
		t.Errorf("selectionSameWidget nil handling is wrong")
	}
	if !txselection.SelectionSameWidget(a, a) || txselection.SelectionSameWidget(a, b) {
		t.Errorf("selectionSameWidget pointer identity is wrong")
	}
	if txselection.SelectionSameWidget(a, &rcPanicWidget{}) {
		t.Errorf("selectionSameWidget different types should be false")
	}
	if !txselection.SelectionSameWidget(rcFieldWidget{Region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}, rcFieldWidget{Region: txgeom.Region{X: 1, Y: 2, Width: 3, Height: 4}}) {
		t.Errorf("selectionSameWidget comparable structs should be equal")
	}
	if txselection.SelectionSameWidget(rcNonComparableWidget{Values: []int{1}}, rcNonComparableWidget{Values: []int{1}}) {
		t.Errorf("selectionSameWidget non-comparable structs should be false")
	}
	m := map[string]int{"a": 1}
	if !txselection.SelectionSameWidget(m, m) {
		t.Errorf("selectionSameWidget same map should be true")
	}
	slice := []int{1}
	if !txselection.SelectionSameWidget(slice, slice) {
		t.Errorf("selectionSameWidget same slice should be true")
	}

	// selectionIsScreen.
	if txselection.SelectionIsScreen(nil) {
		t.Errorf("selectionIsScreen(nil) should be false")
	}
	if !txselection.SelectionIsScreen(&rcFakeScreen{}) || !txselection.SelectionIsScreen(rcFakeScreen{}) {
		t.Errorf("selectionIsScreen(rcFakeScreen) should be true")
	}
	if txselection.SelectionIsScreen(&rcPlainWidget{}) || txselection.SelectionIsScreen(rcPlainWidget{}) {
		t.Errorf("selectionIsScreen(rcPlainWidget) should be false")
	}
	if txselection.SelectionIsScreen(42) {
		t.Errorf("selectionIsScreen(non-struct) should be false")
	}
	var nilPlain *rcPlainWidget
	if txselection.SelectionIsScreen(nilPlain) {
		t.Errorf("selectionIsScreen(nil pointer) should be false")
	}
	var nilInterface any
	if txselection.SelectionIsScreen(nilInterface) {
		t.Errorf("selectionIsScreen(nil interface) should be false")
	}

	// selectionCommonAncestor.
	widget1 := &rcAncestorMethodWidget{Region: txgeom.Region{X: 1, Y: 1, Width: 1, Height: 1}}
	widget2 := &rcFieldWidget{}
	if got := txselection.SelectionCommonAncestor(widget1, widget2); got != widget2 {
		t.Errorf("selectionCommonAncestor(method) = %v, want widget2", got)
	}
	// Only the second widget implements the method.
	if got := txselection.SelectionCommonAncestor(widget2, widget1); got != widget1 {
		t.Errorf("selectionCommonAncestor(second method) = %v, want widget1", got)
	}
	// Error, nil and panic results fall back to the first widget.
	errorWidget := &rcAncestorErrorWidget{}
	if got := txselection.SelectionCommonAncestor(errorWidget, widget2); got != errorWidget {
		t.Errorf("selectionCommonAncestor(error) = %v, want first widget", got)
	}
	nilWidget := &rcAncestorNilWidget{}
	if got := txselection.SelectionCommonAncestor(nilWidget, widget2); got != nilWidget {
		t.Errorf("selectionCommonAncestor(nil result) = %v, want first widget", got)
	}
	wrongArgWidget := &rcAncestorWrongArgWidget{}
	if got := txselection.SelectionCommonAncestor(wrongArgWidget, widget2); got != wrongArgWidget {
		t.Errorf("selectionCommonAncestor(wrong arg) = %v, want first widget", got)
	}
	panicWidget := &rcAncestorPanicWidget{}
	if got := txselection.SelectionCommonAncestor(panicWidget, widget2); got != panicWidget {
		t.Errorf("selectionCommonAncestor(panic) = %v, want first widget", got)
	}
	// No method at all returns the first widget.
	if got := txselection.SelectionCommonAncestor(widget2, &rcFieldWidget{}); got != widget2 {
		t.Errorf("selectionCommonAncestor(no method) = %v", got)
	}
}

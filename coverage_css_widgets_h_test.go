package textual

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
)

// These tests cover helpers and edge branches in widgets_select.go and
// widgets_tree.go.

func TestCoverageSelectHelpersAndNil(t *testing.T) {
	if got := (&NoSelection{}).GoString(); got != "Select.NULL" {
		t.Errorf("NoSelection.GoString = %q", got)
	}
	var nilInvalid *InvalidSelectValueError
	if nilInvalid.Error() != "" {
		t.Errorf("nil InvalidSelectValueError.Error = %q", nilInvalid.Error())
	}
	var nilEmpty *EmptySelectError
	if nilEmpty.Error() != "" {
		t.Errorf("nil EmptySelectError.Error = %q", nilEmpty.Error())
	}
	if got := selectValueRepr(true); got != "True" {
		t.Errorf("selectValueRepr(true) = %q", got)
	}
	if got := selectValueRepr(false); got != "False" {
		t.Errorf("selectValueRepr(false) = %q", got)
	}
	if got := selectValueRepr(NoSelection{}); got != "Select.NULL" {
		t.Errorf("selectValueRepr(NoSelection) = %q", got)
	}

	if !selectValueEqual(1, 1.0) {
		t.Errorf("selectValueEqual(1, 1.0) = false")
	}
	if selectValueEqual("1", 1) {
		t.Errorf("selectValueEqual(string, number) = true")
	}
	if selectValueEqual("a", struct{}{}) {
		t.Errorf("selectValueEqual(different types) = true")
	}
	if !selectValueEqual([]int{1, 2}, []int{1, 2}) {
		t.Errorf("selectValueEqual(deep slices) = false")
	}
	if selectValueEqual([]int{1}, []int{2}) {
		t.Errorf("selectValueEqual(different slices) = true")
	}

	numbers := []any{
		int8(1), int16(1), int32(1), int64(1),
		uint(1), uint8(1), uint16(1), uint32(1), uint64(1),
		float32(1), float64(1),
	}
	for _, number := range numbers {
		if value, ok := selectNumber(number); !ok || value != 1 {
			t.Errorf("selectNumber(%T) = (%v, %v)", number, value, ok)
		}
	}
	if _, ok := selectNumber("1"); ok {
		t.Errorf("selectNumber(string) = true")
	}

	// Init hooks with nil owner.
	nonSelectable := &NonSelectableStatic{}
	nonSelectable.Init(nil)
	current := &SelectCurrent{}
	current.Init(nil)
	if current.HasValueReactive() == nil {
		t.Errorf("HasValueReactive = nil")
	}
	if current.Label() != any(SelectNULL) {
		t.Errorf("SelectCurrent.Init default label = %v", current.Label())
	}
	var nilCurrent *SelectCurrent
	nilCurrent.Update("x")
	overlay := &SelectOverlay{}
	overlay.Init(nil)
	overlay.initSelectOverlay(nil, true, nil)
	if overlay.DOMCSSTypeName() != "SelectOverlay" {
		t.Errorf("SelectOverlay type = %q", overlay.DOMCSSTypeName())
	}

	// findSearchMatch branches with nil, nil text, text value and bad prompts.
	searchOverlay := NewSelectOverlay()
	searchOverlay.mu.Lock()
	searchOverlay.options = []*Option{
		nil,
		{Prompt: (*richcore.Text)(nil)},
		{Prompt: *richcore.NewText("abc")},
		{Prompt: 42},
		{Prompt: "ABC"},
	}
	searchOverlay.mu.Unlock()
	if got := searchOverlay.findSearchMatch("b"); got == nil || *got != 2 {
		t.Errorf("findSearchMatch = %v, want 2", got)
	}
	if got := searchOverlay.findSearchMatch("zzz"); got != nil {
		t.Errorf("findSearchMatch no match = %v", got)
	}
	searchOverlay.OnOptionListOptionSelected(nil)
	searchOverlay.OnOptionListOptionHighlighted(nil)

	// Tooltip option and message control.
	withTooltip, err := NewSelectChecked(
		[]SelectOption{{Prompt: "a", Value: 1}},
		WithSelectTooltip("tip"),
	)
	if err != nil {
		t.Errorf("NewSelectChecked tooltip error = %v", err)
	}
	if withTooltip == nil {
		t.Errorf("NewSelectChecked tooltip returned nil")
	}
	var changed *SelectChanged
	if changed.Control() != nil {
		t.Errorf("nil SelectChanged.Control != nil")
	}

	// Init and reactive getters.
	initialised := &Select{}
	initialised.Init(nil)
	if initialised.DOMAllowSelect() {
		t.Errorf("Select DOMAllowSelect = true")
	}
	sel, err := NewSelectChecked([]SelectOption{{Prompt: "a", Value: 1}})
	if err != nil {
		t.Fatalf("NewSelectChecked error: %v", err)
	}
	if sel.ExpandedReactive() == nil || sel.PromptReactive() == nil || sel.ValueReactive() == nil || sel.CompactReactive() == nil {
		t.Errorf("Select reactive getters returned nil")
	}
	// setupOptionsRenderables without an overlay and initSelectedOption
	// without allow_blank.
	sel.setupOptionsRenderables()
	noBlank, err := NewSelectChecked(
		[]SelectOption{{Prompt: "a", Value: 1}},
		WithSelectAllowBlank(false),
	)
	if err != nil {
		t.Fatalf("NewSelectChecked no blank error: %v", err)
	}
	noBlank.initSelectedOption(SelectNULL)
	if got := noBlank.Value(); got != 1 {
		t.Errorf("initSelectedOption no blank = %v", got)
	}

	// Base dispatch paths on a zero value.
	var zeroSelect Select
	zeroSelect.dispatchWatchValue(nil)
	zeroSelect.dispatchWatchExpanded(false)
	zeroSelect.dispatchWatchPrompt("p")

	// SetValue re-panics non-select panics and Clear surfaces other errors.
	panicSel, err := NewSelectChecked([]SelectOption{{Prompt: "a", Value: 1}})
	if err != nil {
		t.Fatalf("NewSelectChecked panic sel error: %v", err)
	}
	panicSel.valueReactive.Validate(func(any) any { panic("boom") })
	func() {
		defer func() {
			if recovered := recover(); recovered != "boom" {
				t.Errorf("SetValue recovered = %v, want boom", recovered)
			}
		}()
		_ = panicSel.SetValue(1)
	}()
	readonlySel, err := NewSelectChecked([]SelectOption{{Prompt: "a", Value: 1}})
	if err != nil {
		t.Fatalf("NewSelectChecked readonly sel error: %v", err)
	}
	if computeErr := readonlySel.ValueReactive().Compute(func() any { return 1 }); computeErr == nil {
		if clearErr := readonlySel.Clear(); clearErr == nil || errorsIsInvalidSelect(clearErr) {
			t.Errorf("Clear with read-only reactive = %v", clearErr)
		}
	}

	// SetOptions error, nil update-selection event and out-of-range selection.
	emptySel, err := NewSelectChecked(nil)
	if err != nil {
		t.Fatalf("NewSelectChecked empty error: %v", err)
	}
	emptySel.allowBlank = false
	if err := emptySel.SetOptions(nil); err == nil {
		t.Errorf("SetOptions empty no-blank should error")
	}
	emptySel.OnSelectOverlayUpdateSelection(nil)
	emptySel.OnSelectOverlayUpdateSelection(NewSelectOverlayUpdateSelection(-1))
	emptySel.OnSelectOverlayUpdateSelection(NewSelectOverlayUpdateSelection(99))

	// Alias constructor.
	if got := SelectFromValues([]any{1, 2}); got == nil {
		t.Errorf("SelectFromValues returned nil")
	}
}

func TestCoverageSelectAppPrompt(t *testing.T) {
	sel, err := NewSelectChecked(
		[]SelectOption{{Prompt: "a", Value: 1}},
		WithSelectAllowBlank(false),
	)
	if err != nil {
		t.Fatalf("NewSelectChecked error: %v", err)
	}
	app := wllNewApp(sel)
	wllRunApp(t, app, 20, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if err := sel.SetPrompt("changed"); err != nil {
				t.Errorf("SetPrompt error = %v", err)
			}
			sel.current = nil
			if err := sel.SetPrompt("changed-again"); err != nil {
				t.Errorf("SetPrompt without current error = %v", err)
			}
		})
		return nil
	})
}

func errorsIsInvalidSelect(err error) bool {
	invalidSelectValueError := &InvalidSelectValueError{}
	ok := errors.As(err, &invalidSelectValueError)
	return ok
}

func TestCoverageTreeHelpers(t *testing.T) {
	// treeLine guide width with empty path.
	if got := (treeLine{}).guideWidth(2, true); got != 0 {
		t.Errorf("empty treeLine guideWidth = %d", got)
	}

	// Sibling panics when parent's children do not include node.
	parent := &TreeNode{}
	orphan := &TreeNode{parent: parent}
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("NextSibling should panic")
			}
		}()
		orphan.NextSibling()
	}()
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("PreviousSibling should panic")
			}
		}()
		orphan.PreviousSibling()
	}()

	// removeInternal without a parent panics.
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("removeInternal without parent should panic")
			}
		}()
		orphan.parent = nil
		orphan.removeInternal()
	}()

	// pyInsert clamps negative and too-large indexes.
	if got := pyInsert([]int{1, 2}, -5, 0); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Errorf("pyInsert negative = %v", got)
	}
	if got := pyInsert([]int{1}, 10, 2); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Errorf("pyInsert too large = %v", got)
	}

	// Init hooks with nil owner.
	initTree := &Tree{}
	initTree.Init(nil)
	initTree2 := &Tree{}
	initTree2.InitTree(nil, "", nil)

	// treeTextFromAny invalid markup panics.
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("invalid markup should panic")
			}
		}()
		treeTextFromAny("[/]")
	}()

	// Dispatch base paths with the owner cleared so widgetCallOverride fails.
	tree := NewTree("root", nil)
	child := tree.Root.Add("child", nil)
	tree.SetOwner(nil)
	tree.dispatchWatchShowRoot(true)
	tree.dispatchWatchGuideDepth(4)
	tree.dispatchWatchHoverLine(-1, -1)
	tree.dispatchWatchCursorLine(-1, -1)
	if got := tree.dispatchValidateCursorLine(0); got != 0 {
		t.Errorf("dispatchValidateCursorLine = %d", got)
	}
	if got := tree.dispatchValidateGuideDepth(99); got != 10 {
		t.Errorf("dispatchValidateGuideDepth = %d", got)
	}
	if got := tree.callGetLabelWidth(child); got < 0 {
		t.Errorf("callGetLabelWidth = %d", got)
	}

	// Scroll helpers early returns.
	tree.ScrollToLine(99)
	tree.ScrollToNode(nil)

	// refreshNode boundary branches.
	tree.build()
	tree.scrollYReactive.SetRaw(-5)
	tree.refreshNode(child)
	tree.scrollYReactive.SetRaw(100)
	tree.refreshNode(child)

	// OnIdle with nil lock.
	lockedTree := tree.lock
	tree.lock = nil
	tree.OnIdle(nil)
	tree.lock = lockedTree

	// treeGuideChars with empty guide lines (restoring the global map).
	savedDefault := TreeLines["default"]
	TreeLines["default"] = [4]string{"", "", "", ""}
	func() {
		defer func() { TreeLines["default"] = savedDefault }()
		_ = tree.SetShowGuides(true)
		_ = tree.treeGuideChars(richstyle.Style{}, false)
	}()
	savedGuideDepth := tree.guideDepthReactive.Value
	tree.guideDepthReactive.Value = 0
	_ = tree.treeGuideChars(richstyle.Style{}, false)
	tree.guideDepthReactive.Value = savedGuideDepth

	// OnClick with nil lock and no meta.
	lockedTree = tree.lock
	tree.lock = nil
	tree.OnClick(&Click{})
	tree.lock = lockedTree

	// ActionCursorNextSibling on the last child moves to the parent's next
	// sibling (nil).
	lastChild := tree.Root.Add("last", nil)
	tree.build()
	_ = tree.SetCursorLine(lastChild.Line())
	tree.ActionCursorNextSibling()
	_ = tree.SetCursorLine(child.Line())
	tree.ActionCursorNextSibling()

	// treeMetaInt numeric conversions.
	metaCases := []struct {
		value any
		want  int
	}{
		{NodeID(3), 3},
		{int8(4), 4},
		{int16(5), 5},
		{int32(6), 6},
		{int64(7), 7},
		{uint(8), 8},
		{uint8(9), 9},
		{uint16(10), 10},
		{uint32(11), 11},
		{uint64(12), 12},
		{float32(13), 13},
		{float64(14), 14},
	}
	for _, tc := range metaCases {
		if got, ok := treeMetaInt(map[string]any{"v": tc.value}, "v"); !ok || got != tc.want {
			t.Errorf("treeMetaInt(%T) = (%d, %v)", tc.value, got, ok)
		}
	}

	// treeJSONNumber paths.
	if got := treeJSONNumber(json.Number("42")); got != 42 {
		t.Errorf("treeJSONNumber(42) = %v", got)
	}
	if got := treeJSONNumber(json.Number("99999999999999999999999999")); got == nil {
		t.Errorf("treeJSONNumber huge = nil")
	}
	if got := treeJSONNumber(json.Number("1e999")); got != "1e999" {
		t.Errorf("treeJSONNumber invalid = %v", got)
	}

	// treeJSONRepr numeric and default cases.
	reprCases := []any{
		int8(1), int16(1), int32(1), int64(1),
		uint(1), uint8(1), uint16(1), uint32(1), uint64(1),
		float32(1.5), float64(2.5), json.Number("3"),
	}
	for _, value := range reprCases {
		if got := treeJSONRepr(value); got == "" {
			t.Errorf("treeJSONRepr(%T) empty", value)
		}
	}
	if got := treeJSONRepr(struct{ X int }{1}); got == "" {
		t.Errorf("treeJSONRepr(default) empty")
	}

	// Malformed JSON decoding branches.
	malformed := []string{
		`{"a":}`,
		`{"a" 1}`,
		`{"a":1`,
		`[1`,
		`]`,
		`{`,
		`[`,
	}
	for _, input := range malformed {
		_, _ = decodeTreeJSON([]byte(input))
	}

	// AddJSON panics on invalid raw JSON data.
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("AddJSON raw bytes should panic")
			}
		}()
		tree.AddJSON([]byte("{bad"))
	}()
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("AddJSON RawMessage should panic")
			}
		}()
		tree.AddJSON(json.RawMessage("{bad"))
	}()
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("AddJSON invalid markup key should panic")
			}
		}()
		tree.AddJSON([]byte(`{"[/]": 1}`))
	}()
}

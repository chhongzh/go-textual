package textual

import (
	"errors"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	txcss "github.com/chhongzh/go-textualize/css"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txnavigation "github.com/chhongzh/go-textualize/navigation"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txrender "github.com/chhongzh/go-textualize/render"
)

// These tests cover edge branches in widgets_list_view.go and
// widgets_option_list.go.

type ccwLVItemWrapper struct {
	*ListItem
}

type ccwLVOverride struct {
	ListView
}

func (n *ccwLVOverride) ValidateIndex(index *int) int {
	if index == nil {
		return 0
	}
	return *index
}

func (n *ccwLVOverride) WatchIndex(oldIndex, newIndex *int) {}

type ccwBadComposeList struct {
	ListView
}

func (n *ccwBadComposeList) Compose() int { return 1 }

type ccwOneComposeList struct {
	ListView
}

func (n *ccwOneComposeList) Compose() []any {
	return []any{NewListItem(NewLabel("a"), WithID("one"))}
}

type ccwNilVisualPrompt struct{}

func (ccwNilVisualPrompt) Visualize() Visual { return nil }

type ccwVisualPrompt struct{}

func (ccwVisualPrompt) Visualize() Visual { return ccwNilStripVisual{} }

type ccwNilStripVisual struct{}

func (ccwNilStripVisual) RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip {
	return []*txrender.Strip{nil}
}
func (ccwNilStripVisual) GetOptimalWidth(rules txcss.RulesMap, containerWidth int) int { return 1 }
func (ccwNilStripVisual) GetMinimalWidth(rules txcss.RulesMap) int                     { return 1 }
func (ccwNilStripVisual) GetHeight(rules txcss.RulesMap, width int) int                { return 1 }

func TestCoverageListViewHelpersAndNil(t *testing.T) {
	// Optional value conversions.
	if got := widgetOptIntOfPtr(nil); got.valid {
		t.Errorf("widgetOptIntOfPtr(nil) = %+v", got)
	}
	five := 5
	if got := widgetOptIntOfPtr(&five); !got.valid || got.value != 5 {
		t.Errorf("widgetOptIntOfPtr(*int) = %+v", got)
	}
	if got := widgetOptIntOf(7); !got.valid || got.value != 7 {
		t.Errorf("widgetOptIntOf(int) = %+v", got)
	}
	if got := widgetOptFloatOfPtr(nil); got.valid {
		t.Errorf("widgetOptFloatOfPtr(nil) = %+v", got)
	}
	half := 0.5
	if got := widgetOptFloatOfPtr(&half); !got.valid || got.value != 0.5 {
		t.Errorf("widgetOptFloatOfPtr(*float64) = %+v", got)
	}
	if got := widgetOptFloatOf(1.5); !got.valid || got.value != 1.5 {
		t.Errorf("widgetOptFloatOf(float64) = %+v", got)
	}

	// Typed override dispatch.
	override := &ccwLVOverride{}
	override.Init(override)
	if got := override.dispatchValidateIndex(widgetOptIntOf(2)); !got.valid || got.value != 2 {
		t.Errorf("dispatched ValidateIndex override = %+v", got)
	}
	override.dispatchWatchIndex(widgetOptInt{}, widgetOptIntOf(1))

	// appendWidgetChildren flattens supported slice types.
	children := appendWidgetChildren(nil, []any{"a", []any{"b"}})
	children = appendWidgetChildren(children, []*Widget{{}})
	children = appendWidgetChildren(children, []*ListItem{NewListItem(NewLabel("y"))})
	if len(children) != 4 || children[0] != "a" || children[1] != "b" {
		t.Errorf("appendWidgetChildren = %v", children)
	}

	// Nil message receivers.
	var highlighted *ListViewHighlighted
	if highlighted.Control() != nil {
		t.Errorf("nil Highlighted.Control != nil")
	}
	var selected *ListViewSelected
	if selected.Control() != nil {
		t.Errorf("nil Selected.Control != nil")
	}

	// Pointer cloning.
	if cloneFloatPointer(nil) != nil {
		t.Errorf("cloneFloatPointer(nil) != nil")
	}
	original := 2.5
	cloned := cloneFloatPointer(&original)
	if cloned == nil || *cloned != 2.5 || cloned == &original {
		t.Errorf("cloneFloatPointer = %v", cloned)
	}

	// ListView Init with nil owner and nil option.
	list := &ListView{}
	list.Init(nil)
	if list.IndexReactive() == nil {
		t.Errorf("Init did not set index reactive")
	}
	_ = NewListView(nil)

	// Nil / uninitialised accessors.
	var nilList *ListView
	if nilList.Index() != nil || nilList.SetIndex(&five) != nil || nilList.Len() != 0 {
		t.Errorf("nil ListView accessors unexpected")
	}
	uninitialised := &ListView{}
	if uninitialised.Index() != nil || uninitialised.SetIndex(&five) != nil {
		t.Errorf("uninitialised ListView accessors unexpected")
	}
	if got := NewListView().IndexReactive(); got == nil {
		t.Errorf("IndexReactive = nil")
	}
	if owner := NewListView().ownerNode(); owner == nil {
		t.Errorf("ownerNode fallback = nil")
	}
	zeroList := &ListView{}
	if owner := zeroList.ownerNode(); owner != zeroList {
		t.Errorf("zero ownerNode = %v", owner)
	}

	// listItemFromNode variants.
	if listItemFromNode(nil) != nil {
		t.Errorf("listItemFromNode(nil) != nil")
	}
	item := NewListItem(NewLabel("x"))
	if got := listItemFromNode(item); got != item {
		t.Errorf("listItemFromNode(item) = %v", got)
	}
	wrapper := &ccwLVItemWrapper{ListItem: item}
	if got := listItemFromNode(wrapper); got != item {
		t.Errorf("listItemFromNode(wrapper) = %v", got)
	}
	if got := listItemFromNode(&struct{ X int }{}); got != nil {
		t.Errorf("listItemFromNode(plain struct) = %v", got)
	}

	// Direct mount validation paths.
	if err := widgetDirectMount("not-a-widget", nil); err == nil {
		t.Errorf("widgetDirectMount(non-widget) should error")
	}
	fresh := NewListView()
	if err := widgetDirectMount(fresh, nil); err != nil {
		t.Errorf("widgetDirectMount(empty) error = %v", err)
	}
	if err := widgetDirectMount(fresh, []any{NewListItem(NewLabel("a"))}); err == nil {
		t.Errorf("widgetDirectMount(unattached) should error")
	}

	// Deferred start helpers.
	if started, appBase, pump := widgetDeferredStartScope("not-a-widget", nil); started || appBase != nil || pump != nil {
		t.Errorf("widgetDeferredStartScope(non-widget) = (%v, %v, %v)", started, appBase, pump)
	}
	if started, appBase, pump := widgetDeferredStartScope(NewListView(), nil); started || appBase != nil || pump != nil {
		t.Errorf("widgetDeferredStartScope(nil app) = (%v, %v, %v)", started, appBase, pump)
	}
	widgetScheduleDeferredEnd(nil, nil)
	widgetScheduleDeferredEnd(&App{}, nil)
	if widgetPumpRunningOrStarting(nil) {
		t.Errorf("nil pump should not be running")
	}
	if widgetPumpRunningOrStarting(&MessagePump{}) {
		t.Errorf("empty pump should not be running")
	}
	widgetComposeOnScreenPump("not-a-widget")
	widgetDeferSubtreeAfterScreenResume("not-a-widget", nil)
	if started, appBase := listViewPostRegisterMount("not-a-widget", nil); started || appBase != nil {
		t.Errorf("listViewPostRegisterMount(non-widget) = (%v, %v)", started, appBase)
	}
	if started, appBase := listViewPostRegisterMount(NewListView(), nil); started || appBase != nil {
		t.Errorf("listViewPostRegisterMount(nil app) = (%v, %v)", started, appBase)
	}

	// Await remove helpers.
	if listViewWaitOnlyAwaitRemove(nil) != nil {
		t.Errorf("waitOnlyAwaitRemove(nil) != nil")
	}
	if err := listViewAwaitRemovalTasks(nil); err != nil {
		t.Errorf("awaitRemovalTasks(nil) = %v", err)
	}
	sentinel := errors.New("task failed")
	tasks := &AwaitRemove{Tasks: []txreactive.Awaitable{
		nil,
		AwaitableFunc(func() error { return nil }),
		AwaitableFunc(func() error { return sentinel }),
	}}
	if err := listViewAwaitRemovalTasks(tasks); !errors.Is(err, sentinel) {
		t.Errorf("awaitRemovalTasks error = %v", err)
	}

	// runOnScreenPump with nil callback and unmounted widget.
	unmounted := NewListView()
	unmounted.runOnScreenPump(nil)
	called := false
	unmounted.runOnScreenPump(func() { called = true })
	if !called {
		t.Errorf("runOnScreenPump did not run callback")
	}

	// Compose error handling on unmounted widgets (no app, so handled quietly).
	badCompose := &ccwBadComposeList{}
	badCompose.Init(badCompose)
	widgetComposeOnScreenPump(badCompose)
	oneCompose := &ccwOneComposeList{}
	oneCompose.Init(oneCompose)
	widgetComposeOnScreenPump(oneCompose)

	// Action/message edge cases.
	NewListView().ActionSelectCursor()
	NewListView().OnListItemChildClicked(nil)
	NewListView().OnListItemChildClicked(NewListItemChildClicked(NewListItem(NewLabel("x"))))
}

func TestCoverageOptionListHelpers(t *testing.T) {
	// Error helpers.
	if got := NewOptionListError("boom").Error(); got != "boom" {
		t.Errorf("OptionListError = %q", got)
	}
	var nilErr *OptionListError
	if nilErr.Error() != "" {
		t.Errorf("nil OptionListError = %q", nilErr.Error())
	}
	var nilDup *DuplicateID
	if nilDup.Unwrap() != nil {
		t.Errorf("nil DuplicateID.Unwrap != nil")
	}
	var nilMissing *OptionDoesNotExist
	if nilMissing.Unwrap() != nil {
		t.Errorf("nil OptionDoesNotExist.Unwrap != nil")
	}

	// Option helpers and nil receivers.
	var nilOption *Option
	nilOption.SetPrompt("x")
	if nilOption.IsDivider() {
		t.Errorf("nil Option.IsDivider = true")
	}
	nilOption.SetDivider(true)
	if nilOption.String() != "Option(None)" {
		t.Errorf("nil Option.String = %q", nilOption.String())
	}
	if optionPromptRepr(nil) != "None" {
		t.Errorf("optionPromptRepr(nil) = %q", optionPromptRepr(nil))
	}
	var nilText *richcore.Text
	if optionPromptRepr(nilText) != "None" {
		t.Errorf("optionPromptRepr(nil text) = %q", optionPromptRepr(nilText))
	}
	text := richcore.NewText("hello")
	if got := optionPromptRepr(text); got != "Text('hello')" {
		t.Errorf("optionPromptRepr(text) = %q", got)
	}
	if got := optionPromptRepr(*text); got != "Text('hello')" {
		t.Errorf("optionPromptRepr(text value) = %q", got)
	}
	if got := optionPromptRepr(42); got != "42" {
		t.Errorf("optionPromptRepr(int) = %q", got)
	}
	option := NewOption("prompt", WithOptionID("id"), WithOptionDisabled(true))
	option.SetDivider(true)
	if got := option.String(); got == "" {
		t.Errorf("Option.String empty")
	}
	option.SetPrompt("new")
	if option.IsDivider() != true {
		t.Errorf("Option.IsDivider lost after SetPrompt")
	}

	// Message control nil receiver.
	var nilMessage *OptionListOptionMessage
	if nilMessage.Control() != nil {
		t.Errorf("nil OptionMessage.Control != nil")
	}
	if got := NewDuplicateID("x").Unwrap(); got == nil || got.Error() != "x" {
		t.Errorf("NewDuplicateID.Unwrap = %v", got)
	}
	msgList := NewOptionList("a")
	if got := NewOptionListOptionHighlighted(msgList, nil, 0).OptionListOptionMessage.Control(); got != msgList {
		t.Errorf("OptionMessage.Control = %v", got)
	}

	// Option constructors and widget options.
	list := NewOptionListWith(
		[]OptionListContent{nil, NewOption("a", WithOptionID("a")), "b"},
		nil,
		WithOptionListName("name"),
		WithOptionListID("list-id"),
		WithOptionListClasses("c1 c2"),
		WithOptionListDisabled(false),
		WithOptionListMarkup(false),
		WithOptionListCompact(true),
	)
	if list.ID() != "list-id" || !list.Compact() {
		t.Errorf("NewOptionListWith id=%q compact=%v", list.ID(), list.Compact())
	}
	if list.HighlightedReactive() == nil || list.MouseHoveringOverReactive() == nil || list.CompactReactive() == nil {
		t.Errorf("OptionList reactive getters returned nil")
	}
	if err := list.SetCompact(false); err != nil {
		t.Errorf("SetCompact error = %v", err)
	}
	if list.markup {
		t.Errorf("markup option was not applied")
	}
	if _, err := list.AddOptions([]OptionListContent{(*Option)(nil)}); err != nil {
		t.Errorf("typed nil option error = %v", err)
	}
	options := list.Options()
	if len(options) == 0 || !options[len(options)-1].IsDivider() {
		t.Errorf("typed nil option did not set divider on %v", options)
	}

	// Subclass Init with nil owner and duplicate initial IDs panic.
	initList := &OptionList{}
	initList.Init(nil)
	if initList.OptionCount() != 0 {
		t.Errorf("Init(nil) option count = %d", initList.OptionCount())
	}
	directOwner := &OptionList{}
	initOptionListWith(directOwner, nil, nil, nil, nil)
	if directOwner.OptionCount() != 0 {
		t.Errorf("initOptionListWith nil owner option count = %d", directOwner.OptionCount())
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("duplicate IDs in constructor should panic")
			}
		}()
		_ = NewOptionList(
			NewOption("a", WithOptionID("dup")),
			NewOption("b", WithOptionID("dup")),
		)
	}()

	// dispatch helpers on a zero value (no owner override).
	var zeroList OptionList
	if zeroList.dispatchValidateHighlighted(nil) != nil {
		t.Errorf("zero dispatchValidateHighlighted != nil")
	}
	zeroList.dispatchWatchHighlighted(nil)
	zeroList.dispatchPreRemoveOption(nil, 0)

	// dispatch helpers on a concrete list.
	post := NewOptionList("a", "b")
	post.dispatchValidateHighlighted(wllIntPtr(0))
	post.dispatchWatchHighlighted(nil)
	post.dispatchWatchHighlighted(wllIntPtr(0))
	post.dispatchPreRemoveOption(post.Options()[0], 0)

	// Validation and highlight edge cases.
	if got := NewOptionList().ValidateHighlighted(wllIntPtr(0)); got != nil {
		t.Errorf("ValidateHighlighted empty = %v", got)
	}
	if got := post.ValidateHighlighted(wllIntPtr(-5)); got == nil || *got != 0 {
		t.Errorf("ValidateHighlighted negative = %v", got)
	}
	disabledList := NewOptionList(NewOption("a", WithOptionDisabled(true)))
	disabledList.WatchHighlighted(wllIntPtr(0))
	disabledList.WatchHighlighted(wllIntPtr(5))

	// Nil accessors and out-of-range highlighted option.
	var nilList *OptionList
	if nilList.Options() != nil || nilList.OptionCount() != 0 {
		t.Errorf("nil OptionList accessors unexpected")
	}
	post.mu.Lock()
	post.options = nil
	post.mu.Unlock()
	if post.HighlightedOption() != nil {
		t.Errorf("HighlightedOption out of range should be nil")
	}
	if _, err := post.getVisualFromIndex(0); err == nil {
		t.Errorf("getVisualFromIndex out of range should error")
	}
	validVisualList := NewOptionList("a")
	if visual, err := validVisualList.getVisualFromIndex(0); err != nil || visual == nil {
		t.Errorf("getVisualFromIndex valid = (%v, %v)", visual, err)
	}

	// GetOptionIndex stale optionToIndex entry.
	stale := NewOptionList(NewOption("a", WithOptionID("stale")))
	stale.mu.Lock()
	delete(stale.optionToIndex, stale.options[0])
	stale.mu.Unlock()
	if _, err := stale.GetOptionIndex("stale"); err == nil {
		t.Errorf("GetOptionIndex stale mapping should error")
	}

	// removeOption unknown option and RemoveOption/Prompt error paths.
	list2 := NewOptionList("a")
	if _, err := list2.removeOption(&Option{}); err == nil {
		t.Errorf("removeOption unknown should error")
	}
	if _, err := list2.ReplaceOptionPromptAtIndex(9, "x"); err == nil {
		t.Errorf("ReplaceOptionPromptAtIndex invalid should error")
	}
	replace := NewOptionList(NewOption("a", WithOptionID("rid")))
	replace.mu.Lock()
	replace.options = nil
	replace.mu.Unlock()
	if _, err := replace.ReplaceOptionPrompt("rid", "new"); err == nil {
		t.Errorf("ReplaceOptionPrompt stale mapping should error")
	}

	// Cache snapshot accessors.
	cacheList := NewOptionList("a", "b")
	_ = cacheList.lines()
	cacheList.mu.Lock()
	cacheList.lineCache.heights[0] = 1
	cacheList.lineCache.indexToLine[0] = 0
	cacheList.mu.Unlock()
	if heights := cacheList.heights(); heights[0] != 1 {
		t.Errorf("heights = %v", heights)
	}
	if mapping := cacheList.indexToLine(); mapping[0] != 0 {
		t.Errorf("indexToLine = %v", mapping)
	}
	// getContentWidth and rendering with component padding and nil visuals.
	widthList := NewOptionList("a", "bb")
	if width := widthList.GetContentWidth(txgeom.Size{Width: 10}, txgeom.Size{Width: 10}); width <= 0 {
		t.Errorf("GetContentWidth = %d", width)
	}
	nilVisualList := NewOptionList(ccwNilVisualPrompt{}, "bbb")
	if width := nilVisualList.GetContentWidth(txgeom.Size{Width: 10}, txgeom.Size{Width: 10}); width <= 0 {
		t.Errorf("GetContentWidth with nil visual = %d", width)
	}
	compStyles := txcss.NewStyles()
	if err := compStyles.SetPadding(txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}); err != nil {
		t.Errorf("SetPadding error = %v", err)
	}
	paddedList := NewOptionList("a")
	paddedList.ComponentStyles()[OptionListOptionComponent] = txcss.NewRenderStyles(nil, compStyles, nil)
	_ = paddedList.getOptionRender(paddedList.Options()[0], NullStyle)
	visualList := NewOptionList(&Option{Prompt: ccwVisualPrompt{}})
	visualList.mu.Lock()
	visualList.lineCache.lines = []optionLine{{optionIndex: 0, lineOffset: 0}}
	visualList.mu.Unlock()
	if got := visualList.getLine(NullStyle, 0); got != nil {
		t.Errorf("getLine nil strip = %v", got)
	}

	// optionListMetaOption variants.
	if optionListMetaOption(nil) != nil || optionListMetaOption(map[string]any{}) != nil {
		t.Errorf("empty option meta should be nil")
	}
	if optionListMetaOption(map[string]any{"option": nil}) != nil {
		t.Errorf("nil option meta should be nil")
	}
	if got := optionListMetaOption(map[string]any{"option": int32(2)}); got == nil || *got != 2 {
		t.Errorf("int32 option meta = %v", got)
	}
	if got := optionListMetaOption(map[string]any{"option": int64(3)}); got == nil || *got != 3 {
		t.Errorf("int64 option meta = %v", got)
	}
	if got := optionListMetaOption(map[string]any{"option": float64(4)}); got == nil || *got != 4 {
		t.Errorf("float64 option meta = %v", got)
	}
	if got := optionListMetaOption(map[string]any{"option": "bad"}); got != nil {
		t.Errorf("bad option meta = %v", got)
	}

	// Mouse and click nil events.
	cacheList.OnClick(nil)
	cacheList.OnMouseMove(nil)

	// getVisualLocked panic on an invalid prompt.
	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("invalid prompt should panic")
			}
		}()
		_ = cacheList.getVisual(&Option{Prompt: make(chan int)})
	}()

	// getLine/RenderLine blank and out-of-range branches.
	lineList := NewOptionList("a")
	_ = lineList.getLine(NullStyle, 0)
	_ = lineList.RenderLine(0)
	lineList.mu.Lock()
	lineList.lineCache.lines = []optionLine{{optionIndex: 5, lineOffset: 0}}
	lineList.mu.Unlock()
	_ = lineList.getLine(NullStyle, 0)
	_ = lineList.RenderLine(0)
	lineList.mu.Lock()
	lineList.lineCache.lines = []optionLine{{optionIndex: 0, lineOffset: 99}}
	lineList.mu.Unlock()
	_ = lineList.getLine(NullStyle, 0)
	_ = lineList.RenderLine(0)

	// movePage early returns and ActionSelect invalid index.
	NewOptionList().movePage(txnavigation.DirectionForward)
	unmounted := NewOptionList("a", "b")
	unmounted.movePage(txnavigation.DirectionForward)
	invalid := NewOptionList("a")
	_ = invalid.SetHighlightedIndex(0)
	invalid.mu.Lock()
	invalid.options = nil
	invalid.mu.Unlock()
	invalid.ActionSelect()
}

func TestCoverageListViewAppEdges(t *testing.T) {
	for _, initial := range []int{-1, -100, 9} {
		items := append(wllDisabledListItems(), WithListViewInitialIndex(wllIntPtr(initial)))
		list := NewListView(items...)
		app := wllNewApp(list)
		wllRunApp(t, app, 40, 20, func(pilot *Pilot) error {
			if err := wllPause(pilot); err != nil {
				return err
			}
			wllPump(t, pilot, app.Screen(), func() {
				if initial == -1 {
					if complete, err := list.Pop(99); err == nil || complete != nil {
						t.Errorf("Pop(99) = (%v, %v), want error", complete, err)
					}
					if complete, err := list.Pop(-100); err == nil || complete != nil {
						t.Errorf("Pop(-100) = (%v, %v), want error", complete, err)
					}
					complete := list.RemoveItems([]int{99})
					if complete == nil {
						t.Errorf("RemoveItems(99) returned nil")
					} else if err := complete.Await(); !errors.Is(err, txcss.ErrListIndexOutOfRange) {
						t.Errorf("RemoveItems(99) error = %v", err)
					}
					dupA := NewListItem(NewLabel("a"), WithID("dup-id"))
					dupB := NewListItem(NewLabel("b"), WithID("dup-id"))
					if err := widgetDirectMount(list, []any{dupA, dupB}); err == nil {
						t.Errorf("duplicate IDs direct mount should error")
					}
				}
			})
			return nil
		})
	}
}

func TestCoverageOptionListAppEdges(t *testing.T) {
	list := NewOptionList("a", nil)
	app := wllNewApp(list)
	wllRunApp(t, app, 20, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			list.updateLines()
			_ = list.RenderLine(0)
			_ = list.RenderLines(txgeom.Region{X: 0, Y: 0, Width: 20, Height: 8})
		})
		return nil
	})
}

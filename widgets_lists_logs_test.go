package textual

// widgets_lists_logs_test.go tests ListView, ListItem, Log, RichLog,
// ProgressBar, Footer and Header.

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	richcore "github.com/chhongzh/go-rich/core"
	richpretty "github.com/chhongzh/go-rich/pretty"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func wllIntPtr(value int) *int { return &value }

func wllFloatPtr(value float64) *float64 { return &value }

func wllBoolPtr(value bool) *bool { return &value }

func wllFloatEqual(got, want float64) bool {
	diff := got - want
	if diff < 0 {
		diff = -diff
	}
	return diff < 1e-9
}

func wllDerefInt(value *int) string {
	if value == nil {
		return "<nil>"
	}
	return strconv.Itoa(*value)
}

// wllApp is a small test application which exposes configurable bindings,
// actions, messages and asset hooks.
type wllApp struct {
	App

	widgets     []any
	bindings    []txbinding.BindingType
	onMount     func()
	onReady     func()
	checkAction func(action string) *bool

	mu           sync.Mutex
	highlighted  []string
	selected     []string
	selectedIdx  []int
	alphaCount   atomic.Int32
	betaCount    atomic.Int32
	gammaCount   atomic.Int32
	deltaCount   atomic.Int32
	epsilonCount atomic.Int32
	quitCount    atomic.Int32
	bellCount    atomic.Int32
	keyCount     atomic.Int32
}

func wllNewApp(widgets ...any) *wllApp {
	app := &wllApp{widgets: widgets}
	app.Init(app)
	return app
}

func (a *wllApp) Compose() []any { return a.widgets }

func (a *wllApp) DOMBindings() []txbinding.BindingType {
	if a.bindings != nil {
		return append([]txbinding.BindingType(nil), a.bindings...)
	}
	return AppDefaultBindings()
}

func (a *wllApp) OnMount() {
	if a.onMount != nil {
		a.onMount()
	}
}

func (a *wllApp) OnReady() {
	if a.onReady != nil {
		a.onReady()
	}
}

func (a *wllApp) CheckAction(action string, params ...any) *bool {
	if a.checkAction != nil {
		return a.checkAction(action)
	}
	return wllBoolPtr(true)
}

func (a *wllApp) OnListViewHighlighted(message *ListViewHighlighted) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if message == nil || message.Item == nil {
		a.highlighted = append(a.highlighted, "<nil>")
		return
	}
	a.highlighted = append(a.highlighted, message.Item.ID())
}

func (a *wllApp) OnListViewSelected(message *ListViewSelected) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if message == nil || message.Item == nil {
		a.selected = append(a.selected, "<nil>")
		a.selectedIdx = append(a.selectedIdx, -1)
		return
	}
	a.selected = append(a.selected, message.Item.ID())
	a.selectedIdx = append(a.selectedIdx, message.Index)
}

func (a *wllApp) OnKey() { a.keyCount.Add(1) }

func (a *wllApp) ActionAlpha()   { a.alphaCount.Add(1) }
func (a *wllApp) ActionBeta()    { a.betaCount.Add(1) }
func (a *wllApp) ActionGamma()   { a.gammaCount.Add(1) }
func (a *wllApp) ActionDelta()   { a.deltaCount.Add(1) }
func (a *wllApp) ActionEpsilon() { a.epsilonCount.Add(1) }
func (a *wllApp) ActionQuit()    { a.quitCount.Add(1) }
func (a *wllApp) ActionToggle()  {}
func (a *wllApp) Bell()          { a.bellCount.Add(1) }

func (a *wllApp) highlightedIDs() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.highlighted...)
}

func (a *wllApp) selectedIDs() ([]string, []int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.selected...), append([]int(nil), a.selectedIdx...)
}

// wllRunApp creates a test application with the supplied size and runs body.
func wllRunApp(t *testing.T, app *wllApp, width, height int, body func(*Pilot) error) {
	t.Helper()
	if err := app.RunTest(body, WithRunTestSize(width, height)); err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// wllPause settles the app like Pilot.Pause, but first replaces the screen's
// update timer so its background goroutine cannot run OnTimerUpdate at the
// same time as Pilot's timer update. The core timer invokes Screen.OnTimerUpdate
// on the timer goroutine while Pilot invokes it on the screen pump; the Go
// styles/render caches are not safe for that overlap.
func wllPause(pilot *Pilot) error {
	if pilot == nil || pilot.App == nil {
		return fmt.Errorf("no app")
	}
	if _, err := pilot.WaitForScreen(); err != nil {
		return err
	}
	if err := WaitForIdle(pilot.Context(), WithMinSleep(0)); err != nil {
		return err
	}
	// Idle callbacks may mount widgets and start new pumps (for example a
	// Footer recompose); wait for those pumps to finish their pre-process
	// compose/mount work before driving layout on the screen pump.
	if _, err := pilot.WaitForScreen(); err != nil {
		return err
	}
	screen := appScreenBase(pilot.App.Screen())
	if screen == nil {
		return pilot.timerUpdate()
	}
	return pilot.runOnScreenPump(screen, func() {
		old := screen.updateTimer
		if old != nil {
			old.Stop()
			old.Wait()
		}
		screen.updateTimer = nil
		screen.OnTimerUpdate()
	})
}

// wllPump runs fn on the screen's message pump.
func wllPump(t *testing.T, pilot *Pilot, screen any, fn func()) {
	t.Helper()
	if err := pilot.runOnScreenPump(screen, fn); err != nil {
		t.Fatalf("runOnScreenPump: %v", err)
	}
}

// wllExportLines returns the rendered screen lines.
func wllExportLines(app *wllApp) []string {
	text := strings.TrimRight(app.ExportText(false), "\n")
	return strings.Split(text, "\n")
}

func wllContentPlain(content any) string {
	switch value := content.(type) {
	case *Content:
		if value == nil {
			return "<nil>"
		}
		return value.Plain()
	case Content:
		return value.Plain()
	case string:
		return value
	case *richcore.Text:
		if value == nil {
			return "<nil>"
		}
		return value.Plain()
	default:
		return fmt.Sprint(value)
	}
}

// wllDisabledListItems builds the disabled-item ListView used by the upstream
// initial_index and navigation tests.
func wllDisabledListItems() []any {
	disabled := map[int]bool{0: true, 2: true, 3: true, 6: true, 8: true}
	items := make([]any, 0, 9)
	for i := 0; i < 9; i++ {
		items = append(items, NewListItem(
			NewLabel(strconv.Itoa(i)),
			WithID("i"+strconv.Itoa(i)),
			WithDisabled(disabled[i]),
		))
	}
	return items
}

// ---------------------------------------------------------------------------
// ListView and ListItem
// ---------------------------------------------------------------------------

func TestWLLListViewInitialIndexTable(t *testing.T) {
	cases := []struct {
		initial int
		want    int
	}{
		{0, 1},
		{1, 1},
		{2, 4},
		{3, 4},
		{4, 4},
		{5, 5},
		{6, 7},
		{7, 7},
		{8, 1},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("initial_%d", tc.initial), func(t *testing.T) {
			items := wllDisabledListItems()
			items = append(items, WithListViewInitialIndex(wllIntPtr(tc.initial)))
			list := NewListView(items...)
			app := wllNewApp(list)
			wllRunApp(t, app, 40, 20, func(pilot *Pilot) error {
				if err := wllPause(pilot); err != nil {
					return err
				}
				wllPump(t, pilot, app.Screen(), func() {
					got := list.Index()
					if got == nil || *got != tc.want {
						t.Errorf("index = %s, want %d", wllDerefInt(got), tc.want)
					}
					if list.Len() != 9 {
						t.Errorf("Len() = %d, want 9", list.Len())
					}
					highlighted := list.HighlightedChild()
					if highlighted == nil || highlighted.ID() != "i"+strconv.Itoa(tc.want) {
						t.Errorf("HighlightedChild() = %v, want item %d", highlighted, tc.want)
					}
				})
				return nil
			})
		})
	}
}

func TestWLLListViewInitialIndexNone(t *testing.T) {
	list := NewListView(
		NewListItem(NewLabel("0"), WithID("i0")),
		NewListItem(NewLabel("1"), WithID("i1")),
		WithListViewInitialIndex(nil),
	)
	app := wllNewApp(list)
	wllRunApp(t, app, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := list.Index(); got != nil {
				t.Errorf("index = %s, want nil", wllDerefInt(got))
			}
			if list.HighlightedChild() != nil {
				t.Errorf("HighlightedChild() = %v, want nil", list.HighlightedChild())
			}
		})
		return nil
	})
}

func TestWLLListViewKeyboardNavigationWithDisabledItems(t *testing.T) {
	items := wllDisabledListItems()
	list := NewListView(items...)
	app := wllNewApp(list)
	wllRunApp(t, app, 40, 20, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() { app.SetFocus(list) })
		if err := wllPause(pilot); err != nil {
			return err
		}
		for i := 0; i < 5; i++ {
			if err := pilot.Press("down"); err != nil {
				return err
			}
		}
		for i := 0; i < 5; i++ {
			if err := pilot.Press("up"); err != nil {
				return err
			}
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		want := []string{"i1", "i4", "i5", "i7", "i5", "i4", "i1"}
		if got := app.highlightedIDs(); !reflect.DeepEqual(got, want) {
			t.Errorf("highlighted = %v, want %v", got, want)
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := list.Index(); got == nil || *got != 1 {
				t.Errorf("final index = %s, want 1", wllDerefInt(got))
			}
		})
		return nil
	})
}

func TestWLLListViewNavigationEdgesAndSelection(t *testing.T) {
	list := NewListView(
		NewListItem(NewLabel("0"), WithID("i0")),
		NewListItem(NewLabel("1"), WithID("i1")),
		NewListItem(NewLabel("2"), WithID("i2")),
		WithListViewInitialIndex(nil),
	)
	app := wllNewApp(list)
	wllRunApp(t, app, 30, 12, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		// Cursor down from nil selects the first item.
		wllPump(t, pilot, app.Screen(), func() { list.ActionCursorDown() })
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := list.Index(); got == nil || *got != 0 {
				t.Errorf("after down from nil index = %s, want 0", wllDerefInt(got))
			}
		})
		// Cursor up at the top does not wrap.
		wllPump(t, pilot, app.Screen(), func() { list.ActionCursorUp() })
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := list.Index(); got == nil || *got != 0 {
				t.Errorf("up at top index = %s, want 0 (no wrap)", wllDerefInt(got))
			}
		})
		// Run the action on the list's own pump, as a key binding would; a
		// message posted directly from another pump records that pump as its
		// sender and stops bubbling at the screen.
		if err := pilotRunOnPump(context.Background(), &list.MessagePump, func() {
			list.ActionSelectCursor()
		}); err != nil {
			return err
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		selected, indices := app.selectedIDs()
		if !reflect.DeepEqual(selected, []string{"i0"}) || !reflect.DeepEqual(indices, []int{0}) {
			t.Errorf("selected = %v indices=%v, want [0] [0]", selected, indices)
		}
		// Clear index then cursor up selects the last item.
		wllPump(t, pilot, app.Screen(), func() {
			_ = list.SetIndex(nil)
			list.ActionCursorUp()
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := list.Index(); got == nil || *got != 2 {
				t.Errorf("up from nil index = %s, want 2", wllDerefInt(got))
			}
			// Cursor down at end stays at end.
			list.ActionCursorDown()
			if got := list.Index(); got == nil || *got != 2 {
				t.Errorf("down at end index = %s, want 2", wllDerefInt(got))
			}
		})
		return nil
	})
}

func TestWLLListViewEnterSelectsItem(t *testing.T) {
	list := NewListView(
		NewListItem(NewLabel("one"), WithID("ione")),
		NewListItem(NewLabel("two"), WithID("itwo")),
	)
	app := wllNewApp(list)
	wllRunApp(t, app, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() { app.SetFocus(list) })
		if err := pilot.Press("down", "enter"); err != nil {
			return err
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		selected, indices := app.selectedIDs()
		if !reflect.DeepEqual(selected, []string{"itwo"}) || !reflect.DeepEqual(indices, []int{1}) {
			t.Errorf("selected = %v indices=%v, want [itwo] [1]", selected, indices)
		}
		return nil
	})
}

func TestWLLListViewClickAndHover(t *testing.T) {
	label0 := NewLabel("zero")
	label1 := NewLabel("one")
	item0 := NewListItem(label0, WithID("i0"))
	item1 := NewListItem(label1, WithID("i1"))
	list := NewListView(item0, item1)
	app := wllNewApp(list)
	wllRunApp(t, app, 30, 12, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		// Hover over the first item sets -hovered; leaving removes it.
		if ok, err := pilot.HoverWidget(item0); err != nil {
			return err
		} else if !ok {
			t.Logf("hover did not hit item0 directly (label may be under pointer)")
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			item0.OnEnter(&Enter{})
			item0.OnLeave(&Leave{})
			item1.OnEnter(&Enter{})
			item1.OnLeave(&Leave{})
		})
		// Click the second item's label; ListItem.OnClick posts _ChildClicked
		// (children's Click bubbles), which ListView turns into Selected.
		ok, err := pilot.Click(label1)
		if err != nil {
			return err
		}
		if !ok {
			// The item itself may be the topmost widget at the offset.
			ok, err = pilot.Click(item1)
			if err != nil {
				return err
			}
		}
		if !ok {
			// Still exercise the handler directly if layout hit testing is
			// obscured by the label.
			wllPump(t, pilot, app.Screen(), func() { item1.OnClick(&Click{}) })
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := list.Index(); got == nil || *got != 1 {
				t.Errorf("index after click = %s, want 1", wllDerefInt(got))
			}
			if !item1.Highlighted() || item0.Highlighted() {
				t.Errorf("highlighted state item0=%v item1=%v, want false/true", item0.Highlighted(), item1.Highlighted())
			}
			if !item1.HasClass("-highlight") {
				t.Errorf("item1 classes = %v, want -highlight", item1.Classes())
			}
			if !list.HasFocus() {
				t.Errorf("list should be focused after clicking item")
			}
		})
		selected, indices := app.selectedIDs()
		if !reflect.DeepEqual(selected, []string{"i1"}) || !reflect.DeepEqual(indices, []int{1}) {
			t.Errorf("selected = %v indices=%v, want [i1] [1]", selected, indices)
		}
		return nil
	})
}

func TestWLLListViewMutationMethods(t *testing.T) {
	list := NewListView()
	app := wllNewApp(list)
	wllRunApp(t, app, 30, 15, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		var err error
		wllPump(t, pilot, app.Screen(), func() {
			_, err = list.Append(NewListItem(NewLabel("a"), WithID("ia")))
		})
		if err != nil {
			return err
		}
		if _, waitErr := pilot.WaitForScreen(2); waitErr != nil {
			return waitErr
		}
		if pauseErr := wllPause(pilot); pauseErr != nil {
			return pauseErr
		}
		wllPump(t, pilot, app.Screen(), func() {
			if list.Len() != 1 {
				t.Errorf("Len after Append = %d, want 1", list.Len())
			}
			_, err = list.Extend(
				NewListItem(NewLabel("b"), WithID("ib")),
				NewListItem(NewLabel("c"), WithID("ic")),
			)
		})
		if err != nil {
			return err
		}
		if _, waitErr := pilot.WaitForScreen(2); waitErr != nil {
			return waitErr
		}
		if pauseErr := wllPause(pilot); pauseErr != nil {
			return pauseErr
		}
		wllPump(t, pilot, app.Screen(), func() {
			if list.Len() != 3 {
				t.Errorf("Len after Extend = %d, want 3", list.Len())
			}
			_, err = list.Insert(1, NewListItem(NewLabel("x"), WithID("ix")))
		})
		if err != nil {
			return err
		}
		if _, waitErr := pilot.WaitForScreen(2); waitErr != nil {
			return waitErr
		}
		if pauseErr := wllPause(pilot); pauseErr != nil {
			return pauseErr
		}
		wllPump(t, pilot, app.Screen(), func() {
			if list.Len() != 4 {
				t.Errorf("Len after Insert = %d, want 4", list.Len())
			}
			ids := make([]string, 0, list.Len())
			for _, item := range list.listViewItems() {
				ids = append(ids, item.ID())
			}
			want := []string{"ia", "ix", "ib", "ic"}
			if !reflect.DeepEqual(ids, want) {
				t.Errorf("item order = %v, want %v", ids, want)
			}
			_ = list.Clear()
		})
		if _, waitErr := pilot.WaitForScreen(2); waitErr != nil {
			return waitErr
		}
		if pauseErr := wllPause(pilot); pauseErr != nil {
			return pauseErr
		}
		wllPump(t, pilot, app.Screen(), func() {
			if list.Len() != 0 {
				t.Errorf("Len after Clear = %d, want 0", list.Len())
			}
			if list.Index() != nil {
				t.Errorf("Index after Clear = %s, want nil", wllDerefInt(list.Index()))
			}
		})
		return nil
	})
}

func TestWLLListViewPopEmptyAndInvalid(t *testing.T) {
	list := NewListView()
	if complete, err := list.Pop(); err == nil || complete != nil {
		t.Fatalf("Pop on empty list = (%v, %v), want (nil, error)", complete, err)
	} else if !strings.Contains(err.Error(), "pop from empty list") {
		t.Errorf("Pop error = %q, want substring pop from empty list", err.Error())
	}
	list2 := NewListView(
		NewListItem(NewLabel("a"), WithID("ia")),
		NewListItem(NewLabel("b"), WithID("ib")),
	)
	if complete, err := list2.Pop(5); err == nil || complete != nil {
		t.Fatalf("Pop(5) = (%v, %v), want (nil, error)", complete, err)
	}
	if complete, err := list2.Pop(-5); err == nil || complete != nil {
		t.Fatalf("Pop(-5) = (%v, %v), want (nil, error)", complete, err)
	}
}

func TestWLLListViewPopUpdatesIndexAndHighlighting(t *testing.T) {
	cases := []struct {
		name          string
		initialIndex  int
		popIndex      *int
		wantIndex     int
		wantHighlight []string
	}{
		{"remove highlighted item", 2, wllIntPtr(2), 2, []string{"i2", "i3"}},
		{"remove first item when highlighted", 0, wllIntPtr(0), 0, []string{"i0", "i1"}},
		{"remove last item when highlighted", 8, nil, 7, []string{"i8", "i7"}},
		{"remove item before highlighted index", 4, wllIntPtr(2), 3, []string{"i4", "i4"}},
		{"remove item after highlighted index", 4, wllIntPtr(-2), 4, []string{"i4"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items := make([]any, 0, 9)
			for i := 0; i < 9; i++ {
				items = append(items, NewListItem(NewLabel(strconv.Itoa(i)), WithID("i"+strconv.Itoa(i))))
			}
			items = append(items, WithListViewInitialIndex(wllIntPtr(tc.initialIndex)))
			list := NewListView(items...)
			app := wllNewApp(list)
			wllRunApp(t, app, 40, 20, func(pilot *Pilot) error {
				if err := wllPause(pilot); err != nil {
					return err
				}
				var complete *AwaitComplete
				var err error
				wllPump(t, pilot, app.Screen(), func() {
					if tc.popIndex == nil {
						complete, err = list.Pop()
					} else {
						complete, err = list.Pop(*tc.popIndex)
					}
				})
				if err != nil {
					return err
				}
				if complete != nil {
					if err := complete.Await(); err != nil {
						return err
					}
				}
				if err := wllPause(pilot); err != nil {
					return err
				}
				wllPump(t, pilot, app.Screen(), func() {
					if list.Len() != 8 {
						t.Errorf("Len = %d, want 8", list.Len())
					}
					if got := list.Index(); got == nil || *got != tc.wantIndex {
						t.Errorf("index = %s, want %d", wllDerefInt(got), tc.wantIndex)
					}
					item := list.listViewItems()[tc.wantIndex]
					if !item.Highlighted() {
						t.Errorf("item at %d not highlighted", tc.wantIndex)
					}
					if !item.HasClass("-highlight") {
						t.Errorf("item at %d classes = %v, want -highlight", tc.wantIndex, item.Classes())
					}
				})
				if got := app.highlightedIDs(); !reflect.DeepEqual(got, tc.wantHighlight) {
					t.Errorf("highlighted = %v, want %v", got, tc.wantHighlight)
				}
				return nil
			})
		})
	}
}

func TestWLLListViewRemoveItemsUpdatesIndexAndHighlighting(t *testing.T) {
	cases := []struct {
		name          string
		initialIndex  int
		removeIndices []int
		wantIndex     *int
		wantHighlight []string
		wantLen       int
	}{
		{"remove highlighted item", 2, []int{2}, wllIntPtr(2), []string{"i2", "i3"}, 8},
		{"remove first item when highlighted", 0, []int{0}, wllIntPtr(0), []string{"i0", "i1"}, 8},
		{"remove last item when highlighted", 8, []int{-1}, wllIntPtr(7), []string{"i8", "i7"}, 8},
		{"remove items before highlighted", 4, []int{2, 1}, wllIntPtr(2), []string{"i4", "i4"}, 7},
		{"remove items after highlighted", 4, []int{-2, 5}, wllIntPtr(4), []string{"i4"}, 7},
		{"remove all items", 4, []int{0, 1, 2, 3, 4, 5, 6, 7, 8}, nil, []string{"i4", "<nil>"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items := make([]any, 0, 9)
			for i := 0; i < 9; i++ {
				items = append(items, NewListItem(NewLabel(strconv.Itoa(i)), WithID("i"+strconv.Itoa(i))))
			}
			items = append(items, WithListViewInitialIndex(wllIntPtr(tc.initialIndex)))
			list := NewListView(items...)
			app := wllNewApp(list)
			wllRunApp(t, app, 40, 20, func(pilot *Pilot) error {
				if err := wllPause(pilot); err != nil {
					return err
				}
				var complete *AwaitComplete
				wllPump(t, pilot, app.Screen(), func() {
					complete = list.RemoveItems(tc.removeIndices)
				})
				if complete != nil {
					if err := complete.Await(); err != nil {
						return err
					}
				}
				if err := wllPause(pilot); err != nil {
					return err
				}
				wllPump(t, pilot, app.Screen(), func() {
					if list.Len() != tc.wantLen {
						t.Errorf("Len = %d, want %d", list.Len(), tc.wantLen)
					}
					got := list.Index()
					if tc.wantIndex == nil {
						if got != nil {
							t.Errorf("index = %s, want nil", wllDerefInt(got))
						}
					} else if got == nil || *got != *tc.wantIndex {
						t.Errorf("index = %s, want %d", wllDerefInt(got), *tc.wantIndex)
					}
					if tc.wantIndex != nil && tc.wantLen > 0 {
						item := list.listViewItems()[*tc.wantIndex]
						if !item.Highlighted() {
							t.Errorf("item at %d not highlighted", *tc.wantIndex)
						}
					}
				})
				if got := app.highlightedIDs(); !reflect.DeepEqual(got, tc.wantHighlight) {
					t.Errorf("highlighted = %v, want %v", got, tc.wantHighlight)
				}
				return nil
			})
		})
	}
}

func TestWLLListViewValidateAndOptions(t *testing.T) {
	list := NewListView(WithID("list"), WithClasses("a b"), WithDisabled(false))
	if list.DOMCSSTypeName() != "ListView" {
		t.Errorf("DOMCSSTypeName = %q, want ListView", list.DOMCSSTypeName())
	}
	if list.DOMCanFocus() != true || list.DOMCanFocusChildren() != false || list.DOMAllowMaximize() != true {
		t.Errorf("ListView focus/maximize config unexpected")
	}
	if bindings := list.DOMBindings(); len(bindings) != 3 {
		t.Errorf("DOMBindings len = %d, want 3", len(bindings))
	}
	// Empty list validate_index returns nil.
	if got := list.ValidateIndex(wllIntPtr(0)); got != nil {
		t.Errorf("ValidateIndex on empty = %s, want nil", wllDerefInt(got))
	}
	list2 := NewListView(
		NewListItem(NewLabel("a"), WithID("ia")),
		NewListItem(NewLabel("b"), WithID("ib")),
		NewListItem(NewLabel("c"), WithID("ic")),
	)
	app := wllNewApp(list2)
	wllRunApp(t, app, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			cases := []struct {
				input *int
				want  *int
			}{
				{nil, nil},
				{wllIntPtr(-3), wllIntPtr(0)},
				{wllIntPtr(-1), wllIntPtr(0)},
				{wllIntPtr(0), wllIntPtr(0)},
				{wllIntPtr(1), wllIntPtr(1)},
				{wllIntPtr(2), wllIntPtr(2)},
				{wllIntPtr(9), wllIntPtr(2)},
			}
			for _, tc := range cases {
				got := list2.ValidateIndex(tc.input)
				if wllDerefInt(got) != wllDerefInt(tc.want) {
					t.Errorf("ValidateIndex(%s) = %s, want %s", wllDerefInt(tc.input), wllDerefInt(got), wllDerefInt(tc.want))
				}
			}
		})
		return nil
	})
	// ListItem defaults.
	item := NewListItem(NewLabel("child"))
	if item.DOMCSSTypeName() != "ListItem" || item.DOMCanFocus() != false {
		t.Errorf("ListItem DOM config unexpected")
	}
	if item.Highlighted() {
		t.Errorf("new ListItem highlighted = true, want false")
	}
	var _ any = NewListItemChildClicked(item)
	if meta := MessageMetaFor(&ListItemChildClicked{}); !meta.Bubble || meta.HandlerName != "on_list_item__child_clicked" {
		t.Errorf("ListItemChildClicked meta = %+v", meta)
	}
	// ListView messages expose Control() and metadata.
	listMsg := NewListViewHighlighted(list2, nil)
	if listMsg.Control() != list2 {
		t.Errorf("Highlighted.Control() = %v, want list", listMsg.Control())
	}
	selMsg := NewListViewSelected(list2, nil, 0)
	if selMsg.Control() != list2 {
		t.Errorf("Selected.Control() = %v, want list", selMsg.Control())
	}
}

// wllNewConfiguredApp creates a test app with App option overrides.
func wllNewConfiguredApp(widgets []any, options ...AppOption) *wllApp {
	app := &wllApp{widgets: widgets}
	app.Init(app, options...)
	return app
}

// ---------------------------------------------------------------------------
// Log
// ---------------------------------------------------------------------------

func TestWLLLogProcessLineTable(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"foo", "foo"},
		{"foo\t", "foo     "},
		{"\x00foo", "\uFFFDfoo"},
		{"a\tb", "a       b"},
		{"12345678\tx", "12345678        x"},
		{"line1\n\tline2", "line1\uFFFD        line2"},
		{"\x14", "\uFFFD"},
		{"tab\there\x01", "tab     here\uFFFD"},
	}
	log := NewLog()
	for _, tc := range cases {
		if got := LogProcessLine(tc.input); got != tc.want {
			t.Errorf("LogProcessLine(%q) = %q, want %q", tc.input, got, tc.want)
		}
		if got := log.ProcessLine(tc.input); got != tc.want {
			t.Errorf("ProcessLine(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
	if log.DOMCSSTypeName() != "Log" || !log.DOMCanFocus() || !log.DOMAllowSelect() {
		t.Errorf("Log DOM config unexpected: type=%q focus=%v select=%v", log.DOMCSSTypeName(), log.DOMCanFocus(), log.DOMAllowSelect())
	}
	if log.MaxLines() != nil {
		t.Errorf("default MaxLines = %s, want nil", wllDerefInt(log.MaxLines()))
	}
	if !log.AutoScroll() {
		t.Errorf("default AutoScroll = false, want true")
	}
}

func TestWLLLogWriteAndRender(t *testing.T) {
	log := NewLog(WithID("log"), WithLogAutoScroll(false))
	app := wllNewConfiguredApp([]any{log}, WithAppCSS("Log { height: 6; }"))
	wllRunApp(t, app, 40, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := log.Write("hello"); got != log {
				t.Errorf("Write returned %p, want log", got)
			}
			log.Write(" world\nsecond")
			if got, want := log.Lines(), []string{"hello world", "second"}; !reflect.DeepEqual(got, want) {
				t.Errorf("Lines() = %q, want %q", got, want)
			}
			if log.LineCount() != 2 {
				t.Errorf("LineCount() = %d, want 2", log.LineCount())
			}
			if size := log.VirtualSize(); size.Width != len("hello world") || size.Height != 2 {
				t.Errorf("VirtualSize = %+v, want width=%d height=2", size, len("hello world"))
			}
			width := log.Size().Width
			line0 := log.RenderLine(0)
			if strings.TrimRight(line0.Text(), " ") != "hello world" {
				t.Errorf("RenderLine(0) = %q, want hello world", line0.Text())
			}
			if line0.CellLength() != width {
				t.Errorf("RenderLine(0).CellLength = %d, want %d", line0.CellLength(), width)
			}
			if strings.TrimSpace(log.RenderLine(1).Text()) != "second" {
				t.Errorf("RenderLine(1) = %q, want second", log.RenderLine(1).Text())
			}
			if strings.TrimSpace(log.RenderLine(5).Text()) != "" {
				t.Errorf("RenderLine(5) = %q, want blank", log.RenderLine(5).Text())
			}
			// Empty write is a no-op.
			log.Write("")
			if got := log.Lines(); !reflect.DeepEqual(got, []string{"hello world", "second"}) {
				t.Errorf("Lines after empty write = %q", got)
			}
			// WriteLine appends new lines; WriteLines splits strings like str.splitlines.
			log.WriteLine("third")
			log.WriteLines([]string{"a\nb", "c"})
			want := []string{"hello world", "second", "third", "a", "b", "c"}
			if got := log.Lines(); !reflect.DeepEqual(got, want) {
				t.Errorf("Lines after writes = %q, want %q", got, want)
			}
			if log.LineCount() != 6 {
				t.Errorf("LineCount after writes = %d, want 6", log.LineCount())
			}
			if strings.TrimSpace(log.RenderLine(4).Text()) != "b" {
				t.Errorf("RenderLine(4) = %q, want b", log.RenderLine(4).Text())
			}
		})
		return nil
	})
}

func TestWLLLogMaxLinesPruneAndCache(t *testing.T) {
	maxLines := 3
	log := NewLog(WithLogMaxLines(maxLines))
	app := wllNewConfiguredApp([]any{log}, WithAppCSS("Log { height: 6; }"))
	wllRunApp(t, app, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := log.MaxLines(); got == nil || *got != 3 {
				t.Errorf("MaxLines = %s, want 3", wllDerefInt(got))
			}
			log.WriteLines([]string{"a", "b", "c", "d", "e"})
			if got, want := log.Lines(), []string{"c", "d", "e"}; !reflect.DeepEqual(got, want) {
				t.Errorf("Lines after prune = %q, want %q", got, want)
			}
			if log.LineCount() != 3 {
				t.Errorf("LineCount after prune = %d, want 3", log.LineCount())
			}
			if strings.TrimSpace(log.RenderLine(0).Text()) != "c" {
				t.Errorf("RenderLine(0) after prune = %q, want c", log.RenderLine(0).Text())
			}
			// Writing into the last line and adding a newline prunes one line.
			log.Write("f\n")
			if got, want := log.Lines(), []string{"d", "ef", ""}; !reflect.DeepEqual(got, want) {
				t.Errorf("Lines after write prune = %q, want %q", got, want)
			}
			if log.LineCount() != 2 {
				t.Errorf("LineCount after write prune = %d, want 2", log.LineCount())
			}
			if strings.TrimSpace(log.RenderLine(0).Text()) != "d" {
				t.Errorf("RenderLine(0) after second prune = %q, want d", log.RenderLine(0).Text())
			}
			if strings.TrimSpace(log.RenderLine(1).Text()) != "ef" {
				t.Errorf("RenderLine(1) after second prune = %q, want ef", log.RenderLine(1).Text())
			}
		})
		return nil
	})
}

func TestWLLLogClearSelectionAndStyleUpdate(t *testing.T) {
	log := NewLog()
	app := wllNewConfiguredApp([]any{log}, WithAppCSS("Log { height: 6; }"))
	wllRunApp(t, app, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			log.WriteLines([]string{"ab", "cd"})
			text, ending := log.GetSelection(txselection.SelectAll)
			if text != "ab\ncd" || ending != "\n" {
				t.Errorf("GetSelection = (%q, %q), want (%q, %q)", text, ending, "ab\ncd", "\n")
			}
			// Selection changes and style updates refresh without panicking.
			selection := txselection.SelectAll
			log.SelectionUpdated(&selection)
			log.SelectionUpdated(nil)
			log.NotifyStyleUpdate()
			if got := strings.TrimRight(log.RenderLine(1).Text(), " "); got != "cd" {
				t.Errorf("RenderLine(1) = %q, want cd", got)
			}
			if got := log.Clear(); got != log {
				t.Errorf("Clear returned %p, want log", got)
			}
			if got := log.Lines(); len(got) != 0 {
				t.Errorf("Lines after Clear = %q, want empty", got)
			}
			if log.LineCount() != 0 {
				t.Errorf("LineCount after Clear = %d, want 0", log.LineCount())
			}
			if size := log.VirtualSize(); size.Width != 0 || size.Height != 0 {
				t.Errorf("VirtualSize after Clear = %+v, want zero", size)
			}
			if got := strings.TrimSpace(log.RenderLine(0).Text()); got != "" {
				t.Errorf("RenderLine(0) after Clear = %q, want blank", got)
			}
		})
		return nil
	})
}

func TestWLLLogHighlightAndDisabled(t *testing.T) {
	highlighted := NewLog(WithLogHighlight(true))
	disabledLog := NewLog(WithDisabled(true))
	app := wllNewConfiguredApp([]any{highlighted, disabledLog}, WithAppCSS("Log { height: 4; }"))
	wllRunApp(t, app, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if !highlighted.Highlight {
				t.Errorf("Highlight = false, want true")
			}
			if highlighted.Highlighter == nil {
				t.Errorf("Highlighter = nil, want ReprHighlighter")
			}
			if !disabledLog.Disabled() {
				t.Errorf("Disabled = false, want true")
			}
			highlighted.Write("value 123")
			if got := strings.TrimRight(highlighted.RenderLine(0).Text(), " "); got != "value 123" {
				t.Errorf("highlighted RenderLine(0) = %q, want value 123", got)
			}
			highlighted.Highlight = false
			if got := strings.TrimRight(highlighted.RenderLine(0).Text(), " "); got != "value 123" {
				t.Errorf("unhighlighted RenderLine(0) = %q, want value 123", got)
			}
		})
		return nil
	})
}

func TestWLLLogAutoScroll(t *testing.T) {
	log := NewLog(WithLogAutoScroll(false))
	app := wllNewConfiguredApp([]any{log}, WithAppCSS("Log { height: 3; }"))
	wllRunApp(t, app, 20, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if log.AutoScroll() {
				t.Errorf("AutoScroll = true, want false")
			}
			for i := 0; i < 10; i++ {
				log.WriteLine(fmt.Sprintf("line %d", i))
			}
			if got := log.ScrollOffset().Y; got != 0 {
				t.Errorf("scroll offset with auto_scroll=false = %v, want 0", got)
			}
			// Explicit scroll_end=true overrides auto_scroll and scrolls to end.
			log.Write("tail", wllBoolPtr(true))
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := log.ScrollOffset().Y; got <= 0 {
				t.Errorf("scroll offset after scroll_end=true = %v, want > 0", got)
			}
			_ = log.SetAutoScroll(true)
			if !log.AutoScroll() {
				t.Errorf("AutoScroll after set = false, want true")
			}
		})
		return nil
	})
}

// ---------------------------------------------------------------------------
// RichLog
// ---------------------------------------------------------------------------

func TestWLLRichLogMakeRenderableTable(t *testing.T) {
	plainLog := NewRichLog()
	if got := plainLog.MinWidth(); got != 78 {
		t.Errorf("default MinWidth = %d, want 78", got)
	}
	if plainLog.MaxLines() != nil || plainLog.Wrap() || plainLog.Highlight() || plainLog.Markup() || !plainLog.AutoScroll() {
		t.Errorf("RichLog default reactive values unexpected")
	}
	if plainLog.DOMCSSTypeName() != "RichLog" || !plainLog.DOMCanFocus() {
		t.Errorf("RichLog DOM config unexpected")
	}

	// Tabs are expanded on Text renderables.
	renderable := plainLog.MakeRenderable("\tfoo")
	text, ok := renderable.(*richcore.Text)
	if !ok {
		t.Fatalf("MakeRenderable(\\tfoo) = %T, want *rich.Text", renderable)
	}
	if text.Plain() != "        foo" {
		t.Errorf("tab renderable plain = %q, want 8 spaces + foo", text.Plain())
	}
	// Markup disabled treats markup literally.
	literal := plainLog.MakeRenderable("[bold]hi[/bold]")
	if text, ok := literal.(*richcore.Text); !ok || text.Plain() != "[bold]hi[/bold]" {
		t.Errorf("markup-disabled renderable = %T %q", literal, wllContentPlain(literal))
	}
	// Markup enabled parses tags.
	markup := NewRichLog(WithRichLogMarkup(true))
	if parsed, ok := markup.MakeRenderable("[bold]hi[/bold]").(*richcore.Text); !ok || parsed.Plain() != "hi" {
		t.Errorf("markup renderable = %T", markup.MakeRenderable("[bold]hi[/bold]"))
	}
	// Non-renderable values become rich Pretty.
	if pretty := plainLog.MakeRenderable(12345); reflect.TypeOf(pretty) != reflect.TypeOf(richpretty.NewPretty(0)) {
		t.Errorf("MakeRenderable(12345) = %T, want *rich.Pretty", pretty)
	}
	// Existing rich.Text is expanded in place / returned.
	input := richcore.NewText("\tbar")
	if expanded, ok := plainLog.MakeRenderable(input).(*richcore.Text); !ok || expanded.Plain() != "        bar" {
		t.Errorf("Text input renderable = %T %q", plainLog.MakeRenderable(input), wllContentPlain(plainLog.MakeRenderable(input)))
	}
	// Highlight adds spans to text.
	highlighted := NewRichLog(WithRichLogHighlight(true))
	highlightedRenderable := highlighted.MakeRenderable("value 123")
	if hl, ok := highlightedRenderable.(*richcore.Text); !ok || len(hl.Spans()) == 0 {
		t.Errorf("highlighted renderable spans = %v, want non-empty", hl.Spans())
	}
}

func TestWLLRichLogDeferredWritesAndResize(t *testing.T) {
	rlog := NewRichLog(WithRichLogMinWidth(5))
	// Before mount, writes are deferred and the content width falls back to the
	// container width.
	rlog.Write("before mount")
	second := richcore.NewText("second")
	rlog.Write(second, WithRichLogWriteWidth(12))
	if rlog.LineCount() != 0 {
		t.Errorf("LineCount before mount = %d, want 0 (deferred)", rlog.LineCount())
	}
	if got := rlog.GetContentWidth(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{}); got != 20 {
		t.Errorf("GetContentWidth before resize = %d, want 20", got)
	}
	// Clear before mount also clears deferred renders.
	cleared := NewRichLog()
	cleared.Write("dropped")
	cleared.Clear()
	app := wllNewConfiguredApp([]any{rlog, cleared}, WithAppCSS("RichLog { width: 20; height: 6; }"))
	wllRunApp(t, app, 30, 12, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if rlog.LineCount() != 2 {
				t.Fatalf("LineCount after resize = %d, want 2", rlog.LineCount())
			}
			lines := rlog.Lines()
			if got := strings.TrimRight(lines[0].Text(), " "); got != "before mount" {
				t.Errorf("deferred line 0 = %q, want before mount", got)
			}
			if lines[0].CellLength() != len("before mount") {
				t.Errorf("deferred line 0 cell length = %d, want %d", lines[0].CellLength(), len("before mount"))
			}
			if got := strings.TrimRight(lines[1].Text(), " "); got != "second" {
				t.Errorf("deferred line 1 = %q, want second", got)
			}
			if lines[1].CellLength() != 12 {
				t.Errorf("deferred line 1 cell length = %d, want 12", lines[1].CellLength())
			}
			if got := rlog.GetContentWidth(txgeom.Size{Width: 20, Height: 5}, txgeom.Size{}); got != rlog.VirtualSize().Width {
				t.Errorf("GetContentWidth after resize = %d, want virtual width %d", got, rlog.VirtualSize().Width)
			}
			if cleared.LineCount() != 0 {
				t.Errorf("cleared LineCount = %d, want 0", cleared.LineCount())
			}
			if got := strings.TrimSpace(rlog.RenderLine(0).Text()); got != "before mount" {
				t.Errorf("RenderLine(0) = %q, want before mount", got)
			}
			if strings.TrimSpace(rlog.RenderLine(9).Text()) != "" {
				t.Errorf("RenderLine(9) = %q, want blank", rlog.RenderLine(9).Text())
			}
		})
		return nil
	})
}

func TestWLLRichLogWriteWidthExpandShrinkAndWrap(t *testing.T) {
	rlog := NewRichLog(WithRichLogMinWidth(10))
	app := wllNewConfiguredApp([]any{rlog}, WithAppCSS("RichLog { width: 30; height: 8; }"))
	wllRunApp(t, app, 40, 12, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			// Default: shrink enabled, expand disabled, min_width respected.
			rlog.Write("hello")
			// Expand to the content width.
			rlog.Write("hi", WithRichLogWriteExpand(true))
			// Explicit width ignores min_width, expand and shrink.
			rlog.Write("w", WithRichLogWriteWidth(7))
			// Long content shrinks to content width.
			cw := rlog.ScrollableContentRegion().Width
			rlog.Write(strings.Repeat("x", 50))
			// Shrink disabled keeps the full width.
			rlog.Write(strings.Repeat("y", 50), WithRichLogWriteShrink(false))
			lines := rlog.Lines()
			if len(lines) != 5 {
				t.Fatalf("line count = %d, want 5", len(lines))
			}
			if got := strings.TrimRight(lines[0].Text(), " "); got != "hello" {
				t.Errorf("line 0 text = %q, want hello", got)
			}
			if lines[0].CellLength() != 10 {
				t.Errorf("line 0 cell length = %d, want 10 (min_width)", lines[0].CellLength())
			}
			if got := strings.TrimRight(lines[1].Text(), " "); got != "hi" {
				t.Errorf("line 1 text = %q, want hi", got)
			}
			if lines[1].CellLength() != cw {
				t.Errorf("line 1 cell length = %d, want content width %d (expand)", lines[1].CellLength(), cw)
			}
			if got := strings.TrimRight(lines[2].Text(), " "); got != "w" {
				t.Errorf("line 2 text = %q, want w", got)
			}
			if lines[2].CellLength() != 7 {
				t.Errorf("line 2 cell length = %d, want 7 (explicit width)", lines[2].CellLength())
			}
			if lines[3].CellLength() != cw {
				t.Errorf("line 3 cell length = %d, want %d (shrink)", lines[3].CellLength(), cw)
			}
			if lines[4].CellLength() != 50 {
				t.Errorf("line 4 cell length = %d, want 50 (no shrink)", lines[4].CellLength())
			}
		})
		return nil
	})

	// Wrapping text content at a specific width produces multiple lines.
	wrapped := NewRichLog(WithRichLogMinWidth(5), WithRichLogWrap(true))
	app2 := wllNewConfiguredApp([]any{wrapped}, WithAppCSS("RichLog { width: 30; height: 8; }"))
	wllRunApp(t, app2, 40, 12, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app2.Screen(), func() {
			wrapped.Write(strings.Repeat("x", 25), WithRichLogWriteWidth(10))
			if wrapped.LineCount() != 3 {
				t.Errorf("wrapped LineCount = %d, want 3", wrapped.LineCount())
			}
			for i, line := range wrapped.Lines() {
				if line.CellLength() != 10 {
					t.Errorf("wrapped line %d cell length = %d, want 10", i, line.CellLength())
				}
			}
		})
		return nil
	})
}

func TestWLLRichLogMaxLinesClearAndCache(t *testing.T) {
	rlog := NewRichLog(WithRichLogMaxLines(3), WithRichLogMinWidth(5))
	app := wllNewConfiguredApp([]any{rlog}, WithAppCSS("RichLog { width: 20; height: 10; }"))
	wllRunApp(t, app, 30, 12, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			for _, word := range []string{"one", "two", "three", "four"} {
				rlog.Write(word)
			}
			lines := rlog.Lines()
			if len(lines) != 3 {
				t.Fatalf("LineCount = %d, want 3", len(lines))
			}
			got := []string{strings.TrimRight(lines[0].Text(), " "), strings.TrimRight(lines[1].Text(), " "), strings.TrimRight(lines[2].Text(), " ")}
			want := []string{"two", "three", "four"}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("lines after prune = %v, want %v", got, want)
			}
			if rlog.startLine != 1 {
				t.Errorf("startLine = %d, want 1", rlog.startLine)
			}
			if size := rlog.VirtualSize(); size.Height != 3 {
				t.Errorf("VirtualSize.Height = %d, want 3", size.Height)
			}
			if gotLine := strings.TrimSpace(rlog.RenderLine(0).Text()); gotLine != "two" {
				t.Errorf("RenderLine(0) = %q, want two", gotLine)
			}
			if rlog.lineCache.Len() == 0 {
				t.Errorf("line cache should be populated after RenderLine")
			}
			rlog.NotifyStyleUpdate()
			if rlog.lineCache.Len() != 0 {
				t.Errorf("line cache len after NotifyStyleUpdate = %d, want 0", rlog.lineCache.Len())
			}
			// Lines returns a copy.
			linesCopy := rlog.Lines()
			if len(linesCopy) > 0 {
				linesCopy[0] = nil
				if rlog.lines[0] == nil {
					t.Errorf("Lines() did not return a copy")
				}
			}
			if got := rlog.Clear(); got != rlog {
				t.Errorf("Clear returned %p, want rlog", got)
			}
			if rlog.LineCount() != 0 || rlog.startLine != 0 || rlog.widestLineWidth != 0 {
				t.Errorf("state after Clear = count %d start %d widest %d, want zeros", rlog.LineCount(), rlog.startLine, rlog.widestLineWidth)
			}
			if size := rlog.VirtualSize(); size.Width != 0 || size.Height != 0 {
				t.Errorf("VirtualSize after Clear = %+v, want zero", size)
			}
			if rlog.lineCache.Len() != 0 {
				t.Errorf("line cache len after Clear = %d, want 0", rlog.lineCache.Len())
			}
		})
		return nil
	})

	// max_lines=0 matches Python's lines[-0:] quirk: all lines are retained.
	zeroMax := NewRichLog(WithRichLogMaxLines(0), WithRichLogMinWidth(3))
	zeroApp := wllNewConfiguredApp([]any{zeroMax}, WithAppCSS("RichLog { width: 20; height: 5; }"))
	wllRunApp(t, zeroApp, 30, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, zeroApp.Screen(), func() {
			zeroMax.Write("aa")
			zeroMax.Write("bb")
			if zeroMax.LineCount() != 2 {
				t.Errorf("max_lines=0 LineCount = %d, want 2", zeroMax.LineCount())
			}
		})
		return nil
	})
}

func TestWLLRichLogAutoScroll(t *testing.T) {
	rlog := NewRichLog(WithRichLogAutoScroll(false), WithRichLogMinWidth(3))
	app := wllNewConfiguredApp([]any{rlog}, WithAppCSS("RichLog { width: 20; height: 3; }"))
	wllRunApp(t, app, 30, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			for i := 0; i < 10; i++ {
				rlog.Write(fmt.Sprintf("line%d", i))
			}
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := rlog.ScrollOffset().Y; got != 0 {
				t.Errorf("auto_scroll=false scroll offset = %v, want 0", got)
			}
			rlog.Write("tail", WithRichLogWriteScrollEnd(true))
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := rlog.ScrollOffset().Y; got <= 0 {
				t.Errorf("scroll_end=true scroll offset = %v, want > 0", got)
			}
		})
		return nil
	})
}

// ---------------------------------------------------------------------------
// ProgressBar
// ---------------------------------------------------------------------------

func wllBarExpectedPercentage(bar *ProgressBarBar, percentage float64) float64 {
	width := float64(bar.Size().Width * 2)
	if width == 0 {
		return percentage
	}
	return math.Trunc(percentage*width) / width
}

func wllWantFloat(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %v", label, want)
		return
	}
	if !wllFloatEqual(*got, want) {
		t.Errorf("%s = %v, want %v", label, *got, want)
	}
}

func TestWLLProgressBarInitialAndAdvanceTable(t *testing.T) {
	pb := NewProgressBar()
	if pb.Total() != nil || pb.Progress() != 0 || pb.Percentage() != nil {
		t.Errorf("default state total=%v progress=%v percentage=%v, want nil 0 nil", pb.Total(), pb.Progress(), pb.Percentage())
	}
	pb = NewProgressBar(WithProgressBarTotal(100))
	wllWantFloat(t, "total", pb.Total(), 100)
	if pb.Progress() != 0 {
		t.Errorf("progress = %v, want 0", pb.Progress())
	}
	wllWantFloat(t, "percentage", pb.Percentage(), 0)
	if pb.DisplayETA() != nil {
		t.Errorf("DisplayETA = %s, want nil", wllDerefInt(pb.DisplayETA()))
	}

	steps := []struct {
		advance float64
		wantP   float64
		wantPct float64
	}{
		{10, 10, 0.1},
		{42, 52, 0.52},
		{0.0625, 52.0625, 0.520625},
	}
	for _, step := range steps {
		pb.Advance(step.advance)
		if pb.Progress() != step.wantP {
			t.Errorf("after Advance(%v) progress = %v, want %v", step.advance, pb.Progress(), step.wantP)
		}
		wllWantFloat(t, "percentage", pb.Percentage(), step.wantPct)
	}
	// Advance backwards.
	pb = NewProgressBar(WithProgressBarTotal(100))
	if err := pb.SetProgress(50); err != nil {
		t.Fatal(err)
	}
	pb.Advance(-10)
	if pb.Progress() != 40 {
		t.Errorf("progress after advance(-10) = %v, want 40", pb.Progress())
	}
}

func TestWLLProgressBarUpdateTable(t *testing.T) {
	// Overflow clamps percentage to 1; changing total keeps it clamped.
	pb := NewProgressBar(WithProgressBarTotal(100))
	pb.Advance(999999)
	wllWantFloat(t, "overflow percentage", pb.Percentage(), 1)
	pb.Update(WithProgressBarUpdateTotal(wllFloatPtr(50)))
	wllWantFloat(t, "percentage after total change", pb.Percentage(), 1)
	// Underflow clamps percentage to 0.
	pb = NewProgressBar(WithProgressBarTotal(100))
	pb.Advance(-999999)
	wllWantFloat(t, "underflow percentage", pb.Percentage(), 0)
	// Negative total is validated to zero.
	pb = NewProgressBar(WithProgressBarTotal(-100))
	wllWantFloat(t, "non-negative total", pb.Total(), 0)
	// Update total sequence.
	pb = NewProgressBar()
	pb.Update(WithProgressBarUpdateTotal(wllFloatPtr(100)))
	wllWantFloat(t, "update total 100", pb.Total(), 100)
	pb.Update(WithProgressBarUpdateTotal(wllFloatPtr(1000)))
	wllWantFloat(t, "update total 1000", pb.Total(), 1000)
	pb.Update(WithProgressBarUpdateTotal(nil))
	if pb.Total() != nil {
		t.Errorf("update total nil = %v, want nil", *pb.Total())
	}
	pb.Update(WithProgressBarUpdateTotal(wllFloatPtr(100)))
	wllWantFloat(t, "update total 100 again", pb.Total(), 100)

	// Update progress.
	pb = NewProgressBar(WithProgressBarTotal(100))
	for _, progress := range []float64{10, 73, 40} {
		pb.Update(WithProgressBarUpdateProgress(progress))
		if pb.Progress() != progress {
			t.Errorf("progress after update(%v) = %v, want %v", progress, pb.Progress(), progress)
		}
	}
	// Update advance.
	pb = NewProgressBar(WithProgressBarTotal(100))
	for i := 1; i <= 3; i++ {
		pb.Update(WithProgressBarUpdateAdvance(10))
		if want := float64(10 * i); pb.Progress() != want {
			t.Errorf("progress after advance update %d = %v, want %v", i, pb.Progress(), want)
		}
	}
	// Combined total, progress and advance.
	pb = NewProgressBar()
	pb.Update(
		WithProgressBarUpdateTotal(wllFloatPtr(100)),
		WithProgressBarUpdateProgress(30),
		WithProgressBarUpdateAdvance(20),
	)
	wllWantFloat(t, "combined total", pb.Total(), 100)
	if pb.Progress() != 50 {
		t.Errorf("combined progress = %v, want 50", pb.Progress())
	}
	wllWantFloat(t, "combined percentage", pb.Percentage(), 0.5)
	// Going back to indeterminate.
	pb = NewProgressBar()
	if err := pb.SetTotal(wllFloatPtr(100)); err != nil {
		t.Fatal(err)
	}
	wllWantFloat(t, "set total percentage", pb.Percentage(), 0)
	if err := pb.SetTotal(nil); err != nil {
		t.Fatal(err)
	}
	if pb.Percentage() != nil {
		t.Errorf("percentage after total nil = %v, want nil", *pb.Percentage())
	}
	// Total zero reports 100%.
	zero := NewProgressBar(WithProgressBarTotal(0))
	wllWantFloat(t, "zero total percentage", zero.Percentage(), 1)
	// ValidateTotal clamps and handles nil.
	validator := NewProgressBar()
	if got := validator.ValidateTotal(nil); got != nil {
		t.Errorf("ValidateTotal(nil) = %v, want nil", *got)
	}
	if got := validator.ValidateTotal(wllFloatPtr(-5)); got == nil || *got != 0 {
		t.Errorf("ValidateTotal(-5) = %v, want 0", got)
	}
	if got := validator.ValidateTotal(wllFloatPtr(12.5)); got == nil || *got != 12.5 {
		t.Errorf("ValidateTotal(12.5) = %v, want 12.5", got)
	}
}

func TestWLLProgressBarOptionsAndPositionalTotal(t *testing.T) {
	if pb := NewProgressBar(100); pb.Total() == nil || *pb.Total() != 100 {
		t.Errorf("positional int total = %v, want 100", pb.Total())
	}
	if pb := NewProgressBar(float32(42)); pb.Total() == nil || *pb.Total() != 42 {
		t.Errorf("positional float32 total = %v, want 42", pb.Total())
	}
	pb := NewProgressBar(WithProgressBarTotal(50), WithProgressBarShowBar(false), WithProgressBarShowPercentage(false), WithProgressBarShowETA(false))
	if pb.ShowBar || pb.ShowPercentage || pb.ShowETA {
		t.Errorf("show flags = %v %v %v, want all false", pb.ShowBar, pb.ShowPercentage, pb.ShowETA)
	}
	defaultPB := NewProgressBar()
	if !defaultPB.ShowBar || !defaultPB.ShowPercentage || !defaultPB.ShowETA {
		t.Errorf("default show flags = %v %v %v, want all true", defaultPB.ShowBar, defaultPB.ShowPercentage, defaultPB.ShowETA)
	}
	if defaultPB.DOMCSSTypeName() != "ProgressBar" || defaultPB.DOMCanFocus() {
		t.Errorf("ProgressBar DOM config unexpected")
	}
	gradient, err := txcolor.GradientFromStrings([]string{"red", "blue"})
	if err != nil {
		t.Fatal(err)
	}
	pb = NewProgressBar(WithProgressBarTotal(10), WithProgressBarGradient(gradient))
	if pb.Gradient() != gradient {
		t.Errorf("Gradient() = %p, want %p", pb.Gradient(), gradient)
	}
	other, err := txcolor.GradientFromStrings([]string{"green", "yellow"})
	if err != nil {
		t.Fatal(err)
	}
	if err := pb.SetGradient(other); err != nil {
		t.Fatal(err)
	}
	if pb.Gradient() != other {
		t.Errorf("Gradient() after SetGradient = %p, want %p", pb.Gradient(), other)
	}
	// ProgressBarBar options and DOM methods.
	bar := NewProgressBarBar(WithID("bar"))
	if bar.DOMCSSTypeName() != "Bar" || bar.DOMCanFocus() {
		t.Errorf("ProgressBarBar DOM config unexpected")
	}
	if classes := bar.DOMComponentClasses(); len(classes) != 3 {
		t.Errorf("bar component classes = %v, want 3", classes)
	}
	if bar.BarRenderable == nil {
		t.Errorf("BarRenderable factory = nil")
	}
	if got := bar.Percentage(); got != nil {
		t.Errorf("new bar Percentage = %v, want nil", *got)
	}
	// With a zero width, percentage is not rounded.
	if err := bar.SetPercentage(wllFloatPtr(0.123)); err != nil {
		t.Fatal(err)
	}
	wllWantFloat(t, "bar percentage at width 0", bar.Percentage(), 0.123)
	// Custom factory is used to build the renderable (mounted so component
	// styles are available).
	var factoryCalls int
	customBar := NewProgressBarBar(WithProgressBarBarRenderable(func(options ...BarOption) *Bar {
		factoryCalls++
		return NewBar(options...)
	}))
	customApp := wllNewConfiguredApp([]any{customBar}, WithAppCSS("Bar { width: 20; }"))
	wllRunApp(t, customApp, 40, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, customApp.Screen(), func() {
			if err := customBar.SetPercentage(wllFloatPtr(0.5)); err != nil {
				t.Fatal(err)
			}
			before := factoryCalls
			rendered := customBar.Render()
			if _, ok := rendered.(*Bar); !ok || factoryCalls != before+1 {
				t.Errorf("custom factory calls = %d (before %d), render type = %T", factoryCalls, before, rendered)
			}
		})
		return nil
	})
}

func TestWLLProgressBarStatusWidgets(t *testing.T) {
	// PercentageStatus validation and rendering.
	percentage := NewPercentageStatus()
	if percentage.DOMCSSTypeName() != "PercentageStatus" {
		t.Errorf("PercentageStatus CSS type = %q", percentage.DOMCSSTypeName())
	}
	if got := wllContentPlain(percentage.Render()); got != "--%" {
		t.Errorf("initial PercentageStatus render = %q, want --%%", got)
	}
	if percentage.Percentage() != nil {
		t.Errorf("initial Percentage() = %d, want nil", *percentage.Percentage())
	}
	pctCases := []struct {
		input *float64
		want  string
		int   *int
	}{
		{wllFloatPtr(0.5), "50%", wllIntPtr(50)},
		{wllFloatPtr(0.456), "46%", wllIntPtr(46)},
		{wllFloatPtr(0.445), "44%", wllIntPtr(44)},
		{wllFloatPtr(0.455), "46%", wllIntPtr(46)},
		{wllFloatPtr(1), "100%", wllIntPtr(100)},
		{wllFloatPtr(0), "0%", wllIntPtr(0)},
		{nil, "--%", nil},
	}
	for _, tc := range pctCases {
		if err := percentage.SetPercentage(tc.input); err != nil {
			t.Fatal(err)
		}
		if got := wllContentPlain(percentage.Render()); got != tc.want {
			t.Errorf("PercentageStatus.Render(%v) = %q, want %q", tc.input, got, tc.want)
		}
		if wllDerefInt(percentage.Percentage()) != wllDerefInt(tc.int) {
			t.Errorf("PercentageStatus.Percentage() = %s, want %s", wllDerefInt(percentage.Percentage()), wllDerefInt(tc.int))
		}
	}

	// ETAStatus rendering.
	eta := NewETAStatus()
	if eta.DOMCSSTypeName() != "ETAStatus" {
		t.Errorf("ETAStatus CSS type = %q", eta.DOMCSSTypeName())
	}
	if got := wllContentPlain(eta.Render()); got != "--:--:--" {
		t.Errorf("initial ETAStatus render = %q, want --:--:--", got)
	}
	if eta.ETA() != nil {
		t.Errorf("initial ETA() = %v, want nil", *eta.ETA())
	}
	etaCases := []struct {
		input *float64
		want  string
	}{
		{nil, "--:--:--"},
		{wllFloatPtr(0), "00:00:00"},
		{wllFloatPtr(59.4), "00:00:59"},
		{wllFloatPtr(59.6), "00:01:00"},
		{wllFloatPtr(60), "00:01:00"},
		{wllFloatPtr(61), "00:01:01"},
		{wllFloatPtr(3599), "00:59:59"},
		{wllFloatPtr(3600), "01:00:00"},
		{wllFloatPtr(3661), "01:01:01"},
		{wllFloatPtr(359999), "99:59:59"},
		{wllFloatPtr(360000), "100h"},
		{wllFloatPtr(1000 * 3600), "1000h"},
		{wllFloatPtr(1000000 * 3600), "+999999h"},
	}
	for _, tc := range etaCases {
		if err := eta.SetETA(tc.input); err != nil {
			t.Fatal(err)
		}
		if got := wllContentPlain(eta.Render()); got != tc.want {
			t.Errorf("ETAStatus.Render(%v) = %q, want %q", tc.input, got, tc.want)
		}
	}
	// Direct Label updates and text content are available via the embedded Label.
	if got := eta.ETA(); got == nil || *got != 1000000*3600 {
		t.Errorf("ETA() = %v, want last value", got)
	}
}

func TestWLLProgressBarBarRenderingAndValidation(t *testing.T) {
	bar := NewProgressBarBar()
	app := wllNewConfiguredApp([]any{bar}, WithAppCSS("Bar { width: 20; }"))
	wllRunApp(t, app, 40, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if width := bar.Size().Width; width != 20 {
				t.Fatalf("bar width = %d, want 20", width)
			}
			if err := bar.SetPercentage(wllFloatPtr(0.5)); err != nil {
				t.Fatal(err)
			}
			wllWantFloat(t, "bar percentage", bar.Percentage(), 0.5)
			renderable, ok := bar.Render().(*Bar)
			if !ok {
				t.Fatalf("Render() = %T, want *Bar", bar.Render())
			}
			if renderable.HighlightRange != [2]float64{0, 10} {
				t.Errorf("Render highlight range = %v, want [0 10]", renderable.HighlightRange)
			}
			if renderable.HighlightStyle == nil || renderable.BackgroundStyle == nil {
				t.Errorf("Render styles = %v / %v, want styles", renderable.HighlightStyle, renderable.BackgroundStyle)
			}
			if renderable.Gradient != nil {
				t.Errorf("Render gradient = %v, want nil", renderable.Gradient)
			}
			// Complete percentage uses the complete component and full range.
			if err := bar.SetPercentage(wllFloatPtr(1)); err != nil {
				t.Fatal(err)
			}
			complete, _ := bar.Render().(*Bar)
			if complete == nil || complete.HighlightRange != [2]float64{0, 20} {
				t.Errorf("complete render = %+v, want range [0 20]", complete)
			}
			// Percentage validation rounds down to half-cell precision for a
			// 20-cell bar (width*2 == 40).
			validation := []struct {
				input float64
				want  float64
			}{
				{0.01, 0},
				{0.02, 0},
				{0.03, 1.0 / 40.0},
				{0.5, 0.5},
				{0.999, 39.0 / 40.0},
			}
			for _, tc := range validation {
				if err := bar.SetPercentage(wllFloatPtr(tc.input)); err != nil {
					t.Fatal(err)
				}
				wllWantFloat(t, fmt.Sprintf("validated percentage(%v)", tc.input), bar.Percentage(), tc.want)
			}
			// Gradient is passed through to the Bar renderable.
			gradient, err := txcolor.GradientFromStrings([]string{"red", "blue"})
			if err != nil {
				t.Fatal(err)
			}
			if err := bar.SetGradient(gradient); err != nil {
				t.Fatal(err)
			}
			gradientRender, _ := bar.Render().(*Bar)
			if gradientRender == nil || gradientRender.Gradient != gradient {
				t.Errorf("gradient render gradient = %v, want %p", gradientRender.Gradient, gradient)
			}
			if bar.Gradient() != gradient {
				t.Errorf("Gradient() = %p, want %p", bar.Gradient(), gradient)
			}
			// Setting a valid percentage clears auto refresh; nil enables the
			// indeterminate animation refresh rate.
			if bar.autoRefresh != nil {
				t.Errorf("autoRefresh for determinate bar = %v, want nil", *bar.autoRefresh)
			}
			if err := bar.SetPercentage(nil); err != nil {
				t.Fatal(err)
			}
			if bar.autoRefresh == nil || !wllFloatEqual(*bar.autoRefresh, 1.0/15.0) {
				t.Errorf("autoRefresh for indeterminate bar = %v, want 1/15", bar.autoRefresh)
			}
		})
		return nil
	})

	// Indeterminate rendering with animation disabled spans the full width.
	noAnimBar := NewProgressBarBar()
	noAnimApp := wllNewConfiguredApp([]any{noAnimBar}, WithAppCSS("Bar { width: 20; }"), WithAppAnimationLevel(txcontracts.AnimationLevelNone))
	wllRunApp(t, noAnimApp, 40, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, noAnimApp.Screen(), func() {
			if err := noAnimBar.SetPercentage(nil); err != nil {
				t.Fatal(err)
			}
			renderable, _ := noAnimBar.Render().(*Bar)
			if renderable == nil || renderable.HighlightRange != [2]float64{0, 20} {
				t.Errorf("animation none indeterminate range = %+v, want [0 20]", renderable)
			}
		})
		return nil
	})

	// Indeterminate rendering with animation uses the clock position.
	clock := NewMockClock(1)
	animBar := NewProgressBarBar(WithProgressBarBarClock(clock))
	animApp := wllNewConfiguredApp([]any{animBar}, WithAppCSS("Bar { width: 20; }"))
	wllRunApp(t, animApp, 40, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, animApp.Screen(), func() {
			if err := animBar.SetPercentage(nil); err != nil {
				t.Fatal(err)
			}
			renderable, _ := animBar.Render().(*Bar)
			// width=20, highlighted=5, total imaginary=25; start=(30*1)%50=30;
			// reflected=20; then start-=5 => 15, end=20.
			if renderable == nil || renderable.HighlightRange != [2]float64{15, 20} {
				t.Errorf("animated indeterminate range = %+v, want [15 20]", renderable)
			}
		})
		return nil
	})
}

func TestWLLProgressBarShowSubWidgetsTable(t *testing.T) {
	combos := []struct {
		bar, percentage, eta bool
	}{
		{true, true, true},
		{true, true, false},
		{true, false, true},
		{true, false, false},
		{false, true, true},
		{false, true, false},
		{false, false, true},
		{false, false, false},
	}
	for _, combo := range combos {
		name := fmt.Sprintf("bar_%v_pct_%v_eta_%v", combo.bar, combo.percentage, combo.eta)
		t.Run(name, func(t *testing.T) {
			pb := NewProgressBar(
				WithProgressBarShowBar(combo.bar),
				WithProgressBarShowPercentage(combo.percentage),
				WithProgressBarShowETA(combo.eta),
			)
			app := wllNewConfiguredApp([]any{pb}, WithAppCSS("ProgressBar { width: 40; }"))
			wllRunApp(t, app, 60, 6, func(pilot *Pilot) error {
				if err := wllPause(pilot); err != nil {
					return err
				}
				wllPump(t, pilot, app.Screen(), func() {
					has := func(id string) bool {
						_, err := pb.QueryOne(id)
						return err == nil
					}
					if has("#bar") != combo.bar {
						t.Errorf("has #bar = %v, want %v", has("#bar"), combo.bar)
					}
					if has("#percentage") != combo.percentage {
						t.Errorf("has #percentage = %v, want %v", has("#percentage"), combo.percentage)
					}
					if has("#eta") != combo.eta {
						t.Errorf("has #eta = %v, want %v", has("#eta"), combo.eta)
					}
					if (pb.barWidget != nil) != combo.bar {
						t.Errorf("barWidget present = %v, want %v", pb.barWidget != nil, combo.bar)
					}
					if (pb.percentageWidget != nil) != combo.percentage {
						t.Errorf("percentageWidget present = %v, want %v", pb.percentageWidget != nil, combo.percentage)
					}
					if (pb.etaWidget != nil) != combo.eta {
						t.Errorf("etaWidget present = %v, want %v", pb.etaWidget != nil, combo.eta)
					}
					if pb.percentageWidget != nil {
						if got := wllContentPlain(pb.percentageWidget.Render()); got != "--%" {
							t.Errorf("percentage status render = %q, want --%%", got)
						}
					}
					if pb.etaWidget != nil {
						if got := wllContentPlain(pb.etaWidget.Render()); got != "--:--:--" {
							t.Errorf("eta status render = %q, want --:--:--", got)
						}
					}
				})
				return nil
			})
		})
	}
}

func TestWLLProgressBarChildrenSyncETAAndGradient(t *testing.T) {
	clock := NewMockClock(0)
	gradient, err := txcolor.GradientFromStrings([]string{"red", "blue"})
	if err != nil {
		t.Fatal(err)
	}
	pb := NewProgressBar(WithProgressBarTotal(100), WithProgressBarClock(clock), WithProgressBarGradient(gradient))
	pb.Update(WithProgressBarUpdateProgress(50))
	app := wllNewConfiguredApp([]any{pb}, WithAppCSS("ProgressBar { width: 50; }"))
	wllRunApp(t, app, 70, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if pb.barWidget == nil || pb.percentageWidget == nil || pb.etaWidget == nil {
				t.Fatalf("composed children missing: bar=%v percentage=%v eta=%v", pb.barWidget, pb.percentageWidget, pb.etaWidget)
			}
			wllWantFloat(t, "bar child percentage", pb.barWidget.Percentage(), 0.5)
			if pb.barWidget.Gradient() != gradient {
				t.Errorf("bar child gradient = %p, want %p", pb.barWidget.Gradient(), gradient)
			}
			if got := wllContentPlain(pb.percentageWidget.Render()); got != "50%" {
				t.Errorf("percentage status = %q, want 50%%", got)
			}
			if got := wllContentPlain(pb.etaWidget.Render()); got != "--:--:--" {
				t.Errorf("initial eta status = %q, want --:--:--", got)
			}
			if pb.DisplayETA() != nil {
				t.Errorf("initial DisplayETA = %s, want nil", wllDerefInt(pb.DisplayETA()))
			}
		})
		// Advance time and progress so an ETA can be estimated.
		clock.SetTime(10)
		wllPump(t, pilot, app.Screen(), func() {
			pb.Update(WithProgressBarUpdateProgress(60))
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			eta := pb.DisplayETA()
			if eta == nil || *eta != 7 {
				t.Errorf("DisplayETA = %s, want 7", wllDerefInt(eta))
			}
			if got := wllContentPlain(pb.etaWidget.Render()); got != "00:00:07" {
				t.Errorf("eta status render = %q, want 00:00:07", got)
			}
			wllWantFloat(t, "bar child percentage after update", pb.barWidget.Percentage(), wllBarExpectedPercentage(pb.barWidget, 0.6))
			if got := wllContentPlain(pb.percentageWidget.Render()); got != "60%" {
				t.Errorf("percentage status after update = %q, want 60%%", got)
			}
			// Changing the total through Update resets the ETA.
			pb.Update(WithProgressBarUpdateTotal(wllFloatPtr(200)))
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if pb.DisplayETA() != nil {
				t.Errorf("DisplayETA after total change = %s, want nil", wllDerefInt(pb.DisplayETA()))
			}
			if got := wllContentPlain(pb.etaWidget.Render()); got != "--:--:--" {
				t.Errorf("eta status after total change = %q, want --:--:--", got)
			}
			wllWantFloat(t, "percentage after total 200", pb.Percentage(), 0.3)
			if got := wllContentPlain(pb.percentageWidget.Render()); got != "30%" {
				t.Errorf("percentage status after total change = %q, want 30%%", got)
			}
			wllWantFloat(t, "bar after total 200", pb.barWidget.Percentage(), wllBarExpectedPercentage(pb.barWidget, 0.3))
			// Returning to indeterminate clears percentage and bar highlight.
			pb.Update(WithProgressBarUpdateTotal(nil))
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if pb.Percentage() != nil {
				t.Errorf("percentage after total nil = %v, want nil", *pb.Percentage())
			}
			if pb.barWidget.Percentage() != nil {
				t.Errorf("bar percentage after total nil = %v, want nil", *pb.barWidget.Percentage())
			}
			if got := wllContentPlain(pb.percentageWidget.Render()); got != "--%" {
				t.Errorf("percentage status after total nil = %q, want --%%", got)
			}
			if got := wllContentPlain(pb.etaWidget.Render()); got != "--:--:--" {
				t.Errorf("eta status after total nil = %q, want --:--:--", got)
			}
			// Gradient updates propagate to the existing bar child.
			other, err := txcolor.GradientFromStrings([]string{"green", "yellow"})
			if err != nil {
				t.Fatal(err)
			}
			if err := pb.SetGradient(other); err != nil {
				t.Fatal(err)
			}
			if pb.barWidget.Gradient() != other {
				t.Errorf("bar child gradient after SetGradient = %p, want %p", pb.barWidget.Gradient(), other)
			}
		})
		return nil
	})
}

func TestWLLProgressBarSelectorsAreLinked(t *testing.T) {
	pb := NewProgressBar(WithProgressBarTotal(100))
	pb.Advance(25)
	app := wllNewConfiguredApp([]any{pb}, WithAppCSS("ProgressBar { width: 50; }"))
	wllRunApp(t, app, 70, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if pb.Progress() != 25 {
				t.Errorf("mounted progress = %v, want 25", pb.Progress())
			}
			if got := wllContentPlain(pb.percentageWidget.Render()); got != "25%" {
				t.Errorf("initial mounted percentage = %q, want 25%%", got)
			}
			wllWantFloat(t, "mounted bar percentage", pb.barWidget.Percentage(), 0.25)
			// Advance uses the default step of 1 and updates children.
			pb.Advance()
			if pb.Progress() != 26 {
				t.Errorf("progress after default Advance() = %v, want 26", pb.Progress())
			}
			if got := wllContentPlain(pb.percentageWidget.Render()); got != "26%" {
				t.Errorf("percentage after Advance = %q, want 26%%", got)
			}
			wllWantFloat(t, "bar percentage after Advance", pb.barWidget.Percentage(), wllBarExpectedPercentage(pb.barWidget, 0.26))
		})
		return nil
	})
}

// ---------------------------------------------------------------------------
// Footer
// ---------------------------------------------------------------------------

func wllFooterBindings() []txbinding.BindingType {
	group := txbinding.NewBindingGroup("Group", true)
	return []txbinding.BindingType{
		txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
		txbinding.NewBinding("b", "beta", txbinding.WithBindingDescription("Beta")),
		txbinding.NewBinding("g", "gamma", txbinding.WithBindingDescription("Gamma"), txbinding.WithBindingGroup(group)),
		txbinding.NewBinding("h", "delta", txbinding.WithBindingDescription("Delta"), txbinding.WithBindingGroup(group)),
		txbinding.NewBinding("z", "epsilon", txbinding.WithBindingDescription("Hidden"), txbinding.WithBindingShow(false)),
	}
}

func wllCollectFooterKeys(root any) []*FooterKey {
	var keys []*FooterKey
	var walk func(node any)
	walk = func(node any) {
		if node == nil {
			return
		}
		if key, ok := node.(*FooterKey); ok {
			keys = append(keys, key)
			return
		}
		wd := widgetOf(node)
		if wd == nil {
			return
		}
		for _, child := range wd.Children() {
			walk(child)
		}
	}
	wd := widgetOf(root)
	if wd == nil {
		return nil
	}
	for _, child := range wd.Children() {
		walk(child)
	}
	return keys
}

func wllFooterKeyByAction(keys []*FooterKey, action string) *FooterKey {
	for _, key := range keys {
		if key.Action == action {
			return key
		}
	}
	return nil
}

func wllFooterKeyActions(keys []*FooterKey) []string {
	actions := make([]string, 0, len(keys))
	for _, key := range keys {
		actions = append(actions, key.Action)
	}
	return actions
}

func wllFooterLabels(root *Footer) []string {
	labels := make([]string, 0)
	for _, child := range root.Children() {
		if label, ok := child.(*FooterLabel); ok {
			labels = append(labels, wllContentPlain(label.Content()))
		}
	}
	return labels
}

func wllFooterChildrenTypes(root *Footer) []string {
	types := make([]string, 0, len(root.Children()))
	for _, child := range root.Children() {
		types = append(types, fmt.Sprintf("%T", child))
	}
	return types
}

func wllWaitForCondition(pilot *Pilot, screen any, condition func() bool) bool {
	for i := 0; i < 20; i++ {
		if err := wllPause(pilot); err != nil {
			return false
		}
		ok := false
		if err := pilot.runOnScreenPump(screen, func() { ok = condition() }); err != nil {
			return false
		}
		if ok {
			return true
		}
	}
	return false
}

func TestWLLFooterCompositionAndRendering(t *testing.T) {
	footer := NewFooter()
	app := &wllApp{widgets: []any{footer}, bindings: wllFooterBindings()}
	app.Init(app)
	wllRunApp(t, app, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return len(footer.Children()) > 0 }) {
			return fmt.Errorf("footer did not compose any children")
		}
		wllPump(t, pilot, app.Screen(), func() {
			if !footer.BindingsReady() {
				t.Errorf("BindingsReady = false, want true")
			}
			if footer.Compact() {
				t.Errorf("Compact = true, want false")
			}
			if !footer.ShowCommandPalette() || !footer.CombineGroups() {
				t.Errorf("footer defaults showCommandPalette=%v combineGroups=%v, want true/true", footer.ShowCommandPalette(), footer.CombineGroups())
			}
			if got := footer.Styles().GridSizeColumns(); got != 4 {
				t.Errorf("GridSizeColumns = %d, want 4", got)
			}
			keys := wllCollectFooterKeys(footer)
			actions := wllFooterKeyActions(keys)
			wantActions := []string{"alpha", "beta", "gamma", "delta", "command_palette"}
			if !reflect.DeepEqual(actions, wantActions) {
				t.Fatalf("footer key actions = %v, want %v (children types %v)", actions, wantActions, wllFooterChildrenTypes(footer))
			}
			alphaKey := wllFooterKeyByAction(keys, "alpha")
			if alphaKey == nil {
				t.Fatalf("alpha key missing")
			}
			if alphaKey.Key != "a" || alphaKey.KeyDisplay != "a" || alphaKey.Description != "Alpha" {
				t.Errorf("alpha key = key %q display %q description %q", alphaKey.Key, alphaKey.KeyDisplay, alphaKey.Description)
			}
			if alphaKey.Compact() || alphaKey.HasClass("-compact") || alphaKey.HasClass("-grouped") || alphaKey.Disabled() {
				t.Errorf("alpha key compact=%v classes=%v disabled=%v, want standard/enabled", alphaKey.Compact(), alphaKey.Classes(), alphaKey.Disabled())
			}
			// Grouped consecutive bindings create a compact KeyGroup and label.
			gammaKey := wllFooterKeyByAction(keys, "gamma")
			deltaKey := wllFooterKeyByAction(keys, "delta")
			if gammaKey == nil || deltaKey == nil {
				t.Fatalf("grouped keys missing: gamma=%v delta=%v", gammaKey, deltaKey)
			}
			if gammaKey.Description != "" || deltaKey.Description != "" {
				t.Errorf("grouped descriptions = %q / %q, want empty", gammaKey.Description, deltaKey.Description)
			}
			if !gammaKey.HasClass("-grouped") || !deltaKey.HasClass("-grouped") {
				t.Errorf("grouped key classes = %v / %v, want -grouped", gammaKey.Classes(), deltaKey.Classes())
			}
			if tooltip, _ := alphaKey.Tooltip().(string); tooltip != "" {
				// Normal key without binding tooltip has no tooltip.
				t.Errorf("alpha key tooltip = %q, want empty", tooltip)
			}
			if tooltip, _ := gammaKey.Tooltip().(string); tooltip != "Gamma" {
				t.Errorf("gamma key tooltip = %q, want Gamma", tooltip)
			}
			var keyGroup *KeyGroup
			for _, child := range footer.Children() {
				if group, ok := child.(*KeyGroup); ok {
					keyGroup = group
					break
				}
			}
			if keyGroup == nil {
				t.Fatalf("KeyGroup child missing; children=%v", wllFooterChildrenTypes(footer))
			}
			if !keyGroup.HasClass("-compact") {
				t.Errorf("KeyGroup classes = %v, want -compact for compact binding group", keyGroup.Classes())
			}
			groupKeys := wllCollectFooterKeys(keyGroup)
			if got := wllFooterKeyActions(groupKeys); !reflect.DeepEqual(got, []string{"gamma", "delta"}) {
				t.Errorf("KeyGroup keys = %v, want [gamma delta]", got)
			}
			labels := wllFooterLabels(footer)
			if !reflect.DeepEqual(labels, []string{"Group"}) {
				t.Errorf("FooterLabels = %v, want [Group]", labels)
			}
			// Hidden bindings are not displayed.
			if hiddenKey := wllFooterKeyByAction(keys, "epsilon"); hiddenKey != nil {
				t.Errorf("hidden binding epsilon should not be displayed")
			}
			// Command palette key is always compact and right-docked.
			paletteKey := wllFooterKeyByAction(keys, "command_palette")
			if paletteKey == nil {
				t.Fatalf("command palette key missing")
			}
			if paletteKey.Key != "ctrl+p" || paletteKey.KeyDisplay != "^p" {
				t.Errorf("palette key = key %q display %q, want ctrl+p / ^p", paletteKey.Key, paletteKey.KeyDisplay)
			}
			if !paletteKey.HasClass("-command-palette") || !paletteKey.HasClass("-compact") || !paletteKey.Compact() {
				t.Errorf("palette key classes = %v compact=%v, want -command-palette and -compact", paletteKey.Classes(), paletteKey.Compact())
			}
			if paletteKey.Disabled() {
				t.Errorf("command palette key disabled = true, want false")
			}
			if tooltip, _ := paletteKey.Tooltip().(string); tooltip == "" {
				t.Errorf("command palette tooltip is empty")
			}
		})
		// Rendered footer line contains the visible descriptions and group label,
		// and not the hidden binding.
		lines := wllExportLines(app)
		footerLine := lines[len(lines)-1]
		for _, needle := range []string{"Alpha", "Beta", "Group", "^p"} {
			if !strings.Contains(footerLine, needle) {
				t.Errorf("footer line %q does not contain %q", footerLine, needle)
			}
		}
		if strings.Contains(footerLine, "Hidden") {
			t.Errorf("footer line %q contains hidden binding", footerLine)
		}
		if strings.Index(footerLine, "Group") < strings.Index(footerLine, "Beta") {
			t.Errorf("footer line order unexpected: %q", footerLine)
		}
		return nil
	})
}

func TestWLLFooterCompactPropagation(t *testing.T) {
	footer := NewFooter()
	app := &wllApp{widgets: []any{footer}, bindings: wllFooterBindings()}
	app.Init(app)
	wllRunApp(t, app, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return len(wllCollectFooterKeys(footer)) >= 5 }) {
			return fmt.Errorf("footer did not compose keys")
		}
		wllPump(t, pilot, app.Screen(), func() {
			if err := footer.SetCompact(true); err != nil {
				t.Fatal(err)
			}
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if !footer.Compact() || !footer.HasClass("-compact") {
				t.Errorf("footer compact=%v classes=%v, want compact and -compact", footer.Compact(), footer.Classes())
			}
			keys := wllCollectFooterKeys(footer)
			for _, key := range keys {
				if !key.Compact() || !key.HasClass("-compact") {
					t.Errorf("key %s compact=%v classes=%v, want compact after footer compact toggle", key.Action, key.Compact(), key.Classes())
				}
			}
		})
		wllPump(t, pilot, app.Screen(), func() {
			if err := footer.SetCompact(false); err != nil {
				t.Fatal(err)
			}
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if footer.Compact() || footer.HasClass("-compact") {
				t.Errorf("footer compact=%v classes=%v, want standard after toggle", footer.Compact(), footer.Classes())
			}
			keys := wllCollectFooterKeys(footer)
			for _, key := range keys {
				if key.HasClass("-command-palette") {
					if !key.Compact() || !key.HasClass("-compact") {
						t.Errorf("command palette key compact=%v classes=%v, want always compact", key.Compact(), key.Classes())
					}
					continue
				}
				if key.Compact() || key.HasClass("-compact") {
					t.Errorf("key %s compact=%v classes=%v, want standard after footer toggle", key.Action, key.Compact(), key.Classes())
				}
			}
		})
		return nil
	})
}

func TestWLLFooterCompactOptionAndOnMount(t *testing.T) {
	footer := NewFooter(WithFooterCompact(true))
	app := &wllApp{widgets: []any{footer}, bindings: wllFooterBindings()}
	app.Init(app)
	wllRunApp(t, app, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return len(wllCollectFooterKeys(footer)) > 0 }) {
			return fmt.Errorf("footer did not compose")
		}
		wllPump(t, pilot, app.Screen(), func() {
			if !footer.Compact() || !footer.HasClass("-compact") {
				t.Errorf("footer option compact=%v classes=%v, want compact", footer.Compact(), footer.Classes())
			}
			for _, key := range wllCollectFooterKeys(footer) {
				if !key.Compact() {
					t.Errorf("key %s compact=false, want true with WithFooterCompact", key.Action)
				}
			}
		})
		return nil
	})

	// Setting compact from the app's on_mount mirrors the upstream snapshot app.
	footer2 := NewFooter()
	app2 := &wllApp{widgets: []any{footer2}, bindings: wllFooterBindings()}
	app2.onMount = func() { _ = footer2.SetCompact(true) }
	app2.Init(app2)
	wllRunApp(t, app2, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app2.Screen(), func() bool { return len(wllCollectFooterKeys(footer2)) > 0 }) {
			return fmt.Errorf("footer2 did not compose")
		}
		wllPump(t, pilot, app2.Screen(), func() {
			if !footer2.Compact() || !footer2.HasClass("-compact") {
				t.Errorf("footer compact from on_mount = %v classes=%v, want compact", footer2.Compact(), footer2.Classes())
			}
			for _, key := range wllCollectFooterKeys(footer2) {
				if !key.Compact() {
					t.Errorf("key %s compact=false after on_mount compact", key.Action)
				}
			}
		})
		return nil
	})
}

func TestWLLFooterDynamicBindingsRecompose(t *testing.T) {
	footer := NewFooter()
	app := &wllApp{widgets: []any{footer}, bindings: []txbinding.BindingType{
		txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
		txbinding.NewBinding("b", "beta", txbinding.WithBindingDescription("Beta")),
		txbinding.NewBinding("c", "gamma", txbinding.WithBindingDescription("Gamma")),
	}}
	app.checkAction = func(action string) *bool {
		switch action {
		case "beta":
			return nil // enabled=False (shown disabled)
		case "gamma":
			return wllBoolPtr(true)
		}
		return wllBoolPtr(true)
	}
	app.Init(app)
	wllRunApp(t, app, 50, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return len(wllCollectFooterKeys(footer)) >= 4 }) {
			return fmt.Errorf("footer did not compose keys")
		}
		wllPump(t, pilot, app.Screen(), func() {
			keys := wllCollectFooterKeys(footer)
			betaKey := wllFooterKeyByAction(keys, "beta")
			gammaKey := wllFooterKeyByAction(keys, "gamma")
			if betaKey == nil || gammaKey == nil {
				t.Fatalf("keys missing: beta=%v gamma=%v actions=%v", betaKey, gammaKey, wllFooterKeyActions(keys))
			}
			if !betaKey.Disabled() || !betaKey.HasClass("-disabled") {
				t.Errorf("beta should be disabled: disabled=%v classes=%v", betaKey.Disabled(), betaKey.Classes())
			}
			if gammaKey.Disabled() || gammaKey.HasClass("-disabled") {
				t.Errorf("gamma should be enabled: disabled=%v classes=%v", gammaKey.Disabled(), gammaKey.Classes())
			}
			// Change action states: beta hidden, gamma disabled.
			app.checkAction = func(action string) *bool {
				switch action {
				case "beta":
					return wllBoolPtr(false)
				case "gamma":
					return nil
				}
				return wllBoolPtr(true)
			}
			screen := app.Screen().(*Screen)
			screen.RefreshBindings()
		})
		if !wllWaitForCondition(pilot, app.Screen(), func() bool {
			keys := wllCollectFooterKeys(footer)
			return len(keys) == 3 && wllFooterKeyByAction(keys, "beta") == nil
		}) {
			return fmt.Errorf("footer did not recompose after bindings update")
		}
		wllPump(t, pilot, app.Screen(), func() {
			keys := wllCollectFooterKeys(footer)
			if got := wllFooterKeyActions(keys); !reflect.DeepEqual(got, []string{"alpha", "gamma", "command_palette"}) {
				t.Errorf("keys after recompose = %v, want [alpha gamma command_palette]", got)
			}
			gammaKey := wllFooterKeyByAction(keys, "gamma")
			if gammaKey == nil || !gammaKey.Disabled() || !gammaKey.HasClass("-disabled") {
				t.Errorf("gamma after recompose disabled=%v classes=%v, want disabled", gammaKey.Disabled(), gammaKey.Classes())
			}
			alphaKey := wllFooterKeyByAction(keys, "alpha")
			if alphaKey == nil || alphaKey.Disabled() {
				t.Errorf("alpha after recompose = %v, want enabled", alphaKey)
			}
			// No stale FooterLabel/KeyGroup children remain.
			if labels := wllFooterLabels(footer); len(labels) != 0 {
				t.Errorf("labels after recompose = %v, want none", labels)
			}
		})
		return nil
	})
}

func TestWLLFooterKeyClickAndDisabledBell(t *testing.T) {
	footer := NewFooter()
	app := &wllApp{widgets: []any{footer}, bindings: []txbinding.BindingType{
		txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
		txbinding.NewBinding("b", "beta", txbinding.WithBindingDescription("Beta")),
	}}
	app.checkAction = func(action string) *bool {
		if action == "beta" {
			return nil // disabled but shown
		}
		return wllBoolPtr(true)
	}
	app.Init(app)
	wllRunApp(t, app, 50, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return len(wllCollectFooterKeys(footer)) >= 3 }) {
			return fmt.Errorf("footer did not compose keys")
		}
		var alphaKey, betaKey *FooterKey
		wllPump(t, pilot, app.Screen(), func() {
			keys := wllCollectFooterKeys(footer)
			alphaKey = wllFooterKeyByAction(keys, "alpha")
			betaKey = wllFooterKeyByAction(keys, "beta")
		})
		if alphaKey == nil || betaKey == nil {
			return fmt.Errorf("missing footer keys: alpha=%v beta=%v", alphaKey, betaKey)
		}
		ok, err := pilot.Click(alphaKey)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("clicking alpha FooterKey did not hit")
		}
		if pauseErr := wllPause(pilot); pauseErr != nil {
			return pauseErr
		}
		if got := app.alphaCount.Load(); got != 1 {
			t.Errorf("alpha action count = %d, want 1", got)
		}
		ok, err = pilot.Click(betaKey)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("clicking beta FooterKey did not hit")
		}
		if pauseErr := wllPause(pilot); pauseErr != nil {
			return pauseErr
		}
		if got := app.betaCount.Load(); got != 0 {
			t.Errorf("disabled beta action count = %d, want 0", got)
		}
		if got := app.bellCount.Load(); got == 0 {
			t.Errorf("disabled key click did not ring bell")
		}
		return nil
	})
}

func TestWLLFooterCommandPaletteConfiguration(t *testing.T) {
	// Hidden via Footer.show_command_palette.
	footer := NewFooter(WithFooterShowCommandPalette(false))
	app := &wllApp{widgets: []any{footer}, bindings: []txbinding.BindingType{
		txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
	}}
	app.Init(app)
	wllRunApp(t, app, 50, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app.Screen(), func() bool { return len(wllCollectFooterKeys(footer)) == 1 }) {
			return fmt.Errorf("footer keys not composed: %v", wllFooterKeyActions(wllCollectFooterKeys(footer)))
		}
		wllPump(t, pilot, app.Screen(), func() {
			keys := wllCollectFooterKeys(footer)
			if len(keys) != 1 || keys[0].Action != "alpha" {
				t.Errorf("keys = %v, want only alpha", wllFooterKeyActions(keys))
			}
			if footer.ShowCommandPalette() {
				t.Errorf("ShowCommandPalette() = true, want false with option")
			}
		})
		return nil
	})

	// App disables the command palette entirely.
	footer2 := NewFooter()
	app2 := &wllApp{widgets: []any{footer2}, bindings: []txbinding.BindingType{
		txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
	}}
	app2.Init(app2, WithAppEnableCommandPalette(false))
	wllRunApp(t, app2, 50, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app2.Screen(), func() bool { return len(wllCollectFooterKeys(footer2)) == 1 }) {
			return fmt.Errorf("footer2 keys not composed: %v", wllFooterKeyActions(wllCollectFooterKeys(footer2)))
		}
		wllPump(t, pilot, app2.Screen(), func() {
			keys := wllCollectFooterKeys(footer2)
			if wllFooterKeyByAction(keys, "command_palette") != nil {
				t.Errorf("command palette key rendered when command palette disabled: %v", wllFooterKeyActions(keys))
			}
		})
		return nil
	})

	// Custom command palette binding key.
	footer3 := NewFooter()
	app3 := &wllApp{widgets: []any{footer3}, bindings: []txbinding.BindingType{
		txbinding.NewBinding("a", "alpha", txbinding.WithBindingDescription("Alpha")),
	}}
	app3.Init(app3, WithAppCommandPaletteBinding("ctrl+backslash"))
	wllRunApp(t, app3, 60, 10, func(pilot *Pilot) error {
		if !wllWaitForCondition(pilot, app3.Screen(), func() bool {
			return wllFooterKeyByAction(wllCollectFooterKeys(footer3), "command_palette") != nil
		}) {
			return fmt.Errorf("custom palette key not composed")
		}
		wllPump(t, pilot, app3.Screen(), func() {
			palette := wllFooterKeyByAction(wllCollectFooterKeys(footer3), "command_palette")
			if palette == nil {
				t.Fatalf("command palette key missing")
			}
			if palette.Key != "ctrl+backslash" {
				t.Errorf("palette key = %q, want ctrl+backslash", palette.Key)
			}
			if palette.KeyDisplay == "" {
				t.Errorf("palette key display is empty")
			}
		})
		return nil
	})
}

func TestWLLFooterWidgetsAndOptions(t *testing.T) {
	footer := NewFooter()
	if footer.DOMCSSTypeName() != "Footer" {
		t.Errorf("Footer CSS type = %q", footer.DOMCSSTypeName())
	}
	if footer.DOMCanFocus() || footer.DOMCanFocusChildren() || footer.DOMAllowSelect() {
		t.Errorf("Footer accessibility flags unexpected: focus=%v children=%v select=%v", footer.DOMCanFocus(), footer.DOMCanFocusChildren(), footer.DOMAllowSelect())
	}
	keyGroup := NewKeyGroup()
	if keyGroup.DOMCSSTypeName() != "KeyGroup" || keyGroup.DOMDefaultCSS() != KeyGroupDefaultCSS {
		t.Errorf("KeyGroup DOM config unexpected")
	}
	if footerKey := NewFooterKey("a", "a", "Alpha", "alpha"); footerKey.DOMCSSTypeName() != "FooterKey" {
		t.Errorf("FooterKey CSS type = %q", footerKey.DOMCSSTypeName())
	} else {
		if classes := footerKey.DOMComponentClasses(); len(classes) != 2 {
			t.Errorf("FooterKey component classes = %v, want 2", classes)
		}
		if footerKey.DOMAllowSelect() {
			t.Errorf("FooterKey AllowSelect = true, want false")
		}
		if _, ok := footerKey.Tooltip().(string); ok {
			t.Errorf("FooterKey tooltip should be nil without option")
		}
		if footerKey.Disabled() {
			t.Errorf("FooterKey disabled = true, want false")
		}
	}
	disabledKey := NewFooterKey("x", "X", "Xray", "xray", WithFooterKeyDisabled(true), WithFooterKeyTooltip("X tip"))
	if !disabledKey.Disabled() || !disabledKey.HasClass("-disabled") {
		t.Errorf("disabled FooterKey disabled=%v classes=%v, want disabled and -disabled", disabledKey.Disabled(), disabledKey.Classes())
	}
	if tooltip, _ := disabledKey.Tooltip().(string); tooltip != "X tip" {
		t.Errorf("FooterKey tooltip = %q, want X tip", tooltip)
	}
	// FooterLabel content and CSS type.
	label := NewFooterLabel("Group text")
	if label.DOMCSSTypeName() != "FooterLabel" {
		t.Errorf("FooterLabel CSS type = %q", label.DOMCSSTypeName())
	}
	if got := wllContentPlain(label.Content()); got != "Group text" {
		t.Errorf("FooterLabel content = %q, want Group text", got)
	}
	// FooterKey render uses the embedded component padding via CSS; outside an
	// app the component styles are unavailable, so exercise the direct default
	// helper path with a simple tooltip-only key check.
}

// ---------------------------------------------------------------------------
// Header
// ---------------------------------------------------------------------------

func wllHeaderTitlePlain(header *Header) string {
	if header == nil || header.titleWidget == nil {
		return ""
	}
	return wllContentPlain(header.titleWidget.Content())
}

func TestWLLHeaderRenderingAndWidgetConfig(t *testing.T) {
	header := NewHeader()
	app := wllNewConfiguredApp([]any{header}, WithAppTitle("My App"))
	wllRunApp(t, app, 60, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if header.DOMCSSTypeName() != "Header" || header.DOMDefaultCSS() != HeaderDefaultCSS {
				t.Errorf("Header DOM config unexpected")
			}
			if header.ShowClock() {
				t.Errorf("default ShowClock = true, want false")
			}
			if header.Tall() || header.HasClass("-tall") {
				t.Errorf("default Tall = true/class present, want false")
			}
			if header.iconWidget == nil || header.titleWidget == nil || header.clockSpace == nil || header.clockWidget != nil {
				t.Fatalf("composed widgets = icon %v title %v clock %v space %v", header.iconWidget, header.titleWidget, header.clockWidget, header.clockSpace)
			}
			types := make([]string, 0, len(header.Children()))
			for _, child := range header.Children() {
				types = append(types, fmt.Sprintf("%T", child))
			}
			wantTypes := []string{"*textual.HeaderIcon", "*textual.HeaderTitle", "*textual.HeaderClockSpace"}
			if !reflect.DeepEqual(types, wantTypes) {
				t.Errorf("Header children = %v, want %v", types, wantTypes)
			}
			if got := wllHeaderTitlePlain(header); got != "My App" {
				t.Errorf("initial title = %q, want My App", got)
			}
			if got := header.ScreenTitle(); got != "My App" {
				t.Errorf("ScreenTitle() = %q, want My App", got)
			}
			if got := header.ScreenSubTitle(); got != "" {
				t.Errorf("ScreenSubTitle() = %q, want empty", got)
			}
			if got := header.Icon(); got != "⭘" {
				t.Errorf("Header.Icon() = %q, want ⭘", got)
			}
			if got := header.iconWidget.Icon(); got != "⭘" {
				t.Errorf("HeaderIcon.Icon() = %q, want ⭘", got)
			}
			if tooltip, _ := header.iconWidget.Tooltip().(string); tooltip != "Open the command palette" {
				t.Errorf("HeaderIcon tooltip = %q, want Open the command palette", tooltip)
			}
			if header.iconWidget.Disabled() {
				t.Errorf("HeaderIcon disabled = true, want false with command palette enabled")
			}
			if header.TimeFormat() != "%X" || header.titleWidget.DOMDefaultCSS() != HeaderTitleDefaultCSS {
				t.Errorf("Header default time_format = %q, title CSS mismatch", header.TimeFormat())
			}
			if header.iconWidget.DOMDefaultCSS() != HeaderIconDefaultCSS || header.clockSpace.DOMDefaultCSS() != HeaderClockSpaceDefaultCSS {
				t.Errorf("Header child default CSS mismatch")
			}
			if got := wllContentPlain(header.clockSpace.Render()); got != "" {
				t.Errorf("HeaderClockSpace.Render() = %q, want empty", got)
			}
		})
		lines := wllExportLines(app)
		if len(lines) == 0 {
			t.Fatalf("no rendered lines")
		}
		if !strings.Contains(lines[0], "⭘") || !strings.Contains(lines[0], "My App") {
			t.Errorf("header line = %q, want icon and title", lines[0])
		}
		return nil
	})
}

func TestWLLHeaderTallToggleAndIconUpdates(t *testing.T) {
	header := NewHeader()
	app := wllNewConfiguredApp([]any{header}, WithAppTitle("Title"))
	wllRunApp(t, app, 50, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			header.OnClick()
			if !header.HasClass("-tall") {
				t.Errorf("after OnClick classes = %v, want -tall", header.Classes())
			}
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		// Clicking the title widget bubbles to Header._on_click.
		ok, err := pilot.Click(header.titleWidget)
		if err != nil {
			return err
		}
		if !ok {
			t.Logf("click on HeaderTitle did not hit directly")
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			// One direct click plus one bubbled click leave the class off.
			if header.HasClass("-tall") {
				t.Errorf("after second click classes = %v, want -tall removed", header.Classes())
			}
			if err := header.SetTall(true); err != nil {
				t.Fatal(err)
			}
			if !header.Tall() || !header.HasClass("-tall") {
				t.Errorf("SetTall(true) tall=%v classes=%v", header.Tall(), header.Classes())
			}
			if err := header.SetTall(false); err != nil {
				t.Fatal(err)
			}
			if header.Tall() || header.HasClass("-tall") {
				t.Errorf("SetTall(false) tall=%v classes=%v", header.Tall(), header.Classes())
			}
			if err := header.SetIcon("X"); err != nil {
				t.Fatal(err)
			}
			if header.Icon() != "X" || header.iconWidget.Icon() != "X" {
				t.Errorf("after SetIcon header=%q child=%q, want X", header.Icon(), header.iconWidget.Icon())
			}
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		lines := wllExportLines(app)
		if !strings.Contains(lines[0], "X") || !strings.Contains(lines[0], "Title") {
			t.Errorf("header line after icon update = %q, want X and Title", lines[0])
		}
		return nil
	})
}

func TestWLLHeaderClockOptionsAndRender(t *testing.T) {
	// Positional show_clock and options.
	if header := NewHeader(true); !header.ShowClock() {
		t.Errorf("NewHeader(true) ShowClock = false, want true")
	}
	if header := NewHeader(false); header.ShowClock() {
		t.Errorf("NewHeader(false) ShowClock = true, want false")
	}
	header := NewHeader(true, WithHeaderTimeFormat("%H:%M"))
	thisYear := fmt.Sprintf("%d", time.Now().Year())
	app := wllNewConfiguredApp([]any{header}, WithAppTitle("Clock App"))
	wllRunApp(t, app, 60, 8, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if !header.ShowClock() {
				t.Errorf("ShowClock = false, want true")
			}
			if header.clockWidget == nil || header.clockSpace != nil {
				t.Fatalf("clock children: clock=%v space=%v", header.clockWidget, header.clockSpace)
			}
			clock := header.clockWidget
			if got := clock.TimeFormat(); got != "%H:%M" {
				t.Errorf("HeaderClock.TimeFormat() = %q, want %%H:%%M", got)
			}
			if header.TimeFormat() != "%H:%M" {
				t.Errorf("Header.TimeFormat() = %q, want %%H:%%M", header.TimeFormat())
			}
			types := make([]string, 0, len(header.Children()))
			for _, child := range header.Children() {
				types = append(types, fmt.Sprintf("%T", child))
			}
			wantTypes := []string{"*textual.HeaderIcon", "*textual.HeaderTitle", "*textual.HeaderClock"}
			if !reflect.DeepEqual(types, wantTypes) {
				t.Errorf("Header children = %v, want %v", types, wantTypes)
			}
			if clock.DOMCSSTypeName() != "HeaderClock" || clock.DOMDefaultCSS() != HeaderClockDefaultCSS {
				t.Errorf("HeaderClock DOM config unexpected")
			}
			rendered, ok := clock.Render().(*richcore.Text)
			if !ok {
				t.Fatalf("HeaderClock.Render() = %T, want *rich.Text", clock.Render())
			}
			plain := rendered.Plain()
			if len(plain) != 5 || plain[2] != ':' {
				t.Errorf("clock render = %q, want HH:MM", plain)
			}
			if err := header.SetTimeFormat("%Y"); err != nil {
				t.Fatal(err)
			}
			if clock.TimeFormat() != "%Y" {
				t.Errorf("clock time format after SetTimeFormat = %q, want %%Y", clock.TimeFormat())
			}
			yearRendered := clock.Render().(*richcore.Text).Plain()
			if yearRendered != thisYear {
				t.Errorf("clock render with %%Y = %q, want %q", yearRendered, thisYear)
			}
		})
		return nil
	})

	// Standalone HeaderClock APIs.
	clock := NewHeaderClock()
	if clock.TimeFormat() != "%X" {
		t.Errorf("default HeaderClock TimeFormat = %q, want %%X", clock.TimeFormat())
	}
	if clock.DOMCSSTypeName() != "HeaderClock" || clock.DOMDefaultCSS() != HeaderClockDefaultCSS {
		t.Errorf("standalone HeaderClock DOM config unexpected")
	}
	if err := clock.SetTimeFormat("%Y"); err != nil {
		t.Fatal(err)
	}
	if clock.TimeFormat() != "%Y" {
		t.Errorf("standalone clock TimeFormat = %q, want %%Y", clock.TimeFormat())
	}
	if rendered, ok := clock.Render().(*richcore.Text); !ok || rendered.Plain() != thisYear {
		t.Errorf("standalone clock render = %T %q, want year %q", clock.Render(), wllContentPlain(clock.Render()), thisYear)
	}
	space := NewHeaderClockSpace()
	if space.DOMCSSTypeName() != "HeaderClockSpace" || space.DOMDefaultCSS() != HeaderClockSpaceDefaultCSS {
		t.Errorf("HeaderClockSpace DOM config unexpected")
	}
	if got := wllContentPlain(space.Render()); got != "" {
		t.Errorf("HeaderClockSpace render = %q, want empty", got)
	}
}

func TestWLLHeaderIconAndTitleWidgets(t *testing.T) {
	icon := NewHeaderIcon()
	if icon.DOMCSSTypeName() != "HeaderIcon" || icon.DOMDefaultCSS() != HeaderIconDefaultCSS {
		t.Errorf("HeaderIcon DOM config unexpected")
	}
	if icon.Icon() != "⭘" {
		t.Errorf("default HeaderIcon.Icon = %q, want ⭘", icon.Icon())
	}
	if err := icon.SetIcon("★"); err != nil {
		t.Fatal(err)
	}
	if icon.Icon() != "★" {
		t.Errorf("HeaderIcon.Icon after set = %q, want ★", icon.Icon())
	}
	if got := wllContentPlain(icon.Render()); got != "★" {
		t.Errorf("HeaderIcon.Render() = %q, want ★", got)
	}
	title := NewHeaderTitle("Hello")
	if title.DOMCSSTypeName() != "HeaderTitle" || title.DOMDefaultCSS() != HeaderTitleDefaultCSS {
		t.Errorf("HeaderTitle DOM config unexpected")
	}
	if got := wllContentPlain(title.Content()); got != "Hello" {
		t.Errorf("HeaderTitle content = %q, want Hello", got)
	}
	emptyTitle := NewHeaderTitle(WithID("title"))
	if emptyTitle.ID() != "title" {
		t.Errorf("HeaderTitle id = %q, want title", emptyTitle.ID())
	}
	if got := wllContentPlain(emptyTitle.Content()); got != "" {
		t.Errorf("empty HeaderTitle content = %q, want empty", got)
	}
	// Header has no native Go method for this; ScreenTitle falls back cleanly.
	header := NewHeader()
	if got := header.ScreenTitle(); got != "" {
		t.Logf("unattached ScreenTitle = %q", got)
	}
}

func TestWLLHeaderTitleAppAndScreenPrecedence(t *testing.T) {
	header := NewHeader()
	app := wllNewConfiguredApp([]any{header}, WithAppTitle("App Title"), WithAppSubTitle("App Sub"))
	wllRunApp(t, app, 60, 10, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := wllHeaderTitlePlain(header); got != "App Title — App Sub" {
				t.Errorf("initial title = %q, want App Title — App Sub", got)
			}
			// App title and sub-title reactive updates.
			if err := app.SetTitle("New App"); err != nil {
				t.Fatal(err)
			}
			if err := app.SetSubTitle("New Sub"); err != nil {
				t.Fatal(err)
			}
			if got := wllHeaderTitlePlain(header); got != "New App — New Sub" {
				t.Errorf("title after app updates = %q, want New App — New Sub", got)
			}
		})
		// Screen title overrides app title via the polling timer.
		wllPump(t, pilot, app.Screen(), func() {
			screen := app.Screen().(*Screen)
			screen.SetTitle("Screen Only")
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := wllHeaderTitlePlain(header); got != "Screen Only — New Sub" {
				t.Errorf("title after screen title = %q, want Screen Only — New Sub", got)
			}
			if got := header.ScreenTitle(); got != "Screen Only" {
				t.Errorf("ScreenTitle() = %q, want Screen Only", got)
			}
			// App title changes do not override a set screen title.
			if err := app.SetTitle("Ignored App"); err != nil {
				t.Fatal(err)
			}
			if got := wllHeaderTitlePlain(header); got != "Screen Only — New Sub" {
				t.Errorf("title after ignored app title = %q, want Screen Only — New Sub", got)
			}
			// Screen sub-title override.
			screen := app.Screen().(*Screen)
			screen.SetSubTitle("Screen Sub")
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := wllHeaderTitlePlain(header); got != "Screen Only — Screen Sub" {
				t.Errorf("title after screen subtitle = %q, want Screen Only — Screen Sub", got)
			}
			if got := header.ScreenSubTitle(); got != "Screen Sub" {
				t.Errorf("ScreenSubTitle() = %q, want Screen Sub", got)
			}
			// Clearing screen title/sub-title falls back to app values.
			screen := app.Screen().(*Screen)
			screen.SetTitle(nil)
			screen.SetSubTitle(nil)
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := wllHeaderTitlePlain(header); got != "Ignored App — New Sub" {
				t.Errorf("title after screen title cleared = %q, want Ignored App — New Sub", got)
			}
			if got := header.ScreenTitle(); got != "Ignored App" {
				t.Errorf("ScreenTitle() after clearing = %q, want Ignored App", got)
			}
			if got := header.ScreenSubTitle(); got != "New Sub" {
				t.Errorf("ScreenSubTitle() after clearing = %q, want New Sub", got)
			}
			// Empty string is a set title (not None), while nil means unset.
			empty := ""
			screen := app.Screen().(*Screen)
			screen.Title = &empty
			if got := header.ScreenTitle(); got != "" {
				t.Errorf("ScreenTitle() with *string empty = %q, want empty", got)
			}
			screen.Title = nil
			// Sub-title reactive updates still flow to the title widget.
			if err := app.SetSubTitle("Latest Sub"); err != nil {
				t.Fatal(err)
			}
			if got := wllHeaderTitlePlain(header); got != "Ignored App — Latest Sub" {
				t.Errorf("title after latest subtitle = %q, want Ignored App — Latest Sub", got)
			}
		})
		return nil
	})
}

func TestWLLHeaderSubTitleOnlyAndNoSubTitle(t *testing.T) {
	// Sub-title only (empty app title) still formats with separator.
	header := NewHeader()
	app := wllNewConfiguredApp([]any{header}, WithAppTitle(""), WithAppSubTitle("Only Sub"))
	wllRunApp(t, app, 50, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if got := wllHeaderTitlePlain(header); got != " — Only Sub" {
				t.Errorf("empty title + subtitle = %q, want ' — Only Sub'", got)
			}
		})
		return nil
	})
	// No sub-title: plain title without separator.
	header2 := NewHeader()
	app2 := wllNewConfiguredApp([]any{header2}, WithAppTitle("Solo"))
	wllRunApp(t, app2, 50, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app2.Screen(), func() {
			if got := wllHeaderTitlePlain(header2); got != "Solo" {
				t.Errorf("solo title = %q, want Solo", got)
			}
			if got := wllContentPlain(header2.FormatTitle()); got != "Solo" {
				t.Errorf("FormatTitle() = %q, want Solo", got)
			}
		})
		return nil
	})
}

func TestWLLHeaderCommandPaletteDisabled(t *testing.T) {
	header := NewHeader()
	app := wllNewConfiguredApp([]any{header}, WithAppTitle("No Palette"), WithAppEnableCommandPalette(false))
	wllRunApp(t, app, 50, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if header.iconWidget == nil {
				t.Fatalf("icon widget missing")
			}
			if !header.iconWidget.Disabled() {
				t.Errorf("HeaderIcon disabled = false, want true when command palette disabled")
			}
			if tooltip, _ := header.iconWidget.Tooltip().(string); tooltip != "" {
				t.Errorf("HeaderIcon tooltip = %q, want empty when command palette disabled", tooltip)
			}
		})
		return nil
	})
}

func TestWLLHeaderIconOnClick(t *testing.T) {
	header := NewHeader()
	app := wllNewConfiguredApp([]any{header}, WithAppTitle("Click"))
	wllRunApp(t, app, 50, 6, func(pilot *Pilot) error {
		if err := wllPause(pilot); err != nil {
			return err
		}
		wllPump(t, pilot, app.Screen(), func() {
			if header.iconWidget == nil {
				t.Fatalf("icon widget missing")
			}
			// A nil event is tolerated; a real Click is stopped.
			header.iconWidget.OnClick(nil)
			click := &Click{}
			header.iconWidget.OnClick(click)
			if !click.Stopped() {
				t.Errorf("HeaderIcon.OnClick did not stop click event")
			}
		})
		if err := wllPause(pilot); err != nil {
			return err
		}
		return nil
	})
}

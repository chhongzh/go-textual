package textual

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// typedWatchOwner is a minimal ReactiveHost used by the typed watcher tests.
type typedWatchOwner struct {
	txreactive.ReactiveHostBase
	state  txreactive.ReactiveState
	closed atomic.Bool
	mu     sync.Mutex
	calls  []string
}

func newTypedWatchOwner() *typedWatchOwner {
	return &typedWatchOwner{}
}

func (o *typedWatchOwner) ReactiveNodeName() string                 { return "TypedWatchOwner" }
func (o *typedWatchOwner) ReactiveInitialized() bool                { return true }
func (o *typedWatchOwner) ReactiveState() *txreactive.ReactiveState { return &o.state }
func (o *typedWatchOwner) ReactiveClosing() bool                    { return o.closed.Load() }
func (o *typedWatchOwner) snapshot() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.calls...)
}

// reactiveFuncValueID calls reactive.FuncValueID through a package-level
// function value; direct calls are inlined and collapse identity checks.
var reactiveFuncValueID = txreactive.FuncValueID

// recordMethod is a bound method value used to test duplicate detection
// across receivers.
func (o *typedWatchOwner) recordMethod(oldValue, newValue int) {
	o.mu.Lock()
	o.calls = append(o.calls, "method:"+itoa(oldValue)+"->"+itoa(newValue))
	o.mu.Unlock()
}

func TestFuncValueIdentity(t *testing.T) {
	first := newTypedWatchOwner()
	second := newTypedWatchOwner()
	plain := func() {}

	if reactiveFuncValueID(nil) != 0 {
		t.Error("funcValueID(nil) should be 0")
	}
	if reactiveFuncValueID(42) != 0 {
		t.Error("funcValueID(non-function) should be 0")
	}
	if reactiveFuncValueID((func())(nil)) != 0 {
		t.Error("funcValueID(typed nil) should be 0")
	}
	plainID := reactiveFuncValueID(plain)
	if plainID == 0 || plainID != reactiveFuncValueID(plain) {
		t.Error("a plain function should have a stable non-zero identity")
	}
	if reactiveFuncValueID(first.recordMethod) == reactiveFuncValueID(second.recordMethod) {
		t.Error("method values bound to different receivers must have different identities")
	}
	firstMethodID := reactiveFuncValueID(first.recordMethod)
	secondMethodID := reactiveFuncValueID(first.recordMethod)
	if firstMethodID == secondMethodID {
		t.Error("separately evaluated method values should have distinct identities")
	}
	bound := first.recordMethod
	boundID := reactiveFuncValueID(bound)
	if boundID != reactiveFuncValueID(bound) {
		t.Error("the same method value variable should have a stable identity")
	}
	closureA := func() {}
	closureB := func() {}
	if reactiveFuncValueID(closureA) == reactiveFuncValueID(closureB) {
		t.Error("distinct closures should have distinct identities")
	}
}

func TestSameWatcherCallbackDistinguishesReceivers(t *testing.T) {
	first := newTypedWatchOwner()
	second := newTypedWatchOwner()
	if txreactive.SameWatcherCallback(first.recordMethod, second.recordMethod) {
		t.Error("method values of different receivers should not be considered duplicates")
	}
	bound := first.recordMethod
	if !txreactive.SameWatcherCallback(bound, bound) {
		t.Error("the same function value should be a duplicate")
	}
}

func TestWatchReactiveDifferentReceivers(t *testing.T) {
	watched := newReactiveTestHost("Watched")
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, watched, reactive, "count")
	txreactive.InitializeReactives(watched)

	first := newTypedWatchOwner()
	second := newTypedWatchOwner()
	firstBound := first.recordMethod
	if err := txreactive.WatchReactive(first, watched, "count", firstBound, false); err != nil {
		t.Fatal(err)
	}
	if err := txreactive.WatchReactive(first, watched, "count", second.recordMethod, false); err != nil {
		t.Fatal(err)
	}
	// Re-registering the same function value variable is still deduplicated.
	if err := txreactive.WatchReactive(first, watched, "count", firstBound, false); err != nil {
		t.Fatal(err)
	}
	if err := reactive.Set(4); err != nil {
		t.Fatal(err)
	}
	if got := first.snapshot(); !reflect.DeepEqual(got, []string{"method:0->4"}) {
		t.Errorf("first receiver calls = %v, want one call", got)
	}
	if got := second.snapshot(); !reflect.DeepEqual(got, []string{"method:0->4"}) {
		t.Errorf("second receiver calls = %v, want one call", got)
	}
}

func TestWatchChangesTyped(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive(5, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")
	txreactive.InitializeReactives(host)

	var calls [][2]int
	unwatch := reactive.WatchChanges(host, func(oldValue, newValue int) {
		calls = append(calls, [2]int{oldValue, newValue})
	})
	// init defaults to true and receives the current value twice.
	if !reflect.DeepEqual(calls, [][2]int{{5, 5}}) {
		t.Fatalf("init calls = %v, want [[5 5]]", calls)
	}
	if err := reactive.Set(7); err != nil {
		t.Fatal(err)
	}
	if err := reactive.Set(7); err != nil { // unchanged: no watcher call
		t.Fatal(err)
	}
	if err := reactive.SetAlways(7); err != nil {
		t.Fatal(err)
	}
	want := [][2]int{{5, 5}, {5, 7}, {7, 7}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	unwatch()
	unwatch() // idempotent
	if err := reactive.Set(9); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls after unwatch = %v, want %v", calls, want)
	}
	if got := host.state.WatcherCount("count"); got != 0 {
		t.Fatalf("watcher count after unwatch = %d, want 0", got)
	}
}

func TestWatchChangesOptionsAndOrdering(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")
	txreactive.InitializeReactives(host)

	var order []string
	first := reactive.WatchChanges(host, func(oldValue, newValue int) {
		order = append(order, "first")
	}, txreactive.WithWatchInit(false), txreactive.WithWatchInit(false))
	reactive.WatchChanges(host, func(oldValue, newValue int) {
		order = append(order, "second:"+itoa(oldValue)+"->"+itoa(newValue))
	})
	if len(order) != 1 || order[0] != "second:0->0" {
		t.Fatalf("init order = %v, want only second with init callback", order)
	}
	order = nil
	if err := reactive.Set(1); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"first", "second:0->1"}) {
		t.Fatalf("watcher order = %v, want registration order", order)
	}
	first()
	order = nil
	if err := reactive.Set(2); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"second:1->2"}) {
		t.Fatalf("order after unwatch = %v", order)
	}
}

func TestWatchChangesClosingOwnerAndNilHost(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")
	txreactive.InitializeReactives(host)

	calls := 0
	reactive.WatchChanges(host, func(oldValue, newValue int) { calls++ }, txreactive.WithWatchInit(false))
	host.closed.Store(true)
	if err := reactive.Set(1); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("closing owner watcher called %d times", calls)
	}
	if got := host.state.WatcherCount("count"); got != 0 {
		t.Fatalf("closing owner watcher not pruned: count=%d", got)
	}

	// A nil owner falls back to the reactive's host.
	host2 := newTypedWatchOwner()
	reactive2 := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host2, reactive2, "count")
	txreactive.InitializeReactives(host2)
	seen := 0
	reactive2.WatchChanges(nil, func(oldValue, newValue int) { seen++ }, txreactive.WithWatchInit(false))
	host2.closed.Store(true)
	if err := reactive2.Set(3); err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatalf("nil-owner watcher should use host and prune when closing; seen=%d", seen)
	}

	// Unbound and nil reactives return a harmless no-op unsubscribe.
	var nilReactive *txreactive.Reactive[int]
	unsub := nilReactive.WatchChanges(host, func(oldValue, newValue int) { t.Error("nil reactive called") })
	unsub()
	unbound := txreactive.NewReactive(1)
	unsub = unbound.WatchChanges(host, func(oldValue, newValue int) { t.Error("unbound reactive called") })
	unsub()
	nilCallback := reactive.WatchChanges(host, nil)
	nilCallback()
}

func TestWatchChangesSliceValues(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive([]string{"a"}, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "items")
	txreactive.InitializeReactives(host)

	var calls [][2][]string
	reactive.WatchChanges(host, func(oldValue, newValue []string) {
		calls = append(calls, [2][]string{append([]string(nil), oldValue...), append([]string(nil), newValue...)})
	})
	if err := reactive.Set([]string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("slice watcher calls = %v", calls)
	}
	if !reflect.DeepEqual(calls[0][0], []string{"a"}) || !reflect.DeepEqual(calls[0][1], []string{"a"}) {
		t.Errorf("slice init call = %v", calls[0])
	}
	if !reflect.DeepEqual(calls[1][0], []string{"a"}) || !reflect.DeepEqual(calls[1][1], []string{"a", "b"}) {
		t.Errorf("slice change call = %v", calls[1])
	}
}

func TestWatchChangesReentrantRegistration(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")
	txreactive.InitializeReactives(host)

	innerCalls := 0
	outerCalls := 0
	var innerUnwatch func()
	reactive.WatchChanges(host, func(oldValue, newValue int) {
		outerCalls++
		if innerUnwatch == nil {
			// Registering a watcher from inside a callback must not deadlock and
			// must not fire for the change being dispatched.
			innerUnwatch = reactive.WatchChanges(host, func(oldValue, newValue int) {
				innerCalls++
			}, txreactive.WithWatchInit(false))
		}
	}, txreactive.WithWatchInit(false))
	if err := reactive.Set(1); err != nil {
		t.Fatal(err)
	}
	if outerCalls != 1 || innerCalls != 0 {
		t.Fatalf("after first set: outer=%d inner=%d, want 1 and 0", outerCalls, innerCalls)
	}
	if err := reactive.Set(2); err != nil {
		t.Fatal(err)
	}
	if outerCalls != 2 || innerCalls != 1 {
		t.Fatalf("after second set: outer=%d inner=%d, want 2 and 1", outerCalls, innerCalls)
	}
}

func TestWatchReactiveConcurrent(t *testing.T) {
	watched := newReactiveTestHost("Watched")
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, watched, reactive, "count")
	txreactive.InitializeReactives(watched)

	const (
		registrars    = 8
		registrations = 25
	)
	var callbackCount atomic.Int64
	var registrarsDone sync.WaitGroup
	allRegistered := make(chan struct{})
	for worker := 0; worker < registrars; worker++ {
		registrarsDone.Add(1)
		go func(worker int) {
			defer registrarsDone.Done()
			for index := 0; index < registrations; index++ {
				value := worker*1000 + index
				callback := func(oldValue, newValue int) {
					_ = value
					callbackCount.Add(1)
				}
				watcher := newTypedWatchOwner()
				if err := txreactive.WatchReactive(watcher, watched, "count", callback, false); err != nil {
					t.Errorf("WatchReactive: %v", err)
					return
				}
			}
		}(worker)
	}
	go func() {
		registrarsDone.Wait()
		close(allRegistered)
	}()
	// Keep setting values while watchers are being registered, then make one
	// final change after every watcher is in place so callbacks must run.
	for value := 1; ; value++ {
		select {
		case <-allRegistered:
			if err := reactive.Set(value); err != nil {
				t.Errorf("Set: %v", err)
			}
			if callbackCount.Load() == 0 {
				t.Error("expected concurrent watcher callbacks to run")
			}
			return
		default:
			if err := reactive.Set(value); err != nil {
				t.Errorf("Set: %v", err)
				return
			}
		}
	}
}

func TestWatchReactiveConcurrentSetAndWatchChanges(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")
	txreactive.InitializeReactives(host)

	var wg sync.WaitGroup
	var observed atomic.Int64
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := 0; index < 100; index++ {
				unwatch := reactive.WatchChanges(host, func(oldValue, newValue int) {
					observed.Add(1)
				}, txreactive.WithWatchInit(false))
				unwatch()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for value := 1; value <= 100; value++ {
			if err := reactive.Set(value); err != nil {
				t.Errorf("Set: %v", err)
			}
		}
	}()
	wg.Wait()
	if got := host.state.WatcherCount("count"); got != 0 {
		t.Fatalf("watcher count after concurrent unwatch = %d, want 0", got)
	}
}

func TestReactiveStateConcurrentAccess(t *testing.T) {
	host := newTypedWatchOwner()
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")
	txreactive.InitializeReactives(host)

	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := 0; index < 50; index++ {
				_ = host.ReactiveState().HasAttribute("count")
				_ = host.ReactiveState().AttributeNames()
				_ = host.state.WatcherCount("count")
				unwatch := reactive.WatchChanges(host, func(oldValue, newValue int) {}, txreactive.WithWatchInit(false))
				unwatch()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for value := 1; value <= 100; value++ {
			if err := reactive.Set(value); err != nil {
				t.Errorf("Set: %v", err)
				return
			}
		}
	}()
	wg.Wait()
}

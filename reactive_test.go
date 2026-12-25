package textual

import (
	"context"
	"errors"
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"

	txbinding "github.com/chhongzh/go-textualize/binding"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// ---------------------------------------------------------------------------
// Test helpers: reactive host
// ---------------------------------------------------------------------------

type reactiveTestClassCall struct {
	add     bool
	classes []string
}

type reactiveTestRefreshCall struct {
	repaint   bool
	layout    bool
	recompose bool
}

type reactiveTestHost struct {
	txreactive.ReactiveHostBase

	state       txreactive.ReactiveState
	hostName    string
	initialized bool
	closing     bool

	classCalls      []reactiveTestClassCall
	refreshCalls    []reactiveTestRefreshCall
	bindingsRefresh int
	queued          []func()
}

var _ txreactive.ReactiveHost = (*reactiveTestHost)(nil)

func newReactiveTestHost(name string) *reactiveTestHost {
	host := &reactiveTestHost{hostName: name, initialized: true}
	return host
}

func (h *reactiveTestHost) ReactiveNodeName() string { return h.hostName }

func (h *reactiveTestHost) ReactiveInitialized() bool { return h.initialized }

func (h *reactiveTestHost) ReactiveState() *txreactive.ReactiveState { return &h.state }

func (h *reactiveTestHost) ReactiveSetClass(add bool, classNames ...string) {
	h.classCalls = append(h.classCalls, reactiveTestClassCall{
		add:     add,
		classes: append([]string(nil), classNames...),
	})
}

func (h *reactiveTestHost) ReactiveRefresh(repaint, layout, recompose bool) {
	h.refreshCalls = append(h.refreshCalls, reactiveTestRefreshCall{
		repaint:   repaint,
		layout:    layout,
		recompose: recompose,
	})
}

func (h *reactiveTestHost) ReactiveRefreshBindings() { h.bindingsRefresh++ }

func (h *reactiveTestHost) ReactiveCallNext(callback func()) {
	h.queued = append(h.queued, callback)
}

func (h *reactiveTestHost) ReactiveClosing() bool { return h.closing }

func (h *reactiveTestHost) drain() {
	for steps := 0; len(h.queued) > 0 && steps < 10000; steps++ {
		callback := h.queued[0]
		h.queued = h.queued[1:]
		callback()
	}
}

func bindReactive[T any](t *testing.T, host txreactive.ReactiveHost, reactive *txreactive.Reactive[T], name string) {
	t.Helper()
	if err := reactive.Bind(host, name); err != nil {
		t.Fatalf("Bind(%q): %v", name, err)
	}
}

func recoverPanicValue(t *testing.T, fn func()) (recovered any) {
	t.Helper()
	defer func() {
		recovered = recover()
	}()
	fn()
	return nil
}

// ---------------------------------------------------------------------------
// Reactive basics
// ---------------------------------------------------------------------------

func TestReactiveGetSetAndIdentity(t *testing.T) {
	host := newReactiveTestHost("Counter")
	reactive := txreactive.NewReactive(0)

	if reactive.IsBound() || reactive.IsInitialized() {
		t.Fatalf("new reactive should be unbound and uninitialized")
	}
	bindReactive(t, host, reactive, "count")
	if !reactive.IsBound() || reactive.Name() != "count" {
		t.Fatalf("bind did not set name: %q", reactive.Name())
	}
	if reactive.Host() != host {
		t.Fatalf("Host() did not return bound host")
	}
	if reactive.Owner() != reflect.TypeOf(host) {
		t.Fatalf("Owner() = %v, want %v", reactive.Owner(), reflect.TypeOf(host))
	}
	if !host.state.HasAttribute("count") || !reflect.DeepEqual(host.state.AttributeNames(), []string{"count"}) {
		t.Fatalf("reactive not registered in state: %v", host.state.AttributeNames())
	}
	if reactive.IsInitialized() {
		t.Fatalf("reactive should be lazy before Get")
	}

	if got := reactive.Get(); got != 0 {
		t.Fatalf("Get() = %d, want 0", got)
	}
	if !reactive.IsInitialized() {
		t.Fatalf("Get should initialize the value")
	}
	if err := reactive.Set(41); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got := reactive.Get(); got != 41 {
		t.Fatalf("Get() = %d, want 41", got)
	}
	value, ok := host.state.GetAttribute("count")
	if !ok || value != 41 {
		t.Fatalf("GetAttribute = (%v, %v), want (41, true)", value, ok)
	}
	if _, ok := host.state.GetAttribute("missing"); ok {
		t.Fatalf("GetAttribute on missing attribute should report false")
	}
}

func TestReactiveInitFlagAndWatchers(t *testing.T) {
	type record struct {
		old, new int
	}

	t.Run("reactive defaults init true", func(t *testing.T) {
		host := newReactiveTestHost("App")
		reactive := txreactive.NewReactive(5)
		var calls []record
		if err := reactive.Watch(func(old, next int) { calls = append(calls, record{old, next}) }); err != nil {
			t.Fatal(err)
		}
		another := txreactive.NewReactive(7)
		var oneArg []int
		if err := another.Watch(func(value int) { oneArg = append(oneArg, value) }); err != nil {
			t.Fatal(err)
		}
		noArgs := 0
		third := txreactive.NewReactive(9)
		if err := third.PrivateWatch(func() { noArgs++ }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, reactive, "first")
		bindReactive(t, host, another, "second")
		bindReactive(t, host, third, "third")

		txreactive.InitializeReactives(host)
		if !reflect.DeepEqual(calls, []record{{5, 5}}) {
			t.Fatalf("init watcher calls = %+v, want one (5,5)", calls)
		}
		if !reflect.DeepEqual(oneArg, []int{7}) {
			t.Fatalf("one-arg watcher calls = %v", oneArg)
		}
		if noArgs != 1 {
			t.Fatalf("no-arg watcher calls = %d, want 1", noArgs)
		}
		// Reading after initialization does not re-run watchers for plain
		// reactives.
		_ = reactive.Get()
		if len(calls) != 1 {
			t.Fatalf("Get re-ran watcher unexpectedly: %+v", calls)
		}
	})

	t.Run("descriptor defaults init false", func(t *testing.T) {
		host := newReactiveTestHost("App")
		reactive := txreactive.NewReactiveDescriptor(5)
		var calls []record
		if err := reactive.Watch(func(old, next int) { calls = append(calls, record{old, next}) }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, reactive, "count")
		txreactive.InitializeReactives(host)
		if len(calls) != 0 {
			t.Fatalf("init=false watcher should not run on initialize: %+v", calls)
		}
		if got := reactive.Get(); got != 5 {
			t.Fatalf("Get() = %d, want 5", got)
		}
		if err := reactive.Set(6); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(calls, []record{{5, 6}}) {
			t.Fatalf("watch calls = %+v", calls)
		}
		// Same value: no watcher and no refresh.
		host.refreshCalls = nil
		if err := reactive.Set(6); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 || len(host.refreshCalls) != 0 {
			t.Fatalf("equal set should not watch/refresh: calls=%+v refresh=%+v", calls, host.refreshCalls)
		}
	})

	t.Run("var defaults", func(t *testing.T) {
		host := newReactiveTestHost("App")
		reactive := txreactive.NewVar(5)
		calls := 0
		if err := reactive.Watch(func(value int) { calls++ }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, reactive, "count")
		txreactive.InitializeReactives(host)
		if calls != 1 {
			t.Fatalf("var watcher init calls = %d, want 1", calls)
		}
		if err := reactive.Set(10); err != nil {
			t.Fatal(err)
		}
		if calls != 2 {
			t.Fatalf("var watcher calls = %d, want 2", calls)
		}
		if len(host.refreshCalls) != 0 {
			t.Fatalf("var should not refresh: %+v", host.refreshCalls)
		}
	})
}

func TestReactivePrivateAndPublicHooksOrder(t *testing.T) {
	host := newReactiveTestHost("Order")
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	var events []string
	if err := reactive.PrivateWatch(func(value int) { events = append(events, "private-watch") }); err != nil {
		t.Fatal(err)
	}
	if err := reactive.Watch(func(value int) { events = append(events, "public-watch") }); err != nil {
		t.Fatal(err)
	}
	reactive.PrivateValidate(func(value int) int {
		events = append(events, "private-validate")
		if value < 0 {
			return 73
		}
		return value
	})
	reactive.Validate(func(value int) int {
		events = append(events, "public-validate")
		if value < 0 {
			return 42
		}
		return value
	})
	bindReactive(t, host, reactive, "value")

	if err := reactive.Set(-10); err != nil {
		t.Fatal(err)
	}
	want := []string{"private-validate", "public-validate", "private-watch", "public-watch"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("hook order = %v, want %v", events, want)
	}
	if got := reactive.Get(); got != 73 {
		t.Fatalf("validated value = %d, want 73 (private validator first)", got)
	}
}

func TestReactiveAlwaysUpdate(t *testing.T) {
	host := newReactiveTestHost("Always")
	first := txreactive.NewReactive("Darren", txreactive.WithReactiveInit(false), txreactive.WithReactiveAlwaysUpdate(true))
	last := txreactive.NewReactive("Burns", txreactive.WithReactiveInit(false))
	var calls []string
	if err := first.Watch(func(value string) { calls = append(calls, "first "+value) }); err != nil {
		t.Fatal(err)
	}
	if err := last.Watch(func(value string) { calls = append(calls, "last "+value) }); err != nil {
		t.Fatal(err)
	}
	bindReactive(t, host, first, "first")
	bindReactive(t, host, last, "last")

	if err := first.Set("Darren"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"first Darren"}) {
		t.Fatalf("calls = %v", calls)
	}
	if err := last.Set("Burns"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"first Darren"}) {
		t.Fatalf("always_update=false should not call watcher: %v", calls)
	}
	if err := first.Set("abc"); err != nil {
		t.Fatal(err)
	}
	if err := last.Set("def"); err != nil {
		t.Fatal(err)
	}
	want := []string{"first Darren", "first abc", "last def"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestReactiveSliceEqualityAndMutate(t *testing.T) {
	host := newReactiveTestHost("Lists")
	names := txreactive.NewReactive([]string{}, txreactive.WithReactiveInit(false))
	var watched [][]string
	if err := names.Watch(func(old, next []string) {
		watched = append(watched, append([]string(nil), next...))
	}); err != nil {
		t.Fatal(err)
	}
	bindReactive(t, host, names, "names")

	value := names.Get()
	if err := names.Set(value); err != nil {
		t.Fatal(err)
	}
	if len(watched) != 0 {
		t.Fatalf("empty equal value should not call watcher: %v", watched)
	}
	value = append(value, "Paul")
	if err := names.Set(value); err != nil {
		t.Fatal(err)
	}
	if len(watched) != 1 || !reflect.DeepEqual(watched[0], []string{"Paul"}) {
		t.Fatalf("watched = %v", watched)
	}
	// Mutating the slice in place and setting the same slice is equal.
	if err := names.Set(value); err != nil {
		t.Fatal(err)
	}
	if len(watched) != 1 {
		t.Fatalf("equal slice set should not call watcher")
	}
	// mutate_reactive forces watchers.
	if err := names.Mutate(); err != nil {
		t.Fatal(err)
	}
	if len(watched) != 2 {
		t.Fatalf("Mutate should force watcher, watched=%v", watched)
	}
	// SetAlways also forces watchers.
	if err := names.SetAlways(value); err != nil {
		t.Fatal(err)
	}
	if len(watched) != 3 {
		t.Fatalf("SetAlways should force watcher, watched=%v", watched)
	}
}

func TestReactiveMutateUninitialized(t *testing.T) {
	host := newReactiveTestHost("Lists")
	names := txreactive.NewReactive([]string{}, txreactive.WithReactiveInit(false))
	bindReactive(t, host, names, "names")
	if err := names.Mutate(); err == nil {
		t.Fatalf("Mutate before initialization should error")
	}
}

func TestReactiveComputeBehavior(t *testing.T) {
	t.Run("compute and read-only", func(t *testing.T) {
		host := newReactiveTestHost("Compute")
		start := 0
		count := txreactive.NewVar(0)
		double := txreactive.NewVar(0)
		if err := double.Compute(func() int { return start + count.Get()*2 }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, count, "count")
		bindReactive(t, host, double, "count_double")
		txreactive.InitializeReactives(host)

		if got := double.Get(); got != 0 {
			t.Fatalf("count_double = %d, want 0", got)
		}
		if err := count.Set(1); err != nil {
			t.Fatal(err)
		}
		if got := double.Get(); got != 2 {
			t.Fatalf("count_double = %d, want 2", got)
		}
		if got := double.Get(); got != 2 {
			t.Fatalf("count_double = %d, want 2", got)
		}
		if err := count.Set(2); err != nil {
			t.Fatal(err)
		}
		if got := double.Get(); got != 4 {
			t.Fatalf("count_double = %d, want 4", got)
		}
		start = 10
		if got := double.Get(); got != 14 {
			t.Fatalf("count_double = %d, want 14", got)
		}
		err := double.Set(100)
		if err == nil {
			t.Fatalf("setting a computed reactive should fail")
		}
		var readOnly *txreactive.ReactiveReadOnlyError
		if !errors.As(err, &readOnly) {
			t.Fatalf("error = %T %v, want *ReactiveReadOnlyError", err, err)
		}
		if !strings.Contains(err.Error(), "reactive attributes with a compute method are read-only") {
			t.Fatalf("unexpected message: %q", err.Error())
		}
	})

	t.Run("first time set computes", func(t *testing.T) {
		host := newReactiveTestHost("FirstTime")
		number := txreactive.NewReactive(1)
		double := txreactive.NewReactive(0)
		if err := double.Compute(func() int { return number.Get() * 2 }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, number, "number")
		bindReactive(t, host, double, "double_number")
		txreactive.InitializeReactives(host)
		if got := double.Get(); got != 2 {
			t.Fatalf("double_number = %d, want 2", got)
		}
	})

	t.Run("hook call order", func(t *testing.T) {
		const oldValue = 5000
		const newValue = 1000000
		host := newReactiveTestHost("Order")
		count := txreactive.NewReactive(oldValue, txreactive.WithReactiveInit(false))
		countTimesTen := txreactive.NewReactive(oldValue*10, txreactive.WithReactiveInit(false))
		var calls []string
		count.Validate(func(value int) int {
			calls = append(calls, "validate "+itoa(value))
			return value + 1
		})
		if err := count.Watch(func(value int) {
			calls = append(calls, "watch "+itoa(value))
		}); err != nil {
			t.Fatal(err)
		}
		if err := countTimesTen.Compute(func() int {
			value := count.Get()
			calls = append(calls, "compute "+itoa(value))
			return value * 10
		}); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, count, "count")
		bindReactive(t, host, countTimesTen, "count_times_ten")
		txreactive.InitializeReactives(host)
		calls = nil

		if err := count.Set(newValue); err != nil {
			t.Fatal(err)
		}
		want := []string{
			"validate " + itoa(newValue),
			"watch " + itoa(newValue+1),
			"compute " + itoa(newValue+1),
		}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("calls = %v, want %v", calls, want)
		}
		if got := count.Get(); got != newValue+1 {
			t.Fatalf("count = %d, want %d", got, newValue+1)
		}
		if got := countTimesTen.Get(); got != (newValue+1)*10 {
			t.Fatalf("count_times_ten = %d", got)
		}
	})

	t.Run("watch computed attribute", func(t *testing.T) {
		host := newReactiveTestHost("Calculator")
		numbers := txreactive.NewVar("0")
		showAC := txreactive.NewVar(true)
		value := txreactive.NewVar("")
		if err := showAC.Compute(func() bool {
			current := value.Get()
			return (current == "" || current == "0") && numbers.Get() == "0"
		}); err != nil {
			t.Fatal(err)
		}
		var watchCalled []bool
		if err := showAC.Watch(func(show bool) { watchCalled = append(watchCalled, show) }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, numbers, "numbers")
		bindReactive(t, host, showAC, "show_ac")
		bindReactive(t, host, value, "value")
		txreactive.InitializeReactives(host)

		if got := showAC.Get(); !got {
			t.Fatalf("show_ac should start true")
		}
		if err := value.Set("1"); err != nil {
			t.Fatal(err)
		}
		if got := showAC.Get(); got {
			t.Fatalf("show_ac should be false")
		}
		if err := value.Set("0"); err != nil {
			t.Fatal(err)
		}
		if got := showAC.Get(); !got {
			t.Fatalf("show_ac should be true again")
		}
		if err := numbers.Set("123"); err != nil {
			t.Fatal(err)
		}
		if got := showAC.Get(); got {
			t.Fatalf("show_ac should be false after numbers change")
		}
		want := []bool{true, true, false, false, true, true, false, false}
		if !reflect.DeepEqual(watchCalled, want) {
			t.Fatalf("watch calls = %v, want %v", watchCalled, want)
		}
	})

	t.Run("private compute and too many computes", func(t *testing.T) {
		host := newReactiveTestHost("PrivateCompute")
		base := txreactive.NewVar(0, txreactive.WithReactiveInit(false))
		double := txreactive.NewVar(0, txreactive.WithReactiveInit(false))
		if err := double.PrivateCompute(func() int { return 2 * base.Get() }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, base, "base")
		bindReactive(t, host, double, "double")
		txreactive.InitializeReactives(host)
		if err := base.Set(5); err != nil {
			t.Fatal(err)
		}
		if got := double.Get(); got != 10 {
			t.Fatalf("double = %d, want 10", got)
		}

		// Both public and private computes are rejected.
		conflict := txreactive.NewVar(0, txreactive.WithReactiveInit(false))
		bindReactive(t, host, conflict, "counter")
		if err := conflict.Compute(func() int { return 0 }); err != nil {
			t.Fatal(err)
		}
		err := conflict.PrivateCompute(func() int { return 0 })
		if err == nil {
			t.Fatalf("expected TooManyComputesError")
		}
		var tooMany *txreactive.TooManyComputesError
		if !errors.As(err, &tooMany) {
			t.Fatalf("error = %T, want *TooManyComputesError", err)
		}
		if err.Error() != "reactive 'counter' can't have two computes." {
			t.Fatalf("message = %q", err.Error())
		}
		var reactiveErr *txreactive.ReactiveError
		if !errors.As(err, &reactiveErr) {
			t.Fatalf("TooManyComputesError should unwrap to ReactiveError")
		}
		if !conflict.HasCompute() {
			t.Fatalf("public compute should still be registered")
		}
	})

	t.Run("compute option false skips global recompute", func(t *testing.T) {
		host := newReactiveTestHost("NoCompute")
		source := txreactive.NewVar(1, txreactive.WithReactiveCompute(false))
		double := txreactive.NewVar(0)
		if err := double.Compute(func() int { return source.Get() * 2 }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, source, "source")
		bindReactive(t, host, double, "double")
		txreactive.InitializeReactives(host)
		if err := source.Set(5); err != nil {
			t.Fatal(err)
		}
		if double.Value != 2 {
			t.Fatalf("compute option false should skip ComputeReactives, stored value = %d", double.Value)
		}
		if got := double.Get(); got != 10 {
			t.Fatalf("Get should still compute: %d", got)
		}
	})

	t.Run("too many computes public then private before bind", func(t *testing.T) {
		reactive := txreactive.NewVar(0, txreactive.WithReactiveInit(false))
		if err := reactive.PrivateCompute(func() int { return 1 }); err != nil {
			t.Fatal(err)
		}
		if err := reactive.Compute(func() int { return 2 }); err == nil {
			t.Fatalf("expected TooManyComputesError before bind")
		}
	})
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

func TestReactiveDefaultProviders(t *testing.T) {
	t.Run("callable default is lazy and called once", func(t *testing.T) {
		host := newReactiveTestHost("Callable")
		calls := 0
		reactive := txreactive.NewReactiveFunc(func() int {
			calls++
			return 123
		})
		if calls != 0 {
			t.Fatalf("default function called at construction")
		}
		bindReactive(t, host, reactive, "value")
		value := 0
		if err := reactive.Watch(func(newValue int) { value = newValue }); err != nil {
			t.Fatal(err)
		}
		if calls != 0 {
			t.Fatalf("default function called at bind")
		}
		if got := reactive.Get(); got != 123 {
			t.Fatalf("Get() = %d, want 123", got)
		}
		_ = reactive.Get()
		if calls != 1 {
			t.Fatalf("default function called %d times, want 1", calls)
		}
		if value != 123 {
			t.Fatalf("watcher called with %d, want 123", value)
		}
	})

	t.Run("initialize receives host", func(t *testing.T) {
		host := newReactiveTestHost("InitializeHost")
		var received txreactive.ReactiveHost
		reactive := txreactive.NewReactiveInitialize(txreactive.NewInitialize(func(h txreactive.ReactiveHost) []string {
			received = h
			return []string{"foo", "bar", "baz", h.ReactiveNodeName()}
		}))
		bindReactive(t, host, reactive, "names")
		txreactive.InitializeReactives(host)
		if received != host {
			t.Fatalf("Initialize callback received %v, want host", received)
		}
		want := []string{"foo", "bar", "baz", "InitializeHost"}
		if got := reactive.Get(); !reflect.DeepEqual(got, want) {
			t.Fatalf("names = %v, want %v", got, want)
		}
	})

	t.Run("initialize called lazily on get", func(t *testing.T) {
		host := newReactiveTestHost("Lazy")
		calls := 0
		reactive := txreactive.NewReactiveInitialize(txreactive.NewInitialize(func(h txreactive.ReactiveHost) int {
			calls++
			return 5
		}))
		bindReactive(t, host, reactive, "number")
		if calls != 0 {
			t.Fatalf("callback called before initialize")
		}
		if got := reactive.Get(); got != 5 {
			t.Fatalf("Get = %d, want 5", got)
		}
		_ = reactive.Get()
		if calls != 1 {
			t.Fatalf("callback called %d times", calls)
		}
	})

	t.Run("nil initialize callback returns zero", func(t *testing.T) {
		host := newReactiveTestHost("Nil")
		reactive := txreactive.NewReactiveInitialize(txreactive.Initialize[int]{})
		bindReactive(t, host, reactive, "number")
		if got := reactive.Get(); got != 0 {
			t.Fatalf("Get = %d, want 0", got)
		}
		if got := (txreactive.Initialize[string]{}).Resolve(host); got != "" {
			t.Fatalf("Resolve zero = %q", got)
		}
	})

	t.Run("descriptor and var provider variants", func(t *testing.T) {
		host := newReactiveTestHost("Variants")
		descriptor := txreactive.NewReactiveDescriptorFunc(func() int { return 2 }, txreactive.WithReactiveInit(false))
		descriptorInit := txreactive.NewReactiveDescriptorInitialize(txreactive.NewInitialize(func(h txreactive.ReactiveHost) string { return "desc" }), txreactive.WithReactiveInit(false))
		varFunc := txreactive.NewVarFunc(func() int { return 3 })
		varInit := txreactive.NewVarInitialize(txreactive.NewInitialize(func(h txreactive.ReactiveHost) int { return 4 }))
		bindReactive(t, host, descriptor, "descriptor")
		bindReactive(t, host, descriptorInit, "descriptor_init")
		bindReactive(t, host, varFunc, "var_func")
		bindReactive(t, host, varInit, "var_init")
		if got := descriptor.Get(); got != 2 {
			t.Fatalf("descriptor = %d", got)
		}
		if got := descriptorInit.Get(); got != "desc" {
			t.Fatalf("descriptorInit = %q", got)
		}
		if got := varFunc.Get(); got != 3 {
			t.Fatalf("varFunc = %d", got)
		}
		if got := varInit.Get(); got != 4 {
			t.Fatalf("varInit = %d", got)
		}
	})
}

func TestReactiveToggleClass(t *testing.T) {
	host := newReactiveTestHost("Toggle")
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveToggleClass("active -on"), txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "count")

	if err := reactive.Set(1); err != nil {
		t.Fatal(err)
	}
	if err := reactive.Set(2); err != nil {
		t.Fatal(err)
	}
	if err := reactive.Set(0); err != nil {
		t.Fatal(err)
	}
	if err := reactive.Set(0); err != nil {
		t.Fatal(err)
	}
	wantCalls := []reactiveTestClassCall{
		{add: false, classes: []string{"active", "-on"}},
		{add: true, classes: []string{"active", "-on"}},
		{add: true, classes: []string{"active", "-on"}},
		{add: false, classes: []string{"active", "-on"}},
		{add: false, classes: []string{"active", "-on"}},
	}
	if !reflect.DeepEqual(host.classCalls, wantCalls) {
		t.Fatalf("class calls = %+v, want %+v", host.classCalls, wantCalls)
	}

	// Toggle class is applied on initialization too.
	initHost := newReactiveTestHost("ToggleInit")
	flag := txreactive.NewReactive(false, txreactive.WithReactiveToggleClass("on"))
	second := txreactive.NewReactive("yes", txreactive.WithReactiveToggleClass("present"))
	bindReactive(t, initHost, flag, "flag")
	bindReactive(t, initHost, second, "second")
	txreactive.InitializeReactives(initHost)
	wantInitCalls := []reactiveTestClassCall{
		{add: false, classes: []string{"on"}},
		{add: true, classes: []string{"present"}},
	}
	if !reflect.DeepEqual(initHost.classCalls, wantInitCalls) {
		t.Fatalf("init class calls = %+v, want %+v", initHost.classCalls, wantInitCalls)
	}
}

func TestReactiveTruthiness(t *testing.T) {
	number := 5
	tests := []struct {
		value any
		want  bool
	}{
		{nil, false},
		{false, false},
		{true, true},
		{"", false},
		{"x", true},
		{0, false},
		{1, true},
		{int64(0), false},
		{int64(-1), true},
		{uint(0), false},
		{uint(2), true},
		{0.0, false},
		{0.5, true},
		{complex(0, 0), false},
		{complex(0, 1), true},
		{[]int{}, false},
		{[]int{1}, true},
		{[]string(nil), false},
		{map[string]int{}, false},
		{map[string]int{"a": 1}, true},
		{(*int)(nil), false},
		{&number, true},
		{struct{}{}, true},
	}
	for index, test := range tests {
		if got := txreactive.ReactiveTruthy(test.value); got != test.want {
			t.Errorf("case %d: reactiveTruthy(%#v) = %v, want %v", index, test.value, got, test.want)
		}
	}
}

func TestReactiveRefreshFlags(t *testing.T) {
	t.Run("default reactive refreshes repaint", func(t *testing.T) {
		host := newReactiveTestHost("Refresh")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		want := []reactiveTestRefreshCall{{repaint: true}}
		if !reflect.DeepEqual(host.refreshCalls, want) {
			t.Fatalf("refresh calls = %+v, want %+v", host.refreshCalls, want)
		}
	})

	t.Run("layout and repaint flags", func(t *testing.T) {
		host := newReactiveTestHost("Refresh")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveLayout(true))
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		want := []reactiveTestRefreshCall{{repaint: true, layout: true}}
		if !reflect.DeepEqual(host.refreshCalls, want) {
			t.Fatalf("refresh calls = %+v", host.refreshCalls)
		}
	})

	t.Run("recompose flag", func(t *testing.T) {
		host := newReactiveTestHost("Refresh")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveRecompose(true), txreactive.WithReactiveRepaint(false))
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		want := []reactiveTestRefreshCall{{recompose: true}}
		if !reflect.DeepEqual(host.refreshCalls, want) {
			t.Fatalf("refresh calls = %+v", host.refreshCalls)
		}
	})

	t.Run("no flags means no refresh", func(t *testing.T) {
		host := newReactiveTestHost("Refresh")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveRepaint(false))
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		if len(host.refreshCalls) != 0 {
			t.Fatalf("unexpected refresh: %+v", host.refreshCalls)
		}
	})

	t.Run("bindings refresh", func(t *testing.T) {
		host := newReactiveTestHost("Refresh")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveBindings(true), txreactive.WithReactiveRepaint(false))
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		if host.bindingsRefresh != 1 {
			t.Fatalf("bindings refresh = %d, want 1", host.bindingsRefresh)
		}
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		if host.bindingsRefresh != 1 {
			t.Fatalf("bindings refresh on equal value = %d, want 1", host.bindingsRefresh)
		}
	})

	t.Run("var with bindings refreshes bindings only", func(t *testing.T) {
		host := newReactiveTestHost("Refresh")
		reactive := txreactive.NewVar(0, txreactive.WithReactiveInit(false), txreactive.WithReactiveBindings(true))
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		if len(host.refreshCalls) != 0 || host.bindingsRefresh != 1 {
			t.Fatalf("unexpected refresh behaviour: refresh=%+v bindings=%d", host.refreshCalls, host.bindingsRefresh)
		}
	})
}

func TestReactiveSetRaw(t *testing.T) {
	host := newReactiveTestHost("Raw")
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	calls := 0
	if err := reactive.Watch(func(int) { calls++ }); err != nil {
		t.Fatal(err)
	}
	bindReactive(t, host, reactive, "value")
	if err := reactive.SetRaw(99); err != nil {
		t.Fatal(err)
	}
	if got := reactive.Get(); got != 99 {
		t.Fatalf("Get after SetRaw = %d, want 99", got)
	}
	if calls != 0 || len(host.refreshCalls) != 0 {
		t.Fatalf("SetRaw should not watch/refresh: calls=%d refresh=%+v", calls, host.refreshCalls)
	}
	unbound := txreactive.NewReactive(0)
	if err := unbound.SetRaw(1); err == nil {
		t.Fatalf("SetRaw on unbound reactive should error")
	}
}

func TestReactiveErrors(t *testing.T) {
	t.Run("get on uninitialized host panics", func(t *testing.T) {
		host := newReactiveTestHost("Broken")
		host.initialized = false
		reactive := txreactive.NewReactive(1)
		bindReactive(t, host, reactive, "foo")
		recovered := recoverPanicValue(t, func() { _ = reactive.Get() })
		reactiveErr, ok := recovered.(*txreactive.ReactiveError)
		if !ok {
			t.Fatalf("recovered %T (%v), want *ReactiveError", recovered, recovered)
		}
		want := "Node is missing data; Check you are calling super().__init__(...) in the Broken() constructor, before getting reactives."
		if reactiveErr.Error() != want {
			t.Fatalf("message = %q, want %q", reactiveErr.Error(), want)
		}
	})

	t.Run("set on uninitialized host errors", func(t *testing.T) {
		host := newReactiveTestHost("Broken")
		host.initialized = false
		reactive := txreactive.NewReactive(1)
		bindReactive(t, host, reactive, "foo")
		err := reactive.Set(2)
		if err == nil {
			t.Fatalf("expected error")
		}
		var reactiveErr *txreactive.ReactiveError
		if !errors.As(err, &reactiveErr) {
			t.Fatalf("error = %T, want *ReactiveError", err)
		}
		want := "Node is missing data; Check you are calling super().__init__(...) in the Broken() constructor, before setting reactives."
		if err.Error() != want {
			t.Fatalf("message = %q, want %q", err.Error(), want)
		}
	})

	t.Run("get unbound panics", func(t *testing.T) {
		reactive := txreactive.NewReactive(1)
		recovered := recoverPanicValue(t, func() { _ = reactive.Get() })
		if _, ok := recovered.(*txreactive.ReactiveError); !ok {
			t.Fatalf("recovered %T, want *ReactiveError", recovered)
		}
	})

	t.Run("bind validation", func(t *testing.T) {
		host := newReactiveTestHost("Host")
		other := newReactiveTestHost("Other")
		reactive := txreactive.NewReactive(0)
		if err := reactive.Bind(nil, "x"); err == nil {
			t.Fatalf("bind to nil host should error")
		}
		if err := reactive.Bind(host, ""); err == nil {
			t.Fatalf("bind empty name should error")
		}
		if err := reactive.Bind(host, "x"); err != nil {
			t.Fatalf("bind: %v", err)
		}
		if err := reactive.Bind(other, "y"); err == nil {
			t.Fatalf("rebind should error")
		}
		duplicate := txreactive.NewReactive(0)
		if err := duplicate.Bind(host, "x"); err == nil {
			t.Fatalf("duplicate attribute name should error")
		}
	})

	t.Run("initialize unbound errors", func(t *testing.T) {
		reactive := txreactive.NewReactive(0)
		if err := reactive.Initialize(); err == nil {
			t.Fatalf("Initialize unbound should error")
		}
	})

	t.Run("nil reactive bind and mutate errors", func(t *testing.T) {
		var reactive *txreactive.Reactive[int]
		host := newReactiveTestHost("Host")
		if err := reactive.Bind(host, "x"); err == nil {
			t.Fatalf("nil Bind should error")
		}
		if err := reactive.Mutate(); err == nil {
			t.Fatalf("nil Mutate should error")
		}
		if err := reactive.SetRaw(1); err == nil {
			t.Fatalf("nil SetRaw should error")
		}
	})
}

func TestReactiveExternalWatchers(t *testing.T) {
	t.Run("init and change callbacks", func(t *testing.T) {
		watched := newReactiveTestHost("Watched")
		watcher := newReactiveTestHost("Watcher")
		reactive := txreactive.NewReactive(5, txreactive.WithReactiveInit(false))
		bindReactive(t, watched, reactive, "count")
		txreactive.InitializeReactives(watched)

		var twoArg []string
		if err := txreactive.WatchReactive(watcher, watched, "count", func(old, next int) {
			twoArg = append(twoArg, itoa(old)+"->"+itoa(next))
		}); err != nil {
			t.Fatal(err)
		}
		// init defaults to true and uses current value for old and new.
		if !reflect.DeepEqual(twoArg, []string{"5->5"}) {
			t.Fatalf("init callback = %v", twoArg)
		}
		if err := reactive.Set(7); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(twoArg, []string{"5->5", "5->7"}) {
			t.Fatalf("watch callbacks = %v", twoArg)
		}
	})

	t.Run("init false and callback shapes", func(t *testing.T) {
		watched := newReactiveTestHost("Watched")
		watcher := newReactiveTestHost("Watcher")
		reactive := txreactive.NewReactive(1, txreactive.WithReactiveInit(false))
		bindReactive(t, watched, reactive, "count")

		var oneArg []int
		var noArgs []string
		var anyArg []any
		if err := txreactive.WatchReactive(watcher, watched, "count", func(value int) { oneArg = append(oneArg, value) }, false); err != nil {
			t.Fatal(err)
		}
		if err := txreactive.WatchReactive(watcher, watched, "count", func() { noArgs = append(noArgs, "called") }, false); err != nil {
			t.Fatal(err)
		}
		if err := txreactive.WatchReactive(watcher, watched, "count", func(old, next any) {
			anyArg = append(anyArg, []any{old, next})
		}, false); err != nil {
			t.Fatal(err)
		}
		if len(oneArg) != 0 || len(noArgs) != 0 || len(anyArg) != 0 {
			t.Fatalf("init=false should not call watchers")
		}
		txreactive.InitializeReactives(watched)
		if err := reactive.Set(2); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(oneArg, []int{2}) {
			t.Fatalf("one arg watcher = %v", oneArg)
		}
		if len(noArgs) != 1 {
			t.Fatalf("no arg watcher = %v", noArgs)
		}
		if len(anyArg) != 1 || !reflect.DeepEqual(anyArg[0], []any{1, 2}) {
			t.Fatalf("any arg watcher = %v", anyArg)
		}
	})

	t.Run("duplicate watcher skipped", func(t *testing.T) {
		watched := newReactiveTestHost("Watched")
		watcher := newReactiveTestHost("Watcher")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		bindReactive(t, watched, reactive, "attr")
		txreactive.InitializeReactives(watched)

		counter := 0
		callback := func() { counter++ }
		if err := txreactive.WatchReactive(watcher, watched, "attr", callback); err != nil {
			t.Fatal(err)
		}
		if err := txreactive.WatchReactive(watcher, watched, "attr", callback); err != nil {
			t.Fatal(err)
		}
		if counter != 1 {
			t.Fatalf("callback init count = %d, want 1", counter)
		}
		if err := reactive.Set(73); err != nil {
			t.Fatal(err)
		}
		if counter != 2 {
			t.Fatalf("callback count after set = %d, want 2", counter)
		}
	})

	t.Run("closing watcher node is pruned", func(t *testing.T) {
		watched := newReactiveTestHost("Watched")
		watcher := newReactiveTestHost("Watcher")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		bindReactive(t, watched, reactive, "attr")
		txreactive.InitializeReactives(watched)

		counter := 0
		if err := txreactive.WatchReactive(watcher, watched, "attr", func() { counter++ }, false); err != nil {
			t.Fatal(err)
		}
		watcher.closing = true
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		if counter != 0 {
			t.Fatalf("closing watcher should not be called")
		}
		if len(watched.state.Watchers["attr"]) != 0 {
			t.Fatalf("closing watcher should be pruned: %+v", watched.state.Watchers["attr"])
		}
		watcher.closing = false
		if err := reactive.Set(2); err != nil {
			t.Fatal(err)
		}
		if counter != 0 {
			t.Fatalf("pruned watcher should not be called again")
		}
	})

	t.Run("unknown attribute and errors", func(t *testing.T) {
		watched := newReactiveTestHost("Watched")
		watcher := newReactiveTestHost("Watcher")
		var received []any
		if err := txreactive.WatchReactive(watcher, watched, "missing", func(value any) {
			received = append(received, value)
		}); err != nil {
			t.Fatal(err)
		}
		if len(received) != 1 || received[0] != nil {
			t.Fatalf("missing attribute init value = %v, want [<nil>]", received)
		}
		if err := txreactive.WatchReactive(nil, nil, "x", func() {}); err == nil {
			t.Fatalf("nil object should error")
		}
		if err := txreactive.WatchReactive(watcher, watched, "x", nil); err == nil {
			t.Fatalf("nil callback should error")
		}
		if err := txreactive.WatchReactive(watcher, watched, "x", 42); err == nil {
			t.Fatalf("non-function callback should error")
		}
	})

	t.Run("clear watchers and reset object", func(t *testing.T) {
		watched := newReactiveTestHost("Watched")
		watcher := newReactiveTestHost("Watcher")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		computed := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		if err := computed.Compute(func() int { return reactive.Get() + 1 }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, watched, reactive, "attr")
		bindReactive(t, watched, computed, "computed")
		txreactive.InitializeReactives(watched)

		counter := 0
		if err := txreactive.WatchReactive(watcher, watched, "attr", func() { counter++ }, false); err != nil {
			t.Fatal(err)
		}
		txreactive.ClearReactiveWatchers(watched)
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
		if counter != 0 {
			t.Fatalf("ClearReactiveWatchers should remove external watcher")
		}
		if computed.Value != 2 {
			t.Fatalf("ClearReactiveWatchers should preserve computes, computed = %d", computed.Value)
		}
		txreactive.ResetReactiveObject(watched)
		if len(watched.state.Computes) != 0 || len(watched.state.Watchers) != 0 {
			t.Fatalf("ResetReactiveObject should clear computes and watchers")
		}
		if err := reactive.Set(2); err != nil {
			t.Fatal(err)
		}
		if computed.Value != 2 {
			t.Fatalf("ResetReactiveObject should stop global computes, computed = %d", computed.Value)
		}
		if got := computed.Get(); got != 3 {
			t.Fatalf("Get should still compute: %d", got)
		}
	})
}

func TestReactiveInvokeWatcher(t *testing.T) {
	host := newReactiveTestHost("Watcher")

	var zeroArgs, oneArg, twoArgs []string
	txreactive.InvokeWatcher(host, func() { zeroArgs = append(zeroArgs, "called") }, 1, 2)
	txreactive.InvokeWatcher(host, func(value int) { oneArg = append(oneArg, itoa(value)) }, 1, 2)
	txreactive.InvokeWatcher(host, func(old, next int) { twoArgs = append(twoArgs, itoa(old)+"->"+itoa(next)) }, 1, 2)
	if !reflect.DeepEqual(zeroArgs, []string{"called"}) || !reflect.DeepEqual(oneArg, []string{"2"}) ||
		!reflect.DeepEqual(twoArgs, []string{"1->2"}) {
		t.Fatalf("InvokeWatcher results: zero=%v one=%v two=%v", zeroArgs, oneArg, twoArgs)
	}

	// Too many parameters: Python would invoke with no arguments and raise.
	recovered := recoverPanicValue(t, func() {
		txreactive.InvokeWatcher(host, func(a, b, c int) {}, 1, 2)
	})
	if recovered == nil {
		t.Fatalf("expected panic for 3-parameter watcher")
	}

	// A returned error behaves like a raised exception.
	sentinel := errors.New("watch failure")
	recovered = recoverPanicValue(t, func() {
		txreactive.InvokeWatcher(host, func(value int) error { return sentinel }, 1, 2)
	})
	if recoveredErr, ok := recovered.(error); !ok || !errors.Is(sentinel, recoveredErr) {
		t.Fatalf("panic = %v, want sentinel error", recovered)
	}

	// Awaitable return is scheduled.
	awaitable := &reactiveTestAwaitable{}
	txreactive.InvokeWatcher(host, func(value int) txreactive.Awaitable { return awaitable }, 1, 2)
	if len(host.queued) != 1 {
		t.Fatalf("awaitable should be scheduled via ReactiveCallNext, queued=%d", len(host.queued))
	}
	if awaitable.ran {
		t.Fatalf("awaitable should not run until queued callback drains")
	}
	host.drain()
	if !awaitable.ran {
		t.Fatalf("awaitable was not awaited")
	}
}

type reactiveTestAwaitable struct {
	ran     bool
	err     error
	onAwait func()
}

func (a *reactiveTestAwaitable) Await() error {
	a.ran = true
	if a.onAwait != nil {
		a.onAwait()
	}
	return a.err
}

func TestReactiveAwaitableWatcherRecomputes(t *testing.T) {
	host := newReactiveTestHost("Async")
	source := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	computed := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	field := 0
	if err := computed.Compute(func() int { return field }); err != nil {
		t.Fatal(err)
	}
	awaitable := &reactiveTestAwaitable{onAwait: func() { field = 10 }}
	if err := source.Watch(func(value int) txreactive.Awaitable { return awaitable }); err != nil {
		t.Fatal(err)
	}
	bindReactive(t, host, source, "source")
	bindReactive(t, host, computed, "computed")
	txreactive.InitializeReactives(host)

	if err := source.Set(1); err != nil {
		t.Fatal(err)
	}
	if len(host.queued) != 1 {
		t.Fatalf("expected one queued await callback, got %d", len(host.queued))
	}
	host.drain()
	if !awaitable.ran {
		t.Fatalf("awaitable did not run")
	}
	if computed.Value != 10 {
		t.Fatalf("computed value after await = %d, want 10", computed.Value)
	}
}

func TestReactiveAwaitWatcherFunction(t *testing.T) {
	host := newReactiveTestHost("Await")
	awaitable := &reactiveTestAwaitable{}
	if err := txreactive.AwaitWatcher(host, awaitable); err != nil {
		t.Fatalf("AwaitWatcher: %v", err)
	}
	if !awaitable.ran {
		t.Fatalf("awaitable did not run")
	}
	if len(host.queued) != 1 {
		t.Fatalf("recompute should be scheduled, queued=%d", len(host.queued))
	}
	host.drain()
	if err := txreactive.AwaitWatcher(host, nil); err != nil {
		t.Fatalf("AwaitWatcher(nil) = %v", err)
	}
	failure := errors.New("await failed")
	if err := txreactive.AwaitWatcher(host, &reactiveTestAwaitable{err: failure}); !errors.Is(err, failure) {
		t.Fatalf("AwaitWatcher error = %v, want %v", err, failure)
	}
	if err := txreactive.AwaitWatcher(nil, awaitable); err != nil {
		t.Fatalf("AwaitWatcher(nil host) = %v", err)
	}
}

type reactiveTestContextHost struct {
	txreactive.ReactiveHostBase
	state txreactive.ReactiveState

	ctx context.Context
}

func (h *reactiveTestContextHost) ReactiveNodeName() string                 { return "ContextHost" }
func (h *reactiveTestContextHost) ReactiveInitialized() bool                { return true }
func (h *reactiveTestContextHost) ReactiveState() *txreactive.ReactiveState { return &h.state }
func (h *reactiveTestContextHost) ReactiveContext() context.Context         { return h.ctx }

func TestReactiveHostBaseAndContextHost(t *testing.T) {
	var base txreactive.ReactiveHostBase
	base.ReactiveSetClass(true, "x")
	base.ReactiveRefresh(true, false, false)
	base.ReactiveRefreshBindings()
	called := false
	base.ReactiveCallNext(func() { called = true })
	if !called {
		t.Fatalf("ReactiveHostBase.ReactiveCallNext should invoke callback")
	}
	if base.ReactiveClosing() {
		t.Fatalf("ReactiveHostBase.ReactiveClosing should be false")
	}

	host := &reactiveTestContextHost{state: *txreactive.NewReactiveState(), ctx: context.Background()}
	var _ txreactive.ReactiveContextHost = host
	reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
	bindReactive(t, host, reactive, "value")
	if err := reactive.Set(1); err != nil {
		t.Fatal(err)
	}
	if got := reactive.Get(); got != 1 {
		t.Fatalf("Get = %d", got)
	}
}

func TestReactiveStateHelpers(t *testing.T) {
	state := txreactive.NewReactiveState()
	if state.HasAttribute("x") || len(state.AttributeNames()) != 0 {
		t.Fatalf("new state should be empty")
	}
	if _, ok := state.GetAttribute("x"); ok {
		t.Fatalf("missing attribute should report false")
	}
	var nilState *txreactive.ReactiveState
	if nilState.HasAttribute("x") || nilState.AttributeNames() != nil {
		t.Fatalf("nil state helpers should be safe")
	}
	if _, ok := nilState.GetAttribute("x"); ok {
		t.Fatalf("nil state GetAttribute should be false")
	}

	host := newReactiveTestHost("State")
	first := txreactive.NewReactive(1)
	second := txreactive.NewReactive(2)
	bindReactive(t, host, first, "first")
	bindReactive(t, host, second, "second")
	if got := host.state.AttributeNames(); !reflect.DeepEqual(got, []string{"first", "second"}) {
		t.Fatalf("AttributeNames = %v", got)
	}
	if !host.state.HasAttribute("first") || host.state.HasAttribute("third") {
		t.Fatalf("HasAttribute mismatch")
	}
}

// ---------------------------------------------------------------------------
// Signal
// ---------------------------------------------------------------------------

type signalTestNode struct {
	name      string
	running   bool
	attached  bool
	pruning   bool
	ancestors []txreactive.SignalNode
	queued    []func()
}

var _ txreactive.SignalNode = (*signalTestNode)(nil)
var _ txreactive.SignalOwner = (*signalTestNode)(nil)

func newSignalTestNode(name string) *signalTestNode {
	return &signalTestNode{name: name, running: true, attached: true}
}

func (n *signalTestNode) String() string { return n.name }

func (n *signalTestNode) SignalIsRunning() bool    { return n.running }
func (n *signalTestNode) SignalIsAttached() bool   { return n.attached }
func (n *signalTestNode) SignalIsPruning() bool    { return n.pruning }
func (n *signalTestNode) SignalCallNext(cb func()) { n.queued = append(n.queued, cb) }

func (n *signalTestNode) SignalAncestorsWithSelf() []txreactive.SignalNode {
	if len(n.ancestors) > 0 {
		return n.ancestors
	}
	return []txreactive.SignalNode{n}
}

func (n *signalTestNode) drain() {
	for steps := 0; len(n.queued) > 0 && steps < 10000; steps++ {
		callback := n.queued[0]
		n.queued = n.queued[1:]
		callback()
	}
}

func TestSignalSubscribePublish(t *testing.T) {
	owner := newSignalTestNode("owner")
	subscriber := newSignalTestNode("subscriber")
	signal := txreactive.NewSignal[string](owner, "coffee ready")
	if signal.Owner() != owner || signal.Name() != "coffee ready" {
		t.Fatalf("Owner/Name mismatch")
	}

	var calls []string
	if err := signal.Subscribe(subscriber, func(data string) { calls = append(calls, data) }); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	signal.Publish("foo")
	if len(calls) != 0 {
		t.Fatalf("non-immediate callback ran synchronously: %v", calls)
	}
	if len(subscriber.queued) != 1 {
		t.Fatalf("callback should be scheduled via SignalCallNext, queued=%d", len(subscriber.queued))
	}
	subscriber.drain()
	if !reflect.DeepEqual(calls, []string{"foo"}) {
		t.Fatalf("calls = %v", calls)
	}
	signal.Publish("bar")
	subscriber.drain()
	if !reflect.DeepEqual(calls, []string{"foo", "bar"}) {
		t.Fatalf("calls = %v", calls)
	}
}

func TestSignalImmediateAndOrdering(t *testing.T) {
	owner := newSignalTestNode("owner")
	first := newSignalTestNode("first")
	second := newSignalTestNode("second")
	signal := txreactive.NewSignal[int](owner, "numbers")

	var calls []string
	if err := signal.Subscribe(first, func(data int) { calls = append(calls, "first-a:"+itoa(data)) }, true); err != nil {
		t.Fatal(err)
	}
	if err := signal.Subscribe(first, func(data int) { calls = append(calls, "first-b:"+itoa(data)) }, true); err != nil {
		t.Fatal(err)
	}
	if err := signal.Subscribe(second, func(data int) { calls = append(calls, "second:"+itoa(data)) }, true); err != nil {
		t.Fatal(err)
	}
	signal.Publish(3)
	want := []string{"first-a:3", "first-b:3", "second:3"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	if len(first.queued) != 0 || len(second.queued) != 0 {
		t.Fatalf("immediate callbacks should not be queued")
	}
}

func TestSignalUnsubscribe(t *testing.T) {
	owner := newSignalTestNode("owner")
	subscriber := newSignalTestNode("subscriber")
	other := newSignalTestNode("other")
	signal := txreactive.NewSignal[int](owner, "numbers")
	calls := 0
	otherCalls := 0
	if err := signal.Subscribe(subscriber, func(data int) { calls++ }, true); err != nil {
		t.Fatal(err)
	}
	if err := signal.Subscribe(other, func(data int) { otherCalls++ }, true); err != nil {
		t.Fatal(err)
	}
	signal.Unsubscribe(subscriber)
	signal.Unsubscribe(subscriber) // idempotent
	signal.Publish(1)
	if calls != 0 || otherCalls != 1 {
		t.Fatalf("after unsubscribe: calls=%d other=%d", calls, otherCalls)
	}
}

func TestSignalSubscribeErrors(t *testing.T) {
	owner := newSignalTestNode("owner")
	signal := txreactive.NewSignal[string](owner, "test")
	idle := newSignalTestNode("idle")
	idle.running = false
	err := signal.Subscribe(idle, func(string) {})
	if err == nil {
		t.Fatalf("expected SignalError")
	}
	var signalErr *txreactive.SignalError
	if !errors.As(err, &signalErr) {
		t.Fatalf("error = %T, want *SignalError", err)
	}
	want := "Node must be running to subscribe to a signal (has idle been mounted)?"
	if err.Error() != want {
		t.Fatalf("message = %q, want %q", err.Error(), want)
	}
	if err := signal.Subscribe(nil, func(string) {}); err == nil {
		t.Fatalf("nil node should error")
	}
	if got := txreactive.NewSignalError("x").Error(); got != "x" {
		t.Fatalf("SignalError = %q", got)
	}
}

func TestSignalPublishGuards(t *testing.T) {
	t.Run("no subscriptions", func(t *testing.T) {
		owner := newSignalTestNode("owner")
		owner.attached = false
		signal := txreactive.NewSignal[int](owner, "empty")
		signal.Publish(1) // should not panic or do anything
	})

	t.Run("owner nil", func(t *testing.T) {
		signal := txreactive.NewSignal[int](nil, "ownerless")
		subscriber := newSignalTestNode("subscriber")
		calls := 0
		if err := signal.Subscribe(subscriber, func(int) { calls++ }, true); err != nil {
			t.Fatal(err)
		}
		signal.Publish(1)
		if calls != 0 {
			t.Fatalf("ownerless signal should not publish")
		}
		if signal.Owner() != nil {
			t.Fatalf("Owner should be nil")
		}
	})

	t.Run("owner not attached or pruning", func(t *testing.T) {
		for _, mutate := range []func(*signalTestNode){
			func(n *signalTestNode) { n.attached = false },
			func(n *signalTestNode) { n.pruning = true },
		} {
			owner := newSignalTestNode("owner")
			mutate(owner)
			signal := txreactive.NewSignal[int](owner, "signal")
			subscriber := newSignalTestNode("subscriber")
			calls := 0
			if err := signal.Subscribe(subscriber, func(int) { calls++ }, true); err != nil {
				t.Fatal(err)
			}
			signal.Publish(1)
			if calls != 0 {
				t.Fatalf("owner guard did not suppress publish")
			}
		}
	})

	t.Run("ancestor not running", func(t *testing.T) {
		owner := newSignalTestNode("owner")
		parent := newSignalTestNode("parent")
		parent.running = false
		owner.ancestors = []txreactive.SignalNode{owner, parent}
		signal := txreactive.NewSignal[int](owner, "signal")
		subscriber := newSignalTestNode("subscriber")
		calls := 0
		if err := signal.Subscribe(subscriber, func(int) { calls++ }, true); err != nil {
			t.Fatal(err)
		}
		signal.Publish(1)
		if calls != 0 {
			t.Fatalf("non-running ancestor should suppress publish")
		}
	})
}

func TestSignalPrunesDeadSubscribers(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*signalTestNode)
	}{
		{"not running", func(n *signalTestNode) { n.running = false }},
		{"not attached", func(n *signalTestNode) { n.attached = false }},
		{"pruning", func(n *signalTestNode) { n.pruning = true }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := newSignalTestNode("owner")
			alive := newSignalTestNode("alive")
			dead := newSignalTestNode("dead")
			signal := txreactive.NewSignal[int](owner, "signal")
			aliveCalls := 0
			deadCalls := 0
			if err := signal.Subscribe(alive, func(int) { aliveCalls++ }, true); err != nil {
				t.Fatal(err)
			}
			if err := signal.Subscribe(dead, func(int) { deadCalls++ }, true); err != nil {
				t.Fatal(err)
			}
			test.mutate(dead)
			signal.Publish(1)
			if aliveCalls != 1 {
				t.Fatalf("alive callback calls = %d, want 1", aliveCalls)
			}
			if deadCalls != 0 {
				t.Fatalf("dead callback should not run")
			}
			if len(signal.Subscriptions) != 1 || signal.Subscriptions[0].Node != txreactive.SignalNode(alive) {
				t.Fatalf("dead subscriber should be pruned: %+v", signal.Subscriptions)
			}
			// Re-enabling does not resurrect the pruned subscription.
			dead.running, dead.attached, dead.pruning = true, true, false
			signal.Publish(2)
			if deadCalls != 0 || aliveCalls != 2 {
				t.Fatalf("after re-enable: dead=%d alive=%d", deadCalls, aliveCalls)
			}
		})
	}
}

func TestSignalCallbackErrors(t *testing.T) {
	owner := newSignalTestNode("owner")
	subscriber := newSignalTestNode("subscriber")
	var handledErrors []error
	signal := txreactive.NewSignal[int](owner, "signal", txreactive.WithSignalErrorHandler(func(node txreactive.SignalNode, err error) {
		handledErrors = append(handledErrors, err)
	}))
	calls := 0
	if err := signal.Subscribe(subscriber, func(int) { panic("boom") }, true); err != nil {
		t.Fatal(err)
	}
	if err := signal.Subscribe(subscriber, func(int) { calls++ }, true); err != nil {
		t.Fatal(err)
	}
	signal.Publish(1)
	if calls != 1 {
		t.Fatalf("callback after panic should still run")
	}
	if len(handledErrors) != 1 || !strings.Contains(handledErrors[0].Error(), "boom") {
		t.Fatalf("handled errors = %v", handledErrors)
	}
	if handledErrors[0] == nil {
		t.Fatalf("expected error")
	}

	// Without a handler panics are swallowed.
	quiet := txreactive.NewSignal[int](owner, "quiet")
	if err := quiet.Subscribe(subscriber, func(int) { panic("ignored") }, true); err != nil {
		t.Fatal(err)
	}
	quiet.Publish(1)
}

func TestSignalNodeBase(t *testing.T) {
	var base txreactive.SignalNodeBase
	if !base.SignalIsRunning() || !base.SignalIsAttached() || base.SignalIsPruning() {
		t.Fatalf("unexpected SignalNodeBase defaults")
	}
	called := false
	base.SignalCallNext(func() { called = true })
	if !called {
		t.Fatalf("SignalNodeBase.SignalCallNext should invoke immediately")
	}
	base.SignalCallNext(nil)
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

func TestActionsParse(t *testing.T) {
	tests := []struct {
		action    string
		namespace string
		name      string
		arguments []any
	}{
		{"spam", "", "spam", []any{}},
		{"hypothetical_action()", "", "hypothetical_action", []any{}},
		{"another_action(1)", "", "another_action", []any{1}},
		{"foo(True, False)", "", "foo", []any{true, false}},
		{"foo.bar.baz(3, 3.15, 'Python')", "foo.bar", "baz", []any{3, 3.15, "Python"}},
		{"m1234.n5678(None, [1, 2])", "m1234", "n5678", []any{nil, []any{1, 2}}},
		{"foo.", "foo", "", []any{}},
		{"foo.()", "foo", "", []any{}},
		{"a.b.c", "a.b", "c", []any{}},
		{".foo", "", "foo", []any{}},
		{"foo(1)x", "", "foo", []any{1}},
		{"foo(1) + 2", "", "foo", []any{1}},
		{"foo (1)", "", "foo (1)", []any{}},
		{" foo", "", " foo", []any{}},
		{"f( 1 , 2 )", "", "f", []any{1, 2}},
		{"f('a\\\nb')", "", "f('a\\\nb')", []any{}},
	}
	for _, test := range tests {
		result, err := txbinding.ParseAction(test.action)
		if err != nil {
			t.Errorf("ParseAction(%q) error: %v", test.action, err)
			continue
		}
		if result.Namespace != test.namespace || result.Name != test.name {
			t.Errorf("ParseAction(%q) = (%q, %q), want (%q, %q)",
				test.action, result.Namespace, result.Name, test.namespace, test.name)
		}
		if !reflect.DeepEqual(result.Arguments, test.arguments) {
			t.Errorf("ParseAction(%q) arguments = %#v, want %#v",
				test.action, result.Arguments, test.arguments)
		}
	}
}

func TestActionsParseNestedTuples(t *testing.T) {
	tests := []struct {
		action string
		want   []any
	}{
		{"f()", []any{}},
		{"f(())", []any{txbinding.ActionTuple{}}},
		{"f((1, 2, 3))", []any{txbinding.ActionTuple{1, 2, 3}}},
		{"f((1, 2, 3), (1, 2, 3))", []any{txbinding.ActionTuple{1, 2, 3}, txbinding.ActionTuple{1, 2, 3}}},
		{"f(((1, 2), (), None), 0)", []any{txbinding.ActionTuple{txbinding.ActionTuple{1, 2}, txbinding.ActionTuple{}, nil}, 0}},
		{"f((((((1))))))", []any{1}},
		{"f(((((((((1, 2)))))))))", []any{txbinding.ActionTuple{1, 2}}},
		{"f((1, 2), (3, 4))", []any{txbinding.ActionTuple{1, 2}, txbinding.ActionTuple{3, 4}}},
		{"f((((((1, 2), (3, 4))))))", []any{txbinding.ActionTuple{txbinding.ActionTuple{1, 2}, txbinding.ActionTuple{3, 4}}}},
		{"f(...)", []any{txbinding.ActionEllipsis}},
	}
	for _, test := range tests {
		result, err := txbinding.ParseAction(test.action)
		if err != nil {
			t.Errorf("ParseAction(%q) error: %v", test.action, err)
			continue
		}
		if !reflect.DeepEqual(result.Arguments, test.want) {
			t.Errorf("ParseAction(%q) = %#v, want %#v", test.action, result.Arguments, test.want)
		}
	}
}

func TestActionsParseStringArguments(t *testing.T) {
	tests := []struct {
		action string
		want   []any
	}{
		{"f('')", []any{""}},
		{`f("")`, []any{""}},
		{"f('''''')", []any{""}},
		{`f("""""")`, []any{""}},
		{"f('(')", []any{"("}},
		{"f(')')", []any{")"}},
		{"f('f()')", []any{"f()"}},
		{"f('a' 'b')", []any{"ab"}},
		{`f('a'   "b")`, []any{"ab"}},
		{"f(b'a' b'b')", []any{[]byte("ab")}},
		{`f('a\nb')`, []any{"a\nb"}},
		{`f(r'a\nb')`, []any{"a\\nb"}},
		{"f('''a''')", []any{"a"}},
		{`f('\u00e9')`, []any{"é"}},
		{`f('é')`, []any{"é"}},
		{`f('\x41')`, []any{"A"}},
		{`f(b'\xff')`, []any{[]byte{0xff}}},
		{`f('\N{GREEK SMALL LETTER ALPHA}')`, []any{"α"}},
	}
	for _, test := range tests {
		result, err := txbinding.ParseAction(test.action)
		if err != nil {
			t.Errorf("ParseAction(%q) error: %v", test.action, err)
			continue
		}
		if !reflect.DeepEqual(result.Arguments, test.want) {
			t.Errorf("ParseAction(%q) = %#v, want %#v", test.action, result.Arguments, test.want)
		}
	}
}

func TestActionsParseNumbersAndLiteralStructures(t *testing.T) {
	bigExpected, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	tests := []struct {
		action string
		want   []any
	}{
		{"f(1_0)", []any{10}},
		{"f(1_0.0_1e1_0)", []any{100100000000.0}},
		{"f(0x1_f)", []any{31}},
		{"f(0b101)", []any{5}},
		{"f(0o17)", []any{15}},
		{"f(.5)", []any{0.5}},
		{"f(1.)", []any{1.0}},
		{"f(1e999)", []any{math.Inf(1)}},
		{"f(1j)", []any{complex(0, 1)}},
		{"f(1+2j)", []any{complex(1, 2)}},
		{"f(-1+2j)", []any{complex(-1, 2)}},
		{"f(1-2j)", []any{complex(1, -2)}},
		{"f(-1j)", []any{complex(0, -1)}},
		{"f(0)", []any{0}},
		{"f(000)", []any{0}},
		{"f(123456789012345678901234567890)", []any{bigExpected}},
		{"f(set())", []any{txbinding.ActionSet{}}},
		{"f({})", []any{txbinding.ActionDict{}}},
		{"f({1:2,3:4})", []any{txbinding.ActionDict{{Key: 1, Value: 2}, {Key: 3, Value: 4}}}},
		{"f({1,2,2})", []any{txbinding.ActionSet{1, 2}}},
		{"f([1,2])", []any{[]any{1, 2}}},
	}
	for _, test := range tests {
		result, err := txbinding.ParseAction(test.action)
		if err != nil {
			t.Errorf("ParseAction(%q) error: %v", test.action, err)
			continue
		}
		if !reflect.DeepEqual(result.Arguments, test.want) {
			t.Errorf("ParseAction(%q) = %#v, want %#v", test.action, result.Arguments, test.want)
		}
	}
}

func TestActionsParseErrors(t *testing.T) {
	tests := []struct {
		action  string
		message string // exact message when non-empty
	}{
		{"foo(,,,,,)", ""},
		{"bar(1 2 3 4 5)", ""},
		{"baz.spam(Tru, Fals, in)", ""},
		{"ham(not)", ""},
		{"cheese((((()", ""},
		{"f(1,)", "unable to parse '1,' in action 'f(1,)'"},
		{"f(01)", "unable to parse '01' in action 'f(01)'"},
		{"f(1+2)", "unable to parse '1+2' in action 'f(1+2)'"},
		{"f(-True)", ""},
		{"f('a' b'b')", ""},
		{"f(a=1)", ""},
		{"f(~1)", ""},
		{"f(1+-2j)", ""},
		{"f(1 + -2j)", ""},
		{"f(1_)", ""},
		{"f(1__2)", ""},
		{"f(0x)", ""},
		{"f(1abc)", ""},
		{"f('unterminated)", ""},
		{`f("unterminated)`, ""},
		{"f(b'é')", ""},
		{"f(set(1))", ""},
		{"f(foo())", ""},
		{"f((1, 2)", ""},
		{"f({1:2, 3})", ""},
		{"f([1,,2])", ""},
		{"f(-0x1g)", ""},
	}
	for _, test := range tests {
		_, err := txbinding.ParseAction(test.action)
		if err == nil {
			t.Errorf("ParseAction(%q) expected error", test.action)
			continue
		}
		var actionErr *txbinding.ActionError
		if !errors.As(err, &actionErr) {
			t.Errorf("ParseAction(%q) error type = %T, want *ActionError", test.action, err)
			continue
		}
		if test.message != "" && err.Error() != test.message {
			t.Errorf("ParseAction(%q) message = %q, want %q", test.action, err.Error(), test.message)
		}
		if test.message == "" && !strings.Contains(err.Error(), "unable to parse") {
			t.Errorf("ParseAction(%q) unexpected message %q", test.action, err.Error())
		}
	}
}

func TestActionsErrorTypes(t *testing.T) {
	if got := txbinding.NewActionError("bad").Error(); got != "bad" {
		t.Fatalf("ActionError = %q", got)
	}
	if got := txbinding.NewSkipAction().Error(); got != "skip action" {
		t.Fatalf("SkipAction default = %q", got)
	}
	if got := txbinding.NewSkipAction("custom").Error(); got != "custom" {
		t.Fatalf("SkipAction custom = %q", got)
	}
	var err error = txbinding.NewSkipAction()
	if _, ok := errors.AsType[*txbinding.SkipAction](err); !ok {
		t.Fatalf("SkipAction should implement error")
	}
	if got := txbinding.ActionEllipsis.String(); got != "Ellipsis" {
		t.Fatalf("ActionEllipsis.String = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Context
// ---------------------------------------------------------------------------

func TestContextVar(t *testing.T) {
	alpha := txappctx.NewContextVar[int]("alpha")
	beta := txappctx.NewContextVar[string]("beta")
	if alpha.Name() != "alpha" || beta.Name() != "beta" {
		t.Fatalf("unexpected names: %q %q", alpha.Name(), beta.Name())
	}
	if _, ok := alpha.Get(context.Background()); ok {
		t.Fatalf("unset variable should not be found")
	}
	if val := alpha.GetDefault(context.Background(), 42); val != 42 {
		t.Fatalf("GetDefault = %d, want 42", val)
	}
	if _, ok := alpha.Get(nil); ok { //nolint:staticcheck // intentionally exercises nil-context handling.
		t.Fatalf("nil context should not be found")
	}

	ctx1 := alpha.Set(context.Background(), 1)
	ctx2 := alpha.Set(ctx1, 2)
	if value, ok := alpha.Get(ctx1); !ok || value != 1 {
		t.Fatalf("ctx1 value = (%d, %v), want (1, true)", value, ok)
	}
	if value, ok := alpha.Get(ctx2); !ok || value != 2 {
		t.Fatalf("ctx2 value = (%d, %v), want (2, true)", value, ok)
	}
	if value := alpha.GetDefault(ctx2, 99); value != 2 {
		t.Fatalf("GetDefault set = %d", value)
	}
	// Different variables are independent.
	if _, ok := beta.Get(ctx2); ok {
		t.Fatalf("beta should be unset in ctx2")
	}
	// Nil values can be stored.
	anyVar := txappctx.NewContextVar[any]("any")
	ctxNil := anyVar.Set(context.Background(), nil)
	if value, ok := anyVar.Get(ctxNil); !ok || value != nil {
		t.Fatalf("nil value = (%v, %v)", value, ok)
	}
	// Set with a nil context starts from Background.
	if value, ok := alpha.Get(alpha.Set(nil, 5)); !ok || value != 5 { //nolint:staticcheck // intentionally exercises nil-context handling.
		t.Fatalf("Set(nil ctx) = (%v, %v)", value, ok)
	}

	var zero txappctx.ContextVar[int]
	if _, ok := zero.Get(context.Background()); ok {
		t.Fatalf("zero ContextVar should not be found")
	}
	if zero.Name() != "" {
		t.Fatalf("zero ContextVar name = %q", zero.Name())
	}
	if recovered := recoverPanicValue(t, func() { zero.Set(context.Background(), 1) }); recovered == nil {
		t.Fatalf("zero ContextVar.Set should panic")
	}
}

func TestContextVariables(t *testing.T) {
	base := context.Background()

	app := struct{ name string }{"app"}
	ctx := txappctx.WithActiveApp(base, app)
	if got, ok := txappctx.ActiveAppOf(ctx); !ok || got != app {
		t.Fatalf("ActiveAppOf = (%v, %v)", got, ok)
	}
	if got, ok := txappctx.ActiveApp.Get(ctx); !ok || got != app {
		t.Fatalf("ActiveApp.Get = (%v, %v)", got, ok)
	}
	if got, err := txappctx.RequireActiveApp(ctx); err != nil || got != app {
		t.Fatalf("RequireActiveApp = (%v, %v)", got, err)
	}
	if _, ok := txappctx.ActiveApp.Get(base); ok {
		t.Fatalf("ActiveApp should be unset in base context")
	}
	if _, err := txappctx.RequireActiveApp(base); err == nil {
		t.Fatalf("RequireActiveApp without app should error")
	} else {
		var noApp *txappctx.NoActiveAppError
		if !errors.As(err, &noApp) {
			t.Fatalf("RequireActiveApp error type = %T, want *NoActiveAppError", err)
		}
	}
	ctxNil := txappctx.WithActiveApp(base, nil)
	if _, err := txappctx.RequireActiveApp(ctxNil); err == nil {
		t.Fatalf("RequireActiveApp with nil app should error")
	}

	pump := "pump"
	ctxPump := txappctx.WithActiveMessagePump(base, pump)
	if got, ok := txappctx.ActiveMessagePumpOf(ctxPump); !ok || got != pump {
		t.Fatalf("ActiveMessagePumpOf = (%v, %v)", got, ok)
	}

	stack := []map[reflect.Type]struct{}{{reflect.TypeOf(1): {}}}
	ctxStack := txappctx.PreventMessageTypesStack.Set(base, stack)
	if got, ok := txappctx.PreventMessageTypesStack.Get(ctxStack); !ok || len(got) != 1 {
		t.Fatalf("PreventMessageTypesStack = (%v, %v)", got, ok)
	}

	screens := []any{"screen"}
	ctxScreens := txappctx.VisibleScreenStack.Set(base, screens)
	if got, ok := txappctx.VisibleScreenStack.Get(ctxScreens); !ok || len(got) != 1 || got[0] != "screen" {
		t.Fatalf("VisibleScreenStack = (%v, %v)", got, ok)
	}

	hookCalled := false
	hook := func(message any) { hookCalled = message == "message" }
	ctxHook := txappctx.MessageHook.Set(base, hook)
	if got, ok := txappctx.MessageHook.Get(ctxHook); !ok {
		t.Fatalf("MessageHook not set")
	} else {
		got("message")
	}
	if !hookCalled {
		t.Fatalf("MessageHook function not preserved")
	}

	// Variables remain independent.
	if _, ok := txappctx.ActiveMessagePump.Get(ctx); ok {
		t.Fatalf("message pump should not be set by WithActiveApp")
	}
}

func TestNoActiveAppError(t *testing.T) {
	defaultErr := txappctx.NewNoActiveAppError()
	if defaultErr.Error() != "no active app" {
		t.Fatalf("default message = %q", defaultErr.Error())
	}
	custom := txappctx.NewNoActiveAppError("custom message")
	if custom.Error() != "custom message" {
		t.Fatalf("custom message = %q", custom.Error())
	}
	var err error = defaultErr
	_ = err
	var _ error = (*txappctx.NoActiveAppError)(nil)
}

// ---------------------------------------------------------------------------
// Event broker
// ---------------------------------------------------------------------------

func TestEventBrokerExtractHandlerActions(t *testing.T) {
	handler := func() {}
	tests := []struct {
		name      string
		eventName string
		meta      txbinding.HandlerMeta
		wantMods  []string
		wantAct   any
		wantError bool
	}{
		{
			name:      "exact match",
			eventName: "click",
			meta:      txbinding.HandlerMeta{{Key: "@click", Value: handler}},
			wantAct:   handler,
		},
		{
			name:      "modifier",
			eventName: "click",
			meta:      txbinding.HandlerMeta{{Key: "@click.left", Value: handler}},
			wantMods:  []string{"left"},
			wantAct:   handler,
		},
		{
			name:      "two modifiers and duplicates",
			eventName: "click",
			meta:      txbinding.HandlerMeta{{Key: "@click.left.right.left", Value: "action"}},
			wantMods:  []string{"left", "right"},
			wantAct:   "action",
		},
		{
			name:      "nested event name",
			eventName: "key.enter",
			meta:      txbinding.HandlerMeta{{Key: "@key.enter.ctrl", Value: 7}},
			wantMods:  []string{"ctrl"},
			wantAct:   7,
		},
		{
			name:      "nested exact",
			eventName: "key.enter",
			meta:      txbinding.HandlerMeta{{Key: "@key.enter", Value: 7}},
			wantAct:   7,
		},
		{
			name:      "skips non-handler and non-matching entries",
			eventName: "click",
			meta: txbinding.HandlerMeta{
				{Key: "color", Value: "red"},
				{Key: "@clicks", Value: "wrong"},
				{Key: "@key", Value: "wrong"},
				{Key: "@click", Value: "right"},
				{Key: "@click.left", Value: "later"},
			},
			wantAct: "right",
		},
		{
			name:      "empty event name matches bare at",
			eventName: "",
			meta:      txbinding.HandlerMeta{{Key: "@", Value: "empty"}},
			wantAct:   "empty",
		},
		{
			name:      "no handler",
			eventName: "click",
			meta:      txbinding.HandlerMeta{{Key: "@key", Value: handler}},
			wantError: true,
		},
		{
			name:      "empty meta",
			eventName: "click",
			meta:      nil,
			wantError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			arguments, err := txbinding.ExtractHandlerActions(test.eventName, test.meta)
			if test.wantError {
				if err == nil {
					t.Fatalf("expected error")
				}
				var noHandler *txbinding.NoHandler
				if !errors.As(err, &noHandler) {
					t.Fatalf("error type = %T, want *NoHandler", err)
				}
				wantMessage := "No handler for " + txpycompat.StrRepr(test.eventName)
				if err.Error() != wantMessage {
					t.Fatalf("message = %q, want %q", err.Error(), wantMessage)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !eventBrokerActionsEqual(arguments.Action, test.wantAct) {
				t.Errorf("action = %#v, want %#v", arguments.Action, test.wantAct)
			}
			for _, modifier := range test.wantMods {
				if !arguments.HasModifier(modifier) {
					t.Errorf("missing modifier %q in %v", modifier, arguments.Modifiers)
				}
			}
			if len(arguments.Modifiers) != len(test.wantMods) {
				t.Errorf("modifiers = %v, want %v", arguments.Modifiers, test.wantMods)
			}
		})
	}
}

func eventBrokerActionsEqual(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	firstValue := reflect.ValueOf(first)
	secondValue := reflect.ValueOf(second)
	if firstValue.Kind() == reflect.Func && secondValue.Kind() == reflect.Func {
		return firstValue.Pointer() == secondValue.Pointer()
	}
	return reflect.DeepEqual(first, second)
}

func TestEventBrokerFromMap(t *testing.T) {
	meta := map[string]any{
		"@click.z": "z",
		"@click":   "plain",
		"color":    "red",
	}
	// Sorted keys put "@click" before "@click.z", so the exact handler wins.
	arguments, err := txbinding.ExtractHandlerActionsFromMap("click", meta)
	if err != nil {
		t.Fatalf("extract from map: %v", err)
	}
	if arguments.Action != "plain" || len(arguments.Modifiers) != 0 {
		t.Fatalf("arguments = %+v, want plain with no modifiers", arguments)
	}
	if _, err := txbinding.ExtractHandlerActionsFromMap("hover", meta); err == nil {
		t.Fatalf("expected NoHandler for non-matching event")
	}
	custom := (&txbinding.NoHandler{EventName: "x", Message: "custom"}).Error()
	if custom != "custom" {
		t.Fatalf("custom NoHandler message = %q", custom)
	}
	if got := txbinding.NewNoHandler("click").Error(); got != "No handler for 'click'" {
		t.Fatalf("NewNoHandler = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Dispatch key
// ---------------------------------------------------------------------------

type dispatchTestNode struct {
	handlers  map[string]txbinding.KeyHandler
	hasScreen bool
	screenOn  bool
}

var _ txbinding.KeyDispatchNode = (*dispatchTestNode)(nil)
var _ txbinding.KeyScreenActiveChecker = (*dispatchTestNode)(nil)

func (n *dispatchTestNode) KeyHandler(keyName string) (txbinding.KeyHandler, bool) {
	handler, ok := n.handlers[keyName]
	return handler, ok
}

func (n *dispatchTestNode) IsScreenActive() bool {
	if !n.hasScreen {
		return true
	}
	return n.screenOn
}

func dispatchTestKey(name string, aliases ...string) txbinding.KeyEventInfo {
	if aliases == nil {
		aliases = []string{name}
	}
	return txbinding.KeyEventInfo{KeyName: name, Aliases: aliases}
}

func TestDispatchKeyBasic(t *testing.T) {
	t.Run("empty key name", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{"": {Name: "key_", Func: func(txbinding.KeyDispatchEvent) any { return true }}}}
		handled, err := txbinding.DispatchKey(node, txbinding.KeyEventInfo{KeyName: ""})
		if err != nil || handled {
			t.Fatalf("empty key name: handled=%v err=%v", handled, err)
		}
	})

	t.Run("nil node or event", func(t *testing.T) {
		if handled, err := txbinding.DispatchKey(nil, dispatchTestKey("enter")); err != nil || handled {
			t.Fatalf("nil node: handled=%v err=%v", handled, err)
		}
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{}}
		if handled, err := txbinding.DispatchKey(node, nil); err != nil || handled {
			t.Fatalf("nil event: handled=%v err=%v", handled, err)
		}
	})

	t.Run("no handler", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
		if err != nil || handled {
			t.Fatalf("no handler: handled=%v err=%v", handled, err)
		}
	})

	t.Run("handler return values", func(t *testing.T) {
		cases := []struct {
			name    string
			result  any
			handled bool
		}{
			{"true", true, true},
			{"false", false, false},
			{"nil", nil, true},
			{"zero int", 0, true},
			{"string", "handled", true},
		}
		for _, test := range cases {
			invoked := 0
			node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
				"enter": {Name: "key_enter", Func: func(event txbinding.KeyDispatchEvent) any {
					invoked++
					return test.result
				}},
			}}
			handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
			if err != nil {
				t.Errorf("%s: unexpected error %v", test.name, err)
			}
			if handled != test.handled || invoked != 1 {
				t.Errorf("%s: handled=%v invoked=%d, want %v/1", test.name, handled, invoked, test.handled)
			}
		}
	})

	t.Run("handler receives event", func(t *testing.T) {
		var received txbinding.KeyDispatchEvent
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"enter": {Name: "key_enter", Func: func(event txbinding.KeyDispatchEvent) any {
				received = event
				return true
			}},
		}}
		event := txbinding.KeyEventInfo{KeyName: "enter", Aliases: []string{"enter", "ctrl_m"}}
		if _, err := txbinding.DispatchKey(node, event); err != nil {
			t.Fatal(err)
		}
		if received == nil || received.Name() != "enter" {
			t.Fatalf("handler received %v", received)
		}
	})
}

func TestDispatchKeyAliasesAndDuplicates(t *testing.T) {
	t.Run("alias fallback", func(t *testing.T) {
		invoked := 0
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"ctrl_i": {Name: "key_ctrl_i", Func: func(event txbinding.KeyDispatchEvent) any { invoked++; return true }},
		}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("tab", "tab", "ctrl_i"))
		if err != nil || !handled || invoked != 1 {
			t.Fatalf("alias fallback: handled=%v err=%v invoked=%d", handled, err, invoked)
		}
	})

	t.Run("duplicate handlers raise", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"tab":    {Name: "key_tab", Func: func(txbinding.KeyDispatchEvent) any { return true }},
			"ctrl_i": {Name: "key_ctrl_i", Func: func(txbinding.KeyDispatchEvent) any { return true }},
		}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("tab", "tab", "ctrl_i"))
		if err == nil {
			t.Fatalf("expected DuplicateKeyHandlers error")
		}
		if handled {
			t.Fatalf("handled should be false on error")
		}
		var duplicate *txtexterrors.DuplicateKeyHandlers
		if !errors.As(err, &duplicate) {
			t.Fatalf("error type = %T, want *DuplicateKeyHandlers", err)
		}
		want := "Multiple handlers for key press 'tab'.\n" +
			"We found both 'key_tab' and 'key_ctrl_i', and didn't know which to call.\n" +
			"Consider combining them into a single handler."
		if err.Error() != want {
			t.Fatalf("message =\n%q\nwant\n%q", err.Error(), want)
		}
	})

	t.Run("duplicate even if first returns false", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"tab":    {Name: "key_tab", Func: func(txbinding.KeyDispatchEvent) any { return false }},
			"ctrl_i": {Name: "key_ctrl_i", Func: func(txbinding.KeyDispatchEvent) any { return true }},
		}}
		_, err := txbinding.DispatchKey(node, dispatchTestKey("tab", "tab", "ctrl_i"))
		var duplicate *txtexterrors.DuplicateKeyHandlers
		if !errors.As(err, &duplicate) {
			t.Fatalf("expected duplicate error, got %v", err)
		}
	})

	t.Run("first returns false without second handler", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"tab": {Name: "key_tab", Func: func(txbinding.KeyDispatchEvent) any { return false }},
		}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("tab", "tab", "ctrl_i"))
		if err != nil || handled {
			t.Fatalf("handled=%v err=%v, want false/nil", handled, err)
		}
	})

	t.Run("default handler name used in error", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"tab":    {Func: func(txbinding.KeyDispatchEvent) any { return true }},
			"ctrl_i": {Func: func(txbinding.KeyDispatchEvent) any { return true }},
		}}
		_, err := txbinding.DispatchKey(node, dispatchTestKey("tab", "tab", "ctrl_i"))
		if err == nil || !strings.Contains(err.Error(), "'key_tab'") || !strings.Contains(err.Error(), "'key_ctrl_i'") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestDispatchKeyScreenAndHandlerErrors(t *testing.T) {
	t.Run("inactive screen stops dispatch", func(t *testing.T) {
		invoked := 0
		node := &dispatchTestNode{
			handlers: map[string]txbinding.KeyHandler{
				"enter": {Name: "key_enter", Func: func(txbinding.KeyDispatchEvent) any { invoked++; return true }},
			},
			hasScreen: true,
			screenOn:  false,
		}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
		if err != nil || handled || invoked != 0 {
			t.Fatalf("inactive screen: handled=%v err=%v invoked=%d", handled, err, invoked)
		}
	})

	t.Run("active screen allows dispatch", func(t *testing.T) {
		invoked := 0
		node := &dispatchTestNode{
			handlers: map[string]txbinding.KeyHandler{
				"enter": {Name: "key_enter", Func: func(txbinding.KeyDispatchEvent) any { invoked++; return true }},
			},
			hasScreen: true,
			screenOn:  true,
		}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
		if err != nil || !handled || invoked != 1 {
			t.Fatalf("active screen: handled=%v err=%v invoked=%d", handled, err, invoked)
		}
	})

	t.Run("handler panic returned as error", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"enter": {Name: "key_enter", Func: func(txbinding.KeyDispatchEvent) any { panic("boom") }},
		}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
		if err == nil || handled || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("panic: handled=%v err=%v", handled, err)
		}
	})

	t.Run("handler error result", func(t *testing.T) {
		sentinel := errors.New("handler failed")
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"enter": {Name: "key_enter", Func: func(txbinding.KeyDispatchEvent) any { return sentinel }},
		}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
		if !errors.Is(err, sentinel) || handled {
			t.Fatalf("error result: handled=%v err=%v", handled, err)
		}
	})

	t.Run("nil handler func treated as absent", func(t *testing.T) {
		node := &dispatchTestNode{handlers: map[string]txbinding.KeyHandler{
			"enter": {Name: "key_enter", Func: nil},
		}}
		handled, err := txbinding.DispatchKey(node, dispatchTestKey("enter"))
		if err != nil || handled {
			t.Fatalf("nil func: handled=%v err=%v", handled, err)
		}
	})
}

func TestDispatchKeyHandlerMapAndAdaptors(t *testing.T) {
	t.Run("KeyHandlerMap", func(t *testing.T) {
		var handled = txbinding.KeyHandlerMap{
			"enter": {Name: "key_enter", Func: func(txbinding.KeyDispatchEvent) any { return true }},
		}
		ok, err := txbinding.DispatchKey(handled, dispatchTestKey("enter"))
		if err != nil || !ok {
			t.Fatalf("KeyHandlerMap: handled=%v err=%v", ok, err)
		}
	})

	t.Run("KeyEventInfo aliases", func(t *testing.T) {
		info := txbinding.KeyEventInfo{KeyName: "enter"}
		if got := info.NameAliases(); !reflect.DeepEqual(got, []string{"enter"}) {
			t.Fatalf("NameAliases default = %v", got)
		}
		if got := (txbinding.KeyEventInfo{}).NameAliases(); got != nil {
			t.Fatalf("empty NameAliases = %v", got)
		}
		info = txbinding.KeyEventInfo{KeyName: "enter", Aliases: []string{"enter", "return"}}
		if got := info.NameAliases(); !reflect.DeepEqual(got, []string{"enter", "return"}) {
			t.Fatalf("NameAliases = %v", got)
		}
	})

	t.Run("NewKeyHandler wrapping", func(t *testing.T) {
		// Handler returning true counts as handled.
		handler, err := txbinding.NewKeyHandler("key_enter", func(txbinding.KeyDispatchEvent) any { return true })
		if err != nil {
			t.Fatal(err)
		}
		node := txbinding.KeyHandlerMap{"enter": handler}
		if handled, dispatchErr := txbinding.DispatchKey(node, dispatchTestKey("enter")); dispatchErr != nil || !handled {
			t.Fatalf("true: handled=%v err=%v", handled, dispatchErr)
		}

		// Handler returning false is not handled.
		handler, err = txbinding.NewKeyHandler("key_enter", func(txbinding.KeyDispatchEvent) any { return false })
		if err != nil {
			t.Fatal(err)
		}
		if handled, dispatchErr := txbinding.DispatchKey(txbinding.KeyHandlerMap{"enter": handler}, dispatchTestKey("enter")); dispatchErr != nil || handled {
			t.Fatalf("false: handled=%v err=%v", handled, dispatchErr)
		}

		// The event is passed to the handler.
		event := &txbinding.KeyEventInfo{KeyName: "enter"}
		var received txbinding.KeyDispatchEvent
		handler, err = txbinding.NewKeyHandler("key_enter", func(got txbinding.KeyDispatchEvent) any {
			received = got
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		if handled, dispatchErr := txbinding.DispatchKey(txbinding.KeyHandlerMap{"enter": handler}, event); dispatchErr != nil || !handled {
			t.Fatalf("event arg: handled=%v err=%v", handled, dispatchErr)
		}
		if received != event {
			t.Fatalf("handler did not receive event")
		}

		// Returning an error aborts dispatch.
		sentinel := errors.New("fail")
		handler, err = txbinding.NewKeyHandler("key_enter", func(txbinding.KeyDispatchEvent) any { return sentinel })
		if err != nil {
			t.Fatal(err)
		}
		if _, dispatchErr := txbinding.DispatchKey(txbinding.KeyHandlerMap{"enter": handler}, dispatchTestKey("enter")); !errors.Is(dispatchErr, sentinel) {
			t.Fatalf("error handler err = %v, want sentinel", dispatchErr)
		}

		// Returning nil counts as handled (nil != False).
		handler, err = txbinding.NewKeyHandler("key_enter", func(txbinding.KeyDispatchEvent) any { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if handled, dispatchErr := txbinding.DispatchKey(txbinding.KeyHandlerMap{"enter": handler}, dispatchTestKey("enter")); dispatchErr != nil || !handled {
			t.Fatalf("nil result handler: handled=%v err=%v", handled, dispatchErr)
		}

		// A nil handler produces a KeyHandlerError.
		if _, err := txbinding.NewKeyHandler("key_enter", nil); err == nil {
			t.Fatalf("nil handler should error")
		} else {
			var keyHandlerErr *txbinding.KeyHandlerError
			if !errors.As(err, &keyHandlerErr) {
				t.Fatalf("error type = %T, want *KeyHandlerError", err)
			}
		}
	})
}

func TestKeyHandlerErrorType(t *testing.T) {
	if got := txbinding.NewKeyHandlerError("bad handler").Error(); got != "bad handler" {
		t.Fatalf("KeyHandlerError = %q", got)
	}
	var err error = txbinding.NewKeyHandlerError("bad handler")
	if err.Error() != "bad handler" {
		t.Fatalf("KeyHandlerError via error = %q", err.Error())
	}
}

func TestReactiveHostBaseDirect(t *testing.T) {
	var base txreactive.ReactiveHostBase
	base.ReactiveSetClass(true, "a", "b")
	base.ReactiveRefresh(true, false, true)
	base.ReactiveRefreshBindings()
	called := false
	base.ReactiveCallNext(func() { called = true })
	if !called {
		t.Fatalf("ReactiveHostBase.ReactiveCallNext did not invoke callback")
	}
	base.ReactiveCallNext(nil)
	if base.ReactiveClosing() {
		t.Fatalf("ReactiveHostBase.ReactiveClosing should be false")
	}
}

func TestReactiveWatchHookSignatures(t *testing.T) {
	t.Run("error returning hooks", func(t *testing.T) {
		host := newReactiveTestHost("ErrorHook")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		if err := reactive.Watch(func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		if err := reactive.Watch(func(value int) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if err := reactive.Watch(func(old, next int) error { return nil }); err != nil {
			t.Fatal(err)
		}
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}

		sentinel := errors.New("watch error")
		for _, callback := range []any{
			func() error { return sentinel },
			func(value int) error { return sentinel },
			func(old, next int) error { return sentinel },
		} {
			errorHost := newReactiveTestHost("ErrorHook")
			errorReactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
			if err := errorReactive.Watch(callback); err != nil {
				t.Fatal(err)
			}
			bindReactive(t, errorHost, errorReactive, "value")
			recovered := recoverPanicValue(t, func() { _ = errorReactive.Set(1) })
			if recoveredErr, ok := recovered.(error); !ok || !errors.Is(sentinel, recoveredErr) {
				t.Fatalf("hook %T panic = %v, want sentinel", callback, recovered)
			}
		}
	})

	t.Run("awaitable returning hooks", func(t *testing.T) {
		callbacks := []any{
			func() txreactive.Awaitable { return &reactiveTestAwaitable{} },
			func(value int) txreactive.Awaitable { return &reactiveTestAwaitable{} },
			func(old, next int) txreactive.Awaitable { return &reactiveTestAwaitable{} },
		}
		for _, callback := range callbacks {
			host := newReactiveTestHost("AwaitHook")
			reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
			awaitable := &reactiveTestAwaitable{}
			switch typed := callback.(type) {
			case func() txreactive.Awaitable:
				if err := reactive.Watch(func() txreactive.Awaitable { return awaitable }); err != nil {
					t.Fatal(err)
				}
			case func(int) txreactive.Awaitable:
				if err := reactive.PrivateWatch(func(value int) txreactive.Awaitable { return awaitable }); err != nil {
					t.Fatal(err)
				}
			case func(old, next int) txreactive.Awaitable:
				if err := reactive.Watch(func(old, next int) txreactive.Awaitable { return awaitable }); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatalf("unexpected callback %T", typed)
			}
			bindReactive(t, host, reactive, "value")
			if err := reactive.Set(5); err != nil {
				t.Fatal(err)
			}
			if len(host.queued) != 1 {
				t.Fatalf("hook %T queued awaitables = %d, want 1", callback, len(host.queued))
			}
			host.drain()
			if !awaitable.ran {
				t.Fatalf("hook %T awaitable did not run", callback)
			}
		}
	})

	t.Run("unsupported signatures", func(t *testing.T) {
		host := newReactiveTestHost("BadHook")
		reactive := txreactive.NewReactive(0, txreactive.WithReactiveInit(false))
		if err := reactive.Watch(func(string) {}); err == nil {
			t.Fatalf("unsupported watch signature should error")
		}
		if err := reactive.PrivateWatch(42); err == nil {
			t.Fatalf("unsupported private watch signature should error")
		}
		if err := reactive.Watch(nil); err != nil {
			t.Fatalf("nil watch callback should be allowed: %v", err)
		}
		bindReactive(t, host, reactive, "value")
		if err := reactive.Set(1); err != nil {
			t.Fatal(err)
		}
	})
}

func TestActionsEscapesAndSetEquality(t *testing.T) {
	t.Run("string escapes", func(t *testing.T) {
		tests := []struct {
			action string
			want   string
		}{
			{`f('a\tb')`, "a\tb"},
			{`f('\a\b\f\v\r\n')`, "\a\b\f\v\r\n"},
			{`f('\101\102')`, "AB"},
			{`f('\U0001F600')`, "😀"},
			{`f('\'\"\\')`, "'\"\\"},
			{`f('\q')`, "\\q"},
		}
		for _, test := range tests {
			result, err := txbinding.ParseAction(test.action)
			if err != nil {
				t.Errorf("ParseAction(%q) error: %v", test.action, err)
				continue
			}
			if !reflect.DeepEqual(result.Arguments, []any{test.want}) {
				t.Errorf("ParseAction(%q) = %#v, want %#v", test.action, result.Arguments, []any{test.want})
			}
		}
	})

	t.Run("bytes escapes", func(t *testing.T) {
		tests := []struct {
			action string
			want   []byte
		}{
			{`f(b'\t\n\x41\101\377')`, []byte{'\t', '\n', 'A', 'A', 0xff}},
			{`f(b'\u0041')`, []byte("\\u0041")},
			{`f(b'\q')`, []byte("\\q")},
			{`f(br'\n')`, []byte("\\n")},
			{`f(rb'\xff')`, []byte("\\xff")},
			{`f(b'\400')`, []byte{0x00}},
			{`f(b'\777')`, []byte{0xff}},
		}
		for _, test := range tests {
			result, err := txbinding.ParseAction(test.action)
			if err != nil {
				t.Errorf("ParseAction(%q) error: %v", test.action, err)
				continue
			}
			if !reflect.DeepEqual(result.Arguments, []any{test.want}) {
				t.Errorf("ParseAction(%q) = %#v, want %#v", test.action, result.Arguments, []any{test.want})
			}
		}
	})

	t.Run("invalid escapes", func(t *testing.T) {
		actions := []string{
			`f('\x4')`,
			`f('\u123')`,
			`f('\U00110000')`,
			`f('\N{NOT A CHARACTER}')`,
			`f('\N{missing')`,
			`f('\Nfoo')`,
			`f(b'\x4')`,
		}
		for _, action := range actions {
			if _, err := txbinding.ParseAction(action); err == nil {
				t.Errorf("ParseAction(%q) expected error", action)
			}
		}
	})

	t.Run("set and dict equality", func(t *testing.T) {
		tests := []struct {
			action string
			want   []any
		}{
			{"f({None, None})", []any{txbinding.ActionSet{nil}}},
			{"f({True, 1})", []any{txbinding.ActionSet{true}}},
			{"f({1, 1.0})", []any{txbinding.ActionSet{1}}},
			{"f({0, False, 0.0})", []any{txbinding.ActionSet{0}}},
			{"f({..., ...})", []any{txbinding.ActionSet{txbinding.ActionEllipsis}}},
			{"f({1j, 1})", []any{txbinding.ActionSet{complex(0, 1), 1}}},
			{"f({1, '1'})", []any{txbinding.ActionSet{1, "1"}}},
			{"f({(1, 2), (1.0, 2)})", []any{txbinding.ActionSet{txbinding.ActionTuple{1, 2}}}},
			{"f({1: 'a', True: 'b'})", []any{txbinding.ActionDict{{Key: 1, Value: "b"}}}},
			{"f({None: 1, None: 2})", []any{txbinding.ActionDict{{Key: nil, Value: 2}}}},
		}
		for _, test := range tests {
			result, err := txbinding.ParseAction(test.action)
			if err != nil {
				t.Errorf("ParseAction(%q) error: %v", test.action, err)
				continue
			}
			if !reflect.DeepEqual(result.Arguments, test.want) {
				t.Errorf("ParseAction(%q) = %#v, want %#v", test.action, result.Arguments, test.want)
			}
		}
		for _, action := range []string{"f({[1]})", "f({{1:2}})", "f({[1]: 2})", "f({(1, [2])})", "f({{1, 2}: 3})"} {
			if _, err := txbinding.ParseAction(action); err == nil {
				t.Errorf("ParseAction(%q) expected unhashable error", action)
			}
		}
	})
}

func TestActionsComplexSignedZeroAndOverflow(t *testing.T) {
	tests := []struct {
		action       string
		wantReal     float64
		wantImag     float64
		wantImagSign bool
	}{
		{"f(1e3 - 0j)", 1000, 0, true},
		{"f(1e3 + 0j)", 1000, 0, false},
		{"f(1 - 2j)", 1, -2, true},
		{"f(1 + 2j)", 1, 2, false},
		{"f(-0.0 - 0j)", math.Copysign(0, -1), 0, true},
		{"f(1 - 1e999j)", 1, math.Inf(-1), true},
		{"f(1e999 - 0j)", math.Inf(1), 0, true},
	}
	for _, test := range tests {
		result, err := txbinding.ParseAction(test.action)
		if err != nil {
			t.Errorf("ParseAction(%q) error: %v", test.action, err)
			continue
		}
		if len(result.Arguments) != 1 {
			t.Errorf("ParseAction(%q) args = %#v", test.action, result.Arguments)
			continue
		}
		value, ok := result.Arguments[0].(complex128)
		if !ok {
			t.Errorf("ParseAction(%q) arg = %T, want complex128", test.action, result.Arguments[0])
			continue
		}
		if real(value) != test.wantReal || imag(value) != test.wantImag {
			t.Errorf("ParseAction(%q) = (%v, %v), want (%v, %v)",
				test.action, real(value), imag(value), test.wantReal, test.wantImag)
		}
		if imagSign := math.Signbit(imag(value)); imagSign != test.wantImagSign {
			t.Errorf("ParseAction(%q) imag signbit = %v, want %v", test.action, imagSign, test.wantImagSign)
		}
	}

	huge := "1" + strings.Repeat("0", 400)
	for _, action := range []string{
		"f(" + huge + " - 0j)",
		"f(" + huge + " + 0j)",
		"f(-" + huge + " - 0j)",
	} {
		if _, err := txbinding.ParseAction(action); err == nil {
			t.Errorf("ParseAction(%s) expected overflow error", action)
		} else {
			var actionErr *txbinding.ActionError
			if !errors.As(err, &actionErr) {
				t.Errorf("ParseAction(%s) error = %T, want *ActionError", action, err)
			}
		}
	}
}

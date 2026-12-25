package textual

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// ---------------------------------------------------------------------------
// Test helpers and fixtures
// ---------------------------------------------------------------------------

// animatorAnimateTest mirrors upstream's AnimateTest dataclass.
type animatorAnimateTest struct {
	Foo     any
	Bar     any
	MyValue float64
	Col     txcolor.Color
	Width   txcssscalar.Scalar
}

func newAnimatorAnimateTest() *animatorAnimateTest {
	return &animatorAnimateTest{Foo: 0.0, MyValue: 0.0}
}

// animatorAnimatable implements the Go Animatable interface.
type animatorAnimatable struct {
	Value float64
}

func (a animatorAnimatable) Blend(destination Animatable, factor float64) Animatable {
	other := destination.(animatorAnimatable)
	return animatorAnimatable{Value: a.Value + (other.Value-a.Value)*factor}
}

// animatorPyAnimatable mimics Python's Animatable protocol using a concrete
// destination type, exercising the reflection-based blend path.
type animatorPyAnimatable struct {
	Value float64
}

func (a *animatorPyAnimatable) Blend(destination *animatorPyAnimatable, factor float64) *animatorPyAnimatable {
	return &animatorPyAnimatable{Value: a.Value + (destination.Value-a.Value)*factor}
}

// animatorMethodObject exposes its value through getter/setter methods.
type animatorMethodObject struct {
	value float64
}

func (o *animatorMethodObject) GetValue() float64 { return o.value }
func (o *animatorMethodObject) SetValue(v float64) error {
	o.value = v
	return nil
}

// animatorHostObject implements AnimatedAttributeHost.
type animatorHostObject struct {
	values map[string]any
}

func (o *animatorHostObject) GetAnimatedAttribute(attribute string) (any, bool) {
	value, ok := o.values[attribute]
	return value, ok
}

func (o *animatorHostObject) SetAnimatedAttribute(attribute string, value any) error {
	if o.values == nil {
		o.values = map[string]any{}
	}
	o.values[attribute] = value
	return nil
}

// animatorReactiveHost is a minimal ReactiveHost.
type animatorReactiveHost struct {
	txreactive.ReactiveHostBase
	state       *txreactive.ReactiveState
	initialized bool
}

func (h *animatorReactiveHost) ReactiveNodeName() string                 { return "AnimatorReactiveHost" }
func (h *animatorReactiveHost) ReactiveInitialized() bool                { return h.initialized }
func (h *animatorReactiveHost) ReactiveState() *txreactive.ReactiveState { return h.state }

type animatorReactiveObject struct {
	host  *animatorReactiveHost
	Count *txreactive.Reactive[int]
}

func newAnimatorReactiveObject(t *testing.T, initial int) (*animatorReactiveObject, *txreactive.Reactive[int]) {
	t.Helper()
	host := &animatorReactiveHost{state: txreactive.NewReactiveState(), initialized: true}
	reactive := txreactive.NewReactive[int](initial)
	if err := reactive.Bind(host, "count"); err != nil {
		t.Fatalf("bind reactive: %v", err)
	}
	if err := reactive.Initialize(); err != nil {
		t.Fatalf("initialize reactive: %v", err)
	}
	return &animatorReactiveObject{host: host, Count: reactive}, reactive
}

// animatorProviderObject implements TextualAnimationProvider.
type animatorProviderObject struct {
	Value    float64
	called   bool
	startVal any
	endVal   any
}

func (o *animatorProviderObject) TextualAnimation(
	attribute string,
	startValue any,
	value any,
	startTime float64,
	options txcss.ScalarAnimationOptions,
) (Animation, error) {
	o.called = true
	o.startVal = startValue
	o.endVal = value
	return NewSimpleAnimation(
		o,
		attribute,
		startTime,
		1.0,
		0.0,
		100.0,
		100.0,
		func(x float64) float64 { return x },
	), nil
}

type animatorProviderErrorObject struct {
	Value float64
}

func (o *animatorProviderErrorObject) TextualAnimation(
	attribute string,
	startValue any,
	value any,
	startTime float64,
	options txcss.ScalarAnimationOptions,
) (Animation, error) {
	return nil, NewAnimationError("provider failed")
}

// animatorTestWidget implements ScalarAnimationWidget.
type animatorTestWidget struct {
	outer          txgeom.Size
	appSize        txgeom.Size
	callLaterCalls []func()
}

func (w *animatorTestWidget) OuterSize() txgeom.Size { return w.outer }
func (w *animatorTestWidget) AppSize() txgeom.Size   { return w.appSize }
func (w *animatorTestWidget) CallLater(cb func())    { w.callLaterCalls = append(w.callLaterCalls, cb) }

type animatorTestTimer struct {
	delay    float64
	callback func()
	timer    *Timer
}

// animatorTestApp is an AnimatorApp double recording call_later, set_timer and
// exception handling.
type animatorTestApp struct {
	level       txcontracts.AnimationLevel
	callLaters  []func()
	timers      []animatorTestTimer
	handled     []error
	startTimers bool
}

func newAnimatorTestApp(level txcontracts.AnimationLevel) *animatorTestApp {
	return &animatorTestApp{level: level}
}

func (a *animatorTestApp) AnimationLevel() txcontracts.AnimationLevel { return a.level }

func (a *animatorTestApp) CallLater(callback func()) bool {
	if callback != nil {
		a.callLaters = append(a.callLaters, callback)
	}
	return true
}

func (a *animatorTestApp) SetTimer(delay float64, callback func(), options ...TimerOption) *Timer {
	fn := callback
	start := a.startTimers
	timer := NewTimer(
		nil,
		delay,
		WithTimerName("AnimatorDelay"),
		WithTimerCallback(fn),
		WithTimerRepeat(0),
		WithTimerPause(!start),
	)
	a.timers = append(a.timers, animatorTestTimer{delay: delay, callback: fn, timer: timer})
	if start {
		timer.Start()
	}
	return timer
}

func (a *animatorTestApp) HandleException(err error) {
	a.handled = append(a.handled, err)
}

// flushCallLaters runs all scheduled callbacks, including callbacks scheduled
// while flushing.
func (a *animatorTestApp) flushCallLaters() {
	for len(a.callLaters) > 0 {
		callbacks := a.callLaters
		a.callLaters = nil
		for _, callback := range callbacks {
			if callback != nil {
				callback()
			}
		}
	}
}

func (a *animatorTestApp) fireTimers() {
	for _, timer := range a.timers {
		if timer.callback != nil {
			timer.callback()
		}
	}
}

func (a *animatorTestApp) waitTimers() {
	for _, timer := range a.timers {
		if timer.timer != nil {
			timer.timer.Wait()
		}
	}
}

// newTestAnimator returns an Animator whose idle and complete events are set
// (as if Animator.start had run) without starting the real timer goroutine.
func newTestAnimator(app *animatorTestApp) *Animator {
	animator := NewAnimator(app)
	animator.idleEvent.Set()
	animator.completeEvent.Set()
	return animator
}

func animatorGetAnimation(t *testing.T, animator *Animator, obj any, attribute string) Animation {
	t.Helper()
	key := makeAnimationKey(obj, attribute)
	animator.mu.Lock()
	defer animator.mu.Unlock()
	animation, ok := animator.animations[key]
	if !ok {
		t.Fatalf("no animation registered for %q", attribute)
	}
	return animation
}

func animatorExpectPanic(t *testing.T, substring string, fn func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("expected panic containing %q", substring)
		}
		message := fmt.Sprint(recovered)
		if err, ok := recovered.(error); ok {
			message = err.Error()
		}
		if substring != "" && !strings.Contains(message, substring) {
			t.Errorf("panic %q does not contain %q", message, substring)
		}
	}()
	fn()
}

// ---------------------------------------------------------------------------
// SimpleAnimation
// ---------------------------------------------------------------------------

func TestSimpleAnimationNumeric(t *testing.T) {
	linear := func(x float64) float64 { return x }

	t.Run("forward", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 100.0, 3.0, 20.0, 50.0, nil, linear)
		steps := []struct {
			at       float64
			complete bool
			check    func(any) bool
		}{
			{100.0, false, func(v any) bool { return txcss.StyleRuleValuesEqual(v, 20.0) }},
			{101.0, false, func(v any) bool { return txcss.StyleRuleValuesEqual(v, 30.0) }},
			{102.0, false, func(v any) bool { return txcss.StyleRuleValuesEqual(v, 40.0) }},
			{102.9, false, func(v any) bool { return math.Abs(v.(float64)-49.0) < 1e-6 }},
			{103.0, true, func(v any) bool { return v == nil }},
			{103.0, true, func(v any) bool { return v == nil }},
		}
		for index, step := range steps {
			if got := animation.Call(step.at); got != step.complete {
				t.Errorf("step %d: Call(%v) = %v, want %v", index, step.at, got, step.complete)
			}
			if !step.check(obj.Foo) {
				t.Errorf("step %d: foo = %v", index, obj.Foo)
			}
		}
	})

	t.Run("duration zero", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 100.0, 0.0, 20.0, 50.0, 50.0, linear)
		if !animation.Call(100.0) {
			t.Errorf("Call(100) = false, want true")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
			t.Errorf("foo = %v, want 50", obj.Foo)
		}
		if !animation.Call(101.0) || !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
			t.Errorf("Call(101) did not keep final value: %v", obj.Foo)
		}
	})

	t.Run("reverse", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 100.0, 3.0, 50.0, 20.0, 20.0, linear)
		steps := []struct {
			at   float64
			want float64
		}{
			{100.0, 50.0},
			{101.0, 40.0},
			{102.0, 30.0},
			{103.0, 20.0},
		}
		for _, step := range steps {
			complete := animation.Call(step.at)
			if complete != (step.at == 103.0) {
				t.Errorf("Call(%v) complete = %v", step.at, complete)
			}
			if !txcss.StyleRuleValuesEqual(obj.Foo, step.want) {
				t.Errorf("Call(%v): foo = %v, want %v", step.at, obj.Foo, step.want)
			}
		}
	})

	t.Run("default easing", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, nil)
		animation.Call(5.0)
		if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
			t.Errorf("foo at half = %v, want 50", obj.Foo)
		}
		if got, want := animation.Easing(0.25), txpycompat.Easing[txpycompat.DefaultEasing](0.25); got != want {
			t.Errorf("default easing(0.25) = %v, want %v", got, want)
		}
	})

	t.Run("easing curve", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, txpycompat.Easing["in_quad"])
		animation.Call(5.0) // factor 0.5 -> 0.25 -> 25
		if !txcss.StyleRuleValuesEqual(obj.Foo, 25.0) {
			t.Errorf("foo with in_quad at half = %v, want 25", obj.Foo)
		}
	})
}

func TestSimpleAnimationAnimatable(t *testing.T) {
	linear := func(x float64) float64 { return x }

	t.Run("interface Animatable", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		obj.Bar = animatorAnimatable{Value: 0}
		start := animatorAnimatable{Value: 20}
		end := animatorAnimatable{Value: 50}
		animation := NewSimpleAnimation(obj, "bar", 100.0, 3.0, start, end, end, linear)
		original := obj.Bar
		if got := animation.Call(100.0); got {
			t.Errorf("Call(100) complete = true")
		}
		if obj.Bar.(animatorAnimatable).Value != 20 {
			t.Errorf("bar at start = %v", obj.Bar)
		}
		animation.Call(101.0)
		if got := obj.Bar.(animatorAnimatable).Value; got != 30 {
			t.Errorf("bar at 1/3 = %v, want 30", got)
		}
		animation.Call(102.0)
		if got := obj.Bar.(animatorAnimatable).Value; got != 40 {
			t.Errorf("bar at 2/3 = %v, want 40", got)
		}
		animation.Call(102.9)
		if got := obj.Bar.(animatorAnimatable).Value; math.Abs(got-49.0) > 1e-6 {
			t.Errorf("bar at 2.9 = %v, want ~49", got)
		}
		if got := animation.Call(103.0); !got {
			t.Errorf("Call(103) complete = false")
		}
		if got := obj.Bar.(animatorAnimatable).Value; got != 50 {
			t.Errorf("bar at completion = %v, want 50", got)
		}
		if reflect.DeepEqual(original, obj.Bar) {
			t.Errorf("bar was never animated")
		}
	})

	t.Run("reflection concrete Blend", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		start := &animatorPyAnimatable{Value: 20}
		end := &animatorPyAnimatable{Value: 50}
		obj.Bar = start
		animation := NewSimpleAnimation(obj, "bar", 0.0, 3.0, start, end, end, linear)
		animation.Call(1.0)
		if got := obj.Bar.(*animatorPyAnimatable).Value; got != 30 {
			t.Errorf("bar at 1/3 = %v, want 30", got)
		}
		if got := animation.Call(3.0); !got {
			t.Errorf("Call(3) complete = false")
		}
		if obj.Bar.(*animatorPyAnimatable).Value != 50 {
			t.Errorf("bar at completion = %v", obj.Bar)
		}
	})

	t.Run("Color blend", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		black, _ := txcolor.ParseColor("#000000")
		white, _ := txcolor.ParseColor("#ffffff")
		obj.Bar = black
		animation := NewSimpleAnimation(obj, "bar", 0.0, 2.0, black, white, white, linear)
		animation.Call(1.0)
		mid := obj.Bar.(txcolor.Color)
		if mid.R != 127 || mid.G != 127 || mid.B != 127 {
			t.Errorf("mid Color = %+v, want (127,127,127)", mid)
		}
		if got := animation.Call(2.0); !got || obj.Bar.(txcolor.Color).R != 255 {
			t.Errorf("final Color = %+v", obj.Bar)
		}
	})

	t.Run("Offset blend", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		start := txgeom.Offset{X: 0, Y: 0}
		end := txgeom.Offset{X: 10, Y: 20}
		obj.Bar = start
		animation := NewSimpleAnimation(obj, "bar", 0.0, 6.0, start, end, end, linear)
		animation.Call(3.0)
		if got := obj.Bar.(txgeom.Offset); got != (txgeom.Offset{X: 5, Y: 10}) {
			t.Errorf("mid Offset = %v, want (5,10)", got)
		}
		if got := animation.Call(6.0); !got || obj.Bar.(txgeom.Offset) != end {
			t.Errorf("final Offset = %v", obj.Bar)
		}
	})
}

func TestSimpleAnimationLevels(t *testing.T) {
	linear := func(x float64) float64 { return x }

	t.Run("none sets final", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, linear)
		if !animation.Call(1.0, txcontracts.AnimationLevelNone) {
			t.Errorf("Call with level none should complete")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
			t.Errorf("foo = %v, want 100", obj.Foo)
		}
	})

	t.Run("basic skips full animation", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, linear, SimpleAnimationOptions{Level: txcontracts.AnimationLevelFull})
		if !animation.Call(1.0, txcontracts.AnimationLevelBasic) {
			t.Errorf("full animation should complete under basic level")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
			t.Errorf("foo = %v, want 100", obj.Foo)
		}
	})

	t.Run("basic runs basic animation", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, linear, SimpleAnimationOptions{Level: txcontracts.AnimationLevelBasic})
		if animation.Call(5.0, txcontracts.AnimationLevelBasic) {
			t.Errorf("basic animation should not complete at half")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
			t.Errorf("foo = %v, want 50", obj.Foo)
		}
	})

	t.Run("empty level defaults to full", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, linear, SimpleAnimationOptions{Level: txcontracts.AnimationLevelBasic})
		if animation.Call(5.0, "") {
			t.Errorf("empty app level should behave as full and animate basic animation")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
			t.Errorf("foo = %v, want 50", obj.Foo)
		}
	})
}

func TestSimpleAnimationCallbackStopAndEquality(t *testing.T) {
	linear := func(x float64) float64 { return x }
	obj := newAnimatorAnimateTest()
	calls := 0
	animation := NewSimpleAnimation(obj, "foo", 0.0, 10.0, 0.0, 100.0, 100.0, linear, SimpleAnimationOptions{
		OnComplete: func() { calls++ },
		Level:      txcontracts.AnimationLevelBasic,
	})
	if animation.Level != txcontracts.AnimationLevelBasic {
		t.Errorf("Level = %v", animation.Level)
	}
	if animation.OnCompleteCallback() == nil {
		t.Errorf("OnCompleteCallback() = nil")
	}
	animation.InvokeCallback()
	if calls != 1 {
		t.Errorf("InvokeCallback calls = %d, want 1", calls)
	}

	// Stop(true) completes to EndValue and invokes callback.
	animation.Call(1.0)
	animation.Stop()
	if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
		t.Errorf("Stop() foo = %v, want 100", obj.Foo)
	}
	if calls != 2 {
		t.Errorf("after Stop() calls = %d, want 2", calls)
	}

	// Stop(false) leaves the attribute untouched but still invokes callback.
	obj.Foo = 42.0
	animation.Stop(false)
	if !txcss.StyleRuleValuesEqual(obj.Foo, 42.0) {
		t.Errorf("Stop(false) changed foo to %v", obj.Foo)
	}
	if calls != 3 {
		t.Errorf("after Stop(false) calls = %d, want 3", calls)
	}

	// A nil callback is safe.
	noCallback := NewSimpleAnimation(obj, "foo", 0.0, 1.0, 0.0, 1.0, 1.0, linear)
	noCallback.InvokeCallback()
	if noCallback.OnCompleteCallback() != nil {
		t.Errorf("OnCompleteCallback should be nil")
	}

	// Equality compares final value and duration.
	t.Run("equal", func(t *testing.T) {
		a := NewSimpleAnimation(newAnimatorAnimateTest(), "foo", 0.0, 10.0, 0.0, 100.0, 100.0, linear)
		b := NewSimpleAnimation(newAnimatorAnimateTest(), "foo", 5.0, 10.0, 20.0, 100.0, 100.0, linear)
		c := NewSimpleAnimation(newAnimatorAnimateTest(), "foo", 0.0, 5.0, 0.0, 100.0, 100.0, linear)
		d := NewSimpleAnimation(newAnimatorAnimateTest(), "foo", 0.0, 10.0, 0.0, 200.0, 200.0, linear)
		if !a.Equal(b) {
			t.Errorf("animations with same final value and duration should be equal")
		}
		if a.Equal(c) {
			t.Errorf("animations with different duration should not be equal")
		}
		if a.Equal(d) {
			t.Errorf("animations with different final value should not be equal")
		}
		if a.Equal("not an animation") {
			t.Errorf("animation should not equal a string")
		}
	})
}

func TestSimpleAnimationPanics(t *testing.T) {
	linear := func(x float64) float64 { return x }

	t.Run("bad start value", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 1.0, "abc", 10.0, 10.0, linear)
		animatorExpectPanic(t, "`start_value` must be float", func() { animation.Call(0.5) })
	})

	t.Run("bad end value", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0.0, 1.0, 10.0, "abc", "abc", linear)
		animatorExpectPanic(t, "`end_value` must be float", func() { animation.Call(0.5) })
	})

	t.Run("animatable start with non-animatable end", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "bar", 0.0, 1.0, animatorAnimatable{Value: 1}, 5.0, 5.0, linear)
		animatorExpectPanic(t, "end_value must be animatable", func() { animation.Call(0.5) })
	})
}

// ---------------------------------------------------------------------------
// Animator lifecycle and timing
// ---------------------------------------------------------------------------

func TestAnimatorConstruction(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := NewAnimator(app)
	if animator.App != app || animator.FramesPerSecond != 60 {
		t.Fatalf("unexpected fields: app=%v fps=%d", animator.App, animator.FramesPerSecond)
	}
	if animator.timer == nil || animator.timer.Name != "Animator" {
		t.Fatalf("timer = %v", animator.timer)
	}
	if want := 1.0 / 60.0; math.Abs(animator.timer.interval-want) > 1e-12 {
		t.Errorf("timer interval = %v, want %v", animator.timer.interval, want)
	}
	if animator.IsIdle() || animator.IsComplete() {
		t.Errorf("events should start unset")
	}

	custom := NewAnimator(app, 30)
	if custom.FramesPerSecond != 30 {
		t.Errorf("FramesPerSecond = %d, want 30", custom.FramesPerSecond)
	}
	if want := 1.0 / 30.0; math.Abs(custom.timer.interval-want) > 1e-12 {
		t.Errorf("timer interval = %v, want %v", custom.timer.interval, want)
	}

	animatorExpectPanic(t, "float division by zero", func() { NewAnimator(app, 0) })
}

func TestAnimatorStartAndStop(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := NewAnimator(app)
	animator.Start()
	if !animator.IsIdle() || !animator.IsComplete() {
		t.Errorf("events should be set after Start")
	}
	animator.Start() // idempotent
	animator.Stop()
	if !animator.IsIdle() || !animator.IsComplete() {
		t.Errorf("events should be set after Stop")
	}
	animator.Stop() // idempotent
	if animator.timer != nil {
		animator.timer.Wait()
	}

	// Nil receiver methods are safe.
	var nilAnimator *Animator
	nilAnimator.Start()
	nilAnimator.Stop()
	if !nilAnimator.IsIdle() || !nilAnimator.IsComplete() {
		t.Errorf("nil animator should be idle and complete")
	}
	nilAnimator.WaitForIdle()
	nilAnimator.WaitUntilComplete()
	if err := nilAnimator.WaitForIdleContext(context.Background()); err != nil {
		t.Errorf("nil WaitForIdleContext: %v", err)
	}
	if err := nilAnimator.WaitUntilCompleteContext(context.Background()); err != nil {
		t.Errorf("nil WaitUntilCompleteContext: %v", err)
	}
	if nilAnimator.IsBeingAnimated(newAnimatorAnimateTest(), "foo") {
		t.Errorf("nil animator should not be animating")
	}
	if err := nilAnimator.StopAnimation(newAnimatorAnimateTest(), "foo"); err != nil {
		t.Errorf("nil StopAnimation: %v", err)
	}
	nilAnimator.ForceStopAnimation(newAnimatorAnimateTest(), "foo")
	nilAnimator.Call()
}

func TestAnimatorFrameLifecycle(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)
	currentTime := 0.0
	animator.TimeFunc = func() float64 { return currentTime }
	obj := newAnimatorAnimateTest()

	if err := animator.Animate(obj, "foo", 100.0, txcss.WithAnimateDuration(10.0)); err != nil {
		t.Fatalf("Animate: %v", err)
	}
	if !animator.IsBeingAnimated(obj, "foo") {
		t.Errorf("IsBeingAnimated() = false")
	}
	if animator.IsIdle() || animator.IsComplete() {
		t.Errorf("events should be cleared by Animate")
	}

	animation, ok := animatorGetAnimation(t, animator, obj, "foo").(*SimpleAnimation)
	if !ok {
		t.Fatalf("expected *SimpleAnimation")
	}
	if animation.Obj != obj || animation.Attribute != "foo" || animation.StartTime != 0.0 ||
		animation.Duration != 10.0 || !txcss.StyleRuleValuesEqual(animation.StartValue, 0.0) ||
		!txcss.StyleRuleValuesEqual(animation.EndValue, 100.0) || !txcss.StyleRuleValuesEqual(animation.FinalValue, 100.0) ||
		animation.Level != txcontracts.AnimationLevelFull {
		t.Errorf("unexpected animation fields: %+v", animation)
	}
	if got, want := animation.Easing(0.25), txpycompat.Easing[txpycompat.DefaultEasing](0.25); got != want {
		t.Errorf("default easing(0.25) = %v, want %v", got, want)
	}

	// Frame at t=0.
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj.Foo, 0.0) {
		t.Errorf("foo at t=0 = %v, want 0", obj.Foo)
	}

	// Frame at t=5.
	currentTime = 5.0
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
		t.Errorf("foo at t=5 = %v, want 50", obj.Foo)
	}

	// A new animation in the middle of an existing one.
	if err := animator.Animate(obj, "foo", 200.0, txcss.WithAnimateDuration(1.0)); err != nil {
		t.Fatalf("re-Animate: %v", err)
	}
	if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
		t.Errorf("re-Animate changed foo immediately to %v", obj.Foo)
	}
	replacement, ok := animatorGetAnimation(t, animator, obj, "foo").(*SimpleAnimation)
	if !ok {
		t.Fatalf("expected *SimpleAnimation replacement")
	}
	if replacement.Duration != 1.0 || !txcss.StyleRuleValuesEqual(replacement.StartValue, 50.0) ||
		!txcss.StyleRuleValuesEqual(replacement.EndValue, 200.0) {
		t.Errorf("unexpected replacement: %+v", replacement)
	}

	currentTime = 6.0
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj.Foo, 200.0) {
		t.Errorf("foo at t=6 = %v, want 200", obj.Foo)
	}
	if animator.IsBeingAnimated(obj, "foo") {
		t.Errorf("animation should be removed after completion")
	}
	// The idle/complete events are set on the next frame with no animations.
	if animator.IsIdle() {
		t.Errorf("idle event should not be set until the next frame")
	}
	animator.Call()
	if !animator.IsIdle() || !animator.IsComplete() {
		t.Errorf("idle/complete events should be set after empty frame")
	}
	if animator.timer.active {
		t.Errorf("timer should be paused when no animations remain")
	}
}

func TestAnimatorMultipleAnimations(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)
	currentTime := 0.0
	animator.TimeFunc = func() float64 { return currentTime }
	obj1 := newAnimatorAnimateTest()
	obj2 := newAnimatorAnimateTest()

	if err := animator.Animate(obj1, "foo", 100.0, txcss.WithAnimateDuration(10.0)); err != nil {
		t.Fatalf("Animate obj1: %v", err)
	}
	if err := animator.Animate(obj2, "foo", 200.0, txcss.WithAnimateDuration(20.0)); err != nil {
		t.Fatalf("Animate obj2: %v", err)
	}
	if len(animator.animationOrder) != 2 {
		t.Fatalf("animationOrder len = %d, want 2", len(animator.animationOrder))
	}

	currentTime = 10.0
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj1.Foo, 100.0) {
		t.Errorf("obj1.Foo = %v, want 100", obj1.Foo)
	}
	if !txcss.StyleRuleValuesEqual(obj2.Foo, 100.0) {
		t.Errorf("obj2.Foo = %v, want 100", obj2.Foo)
	}
	if animator.IsBeingAnimated(obj1, "foo") {
		t.Errorf("obj1 animation should be complete")
	}
	if !animator.IsBeingAnimated(obj2, "foo") {
		t.Errorf("obj2 animation should still be running")
	}
	if len(animator.animationOrder) != 1 {
		t.Errorf("animationOrder len = %d, want 1", len(animator.animationOrder))
	}

	currentTime = 20.0
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj2.Foo, 200.0) {
		t.Errorf("obj2.Foo = %v, want 200", obj2.Foo)
	}
	animator.Call()
	if !animator.IsIdle() || !animator.IsComplete() {
		t.Errorf("animator should be idle and complete")
	}
}

func TestAnimatorTimingOptions(t *testing.T) {
	linear := func(x float64) float64 { return x }
	quadratic := func(x float64) float64 { return x * x }

	type step struct {
		at   float64
		want any
	}
	cases := []struct {
		name         string
		options      []txcss.AnimateOption
		wantDuration float64
		steps        []step
		wantFinal    any
	}{
		{
			name:         "duration default easing",
			options:      []txcss.AnimateOption{txcss.WithAnimateDuration(10.0)},
			wantDuration: 10.0,
			steps:        []step{{0.0, 0.0}, {5.0, 50.0}, {10.0, 100.0}},
			wantFinal:    100.0,
		},
		{
			name:         "linear easing name",
			options:      []txcss.AnimateOption{txcss.WithAnimateDuration(10.0), txcss.WithAnimateEasing("linear")},
			wantDuration: 10.0,
			steps:        []step{{2.5, 25.0}, {10.0, 100.0}},
		},
		{
			name:         "custom easing function",
			options:      []txcss.AnimateOption{txcss.WithAnimateDuration(10.0), txcss.WithAnimateEasing(quadratic)},
			wantDuration: 10.0,
			steps:        []step{{5.0, 25.0}},
		},
		{
			name:         "named easing function type",
			options:      []txcss.AnimateOption{txcss.WithAnimateDuration(10.0), txcss.WithAnimateEasing(linear)},
			wantDuration: 10.0,
			steps:        []step{{2.5, 25.0}},
		},
		{
			name:         "speed",
			options:      []txcss.AnimateOption{txcss.WithAnimateSpeed(50.0)},
			wantDuration: 2.0,
			steps:        []step{{1.0, 50.0}},
		},
		{
			name:         "speed zero defaults to 50",
			options:      []txcss.AnimateOption{txcss.WithAnimateSpeed(0.0)},
			wantDuration: 2.0,
			steps:        []step{{1.0, 50.0}},
		},
		{
			name:         "speed 25",
			options:      []txcss.AnimateOption{txcss.WithAnimateSpeed(25.0)},
			wantDuration: 4.0,
			steps:        []step{{2.0, 50.0}},
		},
		{
			name:         "final value nil",
			options:      []txcss.AnimateOption{txcss.WithAnimateDuration(10.0), txcss.WithAnimateFinalValue(nil)},
			wantDuration: 10.0,
			steps:        []step{{5.0, 50.0}, {10.0, nil}},
			wantFinal:    nil,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
			animator := newTestAnimator(app)
			currentTime := 0.0
			animator.TimeFunc = func() float64 { return currentTime }
			obj := newAnimatorAnimateTest()
			if err := animator.Animate(obj, "foo", 100.0, testCase.options...); err != nil {
				t.Fatalf("Animate: %v", err)
			}
			animation := animatorGetAnimation(t, animator, obj, "foo").(*SimpleAnimation)
			if animation.Duration != testCase.wantDuration {
				t.Errorf("Duration = %v, want %v", animation.Duration, testCase.wantDuration)
			}
			if testCase.wantFinal != nil || testCase.name == "final value nil" {
				if !txcss.StyleRuleValuesEqual(animation.FinalValue, testCase.wantFinal) {
					t.Errorf("FinalValue = %v, want %v", animation.FinalValue, testCase.wantFinal)
				}
			}
			for _, s := range testCase.steps {
				currentTime = s.at
				animator.Call()
				if !txcss.StyleRuleValuesEqual(obj.Foo, s.want) {
					t.Errorf("at t=%v: foo = %v, want %v", s.at, obj.Foo, s.want)
				}
			}
		})
	}
}

func TestAnimatorCallbacks(t *testing.T) {
	t.Run("not fired before duration", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(obj, "foo", 200.0, txcss.WithAnimateDuration(10.0), txcss.WithAnimateOnComplete(func() { calls++ })); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		currentTime = 9.0
		animator.Call()
		if calls != 0 || len(app.callLaters) != 0 {
			t.Errorf("callback fired early: calls=%d callLaters=%d", calls, len(app.callLaters))
		}
		if txcss.StyleRuleValuesEqual(obj.Foo, 200.0) {
			t.Errorf("foo reached final value before duration")
		}
	})

	t.Run("scheduled at duration", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(obj, "foo", 200.0, txcss.WithAnimateDuration(10.0), txcss.WithAnimateOnComplete(func() { calls++ })); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		currentTime = 10.0
		animator.Call()
		if calls != 0 {
			t.Errorf("callback should be scheduled, not invoked directly")
		}
		if len(app.callLaters) != 1 {
			t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
		}
		app.flushCallLaters()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})

	t.Run("replacing animation schedules old callback", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(obj, "foo", 100.0, txcss.WithAnimateDuration(10.0), txcss.WithAnimateOnComplete(func() { calls++ })); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		currentTime = 1.0
		animator.Call()
		if err := animator.Animate(obj, "foo", 300.0, txcss.WithAnimateDuration(1.0)); err != nil {
			t.Fatalf("re-Animate: %v", err)
		}
		if calls != 0 {
			t.Errorf("old callback invoked immediately")
		}
		if len(app.callLaters) != 1 {
			t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
		}
		app.flushCallLaters()
		if calls != 1 {
			t.Errorf("old callback calls = %d, want 1", calls)
		}
	})

	t.Run("start value equals target", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		obj := &animatorAnimateTest{Foo: 5.0}
		calls := 0
		if err := animator.Animate(obj, "foo", 5.0, txcss.WithAnimateDuration(1.0), txcss.WithAnimateOnComplete(func() { calls++ })); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") {
			t.Errorf("equal start/target should not register an animation")
		}
		if calls != 0 {
			t.Errorf("callback invoked before call_later flush")
		}
		if len(app.callLaters) != 1 {
			t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
		}
		app.flushCallLaters()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})

	t.Run("start value equals target without callback", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		obj := &animatorAnimateTest{Foo: 5.0}
		if err := animator.Animate(obj, "foo", 5.0, txcss.WithAnimateDuration(1.0)); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") || len(app.callLaters) != 0 {
			t.Errorf("unexpected animation state")
		}
	})
}

func TestAnimatorForceStop(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)
	obj := &animatorAnimateTest{Foo: 10.0}
	calls := 0
	if err := animator.Animate(
		obj, "foo", 200.0,
		txcss.WithAnimateDuration(10.0),
		txcss.WithAnimateFinalValue(nil),
		txcss.WithAnimateOnComplete(func() { calls++ }),
	); err != nil {
		t.Fatalf("Animate: %v", err)
	}
	if !animator.IsBeingAnimated(obj, "foo") || txcss.StyleRuleValuesEqual(obj.Foo, 200.0) {
		t.Fatalf("unexpected initial state")
	}
	animator.ForceStopAnimation(obj, "foo")
	if animator.IsBeingAnimated(obj, "foo") {
		t.Errorf("animation still registered after ForceStopAnimation")
	}
	// force_stop_animation sets end_value (not final_value).
	if !txcss.StyleRuleValuesEqual(obj.Foo, 200.0) {
		t.Errorf("foo = %v, want end_value 200", obj.Foo)
	}
	if calls != 0 {
		t.Errorf("callback should be scheduled via call_later")
	}
	if len(app.callLaters) != 1 {
		t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
	}
	app.flushCallLaters()
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}

	// Unknown attribute is a no-op.
	animator.ForceStopAnimation(obj, "foo")
	if len(app.callLaters) != 0 {
		t.Errorf("unknown ForceStopAnimation scheduled callbacks")
	}
}

func TestAnimatorStopAnimation(t *testing.T) {
	currentTime := 0.0
	newAnimator := func(t *testing.T) (*animatorTestApp, *Animator) {
		t.Helper()
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		animator.TimeFunc = func() float64 { return currentTime }
		return app, animator
	}

	t.Run("running complete false", func(t *testing.T) {
		currentTime = 0.0
		app, animator := newAnimator(t)
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(obj, "foo", 100.0, txcss.WithAnimateDuration(10.0), txcss.WithAnimateOnComplete(func() { calls++ })); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		animator.Call()
		if err := animator.StopAnimation(obj, "foo", false); err != nil {
			t.Fatalf("StopAnimation: %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") {
			t.Errorf("animation still registered")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 0.0) {
			t.Errorf("complete=false changed foo to %v", obj.Foo)
		}
		if len(app.callLaters) != 1 {
			t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
		}
		app.flushCallLaters()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})

	t.Run("running complete true", func(t *testing.T) {
		currentTime = 0.0
		app, animator := newAnimator(t)
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(obj, "foo", 100.0, txcss.WithAnimateDuration(10.0), txcss.WithAnimateOnComplete(func() { calls++ })); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		animator.Call()
		if err := animator.StopAnimation(obj, "foo"); err != nil {
			t.Fatalf("StopAnimation: %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") {
			t.Errorf("animation still registered")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
			t.Errorf("foo = %v, want 100", obj.Foo)
		}
		app.flushCallLaters()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})

	t.Run("scheduled complete false", func(t *testing.T) {
		app, animator := newAnimator(t)
		app.startTimers = true
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(
			obj, "foo", 100.0,
			txcss.WithAnimateDuration(5.0),
			txcss.WithAnimateDelay(1000.0),
			txcss.WithAnimateOnComplete(func() { calls++ }),
		); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		if len(app.timers) != 1 {
			t.Fatalf("timers = %d, want 1", len(app.timers))
		}
		timer := app.timers[0].timer
		if err := animator.StopAnimation(obj, "foo", false); err != nil {
			t.Fatalf("StopAnimation: %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") {
			t.Errorf("scheduled animation still registered")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 0.0) {
			t.Errorf("foo = %v, want unchanged 0", obj.Foo)
		}
		if len(app.callLaters) != 0 {
			t.Errorf("callback should not be scheduled when complete=false")
		}
		timer.mu.Lock()
		running := timer.running
		timer.mu.Unlock()
		if running {
			t.Errorf("timer still running after StopAnimation")
		}
		app.waitTimers()
	})

	t.Run("scheduled complete true", func(t *testing.T) {
		currentTime = 10.0
		app, animator := newAnimator(t)
		app.startTimers = true
		obj := newAnimatorAnimateTest()
		calls := 0
		if err := animator.Animate(
			obj, "foo", 100.0,
			txcss.WithAnimateDuration(5.0),
			txcss.WithAnimateDelay(1000.0),
			txcss.WithAnimateOnComplete(func() { calls++ }),
		); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		timer := app.timers[0].timer
		if err := animator.StopAnimation(obj, "foo"); err != nil {
			t.Fatalf("StopAnimation: %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") {
			t.Errorf("scheduled animation still registered")
		}
		if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
			t.Errorf("foo = %v, want 100", obj.Foo)
		}
		if len(app.callLaters) != 1 {
			t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
		}
		app.flushCallLaters()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
		timer.mu.Lock()
		running := timer.running
		timer.mu.Unlock()
		if running {
			t.Errorf("timer still running after StopAnimation")
		}
		app.waitTimers()
	})

	t.Run("unknown is no-op", func(t *testing.T) {
		_, animator := newAnimator(t)
		obj := newAnimatorAnimateTest()
		if err := animator.StopAnimation(obj, "foo"); err != nil {
			t.Errorf("StopAnimation unknown: %v", err)
		}
	})
}

func TestAnimatorDelayedAnimation(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)
	currentTime := 0.0
	animator.TimeFunc = func() float64 { return currentTime }
	obj := newAnimatorAnimateTest()
	calls := 0

	if err := animator.Animate(
		obj, "foo", 100.0,
		txcss.WithAnimateDuration(5.0),
		txcss.WithAnimateDelay(2.0),
		txcss.WithAnimateOnComplete(func() { calls++ }),
	); err != nil {
		t.Fatalf("Animate: %v", err)
	}
	if len(app.timers) != 1 {
		t.Fatalf("timers = %d, want 1", len(app.timers))
	}
	if app.timers[0].delay != 2.0 {
		t.Errorf("timer delay = %v, want 2", app.timers[0].delay)
	}
	if !animator.IsBeingAnimated(obj, "foo") {
		t.Errorf("scheduled animation should count as being animated")
	}
	if !animator.IsIdle() {
		t.Errorf("delayed animation should not clear idle event")
	}
	if animator.IsComplete() {
		t.Errorf("delayed animation should clear complete event")
	}
	key := makeAnimationKey(obj, "foo")
	animator.mu.Lock()
	_, scheduled := animator.scheduled[key]
	_, running := animator.animations[key]
	animator.mu.Unlock()
	if !scheduled || running {
		t.Errorf("expected scheduled=%v running=%v", scheduled, running)
	}

	// Fire the timer at t=2; the animation starts then.
	currentTime = 2.0
	app.fireTimers()
	animator.mu.Lock()
	_, scheduled = animator.scheduled[key]
	_, running = animator.animations[key]
	animator.mu.Unlock()
	if scheduled || !running {
		t.Errorf("after timer: expected scheduled=%v running=%v", scheduled, running)
	}
	if !txcss.StyleRuleValuesEqual(obj.Foo, 0.0) {
		t.Errorf("animation changed foo before first frame: %v", obj.Foo)
	}
	if animator.IsIdle() || animator.IsComplete() {
		t.Errorf("running animation should clear idle and complete events")
	}

	currentTime = 4.5
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj.Foo, 50.0) {
		t.Errorf("foo midway = %v, want 50", obj.Foo)
	}
	currentTime = 7.0
	animator.Call()
	if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
		t.Errorf("foo final = %v, want 100", obj.Foo)
	}
	if len(app.callLaters) != 1 {
		t.Fatalf("callLaters = %d, want 1", len(app.callLaters))
	}
	app.flushCallLaters()
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
	animator.Call()
	if !animator.IsIdle() || !animator.IsComplete() {
		t.Errorf("animator should be idle and complete")
	}
}

func TestAnimatorDelayedAnimationErrorHandling(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)
	obj := newAnimatorAnimateTest()
	// Both duration and speed missing: animateWithOptions schedules it, and the
	// timer callback reports the error to the app's exception handler.
	if err := animator.Animate(obj, "foo", 10.0, txcss.WithAnimateDelay(1.0)); err != nil {
		t.Fatalf("Animate should schedule without error: %v", err)
	}
	if len(app.timers) != 1 {
		t.Fatalf("timers = %d, want 1", len(app.timers))
	}
	app.fireTimers()
	if len(app.handled) != 1 {
		t.Fatalf("handled = %d, want 1", len(app.handled))
	}
	if !strings.Contains(app.handled[0].Error(), "duration OR a speed") {
		t.Errorf("handled error = %v", app.handled[0])
	}
	// The schedule only runs once.
	app.fireTimers()
	if len(app.handled) != 1 {
		t.Errorf("schedule ran more than once: handled = %d", len(app.handled))
	}
}

func TestAnimatorErrors(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)

	t.Run("duration and speed", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		err := animator.Animate(obj, "foo", 10.0, txcss.WithAnimateDuration(1.0), txcss.WithAnimateSpeed(1.0))
		if err == nil || !strings.Contains(err.Error(), "duration OR a speed") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("neither duration nor speed", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		err := animator.Animate(obj, "foo", 10.0)
		if err == nil || !strings.Contains(err.Error(), "duration OR a speed") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("unanimatable value", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		err := animator.Animate(obj, "foo", "nope", txcss.WithAnimateDuration(1.0))
		var animationErr *AnimationError
		if !errors.As(err, &animationErr) {
			t.Fatalf("err = %v (%T), want *AnimationError", err, err)
		}
		if !strings.Contains(err.Error(), "Don't know how to animate") {
			t.Errorf("err = %v", err)
		}
		if animator.IsBeingAnimated(obj, "foo") {
			t.Errorf("failed animation should not be registered")
		}
	})

	t.Run("missing attribute", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		err := animator.Animate(obj, "missing", 10.0, txcss.WithAnimateDuration(1.0))
		var attributeErr *txtexterrors.DOMAttributeError
		if !errors.As(err, &attributeErr) {
			t.Fatalf("err = %v (%T), want *DOMAttributeError", err, err)
		}
		if !strings.Contains(err.Error(), "Can't animate attribute 'missing'") ||
			!strings.Contains(err.Error(), "attribute does not exist") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("unknown easing", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		err := animator.Animate(obj, "foo", 10.0, txcss.WithAnimateDuration(1.0), txcss.WithAnimateEasing("no_such_easing"))
		if err == nil || !strings.Contains(err.Error(), "unknown easing") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("invalid easing type", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		err := animator.Animate(obj, "foo", 10.0, txcss.WithAnimateDuration(1.0), txcss.WithAnimateEasing(123))
		if err == nil || !strings.Contains(err.Error(), "easing must be") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("nil animator", func(t *testing.T) {
		var nilAnimator *Animator
		err := nilAnimator.Animate(newAnimatorAnimateTest(), "foo", 10.0, txcss.WithAnimateDuration(1.0))
		if err == nil || !strings.Contains(err.Error(), "animator is nil") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("record animation hook", func(t *testing.T) {
		recorded := []string{}
		records := newTestAnimator(app)
		records.RecordAnimation = func(attribute string) { recorded = append(recorded, attribute) }
		obj := newAnimatorAnimateTest()
		if err := records.Animate(obj, "foo", 10.0, txcss.WithAnimateDuration(1.0)); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		if len(recorded) != 1 || recorded[0] != "foo" {
			t.Errorf("recorded = %v", recorded)
		}
	})
}

// ---------------------------------------------------------------------------
// BoundAnimator and attribute access
// ---------------------------------------------------------------------------

func TestAnimatorBind(t *testing.T) {
	t.Run("numeric attribute", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		obj := newAnimatorAnimateTest()
		binding := animator.Bind(obj)
		if binding.Animator() != animator || binding.Object() != obj {
			t.Errorf("binding accessors unexpected")
		}
		if err := binding.Call("foo", 100.0, txcss.WithAnimateDuration(10)); err != nil {
			t.Fatalf("Call: %v", err)
		}
		animation := animatorGetAnimation(t, animator, obj, "foo").(*SimpleAnimation)
		if animation.Duration != 10 || !txcss.StyleRuleValuesEqual(animation.StartValue, 0.0) ||
			!txcss.StyleRuleValuesEqual(animation.EndValue, 100.0) {
			t.Errorf("animation fields = %+v", animation)
		}
	})

	t.Run("color parsed from string", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		black, _ := txcolor.ParseColor("#000000")
		obj := &animatorAnimateTest{Col: black}
		binding := animator.Bind(obj)
		if err := binding.Call("col", "#ffffff", txcss.WithAnimateDuration(1.0), txcss.WithAnimateEasing("linear")); err != nil {
			t.Fatalf("Call: %v", err)
		}
		animation := animatorGetAnimation(t, animator, obj, "col").(*SimpleAnimation)
		if animation.EndValue.(txcolor.Color).R != 255 {
			t.Errorf("parsed end value = %#v", animation.EndValue)
		}
		currentTime = 0.5
		animator.Call()
		if got := obj.Col.R; got != 127 {
			t.Errorf("Col.R at half = %d, want 127", got)
		}
		currentTime = 1.0
		animator.Call()
		if got := obj.Col; got.R != 255 || got.G != 255 || got.B != 255 {
			t.Errorf("Col final = %+v", got)
		}
	})

	t.Run("parse failure", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		black, _ := txcolor.ParseColor("#000000")
		obj := &animatorAnimateTest{Col: black}
		binding := animator.Bind(obj)
		err := binding.Call("col", "not-a-color", txcss.WithAnimateDuration(1.0))
		if err == nil {
			t.Fatalf("expected parse error")
		}
		if animator.IsBeingAnimated(obj, "col") {
			t.Errorf("failed parse registered animation")
		}
	})

	t.Run("missing attribute", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		obj := newAnimatorAnimateTest()
		binding := animator.Bind(obj)
		err := binding.AnimateChecked("missing", 1.0, txcss.DefaultAnimateOptions())
		var attributeErr *txtexterrors.DOMAttributeError
		if !errors.As(err, &attributeErr) {
			t.Errorf("err = %v, want *DOMAttributeError", err)
		}
		animatorExpectPanic(t, "attribute does not exist", func() {
			binding.Animate("missing", 1.0, txcss.DefaultAnimateOptions())
		})
	})

	t.Run("nil binding", func(t *testing.T) {
		var binding *AnimatorBinding
		if binding.Animator() != nil || binding.Object() != nil {
			t.Errorf("nil binding accessors should be nil")
		}
		if err := binding.AnimateChecked("foo", 1.0, txcss.DefaultAnimateOptions()); err == nil {
			t.Errorf("nil binding AnimateChecked should error")
		}
		if err := binding.Call("foo", 1.0); err == nil {
			t.Errorf("nil binding Call should error")
		}
	})

	t.Run("compiles against BoundAnimator interface", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		binding := newTestAnimator(app).Bind(newAnimatorAnimateTest())
		if binding == nil {
			t.Errorf("binding should not be nil")
		}
		var _ txcss.BoundAnimator = binding
	})
}

func TestAnimatorAttributeAccess(t *testing.T) {
	t.Run("go names", func(t *testing.T) {
		cases := map[string]string{
			"foo":                 "Foo",
			"foo_bar":             "FooBar",
			"_foo_bar":            "FooBar",
			"window_virtual_size": "WindowVirtualSize",
			"WindowVirtualSize":   "WindowVirtualSize",
			"":                    "",
			"_":                   "",
		}
		for input, want := range cases {
			if got := animatorGoName(input); got != want {
				t.Errorf("animatorGoName(%q) = %q, want %q", input, got, want)
			}
		}
	})

	t.Run("struct fields and snake case", func(t *testing.T) {
		obj := &animatorAnimateTest{Foo: 1.0, MyValue: 2.0}
		if value, err := animatorGetAttribute(obj, "foo"); err != nil || !txcss.StyleRuleValuesEqual(value, 1.0) {
			t.Errorf("get foo = %v, %v", value, err)
		}
		if value, err := animatorGetAttribute(obj, "my_value"); err != nil || !txcss.StyleRuleValuesEqual(value, 2.0) {
			t.Errorf("get my_value = %v, %v", value, err)
		}
		if err := animatorSetAttribute(obj, "my_value", 3.5); err != nil {
			t.Errorf("set my_value: %v", err)
		}
		if obj.MyValue != 3.5 {
			t.Errorf("MyValue = %v, want 3.5", obj.MyValue)
		}
		if !animatorHasAttribute(obj, "foo") || animatorHasAttribute(obj, "missing") {
			t.Errorf("animatorHasAttribute unexpected")
		}
		// Case-insensitive fallback.
		if value, err := animatorGetAttribute(obj, "FOO"); err != nil || !txcss.StyleRuleValuesEqual(value, 1.0) {
			t.Errorf("get FOO = %v, %v", value, err)
		}
	})

	t.Run("getter and setter methods", func(t *testing.T) {
		obj := &animatorMethodObject{value: 2.0}
		value, err := animatorGetAttribute(obj, "value")
		if err != nil || !txcss.StyleRuleValuesEqual(value, 2.0) {
			t.Errorf("get value = %v, %v", value, err)
		}
		if !animatorHasAttribute(obj, "value") {
			t.Errorf("has value = false")
		}
		if err := animatorSetAttribute(obj, "value", 5.0); err != nil {
			t.Errorf("set value: %v", err)
		}
		if obj.value != 5.0 {
			t.Errorf("value = %v, want 5", obj.value)
		}
	})

	t.Run("animated attribute host", func(t *testing.T) {
		obj := &animatorHostObject{values: map[string]any{"alpha": 1.0}}
		value, err := animatorGetAttribute(obj, "alpha")
		if err != nil || !txcss.StyleRuleValuesEqual(value, 1.0) {
			t.Errorf("get alpha = %v, %v", value, err)
		}
		if !animatorHasAttribute(obj, "alpha") || animatorHasAttribute(obj, "beta") {
			t.Errorf("has attribute unexpected")
		}
		if err := animatorSetAttribute(obj, "alpha", 4.0); err != nil {
			t.Errorf("set alpha: %v", err)
		}
		if obj.values["alpha"] != 4.0 {
			t.Errorf("alpha = %v, want 4", obj.values["alpha"])
		}
		if _, err := animatorGetAttribute(obj, "beta"); err == nil {
			t.Errorf("missing host attribute should error")
		}
		if err := animatorSetAttribute(obj, "beta", 2.0); err != nil {
			t.Errorf("set new host attribute: %v", err)
		}
	})

	t.Run("reactive field", func(t *testing.T) {
		obj, reactive := newAnimatorReactiveObject(t, 0)
		value, err := animatorGetAttribute(obj, "count")
		if err != nil || !txcss.StyleRuleValuesEqual(value, 0) {
			t.Errorf("get count = %v, %v", value, err)
		}
		if err := animatorSetAttribute(obj, "count", 5.0); err != nil {
			t.Errorf("set count: %v", err)
		}
		if reactive.Get() != 5 {
			t.Errorf("reactive = %d, want 5", reactive.Get())
		}
		if !animatorHasAttribute(obj, "count") {
			t.Errorf("has count = false")
		}
	})

	t.Run("reactive field animation", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		obj, reactive := newAnimatorReactiveObject(t, 0)
		if err := animator.Animate(obj, "count", 10.0, txcss.WithAnimateDuration(2.0), txcss.WithAnimateEasing("linear")); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		currentTime = 1.0
		animator.Call()
		if reactive.Get() != 5 {
			t.Errorf("reactive at half = %d, want 5", reactive.Get())
		}
		currentTime = 2.0
		animator.Call()
		if reactive.Get() != 10 {
			t.Errorf("reactive final = %d, want 10", reactive.Get())
		}
	})

	t.Run("unsettable field", func(t *testing.T) {
		type readOnly struct{ unexported float64 }
		obj := &readOnly{unexported: 1}
		if _, err := animatorGetAttribute(obj, "unexported"); err == nil {
			t.Errorf("unexported field should not be readable")
		}
		if err := animatorSetAttribute(obj, "unexported", 2.0); err == nil {
			t.Errorf("unexported field should not be settable")
		}
	})

	t.Run("nil and non-struct", func(t *testing.T) {
		if _, err := animatorGetAttribute(nil, "foo"); err == nil {
			t.Errorf("nil object get should error")
		}
		if err := animatorSetAttribute(nil, "foo", 1); err == nil {
			t.Errorf("nil object set should error")
		}
		if animatorHasAttribute(nil, "foo") {
			t.Errorf("nil object has attribute")
		}
		obj := 42
		if _, err := animatorGetAttribute(obj, "foo"); err == nil {
			t.Errorf("int get should error")
		}
		if err := animatorSetAttribute(obj, "foo", 1); err == nil {
			t.Errorf("int set should error")
		}
	})
}

func TestAnimatorStylesIntegration(t *testing.T) {
	newWidget := func() *animatorTestWidget {
		return &animatorTestWidget{outer: txgeom.Size{Width: 10, Height: 10}, appSize: txgeom.Size{Width: 100, Height: 50}}
	}

	t.Run("animate scalar style with TextualAnimation", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		widget := newWidget()
		styles := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
		styles.SetRule("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth})

		calls := 0
		if err := animator.Animate(
			styles, "width", 20.0,
			txcss.WithAnimateDuration(10.0),
			txcss.WithAnimateOnComplete(func() { calls++ }),
		); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		animation, ok := animatorGetAnimation(t, animator, styles, "width").(*txcss.ScalarAnimation)
		if !ok {
			t.Fatalf("expected *ScalarAnimation")
		}
		if animation.Duration != 10.0 || animation.Attribute != "width" {
			t.Errorf("unexpected animation: %+v", animation)
		}
		if width := styles.Width(); width == nil || width.Value != 10 {
			t.Fatalf("initial width = %v", width)
		}

		animator.Call()
		if width := styles.Width(); width == nil || width.Value != 10 {
			t.Errorf("width at t=0 = %v", width)
		}
		currentTime = 5.0
		animator.Call()
		if width := styles.Width(); width == nil || width.Value != 15 {
			t.Errorf("width at half = %v, want 15", width)
		}
		if calls != 0 || len(widget.callLaterCalls) != 0 {
			t.Errorf("callback fired early")
		}
		currentTime = 10.0
		animator.Call()
		if width := styles.Width(); width == nil || width.Value != 20 {
			t.Errorf("width final = %v, want 20", width)
		}
		if animator.IsBeingAnimated(styles, "width") {
			t.Errorf("animation still active after completion")
		}
		if len(widget.callLaterCalls) != 1 {
			t.Fatalf("widget.CallLater calls = %d, want 1", len(widget.callLaterCalls))
		}
		if calls != 0 {
			t.Errorf("callback invoked before widget.CallLater ran")
		}
		widget.callLaterCalls[0]()
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})

	t.Run("scalar offset style with speed", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		widget := newWidget()
		styles := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
		styles.SetRule("offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 0, Y: 0}))
		if err := animator.Animate(styles, "offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 30, Y: 40}), txcss.WithAnimateSpeed(5.0)); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		animation, ok := animatorGetAnimation(t, animator, styles, "offset").(*txcss.ScalarAnimation)
		if !ok {
			t.Fatalf("expected *ScalarAnimation")
		}
		// distance between (0,0) and (30,40) is 50, so duration = 50 / 5 = 10.
		if animation.Duration != 10.0 {
			t.Errorf("Duration = %v, want 10", animation.Duration)
		}
		if start, ok := animation.Start.(txgeom.Offset); !ok || start != (txgeom.Offset{X: 0, Y: 0}) {
			t.Errorf("Start = %v", animation.Start)
		}
		if destination, ok := animation.Destination.(txgeom.Offset); !ok || destination != (txgeom.Offset{X: 30, Y: 40}) {
			t.Errorf("Destination = %v", animation.Destination)
		}
		animator.ForceStopAnimation(styles, "offset")
		offset := styles.Offset()
		if offset.X.Value != 30 || offset.Y.Value != 40 {
			t.Errorf("offset after force stop = %v, want (30,40)", offset)
		}
	})

	t.Run("scalar style speed requires offset", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		widget := newWidget()
		styles := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
		styles.SetRule("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth})
		err := animator.Animate(styles, "width", 20.0, txcss.WithAnimateSpeed(2.0))
		if err == nil || !strings.Contains(err.Error(), "get_distance_to") {
			t.Errorf("err = %v", err)
		}
		if animator.IsBeingAnimated(styles, "width") {
			t.Errorf("failed animation registered")
		}
	})

	t.Run("non-scalar style uses SimpleAnimation", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		widget := newWidget()
		styles := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
		if err := animator.Animate(styles, "opacity", 0.5, txcss.WithAnimateDuration(10.0), txcss.WithAnimateEasing("linear")); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		animation, ok := animatorGetAnimation(t, animator, styles, "opacity").(*SimpleAnimation)
		if !ok {
			t.Fatalf("expected *SimpleAnimation")
		}
		if !txcss.StyleRuleValuesEqual(animation.StartValue, 1.0) || !txcss.StyleRuleValuesEqual(animation.EndValue, 0.5) {
			t.Errorf("animation values = %+v", animation)
		}
		currentTime = 5.0
		animator.Call()
		if got := styles.Opacity(); math.Abs(got-0.75) > 1e-9 {
			t.Errorf("opacity at half = %v, want 0.75", got)
		}
		currentTime = 10.0
		animator.Call()
		if got := styles.Opacity(); math.Abs(got-0.5) > 1e-9 {
			t.Errorf("opacity final = %v, want 0.5", got)
		}
	})

	t.Run("styles get and set helpers", func(t *testing.T) {
		widget := newWidget()
		styles := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
		styles.SetRule("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth})
		value, err := animatorGetAttribute(styles, "width")
		if err != nil {
			t.Fatalf("get width: %v", err)
		}
		if scalar, ok := value.(txcssscalar.Scalar); !ok || scalar.Value != 10 {
			t.Errorf("get width = %#v", value)
		}
		if err := animatorSetAttribute(styles, "width", 25.0); err != nil {
			t.Fatalf("set width: %v", err)
		}
		if width := styles.Width(); width == nil || width.Value != 25 {
			t.Errorf("width after set = %v", width)
		}
		if !animatorHasAttribute(styles, "width") || animatorHasAttribute(styles, "not_a_property") {
			t.Errorf("animatorHasAttribute on styles unexpected")
		}
		if _, err := animatorGetAttribute(styles, "not_a_property"); err == nil {
			t.Errorf("unknown style property should error")
		}
	})

	t.Run("styles node required for scalar animation", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		styles := txcss.NewRenderStyles(nil, txcss.NewStyles(), txcss.NewStyles())
		styles.SetRule("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth})
		// Node is nil: TextualAnimation returns (nil, nil) and the animator falls
		// back to SimpleAnimation, which cannot animate a Scalar.
		err := animator.Animate(styles, "width", txcssscalar.Scalar{Value: 20, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, txcss.WithAnimateDuration(1.0))
		if err == nil || !strings.Contains(err.Error(), "Don't know how to animate") {
			t.Errorf("err = %v", err)
		}
	})
}

func TestAnimatorTextualAnimationProvider(t *testing.T) {
	t.Run("provider animation used", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		currentTime := 0.0
		animator.TimeFunc = func() float64 { return currentTime }
		obj := &animatorProviderObject{Value: 5.0}
		if err := animator.Animate(obj, "value", 100.0, txcss.WithAnimateDuration(1.0)); err != nil {
			t.Fatalf("Animate: %v", err)
		}
		if !obj.called {
			t.Errorf("provider was not called")
		}
		if !txcss.StyleRuleValuesEqual(obj.startVal, 5.0) || !txcss.StyleRuleValuesEqual(obj.endVal, 100.0) {
			t.Errorf("provider args = (%v, %v)", obj.startVal, obj.endVal)
		}
		animation := animatorGetAnimation(t, animator, obj, "value")
		if _, ok := animation.(*SimpleAnimation); !ok {
			t.Fatalf("expected provider animation *SimpleAnimation, got %T", animation)
		}
		currentTime = 0.5
		animator.Call()
		if !txcss.StyleRuleValuesEqual(obj.Value, 50.0) {
			t.Errorf("provider value at half = %v, want 50", obj.Value)
		}
		currentTime = 1.0
		animator.Call()
		if !txcss.StyleRuleValuesEqual(obj.Value, 100.0) {
			t.Errorf("provider value final = %v, want 100", obj.Value)
		}
	})

	t.Run("provider error", func(t *testing.T) {
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		obj := &animatorProviderErrorObject{Value: 5.0}
		err := animator.Animate(obj, "value", 100.0, txcss.WithAnimateDuration(1.0))
		if err == nil || !strings.Contains(err.Error(), "provider failed") {
			t.Errorf("err = %v", err)
		}
		if animator.IsBeingAnimated(obj, "value") {
			t.Errorf("failed provider registered animation")
		}
	})
}

func TestAnimatorStylesheetAdapter(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := newTestAnimator(app)
	widget := &animatorTestWidget{outer: txgeom.Size{Width: 10, Height: 10}, appSize: txgeom.Size{Width: 100, Height: 50}}
	// StylesheetAnimator operates on *Styles (StylesBase) with a node attached.
	styles := txcss.NewStyles(txcss.WithStylesNode(widget))
	styles.SetRule("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth})

	adapter := animator.StylesheetAnimator()
	if adapter == nil {
		t.Fatalf("StylesheetAnimator() = nil")
	}
	if adapter.IsBeingAnimated(styles, "width") {
		t.Errorf("nothing should be animated yet")
	}
	adapter.Animate(styles, "width", 20.0, txcss.WithAnimateDuration(5.0))
	if !adapter.IsBeingAnimated(styles, "width") || !animator.IsBeingAnimated(styles, "width") {
		t.Errorf("adapter animation not registered")
	}
	animator.ForceStopAnimation(styles, "width")
	if adapter.IsBeingAnimated(styles, "width") {
		t.Errorf("animation still active after force stop")
	}

	// Errors panic, mirroring Python exceptions raised by Animator.animate.
	animatorExpectPanic(t, "attribute does not exist", func() {
		adapter.Animate(styles, "missing", 1.0, txcss.WithAnimateDuration(1.0))
	})

	// BindStyleAnimator returns a BoundAnimator for a RenderStyles object.
	renderStyles := txcss.NewRenderStyles(widget, txcss.NewStyles(), txcss.NewStyles())
	renderStyles.SetRule("width", txcssscalar.Scalar{Value: 10, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth})
	bound := animator.BindStyleAnimator(renderStyles)
	if bound == nil {
		t.Fatalf("BindStyleAnimator() = nil")
	}
	options := txcss.DefaultAnimateOptions()
	txcss.WithAnimateDuration(5.0)(&options)
	bound.Animate("width", 30.0, options)
	if !animator.IsBeingAnimated(renderStyles, "width") {
		t.Errorf("bound style animation not registered")
	}
	animator.ForceStopAnimation(renderStyles, "width")

	// Nil adapters are safe.
	var nilAdapter *StylesheetAnimatorAdapter
	if nilAdapter.IsBeingAnimated(styles, "width") {
		t.Errorf("nil adapter animating")
	}
	nilAdapter.Animate(styles, "width", 1.0)
	var nilAnimator *Animator
	nilAdapter = nilAnimator.StylesheetAnimator().(*StylesheetAnimatorAdapter)
	if nilAdapter.IsBeingAnimated(styles, "width") {
		t.Errorf("adapter for nil animator animating")
	}
	nilAdapter.Animate(styles, "width", 1.0)
}

// ---------------------------------------------------------------------------
// Events, waiting and real timer integration
// ---------------------------------------------------------------------------

func TestAnimatorEvent(t *testing.T) {
	event := newAnimatorEvent(false)
	if event.IsSet() {
		t.Fatalf("new event should be unset")
	}
	event.Set()
	if !event.IsSet() {
		t.Fatalf("event should be set")
	}
	event.Set() // idempotent
	event.Wait()
	if err := event.WaitContext(context.Background()); err != nil {
		t.Errorf("WaitContext on set event: %v", err)
	}
	event.Clear()
	if event.IsSet() {
		t.Fatalf("event should be cleared")
	}

	// Waiting wakes when Set is called.
	result := make(chan error, 1)
	go func() { result <- event.WaitContext(context.Background()) }()
	select {
	case err := <-result:
		t.Fatalf("WaitContext returned early: %v", err)
	case <-time.After(10 * time.Millisecond):
	}
	event.Set()
	select {
	case err := <-result:
		if err != nil {
			t.Errorf("WaitContext after Set: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("WaitContext did not wake up")
	}

	// Wait() also wakes on Set.
	event.Clear()
	woken := make(chan struct{})
	go func() {
		event.Wait()
		close(woken)
	}()
	time.Sleep(5 * time.Millisecond)
	event.Set()
	select {
	case <-woken:
	case <-time.After(time.Second):
		t.Fatalf("Wait did not wake up")
	}

	// Context cancellation returns the context error.
	event.Clear()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := event.WaitContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("WaitContext error = %v, want DeadlineExceeded", err)
	}
}

func TestAnimatorEventWaitContextNil(t *testing.T) {
	event := newAnimatorEvent(true)
	if err := event.WaitContext(nil); err != nil { //nolint:staticcheck // intentionally exercises nil-context handling.
		t.Errorf("WaitContext(nil) on set event = %v", err)
	}
}

func TestAnimatorWaitTimeouts(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := NewAnimator(app) // events start unset
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := animator.WaitForIdleContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("WaitForIdleContext error = %v, want DeadlineExceeded", err)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel2()
	if err := animator.WaitUntilCompleteContext(ctx2); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("WaitUntilCompleteContext error = %v, want DeadlineExceeded", err)
	}
}

func TestAnimatorRealTimerIntegration(t *testing.T) {
	app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
	animator := NewAnimator(app, 200)
	animator.Start()
	defer animator.Stop()
	obj := newAnimatorAnimateTest()
	if err := animator.Animate(obj, "foo", 100.0, txcss.WithAnimateDuration(0.05), txcss.WithAnimateEasing("linear")); err != nil {
		t.Fatalf("Animate: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := animator.WaitForIdleContext(ctx); err != nil {
		t.Fatalf("WaitForIdleContext: %v", err)
	}
	if err := animator.WaitUntilCompleteContext(ctx); err != nil {
		t.Fatalf("WaitUntilCompleteContext: %v", err)
	}
	if !txcss.StyleRuleValuesEqual(obj.Foo, 100.0) {
		t.Errorf("foo final = %v, want 100", obj.Foo)
	}
	if !animator.IsIdle() || !animator.IsComplete() {
		t.Errorf("animator should be idle and complete")
	}
	animator.Stop()
	if animator.timer != nil {
		animator.timer.Wait()
	}
}

// ---------------------------------------------------------------------------
// Helper-level tests
// ---------------------------------------------------------------------------

func TestAnimatorValueHelpers(t *testing.T) {
	t.Run("animatorNumber", func(t *testing.T) {
		numbers := []any{1, int8(2), int16(3), int32(4), int64(5), uint(6), uint8(7), uint16(8), uint32(9), uint64(10), uintptr(11), float32(12), float64(13)}
		for _, value := range numbers {
			if _, ok := animatorNumber(value); !ok {
				t.Errorf("animatorNumber(%T) not ok", value)
			}
		}
		type namedFloat float64
		if got, ok := animatorNumber(namedFloat(2.5)); !ok || got != 2.5 {
			t.Errorf("named float = %v, %v", got, ok)
		}
		if _, ok := animatorNumber("x"); ok {
			t.Errorf("string should not be a number")
		}
		if _, ok := animatorNumber(nil); ok {
			t.Errorf("nil should not be a number")
		}
		if animatorIsNumber("x") || !animatorIsNumber(1.0) {
			t.Errorf("animatorIsNumber unexpected")
		}
	})

	t.Run("blend helpers", func(t *testing.T) {
		black, _ := txcolor.ParseColor("#000000")
		white, _ := txcolor.ParseColor("#ffffff")
		mid, ok := animatorBlend(black, white, 0.5)
		if !ok || mid.(txcolor.Color).R != 127 {
			t.Errorf("blend Color = %v, %v", mid, ok)
		}
		startOffset := txgeom.Offset{X: 0, Y: 0}
		endOffset := txgeom.Offset{X: 10, Y: 0}
		midOffset, ok := animatorBlend(startOffset, endOffset, 0.5)
		if !ok || midOffset.(txgeom.Offset) != (txgeom.Offset{X: 5, Y: 0}) {
			t.Errorf("blend Offset = %v, %v", midOffset, ok)
		}
		if _, ok := animatorBlend("a", "b", 0.5); ok {
			t.Errorf("strings should not blend")
		}
		if !animatorIsAnimatable(black) || !animatorIsAnimatable(startOffset) || animatorIsAnimatable("a") {
			t.Errorf("animatorIsAnimatable unexpected")
		}
		if !animatorIsAnimatable(animatorAnimatable{}) || !animatorIsAnimatable(&animatorPyAnimatable{}) {
			t.Errorf("custom animatables not detected")
		}
	})

	t.Run("distance", func(t *testing.T) {
		distance, ok := animatorGetDistanceTo(txgeom.Offset{X: 3, Y: 4}, txgeom.Offset{})
		if !ok || distance != 5 {
			t.Errorf("distance = %v, %v, want 5", distance, ok)
		}
		if _, ok := animatorGetDistanceTo("x", "y"); ok {
			t.Errorf("string should have no distance")
		}
		if _, ok := animatorGetDistanceTo(nil, nil); ok {
			t.Errorf("nil should have no distance")
		}
	})

	t.Run("parse value", func(t *testing.T) {
		black, _ := txcolor.ParseColor("#000000")
		parsed, err := animatorParseValue(black, "#ffffff")
		if err != nil || parsed.(txcolor.Color).R != 255 {
			t.Errorf("parse color = %v, %v", parsed, err)
		}
		if _, err = animatorParseValue(black, "not-a-color"); err == nil {
			t.Errorf("invalid color should error")
		}
		scalar, err := animatorParseValue(txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}, "20")
		if err != nil || scalar.(txcssscalar.Scalar).Value != 20 {
			t.Errorf("parse scalar = %v, %v", scalar, err)
		}
		if value, err := animatorParseValue(1.0, "hello"); err != nil || value != "hello" {
			t.Errorf("non-parsable pass-through = %v, %v", value, err)
		}
		if value, err := animatorParseValue(1.0, 5.0); err != nil || !txcss.StyleRuleValuesEqual(value, 5.0) {
			t.Errorf("non-string value = %v, %v", value, err)
		}
	})

	t.Run("easing resolution", func(t *testing.T) {
		fn, err := animatorResolveEasing(nil)
		if err != nil || fn(0.5) != txpycompat.Easing[txpycompat.DefaultEasing](0.5) {
			t.Errorf("nil easing = %v, %v", fn, err)
		}
		fn, err = animatorResolveEasing("linear")
		if err != nil || fn(0.25) != 0.25 {
			t.Errorf("linear easing = %v, %v", fn, err)
		}
		custom := func(x float64) float64 { return x * x }
		fn, err = animatorResolveEasing(custom)
		if err != nil || fn(0.5) != 0.25 {
			t.Errorf("custom easing = %v, %v", fn, err)
		}
		if _, err := animatorResolveEasing("nope"); err == nil {
			t.Errorf("unknown easing should error")
		}
		if _, err := animatorResolveEasing(42); err == nil {
			t.Errorf("invalid easing should error")
		}
	})

	t.Run("convert value", func(t *testing.T) {
		intValue, err := animatorConvertValue(5.7, reflect.TypeOf(int(0)))
		if err != nil || intValue.Interface().(int) != 5 {
			t.Errorf("float->int = %v, %v", intValue, err)
		}
		pointerValue, err := animatorConvertValue(3.0, reflect.TypeOf((*float64)(nil)))
		if err != nil || pointerValue.Interface().(*float64) == nil || *pointerValue.Interface().(*float64) != 3.0 {
			t.Errorf("float->*float = %v, %v", pointerValue, err)
		}
		three := 4.0
		valueValue, err := animatorConvertValue(&three, reflect.TypeOf(float64(0)))
		if err != nil || valueValue.Interface().(float64) != 4.0 {
			t.Errorf("*float->float = %v, %v", valueValue, err)
		}
		nilValue, err := animatorConvertValue(nil, reflect.TypeOf((*float64)(nil)))
		if err != nil || !nilValue.IsNil() {
			t.Errorf("nil->*float = %v, %v", nilValue, err)
		}
		if _, err := animatorConvertValue(nil, reflect.TypeOf(0)); err == nil {
			t.Errorf("nil->int should error")
		}
		if _, err := animatorConvertValue("x", reflect.TypeOf(0)); err == nil {
			t.Errorf("string->int should error")
		}
	})

	t.Run("animation levels", func(t *testing.T) {
		for _, level := range []txcontracts.AnimationLevel{txcontracts.AnimationLevelNone, txcontracts.AnimationLevelBasic, txcontracts.AnimationLevelFull} {
			if got := normalizeAnimationLevel(level); got != level {
				t.Errorf("normalizeAnimationLevel(%q) = %q", level, got)
			}
		}
		if got := normalizeAnimationLevel("invalid"); got != getTextualAnimations() {
			t.Errorf("invalid level = %q, want %q", got, getTextualAnimations())
		}
		app := newAnimatorTestApp(txcontracts.AnimationLevelBasic)
		if got := animatorAppAnimationLevel(app); got != txcontracts.AnimationLevelBasic {
			t.Errorf("app level = %q", got)
		}
		if got := animatorAppAnimationLevel(nil); got != getTextualAnimations() {
			t.Errorf("nil app level = %q", got)
		}
		invalid := newAnimatorTestApp("bogus")
		if got := animatorAppAnimationLevel(invalid); got != getTextualAnimations() {
			t.Errorf("invalid app level = %q", got)
		}
	})

	t.Run("call later and app helpers", func(t *testing.T) {
		calls := 0
		callback := func() { calls++ }
		animatorCallLater(nil, callback)
		if calls != 1 {
			t.Errorf("nil app call_later should invoke directly")
		}
		animatorCallLater(nil, nil) // nil callback safe
		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animatorCallLater(app, callback)
		if calls != 1 || len(app.callLaters) != 1 {
			t.Errorf("app call_later scheduling unexpected: calls=%d len=%d", calls, len(app.callLaters))
		}
		app.flushCallLaters()
		if calls != 2 {
			t.Errorf("calls after flush = %d, want 2", calls)
		}
		// A non-AnimatorApp object with a CallLater method.
		recorded := 0
		legacy := &animatorLegacyApp{onCallLater: func() { recorded++ }}
		animatorCallLater(legacy, callback)
		if recorded != 1 || calls != 2 {
			t.Errorf("legacy call_later: recorded=%d calls=%d", recorded, calls)
		}
		animatorHandleException(nil, errors.New("ignored"))
		animatorHandleException(app, nil)
		if len(app.handled) != 0 {
			t.Errorf("nil errors should not be handled")
		}
		animatorHandleException(app, errors.New("boom"))
		if len(app.handled) != 1 {
			t.Errorf("handled = %d, want 1", len(app.handled))
		}
	})
}

// animatorLegacyApp has CallLater with a concrete func() parameter rather than
// any, exercising the reflection fallback in animatorCallLater.
type animatorLegacyApp struct {
	onCallLater func()
}

func (a *animatorLegacyApp) CallLater(callback func()) {
	if a.onCallLater != nil {
		a.onCallLater()
	}
}

// ---------------------------------------------------------------------------
// WorkerManager
// ---------------------------------------------------------------------------

// workerManagerTestNode is an identity-comparable DOM node stand-in.
type workerManagerTestNode struct {
	name string
}

// workerManagerTestApp records exceptions forwarded by workers.
type workerManagerTestApp struct {
	mu      sync.Mutex
	handled []error
}

func (a *workerManagerTestApp) HandleException(err error) {
	a.mu.Lock()
	a.handled = append(a.handled, err)
	a.mu.Unlock()
}

func (a *workerManagerTestApp) handledErrors() []error {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]error, len(a.handled))
	copy(result, a.handled)
	return result
}

func workerManagerBlockingWork(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func workerManagerNamedWork() (any, error) {
	return "named", nil
}

func TestWorkerManagerBasics(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	if manager.App() != app {
		t.Errorf("App() = %v", manager.App())
	}
	if manager.Len() != 0 || !manager.IsEmpty() || manager.Bool() {
		t.Errorf("new manager should be empty")
	}
	if manager.Contains(nil) || manager.Contains(&Worker{}) {
		t.Errorf("Contains unexpected")
	}
	if workers := manager.Workers(); len(workers) != 0 {
		t.Errorf("Workers() = %v", workers)
	}
	if workers := manager.ReverseWorkers(); len(workers) != 0 {
		t.Errorf("ReverseWorkers() = %v", workers)
	}
	if got := manager.Repr(); got != "<WorkerManager >" {
		t.Errorf("Repr() = %q", got)
	}
	if got := manager.String(); got != "WorkerManager()" {
		t.Errorf("String() = %q", got)
	}

	node := &workerManagerTestNode{name: "node"}
	w1 := NewWorker(node, workerManagerNamedWork)
	w2 := NewWorker(node, workerManagerNamedWork)
	w3 := NewWorker(node, workerManagerNamedWork)
	manager.AddWorker(w1, false, false)
	manager.AddWorker(w2, false, false)
	manager.AddWorker(w3, false, false)
	if manager.Len() != 3 || manager.IsEmpty() || !manager.Bool() {
		t.Errorf("Len() = %d", manager.Len())
	}
	if !manager.Contains(w1) || !manager.Contains(w2) || manager.Contains(nil) {
		t.Errorf("Contains unexpected")
	}
	workers := manager.Workers()
	if len(workers) != 3 || workers[0] != w1 || workers[1] != w2 || workers[2] != w3 {
		t.Errorf("Workers() order = %v", workers)
	}
	// Returned slice is a copy.
	workers[0] = nil
	if got := manager.Workers(); got[0] != w1 {
		t.Errorf("Workers() returned internal slice")
	}
	reversed := manager.ReverseWorkers()
	if len(reversed) != 3 || reversed[0] != w3 || reversed[1] != w2 || reversed[2] != w1 {
		t.Errorf("ReverseWorkers() order = %v", reversed)
	}
	if got := manager.Repr(); got != "<WorkerManager PENDING=3>" {
		t.Errorf("Repr() = %q", got)
	}
	if got := manager.String(); got != "WorkerManager(PENDING=3)" {
		t.Errorf("String() = %q", got)
	}

	manager.RemoveWorker(w2)
	if manager.Len() != 2 || manager.Contains(w2) {
		t.Errorf("RemoveWorker failed")
	}
	// Removing nil or unknown workers is safe.
	manager.RemoveWorker(nil)
	manager.RemoveWorker(w2)

	// nil receiver safety.
	var nilManager *WorkerManager
	if nilManager.App() != nil || nilManager.Len() != 0 || !nilManager.IsEmpty() || nilManager.Bool() {
		t.Errorf("nil manager accessors unexpected")
	}
	if nilManager.Contains(w1) || nilManager.Workers() != nil || nilManager.ReverseWorkers() != nil {
		t.Errorf("nil manager workers unexpected")
	}
	nilManager.AddWorker(w1, true)
	nilManager.RemoveWorker(w1)
	nilManager.StartAll()
	nilManager.CancelAll()
	if got := nilManager.CancelGroup(node, "default"); got != nil {
		t.Errorf("nil CancelGroup = %v", got)
	}
	if got := nilManager.CancelNode(node); got != nil {
		t.Errorf("nil CancelNode = %v", got)
	}
	if err := nilManager.WaitForComplete(); err != nil {
		t.Errorf("nil WaitForComplete = %v", err)
	}
	if got := nilManager.Repr(); got != "<WorkerManager >" {
		t.Errorf("nil Repr = %q", got)
	}
	if got := nilManager.String(); got != "WorkerManager()" {
		t.Errorf("nil String = %q", got)
	}

	// Clean up the pending workers so no state changes leak.
	manager.RemoveWorker(w1)
	manager.RemoveWorker(w3)
}

func TestWorkerManagerStateRepr(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	node := &workerManagerTestNode{name: "node"}
	pending := NewWorker(node, workerManagerNamedWork)
	manager.AddWorker(pending, false, false)
	success := NewWorker(node, workerManagerNamedWork)
	manager.AddWorker(success, false, false)
	success.Start(app)
	if _, err := success.Wait(); err != nil {
		t.Fatalf("success.Wait: %v", err)
	}
	if got := success.State(); got != WorkerStateSuccess {
		t.Fatalf("state = %v, want success", got)
	}
	if got := manager.Repr(); got != "<WorkerManager PENDING=1 SUCCESS=1>" {
		t.Errorf("Repr() = %q", got)
	}
	if got := manager.String(); got != "WorkerManager(PENDING=1, SUCCESS=1)" {
		t.Errorf("String() = %q", got)
	}
	manager.RemoveWorker(pending)
	manager.RemoveWorker(success)
	if got := manager.Repr(); got != "<WorkerManager >" {
		t.Errorf("empty Repr() = %q", got)
	}
}

func TestWorkerManagerNewWorker(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	node := &workerManagerTestNode{name: "node"}

	custom := manager.NewWorker(
		workerManagerNamedWork,
		node,
		WithRunWorkerName("custom"),
		WithRunWorkerDescription("custom description"),
		WithRunWorkerGroup("group1"),
		WithRunWorkerExitOnError(false),
		WithRunWorkerStart(false),
		WithRunWorkerExclusive(false),
		WithRunWorkerThread(false),
	)
	if custom.Name() != "custom" || custom.Description() != "custom description" ||
		custom.Group() != "group1" || custom.ExitOnError() || custom.Node() != node ||
		custom.State() != WorkerStatePending || custom.IsThreadWorker() {
		t.Errorf("custom worker fields unexpected: %+v", custom)
	}
	if !manager.Contains(custom) || manager.Len() != 1 {
		t.Errorf("custom worker not registered")
	}

	defaults := manager.NewWorker(workerManagerNamedWork, node, WithRunWorkerStart(false))
	if defaults.Name() != "workerManagerNamedWork" {
		t.Errorf("default name = %q", defaults.Name())
	}
	if !strings.HasPrefix(defaults.Description(), "<function workerManagerNamedWork at 0x") {
		t.Errorf("default description = %q", defaults.Description())
	}
	if defaults.Group() != "default" || !defaults.ExitOnError() {
		t.Errorf("default group/exit_on_error = %q/%v", defaults.Group(), defaults.ExitOnError())
	}

	// StartAll starts every pending worker; RemoveWorker runs on completion.
	manager.StartAll()
	if !waitForWorkerCondition(func() bool { return manager.Len() == 0 }, 2*time.Second) {
		t.Fatalf("workers were not removed after completion; Len=%d", manager.Len())
	}
	if result, err := custom.Wait(); err != nil || result != "named" {
		t.Errorf("custom.Wait() = (%v, %v)", result, err)
	}
	if result, err := defaults.Wait(); err != nil || result != "named" {
		t.Errorf("defaults.Wait() = (%v, %v)", result, err)
	}
}

func TestWorkerManagerStartAndCompletion(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	node := &workerManagerTestNode{name: "node"}
	started := make(chan struct{})
	release := make(chan struct{})
	worker := NewWorker(node, func() (any, error) {
		close(started)
		<-release
		return 42, nil
	})
	manager.AddWorker(worker, true)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("worker did not start")
	}
	if !worker.IsRunning() {
		t.Errorf("worker state = %v, want running", worker.State())
	}
	if !manager.Contains(worker) {
		t.Errorf("running worker missing from manager")
	}
	close(release)
	result, err := worker.Wait()
	if err != nil || result != 42 {
		t.Errorf("Wait() = (%v, %v)", result, err)
	}
	if got := worker.State(); got != WorkerStateSuccess {
		t.Errorf("state = %v, want success", got)
	}
	if !waitForWorkerCondition(func() bool { return manager.Len() == 0 }, time.Second) {
		t.Errorf("completed worker was not removed from manager")
	}
	if err := manager.WaitForComplete(); err != nil {
		t.Errorf("WaitForComplete() = %v", err)
	}
}

func TestWorkerManagerExclusive(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	node := &workerManagerTestNode{name: "node"}

	started := make(chan struct{})
	first := NewWorker(node, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}, WithWorkerGroup("exclusive"))
	manager.AddWorker(first, true)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("first worker did not start")
	}

	second := NewWorker(node, func() (any, error) { return 7, nil }, WithWorkerGroup("exclusive"))
	// exclusive defaults to true: adding second cancels first.
	manager.AddWorker(second, true)
	if _, err := first.Wait(); err == nil {
		t.Fatalf("first worker should have been cancelled")
	} else {
		var cancelled *WorkerCancelled
		if !errors.As(err, &cancelled) {
			t.Errorf("first error = %v (%T), want *WorkerCancelled", err, err)
		}
	}
	if result, err := second.Wait(); err != nil || result != 7 {
		t.Errorf("second.Wait() = (%v, %v)", result, err)
	}
	if err := manager.WaitForComplete(second); err != nil {
		t.Errorf("WaitForComplete(second) = %v", err)
	}

	// exclusive=false leaves existing workers running.
	started2 := make(chan struct{})
	running := NewWorker(node, func(ctx context.Context) error {
		close(started2)
		<-ctx.Done()
		return ctx.Err()
	}, WithWorkerGroup("shared"))
	manager.AddWorker(running, true)
	select {
	case <-started2:
	case <-time.After(2 * time.Second):
		t.Fatalf("running worker did not start")
	}
	other := NewWorker(node, func() (any, error) { return 1, nil }, WithWorkerGroup("shared"))
	manager.AddWorker(other, true, false)
	if _, err := other.Wait(); err != nil {
		t.Errorf("other.Wait() = %v", err)
	}
	if running.IsCancelled() {
		t.Errorf("exclusive=false cancelled existing worker")
	}
	if !running.IsRunning() {
		t.Errorf("existing worker should still be running, state=%v", running.State())
	}
	manager.CancelAll()
	if _, err := running.Wait(); err == nil {
		t.Errorf("cancelled worker should return error")
	}
}

func TestWorkerManagerNewWorkerExclusive(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	node := &workerManagerTestNode{name: "node"}
	started := make(chan struct{})
	first := manager.NewWorker(func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}, node, WithRunWorkerGroup("g"), WithRunWorkerExclusive(false))
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("first worker did not start")
	}
	// NewWorker's default exclusive is false: second does not cancel first.
	second := manager.NewWorker(workerManagerNamedWork, node, WithRunWorkerGroup("g"))
	if result, err := second.Wait(); err != nil || result != "named" {
		t.Errorf("second.Wait() = (%v, %v)", result, err)
	}
	if first.IsCancelled() {
		t.Errorf("default exclusive=false cancelled first worker")
	}
	third := manager.NewWorker(workerManagerNamedWork, node, WithRunWorkerGroup("g"), WithRunWorkerExclusive(true))
	if result, err := third.Wait(); err != nil || result != "named" {
		t.Errorf("third.Wait() = (%v, %v)", result, err)
	}
	if _, err := first.Wait(); err == nil {
		t.Errorf("exclusive=true NewWorker did not cancel first")
	}
	if err := manager.WaitForComplete(); err != nil {
		var cancelled *WorkerCancelled
		if !errors.As(err, &cancelled) {
			t.Errorf("WaitForComplete error = %v", err)
		}
	}
}

func TestWorkerManagerCancelGroupAndNode(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	nodeA := &workerManagerTestNode{name: "a"}
	nodeB := &workerManagerTestNode{name: "b"}

	checkCancelled := func(t *testing.T, worker *Worker, want bool) {
		t.Helper()
		if got := worker.IsCancelled(); got != want {
			t.Errorf("worker (%v/%s) IsCancelled = %v, want %v", worker.Node(), worker.Group(), got, want)
		}
	}

	wA1 := NewWorker(nodeA, workerManagerBlockingWork, WithWorkerGroup("g1"))
	wA2 := NewWorker(nodeA, workerManagerBlockingWork, WithWorkerGroup("g2"))
	wB1 := NewWorker(nodeB, workerManagerBlockingWork, WithWorkerGroup("g1"))
	manager.AddWorker(wA1, true, false)
	manager.AddWorker(wA2, true, false)
	manager.AddWorker(wB1, true, false)
	if !waitForWorkerCondition(func() bool {
		return wA1.IsRunning() && wA2.IsRunning() && wB1.IsRunning()
	}, 2*time.Second) {
		t.Fatalf("workers did not start")
	}

	cancelled := manager.CancelGroup(nodeA, "g1")
	if len(cancelled) != 1 || cancelled[0] != wA1 {
		t.Fatalf("CancelGroup returned %v, want [wA1]", cancelled)
	}
	checkCancelled(t, wA1, true)
	checkCancelled(t, wA2, false)
	checkCancelled(t, wB1, false)
	if _, err := wA1.Wait(); err == nil {
		t.Errorf("wA1 should have been cancelled")
	}

	cancelled = manager.CancelNode(nodeB)
	if len(cancelled) != 1 || cancelled[0] != wB1 {
		t.Fatalf("CancelNode returned %v, want [wB1]", cancelled)
	}
	checkCancelled(t, wB1, true)
	checkCancelled(t, wA2, false)
	if _, err := wB1.Wait(); err == nil {
		t.Errorf("wB1 should have been cancelled")
	}

	manager.CancelAll()
	checkCancelled(t, wA2, true)
	if _, err := wA2.Wait(); err == nil {
		t.Errorf("wA2 should have been cancelled")
	}
	err := manager.WaitForComplete(wA1, wA2, wB1)
	if err == nil {
		t.Errorf("WaitForComplete should report cancellation error")
	} else {
		var cancelledErr *WorkerCancelled
		if !errors.As(err, &cancelledErr) {
			t.Errorf("WaitForComplete error = %v (%T), want *WorkerCancelled", err, err)
		}
	}
	// CancelGroup/CancelNode with no matches.
	if got := manager.CancelGroup(nodeA, "none"); len(got) != 0 {
		t.Errorf("CancelGroup none = %v", got)
	}
	if got := manager.CancelNode(&workerManagerTestNode{name: "other"}); len(got) != 0 {
		t.Errorf("CancelNode other = %v", got)
	}
}

func TestWorkerManagerWaitForCompleteErrors(t *testing.T) {
	app := &workerManagerTestApp{}
	manager := NewWorkerManager(app)
	node := &workerManagerTestNode{name: "node"}
	boom := errors.New("boom")

	t.Run("worker failure", func(t *testing.T) {
		worker := NewWorker(node, func() (any, error) { return nil, boom }, WithWorkerGroup("fail"))
		manager.AddWorker(worker, true)
		err := manager.WaitForComplete(worker)
		var failed *WorkerFailed
		if !errors.As(err, &failed) {
			t.Fatalf("err = %v (%T), want *WorkerFailed", err, err)
		}
		if !errors.Is(err, boom) {
			t.Errorf("errors.Is(err, boom) = false: %v", err)
		}
		if got := worker.State(); got != WorkerStateError {
			t.Errorf("state = %v, want error", got)
		}
		handled := app.handledErrors()
		if len(handled) != 1 {
			t.Fatalf("handled = %d, want 1", len(handled))
		}
		if !errors.As(handled[0], &failed) {
			t.Errorf("handled error = %v (%T), want *WorkerFailed", handled[0], handled[0])
		}
	})

	t.Run("exit on error disabled", func(t *testing.T) {
		app2 := &workerManagerTestApp{}
		manager2 := NewWorkerManager(app2)
		worker := NewWorker(node, func() (any, error) { return nil, boom }, WithWorkerGroup("quiet"), WithWorkerExitOnError(false))
		manager2.AddWorker(worker, true)
		err := manager2.WaitForComplete(worker)
		var failed *WorkerFailed
		if !errors.As(err, &failed) {
			t.Fatalf("err = %v, want *WorkerFailed", err)
		}
		if handled := app2.handledErrors(); len(handled) != 0 {
			t.Errorf("exit_on_error=false still handled %v", handled)
		}
	})

	t.Run("pending worker is an error", func(t *testing.T) {
		manager3 := NewWorkerManager(app)
		node3 := &workerManagerTestNode{name: "pending"}
		worker := NewWorker(node3, workerManagerNamedWork)
		manager3.AddWorker(worker, false)
		err := manager3.WaitForComplete(worker)
		var workerErr *WorkerError
		if !errors.As(err, &workerErr) {
			t.Errorf("err = %v (%T), want *WorkerError", err, err)
		}
		manager3.RemoveWorker(worker)
	})

	t.Run("explicit worker list success", func(t *testing.T) {
		manager4 := NewWorkerManager(&workerManagerTestApp{})
		node4 := &workerManagerTestNode{name: "explicit"}
		worker := NewWorker(node4, workerManagerNamedWork)
		manager4.AddWorker(worker, true, false)
		if err := manager4.WaitForComplete(worker); err != nil {
			t.Errorf("WaitForComplete(worker) = %v", err)
		}
		if result, err := worker.Wait(); err != nil || result != "named" {
			t.Errorf("worker.Wait() = (%v, %v)", result, err)
		}
	})

	t.Run("multiple workers returns first error", func(t *testing.T) {
		manager5 := NewWorkerManager(&workerManagerTestApp{})
		node5 := &workerManagerTestNode{name: "multi"}
		good := NewWorker(node5, workerManagerNamedWork, WithWorkerGroup("good"))
		bad := NewWorker(node5, func() (any, error) { return nil, fmt.Errorf("bad") }, WithWorkerGroup("bad"), WithWorkerExitOnError(false))
		manager5.AddWorker(good, true, false)
		manager5.AddWorker(bad, true, false)
		err := manager5.WaitForComplete(good, bad)
		if err == nil {
			t.Errorf("expected error from bad worker")
		}
	})
}

// ---------------------------------------------------------------------------
// Coverage helpers and tests for reflection/fallback branches
// ---------------------------------------------------------------------------

type animatorCovCustomAnimation struct {
	onComplete func()
}

func (a *animatorCovCustomAnimation) Call(time float64, appAnimationLevel ...txcontracts.AnimationLevel) bool {
	return true
}
func (a *animatorCovCustomAnimation) InvokeCallback() {
	if a.onComplete != nil {
		a.onComplete()
	}
}
func (a *animatorCovCustomAnimation) Stop(complete ...bool) {}
func (a *animatorCovCustomAnimation) Equal(other any) bool  { return false }
func (a *animatorCovCustomAnimation) OnCompleteCallback() func() {
	return a.onComplete
}

type animatorCovGetterError struct{}

func (animatorCovGetterError) GetValue() (float64, error) {
	return 0, errors.New("getter boom")
}

type animatorCovGetterPair struct{ value float64 }

func (o *animatorCovGetterPair) GetValue() (float64, error) { return o.value, nil }

type animatorCovSetter struct{ value int }

func (o *animatorCovSetter) SetValue(value int) error {
	o.value = value
	return nil
}

type animatorCovSetterError struct{}

func (animatorCovSetterError) SetValue(value float64) error {
	return errors.New("setter err")
}

type animatorCovSetterPanicString struct{}

func (animatorCovSetterPanicString) SetValue(value float64) error { panic("setter boom") }

type animatorCovSetterPanicError struct{}

func (animatorCovSetterPanicError) SetValue(value float64) error {
	panic(errors.New("setter panic err"))
}

type animatorCovPtrMethod struct{}

func (*animatorCovPtrMethod) GetValue() float64 { return 7 }

type animatorCovBlendNoArgs struct{}

func (animatorCovBlendNoArgs) Blend() float64 { return 0 }

type animatorCovBlendDestInt struct{}

func (animatorCovBlendDestInt) Blend(dest int, factor float64) int { return dest }

type animatorCovBlendFactorString struct{}

func (animatorCovBlendFactorString) Blend(dest int, factor string) int { return dest }

type animatorCovBlendPanic struct{}

func (animatorCovBlendPanic) Blend(dest int, factor float64) int { panic("blend panic") }

type animatorCovBlendNoResult struct{}

func (animatorCovBlendNoResult) Blend(dest int, factor float64) {}

type animatorCovDistanceArg struct{}

func (animatorCovDistanceArg) GetDistanceTo(value int) float64 { return 1 }

type animatorCovDistancePanic struct{}

func (animatorCovDistancePanic) GetDistanceTo(value float64) float64 { panic("distance panic") }

type animatorCovDistanceString struct{}

func (animatorCovDistanceString) GetDistanceTo(value float64) string { return "x" }

type animatorCovParser struct{}

func (p *animatorCovParser) Parse(text string) (float64, error) {
	return float64(len(text)), nil
}

type animatorCovParserError struct{}

func (animatorCovParserError) Parse(text string) (float64, error) {
	return 0, errors.New("parse boom")
}

type animatorCovParserPanic struct{}

func (animatorCovParserPanic) Parse(text string) (float64, error) { panic("parse panic") }

type animatorCovParserWrongArg struct{}

func (animatorCovParserWrongArg) Parse(text int) (float64, error) { return 0, nil }

type animatorCovParserWrongSignature struct{}

func (animatorCovParserWrongSignature) Parse(text string, extra string) (float64, error) {
	return 0, nil
}

type animatorCovParserSingle struct{}

func (animatorCovParserSingle) Parse(text string) int { return len(text) }

type animatorCovLevelProvider struct{}

func (animatorCovLevelProvider) GetAnimationLevel() txcontracts.AnimationLevel {
	return txcontracts.AnimationLevelBasic
}

type animatorCovLevelField struct {
	AnimationLevel txcontracts.AnimationLevel
}

type animatorCovLevelMethod struct{}

func (animatorCovLevelMethod) GetAnimationLevel() string { return "basic" }

type animatorCovReflectTimerApp struct {
	timer      *Timer
	returnsNil bool
	panics     bool
	delay      float64
	callback   func()
}

func (a *animatorCovReflectTimerApp) SetTimer(delay float64, callback func()) *Timer {
	a.delay = delay
	a.callback = callback
	if a.panics {
		panic("timer panic")
	}
	if a.returnsNil {
		return nil
	}
	if a.timer == nil {
		a.timer = NewTimer(
			nil,
			delay,
			WithTimerName("ReflectDelay"),
			WithTimerCallback(callback),
			WithTimerRepeat(0),
			WithTimerPause(true),
		)
	}
	return a.timer
}

type animatorCovBadTimerApp struct{}

func (animatorCovBadTimerApp) SetTimer(delay float64) *Timer { return nil }

type animatorCovExceptionApp struct{ handled error }

func (a *animatorCovExceptionApp) HandleException(value any) {
	a.handled, _ = value.(error)
}

type animatorCovCallLaterPanic struct{}

func (animatorCovCallLaterPanic) CallLater(callback func()) { panic("later panic") }

type animatorCovString string
type animatorCovInt int
type animatorCovUint uint
type animatorCovEasing func(float64) float64

func TestAnimatorCoverageHelpers(t *testing.T) {
	t.Run("error and animation callback", func(t *testing.T) {
		var nilError *AnimationError
		if got := nilError.Error(); got != "" {
			t.Errorf("nil AnimationError.Error() = %q", got)
		}
		called := false
		custom := &animatorCovCustomAnimation{onComplete: func() { called = true }}
		callback := animationOnComplete(custom)
		if callback == nil {
			t.Fatalf("animationOnComplete(custom) = nil")
		}
		callback()
		if !called {
			t.Errorf("custom animation callback not invoked")
		}
	})

	t.Run("simple animation defaults and panics", func(t *testing.T) {
		obj := newAnimatorAnimateTest()
		animation := NewSimpleAnimation(obj, "foo", 0, 1, 0.0, 10.0, 10.0, nil, SimpleAnimationOptions{})
		if animation.Level != txcontracts.AnimationLevelFull {
			t.Errorf("zero options Level = %q, want full", animation.Level)
		}
		if animation.Easing == nil {
			t.Fatalf("nil easing should resolve to default")
		}
		// A manually constructed animation with a nil Easing falls back to
		// the default easing inside Call.
		manual := &SimpleAnimation{
			Obj:        obj,
			Attribute:  "foo",
			StartTime:  0,
			Duration:   1,
			StartValue: 0.0,
			EndValue:   10.0,
			FinalValue: 10.0,
		}
		if complete := manual.Call(0.5); complete {
			t.Errorf("manual Call(0.5) complete = true")
		}
		// Setter failures panic in Call/Stop.
		durationZero := NewSimpleAnimation(obj, "missing", 0, 0, 0.0, 1.0, 1.0, nil)
		animatorExpectPanic(t, "attribute does not exist", func() { durationZero.Call(0) })
		factorPath := NewSimpleAnimation(obj, "missing", 0, 1, 0.0, 1.0, 1.0, nil)
		animatorExpectPanic(t, "attribute does not exist", func() { factorPath.Call(0.5) })
		stopPath := NewSimpleAnimation(obj, "missing", 0, 1, 0.0, 1.0, 1.0, nil)
		animatorExpectPanic(t, "attribute does not exist", func() { stopPath.Stop() })
	})

	t.Run("attribute helpers", func(t *testing.T) {
		if _, ok := animatorStylesBase((*txcss.RenderStyles)(nil)); ok {
			t.Errorf("typed nil *RenderStyles should not resolve")
		}
		if _, ok := animatorStylesBase((*txcss.StylesBase)(nil)); ok {
			t.Errorf("typed nil *StylesBase should not resolve")
		}
		if got := animatorGoName("a__b"); got != "AB" {
			t.Errorf("animatorGoName(a__b) = %q, want AB", got)
		}
		if _, ok := animatorFieldByIndex(reflect.ValueOf(1), []int{0}); ok {
			t.Errorf("animatorFieldByIndex on int should fail")
		}
		if value := animatorDerefValue(reflect.ValueOf((*int)(nil))); value.IsValid() {
			t.Errorf("deref nil pointer should be invalid")
		}
		if value := animatorDerefStruct(reflect.ValueOf(1)); value.IsValid() {
			t.Errorf("derefStruct(int) should be invalid")
		}
		if animatorIsReactiveField(reflect.Value{}) {
			t.Errorf("invalid field should not be reactive")
		}
		var nilReactive *txreactive.Reactive[int]
		field := reflect.ValueOf(&nilReactive).Elem()
		if _, ok := animatorReactiveGet(field); ok {
			t.Errorf("nil reactive Get should fail")
		}
		if handled, err := animatorReactiveSet(field, 1); handled || err != nil {
			t.Errorf("nil reactive Set = (%v, %v), want false, nil", handled, err)
		}
		nonReactive := reflect.ValueOf(&struct{ Foo int }{}).Elem().Field(0)
		if handled, err := animatorReactiveSet(nonReactive, 1); handled || err != nil {
			t.Errorf("non-reactive Set = (%v, %v), want false, nil", handled, err)
		}
		if _, ok := animatorLookupMethod(nil, "GetValue"); ok {
			t.Errorf("animatorLookupMethod(nil) should fail")
		}
		if _, ok := animatorLookupMethod(animatorCovPtrMethod{}, "GetValue"); !ok {
			t.Errorf("animatorLookupMethod should find pointer-receiver method on copy")
		}
	})

	t.Run("getter and setter reflection", func(t *testing.T) {
		if _, err := animatorGetAttribute(animatorCovGetterError{}, "value"); err == nil || err.Error() != "getter boom" {
			t.Errorf("getter error = %v", err)
		}
		value, err := animatorGetAttribute(&animatorCovGetterPair{value: 4}, "value")
		if err != nil || value != 4.0 {
			t.Errorf("getter pair = (%v, %v)", value, err)
		}
		setter := &animatorCovSetter{}
		if err := animatorSetAttribute(setter, "value", "bad"); err == nil {
			t.Errorf("setter conversion error expected")
		}
		if err := animatorSetAttribute(setter, "value", 5.0); err != nil || setter.value != 5 {
			t.Errorf("setter value = %d, err = %v", setter.value, err)
		}
		if err := animatorSetAttribute(animatorCovSetterError{}, "value", 1.0); err == nil || err.Error() != "setter err" {
			t.Errorf("setter returned error = %v", err)
		}
		if err := animatorSetAttribute(animatorCovSetterPanicString{}, "value", 1.0); err == nil || !strings.Contains(err.Error(), "setter boom") {
			t.Errorf("setter panic string = %v", err)
		}
		if err := animatorSetAttribute(animatorCovSetterPanicError{}, "value", 1.0); err == nil || !strings.Contains(err.Error(), "setter panic err") {
			t.Errorf("setter panic error = %v", err)
		}
		fieldTarget := &struct{ Foo int }{}
		if err := animatorSetAttribute(fieldTarget, "foo", "bad"); err == nil {
			t.Errorf("field conversion error expected")
		}
		// Reactive field setter conversion failure.
		reactiveTarget, _ := newAnimatorReactiveObject(t, 1)
		if err := animatorSetAttribute(reactiveTarget, "count", "bad"); err == nil {
			t.Errorf("reactive conversion error expected")
		}
	})

	t.Run("safe call and conversion", func(t *testing.T) {
		if _, err := animatorSafeCall(reflect.ValueOf(func() { panic(errors.New("safe err")) }), nil); err == nil || err.Error() != "panic: safe err" {
			t.Errorf("safeCall error panic = %v", err)
		}
		if _, err := animatorSafeCall(reflect.ValueOf(func() { panic("safe string") }), nil); err == nil || !strings.Contains(err.Error(), "safe string") {
			t.Errorf("safeCall string panic = %v", err)
		}
		if _, err := animatorConvertValue(1, nil); err == nil {
			t.Errorf("nil target type should error")
		}
		if !animatorCanConvert(reflect.TypeOf(""), reflect.TypeOf(animatorCovString(""))) {
			t.Errorf("named string should be convertible")
		}
		if got, ok := animatorNumber(animatorCovInt(7)); !ok || got != 7 {
			t.Errorf("named int = %v, %v", got, ok)
		}
		if got, ok := animatorNumber(animatorCovUint(9)); !ok || got != 9 {
			t.Errorf("named uint = %v, %v", got, ok)
		}
	})

	t.Run("blend and distance fallbacks", func(t *testing.T) {
		if _, ok := animatorFindBlendMethod(nil); ok {
			t.Errorf("nil should have no blend method")
		}
		if _, ok := animatorFindBlendMethod(animatorPyAnimatable{}); !ok {
			t.Errorf("value with pointer Blend method should be found")
		}
		if !animatorIsAnimatable(animatorPyAnimatable{}) {
			t.Errorf("animatorPyAnimatable value should be animatable")
		}
		if _, ok := animatorBlend(nil, nil, 0.5); ok {
			t.Errorf("nil blend should fail")
		}
		if _, ok := animatorBlend(animatorAnimatable{}, 5.0, 0.5); ok {
			t.Errorf("non-animatable end should fail")
		}
		if _, ok := animatorBlend(animatorCovBlendNoArgs{}, 1, 0.5); ok {
			t.Errorf("blend with no args should fail")
		}
		if _, ok := animatorBlend(animatorCovBlendDestInt{}, nil, 0.5); ok {
			t.Errorf("blend with nil end should fail")
		}
		if _, ok := animatorBlend(animatorCovBlendDestInt{}, "bad", 0.5); ok {
			t.Errorf("blend with bad end type should fail")
		}
		if _, ok := animatorBlend(animatorCovBlendFactorString{}, 5, 0.5); ok {
			t.Errorf("blend with bad factor type should fail")
		}
		if _, ok := animatorBlend(animatorCovBlendPanic{}, 5, 0.5); ok {
			t.Errorf("panicking blend should fail")
		}
		if _, ok := animatorBlend(animatorCovBlendNoResult{}, 5, 0.5); ok {
			t.Errorf("blend without result should fail")
		}
		if _, ok := animatorGetDistanceTo(animatorCovDistanceArg{}, "bad"); ok {
			t.Errorf("bad distance arg should fail")
		}
		if _, ok := animatorGetDistanceTo(animatorCovDistancePanic{}, 1.0); ok {
			t.Errorf("panicking distance should fail")
		}
		if got, ok := animatorGetDistanceTo(animatorCovDistanceString{}, 1.0); ok || got != 0 {
			t.Errorf("string distance = (%v, %v), want (0, false)", got, ok)
		}
	})

	t.Run("easing and parse fallbacks", func(t *testing.T) {
		var nilEasing EasingFunction
		if fn, err := animatorResolveEasing(nilEasing); err != nil || fn(0.5) != txpycompat.Easing[txpycompat.DefaultEasing](0.5) {
			t.Errorf("nil easing func = %v, %v", fn, err)
		}
		named := animatorCovEasing(func(x float64) float64 { return x * 3 })
		if fn, err := animatorResolveEasing(named); err != nil || fn(0.5) != 1.5 {
			t.Errorf("named easing = %v, %v", fn, err)
		}

		black, _ := txcolor.ParseColor("#000000")
		parsed, err := animatorParseValue(&black, "#ffffff")
		if err != nil || parsed.(txcolor.Color).R != 255 {
			t.Errorf("parse *Color = %v, %v", parsed, err)
		}
		scalar := txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
		parsedScalar, err := animatorParseValue(&scalar, "20")
		if err != nil || parsedScalar.(txcssscalar.Scalar).Value != 20 {
			t.Errorf("parse *Scalar = %v, %v", parsedScalar, err)
		}
		parser := &animatorCovParser{}
		parsed, err = animatorParseValue(parser, "abc")
		if err != nil || parsed != 3.0 {
			t.Errorf("parse method = %v, %v", parsed, err)
		}
		if _, err := animatorParseValue(animatorCovParserError{}, "abc"); err == nil || err.Error() != "parse boom" {
			t.Errorf("parse method error = %v", err)
		}
		if _, err := animatorParseValue(animatorCovParserPanic{}, "abc"); err == nil || !strings.Contains(err.Error(), "parse panic") {
			t.Errorf("parse method panic = %v", err)
		}
		if value, err := animatorParseValue(animatorCovParserWrongArg{}, "abc"); err != nil || value != "abc" {
			t.Errorf("parse wrong arg = %v, %v", value, err)
		}
		if value, err := animatorParseValue(animatorCovParserWrongSignature{}, "abc"); err != nil || value != "abc" {
			t.Errorf("parse wrong signature = %v, %v", value, err)
		}
		if value, err := animatorParseValue(animatorCovParserSingle{}, "abcd"); err != nil || value != 4 {
			t.Errorf("parse single result = %v, %v", value, err)
		}
	})

	t.Run("app integration helpers", func(t *testing.T) {
		calls := 0
		callback := func() { calls++ }
		animatorCallLater(struct{}{}, callback)
		if calls != 1 {
			t.Errorf("callLater fallback calls = %d, want 1", calls)
		}
		animatorCallLater(animatorCovCallLaterPanic{}, callback)
		if calls != 2 {
			t.Errorf("callLater panic fallback calls = %d, want 2", calls)
		}

		app := &animatorCovReflectTimerApp{}
		animator := NewAnimator(nil)
		animator.App = app
		timer := animator.setTimer(0.25, callback)
		if timer == nil || timer != app.timer || app.delay != 0.25 || app.callback == nil {
			t.Errorf("reflection setTimer unexpected: timer=%v app.timer=%v delay=%v", timer, app.timer, app.delay)
		}
		if timer != nil {
			timer.Stop()
		}

		nilApp := &animatorCovReflectTimerApp{returnsNil: true}
		animator.App = nilApp
		if got := animator.setTimer(0.25, callback); got != nil {
			t.Errorf("nil-returning SetTimer = %v, want nil", got)
		}

		panickingApp := &animatorCovReflectTimerApp{panics: true}
		animator.App = panickingApp
		if got := animator.setTimer(10.0, callback); got == nil {
			t.Errorf("panicking SetTimer should fall back to standalone timer")
		} else {
			got.Stop()
		}

		animator.App = &animatorCovBadTimerApp{}
		if got := animator.setTimer(10.0, callback); got == nil {
			t.Errorf("bad SetTimer signature should fall back to standalone timer")
		} else {
			got.Stop()
		}

		animator.App = struct{}{}
		if got := animator.setTimer(10.0, callback); got == nil {
			t.Errorf("app without SetTimer should fall back to standalone timer")
		} else {
			got.Stop()
		}

		exceptionApp := &animatorCovExceptionApp{}
		boom := errors.New("boom")
		animatorHandleException(exceptionApp, boom)
		if !errors.Is(exceptionApp.handled, boom) {
			t.Errorf("reflection HandleException handled = %v", exceptionApp.handled)
		}

		if value, ok := animatorMemberValue(nil, "X"); ok {
			t.Errorf("animatorMemberValue(nil) = %v", value)
		}
		if value, ok := animatorMemberValue(struct{}{}, "X"); ok {
			t.Errorf("animatorMemberValue(missing) = %v", value)
		}
		if value, ok := animatorMemberValue(&animatorCovLevelField{AnimationLevel: txcontracts.AnimationLevelBasic}, "AnimationLevel"); !ok || value.Interface() != txcontracts.AnimationLevelBasic {
			t.Errorf("animatorMemberValue(field) = %v, %v", value, ok)
		}
		if value, ok := animatorMemberValue(&animatorCovLevelMethod{}, "GetAnimationLevel"); !ok || value.Interface() != "basic" {
			t.Errorf("animatorMemberValue(method) = %v, %v", value, ok)
		}

		if got := animatorAppAnimationLevel(animatorCovLevelProvider{}); got != txcontracts.AnimationLevelBasic {
			t.Errorf("GetAnimationLevel provider = %q", got)
		}
		if got := animatorAppAnimationLevel(&animatorCovLevelField{AnimationLevel: txcontracts.AnimationLevelBasic}); got != txcontracts.AnimationLevelBasic {
			t.Errorf("AnimationLevel field = %q", got)
		}
		if got := animatorAppAnimationLevel(&animatorCovLevelMethod{}); got != txcontracts.AnimationLevelBasic {
			t.Errorf("GetAnimationLevel method = %q", got)
		}
		if got := animatorAppAnimationLevel(struct{}{}); got != getTextualAnimations() {
			t.Errorf("default app level = %q, want %q", got, getTextualAnimations())
		}
	})

	t.Run("object id and misc", func(t *testing.T) {
		if got := animatorObjectID(nil); got != 0 {
			t.Errorf("objectID(nil) = %d", got)
		}
		var nilPointer *int
		if got := animatorObjectID(nilPointer); got != 0 {
			t.Errorf("objectID(nil pointer) = %d", got)
		}
		value := 3
		if got := animatorObjectID(&value); got == 0 {
			t.Errorf("objectID(non-nil pointer) = 0")
		}
		var nilMap map[string]int
		if got := animatorObjectID(nilMap); got != 0 {
			t.Errorf("objectID(nil map) = %d", got)
		}
		if got := animatorObjectID(map[string]int{"a": 1}); got == 0 {
			t.Errorf("objectID(non-nil map) = 0")
		}
		var nilSlice []int
		if got := animatorObjectID(nilSlice); got != 0 {
			t.Errorf("objectID(nil slice) = %d", got)
		}
		if got := animatorObjectID([]int{1, 2}); got == 0 {
			t.Errorf("objectID(non-nil slice) = 0")
		}
		if got := animatorObjectID(struct{}{}); got != 0 {
			t.Errorf("objectID(struct) = %d", got)
		}

		app := newAnimatorTestApp(txcontracts.AnimationLevelFull)
		animator := newTestAnimator(app)
		animator.WaitForIdle()
		animator.WaitUntilComplete()
		adapter := NewStylesheetAnimatorAdapter(animator)
		if adapter == nil || adapter.Animator != animator {
			t.Fatalf("NewStylesheetAnimatorAdapter = %v", adapter)
		}
		if adapter.IsBeingAnimated(nil, "missing") {
			t.Errorf("IsBeingAnimated(nil, missing) = true")
		}
	})
}

func TestWorkerManagerWorkersTieBreakAndNilMap(t *testing.T) {
	manager := &WorkerManager{} // nil workers map
	node := &workerManagerTestNode{name: "tie"}
	w1 := NewWorker(node, workerManagerNamedWork)
	w2 := NewWorker(node, workerManagerNamedWork)
	w1.createdTime = 100
	w2.createdTime = 100
	w1.sequence = 2
	w2.sequence = 1
	manager.AddWorker(w1, false, false)
	manager.AddWorker(w2, false, false)
	workers := manager.Workers()
	if len(workers) != 2 || workers[0] != w2 || workers[1] != w1 {
		t.Fatalf("Workers() tie-break order = %v, want [w2 w1]", workers)
	}
	// Different created times sort by creation time regardless of sequence.
	w3 := NewWorker(node, workerManagerNamedWork)
	w4 := NewWorker(node, workerManagerNamedWork)
	w3.createdTime = 200
	w4.createdTime = 100
	w3.sequence = 1
	w4.sequence = 2
	other := NewWorkerManager(&workerManagerTestApp{})
	other.AddWorker(w3, false, false)
	other.AddWorker(w4, false, false)
	ordered := other.Workers()
	if len(ordered) != 2 || ordered[0] != w4 || ordered[1] != w3 {
		t.Fatalf("Workers() created-time order = %v, want [w4 w3]", ordered)
	}
	other.RemoveWorker(w3)
	other.RemoveWorker(w4)
	if err := manager.WaitForComplete(nil); err != nil {
		t.Errorf("WaitForComplete(nil) = %v, want nil", err)
	}
	manager.RemoveWorker(w1)
	manager.RemoveWorker(w2)
}

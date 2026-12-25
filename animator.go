package textual

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"unicode"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// animator.go is a faithful Go port of textual/_animator.py.
//
// Python's Animator drives attribute animations from a paused Timer that is
// resumed while animations are active. This port preserves the same model:
//
//   - Animator owns a *Timer named "Animator" (paused until Start) whose
//     callback is Animator.Call (Python's __call__).
//   - Animations are keyed by object identity and attribute name. Go has no
//     stable id() for arbitrary values, so pointer-like values use their data
//     pointer; non-pointer values share an id of 0 (they cannot be mutated by
//     setattr anyway).
//   - asyncio.Event is modelled by animatorEvent, a broadcast flag supporting
//     WaitForIdle / WaitUntilComplete (with optional context cancellation).
//   - Attribute access uses getattr/setattr semantics implemented with
//     reflection: exported fields, getter/setter methods (GetX/SetX, X/SetX),
//     *Reactive[T] fields, style rule properties on StylesBase/RenderStyles,
//     and the optional AnimatedAttributeHost interface.
//   - Python's Animatable Protocol is runtime-checked. Go has no covariant
//     return types, so values with a Python-style Blend(destination, factor)
//     method (Color, Offset, ...) are recognised by reflection in addition to
//     types implementing the Animatable interface.
//
// Callbacks (on_complete) are scheduled through the app's call_later, as in
// Python (SimpleAnimation wraps the callback with app.call_later; ScalarAnimation
// does so in StylesBase.TextualAnimation).

// ---------------------------------------------------------------------------
// Errors and types
// ---------------------------------------------------------------------------

// AnimationError is returned when an issue prevented an animation from
// starting (Python's AnimationError).
type AnimationError struct {
	// Message is the error message.
	Message string
}

// NewAnimationError creates an AnimationError.
func NewAnimationError(message string) *AnimationError { return &AnimationError{Message: message} }

// Error implements the error interface.
func (e *AnimationError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// EasingFunction is the signature of a function that parametrizes animation
// speed: it maps [0, 1] into [0, 1] (Python's EasingFunction).
type EasingFunction = func(float64) float64

// Animatable is the protocol for objects that can have their intrinsic values
// animated (Python's Animatable Protocol).
//
// Python's protocol is satisfied by any object with a `blend(destination,
// factor)` method. Go cannot express that with a covariant return type, so
// values such as Color and Offset (which have a `Blend` method returning their
// concrete type) are detected by reflection; Go types may also implement
// Animatable directly.
type Animatable interface {
	// Blend blends this value towards destination by factor (0..1).
	Blend(destination Animatable, factor float64) Animatable
}

// Animation is the interface implemented by animations (Python's Animation
// ABC). ScalarAnimation (css_scalar_animation.go) and SimpleAnimation satisfy
// it.
type Animation interface {
	// Call advances the animation to time and reports whether it completed
	// (Python's __call__).
	Call(time float64, appAnimationLevel ...txcontracts.AnimationLevel) bool
	// InvokeCallback calls the completion callback, if any (Python's
	// invoke_callback).
	InvokeCallback()
	// Stop stops the animation. When complete is true (the default) the
	// animation is taken to its final state.
	Stop(complete ...bool)
	// Equal reports whether two animations are equal (Python's __eq__).
	Equal(other any) bool
}

// animationOnComplete returns the completion callback of an animation.
func animationOnComplete(animation Animation) func() {
	switch typed := animation.(type) {
	case *SimpleAnimation:
		return typed.OnComplete
	case *txcss.ScalarAnimation:
		return typed.OnComplete
	case interface{ OnCompleteCallback() func() }:
		return typed.OnCompleteCallback()
	}
	return nil
}

// TextualAnimationProvider is optionally implemented by objects that provide
// their own animation implementation (Python's `__textual_animation__` hook).
// StylesBase implements the same hook via TextualAnimation and is handled
// directly by the animator.
//
//nolint:revive // established exported name for Python's __textual_animation__ hook
type TextualAnimationProvider interface {
	TextualAnimation(
		attribute string,
		startValue any,
		value any,
		startTime float64,
		options txcss.ScalarAnimationOptions,
	) (Animation, error)
}

// ---------------------------------------------------------------------------
// SimpleAnimation
// ---------------------------------------------------------------------------

// SimpleAnimation animates a numeric or Animatable attribute between two
// values (Python's SimpleAnimation dataclass).
type SimpleAnimation struct {
	// Obj is the object whose attribute is animated.
	Obj any
	// Attribute is the name of the animated attribute.
	Attribute string
	// StartTime is the time (in seconds) the animation started.
	StartTime float64
	// Duration is the duration of the animation in seconds.
	Duration float64
	// StartValue is the value of the attribute when the animation starts.
	StartValue any
	// EndValue is the value the attribute approaches.
	EndValue any
	// FinalValue is the value set when the animation completes.
	FinalValue any
	// Easing is the easing function.
	Easing EasingFunction
	// OnComplete is called when the animation completes (wrapped with
	// app.call_later by Animator).
	OnComplete func()
	// Level is the minimum animation level required for the animation to
	// take place (inclusive).
	Level txcontracts.AnimationLevel
}

// SimpleAnimationOptions holds the optional keyword arguments of Python's
// SimpleAnimation dataclass.
type SimpleAnimationOptions struct {
	// OnComplete is called when the animation completes.
	OnComplete func()
	// Level is the minimum animation level (default "full").
	Level txcontracts.AnimationLevel
}

// NewSimpleAnimation creates a SimpleAnimation (Python's generated dataclass
// initializer).
func NewSimpleAnimation(
	obj any,
	attribute string,
	startTime float64,
	duration float64,
	startValue any,
	endValue any,
	finalValue any,
	easing EasingFunction,
	options ...SimpleAnimationOptions,
) *SimpleAnimation {
	config := SimpleAnimationOptions{Level: txcontracts.AnimationLevelFull}
	if len(options) > 0 {
		config = options[0]
		if config.Level == "" {
			config.Level = txcontracts.AnimationLevelFull
		}
	}
	if easing == nil {
		easing = txpycompat.Easing[txpycompat.DefaultEasing]
	}
	return &SimpleAnimation{
		Obj:        obj,
		Attribute:  attribute,
		StartTime:  startTime,
		Duration:   duration,
		StartValue: startValue,
		EndValue:   endValue,
		FinalValue: finalValue,
		Easing:     easing,
		OnComplete: config.OnComplete,
		Level:      config.Level,
	}
}

// Call advances the animation to time (Python's SimpleAnimation.__call__). It
// returns true when the animation has completed.
func (a *SimpleAnimation) Call(time float64, appAnimationLevel ...txcontracts.AnimationLevel) bool {
	level := txcontracts.AnimationLevelFull
	if len(appAnimationLevel) > 0 && appAnimationLevel[0] != "" {
		level = appAnimationLevel[0]
	}
	if a.Duration == 0 || level == txcontracts.AnimationLevelNone ||
		(level == txcontracts.AnimationLevelBasic && a.Level == txcontracts.AnimationLevelFull) {
		if err := animatorSetAttribute(a.Obj, a.Attribute, a.FinalValue); err != nil {
			panic(err)
		}
		return true
	}

	factor := math.Min(1.0, (time-a.StartTime)/a.Duration)
	easing := a.Easing
	if easing == nil {
		easing = txpycompat.Easing[txpycompat.DefaultEasing]
	}
	easedFactor := easing(factor)

	var value any
	if factor == 1.0 {
		value = a.FinalValue
	} else {
		value = animatorBlendValue(a.StartValue, a.EndValue, factor, easedFactor, easing)
	}
	if err := animatorSetAttribute(a.Obj, a.Attribute, value); err != nil {
		panic(err)
	}
	return factor >= 1
}

// animatorBlendValue computes the interpolated value for an animation step
// that has not yet completed.
func animatorBlendValue(startValue, endValue any, factor, easedFactor float64, easing func(float64) float64) any {
	if animatable, ok := startValue.(Animatable); ok {
		end, ok := endValue.(Animatable)
		if !ok {
			panic(NewAnimationError("end_value must be animatable"))
		}
		return animatable.Blend(end, easedFactor)
	}
	if blended, ok := animatorBlend(startValue, endValue, easedFactor); ok {
		return blended
	}
	start, okStart := animatorNumber(startValue)
	if !okStart {
		panic(NewAnimationError(fmt.Sprintf("`start_value` must be float, not %v", startValue)))
	}
	end, okEnd := animatorNumber(endValue)
	if !okEnd {
		panic(NewAnimationError(fmt.Sprintf("`end_value` must be float, not %v", endValue)))
	}
	if end > start {
		return start + (end-start)*easing(factor)
	}
	return end + (start-end)*(1-easing(factor))
}

// InvokeCallback calls OnComplete if one is provided (Python's
// Animation.invoke_callback).
func (a *SimpleAnimation) InvokeCallback() {
	if a.OnComplete != nil {
		a.OnComplete()
	}
}

// OnCompleteCallback returns the completion callback (used by the animator).
func (a *SimpleAnimation) OnCompleteCallback() func() { return a.OnComplete }

// Stop stops the animation (Python's SimpleAnimation.stop). When complete is
// true (the default) the attribute is set to EndValue; OnComplete is invoked
// regardless.
func (a *SimpleAnimation) Stop(complete ...bool) {
	shouldComplete := true
	if len(complete) > 0 {
		shouldComplete = complete[0]
	}
	if shouldComplete {
		if err := animatorSetAttribute(a.Obj, a.Attribute, a.EndValue); err != nil {
			panic(err)
		}
	}
	a.InvokeCallback()
}

// Equal reports whether two animations animate the same final value for the
// same duration (Python's SimpleAnimation.__eq__).
func (a *SimpleAnimation) Equal(other any) bool {
	otherAnimation, ok := other.(*SimpleAnimation)
	if !ok {
		return false
	}
	return txcss.StyleRuleValuesEqual(a.FinalValue, otherAnimation.FinalValue) &&
		a.Duration == otherAnimation.Duration
}

// ---------------------------------------------------------------------------
// Attribute access (getattr / setattr)
// ---------------------------------------------------------------------------

// AnimatedAttributeHost may be implemented by objects that expose animatable
// attributes by name. It is the explicit Go counterpart of Python's
// getattr/setattr on an animated object.
type AnimatedAttributeHost interface {
	// GetAnimatedAttribute returns the named attribute and whether it exists.
	GetAnimatedAttribute(attribute string) (any, bool)
	// SetAnimatedAttribute sets the named attribute.
	SetAnimatedAttribute(attribute string, value any) error
}

// animatorStylesBase returns the StylesBase behind a style object.
func animatorStylesBase(obj any) (*txcss.StylesBase, bool) {
	switch typed := obj.(type) {
	case *txcss.RenderStyles:
		if typed == nil {
			return nil, false
		}
		return &typed.StylesBase, true
	case *txcss.StylesBase:
		if typed == nil {
			return nil, false
		}
		return typed, true
	}
	return nil, false
}

// animatorGoName converts a Python snake_case attribute name to an exported Go
// identifier (window_virtual_size -> WindowVirtualSize).
func animatorGoName(attribute string) string {
	trimmed := strings.TrimLeft(attribute, "_")
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "_")
	var builder strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(part)
		runes[0] = unicode.ToUpper(runes[0])
		builder.WriteString(string(runes))
	}
	return builder.String()
}

// animatorField returns a settable/readable field by Go name, exact name or
// case-insensitive name.
func animatorField(value reflect.Value, attribute string) (reflect.Value, bool) {
	value = animatorDerefStruct(value)
	if !value.IsValid() || value.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	valueType := value.Type()
	candidates := []string{}
	if goName := animatorGoName(attribute); goName != "" {
		candidates = append(candidates, goName)
	}
	candidates = append(candidates, attribute)
	for _, name := range candidates {
		if field, ok := valueType.FieldByName(name); ok {
			// FieldByName returns promoted fields too.
			fieldValue, ok := animatorFieldByIndex(value, field.Index)
			if ok {
				return fieldValue, true
			}
		}
	}
	lower := strings.ToLower(attribute)
	for index := 0; index < valueType.NumField(); index++ {
		fieldInfo := valueType.Field(index)
		if !fieldInfo.IsExported() {
			continue
		}
		if strings.ToLower(fieldInfo.Name) == lower {
			return value.Field(index), true
		}
	}
	return reflect.Value{}, false
}

// animatorFieldByIndex resolves a (possibly promoted) field index.
func animatorFieldByIndex(value reflect.Value, index []int) (reflect.Value, bool) {
	for _, step := range index {
		value = animatorDerefValue(value)
		if !value.IsValid() || value.Kind() != reflect.Struct || step >= value.NumField() {
			return reflect.Value{}, false
		}
		value = value.Field(step)
	}
	return value, true
}

// animatorDerefValue follows pointers and interfaces, returning an invalid
// value for nil pointers.
func animatorDerefValue(value reflect.Value) reflect.Value {
	for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
		if value.IsNil() {
			return reflect.Value{}
		}
		value = value.Elem()
	}
	return value
}

// animatorDerefStruct dereferences to a struct value when possible.
func animatorDerefStruct(value reflect.Value) reflect.Value {
	value = animatorDerefValue(value)
	if !value.IsValid() {
		return reflect.Value{}
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return value
}

// animatorIsReactiveField reports whether a field holds a *Reactive[T].
func animatorIsReactiveField(field reflect.Value) bool {
	if !field.IsValid() {
		return false
	}
	return strings.Contains(field.Type().String(), "Reactive[")
}

// animatorReactiveGet reads a *Reactive[T] field through its Get method.
func animatorReactiveGet(field reflect.Value) (any, bool) {
	if !animatorIsReactiveField(field) || (field.Kind() == reflect.Pointer && field.IsNil()) {
		return nil, false
	}
	method := field.MethodByName("Get")
	if !method.IsValid() || method.Type().NumIn() != 0 || method.Type().NumOut() != 1 {
		return nil, false
	}
	results := method.Call(nil)
	return results[0].Interface(), true
}

// animatorReactiveSet writes a *Reactive[T] field through its Set method.
func animatorReactiveSet(field reflect.Value, value any) (bool, error) {
	if !animatorIsReactiveField(field) || (field.Kind() == reflect.Pointer && field.IsNil()) {
		return false, nil
	}
	method := field.MethodByName("Set")
	if !method.IsValid() || method.Type().NumIn() != 1 {
		return false, nil
	}
	converted, err := animatorConvertValue(value, method.Type().In(0))
	if err != nil {
		return true, err
	}
	results, err := animatorSafeCall(method, []reflect.Value{converted})
	if err != nil {
		return true, err
	}
	if len(results) == 1 {
		if errValue, ok := results[0].Interface().(error); ok && errValue != nil {
			return true, errValue
		}
	}
	return true, nil
}

// animatorLookupMethod finds a method on obj (including pointer-receiver
// methods when obj is addressable).
func animatorLookupMethod(obj any, names ...string) (reflect.Value, bool) {
	if obj == nil {
		return reflect.Value{}, false
	}
	value := reflect.ValueOf(obj)
	for _, name := range names {
		if method := value.MethodByName(name); method.IsValid() {
			return method, true
		}
	}
	if value.Kind() != reflect.Pointer && value.CanAddr() {
		pointer := value.Addr()
		for _, name := range names {
			if method := pointer.MethodByName(name); method.IsValid() {
				return method, true
			}
		}
	}
	// Pointer-receiver methods on non-addressable values: use a copy so
	// read-only getters still work (setters cannot mutate the copy, so they
	// are skipped by callers that need mutation).
	if value.Kind() != reflect.Pointer {
		copied := reflect.New(value.Type())
		copied.Elem().Set(value)
		for _, name := range names {
			if method := copied.MethodByName(name); method.IsValid() {
				return method, true
			}
		}
	}
	return reflect.Value{}, false
}

// animatorGetterNames returns candidate getter method names for attribute.
func animatorGetterNames(attribute string) []string {
	names := []string{}
	if goName := animatorGoName(attribute); goName != "" {
		names = append(names, "Get"+goName, goName)
	}
	names = append(names, attribute)
	if attribute != "" {
		capitalized := strings.ToUpper(attribute[:1]) + attribute[1:]
		names = append(names, "Get"+capitalized, capitalized, "get_"+attribute)
	}
	return names
}

// animatorSetterNames returns candidate setter method names for attribute.
func animatorSetterNames(attribute string) []string {
	names := []string{}
	if goName := animatorGoName(attribute); goName != "" {
		names = append(names, "Set"+goName)
	}
	names = append(names, "Set"+strings.ToUpper(attribute[:1])+attribute[1:], "set_"+attribute)
	return names
}

// animatorGetAttribute reads an attribute using Python getattr semantics.
func animatorGetAttribute(obj any, attribute string) (any, error) {
	if obj == nil {
		return nil, txtexterrors.NewDOMAttributeError(fmt.Sprintf(
			"%s object has no attribute %s", txpycompat.StrRepr("NoneType"), txpycompat.StrRepr(attribute),
		))
	}
	if host, ok := obj.(AnimatedAttributeHost); ok {
		if value, exists := host.GetAnimatedAttribute(attribute); exists {
			return value, nil
		}
		return nil, animatorMissingAttribute(obj, attribute)
	}
	if base, ok := animatorStylesBase(obj); ok {
		if property, found := txcss.StylePropertyByName[attribute]; found {
			return property.GetProperty(base), nil
		}
	}
	// Getter method.
	if method, ok := animatorLookupMethod(obj, animatorGetterNames(attribute)...); ok {
		if result, handled, err := animatorGetByMethod(method); handled {
			return result, err
		}
	}
	// Struct field (including reactive descriptors).
	value := reflect.ValueOf(obj)
	if field, ok := animatorField(value, attribute); ok {
		if animatorIsReactiveField(field) {
			if reactiveValue, ok := animatorReactiveGet(field); ok {
				return reactiveValue, nil
			}
		}
		if field.CanInterface() {
			return field.Interface(), nil
		}
	}
	return nil, animatorMissingAttribute(obj, attribute)
}

// animatorGetByMethod calls a reflected zero-argument getter method. The
// handled result reports whether the method signature was usable.
func animatorGetByMethod(method reflect.Value) (any, bool, error) {
	methodType := method.Type()
	if methodType.NumIn() != 0 || methodType.NumOut() < 1 {
		return nil, false, nil
	}
	results, err := animatorSafeCall(method, nil)
	if err != nil {
		return nil, true, err
	}
	if len(results) == 2 {
		if errValue, ok := results[1].Interface().(error); ok {
			if errValue != nil {
				return nil, true, errValue
			}
			return results[0].Interface(), true, nil
		}
	}
	return results[0].Interface(), true, nil
}

// animatorMissingAttribute builds the AttributeError-style error.
func animatorMissingAttribute(obj any, attribute string) error {
	return txtexterrors.NewDOMAttributeError(fmt.Sprintf(
		"Can't animate attribute %s on %v; attribute does not exist",
		txpycompat.StrRepr(attribute), obj,
	))
}

// animatorHasAttribute reports whether obj has the named attribute (Python's
// hasattr).
func animatorHasAttribute(obj any, attribute string) bool {
	if obj == nil {
		return false
	}
	if host, ok := obj.(AnimatedAttributeHost); ok {
		_, exists := host.GetAnimatedAttribute(attribute)
		return exists
	}
	if base, ok := animatorStylesBase(obj); ok {
		if _, found := txcss.StylePropertyByName[attribute]; found {
			_ = base
			return true
		}
	}
	if method, ok := animatorLookupMethod(obj, animatorGetterNames(attribute)...); ok {
		methodType := method.Type()
		if methodType.NumIn() == 0 && methodType.NumOut() >= 1 {
			return true
		}
	}
	if field, ok := animatorField(reflect.ValueOf(obj), attribute); ok {
		if animatorIsReactiveField(field) {
			_, ok := animatorReactiveGet(field)
			return ok
		}
		return true
	}
	return false
}

// animatorSetAttribute sets an attribute using Python setattr semantics.
func animatorSetAttribute(obj any, attribute string, value any) error {
	if obj == nil {
		return txtexterrors.NewDOMAttributeError(fmt.Sprintf(
			"%s object has no attribute %s", txpycompat.StrRepr("NoneType"), txpycompat.StrRepr(attribute),
		))
	}
	if host, ok := obj.(AnimatedAttributeHost); ok {
		return host.SetAnimatedAttribute(attribute, value)
	}
	if base, ok := animatorStylesBase(obj); ok {
		if property, found := txcss.StylePropertyByName[attribute]; found {
			return property.SetProperty(base, value)
		}
	}
	// Setter method.
	if method, ok := animatorLookupMethod(obj, animatorSetterNames(attribute)...); ok {
		if handled, err := animatorSetByMethod(method, value); handled {
			return err
		}
	}
	// Struct field.
	valueReflect := reflect.ValueOf(obj)
	field, ok := animatorField(valueReflect, attribute)
	if !ok {
		return animatorMissingAttribute(obj, attribute)
	}
	if animatorIsReactiveField(field) {
		handled, err := animatorReactiveSet(field, value)
		if handled {
			return err
		}
	}
	if !field.CanSet() {
		return animatorMissingAttribute(obj, attribute)
	}
	converted, err := animatorConvertValue(value, field.Type())
	if err != nil {
		return err
	}
	field.Set(converted)
	return nil
}

// animatorSetByMethod calls a reflected one-argument setter method. The
// handled result reports whether the method signature was usable.
func animatorSetByMethod(method reflect.Value, value any) (bool, error) {
	methodType := method.Type()
	if methodType.NumIn() != 1 {
		return false, nil
	}
	converted, err := animatorConvertValue(value, methodType.In(0))
	if err != nil {
		return true, err
	}
	results, err := animatorSafeCall(method, []reflect.Value{converted})
	if err != nil {
		return true, err
	}
	if len(results) == 1 {
		if errValue, ok := results[0].Interface().(error); ok && errValue != nil {
			return true, errValue
		}
	}
	return true, nil
}

// animatorSafeCall calls a reflected function, converting panics to errors.
func animatorSafeCall(fn reflect.Value, args []reflect.Value) (results []reflect.Value, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
			results = nil
		}
	}()
	return fn.Call(args), nil
}

// animatorConvertValue converts value for assignment to targetType.
func animatorConvertValue(value any, targetType reflect.Type) (reflect.Value, error) {
	if targetType == nil {
		return reflect.Value{}, fmt.Errorf("invalid target type")
	}
	if value == nil {
		switch targetType.Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
			return reflect.Zero(targetType), nil
		default:
			return reflect.Value{}, fmt.Errorf("cannot assign nil to %s", targetType)
		}
	}
	rv := reflect.ValueOf(value)
	if rv.Type().AssignableTo(targetType) {
		return rv, nil
	}
	// Allow *T -> T.
	if rv.Kind() == reflect.Pointer && !rv.IsNil() && rv.Elem().Type().AssignableTo(targetType) {
		return rv.Elem(), nil
	}
	// Allow T -> *T.
	if targetType.Kind() == reflect.Pointer && rv.Type().AssignableTo(targetType.Elem()) {
		pointer := reflect.New(targetType.Elem())
		pointer.Elem().Set(rv)
		return pointer, nil
	}
	if animatorCanConvert(rv.Type(), targetType) {
		return rv.Convert(targetType), nil
	}
	return reflect.Value{}, fmt.Errorf("cannot assign %T to %s", value, targetType)
}

// animatorIsNumericKind reports whether kind is a Go numeric kind.
func animatorIsNumericKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

// animatorCanConvert reports whether src may be converted to dst safely.
func animatorCanConvert(src, dst reflect.Type) bool {
	if src.AssignableTo(dst) {
		return true
	}
	if animatorIsNumericKind(src.Kind()) && animatorIsNumericKind(dst.Kind()) {
		return true
	}
	if src.Kind() == dst.Kind() && src.ConvertibleTo(dst) {
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Value helpers
// ---------------------------------------------------------------------------

// animatorNumber converts a numeric value to float64.
func animatorNumber(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case uintptr:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	}
	rv := reflect.ValueOf(value)
	if rv.IsValid() {
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return float64(rv.Int()), true
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return float64(rv.Uint()), true
		case reflect.Float32, reflect.Float64:
			return rv.Float(), true
		}
	}
	return 0, false
}

// animatorIsNumber reports whether value is a number (Python int/float).
func animatorIsNumber(value any) bool {
	_, ok := animatorNumber(value)
	return ok
}

// animatorFindBlendMethod returns the Blend method of value, if any.
func animatorFindBlendMethod(value any) (reflect.Value, bool) {
	if value == nil {
		return reflect.Value{}, false
	}
	rv := reflect.ValueOf(value)
	if method := rv.MethodByName("Blend"); method.IsValid() {
		return method, true
	}
	if rv.Kind() != reflect.Pointer {
		pointer := reflect.New(rv.Type())
		pointer.Elem().Set(rv)
		if method := pointer.MethodByName("Blend"); method.IsValid() {
			return method, true
		}
	}
	return reflect.Value{}, false
}

// animatorIsAnimatable reports whether value satisfies Python's Animatable
// Protocol (has a blend method).
func animatorIsAnimatable(value any) bool {
	if _, ok := value.(Animatable); ok {
		return true
	}
	method, ok := animatorFindBlendMethod(value)
	if !ok {
		return false
	}
	return method.Type().NumIn() >= 2
}

// animatorBlend blends start towards end by factor, returning ok=false when
// neither value is animatable.
func animatorBlend(start, end any, factor float64) (any, bool) {
	if animatable, ok := start.(Animatable); ok {
		destination, ok := end.(Animatable)
		if !ok {
			return nil, false
		}
		return animatable.Blend(destination, factor), true
	}
	method, ok := animatorFindBlendMethod(start)
	if !ok {
		return nil, false
	}
	methodType := method.Type()
	if methodType.NumIn() < 2 || end == nil {
		return nil, false
	}
	destination, err := animatorConvertValue(end, methodType.In(0))
	if err != nil {
		return nil, false
	}
	factorValue, err := animatorConvertValue(factor, methodType.In(1))
	if err != nil {
		return nil, false
	}
	results, err := animatorSafeCall(method, []reflect.Value{destination, factorValue})
	if err != nil || len(results) == 0 {
		return nil, false
	}
	return results[0].Interface(), true
}

// animatorGetDistanceTo calls value.get_distance_to(start_value), if present.
func animatorGetDistanceTo(value, startValue any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	method, ok := animatorLookupMethod(value, "GetDistanceTo", "DistanceTo", "get_distance_to")
	if !ok || method.Type().NumIn() != 1 || method.Type().NumOut() < 1 {
		return 0, false
	}
	argument, err := animatorConvertValue(startValue, method.Type().In(0))
	if err != nil {
		return 0, false
	}
	results, err := animatorSafeCall(method, []reflect.Value{argument})
	if err != nil || len(results) == 0 {
		return 0, false
	}
	return animatorNumber(results[0].Interface())
}

// animatorResolveEasing resolves a string easing name or function.
func animatorResolveEasing(easing any) (EasingFunction, error) {
	if easing == nil {
		return txpycompat.Easing[txpycompat.DefaultEasing], nil
	}
	if fn, ok := easing.(func(float64) float64); ok {
		if fn == nil {
			return txpycompat.Easing[txpycompat.DefaultEasing], nil
		}
		return fn, nil
	}
	if name, ok := easing.(string); ok {
		fn, found := txpycompat.Easing[name]
		if !found {
			return nil, fmt.Errorf("unknown easing %q", name)
		}
		return fn, nil
	}
	rv := reflect.ValueOf(easing)
	if rv.Kind() == reflect.Func && rv.Type().NumIn() == 1 && rv.Type().NumOut() == 1 &&
		rv.Type().In(0).Kind() == reflect.Float64 && rv.Type().Out(0).Kind() == reflect.Float64 {
		return func(x float64) float64 {
			results := rv.Call([]reflect.Value{reflect.ValueOf(x)})
			return results[0].Float()
		}, nil
	}
	return nil, NewAnimationError(fmt.Sprintf("easing must be a function or easing name, not %T", easing))
}

// animatorParseValue parses a string value for an attribute whose current
// value has a parse method (Python BoundAnimator.__call__).
func animatorParseValue(startValue, value any) (any, error) {
	text, ok := value.(string)
	if !ok {
		return value, nil
	}
	switch typed := startValue.(type) {
	case txcolor.Color:
		return typed.Parse(text)
	case *txcolor.Color:
		if typed != nil {
			return typed.Parse(text)
		}
	case txcssscalar.Scalar:
		return txcssscalar.ParseScalar(text)
	case *txcssscalar.Scalar:
		if typed != nil {
			return txcssscalar.ParseScalar(text)
		}
	}
	method, found := animatorLookupMethod(startValue, "Parse", "parse")
	if !found {
		return value, nil
	}
	methodType := method.Type()
	if methodType.NumIn() != 1 || methodType.NumOut() == 0 {
		return value, nil
	}
	argument, err := animatorConvertValue(text, methodType.In(0))
	if err != nil {
		return value, nil //nolint:nilerr // an unconvertible string is returned unparsed
	}
	results, err := animatorSafeCall(method, []reflect.Value{argument})
	if err != nil {
		return nil, err
	}
	if len(results) >= 2 {
		if errValue, ok := results[1].Interface().(error); ok {
			if errValue != nil {
				return nil, errValue
			}
			return results[0].Interface(), nil
		}
	}
	return results[0].Interface(), nil
}

// ---------------------------------------------------------------------------
// Animator app integration helpers
// ---------------------------------------------------------------------------

// AnimatorApp is the subset of App used by Animator. MessagePump implements
// it; an App embedding a MessagePump satisfies it automatically.
type AnimatorApp interface {
	SetTimer(delay float64, callback func(), options ...TimerOption) *Timer
	CallLater(callback func()) bool
}

// animatorCallLater schedules callback with app.call_later, falling back to
// calling it directly when the app cannot schedule callbacks.
func animatorCallLater(app any, callback func()) {
	if callback == nil {
		return
	}
	if app == nil {
		callback()
		return
	}
	if host, ok := app.(AnimatorApp); ok {
		host.CallLater(callback)
		return
	}
	if method, ok := animatorLookupMethod(app, "CallLater", "call_later"); ok {
		methodType := method.Type()
		if methodType.NumIn() >= 1 {
			if argument, err := animatorConvertValue(callback, methodType.In(0)); err == nil {
				if _, err := animatorSafeCall(method, []reflect.Value{argument}); err == nil {
					return
				}
			}
		}
	}
	callback()
}

// animatorSetTimer schedules callback after delay using the app's set_timer,
// falling back to a standalone one-shot Timer.
func (a *Animator) setTimer(delay float64, callback func()) *Timer {
	if a.App != nil {
		if timer, handled := animatorAppSetTimer(a.App, delay, callback); handled {
			return timer
		}
	}
	timer := NewTimer(nil, delay, WithTimerName("AnimatorDelay"), WithTimerCallback(callback), WithTimerRepeat(0))
	timer.Start()
	return timer
}

// animatorAppSetTimer asks app to create a timer, returning the timer and
// whether the app handled the request.
func animatorAppSetTimer(app any, delay float64, callback func()) (*Timer, bool) {
	if host, ok := app.(AnimatorApp); ok {
		return host.SetTimer(delay, callback), true
	}
	method, ok := animatorLookupMethod(app, "SetTimer", "set_timer")
	if !ok {
		return nil, false
	}
	methodType := method.Type()
	if methodType.NumIn() < 2 {
		return nil, false
	}
	delayValue, errDelay := animatorConvertValue(delay, methodType.In(0))
	callbackValue, errCallback := animatorConvertValue(callback, methodType.In(1))
	if errDelay != nil || errCallback != nil || (!methodType.IsVariadic() && methodType.NumIn() != 2) {
		return nil, false
	}
	results, err := animatorSafeCall(method, []reflect.Value{delayValue, callbackValue})
	if err != nil {
		return nil, false
	}
	if len(results) >= 1 && results[0].Kind() == reflect.Pointer && !results[0].IsNil() {
		if timer, ok := results[0].Interface().(*Timer); ok {
			return timer, true
		}
	}
	return nil, true
}

// animatorHandleException forwards err to the app's exception handler.
func animatorHandleException(app any, err error) {
	if err == nil || app == nil {
		return
	}
	if handler, ok := app.(interface{ HandleException(error) }); ok {
		handler.HandleException(err)
		return
	}
	if host, ok := app.(AppHost); ok {
		host.HandleException(err)
		return
	}
	if method, ok := animatorLookupMethod(app, "HandleException", "_handle_exception"); ok {
		animatorCallExceptionMethod(method, err)
	}
}

// animatorCallExceptionMethod calls a reflected exception handler method.
func animatorCallExceptionMethod(method reflect.Value, err error) {
	if method.Type().NumIn() != 1 {
		return
	}
	argument, convErr := animatorConvertValue(err, method.Type().In(0))
	if convErr != nil {
		return
	}
	_, _ = animatorSafeCall(method, []reflect.Value{argument})
}

// animatorMemberValue reads a zero-argument method or exported field from obj.
func animatorMemberValue(obj any, names ...string) (reflect.Value, bool) {
	if obj == nil {
		return reflect.Value{}, false
	}
	if method, ok := animatorLookupMethod(obj, names...); ok {
		methodType := method.Type()
		if methodType.NumIn() == 0 && methodType.NumOut() >= 1 {
			results, err := animatorSafeCall(method, nil)
			if err == nil && len(results) >= 1 {
				return results[0], true
			}
		}
	}
	value := reflect.ValueOf(obj)
	value = animatorDerefValue(value)
	if value.IsValid() && value.Kind() == reflect.Struct {
		for _, name := range names {
			if field := value.FieldByName(name); field.IsValid() && field.CanInterface() {
				return field, true
			}
		}
	}
	return reflect.Value{}, false
}

// animatorCallVoidMethod calls a zero-argument method on obj if present.
func animatorCallVoidMethod(obj any, names ...string) {
	method, ok := animatorLookupMethod(obj, names...)
	if !ok || method.Type().NumIn() != 0 {
		return
	}
	_, _ = animatorSafeCall(method, nil)
}

// normalizeAnimationLevel maps a string-ish level to a valid AnimationLevel.
func normalizeAnimationLevel(level txcontracts.AnimationLevel) txcontracts.AnimationLevel {
	switch level {
	case txcontracts.AnimationLevelNone, txcontracts.AnimationLevelBasic, txcontracts.AnimationLevelFull:
		return level
	default:
		return getTextualAnimations()
	}
}

// animatorAppAnimationLevel reads app.animation_level (falling back to the
// TEXTUAL_ANIMATIONS constant when no app is available).
func animatorAppAnimationLevel(app any) txcontracts.AnimationLevel {
	if app == nil {
		return getTextualAnimations()
	}
	if provider, ok := app.(interface {
		AnimationLevel() txcontracts.AnimationLevel
	}); ok {
		return normalizeAnimationLevel(provider.AnimationLevel())
	}
	if provider, ok := app.(interface {
		GetAnimationLevel() txcontracts.AnimationLevel
	}); ok {
		return normalizeAnimationLevel(provider.GetAnimationLevel())
	}
	if value, ok := animatorMemberValue(app, "AnimationLevel", "GetAnimationLevel"); ok {
		if level, ok := value.Interface().(txcontracts.AnimationLevel); ok {
			return normalizeAnimationLevel(level)
		}
		if text, ok := value.Interface().(string); ok {
			return normalizeAnimationLevel(txcontracts.AnimationLevel(text))
		}
	}
	return getTextualAnimations()
}

// ---------------------------------------------------------------------------
// Animation keys
// ---------------------------------------------------------------------------

// AnimationKey identifies an animation: the id of the object and the attribute
// being animated (Python's AnimationKey = tuple[int, str]).
type AnimationKey struct {
	// ObjectID is the identity of the animated object.
	ObjectID uintptr
	// Attribute is the animated attribute name.
	Attribute string
}

// animatorObjectID returns a stable identity for pointer-like objects.
func animatorObjectID(obj any) uintptr {
	if obj == nil {
		return 0
	}
	value := reflect.ValueOf(obj)
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return 0
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		if value.IsNil() {
			return 0
		}
		return value.Pointer()
	case reflect.Slice:
		if value.IsNil() {
			return 0
		}
		return value.Pointer()
	}
	return 0
}

// makeAnimationKey builds the animation key for obj and attribute.
func makeAnimationKey(obj any, attribute string) AnimationKey {
	return AnimationKey{ObjectID: animatorObjectID(obj), Attribute: attribute}
}

// ---------------------------------------------------------------------------
// BoundAnimator
// ---------------------------------------------------------------------------

// AnimatorBinding is the concrete bound animator returned by Animator.Bind
// (Python's BoundAnimator). It implements the BoundAnimator interface declared
// in css_styles.go.
type AnimatorBinding struct {
	animator *Animator
	obj      any
}

// Animator returns the animator this binding belongs to.
func (b *AnimatorBinding) Animator() *Animator {
	if b == nil {
		return nil
	}
	return b.animator
}

// Object returns the object this binding animates.
func (b *AnimatorBinding) Object() any {
	if b == nil {
		return nil
	}
	return b.obj
}

// Animate animates an attribute (Python's BoundAnimator.__call__). It
// implements the BoundAnimator interface; errors panic, mirroring Python
// exceptions raised by the callable. Use AnimateChecked for error returns.
func (b *AnimatorBinding) Animate(attribute string, value any, options txcss.AnimateOptions) {
	if err := b.AnimateChecked(attribute, value, options); err != nil {
		panic(err)
	}
}

// AnimateChecked is Animate returning an error instead of panicking.
func (b *AnimatorBinding) AnimateChecked(attribute string, value any, options txcss.AnimateOptions) error {
	if b == nil || b.animator == nil {
		return NewAnimationError("bound animator has no animator")
	}
	startValue, err := animatorGetAttribute(b.obj, attribute)
	if err != nil {
		return err
	}
	parsed, err := animatorParseValue(startValue, value)
	if err != nil {
		return err
	}
	return b.animator.animateWithOptions(b.obj, attribute, parsed, options)
}

// Call animates an attribute using functional options (a Go-idiomatic
// convenience over Animate).
func (b *AnimatorBinding) Call(attribute string, value any, options ...txcss.AnimateOption) error {
	config := txcss.DefaultAnimateOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return b.AnimateChecked(attribute, value, config)
}

// ---------------------------------------------------------------------------
// Animator
// ---------------------------------------------------------------------------

// animatorSchedule is a delayed animation waiting for its timer to fire.
type animatorSchedule struct {
	timer *Timer
	run   func() error
	once  sync.Once
	err   error
}

// runOnce invokes the scheduled animation callback at most once.
func (s *animatorSchedule) runOnce() error {
	var err error
	s.once.Do(func() {
		if s.run != nil {
			err = s.run()
			s.err = err
		}
	})
	return err
}

// Animator manages updates to attributes over time (Python's Animator).
type Animator struct {
	// App is the application that owns the animator.
	App any
	// FramesPerSecond is the number of animation frames per second.
	FramesPerSecond int
	// TimeFunc returns the current time in seconds. When nil the package
	// GetTime function is used. It is the Go counterpart of overriding
	// _get_time in tests.
	TimeFunc func() float64
	// RecordAnimation is called when an attribute is about to be animated
	// (Python's _record_animation hook).
	RecordAnimation func(attribute string)

	mu             sync.Mutex
	animations     map[AnimationKey]Animation
	animationOrder []AnimationKey
	scheduled      map[AnimationKey]*animatorSchedule
	timer          *Timer
	idleEvent      *animatorEvent
	completeEvent  *animatorEvent
}

// NewAnimator creates an Animator for app (Python's Animator(app,
// frames_per_second=60)).
func NewAnimator(app any, framesPerSecond ...int) *Animator {
	fps := 60
	if len(framesPerSecond) > 0 {
		fps = framesPerSecond[0]
	}
	if fps == 0 {
		panic("float division by zero")
	}
	animator := &Animator{
		App:             app,
		FramesPerSecond: fps,
		animations:      map[AnimationKey]Animation{},
		scheduled:       map[AnimationKey]*animatorSchedule{},
		idleEvent:       newAnimatorEvent(false),
		completeEvent:   newAnimatorEvent(false),
	}
	var target txcontracts.MessageTarget
	if messageTarget, ok := app.(txcontracts.MessageTarget); ok {
		target = messageTarget
	}
	animator.timer = NewTimer(
		target,
		1.0/float64(fps),
		WithTimerName("Animator"),
		WithTimerCallback(animator.Call),
		WithTimerPause(true),
		WithTimerErrorHandler(func(err error) { animatorHandleException(app, err) }),
	)
	return animator
}

// Start starts the animator task (Python's Animator.start).
func (a *Animator) Start() {
	if a == nil {
		return
	}
	a.idleEvent.Set()
	a.completeEvent.Set()
	if a.timer != nil {
		a.timer.Start()
	}
}

// Stop stops the animator task (Python's Animator.stop).
func (a *Animator) Stop() {
	if a == nil {
		return
	}
	if a.timer != nil {
		a.timer.Stop()
	}
	a.idleEvent.Set()
	a.completeEvent.Set()
}

// Bind binds the animator to obj and returns a BoundAnimator (Python's
// Animator.bind).
func (a *Animator) Bind(obj any) *AnimatorBinding {
	return &AnimatorBinding{animator: a, obj: obj}
}

// IsBeingAnimated reports whether obj/attribute has an ongoing or scheduled
// animation (Python's Animator.is_being_animated).
func (a *Animator) IsBeingAnimated(obj any, attribute string) bool {
	if a == nil {
		return false
	}
	key := makeAnimationKey(obj, attribute)
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.animations[key]; ok {
		return true
	}
	_, ok := a.scheduled[key]
	return ok
}

// recordAnimation calls the _record_animation hook.
func (a *Animator) recordAnimation(attribute string) {
	if a.RecordAnimation != nil {
		a.RecordAnimation(attribute)
	}
}

// Animate animates an attribute to a new value (Python's Animator.animate).
//
// The options correspond to the Python keyword arguments final_value,
// duration, speed, easing, delay, on_complete and level. Exactly one of
// duration or speed must be supplied.
func (a *Animator) Animate(obj any, attribute string, value any, options ...txcss.AnimateOption) error {
	config := txcss.DefaultAnimateOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return a.animateWithOptions(obj, attribute, value, config)
}

// animateWithOptions implements Animator.animate with resolved options.
func (a *Animator) animateWithOptions(obj any, attribute string, value any, config txcss.AnimateOptions) error {
	if a == nil {
		return NewAnimationError("animator is nil")
	}
	a.recordAnimation(attribute)
	if config.Delay > 0 {
		key := makeAnimationKey(obj, attribute)
		a.completeEvent.Clear()
		schedule := &animatorSchedule{
			run: func() error {
				return a.animateNow(obj, attribute, value, config)
			},
		}
		a.mu.Lock()
		a.scheduled[key] = schedule
		a.mu.Unlock()
		timer := a.setTimer(config.Delay, func() {
			if err := schedule.runOnce(); err != nil {
				animatorHandleException(a.App, err)
			}
		})
		a.mu.Lock()
		if a.scheduled[key] == schedule {
			schedule.timer = timer
		}
		a.mu.Unlock()
		return nil
	}
	return a.animateNow(obj, attribute, value, config)
}

// animateNow starts an animation immediately (Python's Animator._animate).
func (a *Animator) animateNow(obj any, attribute string, value any, config txcss.AnimateOptions) error {
	if !animatorHasAttribute(obj, attribute) {
		return animatorMissingAttribute(obj, attribute)
	}
	if (config.Duration == nil) == (config.Speed == nil) {
		return NewAnimationError("An Animation should have a duration OR a speed")
	}

	key := makeAnimationKey(obj, attribute)
	a.mu.Lock()
	delete(a.scheduled, key)
	a.mu.Unlock()

	finalValue := value
	if config.HasFinalValue {
		finalValue = config.FinalValue
	}

	startTime := a.getTime()
	easing, err := animatorResolveEasing(config.Easing)
	if err != nil {
		return err
	}
	level := config.Level
	if level == "" {
		level = txcontracts.AnimationLevelFull
	}

	var call func(name string, start, target any, started float64, options txcss.ScalarAnimationOptions) (Animation, error)
	if base, ok := animatorStylesBase(obj); ok {
		call = func(attr string, start, target any, started float64, options txcss.ScalarAnimationOptions) (Animation, error) {
			produced, animationErr := base.TextualAnimation(attr, start, target, started, options)
			if animationErr != nil || produced == nil {
				return nil, animationErr
			}
			return produced, nil
		}
	} else if provider, ok := obj.(TextualAnimationProvider); ok {
		call = func(attr string, start, target any, started float64, options txcss.ScalarAnimationOptions) (Animation, error) {
			produced, animationErr := provider.TextualAnimation(attr, start, target, started, options)
			if animationErr != nil || produced == nil {
				return nil, animationErr
			}
			return produced, nil
		}
	}
	var animation Animation
	if call != nil {
		animation, err = animatorCallTextualAnimation(call, obj, attribute, value, startTime, config, easing, level)
		if err != nil {
			return err
		}
	}
	if animation == nil {
		var earlyReturn bool
		animation, earlyReturn, err = a.createSimpleAnimation(obj, attribute, value, finalValue, startTime, config, easing, level, key)
		if err != nil {
			return err
		}
		if earlyReturn {
			return nil
		}
	}

	a.mu.Lock()
	current := a.animations[key]
	if current == nil {
		a.animationOrder = append(a.animationOrder, key)
	}
	a.animations[key] = animation
	a.mu.Unlock()

	if current != nil {
		if callback := animationOnComplete(current); callback != nil {
			animatorCallLater(a.App, callback)
		}
	}
	if a.timer != nil {
		a.timer.Resume()
	}
	a.idleEvent.Clear()
	a.completeEvent.Clear()
	return nil
}

// animatorScalarAnimationOptions builds the options passed to a
// TextualAnimation hook.
func animatorScalarAnimationOptions(config txcss.AnimateOptions, easing EasingFunction, level txcontracts.AnimationLevel) txcss.ScalarAnimationOptions {
	return txcss.ScalarAnimationOptions{
		Duration:   config.Duration,
		Speed:      config.Speed,
		Easing:     easing,
		OnComplete: config.OnComplete,
		Level:      level,
	}
}

// animatorCallTextualAnimation invokes a TextualAnimation implementation after
// reading the current attribute value.
func animatorCallTextualAnimation(
	call func(name string, start, target any, started float64, options txcss.ScalarAnimationOptions) (Animation, error),
	obj any, attribute string, value any, startTime float64, config txcss.AnimateOptions, easing EasingFunction, level txcontracts.AnimationLevel,
) (Animation, error) {
	startValue, err := animatorGetAttribute(obj, attribute)
	if err != nil {
		return nil, err
	}
	return call(attribute, startValue, value, startTime, animatorScalarAnimationOptions(config, easing, level))
}

// createSimpleAnimation creates an implicit SimpleAnimation when no
// TextualAnimation hook produced one. earlyReturn reports that the existing
// animation was removed because the attribute already has the target value.
func (a *Animator) createSimpleAnimation(obj any, attribute string, value, finalValue any, startTime float64, config txcss.AnimateOptions, easing EasingFunction, level txcontracts.AnimationLevel, key AnimationKey) (Animation, bool, error) {
	if !animatorIsNumber(value) && !animatorIsAnimatable(value) {
		return nil, false, NewAnimationError(fmt.Sprintf(
			"Don't know how to animate %v; Can only animate <int>, <float>, or objects with a blend method",
			value,
		))
	}
	startValue, err := animatorGetAttribute(obj, attribute)
	if err != nil {
		return nil, false, err
	}
	if txcss.StyleRuleValuesEqual(startValue, value) {
		a.mu.Lock()
		a.removeAnimationLocked(key)
		a.mu.Unlock()
		if config.OnComplete != nil {
			animatorCallLater(a.App, config.OnComplete)
		}
		return nil, true, nil
	}
	duration, err := animatorAnimationDuration(value, startValue, config)
	if err != nil {
		return nil, false, err
	}
	var onComplete func()
	if config.OnComplete != nil {
		callback := config.OnComplete
		app := a.App
		onComplete = func() { animatorCallLater(app, callback) }
	}
	return &SimpleAnimation{
		Obj:        obj,
		Attribute:  attribute,
		StartTime:  startTime,
		Duration:   duration,
		StartValue: startValue,
		EndValue:   value,
		FinalValue: finalValue,
		Easing:     easing,
		OnComplete: onComplete,
		Level:      level,
	}, false, nil
}

// animatorAnimationDuration resolves the animation duration from an explicit
// duration or a speed.
func animatorAnimationDuration(value, startValue any, config txcss.AnimateOptions) (float64, error) {
	if config.Duration != nil {
		return *config.Duration, nil
	}
	speed := 50.0
	if config.Speed != nil && *config.Speed != 0 {
		speed = *config.Speed
	}
	if distance, ok := animatorGetDistanceTo(value, startValue); ok {
		return distance / speed, nil
	}
	startNumber, okStart := animatorNumber(startValue)
	valueNumber, okValue := animatorNumber(value)
	if !okStart || !okValue {
		return 0, NewAnimationError(fmt.Sprintf(
			"Don't know how to animate %v; Can only animate <int>, <float>, or objects with a blend method",
			value,
		))
	}
	return math.Abs(valueNumber-startNumber) / speed, nil
}

// removeAnimationLocked removes key from the animation map and order. The
// caller must hold a.mu.
func (a *Animator) removeAnimationLocked(key AnimationKey) {
	delete(a.animations, key)
	for index, existing := range a.animationOrder {
		if existing == key {
			a.animationOrder = append(a.animationOrder[:index], a.animationOrder[index+1:]...)
			break
		}
	}
}

// stopScheduledAnimation stops a scheduled animation (Python's
// _stop_scheduled_animation).
func (a *Animator) stopScheduledAnimation(key AnimationKey, complete bool) error {
	a.mu.Lock()
	schedule := a.scheduled[key]
	delete(a.scheduled, key)
	a.mu.Unlock()
	if schedule == nil {
		return nil
	}
	if schedule.timer != nil {
		schedule.timer.Stop()
	}
	if complete && schedule.run != nil {
		if err := schedule.runOnce(); err != nil {
			return err
		}
		return a.stopRunningAnimation(key, complete)
	}
	return nil
}

// stopRunningAnimation stops a running animation (Python's
// _stop_running_animation).
func (a *Animator) stopRunningAnimation(key AnimationKey, complete bool) error {
	a.mu.Lock()
	animation := a.animations[key]
	if animation != nil {
		a.removeAnimationLocked(key)
	}
	a.mu.Unlock()
	if animation == nil {
		return nil
	}
	animation.Stop(complete)
	return nil
}

// StopAnimation stops an animation on an attribute (Python's
// Animator.stop_animation). complete (default true) takes the animation to its
// final value. It is a no-op when no animation is scheduled or running.
func (a *Animator) StopAnimation(obj any, attribute string, complete ...bool) error {
	if a == nil {
		return nil
	}
	shouldComplete := true
	if len(complete) > 0 {
		shouldComplete = complete[0]
	}
	key := makeAnimationKey(obj, attribute)
	a.mu.Lock()
	_, scheduled := a.scheduled[key]
	_, running := a.animations[key]
	a.mu.Unlock()
	if scheduled {
		return a.stopScheduledAnimation(key, shouldComplete)
	}
	if running {
		return a.stopRunningAnimation(key, shouldComplete)
	}
	return nil
}

// ForceStopAnimation immediately stops an animation without running its
// callbacks, setting the attribute to its final value (Python's
// Animator.force_stop_animation).
func (a *Animator) ForceStopAnimation(obj any, attribute string) {
	if a == nil {
		return
	}
	key := makeAnimationKey(obj, attribute)
	a.mu.Lock()
	animation := a.animations[key]
	if animation != nil {
		a.removeAnimationLocked(key)
	}
	a.mu.Unlock()
	if animation == nil {
		return
	}
	switch typed := animation.(type) {
	case *SimpleAnimation:
		if err := animatorSetAttribute(obj, attribute, typed.EndValue); err != nil {
			panic(err)
		}
	case *txcss.ScalarAnimation:
		if err := animatorSetAttribute(obj, attribute, typed.FinalValue); err != nil {
			panic(err)
		}
	}
	if callback := animationOnComplete(animation); callback != nil {
		callback()
	}
}

// Call runs a single animation frame (Python's Animator.__call__).
func (a *Animator) Call() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if len(a.animations) == 0 {
		scheduled := len(a.scheduled)
		a.mu.Unlock()
		if a.timer != nil {
			a.timer.Pause()
		}
		a.idleEvent.Set()
		if scheduled == 0 {
			a.completeEvent.Set()
		}
		return
	}
	level := animatorAppAnimationLevel(a.App)
	now := a.getTime()
	keys := make([]AnimationKey, len(a.animationOrder))
	copy(keys, a.animationOrder)
	a.mu.Unlock()

	for _, key := range keys {
		a.mu.Lock()
		animation := a.animations[key]
		a.mu.Unlock()
		if animation == nil {
			continue
		}
		complete := animation.Call(now, level)
		if complete {
			a.mu.Lock()
			if a.animations[key] == animation {
				a.removeAnimationLocked(key)
			}
			a.mu.Unlock()
			if callback := animationOnComplete(animation); callback != nil {
				callback()
			}
		}
	}
}

// getTime returns the current time, via TimeFunc or the package GetTime.
func (a *Animator) getTime() float64 {
	if a.TimeFunc != nil {
		return a.TimeFunc()
	}
	return GetTime()
}

// WaitForIdle waits for any animations to complete (Python's
// Animator.wait_for_idle).
func (a *Animator) WaitForIdle() {
	if a == nil {
		return
	}
	a.idleEvent.Wait()
}

// WaitForIdleContext waits for any animations to complete, returning early
// with ctx.Err() if ctx is cancelled.
func (a *Animator) WaitForIdleContext(ctx context.Context) error {
	if a == nil {
		return nil
	}
	return a.idleEvent.WaitContext(ctx)
}

// WaitUntilComplete waits for any current and scheduled animations to complete
// (Python's Animator.wait_until_complete).
func (a *Animator) WaitUntilComplete() {
	if a == nil {
		return
	}
	a.completeEvent.Wait()
}

// WaitUntilCompleteContext waits for any current and scheduled animations to
// complete, returning early with ctx.Err() if ctx is cancelled.
func (a *Animator) WaitUntilCompleteContext(ctx context.Context) error {
	if a == nil {
		return nil
	}
	return a.completeEvent.WaitContext(ctx)
}

// IsIdle reports whether there are no running animations.
func (a *Animator) IsIdle() bool {
	if a == nil {
		return true
	}
	return a.idleEvent.IsSet()
}

// IsComplete reports whether there are no running or scheduled animations.
func (a *Animator) IsComplete() bool {
	if a == nil {
		return true
	}
	return a.completeEvent.IsSet()
}

// ---------------------------------------------------------------------------
// Animator adapters for style and stylesheet animation
// ---------------------------------------------------------------------------

// BindStyleAnimator binds a BoundAnimator to target (a convenience for apps
// implementing StyleAnimatorProvider).
func (a *Animator) BindStyleAnimator(target *txcss.RenderStyles) txcss.BoundAnimator {
	return a.Bind(target)
}

// StylesheetAnimatorAdapter adapts an Animator to the StylesheetAnimator
// interface used by css_stylesheet.go.
type StylesheetAnimatorAdapter struct {
	Animator *Animator
}

// NewStylesheetAnimatorAdapter creates an adapter for animator.
func NewStylesheetAnimatorAdapter(animator *Animator) *StylesheetAnimatorAdapter {
	return &StylesheetAnimatorAdapter{Animator: animator}
}

// IsBeingAnimated reports whether a previous animation is scheduled for key on
// target.
func (s *StylesheetAnimatorAdapter) IsBeingAnimated(target *txcss.Styles, key string) bool {
	if s == nil || s.Animator == nil {
		return false
	}
	return s.Animator.IsBeingAnimated(target, key)
}

// Animate animates attribute key on target. Errors panic, mirroring Python
// exceptions raised by Animator.animate.
func (s *StylesheetAnimatorAdapter) Animate(target *txcss.Styles, key string, value any, options ...txcss.AnimateOption) {
	if s == nil || s.Animator == nil {
		return
	}
	if err := s.Animator.Animate(target, key, value, options...); err != nil {
		panic(err)
	}
}

// StylesheetAnimator returns an adapter implementing StylesheetAnimator.
func (a *Animator) StylesheetAnimator() StylesheetAnimator {
	return &StylesheetAnimatorAdapter{Animator: a}
}

// ---------------------------------------------------------------------------
// animatorEvent (asyncio.Event equivalent)
// ---------------------------------------------------------------------------

// animatorEvent is a broadcast event flag, modelling asyncio.Event.
type animatorEvent struct {
	mu    sync.Mutex
	set   bool
	ready chan struct{}
}

// newAnimatorEvent creates an event, initially set when set is true.
func newAnimatorEvent(set bool) *animatorEvent {
	event := &animatorEvent{ready: make(chan struct{})}
	if set {
		event.set = true
		close(event.ready)
	}
	return event
}

// Set marks the event as set, waking all waiters.
func (e *animatorEvent) Set() {
	e.mu.Lock()
	if !e.set {
		e.set = true
		close(e.ready)
	}
	e.mu.Unlock()
}

// Clear marks the event as unset.
func (e *animatorEvent) Clear() {
	e.mu.Lock()
	if e.set {
		e.set = false
		e.ready = make(chan struct{})
	}
	e.mu.Unlock()
}

// IsSet reports whether the event is set.
func (e *animatorEvent) IsSet() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.set
}

// Wait blocks until the event is set.
func (e *animatorEvent) Wait() {
	_ = e.WaitContext(context.Background())
}

// WaitContext blocks until the event is set or ctx is cancelled.
func (e *animatorEvent) WaitContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	e.mu.Lock()
	if e.set {
		e.mu.Unlock()
		return nil
	}
	ready := e.ready
	e.mu.Unlock()
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for animation event: %w", ctx.Err())
	}
}

// Compile-time interface checks.
var (
	_ Animation           = (*SimpleAnimation)(nil)
	_ Animation           = (*txcss.ScalarAnimation)(nil)
	_ txcss.BoundAnimator = (*AnimatorBinding)(nil)
	_ StylesheetAnimator  = (*StylesheetAnimatorAdapter)(nil)
	_ AnimatorApp         = (*MessagePump)(nil)
)

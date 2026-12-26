package css

import (
	"fmt"
	"math/big"

	txcontracts "github.com/chhongzh/go-textual/contracts"
	txcssscalar "github.com/chhongzh/go-textual/css/scalar"
	txgeom "github.com/chhongzh/go-textual/geometry"
)

// This file is a faithful Go port of textual/css/scalar_animation.py.
//
// ScalarAnimation animates a Scalar style property (resolved to a rational
// number of cells) or a ScalarOffset property (resolved to an Offset). It is
// created by StylesBase.TextualAnimation when a style attribute is animated.
//
// Python's Animation base class lives in textual/_animator.py; its relevant
// behavior (on_complete callback invocation and equality) is implemented here
// directly on ScalarAnimation without introducing a separate animation
// framework. Callbacks are synchronous func() values.

// ScalarAnimationWidget is the subset of Widget used by ScalarAnimation.
type ScalarAnimationWidget interface {
	// OuterSize returns the widget's outer size (Widget.outer_size).
	OuterSize() txgeom.Size
	// AppSize returns the app's viewport size (widget.app.size).
	AppSize() txgeom.Size
	// CallLater schedules a callback on the app (app.call_later).
	CallLater(callback func())
}

// ScalarAnimationOptions holds the keyword arguments of Python's
// ScalarAnimation constructor.
type ScalarAnimationOptions struct {
	// Duration is the animation duration in seconds, or nil to use Speed.
	Duration *float64
	// Speed is the animation speed, or nil to use Duration.
	Speed *float64
	// Easing maps [0, 1] to [0, 1]. When nil the identity (linear) function is
	// used.
	Easing func(float64) float64
	// OnComplete is called when the animation completes.
	OnComplete func()
	// Level is the minimum animation level required (AnimationLevelNone,
	// AnimationLevelBasic or AnimationLevelFull); empty means full.
	Level txcontracts.AnimationLevel
}

// ScalarAnimation animates a Scalar or ScalarOffset style attribute (Python's
// ScalarAnimation).
type ScalarAnimation struct {
	// Widget is the widget being animated.
	Widget ScalarAnimationWidget
	// Styles is the styles object being animated.
	Styles *StylesBase
	// StartTime is the time (in seconds) the animation started.
	StartTime float64
	// Attribute is the name of the animated style attribute.
	Attribute string
	// FinalValue is the value of the attribute when the animation completes
	// (a Scalar or ScalarOffset).
	FinalValue any
	// Easing is the easing function.
	Easing func(float64) float64
	// OnComplete is called when the animation completes.
	OnComplete func()
	// Level is the minimum animation level required (AnimationLevelNone,
	// AnimationLevelBasic or AnimationLevelFull).
	Level txcontracts.AnimationLevel

	// Start is the resolved starting value: an Offset for ScalarOffset
	// properties, or a *big.Rat for Scalar properties.
	Start any
	// Destination is the resolved destination value: an Offset for
	// ScalarOffset properties, or a *big.Rat for Scalar properties.
	Destination any
	// Duration is the animation duration in seconds.
	Duration float64
}

// ScalarAnimationLinear returns easing, or the identity function when easing
// is nil.
func ScalarAnimationLinear(easing func(float64) float64) func(float64) float64 {
	if easing == nil {
		return func(factor float64) float64 { return factor }
	}
	return easing
}

// ScalarAnimationResolve resolves a Scalar or ScalarOffset value into its
// resolved form (Python's `value.resolve(size, viewport)`).
func ScalarAnimationResolve(value any, size, viewport txgeom.Size) (any, error) {
	switch typed := value.(type) {
	case nil:
		return nil, fmt.Errorf("'NoneType' object has no attribute 'resolve'")
	case txcssscalar.Scalar:
		return typed.Resolve(size, viewport)
	case *txcssscalar.Scalar:
		if typed == nil {
			return nil, fmt.Errorf("'NoneType' object has no attribute 'resolve'")
		}
		return typed.Resolve(size, viewport)
	case txcssscalar.ScalarOffset:
		return typed.Resolve(size, viewport)
	case *txcssscalar.ScalarOffset:
		if typed == nil {
			return nil, fmt.Errorf("'NoneType' object has no attribute 'resolve'")
		}
		return typed.Resolve(size, viewport)
	default:
		return nil, fmt.Errorf("'%T' object has no attribute 'resolve'", value)
	}
}

// ScalarAnimationNormalizeValue dereferences pointers to Scalar/ScalarOffset.
func ScalarAnimationNormalizeValue(value any) (any, error) {
	switch typed := value.(type) {
	case txcssscalar.Scalar:
		return typed, nil
	case *txcssscalar.Scalar:
		if typed == nil {
			return nil, fmt.Errorf("expected Scalar or ScalarOffset, got None")
		}
		return *typed, nil
	case txcssscalar.ScalarOffset:
		return typed, nil
	case *txcssscalar.ScalarOffset:
		if typed == nil {
			return nil, fmt.Errorf("expected Scalar or ScalarOffset, got None")
		}
		return *typed, nil
	default:
		return nil, fmt.Errorf("expected Scalar or ScalarOffset, got %T", value)
	}
}

// NewScalarAnimation creates a ScalarAnimation (Python's
// ScalarAnimation.__init__).
//
// One of options.Speed or options.Duration is required. When Speed is set the
// duration is distance / speed (only supported for ScalarOffset attributes,
// which resolve to Offset values with a distance).
func NewScalarAnimation(
	widget ScalarAnimationWidget,
	styles *StylesBase,
	startTime float64,
	attribute string,
	value any,
	options ScalarAnimationOptions,
) (*ScalarAnimation, error) {
	if options.Speed == nil && options.Duration == nil {
		return nil, fmt.Errorf("One of speed or duration required") //nolint:staticcheck,revive // mirrors Python assert message
	}
	if widget == nil {
		return nil, fmt.Errorf("widget is required")
	}
	if styles == nil {
		return nil, fmt.Errorf("styles is required")
	}

	normalizedValue, err := ScalarAnimationNormalizeValue(value)
	if err != nil {
		return nil, err
	}

	size := widget.OuterSize()
	viewport := widget.AppSize()

	property, ok := StylePropertyByName[attribute]
	if !ok {
		return nil, fmt.Errorf("unknown style attribute %q", attribute)
	}
	startValue := property.GetProperty(styles)

	start, err := ScalarAnimationResolve(startValue, size, viewport)
	if err != nil {
		return nil, err
	}
	destination, err := ScalarAnimationResolve(normalizedValue, size, viewport)
	if err != nil {
		return nil, err
	}

	level := options.Level
	if level == "" {
		level = txcontracts.AnimationLevelFull
	}

	animation := &ScalarAnimation{
		Widget:      widget,
		Styles:      styles,
		StartTime:   startTime,
		Attribute:   attribute,
		FinalValue:  normalizedValue,
		Easing:      ScalarAnimationLinear(options.Easing),
		OnComplete:  options.OnComplete,
		Level:       level,
		Start:       start,
		Destination: destination,
	}

	if options.Speed != nil {
		startOffset, startIsOffset := start.(txgeom.Offset)
		destinationOffset, destinationIsOffset := destination.(txgeom.Offset)
		switch {
		case startIsOffset && destinationIsOffset:
			distance := startOffset.GetDistanceTo(destinationOffset)
			if *options.Speed == 0 {
				return nil, fmt.Errorf("float division by zero")
			}
			animation.Duration = distance / *options.Speed
		case !startIsOffset:
			return nil, fmt.Errorf("'Fraction' object has no attribute 'get_distance_to'")
		default:
			return nil, fmt.Errorf("'Fraction' object has no attribute 'x'")
		}
	} else {
		if options.Duration == nil {
			return nil, fmt.Errorf("Duration expected to be non-None") //nolint:staticcheck,revive // mirrors Python assert message
		}
		animation.Duration = *options.Duration
	}

	return animation, nil
}

// stylePyMin mirrors Python's min(first, second) for two floats, including
// NaN handling: min(a, b) returns b only when b < a.
func stylePyMin(first, second float64) float64 {
	if second < first {
		return second
	}
	return first
}

func (a *ScalarAnimation) SetAttribute(value any) {
	if err := a.Styles.SetStyleProperty(a.Attribute, value); err != nil {
		// Python's setattr propagates descriptor validation errors here.
		panic(err)
	}
}

// Call advances the animation to time (Python's ScalarAnimation.__call__). It
// returns true when the animation is complete.
//
// appAnimationLevel is the application's animation level; when omitted it
// defaults to AnimationLevelFull.
func (a *ScalarAnimation) Call(time float64, appAnimationLevel ...txcontracts.AnimationLevel) bool {
	level := txcontracts.AnimationLevelFull
	if len(appAnimationLevel) > 0 && appAnimationLevel[0] != "" {
		level = appAnimationLevel[0]
	}

	factor := stylePyMin(1.0, (time-a.StartTime)/a.Duration)
	easedFactor := a.Easing(factor)

	if easedFactor >= 1 || level == txcontracts.AnimationLevelNone || (level == txcontracts.AnimationLevelBasic && a.Level == txcontracts.AnimationLevelFull) {
		a.SetAttribute(a.FinalValue)
		return true
	}

	var value any
	switch start := a.Start.(type) {
	case txgeom.Offset:
		destination, ok := a.Destination.(txgeom.Offset)
		if !ok {
			return false
		}
		value = start.Blend(destination, easedFactor)
	case *big.Rat:
		destination, ok := a.Destination.(*big.Rat)
		if !ok {
			return false
		}
		startFloat, _ := start.Float64()
		destinationFloat, _ := destination.Float64()
		value = startFloat + (destinationFloat-startFloat)*easedFactor
	default:
		return false
	}

	current := a.Styles.GetRule(a.Attribute)
	if !StyleRuleValuesEqual(current, value) {
		a.SetAttribute(value)
	}
	return false
}

// InvokeCallback calls the completion callback if one is provided (Python's
// Animation.invoke_callback).
func (a *ScalarAnimation) InvokeCallback() {
	if a.OnComplete != nil {
		a.OnComplete()
	}
}

// Stop stops the animation (Python's ScalarAnimation.stop). When complete is
// true (the default, matching Python's complete=True) the final value is
// applied; the on_complete callback is invoked regardless.
func (a *ScalarAnimation) Stop(complete ...bool) {
	shouldComplete := true
	if len(complete) > 0 {
		shouldComplete = complete[0]
	}
	if shouldComplete {
		a.SetAttribute(a.FinalValue)
	}
	a.InvokeCallback()
}

// Equal reports whether two animations animate the same final value for the
// same duration (Python's ScalarAnimation.__eq__).
func (a *ScalarAnimation) Equal(other any) bool {
	otherAnimation, ok := other.(*ScalarAnimation)
	if !ok {
		return false
	}
	return StyleRuleValuesEqual(a.FinalValue, otherAnimation.FinalValue) &&
		a.Duration == otherAnimation.Duration
}

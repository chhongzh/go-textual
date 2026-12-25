package contracts

// This file is a faithful Go port of textual/_types.py.
//
// Go has no type aliases for unions or variadic callback shapes, so the
// Python type aliases are represented as the corresponding Go function types
// (or, where Python allows several shapes, as `any`).

import (
	richcore "github.com/chhongzh/go-rich/core"
)

// MessageTarget is the protocol that must be followed by objects that can
// receive messages.
//
// Python declares `post_message` and the async `_post_message`, both taking a
// textual.message.Message. The concrete Message type is ported in a separate
// file, so the Go interface uses the type-erased form PostMessage(any) bool.
type MessageTarget interface {
	PostMessage(message any) bool
}

// EventTarget is the protocol followed by objects that can receive messages.
type EventTarget interface {
	PostMessage(message any) bool
}

// UnusedParameter is a helper type for a parameter that isn't specified in a
// method call. Callers pass a value of this type to mean "argument omitted".
type UnusedParameter struct{}

// SegmentLines is a list of lines of Rich segments.
type SegmentLines = [][]richcore.Segment

// CallbackType is the type used for arbitrary callables used in callbacks.
//
// Python's callback may be synchronous or return an awaitable; Go callbacks
// are plain functions invoked directly.
type CallbackType = func()

// IgnoreReturnCallbackType is a callback which ignores the return type.
type IgnoreReturnCallbackType = func()

// WatchCallbackBothValuesType is the type for watch methods that accept the
// old and new values of reactive objects.
type WatchCallbackBothValuesType[T any] = func(oldValue, newValue T)

// WatchCallbackNewValueType is the type for watch methods that accept only
// the new value of reactive objects.
type WatchCallbackNewValueType[T any] = func(newValue T)

// WatchCallbackNoArgsType is the type for watch methods that do not require
// the explicit value of the reactive.
type WatchCallbackNoArgsType = func()

// WatchCallbackType is the type used for callbacks passed to the `watch`
// method of widgets. Python models this as a union of the three shapes above;
// Go has no union types, so the dynamic union is represented as `any`.
type WatchCallbackType = any

// AnimationLevel is the level that the TextualAnimations environment variable
// can be set to (Python's AnimationLevel Literal).
type AnimationLevel string

// Animation levels.
const (
	AnimationLevelNone  AnimationLevel = "none"
	AnimationLevelBasic AnimationLevel = "basic"
	AnimationLevelFull  AnimationLevel = "full"
)

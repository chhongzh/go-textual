package textual

// Compatibility facade for package contracts.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

// AnimationLevel is the level that the TextualAnimations environment variable
// can be set to (Python's AnimationLevel Literal).
type AnimationLevel = txcontracts.AnimationLevel

// Animation levels.
const AnimationLevelBasic = txcontracts.AnimationLevelBasic

// Animation levels.
const AnimationLevelFull = txcontracts.AnimationLevelFull

// Animation levels.
const AnimationLevelNone = txcontracts.AnimationLevelNone

// CallbackType is the type used for arbitrary callables used in callbacks.
//
// Python's callback may be synchronous or return an awaitable; Go callbacks
// are plain functions invoked directly.
type CallbackType = txcontracts.CallbackType

// EventTarget is the protocol followed by objects that can receive messages.
type EventTarget = txcontracts.EventTarget

// IgnoreReturnCallbackType is a callback which ignores the return type.
type IgnoreReturnCallbackType = txcontracts.IgnoreReturnCallbackType

// MessageTarget is the protocol that must be followed by objects that can
// receive messages.
//
// Python declares `post_message` and the async `_post_message`, both taking a
// textual.message.Message. The concrete Message type is ported in a separate
// file, so the Go interface uses the type-erased form PostMessage(any) bool.
type MessageTarget = txcontracts.MessageTarget

// SegmentLines is a list of lines of Rich segments.
type SegmentLines = txcontracts.SegmentLines

// UnusedParameter is a helper type for a parameter that isn't specified in a
// method call. Callers pass a value of this type to mean "argument omitted".
type UnusedParameter = txcontracts.UnusedParameter

// WatchCallbackBothValuesType is the type for watch methods that accept the
// old and new values of reactive objects.
type WatchCallbackBothValuesType[T any] = txcontracts.WatchCallbackBothValuesType[T]

// WatchCallbackNewValueType is the type for watch methods that accept only
// the new value of reactive objects.
type WatchCallbackNewValueType[T any] = txcontracts.WatchCallbackNewValueType[T]

// WatchCallbackNoArgsType is the type for watch methods that do not require
// the explicit value of the reactive.
type WatchCallbackNoArgsType = txcontracts.WatchCallbackNoArgsType

// WatchCallbackType is the type used for callbacks passed to the `watch`
// method of widgets. Python models this as a union of the three shapes above;
// Go has no union types, so the dynamic union is represented as `any`.
type WatchCallbackType = txcontracts.WatchCallbackType

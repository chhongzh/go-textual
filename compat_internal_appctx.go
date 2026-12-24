package textual

// Compatibility facade for package appctx.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
)

// ActiveApp is the currently active App (Python: active_app).
var ActiveApp = txappctx.ActiveApp

// ActiveAppOf returns the active app stored in ctx, if any.
var ActiveAppOf = txappctx.ActiveAppOf

// ActiveMessagePump is the currently active MessagePump (Python:
// active_message_pump).
var ActiveMessagePump = txappctx.ActiveMessagePump

// ActiveMessagePumpOf returns the active message pump stored in ctx, if any.
var ActiveMessagePumpOf = txappctx.ActiveMessagePumpOf

// ContextVar is a typed handle for a value carried by a context.Context,
// standing in for Python's contextvars.ContextVar.
//
// T is the value type. Use NewContextVar to create variables; copying a
// ContextVar copies the handle to the same variable.
type ContextVar[T any] = txappctx.ContextVar[T]

// MessageHook is a callable accepting a message, used by App.run_test
// (Python: message_hook).
var MessageHook = txappctx.MessageHook

// NewContextVar creates a new context variable with the given debugging name.
func NewContextVar[T any](name string) ContextVar[T] {
	return txappctx.NewContextVar[T](name)
}

// NewNoActiveAppError creates a NoActiveAppError. When no message is given,
// Error reports "no active app".
var NewNoActiveAppError = txappctx.NewNoActiveAppError

// NoActiveAppError is a runtime error raised when the active app is requested
// and there is none (Python: textual._context.NoActiveAppError, a RuntimeError
// subclass).
type NoActiveAppError = txappctx.NoActiveAppError

// PreventMessageTypesStack is the stack of sets of prevented message
// types (Python: prevent_message_types_stack).
var PreventMessageTypesStack = txappctx.PreventMessageTypesStack

// RequireActiveApp returns the active app stored in ctx, or a
// *NoActiveAppError when there is none.
var RequireActiveApp = txappctx.RequireActiveApp

// VisibleScreenStack is the stack of visible screens with background
// alpha < 1, used by the screen render process (Python:
// visible_screen_stack).
var VisibleScreenStack = txappctx.VisibleScreenStack

// WithActiveApp returns a copy of ctx with app set as the active app.
var WithActiveApp = txappctx.WithActiveApp

// WithActiveMessagePump returns a copy of ctx with pump set as the active
// message pump.
var WithActiveMessagePump = txappctx.WithActiveMessagePump

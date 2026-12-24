package textual

// context.go is a Go port of textual/_context.py.
//
// Python keeps the active App, MessagePump, etc. in contextvars.ContextVar
// instances, which are implicitly bound to the current async task. Go has no
// implicit goroutine-local variables; the idiomatic equivalent is
// context.Context. This file provides a small typed ContextVar[T] handle,
// backed by context.Context, and the five context variables declared in
// _context.py:
//
//	active_app                  -> ActiveApp
//	active_message_pump         -> ActiveMessagePump
//	prevent_message_types_stack -> PreventMessageTypesStack
//	visible_screen_stack        -> VisibleScreenStack
//	message_hook                -> MessageHook
//
// Usage mirrors Python's `.set()` / `.get()` / reset by keeping the parent
// context as the reset token:
//
//	ctx = textual.WithActiveApp(ctx, app)        // Python: active_app.set(app)
//	app, ok := textual.ActiveApp.Get(ctx)        // Python: active_app.get()
//	value := textual.ActiveApp.GetDefault(ctx, nil)
//
// The zero value of ContextVar is not usable; create variables with
// NewContextVar or use the package variables below.

import (
	"context"
	"reflect"
)

// NoActiveAppError is a runtime error raised when the active app is requested
// and there is none (Python: textual._context.NoActiveAppError, a RuntimeError
// subclass).
type NoActiveAppError struct {
	Message string
}

// NewNoActiveAppError creates a NoActiveAppError. When no message is given,
// Error reports "no active app".
func NewNoActiveAppError(message ...string) *NoActiveAppError {
	err := &NoActiveAppError{}
	if len(message) > 0 {
		err.Message = message[0]
	}
	return err
}

// Error implements the error interface.
func (e *NoActiveAppError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "no active app"
}

// contextVarKey is the unique context key of a ContextVar.
type contextVarKey struct {
	name string
}

// contextVarBox wraps a value so that nil values can be stored in a context.
type contextVarBox[T any] struct {
	value T
}

// ContextVar is a typed handle for a value carried by a context.Context,
// standing in for Python's contextvars.ContextVar.
//
// T is the value type. Use NewContextVar to create variables; copying a
// ContextVar copies the handle to the same variable.
type ContextVar[T any] struct {
	key *contextVarKey
}

// NewContextVar creates a new context variable with the given debugging name.
func NewContextVar[T any](name string) ContextVar[T] {
	return ContextVar[T]{key: &contextVarKey{name: name}}
}

// Name returns the debugging name of the variable.
func (v ContextVar[T]) Name() string {
	if v.key == nil {
		return ""
	}
	return v.key.name
}

// Get returns the value stored in ctx. ok is false when the variable has not
// been set in ctx (Python's ContextVar.get() raises LookupError).
func (v ContextVar[T]) Get(ctx context.Context) (value T, ok bool) {
	var zero T
	if v.key == nil || ctx == nil {
		return zero, false
	}
	boxed, found := ctx.Value(v.key).(*contextVarBox[T])
	if !found || boxed == nil {
		return zero, false
	}
	return boxed.value, true
}

// GetDefault returns the value stored in ctx, or defaultValue when the
// variable has not been set (Python's ContextVar.get(default)).
func (v ContextVar[T]) GetDefault(ctx context.Context, defaultValue T) T {
	if value, ok := v.Get(ctx); ok {
		return value
	}
	return defaultValue
}

// Set returns a copy of ctx with value bound to the variable. As with Python's
// ContextVar.set, the original context is unchanged; the parent context acts
// as the reset token.
func (v ContextVar[T]) Set(ctx context.Context, value T) context.Context {
	if v.key == nil {
		panic("textual: ContextVar zero value; use NewContextVar")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, v.key, &contextVarBox[T]{value: value})
}

// The context variables from textual/_context.py.
var (
	// ActiveApp is the currently active App (Python: active_app).
	ActiveApp = NewContextVar[any]("active_app")
	// ActiveMessagePump is the currently active MessagePump (Python:
	// active_message_pump).
	ActiveMessagePump = NewContextVar[any]("active_message_pump")
	// PreventMessageTypesStack is the stack of sets of prevented message
	// types (Python: prevent_message_types_stack).
	PreventMessageTypesStack = NewContextVar[[]map[reflect.Type]struct{}]("prevent_message_types_stack")
	// VisibleScreenStack is the stack of visible screens with background
	// alpha < 1, used by the screen render process (Python:
	// visible_screen_stack).
	VisibleScreenStack = NewContextVar[[]any]("visible_screen_stack")
	// MessageHook is a callable accepting a message, used by App.run_test
	// (Python: message_hook).
	MessageHook = NewContextVar[func(message any)]("message_hook")
)

// WithActiveApp returns a copy of ctx with app set as the active app.
func WithActiveApp(ctx context.Context, app any) context.Context {
	return ActiveApp.Set(ctx, app)
}

// ActiveAppOf returns the active app stored in ctx, if any.
func ActiveAppOf(ctx context.Context) (any, bool) {
	return ActiveApp.Get(ctx)
}

// RequireActiveApp returns the active app stored in ctx, or a
// *NoActiveAppError when there is none.
func RequireActiveApp(ctx context.Context) (any, error) {
	if app, ok := ActiveApp.Get(ctx); ok && app != nil {
		return app, nil
	}
	return nil, NewNoActiveAppError()
}

// WithActiveMessagePump returns a copy of ctx with pump set as the active
// message pump.
func WithActiveMessagePump(ctx context.Context, pump any) context.Context {
	return ActiveMessagePump.Set(ctx, pump)
}

// ActiveMessagePumpOf returns the active message pump stored in ctx, if any.
func ActiveMessagePumpOf(ctx context.Context) (any, bool) {
	return ActiveMessagePump.Get(ctx)
}

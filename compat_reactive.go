package textual

// Compatibility facade for package reactive.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// AwaitWatcher awaits an awaitable returned from a watcher and then recomputes
// reactive attributes on host (Python: textual.reactive.await_watcher).
//
// Python posts an events.Callback message to the node to run the compute; in
// Go the recompute is scheduled with the host's ReactiveCallNext.
var AwaitWatcher = txreactive.AwaitWatcher

// Awaitable is the Go equivalent of a Python awaitable returned by an async
// watcher (Python: inspect.isawaitable). Await performs the pending work.
type Awaitable = txreactive.Awaitable

// ClearReactiveWatchers clears any external watchers on host (Python:
// Reactive._clear_watchers).
var ClearReactiveWatchers = txreactive.ClearReactiveWatchers

// ComputeReactives invokes all compute hooks registered on host (Python:
// Reactive._compute). It iterates registered compute attributes and updates
// their values, invoking watchers when a computed value changed.
var ComputeReactives = txreactive.ComputeReactives

// Initialize defers the default value of a Reactive to a callback that
// receives the host object (Python: textual.reactive.Initialize).
//
// Example:
//
//	names := NewReactiveInitialize(Initialize[[]string]{Callback: func(h ReactiveHost) []string {
//	    return h.(*MyApp).GetNames()
//	}})
type Initialize[T any] = txreactive.Initialize[T]

// InitializeReactives sets defaults and calls watchers/computes for the first
// time for every reactive registered on host (Python:
// Reactive._initialize_object). It is called when a node is mounted.
var InitializeReactives = txreactive.InitializeReactives

// InvokeWatcher invokes a watch function with the old and/or new value
// (Python: textual.reactive.invoke_watcher).
//
// The callback may be func(), func(T), func(oldValue, newValue T), or one of
// those returning error (treated as a raised exception) or Awaitable
// (scheduled like an async watcher). `any`-typed parameter shapes are accepted
// as well.
//
// A panic raised by the watcher propagates (Python lets exceptions propagate);
// a returned error is treated like a raised exception.
func InvokeWatcher[T any](watcherObject ReactiveHost, watchFunction any, oldValue, value T) {
	txreactive.InvokeWatcher[T](watcherObject, watchFunction, oldValue, value)
}

// NewInitialize creates an Initialize with the given callback.
func NewInitialize[T any](callback func(host ReactiveHost) T) Initialize[T] {
	return txreactive.NewInitialize[T](callback)
}

// NewReactive creates a reactive attribute with a literal default value,
// equivalent to Python's reactive(...). init defaults to true.
func NewReactive[T any](defaultValue T, opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewReactive[T](defaultValue, opts...)
}

// NewReactiveDescriptor creates a reactive attribute with the defaults of
// Python's Reactive class constructor; notably init defaults to false.
func NewReactiveDescriptor[T any](defaultValue T, opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewReactiveDescriptor[T](defaultValue, opts...)
}

// NewReactiveDescriptorFunc is NewReactiveDescriptor with a callable default.
func NewReactiveDescriptorFunc[T any](defaultFunc func() T, opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewReactiveDescriptorFunc[T](defaultFunc, opts...)
}

// NewReactiveDescriptorInitialize is NewReactiveDescriptor with an Initialize
// default.
func NewReactiveDescriptorInitialize[T any](initialize Initialize[T], opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewReactiveDescriptorInitialize[T](initialize, opts...)
}

// NewReactiveError creates a ReactiveError with the given message.
var NewReactiveError = txreactive.NewReactiveError

// NewReactiveFunc creates a reactive attribute whose default is produced by a
// callable (Python: reactive(lambda: ...)). init defaults to true.
func NewReactiveFunc[T any](defaultFunc func() T, opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewReactiveFunc[T](defaultFunc, opts...)
}

// NewReactiveInitialize creates a reactive attribute whose default comes from
// an Initialize callback receiving the host (Python: reactive(Initialize(...))).
// init defaults to true.
func NewReactiveInitialize[T any](initialize Initialize[T], opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewReactiveInitialize[T](initialize, opts...)
}

// NewReactiveReadOnlyError creates a ReactiveReadOnlyError.
var NewReactiveReadOnlyError = txreactive.NewReactiveReadOnlyError

// NewReactiveState creates an empty ReactiveState.
var NewReactiveState = txreactive.NewReactiveState

// NewSignal creates a Signal owned by owner, with the given debugging name.
func NewSignal[T any](owner SignalOwner, name string, opts ...SignalOption) *Signal[T] {
	return txreactive.NewSignal[T](owner, name, opts...)
}

// NewSignalError creates a SignalError with the given message.
var NewSignalError = txreactive.NewSignalError

// NewTooManyComputesError creates a TooManyComputesError for the named
// reactive, using Python's message: reactive '<name>' can't have two computes.
var NewTooManyComputesError = txreactive.NewTooManyComputesError

// NewVar creates a reactive attribute without automatic refresh, equivalent to
// Python's var(...). layout and repaint default to false, init to true and
// compute to true.
func NewVar[T any](defaultValue T, opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewVar[T](defaultValue, opts...)
}

// NewVarFunc is NewVar with a callable default.
func NewVarFunc[T any](defaultFunc func() T, opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewVarFunc[T](defaultFunc, opts...)
}

// NewVarInitialize is NewVar with an Initialize default.
func NewVarInitialize[T any](initialize Initialize[T], opts ...ReactiveOption) *Reactive[T] {
	return txreactive.NewVarInitialize[T](initialize, opts...)
}

// Reactive is a reactive attribute descriptor (Python: textual.reactive.Reactive).
//
// Create one with NewReactive, NewReactiveDescriptor, NewVar or one of their
// Func/Initialize variants, register it on a host with Bind, and then use Get
// and Set. Each Reactive value belongs to a single bound host.
type Reactive[T any] = txreactive.Reactive[T]

// ReactiveContextHost is optionally implemented by hosts that supply a
// context for watcher invocation (Python: DOMNode._context / App._context).
type ReactiveContextHost = txreactive.ReactiveContextHost

// ReactiveError is the base error for reactive errors
// (Python: textual.reactive.ReactiveError).
type ReactiveError = txreactive.ReactiveError

// ReactiveHost is implemented by objects that can own Reactive attributes (in
// the full port, DOMNode and therefore every App, Screen and Widget).
//
// The method names are prefixed with Reactive so that a host can implement the
// interface as adapters without clashing with its public DOM API:
//
//	ReactiveNodeName      -> obj.__class__.__name__
//	ReactiveInitialized   -> hasattr(obj, "_id") / hasattr(obj, "id")
//	ReactiveState         -> obj._reactives / __watchers / __computes
//	ReactiveSetClass      -> DOMNode.set_class(add, *class_names)
//	ReactiveRefresh       -> DOMNode.refresh(repaint=..., layout=..., recompose=...)
//	ReactiveRefreshBindings -> DOMNode.refresh_bindings()
//	ReactiveCallNext      -> DOMNode.call_next(callback)
//	ReactiveClosing       -> DOMNode._closing
type ReactiveHost = txreactive.ReactiveHost

// ReactiveHostBase provides default (no-op) implementations of the side-effect
// methods of ReactiveHost. Embed it in a host and override what you need; the
// host still has to implement ReactiveNodeName, ReactiveInitialized and
// ReactiveState.
type ReactiveHostBase = txreactive.ReactiveHostBase

// ReactiveOption configures a Reactive created by NewReactive, NewVar, etc.
// (the Go equivalent of the keyword-only arguments of textual.reactive.Reactive).
type ReactiveOption = txreactive.ReactiveOption

// ReactiveReadOnlyError is returned when setting a reactive attribute that has
// a compute method (Python raises AttributeError).
type ReactiveReadOnlyError = txreactive.ReactiveReadOnlyError

// ReactiveState holds the per-object reactive bookkeeping (Python: the
// per-object `_reactive_*` values, `__watchers` and `__computes`).
//
// A host returns a pointer to its ReactiveState from
// ReactiveHost.ReactiveState. The zero value is ready to use; the host must
// keep the same ReactiveState for its lifetime.
//
// All fields are guarded by mu so that watchers may be registered from one
// goroutine while reactive values are set and dispatched from another (for
// example during concurrent widget mounts). Callbacks are always snapshotted
// and invoked outside the lock, so a watcher may safely read or write
// reactives (including registering further watchers).
type ReactiveState = txreactive.ReactiveState

// ResetReactiveObject clears the host's external watchers and compute list
// (Python: Reactive._reset_object), to avoid reference cycles when a node is
// closed.
var ResetReactiveObject = txreactive.ResetReactiveObject

// Signal is a signal that a widget may subscribe to, in order to invoke
// callbacks when an associated event occurs (Python: textual.signal.Signal).
type Signal[T any] = txreactive.Signal[T]

// SignalError is returned for Signal errors (Python: textual.signal.SignalError).
type SignalError = txreactive.SignalError

// SignalNode is the part of a DOM node that Signal requires from its owner and
// its subscribers (Python's Signal accesses node.is_running, node.is_attached,
// node._pruning and node.call_next).
type SignalNode = txreactive.SignalNode

// SignalNodeBase provides default implementations of the SignalNode status
// methods: running and attached, not pruning, and CallNext invoking the
// callback immediately. Embed it in a node and override what you need.
type SignalNodeBase = txreactive.SignalNodeBase

// SignalOption configures a Signal created by NewSignal.
type SignalOption = txreactive.SignalOption

// SignalOwner is implemented by objects that can own a Signal.
//
// Python's Signal only needs the owner's is_attached, _pruning and
// ancestors_with_self attributes; the Go port expresses the ancestor walk as a
// method returning the owner and its ancestors, nearest first.
type SignalOwner = txreactive.SignalOwner

// TooManyComputesError is returned when an attribute has both a public and a
// private compute method (Python: textual.reactive.TooManyComputesError).
type TooManyComputesError = txreactive.TooManyComputesError

// WatchOption configures typed watcher registration (see
// Reactive.WatchChanges).
type WatchOption = txreactive.WatchOption

// WatchReactive watches a reactive attribute on obj from node (Python:
// textual.reactive._watch, exposed as DOMNode.watch).
//
// node is the watcher (it is pruned when its ReactiveClosing reports true) and
// callback may be func(), func(newValue) or func(oldValue, newValue) with any
// compatible parameter types. init controls whether the callback is invoked
// immediately with the current value as both old and new value (default true).
// Duplicate callbacks are ignored, as in Python.
//
// WatchReactive is safe for concurrent use. Prefer Reactive.WatchChanges for
// new code, which avoids the attribute name string and the reflective callback
// invocation.
var WatchReactive = txreactive.WatchReactive

// WithReactiveAlwaysUpdate sets whether watchers run even when the new value
// equals the old value.
var WithReactiveAlwaysUpdate = txreactive.WithReactiveAlwaysUpdate

// WithReactiveBindings sets whether a change refreshes bindings.
var WithReactiveBindings = txreactive.WithReactiveBindings

// WithReactiveCompute sets whether compute methods are run when the attribute
// changes (Python's Reactive(compute=...) argument).
var WithReactiveCompute = txreactive.WithReactiveCompute

// WithReactiveInit sets whether watchers and computes run on initialization
// (post mount).
var WithReactiveInit = txreactive.WithReactiveInit

// WithReactiveLayout sets whether a change performs a layout.
var WithReactiveLayout = txreactive.WithReactiveLayout

// WithReactiveRecompose sets whether a change recomposes the widget.
var WithReactiveRecompose = txreactive.WithReactiveRecompose

// WithReactiveRepaint sets whether a change performs a repaint.
var WithReactiveRepaint = txreactive.WithReactiveRepaint

// WithReactiveToggleClass sets CSS classname(s) to toggle based on the
// truthiness of the value (Python's toggle_class argument).
var WithReactiveToggleClass = txreactive.WithReactiveToggleClass

// WithSignalErrorHandler sets a handler for panics raised by signal callbacks
// (Python logs the error and continues publishing to other subscribers). If no
// handler is set, callback panics are ignored after being recovered.
var WithSignalErrorHandler = txreactive.WithSignalErrorHandler

// WithWatchInit controls whether WatchChanges invokes the callback immediately
// with the current value as both old and new value (default true, matching
// Python's watch(..., init=True)).
var WithWatchInit = txreactive.WithWatchInit

package reactive

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// reactive.go is a Go port of textual/reactive.py.
//
// Python's Reactive is a descriptor: a class-level object attached to
// attributes through __set_name__, storing per-instance values in
// `_reactive_<name>` attributes and discovering watch/validate/compute methods
// by naming convention. Go has neither descriptors nor dynamic attribute
// lookup, so this port splits the same responsibilities differently:
//
//   - Reactive[T] is a generic, reusable descriptor value. It holds the
//     configuration, hooks and the stored value for one attribute. Call Bind
//     to attach it to a host (a DOMNode-like object implementing ReactiveHost)
//     and register its attribute name; Get and Set then read and write it.
//   - Hooks are registered explicitly, mirroring the Python naming
//     conventions: Watch / PrivateWatch (watch_<name> / _watch_<name>),
//     Validate / PrivateValidate (validate_<name> / _validate_<name>) and
//     Compute / PrivateCompute (compute_<name> / _compute_<name>). Private and
//     public watchers are invoked in the Python order (private first); both
//     validators are applied in order (private then public).
//   - ReactiveState is the per-host bookkeeping that Python keeps in
//     `_reactives`, `__watchers` and `__computes`: registered attributes,
//     external watchers and compute attributes.
//   - ReactiveHost is the interface the host implements for side effects:
//     checking node initialisation, toggling classes, refreshing, refreshing
//     bindings, scheduling callbacks and reporting closing state.
//
// Constructors:
//
//	NewReactive            <-> Python reactive(...)   (init defaults to true)
//	NewReactiveDescriptor  <-> Python Reactive(...)   (init defaults to false)
//	NewVar                 <-> Python var(...)        (no repaint/layout, init true)
//
// The Func and Initialize variants of each constructor accept Python's
// callable defaults (reactive(lambda: ...)) and Initialize callbacks.

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// ReactiveError is the base error for reactive errors
// (Python: textual.reactive.ReactiveError).
//
//nolint:revive // exported name is part of the public API.
type ReactiveError struct {
	Message string
}

// NewReactiveError creates a ReactiveError with the given message.
func NewReactiveError(message string) *ReactiveError { return &ReactiveError{Message: message} }

// Error implements the error interface.
func (e *ReactiveError) Error() string { return e.Message }

// TooManyComputesError is returned when an attribute has both a public and a
// private compute method (Python: textual.reactive.TooManyComputesError).
type TooManyComputesError struct {
	ReactiveName string
	Message      string
}

// NewTooManyComputesError creates a TooManyComputesError for the named
// reactive, using Python's message: reactive '<name>' can't have two computes.
func NewTooManyComputesError(reactiveName string) *TooManyComputesError {
	return &TooManyComputesError{
		ReactiveName: reactiveName,
		Message:      "reactive " + txpycompat.StrRepr(reactiveName) + " can't have two computes.",
	}
}

// Error implements the error interface.
func (e *TooManyComputesError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "reactive " + txpycompat.StrRepr(e.ReactiveName) + " can't have two computes."
}

// Unwrap allows errors.As to match a *ReactiveError, mirroring the Python
// exception hierarchy (TooManyComputesError subclasses ReactiveError).
func (e *TooManyComputesError) Unwrap() error { return NewReactiveError(e.Error()) }

// ReactiveReadOnlyError is returned when setting a reactive attribute that has
// a compute method (Python raises AttributeError).
//
//nolint:revive // exported name is part of the public API.
type ReactiveReadOnlyError struct {
	Message string
}

// NewReactiveReadOnlyError creates a ReactiveReadOnlyError.
func NewReactiveReadOnlyError(message string) *ReactiveReadOnlyError {
	return &ReactiveReadOnlyError{Message: message}
}

// Error implements the error interface.
func (e *ReactiveReadOnlyError) Error() string { return e.Message }

// ---------------------------------------------------------------------------
// Initialize and Awaitable
// ---------------------------------------------------------------------------

// Initialize defers the default value of a Reactive to a callback that
// receives the host object (Python: textual.reactive.Initialize).
//
// Example:
//
//	names := NewReactiveInitialize(Initialize[[]string]{Callback: func(h ReactiveHost) []string {
//	    return h.(*MyApp).GetNames()
//	}})
type Initialize[T any] struct {
	// Callback returns the default value for host.
	Callback func(host ReactiveHost) T
}

// NewInitialize creates an Initialize with the given callback.
func NewInitialize[T any](callback func(host ReactiveHost) T) Initialize[T] {
	return Initialize[T]{Callback: callback}
}

// Resolve evaluates the Initialize callback for host (Python: Initialize.__call__).
func (i Initialize[T]) Resolve(host ReactiveHost) T {
	if i.Callback == nil {
		var zero T
		return zero
	}
	return i.Callback(host)
}

// Awaitable is the Go equivalent of a Python awaitable returned by an async
// watcher (Python: inspect.isawaitable). Await performs the pending work.
type Awaitable interface {
	Await() error
}

// ---------------------------------------------------------------------------
// Reactive configuration
// ---------------------------------------------------------------------------

type reactiveConfig struct {
	layout       bool
	repaint      bool
	init         bool
	alwaysUpdate bool
	runCompute   bool
	recompose    bool
	bindings     bool
	toggleClass  string
}

// ReactiveOption configures a Reactive created by NewReactive, NewVar, etc.
// (the Go equivalent of the keyword-only arguments of textual.reactive.Reactive).
//
//nolint:revive // exported name is part of the public API.
type ReactiveOption func(*reactiveConfig)

// WithReactiveLayout sets whether a change performs a layout.
func WithReactiveLayout(layout bool) ReactiveOption {
	return func(config *reactiveConfig) { config.layout = layout }
}

// WithReactiveRepaint sets whether a change performs a repaint.
func WithReactiveRepaint(repaint bool) ReactiveOption {
	return func(config *reactiveConfig) { config.repaint = repaint }
}

// WithReactiveInit sets whether watchers and computes run on initialization
// (post mount).
func WithReactiveInit(init bool) ReactiveOption {
	return func(config *reactiveConfig) { config.init = init }
}

// WithReactiveAlwaysUpdate sets whether watchers run even when the new value
// equals the old value.
func WithReactiveAlwaysUpdate(alwaysUpdate bool) ReactiveOption {
	return func(config *reactiveConfig) { config.alwaysUpdate = alwaysUpdate }
}

// WithReactiveCompute sets whether compute methods are run when the attribute
// changes (Python's Reactive(compute=...) argument).
func WithReactiveCompute(compute bool) ReactiveOption {
	return func(config *reactiveConfig) { config.runCompute = compute }
}

// WithReactiveRecompose sets whether a change recomposes the widget.
func WithReactiveRecompose(recompose bool) ReactiveOption {
	return func(config *reactiveConfig) { config.recompose = recompose }
}

// WithReactiveBindings sets whether a change refreshes bindings.
func WithReactiveBindings(bindings bool) ReactiveOption {
	return func(config *reactiveConfig) { config.bindings = bindings }
}

// WithReactiveToggleClass sets CSS classname(s) to toggle based on the
// truthiness of the value (Python's toggle_class argument).
func WithReactiveToggleClass(toggleClass string) ReactiveOption {
	return func(config *reactiveConfig) { config.toggleClass = toggleClass }
}

// reactiveDefaults returns the defaults of Python's lowercase reactive()
// constructor.
func reactiveDefaults() reactiveConfig {
	return reactiveConfig{
		layout:       false,
		repaint:      true,
		init:         true,
		alwaysUpdate: false,
		runCompute:   true,
		recompose:    false,
		bindings:     false,
		toggleClass:  "",
	}
}

// reactiveDescriptorDefaults returns the defaults of Python's Reactive class
// constructor (init defaults to false).
func reactiveDescriptorDefaults() reactiveConfig {
	config := reactiveDefaults()
	config.init = false
	return config
}

// varDefaults returns the defaults of Python's var() constructor: no repaint or
// layout, init defaults to true, compute still defaults to true.
func varDefaults() reactiveConfig {
	config := reactiveDefaults()
	config.layout = false
	config.repaint = false
	return config
}

func applyReactiveOptions(config reactiveConfig, options []ReactiveOption) reactiveConfig {
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// ---------------------------------------------------------------------------
// Hooks
// ---------------------------------------------------------------------------

// watchFunc is an adapted watcher that may return an Awaitable (nil when
// synchronous).
type watchFunc[T any] func(oldValue, value T) Awaitable

// adaptWatchFunc adapts a user watch callback to the internal two-argument
// form. Supported shapes mirror Python watch methods of one, two or zero
// parameters, optionally returning an error (treated as a raised exception)
// or an Awaitable (scheduled like an async watcher).
func adaptWatchFunc[T any](fn any) (watchFunc[T], error) {
	if fn == nil {
		//nolint:nilnil // A nil callback means "no watcher", not an error.
		return nil, nil
	}
	switch callback := fn.(type) {
	case func():
		return func(_, _ T) Awaitable { callback(); return nil }, nil
	case func(T):
		return func(_, value T) Awaitable { callback(value); return nil }, nil
	case func(oldValue, value T):
		return func(oldValue, value T) Awaitable { callback(oldValue, value); return nil }, nil
	case func() error:
		return func(_, _ T) Awaitable {
			if err := callback(); err != nil {
				panic(err)
			}
			return nil
		}, nil
	case func(T) error:
		return func(_, value T) Awaitable {
			if err := callback(value); err != nil {
				panic(err)
			}
			return nil
		}, nil
	case func(oldValue, value T) error:
		return func(oldValue, value T) Awaitable {
			if err := callback(oldValue, value); err != nil {
				panic(err)
			}
			return nil
		}, nil
	case func() Awaitable:
		return func(_, _ T) Awaitable { return callback() }, nil
	case func(T) Awaitable:
		return func(_, value T) Awaitable { return callback(value) }, nil
	case func(oldValue, value T) Awaitable:
		return callback, nil
	default:
		return nil, fmt.Errorf(
			"textual: unsupported watch callback type %T; expected func(), func(T), func(old, new T) or one returning error/Awaitable",
			fn,
		)
	}
}

// ---------------------------------------------------------------------------
// ReactiveState
// ---------------------------------------------------------------------------

// reactiveAttribute is the type-erased view of a *Reactive[T] used by
// ReactiveState.
//
//nolint:revive // exported name is part of the public API.
type ReactiveAttribute interface {
	attrName() string
	attrInitialize()
	attrGetAny() any
	attrHasCompute() bool
	attrComputeAndCheck()
	// attrSetAlwaysAny sets the attribute using SetAlways semantics, converting
	// value to the descriptor's type.
	AttrSetAlwaysAny(value any) error
	// AttrSetRawAny sets the stored value without validators or watchers,
	// converting value to the descriptor's type.
	AttrSetRawAny(value any) error
	// attrWatchInvoker adapts callback (func(), func(T), func(old, new T) and
	// their error/Awaitable variants, including `any`-typed parameters) into a
	// typed invocation closure.
	attrWatchInvoker(callback any) (func(node ReactiveHost, oldValue, newValue any), error)
	// attrWatchAny adapts a func(value any) callback for data binding.
	AttrWatchAny(callback func(value any)) func(node ReactiveHost, oldValue, newValue any)
}

//nolint:revive // exported name is part of the public API.
type ReactiveWatcher struct {
	Node ReactiveHost
	// callback is the original Go callback, retained for duplicate detection.
	callback any
	// invoke is the direct, typed invocation callback used by WatchChanges.
	invoke func(oldValue, newValue any)
	// dispatch invokes an external watcher registered with WatchReactive. It
	// receives the watcher node for scheduling awaitables.
	Dispatch func(node ReactiveHost, oldValue, newValue any)
	// id identifies this registration for unwatching.
	id uint64
	// order is the monotonically increasing registration sequence, used to
	// keep dispatch deterministic.
	order uint64
}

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
//
//nolint:revive // exported name is part of the public API.
type ReactiveState struct {
	Mu             sync.RWMutex
	attributes     map[string]ReactiveAttribute
	attributeOrder []string
	Watchers       map[string][]ReactiveWatcher
	Computes       []string
	nextWatcherID  atomic.Uint64
	nextWatchOrder atomic.Uint64
}

// NewReactiveState creates an empty ReactiveState.
func NewReactiveState() *ReactiveState {
	return &ReactiveState{
		attributes: map[string]ReactiveAttribute{},
		Watchers:   map[string][]ReactiveWatcher{},
	}
}

func (s *ReactiveState) ensureLocked() {
	if s.attributes == nil {
		s.attributes = map[string]ReactiveAttribute{}
	}
	if s.Watchers == nil {
		s.Watchers = map[string][]ReactiveWatcher{}
	}
}

func (s *ReactiveState) bindAttribute(attribute ReactiveAttribute) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.ensureLocked()
	name := attribute.attrName()
	if _, exists := s.attributes[name]; !exists {
		s.attributeOrder = append(s.attributeOrder, name)
	}
	s.attributes[name] = attribute
}

func (s *ReactiveState) addCompute(name string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, existing := range s.Computes {
		if existing == name {
			return
		}
	}
	s.Computes = append(s.Computes, name)
}

// HasAttribute reports whether a reactive with the given name is registered on
// the host.
func (s *ReactiveState) HasAttribute(name string) bool {
	if s == nil {
		return false
	}
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	_, ok := s.attributes[name]
	return ok
}

// attribute returns the descriptor registered for name, or nil.
func (s *ReactiveState) Attribute(name string) ReactiveAttribute {
	if s == nil {
		return nil
	}
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return s.attributes[name]
}

// AttributeNames returns the registered reactive attribute names in
// registration order.
func (s *ReactiveState) AttributeNames() []string {
	if s == nil {
		return nil
	}
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	names := make([]string, 0, len(s.attributes))
	seen := make(map[string]struct{}, len(s.attributes))
	for _, name := range s.attributeOrder {
		if _, ok := s.attributes[name]; !ok {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

// GetAttribute returns the current value of the named reactive attribute,
// reading it through its descriptor (which initializes or computes it as
// needed). ok is false when no such attribute is registered.
func (s *ReactiveState) GetAttribute(name string) (any, bool) {
	if s == nil {
		return nil, false
	}
	s.Mu.RLock()
	attribute, ok := s.attributes[name]
	s.Mu.RUnlock()
	if !ok {
		return nil, false
	}
	return attribute.attrGetAny(), true
}

// getAttributeValue is GetAttribute without triggering the descriptor's Get
// when it is not registered.
func (s *ReactiveState) GetAttributeValue(name string) (any, bool) {
	return s.GetAttribute(name)
}

func (s *ReactiveState) orderedAttributes() []ReactiveAttribute {
	if s == nil {
		return nil
	}
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	attributes := make([]ReactiveAttribute, 0, len(s.attributes))
	seen := make(map[string]struct{}, len(s.attributes))
	for _, name := range s.attributeOrder {
		if attribute, ok := s.attributes[name]; ok {
			if _, duplicate := seen[name]; duplicate {
				continue
			}
			seen[name] = struct{}{}
			attributes = append(attributes, attribute)
		}
	}
	return attributes
}

// addWatcher registers a watcher for the named attribute and returns its
// registration id. Duplicate detection for any-typed callbacks is performed
// by the caller while holding the same lock via watcherExistsLocked.
func (s *ReactiveState) AddWatcherLocked(name string, watcher ReactiveWatcher) uint64 {
	s.ensureLocked()
	id := s.nextWatcherID.Add(1)
	watcher.id = id
	watcher.order = s.nextWatchOrder.Add(1)
	s.Watchers[name] = append(s.Watchers[name], watcher)
	return id
}

// watchersSnapshot returns a copy of the live watchers for name in
// deterministic (registration) order. Watchers whose node is closing are
// pruned.
func (s *ReactiveState) watchersSnapshot(name string) []ReactiveWatcher {
	if s == nil {
		return nil
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	watchers := s.Watchers[name]
	if len(watchers) == 0 {
		return nil
	}
	kept := make([]ReactiveWatcher, 0, len(watchers))
	for _, watcher := range watchers {
		if watcher.Node != nil && watcher.Node.ReactiveClosing() {
			continue
		}
		kept = append(kept, watcher)
	}
	if len(kept) == 0 {
		delete(s.Watchers, name)
		return nil
	}
	slices.SortFunc(kept, func(first, second ReactiveWatcher) int {
		return cmp.Compare(first.order, second.order)
	})
	s.Watchers[name] = kept
	return append([]ReactiveWatcher(nil), kept...)
}

// removeWatcher removes the watcher with the given registration id from name.
func (s *ReactiveState) removeWatcher(name string, id uint64) {
	if s == nil || id == 0 {
		return
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	watchers := s.Watchers[name]
	kept := watchers[:0]
	for _, watcher := range watchers {
		if watcher.id != id {
			kept = append(kept, watcher)
		}
	}
	if len(kept) == 0 {
		delete(s.Watchers, name)
		return
	}
	s.Watchers[name] = kept
}

// watcherCount reports how many watchers are registered for name.
func (s *ReactiveState) WatcherCount(name string) int {
	if s == nil {
		return 0
	}
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return len(s.Watchers[name])
}

// ---------------------------------------------------------------------------
// ReactiveHost
// ---------------------------------------------------------------------------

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
//
//nolint:revive // exported name is part of the public API.
type ReactiveHost interface {
	// ReactiveNodeName returns the name of the host's type, used in error
	// messages (Python: obj.__class__.__name__).
	ReactiveNodeName() string
	// ReactiveInitialized reports whether the node's data has been
	// initialised (Python checks hasattr(obj, "id") on read and
	// hasattr(obj, "_id") on write).
	ReactiveInitialized() bool
	// ReactiveState returns the host's reactive state. It must not be nil.
	ReactiveState() *ReactiveState
	// ReactiveSetClass adds or removes CSS classes from the node
	// (DOMNode.set_class).
	ReactiveSetClass(add bool, classNames ...string)
	// ReactiveRefresh requests a refresh (DOMNode.refresh).
	ReactiveRefresh(repaint, layout, recompose bool)
	// ReactiveRefreshBindings prompts binding displays to update
	// (DOMNode.refresh_bindings).
	ReactiveRefreshBindings()
	// ReactiveCallNext schedules callback to run after the current message
	// (DOMNode.call_next).
	ReactiveCallNext(callback func())
	// ReactiveClosing reports whether the node is closing (DOMNode._closing).
	ReactiveClosing() bool
}

// ReactiveHostBase provides default (no-op) implementations of the side-effect
// methods of ReactiveHost. Embed it in a host and override what you need; the
// host still has to implement ReactiveNodeName, ReactiveInitialized and
// ReactiveState.
//
//nolint:revive // exported name is part of the public API.
type ReactiveHostBase struct{}

// ReactiveSetClass does nothing by default.
func (ReactiveHostBase) ReactiveSetClass(_ bool, _ ...string) {}

// ReactiveRefresh does nothing by default.
func (ReactiveHostBase) ReactiveRefresh(_, _, _ bool) {}

// ReactiveRefreshBindings does nothing by default.
func (ReactiveHostBase) ReactiveRefreshBindings() {}

// ReactiveCallNext invokes callback immediately by default.
func (ReactiveHostBase) ReactiveCallNext(callback func()) {
	if callback != nil {
		callback()
	}
}

// ReactiveClosing reports false by default.
func (ReactiveHostBase) ReactiveClosing() bool { return false }

// ReactiveContextHost is optionally implemented by hosts that supply a
// context for watcher invocation (Python: DOMNode._context / App._context).
//
//nolint:revive // exported name is part of the public API.
type ReactiveContextHost interface {
	ReactiveContext() context.Context
}

// ---------------------------------------------------------------------------
// Reactive
// ---------------------------------------------------------------------------

// Reactive is a reactive attribute descriptor (Python: textual.reactive.Reactive).
//
// Create one with NewReactive, NewReactiveDescriptor, NewVar or one of their
// Func/Initialize variants, register it on a host with Bind, and then use Get
// and Set. Each Reactive value belongs to a single bound host.
type Reactive[T any] struct {
	// configuration
	layout       bool
	repaint      bool
	init         bool
	alwaysUpdate bool
	runCompute   bool
	recompose    bool
	bindings     bool
	toggleClass  string

	// binding
	name  string
	host  ReactiveHost
	owner reflect.Type
	bound bool

	// default value provider
	makeDefault       func(host ReactiveHost) T
	defaultLiteral    T
	hasLiteralDefault bool

	// hooks
	privateWatch    watchFunc[T]
	publicWatch     watchFunc[T]
	privateValidate func(T) T
	publicValidate  func(T) T
	privateCompute  func() T
	publicCompute   func() T

	// stored value (Python's _reactive_<name> attribute)
	Value    T
	hasValue bool
}

func newLiteralReactive[T any](config reactiveConfig, defaultValue T) *Reactive[T] {
	reactive := newReactive[T](config)
	reactive.defaultLiteral = defaultValue
	reactive.hasLiteralDefault = true
	reactive.makeDefault = func(ReactiveHost) T { return defaultValue }
	return reactive
}

func newFuncReactive[T any](config reactiveConfig, defaultFunc func() T) *Reactive[T] {
	reactive := newReactive[T](config)
	reactive.makeDefault = func(ReactiveHost) T {
		if defaultFunc == nil {
			var zero T
			return zero
		}
		return defaultFunc()
	}
	return reactive
}

func newInitializeReactive[T any](config reactiveConfig, initialize Initialize[T]) *Reactive[T] {
	reactive := newReactive[T](config)
	reactive.makeDefault = initialize.Resolve
	return reactive
}

func newReactive[T any](config reactiveConfig) *Reactive[T] {
	return &Reactive[T]{
		layout:       config.layout,
		repaint:      config.repaint,
		init:         config.init,
		alwaysUpdate: config.alwaysUpdate,
		runCompute:   config.runCompute,
		recompose:    config.recompose,
		bindings:     config.bindings,
		toggleClass:  config.toggleClass,
	}
}

// NewReactive creates a reactive attribute with a literal default value,
// equivalent to Python's reactive(...). init defaults to true.
func NewReactive[T any](defaultValue T, opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(reactiveDefaults(), opts)
	return newLiteralReactive(config, defaultValue)
}

// NewReactiveFunc creates a reactive attribute whose default is produced by a
// callable (Python: reactive(lambda: ...)). init defaults to true.
func NewReactiveFunc[T any](defaultFunc func() T, opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(reactiveDefaults(), opts)
	return newFuncReactive(config, defaultFunc)
}

// NewReactiveInitialize creates a reactive attribute whose default comes from
// an Initialize callback receiving the host (Python: reactive(Initialize(...))).
// init defaults to true.
func NewReactiveInitialize[T any](initialize Initialize[T], opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(reactiveDefaults(), opts)
	return newInitializeReactive(config, initialize)
}

// NewReactiveDescriptor creates a reactive attribute with the defaults of
// Python's Reactive class constructor; notably init defaults to false.
func NewReactiveDescriptor[T any](defaultValue T, opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(reactiveDescriptorDefaults(), opts)
	return newLiteralReactive(config, defaultValue)
}

// NewReactiveDescriptorFunc is NewReactiveDescriptor with a callable default.
func NewReactiveDescriptorFunc[T any](defaultFunc func() T, opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(reactiveDescriptorDefaults(), opts)
	return newFuncReactive(config, defaultFunc)
}

// NewReactiveDescriptorInitialize is NewReactiveDescriptor with an Initialize
// default.
func NewReactiveDescriptorInitialize[T any](initialize Initialize[T], opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(reactiveDescriptorDefaults(), opts)
	return newInitializeReactive(config, initialize)
}

// NewVar creates a reactive attribute without automatic refresh, equivalent to
// Python's var(...). layout and repaint default to false, init to true and
// compute to true.
func NewVar[T any](defaultValue T, opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(varDefaults(), opts)
	return newLiteralReactive(config, defaultValue)
}

// NewVarFunc is NewVar with a callable default.
func NewVarFunc[T any](defaultFunc func() T, opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(varDefaults(), opts)
	return newFuncReactive(config, defaultFunc)
}

// NewVarInitialize is NewVar with an Initialize default.
func NewVarInitialize[T any](initialize Initialize[T], opts ...ReactiveOption) *Reactive[T] {
	config := applyReactiveOptions(varDefaults(), opts)
	return newInitializeReactive(config, initialize)
}

// Bind registers the reactive attribute on host under name.
//
// A Reactive must be bound before Get, Set or Initialize; a reactive can only
// be bound once, and two reactive attributes on the same host cannot share a
// name.
func (r *Reactive[T]) Bind(host ReactiveHost, name string) error {
	if r == nil {
		return NewReactiveError("cannot bind a nil reactive")
	}
	if host == nil {
		return NewReactiveError("cannot bind a reactive to a nil host")
	}
	if name == "" {
		return NewReactiveError("reactive attribute name must not be empty")
	}
	if r.bound {
		return NewReactiveError(fmt.Sprintf("reactive %q is already bound", r.name))
	}
	state := host.ReactiveState()
	if state == nil {
		return NewReactiveError(fmt.Sprintf("host %s has no reactive state", host.ReactiveNodeName()))
	}
	if state.HasAttribute(name) {
		return NewReactiveError(fmt.Sprintf(
			"reactive attribute %q is already registered on %s",
			name, host.ReactiveNodeName(),
		))
	}
	r.name = name
	r.host = host
	r.owner = reflect.TypeOf(host)
	r.bound = true
	state.bindAttribute(r)
	if r.hasCompute() {
		state.addCompute(name)
	}
	return nil
}

// Name returns the attribute name set by Bind (Python: Reactive.name).
func (r *Reactive[T]) Name() string {
	if r == nil {
		return ""
	}
	return r.name
}

// Owner returns the type of the bound host (Python: Reactive.owner, the class
// where the reactive was declared), or nil if unbound.
func (r *Reactive[T]) Owner() reflect.Type {
	if r == nil {
		return nil
	}
	return r.owner
}

// Host returns the bound host, or nil if unbound.
func (r *Reactive[T]) Host() ReactiveHost {
	if r == nil {
		return nil
	}
	return r.host
}

// IsBound reports whether the reactive has been bound to a host.
func (r *Reactive[T]) IsBound() bool { return r != nil && r.bound }

// IsInitialized reports whether the stored value has been initialised.
func (r *Reactive[T]) IsInitialized() bool { return r != nil && r.hasValue }

// HasCompute reports whether a compute hook is registered.
func (r *Reactive[T]) HasCompute() bool { return r.hasCompute() }

func (r *Reactive[T]) hasCompute() bool {
	return r != nil && (r.publicCompute != nil || r.privateCompute != nil)
}

// requireHost returns the bound host or panics with a *ReactiveError.
func (r *Reactive[T]) requireHost(action string) ReactiveHost {
	if r == nil || !r.bound || r.host == nil {
		panic(NewReactiveError("reactive is not bound to a host; call Bind before " + action + " it"))
	}
	return r.host
}

// hostForSet returns the bound host if the node is initialized, or an error
// matching Python's checks in Reactive._set.
func (r *Reactive[T]) hostForSet() (ReactiveHost, error) {
	if r == nil || !r.bound || r.host == nil {
		return nil, NewReactiveError("reactive is not bound to a host; call Bind before setting it")
	}
	if !r.host.ReactiveInitialized() {
		return nil, NewReactiveError(fmt.Sprintf(
			"Node is missing data; Check you are calling super().__init__(...) in the %s() constructor, before setting reactives.",
			r.host.ReactiveNodeName(),
		))
	}
	return r.host, nil
}

// Initialize sets the default value if the attribute is not initialised yet
// and, when init is true, invokes watchers (Python: Reactive._initialize_reactive).
func (r *Reactive[T]) Initialize() error {
	if r == nil || !r.bound || r.host == nil {
		return NewReactiveError("reactive is not bound to a host; call Bind before initializing it")
	}
	r.initializeAttribute()
	return nil
}

// initializeAttribute is the implementation of Initialize.
func (r *Reactive[T]) initializeAttribute() {
	if r.hasValue {
		return
	}
	if r.hasCompute() && r.init {
		r.Value = r.compute()
	} else if r.makeDefault != nil {
		r.Value = r.makeDefault(r.host)
	}
	r.hasValue = true
	if r.toggleClass != "" && r.host != nil {
		r.host.ReactiveSetClass(ReactiveTruthy(any(r.Value)), strings.Fields(r.toggleClass)...)
	}
	if r.init {
		r.checkWatchers(r.Value)
	}
}

// compute invokes the registered compute hook.
func (r *Reactive[T]) compute() T {
	if r.privateCompute != nil {
		return r.privateCompute()
	}
	if r.publicCompute != nil {
		return r.publicCompute()
	}
	var zero T
	return zero
}

// Get returns the reactive value (Python: Reactive.__get__).
//
// If the host has not been initialised, Get panics with a *ReactiveError,
// matching the ReactiveError raised by Python. If a compute hook is
// registered, the compute hook is invoked on every read, its result stored,
// and watchers are checked with the old value.
func (r *Reactive[T]) Get() T {
	host := r.requireHost("getting")
	if !host.ReactiveInitialized() {
		panic(NewReactiveError(fmt.Sprintf(
			"Node is missing data; Check you are calling super().__init__(...) in the %s() constructor, before getting reactives.",
			host.ReactiveNodeName(),
		)))
	}
	if !r.hasValue {
		r.initializeAttribute()
	}
	if r.hasCompute() {
		oldValue := r.Value
		value := r.compute()
		r.Value = value
		r.checkWatchers(oldValue)
		return value
	}
	return r.Value
}

// Set sets the reactive value (Python: Reactive.__set__).
//
// It returns a *ReactiveError when the host or reactive is not ready, and a
// *ReactiveReadOnlyError when the attribute has a compute hook.
func (r *Reactive[T]) Set(value T) error {
	return r.set(value, false)
}

// SetAlways sets the reactive value, running watchers and computes even when
// the value equals the current value. It corresponds to Reactive._set(...,
// always=True) and to setting a value wrapped in Python's _Mutated wrapper
// (used by mutate_reactive and data_bind).
func (r *Reactive[T]) SetAlways(value T) error {
	return r.set(value, true)
}

// Mutate forces an update to a mutable reactive value (Python:
// DOMNode.mutate_reactive): the current value is re-set with always=true, so
// watchers run and computes happen even though the value is equal.
func (r *Reactive[T]) Mutate() error {
	if r == nil || !r.bound || r.host == nil {
		return NewReactiveError("reactive is not bound to a host; call Bind before mutating it")
	}
	if !r.hasValue {
		return NewReactiveError(fmt.Sprintf("reactive attribute %q has not been initialized", r.name))
	}
	return r.set(r.Value, true)
}

// SetRaw sets the stored value without running validators, watchers, compute
// or refresh (Python: DOMNode.set_reactive writes `_reactive_<name>` directly).
func (r *Reactive[T]) SetRaw(value T) error {
	if r == nil || !r.bound || r.host == nil {
		return NewReactiveError("reactive is not bound to a host")
	}
	r.Value = value
	r.hasValue = true
	return nil
}

func (r *Reactive[T]) set(value T, always bool) error {
	host, err := r.hostForSet()
	if err != nil {
		return err
	}
	r.initializeAttribute()
	if r.hasCompute() {
		return NewReactiveReadOnlyError(fmt.Sprintf(
			"Can't set %s.%s; reactive attributes with a compute method are read-only",
			host.ReactiveNodeName(),
			txpycompat.StrRepr(r.name),
		))
	}
	currentValue := r.Value
	// Private then public validators.
	if r.privateValidate != nil {
		value = r.privateValidate(value)
	}
	if r.publicValidate != nil {
		value = r.publicValidate(value)
	}
	// Toggle classes using the value's truthiness. This happens even when the
	// value has not changed.
	if r.toggleClass != "" {
		host.ReactiveSetClass(ReactiveTruthy(any(value)), strings.Fields(r.toggleClass)...)
	}
	// If the value has changed, or this is the first time setting the value...
	if always || r.alwaysUpdate || !reactiveValuesEqual(any(currentValue), any(value)) {
		r.Value = value
		r.checkWatchers(currentValue)
		if r.runCompute {
			ComputeReactives(host)
		}
		if r.bindings {
			host.ReactiveRefreshBindings()
		}
		if r.layout || r.repaint || r.recompose {
			host.ReactiveRefresh(r.repaint, r.layout, r.recompose)
		}
	}
	return nil
}

// checkWatchers invokes private and public watchers and then any external
// watchers registered for the attribute (Python: Reactive._check_watchers).
//
// External watchers are snapshotted under the state lock and invoked without
// it, so callbacks may freely read, set or watch other reactives.
func (r *Reactive[T]) checkWatchers(oldValue T) {
	host := r.host
	newValue := r.Value
	if r.privateWatch != nil {
		scheduleReactiveAwait(host, r.privateWatch(oldValue, newValue))
	}
	if r.publicWatch != nil {
		scheduleReactiveAwait(host, r.publicWatch(oldValue, newValue))
	}
	if host == nil {
		return
	}
	state := host.ReactiveState()
	if state == nil {
		return
	}
	watchers := state.watchersSnapshot(r.name)
	for _, watcher := range watchers {
		if watcher.invoke != nil {
			watcher.invoke(any(oldValue), any(newValue))
			continue
		}
		if watcher.Dispatch != nil {
			watcher.Dispatch(watcher.Node, any(oldValue), any(newValue))
		}
	}
}

// computeAndCheck implements the per-attribute part of Reactive._compute.
func (r *Reactive[T]) computeAndCheck() {
	if !r.hasCompute() {
		return
	}
	var current T
	compare := false
	if r.hasValue {
		current = r.Value
		compare = true
	} else if r.hasLiteralDefault {
		current = r.defaultLiteral
		compare = true
	}
	value := r.compute()
	r.Value = value
	r.hasValue = true
	if !compare || !reactiveValuesEqual(any(value), any(current)) {
		r.checkWatchers(current)
	}
}

// Watch registers the public watcher (Python: watch_<name>).
//
// The callback may be func(), func(T), func(oldValue, newValue T), or one of
// those returning error (treated as a raised exception) or Awaitable (scheduled
// like an async watcher). Passing nil clears the watcher.
func (r *Reactive[T]) Watch(fn any) error {
	watcher, err := adaptWatchFunc[T](fn)
	if err != nil {
		return err
	}
	r.publicWatch = watcher
	return nil
}

// PrivateWatch registers the private watcher (Python: _watch_<name>). It runs
// before the public watcher.
func (r *Reactive[T]) PrivateWatch(fn any) error {
	watcher, err := adaptWatchFunc[T](fn)
	if err != nil {
		return err
	}
	r.privateWatch = watcher
	return nil
}

// Validate registers the public validator (Python: validate_<name>). It is
// applied after the private validator.
func (r *Reactive[T]) Validate(fn func(T) T) { r.publicValidate = fn }

// PrivateValidate registers the private validator (Python: _validate_<name>).
// It is applied before the public validator.
func (r *Reactive[T]) PrivateValidate(fn func(T) T) { r.privateValidate = fn }

// Compute registers the public compute hook (Python: compute_<name>).
//
// It returns a *TooManyComputesError when a private compute is already
// registered. Passing nil clears the public compute.
func (r *Reactive[T]) Compute(fn func() T) error {
	if fn == nil {
		r.publicCompute = nil
		return nil
	}
	if r.privateCompute != nil {
		return NewTooManyComputesError(r.name)
	}
	r.publicCompute = fn
	if r.bound && r.host != nil {
		if state := r.host.ReactiveState(); state != nil {
			state.addCompute(r.name)
		}
	}
	return nil
}

// PrivateCompute registers the private compute hook (Python: _compute_<name>).
//
// It returns a *TooManyComputesError when a public compute is already
// registered. Passing nil clears the private compute.
func (r *Reactive[T]) PrivateCompute(fn func() T) error {
	if fn == nil {
		r.privateCompute = nil
		return nil
	}
	if r.publicCompute != nil {
		return NewTooManyComputesError(r.name)
	}
	r.privateCompute = fn
	if r.bound && r.host != nil {
		if state := r.host.ReactiveState(); state != nil {
			state.addCompute(r.name)
		}
	}
	return nil
}

// attrName implements reactiveAttribute.
func (r *Reactive[T]) attrName() string { return r.name }

// attrInitialize implements reactiveAttribute.
func (r *Reactive[T]) attrInitialize() { r.initializeAttribute() }

// attrGetAny implements reactiveAttribute.
func (r *Reactive[T]) attrGetAny() any { return r.Get() }

// attrHasCompute implements reactiveAttribute.
func (r *Reactive[T]) attrHasCompute() bool { return r.hasCompute() }

// attrComputeAndCheck implements reactiveAttribute.
func (r *Reactive[T]) attrComputeAndCheck() { r.computeAndCheck() }

// attrSetAlwaysAny implements reactiveAttribute.
func (r *Reactive[T]) AttrSetAlwaysAny(value any) error {
	typed, ok := ReactiveCastValue[T](value)
	if !ok {
		return txtexterrors.NewDOMTypeError(fmt.Sprintf("cannot set reactive %s to %T", txpycompat.StrRepr(r.name), value))
	}
	return r.SetAlways(typed)
}

// AttrSetRawAny implements reactiveAttribute.
func (r *Reactive[T]) AttrSetRawAny(value any) error {
	typed, ok := ReactiveCastValue[T](value)
	if !ok {
		return txtexterrors.NewDOMTypeError(fmt.Sprintf("cannot set reactive value of type %T to %T", value, typed))
	}
	return r.SetRaw(typed)
}

// attrWatchInvoker implements reactiveAttribute.
func (r *Reactive[T]) attrWatchInvoker(callback any) (func(node ReactiveHost, oldValue, newValue any), error) {
	watcher, err := adaptWatchFunc[T](callback)
	if err == nil && watcher != nil {
		return func(node ReactiveHost, oldValue, newValue any) {
			oldTyped, _ := oldValue.(T)
			newTyped, _ := newValue.(T)
			scheduleReactiveAwait(node, watcher(oldTyped, newTyped))
		}, nil
	}
	// Fall back to `any`-typed callback shapes such as func(any) or
	// func(oldValue, newValue any).
	if anyWatcher, anyErr := adaptWatchFunc[any](callback); anyErr == nil && anyWatcher != nil {
		return func(node ReactiveHost, oldValue, newValue any) {
			scheduleReactiveAwait(node, anyWatcher(oldValue, newValue))
		}, nil
	}
	if callback == nil {
		return nil, NewReactiveError("watch callback must not be nil")
	}
	return nil, NewReactiveError(fmt.Sprintf(
		"unsupported watch callback type %T; expected func(), func(T), func(old, new T) or one returning error/Awaitable",
		callback,
	))
}

// attrWatchAny implements reactiveAttribute.
func (r *Reactive[T]) AttrWatchAny(callback func(value any)) func(node ReactiveHost, oldValue, newValue any) {
	return func(_ ReactiveHost, _ any, newValue any) {
		typed, _ := newValue.(T)
		callback(any(typed))
	}
}

// reactiveCastValue converts value to T, allowing nil for nilable T.
//
//nolint:revive // exported name is part of the public API.
func ReactiveCastValue[T any](value any) (T, bool) {
	var zero T
	if value == nil {
		switch reflect.TypeFor[T]().Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
			return zero, true
		}
		return zero, false
	}
	typed, ok := value.(T)
	return typed, ok
}

// ---------------------------------------------------------------------------
// Module-level reactive helpers
// ---------------------------------------------------------------------------

// InitializeReactives sets defaults and calls watchers/computes for the first
// time for every reactive registered on host (Python:
// Reactive._initialize_object). It is called when a node is mounted.
func InitializeReactives(host ReactiveHost) {
	if host == nil {
		return
	}
	state := host.ReactiveState()
	if state == nil {
		return
	}
	for _, attribute := range state.orderedAttributes() {
		attribute.attrInitialize()
	}
}

// ComputeReactives invokes all compute hooks registered on host (Python:
// Reactive._compute). It iterates registered compute attributes and updates
// their values, invoking watchers when a computed value changed.
func ComputeReactives(host ReactiveHost) {
	if host == nil {
		return
	}
	state := host.ReactiveState()
	if state == nil {
		return
	}
	state.Mu.RLock()
	computes := append([]string(nil), state.Computes...)
	attributes := make([]ReactiveAttribute, 0, len(computes))
	for _, name := range computes {
		attribute, ok := state.attributes[name]
		if !ok || !attribute.attrHasCompute() {
			continue
		}
		attributes = append(attributes, attribute)
	}
	state.Mu.RUnlock()
	for _, attribute := range attributes {
		attribute.attrComputeAndCheck()
	}
}

// ResetReactiveObject clears the host's external watchers and compute list
// (Python: Reactive._reset_object), to avoid reference cycles when a node is
// closed.
func ResetReactiveObject(host ReactiveHost) {
	if host == nil {
		return
	}
	state := host.ReactiveState()
	if state == nil {
		return
	}
	state.Mu.Lock()
	state.Watchers = nil
	state.Computes = nil
	state.Mu.Unlock()
}

// ClearReactiveWatchers clears any external watchers on host (Python:
// Reactive._clear_watchers).
func ClearReactiveWatchers(host ReactiveHost) {
	if host == nil {
		return
	}
	state := host.ReactiveState()
	if state == nil {
		return
	}
	state.Mu.Lock()
	state.Watchers = nil
	state.Mu.Unlock()
}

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
	if watchFunction == nil {
		return
	}
	watcher, err := adaptWatchFunc[T](watchFunction)
	if err == nil && watcher != nil {
		scheduleReactiveAwait(watcherObject, watcher(oldValue, value))
		return
	}
	if anyWatcher, anyErr := adaptWatchFunc[any](watchFunction); anyErr == nil && anyWatcher != nil {
		scheduleReactiveAwait(watcherObject, anyWatcher(any(oldValue), any(value)))
		return
	}
	if err == nil {
		err = NewReactiveError(fmt.Sprintf("unsupported watch callback type %T", watchFunction))
	}
	panic(err)
}

// AwaitWatcher awaits an awaitable returned from a watcher and then recomputes
// reactive attributes on host (Python: textual.reactive.await_watcher).
//
// Python posts an events.Callback message to the node to run the compute; in
// Go the recompute is scheduled with the host's ReactiveCallNext.
func AwaitWatcher(host ReactiveHost, awaitable Awaitable) error {
	if awaitable == nil {
		return nil
	}
	if err := awaitable.Await(); err != nil {
		return err
	}
	if host == nil {
		return nil
	}
	host.ReactiveCallNext(func() { ComputeReactives(host) })
	return nil
}

// scheduleReactiveAwait schedules an awaitable watcher result on host.
func scheduleReactiveAwait(host ReactiveHost, awaitable Awaitable) {
	if awaitable == nil {
		return
	}
	if host == nil {
		_ = AwaitWatcher(nil, awaitable)
		return
	}
	host.ReactiveCallNext(func() { _ = AwaitWatcher(host, awaitable) })
}

// funcValueID returns the identity of a function value as the address of its
// closure object (the runtime funcval). Unlike the code pointer, this
// distinguishes method values bound to different receivers and distinct
// closures, while still returning the same id for the same function value
// passed more than once (plain functions share a static closure object).
// It returns 0 for nil or non-function values.
func FuncValueID(fn any) uintptr {
	if fn == nil {
		return 0
	}
	value := reflect.ValueOf(fn)
	if !value.IsValid() || value.Kind() != reflect.Func || value.IsNil() {
		return 0
	}
	// An interface holding a func value stores a pointer to the funcval in its
	// data word; that pointer is the identity of the function value.
	type emptyInterface struct {
		typ  unsafe.Pointer
		data unsafe.Pointer
	}
	return uintptr((*emptyInterface)(unsafe.Pointer(&fn)).data)
}

// sameWatcherCallback reports whether two external watcher callbacks are the
// same callback value, mirroring Python's `callback == callback_from_list`
// duplicate check.
//
// Function values are compared by identity (see funcValueID) rather than by
// code pointer: two method values bound to different receivers, or two
// closures created from the same function literal, are distinct callbacks;
// passing the same function value twice is a duplicate.
func SameWatcherCallback(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	firstID := FuncValueID(first)
	secondID := FuncValueID(second)
	return firstID != 0 && firstID == secondID
}

// WatchOption configures typed watcher registration (see
// Reactive.WatchChanges).
type WatchOption func(*watchOptions)

type watchOptions struct {
	init bool
}

// WithWatchInit controls whether WatchChanges invokes the callback immediately
// with the current value as both old and new value (default true, matching
// Python's watch(..., init=True)).
func WithWatchInit(init bool) WatchOption {
	return func(options *watchOptions) { options.init = init }
}

// WatchChanges registers callback to be called whenever this reactive's value
// changes, returning an unsubscribe function.
//
// It is the Go-native, type-safe alternative to WatchReactive: the attribute
// is identified by the *Reactive[T] itself rather than by name, and the
// callback receives typed values, so no reflection or name lookup is involved.
//
// owner is the watcher node (for example the widget that should stop watching
// when it closes); when nil the reactive's own host is used. By default the
// callback is invoked immediately with the current value as both old and new
// value; pass WithWatchInit(false) to skip that initial invocation.
//
// Registering the same callback twice creates two independent watchers, each
// with its own unsubscribe function.
func (r *Reactive[T]) WatchChanges(owner ReactiveHost, callback func(oldValue, newValue T), opts ...WatchOption) (unwatch func()) {
	if r == nil || callback == nil || !r.bound || r.host == nil {
		return func() {}
	}
	state := r.host.ReactiveState()
	if state == nil {
		return func() {}
	}
	if owner == nil {
		owner = r.host
	}
	options := watchOptions{init: true}
	for _, option := range opts {
		if option != nil {
			option(&options)
		}
	}
	if options.init {
		var current T
		if r.hasValue {
			current = r.Value
		} else if r.host.ReactiveInitialized() {
			current = r.Get()
		}
		callback(current, current)
	}
	state.Mu.Lock()
	id := state.AddWatcherLocked(r.name, ReactiveWatcher{
		Node: owner,
		invoke: func(oldValue, newValue any) {
			// Comma-ok handles interface-typed reactives whose value is nil.
			oldTyped, _ := oldValue.(T)
			newTyped, _ := newValue.(T)
			callback(oldTyped, newTyped)
		},
	})
	state.Mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() { state.removeWatcher(r.name, id) })
	}
}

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
func WatchReactive(node ReactiveHost, obj ReactiveHost, attributeName string, callback any, init ...bool) error {
	if obj == nil {
		return NewReactiveError("cannot watch a nil object")
	}
	if callback == nil {
		return NewReactiveError("watch callback must not be nil")
	}
	state := obj.ReactiveState()
	if state == nil {
		return NewReactiveError(fmt.Sprintf("host %s has no reactive state", obj.ReactiveNodeName()))
	}
	initWatcher := true
	if len(init) > 0 {
		initWatcher = init[0]
	}
	if watcherExists(state, attributeName, callback) {
		return nil
	}
	var dispatch func(node ReactiveHost, oldValue, newValue any)
	if attribute := state.Attribute(attributeName); attribute != nil {
		adapter, err := attribute.attrWatchInvoker(callback)
		if err != nil {
			return err
		}
		dispatch = adapter
	} else {
		watcher, err := adaptWatchFunc[any](callback)
		if err != nil || watcher == nil {
			if err == nil {
				err = NewReactiveError(fmt.Sprintf("unsupported watch callback type %T", callback))
			}
			return err
		}
		dispatch = func(node ReactiveHost, oldValue, newValue any) {
			scheduleReactiveAwait(node, watcher(oldValue, newValue))
		}
	}
	if initWatcher {
		current, ok := state.GetAttributeValue(attributeName)
		if !ok {
			current = nil
		}
		dispatch(node, current, current)
	}
	state.Mu.Lock()
	if !state.watcherExistsLocked(attributeName, callback) {
		state.AddWatcherLocked(attributeName, ReactiveWatcher{
			Node:     node,
			callback: callback,
			Dispatch: dispatch,
		})
	}
	state.Mu.Unlock()
	return nil
}

// watcherExists reports whether callback is already registered for name.
func watcherExists(state *ReactiveState, name string, callback any) bool {
	state.Mu.RLock()
	defer state.Mu.RUnlock()
	return state.watcherExistsLocked(name, callback)
}

func (s *ReactiveState) watcherExistsLocked(name string, callback any) bool {
	for _, watcher := range s.Watchers[name] {
		if watcher.invoke == nil && SameWatcherCallback(watcher.callback, callback) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Generic value helpers
// ---------------------------------------------------------------------------

// reactiveTruthy mirrors Python's bool(value) for the value types reactive
// attributes can hold.
//
//nolint:revive // exported name is part of the public API.
func ReactiveTruthy(value any) bool {
	if value == nil {
		return false
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Bool:
		return reflected.Bool()
	case reflect.String:
		return reflected.Len() > 0
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflected.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return reflected.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return reflected.Float() != 0
	case reflect.Complex64, reflect.Complex128:
		return reflected.Complex() != 0
	case reflect.Slice, reflect.Map, reflect.Array, reflect.Chan:
		return reflected.Len() > 0
	case reflect.Pointer, reflect.Interface, reflect.Func, reflect.UnsafePointer:
		return !reflected.IsNil()
	default:
		// Structs and other objects are truthy unless a type defines its own
		// truthiness (which Go cannot observe here).
		return true
	}
}

// reactiveValuesEqual compares two reactive values, mirroring Python's !=
// comparison. Comparable Go values are compared with == (so pointers compare by
// identity and structs by value); non-comparable values (slices, maps) are
// compared deeply with reflect.DeepEqual.
func reactiveValuesEqual(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	firstType := reflect.TypeOf(first)
	if firstType != reflect.TypeOf(second) {
		return false
	}
	if firstType.Comparable() {
		return reflect.ValueOf(first).Interface() == reflect.ValueOf(second).Interface()
	}
	return reflect.DeepEqual(first, second)
}

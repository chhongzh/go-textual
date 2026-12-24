package reactive

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// signal.go is a faithful Go port of textual/signal.py.
//
// Python's Signal stores a WeakKeyDictionary mapping subscribing DOMNodes to
// lists of callbacks, and its owner through weakref.ref. Go has no weak
// references to interface values, so subscriptions are held strongly and are
// removed by Unsubscribe or pruned when Publish finds the subscriber is no
// longer running/attached (matching Python's pruning). Implementations of
// SignalNode should therefore be pointer types so node identity compares by
// pointer.

import (
	"fmt"
	"reflect"
	"sync"
)

// SignalError is returned for Signal errors (Python: textual.signal.SignalError).
type SignalError struct {
	Message string
}

// NewSignalError creates a SignalError with the given message.
func NewSignalError(message string) *SignalError { return &SignalError{Message: message} }

// Error implements the error interface.
func (e *SignalError) Error() string { return e.Message }

// SignalNode is the part of a DOM node that Signal requires from its owner and
// its subscribers (Python's Signal accesses node.is_running, node.is_attached,
// node._pruning and node.call_next).
type SignalNode interface {
	// SignalIsRunning reports whether the node is running (DOMNode.is_running).
	SignalIsRunning() bool
	// SignalIsAttached reports whether the node is attached (DOMNode.is_attached).
	SignalIsAttached() bool
	// SignalIsPruning reports whether the node is being pruned (DOMNode._pruning).
	SignalIsPruning() bool
	// SignalCallNext schedules a callback to run right after the current
	// message is processed (DOMNode.call_next).
	SignalCallNext(callback func())
}

// SignalNodeBase provides default implementations of the SignalNode status
// methods: running and attached, not pruning, and CallNext invoking the
// callback immediately. Embed it in a node and override what you need.
type SignalNodeBase struct{}

// SignalIsRunning reports whether the node is running.
func (SignalNodeBase) SignalIsRunning() bool { return true }

// SignalIsAttached reports whether the node is attached.
func (SignalNodeBase) SignalIsAttached() bool { return true }

// SignalIsPruning reports whether the node is being pruned.
func (SignalNodeBase) SignalIsPruning() bool { return false }

// SignalCallNext schedules a callback to run after the current message.
func (SignalNodeBase) SignalCallNext(callback func()) {
	if callback != nil {
		callback()
	}
}

// SignalOwner is implemented by objects that can own a Signal.
//
// Python's Signal only needs the owner's is_attached, _pruning and
// ancestors_with_self attributes; the Go port expresses the ancestor walk as a
// method returning the owner and its ancestors, nearest first.
type SignalOwner interface {
	SignalNode
	// SignalAncestorsWithSelf returns the owner and its ancestors, nearest
	// first (Python: DOMNode.ancestors_with_self).
	SignalAncestorsWithSelf() []SignalNode
}

// SignalOption configures a Signal created by NewSignal.
type SignalOption func(*signalConfig)

type signalConfig struct {
	errorHandler func(node SignalNode, err error)
}

// WithSignalErrorHandler sets a handler for panics raised by signal callbacks
// (Python logs the error and continues publishing to other subscribers). If no
// handler is set, callback panics are ignored after being recovered.
func WithSignalErrorHandler(handler func(node SignalNode, err error)) SignalOption {
	return func(config *signalConfig) { config.errorHandler = handler }
}

type signalCallback[T any] struct {
	callback  func(T)
	immediate bool
}

type signalSubscription[T any] struct {
	Node      SignalNode
	callbacks []signalCallback[T]
}

// Signal is a signal that a widget may subscribe to, in order to invoke
// callbacks when an associated event occurs (Python: textual.signal.Signal).
type Signal[T any] struct {
	mu            sync.Mutex
	owner         SignalOwner
	name          string
	Subscriptions []*signalSubscription[T]
	onError       func(node SignalNode, err error)
}

// NewSignal creates a Signal owned by owner, with the given debugging name.
func NewSignal[T any](owner SignalOwner, name string, opts ...SignalOption) *Signal[T] {
	config := signalConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	return &Signal[T]{owner: owner, name: name, onError: config.errorHandler}
}

// Owner returns the owner of this Signal, or nil if there is no owner
// (Python: Signal.owner).
func (s *Signal[T]) Owner() SignalOwner {
	if s == nil {
		return nil
	}
	return s.owner
}

// Name returns the debugging name of the signal (Python: Signal._name).
func (s *Signal[T]) Name() string {
	if s == nil {
		return ""
	}
	return s.name
}

// sameSignalNode reports whether two signal nodes are the same node.
func sameSignalNode(first, second SignalNode) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	firstValue := reflect.ValueOf(first)
	secondValue := reflect.ValueOf(second)
	if firstValue.Type() != secondValue.Type() {
		return false
	}
	if !firstValue.Comparable() {
		return false
	}
	return first == second
}

// Subscribe subscribes a node to this signal.
//
// When the signal is published, callback will be invoked. immediate controls
// whether the callback is invoked directly during Publish (true) or posted to
// the node with SignalCallNext (false, the default).
//
// It returns a *SignalError when node is not running (Python raises
// SignalError).
func (s *Signal[T]) Subscribe(node SignalNode, callback func(T), immediate ...bool) error {
	if s == nil {
		return NewSignalError("cannot subscribe to a nil signal")
	}
	if node == nil {
		return NewSignalError("Node must be running to subscribe to a signal (has <nil> been mounted)?")
	}
	if !node.SignalIsRunning() {
		return NewSignalError(fmt.Sprintf(
			"Node must be running to subscribe to a signal (has %v been mounted)?",
			node,
		))
	}
	isImmediate := false
	if len(immediate) > 0 {
		isImmediate = immediate[0]
	}
	entry := signalCallback[T]{callback: callback, immediate: isImmediate}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, subscription := range s.Subscriptions {
		if sameSignalNode(subscription.Node, node) {
			subscription.callbacks = append(subscription.callbacks, entry)
			return nil
		}
	}
	s.Subscriptions = append(s.Subscriptions, &signalSubscription[T]{
		Node:      node,
		callbacks: []signalCallback[T]{entry},
	})
	return nil
}

// Unsubscribe unsubscribes a node from this signal, removing all of its
// callbacks (Python: Signal.unsubscribe).
func (s *Signal[T]) Unsubscribe(node SignalNode) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.Subscriptions[:0]
	for _, subscription := range s.Subscriptions {
		if !sameSignalNode(subscription.Node, node) {
			kept = append(kept, subscription)
		}
	}
	s.Subscriptions = kept
}

// publishCallback invokes a single callback, recovering panics and routing
// them to the error handler (Python logs exceptions from callbacks and
// continues).
func (s *Signal[T]) publishCallback(node SignalNode, callback func(T), data T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if s.onError == nil {
				return
			}
			s.onError(node, txtexterrors.TextualPanicError(recovered))
		}
	}()
	callback(data)
}

// Publish invokes the subscribed callbacks with data (Python: Signal.publish).
//
// As in Python, publishing is skipped when there are no subscriptions, when
// the owner is missing, not attached or pruning, or when any ancestor of the
// owner is not running. Subscribers that are no longer running/attached (or
// that are pruning) are removed as they are encountered.
func (s *Signal[T]) Publish(data T) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if len(s.Subscriptions) == 0 {
		s.mu.Unlock()
		return
	}
	owner := s.owner
	if owner == nil {
		s.mu.Unlock()
		return
	}
	if !owner.SignalIsAttached() || owner.SignalIsPruning() {
		s.mu.Unlock()
		return
	}
	for _, ancestor := range owner.SignalAncestorsWithSelf() {
		if ancestor == nil || !ancestor.SignalIsRunning() {
			s.mu.Unlock()
			return
		}
	}
	// Snapshot subscriptions and their callbacks.
	entries := make([]signalSubscription[T], 0, len(s.Subscriptions))
	for _, subscription := range s.Subscriptions {
		entries = append(entries, signalSubscription[T]{
			Node:      subscription.Node,
			callbacks: append([]signalCallback[T](nil), subscription.callbacks...),
		})
	}
	s.mu.Unlock()

	for _, entry := range entries {
		node := entry.Node
		if node == nil || !node.SignalIsRunning() || !node.SignalIsAttached() || node.SignalIsPruning() {
			s.Unsubscribe(node)
			continue
		}
		for _, callback := range entry.callbacks {
			fn := callback.callback
			if fn == nil {
				continue
			}
			if callback.immediate {
				s.publishCallback(node, fn, data)
			} else {
				node.SignalCallNext(func() {
					s.publishCallback(node, fn, data)
				})
			}
		}
	}
}

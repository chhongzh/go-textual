package binding

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// dispatch_key.go is a faithful Go port of textual/_dispatch_key.py.
//
// Python's dispatch_key looks up handler methods named key_<name> (or
// _key_<name>) on a DOMNode by attribute access, invoking each candidate for
// every alias of the pressed key until one returns a value other than False.
// Go has no dynamic attribute lookup, so the node exposes the lookup through
// the KeyDispatchNode interface. The event is represented by KeyDispatchEvent;
// *events.Key implements it directly (its Name and NameAliases methods match
// Python's events.Key.name and events.Key.name_aliases).

// KeyDispatchEvent is the minimal view of a key event required for key
// dispatch (Python: events.Key.name and events.Key.name_aliases).
type KeyDispatchEvent interface {
	// Name returns the key name suitable as a Python identifier (e.g. "enter",
	// "ctrl_c"). This is events.Key.Name.
	Name() string
	// NameAliases returns the names for every alias of the key, including the
	// name itself first. This is events.Key.NameAliases.
	NameAliases() []string
}

// KeyEventInfo is a simple KeyDispatchEvent implementation for tests and
// adapters.
type KeyEventInfo struct {
	// KeyName is the event's key name (the value returned by Name).
	KeyName string
	// Aliases are the key's name aliases. When empty, NameAliases returns a
	// slice containing KeyName.
	Aliases []string
}

// Name implements KeyDispatchEvent.
func (e KeyEventInfo) Name() string { return e.KeyName }

// NameAliases implements KeyDispatchEvent.
func (e KeyEventInfo) NameAliases() []string {
	if len(e.Aliases) > 0 {
		return e.Aliases
	}
	if e.KeyName == "" {
		return nil
	}
	return []string{e.KeyName}
}

// KeyHandlerFunc invokes a key handler method.
//
// The returned value follows Python's rule: the boolean value false means the
// key was not handled; nil, true or any other value means it was handled, and
// a non-nil error aborts dispatch.
type KeyHandlerFunc func(event KeyDispatchEvent) any

// KeyHandler describes a key handler method found on a node.
type KeyHandler struct {
	// Name is the handler method name, such as "key_enter" or "_key_enter".
	// It is used in duplicate-handler error messages.
	Name string
	// Func invokes the handler.
	Func KeyHandlerFunc
}

// KeyDispatchNode is implemented by nodes that can dispatch key events to key
// handler methods.
//
// KeyHandler mirrors
//
//	getattr(pump, f"key_{key}", None) or getattr(pump, f"_key_{key}", None)
//
// with the public key_<key> handler taking precedence over the private
// _key_<key> handler.
type KeyDispatchNode interface {
	// KeyHandler returns the handler registered for keyName, if any.
	KeyHandler(keyName string) (KeyHandler, bool)
}

// KeyHandlerMap is a map-backed KeyDispatchNode, useful for tests and as an
// adapter.
type KeyHandlerMap map[string]KeyHandler

// KeyHandler implements KeyDispatchNode.
func (m KeyHandlerMap) KeyHandler(keyName string) (KeyHandler, bool) {
	handler, ok := m[keyName]
	return handler, ok
}

// KeyScreenActiveChecker is optionally implemented by a KeyDispatchNode to
// report whether the node's screen is active (Python: node.screen.is_active).
//
// If the node does not implement it, dispatch proceeds as though the node has
// no screen (Python's `screen is None` case).
type KeyScreenActiveChecker interface {
	IsScreenActive() bool
}

// NewKeyHandler builds a KeyHandler from a typed handler function.
//
// The handler's return value follows DispatchKey's rules: boolean false means
// the key was not handled, any other value (including nil) means it was
// handled, and a returned error aborts dispatch. A nil function returns a
// *KeyHandlerError.
func NewKeyHandler(name string, fn KeyHandlerFunc) (KeyHandler, error) {
	if fn == nil {
		return KeyHandler{}, NewKeyHandlerError("key handler function is nil")
	}
	return KeyHandler{Name: name, Func: fn}, nil
}

// KeyHandlerError represents an invalid key handler.
type KeyHandlerError struct {
	Message string
}

// NewKeyHandlerError creates a KeyHandlerError.
func NewKeyHandlerError(message string) *KeyHandlerError { return &KeyHandlerError{Message: message} }

// Error implements the error interface.
func (e *KeyHandlerError) Error() string { return e.Message }

// duplicateKeyHandlersMessage builds the Python DuplicateKeyHandlers message.
func duplicateKeyHandlersMessage(keyName, firstHandler, secondHandler string) string {
	return "Multiple handlers for key press " + txpycompat.StrRepr(keyName) + ".\n" +
		"We found both " + txpycompat.StrRepr(firstHandler) + " and " + txpycompat.StrRepr(secondHandler) + ", " +
		"and didn't know which to call.\n" +
		"Consider combining them into a single handler."
}

// callKeyHandler invokes a handler, converting panics into errors.
func callKeyHandler(handler KeyHandler, event KeyDispatchEvent) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
			result = nil
		}
	}()
	return handler.Func(event), nil
}

// DispatchKey dispatches a key event to a handler method (Python:
// textual._dispatch_key.dispatch_key).
//
// It calls the handler for the first alias of event.Name() that exists on
// node. If multiple aliases have handlers, it returns a *DuplicateKeyHandlers
// error. A handler returning boolean false does not count as handled; any
// other return value (including nil) counts as handled.
func DispatchKey(node KeyDispatchNode, event KeyDispatchEvent) (bool, error) {
	if node == nil || event == nil {
		return false, nil
	}
	keyName := event.Name()
	if keyName == "" {
		return false, nil
	}

	handled := false
	invokedName := ""
	for _, alias := range event.NameAliases() {
		handler, ok := node.KeyHandler(alias)
		if !ok || handler.Func == nil {
			continue
		}
		handlerName := handler.Name
		if handlerName == "" {
			handlerName = "key_" + alias
		}
		if invokedName != "" {
			return false, txtexterrors.NewDuplicateKeyHandlers(
				duplicateKeyHandlersMessage(keyName, invokedName, handlerName),
			)
		}
		if checker, ok := node.(KeyScreenActiveChecker); ok && !checker.IsScreenActive() {
			break
		}
		result, err := callKeyHandler(handler, event)
		if err != nil {
			return false, err
		}
		if resultErr, isErr := result.(error); isErr && resultErr != nil {
			return false, resultErr
		}
		// Python: handled = (await invoke(key_method, event)) is not False
		handled = true
		if handledBool, isBool := result.(bool); isBool {
			handled = handledBool
		}
		invokedName = handlerName
	}
	return handled, nil
}

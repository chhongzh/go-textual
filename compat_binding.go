package textual

// Compatibility facade for package binding.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

// ActionDict is a Python dict appearing in action arguments. Insertion order
// is preserved.
type ActionDict = txbinding.ActionDict

// ActionDictEntry is one key/value pair of a Python dict action argument.
type ActionDictEntry = txbinding.ActionDictEntry

// ActionEllipsis is the value of a Python Ellipsis literal in action arguments.
var ActionEllipsis = txbinding.ActionEllipsis

// ActionEllipsisType is the type of Python's Ellipsis literal (...).
type ActionEllipsisType = txbinding.ActionEllipsisType

// ActionError is returned when an action string has invalid syntax
// (Python: textual.actions.ActionError).
type ActionError = txbinding.ActionError

// ActionParseResult is the parsed form of an action string: its namespace,
// action name and the tuple of arguments.
//
// In Python this is the tuple[str, str, tuple[object, ...]] alias
// ActionParseResult.
type ActionParseResult = txbinding.ActionParseResult

// ActionSet is a Python set appearing in action arguments.
type ActionSet = txbinding.ActionSet

// ActionTuple is a Python tuple appearing in action arguments.
type ActionTuple = txbinding.ActionTuple

// ActiveBinding is information about an active binding (returned from
// Screen.active_bindings / App.active_bindings).
type ActiveBinding = txbinding.ActiveBinding

// Binding is the configuration of a key binding (Python: textual.binding.Binding).
//
// Python's Binding is an immutable frozen dataclass whose Show field defaults
// to true. Go struct fields cannot have defaults, so a Binding created as a
// struct literal has Show == false; prefer NewBinding (which sets Show to
// true) or set Show explicitly when constructing a Binding by literal.
type Binding = txbinding.Binding

// BindingError is a binding related error.
type BindingError = txbinding.BindingError

// BindingGroup causes the keys to be grouped under a single description
// (Python: Binding.Group).
type BindingGroup = txbinding.BindingGroup

// BindingIDString is the ID of a Binding defined somewhere in the application.
//
// It corresponds to the id parameter of the Binding type.
type BindingIDString = txbinding.BindingIDString

// BindingKeyEntry is one key and its bindings, used to construct a
// BindingsMap while preserving key order.
type BindingKeyEntry = txbinding.BindingKeyEntry

// BindingOption configures a Binding created by NewBinding or Bind
// (the Go equivalent of the keyword arguments of Python's Binding dataclass).
type BindingOption = txbinding.BindingOption

// BindingTuple2 is a BINDINGS entry of the form (key, action).
type BindingTuple2 = txbinding.BindingTuple2

// BindingTuple3 is a BINDINGS entry of the form (key, action, description).
type BindingTuple3 = txbinding.BindingTuple3

// BindingType is the possible type of a binding found in a BINDINGS list.
//
// In Python this is the union Binding | tuple[str, str] | tuple[str, str, str].
// Go has no union types: MakeBindings accepts Binding, *Binding, BindingTuple2,
// BindingTuple3, [2]string, [3]string and []string (whose length must be 2 or 3).
type BindingType = txbinding.BindingType

// BindingsMap manages a set of bindings.
//
// KeyToBindings maps a key (e.g. "ctrl+a") to the list of bindings for that
// key (Python: BindingsMap.key_to_bindings). Go map iteration is unordered;
// use Keys or Iter to iterate in Python's dict insertion order.
type BindingsMap = txbinding.BindingsMap

// BindingsMapFromKeys constructs a BindingsMap from a map of keys to bindings
// (Python: BindingsMap.from_keys).
//
// A Go map has no insertion order; the key order of the result is sorted for
// determinism. Use BindingsMapFromKeysOrdered to preserve a specific order.
var BindingsMapFromKeys = txbinding.BindingsMapFromKeys

// BindingsMapFromKeysOrdered constructs a BindingsMap from ordered key/binding
// entries, preserving the given key order.
var BindingsMapFromKeysOrdered = txbinding.BindingsMapFromKeysOrdered

// BindingsMapMerge merges a number of BindingsMap instances into a new one
// (Python: BindingsMap.merge).
//
// Existing bindings for the same key are concatenated in the order the maps
// are supplied; the key order keeps the first occurrence's position.
var BindingsMapMerge = txbinding.BindingsMapMerge

// DispatchKey dispatches a key event to a handler method (Python:
// textual._dispatch_key.dispatch_key).
//
// It calls the handler for the first alias of event.Name() that exists on
// node. If multiple aliases have handlers, it returns a *DuplicateKeyHandlers
// error. A handler returning boolean false does not count as handled; any
// other return value (including nil) counts as handled.
var DispatchKey = txbinding.DispatchKey

// ExtractHandlerActions extracts an action from a meta mapping
// (Python: extract_handler_actions).
//
// Keys starting with "@" are handler names; the dot-separated remainder after
// the event name (e.g. "left" in "@click.left" for event "click") becomes the
// set of modifiers. The first matching entry wins. It returns a *NoHandler
// error when no entry matches.
var ExtractHandlerActions = txbinding.ExtractHandlerActions

// ExtractHandlerActionsFromMap is ExtractHandlerActions for a plain map such
// as rich.Style.Meta.
//
// Python iterates the meta dict in insertion order; Go map iteration order is
// unspecified, so the keys are processed in sorted order for deterministic
// results.
var ExtractHandlerActionsFromMap = txbinding.ExtractHandlerActionsFromMap

// HandlerArguments is information for an event handler
// (Python: textual._event_broker.HandlerArguments).
type HandlerArguments = txbinding.HandlerArguments

// HandlerMeta is an ordered collection of event handler metadata entries,
// mirroring Python's insertion-ordered dict.
type HandlerMeta = txbinding.HandlerMeta

// HandlerMetaEntry is one key/value pair of event handler metadata.
type HandlerMetaEntry = txbinding.HandlerMetaEntry

// InvalidBinding is returned when a binding key is in an invalid format.
type InvalidBinding = txbinding.InvalidBinding

// KeyBindingPair is a (key, binding) pair yielded by iterating a BindingsMap
// (Python: BindingsMap.__iter__).
type KeyBindingPair = txbinding.KeyBindingPair

// KeyDispatchEvent is the minimal view of a key event required for key
// dispatch (Python: events.Key.name and events.Key.name_aliases).
type KeyDispatchEvent = txbinding.KeyDispatchEvent

// KeyDispatchNode is implemented by nodes that can dispatch key events to key
// handler methods.
//
// KeyHandler mirrors
//
//	getattr(pump, f"key_{key}", None) or getattr(pump, f"_key_{key}", None)
//
// with the public key_<key> handler taking precedence over the private
// _key_<key> handler.
type KeyDispatchNode = txbinding.KeyDispatchNode

// KeyEventInfo is a simple KeyDispatchEvent implementation for tests and
// adapters.
type KeyEventInfo = txbinding.KeyEventInfo

// KeyHandler describes a key handler method found on a node.
type KeyHandler = txbinding.KeyHandler

// KeyHandlerError represents an invalid key handler.
type KeyHandlerError = txbinding.KeyHandlerError

// KeyHandlerFunc invokes a key handler method.
//
// The returned value follows Python's rule: the boolean value false means the
// key was not handled; nil, true or any other value means it was handled, and
// a non-nil error aborts dispatch.
type KeyHandlerFunc = txbinding.KeyHandlerFunc

// KeyHandlerMap is a map-backed KeyDispatchNode, useful for tests and as an
// adapter.
type KeyHandlerMap = txbinding.KeyHandlerMap

// KeyScreenActiveChecker is optionally implemented by a KeyDispatchNode to
// report whether the node's screen is active (Python: node.screen.is_active).
//
// If the node does not implement it, dispatch proceeds as though the node has
// no screen (Python's `screen is None` case).
type KeyScreenActiveChecker = txbinding.KeyScreenActiveChecker

// KeyString is a string that represents a key binding.
//
// For example, "x", "ctrl+i", "ctrl+shift+a", "ctrl+j,space,x", etc.
type KeyString = txbinding.KeyString

// Keymap is a mapping of binding IDs to key strings, used for overriding
// default key bindings.
type Keymap = txbinding.Keymap

// KeymapApplyResult is the result of applying a keymap
// (Python: textual.binding.KeymapApplyResult).
type KeymapApplyResult = txbinding.KeymapApplyResult

// MakeBindings converts a list of BindingType (the types that can be specified
// in BINDINGS) into a slice of Binding values (Python:
// Binding.make_bindings).
//
// Compound bindings like "j,down" are expanded into two Binding instances.
// Single character keys are normalized with CharacterToKey, and Show becomes
// false when the description is empty.
var MakeBindings = txbinding.MakeBindings

// MergeBindings is an alias for BindingsMapMerge.
var MergeBindings = txbinding.MergeBindings

// NewActionError creates an ActionError with the given message.
var NewActionError = txbinding.NewActionError

// NewBinding creates a Binding with Python's defaults (Show is true).
var NewBinding = txbinding.NewBinding

// NewBindingError creates a BindingError with the given message.
var NewBindingError = txbinding.NewBindingError

// NewBindingGroup creates a BindingGroup. As in Python, compact defaults to
// false when omitted.
var NewBindingGroup = txbinding.NewBindingGroup

// NewBindingsMap creates a BindingsMap from optional initial bindings
// (Python: BindingsMap(bindings=None)).
var NewBindingsMap = txbinding.NewBindingsMap

// NewBindingsMapFromBindings creates a BindingsMap from already-expanded
// Binding values.
var NewBindingsMapFromBindings = txbinding.NewBindingsMapFromBindings

// NewInvalidBinding creates an InvalidBinding error with the given message.
var NewInvalidBinding = txbinding.NewInvalidBinding

// NewKeyHandler builds a KeyHandler from a typed handler function.
//
// The handler's return value follows DispatchKey's rules: boolean false means
// the key was not handled, any other value (including nil) means it was
// handled, and a returned error aborts dispatch. A nil function returns a
// *KeyHandlerError.
var NewKeyHandler = txbinding.NewKeyHandler

// NewKeyHandlerError creates a KeyHandlerError.
var NewKeyHandlerError = txbinding.NewKeyHandlerError

// NewNoBinding creates a NoBinding error for key, with the same message as
// Python: "No binding for <key>".
var NewNoBinding = txbinding.NewNoBinding

// NewNoHandler creates a NoHandler error for eventName, using Python's message
// "No handler for <eventName>".
var NewNoHandler = txbinding.NewNoHandler

// NewSkipAction creates a SkipAction with an optional message.
var NewSkipAction = txbinding.NewSkipAction

// NoBinding is returned when a binding was not found
// (Python: textual.binding.NoBinding).
//
// When created with NewNoBinding, Error reports "No binding for <key>". A
// custom Message may be supplied instead.
type NoBinding = txbinding.NoBinding

// NoHandler is returned when a handler isn't found in the meta
// (Python: textual._event_broker.NoHandler).
type NoHandler = txbinding.NoHandler

// ParseAction parses an action string into its namespace, name and arguments
// (Python: textual.actions.parse).
//
// It returns an *ActionError if the action arguments cannot be parsed as a
// Python literal.
var ParseAction = txbinding.ParseAction

// SkipAction is returned/raised by an action to skip the action and allow any
// parent bindings to run (Python: textual.actions.SkipAction).
type SkipAction = txbinding.SkipAction

// WithBindingDescription sets the binding description.
var WithBindingDescription = txbinding.WithBindingDescription

// WithBindingGroup sets the binding group.
var WithBindingGroup = txbinding.WithBindingGroup

// WithBindingID sets the binding ID.
var WithBindingID = txbinding.WithBindingID

// WithBindingKeyDisplay sets how the key is displayed in the footer.
var WithBindingKeyDisplay = txbinding.WithBindingKeyDisplay

// WithBindingPriority sets whether the binding is a priority binding.
var WithBindingPriority = txbinding.WithBindingPriority

// WithBindingShow sets whether the binding is shown in the footer.
var WithBindingShow = txbinding.WithBindingShow

// WithBindingSystem sets whether this is a system binding.
var WithBindingSystem = txbinding.WithBindingSystem

// WithBindingTooltip sets the footer tooltip.
var WithBindingTooltip = txbinding.WithBindingTooltip

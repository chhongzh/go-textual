package textual

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// event_broker.go is a faithful Go port of textual/_event_broker.py.
//
// Python extracts event handler actions from the (insertion-ordered) meta
// dict of a Rich Style. Go maps are unordered, so HandlerMeta (an ordered
// slice of entries) is used for the faithful API; the helper
// ExtractHandlerActionsFromMap accepts a plain map (such as rich.Style.Meta)
// and processes its keys in sorted order for determinism.

import (
	"sort"
	"strings"
)

// NoHandler is returned when a handler isn't found in the meta
// (Python: textual._event_broker.NoHandler).
type NoHandler struct {
	EventName string
	Message   string
}

// NewNoHandler creates a NoHandler error for eventName, using Python's message
// "No handler for <eventName>".
func NewNoHandler(eventName string) *NoHandler { return &NoHandler{EventName: eventName} }

// Error implements the error interface.
func (e *NoHandler) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "No handler for " + txpycompat.StrRepr(e.EventName)
}

// HandlerArguments is information for an event handler
// (Python: textual._event_broker.HandlerArguments).
type HandlerArguments struct {
	// Modifiers is the set of remaining dot-separated name components after
	// the event path (Python: set[str]).
	Modifiers map[string]struct{}
	// Action is the handler value stored in the meta data.
	Action any
}

// HasModifier reports whether the modifier name was present.
func (h HandlerArguments) HasModifier(modifier string) bool {
	_, ok := h.Modifiers[modifier]
	return ok
}

// HandlerMetaEntry is one key/value pair of event handler metadata.
type HandlerMetaEntry struct {
	Key   string
	Value any
}

// HandlerMeta is an ordered collection of event handler metadata entries,
// mirroring Python's insertion-ordered dict.
type HandlerMeta []HandlerMetaEntry

// ExtractHandlerActions extracts an action from a meta mapping
// (Python: extract_handler_actions).
//
// Keys starting with "@" are handler names; the dot-separated remainder after
// the event name (e.g. "left" in "@click.left" for event "click") becomes the
// set of modifiers. The first matching entry wins. It returns a *NoHandler
// error when no entry matches.
func ExtractHandlerActions(eventName string, meta HandlerMeta) (HandlerArguments, error) {
	eventPath := strings.Split(eventName, ".")
	for _, entry := range meta {
		if !strings.HasPrefix(entry.Key, "@") {
			continue
		}
		nameArgs := strings.Split(entry.Key[1:], ".")
		if len(nameArgs) < len(eventPath) {
			continue
		}
		matches := true
		for index, part := range eventPath {
			if nameArgs[index] != part {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		modifiers := make(map[string]struct{}, len(nameArgs)-len(eventPath))
		for _, modifier := range nameArgs[len(eventPath):] {
			modifiers[modifier] = struct{}{}
		}
		return HandlerArguments{Modifiers: modifiers, Action: entry.Value}, nil
	}
	return HandlerArguments{}, NewNoHandler(eventName)
}

// ExtractHandlerActionsFromMap is ExtractHandlerActions for a plain map such
// as rich.Style.Meta.
//
// Python iterates the meta dict in insertion order; Go map iteration order is
// unspecified, so the keys are processed in sorted order for deterministic
// results.
func ExtractHandlerActionsFromMap(eventName string, meta map[string]any) (HandlerArguments, error) {
	keys := make([]string, 0, len(meta))
	for key := range meta {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	ordered := make(HandlerMeta, 0, len(keys))
	for _, key := range keys {
		ordered = append(ordered, HandlerMetaEntry{Key: key, Value: meta[key]})
	}
	return ExtractHandlerActions(eventName, ordered)
}

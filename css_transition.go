package textual

// This file is a faithful Go port of textual/css/transition.py.

import (
	"fmt"
	"math"
	"sort"
)

// Transition is a CSS transition (Python's Transition NamedTuple).
//
// Python's NamedTuple has default values duration=1.0, easing="linear" and
// delay=0.0. Go structs cannot express field defaults, so use
// DefaultTransition (or NewTransition) to obtain a transition with Python's
// defaults.
type Transition struct {
	// Duration is the transition duration in seconds.
	Duration float64
	// Easing is the name of the easing function (e.g. "linear").
	Easing string
	// Delay is the delay before the transition starts, in seconds.
	Delay float64
}

// NewTransition creates a Transition (Python's Transition(duration, easing,
// delay)).
func NewTransition(duration float64, easing string, delay float64) Transition {
	return Transition{Duration: duration, Easing: easing, Delay: delay}
}

// DefaultTransition returns a Transition with Python's default values:
// duration 1.0, easing "linear" and delay 0.0.
func DefaultTransition() Transition {
	return Transition{Duration: 1.0, Easing: "linear", Delay: 0.0}
}

// styleFormatOneDecimal formats a float with Python's `f"{value:.1f}"`
// semantics, including Python's spelling of non-finite values.
func styleFormatOneDecimal(value float64) string {
	switch {
	case math.IsNaN(value):
		return "nan"
	case math.IsInf(value, 1):
		return "inf"
	case math.IsInf(value, -1):
		return "-inf"
	default:
		return fmt.Sprintf("%.1f", value)
	}
}

// String returns the CSS representation of the transition (Python's
// Transition.__str__).
func (t Transition) String() string {
	if t.Delay != 0 {
		return styleFormatOneDecimal(t.Duration) + "s " + t.Easing + " " + styleFormatOneDecimal(t.Delay)
	}
	if t.Easing != "linear" {
		return styleFormatOneDecimal(t.Duration) + "s " + t.Easing
	}
	return styleFormatOneDecimal(t.Duration) + "s"
}

// Equal reports whether two transitions are equal, mirroring Python NamedTuple
// equality.
func (t Transition) Equal(other Transition) bool {
	return t == other
}

// TransitionItem is a property name and the transition applied to it.
type TransitionItem struct {
	Name       string
	Transition Transition
}

// Transitions maps CSS property names to transitions while preserving
// insertion order, matching Python's dict iteration order (Go maps are
// unordered).
//
// The zero value is a valid empty mapping. Copying a Transitions value shares
// the underlying mapping, like copying a Python dict reference; use Copy for
// an independent copy.
type Transitions struct {
	state *transitionsState
}

type transitionsState struct {
	order  []string
	values map[string]Transition
}

// NewTransitions creates an empty Transitions mapping.
func NewTransitions() Transitions {
	return Transitions{state: &transitionsState{values: map[string]Transition{}}}
}

// Len returns the number of transitions.
func (t Transitions) Len() int {
	if t.state == nil {
		return 0
	}
	return len(t.state.order)
}

// IsEmpty reports whether there are no transitions.
func (t Transitions) IsEmpty() bool {
	return t.Len() == 0
}

// Has reports whether a transition is defined for name.
func (t Transitions) Has(name string) bool {
	if t.state == nil {
		return false
	}
	_, ok := t.state.values[name]
	return ok
}

// Get returns the transition for name, and whether it was found (Python
// dict.get).
func (t Transitions) Get(name string) (Transition, bool) {
	if t.state == nil {
		return Transition{}, false
	}
	value, ok := t.state.values[name]
	return value, ok
}

// Set adds or updates the transition for name. New keys are appended in
// insertion order.
func (t *Transitions) Set(name string, transition Transition) {
	if t.state == nil {
		t.state = &transitionsState{values: make(map[string]Transition)}
	}
	if _, exists := t.state.values[name]; !exists {
		t.state.order = append(t.state.order, name)
	}
	t.state.values[name] = transition
}

// Delete removes the transition for name, if present.
func (t *Transitions) Delete(name string) {
	if t.state == nil {
		return
	}
	if _, exists := t.state.values[name]; !exists {
		return
	}
	delete(t.state.values, name)
	for index, key := range t.state.order {
		if key == name {
			t.state.order = append(t.state.order[:index], t.state.order[index+1:]...)
			break
		}
	}
}

// Keys returns the transition property names in insertion order.
func (t Transitions) Keys() []string {
	if t.state == nil {
		return []string{}
	}
	return append([]string{}, t.state.order...)
}

// Items returns the transitions in insertion order.
func (t Transitions) Items() []TransitionItem {
	if t.state == nil {
		return []TransitionItem{}
	}
	items := make([]TransitionItem, 0, len(t.state.order))
	for _, name := range t.state.order {
		if transition, ok := t.state.values[name]; ok {
			items = append(items, TransitionItem{Name: name, Transition: transition})
		}
	}
	return items
}

// Copy returns an independent copy of the mapping, preserving order.
func (t Transitions) Copy() Transitions {
	clone := NewTransitions()
	if t.state == nil {
		return clone
	}
	clone.state.order = append(clone.state.order[:0], t.state.order...)
	for name, transition := range t.state.values {
		clone.state.values[name] = transition
	}
	return clone
}

// Map returns a regular Go map of the transitions.
func (t Transitions) Map() map[string]Transition {
	result := make(map[string]Transition)
	if t.state == nil {
		return result
	}
	for name, transition := range t.state.values {
		result[name] = transition
	}
	return result
}

// Equal reports whether two transition mappings contain the same entries
// (order-insensitive, like Python dict equality).
func (t Transitions) Equal(other Transitions) bool {
	if t.Len() != other.Len() {
		return false
	}
	if t.state == nil || other.state == nil {
		return true
	}
	for name, transition := range t.state.values {
		otherTransition, ok := other.state.values[name]
		if !ok || !transition.Equal(otherTransition) {
			return false
		}
	}
	return true
}

// TransitionsFromMap creates a Transitions mapping from a plain Go map. Since
// Go map iteration order is undefined, keys are sorted alphabetically to give
// deterministic order.
func TransitionsFromMap(values map[string]Transition) Transitions {
	transitions := NewTransitions()
	keys := make([]string, 0, len(values))
	for name := range values {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		transitions.Set(name, values[name])
	}
	return transitions
}

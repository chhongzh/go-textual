package binding

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// binding.go is a faithful Go port of textual/binding.py.
//
// Python's Binding is a frozen dataclass and BindingsMap stores bindings in an
// insertion-ordered dict (key_to_bindings). Go maps do not preserve insertion
// order, so BindingsMap keeps the insertion order of keys alongside
// KeyToBindings; ordered iteration matches Python's dict order (including in
// ApplyKeymap, where the order affects the resulting map).
//
// Python can express a BINDINGS entry as a Binding or as a tuple of two or
// three strings. Go has no tuple type; BindingTuple2, BindingTuple3, [2]string,
// [3]string and string slices are all accepted by MakeBindings and
// NewBindingsMap.

// BindingIDString is the ID of a Binding defined somewhere in the application.
//
// It corresponds to the id parameter of the Binding type.
//
//nolint:revive // exported name is part of the public API.
type BindingIDString = string

// KeyString is a string that represents a key binding.
//
// For example, "x", "ctrl+i", "ctrl+shift+a", "ctrl+j,space,x", etc.
type KeyString = string

// Keymap is a mapping of binding IDs to key strings, used for overriding
// default key bindings.
type Keymap = map[string]string

// BindingType is the possible type of a binding found in a BINDINGS list.
//
// In Python this is the union Binding | tuple[str, str] | tuple[str, str, str].
// Go has no union types: MakeBindings accepts Binding, *Binding, BindingTuple2,
// BindingTuple3, [2]string, [3]string and []string (whose length must be 2 or 3).
//
//nolint:revive // exported name is part of the public API.
type BindingType = any

// BindingTuple2 is a BINDINGS entry of the form (key, action).
//
//nolint:revive // exported name is part of the public API.
type BindingTuple2 [2]string

// BindingTuple3 is a BINDINGS entry of the form (key, action, description).
//
//nolint:revive // exported name is part of the public API.
type BindingTuple3 [3]string

// BindingError is a binding related error.
//
//nolint:revive // exported name is part of the public API.
type BindingError struct {
	Message string
}

// NewBindingError creates a BindingError with the given message.
func NewBindingError(message string) *BindingError { return &BindingError{Message: message} }

// Error implements the error interface.
func (e *BindingError) Error() string { return e.Message }

// NoBinding is returned when a binding was not found
// (Python: textual.binding.NoBinding).
//
// When created with NewNoBinding, Error reports "No binding for <key>". A
// custom Message may be supplied instead.
type NoBinding struct {
	Key     string
	Message string
}

// NewNoBinding creates a NoBinding error for key, with the same message as
// Python: "No binding for <key>".
func NewNoBinding(key string) *NoBinding { return &NoBinding{Key: key} }

// Error implements the error interface.
func (e *NoBinding) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "No binding for " + e.Key
}

// InvalidBinding is returned when a binding key is in an invalid format.
type InvalidBinding struct {
	Message string
}

// NewInvalidBinding creates an InvalidBinding error with the given message.
func NewInvalidBinding(message string) *InvalidBinding { return &InvalidBinding{Message: message} }

// Error implements the error interface.
func (e *InvalidBinding) Error() string { return e.Message }

// BindingGroup causes the keys to be grouped under a single description
// (Python: Binding.Group).
//
//nolint:revive // exported name is part of the public API.
type BindingGroup struct {
	// Description is the description of the group.
	Description string
	// Compact asks for keys to be shown in compact form (no spaces).
	Compact bool
}

// NewBindingGroup creates a BindingGroup. As in Python, compact defaults to
// false when omitted.
func NewBindingGroup(description string, compact ...bool) BindingGroup {
	group := BindingGroup{Description: description}
	if len(compact) > 0 {
		group.Compact = compact[0]
	}
	return group
}

// Binding is the configuration of a key binding (Python: textual.binding.Binding).
//
// Python's Binding is an immutable frozen dataclass whose Show field defaults
// to true. Go struct fields cannot have defaults, so a Binding created as a
// struct literal has Show == false; prefer NewBinding (which sets Show to
// true) or set Show explicitly when constructing a Binding by literal.
type Binding struct {
	// Key is the key to bind. This can also be a comma-separated list of keys
	// to map multiple keys to a single action.
	Key string
	// Action is the action to bind to.
	Action string
	// Description is the description of the action.
	Description string
	// Show shows the action in the Footer, or false to hide it.
	Show bool
	// KeyDisplay is how the key should be shown in the footer, or nil when
	// the display of the key will use App.get_key_display.
	KeyDisplay *string
	// Priority enables priority binding for this key.
	Priority bool
	// Tooltip is an optional tooltip to show in the footer.
	Tooltip string
	// ID is the ID of the binding, or nil when it has none. Intended to be
	// globally unique, but uniqueness is not enforced.
	ID *string
	// System makes this binding a system binding, removing it from the key
	// panel.
	System bool
	// Group is an optional binding group (used to group related bindings in
	// the footer).
	Group *BindingGroup
}

// BindingOption configures a Binding created by NewBinding or Bind
// (the Go equivalent of the keyword arguments of Python's Binding dataclass).
//
//nolint:revive // exported name is part of the public API.
type BindingOption func(*Binding)

// WithBindingDescription sets the binding description.
func WithBindingDescription(description string) BindingOption {
	return func(b *Binding) { b.Description = description }
}

// WithBindingShow sets whether the binding is shown in the footer.
func WithBindingShow(show bool) BindingOption {
	return func(b *Binding) { b.Show = show }
}

// WithBindingKeyDisplay sets how the key is displayed in the footer.
func WithBindingKeyDisplay(keyDisplay string) BindingOption {
	return func(b *Binding) {
		value := keyDisplay
		b.KeyDisplay = &value
	}
}

// WithBindingPriority sets whether the binding is a priority binding.
func WithBindingPriority(priority bool) BindingOption {
	return func(b *Binding) { b.Priority = priority }
}

// WithBindingTooltip sets the footer tooltip.
func WithBindingTooltip(tooltip string) BindingOption {
	return func(b *Binding) { b.Tooltip = tooltip }
}

// WithBindingID sets the binding ID.
func WithBindingID(id string) BindingOption {
	return func(b *Binding) {
		value := id
		b.ID = &value
	}
}

// WithBindingSystem sets whether this is a system binding.
func WithBindingSystem(system bool) BindingOption {
	return func(b *Binding) { b.System = system }
}

// WithBindingGroup sets the binding group.
func WithBindingGroup(group BindingGroup) BindingOption {
	return func(b *Binding) {
		copied := group
		b.Group = &copied
	}
}

// NewBinding creates a Binding with Python's defaults (Show is true).
func NewBinding(key, action string, opts ...BindingOption) Binding {
	binding := Binding{Key: key, Action: action, Show: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&binding)
		}
	}
	return binding
}

// ParseKey parses the key into a list of modifiers and the actual key.
//
// It returns a tuple of (modifier list, key).
func (b Binding) ParseKey() (modifiers []string, key string) {
	parts := strings.Split(b.Key, "+")
	if len(parts) == 0 {
		return nil, ""
	}
	return parts[:len(parts)-1], parts[len(parts)-1]
}

// WithKey returns a new binding with the key and key_display set to the
// specified values (Python: Binding.with_key).
//
// As in Python, keyDisplay defaults to nil (None), so passing nil clears any
// previous key display.
func (b Binding) WithKey(key string, keyDisplay *string) Binding {
	b.Key = key
	if keyDisplay == nil {
		b.KeyDisplay = nil
	} else {
		value := *keyDisplay
		b.KeyDisplay = &value
	}
	return b
}

// Equal reports whether two bindings have equal field values, mirroring the
// equality of Python's frozen Binding dataclass.
func (b Binding) Equal(other Binding) bool {
	if b.Key != other.Key ||
		b.Action != other.Action ||
		b.Description != other.Description ||
		b.Show != other.Show ||
		b.Priority != other.Priority ||
		b.Tooltip != other.Tooltip ||
		b.System != other.System {
		return false
	}
	if !equalOptionalString(b.KeyDisplay, other.KeyDisplay) {
		return false
	}
	if !equalOptionalString(b.ID, other.ID) {
		return false
	}
	if b.Group == nil || other.Group == nil {
		return b.Group == nil && other.Group == nil
	}
	return b.Group.Description == other.Group.Description && b.Group.Compact == other.Group.Compact
}

// equalOptionalString reports whether two optional strings are equal.
func equalOptionalString(first, second *string) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

// bindingFromType converts one BINDINGS entry into a Binding.
func bindingFromType(value any) (Binding, error) {
	switch binding := value.(type) {
	case Binding:
		return binding, nil
	case *Binding:
		if binding == nil {
			return Binding{}, NewBindingError("BINDINGS must contain a tuple of two or three strings, not None")
		}
		return *binding, nil
	case BindingTuple2:
		return NewBinding(binding[0], binding[1]), nil
	case BindingTuple3:
		return NewBinding(binding[0], binding[1], WithBindingDescription(binding[2])), nil
	case [2]string:
		return NewBinding(binding[0], binding[1]), nil
	case [3]string:
		return NewBinding(binding[0], binding[1], WithBindingDescription(binding[2])), nil
	case []string:
		if len(binding) != 2 && len(binding) != 3 {
			return Binding{}, NewBindingError(
				"BINDINGS must contain a tuple of two or three strings, not " + txpycompat.TupleRepr(binding),
			)
		}
		if len(binding) == 2 {
			return NewBinding(binding[0], binding[1]), nil
		}
		return NewBinding(binding[0], binding[1], WithBindingDescription(binding[2])), nil
	default:
		return Binding{}, NewBindingError(
			fmt.Sprintf("BINDINGS must contain a Binding or a tuple of two or three strings, not %T", value),
		)
	}
}

// MakeBindings converts a list of BindingType (the types that can be specified
// in BINDINGS) into a slice of Binding values (Python:
// Binding.make_bindings).
//
// Compound bindings like "j,down" are expanded into two Binding instances.
// Single character keys are normalized with CharacterToKey, and Show becomes
// false when the description is empty.
func MakeBindings(bindings []BindingType) ([]Binding, error) {
	result := make([]Binding, 0, len(bindings))
	for _, item := range bindings {
		binding, err := bindingFromType(item)
		if err != nil {
			return nil, err
		}
		for _, rawKey := range strings.Split(binding.Key, ",") {
			key := strings.TrimSpace(rawKey)
			if key == "" {
				return nil, NewInvalidBinding("Can not bind empty string in " + txpycompat.StrRepr(binding.Key))
			}
			if utf8.RuneCountInString(key) == 1 {
				key = txkeys.CharacterToKey(key)
			}
			result = append(result, Binding{
				Key:         key,
				Action:      binding.Action,
				Description: binding.Description,
				Show:        binding.Description != "" && binding.Show,
				KeyDisplay:  binding.KeyDisplay,
				Priority:    binding.Priority,
				Tooltip:     binding.Tooltip,
				ID:          binding.ID,
				System:      binding.System,
				Group:       binding.Group,
			})
		}
	}
	return result, nil
}

// ActiveBinding is information about an active binding (returned from
// Screen.active_bindings / App.active_bindings).
type ActiveBinding struct {
	// Node is the node where the binding is defined (Python: DOMNode).
	Node any
	// Binding is the binding information.
	Binding Binding
	// Enabled reports whether the binding is enabled (enabled bindings are
	// typically rendered dim).
	Enabled bool
	// Tooltip is an optional tooltip shown in the Footer.
	Tooltip string
}

// KeyBindingPair is a (key, binding) pair yielded by iterating a BindingsMap
// (Python: BindingsMap.__iter__).
type KeyBindingPair struct {
	Key     string
	Binding Binding
}

// BindingKeyEntry is one key and its bindings, used to construct a
// BindingsMap while preserving key order.
//
//nolint:revive // exported name is part of the public API.
type BindingKeyEntry struct {
	Key      string
	Bindings []Binding
}

// BindingsMap manages a set of bindings.
//
// KeyToBindings maps a key (e.g. "ctrl+a") to the list of bindings for that
// key (Python: BindingsMap.key_to_bindings). Go map iteration is unordered;
// use Keys or Iter to iterate in Python's dict insertion order.
type BindingsMap struct {
	// KeyToBindings maps keys to the bindings for that key.
	KeyToBindings map[string][]Binding

	// keyOrder records the insertion order of keys, matching Python dict
	// ordering. Use Keys/Iter rather than mutating the map directly when
	// order matters.
	keyOrder []string
}

// NewBindingsMap creates a BindingsMap from optional initial bindings
// (Python: BindingsMap(bindings=None)).
func NewBindingsMap(bindings ...BindingType) (*BindingsMap, error) {
	result := &BindingsMap{KeyToBindings: map[string][]Binding{}}
	expanded, err := MakeBindings(bindings)
	if err != nil {
		return nil, err
	}
	for _, binding := range expanded {
		result.AddBinding(binding)
	}
	return result, nil
}

// NewBindingsMapFromBindings creates a BindingsMap from already-expanded
// Binding values.
func NewBindingsMapFromBindings(bindings ...Binding) *BindingsMap {
	result := &BindingsMap{KeyToBindings: map[string][]Binding{}}
	for _, binding := range bindings {
		result.AddBinding(binding)
	}
	return result
}

// ensureMap initialises the internal map if needed.
func (m *BindingsMap) ensureMap() {
	if m.KeyToBindings == nil {
		m.KeyToBindings = map[string][]Binding{}
	}
}

// removeKeyFromOrder removes key from the tracked insertion order.
func (m *BindingsMap) removeKeyFromOrder(key string) {
	for index, orderedKey := range m.keyOrder {
		if orderedKey == key {
			m.keyOrder = append(m.keyOrder[:index], m.keyOrder[index+1:]...)
			return
		}
	}
}

// deleteKey removes a key from the map and from the tracked order.
func (m *BindingsMap) deleteKey(key string) {
	if m == nil || m.KeyToBindings == nil {
		return
	}
	if _, exists := m.KeyToBindings[key]; !exists {
		return
	}
	delete(m.KeyToBindings, key)
	m.removeKeyFromOrder(key)
}

// addBinding adds a fully-formed Binding (Python: BindingsMap._add_binding).
func (m *BindingsMap) AddBinding(binding Binding) {
	m.ensureMap()
	if _, exists := m.KeyToBindings[binding.Key]; !exists {
		// A key that was deleted directly from the map may still be present
		// in the order list; drop the stale entry so the key moves to the end
		// like a fresh dict insertion in Python.
		m.removeKeyFromOrder(binding.Key)
		m.keyOrder = append(m.keyOrder, binding.Key)
	}
	m.KeyToBindings[binding.Key] = append(m.KeyToBindings[binding.Key], binding)
}

// orderedKeys returns the keys of the map in insertion order, falling back to
// sorted order for keys added directly to KeyToBindings (for which no order
// was recorded).
func (m *BindingsMap) orderedKeys() []string {
	if m == nil || len(m.KeyToBindings) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(m.KeyToBindings))
	keys := make([]string, 0, len(m.KeyToBindings))
	for _, key := range m.keyOrder {
		if _, exists := m.KeyToBindings[key]; !exists {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	var extras []string
	for key := range m.KeyToBindings {
		if _, ok := seen[key]; !ok {
			extras = append(extras, key)
		}
	}
	sort.Strings(extras)
	return append(keys, extras...)
}

// Keys returns the keys of the map in Python dict insertion order.
func (m *BindingsMap) Keys() []string {
	return m.orderedKeys()
}

// Iter returns the (key, binding) pairs in the order Python's
// BindingsMap.__iter__ yields them.
func (m *BindingsMap) Iter() []KeyBindingPair {
	keys := m.orderedKeys()
	pairs := make([]KeyBindingPair, 0)
	for _, key := range keys {
		for _, binding := range m.KeyToBindings[key] {
			pairs = append(pairs, KeyBindingPair{Key: key, Binding: binding})
		}
	}
	return pairs
}

// BindingsMapFromKeys constructs a BindingsMap from a map of keys to bindings
// (Python: BindingsMap.from_keys).
//
// A Go map has no insertion order; the key order of the result is sorted for
// determinism. Use BindingsMapFromKeysOrdered to preserve a specific order.
func BindingsMapFromKeys(keys map[string][]Binding) *BindingsMap {
	result := &BindingsMap{KeyToBindings: keys}
	if result.KeyToBindings == nil {
		result.KeyToBindings = map[string][]Binding{}
	}
	result.keyOrder = make([]string, 0, len(keys))
	for key := range keys {
		result.keyOrder = append(result.keyOrder, key)
	}
	sort.Strings(result.keyOrder)
	return result
}

// BindingsMapFromKeysOrdered constructs a BindingsMap from ordered key/binding
// entries, preserving the given key order.
func BindingsMapFromKeysOrdered(entries []BindingKeyEntry) *BindingsMap {
	result := &BindingsMap{KeyToBindings: map[string][]Binding{}}
	for _, entry := range entries {
		if _, exists := result.KeyToBindings[entry.Key]; !exists {
			result.keyOrder = append(result.keyOrder, entry.Key)
		}
		result.KeyToBindings[entry.Key] = append(result.KeyToBindings[entry.Key], entry.Bindings...)
	}
	return result
}

// Copy returns a copy of this BindingsMap (Python: BindingsMap.copy).
//
// As in Python, the map itself is copied but the lists of bindings are shared
// (a shallow copy).
func (m *BindingsMap) Copy() *BindingsMap {
	result := &BindingsMap{KeyToBindings: map[string][]Binding{}}
	if m == nil {
		return result
	}
	for key, bindings := range m.KeyToBindings {
		result.KeyToBindings[key] = bindings
	}
	result.keyOrder = append([]string(nil), m.keyOrder...)
	return result
}

// BindingsMapMerge merges a number of BindingsMap instances into a new one
// (Python: BindingsMap.merge).
//
// Existing bindings for the same key are concatenated in the order the maps
// are supplied; the key order keeps the first occurrence's position.
func BindingsMapMerge(bindings []*BindingsMap) *BindingsMap {
	keys := map[string][]Binding{}
	var order []string
	for _, source := range bindings {
		if source == nil {
			continue
		}
		for _, key := range source.orderedKeys() {
			values := source.KeyToBindings[key]
			if _, exists := keys[key]; !exists {
				order = append(order, key)
				keys[key] = append([]Binding(nil), values...)
			} else {
				keys[key] = append(keys[key], values...)
			}
		}
	}
	return &BindingsMap{KeyToBindings: keys, keyOrder: order}
}

// MergeBindings is an alias for BindingsMapMerge.
func MergeBindings(bindings []*BindingsMap) *BindingsMap {
	return BindingsMapMerge(bindings)
}

// bindingBeingRebound reports whether a clashing binding with this binding's
// ID is itself being rebound to a different key by the keymap.
//
// This mirrors the condition in Python's BindingsMap.apply_keymap:
//
//	clashed_binding.id and keymap.get(clashed_binding.id) != clashed_binding.key
func bindingBeingRebound(binding Binding, keymap Keymap) bool {
	if binding.ID == nil || *binding.ID == "" {
		return false
	}
	keymapKey, exists := keymap[*binding.ID]
	if !exists {
		// keymap.get(id) returns None; None != binding.key is always true for
		// a string key, so Python considers an ID missing from the keymap to
		// be "rebound".
		return true
	}
	return keymapKey != binding.Key
}

// bindingSliceContains reports whether bindings contains a binding equal by
// value to candidate.
func bindingSliceContains(bindings []Binding, candidate Binding) bool {
	for _, binding := range bindings {
		if binding.Equal(candidate) {
			return true
		}
	}
	return false
}

// ApplyKeymap replaces bindings for keys that are present in keymap, preserving
// existing bindings for keys that are not in keymap.
//
// It returns a KeymapApplyResult including any clashed bindings. The
// implementation mirrors textual.binding.BindingsMap.apply_keymap, including
// its handling of duplicate keymap entries.
func (m *BindingsMap) ApplyKeymap(keymap Keymap) KeymapApplyResult {
	m.ensureMap()
	state := &applyKeymapState{
		m:           m,
		keymap:      keymap,
		snapshot:    m.bindingSnapshot(),
		newBindings: map[string][]Binding{},
	}
	for _, item := range state.snapshot {
		for _, binding := range item.bindings {
			if binding.ID == nil {
				// Bindings without an ID are irrelevant when applying a keymap.
				continue
			}
			bindingID := *binding.ID
			keymapKeyString, exists := keymap[bindingID]
			if !exists || keymapKeyString == "" {
				// Python: if keymap_key_string := keymap.get(binding_id):
				continue
			}
			state.applyBinding(binding, bindingID, strings.Split(keymapKeyString, ","))
		}
	}
	state.commit()
	return KeymapApplyResult{ClashedBindings: state.clashed}
}

// keymapBindingEntry is one key and its bindings, used as a snapshot of the
// map while a keymap is applied.
type keymapBindingEntry struct {
	key      string
	bindings []Binding
}

// applyKeymapState holds the mutable state of ApplyKeymap.
type applyKeymapState struct {
	m           *BindingsMap
	keymap      Keymap
	snapshot    []keymapBindingEntry
	clashed     []Binding
	newBindings map[string][]Binding
	newOrder    []string
}

// bindingSnapshot captures the key order and bindings of the map.
func (m *BindingsMap) bindingSnapshot() []keymapBindingEntry {
	snapshot := make([]keymapBindingEntry, 0, len(m.KeyToBindings))
	for _, key := range m.orderedKeys() {
		snapshot = append(snapshot, keymapBindingEntry{key: key, bindings: m.KeyToBindings[key]})
	}
	return snapshot
}

// applyBinding handles one binding whose ID appears in the keymap.
func (s *applyKeymapState) applyBinding(binding Binding, bindingID string, keymapKeys []string) {
	s.removeConflictingBinding(bindingID)
	s.collectClashes(keymapKeys)
	s.addNewBindings(binding, keymapKeys)
}

// removeConflictingBinding removes the old bindings for bindingID. Python
// iterates the original snapshot and deletes the (stripped) key from the live
// map.
func (s *applyKeymapState) removeConflictingBinding(bindingID string) {
	for _, candidate := range s.snapshot {
		if !bindingsContainID(candidate.bindings, bindingID) {
			continue
		}
		key := strings.TrimSpace(candidate.key)
		if _, present := s.m.KeyToBindings[key]; present {
			s.m.deleteKey(key)
		}
	}
}

// bindingsContainID reports whether any binding has the given ID.
func bindingsContainID(bindings []Binding, bindingID string) bool {
	for _, binding := range bindings {
		if binding.ID != nil && *binding.ID == bindingID {
			return true
		}
	}
	return false
}

// collectClashes records bindings that are replaced by the keymap and removes
// the old bindings for keys that are present in the map.
func (s *applyKeymapState) collectClashes(keymapKeys []string) {
	for _, keymapKey := range keymapKeys {
		_, inSelf := s.m.KeyToBindings[keymapKey]
		newList, inNew := s.newBindings[keymapKey]
		if !inSelf && !inNew {
			continue
		}
		if inSelf {
			s.collectClashesFrom(s.m.KeyToBindings[keymapKey])
		}
		if inNew {
			s.collectClashesFrom(newList)
		}
		if inSelf {
			s.m.deleteKey(keymapKey)
		}
	}
}

// collectClashesFrom adds every binding in bindings that is not itself being
// rebound by the keymap.
func (s *applyKeymapState) collectClashesFrom(bindings []Binding) {
	for _, clashedBinding := range bindings {
		if !bindingBeingRebound(clashedBinding, s.keymap) {
			s.addClash(clashedBinding)
		}
	}
}

// addClash records a clashed binding, ignoring duplicates.
func (s *applyKeymapState) addClash(binding Binding) {
	if !bindingSliceContains(s.clashed, binding) {
		s.clashed = append(s.clashed, binding)
	}
}

// addNewBindings appends the rebound binding under each of its new keys.
func (s *applyKeymapState) addNewBindings(binding Binding, keymapKeys []string) {
	for _, keymapKey := range keymapKeys {
		if _, inNew := s.newBindings[keymapKey]; !inNew {
			s.newOrder = append(s.newOrder, keymapKey)
		}
		s.newBindings[keymapKey] = append(s.newBindings[keymapKey], binding.WithKey(keymapKey, nil))
	}
}

// commit updates KeyToBindings with the new bindings (Python dict.update:
// existing keys keep their position, new keys are appended in insertion order).
func (s *applyKeymapState) commit() {
	for _, key := range s.newOrder {
		if _, exists := s.m.KeyToBindings[key]; !exists {
			s.m.removeKeyFromOrder(key)
			s.m.keyOrder = append(s.m.keyOrder, key)
		}
		s.m.KeyToBindings[key] = s.newBindings[key]
	}
}

// ShownKeys returns a list of bindings for shown keys (Python:
// BindingsMap.shown_keys).
func (m *BindingsMap) ShownKeys() []Binding {
	var keys []Binding
	for _, key := range m.orderedKeys() {
		for _, binding := range m.KeyToBindings[key] {
			if binding.Show {
				keys = append(keys, binding)
			}
		}
	}
	return keys
}

// Bind binds keys to an action (Python: BindingsMap.bind).
//
// keys may be a comma-separated list of keys. Unlike MakeBindings, this method
// does not normalize single-character keys (matching Python). As in Python,
// Show becomes false when no description is given.
func (m *BindingsMap) Bind(keys string, action string, opts ...BindingOption) {
	m.ensureMap()
	for _, rawKey := range strings.Split(keys, ",") {
		key := strings.TrimSpace(rawKey)
		binding := Binding{Key: key, Action: action, Show: true}
		for _, opt := range opts {
			if opt != nil {
				opt(&binding)
			}
		}
		binding.Key = key
		binding.Action = action
		binding.Show = binding.Description != "" && binding.Show
		m.AddBinding(binding)
	}
}

// GetBindingsForKey returns the list of bindings associated with key
// (Python: BindingsMap.get_bindings_for_key).
//
// It returns a *NoBinding error when the key has no bindings.
func (m *BindingsMap) GetBindingsForKey(key string) ([]Binding, error) {
	if m != nil {
		if bindings, ok := m.KeyToBindings[key]; ok {
			return bindings, nil
		}
	}
	return nil, NewNoBinding(key)
}

// KeymapApplyResult is the result of applying a keymap
// (Python: textual.binding.KeymapApplyResult).
type KeymapApplyResult struct {
	// ClashedBindings are the bindings that were clashed and replaced by the
	// keymap (Python returns a set; bindings are unique by value here).
	ClashedBindings []Binding
}

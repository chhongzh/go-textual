package pycompat

// This file is a faithful Go port of textual/_two_way_dict.py.

// TwoWayDict is a two-way mapping offering O(1) access in both directions.
//
// It wraps two maps and uses them to provide efficient access to both values
// (given keys) and keys (given values).
//
// Note that, as in the Python implementation, assigning a value that is
// already mapped to another key overwrites the reverse mapping without
// removing the old forward mapping, and updating the value for an existing
// key leaves the old reverse entry in place.
type TwoWayDict[K comparable, V comparable] struct {
	forward map[K]V
	reverse map[V]K
}

// NewTwoWayDict creates a TwoWayDict from an initial mapping.
//
// As in Python, a non-nil initial map is stored (not copied) as the forward
// mapping, so later modifications of initial are visible to Get/Keys (but not
// to the reverse lookups).
func NewTwoWayDict[K comparable, V comparable](initial map[K]V) *TwoWayDict[K, V] {
	if initial == nil {
		initial = make(map[K]V)
	}
	reverse := make(map[V]K, len(initial))
	for key, value := range initial {
		reverse[value] = key
	}
	return &TwoWayDict[K, V]{forward: initial, reverse: reverse}
}

// Set assigns value to key (Python's __setitem__).
func (d *TwoWayDict[K, V]) Set(key K, value V) {
	if d.forward == nil {
		d.forward = make(map[K]V)
	}
	if d.reverse == nil {
		d.reverse = make(map[V]K)
	}
	d.forward[key] = value
	d.reverse[value] = key
}

// Delete removes key and its associated value from the mapping and reports
// whether the key was present.
//
// In Python `del d[key]` raises KeyError for a missing key; the Go-idiomatic
// boolean result replaces that error.
func (d *TwoWayDict[K, V]) Delete(key K) bool {
	value, ok := d.forward[key]
	if !ok {
		return false
	}
	delete(d.forward, key)
	delete(d.reverse, value)
	return true
}

// Keys returns the keys of the mapping, equivalent to iterating the Python
// object. Go maps are unordered, so the order is unspecified.
func (d *TwoWayDict[K, V]) Keys() []K {
	keys := make([]K, 0, len(d.forward))
	for key := range d.forward {
		keys = append(keys, key)
	}
	return keys
}

// Get returns the value associated with key and whether the key was present.
//
// Python's get(key) returns None for a missing key; the boolean result
// distinguishes that from a stored zero value.
func (d *TwoWayDict[K, V]) Get(key K) (V, bool) {
	value, ok := d.forward[key]
	return value, ok
}

// GetKey returns the key associated with value and whether the value was
// present.
//
// Python's get_key(value) returns None for a missing value.
func (d *TwoWayDict[K, V]) GetKey(value V) (K, bool) {
	key, ok := d.reverse[value]
	return key, ok
}

// ContainsValue reports whether value is a value within this TwoWayDict.
func (d *TwoWayDict[K, V]) ContainsValue(value V) bool {
	_, ok := d.reverse[value]
	return ok
}

// Contains reports whether key is a key within this TwoWayDict (Python's
// `key in d`).
func (d *TwoWayDict[K, V]) Contains(key K) bool {
	_, ok := d.forward[key]
	return ok
}

// Len returns the number of entries in the mapping.
func (d *TwoWayDict[K, V]) Len() int {
	return len(d.forward)
}

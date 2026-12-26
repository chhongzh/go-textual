package pycompat

// compat.go is a Go port of textual/_compat.py.
//
// Python's _compat.py provides a fast cached_property descriptor (used on
// Python < 3.12). Go has no property descriptors; CachedProperty is the
// Go-idiomatic equivalent: a lazily computed, memoized value which can be
// invalidated.

import "sync"

// CachedProperty lazily computes a value once and caches it (the Go equivalent
// of functools.cached_property as vendored in textual/_compat.py).
//
// The zero value is not usable; create one with NewCachedProperty.
type CachedProperty[T any] struct {
	mu       sync.Mutex
	compute  func() T
	value    T
	computed bool
}

// NewCachedProperty creates a CachedProperty that computes its value with
// compute on first access.
func NewCachedProperty[T any](compute func() T) *CachedProperty[T] {
	return &CachedProperty[T]{compute: compute}
}

// Get returns the cached value, computing it on first access (Python's
// cached_property.__get__). Access is safe for concurrent use.
func (c *CachedProperty[T]) Get() T {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.computed {
		if c.compute != nil {
			c.value = c.compute()
		}
		c.computed = true
	}
	return c.value
}

// IsComputed reports whether the value has been computed.
func (c *CachedProperty[T]) IsComputed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.computed
}

// Reset discards the cached value so it is recomputed on the next Get.
func (c *CachedProperty[T]) Reset() {
	c.mu.Lock()
	var zero T
	c.value = zero
	c.computed = false
	c.mu.Unlock()
}

// SetCompute replaces the compute function and discards any cached value.
func (c *CachedProperty[T]) SetCompute(compute func() T) {
	c.mu.Lock()
	c.compute = compute
	var zero T
	c.value = zero
	c.computed = false
	c.mu.Unlock()
}

// CachedPropertyNOTFOUND is the sentinel used by Python's cached_property
// implementation (exposed for tests).
var CachedPropertyNOTFOUND = struct{}{}

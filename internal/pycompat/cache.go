package pycompat

// This file is a faithful Go port of textual/cache.py.
//
// Cache classes are dict-like containers used to avoid recalculating
// expensive operations such as rendering. Both caches are generic over the
// key and value types.
//
// Go has no operator overloading, so the mapping operations map as follows:
//
//	Python                         Go
//	cache[key] = value             cache.Set(key, value)
//	cache[key]                     value, ok := cache.Get(key)
//	cache.get(key, default)        cache.Get(key) / cache.GetDefault(key, default)
//	key in cache                   cache.Contains(key)
//	len(cache)                     cache.Len()
//	cache.keys()                   cache.Keys()
//	iter(cache)                    (not applicable; use Keys())
//	del cache[key] (LRU)           cache.Discard(key)
//	bool(cache)                    !cache.IsEmpty() (equivalently cache.Len() > 0)
//	str(cache)                     cache.String()

import (
	"fmt"
	"sort"
	"sync"
)

// lruEntry is one node of the circular doubly linked list used by LRUCache.
// The fields mirror Python's [PREV, NEXT, KEY, VALUE] entry lists.
type lruEntry[K comparable, V any] struct {
	prev  *lruEntry[K, V]
	next  *lruEntry[K, V]
	key   K
	value V
	// order records insertion order so Keys() can reproduce Python dict
	// iteration order (which, unlike the LRU ring, is not changed by Get).
	order uint64
}

// LRUCache is a dictionary-like container with a maximum size.
//
// If an additional item is added when the LRUCache is full, the least
// recently used key is discarded to make room for the new item.
//
// The implementation mirrors functools.lru_cache: a circular doubly linked
// list keeps track of the most recently used items, with head as the most
// recently used entry.
type LRUCache[K comparable, V any] struct {
	// mu guards the cache and its statistics. Caches may be consulted from
	// widget message pump goroutines as well as background workers.
	mu sync.RWMutex

	// MaxSize is the maximum size of the cache before new values evict old
	// values (Python's `maxsize` property).
	MaxSize int
	// Hits is the number of cache hits.
	Hits int
	// Misses is the number of cache misses.
	Misses int

	cache        map[K]*lruEntry[K, V]
	full         bool
	head         *lruEntry[K, V]
	orderCounter uint64
}

// NewLRUCache creates an LRUCache with the given maximum size.
func NewLRUCache[K comparable, V any](maxsize int) *LRUCache[K, V] {
	return &LRUCache[K, V]{
		MaxSize: maxsize,
		cache:   make(map[K]*lruEntry[K, V]),
	}
}

// Len returns the number of entries in the cache (Python's len(cache)).
func (c *LRUCache[K, V]) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cache)
}

// IsEmpty reports whether the cache contains no entries (Python's not bool(cache)).
func (c *LRUCache[K, V]) IsEmpty() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cache) == 0
}

// String returns the Python repr of the cache.
func (c *LRUCache[K, V]) String() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return fmt.Sprintf("<LRUCache size=%d maxsize=%d hits=%d misses=%d>", len(c.cache), c.MaxSize, c.Hits, c.Misses)
}

// Grow grows the maximum size to at least maxsize elements.
func (c *LRUCache[K, V]) Grow(maxsize int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if maxsize > c.MaxSize {
		c.MaxSize = maxsize
	}
}

// Clear clears the cache.
func (c *LRUCache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.cache)
	c.full = false
	c.head = nil
}

// Keys returns the cache keys in insertion order (Python's dict keys view).
func (c *LRUCache[K, V]) Keys() []K {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entries := make([]*lruEntry[K, V], 0, len(c.cache))
	for _, entry := range c.cache {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	keys := make([]K, len(entries))
	for i, entry := range entries {
		keys[i] = entry.key
	}
	return keys
}

// Set sets a value. Setting a key that is already present is a no-op, as in
// the Python implementation (it does not update the value or the recency of
// the entry).
func (c *LRUCache[K, V]) Set(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = make(map[K]*lruEntry[K, V])
	}
	if _, exists := c.cache[key]; exists {
		return
	}
	if c.head == nil {
		// First link references itself.
		node := &lruEntry[K, V]{key: key, value: value}
		node.prev = node
		node.next = node
		c.head = node
	} else {
		// Add a new root to the beginning.
		head := c.head
		node := &lruEntry[K, V]{prev: head.prev, next: head, key: key, value: value}
		c.head = node
		// Update references on the previous root.
		head.prev.next = node
		head.prev = node
	}
	c.orderCounter++
	c.head.order = c.orderCounter
	c.cache[key] = c.head

	if c.full || len(c.cache) > c.MaxSize {
		// Cache is full, we need to evict the oldest one.
		c.full = true
		head := c.head
		last := head.prev
		last.prev.next = head
		head.prev = last.prev
		delete(c.cache, last.key)
	}
}

// Get returns a value from the cache and whether it was present.
func (c *LRUCache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	link, ok := c.cache[key]
	if !ok {
		c.Misses++
		var zero V
		return zero, false
	}
	if link != c.head {
		// Remove link from list.
		link.prev.next = link.next
		link.next.prev = link.prev
		head := c.head
		// Move link to head of list.
		link.prev = head.prev
		link.next = head
		head.prev.next = link
		head.prev = link
		c.head = link
	}
	c.Hits++
	return link.value, true
}

// GetDefault returns the value for key, or defaultValue if the key is not
// present (Python's cache.get(key, default)).
func (c *LRUCache[K, V]) GetDefault(key K, defaultValue V) V {
	if value, ok := c.Get(key); ok {
		return value
	}
	return defaultValue
}

// Contains reports whether key is in the cache (Python's `key in cache`).
func (c *LRUCache[K, V]) Contains(key K) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.cache[key]
	return ok
}

// Discard removes an item from the cache, if present. Discarding a key that
// does not exist is a no-op.
func (c *LRUCache[K, V]) Discard(key K) {
	c.mu.Lock()
	defer c.mu.Unlock()
	link, ok := c.cache[key]
	if !ok {
		return
	}
	// Remove link from list.
	link.prev.next = link.next
	link.next.prev = link.prev

	if c.head.key == key {
		c.head = c.head.next
		if c.head.key == key {
			c.head = nil
		}
	}

	delete(c.cache, key)
	c.full = false
}

// fifoEntry is a node in the FIFOCache insertion-order list.
type fifoEntry[K comparable, V any] struct {
	key        K
	value      V
	prev, next *fifoEntry[K, V]
}

// FIFOCache is a simple cache that discards the first added key when full
// (First In First Out).
//
// This has a lower overhead than LRUCache, but won't manage a working set as
// efficiently. It is most suitable for a cache with a relatively low maximum
// size that is not expected to do many lookups.
type FIFOCache[K comparable, V any] struct {
	// mu guards the cache and its statistics.
	mu sync.RWMutex

	// MaxSize is the maximum size of the cache before discarding items
	// (Python's _maxsize).
	MaxSize int
	// Hits is the number of cache hits.
	Hits int
	// Misses is the number of cache misses.
	Misses int

	cache      map[K]*fifoEntry[K, V]
	head, tail *fifoEntry[K, V]
}

// NewFIFOCache creates a FIFOCache with the given maximum size.
func NewFIFOCache[K comparable, V any](maxsize int) *FIFOCache[K, V] {
	return &FIFOCache[K, V]{
		MaxSize: maxsize,
		cache:   make(map[K]*fifoEntry[K, V]),
	}
}

// Len returns the number of entries in the cache.
func (c *FIFOCache[K, V]) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cache)
}

// IsEmpty reports whether the cache contains no entries.
func (c *FIFOCache[K, V]) IsEmpty() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cache) == 0
}

// String returns the Python repr of the cache.
func (c *FIFOCache[K, V]) String() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return fmt.Sprintf("<FIFOCache maxsize=%d hits=%d misses=%d>", c.MaxSize, c.Hits, c.Misses)
}

// Clear clears the cache.
func (c *FIFOCache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.cache)
	c.head = nil
	c.tail = nil
}

// Keys returns the cache keys in insertion order.
func (c *FIFOCache[K, V]) Keys() []K {
	c.mu.RLock()
	defer c.mu.RUnlock()
	keys := make([]K, 0, len(c.cache))
	for entry := c.head; entry != nil; entry = entry.next {
		keys = append(keys, entry.key)
	}
	return keys
}

// Set sets a value. If the key is not present and the cache is at capacity,
// the first added key is discarded.
func (c *FIFOCache[K, V]) Set(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = make(map[K]*fifoEntry[K, V])
	}
	if entry, exists := c.cache[key]; exists {
		// Updating an existing key keeps its position in the insertion order.
		entry.value = value
		return
	}
	if len(c.cache) >= c.MaxSize && c.head != nil {
		oldest := c.head
		c.head = oldest.next
		if c.head == nil {
			c.tail = nil
		} else {
			c.head.prev = nil
		}
		delete(c.cache, oldest.key)
	}
	entry := &fifoEntry[K, V]{key: key, value: value, prev: c.tail}
	if c.tail != nil {
		c.tail.next = entry
	} else {
		c.head = entry
	}
	c.tail = entry
	c.cache[key] = entry
}

// Get returns a value from the cache and whether it was present.
func (c *FIFOCache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	result, ok := c.cache[key]
	if !ok {
		c.Misses++
		var zero V
		return zero, false
	}
	c.Hits++
	return result.value, true
}

// GetDefault returns the value for key, or defaultValue if the key is not
// present (Python's cache.get(key, default)).
func (c *FIFOCache[K, V]) GetDefault(key K, defaultValue V) V {
	if value, ok := c.Get(key); ok {
		return value
	}
	return defaultValue
}

// Contains reports whether key is in the cache.
func (c *FIFOCache[K, V]) Contains(key K) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.cache[key]
	return ok
}

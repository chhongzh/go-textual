package textual

// rlock.go is a Go port of textual/rlock.py.
//
// Python's RLock is a re-entrant asyncio lock owned by the current Task. Go
// has no asyncio tasks, so ownership is tracked by goroutine id (the same
// mechanism used for active message pumps and workers in this port) and
// acquiring blocks the calling goroutine.

import (
	"errors"
	"sync"
)

// RLock is a re-entrant lock (Python's RLock).
//
// The zero value is not usable; create one with NewRLock.
type RLock struct {
	mu     sync.Mutex
	owner  uint64
	count  int
	locked bool
	sem    chan struct{}
}

// NewRLock creates a new re-entrant lock.
func NewRLock() *RLock {
	return &RLock{sem: make(chan struct{}, 1)}
}

// Acquire waits until the lock can be acquired (Python's RLock.acquire).
//
// Acquiring the lock again from the same goroutine succeeds immediately
// (re-entrant), incrementing the acquisition count.
func (l *RLock) Acquire() {
	goroutine := currentGoroutineID()
	l.mu.Lock()
	if l.owner == goroutine && l.count > 0 {
		l.count++
		l.mu.Unlock()
		return
	}
	l.mu.Unlock()

	l.sem <- struct{}{}

	l.mu.Lock()
	l.owner = goroutine
	l.count++
	l.locked = true
	l.mu.Unlock()
}

// Release releases a previously acquired lock (Python's RLock.release).
//
// It returns an error if the lock was released too many times (Python raises
// RuntimeError("RLock.release called too many times")).
func (l *RLock) Release() error {
	goroutine := currentGoroutineID()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.count--
	if l.count < 0 {
		// Python leaves _count negative here; restore it to zero so the lock
		// remains usable after an erroneous extra release.
		l.count = 0
		return errors.New("RLock.release called too many times")
	}
	if l.owner == goroutine {
		if l.count == 0 {
			l.owner = 0
			l.locked = false
			<-l.sem
		}
	}
	return nil
}

// IsLocked reports whether the lock is acquired (Python's RLock.is_locked
// property).
func (l *RLock) IsLocked() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.locked
}

// Lock is an alias for Acquire (the Go equivalent of `async with lock`).
func (l *RLock) Lock() { l.Acquire() }

// Unlock is an alias for Release which panics on error, for use with defer
// (the Go equivalent of `async with lock`).
func (l *RLock) Unlock() {
	if err := l.Release(); err != nil {
		panic(err)
	}
}

// WithLock calls fn while holding the lock.
func (l *RLock) WithLock(fn func()) {
	l.Acquire()
	defer l.Unlock()
	fn()
}

package pycompat

// This file is a faithful Go port of textual/_queue.py.
//
// Python's Queue is a cut-down version of asyncio.Queue using a deque and an
// asyncio.Event. Go has no coroutines, so the blocking `get` becomes Get
// (blocks the calling goroutine) or GetContext (blocks until a value arrives
// or the context is cancelled). Multiple consumers are supported safely.

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrQueueEmpty is returned by GetNowait when the queue is empty (Python
// raises asyncio.QueueEmpty).
var ErrQueueEmpty = errors.New("queue is empty")

// Queue is a cut-down version of asyncio.Queue.
//
// This has just enough functionality to run the message pumps. The zero value
// is ready for use.
type Queue[T any] struct {
	mu     sync.Mutex
	values []T
	// notify is a broadcast channel closed (and cleared) whenever a value is
	// added while consumers are waiting. It is the Go counterpart of the
	// asyncio.Event ready_event.
	notify chan struct{}
}

// NewQueue creates an empty Queue.
func NewQueue[T any]() *Queue[T] {
	return &Queue[T]{}
}

// PutNowait puts a value into the queue without blocking.
func (q *Queue[T]) PutNowait(value T) {
	q.mu.Lock()
	q.values = append(q.values, value)
	if q.notify != nil {
		close(q.notify)
		q.notify = nil
	}
	q.mu.Unlock()
}

// QSize returns the number of values in the queue (Python's qsize).
func (q *Queue[T]) QSize() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.values)
}

// Len returns the number of values in the queue.
func (q *Queue[T]) Len() int { return q.QSize() }

// Empty reports whether the queue is empty.
func (q *Queue[T]) Empty() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.values) == 0
}

// TaskDone is a no-op, mirroring the Python implementation.
func (q *Queue[T]) TaskDone() {}

// popLocked removes and returns the first value. q.mu must be held.
func (q *Queue[T]) popLocked() (T, bool) {
	if len(q.values) == 0 {
		var zero T
		return zero, false
	}
	value := q.values[0]
	var zero T
	q.values[0] = zero
	q.values = q.values[1:]
	if len(q.values) == 0 {
		q.values = nil
	}
	return value, true
}

// Get blocks until a value is available and returns it.
//
// Python's `await queue.get()`.
func (q *Queue[T]) Get() T {
	value, _ := q.GetContext(context.Background())
	return value
}

// GetContext blocks until a value is available or ctx is cancelled.
//
// It returns ctx.Err() if the context is cancelled before a value arrives.
func (q *Queue[T]) GetContext(ctx context.Context) (T, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			var zero T
			return zero, fmt.Errorf("queue get cancelled: %w", err)
		}
		q.mu.Lock()
		if value, ok := q.popLocked(); ok {
			q.mu.Unlock()
			return value, nil
		}
		if q.notify == nil {
			q.notify = make(chan struct{})
		}
		notify := q.notify
		q.mu.Unlock()
		select {
		case <-ctx.Done():
			var zero T
			if err := ctx.Err(); err != nil {
				return zero, fmt.Errorf("queue get cancelled: %w", err)
			}
			return zero, nil
		case <-notify:
		}
	}
}

// GetNowait returns the first value without blocking, or ErrQueueEmpty if the
// queue is empty (Python's get_nowait).
func (q *Queue[T]) GetNowait() (T, error) {
	q.mu.Lock()
	if value, ok := q.popLocked(); ok {
		q.mu.Unlock()
		return value, nil
	}
	q.mu.Unlock()
	var zero T
	return zero, ErrQueueEmpty
}

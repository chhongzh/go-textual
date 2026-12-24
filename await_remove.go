package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// await_remove.go is a Go port of textual/await_remove.py.
//
// An optionally awaitable object returned by methods that remove widgets.
// Python awaits a list of asyncio Tasks and then invokes a post-remove
// callback; in Go the tasks are Awaitable values which are awaited in turn.

// AwaitRemove is an awaitable that waits for nodes to be removed (Python's
// AwaitRemove).
type AwaitRemove struct {
	// Tasks are the awaitables to wait for.
	Tasks []txreactive.Awaitable
	// PostRemove is an optional callback invoked after the tasks complete.
	PostRemove func() error
	// Caller records the caller's file and line when in debug mode (Python's
	// _caller).
	Caller string
}

// NewAwaitRemove creates an AwaitRemove for the given tasks (Python's
// AwaitRemove(tasks, post_remove=None)).
func NewAwaitRemove(tasks []txreactive.Awaitable, postRemove func() error) *AwaitRemove {
	return &AwaitRemove{
		Tasks:      tasks,
		PostRemove: postRemove,
		Caller:     GetCallerFileAndLine(),
	}
}

// Await waits for the tasks to finish and then invokes PostRemove (Python's
// AwaitRemove.__await__). It implements Awaitable.
func (a *AwaitRemove) Await() error {
	if a == nil {
		return nil
	}
	var firstErr error
	for _, task := range a.Tasks {
		if task == nil {
			continue
		}
		if err := task.Await(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if a.PostRemove != nil {
		if err := a.PostRemove(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Call awaits the object (Python's AwaitRemove.__call__).
func (a *AwaitRemove) Call() error {
	return a.Await()
}

// AwaitRemoveFromCallbacks creates an AwaitRemove whose tasks run the given
// callbacks. It is a convenience for Go callers, which have no asyncio Tasks.
func AwaitRemoveFromCallbacks(postRemove func() error, callbacks ...func() error) *AwaitRemove {
	tasks := make([]txreactive.Awaitable, len(callbacks))
	for index, callback := range callbacks {
		tasks[index] = AwaitableFunc(callback)
	}
	return NewAwaitRemove(tasks, postRemove)
}

// AwaitableFunc adapts a func() error to the Awaitable interface.
type AwaitableFunc func() error

// Await calls the function.
func (f AwaitableFunc) Await() error {
	if f == nil {
		return nil
	}
	return f()
}

// Compile-time interface check.
var _ txreactive.Awaitable = (*AwaitRemove)(nil)

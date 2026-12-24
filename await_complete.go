package textual

import (
	"fmt"
	"reflect"
	"sync"

	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// await_complete.go is a Go port of textual/await_complete.py.
//
// An "optionally-awaitable" object which runs one or more coroutines (or
// other awaitables) concurrently. Python uses asyncio.gather and a Future; Go
// runs each awaitable in a goroutine and waits for all of them to complete.

// AwaitComplete is an optionally-awaitable object which runs one or more
// awaitables concurrently (Python's AwaitComplete).
type AwaitComplete struct {
	awaitables []any
	preAwait   func() error
	caller     string

	mu      sync.Mutex
	done    chan struct{}
	results []any
	err     error
}

// NewAwaitComplete creates an AwaitComplete and starts the awaitables
// concurrently (Python's AwaitComplete(*awaitables, pre_await=None)).
//
// Each awaitable may be an Awaitable, a ResultAwaitable, or a function (with
// no arguments) returning nothing, an error, a value, or (value, error).
func NewAwaitComplete(awaitables ...any) *AwaitComplete {
	complete := &AwaitComplete{
		awaitables: append([]any(nil), awaitables...),
		caller:     GetCallerFileAndLine(),
		done:       make(chan struct{}),
	}
	results := make([]any, len(awaitables))
	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup
	for index, awaitable := range awaitables {
		wg.Add(1)
		go func(index int, awaitable any) {
			defer wg.Done()
			result, err := awaitCompleteAwait(awaitable)
			results[index] = result
			if err != nil {
				errOnce.Do(func() { firstErr = err })
			}
		}(index, awaitable)
	}
	go func() {
		wg.Wait()
		complete.mu.Lock()
		complete.results = results
		complete.err = firstErr
		complete.mu.Unlock()
		close(complete.done)
	}()
	return complete
}

// NothingAwaitComplete returns an already completed instance of AwaitComplete
// (Python's AwaitComplete.nothing()).
func NothingAwaitComplete() *AwaitComplete {
	complete := NewAwaitComplete()
	<-complete.done
	return complete
}

// awaitCompleteAwait awaits a single value, supporting Awaitable,
// ResultAwaitable and zero-argument functions.
func awaitCompleteAwait(value any) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = txtexterrors.TextualPanicError(recovered)
		}
	}()
	if value == nil {
		return nil, nil //nolint:nilnil // mirrors Python's None result for awaitables without a value
	}
	if complete, ok := value.(*AwaitComplete); ok {
		return complete.AwaitResult()
	}
	if resultAwaitable, ok := value.(ResultAwaitable); ok {
		return resultAwaitable.Await()
	}
	if awaitable, ok := value.(txreactive.Awaitable); ok {
		return nil, awaitable.Await()
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Func {
		return awaitCompleteCallFunc(rv, value)
	}
	return nil, fmt.Errorf("object %T is not awaitable", value)
}

// awaitCompleteCallFunc invokes a zero-argument function awaitable and adapts
// its return values to an asynchronous result.
func awaitCompleteCallFunc(rv reflect.Value, value any) (any, error) {
	funcType := rv.Type()
	if funcType.NumIn() != 0 {
		return nil, fmt.Errorf("awaitable function %T must take no arguments", value)
	}
	outputs := rv.Call(nil)
	errorType := reflect.TypeOf((*error)(nil)).Elem()
	switch len(outputs) {
	case 0:
		return nil, nil //nolint:nilnil // mirrors Python's None result for awaitables without a value
	case 1:
		if funcType.Out(0).Implements(errorType) {
			if isNilError(outputs[0]) {
				return nil, nil //nolint:nilnil // mirrors Python's None result for awaitables without a value
			}
			callErr, ok := outputs[0].Interface().(error)
			if !ok {
				return nil, fmt.Errorf("awaitable function %T error result does not implement error", value)
			}
			return nil, callErr
		}
		if isNilValue(outputs[0]) {
			return nil, nil //nolint:nilnil // mirrors Python's None result for awaitables without a value
		}
		return awaitCompleteAwaitResult(outputs[0].Interface())
	case 2:
		if funcType.Out(1).Implements(errorType) {
			if !isNilError(outputs[1]) {
				callErr, ok := outputs[1].Interface().(error)
				if !ok {
					return nil, fmt.Errorf("awaitable function %T error result does not implement error", value)
				}
				if callErr != nil {
					return nil, callErr
				}
			}
			if isNilValue(outputs[0]) {
				return nil, nil //nolint:nilnil // mirrors Python's None result for awaitables without a value
			}
			return awaitCompleteAwaitResult(outputs[0].Interface())
		}
		return []any{outputs[0].Interface(), outputs[1].Interface()}, nil
	default:
		values := make([]any, len(outputs))
		for index, output := range outputs {
			values[index] = output.Interface()
		}
		return values, nil
	}
}

// isNilError reports whether an error result value is nil.
func isNilError(value reflect.Value) bool {
	if !value.IsValid() {
		return true
	}
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return value.IsNil()
	}
	return false
}

// isNilValue reports whether a result value is nil.
func isNilValue(value reflect.Value) bool {
	if !value.IsValid() {
		return true
	}
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return value.IsNil()
	}
	return false
}

// awaitCompleteAwaitResult awaits a function result if it is awaitable.
func awaitCompleteAwaitResult(value any) (any, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // mirrors Python's None result for awaitables without a value
	}
	if complete, ok := value.(*AwaitComplete); ok {
		return complete.AwaitResult()
	}
	if resultAwaitable, ok := value.(ResultAwaitable); ok {
		return resultAwaitable.Await()
	}
	if awaitable, ok := value.(txreactive.Awaitable); ok {
		return nil, awaitable.Await()
	}
	return value, nil
}

// SetPreAwaitCallback sets a callback to run prior to awaiting (Python's
// AwaitComplete.set_pre_await_callback).
//
// This is used by Textual, mainly to check for possible deadlocks.
func (a *AwaitComplete) SetPreAwaitCallback(preAwait func() error) {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.preAwait = preAwait
	a.mu.Unlock()
}

// CallNext awaits after the next message (Python's AwaitComplete.call_next).
//
// It schedules the await to run after the current message on node.
func (a *AwaitComplete) CallNext(node *MessagePump) *AwaitComplete {
	if node != nil {
		node.CallNextErr(func() error { return a.Await() })
	}
	return a
}

// Await waits for all awaitables to complete (Python's
// AwaitComplete.__await__). It implements Awaitable.
func (a *AwaitComplete) Await() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	preAwait := a.preAwait
	a.mu.Unlock()
	if preAwait != nil {
		if err := preAwait(); err != nil {
			return err
		}
	}
	<-a.done
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.err
}

// AwaitResult awaits the awaitables and returns their results as a slice
// (matching asyncio.gather). In Go it is a convenience method because
// AwaitComplete implements Awaitable (Await() error) rather than
// ResultAwaitable (Go methods cannot be overloaded by return type).
func (a *AwaitComplete) AwaitResult() (any, error) {
	if err := a.Await(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	results := make([]any, len(a.results))
	copy(results, a.results)
	return results, nil
}

// Call awaits the object (Python's AwaitComplete.__call__).
func (a *AwaitComplete) Call() error { return a.Await() }

// IsDone reports whether the awaitables have completed (Python's
// AwaitComplete.is_done property).
func (a *AwaitComplete) IsDone() bool {
	if a == nil {
		return true
	}
	select {
	case <-a.done:
		return true
	default:
		return false
	}
}

// Exception returns the first error if the awaitables failed and have
// completed, otherwise nil (Python's AwaitComplete.exception property).
func (a *AwaitComplete) Exception() error {
	if a == nil || !a.IsDone() {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.err
}

// Caller returns the caller file and line recorded at creation (debug mode).
func (a *AwaitComplete) Caller() string {
	if a == nil {
		return ""
	}
	return a.caller
}

// Compile-time interface check.
var _ txreactive.Awaitable = (*AwaitComplete)(nil)

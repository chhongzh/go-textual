package textual

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txreactive "github.com/chhongzh/go-textualize/reactive"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// work_decorator.go is a Go port of textual/_work_decorator.py.
//
// Python's `@work` decorator wraps a method so that calling it creates and
// starts a Worker. Go has no decorators, so the equivalent is Work (and the
// reusable WorkDecorator), which calls the method through a Worker created
// with DOMNode.RunWorker.

const (
	workDefaultGroup = "default"
	workNoneRepr     = "None"
	workTrueRepr     = "True"
	workFalseRepr    = "False"
)

// WorkerDeclarationError is an error in the declaration of a worker method
// (Python's WorkerDeclarationError).
type WorkerDeclarationError struct {
	Message string
}

// NewWorkerDeclarationError creates a WorkerDeclarationError.
func NewWorkerDeclarationError(message string) *WorkerDeclarationError {
	return &WorkerDeclarationError{Message: message}
}

// Error implements the error interface.
func (e *WorkerDeclarationError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// WorkConfig holds the keyword arguments of the work decorator (Python's work
// parameters).
type WorkConfig struct {
	// Name is a short string to identify the worker (in logs and debugging).
	Name string
	// Group is a short string to identify a group of workers.
	Group string
	// ExitOnError exits the app if the worker raises an error; set false to
	// suppress exceptions.
	ExitOnError bool
	// Exclusive cancels all workers in the same group.
	Exclusive bool
	// Description is a readable description of the worker for debugging.
	// When nil, a representation of the method and its arguments is used.
	Description *string
	// Thread marks the method as a thread worker.
	Thread bool
}

// WorkOption configures Work and WorkDecorator.
type WorkOption func(*WorkConfig)

// WithWorkName sets the worker name.
func WithWorkName(name string) WorkOption {
	return func(config *WorkConfig) { config.Name = name }
}

// WithWorkGroup sets the worker group.
func WithWorkGroup(group string) WorkOption {
	return func(config *WorkConfig) { config.Group = group }
}

// WithWorkExitOnError sets whether the app exits if the worker raises an
// error.
func WithWorkExitOnError(exitOnError bool) WorkOption {
	return func(config *WorkConfig) { config.ExitOnError = exitOnError }
}

// WithWorkExclusive sets whether to cancel all workers in the same group.
func WithWorkExclusive(exclusive bool) WorkOption {
	return func(config *WorkConfig) { config.Exclusive = exclusive }
}

// WithWorkDescription sets the worker description.
func WithWorkDescription(description string) WorkOption {
	return func(config *WorkConfig) { config.Description = &description }
}

// WithWorkThread marks the method as a thread worker.
func WithWorkThread(thread bool) WorkOption {
	return func(config *WorkConfig) { config.Thread = thread }
}

// DefaultWorkConfig returns the defaults of Python's work decorator: name "",
// group "default", exit_on_error true, exclusive false, description nil,
// thread false.
func DefaultWorkConfig() WorkConfig {
	return WorkConfig{Group: workDefaultGroup, ExitOnError: true}
}

// IsAsyncWorkerMethod reports whether method is "async" in the sense of
// Python's iscoroutinefunction: it is an Awaitable/ResultAwaitable, or a
// function whose return type implements Awaitable or ResultAwaitable.
func IsAsyncWorkerMethod(method any) bool {
	if method == nil {
		return false
	}
	if _, ok := method.(txreactive.Awaitable); ok {
		return true
	}
	if _, ok := method.(ResultAwaitable); ok {
		return true
	}
	value := reflect.ValueOf(method)
	if value.Kind() != reflect.Func {
		return false
	}
	awaitableType := reflect.TypeOf((*txreactive.Awaitable)(nil)).Elem()
	resultAwaitableType := reflect.TypeOf((*ResultAwaitable)(nil)).Elem()
	funcType := value.Type()
	for index := 0; index < funcType.NumOut(); index++ {
		outType := funcType.Out(index)
		if outType.Implements(awaitableType) || outType.Implements(resultAwaitableType) {
			return true
		}
	}
	return false
}

// validateWorkMethod enforces Python's rule that non-async methods must be
// marked as thread workers.
func validateWorkMethod(method any, config WorkConfig) error {
	if !config.Thread && !IsAsyncWorkerMethod(method) {
		return NewWorkerDeclarationError(
			"Can not create a worker from a non-async function unless `thread=True` is set on the work decorator.",
		)
	}
	return nil
}

// workMethodName returns the name of a worker method.
func workMethodName(method any) string {
	if name := workerFuncName(method); name != "" {
		return name
	}
	if method == nil {
		return ""
	}
	value := reflect.ValueOf(method)
	if value.Kind() == reflect.Func {
		return value.Type().String()
	}
	return reflect.TypeOf(method).String()
}

// workArgRepr approximates Python's repr for a worker argument.
func workArgRepr(arg any) string {
	switch value := arg.(type) {
	case nil:
		return workNoneRepr
	case string:
		return txpycompat.StrRepr(value)
	case bool:
		if value {
			return workTrueRepr
		}
		return workFalseRepr
	case []any:
		parts := make([]string, len(value))
		for index, item := range value {
			parts[index] = workArgRepr(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return fmt.Sprintf("%v", arg)
}

// workDescription builds the default worker description, mirroring Python's
// f"{method.__name__}({', '.join(tokens)})".
func workDescription(method any, args []any) (description string) {
	defer func() {
		if recover() != nil {
			description = "<worker>"
		}
	}()
	tokens := make([]string, len(args))
	for index, arg := range args {
		tokens[index] = workArgRepr(arg)
	}
	return fmt.Sprintf("%s(%s)", workMethodName(method), strings.Join(tokens, ", "))
}

// Work runs method through a worker created on node (Python's decorated
// function produced by @work).
//
// node is a DOMNode (or a wrapper embedding one). method is a function,
// method value, or method expression; args are its arguments (the receiver is
// prepended automatically for method expressions). Non-async methods require
// WithWorkThread(true), otherwise a *WorkerDeclarationError is returned.
func Work(node any, method any, args []any, options ...WorkOption) (*Worker, error) {
	config := DefaultWorkConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if err := validateWorkMethod(method, config); err != nil {
		return nil, err
	}
	dom := domNodeOf(node)
	if dom == nil {
		return nil, txtexterrors.NewDOMError("work decorator requires a DOMNode")
	}

	var description string
	if config.Description != nil {
		description = *config.Description
	} else {
		description = workDescription(method, args)
	}
	name := config.Name
	if name == "" {
		name = workMethodName(method)
	}

	work, err := buildWorkCallable(node, method, args)
	if err != nil {
		return nil, err
	}

	worker, runErr := dom.RunWorker(
		work,
		WithRunWorkerName(name),
		WithRunWorkerGroup(config.Group),
		WithRunWorkerDescription(description),
		WithRunWorkerExitOnError(config.ExitOnError),
		WithRunWorkerExclusive(config.Exclusive),
		WithRunWorkerThread(config.Thread),
	)
	if runErr != nil {
		return nil, runErr
	}
	return worker, nil
}

// WorkDecorator validates method once and returns a callable equivalent to
// Python's decorated function, which may be reused for many workers.
func WorkDecorator(method any, options ...WorkOption) (func(node any, args ...any) (*Worker, error), error) {
	config := DefaultWorkConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if err := validateWorkMethod(method, config); err != nil {
		return nil, err
	}
	return func(node any, args ...any) (*Worker, error) {
		workerOptions := make([]WorkOption, 0, len(options))
		workerOptions = append(workerOptions, options...)
		return Work(node, method, args, workerOptions...)
	}, nil
}

// buildWorkCallable wraps method and args in a zero-argument callable that
// invokes the method when the worker runs.
func buildWorkCallable(node any, method any, args []any) (any, error) {
	if method == nil {
		return nil, NewWorkerDeclarationError("worker method must not be nil")
	}
	if awaitable, ok := method.(txreactive.Awaitable); ok {
		return awaitable, nil
	}
	if awaitable, ok := method.(ResultAwaitable); ok {
		return awaitable, nil
	}
	value := reflect.ValueOf(method)
	if value.Kind() != reflect.Func {
		return nil, fmt.Errorf("worker method %v is not callable", method)
	}
	funcType := value.Type()
	contextType := reflect.TypeOf((*context.Context)(nil)).Elem()
	if funcType.NumIn() == 1 && len(args) == 0 && funcType.In(0).Implements(contextType) {
		// Pass the worker's context through to the method.
		return func(ctx context.Context) (any, error) {
			return workInvoke(value, []reflect.Value{reflect.ValueOf(ctx)})
		}, nil
	}
	if _, err := workPrepareArgs(node, funcType, args); err != nil {
		return nil, err
	}
	return func() (any, error) {
		values, err := workPrepareArgs(node, funcType, args)
		if err != nil {
			return nil, err
		}
		return workInvoke(value, values)
	}, nil
}

// workShouldPrependNode reports whether node should be prepended to args as
// the receiver of an unbound method expression.
func workShouldPrependNode(node any, funcType reflect.Type, args []any) bool {
	numIn := funcType.NumIn()
	if len(args)+1 != numIn || numIn < 1 {
		return false
	}
	firstType := funcType.In(0)
	nodeValue := reflect.ValueOf(node)
	if !nodeValue.IsValid() || (!nodeValue.Type().AssignableTo(firstType) && !nodeValue.Type().ConvertibleTo(firstType)) {
		return false
	}
	// Only prepend if the remaining args fit and the first arg doesn't
	// itself look like the receiver.
	if len(args) > 0 && args[0] != nil {
		firstArgType := reflect.TypeOf(args[0])
		if firstArgType.AssignableTo(firstType) && numIn > 1 && firstArgType.AssignableTo(funcType.In(1)) {
			return false
		}
	}
	return true
}

// workPrepareArgs prepares reflected arguments, prepending node when the
// method is an unbound method expression.
func workPrepareArgs(node any, funcType reflect.Type, args []any) ([]reflect.Value, error) {
	if funcType.IsVariadic() {
		return nil, fmt.Errorf("variadic worker methods are not supported")
	}
	numIn := funcType.NumIn()
	prependNode := workShouldPrependNode(node, funcType, args)
	if prependNode {
		numIn--
	}
	if len(args) != numIn {
		return nil, fmt.Errorf(
			"worker method expects %d arguments, got %d",
			numIn, len(args),
		)
	}
	values := make([]reflect.Value, 0, len(args)+1)
	paramOffset := 0
	if prependNode {
		nodeValue := reflect.ValueOf(node)
		firstType := funcType.In(0)
		if !nodeValue.Type().AssignableTo(firstType) {
			nodeValue = nodeValue.Convert(firstType)
		}
		values = append(values, nodeValue)
		paramOffset = 1
	}
	for index, arg := range args {
		paramType := funcType.In(index + paramOffset)
		converted, err := workConvertArg(arg, paramType)
		if err != nil {
			return nil, err
		}
		values = append(values, converted)
	}
	return values, nil
}

// workConvertArg converts an argument to the expected parameter type.
func workConvertArg(arg any, paramType reflect.Type) (reflect.Value, error) {
	if arg == nil {
		return reflect.Zero(paramType), nil
	}
	if value, ok := arg.(reflect.Value); ok {
		arg = value.Interface()
	}
	value := reflect.ValueOf(arg)
	if value.Type().AssignableTo(paramType) {
		return value, nil
	}
	if value.Type().ConvertibleTo(paramType) {
		return value.Convert(paramType), nil
	}
	return reflect.Value{}, fmt.Errorf("cannot use %T as %s", arg, paramType)
}

// workInvoke calls the reflected method and normalizes its results.
func workInvoke(method reflect.Value, args []reflect.Value) (any, error) {
	outputs := method.Call(args)
	switch len(outputs) {
	case 0:
		return nil, nil //nolint:nilnil // mirrors Python returning None for a value-less result.
	case 1:
		output := outputs[0]
		if !output.IsValid() {
			return nil, nil //nolint:nilnil // mirrors Python returning None for a value-less result.
		}
		errorType := reflect.TypeOf((*error)(nil)).Elem()
		if output.Type().Implements(errorType) {
			if output.IsNil() {
				return nil, nil //nolint:nilnil // mirrors Python returning None for a nil error.
			}
			err, ok := output.Interface().(error)
			if !ok {
				return nil, fmt.Errorf("worker method returned %T, which does not implement error", output.Interface())
			}
			return nil, err
		}
		if output.Kind() == reflect.Interface && output.IsNil() {
			return nil, nil //nolint:nilnil // mirrors Python returning None for a nil result.
		}
		return output.Interface(), nil
	case 2:
		errorType := reflect.TypeOf((*error)(nil)).Elem()
		if !outputs[1].Type().Implements(errorType) {
			return []any{outputs[0].Interface(), outputs[1].Interface()}, nil
		}
		var err error
		if !outputs[1].IsNil() {
			if asserted, ok := outputs[1].Interface().(error); ok {
				err = asserted
			}
		}
		if outputs[0].Kind() == reflect.Interface && outputs[0].IsNil() {
			return nil, err
		}
		if !outputs[0].IsValid() {
			return nil, err
		}
		return outputs[0].Interface(), err
	default:
		values := make([]any, len(outputs))
		for index, output := range outputs {
			values[index] = output.Interface()
		}
		return values, nil
	}
}

// errorsIsWorkerDeclarationError reports whether err is a
// WorkerDeclarationError.
func errorsIsWorkerDeclarationError(err error) bool {
	var declarationError *WorkerDeclarationError
	return errors.As(err, &declarationError)
}

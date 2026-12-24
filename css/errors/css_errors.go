package csserrors

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// This file is a faithful Go port of textual/css/errors.py.
//
// Python exceptions are represented as error types implementing the standard
// `error` interface. The Python exception hierarchy (for example
// UnresolvedVariableError(TokenError), StyleValueError(ValueError)) is
// reflected through the type names and, where Go supports it, embedded types
// and Unwrap methods.

import "fmt"

// DeclarationError is raised when there is an error parsing a CSS declaration
// (Python's DeclarationError).
//
// Token is the CSS tokenizer token that caused the error (Python's `token`
// attribute, a Token NamedTuple); it is untyped here so that this file does not
// depend on the tokenizer port. Message is either a string or a rich help text
// renderable such as *HelpText (Python's `str | HelpText`); Error returns the
// equivalent of Python's str(message).
type DeclarationError struct {
	Name    string
	Token   any
	Message any
}

// NewDeclarationError creates a DeclarationError.
func NewDeclarationError(name string, token any, message any) *DeclarationError {
	return &DeclarationError{Name: name, Token: token, Message: message}
}

// Error implements the error interface. As in Python, the error message is
// str(message), which for a plain string is the string itself and for a help
// text renderable is its summary.
func (e *DeclarationError) Error() string {
	return cssErrorMessageString(e.Message)
}

// cssErrorMessageString converts an error message value (a string or a
// renderable such as HelpText) to a string, like Python's str().
func cssErrorMessageString(message any) string {
	switch value := message.(type) {
	case nil:
		return "None"
	case string:
		return value
	case fmt.Stringer:
		return value.String()
	case error:
		return value.Error()
	default:
		return fmt.Sprint(value)
	}
}

// StyleTypeError is raised when the value of a style property has an
// unexpected type (Python's StyleTypeError, a subclass of TypeError).
type StyleTypeError struct {
	Message string
}

// NewStyleTypeError creates a StyleTypeError with the given message.
func NewStyleTypeError(message string) *StyleTypeError {
	return &StyleTypeError{Message: message}
}

// Error implements the error interface.
func (e *StyleTypeError) Error() string { return e.Message }

// UnresolvedVariableError is raised when a CSS variable reference cannot be
// resolved (Python's UnresolvedVariableError).
//
// In Python it subclasses TokenError, and it carries the same attributes as a
// TokenError: the location the CSS was read from, the code being parsed, the
// start and end (line, column) positions (1-indexed) and the error message.
// The tokenizer port defines TokenError separately; these fields mirror it so
// that the error can be created without importing that type.
type UnresolvedVariableError struct {
	ReadFrom txcsstypes.CSSLocation
	Code     string
	Start    [2]int
	End      [2]int
	Message  string
}

// NewUnresolvedVariableError creates an UnresolvedVariableError.
//
// As with Python's TokenError, when end is not supplied it defaults to start.
func NewUnresolvedVariableError(readFrom txcsstypes.CSSLocation, code string, start [2]int, message string, end ...[2]int) *UnresolvedVariableError {
	err := &UnresolvedVariableError{
		ReadFrom: readFrom,
		Code:     code,
		Start:    start,
		End:      start,
		Message:  message,
	}
	if len(end) > 0 {
		err.End = end[0]
	}
	return err
}

// Error implements the error interface.
func (e *UnresolvedVariableError) Error() string { return e.Message }

// StyleValueError is raised when the value of a style property is not valid
// (Python's StyleValueError, a subclass of ValueError).
//
// HelpText is optional help text to be rendered when this error is raised
// (Python's `help_text` keyword argument); it is nil when not supplied.
type StyleValueError struct {
	Message  string
	HelpText any
}

// NewStyleValueError creates a StyleValueError with the given message and
// optional help text (Python's `help_text` keyword-only argument).
func NewStyleValueError(message string, helpText ...any) *StyleValueError {
	err := &StyleValueError{Message: message}
	if len(helpText) > 0 {
		err.HelpText = helpText[0]
	}
	return err
}

// Error implements the error interface.
func (e *StyleValueError) Error() string { return e.Message }

// HasHelpText reports whether the error has help text attached.
func (e *StyleValueError) HasHelpText() bool { return e.HelpText != nil }

// StylesheetError is raised when a stylesheet cannot be read or parsed
// (Python's StylesheetError).
type StylesheetError struct {
	Message string
}

// NewStylesheetError creates a StylesheetError with the given message.
func NewStylesheetError(message string) *StylesheetError {
	return &StylesheetError{Message: message}
}

// Error implements the error interface.
func (e *StylesheetError) Error() string { return e.Message }

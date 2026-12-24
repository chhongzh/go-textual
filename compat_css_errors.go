package textual

// Compatibility facade for package csserrors.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
)

// DeclarationError is raised when there is an error parsing a CSS declaration
// (Python's DeclarationError).
//
// Token is the CSS tokenizer token that caused the error (Python's `token`
// attribute, a Token NamedTuple); it is untyped here so that this file does not
// depend on the tokenizer port. Message is either a string or a rich help text
// renderable such as *HelpText (Python's `str | HelpText`); Error returns the
// equivalent of Python's str(message).
type DeclarationError = txcsserrors.DeclarationError

// NewDeclarationError creates a DeclarationError.
var NewDeclarationError = txcsserrors.NewDeclarationError

// NewStyleTypeError creates a StyleTypeError with the given message.
var NewStyleTypeError = txcsserrors.NewStyleTypeError

// NewStyleValueError creates a StyleValueError with the given message and
// optional help text (Python's `help_text` keyword-only argument).
var NewStyleValueError = txcsserrors.NewStyleValueError

// NewStylesheetError creates a StylesheetError with the given message.
var NewStylesheetError = txcsserrors.NewStylesheetError

// NewUnresolvedVariableError creates an UnresolvedVariableError.
//
// As with Python's TokenError, when end is not supplied it defaults to start.
var NewUnresolvedVariableError = txcsserrors.NewUnresolvedVariableError

// StyleTypeError is raised when the value of a style property has an
// unexpected type (Python's StyleTypeError, a subclass of TypeError).
type StyleTypeError = txcsserrors.StyleTypeError

// StyleValueError is raised when the value of a style property is not valid
// (Python's StyleValueError, a subclass of ValueError).
//
// HelpText is optional help text to be rendered when this error is raised
// (Python's `help_text` keyword argument); it is nil when not supplied.
type StyleValueError = txcsserrors.StyleValueError

// StylesheetError is raised when a stylesheet cannot be read or parsed
// (Python's StylesheetError).
type StylesheetError = txcsserrors.StylesheetError

// UnresolvedVariableError is raised when a CSS variable reference cannot be
// resolved (Python's UnresolvedVariableError).
//
// In Python it subclasses TokenError, and it carries the same attributes as a
// TokenError: the location the CSS was read from, the code being parsed, the
// start and end (line, column) positions (1-indexed) and the error message.
// The tokenizer port defines TokenError separately; these fields mirror it so
// that the error can be created without importing that type.
type UnresolvedVariableError = txcsserrors.UnresolvedVariableError

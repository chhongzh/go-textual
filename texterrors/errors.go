package texterrors

// This file is a faithful Go port of textual/errors.py.
//
// Python exceptions become Go error types implementing the standard `error`
// interface. The Python exception hierarchy (every class here subclasses
// TextualError) is reflected by embedding TextualError in each derived type
// and providing an Unwrap method, so `errors.As(err, &textualErr)` matches a
// derived error as a *TextualError as well as its concrete type.
//
// Note: error types owned by other modules (ColorParseError, ScalarError,
// DeclarationError, StyleValueError, etc.) are declared in their own files
// and deliberately not duplicated here.

// TextualError is the base class for Textual errors.
type TextualError struct {
	// Message is the error message.
	Message string
}

// NewTextualError creates a TextualError. As in Python, the message is
// optional.
func NewTextualError(message ...string) *TextualError {
	return &TextualError{Message: firstErrorMessage(message)}
}

// firstErrorMessage returns the optional message argument, or "".
func firstErrorMessage(message []string) string {
	if len(message) == 0 {
		return ""
	}
	return message[0]
}

// Error implements the error interface.
func (e *TextualError) Error() string { return e.Message }

// NoWidget is returned when a specified widget was not found.
type NoWidget struct {
	TextualError
}

// NewNoWidget creates a NoWidget error.
func NewNoWidget(message ...string) *NoWidget {
	return &NoWidget{TextualError{Message: firstErrorMessage(message)}}
}

// Unwrap returns the embedded TextualError so errors.As can match it.
func (e *NoWidget) Unwrap() error { return &e.TextualError }

// RenderError is returned when an object could not be rendered.
type RenderError struct {
	TextualError
}

// NewRenderError creates a RenderError.
func NewRenderError(message ...string) *RenderError {
	return &RenderError{TextualError{Message: firstErrorMessage(message)}}
}

// Unwrap returns the embedded TextualError so errors.As can match it.
func (e *RenderError) Unwrap() error { return &e.TextualError }

// DuplicateKeyHandlers is returned when there is more than one handler for a
// single key press.
//
// For example, if the handlers key_ctrl_i and key_tab were defined on the same
// widget, then this error would be raised.
type DuplicateKeyHandlers struct {
	TextualError
}

// NewDuplicateKeyHandlers creates a DuplicateKeyHandlers error.
func NewDuplicateKeyHandlers(message ...string) *DuplicateKeyHandlers {
	return &DuplicateKeyHandlers{TextualError{Message: firstErrorMessage(message)}}
}

// Unwrap returns the embedded TextualError so errors.As can match it.
func (e *DuplicateKeyHandlers) Unwrap() error { return &e.TextualError }

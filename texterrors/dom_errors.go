package texterrors

// dom_errors.go holds the DOM error hierarchy (Python's textual.dom DOMError
// and its subclasses). It lives here so that packages below the root textual
// package (for example reactive) can construct and test against these errors
// without importing textual.

// DOMError is the base error class for errors relating to the DOM (Python's
// DOMError).
type DOMError struct {
	Message string
}

// NewDOMError creates a DOMError.
func NewDOMError(message string) *DOMError { return &DOMError{Message: message} }

// Error implements the error interface.
func (e *DOMError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// NoScreen is raised when a node has no associated screen (Python's
// NoScreen).
type NoScreen struct {
	DOMError
}

// NewNoScreen creates a NoScreen error.
func NewNoScreen(message ...string) *NoScreen {
	text := "node has no screen"
	if len(message) > 0 {
		text = message[0]
	}
	return &NoScreen{DOMError: DOMError{Message: text}}
}

// Unwrap exposes the embedded DOMError.
func (e *NoScreen) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.DOMError
}

// DOMValueError represents Python's ValueError raised by DOM methods.
type DOMValueError struct {
	Message string
}

// NewDOMValueError creates a DOMValueError.
func NewDOMValueError(message string) *DOMValueError { return &DOMValueError{Message: message} }

// Error implements the error interface.
func (e *DOMValueError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DOMAttributeError represents Python's AttributeError raised by DOM methods.
type DOMAttributeError struct {
	Message string
}

// NewDOMAttributeError creates a DOMAttributeError.
func NewDOMAttributeError(message string) *DOMAttributeError {
	return &DOMAttributeError{Message: message}
}

// Error implements the error interface.
func (e *DOMAttributeError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DOMTypeError represents Python's TypeError raised by DOM methods.
type DOMTypeError struct {
	Message string
}

// NewDOMTypeError creates a DOMTypeError.
func NewDOMTypeError(message string) *DOMTypeError { return &DOMTypeError{Message: message} }

// Error implements the error interface.
func (e *DOMTypeError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DOMKeyError represents Python's KeyError raised by DOM methods.
type DOMKeyError struct {
	Message string
}

// NewDOMKeyError creates a DOMKeyError.
func NewDOMKeyError(message string) *DOMKeyError { return &DOMKeyError{Message: message} }

// Error implements the error interface.
func (e *DOMKeyError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

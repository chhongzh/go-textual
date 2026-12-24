package textual

// Compatibility facade for the DOM error hierarchy moved to package texterrors.

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

type DOMError = txtexterrors.DOMError

var NewDOMError = txtexterrors.NewDOMError

type NoScreen = txtexterrors.NoScreen

var NewNoScreen = txtexterrors.NewNoScreen

type DOMValueError = txtexterrors.DOMValueError

var NewDOMValueError = txtexterrors.NewDOMValueError

type DOMAttributeError = txtexterrors.DOMAttributeError

var NewDOMAttributeError = txtexterrors.NewDOMAttributeError

type DOMTypeError = txtexterrors.DOMTypeError

var NewDOMTypeError = txtexterrors.NewDOMTypeError

type DOMKeyError = txtexterrors.DOMKeyError

var NewDOMKeyError = txtexterrors.NewDOMKeyError

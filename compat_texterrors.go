package textual

// Compatibility facade for package texterrors.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// DuplicateKeyHandlers is returned when there is more than one handler for a
// single key press.
//
// For example, if the handlers key_ctrl_i and key_tab were defined on the same
// widget, then this error would be raised.
type DuplicateKeyHandlers = txtexterrors.DuplicateKeyHandlers

// NewDuplicateKeyHandlers creates a DuplicateKeyHandlers error.
var NewDuplicateKeyHandlers = txtexterrors.NewDuplicateKeyHandlers

// NewNoWidget creates a NoWidget error.
var NewNoWidget = txtexterrors.NewNoWidget

// NewRenderError creates a RenderError.
var NewRenderError = txtexterrors.NewRenderError

// NewTextualError creates a TextualError. As in Python, the message is
// optional.
var NewTextualError = txtexterrors.NewTextualError

// NoWidget is returned when a specified widget was not found.
type NoWidget = txtexterrors.NoWidget

// RenderError is returned when an object could not be rendered.
type RenderError = txtexterrors.RenderError

// TextualError is the base class for Textual errors.
//
//nolint:revive // re-exports the established TextualError name from package texterrors
type TextualError = txtexterrors.TextualError

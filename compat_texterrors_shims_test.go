package textual

// Test-only compatibility shims for unexported names moved to package texterrors.

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

var appErrorRenderable = txtexterrors.AppErrorRenderable

var appFilterTrace = txtexterrors.AppFilterTrace

var appFrameSuppressed = txtexterrors.AppFrameSuppressed

var textualPanicError = txtexterrors.TextualPanicError

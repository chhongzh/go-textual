package textual

// Test-only compatibility shims for unexported names moved to package validation.

import (
	txvalidation "github.com/chhongzh/go-textualize/validation"
)

var stringPtr = txvalidation.StringPtr

var validationCheckBracketedHost = txvalidation.ValidationCheckBracketedHost

var validationCheckBracketedNetloc = txvalidation.ValidationCheckBracketedNetloc

var validationDigitValue = txvalidation.ValidationDigitValue

var validationFormatFloat = txvalidation.ValidationFormatFloat

var validationFormatNumber = txvalidation.ValidationFormatNumber

var validationNumberAsFloat = txvalidation.ValidationNumberAsFloat

var validationPythonFloat = txvalidation.ValidationPythonFloat

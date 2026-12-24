package textual

// Test-only compatibility shims for unexported names moved to package cssscalar.

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

var scalarBigIntToInt = txcssscalar.ScalarBigIntToInt

var scalarDigitValue = txcssscalar.ScalarDigitValue

var scalarFormatFloat = txcssscalar.ScalarFormatFloat

var scalarFormatInt = txcssscalar.ScalarFormatInt

var scalarIsInteger = txcssscalar.ScalarIsInteger

var scalarPyReprString = txcssscalar.ScalarPyReprString

var scalarRoundHalfEven = txcssscalar.ScalarRoundHalfEven

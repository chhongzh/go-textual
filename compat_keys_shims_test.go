package textual

// Test-only compatibility shims for unexported names moved to package keys.

import (
	txkeys "github.com/chhongzh/go-textualize/keys"
)

var algorithmicUnicodeName = txkeys.AlgorithmicUnicodeName

var asciiUpper = txkeys.AsciiUpper

var isAlnum = txkeys.IsAlnum

var isPrintableString = txkeys.IsPrintableString

var unicodeAlgorithmicRanges = txkeys.UnicodeAlgorithmicRanges

var unicodeLookup = txkeys.UnicodeLookup

var unicodeName = txkeys.UnicodeName

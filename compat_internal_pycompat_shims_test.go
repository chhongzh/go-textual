package textual

// Test-only compatibility shims for unexported names moved to package pycompat.

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

var cachedPropertyNOTFOUND = txpycompat.CachedPropertyNOTFOUND

var loopPyMod = txpycompat.LoopPyMod

var pyPadNumber = txpycompat.PyPadNumber

var pyStrftime = txpycompat.PyStrftime

var slugCaseFold = txpycompat.SlugCaseFold

var slugQuote = txpycompat.SlugQuote

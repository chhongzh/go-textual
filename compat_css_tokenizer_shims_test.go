package textual

// Test-only compatibility shims for unexported names moved to package csstokenizer.

import (
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

var cssFriendlyList = txcsstokenizer.CssFriendlyList

var cssGetSuggestion = txcsstokenizer.CssGetSuggestion

var cssRuneIndexToByte = txcsstokenizer.CssRuneIndexToByte

var cssSortedKeys = txcsstokenizer.CssSortedKeys

var cssSplitLines = txcsstokenizer.CssSplitLines

var defaultTCSSState = txcsstokenizer.DefaultTCSSState

var expectStyleToken = txcsstokenizer.ExpectStyleToken

var newSliceTokenStream = txcsstokenizer.NewSliceTokenStream

var newTCSSTokenStream = txcsstokenizer.NewTCSSTokenStream

var tcssStateMap = txcsstokenizer.TcssStateMap

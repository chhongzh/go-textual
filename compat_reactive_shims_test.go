package textual

// Test-only compatibility shims for unexported names moved to package reactive.

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

var funcValueID = txreactive.FuncValueID

func reactiveCastValue[T any](value any) (T, bool) {
	return txreactive.ReactiveCastValue[T](value)
}

var reactiveTruthy = txreactive.ReactiveTruthy

var sameWatcherCallback = txreactive.SameWatcherCallback

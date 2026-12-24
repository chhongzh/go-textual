package textual

// Compatibility facade for package sleep.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txsleep "github.com/chhongzh/go-textualize/sleep"
)

// CheckSleeps profiles how accurately the runtime sleeps (Python's
// check_sleeps). It is a diagnostic helper retained for parity.
var CheckSleeps = txsleep.CheckSleeps

// NewSleeper creates and starts a Sleeper.
var NewSleeper = txsleep.NewSleeper

// Sleeper sleeps in a dedicated background goroutine (Python's Sleeper).
type Sleeper = txsleep.Sleeper

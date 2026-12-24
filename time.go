package textual

// This file is a faithful Go port of textual/_time.py.
//
// Python defines a platform-specific `sleep` and a monotonic clock function
// (`perf_counter` on Windows, `monotonic` elsewhere) exposed as `get_time`.
// Go's time package already provides a high-resolution monotonic clock on all
// platforms, so `GetTime` returns seconds elapsed on Go's monotonic clock
// since package initialisation.
//
// The Python non-Windows `sleep` subtracts 0.5 milliseconds from the requested
// duration (to compensate for asyncio overhead) and does not sleep at all for
// durations that would become non-positive. That compensation is kept here
// for behavioural parity.
//
// On Windows Python uses textual._win_sleep (a 15ms-resolution waitable
// timer). Go's runtime timers are already high resolution, so no separate
// implementation is needed.

import (
	"context"
	"fmt"
	"runtime"
	"time"
)

// timeOSWindows is the runtime.GOOS value for Windows hosts.
const timeOSWindows = "windows"

// Windows reports whether the program is running on Windows (Python's
// WINDOWS constant).
const Windows = runtime.GOOS == timeOSWindows

// timeOrigin is the origin of Go's monotonic clock readings.
var timeOrigin = time.Now()

// monotonicSeconds returns the value of a monotonic clock in seconds.
func monotonicSeconds() float64 {
	return time.Since(timeOrigin).Seconds()
}

// Time gets the current wall clock (monotonic) time, in fractional seconds.
//
// This is the equivalent of Python's `textual._time.time`. Like Python's
// module-level name it is a package variable so that tests may replace it.
var Time = monotonicSeconds

// GetTime gets the current wall clock (monotonic) time.
//
// Returns the value (in fractional seconds) of a monotonic clock, i.e. a
// clock that cannot go backwards.
var GetTime = Time

// Sleep pauses the current goroutine for a given number of seconds.
//
// This is the synchronous Go counterpart of Python's `await sleep(secs)`.
func Sleep(secs float64) {
	_ = SleepContext(context.Background(), secs)
}

// SleepContext pauses the current goroutine for a given number of seconds,
// returning early with ctx.Err() if the context is cancelled first.
//
// Because Go has no coroutines, cancellation is expressed with a
// context.Context rather than asyncio task cancellation.
func SleepContext(ctx context.Context, secs float64) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("sleep context: %w", err)
	}
	// From practical experiments, Python's asyncio.sleep sleeps for at least
	// half a millisecond too much; reduce the sleep to compensate and do not
	// sleep at all for less than half a millisecond.
	sleepFor := secs - 0.0005
	if sleepFor <= 0 {
		return nil
	}
	duration := time.Duration(sleepFor * float64(time.Second))
	if duration <= 0 {
		return nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("sleep context: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

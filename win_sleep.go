package textual

// win_sleep.go is a Go port of textual/_win_sleep.py.
//
// Python's _win_sleep provides a high-resolution, cancellable sleep on Windows
// built on CreateWaitableTimerExW with CREATE_WAITABLE_TIMER_HIGH_RESOLUTION.
// Go's runtime timers are already high resolution on Windows (and every other
// platform), so this port uses a context-cancellable timer with the same
// timing adjustments as the Python implementation:
//
//   - 1 millisecond is subtracted from the requested duration to account for
//     overhead;
//   - durations shorter than 0.5 milliseconds do not sleep at all.
//
// The cancellation mechanism in Python is an event handle set when the
// asyncio task is cancelled; in Go it is context.Context cancellation.

import (
	"context"
	"time"
)

// Constants mirroring the Win32 values used by textual/_win_sleep.py.
const (
	// WinInfinite mirrors INFINITE (0xFFFFFFFF).
	WinInfinite = 0xFFFFFFFF
	// WinWaitFailed mirrors WAIT_FAILED (0xFFFFFFFF).
	WinWaitFailed = 0xFFFFFFFF
	// CreateWaitableTimerHighResolution mirrors
	// CREATE_WAITABLE_TIMER_HIGH_RESOLUTION (0x00000002).
	CreateWaitableTimerHighResolution = 0x00000002
	// TimerAllAccess mirrors TIMER_ALL_ACCESS (0x1F0003).
	TimerAllAccess = 0x1F0003
)

// WinSleep is a replacement sleep for Windows (Python's _win_sleep.sleep).
//
// Note that unlike time.Sleep this may sleep for slightly less than the
// specified time. This is generally not an issue for Textual's use case.
func WinSleep(secs float64) error {
	return WinSleepContext(context.Background(), secs)
}

// WinSleepContext is WinSleep with cancellation: it returns ctx.Err() if the
// context is cancelled before the sleep completes (mirroring Python's
// asyncio.CancelledError handling in the cancel event).
func WinSleepContext(ctx context.Context, secs float64) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err //nolint:wrapcheck // returns ctx.Err() directly like Python's cancellation error
	}
	// Subtract a millisecond to account for overhead.
	sleepFor := secs - 0.001
	if sleepFor < 0 {
		sleepFor = 0
	}
	if sleepFor < 0.0005 {
		// Less than 0.5ms and its not worth doing the sleep.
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
		return ctx.Err() //nolint:wrapcheck // returns ctx.Err() directly like Python's cancellation error
	case <-timer.C:
		return nil
	}
}

// TimeSleepCoro is a wrapper around a standard sleep matching the signature
// of WinSleep (Python's time_sleep_coro, the fallback used when the Windows
// timer API is unavailable).
func TimeSleepCoro(secs float64) error {
	return WinSleepContext(context.Background(), secs)
}

// NoSleepCoro does nothing for when no sleep is needed (Python's
// no_sleep_coro).
func NoSleepCoro() error { return nil }

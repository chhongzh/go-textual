package textual

// profile.go is a Go port of textual/_profile.py.
//
// Python's timer is a context manager which logs the elapsed time when it is
// at least the given threshold. Go has no context managers for timing, so
// ProfileTimer is started with NewProfileTimer and reports when Stop is
// called.

import (
	"fmt"
	"os"
	"sync"
	"time"
)

var (
	profileLogMu   sync.Mutex
	profileLogHook func(string)
)

// SetProfileLogHook installs a hook which receives the messages logged by
// ProfileTimer (the Go equivalent of replacing textual.log). Passing nil
// restores the default behaviour of appending to the TEXTUAL_LOG file when
// configured.
func SetProfileLogHook(hook func(string)) {
	profileLogMu.Lock()
	profileLogHook = hook
	profileLogMu.Unlock()
}

// profileLog writes a log message, via the hook if installed or to the
// configured log file otherwise.
func profileLog(message string) {
	profileLogMu.Lock()
	hook := profileLogHook
	profileLogMu.Unlock()
	if hook != nil {
		hook(message)
		return
	}
	if LogFile == nil || *LogFile == "" {
		return
	}
	file, err := os.OpenFile(*LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = fmt.Fprintln(file, message)
}

// ProfileTimer times a block of code and logs the elapsed time when it is at
// least the threshold (Python's timer context manager).
type ProfileTimer struct {
	// Subject is the text shown in the log.
	Subject string
	// Threshold is the time in seconds after which the log is written.
	Threshold float64

	start time.Time
}

// NewProfileTimer starts a timer (Python's `with timer(subject, threshold)`).
//
// subject defaults to "time" and threshold to 0 when omitted.
func NewProfileTimer(subject ...string) *ProfileTimer {
	name := "time"
	if len(subject) > 0 {
		name = subject[0]
	}
	return &ProfileTimer{Subject: name, start: time.Now()}
}

// WithThreshold sets the threshold (in seconds) and returns the timer, for
// chaining: NewProfileTimer("render").WithThreshold(0.1).
func (t *ProfileTimer) WithThreshold(threshold float64) *ProfileTimer {
	t.Threshold = threshold
	return t
}

// Stop stops the timer, logs the elapsed time if it is at least the threshold,
// and returns the elapsed time in seconds.
func (t *ProfileTimer) Stop() float64 {
	elapsed := time.Since(t.start).Seconds()
	if elapsed >= t.Threshold {
		elapsedMS := elapsed * 1000
		profileLog(fmt.Sprintf("%s elapsed %.4fms", t.Subject, elapsedMS))
	}
	return elapsed
}

// TimeProfile runs fn and logs its elapsed time like Python's timer context
// manager. It returns the elapsed time in seconds.
func TimeProfile(subject string, threshold float64, fn func()) float64 {
	timer := NewProfileTimer(subject)
	timer.Threshold = threshold
	fn()
	return timer.Stop()
}

package sleep

// sleep.go is a Go port of textual/_sleep.py.
//
// Python's Sleeper runs a background thread which sleeps for the requested
// duration and then resolves an asyncio Future. Go's runtime has native
// timers, so the Go Sleeper performs the sleep in a background goroutine
// which signals a channel when the sleep completes; Sleep blocks until the
// sleep completes (the Go equivalent of awaiting the future).

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// Sleeper sleeps in a dedicated background goroutine (Python's Sleeper).
type Sleeper struct {
	mu        sync.Mutex
	sleepTime float64
	request   chan struct{}
	done      chan struct{}
	exit      chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup
}

// NewSleeper creates and starts a Sleeper.
func NewSleeper() *Sleeper {
	sleeper := &Sleeper{
		request: make(chan struct{}),
		done:    make(chan struct{}),
		exit:    make(chan struct{}),
	}
	sleeper.wg.Add(1)
	go sleeper.run()
	return sleeper
}

// run is the background goroutine (Python's Sleeper.run).
func (s *Sleeper) run() {
	defer s.wg.Done()
	for {
		select {
		case <-s.exit:
			return
		case <-s.request:
		}
		select {
		case <-s.exit:
			return
		default:
		}
		s.mu.Lock()
		sleepTime := s.sleepTime
		s.mu.Unlock()
		if sleepTime > 0 {
			time.Sleep(time.Duration(sleepTime * float64(time.Second)))
		}
		s.done <- struct{}{}
	}
}

// Sleep sleeps for sleepTime seconds (Python's Sleeper.sleep). It blocks the
// calling goroutine until the background sleeper has finished sleeping.
func (s *Sleeper) Sleep(sleepTime float64) {
	s.mu.Lock()
	s.sleepTime = sleepTime
	s.mu.Unlock()
	s.request <- struct{}{}
	<-s.done
}

// SleepContext sleeps for sleepTime seconds, returning early with ctx.Err() if
// ctx is cancelled first.
func (s *Sleeper) SleepContext(ctx context.Context, sleepTime float64) error {
	done := make(chan struct{})
	go func() {
		s.Sleep(sleepTime)
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("sleep cancelled: %w", err)
		}
		return nil
	}
}

// Close stops the sleeper's background goroutine (Python's _exit flag).
func (s *Sleeper) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() { close(s.exit) })
	s.wg.Wait()
}

// CheckSleeps profiles how accurately the runtime sleeps (Python's
// check_sleeps). It is a diagnostic helper retained for parity.
func CheckSleeps(w io.Writer) error {
	sleeper := NewSleeper()
	defer sleeper.Close()

	profileSleep := func(sleepFor float64) float64 {
		start := time.Now()
		for time.Since(start).Seconds() < sleepFor {
			time.Sleep(0)
		}
		return time.Since(start).Seconds()
	}

	for t := 15; t < 120; t += 5 {
		sleepTime := 1.0 / float64(t)
		elapsed := profileSleep(sleepTime)
		difference := (elapsed / sleepTime * 100) - 100
		if _, err := fmt.Fprintf(w, "sleep=%.01fms clock=%.01fms diff=%.02f%%\n",
			sleepTime*1000, elapsed*1000, difference); err != nil {
			return fmt.Errorf("write sleep profile: %w", err)
		}
	}
	return nil
}

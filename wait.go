package textual

// This file is a faithful Go port of textual/_wait.py.

import (
	"context"
	"fmt"
	"runtime/metrics"
	"time"
)

// SLEEP_GRANULARITY: the minimum time to wait between CPU-time samples.
const (
	// SleepGranularity is the granularity (in seconds) of the sleeps used by
	// WaitForIdle (Python's SLEEP_GRANULARITY).
	SleepGranularity float64 = 1.0 / 50.0
	// SleepIdle is the CPU-time threshold below which the process is
	// considered idle (Python's SLEEP_IDLE).
	SleepIdle float64 = SleepGranularity / 20.0
)

// waitForIdleConfig collects the keyword arguments accepted by WaitForIdle.
type waitForIdleConfig struct {
	minSleep float64
	maxSleep float64
}

// WaitForIdleOption configures WaitForIdle.
type WaitForIdleOption func(*waitForIdleConfig)

// WithMinSleep sets the minimum time to wait, in seconds (default
// SleepGranularity).
func WithMinSleep(seconds float64) WaitForIdleOption {
	return func(config *waitForIdleConfig) { config.minSleep = seconds }
}

// WithMaxSleep sets the maximum time to wait, in seconds (default 1).
func WithMaxSleep(seconds float64) WaitForIdleOption {
	return func(config *waitForIdleConfig) { config.maxSleep = seconds }
}

// waitProcessTimeSamples are the runtime metrics summed to approximate
// Python's time.process_time() (user + GC + scavenge CPU time of the process).
var waitProcessTimeNames = [...]string{
	"/cpu/classes/user:cpu-seconds",
	"/cpu/classes/gc/total:cpu-seconds",
	"/cpu/classes/scavenge/total:cpu-seconds",
}

// processTimeSeconds approximates Python's time.process_time(): the CPU time
// consumed by this process (in seconds). Go's standard library has no
// cross-platform process CPU clock, so the runtime's own /cpu/classes metrics
// are used; these advance while the process is doing work and stay flat while
// it sleeps, which is exactly what WaitForIdle needs.
func processTimeSeconds() float64 {
	var samples [len(waitProcessTimeNames)]metrics.Sample
	for index, name := range waitProcessTimeNames {
		samples[index].Name = name
	}
	metrics.Read(samples[:])
	total := 0.0
	for _, sample := range samples {
		if sample.Value.Kind() == metrics.KindFloat64 {
			total += sample.Value.Float64()
		}
	}
	return total
}

// waitForIdleSleep sleeps for the given number of seconds, returning early if
// the context is cancelled. Unlike SleepContext it does not subtract the
// asyncio overhead compensation (Python's _wait imports asyncio.sleep
// directly).
// cancelledError returns the context cancellation error wrapped so callers can
// match it with errors.Is, or nil when the context is still live.
func cancelledError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}

func waitForIdleSleep(ctx context.Context, seconds float64) error {
	if seconds <= 0 {
		return cancelledError(ctx)
	}
	timer := time.NewTimer(time.Duration(seconds * float64(time.Second)))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return cancelledError(ctx)
	case <-timer.C:
		return nil
	}
}

// WaitForIdle waits until the process isn't working very hard.
//
// This compares wall clock time with process (CPU) time. If the process time
// is not advancing at the same rate as wall clock time it means the process
// is idle (i.e. sleeping or waiting for input). When the process is idle it
// suggests that input has been processed and the state is predictable enough
// to test.
//
// Options mirror Python's keyword arguments: WithMinSleep (min_sleep) and
// WithMaxSleep (max_sleep). The context allows the wait to be cancelled.
func WaitForIdle(ctx context.Context, opts ...WaitForIdleOption) error {
	if ctx == nil {
		ctx = context.Background()
	}
	config := waitForIdleConfig{minSleep: SleepGranularity, maxSleep: 1}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	if err := cancelledError(ctx); err != nil {
		return err
	}
	startTime := monotonicSeconds()
	for {
		cpuTime := processTimeSeconds()
		// Sleep for a predetermined amount of time.
		if err := waitForIdleSleep(ctx, SleepGranularity); err != nil {
			return err
		}
		// Calculate the wall clock elapsed time and the process elapsed time.
		cpuElapsed := processTimeSeconds() - cpuTime
		elapsedTime := monotonicSeconds() - startTime

		// If we have slept the maximum, we can break.
		if elapsedTime >= config.maxSleep {
			break
		}

		// If we have slept at least the minimum and the cpu elapsed is
		// significantly less than wall clock, then we can assume the process
		// has finished working for now.
		if elapsedTime > config.minSleep && cpuElapsed < SleepIdle {
			break
		}
		if err := cancelledError(ctx); err != nil {
			return err
		}
	}
	return nil
}

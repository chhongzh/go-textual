package textual

import (
	"fmt"
	"math"
	"strconv"

	txcolor "github.com/chhongzh/go-textualize/color"
)

// This file is a faithful Go port of textual/eta.py.

// ETA calculates speed and estimates time to arrival.
type ETA struct {
	// EstimationPeriod is the period in seconds used to calculate speed.
	EstimationPeriod float64
	// MaxExtrapolate is the maximum number of seconds used to estimate
	// progress after the last sample (Python's max_extrapolate attribute,
	// initialized from the extrapolate_period argument).
	MaxExtrapolate float64

	samples  [][2]float64
	addCount int
}

// ETAOption configures an ETA created by NewETA.
type ETAOption func(*ETA)

// WithEstimationPeriod sets the period in seconds used to calculate speed
// (default 60).
func WithEstimationPeriod(seconds float64) ETAOption {
	return func(e *ETA) { e.EstimationPeriod = seconds }
}

// WithExtrapolatePeriod sets the maximum number of seconds used to estimate
// progress after the last sample (default 30).
func WithExtrapolatePeriod(seconds float64) ETAOption {
	return func(e *ETA) { e.MaxExtrapolate = seconds }
}

// NewETA creates an ETA. By default it samples over a 60 second estimation
// period and extrapolates for at most 30 seconds.
func NewETA(opts ...ETAOption) *ETA {
	eta := &ETA{
		EstimationPeriod: 60,
		MaxExtrapolate:   30,
		samples:          [][2]float64{{0.0, 0.0}},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(eta)
		}
	}
	return eta
}

// etaNoneLiteral is the Python None literal used in the ETA repr.
const etaNoneLiteral = "None"

// String returns the rich repr of the ETA.
func (e *ETA) String() string {
	speedText := etaNoneLiteral
	if speed, ok := e.Speed(); ok {
		speedText = txcolor.ColorPyFloatStr(speed)
	}
	etaText := etaNoneLiteral
	if eta, ok := e.GetETA(GetTime()); ok {
		etaText = strconv.Itoa(eta)
	}
	return fmt.Sprintf("<ETA speed=%s eta=%s>", speedText, etaText)
}

// FirstSample returns the first sample as (time, progress).
//
// It panics if there are no samples (mirroring the Python assertion after
// Reset).
func (e *ETA) FirstSample() (float64, float64) {
	if len(e.samples) == 0 {
		panic("Assumes samples not empty")
	}
	sample := e.samples[0]
	return sample[0], sample[1]
}

// LastSample returns the last sample as (time, progress).
//
// It panics if there are no samples (mirroring the Python assertion after
// Reset).
func (e *ETA) LastSample() (float64, float64) {
	if len(e.samples) == 0 {
		panic("Assumes samples not empty")
	}
	sample := e.samples[len(e.samples)-1]
	return sample[0], sample[1]
}

// HasSamples reports whether the ETA currently holds any samples.
func (e *ETA) HasSamples() bool { return len(e.samples) > 0 }

// SampleCount returns the number of stored samples.
func (e *ETA) SampleCount() int { return len(e.samples) }

// Reset starts ETA calculations from the current time. In the Python
// implementation this deletes all samples; the next sample appended becomes
// the only one.
func (e *ETA) Reset() {
	e.samples = nil
}

// AddSample adds a new sample.
//
// time is the time when the sample occurred and progress is the progress
// ratio (0 is start, 1 is complete). If progress goes backwards the
// calculations are reset first.
func (e *ETA) AddSample(sampleTime float64, progress float64) {
	if len(e.samples) > 0 {
		if _, lastProgress := e.LastSample(); lastProgress > progress {
			// If progress goes backwards, we need to reset calculations.
			e.Reset()
		}
	}
	e.samples = append(e.samples, [2]float64{sampleTime, progress})
	e.addCount++
	if e.addCount%100 == 0 {
		// Prune periodically so we don't accumulate vast amounts of samples.
		e.prune()
	}
}

// prune removes old samples outside the estimation period.
func (e *ETA) prune() {
	if len(e.samples) <= 10 {
		// Keep at least 10 samples.
		return
	}
	pruneTime := e.samples[len(e.samples)-1][0] - e.EstimationPeriod
	index := bisectLeftSamples(e.samples, pruneTime, 0)
	e.samples = e.samples[index:]
}

// bisectLeftSamples is bisect.bisect_left on a list of (time, progress)
// tuples for the key (sampleTime, progress).
func bisectLeftSamples(samples [][2]float64, sampleTime float64, progress float64) int {
	lo, hi := 0, len(samples)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		sample := samples[mid]
		if sample[0] < sampleTime || (sample[0] == sampleTime && sample[1] < progress) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// getProgressAt gets the progress at a specific time, linearly interpolating
// between samples (Python's _get_progress_at).
func (e *ETA) getProgressAt(sampleTime float64) (float64, float64) {
	index := bisectLeftSamples(e.samples, sampleTime, 0)
	if index >= len(e.samples) {
		return e.LastSample()
	}
	if index == 0 {
		return e.FirstSample()
	}
	// Linearly interpolate progress between two samples.
	time1, progress1 := e.samples[index-1][0], e.samples[index-1][1]
	time2, progress2 := e.samples[index][0], e.samples[index][1]
	if time2 == time1 {
		// Python raises ZeroDivisionError here.
		panic("float division by zero")
	}
	factor := (sampleTime - time1) / (time2 - time1)
	intermediateProgress := progress1 + (progress2-progress1)*factor
	return sampleTime, intermediateProgress
}

// Speed returns the current speed and whether it could be calculated (Python
// returns None when it couldn't be calculated).
func (e *ETA) Speed() (float64, bool) {
	if len(e.samples) < 2 {
		// Need at least 2 samples to calculate speed.
		return 0, false
	}
	recentSampleTime, progress2 := e.LastSample()
	progressStartTime, progress1 := e.getProgressAt(recentSampleTime - e.EstimationPeriod)
	if recentSampleTime-progressStartTime < 1 {
		// Require at least a second span to calculate speed.
		return 0, false
	}
	timeDelta := recentSampleTime - progressStartTime
	distance := progress2 - progress1
	speed := 0.0
	if timeDelta != 0 {
		speed = distance / timeDelta
	}
	return speed, true
}

// GetETA returns the estimated seconds until completion and whether an
// estimate could be made (Python returns None when no estimate can be made).
func (e *ETA) GetETA(at float64) (int, bool) {
	speed, ok := e.Speed()
	if !ok || speed == 0 {
		// Not enough samples to guess (or no progress).
		return 0, false
	}
	recentTime, recentProgress := e.LastSample()
	remaining := 1.0 - recentProgress
	if remaining <= 0 {
		// Complete.
		return 0, true
	}
	// The bar is not complete, so we will extrapolate progress. This will
	// give us a countdown, even with no samples.
	timeSinceSample := at - recentTime
	// Python's min(self.max_extrapolate, time_since_sample).
	if !(timeSinceSample < e.MaxExtrapolate) {
		timeSinceSample = e.MaxExtrapolate
	}
	extrapolateProgress := speed * timeSinceSample
	// We don't want to extrapolate all the way to 0, as that would
	// erroneously suggest it is finished. Python's max(1.0, ...).
	eta := (remaining - extrapolateProgress) / speed
	if !(eta > 1.0) {
		eta = 1.0
	}
	return int(math.Ceil(eta)), true
}

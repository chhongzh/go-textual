package textual

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// This file is a faithful Go port of textual/clock.py.

// Clock is an object to get relative time.
//
// The Time method returns the time in seconds since the Clock was created or
// reset.
type Clock struct {
	getTime   func() float64
	startTime float64
}

// NewClock creates a clock.
//
// An optional getTime function may be supplied to get time in seconds; it
// defaults to Go's monotonic clock (Python's time.monotonic).
func NewClock(getTime ...func() float64) *Clock {
	getter := monotonicSeconds
	if len(getTime) > 0 && getTime[0] != nil {
		getter = getTime[0]
	}
	clock := &Clock{getTime: getter}
	clock.startTime = getter()
	return clock
}

// Clone clones the Clock with an independent time.
func (c *Clock) Clone() *Clock {
	return NewClock(c.getTime)
}

// Reset resets the clock.
func (c *Clock) Reset() {
	c.startTime = c.getTime()
}

// Time returns the time since creation or reset (Python's `time` property).
func (c *Clock) Time() float64 {
	return c.getTime() - c.startTime
}

// String returns the rich repr of the clock.
func (c *Clock) String() string {
	return "<Clock " + txcolor.ColorPyFloatStr(c.Time()) + ">"
}

// MockClock is a mock clock object where the time may be explicitly set.
type MockClock struct {
	Clock
	current float64
}

// NewMockClock constructs a mock clock with the given initial time (default
// 0.0).
func NewMockClock(t ...float64) *MockClock {
	initial := 0.0
	if len(t) > 0 {
		initial = t[0]
	}
	clock := &MockClock{current: initial}
	clock.Clock = *NewClock(func() float64 { return clock.current })
	return clock
}

// Clone clones the mocked clock (clone will return the same time as the
// original).
//
// As in the Python implementation, the clone shares the original clock's
// get-time function: it therefore reports the original's current time, and
// SetTime on the clone only changes the clone's stored time.
func (m *MockClock) Clone() *MockClock {
	clock := NewMockClock(m.current)
	clock.getTime = m.getTime
	clock.current = m.current
	return clock
}

// Reset is a null-op because it doesn't make sense to reset a mocked clock.
func (m *MockClock) Reset() {}

// SetTime sets the time for the clock.
func (m *MockClock) SetTime(t float64) {
	m.current = t
}

// Time returns the current mocked time (Python's `time` property).
func (m *MockClock) Time() float64 {
	return m.getTime()
}

// String returns the rich repr of the mock clock.
func (m *MockClock) String() string {
	return "<MockClock " + txcolor.ColorPyFloatStr(m.Time()) + ">"
}

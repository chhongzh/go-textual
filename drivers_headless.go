package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// drivers_headless.go is a Go port of textual/drivers/headless_driver.py.

import "os"

// HeadlessDriver is a do-nothing driver for testing (Python's HeadlessDriver).
type HeadlessDriver struct {
	BaseDriver
}

// NewHeadlessDriver creates a HeadlessDriver for app.
func NewHeadlessDriver(app *App, options ...DriverOption) *HeadlessDriver {
	return &HeadlessDriver{BaseDriver: *NewDriver(app, options...)}
}

// IsHeadless reports whether the driver is running in 'headless' mode.
func (d *HeadlessDriver) IsHeadless() bool { return true }

// getTerminalSize returns the driver size, or the detected terminal size
// (Python's HeadlessDriver._get_terminal_size).
func (d *HeadlessDriver) getTerminalSize() txgeom.Size {
	if size := d.Size(); size != nil {
		return *size
	}
	size := detectTerminalSize(stdioFD(os.Stdout))
	if size.Width == 0 {
		size.Width = 80
	}
	if size.Height == 0 {
		size.Height = 25
	}
	return size
}

// GetTerminalSize returns the terminal size used by the headless driver.
func (d *HeadlessDriver) GetTerminalSize() txgeom.Size { return d.getTerminalSize() }

// Write writes data to the output device. Nothing is written in headless mode.
func (d *HeadlessDriver) Write(data string) {}

// StartApplicationMode starts application mode: sends the first Resize event.
func (d *HeadlessDriver) StartApplicationMode() {
	size := d.getTerminalSize()
	event := NewResize(size, size, nil, nil)
	d.SendMessage(event)
}

// DisableInput disables further input.
func (d *HeadlessDriver) DisableInput() {}

// StopApplicationMode stops application mode, restoring state.
func (d *HeadlessDriver) StopApplicationMode() {}

var _ DriverInterface = (*HeadlessDriver)(nil)

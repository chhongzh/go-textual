//go:build windows

package textual

import (
	txwriterthread "github.com/chhongzh/go-textualize/internal/writerthread"
)

// drivers_windows.go is a Go port of textual/drivers/windows_driver.py.

import "os"

// WindowsDriver powers display and input for Windows (Python's WindowsDriver).
type WindowsDriver struct {
	BaseDriver

	file           *os.File
	exitEvent      *driverEvent
	eventThread    *Win32EventMonitor
	restoreConsole func()
	writerThread   *txwriterthread.WriterThread
}

// NewWindowsDriver creates a WindowsDriver for app.
func NewWindowsDriver(app *App, options ...DriverOption) *WindowsDriver {
	return &WindowsDriver{
		BaseDriver: *NewDriver(app, options...),
		file:       os.Stdout,
		exitEvent:  newDriverEvent(),
	}
}

func init() {
	platformDriverFactory = func(app *App, options ...DriverOption) DriverInterface {
		return NewWindowsDriver(app, options...)
	}
}

// CanSuspend reports whether this driver can be suspended.
func (d *WindowsDriver) CanSuspend() bool { return true }

// Write writes data to the output device.
func (d *WindowsDriver) Write(data string) {
	if d.writerThread == nil {
		return
	}
	d.writerThread.Write(data)
}

func (d *WindowsDriver) enableMouseSupport() {
	if !d.Mouse() {
		return
	}
	writeMouseSupport(d.Write, true)
	d.Flush()
}

func (d *WindowsDriver) disableMouseSupport() {
	if !d.Mouse() {
		return
	}
	writeMouseSupport(d.Write, false)
	d.Flush()
}

func (d *WindowsDriver) enableBracketedPaste() {
	d.Write("\x1b[?2004h")
}

func (d *WindowsDriver) disableBracketedPaste() {
	d.Write("\x1b[?2004l")
}

// StartApplicationMode starts application mode.
func (d *WindowsDriver) StartApplicationMode() {
	d.restoreConsole = Win32EnableApplicationMode()

	d.writerThread = txwriterthread.NewWriterThread(d.file)
	d.writerThread.Start()

	d.Write("\x1b[?1049h") // Enable alt screen
	d.enableMouseSupport()
	d.Write("\x1b[?25l")   // Hide cursor
	d.Write("\033[?1004h") // Enable FocusIn/FocusOut.
	d.Write("\x1b[>1u")    // https://sw.kovidgoyal.net/kitty/keyboard-protocol/
	d.Flush()
	d.enableBracketedPaste()

	d.eventThread = NewWin32EventMonitor(d.app, d.exitEvent, d.ProcessMessage)
	d.eventThread.Start()
}

// DisableInput disables further input.
func (d *WindowsDriver) DisableInput() {
	if d.exitEvent == nil || d.exitEvent.IsSet() {
		return
	}
	d.disableMouseSupport()
	d.exitEvent.Set()
	if d.eventThread != nil {
		d.eventThread.Join()
		d.eventThread = nil
	}
	d.exitEvent.Clear()
}

// StopApplicationMode stops application mode, restoring state.
func (d *WindowsDriver) StopApplicationMode() {
	d.disableBracketedPaste()
	d.DisableInput()

	// Disable the Kitty keyboard protocol. This must be done before leaving
	// the alt screen. https://sw.kovidgoyal.net/kitty/keyboard-protocol/
	d.Write("\x1b[<u")

	// Disable alt screen, show cursor
	d.Write("\x1b[?1049l" + "\x1b[?25h")
	d.Write("\033[?1004l") // Disable FocusIn/FocusOut.
	d.Flush()
}

// Close performs cleanup.
func (d *WindowsDriver) Close() {
	if d.writerThread != nil {
		d.writerThread.Stop()
	}
	if d.restoreConsole != nil {
		d.restoreConsole()
	}
}

var _ DriverInterface = (*WindowsDriver)(nil)

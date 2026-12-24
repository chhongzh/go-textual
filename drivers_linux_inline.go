package textual

import (
	"os"
	"strings"
	"sync"

	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// drivers_linux_inline.go is a Go port of
// textual/drivers/linux_inline_driver.py.
//
// LinuxInlineDriver renders the app inline (under the prompt) rather than in
// the alternate screen. The file is platform neutral so that it compiles on
// every platform; raw mode and resize notifications are supplied by the
// platform hooks in drivers.go (and degrade gracefully when unsupported).

// LinuxInlineDriver renders the application inline (Python's
// LinuxInlineDriver).
type LinuxInlineDriver struct {
	BaseDriver

	file     *os.File
	fileno   int
	inputTTY bool

	attrsBefore *driverTermiosAttrs
	exitEvent   *driverEvent

	mu            sync.Mutex
	inputReader   *fileInputReader
	keyThreadDone chan struct{}
	stopResize    func()
}

// NewLinuxInlineDriver creates a LinuxInlineDriver for app.
func NewLinuxInlineDriver(app *App, options ...DriverOption) *LinuxInlineDriver {
	driver := &LinuxInlineDriver{
		BaseDriver: *NewDriver(app, options...),
		file:       os.Stderr,
		fileno:     int(os.Stdin.Fd()),
		exitEvent:  newDriverEvent(),
	}
	driver.inputTTY = platformIsTerminal(driver.fileno)
	return driver
}

// IsInline reports whether the driver is inline (not full-screen).
func (d *LinuxInlineDriver) IsInline() bool { return true }

func (d *LinuxInlineDriver) enableBracketedPaste() {
	d.Write("\x1b[?2004h")
}

func (d *LinuxInlineDriver) disableBracketedPaste() {
	d.Write("\x1b[?2004l")
}

// getTerminalSize detects the terminal size.
func (d *LinuxInlineDriver) getTerminalSize() txgeom.Size {
	return driverTerminalSize(d.fileno)
}

// GetTerminalSize returns the detected terminal size.
func (d *LinuxInlineDriver) GetTerminalSize() txgeom.Size { return d.getTerminalSize() }

func (d *LinuxInlineDriver) enableMouseSupport() {
	if !d.Mouse() {
		return
	}
	writeMouseSupport(d.Write, true)
	d.Flush()
}

func (d *LinuxInlineDriver) disableMouseSupport() {
	if !d.Mouse() {
		return
	}
	writeMouseSupport(d.Write, false)
	d.Flush()
}

// Write writes data directly to the output file.
func (d *LinuxInlineDriver) Write(data string) {
	if d.file == nil {
		return
	}
	_, _ = d.file.Write([]byte(data))
}

// Flush flushes any buffered data.
func (d *LinuxInlineDriver) Flush() {
	if d.file != nil {
		_ = d.file.Sync()
	}
}

// startInputThread starts the input goroutine.
func (d *LinuxInlineDriver) startInputThread() {
	reader := newFileInputReader(os.Stdin, 0.1, true)
	d.mu.Lock()
	d.inputReader = reader
	done := make(chan struct{})
	d.keyThreadDone = done
	d.mu.Unlock()
	go func() {
		defer close(done)
		d.RunInputThread(reader)
	}()
}

// joinInputThread waits for the input goroutine to finish.
func (d *LinuxInlineDriver) joinInputThread() {
	d.mu.Lock()
	done := d.keyThreadDone
	d.mu.Unlock()
	if done != nil {
		<-done
	}
}

// RunInputThread waits for input and dispatches events (Python's
// LinuxInlineDriver.run_input_thread).
func (d *LinuxInlineDriver) RunInputThread(reader InputReader) {
	parser := NewXTermParser(d.Debug())
	var decoder utf8IncrementalDecoder
	handleEvent := func(event any) {
		item, ok := event.(MessageItem)
		if !ok {
			return
		}
		if cursor, isCursor := item.(*CursorPosition); isCursor {
			d.SetCursorOrigin(&txgeom.Offset{X: cursor.X, Y: cursor.Y})
			return
		}
		d.ProcessMessage(item)
	}
	for chunk := range reader.Chunks() {
		if len(chunk) > 0 {
			text := decoder.decode(chunk, false)
			if text != "" {
				events, err := parser.Feed(text)
				if err == nil {
					for _, event := range events {
						handleEvent(event)
					}
				}
			}
		}
		for _, event := range parser.Tick() {
			handleEvent(event)
		}
		if d.exitEvent.IsSet() {
			break
		}
	}
	_, _ = parser.Feed("")
}

// sendSizeEvent posts a Resize event, optionally clearing the screen
// (Python's LinuxInlineDriver.start_application_mode.send_size_event).
func (d *LinuxInlineDriver) sendSizeEvent(clearScreen bool) {
	if clearScreen {
		d.Write("\x1b[2J")
	}
	if d.app == nil {
		return
	}
	size := d.getTerminalSize()
	d.app.PostMessage(NewResize(size, size, nil, nil))
}

// StartApplicationMode starts application mode (Python's
// LinuxInlineDriver.start_application_mode).
func (d *LinuxInlineDriver) StartApplicationMode() {
	d.stopResize = platformInstallResizeHandler(func() {
		d.sendSizeEvent(true)
	})

	d.Write("\x1b[?25l")   // Hide cursor
	d.Write("\033[?1004h") // Enable FocusIn/FocusOut.
	d.Write("\x1b[>1u")    // https://sw.kovidgoyal.net/kitty/keyboard-protocol/
	d.Flush()

	d.enableMouseSupport()
	padding := 1
	if d.app != nil {
		padding = d.app.InlinePadding()
	}
	if padding > 0 {
		d.Write(strings.Repeat("\n", padding))
	}
	d.Flush()

	if attrs, err := platformGetTermios(d.fileno); err == nil {
		d.attrsBefore = attrs
	} else {
		d.attrsBefore = nil
	}
	if newAttr, err := platformGetTermios(d.fileno); err == nil {
		platformPatchTermios(newAttr)
		_ = platformSetTermios(d.fileno, newAttr)
	}

	d.startInputThread()
	d.sendSizeEvent(false)
	d.requestTerminalSyncModeSupport()
	d.enableBracketedPaste()
}

// requestTerminalSyncModeSupport writes an escape sequence to query terminal
// support for the sync protocol.
func (d *LinuxInlineDriver) requestTerminalSyncModeSupport() {
	if os.Getenv("TERM_PROGRAM") != "Apple_Terminal" {
		d.Write("\033[?2026$p")
		d.Flush()
	}
}

// DisableInput disables further input.
func (d *LinuxInlineDriver) DisableInput() {
	if d.exitEvent.IsSet() {
		return
	}
	if d.stopResize != nil {
		d.stopResize()
		d.stopResize = nil
	}
	d.disableMouseSupport()
	d.exitEvent.Set()
	d.mu.Lock()
	reader := d.inputReader
	d.mu.Unlock()
	if reader != nil {
		reader.Close()
	}
	d.joinInputThread()
	d.exitEvent.Clear()
	platformTCFlushInput(d.fileno)
}

// StopApplicationMode stops application mode, restoring state.
func (d *LinuxInlineDriver) StopApplicationMode() {
	d.disableBracketedPaste()
	d.DisableInput()
	d.Write("\x1b[<u") // Disable kitty protocol
	d.Write("\x1b[J")

	if d.attrsBefore != nil {
		_ = platformSetTermios(d.fileno, d.attrsBefore)
		d.Write("\x1b[?25h")   // Show cursor
		d.Write("\033[?1004l") // Disable FocusIn/FocusOut.
	}
	d.Flush()
}

var _ DriverInterface = (*LinuxInlineDriver)(nil)

package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// drivers.go contains shared helpers for the terminal drivers ported from
// textual/drivers/*.py: terminal size detection, the kitty keyboard protocol
// flags, and the platform hooks used by the platform neutral drivers
// (LinuxInlineDriver, WebDriver) so that they compile on every platform.

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Kitty keyboard protocol progressive enhancement flags
// (https://sw.kovidgoyal.net/kitty/keyboard-protocol/#progressive-enhancement).
const (
	KittyDisambiguateEscapeCodes = 0b00000001
	KittyReportEventTypes        = 0b00000010
	KittyReportAlternateKeys     = 0b00000100
	KittyReportAllKeys           = 0b00001000
	KittyReportAssociatedText    = 0b00010000
)

// driverTermiosAttrs holds an opaque snapshot of terminal attributes.
type driverTermiosAttrs struct {
	raw any
}

// Platform hooks. The defaults are no-ops; platform specific files replace
// them from their init functions.
var (
	// platformTerminalSize queries the size of the terminal attached to fd.
	platformTerminalSize = func(fd int) (width, height int, ok bool) { return 0, 0, false }
	// platformIsTerminal reports whether fd refers to a terminal.
	platformIsTerminal = func(fd int) bool { return false }
	// platformGetTermios reads terminal attributes.
	platformGetTermios = func(fd int) (*driverTermiosAttrs, error) {
		return nil, driverErrorf("termios is not supported on %s", osName())
	}
	// platformSetTermios applies terminal attributes.
	platformSetTermios = func(fd int, attrs *driverTermiosAttrs) error {
		return driverErrorf("termios is not supported on %s", osName())
	}
	// platformPatchTermios patches attributes for raw (cbreak) input mode.
	platformPatchTermios = func(attrs *driverTermiosAttrs) {}
	// platformTCFlushInput discards pending terminal input.
	platformTCFlushInput = func(fd int) {}
	// platformInstallResizeHandler installs a terminal resize handler and
	// returns a function which removes it.
	platformInstallResizeHandler = func(handler func()) func() { return func() {} }
	// platformDriverFactory creates the default full-screen driver.
	platformDriverFactory DriverFactory
	// platformNewInputReader creates the platform input reader.
	platformNewInputReader = func(timeout float64) InputReader { return newStubInputReader() }
	// platformSuspendProcess suspends the process (SIGTSTP on Unix).
	platformSuspendProcess = func() {}
)

// osName returns the operating system name (runtime.GOOS).
func osName() string { return runtime.GOOS }

// driverEnvInt parses an environment variable as an integer (Python's int()).
func driverEnvInt(name string) (int, bool) {
	value, ok := os.LookupEnv(name)
	if !ok {
		return 0, false
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// detectTerminalSize mirrors Python's shutil.get_terminal_size(fallback=(80,
// 24)): the COLUMNS and LINES environment variables take priority, then the
// size of the terminal attached to fd, then the fallback.
func detectTerminalSize(fd int) txgeom.Size {
	const fallbackWidth, fallbackHeight = 80, 24
	columns, _ := driverEnvInt("COLUMNS")
	lines, _ := driverEnvInt("LINES")
	if columns <= 0 || lines <= 0 {
		width, height, ok := platformTerminalSize(fd)
		if !ok {
			width, height = fallbackWidth, fallbackHeight
		}
		if width == 0 {
			width = fallbackWidth
		}
		if height == 0 {
			height = fallbackHeight
		}
		if columns <= 0 {
			columns = width
		}
		if lines <= 0 {
			lines = height
		}
	}
	return txgeom.Size{Width: columns, Height: lines}
}

// driverTerminalSize is the _get_terminal_size implementation shared by the
// Linux and inline drivers: detect the terminal size, clamping zero values to
// 80x25.
func driverTerminalSize(fd int) txgeom.Size {
	size := detectTerminalSize(fd)
	if size.Width == 0 {
		size.Width = 80
	}
	if size.Height == 0 {
		size.Height = 25
	}
	return size
}

// driverSleep sleeps for the given number of seconds.
func driverSleep(seconds float64) {
	if seconds <= 0 {
		return
	}
	time.Sleep(time.Duration(seconds * float64(time.Second)))
}

// writeMouseSupport writes the sequences which enable or disable mouse
// reporting (Python's _enable_mouse_support / _disable_mouse_support).
func writeMouseSupport(write func(string), enable bool) {
	suffix := "h"
	if !enable {
		suffix = "l"
	}
	write("\x1b[?1000" + suffix) // SET_VT200_MOUSE
	write("\x1b[?1003" + suffix) // SET_ANY_EVENT_MOUSE
	write("\x1b[?1015" + suffix) // SET_VT200_HIGHLIGHT_MOUSE
	write("\x1b[?1006" + suffix) // SET_SGR_EXT_MODE_MOUSE
}

// driverWriter is the minimal file-like interface used by drivers that write
// to a terminal stream.
type driverWriter interface {
	Write(p []byte) (int, error)
}

// writeString writes text to w, ignoring errors (mirroring Python's
// file.write which raises on failure, but terminal writes are best-effort in
// the Go port).
func writeString(w driverWriter, text string) error {
	if w == nil {
		return nil
	}
	_, err := w.Write([]byte(text))
	return err
}

// stdioFD returns the file descriptor of a standard stream, or -1.
func stdioFD(file *os.File) int {
	if file == nil {
		return -1
	}
	return int(file.Fd())
}

// driverEvent is a small manual-reset event (the Go counterpart of
// threading.Event used by the drivers).
type driverEvent struct {
	mu  sync.Mutex
	set bool
	ch  chan struct{}
}

// newDriverEvent creates an unset driverEvent.
func newDriverEvent() *driverEvent {
	return &driverEvent{ch: make(chan struct{})}
}

// IsSet reports whether the event is set.
func (e *driverEvent) IsSet() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.set
}

// Set sets the event.
func (e *driverEvent) Set() {
	if e == nil {
		return
	}
	e.mu.Lock()
	if !e.set {
		e.set = true
		close(e.ch)
	}
	e.mu.Unlock()
}

// Clear resets the event.
func (e *driverEvent) Clear() {
	if e == nil {
		return
	}
	e.mu.Lock()
	if e.set {
		e.set = false
		e.ch = make(chan struct{})
	}
	e.mu.Unlock()
}

// Wait blocks until the event is set.
func (e *driverEvent) Wait() {
	if e == nil {
		return
	}
	e.mu.Lock()
	ch := e.ch
	e.mu.Unlock()
	<-ch
}

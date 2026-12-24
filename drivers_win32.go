//go:build windows

package textual

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// drivers_win32.go is a Go port of textual/drivers/win32.py.
//
// Python uses ctypes to call the Windows console API. The Go port uses the
// standard library's syscall package (kernel32.dll) and mirrors the same
// structures and functions.

// Console input modes.
const (
	Win32EnableEchoInput              = 0x0004
	Win32EnableExtendedFlags          = 0x0080
	Win32EnableInsertMode             = 0x0020
	Win32EnableLineInput              = 0x0002
	Win32EnableMouseInput             = 0x0010
	Win32EnableProcessedInput         = 0x0001
	Win32EnableQuickEditMode          = 0x0040
	Win32EnableWindowInput            = 0x0008
	Win32EnableVirtualTerminalInput   = 0x0200
	Win32EnableProcessedOutput        = 0x0001
	Win32EnableWrapAtEOLOutput        = 0x0002
	Win32EnableVirtualTerminalProcess = 0x0004
	Win32DisableNewlineAutoReturn     = 0x0008
	Win32EnableLVBGridWorldwide       = 0x0010
	Win32StdInputHandle               = 0xFFFFFFF6 // -10 as DWORD
	Win32StdOutputHandle              = 0xFFFFFFF5 // -11 as DWORD
	Win32WaitTimeout                  = 0x00000102
)

// Win32Coord is a console coordinate (COORD).
type Win32Coord struct {
	X int16
	Y int16
}

// Win32KeyEventRecord is a KEY_EVENT_RECORD.
type Win32KeyEventRecord struct {
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScan     uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

// Win32MouseEventRecord is a MOUSE_EVENT_RECORD.
type Win32MouseEventRecord struct {
	MousePosition   Win32Coord
	ButtonState     uint32
	ControlKeyState uint32
	EventFlags      uint32
}

// Win32InputRecord is an INPUT_RECORD. The union of event records is
// represented by the largest member (the 16 byte key event record); other
// records are read by reinterpreting the first bytes.
type Win32InputRecord struct {
	EventType uint16
	_         uint16
	Event     Win32KeyEventRecord
}

const (
	win32KeyEvent              = 0x0001
	win32WindowBufferSizeEvent = 0x0004
)

var (
	win32Kernel32 = syscall.NewLazyDLL("kernel32.dll")

	win32ProcGetStdHandle           = win32Kernel32.NewProc("GetStdHandle")
	win32ProcSetConsoleMode         = win32Kernel32.NewProc("SetConsoleMode")
	win32ProcGetConsoleMode         = win32Kernel32.NewProc("GetConsoleMode")
	win32ProcWaitForMultipleObjects = win32Kernel32.NewProc("WaitForMultipleObjects")
	win32ProcReadConsoleInputW      = win32Kernel32.NewProc("ReadConsoleInputW")
)

// Win32GetStdHandle calls GetStdHandle.
func Win32GetStdHandle(which uint32) uintptr {
	handle, _, _ := win32ProcGetStdHandle.Call(uintptr(which))
	return handle
}

// Win32SetConsoleMode calls SetConsoleMode for the console handle of file
// (Python's set_console_mode).
func Win32SetConsoleMode(file *os.File, mode uint32) bool {
	if file == nil {
		return false
	}
	result, _, _ := win32ProcSetConsoleMode.Call(file.Fd(), uintptr(mode))
	return result != 0
}

// Win32GetConsoleMode calls GetConsoleMode for the console handle of file
// (Python's get_console_mode).
func Win32GetConsoleMode(file *os.File) uint32 {
	if file == nil {
		return 0
	}
	var mode uint32
	_, _, _ = win32ProcGetConsoleMode.Call(file.Fd(), uintptr(unsafe.Pointer(&mode)))
	return mode
}

// Win32EnableApplicationMode enables virtual terminal processing on stdout and
// virtual terminal input on stdin, returning a function which restores the
// previous console modes (Python's enable_application_mode).
func Win32EnableApplicationMode() func() {
	terminalIn := os.Stdin
	terminalOut := os.Stdout
	currentIn := Win32GetConsoleMode(terminalIn)
	currentOut := Win32GetConsoleMode(terminalOut)
	restore := func() {
		Win32SetConsoleMode(terminalIn, currentIn)
		Win32SetConsoleMode(terminalOut, currentOut)
	}
	Win32SetConsoleMode(terminalOut, currentOut|Win32EnableVirtualTerminalProcess)
	Win32SetConsoleMode(terminalIn, Win32EnableVirtualTerminalInput)
	return restore
}

// Win32WaitForHandles waits for any of handles to become signaled (Python's
// wait_for_handles). It returns the ready handle and true, or 0 and false on
// timeout.
func Win32WaitForHandles(handles []uintptr, timeout int) (uintptr, bool) {
	if len(handles) == 0 {
		return 0, false
	}
	// The slice is non-empty, so indexing handles[0] is safe; G602 does not
	// track the guard across the pointer conversion.
	ptr := uintptr(unsafe.Pointer(&handles[0])) //nolint:gosec // G602 false positive: slice checked non-empty above
	if timeout < 0 {
		timeout = 0
	}
	result, _, _ := win32ProcWaitForMultipleObjects.Call(
		uintptr(len(handles)),
		ptr,
		0,                        // bWaitAll = FALSE
		uintptr(uint32(timeout)), //nolint:gosec // G115 negative timeouts are clamped to zero above
	)
	if result == Win32WaitTimeout {
		return 0, false
	}
	if int(result) >= len(handles) {
		return 0, false
	}
	return handles[result], true
}

// Win32ReadConsoleInput reads console input records from handle.
func Win32ReadConsoleInput(handle uintptr, records []Win32InputRecord) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}
	var readCount uint32
	result, _, err := win32ProcReadConsoleInputW.Call(
		handle,
		uintptr(unsafe.Pointer(&records[0])),
		uintptr(len(records)),
		uintptr(unsafe.Pointer(&readCount)),
	)
	if result == 0 {
		return 0, fmt.Errorf("ReadConsoleInputW: %w", err)
	}
	return int(readCount), nil
}

// windowBufferSize returns the size of a WINDOW_BUFFER_SIZE_EVENT record.
func (r *Win32InputRecord) windowBufferSize() (int, int) {
	coord := *(*Win32Coord)(unsafe.Pointer(&r.Event))
	return int(coord.X), int(coord.Y)
}

// Win32EventMonitor is a goroutine which sends key / window events to the
// Textual message loop (Python's win32.EventMonitor thread).
type Win32EventMonitor struct {
	app          *App
	exitEvent    *driverEvent
	processEvent func(MessageItem)

	startOnce sync.Once
	done      chan struct{}
}

// NewWin32EventMonitor creates an EventMonitor.
func NewWin32EventMonitor(app *App, exitEvent *driverEvent, processEvent func(MessageItem)) *Win32EventMonitor {
	return &Win32EventMonitor{
		app:          app,
		exitEvent:    exitEvent,
		processEvent: processEvent,
		done:         make(chan struct{}),
	}
}

// Start starts the event monitor goroutine.
func (m *Win32EventMonitor) Start() {
	m.startOnce.Do(func() { go m.run() })
}

// Join waits for the event monitor to finish.
func (m *Win32EventMonitor) Join() {
	if m == nil {
		return
	}
	<-m.done
}

// run is the event monitor loop.
func (m *Win32EventMonitor) run() {
	defer close(m.done)
	exitRequested := func() bool { return m.exitEvent != nil && m.exitEvent.IsSet() }
	parser := NewXTermParser(Debug)
	const maxEvents = 1024
	hIn := Win32GetStdHandle(Win32StdInputHandle)
	records := make([]Win32InputRecord, maxEvents)
	keys := make([]uint16, 0, maxEvents)

	for !exitRequested() {
		for _, event := range parser.Tick() {
			m.processEventItem(event)
		}
		if _, ready := Win32WaitForHandles([]uintptr{hIn}, 100); !ready {
			continue
		}
		readCount, err := Win32ReadConsoleInput(hIn, records)
		if err != nil {
			continue
		}
		keys = keys[:0]
		hasNewSize := false
		newWidth, newHeight := 0, 0
		for index := 0; index < readCount; index++ {
			record := &records[index]
			switch record.EventType {
			case win32KeyEvent:
				keyEvent := record.Event
				if keyEvent.KeyDown != 0 {
					if keyEvent.ControlKeyState != 0 && keyEvent.VirtualKeyCode == 0 {
						continue
					}
					keys = append(keys, keyEvent.UnicodeChar)
				}
			case win32WindowBufferSizeEvent:
				newWidth, newHeight = record.windowBufferSize()
				hasNewSize = true
			}
		}
		if len(keys) > 0 {
			// Convert UTF-16 code units to a string (Python decodes via
			// "utf-16" with surrogatepass).
			text := string(utf16.Decode(keys))
			events, feedErr := parser.Feed(text)
			if feedErr == nil {
				for _, event := range events {
					m.processEventItem(event)
				}
			}
		}
		if hasNewSize {
			m.OnSizeChange(newWidth, newHeight)
		}
	}
}

// processEventItem forwards an event to the process callback.
func (m *Win32EventMonitor) processEventItem(event any) {
	if item, ok := event.(MessageItem); ok && m.processEvent != nil {
		m.processEvent(item)
	}
}

// OnSizeChange is called when the terminal size changes (Python's
// EventMonitor.on_size_change).
func (m *Win32EventMonitor) OnSizeChange(width, height int) {
	if m.app == nil {
		return
	}
	size := txgeom.Size{Width: width, Height: height}
	m.app.PostMessage(NewResize(size, size, nil, nil))
}

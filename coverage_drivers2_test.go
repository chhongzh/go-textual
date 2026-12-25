//go:build windows

package textual

// coverage_drivers2_test.go covers the Windows driver and Win32 console
// helpers (drivers_windows.go and drivers_win32.go).

import (
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	txgeom "github.com/chhongzh/go-textualize/geometry"
)

func TestCoverageDriversWindowsDriverLifecycle(t *testing.T) {
	app := NewTextualApp()
	driver := NewWindowsDriver(app, WithDriverSize(80, 24), WithDriverMouse(true))
	if !driver.CanSuspend() {
		t.Error("WindowsDriver.CanSuspend = false")
	}
	if driver.App() != app {
		t.Error("WindowsDriver.App() != app")
	}
	if size := driver.Size(); size == nil || *size != (txgeom.Size{Width: 80, Height: 24}) {
		t.Errorf("WindowsDriver.Size() = %v, want 80x24", size)
	}
	if driver.file != os.Stdout {
		t.Errorf("default file = %v, want os.Stdout", driver.file)
	}

	outFile, err := os.CreateTemp(t.TempDir(), "win-driver-*")
	if err != nil {
		t.Fatal(err)
	}
	outPath := outFile.Name()
	driver.file = outFile

	// Before a writer thread exists, writes and escape helpers are no-ops.
	driver.Write("ignored")
	driver.enableMouseSupport()
	driver.disableMouseSupport()
	driver.enableBracketedPaste()
	driver.disableBracketedPaste()

	// DisableInput handles a nil exit event.
	savedExit := driver.exitEvent
	driver.exitEvent = nil
	driver.DisableInput()
	driver.exitEvent = savedExit

	// DisableInput with no event thread (eventThread nil branch).
	driver.DisableInput()

	// Full application mode lifecycle.
	driver.StartApplicationMode()
	if driver.writerThread == nil {
		t.Fatal("StartApplicationMode did not create a writer thread")
	}
	if driver.eventThread == nil {
		t.Fatal("StartApplicationMode did not create an event monitor")
	}
	if driver.restoreConsole == nil {
		t.Fatal("StartApplicationMode did not capture a console restore function")
	}

	// Helpers now write through the writer thread.
	driver.enableMouseSupport()
	driver.disableMouseSupport()
	driver.enableBracketedPaste()
	driver.disableBracketedPaste()

	// DisableInput stops and joins the event thread.
	driver.DisableInput()
	if driver.eventThread != nil {
		t.Error("DisableInput did not clear eventThread")
	}
	// A second DisableInput after the exit event was cleared exercises the
	// no-event-thread path.
	driver.DisableInput()
	// DisableInput returns immediately when the exit event is set.
	driver.exitEvent.Set()
	driver.DisableInput()
	driver.exitEvent.Clear()

	driver.StopApplicationMode()
	driver.Close()
	driver.Close()
	if err = outFile.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"\x1b[?1049h",
		"\x1b[?1000h",
		"\x1b[?1003h",
		"\x1b[?1015h",
		"\x1b[?1006h",
		"\x1b[?25l",
		"\033[?1004h",
		"\x1b[>1u",
		"\x1b[?2004h",
		"\x1b[?2004l",
		"\x1b[<u",
		"\x1b[?1049l",
		"\x1b[?25h",
		"\033[?1004l",
		"\x1b[?1000l",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("WindowsDriver output missing %q: %q", want, text)
		}
	}

	// Mouse-disabled driver and nil resources.
	driver2 := NewWindowsDriver(app, WithDriverMouse(false))
	driver2.enableMouseSupport()
	driver2.disableMouseSupport()
	driver2.enableBracketedPaste()
	driver2.disableBracketedPaste()
	driver2.StopApplicationMode()
	driver2.exitEvent.Set()
	driver2.DisableInput()
	driver2.exitEvent.Clear()
	driver2.Close()

	// The platform factory init hook creates WindowsDrivers.
	if platformDriverFactory == nil {
		t.Fatal("platformDriverFactory is nil")
	}
	factoryDriver := platformDriverFactory(app)
	if _, ok := factoryDriver.(*WindowsDriver); !ok {
		t.Errorf("platformDriverFactory returned %T, want *WindowsDriver", factoryDriver)
	}
	factoryDriver.Close()
}

func TestCoverageDriversWin32Helpers(t *testing.T) {
	// Constants.
	if Win32StdInputHandle != 0xFFFFFFF6 || Win32StdOutputHandle != 0xFFFFFFF5 {
		t.Error("std handle constants wrong")
	}
	if Win32WaitTimeout != 0x00000102 {
		t.Error("WAIT_TIMEOUT constant wrong")
	}

	// GetStdHandle and nil-file early returns.
	_ = Win32GetStdHandle(Win32StdInputHandle)
	_ = Win32GetStdHandle(Win32StdOutputHandle)
	if Win32SetConsoleMode(nil, 0) {
		t.Error("Win32SetConsoleMode(nil) = true")
	}
	if Win32GetConsoleMode(nil) != 0 {
		t.Error("Win32GetConsoleMode(nil) != 0")
	}
	tmp, err := os.CreateTemp(t.TempDir(), "win32-*")
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	_ = Win32SetConsoleMode(tmp, 0)
	_ = Win32GetConsoleMode(tmp)

	// Enable / restore application mode.
	restore := Win32EnableApplicationMode()
	if restore == nil {
		t.Fatal("Win32EnableApplicationMode returned nil")
	}
	restore()

	// WaitForHandles with no handles / invalid handles / pipe handles.
	if _, ready := Win32WaitForHandles(nil, 0); ready {
		t.Error("WaitForHandles(nil) = ready")
	}
	if _, ready := Win32WaitForHandles([]uintptr{}, 0); ready {
		t.Error("WaitForHandles(empty) = ready")
	}
	if _, ready := Win32WaitForHandles([]uintptr{0}, 0); ready {
		t.Error("WaitForHandles(invalid handle) = ready")
	}

	// WaitForHandles with a manual-reset event: timeout then signaled.
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	createEvent := kernel32.NewProc("CreateEventW")
	setEvent := kernel32.NewProc("SetEvent")
	closeHandle := kernel32.NewProc("CloseHandle")
	eventHandle, _, callErr := createEvent.Call(0, 1, 0, 0)
	if eventHandle == 0 {
		t.Fatalf("CreateEventW: %v", callErr)
	}
	defer closeHandle.Call(eventHandle)
	if _, ready := Win32WaitForHandles([]uintptr{eventHandle}, 0); ready {
		t.Error("WaitForHandles(non-signaled event) = ready")
	}
	if result, _, _ := setEvent.Call(eventHandle); result == 0 {
		t.Fatal("SetEvent failed")
	}
	gotHandle, ready := Win32WaitForHandles([]uintptr{eventHandle}, 100)
	if !ready || gotHandle != eventHandle {
		t.Errorf("WaitForHandles(signaled event) = %v, %v; want %v, true", gotHandle, ready, eventHandle)
	}

	// ReadConsoleInput: empty slice returns immediately.
	if count, err := Win32ReadConsoleInput(tmp.Fd(), nil); count != 0 || err != nil {
		t.Errorf("ReadConsoleInput(nil) = %d, %v", count, err)
	}
	// Non-console handle fails.
	records := make([]Win32InputRecord, 1)
	if count, _ := Win32ReadConsoleInput(tmp.Fd(), records); count != 0 {
		t.Errorf("ReadConsoleInput(non-console) count = %d, want 0", count)
	}

	// windowBufferSize reinterprets the event union as a COORD.
	record := &Win32InputRecord{EventType: win32WindowBufferSizeEvent}
	coord := Win32Coord{X: 120, Y: 40}
	record.Event.KeyDown = *(*int32)(unsafe.Pointer(&coord))
	width, height := record.windowBufferSize()
	if width != 120 || height != 40 {
		t.Errorf("windowBufferSize = %d,%d; want 120,40", width, height)
	}
}

func TestCoverageDriversWin32EventMonitor(t *testing.T) {
	// Nil receiver Join is a no-op.
	var nilMonitor *Win32EventMonitor
	nilMonitor.Join()

	app := NewTextualApp()
	exitEvent := newDriverEvent()
	var callbackCount atomic.Int32
	monitor := NewWin32EventMonitor(app, exitEvent, func(item MessageItem) {
		callbackCount.Add(1)
	})

	// OnSizeChange posts a Resize event.
	atDrain(app)
	monitor.OnSizeChange(100, 30)
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("OnSizeChange messages = %+v", items)
	}
	if resize, ok := items[0].(*Resize); !ok || resize.Size != (txgeom.Size{Width: 100, Height: 30}) {
		t.Errorf("OnSizeChange message = %T %+v", items[0], items[0])
	}
	// A nil app is a no-op.
	nilAppMonitor := NewWin32EventMonitor(nil, exitEvent, nil)
	nilAppMonitor.OnSizeChange(10, 10)

	// processEventItem forwards MessageItems to the callback.
	monitor.processEventItem("not a message")
	if callbackCount.Load() != 0 {
		t.Errorf("non-message fired callback %d times", callbackCount.Load())
	}
	monitor.processEventItem(NewKey("a", nil))
	if callbackCount.Load() != 1 {
		t.Errorf("callback count = %d, want 1", callbackCount.Load())
	}
	nilAppMonitor.processEventItem(NewKey("b", nil)) // nil callback is safe

	// Start with the exit event already set: run exits immediately.
	exitEvent.Set()
	monitor.Start()
	monitor.Start() // startOnce is idempotent
	monitor.Join()
	if callbackCount.Load() != 1 {
		t.Errorf("callback count after run = %d, want 1", callbackCount.Load())
	}
	exitEvent.Clear()

	// Run at least one loop iteration and then request exit.
	running := NewWin32EventMonitor(app, exitEvent, nil)
	running.Start()
	time.Sleep(150 * time.Millisecond)
	exitEvent.Set()
	running.Join()
}

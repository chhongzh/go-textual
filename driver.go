package textual

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"

	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// driver.go is a Go port of textual/driver.py.
//
// Python's Driver is an abstract base class. In Go the shared behaviour lives
// on the concrete Driver struct, which platform drivers embed; App holds a
// DriverInterface so that any driver implementation may be supplied.
//
// Python's asyncio loop is replaced by MessagePump: sending a message from a
// driver simply calls the (thread-safe) PostMessage on the App, and callbacks
// are scheduled on the app's message loop directly.

// DriverSignalResume is an event sent to the app when a resume signal should
// be published (Python's Driver.SignalResume).
type DriverSignalResume struct {
	Event
}

// NewDriverSignalResume constructs a DriverSignalResume event.
func NewDriverSignalResume() *DriverSignalResume {
	event := &DriverSignalResume{}
	InitMessage(event)
	return event
}

func init() {
	RegisterMessageMeta((*DriverSignalResume)(nil), MessageMeta{
		Bubble:      true,
		HandlerName: "on_signal_resume",
	})
}

// DriverConfig holds the keyword arguments of the Driver constructor.
type DriverConfig struct {
	// Debug enables debug mode.
	Debug bool
	// Mouse enables mouse support.
	Mouse bool
	// Size is the initial size of the terminal, or nil to detect.
	Size *txgeom.Size
}

// DriverOption configures a Driver.
type DriverOption func(*DriverConfig)

// WithDriverDebug enables or disables debug mode.
func WithDriverDebug(debug bool) DriverOption {
	return func(config *DriverConfig) { config.Debug = debug }
}

// WithDriverMouse enables or disables mouse support.
func WithDriverMouse(mouse bool) DriverOption {
	return func(config *DriverConfig) { config.Mouse = mouse }
}

// WithDriverSize sets the initial terminal size.
func WithDriverSize(width, height int) DriverOption {
	return func(config *DriverConfig) {
		config.Size = &txgeom.Size{Width: width, Height: height}
	}
}

// WithDriverSizeValue sets the initial terminal size from a *Size.
func WithDriverSizeValue(size *txgeom.Size) DriverOption {
	return func(config *DriverConfig) {
		if size == nil {
			config.Size = nil
			return
		}
		copied := *size
		config.Size = &copied
	}
}

// DefaultDriverConfig returns the Python defaults: debug False, mouse True and
// no forced size.
func DefaultDriverConfig() DriverConfig {
	return DriverConfig{Debug: false, Mouse: true, Size: nil}
}

// BaseDriver is a base class for drivers (Python's textual.driver.Driver).
//
// It is named BaseDriver because textual.constants.DRIVER is exported as the
// package variable Driver in constants.go.
type BaseDriver struct {
	app   *App
	debug bool
	mouse bool
	size  *txgeom.Size

	mu            sync.Mutex
	downButtons   []int
	lastMoveEvent *MouseMove

	autoRestart  bool
	cursorOrigin *txgeom.Offset
}

// NewDriver creates a Driver for app.
func NewDriver(app *App, options ...DriverOption) *BaseDriver {
	config := DefaultDriverConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return &BaseDriver{
		app:         app,
		debug:       config.Debug,
		mouse:       config.Mouse,
		size:        config.Size,
		autoRestart: true,
	}
}

// App returns the App associated with this driver.
func (d *BaseDriver) App() *App {
	if d == nil {
		return nil
	}
	return d.app
}

// Debug reports whether debug mode is enabled.
func (d *BaseDriver) Debug() bool { return d != nil && d.debug }

// Mouse reports whether mouse support is enabled.
func (d *BaseDriver) Mouse() bool { return d == nil || d.mouse }

// Size returns the driver's terminal size, or nil if unknown.
func (d *BaseDriver) Size() *txgeom.Size {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.size == nil {
		return nil
	}
	copied := *d.size
	return &copied
}

// SetSize sets the driver's terminal size.
func (d *BaseDriver) SetSize(size *txgeom.Size) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if size == nil {
		d.size = nil
		return
	}
	copied := *size
	d.size = &copied
}

// CursorOrigin returns the cursor origin used to translate mouse events, or
// nil (Python's cursor_origin).
func (d *BaseDriver) CursorOrigin() *txgeom.Offset {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cursorOrigin == nil {
		return nil
	}
	copied := *d.cursorOrigin
	return &copied
}

// SetCursorOrigin sets the cursor origin (Python's cursor_origin attribute).
func (d *BaseDriver) SetCursorOrigin(origin *txgeom.Offset) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if origin == nil {
		d.cursorOrigin = nil
		return
	}
	copied := *origin
	d.cursorOrigin = &copied
}

// AutoRestart reports whether the driver may auto-restart application mode
// (Python's _auto_restart).
func (d *BaseDriver) AutoRestart() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.autoRestart
}

// SetAutoRestart sets the _auto_restart flag.
func (d *BaseDriver) SetAutoRestart(value bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.autoRestart = value
	d.mu.Unlock()
}

// IsHeadless reports whether the driver is 'headless' (no output).
func (d *BaseDriver) IsHeadless() bool { return false }

// IsInline reports whether the driver is 'inline' (not full-screen).
func (d *BaseDriver) IsInline() bool { return false }

// IsWeb reports whether the driver is running via a browser.
func (d *BaseDriver) IsWeb() bool { return false }

// CanSuspend reports whether this driver can be suspended.
func (d *BaseDriver) CanSuspend() bool { return false }

// SendMessage sends a message to the target app (Python's Driver.send_message).
func (d *BaseDriver) SendMessage(message any) {
	if d == nil || d.app == nil || message == nil {
		return
	}
	d.app.PostMessage(message)
}

// ProcessMessage performs additional processing on a message, prior to
// sending (Python's Driver.process_message).
//
// NOTE: this may run in a thread. Avoid calling methods on the app.
func (d *BaseDriver) ProcessMessage(message MessageItem) {
	if d == nil || message == nil {
		return
	}
	if d.app != nil {
		message.SetSender(&d.app.MessagePump)
	}
	offsetX, offsetY := 0, 0
	d.mu.Lock()
	if d.cursorOrigin != nil {
		offsetX = d.cursorOrigin.X
		offsetY = d.cursorOrigin.Y
	}
	d.mu.Unlock()

	if message.IsMouseEvent() {
		if mouse := driverMouseEventOf(message); mouse != nil && (offsetX != 0 || offsetY != 0) {
			driverShiftMouseEvent(mouse, -offsetX, -offsetY)
		}
	}

	switch msg := message.(type) {
	case *MouseDown:
		d.mu.Lock()
		if msg.Button != 0 {
			d.downButtons = append(d.downButtons, msg.Button)
		}
		d.mu.Unlock()
	case *MouseUp:
		d.mu.Lock()
		if msg.Button != 0 {
			for index, button := range d.downButtons {
				if button == msg.Button {
					d.downButtons = append(d.downButtons[:index], d.downButtons[index+1:]...)
					break
				}
			}
		}
		d.mu.Unlock()
	case *MouseMove:
		d.mu.Lock()
		if len(d.downButtons) > 0 && msg.Button == 0 && d.lastMoveEvent != nil {
			// Deduplicate downButtons while preserving order.
			seen := make(map[int]struct{}, len(d.downButtons))
			buttons := make([]int, 0, len(d.downButtons))
			for _, button := range d.downButtons {
				if _, exists := seen[button]; exists {
					continue
				}
				seen[button] = struct{}{}
				buttons = append(buttons, button)
			}
			d.downButtons = nil
			moveEvent := d.lastMoveEvent
			style := msg.Style
			widget := msg.Widget
			shift, meta, ctrl := msg.Shift, msg.Meta, msg.Ctrl
			screenX := float64(moveEvent.ScreenX)
			screenY := float64(moveEvent.ScreenY)
			x := float64(moveEvent.X)
			y := float64(moveEvent.Y)
			d.mu.Unlock()
			for _, button := range buttons {
				up := NewMouseUp(widget, x, y, 0, 0, button, shift, meta, ctrl, &screenX, &screenY, &style)
				d.SendMessage(up)
			}
		} else {
			d.mu.Unlock()
		}
		d.mu.Lock()
		d.lastMoveEvent = msg
		d.mu.Unlock()
	}

	d.SendMessage(message)
}

// driverMouseEventOf extracts the embedded MouseEvent from a mouse event.
func driverMouseEventOf(message MessageItem) *MouseEvent {
	switch msg := message.(type) {
	case *Click:
		return &msg.MouseEvent
	case *MouseMove:
		return &msg.MouseEvent
	case *MouseDown:
		return &msg.MouseEvent
	case *MouseUp:
		return &msg.MouseEvent
	case *MouseScrollDown:
		return &msg.MouseEvent
	case *MouseScrollUp:
		return &msg.MouseEvent
	case *MouseScrollRight:
		return &msg.MouseEvent
	case *MouseScrollLeft:
		return &msg.MouseEvent
	case *MouseEvent:
		return msg
	}
	return nil
}

// driverShiftMouseEvent translates a mouse event in place.
func driverShiftMouseEvent(mouse *MouseEvent, dx, dy int) {
	if mouse == nil {
		return
	}
	mouse.X += dx
	mouse.Y += dy
	mouse.ScreenX += dx
	mouse.ScreenY += dy
	if mouse.rawSet {
		mouse.rawX += float64(dx)
		mouse.rawY += float64(dy)
		mouse.rawScreenX += float64(dx)
		mouse.rawScreenY += float64(dy)
	}
	mouse.PointerX += float64(dx)
	mouse.PointerY += float64(dy)
	mouse.PointerScreenX += float64(dx)
	mouse.PointerScreenY += float64(dy)
}

// Write writes data to the output device (Python's Driver.write). Platform
// drivers override this; the base implementation is a no-op.
func (d *BaseDriver) Write(_ string) {}

// Flush flushes any buffered data.
func (d *BaseDriver) Flush() {}

// StartApplicationMode starts application mode.
func (d *BaseDriver) StartApplicationMode() {}

// DisableInput disables further input.
func (d *BaseDriver) DisableInput() {}

// StopApplicationMode stops application mode, restoring state.
func (d *BaseDriver) StopApplicationMode() {}

// SuspendApplicationMode suspends application mode (Python's
// Driver.suspend_application_mode).
func (d *BaseDriver) SuspendApplicationMode() {
	d.StopApplicationMode()
	d.Close()
}

// ResumeApplicationMode resumes application mode after it has been suspended.
func (d *BaseDriver) ResumeApplicationMode() {
	d.StartApplicationMode()
}

// WithNoAutomaticRestart runs fn with automatic restart disabled (Python's
// Driver.no_automatic_restart context manager).
func (d *BaseDriver) WithNoAutomaticRestart(fn func()) {
	restore := d.NoAutomaticRestart()
	defer restore()
	fn()
}

// NoAutomaticRestart disables automatic restart and returns a function that
// restores the previous value. It is the Go equivalent of Python's
// no_automatic_restart() context manager.
func (d *BaseDriver) NoAutomaticRestart() func() {
	if d == nil {
		return func() {}
	}
	d.mu.Lock()
	previous := d.autoRestart
	d.autoRestart = false
	d.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			d.mu.Lock()
			d.autoRestart = previous
			d.mu.Unlock()
		})
	}
}

// Close performs any final cleanup.
func (d *BaseDriver) Close() {}

// driverOSWindows is the runtime.GOOS value for Windows.
const driverOSWindows = "windows"

// driverOpenURL opens a URL with the platform's default browser.
var driverOpenURL = func(url string) error {
	var command string
	var args []string
	switch runtime.GOOS {
	case driverOSWindows:
		command = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		command = "open"
		args = []string{url}
	default:
		command = "xdg-open"
		args = []string{url}
	}
	return exec.Command(command, args...).Start()
}

// OpenURL opens a URL in the default web browser (Python's Driver.open_url).
func (d *BaseDriver) OpenURL(url string, _ bool) {
	_ = driverOpenURL(url)
}

// DeliverBinaryOptions holds the keyword arguments of Driver.deliver_binary.
type DeliverBinaryOptions struct {
	// DeliveryKey is the unique key that was used to deliver the file.
	DeliveryKey string
	// SavePath is the location to save the file to.
	SavePath string
	// OpenMethod is *web only*: "browser" or "download".
	OpenMethod string
	// Encoding is *web only*: the text encoding to use when saving the file.
	Encoding string
	// MimeType is *web only*: the MIME type of the file.
	MimeType string
	// Name is a user-defined name returned in DeliveryComplete/DeliveryFailed.
	Name *string
}

// DeliverBinary saves binary to the options save path in the background
// (Python's Driver.deliver_binary).
//
// On completion the app receives a DeliveryComplete event; on failure a
// DeliveryFailed event.
func (d *BaseDriver) DeliverBinary(binary io.Reader, options DeliverBinaryOptions) {
	if binary == nil {
		return
	}
	go func() {
		err := d.saveBinary(binary, options.SavePath)
		if closer, ok := binary.(io.Closer); ok {
			_ = closer.Close()
		}
		if err != nil {
			d.DeliveryFailed(options.DeliveryKey, err, options.Name)
			return
		}
		savePath := options.SavePath
		d.DeliveryComplete(options.DeliveryKey, &savePath, options.Name)
	}()
}

// saveBinary copies binary to savePath in 64 KiB chunks.
func (d *BaseDriver) saveBinary(binary io.Reader, savePath string) error {
	destination, err := os.OpenFile(savePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return fmt.Errorf("open %s: %w", savePath, err)
	}
	buffer := make([]byte, 64*1024)
	for {
		count, readErr := binary.Read(buffer)
		if count > 0 {
			if _, writeErr := destination.Write(buffer[:count]); writeErr != nil {
				_ = destination.Close()
				return fmt.Errorf("write %s: %w", savePath, writeErr)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = destination.Close()
			return fmt.Errorf("read %s: %w", savePath, readErr)
		}
	}
	if closeErr := destination.Close(); closeErr != nil {
		return fmt.Errorf("close %s: %w", savePath, closeErr)
	}
	return nil
}

// DeliveryComplete posts a DeliveryComplete event to the app (Python's
// Driver._delivery_complete).
func (d *BaseDriver) DeliveryComplete(deliveryKey string, savePath *string, name *string) {
	if d == nil || d.app == nil {
		return
	}
	d.app.PostMessage(NewDeliveryComplete(deliveryKey, savePath, name))
}

// DeliveryFailed posts a DeliveryFailed event to the app (Python's
// Driver._delivery_failed).
func (d *BaseDriver) DeliveryFailed(deliveryKey string, exception error, name *string) {
	if d == nil || d.app == nil {
		return
	}
	d.app.PostMessage(NewDeliveryFailed(deliveryKey, exception, name))
}

// DriverInterface is the polymorphic interface implemented by every driver
// (the Go counterpart of Python's Driver ABC used through the base class).
type DriverInterface interface {
	IsHeadless() bool
	IsInline() bool
	IsWeb() bool
	CanSuspend() bool
	SendMessage(message any)
	ProcessMessage(message MessageItem)
	Write(data string)
	Flush()
	StartApplicationMode()
	DisableInput()
	StopApplicationMode()
	SuspendApplicationMode()
	ResumeApplicationMode()
	WithNoAutomaticRestart(fn func())
	NoAutomaticRestart() func()
	Close()
	OpenURL(url string, newTab bool)
	DeliverBinary(binary io.Reader, options DeliverBinaryOptions)
	Size() *txgeom.Size
	SetSize(size *txgeom.Size)
	Debug() bool
	Mouse() bool
	AutoRestart() bool
	SetAutoRestart(value bool)
	CursorOrigin() *txgeom.Offset
	SetCursorOrigin(origin *txgeom.Offset)
	App() *App
}

// DriverFactory constructs a DriverInterface for an App (the Go equivalent of
// Python's driver_class).
type DriverFactory func(app *App, options ...DriverOption) DriverInterface

var _ DriverInterface = (*BaseDriver)(nil)

// driverErrorf formats a driver error.
func driverErrorf(format string, args ...any) error {
	return fmt.Errorf("textual driver: "+format, args...)
}

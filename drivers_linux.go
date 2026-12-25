//go:build linux

package textual

// drivers_linux.go is a Go port of textual/drivers/linux_driver.py.
//
// The LinuxDriver powers display and input on Linux (and, in Python, MacOS).
// Raw mode is implemented with termios ioctls via the syscall package and
// terminal signals (SIGWINCH, SIGTSTP, SIGCONT) via os/signal.

import (
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	txgeom "github.com/chhongzh/go-textualize/geometry"
	txwriterthread "github.com/chhongzh/go-textualize/internal/writerthread"
)

// linuxTCFLSH is the ioctl request that flushes the terminal input/output
// buffers (TCFLSH in <asm-generic/ioctls.h>). The syscall package may not
// export it on every architecture, so it is defined here.
const linuxTCFLSH = 0x540B

// linuxTCIFLUSH is the argument to TCFLSH that flushes pending input.
const linuxTCIFLUSH = 0

// linuxWinsize mirrors struct winsize for TIOCGWINSZ.
type linuxWinsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

func linuxIoctlGetTermios(fd int) (*syscall.Termios, error) {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(syscall.TCGETS),
		uintptr(unsafe.Pointer(&termios)),
	)
	if errno != 0 {
		return nil, errno
	}
	return &termios, nil
}

func linuxIoctlSetTermios(fd int, termios *syscall.Termios) error {
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(syscall.TCSETS),
		uintptr(unsafe.Pointer(termios)),
	)
	if errno != 0 {
		return errno
	}
	return nil
}

func linuxIoctlTerminalSize(fd int) (int, int, bool) {
	var winsize linuxWinsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&winsize)),
	)
	if errno != 0 {
		return 0, 0, false
	}
	return int(winsize.Col), int(winsize.Row), true
}

// linuxPatchTermios patches termios attributes for raw input mode (Python's
// LinuxDriver._patch_lflag and _patch_iflag).
func linuxPatchTermios(attrs *driverTermiosAttrs) {
	if attrs == nil {
		return
	}
	termios, ok := attrs.raw.(*syscall.Termios)
	if !ok || termios == nil {
		return
	}
	// If TEXTUAL_ALLOW_SIGNALS env var is set, then allow Ctrl+C to send
	// signals.
	var isig uint32 = syscall.ISIG
	if os.Getenv("TEXTUAL_ALLOW_SIGNALS") != "" {
		isig = 0
	}
	termios.Lflag &^= syscall.ECHO | syscall.ICANON | syscall.IEXTEN | isig
	termios.Iflag &^= syscall.IXON | syscall.IXOFF | syscall.ICRNL | syscall.INLCR | syscall.IGNCR
	// VMIN defines the number of characters read at a time in non-canonical
	// mode.
	termios.Cc[syscall.VMIN] = 1
}

func linuxTermiosError(err error) bool {
	_, ok := err.(syscall.Errno)
	return ok
}

func init() {
	platformTerminalSize = linuxIoctlTerminalSize
	platformSuspendProcess = func() {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTSTP)
	}
	platformIsTerminal = func(fd int) bool {
		_, err := linuxIoctlGetTermios(fd)
		return err == nil
	}
	platformGetTermios = func(fd int) (*driverTermiosAttrs, error) {
		termios, err := linuxIoctlGetTermios(fd)
		if err != nil {
			return nil, err
		}
		return &driverTermiosAttrs{raw: termios}, nil
	}
	platformSetTermios = func(fd int, attrs *driverTermiosAttrs) error {
		if attrs == nil {
			return nil
		}
		termios, ok := attrs.raw.(*syscall.Termios)
		if !ok || termios == nil {
			return driverErrorf("invalid termios attributes")
		}
		return linuxIoctlSetTermios(fd, termios)
	}
	platformPatchTermios = linuxPatchTermios
	platformTCFlushInput = func(fd int) {
		_, _, _ = syscall.Syscall(
			syscall.SYS_IOCTL,
			uintptr(fd),
			uintptr(linuxTCFLSH),
			uintptr(linuxTCIFLUSH),
		)
	}
	platformInstallResizeHandler = func(handler func()) func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGWINCH)
		stop := make(chan struct{})
		go func() {
			for {
				select {
				case <-signals:
					handler()
				case <-stop:
					return
				}
			}
		}()
		var once sync.Once
		return func() {
			once.Do(func() {
				signal.Stop(signals)
				close(stop)
			})
		}
	}
	platformDriverFactory = func(app *App, options ...DriverOption) DriverInterface {
		return NewLinuxDriver(app, options...)
	}
}

// LinuxDriver powers display and input for Linux / MacOS (Python's
// LinuxDriver).
type LinuxDriver struct {
	BaseDriver

	file     *os.File
	fileno   int
	inputTTY bool

	attrsBefore *driverTermiosAttrs
	exitEvent   *driverEvent

	mu               sync.Mutex
	keyThreadDone    chan struct{}
	writerThread     *txwriterthread.WriterThread
	mustSignalResume bool
	inBandResize     bool
	mousePixels      bool

	stopResize         func()
	stopSuspendSignals func()
}

// NewLinuxDriver creates a LinuxDriver for app.
func NewLinuxDriver(app *App, options ...DriverOption) *LinuxDriver {
	driver := &LinuxDriver{
		BaseDriver: *NewDriver(app, options...),
		file:       os.Stderr,
		fileno:     int(os.Stdin.Fd()),
		exitEvent:  newDriverEvent(),
	}
	driver.inputTTY = platformIsTerminal(driver.fileno)
	driver.installSuspendSignals()
	return driver
}

// installSuspendSignals puts handlers for SIGTSTP and SIGCONT in place
// (Python's LinuxDriver.__init__).
func (d *LinuxDriver) installSuspendSignals() {
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTSTP, syscall.SIGCONT)
	stop := make(chan struct{})
	d.stopSuspendSignals = func() {
		signal.Stop(signals)
		close(stop)
	}
	go func() {
		for {
			select {
			case sig := <-signals:
				switch sig {
				case syscall.SIGTSTP:
					// If we're supposed to auto-restart, that means we need to
					// shut down first.
					if d.AutoRestart() {
						d.SuspendApplicationMode()
						d.mu.Lock()
						d.mustSignalResume = true
						d.mu.Unlock()
					}
					// Now send a SIGSTOP to our process to *actually* suspend.
					_ = syscall.Kill(os.Getpid(), syscall.SIGSTOP)
				case syscall.SIGCONT:
					if d.AutoRestart() {
						d.ResumeApplicationMode()
					}
				}
			case <-stop:
				return
			}
		}
	}()
}

// CanSuspend reports whether this driver can be suspended.
func (d *LinuxDriver) CanSuspend() bool { return true }

// getTerminalSize detects the terminal size (Python's
// LinuxDriver._get_terminal_size).
func (d *LinuxDriver) getTerminalSize() txgeom.Size {
	return driverTerminalSize(d.fileno)
}

// GetTerminalSize returns the detected terminal size.
func (d *LinuxDriver) GetTerminalSize() txgeom.Size { return d.getTerminalSize() }

func (d *LinuxDriver) enableMouseSupport() {
	if !d.Mouse() {
		return
	}
	writeMouseSupport(d.Write, true)
	d.Flush()
}

// enableMousePixels enables mouse reporting as pixels.
func (d *LinuxDriver) enableMousePixels() {
	if !d.Mouse() {
		return
	}
	d.Write("\x1b[?1016h")
	d.mu.Lock()
	d.mousePixels = true
	d.mu.Unlock()
}

func (d *LinuxDriver) enableBracketedPaste() {
	d.Write("\x1b[?2004h")
}

func (d *LinuxDriver) queryInBandWindowResize() {
	d.Write("\x1b[?2048$p")
}

func (d *LinuxDriver) enableInBandWindowResize() {
	d.Write("\x1b[?2048h")
}

func (d *LinuxDriver) enableLineWrap() {
	d.Write("\x1b[?7h")
}

func (d *LinuxDriver) disableLineWrap() {
	d.Write("\x1b[?7l")
}

func (d *LinuxDriver) disableInBandWindowResize() {
	d.mu.Lock()
	enabled := d.inBandResize
	d.mu.Unlock()
	if enabled {
		d.Write("\x1b[?2048l")
	}
}

func (d *LinuxDriver) disableBracketedPaste() {
	d.Write("\x1b[?2004l")
}

func (d *LinuxDriver) disableMouseSupport() {
	if !d.Mouse() {
		return
	}
	writeMouseSupport(d.Write, false)
	d.Flush()
}

// Write writes data to the output device.
func (d *LinuxDriver) Write(data string) {
	if d.writerThread == nil {
		return
	}
	d.writerThread.Write(data)
}

// sendSizeEvent posts a Resize event for the current terminal size.
func (d *LinuxDriver) sendSizeEvent() {
	if d.app == nil {
		return
	}
	size := d.getTerminalSize()
	d.app.PostMessage(NewResize(size, size, nil, nil))
}

// StartApplicationMode starts application mode (Python's
// LinuxDriver.start_application_mode).
func (d *LinuxDriver) StartApplicationMode() {
	// If we're working with an actual tty...
	if platformIsTerminal(d.fileno) {
		// Perform a NOP tcsetattr to detect whether we're allowed to write to
		// the terminal (e.g. after `bg` in a shell).
		attrs, err := platformGetTermios(d.fileno)
		if err == nil {
			if setErr := platformSetTermios(d.fileno, attrs); setErr != nil {
				return
			}
		} else if linuxTermiosError(err) {
			return
		}
	}

	d.writerThread = txwriterthread.NewWriterThread(d.file)
	d.writerThread.Start()

	d.stopResize = platformInstallResizeHandler(func() {
		d.mu.Lock()
		inBand := d.inBandResize
		d.mu.Unlock()
		if !inBand {
			d.sendSizeEvent()
		}
	})
	d.sendSizeEvent()

	d.Write("\x1b[?1049h") // Alt screen
	d.enableMouseSupport()

	if attrs, err := platformGetTermios(d.fileno); err == nil {
		d.attrsBefore = attrs
	} else {
		d.attrsBefore = nil
	}
	if newAttr, err := platformGetTermios(d.fileno); err == nil {
		platformPatchTermios(newAttr)
		_ = platformSetTermios(d.fileno, newAttr)
	}

	d.Write("\x1b[?25l")   // Hide cursor
	d.Write("\x1b[?1004h") // Enable FocusIn/FocusOut.

	if !DisableKittyKey {
		// https://sw.kovidgoyal.net/kitty/keyboard-protocol/
		const kittyProtocolFlag = KittyDisambiguateEscapeCodes | KittyReportAllKeys | KittyReportAssociatedText
		d.Write("\x1b[>" + strconv.Itoa(kittyProtocolFlag) + "u")
	}

	d.Flush()
	d.startInputThread()
	d.requestTerminalSyncModeSupport()
	d.queryInBandWindowResize()
	d.enableBracketedPaste()
	d.disableLineWrap()

	// Appears to fix an issue enabling mouse support in iTerm 3.5.0
	d.enableMouseSupport()

	// If we need to ask the app to signal that we've come back from a SIGTSTP
	d.mu.Lock()
	mustSignal := d.mustSignalResume
	d.mustSignalResume = false
	d.mu.Unlock()
	if mustSignal {
		d.SendMessage(NewDriverSignalResume())
	}
}

// requestTerminalSyncModeSupport writes an escape sequence to query terminal
// support for the sync protocol.
func (d *LinuxDriver) requestTerminalSyncModeSupport() {
	if !d.inputTTY {
		return
	}
	if os.Getenv("TERM_PROGRAM") != "Apple_Terminal" {
		d.Write("\033[?2026$p")
		d.Flush()
	}
}

// DisableInput disables further input.
func (d *LinuxDriver) DisableInput() {
	if d.exitEvent.IsSet() {
		return
	}
	if d.stopResize != nil {
		d.stopResize()
		d.stopResize = nil
	}
	d.disableMouseSupport()
	d.exitEvent.Set()
	d.joinInputThread()
	d.exitEvent.Clear()
	platformTCFlushInput(d.fileno)
}

// StopApplicationMode stops application mode, restoring state.
func (d *LinuxDriver) StopApplicationMode() {
	d.disableBracketedPaste()
	d.enableLineWrap()
	d.disableInBandWindowResize()
	d.DisableInput()

	if d.attrsBefore != nil {
		_ = platformSetTermios(d.fileno, d.attrsBefore)
	}

	// Disable the Kitty keyboard protocol. This must be done before leaving
	// the alt screen. https://sw.kovidgoyal.net/kitty/keyboard-protocol/
	d.Write("\x1b[<u")

	// Alt screen false, show cursor
	d.Write("\x1b[?1049l")
	d.Write("\x1b[?25h")
	d.Write("\x1b[?1004l") // Disable FocusIn/FocusOut.
	d.Flush()
}

// Close performs cleanup.
func (d *LinuxDriver) Close() {
	if d.writerThread != nil {
		d.writerThread.Stop()
	}
	if d.stopSuspendSignals != nil {
		d.stopSuspendSignals()
		d.stopSuspendSignals = nil
	}
}

// startInputThread starts the key input goroutine (Python's _run_input_thread).
func (d *LinuxDriver) startInputThread() {
	d.mu.Lock()
	done := make(chan struct{})
	d.keyThreadDone = done
	d.mu.Unlock()
	go func() {
		defer close(done)
		d.RunInputThread()
	}()
}

// joinInputThread waits for the key input goroutine to finish.
func (d *LinuxDriver) joinInputThread() {
	d.mu.Lock()
	done := d.keyThreadDone
	d.mu.Unlock()
	if done != nil {
		<-done
	}
}

// linuxFDSetWords exposes the descriptor set words as uintptr values.
// syscall.FdSet stores its bits in an array whose element width matches
// uintptr on every Linux architecture (int32 on 32-bit, int64 on 64-bit).
func linuxFDSetWords(set *syscall.FdSet) []uintptr {
	if set == nil {
		return nil
	}
	const wordSize = int(unsafe.Sizeof(uintptr(0)))
	return unsafe.Slice(
		(*uintptr)(unsafe.Pointer(&set.Bits[0])),
		int(unsafe.Sizeof(set.Bits))/wordSize,
	)
}

// linuxFDSet adds fd to the descriptor set.
func linuxFDSet(set *syscall.FdSet, fd int) {
	if fd < 0 {
		return
	}
	words := linuxFDSetWords(set)
	wordBits := int(unsafe.Sizeof(uintptr(0)) * 8)
	word := fd / wordBits
	if word >= len(words) {
		return
	}
	words[word] |= uintptr(1) << uint(fd%wordBits)
}

// linuxFDIsSet reports whether fd is set in the descriptor set.
func linuxFDIsSet(set *syscall.FdSet, fd int) bool {
	if fd < 0 {
		return false
	}
	words := linuxFDSetWords(set)
	wordBits := int(unsafe.Sizeof(uintptr(0)) * 8)
	word := fd / wordBits
	if word >= len(words) {
		return false
	}
	return words[word]&(uintptr(1)<<uint(fd%wordBits)) != 0
}

// RunInputThread waits for input and dispatches events (Python's
// LinuxDriver.run_input_thread).
func (d *LinuxDriver) RunInputThread() {
	parser := NewXTermParser(d.Debug())
	var decoder utf8IncrementalDecoder
	fd := d.fileno
	processEvents := func(final bool) {
		for _, event := range parser.Tick() {
			if item, ok := event.(MessageItem); ok {
				d.ProcessMessage(item)
			}
		}
	}
	readAvailable := func(final bool) bool {
		var readfds syscall.FdSet
		linuxFDSet(&readfds, fd)
		timeout := syscall.NsecToTimeval(int64(100 * 1e6))
		n, err := syscall.Select(fd+1, &readfds, nil, nil, &timeout)
		if err != nil {
			if err == syscall.EINTR {
				return true
			}
			return false
		}
		if n > 0 && linuxFDIsSet(&readfds, fd) {
			buffer := make([]byte, 1024*4)
			count, readErr := syscall.Read(fd, buffer)
			if count > 0 {
				text := decoder.decode(buffer[:count], final)
				if text != "" {
					events, feedErr := parser.Feed(text)
					if feedErr == nil {
						for _, event := range events {
							if item, ok := event.(MessageItem); ok {
								d.ProcessMessage(item)
							}
						}
					}
				}
			} else if count == 0 || readErr != nil {
				return false
			}
		}
		processEvents(final)
		return true
	}

	for !d.exitEvent.IsSet() {
		if !readAvailable(false) {
			break
		}
	}
	// Process any final events.
	readAvailable(true)
	_, _ = parser.Feed("")
}

// ProcessMessage processes a message, intercepting the in-band window resize
// protocol (Python's LinuxDriver.process_message).
func (d *LinuxDriver) ProcessMessage(message MessageItem) {
	if resize, ok := message.(*InBandWindowResize); ok {
		if resize.Supported {
			d.mu.Lock()
			d.inBandResize = true
			d.mu.Unlock()
			if resize.Enabled {
				d.BaseDriver.ProcessMessage(message)
			} else {
				d.enableInBandWindowResize()
				d.BaseDriver.ProcessMessage(NewInBandWindowResize(true, true))
			}
			d.enableMousePixels()
			return
		}
	}
	d.BaseDriver.ProcessMessage(message)
}

var _ DriverInterface = (*LinuxDriver)(nil)

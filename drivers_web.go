package textual

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"unicode/utf8"

	txgeom "github.com/chhongzh/go-textualize/geometry"
	txbinaryencode "github.com/chhongzh/go-textualize/internal/binaryencode"
)

// drivers_web.go is a Go port of textual/drivers/web_driver.py.
//
// The Remote driver uses the following packet structure:
//
//   - 1 byte for packet type. "D" for data, "M" for meta, "P" for binary
//     encoded data.
//   - 4 bytes big endian integer for the size of the payload.
//   - arbitrary payload.

// errWebExitInput is the internal error used to force exit of the input loop
// (Python's _ExitInput).
var errWebExitInput = errors.New("exit input")

const (
	webDriverOSWindows = "windows"
	webMetaTypeKey     = "type"
	webMaxPacketLength = 1<<32 - 1
)

// WebDriver is a headless driver that may be run remotely (Python's
// WebDriver).
type WebDriver struct {
	BaseDriver

	stdout io.Writer
	output *os.File

	exitEvent  chan struct{}
	exitOnce   sync.Once
	signalOnce sync.Once
	keyThread  sync.Once

	inputReader InputReader

	mu         sync.Mutex
	deliveries map[string]io.ReadCloser

	signalStop chan struct{}
}

// NewWebDriver creates a WebDriver for app (Python's WebDriver).
func NewWebDriver(app *App, options ...DriverOption) *WebDriver {
	config := DefaultDriverConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.Size == nil {
		width := 80
		height := 24
		if value, ok := driverEnvInt("COLUMNS"); ok {
			width = value
		}
		if value, ok := driverEnvInt("ROWS"); ok {
			height = value
		}
		config.Size = &txgeom.Size{Width: width, Height: height}
	}
	driver := &WebDriver{
		BaseDriver:  *NewDriver(app, WithDriverSizeValue(config.Size), WithDriverDebug(config.Debug), WithDriverMouse(config.Mouse)),
		stdout:      os.Stdout,
		output:      os.Stdout,
		exitEvent:   make(chan struct{}),
		deliveries:  map[string]io.ReadCloser{},
		signalStop:  make(chan struct{}),
		inputReader: NewInputReader(0.1),
	}
	return driver
}

// SetOutput redirects the driver's output stream (defaults to os.Stdout). It
// is mainly useful for tests.
func (d *WebDriver) SetOutput(writer io.Writer) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.stdout = writer
	d.mu.Unlock()
}

// IsWeb reports whether the driver is running via a browser.
func (d *WebDriver) IsWeb() bool { return true }

// writeAll writes all of data to the output stream.
func (d *WebDriver) writeAll(data []byte) {
	d.mu.Lock()
	writer := d.stdout
	d.mu.Unlock()
	if writer == nil {
		return
	}
	for len(data) > 0 {
		n, err := writer.Write(data)
		if err != nil || n <= 0 {
			return
		}
		data = data[n:]
	}
}

// writePacket writes a packet with a 1 byte type and 4 byte big-endian size.
func (d *WebDriver) writePacket(packetType byte, payload []byte) {
	if uint64(len(payload)) > webMaxPacketLength {
		return
	}
	packet := make([]byte, 5+len(payload))
	packet[0] = packetType
	binary.BigEndian.PutUint32(packet[1:5], uint32(len(payload))) //nolint:gosec // length is bounded by webMaxPacketLength above.
	copy(packet[5:], payload)
	d.writeAll(packet)
}

// Write writes string data to the output device (Python's WebDriver.write).
func (d *WebDriver) Write(data string) {
	d.writePacket('D', []byte(data))
}

// WriteMeta writes a dictionary containing metadata to stdout (Python's
// WebDriver.write_meta).
func (d *WebDriver) WriteMeta(data map[string]any) {
	metaBytes, err := json.Marshal(data)
	if err != nil {
		return
	}
	d.writePacket('M', metaBytes)
}

// WriteBinaryEncoded binary encodes a data structure and writes it to stdout
// (Python's WebDriver.write_binary_encoded).
func (d *WebDriver) WriteBinaryEncoded(data any) {
	packedBytes, err := txbinaryencode.Dump(data)
	if err != nil {
		return
	}
	d.writePacket('P', packedBytes)
}

// Flush is a no-op.
func (d *WebDriver) Flush() {}

func (d *WebDriver) enableMouseSupport() {
	writeMouseSupport(d.Write, true)
}

func (d *WebDriver) enableBracketedPaste() {
	d.Write("\x1b[?2004h")
}

func (d *WebDriver) disableBracketedPaste() {
	d.Write("\x1b[?2004l")
}

func (d *WebDriver) disableMouseSupport() {
	writeMouseSupport(d.Write, false)
}

func (d *WebDriver) requestTerminalSyncModeSupport() {
	d.Write("\033[?2026$p")
}

// StartApplicationMode starts application mode (Python's
// WebDriver.start_application_mode).
func (d *WebDriver) StartApplicationMode() {
	if runtime.GOOS != webDriverOSWindows {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
		go func() {
			select {
			case <-signals:
				d.SendMessage(NewExitApp())
			case <-d.signalStop:
			}
			signal.Stop(signals)
		}()
	}
	d.writeAll([]byte("__GANGLION__\n"))
	d.Write("\x1b[?1049h") // Alt screen
	d.enableMouseSupport()
	d.Write("\x1b[?25l") // Hide cursor
	d.Write("\033[?1003h")

	size := txgeom.Size{Width: 80, Height: 24}
	if driverSize := d.Size(); driverSize != nil {
		size = *driverSize
	}
	d.SendMessage(NewResize(size, size, nil, nil))
	d.requestTerminalSyncModeSupport()
	d.enableBracketedPaste()
	d.Flush()
	d.startInputThread()
	if d.app != nil {
		d.app.CallLater(func() { d.app.PostMessage(NewAppBlur()) })
	}
}

// DisableInput disables further input.
func (d *WebDriver) DisableInput() {}

// StopApplicationMode stops application mode, restoring state.
func (d *WebDriver) StopApplicationMode() {
	d.exitOnce.Do(func() { close(d.exitEvent) })
	d.signalOnce.Do(func() { close(d.signalStop) })
	if d.inputReader != nil {
		d.inputReader.Close()
	}
	d.WriteMeta(map[string]any{webMetaTypeKey: "exit"})
}

// startInputThread starts the input goroutine once.
func (d *WebDriver) startInputThread() {
	d.keyThread.Do(func() {
		go d.RunInputThread()
	})
}

// utf8IncrementalDecoder decodes UTF-8 across chunks (Python's
// codecs.getincrementaldecoder("utf-8")).
type utf8IncrementalDecoder struct {
	pending []byte
}

// decode decodes data, retaining any incomplete trailing sequence unless final
// is true.
func (d *utf8IncrementalDecoder) decode(data []byte, final bool) string {
	d.pending = append(d.pending, data...)
	var out []rune
	for len(d.pending) > 0 {
		r, size := utf8.DecodeRune(d.pending)
		if r == utf8.RuneError && size == 1 {
			if !final && !utf8.FullRune(d.pending) {
				break
			}
			out = append(out, utf8.RuneError)
			d.pending = d.pending[1:]
			continue
		}
		out = append(out, r)
		d.pending = d.pending[size:]
	}
	if final {
		d.pending = nil
	}
	return string(out)
}

// RunInputThread waits for input and dispatches events (Python's
// WebDriver.run_input_thread).
func (d *WebDriver) RunInputThread() {
	inputReader := d.inputReader
	if inputReader == nil {
		return
	}
	parser := NewXTermParser(d.Debug())
	var decoder utf8IncrementalDecoder
	byteStream := NewByteStream()
	defer inputReader.Close()
	for data := range inputReader.Chunks() {
		if len(data) > 0 {
			packets, feedErr := byteStream.Feed(data)
			if feedErr != nil {
				break
			}
			if d.processBytePackets(packets, parser, &decoder) {
				return
			}
		}
		for _, event := range parser.Tick() {
			d.processEvent(event)
		}
		select {
		case <-d.exitEvent:
			return
		default:
		}
	}
}

// processBytePackets dispatches decoded byte stream packets and reports
// whether the input loop should exit.
func (d *WebDriver) processBytePackets(packets []BytePacket, parser *XTermParser, decoder *utf8IncrementalDecoder) bool {
	for _, packet := range packets {
		if packet.Type == "D" {
			events, err := parser.Feed(decoder.decode(packet.Payload, false))
			if err != nil {
				break
			}
			for _, event := range events {
				d.processEvent(event)
			}
			continue
		}
		if metaErr := d.onMetaBytes(packet.Type, packet.Payload); metaErr != nil && errors.Is(metaErr, errWebExitInput) {
			return true
		}
	}
	return false
}

// processEvent processes a parsed terminal event.
func (d *WebDriver) processEvent(event any) {
	if item, ok := event.(MessageItem); ok {
		d.ProcessMessage(item)
	}
}

// onMetaBytes decodes a JSON meta payload and dispatches it (Python's
// WebDriver._on_meta).
func (d *WebDriver) onMetaBytes(_ string, payload []byte) error {
	var payloadMap map[string]any
	if err := json.Unmarshal(payload, &payloadMap); err != nil {
		return fmt.Errorf("decode meta payload: %w", err)
	}
	typeValue, ok := payloadMap[webMetaTypeKey]
	if !ok {
		typeValue = map[string]any{}
	}
	packetName, isString := typeValue.(string)
	if !isString {
		return nil
	}
	return d.OnMeta(packetName, payloadMap)
}

// OnMeta processes a dictionary containing information received from the
// controlling process (Python's WebDriver.on_meta).
func (d *WebDriver) OnMeta(packetType string, payload map[string]any) error {
	switch packetType {
	case "resize":
		width := jsonIntValue(payload["width"])
		height := jsonIntValue(payload["height"])
		d.SetSize(&txgeom.Size{Width: width, Height: height})
		requestedSize := txgeom.Size{Width: width, Height: height}
		if d.app != nil {
			d.app.PostMessage(NewResize(requestedSize, requestedSize, nil, nil))
		}
	case "focus":
		if d.app != nil {
			d.app.PostMessage(NewAppFocus())
		}
	case "blur":
		if d.app != nil {
			d.app.PostMessage(NewAppBlur())
		}
	case "quit":
		if d.app != nil {
			d.app.PostMessage(NewExitApp())
		}
	case "exit":
		return errWebExitInput
	case "deliver_chunk_request":
		deliveryKey, ok := payload["key"].(string)
		if !ok {
			return nil
		}
		requestedSize := jsonIntValue(payload["size"])
		var name *string
		if nameValue, ok := payload["name"].(string); ok {
			name = &nameValue
		}
		d.mu.Lock()
		fileLike, found := d.deliveries[deliveryKey]
		d.mu.Unlock()
		if !found || fileLike == nil {
			return nil
		}
		if requestedSize < 0 {
			requestedSize = 0
		}
		chunk := make([]byte, requestedSize)
		count, err := fileLike.Read(chunk)
		if err != nil && err != io.EOF {
			d.mu.Lock()
			delete(d.deliveries, deliveryKey)
			d.mu.Unlock()
			_ = fileLike.Close()
			d.DeliveryFailed(deliveryKey, err, name)
			return nil
		}
		chunk = chunk[:count]
		d.WriteBinaryEncoded(txbinaryencode.Tuple{"deliver_chunk", deliveryKey, chunk})
		if count == 0 {
			d.mu.Lock()
			delete(d.deliveries, deliveryKey)
			d.mu.Unlock()
			_ = fileLike.Close()
			d.DeliveryComplete(deliveryKey, nil, name)
		}
	}
	return nil
}

// jsonIntValue converts a JSON number to an int.
func jsonIntValue(value any) int {
	switch number := value.(type) {
	case float64:
		return int(number)
	case int:
		return number
	case int64:
		return int(number)
	case json.Number:
		parsed, _ := strconv.Atoi(number.String())
		return parsed
	}
	return 0
}

// OpenURL opens a URL in the default web browser by messaging the controller
// (Python's WebDriver.open_url).
func (d *WebDriver) OpenURL(url string, newTab bool) {
	d.WriteMeta(map[string]any{webMetaTypeKey: "open_url", "url": url, "new_tab": newTab})
}

// DeliverBinary delivers a binary file to the end-user (Python's
// WebDriver.deliver_binary).
func (d *WebDriver) DeliverBinary(binary io.Reader, options DeliverBinaryOptions) {
	d.deliverFile(binary, options)
}

// deliverFile delivers a file to the end-user of the application (Python's
// WebDriver._deliver_file).
func (d *WebDriver) deliverFile(binary io.Reader, options DeliverBinaryOptions) {
	if seeker, ok := binary.(io.Seeker); ok {
		_, _ = seeker.Seek(0, io.SeekStart)
	}
	closer, _ := binary.(io.ReadCloser)
	if closer == nil {
		closer = io.NopCloser(binary)
	}
	d.mu.Lock()
	d.deliveries[options.DeliveryKey] = closer
	d.mu.Unlock()

	path := options.SavePath
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	meta := map[string]any{
		webMetaTypeKey: "deliver_file_start",
		"key":          options.DeliveryKey,
		"path":         path,
		"open_method":  options.OpenMethod,
		"encoding":     options.Encoding,
		"mime_type":    options.MimeType,
	}
	if options.Name != nil {
		meta["name"] = *options.Name
	} else {
		meta["name"] = nil
	}
	d.WriteMeta(meta)
}

var _ DriverInterface = (*WebDriver)(nil)

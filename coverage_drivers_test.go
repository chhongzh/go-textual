package textual

// coverage_drivers_test.go adds coverage for the drivers and misc modules:
// drivers_web, drivers_byte_stream, drivers_input_reader, drivers_writer_thread,
// drivers_headless, drivers_linux_inline, logging, lazy, getters,
// system_commands, import_app, sleep, win_sleep, file_monitor and parser.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	txgeom "github.com/chhongzh/go-textualize/geometry"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txwriterthread "github.com/chhongzh/go-textualize/internal/writerthread"
	txsleep "github.com/chhongzh/go-textualize/sleep"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// cdMakePacket builds a WebDriver / ByteStream packet.
func cdMakePacket(kind byte, payload []byte) []byte {
	packet := make([]byte, 5+len(payload))
	packet[0] = kind
	binary.BigEndian.PutUint32(packet[1:5], uint32(len(payload)))
	copy(packet[5:], payload)
	return packet
}

// cdSplitPackets parses a sequence of packets into BytePacket values.
func cdSplitPackets(t *testing.T, data []byte) []BytePacket {
	t.Helper()
	var packets []BytePacket
	for len(data) > 0 {
		if len(data) < 5 {
			t.Fatalf("truncated packet header: %d bytes left", len(data))
		}
		size := int(binary.BigEndian.Uint32(data[1:5]))
		if len(data) < 5+size {
			t.Fatalf("truncated packet payload: have %d want %d", len(data)-5, size)
		}
		packets = append(packets, BytePacket{
			Type:    string(data[0]),
			Payload: append([]byte(nil), data[5:5+size]...),
		})
		data = data[5+size:]
	}
	return packets
}

// cdStepWriter writes at most step bytes per call (0 means unlimited).
type cdStepWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	step int
}

func (w *cdStepWriter) Write(p []byte) (int, error) {
	if w.step > 0 && len(p) > w.step {
		p = p[:w.step]
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *cdStepWriter) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf.Bytes()...)
}

type cdFailWriter struct{ err error }

func (w cdFailWriter) Write(p []byte) (int, error) { return 0, w.err }

type cdZeroWriter struct{}

func (cdZeroWriter) Write(p []byte) (int, error) { return 0, nil }

// cdInputReader is an InputReader backed by a buffered channel.
type cdInputReader struct {
	chunks     chan []byte
	once       sync.Once
	closeCalls atomic.Int32
}

func newCDInputReader(capacity int) *cdInputReader {
	return &cdInputReader{chunks: make(chan []byte, capacity)}
}

func (r *cdInputReader) Chunks() <-chan []byte { return r.chunks }

func (r *cdInputReader) Close() {
	r.closeCalls.Add(1)
	r.once.Do(func() { close(r.chunks) })
}

func cdPushChunk(t *testing.T, r *cdInputReader, chunk []byte) {
	t.Helper()
	select {
	case r.chunks <- chunk:
	case <-time.After(time.Second):
		t.Fatal("timed out pushing input chunk")
	}
}

type cdFailReadCloser struct {
	err    error
	closed bool
}

func (r *cdFailReadCloser) Read(p []byte) (int, error) { return 0, r.err }
func (r *cdFailReadCloser) Close() error               { r.closed = true; return nil }

type cdSeekReadCloser struct {
	*bytes.Reader
	closed bool
}

func (r *cdSeekReadCloser) Close() error { r.closed = true; return nil }

// ---------------------------------------------------------------------------
// drivers_web.go
// ---------------------------------------------------------------------------

func TestCoverageDriversWebDriverLifecycle(t *testing.T) {
	t.Run("env defaults and nil output", func(t *testing.T) {
		t.Setenv("COLUMNS", "132")
		t.Setenv("ROWS", "43")
		driver := NewWebDriver(nil, nil, WithDriverMouse(false))
		if driver.IsHeadless() || !driver.IsWeb() {
			t.Error("WebDriver flags incorrect")
		}
		if driver.Debug() || driver.Mouse() {
			t.Errorf("debug=%v mouse=%v want false/false", driver.Debug(), driver.Mouse())
		}
		size := driver.Size()
		if size == nil || *size != (txgeom.Size{Width: 132, Height: 43}) {
			t.Errorf("size = %v, want 132x43", size)
		}
		// nil writer: writeAll returns without writing.
		driver.SetOutput(nil)
		driver.Write("not written")
		driver.SetOutput(nil)
		driver.Write("not written either")
		driver.Flush()
		driver.DisableInput()
		driver.SetOutput(&bytes.Buffer{})
		driver.StopApplicationMode()
		var nilDriver *WebDriver
		nilDriver.SetOutput(&bytes.Buffer{})
	})

	t.Run("invalid env falls back", func(t *testing.T) {
		t.Setenv("COLUMNS", "not-a-number")
		t.Setenv("ROWS", "  ")
		driver := NewWebDriver(nil)
		size := driver.Size()
		if size == nil || *size != (txgeom.Size{Width: 80, Height: 24}) {
			t.Errorf("size = %v, want 80x24", size)
		}
		driver.SetOutput(&bytes.Buffer{})
		driver.StopApplicationMode()
	})

	t.Run("start mode with app and size", func(t *testing.T) {
		app := NewTextualApp()
		driver := NewWebDriver(app, WithDriverSize(60, 20))
		var output bytes.Buffer
		driver.SetOutput(&output)
		driver.inputReader = newStubInputReader()
		driver.StartApplicationMode()

		items := atDrain(app)
		var resize *Resize
		for _, item := range items {
			if candidate, ok := item.(*Resize); ok {
				resize = candidate
			}
		}
		if resize == nil {
			t.Fatalf("StartApplicationMode did not post Resize: %T", items)
		}
		if resize.Size != (txgeom.Size{Width: 60, Height: 20}) {
			t.Errorf("Resize size = %v, want 60x20", resize.Size)
		}
		text := output.String()
		for _, want := range []string{
			"__GANGLION__\n",
			"\x1b[?1049h",
			"\x1b[?1000h",
			"\x1b[?1003h",
			"\x1b[?1015h",
			"\x1b[?1006h",
			"\x1b[?25l",
			"\033[?1003h",
			"\033[?2026$p",
			"\x1b[?2004h",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("StartApplicationMode output missing %q: %q", want, text)
			}
		}

		output.Reset()
		driver.StopApplicationMode()
		packets := cdSplitPackets(t, output.Bytes())
		if len(packets) != 1 || packets[0].Type != "M" {
			t.Fatalf("StopApplicationMode packets = %+v", packets)
		}
		var meta map[string]any
		if err := json.Unmarshal(packets[0].Payload, &meta); err != nil {
			t.Fatalf("exit meta JSON: %v", err)
		}
		if meta["type"] != "exit" {
			t.Errorf("exit meta = %v", meta)
		}
		// A second call is safe and writes another exit meta packet.
		output.Reset()
		driver.StopApplicationMode()
		if packets := cdSplitPackets(t, output.Bytes()); len(packets) != 1 || packets[0].Type != "M" {
			t.Errorf("second StopApplicationMode packets = %+v", packets)
		}

		// Direct sequence helpers not exercised by Start/Stop.
		output.Reset()
		driver.enableBracketedPaste()
		driver.disableBracketedPaste()
		driver.disableMouseSupport()
		driver.requestTerminalSyncModeSupport()
		driver.Flush()
		direct := output.String()
		for _, want := range []string{"\x1b[?2004h", "\x1b[?2004l", "\x1b[?1000l", "\033[?2026$p"} {
			if !strings.Contains(direct, want) {
				t.Errorf("direct sequences missing %q: %q", want, direct)
			}
		}
		output.Reset()
		driver.OpenURL("https://example.com", true)
		openPackets := cdSplitPackets(t, output.Bytes())
		if len(openPackets) != 1 || openPackets[0].Type != "M" {
			t.Fatalf("OpenURL packets = %+v", openPackets)
		}
		var openMeta map[string]any
		if err := json.Unmarshal(openPackets[0].Payload, &openMeta); err != nil {
			t.Fatalf("OpenURL meta JSON: %v", err)
		}
		if openMeta["type"] != "open_url" || openMeta["url"] != "https://example.com" || openMeta["new_tab"] != true {
			t.Errorf("OpenURL meta = %v", openMeta)
		}
	})

	t.Run("start mode with app but nil size", func(t *testing.T) {
		app := NewTextualApp()
		driver := NewWebDriver(app)
		driver.SetSize(nil)
		var output bytes.Buffer
		driver.SetOutput(&output)
		driver.inputReader = newStubInputReader()
		driver.StartApplicationMode()
		items := atDrain(app)
		var resize *Resize
		for _, item := range items {
			if candidate, ok := item.(*Resize); ok {
				resize = candidate
			}
		}
		if resize == nil || resize.Size != (txgeom.Size{Width: 80, Height: 24}) {
			t.Errorf("nil-size Resize = %+v, want 80x24", resize)
		}
		driver.StopApplicationMode()
	})

	t.Run("start mode with nil app", func(t *testing.T) {
		driver := NewWebDriver(nil)
		var output bytes.Buffer
		driver.SetOutput(&output)
		driver.inputReader = newStubInputReader()
		driver.StartApplicationMode()
		if !strings.Contains(output.String(), "__GANGLION__\n") {
			t.Errorf("nil-app start output = %q", output.String())
		}
		driver.StopApplicationMode()
	})
}

func TestCoverageDriversWebDriverWriters(t *testing.T) {
	driver := NewWebDriver(nil)

	// writeAll loops over partial writes.
	packet := cdMakePacket('D', []byte("hello"))
	partial := &cdStepWriter{step: 2}
	driver.SetOutput(partial)
	driver.Write("hello")
	if got := partial.Bytes(); !bytes.Equal(got, packet) {
		t.Errorf("partial write = %x, want %x", got, packet)
	}

	// Error and zero writers terminate the loop.
	driver.SetOutput(cdFailWriter{err: errors.New("write failed")})
	driver.Write("ignored")
	driver.SetOutput(cdZeroWriter{})
	driver.Write("ignored")

	// Invalid meta / binary payloads are silently ignored.
	var output bytes.Buffer
	driver.SetOutput(&output)
	driver.WriteMeta(map[string]any{"bad": make(chan int)})
	driver.WriteBinaryEncoded(make(chan int))
	if output.Len() != 0 {
		t.Errorf("invalid writes produced output: %x", output.Bytes())
	}

	driver.WriteBinaryEncoded("abc")
	packets := cdSplitPackets(t, output.Bytes())
	if len(packets) != 1 || packets[0].Type != "P" || len(packets[0].Payload) == 0 {
		t.Errorf("binary encoded packets = %+v", packets)
	}

	// jsonIntValue variants.
	cases := []struct {
		value any
		want  int
	}{
		{float64(3.9), 3},
		{int(4), 4},
		{int64(5), 5},
		{json.Number("6"), 6},
		{"7", 0},
		{nil, 0},
	}
	for _, testCase := range cases {
		if got := jsonIntValue(testCase.value); got != testCase.want {
			t.Errorf("jsonIntValue(%T %v) = %d, want %d", testCase.value, testCase.value, got, testCase.want)
		}
	}
}

func TestCoverageDriversWebDriverDecoderAndMeta(t *testing.T) {
	// utf8IncrementalDecoder.
	decoder := &utf8IncrementalDecoder{}
	if got := decoder.decode([]byte("abc"), false); got != "abc" {
		t.Errorf("decode abc = %q", got)
	}
	if got := decoder.decode([]byte{0xE2}, false); got != "" {
		t.Errorf("decode partial = %q, want empty", got)
	}
	if got := decoder.decode([]byte{0x82, 0xAC}, false); got != "\u20AC" {
		t.Errorf("decode euro = %q", got)
	}
	if got := decoder.decode([]byte{0xFF}, false); got != "\uFFFD" {
		t.Errorf("decode invalid = %q", got)
	}
	if got := decoder.decode([]byte{0xF0, 0x9F}, false); got != "" {
		t.Errorf("decode partial emoji = %q, want empty", got)
	}
	if got := decoder.decode([]byte{0x92}, true); got != "\uFFFD\uFFFD\uFFFD" {
		t.Errorf("decode final incomplete = %q", got)
	}
	if got := decoder.decode([]byte("z"), true); got != "z" {
		t.Errorf("decode final = %q", got)
	}

	driver := NewWebDriver(nil)
	var output bytes.Buffer
	driver.SetOutput(&output)

	// onMetaBytes error and type dispatch.
	if err := driver.onMetaBytes("M", []byte("not-json")); err == nil {
		t.Error("onMetaBytes invalid JSON expected error")
	}
	if err := driver.onMetaBytes("M", []byte(`{"x":1}`)); err != nil {
		t.Errorf("missing type = %v", err)
	}
	if err := driver.onMetaBytes("M", []byte(`{"type":5}`)); err != nil {
		t.Errorf("non-string type = %v", err)
	}
	if err := driver.onMetaBytes("M", []byte(`{"type":"exit"}`)); !errors.Is(err, errWebExitInput) {
		t.Errorf("exit meta = %v, want errWebExitInput", err)
	}

	// OnMeta with a nil app (no PostMessage calls).
	if err := driver.OnMeta("resize", map[string]any{"width": 50, "height": 12}); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if size := driver.Size(); size == nil || *size != (txgeom.Size{Width: 50, Height: 12}) {
		t.Errorf("size = %v, want 50x12", size)
	}
	_ = driver.OnMeta("resize", map[string]any{"width": json.Number("71"), "height": int64(21)})
	if size := driver.Size(); size == nil || *size != (txgeom.Size{Width: 71, Height: 21}) {
		t.Errorf("json.Number size = %v, want 71x21", size)
	}
	_ = driver.OnMeta("resize", map[string]any{"width": "bad", "height": nil})
	if size := driver.Size(); size == nil || *size != (txgeom.Size{Width: 0, Height: 0}) {
		t.Errorf("bad size = %v, want 0x0", size)
	}
	for _, name := range []string{"focus", "blur", "quit", "unknown"} {
		if err := driver.OnMeta(name, nil); err != nil {
			t.Errorf("OnMeta(%s) = %v", name, err)
		}
	}
	if err := driver.OnMeta("exit", nil); !errors.Is(err, errWebExitInput) {
		t.Errorf("OnMeta(exit) = %v", err)
	}

	// deliver_chunk_request edge cases with no delivery registered.
	for _, payload := range []map[string]any{
		{},
		{"key": 5, "size": 4},
		{"key": "missing", "size": 4},
	} {
		if err := driver.OnMeta("deliver_chunk_request", payload); err != nil {
			t.Errorf("deliver_chunk_request(%v) = %v", payload, err)
		}
	}
	driver.deliveries["nil-entry"] = nil
	if err := driver.OnMeta("deliver_chunk_request", map[string]any{"key": "nil-entry", "size": 4}); err != nil {
		t.Errorf("nil delivery = %v", err)
	}
	if output.Len() != 0 {
		t.Errorf("no deliveries should have written output: %x", output.Bytes())
	}
}

func TestCoverageDriversWebDriverDeliveries(t *testing.T) {
	app := NewTextualApp()
	driver := NewWebDriver(app)
	var output bytes.Buffer
	driver.SetOutput(&output)
	driver.deliveries["k"] = io.NopCloser(strings.NewReader("hello"))
	failReader := &cdFailReadCloser{err: errors.New("read boom")}
	driver.deliveries["err"] = failReader
	driver.deliveries["nilname"] = io.NopCloser(strings.NewReader("z"))

	name := "report.txt"

	// First chunk: "hel" (3 bytes), delivery remains registered.
	output.Reset()
	if err := driver.OnMeta("deliver_chunk_request", map[string]any{"key": "k", "size": float64(3), "name": name}); err != nil {
		t.Fatalf("chunk 1: %v", err)
	}
	packets := cdSplitPackets(t, output.Bytes())
	if len(packets) != 1 || packets[0].Type != "P" {
		t.Fatalf("chunk 1 packets = %+v", packets)
	}
	driver.mu.Lock()
	_, found := driver.deliveries["k"]
	driver.mu.Unlock()
	if !found {
		t.Error("delivery removed before EOF")
	}

	// Second chunk: "lo" (2 of the requested 10 bytes).
	output.Reset()
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "k", "size": 10, "name": name})
	driver.mu.Lock()
	_, found = driver.deliveries["k"]
	driver.mu.Unlock()
	if !found {
		t.Error("delivery removed after partial chunk")
	}

	// Third chunk: EOF -> empty chunk and DeliveryComplete.
	output.Reset()
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "k", "size": 10, "name": name})
	driver.mu.Lock()
	_, found = driver.deliveries["k"]
	driver.mu.Unlock()
	if found {
		t.Error("delivery still registered after EOF")
	}
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("delivery completion messages = %T %+v", items, items)
	}
	complete, ok := items[0].(*DeliveryComplete)
	if !ok {
		t.Fatalf("expected *DeliveryComplete, got %T", items[0])
	}
	if complete.Key != "k" || complete.Name == nil || *complete.Name != name || complete.Path != nil {
		t.Errorf("DeliveryComplete = %+v", complete)
	}

	// Negative requested size is clamped to zero -> complete immediately.
	driver.deliveries["neg"] = io.NopCloser(strings.NewReader("ignored"))
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "neg", "size": -5})
	items = atDrain(app)
	if len(items) != 1 {
		t.Fatalf("negative size messages = %+v", items)
	}
	if _, ok = items[0].(*DeliveryComplete); !ok {
		t.Errorf("negative size message = %T", items[0])
	}

	// Read error -> DeliveryFailed and closer closed.
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "err", "size": 4, "name": name})
	if !failReader.closed {
		t.Error("failing delivery closer was not closed")
	}
	items = atDrain(app)
	if len(items) != 1 {
		t.Fatalf("failure messages = %+v", items)
	}
	failed, ok := items[0].(*DeliveryFailed)
	if !ok {
		t.Fatalf("expected *DeliveryFailed, got %T", items[0])
	}
	if failed.Key != "err" || failed.Exception == nil || failed.Exception.Error() != "read boom" {
		t.Errorf("DeliveryFailed = %+v", failed)
	}
	if failed.Name == nil || *failed.Name != name {
		t.Errorf("DeliveryFailed name = %v", failed.Name)
	}

	// Non-string name is treated as nil.
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "nilname", "size": 5, "name": 99})
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "nilname", "size": 5, "name": 99})
	items = atDrain(app)
	if len(items) != 1 {
		t.Fatalf("nil name messages = %+v", items)
	}
	complete, ok = items[0].(*DeliveryComplete)
	if !ok || complete.Name != nil || complete.Key != "nilname" {
		t.Errorf("nil name DeliveryComplete = %T %+v", items[0], items[0])
	}
}

func TestCoverageDriversWebDriverDeliverFile(t *testing.T) {
	driver := NewWebDriver(nil)
	var output bytes.Buffer
	driver.SetOutput(&output)

	// NopCloser + nil Name path.
	reader := bytes.NewReader([]byte("abcdef"))
	driver.DeliverBinary(reader, DeliverBinaryOptions{
		DeliveryKey: "key1",
		SavePath:    filepath.Join("rel", "file.txt"),
		OpenMethod:  "download",
		Encoding:    "utf-8",
		MimeType:    "text/plain",
	})
	packets := cdSplitPackets(t, output.Bytes())
	if len(packets) != 1 || packets[0].Type != "M" {
		t.Fatalf("deliver_file packets = %+v", packets)
	}
	var meta map[string]any
	if err := json.Unmarshal(packets[0].Payload, &meta); err != nil {
		t.Fatalf("deliver meta JSON: %v", err)
	}
	expectedPath, err := filepath.Abs(filepath.Join("rel", "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if meta["type"] != "deliver_file_start" || meta["key"] != "key1" || meta["path"] != expectedPath {
		t.Errorf("deliver meta = %v", meta)
	}
	if meta["open_method"] != "download" || meta["encoding"] != "utf-8" || meta["mime_type"] != "text/plain" {
		t.Errorf("deliver meta options = %v", meta)
	}
	if value, exists := meta["name"]; !exists || value != nil {
		t.Errorf("deliver meta name = %v (exists=%v), want nil", value, exists)
	}
	driver.mu.Lock()
	stored, found := driver.deliveries["key1"]
	driver.mu.Unlock()
	if !found || stored == nil {
		t.Fatal("deliveries[key1] not registered")
	}
	data, err := io.ReadAll(stored)
	if err != nil || string(data) != "abcdef" {
		t.Errorf("stored delivery = %q, %v", data, err)
	}

	// Seeker + ReadCloser path with Name set.
	output.Reset()
	seekReader := &cdSeekReadCloser{Reader: bytes.NewReader([]byte("0123456789"))}
	if _, err = seekReader.Seek(3, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	name := "named.bin"
	driver.DeliverBinary(seekReader, DeliverBinaryOptions{
		DeliveryKey: "key2",
		SavePath:    filepath.Join("named", "named.bin"),
		OpenMethod:  "browser",
		Name:        &name,
	})
	packets = cdSplitPackets(t, output.Bytes())
	if len(packets) != 1 || packets[0].Type != "M" {
		t.Fatalf("named deliver packets = %+v", packets)
	}
	meta = nil
	if err = json.Unmarshal(packets[0].Payload, &meta); err != nil {
		t.Fatalf("named deliver JSON: %v", err)
	}
	if meta["name"] != "named.bin" || meta["open_method"] != "browser" {
		t.Errorf("named meta = %v", meta)
	}
	driver.mu.Lock()
	stored2 := driver.deliveries["key2"]
	driver.mu.Unlock()
	if stored2 != io.ReadCloser(seekReader) {
		t.Errorf("stored2 = %T, want seekReader", stored2)
	}

	// The seeker was rewound to the start and can be read through OnMeta.
	output.Reset()
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "key2", "size": 3, "name": name})
	remaining, err := io.ReadAll(seekReader)
	if err != nil || string(remaining) != "3456789" {
		t.Errorf("remaining after rewind = %q, %v", remaining, err)
	}
	// Finalize.
	_ = driver.OnMeta("deliver_chunk_request", map[string]any{"key": "key2", "size": 100, "name": name})
	if !seekReader.closed {
		t.Error("seekReader was not closed after EOF")
	}
}

func TestCoverageDriversWebDriverInputThread(t *testing.T) {
	app := NewTextualApp()
	driver := NewWebDriver(app)
	var output bytes.Buffer
	driver.SetOutput(&output)

	// Nil input reader returns immediately.
	driver.inputReader = nil
	driver.RunInputThread()

	// Temporarily shorten the escape sequence delay so Tick emits events.
	originalDelay := xtermEscapeDelay
	xtermEscapeDelay = 2 * time.Millisecond
	t.Cleanup(func() { xtermEscapeDelay = originalDelay })

	reader := newCDInputReader(64)
	driver.inputReader = reader
	done := make(chan struct{})
	go func() {
		driver.RunInputThread()
		close(done)
	}()

	stream := append(cdMakePacket('D', []byte("a")), cdMakePacket('D', []byte("bc"))...)
	stream = append(stream, cdMakePacket('M', []byte(`{"type":"resize","width":90,"height":25}`))...)
	stream = append(stream, cdMakePacket('M', []byte(`{"foo":1}`))...)
	stream = append(stream, cdMakePacket('M', []byte(`{"type":5}`))...)
	stream = append(stream, cdMakePacket('M', []byte(`{bad json`))...)
	stream = append(stream, cdMakePacket('M', []byte(`{"type":"focus"}`))...)
	cdPushChunk(t, reader, stream[:3])
	cdPushChunk(t, reader, stream[3:])
	cdPushChunk(t, reader, cdMakePacket('D', []byte("\x1b")))
	time.Sleep(30 * time.Millisecond)
	cdPushChunk(t, reader, nil) // empty chunk triggers parser.Tick()
	time.Sleep(30 * time.Millisecond)
	reader.Close()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunInputThread did not exit")
	}
	if reader.closeCalls.Load() < 1 {
		t.Error("RunInputThread did not close the input reader")
	}

	items := atDrain(app)
	keyCount := 0
	focusSeen := false
	resizeSeen := false
	for _, item := range items {
		switch msg := item.(type) {
		case *Key:
			keyCount++
		case *AppFocus:
			focusSeen = true
		case *Resize:
			resizeSeen = msg.Size == (txgeom.Size{Width: 90, Height: 25})
		}
	}
	if keyCount < 4 {
		t.Errorf("key events = %d, want at least 4 (a, b, c, escape)", keyCount)
	}
	if !focusSeen {
		t.Error("focus meta did not post AppFocus")
	}
	if !resizeSeen {
		t.Error("resize meta did not post 90x25 Resize")
	}
	if size := driver.Size(); size == nil || *size != (txgeom.Size{Width: 90, Height: 25}) {
		t.Errorf("driver size = %v, want 90x25", size)
	}

	// processEvent direct calls.
	atDrain(app)
	driver.processEvent(NewKey("x", nil))
	driver.processEvent("not a message")
	if got := atDrain(app); len(got) != 1 {
		t.Errorf("processEvent messages = %+v", got)
	}
}

func TestCoverageDriversWebDriverExitMeta(t *testing.T) {
	app := NewTextualApp()
	driver := NewWebDriver(app)
	driver.SetOutput(&bytes.Buffer{})
	reader := newCDInputReader(16)
	driver.inputReader = reader
	stream := append(cdMakePacket('D', []byte("a")), cdMakePacket('M', []byte(`{"type":"exit"}`))...)
	stream = append(stream, cdMakePacket('D', []byte("b"))...)
	cdPushChunk(t, reader, stream)

	driver.RunInputThread() // returns as soon as the exit meta is processed
	if reader.closeCalls.Load() != 1 {
		t.Errorf("closeCalls = %d, want 1", reader.closeCalls.Load())
	}
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("exit meta messages = %+v", items)
	}
	key, ok := items[0].(*Key)
	if !ok || key.Key != "a" {
		t.Errorf("first message = %T %+v, want Key a", items[0], items[0])
	}
}

func TestCoverageDriversWebDriverInputErrors(t *testing.T) {
	// An incomplete UTF-8 chunk makes the parser see EOF; the next data
	// packet makes Feed return ErrFeedAfterEOF, breaking the packet loop.
	driver := NewWebDriver(nil)
	driver.SetOutput(&bytes.Buffer{})
	reader := newCDInputReader(4)
	driver.inputReader = reader
	cdPushChunk(t, reader, cdMakePacket('D', []byte{0xE2}))
	cdPushChunk(t, reader, cdMakePacket('D', []byte("a")))
	reader.Close()
	driver.RunInputThread()

	// A pre-set exit event makes RunInputThread return after one chunk.
	exitDriver := NewWebDriver(nil)
	exitDriver.SetOutput(&bytes.Buffer{})
	exitReader := newCDInputReader(4)
	exitDriver.inputReader = exitReader
	cdPushChunk(t, exitReader, cdMakePacket('D', []byte("z")))
	close(exitDriver.exitEvent)
	exitDriver.RunInputThread()
	if exitReader.closeCalls.Load() != 1 {
		t.Errorf("exit reader closeCalls = %d, want 1", exitReader.closeCalls.Load())
	}
}

// ---------------------------------------------------------------------------
// drivers_byte_stream.go
// ---------------------------------------------------------------------------

func TestCoverageDriversByteStreamParser(t *testing.T) {
	// Nil parse function finishes immediately.
	nilParser := NewByteStreamParser[int](nil)
	tokens, err := nilParser.Feed(nil)
	if tokens != nil || err == nil {
		t.Errorf("nil parser Feed(nil) = %v, %v; want ParseError", tokens, err)
	}
	if !nilParser.IsEOF() {
		t.Error("nil parser IsEOF = false")
	}
	if _, err = nilParser.Feed([]byte("x")); err == nil {
		t.Error("Feed after EOF expected error")
	}

	// Parse function returning immediately: finished path.
	finished := NewByteStreamParser(func(p *ByteStreamParser[int], emit func(int)) error {
		emit(9)
		return nil
	})
	tokens, err = finished.Feed([]byte("abc"))
	if err != nil || !reflect.DeepEqual(tokens, []int{9}) {
		t.Errorf("finished Feed = %v, %v", tokens, err)
	}
	tokens, err = finished.Feed([]byte("abc"))
	if err != nil || len(tokens) != 0 {
		t.Errorf("finished second Feed = %v, %v", tokens, err)
	}

	// Read1 then emit then return nil; EOF while awaiting returns ParseError.
	readOne := NewByteStreamParser(func(p *ByteStreamParser[byte], emit func(byte)) error {
		value, parseErr := p.Read1()
		if parseErr != nil {
			return parseErr
		}
		emit(value)
		return nil
	})
	bytesOut, err := readOne.Feed([]byte("Z"))
	if err != nil || len(bytesOut) != 1 || bytesOut[0] != 'Z' {
		t.Errorf("readOne Feed = %q, %v", bytesOut, err)
	}

	readOneEOF := NewByteStreamParser(func(p *ByteStreamParser[byte], emit func(byte)) error {
		value, parseErr := p.Read1()
		if parseErr != nil {
			return parseErr
		}
		emit(value)
		return nil
	})
	if _, err = readOneEOF.Feed(nil); err == nil {
		t.Error("readOneEOF Feed(nil) expected ParseError")
	}
	if !readOneEOF.IsEOF() {
		t.Error("readOneEOF IsEOF = false")
	}

	// Parse function returning an error after a read propagates tokens and error.
	boom := errors.New("byte boom")
	readErr := NewByteStreamParser(func(p *ByteStreamParser[byte], emit func(byte)) error {
		value, parseErr := p.Read1()
		if parseErr != nil {
			return parseErr
		}
		emit(value)
		return boom
	})
	bytesOut, err = readErr.Feed(nil)
	if !errors.Is(err, boom) || len(bytesOut) != 1 || bytesOut[0] != 0 {
		t.Errorf("readErr Feed(nil) = %q, %v; want [0], boom", bytesOut, err)
	}

	// Read with a negative and zero count returns an empty slice immediately.
	negative := NewByteStreamParser(func(p *ByteStreamParser[int], emit func(int)) error {
		data, parseErr := p.Read(-1)
		if parseErr != nil {
			return parseErr
		}
		emit(len(data))
		data, parseErr = p.Read(0)
		if parseErr != nil {
			return parseErr
		}
		emit(len(data))
		return nil
	})
	tokens, err = negative.Feed([]byte("abc"))
	if err != nil || !reflect.DeepEqual(tokens, []int{0, 0}) {
		t.Errorf("negative Feed = %v, %v", tokens, err)
	}

	// Read across multiple feeds with remaining longer than the feed.
	chunks := NewByteStreamParser(func(p *ByteStreamParser[int], emit func(int)) error {
		data, parseErr := p.Read(3)
		if parseErr != nil {
			return parseErr
		}
		emit(len(data))
		data, parseErr = p.Read(2)
		if parseErr != nil {
			return parseErr
		}
		emit(len(data))
		return nil
	})
	tokens, err = chunks.Feed([]byte("ab"))
	if err != nil || len(tokens) != 0 {
		t.Errorf("chunks first Feed = %v, %v", tokens, err)
	}
	tokens, err = chunks.Feed([]byte("cdefg"))
	if err != nil || !reflect.DeepEqual(tokens, []int{3, 2}) {
		t.Errorf("chunks second Feed = %v, %v", tokens, err)
	}

	// Read1 loop over multiple bytes in one feed.
	three := NewByteStreamParser(func(p *ByteStreamParser[byte], emit func(byte)) error {
		for index := 0; index < 3; index++ {
			value, parseErr := p.Read1()
			if parseErr != nil {
				return parseErr
			}
			emit(value)
		}
		return nil
	})
	bytesOut, err = three.Feed([]byte("xyz"))
	if err != nil || string(bytesOut) != "xyz" {
		t.Errorf("three Feed = %q, %v", bytesOut, err)
	}

	// Parse error in a non-empty Feed.
	boom2 := NewByteStreamParser(func(p *ByteStreamParser[byte], emit func(byte)) error {
		_, _ = p.Read1()
		return boom
	})
	if _, err = boom2.Feed([]byte("q")); !errors.Is(err, boom) {
		t.Errorf("boom2 Feed = %v, want boom", err)
	}

	// EOF with a parser that requests another read returns drained tokens
	// with a nil error.
	loopParser := NewByteStreamParser(func(p *ByteStreamParser[byte], emit func(byte)) error {
		for {
			value, parseErr := p.Read1()
			if parseErr != nil {
				return parseErr
			}
			emit(value)
		}
	})
	bytesOut, err = loopParser.Feed(nil)
	if err != nil || len(bytesOut) != 1 || bytesOut[0] != 0 {
		t.Errorf("loopParser Feed(nil) = %q, %v; want [0], nil", bytesOut, err)
	}
	// Stop the parse goroutine by delivering an error to its pending read.
	loopParser.responses <- byteStreamReadResponse{err: errors.New("stop")}
	select {
	case <-loopParser.done:
	case <-time.After(time.Second):
		t.Error("loop parser goroutine did not finish")
	}

	// Error helpers.
	if !byteStreamParseErrorIsEOF(NewParseEOF()) {
		t.Error("byteStreamParseErrorIsEOF(ParseEOF) = false")
	}
	if byteStreamParseErrorIsEOF(NewParseError("x")) || byteStreamParseErrorIsEOF(nil) {
		t.Error("byteStreamParseErrorIsEOF non-EOF = true")
	}

	// byteStreamFromBytes lengths.
	if got := byteStreamFromBytes([]byte{1, 2, 3, 4}); got != 0x01020304 {
		t.Errorf("byteStreamFromBytes(4) = %x", got)
	}
	if got := byteStreamFromBytes([]byte{0x09, 1, 2, 3, 4}); got != 0x01020304 {
		t.Errorf("byteStreamFromBytes(5) = %x", got)
	}
	if got := byteStreamFromBytes([]byte{0x01, 0x02}); got != 0x0102 {
		t.Errorf("byteStreamFromBytes(2) = %x", got)
	}
	if got := byteStreamFromBytes(nil); got != 0 {
		t.Errorf("byteStreamFromBytes(nil) = %d", got)
	}

	// byteStreamDecodeType.
	if got := byteStreamDecodeType('D'); got != "D" {
		t.Errorf("decode type D = %q", got)
	}
	if got := byteStreamDecodeType(0xFF); got != "" {
		t.Errorf("decode type 0xFF = %q, want empty", got)
	}
	if got := byteStreamDecodeType(0xC3); got != "" {
		t.Errorf("decode type 0xC3 = %q, want empty", got)
	}
}

func TestCoverageDriversByteStreamPackets(t *testing.T) {
	stream := NewByteStream()
	if stream.IsEOF() {
		t.Error("fresh ByteStream IsEOF = true")
	}
	data := append(cdMakePacket('D', nil), cdMakePacket('M', []byte("meta"))...)
	data = append(data, cdMakePacket(0xFF, []byte("raw"))...)
	packets, err := stream.Feed(data)
	if err != nil {
		t.Fatalf("ByteStream.Feed: %v", err)
	}
	if len(packets) != 3 {
		t.Fatalf("packets = %+v", packets)
	}
	if packets[0].Type != "D" || len(packets[0].Payload) != 0 {
		t.Errorf("empty packet = %+v", packets[0])
	}
	if packets[1].Type != "M" || string(packets[1].Payload) != "meta" {
		t.Errorf("meta packet = %+v", packets[1])
	}
	if packets[2].Type != "" || string(packets[2].Payload) != "raw" {
		t.Errorf("invalid UTF-8 type packet = %+v", packets[2])
	}

	// Partial header followed by EOF (short size bytes).
	partial := NewByteStream()
	packets, err = partial.Feed([]byte{'D', 0, 0})
	if err != nil || len(packets) != 0 {
		t.Errorf("partial Feed = %+v, %v", packets, err)
	}
	packets, err = partial.Feed(nil)
	if err == nil {
		t.Errorf("partial Feed(nil) expected ParseError, got packets %+v", packets)
	}
	if !partial.IsEOF() {
		t.Error("partial IsEOF = false")
	}
	if _, err = partial.Feed(nil); err == nil {
		t.Error("ByteStream Feed after EOF expected error")
	}

	// Partial payload then EOF.
	partialPayload := NewByteStream()
	header := cdMakePacket('D', []byte("hello"))
	packets, err = partialPayload.Feed(header[:7]) // header + 2 payload bytes
	if err != nil || len(packets) != 0 {
		t.Errorf("partial payload Feed = %+v, %v", packets, err)
	}
	packets, err = partialPayload.Feed(nil)
	if err == nil {
		t.Errorf("partial payload EOF expected ParseError, got packets %+v", packets)
	}
}

// ---------------------------------------------------------------------------
// drivers_input_reader.go
// ---------------------------------------------------------------------------

func cdDrainClosed(t *testing.T, reader InputReader) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-reader.Chunks():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("chunks channel was not closed")
		}
	}
}

func TestCoverageDriversInputReaderTimeouts(t *testing.T) {
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader := NewInputReaderFromFile(readEnd, 0.02, true)
	defer readEnd.Close()
	defer writeEnd.Close()

	// Timeout emission path (emitTimeouts=true).
	select {
	case chunk, ok := <-reader.Chunks():
		if !ok {
			t.Fatal("reader closed before timeout chunk")
		}
		if len(chunk) != 0 {
			t.Errorf("timeout chunk = %q, want empty", chunk)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for timeout chunk")
	}

	// Data path resets the timer.
	if _, err = writeEnd.WriteString("ab"); err != nil {
		t.Fatal(err)
	}
	select {
	case chunk, ok := <-reader.Chunks():
		if !ok || string(chunk) != "ab" {
			t.Errorf("chunk = %q (ok=%v), want ab", chunk, ok)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for data chunk")
	}

	reader.Close()
	reader.Close() // idempotent
	cdDrainClosed(t, reader)

	// Repeatedly race data against a tiny timeout to exercise the timer-drain
	// branch when the timer has already fired.
	readEndRace, writeEndRace, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	racer := NewInputReaderFromFile(readEndRace, 0.000001, true)
	deadline := time.After(2 * time.Second)
	dataChunks := 0
	for index := 0; index < 40; index++ {
		if _, err := writeEndRace.WriteString("x"); err != nil {
			t.Fatalf("write: %v", err)
		}
		for dataChunks <= index {
			select {
			case chunk, ok := <-racer.Chunks():
				if !ok {
					t.Fatal("racer closed before data")
				}
				if len(chunk) > 0 {
					dataChunks++
				}
			case <-deadline:
				t.Fatal("timed out waiting for racer data")
			}
		}
	}
	racer.Close()
	cdDrainClosed(t, racer)
	_ = readEndRace.Close()
	_ = writeEndRace.Close()
}

func TestCoverageDriversInputReaderDefaultsAndErrors(t *testing.T) {
	// timeouts <= 0 default to 0.1s.
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = writeEnd.Close(); err != nil {
		t.Fatal(err)
	}
	reader := newFileInputReader(readEnd, 0, false)
	cdDrainClosed(t, reader)
	reader.Close()
	if err = readEnd.Close(); err != nil {
		t.Fatal(err)
	}

	// Nil receiver Close is a no-op.
	var nilReader *fileInputReader
	nilReader.Close()

	// Read error path: a file that is already closed.
	closedFile, err := os.CreateTemp(t.TempDir(), "closed-input-*")
	if err != nil {
		t.Fatal(err)
	}
	if err = closedFile.Close(); err != nil {
		t.Fatal(err)
	}
	closedReader := NewInputReaderFromFile(closedFile, 0.01, false)
	cdDrainClosed(t, closedReader)
	closedReader.Close()

	// Close while data is buffered and nobody is consuming chunks.
	readEnd2, writeEnd2, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader2 := NewInputReaderFromFile(readEnd2, 1, false)
	if _, err = writeEnd2.WriteString("data"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	reader2.Close()
	cdDrainClosed(t, reader2)
	if err = readEnd2.Close(); err != nil {
		t.Fatal(err)
	}
	if err = writeEnd2.Close(); err != nil {
		t.Fatal(err)
	}

	// Close while a timeout chunk is being sent (nobody consuming chunks).
	readEnd3, writeEnd3, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	timeoutReader := NewInputReaderFromFile(readEnd3, 0.005, true)
	time.Sleep(30 * time.Millisecond)
	timeoutReader.Close()
	cdDrainClosed(t, timeoutReader)
	if err = readEnd3.Close(); err != nil {
		t.Fatal(err)
	}
	if err = writeEnd3.Close(); err != nil {
		t.Fatal(err)
	}

	// Close while the read goroutine still has more data to deliver.
	bigPath := filepath.Join(t.TempDir(), "big-input.txt")
	if err = os.WriteFile(bigPath, bytes.Repeat([]byte("a"), 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	bigFile, err := os.Open(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	defer bigFile.Close()
	bigReader := NewInputReaderFromFile(bigFile, 1, false)
	time.Sleep(30 * time.Millisecond)
	bigReader.Close()
	cdDrainClosed(t, bigReader)
}

// ---------------------------------------------------------------------------
// drivers_writer_thread.go
// ---------------------------------------------------------------------------

type cdFdWriter struct{ buf bytes.Buffer }

func (w *cdFdWriter) Write(p []byte) (int, error) { return w.buf.Write(p) }
func (w *cdFdWriter) Fd() uintptr                 { return 7 }

type cdFilenoWriter struct{ buf bytes.Buffer }

func (w *cdFilenoWriter) Write(p []byte) (int, error) { return w.buf.Write(p) }
func (w *cdFilenoWriter) Fileno() int                 { return 9 }

type cdPlainWriter struct{ buf bytes.Buffer }

func (w *cdPlainWriter) Write(p []byte) (int, error) { return w.buf.Write(p) }

type cdFlushWriter struct{ flushed bool }

func (w *cdFlushWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *cdFlushWriter) Flush()                      { w.flushed = true }

type cdFlushErrWriter struct{ flushed bool }

func (w *cdFlushErrWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *cdFlushErrWriter) Flush() error                { w.flushed = true; return errors.New("flush failed") }

type cdBlockingWriter struct {
	gate    chan struct{}
	entered chan struct{}
	once    sync.Once
	mu      sync.Mutex
	buf     bytes.Buffer
}

func (w *cdBlockingWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.entered) })
	<-w.gate
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *cdBlockingWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestCoverageDriversWriterThreadExtras(t *testing.T) {
	// Nil receiver and nil file safety.
	var nilWriter *txwriterthread.WriterThread
	nilWriter.Write("ignored")
	nilWriter.Start()
	nilWriter.Stop()
	nilWriter.StopAndWait()
	if nilWriter.Fileno() != -1 {
		t.Errorf("nil Fileno = %d, want -1", nilWriter.Fileno())
	}
	if !nilWriter.Isatty() {
		t.Error("nil Isatty = false, want true")
	}
	nilWriter.Flush()

	zero := &txwriterthread.WriterThread{}
	if zero.Fileno() != -1 {
		t.Errorf("zero Fileno = %d, want -1", zero.Fileno())
	}
	zero.FlushFile()
	zero.WriteText("ignored")

	// Fileno variants.
	if got := txwriterthread.NewWriterThread(&cdFdWriter{}).Fileno(); got != 7 {
		t.Errorf("Fd writer Fileno = %d, want 7", got)
	}
	if got := txwriterthread.NewWriterThread(&cdFilenoWriter{}).Fileno(); got != 9 {
		t.Errorf("Fileno writer Fileno = %d, want 9", got)
	}
	if got := txwriterthread.NewWriterThread(&cdPlainWriter{}).Fileno(); got != -1 {
		t.Errorf("plain writer Fileno = %d, want -1", got)
	}
	tmp, err := os.CreateTemp(t.TempDir(), "wt-*")
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	if got := txwriterthread.NewWriterThread(tmp).Fileno(); got != int(tmp.Fd()) {
		t.Errorf("os.File Fileno = %d, want %d", got, int(tmp.Fd()))
	}
	if got := (&txwriterthread.WriterThread{File: nil}).Fileno(); got != -1 {
		t.Errorf("nil file Fileno = %d, want -1", got)
	}

	// Flush variants.
	flushWriter := &cdFlushWriter{}
	wt := txwriterthread.NewWriterThread(flushWriter)
	wt.Start()
	wt.Write("a")
	wt.Stop()
	if !flushWriter.flushed {
		t.Error("Flush() writer was not flushed")
	}
	flushErrWriter := &cdFlushErrWriter{}
	wtErr := txwriterthread.NewWriterThread(flushErrWriter)
	wtErr.Start()
	wtErr.Write("b")
	wtErr.Stop()
	if !flushErrWriter.flushed {
		t.Error("Flush() error writer was not flushed")
	}

	// StopAndWait drains.
	var buffer bytes.Buffer
	wtWait := txwriterthread.NewWriterThread(&buffer)
	wtWait.Start()
	wtWait.Write("x")
	wtWait.StopAndWait()
	if buffer.String() != "x" {
		t.Errorf("StopAndWait buffer = %q, want x", buffer.String())
	}

	// Stop before Start is a no-op and idempotent.
	wtNotStarted := txwriterthread.NewWriterThread(&buffer)
	wtNotStarted.Stop()
	wtNotStarted.StopAndWait()

	// Writes after Stop are dropped.
	var stoppedBuffer bytes.Buffer
	stoppedWriter := txwriterthread.NewWriterThread(&stoppedBuffer)
	stoppedWriter.Start()
	stoppedWriter.Write("before")
	stoppedWriter.Stop()
	stoppedWriter.Write("after")
	if stoppedBuffer.String() != "before" {
		t.Errorf("stopped writer buffer = %q, want before", stoppedBuffer.String())
	}

	// Repeatedly race Stop with a queued write to exercise the run stop-drain
	// branch as well as the normal queue branch.
	for iteration := 0; iteration < 40; iteration++ {
		gate := make(chan struct{})
		blocker := &cdBlockingWriter{gate: gate, entered: make(chan struct{})}
		wt := txwriterthread.NewWriterThread(blocker)
		wt.Start()
		wt.Write("first")
		select {
		case <-blocker.entered:
		case <-time.After(time.Second):
			t.Fatal("blocking writer was not entered")
		}
		wt.Write("second")
		stopDone := make(chan struct{})
		go func() {
			wt.Stop()
			close(stopDone)
		}()
		select {
		case <-wt.StopCh:
		case <-time.After(time.Second):
			t.Fatal("Stop did not close stop channel")
		}
		close(gate)
		select {
		case <-stopDone:
		case <-time.After(2 * time.Second):
			t.Fatal("Stop did not return")
		}
		if got := blocker.String(); got != "firstsecond" {
			t.Fatalf("iteration %d output = %q, want firstsecond", iteration, got)
		}
	}
}

// ---------------------------------------------------------------------------
// drivers_headless.go and drivers_linux_inline.go
// ---------------------------------------------------------------------------

func TestCoverageDriversHeadlessExtras(t *testing.T) {
	t.Setenv("COLUMNS", "")
	t.Setenv("LINES", "")
	driver := NewHeadlessDriver(nil)
	driver.Write("ignored")
	driver.DisableInput()
	driver.StopApplicationMode()
	driver.StartApplicationMode() // nil app: SendMessage is a no-op
	size := driver.GetTerminalSize()
	if size.Width <= 0 || size.Height <= 0 {
		t.Errorf("GetTerminalSize = %v, want positive", size)
	}
}

type cdPlatformHooks struct {
	terminalSize  func(fd int) (int, int, bool)
	isTerminal    func(fd int) bool
	getTermios    func(fd int) (*driverTermiosAttrs, error)
	setTermios    func(fd int, attrs *driverTermiosAttrs) error
	patchTermios  func(attrs *driverTermiosAttrs)
	tcFlush       func(fd int)
	installResize func(handler func()) func()
}

func cdSetPlatformHooks(t *testing.T, hooks cdPlatformHooks) {
	t.Helper()
	original := cdPlatformHooks{
		terminalSize:  platformTerminalSize,
		isTerminal:    platformIsTerminal,
		getTermios:    platformGetTermios,
		setTermios:    platformSetTermios,
		patchTermios:  platformPatchTermios,
		tcFlush:       platformTCFlushInput,
		installResize: platformInstallResizeHandler,
	}
	t.Cleanup(func() {
		platformTerminalSize = original.terminalSize
		platformIsTerminal = original.isTerminal
		platformGetTermios = original.getTermios
		platformSetTermios = original.setTermios
		platformPatchTermios = original.patchTermios
		platformTCFlushInput = original.tcFlush
		platformInstallResizeHandler = original.installResize
	})
	if hooks.terminalSize != nil {
		platformTerminalSize = hooks.terminalSize
	}
	if hooks.isTerminal != nil {
		platformIsTerminal = hooks.isTerminal
	}
	if hooks.getTermios != nil {
		platformGetTermios = hooks.getTermios
	}
	if hooks.setTermios != nil {
		platformSetTermios = hooks.setTermios
	}
	if hooks.patchTermios != nil {
		platformPatchTermios = hooks.patchTermios
	}
	if hooks.tcFlush != nil {
		platformTCFlushInput = hooks.tcFlush
	}
	if hooks.installResize != nil {
		platformInstallResizeHandler = hooks.installResize
	}
}

func TestCoverageDriversLinuxInlineWriteAndMouse(t *testing.T) {
	outFile, err := os.CreateTemp(t.TempDir(), "inline-*")
	if err != nil {
		t.Fatal(err)
	}
	defer outFile.Close()
	path := outFile.Name()

	driver := NewLinuxInlineDriver(nil)
	driver.file = outFile
	if !driver.IsInline() || driver.IsHeadless() || driver.IsWeb() {
		t.Error("LinuxInlineDriver flags incorrect")
	}
	driver.enableBracketedPaste()
	driver.disableBracketedPaste()
	driver.enableMouseSupport()
	driver.disableMouseSupport()
	driver.Write("plain")
	driver.Flush()
	if err = outFile.Sync(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"\x1b[?2004h",
		"\x1b[?2004l",
		"\x1b[?1000h",
		"\x1b[?1003h",
		"\x1b[?1015h",
		"\x1b[?1006h",
		"\x1b[?1000l",
		"plain",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("inline output missing %q: %q", want, text)
		}
	}

	// Mouse disabled: mouse helpers emit nothing.
	noMouseFile, err := os.CreateTemp(t.TempDir(), "inline-nomouse-*")
	if err != nil {
		t.Fatal(err)
	}
	defer noMouseFile.Close()
	noMouse := NewLinuxInlineDriver(nil, WithDriverMouse(false))
	noMouse.file = noMouseFile
	noMouse.enableMouseSupport()
	noMouse.disableMouseSupport()
	if err := noMouseFile.Sync(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(noMouseFile.Name()); err != nil || len(data) != 0 {
		t.Errorf("no-mouse output = %q, %v; want empty", data, err)
	}

	// Nil file safety.
	driver.file = nil
	driver.Write("ignored")
	driver.Flush()

	// Sync mode request: Apple_Terminal suppresses the sequence.
	outFile.Truncate(0)
	if _, err := outFile.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	driver.file = outFile
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	driver.requestTerminalSyncModeSupport()
	if err := outFile.Sync(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); len(data) != 0 {
		t.Errorf("Apple_Terminal sync output = %q, want empty", data)
	}
	t.Setenv("TERM_PROGRAM", "Other")
	driver.requestTerminalSyncModeSupport()
	if err := outFile.Sync(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "\033[?2026$p") {
		t.Errorf("sync request output = %q", data)
	}
}

func TestCoverageDriversLinuxInlineSizeAndInput(t *testing.T) {
	t.Setenv("COLUMNS", "")
	t.Setenv("LINES", "")
	cdSetPlatformHooks(t, cdPlatformHooks{
		terminalSize: func(fd int) (int, int, bool) { return 77, 22, true },
		isTerminal:   func(fd int) bool { return true },
	})

	app := NewTextualApp(WithAppInlinePadding(0))
	driver := NewLinuxInlineDriver(app)
	driver.file = nil
	if size := driver.GetTerminalSize(); size != (txgeom.Size{Width: 77, Height: 22}) {
		t.Errorf("GetTerminalSize = %v, want 77x22", size)
	}

	// sendSizeEvent without app only writes the clear sequence.
	nilApp := NewLinuxInlineDriver(nil)
	// Use a temp file since Write targets *os.File.
	clearFile, err := os.CreateTemp(t.TempDir(), "inline-clear-*")
	if err != nil {
		t.Fatal(err)
	}
	defer clearFile.Close()
	nilApp.file = clearFile
	nilApp.sendSizeEvent(true)
	if err := clearFile.Sync(); err != nil {
		t.Fatal(err)
	}
	clearData, _ := os.ReadFile(clearFile.Name())
	if string(clearData) != "\x1b[2J" {
		t.Errorf("nil-app sendSizeEvent(true) = %q", clearData)
	}
	nilApp.sendSizeEvent(false)

	// sendSizeEvent posts a Resize for an app.
	atDrain(app)
	driver.sendSizeEvent(true)
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("sendSizeEvent messages = %+v", items)
	}
	if resize, ok := items[0].(*Resize); !ok || resize.Size != (txgeom.Size{Width: 77, Height: 22}) {
		t.Errorf("sendSizeEvent message = %T %+v", items[0], items[0])
	}

	// RunInputThread with UTF-8 split across chunks and a cursor position report.
	reader := newCDInputReader(16)
	driver.inputReader = nil
	cdPushChunk(t, reader, append([]byte("a"), 0xE2))
	cdPushChunk(t, reader, append([]byte{0x82, 0xAC, 'b'}, []byte("\x1b[5;10R")...))
	cdPushChunk(t, reader, nil) // empty chunk -> Tick
	reader.Close()
	driver.RunInputThread(reader)
	origin := driver.CursorOrigin()
	if origin == nil || *origin != (txgeom.Offset{X: 9, Y: 4}) {
		t.Errorf("cursor origin = %v, want (9,4)", origin)
	}
	keys := 0
	for _, item := range atDrain(app) {
		if key, ok := item.(*Key); ok {
			keys++
			_ = key
		}
	}
	if keys != 3 {
		t.Errorf("key events = %d, want 3 (a, euro, b)", keys)
	}

	// exitEvent set during a chunk breaks out of the loop.
	exitDriver := NewLinuxInlineDriver(app)
	exitDriver.file = nil
	exitReader := newCDInputReader(16)
	cdPushChunk(t, exitReader, []byte("a"))
	cdPushChunk(t, exitReader, []byte("b"))
	exitReader.Close()
	exitDriver.exitEvent.Set()
	atDrain(app)
	exitDriver.RunInputThread(exitReader)
	keys = 0
	for _, item := range atDrain(app) {
		if _, ok := item.(*Key); ok {
			keys++
		}
	}
	if keys != 1 {
		t.Errorf("exitEvent keys = %d, want 1", keys)
	}
}

func TestCoverageDriversLinuxInlineTickEvents(t *testing.T) {
	originalDelay := xtermEscapeDelay
	xtermEscapeDelay = 2 * time.Millisecond
	t.Cleanup(func() { xtermEscapeDelay = originalDelay })

	driver := NewLinuxInlineDriver(nil)
	driver.file = nil
	reader := newCDInputReader(8)
	done := make(chan struct{})
	go func() {
		driver.RunInputThread(reader)
		close(done)
	}()
	cdPushChunk(t, reader, []byte("\x1b"))
	time.Sleep(25 * time.Millisecond)
	cdPushChunk(t, reader, nil) // triggers Tick, emitting the Escape key
	time.Sleep(25 * time.Millisecond)
	reader.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunInputThread did not exit after tick")
	}
}

func TestCoverageDriversLinuxInlineApplicationMode(t *testing.T) {
	t.Setenv("COLUMNS", "")
	t.Setenv("LINES", "")
	t.Setenv("TERM_PROGRAM", "Other")

	tmpDir := t.TempDir()
	outPath := filepath.Join(tmpDir, "inline-app.out")
	outFile, err := os.OpenFile(outPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer outFile.Close()

	var (
		patchedCount int
		setCalls     []*driverTermiosAttrs
		flushCalls   int
		resizeStop   int
		resizeFunc   func()
	)
	cdSetPlatformHooks(t, cdPlatformHooks{
		terminalSize: func(fd int) (int, int, bool) { return 91, 31, true },
		isTerminal:   func(fd int) bool { return true },
		getTermios: func(fd int) (*driverTermiosAttrs, error) {
			return &driverTermiosAttrs{raw: "attrs"}, nil
		},
		setTermios: func(fd int, attrs *driverTermiosAttrs) error {
			setCalls = append(setCalls, attrs)
			return nil
		},
		patchTermios: func(attrs *driverTermiosAttrs) { patchedCount++ },
		tcFlush:      func(fd int) { flushCalls++ },
		installResize: func(handler func()) func() {
			resizeFunc = handler
			return func() { resizeStop++ }
		},
	})

	app := NewTextualApp(WithAppInlinePadding(2))
	driver := NewLinuxInlineDriver(app)
	driver.file = outFile
	driver.StartApplicationMode()

	if resizeFunc == nil {
		t.Fatal("StartApplicationMode did not install a resize handler")
	}
	if patchedCount != 1 {
		t.Errorf("patchTermios calls = %d, want 1", patchedCount)
	}
	if driver.attrsBefore == nil {
		t.Error("attrsBefore was not captured")
	}
	in := driver.inputTTY
	if in != (platformIsTerminal(driver.fileno)) {
		t.Errorf("inputTTY = %v, want %v", in, platformIsTerminal(driver.fileno))
	}

	// Invoking the resize handler clears and posts a size event.
	atDrain(app)
	resizeFunc()
	items := atDrain(app)
	if len(items) != 1 {
		t.Fatalf("resize handler messages = %+v", items)
	}
	if resize, ok := items[0].(*Resize); !ok || resize.Size != (txgeom.Size{Width: 91, Height: 31}) {
		t.Errorf("resize handler message = %T %+v", items[0], items[0])
	}

	// A second call to sendSizeEvent(false) posts without clearing.
	driver.sendSizeEvent(false)
	if got := len(atDrain(app)); got != 1 {
		t.Errorf("sendSizeEvent(false) messages = %d, want 1", got)
	}

	driver.StopApplicationMode()
	if resizeStop != 1 {
		t.Errorf("resize stop calls = %d, want 1", resizeStop)
	}
	if flushCalls != 1 {
		t.Errorf("tc flush calls = %d, want 1", flushCalls)
	}
	if len(setCalls) < 2 {
		// one patch apply + one restore
		t.Errorf("setTermios calls = %d, want at least 2", len(setCalls))
	}
	if last := setCalls[len(setCalls)-1]; last != driver.attrsBefore {
		t.Errorf("last setTermios = %v, want attrsBefore %v", last, driver.attrsBefore)
	}
	if err = outFile.Sync(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"\x1b[?25l",
		"\033[?1004h",
		"\x1b[>1u",
		"\n\n",
		"\033[?2026$p",
		"\x1b[?2004h",
		"\x1b[2J",
		"\x1b[?2004l",
		"\x1b[<u",
		"\x1b[J",
		"\x1b[?25h",
		"\033[?1004l",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("inline application output missing %q: %q", want, text)
		}
	}

	// DisableInput when the exit event is already set returns immediately.
	before := flushCalls
	driver.exitEvent.Set()
	driver.DisableInput()
	if flushCalls != before {
		t.Errorf("DisableInput while exit set flushed input (%d -> %d)", before, flushCalls)
	}
	driver.exitEvent.Clear()

	// DisableInput with a stopResize callback and no reader/thread.
	stopped := 0
	driver.stopResize = func() { stopped++ }
	driver.inputReader = nil
	driver.keyThreadDone = nil
	driver.DisableInput()
	if stopped != 1 {
		t.Errorf("stopResize calls = %d, want 1", stopped)
	}
}

func TestCoverageDriversLinuxInlineNoTermios(t *testing.T) {
	t.Setenv("COLUMNS", "")
	t.Setenv("LINES", "")
	t.Setenv("TERM_PROGRAM", "Other")
	cdSetPlatformHooks(t, cdPlatformHooks{
		terminalSize: func(fd int) (int, int, bool) { return 50, 20, true },
		getTermios: func(fd int) (*driverTermiosAttrs, error) {
			return nil, errors.New("no termios")
		},
	})

	outFile, err := os.CreateTemp(t.TempDir(), "inline-noterm-*")
	if err != nil {
		t.Fatal(err)
	}
	defer outFile.Close()

	driver := NewLinuxInlineDriver(nil)
	driver.file = outFile
	driver.StartApplicationMode()
	if driver.attrsBefore != nil {
		t.Error("attrsBefore should be nil when getTermios fails")
	}
	driver.StopApplicationMode()
	if driver.attrsBefore != nil {
		t.Error("attrsBefore changed after StopApplicationMode")
	}
	if err := outFile.Sync(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(outFile.Name())
	if strings.Contains(string(data), "\x1b[?25h") {
		t.Errorf("cursor show written without attrsBefore: %q", data)
	}
}

// ---------------------------------------------------------------------------
// logging.go
// ---------------------------------------------------------------------------

type cdLogSink struct {
	mu       sync.Mutex
	levels   []slog.Level
	messages []string
}

func (s *cdLogSink) Log(level slog.Level, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.levels = append(s.levels, level)
	s.messages = append(s.messages, message)
}

func TestCoverageDriversLoggingHandler(t *testing.T) {
	// TextualHandler with no active app and no outputs discards records.
	handler := NewTextualHandler(false, false)
	handler.Stderr = false
	handler.Stdout = false
	handler.Level = slog.LevelDebug
	if !handler.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("Enabled(debug) = false")
	}
	handler.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "discarded", 0))

	// AppLogHandler writes to the configured writer with attributes/groups.
	var buf bytes.Buffer
	app := NewTextualApp(WithAppLogWriter(&buf), WithAppLogLevel(slog.LevelDebug))
	if app.SlogLogger() == nil {
		t.Fatal("SlogLogger() = nil")
	}
	logger := app.SlogLogger()
	if !logger.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("default app logger does not allow debug")
	}
	logger.Debug("hello", "b", 2, "a", "x")
	if got := buf.String(); !strings.Contains(got, "hello") || !strings.Contains(got, "a=x") || !strings.Contains(got, "b=2") {
		t.Errorf("writer output = %q", got)
	}
	buf.Reset()
	child := logger.With("pre", "p").WithGroup("grp")
	child.Info("nested", "k", "v")
	if got := buf.String(); !strings.Contains(got, "grp.pre=p") || !strings.Contains(got, "grp.k=v") {
		t.Errorf("child output = %q", got)
	}
	// Below level records are dropped.
	buf.Reset()
	app2 := NewTextualApp(WithAppLogWriter(&buf), WithAppLogLevel(slog.LevelError))
	app2.SlogLogger().Info("ignored")
	if buf.Len() != 0 {
		t.Errorf("below-level output = %q", buf.String())
	}

	// Devtools LogSink receives formatted messages and levels.
	sink := &cdLogSink{}
	app.SetLogSink(sink)
	app.SlogLogger().Warn("to-sink", "n", 1)
	if len(sink.messages) != 1 || !strings.Contains(sink.messages[0], "to-sink") || sink.levels[0] != slog.LevelWarn {
		t.Errorf("sink = %v levels=%v", sink.messages, sink.levels)
	}
	// Clearing the sink stops forwarding.
	app.SetLogSink(nil)
	app.SlogLogger().Info("no-sink")
	if len(sink.messages) != 1 {
		t.Errorf("sink received after clear: %v", sink.messages)
	}

	// TEXTUAL_LOG fallback writes to a file when no writer is set.
	logPath := filepath.Join(t.TempDir(), "app.log")
	oldLogFile := LogFile
	LogFile = &logPath
	fileApp := NewTextualApp(WithAppLogLevel(slog.LevelDebug))
	fileApp.SlogLogger().Info("file-line", "z", 1)
	LogFile = oldLogFile
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", logPath, err)
	}
	if !strings.Contains(string(data), "file-line") || !strings.Contains(string(data), "z=1") {
		t.Errorf("log file = %q", string(data))
	}

	// WithAttrs/WithGroup on AppLogHandler preserve configuration.
	base := NewAppLogHandler(app, &buf, slog.LevelDebug)
	buf.Reset()
	h := base.WithAttrs([]slog.Attr{slog.String("a", "1")}).WithGroup("g")
	if got := h.WithGroup(""); got != h {
		t.Errorf("WithGroup with empty group returned a new handler")
	}
	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "m", 0)
	rec.AddAttrs(slog.String("b", "2"))
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := buf.String(); !strings.Contains(got, "g.a=1") || !strings.Contains(got, "g.b=2") {
		t.Errorf("grouped handler output = %q", got)
	}

	// TextualHandler routes to the active app's SlogLogger.
	buf.Reset()
	app.SetSlogLogger(slog.New(NewAppLogHandler(app, &buf, slog.LevelDebug)))
	th := NewTextualHandler(false, false)
	th.Level = slog.LevelDebug
	ctx := txappctx.WithActiveApp(context.Background(), app)
	th.Emit(ctx, "via-active-app")
	if !strings.Contains(buf.String(), "via-active-app") {
		t.Errorf("active app output = %q", buf.String())
	}
}

// ---------------------------------------------------------------------------
// lazy.go
// ---------------------------------------------------------------------------

type cdLazyHost struct {
	DOMNode
	mu        sync.Mutex
	mounted   []any
	removed   []any
	mountErr  error
	removeErr error
}

func newCDLazyHost() *cdLazyHost {
	host := &cdLazyHost{}
	host.Init(host, nil)
	return host
}

func (h *cdLazyHost) MountNode(node any, after any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mounted = append(h.mounted, node)
	return h.mountErr
}

func (h *cdLazyHost) RemoveNode(node any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removed = append(h.removed, node)
	return h.removeErr
}

func (h *cdLazyHost) snapshot() (mounted, removed []any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]any(nil), h.mounted...), append([]any(nil), h.removed...)
}

type cdPlainLazyHost struct {
	mounted []any
}

func (h *cdPlainLazyHost) MountNode(node any, after any) error {
	h.mounted = append(h.mounted, node)
	return nil
}

func (h *cdPlainLazyHost) RemoveNode(node any) error { return nil }

// cdDispatchAfterRefresh processes the next queued message on pump and then
// flushes after-refresh callbacks, mirroring what the message loop does when
// an InvokeLater message is processed with an empty queue.
func cdDispatchAfterRefresh(t *testing.T, pump *MessagePump) {
	t.Helper()
	message, err := pump.getMessage()
	if err != nil {
		t.Fatalf("getMessage: %v", err)
	}
	if err := pump.DispatchMessage(message); err != nil {
		t.Fatalf("DispatchMessage: %v", err)
	}
	pump.flushAfterRefresh()
}

// cdDrainNextCallbacks flushes CallNext callbacks, waiting for timer-driven
// callbacks (RevealChildren uses a 20ms timer between children).
func cdDrainNextCallbacks(t *testing.T, pump *MessagePump, limit int) {
	t.Helper()
	for index := 0; index < limit; index++ {
		if !pump.hasPendingCallbacks() {
			deadline := time.Now().Add(time.Second)
			for time.Now().Before(deadline) && !pump.hasPendingCallbacks() {
				time.Sleep(2 * time.Millisecond)
			}
		}
		if !pump.hasPendingCallbacks() {
			return
		}
		pump.flushNextCallbacks()
	}
}

func TestCoverageDriversLazyMount(t *testing.T) {
	// Success: mounts the replacement after the lazy widget and removes lazy.
	host := newCDLazyHost()
	lazy := NewLazy("replacement")
	if err := host.AddChild(lazy); err != nil {
		t.Fatal(err)
	}
	lazy.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &lazy.MessagePump)
	mounted, removed := host.snapshot()
	if !reflect.DeepEqual(mounted, []any{"replacement"}) {
		t.Errorf("mounted = %v, want [replacement]", mounted)
	}
	if len(removed) != 1 || removed[0] != lazy {
		t.Errorf("removed = %v, want [lazy]", removed)
	}

	// Parent is not a LazyMountHost.
	domParent := &DOMNode{}
	domParent.Init(domParent, nil)
	lazyNoHost := NewLazy("x")
	if err := domParent.AddChild(lazyNoHost); err != nil {
		t.Fatal(err)
	}
	lazyNoHost.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &lazyNoHost.MessagePump)

	// MountNode error aborts before remove.
	errHost := newCDLazyHost()
	errHost.mountErr = errors.New("mount failed")
	lazyErr := NewLazy("x")
	if err := errHost.AddChild(lazyErr); err != nil {
		t.Fatal(err)
	}
	lazyErr.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &lazyErr.MessagePump)
	mounted, removed = errHost.snapshot()
	if len(mounted) != 1 || len(removed) != 0 {
		t.Errorf("mount error mounted=%v removed=%v", mounted, removed)
	}

	// RemoveNode error is ignored.
	removeHost := newCDLazyHost()
	removeHost.removeErr = errors.New("remove failed")
	lazyRemove := NewLazy("x")
	if err := removeHost.AddChild(lazyRemove); err != nil {
		t.Fatal(err)
	}
	lazyRemove.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &lazyRemove.MessagePump)
	mounted, removed = removeHost.snapshot()
	if len(mounted) != 1 || len(removed) != 1 {
		t.Errorf("remove error mounted=%v removed=%v", mounted, removed)
	}
}

func TestCoverageDriversReveal(t *testing.T) {
	// RevealChildren mount error aborts the sequence.
	errHost := newCDLazyHost()
	errHost.mountErr = errors.New("mount failed")
	reveal := NewReveal("unused")
	reveal.RevealChildren(errHost, []any{"a", "b"})
	cdDrainNextCallbacks(t, &errHost.MessagePump, 1)
	mounted, _ := errHost.snapshot()
	if len(mounted) != 1 {
		t.Errorf("mount error mounted = %v, want 1 entry", mounted)
	}

	// RevealChildren success with multiple widgets exercises the 20ms timer.
	host := newCDLazyHost()
	reveal.RevealChildren(host, []any{"a", "b", "c"})
	cdDrainNextCallbacks(t, &host.MessagePump, 3)
	mounted, _ = host.snapshot()
	if !reflect.DeepEqual(mounted, []any{"a", "b", "c"}) {
		t.Errorf("sequential mounted = %v, want [a b c]", mounted)
	}

	// Empty widgets: the callback runs and returns.
	emptyHost := newCDLazyHost()
	reveal.RevealChildren(emptyHost, nil)
	cdDrainNextCallbacks(t, &emptyHost.MessagePump, 1)
	if emptyMounted, _ := emptyHost.snapshot(); len(emptyMounted) != 0 {
		t.Errorf("empty widgets mounted = %v", emptyMounted)
	}

	// Parent with no LazyMountHost through a DOMNode pump.
	domParent := &DOMNode{}
	domParent.Init(domParent, nil)
	reveal.RevealChildren(domParent, []any{"a"})
	domParent.flushNextCallbacks()

	// Parent with no message pump at all.
	plain := &cdPlainLazyHost{}
	reveal.RevealChildren(plain, []any{"a"})
	if len(plain.mounted) != 0 {
		t.Errorf("plain host mounted = %v, want empty", plain.mounted)
	}

	// MountComposedWidgets success: mounts replacement, removes reveal, then
	// reveals composed children on the replacement widget.
	parent := newCDLazyHost()
	replacement := newCDLazyHost()
	composedReveal := NewReveal(replacement)
	_ = composedReveal.ComposeAddChild("child1")
	_ = composedReveal.ComposeAddChild("child2")
	if err := parent.AddChild(composedReveal); err != nil {
		t.Fatal(err)
	}
	composedReveal.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &composedReveal.MessagePump)
	mounted, removed := parent.snapshot()
	if len(mounted) != 1 || mounted[0] != replacement {
		t.Errorf("reveal mounted = %v, want [replacement]", mounted)
	}
	if len(removed) != 1 || removed[0] != composedReveal {
		t.Errorf("reveal removed = %v, want [reveal]", removed)
	}
	if got := composedReveal.Widgets(); len(got) != 0 {
		t.Errorf("reveal widgets after mount = %v, want empty", got)
	}
	cdDrainNextCallbacks(t, &replacement.MessagePump, 2)
	childMounted, _ := replacement.snapshot()
	if !reflect.DeepEqual(childMounted, []any{"child1", "child2"}) {
		t.Errorf("revealed children = %v, want [child1 child2]", childMounted)
	}

	// Mount error aborts before remove.
	mountErrParent := newCDLazyHost()
	mountErrParent.mountErr = errors.New("mount failed")
	failingReveal := NewReveal("replacement")
	_ = failingReveal.ComposeAddChild("c")
	if err := mountErrParent.AddChild(failingReveal); err != nil {
		t.Fatal(err)
	}
	failingReveal.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &failingReveal.MessagePump)
	mounted, removed = mountErrParent.snapshot()
	if len(mounted) != 1 || len(removed) != 0 {
		t.Errorf("reveal mount error mounted=%v removed=%v", mounted, removed)
	}
	if len(failingReveal.Widgets()) != 1 {
		t.Errorf("reveal widgets after mount error = %v", failingReveal.Widgets())
	}

	// Host is not a LazyMountHost.
	noHostParent := &DOMNode{}
	noHostParent.Init(noHostParent, nil)
	noHostReveal := NewReveal("x")
	if err := noHostParent.AddChild(noHostReveal); err != nil {
		t.Fatal(err)
	}
	noHostReveal.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &noHostReveal.MessagePump)

	// RemoveNode error ignored, children still revealed (no pump path).
	removeErrParent := newCDLazyHost()
	removeErrParent.removeErr = errors.New("remove failed")
	plainReplacement := &miscComposeWidget{}
	removeErrReveal := NewReveal(plainReplacement)
	_ = removeErrReveal.ComposeAddChild("c")
	if err := removeErrParent.AddChild(removeErrReveal); err != nil {
		t.Fatal(err)
	}
	removeErrReveal.MountComposedWidgets(nil)
	cdDispatchAfterRefresh(t, &removeErrReveal.MessagePump)
	mounted, removed = removeErrParent.snapshot()
	if len(mounted) != 1 || len(removed) != 1 {
		t.Errorf("reveal remove error mounted=%v removed=%v", mounted, removed)
	}

	// nil parent safety.
	nilReveal := NewReveal("x")
	nilReveal.MountComposedWidgets(nil)

	// Helper lookups.
	owner := newCDLazyHost()
	pump := &MessagePump{}
	pump.SetOwner(owner)
	if got := lazyMountHostOf(pump); got != owner {
		t.Errorf("lazyMountHostOf(pump owner) = %v, want owner", got)
	}
	if got := lazyMountHostOf("not a node"); got != nil {
		t.Errorf("lazyMountHostOf(string) = %v", got)
	}
	if got := lazyMessagePumpOf(struct{}{}); got != nil {
		t.Errorf("lazyMessagePumpOf(struct) = %v", got)
	}
	if got := lazyMessagePumpOf(nil); got != nil {
		t.Errorf("lazyMessagePumpOf(nil) = %v", got)
	}
}

// ---------------------------------------------------------------------------
// getters.go
// ---------------------------------------------------------------------------

type cdGettersStruct struct{ X int }

type cdAppHostProvider struct{ host AppHost }

func (p *cdAppHostProvider) App() AppHost { return p.host }

type cdAnyAppProvider struct{ app any }

func (p *cdAnyAppProvider) App() any { return p.app }

type cdParentChain struct{ parent any }

func (p *cdParentChain) Parent() any { return p.parent }

type cdParentField struct{ Parent any }

type cdSelfParent struct{}

func (p *cdSelfParent) Parent() any { return p }

func TestCoverageDriversGettersInstanceAndResolve(t *testing.T) {
	// getterIsInstance branches.
	if !getterIsInstance(1, nil) {
		t.Error("getterIsInstance(target nil) = false")
	}
	if getterIsInstance(nil, reflect.TypeOf(0)) {
		t.Error("getterIsInstance(nil value) = true")
	}
	if !getterIsInstance(1, reflect.TypeOf(0)) {
		t.Error("getterIsInstance(assignable) = false")
	}
	if getterIsInstance("x", reflect.TypeOf(0)) {
		t.Error("getterIsInstance(different) = true")
	}
	if !getterIsInstance(1, reflect.TypeOf((*any)(nil)).Elem()) {
		t.Error("getterIsInstance(any interface) = false")
	}
	if getterIsInstance(1, reflect.TypeOf((*LazyMountHost)(nil)).Elem()) {
		t.Error("getterIsInstance(non-implementing interface) = true")
	}
	value := &cdGettersStruct{}
	if !getterIsInstance(value, reflect.TypeOf(cdGettersStruct{})) {
		t.Error("getterIsInstance(pointer to struct target) = false")
	}
	if getterIsInstance(value, reflect.TypeOf(0)) {
		t.Error("getterIsInstance(pointer vs int) = true")
	}
	// DOM node branch.
	node := newMiscDOMNode("n")
	if !getterIsInstance(node, reflect.TypeOf(&miscDOMNode{})) {
		t.Error("getterIsInstance(DOMNode matching) = false")
	}
	if getterIsInstance(node, reflect.TypeOf(0)) {
		t.Error("getterIsInstance(DOMNode mismatching) = true")
	}
	lazyHost := newCDLazyHost()
	if !getterIsInstance(lazyHost, reflect.TypeOf((*LazyMountHost)(nil)).Elem()) {
		t.Error("getterIsInstance(DOMNode interface match) = false")
	}

	// AppGetter uses the DOMNode branch of getterIsInstance.
	nodeApp := newMiscDOMNode("app")
	ctx := txappctx.WithActiveApp(context.Background(), nodeApp)
	typed := NewApp(reflect.TypeOf(&miscDOMNode{}))
	if got, err := typed.Get(ctx, nil); err != nil || got != nodeApp {
		t.Errorf("AppGetter DOMNode match = %v, %v", got, err)
	}
	wrong := NewApp(reflect.TypeOf(0))
	if _, err := wrong.Get(ctx, nil); err == nil {
		t.Error("AppGetter DOMNode mismatch expected error")
	}
	// nil constructor yields an untyped getter.
	if nilLazy := NewApp((func() reflect.Type)(nil)); nilLazy.AppType != nil {
		t.Errorf("nil func AppType = %v", nilLazy.AppType)
	}

	// MessagePump branch: direct app and parent walk.
	hostApp := NewTextualApp()
	pump := &MessagePump{}
	pump.SetApp(hostApp)
	if got := resolveAppFromNode(pump); got != AppHost(hostApp) {
		t.Errorf("resolveAppFromNode(pump with app) = %T", got)
	}
	plainParent := &MessagePump{}
	childPump := &MessagePump{}
	childPump.Attach(plainParent)
	if got := resolveAppFromNode(childPump); got != nil {
		t.Errorf("resolveAppFromNode(plain pump chain) = %T", got)
	}
	var typedNilPump *MessagePump
	if got := resolveAppFromNode(typedNilPump); got != nil {
		t.Errorf("resolveAppFromNode(typed nil pump) = %T", got)
	}

	// DOMNode branch without an app: walks ParentNode then returns nil.
	parentNode := newMiscDOMNode("parent")
	childNode := newMiscDOMNode("child")
	miscMustAddChild(t, parentNode, childNode)
	if got := resolveAppFromNode(childNode); got != nil {
		t.Errorf("resolveAppFromNode(plain DOM chain) = %T", got)
	}
	// DOMNode branch with an app set on the pump.
	appNode := newMiscDOMNode("with-app")
	appNode.SetApp(hostApp)
	if got := resolveAppFromNode(appNode); got != AppHost(hostApp) {
		t.Errorf("resolveAppFromNode(DOMNode with app) = %T", got)
	}

	// AppHost provider branch.
	hostProvider := &cdAppHostProvider{host: hostApp}
	if got := resolveAppFromNode(hostProvider); got != AppHost(hostApp) {
		t.Errorf("resolveAppFromNode(AppHost provider) = %T", got)
	}
	nilHostProvider := &cdAppHostProvider{}
	if got := resolveAppFromNode(nilHostProvider); got != nil {
		t.Errorf("resolveAppFromNode(nil AppHost provider) = %T", got)
	}

	// any provider branch.
	anyProvider := &cdAnyAppProvider{app: hostApp}
	if got := resolveAppFromNode(anyProvider); got != any(hostApp) {
		t.Errorf("resolveAppFromNode(any provider) = %T", got)
	}
	nilAnyProvider := &cdAnyAppProvider{}
	if got := resolveAppFromNode(nilAnyProvider); got != nil {
		t.Errorf("resolveAppFromNode(nil any provider) = %T", got)
	}

	// Generic Parent() fallback chain.
	leaf := anyProvider
	chain := &cdParentChain{parent: leaf}
	if got := resolveAppFromNode(chain); got != any(hostApp) {
		t.Errorf("resolveAppFromNode(Parent chain) = %T", got)
	}
	// Parent field (walkLookup field branch).
	fieldChain := &cdParentField{Parent: anyProvider}
	if got := resolveAppFromNode(fieldChain); got != any(hostApp) {
		t.Errorf("resolveAppFromNode(Parent field) = %T", got)
	}
	// Self parent stops.
	self := &cdSelfParent{}
	if got := resolveAppFromNode(self); got != nil {
		t.Errorf("resolveAppFromNode(self parent) = %T", got)
	}
	// Parent returning nil stops.
	nilParent := &cdParentChain{}
	if got := resolveAppFromNode(nilParent); got != nil {
		t.Errorf("resolveAppFromNode(nil parent) = %T", got)
	}
	// No Parent method at all.
	if got := resolveAppFromNode(struct{}{}); got != nil {
		t.Errorf("resolveAppFromNode(struct{}) = %T", got)
	}
	if got := resolveAppFromNode(nil); got != nil {
		t.Errorf("resolveAppFromNode(nil) = %T", got)
	}
}

// ---------------------------------------------------------------------------
// system_commands.go
// ---------------------------------------------------------------------------

type cdSCNoArgApp struct{}

func (cdSCNoArgApp) GetSystemCommands() []SystemCommandEntry {
	return []SystemCommandEntry{{Title: "NoArg", Discover: true}}
}

type cdSCSeqApp struct{}

func (cdSCSeqApp) GetSystemCommands(screen any) iter.Seq[SystemCommandEntry] {
	return func(yield func(SystemCommandEntry) bool) {
		if !yield(SystemCommandEntry{Title: "Seq1", Discover: true}) {
			return
		}
		yield(SystemCommandEntry{Title: "Seq2", Help: "second", Discover: false})
	}
}

type cdSCNoArgSeqApp struct{}

func (cdSCNoArgSeqApp) GetSystemCommands() iter.Seq[SystemCommandEntry] {
	return func(yield func(SystemCommandEntry) bool) {
		yield(SystemCommandEntry{Title: "NoArgSeq", Discover: true})
	}
}

type cdSCIntArgApp struct{}

func (cdSCIntArgApp) GetSystemCommands(screen int) []SystemCommandEntry {
	return []SystemCommandEntry{{Title: "IntArg", Help: "arg", Discover: true}}
}

type cdSCNoResultApp struct{}

func (cdSCNoResultApp) GetSystemCommands(screen any) {}

type cdSCTwoArgApp struct{}

func (cdSCTwoArgApp) GetSystemCommands(screen any, extra int) []SystemCommandEntry {
	return nil
}

type cdSCErrApp struct{ err error }

func (a *cdSCErrApp) GetSystemCommands(screen any) ([]SystemCommandEntry, error) {
	if a.err != nil {
		return nil, a.err
	}
	return []SystemCommandEntry{{Title: "OK", Discover: true}}, nil
}

type cdSCPtrSliceApp struct{ nilResult bool }

func (a *cdSCPtrSliceApp) GetSystemCommands(screen any) *[]SystemCommandEntry {
	if a.nilResult {
		return nil
	}
	entries := []SystemCommandEntry{{Title: "Ptr", Discover: true}}
	return &entries
}

type cdSCAnyResultApp struct{ result any }

func (a *cdSCAnyResultApp) GetSystemCommands(screen any) any { return a.result }

type cdSCIntResultApp struct{}

func (cdSCIntResultApp) GetSystemCommands(screen any) int { return 42 }

type cdSCReflectTwoValuesApp struct{}

func (cdSCReflectTwoValuesApp) GetSystemCommands(screen any) ([]SystemCommandEntry, int) {
	return []SystemCommandEntry{{Title: "Two"}}, 1
}

type cdSCSeqReflectApp struct{}

func (cdSCSeqReflectApp) GetSystemCommands(screen int) iter.Seq[SystemCommandEntry] {
	return func(yield func(SystemCommandEntry) bool) {
		yield(SystemCommandEntry{Title: "ReflectSeq", Discover: true})
	}
}

type cdSCSeqAnyApp struct{ bad bool }

func (a *cdSCSeqAnyApp) GetSystemCommands(screen int) iter.Seq[any] {
	return func(yield func(any) bool) {
		if a.bad {
			if !yield(42) {
				return
			}
			return
		}
		if !yield(SystemCommandEntry{Title: "AnySeq", Discover: true}) {
			return
		}
		yield(map[string]any{"title": "Mapped"})
	}
}

type cdSCPtrSliceReflectApp struct{ nilResult bool }

func (a *cdSCPtrSliceReflectApp) GetSystemCommands(screen int) *[]SystemCommandEntry {
	if a.nilResult {
		return nil
	}
	entries := []SystemCommandEntry{{Title: "PtrReflect", Discover: true}}
	return &entries
}

type cdReflectNamedCommand struct {
	Title    string
	Help     string
	Callback any
	Discover bool
}

type cdSCZeroArgReflectApp struct{}

func (cdSCZeroArgReflectApp) GetSystemCommands() []cdReflectNamedCommand {
	return []cdReflectNamedCommand{{Title: "ZeroArg", Help: "h", Callback: "cb", Discover: true}}
}

type cdSCBadSliceApp struct{}

func (cdSCBadSliceApp) GetSystemCommands(screen any) []any {
	return []any{42}
}

func TestCoverageDriversSystemCommandsFastPaths(t *testing.T) {
	provider := NewSystemCommandsProvider(cdSCNoArgApp{}, nil, nil)
	commands := provider.Commands()
	if len(commands) != 1 || commands[0].Title != "NoArg" {
		t.Errorf("no-arg commands = %+v", commands)
	}

	seqProvider := NewSystemCommandsProvider(cdSCSeqApp{}, nil)
	seqCommands := seqProvider.Commands()
	if len(seqCommands) != 2 || seqCommands[0].Title != "Seq1" || seqCommands[1].Title != "Seq2" {
		t.Errorf("seq commands = %+v", seqCommands)
	}
	if seqCommands[1].Help != "second" || seqCommands[1].Discover {
		t.Errorf("seq command[1] = %+v", seqCommands[1])
	}
	discoveries := seqProvider.Discover()
	if len(discoveries) != 1 || discoveries[0].Display != "Seq1" {
		t.Errorf("seq Discover = %+v", discoveries)
	}
	if hits := seqProvider.Search("Seq2"); len(hits) != 1 || hits[0].Help == nil || *hits[0].Help != "second" {
		t.Errorf("seq Search = %+v", hits)
	}
	// Empty help produces nil *string.
	noHelpProvider := NewSystemCommandsProvider(cdSCNoArgApp{}, nil)
	if hits := noHelpProvider.Search("NoArg"); len(hits) != 1 || hits[0].Help != nil {
		t.Errorf("no-help Search = %+v", hits)
	}
	if discoveries := noHelpProvider.Discover(); len(discoveries) != 1 || discoveries[0].Help != nil {
		t.Errorf("no-help Discover = %+v", discoveries)
	}

	noArgSeq := NewSystemCommandsProvider(cdSCNoArgSeqApp{}, nil).Commands()
	if len(noArgSeq) != 1 || noArgSeq[0].Title != "NoArgSeq" {
		t.Errorf("no-arg seq commands = %+v", noArgSeq)
	}
}

func TestCoverageDriversSystemCommandsReflection(t *testing.T) {
	// Reflection fallback with an int argument: conversion succeeds.
	provider := NewSystemCommandsProvider(cdSCIntArgApp{}, 7)
	if commands := provider.Commands(); len(commands) != 1 || commands[0].Title != "IntArg" {
		t.Errorf("int-arg commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(cdSCIntArgApp{}, "not-an-int").Commands(); len(commands) != 1 || commands[0].Title != "IntArg" {
		t.Errorf("int-arg conversion failure commands = %+v", commands)
	}

	// Method with no results.
	if commands := NewSystemCommandsProvider(cdSCNoResultApp{}, nil).Commands(); commands != nil {
		t.Errorf("no-result commands = %+v", commands)
	}
	// Method with too many arguments.
	if commands := NewSystemCommandsProvider(cdSCTwoArgApp{}, nil).Commands(); commands != nil {
		t.Errorf("two-arg commands = %+v", commands)
	}

	// Method returning (entries, error).
	boom := errors.New("system commands boom")
	errProvider := NewSystemCommandsProvider(&cdSCErrApp{err: boom}, nil)
	if commands := errProvider.Commands(); commands != nil {
		t.Errorf("error commands = %+v, want nil", commands)
	}
	if hits := errProvider.Search("x"); len(hits) != 0 {
		t.Errorf("error Search = %+v", hits)
	}
	okProvider := NewSystemCommandsProvider(&cdSCErrApp{}, nil)
	if commands := okProvider.Commands(); len(commands) != 1 || commands[0].Title != "OK" {
		t.Errorf("nil-error commands = %+v", commands)
	}

	// Pointer-to-slice result, nil and non-nil.
	if commands := NewSystemCommandsProvider(&cdSCPtrSliceApp{nilResult: true}, nil).Commands(); commands != nil {
		t.Errorf("nil pointer slice commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCPtrSliceApp{}, nil).Commands(); len(commands) != 1 || commands[0].Title != "Ptr" {
		t.Errorf("pointer slice commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCPtrSliceReflectApp{nilResult: true}, 1).Commands(); commands != nil {
		t.Errorf("nil reflect pointer slice commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCPtrSliceReflectApp{}, 1).Commands(); len(commands) != 1 || commands[0].Title != "PtrReflect" {
		t.Errorf("reflect pointer slice commands = %+v", commands)
	}

	// Returned `any` values: nil, slice, iterator, bad type, int.
	if commands := NewSystemCommandsProvider(&cdSCAnyResultApp{result: nil}, nil).Commands(); commands != nil {
		t.Errorf("nil any commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCAnyResultApp{result: []SystemCommandEntry{{Title: "Any"}}}, nil).Commands(); len(commands) != 1 || commands[0].Title != "Any" {
		t.Errorf("any slice commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCAnyResultApp{result: 42}, nil).Commands(); commands != nil {
		t.Errorf("bad any commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(cdSCIntResultApp{}, nil).Commands(); commands != nil {
		t.Errorf("int result commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(cdSCReflectTwoValuesApp{}, nil).Commands(); len(commands) != 1 || commands[0].Title != "Two" {
		t.Errorf("two-value commands = %+v", commands)
	}

	// iter.Seq reflection paths.
	if commands := NewSystemCommandsProvider(cdSCSeqReflectApp{}, 3).Commands(); len(commands) != 1 || commands[0].Title != "ReflectSeq" {
		t.Errorf("reflect iter seq commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCSeqAnyApp{}, 3).Commands(); len(commands) != 2 || commands[0].Title != "AnySeq" || commands[1].Title != "Mapped" {
		t.Errorf("reflect iter seq[any] commands = %+v", commands)
	}
	if commands := NewSystemCommandsProvider(&cdSCSeqAnyApp{bad: true}, 3).Commands(); commands != nil {
		t.Errorf("bad iter seq[any] commands = %+v", commands)
	}

	// systemCommandsOf(nil) and zero-argument reflection methods.
	if entries, err := systemCommandsOf(nil, nil); entries != nil || err != nil {
		t.Errorf("systemCommandsOf(nil) = %v, %v", entries, err)
	}
	zeroProvider := NewSystemCommandsProvider(cdSCZeroArgReflectApp{}, nil)
	if commands := zeroProvider.Commands(); len(commands) != 1 || commands[0].Title != "ZeroArg" || commands[0].Help != "h" || !commands[0].Discover {
		t.Errorf("zero-arg reflection commands = %+v", commands)
	}
	// A heterogeneous []any result with an invalid item fails conversion.
	if commands := NewSystemCommandsProvider(cdSCBadSliceApp{}, nil).Commands(); commands != nil {
		t.Errorf("bad []any commands = %+v, want nil", commands)
	}
}

func TestCoverageDriversSystemCommandsConverters(t *testing.T) {
	// Direct systemCommandEntriesFromReflect calls.
	if entries, ok := systemCommandEntriesFromReflect(reflect.Value{}); entries != nil || !ok {
		t.Errorf("invalid reflect value = %v, %v", entries, ok)
	}
	exact := []SystemCommandEntry{{Title: "Direct"}}
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(exact)); !ok || len(entries) != 1 || entries[0].Title != "Direct" {
		t.Errorf("exact slice = %v, %v", entries, ok)
	}
	seq := func(yield func(SystemCommandEntry) bool) { yield(SystemCommandEntry{Title: "Seq"}) }
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(iter.Seq[SystemCommandEntry](seq))); !ok || len(entries) != 1 || entries[0].Title != "Seq" {
		t.Errorf("iter.Seq = %v, %v", entries, ok)
	}
	anySeq := func(yield func(any) bool) { yield(map[string]any{"title": "Mapped"}) }
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(iter.Seq[any](anySeq))); !ok || len(entries) != 1 || entries[0].Title != "Mapped" {
		t.Errorf("iter.Seq[any] = %v, %v", entries, ok)
	}
	badSeq := func(yield func(any) bool) { yield(123) }
	if _, ok := systemCommandEntriesFromReflect(reflect.ValueOf(iter.Seq[any](badSeq))); ok {
		t.Error("bad iter.Seq[any] returned ok")
	}
	// Pointer and interface unwrapping.
	var nilSlice *[]SystemCommandEntry
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(nilSlice)); entries != nil || !ok {
		t.Errorf("nil pointer slice = %v, %v", entries, ok)
	}
	slice := []SystemCommandEntry{{Title: "P"}}
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(&slice)); !ok || len(entries) != 1 {
		t.Errorf("pointer slice = %v, %v", entries, ok)
	}
	anyValue := any([]any{map[string]any{"title": "Iface"}})
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(anyValue)); !ok || len(entries) != 1 || entries[0].Title != "Iface" {
		t.Errorf("interface slice = %v, %v", entries, ok)
	}
	var nilAny any
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf(&nilAny).Elem()); entries != nil || !ok {
		t.Errorf("nil interface = %v, %v", entries, ok)
	}
	if _, ok := systemCommandEntriesFromReflect(reflect.ValueOf(42)); ok {
		t.Error("int reflect value returned ok")
	}
	if entries, ok := systemCommandEntriesFromReflect(reflect.ValueOf([2]SystemCommandEntry{{Title: "A"}, {Title: "B"}})); !ok || len(entries) != 2 {
		t.Errorf("array entries = %v, %v", entries, ok)
	}
	// Item conversion failure.
	if _, ok := systemCommandEntriesFromReflect(reflect.ValueOf([]any{42})); ok {
		t.Error("slice with bad item returned ok")
	}

	// systemCommandEntriesFromSlice direct valid and error paths.
	if entries, err := systemCommandEntriesFromSlice([]any{SystemCommandEntry{Title: "Slice"}}); err != nil || len(entries) != 1 || entries[0].Title != "Slice" {
		t.Errorf("systemCommandEntriesFromSlice(valid) = %v, %v", entries, err)
	}
	if entries, err := systemCommandEntriesFromSlice([]any{42}); err == nil || entries != nil {
		t.Errorf("systemCommandEntriesFromSlice(bad) = %v, %v", entries, err)
	}
	// Uninterfaceable slice elements abort conversion.
	type cdHiddenSlice struct{ hidden []any }
	hidden := reflect.ValueOf(cdHiddenSlice{hidden: []any{1}}).Field(0)
	if entries, ok := systemCommandEntriesFromReflect(hidden); entries != nil || ok {
		t.Errorf("uninterfaceable slice = %v, %v; want nil, false", entries, ok)
	}

	// systemCommandEntryFromValue variants.
	if _, err := systemCommandEntryFromValue(nil); err == nil {
		t.Error("nil value expected error")
	}
	var nilEntry *SystemCommandEntry
	if _, err := systemCommandEntryFromValue(nilEntry); err == nil {
		t.Error("typed nil pointer expected error")
	}
	pointerEntry := &SystemCommandEntry{Title: "PtrValue", Discover: true}
	if entry, err := systemCommandEntryFromValue(pointerEntry); err != nil || entry.Title != "PtrValue" {
		t.Errorf("pointer entry = %+v, %v", entry, err)
	}
	if entry, err := systemCommandEntryFromValue([]any{"T", "H", "cb", true}); err != nil || entry.Title != "T" || !entry.Discover {
		t.Errorf("slice entry = %+v, %v", entry, err)
	}
	if _, err := systemCommandEntryFromValue([]any{1, 2, 3}); err == nil {
		t.Error("non-string title expected error")
	}
	if _, err := systemCommandEntryFromValue([]any{"T"}); err == nil {
		t.Error("short fields expected error")
	}
	if _, err := systemCommandEntryFromValue(42); err == nil {
		t.Error("int value expected error")
	}

	// systemCommandEntryFromFields variants.
	flag := true
	fieldsCases := []struct {
		name         string
		fields       []any
		wantTitle    string
		wantHelp     string
		wantDiscover bool
	}{
		{name: "bool true", fields: []any{"T1", "H1", "cb", true}, wantTitle: "T1", wantHelp: "H1", wantDiscover: true},
		{name: "bool false", fields: []any{"T2", "H2", "cb", false}, wantTitle: "T2", wantHelp: "H2", wantDiscover: false},
		{name: "non-string help", fields: []any{"T3", 42, "cb", nil}, wantTitle: "T3", wantDiscover: true},
		{name: "pointer bool", fields: []any{"T4", "H4", "cb", &flag}, wantTitle: "T4", wantHelp: "H4", wantDiscover: true},
		{name: "non-bool discover", fields: []any{"T5", "H5", "cb", "yes"}, wantTitle: "T5", wantHelp: "H5", wantDiscover: true},
	}
	for _, testCase := range fieldsCases {
		entry, err := systemCommandEntryFromFields(testCase.fields)
		if err != nil {
			t.Errorf("%s: %v", testCase.name, err)
			continue
		}
		if entry.Title != testCase.wantTitle || entry.Help != testCase.wantHelp || entry.Discover != testCase.wantDiscover {
			t.Errorf("%s: entry = %+v", testCase.name, entry)
		}
	}
	if _, err := systemCommandEntryFromFields([]any{"T", "H"}); err == nil {
		t.Error("fields length 2 expected error")
	}

	// systemCommandEntryFromStruct branches.
	type namedWrongTypes struct {
		Title    int
		Help     int
		Callback string
		Discover string
	}
	entry, err := systemCommandEntryFromValue(namedWrongTypes{Title: 1, Help: 2, Callback: "cb", Discover: "x"})
	if err != nil {
		t.Fatalf("named wrong types: %v", err)
	}
	if entry.Title != "" || entry.Help != "" || entry.Callback != "cb" || !entry.Discover {
		t.Errorf("named wrong types entry = %+v", entry)
	}
	type onlyTitle struct {
		Title string
	}
	entry, err = systemCommandEntryFromValue(onlyTitle{Title: "Only"})
	if err != nil || entry.Title != "Only" || !entry.Discover || entry.Callback != nil {
		t.Errorf("onlyTitle entry = %+v, %v", entry, err)
	}
	type positional struct {
		A      string
		B      string
		C      any
		D      *bool
		hidden string
	}
	entry, err = systemCommandEntryFromValue(positional{A: "Pos", B: "Help", C: "cb", D: &flag, hidden: "x"})
	if err != nil || entry.Title != "Pos" || entry.Help != "Help" || entry.Callback != "cb" || !entry.Discover {
		t.Errorf("positional entry = %+v, %v", entry, err)
	}
	type positionalNoBool struct {
		A string
		B string
		C any
	}
	entry, err = systemCommandEntryFromValue(positionalNoBool{A: "Pos2", B: "H", C: "cb"})
	if err != nil || entry.Title != "Pos2" || !entry.Discover {
		t.Errorf("positional without bool entry = %+v, %v", entry, err)
	}
	type positionalBad struct {
		A int
		B string
		C any
	}
	if _, err = systemCommandEntryFromValue(positionalBad{A: 1, B: "H", C: "cb"}); err == nil {
		t.Error("positional bad title expected error")
	}

	// systemCommandEntryFromMap branches.
	entry, err = systemCommandEntryFromValue(map[string]any{
		"TITLE":    "Upper",
		"HELP":     123,
		"CALLBACK": "cb",
		"DISCOVER": false,
	})
	if err != nil || entry.Title != "Upper" || entry.Help != "" || entry.Callback != "cb" || entry.Discover {
		t.Errorf("case-insensitive map entry = %+v, %v", entry, err)
	}
	entry, err = systemCommandEntryFromValue(map[string]any{"title": "T", "discover": "not-bool"})
	if err != nil || entry.Title != "T" || !entry.Discover {
		t.Errorf("map non-bool discover = %+v, %v", entry, err)
	}
	if _, err := systemCommandEntryFromValue(map[string]any{"title": 42}); err == nil {
		t.Error("map non-string title expected error")
	}
}

// ---------------------------------------------------------------------------
// import_app.go
// ---------------------------------------------------------------------------

type cdImportApp struct {
	BasePath string
	Args     []string
}

type cdSetBasePathApp struct{ path string }

func (a *cdSetBasePathApp) SetBasePath(path string) { a.path = path }

type cdBasePathStruct struct{ BasePath string }

type cdBasePathUpper struct{ BASE_PATH string }

type cdBasePathOther struct{ Other string }

type cdNamedAppProvider struct{ apps map[string]any }

func (p *cdNamedAppProvider) AppByName(name string) (any, bool) {
	value, ok := p.apps[name]
	return value, ok
}

func TestCoverageDriversImportAppErrorsAndPaths(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	defer ClearAppImporters()

	// nil receiver AppFail error.
	var nilFail *AppFail
	if nilFail.Error() != "" {
		t.Error("nil AppFail.Error non-empty")
	}
	if NewAppFail("boom").Error() != "boom" {
		t.Error("AppFail.Error mismatch")
	}

	// Register nil removes the importer.
	RegisterAppImporter("cd-nil-register", func(args []string) (any, error) { return &cdImportApp{}, nil })
	if _, ok := LookupAppImporter("cd-nil-register"); !ok {
		t.Fatal("importer not registered")
	}
	RegisterAppImporter("cd-nil-register", nil)
	if _, ok := LookupAppImporter("cd-nil-register"); ok {
		t.Error("nil factory did not remove importer")
	}
	if _, ok := LookupAppImporter("cd-missing-register"); ok {
		t.Error("missing importer found")
	}
	UnregisterAppImporter("cd-missing-register")

	// Empty/whitespace import name.
	if _, err := ImportApp("   "); err == nil {
		t.Error("whitespace ImportApp expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("whitespace error type %T", err)
		}
	}

	// Unclosed quote is a shlex error only in POSIX mode (non-Windows).
	if !Windows {
		if _, err := ImportApp("'unclosed"); err == nil {
			t.Error("POSIX unclosed quote expected error")
		} else {
			var fail *AppFail
			if !errors.As(err, &fail) {
				t.Errorf("shlex error type %T", err)
			}
		}
	}

	// Drive-prefixed path.
	if _, err := ImportApp("C:\\cd-missing\\app.py"); err == nil {
		t.Error("drive path expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("drive path error type %T", err)
		}
	}

	// ShebangPython.
	if ShebangPython(filepath.Join(t.TempDir(), "missing.py")) {
		t.Error("missing file reported as python shebang")
	}
	emptyFile := filepath.Join(t.TempDir(), "empty.py")
	if err := os.WriteFile(emptyFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if ShebangPython(emptyFile) {
		t.Error("empty file reported as python shebang")
	}
	shellFile := filepath.Join(t.TempDir(), "shell.sh")
	if err := os.WriteFile(shellFile, []byte("#!/bin/sh\necho hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ShebangPython(shellFile) {
		t.Error("shell shebang reported as python")
	}
	pythonFile := filepath.Join(t.TempDir(), "py")
	if err := os.WriteFile(pythonFile, []byte("#!/usr/bin/env python3\necho\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ShebangPython(pythonFile) {
		t.Error("python shebang not detected")
	}
	dir := t.TempDir()
	if ShebangPython(dir) {
		t.Error("directory reported as python shebang")
	}

	// Path import via shebang (no .py suffix) and relative/clean key lookups.
	t.Setenv("TEST_IMPORT", "1")
	scriptDir := t.TempDir()
	script := filepath.Join(scriptDir, "player")
	if err := os.WriteFile(script, []byte("#!/usr/bin/env python3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	absoluteScript, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return &cdImportApp{Args: args}, nil
	})
	imported, err := ImportApp(script + " extra")
	if err != nil {
		t.Fatalf("shebang import: %v", err)
	}
	if app, ok := imported.(*cdImportApp); !ok || !reflect.DeepEqual(app.Args, []string{"extra"}) {
		t.Errorf("shebang app = %T %+v", imported, imported)
	}
	if !reflect.DeepEqual(os.Args, []string{absoluteScript, "extra"}) {
		t.Errorf("os.Args = %v", os.Args)
	}

	// importAppPath key fallbacks: lib and filepath.Clean(lib).
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(wd, absoluteScript)
	if err != nil {
		t.Fatal(err)
	}
	ClearAppImporters()
	RegisterAppImporter(relative, func(args []string) (any, error) {
		return &cdImportApp{}, nil
	})
	if _, err := importAppPath(relative, "", false, nil); err != nil {
		t.Errorf("relative lib key lookup: %v", err)
	}
	ClearAppImporters()
	dotted := "." + string(os.PathSeparator) + relative
	cleaned := filepath.Clean(dotted)
	RegisterAppImporter(cleaned, func(args []string) (any, error) {
		return &cdImportApp{}, nil
	})
	if _, err := importAppPath(dotted, "", false, nil); err != nil {
		t.Errorf("cleaned key lookup: %v", err)
	}

	// Unregistered path error.
	ClearAppImporters()
	if _, err := importAppPath(absoluteScript, "", false, nil); err == nil {
		t.Error("unregistered path expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("unregistered path error type %T", err)
		}
	}

	// Factory error becomes AppFail.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return nil, errors.New("factory failed")
	})
	if _, err := importAppPath(absoluteScript, "", false, nil); err == nil || err.Error() != "factory failed" {
		t.Errorf("factory error = %v", err)
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("factory error type %T", err)
		}
	}
}

func TestCoverageDriversImportAppPathSelection(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	defer ClearAppImporters()

	dir := t.TempDir()
	script := filepath.Join(dir, "select.py")
	if err := os.WriteFile(script, []byte("# app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	absoluteScript, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}

	// Map with "app" key.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return map[string]any{
			"app":   &cdImportApp{Args: []string{"app-key"}},
			"other": &cdImportApp{},
		}, nil
	})
	app, err := importAppPath(absoluteScript, "", false, nil)
	if err != nil {
		t.Fatalf("map with app: %v", err)
	}
	if got, ok := app.(*cdImportApp); !ok || len(got.Args) != 1 || got.Args[0] != "app-key" {
		t.Errorf("map with app = %T %+v", app, app)
	}

	// Map with a single non-nil value (no "app" key).
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return map[string]any{"only": &cdImportApp{}, "nil": nil}, nil
	})
	app, err = importAppPath(absoluteScript, "", false, nil)
	if err != nil {
		t.Fatalf("single map app: %v", err)
	}
	if _, ok := app.(*cdImportApp); !ok {
		t.Errorf("single map app type %T", app)
	}

	// Map with no apps.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return map[string]any{"nil": nil}, nil
	})
	if _, err = importAppPath(absoluteScript, "", false, nil); err == nil {
		t.Error("empty map expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("empty map error type %T", err)
		} else if !strings.Contains(fail.Error(), "Unable to find app") {
			t.Errorf("empty map error = %q", fail.Error())
		}
	}

	// Map with multiple apps.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return map[string]any{"a": &cdImportApp{}, "b": &cdImportApp{}}, nil
	})
	if _, err = importAppPath(absoluteScript, "", false, nil); err == nil {
		t.Error("multiple apps expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("multiple apps error type %T", err)
		} else if !strings.Contains(fail.Error(), "Multiple apps found") {
			t.Errorf("multiple apps error = %q", fail.Error())
		}
	}

	// Named app provider result.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return &cdNamedAppProvider{apps: map[string]any{"Named": &cdImportApp{}}}, nil
	})
	app, err = importAppPath(absoluteScript, "Named", true, nil)
	if err != nil {
		t.Fatalf("named provider: %v", err)
	}
	if _, ok := app.(*cdImportApp); !ok {
		t.Errorf("named provider app type %T", app)
	}
	if _, err = importAppPath(absoluteScript, "Missing", true, nil); err == nil {
		t.Error("missing named provider app expected error")
	}

	// Constructor functions and errors.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return func() any { return &cdImportApp{Args: []string{"func-any"}} }, nil
	})
	app, err = importAppPath(absoluteScript, "", false, nil)
	if err != nil {
		t.Fatalf("func() any: %v", err)
	}
	if got := app.(*cdImportApp); len(got.Args) != 1 || got.Args[0] != "func-any" {
		t.Errorf("func() any app = %+v", got)
	}
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return func() (any, error) { return &cdImportApp{}, nil }, nil
	})
	if _, err = importAppPath(absoluteScript, "", false, nil); err != nil {
		t.Errorf("func() (any, error): %v", err)
	}
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return func() (any, error) { return nil, errors.New("ctor failed") }, nil
	})
	if _, err = importAppPath(absoluteScript, "", false, nil); err == nil || err.Error() != "ctor failed" {
		t.Errorf("ctor error = %v", err)
	}

	// nil result -> instantiate error.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) { return nil, nil }) //nolint:nilnil // importer mirrors Python None result
	if _, err = importAppPath(absoluteScript, "", false, nil); err == nil {
		t.Error("nil result expected error")
	} else if !strings.Contains(err.Error(), "returned nil") {
		t.Errorf("nil result error = %q", err.Error())
	}

	// BasePath via interface, via reflection fields, and via a non-map value.
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return &cdSetBasePathApp{}, nil
	})
	app, err = importAppPath(absoluteScript, "", false, nil)
	if err != nil {
		t.Fatalf("SetBasePath app: %v", err)
	}
	if got := app.(*cdSetBasePathApp); got.path != absoluteScript {
		t.Errorf("SetBasePath = %q, want %q", got.path, absoluteScript)
	}
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return &cdBasePathStruct{}, nil
	})
	app, err = importAppPath(absoluteScript, "", false, nil)
	if err != nil {
		t.Fatalf("BasePath struct app: %v", err)
	}
	if got := app.(*cdBasePathStruct); got.BasePath != absoluteScript {
		t.Errorf("BasePath = %q, want %q", got.BasePath, absoluteScript)
	}
	RegisterAppImporter(absoluteScript, func(args []string) (any, error) {
		return &cdBasePathUpper{}, nil
	})
	app, err = importAppPath(absoluteScript, "", false, nil)
	if err != nil {
		t.Fatalf("BASE_PATH struct app: %v", err)
	}
	if got := app.(*cdBasePathUpper); got.BASE_PATH != absoluteScript {
		t.Errorf("BASE_PATH = %q, want %q", got.BASE_PATH, absoluteScript)
	}
}

func TestCoverageDriversImportAppModuleAndHelpers(t *testing.T) {
	originalArgs := os.Args
	defer func() { os.Args = originalArgs }()
	defer ClearAppImporters()

	// Exact "module:name" registration.
	RegisterAppImporter("cd-exact:MyApp", func(args []string) (any, error) {
		return map[string]any{"MyApp": &cdImportApp{}}, nil
	})
	if app, err := ImportApp("cd-exact:MyApp"); err != nil {
		t.Errorf("exact module:name import: %v", err)
	} else if _, ok := app.(*cdImportApp); !ok {
		t.Errorf("exact module:name app type %T", app)
	}

	// Module returning nil -> instantiate error.
	RegisterAppImporter("cd-nil-module", func(args []string) (any, error) { return nil, nil }) //nolint:nilnil // importer mirrors Python None result
	if _, err := ImportApp("cd-nil-module"); err == nil {
		t.Error("nil module app expected error")
	} else {
		var fail *AppFail
		if !errors.As(err, &fail) {
			t.Errorf("nil module error type %T", err)
		}
	}

	// Module returning constructor error.
	RegisterAppImporter("cd-ctor-error", func(args []string) (any, error) {
		return func() (any, error) { return nil, errors.New("constructor failed") }, nil
	})
	if _, err := ImportApp("cd-ctor-error"); err == nil || err.Error() != "constructor failed" {
		t.Errorf("constructor error = %v", err)
	}

	// Named app provider.
	RegisterAppImporter("cd-provider", func(args []string) (any, error) {
		return &cdNamedAppProvider{apps: map[string]any{"One": &cdImportApp{}}}, nil
	})
	if _, err := ImportApp("cd-provider:One"); err != nil {
		t.Errorf("provider named import: %v", err)
	}
	if _, err := ImportApp("cd-provider:Missing"); err == nil {
		t.Error("provider missing named import expected error")
	}

	// selectNamedApp direct.
	if _, err := selectNamedApp(nil, "app"); err == nil {
		t.Error("selectNamedApp(nil) expected error")
	}
	if value, err := selectNamedApp(map[string]any{"app": 5}, "app"); err != nil || value != 5 {
		t.Errorf("selectNamedApp(map hit) = %v, %v", value, err)
	}
	if _, err := selectNamedApp(map[string]any{"other": 5}, "app"); err == nil {
		t.Error("selectNamedApp(map miss) expected error")
	}
	if value, err := selectNamedApp(map[string]any{"app": nil}, "app"); err != nil || value != nil {
		t.Errorf("selectNamedApp(map nil value) = %v, %v", value, err)
	}
	provider := &cdNamedAppProvider{apps: map[string]any{"X": 7}}
	if value, err := selectNamedApp(provider, "X"); err != nil || value != 7 {
		t.Errorf("selectNamedApp(provider hit) = %v, %v", value, err)
	}
	if _, err := selectNamedApp(provider, "Y"); err == nil {
		t.Error("selectNamedApp(provider miss) expected error")
	}
	if _, err := selectNamedApp("plain", "app"); err == nil {
		t.Error("selectNamedApp(plain) expected error")
	}

	// instantiateApp direct.
	if _, err := instantiateApp(nil); err == nil {
		t.Error("instantiateApp(nil) expected error")
	}
	if value, err := instantiateApp(func() any { return 3 }); err != nil || value != 3 {
		t.Errorf("instantiateApp(func() any) = %v, %v", value, err)
	}
	if value, err := instantiateApp(func() (any, error) { return 4, nil }); err != nil || value != 4 {
		t.Errorf("instantiateApp(func() (any, error)) = %v, %v", value, err)
	}
	if _, err := instantiateApp(func() (any, error) { return nil, errors.New("bad") }); err == nil {
		t.Error("instantiateApp error constructor expected error")
	}
	if value, err := instantiateApp("plain"); err != nil || value != "plain" {
		t.Errorf("instantiateApp(plain) = %v, %v", value, err)
	}

	// setAppBasePath direct edge cases.
	providerApp := &cdSetBasePathApp{}
	setAppBasePath(providerApp, "/base")
	if providerApp.path != "/base" {
		t.Errorf("SetBasePath = %q", providerApp.path)
	}
	structApp := &cdBasePathStruct{}
	setAppBasePath(structApp, "/base2")
	if structApp.BasePath != "/base2" {
		t.Errorf("BasePath = %q", structApp.BasePath)
	}
	valueApp := cdBasePathStruct{}
	setAppBasePath(valueApp, "/base3")
	if valueApp.BasePath != "" {
		t.Errorf("non-pointer BasePath changed: %q", valueApp.BasePath)
	}
	otherApp := &cdBasePathOther{}
	setAppBasePath(otherApp, "/base4")
	if otherApp.Other != "" {
		t.Errorf("unrelated field changed: %q", otherApp.Other)
	}
	var nilStruct *cdBasePathStruct
	setAppBasePath(nilStruct, "/base5")
	setAppBasePath(nil, "/base6")
	setAppBasePath(42, "/base7")

	// lookPathFieldTarget direct.
	if lookPathFieldTarget(nil).IsValid() {
		t.Error("lookPathFieldTarget(nil) valid")
	}
	if lookPathFieldTarget(nilStruct).IsValid() {
		t.Error("lookPathFieldTarget(nil pointer) valid")
	}
	if lookPathFieldTarget(cdBasePathStruct{}).IsValid() {
		t.Error("lookPathFieldTarget(non-addressable value) valid")
	}
	if !lookPathFieldTarget(structApp).IsValid() {
		t.Error("lookPathFieldTarget(pointer) invalid")
	}
	if lookPathFieldTarget(42).IsValid() {
		t.Error("lookPathFieldTarget(42) valid")
	}
}

// ---------------------------------------------------------------------------
// sleep.go, win_sleep.go, file_monitor.go, parser.go, keyboard_protocol.go
// ---------------------------------------------------------------------------

type cdErrWriter struct{}

func (cdErrWriter) Write(p []byte) (int, error) { return 0, errors.New("write failed") }

func TestCoverageDriversSleepExtras(t *testing.T) {
	sleeper := txsleep.NewSleeper()
	defer sleeper.Close()
	sleeper.Sleep(0)
	if err := sleeper.SleepContext(context.Background(), 0); err != nil {
		t.Errorf("SleepContext(0) = %v", err)
	}
	// CheckSleeps propagates writer errors.
	if err := txsleep.CheckSleeps(cdErrWriter{}); err == nil {
		t.Error("CheckSleeps(error writer) expected error")
	}
}

func TestCoverageDriversWinSleepExtras(t *testing.T) {
	// nil context is treated as Background.
	if err := WinSleepContext(nil, 0.0001); err != nil { //nolint:staticcheck // intentionally exercises nil-context handling.
		t.Errorf("WinSleepContext(nil) = %v", err)
	}
	// Cancellation while sleeping in the select covers the ctx.Done branch.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	err := WinSleepContext(ctx, 2.0)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("WinSleepContext cancelled = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("cancelled WinSleepContext took %v", elapsed)
	}
	if err := WinSleepContext(context.Background(), 0.005); err != nil {
		t.Errorf("WinSleepContext timer = %v", err)
	}
	if err := WinSleepContext(context.Background(), -1); err != nil {
		t.Errorf("WinSleepContext negative = %v", err)
	}
	if err := TimeSleepCoro(0.005); err != nil {
		t.Errorf("TimeSleepCoro = %v", err)
	}
}

func TestCoverageDriversFileMonitorExtras(t *testing.T) {
	// AddPaths on a zero FileMonitor initializes the map.
	var zero FileMonitor
	zero.AddPaths("b", "a")
	if got := zero.Paths(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("zero Paths = %v, want [a b]", got)
	}
	zero.AddPaths("a")
	zero.AddPaths()
	if got := zero.Paths(); len(got) != 2 {
		t.Errorf("zero Paths after duplicates = %v", got)
	}

	// Callback errors propagate through OnChange and Call.
	boom := errors.New("change failed")
	path := filepath.Join(t.TempDir(), "watched.txt")
	if err := os.WriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	monitor := NewFileMonitor([]string{path}, func() error { return boom })
	if err := monitor.OnChange(); !errors.Is(err, boom) {
		t.Errorf("OnChange error = %v, want boom", err)
	}
	if err := monitor.Call(); err != nil {
		t.Errorf("Call without change = %v", err)
	}
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	if err := monitor.Call(); !errors.Is(err, boom) {
		t.Errorf("Call after change = %v, want boom", err)
	}
}

func TestCoverageDriversParserExtras(t *testing.T) {
	// Nil receiver error helpers.
	var nilParseError *ParseError
	if nilParseError.Error() != "" {
		t.Error("nil ParseError.Error non-empty")
	}
	var nilEOF *ParseEOF
	if nilEOF.Unwrap() != nil {
		t.Error("nil ParseEOF.Unwrap non-nil")
	}
	var nilTimeout *ParseTimeout
	if nilTimeout.Unwrap() != nil {
		t.Error("nil ParseTimeout.Unwrap non-nil")
	}
	if NewParseError("boom").Error() != "boom" {
		t.Error("ParseError.Error mismatch")
	}
	eof := NewParseEOF()
	if eof.Error() != "end of stream" || eof.Unwrap() == nil {
		t.Error("ParseEOF helpers wrong")
	}
	var parseErr *ParseError
	if !errors.As(eof, &parseErr) {
		t.Error("ParseEOF does not unwrap to ParseError")
	}
	timeout := NewParseTimeout()
	if timeout.Error() != "read timed out" || timeout.Unwrap() == nil {
		t.Error("ParseTimeout helpers wrong")
	}
	if !errors.As(timeout, &parseErr) {
		t.Error("ParseTimeout does not unwrap to ParseError")
	}

	// Panic with an error value is recovered as the parse error.
	boom := errors.New("panic boom")
	panicParser := NewParser(func(p *Parser[string], emit func(string)) error {
		panic(boom)
	})
	if _, err := panicParser.Feed(""); !errors.Is(err, boom) {
		t.Errorf("panic(error) Feed = %v, want boom", err)
	}
	// Panic after a read propagates from a non-empty Feed.
	panicAfterRead := NewParser(func(p *Parser[string], emit func(string)) error {
		_, _ = p.Read1()
		panic(boom)
	})
	if _, err := panicAfterRead.Feed("x"); !errors.Is(err, boom) {
		t.Errorf("panic after read Feed = %v, want boom", err)
	}

	// Feed after EOF returns a ParseError.
	afterEOF := NewParser[string](nil)
	if _, err := afterEOF.Feed(""); err != nil {
		t.Errorf("nil parser Feed(empty) = %v", err)
	}
	if _, err := afterEOF.Feed("more"); err == nil {
		t.Error("Feed after EOF expected error")
	}
}

func TestCoverageDriversKeyboardProtocolTables(t *testing.T) {
	if len(FunctionalKeys) == 0 {
		t.Error("FunctionalKeys is empty")
	}
	if len(ModifierFunctionalKeys) == 0 {
		t.Error("ModifierFunctionalKeys is empty")
	}
}

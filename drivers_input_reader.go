package textual

// drivers_input_reader.go is a Go port of textual/drivers/_input_reader.py.
//
// Python selects the platform specific InputReader at import time. In Go the
// shared implementation lives here (a goroutine reading a file and publishing
// chunks on a channel) and the platform files register their constructor in
// platformNewInputReader from an init function.

import (
	"os"
	"sync"
	"time"
)

// InputReader reads input from stdin (Python's InputReader).
//
// Python's InputReader is an iterator which yields bytes chunks (and an empty
// bytes object on poll timeouts on Unix). Chunks returns an equivalent
// channel: an empty slice signals a poll timeout so callers can tick parsers.
type InputReader interface {
	// Close closes the reader (will end the chunk stream).
	Close()
	// Chunks returns the channel of byte chunks.
	Chunks() <-chan []byte
}

// fileInputReader reads chunks from an *os.File.
type fileInputReader struct {
	file         *os.File
	timeout      time.Duration
	emitTimeouts bool

	closed    chan struct{}
	closeOnce sync.Once
	chunks    chan []byte
}

// newFileInputReader creates a fileInputReader. When emitTimeouts is true an
// empty chunk is emitted after each timeout (Unix selectors behaviour).
func newFileInputReader(file *os.File, timeout float64, emitTimeouts bool) *fileInputReader {
	if timeout <= 0 {
		timeout = 0.1
	}
	reader := &fileInputReader{
		file:         file,
		timeout:      time.Duration(timeout * float64(time.Second)),
		emitTimeouts: emitTimeouts,
		closed:       make(chan struct{}),
		chunks:       make(chan []byte),
	}
	go reader.run()
	return reader
}

// NewInputReaderFromFile creates an InputReader reading from file. It is
// mainly useful for tests.
func NewInputReaderFromFile(file *os.File, timeout float64, emitTimeouts bool) InputReader {
	return newFileInputReader(file, timeout, emitTimeouts)
}

// NewInputReader creates the platform InputReader (Python's InputReader).
// timeout defaults to 0.1 seconds.
func NewInputReader(timeout ...float64) InputReader {
	value := 0.1
	if len(timeout) > 0 {
		value = timeout[0]
	}
	return platformNewInputReader(value)
}

// run reads chunks from the file and forwards them to the chunks channel.
func (r *fileInputReader) run() {
	defer close(r.chunks)
	readCh := make(chan []byte)
	go func() {
		defer close(readCh)
		buffer := make([]byte, 1024)
		for {
			count, err := r.file.Read(buffer)
			if count > 0 {
				chunk := make([]byte, count)
				copy(chunk, buffer[:count])
				select {
				case readCh <- chunk:
				case <-r.closed:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	var timer *time.Timer
	var tick <-chan time.Time
	if r.emitTimeouts {
		timer = time.NewTimer(r.timeout)
		defer timer.Stop()
		tick = timer.C
	}
	for {
		select {
		case <-r.closed:
			return
		case data, ok := <-readCh:
			if !ok {
				return
			}
			select {
			case r.chunks <- data:
			case <-r.closed:
				return
			}
			if timer != nil {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(r.timeout)
				tick = timer.C
			}
		case <-tick:
			select {
			case r.chunks <- []byte{}:
			case <-r.closed:
				return
			}
			timer.Reset(r.timeout)
		}
	}
}

// Close closes the reader, ending the chunk stream.
func (r *fileInputReader) Close() {
	if r == nil {
		return
	}
	r.closeOnce.Do(func() { close(r.closed) })
}

// Chunks returns the channel of byte chunks.
func (r *fileInputReader) Chunks() <-chan []byte { return r.chunks }

// stubInputReader is used when no platform input reader is available.
type stubInputReader struct {
	closed chan struct{}
	chunks chan []byte
	once   sync.Once
}

// newStubInputReader creates an InputReader which never yields data.
func newStubInputReader() *stubInputReader {
	chunks := make(chan []byte)
	close(chunks)
	return &stubInputReader{closed: make(chan struct{}), chunks: chunks}
}

// Close closes the reader.
func (r *stubInputReader) Close() {
	r.once.Do(func() { close(r.closed) })
}

// Chunks returns a closed channel.
func (r *stubInputReader) Chunks() <-chan []byte { return r.chunks }

var _ InputReader = (*fileInputReader)(nil)
var _ InputReader = (*stubInputReader)(nil)

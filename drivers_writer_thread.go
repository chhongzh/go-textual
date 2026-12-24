package textual

// drivers_writer_thread.go is a Go port of
// textual/drivers/_writer_thread.py.

import (
	"io"
	"os"
	"sync"
)

// MaxQueuedWrites is the maximum number of writes that may be queued before
// Write blocks (Python's MAX_QUEUED_WRITES).
const MaxQueuedWrites = 30

// WriterThread is a background writer / file-like object which performs
// writes to a file in the background (Python's WriterThread).
type WriterThread struct {
	file io.Writer

	mu        sync.Mutex
	queue     chan string
	stopCh    chan struct{}
	done      chan struct{}
	started   bool
	stopped   bool
	stopOnce  sync.Once
	startOnce sync.Once
}

// NewWriterThread creates a WriterThread writing to file. Call Start to begin
// processing writes in the background.
func NewWriterThread(file io.Writer) *WriterThread {
	return &WriterThread{
		file:   file,
		queue:  make(chan string, MaxQueuedWrites),
		stopCh: make(chan struct{}),
		done:   make(chan struct{}),
	}
}

// Write enqueues text for writing (Python's WriterThread.write). It blocks
// when the queue is full.
func (w *WriterThread) Write(text string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	stopped := w.stopped
	w.mu.Unlock()
	if stopped {
		return
	}
	w.queue <- text
}

// Isatty pretends to be a terminal: it always returns true.
func (w *WriterThread) Isatty() bool { return true }

// Fileno returns the file descriptor of the proxied file, or -1.
func (w *WriterThread) Fileno() int {
	if w == nil || w.file == nil {
		return -1
	}
	if file, ok := w.file.(*os.File); ok {
		return int(file.Fd())
	}
	if filer, ok := w.file.(interface{ Fd() uintptr }); ok {
		return int(filer.Fd())
	}
	if filer, ok := w.file.(interface{ Fileno() int }); ok {
		return filer.Fileno()
	}
	return -1
}

// Flush is a no-op because flushing is done in the writer goroutine
// (Python's WriterThread.flush).
func (w *WriterThread) Flush() {}

// flushFile flushes file if it supports flushing.
func (w *WriterThread) flushFile() {
	if w.file == nil {
		return
	}
	switch flusher := w.file.(type) {
	case interface{ Flush() error }:
		_ = flusher.Flush()
	case interface{ Flush() }:
		flusher.Flush()
	}
}

// writeText writes a single chunk to the underlying file.
func (w *WriterThread) writeText(text string) {
	if w.file == nil {
		return
	}
	_, _ = io.WriteString(w.file, text)
}

// Start begins the background writer goroutine (Python's Thread.start). It is
// safe to call more than once.
func (w *WriterThread) Start() {
	if w == nil {
		return
	}
	w.startOnce.Do(func() {
		w.mu.Lock()
		w.started = true
		w.mu.Unlock()
		go w.run()
	})
}

// run reads from the queue, writes to the file, and flushes when there is a
// break in the queue (Python's WriterThread.run).
func (w *WriterThread) run() {
	defer close(w.done)
	for {
		select {
		case text := <-w.queue:
			w.writeText(text)
			if len(w.queue) == 0 {
				w.flushFile()
			}
		case <-w.stopCh:
			for {
				select {
				case text := <-w.queue:
					w.writeText(text)
				default:
					w.flushFile()
					return
				}
			}
		}
	}
}

// Stop stops the writer goroutine, draining queued writes, and blocks until it
// has finished (Python's WriterThread.stop).
func (w *WriterThread) Stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.stopped = true
	started := w.started
	w.mu.Unlock()
	if !started {
		return
	}
	w.stopOnce.Do(func() { close(w.stopCh) })
	<-w.done
}

// StopAndWait is an alias for Stop.
func (w *WriterThread) StopAndWait() { w.Stop() }

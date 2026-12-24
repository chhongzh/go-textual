package textual

// Compatibility facade for package writerthread.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txwriterthread "github.com/chhongzh/go-textualize/internal/writerthread"
)

// MaxQueuedWrites is the maximum number of writes that may be queued before
// Write blocks (Python's MAX_QUEUED_WRITES).
const MaxQueuedWrites = txwriterthread.MaxQueuedWrites

// NewWriterThread creates a WriterThread writing to file. Call Start to begin
// processing writes in the background.
var NewWriterThread = txwriterthread.NewWriterThread

// WriterThread is a background writer / file-like object which performs
// writes to a file in the background (Python's WriterThread).
type WriterThread = txwriterthread.WriterThread

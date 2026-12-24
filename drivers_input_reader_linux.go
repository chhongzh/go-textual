//go:build linux

package textual

// drivers_input_reader_linux.go is a Go port of
// textual/drivers/_input_reader_linux.py.
//
// Python's InputReader uses a selector with a timeout, yielding an empty
// bytes object when no input is available so the caller can tick the escape
// sequence parser. The Go implementation reads stdin in a goroutine and emits
// an empty chunk on each timeout.

import "os"

// newLinuxInputReader creates the Linux input reader reading from stdin.
func newLinuxInputReader(timeout float64) InputReader {
	return newFileInputReader(os.Stdin, timeout, true)
}

func init() {
	platformNewInputReader = newLinuxInputReader
}

//go:build windows

package textual

// drivers_input_reader_windows.go is a Go port of
// textual/drivers/_input_reader_windows.py.
//
// Python's Windows InputReader blocks on os.read(stdin, 1024) and yields
// chunks until stdin is closed or an error occurs. The Go implementation does
// the same in a background goroutine.

import "os"

// newWindowsInputReader creates the Windows input reader reading from stdin.
func newWindowsInputReader(timeout float64) InputReader {
	return newFileInputReader(os.Stdin, timeout, false)
}

func init() {
	platformNewInputReader = newWindowsInputReader
}

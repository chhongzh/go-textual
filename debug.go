package textual

// debug.go is a faithful Go port of textual/_debug.py.

import (
	"fmt"
	"runtime"
)

// GetCallerFileAndLine gets the caller filename and line, if in debug mode,
// otherwise returns "" (Python's get_caller_file_and_line, which returns None
// when DEBUG is false).
//
// It returns "path:line" of the caller of the function that called
// GetCallerFileAndLine (matching Python's currentframe().f_back.f_back),
// when constants.Debug is true.
func GetCallerFileAndLine() string {
	if !Debug {
		return ""
	}
	_, file, line, ok := runtime.Caller(2)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%s:%d", file, line)
}

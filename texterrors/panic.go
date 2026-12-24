package texterrors

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// Go panics have no traceback object, so recovered panic values have to be
// wrapped in an error that captures the stack while unwinding. rich.PanicError
// does exactly that: rich.TracebackFromException and rich.ExtractError
// recognize it and render the panic value together with the frames and source
// lines from the captured stack.

// textualPanicError converts a value recovered from a panic into an error that
// carries the panic value and the Go stack captured at the recover site.
//
// Recovered errors keep their identity through *rich.PanicError.Unwrap, so
// errors.Is and errors.As continue to work.
func TextualPanicError(recovered any) error {
	return rich.NewPanicError(recovered)
}

// appErrorTracebackOptions mirrors the options of Python's App._fatal_error:
// Traceback(show_locals=True, width=None, locals_max_length=5, suppress=[rich]).
func appErrorTracebackOptions() []rich.TracebackOption {
	return []rich.TracebackOption{
		rich.WithTracebackShowLocals(true),
		rich.WithTracebackWidth(-1),
		rich.WithTracebackLocalsMaxLength(5),
	}
}

// appErrorRenderable returns the renderable used to display err when the app
// exits because of an unhandled error. Errors that render themselves (rich's
// __rich__ protocol, represented by rich.Renderable) are kept as-is;
// everything else is rendered as a rich traceback so panics show their frames
// and source lines instead of a bare error string.
func AppErrorRenderable(err error) any {
	if err == nil {
		return nil
	}
	if renderable, ok := err.(rich.Renderable); ok {
		return renderable
	}
	trace := rich.ExtractError(err)
	AppFilterTrace(trace)
	return rich.NewTraceback(trace, appErrorTracebackOptions()...)
}

// appFrameFilter holds the source paths excluded from app tracebacks. The set
// is computed once: the renderer's own package (rich, analogous to Python's
// Traceback(suppress=[rich])), the Go runtime and reflection plumbing, and the
// framework's own root-package source files. Application code, examples,
// third-party packages and test files are kept.
var (
	appFrameFilterOnce         sync.Once
	appFrameFilterPrefixes     []string
	appFrameFilterPackageDir   string
	appFrameFilterPackageReady bool
	appFrameFilterModuleRoot   string
)

func initAppFrameFilter() {
	appFrameFilterOnce.Do(func() {
		if pc := reflect.ValueOf(rich.NewPanicError).Pointer(); pc != 0 {
			if fn := runtime.FuncForPC(pc); fn != nil {
				if file, _ := fn.FileLine(pc); file != "" {
					appFrameFilterPrefixes = append(appFrameFilterPrefixes, appFramePathKey(filepath.Dir(file))+"/")
				}
			}
		}
		if root := goRoot(); root != "" {
			rootDir := appFramePathKey(filepath.Join(root, "src")) + "/"
			appFrameFilterPrefixes = append(appFrameFilterPrefixes,
				rootDir+"runtime/",
				rootDir+"reflect/",
			)
		}
		if _, file, _, ok := runtime.Caller(0); ok && file != "" {
			appFrameFilterPackageDir = appFramePathKey(filepath.Dir(file))
			appFrameFilterPackageReady = appFrameFilterPackageDir != ""
			// Locate the module root (the directory holding go.mod) so that
			// framework frames in every subpackage are suppressed, while
			// application code under examples/ is kept.
			dir := filepath.Dir(file)
			for {
				if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
					appFrameFilterModuleRoot = appFramePathKey(dir)
					break
				}
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}
		}
	})
}

// goRoot returns the Go installation root. It reads the GOROOT environment
// variable first (as runtime.GOROOT does) and otherwise derives the root from
// the recorded source location of a runtime function.
func goRoot() string {
	if root := os.Getenv("GOROOT"); root != "" {
		return root
	}
	return runtimeSourceRoot()
}

// runtimeSourceRoot derives the Go installation root from the build-time source
// path of runtime.Caller. It returns "" when the path is not absolute (for
// example when the binary was built with -trimpath).
func runtimeSourceRoot() string {
	pc := reflect.ValueOf(runtime.Caller).Pointer()
	if fn := runtime.FuncForPC(pc); fn != nil {
		file, _ := fn.FileLine(pc)
		if file == "" {
			return ""
		}
		// file is <GOROOT>/src/runtime/extern.go.
		srcDir := filepath.Dir(filepath.Dir(file))
		if filepath.Base(srcDir) != "src" {
			return ""
		}
		return filepath.Dir(srcDir)
	}
	return ""
}

// appFramePathKey normalizes a source path for prefix comparisons across path
// separators and (on Windows) letter case.
func appFramePathKey(path string) string {
	normalized := filepath.ToSlash(filepath.Clean(path))
	if runtime.GOOS == "windows" {
		return strings.ToLower(normalized)
	}
	return normalized
}

// appFrameSuppressed reports whether frame points into the rendering runtime
// or framework plumbing rather than application code.
func AppFrameSuppressed(frame rich.Frame) bool {
	if frame.Filename == "" || strings.HasPrefix(frame.Filename, "<") {
		return false
	}
	initAppFrameFilter()
	key := appFramePathKey(frame.Filename)
	for _, prefix := range appFrameFilterPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	if appFrameFilterPackageReady && appFramePathKey(filepath.Dir(frame.Filename)) == appFrameFilterPackageDir {
		return !strings.HasSuffix(filepath.Base(frame.Filename), "_test.go")
	}
	if appFrameFilterModuleRoot != "" {
		rootPrefix := appFrameFilterModuleRoot + "/"
		if strings.HasPrefix(key, rootPrefix) &&
			!strings.HasPrefix(key, rootPrefix+"examples/") &&
			!strings.HasSuffix(filepath.Base(frame.Filename), "_test.go") {
			return true
		}
	}
	return false
}

// appFilterTrace removes rendering plumbing from every stack in trace. A stack
// whose frames are all suppressed keeps the original frames so the traceback
// still shows where the failure happened.
func AppFilterTrace(trace *rich.Trace) {
	if trace == nil {
		return
	}
	for _, stack := range trace.Stacks {
		appFilterStack(stack)
	}
}

func appFilterStack(stack *rich.TracebackStack) {
	if stack == nil {
		return
	}
	if len(stack.Frames) > 0 {
		kept := make([]rich.Frame, 0, len(stack.Frames))
		for _, frame := range stack.Frames {
			if !AppFrameSuppressed(frame) {
				kept = append(kept, frame)
			}
		}
		if len(kept) > 0 {
			stack.Frames = kept
		}
	}
	for _, group := range stack.Exceptions {
		AppFilterTrace(group)
	}
}

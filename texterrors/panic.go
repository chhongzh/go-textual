package texterrors

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	richcore "github.com/chhongzh/go-rich/core"
	richtraceback "github.com/chhongzh/go-rich/traceback"
)

// Go panics have no traceback object, so recovered panic values have to be
// wrapped in an error that captures the stack while unwinding. A
// *traceback.PanicError does exactly that: traceback.ExtractError and
// traceback.NewTraceback recognize it and render the panic value together with
// the frames and source lines from the captured stack.

// TextualPanicError converts a value recovered from a panic into an error that
// carries the panic value and the Go stack captured at the recover site.
//
// Recovered errors keep their identity through *traceback.PanicError.Unwrap,
// so errors.Is and errors.As continue to work.
func TextualPanicError(recovered any) error {
	return richtraceback.NewPanicError(recovered)
}

// appErrorTracebackOptions configures the traceback shown when the app exits
// because of an unhandled error. Python's App._fatal_error renders the
// traceback with an unconstrained width; Go has no local-variable capture, and
// the rendering runtime and framework frames are removed by AppFilterTrace.
func appErrorTracebackOptions() []richtraceback.TracebackOption {
	return []richtraceback.TracebackOption{
		richtraceback.WithTracebackWidth(-1),
	}
}

// AppErrorRenderable returns the renderable used to display err when the app
// exits because of an unhandled error. Errors that render themselves
// (implementing core.Renderable) are kept as-is; everything else is rendered
// as a rich traceback so panics show their frames and source lines instead of
// a bare error string.
func AppErrorRenderable(err error) any {
	if err == nil {
		return nil
	}
	if renderable, ok := err.(richcore.Renderable); ok {
		return renderable
	}
	trace := richtraceback.ExtractError(err)
	AppFilterTrace(trace)
	return richtraceback.NewTraceback(trace, appErrorTracebackOptions()...)
}

// Module paths used to recognize framework frames when binaries are built with
// -trimpath, where recorded source paths are relative and module roots cannot
// be located from the file system.
const (
	appModulePath = "github.com/chhongzh/go-textualize"
	// richModuleSuffix identifies the go-rich module in build metadata; the
	// full path is resolved from debug.ReadBuildInfo so it is not hardcoded.
	richModuleSuffix = "/go-rich"
)

// richModulePath returns the go-rich module path recorded in the build info,
// or "" when it cannot be determined.
func richModulePath() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, dep := range info.Deps {
		if strings.HasSuffix(dep.Path, richModuleSuffix) {
			return dep.Path
		}
	}
	return ""
}

// appFrameFilter holds the source paths excluded from app tracebacks. The set
// is computed once: the renderer's own module (go-rich, analogous to Python's
// Traceback(suppress=[rich])), the Go runtime and reflection plumbing, and the
// framework's own module source files. Application code, examples,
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
		addRichFrameFilterPrefixes()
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
			if root := moduleRootOfFile(file); root != "" {
				appFrameFilterModuleRoot = appFramePathKey(root)
			} else if !filepath.IsAbs(file) {
				appFrameFilterModuleRoot = appFramePathKey(appModulePath)
			}
		}
	})
}

// addRichFrameFilterPrefixes adds the go-rich module root (derived from the
// source location of traceback.NewPanicError) to the suppressed prefixes.
func addRichFrameFilterPrefixes() {
	pc := reflect.ValueOf(richtraceback.NewPanicError).Pointer()
	if pc == 0 {
		return
	}
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return
	}
	file, _ := fn.FileLine(pc)
	if file == "" {
		return
	}
	root := moduleRootOfFile(file)
	if root == "" {
		if filepath.IsAbs(file) {
			root = filepath.Dir(file)
		} else {
			root = richModulePath()
		}
	}
	if root == "" {
		return
	}
	appFrameFilterPrefixes = append(appFrameFilterPrefixes, appFramePathKey(root)+"/")
}

// moduleRootOfFile returns the nearest ancestor directory of file holding a
// go.mod file, or "" when there is none.
func moduleRootOfFile(file string) string {
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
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

// AppFrameSuppressed reports whether frame points into the rendering runtime
// or framework plumbing rather than application code.
func AppFrameSuppressed(frame richtraceback.Frame) bool {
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

// AppFilterTrace removes rendering plumbing from every trace in the chain
// formed by trace and its Causes. A trace whose frames are all suppressed
// keeps the original frames so the traceback still shows where the failure
// happened.
func AppFilterTrace(trace *richtraceback.Trace) {
	if trace == nil {
		return
	}
	if len(trace.Frames) > 0 {
		kept := make([]richtraceback.Frame, 0, len(trace.Frames))
		for _, frame := range trace.Frames {
			if !AppFrameSuppressed(frame) {
				kept = append(kept, frame)
			}
		}
		if len(kept) > 0 {
			trace.Frames = kept
		}
	}
	for _, cause := range trace.Causes {
		AppFilterTrace(cause)
	}
}

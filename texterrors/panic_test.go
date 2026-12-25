package texterrors

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richtraceback "github.com/chhongzh/go-rich/traceback"
)

type renderableError struct {
	text string
}

func (e *renderableError) Error() string { return e.text }

func (e *renderableError) Render(richcore.Console, richgeometry.ConsoleOptions) []richcore.Segment {
	return nil
}

func panicHelperBoom() {
	panic("recovered-boom")
}

func recoverPanic() (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = TextualPanicError(recovered)
		}
	}()
	panicHelperBoom()
	return nil
}

func frameNames(trace *richtraceback.Trace) []string {
	if trace == nil {
		return nil
	}
	names := make([]string, 0, len(trace.Frames))
	for _, frame := range trace.Frames {
		names = append(names, frame.Name)
	}
	for _, cause := range trace.Causes {
		names = append(names, frameNames(cause)...)
	}
	return names
}

func frameNamesContain(names []string, substring string) bool {
	for _, name := range names {
		if strings.Contains(name, substring) {
			return true
		}
	}
	return false
}

func TestTextualPanicErrorGoNative(t *testing.T) {
	sentinel := errors.New("sentinel-boom")
	cases := []struct {
		name      string
		recovered any
		wantError string
		wantCause error
	}{
		{name: "string", recovered: "boom", wantError: "panic: string: boom"},
		{name: "error", recovered: sentinel, wantError: "panic: sentinel-boom", wantCause: sentinel},
		{name: "integer", recovered: 42, wantError: "panic: int: 42"},
		{name: "nil", recovered: nil, wantError: "panic: <nil>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := TextualPanicError(tc.recovered)
			if err == nil {
				t.Fatal("TextualPanicError returned nil")
			}
			panicErr := &richtraceback.PanicError{}
			if !errors.As(err, &panicErr) {
				t.Fatalf("error type = %T, want *traceback.PanicError", err)
			}
			if got := err.Error(); got != tc.wantError {
				t.Errorf("Error() = %q, want %q", got, tc.wantError)
			}
			if len(panicErr.Stack) == 0 {
				t.Error("Stack is empty, want captured Go stack")
			}
			if tc.wantCause != nil {
				if !errors.Is(err, tc.wantCause) {
					t.Errorf("errors.Is(err, cause) = false")
				}
				if got := panicErr.Unwrap(); !errors.Is(got, tc.wantCause) {
					t.Errorf("Unwrap() = %v, want %v", got, tc.wantCause)
				}
			} else if panicErr.Unwrap() != nil {
				t.Errorf("Unwrap() = %v, want nil", panicErr.Unwrap())
			}
			if !frameNamesContain(frameNames(richtraceback.ExtractError(err)), "TestTextualPanicErrorGoNative") {
				t.Errorf("frames = %v, want TestTextualPanicErrorGoNative", frameNames(richtraceback.ExtractError(err)))
			}
		})
	}

	// A real panic/recover cycle keeps the panicking function's frame.
	recoveredErr := recoverPanic()
	if recoveredErr == nil {
		t.Fatal("recoverPanic returned nil")
	}
	if !strings.Contains(recoveredErr.Error(), "recovered-boom") {
		t.Errorf("recovered error = %v, want recovered-boom", recoveredErr)
	}
	if names := frameNames(richtraceback.ExtractError(recoveredErr)); !frameNamesContain(names, "panicHelperBoom") {
		t.Errorf("frames = %v, want panicHelperBoom", names)
	}
}

func TestAppErrorRenderableGoNative(t *testing.T) {
	renderableErr := &renderableError{text: "styled-error"}
	plainErr := errors.New("plain")
	panicErr := TextualPanicError("boom")
	cases := []struct {
		name       string
		err        error
		wantNil    bool
		wantFrames bool
		sameValue  error
	}{
		{name: "nil", err: nil, wantNil: true},
		{name: "plain error renders traceback", err: plainErr},
		{name: "panic error renders traceback", err: panicErr, wantFrames: true},
		{name: "renderable error kept as-is", err: renderableErr, sameValue: renderableErr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AppErrorRenderable(tc.err)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("AppErrorRenderable(nil) = %#v, want nil", got)
				}
				return
			}
			if tc.sameValue != nil {
				gotErr, ok := got.(error)
				if !ok || !errors.Is(tc.sameValue, gotErr) {
					t.Fatalf("AppErrorRenderable(renderable) = %#v, want the original error", got)
				}
				return
			}
			tb, ok := got.(*richtraceback.Traceback)
			if !ok {
				t.Fatalf("AppErrorRenderable(%v) = %T, want *traceback.Traceback", tc.err, got)
			}
			if tb.Trace == nil || tb.Trace.Message == "" {
				t.Fatalf("traceback trace is empty: %#v", tb.Trace)
			}
			if tc.wantFrames && len(tb.Trace.Frames) == 0 {
				t.Fatalf("traceback frames are empty: %#v", tb.Trace)
			}
		})
	}
}

func TestAppFrameSuppressedGoNative(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	packageDir := filepath.Dir(testFile)

	type suppressionCase struct {
		name     string
		filename string
		want     bool
	}
	cases := []suppressionCase{
		{name: "test file kept", filename: filepath.Join(packageDir, "panic_test.go"), want: false},
		{name: "framework source suppressed", filename: filepath.Join(packageDir, "errors.go"), want: true},
		{name: "external app kept", filename: filepath.Join(t.TempDir(), "main.go"), want: false},
		{name: "example kept", filename: filepath.Join(appFrameFilterModuleRoot, "examples", "demo", "main.go"), want: false},
		{name: "synthetic filename kept", filename: "<string>", want: false},
		{name: "empty filename kept", filename: "", want: false},
	}
	if goroot := goRoot(); goroot != "" {
		cases = append(cases,
			suppressionCase{name: "runtime source suppressed", filename: filepath.Join(goroot, "src", "runtime", "panic.go"), want: true},
			suppressionCase{name: "reflect source suppressed", filename: filepath.Join(goroot, "src", "reflect", "value.go"), want: true},
			suppressionCase{name: "other stdlib kept", filename: filepath.Join(goroot, "src", "net", "http", "server.go"), want: false},
		)
	}
	if richFile := goRichSourceFile(t); richFile != "" {
		cases = append(cases, suppressionCase{name: "go-rich source suppressed", filename: richFile, want: true})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AppFrameSuppressed(richtraceback.Frame{Filename: tc.filename, Name: "f"}); got != tc.want {
				t.Errorf("AppFrameSuppressed(%q) = %v, want %v", tc.filename, got, tc.want)
			}
		})
	}
}

func goRichSourceFile(t *testing.T) string {
	t.Helper()
	pc := reflect.ValueOf(richtraceback.NewPanicError).Pointer()
	if pc == 0 {
		t.Skip("cannot resolve traceback.NewPanicError")
	}
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		t.Skip("runtime.FuncForPC returned nil")
	}
	file, _ := fn.FileLine(pc)
	if file == "" {
		t.Skip("runtime.Func.FileLine returned no file")
	}
	return file
}

func TestAppFilterTraceGoNative(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	packageDir := filepath.Dir(testFile)
	kept := richtraceback.Frame{Filename: filepath.Join(packageDir, "panic_test.go"), Name: "kept"}
	dropped := richtraceback.Frame{Filename: filepath.Join(packageDir, "errors.go"), Name: "dropped"}

	cause := &richtraceback.Trace{
		Message: "error: cause",
		Frames:  []richtraceback.Frame{dropped, kept},
	}
	trace := &richtraceback.Trace{
		Message: "error: root",
		Frames:  []richtraceback.Frame{dropped, kept},
		Causes:  []*richtraceback.Trace{cause},
	}
	allDropped := &richtraceback.Trace{
		Message: "error: all dropped",
		Frames:  []richtraceback.Frame{dropped},
		Causes:  []*richtraceback.Trace{nil},
	}
	trace.Causes = append(trace.Causes, allDropped)

	AppFilterTrace(trace)
	if got := trace.Frames; len(got) != 1 || got[0].Name != "kept" {
		t.Errorf("root frames = %v, want [kept]", got)
	}
	if got := cause.Frames; len(got) != 1 || got[0].Name != "kept" {
		t.Errorf("cause frames = %v, want [kept]", got)
	}
	if got := allDropped.Frames; len(got) != 1 || got[0].Name != "dropped" {
		t.Errorf("all-suppressed frames = %v, want original [dropped]", got)
	}

	// A nil trace is ignored.
	AppFilterTrace(nil)
}

func TestModuleRootOfFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "a", "b", "file.go")
	if got := moduleRootOfFile(nested); got != root {
		t.Errorf("moduleRootOfFile(%q) = %q, want %q", nested, got, root)
	}
	if got := moduleRootOfFile(filepath.Join(root, "file.go")); got != root {
		t.Errorf("moduleRootOfFile(root file) = %q, want %q", got, root)
	}

	// Without a go.mod in any ancestor the helper reports no module root.
	noModule := filepath.Join(t.TempDir(), "sub", "file.go")
	if got := moduleRootOfFile(noModule); got != "" {
		t.Errorf("moduleRootOfFile(%q) = %q, want empty", noModule, got)
	}
}

func TestRichModulePathFromBuildInfo(t *testing.T) {
	got := richModulePath()
	if got == "" || !strings.HasSuffix(got, richModuleSuffix) {
		t.Errorf("richModulePath() = %q, want a module path ending in %q", got, richModuleSuffix)
	}
}

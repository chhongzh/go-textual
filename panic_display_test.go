package textual

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richtraceback "github.com/chhongzh/go-rich/traceback"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// Tests for Go-panic-aware rich tracebacks: recovered panics become
// *traceback.PanicError values that keep the panic value and the captured Go
// stack, App.HandleException renders them as a *traceback.Traceback, and panics
// in widget handlers, timers and callbacks produce tracebacks with frames and
// source rather than a bare "panic: ..." string.

// ---------------------------------------------------------------------------
// Helpers and test types
// ---------------------------------------------------------------------------

func pdFrameNames(err error) []string {
	trace := richtraceback.ExtractError(err)
	if trace == nil {
		return nil
	}
	var names []string
	var collect func(*richtraceback.Trace)
	collect = func(trace *richtraceback.Trace) {
		if trace == nil {
			return
		}
		for _, frame := range trace.Frames {
			names = append(names, frame.Name)
		}
		for _, cause := range trace.Causes {
			collect(cause)
		}
	}
	collect(trace)
	return names
}

func pdHasFrameContaining(err error, substring string) bool {
	for _, name := range pdFrameNames(err) {
		if strings.Contains(name, substring) {
			return true
		}
	}
	return false
}

// pdTracebackText renders the traceback for err with a wide, uncolored console
// so assertions can match frame and panic text.
func pdTracebackText(err error) string {
	tb := richtraceback.TracebackFromError(err,
		richtraceback.WithTracebackWidth(-1),
	)
	txtexterrors.AppFilterTrace(tb.Trace)
	buf := &bytes.Buffer{}
	console := richconsole.NewConsole(
		richconsole.WithFile(buf),
		richconsole.WithWidth(120),
		richconsole.WithNoColor(true),
		richconsole.WithMarkup(false),
		richconsole.WithHighlight(false),
		richconsole.WithLegacyWindows(false),
		richconsole.WithForceTerminal(true),
	)
	console.Print(tb)
	return buf.String()
}

// pdCaptureErrorConsole redirects the app's error console to a buffer so the
// printed exit renderables can be inspected.
func pdCaptureErrorConsole(app *App) *bytes.Buffer {
	buf := &bytes.Buffer{}
	app.errorConsole = richconsole.NewConsole(
		richconsole.WithFile(buf),
		richconsole.WithWidth(120),
		richconsole.WithNoColor(true),
		richconsole.WithMarkup(false),
		richconsole.WithHighlight(false),
		richconsole.WithLegacyWindows(false),
		richconsole.WithForceTerminal(true),
	)
	return buf
}

func pdExitRenderables(app *App) []any {
	app.exitRenderablesMu.Lock()
	defer app.exitRenderablesMu.Unlock()
	return append([]any(nil), app.exitRenderables...)
}

// pdRenderableError is an error that renders itself through core.Renderable
// (for example StylesheetParseError).
type pdRenderableError struct {
	text string
}

func (e *pdRenderableError) Error() string { return e.text }

func (e *pdRenderableError) Render(richcore.Console, richgeometry.ConsoleOptions) []richcore.Segment {
	return nil
}

func pdRealPanicHelper() {
	panic("recovered-boom")
}

func pdRecoverPanic() (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = txtexterrors.TextualPanicError(recovered)
		}
	}()
	pdRealPanicHelper()
	return nil
}

func pdTextualPanicHelper(recovered any) error {
	return txtexterrors.TextualPanicError(recovered)
}

// ---------------------------------------------------------------------------
// TextualPanicError and AppErrorRenderable
// ---------------------------------------------------------------------------

func TestTextualPanicErrorTable(t *testing.T) {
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
			err := pdTextualPanicHelper(tc.recovered)
			if err == nil {
				t.Fatal("TextualPanicError returned nil")
			}
			panicErr := &richtraceback.PanicError{}
			ok := errors.As(err, &panicErr)
			if !ok {
				t.Fatalf("error type = %T, want *traceback.PanicError", err)
			}
			if got := err.Error(); got != tc.wantError {
				t.Errorf("Error() = %q, want %q", got, tc.wantError)
			}
			if len(panicErr.PanicStack()) == 0 {
				t.Error("PanicStack() is empty, want captured Go stack")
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
			// The stack was captured synchronously in this test goroutine, so
			// it includes the test function that called the helper.
			if !pdHasFrameContaining(err, "TestTextualPanicErrorTable") {
				t.Errorf("frames = %v, want TestTextualPanicErrorTable", pdFrameNames(err))
			}
		})
	}

	// A real panic/recover cycle keeps the panicking function's frame.
	recoveredErr := pdRecoverPanic()
	if recoveredErr == nil {
		t.Fatal("pdRecoverPanic returned nil")
	}
	if !strings.Contains(recoveredErr.Error(), "recovered-boom") {
		t.Errorf("recovered error = %v, want recovered-boom", recoveredErr)
	}
	if !pdHasFrameContaining(recoveredErr, "pdRealPanicHelper") {
		t.Errorf("frames = %v, want pdRealPanicHelper", pdFrameNames(recoveredErr))
	}
}

func TestAppErrorRenderableTable(t *testing.T) {
	renderableErr := &pdRenderableError{text: "styled-error"}
	plainErr := errors.New("plain")
	panicErr := pdTextualPanicHelper("boom")
	cases := []struct {
		name        string
		err         error
		wantNil     bool
		wantType    any
		sameValue   error
		wantMessage string
		wantFrames  bool
	}{
		{name: "nil", err: nil, wantNil: true},
		{name: "plain error renders traceback", err: plainErr, wantType: (*richtraceback.Traceback)(nil), wantMessage: "error: plain"},
		{name: "panic error renders traceback", err: panicErr, wantType: (*richtraceback.Traceback)(nil), wantMessage: "panic: string: boom", wantFrames: true},
		{name: "renderable error kept as-is", err: renderableErr, sameValue: renderableErr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := txtexterrors.AppErrorRenderable(tc.err)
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
			if tb.Trace == nil {
				t.Fatalf("traceback trace is nil for %v", tc.err)
			}
			if tc.wantMessage != "" && tb.Trace.Message != tc.wantMessage {
				t.Errorf("trace message = %q, want %q", tb.Trace.Message, tc.wantMessage)
			}
			if tc.wantFrames && len(tb.Trace.Frames) == 0 {
				t.Errorf("traceback frames are empty: %#v", tb.Trace)
			}
		})
	}
}

func TestAppFrameSuppressedTable(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	packageDir := filepath.Dir(testFile)
	gorootBytes, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatalf("go env GOROOT: %v", err)
	}
	goroot := strings.TrimSpace(string(gorootBytes))
	type suppressionCase struct {
		name     string
		filename string
		want     bool
	}
	cases := []suppressionCase{
		{name: "test file kept", filename: filepath.Join(packageDir, "panic_display_test.go"), want: false},
		{name: "framework source suppressed", filename: filepath.Join(packageDir, "app.go"), want: true},
		{name: "external app kept", filename: filepath.Join(t.TempDir(), "main.go"), want: false},
		{name: "synthetic filename kept", filename: "<string>", want: false},
		{name: "empty filename kept", filename: "", want: false},
	}
	if goroot != "" {
		cases = append(cases,
			suppressionCase{name: "runtime source suppressed", filename: filepath.Join(goroot, "src", "runtime", "panic.go"), want: true},
			suppressionCase{name: "reflect source suppressed", filename: filepath.Join(goroot, "src", "reflect", "value.go"), want: true},
			suppressionCase{name: "other stdlib kept", filename: filepath.Join(goroot, "src", "net", "http", "server.go"), want: false},
		)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := txtexterrors.AppFrameSuppressed(richtraceback.Frame{Filename: tc.filename, Name: "f"}); got != tc.want {
				t.Errorf("AppFrameSuppressed(%q) = %v, want %v", tc.filename, got, tc.want)
			}
		})
	}
}

func TestAppFilterTraceKeepsFallbackAndGroups(t *testing.T) {
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	packageDir := filepath.Dir(testFile)
	kept := richtraceback.Frame{Filename: filepath.Join(packageDir, "panic_display_test.go"), Name: "kept"}
	dropped := richtraceback.Frame{Filename: filepath.Join(packageDir, "app.go"), Name: "dropped"}

	cause := &richtraceback.Trace{Frames: []richtraceback.Frame{dropped, kept}}
	trace := &richtraceback.Trace{
		Frames: []richtraceback.Frame{dropped, kept},
		Causes: []*richtraceback.Trace{
			cause,
			{Frames: []richtraceback.Frame{dropped}}, // every frame suppressed: keep originals
		},
	}

	txtexterrors.AppFilterTrace(trace)
	if got := trace.Frames; len(got) != 1 || got[0].Name != "kept" {
		t.Errorf("root frames = %v, want [kept]", got)
	}
	if got := cause.Frames; len(got) != 1 || got[0].Name != "kept" {
		t.Errorf("cause frames = %v, want [kept]", got)
	}
	if got := trace.Causes[1].Frames; len(got) != 1 || got[0].Name != "dropped" {
		t.Errorf("all-suppressed frames = %v, want original [dropped]", got)
	}
}

// ---------------------------------------------------------------------------
// HandleException / FatalError rendering
// ---------------------------------------------------------------------------

type pdHandleApp struct {
	App
}

func (a *pdHandleApp) Compose() []any { return nil }

func TestHandleExceptionRendersRichTraceback(t *testing.T) {
	app := &pdHandleApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := pdTextualPanicHelper("handle-boom")
	app.HandleException(err)

	if code := app.ReturnCode(); code == nil || *code != 1 {
		t.Errorf("ReturnCode = %v, want 1", code)
	}
	renderables := pdExitRenderables(&app.App)
	if len(renderables) != 1 {
		t.Fatalf("exit renderables = %d, want 1", len(renderables))
	}
	tb, ok := renderables[0].(*richtraceback.Traceback)
	if !ok {
		t.Fatalf("exit renderable = %T, want *traceback.Traceback", renderables[0])
	}
	if tb.Trace == nil || len(tb.Trace.Frames) == 0 {
		t.Fatal("exit traceback has no frames")
	}

	app.PrintErrorRenderables()
	out := buf.String()
	for _, want := range []string{"Panic traceback", "handle-boom", "TestHandleExceptionRendersRichTraceback"} {
		if !strings.Contains(out, want) {
			t.Errorf("printed traceback missing %q:\n%s", want, out)
		}
	}

	// The recorded exception stays reachable so RunTest/Run can return it.
	if !errors.Is(app.exception, err) {
		t.Errorf("recorded exception = %v, want the PanicError", app.exception)
	}
}

func TestHandleExceptionPassesThroughRenderableError(t *testing.T) {
	app := &pdHandleApp{}
	app.Init(app)
	renderable := &pdRenderableError{text: "renderable-boom"}
	app.HandleException(renderable)
	renderables := pdExitRenderables(&app.App)
	if len(renderables) != 1 {
		t.Fatalf("exit renderables = %d, want 1", len(renderables))
	}
	if renderables[0] != renderable {
		t.Errorf("exit renderable = %#v, want the renderable error", renderables[0])
	}
}

func TestFatalErrorRendersRecordedException(t *testing.T) {
	t.Run("with recorded exception", func(t *testing.T) {
		app := &pdHandleApp{}
		app.Init(app)
		buf := pdCaptureErrorConsole(&app.App)
		app.mu.Lock()
		app.exception = pdTextualPanicHelper("fatal-boom")
		app.mu.Unlock()

		app.FatalError()

		renderables := pdExitRenderables(&app.App)
		if len(renderables) != 1 {
			t.Fatalf("exit renderables = %d, want 1", len(renderables))
		}
		if _, ok := renderables[0].(*richtraceback.Traceback); !ok {
			t.Fatalf("FatalError renderable = %T, want *traceback.Traceback", renderables[0])
		}
		app.PrintErrorRenderables()
		if out := buf.String(); !strings.Contains(out, "Panic traceback") || !strings.Contains(out, "fatal-boom") {
			t.Errorf("FatalError output = %q, want traceback with fatal-boom", out)
		}
	})

	t.Run("without recorded exception", func(t *testing.T) {
		app := &pdHandleApp{}
		app.Init(app)
		app.FatalError()
		renderables := pdExitRenderables(&app.App)
		if len(renderables) != 1 || renderables[0] != "An unrecoverable error occurred" {
			t.Errorf("FatalError renderables = %#v, want the generic message", renderables)
		}
	})
}

// ---------------------------------------------------------------------------
// End-to-end panics inside RunTest
// ---------------------------------------------------------------------------

type pdOnMountPanicWidget struct {
	Widget
}

func (w *pdOnMountPanicWidget) Init(owner any, options ...WidgetOption) {
	w.Widget.Init(owner, options...)
}

func (w *pdOnMountPanicWidget) OnMount(event *Mount) {
	pdOnMountPanicHelper()
}

func pdOnMountPanicHelper() {
	values := []int{1}
	_ = values[3]
}

type pdOnMountPanicApp struct {
	App
}

func (a *pdOnMountPanicApp) Compose() []any {
	widget := &pdOnMountPanicWidget{}
	widget.Init(widget, WithID("pd-onmount"), WithCanFocus(true))
	return []any{widget}
}

func TestPanicInWidgetOnMountRendersTraceback(t *testing.T) {
	app := &pdOnMountPanicApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := app.RunTest(func(pilot *Pilot) error { return nil })
	if err == nil {
		t.Fatal("RunTest returned nil, want the mount panic")
	}
	var panicErr *richtraceback.PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("RunTest error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !strings.Contains(err.Error(), "index out of range") {
		t.Errorf("RunTest error = %v, want index out of range", err)
	}
	if !pdHasFrameContaining(err, "pdOnMountPanicHelper") {
		t.Errorf("frames = %v, want pdOnMountPanicHelper", pdFrameNames(err))
	}

	rendered := pdTracebackText(err)
	for _, want := range []string{"Panic traceback", "index out of range", "pdOnMountPanicHelper"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("traceback output missing %q:\n%s", want, rendered)
		}
	}

	out := buf.String()
	for _, want := range []string{"Panic traceback", "index out of range", "pdOnMountPanicHelper"} {
		if !strings.Contains(out, want) {
			t.Errorf("printed error output missing %q:\n%s", want, out)
		}
	}
	if code := app.ReturnCode(); code == nil || *code != 1 {
		t.Errorf("ReturnCode = %v, want 1", code)
	}
}

type pdKeyPanicWidget struct {
	Widget
}

func (w *pdKeyPanicWidget) Init(owner any, options ...WidgetOption) {
	w.Widget.Init(owner, options...)
}

func (w *pdKeyPanicWidget) OnKey(event *Key) {
	pdKeyPanicHelper()
}

func pdKeyPanicHelper() {
	panic("key-boom")
}

type pdKeyPanicApp struct {
	App
	widget *pdKeyPanicWidget
}

func (a *pdKeyPanicApp) Compose() []any {
	widget := &pdKeyPanicWidget{}
	widget.Init(widget, WithID("pd-key"), WithCanFocus(true))
	a.widget = widget
	return []any{widget}
}

// OnMount schedules a key delivery to the widget once the app loop is
// processing messages. Delivering the event directly to the widget pump keeps
// the panic routed through the normal DispatchMessage error path without
// blocking Pilot on a shutting-down app.
func (a *pdKeyPanicApp) OnMount(event *Mount) {
	a.CallLater(func() {
		if a.widget == nil {
			return
		}
		if err := a.widget.DispatchMessage(NewKey("a", nil)); err != nil {
			a.HandleException(err)
		}
	})
}

func TestPanicInWidgetEventHandlerRendersTraceback(t *testing.T) {
	app := &pdKeyPanicApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := app.RunTest(func(pilot *Pilot) error {
		select {
		case <-app.exceptionEvent:
		case <-time.After(2 * time.Second):
		}
		return nil
	})
	if err == nil {
		t.Fatal("RunTest returned nil, want the key handler panic")
	}
	var panicErr *richtraceback.PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("RunTest error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !pdHasFrameContaining(err, "pdKeyPanicHelper") {
		t.Errorf("frames = %v, want pdKeyPanicHelper", pdFrameNames(err))
	}
	if !pdHasFrameContaining(err, "OnKey") {
		t.Errorf("frames = %v, want the widget OnKey frame", pdFrameNames(err))
	}

	rendered := pdTracebackText(err)
	for _, want := range []string{"Panic traceback", "key-boom", "pdKeyPanicHelper"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("traceback output missing %q:\n%s", want, rendered)
		}
	}
	if out := buf.String(); !strings.Contains(out, "Panic traceback") || !strings.Contains(out, "key-boom") || !strings.Contains(out, "pdKeyPanicHelper") {
		t.Errorf("printed error output missing traceback details:\n%s", out)
	}
}

type pdTimerPanicApp struct {
	App
}

func (a *pdTimerPanicApp) Compose() []any { return nil }

func (a *pdTimerPanicApp) OnMount(event *Mount) {
	a.SetTimer(0.01, func() { pdTimerPanicHelper() })
}

func pdTimerPanicHelper() {
	panic("timer-boom")
}

func TestPanicInTimerCallbackRendersTraceback(t *testing.T) {
	app := &pdTimerPanicApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := app.RunTest(func(pilot *Pilot) error {
		select {
		case <-app.exceptionEvent:
		case <-time.After(2 * time.Second):
		}
		return nil
	})
	if err == nil {
		t.Fatal("RunTest returned nil, want the timer panic")
	}
	if _, ok := errors.AsType[*richtraceback.PanicError](err); !ok {
		t.Fatalf("RunTest error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !pdHasFrameContaining(err, "pdTimerPanicHelper") {
		t.Errorf("frames = %v, want pdTimerPanicHelper", pdFrameNames(err))
	}
	rendered := pdTracebackText(err)
	for _, want := range []string{"Panic traceback", "timer-boom", "pdTimerPanicHelper"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("traceback output missing %q:\n%s", want, rendered)
		}
	}
	if out := buf.String(); !strings.Contains(out, "Panic traceback") || !strings.Contains(out, "timer-boom") || !strings.Contains(out, "pdTimerPanicHelper") {
		t.Errorf("printed error output missing traceback details:\n%s", out)
	}
}

type pdCallbackPanicApp struct {
	App
}

func (a *pdCallbackPanicApp) Compose() []any { return nil }

func (a *pdCallbackPanicApp) OnMount(event *Mount) {
	a.CallLater(func() { pdCallbackPanicHelper() })
}

func pdCallbackPanicHelper() {
	panic("callback-boom")
}

func TestParserPanicCarriesTraceback(t *testing.T) {
	sentinel := errors.New("parser-err")
	cases := []struct {
		name        string
		recovered   any
		wantMessage string
		wantCause   error
	}{
		{name: "string panic", recovered: "parser-boom", wantMessage: "parser-boom"},
		{name: "error panic", recovered: sentinel, wantMessage: "parser-err", wantCause: sentinel},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parser := NewParser(func(p *Parser[string], emit func(string)) error {
				pdParserPanicHelper(tc.recovered)
				return nil
			})
			_, err := parser.Feed("")
			if err == nil {
				t.Fatal("Feed returned nil, want the parser panic")
			}
			var parseErr *ParseError
			if !errors.As(err, &parseErr) {
				t.Fatalf("error = %T (%v), want *ParseError", err, err)
			}
			if parseErr.Error() != tc.wantMessage {
				t.Errorf("ParseError = %q, want %q", parseErr.Error(), tc.wantMessage)
			}
			var panicErr *richtraceback.PanicError
			if !errors.As(err, &panicErr) {
				t.Fatalf("error chain has no *traceback.PanicError: %v", err)
			}
			if tc.wantCause != nil && !errors.Is(err, tc.wantCause) {
				t.Errorf("errors.Is(%v, cause) = false", err)
			}
			if !pdHasFrameContaining(err, "pdParserPanicHelper") {
				t.Errorf("frames = %v, want pdParserPanicHelper", pdFrameNames(err))
			}
			if !pdHasFrameContaining(err, "TestParserPanicCarriesTraceback") {
				t.Errorf("frames = %v, want a frame from TestParserPanicCarriesTraceback", pdFrameNames(err))
			}
			rendered := pdTracebackText(err)
			for _, want := range []string{tc.wantMessage, "pdParserPanicHelper"} {
				if !strings.Contains(rendered, want) {
					t.Errorf("traceback output missing %q:\n%s", want, rendered)
				}
			}
		})
	}
}

func pdParserPanicHelper(recovered any) {
	panic(recovered)
}

type pdAutoPilotPanicApp struct {
	App
}

func (a *pdAutoPilotPanicApp) Compose() []any { return nil }

func pdAutoPilotPanicHelper() {
	panic("autopilot-boom")
}

func TestAutoPilotPanicRendersTraceback(t *testing.T) {
	app := &pdAutoPilotPanicApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := app.Run(
		WithRunHeadless(true),
		WithRunSize(40, 12),
		WithRunAutoPilot(func(pilot *Pilot) error {
			pdAutoPilotPanicHelper()
			return nil
		}),
	)
	if err == nil {
		t.Fatal("Run returned nil, want the auto pilot panic")
	}
	var panicErr *richtraceback.PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Run error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !pdHasFrameContaining(err, "pdAutoPilotPanicHelper") {
		t.Errorf("frames = %v, want pdAutoPilotPanicHelper", pdFrameNames(err))
	}
	rendered := pdTracebackText(err)
	for _, want := range []string{"Panic traceback", "autopilot-boom", "pdAutoPilotPanicHelper"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("traceback output missing %q:\n%s", want, rendered)
		}
	}
	if out := buf.String(); !strings.Contains(out, "Panic traceback") || !strings.Contains(out, "autopilot-boom") || !strings.Contains(out, "pdAutoPilotPanicHelper") {
		t.Errorf("printed error output missing traceback details:\n%s", out)
	}
}

// pdRunAppWithTimeout runs fn in a goroutine and fails the test if it does not
// return within the deadline. It guards against shutdown deadlocks between
// App.Run, an autoPilot and a panicking app.
func pdRunAppWithTimeout(t *testing.T, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("App.Run did not return after the app panic (deadlock)")
		return nil
	}
}

type pdStartupPanicWidget struct {
	Widget
}

func (w *pdStartupPanicWidget) Init(owner any, options ...WidgetOption) {
	w.Widget.Init(owner, options...)
}

func (w *pdStartupPanicWidget) OnMount(event *Mount) {
	pdOnMountPanicHelper()
}

type pdStartupPanicApp struct {
	App
}

func (a *pdStartupPanicApp) Compose() []any {
	widget := &pdStartupPanicWidget{}
	widget.Init(widget, WithID("pd-startup-panic"))
	return []any{widget}
}

// TestAutoPilotPanicDuringStartupRendersTraceback covers a panic raised while
// the app is starting up (before the auto pilot can do anything). App.Run must
// return the PanicError and print the rich traceback instead of deadlocking in
// Pilot while the app pump is closing.
func TestAutoPilotPanicDuringStartupRendersTraceback(t *testing.T) {
	cases := []struct {
		name      string
		autoPilot func(*Pilot) error
	}{
		{name: "pause", autoPilot: func(p *Pilot) error { return p.Pause(0.05) }},
		{name: "press", autoPilot: func(p *Pilot) error { return p.Press("a") }},
		{name: "exit", autoPilot: func(p *Pilot) error { return p.Exit(nil) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &pdStartupPanicApp{}
			app.Init(app)
			buf := pdCaptureErrorConsole(&app.App)

			err := pdRunAppWithTimeout(t, func() error {
				return app.Run(
					WithRunHeadless(true),
					WithRunSize(100, 30),
					WithRunAutoPilot(tc.autoPilot),
				)
			})
			if err == nil {
				t.Fatal("Run returned nil, want the startup panic")
			}
			var panicErr *richtraceback.PanicError
			if !errors.As(err, &panicErr) {
				t.Fatalf("Run error = %T (%v), want *traceback.PanicError", err, err)
			}
			if !pdHasFrameContaining(err, "pdOnMountPanicHelper") {
				t.Errorf("frames = %v, want pdOnMountPanicHelper", pdFrameNames(err))
			}
			for _, want := range []string{"Panic traceback", "index out of range", "pdOnMountPanicHelper"} {
				if rendered := pdTracebackText(err); !strings.Contains(rendered, want) {
					t.Errorf("traceback output missing %q:\n%s", want, rendered)
				}
			}
			out := buf.String()
			for _, want := range []string{"Panic traceback", "index out of range", "pdOnMountPanicHelper"} {
				if !strings.Contains(out, want) {
					t.Errorf("printed error output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

type pdPilotKeyPanicApp struct {
	App
}

func (a *pdPilotKeyPanicApp) Compose() []any { return nil }

func (a *pdPilotKeyPanicApp) OnKey(event *Key) {
	if event != nil && event.Key == "a" {
		pdKeyPanicHelper()
	}
}

// TestAutoPilotKeyPanicRendersTraceback drives a key press through an
// autoPilot. The widget handler panics while Pilot is waiting on the screen
// pump, so Pilot must stop waiting once the app pump closes.
func TestAutoPilotKeyPanicRendersTraceback(t *testing.T) {
	app := &pdPilotKeyPanicApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := pdRunAppWithTimeout(t, func() error {
		return app.Run(
			WithRunHeadless(true),
			WithRunSize(100, 30),
			WithRunAutoPilot(func(p *Pilot) error { return p.Press("a") }),
		)
	})
	if err == nil {
		t.Fatal("Run returned nil, want the key handler panic")
	}
	var panicErr *richtraceback.PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Run error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !pdHasFrameContaining(err, "pdKeyPanicHelper") {
		t.Errorf("frames = %v, want pdKeyPanicHelper", pdFrameNames(err))
	}
	for _, want := range []string{"Panic traceback", "key-boom", "pdKeyPanicHelper"} {
		if rendered := pdTracebackText(err); !strings.Contains(rendered, want) {
			t.Errorf("traceback output missing %q:\n%s", want, rendered)
		}
	}
	if out := buf.String(); !strings.Contains(out, "Panic traceback") || !strings.Contains(out, "key-boom") || !strings.Contains(out, "pdKeyPanicHelper") {
		t.Errorf("printed error output missing traceback details:\n%s", out)
	}
}

func pdAwaitPanicHelper() {
	panic("await-boom")
}

func TestAwaitCompletePanicReturnsPanicError(t *testing.T) {
	value, err := awaitCompleteAwait(func() { pdAwaitPanicHelper() })
	if err == nil {
		t.Fatal("awaitCompleteAwait returned nil error for a panicking awaitable")
	}
	if value != nil {
		t.Errorf("awaitCompleteAwait value = %v, want nil", value)
	}
	var panicErr *richtraceback.PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("awaitCompleteAwait error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !pdHasFrameContaining(err, "pdAwaitPanicHelper") {
		t.Errorf("frames = %v, want pdAwaitPanicHelper", pdFrameNames(err))
	}
}

func TestPanicInCallbackMessageRendersTraceback(t *testing.T) {
	app := &pdCallbackPanicApp{}
	app.Init(app)
	buf := pdCaptureErrorConsole(&app.App)

	err := app.RunTest(func(pilot *Pilot) error {
		select {
		case <-app.exceptionEvent:
		case <-time.After(2 * time.Second):
		}
		return nil
	})
	if err == nil {
		t.Fatal("RunTest returned nil, want the callback panic")
	}
	if _, ok := errors.AsType[*richtraceback.PanicError](err); !ok {
		t.Fatalf("RunTest error = %T (%v), want *traceback.PanicError", err, err)
	}
	if !pdHasFrameContaining(err, "pdCallbackPanicHelper") {
		t.Errorf("frames = %v, want pdCallbackPanicHelper", pdFrameNames(err))
	}
	rendered := pdTracebackText(err)
	for _, want := range []string{"Panic traceback", "callback-boom", "pdCallbackPanicHelper"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("traceback output missing %q:\n%s", want, rendered)
		}
	}
	if out := buf.String(); !strings.Contains(out, "Panic traceback") || !strings.Contains(out, "callback-boom") || !strings.Contains(out, "pdCallbackPanicHelper") {
		t.Errorf("printed error output missing traceback details:\n%s", out)
	}
}

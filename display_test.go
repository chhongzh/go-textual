package textual

import (
	"strings"
	"sync"
	"testing"

	richcore "github.com/chhongzh/go-rich/core"
	txansi "github.com/chhongzh/go-textualize/ansi"
)

// displayCaptureDriver is a non-headless driver that records everything the
// app writes to the terminal.
type displayCaptureDriver struct {
	*BaseDriver

	mu      sync.Mutex
	out     strings.Builder
	flush   int
	stopped int
}

func (d *displayCaptureDriver) Write(data string) {
	d.mu.Lock()
	d.out.WriteString(data)
	d.mu.Unlock()
}

func (d *displayCaptureDriver) Flush() {
	d.mu.Lock()
	d.flush++
	d.mu.Unlock()
}

func (d *displayCaptureDriver) StopApplicationMode() {
	d.mu.Lock()
	d.stopped++
	d.mu.Unlock()
}

func (d *displayCaptureDriver) String() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.out.String()
}

type displayTestApp struct {
	App
}

func (a *displayTestApp) Compose() []any {
	return []any{NewStatic("hello display", WithID("display-hello"))}
}

func TestDisplayWritesCompositorUpdateToDriver(t *testing.T) {
	app := &displayTestApp{}
	app.Init(app, WithAppDriverClass(func(application *App, options ...DriverOption) DriverInterface {
		return &displayCaptureDriver{BaseDriver: NewDriver(application, options...)}
	}))
	err := app.Run(
		WithRunSize(40, 10),
		WithRunAutoPilot(func(pilot *Pilot) error {
			if err := pilot.Pause(0.25); err != nil {
				return err
			}
			return pilot.Exit(nil)
		}),
	)
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	driver, ok := app.driver.(*displayCaptureDriver)
	if !ok {
		t.Fatalf("driver = %T, want *displayCaptureDriver", app.driver)
	}
	out := driver.String()
	if !strings.Contains(out, "hello display") {
		t.Fatalf("terminal output did not contain the rendered screen:\n%q", out)
	}
	if driver.stopped == 0 {
		t.Errorf("driver.StopApplicationMode was never called on shutdown")
	}
	if driver.flush == 0 {
		t.Errorf("driver.Flush was never called")
	}
}

func TestDisplayIgnoresHeadlessDriverAndBatches(t *testing.T) {
	app := &displayTestApp{}
	app.Init(app)
	capture := &displayCaptureDriver{BaseDriver: NewDriver(&app.App)}
	app.mu.Lock()
	app.driver = capture
	app.mu.Unlock()

	// Not running: nothing should be written.
	app.Display(nil, &LayoutUpdate{})
	if got := capture.String(); got != "" {
		t.Fatalf("Display wrote %q while the app was not running", got)
	}

	// Running but batch count > 0: nothing should be written.
	app.SetRunning(true)
	app.BeginBatch()
	app.Display(nil, &LayoutUpdate{})
	app.EndBatch()
	if got := capture.String(); got != "" {
		t.Fatalf("Display wrote %q during a batch", got)
	}

	// A non-compositor renderable is rendered through the console.
	app.Display(nil, richcore.NewText("renderable text"))
	if got := capture.String(); !strings.Contains(got, "renderable text") {
		t.Fatalf("Display did not render a plain renderable: %q", got)
	}
}

func TestAppSplitChunks(t *testing.T) {
	if got := appSplitChunks("abc", 8); len(got) != 1 || got[0] != "abc" {
		t.Fatalf("appSplitChunks short = %v", got)
	}
	chunks := appSplitChunks("abcdefg", 3)
	if got := strings.Join(chunks, ""); got != "abcdefg" {
		t.Fatalf("appSplitChunks join = %q", got)
	}
	if len(chunks) != 3 || chunks[0] != "abc" || chunks[1] != "def" || chunks[2] != "g" {
		t.Fatalf("appSplitChunks = %v", chunks)
	}
}

func TestSynchronizedOutputWritesSyncMarkers(t *testing.T) {
	app := &displayTestApp{}
	app.Init(app)
	capture := &displayCaptureDriver{BaseDriver: NewDriver(&app.App)}
	app.mu.Lock()
	app.driver = capture
	app.mu.Unlock()
	app.SetRunning(true)
	app.syncAvailable.Store(true)
	app.Display(nil, &LayoutUpdate{})
	out := capture.String()
	if !strings.Contains(out, txansi.SyncStart) || !strings.Contains(out, txansi.SyncEnd) {
		t.Fatalf("Display did not write sync markers: %q", out)
	}
}

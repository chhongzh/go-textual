package textual

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// scrollBarSegmentStyleRepr returns the Python-style repr of a segment's style
// ("" for nil), for comparison against the Python oracle.
func scrollBarSegmentStyleRepr(segment richcore.Segment) string {
	if segment.Style == nil {
		return ""
	}
	return segment.Style.Repr()
}

// scrollBarNormalizeOracleSegments converts nil slices to empty slices so that
// JSON round-trips compare equal to Go's empty slices.
func scrollBarNormalizeOracleSegments(segments []scrollBarOracleSegment) []scrollBarOracleSegment {
	if segments == nil {
		return []scrollBarOracleSegment{}
	}
	return segments
}

// scrollbarTestApp is a minimal App used by ScrollBar tests. It embeds DOMNode
// (so it satisfies AppHost) and records mouse capture, realtime animation and
// smooth scrolling calls.
type scrollbarTestApp struct {
	DOMNode

	mu               sync.Mutex
	captured         any
	captureCalls     []any
	realtimeBegin    int
	realtimeComplete int
	smooth           bool
	handled          []error
}

func newScrollbarTestApp() *scrollbarTestApp {
	app := &scrollbarTestApp{}
	app.Init(app, nil)
	app.SetDOMRoot(true)
	return app
}

func (a *scrollbarTestApp) IsRunning() bool           { return true }
func (a *scrollbarTestApp) IsClosing() bool           { return false }
func (a *scrollbarTestApp) IsClosed() bool            { return false }
func (a *scrollbarTestApp) IsExit() bool              { return false }
func (a *scrollbarTestApp) Features() map[string]bool { return nil }
func (a *scrollbarTestApp) HandleException(err error) {
	a.mu.Lock()
	a.handled = append(a.handled, err)
	a.mu.Unlock()
}
func (a *scrollbarTestApp) Screen() any { return nil }

func (a *scrollbarTestApp) CaptureMouse(widget any) {
	a.mu.Lock()
	a.captured = widget
	a.captureCalls = append(a.captureCalls, widget)
	a.mu.Unlock()
}

func (a *scrollbarTestApp) MouseCaptured() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.captured
}

func (a *scrollbarTestApp) RealtimeAnimationBegin() {
	a.mu.Lock()
	a.realtimeBegin++
	a.mu.Unlock()
}

func (a *scrollbarTestApp) RealtimeAnimationComplete() {
	a.mu.Lock()
	a.realtimeComplete++
	a.mu.Unlock()
}

func (a *scrollbarTestApp) SupportsSmoothScrolling() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.smooth
}

func (a *scrollbarTestApp) setSmooth(value bool) {
	a.mu.Lock()
	a.smooth = value
	a.mu.Unlock()
}

func (a *scrollbarTestApp) capturedWidget() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.captured
}

// scrollbarTestParent is a parent Widget recording anchor calls made by the
// scrollbar.
type scrollbarTestParent struct {
	Widget
	mu            sync.Mutex
	releaseAnchor int
	checkAnchor   int
}

func newScrollbarTestParent() *scrollbarTestParent {
	parent := &scrollbarTestParent{}
	parent.Init(parent, WithName("parent"))
	return parent
}

func (p *scrollbarTestParent) ReleaseAnchor() {
	p.mu.Lock()
	p.releaseAnchor++
	p.mu.Unlock()
}

func (p *scrollbarTestParent) CheckAnchor() {
	p.mu.Lock()
	p.checkAnchor++
	p.mu.Unlock()
}

func (p *scrollbarTestParent) anchorCalls() (release, check int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.releaseAnchor, p.checkAnchor
}

// scrollbarTestScreen is recognised as a Screen by DOMNode.Screen.
type scrollbarTestScreen struct {
	Widget
}

func newScrollbarTestScreen() *scrollbarTestScreen {
	screen := &scrollbarTestScreen{}
	screen.Init(screen, WithName("screen"))
	return screen
}

func (s *scrollbarTestScreen) IsScreen() bool { return true }

// scrollbarDrainMessages removes and returns all messages queued on the
// scrollbar's message pump.
func scrollbarDrainMessages(sb *ScrollBar) []MessageItem {
	var messages []MessageItem
	for {
		item, ok := sb.queue.tryGet()
		if !ok {
			break
		}
		if item.closeSentinel {
			continue
		}
		messages = append(messages, item.message)
	}
	return messages
}

// scrollbarAttach creates an app -> parent -> scrollbar hierarchy and returns
// the three objects.
func scrollbarAttach(t *testing.T, options ...ScrollBarOption) (*scrollbarTestApp, *scrollbarTestParent, *ScrollBar) {
	t.Helper()
	app := newScrollbarTestApp()
	parent := newScrollbarTestParent()
	if err := app.AddChild(parent); err != nil {
		t.Fatalf("app.AddChild(parent): %v", err)
	}
	sb := NewScrollBar(options...)
	if err := parent.AddChild(sb); err != nil {
		t.Fatalf("parent.AddChild(scrollbar): %v", err)
	}
	return app, parent, sb
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

func TestScrollBarMessages(t *testing.T) {
	tests := []struct {
		name    string
		message MessageItem
		bubble  bool
		verbose bool
		handler string
	}{
		{"ScrollMessage", NewScrollMessage(), false, false, "on_scroll_message"},
		{"ScrollUp", NewScrollUp(), true, true, "on_scroll_up"},
		{"ScrollDown", NewScrollDown(), true, true, "on_scroll_down"},
		{"ScrollLeft", NewScrollLeft(), true, true, "on_scroll_left"},
		{"ScrollRight", NewScrollRight(), true, true, "on_scroll_right"},
		{"ScrollTo", NewScrollTo(nil, nil), true, true, "on_scroll_to"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.message.Bubble(); got != test.bubble {
				t.Errorf("Bubble() = %v, want %v", got, test.bubble)
			}
			if got := test.message.Verbose(); got != test.verbose {
				t.Errorf("Verbose() = %v, want %v", got, test.verbose)
			}
			if got := test.message.HandlerName(); got != test.handler {
				t.Errorf("HandlerName() = %q, want %q", got, test.handler)
			}
			// Struct literals must resolve the same metadata.
			var literal MessageItem
			switch test.name {
			case "ScrollMessage":
				literal = &ScrollMessage{}
			case "ScrollUp":
				literal = &ScrollUp{}
			case "ScrollDown":
				literal = &ScrollDown{}
			case "ScrollLeft":
				literal = &ScrollLeft{}
			case "ScrollRight":
				literal = &ScrollRight{}
			case "ScrollTo":
				literal = &ScrollTo{}
			}
			InitMessage(literal)
			if got := literal.Bubble(); got != test.bubble {
				t.Errorf("literal Bubble() = %v, want %v", got, test.bubble)
			}
			if got := literal.Verbose(); got != test.verbose {
				t.Errorf("literal Verbose() = %v, want %v", got, test.verbose)
			}
			if got := literal.HandlerName(); got != test.handler {
				t.Errorf("literal HandlerName() = %q, want %q", got, test.handler)
			}
		})
	}
}

func TestScrollToMessage(t *testing.T) {
	defaults := NewScrollTo(nil, nil)
	if defaults.X != nil || defaults.Y != nil || !defaults.Animate {
		t.Fatalf("NewScrollTo defaults = (%v, %v, %v)", defaults.X, defaults.Y, defaults.Animate)
	}
	if got := defaults.String(); got != "ScrollTo()" {
		t.Errorf("ScrollTo() repr = %q", got)
	}

	x, y := 1.0, 2.5
	message := NewScrollTo(&x, &y, false)
	if message.X == nil || *message.X != 1.0 || message.Y == nil || *message.Y != 2.5 || message.Animate {
		t.Fatalf("NewScrollTo fields unexpected: %+v", message)
	}
	if got := message.String(); got != "ScrollTo(x=1.0, y=2.5, animate=False)" {
		t.Errorf("ScrollTo repr = %q", got)
	}
	animated := NewScrollTo(&x, nil, true)
	if got := animated.String(); got != "ScrollTo(x=1.0)" {
		t.Errorf("animated ScrollTo repr = %q", got)
	}
	if got := NewScrollUp().String(); got != "ScrollUp()" {
		t.Errorf("ScrollUp repr = %q", got)
	}
	if got := NewScrollMessage().String(); got != "ScrollMessage()" {
		t.Errorf("ScrollMessage repr = %q", got)
	}
	if got := NewScrollDown().String(); got != "ScrollDown()" {
		t.Errorf("ScrollDown repr = %q", got)
	}
	if got := NewScrollLeft().String(); got != "ScrollLeft()" {
		t.Errorf("ScrollLeft repr = %q", got)
	}
	if got := NewScrollRight().String(); got != "ScrollRight()" {
		t.Errorf("ScrollRight repr = %q", got)
	}
}

// ---------------------------------------------------------------------------
// ScrollBarRender
// ---------------------------------------------------------------------------

type scrollBarOracleCase struct {
	Size        int     `json:"size"`
	VirtualSize float64 `json:"virtual_size"`
	WindowSize  float64 `json:"window_size"`
	Position    float64 `json:"position"`
	Thickness   int     `json:"thickness"`
	Vertical    bool    `json:"vertical"`
}

type scrollBarOracleSegment struct {
	Text  string `json:"text"`
	Style string `json:"style"`
}

type scrollBarOracleResult struct {
	NewLines bool                     `json:"new_lines"`
	Segments []scrollBarOracleSegment `json:"segments"`
}

func scrollBarOptionsFromOracleCase(testCase scrollBarOracleCase) []ScrollBarBarOption {
	return []ScrollBarBarOption{
		WithScrollBarBarSize(testCase.Size),
		WithScrollBarBarVirtualSize(testCase.VirtualSize),
		WithScrollBarBarWindowSize(testCase.WindowSize),
		WithScrollBarBarPosition(testCase.Position),
		WithScrollBarBarThickness(testCase.Thickness),
		WithScrollBarBarVertical(testCase.Vertical),
	}
}

func TestScrollBarRenderBarOracle(t *testing.T) {
	cases := []scrollBarOracleCase{
		{Size: 5, VirtualSize: 50, WindowSize: 20, Position: 0, Thickness: 1, Vertical: true},
		{Size: 5, VirtualSize: 50, WindowSize: 20, Position: 15, Thickness: 1, Vertical: true},
		{Size: 5, VirtualSize: 50, WindowSize: 20, Position: 30, Thickness: 1, Vertical: true},
		{Size: 5, VirtualSize: 50, WindowSize: 20, Position: 0, Thickness: 1, Vertical: false},
		{Size: 5, VirtualSize: 50, WindowSize: 20, Position: 15, Thickness: 2, Vertical: false},
		{Size: 10, VirtualSize: 100, WindowSize: 10, Position: 45, Thickness: 2, Vertical: true},
		{Size: 10, VirtualSize: 100, WindowSize: 10, Position: 90, Thickness: 2, Vertical: true},
		{Size: 10, VirtualSize: 10, WindowSize: 5, Position: 3, Thickness: 1, Vertical: true},
		{Size: 10, VirtualSize: 50, WindowSize: 0, Position: 0, Thickness: 1, Vertical: true},
		{Size: 0, VirtualSize: 50, WindowSize: 20, Position: 0, Thickness: 1, Vertical: true},
		{Size: 8, VirtualSize: 100, WindowSize: 1, Position: 0, Thickness: 1, Vertical: true},
		{Size: 8, VirtualSize: 100, WindowSize: 1, Position: 99, Thickness: 1, Vertical: true},
		{Size: 4, VirtualSize: 30, WindowSize: 10, Position: 5, Thickness: 3, Vertical: false},
		{Size: 7, VirtualSize: 30, WindowSize: 10, Position: 20, Thickness: 2, Vertical: true},
		{Size: 12, VirtualSize: 100, WindowSize: 25, Position: 40, Thickness: 1, Vertical: true},
		{Size: 12, VirtualSize: 100, WindowSize: 25, Position: 75, Thickness: 1, Vertical: false},
	}

	script := `
import json, sys
from textual.scrollbar import ScrollBarRender
cases = json.load(sys.stdin)
out = []
for case in cases:
    rendered = ScrollBarRender.render_bar(**case)
    out.append({
        "new_lines": rendered.new_lines,
        "segments": [
            {"text": segment.text, "style": repr(segment.style) if segment.style is not None else ""}
            for segment in rendered.segments
        ],
    })
json.dump(out, sys.stdout)
`
	want := oracleCall[[]scrollBarOracleResult](t, script, cases)
	if len(want) != len(cases) {
		t.Fatalf("oracle returned %d results for %d cases", len(want), len(cases))
	}

	for index, testCase := range cases {
		got := ScrollBarRenderBar(scrollBarOptionsFromOracleCase(testCase)...)
		expected := want[index]
		if got.NewLines != expected.NewLines {
			t.Errorf("case %d (%+v): NewLines = %v, want %v", index, testCase, got.NewLines, expected.NewLines)
		}
		expectedSegments := scrollBarNormalizeOracleSegments(expected.Segments)
		if len(got.Segments) != len(expectedSegments) {
			t.Errorf("case %d (%+v): got %d segments, want %d", index, testCase, len(got.Segments), len(expectedSegments))
			continue
		}
		for segIndex := range expectedSegments {
			segment := got.Segments[segIndex]
			if segment.Text != expectedSegments[segIndex].Text {
				t.Errorf("case %d segment %d: Text = %q, want %q", index, segIndex, segment.Text, expectedSegments[segIndex].Text)
			}
			if styleRepr := scrollBarSegmentStyleRepr(segment); styleRepr != expectedSegments[segIndex].Style {
				t.Errorf("case %d segment %d: Style = %s, want %s", index, segIndex, styleRepr, expectedSegments[segIndex].Style)
			}
		}
	}
}

func TestScrollBarRenderBarSnapshots(t *testing.T) {
	const (
		barStyle   = "Style(color=Color('bright_magenta', ColorType.STANDARD, number=13), reverse=True, meta={'@mouse.down': 'grab'})"
		lowerStyle = "Style(bgcolor=Color('#555555', ColorType.TRUECOLOR, triplet=ColorTriplet(red=85, green=85, blue=85)), meta={'@mouse.down': 'scroll_down'})"
		plainBack  = "Style(bgcolor=Color('#555555', ColorType.TRUECOLOR, triplet=ColorTriplet(red=85, green=85, blue=85)))"
	)

	t.Run("defaults", func(t *testing.T) {
		// Defaults: size=25, virtual_size=50, window_size=20, position=0.
		// thumb_size = 10 -> 10 bar cells followed by 15 background cells.
		bar := ScrollBarRenderBar()
		if !bar.NewLines {
			t.Fatalf("vertical bar should have NewLines=true")
		}
		if len(bar.Segments) != 25 {
			t.Fatalf("default bar has %d segments, want 25", len(bar.Segments))
		}
		for index, segment := range bar.Segments {
			if segment.Text != " " {
				t.Errorf("segment %d text = %q, want single space", index, segment.Text)
			}
			wantStyle := lowerStyle
			if index < 10 {
				wantStyle = barStyle
			}
			if got := scrollBarSegmentStyleRepr(segment); got != wantStyle {
				t.Errorf("segment %d style = %s, want %s", index, got, wantStyle)
			}
		}
	})

	t.Run("virtual equals size falls back to plain track", func(t *testing.T) {
		bar := ScrollBarRenderBar(
			WithScrollBarBarSize(4),
			WithScrollBarBarVirtualSize(4),
			WithScrollBarBarWindowSize(2),
			WithScrollBarBarPosition(1),
		)
		if !bar.NewLines || len(bar.Segments) != 4 {
			t.Fatalf("unexpected bar: newLines=%v len=%d", bar.NewLines, len(bar.Segments))
		}
		for index, segment := range bar.Segments {
			if segment.Text != " " || scrollBarSegmentStyleRepr(segment) != plainBack {
				t.Errorf("segment %d = (%q, %s), want plain background", index, segment.Text, scrollBarSegmentStyleRepr(segment))
			}
		}
	})

	t.Run("vertical thickness duplicates blank text", func(t *testing.T) {
		bar := ScrollBarRenderBar(
			WithScrollBarBarSize(3),
			WithScrollBarBarVirtualSize(30),
			WithScrollBarBarWindowSize(10),
			WithScrollBarBarPosition(0),
			WithScrollBarBarThickness(2),
		)
		if len(bar.Segments) != 3 {
			t.Fatalf("len = %d, want 3", len(bar.Segments))
		}
		for index, segment := range bar.Segments {
			if segment.Text != "  " {
				t.Errorf("segment %d text = %q, want two spaces", index, segment.Text)
			}
		}
	})

	t.Run("horizontal repeats lines", func(t *testing.T) {
		bar := ScrollBarRenderBar(
			WithScrollBarBarSize(2),
			WithScrollBarBarVirtualSize(10),
			WithScrollBarBarWindowSize(5),
			WithScrollBarBarPosition(0),
			WithScrollBarBarThickness(3),
			WithScrollBarBarVertical(false),
		)
		if bar.NewLines {
			t.Fatalf("horizontal bar should have NewLines=false")
		}
		if len(bar.Segments) != 3*(2+1) {
			t.Fatalf("len = %d, want 9", len(bar.Segments))
		}
		for line := 0; line < 3; line++ {
			base := line * 3
			for index := 0; index < 2; index++ {
				segment := bar.Segments[base+index]
				if segment.Text != " " {
					t.Errorf("line %d segment %d text = %q", line, index, segment.Text)
				}
				wantStyle := lowerStyle
				if index == 0 {
					wantStyle = barStyle
				}
				if got := scrollBarSegmentStyleRepr(segment); got != wantStyle {
					t.Errorf("line %d segment %d style = %s, want %s", line, index, got, wantStyle)
				}
			}
			last := bar.Segments[base+2]
			if last.Text != "\n" || last.Style != nil {
				t.Errorf("line %d terminator = (%q, %v), want newline without style", line, last.Text, last.Style)
			}
		}
	})

	t.Run("zero size yields empty segments", func(t *testing.T) {
		bar := ScrollBarRenderBar(WithScrollBarBarSize(0))
		if len(bar.Segments) != 0 || !bar.NewLines {
			t.Fatalf("zero size bar: len=%d newLines=%v", len(bar.Segments), bar.NewLines)
		}
	})

	t.Run("negative size follows Python slice semantics", func(t *testing.T) {
		// Python builds [upper] * -3 == [] then assigns a bar slice, yielding a
		// single bar segment even for a negative size.
		bar := ScrollBarRenderBar(WithScrollBarBarSize(-3))
		if !bar.NewLines || len(bar.Segments) != 1 {
			t.Fatalf("negative size bar: len=%d newLines=%v, want 1/true", len(bar.Segments), bar.NewLines)
		}
		segment := bar.Segments[0]
		if segment.Text != " " || scrollBarSegmentStyleRepr(segment) != barStyle {
			t.Fatalf("negative size segment = (%q, %s)", segment.Text, scrollBarSegmentStyleRepr(segment))
		}
	})
}

func TestScrollBarRenderBarOptions(t *testing.T) {
	config := DefaultScrollBarBarConfig()
	if config.Size != 25 || config.VirtualSize != 50 || config.WindowSize != 20 ||
		config.Position != 0 || config.Thickness != 1 || !config.Vertical {
		t.Fatalf("unexpected default config: %+v", config)
	}
	if config.BackColor.Name != "#555555" || config.BarColor.Name != "bright_magenta" {
		t.Fatalf("unexpected default colors: %q %q", config.BackColor.Name, config.BarColor.Name)
	}

	back, _ := richcolor.ParseColor("#123456")
	bar, _ := richcolor.ParseColor("#abcdef")
	config = DefaultScrollBarBarConfig()
	for _, option := range []ScrollBarBarOption{
		WithScrollBarBarSize(11),
		WithScrollBarBarVirtualSize(12),
		WithScrollBarBarWindowSize(13),
		WithScrollBarBarPosition(14),
		WithScrollBarBarThickness(15),
		WithScrollBarBarVertical(false),
		WithScrollBarBarBackColor(back),
		WithScrollBarBarBarColor(bar),
		nil,
	} {
		if option != nil {
			option(&config)
		}
	}
	if config.Size != 11 || config.VirtualSize != 12 || config.WindowSize != 13 ||
		config.Position != 14 || config.Thickness != 15 || config.Vertical ||
		config.BackColor.Name != "#123456" || config.BarColor.Name != "#abcdef" {
		t.Fatalf("options not applied: %+v", config)
	}

	// The instance method is the classmethod: it ignores instance fields.
	renderer := &ScrollBarRender{VirtualSize: 999, WindowSize: 999, Position: 999, Thickness: 9, Vertical: false}
	barSegments := renderer.RenderBar(WithScrollBarBarSize(4), WithScrollBarBarVirtualSize(50), WithScrollBarBarWindowSize(20), WithScrollBarBarPosition(0))
	if len(barSegments.Segments) != 4 || !barSegments.NewLines {
		t.Fatalf("RenderBar classmethod semantics: len=%d newLines=%v", len(barSegments.Segments), barSegments.NewLines)
	}
}

func TestScrollBarRenderDefaultsAndOptions(t *testing.T) {
	render := NewScrollBarRender()
	if render.VirtualSize != 100 || render.WindowSize != 0 || render.Position != 0 ||
		render.Thickness != 1 || !render.Vertical || render.Style != "bright_magenta on #555555" {
		t.Fatalf("unexpected defaults: %+v", render)
	}
	render = NewScrollBarRender(
		WithScrollBarRenderVirtualSize(10),
		WithScrollBarRenderWindowSize(5),
		WithScrollBarRenderPosition(2.5),
		WithScrollBarRenderThickness(3),
		WithScrollBarRenderVertical(false),
		WithScrollBarRenderStyle("red on blue"),
		nil,
	)
	if render.VirtualSize != 10 || render.WindowSize != 5 || render.Position != 2.5 ||
		render.Thickness != 3 || render.Vertical || render.Style != "red on blue" {
		t.Fatalf("options not applied: %+v", render)
	}
}

func TestScrollBarRenderConsoleOracle(t *testing.T) {
	renders := []struct {
		VirtualSize int     `json:"virtual_size"`
		WindowSize  int     `json:"window_size"`
		Position    float64 `json:"position"`
		Thickness   int     `json:"thickness"`
		Vertical    bool    `json:"vertical"`
		Style       string  `json:"style"`
	}{
		{VirtualSize: 50, WindowSize: 20, Position: 0, Thickness: 1, Vertical: true, Style: "bright_magenta on #555555"},
		{VirtualSize: 50, WindowSize: 20, Position: 15, Thickness: 2, Vertical: true, Style: "bright_magenta on #555555"},
		{VirtualSize: 50, WindowSize: 20, Position: 0, Thickness: 1, Vertical: false, Style: "bright_magenta on #555555"},
		{VirtualSize: 50, WindowSize: 20, Position: 0, Thickness: 2, Vertical: false, Style: "bright_magenta on #555555"},
		{VirtualSize: 50, WindowSize: 20, Position: 5, Thickness: 1, Vertical: true, Style: "red on blue"},
		{VirtualSize: 50, WindowSize: 0, Position: 0, Thickness: 1, Vertical: true, Style: "bright_magenta on #555555"},
	}
	input := map[string]any{"width": 4, "height": 3, "renders": renders}
	script := `
import json, sys
from rich.console import Console
from textual.scrollbar import ScrollBarRender
data = json.load(sys.stdin)
console = Console(width=data["width"], height=data["height"], color_system="truecolor", force_terminal=True, legacy_windows=False)
options = console.options
out = []
for render in data["renders"]:
    renderable = ScrollBarRender(**render)
    bar = list(renderable.__rich_console__(console, options))[0]
    segments = list(bar.__rich_console__(console, options))
    out.append({"segments": [{"text": s.text, "style": repr(s.style) if s.style is not None else ""} for s in segments]})
json.dump(out, sys.stdout)
`
	want := oracleCall[[]struct {
		Segments []scrollBarOracleSegment `json:"segments"`
	}](t, script, input)

	console := richconsole.NewConsole(richconsole.WithWidth(4), richconsole.WithHeight(3), richconsole.WithColorSystem("truecolor"), richconsole.WithLegacyWindows(false))
	options := console.Options()
	for index, spec := range renders {
		renderable := NewScrollBarRender(
			WithScrollBarRenderVirtualSize(spec.VirtualSize),
			WithScrollBarRenderWindowSize(spec.WindowSize),
			WithScrollBarRenderPosition(spec.Position),
			WithScrollBarRenderThickness(spec.Thickness),
			WithScrollBarRenderVertical(spec.Vertical),
			WithScrollBarRenderStyle(spec.Style),
		)
		got := renderable.Render(console, options)
		expected := scrollBarNormalizeOracleSegments(want[index].Segments)
		if len(got) != len(expected) {
			t.Errorf("render %d: got %d segments, want %d", index, len(got), len(expected))
			continue
		}
		for segIndex := range expected {
			if got[segIndex].Text != expected[segIndex].Text {
				t.Errorf("render %d segment %d: Text = %q, want %q", index, segIndex, got[segIndex].Text, expected[segIndex].Text)
			}
			if styleRepr := scrollBarSegmentStyleRepr(got[segIndex]); styleRepr != expected[segIndex].Style {
				t.Errorf("render %d segment %d: Style = %s, want %s", index, segIndex, styleRepr, expected[segIndex].Style)
			}
		}
	}
}

func TestScrollBarRenderConsoleSnapshots(t *testing.T) {
	console := richconsole.NewConsole(richconsole.WithWidth(4), richconsole.WithHeight(3), richconsole.WithColorSystem("truecolor"), richconsole.WithLegacyWindows(false))
	options := console.Options()
	renderable := NewScrollBarRender(WithScrollBarRenderVirtualSize(50), WithScrollBarRenderWindowSize(20))
	segments := renderable.Render(console, options)
	// Vertical bar: size=height=3, thickness=width=4.
	if len(segments) != 6 {
		t.Fatalf("len = %d, want 6", len(segments))
	}
	if segments[0].Text != "    " || segments[1].Text != "\n" ||
		segments[2].Text != "▆▆▆▆" || segments[3].Text != "\n" ||
		segments[4].Text != "    " || segments[5].Text != "\n" {
		t.Fatalf("unexpected vertical rendering: %q", []string{
			segments[0].Text, segments[1].Text, segments[2].Text,
			segments[3].Text, segments[4].Text, segments[5].Text,
		})
	}

	// Options height overrides console height; max_width overrides thickness.
	height := 2
	customOptions := options
	customOptions.Height = &height
	customOptions.MaxWidth = 2
	segments = renderable.Render(console, customOptions)
	if len(segments) != 4 {
		t.Fatalf("custom options len = %d, want 4", len(segments))
	}
	if segments[0].Text != "  " || segments[2].Text != "  " {
		t.Fatalf("custom options thickness = %q", segments[0].Text)
	}

	// Horizontal bar uses max_width as size and height as thickness.
	horizontal := NewScrollBarRender(WithScrollBarRenderVirtualSize(50), WithScrollBarRenderWindowSize(20), WithScrollBarRenderVertical(false))
	segments = horizontal.Render(console, options)
	// size=4, thickness=3 -> 3 lines of 4 cells + newline.
	if len(segments) != 3*(4+1) {
		t.Fatalf("horizontal len = %d, want 15", len(segments))
	}
	if segments[0].Text != " " || segments[4].Text != "\n" {
		t.Fatalf("horizontal first line unexpected: %q %q", segments[0].Text, segments[4].Text)
	}
}

func TestScrollBarRenderNilConsole(t *testing.T) {
	renderable := &ScrollBarRender{Vertical: true, VirtualSize: 50, WindowSize: 20}
	segments := renderable.Render(nil, richgeometry.ConsoleOptions{})
	// Without a console the size is 0 -> empty vertical bar.
	if len(segments) != 0 {
		t.Fatalf("nil console segments = %d, want 0", len(segments))
	}
	// A nil renderer returns nil.
	var nilRender *ScrollBarRender
	if got := nilRender.Render(nil, richgeometry.ConsoleOptions{}); got != nil {
		t.Fatalf("nil renderer returned %v", got)
	}
}

// ---------------------------------------------------------------------------
// ScrollBar construction, reactives and rendering
// ---------------------------------------------------------------------------

func TestScrollBarConstruction(t *testing.T) {
	sb := NewScrollBar(WithScrollBarName("vertical"), WithScrollBarThickness(2))
	if !sb.Vertical || sb.Thickness != 2 {
		t.Fatalf("vertical/thickness = %v/%d", sb.Vertical, sb.Thickness)
	}
	if !sb.HasName() || sb.Name() != "vertical" {
		t.Fatalf("name = %q (has=%v)", sb.Name(), sb.HasName())
	}
	if !sb.HasClass(ScrollBarDefaultClasses) {
		t.Fatalf("classes = %v, want %s", sb.Classes(), ScrollBarDefaultClasses)
	}
	if sb.WindowVirtualSize() != 100 || sb.WindowSize() != 0 || sb.Position() != 0 {
		t.Fatalf("reactive defaults = %d, %d, %v", sb.WindowVirtualSize(), sb.WindowSize(), sb.Position())
	}
	if sb.MouseOver() || sb.Grabbed() != nil || sb.IsGrabbed() {
		t.Fatalf("mouse defaults unexpected")
	}
	// Python sets ScrollBar.auto_links to False via set_reactive.
	if sb.AutoLinks() {
		t.Fatalf("auto_links should default to false on scrollbars")
	}
	if sb.AllowSelect() {
		t.Fatalf("AllowSelect() should be false")
	}
	if got, want := sb.Repr(), "ScrollBar(name='vertical', classes='-textual-system', window_virtual_size=100, window_size=0, position=0, thickness=2)"; got != want {
		t.Fatalf("Repr() = %q, want %q", got, want)
	}
	if got := sb.String(); got != sb.Repr() {
		t.Fatalf("String() = %q", got)
	}

	// Defaults.
	plain := NewScrollBar()
	if !plain.Vertical || plain.Thickness != 1 {
		t.Fatalf("plain defaults: vertical=%v thickness=%d", plain.Vertical, plain.Thickness)
	}
	if got, want := plain.Repr(), "ScrollBar(classes='-textual-system', window_virtual_size=100, window_size=0, position=0)"; got != want {
		t.Fatalf("plain Repr() = %q, want %q", got, want)
	}

	// Horizontal constructors.
	horizontal := NewScrollBar(WithScrollBarVertical(false))
	if horizontal.Vertical {
		t.Fatalf("WithScrollBarVertical(false) did not set horizontal")
	}
	if NewVerticalScrollBar().Vertical != true {
		t.Fatalf("NewVerticalScrollBar should be vertical")
	}
	if NewHorizontalScrollBar().Vertical != false {
		t.Fatalf("NewHorizontalScrollBar should be horizontal")
	}
}

func TestScrollBarReactivesAndValidation(t *testing.T) {
	sb := NewScrollBar()
	if err := sb.SetWindowVirtualSize(250); err != nil {
		t.Fatalf("SetWindowVirtualSize: %v", err)
	}
	if sb.WindowVirtualSize() != 250 {
		t.Fatalf("WindowVirtualSize = %d", sb.WindowVirtualSize())
	}
	if err := sb.SetWindowSize(40); err != nil {
		t.Fatalf("SetWindowSize: %v", err)
	}
	if sb.WindowSize() != 40 {
		t.Fatalf("WindowSize = %d", sb.WindowSize())
	}
	// validate_position: granularity of 1/8 of a cell, truncating toward zero.
	positions := []struct {
		in   float64
		want float64
	}{
		{1.26, 1.25},
		{-0.3, -0.25},
		{0.5, 0.5},
		{2.0, 2.0},
		{0.13, 0.125},
		{0.124, 0},
	}
	for _, test := range positions {
		if err := sb.SetPosition(test.in); err != nil {
			t.Fatalf("SetPosition(%v): %v", test.in, err)
		}
		if got := sb.Position(); got != test.want {
			t.Errorf("SetPosition(%v) -> %v, want %v", test.in, got, test.want)
		}
	}
	if err := sb.SetMouseOver(true); err != nil {
		t.Fatalf("SetMouseOver: %v", err)
	}
	if !sb.MouseOver() {
		t.Fatalf("MouseOver should be true")
	}
	offset := txgeom.Offset{X: 7, Y: 9}
	if err := sb.SetGrabbed(&offset); err != nil {
		t.Fatalf("SetGrabbed: %v", err)
	}
	grabbed := sb.Grabbed()
	if grabbed == nil || *grabbed != offset {
		t.Fatalf("Grabbed = %v, want %v", grabbed, offset)
	}
	if !sb.IsGrabbed() {
		t.Fatalf("IsGrabbed should be true")
	}
	if err := sb.SetGrabbed(nil); err != nil || sb.IsGrabbed() {
		t.Fatalf("SetGrabbed(nil) failed: %v", err)
	}
	// Python's Offset is falsy at (0, 0), so IsGrabbed mirrors bool(grabbed).
	zeroOffset := txgeom.Offset{}
	if err := sb.SetGrabbed(&zeroOffset); err != nil {
		t.Fatalf("SetGrabbed(zero): %v", err)
	}
	if sb.IsGrabbed() {
		t.Errorf("IsGrabbed should be false for Offset(0, 0)")
	}
	_ = sb.SetGrabbed(nil)
	if err := sb.SetAutoLinks(true); err != nil {
		t.Fatalf("SetAutoLinks: %v", err)
	}
	if !sb.AutoLinks() {
		t.Fatalf("AutoLinks should be true after SetAutoLinks(true)")
	}

	// A zero-value scrollbar is safe to inspect.
	var zero ScrollBar
	if zero.WindowVirtualSize() != 100 || zero.WindowSize() != 0 || zero.Position() != 0 ||
		zero.MouseOver() || zero.Grabbed() != nil || zero.IsGrabbed() {
		t.Fatalf("zero-value accessors unexpected")
	}
}

func TestScrollBarRenderStylesAndBranches(t *testing.T) {
	app, parent, sb := scrollbarAttach(t, WithScrollBarName("vertical"))
	_ = app
	// Default styles: #555555 background, ansi bright magenta handle.
	renderable := sb.Render()
	render, ok := renderable.(*ScrollBarRender)
	if !ok {
		t.Fatalf("Render() = %T, want *ScrollBarRender", renderable)
	}
	if render.VirtualSize != 100 || render.WindowSize != 0 || render.Position != 0 ||
		render.Thickness != 1 || !render.Vertical {
		t.Fatalf("render config = %+v", render)
	}
	style, ok := render.Style.(richstyle.Style)
	if !ok {
		t.Fatalf("render style type = %T", render.Style)
	}
	const wantDefault = "Style(color=Color('color(13)', ColorType.STANDARD, number=13), bgcolor=Color('#555555', ColorType.TRUECOLOR, triplet=ColorTriplet(red=85, green=85, blue=85)))"
	if got := style.Repr(); got != wantDefault {
		t.Fatalf("default scrollbar style = %s\nwant %s", got, wantDefault)
	}

	// Explicit hex styles.
	if _, err := parent.SetStyles(`
		scrollbar-background: #111111;
		scrollbar-color: #ff0000;
		scrollbar-background-hover: #222222;
		scrollbar-color-hover: #00ff00;
		scrollbar-background-active: #333333;
		scrollbar-color-active: #0000ff;
	`); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	styleOf := func() richstyle.Style {
		r := sb.Render().(*ScrollBarRender)
		return r.Style.(richstyle.Style)
	}
	if got, want := styleOf().Repr(), "Style(color=Color('#ff0000', ColorType.TRUECOLOR, triplet=ColorTriplet(red=255, green=0, blue=0)), bgcolor=Color('#111111', ColorType.TRUECOLOR, triplet=ColorTriplet(red=17, green=17, blue=17)))"; got != want {
		t.Errorf("normal style = %s\nwant %s", got, want)
	}
	if err := sb.SetMouseOver(true); err != nil {
		t.Fatalf("SetMouseOver: %v", err)
	}
	if got, want := styleOf().Repr(), "Style(color=Color('#00ff00', ColorType.TRUECOLOR, triplet=ColorTriplet(red=0, green=255, blue=0)), bgcolor=Color('#222222', ColorType.TRUECOLOR, triplet=ColorTriplet(red=34, green=34, blue=34)))"; got != want {
		t.Errorf("hover style = %s\nwant %s", got, want)
	}
	offset := txgeom.Offset{X: 1, Y: 2}
	if err := sb.SetGrabbed(&offset); err != nil {
		t.Fatalf("SetGrabbed: %v", err)
	}
	if got, want := styleOf().Repr(), "Style(color=Color('#0000ff', ColorType.TRUECOLOR, triplet=ColorTriplet(red=0, green=0, blue=255)), bgcolor=Color('#333333', ColorType.TRUECOLOR, triplet=ColorTriplet(red=51, green=51, blue=51)))"; got != want {
		t.Errorf("active style = %s\nwant %s", got, want)
	}
	_ = sb.SetGrabbed(nil)
	_ = sb.SetMouseOver(false)

	// Window size, position and thickness flow into _render_bar.
	if _, err := parent.SetStyles(`
		scrollbar-background: #111111;
		scrollbar-color: #ff0000;
	`); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	_ = sb.SetWindowVirtualSize(100)
	_ = sb.SetWindowSize(20)
	_ = sb.SetPosition(5.5)
	sb.Thickness = 2
	render = sb.Render().(*ScrollBarRender)
	if render.VirtualSize != 100 || render.WindowSize != 20 || render.Position != 5.5 ||
		render.Thickness != 2 || !render.Vertical {
		t.Fatalf("render config with window = %+v", render)
	}
	// window_size >= window_virtual_size becomes 0.
	_ = sb.SetWindowSize(120)
	render = sb.Render().(*ScrollBarRender)
	if render.WindowSize != 0 {
		t.Fatalf("WindowSize should fall back to 0, got %d", render.WindowSize)
	}

	// Transparent background is blended over the parent's background colors.
	if _, err := parent.SetStyles(`
		scrollbar-background: blue 10%;
		scrollbar-color: #ffffff;
	`); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	style = sb.Render().(*ScrollBarRender).Style.(richstyle.Style)
	if style.Bgcolor == nil || style.Bgcolor.Triplet.Red != 0 || style.Bgcolor.Triplet.Green != 0 || style.Bgcolor.Triplet.Blue != 25 {
		t.Fatalf("blended background = %v", style.Bgcolor)
	}
	if style.Color == nil || style.Color.Triplet.Red != 255 || style.Color.Triplet.Green != 255 || style.Color.Triplet.Blue != 255 {
		t.Fatalf("blended color = %v", style.Color)
	}

	// No parent: Render falls back to a blank instead of panicking.
	orphan := NewScrollBar()
	if blank, ok := orphan.Render().(*Blank); !ok || blank == nil {
		t.Fatalf("orphan Render() = %T, want *Blank", orphan.Render())
	}
}

func TestScrollBarRenderScreenTransparentColor(t *testing.T) {
	app := newScrollbarTestApp()
	screen := newScrollbarTestScreen()
	parent := newScrollbarTestParent()
	sb := NewScrollBar(WithScrollBarName("vertical"))
	if err := app.AddChild(screen); err != nil {
		t.Fatalf("app.AddChild(screen): %v", err)
	}
	if err := screen.AddChild(parent); err != nil {
		t.Fatalf("screen.AddChild(parent): %v", err)
	}
	if err := parent.AddChild(sb); err != nil {
		t.Fatalf("parent.AddChild(scrollbar): %v", err)
	}
	if screen.Screen() == nil {
		t.Fatal("sanity: screen must find itself through its parent chain")
	}
	if got := sb.Screen(); got == nil {
		t.Fatalf("scrollbar did not find its screen")
	}
	if _, err := screen.SetStyles("scrollbar-color: transparent;"); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	if got := screen.Styles().ScrollbarColor().A; got != 0 {
		t.Fatalf("screen scrollbar color alpha = %v, want 0", got)
	}

	// When the screen's scrollbar color is transparent, the renderer receives
	// only vertical and style (defaults for everything else).
	var captured []ScrollBarRenderConfig
	sb.Renderer = func(config ScrollBarRenderConfig) richgeometry.RenderableType {
		captured = append(captured, config)
		return DefaultScrollBarRendererFactory(config)
	}
	_ = sb.SetWindowVirtualSize(100)
	_ = sb.SetWindowSize(20)
	_ = sb.SetPosition(7)
	sb.Thickness = 3
	renderable := sb.Render()
	render, ok := renderable.(*ScrollBarRender)
	if !ok {
		t.Fatalf("Render() = %T", renderable)
	}
	if len(captured) != 1 {
		t.Fatalf("renderer called %d times, want 1", len(captured))
	}
	config := captured[0]
	if config.VirtualSize != 100 || config.WindowSize != 0 || config.Position != 0 ||
		config.Thickness != 1 || !config.Vertical {
		t.Fatalf("transparent-screen config = %+v", config)
	}
	if render.VirtualSize != 100 || render.WindowSize != 0 || render.Thickness != 1 {
		t.Fatalf("rendered defaults = %+v", render)
	}

	// With a non-transparent screen color the normal _render_bar path is used.
	if _, err := screen.SetStyles("scrollbar-color: #ff0000;"); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	_ = sb.Render()
	if len(captured) != 2 {
		t.Fatalf("renderer called %d times, want 2", len(captured))
	}
	config = captured[1]
	if config.VirtualSize != 100 || config.WindowSize != 20 || config.Position != 7 || config.Thickness != 3 {
		t.Fatalf("normal config = %+v", config)
	}
}

func TestScrollBarDefaultRendererVariable(t *testing.T) {
	original := ScrollBarDefaultRenderer
	defer func() { ScrollBarDefaultRenderer = original }()
	called := 0
	ScrollBarDefaultRenderer = func(config ScrollBarRenderConfig) richgeometry.RenderableType {
		called++
		return DefaultScrollBarRendererFactory(config)
	}
	_, _, sb := scrollbarAttach(t)
	_ = sb.Render()
	if called != 1 {
		t.Fatalf("ScrollBarDefaultRenderer called %d times, want 1", called)
	}
}

// ---------------------------------------------------------------------------
// Mouse and action handling
// ---------------------------------------------------------------------------

func TestScrollBarActionsPostMessages(t *testing.T) {
	tests := []struct {
		name      string
		vertical  bool
		action    func(*ScrollBar)
		wantType  reflect.Type
		otherType reflect.Type
	}{
		{"down vertical", true, (*ScrollBar).ActionScrollDown, reflect.TypeOf(&ScrollDown{}), reflect.TypeOf(&ScrollRight{})},
		{"up vertical", true, (*ScrollBar).ActionScrollUp, reflect.TypeOf(&ScrollUp{}), reflect.TypeOf(&ScrollLeft{})},
		{"down horizontal", false, (*ScrollBar).ActionScrollDown, reflect.TypeOf(&ScrollRight{}), reflect.TypeOf(&ScrollDown{})},
		{"up horizontal", false, (*ScrollBar).ActionScrollUp, reflect.TypeOf(&ScrollLeft{}), reflect.TypeOf(&ScrollUp{})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sb := NewScrollBar(WithScrollBarVertical(test.vertical))
			test.action(sb)
			messages := scrollbarDrainMessages(sb)
			if len(messages) != 1 {
				t.Fatalf("posted %d messages, want 1", len(messages))
			}
			if got := reflect.TypeOf(messages[0]); got != test.wantType {
				t.Fatalf("posted %v, want %v", got, test.wantType)
			}
			if reflect.TypeOf(messages[0]) == test.otherType {
				t.Fatalf("posted wrong direction")
			}
			// While grabbed, actions do nothing.
			offset := txgeom.Offset{X: 1, Y: 1}
			_ = sb.SetGrabbed(&offset)
			test.action(sb)
			if messages := scrollbarDrainMessages(sb); len(messages) != 0 {
				t.Fatalf("grabbed action posted %d messages", len(messages))
			}
		})
	}
}

func TestScrollBarEnterLeaveAndHide(t *testing.T) {
	app, _, sb := scrollbarAttach(t)
	sb.OnEnter(NewEnter(NewWidget()))
	if sb.MouseOver() {
		t.Fatalf("Enter for another node set mouse_over")
	}
	sb.OnEnter(NewEnter(sb))
	if !sb.MouseOver() {
		t.Fatalf("Enter for scrollbar did not set mouse_over")
	}
	sb.OnLeave(NewLeave(NewWidget()))
	if !sb.MouseOver() {
		t.Fatalf("Leave for another node cleared mouse_over")
	}
	sb.OnLeave(NewLeave(sb))
	if sb.MouseOver() {
		t.Fatalf("Leave for scrollbar did not clear mouse_over")
	}

	// Hide releases the mouse when grabbed.
	app.CaptureMouse(sb)
	offset := txgeom.Offset{X: 2, Y: 3}
	_ = sb.SetGrabbed(&offset)
	sb.OnHide(NewHide())
	if sb.Grabbed() != nil {
		t.Fatalf("Hide did not clear grabbed")
	}
	if app.capturedWidget() != nil {
		t.Fatalf("Hide did not release mouse capture")
	}
}

func TestScrollBarMouseCaptureReleaseAndMove(t *testing.T) {
	app, parent, sb := scrollbarAttach(t)
	_ = sb.SetWindowVirtualSize(100)
	_ = sb.SetWindowSize(10)
	_ = sb.SetPosition(2)

	// ActionGrab captures the mouse.
	sb.ActionGrab()
	if app.capturedWidget() != sb {
		t.Fatalf("ActionGrab did not capture the mouse: %v", app.capturedWidget())
	}

	// Mouse capture starts dragging.
	capture := NewMouseCapture(txgeom.Offset{X: 3, Y: 4})
	sb.OnMouseCapture(capture)
	if app.realtimeBegin != 1 {
		t.Fatalf("realtimeBegin = %d, want 1", app.realtimeBegin)
	}
	if got := sb.Styles().Pointer(); got != txcsstypes.PointerShapeGrabbing {
		t.Fatalf("pointer = %q, want grabbing", got)
	}
	if release, _ := parent.anchorCalls(); release != 1 {
		t.Fatalf("ReleaseAnchor calls = %d, want 1", release)
	}
	if grabbed := sb.Grabbed(); grabbed == nil || *grabbed != (txgeom.Offset{X: 3, Y: 4}) {
		t.Fatalf("grabbed = %v", grabbed)
	}
	if sb.GrabbedPosition != 2 {
		t.Fatalf("grabbed_position = %v, want 2", sb.GrabbedPosition)
	}

	// Mouse move posts ScrollTo with the calculated position.
	sx, sy := 0.0, 14.0
	move := NewMouseMove(nil, 0, 0, 0, 0, 0, false, false, false, &sx, &sy, nil)
	sb.OnMouseMove(move)
	if !move.Stopped() {
		t.Fatalf("mouse move event was not stopped")
	}
	messages := scrollbarDrainMessages(sb)
	if len(messages) != 1 {
		t.Fatalf("posted %d messages, want 1", len(messages))
	}
	scrollTo, ok := messages[0].(*ScrollTo)
	if !ok {
		t.Fatalf("posted %T, want *ScrollTo", messages[0])
	}
	if scrollTo.X != nil || scrollTo.Y == nil {
		t.Fatalf("ScrollTo x/y = %v/%v", scrollTo.X, scrollTo.Y)
	}
	if *scrollTo.Y != 102.0 {
		t.Fatalf("ScrollTo y = %v, want 102", *scrollTo.Y)
	}
	if !scrollTo.Animate {
		t.Fatalf("ScrollTo.Animate should be true when smooth scrolling is unsupported")
	}

	// Smooth scrolling inverts animate.
	app.setSmooth(true)
	sb.OnMouseMove(move)
	messages = scrollbarDrainMessages(sb)
	if len(messages) != 1 || messages[0].(*ScrollTo).Animate {
		t.Fatalf("smooth scrolling should set Animate=false")
	}

	// Mouse move without a grab only stops the event.
	_ = sb.SetGrabbed(nil)
	sb.OnMouseMove(move)
	messages = scrollbarDrainMessages(sb)
	if len(messages) != 0 {
		t.Fatalf("ungrabbed mouse move posted %d messages", len(messages))
	}

	// Mouse release finishes dragging and checks the anchor.
	release := NewMouseRelease(txgeom.Offset{X: 3, Y: 4})
	sb.OnMouseRelease(release)
	if !release.Stopped() {
		t.Fatalf("mouse release event was not stopped")
	}
	if app.realtimeComplete != 1 {
		t.Fatalf("realtimeComplete = %d, want 1", app.realtimeComplete)
	}
	if got := sb.Styles().Pointer(); got != txcsstypes.PointerShapeDefault {
		t.Fatalf("pointer = %q, want default", got)
	}
	if sb.Grabbed() != nil {
		t.Fatalf("release did not clear grabbed")
	}
	if _, check := parent.anchorCalls(); check != 1 {
		t.Fatalf("CheckAnchor calls = %d, want 1", check)
	}

	// Horizontal mouse move uses the x coordinate.
	_, _, horizontal := scrollbarAttach(t, WithScrollBarVertical(false))
	_ = horizontal.SetWindowVirtualSize(100)
	_ = horizontal.SetWindowSize(10)
	_ = horizontal.SetPosition(1)
	_ = horizontal.SetGrabbed(&txgeom.Offset{X: 5, Y: 0})
	horizontal.GrabbedPosition = 1
	sx, sy = 15.0, 0.0
	move = NewMouseMove(nil, 0, 0, 0, 0, 0, false, false, false, &sx, &sy, nil)
	horizontal.OnMouseMove(move)
	messages = scrollbarDrainMessages(horizontal)
	if len(messages) != 1 {
		t.Fatalf("horizontal posted %d messages", len(messages))
	}
	scrollTo = messages[0].(*ScrollTo)
	if scrollTo.X == nil || scrollTo.Y != nil || *scrollTo.X != 101.0 {
		t.Fatalf("horizontal ScrollTo = x:%v y:%v, want x=101", scrollTo.X, scrollTo.Y)
	}
}

func TestScrollBarMouseDownUpClick(t *testing.T) {
	app, _, sb := scrollbarAttach(t)
	down := NewMouseDown(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	sb.OnMouseDown(down)
	if !down.Stopped() {
		t.Fatalf("mouse down not stopped")
	}
	click := NewClick(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	sb.OnClick(click)
	if !click.Stopped() {
		t.Fatalf("click not stopped")
	}

	app.CaptureMouse(sb)
	offset := txgeom.Offset{X: 1, Y: 1}
	_ = sb.SetGrabbed(&offset)
	up := NewMouseUp(nil, 0, 0, 0, 0, 0, false, false, false, nil, nil, nil)
	sb.OnMouseUp(up)
	if !up.Stopped() {
		t.Fatalf("mouse up not stopped")
	}
	if sb.Grabbed() != nil {
		t.Fatalf("mouse up did not clear grabbed")
	}
	if app.capturedWidget() != nil {
		t.Fatalf("mouse up did not release mouse capture")
	}
}

func TestScrollBarHorizontalReleaseSkipsAnchorCheck(t *testing.T) {
	_, parent, sb := scrollbarAttach(t, WithScrollBarVertical(false))
	sb.OnMouseRelease(NewMouseRelease(txgeom.Offset{}))
	if _, check := parent.anchorCalls(); check != 0 {
		t.Fatalf("horizontal release should not check anchor, got %d", check)
	}
}

func TestScrollBarReleaseMouseWhenNotCaptured(t *testing.T) {
	app, _, sb := scrollbarAttach(t)
	other := NewWidget()
	app.CaptureMouse(other)
	offset := txgeom.Offset{X: 1, Y: 1}
	_ = sb.SetGrabbed(&offset)
	// OnHide calls releaseMouse, which must not release another widget's capture.
	sb.OnHide(NewHide())
	if app.capturedWidget() != other {
		t.Fatalf("releaseMouse released another widget's capture")
	}
}

// ---------------------------------------------------------------------------
// ScrollBarCorner
// ---------------------------------------------------------------------------

func TestScrollBarCorner(t *testing.T) {
	app := newScrollbarTestApp()
	parent := newScrollbarTestParent()
	corner := NewScrollBarCorner(WithName("corner"))
	if err := app.AddChild(parent); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	if err := parent.AddChild(corner); err != nil {
		t.Fatalf("AddChild(corner): %v", err)
	}
	renderable := corner.Render()
	blank, ok := renderable.(*Blank)
	if !ok || blank == nil {
		t.Fatalf("corner Render() = %T, want *Blank", renderable)
	}
	if blank.RichStyle().Bgcolor == nil || blank.RichStyle().Bgcolor.Name != "#666666" {
		t.Fatalf("corner bgcolor = %v, want #666666", blank.RichStyle().Bgcolor)
	}

	if _, err := parent.SetStyles("scrollbar-corner-color: #ff0000;"); err != nil {
		t.Fatalf("SetStyles: %v", err)
	}
	blank = corner.Render().(*Blank)
	if blank.RichStyle().Bgcolor == nil || blank.RichStyle().Bgcolor.Name != "#ff0000" {
		t.Fatalf("corner bgcolor = %v, want #ff0000", blank.RichStyle().Bgcolor)
	}

	// No parent: returns a blank.
	orphan := NewScrollBarCorner()
	if _, ok := orphan.Render().(*Blank); !ok {
		t.Fatalf("orphan corner Render() = %T, want *Blank", orphan.Render())
	}
}

// ---------------------------------------------------------------------------
// Misc helpers
// ---------------------------------------------------------------------------

func TestScrollBarHelpers(t *testing.T) {
	// pySliceAssign follows Python list slice assignment.
	segments := []richcore.Segment{{Text: "a"}, {Text: "b"}, {Text: "c"}}
	got := pySliceAssign(segments, 1, 2, []richcore.Segment{{Text: "x"}, {Text: "y"}})
	if texts := scrollBarSegmentTexts(got); !reflect.DeepEqual(texts, []string{"a", "x", "y", "c"}) {
		t.Fatalf("pySliceAssign grow = %v", texts)
	}
	got = pySliceAssign(segments, 10, 12, []richcore.Segment{{Text: "x"}})
	if texts := scrollBarSegmentTexts(got); !reflect.DeepEqual(texts, []string{"a", "b", "c", "x"}) {
		t.Fatalf("pySliceAssign append = %v", texts)
	}
	got = pySliceAssign(segments, -1, -1, []richcore.Segment{{Text: "z"}})
	if texts := scrollBarSegmentTexts(got); !reflect.DeepEqual(texts, []string{"a", "b", "z", "c"}) {
		t.Fatalf("pySliceAssign negative = %v", texts)
	}

	quotient, remainder := pyDivMod(19, 8)
	if quotient != 2 || remainder != 3 {
		t.Fatalf("pyDivMod(19, 8) = (%d, %d)", quotient, remainder)
	}

	// ScrollbarFloatRepr formats zero as "0" and otherwise like Python repr.
	if got := scrollbarFloatRepr(0); got != "0" {
		t.Fatalf("scrollbarFloatRepr(0) = %q", got)
	}
	if got := scrollbarFloatRepr(1.25); got != "1.25" {
		t.Fatalf("scrollbarFloatRepr(1.25) = %q", got)
	}

	// Style resolution without a console.
	parsed := scrollBarResolveStyle(nil, "red on blue")
	if parsed.Color == nil || parsed.Bgcolor == nil {
		t.Fatalf("scrollBarResolveStyle(string) = %+v", parsed)
	}
	style := richstyle.NewStyle(richstyle.WithBold(true))
	if got := scrollBarResolveStyle(nil, style); got.Repr() != style.Repr() {
		t.Fatalf("scrollBarResolveStyle(Style) = %s", got.Repr())
	}
	if got := scrollBarResolveStyle(nil, &style); got.Repr() != style.Repr() {
		t.Fatalf("scrollBarResolveStyle(*Style) = %s", got.Repr())
	}
	if got := scrollBarResolveStyle(nil, nil); got.Repr() != (richstyle.Style{}).Repr() {
		t.Fatalf("scrollBarResolveStyle(nil) = %s", got.Repr())
	}
	if got := scrollBarResolveStyle(nil, "not a style"); got.Repr() != (richstyle.Style{}).Repr() {
		t.Fatalf("scrollBarResolveStyle(invalid) = %s", got.Repr())
	}

	// Default factory fills in the default style.
	renderable := DefaultScrollBarRendererFactory(ScrollBarRenderConfig{})
	if renderable.(*ScrollBarRender).Style != "bright_magenta on #555555" {
		t.Fatalf("default factory style = %v", renderable.(*ScrollBarRender).Style)
	}

	// scrollbarIsNil handles typed nil pointers.
	var nilWidget *Widget
	if !scrollbarIsNil(nil) || !scrollbarIsNil(nilWidget) || scrollbarIsNil(NewWidget()) {
		t.Fatalf("scrollbarIsNil unexpected")
	}

	// SupportsSmoothScrolling fallback.
	if scrollbarSupportsSmoothScrolling(nil) {
		t.Fatalf("nil app should not support smooth scrolling")
	}
	if scrollbarSupportsSmoothScrolling(struct{}{}) {
		t.Fatalf("unknown app should not support smooth scrolling")
	}
}

func scrollBarSegmentTexts(segments []richcore.Segment) []string {
	texts := make([]string, len(segments))
	for index, segment := range segments {
		texts[index] = segment.Text
	}
	return texts
}

// Ensure strings is referenced by the snapshot assertions even if edited.
var _ = strings.Join

// ---------------------------------------------------------------------------
// Edge cases and reflection fallbacks
// ---------------------------------------------------------------------------

type scrollbarCovCaptureApp struct {
	captured []any
}

func (a *scrollbarCovCaptureApp) CaptureMouse(widget *ScrollBar) {
	a.captured = append(a.captured, widget)
}

type scrollbarCovCapturePanic struct{}

func (scrollbarCovCapturePanic) CaptureMouse(widget *ScrollBar) { panic("capture panic") }

type scrollbarCovCaptureWrong struct{}

func (scrollbarCovCaptureWrong) CaptureMouse(widget int) {}

type scrollbarCovMouseField struct {
	MouseCaptured any
}

type scrollbarCovMouseMethod struct{}

func (scrollbarCovMouseMethod) GetMouseCaptured() any { return 42 }

type scrollbarCovSmoothField struct {
	SupportsSmoothScrolling bool
}

func TestScrollBarCoverageHelpersAndEdges(t *testing.T) {
	t.Run("nil scroll to repr", func(t *testing.T) {
		var nilMessage *ScrollTo
		if got := nilMessage.Repr(); got != "None" {
			t.Errorf("nil ScrollTo.Repr() = %q, want None", got)
		}
		if got := nilMessage.String(); got != "None" {
			t.Errorf("nil ScrollTo.String() = %q, want None", got)
		}
	})

	t.Run("divmod and slice assignment edges", func(t *testing.T) {
		if quotient, remainder := pyDivMod(-1, 3); quotient != -1 || remainder != 2 {
			t.Errorf("pyDivMod(-1, 3) = (%d, %d), want (-1, 2)", quotient, remainder)
		}
		if quotient, remainder := pyDivMod(-3, 3); quotient != -1 || remainder != 0 {
			t.Errorf("pyDivMod(-3, 3) = (%d, %d), want (-1, 0)", quotient, remainder)
		}
		segments := []richcore.Segment{{Text: "a"}, {Text: "b"}, {Text: "c"}}
		cases := []struct {
			start, end  int
			replacement []richcore.Segment
			want        []string
		}{
			{-10, 1, []richcore.Segment{{Text: "x"}}, []string{"x", "b", "c"}},
			{10, 12, []richcore.Segment{{Text: "x"}}, []string{"a", "b", "c", "x"}},
			{0, -10, []richcore.Segment{{Text: "x"}}, []string{"x", "a", "b", "c"}},
			{0, 10, []richcore.Segment{{Text: "x"}}, []string{"x"}},
			{2, 1, []richcore.Segment{{Text: "x"}}, []string{"a", "b", "x", "c"}},
		}
		for _, testCase := range cases {
			got := pySliceAssign(segments, testCase.start, testCase.end, testCase.replacement)
			if texts := scrollBarSegmentTexts(got); !reflect.DeepEqual(texts, testCase.want) {
				t.Errorf("pySliceAssign(%d, %d) = %v, want %v", testCase.start, testCase.end, texts, testCase.want)
			}
		}
	})

	t.Run("render bar negative thickness and positions", func(t *testing.T) {
		negativeThickness := ScrollBarRenderBar(
			WithScrollBarBarSize(10),
			WithScrollBarBarVirtualSize(100),
			WithScrollBarBarWindowSize(20),
			WithScrollBarBarThickness(-2),
			WithScrollBarBarVertical(true),
		)
		if negativeThickness == nil || len(negativeThickness.Segments) == 0 {
			t.Errorf("negative thickness bar = %v", negativeThickness)
		}
		negativePosition := ScrollBarRenderBar(
			WithScrollBarBarSize(10),
			WithScrollBarBarVirtualSize(100),
			WithScrollBarBarWindowSize(10),
			WithScrollBarBarPosition(-100),
			WithScrollBarBarThickness(1),
			WithScrollBarBarVertical(true),
		)
		if negativePosition == nil || len(negativePosition.Segments) == 0 {
			t.Errorf("negative position bar = %v", negativePosition)
		}
		func() {
			defer func() {
				if recovered := recover(); recovered == nil {
					t.Errorf("expected panic for zero denominator")
				}
			}()
			ScrollBarRenderBar(
				WithScrollBarBarSize(20),
				WithScrollBarBarVirtualSize(10),
				WithScrollBarBarWindowSize(10),
				WithScrollBarBarThickness(1),
				WithScrollBarBarVertical(true),
			)
		}()
	})

	t.Run("render horizontal options height", func(t *testing.T) {
		height := 2
		renderable := NewScrollBarRender(
			WithScrollBarRenderVertical(false),
			WithScrollBarRenderVirtualSize(50),
			WithScrollBarRenderWindowSize(20),
		)
		segments := renderable.Render(nil, richgeometry.ConsoleOptions{Height: &height, MaxWidth: 4})
		if len(segments) != 2*(4+1) {
			t.Fatalf("horizontal options height len = %d, want 10", len(segments))
		}
	})

	t.Run("parent option variants", func(t *testing.T) {
		if sb := NewScrollBar(WithScrollBarParent(nil)); sb.ParentMessagePump() != nil {
			t.Errorf("nil parent pump = %v", sb.ParentMessagePump())
		}
		pump := &MessagePump{}
		if sb := NewScrollBar(WithScrollBarParent(pump)); sb.ParentMessagePump() != pump {
			t.Errorf("pump parent = %v, want %v", sb.ParentMessagePump(), pump)
		}
		parent := newScrollbarTestParent()
		node := domNodeOf(parent)
		if sb := NewScrollBar(WithScrollBarParent(parent)); sb.ParentMessagePump() != &node.MessagePump {
			t.Errorf("widget parent pump = %v, want %v", sb.ParentMessagePump(), &node.MessagePump)
		}
		if sb := NewScrollBar(WithScrollBarParent(42)); sb.ParentMessagePump() != nil {
			t.Errorf("unrelated parent pump = %v", sb.ParentMessagePump())
		}
	})

	t.Run("nil receiver and id repr", func(t *testing.T) {
		var nilSB *ScrollBar
		if nilSB.WindowVirtualSize() != 100 || nilSB.WindowSize() != 0 ||
			nilSB.Position() != 0 || nilSB.MouseOver() || nilSB.Grabbed() != nil ||
			nilSB.IsGrabbed() {
			t.Errorf("nil scrollbar accessors unexpected")
		}
		if err := nilSB.SetWindowVirtualSize(1); err != nil {
			t.Errorf("nil SetWindowVirtualSize = %v", err)
		}
		if err := nilSB.SetWindowSize(1); err != nil {
			t.Errorf("nil SetWindowSize = %v", err)
		}
		if err := nilSB.SetPosition(1); err != nil {
			t.Errorf("nil SetPosition = %v", err)
		}
		if err := nilSB.SetMouseOver(true); err != nil {
			t.Errorf("nil SetMouseOver = %v", err)
		}
		if err := nilSB.SetGrabbed(&txgeom.Offset{X: 1}); err != nil {
			t.Errorf("nil SetGrabbed = %v", err)
		}
		if got := nilSB.Repr(); got != "None" {
			t.Errorf("nil Repr = %q, want None", got)
		}

		sb := NewScrollBar()
		if err := sb.SetID("sb"); err != nil {
			t.Fatalf("SetID: %v", err)
		}
		if got := sb.Repr(); !strings.Contains(got, "id='sb'") {
			t.Errorf("Repr with id = %q", got)
		}
	})

	t.Run("mouse capture and smooth scrolling reflection", func(t *testing.T) {
		sb := NewScrollBar()
		if scrollbarCaptureMouse(nil, sb) {
			t.Errorf("nil app capture should fail")
		}
		captureApp := &scrollbarCovCaptureApp{}
		if !scrollbarCaptureMouse(captureApp, sb) || len(captureApp.captured) != 1 || captureApp.captured[0] != sb {
			t.Errorf("reflection capture = %v", captureApp.captured)
		}
		if scrollbarCaptureMouse(scrollbarCovCapturePanic{}, sb) {
			t.Errorf("panicking capture should fail")
		}
		if scrollbarCaptureMouse(scrollbarCovCaptureWrong{}, sb) {
			t.Errorf("wrong capture signature should fail")
		}
		if scrollbarCaptureMouse(struct{}{}, sb) {
			t.Errorf("missing capture method should fail")
		}

		if got, known := scrollbarAppMouseCaptured(nil); got != nil || known {
			t.Errorf("nil mouse captured = (%v, %v)", got, known)
		}
		if got, known := scrollbarAppMouseCaptured(&scrollbarCovMouseField{MouseCaptured: "widget"}); !known || got != "widget" {
			t.Errorf("mouse captured field = (%v, %v)", got, known)
		}
		if got, known := scrollbarAppMouseCaptured(scrollbarCovMouseMethod{}); !known || got != 42 {
			t.Errorf("mouse captured method = (%v, %v)", got, known)
		}
		if got, known := scrollbarAppMouseCaptured(struct{}{}); known || got != nil {
			t.Errorf("missing mouse captured = (%v, %v)", got, known)
		}

		if !scrollbarSupportsSmoothScrolling(&scrollbarCovSmoothField{SupportsSmoothScrolling: true}) {
			t.Errorf("smooth field true not detected")
		}
		if scrollbarSupportsSmoothScrolling(&scrollbarCovSmoothField{SupportsSmoothScrolling: false}) {
			t.Errorf("smooth field false detected")
		}
		if scrollbarSupportsSmoothScrolling(struct{}{}) {
			t.Errorf("missing smooth field detected")
		}
		if scrollbarSupportsSmoothScrolling(nil) {
			t.Errorf("nil smooth app detected")
		}
	})

	t.Run("orphan scrollbar handlers and nil helpers", func(t *testing.T) {
		if !scrollbarIsNil(nil) || !scrollbarIsNil((*ScrollBar)(nil)) || scrollbarIsNil(1) || scrollbarIsNil("x") {
			t.Errorf("scrollbarIsNil unexpected")
		}
		sb := NewScrollBar()
		if app := sb.scrollbarApp(); app != nil {
			t.Errorf("orphan scrollbarApp = %v", app)
		}
		sb.captureMouse()
		sb.releaseMouse()
		sb.OnMouseCapture(nil)
		sb.OnMouseMove(nil)
	})
}

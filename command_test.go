package textual

// command_test.go contains tests for the command palette port in command.go.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Test doubles
// ---------------------------------------------------------------------------

// commandTestApp is a minimal AppHost used by the command palette tests.
type commandTestApp struct {
	running     bool
	closing     bool
	closed      bool
	exit        bool
	screen      any
	ScreenStack []any
	COMMANDS    any

	mu           sync.Mutex
	messages     []MessageItem
	callLater    []any
	delayUpdates int
	exceptions   []error
}

func newCommandTestApp(screen any) *commandTestApp {
	return &commandTestApp{running: true, screen: screen}
}

func (a *commandTestApp) Commands() []any {
	switch value := a.COMMANDS.(type) {
	case ProviderSource:
		return append([]any(nil), value...)
	case []any:
		return append([]any(nil), value...)
	}
	return nil
}

func (a *commandTestApp) IsRunning() bool           { return a.running }
func (a *commandTestApp) IsClosing() bool           { return a.closing }
func (a *commandTestApp) IsClosed() bool            { return a.closed }
func (a *commandTestApp) IsExit() bool              { return a.exit }
func (a *commandTestApp) Features() map[string]bool { return nil }
func (a *commandTestApp) HandleException(err error) { a.exceptions = append(a.exceptions, err) }
func (a *commandTestApp) Screen() any               { return a.screen }
func (a *commandTestApp) DelayUpdate()              { a.delayUpdates++ }
func (a *commandTestApp) PostMessage(message any) bool {
	if item, ok := message.(MessageItem); ok {
		a.mu.Lock()
		a.messages = append(a.messages, item)
		a.mu.Unlock()
	}
	return true
}

func (a *commandTestApp) CallLater(callback any, args ...any) bool {
	a.mu.Lock()
	a.callLater = append(a.callLater, callback)
	a.mu.Unlock()
	return true
}

func (a *commandTestApp) Messages() []MessageItem {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]MessageItem(nil), a.messages...)
}

func (a *commandTestApp) ClearMessages() {
	a.mu.Lock()
	a.messages = nil
	a.mu.Unlock()
}

func (a *commandTestApp) CallLaterCallbacks() []any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]any(nil), a.callLater...)
}

// commandTestScreen is a minimal Screen stand-in exposing App, COMMANDS and
// Focused.
type commandTestScreen struct {
	app           AppHost
	COMMANDS      any
	FocusedWidget any
}

func (s *commandTestScreen) App() AppHost { return s.app }
func (s *commandTestScreen) Focused() any { return s.FocusedWidget }

// commandTestProvider is a configurable Provider used to exercise the
// provider lifecycle and the palette's search pipeline.
type commandTestProvider struct {
	*ProviderBase

	mu            sync.Mutex
	startupCalls  int
	shutdownCalls int
	lastQuery     string
	searchFn      func(ctx context.Context, query string) Hits
	discoverFn    func(ctx context.Context) Hits
	startupFn     func(ctx context.Context) error
	shutdownFn    func(ctx context.Context) error
}

func newCommandTestProvider(screen any, matchStyle *Style) *commandTestProvider {
	return &commandTestProvider{ProviderBase: NewProviderBase(screen, matchStyle)}
}

func (p *commandTestProvider) Startup(ctx context.Context) error {
	p.mu.Lock()
	p.startupCalls++
	fn := p.startupFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil
}

func (p *commandTestProvider) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	p.shutdownCalls++
	fn := p.shutdownFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil
}

func (p *commandTestProvider) Search(ctx context.Context, query string) Hits {
	p.mu.Lock()
	p.lastQuery = query
	fn := p.searchFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, query)
	}
	return EmptyHits()
}

func (p *commandTestProvider) Discover(ctx context.Context) Hits {
	p.mu.Lock()
	fn := p.discoverFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return EmptyHits()
}

func (p *commandTestProvider) StartupCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.startupCalls
}

func (p *commandTestProvider) ShutdownCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shutdownCalls
}

// commandTestProviderFactory is a named factory (comparable for de-duplication
// by the provider source resolution).
func commandTestProviderFactory(screen any, matchStyle *Style) Provider {
	return newCommandTestProvider(screen, matchStyle)
}

// commandTestMessage is a generic message for handler tests.
type commandTestMessage struct {
	Message
	Value  string
	Option any
}

func newCommandTestMessage(handlerName string, value string, option any) *commandTestMessage {
	message := &commandTestMessage{Value: value, Option: option}
	InitMessage(message, MessageWithHandlerName(handlerName))
	return message
}

// collectHits drains a Hits sequence into a slice.
func collectHits(sequence Hits) []CommandHit {
	var hits []CommandHit
	if sequence == nil {
		return nil
	}
	sequence(func(hit CommandHit) bool {
		hits = append(hits, hit)
		return true
	})
	return hits
}

// hitTexts returns the text of each hit.
func hitTexts(hits []CommandHit) []string {
	texts := make([]string, len(hits))
	for index, hit := range hits {
		texts[index] = hit.HitText()
	}
	return texts
}

// ---------------------------------------------------------------------------
// Hit / DiscoveryHit
// ---------------------------------------------------------------------------

func TestCommandHitConstruction(t *testing.T) {
	callback := func() {}
	content := NewContent("content display")
	richText := rich.NewText("rich display")

	tests := []struct {
		name       string
		score      float64
		match      VisualType
		options    []HitOption
		wantText   string
		wantHelp   string
		wantPrompt VisualType
	}{
		{
			name:       "string display populates text",
			score:      0.5,
			match:      "Hello",
			wantText:   "Hello",
			wantPrompt: "Hello",
		},
		{
			name:       "content display uses plain text",
			score:      2.0,
			match:      content,
			wantText:   "content display",
			wantPrompt: content,
		},
		{
			name:       "rich text display uses plain text",
			score:      1.0,
			match:      richText,
			wantText:   "rich display",
			wantPrompt: richText,
		},
		{
			name:       "nil display stringifies to None",
			score:      0,
			match:      nil,
			wantText:   "None",
			wantPrompt: nil,
		},
		{
			name:       "explicit text overrides display",
			score:      1.5,
			match:      content,
			options:    []HitOption{WithHitText("explicit"), WithHitHelp("help text")},
			wantText:   "explicit",
			wantHelp:   "help text",
			wantPrompt: content,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			hit := NewHit(test.score, test.match, callback, test.options...)
			if hit.Score != test.score {
				t.Errorf("Score = %v, want %v", hit.Score, test.score)
			}
			if hit.HitScore() != test.score {
				t.Errorf("HitScore() = %v, want %v", hit.HitScore(), test.score)
			}
			if hit.HitText() != test.wantText {
				t.Errorf("HitText() = %q, want %q", hit.HitText(), test.wantText)
			}
			if hit.Text == nil || *hit.Text != test.wantText {
				t.Errorf("Text = %v, want %q", hit.Text, test.wantText)
			}
			if test.wantHelp == "" {
				if hit.HitHelp() != nil {
					t.Errorf("HitHelp() = %q, want nil", *hit.HitHelp())
				}
			} else if hit.HitHelp() == nil || *hit.HitHelp() != test.wantHelp {
				t.Errorf("HitHelp() = %v, want %q", hit.HitHelp(), test.wantHelp)
			}
			if hit.Prompt() != test.wantPrompt {
				t.Errorf("Prompt() = %#v, want %#v", hit.Prompt(), test.wantPrompt)
			}
			if hit.HitPrompt() != test.wantPrompt {
				t.Errorf("HitPrompt() = %#v, want %#v", hit.HitPrompt(), test.wantPrompt)
			}
			if hit.HitDisplay() != test.wantPrompt {
				t.Errorf("HitDisplay() = %#v, want %#v", hit.HitDisplay(), test.wantPrompt)
			}
			if hit.Command == nil {
				t.Error("Command is nil")
			}
			if hit.HitCallback() == nil {
				t.Error("HitCallback() is nil")
			}
			if hit.IsDiscovery() {
				t.Error("Hit.IsDiscovery() = true, want false")
			}
		})
	}
}

func TestCommandHitEnsureText(t *testing.T) {
	hit := Hit{Score: 1, MatchDisplay: "literal"}
	hit.EnsureText()
	if hit.Text == nil || *hit.Text != "literal" {
		t.Fatalf("EnsureText did not populate Text: %v", hit.Text)
	}
	// EnsureText must not overwrite an existing text.
	existing := "existing"
	hit.Text = &existing
	hit.EnsureText()
	if *hit.Text != "existing" {
		t.Errorf("EnsureText overwrote Text: %q", *hit.Text)
	}
	// HitText falls back to display when Text is nil.
	uninitialized := Hit{Score: 1, MatchDisplay: "fallback"}
	if got := uninitialized.HitText(); got != "fallback" {
		t.Errorf("HitText() = %q, want %q", got, "fallback")
	}
}

func TestCommandDiscoveryHitConstruction(t *testing.T) {
	callback := func() {}
	hit := NewDiscoveryHit("XD-1", callback, WithDiscoveryHitHelp("help"))
	if hit.Display != "XD-1" {
		t.Errorf("Display = %v, want XD-1", hit.Display)
	}
	if hit.HitText() != "XD-1" {
		t.Errorf("HitText() = %q, want XD-1", hit.HitText())
	}
	if hit.Text == nil || *hit.Text != "XD-1" {
		t.Errorf("Text = %v, want XD-1", hit.Text)
	}
	if hit.Prompt() != "XD-1" || hit.HitPrompt() != "XD-1" || hit.HitDisplay() != "XD-1" {
		t.Error("prompt/display accessors did not return the display")
	}
	if hit.Score() != 0 || hit.HitScore() != 0 {
		t.Errorf("Score = %v, want 0", hit.Score())
	}
	if !hit.IsDiscovery() {
		t.Error("IsDiscovery() = false, want true")
	}
	if hit.HitHelp() == nil || *hit.HitHelp() != "help" {
		t.Errorf("HitHelp() = %v, want help", hit.HitHelp())
	}
	if hit.HitCallback() == nil {
		t.Error("HitCallback() is nil")
	}
	if hit.HitText() != "XD-1" {
		t.Errorf("HitText() = %q", hit.HitText())
	}

	// Explicit text overrides display.
	other := NewDiscoveryHit(NewContent("display"), callback, WithDiscoveryHitText("text"))
	if other.HitText() != "text" {
		t.Errorf("HitText() = %q, want text", other.HitText())
	}

	// Pointer helpers.
	help := "pointer help"
	text := "pointer text"
	ptrHit := NewDiscoveryHit("d", callback, WithDiscoveryHitTextPtr(&text), WithDiscoveryHitHelpPtr(&help))
	if ptrHit.HitText() != "pointer text" || ptrHit.HitHelp() == nil || *ptrHit.HitHelp() != "pointer help" {
		t.Errorf("pointer options not applied: %+v", ptrHit)
	}

	// Zero value EnsureText.
	var zero DiscoveryHit
	zero.Display = "zero"
	zero.EnsureText()
	if zero.Text == nil || *zero.Text != "zero" {
		t.Errorf("EnsureText() = %v, want zero", zero.Text)
	}
}

func TestCommandHitComparison(t *testing.T) {
	callback := func() {}

	tests := []struct {
		name      string
		first     CommandHit
		second    CommandHit
		wantEqual bool
		wantLess  bool
	}{
		{
			name:      "hits with equal scores are equal",
			first:     NewHit(1, "x", callback),
			second:    NewHit(1, "y", callback),
			wantEqual: true,
			wantLess:  false,
		},
		{
			name:      "hits with different scores",
			first:     NewHit(1, "x", callback),
			second:    NewHit(2, "x", callback),
			wantEqual: false,
			wantLess:  true,
		},
		{
			name:      "hit equal to discovery hit by text",
			first:     NewHit(1, "same", callback),
			second:    NewDiscoveryHit("same", callback),
			wantEqual: true,
			wantLess:  false,
		},
		{
			name:      "hit not equal to discovery hit with different text",
			first:     NewHit(1, "one", callback),
			second:    NewDiscoveryHit("two", callback),
			wantEqual: false,
			wantLess:  false,
		},
		{
			name:      "discovery hit equal to hit by text",
			first:     NewDiscoveryHit("same", callback),
			second:    NewHit(1, "same", callback),
			wantEqual: true,
			wantLess:  false,
		},
		{
			name:      "two discovery hits are never equal",
			first:     NewDiscoveryHit("same", callback),
			second:    NewDiscoveryHit("same", callback),
			wantEqual: false,
			wantLess:  false,
		},
		{
			name:      "discovery hit less than is reversed",
			first:     NewDiscoveryHit("a", callback),
			second:    NewDiscoveryHit("b", callback),
			wantEqual: false,
			wantLess:  false,
		},
		{
			name:      "discovery hit less than reversed other way",
			first:     NewDiscoveryHit("b", callback),
			second:    NewDiscoveryHit("a", callback),
			wantEqual: false,
			wantLess:  true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := commandHitsEqual(test.first, test.second); got != test.wantEqual {
				t.Errorf("equal = %v, want %v", got, test.wantEqual)
			}
			if got := commandHitsLess(test.first, test.second); got != test.wantLess {
				t.Errorf("less = %v, want %v", got, test.wantLess)
			}
		})
	}

	// The methods on the value types must agree with the helpers.
	hitA := NewHit(1, "a", callback)
	hitB := NewHit(2, "b", callback)
	if !hitA.Less(hitB) {
		t.Error("Hit.Less() = false, want true")
	}
	if hitA.Equal(hitB) {
		t.Error("Hit.Equal() = true, want false")
	}
	if !hitA.Equal(NewDiscoveryHit("a", callback)) {
		t.Error("Hit.Equal(DiscoveryHit) = false, want true")
	}
	discovery := NewDiscoveryHit("z", callback)
	if discovery.Equal(NewDiscoveryHit("z", callback)) {
		t.Error("DiscoveryHit.Equal(DiscoveryHit) = true, want false")
	}
	if !discovery.Equal(NewHit(1, "z", callback)) {
		t.Error("DiscoveryHit.Equal(Hit) = false, want true")
	}
}

func TestCommandDisplayText(t *testing.T) {
	tests := []struct {
		name  string
		value VisualType
		want  string
	}{
		{"nil", nil, "None"},
		{"string", "hello", "hello"},
		{"content pointer", NewContent("from content"), "from content"},
		{"content value", *NewContent("content value"), "content value"},
		{"rich text pointer", rich.NewText("from rich"), "from rich"},
		{"integer", 42, "42"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := commandDisplayText(test.value); got != test.want {
				t.Errorf("commandDisplayText(%#v) = %q, want %q", test.value, got, test.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// SimpleCommand / SimpleProvider
// ---------------------------------------------------------------------------

func TestCommandSimpleCommand(t *testing.T) {
	callback := func() {}
	command := NewSimpleCommand("Quit", callback, "Quit the app")
	if command.Name != "Quit" {
		t.Errorf("Name = %q", command.Name)
	}
	if command.Help() != "Quit the app" {
		t.Errorf("Help() = %q", command.Help())
	}
	if command.HelpText == nil || *command.HelpText != "Quit the app" {
		t.Errorf("HelpText = %v", command.HelpText)
	}
	if command.Callback == nil {
		t.Error("Callback is nil")
	}

	noHelp := NewSimpleCommand("NoHelp", callback)
	if noHelp.Help() != "" {
		t.Errorf("Help() = %q, want empty", noHelp.Help())
	}
	if noHelp.HelpText != nil {
		t.Errorf("HelpText = %v, want nil", noHelp.HelpText)
	}

	// Zero value.
	var zero SimpleCommand
	if zero.Help() != "" {
		t.Errorf("zero Help() = %q", zero.Help())
	}
}

func TestCommandSimpleProviderItems(t *testing.T) {
	callback := func() {}
	help := "tuple help"
	command := SimpleCommand{Name: "cmd", Callback: callback, HelpText: &help}

	tests := []struct {
		name     string
		item     CommandListItem
		wantName string
		wantHelp string
	}{
		{"simple command", command, "cmd", "tuple help"},
		{"simple command pointer", &command, "cmd", "tuple help"},
		{"tuple2 struct", SimpleCommandTuple2{Name: "two", Callback: callback}, "two", ""},
		{"tuple3 struct", SimpleCommandTuple3{Name: "three", Callback: callback, HelpText: "h3"}, "three", "h3"},
		{"array2", [2]any{"arr2", callback}, "arr2", ""},
		{"array3", [3]any{"arr3", callback, "h-arr3"}, "arr3", "h-arr3"},
		{"array3 nil help", [3]any{"arr3nil", callback, nil}, "arr3nil", ""},
		{"slice2", []any{"slice2", callback}, "slice2", ""},
		{"slice3", []any{"slice3", callback, "h-slice3"}, "slice3", "h-slice3"},
		{"typed array", [2]string{"typed", "ignored"}, "typed", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider, err := NewSimpleProvider(nil, []CommandListItem{test.item})
			if err != nil {
				t.Fatalf("NewSimpleProvider returned error: %v", err)
			}
			commands := provider.Commands()
			if len(commands) != 1 {
				t.Fatalf("len(Commands) = %d, want 1", len(commands))
			}
			if commands[0].Name != test.wantName {
				t.Errorf("Name = %q, want %q", commands[0].Name, test.wantName)
			}
			if commands[0].Help() != test.wantHelp {
				t.Errorf("Help() = %q, want %q", commands[0].Help(), test.wantHelp)
			}
		})
	}
}

func TestCommandSimpleProviderInvalidItems(t *testing.T) {
	callback := func() {}
	tests := []struct {
		name string
		item CommandListItem
	}{
		{"one element slice", []any{"only"}},
		{"four element slice", []any{"a", callback, "help", "extra"}},
		{"one element array", [1]any{"only"}},
		{"four element array", [4]any{"a", callback, "help", "extra"}},
		{"non string name", []any{123, callback}},
		{"string item", "not a command"},
		{"nil item", nil},
		{"nil simple command pointer", (*SimpleCommand)(nil)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider, err := NewSimpleProvider(nil, []CommandListItem{test.item})
			if err == nil {
				t.Fatalf("NewSimpleProvider(%#v) returned no error", test.item)
			}
			if provider != nil {
				t.Errorf("provider = %v, want nil", provider)
			}
			if !strings.HasPrefix(err.Error(), "Invalid command:") {
				t.Errorf("error = %q, want prefix 'Invalid command:'", err.Error())
			}
		})
	}

	// The factory validates eagerly too.
	if factory, err := NewSimpleProviderFactory([]CommandListItem{[]any{"only"}}); err == nil || factory != nil {
		t.Errorf("NewSimpleProviderFactory with invalid command = (%v, %v), want error", factory, err)
	}
}

func TestCommandSimpleProviderSearch(t *testing.T) {
	callback := func() {}
	provider, err := NewSimpleProvider(nil, []CommandListItem{
		NewSimpleCommand("abc", callback, "help me"),
		NewSimpleCommand("xyz", callback),
		NewSimpleCommand("abd", callback, "H"),
	})
	if err != nil {
		t.Fatalf("NewSimpleProvider: %v", err)
	}
	provider.Bind(nil, nil)
	provider.Base().PostInit(provider)
	if !provider.Base().WaitInit(context.Background()) {
		t.Fatal("provider initialization failed")
	}

	t.Run("search returns matching hits", func(t *testing.T) {
		hits := collectHits(provider.Base().SearchHits(context.Background(), provider, "ab"))
		if len(hits) != 2 {
			t.Fatalf("len(hits) = %d, want 2", len(hits))
		}
		if hits[0].HitText() != "abc" || hits[1].HitText() != "abd" {
			t.Errorf("texts = %v, want [abc abd]", hitTexts(hits))
		}
		for _, hit := range hits {
			if hit.HitScore() != 9.0 {
				t.Errorf("score = %v, want 9.0", hit.HitScore())
			}
			if hit.IsDiscovery() {
				t.Error("search hit reported as discovery hit")
			}
			display, ok := hit.HitPrompt().(*Content)
			if !ok {
				t.Fatalf("MatchDisplay is %T, want *Content", hit.HitPrompt())
			}
			if display.Plain() != hit.HitText() {
				t.Errorf("display plain = %q, want %q", display.Plain(), hit.HitText())
			}
			spans := display.Spans()
			if len(spans) != 2 {
				t.Fatalf("len(spans) = %d, want 2", len(spans))
			}
			for index, span := range spans {
				if span.Start != index || span.End != index+1 {
					t.Errorf("span %d = [%d,%d), want [%d,%d)", index, span.Start, span.End, index, index+1)
				}
				resolved := contentResolveStyle(span.Style)
				if resolved.Reverse == nil || !*resolved.Reverse {
					t.Errorf("span %d style = %+v, want reverse", index, resolved)
				}
			}
		}
		if hits[0].HitHelp() == nil || *hits[0].HitHelp() != "help me" {
			t.Errorf("hits[0] help = %v, want 'help me'", hits[0].HitHelp())
		}
		if hits[1].HitHelp() == nil || *hits[1].HitHelp() != "H" {
			t.Errorf("hits[1] help = %v, want H", hits[1].HitHelp())
		}
	})

	t.Run("search with no matches", func(t *testing.T) {
		hits := collectHits(provider.Base().SearchHits(context.Background(), provider, "zzz"))
		if len(hits) != 0 {
			t.Errorf("len(hits) = %d, want 0", len(hits))
		}
	})

	t.Run("empty query performs discovery", func(t *testing.T) {
		hits := collectHits(provider.Base().SearchHits(context.Background(), provider, ""))
		if len(hits) != 3 {
			t.Fatalf("len(hits) = %d, want 3", len(hits))
		}
		wantTexts := []string{"abc", "xyz", "abd"}
		wantHelps := []string{"help me", "", "H"}
		for index, hit := range hits {
			if !hit.IsDiscovery() {
				t.Errorf("hit %d is not a discovery hit", index)
			}
			if hit.HitText() != wantTexts[index] {
				t.Errorf("hit %d text = %q, want %q", index, hit.HitText(), wantTexts[index])
			}
			if hit.HitPrompt() != wantTexts[index] {
				t.Errorf("hit %d prompt = %v, want %q", index, hit.HitPrompt(), wantTexts[index])
			}
			if hit.HitScore() != 0 {
				t.Errorf("hit %d score = %v, want 0", index, hit.HitScore())
			}
			gotHelp := ""
			if hit.HitHelp() != nil {
				gotHelp = *hit.HitHelp()
			}
			if gotHelp != wantHelps[index] {
				t.Errorf("hit %d help = %q, want %q", index, gotHelp, wantHelps[index])
			}
		}
	})

	t.Run("search before initialization yields nothing", func(t *testing.T) {
		uninitialized, err := NewSimpleProvider(nil, []CommandListItem{NewSimpleCommand("abc", callback)})
		if err != nil {
			t.Fatalf("NewSimpleProvider: %v", err)
		}
		uninitialized.Bind(nil, nil)
		if hits := collectHits(uninitialized.Base().SearchHits(context.Background(), uninitialized, "a")); len(hits) != 0 {
			t.Errorf("len(hits) = %d, want 0 before initialization", len(hits))
		}
	})
}

func TestCommandSimpleProviderMatchStyle(t *testing.T) {
	callback := func() {}
	style := NewStyle(WithStyleBold(true), WithStyleForeground(Color{R: 1, G: 0, B: 0, A: 1}))
	factory, err := NewSimpleProviderFactory([]CommandListItem{NewSimpleCommand("hello", callback)})
	if err != nil {
		t.Fatalf("NewSimpleProviderFactory: %v", err)
	}
	provider := factory(nil, &style)
	if provider.MatchStyle() == nil || !provider.MatchStyle().Equal(style) {
		t.Fatalf("MatchStyle() = %v, want %v", provider.MatchStyle(), style)
	}
	provider.Base().PostInit(provider)
	hits := collectHits(provider.Base().SearchHits(context.Background(), provider, "he"))
	if len(hits) != 1 {
		t.Fatalf("len(hits) = %d, want 1", len(hits))
	}
	display := hits[0].HitPrompt().(*Content)
	for _, span := range display.Spans() {
		resolved := contentResolveStyle(span.Style)
		if !resolved.Equal(style) {
			t.Errorf("span style = %+v, want %+v", resolved, style)
		}
	}
}

func TestCommandFuzzyRanking(t *testing.T) {
	callback := func() {}
	names := []string{"abc", "abd", "xyz", "a b c", "alpha beta", "quit", "Quit", "change theme", "themes", "theme", "toggle dark", "help"}
	// Expected scores from the Python textual 8.2.8 oracle (textual.fuzzy.Matcher).
	expected := map[string]map[string]float64{
		"ab":    {"abc": 9.0, "abd": 9.0, "a b c": 5.0, "alpha beta": 5.0},
		"a":     {"abc": 6.0, "abd": 6.0, "a b c": 6.0, "alpha beta": 6.0, "change theme": 3.0, "toggle dark": 3.0},
		"q":     {"quit": 6.0, "Quit": 6.0},
		"quit":  {"quit": 20.0, "Quit": 20.0},
		"th":    {"change theme": 9.0, "themes": 9.0, "theme": 9.0},
		"theme": {"change theme": 18.0, "themes": 18.0, "theme": 24.0},
		"abc":   {"abc": 16.0, "a b c": 6.666666666666667},
		"zzz":   {},
	}

	items := make([]CommandListItem, len(names))
	for index, name := range names {
		items[index] = NewSimpleCommand(name, callback)
	}
	provider, err := NewSimpleProvider(nil, items)
	if err != nil {
		t.Fatalf("NewSimpleProvider: %v", err)
	}
	provider.Bind(nil, nil)
	provider.Base().PostInit(provider)
	provider.Base().WaitInit(context.Background())

	for query, want := range expected {
		t.Run("query_"+query, func(t *testing.T) {
			hits := collectHits(provider.Base().SearchHits(context.Background(), provider, query))
			if len(hits) != len(want) {
				t.Fatalf("len(hits) = %d, want %d (%v)", len(hits), len(want), hitTexts(hits))
			}
			for _, hit := range hits {
				expectedScore, ok := want[hit.HitText()]
				if !ok {
					t.Errorf("unexpected hit %q", hit.HitText())
					continue
				}
				if diff := hit.HitScore() - expectedScore; diff > 1e-9 || diff < -1e-9 {
					t.Errorf("score(%q) = %v, want %v", hit.HitText(), hit.HitScore(), expectedScore)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// ProviderBase lifecycle
// ---------------------------------------------------------------------------

func TestCommandProviderLifecycle(t *testing.T) {
	screen := &commandTestScreen{FocusedWidget: "focused-widget"}
	app := newCommandTestApp(screen)
	screen.app = app
	provider := newCommandTestProvider(screen, nil)

	if provider.Screen() != screen {
		t.Errorf("Screen() = %v, want %v", provider.Screen(), screen)
	}
	if provider.App() != app {
		t.Errorf("App() = %v, want %v", provider.App(), app)
	}
	if provider.Focused() != "focused-widget" {
		t.Errorf("Focused() = %v, want focused-widget", provider.Focused())
	}
	if provider.Base() != provider.ProviderBase {
		t.Error("Base() did not return the embedded ProviderBase")
	}

	// Before PostInit, WaitInit reports failure and SearchHits yields nothing.
	if provider.WaitInit(context.Background()) {
		t.Error("WaitInit() before PostInit = true, want false")
	}

	provider.Base().PostInit(provider)
	if !provider.WaitInit(context.Background()) {
		t.Fatal("WaitInit() = false, want true")
	}
	if provider.StartupCalls() != 1 {
		t.Errorf("StartupCalls() = %d, want 1", provider.StartupCalls())
	}
	if !provider.InitSuccess() || provider.InitError() != nil {
		t.Errorf("InitSuccess() = %v, InitError() = %v", provider.InitSuccess(), provider.InitError())
	}

	// PostInit is idempotent.
	provider.Base().PostInit(provider)
	provider.WaitInit(context.Background())
	if provider.StartupCalls() != 1 {
		t.Errorf("StartupCalls() after second PostInit = %d, want 1", provider.StartupCalls())
	}

	// ShutdownProvider calls Shutdown.
	if err := provider.Base().ShutdownProvider(context.Background(), provider); err != nil {
		t.Errorf("ShutdownProvider returned error: %v", err)
	}
	if provider.ShutdownCalls() != 1 {
		t.Errorf("ShutdownCalls() = %d, want 1", provider.ShutdownCalls())
	}

	// Default ProviderBase methods.
	base := NewProviderBase(nil, nil)
	if err := base.Startup(context.Background()); err != nil {
		t.Errorf("Startup() = %v, want nil", err)
	}
	if err := base.Shutdown(context.Background()); err != nil {
		t.Errorf("Shutdown() = %v, want nil", err)
	}
	if hits := collectHits(base.Search(context.Background(), "q")); len(hits) != 0 {
		t.Errorf("default Search yielded %d hits", len(hits))
	}
	if hits := collectHits(base.Discover(context.Background())); len(hits) != 0 {
		t.Errorf("default Discover yielded %d hits", len(hits))
	}
	if base.Screen() != nil || base.App() != nil || base.Focused() != nil {
		t.Error("empty ProviderBase should have nil screen/app/focused")
	}
}

func TestCommandProviderStartupFailure(t *testing.T) {
	startupErr := errors.New("startup boom")
	provider := newCommandTestProvider(nil, nil)
	provider.startupFn = func(ctx context.Context) error { return startupErr }
	provider.searchFn = func(ctx context.Context, query string) Hits {
		return func(yield func(CommandHit) bool) { yield(NewHit(1, "should not appear", func() {})) }
	}
	provider.Base().PostInit(provider)
	if provider.WaitInit(context.Background()) {
		t.Fatal("WaitInit() = true, want false after startup error")
	}
	if !errors.Is(provider.InitError(), startupErr) {
		t.Errorf("InitError() = %v, want %v", provider.InitError(), startupErr)
	}
	if hits := collectHits(provider.Base().SearchHits(context.Background(), provider, "x")); len(hits) != 0 {
		t.Errorf("SearchHits after failed startup yielded %d hits, want 0", len(hits))
	}
}

func TestCommandProviderStartupPanicIsRecorded(t *testing.T) {
	provider := newCommandTestProvider(nil, nil)
	provider.startupFn = func(ctx context.Context) error { panic("startup panic") }
	provider.Base().PostInit(provider)
	if provider.WaitInit(context.Background()) {
		t.Fatal("WaitInit() = true, want false after startup panic")
	}
	if provider.InitError() == nil || !strings.Contains(provider.InitError().Error(), "startup panic") {
		t.Errorf("InitError() = %v, want startup panic", provider.InitError())
	}
}

func TestCommandProviderWaitInitBlocksUntilStartupCompletes(t *testing.T) {
	release := make(chan struct{})
	provider := newCommandTestProvider(nil, nil)
	provider.startupFn = func(ctx context.Context) error {
		<-release
		return nil
	}
	provider.Base().PostInit(provider)

	done := make(chan bool, 1)
	go func() { done <- provider.WaitInit(context.Background()) }()

	select {
	case <-done:
		t.Fatal("WaitInit returned before startup completed")
	case <-time.After(20 * time.Millisecond):
	}

	close(release)
	select {
	case success := <-done:
		if !success {
			t.Error("WaitInit() = false, want true")
		}
	case <-time.After(time.Second):
		t.Fatal("WaitInit did not return after startup completed")
	}
}

func TestCommandProviderWaitInitCancelledContext(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	provider := newCommandTestProvider(nil, nil)
	provider.startupFn = func(ctx context.Context) error {
		<-release
		return nil
	}
	provider.Base().PostInit(provider)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if provider.WaitInit(ctx) {
		t.Error("WaitInit with cancelled context = true, want false")
	}
}

func TestCommandProviderSearchHitsDispatchesSearchOrDiscover(t *testing.T) {
	provider := newCommandTestProvider(nil, nil)
	var searched, discovered []string
	provider.searchFn = func(ctx context.Context, query string) Hits {
		searched = append(searched, query)
		return func(yield func(CommandHit) bool) {
			yield(nil) // nil hits are skipped
			yield(NewHit(1, "hit-"+query, func() {}))
		}
	}
	provider.discoverFn = func(ctx context.Context) Hits {
		discovered = append(discovered, "discover")
		return func(yield func(CommandHit) bool) {
			yield(NewDiscoveryHit("discovered", func() {}))
		}
	}
	provider.Base().PostInit(provider)

	hits := collectHits(provider.Base().SearchHits(context.Background(), provider, "abc"))
	if len(hits) != 1 || hits[0].HitText() != "hit-abc" {
		t.Errorf("search hits = %v, want [hit-abc]", hitTexts(hits))
	}
	if len(searched) != 1 || searched[0] != "abc" {
		t.Errorf("searched = %v, want [abc]", searched)
	}
	if len(discovered) != 0 {
		t.Errorf("discovered = %v, want empty", discovered)
	}

	hits = collectHits(provider.Base().SearchHits(context.Background(), provider, ""))
	if len(hits) != 1 || hits[0].HitText() != "discovered" {
		t.Errorf("discovery hits = %v, want [discovered]", hitTexts(hits))
	}
	if len(discovered) != 1 {
		t.Errorf("discovered = %v, want one call", discovered)
	}
}

func TestCommandProviderMatcher(t *testing.T) {
	style := NewStyle(WithStyleUnderline(true))
	provider := newCommandTestProvider(nil, &style)
	matcher := provider.Matcher("ab")
	if matcher.Match("abc") != 9.0 {
		t.Errorf("Match(abc) = %v, want 9.0", matcher.Match("abc"))
	}
	content := matcher.Highlight("abc")
	spans := content.Spans()
	if len(spans) != 2 {
		t.Fatalf("len(spans) = %d, want 2", len(spans))
	}
	if resolved := contentResolveStyle(spans[0].Style); !resolved.Equal(style) {
		t.Errorf("span style = %+v, want %+v", resolved, style)
	}

	// Case sensitivity flag. As in Python textual 8.2.8, Matcher.case_sensitive
	// is recorded but the underlying FuzzySearch is always case-insensitive.
	matcher = provider.Matcher("AB", true)
	if !matcher.CaseSensitive() {
		t.Error("CaseSensitive() = false, want true")
	}
	if matcher.Match("abc") != 9.0 {
		t.Errorf("Match(abc) = %v, want 9.0", matcher.Match("abc"))
	}
	if matcher.Match("ABC") != 9.0 {
		t.Errorf("Match(ABC) = %v, want 9.0", matcher.Match("ABC"))
	}
}

func TestCommandProviderSourceItems(t *testing.T) {
	factory := ProviderFactory(commandTestProviderFactory)
	source := ProviderSource{factory, "other"}

	items := commandProviderSourceItems(source)
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if reflect.ValueOf(items[0]).Pointer() != reflect.ValueOf(factory).Pointer() || items[1] != any("other") {
		t.Errorf("items = %v", items)
	}
	if got := commandProviderSourceItems(nil); got != nil {
		t.Errorf("nil source = %v, want nil", got)
	}
	// The returned slice is a copy: mutating it does not change the source.
	items[0] = nil
	if source[0] == nil {
		t.Error("commandProviderSourceItems did not return a copy")
	}
}

func TestCommandProviderDedupe(t *testing.T) {
	// A named top-level factory is de-duplicated.
	first := ProviderFactory(commandTestProviderFactory)
	second := ProviderFactory(commandTestProviderFactory)
	items := commandDedupeProviderItems([]any{first, second})
	if len(items) != 1 {
		t.Errorf("deduped named factory len = %d, want 1", len(items))
	}

	// Closures cannot be compared; they are kept.
	closureA := ProviderFactory(func(screen any, matchStyle *Style) Provider { return newCommandTestProvider(screen, matchStyle) })
	closureB := ProviderFactory(func(screen any, matchStyle *Style) Provider { return newCommandTestProvider(screen, matchStyle) })
	items = commandDedupeProviderItems([]any{closureA, closureB})
	if len(items) != 2 {
		t.Errorf("deduped closures len = %d, want 2", len(items))
	}

	// Provider instances are de-duplicated by pointer.
	provider := newCommandTestProvider(nil, nil)
	items = commandDedupeProviderItems([]any{provider, provider})
	if len(items) != 1 {
		t.Errorf("deduped provider instances len = %d, want 1", len(items))
	}
}

func TestCommandInstantiateProvider(t *testing.T) {
	screen := &commandTestScreen{}
	style := NewStyle(WithStyleBold(true))

	// Factory.
	provider := commandInstantiateProvider(commandTestProviderFactory, screen, &style)
	testProvider, ok := provider.(*commandTestProvider)
	if !ok {
		t.Fatalf("factory produced %T, want *commandTestProvider", provider)
	}
	if testProvider.Screen() != screen {
		t.Error("factory provider screen not set")
	}
	if testProvider.MatchStyle() == nil || !testProvider.MatchStyle().Equal(style) {
		t.Errorf("factory provider match style = %v", testProvider.MatchStyle())
	}

	// Provider instance (bound to the screen).
	instance := newCommandTestProvider(nil, nil)
	provider = commandInstantiateProvider(instance, screen, &style)
	if provider != instance {
		t.Error("instance provider should be returned unchanged")
	}
	if instance.Screen() != screen {
		t.Error("instance screen not updated")
	}

	// SimpleProvider instance is bound via Bind.
	simple, err := NewSimpleProvider(nil, []CommandListItem{NewSimpleCommand("x", func() {})})
	if err != nil {
		t.Fatalf("NewSimpleProvider: %v", err)
	}
	bound := commandInstantiateProvider(simple, screen, &style)
	if bound != Provider(simple) {
		t.Error("SimpleProvider should be returned bound")
	}
	if simple.Screen() != screen {
		t.Error("SimpleProvider screen not set")
	}

	// Lazy factories.
	lazy := func() ProviderFactory { return commandTestProviderFactory }
	if provider := commandInstantiateProvider(lazy, screen, nil); provider == nil {
		t.Error("lazy factory returned nil provider")
	}
	if provider := commandInstantiateProvider(func() Provider { return newCommandTestProvider(nil, nil) }, screen, nil); provider == nil {
		t.Error("lazy provider returned nil")
	}

	// Unknown items produce nil.
	if provider := commandInstantiateProvider("unknown", screen, nil); provider != nil {
		t.Errorf("unknown item produced %T, want nil", provider)
	}
	if provider := commandInstantiateProvider(nil, screen, nil); provider != nil {
		t.Errorf("nil item produced %T, want nil", provider)
	}
}

// commandTestClassProvider exercises the ProviderClass interface.
type commandTestClassProvider struct{}

func (commandTestClassProvider) NewProvider(screen any, matchStyle *Style) Provider {
	return newCommandTestProvider(screen, matchStyle)
}

func TestCommandProviderClass(t *testing.T) {
	screen := &commandTestScreen{}
	provider := commandInstantiateProvider(commandTestClassProvider{}, screen, nil)
	if provider == nil {
		t.Fatal("ProviderClass produced nil")
	}
	if provider.Screen() != screen {
		t.Error("ProviderClass provider screen not set")
	}
}

// ---------------------------------------------------------------------------
// System commands adapter
// ---------------------------------------------------------------------------

// commandTestSystemApp is a fake app providing system commands.
type commandTestSystemApp struct {
	*commandTestApp
	commands []SystemCommandEntry
}

func (a *commandTestSystemApp) GetSystemCommands(screen any) []SystemCommandEntry {
	return a.commands
}

func TestCommandSystemCommandsAdapter(t *testing.T) {
	called := ""
	app := &commandTestSystemApp{
		commandTestApp: newCommandTestApp(nil),
		commands: []SystemCommandEntry{
			{Title: "Quit", Help: "Quit the app", Callback: func() { called = "quit" }, Discover: true},
			{Title: "Theme", Help: "Change theme", Callback: func() {}, Discover: false},
			{Title: "Bell", Help: "", Callback: func() {}, Discover: true},
		},
	}
	screen := &commandTestScreen{app: app}
	app.screen = screen

	factory := NewSystemCommandsProviderFactory()
	style := NewStyle(WithStyleItalic(true))
	provider := factory(screen, &style)
	if provider == nil {
		t.Fatal("factory returned nil")
	}
	if provider.MatchStyle() == nil || !provider.MatchStyle().Equal(style) {
		t.Errorf("MatchStyle() = %v, want %v", provider.MatchStyle(), style)
	}
	if provider.App() != any(app) {
		t.Errorf("provider.App() = %T, want *commandTestSystemApp", provider.App())
	}

	provider.Base().PostInit(provider)
	if !provider.Base().WaitInit(context.Background()) {
		t.Fatal("adapter init failed")
	}

	// Discovery: sorted by title, only discoverable commands.
	discovered := collectHits(provider.Base().SearchHits(context.Background(), provider, ""))
	if len(discovered) != 2 {
		t.Fatalf("len(discovered) = %d, want 2 (%v)", len(discovered), hitTexts(discovered))
	}
	if discovered[0].HitText() != "Bell" || discovered[1].HitText() != "Quit" {
		t.Errorf("discovered texts = %v, want [Bell Quit]", hitTexts(discovered))
	}
	if !discovered[0].IsDiscovery() {
		t.Error("system discovery hit is not a DiscoveryHit")
	}
	if discovered[1].HitHelp() == nil || *discovered[1].HitHelp() != "Quit the app" {
		t.Errorf("Quit help = %v", discovered[1].HitHelp())
	}

	// Search.
	hits := collectHits(provider.Base().SearchHits(context.Background(), provider, "quit"))
	if len(hits) != 1 {
		t.Fatalf("len(hits) = %d, want 1 (%v)", len(hits), hitTexts(hits))
	}
	if hits[0].HitText() != "Quit" {
		t.Errorf("hit text = %q, want Quit", hits[0].HitText())
	}
	if hits[0].HitScore() != 20.0 {
		t.Errorf("hit score = %v, want 20.0", hits[0].HitScore())
	}
	if hits[0].HitHelp() == nil || *hits[0].HitHelp() != "Quit the app" {
		t.Errorf("hit help = %v, want 'Quit the app'", hits[0].HitHelp())
	}
	if _, ok := hits[0].HitPrompt().(*Content); !ok {
		t.Errorf("hit prompt is %T, want *Content", hits[0].HitPrompt())
	}
	// Invoke the callback.
	if fn, ok := hits[0].HitCallback().(func()); ok {
		fn()
	}
	if called != "quit" {
		t.Errorf("callback called = %q, want quit", called)
	}

	// AsCommandProvider wraps an existing provider.
	existing := NewSystemCommandsProvider(app, screen)
	adapter := AsCommandProvider(existing)
	if adapter == nil || adapter.Base() == nil {
		t.Fatal("AsCommandProvider returned nil")
	}
	adapter.Base().PostInit(adapter)
	adapter.Base().WaitInit(context.Background())
	if hits := collectHits(adapter.Base().SearchHits(context.Background(), adapter, "bell")); len(hits) != 1 {
		t.Errorf("AsCommandProvider search hits = %d, want 1", len(hits))
	}
}

// ---------------------------------------------------------------------------
// Command / CommandList
// ---------------------------------------------------------------------------

func TestCommandCommand(t *testing.T) {
	callback := func() {}
	hitA := NewHit(1, "alpha", callback)
	hitB := NewHit(2, "beta", callback)
	hitC := NewHit(1, "gamma", callback)

	command := NewCommand(NewContent("prompt"), hitA, WithCommandID("0"), WithCommandDisabled(true))
	if command.Prompt.(*Content).Plain() != "prompt" {
		t.Errorf("Prompt = %v", command.Prompt)
	}
	if command.Hit == nil || command.Hit.HitText() != "alpha" {
		t.Errorf("Hit = %v", command.Hit)
	}
	if command.CommandID() != "0" {
		t.Errorf("CommandID() = %q, want 0", command.CommandID())
	}
	if command.ID == nil || *command.ID != "0" {
		t.Errorf("ID = %v, want 0", command.ID)
	}
	if !command.Disabled {
		t.Error("Disabled = false, want true")
	}
	if command.HitScore() != 1 {
		t.Errorf("HitScore() = %v, want 1", command.HitScore())
	}

	// Default options.
	plain := NewCommand("p", hitA)
	if plain.ID != nil {
		t.Errorf("default ID = %v, want nil", plain.ID)
	}
	if plain.CommandID() != "" {
		t.Errorf("default CommandID() = %q, want empty", plain.CommandID())
	}
	if plain.Disabled {
		t.Error("default Disabled = true")
	}

	// Comparison follows the hit.
	if !command.Less(NewCommand("p", hitB)) {
		t.Error("Less(score 2) = false, want true")
	}
	if command.Less(NewCommand("p", hitC)) {
		t.Error("Less(score 1) = true, want false")
	}
	if !command.Equal(NewCommand("p", hitC)) {
		t.Error("Equal(score 1) = false, want true")
	}
	if command.Equal(NewCommand("p", hitB)) {
		t.Error("Equal(score 2) = true, want false")
	}
	var nilCommand *Command
	if nilCommand.HitScore() != 0 || nilCommand.CommandID() != "" || nilCommand.Less(command) || nilCommand.Equal(command) {
		t.Error("nil command accessors returned unexpected values")
	}
	if nilCommand.Equal(nil) != true {
		t.Error("nil command should equal nil")
	}
}

// ---------------------------------------------------------------------------
// CommandList
// ---------------------------------------------------------------------------

func TestCommandListOptions(t *testing.T) {
	list := NewCommandList()
	if list.OptionCount() != 0 {
		t.Errorf("OptionCount() = %d, want 0", list.OptionCount())
	}
	if list.Highlighted() != nil {
		t.Errorf("Highlighted() = %v, want nil", list.Highlighted())
	}
	if list.HighlightedOption() != nil {
		t.Error("HighlightedOption() should be nil")
	}

	callback := func() {}
	first := NewCommand("first", NewHit(1, "first", callback), WithCommandID("0"))
	second := NewCommand("second", NewHit(1, "second", callback), WithCommandID("1"))
	third := NewCommand("third", NewHit(1, "third", callback), WithCommandID("2"))
	disabled := NewCommand("disabled", NewHit(1, "disabled", callback), WithCommandID("d"), WithCommandDisabled(true))

	list.AddOptions(first, second, third, disabled)
	if list.OptionCount() != 4 {
		t.Fatalf("OptionCount() = %d, want 4", list.OptionCount())
	}
	if got := list.Options(); len(got) != 4 || got[0] != first || got[3] != disabled {
		t.Errorf("Options() = %v", got)
	}
	if got, err := list.GetOption("1"); err != nil || got != second {
		t.Errorf("GetOption(1) = (%v, %v), want second", got, err)
	}
	if index, err := list.GetOptionIndex("2"); err != nil || index != 2 {
		t.Errorf("GetOptionIndex(2) = (%d, %v), want 2", index, err)
	}
	if got, err := list.GetOptionAtIndex(3); err != nil || got != disabled {
		t.Errorf("GetOptionAtIndex(3) = (%v, %v), want disabled", got, err)
	}
	if got, err := list.GetOptionAtIndex(-1); err != nil || got != disabled {
		t.Errorf("GetOptionAtIndex(-1) = (%v, %v), want disabled", got, err)
	}
	if _, err := list.GetOption("missing"); err == nil {
		t.Error("GetOption(missing) returned no error")
	} else if _, ok := errors.AsType[*CommandOptionDoesNotExistError](err); !ok {
		t.Errorf("GetOption error type = %T, want *CommandOptionDoesNotExistError", err)
	}
	if _, err := list.GetOptionAtIndex(10); err == nil {
		t.Error("GetOptionAtIndex(10) returned no error")
	}
	if _, err := list.GetOptionAtIndex(-10); err == nil {
		t.Error("GetOptionAtIndex(-10) returned no error")
	}

	// AddOption appends and wraps non-commands.
	list.AddOption("wrapped prompt")
	if list.OptionCount() != 5 {
		t.Fatalf("OptionCount() after AddOption = %d, want 5", list.OptionCount())
	}
	if wrapped, err := list.GetOptionAtIndex(4); err != nil || wrapped.Prompt != "wrapped prompt" {
		t.Errorf("wrapped option = (%v, %v)", wrapped, err)
	}

	// RemoveOption removes by ID and updates indices.
	if _, err := list.RemoveOption("1"); err != nil {
		t.Fatalf("RemoveOption(1): %v", err)
	}
	if list.OptionCount() != 4 {
		t.Errorf("OptionCount() after remove = %d, want 4", list.OptionCount())
	}
	if _, err := list.GetOption("1"); err == nil {
		t.Error("removed option still accessible")
	}
	if index, err := list.GetOptionIndex("2"); err != nil || index != 1 {
		t.Errorf("GetOptionIndex(2) after removal = (%d, %v), want 1", index, err)
	}
	if _, err := list.RemoveOption("missing"); err == nil {
		t.Error("RemoveOption(missing) returned no error")
	}
	if _, err := list.RemoveOptionAtIndex(100); err == nil {
		t.Error("RemoveOptionAtIndex(100) returned no error")
	}
	if _, err := list.RemoveOptionAtIndex(0); err != nil {
		t.Errorf("RemoveOptionAtIndex(0): %v", err)
	}
	if got := list.Options(); len(got) != 3 || got[0] != third {
		t.Errorf("Options() after removing index 0 = %v", got)
	}

	// SetOptions replaces.
	list.SetOptions(first, second)
	if list.OptionCount() != 2 {
		t.Errorf("OptionCount() after SetOptions = %d, want 2", list.OptionCount())
	}
	if got, _ := list.GetOptionAtIndex(0); got != first {
		t.Errorf("SetOptions did not replace options")
	}

	// ClearOptions.
	list.SetHighlighted(commandIntPtr(1))
	list.ClearOptions()
	if list.OptionCount() != 0 {
		t.Errorf("OptionCount() after ClearOptions = %d, want 0", list.OptionCount())
	}
	if list.Highlighted() != nil {
		t.Errorf("Highlighted() after ClearOptions = %v, want nil", list.Highlighted())
	}
	if _, err := list.GetOption("0"); err == nil {
		t.Error("ClearOptions did not clear the ID map")
	}
}

func TestCommandListDuplicateIDs(t *testing.T) {
	callback := func() {}
	first := NewCommand("first", NewHit(1, "first", callback), WithCommandID("dup"))
	second := NewCommand("second", NewHit(1, "second", callback), WithCommandID("dup"))
	other := NewCommand("other", NewHit(1, "other", callback), WithCommandID("other"))

	list := NewCommandList()
	if err := list.AddOptionsChecked(first, second); err == nil {
		t.Fatal("AddOptionsChecked with duplicate IDs returned no error")
	} else if _, ok := errors.AsType[*CommandDuplicateIDError](err); !ok {
		t.Errorf("error type = %T, want *CommandDuplicateIDError", err)
	}
	if list.OptionCount() != 0 {
		t.Errorf("OptionCount() after failed add = %d, want 0", list.OptionCount())
	}

	list.AddOptions(first)

	// AddOptionsChecked against an existing ID returns a wrapped error and
	// leaves the list usable.
	if err := list.AddOptionsChecked(other, NewCommand("again", NewHit(1, "again", callback), WithCommandID("dup"))); err == nil {
		t.Fatal("AddOptionsChecked against an existing ID returned no error")
	} else if _, ok := errors.AsType[*CommandDuplicateIDError](err); !ok {
		t.Errorf("error type = %T, want *CommandDuplicateIDError", err)
	}
	if list.OptionCount() == 0 {
		t.Error("OptionCount() = 0 after failed add, existing options were lost")
	}
	if _, err := list.GetOption("dup"); err != nil {
		t.Errorf("existing dup option lost after failed add: %v", err)
	}

	// AddOptions panics with *CommandDuplicateIDError, mirroring Python's
	// DuplicateID exception.
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("AddOptions did not panic on duplicate ID")
		}
		if _, ok := recovered.(*CommandDuplicateIDError); !ok {
			t.Errorf("panic value = %T, want *CommandDuplicateIDError", recovered)
		}
	}()
	list.AddOptions(second)
}

func TestCommandListHighlight(t *testing.T) {
	callback := func() {}
	list := NewCommandList(
		NewCommand("zero", NewHit(1, "zero", callback), WithCommandID("0")),
		NewCommand("one", NewHit(1, "one", callback), WithCommandID("1"), WithCommandDisabled(true)),
		NewCommand("two", NewHit(1, "two", callback), WithCommandID("2")),
	)
	if list.MessageQueueSize() != 0 {
		t.Fatalf("initial queue size = %d, want 0", list.MessageQueueSize())
	}

	// Validation clamps the index.
	list.SetHighlighted(commandIntPtr(10))
	if got := list.Highlighted(); got == nil || *got != 2 {
		t.Errorf("Highlighted() after clamp high = %v, want 2", got)
	}
	if list.MessageQueueSize() != 1 {
		t.Errorf("queue size after first highlight = %d, want 1", list.MessageQueueSize())
	}
	list.SetHighlighted(commandIntPtr(-5))
	if got := list.Highlighted(); got == nil || *got != 0 {
		t.Errorf("Highlighted() after clamp low = %v, want 0", got)
	}
	if list.MessageQueueSize() != 2 {
		t.Errorf("queue size after highlight change = %d, want 2", list.MessageQueueSize())
	}
	// Setting the same value does not post a message.
	list.SetHighlighted(commandIntPtr(0))
	if list.MessageQueueSize() != 2 {
		t.Errorf("queue size after unchanged highlight = %d, want 2", list.MessageQueueSize())
	}
	// Highlighting a disabled option does not post a message.
	list.SetHighlighted(commandIntPtr(1))
	if got := list.Highlighted(); got == nil || *got != 1 {
		t.Errorf("Highlighted() = %v, want 1", got)
	}
	if list.MessageQueueSize() != 2 {
		t.Errorf("queue size after disabled highlight = %d, want 2", list.MessageQueueSize())
	}
	if option := list.HighlightedOption(); option == nil || option.CommandID() != "1" {
		t.Errorf("HighlightedOption() = %v, want option 1", option)
	}

	// Check the posted highlighted message (a real OptionListOptionHighlighted).
	messages := drainCommandTestQueue(t, &list.MessagePump)
	if len(messages) != 2 {
		t.Fatalf("queued messages = %d, want 2", len(messages))
	}
	highlighted, ok := messages[1].(*OptionListOptionHighlighted)
	if !ok {
		t.Fatalf("message type = %T, want *OptionListOptionHighlighted", messages[1])
	}
	if highlighted.HandlerName() != "on_option_list_option_highlighted" {
		t.Errorf("handler name = %q", highlighted.HandlerName())
	}
	if highlighted.OptionList != &list.OptionList {
		t.Errorf("OptionList = %v, want embedded list", highlighted.OptionList)
	}
	if highlighted.OptionIndex != 0 {
		t.Errorf("OptionIndex = %d, want 0", highlighted.OptionIndex)
	}
	if highlighted.OptionID == nil || *highlighted.OptionID != "0" {
		t.Errorf("OptionID = %v, want 0", highlighted.OptionID)
	}
	if highlighted.Control() != &list.OptionList {
		t.Errorf("Control() = %v, want embedded list", highlighted.Control())
	}
	if command := list.CommandForOption(highlighted.Option); command == nil || command.CommandID() != "0" {
		t.Errorf("CommandForOption() = %v, want command 0", command)
	}

	// Empty list clears highlight.
	list.ClearOptions()
	list.SetHighlighted(commandIntPtr(0))
	if list.Highlighted() != nil {
		t.Errorf("Highlighted() on empty list = %v, want nil", list.Highlighted())
	}
}

func TestCommandListActions(t *testing.T) {
	callback := func() {}
	newList := func() *CommandList {
		return NewCommandList(
			NewCommand("zero", NewHit(1, "zero", callback), WithCommandID("0")),
			NewCommand("one", NewHit(1, "one", callback), WithCommandID("1"), WithCommandDisabled(true)),
			NewCommand("two", NewHit(1, "two", callback), WithCommandID("2")),
			NewCommand("three", NewHit(1, "three", callback), WithCommandID("3")),
		)
	}

	t.Run("cursor down and up skip disabled and wrap", func(t *testing.T) {
		list := newList()
		list.SetHighlighted(commandIntPtr(0))
		list.ActionCursorDown()
		if got := list.Highlighted(); got == nil || *got != 2 {
			t.Errorf("after down = %v, want 2", got)
		}
		list.ActionCursorDown()
		if got := list.Highlighted(); got == nil || *got != 3 {
			t.Errorf("after second down = %v, want 3", got)
		}
		list.ActionCursorDown()
		if got := list.Highlighted(); got == nil || *got != 0 {
			t.Errorf("after wrap down = %v, want 0", got)
		}
		list.ActionCursorUp()
		if got := list.Highlighted(); got == nil || *got != 3 {
			t.Errorf("after wrap up = %v, want 3", got)
		}
		list.ActionCursorUp()
		if got := list.Highlighted(); got == nil || *got != 2 {
			t.Errorf("after up = %v, want 2", got)
		}
	})

	t.Run("cursor movement from nil highlight", func(t *testing.T) {
		list := newList()
		list.ActionCursorDown()
		if got := list.Highlighted(); got == nil || *got != 0 {
			t.Errorf("down from nil = %v, want 0", got)
		}
		list = newList()
		list.ActionCursorUp()
		if got := list.Highlighted(); got == nil || *got != 3 {
			t.Errorf("up from nil = %v, want 3", got)
		}
	})

	t.Run("first and last", func(t *testing.T) {
		list := newList()
		list.ActionFirst()
		if got := list.Highlighted(); got == nil || *got != 0 {
			t.Errorf("first = %v, want 0", got)
		}
		list.ActionLast()
		if got := list.Highlighted(); got == nil || *got != 3 {
			t.Errorf("last = %v, want 3", got)
		}
	})

	t.Run("page actions", func(t *testing.T) {
		// Page actions from a nil highlight select the first / last enabled
		// option.
		list := newList()
		list.ActionPageDown()
		if got := list.Highlighted(); got == nil || *got != 3 {
			t.Errorf("page down from nil = %v, want 3", got)
		}
		list = newList()
		list.ActionPageUp()
		if got := list.Highlighted(); got == nil || *got != 0 {
			t.Errorf("page up from nil = %v, want 0", got)
		}
		// With a highlight, page actions move the highlight to a valid enabled
		// option.
		list.ActionPageDown()
		if got := list.Highlighted(); got == nil || *got < 0 || *got > 3 || *got == 1 {
			t.Errorf("page down from 0 = %v, want a valid enabled option", got)
		}
	})

	t.Run("select posts only for enabled options", func(t *testing.T) {
		list := newList()
		list.ActionSelect() // nil highlight
		if list.MessageQueueSize() != 0 {
			t.Errorf("select with no highlight queued %d messages", list.MessageQueueSize())
		}
		list.SetHighlighted(commandIntPtr(0))
		before := list.MessageQueueSize()
		list.ActionSelect()
		if list.MessageQueueSize() != before+1 {
			t.Errorf("select queued %d messages, want 1", list.MessageQueueSize()-before)
		}
		messages := drainCommandTestQueue(t, &list.MessagePump)
		last := messages[len(messages)-1]
		selected, ok := last.(*OptionListOptionSelected)
		if !ok {
			t.Fatalf("last message type = %T, want *OptionListOptionSelected", last)
		}
		if selected.HandlerName() != "on_option_list_option_selected" {
			t.Errorf("handler name = %q", selected.HandlerName())
		}
		if selected.OptionIndex != 0 || selected.OptionID == nil || *selected.OptionID != "0" {
			t.Errorf("selected message = index %d id %v", selected.OptionIndex, selected.OptionID)
		}
		// Disabled option: no message.
		list.SetHighlighted(commandIntPtr(1))
		before = list.MessageQueueSize()
		list.ActionSelect()
		if list.MessageQueueSize() != before {
			t.Error("selecting a disabled option queued a message")
		}
	})
}

func TestCommandListHighlightRevalidatedOnRemove(t *testing.T) {
	callback := func() {}
	list := NewCommandList(
		NewCommand("zero", NewHit(1, "zero", callback), WithCommandID("0")),
		NewCommand("one", NewHit(1, "one", callback), WithCommandID("1")),
		NewCommand("two", NewHit(1, "two", callback), WithCommandID("2")),
	)
	list.SetHighlighted(commandIntPtr(2))
	if _, err := list.RemoveOption("0"); err != nil {
		t.Fatalf("RemoveOption: %v", err)
	}
	if got := list.Highlighted(); got == nil || *got != 1 {
		t.Errorf("Highlighted() after removing earlier option = %v, want 1", got)
	}
}

func drainCommandTestQueue(t *testing.T, pump *MessagePump) []MessageItem {
	t.Helper()
	var messages []MessageItem
	for pump.MessageQueueSize() > 0 {
		message, err := pump.getMessage()
		if err != nil {
			t.Fatalf("getMessage: %v", err)
		}
		messages = append(messages, message)
	}
	return messages
}

// ---------------------------------------------------------------------------
// Command palette messages and class configuration
// ---------------------------------------------------------------------------

func TestCommandPaletteMessages(t *testing.T) {
	tests := []struct {
		name     string
		message  MessageItem
		wantName string
	}{
		{"opened", NewCommandPaletteOpened(), "on_command_palette_opened"},
		{"closed", NewCommandPaletteClosed(true), "on_command_palette_closed"},
		{"option highlighted", NewCommandPaletteOptionHighlighted(nil), "on_command_palette_option_highlighted"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.message.HandlerName(); got != test.wantName {
				t.Errorf("HandlerName() = %q, want %q", got, test.wantName)
			}
		})
	}
	closed := NewCommandPaletteClosed(true)
	if !closed.OptionSelected {
		t.Error("OptionSelected = false, want true")
	}
	if NewCommandPaletteClosed(false).OptionSelected {
		t.Error("NewCommandPaletteClosed(false).OptionSelected = true")
	}
	event := NewCommandPaletteOpened()
	highlighted := NewCommandPaletteOptionHighlighted(event)
	if highlighted.HighlightedEvent != event {
		t.Errorf("HighlightedEvent = %v, want event", highlighted.HighlightedEvent)
	}
	for _, message := range []MessageItem{NewCommandPaletteOpened(), NewCommandPaletteClosed(true), highlighted} {
		if !message.Bubble() {
			t.Errorf("%T.Bubble() = false, want true", message)
		}
	}
}

func TestCommandPaletteClassConfiguration(t *testing.T) {
	palette := NewCommandPalette()
	if got := palette.DefaultCSS(); got != CommandPaletteDefaultCSS {
		t.Errorf("DefaultCSS() != CommandPaletteDefaultCSS")
	}
	if !strings.Contains(CommandPaletteDefaultCSS, "CommandPalette.-ready") {
		t.Error("CommandPaletteDefaultCSS missing -ready rule")
	}
	if !strings.Contains(CommandPaletteDefaultCSS, ".command-palette--help-text") {
		t.Error("CommandPaletteDefaultCSS missing help-text rule")
	}
	classes := palette.GetComponentClasses()
	for _, name := range []string{"screen--selection", "command-palette--help-text", "command-palette--highlight"} {
		if _, ok := classes[name]; !ok {
			t.Errorf("component class %q not registered", name)
		}
	}
	if CommandPaletteAutoFocus != "CommandInput" {
		t.Errorf("CommandPaletteAutoFocus = %q", CommandPaletteAutoFocus)
	}

	bindings := palette.Bindings().ShownKeys()
	if len(bindings) != 1 || bindings[0].Key != "escape" {
		t.Errorf("shown bindings = %v, want only escape", bindings)
	}
	rawBindings := CommandPaletteBindings()
	if len(rawBindings) != 7 {
		t.Fatalf("len(CommandPaletteBindings()) = %d, want 7", len(rawBindings))
	}
	expected := []struct {
		key         string
		action      string
		description string
		show        bool
	}{
		{"ctrl+end, shift+end", "command_list('last')", "Go to bottom", false},
		{"ctrl+home, shift+home", "command_list('first')", "Go to top", false},
		{"down", "cursor_down", "Next command", false},
		{"escape", "escape", "Exit the command palette", true},
		{"pagedown", "command_list('page_down')", "Next page", false},
		{"pageup", "command_list('page_up')", "Previous page", false},
		{"up", "command_list('cursor_up')", "Previous command", false},
	}
	for index, raw := range rawBindings {
		binding, ok := raw.(Binding)
		if !ok {
			t.Fatalf("binding %d type = %T, want Binding", index, raw)
		}
		want := expected[index]
		if binding.Key != want.key || binding.Action != want.action || binding.Description != want.description || binding.Show != want.show {
			t.Errorf("binding %d = %+v, want %+v", index, binding, want)
		}
	}
	// The bindings are registered on the palette and resolvable by key.
	if got, err := palette.Bindings().GetBindingsForKey("escape"); err != nil || len(got) != 1 || got[0].Action != "escape" {
		t.Errorf("GetBindingsForKey(escape) = (%v, %v)", got, err)
	}
	if got, err := palette.Bindings().GetBindingsForKey("down"); err != nil || len(got) != 1 || got[0].Action != "cursor_down" {
		t.Errorf("GetBindingsForKey(down) = (%v, %v)", got, err)
	}

	// Widget default CSS constants.
	if NewCommandList().DefaultCSS() != CommandListDefaultCSS {
		t.Error("CommandList DefaultCSS mismatch")
	}
	if NewSearchIcon().DefaultCSS() != SearchIconDefaultCSS {
		t.Error("SearchIcon DefaultCSS mismatch")
	}
	if NewCommandInput().DefaultCSS() != CommandInputDefaultCSS {
		t.Error("CommandInput DefaultCSS mismatch")
	}
	if !strings.Contains(CommandListDefaultCSS, "CommandList.--visible") {
		t.Error("CommandListDefaultCSS missing --visible rule")
	}
}

func TestCommandPaletteConstructor(t *testing.T) {
	palette := NewCommandPalette()
	if palette.Placeholder() != CommandPaletteDefaultPlaceholder {
		t.Errorf("Placeholder() = %q, want %q", palette.Placeholder(), CommandPaletteDefaultPlaceholder)
	}
	if CommandPaletteDefaultPlaceholder != "Search for commands…" {
		t.Errorf("default placeholder = %q", CommandPaletteDefaultPlaceholder)
	}
	if !palette.RunOnSelect {
		t.Error("RunOnSelect = false, want true")
	}
	if !palette.HasClass("--textual-command-palette") {
		t.Errorf("palette classes = %v, want --textual-command-palette", palette.Classes())
	}
	if palette.AutoFocus == nil || *palette.AutoFocus != CommandPaletteAutoFocus {
		t.Errorf("AutoFocus = %v, want %q", palette.AutoFocus, CommandPaletteAutoFocus)
	}
	if selector := palette.DOMAutoFocus(); selector == nil || *selector != CommandPaletteAutoFocus {
		t.Errorf("DOMAutoFocus() = %v", selector)
	}
	if !palette.IsModal() {
		t.Error("palette IsModal() = false, want true (SystemModalScreen)")
	}
	if palette.InheritCSS() {
		t.Error("palette InheritCSS() = true, want false")
	}
	if base := palette.ScreenBase(); base == nil {
		t.Error("palette ScreenBase() = nil")
	}

	custom := NewCommandPalette(
		WithCommandPalettePlaceholder("Search themes…"),
		WithCommandPaletteID("--command-palette"),
		WithCommandPaletteName("palette"),
		WithCommandPaletteClasses("custom one"),
	)
	if custom.Placeholder() != "Search themes…" {
		t.Errorf("custom Placeholder = %q", custom.Placeholder())
	}
	if custom.ID() != "--command-palette" {
		t.Errorf("custom ID = %q", custom.ID())
	}
	if name := custom.Name(); name != "palette" {
		t.Errorf("custom Name = %q", name)
	}
	if !custom.HasClass("custom") || !custom.HasClass("one") || !custom.HasClass("--textual-command-palette") {
		t.Errorf("custom classes = %v", custom.Classes())
	}

	// RunOnSelect defaults from CommandPaletteRunOnSelect (Python's class
	// variable CommandPalette.run_on_select).
	saved := CommandPaletteRunOnSelect
	CommandPaletteRunOnSelect = false
	defer func() { CommandPaletteRunOnSelect = saved }()
	if NewCommandPalette().RunOnSelect {
		t.Error("RunOnSelect = true with CommandPaletteRunOnSelect = false")
	}
}

func TestCommandPaletteIsOpen(t *testing.T) {
	palette := NewCommandPalette()
	app := newCommandTestApp(palette)
	if !CommandPaletteIsOpen(app) {
		t.Error("CommandPaletteIsOpen(app with palette) = false, want true")
	}
	if !palette.IsOpen(app) {
		t.Error("palette.IsOpen(app) = false, want true")
	}
	other := newCommandTestApp(&commandTestScreen{})
	if CommandPaletteIsOpen(other) {
		t.Error("CommandPaletteIsOpen(other screen) = true, want false")
	}
	if CommandPaletteIsOpen(newCommandTestApp(nil)) {
		t.Error("CommandPaletteIsOpen(nil screen) = true, want false")
	}
	if CommandPaletteIsOpen(nil) {
		t.Error("CommandPaletteIsOpen(nil app) = true, want false")
	}
}

func TestCommandPaletteCompose(t *testing.T) {
	palette := NewCommandPalette(WithCommandPalettePlaceholder("Find..."))
	composed := palette.Compose()
	if len(composed) != 1 {
		t.Fatalf("len(Compose()) = %d, want 1", len(composed))
	}
	container, ok := composed[0].(*ComposeBlock)
	if !ok {
		t.Fatalf("container = %T, want *ComposeBlock", composed[0])
	}
	vertical, ok := container.Widget.(*Vertical)
	if !ok || vertical.ID() != "--container" {
		t.Fatalf("container widget = %T, want *Vertical #--container", container.Widget)
	}
	if len(container.Children) != 2 {
		t.Fatalf("container children = %d, want 2", len(container.Children))
	}
	inputRow, ok := container.Children[0].(*ComposeBlock)
	if !ok {
		t.Fatalf("input row = %T, want *ComposeBlock", container.Children[0])
	}
	horizontal, ok := inputRow.Widget.(*Horizontal)
	if !ok || horizontal.ID() != "--input" {
		t.Fatalf("input row widget = %T, want *Horizontal #--input", inputRow.Widget)
	}
	if len(inputRow.Children) != 2 {
		t.Fatalf("input row children = %d, want 2", len(inputRow.Children))
	}
	icon, ok := inputRow.Children[0].(*SearchIcon)
	if !ok {
		t.Fatalf("first input row child = %T, want *SearchIcon", inputRow.Children[0])
	}
	if icon.Icon() != "🔎" {
		t.Errorf("icon = %q", icon.Icon())
	}
	input, ok := inputRow.Children[1].(*CommandInput)
	if !ok {
		t.Fatalf("second input row child = %T, want *CommandInput", inputRow.Children[1])
	}
	if input.Placeholder() != "Find..." {
		t.Errorf("placeholder = %q, want Find...", input.Placeholder())
	}
	if input.SelectOnFocus {
		t.Error("CommandInput SelectOnFocus = true, want false")
	}

	results, ok := container.Children[1].(*ComposeBlock)
	if !ok {
		t.Fatalf("results = %T, want *ComposeBlock", container.Children[1])
	}
	resultsVertical, ok := results.Widget.(*Vertical)
	if !ok || resultsVertical.ID() != "--results" {
		t.Fatalf("results widget = %T, want *Vertical #--results", results.Widget)
	}
	if len(results.Children) != 2 {
		t.Fatalf("results children = %d, want 2", len(results.Children))
	}
	if _, ok := results.Children[0].(*CommandList); !ok {
		t.Errorf("first results child = %T, want *CommandList", results.Children[0])
	}
	if _, ok := results.Children[1].(*LoadingIndicator); !ok {
		t.Errorf("second results child = %T, want *LoadingIndicator", results.Children[1])
	}

	// When RunOnSelect is false a go button is composed after the input.
	noRunSaved := CommandPaletteRunOnSelect
	CommandPaletteRunOnSelect = false
	defer func() { CommandPaletteRunOnSelect = noRunSaved }()
	noRun := NewCommandPalette()
	noRunComposed := noRun.Compose()
	noRunContainer := noRunComposed[0].(*ComposeBlock)
	noRunRow := noRunContainer.Children[0].(*ComposeBlock)
	if len(noRunRow.Children) != 3 {
		t.Fatalf("no-run input row children = %d, want 3", len(noRunRow.Children))
	}
	button, ok := noRunRow.Children[2].(*Button)
	if !ok {
		t.Fatalf("go button = %T, want *Button", noRunRow.Children[2])
	}
	if button.Label().Plain() != "\u25b6" {
		t.Errorf("go button label = %q", button.Label().Plain())
	}
}

func TestCommandSearchIconAndInput(t *testing.T) {
	icon := NewSearchIcon()
	if icon.Icon() != "🔎" {
		t.Errorf("default icon = %q", icon.Icon())
	}
	if icon.Render() != "🔎" {
		t.Errorf("Render() = %v", icon.Render())
	}
	if icon.InheritCSS() {
		t.Error("SearchIcon.InheritCSS() = true, want false")
	}
	if icon.DOMCSSTypeName() != "SearchIcon" {
		t.Errorf("SearchIcon type name = %q", icon.DOMCSSTypeName())
	}
	custom := NewSearchIcon("X")
	if custom.Icon() != "X" || custom.Render() != "X" {
		t.Errorf("custom icon = %q", custom.Icon())
	}
	custom.SetIcon("Y")
	if custom.Icon() != "Y" {
		t.Errorf("SetIcon did not update icon: %q", custom.Icon())
	}
	var nilIcon *SearchIcon
	if nilIcon.Icon() != "" {
		t.Error("nil SearchIcon.Icon() = non-empty")
	}
	nilIcon.SetIcon("Z")

	input := NewCommandInput(WithCommandInputPlaceholder("search"), WithCommandInputValue("abc"))
	if input.Value() != "abc" {
		t.Errorf("Value() = %q, want abc", input.Value())
	}
	if input.Placeholder() != "search" {
		t.Errorf("Placeholder() = %q", input.Placeholder())
	}
	if input.CursorPosition() != 3 {
		t.Errorf("CursorPosition() = %d, want 3", input.CursorPosition())
	}
	if input.DOMCSSTypeName() != "CommandInput" {
		t.Errorf("type name = %q", input.DOMCSSTypeName())
	}
	if !input.SelectOnFocus {
		t.Error("default SelectOnFocus = false, want true")
	}
	quiet := NewCommandInput(WithCommandInputSelectOnFocus(false), WithCommandInputID("my-input"))
	if quiet.ID() != "my-input" {
		t.Errorf("ID() = %q, want my-input", quiet.ID())
	}
	if quiet.SelectOnFocus {
		t.Error("WithCommandInputSelectOnFocus(false) did not apply")
	}
	// Discard the InputChanged produced by the initial value.
	if initial := drainCommandTestQueue(t, &input.MessagePump); len(initial) != 1 {
		t.Fatalf("initial messages = %d, want 1", len(initial))
	}
	// Real Input value changes post InputChanged.
	if err := input.SetValue("abcd"); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	messages := drainCommandTestQueue(t, &input.MessagePump)
	if len(messages) != 1 {
		t.Fatalf("messages after SetValue = %d, want 1", len(messages))
	}
	changed, ok := messages[0].(*InputChanged)
	if !ok {
		t.Fatalf("message = %T, want *InputChanged", messages[0])
	}
	if changed.Value != "abcd" || changed.HandlerName() != "on_input_changed" {
		t.Errorf("changed = %+v", changed)
	}
	// ActionSubmit posts InputSubmitted.
	if err := input.ActionSubmit(); err != nil {
		t.Fatalf("ActionSubmit: %v", err)
	}
	messages = drainCommandTestQueue(t, &input.MessagePump)
	if len(messages) != 1 {
		t.Fatalf("messages after ActionSubmit = %d, want 1", len(messages))
	}
	submitted, ok := messages[0].(*InputSubmitted)
	if !ok {
		t.Fatalf("message = %T, want *InputSubmitted", messages[0])
	}
	if submitted.Value != "abcd" || submitted.HandlerName() != "on_input_submitted" {
		t.Errorf("submitted = %+v", submitted)
	}
}

func TestCommandPaletteProviderResolution(t *testing.T) {
	if got := NewCommandPalette().ProviderClasses(); len(got) != 0 {
		t.Errorf("ProviderClasses() without calling screen = %v, want empty", got)
	}

	app := newCommandTestApp(nil)
	screen := &commandTestScreen{app: app}
	app.screen = screen

	palette := NewCommandPalette()
	palette.SetCallingScreen(screen)
	if got := palette.ProviderClasses(); len(got) != 0 {
		t.Errorf("ProviderClasses() with no commands = %v, want empty", got)
	}

	simple, err := NewSimpleProvider(nil, []CommandListItem{NewSimpleCommand("x", func() {})})
	if err != nil {
		t.Fatalf("NewSimpleProvider: %v", err)
	}
	supplied := NewCommandPalette(WithCommandPaletteProviders(ProviderSource{simple}))
	supplied.SetCallingScreen(screen)
	if got := supplied.ProviderClasses(); len(got) != 1 {
		t.Errorf("supplied ProviderClasses() len = %d, want 1", len(got))
	}

	empty := NewCommandPalette(WithCommandPaletteProviders(ProviderSource{}))
	empty.SetCallingScreen(screen)
	if got := empty.ProviderClasses(); len(got) != 0 {
		t.Errorf("empty supplied ProviderClasses() = %v, want empty", got)
	}

	// A nil supplied list falls back to app/screen commands (fake screens do
	// not expose Screen.Commands, so only the app source contributes here).
	app.COMMANDS = ProviderSource{ProviderFactory(commandTestProviderFactory)}
	fallback := NewCommandPalette(WithCommandPaletteProviders(nil))
	fallback.SetCallingScreen(screen)
	if got := fallback.ProviderClasses(); len(got) != 1 {
		t.Errorf("nil supplied ProviderClasses() len = %d, want 1", len(got))
	}

	// Lazy provider source entries are kept as-is.
	lazy := ProviderSource{func() ProviderFactory { return commandTestProviderFactory }}
	lazyPalette := NewCommandPalette(WithCommandPaletteProviders(lazy))
	lazyPalette.SetCallingScreen(screen)
	if got := lazyPalette.ProviderClasses(); len(got) != 1 {
		t.Errorf("lazy ProviderClasses() len = %d, want 1", len(got))
	}
}

func TestCommandPaletteProviderClassesFromAppAndScreen(t *testing.T) {
	app := newCommandTestApp(nil)
	app.COMMANDS = ProviderSource{ProviderFactory(commandTestProviderFactory)}
	screen := NewScreen()
	screen.Commands = []any{ProviderFactory(commandTestProviderFactory)}
	screen.SetApp(app)
	app.screen = screen
	palette := NewCommandPalette()
	palette.SetCallingScreen(screen)
	// The same factory supplied by both the app and the screen is de-duplicated.
	if got := palette.ProviderClasses(); len(got) != 1 {
		t.Errorf("ProviderClasses() len = %d, want 1 (deduped app+screen)", len(got))
	}

	// Screen-level commands are included (Python: App.COMMANDS + Screen.COMMANDS).
	screen.Commands = []any{ProviderFactory(NewSystemCommandsProviderFactory())}
	if got := palette.ProviderClasses(); len(got) != 2 {
		t.Errorf("ProviderClasses() app+screen len = %d, want 2", len(got))
	}

	// Only screen commands.
	app.COMMANDS = nil
	if got := palette.ProviderClasses(); len(got) != 1 {
		t.Errorf("ProviderClasses() screen-only len = %d, want 1", len(got))
	}
}

func TestCommandPaletteRefreshCommandListSorting(t *testing.T) {
	palette := NewCommandPalette()
	list := NewCommandList()
	callback := func() {}
	commands := []*Command{
		NewCommand("low", NewHit(0.1, "low", callback), WithCommandID("low")),
		NewCommand("high", NewHit(0.9, "high", callback), WithCommandID("high")),
		NewCommand("mid", NewHit(0.5, "mid", callback), WithCommandID("mid")),
	}
	palette.RefreshCommandList(list, commands, true)
	if list.OptionCount() != 3 {
		t.Fatalf("OptionCount() = %d, want 3", list.OptionCount())
	}
	options := list.Options()
	if options[0].CommandID() != "high" || options[1].CommandID() != "mid" || options[2].CommandID() != "low" {
		t.Errorf("sorted order = %v", []string{options[0].CommandID(), options[1].CommandID(), options[2].CommandID()})
	}
	if highlighted := list.Highlighted(); highlighted == nil || *highlighted != 0 {
		t.Errorf("highlighted = %v, want 0", highlighted)
	}
	if !palette.ListVisible() || palette.HitCount() != 3 {
		t.Errorf("list visible=%t hitCount=%d, want true/3", palette.ListVisible(), palette.HitCount())
	}
	palette.RefreshCommandList(list, nil, false)
	if list.OptionCount() != 0 || palette.ListVisible() || palette.HitCount() != 0 {
		t.Errorf("after clearing: count=%d visible=%t hitCount=%d", list.OptionCount(), palette.ListVisible(), palette.HitCount())
	}
}

func TestCommandHitPointerOptions(t *testing.T) {
	text := "pointer text"
	help := "help"
	hit := NewHit(0.5, "display", func() {}, WithHitTextPtr(&text), WithHitHelpPtr(&help))
	if hit.HitText() != "pointer text" || hit.HitHelp() == nil || *hit.HitHelp() != "help" {
		t.Errorf("hit = %+v", hit)
	}
	text = "mutated"
	if hit.HitText() != "pointer text" {
		t.Error("WithHitTextPtr did not copy the string")
	}
	discovery := NewDiscoveryHit("display", func() {}, WithDiscoveryHitTextPtr(&text), WithDiscoveryHitHelpPtr(&help))
	if discovery.HitText() != "mutated" || discovery.HitHelp() == nil || *discovery.HitHelp() != "help" {
		t.Errorf("discovery = %+v", discovery)
	}
	text = "changed again"
	if discovery.HitText() != "mutated" {
		t.Error("WithDiscoveryHitTextPtr did not copy the string")
	}
}

func TestCommandHitPointerValues(t *testing.T) {
	scoreHit := Hit{Score: 0.25, MatchDisplay: "x"}
	if scoreHit.Prompt() != "x" || scoreHit.HitScore() != 0.25 || scoreHit.HitPrompt() != "x" || scoreHit.HitDisplay() != "x" {
		t.Errorf("value hit accessors = %+v", scoreHit)
	}
	if scoreHit.IsDiscovery() {
		t.Error("Hit.IsDiscovery() = true")
	}
	if scoreHit.HitText() != "x" {
		t.Errorf("HitText() = %q", scoreHit.HitText())
	}
	pointerHit := &Hit{Score: 1, MatchDisplay: "y"}
	if got := commandHitValue(pointerHit); got == nil || got.HitText() != "y" {
		t.Errorf("commandHitValue(*Hit) = %v", got)
	}
	discovery := &DiscoveryHit{Display: "d"}
	if got := commandHitValue(discovery); got == nil || got.HitText() != "d" {
		t.Errorf("commandHitValue(*DiscoveryHit) = %v", got)
	}
	if got := commandHitValue((*Hit)(nil)); got != nil {
		t.Errorf("commandHitValue(nil *Hit) = %v", got)
	}
	if got := commandHitValue((*DiscoveryHit)(nil)); got != nil {
		t.Errorf("commandHitValue(nil *DiscoveryHit) = %v", got)
	}
	if got := commandHitScore(nil); got != 0 {
		t.Errorf("commandHitScore(nil) = %v", got)
	}
	discoveryValue := DiscoveryHit{Display: "z"}
	if discoveryValue.Prompt() != "z" || discoveryValue.Score() != 0 || discoveryValue.HitScore() != 0 ||
		discoveryValue.HitPrompt() != "z" || discoveryValue.HitDisplay() != "z" || discoveryValue.HitText() != "z" || !discoveryValue.IsDiscovery() {
		t.Errorf("discovery accessors = %+v", discoveryValue)
	}
}

func TestCommandSimpleProviderCall(t *testing.T) {
	provider, err := NewSimpleProvider(nil, []CommandListItem{NewSimpleCommand("hello", func() {})})
	if err != nil {
		t.Fatalf("NewSimpleProvider: %v", err)
	}
	screen := &commandTestScreen{}
	style := NewStyle(WithStyleBold(true))
	bound := provider.Call(screen, &style)
	if bound == nil || provider.Screen() != screen {
		t.Errorf("Call did not bind provider")
	}
	if provider.MatchStyle() == nil || !provider.MatchStyle().Equal(style) {
		t.Errorf("MatchStyle() = %v", provider.MatchStyle())
	}
	if provider.Commands()[0].Name != "hello" {
		t.Errorf("Commands() = %+v", provider.Commands())
	}
}

func TestCommandSystemAdapterMatcher(t *testing.T) {
	app := &commandTestSystemApp{commandTestApp: newCommandTestApp(nil)}
	provider := NewSystemCommandsProviderFactory()(&commandTestScreen{app: app}, nil)
	adapter, ok := provider.(*systemCommandsProviderAdapter)
	if !ok {
		t.Fatalf("factory produced %T, want *systemCommandsProviderAdapter", provider)
	}
	matcher := adapter.Matcher("test")
	if matcher == nil {
		t.Fatal("Matcher() = nil")
	}
	if got := adapter.Matcher("test", true); got == nil {
		t.Fatal("Matcher(caseSensitive) = nil")
	}
	var nilAdapter *systemCommandsProviderAdapter
	if nilAdapter.Matcher("x") == nil {
		t.Error("nil adapter Matcher() = nil")
	}
	if len(collectHits(nilAdapter.Search(context.Background(), "x"))) != 0 {
		t.Error("nil adapter Search yielded hits")
	}
	if len(collectHits(nilAdapter.Discover(context.Background()))) != 0 {
		t.Error("nil adapter Discover yielded hits")
	}
	// AsCommandProvider wraps an existing provider and preserves its style.
	wrapped := AsCommandProvider(NewSystemCommandsProvider(app, nil))
	if wrapped == nil {
		t.Fatal("AsCommandProvider() = nil")
	}
	if wrapped.MatchStyle() != nil {
		t.Errorf("AsCommandProvider() MatchStyle = %v, want nil", wrapped.MatchStyle())
	}
	style := NewStyle(WithStyleUnderline(true))
	styled := AsCommandProvider(NewSystemCommandsProvider(app, nil, WithSystemCommandsMatchStyle(style)))
	if styled == nil || styled.MatchStyle() == nil || !styled.MatchStyle().Equal(style) {
		t.Errorf("AsCommandProvider() styled = %v", styled)
	}
}

func TestCommandInternalMessageMetadata(t *testing.T) {
	// The palette now handles the real widget messages; check their handler
	// names and bubbling so palette handlers are reached.
	if got := NewInputChanged(nil, "v", nil).HandlerName(); got != "on_input_changed" {
		t.Errorf("InputChanged handler = %q", got)
	}
	if got := NewInputSubmitted(nil, "v", nil).HandlerName(); got != "on_input_submitted" {
		t.Errorf("InputSubmitted handler = %q", got)
	}
	list := NewCommandList()
	option := NewOption("x")
	selected := NewOptionListOptionSelected(&list.OptionList, option, 0)
	if got := selected.HandlerName(); got != "on_option_list_option_selected" {
		t.Errorf("OptionSelected handler = %q", got)
	}
	highlighted := NewOptionListOptionHighlighted(&list.OptionList, option, 0)
	if got := highlighted.HandlerName(); got != "on_option_list_option_highlighted" {
		t.Errorf("OptionHighlighted handler = %q", got)
	}
	if !selected.Bubble() || !highlighted.Bubble() {
		t.Error("option list messages should bubble")
	}
	button := NewButton("go")
	pressed := NewButtonPressed(button)
	if got := pressed.HandlerName(); got != "on_button_pressed" {
		t.Errorf("ButtonPressed handler = %q", got)
	}
}

func TestCommandListErrors(t *testing.T) {
	if got := NewCommandListError("boom").Error(); got != "boom" {
		t.Errorf("CommandListError = %q", got)
	}
	if got := (*CommandListError)(nil).Error(); got != "" {
		t.Errorf("nil CommandListError = %q", got)
	}
	if got := NewCommandDuplicateIDError("dup").Error(); got != "dup" {
		t.Errorf("CommandDuplicateIDError = %q", got)
	}
	if got := (*CommandDuplicateIDError)(nil).Error(); got != "" {
		t.Errorf("nil CommandDuplicateIDError = %q", got)
	}
	if got := NewCommandOptionDoesNotExistError("missing").Error(); got != "missing" {
		t.Errorf("CommandOptionDoesNotExistError = %q", got)
	}
	if got := (*CommandOptionDoesNotExistError)(nil).Error(); got != "" {
		t.Errorf("nil CommandOptionDoesNotExistError = %q", got)
	}
	var nilList *CommandList
	nilList.AddOptions("x")
	nilList.SetHighlighted(commandIntPtr(0))
	if got := nilList.ClearOptions(); got != nil {
		t.Errorf("nil ClearOptions = %v", got)
	}
	if got := nilList.SetOptions("x"); got != nil {
		t.Errorf("nil SetOptions = %v", got)
	}
	if got := nilList.Options(); got != nil {
		t.Errorf("nil Options = %v", got)
	}
	if got := nilList.HighlightedOption(); got != nil {
		t.Errorf("nil HighlightedOption = %v", got)
	}
	if _, err := nilList.GetOption("x"); err == nil {
		t.Error("nil GetOption returned no error")
	}
	if _, err := nilList.GetOptionAtIndex(0); err == nil {
		t.Error("nil GetOptionAtIndex returned no error")
	}
	if _, err := nilList.RemoveOption("x"); err != nil {
		t.Errorf("nil RemoveOption = %v", err)
	}
	if _, err := nilList.RemoveOptionAtIndex(0); err != nil {
		t.Errorf("nil RemoveOptionAtIndex = %v", err)
	}
	if err := nilList.AddOptionsChecked("x"); err != nil {
		t.Errorf("nil AddOptionsChecked = %v", err)
	}
	if got := nilList.CommandForOption(nil); got != nil {
		t.Errorf("nil CommandForOption = %v", got)
	}
	if nilList.OptionCount() != 0 {
		t.Error("nil OptionCount != 0")
	}
}

func TestCommandAsOption(t *testing.T) {
	command := NewCommand("prompt", NewHit(1, "p", func() {}))
	if got, ok := listCommandAsOption(command); !ok || got != command {
		t.Errorf("listCommandAsOption(*Command) = (%v, %v)", got, ok)
	}
	if got, ok := listCommandAsOption(Command{Prompt: "v"}); !ok || got.Prompt != "v" {
		t.Errorf("listCommandAsOption(Command) = (%v, %v)", got, ok)
	}
	if got, ok := listCommandAsOption(nil); ok || got != nil {
		t.Errorf("listCommandAsOption(nil) = (%v, %v)", got, ok)
	}
	if got, ok := listCommandAsOption("text"); !ok || got.Prompt != "text" {
		t.Errorf("listCommandAsOption(string) = (%v, %v)", got, ok)
	}
	option := NewOption("opt")
	if got, ok := listCommandAsOption(option); !ok || got.Prompt != "opt" || got.Prompt != "opt" {
		t.Errorf("listCommandAsOption(*Option) = (%v, %v)", got, ok)
	}
}

// listCommandAsOption exposes CommandList's option conversion for tests.
func listCommandAsOption(option any) (*Command, bool) {
	list := &CommandList{}
	return list.commandToOption(option)
}

func TestCommandDisplayTextStringer(t *testing.T) {
	if got := commandDisplayText(commandTestStringer{}); got != "stringer" {
		t.Errorf("commandDisplayText(Stringer) = %q", got)
	}
	if got := commandDisplayText(nil); got != "None" {
		t.Errorf("commandDisplayText(nil) = %q", got)
	}
	if got := commandDisplayText(42); got != "42" {
		t.Errorf("commandDisplayText(42) = %q", got)
	}
	var nilContent *Content
	if got := commandDisplayText(nilContent); got != "None" {
		t.Errorf("commandDisplayText(nil *Content) = %q", got)
	}
	var nilText *rich.Text
	if got := commandDisplayText(nilText); got != "None" {
		t.Errorf("commandDisplayText(nil *Text) = %q", got)
	}
}

type commandTestStringer struct{}

func (commandTestStringer) String() string { return "stringer" }

func TestCommandSameNode(t *testing.T) {
	a := NewStatic("a")
	b := NewStatic("b")
	if !commandSameNode(a, a) {
		t.Error("commandSameNode(a, a) = false")
	}
	if commandSameNode(a, b) {
		t.Error("commandSameNode(a, b) = true")
	}
	if commandSameNode(a, nil) || commandSameNode(nil, a) {
		t.Error("commandSameNode with nil = true")
	}
	if !commandSameNode(nil, nil) {
		t.Error("commandSameNode(nil, nil) = false")
	}
}

func TestCommandInvokeCallback(t *testing.T) {
	called := ""
	if err := commandInvokeCallback(func() { called = "plain" }); err != nil || called != "plain" {
		t.Errorf("func() callback = %q, %v", called, err)
	}
	if err := commandInvokeCallback(func() error { called = "error"; return nil }); err != nil || called != "error" {
		t.Errorf("func() error callback = %q, %v", called, err)
	}
	if err := commandInvokeCallback(nil); err != nil {
		t.Errorf("nil callback error = %v", err)
	}
	if err := commandInvokeCallback(42); err == nil {
		t.Error("unsupported callback returned no error")
	}
	var runErr error
	if err := commandInvokeCallback(commandTestRunner{err: runErr}); err != nil {
		t.Errorf("runner callback error = %v", err)
	}
}

type commandTestRunner struct{ err error }

func (r commandTestRunner) Run() error { return r.err }

// ---------------------------------------------------------------------------
// Real App + Pilot integration tests
// ---------------------------------------------------------------------------

// commandAppHost is a real App that records command palette messages and lets
// tests run command callbacks.
type commandAppHost struct {
	App

	mu      sync.Mutex
	events  []string
	sources ProviderSource
}

func (a *commandAppHost) record(event string) {
	a.mu.Lock()
	a.events = append(a.events, event)
	a.mu.Unlock()
}

func (a *commandAppHost) Events() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.events...)
}

// DOMCommands declares the app command providers (Python App.COMMANDS).
func (a *commandAppHost) DOMCommands() []any { return a.sources }

// GetSystemCommands defaults Discover to true, matching Python's
// SystemCommand named tuple default. (App.GetSystemCommands currently omits
// the field, leaving the Go zero value false.)
func (a *commandAppHost) GetSystemCommands(screen any) []SystemCommandEntry {
	entries := a.App.GetSystemCommands(screen)
	for index := range entries {
		entries[index].Discover = true
	}
	return entries
}

func (a *commandAppHost) OnCommandPaletteOpened() { a.record("opened") }

func (a *commandAppHost) OnCommandPaletteClosed(event *CommandPaletteClosed) {
	a.record(fmt.Sprintf("closed:%t", event.OptionSelected))
}

func (a *commandAppHost) OnCommandPaletteOptionHighlighted(event *CommandPaletteOptionHighlighted) {
	a.record("highlighted")
}

func newCommandAppHost(commands []CommandListItem) *commandAppHost {
	app := &commandAppHost{}
	app.sources = ProviderSource{
		ProviderFactory(func(screen any, matchStyle *Style) Provider {
			provider, err := NewSimpleProvider(screen, commands)
			if err != nil {
				return nil
			}
			if matchStyle != nil {
				provider.SetMatchStyle(matchStyle)
			}
			return provider
		}),
	}
	app.Init(app)
	return app
}

// commandWaitFor polls cond until it returns true or timeout expires.
func commandWaitFor(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCommandPalettePilotOpenFilterSelect(t *testing.T) {
	var app *commandAppHost
	commands := []CommandListItem{
		NewSimpleCommand("Alpha", func() { app.record("run:alpha") }, "First command"),
		NewSimpleCommand("Beta", func() { app.record("run:beta") }, "Second command"),
		NewSimpleCommand("Gamma", func() { app.record("run:gamma") }, "Third command"),
	}
	app = newCommandAppHost(commands)
	testErr := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Pause(); err != nil {
			return err
		}
		if CommandPaletteIsOpen(app) {
			return errors.New("palette open before ctrl+p")
		}
		if len(app.ScreenStack()) != 1 {
			return fmt.Errorf("initial stack len = %d, want 1", len(app.ScreenStack()))
		}

		// ctrl+p opens the real palette screen.
		if err := pilot.Press("ctrl+p"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open after ctrl+p")
		}
		palette, ok := app.Screen().(*CommandPalette)
		if !ok {
			return fmt.Errorf("current screen = %T, want *CommandPalette", app.Screen())
		}
		if len(app.ScreenStack()) != 2 {
			return fmt.Errorf("stack len after open = %d, want 2", len(app.ScreenStack()))
		}
		if err := pilot.Pause(); err != nil {
			return err
		}

		// The palette composed and mounted real widgets.
		input := palette.commandInput()
		if input == nil {
			return errors.New("CommandInput not found in palette")
		}
		list, err := palette.commandList()
		if err != nil {
			return fmt.Errorf("CommandList: %w", err)
		}
		if _, err := palette.QueryOne("SearchIcon"); err != nil {
			return fmt.Errorf("SearchIcon: %w", err)
		}
		if _, err := palette.QueryOne("LoadingIndicator"); err != nil {
			return fmt.Errorf("LoadingIndicator: %w", err)
		}
		if _, err := palette.QueryOne("#--input"); err != nil {
			return fmt.Errorf("#--input: %w", err)
		}
		if _, err := palette.QueryOne("#--results"); err != nil {
			return fmt.Errorf("#--results: %w", err)
		}
		if input.Placeholder() != CommandPaletteDefaultPlaceholder {
			return fmt.Errorf("placeholder = %q", input.Placeholder())
		}
		if !palette.HasClass("--textual-command-palette") {
			return errors.New("palette class not applied")
		}

		// Wait for discovery to populate the list.
		if !commandWaitFor(3*time.Second, func() bool {
			return palette.HitCount() == 3 && list.OptionCount() == 3 && palette.ListVisible()
		}) {
			return fmt.Errorf("discovery did not populate: hitCount=%d options=%d visible=%t",
				palette.HitCount(), list.OptionCount(), palette.ListVisible())
		}
		if !commandWaitFor(2*time.Second, func() bool { return palette.HasClass("-ready") }) {
			return errors.New("palette never became -ready")
		}
		if !list.HasClass("--visible") {
			t.Errorf("CommandList missing --visible class: %v", list.Classes())
		}
		if !commandWaitFor(2*time.Second, func() bool { return commandSameNode(app.Focused(), input) }) {
			return fmt.Errorf("palette focus = %T, want CommandInput", app.Focused())
		}

		// Type a filter: only Beta should match.
		if err := pilot.Press("b", "e"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool {
			return input.Value() == "be" && palette.HitCount() == 1 && list.OptionCount() == 1
		}) {
			return fmt.Errorf("filter failed: value=%q hitCount=%d options=%d",
				input.Value(), palette.HitCount(), list.OptionCount())
		}
		first, err := list.GetOptionAtIndex(0)
		if err != nil {
			return fmt.Errorf("GetOptionAtIndex(0): %w", err)
		}
		if got := commandDisplayText(first.Prompt); !strings.Contains(got, "Beta") {
			return fmt.Errorf("filtered option prompt = %q, want Beta", got)
		}
		if highlighted := list.Highlighted(); highlighted == nil || *highlighted != 0 {
			return fmt.Errorf("filtered highlight = %v, want 0", highlighted)
		}

		// Enter selects the highlighted command, dismisses the palette and runs
		// the callback.
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return fmt.Errorf("palette was not dismissed; stack len = %d", len(app.ScreenStack()))
		}
		if CommandPaletteIsOpen(app) {
			return errors.New("CommandPaletteIsOpen still true after dismiss")
		}
		if !commandWaitFor(3*time.Second, func() bool {
			for _, event := range app.Events() {
				if event == "run:beta" {
					return true
				}
			}
			return false
		}) {
			return fmt.Errorf("command callback not invoked; events = %v", app.Events())
		}
		events := strings.Join(app.Events(), ",")
		if !strings.Contains(events, "opened") || !strings.Contains(events, "closed:true") || !strings.Contains(events, "run:beta") {
			return fmt.Errorf("events = %v, want opened/closed:true/run:beta", app.Events())
		}
		if strings.Contains(events, "closed:false") {
			return fmt.Errorf("events = %v, unexpected closed:false", app.Events())
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotEscape(t *testing.T) {
	app := newCommandAppHost([]CommandListItem{
		NewSimpleCommand("Alpha", func() {}, "First"),
		NewSimpleCommand("Beta", func() {}, "Second"),
	})
	testErr := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Press("ctrl+p"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open")
		}
		palette, _ := app.Screen().(*CommandPalette)
		if palette == nil {
			return fmt.Errorf("screen = %T, want *CommandPalette", app.Screen())
		}
		if !commandWaitFor(3*time.Second, func() bool { return palette.HitCount() == 2 }) {
			return fmt.Errorf("hits = %d, want 2", palette.HitCount())
		}
		if err := pilot.Press("escape"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return fmt.Errorf("escape did not dismiss palette; stack len=%d", len(app.ScreenStack()))
		}
		if !commandWaitFor(time.Second, func() bool {
			for _, event := range app.Events() {
				if event == "closed:false" {
					return true
				}
			}
			return false
		}) {
			return fmt.Errorf("events = %v, want closed:false", app.Events())
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotArrowNavigation(t *testing.T) {
	app := newCommandAppHost([]CommandListItem{
		NewSimpleCommand("Alpha", func() {}, "First"),
		NewSimpleCommand("Beta", func() {}, "Second"),
		NewSimpleCommand("Gamma", func() {}, "Third"),
	})
	testErr := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Press("ctrl+p"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open")
		}
		palette, _ := app.Screen().(*CommandPalette)
		if palette == nil {
			return fmt.Errorf("screen = %T, want *CommandPalette", app.Screen())
		}
		list, err := palette.commandList()
		if err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return palette.HitCount() == 3 && palette.ListVisible() }) {
			return fmt.Errorf("discovery failed: hitCount=%d visible=%t", palette.HitCount(), palette.ListVisible())
		}
		// Initial highlight is 0 (first sorted command).
		if highlighted := list.Highlighted(); highlighted == nil || *highlighted != 0 {
			return fmt.Errorf("initial highlight = %v, want 0", highlighted)
		}
		if err := pilot.Press("down"); err != nil {
			return err
		}
		if !commandWaitFor(2*time.Second, func() bool {
			highlighted := list.Highlighted()
			return highlighted != nil && *highlighted == 1
		}) {
			return fmt.Errorf("after down highlight = %v, want 1", list.Highlighted())
		}
		if err := pilot.Press("up"); err != nil {
			return err
		}
		if !commandWaitFor(2*time.Second, func() bool {
			highlighted := list.Highlighted()
			return highlighted != nil && *highlighted == 0
		}) {
			return fmt.Errorf("after up highlight = %v, want 0", list.Highlighted())
		}
		// ctrl+end jumps to the last command.
		if err := pilot.Press("ctrl+end"); err != nil {
			return err
		}
		if !commandWaitFor(2*time.Second, func() bool {
			highlighted := list.Highlighted()
			return highlighted != nil && *highlighted == 2
		}) {
			return fmt.Errorf("after ctrl+end highlight = %v, want 2", list.Highlighted())
		}
		if err := pilot.Press("escape"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return errors.New("palette did not dismiss")
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotRunOnSelectFalse(t *testing.T) {
	var app *commandAppHost
	commands := []CommandListItem{
		NewSimpleCommand("Alpha", func() { app.record("run:alpha") }, "First"),
		NewSimpleCommand("Beta", func() { app.record("run:beta") }, "Second"),
	}
	app = newCommandAppHost(commands)
	provider, err := NewSimpleProvider(nil, commands)
	if err != nil {
		t.Fatalf("NewSimpleProvider: %v", err)
	}
	testErr := app.RunTest(func(pilot *Pilot) error {
		palette := NewCommandPalette(WithCommandPaletteProviders(ProviderSource{provider}))
		palette.RunOnSelect = false
		await, err := app.PushScreen(palette, nil, false)
		if err != nil {
			return fmt.Errorf("PushScreen: %w", err)
		}
		if await != nil {
			if err := await.Await(); err != nil {
				return err
			}
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open")
		}
		if !commandWaitFor(3*time.Second, func() bool { return palette.HitCount() == 2 && palette.ListVisible() }) {
			return fmt.Errorf("discovery failed: hitCount=%d visible=%t", palette.HitCount(), palette.ListVisible())
		}
		// A go button is composed when run_on_select is false.
		if _, err := palette.QueryOne("Button"); err != nil {
			return fmt.Errorf("go Button not found: %w", err)
		}
		input := palette.commandInput()
		if input == nil {
			return errors.New("CommandInput not found")
		}
		// Enter selects the highlighted option: it fills the input and hides the
		// list instead of dismissing the palette.
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool {
			return !palette.ListVisible() && palette.SelectedCommand() != nil
		}) {
			return fmt.Errorf("selection failed: visible=%t selected=%v", palette.ListVisible(), palette.SelectedCommand())
		}
		if input.Value() != "Alpha" {
			return fmt.Errorf("input value = %q, want Alpha", input.Value())
		}
		if !commandWaitFor(2*time.Second, func() bool { return len(app.ScreenStack()) == 2 }) {
			return errors.New("palette should remain open after selecting with run_on_select=false")
		}
		// Pressing enter again (with the list hidden) dismisses and runs it.
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return fmt.Errorf("palette did not dismiss after second enter; stack=%d", len(app.ScreenStack()))
		}
		if !commandWaitFor(3*time.Second, func() bool {
			for _, event := range app.Events() {
				if event == "run:alpha" {
					return true
				}
			}
			return false
		}) {
			return fmt.Errorf("run:alpha not invoked; events=%v", app.Events())
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotNoMatches(t *testing.T) {
	app := newCommandAppHost([]CommandListItem{
		NewSimpleCommand("Alpha", func() {}, "First"),
	})
	testErr := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Press("ctrl+p"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open")
		}
		palette, _ := app.Screen().(*CommandPalette)
		if palette == nil {
			return fmt.Errorf("screen = %T, want *CommandPalette", app.Screen())
		}
		list, err := palette.commandList()
		if err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return palette.HitCount() == 1 }) {
			return fmt.Errorf("discovery hits = %d, want 1", palette.HitCount())
		}
		if err := pilot.Press("z", "z"); err != nil {
			return err
		}
		// After the no-matches countdown a disabled option with the special ID
		// is added and the list is shown.
		if !commandWaitFor(4*time.Second, func() bool {
			if list.OptionCount() != 1 {
				return false
			}
			option, err := list.GetOptionAtIndex(0)
			return err == nil && option != nil && option.ID != nil && *option.ID == CommandPaletteNoMatchesID && option.Disabled
		}) {
			options := list.Options()
			return fmt.Errorf("no-matches option not added: count=%d options=%v", list.OptionCount(), options)
		}
		if !commandWaitFor(2*time.Second, func() bool { return palette.ListVisible() }) {
			return errors.New("list not visible for no-matches")
		}
		if err := pilot.Press("escape"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return errors.New("palette did not dismiss")
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotProviderPanicIsRecorded(t *testing.T) {
	app := newCommandAppHost([]CommandListItem{
		NewSimpleCommand("Alpha", func() {}, "First"),
	})
	app.sources = ProviderSource{
		ProviderFactory(func(screen any, matchStyle *Style) Provider {
			provider := newCommandTestProvider(screen, matchStyle)
			provider.searchFn = func(ctx context.Context, query string) Hits {
				panic("provider boom")
			}
			provider.discoverFn = func(ctx context.Context) Hits {
				panic("provider boom")
			}
			return provider
		}),
	}
	testErr := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Press("ctrl+p"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open")
		}
		palette, _ := app.Screen().(*CommandPalette)
		if palette == nil {
			return fmt.Errorf("screen = %T, want *CommandPalette", app.Screen())
		}
		if !commandWaitFor(4*time.Second, func() bool { return len(palette.ProviderErrors()) > 0 }) {
			return errors.New("provider panic was not recorded")
		}
		found := false
		for _, err := range palette.ProviderErrors() {
			if err != nil && strings.Contains(err.Error(), "provider boom") {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("provider errors = %v, want provider boom", palette.ProviderErrors())
		}
		if err := pilot.Press("escape"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return errors.New("palette did not dismiss")
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotSystemCommands(t *testing.T) {
	app := &commandAppHost{}
	app.sources = ProviderSource{NewSystemCommandsProviderFactory()}
	app.Init(app)
	testErr := app.RunTest(func(pilot *Pilot) error {
		if err := pilot.Press("ctrl+p"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open")
		}
		palette, _ := app.Screen().(*CommandPalette)
		if palette == nil {
			return fmt.Errorf("screen = %T, want *CommandPalette", app.Screen())
		}
		list, err := palette.commandList()
		if err != nil {
			return err
		}
		if !commandWaitFor(4*time.Second, func() bool { return palette.HitCount() >= 3 && list.OptionCount() >= 3 }) {
			return fmt.Errorf("system commands did not populate: hitCount=%d options=%d", palette.HitCount(), list.OptionCount())
		}
		joined := ""
		for _, command := range list.Options() {
			joined += commandDisplayText(command.Prompt) + "\n"
		}
		for _, want := range []string{"Theme", "Quit", "Screenshot"} {
			if !strings.Contains(joined, want) {
				return fmt.Errorf("system command list %q missing %q", joined, want)
			}
		}
		if err := pilot.Press("escape"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return errors.New("palette did not dismiss")
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

func TestCommandPalettePilotSearchCommands(t *testing.T) {
	app := newCommandAppHost(nil)
	testErr := app.RunTest(func(pilot *Pilot) error {
		called := make(chan struct{}, 1)
		commands := []CommandListItem{
			NewSimpleCommand("Do something", func() { called <- struct{}{} }, "help text"),
			NewSimpleCommand("Do nothing", func() {}, "other help"),
		}
		await, err := app.SearchCommands(commands, "Search…")
		if err != nil {
			return fmt.Errorf("SearchCommands: %w", err)
		}
		if await == nil {
			return errors.New("SearchCommands returned nil AwaitMount")
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open from SearchCommands")
		}
		palette, _ := app.Screen().(*CommandPalette)
		if palette == nil {
			return fmt.Errorf("screen = %T, want *CommandPalette", app.Screen())
		}
		if palette.Placeholder() != "Search…" {
			return fmt.Errorf("placeholder = %q, want Search…", palette.Placeholder())
		}
		if !commandWaitFor(3*time.Second, func() bool { return palette.HitCount() == 2 && palette.ListVisible() }) {
			return fmt.Errorf("hits = %d visible=%t, want 2/true", palette.HitCount(), palette.ListVisible())
		}
		if err := pilot.Press("enter"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return errors.New("palette did not dismiss after selecting")
		}
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			return errors.New("selected command callback not invoked")
		}
		// SearchThemes opens a palette with the theme provider.
		if err := app.SearchThemes(); err != nil {
			return fmt.Errorf("SearchThemes: %w", err)
		}
		if !commandWaitFor(3*time.Second, func() bool { return CommandPaletteIsOpen(app) }) {
			return errors.New("palette did not open from SearchThemes")
		}
		themePalette, _ := app.Screen().(*CommandPalette)
		if themePalette == nil || themePalette.Placeholder() != "Search for themes…" {
			return fmt.Errorf("theme palette = %T", app.Screen())
		}
		if !commandWaitFor(3*time.Second, func() bool { return themePalette.HitCount() > 0 }) {
			return errors.New("theme palette had no hits")
		}
		if err := pilot.Press("escape"); err != nil {
			return err
		}
		if !commandWaitFor(3*time.Second, func() bool { return len(app.ScreenStack()) == 1 }) {
			return errors.New("theme palette did not dismiss")
		}
		return nil
	}, WithRunTestSize(100, 30))
	if testErr != nil {
		t.Fatalf("RunTest: %v", testErr)
	}
}

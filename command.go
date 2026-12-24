package textual

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// command.go is a faithful Go port of textual/command.py.
//
// This module contains classes for working with Textual's command palette:
//
//   - Hit / DiscoveryHit: the details of a single command search hit.
//   - Provider / ProviderBase: the base for command palette command providers.
//   - SimpleCommand / SimpleProvider: a simple provider for a fixed list of
//     commands.
//   - Command: an option in the command list, carrying a Hit.
//   - CommandList / SearchIcon / CommandInput: the widgets used by the palette.
//   - CommandPalette: the command palette modal screen itself.
//
// Cross-module notes:
//
//   - Provider is modelled as an interface (Python's abstract base class) with
//     ProviderBase providing the shared implementation, following the
//     Validator/ValidatorBase convention used elsewhere in this package.
//   - CommandList embeds the real OptionList widget, SearchIcon embeds Static,
//     CommandInput embeds Input, and CommandPalette embeds SystemModalScreen
//     and composes real Vertical / Horizontal / Button / LoadingIndicator
//     widgets. The palette is mounted with the normal App screen stack, so
//     ctrl+p opens a rendered screen that handles navigation and selection.
//   - CommandList maps the embedded Option of each Command back to its Command
//     so OptionList messages (OptionSelected, OptionHighlighted) carry typed
//     data. Handlers in this file use the concrete widget message types
//     (InputChanged, InputSubmitted, OptionListOptionSelected, ...) and direct
//     App/Screen interfaces rather than reflective name-based dispatch.

import (
	"context"
	"fmt"
	"iter"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Hits
// ---------------------------------------------------------------------------

// CommandHit is a hit yielded by a command provider: either a Hit or a
// DiscoveryHit (Python's `DiscoveryHit | Hit` union).
type CommandHit interface {
	// HitScore returns the score of the hit. A DiscoveryHit always has a
	// score of 0.
	HitScore() float64
	// HitPrompt returns the prompt to use when displaying the hit
	// (Hit.prompt / DiscoveryHit.prompt).
	HitPrompt() VisualType
	// HitDisplay returns the raw display value (match_display / display).
	HitDisplay() VisualType
	// HitText returns the plain text associated with the hit.
	HitText() string
	// HitHelp returns the optional help text for the command, or nil.
	HitHelp() *string
	// HitCallback returns the callback to invoke when the command is chosen.
	HitCallback() any
	// IsDiscovery reports whether this is a DiscoveryHit.
	IsDiscovery() bool
}

// Hit holds the details of a single command search hit (Python's Hit).
type Hit struct {
	// Score is the score of the command hit.
	//
	// The value should be between 0 (no match) and 1 (complete match).
	Score float64
	// MatchDisplay is a string or Rich renderable representation of the hit.
	MatchDisplay VisualType
	// Command is the function to call when the command is chosen.
	Command any
	// Text is the command text associated with the hit, as plain text.
	//
	// If MatchDisplay is not simple text, this attribute should be provided
	// by the Provider object. When nil, NewHit populates it from
	// MatchDisplay (as Python's Hit.__post_init__ does).
	Text *string
	// Help is optional help text for the command.
	Help *string
}

// HitOption configures a Hit created with NewHit.
type HitOption func(*Hit)

// WithHitText sets the plain text of a hit.
func WithHitText(text string) HitOption {
	return func(hit *Hit) {
		value := text
		hit.Text = &value
	}
}

// WithHitHelp sets the help text of a hit.
func WithHitHelp(help string) HitOption {
	return func(hit *Hit) {
		value := help
		hit.Help = &value
	}
}

// WithHitTextPtr sets the plain text of a hit from an optional string.
func WithHitTextPtr(text *string) HitOption {
	return func(hit *Hit) { hit.Text = commandCloneStringPtr(text) }
}

// WithHitHelpPtr sets the help text of a hit from an optional string.
func WithHitHelpPtr(help *string) HitOption {
	return func(hit *Hit) { hit.Help = commandCloneStringPtr(help) }
}

// NewHit creates a Hit (Python's Hit(score, match_display, command, text=None,
// help=None)).
//
// As in Python, when text is not supplied it is populated with the plain text
// form of matchDisplay.
func NewHit(score float64, matchDisplay VisualType, command any, options ...HitOption) Hit {
	hit := Hit{Score: score, MatchDisplay: matchDisplay, Command: command}
	for _, option := range options {
		if option != nil {
			option(&hit)
		}
	}
	hit.EnsureText()
	return hit
}

// EnsureText populates Text from MatchDisplay when it is nil (Python's
// Hit.__post_init__).
func (h *Hit) EnsureText() {
	if h == nil {
		return
	}
	if h.Text == nil {
		text := commandDisplayText(h.MatchDisplay)
		h.Text = &text
	}
}

// Prompt returns the prompt to use when displaying the hit in the command
// palette (Python's Hit.prompt).
func (h Hit) Prompt() VisualType { return h.MatchDisplay }

// HitScore returns the score of the hit.
func (h Hit) HitScore() float64 { return h.Score }

// HitPrompt returns the prompt of the hit.
func (h Hit) HitPrompt() VisualType { return h.MatchDisplay }

// HitDisplay returns the display value of the hit.
func (h Hit) HitDisplay() VisualType { return h.MatchDisplay }

// HitText returns the plain text of the hit, falling back to the display text
// when Text is nil.
func (h Hit) HitText() string {
	if h.Text != nil {
		return *h.Text
	}
	return commandDisplayText(h.MatchDisplay)
}

// HitHelp returns the help text of the hit, or nil.
func (h Hit) HitHelp() *string { return h.Help }

// HitCallback returns the callback of the hit.
func (h Hit) HitCallback() any { return h.Command }

// IsDiscovery reports whether this is a discovery hit (false).
func (h Hit) IsDiscovery() bool { return false }

// Less reports whether the hit has a lower score than other (Python's
// Hit.__lt__). Comparing a Hit with a DiscoveryHit returns false (Python
// raises TypeError for the mixed comparison).
func (h Hit) Less(other CommandHit) bool {
	if o, ok := commandHitValue(other).(Hit); ok {
		return h.Score < o.Score
	}
	return false
}

// Equal reports whether the hit is equal to other (Python's Hit.__eq__).
//
// As in Python, two Hts are equal when their scores are equal, and a Hit is
// equal to a DiscoveryHit when their text is equal (Python returns
// NotImplemented from Hit.__eq__ and falls back to DiscoveryHit.__eq__).
func (h Hit) Equal(other CommandHit) bool {
	switch o := commandHitValue(other).(type) {
	case Hit:
		return h.Score == o.Score
	case DiscoveryHit:
		return h.HitText() == o.HitText()
	}
	return false
}

// DiscoveryHit holds the details of a single command discovery hit (Python's
// DiscoveryHit).
type DiscoveryHit struct {
	// Display is a string or Rich renderable representation of the hit.
	Display VisualType
	// Command is the function to call when the command is chosen.
	Command any
	// Text is the command text associated with the hit, as plain text.
	//
	// If Display is not simple text, this attribute should be provided by the
	// Provider object. When nil, NewDiscoveryHit populates it from Display.
	Text *string
	// Help is optional help text for the command.
	Help *string
}

// DiscoveryHitOption configures a DiscoveryHit created with NewDiscoveryHit.
type DiscoveryHitOption func(*DiscoveryHit)

// WithDiscoveryHitText sets the plain text of a discovery hit.
func WithDiscoveryHitText(text string) DiscoveryHitOption {
	return func(hit *DiscoveryHit) {
		value := text
		hit.Text = &value
	}
}

// WithDiscoveryHitHelp sets the help text of a discovery hit.
func WithDiscoveryHitHelp(help string) DiscoveryHitOption {
	return func(hit *DiscoveryHit) {
		value := help
		hit.Help = &value
	}
}

// WithDiscoveryHitTextPtr sets the plain text of a discovery hit from an
// optional string.
func WithDiscoveryHitTextPtr(text *string) DiscoveryHitOption {
	return func(hit *DiscoveryHit) { hit.Text = commandCloneStringPtr(text) }
}

// WithDiscoveryHitHelpPtr sets the help text of a discovery hit from an
// optional string.
func WithDiscoveryHitHelpPtr(help *string) DiscoveryHitOption {
	return func(hit *DiscoveryHit) { hit.Help = commandCloneStringPtr(help) }
}

// NewDiscoveryHit creates a DiscoveryHit (Python's DiscoveryHit(display,
// command, text=None, help=None)).
//
// As in Python, when text is not supplied it is populated with the plain text
// form of display.
func NewDiscoveryHit(display VisualType, command any, options ...DiscoveryHitOption) DiscoveryHit {
	hit := DiscoveryHit{Display: display, Command: command}
	for _, option := range options {
		if option != nil {
			option(&hit)
		}
	}
	hit.EnsureText()
	return hit
}

// EnsureText populates Text from Display when it is nil (Python's
// DiscoveryHit.__post_init__).
func (d *DiscoveryHit) EnsureText() {
	if d == nil {
		return
	}
	if d.Text == nil {
		text := commandDisplayText(d.Display)
		d.Text = &text
	}
}

// Prompt returns the prompt to use when displaying the discovery hit in the
// command palette (Python's DiscoveryHit.prompt).
func (d DiscoveryHit) Prompt() VisualType { return d.Display }

// Score returns the score of a discovery hit, which is always 0 (Python's
// DiscoveryHit.score property).
func (d DiscoveryHit) Score() float64 { return 0 }

// HitScore returns the score of the discovery hit (always 0).
func (d DiscoveryHit) HitScore() float64 { return 0 }

// HitPrompt returns the prompt of the discovery hit.
func (d DiscoveryHit) HitPrompt() VisualType { return d.Display }

// HitDisplay returns the display value of the discovery hit.
func (d DiscoveryHit) HitDisplay() VisualType { return d.Display }

// HitText returns the plain text of the discovery hit, falling back to the
// display text when Text is nil.
func (d DiscoveryHit) HitText() string {
	if d.Text != nil {
		return *d.Text
	}
	return commandDisplayText(d.Display)
}

// HitHelp returns the help text of the discovery hit, or nil.
func (d DiscoveryHit) HitHelp() *string { return d.Help }

// HitCallback returns the callback of the discovery hit.
func (d DiscoveryHit) HitCallback() any { return d.Command }

// IsDiscovery reports whether this is a discovery hit (true).
func (d DiscoveryHit) IsDiscovery() bool { return true }

// Less reports whether the discovery hit sorts before other (Python's
// DiscoveryHit.__lt__).
//
// Note that Python compares `other.text < self.text`, so the ordering is
// reversed; this is ported faithfully.
func (d DiscoveryHit) Less(other CommandHit) bool {
	if o, ok := commandHitValue(other).(DiscoveryHit); ok {
		return o.HitText() < d.HitText()
	}
	return false
}

// Equal reports whether the discovery hit is equal to other (Python's
// DiscoveryHit.__eq__).
//
// Note that Python compares a DiscoveryHit with a Hit (by text) and returns
// NotImplemented for another DiscoveryHit, so two DiscoveryHits are never
// equal. This is ported faithfully.
func (d DiscoveryHit) Equal(other CommandHit) bool {
	if o, ok := commandHitValue(other).(Hit); ok {
		return d.HitText() == o.HitText()
	}
	return false
}

// Hits is the return type of a command provider's search method: an iterator
// over command hits (Python's Hits type alias).
type Hits = iter.Seq[CommandHit]

// EmptyHits returns an iterator that yields no hits.
func EmptyHits() Hits {
	return func(func(CommandHit) bool) {}
}

// commandHitValue normalizes a CommandHit to its value form (dereferencing a
// pointer when necessary).
func commandHitValue(hit CommandHit) CommandHit {
	switch value := hit.(type) {
	case *Hit:
		if value == nil {
			return nil
		}
		return *value
	case *DiscoveryHit:
		if value == nil {
			return nil
		}
		return *value
	}
	return hit
}

// commandHitScore returns the score of a CommandHit, or 0 for nil.
func commandHitScore(hit CommandHit) float64 {
	if hit == nil {
		return 0
	}
	return hit.HitScore()
}

// commandHitsLess compares two hits following Python's `hit < hit` semantics.
func commandHitsLess(first, second CommandHit) bool {
	firstValue := commandHitValue(first)
	secondValue := commandHitValue(second)
	switch left := firstValue.(type) {
	case Hit:
		if right, ok := secondValue.(Hit); ok {
			return left.Score < right.Score
		}
	case DiscoveryHit:
		if right, ok := secondValue.(DiscoveryHit); ok {
			return right.HitText() < left.HitText()
		}
	}
	return false
}

// commandHitsEqual compares two hits following Python's `hit == hit`
// semantics.
func commandHitsEqual(first, second CommandHit) bool {
	firstValue := commandHitValue(first)
	secondValue := commandHitValue(second)
	switch left := firstValue.(type) {
	case Hit:
		switch right := secondValue.(type) {
		case Hit:
			return left.Score == right.Score
		case DiscoveryHit:
			return left.HitText() == right.HitText()
		}
	case DiscoveryHit:
		if right, ok := secondValue.(Hit); ok {
			return left.HitText() == right.HitText()
		}
	}
	return false
}

// commandDisplayText returns str(display) for the display types used by hits.
func commandDisplayText(display VisualType) string {
	switch value := display.(type) {
	case nil:
		return "None"
	case string:
		return value
	case *Content:
		if value == nil {
			return "None"
		}
		return value.Plain()
	case Content:
		return value.Plain()
	case *rich.Text:
		if value == nil {
			return "None"
		}
		return value.Plain()
	case rich.Text:
		copied := value
		return copied.Plain()
	case fmt.Stringer:
		return value.String()
	}
	return fmt.Sprint(display)
}

// commandCloneStringPtr clones an optional string.
func commandCloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

// commandIntPtr returns a pointer to value.
func commandIntPtr(value int) *int { return &value }

// commandStringPtr returns a pointer to value.
func commandStringPtr(value string) *string { return &value }

// ---------------------------------------------------------------------------
// Provider
// ---------------------------------------------------------------------------

// Provider is a command palette command provider (Python's Provider abstract
// base class).
//
// To create a new command provider, embed *ProviderBase (or ProviderBase) in
// a struct and implement Search (and optionally Discover):
//
//	type MyProvider struct {
//	    *textual.ProviderBase
//	}
//
//	func (p *MyProvider) Search(ctx context.Context, query string) textual.Hits { ... }
type Provider interface {
	// Base returns the embedded ProviderBase.
	Base() *ProviderBase
	// Screen returns the screen the provider was created for.
	Screen() any
	// App returns the application of the screen.
	App() any
	// Focused returns the currently-focused widget, or nil.
	Focused() any
	// MatchStyle returns the preferred style used to highlight matching
	// portions of a hit's display.
	MatchStyle() *Style
	// Matcher creates a fuzzy Matcher for the given user input (Python's
	// Provider.matcher).
	Matcher(userInput string, caseSensitive ...bool) *Matcher
	// Startup is called after the provider is initialized, but before any
	// calls to Search.
	Startup(ctx context.Context) error
	// Shutdown is called when the provider is shut down.
	Shutdown(ctx context.Context) error
	// Search searches for commands relevant to the given query.
	Search(ctx context.Context, query string) Hits
	// Discover yields the default collection of hits shown before user input.
	Discover(ctx context.Context) Hits
}

// ProviderBase provides the shared implementation of the non-abstract parts
// of Provider (the methods of Python's Provider class other than search and
// discover). Embed it in concrete providers.
type ProviderBase struct {
	mu          sync.Mutex
	screen      any
	matchStyle  *Style
	initStarted bool
	initDone    chan struct{}
	initSuccess bool
	initErr     error
	lastError   error
}

// NewProviderBase creates a ProviderBase for screen and an optional match
// style (Python's Provider.__init__).
func NewProviderBase(screen any, matchStyle *Style) *ProviderBase {
	return &ProviderBase{
		screen:     screen,
		matchStyle: commandCloneStylePtr(matchStyle),
	}
}

// commandCloneStylePtr clones an optional style pointer.
func commandCloneStylePtr(style *Style) *Style {
	if style == nil {
		return nil
	}
	copied := *style
	return &copied
}

// Base returns the ProviderBase (Python's Provider instance).
func (b *ProviderBase) Base() *ProviderBase { return b }

// Screen returns the screen the provider was created for.
func (b *ProviderBase) Screen() any {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.screen
}

// SetScreen sets the screen of the provider.
func (b *ProviderBase) SetScreen(screen any) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.screen = screen
	b.mu.Unlock()
}

// App returns the application of the provider's screen.
func (b *ProviderBase) App() any {
	if b == nil {
		return nil
	}
	return commandPaletteAppOf(b.Screen())
}

// Focused returns the currently-focused widget in the screen, or nil
// (Python's Provider.focused).
func (b *ProviderBase) Focused() any {
	if b == nil {
		return nil
	}
	screen := b.Screen()
	if base := commandScreenBase(screen); base != nil {
		return base.Focused
	}
	if provider, ok := screen.(interface{ Focused() any }); ok {
		return provider.Focused()
	}
	return nil
}

// MatchStyle returns the preferred style used to highlight matches.
func (b *ProviderBase) MatchStyle() *Style {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return commandCloneStylePtr(b.matchStyle)
}

// SetMatchStyle sets the preferred match style.
func (b *ProviderBase) SetMatchStyle(style *Style) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.matchStyle = commandCloneStylePtr(style)
	b.mu.Unlock()
}

// Matcher creates a fuzzy Matcher for the given user input (Python's
// Provider.matcher).
func (b *ProviderBase) Matcher(userInput string, caseSensitive ...bool) *Matcher {
	sensitive := false
	if len(caseSensitive) > 0 {
		sensitive = caseSensitive[0]
	}
	options := []MatcherOption{WithMatcherCaseSensitive(sensitive)}
	if style := b.MatchStyle(); style != nil {
		options = append(options, WithMatcherMatchStyle(*style))
	}
	return NewMatcher(userInput, options...)
}

// Startup is called after the Provider is initialized, but before any calls
// to Search (Python's Provider.startup). The default implementation does
// nothing.
func (b *ProviderBase) Startup(ctx context.Context) error { return nil }

// Shutdown is called when the Provider is shut down (Python's
// Provider.shutdown). The default implementation does nothing.
func (b *ProviderBase) Shutdown(ctx context.Context) error { return nil }

// Search is the default search implementation: it yields no hits.
func (b *ProviderBase) Search(ctx context.Context, query string) Hits { return EmptyHits() }

// Discover is the default discovery implementation: it yields no hits
// (Python's Provider.discover).
func (b *ProviderBase) Discover(ctx context.Context) Hits { return EmptyHits() }

// PostInit starts the provider's startup task in a goroutine (Python's
// Provider._post_init).
//
// owner is the concrete provider (the outer value embedding this base), whose
// Startup method is invoked. Errors raised by Startup are recorded (see
// InitError) and prevent searches from yielding hits, mirroring Python's
// logging of the exception.
func (b *ProviderBase) PostInit(owner Provider) {
	if b == nil {
		return
	}
	if owner == nil {
		owner = b
	}
	b.mu.Lock()
	if b.initStarted {
		b.mu.Unlock()
		return
	}
	b.initStarted = true
	done := make(chan struct{})
	b.initDone = done
	b.mu.Unlock()

	go func() {
		defer close(done)
		var err error
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					err = commandRecoveredError(recovered)
				}
			}()
			err = owner.Startup(context.Background())
		}()
		b.mu.Lock()
		b.initErr = err
		b.initSuccess = err == nil
		if err != nil {
			b.lastError = err
		}
		b.mu.Unlock()
	}()
}

// WaitInit waits for the initialization started by PostInit to complete and
// reports whether it succeeded (Python's Provider._wait_init).
func (b *ProviderBase) WaitInit(ctx context.Context) bool {
	if b == nil {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	b.mu.Lock()
	started := b.initStarted
	done := b.initDone
	success := b.initSuccess
	b.mu.Unlock()
	if !started || done == nil {
		return success
	}
	select {
	case <-done:
	case <-ctx.Done():
		return false
	}
	b.mu.Lock()
	success = b.initSuccess
	b.mu.Unlock()
	return success
}

// InitError returns the error raised by Startup, if any.
func (b *ProviderBase) InitError() error {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.initErr
}

// InitSuccess reports whether initialization completed successfully.
func (b *ProviderBase) InitSuccess() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.initSuccess
}

// SearchHits waits for initialization and then iterates the hits of owner's
// Search (or Discover when query is empty) method (Python's Provider._search).
func (b *ProviderBase) SearchHits(ctx context.Context, owner Provider, query string) Hits {
	return func(yield func(CommandHit) bool) {
		if owner == nil {
			owner = b
		}
		if b != nil && !b.WaitInit(ctx) {
			return
		}
		var sequence Hits
		if query != "" {
			sequence = owner.Search(ctx, query)
		} else {
			sequence = owner.Discover(ctx)
		}
		if sequence == nil {
			return
		}
		for hit := range sequence {
			if hit == nil {
				continue
			}
			if !yield(hit) {
				return
			}
		}
	}
}

// ShutdownProvider calls owner's Shutdown, recovering and returning any
// error (Python's Provider._shutdown).
func (b *ProviderBase) ShutdownProvider(ctx context.Context, owner Provider) (err error) {
	if owner == nil {
		owner = b
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = commandRecoveredError(recovered)
		}
	}()
	return owner.Shutdown(ctx)
}

// commandRecoveredError converts a recovered panic value into an error that
// keeps the panic value and the Go stack capture.
func commandRecoveredError(recovered any) error {
	return txtexterrors.TextualPanicError(recovered)
}

// ProviderFactory creates a Provider for a screen and optional match style
// (the Go equivalent of a Python Provider class or callable returning one).
type ProviderFactory func(screen any, matchStyle *Style) Provider

// ProviderClass is implemented by values that act like a Provider class
// (Python: a subclass of Provider).
type ProviderClass interface {
	NewProvider(screen any, matchStyle *Style) Provider
}

// ProviderSource is the type used to declare the providers for a
// CommandPalette (Python's ProviderSource).
//
// Entries may be ProviderFactory values, ProviderClass values, Provider
// instances, lazy functions returning a ProviderFactory/Provider, or any
// slice/map/iterable of these.
type ProviderSource []any

// commandProviderSourceItems returns a copy of the provider source items.
func commandProviderSourceItems(source ProviderSource) []any {
	return append([]any(nil), source...)
}

// commandInstantiateProvider converts a provider source item into a Provider
// for screen and matchStyle. It returns nil when the item cannot be
// converted.
func commandInstantiateProvider(item any, screen any, matchStyle *Style) Provider {
	if item == nil {
		return nil
	}
	switch value := item.(type) {
	case ProviderFactory:
		if value == nil {
			return nil
		}
		return value(screen, matchStyle)
	case ProviderClass:
		return value.NewProvider(screen, matchStyle)
	case *SimpleProvider:
		if value == nil {
			return nil
		}
		return value.Bind(screen, matchStyle)
	case *ThemeProvider:
		if value == nil {
			return nil
		}
		return newThemeProviderAdapter(value, screen, matchStyle)
	case interface {
		Call(screen any, matchStyle *Style) Provider
	}:
		return value.Call(screen, matchStyle)
	case Provider:
		if commandReflectIsNil(reflect.ValueOf(value)) {
			return nil
		}
		if base := value.Base(); base != nil {
			base.SetScreen(screen)
			base.SetMatchStyle(matchStyle)
		}
		return value
	case func() ProviderFactory:
		return commandInstantiateProvider(value(), screen, matchStyle)
	case func() Provider:
		return commandInstantiateProvider(value(), screen, matchStyle)
	case func() any:
		return commandInstantiateProvider(value(), screen, matchStyle)
	case func(any, *Style) Provider:
		return value(screen, matchStyle)
	}
	return nil
}

// commandProviderSourceIdentity returns a comparable identity for a provider
// source item, if one exists (used to de-duplicate like Python's set union).
func commandProviderSourceIdentity(item any) (any, bool) {
	if item == nil {
		return nil, false
	}
	switch value := item.(type) {
	case ProviderFactory:
		return commandFuncIdentity(reflect.ValueOf(value))
	case ProviderClass, Provider:
		reflected := reflect.ValueOf(value)
		if reflected.Kind() == reflect.Pointer {
			return reflected.Pointer(), true
		}
		return nil, false
	}
	reflected := reflect.ValueOf(item)
	if reflected.Kind() == reflect.Func {
		return commandFuncIdentity(reflected)
	}
	if reflected.Kind() == reflect.Pointer && !reflected.IsNil() {
		return reflected.Pointer(), true
	}
	return nil, false
}

// commandFuncIdentity returns a comparable identity for a named function
// (closures have no comparable identity).
func commandFuncIdentity(fn reflect.Value) (any, bool) {
	if !fn.IsValid() || fn.Kind() != reflect.Func || fn.IsNil() {
		return nil, false
	}
	pointer := fn.Pointer()
	name := ""
	if function := runtime.FuncForPC(pointer); function != nil {
		name = function.Name()
	}
	if strings.Contains(name, ".func") {
		// Closures have no comparable identity.
		return nil, false
	}
	return pointer, true
}

// commandDedupeProviderItems removes duplicate provider source items.
func commandDedupeProviderItems(items []any) []any {
	seen := make(map[any]struct{}, len(items))
	result := make([]any, 0, len(items))
	for _, item := range items {
		if identity, ok := commandProviderSourceIdentity(item); ok {
			if _, exists := seen[identity]; exists {
				continue
			}
			seen[identity] = struct{}{}
		}
		result = append(result, item)
	}
	return result
}

// ---------------------------------------------------------------------------
// System commands provider adapter
// ---------------------------------------------------------------------------

// systemCommandsProviderAdapter adapts the SystemCommandsProvider ported in
// system_commands.go (which predates the Provider interface) to Provider.
type systemCommandsProviderAdapter struct {
	*ProviderBase
	provider *SystemCommandsProvider
}

func newSystemCommandsProviderAdapter(provider *SystemCommandsProvider) *systemCommandsProviderAdapter {
	base := NewProviderBase(nil, nil)
	adapter := &systemCommandsProviderAdapter{ProviderBase: base, provider: provider}
	if provider != nil {
		base.SetScreen(provider.Screen)
		if provider.MatchStyle != nil {
			base.SetMatchStyle(provider.MatchStyle)
		}
	}
	return adapter
}

// NewSystemCommandsProviderFactory returns a ProviderFactory that creates a
// SystemCommandsProvider for the calling screen (the Go equivalent of
// listing SystemCommandsProvider in App.COMMANDS).
func NewSystemCommandsProviderFactory() ProviderFactory {
	return func(screen any, matchStyle *Style) Provider {
		app := commandPaletteAppOf(screen)
		provider := NewSystemCommandsProvider(app, screen)
		if matchStyle != nil {
			style := *matchStyle
			provider.MatchStyle = &style
		}
		adapter := newSystemCommandsProviderAdapter(provider)
		adapter.SetMatchStyle(matchStyle)
		return adapter
	}
}

// AsCommandProvider adapts an existing SystemCommandsProvider to the
// Provider interface.
func AsCommandProvider(provider *SystemCommandsProvider) Provider {
	adapter := newSystemCommandsProviderAdapter(provider)
	adapter.SetMatchStyle(adapter.MatchStyle())
	return adapter
}

// SetMatchStyle sets the match style used for highlighting (and propagates it
// to the wrapped SystemCommandsProvider).
func (a *systemCommandsProviderAdapter) SetMatchStyle(style *Style) {
	if a == nil {
		return
	}
	a.ProviderBase.SetMatchStyle(style)
	if a.provider != nil {
		a.provider.MatchStyle = commandCloneStylePtr(style)
	}
}

// Matcher creates a matcher using the adapter's match style.
func (a *systemCommandsProviderAdapter) Matcher(userInput string, caseSensitive ...bool) *Matcher {
	if a == nil {
		return NewMatcher(userInput)
	}
	sensitive := false
	if len(caseSensitive) > 0 {
		sensitive = caseSensitive[0]
	}
	options := []MatcherOption{WithMatcherCaseSensitive(sensitive)}
	if style := a.MatchStyle(); style != nil {
		options = append(options, WithMatcherMatchStyle(*style))
	}
	return NewMatcher(userInput, options...)
}

// Search converts the SystemHit values of the wrapped provider to Hits.
func (a *systemCommandsProviderAdapter) Search(ctx context.Context, query string) Hits {
	return func(yield func(CommandHit) bool) {
		if a == nil || a.provider == nil {
			return
		}
		if ctx != nil && ctx.Err() != nil {
			return
		}
		for _, systemHit := range a.provider.Search(query) {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			text := systemHit.Text
			if text == nil {
				value := commandDisplayText(systemHit.MatchDisplay)
				text = &value
			}
			hit := Hit{
				Score:        systemHit.Score,
				MatchDisplay: systemHit.MatchDisplay,
				Command:      systemHit.Command,
				Text:         commandCloneStringPtr(text),
				Help:         commandCloneStringPtr(systemHit.Help),
			}
			if !yield(hit) {
				return
			}
		}
	}
}

// Discover converts the SystemDiscoveryHit values of the wrapped provider to
// DiscoveryHits.
func (a *systemCommandsProviderAdapter) Discover(ctx context.Context) Hits {
	return func(yield func(CommandHit) bool) {
		if a == nil || a.provider == nil {
			return
		}
		if ctx != nil && ctx.Err() != nil {
			return
		}
		for _, systemHit := range a.provider.Discover() {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			text := systemHit.Text
			if text == nil {
				value := commandDisplayText(systemHit.Display)
				text = &value
			}
			hit := DiscoveryHit{
				Display: systemHit.Display,
				Command: systemHit.Command,
				Text:    commandCloneStringPtr(text),
				Help:    commandCloneStringPtr(systemHit.Help),
			}
			if !yield(hit) {
				return
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Theme provider adapter
// ---------------------------------------------------------------------------

// themeProviderAdapter adapts the ThemeProvider ported in theme.go (which
// predates the Provider interface) to Provider.
type themeProviderAdapter struct {
	*ProviderBase
	provider *ThemeProvider
}

func newThemeProviderAdapter(provider *ThemeProvider, screen any, matchStyle *Style) *themeProviderAdapter {
	if matchStyle == nil && provider != nil && provider.MatchStyle != nil {
		style := *provider.MatchStyle
		matchStyle = &style
	}
	base := NewProviderBase(screen, matchStyle)
	adapter := &themeProviderAdapter{ProviderBase: base, provider: provider}
	if provider != nil && matchStyle != nil {
		provider.MatchStyle = commandCloneStylePtr(matchStyle)
	}
	return adapter
}

// SetMatchStyle propagates the style to the wrapped ThemeProvider.
func (a *themeProviderAdapter) SetMatchStyle(style *Style) {
	if a == nil {
		return
	}
	a.ProviderBase.SetMatchStyle(style)
	if a.provider != nil {
		a.provider.MatchStyle = commandCloneStylePtr(style)
	}
}

// Search converts the ThemeHit values of the wrapped provider to Hits.
func (a *themeProviderAdapter) Search(ctx context.Context, query string) Hits {
	return func(yield func(CommandHit) bool) {
		if a == nil || a.provider == nil {
			return
		}
		if ctx != nil && ctx.Err() != nil {
			return
		}
		for _, themeHit := range a.provider.Search(query) {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			text := commandDisplayText(themeHit.MatchDisplay)
			hit := Hit{
				Score:        themeHit.Score,
				MatchDisplay: themeHit.MatchDisplay,
				Command:      themeHit.Command,
				Text:         &text,
			}
			if !yield(hit) {
				return
			}
		}
	}
}

// Discover converts the ThemeDiscoveryHit values of the wrapped provider to
// DiscoveryHits.
func (a *themeProviderAdapter) Discover(ctx context.Context) Hits {
	return func(yield func(CommandHit) bool) {
		if a == nil || a.provider == nil {
			return
		}
		if ctx != nil && ctx.Err() != nil {
			return
		}
		for _, themeHit := range a.provider.Discover() {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			text := themeHit.Display
			hit := DiscoveryHit{
				Display: themeHit.Display,
				Command: themeHit.Command,
				Text:    &text,
			}
			if !yield(hit) {
				return
			}
		}
	}
}

// ---------------------------------------------------------------------------
// SimpleCommand and SimpleProvider
// ---------------------------------------------------------------------------

// SimpleCommand is a simple command (Python's SimpleCommand NamedTuple).
type SimpleCommand struct {
	// Name is the name of the command.
	Name string
	// Callback is the callback to invoke when the command is selected.
	Callback any
	// HelpText is the description of the command, or nil.
	HelpText *string
}

// NewSimpleCommand creates a SimpleCommand.
func NewSimpleCommand(name string, callback any, helpText ...string) SimpleCommand {
	command := SimpleCommand{Name: name, Callback: callback}
	if len(helpText) > 0 {
		value := helpText[0]
		command.HelpText = &value
	}
	return command
}

// Help returns the help text of the command, or "" when there is none.
func (c SimpleCommand) Help() string {
	if c.HelpText == nil {
		return ""
	}
	return *c.HelpText
}

// SimpleCommandTuple2 is a two element command tuple (name, callback), as
// accepted by SimpleProvider.
type SimpleCommandTuple2 struct {
	Name     string
	Callback any
}

// SimpleCommandTuple3 is a three element command tuple (name, callback,
// help_text), as accepted by SimpleProvider.
type SimpleCommandTuple3 struct {
	Name     string
	Callback any
	HelpText string
}

// CommandListItem is one item accepted by NewSimpleProvider (Python's
// CommandListItem type alias): a SimpleCommand, a SimpleCommandTuple2/3, or a
// 2 or 3 element array/slice of (name, callback[, help_text]).
type CommandListItem = any

// commandSimpleCommandFromItem converts a CommandListItem to a SimpleCommand
// (Python's SimpleProvider.__init__ command conversion).
func commandSimpleCommandFromItem(item any) (SimpleCommand, error) {
	switch value := item.(type) {
	case SimpleCommand:
		return value, nil
	case *SimpleCommand:
		if value == nil {
			return SimpleCommand{}, fmt.Errorf("Invalid command: None")
		}
		return *value, nil
	case SimpleCommandTuple2:
		return SimpleCommand{Name: value.Name, Callback: value.Callback}, nil
	case SimpleCommandTuple3:
		help := value.HelpText
		return SimpleCommand{Name: value.Name, Callback: value.Callback, HelpText: &help}, nil
	case [2]any:
		return commandSimpleCommandFromFields(value[0], value[1], nil)
	case [3]any:
		return commandSimpleCommandFromFields(value[0], value[1], value[2])
	case []any:
		return commandSimpleCommandFromFieldsSlice(value)
	}
	reflected := reflect.ValueOf(item)
	for reflected.Kind() == reflect.Pointer || reflected.Kind() == reflect.Interface {
		if reflected.IsNil() {
			return SimpleCommand{}, fmt.Errorf("Invalid command: None")
		}
		reflected = reflected.Elem()
	}
	if reflected.Kind() == reflect.Slice || reflected.Kind() == reflect.Array {
		fields := make([]any, 0, reflected.Len())
		for index := 0; index < reflected.Len(); index++ {
			field := reflected.Index(index)
			if field.CanInterface() {
				fields = append(fields, field.Interface())
			} else {
				fields = append(fields, nil)
			}
		}
		return commandSimpleCommandFromFieldsSlice(fields)
	}
	return SimpleCommand{}, fmt.Errorf("Invalid command: %v", item)
}

// commandSimpleCommandFromFieldsSlice builds a SimpleCommand from positional
// fields.
func commandSimpleCommandFromFieldsSlice(fields []any) (SimpleCommand, error) {
	switch len(fields) {
	case 2:
		return commandSimpleCommandFromFields(fields[0], fields[1], nil)
	case 3:
		return commandSimpleCommandFromFields(fields[0], fields[1], fields[2])
	}
	return SimpleCommand{}, fmt.Errorf("Invalid command: %v", fields)
}

// commandSimpleCommandFromFields builds a SimpleCommand from name, callback
// and optional help.
func commandSimpleCommandFromFields(name any, callback any, help any) (SimpleCommand, error) {
	commandName, ok := name.(string)
	if !ok {
		return SimpleCommand{}, fmt.Errorf("Invalid command: %v", []any{name, callback, help})
	}
	command := SimpleCommand{Name: commandName, Callback: callback}
	switch value := help.(type) {
	case nil:
	case string:
		command.HelpText = &value
	case *string:
		command.HelpText = commandCloneStringPtr(value)
	default:
		text := fmt.Sprint(value)
		command.HelpText = &text
	}
	return command, nil
}

// SimpleProvider is a simple provider which the caller can pass commands to
// (Python's SimpleProvider).
type SimpleProvider struct {
	*ProviderBase
	commands []SimpleCommand
}

// NewSimpleProvider creates a SimpleProvider for the given commands (Python's
// SimpleProvider(screen, commands)).
//
// It returns an error when a command item is not a valid command (Python
// raises ValueError).
func NewSimpleProvider(screen any, commands []CommandListItem) (*SimpleProvider, error) {
	converted, err := commandConvertSimpleCommands(commands)
	if err != nil {
		return nil, err
	}
	return &SimpleProvider{
		ProviderBase: NewProviderBase(screen, nil),
		commands:     converted,
	}, nil
}

// commandConvertSimpleCommands validates and converts command items.
func commandConvertSimpleCommands(commands []CommandListItem) ([]SimpleCommand, error) {
	converted := make([]SimpleCommand, 0, len(commands))
	for _, item := range commands {
		command, err := commandSimpleCommandFromItem(item)
		if err != nil {
			return nil, err
		}
		converted = append(converted, command)
	}
	return converted, nil
}

// NewSimpleProviderFactory returns a ProviderFactory which creates a
// SimpleProvider with the given commands for each screen.
func NewSimpleProviderFactory(commands []CommandListItem) (ProviderFactory, error) {
	converted, err := commandConvertSimpleCommands(commands)
	if err != nil {
		return nil, err
	}
	return func(screen any, matchStyle *Style) Provider {
		return &SimpleProvider{
			ProviderBase: NewProviderBase(screen, matchStyle),
			commands:     append([]SimpleCommand(nil), converted...),
		}
	}, nil
}

// Bind sets the screen and match style of the provider and returns it
// (Python's SimpleProvider.__call__).
func (p *SimpleProvider) Bind(screen any, matchStyle *Style) *SimpleProvider {
	if p == nil {
		return nil
	}
	if p.ProviderBase == nil {
		p.ProviderBase = NewProviderBase(screen, matchStyle)
	} else {
		p.ProviderBase.SetScreen(screen)
		p.ProviderBase.SetMatchStyle(matchStyle)
	}
	return p
}

// Call sets the screen and match style of the provider and returns it as a
// Provider (Python's SimpleProvider.__call__).
func (p *SimpleProvider) Call(screen any, matchStyle *Style) Provider {
	bound := p.Bind(screen, matchStyle)
	if bound == nil {
		return nil
	}
	return bound
}

// Commands returns a copy of the provider's commands.
func (p *SimpleProvider) Commands() []SimpleCommand {
	if p == nil {
		return nil
	}
	return append([]SimpleCommand(nil), p.commands...)
}

// Search searches the provider's commands for those matching query (Python's
// SimpleProvider.search).
func (p *SimpleProvider) Search(ctx context.Context, query string) Hits {
	return func(yield func(CommandHit) bool) {
		if p == nil {
			return
		}
		matcher := p.Matcher(query)
		for _, command := range p.commands {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			match := matcher.Match(command.Name)
			if match > 0 {
				text := command.Name
				hit := Hit{
					Score:        match,
					MatchDisplay: matcher.Highlight(command.Name),
					Command:      command.Callback,
					Text:         &text,
					Help:         commandCloneStringPtr(command.HelpText),
				}
				if !yield(hit) {
					return
				}
			}
		}
	}
}

// Discover yields all of the provider's commands as discovery hits (Python's
// SimpleProvider.discover).
func (p *SimpleProvider) Discover(ctx context.Context) Hits {
	return func(yield func(CommandHit) bool) {
		if p == nil {
			return
		}
		for _, command := range p.commands {
			if ctx != nil && ctx.Err() != nil {
				return
			}
			text := command.Name
			hit := DiscoveryHit{
				Display: command.Name,
				Command: command.Callback,
				Text:    &text,
				Help:    commandCloneStringPtr(command.HelpText),
			}
			if !yield(hit) {
				return
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Command
// ---------------------------------------------------------------------------

// Command holds a hit in the CommandList (Python's Command, which extends
// OptionList's Option). The embedded Option supplies the prompt, id and
// disabled state used by OptionList; Hit is the command hit displayed by the
// option.
type Command struct {
	Option
	// Hit is the details of the hit associated with the option (nil for
	// non-command options such as the "No matches found" placeholder).
	Hit CommandHit
}

// CommandOption configures a Command created with NewCommand.
type CommandOption func(*Command)

// WithCommandID sets the ID of a command.
func WithCommandID(id string) CommandOption {
	return func(command *Command) {
		value := id
		command.ID = &value
	}
}

// WithCommandDisabled sets the disabled state of a command.
func WithCommandDisabled(disabled bool) CommandOption {
	return func(command *Command) { command.Disabled = disabled }
}

// NewCommand creates a Command (Python's Command(prompt, hit, id=None,
// disabled=False)).
func NewCommand(prompt VisualType, hit CommandHit, options ...CommandOption) *Command {
	command := &Command{Option: Option{Prompt: prompt}, Hit: hit}
	for _, option := range options {
		if option != nil {
			option(command)
		}
	}
	return command
}

// CommandID returns the ID of the command, or "" when it has none.
func (c *Command) CommandID() string {
	if c == nil || c.ID == nil {
		return ""
	}
	return *c.ID
}

// Less reports whether the command's hit sorts before other's hit (Python's
// Command.__lt__).
func (c *Command) Less(other *Command) bool {
	if c == nil || other == nil {
		return false
	}
	return commandHitsLess(c.Hit, other.Hit)
}

// Equal reports whether the command's hit is equal to other's hit (Python's
// Command.__eq__).
func (c *Command) Equal(other *Command) bool {
	if c == nil || other == nil {
		return c == other
	}
	return commandHitsEqual(c.Hit, other.Hit)
}

// HitScore returns the score of the command's hit.
func (c *Command) HitScore() float64 {
	if c == nil {
		return 0
	}
	return commandHitScore(c.Hit)
}

// Repr returns a representation of the command.
func (c *Command) Repr() string {
	if c == nil {
		return "None"
	}
	id := "None"
	if c.ID != nil {
		id = txpycompat.StrRepr(*c.ID)
	}
	return fmt.Sprintf("Command(%s, id=%s, disabled=%t)", commandDisplayText(c.Prompt), id, c.Disabled)
}

// ---------------------------------------------------------------------------
// CommandList
// ---------------------------------------------------------------------------

// CommandListDefaultCSS is the DEFAULT_CSS of CommandList (Python's
// CommandList.DEFAULT_CSS).
const CommandListDefaultCSS = `
CommandList:ansi {
    & > .option-list--option-highlighted {             
        color: $block-cursor-foreground;
        background: $block-cursor-background;
        text-style: $block-cursor-text-style;    
    }               
}       

CommandList {
    visibility: hidden;
    border-top: blank;
    border-bottom: hkey black;
    border-left: none;
    border-right: none;
    height: auto;
    max-height: 70vh;
    background: transparent;
    padding: 0;
}

CommandList:focus {
    border: blank;
}

CommandList.--visible {
    visibility: visible;
}

CommandList.--populating {
    border-bottom: none;
}

CommandList > .option-list--option-highlighted {
    color: $block-cursor-blurred-foreground;
    background: $block-cursor-blurred-background;
    text-style: $block-cursor-blurred-text-style;        
}


CommandList:nocolor > .option-list--option-highlighted {       
    text-style: reverse;
}

CommandList > .option-list--option {
    padding: 0 2;
    color: $foreground;
    text-style: bold;
}
`

// CommandListError is the base error class for command list errors.
type CommandListError struct {
	Message string
}

// NewCommandListError creates a CommandListError.
func NewCommandListError(message string) *CommandListError {
	return &CommandListError{Message: message}
}

// Error implements the error interface.
func (e *CommandListError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// CommandDuplicateIDError is raised when a duplicate ID is used when adding
// options to a command list (Python's OptionList.DuplicateID).
type CommandDuplicateIDError struct {
	Message string
}

// NewCommandDuplicateIDError creates a CommandDuplicateIDError.
func NewCommandDuplicateIDError(message string) *CommandDuplicateIDError {
	return &CommandDuplicateIDError{Message: message}
}

// Error implements the error interface.
func (e *CommandDuplicateIDError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// CommandOptionDoesNotExistError is raised when a request is made for a
// command that does not exist (Python's OptionList.OptionDoesNotExist).
type CommandOptionDoesNotExistError struct {
	Message string
}

// NewCommandOptionDoesNotExistError creates a CommandOptionDoesNotExistError.
func NewCommandOptionDoesNotExistError(message string) *CommandOptionDoesNotExistError {
	return &CommandOptionDoesNotExistError{Message: message}
}

// Error implements the error interface.
func (e *CommandOptionDoesNotExistError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// CommandList is the command palette command list (Python's CommandList, an
// OptionList subclass with can_focus=False).
//
// It embeds the real OptionList widget. Options added as *Command (or plain
// prompts, which are wrapped in a Command) are stored as the embedded Option of
// each Command; the list remembers the Option -> Command association so the
// OptionList messages and lookups can return typed Commands.
type CommandList struct {
	OptionList

	mu       sync.Mutex
	commands map[*Option]*Command
}

func init() {
	css := CommandListDefaultCSS
	canFocus := false
	allowSelect := false
	RegisterWidgetClass(&CommandList{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         optionListBindings(),
		ComponentClasses: optionListComponentClasses(),
		CanFocus:         &canFocus,
		AllowSelect:      &allowSelect,
	})
}

// NewCommandList creates a CommandList, optionally with initial options
// (Python's CommandList(*content)).
func NewCommandList(options ...any) *CommandList {
	list := &CommandList{commands: map[*Option]*Command{}}
	initOptionListWith(&list.OptionList, list, nil, nil, nil)
	if len(options) > 0 {
		list.AddOptions(options...)
	}
	return list
}

// Init initializes the embedded CommandList for a type that embeds it.
func (l *CommandList) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	if l.commands == nil {
		l.commands = map[*Option]*Command{}
	}
	initOptionListWith(&l.OptionList, owner, nil, nil, options)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (l *CommandList) DOMCSSTypeName() string { return "CommandList" }

// DOMDefaultCSS returns the DEFAULT_CSS of CommandList.
func (l *CommandList) DOMDefaultCSS() string { return CommandListDefaultCSS }

// DOMBindings returns the keyboard bindings of OptionList (inherited).
func (l *CommandList) DOMBindings() []txbinding.BindingType { return optionListBindings() }

// DOMComponentClasses returns the component classes of OptionList (inherited).
func (l *CommandList) DOMComponentClasses() []string { return optionListComponentClasses() }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (l *CommandList) DOMAllowSelect() bool { return false }

// DOMCanFocus returns can_focus=False (Python's CommandList(can_focus=False)).
func (l *CommandList) DOMCanFocus() bool { return false }

// ensureCommandMapLocked initializes the option -> command map. l.mu must be
// held.
func (l *CommandList) ensureCommandMapLocked() {
	if l.commands == nil {
		l.commands = map[*Option]*Command{}
	}
}

// commandToOption converts an option-list item to a Command whose embedded
// Option can be handed to OptionList.
func (l *CommandList) commandToOption(option any) (*Command, bool) {
	switch value := option.(type) {
	case nil:
		return nil, false
	case *Command:
		if value == nil {
			return nil, false
		}
		return value, true
	case Command:
		copied := value
		return &copied, true
	case *Option:
		if value == nil {
			return nil, false
		}
		return &Command{Option: *value}, true
	case Option:
		return &Command{Option: value}, true
	}
	return &Command{Option: Option{Prompt: option}}, true
}

// CommandForOption returns the Command associated with an Option stored in the
// list, or nil when the option was not added through CommandList.
func (l *CommandList) CommandForOption(option *Option) *Command {
	if l == nil || option == nil {
		return nil
	}
	l.mu.Lock()
	command := l.commands[option]
	l.mu.Unlock()
	if command != nil {
		return command
	}
	return &Command{Option: *option}
}

// Options returns a copy of the options in the list as Commands (Python's
// OptionList.options).
func (l *CommandList) Options() []*Command {
	if l == nil {
		return nil
	}
	options := l.OptionList.Options()
	result := make([]*Command, 0, len(options))
	for _, option := range options {
		result = append(result, l.CommandForOption(option))
	}
	return result
}

// HighlightedOption returns the currently highlighted command, or nil
// (Python's OptionList.highlighted_option).
// OptionCount returns the number of options in the list.
func (l *CommandList) OptionCount() int {
	if l == nil {
		return 0
	}
	return l.OptionList.OptionCount()
}

func (l *CommandList) HighlightedOption() *Command {
	if l == nil {
		return nil
	}
	return l.CommandForOption(l.OptionList.HighlightedOption())
}

// SetHighlighted sets the highlighted option index (Python's
// OptionList.highlighted setter). The index is validated (clamped) by the
// embedded OptionList.
func (l *CommandList) SetHighlighted(index *int) {
	if l == nil {
		return
	}
	_ = l.OptionList.SetHighlighted(index)
}

// ClearOptions clears the content of the option list and returns the list
// (Python's OptionList.clear_options).
func (l *CommandList) ClearOptions() *CommandList {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	l.ensureCommandMapLocked()
	clear(l.commands)
	l.mu.Unlock()
	l.OptionList.ClearOptions()
	return l
}

// SetOptions replaces the options in the list and returns the list (Python's
// OptionList.set_options).
func (l *CommandList) SetOptions(options ...any) *CommandList {
	if l == nil {
		return nil
	}
	l.ClearOptions()
	return l.AddOptions(options...)
}

// AddOptions adds new options to the list and returns the list (Python's
// OptionList.add_options).
//
// A nil option marks the previous option as a divider and is not added. As in
// Python, a duplicate ID panics with *CommandDuplicateIDError (use
// AddOptionsChecked for an error result).
func (l *CommandList) AddOptions(options ...any) *CommandList {
	if l == nil {
		return nil
	}
	if err := l.AddOptionsChecked(options...); err != nil {
		panic(err)
	}
	return l
}

// AddOptionsChecked adds new options, returning an error for duplicate IDs
// instead of panicking.
func (l *CommandList) AddOptionsChecked(options ...any) error {
	if l == nil {
		return nil
	}
	converted := make([]OptionListContent, 0, len(options))
	commands := make([]*Command, 0, len(options))
	for _, option := range options {
		command, ok := l.commandToOption(option)
		if !ok {
			converted = append(converted, nil)
			continue
		}
		converted = append(converted, &command.Option)
		commands = append(commands, command)
	}
	l.mu.Lock()
	l.ensureCommandMapLocked()
	for _, command := range commands {
		l.commands[&command.Option] = command
	}
	l.mu.Unlock()
	if _, err := l.OptionList.AddOptions(converted); err != nil {
		return NewCommandDuplicateIDError(err.Error())
	}
	return nil
}

// AddOption adds a new option to the end of the list and returns the list
// (Python's OptionList.add_option).
func (l *CommandList) AddOption(option any) *CommandList {
	if l == nil {
		return nil
	}
	return l.AddOptions(option)
}

// GetOption returns the option with the given ID (Python's
// OptionList.get_option).
func (l *CommandList) GetOption(optionID string) (*Command, error) {
	if l == nil {
		return nil, NewCommandOptionDoesNotExistError(fmt.Sprintf("There is no option with an ID of %s", txpycompat.StrRepr(optionID)))
	}
	option, err := l.OptionList.GetOption(optionID)
	if err != nil {
		return nil, NewCommandOptionDoesNotExistError(err.Error())
	}
	return l.CommandForOption(option), nil
}

// GetOptionIndex returns the index of the option with the given ID (Python's
// OptionList.get_option_index).
func (l *CommandList) GetOptionIndex(optionID string) (int, error) {
	option, err := l.GetOption(optionID)
	if err != nil {
		return 0, err
	}
	index, optionErr := l.OptionList.GetOptionIndex(*option.ID)
	if optionErr != nil {
		return 0, NewCommandOptionDoesNotExistError(optionErr.Error())
	}
	return index, nil
}

// GetOptionAtIndex returns the option at the given index (Python's
// OptionList.get_option_at_index).
func (l *CommandList) GetOptionAtIndex(index int) (*Command, error) {
	if l == nil {
		return nil, NewCommandOptionDoesNotExistError(fmt.Sprintf("There is no option with an index of %d", index))
	}
	option, err := l.OptionList.GetOptionAtIndex(index)
	if err != nil {
		return nil, NewCommandOptionDoesNotExistError(err.Error())
	}
	return l.CommandForOption(option), nil
}

// RemoveOption removes the option with the given ID and returns the list
// (Python's OptionList.remove_option).
func (l *CommandList) RemoveOption(optionID string) (*CommandList, error) {
	if l == nil {
		return nil, nil
	}
	option, err := l.OptionList.GetOption(optionID)
	if err != nil {
		return l, NewCommandOptionDoesNotExistError(err.Error())
	}
	if _, err := l.OptionList.RemoveOption(optionID); err != nil {
		return l, NewCommandOptionDoesNotExistError(err.Error())
	}
	l.forgetOption(option)
	return l, nil
}

// RemoveOptionAtIndex removes the option at the given index and returns the
// list (Python's OptionList.remove_option_at_index).
func (l *CommandList) RemoveOptionAtIndex(index int) (*CommandList, error) {
	if l == nil {
		return nil, nil
	}
	option, err := l.OptionList.GetOptionAtIndex(index)
	if err != nil {
		return l, NewCommandOptionDoesNotExistError(fmt.Sprintf("Unable to remove; there is no option at index %d", index))
	}
	if _, err := l.OptionList.RemoveOptionAtIndex(index); err != nil {
		return l, NewCommandOptionDoesNotExistError(err.Error())
	}
	l.forgetOption(option)
	return l, nil
}

// forgetOption removes option from the Option -> Command mapping.
func (l *CommandList) forgetOption(option *Option) {
	if l == nil || option == nil {
		return
	}
	l.mu.Lock()
	delete(l.commands, option)
	l.mu.Unlock()
}

// ---------------------------------------------------------------------------
// SearchIcon
// ---------------------------------------------------------------------------

// SearchIconDefaultCSS is the DEFAULT_CSS of SearchIcon (Python's
// SearchIcon.DEFAULT_CSS).
const SearchIconDefaultCSS = `
SearchIcon {
    color: #000;  /* required for snapshot tests */
    margin-left: 1;
    margin-top: 1;
    width: 2;
}
`

func init() {
	css := SearchIconDefaultCSS
	inheritCSS := false
	RegisterWidgetClass(&SearchIcon{}, WidgetClassConfig{DefaultCSS: &css})
	RegisterDOMNodeClass(&SearchIcon{}, DOMNodeClassConfig{
		DefaultCSS: &css,
		InheritCSS: &inheritCSS,
	})
}

// SearchIcon is a widget for displaying a search icon before the command
// input (Python's SearchIcon, a Static subclass with inherit_css=False).
type SearchIcon struct {
	Static

	mu   sync.Mutex
	icon string
}

// NewSearchIcon creates a SearchIcon. The icon defaults to "🔎".
func NewSearchIcon(icon ...string) *SearchIcon {
	value := "🔎"
	if len(icon) > 0 {
		value = icon[0]
	}
	widget := &SearchIcon{icon: value}
	initStaticWidget(widget, &widget.Static, value, staticConfig{}, nil)
	return widget
}

// DOMCSSTypeName returns the CSS type name of the widget ("SearchIcon").
func (s *SearchIcon) DOMCSSTypeName() string { return "SearchIcon" }

// DOMDefaultCSS returns the DEFAULT_CSS for SearchIcon.
func (s *SearchIcon) DOMDefaultCSS() string { return SearchIconDefaultCSS }

// DOMInheritCSS returns false (Python's inherit_css=False).
func (s *SearchIcon) DOMInheritCSS() bool { return false }

// Icon returns the icon to display (Python's SearchIcon.icon).
func (s *SearchIcon) Icon() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.icon
}

// SetIcon sets the icon to display.
func (s *SearchIcon) SetIcon(icon string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.icon = icon
	s.mu.Unlock()
}

// Render renders the icon (Python's SearchIcon.render).
func (s *SearchIcon) Render() any { return s.Icon() }

// ---------------------------------------------------------------------------
// CommandInput
// ---------------------------------------------------------------------------

// CommandInputDefaultCSS is the DEFAULT_CSS of CommandInput (Python's
// CommandInput.DEFAULT_CSS).
const CommandInputDefaultCSS = `
CommandInput, CommandInput:focus {
    border: blank;
    width: 1fr;
    padding-left: 0;
    background: transparent;
    background-tint: 0%;
}
`

// commandInputConfig configures a CommandInput created with NewCommandInput.
type commandInputConfig struct {
	placeholder   string
	selectOnFocus *bool
	value         *string
	id            *string
}

// CommandInputOption configures a CommandInput created with NewCommandInput.
type CommandInputOption func(*commandInputConfig)

// WithCommandInputPlaceholder sets the placeholder text of the input.
func WithCommandInputPlaceholder(placeholder string) CommandInputOption {
	return func(config *commandInputConfig) { config.placeholder = placeholder }
}

// WithCommandInputSelectOnFocus sets whether the text is selected on focus.
func WithCommandInputSelectOnFocus(selectOnFocus bool) CommandInputOption {
	return func(config *commandInputConfig) {
		value := selectOnFocus
		config.selectOnFocus = &value
	}
}

// WithCommandInputValue sets the initial value of the input.
func WithCommandInputValue(value string) CommandInputOption {
	return func(config *commandInputConfig) {
		v := value
		config.value = &v
	}
}

// WithCommandInputID sets the ID of the input.
func WithCommandInputID(id string) CommandInputOption {
	return func(config *commandInputConfig) {
		value := id
		config.id = &value
	}
}

// CommandInput is the command palette input control: a real Input subclass
// (Python's CommandInput(Input)).
type CommandInput struct {
	Input
}

func init() {
	css := CommandInputDefaultCSS
	canFocus := true
	RegisterWidgetClass(&CommandInput{}, WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         inputBindings(),
		ComponentClasses: inputComponentClasses(),
		CanFocus:         &canFocus,
	})
}

// initCommandInputBase initializes the embedded Input for a concrete
// CommandInput.
func (i *CommandInput) initCommandInputBase(owner any, config commandInputConfig, widgetOptions []WidgetOption) {
	if owner == nil {
		owner = i
	}
	options := append([]WidgetOption(nil), widgetOptions...)
	if config.id != nil {
		options = append(options, WithID(*config.id))
	}
	inputConfig := defaultInputConfig()
	inputConfig.placeholder = config.placeholder
	if config.selectOnFocus != nil {
		inputConfig.selectOnFocus = *config.selectOnFocus
	}
	if config.value != nil {
		value := *config.value
		inputConfig.value = &value
	}
	i.Input.initInputBase(owner, inputConfig, options)
}

// NewCommandInput creates a CommandInput. SelectOnFocus defaults to true, as
// for Input; the command palette passes select_on_focus=False.
func NewCommandInput(options ...CommandInputOption) *CommandInput {
	config := commandInputConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	input := &CommandInput{}
	input.initCommandInputBase(input, config, nil)
	return input
}

// Init initializes the embedded CommandInput for a type that embeds it.
func (i *CommandInput) Init(owner any, options ...WidgetOption) {
	i.initCommandInputBase(owner, commandInputConfig{}, options)
}

// DOMCSSTypeName returns the CSS type name of the widget ("CommandInput").
func (i *CommandInput) DOMCSSTypeName() string { return "CommandInput" }

// AllowVerticalScroll reports false: the command input is single-line.
func (i *CommandInput) AllowVerticalScroll() bool { return false }

// CheckAction disables the inherited vertical scroll actions so that the
// palette's up/down/page bindings receive those keys (Python scroll actions
// raise SkipAction for a non-vertical-scrollable input).
func (i *CommandInput) CheckAction(action string, parameters ...any) *bool {
	enabled := true
	switch action {
	case "scroll_up", "scroll_down", "page_up", "page_down", "scroll_home", "scroll_end":
		enabled = false
	}
	return &enabled
}

// DOMDefaultCSS returns the DEFAULT_CSS for CommandInput.
func (i *CommandInput) DOMDefaultCSS() string { return CommandInputDefaultCSS }

// ---------------------------------------------------------------------------
// CommandPalette messages
// ---------------------------------------------------------------------------

// CommandPaletteOpened is posted to the App when the command palette is opened
// (Python's CommandPalette.Opened).
type CommandPaletteOpened struct {
	Message
}

// NewCommandPaletteOpened creates a CommandPalette.Opened message.
func NewCommandPaletteOpened() *CommandPaletteOpened {
	message := &CommandPaletteOpened{}
	InitMessage(message)
	return message
}

// CommandPaletteClosed is posted to the App when the command palette is closed
// (Python's CommandPalette.Closed).
type CommandPaletteClosed struct {
	Message
	// OptionSelected is true if an option was selected, false if the palette
	// was closed without selecting an option.
	OptionSelected bool
}

// NewCommandPaletteClosed creates a CommandPalette.Closed message.
func NewCommandPaletteClosed(optionSelected bool) *CommandPaletteClosed {
	message := &CommandPaletteClosed{OptionSelected: optionSelected}
	InitMessage(message)
	return message
}

// CommandPaletteOptionHighlighted is posted to the App when an option is
// highlighted in the command palette (Python's
// CommandPalette.OptionHighlighted).
type CommandPaletteOptionHighlighted struct {
	Message
	// HighlightedEvent is the option highlighted event from the OptionList
	// within the command palette.
	HighlightedEvent MessageItem
}

// NewCommandPaletteOptionHighlighted creates a
// CommandPalette.OptionHighlighted message.
func NewCommandPaletteOptionHighlighted(highlightedEvent MessageItem) *CommandPaletteOptionHighlighted {
	message := &CommandPaletteOptionHighlighted{HighlightedEvent: highlightedEvent}
	InitMessage(message)
	return message
}

func init() {
	RegisterMessageMeta(&CommandPaletteOpened{}, MessageMeta{Bubble: true})
	RegisterMessageMeta(&CommandPaletteClosed{}, MessageMeta{Bubble: true})
	RegisterMessageMeta(&CommandPaletteOptionHighlighted{}, MessageMeta{Bubble: true})
}

// ---------------------------------------------------------------------------
// CommandPalette constants and CSS
// ---------------------------------------------------------------------------

// CommandPaletteAutoFocus is the widget that is focused when the palette is
// opened (Python's CommandPalette.AUTO_FOCUS).
const CommandPaletteAutoFocus = "CommandInput"

// CommandPaletteDefaultPlaceholder is the default placeholder of the command
// input.
const CommandPaletteDefaultPlaceholder = "Search for commands…"

// Command palette timing and ID constants (Python's private Final class
// attributes).
const (
	// CommandPaletteBusyCountdown is how many seconds to wait for commands to
	// come in before showing the palette is busy.
	CommandPaletteBusyCountdown = 0.5
	// CommandPaletteNoMatchesCountdown is how many seconds to wait before
	// showing "No matches found".
	CommandPaletteNoMatchesCountdown = 0.5
	// CommandPaletteResultBatchTime is how long to wait before adding commands
	// to the command list.
	CommandPaletteResultBatchTime = 0.25
	// CommandPaletteNoMatchesID is the ID of the disabled option that shows
	// there were no matches.
	CommandPaletteNoMatchesID = "--no-matches"
	// CommandPaletteGatherCommandsGroup is the group name of the command
	// gathering worker.
	CommandPaletteGatherCommandsGroup = "--textual-command-palette-gather-commands"
)

// CommandPaletteRunOnSelect is the default value of CommandPalette.RunOnSelect
// for newly created palettes (the Go equivalent of Python's class variable
// CommandPalette.run_on_select).
var CommandPaletteRunOnSelect = true

// CommandPaletteDefaultCSS is the DEFAULT_CSS of CommandPalette (Python's
// CommandPalette.DEFAULT_CSS).
const CommandPaletteDefaultCSS = `
CommandPalette:inline {
    /* If the command palette is invoked in inline mode, we may need additional lines. */
    min-height: 20;
}
CommandPalette {
    color: $foreground;
    background: $background 60%;
    align-horizontal: center;        

    #--container {
        display: none;
    }

    &:ansi {
        background: transparent;
    }
}

CommandPalette.-ready {
    #--container {
        display: block;
    }
}


CommandPalette > .command-palette--help-text  {
    color: transparent;
    text-style: dim not bold;
}

CommandPalette > .command-palette--highlight {
    text-style: bold underline;
}   

CommandPalette:nocolor > .command-palette--highlight {
    text-style: underline;
}

CommandPalette > Vertical {
    margin-top: 3; 
    height: 100%;
    visibility: hidden;
    background: $surface;
    &:dark { background: $panel-darken-1; }
}

CommandPalette #--input {
    height: auto;
    visibility: visible;
    border: hkey black 50%;
}

CommandPalette #--input.--list-visible {
    border-bottom: none;
}

CommandPalette #--input Label {
    margin-top: 1;
    margin-left: 1;
}

CommandPalette #--input Button {
    min-width: 7;
    margin-right: 1;
}

CommandPalette #--results {
    overlay: screen;
    height: auto;
}

CommandPalette LoadingIndicator {
    height: auto;
    visibility: hidden;
    border-bottom: hkey $border;
}

CommandPalette LoadingIndicator.--visible {
    visibility: visible;
}
`

// CommandPaletteComponentClasses returns the component classes of the command
// palette (Python's CommandPalette.COMPONENT_CLASSES, which extends
// Screen.COMPONENT_CLASSES with the palette's own component classes).
func CommandPaletteComponentClasses() []string {
	return []string{
		"screen--selection",
		"command-palette--help-text",
		"command-palette--highlight",
	}
}

// CommandPaletteBindings returns the key bindings of the command palette
// (Python's CommandPalette.BINDINGS).
func CommandPaletteBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding(
			"ctrl+end, shift+end",
			"command_list('last')",
			txbinding.WithBindingDescription("Go to bottom"),
			txbinding.WithBindingShow(false),
		),
		txbinding.NewBinding(
			"ctrl+home, shift+home",
			"command_list('first')",
			txbinding.WithBindingDescription("Go to top"),
			txbinding.WithBindingShow(false),
		),
		txbinding.NewBinding("down", "cursor_down", txbinding.WithBindingDescription("Next command"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("escape", "escape", txbinding.WithBindingDescription("Exit the command palette")),
		txbinding.NewBinding(
			"pagedown",
			"command_list('page_down')",
			txbinding.WithBindingDescription("Next page"),
			txbinding.WithBindingShow(false),
		),
		txbinding.NewBinding(
			"pageup",
			"command_list('page_up')",
			txbinding.WithBindingDescription("Previous page"),
			txbinding.WithBindingShow(false),
		),
		txbinding.NewBinding("up", "command_list('cursor_up')", txbinding.WithBindingDescription("Previous command"), txbinding.WithBindingShow(false)),
	}
}

// ---------------------------------------------------------------------------
// CommandPalette
// ---------------------------------------------------------------------------

// commandPaletteConfig collects the keyword arguments of NewCommandPalette.
type commandPaletteConfig struct {
	providers    ProviderSource
	providersSet bool
	placeholder  string
	name         *string
	id           *string
	classes      string
}

// CommandPaletteOption configures a CommandPalette created with
// NewCommandPalette.
type CommandPaletteOption func(*commandPaletteConfig)

// WithCommandPaletteProviders sets the providers to use. If not supplied (or
// nil), the providers declared in the App and the calling Screen are used
// (Python's providers argument).
func WithCommandPaletteProviders(providers ProviderSource) CommandPaletteOption {
	return func(config *commandPaletteConfig) {
		config.providers = providers
		config.providersSet = true
	}
}

// WithCommandPalettePlaceholder sets the placeholder text for the command
// palette.
func WithCommandPalettePlaceholder(placeholder string) CommandPaletteOption {
	return func(config *commandPaletteConfig) { config.placeholder = placeholder }
}

// WithCommandPaletteName sets the name of the command palette.
func WithCommandPaletteName(name string) CommandPaletteOption {
	return func(config *commandPaletteConfig) {
		value := name
		config.name = &value
	}
}

// WithCommandPaletteID sets the ID of the command palette.
func WithCommandPaletteID(id string) CommandPaletteOption {
	return func(config *commandPaletteConfig) {
		value := id
		config.id = &value
	}
}

// WithCommandPaletteClasses sets the initial CSS classes of the command
// palette.
func WithCommandPaletteClasses(classes string) CommandPaletteOption {
	return func(config *commandPaletteConfig) { config.classes = classes }
}

// CommandPalette is the Textual command palette: a SystemModalScreen mounted
// on the app's screen stack (Python's CommandPalette(SystemModalScreen[None])).
type CommandPalette struct {
	SystemModalScreen

	mu sync.Mutex

	// RunOnSelect says if a command should be run when selected by the user
	// (Python's run_on_select class variable). If true then when a user hits
	// Enter on a command match in the result list, or clicks on one with the
	// mouse, the command will be selected and run. If false the input will be
	// filled with the command and then Enter (or the go button) should be
	// pressed.
	RunOnSelect bool

	selectedCommand CommandHit
	busyTimer       *Timer
	noMatchesTimer  *Timer

	suppliedProviders ProviderSource
	providers         []Provider
	hitCount          int
	placeholder       string

	listVisible   bool
	showBusy      bool
	callingScreen any

	gatherMu     sync.Mutex
	gatherCancel context.CancelFunc
	gatherWG     sync.WaitGroup

	providerErrors []error
}

// NewCommandPalette creates a command palette (Python's
// CommandPalette(providers=None, *, placeholder="Search for commands…",
// name=None, id=None, classes=None)).
func NewCommandPalette(options ...CommandPaletteOption) *CommandPalette {
	config := commandPaletteConfig{placeholder: CommandPaletteDefaultPlaceholder}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	palette := &CommandPalette{
		RunOnSelect: CommandPaletteRunOnSelect,
		placeholder: config.placeholder,
	}
	if config.providersSet && config.providers != nil {
		palette.suppliedProviders = append(ProviderSource(nil), config.providers...)
	}
	widgetOptions := make([]WidgetOption, 0, 3)
	if config.name != nil {
		widgetOptions = append(widgetOptions, WithName(*config.name))
	}
	if config.id != nil {
		widgetOptions = append(widgetOptions, WithID(*config.id))
	}
	if config.classes != "" {
		widgetOptions = append(widgetOptions, WithClasses(config.classes))
	}
	palette.SystemModalScreen.Init(palette, widgetOptions...)
	autoFocus := CommandPaletteAutoFocus
	palette.AutoFocus = &autoFocus
	_ = palette.AddClass("--textual-command-palette")
	return palette
}

// DOMDefaultCSS returns the DEFAULT_CSS for CommandPalette.
func (p *CommandPalette) DOMDefaultCSS() string { return CommandPaletteDefaultCSS }

// DOMInheritCSS returns false, inherited from SystemModalScreen (Python's
// CommandPalette._inherit_css).
func (p *CommandPalette) DOMInheritCSS() bool { return false }

// DOMComponentClasses returns the component classes of the command palette.
func (p *CommandPalette) DOMComponentClasses() []string {
	return CommandPaletteComponentClasses()
}

// DOMBindings returns the bindings of the command palette.
func (p *CommandPalette) DOMBindings() []txbinding.BindingType { return CommandPaletteBindings() }

// DOMAutoFocus returns the AUTO_FOCUS selector of the palette.
func (p *CommandPalette) DOMAutoFocus() *string {
	selector := CommandPaletteAutoFocus
	return &selector
}

// IsOpen reports whether a command palette is currently open in app (Python's
// CommandPalette.is_open static method).
func (p *CommandPalette) IsOpen(app any) bool { return CommandPaletteIsOpen(app) }

// CommandPaletteIsOpen reports whether a command palette is currently open in
// app (Python's CommandPalette.is_open).
func CommandPaletteIsOpen(app any) bool {
	screen := commandPaletteAppScreen(app)
	if screen == nil {
		return false
	}
	return commandPaletteHasClass(screen, "--textual-command-palette")
}

// commandScreenBase returns the embedded *Screen for a screen-like value, or
// nil.
func commandScreenBase(node any) *Screen {
	if node == nil {
		return nil
	}
	if screen, ok := node.(*Screen); ok {
		return screen
	}
	if provider, ok := node.(interface{ ScreenBase() *Screen }); ok {
		return provider.ScreenBase()
	}
	return nil
}

// commandAppCommands returns the command providers declared on the app
// (Python's App.COMMANDS).
func commandAppCommands(app any) ProviderSource {
	if app == nil {
		return nil
	}
	if a, ok := app.(*App); ok && a != nil {
		return append(ProviderSource(nil), a.config.commands...)
	}
	if provider, ok := app.(interface{ DOMCommands() []any }); ok {
		return append(ProviderSource(nil), provider.DOMCommands()...)
	}
	if provider, ok := app.(interface{ Commands() []any }); ok {
		return append(ProviderSource(nil), provider.Commands()...)
	}
	return nil
}

// commandScreenCommands returns the command providers declared on the screen
// (Python's Screen.COMMANDS).
func commandScreenCommands(screen any) ProviderSource {
	base := commandScreenBase(screen)
	if base == nil {
		return nil
	}
	return append(ProviderSource(nil), base.Commands...)
}

// ProviderClasses returns the currently available provider source (the Go
// equivalent of Python's CommandPalette._provider_classes).
//
// This is a combination of the command providers defined in the application
// (App.COMMANDS) and those defined in the current screen (Screen.COMMANDS),
// unless providers were supplied to the palette.
func (p *CommandPalette) ProviderClasses() ProviderSource {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	calling := p.callingScreen
	supplied := p.suppliedProviders
	p.mu.Unlock()
	if calling == nil {
		return nil
	}
	if supplied != nil {
		return commandDedupeProviderItems(supplied)
	}
	app := commandPaletteAppOf(calling)
	items := append(ProviderSource(nil), commandAppCommands(app)...)
	items = append(items, commandScreenCommands(calling)...)
	return commandDedupeProviderItems(items)
}

// Providers returns the instantiated providers involved in searches (Python's
// CommandPalette._providers).
func (p *CommandPalette) Providers() []Provider {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Provider(nil), p.providers...)
}

// Placeholder returns the placeholder text of the command input.
func (p *CommandPalette) Placeholder() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.placeholder
}

// ListVisible reports whether the command list is visible (Python's
// _list_visible reactive).
func (p *CommandPalette) ListVisible() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.listVisible
}

// ShowBusy reports whether the busy indicator is visible (Python's _show_busy
// reactive).
func (p *CommandPalette) ShowBusy() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.showBusy
}

// CallingScreen returns the screen that was active when the palette was
// opened (Python's _calling_screen).
func (p *CommandPalette) CallingScreen() any {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.callingScreen
}

// SetCallingScreen sets the calling screen (used by hosts that do not run the
// full mount cycle).
func (p *CommandPalette) SetCallingScreen(screen any) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.callingScreen = screen
	p.mu.Unlock()
}

// SelectedCommand returns the command that was selected by the user (Python's
// _selected_command).
func (p *CommandPalette) SelectedCommand() CommandHit {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.selectedCommand
}

// HitCount returns the number of hits displayed (Python's _hit_count).
func (p *CommandPalette) HitCount() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hitCount
}

// ProviderErrors returns errors raised by providers while searching.
func (p *CommandPalette) ProviderErrors() []error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]error(nil), p.providerErrors...)
}

// recordProviderError records an error raised by a provider.
func (p *CommandPalette) recordProviderError(err error) {
	if p == nil || err == nil {
		return
	}
	p.mu.Lock()
	p.providerErrors = append(p.providerErrors, err)
	p.mu.Unlock()
}

// Compose composes the command palette, returning the content of the screen
// (Python's CommandPalette.compose).
//
// The composition uses the real Vertical, Horizontal, SearchIcon, CommandInput,
// Button, CommandList and LoadingIndicator widgets.
func (p *CommandPalette) Compose() []any {
	searchIcon := NewSearchIcon()
	input := NewCommandInput(
		WithCommandInputPlaceholder(p.Placeholder()),
		WithCommandInputSelectOnFocus(false),
	)
	inputRowChildren := []any{searchIcon, input}
	if !p.RunOnSelect {
		inputRowChildren = append(inputRowChildren, NewButton("\u25b6"))
	}
	commandList := NewCommandList()
	loading := NewLoadingIndicator()
	inputRow := ComposeWith(NewHorizontal(WithID("--input")), inputRowChildren...)
	results := ComposeWith(NewVertical(WithID("--results")), commandList, loading)
	container := ComposeWith(NewVertical(WithID("--container")), inputRow, results)
	return []any{container}
}

// OnCompose composes and mounts the palette's widgets (the behaviour provided
// by Widget for Python's CommandPalette).
func (p *CommandPalette) OnCompose(event *Compose) {
	widgetComposeDirect(p, event)
}

// OnMount configures the command palette once the DOM is ready (Python's
// CommandPalette._on_mount).
func (p *CommandPalette) OnMount(event *Mount) {
	p.postToApp(NewCommandPaletteOpened())
	callingScreen := p.callingScreenFromApp()
	p.mu.Lock()
	p.callingScreen = callingScreen
	p.mu.Unlock()

	matchStyle := p.GetVisualStylePartial("command-palette--highlight")

	items := p.ProviderClasses()
	providers := make([]Provider, 0, len(items))
	for _, item := range items {
		provider := commandInstantiateProvider(item, callingScreen, &matchStyle)
		if provider != nil {
			providers = append(providers, provider)
		}
	}
	p.mu.Lock()
	p.providers = providers
	p.mu.Unlock()
	for _, provider := range providers {
		if base := provider.Base(); base != nil {
			base.PostInit(provider)
		}
	}
	// Child widgets (notably the CommandInput and CommandList) finish mounting
	// after this handler runs, so defer focusing and the initial gather until
	// after the next refresh.
	p.CallAfterRefresh(func() {
		if input := p.commandInput(); input != nil {
			if screen := screenOf(p); screen != nil {
				screen.SetFocus(input, true)
			} else {
				input.Focus()
			}
		}
		p.StartGatherCommands("")
	})
}

// OnUnmount shuts down providers when the command palette is closed (Python's
// CommandPalette._on_unmount).
func (p *CommandPalette) OnUnmount(event *Unmount) {
	p.mu.Lock()
	providers := p.providers
	p.providers = nil
	p.mu.Unlock()
	if len(providers) > 0 {
		var waitGroup sync.WaitGroup
		for _, provider := range providers {
			if provider == nil {
				continue
			}
			waitGroup.Add(1)
			go func(provider Provider) {
				defer waitGroup.Done()
				defer func() {
					if recovered := recover(); recovered != nil {
						p.recordProviderError(commandRecoveredError(recovered))
					}
				}()
				var err error
				if base := provider.Base(); base != nil {
					err = base.ShutdownProvider(context.Background(), provider)
				} else {
					err = provider.Shutdown(context.Background())
				}
				if err != nil {
					p.recordProviderError(err)
				}
			}(provider)
		}
		waitGroup.Wait()
	}
	p.CancelGatherCommands()
	p.WaitForGather()
}

// OnClick handles the click event, allowing clicks on the background to
// dismiss the palette (Python's CommandPalette._on_click).
func (p *CommandPalette) OnClick(event *Click) {
	if event == nil {
		return
	}
	var widget any
	if found, _, err := p.GetWidgetAt(event.ScreenX, event.ScreenY); err == nil {
		widget = found
	}
	if widget == nil {
		widget = event.Widget
	}
	if widget == nil || !commandSameNode(widget, p) {
		return
	}
	p.CancelGatherCommands()
	p.postToApp(NewCommandPaletteClosed(false))
	p.Dismiss()
}

// stopBusyCountdown stops any busy countdown that is in effect (Python's
// CommandPalette._stop_busy_countdown).
func (p *CommandPalette) stopBusyCountdown() {
	if p == nil {
		return
	}
	p.mu.Lock()
	timer := p.busyTimer
	p.busyTimer = nil
	p.mu.Unlock()
	if timer != nil {
		timer.Stop()
	}
}

// becomeBusy shows the busy indicator when the list is visible.
func (p *CommandPalette) becomeBusy() {
	if p.ListVisible() {
		p.setShowBusy(true)
	}
}

// startBusyCountdown starts a countdown to showing that the palette is busy
// searching (Python's CommandPalette._start_busy_countdown).
func (p *CommandPalette) startBusyCountdown() {
	if p == nil {
		return
	}
	p.stopBusyCountdown()
	timer := p.SetTimer(CommandPaletteBusyCountdown, func() { p.becomeBusy() })
	p.mu.Lock()
	p.busyTimer = timer
	p.mu.Unlock()
}

// stopNoMatchesCountdown stops any "No matches" countdown that is in effect
// (Python's CommandPalette._stop_no_matches_countdown).
func (p *CommandPalette) stopNoMatchesCountdown() {
	if p == nil {
		return
	}
	p.mu.Lock()
	timer := p.noMatchesTimer
	p.noMatchesTimer = nil
	p.mu.Unlock()
	if timer != nil {
		timer.Stop()
	}
}

// showNoMatches shows the "No matches found" option after the no matches
// countdown (Python's CommandPalette._show_no_matches).
func (p *CommandPalette) showNoMatches(searchValue string) {
	if searchValue != "" {
		commandList, err := p.commandList()
		if err != nil {
			return
		}
		prompt := rich.NewAlignCenter(rich.NewText("No matches found", rich.WithTextStyle("not bold")))
		option := NewCommand(
			prompt,
			nil,
			WithCommandID(CommandPaletteNoMatchesID),
			WithCommandDisabled(true),
		)
		commandList.AddOption(option)
		p.setListVisible(true)
	} else {
		// The search value was empty, which means we were in discover mode; in
		// that case it makes no sense to show that no matches were found.
		p.setListVisible(false)
	}
}

// startNoMatchesCountdown starts a countdown to showing that there are no
// matches for the query (Python's CommandPalette._start_no_matches_countdown).
func (p *CommandPalette) startNoMatchesCountdown(searchValue string) {
	if p == nil {
		return
	}
	p.stopNoMatchesCountdown()
	timer := p.SetTimer(CommandPaletteNoMatchesCountdown, func() { p.showNoMatches(searchValue) })
	p.mu.Lock()
	p.noMatchesTimer = timer
	p.mu.Unlock()
}

// setListVisible sets the list visible flag and runs its watcher when it
// changes.
func (p *CommandPalette) setListVisible(visible bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	changed := p.listVisible != visible
	p.listVisible = visible
	p.mu.Unlock()
	if changed {
		p.watchListVisible()
	}
}

// watchListVisible reacts to the list visible flag being toggled (Python's
// CommandPalette._watch__list_visible).
func (p *CommandPalette) watchListVisible() {
	visible := p.ListVisible()
	if commandList, err := p.commandList(); err == nil {
		_ = commandList.SetClass(visible, "--visible")
	}
	if inputRow, err := p.QueryOne("#--input"); err == nil && inputRow != nil {
		if node := domNodeOf(inputRow); node != nil {
			_ = node.SetClass(visible, "--list-visible")
		}
	}
	if !visible {
		p.setShowBusy(false)
	}
}

// setShowBusy sets the show busy flag and runs its watcher when it changes.
func (p *CommandPalette) setShowBusy(busy bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	changed := p.showBusy != busy
	p.showBusy = busy
	p.mu.Unlock()
	if changed {
		p.watchShowBusy()
	}
}

// watchShowBusy reacts to the show busy flag being toggled (Python's
// CommandPalette._watch__show_busy).
func (p *CommandPalette) watchShowBusy() {
	busy := p.ShowBusy()
	if loading, err := p.QueryOne("LoadingIndicator"); err == nil && loading != nil {
		if node := domNodeOf(loading); node != nil {
			_ = node.SetClass(busy, "--visible")
		}
	}
	if commandList, err := p.commandList(); err == nil {
		_ = commandList.SetClass(busy, "--populating")
	}
}

// commandList returns the palette's CommandList widget.
func (p *CommandPalette) commandList() (*CommandList, error) {
	node, err := p.QueryOne("CommandList")
	if err != nil {
		return nil, err
	}
	list, ok := node.(*CommandList)
	if !ok || list == nil {
		return nil, NewNoMatches("CommandList not found")
	}
	return list, nil
}

// commandInput returns the palette's CommandInput widget, or nil.
func (p *CommandPalette) commandInput() *CommandInput {
	node, err := p.QueryOne("CommandInput")
	if err != nil || node == nil {
		return nil
	}
	input, _ := node.(*CommandInput)
	return input
}

// SearchFor searches for a given search value amongst all of the command
// providers, yielding the hits as they arrive (Python's
// CommandPalette._search_for).
func (p *CommandPalette) SearchFor(ctx context.Context, searchValue string) Hits {
	return func(yield func(CommandHit) bool) {
		if ctx == nil {
			ctx = context.Background()
		}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		p.mu.Lock()
		providers := append([]Provider(nil), p.providers...)
		p.mu.Unlock()

		// Set up a channel to stream in the command hits from all providers.
		hits := make(chan CommandHit)
		var waitGroup sync.WaitGroup

		// Fire up an instance of each command provider, in a goroutine, and
		// have them go start looking for hits.
		for _, provider := range providers {
			if provider == nil {
				continue
			}
			waitGroup.Add(1)
			go func(provider Provider) {
				defer waitGroup.Done()
				defer func() {
					if recovered := recover(); recovered != nil {
						p.recordProviderError(commandRecoveredError(recovered))
					}
				}()
				if base := provider.Base(); base != nil && !base.WaitInit(ctx) {
					return
				}
				var sequence Hits
				if searchValue != "" {
					sequence = provider.Search(ctx, searchValue)
				} else {
					sequence = provider.Discover(ctx)
				}
				if sequence == nil {
					return
				}
				for hit := range sequence {
					if hit == nil {
						continue
					}
					select {
					case hits <- hit:
					case <-ctx.Done():
						return
					}
				}
			}(provider)
		}
		go func() {
			waitGroup.Wait()
			close(hits)
		}()

		// Set up a delay for showing that we're busy.
		p.startBusyCountdown()

		// Assume the search isn't aborted.
		aborted := false
		for hit := range hits {
			if !yield(hit) {
				aborted = true
				break
			}
		}

		if !aborted {
			p.stopBusyCountdown()
		}
		// Ensure all of the searches are cancelled and have finished.
		cancel()
		for range hits {
		}
	}
}

// RefreshCommandList refreshes the command list with the given commands
// (Python's CommandPalette._refresh_command_list).
func (p *CommandPalette) RefreshCommandList(commandList *CommandList, commands []*Command, clearCurrent bool) {
	if p == nil || commandList == nil {
		return
	}
	p.refreshCommandList(commandList, commands, clearCurrent)
}

// refreshCommandList implements Python's _refresh_command_list.
//
// Note that, as in Python, clearCurrent is not used.
func (p *CommandPalette) refreshCommandList(commandList *CommandList, commands []*Command, clearCurrent bool) {
	_ = clearCurrent
	sortedCommands := make([]*Command, 0, len(commands))
	for _, command := range commands {
		if command != nil {
			sortedCommands = append(sortedCommands, command)
		}
	}
	sort.SliceStable(sortedCommands, func(i, j int) bool {
		return sortedCommands[i].HitScore() > sortedCommands[j].HitScore()
	})
	commandList.ClearOptions()
	options := make([]any, len(sortedCommands))
	for index, command := range sortedCommands {
		options[index] = command
	}
	commandList.AddOptions(options...)
	if len(sortedCommands) > 0 {
		commandList.SetHighlighted(commandIntPtr(0))
	}
	count := commandList.OptionCount()
	p.setListVisible(count > 0)
	p.mu.Lock()
	p.hitCount = count
	p.mu.Unlock()
}

// GatherCommands gathers all of the commands that match the search value,
// synchronously (Python's CommandPalette._gather_commands).
func (p *CommandPalette) GatherCommands(searchValue string) {
	p.gatherCommands(context.Background(), searchValue)
}

// gatherCommands implements Python's _gather_commands worker.
func (p *CommandPalette) gatherCommands(ctx context.Context, searchValue string) {
	if p == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	gatheredCommands := make([]*Command, 0)
	commandList, err := p.commandList()
	if err != nil {
		return
	}

	// If there's just one option in the list, and it's the item that tells the
	// user there were no matches, remove it; we're starting a new search.
	if commandList.OptionCount() == 1 {
		if first, err := commandList.GetOptionAtIndex(0); err == nil && first != nil &&
			first.ID != nil && *first.ID == CommandPaletteNoMatchesID {
			_, _ = commandList.RemoveOption(CommandPaletteNoMatchesID)
		}
	}

	commandID := 0
	p.setShowBusy(false)

	// A flag to keep track of if the current content of the command hit list
	// needs to be cleared.
	clearCurrent := true
	lastUpdate := GetTime()

	searchRoutine := p.SearchFor(ctx, searchValue)
	searchRoutine(func(hit CommandHit) bool {
		if ctx.Err() != nil {
			return false
		}
		prompt := p.buildPrompt(hit)
		gatheredCommands = append(gatheredCommands, NewCommand(
			prompt,
			hit,
			WithCommandID(strconv.Itoa(commandID)),
		))
		if ctx.Err() != nil {
			return false
		}
		now := GetTime()
		if now-lastUpdate > CommandPaletteResultBatchTime {
			p.refreshCommandList(commandList, gatheredCommands, clearCurrent)
			clearCurrent = false
			lastUpdate = now
		}
		commandID++
		return true
	})

	// On the way out, if we're still in play, ensure everything has been
	// dropped into the command list.
	if ctx.Err() == nil {
		p.refreshCommandList(commandList, gatheredCommands, clearCurrent)
	}

	// One way or another, we're not busy any more.
	p.setShowBusy(false)

	// If we didn't get any hits, and we're not cancelled, that would mean
	// nothing was found.
	if commandList.OptionCount() == 0 && ctx.Err() == nil {
		p.mu.Lock()
		p.hitCount = 0
		p.mu.Unlock()
		p.startNoMatchesCountdown(searchValue)
	}

	_ = p.AddClass("-ready")
}

// StartGatherCommands starts gathering commands in the background, cancelling
// any previous gather (Python's exclusive worker calling _gather_commands).
func (p *CommandPalette) StartGatherCommands(searchValue string) {
	if p == nil {
		return
	}
	p.CancelGatherCommands()
	ctx, cancel := context.WithCancel(context.Background())
	p.gatherMu.Lock()
	p.gatherCancel = cancel
	p.gatherWG.Add(1)
	p.gatherMu.Unlock()
	go func() {
		defer p.gatherWG.Done()
		defer cancel()
		p.gatherCommands(ctx, searchValue)
	}()
}

// WaitForGather waits for any background command gathering to finish.
func (p *CommandPalette) WaitForGather() {
	if p == nil {
		return
	}
	p.gatherWG.Wait()
}

// CancelGatherCommands cancels any operation that is gathering commands
// (Python's CommandPalette._cancel_gather_commands).
func (p *CommandPalette) CancelGatherCommands() {
	if p == nil {
		return
	}
	p.gatherMu.Lock()
	cancel := p.gatherCancel
	p.gatherCancel = nil
	p.gatherMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// buildPrompt turns a hit into the prompt displayed in the command list
// (Python's CommandPalette._gather_commands.build_prompt).
func (p *CommandPalette) buildPrompt(hit CommandHit) *Content {
	parts := make([]any, 0, 2)
	prompt := hit.HitPrompt()
	switch value := prompt.(type) {
	case *rich.Text:
		if content, err := ContentFromRichText(value); err == nil && content != nil {
			parts = append(parts, content)
		} else {
			parts = append(parts, NewContent(commandDisplayText(prompt)))
		}
	case rich.Text:
		copied := value
		if content, err := ContentFromRichText(&copied); err == nil && content != nil {
			parts = append(parts, content)
		} else {
			parts = append(parts, NewContent(commandDisplayText(prompt)))
		}
	default:
		content, err := ContentFromMarkup(prompt)
		if err != nil || content == nil {
			content = NewContent(commandDisplayText(prompt))
		}
		parts = append(parts, content)
	}

	// Optional help text.
	if help := hit.HitHelp(); help != nil && *help != "" {
		helpStyle := p.componentStyle("command-palette--help-text")
		helpContent, err := ContentFromMarkup(*help)
		if err != nil || helpContent == nil {
			helpContent = NewContent(*help)
		}
		parts = append(parts, helpContent.StylizeBefore(helpStyle))
	}

	return NewContent("\n").Join(parts)
}

// componentStyle returns the Style of a component class of the palette
// (Python's Style.from_styles(self.get_component_styles(name))).
func (p *CommandPalette) componentStyle(name string) Style {
	if p == nil {
		return NullStyle
	}
	styles, err := p.GetComponentStyles(name)
	if err != nil || styles == nil {
		return NullStyle
	}
	return StyleFromStyles(&styles.StylesBase)
}

// OnInputChanged reacts to input in the command palette (Python's
// CommandPalette._input handler for Input.Changed).
func (p *CommandPalette) OnInputChanged(event *InputChanged) {
	if event == nil {
		return
	}
	event.Stop()
	p.CancelGatherCommands()
	p.stopNoMatchesCountdown()
	p.StartGatherCommands(strings.TrimSpace(event.Value))
}

// OnOptionListOptionSelected reacts to a command being selected from the
// dropdown (Python's CommandPalette._select_command).
func (p *CommandPalette) OnOptionListOptionSelected(event *OptionListOptionSelected) {
	if event == nil {
		return
	}
	event.Stop()
	p.CancelGatherCommands()
	hit := p.hitFromOption(event.Option)
	if hit == nil {
		return
	}
	input := p.commandInput()
	if input != nil {
		// Python: with self.prevent(Input.Changed): input.value = str(hit.text)
		restore := p.Prevent((*InputChanged)(nil))
		_ = input.SetValue(hit.HitText())
		p.mu.Lock()
		p.selectedCommand = hit
		p.mu.Unlock()
		restore()
		input.ActionEnd()
	} else {
		p.mu.Lock()
		p.selectedCommand = hit
		p.mu.Unlock()
	}
	p.setListVisible(false)
	if commandList, err := p.commandList(); err == nil {
		commandList.ClearOptions()
	}
	p.mu.Lock()
	p.hitCount = 0
	p.mu.Unlock()
	if p.RunOnSelect {
		p.selectOrCommand(nil)
	}
}

// hitFromOption extracts the hit for an Option from the palette's command
// list.
func (p *CommandPalette) hitFromOption(option *Option) CommandHit {
	if option == nil {
		return nil
	}
	if commandList, err := p.commandList(); err == nil {
		if command := commandList.CommandForOption(option); command != nil {
			return command.Hit
		}
	}
	return nil
}

// OnInputSubmitted handles the Input.Submitted event (Python's
// CommandPalette._select_or_command).
func (p *CommandPalette) OnInputSubmitted(event *InputSubmitted) {
	p.selectOrCommand(event)
}

// OnButtonPressed handles the Button.Pressed event (Python's
// CommandPalette._select_or_command).
func (p *CommandPalette) OnButtonPressed(event *ButtonPressed) {
	p.selectOrCommand(event)
}

// selectOrCommand selects or executes a command depending on context
// (Python's CommandPalette._select_or_command).
func (p *CommandPalette) selectOrCommand(event MessageItem) {
	if event != nil {
		event.Stop()
	}
	if p.ListVisible() {
		commandList, err := p.commandList()
		if err != nil {
			return
		}
		// If nothing in the list is highlighted yet, cause the first
		// completion to be highlighted.
		if commandList.Highlighted() == nil {
			p.ActionCursorDown()
			// If there is one option, assume the user wants to select it.
			if commandList.OptionCount() == 1 {
				p.ActionCommandList("select")
			}
		} else {
			// The list is visible and something is highlighted; the user made
			// a selection gesture, so select it.
			p.ActionCommandList("select")
		}
		return
	}
	// The list isn't visible, which means that if we have a command, we should
	// return it to the parent screen and let it decide what to do with it.
	p.mu.Lock()
	selected := p.selectedCommand
	p.mu.Unlock()
	if selected != nil {
		p.CancelGatherCommands()
		p.postToApp(NewCommandPaletteClosed(true))
		p.delayUpdate()
		p.Dismiss()
		p.scheduleCommand(selected.HitCallback())
	}
}

// OnOptionListOptionHighlighted stops any unused events so they don't leak to
// the application (Python's CommandPalette._stop_event_leak).
func (p *CommandPalette) OnOptionListOptionHighlighted(event *OptionListOptionHighlighted) {
	if event == nil {
		return
	}
	event.Stop()
	p.postToApp(NewCommandPaletteOptionHighlighted(event))
}

// ActionEscape handles a request to escape out of the command palette
// (Python's CommandPalette._action_escape).
func (p *CommandPalette) ActionEscape() {
	p.CancelGatherCommands()
	p.postToApp(NewCommandPaletteClosed(false))
	p.Dismiss()
}

// ActionCommandList passes an action on to the CommandList (Python's
// CommandPalette._action_command_list).
func (p *CommandPalette) ActionCommandList(action string) {
	commandList, err := p.commandList()
	if err != nil {
		return
	}
	switch action {
	case "last":
		commandList.ActionLast()
	case "first":
		commandList.ActionFirst()
	case "page_down":
		commandList.ActionPageDown()
	case "page_up":
		commandList.ActionPageUp()
	case "cursor_down":
		commandList.ActionCursorDown()
	case "cursor_up":
		commandList.ActionCursorUp()
	case "select":
		commandList.ActionSelect()
	}
}

// ActionCursorDown handles the cursor down action: it either opens the command
// list, if it's closed but has options, or cursors through the options
// (Python's CommandPalette._action_cursor_down).
func (p *CommandPalette) ActionCursorDown() {
	commandList, err := p.commandList()
	if err != nil {
		return
	}
	count := commandList.OptionCount()
	if count > 0 && !p.ListVisible() {
		p.setListVisible(true)
		commandList.SetHighlighted(commandIntPtr(0))
	} else if count > 0 {
		first, err := commandList.GetOptionAtIndex(0)
		if err != nil || first == nil || first.ID == nil || *first.ID != CommandPaletteNoMatchesID {
			p.ActionCommandList("cursor_down")
		}
	}
}

// callingScreenFromApp returns the screen below the palette in the app's
// screen stack (Python's app.screen_stack[-2]).
func (p *CommandPalette) callingScreenFromApp() any {
	app := p.App()
	if app == nil {
		return nil
	}
	stackProvider, ok := app.(interface{ ScreenStack() []any })
	if !ok {
		return nil
	}
	stack := stackProvider.ScreenStack()
	for index := len(stack) - 1; index >= 0; index-- {
		if !commandSameNode(stack[index], p) {
			return stack[index]
		}
	}
	return nil
}

// postToApp posts a message to the app (Python's app.post_message).
func (p *CommandPalette) postToApp(message MessageItem) bool {
	if p == nil || message == nil {
		return false
	}
	if app := p.App(); app != nil {
		if poster, ok := app.(interface{ PostMessage(message any) bool }); ok {
			return poster.PostMessage(message)
		}
	}
	return p.PostMessage(message)
}

// delayUpdate calls app.delay_update when the app provides it.
func (p *CommandPalette) delayUpdate() {
	if app := p.App(); app != nil {
		if updater, ok := app.(interface{ DelayUpdate(...float64) }); ok {
			updater.DelayUpdate()
		}
	}
}

// scheduleCommand invokes a command callback after the current messages are
// processed (Python's app.call_later(self._selected_command.command)).
func (p *CommandPalette) scheduleCommand(callback any) {
	if callback == nil {
		return
	}
	run := func() {
		if err := commandInvokeCallback(callback); err != nil {
			p.recordProviderError(err)
		}
	}
	if app := p.App(); app != nil {
		if scheduler, ok := app.(interface{ CallLater(func()) bool }); ok {
			if scheduler.CallLater(run) {
				return
			}
		}
	}
	p.CallLater(run)
}

// commandInvokeCallback calls a command callback. Supported shapes are:
// func(), func() error, func() *AwaitComplete, and values implementing
// interface{ Run() error } or interface{ Run() }.
func commandInvokeCallback(callback any) error {
	switch cb := callback.(type) {
	case nil:
		return nil
	case func():
		cb()
		return nil
	case func() error:
		return cb()
	case func() *AwaitComplete:
		if await := cb(); await != nil {
			return await.Await()
		}
		return nil
	case interface{ Run() error }:
		return cb.Run()
	case interface{ Run() }:
		cb.Run()
		return nil
	case interface{ Call() error }:
		return cb.Call()
	case interface{ Call() }:
		cb.Call()
		return nil
	}
	return fmt.Errorf("command palette: unsupported command callback %T", callback)
}

// ---------------------------------------------------------------------------
// Command palette app / screen helpers
// ---------------------------------------------------------------------------

// commandPaletteAppOf returns the app associated with node.
func commandPaletteAppOf(node any) any {
	if node == nil {
		return nil
	}
	if host, ok := node.(interface{ App() AppHost }); ok {
		if app := host.App(); app != nil {
			return app
		}
	}
	if base := commandScreenBase(node); base != nil {
		if app := base.App(); app != nil {
			return app
		}
	}
	return nil
}

// commandPaletteAppScreen returns the active screen of app.
func commandPaletteAppScreen(app any) any {
	if app == nil {
		return nil
	}
	if screen, ok := app.(*Screen); ok {
		return screen
	}
	if host, ok := app.(interface{ Screen() any }); ok {
		return host.Screen()
	}
	return nil
}

// commandPaletteHasClass reports whether node has the given CSS class.
func commandPaletteHasClass(node any, className string) bool {
	if node == nil {
		return false
	}
	if dn := domNodeOf(node); dn != nil {
		return dn.HasClass(className)
	}
	if checker, ok := node.(interface{ HasClass(...string) bool }); ok {
		return checker.HasClass(className)
	}
	return false
}

// commandSameNode reports whether two node values refer to the same DOM node.
func commandSameNode(first, second any) bool {
	firstNode := domNodeOf(first)
	secondNode := domNodeOf(second)
	if firstNode == nil && secondNode == nil {
		return first == nil && second == nil
	}
	return firstNode != nil && firstNode == secondNode
}

// commandReflectIsNil reports whether a reflected value is nil for nillable
// kinds (used to ignore typed-nil provider instances).
func commandReflectIsNil(value reflect.Value) bool {
	if !value.IsValid() {
		return true
	}
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}

// Transitional aliases for the real widget messages that replaced the old
// command palette stand-in messages. on.go's generated handler interfaces
// reference these names until they are regenerated.
type (
	commandButtonPressedMessage  = ButtonPressed
	commandInputChangedMessage   = InputChanged
	commandInputSubmittedMessage = InputSubmitted
	commandOptionMessage         = OptionListOptionMessage
)

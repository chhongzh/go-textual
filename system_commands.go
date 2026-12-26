package textual

// system_commands.go is a Go port of textual/system_commands.py.
//
// This module contains SystemCommandsProvider, a command palette command
// provider for Textual system commands. It is installed by the App base class
// automatically.
//
// The command palette's Provider/Hit/DiscoveryHit types live in a separate
// module (command.py). So that this file does not collide with a later
// command.go, the hit types here are named SystemHit and
// SystemDiscoveryHit; their fields mirror Python's Hit and DiscoveryHit.

import (
	"fmt"
	"iter"
	"reflect"
	"sort"
	"strings"
)

// SystemCommandEntry is one system command returned by
// App.get_system_commands (Python's app.SystemCommand named tuple).
type SystemCommandEntry struct {
	// Title is the title of the command (used in search).
	Title string
	// Help is additional help text, shown under the title.
	Help string
	// Callback is invoked when the command is selected.
	Callback any
	// Discover reports whether the command should show when the search is
	// empty.
	Discover bool
}

// SystemDiscoveryHit holds the details of a single discovered system command
// (mirrors Python's command.DiscoveryHit).
type SystemDiscoveryHit struct {
	// Display is the string shown for the hit.
	Display any
	// Command is the callback to invoke when the command is chosen.
	Command any
	// Text is the plain-text form of the display.
	Text *string
	// Help is optional help text for the command.
	Help *string
}

// Prompt returns the prompt to use when displaying the hit (Python's
// DiscoveryHit.prompt).
func (h SystemDiscoveryHit) Prompt() any { return h.Display }

// Score returns the score of a discovery hit, which is always 0 (Python's
// DiscoveryHit.score).
func (h SystemDiscoveryHit) Score() float64 { return 0 }

// SystemHit holds the details of a single command search hit (mirrors
// Python's command.Hit).
type SystemHit struct {
	// Score is the match score, between 0 (no match) and 1 (complete match).
	Score float64
	// MatchDisplay is the string or Rich renderable representation of the
	// hit.
	MatchDisplay any
	// Command is the callback to invoke when the command is chosen.
	Command any
	// Text is the plain-text form of the command, if MatchDisplay is not
	// simple text.
	Text *string
	// Help is optional help text for the command.
	Help *string
}

// Prompt returns the prompt to use when displaying the hit (Python's
// Hit.prompt).
func (h SystemHit) Prompt() any { return h.MatchDisplay }

// SystemCommandsProviderOption configures SystemCommandsProvider.
type SystemCommandsProviderOption func(*SystemCommandsProvider)

// WithSystemCommandsMatchStyle sets the match style used when highlighting
// hits.
func WithSystemCommandsMatchStyle(style Style) SystemCommandsProviderOption {
	return func(provider *SystemCommandsProvider) {
		value := style
		provider.MatchStyle = &value
	}
}

// SystemCommandsProvider is a source of command palette commands that run
// app-wide tasks (Python's SystemCommandsProvider).
type SystemCommandsProvider struct {
	// App is the running app (anything exposing GetSystemCommands).
	App any
	// Screen is the active screen passed to GetSystemCommands.
	Screen any
	// MatchStyle is the style used to highlight matched characters, or nil
	// for the default.
	MatchStyle *Style
}

// NewSystemCommandsProvider creates a SystemCommandsProvider for the given
// app and screen.
func NewSystemCommandsProvider(app any, screen any, options ...SystemCommandsProviderOption) *SystemCommandsProvider {
	provider := &SystemCommandsProvider{App: app, Screen: screen}
	for _, option := range options {
		if option != nil {
			option(provider)
		}
	}
	return provider
}

// Matcher creates a fuzzy Matcher for the query (Python's Provider.matcher).
func (p *SystemCommandsProvider) Matcher(query string, caseSensitive ...bool) *Matcher {
	sensitive := false
	if len(caseSensitive) > 0 {
		sensitive = caseSensitive[0]
	}
	options := []MatcherOption{WithMatcherCaseSensitive(sensitive)}
	if p != nil && p.MatchStyle != nil {
		options = append(options, WithMatcherMatchStyle(*p.MatchStyle))
	}
	return NewMatcher(query, options...)
}

// Discover returns the commands that can be discovered (Python's
// SystemCommandsProvider.discover).
//
// Commands are sorted by title, and only those with Discover set are
// returned.
func (p *SystemCommandsProvider) Discover() []SystemDiscoveryHit {
	if p == nil {
		return nil
	}
	commands := p.Commands()
	sort.SliceStable(commands, func(left, right int) bool {
		return commands[left].Title < commands[right].Title
	})
	hits := make([]SystemDiscoveryHit, 0, len(commands))
	for _, command := range commands {
		if !command.Discover {
			continue
		}
		hits = append(hits, SystemDiscoveryHit{
			Display: command.Title,
			Command: command.Callback,
			Help:    systemCommandHelp(command.Help),
		})
	}
	return hits
}

// systemCommandHelp returns a pointer to help, or nil when help is empty.
func systemCommandHelp(help string) *string {
	if help == "" {
		return nil
	}
	return &help
}

// Search returns command hits matching query (Python's
// SystemCommandsProvider.search).
func (p *SystemCommandsProvider) Search(query string) []SystemHit {
	if p == nil {
		return nil
	}
	matcher := p.Matcher(query)
	hits := make([]SystemHit, 0)
	for _, command := range p.Commands() {
		score := matcher.Match(command.Title)
		if score > 0 {
			hits = append(hits, SystemHit{
				Score:        score,
				MatchDisplay: matcher.Highlight(command.Title),
				Command:      command.Callback,
				Help:         systemCommandHelp(command.Help),
			})
		}
	}
	return hits
}

// Commands calls app.GetSystemCommands(screen) and converts the result to a
// slice of SystemCommandEntry.
func (p *SystemCommandsProvider) Commands() []SystemCommandEntry {
	if p == nil || p.App == nil {
		return nil
	}
	commands, err := systemCommandsOf(p.App, p.Screen)
	if err != nil {
		return nil
	}
	return commands
}

// systemCommandsOf invokes GetSystemCommands on app using interfaces or
// reflection and converts the result.
func systemCommandsOf(app any, screen any) ([]SystemCommandEntry, error) {
	if app == nil {
		return nil, nil
	}
	// Fast paths for direct Go types.
	switch provider := app.(type) {
	case interface {
		GetSystemCommands(screen any) []SystemCommandEntry
	}:
		return provider.GetSystemCommands(screen), nil
	case interface {
		GetSystemCommands() []SystemCommandEntry
	}:
		return provider.GetSystemCommands(), nil
	case interface {
		GetSystemCommands(screen any) iter.Seq[SystemCommandEntry]
	}:
		var entries []SystemCommandEntry
		for entry := range provider.GetSystemCommands(screen) {
			entries = append(entries, entry)
		}
		return entries, nil
	case interface {
		GetSystemCommands() iter.Seq[SystemCommandEntry]
	}:
		var entries []SystemCommandEntry
		for entry := range provider.GetSystemCommands() {
			entries = append(entries, entry)
		}
		return entries, nil
	case interface {
		GetSystemCommands(screen any) []any
	}:
		return systemCommandEntriesFromSlice(provider.GetSystemCommands(screen))
	}

	// Reflection fallback.
	value := reflect.ValueOf(app)
	method := value.MethodByName("GetSystemCommands")
	if !method.IsValid() {
		return nil, fmt.Errorf("app %T has no GetSystemCommands method", app)
	}
	methodType := method.Type()
	var results []reflect.Value
	switch methodType.NumIn() {
	case 0:
		results = method.Call(nil)
	case 1:
		screenValue, err := workConvertArg(screen, methodType.In(0))
		if err != nil {
			screenValue = reflect.Zero(methodType.In(0))
		}
		results = method.Call([]reflect.Value{screenValue})
	default:
		return nil, fmt.Errorf("GetSystemCommands has unsupported signature")
	}
	if len(results) == 0 {
		return nil, nil
	}
	if len(results) >= 2 {
		last := results[len(results)-1]
		if errValue, ok := last.Interface().(error); ok && !last.IsNil() {
			return nil, errValue
		}
	}
	converted, ok := systemCommandEntriesFromReflect(results[0])
	if !ok {
		return nil, fmt.Errorf("unsupported GetSystemCommands result %T", results[0].Interface())
	}
	return converted, nil
}

// systemCommandEntriesFromSlice converts a heterogeneous slice.
func systemCommandEntriesFromSlice(values []any) ([]SystemCommandEntry, error) {
	entries := make([]SystemCommandEntry, 0, len(values))
	for _, value := range values {
		entry, err := systemCommandEntryFromValue(value)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// systemCommandEntriesFromReflect converts a reflected slice or iterator.
func systemCommandEntriesFromReflect(value reflect.Value) ([]SystemCommandEntry, bool) {
	if !value.IsValid() {
		return nil, true
	}
	if value.CanInterface() {
		if entries, ok := value.Interface().([]SystemCommandEntry); ok {
			return entries, true
		}
		// iter.Seq[SystemCommandEntry]
		if seq, ok := value.Interface().(iter.Seq[SystemCommandEntry]); ok {
			var entries []SystemCommandEntry
			for entry := range seq {
				entries = append(entries, entry)
			}
			return entries, true
		}
		if seq, ok := value.Interface().(iter.Seq[any]); ok {
			var entries []SystemCommandEntry
			for item := range seq {
				entry, err := systemCommandEntryFromValue(item)
				if err != nil {
					return nil, false
				}
				entries = append(entries, entry)
			}
			return entries, true
		}
	}
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil, true
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Slice && value.Kind() != reflect.Array {
		return nil, false
	}
	entries := make([]SystemCommandEntry, 0, value.Len())
	for index := 0; index < value.Len(); index++ {
		item := value.Index(index)
		if !item.IsValid() || !item.CanInterface() {
			return nil, false
		}
		entry, err := systemCommandEntryFromValue(item.Interface())
		if err != nil {
			return nil, false
		}
		entries = append(entries, entry)
	}
	return entries, true
}

// systemCommandEntryFromValue converts a tuple, struct or map into a
// SystemCommandEntry.
func systemCommandEntryFromValue(value any) (SystemCommandEntry, error) {
	if entry, ok := value.(SystemCommandEntry); ok {
		return entry, nil
	}
	if structure, ok := value.(struct {
		Title    string
		Help     string
		Callback any
		Discover bool
	}); ok {
		return SystemCommandEntry{Title: structure.Title, Help: structure.Help, Callback: structure.Callback, Discover: structure.Discover}, nil
	}
	if value == nil {
		return SystemCommandEntry{}, fmt.Errorf("nil system command")
	}
	// Map form.
	if mapping, ok := value.(map[string]any); ok {
		return systemCommandEntryFromMap(mapping)
	}
	reflected := reflect.ValueOf(value)
	for reflected.Kind() == reflect.Pointer || reflected.Kind() == reflect.Interface {
		if reflected.IsNil() {
			return SystemCommandEntry{}, fmt.Errorf("nil system command")
		}
		reflected = reflected.Elem()
	}
	switch reflected.Kind() {
	case reflect.Struct:
		return systemCommandEntryFromStruct(reflected)
	case reflect.Slice, reflect.Array:
		fields := make([]any, reflected.Len())
		for index := 0; index < reflected.Len(); index++ {
			item := reflected.Index(index)
			if item.CanInterface() {
				fields[index] = item.Interface()
			}
		}
		return systemCommandEntryFromFields(fields)
	}
	return SystemCommandEntry{}, fmt.Errorf("cannot convert %T to a system command", value)
}

// systemCommandEntryFromFields builds an entry from positional fields
// (title, help, callback, discover).
func systemCommandEntryFromFields(fields []any) (SystemCommandEntry, error) {
	if len(fields) < 3 {
		return SystemCommandEntry{}, fmt.Errorf("system command requires at least 3 fields")
	}
	entry := SystemCommandEntry{}
	if title, ok := fields[0].(string); ok {
		entry.Title = title
	} else {
		return SystemCommandEntry{}, fmt.Errorf("system command title must be a string")
	}
	if help, ok := fields[1].(string); ok {
		entry.Help = help
	}
	entry.Callback = fields[2]
	entry.Discover = true
	if len(fields) >= 4 && fields[3] != nil {
		if discover, ok := fields[3].(bool); ok {
			entry.Discover = discover
		} else {
			flag := reflect.ValueOf(fields[3])
			for flag.Kind() == reflect.Pointer || flag.Kind() == reflect.Interface {
				if flag.IsNil() {
					flag = reflect.Value{}
					break
				}
				flag = flag.Elem()
			}
			if flag.IsValid() && flag.Kind() == reflect.Bool {
				entry.Discover = flag.Bool()
			}
		}
	}
	return entry, nil
}

// systemCommandEntryFromStruct reads fields from a struct by name or
// position.
func systemCommandEntryFromStruct(value reflect.Value) (SystemCommandEntry, error) {
	structType := value.Type()
	// Try named fields first.
	fieldValue := func(names ...string) (reflect.Value, bool) {
		for index := 0; index < structType.NumField(); index++ {
			field := structType.Field(index)
			for _, name := range names {
				if strings.EqualFold(field.Name, name) {
					result := value.Field(index)
					if result.CanInterface() {
						return result, true
					}
				}
			}
		}
		return reflect.Value{}, false
	}
	if _, ok := fieldValue("Title"); ok {
		return systemCommandEntryFromNamedFields(fieldValue), nil
	}
	// Positional struct with exported fields.
	fields := make([]any, 0, structType.NumField())
	for index := 0; index < structType.NumField(); index++ {
		field := structType.Field(index)
		if field.PkgPath != "" {
			continue
		}
		result := value.Field(index)
		if result.CanInterface() {
			fields = append(fields, result.Interface())
		}
	}
	return systemCommandEntryFromFields(fields)
}

// systemCommandEntryFromNamedFields builds an entry from named struct fields,
// defaulting Discover to true.
func systemCommandEntryFromNamedFields(fieldValue func(...string) (reflect.Value, bool)) SystemCommandEntry {
	entry := SystemCommandEntry{Discover: true}
	if titleValue, ok := fieldValue("Title"); ok {
		if title, ok := titleValue.Interface().(string); ok {
			entry.Title = title
		}
	}
	if helpValue, ok := fieldValue("Help"); ok {
		if help, ok := helpValue.Interface().(string); ok {
			entry.Help = help
		}
	}
	if callbackValue, ok := fieldValue("Callback"); ok {
		entry.Callback = callbackValue.Interface()
	}
	if discoverValue, ok := fieldValue("Discover"); ok {
		if discover, ok := discoverValue.Interface().(bool); ok {
			entry.Discover = discover
		}
	}
	return entry
}

// systemCommandEntryFromMap reads an entry from a map with title/help/
// callback/discover keys.
func systemCommandEntryFromMap(mapping map[string]any) (SystemCommandEntry, error) {
	lookup := func(names ...string) (any, bool) {
		for _, name := range names {
			if value, ok := mapping[name]; ok {
				return value, true
			}
		}
		for key, value := range mapping {
			for _, name := range names {
				if strings.EqualFold(key, name) {
					return value, true
				}
			}
		}
		return nil, false
	}
	titleValue, ok := lookup("title", "Title")
	if !ok {
		return SystemCommandEntry{}, fmt.Errorf("system command map has no title")
	}
	title, ok := titleValue.(string)
	if !ok {
		return SystemCommandEntry{}, fmt.Errorf("system command title must be a string")
	}
	entry := SystemCommandEntry{Title: title, Discover: true}
	if helpValue, ok := lookup("help", "Help"); ok {
		if help, ok := helpValue.(string); ok {
			entry.Help = help
		}
	}
	if callback, ok := lookup("callback", "Callback"); ok {
		entry.Callback = callback
	}
	if discoverValue, ok := lookup("discover", "Discover"); ok {
		if discover, ok := discoverValue.(bool); ok {
			entry.Discover = discover
		}
	}
	return entry, nil
}

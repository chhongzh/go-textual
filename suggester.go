package textual

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// suggester.go is a faithful Go port of textual/suggester.py.
//
// Contains the Suggester class used by the Input widget, and SuggestFromList,
// which gives completion suggestions based on a fixed list of options.

import "strings"

// SuggestionReady is sent when a completion suggestion is ready (Python's
// SuggestionReady message).
type SuggestionReady struct {
	Message
	// Value is the value to which the suggestion is for.
	Value string
	// Suggestion is the string suggestion.
	Suggestion string
}

// NewSuggestionReady constructs a SuggestionReady message.
func NewSuggestionReady(value, suggestion string) *SuggestionReady {
	message := &SuggestionReady{Value: value, Suggestion: suggestion}
	InitMessage(message)
	return message
}

// suggesterCasefold approximates Python's str.casefold() (which lowercases and
// additionally maps characters such as 'ß' to "ss" and the final sigma to the
// normal sigma).
func suggesterCasefold(text string) string {
	lowered := strings.ToLower(text)
	if !strings.ContainsAny(lowered, "ßς") {
		return lowered
	}
	var builder strings.Builder
	builder.Grow(len(lowered))
	for _, r := range lowered {
		switch r {
		case 'ß':
			builder.WriteString("ss")
		case 'ς':
			builder.WriteRune('σ')
		default:
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// SuggesterConfig holds the keyword arguments of NewSuggester.
type SuggesterConfig struct {
	UseCache      bool
	CaseSensitive bool
}

// SuggesterOption configures NewSuggester.
type SuggesterOption func(*SuggesterConfig)

// WithSuggesterUseCache sets whether to cache suggestion results.
func WithSuggesterUseCache(useCache bool) SuggesterOption {
	return func(config *SuggesterConfig) { config.UseCache = useCache }
}

// WithSuggesterCaseSensitive sets whether suggestions are case sensitive.
func WithSuggesterCaseSensitive(caseSensitive bool) SuggesterOption {
	return func(config *SuggesterConfig) { config.CaseSensitive = caseSensitive }
}

// DefaultSuggesterConfig returns the defaults of Python's Suggester: caching
// enabled and case insensitive.
func DefaultSuggesterConfig() SuggesterConfig {
	return SuggesterConfig{UseCache: true, CaseSensitive: false}
}

// Suggester defines how widgets generate completion suggestions (Python's
// Suggester).
//
// To define a custom suggester, set GetSuggestionFunc. The GetSuggestionFor
// method implements the caching and normalization shared by all suggesters
// (Python's _get_suggestion).
type Suggester struct {
	// CaseSensitive indicates whether suggestions are case sensitive. If they
	// are not, incoming values are casefolded before generating the
	// suggestion.
	CaseSensitive bool
	// Cache is the suggestion cache, or nil when caching is disabled.
	Cache *txpycompat.LRUCache[string, *string]
	// GetSuggestionFunc tries to get a completion suggestion for the given
	// input value. The value argument is casefolded if CaseSensitive is false.
	// It returns the suggestion and whether a suggestion exists.
	GetSuggestionFunc func(value string) (string, bool)
}

// NewSuggester creates a Suggester (Python's Suggester(*, use_cache=True,
// case_sensitive=False)).
func NewSuggester(getSuggestion func(value string) (string, bool), options ...SuggesterOption) *Suggester {
	config := DefaultSuggesterConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	suggester := &Suggester{
		CaseSensitive:     config.CaseSensitive,
		GetSuggestionFunc: getSuggestion,
	}
	if config.UseCache {
		suggester.Cache = txpycompat.NewLRUCache[string, *string](1024)
	}
	return suggester
}

// GetSuggestion tries to get a completion suggestion for the given input
// value (Python's Suggester.get_suggestion).
//
// Custom suggesters should provide GetSuggestionFunc. The value argument will
// be casefolded if CaseSensitive is false.
func (s *Suggester) GetSuggestion(value string) (string, bool) {
	if s == nil || s.GetSuggestionFunc == nil {
		return "", false
	}
	return s.GetSuggestionFunc(value)
}

// GetSuggestionFor is used by widgets to get completion suggestions
// (Python's Suggester._get_suggestion).
//
// When a suggestion is found, a SuggestionReady message is posted to
// requester.
func (s *Suggester) GetSuggestionFor(requester txcontracts.MessageTarget, value string) {
	if s == nil {
		return
	}
	normalizedValue := value
	if !s.CaseSensitive {
		normalizedValue = suggesterCasefold(value)
	}

	var suggestion *string
	cached := false
	if s.Cache != nil {
		if cachedSuggestion, ok := s.Cache.Get(normalizedValue); ok {
			suggestion = cachedSuggestion
			cached = true
		}
	}
	if !cached {
		if result, ok := s.GetSuggestion(normalizedValue); ok {
			valueCopy := result
			suggestion = &valueCopy
		}
		if s.Cache != nil {
			s.Cache.Set(normalizedValue, suggestion)
		}
	}

	if suggestion == nil {
		return
	}
	if requester != nil {
		requester.PostMessage(NewSuggestionReady(value, *suggestion))
	}
}

// SuggestFromListOption configures NewSuggestFromList.
type SuggestFromListOption func(*suggestFromListConfig)

type suggestFromListConfig struct {
	CaseSensitive bool
	UseCache      bool
}

// WithSuggestFromListCaseSensitive sets whether suggestions are computed in a
// case sensitive manner.
func WithSuggestFromListCaseSensitive(caseSensitive bool) SuggestFromListOption {
	return func(config *suggestFromListConfig) { config.CaseSensitive = caseSensitive }
}

// WithSuggestFromListUseCache sets whether suggestion results are cached.
func WithSuggestFromListUseCache(useCache bool) SuggestFromListOption {
	return func(config *suggestFromListConfig) { config.UseCache = useCache }
}

// SuggestFromList gives completion suggestions based on a fixed list of
// options (Python's SuggestFromList).
//
// Suggestions are sorted by decreasing priority: the first suggestion which
// starts with the value is returned.
type SuggestFromList struct {
	Suggester
	suggestions   []string
	forComparison []string
}

// NewSuggestFromList creates a suggester based off a given slice of
// possibilities (Python's SuggestFromList(suggestions, *,
// case_sensitive=True)).
//
// suggestions are valid suggestions sorted by decreasing priority.
// caseSensitive defaults to true, matching the Python class (unlike the base
// Suggester). The values provided in suggestions represent the canonical
// representation of the completions and they are suggested with that same
// casing.
func NewSuggestFromList(suggestions []string, options ...SuggestFromListOption) *SuggestFromList {
	config := suggestFromListConfig{CaseSensitive: true, UseCache: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	suggester := NewSuggester(nil,
		WithSuggesterUseCache(config.UseCache),
		WithSuggesterCaseSensitive(config.CaseSensitive),
	)
	fromList := &SuggestFromList{
		Suggester:   *suggester,
		suggestions: append([]string(nil), suggestions...),
	}
	if config.CaseSensitive {
		fromList.forComparison = append([]string(nil), fromList.suggestions...)
	} else {
		fromList.forComparison = make([]string, len(fromList.suggestions))
		for index, suggestion := range fromList.suggestions {
			fromList.forComparison[index] = suggesterCasefold(suggestion)
		}
	}
	fromList.GetSuggestionFunc = fromList.getSuggestion
	return fromList
}

// getSuggestion gets a completion from the given possibilities (Python's
// SuggestFromList.get_suggestion).
func (s *SuggestFromList) getSuggestion(value string) (string, bool) {
	for index, suggestion := range s.forComparison {
		if strings.HasPrefix(suggestion, value) {
			return s.suggestions[index], true
		}
	}
	return "", false
}

// Suggestions returns a copy of the configured suggestions.
func (s *SuggestFromList) Suggestions() []string {
	return append([]string(nil), s.suggestions...)
}

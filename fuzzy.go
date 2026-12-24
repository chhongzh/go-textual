package textual

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// fuzzy.go is a faithful Go port of textual/fuzzy.py.
//
// FuzzySearch performs a fuzzy match which, unlike a regex solution, finds all
// possible matches. Matcher wraps FuzzySearch to provide a simple match score
// and a highlighted result.

import (
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// FuzzyMatch is a single fuzzy match: a score and the rune offsets of the
// matched characters.
type FuzzyMatch struct {
	Score   float64
	Offsets []int
}

type fuzzyCacheKey struct {
	query     string
	candidate string
}

// FuzzySearch performs a fuzzy search (Python's FuzzySearch).
type FuzzySearch struct {
	// CaseSensitive reports whether the match is case sensitive.
	CaseSensitive bool
	// Cache caches query results.
	Cache *txpycompat.LRUCache[fuzzyCacheKey, FuzzyMatch]
}

// NewFuzzySearch creates a FuzzySearch (Python's
// FuzzySearch(case_sensitive=False, *, cache_size=1024 * 4)).
func NewFuzzySearch(caseSensitive bool, cacheSize ...int) *FuzzySearch {
	size := 1024 * 4
	if len(cacheSize) > 0 {
		size = cacheSize[0]
	}
	return &FuzzySearch{
		CaseSensitive: caseSensitive,
		Cache:         txpycompat.NewLRUCache[fuzzyCacheKey, FuzzyMatch](size),
	}
}

// Match matches candidate against query (Python's FuzzySearch.match).
//
// It returns the best (score, offsets) pair; (0, nil) for no result. Offsets
// are code point (rune) indices into candidate.
func (f *FuzzySearch) Match(query, candidate string) (float64, []int) {
	key := fuzzyCacheKey{query: query, candidate: candidate}
	if result, ok := f.Cache.Get(key); ok {
		return result.Score, result.Offsets
	}
	best := FuzzyMatch{Score: 0.0}
	for _, match := range f.matchAll(query, candidate) {
		if match.Score > best.Score {
			best = match
		}
	}
	f.Cache.Set(key, best)
	return best.Score, best.Offsets
}

// fuzzyWordPattern approximates Python's `\w+` (Unicode word characters).
var fuzzyWordPattern = regexp.MustCompile(`[\p{L}\p{N}_]+`)

var (
	fuzzyFirstLettersMu    sync.RWMutex
	fuzzyFirstLettersCache = map[string]map[int]struct{}{}
)

// GetFirstLetters returns the rune offsets of the first letters of words in
// candidate (Python's FuzzySearch.get_first_letters).
func (f *FuzzySearch) GetFirstLetters(candidate string) map[int]struct{} {
	fuzzyFirstLettersMu.RLock()
	cached, ok := fuzzyFirstLettersCache[candidate]
	fuzzyFirstLettersMu.RUnlock()
	if ok {
		return cached
	}
	result := map[int]struct{}{}
	for _, match := range fuzzyWordPattern.FindAllStringIndex(candidate, -1) {
		result[utf8.RuneCountInString(candidate[:match[0]])] = struct{}{}
	}
	fuzzyFirstLettersMu.Lock()
	if len(fuzzyFirstLettersCache) >= 1024 {
		fuzzyFirstLettersCache = map[string]map[int]struct{}{}
	}
	fuzzyFirstLettersCache[candidate] = result
	fuzzyFirstLettersMu.Unlock()
	return result
}

// Score scores a search (Python's FuzzySearch.score).
//
// candidate is the candidate text and positions are the rune offsets of the
// matched characters. The result is a heuristic score which boosts first
// letter matches and favors fewer groups.
func (f *FuzzySearch) Score(candidate string, positions []int) float64 {
	firstLetters := f.GetFirstLetters(candidate)
	// This is a heuristic, and can be tweaked for better results.
	offsetCount := len(positions)
	if offsetCount == 0 {
		// Python raises on an empty positions sequence (unpacking
		// `last_offset, *offsets = positions`); return no match instead.
		return 0
	}
	hits := 0
	for _, position := range positions {
		if _, ok := firstLetters[position]; ok {
			hits++
		}
	}
	score := float64(offsetCount + hits)

	groups := 1
	lastOffset := positions[0]
	for _, offset := range positions[1:] {
		if offset != lastOffset+1 {
			groups++
		}
		lastOffset = offset
	}

	// Boost to favor less groups.
	normalizedGroups := float64(offsetCount-(groups-1)) / float64(offsetCount)
	score *= 1 + (normalizedGroups * normalizedGroups)
	return score
}

// fuzzyRuneIndex returns the rune index of the first occurrence of sub in
// text, or -1.
func fuzzyRuneIndex(text, sub string) int {
	byteIndex := strings.Index(text, sub)
	if byteIndex < 0 {
		return -1
	}
	return utf8.RuneCountInString(text[:byteIndex])
}

// fuzzyRuneFind returns the index of target in runes at or after start, or -1.
func fuzzyRuneFind(runes []rune, target rune, start int) int {
	for index := start; index < len(runes); index++ {
		if runes[index] == target {
			return index
		}
	}
	return -1
}

// matchAll yields every possible match for query in candidate (Python's
// FuzzySearch._match generator).
func (f *FuzzySearch) matchAll(query, candidate string) []FuzzyMatch {
	results := make([]FuzzyMatch, 0, 1)

	if !f.CaseSensitive {
		candidate = strings.ToLower(candidate)
		query = strings.ToLower(query)
	}
	if strings.Contains(candidate, query) {
		// Quick exit when the query exists as a substring.
		queryLocation := fuzzyRuneIndex(candidate, query)
		queryLength := utf8.RuneCountInString(query)
		offsets := make([]int, queryLength)
		for index := range offsets {
			offsets[index] = queryLocation + index
		}
		multiplier := 1.5
		if candidate == query {
			multiplier = 2.0
		}
		results = append(results, FuzzyMatch{
			Score:   f.Score(candidate, offsets) * multiplier,
			Offsets: offsets,
		})
		return results
	}

	queryRunes := []rune(query)
	candidateRunes := []rune(candidate)
	letterPositions := make([][]int, 0, len(queryRunes))
	position := 0

	for offset, letter := range queryRunes {
		lastIndex := len(candidateRunes) - offset
		positions := make([]int, 0)
		index := position
		for {
			location := fuzzyRuneFind(candidateRunes, letter, index)
			if location == -1 {
				break
			}
			positions = append(positions, location)
			index = location + 1
			if index >= lastIndex {
				break
			}
		}
		if len(positions) == 0 {
			results = append(results, FuzzyMatch{Score: 0.0, Offsets: nil})
			return results
		}
		letterPositions = append(letterPositions, positions)
		position = positions[0] + 1
	}

	possibleOffsets := make([][]int, 0)
	queryLength := len(queryRunes)

	var getOffsets func(offsets []int, positionsIndex int)
	getOffsets = func(offsets []int, positionsIndex int) {
		for _, offset := range letterPositions[positionsIndex] {
			if len(offsets) == 0 || offset > offsets[len(offsets)-1] {
				newOffsets := make([]int, len(offsets)+1)
				copy(newOffsets, offsets)
				newOffsets[len(offsets)] = offset
				if len(newOffsets) == queryLength {
					possibleOffsets = append(possibleOffsets, newOffsets)
				} else {
					getOffsets(newOffsets, positionsIndex+1)
				}
			}
		}
	}
	if queryLength > 0 {
		getOffsets(nil, 0)
	}

	for _, offsets := range possibleOffsets {
		results = append(results, FuzzyMatch{Score: f.Score(candidate, offsets), Offsets: offsets})
	}
	return results
}

// Matcher is a fuzzy matcher (Python's Matcher).
type Matcher struct {
	query         string
	matchStyle    Style
	caseSensitive bool
	fuzzySearch   *FuzzySearch
}

// MatcherConfig holds the keyword arguments of NewMatcher.
type MatcherConfig struct {
	MatchStyle    *Style
	CaseSensitive bool
}

// MatcherOption configures NewMatcher.
type MatcherOption func(*MatcherConfig)

// WithMatcherMatchStyle sets the style used to highlight matched portions of a
// string.
func WithMatcherMatchStyle(style Style) MatcherOption {
	return func(config *MatcherConfig) { config.MatchStyle = &style }
}

// WithMatcherCaseSensitive sets whether matching is case sensitive.
func WithMatcherCaseSensitive(caseSensitive bool) MatcherOption {
	return func(config *MatcherConfig) { config.CaseSensitive = caseSensitive }
}

// NewMatcher creates a Matcher for query (Python's Matcher(query, *,
// match_style=None, case_sensitive=False)).
func NewMatcher(query string, options ...MatcherOption) *Matcher {
	config := MatcherConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	matchStyle := NewStyle(WithStyleReverse(true))
	if config.MatchStyle != nil {
		matchStyle = *config.MatchStyle
	}
	return &Matcher{
		query:         query,
		matchStyle:    matchStyle,
		caseSensitive: config.CaseSensitive,
		// As in Python, the internal FuzzySearch is created with its default
		// (case insensitive) settings.
		fuzzySearch: NewFuzzySearch(false),
	}
}

// Query returns the query string to look for.
func (m *Matcher) Query() string { return m.query }

// MatchStyle returns the style used to highlight hits in the matched text.
func (m *Matcher) MatchStyle() Style { return m.matchStyle }

// CaseSensitive reports whether this matcher is case sensitive.
func (m *Matcher) CaseSensitive() bool { return m.caseSensitive }

// Match matches the candidate against the query (Python's Matcher.match).
//
// It returns the strength of the match (0 for no match).
func (m *Matcher) Match(candidate string) float64 {
	score, _ := m.fuzzySearch.Match(m.query, candidate)
	return score
}

// Highlight highlights the candidate with the fuzzy match (Python's
// Matcher.highlight).
//
// It returns a Content object with the matched characters stylized. If the
// candidate is not valid markup it is returned as plain content.
func (m *Matcher) Highlight(candidate string) *Content {
	content, err := ContentFromMarkup(candidate)
	if err != nil {
		content = NewContent(candidate)
	}
	score, offsets := m.fuzzySearch.Match(m.query, candidate)
	if score == 0 {
		return content
	}
	candidateRunes := []rune(candidate)
	for _, offset := range offsets {
		if offset < 0 || offset >= len(candidateRunes) || pyIsSpace(candidateRunes[offset]) {
			continue
		}
		content = content.Stylize(m.matchStyle, offset, offset+1)
	}
	return content
}

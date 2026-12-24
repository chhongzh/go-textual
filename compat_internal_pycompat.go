package textual

// Compatibility facade for package pycompat.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	"iter"

	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// CachedProperty lazily computes a value once and caches it (the Go equivalent
// of functools.cached_property as vendored in textual/_compat.py).
//
// The zero value is not usable; create one with NewCachedProperty.
type CachedProperty[T any] = txpycompat.CachedProperty[T]

// DefaultEasing is the default easing name (Python's DEFAULT_EASING).
const DefaultEasing = txpycompat.DefaultEasing

// DefaultScrollEasing is the default easing name for scrolling (Python's
// DEFAULT_SCROLL_EASING).
const DefaultScrollEasing = txpycompat.DefaultScrollEasing

// Easing maps an easing name to an easing function.
//
// Every function maps a progress value x (normally in the range 0 to 1) to an
// eased progress value.
var Easing = txpycompat.Easing

// ErrQueueEmpty is returned by GetNowait when the queue is empty (Python
// raises asyncio.QueueEmpty).
var ErrQueueEmpty = txpycompat.ErrQueueEmpty

// FIFOCache is a simple cache that discards the first added key when full
// (First In First Out).
//
// This has a lower overhead than LRUCache, but won't manage a working set as
// efficiently. It is most suitable for a cache with a relatively low maximum
// size that is not expected to do many lookups.
type FIFOCache[K comparable, V any] = txpycompat.FIFOCache[K, V]

// FeatureFlag is a feature flag name (Python's FeatureFlag Literal).
type FeatureFlag = txpycompat.FeatureFlag

// Feature flag values.
const FeatureFlagDebug = txpycompat.FeatureFlagDebug

// Feature flag values.
const FeatureFlagDevtools = txpycompat.FeatureFlagDevtools

// Feature flag values.
const FeatureFlagHeadless = txpycompat.FeatureFlagHeadless

// Features is the set of all known feature flags (Python's FEATURES).
var Features = txpycompat.Features

// GenerateDatetimeFilename generates a filename which includes the current
// date and time (Python's generate_datetime_filename).
//
// Useful for ensuring a degree of uniqueness when saving files.
//
//   - prefix is attached to the start of the filename, before the timestamp.
//   - suffix is attached to the end of the filename, after the timestamp. It
//     should include the file extension.
//   - datetimeFormat is the strftime-style format of the datetime to include
//     in the filename. If empty, the ISO format is used.
//
// Characters reserved in filenames (' <>:"/\|?*.') are replaced with "_".
var GenerateDatetimeFilename = txpycompat.GenerateDatetimeFilename

// GenerateDatetimeFilenameAt is GenerateDatetimeFilename with an explicit
// time, for testing.
var GenerateDatetimeFilenameAt = txpycompat.GenerateDatetimeFilenameAt

// GetEasing returns the easing function with the given name, and whether the
// name is known.
var GetEasing = txpycompat.GetEasing

// ImmutableSequenceView wraps a sequence of some sort, but does not allow
// modification.
//
// The wrapped sequence is a Go slice. Indexing and slicing follow Python
// sequence semantics (negative indexes are supported, slice bounds are
// clamped as in Python). Element types must be comparable so that Contains
// and Index use the same equality semantics as Python's == on the element
// objects.
type ImmutableSequenceView[T comparable] = txpycompat.ImmutableSequenceView[T]

// LRUCache is a dictionary-like container with a maximum size.
//
// If an additional item is added when the LRUCache is full, the least
// recently used key is discarded to make room for the new item.
//
// The implementation mirrors functools.lru_cache: a circular doubly linked
// list keeps track of the most recently used items, with head as the most
// recently used entry.
type LRUCache[K comparable, V any] = txpycompat.LRUCache[K, V]

// LineAndEndingPattern is the regular expression used by Python's line_split
// (r"(.*?)(\r\n|\r|\n|$)", re.S).
const LineAndEndingPattern = txpycompat.LineAndEndingPattern

// LineEnding is a line of text together with its line ending.
type LineEnding = txpycompat.LineEnding

// LineSplit splits an arbitrary string into a list of line and line ending
// pairs (Python's line_split).
//
// Each pair contains a line of text and its line ending ("\r\n", "\r", "\n",
// or "" for a final line without a line ending). An empty input produces an
// empty list, and a trailing line ending does not produce an extra empty line.
//
// Example:
//
//	LineSplit("Hello\r\nWorld\nThis is a test\rLast line")
//	// [{Hello \r\n} {World \n} {This is a test \r} {Last line }]
var LineSplit = txpycompat.LineSplit

// LoopFirst iterates values, yielding (true, value) for the first value and
// (false, value) for the rest (Python's loop_first). An empty sequence yields
// nothing.
func LoopFirst[T any](values []T) iter.Seq2[bool, T] {
	return txpycompat.LoopFirst[T](values)
}

// LoopFirstLast iterates values, yielding first and last flags alongside each
// value (Python's loop_first_last). An empty sequence yields nothing.
func LoopFirstLast[T any](values []T) iter.Seq[LoopItem[T]] {
	return txpycompat.LoopFirstLast[T](values)
}

// LoopFromIndex iterates over values in a sequence from a given starting
// index, optionally wrapping the index if it would go out of bounds
// (Python's loop_from_index).
//
// The first value yielded is a step from index, and index is yielded last.
// direction must be -1 or +1; any other value panics, mirroring the Python
// assertion.
func LoopFromIndex[T any](values []T, index int, direction int, wrap bool) iter.Seq2[int, T] {
	return txpycompat.LoopFromIndex[T](values, index, direction, wrap)
}

// LoopItem is the value yielded by LoopFirstLast: the value together with
// first and last flags.
type LoopItem[T any] = txpycompat.LoopItem[T]

// LoopLast iterates values, yielding (false, value) for all but the last value
// and (true, value) for the last value (Python's loop_last). An empty sequence
// yields nothing.
func LoopLast[T any](values []T) iter.Seq2[bool, T] {
	return txpycompat.LoopLast[T](values)
}

// NewCachedProperty creates a CachedProperty that computes its value with
// compute on first access.
func NewCachedProperty[T any](compute func() T) *CachedProperty[T] {
	return txpycompat.NewCachedProperty[T](compute)
}

// NewFIFOCache creates a FIFOCache with the given maximum size.
func NewFIFOCache[K comparable, V any](maxsize int) *FIFOCache[K, V] {
	return txpycompat.NewFIFOCache[K, V](maxsize)
}

// NewImmutableSequenceView initialises the immutable sequence view wrapping
// the given slice.
//
// As in Python the slice is wrapped, not copied.
func NewImmutableSequenceView[T comparable](wrap []T) ImmutableSequenceView[T] {
	return txpycompat.NewImmutableSequenceView[T](wrap)
}

// NewLRUCache creates an LRUCache with the given maximum size.
func NewLRUCache[K comparable, V any](maxsize int) *LRUCache[K, V] {
	return txpycompat.NewLRUCache[K, V](maxsize)
}

// NewQueue creates an empty Queue.
func NewQueue[T any]() *Queue[T] {
	return txpycompat.NewQueue[T]()
}

// NewTrackedSlugs initialises the tracked slug object.
var NewTrackedSlugs = txpycompat.NewTrackedSlugs

// NewTwoWayDict creates a TwoWayDict from an initial mapping.
//
// As in Python, a non-nil initial map is stored (not copied) as the forward
// mapping, so later modifications of initial are visible to Get/Keys (but not
// to the reverse lookups).
func NewTwoWayDict[K comparable, V comparable](initial map[K]V) *TwoWayDict[K, V] {
	return txpycompat.NewTwoWayDict[K, V](initial)
}

// NonLingual is a string that can be used in a regular expression to remove
// most non-lingual characters. It is the raw Python pattern text; the Go
// regexp equivalent (using \x{...} escapes) is nonLingualRE.
const NonLingual = txpycompat.NonLingual

// ParseFeatures parses the features environment variable.
//
// features is a comma separated string of feature flags. The result is a set
// (frozenset in Python) of known features: entries are stripped of
// surrounding whitespace, lowercased, empty entries are ignored, and unknown
// flags are discarded.
var ParseFeatures = txpycompat.ParseFeatures

// Partition partitions values into two slices from a given predicate
// (Python's partition).
//
// The first returned slice contains the values where the predicate is false,
// and the second contains the values where the predicate is true. The relative
// order of values is preserved in each slice.
func Partition[T any](predicate func(T) bool, values []T) ([]T, []T) {
	return txpycompat.Partition[T](predicate, values)
}

// Queue is a cut-down version of asyncio.Queue.
//
// This has just enough functionality to run the message pumps. The zero value
// is ready for use.
type Queue[T any] = txpycompat.Queue[T]

// Removable is the collection of characters that should be removed altogether
// (Python's string.punctuation with "-" and "_" retained).
const Removable = txpycompat.Removable

// Slug creates a Markdown-friendly slug from the given text.
//
// The rules used in generating the slug are based on observations of how
// GitHub-flavoured Markdown works.
var Slug = txpycompat.Slug

// SlugForTCSSID produces a slug usable as a TCSS id from the given text.
var SlugForTCSSID = txpycompat.SlugForTCSSID

// StripRE is a regular expression for finding all the characters that should
// be removed (Python's STRIP_RE).
var StripRE = txpycompat.StripRE

// TrackedSlugs provides a class for generating tracked slugs.
//
// While Slug will generate a slug for a given string, it does not guarantee
// that it is unique for a given context. If you want to ensure that the same
// string generates unique slugs (perhaps heading slugs within a Markdown
// document), use an instance of this class to generate them.
type TrackedSlugs = txpycompat.TrackedSlugs

// TwoWayDict is a two-way mapping offering O(1) access in both directions.
//
// It wraps two maps and uses them to provide efficient access to both values
// (given keys) and keys (given values).
//
// Note that, as in the Python implementation, assigning a value that is
// already mapped to another key overwrites the reverse mapping without
// removing the old forward mapping, and updating the value for an existing
// key leaves the old reverse entry in place.
type TwoWayDict[K comparable, V comparable] = txpycompat.TwoWayDict[K, V]

// ValidIDCharacters is the set of characters that may appear in a TCSS id
// slug without encoding (Python's VALID_ID_CHARACTERS frozenset).
var ValidIDCharacters = txpycompat.ValidIDCharacters

// WhitespaceRE is a regular expression for finding all the whitespace and
// turning it into WhitespaceReplacement (Python's WHITESPACE_RE).
//
// Python's `\s` matches Unicode whitespace (categories Z, plus \t\n\v\f\r and
// the ASCII/control spaces); Go's `\s` is ASCII-only, so the equivalent
// Unicode class is spelled out here.
var WhitespaceRE = txpycompat.WhitespaceRE

// WhitespaceReplacement is the character to replace undesirable characters
// with.
const WhitespaceReplacement = txpycompat.WhitespaceReplacement

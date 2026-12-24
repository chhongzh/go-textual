package csstokenizer

// This file is a faithful Go port of textual/css/_error_tools.py.

// FriendlyList generates a list of words as readable prose (Python's
// friendly_list).
//
// Words are sorted case-insensitively and formatted with Go's equivalent of
// Python's repr(), e.g. ["foo", "bar", "baz"] becomes "'bar', 'baz', or 'foo'".
// Empty words are omitted by default; joiner defaults to "or".
//
// As in Python, joiner is a keyword-style option; pass it positionally when a
// different joiner than "or" is required.
func FriendlyList(words []string, joiner ...string) string {
	defaultJoiner := "or"
	if len(joiner) > 0 {
		defaultJoiner = joiner[0]
	}
	return CssFriendlyList(words, defaultJoiner)
}

// FriendlyListWithOptions is FriendlyList with all of Python's keyword
// arguments exposed explicitly: joiner (default "or") and omitEmpty (default
// true).
func FriendlyListWithOptions(words []string, joiner string, omitEmpty bool) string {
	return CssFriendlyList(words, joiner, omitEmpty)
}

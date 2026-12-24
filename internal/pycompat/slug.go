package pycompat

// This file is a faithful Go port of textual/_slug.py.
//
// It provides a utility function and class for creating Markdown-friendly
// slugs. The approach is designed to be as close to GitHub-flavoured Markdown
// as possible; the rules used are:
//
//  1. Strip all leading and trailing whitespace.
//  2. Remove all non-lingual characters (emoji, etc).
//  3. Remove all punctuation and whitespace apart from dash and underscore.
//
// The Python module uses `str.casefold()` for TCSS ids, which has full
// Unicode case folding mappings (including multi-character expansions such as
// "ß" -> "ss"). Go's strings.ToLower only performs simple case mapping, so
// the small set of full-folding mappings is embedded below.

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// WhitespaceReplacement is the character to replace undesirable characters
// with.
const WhitespaceReplacement = "-"

// Removable is the collection of characters that should be removed altogether
// (Python's string.punctuation with "-" and "_" retained).
const Removable = "!\"#$%&'()*+,./:;<=>?@[\\]^`{|}~"

// NonLingual is a string that can be used in a regular expression to remove
// most non-lingual characters. It is the raw Python pattern text; the Go
// regexp equivalent (using \x{...} escapes) is nonLingualRE.
const NonLingual = `\U000024C2-\U0001F251\U00002702-\U000027B0\U0001F1E0-\U0001F1FF\U0001F300-\U0001F5FF\U0001F600-\U0001F64F\U0001F680-\U0001F6FF\U0001F900-\U0001F9FF\u200D\u2640-\u2642`

// nonLingualRE is NonLingual rewritten in Go regexp syntax.
const nonLingualRE = `\x{24C2}-\x{1F251}\x{2702}-\x{27B0}\x{1F1E0}-\x{1F1FF}\x{1F300}-\x{1F5FF}\x{1F600}-\x{1F64F}\x{1F680}-\x{1F6FF}\x{1F900}-\x{1F9FF}\x{200D}\x{2640}-\x{2642}`

// slugEscapeCharClass escapes the characters that are special inside a Go
// regular expression character class.
func slugEscapeCharClass(text string) string {
	var builder strings.Builder
	for _, r := range text {
		switch r {
		case '\\', ']', '[', '^', '-':
			builder.WriteByte('\\')
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

// StripRE is a regular expression for finding all the characters that should
// be removed (Python's STRIP_RE).
var StripRE = regexp.MustCompile("[" + slugEscapeCharClass(Removable) + nonLingualRE + "]+")

// WhitespaceRE is a regular expression for finding all the whitespace and
// turning it into WhitespaceReplacement (Python's WHITESPACE_RE).
//
// Python's `\s` matches Unicode whitespace (categories Z, plus \t\n\v\f\r and
// the ASCII/control spaces); Go's `\s` is ASCII-only, so the equivalent
// Unicode class is spelled out here.
var WhitespaceRE = regexp.MustCompile(`[\t\n\x0b\f\r \x1c-\x1f\x85\p{Z}]`)

// slugIsSpace reports whether r is whitespace per Python's str.isspace.
func slugIsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

func slugIsCased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Properties["Other_Lowercase"], r) ||
		unicode.Is(unicode.Properties["Other_Uppercase"], r)
}

// slugIsCaseIgnorable approximates the Unicode Case_Ignorable property used
// by Python's context-sensitive lowercase mapping of Greek capital sigma.
func slugIsCaseIgnorable(r rune) bool {
	switch {
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk):
		return true
	}
	switch r {
	case '\'', '.', ':', 0x00AD, 0x00B7, 0x0387, 0x055F, 0x05F4, 0x2018, 0x2019,
		0x2024, 0x2027, 0xFE13, 0xFE52, 0xFE55, 0xFF07, 0xFF0E, 0xFF1A:
		return true
	}
	return false
}

// slugIsFinalSigma reports whether the capital sigma at index should lowercase
// to final sigma (ς), following Python's str.lower() context rules.
func slugIsFinalSigma(runes []rune, index int) bool {
	i := index - 1
	for i >= 0 && slugIsCaseIgnorable(runes[i]) {
		i--
	}
	if i < 0 || !slugIsCased(runes[i]) {
		return false
	}
	j := index + 1
	for j < len(runes) && slugIsCaseIgnorable(runes[j]) {
		j++
	}
	if j < len(runes) && slugIsCased(runes[j]) {
		return false
	}
	return true
}

// slugPyLower mirrors Python's str.lower(): full lowercase mapping (the
// Turkish dotted capital I expands to i + combining dot above) and the
// context-sensitive final sigma mapping.
func slugPyLower(text string) string {
	runes := []rune(text)
	var builder strings.Builder
	builder.Grow(len(text))
	for index, r := range runes {
		switch r {
		case 0x0130: // LATIN CAPITAL LETTER I WITH DOT ABOVE
			builder.WriteString("i\u0307")
		case 0x03A3: // GREEK CAPITAL LETTER SIGMA
			if slugIsFinalSigma(runes, index) {
				builder.WriteRune(0x03C2)
			} else {
				builder.WriteRune(0x03C3)
			}
		default:
			builder.WriteRune(unicode.ToLower(r))
		}
	}
	return builder.String()
}

// slugCaseFoldSpecial holds the full Unicode case folding mappings that
// differ from simple lowercasing. Cherokee mappings and U+0130 are handled
// directly in slugCaseFold.
var slugCaseFoldSpecial = map[rune]string{
	0x00B5: "\u03BC",
	0x00DF: "\u0073\u0073",
	0x0149: "\u02BC\u006E",
	0x017F: "\u0073",
	0x01F0: "\u006A\u030C",
	0x0345: "\u03B9",
	0x0390: "\u03B9\u0308\u0301",
	0x03B0: "\u03C5\u0308\u0301",
	0x03C2: "\u03C3",
	0x03D0: "\u03B2",
	0x03D1: "\u03B8",
	0x03D5: "\u03C6",
	0x03D6: "\u03C0",
	0x03F0: "\u03BA",
	0x03F1: "\u03C1",
	0x03F5: "\u03B5",
	0x0587: "\u0565\u0582",
	0x1C80: "\u0432",
	0x1C81: "\u0434",
	0x1C82: "\u043E",
	0x1C83: "\u0441",
	0x1C84: "\u0442",
	0x1C85: "\u0442",
	0x1C86: "\u044A",
	0x1C87: "\u0463",
	0x1C88: "\uA64B",
	0x1E96: "\u0068\u0331",
	0x1E97: "\u0074\u0308",
	0x1E98: "\u0077\u030A",
	0x1E99: "\u0079\u030A",
	0x1E9A: "\u0061\u02BE",
	0x1E9B: "\u1E61",
	0x1E9E: "\u0073\u0073",
	0x1F50: "\u03C5\u0313",
	0x1F52: "\u03C5\u0313\u0300",
	0x1F54: "\u03C5\u0313\u0301",
	0x1F56: "\u03C5\u0313\u0342",
	0x1F80: "\u1F00\u03B9",
	0x1F81: "\u1F01\u03B9",
	0x1F82: "\u1F02\u03B9",
	0x1F83: "\u1F03\u03B9",
	0x1F84: "\u1F04\u03B9",
	0x1F85: "\u1F05\u03B9",
	0x1F86: "\u1F06\u03B9",
	0x1F87: "\u1F07\u03B9",
	0x1F88: "\u1F00\u03B9",
	0x1F89: "\u1F01\u03B9",
	0x1F8A: "\u1F02\u03B9",
	0x1F8B: "\u1F03\u03B9",
	0x1F8C: "\u1F04\u03B9",
	0x1F8D: "\u1F05\u03B9",
	0x1F8E: "\u1F06\u03B9",
	0x1F8F: "\u1F07\u03B9",
	0x1F90: "\u1F20\u03B9",
	0x1F91: "\u1F21\u03B9",
	0x1F92: "\u1F22\u03B9",
	0x1F93: "\u1F23\u03B9",
	0x1F94: "\u1F24\u03B9",
	0x1F95: "\u1F25\u03B9",
	0x1F96: "\u1F26\u03B9",
	0x1F97: "\u1F27\u03B9",
	0x1F98: "\u1F20\u03B9",
	0x1F99: "\u1F21\u03B9",
	0x1F9A: "\u1F22\u03B9",
	0x1F9B: "\u1F23\u03B9",
	0x1F9C: "\u1F24\u03B9",
	0x1F9D: "\u1F25\u03B9",
	0x1F9E: "\u1F26\u03B9",
	0x1F9F: "\u1F27\u03B9",
	0x1FA0: "\u1F60\u03B9",
	0x1FA1: "\u1F61\u03B9",
	0x1FA2: "\u1F62\u03B9",
	0x1FA3: "\u1F63\u03B9",
	0x1FA4: "\u1F64\u03B9",
	0x1FA5: "\u1F65\u03B9",
	0x1FA6: "\u1F66\u03B9",
	0x1FA7: "\u1F67\u03B9",
	0x1FA8: "\u1F60\u03B9",
	0x1FA9: "\u1F61\u03B9",
	0x1FAA: "\u1F62\u03B9",
	0x1FAB: "\u1F63\u03B9",
	0x1FAC: "\u1F64\u03B9",
	0x1FAD: "\u1F65\u03B9",
	0x1FAE: "\u1F66\u03B9",
	0x1FAF: "\u1F67\u03B9",
	0x1FB2: "\u1F70\u03B9",
	0x1FB3: "\u03B1\u03B9",
	0x1FB4: "\u03AC\u03B9",
	0x1FB6: "\u03B1\u0342",
	0x1FB7: "\u03B1\u0342\u03B9",
	0x1FBC: "\u03B1\u03B9",
	0x1FBE: "\u03B9",
	0x1FC2: "\u1F74\u03B9",
	0x1FC3: "\u03B7\u03B9",
	0x1FC4: "\u03AE\u03B9",
	0x1FC6: "\u03B7\u0342",
	0x1FC7: "\u03B7\u0342\u03B9",
	0x1FCC: "\u03B7\u03B9",
	0x1FD2: "\u03B9\u0308\u0300",
	0x1FD3: "\u03B9\u0308\u0301",
	0x1FD6: "\u03B9\u0342",
	0x1FD7: "\u03B9\u0308\u0342",
	0x1FE2: "\u03C5\u0308\u0300",
	0x1FE3: "\u03C5\u0308\u0301",
	0x1FE4: "\u03C1\u0313",
	0x1FE6: "\u03C5\u0342",
	0x1FE7: "\u03C5\u0308\u0342",
	0x1FF2: "\u1F7C\u03B9",
	0x1FF3: "\u03C9\u03B9",
	0x1FF4: "\u03CE\u03B9",
	0x1FF6: "\u03C9\u0342",
	0x1FF7: "\u03C9\u0342\u03B9",
	0x1FFC: "\u03C9\u03B9",
	0xFB00: "\u0066\u0066",
	0xFB01: "\u0066\u0069",
	0xFB02: "\u0066\u006C",
	0xFB03: "\u0066\u0066\u0069",
	0xFB04: "\u0066\u0066\u006C",
	0xFB05: "\u0073\u0074",
	0xFB06: "\u0073\u0074",
	0xFB13: "\u0574\u0576",
	0xFB14: "\u0574\u0565",
	0xFB15: "\u0574\u056B",
	0xFB16: "\u057E\u0576",
	0xFB17: "\u0574\u056D",
}

// slugCaseFold mirrors Python's str.casefold() (full Unicode case folding).
func SlugCaseFold(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	for _, r := range text {
		switch {
		case r == 0x0130:
			builder.WriteString("i\u0307")
		case r >= 0x13A0 && r <= 0x13F5:
			builder.WriteRune(r)
		case r >= 0x13F8 && r <= 0x13FD:
			builder.WriteRune(0x13F0 + (r - 0x13F8))
		case r >= 0xAB70 && r <= 0xABBF:
			builder.WriteRune(0x13A0 + (r - 0xAB70))
		default:
			if mapped, ok := slugCaseFoldSpecial[r]; ok {
				builder.WriteString(mapped)
			} else {
				builder.WriteRune(unicode.ToLower(r))
			}
		}
	}
	return builder.String()
}

// slugQuote percent-encodes text like Python's urllib.parse.quote(text) with
// its default safe='/' (unreserved characters plus '/' are left untouched,
// everything else is encoded from its UTF-8 bytes with uppercase hex).
func SlugQuote(text string) string {
	const hexDigits = "0123456789ABCDEF"
	var builder strings.Builder
	builder.Grow(len(text))
	for index := 0; index < len(text); index++ {
		character := text[index]
		if (character >= 'A' && character <= 'Z') ||
			(character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			character == '_' || character == '.' || character == '-' || character == '~' || character == '/' {
			builder.WriteByte(character)
		} else {
			builder.WriteByte('%')
			builder.WriteByte(hexDigits[character>>4])
			builder.WriteByte(hexDigits[character&0x0f])
		}
	}
	return builder.String()
}

// Slug creates a Markdown-friendly slug from the given text.
//
// The rules used in generating the slug are based on observations of how
// GitHub-flavoured Markdown works.
func Slug(text string) string {
	result := strings.TrimFunc(text, slugIsSpace)
	result = slugPyLower(result)
	result = StripRE.ReplaceAllString(result, "")
	result = WhitespaceRE.ReplaceAllString(result, WhitespaceReplacement)
	return SlugQuote(result)
}

// TrackedSlugs provides a class for generating tracked slugs.
//
// While Slug will generate a slug for a given string, it does not guarantee
// that it is unique for a given context. If you want to ensure that the same
// string generates unique slugs (perhaps heading slugs within a Markdown
// document), use an instance of this class to generate them.
type TrackedSlugs struct {
	// used keeps track of how many times a particular slug has been used.
	used map[string]int
}

// NewTrackedSlugs initialises the tracked slug object.
func NewTrackedSlugs() *TrackedSlugs {
	return &TrackedSlugs{used: make(map[string]int)}
}

// Slug creates a Markdown-friendly unique slug from the given text.
func (t *TrackedSlugs) Slug(text string) string {
	slugged := Slug(text)
	if t.used == nil {
		t.used = make(map[string]int)
	}
	used := t.used[slugged]
	t.used[slugged] = used + 1
	if used != 0 {
		slugged = slugged + "-" + strconv.Itoa(used)
	}
	return slugged
}

// ValidIDCharacters is the set of characters that may appear in a TCSS id
// slug without encoding (Python's VALID_ID_CHARACTERS frozenset).
var ValidIDCharacters = func() map[rune]struct{} {
	set := make(map[rune]struct{}, len("abcdefghijklmnopqrstuvwxyz0123456789-"))
	for _, r := range "abcdefghijklmnopqrstuvwxyz0123456789-" {
		set[r] = struct{}{}
	}
	return set
}()

// SlugForTCSSID produces a slug usable as a TCSS id from the given text.
func SlugForTCSSID(text string) string {
	folded := strings.ReplaceAll(SlugCaseFold(text), " ", "-")
	var builder strings.Builder
	for _, character := range folded {
		if _, valid := ValidIDCharacters[character]; valid {
			builder.WriteRune(character)
		} else {
			builder.WriteString(strconv.FormatInt(int64(character), 16))
		}
	}
	slug := builder.String()
	if slug == "" {
		return "_"
	}
	if slug[0] >= '0' && slug[0] <= '9' {
		return "_" + slug
	}
	return slug
}

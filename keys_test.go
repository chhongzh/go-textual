package textual

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	txansi "github.com/chhongzh/go-textualize/ansi"
	txbinaryencode "github.com/chhongzh/go-textualize/internal/binaryencode"
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// TestKeysConstants verifies that every Python Keys enum member is present
// with the identical string value.
func TestKeysConstants(t *testing.T) {
	tests := []struct {
		key  txkeys.Keys
		want string
	}{
		{txkeys.KeysEscape, "escape"},
		{txkeys.KeysShiftEscape, "shift+escape"},
		{txkeys.KeysReturn, "return"},
		{txkeys.KeysControlAt, "ctrl+@"},
		{txkeys.KeysControlA, "ctrl+a"},
		{txkeys.KeysControlB, "ctrl+b"},
		{txkeys.KeysControlC, "ctrl+c"},
		{txkeys.KeysControlD, "ctrl+d"},
		{txkeys.KeysControlE, "ctrl+e"},
		{txkeys.KeysControlF, "ctrl+f"},
		{txkeys.KeysControlG, "ctrl+g"},
		{txkeys.KeysControlH, "ctrl+h"},
		{txkeys.KeysControlI, "ctrl+i"},
		{txkeys.KeysControlJ, "ctrl+j"},
		{txkeys.KeysControlK, "ctrl+k"},
		{txkeys.KeysControlL, "ctrl+l"},
		{txkeys.KeysControlM, "ctrl+m"},
		{txkeys.KeysControlN, "ctrl+n"},
		{txkeys.KeysControlO, "ctrl+o"},
		{txkeys.KeysControlP, "ctrl+p"},
		{txkeys.KeysControlQ, "ctrl+q"},
		{txkeys.KeysControlR, "ctrl+r"},
		{txkeys.KeysControlS, "ctrl+s"},
		{txkeys.KeysControlT, "ctrl+t"},
		{txkeys.KeysControlU, "ctrl+u"},
		{txkeys.KeysControlV, "ctrl+v"},
		{txkeys.KeysControlW, "ctrl+w"},
		{txkeys.KeysControlX, "ctrl+x"},
		{txkeys.KeysControlY, "ctrl+y"},
		{txkeys.KeysControlZ, "ctrl+z"},
		{txkeys.KeysControl1, "ctrl+1"},
		{txkeys.KeysControl2, "ctrl+2"},
		{txkeys.KeysControl3, "ctrl+3"},
		{txkeys.KeysControl4, "ctrl+4"},
		{txkeys.KeysControl5, "ctrl+5"},
		{txkeys.KeysControl6, "ctrl+6"},
		{txkeys.KeysControl7, "ctrl+7"},
		{txkeys.KeysControl8, "ctrl+8"},
		{txkeys.KeysControl9, "ctrl+9"},
		{txkeys.KeysControl0, "ctrl+0"},
		{txkeys.KeysControlShift1, "ctrl+shift+1"},
		{txkeys.KeysControlShift2, "ctrl+shift+2"},
		{txkeys.KeysControlShift3, "ctrl+shift+3"},
		{txkeys.KeysControlShift4, "ctrl+shift+4"},
		{txkeys.KeysControlShift5, "ctrl+shift+5"},
		{txkeys.KeysControlShift6, "ctrl+shift+6"},
		{txkeys.KeysControlShift7, "ctrl+shift+7"},
		{txkeys.KeysControlShift8, "ctrl+shift+8"},
		{txkeys.KeysControlShift9, "ctrl+shift+9"},
		{txkeys.KeysControlShift0, "ctrl+shift+0"},
		{txkeys.KeysControlBackslash, "ctrl+backslash"},
		{txkeys.KeysControlSquareClose, "ctrl+right_square_bracket"},
		{txkeys.KeysControlCircumflex, "ctrl+circumflex_accent"},
		{txkeys.KeysControlUnderscore, "ctrl+underscore"},
		{txkeys.KeysLeft, "left"},
		{txkeys.KeysRight, "right"},
		{txkeys.KeysUp, "up"},
		{txkeys.KeysDown, "down"},
		{txkeys.KeysHome, "home"},
		{txkeys.KeysEnd, "end"},
		{txkeys.KeysInsert, "insert"},
		{txkeys.KeysDelete, "delete"},
		{txkeys.KeysPageUp, "pageup"},
		{txkeys.KeysPageDown, "pagedown"},
		{txkeys.KeysControlLeft, "ctrl+left"},
		{txkeys.KeysControlRight, "ctrl+right"},
		{txkeys.KeysControlUp, "ctrl+up"},
		{txkeys.KeysControlDown, "ctrl+down"},
		{txkeys.KeysControlHome, "ctrl+home"},
		{txkeys.KeysControlEnd, "ctrl+end"},
		{txkeys.KeysControlInsert, "ctrl+insert"},
		{txkeys.KeysControlDelete, "ctrl+delete"},
		{txkeys.KeysControlPageUp, "ctrl+pageup"},
		{txkeys.KeysControlPageDown, "ctrl+pagedown"},
		{txkeys.KeysShiftLeft, "shift+left"},
		{txkeys.KeysShiftRight, "shift+right"},
		{txkeys.KeysShiftUp, "shift+up"},
		{txkeys.KeysShiftDown, "shift+down"},
		{txkeys.KeysShiftHome, "shift+home"},
		{txkeys.KeysShiftEnd, "shift+end"},
		{txkeys.KeysShiftInsert, "shift+insert"},
		{txkeys.KeysShiftDelete, "shift+delete"},
		{txkeys.KeysShiftPageUp, "shift+pageup"},
		{txkeys.KeysShiftPageDown, "shift+pagedown"},
		{txkeys.KeysControlShiftLeft, "ctrl+shift+left"},
		{txkeys.KeysControlShiftRight, "ctrl+shift+right"},
		{txkeys.KeysControlShiftUp, "ctrl+shift+up"},
		{txkeys.KeysControlShiftDown, "ctrl+shift+down"},
		{txkeys.KeysControlShiftHome, "ctrl+shift+home"},
		{txkeys.KeysControlShiftEnd, "ctrl+shift+end"},
		{txkeys.KeysControlShiftInsert, "ctrl+shift+insert"},
		{txkeys.KeysControlShiftDelete, "ctrl+shift+delete"},
		{txkeys.KeysControlShiftPageUp, "ctrl+shift+pageup"},
		{txkeys.KeysControlShiftPageDown, "ctrl+shift+pagedown"},
		{txkeys.KeysBackTab, "shift+tab"},
		{txkeys.KeysF1, "f1"},
		{txkeys.KeysF2, "f2"},
		{txkeys.KeysF3, "f3"},
		{txkeys.KeysF4, "f4"},
		{txkeys.KeysF5, "f5"},
		{txkeys.KeysF6, "f6"},
		{txkeys.KeysF7, "f7"},
		{txkeys.KeysF8, "f8"},
		{txkeys.KeysF9, "f9"},
		{txkeys.KeysF10, "f10"},
		{txkeys.KeysF11, "f11"},
		{txkeys.KeysF12, "f12"},
		{txkeys.KeysF13, "f13"},
		{txkeys.KeysF14, "f14"},
		{txkeys.KeysF15, "f15"},
		{txkeys.KeysF16, "f16"},
		{txkeys.KeysF17, "f17"},
		{txkeys.KeysF18, "f18"},
		{txkeys.KeysF19, "f19"},
		{txkeys.KeysF20, "f20"},
		{txkeys.KeysF21, "f21"},
		{txkeys.KeysF22, "f22"},
		{txkeys.KeysF23, "f23"},
		{txkeys.KeysF24, "f24"},
		{txkeys.KeysControlF1, "ctrl+f1"},
		{txkeys.KeysControlF2, "ctrl+f2"},
		{txkeys.KeysControlF3, "ctrl+f3"},
		{txkeys.KeysControlF4, "ctrl+f4"},
		{txkeys.KeysControlF5, "ctrl+f5"},
		{txkeys.KeysControlF6, "ctrl+f6"},
		{txkeys.KeysControlF7, "ctrl+f7"},
		{txkeys.KeysControlF8, "ctrl+f8"},
		{txkeys.KeysControlF9, "ctrl+f9"},
		{txkeys.KeysControlF10, "ctrl+f10"},
		{txkeys.KeysControlF11, "ctrl+f11"},
		{txkeys.KeysControlF12, "ctrl+f12"},
		{txkeys.KeysControlF13, "ctrl+f13"},
		{txkeys.KeysControlF14, "ctrl+f14"},
		{txkeys.KeysControlF15, "ctrl+f15"},
		{txkeys.KeysControlF16, "ctrl+f16"},
		{txkeys.KeysControlF17, "ctrl+f17"},
		{txkeys.KeysControlF18, "ctrl+f18"},
		{txkeys.KeysControlF19, "ctrl+f19"},
		{txkeys.KeysControlF20, "ctrl+f20"},
		{txkeys.KeysControlF21, "ctrl+f21"},
		{txkeys.KeysControlF22, "ctrl+f22"},
		{txkeys.KeysControlF23, "ctrl+f23"},
		{txkeys.KeysControlF24, "ctrl+f24"},
		{txkeys.KeysAny, "<any>"},
		{txkeys.KeysScrollUp, "<scroll-up>"},
		{txkeys.KeysScrollDown, "<scroll-down>"},
		{txkeys.KeysIgnore, "<ignore>"},
		{txkeys.KeysControlSpace, "ctrl-at"},
		{txkeys.KeysTab, "tab"},
		{txkeys.KeysSpace, "space"},
		{txkeys.KeysEnter, "enter"},
		{txkeys.KeysBackspace, "backspace"},
		{txkeys.KeysShiftControlLeft, "ctrl+shift+left"},
		{txkeys.KeysShiftControlRight, "ctrl+shift+right"},
		{txkeys.KeysShiftControlHome, "ctrl+shift+home"},
		{txkeys.KeysShiftControlEnd, "ctrl+shift+end"},
	}
	for _, test := range tests {
		if string(test.key) != test.want {
			t.Errorf("Keys constant = %q, want %q", string(test.key), test.want)
		}
		if got := test.key.String(); got != test.want {
			t.Errorf("Keys.String() = %q, want %q", got, test.want)
		}
		// Keys is a string type: values compare equal to plain strings.
		if test.key != txkeys.Keys(test.want) {
			t.Errorf("Keys %q != string %q", test.key, test.want)
		}
	}
}

func TestKeysEnumValues(t *testing.T) {
	// Spot checks of values that differ from the member name.
	if txkeys.KeysControlSpace != "ctrl-at" {
		t.Errorf("KeysControlSpace = %q, want %q", txkeys.KeysControlSpace, "ctrl-at")
	}
	if txkeys.KeysAny != "<any>" || txkeys.KeysScrollUp != "<scroll-up>" || txkeys.KeysScrollDown != "<scroll-down>" || txkeys.KeysIgnore != "<ignore>" {
		t.Errorf("special keys have unexpected values")
	}
	if txkeys.KeysShiftControlLeft != txkeys.KeysControlShiftLeft {
		t.Errorf("KeysShiftControlLeft should alias KeysControlShiftLeft")
	}
	if txkeys.KeysBackTab != "shift+tab" {
		t.Errorf("KeysBackTab = %q, want shift+tab", txkeys.KeysBackTab)
	}
}

func TestGetUnicodeNameFromKey(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"question_mark", "QUESTION MARK"},
		{"right_square_bracket", "RIGHT SQUARE BRACKET"},
		{"hyphen_minus", "HYPHEN-MINUS"},
		{"foo", "foo"},
		{"", ""},
		{"ctrl+p", "ctrl+p"},
	}
	for _, test := range tests {
		if got := txkeys.GetUnicodeNameFromKey(test.key); got != test.want {
			t.Errorf("GetUnicodeNameFromKey(%q) = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestGetKeyAliases(t *testing.T) {
	tests := []struct {
		key  string
		want []string
	}{
		{"tab", []string{"tab", "ctrl+i"}},
		{"enter", []string{"enter", "ctrl+m"}},
		{"escape", []string{"escape", "ctrl+left_square_brace"}},
		{"ctrl+at", []string{"ctrl+at", "ctrl+space"}},
		{"ctrl+j", []string{"ctrl+j", "newline"}},
		{"x", []string{"x"}},
		{"", []string{""}},
	}
	for _, test := range tests {
		if got := txkeys.GetKeyAliases(test.key); !reflect.DeepEqual(got, test.want) {
			t.Errorf("GetKeyAliases(%q) = %#v, want %#v", test.key, got, test.want)
		}
	}
	// The returned slice must not alias the table.
	aliases := txkeys.GetKeyAliases("tab")
	aliases[0] = "changed"
	if got := txkeys.GetKeyAliases("tab")[0]; got != "tab" {
		t.Errorf("GetKeyAliases returned an aliased slice")
	}
}

func TestFormatKey(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		// Display aliases.
		{"up", "↑"},
		{"down", "↓"},
		{"left", "←"},
		{"right", "→"},
		{"backspace", "⌫"},
		{"escape", "esc"},
		{"enter", "⏎"},
		{"minus", "-"},
		{"space", "space"},
		{"pagedown", "pgdn"},
		{"pageup", "pgup"},
		{"delete", "del"},
		// Replaced keys (friendly Unicode names).
		{"slash", "/"},
		{"backslash", "\\"},
		{"at", "@"},
		{"plus", "+"},
		{"underscore", "_"},
		{"hyphen_minus", "-"},
		{"solidus", "/"},
		{"reverse_solidus", "\\"},
		{"commercial_at", "@"},
		{"plus_sign", "+"},
		{"low_line", "_"},
		// KEY_TO_UNICODE_NAME entries become printable characters.
		{"question_mark", "?"},
		{"exclamation_mark", "!"},
		{"right_square_bracket", "]"},
		{"left_parenthesis", "("},
		{"full_stop", "."},
		{"circumflex_accent", "^"},
		{"grave_accent", "`"},
		// Unicode names lookups.
		{"exclamation mark", "!"},
		{"LATIN SMALL LETTER A", "a"},
		{"cjk unified ideograph-4e2d", "中"},
		// Non printable results fall back to the tentative name.
		{"tab", "tab"},
		{"nul", "nul"},
		{"lf", "lf"},
		{"line feed", "line feed"},
		{"no-break space", "no-break space"},
		// Unknown names are returned unchanged.
		{"ctrl+p", "ctrl+p"},
		{"shift+ctrl+right_square_bracket", "shift+ctrl+right_square_bracket"},
		{"ctrl+space", "ctrl+space"},
		{"ctrl+at", "ctrl+at"},
		{"pound_sign", "pound_sign"},
		{"<ignore>", "<ignore>"},
		{"<any>", "<any>"},
		{"f1", "f1"},
		{"a", "a"},
		{"A", "A"},
		{"", ""},
		{"中", "中"},
		{"£", "£"},
		{"\t", "\t"},
		{"PAGEUP", "PAGEUP"},
	}
	for _, test := range tests {
		if got := txkeys.FormatKey(test.key); got != test.want {
			t.Errorf("FormatKey(%q) = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestKeyToCharacter(t *testing.T) {
	tests := []struct {
		key      string
		want     string
		wantFind bool
	}{
		// Single character keys are characters.
		{"f", "f", true},
		{"F", "F", true},
		{"1", "1", true},
		{"!", "!", true},
		{"中", "中", true},
		// Keys with modifiers have no character.
		{"ctrl+space", "", false},
		{"ctrl+a", "", false},
		{"shift+tab", "", false},
		{"ctrl+at", "", false},
		{"a+", "", false},
		{"+", "", false},
		// Unicode name lookups.
		{"space", " ", true},
		{"question_mark", "?", true},
		{"exclamation_mark", "!", true},
		{"right_square_bracket", "]", true},
		{"plus_sign", "+", true},
		{"hyphen_minus", "-", true},
		{"low_line", "_", true},
		{"commercial_at", "@", true},
		{"solidus", "/", true},
		{"reverse_solidus", "\\", true},
		{"pound_sign", "£", true},
		{"tilde", "~", true},
		{"circumflex_accent", "^", true},
		{"cjk unified ideograph-4e2d", "中", true},
		{"é", "é", true},
		{"combining_acute_accent", "\u0301", true},
		// Aliases accepted by unicodedata.lookup.
		{"tab", "\t", true},
		{"lf", "\n", true},
		{"esc", "\x1b", true},
		{"nul", "\x00", true},
		{"bel", "\x07", true},
		{"sp", " ", true},
		{"delete", "\x7f", true},
		{"backspace", "\x08", true},
		{"vs1", "\ufe00", true},
		{"vs256", "\U000e01ef", true},
		// Unknown keys.
		{"foo", "", false},
		{"up", "", false},
		{"enter", "", false},
		{"pageup", "", false},
		{"any", "", false},
		{"<any>", "", false},
		{"<ignore>", "", false},
		{"newline", "", false},
		{"left_square_brace", "", false},
		{"slash", "", false},
		{"at", "", false},
		{"minus", "", false},
		{"underscore", "", false},
		{"", "", false},
	}
	for _, test := range tests {
		got, ok := txkeys.KeyToCharacter(test.key)
		if ok != test.wantFind || got != test.want {
			t.Errorf("KeyToCharacter(%q) = (%q, %t), want (%q, %t)", test.key, got, ok, test.want, test.wantFind)
		}
	}
}

func TestCharacterToKey(t *testing.T) {
	tests := []struct {
		character string
		want      string
	}{
		{"1", "1"},
		{"2", "2"},
		{"a", "a"},
		{"z", "z"},
		{"Z", "Z"},
		{"_", "underscore"},
		{" ", "space"},
		{"~", "tilde"},
		{"?", "question_mark"},
		{"£", "pound_sign"},
		{",", "comma"},
		{"*", "asterisk"},
		{"/", "slash"},
		{"+", "plus"},
		{"-", "minus"},
		{".", "full_stop"},
		{"[", "left_square_bracket"},
		{"]", "right_square_bracket"},
		{"@", "at"},
		{"→", "rightwards_arrow"},
		{"↦", "rightwards_arrow_from_bar"},
		{"§", "section_sign"},
		{"¡", "inverted_exclamation_mark"},
		{"–", "en_dash"},
		{"≠", "not_equal_to"},
		{"\u00a0", "no_break_space"},
		{"\u0301", "combining_acute_accent"},
		{"💩", "pile_of_poo"},
		// Alphanumeric characters are key values in themselves.
		{"é", "é"},
		{"中", "中"},
		// Control characters without Unicode names.
		{"\t", "tab"},
		{"\r", "\r"},
		{"\n", "\n"},
		{"\x00", "\x00"},
		{"\x7f", "\x7f"},
		{"\x1b", "\x1b"},
		{"\x08", "\x08"},
		// Multi-character input is returned unchanged.
		{"abc", "abc"},
		{"", ""},
	}
	for _, test := range tests {
		if got := txkeys.CharacterToKey(test.character); got != test.want {
			t.Errorf("CharacterToKey(%q) = %q, want %q", test.character, got, test.want)
		}
	}
}

func TestNormalizeKeyList(t *testing.T) {
	tests := []struct {
		keys string
		want string
	}{
		{".,~,space", "full_stop,tilde,space"},
		{"a, b , ctrl+x, shift+tab", "a,b,ctrl+x,shift+tab"},
		{"", ""},
		{"a", "a"},
		{".", "full_stop"},
		{"~", "tilde"},
		{" , , ", ",,"},
		{"ctrl+p", "ctrl+p"},
		{"shift+ctrl+right_square_bracket", "shift+ctrl+right_square_bracket"},
		{"1,2,3", "1,2,3"},
		{"é,中,£", "é,中,pound_sign"},
	}
	for _, test := range tests {
		if got := txkeys.NormalizeKeyList(test.keys); got != test.want {
			t.Errorf("NormalizeKeyList(%q) = %q, want %q", test.keys, got, test.want)
		}
	}
}

func TestKeyTables(t *testing.T) {
	if len(txkeys.KeyNameReplacements) != 6 {
		t.Errorf("len(KeyNameReplacements) = %d, want 6", len(txkeys.KeyNameReplacements))
	}
	wantReplacements := map[string]string{
		"solidus":         "slash",
		"reverse_solidus": "backslash",
		"commercial_at":   "at",
		"hyphen_minus":    "minus",
		"plus_sign":       "plus",
		"low_line":        "underscore",
	}
	if !reflect.DeepEqual(txkeys.KeyNameReplacements, wantReplacements) {
		t.Errorf("KeyNameReplacements = %#v", txkeys.KeyNameReplacements)
	}
	if len(txkeys.ReplacedKeys) != len(txkeys.KeyNameReplacements) {
		t.Errorf("ReplacedKeys length mismatch")
	}
	for key, value := range txkeys.KeyNameReplacements {
		if got := txkeys.ReplacedKeys[value]; got != key {
			t.Errorf("ReplacedKeys[%q] = %q, want %q", value, got, key)
		}
	}
	if len(txkeys.KeyToUnicodeName) != 24 {
		t.Errorf("len(KeyToUnicodeName) = %d, want 24", len(txkeys.KeyToUnicodeName))
	}
	if len(txkeys.KeyAliases) != 5 {
		t.Errorf("len(KeyAliases) = %d, want 5", len(txkeys.KeyAliases))
	}
	if len(txkeys.KeyDisplayAliases) != 12 {
		t.Errorf("len(KeyDisplayAliases) = %d, want 12", len(txkeys.KeyDisplayAliases))
	}
	if !reflect.DeepEqual(txkeys.ASCIIKeyNames, map[string]string{"\t": "tab"}) {
		t.Errorf("ASCIIKeyNames = %#v", txkeys.ASCIIKeyNames)
	}
	for key, aliases := range txkeys.KeyAliases {
		if len(aliases) == 0 {
			t.Errorf("KeyAliases[%q] is empty", key)
		}
	}
	for key, display := range txkeys.KeyDisplayAliases {
		if display == "" {
			t.Errorf("KeyDisplayAliases[%q] is empty", key)
		}
	}
}

func TestKeysHelpers(t *testing.T) {
	if !txkeys.IsAlnum('a') || !txkeys.IsAlnum('Z') || !txkeys.IsAlnum('中') || !txkeys.IsAlnum('²') || !txkeys.IsAlnum('1') {
		t.Errorf("isAlnum returned false for alphanumeric runes")
	}
	if txkeys.IsAlnum(' ') || txkeys.IsAlnum('-') || txkeys.IsAlnum('💩') {
		t.Errorf("isAlnum returned true for non-alphanumeric runes")
	}
	if !txkeys.IsPrintableString("") || !txkeys.IsPrintableString("abc") || !txkeys.IsPrintableString("a b") || !txkeys.IsPrintableString("中!") {
		t.Errorf("isPrintableString returned false for printable strings")
	}
	if txkeys.IsPrintableString("\x00") || txkeys.IsPrintableString("\t") || txkeys.IsPrintableString("\u00a0") || txkeys.IsPrintableString("a\nb") {
		t.Errorf("isPrintableString returned true for non-printable strings")
	}
	if got := txkeys.AsciiUpper("aBc-zé"); got != "ABC-Zé" {
		t.Errorf("asciiUpper = %q", got)
	}
}

func TestUnicodeName(t *testing.T) {
	tests := []struct {
		r    rune
		want string
		ok   bool
	}{
		{'A', "LATIN CAPITAL LETTER A", true},
		{'a', "LATIN SMALL LETTER A", true},
		{'?', "QUESTION MARK", true},
		{' ', "SPACE", true},
		{'£', "POUND SIGN", true},
		{'é', "LATIN SMALL LETTER E WITH ACUTE", true},
		{0x0301, "COMBINING ACUTE ACCENT", true},
		{'中', "CJK UNIFIED IDEOGRAPH-4E2D", true},
		{0x3400, "CJK UNIFIED IDEOGRAPH-3400", true},
		{0x4DBF, "CJK UNIFIED IDEOGRAPH-4DBF", true},
		{0x20000, "CJK UNIFIED IDEOGRAPH-20000", true},
		{0x33479, "CJK UNIFIED IDEOGRAPH-33479", true},
		{0xF900, "CJK COMPATIBILITY IDEOGRAPH-F900", true},
		{0x2FA1D, "CJK COMPATIBILITY IDEOGRAPH-2FA1D", true},
		{0xAC00, "HANGUL SYLLABLE GA", true},
		{0xD7A3, "HANGUL SYLLABLE HIH", true},
		{0x17000, "TANGUT IDEOGRAPH-17000", true},
		{0x18800, "TANGUT COMPONENT-001", true},
		{0x1B170, "NUSHU CHARACTER-1B170", true},
		{0x18B00, "KHITAN SMALL SCRIPT CHARACTER-18B00", true},
		{0x1F600, "GRINNING FACE", true},
		{'💩', "PILE OF POO", true},
		// Unnamed code points.
		{'\t', "", false},
		{0x00, "", false},
		{0x7f, "", false},
		{0x0378, "", false},
		{0xE000, "", false},
		{-1, "", false},
		{0x110000, "", false},
	}
	for _, test := range tests {
		got, ok := txkeys.UnicodeName(test.r)
		if ok != test.ok || got != test.want {
			t.Errorf("unicodeName(%#U) = (%q, %t), want (%q, %t)", test.r, got, ok, test.want, test.ok)
		}
	}
}

func TestUnicodeLookup(t *testing.T) {
	tests := []struct {
		name string
		want string
		ok   bool
	}{
		// Case-insensitive character names.
		{"LATIN SMALL LETTER A", "a", true},
		{"latin small letter a", "a", true},
		{"LaTiN sMaLl LeTtEr A", "a", true},
		{"SPACE", " ", true},
		{"hyphen-minus", "-", true},
		// Algorithmic names.
		{"CJK UNIFIED IDEOGRAPH-4E2D", "中", true},
		{"cjk unified ideograph-4e2d", "中", true},
		{"CJK UNIFIED IDEOGRAPH-3400", "㐀", true},
		{"CJK UNIFIED IDEOGRAPH-33479", "\U00033479", true},
		{"CJK UNIFIED IDEOGRAPH-03400", "", false},
		{"CJK UNIFIED IDEOGRAPH-3347A", "", false},
		{"CJK COMPATIBILITY IDEOGRAPH-F900", "\uf900", true},
		{"CJK COMPATIBILITY IDEOGRAPH-2FA1D", "\U0002FA1D", true},
		{"TANGUT IDEOGRAPH-17000", "\U00017000", true},
		{"TANGUT IDEOGRAPH-17001", "\U00017001", true},
		{"TANGUT IDEOGRAPH-22000", "", false},
		{"NUSHU CHARACTER-1B170", "\U0001B170", true},
		{"KHITAN SMALL SCRIPT CHARACTER-18B00", "\U00018B00", true},
		{"HANGUL SYLLABLE GA", "가", true},
		{"hangul syllable ga", "가", true},
		{"TANGUT COMPONENT-001", "\U00018800", true},
		{"TANGUT COMPONENT-1", "", false},
		// Name aliases and abbreviations from UCD NameAliases.
		{"TAB", "\t", true},
		{"tab", "\t", true},
		{"LF", "\n", true},
		{"new line", "\n", true},
		{"ESC", "\x1b", true},
		{"NUL", "\x00", true},
		{"SP", " ", true},
		{"DEL", "\x7f", true},
		{"NBSP", "\u00a0", true},
		{"NNBSP", "\u202f", true},
		{"BOM", "\ufeff", true},
		{"BYTE ORDER MARK", "\ufeff", true},
		{"ZWJ", "\u200d", true},
		{"ZWNJ", "\u200c", true},
		{"LRM", "\u200e", true},
		{"RLM", "\u200f", true},
		{"ALM", "\u061c", true},
		{"CGJ", "\u034f", true},
		{"VS1", "\ufe00", true},
		{"VS16", "\ufe0f", true},
		{"VS17", "\U000e0100", true},
		{"VS256", "\U000e01ef", true},
		{"FVS1", "\u180b", true},
		{"MVS", "\u180e", true},
		{"LATIN CAPITAL LETTER GHA", "\u01a2", true},
		{"LATIN SMALL LETTER GHA", "\u01a3", true},
		{"LATIN CAPITAL LETTER OI", "\u01a2", true},
		{"GREEK SMALL LETTER ALPHA WITH OXIA", "\u1f71", true},
		// Misses.
		{"", "", false},
		{"foo", "", false},
		{" question mark", "", false},
		{"QUESTION_MARK", "", false},
		{"HYPHEN MINUS", "", false},
		{"ſpace", "", false},
		{"NO BREAK SPACE", "", false},
		// Named sequences (e.g. KEYCAP DIGIT ONE) are a documented limitation.
		{"KEYCAP DIGIT ONE", "", false},
	}
	for _, test := range tests {
		got, ok := txkeys.UnicodeLookup(test.name)
		if ok != test.ok || got != test.want {
			t.Errorf("unicodeLookup(%q) = (%q, %t), want (%q, %t)", test.name, got, ok, test.want, test.ok)
		}
	}
}

func TestAlgorithmicRangeBoundaries(t *testing.T) {
	// Check every configured range: names are generated at both ends and the
	// code points just outside the ranges are not claimed by the algorithm.
	for _, rng := range txkeys.UnicodeAlgorithmicRanges {
		for _, r := range []rune{rng.Start, rng.End} {
			name, ok := txkeys.AlgorithmicUnicodeName(r)
			if !ok {
				t.Errorf("algorithmicUnicodeName(%#U) not found for range %s", r, rng.Prefix)
				continue
			}
			if !strings.HasPrefix(name, rng.Prefix) {
				t.Errorf("algorithmicUnicodeName(%#U) = %q, want prefix %q", r, name, rng.Prefix)
			}
			// Lookup must round-trip the name.
			got, ok := txkeys.UnicodeLookup(name)
			if !ok || got != string(r) {
				t.Errorf("unicodeLookup(%q) = (%q, %t), want %q", name, got, ok, string(r))
			}
		}
		if _, ok := txkeys.UnicodeLookup(rng.Prefix + "0000"); ok {
			t.Errorf("unicodeLookup accepted %s0000", rng.Prefix)
		}
		if _, ok := txkeys.UnicodeLookup(rng.Prefix + "110000"); ok {
			t.Errorf("unicodeLookup accepted %s110000", rng.Prefix)
		}
	}
}

// -----------------------------------------------------------------------------
// ansi_sequences.go
// -----------------------------------------------------------------------------

func TestANSISequencesStructure(t *testing.T) {
	if got := len(txansi.ANSISequencesKeys); got != 338 {
		t.Fatalf("len(ANSISequencesKeys) = %d, want 338", got)
	}
	keysKind, textKind, ignoreKind := 0, 0, 0
	for sequence, entry := range txansi.ANSISequencesKeys {
		switch entry.Kind {
		case txansi.ANSISequenceKindKeys:
			keysKind++
			if len(entry.Keys) == 0 {
				t.Errorf("sequence %q maps to no keys", sequence)
			}
		case txansi.ANSISequenceKindText:
			textKind++
			if entry.Text == "" {
				t.Errorf("sequence %q maps to empty text", sequence)
			}
		case txansi.ANSISequenceKindIgnore:
			ignoreKind++
			if entry.Kind != txansi.IgnoreSequence.Kind || len(entry.Keys) != 0 || entry.Text != "" {
				t.Errorf("sequence %q ignore entry should equal IgnoreSequence", sequence)
			}
		default:
			t.Errorf("sequence %q has unknown kind %d", sequence, entry.Kind)
		}
	}
	if keysKind != 283 || textKind != 29 || ignoreKind != 26 {
		t.Errorf("kind counts = (%d, %d, %d), want (283, 29, 26)", keysKind, textKind, ignoreKind)
	}
}

func TestANSISequencesValues(t *testing.T) {
	tests := []struct {
		sequence string
		kind     txansi.ANSISequenceKind
		keys     []txkeys.Keys
		text     string
	}{
		{" ", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysSpace}, ""},
		{"\r", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysEnter}, ""},
		{"\x00", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysControlAt}, ""},
		{"\x1b", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysEscape}, ""},
		{"\x1b\x1b", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysEscape}, ""},
		{"\u009b", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysShiftEscape}, ""},
		{"\x1b[Z", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysBackTab}, ""},
		{"\x1b[A", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysUp}, ""},
		{"\x1b[2;3~", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysEscape, txkeys.KeysInsert}, ""},
		{"\x1b[2;8~", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysEscape, txkeys.KeysControlShiftInsert}, ""},
		{"\x1b[62~", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysScrollUp}, ""},
		{"\x1b[63~", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysScrollDown}, ""},
		{"\x1b[1;5P", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysControlF1}, ""},
		{"\x1b[24@", txansi.ANSISequenceKindKeys, []txkeys.Keys{txkeys.KeysControlF22}, ""},
		{"\x1bOj", txansi.ANSISequenceKindText, nil, "*"},
		{"\x1bOy", txansi.ANSISequenceKindText, nil, "9"},
		{"\x1b§", txansi.ANSISequenceKindText, nil, "§"},
		{"\x1b[167;5u", txansi.ANSISequenceKindText, nil, "0"},
		{"\x1b[E", txansi.ANSISequenceKindIgnore, nil, ""},
		{"\x1b[G", txansi.ANSISequenceKindIgnore, nil, ""},
		{"\x1b[3;13~", txansi.ANSISequenceKindIgnore, nil, ""},
		{"\x1b[46;13u", txansi.ANSISequenceKindIgnore, nil, ""},
	}
	for _, test := range tests {
		entry, ok := txansi.ANSISequencesKeys[test.sequence]
		if !ok {
			t.Errorf("missing ANSI sequence %q", test.sequence)
			continue
		}
		if entry.Kind != test.kind {
			t.Errorf("sequence %q kind = %d, want %d", test.sequence, entry.Kind, test.kind)
		}
		if !reflect.DeepEqual(entry.Keys, test.keys) {
			t.Errorf("sequence %q keys = %v, want %v", test.sequence, entry.Keys, test.keys)
		}
		if entry.Text != test.text {
			t.Errorf("sequence %q text = %q, want %q", test.sequence, entry.Text, test.text)
		}
	}
}

func TestSyncAndPointerShape(t *testing.T) {
	if txansi.SyncStart != "\x1b[?2026h" {
		t.Errorf("SyncStart = %q", txansi.SyncStart)
	}
	if txansi.SyncEnd != "\x1b[?2026l" {
		t.Errorf("SyncEnd = %q", txansi.SyncEnd)
	}
	if got := txansi.SetPointerShape("pointer"); got != "\x1b]22;pointer\x07" {
		t.Errorf("SetPointerShape = %q", got)
	}
	if got := txansi.SetPointerShape(""); got != "\x1b]22;\x07" {
		t.Errorf("SetPointerShape(\"\") = %q", got)
	}
}

// -----------------------------------------------------------------------------
// binary_encode.go
// -----------------------------------------------------------------------------

func TestDumpLoadRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		data any
		// check compares the decoded value against data.
		check func(t *testing.T, decoded any)
	}{
		{"nil", nil, func(t *testing.T, d any) {
			if d != nil {
				t.Errorf("decoded = %#v, want nil", d)
			}
		}},
		{"false", false, func(t *testing.T, d any) {
			if d != false {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"true", true, func(t *testing.T, d any) {
			if d != true {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"negative int", -10, func(t *testing.T, d any) {
			if d != -10 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"zero", 0, func(t *testing.T, d any) {
			if d != 0 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"hundred", 100, func(t *testing.T, d any) {
			if d != 100 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"empty string", "", func(t *testing.T, d any) {
			if d != "" {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"emoji string", "💩", func(t *testing.T, d any) {
			if d != "💩" {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"hello", "Hello", func(t *testing.T, d any) {
			if d != "Hello" {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"bytes", []byte("World"), func(t *testing.T, d any) {
			if got, ok := d.([]byte); !ok || string(got) != "World" {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"empty bytes", []byte{}, func(t *testing.T, d any) {
			if got, ok := d.([]byte); !ok || len(got) != 0 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"empty list", []any{}, func(t *testing.T, d any) {
			if got, ok := d.([]any); !ok || len(got) != 0 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"empty tuple", txbinaryencode.Tuple{}, func(t *testing.T, d any) {
			if got, ok := d.(txbinaryencode.Tuple); !ok || len(got) != 0 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"nil in list", []any{nil}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, []any{nil}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"ints list", []any{1, 2, 3}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, []any{1, 2, 3}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"tuple", txbinaryencode.Tuple{0, "foo"}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, txbinaryencode.Tuple{0, "foo"}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"nested tuple", txbinaryencode.Tuple{1, "foo", "bar", "baz"}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, txbinaryencode.Tuple{1, "foo", "bar", "baz"}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"tuple with bytes", txbinaryencode.Tuple{"hello", []byte("world")}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, txbinaryencode.Tuple{"hello", []byte("world")}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"empty dict", txbinaryencode.NewDict(), func(t *testing.T, d any) {
			got, ok := d.(*txbinaryencode.Dict)
			if !ok || got.Len() != 0 {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"dict", txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "foo", Value: "bar"}), func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "foo", Value: "bar"})) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"dict with bytes keys", txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "foo", Value: "bar"}, txbinaryencode.DictEntry{Key: []byte("egg"), Value: []byte("baz")}), func(t *testing.T, d any) {
			got := d.(*txbinaryencode.Dict)
			if v, ok := got.Get("foo"); !ok || v != "bar" {
				t.Errorf("Get(foo) = %#v, %t", v, ok)
			}
			if v, ok := got.Get([]byte("egg")); !ok || !reflect.DeepEqual(v, []byte("baz")) {
				t.Errorf("Get(egg) = %#v, %t", v, ok)
			}
		}},
		{"dict with list", txbinaryencode.NewDict(
			txbinaryencode.DictEntry{Key: "foo", Value: "bar"},
			txbinaryencode.DictEntry{Key: []byte("egg"), Value: []byte("baz")},
			txbinaryencode.DictEntry{Key: "list_of_things", Value: []any{1, 2, 3, "Paul", "Jessica"}},
		), func(t *testing.T, d any) {
			got := d.(*txbinaryencode.Dict)
			if v, ok := got.Get("list_of_things"); !ok || !reflect.DeepEqual(v, []any{1, 2, 3, "Paul", "Jessica"}) {
				t.Errorf("Get(list_of_things) = %#v, %t", v, ok)
			}
		}},
		{"dict with tuple keys", txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: txbinaryencode.Tuple{1, 2}, Value: "x"}, txbinaryencode.DictEntry{Key: txbinaryencode.Tuple{"a", []byte("b")}, Value: "y"}), func(t *testing.T, d any) {
			got := d.(*txbinaryencode.Dict)
			if v, ok := got.Get(txbinaryencode.Tuple{1, 2}); !ok || v != "x" {
				t.Errorf("Get(tuple) = %#v, %t", v, ok)
			}
		}},
		{"list of tuples", []any{txbinaryencode.Tuple{1, 2}, txbinaryencode.Tuple{3, 4}}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, []any{txbinaryencode.Tuple{1, 2}, txbinaryencode.Tuple{3, 4}}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"list of list", []any{[]any{1}}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, []any{[]any{1}}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"list of empty dict", []any{txbinaryencode.NewDict()}, func(t *testing.T, d any) {
			if !reflect.DeepEqual(d, []any{txbinaryencode.NewDict()}) {
				t.Errorf("decoded = %#v", d)
			}
		}},
		{"large tuple", txbinaryencode.Tuple{strings.Repeat("foo ", 1000), strings.Repeat("bar ", 100), strings.Repeat("baz ", 500)}, func(t *testing.T, d any) {
			got := d.(txbinaryencode.Tuple)
			if len(got) != 3 || got[0] != strings.Repeat("foo ", 1000) || got[2] != strings.Repeat("baz ", 500) {
				t.Errorf("large tuple did not round trip")
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := txbinaryencode.Dump(test.data)
			if err != nil {
				t.Fatalf("Dump: %v", err)
			}
			decoded, err := txbinaryencode.Load(encoded)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			test.check(t, decoded)
			// Re-encoding the decoded value must produce identical bytes.
			reencoded, err := txbinaryencode.Dump(decoded)
			if err != nil {
				t.Fatalf("Dump(decoded): %v", err)
			}
			if !reflect.DeepEqual(encoded, reencoded) {
				t.Errorf("re-encoded bytes differ:\n got %q\nwant %q", reencoded, encoded)
			}
		})
	}
}

func TestDumpExactBytes(t *testing.T) {
	tests := []struct {
		data any
		want string
	}{
		{nil, "N"},
		{false, "F"},
		{true, "T"},
		{-10, "i-10e"},
		{0, "i0e"},
		{100, "i100e"},
		{"", "s0:"},
		{"💩", "s4:💩"},
		{"Hello", "s5:Hello"},
		{[]byte("World"), "5:World"},
		{[]byte{}, "0:"},
		{[]any{}, "le"},
		{txbinaryencode.Tuple{}, "te"},
		{[]any{nil}, "lNe"},
		{[]any{1, 2, 3}, "li1ei2ei3ee"},
		{txbinaryencode.Tuple{0, "foo"}, "ti0es3:fooe"},
		{txbinaryencode.Tuple{1, "foo"}, "ti1es3:fooe"},
		{txbinaryencode.Tuple{0, ""}, "ti0es0:e"},
		{[]any{"hello", []byte("world")}, "ls5:hello5:world" + "e"},
		{txbinaryencode.Tuple{"hello", []byte("world")}, "ts5:hello5:world" + "e"},
		{txbinaryencode.NewDict(), "de"},
		{txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "foo", Value: "bar"}), "ds3:foos3:bare"},
		{txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "foo", Value: "bar"}, txbinaryencode.DictEntry{Key: []byte("egg"), Value: []byte("baz")}), "ds3:foos3:bar3:egg3:baze"},
		{[]any{txbinaryencode.NewDict()}, "ldee"},
		{[]any{[]any{1}}, "lli1eee"},
		{[]any{txbinaryencode.Tuple{1, 2}, txbinaryencode.Tuple{3, 4}}, "lti1ei2eeti3ei4eee"},
		// Go integer types.
		{int8(-5), "i-5e"},
		{uint16(7), "i7e"},
		{uint64(18446744073709551615), "i18446744073709551615e"},
		// Slices, arrays and named string types.
		{[]string{"a", "b"}, "ls1:as1:be"},
		{[3]int{1, 2, 3}, "li1ei2ei3ee"},
		{txkeys.KeysEscape, "s6:escape"},
	}
	for _, test := range tests {
		got, err := txbinaryencode.Dump(test.data)
		if err != nil {
			t.Errorf("Dump(%#v) error: %v", test.data, err)
			continue
		}
		if string(got) != test.want {
			t.Errorf("Dump(%#v) = %q, want %q", test.data, got, test.want)
		}
	}
}

func TestDumpGoMapsAndDicts(t *testing.T) {
	// Go maps are encoded with sorted keys for deterministic output.
	encoded, err := txbinaryencode.Dump(map[string]any{"b": 2, "a": 1})
	if err != nil {
		t.Fatalf("Dump: %v", err)
	}
	if want := "ds1:ai1es1:bi2ee"; string(encoded) != want {
		t.Errorf("Dump(map) = %q, want %q", encoded, want)
	}
	// map[any]any with comparable keys.
	encoded, err = txbinaryencode.Dump(map[any]any{1: "one", "two": 2})
	if err != nil {
		t.Fatalf("Dump: %v", err)
	}
	if want := "di1es3:ones3:twoi2ee"; string(encoded) != want {
		t.Errorf("Dump(map[any]any) = %q, want %q", encoded, want)
	}
	// A nil map encodes as an empty dict.
	encoded, err = txbinaryencode.Dump(map[string]string(nil))
	if err != nil || string(encoded) != "de" {
		t.Errorf("Dump(nil map) = %q, %v", encoded, err)
	}
	// Dict values (not just pointers) are accepted.
	encoded, err = txbinaryencode.Dump(*txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "k", Value: "v"}))
	if err != nil || string(encoded) != "ds1:ks1:ve" {
		t.Errorf("Dump(Dict value) = %q, %v", encoded, err)
	}
	// A typed nil *Dict encodes as an empty dict.
	encoded, err = txbinaryencode.Dump((*txbinaryencode.Dict)(nil))
	if err != nil || string(encoded) != "de" {
		t.Errorf("Dump(nil *Dict) = %q, %v", encoded, err)
	}
	// Dicts nested in structures.
	encoded, err = txbinaryencode.Dump([]any{txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "x", Value: []any{1, txbinaryencode.Tuple{"y", []byte("z")}}})})
	if err != nil {
		t.Fatalf("Dump nested: %v", err)
	}
	if want := "lds1:xli1ets1:y1:zeeee"; string(encoded) != want {
		t.Errorf("Dump(nested) = %q, want %q", encoded, want)
	}
	_, err = txbinaryencode.Dump([]any{txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: []byte("bb"), Value: []byte("cc")}), txbinaryencode.Tuple{1.0}})
	if !errors.Is(err, txbinaryencode.ErrUnsupportedType) {
		t.Errorf("Dump with nested float error = %v, want ErrUnsupportedType", err)
	}
	// A go map with a non-encodable value reports an error.
	if _, err := txbinaryencode.Dump(map[string]any{"a": 1.5}); !errors.Is(err, txbinaryencode.ErrUnsupportedType) {
		t.Errorf("Dump(map with float) error = %v, want ErrUnsupportedType", err)
	}
	// A slice with a non-encodable value reports an error.
	if _, err := txbinaryencode.Dump([]any{1.5}); !errors.Is(err, txbinaryencode.ErrUnsupportedType) {
		t.Errorf("Dump(slice with float) error = %v, want ErrUnsupportedType", err)
	}
}

func TestDumpUnsupportedTypes(t *testing.T) {
	type someStruct struct{ A int }
	tests := []any{
		1.5,
		float32(1.5),
		complex(1, 2),
		someStruct{1},
		&someStruct{1},
		func() {},
		make(chan int),
		[1]float64{1.0},
		map[string]float64{"a": 1.0},
	}
	for _, data := range tests {
		if _, err := txbinaryencode.Dump(data); !errors.Is(err, txbinaryencode.ErrUnsupportedType) {
			t.Errorf("Dump(%T) error = %v, want ErrUnsupportedType", data, err)
		}
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []string{
		"",
		"100:hello",
		"i",
		"i1",
		"i10",
		"li1e",
		"x100",
		"l",
		"d",
		"t",
		"s",
		"s:",
		"s:a",
		"a",
		"e:",
		":",
		"ie",
		"i-e",
		"iabc",
		"10:ab",
		"s5:abc",
		"-1:abc",
		"tabc:hello",
		"i99999999999999999999999999999999e",
	}
	for _, data := range tests {
		_, err := txbinaryencode.Load([]byte(data))
		if err == nil {
			t.Errorf("Load(%q) returned no error", data)
			continue
		}
		var decodeErr *txbinaryencode.DecodeError
		if !errors.As(err, &decodeErr) {
			t.Errorf("Load(%q) error = %T %v, want *DecodeError", data, err, err)
		}
	}
	// Trailing data after a complete value is ignored, like Python.
	value, err := txbinaryencode.Load([]byte("dei1e"))
	if err != nil {
		t.Fatalf("Load with trailing data: %v", err)
	}
	if got, ok := value.(*txbinaryencode.Dict); !ok || got.Len() != 0 {
		t.Errorf("Load(dei1e) = %#v", value)
	}
}

func TestLoadTypes(t *testing.T) {
	tests := []struct {
		encoded string
		check   func(t *testing.T, value any)
	}{
		{"N", func(t *testing.T, v any) {
			if v != nil {
				t.Errorf("got %#v", v)
			}
		}},
		{"T", func(t *testing.T, v any) {
			if v != true {
				t.Errorf("got %#v", v)
			}
		}},
		{"F", func(t *testing.T, v any) {
			if v != false {
				t.Errorf("got %#v", v)
			}
		}},
		{"i-1e", func(t *testing.T, v any) {
			if v != -1 {
				t.Errorf("got %#v", v)
			}
		}},
		{"i 5 e", func(t *testing.T, v any) {
			if v != 5 {
				t.Errorf("got %#v", v)
			}
		}},
		{"i+5e", func(t *testing.T, v any) {
			if v != 5 {
				t.Errorf("got %#v", v)
			}
		}},
		{"i18446744073709551615e", func(t *testing.T, v any) {
			if v != uint64(18446744073709551615) {
				t.Errorf("got %#v", v)
			}
		}},
		{"3:abc", func(t *testing.T, v any) {
			if got, ok := v.([]byte); !ok || string(got) != "abc" {
				t.Errorf("got %#v", v)
			}
		}},
		{"s3:abc", func(t *testing.T, v any) {
			if v != "abc" {
				t.Errorf("got %#v", v)
			}
		}},
		{"s4:💩", func(t *testing.T, v any) {
			if v != "💩" {
				t.Errorf("got %#v", v)
			}
		}},
		{"le", func(t *testing.T, v any) {
			if got, ok := v.([]any); !ok || len(got) != 0 {
				t.Errorf("got %#v", v)
			}
		}},
		{"lNe", func(t *testing.T, v any) {
			if got, ok := v.([]any); !ok || len(got) != 1 || got[0] != nil {
				t.Errorf("got %#v", v)
			}
		}},
		{"te", func(t *testing.T, v any) {
			if got, ok := v.(txbinaryencode.Tuple); !ok || len(got) != 0 {
				t.Errorf("got %#v", v)
			}
		}},
		{"ti1es3:fooe", func(t *testing.T, v any) {
			if !reflect.DeepEqual(v, txbinaryencode.Tuple{1, "foo"}) {
				t.Errorf("got %#v", v)
			}
		}},
		{"de", func(t *testing.T, v any) {
			got, ok := v.(*txbinaryencode.Dict)
			if !ok || got.Len() != 0 {
				t.Errorf("got %#v", v)
			}
		}},
		{"ds1:ai1es1:bi2ee", func(t *testing.T, v any) {
			got, ok := v.(*txbinaryencode.Dict)
			if !ok {
				t.Fatalf("got %T", v)
			}
			if got.Len() != 2 {
				t.Errorf("len = %d", got.Len())
			}
			if val, _ := got.Get("b"); val != 2 {
				t.Errorf("Get(b) = %#v", val)
			}
		}},
		// Duplicate keys: later value replaces earlier, first position kept.
		{"ds1:ai1es1:ai2ee", func(t *testing.T, v any) {
			got := v.(*txbinaryencode.Dict)
			if got.Len() != 1 {
				t.Fatalf("len = %d", got.Len())
			}
			if val, _ := got.Get("a"); val != 2 {
				t.Errorf("Get(a) = %#v", val)
			}
		}},
	}
	for _, test := range tests {
		value, err := txbinaryencode.Load([]byte(test.encoded))
		if err != nil {
			t.Errorf("Load(%q) error: %v", test.encoded, err)
			continue
		}
		test.check(t, value)
	}
}

func TestLoadUTF8Replace(t *testing.T) {
	tests := []struct {
		data []byte
		want string
	}{
		{[]byte{0xff}, "\ufffd"},
		{[]byte{0xe2, 0x82}, "\ufffd"},
		{[]byte{0xe2, 0x82, 0x41}, "\ufffdA"},
		{[]byte{0xf0, 0x90, 0x80}, "\ufffd"},
		{[]byte{0xc0, 0xaf}, "\ufffd\ufffd"},
		{[]byte{0xed, 0xa0, 0x80}, "\ufffd\ufffd\ufffd"},
		{[]byte{0xf5, 0x80, 0x80, 0x80}, "\ufffd\ufffd\ufffd\ufffd"},
		{[]byte{0xe0, 0x80, 0x80}, "\ufffd\ufffd\ufffd"},
		{[]byte{0xe0, 0xa0}, "\ufffd"},
		{[]byte{0xe0, 0xa0, 0x80}, "\u0800"},
		{[]byte{0xf0, 0x80, 0x80, 0x80}, "\ufffd\ufffd\ufffd\ufffd"},
		{[]byte{0xf0, 0x90, 0x80, 0x41}, "\ufffdA"},
		{[]byte{0xf4, 0x90, 0x80, 0x80}, "\ufffd\ufffd\ufffd\ufffd"},
		{[]byte("abc\xffdef"), "abc\ufffddef"},
		{[]byte{0xc2}, "\ufffd"},
		{[]byte{0xc2, 0x41}, "\ufffdA"},
		{[]byte{0xe1, 0x80, 0x41}, "\ufffdA"},
		{[]byte("hello"), "hello"},
		{[]byte("中文"), "中文"},
	}
	for _, test := range tests {
		encoded := append([]byte("s"+strconv.Itoa(len(test.data))+":"), test.data...)
		value, err := txbinaryencode.Load(encoded)
		if err != nil {
			t.Errorf("Load(%q) error: %v", test.data, err)
			continue
		}
		if value != test.want {
			t.Errorf("Load(string % x) = %q, want %q", test.data, value, test.want)
		}
	}
}

func TestDictMethods(t *testing.T) {
	dict := txbinaryencode.NewDict()
	if dict.Len() != 0 || len(dict.Keys()) != 0 || len(dict.Values()) != 0 || len(dict.Entries()) != 0 {
		t.Errorf("new dict should be empty")
	}
	dict.Set("a", 1)
	dict.Set("b", 2)
	dict.Set("a", 3) // update in place, keeping order
	if dict.Len() != 2 {
		t.Fatalf("len = %d", dict.Len())
	}
	if got := dict.Keys(); !reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Errorf("Keys = %#v", got)
	}
	if got := dict.Values(); !reflect.DeepEqual(got, []any{3, 2}) {
		t.Errorf("Values = %#v", got)
	}
	if v, ok := dict.Get("a"); !ok || v != 3 {
		t.Errorf("Get(a) = %#v, %t", v, ok)
	}
	if _, ok := dict.Get("z"); ok {
		t.Errorf("Get(z) should not be found")
	}
	if !dict.Has("b") || dict.Has("z") {
		t.Errorf("Has returned unexpected result")
	}
	if !dict.Delete("a") || dict.Delete("a") {
		t.Errorf("Delete returned unexpected result")
	}
	if dict.Len() != 1 || !dict.Has("b") {
		t.Errorf("after Delete: %#v", dict.Entries())
	}
	clone := dict.Clone()
	if !clone.Equal(dict) {
		t.Errorf("clone should equal original")
	}
	clone.Set("c", 4)
	if clone.Equal(dict) {
		t.Errorf("modified clone should not equal original")
	}
	if !dict.Equal(dict.Clone()) {
		t.Errorf("Equal should compare entries")
	}
	// Entries returns a copy.
	entries := dict.Entries()
	entries[0].Key = "mutated"
	if dict.Entries()[0].Key != "b" {
		t.Errorf("Entries returned aliased data")
	}
	dict.Clear()
	if dict.Len() != 0 {
		t.Errorf("Clear did not remove entries")
	}
	// Equal handles nil receivers.
	var nilDict *txbinaryencode.Dict
	if nilDict.Equal(txbinaryencode.NewDict()) || !nilDict.Equal(nil) {
		t.Errorf("nil dict Equal")
	}
	// Key comparisons: numeric bool/int keys, bytes, tuples, nil.
	d := txbinaryencode.NewDict()
	d.Set(1, "int")
	d.Set(true, "bool") // equals 1 numerically -> replaces
	if d.Len() != 1 {
		t.Errorf("bool/int keys should collide, len = %d", d.Len())
	}
	if v, _ := d.Get(true); v != "bool" {
		t.Errorf("Get(true) = %#v", v)
	}
	d.Set(nil, "nil")
	if v, ok := d.Get(nil); !ok || v != "nil" {
		t.Errorf("Get(nil) = %#v, %t", v, ok)
	}
	d.Set([]byte("k"), "bytes")
	if v, ok := d.Get([]byte("k")); !ok || v != "bytes" {
		t.Errorf("Get(bytes) = %#v, %t", v, ok)
	}
	d.Set(txbinaryencode.Tuple{1, txbinaryencode.Tuple{"nested"}}, "tuple")
	if v, ok := d.Get(txbinaryencode.Tuple{1, txbinaryencode.Tuple{"nested"}}); !ok || v != "tuple" {
		t.Errorf("Get(tuple) = %#v, %t", v, ok)
	}
	// Other key types use reflect.DeepEqual.
	d.Set([]any{1, 2}, "slice")
	if v, ok := d.Get([]any{1, 2}); !ok || v != "slice" {
		t.Errorf("Get(slice) = %#v, %t", v, ok)
	}
	// Large unsigned key.
	d.Set(uint64(18446744073709551615), "big")
	if v, ok := d.Get(uint64(18446744073709551615)); !ok || v != "big" {
		t.Errorf("Get(big uint) = %#v, %t", v, ok)
	}
}

func TestBinaryEncodeEdgeCases(t *testing.T) {
	// DecodeError implements error with its message.
	decodeErr := &txbinaryencode.DecodeError{Message: "boom"}
	if got := decodeErr.Error(); got != "boom" {
		t.Errorf("DecodeError.Error() = %q, want %q", got, "boom")
	}
	if _, err := txbinaryencode.Load([]byte("i")); err == nil || err.Error() == "" {
		t.Errorf("Load error should carry a message, got %v", err)
	}

	// Malformed nested containers report DecodeError from every level.
	for _, data := range []string{"li", "ti", "ti1e", "di", "di1e", "dN", "lT", "tF"} {
		if _, err := txbinaryencode.Load([]byte(data)); err == nil {
			t.Errorf("Load(%q) returned no error", data)
			continue
		} else {
			var target *txbinaryencode.DecodeError
			if !errors.As(err, &target) {
				t.Errorf("Load(%q) error = %T, want *DecodeError", data, err)
			}
		}
	}

	// Dict.Equal distinguishes value and key mismatches.
	a := txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "a", Value: 1}, txbinaryencode.DictEntry{Key: "b", Value: 2})
	if a.Equal(txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "a", Value: 1}, txbinaryencode.DictEntry{Key: "b", Value: 9})) {
		t.Errorf("dicts with different values should not be Equal")
	}
	if a.Equal(txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "a", Value: 1}, txbinaryencode.DictEntry{Key: "c", Value: 2})) {
		t.Errorf("dicts with different keys should not be Equal")
	}

	// Numeric key comparison covers unsigned and bool keys, and large
	// unsigned keys fall back to DeepEqual.
	d := txbinaryencode.NewDict()
	d.Set(uint8(3), "uint")
	if v, ok := d.Get(3); !ok || v != "uint" {
		t.Errorf("Get(3) = %#v, %t", v, ok)
	}
	if d.Has(false) {
		t.Errorf("false should not match key 3")
	}
	big := uint64(1) << 63
	d.Set(big, "big")
	if v, ok := d.Get(big); !ok || v != "big" {
		t.Errorf("Get(big) = %#v, %t", v, ok)
	}

	// Dump reports nested unsupported values through every container type.
	unsupported := []struct {
		name  string
		value any
	}{
		{"dict key", txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: 1.5, Value: "v"})},
		{"dict value", txbinaryencode.NewDict(txbinaryencode.DictEntry{Key: "k", Value: 1.5})},
		{"map key", map[float64]any{1.5: "v"}},
		{"map value", map[string]any{"k": 1.5}},
		{"slice", []any{"ok", 1.5}},
		{"array", [2]any{1, 1.5}},
		{"tuple", txbinaryencode.Tuple{1.5}},
		{"struct", struct{}{}},
	}
	for _, test := range unsupported {
		if _, err := txbinaryencode.Dump(test.value); err == nil {
			t.Errorf("Dump(%s) returned no error", test.name)
		} else if !errors.Is(err, txbinaryencode.ErrUnsupportedType) {
			t.Errorf("Dump(%s) error = %v, want ErrUnsupportedType", test.name, err)
		}
	}

	// Nil values encode as None in every position.
	var nilDict *txbinaryencode.Dict
	nilCases := []struct {
		value   any
		encoded string
	}{
		{nil, "N"},
		{nilDict, "de"},
		{[]any{nil, nilDict}, "lNdee"},
		{txbinaryencode.Tuple{nil}, "tNe"},
		{map[string]any{"k": nil}, "ds1:kNe"},
	}
	for _, test := range nilCases {
		encoded, err := txbinaryencode.Dump(test.value)
		if err != nil {
			t.Errorf("Dump(%#v): %v", test.value, err)
			continue
		}
		if string(encoded) != test.encoded {
			t.Errorf("Dump(%#v) = %q, want %q", test.value, encoded, test.encoded)
		}
	}

	// Value-typed Dict values encode as dicts too.
	encoded, err := txbinaryencode.Dump([]any{txbinaryencode.Dict{}})
	if err != nil {
		t.Fatalf("Dump([]any{Dict{}}): %v", err)
	}
	if string(encoded) != "ldee" {
		t.Errorf("Dump([]any{Dict{}}) = %q, want %q", encoded, "ldee")
	}
	if dictEncoded, dictErr := txbinaryencode.Dump(txbinaryencode.Dict{}); dictErr != nil || string(dictEncoded) != "de" {
		t.Errorf("Dump(Dict{}) = (%q, %v), want (%q, nil)", dictEncoded, dictErr, "de")
	}

	// Map entries whose encoded keys compare equal are ordered by encoded
	// value, so int(1) and int64(1) keys (both "i1e") sort deterministically.
	encoded, err = txbinaryencode.Dump(map[any]any{int(1): 2, int64(1): 1})
	if err != nil {
		t.Fatalf("Dump(map tie): %v", err)
	}
	if string(encoded) != "di1ei1ei1ei2ee" {
		t.Errorf("Dump(map tie) = %q, want %q", encoded, "di1ei1ei1ei2ee")
	}
}

func TestUnicodeLookupAlgorithmicEdgeCases(t *testing.T) {
	tests := []string{
		"CJK UNIFIED IDEOGRAPH-123",         // fewer than 4 hex digits
		"CJK UNIFIED IDEOGRAPH-12G4",        // invalid hex
		"CJK UNIFIED IDEOGRAPH-0001",        // code point outside the range
		"CJK COMPATIBILITY IDEOGRAPH-1",     // fewer than 4 hex digits
		"CJK COMPATIBILITY IDEOGRAPH-F900F", // outside the compatibility range
		"CJK UNIFIED IDEOGRAPH-",            // empty hex
	}
	for _, name := range tests {
		if got, ok := txkeys.UnicodeLookup(name); ok {
			t.Errorf("unicodeLookup(%q) = %q, want not found", name, got)
		}
	}
}

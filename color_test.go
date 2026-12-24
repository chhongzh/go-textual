package textual

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Test helpers (prefixed to avoid clashing with helpers in other test files)
// ---------------------------------------------------------------------------

func colorTestParse(t *testing.T, text string) Color {
	t.Helper()
	color, err := ParseColor(text)
	if err != nil {
		t.Fatalf("ParseColor(%q) returned an unexpected error: %v", text, err)
	}
	return color
}

func colorTestWant(t *testing.T, context string, got, want Color) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %+v, want %+v", context, got, want)
	}
}

func colorTestWantFloat(t *testing.T, context string, got, want, tolerance float64) {
	t.Helper()
	if math.IsNaN(want) {
		if !math.IsNaN(got) {
			t.Errorf("%s: got %v, want NaN", context, got)
		}
		return
	}
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s: got %v, want %v (tolerance %v)", context, got, want, tolerance)
	}
}

func colorTestANSI(index, r, g, b int, a float64) Color {
	return Color{R: r, G: g, B: b, A: a, ANSI: ANSIIndex{Set: true, Index: index}}
}

func colorTestWantRich(t *testing.T, context string, got, want *RichColor) {
	t.Helper()
	if got == nil || want == nil {
		if got != want {
			t.Errorf("%s: got %v, want %v", context, got, want)
		}
		return
	}
	if got.Name != want.Name || got.Type != want.Type {
		t.Errorf("%s: got name %q type %v, want name %q type %v", context, got.Name, got.Type, want.Name, want.Type)
	}
	if (got.Number == nil) != (want.Number == nil) || (got.Number != nil && *got.Number != *want.Number) {
		t.Errorf("%s: got number %v, want number %v", context, got.Number, want.Number)
	}
	if (got.Triplet == nil) != (want.Triplet == nil) {
		t.Errorf("%s: got triplet %v, want triplet %v", context, got.Triplet, want.Triplet)
	} else if got.Triplet != nil && *got.Triplet != *want.Triplet {
		t.Errorf("%s: got triplet %+v, want triplet %+v", context, *got.Triplet, *want.Triplet)
	}
}

func colorTestIntPtr(value int) *int { return &value }

// ---------------------------------------------------------------------------
// Constants and constructors
// ---------------------------------------------------------------------------

func TestColorConstants(t *testing.T) {
	colorTestWant(t, "White", White, Color{R: 255, G: 255, B: 255, A: 1.0})
	colorTestWant(t, "Black", Black, Color{R: 0, G: 0, B: 0, A: 1.0})
	colorTestWant(t, "Transparent", Transparent, Color{R: 0, G: 0, B: 0, A: 0.0})
	colorTestWant(t, "parse transparent", colorTestParse(t, "transparent"), Transparent)
	if !Transparent.IsTransparent() {
		t.Error("Transparent.IsTransparent() = false, want true")
	}
	if White.CSS() != "rgb(255,255,255)" {
		t.Errorf("White.CSS() = %q", White.CSS())
	}
	if Black.CSS() != "rgb(0,0,0)" {
		t.Errorf("Black.CSS() = %q", Black.CSS())
	}
	if White.Hex() != "#FFFFFF" || Black.Hex() != "#000000" {
		t.Errorf("Hex constants = %q, %q", White.Hex(), Black.Hex())
	}
	if White.Hex6() != "#FFFFFF" || Black.Hex6() != "#000000" {
		t.Errorf("Hex6 constants = %q, %q", White.Hex6(), Black.Hex6())
	}
	if White.IsTransparent() || Black.IsTransparent() {
		t.Error("White/Black must not be transparent")
	}
}

func TestColorConstructors(t *testing.T) {
	tests := []struct {
		name string
		got  Color
		want Color
	}{
		{"NewColor", NewColor(1, 2, 3), Color{R: 1, G: 2, B: 3, A: 1.0}},
		{"NewColor zeros", NewColor(0, 0, 0), Color{R: 0, G: 0, B: 0, A: 1.0}},
		{"NewColorAlpha", NewColorAlpha(1, 2, 3, 0.5), Color{R: 1, G: 2, B: 3, A: 0.5}},
		{"NewANSIColor", NewANSIColor(4), Color{A: 1.0, ANSI: ANSIIndex{Set: true, Index: 4}}},
		{"NewANSIColor default", NewANSIColor(-1), Color{A: 1.0, ANSI: ANSIIndex{Set: true, Index: -1}}},
		{"Automatic default", Automatic(), Color{A: 1.0, Auto: true}},
		{"Automatic 50", Automatic(50), Color{A: 0.5, Auto: true}},
		{"Automatic 70.5", Automatic(70.5), Color{A: 0.705, Auto: true}},
		{"Automatic 0", Automatic(0), Color{A: 0, Auto: true}},
		{"Automatic extra args ignored", Automatic(25, 75), Color{A: 0.25, Auto: true}},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.got, test.want)
	}
}

// ---------------------------------------------------------------------------
// Parsing
// ---------------------------------------------------------------------------

func TestColorParseHex(t *testing.T) {
	tests := []struct {
		text string
		want Color
	}{
		{"#000000", NewColor(0, 0, 0)},
		{"#ffffff", NewColor(255, 255, 255)},
		{"#FFFFFF", NewColor(255, 255, 255)},
		{"#fab", NewColor(255, 170, 187)}, // #ffaabb
		{"#Fab", NewColor(255, 170, 187)},
		{"#fab0", NewColorAlpha(255, 170, 187, 0.0)},
		{"#fabf", NewColorAlpha(255, 170, 187, 1.0)},
		{"#020304ff", NewColorAlpha(2, 3, 4, 1.0)},
		{"#02030400", NewColorAlpha(2, 3, 4, 0.0)},
		{"#0203040f", NewColorAlpha(2, 3, 4, 15.0/255.0)},
		{"#02030480", NewColorAlpha(2, 3, 4, 128.0/255.0)},
		{"#12345678", NewColorAlpha(0x12, 0x34, 0x56, 0x78/255.0)},
		{"#123456\n", NewColor(0x12, 0x34, 0x56)},
	}
	for _, test := range tests {
		colorTestWant(t, fmt.Sprintf("ParseColor(%q)", test.text), colorTestParse(t, test.text), test.want)
	}
}

func TestColorParseRGB(t *testing.T) {
	tests := []struct {
		text string
		want Color
	}{
		{"rgb(0,0,0)", NewColor(0, 0, 0)},
		{"rgb(255,255,255)", NewColor(255, 255, 255)},
		{"rgb(2,3,4)", NewColor(2, 3, 4)},
		{"rgba(255,255,255,1)", NewColor(255, 255, 255)},
		{"rgba(2,3,4,1.0)", NewColor(2, 3, 4)},
		{"rgba(2,3,4,0.058823529411764705)", NewColorAlpha(2, 3, 4, 0.058823529411764705)},
		{"rgba(1,2,3,0.5)", NewColorAlpha(1, 2, 3, 0.5)},
		// Whitespace around numbers and commas is accepted.
		{"rgb( 1 , 2 , 3 )", NewColor(1, 2, 3)},
		{"rgb(1, 2, 3)", NewColor(1, 2, 3)},
		{"rgb( 300, 300 , 300 )", NewColor(255, 255, 255)},
		{"rgba( 2 , 3 , 4, 1.0 )", NewColor(2, 3, 4)},
		// Out of range components are clamped.
		{"rgb(300, 300, 300)", NewColor(255, 255, 255)},
		{"rgb(-1,-2,-3)", NewColor(0, 0, 0)},
		{"rgb(-100,-5,300)", NewColor(0, 0, 255)},
		{"rgba(300, 300, 300, 300)", NewColor(255, 255, 255)},
		{"rgba(1,2,3,1.5)", NewColor(1, 2, 3)},
		{"rgba(1,2,3,-1)", NewColorAlpha(1, 2, 3, 0.0)},
		// Fractions are truncated toward zero.
		{"rgb(1.9,2.5,3.9)", NewColor(1, 2, 3)},
		{"rgb(1.999,2.999,3.999)", NewColor(1, 2, 3)},
		{"rgba(1.999,2.999,3.999,0.999)", NewColorAlpha(1, 2, 3, 0.999)},
		// A trailing decimal point is valid.
		{"rgb(1.,2.,3.)", NewColor(1, 2, 3)},
		// Python's `$` matches before a trailing newline.
		{"rgb(1,2,3)\n", NewColor(1, 2, 3)},
		// Python's `\s` accepts Unicode whitespace around commas.
		{"rgb(1,\u00a02,3)", NewColor(1, 2, 3)},
		{"rgb(1,\u20032,3)", NewColor(1, 2, 3)},
		{"rgb(1,\u30002,3)", NewColor(1, 2, 3)},
		{"rgb(1,2,3\n)", NewColor(1, 2, 3)},
	}
	for _, test := range tests {
		colorTestWant(t, fmt.Sprintf("ParseColor(%q)", test.text), colorTestParse(t, test.text), test.want)
	}
}

func TestColorParseHSL(t *testing.T) {
	tests := []struct {
		text string
		want Color
	}{
		{"hsl(45,25%,25%)", NewColor(80, 72, 48)},
		{"hsla(45,25%,25%,0.35)", NewColorAlpha(80, 72, 48, 0.35)},
		{"hsl( 45, 25% , 25% )", NewColor(80, 72, 48)},
		{"hsla( 45, 25% , 25%, 0.35 )", NewColorAlpha(80, 72, 48, 0.35)},
		{"hsl(360,100%,50%)", NewColor(255, 0, 0)},
		{"hsl(0,100%,50%)", NewColor(255, 0, 0)},
		// Negative and > 360 hues wrap around.
		{"hsl(-90,50%,50%)", NewColor(127, 64, 191)},
		{"hsl(270,50%,50%)", NewColor(127, 64, 191)},
		{"hsla(-45, 50%, 50%, 0.2)", NewColorAlpha(191, 64, 159, 0.2)},
		{"hsla(315, 50%, 50%, 0.2)", NewColorAlpha(191, 64, 159, 0.2)},
		// Out of range values are clamped.
		{"hsl(400, 200%, 250%)", NewColor(255, 255, 255)},
		{"hsla(400, 200%, 250%, 1.9)", NewColor(255, 255, 255)},
		// Fractional hue / percentages.
		{"hsl(1.5, 50.5%, 25.5%)", NewColor(98, 34, 32)},
		{"hsl(1.5, 50.5%, 25.25%)", NewColor(97, 33, 32)},
		{"hsl(100,50.5%,25.%)", NewColor(53, 96, 32)},
		{"hsla(100,50%,50%,0.5)", NewColorAlpha(106, 191, 64, 0.5)},
		{"hsl(1,2%,3%)\n", NewColor(8, 8, 7)},
		{"hsl(45,\u00a025%,\u00a025%)", NewColor(80, 72, 48)},
	}
	for _, test := range tests {
		colorTestWant(t, fmt.Sprintf("ParseColor(%q)", test.text), colorTestParse(t, test.text), test.want)
	}
}

func TestColorParseNamedColors(t *testing.T) {
	tests := []struct {
		text string
		want Color
	}{
		{"red", NewColor(255, 0, 0)},
		{"green", NewColor(0, 128, 0)},
		{"lime", NewColor(0, 255, 0)},
		{"blue", NewColor(0, 0, 255)},
		{"white", NewColor(255, 255, 255)},
		{"black", NewColor(0, 0, 0)},
		{"grey", NewColor(128, 128, 128)},
		{"gray", NewColor(128, 128, 128)},
		{"rebeccapurple", NewColor(102, 51, 153)},
		{"aliceblue", NewColor(240, 248, 255)},
		{"orange", NewColor(255, 165, 0)},
		{"cyan", NewColor(0, 255, 255)},
		{"aqua", NewColor(0, 255, 255)},
		{"magenta", NewColor(255, 0, 255)},
		{"fuchsia", NewColor(255, 0, 255)},
		{"transparent", Color{R: 0, G: 0, B: 0, A: 0.0}},
		{"ansi_default", colorTestANSI(-1, 0, 0, 0, 1.0)},
		{"ansi_black", colorTestANSI(0, 0, 0, 0, 1.0)},
		{"ansi_red", colorTestANSI(1, 128, 0, 0, 1.0)},
		{"ansi_green", colorTestANSI(2, 0, 128, 0, 1.0)},
		{"ansi_white", colorTestANSI(7, 192, 192, 192, 1.0)},
		{"ansi_bright_black", colorTestANSI(8, 128, 128, 128, 1.0)},
		{"ansi_bright_red", colorTestANSI(9, 255, 0, 0, 1.0)},
		{"ansi_bright_white", colorTestANSI(15, 255, 255, 255, 1.0)},
	}
	for _, test := range tests {
		colorTestWant(t, fmt.Sprintf("ParseColor(%q)", test.text), colorTestParse(t, test.text), test.want)
	}
}

func TestColorNamedTableIntegrity(t *testing.T) {
	// The named color table must match textual's COLOR_NAME_TO_RGB exactly,
	// including dict insertion order (which affects suggestion tie-breaking).
	if len(colorNameTable) != 165 {
		t.Fatalf("colorNameTable has %d entries, want 165", len(colorNameTable))
	}
	var builder strings.Builder
	for _, entry := range colorNameTable {
		builder.WriteString(entry.name)
		builder.WriteByte(':')
		for i := 0; i < entry.n; i++ {
			if i > 0 {
				builder.WriteByte(',')
			}
			fmt.Fprintf(&builder, "%d", entry.rgba[i])
		}
		builder.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(builder.String()))
	const wantNamesDigest = "7eb2239d974a876817a2b5d122eec18bfa0f564f672fb41ea1e17a2df78da372"
	if got := hex.EncodeToString(sum[:]); got != wantNamesDigest {
		t.Errorf("color name table digest = %s, want %s", got, wantNamesDigest)
	}

	if len(colorANSIColorNames) != 16 {
		t.Fatalf("colorANSIColorNames has %d entries, want 16", len(colorANSIColorNames))
	}
	ansiSum := sha256.Sum256([]byte(strings.Join(colorANSIColorNames[:], ",")))
	const wantANSIDigest = "6ad1fd85dd933c7185847cc74488a84f5dbeee9726e0bc3fbed6783b6068ed53"
	if got := hex.EncodeToString(ansiSum[:]); got != wantANSIDigest {
		t.Errorf("ANSI color names digest = %s, want %s", got, wantANSIDigest)
	}

	// Every name in the table must parse to the corresponding color.
	for _, entry := range colorNameTable {
		want := Color{R: entry.rgba[0], G: entry.rgba[1], B: entry.rgba[2], A: 1.0}
		if entry.n == 4 {
			want.A = float64(entry.rgba[3])
		}
		if strings.HasPrefix(entry.name, "ansi_") {
			name := entry.name[len("ansi_"):]
			for index, ansiName := range colorANSIColorNames {
				if ansiName == name {
					want.ANSI = ANSIIndex{Set: true, Index: index}
				}
			}
		}
		colorTestWant(t, fmt.Sprintf("ParseColor(%q)", entry.name), colorTestParse(t, entry.name), want)
	}
}

func TestColorParseErrors(t *testing.T) {
	tests := []struct {
		input      string
		message    string
		suggestion string
	}{
		{
			"redu",
			"failed to parse 'redu' as a color; did you mean 'red'?",
			"red",
		},
		{
			"blu",
			"failed to parse 'blu' as a color; did you mean 'blue'?",
			"blue",
		},
		{
			"Red",
			"failed to parse 'Red' as a color; did you mean 'red'?",
			"red",
		},
		{
			"AliceBlue",
			"failed to parse 'AliceBlue' as a color; did you mean 'aliceblue'?",
			"aliceblue",
		},
		{
			" red",
			"failed to parse ' red' as a color; did you mean 'red'?",
			"red",
		},
		{
			"red ",
			"failed to parse 'red ' as a color; did you mean 'red'?",
			"red",
		},
		{
			"ansi_bogus",
			"failed to parse 'ansi_bogus' as a color; did you mean 'ansi_blue'?",
			"ansi_blue",
		},
		{
			"ansi_redd",
			"failed to parse 'ansi_redd' as a color; did you mean 'ansi_red'?",
			"ansi_red",
		},
		{
			"ansi_bright_re",
			"failed to parse 'ansi_bright_re' as a color; did you mean 'ansi_bright_red'?",
			"ansi_bright_red",
		},
		{
			"ansi_",
			"failed to parse 'ansi_' as a color; did you mean 'ansi_red'?",
			"ansi_red",
		},
		{
			"ansi_whitee",
			"failed to parse 'ansi_whitee' as a color; did you mean 'ansi_white'?",
			"ansi_white",
		},
		{
			"ansi_red ",
			"failed to parse 'ansi_red ' as a color; did you mean 'ansi_red'?",
			"ansi_red",
		},
		{
			"transparnt",
			"failed to parse 'transparnt' as a color; did you mean 'transparent'?",
			"transparent",
		},
		{
			"darkgren",
			"failed to parse 'darkgren' as a color; did you mean 'darkgreen'?",
			"darkgreen",
		},
		{
			"ligthblue",
			"failed to parse 'ligthblue' as a color; did you mean 'lightblue'?",
			"lightblue",
		},
		{
			"lightblu",
			"failed to parse 'lightblu' as a color; did you mean 'lightblue'?",
			"lightblue",
		},
		// Ties in similarity favour the lexicographically greater name.
		{
			"bvroy",
			"failed to parse 'bvroy' as a color; did you mean 'ivory'?",
			"ivory",
		},
		{
			"gary",
			"failed to parse 'gary' as a color; did you mean 'grey'?",
			"grey",
		},
		{
			"ansi_cglh",
			"failed to parse 'ansi_cglh' as a color; did you mean 'ansi_cyan'?",
			"ansi_cyan",
		},
		// No suggestion is made when the text starts with #, rgb or hsl, or
		// when nothing is close enough.
		{"R", "failed to parse 'R' as a color", ""},
		{"RED", "failed to parse 'RED' as a color", ""},
		{"xx", "failed to parse 'xx' as a color", ""},
		{"foo", "failed to parse 'foo' as a color", ""},
		{"", "failed to parse '' as a color", ""},
		{"ansi_default ", "failed to parse 'ansi_default ' as a color", ""},
		{"hslx(1,2,3)", "failed to parse 'hslx(1,2,3)' as a color", ""},
		{"rgb(1,2)", "failed to parse 'rgb(1,2)' as a color", ""},
		{"rgb(1,2,3", "failed to parse 'rgb(1,2,3' as a color", ""},
		{"rgb(1,2,3,4)", "failed to parse 'rgb(1,2,3,4)' as a color", ""},
		{"rgba(1,2,3,.5)", "failed to parse 'rgba(1,2,3,.5)' as a color", ""},
		{"rgb (1,2,3)", "failed to parse 'rgb (1,2,3)' as a color", ""},
		{"rgb1,2,3)", "failed to parse 'rgb1,2,3)' as a color", ""},
		{"rgb(1,2,3) ", "failed to parse 'rgb(1,2,3) ' as a color", ""},
		{"rgb\u00a0(1,2,3)", `failed to parse 'rgb\xa0(1,2,3)' as a color`, ""},
		{"rgb(1,2,3)\u00a0", `failed to parse 'rgb(1,2,3)\xa0' as a color`, ""},
		{"rgb(1,2,3)\n\n", `failed to parse 'rgb(1,2,3)\n\n' as a color`, ""},
		{"hsl(100, 50, 50)", "failed to parse 'hsl(100, 50, 50)' as a color", ""},
		{"hsl(100%, 50%, 50%)", "failed to parse 'hsl(100%, 50%, 50%)' as a color", ""},
		{"hsl(100, 50%, 50%, 0.5)", "failed to parse 'hsl(100, 50%, 50%, 0.5)' as a color", ""},
		{"hsla(100, 50%, 50%)", "failed to parse 'hsla(100, 50%, 50%)' as a color", ""},
		{"hsl(1,2%,3%)x", "failed to parse 'hsl(1,2%,3%)x' as a color", ""},
		{"#", "failed to parse '#' as a color", ""},
		{"##", "failed to parse '##' as a color", ""},
		{"#12345", "failed to parse '#12345' as a color", ""},
		{"#1234567", "failed to parse '#1234567' as a color", ""},
		{"#123456789", "failed to parse '#123456789' as a color", ""},
		{"#gggggg", "failed to parse '#gggggg' as a color", ""},
		// repr() quoting and escaping rules.
		{`'`, `failed to parse "'" as a color`, ""},
		{`a'b`, `failed to parse "a'b" as a color`, ""},
		{`a"b`, `failed to parse 'a"b' as a color`, ""},
		{`a'"b`, `failed to parse 'a\'"b' as a color`, ""},
		{`a\b`, `failed to parse 'a\\b' as a color`, ""},
		{"x\ny\tz", `failed to parse 'x\ny\tz' as a color`, ""},
		{"\x00", `failed to parse '\x00' as a color`, ""},
		{"中", "failed to parse '中' as a color", ""},
		{"é", "failed to parse 'é' as a color", ""},
	}
	for _, test := range tests {
		got, err := ParseColor(test.input)
		if err == nil {
			t.Errorf("ParseColor(%q) = %+v, want error", test.input, got)
			continue
		}
		var parseErr *ColorParseError
		if !errors.As(err, &parseErr) {
			t.Errorf("ParseColor(%q) error type = %T, want *ColorParseError", test.input, err)
			continue
		}
		if parseErr.Message != test.message {
			t.Errorf("ParseColor(%q) message = %q, want %q", test.input, parseErr.Message, test.message)
		}
		if parseErr.Error() != test.message {
			t.Errorf("ParseColor(%q) Error() = %q, want %q", test.input, parseErr.Error(), test.message)
		}
		if parseErr.SuggestedColor != test.suggestion {
			t.Errorf("ParseColor(%q) suggestion = %q, want %q", test.input, parseErr.SuggestedColor, test.suggestion)
		}
		if parseErr.HasSuggestion() != (test.suggestion != "") {
			t.Errorf("ParseColor(%q) HasSuggestion() = %v, want %v", test.input, parseErr.HasSuggestion(), test.suggestion != "")
		}
	}
}

func TestColorParseMethod(t *testing.T) {
	// Color.Parse mirrors the Python classmethod Color.parse.
	got, err := (Color{}).Parse("red")
	if err != nil {
		t.Fatalf("Color{}.Parse(\"red\") returned an error: %v", err)
	}
	colorTestWant(t, "Color{}.Parse", got, NewColor(255, 0, 0))

	if _, err := (Color{}).Parse("not-a-color"); err == nil {
		t.Error("Color{}.Parse(\"not-a-color\") should return an error")
	}
}

// ---------------------------------------------------------------------------
// Color properties
// ---------------------------------------------------------------------------

func TestColorInverse(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want Color
	}{
		{"with alpha", Color{R: 55, G: 0, B: 255, A: 0.1}, Color{R: 200, G: 255, B: 0, A: 0.1}},
		{"black", Black, White},
		{"white", White, Black},
		{"drops ansi and auto", Color{R: 10, G: 20, B: 30, A: 0.5, ANSI: ANSIIndex{Set: true, Index: 1}, Auto: true}, Color{R: 245, G: 235, B: 225, A: 0.5}},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.in.Inverse(), test.want)
	}
}

func TestColorIsTransparent(t *testing.T) {
	tests := []struct {
		color Color
		want  bool
	}{
		{Color{R: 0, G: 0, B: 0, A: 0}, true},
		{Color{R: 20, G: 20, B: 30, A: 0}, true},
		{Color{R: 20, G: 20, B: 30, A: 0.01}, false},
		{Color{R: 20, G: 20, B: 30, A: 1}, false},
		{colorTestANSI(1, 20, 20, 30, 0), false},
		{Transparent, true},
		{Color{R: 0, G: 0, B: 0, A: 0, Auto: true}, true},
	}
	for _, test := range tests {
		if got := test.color.IsTransparent(); got != test.want {
			t.Errorf("%+v.IsTransparent() = %v, want %v", test.color, got, test.want)
		}
	}
}

func TestColorClamped(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want Color
	}{
		{"upstream", Color{R: 300, G: 100, B: -20, A: 1.5}, Color{R: 255, G: 100, B: 0, A: 1.0}},
		{"negative alpha", Color{R: -1, G: -1, B: -1, A: -1}, Color{R: 0, G: 0, B: 0, A: 0}},
		{"already clamped", NewColor(1, 2, 3), NewColor(1, 2, 3)},
		{"preserves ansi and auto", Color{R: 300, G: -5, B: 10, A: 2, ANSI: ANSIIndex{Set: true, Index: 3}, Auto: true}, Color{R: 255, G: 0, B: 10, A: 1, ANSI: ANSIIndex{Set: true, Index: 3}, Auto: true}},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.in.Clamped(), test.want)
	}
}

func TestColorNormalizedAndRGB(t *testing.T) {
	color := NewColor(255, 128, 64)
	r, g, b := color.Normalized()
	colorTestWantFloat(t, "normalized r", r, 1.0, 1e-15)
	colorTestWantFloat(t, "normalized g", g, 128.0/255.0, 1e-15)
	colorTestWantFloat(t, "normalized b", b, 64.0/255.0, 1e-15)
	if r != 1.0 || g != 128.0/255.0 || b != 64.0/255.0 {
		t.Errorf("Normalized() = (%v, %v, %v)", r, g, b)
	}

	withAlpha := Color{R: 10, G: 20, B: 30, A: 0.55}
	rr, rg, rb := withAlpha.RGB()
	if rr != 10 || rg != 20 || rb != 30 {
		t.Errorf("RGB() = (%d, %d, %d), want (10, 20, 30)", rr, rg, rb)
	}
	// Normalized ignores alpha.
	nr, ng, nb := withAlpha.Normalized()
	colorTestWantFloat(t, "normalized alpha ignored r", nr, 10.0/255.0, 0)
	colorTestWantFloat(t, "normalized alpha ignored g", ng, 20.0/255.0, 0)
	colorTestWantFloat(t, "normalized alpha ignored b", nb, 30.0/255.0, 0)
}

func TestColorHSLAndHSV(t *testing.T) {
	red := NewColor(200, 20, 32)

	hsl := red.HSL()
	colorTestWantFloat(t, "hsl.h", hsl.H, 0.9888888888888889, 1e-15)
	colorTestWantFloat(t, "hsl.s", hsl.S, 0.818181818181818, 1e-15)
	colorTestWantFloat(t, "hsl.l", hsl.L, 0.43137254901960786, 1e-15)

	roundTrip := FromHSL(hsl.H, hsl.S, hsl.L)
	rr, rg, rb := roundTrip.Normalized()
	dr, dg, db := red.Normalized()
	colorTestWantFloat(t, "from_hsl r", rr, dr, 1e-5)
	colorTestWantFloat(t, "from_hsl g", rg, dg, 1e-5)
	colorTestWantFloat(t, "from_hsl b", rb, db, 1e-5)

	hsv := red.HSV()
	colorTestWantFloat(t, "hsv.h", hsv.H, 0.9888888888888889, 1e-15)
	colorTestWantFloat(t, "hsv.s", hsv.S, 0.8999999999999999, 1e-15)
	colorTestWantFloat(t, "hsv.v", hsv.V, 0.7843137254901961, 1e-15)

	hsvRoundTrip := FromHSV(hsv.H, hsv.S, hsv.V)
	hr, hg, hb := hsvRoundTrip.Normalized()
	colorTestWantFloat(t, "from_hsv r", hr, dr, 1e-5)
	colorTestWantFloat(t, "from_hsv g", hg, dg, 1e-5)
	colorTestWantFloat(t, "from_hsv b", hb, db, 1e-5)

	// Achromatic colors.
	if got := Black.HSL(); got != (HSL{H: 0, S: 0, L: 0}) {
		t.Errorf("Black.HSL() = %+v", got)
	}
	if got := White.HSL(); got != (HSL{H: 0, S: 0, L: 1}) {
		t.Errorf("White.HSL() = %+v", got)
	}
	if got := Black.HSV(); got != (HSV{H: 0, S: 0, V: 0}) {
		t.Errorf("Black.HSV() = %+v", got)
	}
	if got := White.HSV(); got != (HSV{H: 0, S: 0, V: 1}) {
		t.Errorf("White.HSV() = %+v", got)
	}
	if got := NewColor(255, 0, 0).HSL(); got != (HSL{H: 0, S: 1, L: 0.5}) {
		t.Errorf("red.HSL() = %+v", got)
	}
	if got := NewColor(0, 255, 0).HSL(); got != (HSL{H: 1.0 / 3.0, S: 1, L: 0.5}) {
		t.Errorf("green.HSL() = %+v", got)
	}
	if got := NewColor(0, 0, 255).HSL(); got != (HSL{H: 2.0 / 3.0, S: 1, L: 0.5}) {
		t.Errorf("blue.HSL() = %+v", got)
	}
	if got := NewColor(0, 255, 0).HSV(); got != (HSV{H: 1.0 / 3.0, S: 1, V: 1}) {
		t.Errorf("green.HSV() = %+v", got)
	}
	if got := NewColor(0, 0, 255).HSV(); got != (HSV{H: 2.0 / 3.0, S: 1, V: 1}) {
		t.Errorf("blue.HSV() = %+v", got)
	}

	// Light colors (lightness > 0.5) exercise the other saturation formula.
	light := NewColor(200, 210, 220).HSL()
	colorTestWantFloat(t, "light hsl.h", light.H, 0.5833333333333335, 1e-15)
	colorTestWantFloat(t, "light hsl.s", light.S, 0.2222222222222224, 1e-15)
	colorTestWantFloat(t, "light hsl.l", light.L, 0.8235294117647058, 1e-15)
	warm := NewColor(255, 128, 64).HSL()
	colorTestWantFloat(t, "warm hsl.h", warm.H, 0.055846422338568937, 1e-15)
	colorTestWantFloat(t, "warm hsl.s", warm.S, 1.0, 1e-15)
	colorTestWantFloat(t, "warm hsl.l", warm.L, 0.6254901960784314, 1e-15)
}

func TestColorHSLCSS(t *testing.T) {
	tests := []struct {
		hsl  HSL
		want string
	}{
		{HSL{H: 0.9888888888888889, S: 0.818181818181818, L: 0.43137254901960786}, "hsl(356,81.8%,43.1%)"},
		{HSL{H: 0, S: 0, L: 0}, "hsl(0,0%,0%)"},
		{HSL{H: 0.5, S: 1, L: 0.5}, "hsl(180,100%,50%)"},
		{HSL{H: 1, S: 0, L: 0}, "hsl(360,0%,0%)"},
		{HSL{H: 0.25, S: 0.5, L: 0.75}, "hsl(90,50%,75%)"},
		{HSL{H: 0.12345, S: 0.1234, L: 0.1234}, "hsl(44.4,12.3%,12.3%)"},
		{HSL{H: 0.9999, S: 0.9999, L: 0.9999}, "hsl(360,100%,100%)"},
		{HSL{H: 0, S: 0, L: 0.9999}, "hsl(0,0%,100%)"},
	}
	for _, test := range tests {
		if got := test.hsl.CSS(); got != test.want {
			t.Errorf("HSL%+v.CSS() = %q, want %q", test.hsl, got, test.want)
		}
	}
	if got := NewColor(200, 20, 32).HSL().CSS(); got != "hsl(356,81.8%,43.1%)" {
		t.Errorf("red.HSL().CSS() = %q", got)
	}
}

func TestColorFromHSLAndHSV(t *testing.T) {
	hslTests := []struct {
		h, s, l float64
		want    Color
	}{
		{0, 1, 0.5, NewColor(255, 0, 0)},
		{1.0 / 3.0, 1, 0.5, NewColor(0, 255, 0)},
		{2.0 / 3.0, 1, 0.5, NewColor(0, 0, 255)},
		{0, 0, 0.5, NewColor(128, 128, 128)},
		{0, 0, 0, NewColor(0, 0, 0)},
		{1, 1, 0.5, NewColor(255, 0, 0)},
		{0.5, 0.5, 0.5, NewColor(64, 191, 191)},
		{0, 1, 1, NewColor(255, 255, 255)},
		{-0.25, 0.5, 0.5, NewColor(127, 64, 191)},
	}
	for _, test := range hslTests {
		colorTestWant(t, fmt.Sprintf("FromHSL(%v, %v, %v)", test.h, test.s, test.l), FromHSL(test.h, test.s, test.l), test.want)
	}

	hsvTests := []struct {
		h, s, v float64
		want    Color
	}{
		{0, 1, 1, NewColor(255, 0, 0)},
		{1.0 / 3.0, 1, 1, NewColor(0, 255, 0)},
		{2.0 / 3.0, 1, 1, NewColor(0, 0, 255)},
		{0, 0, 0.5, NewColor(128, 128, 128)},
		{0.5, 0.5, 0.5, NewColor(64, 128, 128)},
		{0, 0, 0, NewColor(0, 0, 0)},
		{1, 0.5, 1, NewColor(255, 128, 128)},
		{-0.25, 0.5, 0.5, NewColor(128, 64, 159)},
		{0.2, 0.5, 1, NewColor(229, 255, 128)},
		{0.5, 0.5, 1, NewColor(128, 255, 255)},
		{0.9, 0.5, 1, NewColor(255, 128, 204)},
	}
	for _, test := range hsvTests {
		colorTestWant(t, fmt.Sprintf("FromHSV(%v, %v, %v)", test.h, test.s, test.v), FromHSV(test.h, test.s, test.v), test.want)
	}
}

func TestColorBrightness(t *testing.T) {
	tests := []struct {
		color Color
		want  float64
	}{
		{White, 1},
		{Black, 0},
		{NewColor(127, 127, 127), 0.49803921568627446},
		{NewColor(255, 127, 64), 0.6199607843137255},
		{NewColor(255, 0, 0), 0.299},
		{NewColor(0, 255, 0), 0.587},
		{NewColor(0, 0, 255), 0.114},
	}
	for _, test := range tests {
		colorTestWantFloat(t, fmt.Sprintf("%+v.Brightness()", test.color), test.color.Brightness(), test.want, 1e-15)
	}
}

func TestColorHex(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want string
	}{
		{"opaque", NewColor(255, 0, 127), "#FF007F"},
		{"half alpha", Color{R: 255, G: 0, B: 127, A: 0.5}, "#FF007F7F"},
		{"black", NewColor(0, 0, 0), "#000000"},
		{"white", NewColor(255, 255, 255), "#FFFFFF"},
		{"clamped", Color{R: 300, G: 100, B: -20, A: 1}, "#FF6400"},
		{"alpha truncated", Color{R: 255, G: 0, B: 127, A: 0.999}, "#FF007FFE"},
		{"alpha above one clamped", Color{R: 255, G: 0, B: 127, A: 1.5}, "#FF007F"},
		{"alpha below zero clamped", Color{R: 255, G: 0, B: 127, A: -1}, "#FF007F00"},
		{"ansi red", colorTestANSI(1, 0, 0, 0, 1), "ansi_red"},
		{"ansi default", colorTestANSI(-1, 0, 0, 0, 1), "ansi_default"},
		{"ansi bright white", colorTestANSI(15, 0, 0, 0, 1), "ansi_bright_white"},
		{"transparent", Transparent, "#00000000"},
	}
	for _, test := range tests {
		if got := test.in.Hex(); got != test.want {
			t.Errorf("%s: Hex() = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestColorHex6(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want string
	}{
		{"black", NewColor(0, 0, 0), "#000000"},
		{"white ignores alpha", Color{R: 255, G: 255, B: 255, A: 0.25}, "#FFFFFF"},
		{"with alpha", Color{R: 255, G: 0, B: 127, A: 0.5}, "#FF007F"},
		{"clamped", Color{R: 300, G: -5, B: 127, A: 0.5}, "#FF007F"},
		{"ansi color still returns rgb hex", colorTestANSI(1, 128, 0, 0, 1), "#800000"},
		{"ansi default", colorTestANSI(-1, 0, 0, 0, 1), "#000000"},
	}
	for _, test := range tests {
		if got := test.in.Hex6(); got != test.want {
			t.Errorf("%s: Hex6() = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestColorCSS(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want string
	}{
		{"rgb", NewColor(10, 20, 30), "rgb(10,20,30)"},
		{"rgb test", NewColor(255, 0, 127), "rgb(255,0,127)"},
		{"rgba", Color{R: 10, G: 20, B: 30, A: 0.5}, "rgba(10,20,30,0.5)"},
		{"rgba test", Color{R: 255, G: 0, B: 127, A: 0.5}, "rgba(255,0,127,0.5)"},
		{"ansi", colorTestANSI(1, 0, 0, 0, 1), "ansi_red"},
		{"ansi default", colorTestANSI(-1, 0, 0, 0, 1), "ansi_default"},
		{"auto with alpha", Color{R: 10, G: 20, B: 30, A: 0.5, ANSI: ANSIIndex{Index: 0}, Auto: true}, "auto 50%"},
		{"auto opaque", Automatic(), "auto"},
		{"auto 100 percent", Automatic(100), "auto"},
		{"auto 70.5", Automatic(70.5), "auto 70.5%"},
		{"auto 0", Automatic(0), "auto 0%"},
		{"auto 33.333", Automatic(33.333), "auto 33.3%"},
		{"auto tiny", Automatic(0.001), "auto 0.0%"},
		{"auto above 100 clamped", Automatic(150), "auto"},
		{"auto negative clamped", Automatic(-50), "auto 0%"},
		{"auto nan", Automatic(math.NaN()), "auto nan%"},
		{"rgba nan", Color{R: 1, G: 2, B: 3, A: math.NaN()}, "rgba(1,2,3,nan)"},
		{"auto ignores ansi", Color{R: 0, G: 0, B: 0, A: 0.5, ANSI: ANSIIndex{Set: true, Index: 1}, Auto: true}, "auto 50%"},
		{"tiny alpha", Color{R: 10, G: 20, B: 30, A: 1e-05}, "rgba(10,20,30,1e-05)"},
		{"large alpha", Color{R: 10, G: 20, B: 30, A: 1e16}, "rgba(10,20,30,1e+16)"},
		{"alpha 1e15", Color{R: 10, G: 20, B: 30, A: 1e15}, "rgba(10,20,30,1000000000000000.0)"},
		{"alpha from hex byte", Color{R: 2, G: 3, B: 4, A: 15.0 / 255.0}, "rgba(2,3,4,0.058823529411764705)"},
		{"alpha zero", Color{R: 1, G: 2, B: 3, A: 0}, "rgba(1,2,3,0.0)"},
		{"no clamping", Color{R: -5, G: 300, B: 30, A: 1}, "rgb(-5,300,30)"},
	}
	for _, test := range tests {
		if got := test.in.CSS(); got != test.want {
			t.Errorf("%s: CSS() = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestColorMonochrome(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want Color
	}{
		{"darkish", NewColor(10, 20, 30), NewColor(19, 19, 19)},
		{"keeps alpha", Color{R: 10, G: 20, B: 30, A: 0.5}, Color{R: 19, G: 19, B: 19, A: 0.5}},
		{"white", NewColor(255, 255, 255), NewColor(255, 255, 255)},
		{"black", NewColor(0, 0, 0), NewColor(0, 0, 0)},
		{"red", NewColor(255, 0, 0), NewColor(54, 54, 54)},
		{"greyish", NewColor(200, 210, 220), NewColor(209, 209, 209)},
		// Python round() uses round-half-to-even.
		{"half round down to even", NewColor(0, 41, 44), NewColor(32, 32, 32)},
		{"half round down to even b", NewColor(0, 42, 228), NewColor(46, 46, 46)},
		{"half round down to even c", NewColor(0, 96, 164), NewColor(80, 80, 80)},
		{"half round up to even", NewColor(44, 3, 0), NewColor(12, 12, 12)},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.in.Monochrome(), test.want)
	}
}

func TestColorWithAlpha(t *testing.T) {
	colorTestWant(t, "with alpha", NewColor(255, 50, 100).WithAlpha(0.25), Color{R: 255, G: 50, B: 100, A: 0.25})
	// WithAlpha drops ANSI and auto flags, like Python's Color(r, g, b, alpha).
	dropped := Color{R: 10, G: 20, B: 30, A: 0.5, ANSI: ANSIIndex{Set: true, Index: 1}, Auto: true}.WithAlpha(0.75)
	colorTestWant(t, "with alpha drops ansi and auto", dropped, Color{R: 10, G: 20, B: 30, A: 0.75})
}

func TestColorMultiplyAlpha(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		arg  float64
		want Color
	}{
		{"opaque half", NewColor(100, 100, 100), 0.5, Color{R: 100, G: 100, B: 100, A: 0.5}},
		{"half half", Color{R: 100, G: 100, B: 100, A: 0.5}, 0.5, Color{R: 100, G: 100, B: 100, A: 0.25}},
		{"by zero", NewColor(100, 100, 100), 0, Color{R: 100, G: 100, B: 100, A: 0}},
		{"by one", NewColor(100, 100, 100), 1, NewColor(100, 100, 100)},
		{
			"ansi returned unchanged",
			colorTestANSI(1, 10, 20, 30, 0.5), 0.1,
			colorTestANSI(1, 10, 20, 30, 0.5),
		},
		{
			"auto preserved",
			Color{R: 10, G: 20, B: 30, A: 0.5, Auto: true}, 0.5,
			Color{R: 10, G: 20, B: 30, A: 0.25, Auto: true},
		},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.in.MultiplyAlpha(test.arg), test.want)
	}
}

// ---------------------------------------------------------------------------
// Blending, tinting, adding
// ---------------------------------------------------------------------------

func TestColorBlend(t *testing.T) {
	black := NewColor(0, 0, 0)
	white := NewColor(255, 255, 255)

	tests := []struct {
		name        string
		start       Color
		destination Color
		factor      float64
		alpha       []float64
		want        Color
	}{
		{"factor zero", black, white, 0, nil, black},
		{"factor one", black, white, 1.0, nil, white},
		{"factor half", black, white, 0.5, nil, NewColor(127, 127, 127)},
		{"negative factor returns self", black, white, -0.5, nil, black},
		{"factor above one returns destination", black, white, 1.5, nil, white},
		{"factor zero does not apply alpha", Color{R: 1, G: 2, B: 3, A: 0.5}, NewColor(10, 20, 30), 0, []float64{0.9}, Color{R: 1, G: 2, B: 3, A: 0.5}},
		{
			"alpha interpolated",
			Color{R: 50, G: 100, B: 200, A: 0.2},
			Color{R: 10, G: 20, B: 30, A: 0.9},
			0.5, nil,
			Color{R: 30, G: 60, B: 115, A: 0.55},
		},
		{
			"explicit alpha",
			Color{R: 50, G: 100, B: 200, A: 0.2},
			Color{R: 10, G: 20, B: 30, A: 0.9},
			0.5, []float64{0.7},
			Color{R: 30, G: 60, B: 115, A: 0.7},
		},
		{
			"truncates toward zero",
			Color{R: 0, G: 0, B: 0, A: 1},
			Color{R: 255, G: 255, B: 255, A: 1},
			0.001, nil,
			Color{R: 0, G: 0, B: 0, A: 1},
		},
		{
			"automatic bright destination picks black",
			NewColor(200, 200, 200), Automatic(), 0.5, nil,
			NewColor(100, 100, 100),
		},
		{
			"automatic dark destination picks white",
			NewColor(20, 20, 20), Automatic(), 0.5, nil,
			NewColor(137, 137, 137),
		},
		{
			"automatic destination with alpha",
			NewColor(200, 200, 200), Automatic(50), 0.5, nil,
			Color{R: 100, G: 100, B: 100, A: 0.75},
		},
		{
			"ansi destination is returned as-is",
			NewColor(10, 20, 30), colorTestANSI(1, 128, 0, 0, 1), 0.5, nil,
			colorTestANSI(1, 128, 0, 0, 1),
		},
		{
			"ansi destination beats factor zero",
			NewColor(10, 20, 30), colorTestANSI(1, 128, 0, 0, 1), 0, nil,
			colorTestANSI(1, 128, 0, 0, 1),
		},
		{
			"result drops ansi and auto flags from source",
			Color{R: 1, G: 2, B: 3, A: 1, ANSI: ANSIIndex{Set: true, Index: 1}, Auto: true},
			NewColor(10, 20, 30),
			0.5, nil,
			Color{R: 5, G: 11, B: 16, A: 1},
		},
	}
	for _, test := range tests {
		got := test.start.Blend(test.destination, test.factor, test.alpha...)
		colorTestWant(t, test.name, got, test.want)
	}
}

func TestColorTint(t *testing.T) {
	tests := []struct {
		name string
		base Color
		tint Color
		want Color
	}{
		{"opaque tint replaces", NewColor(0, 0, 0), NewColor(10, 20, 30), NewColor(10, 20, 30)},
		{"half alpha", Color{R: 0, G: 0, B: 0, A: 0.5}, Color{R: 255, G: 255, B: 255, A: 0.5}, Color{R: 127, G: 127, B: 127, A: 0.5}},
		{"keeps base alpha", Color{R: 100, G: 0, B: 0, A: 0.2}, Color{R: 0, G: 100, B: 0, A: 0.5}, Color{R: 50, G: 50, B: 0, A: 0.2}},
		{
			"ansi tint is ignored",
			NewColor(10, 20, 30), colorTestANSI(1, 128, 0, 0, 1),
			NewColor(10, 20, 30),
		},
		{
			"ansi base is returned unchanged",
			colorTestANSI(1, 10, 20, 30, 1), Color{R: 0, G: 100, B: 0, A: 0.5},
			colorTestANSI(1, 10, 20, 30, 1),
		},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.base.Tint(test.tint), test.want)
	}
}

func TestColorAdd(t *testing.T) {
	tests := []struct {
		name  string
		left  Color
		right Color
		want  Color
	}{
		{
			"opaque rhs replaces",
			NewColor(1, 2, 3), NewColor(20, 30, 40),
			NewColor(20, 30, 40),
		},
		{
			"alpha biases blend toward rhs",
			NewColor(50, 100, 200), Color{R: 10, G: 20, B: 30, A: 0.9},
			NewColor(14, 28, 47),
		},
		{
			"automatic on light background",
			NewColor(200, 200, 200), Automatic(),
			Black,
		},
		{
			"automatic on dark background",
			NewColor(20, 20, 20), Automatic(),
			White,
		},
		{
			"automatic with alpha",
			NewColor(200, 200, 200), Automatic(50),
			NewColor(100, 100, 100),
		},
		{
			"transparent rhs keeps lhs unchanged",
			Color{R: 50, G: 100, B: 200, A: 0.5}, Color{R: 10, G: 20, B: 30, A: 0},
			Color{R: 50, G: 100, B: 200, A: 0.5},
		},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.left.Add(test.right), test.want)
	}
}

func TestColorDarkenLighten(t *testing.T) {
	base := NewColor(200, 210, 220)
	tests := []struct {
		name string
		got  Color
		want Color
	}{
		{"darken 1", base.Darken(1), NewColor(0, 0, 0)},
		{"darken -1", base.Darken(-1), NewColor(255, 255, 255)},
		{"darken 0.1", base.Darken(0.1), NewColor(172, 182, 192)},
		{"darken 0.5", base.Darken(0.5), NewColor(71, 80, 88)},
		{"darken 0", base.Darken(0), base},
		{"lighten 1", base.Lighten(1), NewColor(255, 255, 255)},
		{"lighten -1", base.Lighten(-1), NewColor(0, 0, 0)},
		{"lighten 0.1", base.Lighten(0.1), NewColor(228, 238, 248)},
		{
			"darken preserves alpha",
			Color{R: 200, G: 210, B: 220, A: 0.5}.Darken(0.1),
			Color{R: 172, G: 182, B: 192, A: 0.5},
		},
		{
			"darken overrides alpha",
			Color{R: 200, G: 210, B: 220, A: 0.5}.Darken(0.1, 0.3),
			Color{R: 172, G: 182, B: 192, A: 0.3},
		},
		{
			"lighten overrides alpha",
			Color{R: 200, G: 210, B: 220, A: 0.5}.Lighten(0.1, 0.3),
			Color{R: 228, G: 238, B: 248, A: 0.3},
		},
		{"darken clamps to black", Color{R: 10, G: 20, B: 30, A: 0.5}.Darken(2), Color{R: 0, G: 0, B: 0, A: 0.5}},
		{"lighten clamps to white", Color{R: 10, G: 20, B: 30, A: 0.5}.Lighten(2), Color{R: 255, G: 255, B: 255, A: 0.5}},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.got, test.want)
	}
}

func TestColorGetContrastText(t *testing.T) {
	tests := []struct {
		name  string
		color Color
		alpha []float64
		want  Color
	}{
		{"light color", NewColor(200, 200, 200), nil, Color{R: 0, G: 0, B: 0, A: 0.95}},
		{"dark color", NewColor(20, 20, 20), nil, Color{R: 255, G: 255, B: 255, A: 0.95}},
		{"custom alpha light", NewColor(200, 200, 200), []float64{0.5}, Color{R: 0, G: 0, B: 0, A: 0.5}},
		{"custom alpha dark", NewColor(20, 20, 20), []float64{0.5}, Color{R: 255, G: 255, B: 255, A: 0.5}},
		{"red uses white", NewColor(255, 0, 0), nil, Color{R: 255, G: 255, B: 255, A: 0.95}},
		{"green uses black", NewColor(0, 255, 0), nil, Color{R: 0, G: 0, B: 0, A: 0.95}},
		{"127 is dark", NewColor(127, 127, 127), nil, Color{R: 255, G: 255, B: 255, A: 0.95}},
		{"128 is light", NewColor(128, 128, 128), nil, Color{R: 0, G: 0, B: 0, A: 0.95}},
		{"alpha 0", NewColor(200, 200, 200), []float64{0}, Color{R: 0, G: 0, B: 0, A: 0}},
	}
	for _, test := range tests {
		colorTestWant(t, test.name, test.color.GetContrastText(test.alpha...), test.want)
	}
}

// ---------------------------------------------------------------------------
// CIE-L*ab conversions
// ---------------------------------------------------------------------------

func TestRGBToLab(t *testing.T) {
	// Computed with http://www.easyrgb.com/en/convert.php.
	data := []struct {
		r, g, b  int
		l, a, bb float64
	}{
		{10, 23, 73, 10.245, 15.913, -32.672},
		{200, 34, 123, 45.438, 67.750, -8.008},
		{0, 0, 0, 0, 0, 0},
		{255, 255, 255, 100, 0, 0},
	}
	for _, d := range data {
		lab := RGBToLab(NewColor(d.r, d.g, d.b))
		context := fmt.Sprintf("RGBToLab(%d, %d, %d)", d.r, d.g, d.b)
		colorTestWantFloat(t, context+" L", lab.L, d.l, 0.1)
		colorTestWantFloat(t, context+" a", lab.A, d.a, 0.1)
		colorTestWantFloat(t, context+" b", lab.B, d.bb, 0.1)
	}

	// Exact values computed by Python textual.
	exact := RGBToLab(NewColor(10, 23, 73))
	colorTestWantFloat(t, "exact L", exact.L, 10.246578014821285, 1e-12)
	colorTestWantFloat(t, "exact a", exact.A, 15.917654621649055, 1e-12)
	colorTestWantFloat(t, "exact b", exact.B, -32.674571121859195, 1e-12)

	whiteLab := RGBToLab(White)
	colorTestWantFloat(t, "white L", whiteLab.L, 100, 1e-12)
	colorTestWantFloat(t, "white a", whiteLab.A, 0.00526049995830391, 1e-12)
	colorTestWantFloat(t, "white b", whiteLab.B, -0.010408184525267927, 1e-12)

	blackLab := RGBToLab(Black)
	colorTestWantFloat(t, "black L", blackLab.L, 0, 1e-12)
	colorTestWantFloat(t, "black a", blackLab.A, 0, 1e-12)
	colorTestWantFloat(t, "black b", blackLab.B, 0, 1e-12)
}

func TestLabToRGB(t *testing.T) {
	data := []struct {
		r, g, b  int
		l, a, bb float64
	}{
		{10, 23, 73, 10.245, 15.913, -32.672},
		{200, 34, 123, 45.438, 67.750, -8.008},
		{0, 0, 0, 0, 0, 0},
		{255, 255, 255, 100, 0, 0},
	}
	for _, d := range data {
		got := LabToRGB(Lab{L: d.l, A: d.a, B: d.bb})
		context := fmt.Sprintf("LabToRGB(%v, %v, %v)", d.l, d.a, d.bb)
		colorTestWantFloat(t, context+" r", float64(got.R), float64(d.r), 1)
		colorTestWantFloat(t, context+" g", float64(got.G), float64(d.g), 1)
		colorTestWantFloat(t, context+" b", float64(got.B), float64(d.b), 1)
		if got.A != 1.0 {
			t.Errorf("%s alpha = %v, want 1", context, got.A)
		}
	}

	colorTestWant(t, "lab to rgb exact", LabToRGB(Lab{L: 10.245, A: 15.913, B: -32.672}), NewColor(9, 22, 72))
	colorTestWant(t, "lab black", LabToRGB(Lab{}), NewColor(0, 0, 0))
	colorTestWant(t, "lab white", LabToRGB(Lab{L: 100}), NewColor(255, 255, 254))
	colorTestWant(t, "lab with alpha", LabToRGB(Lab{}, 0.4), Color{R: 0, G: 0, B: 0, A: 0.4})
	colorTestWant(t, "lab roundtrip white", LabToRGB(RGBToLab(White)), NewColor(255, 255, 255))
}

func TestRGBLabRoundTrip(t *testing.T) {
	for r := 0; r <= 255; r += 32 {
		for g := 0; g <= 255; g += 32 {
			for b := 0; b <= 255; b += 32 {
				original := NewColor(r, g, b)
				roundTripped := LabToRGB(RGBToLab(original))
				if absInt(roundTripped.R-r) > 1 || absInt(roundTripped.G-g) > 1 || absInt(roundTripped.B-b) > 1 {
					t.Fatalf("round trip of (%d, %d, %d) gave (%d, %d, %d)", r, g, b, roundTripped.R, roundTripped.G, roundTripped.B)
				}
			}
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// ---------------------------------------------------------------------------
// Rich interoperability
// ---------------------------------------------------------------------------

func TestColorRichColor(t *testing.T) {
	tests := []struct {
		name string
		in   Color
		want *RichColor
	}{
		{
			"truecolor",
			NewColor(10, 20, 30),
			&RichColor{Name: "#0a141e", Type: RichColorTypeTrueColor, Triplet: &RichColorTriplet{Red: 10, Green: 20, Blue: 30}},
		},
		{
			"truecolor ignores alpha",
			Color{R: 10, G: 20, B: 30, A: 0.25},
			&RichColor{Name: "#0a141e", Type: RichColorTypeTrueColor, Triplet: &RichColorTriplet{Red: 10, Green: 20, Blue: 30}},
		},
		{
			"truecolor not clamped",
			Color{R: 300, G: 0, B: 0, A: 1},
			&RichColor{Name: "#12c0000", Type: RichColorTypeTrueColor, Triplet: &RichColorTriplet{Red: 300, Green: 0, Blue: 0}},
		},
		{
			"ansi standard",
			colorTestANSI(1, 0, 0, 0, 1),
			&RichColor{Name: "color(1)", Type: RichColorTypeStandard, Number: colorTestIntPtr(1)},
		},
		{
			"ansi eight bit",
			colorTestANSI(100, 0, 0, 0, 1),
			&RichColor{Name: "color(100)", Type: RichColorTypeEightBit, Number: colorTestIntPtr(100)},
		},
		{
			"ansi default",
			colorTestANSI(-1, 0, 0, 0, 1),
			&RichColor{Name: "default", Type: RichColorTypeDefault},
		},
	}
	for _, test := range tests {
		colorTestWantRich(t, test.name, test.in.RichColor(), test.want)
	}
}

func TestFromRichColor(t *testing.T) {
	customTheme := NewRichTerminalTheme(
		RichColorTriplet{Red: 1, Green: 2, Blue: 3},
		RichColorTriplet{Red: 4, Green: 5, Blue: 6},
		[]RichColorTriplet{
			{10, 11, 12}, {20, 21, 22}, {30, 31, 32}, {40, 41, 42},
			{50, 51, 52}, {60, 61, 62}, {70, 71, 72}, {80, 81, 82},
		},
		nil, // bright colors repeat normal
	)

	tests := []struct {
		name string
		in   *RichColor
		opts []FromRichColorOption
		want Color
	}{
		{"nil", nil, nil, Transparent},
		{
			"truecolor",
			RichColorFromRGB(10, 20, 30),
			nil,
			NewColor(10, 20, 30),
		},
		{
			"truecolor components truncated",
			RichColorFromRGB(10.9, 20.1, 30.5),
			nil,
			NewColor(10, 20, 30),
		},
		{
			"truecolor with ansi false",
			RichColorFromRGB(10, 20, 30),
			[]FromRichColorOption{WithRichANSI(false)},
			NewColor(10, 20, 30),
		},
		{
			"standard ansi preserved",
			RichColorFromANSI(1),
			nil,
			colorTestANSI(1, 0, 0, 0, 1),
		},
		{
			"bright ansi preserved",
			RichColorFromANSI(9),
			nil,
			colorTestANSI(9, 0, 0, 0, 1),
		},
		{
			"eight bit converts to rgb",
			RichColorFromANSI(100),
			nil,
			NewColor(135, 135, 0),
		},
		{
			"eight bit converts to rgb with ansi false",
			RichColorFromANSI(100),
			[]FromRichColorOption{WithRichANSI(false)},
			NewColor(135, 135, 0),
		},
		{
			"standard ansi false uses default theme and keeps ansi index",
			RichColorFromANSI(1),
			[]FromRichColorOption{WithRichANSI(false)},
			colorTestANSI(1, 128, 0, 0, 1),
		},
		{
			"bright red ansi false",
			RichColorFromANSI(9),
			[]FromRichColorOption{WithRichANSI(false)},
			colorTestANSI(9, 255, 0, 0, 1),
		},
		{
			"default color",
			RichDefaultColor(),
			nil,
			colorTestANSI(-1, 0, 0, 0, 1),
		},
		{
			"default color as rgb foreground",
			RichDefaultColor(),
			[]FromRichColorOption{WithRichANSI(false)},
			NewColor(0, 0, 0),
		},
		{
			"default color as rgb background",
			RichDefaultColor(),
			[]FromRichColorOption{WithRichANSI(false), WithRichForeground(false)},
			NewColor(255, 255, 255),
		},
		{
			"windows color",
			&RichColor{Name: "win", Type: RichColorTypeWindows, Number: colorTestIntPtr(1)},
			nil,
			colorTestANSI(1, 197, 15, 31, 1),
		},
		{
			"custom theme foreground",
			RichDefaultColor(),
			[]FromRichColorOption{WithRichANSI(false), WithRichTheme(customTheme)},
			NewColor(4, 5, 6),
		},
		{
			"custom theme background",
			RichDefaultColor(),
			[]FromRichColorOption{WithRichANSI(false), WithRichForeground(false), WithRichTheme(customTheme)},
			NewColor(1, 2, 3),
		},
		{
			"custom theme ansi color",
			RichColorFromANSI(1),
			[]FromRichColorOption{WithRichANSI(false), WithRichTheme(customTheme)},
			colorTestANSI(1, 20, 21, 22, 1),
		},
		{
			"custom theme repeated bright color",
			RichColorFromANSI(9),
			[]FromRichColorOption{WithRichANSI(false), WithRichTheme(customTheme)},
			colorTestANSI(9, 20, 21, 22, 1),
		},
		{
			"explicit default theme",
			RichColorFromANSI(2),
			[]FromRichColorOption{WithRichANSI(false), WithRichTheme(RichDefaultTerminalTheme)},
			colorTestANSI(2, 0, 128, 0, 1),
		},
	}
	for _, test := range tests {
		got := FromRichColor(test.in, test.opts...)
		colorTestWant(t, test.name, got, test.want)
	}

	// Round trip via RichColor and back.
	for _, original := range []Color{NewColor(10, 20, 30), NewColor(255, 255, 255), NewColor(0, 0, 0)} {
		back := FromRichColor(original.RichColor())
		colorTestWant(t, fmt.Sprintf("round trip %+v", original), back, original)
	}
}

func TestRichColorTypes(t *testing.T) {
	typeTests := []struct {
		value RichColorType
		want  string
	}{
		{RichColorTypeDefault, "ColorType.DEFAULT"},
		{RichColorTypeStandard, "ColorType.STANDARD"},
		{RichColorTypeEightBit, "ColorType.EIGHT_BIT"},
		{RichColorTypeTrueColor, "ColorType.TRUECOLOR"},
		{RichColorTypeWindows, "ColorType.WINDOWS"},
		{RichColorType(9), "ColorType(9)"},
	}
	for _, test := range typeTests {
		if got := test.value.String(); got != test.want {
			t.Errorf("%d.String() = %q, want %q", int(test.value), got, test.want)
		}
	}

	systemTests := []struct {
		colorType     RichColorType
		wantSystem    RichColorType
		systemDefined bool
		isDefault     bool
	}{
		{RichColorTypeDefault, RichColorTypeStandard, true, true},
		{RichColorTypeStandard, RichColorTypeStandard, true, false},
		{RichColorTypeEightBit, RichColorTypeEightBit, false, false},
		{RichColorTypeTrueColor, RichColorTypeTrueColor, false, false},
		{RichColorTypeWindows, RichColorTypeWindows, true, false},
	}
	for _, test := range systemTests {
		color := &RichColor{Type: test.colorType}
		if got := color.System(); got != test.wantSystem {
			t.Errorf("type %v: System() = %v, want %v", test.colorType, got, test.wantSystem)
		}
		if got := color.IsSystemDefined(); got != test.systemDefined {
			t.Errorf("type %v: IsSystemDefined() = %v, want %v", test.colorType, got, test.systemDefined)
		}
		if got := color.IsDefault(); got != test.isDefault {
			t.Errorf("type %v: IsDefault() = %v, want %v", test.colorType, got, test.isDefault)
		}
	}

	colorTestWantRich(t, "from ansi 0", RichColorFromANSI(0), &RichColor{Name: "color(0)", Type: RichColorTypeStandard, Number: colorTestIntPtr(0)})
	colorTestWantRich(t, "from ansi 15", RichColorFromANSI(15), &RichColor{Name: "color(15)", Type: RichColorTypeStandard, Number: colorTestIntPtr(15)})
	colorTestWantRich(t, "from ansi 16", RichColorFromANSI(16), &RichColor{Name: "color(16)", Type: RichColorTypeEightBit, Number: colorTestIntPtr(16)})
	colorTestWantRich(t, "from ansi 255", RichColorFromANSI(255), &RichColor{Name: "color(255)", Type: RichColorTypeEightBit, Number: colorTestIntPtr(255)})
	colorTestWantRich(t, "from triplet", RichColorFromTriplet(RichColorTriplet{Red: 10, Green: 20, Blue: 30}), &RichColor{Name: "#0a141e", Type: RichColorTypeTrueColor, Triplet: &RichColorTriplet{Red: 10, Green: 20, Blue: 30}})
	colorTestWantRich(t, "from rgb", RichColorFromRGB(10, 20, 30), RichColorFromTriplet(RichColorTriplet{Red: 10, Green: 20, Blue: 30}))
	colorTestWantRich(t, "default", RichDefaultColor(), &RichColor{Name: "default", Type: RichColorTypeDefault})

	getTruecolorTests := []struct {
		name       string
		color      *RichColor
		theme      *RichTerminalTheme
		foreground bool
		want       RichColorTriplet
	}{
		{"truecolor", RichColorFromTriplet(RichColorTriplet{1, 2, 3}), nil, true, RichColorTriplet{1, 2, 3}},
		{"eight bit 16", RichColorFromANSI(16), nil, true, RichColorTriplet{0, 0, 0}},
		{"eight bit 100", RichColorFromANSI(100), nil, true, RichColorTriplet{135, 135, 0}},
		{"eight bit 200", RichColorFromANSI(200), nil, true, RichColorTriplet{255, 0, 215}},
		{"eight bit 255", RichColorFromANSI(255), nil, true, RichColorTriplet{238, 238, 238}},
		{"standard 0", RichColorFromANSI(0), nil, true, RichColorTriplet{0, 0, 0}},
		{"standard 1", RichColorFromANSI(1), nil, true, RichColorTriplet{128, 0, 0}},
		{"standard 7", RichColorFromANSI(7), nil, true, RichColorTriplet{192, 192, 192}},
		{"standard 8", RichColorFromANSI(8), nil, true, RichColorTriplet{128, 128, 128}},
		{"standard 9", RichColorFromANSI(9), nil, true, RichColorTriplet{255, 0, 0}},
		{"standard 15", RichColorFromANSI(15), nil, true, RichColorTriplet{255, 255, 255}},
		{"windows 0", &RichColor{Type: RichColorTypeWindows, Number: colorTestIntPtr(0)}, nil, true, RichColorTriplet{12, 12, 12}},
		{"windows 1", &RichColor{Type: RichColorTypeWindows, Number: colorTestIntPtr(1)}, nil, true, RichColorTriplet{197, 15, 31}},
		{"windows 15", &RichColor{Type: RichColorTypeWindows, Number: colorTestIntPtr(15)}, nil, true, RichColorTriplet{242, 242, 242}},
		{"default foreground", RichDefaultColor(), nil, true, RichColorTriplet{0, 0, 0}},
		{"default background", RichDefaultColor(), nil, false, RichColorTriplet{255, 255, 255}},
		{
			"custom theme foreground",
			RichDefaultColor(),
			NewRichTerminalTheme(
				RichColorTriplet{1, 2, 3},
				RichColorTriplet{4, 5, 6},
				[]RichColorTriplet{{7, 8, 9}},
				nil,
			),
			true,
			RichColorTriplet{4, 5, 6},
		},
		{
			"custom theme background",
			RichDefaultColor(),
			NewRichTerminalTheme(
				RichColorTriplet{1, 2, 3},
				RichColorTriplet{4, 5, 6},
				[]RichColorTriplet{{7, 8, 9}},
				nil,
			),
			false,
			RichColorTriplet{1, 2, 3},
		},
	}
	for _, test := range getTruecolorTests {
		if got := test.color.GetTruecolor(test.theme, test.foreground); got != test.want {
			t.Errorf("%s: GetTruecolor() = %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestRichColorTriplet(t *testing.T) {
	triplet := RichColorTriplet{Red: 10, Green: 20, Blue: 30}
	if got := triplet.Hex(); got != "#0a141e" {
		t.Errorf("Hex() = %q, want #0a141e", got)
	}
	if got := triplet.RGB(); got != "rgb(10,20,30)" {
		t.Errorf("RGB() = %q, want rgb(10,20,30)", got)
	}
	r, g, b := triplet.Normalized()
	if r != 10.0/255.0 || g != 20.0/255.0 || b != 30.0/255.0 {
		t.Errorf("Normalized() = (%v, %v, %v)", r, g, b)
	}
	zero := RichColorTriplet{}
	if zero.Hex() != "#000000" || zero.RGB() != "rgb(0,0,0)" {
		t.Errorf("zero triplet Hex/RGB = %q, %q", zero.Hex(), zero.RGB())
	}
}

func TestRichTerminalTheme(t *testing.T) {
	theme := RichDefaultTerminalTheme
	if theme.BackgroundColor != (RichColorTriplet{255, 255, 255}) {
		t.Errorf("default background = %+v", theme.BackgroundColor)
	}
	if theme.ForegroundColor != (RichColorTriplet{0, 0, 0}) {
		t.Errorf("default foreground = %+v", theme.ForegroundColor)
	}
	wantANSI := [16]RichColorTriplet{
		{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0},
		{0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
		{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
		{0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	}
	if theme.ANSIColors != wantANSI {
		t.Errorf("default ansi colors = %+v", theme.ANSIColors)
	}

	normal := []RichColorTriplet{{1, 1, 1}, {2, 2, 2}, {3, 3, 3}, {4, 4, 4}, {5, 5, 5}, {6, 6, 6}, {7, 7, 7}, {8, 8, 8}}
	repeat := NewRichTerminalTheme(RichColorTriplet{9, 9, 9}, RichColorTriplet{10, 10, 10}, normal, nil)
	if repeat.ANSIColors[0] != normal[0] || repeat.ANSIColors[7] != normal[7] || repeat.ANSIColors[8] != normal[0] || repeat.ANSIColors[15] != normal[7] {
		t.Errorf("bright colors should repeat normal: %+v", repeat.ANSIColors)
	}
	if repeat.BackgroundColor != (RichColorTriplet{9, 9, 9}) || repeat.ForegroundColor != (RichColorTriplet{10, 10, 10}) {
		t.Errorf("theme colors = %+v / %+v", repeat.BackgroundColor, repeat.ForegroundColor)
	}
}

// ---------------------------------------------------------------------------
// Gradient
// ---------------------------------------------------------------------------

func TestGradientErrors(t *testing.T) {
	red := colorTestParse(t, "red")
	blue := colorTestParse(t, "blue")

	tests := []struct {
		name    string
		stops   []GradientStop
		wantErr error
	}{
		{"no stops", nil, ErrGradientTooFewStops},
		{"one stop", []GradientStop{{0, red}}, ErrGradientTooFewStops},
		{"first stop not zero", []GradientStop{{0.1, red}, {1, blue}}, ErrGradientFirstStop},
		{"last stop not one", []GradientStop{{0, red}, {0.8, blue}}, ErrGradientLastStop},
		{"unsorted first stop not zero", []GradientStop{{0.5, red}, {0.4, blue}, {0.9, red}}, ErrGradientFirstStop},
		{"unsorted last stop not one", []GradientStop{{0.5, red}, {0, blue}, {0.8, red}}, ErrGradientLastStop},
	}
	for _, test := range tests {
		gradient, err := NewGradient(test.stops)
		if gradient != nil {
			t.Errorf("%s: expected nil gradient", test.name)
		}
		if !errors.Is(err, test.wantErr) {
			t.Errorf("%s: error = %v, want %v", test.name, err, test.wantErr)
		}
		if err != nil && err.Error() != test.wantErr.Error() {
			t.Errorf("%s: error text = %q, want %q", test.name, err.Error(), test.wantErr.Error())
		}
	}

	// Error message text must match Python's ValueError messages.
	wantMessages := map[string]string{
		"no stops":            "At least 2 stops required.",
		"first stop not zero": "First stop must be 0.",
		"last stop not one":   "Last stop must be 1.",
	}
	for name, want := range wantMessages {
		for _, test := range tests {
			if test.name != name {
				continue
			}
			if _, err := NewGradient(test.stops); err == nil || err.Error() != want {
				t.Errorf("%s: message = %q, want %q", name, err, want)
			}
		}
	}
}

func TestGradientColors(t *testing.T) {
	gradient, err := NewGradient([]GradientStop{
		{Position: 0, Color: NewColor(255, 0, 0)},
		{Position: 0.5, Color: colorTestParse(t, "blue")},
		{Position: 1, Color: NewColor(0, 255, 0)},
	}, WithGradientQuality(11))
	if err != nil {
		t.Fatalf("NewGradient returned an error: %v", err)
	}
	want := []Color{
		NewColor(255, 0, 0),
		NewColor(204, 0, 51),
		NewColor(153, 0, 102),
		NewColor(102, 0, 153),
		NewColor(51, 0, 204),
		NewColor(0, 0, 255),
		NewColor(0, 50, 204),
		NewColor(0, 101, 153),
		NewColor(0, 153, 101),
		NewColor(0, 204, 51),
		NewColor(0, 255, 0),
	}
	got := gradient.Colors()
	if len(got) != len(want) {
		t.Fatalf("len(Colors()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		colorTestWant(t, fmt.Sprintf("Colors()[%d]", i), got[i], want[i])
	}

	// The returned slice is a copy and cannot corrupt the cached colors.
	got[0] = Color{}
	again := gradient.Colors()
	colorTestWant(t, "Colors() after mutation", again[0], want[0])
}

func TestGradientGetColor(t *testing.T) {
	gradient, err := NewGradient([]GradientStop{
		{Position: 0, Color: NewColor(255, 0, 0)},
		{Position: 0.5, Color: colorTestParse(t, "blue")},
		{Position: 1, Color: NewColor(0, 255, 0)},
	}, WithGradientQuality(11))
	if err != nil {
		t.Fatalf("NewGradient returned an error: %v", err)
	}
	tests := []struct {
		position float64
		want     Color
	}{
		{-1, NewColor(255, 0, 0)},
		{0, NewColor(255, 0, 0)},
		{1, NewColor(0, 255, 0)},
		{1.2, NewColor(0, 255, 0)},
		{0.5, NewColor(0, 0, 255)},
		{0.7, NewColor(0, 101, 153)},
	}
	for _, test := range tests {
		colorTestWant(t, fmt.Sprintf("GetColor(%v)", test.position), gradient.GetColor(test.position), test.want)
	}

	// GetRichColor mirrors GetColor(...).RichColor().
	colorTestWantRich(t, "GetRichColor(0)", gradient.GetRichColor(0), NewColor(255, 0, 0).RichColor())
	colorTestWantRich(t, "GetRichColor(1)", gradient.GetRichColor(1), NewColor(0, 255, 0).RichColor())
	colorTestWantRich(t, "GetRichColor(0.7)", gradient.GetRichColor(0.7), NewColor(0, 101, 153).RichColor())
}

func TestGradientFromColors(t *testing.T) {
	gradient, err := GradientFromColors([]Color{colorTestParse(t, "red"), colorTestParse(t, "blue")}, WithGradientQuality(5))
	if err != nil {
		t.Fatalf("GradientFromColors returned an error: %v", err)
	}
	want := []Color{
		NewColor(255, 0, 0),
		NewColor(191, 0, 63),
		NewColor(127, 0, 127),
		NewColor(63, 0, 191),
		NewColor(0, 0, 255),
	}
	got := gradient.Colors()
	if len(got) != len(want) {
		t.Fatalf("len(Colors()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		colorTestWant(t, fmt.Sprintf("Colors()[%d]", i), got[i], want[i])
	}
	colorTestWant(t, "GetColor(0.7)", gradient.GetColor(0.7), NewColor(75, 0, 178))
	colorTestWant(t, "GetColor(0)", gradient.GetColor(0), NewColor(255, 0, 0))
	colorTestWant(t, "GetColor(1)", gradient.GetColor(1), NewColor(0, 0, 255))

	three, err := GradientFromColors([]Color{NewColor(1, 2, 3), NewColor(4, 5, 6), NewColor(7, 8, 9)}, WithGradientQuality(3))
	if err != nil {
		t.Fatalf("GradientFromColors (3 colors) returned an error: %v", err)
	}
	wantThree := []Color{NewColor(1, 2, 3), NewColor(4, 5, 6), NewColor(7, 8, 9)}
	for i, color := range three.Colors() {
		colorTestWant(t, fmt.Sprintf("three colors[%d]", i), color, wantThree[i])
	}

	// Fewer than two colors is an error.
	if _, err := GradientFromColors(nil); !errors.Is(err, ErrGradientTooFewColors) {
		t.Errorf("GradientFromColors(nil) error = %v", err)
	}
	if _, err := GradientFromColors([]Color{NewColor(200, 0, 0)}); !errors.Is(err, ErrGradientTooFewColors) {
		t.Errorf("GradientFromColors(one) error = %v", err)
	}
	if err := ErrGradientTooFewColors; err.Error() != "Two or more colors required." {
		t.Errorf("ErrGradientTooFewColors = %q", err.Error())
	}
}

func TestGradientFromStrings(t *testing.T) {
	gradient, err := GradientFromStrings([]string{"red", "blue"}, WithGradientQuality(5))
	if err != nil {
		t.Fatalf("GradientFromStrings returned an error: %v", err)
	}
	colorTestWant(t, "first", gradient.GetColor(0), NewColor(255, 0, 0))
	colorTestWant(t, "last", gradient.GetColor(1), NewColor(0, 0, 255))
	colorTestWant(t, "0.7", gradient.GetColor(0.7), NewColor(75, 0, 178))

	// Hex and rgb() strings work too.
	parsed, err := GradientFromStrings([]string{"#ff0000", "rgb(0,0,255)"}, WithGradientQuality(3))
	if err != nil {
		t.Fatalf("GradientFromStrings hex/rgb returned an error: %v", err)
	}
	colorTestWant(t, "hex first", parsed.GetColor(0), NewColor(255, 0, 0))
	colorTestWant(t, "hex last", parsed.GetColor(1), NewColor(0, 0, 255))

	// Invalid colors surface the parse error.
	if _, err := GradientFromStrings([]string{"red", "notacolor"}); err == nil {
		t.Error("GradientFromStrings with invalid color should fail")
	} else {
		var parseErr *ColorParseError
		if !errors.As(err, &parseErr) {
			t.Errorf("GradientFromStrings error type = %T, want *ColorParseError", err)
		}
	}
	if _, err := GradientFromStrings([]string{"red"}); !errors.Is(err, ErrGradientTooFewColors) {
		t.Errorf("GradientFromStrings(one) error = %v", err)
	}
	if _, err := GradientFromStrings(nil); !errors.Is(err, ErrGradientTooFewColors) {
		t.Errorf("GradientFromStrings(nil) error = %v", err)
	}
}

func TestParseGradientStop(t *testing.T) {
	stop, err := ParseGradientStop(0.25, "blue")
	if err != nil {
		t.Fatalf("ParseGradientStop returned an error: %v", err)
	}
	if stop.Position != 0.25 {
		t.Errorf("Position = %v, want 0.25", stop.Position)
	}
	colorTestWant(t, "ParseGradientStop color", stop.Color, NewColor(0, 0, 255))

	if _, err := ParseGradientStop(0.5, "notacolor"); err == nil {
		t.Error("ParseGradientStop with invalid color should fail")
	} else {
		var parseErr *ColorParseError
		if !errors.As(err, &parseErr) {
			t.Errorf("ParseGradientStop error type = %T, want *ColorParseError", err)
		}
	}
}

func TestGradientQualityAndOrdering(t *testing.T) {
	// Default quality is 50.
	defaultQuality, err := NewGradient([]GradientStop{
		{Position: 0, Color: NewColor(255, 0, 0)},
		{Position: 1, Color: NewColor(0, 0, 255)},
	})
	if err != nil {
		t.Fatalf("NewGradient returned an error: %v", err)
	}
	if got := len(defaultQuality.Colors()); got != 50 {
		t.Errorf("default quality produced %d colors, want 50", got)
	}
	colorTestWant(t, "default first", defaultQuality.Colors()[0], NewColor(255, 0, 0))
	colorTestWant(t, "default last", defaultQuality.Colors()[49], NewColor(0, 0, 255))

	// Quality 2 and 3.
	quality2, err := NewGradient([]GradientStop{
		{Position: 0, Color: NewColor(255, 0, 0)},
		{Position: 1, Color: NewColor(0, 0, 255)},
	}, WithGradientQuality(2))
	if err != nil {
		t.Fatalf("NewGradient quality 2 returned an error: %v", err)
	}
	two := quality2.Colors()
	if len(two) != 2 || two[0] != NewColor(255, 0, 0) || two[1] != NewColor(0, 0, 255) {
		t.Errorf("quality 2 colors = %+v", two)
	}

	quality3, err := NewGradient([]GradientStop{
		{Position: 0, Color: NewColor(255, 0, 0)},
		{Position: 1, Color: NewColor(0, 0, 255)},
	}, WithGradientQuality(3))
	if err != nil {
		t.Fatalf("NewGradient quality 3 returned an error: %v", err)
	}
	three := quality3.Colors()
	wantThree := []Color{NewColor(255, 0, 0), NewColor(127, 0, 127), NewColor(0, 0, 255)}
	for i, color := range three {
		colorTestWant(t, fmt.Sprintf("quality 3 colors[%d]", i), color, wantThree[i])
	}

	// Stops are sorted by position.
	unsorted, err := NewGradient([]GradientStop{
		{Position: 0.5, Color: NewColor(1, 2, 3)},
		{Position: 0, Color: NewColor(4, 5, 6)},
		{Position: 1, Color: NewColor(7, 8, 9)},
	}, WithGradientQuality(7))
	if err != nil {
		t.Fatalf("NewGradient unsorted returned an error: %v", err)
	}
	wantUnsorted := []Color{
		NewColor(4, 5, 6),
		NewColor(3, 4, 5),
		NewColor(2, 3, 4),
		NewColor(1, 2, 3),
		NewColor(2, 3, 5),
		NewColor(5, 6, 7),
		NewColor(7, 8, 9),
	}
	gotUnsorted := unsorted.Colors()
	for i := range wantUnsorted {
		colorTestWant(t, fmt.Sprintf("unsorted colors[%d]", i), gotUnsorted[i], wantUnsorted[i])
	}
	getTests := []struct {
		position float64
		want     Color
	}{
		{0, NewColor(4, 5, 6)},
		{0.25, NewColor(2, 3, 4)},
		{0.5, NewColor(1, 2, 3)},
		{0.75, NewColor(3, 4, 6)},
		{1, NewColor(7, 8, 9)},
	}
	for _, test := range getTests {
		colorTestWant(t, fmt.Sprintf("unsorted GetColor(%v)", test.position), unsorted.GetColor(test.position), test.want)
	}

	// The input stop slice is not modified by sorting.
	input := []GradientStop{
		{Position: 0.5, Color: NewColor(1, 2, 3)},
		{Position: 0, Color: NewColor(4, 5, 6)},
		{Position: 1, Color: NewColor(7, 8, 9)},
	}
	if _, err := NewGradient(input); err != nil {
		t.Fatalf("NewGradient returned an error: %v", err)
	}
	if input[0].Position != 0.5 {
		t.Errorf("NewGradient reordered the caller's slice: %+v", input)
	}
}

func TestGradientPanics(t *testing.T) {
	gradientWithQuality := func(quality int) *Gradient {
		gradient, err := NewGradient([]GradientStop{
			{Position: 0, Color: NewColor(255, 0, 0)},
			{Position: 1, Color: NewColor(0, 0, 255)},
		}, WithGradientQuality(quality))
		if err != nil {
			t.Fatalf("NewGradient returned an error: %v", err)
		}
		return gradient
	}

	// Quality 0 produces no colors (Python's range(0) is empty).
	if colors := gradientWithQuality(0).Colors(); len(colors) != 0 {
		t.Errorf("quality 0 produced %d colors, want 0", len(colors))
	}

	for _, quality := range []int{1, -1} {
		quality := quality
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("quality %d: expected panic", quality)
				}
			}()
			gradientWithQuality(quality).Colors()
		}()
	}

	// GetColor beyond the end of an empty gradient panics.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("GetColor on empty gradient: expected panic")
			}
		}()
		gradientWithQuality(0).GetColor(0.5)
	}()
}

// ---------------------------------------------------------------------------
// Numeric helpers
// ---------------------------------------------------------------------------

func TestColorPyFloatStr(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{0, "0.0"},
		{math.Copysign(0, -1), "-0.0"},
		{0.5, "0.5"},
		{0.25, "0.25"},
		{0.058823529411764705, "0.058823529411764705"},
		{1, "1.0"},
		{1.5, "1.5"},
		{100, "100.0"},
		{1e16, "1e+16"},
		{1e15, "1000000000000000.0"},
		{1e-05, "1e-05"},
		{1.5e-05, "1.5e-05"},
		{0.0001, "0.0001"},
		{math.Pi, "3.141592653589793"},
		{33.333, "33.333"},
		{0.705, "0.705"},
		{70.5, "70.5"},
		{123456.789, "123456.789"},
		{-1.5, "-1.5"},
		{-0.5, "-0.5"},
		{math.Inf(1), "inf"},
		{math.Inf(-1), "-inf"},
		{math.NaN(), "nan"},
	}
	for _, test := range tests {
		if got := colorPyFloatStr(test.value); got != test.want {
			t.Errorf("colorPyFloatStr(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestColorPyMod(t *testing.T) {
	tests := []struct {
		x, y float64
		want float64
	}{
		{-90, 360, 270},
		{90, 360, 90},
		{360, 360, 0},
		{-1, 3, 2},
		{1, 3, 1},
		{5, -3, -1},
		{-5, -3, -2},
		{0.5, 1, 0.5},
		{-0.25, 1, 0.75},
		{0.7, 1, 0.7},
		{7.5, 2.5, 0},
	}
	for _, test := range tests {
		if got := colorPyMod(test.x, test.y); got != test.want {
			t.Errorf("colorPyMod(%v, %v) = %v, want %v", test.x, test.y, got, test.want)
		}
	}
	// Zero result takes the sign of the divisor, like Python.
	if got := colorPyMod(math.Copysign(0, -1), 1); got != 0 || math.Signbit(got) {
		t.Errorf("colorPyMod(-0.0, 1) = %v (signbit %v), want +0.0", got, math.Signbit(got))
	}
	if got := colorPyMod(0, -1); got != 0 || !math.Signbit(got) {
		t.Errorf("colorPyMod(0, -1) = %v (signbit %v), want -0.0", got, math.Signbit(got))
	}
}

func TestColorPyRepr(t *testing.T) {
	tests := []struct {
		value string
		want  string
	}{
		{"red", "'red'"},
		{"", "''"},
		{`a'b`, `"a'b"`},
		{`a"b`, `'a"b'`},
		{`a'"b`, `'a\'"b'`},
		{`a\b`, `'a\\b'`},
		{"x\ny\tz", `'x\ny\tz'`},
		{"\r", `'\r'`},
		{"\x00", `'\x00'`},
		{"\x7f", `'\x7f'`},
		{"中", "'中'"},
		{"é", "'é'"},
		{"\u00a0", `'\xa0'`},
		{"\u200b", `'\u200b'`},
		{"\u2028", `'\u2028'`},
		{"\U000e0001", `'\U000e0001'`},
		{"😀", "'😀'"},
	}
	for _, test := range tests {
		if got := colorPyRepr(test.value); got != test.want {
			t.Errorf("colorPyRepr(%q) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestColorClampHelpers(t *testing.T) {
	intTests := []struct {
		value, minimum, maximum, want int
	}{
		{5, 0, 10, 5},
		{-3, 0, 10, 0},
		{20, 0, 10, 10},
		{0, 0, 255, 0},
		{255, 0, 255, 255},
		{300, 0, 255, 255},
		// Reversed bounds are handled like Python's clamp.
		{5, 10, 0, 5},
		{-3, 10, 0, 0},
		{20, 10, 0, 10},
	}
	for _, test := range intTests {
		if got := colorClampInt(test.value, test.minimum, test.maximum); got != test.want {
			t.Errorf("colorClampInt(%d, %d, %d) = %d, want %d", test.value, test.minimum, test.maximum, got, test.want)
		}
	}

	floatTests := []struct {
		value, minimum, maximum, want float64
	}{
		{0.5, 0, 1, 0.5},
		{-1, 0, 1, 0},
		{2, 0, 1, 1},
		{0.5, 1, 0, 0.5},
		{2, 1, 0, 1},
		{-1, 1, 0, 0},
	}
	for _, test := range floatTests {
		if got := colorClampFloat(test.value, test.minimum, test.maximum); got != test.want {
			t.Errorf("colorClampFloat(%v, %v, %v) = %v, want %v", test.value, test.minimum, test.maximum, got, test.want)
		}
	}
	if got := colorClampFloat(math.NaN(), 0, 1); !math.IsNaN(got) {
		t.Errorf("colorClampFloat(NaN) = %v, want NaN", got)
	}
}

func TestColorParseNumericHelpers(t *testing.T) {
	floatTests := []struct {
		text string
		want float64
	}{
		{"12", 12},
		{" -1.5 ", -1.5},
		{"1.", 1},
		{"0.5", 0.5},
		{"0", 0},
		{"-0", 0},
		{strings.Repeat("9", 400), math.Inf(1)},
		{"-" + strings.Repeat("9", 400), math.Inf(-1)},
	}
	for _, test := range floatTests {
		if got := colorParseFloat(test.text); got != test.want {
			t.Errorf("colorParseFloat(%q) = %v, want %v", test.text, got, test.want)
		}
	}

	percentTests := []struct {
		text string
		want float64
	}{
		{"25%", 0.25},
		{" 25% ", 0.25},
		{"200%", 1},
		{"-50%", 0},
		{"0%", 0},
		{"100%", 1},
		{"25.%", 0.25},
		{"0.5", 0.5},
	}
	for _, test := range percentTests {
		if got := colorPercentageStringToFloat(test.text); got != test.want {
			t.Errorf("colorPercentageStringToFloat(%q) = %v, want %v", test.text, got, test.want)
		}
	}

	digitTests := []struct {
		char byte
		want int
	}{
		{'0', 0}, {'1', 1}, {'9', 9}, {'a', 10}, {'b', 11}, {'c', 12}, {'d', 13}, {'e', 14}, {'f', 15},
		{'A', 10}, {'B', 11}, {'C', 12}, {'D', 13}, {'E', 14}, {'F', 15},
	}
	for _, test := range digitTests {
		if got := colorHexDigit(test.char); got != test.want {
			t.Errorf("colorHexDigit(%q) = %d, want %d", test.char, got, test.want)
		}
	}
	if got := colorHexPair("ff"); got != 255 {
		t.Errorf("colorHexPair(\"ff\") = %d, want 255", got)
	}
	if got := colorHexPair("0a"); got != 10 {
		t.Errorf("colorHexPair(\"0a\") = %d, want 10", got)
	}
}

// ---------------------------------------------------------------------------
// difflib-based suggestions
// ---------------------------------------------------------------------------

func TestColorSequenceMatcher(t *testing.T) {
	tests := []struct {
		a, b               string
		ratio, quick, real float64
	}{
		{"abcd", "bcda", 0.75, 1.0, 1.0},
		{"hello", "world", 0.2, 0.4, 1.0},
		{"kitten", "sitting", 0.6153846153846154, 0.6153846153846154, 0.9230769230769231},
		{"abc", "", 0.0, 0.0, 0.0},
		{"", "", 1.0, 1.0, 1.0},
		{"ab", "ab", 1.0, 1.0, 1.0},
		{"a", "a", 1.0, 1.0, 1.0},
		{"aliceblue", "AliceBlue", 0.7777777777777778, 0.7777777777777778, 1.0},
		{"transparent", "transparnt", 0.9523809523809523, 0.9523809523809523, 0.9523809523809523},
	}
	for _, test := range tests {
		matcher := &colorSequenceMatcher{}
		matcher.setSeq2(test.b)
		matcher.setSeq1(test.a)
		context := fmt.Sprintf("SequenceMatcher(%q, %q)", test.a, test.b)
		colorTestWantFloat(t, context+" ratio", matcher.ratio(), test.ratio, 1e-15)
		colorTestWantFloat(t, context+" quick_ratio", matcher.quickRatio(), test.quick, 1e-15)
		colorTestWantFloat(t, context+" real_quick_ratio", matcher.realQuickRatio(), test.real, 1e-15)
		// ratio is cached after getMatchingBlocks.
		colorTestWantFloat(t, context+" cached ratio", matcher.ratio(), test.ratio, 1e-15)
	}

	// Matching blocks for a known pair.
	matcher := &colorSequenceMatcher{}
	matcher.setSeq2("transparnt")
	matcher.setSeq1("transparent")
	blocks := matcher.getMatchingBlocks()
	wantBlocks := [][3]int{{0, 0, 8}, {9, 8, 2}, {11, 10, 0}}
	if len(blocks) != len(wantBlocks) {
		t.Fatalf("blocks = %v, want %v", blocks, wantBlocks)
	}
	for i := range wantBlocks {
		if blocks[i] != wantBlocks[i] {
			t.Errorf("blocks[%d] = %v, want %v", i, blocks[i], wantBlocks[i])
		}
	}

	// autojunk: with a word of >= 200 characters, popular characters are
	// ignored when finding the longest match.
	word := strings.Repeat("a", 250) + "b" + strings.Repeat("a", 10)
	autojunk := &colorSequenceMatcher{}
	autojunk.setSeq2(word)
	autojunk.setSeq1("ababa")
	colorTestWantFloat(t, "autojunk ratio", autojunk.ratio(), 0.022556390977443608, 1e-15)
	colorTestWantFloat(t, "autojunk quick_ratio", autojunk.quickRatio(), 0.03007518796992481, 1e-15)
	colorTestWantFloat(t, "autojunk real_quick_ratio", autojunk.realQuickRatio(), 10.0/266.0, 1e-15)

	// Re-using a matcher with a new first sequence resets its state.
	reused := &colorSequenceMatcher{}
	reused.setSeq2("red")
	reused.setSeq1("redd")
	firstRatio := reused.ratio()
	reused.setSeq1("blue")
	secondRatio := reused.ratio()
	if firstRatio != 6.0/7.0 {
		t.Errorf("reused first ratio = %v", firstRatio)
	}
	if secondRatio != 2.0/7.0 {
		t.Errorf("reused second ratio = %v", secondRatio)
	}
}

func TestColorCloseMatches(t *testing.T) {
	// Examples from difflib.get_close_matches' documentation.
	if got := colorGetCloseMatches("appel", []string{"ape", "apple", "peach", "puppy"}, 3, 0.6); len(got) != 2 || got[0] != "apple" || got[1] != "ape" {
		t.Errorf("appel n=3: got %v", got)
	}
	if got := colorGetCloseMatches("appel", []string{"ape", "apple", "peach", "puppy"}, 2, 0.6); len(got) != 2 || got[0] != "apple" || got[1] != "ape" {
		t.Errorf("appel n=2: got %v", got)
	}
	if got := colorGetCloseMatches("appel", []string{"ape", "apple", "peach", "puppy"}, 1, 0.6); len(got) != 1 || got[0] != "apple" {
		t.Errorf("appel n=1: got %v", got)
	}
	if got := colorGetCloseMatches("appel", []string{"ape", "apple", "peach", "puppy"}, 10, 0.6); len(got) != 2 || got[0] != "apple" || got[1] != "ape" {
		t.Errorf("appel n=10: got %v", got)
	}
	if got := colorGetCloseMatches("appel", []string{"ape", "apple", "peach", "puppy"}, 1, 0.8); len(got) != 1 || got[0] != "apple" {
		t.Errorf("appel n=1 cutoff=0.8: got %v", got)
	}
	if got := colorGetCloseMatches("ape", []string{"APE", "ape", "Apple"}, 3, 0.6); len(got) != 1 || got[0] != "ape" {
		t.Errorf("ape: got %v", got)
	}

	// Edge cases.
	if got := colorGetCloseMatches("", []string{"red"}, 1, 0.6); got != nil {
		t.Errorf("empty word: got %v, want nil", got)
	}
	if got := colorGetCloseMatches("red", []string{"red"}, 0, 0.6); got != nil {
		t.Errorf("n=0: got %v, want nil", got)
	}
	if got := colorGetCloseMatches("red", []string{"red"}, -1, 0.6); got != nil {
		t.Errorf("n=-1: got %v, want nil", got)
	}
	if got := colorGetCloseMatches("red", []string{"red"}, 1, 1.0); len(got) != 1 || got[0] != "red" {
		t.Errorf("cutoff=1: got %v", got)
	}
	if got := colorGetCloseMatches("abcd", []string{"wxyz"}, 3, 0.6); len(got) != 0 {
		t.Errorf("no matches: got %v", got)
	}
	if got := colorGetCloseMatches("abcd", []string{"wxyz"}, 3, 0.0); len(got) != 1 || got[0] != "wxyz" {
		t.Errorf("cutoff=0: got %v", got)
	}
	// Ties are resolved by descending candidate name.
	if got := colorGetCloseMatches("bvroy", []string{"brown", "ivory"}, 1, 0.6); len(got) != 1 || got[0] != "ivory" {
		t.Errorf("tie: got %v", got)
	}
	if got := colorGetCloseMatches("bvroy", []string{"ivory", "brown"}, 2, 0.6); len(got) != 2 || got[0] != "ivory" || got[1] != "brown" {
		t.Errorf("tie n=2: got %v", got)
	}
}

func TestColorGetSuggestion(t *testing.T) {
	if got := colorGetSuggestion("redu", colorNameOrder); got != "red" {
		t.Errorf("colorGetSuggestion(redu) = %q, want red", got)
	}
	if got := colorGetSuggestion("transparnt", colorNameOrder); got != "transparent" {
		t.Errorf("colorGetSuggestion(transparnt) = %q, want transparent", got)
	}
	if got := colorGetSuggestion("zzzzzz", colorNameOrder); got != "" {
		t.Errorf("colorGetSuggestion(zzzzzz) = %q, want empty", got)
	}
	if got := colorGetSuggestion("", colorNameOrder); got != "" {
		t.Errorf("colorGetSuggestion(empty) = %q, want empty", got)
	}
	// Suggestions are case-sensitive.
	if got := colorGetSuggestion("Red", colorNameOrder); got != "red" {
		t.Errorf("colorGetSuggestion(Red) = %q, want red", got)
	}
	if got := colorGetSuggestion("RED", colorNameOrder); got != "" {
		t.Errorf("colorGetSuggestion(RED) = %q, want empty", got)
	}
}

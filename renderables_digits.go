package textual

import (
	"slices"
	"strings"
	"unicode/utf8"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// DigitsCharacters are the characters that have a 3x3 unicode representation
// (Python: digits.DIGITS).
const DigitsCharacters = " 0123456789+-^x:ABCDEF$£€()"

// DigitsReplacements maps characters to their rendered replacement before
// lookup (Python: Digits.REPLACEMENTS).
var DigitsReplacements = map[rune]rune{'.': '•'}

// digitsCharactersRunes is DigitsCharacters as runes, for indexed lookup.
var digitsCharactersRunes = []rune(DigitsCharacters)

// Digits3x3 holds the regular 3x3 glyphs, three lines per character, in the
// order of DigitsCharacters (Python: digits.DIGITS3X3).
var Digits3x3 = []string{
	"",
	"",
	"",
	"╭─╮",
	"│ │",
	"╰─╯",
	"╶╮",
	" │",
	"╶┴╴",
	"╶─╮",
	"┌─┘",
	"╰─╴",
	"╶─╮",
	" ─┤",
	"╶─╯",
	"╷ ╷",
	"╰─┤",
	"  ╵",
	"╭─╴",
	"╰─╮",
	"╶─╯",
	"╭─╴",
	"├─╮",
	"╰─╯",
	"╶─┐",
	"  │",
	"  ╵",
	"╭─╮",
	"├─┤",
	"╰─╯",
	"╭─╮",
	"╰─┤",
	"╶─╯",
	"",
	"╶┼╴",
	"",
	"",
	"╶─╴",
	"",
	" ^",
	"",
	"",
	"",
	" ×",
	"",
	"",
	" :",
	"",
	"╭─╮",
	"├─┤",
	"╵ ╵",
	"┌─╮",
	"├─┤",
	"└─╯",
	"╭─╮",
	"│",
	"╰─╯",
	"┌─╮",
	"│ │",
	"└─╯",
	"╭─╴",
	"├─",
	"╰─╴",
	"╭─╴",
	"├─",
	"╵",
	"╭╫╮",
	"╰╫╮",
	"╰╫╯",
	"╭─╮",
	"╪═",
	"┷━╸",
	"╭─╮",
	"╪═",
	"╰─╯",
	"╭╴ ",
	"│  ",
	"╰╴ ",
	" ╶╮ ",
	"  │ ",
	" ╶╯ ",
}

// Digits3x3Bold holds the bold 3x3 glyphs (Python: digits.DIGITS3X3_BOLD).
var Digits3x3Bold = []string{
	"",
	"",
	"",
	"┏━┓",
	"┃ ┃",
	"┗━┛",
	"╺┓",
	" ┃",
	"╺┻╸",
	"╺━┓",
	"┏━┛",
	"┗━╸",
	"╺━┓",
	" ━┫",
	"╺━┛",
	"╻ ╻",
	"┗━┫",
	"  ╹",
	"┏━╸",
	"┗━┓",
	"╺━┛",
	"┏━╸",
	"┣━┓",
	"┗━┛",
	"╺━┓",
	"  ┃",
	"  ╹",
	"┏━┓",
	"┣━┫",
	"┗━┛",
	"┏━┓",
	"┗━┫",
	"╺━┛",
	"",
	"╺╋╸",
	"",
	"",
	"╺━╸",
	"",
	" ^",
	"",
	"",
	"",
	" ×",
	"",
	"",
	" :",
	"",
	"╭─╮",
	"├─┤",
	"╵ ╵",
	"┌─╮",
	"├─┤",
	"└─╯",
	"╭─╮",
	"│",
	"╰─╯",
	"┌─╮",
	"│ │",
	"└─╯",
	"╭─╴",
	"├─",
	"╰─╴",
	"╭─╴",
	"├─",
	"╵",
	"╭╫╮",
	"╰╫╮",
	"╰╫╯",
	"╭─╮",
	"╪═",
	"┷━╸",
	"╭─╮",
	"╪═",
	"╰─╯",
	"╭╴ ",
	"│  ",
	"╰╴ ",
	" ╶╮ ",
	"  │ ",
	" ╶╯ ",
}

// Digits renders a 3X3 unicode 'font' for numerical values.
//
// It mirrors textual.renderables.digits.Digits.
type Digits struct {
	text  string
	style any
}

// NewDigits creates a Digits renderable. The optional style is a Rich style
// definition string or richstyle.Style (Python's style argument, default "").
func NewDigits(text string, style ...any) *Digits {
	var styleValue any
	if len(style) > 0 {
		styleValue = style[0]
	}
	return &Digits{text: text, style: styleValue}
}

// Text returns the text to display.
func (d *Digits) Text() string { return d.text }

// Style returns the style applied to the digits.
func (d *Digits) Style() any { return d.style }

// Render implements [richcore.Renderable]. It mirrors Digits.__rich_console__.
func (d *Digits) Render(console richcore.Console, _ richgeometry.ConsoleOptions) []richcore.Segment {
	console = renderablesConsole(console)
	style := console.GetStyle(d.style)
	return d.RenderStyle(style)
}

// renderablesLjust left-justifies text in a field of width characters, padding
// with spaces, like Python's str.ljust.
func renderablesLjust(text string, width int) string {
	length := utf8.RuneCountInString(text)
	if length >= width {
		return text
	}
	return text + strings.Repeat(" ", width-length)
}

// RenderStyle renders the digits with the given Rich style.
//
// It mirrors Digits.render.
func (d *Digits) RenderStyle(style richstyle.Style) []richcore.Segment {
	digitPieces := [3][]string{}

	digits := Digits3x3
	if style.Bold != nil && *style.Bold {
		digits = Digits3x3Bold
	}

	for _, character := range d.text {
		if replacement, ok := DigitsReplacements[character]; ok {
			character = replacement
		}
		position := slices.Index(digitsCharactersRunes, character)
		if position < 0 {
			digitPieces[0] = append(digitPieces[0], " ")
			digitPieces[1] = append(digitPieces[1], " ")
			digitPieces[2] = append(digitPieces[2], string(character))
		} else {
			position *= 3
			digitPieces[0] = append(digitPieces[0], renderablesLjust(digits[position], 3))
			digitPieces[1] = append(digitPieces[1], renderablesLjust(digits[position+1], 3))
			digitPieces[2] = append(digitPieces[2], renderablesLjust(digits[position+2], 3))
		}
	}

	offsetStyle := richstyle.Style{Meta: map[string]any{"offset": txgeom.Offset{X: 0, Y: 0}}}
	styled := style.Add(&offsetStyle)

	segments := make([]richcore.Segment, 0, 6)
	newLine := richcore.SegmentLine()
	for _, line := range digitPieces {
		lineStyle := styled
		segments = append(segments, richcore.Segment{Text: strings.Join(line, ""), Style: &lineStyle})
		segments = append(segments, newLine)
	}
	return segments
}

// DigitsGetWidth calculates the width of text without rendering (Python:
// Digits.get_width).
func DigitsGetWidth(text string) int {
	width := 0
	for _, character := range text {
		if strings.ContainsRune(DigitsCharacters, character) {
			width += 3
		} else {
			width++
		}
	}
	return width
}

// GetWidth returns the width of the digits text in cells.
func (d *Digits) GetWidth() int {
	return DigitsGetWidth(d.text)
}

// Measure implements [richcore.Measurable]. It mirrors Digits.__rich_measure__.
func (d *Digits) Measure(_ richcore.Console, _ richgeometry.ConsoleOptions) richcore.Measurement {
	width := DigitsGetWidth(d.text)
	return richcore.Measurement{Minimum: width, Maximum: width}
}

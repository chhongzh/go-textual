package ansi

// ansi_theme.go is a faithful Go port of textual/_ansi_theme.py.
//
// It defines the terminal themes used when converting ANSI colors to RGB.

import (
	richcolor "github.com/chhongzh/go-rich/color"
)

// RGB defines an RGB color.
//
// This exists mainly so that a VSCode extension can render the colors inline.
// It mirrors the rgb function in textual/_ansi_theme.py.
func RGB(red, green, blue int) richcolor.ColorTriplet {
	return richcolor.ColorTriplet{Red: uint8(red & 0xff), Green: uint8(green & 0xff), Blue: uint8(blue & 0xff)}
}

// Monokai is the Monokai terminal theme (Python's _ansi_theme.MONOKAI).
var Monokai = richcolor.NewTerminalTheme(
	RGB(12, 12, 12),
	RGB(217, 217, 217),
	[]richcolor.ColorTriplet{
		RGB(26, 26, 26),
		RGB(244, 0, 95),
		RGB(152, 224, 36),
		RGB(253, 151, 31),
		RGB(157, 101, 255),
		RGB(244, 0, 95),
		RGB(88, 209, 235),
		RGB(196, 197, 181),
		RGB(98, 94, 76),
	},
	[]richcolor.ColorTriplet{
		RGB(244, 0, 95),
		RGB(152, 224, 36),
		RGB(224, 213, 97),
		RGB(157, 101, 255),
		RGB(244, 0, 95),
		RGB(88, 209, 235),
		RGB(246, 246, 239),
	},
)

// Alabaster is the Alabaster terminal theme (Python's _ansi_theme.ALABASTER).
var Alabaster = richcolor.NewTerminalTheme(
	RGB(247, 247, 247),
	RGB(0, 0, 0),
	[]richcolor.ColorTriplet{
		RGB(0, 0, 0),
		RGB(170, 55, 49),
		RGB(68, 140, 39),
		RGB(203, 144, 0),
		RGB(50, 92, 192),
		RGB(122, 62, 157),
		RGB(0, 131, 178),
		RGB(247, 247, 247),
		RGB(119, 119, 119),
	},
	[]richcolor.ColorTriplet{
		RGB(240, 80, 80),
		RGB(96, 203, 0),
		RGB(255, 188, 93),
		RGB(0, 122, 204),
		RGB(230, 76, 230),
		RGB(0, 170, 203),
		RGB(247, 247, 247),
	},
)

// DefaultTerminalTheme is the default terminal theme
// (Python's _ansi_theme.DEFAULT_TERMINAL_THEME).
var DefaultTerminalTheme = Monokai

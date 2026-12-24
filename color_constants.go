package textual

// color_constants.go is a faithful Go port of textual/_color_constants.py.
//
// It exposes the names of ANSI colors and the mapping of CSS color names to
// RGB(A) values used by Textual's color parser.

// ANSIColors are the names of ANSI colors (prefixed with "ansi_" in CSS).
//
// Python: ANSI_COLORS.
var ANSIColors = []string{
	"black",
	"red",
	"green",
	"yellow",
	"blue",
	"magenta",
	"cyan",
	"white",
	"bright_black",
	"bright_red",
	"bright_green",
	"bright_yellow",
	"bright_blue",
	"bright_magenta",
	"bright_cyan",
	"bright_white",
}

// ColorNameToRGB maps CSS color names (including "transparent", "ansi_*" and
// the CSS Color Module Level 4 keywords) to RGB values. Entries with alpha
// ("transparent") have four components; all others have three.
//
// Python: COLOR_NAME_TO_RGB.
var ColorNameToRGB = func() map[string][]int {
	table := make(map[string][]int, len(colorNameTable))
	for _, entry := range colorNameTable {
		if entry.n == 4 {
			table[entry.name] = []int{entry.rgba[0], entry.rgba[1], entry.rgba[2], entry.rgba[3]}
		} else {
			table[entry.name] = []int{entry.rgba[0], entry.rgba[1], entry.rgba[2]}
		}
	}
	return table
}()

package cells

// expand_tabs.go is a faithful Go port of textual/expand_tabs.py.

import (
	"strings"

	richcells "github.com/chhongzh/go-rich/cells"
	richcore "github.com/chhongzh/go-rich/core"
)

// TabSection is a section of a line which precedes a tab character: the text
// before the tab (excluding the tab) and the width the tab expands to
// (Python's tuple[str, int]).
type TabSection struct {
	Text  string
	Width int
}

// tabSplitterNext finds the next match of Python's `(.*?\t|.+?$)` at or after
// position pos in line, using Python's regular expression semantics ('.' does
// not match a newline, and '$' matches the end of the string or just before a
// trailing newline). It returns the match and the next search position, or
// ok=false when there are no more matches.
func tabSplitterNext(line string, pos int) (match string, next int, ok bool) {
	length := len(line)
	for start := pos; start < length; start++ {
		// Alternative 1: .*?\t ('.' cannot consume a newline).
		tabIndex := -1
		for index := start; index < length; index++ {
			if line[index] == '\n' {
				break
			}
			if line[index] == '\t' {
				tabIndex = index
				break
			}
		}
		if tabIndex >= 0 {
			return line[start : tabIndex+1], tabIndex + 1, true
		}
		// Alternative 2: .+?$ ('.' cannot consume a newline).
		for end := start + 1; end <= length; end++ {
			if line[end-1] == '\n' {
				// '.' cannot match the newline, so longer matches cannot
				// succeed either.
				break
			}
			atEnd := end == length
			beforeTrailingNewline := end == length-1 && line[end] == '\n'
			if atEnd || beforeTrailingNewline {
				return line[start:end], end, true
			}
		}
	}
	return "", length, false
}

// GetTabWidths splits a string line into TabSections (Python's
// get_tab_widths).
//
// Each section represents a section of the line which precedes a tab
// character. The text is the string that appears before the tab character
// (excluding the tab), and the width is the width the tab character expands
// to.
//
// tabSize is the number of cells in a tab (default 4 when omitted).
func GetTabWidths(line string, tabSize ...int) []TabSection {
	size := 4
	if len(tabSize) > 0 {
		size = tabSize[0]
	}
	parts := make([]TabSection, 0)
	cellPosition := 0
	for pos := 0; pos < len(line); {
		match, next, ok := tabSplitterNext(line, pos)
		if !ok {
			break
		}
		pos = next
		expansionWidth := 0
		if strings.HasSuffix(match, "\t") {
			// Remove the tab, and check the width of the rest of the line.
			match = match[:len(match)-1]
			cellPosition += richcells.CellLen(match)
			// Now move along the line by the width of the tab.
			tabRemainder := cellPosition % size
			expansionWidth = size - tabRemainder
			cellPosition += expansionWidth
		}
		parts = append(parts, TabSection{Text: match, Width: expansionWidth})
	}
	return parts
}

// ExpandTabsInline expands tabs, taking into account double cell characters
// (Python's expand_tabs_inline).
//
// tabSize is the number of cells in a tab (default 4 when omitted).
func ExpandTabsInline(line string, tabSize ...int) string {
	tabWidths := GetTabWidths(line, tabSize...)
	var builder strings.Builder
	for _, section := range tabWidths {
		builder.WriteString(section.Text)
		if section.Width > 0 {
			builder.WriteString(strings.Repeat(" ", section.Width))
		}
	}
	return builder.String()
}

// ExpandTextTabsFromWidths expands tabs to the widths defined in the
// tabWidths list (Python's expand_text_tabs_from_widths).
//
// This returns a new Text instance with tab characters expanded into a number
// of spaces. Each time a tab is encountered, it is expanded into the next
// integer in the tabWidths list. Consequently, the length of tabWidths should
// match the number of tab characters in line. If line contains no tabs, it is
// returned unchanged.
func ExpandTextTabsFromWidths(line *richcore.Text, tabWidths []int) *richcore.Text {
	if line == nil || !strings.Contains(line.Plain(), "\t") {
		return line
	}
	parts := line.Split("\t", richcore.SplitOptions{IncludeSeparator: true})
	widthIndex := 0
	newParts := make([]*richcore.Text, 0, parts.Len())
	for _, part := range parts.All() {
		plain := part.Plain()
		if strings.HasSuffix(plain, "\t") {
			part.SetPlain(plain[:len(plain)-1] + " ")
			spaces := 0
			if widthIndex < len(tabWidths) {
				spaces = tabWidths[widthIndex]
			}
			widthIndex++
			part.ExtendStyle(spaces - 1)
		}
		newParts = append(newParts, part)
	}
	separator := richcore.NewText("", richcore.WithTextEnd(""))
	return separator.Join(newParts...)
}

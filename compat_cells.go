package textual

// Compatibility facade for package cells.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcells "github.com/chhongzh/go-textualize/cells"
)

// CellLen returns the number of terminal cells required to display text
// (Python's textual._cells.cell_len, which is rich.cells.cached_cell_len).
var CellLen = txcells.CellLen

// CellWidthToColumnIndex retrieves the column index corresponding to the
// given cell width (Python's cell_width_to_column_index).
//
// line is the line of text to search within, cellWidth is the cell width to
// convert to a column index, and tabWidth is the tab stop width to expand
// tabs contained within the line.
var CellWidthToColumnIndex = txcells.CellWidthToColumnIndex

// ExpandTabsInline expands tabs, taking into account double cell characters
// (Python's expand_tabs_inline).
//
// tabSize is the number of cells in a tab (default 4 when omitted).
var ExpandTabsInline = txcells.ExpandTabsInline

// ExpandTextTabsFromWidths expands tabs to the widths defined in the
// tabWidths list (Python's expand_text_tabs_from_widths).
//
// This returns a new Text instance with tab characters expanded into a number
// of spaces. Each time a tab is encountered, it is expanded into the next
// integer in the tabWidths list. Consequently, the length of tabWidths should
// match the number of tab characters in line. If line contains no tabs, it is
// returned unchanged.
var ExpandTextTabsFromWidths = txcells.ExpandTextTabsFromWidths

// GetTabWidths splits a string line into TabSections (Python's
// get_tab_widths).
//
// Each section represents a section of the line which precedes a tab
// character. The text is the string that appears before the tab character
// (excluding the tab), and the width is the width the tab character expands
// to.
//
// tabSize is the number of cells in a tab (default 4 when omitted).
var GetTabWidths = txcells.GetTabWidths

// TabSection is a section of a line which precedes a tab character: the text
// before the tab (excluding the tab) and the width the tab expands to
// (Python's tuple[str, int]).
type TabSection = txcells.TabSection

package cells

// cells.go is a faithful Go port of textual/_cells.py.

import (
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
)

// CellLen returns the number of terminal cells required to display text
// (Python's textual._cells.cell_len, which is rich.cells.cached_cell_len).
func CellLen(text string) int {
	return richcells.CachedCellLen(text)
}

// CellWidthToColumnIndex retrieves the column index corresponding to the
// given cell width (Python's cell_width_to_column_index).
//
// line is the line of text to search within, cellWidth is the cell width to
// convert to a column index, and tabWidth is the tab stop width to expand
// tabs contained within the line.
func CellWidthToColumnIndex(line string, cellWidth int, tabWidth int) int {
	columnIndex := 0
	totalCellOffset := 0
	for _, section := range GetTabWidths(line, tabWidth) {
		// Check if the click landed on a character within this part.
		for _, character := range section.Text {
			totalCellOffset += CellLen(string(character))
			if totalCellOffset > cellWidth {
				return columnIndex
			}
			columnIndex++
		}
		// Account for the appearance of the tab character for this part.
		totalCellOffset += section.Width
		// Check if the click falls within the boundary of the expanded tab.
		if totalCellOffset > cellWidth {
			return columnIndex
		}
		columnIndex++
	}
	return utf8.RuneCountInString(line)
}

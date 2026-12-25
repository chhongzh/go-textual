package textual

import (
	"iter"
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
	txcells "github.com/chhongzh/go-textualize/cells"
)

// Chunk is a word (and any whitespace around it) together with its start and
// end indices in the source text (Python's tuple[start_index, end_index,
// chunk_content]). Indices are code point (rune) indices, as in Python.
type Chunk struct {
	Start int
	End   int
	Text  string
}

// Chunks yields each "chunk" from the text (Python's chunks).
//
// A "chunk" in this context refers to a word and any whitespace around it
// (matching the regular expression `\S+\s*|\s+`).
func Chunks(text string) iter.Seq[Chunk] {
	return func(yield func(Chunk) bool) {
		runes := []rune(text)
		length := len(runes)
		position := 0
		for position < length {
			start := position
			if pyIsSpace(runes[position]) {
				// \s+
				for position < length && pyIsSpace(runes[position]) {
					position++
				}
			} else {
				// \S+\s*
				for position < length && !pyIsSpace(runes[position]) {
					position++
				}
				for position < length && pyIsSpace(runes[position]) {
					position++
				}
			}
			if !yield(Chunk{Start: start, End: position, Text: string(runes[start:position])}) {
				return
			}
		}
	}
}

// ComputeWrapOffsets returns a list of code point indices at which text should
// be split in order for it to fit within the given width
// (Python's compute_wrap_offsets).
//
//   - text: the text to examine.
//   - width: the available cell width.
//   - tabSize: the tab stop width.
//   - fold: if true, words longer than width are folded onto a new line.
//   - precomputedTabSections: the output of GetTabWidths, which can be passed
//     here directly to avoid recomputing it.
//
// The returned list contains indices to break the line at.
func ComputeWrapOffsets(
	text string,
	width int,
	tabSize int,
	fold bool,
	precomputedTabSections ...[]txcells.TabSection,
) []int {
	if tabSize > width {
		tabSize = width
	}
	var tabSections []txcells.TabSection
	if len(precomputedTabSections) > 0 && len(precomputedTabSections[0]) > 0 {
		tabSections = precomputedTabSections[0]
	} else {
		tabSections = txcells.GetTabWidths(text, tabSize)
	}

	breakPositions := make([]int, 0)
	cellOffset := 0
	tabSectionIndex := 0
	cumulativeWidths := wrapCumulativeWidths(tabSections)

	for chunk := range Chunks(text) {
		start, end, chunkText := chunk.Start, chunk.End, chunk.Text
		chunkWidth := txcells.CellLen(chunkText) // This cell len excludes tabs completely.
		tabWidthBeforeStart := cumulativeWidths[start]
		tabWidthBeforeEnd := cumulativeWidths[end]
		chunkTabWidth := tabWidthBeforeEnd - tabWidthBeforeStart
		chunkWidth += chunkTabWidth
		remainingSpace := width - cellOffset
		chunkFits := remainingSpace >= chunkWidth

		if chunkFits {
			// Simplest case - the word fits within the remaining width for this line.
			cellOffset += chunkWidth
			continue
		}
		// Not enough space remaining for this word on the current line.
		if chunkWidth > width {
			if fold {
				breakPositions, cellOffset, tabSectionIndex = wrapFoldChunk(
					chunkText, start, width, tabSections, tabSectionIndex, cumulativeWidths, breakPositions,
				)
			} else {
				// Folding isn't allowed, so crop the word.
				if start != 0 {
					breakPositions = append(breakPositions, start)
				}
				cellOffset = chunkWidth
			}
		} else if cellOffset != 0 && start != 0 {
			// The word doesn't fit within the remaining space on the current
			// line, but it *can* fit on to the next (empty) line.
			breakPositions = append(breakPositions, start)
			cellOffset = chunkWidth
		}
	}

	return breakPositions
}

// wrapCumulativeWidths maps each code point offset in text to the cumulative
// tab width before it.
func wrapCumulativeWidths(tabSections []txcells.TabSection) []int {
	cumulativeWidth := 0
	cumulativeWidths := make([]int, 0)
	for index, tabSection := range tabSections {
		last := index == len(tabSections)-1
		// Add 1 since the \t character is stripped by get_tab_widths.
		extra := 0
		if tabSection.Width != 0 {
			extra = 1
		}
		sectionCodepointLength := utf8.RuneCountInString(tabSection.Text) + extra
		for range sectionCodepointLength {
			cumulativeWidths = append(cumulativeWidths, cumulativeWidth)
		}
		cumulativeWidth += tabSection.Width
		if last {
			cumulativeWidths = append(cumulativeWidths, cumulativeWidth)
		}
	}
	return cumulativeWidths
}

// wrapFoldChunk folds a chunk too wide for any line into multiple lines,
// appending the resulting break positions. It returns the updated break
// positions, cell offset, and tab section index.
func wrapFoldChunk(
	chunkText string,
	start int,
	width int,
	tabSections []txcells.TabSection,
	tabSectionIndex int,
	cumulativeWidths []int,
	breakPositions []int,
) ([]int, int, int) {
	// The word doesn't fit on any line, so we must fold it.
	lines := [][]rune{{}}
	totalWidth := 0
	for _, character := range chunkText {
		var cellWidth int
		if character == '\t' {
			// Tab characters have dynamic width, so look it up.
			if tabSectionIndex < len(tabSections) {
				cellWidth = tabSections[tabSectionIndex].Width
			}
			tabSectionIndex++
		} else {
			cellWidth = richcells.GetCharacterCellSize(character)
		}
		if totalWidth+cellWidth > width {
			lines = append(lines, []rune{character})
			totalWidth = cellWidth
		} else {
			lines[len(lines)-1] = append(lines[len(lines)-1], character)
			totalWidth += cellWidth
		}
	}
	foldedWord := make([]string, len(lines))
	for index, line := range lines {
		foldedWord[index] = string(line)
	}
	cellOffset := 0
	for index, line := range foldedWord {
		last := index == len(foldedWord)-1
		if start != 0 {
			breakPositions = append(breakPositions, start)
		}
		if last {
			// Since CellLen ignores tabs, we need to check the width
			// of the tabs in this line. The width of tabs within the
			// line is computed by taking the difference between the
			// cumulative width of tabs up to the end of the line and
			// the cumulative width of tabs up to the start of the
			// line.
			lineTabWidths := cumulativeWidths[start+utf8.RuneCountInString(line)] - cumulativeWidths[start]
			cellOffset = txcells.CellLen(line) + lineTabWidths
		} else {
			start += utf8.RuneCountInString(line)
		}
	}
	return breakPositions, cellOffset, tabSectionIndex
}

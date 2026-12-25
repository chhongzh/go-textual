package render

import (
	"strings"
	"unicode"
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// MakeBlank creates a blank segment of the given width and style
// (Python's make_blank).
//
// A width of zero or less produces an empty segment, matching Python's
// `" " * width` semantics.
func MakeBlank(width int, style richstyle.Style) richcore.Segment {
	return richcore.Segment{Text: StripRepeatSpaces(width), Style: &style}
}

// NoCellPositionForIndex is returned when a character index does not fall
// within the given segments (Python's NoCellPositionForIndex exception).
type NoCellPositionForIndex struct{}

// Error implements the error interface.
func (e *NoCellPositionForIndex) Error() string { return "NoCellPositionForIndex" }

// IndexToCellPosition returns the cell position of the character at index
// within the supplied segments. This is the sum of the cell lengths of all
// the characters *before* the character at index.
//
// It mirrors textual._segment_tools.index_to_cell_position and returns a
// *NoCellPositionForIndex error if index does not fall within the segments.
func IndexToCellPosition(segments []richcore.Segment, index int) (int, error) {
	if len(segments) == 0 {
		return 0, &NoCellPositionForIndex{}
	}
	if index == 0 {
		return 0, nil
	}

	cellPositionEnd := 0
	segmentLength := 0
	segmentEndIndex := 0
	segmentCellLength := 0
	var textRunes []rune
	segmentIndex := 0
	for segmentEndIndex < index {
		if segmentIndex >= len(segments) {
			return 0, &NoCellPositionForIndex{}
		}
		text := segments[segmentIndex].Text
		textRunes = []rune(text)
		segmentLength = len(textRunes)
		segmentCellLength = richcells.CellLen(text)
		cellPositionEnd += segmentCellLength
		segmentEndIndex += segmentLength
		segmentIndex++
	}

	// Check how far into this segment the target index is.
	segmentIndexStart := segmentEndIndex - segmentLength
	indexWithinSegment := index - segmentIndexStart
	segmentCellStart := cellPositionEnd - segmentCellLength

	// Python: text[:index_within_segment]
	stop := stripPySliceStop(len(textRunes), indexWithinSegment)
	return segmentCellStart + richcells.CellLen(string(textRunes[:stop])), nil
}

// stripPySliceStop converts a Python slice stop value to a Go slice bound for a
// sequence of the given length. It handles negative values the way Python
// does (counting from the end, clamped to zero) and clamps to length.
func stripPySliceStop(length, stop int) int {
	if stop < 0 {
		stop = length + stop
		if stop < 0 {
			return 0
		}
	}
	if stop > length {
		return length
	}
	return stop
}

// LineCrop crops a list of segments between two cell offsets.
//
// It mirrors textual._segment_tools.line_crop: start is inclusive, end is
// exclusive and total is the total cell length of segments.
func LineCrop(segments []richcore.Segment, start, end, total int) []richcore.Segment {
	pos := 0
	var segment richcore.Segment
	found := false
	index := 0
	for index < len(segments) {
		current := segments[index]
		endPos := pos + richcells.CellLen(current.Text)
		if endPos > start {
			_, after := richcore.SplitCells(current, start-pos)
			segment = after
			found = true
			index++
			break
		}
		pos = endPos
		index++
	}
	if !found {
		return []richcore.Segment{}
	}

	if end >= total {
		// The end crop is the end of the segments, so we can collect all
		// remaining segments.
		outputSegments := make([]richcore.Segment, 0, len(segments)-index+1)
		if segment.Bool() {
			outputSegments = append(outputSegments, segment)
		}
		outputSegments = append(outputSegments, segments[index:]...)
		return outputSegments
	}

	outputSegments := make([]richcore.Segment, 0)
	pos = start
	for {
		endPos := pos + richcells.CellLen(segment.Text)
		if endPos < end {
			outputSegments = append(outputSegments, segment)
		} else {
			before, _ := richcore.SplitCells(segment, end-pos)
			outputSegments = append(outputSegments, before)
			break
		}
		pos = endPos
		if index >= len(segments) {
			// Python: segment = next(iter_segments, None) -> loop ends.
			break
		}
		segment = segments[index]
		index++
	}
	return outputSegments
}

// LineTrim optionally removes a cell from the start and / or end of a list of
// segments. It mirrors textual._segment_tools.line_trim.
func LineTrim(segments []richcore.Segment, start, end bool) []richcore.Segment {
	result := make([]richcore.Segment, len(segments))
	copy(result, segments)
	if len(result) > 0 && start {
		_, firstSegment := richcore.SplitCells(result[0], 1)
		if firstSegment.Bool() {
			result[0] = firstSegment
		} else {
			result = result[1:]
		}
	}
	if len(result) > 0 && end {
		lastSegment := result[len(result)-1]
		// Python: len(last_segment.text) - 1 counts code points.
		before, _ := richcore.SplitCells(lastSegment, utf8.RuneCountInString(lastSegment.Text)-1)
		if before.Bool() {
			result[len(result)-1] = before
		} else {
			result = result[:len(result)-1]
		}
	}
	return result
}

// LinePad adds padding to the left and / or right of a list of segments.
//
// It mirrors textual._segment_tools.line_pad.
func LinePad(segments []richcore.Segment, padLeft, padRight int, style richstyle.Style) []richcore.Segment {
	if padLeft != 0 && padRight != 0 {
		result := make([]richcore.Segment, 0, len(segments)+2)
		result = append(result, MakeBlank(padLeft, style))
		result = append(result, segments...)
		result = append(result, MakeBlank(padRight, style))
		return result
	}
	if padLeft != 0 {
		result := make([]richcore.Segment, 0, len(segments)+1)
		result = append(result, MakeBlank(padLeft, style))
		result = append(result, segments...)
		return result
	}
	if padRight != 0 {
		result := make([]richcore.Segment, 0, len(segments)+1)
		result = append(result, segments...)
		result = append(result, MakeBlank(padRight, style))
		return result
	}
	result := make([]richcore.Segment, len(segments))
	copy(result, segments)
	return result
}

// AlignLines aligns a list of lines on both axis, adding padding with style.
//
// It mirrors textual._segment_tools.align_lines.
func AlignLines(
	lines [][]richcore.Segment,
	style richstyle.Style,
	size txgeom.Size,
	horizontal txcsstypes.AlignHorizontal,
	vertical txcsstypes.AlignVertical,
) [][]richcore.Segment {
	if len(lines) == 0 {
		return nil
	}
	width, height := size.Width, size.Height
	lineLengths := make([]int, len(lines))
	shapeWidth := 0
	for index, line := range lines {
		lineLength := richcore.GetLineLength(line)
		lineLengths[index] = lineLength
		if index == 0 || lineLength > shapeWidth {
			shapeWidth = lineLength
		}
	}
	shapeHeight := len(lineLengths)

	blankLines := func(count int) [][]richcore.Segment {
		// Python: [[make_blank(width, style)]] * count (the same list is
		// shared between the yielded lines).
		blank := []richcore.Segment{MakeBlank(width, style)}
		result := make([][]richcore.Segment, count)
		for index := range result {
			result[index] = blank
		}
		return result
	}

	topBlankLines, bottomBlankLines := 0, 0
	verticalExcessSpace := height - shapeHeight
	if verticalExcessSpace < 0 {
		verticalExcessSpace = 0
	}
	switch vertical {
	case txcsstypes.AlignVerticalTop:
		bottomBlankLines = verticalExcessSpace
	case txcsstypes.AlignVerticalMiddle:
		topBlankLines = verticalExcessSpace / 2
		bottomBlankLines = verticalExcessSpace - topBlankLines
	case txcsstypes.AlignVerticalBottom:
		topBlankLines = verticalExcessSpace
	}

	var result [][]richcore.Segment
	if topBlankLines != 0 {
		result = append(result, blankLines(topBlankLines)...)
	}

	switch horizontal {
	case txcsstypes.AlignHorizontalLeft:
		for index, line := range lines {
			cellLength := lineLengths[index]
			if cellLength == width {
				result = append(result, line)
			} else {
				result = append(result, LinePad(line, 0, width-cellLength, style))
			}
		}
	case txcsstypes.AlignHorizontalCenter:
		leftSpace := width - shapeWidth
		if leftSpace < 0 {
			leftSpace = 0
		}
		leftSpace /= 2
		for index, line := range lines {
			cellLength := lineLengths[index]
			if cellLength == width {
				result = append(result, line)
			} else {
				result = append(result, LinePad(line, leftSpace, width-cellLength-leftSpace, style))
			}
		}
	case txcsstypes.AlignHorizontalRight:
		for index, line := range lines {
			cellLength := lineLengths[index]
			if width == cellLength {
				result = append(result, line)
			} else {
				result = append(result, LinePad(line, width-cellLength, 0, style))
			}
		}
	}

	if bottomBlankLines != 0 {
		result = append(result, blankLines(bottomBlankLines)...)
	}
	return result
}

// ApplyHatch replaces runs of spaces in segments with another character and
// style. It mirrors textual._segment_tools.apply_hatch.
func ApplyHatch(segments []richcore.Segment, character string, hatchStyle richstyle.Style) []richcore.Segment {
	result := make([]richcore.Segment, 0, len(segments))
	for _, segment := range segments {
		if !strings.Contains(segment.Text, " ") {
			result = append(result, segment)
			continue
		}
		style := segment.Style
		for _, token := range hatchSplitTokens(segment.Text) {
			if token == "" {
				continue
			}
			if hatchIsSpace(token) {
				result = append(result, richcore.Segment{
					Text:  strings.Repeat(character, utf8.RuneCountInString(token)),
					Style: &hatchStyle,
				})
			} else {
				result = append(result, richcore.Segment{Text: token, Style: style})
			}
		}
	}
	return result
}

// hatchSplitTokens splits text into runs of whitespace and runs of
// non-whitespace, mirroring Python's re.split(r"(\s+|\S+)", text) with empty
// tokens removed.
func hatchSplitTokens(text string) []string {
	runes := []rune(text)
	tokens := make([]string, 0, 4)
	start := 0
	for index := 1; index <= len(runes); index++ {
		if index == len(runes) || hatchRuneIsSpace(runes[index]) != hatchRuneIsSpace(runes[index-1]) {
			tokens = append(tokens, string(runes[start:index]))
			start = index
		}
	}
	return tokens
}

// hatchIsSpace reports whether a string consists entirely of characters that
// Python's str.isspace considers whitespace.
func hatchIsSpace(text string) bool {
	for _, character := range text {
		if !hatchRuneIsSpace(character) {
			return false
		}
	}
	return text != ""
}

// hatchRuneIsSpace matches Python's str.isspace / re \s for a single rune.
// Go's unicode.IsSpace covers the Unicode White_Space property; Python also
// treats the ASCII separators U+001C to U+001F as whitespace.
func hatchRuneIsSpace(character rune) bool {
	return unicode.IsSpace(character) || (character >= 0x1c && character <= 0x1f)
}

// stripRepeatSpaces returns n spaces, or "" when n <= 0 (Python's " " * n).
func StripRepeatSpaces(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

package pycompat

// line_split.go is a faithful Go port of textual/_line_split.py.

import "strings"

// LineAndEndingPattern is the regular expression used by Python's line_split
// (r"(.*?)(\r\n|\r|\n|$)", re.S).
const LineAndEndingPattern = `(.*?)(\r\n|\r|\n|$)`

// LineEnding is a line of text together with its line ending.
type LineEnding struct {
	Line   string
	Ending string
}

// LineSplit splits an arbitrary string into a list of line and line ending
// pairs (Python's line_split).
//
// Each pair contains a line of text and its line ending ("\r\n", "\r", "\n",
// or "" for a final line without a line ending). An empty input produces an
// empty list, and a trailing line ending does not produce an extra empty line.
//
// Example:
//
//	LineSplit("Hello\r\nWorld\nThis is a test\rLast line")
//	// [{Hello \r\n} {World \n} {This is a test \r} {Last line }]
func LineSplit(inputString string) []LineEnding {
	if inputString == "" {
		return []LineEnding{}
	}
	result := make([]LineEnding, 0, strings.Count(inputString, "\n")+1)
	lineStart := 0
	for index := 0; index < len(inputString); {
		switch inputString[index] {
		case '\r':
			ending := "\r"
			if index+1 < len(inputString) && inputString[index+1] == '\n' {
				ending = "\r\n"
			}
			result = append(result, LineEnding{Line: inputString[lineStart:index], Ending: ending})
			index += len(ending)
			lineStart = index
		case '\n':
			result = append(result, LineEnding{Line: inputString[lineStart:index], Ending: "\n"})
			index++
			lineStart = index
		default:
			index++
		}
	}
	if lineStart < len(inputString) {
		result = append(result, LineEnding{Line: inputString[lineStart:], Ending: ""})
	}
	return result
}

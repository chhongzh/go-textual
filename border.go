package textual

import (
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// Border location constants (Python: _border.INNER, _border.OUTER).
const (
	// BorderInner selects the inner (widget) background.
	BorderInner = 1
	// BorderOuter selects the outer (parent) background.
	BorderOuter = 2
)

// BorderType is an alias for EdgeType, the type of border / outline edge.
type BorderType = txcsstypes.EdgeType

// BorderLocation holds the background locations for a border's characters.
// 0 indicates the widget background, 1 selects the parent, and 2 and 3 reverse
// a cross-combination of the background and foreground colors of 0 and 1
// (Python: _border.BORDER_LOCATIONS).
type BorderLocation = [3][3]int

// BorderValue is an edge type paired with its color (Python:
// _border.BorderValue).
type BorderValue = txcsstypes.EdgeStyle

// BoxSegments is a tuple of 3 segment triplets: the top, middle and bottom
// rows of a box (Python: _border.BoxSegments).
type BoxSegments = [3][3]richcore.Segment

// Borders is a tuple of four edge styles: top, right, bottom and left
// (Python: _border.Borders).
type Borders = [4]txcsstypes.EdgeStyle

// ReverseStyle is a style with the reverse attribute set (Python:
// _border.REVERSE_STYLE).
var ReverseStyle = NewStyle(WithStyleReverse(true))

// BorderChars maps a border type on to its characters: three rows for the
// top, middle and bottom rows, each with the characters for the left, center
// and right borders (Python: _border.BORDER_CHARS).
var BorderChars = map[txcsstypes.EdgeType][3][3]string{
	txcsstypes.EdgeTypeEmpty: {
		{" ", " ", " "},
		{" ", " ", " "},
		{" ", " ", " "},
	},
	txcsstypes.EdgeTypeAscii: {
		{"+", "-", "+"},
		{"|", " ", "|"},
		{"+", "-", "+"},
	},
	txcsstypes.EdgeTypeNone: {
		{" ", " ", " "},
		{" ", " ", " "},
		{" ", " ", " "},
	},
	txcsstypes.EdgeTypeHidden: {
		{" ", " ", " "},
		{" ", " ", " "},
		{" ", " ", " "},
	},
	txcsstypes.EdgeTypeBlank: {
		{" ", " ", " "},
		{" ", " ", " "},
		{" ", " ", " "},
	},
	txcsstypes.EdgeTypeRound: {
		{"╭", "─", "╮"},
		{"│", " ", "│"},
		{"╰", "─", "╯"},
	},
	txcsstypes.EdgeTypeSolid: {
		{"┌", "─", "┐"},
		{"│", " ", "│"},
		{"└", "─", "┘"},
	},
	txcsstypes.EdgeTypeDouble: {
		{"╔", "═", "╗"},
		{"║", " ", "║"},
		{"╚", "═", "╝"},
	},
	txcsstypes.EdgeTypeDashed: {
		{"┏", "╍", "┓"},
		{"╏", " ", "╏"},
		{"┗", "╍", "┛"},
	},
	txcsstypes.EdgeTypeHeavy: {
		{"┏", "━", "┓"},
		{"┃", " ", "┃"},
		{"┗", "━", "┛"},
	},
	txcsstypes.EdgeTypeInner: {
		{"▗", "▄", "▖"},
		{"▐", " ", "▌"},
		{"▝", "▀", "▘"},
	},
	txcsstypes.EdgeTypeOuter: {
		{"▛", "▀", "▜"},
		{"▌", " ", "▐"},
		{"▙", "▄", "▟"},
	},
	txcsstypes.EdgeTypeThick: {
		{"█", "▀", "█"},
		{"█", " ", "█"},
		{"█", "▄", "█"},
	},
	txcsstypes.EdgeTypeBlock: {
		{"▄", "▄", "▄"},
		{"█", " ", "█"},
		{"▀", "▀", "▀"},
	},
	txcsstypes.EdgeTypeHkey: {
		{"▔", "▔", "▔"},
		{" ", " ", " "},
		{"▁", "▁", "▁"},
	},
	txcsstypes.EdgeTypeVkey: {
		{"▏", " ", "▕"},
		{"▏", " ", "▕"},
		{"▏", " ", "▕"},
	},
	txcsstypes.EdgeTypeTall: {
		{"▊", "▔", "▎"},
		{"▊", " ", "▎"},
		{"▊", "▁", "▎"},
	},
	txcsstypes.EdgeTypePanel: {
		{"▊", "█", "▎"},
		{"▊", " ", "▎"},
		{"▊", "▁", "▎"},
	},
	txcsstypes.EdgeTypeTab: {
		{"▁", "▁", "▁"},
		{"▎", " ", "▊"},
		{"▔", "▔", "▔"},
	},
	txcsstypes.EdgeTypeWide: {
		{"▁", "▁", "▁"},
		{"▎", " ", "▊"},
		{"▔", "▔", "▔"},
	},
}

// borderLocationOverrides holds the non-zero entries of Python's
// _border.BORDER_LOCATIONS; every other border type uses all-zero locations.
var borderLocationOverrides = map[txcsstypes.EdgeType][3][3]int{
	txcsstypes.EdgeTypeInner: {{1, 1, 1}, {1, 1, 1}, {1, 1, 1}},
	txcsstypes.EdgeTypeBlock: {{1, 1, 1}, {0, 0, 0}, {1, 1, 1}},
	txcsstypes.EdgeTypeTall:  {{2, 0, 1}, {2, 0, 1}, {2, 0, 1}},
	txcsstypes.EdgeTypePanel: {{2, 0, 1}, {2, 0, 1}, {2, 0, 1}},
	txcsstypes.EdgeTypeTab:   {{1, 1, 1}, {0, 1, 3}, {1, 1, 1}},
	txcsstypes.EdgeTypeWide:  {{1, 1, 1}, {0, 1, 3}, {1, 1, 1}},
}

// BorderLocations maps a border type on to the background locations of its
// characters (Python: _border.BORDER_LOCATIONS).
var BorderLocations = buildBorderLocations()

func buildBorderLocations() map[txcsstypes.EdgeType][3][3]int {
	locations := make(map[txcsstypes.EdgeType][3][3]int, len(BorderChars))
	for edge := range BorderChars {
		locations[edge] = borderLocationOverrides[edge]
	}
	return locations
}

// BorderTitleFlip indicates, for border types that require the title (and
// subtitle) be drawn in reverse, whether the top and bottom borders should be
// reversed (Python: _border.BORDER_TITLE_FLIP).
var BorderTitleFlip = map[string][2]bool{
	"panel": {true, false},
	"tab":   {true, true},
}

// BorderLabelLocations maps a border type on to the (title location, subtitle
// location) pair (Python: _border.BORDER_LABEL_LOCATIONS).
var BorderLabelLocations = map[txcsstypes.EdgeType][2]int{
	txcsstypes.EdgeTypeEmpty:  {0, 0},
	txcsstypes.EdgeTypeAscii:  {0, 0},
	txcsstypes.EdgeTypeNone:   {0, 0},
	txcsstypes.EdgeTypeHidden: {0, 0},
	txcsstypes.EdgeTypeBlank:  {0, 0},
	txcsstypes.EdgeTypeRound:  {0, 0},
	txcsstypes.EdgeTypeSolid:  {0, 0},
	txcsstypes.EdgeTypeDouble: {0, 0},
	txcsstypes.EdgeTypeDashed: {0, 0},
	txcsstypes.EdgeTypeHeavy:  {0, 0},
	txcsstypes.EdgeTypeInner:  {1, 1},
	txcsstypes.EdgeTypeOuter:  {0, 0},
	txcsstypes.EdgeTypeThick:  {0, 0},
	txcsstypes.EdgeTypeBlock:  {1, 1},
	txcsstypes.EdgeTypeHkey:   {0, 0},
	txcsstypes.EdgeTypeVkey:   {0, 0},
	txcsstypes.EdgeTypeTall:   {0, 0},
	txcsstypes.EdgeTypePanel:  {0, 0},
	txcsstypes.EdgeTypeTab:    {1, 1},
	txcsstypes.EdgeTypeWide:   {1, 1},
}

// InvisibleEdgeTypes are the edge types that render no visible border
// (Python: _border.INVISIBLE_EDGE_TYPES).
var InvisibleEdgeTypes = map[txcsstypes.EdgeType]struct{}{
	txcsstypes.EdgeTypeEmpty:  {},
	txcsstypes.EdgeTypeHidden: {},
	txcsstypes.EdgeTypeNone:   {},
}

// GetBox gets the segments used to render a box.
//
// It returns a tuple of 3 segment triplets (top, middle and bottom rows).
// innerStyle is the inner style (widget background), outerStyle is the outer
// style (parent background) and style is the widget style. It mirrors
// _border.get_box.
func GetBox(name txcsstypes.EdgeType, innerStyle, outerStyle, style Style) BoxSegments {
	chars, ok := BorderChars[name]
	if !ok {
		panic("textual: unknown border type " + string(name))
	}
	locations, ok := BorderLocations[name]
	if !ok {
		panic("textual: unknown border type " + string(name))
	}

	inner := innerStyle.Add(style)
	outer := outerStyle.Add(style)

	reverseTrue := true
	styles := [4]richstyle.Style{
		inner.RichStyle(),
		outer.RichStyle(),
		Style{Background: outer.Background, Foreground: inner.Foreground, Reverse: &reverseTrue}.RichStyle(),
		Style{Background: inner.Background, Foreground: outer.Foreground, Reverse: &reverseTrue}.RichStyle(),
	}

	var result BoxSegments
	for row := 0; row < 3; row++ {
		for column := 0; column < 3; column++ {
			result[row][column] = richcore.Segment{
				Text:  chars[row][column],
				Style: &styles[locations[row][column]],
			}
		}
	}
	return result
}

// RenderRow composes a box row with its padded label.
//
// boxRow contains the corners and side segments, width is the total width of
// the resulting line, left and right select whether to render the left and
// right corners, labelSegments are the segments that make up the label and
// labelAlignment is where to horizontally align the label. It mirrors
// _border.render_row.
func RenderRow(
	boxRow [3]richcore.Segment,
	width int,
	left bool,
	right bool,
	labelSegments []richcore.Segment,
	labelAlignment ...txcsstypes.AlignHorizontal,
) []richcore.Segment {
	alignment := txcsstypes.AlignHorizontalLeft
	if len(labelAlignment) > 0 {
		alignment = labelAlignment[0]
	}

	box1, box2, box3 := boxRow[0], boxRow[1], boxRow[2]

	cornersNeeded := 0
	if left {
		cornersNeeded++
	}
	if right {
		cornersNeeded++
	}

	labelSegmentsList := labelSegments
	labelLength := 0
	for _, segment := range labelSegmentsList {
		labelLength += segment.CellLength()
	}
	spaceAvailable := max(0, width-cornersNeeded-labelLength)

	result := make([]richcore.Segment, 0, len(labelSegmentsList)+3)
	if left {
		result = append(result, box1)
	}

	switch {
	case spaceAvailable == 0:
		result = append(result, labelSegmentsList...)
	case labelLength == 0:
		result = append(result, richcore.Segment{
			Text:  renderablesRepeat(box2.Text, spaceAvailable),
			Style: box2.Style,
		})
	case alignment == txcsstypes.AlignHorizontalLeft || alignment == txcsstypes.AlignHorizontalRight:
		edge := richcore.Segment{
			Text:  renderablesRepeat(box2.Text, spaceAvailable-1),
			Style: box2.Style,
		}
		if alignment == txcsstypes.AlignHorizontalLeft {
			result = append(result, richcore.Segment{Text: box2.Text, Style: box2.Style})
			result = append(result, labelSegmentsList...)
			result = append(result, edge)
		} else {
			result = append(result, edge)
			result = append(result, labelSegmentsList...)
			result = append(result, richcore.Segment{Text: box2.Text, Style: box2.Style})
		}
	case alignment == txcsstypes.AlignHorizontalCenter:
		lengthOnLeft := spaceAvailable / 2
		lengthOnRight := spaceAvailable - lengthOnLeft
		result = append(result, richcore.Segment{
			Text:  renderablesRepeat(box2.Text, lengthOnLeft),
			Style: box2.Style,
		})
		result = append(result, labelSegmentsList...)
		result = append(result, richcore.Segment{
			Text:  renderablesRepeat(box2.Text, lengthOnRight),
			Style: box2.Style,
		})
	default:
		panic("textual: invalid label alignment " + string(alignment))
	}

	if right {
		result = append(result, box3)
	}
	return result
}

// edgeTypeNormalizationTable normalizes "none" and "hidden" borders to the
// empty border type.
var edgeTypeNormalizationTable = map[txcsstypes.EdgeType]txcsstypes.EdgeType{
	txcsstypes.EdgeTypeNone:   txcsstypes.EdgeTypeEmpty,
	txcsstypes.EdgeTypeHidden: txcsstypes.EdgeTypeEmpty,
}

// NormalizeBorderValue normalizes a border value so that "none" and "hidden"
// become the empty border type. It mirrors _border.normalize_border_value.
func NormalizeBorderValue(value BorderValue) BorderValue {
	if normalized, ok := edgeTypeNormalizationTable[value.Edge]; ok {
		return BorderValue{Edge: normalized, Color: value.Color}
	}
	return value
}

// BorderLabel is a label (title or subtitle) to render in a border: the label
// content and its style (Python: the tuple accepted by render_border_label).
type BorderLabel struct {
	// Content is the label content.
	Content *Content
	// Style is the style to apply to the label.
	Style Style
}

// RenderBorderLabel renders a border label (the title or subtitle) with
// optional markup.
//
// The styling that may be embedded in the label is reapplied after taking into
// account the inner, outer, and border-specific styles. width is the width in
// cells of the space available for the whole edge (including corners and the
// whitespace padding around the label). hasLeftCorner and hasRightCorner
// indicate whether the border edge will render left and right corners.
//
// It mirrors _border.render_border_label.
func RenderBorderLabel(
	label BorderLabel,
	isTitle bool,
	name txcsstypes.EdgeType,
	width int,
	innerStyle, outerStyle, style Style,
	hasLeftCorner, hasRightCorner bool,
) []richcore.Segment {
	// How many cells do we need to reserve for surrounding blanks and corners?
	cornersNeeded := 0
	if hasLeftCorner {
		cornersNeeded++
	}
	if hasRightCorner {
		cornersNeeded++
	}
	cellsReserved := 2 * cornersNeeded

	textLabel := label.Content
	labelStyle := label.Style

	if textLabel == nil || textLabel.CellLength() == 0 || width <= cellsReserved {
		return nil
	}

	textLabel = textLabel.Truncate(width-cellsReserved, WithTruncateEllipsis(true))
	if hasLeftCorner {
		textLabel = textLabel.PadLeft(1)
	}
	if hasRightCorner {
		textLabel = textLabel.PadRight(1)
	}
	textLabel = textLabel.StylizeBefore(labelStyle)

	locations, ok := BorderLabelLocations[name]
	if !ok {
		panic("textual: unknown border type " + string(name))
	}
	labelStyleLocation := locations[1]
	if isTitle {
		labelStyleLocation = locations[0]
	}
	flipTop, flipBottom := false, false
	if flips, ok := BorderTitleFlip[string(name)]; ok {
		flipTop, flipBottom = flips[0], flips[1]
	}

	inner := innerStyle.Add(style)
	outer := outerStyle.Add(style)

	reverseTrue := true
	var baseStyle Style
	switch labelStyleLocation {
	case 0:
		baseStyle = inner
	case 1:
		baseStyle = outer
	case 2:
		baseStyle = Style{Background: outer.Background, Foreground: inner.Foreground, Reverse: &reverseTrue}
	case 3:
		baseStyle = Style{Background: inner.Background, Foreground: outer.Foreground, Reverse: &reverseTrue}
	default:
		panic("textual: invalid border label location")
	}

	if (flipTop && isTitle) || (flipBottom && !isTitle) {
		baseStyle = baseStyle.WithoutColor().Add(Style{
			Background: baseStyle.Foreground,
			Foreground: baseStyle.Background,
		})
	}

	return textLabel.RenderSegments(baseStyle, "")
}

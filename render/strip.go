package render

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// SGRStyles maps style attribute bit offsets on to ANSI SGR parameters.
// It mirrors textual.strip.SGR_STYLES (and rich's Style._style_map).
var SGRStyles = [13]string{
	"1", "2", "3", "4", "5", "6", "7", "8", "9", "21", "51", "52", "53",
}

// GetLineLength gets the line length (total cell length of all segments).
//
// It mirrors textual.strip.get_line_length: control segments (those with a
// truthy control list) are skipped.
func GetLineLength(segments []richcore.Segment) int {
	total := 0
	for _, segment := range segments {
		if len(segment.Control) == 0 {
			total += richcells.CellLen(segment.Text)
		}
	}
	return total
}

// LineFilterApplier is the interface satisfied by line filters such as
// Monochrome and NoColor (Python's textual.filter.LineFilter).
//
// Strip.ApplyFilter accepts any value implementing this interface, so that
// this file does not depend on the concrete filter types defined by the
// filter module.
type LineFilterApplier interface {
	Apply(segments []richcore.Segment, background txcolor.Color) []richcore.Segment
}

// StripRenderable is a renderable which renders a list of strips into lines.
//
// It mirrors textual.strip.StripRenderable and implements richcore.Renderable and
// richcore.Measurable.
type StripRenderable struct {
	Strips []*Strip
	width  *int
}

// NewStripRenderable creates a StripRenderable from strips.
//
// The optional width corresponds to Python's `width` argument; when omitted
// the width is measured from the widest strip.
func NewStripRenderable(strips []*Strip, width ...int) *StripRenderable {
	renderable := &StripRenderable{Strips: strips}
	if len(width) > 0 {
		w := width[0]
		renderable.width = &w
	}
	return renderable
}

// Render implements richcore.Renderable (Python's __rich_console__): each strip is
// rendered followed by a new line segment.
func (s *StripRenderable) Render(_ richcore.Console, _ richgeometry.ConsoleOptions) []richcore.Segment {
	if s == nil {
		return nil
	}
	total := len(s.Strips)
	for _, strip := range s.Strips {
		total += strip.Len()
	}
	segments := make([]richcore.Segment, 0, total)
	for _, strip := range s.Strips {
		segments = append(segments, strip.Segments...)
		segments = append(segments, richcore.SegmentLine())
	}
	return segments
}

// Measure implements richcore.Measurable (Python's __rich_measure__).
func (s *StripRenderable) Measure(_ richcore.Console, _ richgeometry.ConsoleOptions) richcore.Measurement {
	if s == nil {
		return richcore.Measurement{}
	}
	var width int
	if s.width == nil {
		for _, strip := range s.Strips {
			if cellLength := strip.CellLength(); cellLength > width {
				width = cellLength
			}
		}
	} else {
		width = *s.width
	}
	return richcore.Measurement{Minimum: width, Maximum: width}
}

// Strip represents a 'strip' (horizontal line) of a Textual Widget.
//
// A Strip is like an immutable list of Segments. The immutability allows for
// effective caching.
type Strip struct {
	// Segments is the list of segments in the strip (Python's _segments).
	Segments []richcore.Segment

	CachedCellLength *int // nil means "not known yet" (Python's _cell_length is None)

	divideCache     *txpycompat.FIFOCache[string, []*Strip]
	cropCache       *txpycompat.FIFOCache[stripCropKey, *Strip]
	styleCache      *txpycompat.FIFOCache[stripStyleKey, *Strip]
	filterCache     *txpycompat.FIFOCache[stripFilterKey, *Strip]
	LineLengthCache *txpycompat.FIFOCache[stripLengthKey, *Strip]
	cropExtendCache *txpycompat.FIFOCache[stripCropExtendKey, *Strip]
	offsetsCache    *txpycompat.FIFOCache[stripOffsetKey, *Strip]

	RenderCache  *string
	linkIDs      map[string]struct{}
	linkIDsSet   bool
	cellCount    int
	cellCountSet bool
}

// Cache key types. richstyle.Style contains a map so it is not comparable; the
// style keys below use Style.Hash, which is consistent with Style.Equal.
type stripCropKey struct{ start, end int }

type stripStyleKey struct {
	nilStyle bool
	hash     uint64
}

type stripFilterKey struct {
	filter     any
	background txcolor.Color
}

type stripLengthKey struct {
	cellLength int
	style      stripStyleKey
}

type stripCropExtendKey struct {
	start, end int
	style      stripStyleKey
}

type stripOffsetKey struct{ x, y int }

// stripStyleKeyOf converts an optional style to a cache key.
func stripStyleKeyOf(style *richstyle.Style) stripStyleKey {
	if style == nil {
		return stripStyleKey{nilStyle: true}
	}
	return stripStyleKey{hash: style.Hash()}
}

// NewStrip creates a Strip from segments.
//
// cellLength is the cell length if known; when omitted it is calculated on
// demand (Python's cell_length=None). The segments are copied, as Python's
// list(segments) does.
func NewStrip(segments []richcore.Segment, cellLength ...int) *Strip {
	strip := &Strip{Segments: make([]richcore.Segment, len(segments))}
	copy(strip.Segments, segments)
	if len(cellLength) > 0 {
		cl := cellLength[0]
		strip.CachedCellLength = &cl
	}
	return strip
}

// newStripWithCellLength creates a Strip, preserving an unknown (nil) cell
// length.
func newStripWithCellLength(segments []richcore.Segment, cellLength *int) *Strip {
	strip := &Strip{Segments: make([]richcore.Segment, len(segments))}
	copy(strip.Segments, segments)
	if cellLength != nil {
		cl := *cellLength
		strip.CachedCellLength = &cl
	}
	return strip
}

// resolveStripStyle resolves an optional style argument (nil, richstyle.Style,
// *richstyle.Style or a style definition string) to a *richstyle.Style.
func resolveStripStyle(style []any) *richstyle.Style {
	if len(style) == 0 || style[0] == nil {
		return nil
	}
	switch value := style[0].(type) {
	case richstyle.Style:
		resolved := value
		return &resolved
	case *richstyle.Style:
		return value
	case string:
		resolved, err := richstyle.ParseStyle(value)
		if err != nil {
			panic(err)
		}
		return &resolved
	default:
		panic(fmt.Sprintf("textual: unsupported style type %T", style[0]))
	}
}

// Text returns the segment text (Python's Strip.text).
func (s *Strip) Text() string {
	var builder strings.Builder
	for _, segment := range s.Segments {
		builder.WriteString(segment.Text)
	}
	return builder.String()
}

// LinkIDs returns the set of link ids in this Strip (Python's Strip.link_ids).
func (s *Strip) LinkIDs() map[string]struct{} {
	if !s.linkIDsSet {
		linkIDs := make(map[string]struct{}, len(s.Segments))
		for _, segment := range s.Segments {
			if segment.Style != nil {
				linkIDs[segment.Style.LinkID()] = struct{}{}
			}
		}
		s.linkIDs = linkIDs
		s.linkIDsSet = true
	}
	return s.linkIDs
}

// BlankStrip creates a blank strip of the given cell length and optional style
// (Python's Strip.blank classmethod).
//
// The style may be omitted, nil, a richstyle.Style, a *richstyle.Style or a style
// definition string.
func BlankStrip(cellLength int, style ...any) *Strip {
	segmentStyle := resolveStripStyle(style)
	return NewStrip([]richcore.Segment{{Text: StripRepeatSpaces(cellLength), Style: segmentStyle}}, cellLength)
}

// NewBlankStrip is an alias for [BlankStrip].
func NewBlankStrip(cellLength int, style ...any) *Strip {
	return BlankStrip(cellLength, style...)
}

// StripBlank is an alias for [BlankStrip].
func StripBlank(cellLength int, style ...any) *Strip {
	return BlankStrip(cellLength, style...)
}

// StripsFromLines converts lines (lists of segments) to a list of Strips
// (Python's Strip.from_lines classmethod).
func StripsFromLines(lines [][]richcore.Segment, cellLength ...int) []*Strip {
	strips := make([]*Strip, len(lines))
	for index, segments := range lines {
		strips[index] = NewStrip(segments, cellLength...)
	}
	return strips
}

// StripFromLines is an alias for [StripsFromLines].
func StripFromLines(lines [][]richcore.Segment, cellLength ...int) []*Strip {
	return StripsFromLines(lines, cellLength...)
}

// AlignStrips aligns a list of strips on both axis (Python's Strip.align
// classmethod).
//
// height is optional: nil means no vertical padding (Python's height=None).
// The returned strips include additional padding using style.
func AlignStrips(
	strips []*Strip,
	style richstyle.Style,
	width int,
	height *int,
	horizontal txcsstypes.AlignHorizontal,
	vertical txcsstypes.AlignVertical,
) []*Strip {
	if len(strips) == 0 {
		return nil
	}
	lineLengths := make([]int, len(strips))
	shapeWidth := 0
	for index, strip := range strips {
		cellLength := strip.CellLength()
		lineLengths[index] = cellLength
		if index == 0 || cellLength > shapeWidth {
			shapeWidth = cellLength
		}
	}
	shapeHeight := len(lineLengths)

	blankLines := func(count int) []*Strip {
		blank := NewStrip([]richcore.Segment{{Text: StripRepeatSpaces(width), Style: &style}}, width)
		result := make([]*Strip, count)
		for index := range result {
			result[index] = blank
		}
		return result
	}

	topBlankLines, bottomBlankLines := 0, 0
	if height != nil {
		verticalExcessSpace := *height - shapeHeight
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
	}

	var result []*Strip
	if topBlankLines != 0 {
		result = append(result, blankLines(topBlankLines)...)
	}

	switch horizontal {
	case txcsstypes.AlignHorizontalLeft:
		for index, strip := range strips {
			if lineLengths[index] == width {
				result = append(result, strip)
			} else {
				result = append(result, NewStrip(
					LinePad(strip.Segments, 0, width-lineLengths[index], style),
					width,
				))
			}
		}
	case txcsstypes.AlignHorizontalCenter:
		leftSpace := width - shapeWidth
		if leftSpace < 0 {
			leftSpace = 0
		}
		leftSpace /= 2
		for index, strip := range strips {
			if lineLengths[index] == width {
				result = append(result, strip)
			} else {
				result = append(result, NewStrip(
					LinePad(strip.Segments, leftSpace, width-lineLengths[index]-leftSpace, style),
					width,
				))
			}
		}
	case txcsstypes.AlignHorizontalRight:
		for index, strip := range strips {
			if lineLengths[index] == width {
				result = append(result, strip)
			} else {
				result = append(result, NewStrip(
					LinePad(strip.Segments, width-lineLengths[index], 0, style),
					width,
				))
			}
		}
	}

	if bottomBlankLines != 0 {
		result = append(result, blankLines(bottomBlankLines)...)
	}
	return result
}

// StripAlign is an alias for [AlignStrips].
func StripAlign(
	strips []*Strip,
	style richstyle.Style,
	width int,
	height *int,
	horizontal txcsstypes.AlignHorizontal,
	vertical txcsstypes.AlignVertical,
) []*Strip {
	return AlignStrips(strips, style, width, height, horizontal, vertical)
}

// IndexToCellPosition returns the cell position of the character at index
// (Python's Strip.index_to_cell_position).
func (s *Strip) IndexToCellPosition(index int) (int, error) {
	return IndexToCellPosition(s.Segments, index)
}

// CellLength returns the number of cells required to render this strip
// (Python's Strip.cell_length). The result is cached.
func (s *Strip) CellLength() int {
	if s.CachedCellLength == nil {
		cellLength := GetLineLength(s.Segments)
		s.CachedCellLength = &cellLength
	}
	return *s.CachedCellLength
}

// JoinStrips joins a number of strips into one (Python's Strip.join
// classmethod). Nil strips and strips with a cell count of zero are ignored.
func JoinStrips(strips []*Strip) *Strip {
	joinStrips := make([]*Strip, 0, len(strips))
	for _, strip := range strips {
		if strip != nil && strip.CellCount() != 0 {
			joinStrips = append(joinStrips, strip)
		}
	}
	segments := make([]richcore.Segment, 0)
	for _, strip := range joinStrips {
		segments = append(segments, strip.Segments...)
	}

	var cellLength *int
	allKnown := true
	for _, strip := range joinStrips {
		if strip.CachedCellLength == nil {
			allKnown = false
			break
		}
	}
	if allKnown {
		total := 0
		for _, strip := range joinStrips {
			if strip.CachedCellLength != nil {
				total += *strip.CachedCellLength
			}
		}
		cellLength = &total
	}

	joinedStrip := newStripWithCellLength(segments, cellLength)

	allRendered := true
	for _, strip := range joinStrips {
		if strip.RenderCache == nil {
			allRendered = false
			break
		}
	}
	if allRendered {
		var builder strings.Builder
		for _, strip := range joinStrips {
			builder.WriteString(*strip.RenderCache)
		}
		rendered := builder.String()
		joinedStrip.RenderCache = &rendered
	}
	return joinedStrip
}

// StripJoin is an alias for [JoinStrips].
func StripJoin(strips []*Strip) *Strip {
	return JoinStrips(strips)
}

// Add joins this strip with another (Python's Strip.__add__).
func (s *Strip) Add(other *Strip) *Strip {
	return JoinStrips([]*Strip{s, other})
}

// Bool reports whether the strip has any segments (Python's Strip.__bool__).
func (s *Strip) Bool() bool {
	return len(s.Segments) != 0
}

// Len returns the number of segments (Python's Strip.__len__).
func (s *Strip) Len() int {
	return len(s.Segments)
}

// Reversed returns the segments in reverse order (Python's
// Strip.__reversed__).
func (s *Strip) Reversed() []richcore.Segment {
	result := make([]richcore.Segment, len(s.Segments))
	for index := range s.Segments {
		result[index] = s.Segments[len(s.Segments)-1-index]
	}
	return result
}

// Equal reports whether two strips have equal segments (Python's Strip.__eq__).
func (s *Strip) Equal(other *Strip) bool {
	if s == nil || other == nil {
		return s == other
	}
	if len(s.Segments) != len(other.Segments) {
		return false
	}
	for index := range s.Segments {
		if !s.Segments[index].Equal(other.Segments[index]) {
			return false
		}
	}
	return true
}

// Index returns a strip cropped to the single cell at index (Python's
// Strip.__getitem__ with an int).
func (s *Strip) Index(index int) *Strip {
	return s.Crop(index, index+1)
}

// Slice returns a strip cropped between start and stop cell positions
// (Python's Strip.__getitem__ with a slice). A nil start is treated as 0 and a
// nil stop as the strip's cell count.
func (s *Strip) Slice(start, stop *int) *Strip {
	startValue := 0
	if start != nil {
		startValue = *start
	}
	stopValue := s.CellCount()
	if stop != nil {
		stopValue = *stop
	}
	return s.Crop(startValue, stopValue)
}

// CellCount returns the number of characters (code points) in the strip
// (Python's Strip.cell_count). Note that, as in Python, this counts
// characters rather than cells.
func (s *Strip) CellCount() int {
	if !s.cellCountSet {
		count := 0
		for _, segment := range s.Segments {
			count += utf8.RuneCountInString(segment.Text)
		}
		s.cellCount = count
		s.cellCountSet = true
	}
	return s.cellCount
}

// ExtendCellLength extends the cell length if it is less than the given value
// (Python's Strip.extend_cell_length).
func (s *Strip) ExtendCellLength(cellLength int, style ...any) *Strip {
	currentLength := s.CellLength()
	if currentLength < cellLength {
		missingSpace := cellLength - currentLength
		segments := make([]richcore.Segment, len(s.Segments)+1)
		copy(segments, s.Segments)
		segments[len(s.Segments)] = richcore.Segment{
			Text:  StripRepeatSpaces(missingSpace),
			Style: resolveStripStyle(style),
		}
		return NewStrip(segments, cellLength)
	}
	return s
}

// AdjustCellLength adjusts the cell length, possibly truncating or extending
// (Python's Strip.adjust_cell_length). The result is cached.
func (s *Strip) AdjustCellLength(cellLength int, style ...any) *Strip {
	if s.CellLength() == cellLength {
		return s
	}

	stylePtr := resolveStripStyle(style)
	cacheKey := stripLengthKey{cellLength: cellLength, style: stripStyleKeyOf(stylePtr)}
	if s.LineLengthCache == nil {
		s.LineLengthCache = txpycompat.NewFIFOCache[stripLengthKey, *Strip](4)
	}
	if cachedStrip, ok := s.LineLengthCache.Get(cacheKey); ok {
		return cachedStrip
	}

	var strip *Strip
	currentCellLength := s.CellLength()

	if currentCellLength < cellLength {
		// Cell length is larger, so pad with spaces.
		newLine := make([]richcore.Segment, len(s.Segments)+1)
		copy(newLine, s.Segments)
		newLine[len(s.Segments)] = richcore.Segment{
			Text:  StripRepeatSpaces(cellLength - currentCellLength),
			Style: stylePtr,
		}
		strip = NewStrip(newLine, cellLength)
	} else {
		// Cell length is shorter so we need to truncate.
		newLine := make([]richcore.Segment, 0, len(s.Segments))
		lineLength := 0
		for _, segment := range s.Segments {
			segmentLength := 0
			if !segment.IsControl() {
				segmentLength = richcells.CellLen(segment.Text)
			}
			if lineLength+segmentLength < cellLength {
				newLine = append(newLine, segment)
				lineLength += segmentLength
			} else {
				text := richcells.SetCellSize(segment.Text, cellLength-lineLength)
				newLine = append(newLine, richcore.Segment{Text: text, Style: segment.Style})
				break
			}
		}
		strip = NewStrip(newLine, cellLength)
	}

	s.LineLengthCache.Set(cacheKey, strip)
	return strip
}

// Simplify returns a new strip with segments joined where they share a style
// (Python's Strip.simplify).
func (s *Strip) Simplify() *Strip {
	return newStripWithCellLength(richcore.Simplify(s.Segments), s.CachedCellLength)
}

// DiscardMeta returns a new strip with all meta removed from segment styles
// (Python's Strip.discard_meta).
func (s *Strip) DiscardMeta() *Strip {
	segments := make([]richcore.Segment, len(s.Segments))
	for index, segment := range s.Segments {
		if segment.Style == nil {
			segments[index] = segment
			continue
		}
		style := segment.Style.Copy()
		style.Meta = nil
		segments[index] = richcore.Segment{Text: segment.Text, Style: &style, Control: segment.Control}
	}
	return newStripWithCellLength(segments, s.CachedCellLength)
}

// ApplyFilter applies a line filter to all segments in the strip
// (Python's Strip.apply_filter). The result is cached.
func (s *Strip) ApplyFilter(filter LineFilterApplier, background txcolor.Color) *Strip {
	if s.filterCache == nil {
		s.filterCache = txpycompat.NewFIFOCache[stripFilterKey, *Strip](4)
	}
	cacheKey := stripFilterKey{filter: filter, background: background}
	if cachedStrip, ok := s.filterCache.Get(cacheKey); ok {
		return cachedStrip
	}
	cachedStrip := newStripWithCellLength(filter.Apply(s.Segments, background), s.CachedCellLength)
	s.filterCache.Set(cacheKey, cachedStrip)
	return cachedStrip
}

// StyleLinks applies a style to segments with the given link id (Python's
// Strip.style_links). It returns the same strip if the link id is not present.
func (s *Strip) StyleLinks(linkID string, linkStyle richstyle.Style) *Strip {
	if _, ok := s.LinkIDs()[linkID]; !ok {
		return s
	}
	segments := make([]richcore.Segment, len(s.Segments))
	for index, segment := range s.Segments {
		text, style, control := segment.Text, segment.Style, segment.Control
		var newStyle *richstyle.Style
		if style != nil && !style.IsNull() && style.LinkID() == linkID {
			combined := style.Add(&linkStyle)
			newStyle = &combined
		} else {
			newStyle = style
		}
		segments[index] = richcore.Segment{Text: text, Style: newStyle, Control: control}
	}
	return newStripWithCellLength(segments, s.CachedCellLength)
}

// CropExtend crops the strip between two points, extending the length if
// required (Python's Strip.crop_extend). The result is cached.
func (s *Strip) CropExtend(start, end int, style ...any) *Strip {
	stylePtr := resolveStripStyle(style)
	cacheKey := stripCropExtendKey{start: start, end: end, style: stripStyleKeyOf(stylePtr)}
	if s.cropExtendCache == nil {
		s.cropExtendCache = txpycompat.NewFIFOCache[stripCropExtendKey, *Strip](4)
	}
	if cachedResult, ok := s.cropExtendCache.Get(cacheKey); ok {
		return cachedResult
	}
	strip := s.ExtendCellLength(end, style...).Crop(start, end)
	s.cropExtendCache.Set(cacheKey, strip)
	return strip
}

// Crop crops a strip between two cell positions (Python's Strip.crop).
//
// start is the start cell position (inclusive) and end is the end cell
// position (exclusive). When end is omitted the strip is cropped to its cell
// length (Python's end=None).
func (s *Strip) Crop(start int, end ...int) *Strip {
	if start < 0 {
		start = 0
	}
	cellLength := s.CellLength()
	var endValue int
	if len(end) == 0 {
		endValue = cellLength
	} else {
		endValue = end[0]
		if endValue > cellLength {
			endValue = cellLength
		}
	}
	if start == 0 && endValue == cellLength {
		return s
	}
	if endValue <= start {
		return NewStrip(nil, 0)
	}
	cacheKey := stripCropKey{start: start, end: endValue}
	if s.cropCache == nil {
		s.cropCache = txpycompat.NewFIFOCache[stripCropKey, *Strip](16)
	}
	if cached, ok := s.cropCache.Get(cacheKey); ok {
		return cached
	}

	segments := s.Segments
	pos := 0
	outputSegments := make([]richcore.Segment, 0)
	var segment *richcore.Segment
	next := 0
	for ; next < len(segments); next++ {
		current := segments[next]
		endPos := pos + richcells.CellLen(current.Text)
		if endPos > start {
			_, after := richcore.SplitCells(current, start-pos)
			segment = &after
			next++
			break
		}
		pos = endPos
		currentCopy := current
		segment = &currentCopy
	}

	var strip *Strip
	switch {
	case start >= cellLength:
		strip = NewStrip(nil, 0)
	case endValue >= cellLength:
		// The end crop is the end of the segments, so we can collect all
		// remaining segments.
		if segment != nil && segment.Bool() {
			outputSegments = append(outputSegments, *segment)
		}
		outputSegments = append(outputSegments, segments[next:]...)
		strip = NewStrip(outputSegments, cellLength-start)
	default:
		pos = start
		for segment != nil {
			endPos := pos + richcells.CellLen(segment.Text)
			if endPos < endValue {
				outputSegments = append(outputSegments, *segment)
			} else {
				before, _ := richcore.SplitCells(*segment, endValue-pos)
				outputSegments = append(outputSegments, before)
				break
			}
			pos = endPos
			if next < len(segments) {
				current := segments[next]
				segment = &current
				next++
			} else {
				segment = nil
			}
		}
		strip = NewStrip(outputSegments, endValue-start)
	}
	s.cropCache.Set(cacheKey, strip)
	return strip
}

// Divide divides the strip into multiple smaller strips by cutting at the
// given (cell) indices (Python's Strip.divide). The result is cached.
func (s *Strip) Divide(cuts []int) []*Strip {
	cellLength := s.CellLength()
	filteredCuts := make([]int, 0, len(cuts))
	for _, cut := range cuts {
		if cut <= cellLength {
			filteredCuts = append(filteredCuts, cut)
		}
	}
	cacheKey := encodeStripCuts(filteredCuts)
	if s.divideCache == nil {
		s.divideCache = txpycompat.NewFIFOCache[string, []*Strip](4)
	}
	if cached, ok := s.divideCache.Get(cacheKey); ok {
		return cached
	}

	var strips []*Strip
	if len(filteredCuts) == 1 && filteredCuts[0] == cellLength {
		strips = []*Strip{s}
	} else {
		divided := richcore.Divide(s.Segments, filteredCuts)
		pos := 0
		strips = make([]*Strip, 0, len(filteredCuts))
		for index, cut := range filteredCuts {
			if index >= len(divided) {
				break
			}
			strips = append(strips, NewStrip(divided[index], cut-pos))
			pos = cut
		}
	}
	s.divideCache.Set(cacheKey, strips)
	return strips
}

// encodeStripCuts encodes a slice of ints into a cache key string.
func encodeStripCuts(cuts []int) string {
	if len(cuts) == 0 {
		return ""
	}
	var builder strings.Builder
	for index, cut := range cuts {
		if index != 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(cut))
	}
	return builder.String()
}

// ApplyStyle applies a style to the Strip (Python's Strip.apply_style). The
// result is cached.
func (s *Strip) ApplyStyle(style richstyle.Style) *Strip {
	if s.styleCache == nil {
		s.styleCache = txpycompat.NewFIFOCache[stripStyleKey, *Strip](16)
	}
	cacheKey := stripStyleKeyOf(&style)
	if cached, ok := s.styleCache.Get(cacheKey); ok {
		return cached
	}
	cellLength := s.CellLength()
	styledStrip := newStripWithCellLength(richcore.ApplyStyle(s.Segments, &style, nil), &cellLength)
	s.styleCache.Set(cacheKey, styledStrip)
	return styledStrip
}

// ApplyMeta applies meta information to all segments (Python's
// Strip.apply_meta).
func (s *Strip) ApplyMeta(meta map[string]any) *Strip {
	metaStyle := richstyle.StyleFromMeta(meta)
	return s.ApplyStyle(metaStyle)
}

// applyLinkStyle applies a link style to segments with "@click" meta (Python's
// Strip._apply_link_style).
func (s *Strip) ApplyLinkStyle(linkStyle richstyle.Style) *Strip {
	segments := make([]richcore.Segment, len(s.Segments))
	for index, segment := range s.Segments {
		text, style, control := segment.Text, segment.Style, segment.Control
		// Python's `if style` is false for both None and the null Style().
		if style == nil || style.IsNull() {
			segments[index] = richcore.Segment{Text: text}
			continue
		}
		newStyle := style
		if style.Meta != nil {
			if _, ok := style.Meta["@click"]; ok {
				combined := style.Add(&linkStyle)
				newStyle = &combined
			}
		}
		segments[index] = richcore.Segment{Text: text, Style: newStyle, Control: control}
	}
	return newStripWithCellLength(segments, s.CachedCellLength)
}

// StripRenderAnsi renders ANSI codes for a given style (Python's
// Strip.render_ansi classmethod).
//
// It returns a string of ANSI escape sequences to render the style (without
// the escape sequence wrapper).
func StripRenderAnsi(style richstyle.Style, colorSystem richcolor.ColorSystem) string {
	return style.GetAnsiCodes(colorSystem)
}

// StripRenderStyle renders a Rich style and text (Python's Strip.render_style
// classmethod). It returns text with ANSI escape sequences.
func StripRenderStyle(style richstyle.Style, text string, colorSystem richcolor.ColorSystem) string {
	ansi := style.GetAnsiCodes(colorSystem)
	output := text
	if ansi != "" {
		output = "\x1b[" + ansi + "m" + text + "\x1b[0m"
	}
	if style.Link != nil && *style.Link != "" {
		output = "\x1b]8;id=" + style.LinkID() + ";" + *style.Link + "\x1b\\" + output + "\x1b]8;;\x1b\\"
	}
	return output
}

// Render renders the strip into terminal sequences (Python's Strip.render).
// The result is cached.
func (s *Strip) Render(console richcore.Console) string {
	if s.RenderCache == nil {
		colorSystem := richcolor.ColorSystemTruecolor
		if console != nil {
			// Python: console._color_system or ColorSystem.TRUECOLOR.
			if system := console.ColorSystem(); system > 0 {
				colorSystem = system
			}
		}
		var builder strings.Builder
		for _, segment := range s.Segments {
			if segment.Style == nil {
				builder.WriteString(segment.Text)
			} else {
				builder.WriteString(StripRenderStyle(*segment.Style, segment.Text, colorSystem))
			}
		}
		rendered := builder.String()
		s.RenderCache = &rendered
	}
	return *s.RenderCache
}

// CropPad crops the strip to cellLength and adds optional padding (Python's
// Strip.crop_pad).
func (s *Strip) CropPad(cellLength, left, right int, style richstyle.Style) *Strip {
	var strip *Strip
	if cellLength != s.CellLength() {
		strip = s.AdjustCellLength(cellLength, style)
	} else {
		strip = s
	}
	if left == 0 && right == 0 {
		return strip
	}
	segments := make([]richcore.Segment, 0, len(strip.Segments)+2)
	if left != 0 {
		segments = append(segments, richcore.Segment{Text: StripRepeatSpaces(left), Style: &style})
	}
	segments = append(segments, strip.Segments...)
	if right != 0 {
		segments = append(segments, richcore.Segment{Text: StripRepeatSpaces(right), Style: &style})
	}
	return NewStrip(segments, cellLength+left+right)
}

// TextAlign aligns the strip to the given width (Python's Strip.text_align).
func (s *Strip) TextAlign(width int, align txcsstypes.AlignHorizontal) *Strip {
	nullStyle := richstyle.NullStyle()
	switch align {
	case txcsstypes.AlignHorizontalLeft:
		if s.CellLength() == width {
			return s
		}
		return NewStrip(
			LinePad(s.Segments, 0, width-s.CellLength(), nullStyle),
			width,
		)
	case txcsstypes.AlignHorizontalCenter:
		leftSpace := width - s.CellLength()
		if leftSpace < 0 {
			leftSpace = 0
		}
		leftSpace /= 2
		if s.CellLength() == width {
			return s
		}
		return NewStrip(
			LinePad(s.Segments, leftSpace, width-s.CellLength()-leftSpace, nullStyle),
			width,
		)
	case txcsstypes.AlignHorizontalRight:
		if s.CellLength() == width {
			return s
		}
		return NewStrip(
			LinePad(s.Segments, width-s.CellLength(), 0, nullStyle),
			width,
		)
	}
	return nil
}

// ApplyOffsets applies offsets used in text selection (Python's
// Strip.apply_offsets). The result is cached.
func (s *Strip) ApplyOffsets(x, y int) *Strip {
	cacheKey := stripOffsetKey{x: x, y: y}
	if s.offsetsCache == nil {
		s.offsetsCache = txpycompat.NewFIFOCache[stripOffsetKey, *Strip](4)
	}
	if cachedStrip, ok := s.offsetsCache.Get(cacheKey); ok {
		return cachedStrip
	}
	segments := make([]richcore.Segment, len(s.Segments))
	for index, segment := range s.Segments {
		text := segment.Text
		style := segment.Style
		offsetStyle := richstyle.StyleFromMeta(map[string]any{"offset": txgeom.Offset{X: x, Y: y}})
		var newStyle *richstyle.Style
		if style != nil {
			combined := style.Add(&offsetStyle)
			newStyle = &combined
		} else {
			newStyle = &offsetStyle
		}
		segments[index] = richcore.Segment{Text: text, Style: newStyle}
		x += utf8.RuneCountInString(text)
	}
	strip := newStripWithCellLength(segments, s.CachedCellLength)
	strip.RenderCache = s.RenderCache
	s.offsetsCache.Set(cacheKey, strip)
	return strip
}

// Repr returns the Python repr of the strip, e.g. "Strip([Segment('foo')], 3)"
// (Python's __rich_repr__).
func (s *Strip) Repr() string {
	parts := make([]string, len(s.Segments))
	for index, segment := range s.Segments {
		parts[index] = segment.Repr()
	}
	return "Strip([" + strings.Join(parts, ", ") + "], " + strconv.Itoa(s.CellLength()) + ")"
}

// String returns the Python repr of the strip.
func (s *Strip) String() string {
	return s.Repr()
}

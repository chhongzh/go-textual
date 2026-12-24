package geometry

// geometry.go is a Go port of textual/geometry.py.
//
// It provides terminal geometry primitives (Offset, Size, Region, Spacing) and
// the Shape helper used for text selection. All types are comparable value
// structs with exported fields matching the Python attribute names.

import (
	"errors"
	"fmt"
	"iter"
	"math"
	"strings"
)

// SpacingDimensions documents the valid ways in which spacing may be specified
// to SpacingUnpack. In Python this is a union of int and tuples of 1, 2, or 4
// integers; in Go it is expressed as a variadic int argument.
type SpacingDimensions = []int

// Clamp restricts a value to a given range.
//
// If value is less than the minimum, return the minimum.
// If value is greater than the maximum, return the maximum.
// Otherwise, return value.
//
// The minimum and maximum arguments may be given in reverse order.
func Clamp[T ~int | ~float64](value, minimum, maximum T) T {
	if minimum > maximum {
		// It is common for the min and max to be in non-intuitive order.
		// Rather than force the caller to get it right, it is simpler to handle it here.
		if value < maximum {
			return maximum
		}
		if value > minimum {
			return minimum
		}
		return value
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

// geomIntRange mirrors Python's range(start, stop) as an iter.Seq.
func GeomIntRange(start, stop int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := start; i < stop; i++ {
			if !yield(i) {
				return
			}
		}
	}
}

// geomAbsInt returns the absolute value of v.
func geomAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Offset is a cell offset defined by x and y coordinates.
//
// Offsets are typically relative to the top left of the terminal or other container.
//
// Textual prefers the names x and y, but you could consider x to be the column and
// y to be the row.
//
// Offsets support addition, subtraction, multiplication, and negation.
type Offset struct {
	X int // Offset in the x-axis (horizontal).
	Y int // Offset in the y-axis (vertical).
}

// IsOrigin reports whether the offset is at (0, 0).
func (o Offset) IsOrigin() bool {
	return o.X == 0 && o.Y == 0
}

// IsZero reports whether the offset is at (0, 0), mirroring Python's bool(offset)
// which is False only for the origin.
func (o Offset) IsZero() bool {
	return o.X == 0 && o.Y == 0
}

// Clamped returns this offset with x and y restricted to values above zero.
func (o Offset) Clamped() Offset {
	x, y := o.X, o.Y
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return Offset{x, y}
}

// Transpose returns x and y, in reverse order, i.e. (y, x).
func (o Offset) Transpose() (int, int) {
	return o.Y, o.X
}

// Add returns the sum of this offset and another offset.
func (o Offset) Add(other Offset) Offset {
	return Offset{o.X + other.X, o.Y + other.Y}
}

// Sub returns the difference between this offset and another offset.
func (o Offset) Sub(other Offset) Offset {
	return Offset{o.X - other.X, o.Y - other.Y}
}

// Mul returns this offset scaled by an integer factor.
func (o Offset) Mul(factor int) Offset {
	return Offset{o.X * factor, o.Y * factor}
}

// MulFloat returns this offset scaled by a floating point factor, truncating
// each component toward zero (matching Python's int(x * other)).
func (o Offset) MulFloat(factor float64) Offset {
	return Offset{int(float64(o.X) * factor), int(float64(o.Y) * factor)}
}

// Scale multiplies each component by a separate factor (Python's tuple
// multiplication form: offset * (sx, sy)).
func (o Offset) Scale(x, y int) Offset {
	return Offset{o.X * x, o.Y * y}
}

// Negate returns the offset with both components negated.
func (o Offset) Negate() Offset {
	return Offset{-o.X, -o.Y}
}

// Blend calculates a new offset on a line between this offset and a destination
// offset.
//
// destination is the point where factor would be 1.0; factor is a value between
// 0 and 1.0.
func (o Offset) Blend(destination Offset, factor float64) Offset {
	x1, y1 := o.X, o.Y
	x2, y2 := destination.X, destination.Y
	return Offset{
		int(float64(x1) + float64(x2-x1)*factor),
		int(float64(y1) + float64(y2-y1)*factor),
	}
}

// GetDistanceTo gets the distance to another offset.
func (o Offset) GetDistanceTo(other Offset) float64 {
	dx := float64(other.X - o.X)
	dy := float64(other.Y - o.Y)
	return math.Sqrt(dx*dx + dy*dy)
}

// DistanceTo is an alias for GetDistanceTo.
func (o Offset) DistanceTo(other Offset) float64 {
	return o.GetDistanceTo(other)
}

// Clamp clamps the offset to fit within a rectangle of width x height.
func (o Offset) Clamp(width, height int) Offset {
	return Offset{Clamp(o.X, 0, width-1), Clamp(o.Y, 0, height-1)}
}

// String returns the Python-style representation of the offset.
func (o Offset) String() string {
	return fmt.Sprintf("Offset(x=%d, y=%d)", o.X, o.Y)
}

// Size represents the dimensions (width and height) of a rectangular region.
type Size struct {
	Width  int // The width in cells.
	Height int // The height in cells.
}

// IsZero reports whether the size has zero area, mirroring Python's bool(size)
// which is False when width * height == 0.
func (s Size) IsZero() bool {
	return s.Width*s.Height == 0
}

// IsEmpty is an alias for IsZero.
func (s Size) IsEmpty() bool {
	return s.IsZero()
}

// Area returns the area occupied by a region of this size.
func (s Size) Area() int {
	return s.Width * s.Height
}

// Region returns a region of the same size, at the origin.
func (s Size) Region() Region {
	return Region{0, 0, s.Width, s.Height}
}

// LineRange returns an iterator covering values between 0 and height
// (equivalent to Python's range(size.height)).
func (s Size) LineRange() iter.Seq[int] {
	return GeomIntRange(0, s.Height)
}

// WithWidth gets a new Size with just the width changed.
func (s Size) WithWidth(width int) Size {
	return Size{width, s.Height}
}

// WithHeight gets a new Size with just the height changed.
func (s Size) WithHeight(height int) Size {
	return Size{s.Width, height}
}

// Add returns a new size with the dimensions added, clamped below at zero.
func (s Size) Add(other Size) Size {
	return Size{
		max(0, s.Width+other.Width),
		max(0, s.Height+other.Height),
	}
}

// Sub returns a new size with the dimensions subtracted, clamped below at zero.
func (s Size) Sub(other Size) Size {
	return Size{
		max(0, s.Width-other.Width),
		max(0, s.Height-other.Height),
	}
}

// Contains reports whether the point (x, y) is in the area defined by the size.
func (s Size) Contains(x, y int) bool {
	return s.Width > x && x >= 0 && s.Height > y && y >= 0
}

// ContainsPoint reports whether the point is in the area defined by the size.
func (s Size) ContainsPoint(point Offset) bool {
	return s.Contains(point.X, point.Y)
}

// ClampOffset clamps an offset to fit within the width x height.
func (s Size) ClampOffset(offset Offset) Offset {
	return offset.Clamp(s.Width, s.Height)
}

// String returns the Python-style representation of the size.
func (s Size) String() string {
	return fmt.Sprintf("Size(width=%d, height=%d)", s.Width, s.Height)
}

// Region defines a rectangular region.
//
// A Region consists of a coordinate (x and y) and dimensions (width and height).
// The right and bottom edges are exclusive (x + width, y + height).
type Region struct {
	X      int // Offset in the x-axis (horizontal).
	Y      int // Offset in the y-axis (vertical).
	Width  int // The width of the region.
	Height int // The height of the region.
}

// ErrEmptyUnion is returned by RegionFromUnion when no regions are supplied.
//
//nolint:staticcheck,revive // mirrors Python rich's "At least one region expected" message
var ErrEmptyUnion = errors.New("At least one region expected")

// RegionFromUnion creates a Region from the union of other regions.
//
// It returns ErrEmptyUnion if regions is empty (Python raises ValueError).
func RegionFromUnion(regions []Region) (Region, error) {
	if len(regions) == 0 {
		return Region{}, ErrEmptyUnion
	}
	minX, minY := math.MaxInt, math.MaxInt
	maxX, maxY := math.MinInt, math.MinInt
	for _, region := range regions {
		minX = min(minX, region.X)
		minY = min(minY, region.Y)
		maxX = max(maxX, region.Right())
		maxY = max(maxY, region.Bottom())
	}
	return Region{minX, minY, maxX - minX, maxY - minY}, nil
}

// RegionFromCorners constructs a Region from the top left and bottom right
// corners.
func RegionFromCorners(x1, y1, x2, y2 int) Region {
	return Region{x1, y1, x2 - x1, y2 - y1}
}

// RegionFromOffset creates a region from an offset and a size.
func RegionFromOffset(offset Offset, size Size) Region {
	return Region{offset.X, offset.Y, size.Width, size.Height}
}

// GetScrollToVisible calculates the smallest offset required to translate a
// window (the receiver) so that it contains another region.
//
// This method is used to calculate the required offset to scroll something into
// view. If top is true, the region is scrolled to the top of the window.
func (r Region) GetScrollToVisible(region Region, top bool) Offset {
	if r.ContainsRegion(region) && !top {
		// Region is already inside the window, so no need to move it.
		return NullOffset
	}

	windowLeft, windowTop, windowRight, windowBottom := r.Corners()
	region = region.CropSize(r.Size())
	left, regionTop, right, bottom := region.Corners()
	var deltaX, deltaY int

	if windowRight <= left || left < windowLeft ||
		windowRight <= right || right < windowLeft {
		// The region does not fit.
		// The window needs to scroll on the X axis to bring region into view.
		a := left - windowLeft
		b := left - (windowRight - region.Width)
		deltaX = a
		if geomAbsInt(b) < geomAbsInt(a) {
			deltaX = b
		}
	}

	if top {
		deltaY = regionTop - windowTop
	} else if windowBottom <= regionTop || regionTop < windowTop ||
		windowBottom <= bottom || bottom < windowTop {
		// The window needs to scroll on the Y axis to bring region into view.
		a := regionTop - windowTop
		b := regionTop - (windowBottom - region.Height)
		deltaY = a
		if geomAbsInt(b) < geomAbsInt(a) {
			deltaY = b
		}
	}
	return Offset{deltaX, deltaY}
}

// IsZero reports whether the region has no area, mirroring Python's bool(region)
// which is False when width * height <= 0.
func (r Region) IsZero() bool {
	return r.Width*r.Height <= 0
}

// IsEmpty is an alias for IsZero.
func (r Region) IsEmpty() bool {
	return r.IsZero()
}

// ColumnSpan returns the start and end columns (x coordinates) in this region.
// The end value is exclusive.
func (r Region) ColumnSpan() (int, int) {
	return r.X, r.X + r.Width
}

// LineSpan returns the start and end lines (y coordinates) in this region.
// The end value is exclusive.
func (r Region) LineSpan() (int, int) {
	return r.Y, r.Y + r.Height
}

// Right returns the maximum X value (non inclusive).
func (r Region) Right() int {
	return r.X + r.Width
}

// Bottom returns the maximum Y value (non inclusive).
func (r Region) Bottom() int {
	return r.Y + r.Height
}

// Area returns the area under the region.
func (r Region) Area() int {
	return r.Width * r.Height
}

// Offset returns the top left corner of the region.
func (r Region) Offset() Offset {
	return Offset{r.X, r.Y}
}

// Center returns the center of the region.
//
// Note that this does not return an Offset, because the center may not be an
// integer coordinate.
func (r Region) Center() (float64, float64) {
	return float64(r.X) + float64(r.Width)/2.0, float64(r.Y) + float64(r.Height)/2.0
}

// BottomLeft returns the bottom left offset of the region.
func (r Region) BottomLeft() Offset {
	return Offset{r.X, r.Y + r.Height}
}

// TopRight returns the top right offset of the region.
func (r Region) TopRight() Offset {
	return Offset{r.X + r.Width, r.Y}
}

// BottomRight returns the bottom right offset of the region.
func (r Region) BottomRight() Offset {
	return Offset{r.X + r.Width, r.Y + r.Height}
}

// BottomRightInclusive returns the bottom right corner of the region, within its
// boundaries.
func (r Region) BottomRightInclusive() Offset {
	return Offset{r.X + r.Width - 1, r.Y + r.Height - 1}
}

// Size returns the size of the region.
func (r Region) Size() Size {
	return Size{r.Width, r.Height}
}

// Corners returns the top left and bottom right coordinates as four integers:
// x, y, x+width, y+height.
func (r Region) Corners() (int, int, int, int) {
	return r.X, r.Y, r.X + r.Width, r.Y + r.Height
}

// ColumnRange returns an iterator for X coordinates (Python's
// range(x, x + width)).
func (r Region) ColumnRange() iter.Seq[int] {
	return GeomIntRange(r.X, r.X+r.Width)
}

// LineRange returns an iterator for Y coordinates (Python's
// range(y, y + height)).
func (r Region) LineRange() iter.Seq[int] {
	return GeomIntRange(r.Y, r.Y+r.Height)
}

// ResetOffset returns a region of the same size at (0, 0).
func (r Region) ResetOffset() Region {
	return Region{0, 0, r.Width, r.Height}
}

// Add returns a new region shifted by an offset (Python's region + offset).
func (r Region) Add(offset Offset) Region {
	return Region{r.X + offset.X, r.Y + offset.Y, r.Width, r.Height}
}

// Sub returns a new region shifted by the negation of an offset (Python's
// region - offset).
func (r Region) Sub(offset Offset) Region {
	return Region{r.X - offset.X, r.Y - offset.Y, r.Width, r.Height}
}

// GetSpacingBetween gets spacing between two regions.
//
// The returned spacing is such that subtracting it from r produces region.
func (r Region) GetSpacingBetween(region Region) Spacing {
	return Spacing{
		Top:    region.Y - r.Y,
		Right:  r.Right() - region.Right(),
		Bottom: r.Bottom() - region.Bottom(),
		Left:   region.X - r.X,
	}
}

// AtOffset gets a new Region with the same size at a given offset.
func (r Region) AtOffset(offset Offset) Region {
	return Region{offset.X, offset.Y, r.Width, r.Height}
}

// CropSize gets a region with the same offset, with a size no larger than size.
func (r Region) CropSize(size Size) Region {
	return Region{r.X, r.Y, min(r.Width, size.Width), min(r.Height, size.Height)}
}

// Expand increases the size of the region by adding a border.
func (r Region) Expand(size Size) Region {
	return Region{
		r.X - size.Width,
		r.Y - size.Height,
		r.Width + size.Width*2,
		r.Height + size.Height*2,
	}
}

// Overlaps reports whether another region overlaps this region, i.e. whether
// the two regions share any cells.
func (r Region) Overlaps(other Region) bool {
	x, y, x2, y2 := r.Corners()
	ox, oy, ox2, oy2 := other.Corners()
	return ((x2 > ox && ox >= x) || (x2 > ox2 && ox2 > x) || (ox < x && ox2 >= x2)) &&
		((y2 > oy && oy >= y) || (y2 > oy2 && oy2 > y) || (oy < y && oy2 >= y2))
}

// Contains reports whether the point (x, y) is in the region.
func (r Region) Contains(x, y int) bool {
	return (r.X+r.Width > x && x >= r.X) && (r.Y+r.Height > y && y >= r.Y)
}

// ContainsPoint reports whether the point is in the region.
func (r Region) ContainsPoint(point Offset) bool {
	x1, y1, x2, y2 := r.Corners()
	return (x2 > point.X && point.X >= x1) && (y2 > point.Y && point.Y >= y1)
}

// ContainsRegion reports whether a region is entirely contained within this
// region.
func (r Region) ContainsRegion(other Region) bool {
	x1, y1, x2, y2 := r.Corners()
	ox, oy, ox2, oy2 := other.Corners()
	return (x2 >= ox && ox >= x1) &&
		(y2 >= oy && oy >= y1) &&
		(x2 >= ox2 && ox2 >= x1) &&
		(y2 >= oy2 && oy2 >= y1)
}

// Translate moves the offset of the Region by the given offset.
func (r Region) Translate(offset Offset) Region {
	return Region{r.X + offset.X, r.Y + offset.Y, r.Width, r.Height}
}

// Clip clips this region to fit within width, height.
func (r Region) Clip(width, height int) Region {
	x1, y1, x2, y2 := r.Corners()
	return RegionFromCorners(
		Clamp(x1, 0, width),
		Clamp(y1, 0, height),
		Clamp(x2, 0, width),
		Clamp(y2, 0, height),
	)
}

// Grow grows a region by adding spacing.
//
// margin is applied in the order top, right, bottom, left via its fields.
func (r Region) Grow(margin Spacing) Region {
	if margin.IsZero() {
		return r
	}
	return Region{
		X:      r.X - margin.Left,
		Y:      r.Y - margin.Top,
		Width:  max(0, r.Width+margin.Left+margin.Right),
		Height: max(0, r.Height+margin.Top+margin.Bottom),
	}
}

// Shrink shrinks a region by subtracting spacing.
func (r Region) Shrink(margin Spacing) Region {
	if margin.IsZero() {
		return r
	}
	return Region{
		X:      r.X + margin.Left,
		Y:      r.Y + margin.Top,
		Width:  max(0, r.Width-(margin.Left+margin.Right)),
		Height: max(0, r.Height-(margin.Top+margin.Bottom)),
	}
}

// Intersection gets the overlapping portion of the two regions.
func (r Region) Intersection(region Region) Region {
	// Unrolled because this method is used a lot.
	x1, y1, w1, h1 := r.X, r.Y, r.Width, r.Height
	cx1, cy1, w2, h2 := region.X, region.Y, region.Width, region.Height
	x2 := x1 + w1
	y2 := y1 + h1
	cx2 := cx1 + w2
	cy2 := cy1 + h2

	var rx1, rx2, ry1, ry2 int
	rx1 = regionClampAxis(x1, cx1, cx2)
	ry1 = regionClampAxis(y1, cy1, cy2)
	rx2 = regionClampAxis(x2, cx1, cx2)
	ry2 = regionClampAxis(y2, cy1, cy2)
	return Region{rx1, ry1, rx2 - rx1, ry2 - ry1}
}

// regionClampAxis mirrors the nested conditional expression used by Python's
// Region.intersection: value if low <= value <= high, else the nearest bound.
func regionClampAxis(value, low, high int) int {
	switch {
	case value > high:
		return high
	case value < low:
		return low
	default:
		return value
	}
}

// Union gets the smallest region that contains both regions.
func (r Region) Union(region Region) Region {
	x1, y1, x2, y2 := r.Corners()
	ox1, oy1, ox2, oy2 := region.Corners()
	return RegionFromCorners(
		min(x1, ox1),
		min(y1, oy1),
		max(x2, ox2),
		max(y2, oy2),
	)
}

// Split splits a region into 4 from the given x and y offsets (cuts).
//
// cutX is the offset from r.X where the cut should be made; if negative, the cut
// is taken from the right edge. cutY is the offset from r.Y where the cut should
// be made; if negative, the cut is taken from the lower edge.
//
// The returned regions are ordered: top-left, top-right, bottom-left,
// bottom-right, and add up to the original region.
func (r Region) Split(cutX, cutY int) (Region, Region, Region, Region) {
	x, y, width, height := r.X, r.Y, r.Width, r.Height
	if cutX < 0 {
		cutX = width + cutX
	}
	if cutY < 0 {
		cutY = height + cutY
	}
	return Region{x, y, cutX, cutY},
		Region{x + cutX, y, width - cutX, cutY},
		Region{x, y + cutY, cutX, height - cutY},
		Region{x + cutX, y + cutY, width - cutX, height - cutY}
}

// SplitVertical splits a region into two, from a given x offset.
//
// cut is an offset from r.X where the cut should be made. If cut is negative, it
// is taken from the right edge.
func (r Region) SplitVertical(cut int) (Region, Region) {
	x, y, width, height := r.X, r.Y, r.Width, r.Height
	if cut < 0 {
		cut = width + cut
	}
	return Region{x, y, cut, height},
		Region{x + cut, y, width - cut, height}
}

// SplitHorizontal splits a region into two, from a given y offset.
//
// cut is an offset from r.Y where the cut should be made. May be negative, for
// the offset to start from the lower edge.
func (r Region) SplitHorizontal(cut int) (Region, Region) {
	x, y, width, height := r.X, r.Y, r.Width, r.Height
	if cut < 0 {
		cut = height + cut
	}
	return Region{x, y, width, cut},
		Region{x, y + cut, width, height - cut}
}

// TranslateInside translates this region so it fits within a container.
//
// This ensures that there is as little overlap as possible. The top left of the
// returned region is guaranteed to be within the container. Translation may be
// enabled or disabled per axis.
func (r Region) TranslateInside(container Region, xAxis, yAxis bool) Region {
	x := r.X
	y := r.Y
	if xAxis {
		x = max(min(x, container.X+container.Width-r.Width), container.X)
	}
	if yAxis {
		y = max(min(y, container.Y+container.Height-r.Height), container.Y)
	}
	return Region{x, y, r.Width, r.Height}
}

// Inflect inflects a region around one or both axes.
//
// xAxis and yAxis define which direction to move the region: a positive value
// moves the region right or down, a negative value moves it left or up, and a
// value of 0 leaves that axis unmodified. If a margin is provided, it adds space
// between the resulting region (maximum of two edges, not the total).
//
// Use InflectDefault for Python's default axes (+1, +1).
func (r Region) Inflect(xAxis, yAxis int, margin Spacing) Region {
	x, y, width, height := r.X, r.Y, r.Width, r.Height
	if xAxis != 0 {
		x += (width + margin.MaxWidth()) * xAxis
	}
	if yAxis != 0 {
		y += (height + margin.MaxHeight()) * yAxis
	}
	return Region{x, y, width, height}
}

// InflectDefault inflects the region in the positive direction on both axes,
// equivalent to Python's region.inflect(margin=margin) with default axes.
func (r Region) InflectDefault(margin Spacing) Region {
	return r.Inflect(1, 1, margin)
}

// ConstrainAxis selects the constraint method applied along an axis.
type ConstrainAxis string

const (
	// ConstrainNone leaves the axis unconstrained.
	ConstrainNone ConstrainAxis = "none"
	// ConstrainInside translates the region to stay inside the container.
	ConstrainInside ConstrainAxis = "inside"
	// ConstrainInflect reflects the region into the container if it does not fit.
	ConstrainInflect ConstrainAxis = "inflect"
)

// geomCompareSpan compares a span with a container.
//
// It returns 0 if the span fits, -1 if it is less than the container, otherwise
// +1.
func geomCompareSpan(spanStart, spanEnd, containerStart, containerEnd int) int {
	if spanStart >= containerStart && spanEnd <= containerEnd {
		return 0
	}
	if spanStart < containerStart {
		return -1
	}
	return 1
}

// Constrain constrains a region to fit within a container, using different
// methods per axis.
//
// constrainX and constrainY are one of ConstrainNone, ConstrainInside, or
// ConstrainInflect. margin is the margin to maintain around the region, and
// container is the region to constrain to.
func (r Region) Constrain(constrainX, constrainY ConstrainAxis, margin Spacing, container Region) Region {
	marginRegion := r.Grow(margin)
	region := r

	// Apply any inflected constraints.
	if constrainX == ConstrainInflect || constrainY == ConstrainInflect {
		var xAxis, yAxis int
		if constrainX == ConstrainInflect {
			xAxis = -geomCompareSpan(
				marginRegion.X,
				marginRegion.Right(),
				container.X,
				container.Right(),
			)
		}
		if constrainY == ConstrainInflect {
			yAxis = -geomCompareSpan(
				marginRegion.Y,
				marginRegion.Bottom(),
				container.Y,
				container.Bottom(),
			)
		}
		region = region.Inflect(xAxis, yAxis, margin)
	}

	// Apply translate-inside constraints.
	// Note this is also applied if a previous inflect constraint has been
	// applied, so that the origin is always inside the container.
	region = region.TranslateInside(
		container.Shrink(margin),
		constrainX != ConstrainNone,
		constrainY != ConstrainNone,
	)
	return region
}

// String returns the Python-style representation of the region.
func (r Region) String() string {
	return fmt.Sprintf("Region(x=%d, y=%d, width=%d, height=%d)", r.X, r.Y, r.Width, r.Height)
}

// Spacing stores spacing around a widget, such as padding and border.
//
// Spacing is defined by four integers for the space at the top, right, bottom,
// and left of a region.
type Spacing struct {
	Top    int // Space from the top of a region.
	Right  int // Space from the right of a region.
	Bottom int // Space from the bottom of a region.
	Left   int // Space from the left of a region.
}

// IsZero reports whether all spacing values are zero, mirroring Python's
// bool(spacing).
func (s Spacing) IsZero() bool {
	return s == Spacing{}
}

// IsEmpty is an alias for IsZero.
func (s Spacing) IsEmpty() bool {
	return s.IsZero()
}

// Width returns the total space in the x axis.
func (s Spacing) Width() int {
	return s.Left + s.Right
}

// Height returns the total space in the y axis.
func (s Spacing) Height() int {
	return s.Top + s.Bottom
}

// MaxWidth returns the space between regions in the X direction if margins
// overlap, i.e. max(left, right).
func (s Spacing) MaxWidth() int {
	if s.Left > s.Right {
		return s.Left
	}
	return s.Right
}

// MaxHeight returns the space between regions in the Y direction if margins
// overlap, i.e. max(top, bottom).
func (s Spacing) MaxHeight() int {
	if s.Top > s.Bottom {
		return s.Top
	}
	return s.Bottom
}

// TopLeft returns a pair of integers for the left and top space.
func (s Spacing) TopLeft() (int, int) {
	return s.Left, s.Top
}

// BottomRight returns a pair of integers for the right and bottom space.
func (s Spacing) BottomRight() (int, int) {
	return s.Right, s.Bottom
}

// Totals returns a pair of integers for the total horizontal and vertical
// space.
func (s Spacing) Totals() (int, int) {
	return s.Left + s.Right, s.Top + s.Bottom
}

// CSS returns a string containing the spacing in CSS format.
//
// For example: "1" or "2 4" or "4 2 8 2".
func (s Spacing) CSS() string {
	if s.Top == s.Right && s.Right == s.Bottom && s.Bottom == s.Left {
		return fmt.Sprintf("%d", s.Top)
	}
	if s.Top == s.Bottom && s.Right == s.Left {
		return fmt.Sprintf("%d %d", s.Top, s.Right)
	}
	return fmt.Sprintf("%d %d %d %d", s.Top, s.Right, s.Bottom, s.Left)
}

// SpacingUnpack unpacks padding specified in CSS style.
//
// values may contain a single integer, or 1, 2, or 4 integers (matching
// Python's Spacing.unpack). It returns an error if the count is invalid.
func SpacingUnpack(values ...int) (Spacing, error) {
	switch len(values) {
	case 1:
		pad := values[0]
		return Spacing{pad, pad, pad, pad}, nil
	case 2:
		top, right := values[0], values[1]
		return Spacing{top, right, top, right}, nil
	case 4:
		return Spacing{values[0], values[1], values[2], values[3]}, nil
	default:
		return Spacing{}, fmt.Errorf(
			"1, 2 or 4 integers required for spacing properties; %d given",
			len(values),
		)
	}
}

// SpacingVertical constructs a Spacing with a given amount of spacing on
// vertical edges, and no horizontal spacing.
func SpacingVertical(amount int) Spacing {
	return Spacing{amount, 0, amount, 0}
}

// SpacingHorizontal constructs a Spacing with a given amount of spacing on
// horizontal edges, and no vertical spacing.
func SpacingHorizontal(amount int) Spacing {
	return Spacing{0, amount, 0, amount}
}

// SpacingAll constructs a Spacing with a given amount of spacing on all edges.
func SpacingAll(amount int) Spacing {
	return Spacing{amount, amount, amount, amount}
}

// Add returns the component-wise sum of two spacings.
func (s Spacing) Add(other Spacing) Spacing {
	return Spacing{
		s.Top + other.Top,
		s.Right + other.Right,
		s.Bottom + other.Bottom,
		s.Left + other.Left,
	}
}

// Sub returns the component-wise difference of two spacings.
func (s Spacing) Sub(other Spacing) Spacing {
	return Spacing{
		s.Top - other.Top,
		s.Right - other.Right,
		s.Bottom - other.Bottom,
		s.Left - other.Left,
	}
}

// GrowMaximum grows spacing with a maximum: each value is the maximum of the
// two corresponding values.
func (s Spacing) GrowMaximum(other Spacing) Spacing {
	return Spacing{
		max(s.Top, other.Top),
		max(s.Right, other.Right),
		max(s.Bottom, other.Bottom),
		max(s.Left, other.Left),
	}
}

// String returns the Python-style representation of the spacing.
func (s Spacing) String() string {
	return fmt.Sprintf("Spacing(top=%d, right=%d, bottom=%d, left=%d)", s.Top, s.Right, s.Bottom, s.Left)
}

// Shape is an arbitrary shape defined by a sequence of regions.
//
// This class currently exists to filter widgets within a shape defined when the
// user is selecting text.
type Shape struct {
	regions []Region
	bounds  Region
}

// NewShape creates a Shape from regions.
//
// The zero value of Shape is also a valid (empty) shape.
func NewShape(regions []Region) Shape {
	shape := Shape{regions: append([]Region(nil), regions...)}
	if len(shape.regions) > 0 {
		shape.bounds, _ = RegionFromUnion(shape.regions)
	} else {
		shape.bounds = NullRegion
	}
	return shape
}

// IsZero reports whether the shape's bounds have no area, mirroring Python's
// bool(shape).
func (s Shape) IsZero() bool {
	return s.bounds.Width*s.bounds.Height <= 0
}

// IsEmpty is an alias for IsZero.
func (s Shape) IsEmpty() bool {
	return s.IsZero()
}

// Regions returns the regions in the shape.
func (s Shape) Regions() []Region {
	return append([]Region(nil), s.regions...)
}

// Bounds returns a region that encloses the shape.
func (s Shape) Bounds() Region {
	return s.bounds
}

// Area returns the number of cells covered by the shape.
//
// Note: this does not account for overlapping regions (matching Python).
func (s Shape) Area() int {
	total := 0
	for _, region := range s.regions {
		total += region.Area()
	}
	return total
}

// Draw builds a string with a 2D grid of results from ContainsPoint.
//
// This is a debugging aid (do not use in production).
func (s Shape) Draw(size Size) string {
	var builder strings.Builder
	for y := 0; y < size.Height; y++ {
		if y > 0 {
			builder.WriteByte('\n')
		}
		for x := 0; x < size.Width; x++ {
			if s.ContainsPoint(Offset{x, y}) {
				builder.WriteByte('X')
			} else {
				builder.WriteByte('.')
			}
		}
	}
	return builder.String()
}

// ShapeSelectionBounds gets a shape that would be constructed by a user
// selecting text between two points.
//
// The shape looks something like this:
//
//	    XXXXXXXXXX <- top
//	XXXXXXXXXXXXXX
//	XXXXXXXXXXXXXX <- middle
//	XXXXXXXXXXXXXX
//	XXXXXXXXX      <- bottom
func ShapeSelectionBounds(container Region, start, end Offset) Shape {
	if start.Y > end.Y || (start.Y == end.Y && start.X > end.X) {
		start, end = end, start
	}
	startX, startY := start.X, start.Y
	endX, endY := end.X, end.Y

	// Special case where start and end offsets are on the edges, and the shape
	// becomes a single region.
	if startX == container.X && endX == container.Right() {
		return NewShape([]Region{{
			container.X,
			startY,
			container.Width,
			endY - startY + 1,
		}})
	}

	// Simple case: all on one line.
	if startY == endY {
		return NewShape([]Region{{
			startX,
			startY,
			endX - startX,
			1,
		}})
	}

	// Shape is on two or more lines.
	regions := []Region{{
		// top
		startX,
		startY,
		container.Right() - startX,
		1,
	}}
	if endY-startY > 1 {
		// We need a middle region between the top and the bottom.
		regions = append(regions, Region{
			container.X,
			startY + 1,
			container.Width,
			endY - startY - 1,
		})
	}
	// bottom
	regions = append(regions, Region{
		container.X,
		endY,
		endX - container.X,
		1,
	})
	return NewShape(regions)
}

// Overlaps reports whether any part of the shape overlaps the region.
func (s Shape) Overlaps(region Region) bool {
	for _, shapeRegion := range s.regions {
		if shapeRegion.Overlaps(region) {
			return true
		}
	}
	return false
}

// ContainsPoint reports whether the given offset is within the shape.
func (s Shape) ContainsPoint(offset Offset) bool {
	for _, region := range s.regions {
		if region.ContainsPoint(offset) {
			return true
		}
	}
	return false
}

// Hash returns a hash of the shape's regions (mirroring Python's __hash__ over
// the regions tuple).
func (s Shape) Hash() uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value int) {
		h ^= uint64(value) //nolint:gosec // negative values wrap deterministically into the hash
		h *= prime64
	}
	for _, region := range s.regions {
		mix(region.X)
		mix(region.Y)
		mix(region.Width)
		mix(region.Height)
	}
	return h
}

// String returns a debug representation of the shape.
func (s Shape) String() string {
	var builder strings.Builder
	builder.WriteString("Shape(regions=[")
	for index, region := range s.regions {
		if index > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString(region.String())
	}
	builder.WriteString("])")
	return builder.String()
}

// Geometry constants.
var (
	// NullOffset is an Offset constant for (0, 0).
	NullOffset = Offset{0, 0}
	// NullRegion is a Region constant for a null region (at the origin, with
	// both width and height set to zero).
	NullRegion = Region{0, 0, 0, 0}
	// NullSize is a Size constant for a null size (with zero area).
	NullSize = Size{0, 0}
	// NullSpacing is a Spacing constant for no space.
	NullSpacing = Spacing{0, 0, 0, 0}
)

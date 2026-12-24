package textual

// Compatibility facade for package geometry.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// Clamp restricts a value to a given range.
//
// If value is less than the minimum, return the minimum.
// If value is greater than the maximum, return the maximum.
// Otherwise, return value.
//
// The minimum and maximum arguments may be given in reverse order.
func Clamp[T ~int | ~float64](value, minimum, maximum T) T {
	return txgeom.Clamp[T](value, minimum, maximum)
}

// ConstrainAxis selects the constraint method applied along an axis.
type ConstrainAxis = txgeom.ConstrainAxis

// ConstrainInflect reflects the region into the container if it does not fit.
const ConstrainInflect = txgeom.ConstrainInflect

// ConstrainInside translates the region to stay inside the container.
const ConstrainInside = txgeom.ConstrainInside

// ConstrainNone leaves the axis unconstrained.
const ConstrainNone = txgeom.ConstrainNone

// Coordinate is an object representing a row/column coordinate within a grid
// (Python's Coordinate NamedTuple, used by DataTable).
type Coordinate = txgeom.Coordinate

// ErrEmptyUnion is returned by RegionFromUnion when no regions are supplied.
var ErrEmptyUnion = txgeom.ErrEmptyUnion

// GridCoordinate is a grid coordinate (Python's tuple[int, int]): [0] is the
// x grid index and [1] is the y grid index.
type GridCoordinate = txgeom.GridCoordinate

// MapGeometry defines the absolute location of a Widget (Python's
// MapGeometry NamedTuple).
type MapGeometry = txgeom.MapGeometry

// NewCoordinate creates a Coordinate.
var NewCoordinate = txgeom.NewCoordinate

// NewShape creates a Shape from regions.
//
// The zero value of Shape is also a valid (empty) shape.
var NewShape = txgeom.NewShape

// NewSpatialMap creates a SpatialMap with the given grid size (Python's
// SpatialMap(grid_width=100, grid_height=20)).
//
// The grid size arguments are optional: with no arguments the default
// (100, 20) is used; with one argument the height defaults to 20.
func NewSpatialMap[T comparable](gridSize ...int) *SpatialMap[T] {
	return txgeom.NewSpatialMap[T](gridSize...)
}

// NullOffset is an Offset constant for (0, 0).
var NullOffset = txgeom.NullOffset

// NullRegion is a Region constant for a null region (at the origin, with
// both width and height set to zero).
var NullRegion = txgeom.NullRegion

// NullSize is a Size constant for a null size (with zero area).
var NullSize = txgeom.NullSize

// NullSpacing is a Spacing constant for no space.
var NullSpacing = txgeom.NullSpacing

// Offset is a cell offset defined by x and y coordinates.
//
// Offsets are typically relative to the top left of the terminal or other container.
//
// Textual prefers the names x and y, but you could consider x to be the column and
// y to be the row.
//
// Offsets support addition, subtraction, multiplication, and negation.
type Offset = txgeom.Offset

// PaintOrder is a painting order triple (Python's tuple[int, int, int]).
type PaintOrder = txgeom.PaintOrder

// Region defines a rectangular region.
//
// A Region consists of a coordinate (x and y) and dimensions (width and height).
// The right and bottom edges are exclusive (x + width, y + height).
type Region = txgeom.Region

// RegionFromCorners constructs a Region from the top left and bottom right
// corners.
var RegionFromCorners = txgeom.RegionFromCorners

// RegionFromOffset creates a region from an offset and a size.
var RegionFromOffset = txgeom.RegionFromOffset

// RegionFromUnion creates a Region from the union of other regions.
//
// It returns ErrEmptyUnion if regions is empty (Python raises ValueError).
var RegionFromUnion = txgeom.RegionFromUnion

// Shape is an arbitrary shape defined by a sequence of regions.
//
// This class currently exists to filter widgets within a shape defined when the
// user is selecting text.
type Shape = txgeom.Shape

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
var ShapeSelectionBounds = txgeom.ShapeSelectionBounds

// Size represents the dimensions (width and height) of a rectangular region.
type Size = txgeom.Size

// Spacing stores spacing around a widget, such as padding and border.
//
// Spacing is defined by four integers for the space at the top, right, bottom,
// and left of a region.
type Spacing = txgeom.Spacing

// SpacingAll constructs a Spacing with a given amount of spacing on all edges.
var SpacingAll = txgeom.SpacingAll

// SpacingDimensions documents the valid ways in which spacing may be specified
// to SpacingUnpack. In Python this is a union of int and tuples of 1, 2, or 4
// integers; in Go it is expressed as a variadic int argument.
type SpacingDimensions = txgeom.SpacingDimensions

// SpacingHorizontal constructs a Spacing with a given amount of spacing on
// horizontal edges, and no vertical spacing.
var SpacingHorizontal = txgeom.SpacingHorizontal

// SpacingUnpack unpacks padding specified in CSS style.
//
// values may contain a single integer, or 1, 2, or 4 integers (matching
// Python's Spacing.unpack). It returns an error if the count is invalid.
var SpacingUnpack = txgeom.SpacingUnpack

// SpacingVertical constructs a Spacing with a given amount of spacing on
// vertical edges, and no horizontal spacing.
var SpacingVertical = txgeom.SpacingVertical

// SpatialEntry is a value associated with a region in the SpatialMap
// (Python's (REGION, OFFSET, FIXED, OVERLAY, VALUE) tuple).
type SpatialEntry[T comparable] = txgeom.SpatialEntry[T]

// SpatialMap allows data to be associated with rectangular regions in
// Euclidean space, and efficiently queried (Python's SpatialMap).
//
// When the SpatialMap is populated, a reference to each value is placed into
// one or more buckets associated with a regular grid that covers 2D space. The
// SpatialMap is able to quickly retrieve the values under a given "window"
// region by combining the values in the grid squares under the visible area.
type SpatialMap[T comparable] = txgeom.SpatialMap[T]

package textual

// spatial_map.go is a faithful Go port of textual/_spatial_map.py.

// GridCoordinate is a grid coordinate (Python's tuple[int, int]): [0] is the
// x grid index and [1] is the y grid index.
type GridCoordinate = [2]int

// SpatialEntry is a value associated with a region in the SpatialMap
// (Python's (REGION, OFFSET, FIXED, OVERLAY, VALUE) tuple).
type SpatialEntry[T comparable] struct {
	// Region is the region occupied by the value.
	Region Region
	// Offset is the scroll offset applied to the region.
	Offset Offset
	// Fixed indicates the value doesn't scroll and is always visible.
	Fixed bool
	// Overlay indicates the value does not contribute to the total region.
	Overlay bool
	// Value is the value stored in the map.
	Value T
}

// SpatialMap allows data to be associated with rectangular regions in
// Euclidean space, and efficiently queried (Python's SpatialMap).
//
// When the SpatialMap is populated, a reference to each value is placed into
// one or more buckets associated with a regular grid that covers 2D space. The
// SpatialMap is able to quickly retrieve the values under a given "window"
// region by combining the values in the grid squares under the visible area.
type SpatialMap[T comparable] struct {
	// TotalRegion is the union of the non-overlay regions inserted into the
	// map (Python's total_region attribute).
	TotalRegion Region

	gridSize [2]int
	grid     map[GridCoordinate][]T
	fixed    []T
}

// NewSpatialMap creates a SpatialMap with the given grid size (Python's
// SpatialMap(grid_width=100, grid_height=20)).
//
// The grid size arguments are optional: with no arguments the default
// (100, 20) is used; with one argument the height defaults to 20.
func NewSpatialMap[T comparable](gridSize ...int) *SpatialMap[T] {
	gridWidth, gridHeight := 100, 20
	if len(gridSize) > 0 {
		gridWidth = gridSize[0]
	}
	if len(gridSize) > 1 {
		gridHeight = gridSize[1]
	}
	return &SpatialMap[T]{
		gridSize: [2]int{gridWidth, gridHeight},
		grid:     map[GridCoordinate][]T{},
	}
}

// GridSize returns the grid size (width, height) of the map.
func (s *SpatialMap[T]) GridSize() (int, int) {
	return s.gridSize[0], s.gridSize[1]
}

// spatialFloorDiv computes Python's floor division a // b.
func spatialFloorDiv(a, b int) int {
	quotient := a / b
	remainder := a % b
	if remainder != 0 && (remainder < 0) != (b < 0) {
		quotient--
	}
	return quotient
}

// RegionToGridCoordinates gets the grid squares under a region (Python's
// _region_to_grid_coordinates).
//
// It returns the grid coordinates (x grid index, y grid index) in the same
// order as Python's itertools.product: x outer, y inner.
func (s *SpatialMap[T]) RegionToGridCoordinates(region Region) []GridCoordinate {
	// (x1, y1) is the coordinate of the top left cell.
	// (x2, y2) is the coordinate of the bottom right cell.
	x1, y1, width, height := region.X, region.Y, region.Width, region.Height
	x2 := x1 + width - 1
	y2 := y1 + height - 1
	gridWidth, gridHeight := s.gridSize[0], s.gridSize[1]

	xStart := spatialFloorDiv(x1, gridWidth)
	xEnd := spatialFloorDiv(x2, gridWidth)
	yStart := spatialFloorDiv(y1, gridHeight)
	yEnd := spatialFloorDiv(y2, gridHeight)

	coordinates := make([]GridCoordinate, 0)
	for x := xStart; x <= xEnd; x++ {
		for y := yStart; y <= yEnd; y++ {
			coordinates = append(coordinates, GridCoordinate{x, y})
		}
	}
	return coordinates
}

// regionToGridCoordinates is the unexported alias kept for parity with the
// Python method name.
func (s *SpatialMap[T]) regionToGridCoordinates(region Region) []GridCoordinate {
	return s.RegionToGridCoordinates(region)
}

// Insert values into the SpatialMap (Python's SpatialMap.insert).
//
// Values are associated with their region in Euclidean space, and a boolean
// that indicates fixed regions. Fixed regions don't scroll and are always
// visible.
func (s *SpatialMap[T]) Insert(entries []SpatialEntry[T]) {
	totalRegion := s.TotalRegion
	for _, entry := range entries {
		if entry.Fixed {
			s.fixed = append(s.fixed, entry.Value)
			continue
		}
		if !entry.Overlay {
			totalRegion = totalRegion.Union(entry.Region)
		}
		for _, grid := range s.RegionToGridCoordinates(entry.Region.Add(entry.Offset)) {
			s.grid[grid] = append(s.grid[grid], entry.Value)
		}
	}
	s.TotalRegion = totalRegion
}

// GetValuesInRegion gets a superset of all the values that intersect with a
// given region (Python's SpatialMap.get_values_in_region).
//
// Note that this may return false positives. The values are returned in the
// order: fixed values first, then grid values, with duplicates removed
// (preserving first occurrence).
func (s *SpatialMap[T]) GetValuesInRegion(region Region) []T {
	results := make([]T, 0, len(s.fixed))
	results = append(results, s.fixed...)
	for _, coordinate := range s.RegionToGridCoordinates(region) {
		if values, ok := s.grid[coordinate]; ok {
			results = append(results, values...)
		}
	}
	uniqueValues := make([]T, 0, len(results))
	seen := make(map[T]struct{}, len(results))
	for _, value := range results {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		uniqueValues = append(uniqueValues, value)
	}
	return uniqueValues
}

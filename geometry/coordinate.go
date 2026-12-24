package geometry

// coordinate.go is a faithful Go port of textual/coordinate.py.

// Coordinate is an object representing a row/column coordinate within a grid
// (Python's Coordinate NamedTuple, used by DataTable).
type Coordinate struct {
	// Row is the row of the coordinate within a grid.
	Row int
	// Column is the column of the coordinate within a grid.
	Column int
}

// NewCoordinate creates a Coordinate.
func NewCoordinate(row, column int) Coordinate {
	return Coordinate{Row: row, Column: column}
}

// Left gets the coordinate to the left (Python's Coordinate.left).
func (c Coordinate) Left() Coordinate {
	return Coordinate{Row: c.Row, Column: c.Column - 1}
}

// Right gets the coordinate to the right (Python's Coordinate.right).
func (c Coordinate) Right() Coordinate {
	return Coordinate{Row: c.Row, Column: c.Column + 1}
}

// Up gets the coordinate above (Python's Coordinate.up).
func (c Coordinate) Up() Coordinate {
	return Coordinate{Row: c.Row - 1, Column: c.Column}
}

// Down gets the coordinate below (Python's Coordinate.down).
func (c Coordinate) Down() Coordinate {
	return Coordinate{Row: c.Row + 1, Column: c.Column}
}

// Equal reports whether two coordinates are equal.
func (c Coordinate) Equal(other Coordinate) bool {
	return c.Row == other.Row && c.Column == other.Column
}

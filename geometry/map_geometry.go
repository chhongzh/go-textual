package geometry

// map_geometry.go is a faithful Go port of textual/map_geometry.py.

// PaintOrder is a painting order triple (Python's tuple[int, int, int]).
type PaintOrder = [3]int

// MapGeometry defines the absolute location of a Widget (Python's
// MapGeometry NamedTuple).
type MapGeometry struct {
	// Region is the (screen) region occupied by the widget.
	Region Region
	// Order is the tuple of tuples defining the painting order of the widget.
	//
	// Each successive triple represents painting order information with
	// regards to ancestors in the DOM hierarchy and the last triple provides
	// painting order information for this specific widget.
	Order []PaintOrder
	// Clip is a region to clip the widget by (if a Widget is within a
	// container).
	Clip Region
	// VirtualSize is the virtual size (scrollable area) of a widget if it is a
	// container.
	VirtualSize Size
	// ContainerSize is the container size (area not occupied by scrollbars).
	ContainerSize Size
	// VirtualRegion is the region relative to the container (but not
	// necessarily visible).
	VirtualRegion Region
	// DockGutter is space from the container reserved by docked widgets.
	DockGutter Spacing
}

// VisibleRegion returns the widget region after clipping (Python's
// MapGeometry.visible_region property).
func (m MapGeometry) VisibleRegion() Region {
	return m.Clip.Intersection(m.Region)
}

package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// auto_scroll.go is a faithful Go port of textual/_auto_scroll.py.

// GetAutoScrollRegions returns non-overlapping regions which should auto
// scroll when selecting (Python's get_auto_scroll_regions).
//
// widgetRegion is the region occupied by the widget and autoScrollLines is the
// number of lines in the auto scroll regions. The first returned region is the
// region to scroll up, the second is the region to scroll down.
func GetAutoScrollRegions(widgetRegion txgeom.Region, autoScrollLines int) (txgeom.Region, txgeom.Region) {
	x, y, width, height := widgetRegion.X, widgetRegion.Y, widgetRegion.Width, widgetRegion.Height

	// Divide the region in to two, non overlapping regions.
	topHalf, bottomHalf := widgetRegion.SplitHorizontal(height / 2)

	// Get a region at the top with the desired dimensions.
	upRegion := txgeom.Region{X: x, Y: y, Width: width, Height: autoScrollLines}
	// Ensure it is no larger than the top half.
	upRegion = topHalf.Intersection(upRegion)

	// Repeat for the bottom half.
	downRegion := txgeom.Region{X: x, Y: y + height - autoScrollLines, Width: width, Height: autoScrollLines}
	downRegion = bottomHalf.Intersection(downRegion)

	return upRegion, downRegion
}

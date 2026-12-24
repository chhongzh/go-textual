package textual

// arrange.go is a faithful Go port of textual/_arrange.py.

import (
	"fmt"
)

// TopZ is the z-order used for docked and split widgets. It is a bit of a
// fudge, need to ensure it is impossible for layouts to generate this value
// (Python's TOP_Z).
const TopZ = 1<<31 - 1

// arrangeLayers organizes widgets into layers, preserving the insertion order
// of layer names (Python's _build_layers).
func arrangeLayers(widgets []any) (map[string][]any, []string) {
	layers := make(map[string][]any)
	order := make([]string, 0)
	for _, widget := range widgets {
		layer := layoutWidgetLayer(widget)
		if _, exists := layers[layer]; !exists {
			order = append(order, layer)
		}
		layers[layer] = append(layers[layer], widget)
	}
	return layers, order
}

// Arrange arranges widgets by applying docks and calling layouts (Python's
// arrange).
//
// widget is the parent (container) widget, size the size of the available area
// and viewport the size of the viewport (terminal). optimal controls whether
// fr units should expand the widget.
func Arrange(widget any, children []any, size Size, viewport Size, optimal bool) (DockArrangeResult, error) {
	placements := make([]WidgetPlacement, 0)
	scrollSpacing := Spacing{}
	styles := layoutWidgetStyles(widget)

	// Widgets which will be displayed.
	displayWidgets := make([]any, 0, len(children))
	for _, child := range children {
		if layoutWidgetDisplay(child) {
			displayWidgets = append(displayWidgets, child)
		}
	}
	// Widgets organized into layers.
	layers, layerOrder := arrangeLayers(displayWidgets)

	for _, layerName := range layerOrder {
		widgets := layers[layerName]
		// Partition widgets into split widgets and non-split widgets.
		nonSplitWidgets, splitWidgets := Partition(func(w any) bool {
			return layoutWidgetIsSplit(w)
		}, widgets)
		var dockRegion Region
		if len(splitWidgets) > 0 {
			splitPlacements, region, err := arrangeSplitWidgets(splitWidgets, size, viewport)
			if err != nil {
				return DockArrangeResult{}, err
			}
			placements = append(placements, splitPlacements...)
			dockRegion = region
		} else {
			dockRegion = size.Region()
		}

		splitSpacing := size.Region().GetSpacingBetween(dockRegion)

		// Partition widgets into "layout" widgets (those that appear in the
		// normal 'flow' of the document), and "dock" widgets which are
		// positioned relative to an edge.
		layoutWidgets, dockWidgets := Partition(func(w any) bool {
			return layoutWidgetIsDocked(w)
		}, nonSplitWidgets)

		// Arrange docked widgets.
		var dockSpacing Spacing
		if len(dockWidgets) > 0 {
			dockPlacements, spacing, err := arrangeDockWidgets(dockWidgets, dockRegion, viewport, !optimal)
			if err != nil {
				return DockArrangeResult{}, err
			}
			placements = append(placements, dockPlacements...)
			dockRegion = dockRegion.Shrink(spacing)
			dockSpacing = spacing
		} else {
			dockSpacing = Spacing{}
		}

		dockSpacing = dockSpacing.Add(splitSpacing)

		if len(layoutWidgets) > 0 {
			// Arrange layout widgets (i.e. not docked).
			layout := layoutWidgetLayout(widget)
			arranged, err := layout.Arrange(widget, layoutWidgets, dockRegion.Size(), !optimal)
			if err != nil {
				return DockArrangeResult{}, err
			}
			layoutPlacements, err := layoutWidgetProcessLayout(widget, arranged)
			if err != nil {
				return DockArrangeResult{}, err
			}
			scrollSpacing = scrollSpacing.GrowMaximum(dockSpacing)
			placementOffset := dockRegion.Offset()
			// Perform any alignment of the widgets.
			if styles != nil && (styles.AlignHorizontal() != AlignHorizontalLeft || styles.AlignVertical() != AlignVerticalTop) {
				boundingRegion, err := WidgetPlacement{}.GetBounds(layoutPlacements)
				if err != nil {
					return DockArrangeResult{}, err
				}
				width, height := dockRegion.Width, dockRegion.Height
				if styles.IsAutoWidth() {
					width = 0
				}
				if styles.IsAutoHeight() {
					height = 0
				}
				extrema := layoutWidgetExtrema(widget)
				placementOffset = placementOffset.Add(
					styles.AlignSize(boundingRegion.Size(), extrema.ApplyDimensions(width, height)).Clamped(),
				)
			}

			if !placementOffset.IsZero() {
				// Translate placements if required.
				layoutPlacements = WidgetPlacement{}.Translate(layoutPlacements, placementOffset)
			}

			WidgetPlacement{}.ApplyAbsolute(layoutPlacements)
			placements = append(placements, layoutPlacements...)
		}
	}

	displaySet := make(map[any]struct{}, len(displayWidgets))
	for _, w := range displayWidgets {
		displaySet[w] = struct{}{}
	}
	return DockArrangeResult{
		Placements:    placements,
		Widgets:       displaySet,
		ScrollSpacing: scrollSpacing,
	}, nil
}

// arrangeDockWidgets arranges widgets which are docked (Python's
// _arrange_dock_widgets).
func arrangeDockWidgets(dockWidgets []any, region Region, viewport Size, greedy bool) ([]WidgetPlacement, Spacing, error) {
	regionOffset := region.Offset()
	size := region.Size()
	width, height := size.Width, size.Height

	top, right, bottom, left := 0, 0, 0, 0
	placements := make([]WidgetPlacement, 0, len(dockWidgets))

	for _, dockWidget := range dockWidgets {
		styles := layoutWidgetStyles(dockWidget)
		edge := DockEdgeNone
		if styles != nil {
			edge = styles.Dock()
		}

		boxModel, err := layoutWidgetGetBoxModel(
			dockWidget,
			size,
			viewport,
			resolveRatFromInt(size.Width),
			resolveRatFromInt(size.Height),
			false,
			greedy,
		)
		if err != nil {
			return nil, Spacing{}, err
		}
		widgetWidth := ratTruncInt(boxModel.Width) + boxModel.Margin.Width()
		widgetHeight := ratTruncInt(boxModel.Height) + boxModel.Margin.Height()

		var dockRegion Region
		switch edge {
		case DockEdgeBottom:
			dockRegion = Region{X: 0, Y: height - widgetHeight, Width: widgetWidth, Height: widgetHeight}
			if widgetHeight > bottom {
				bottom = widgetHeight
			}
		case DockEdgeTop:
			dockRegion = Region{X: 0, Y: 0, Width: widgetWidth, Height: widgetHeight}
			if widgetHeight > top {
				top = widgetHeight
			}
		case DockEdgeLeft:
			dockRegion = Region{X: 0, Y: 0, Width: widgetWidth, Height: widgetHeight}
			if widgetWidth > left {
				left = widgetWidth
			}
		case DockEdgeRight:
			dockRegion = Region{X: width - widgetWidth, Y: 0, Width: widgetWidth, Height: widgetHeight}
			if widgetWidth > right {
				right = widgetWidth
			}
		default:
			return nil, Spacing{}, fmt.Errorf("AssertionError: invalid value for dock edge")
		}

		dockRegion = dockRegion.Shrink(boxModel.Margin)
		offset := Offset{}
		if styles != nil && styles.HasRule("offset") {
			offset, err = styles.Offset().Resolve(size, viewport)
			if err != nil {
				return nil, Spacing{}, err
			}
		}
		placements = append(placements, WidgetPlacement{
			Region:   dockRegion.Add(regionOffset),
			Offset:   offset,
			Margin:   Spacing{},
			Widget:   dockWidget,
			Order:    TopZ,
			Fixed:    true,
			Overlay:  false,
			Absolute: false,
		})
	}

	return placements, Spacing{Top: top, Right: right, Bottom: bottom, Left: left}, nil
}

// arrangeSplitWidgets arranges split widgets (Python's _arrange_split_widgets).
//
// Split widgets are "docked" but also reduce the area available for regular
// widgets.
func arrangeSplitWidgets(splitWidgets []any, size Size, viewport Size) ([]WidgetPlacement, Region, error) {
	placements := make([]WidgetPlacement, 0, len(splitWidgets))
	viewRegion := size.Region()

	for _, splitWidget := range splitWidgets {
		styles := layoutWidgetStyles(splitWidget)
		split := DockEdgeNone
		if styles != nil {
			split = styles.Split()
		}
		boxModel, err := layoutWidgetGetBoxModel(
			splitWidget,
			size,
			viewport,
			resolveRatFromInt(size.Width),
			resolveRatFromInt(size.Height),
			false,
			true,
		)
		if err != nil {
			return nil, Region{}, err
		}
		var splitRegion Region
		switch split {
		case DockEdgeBottom:
			widgetHeight := ratTruncInt(boxModel.Height) + boxModel.Margin.Height()
			viewRegion, splitRegion = viewRegion.SplitHorizontal(-widgetHeight)
		case DockEdgeTop:
			widgetHeight := ratTruncInt(boxModel.Height) + boxModel.Margin.Height()
			splitRegion, viewRegion = viewRegion.SplitHorizontal(widgetHeight)
		case DockEdgeLeft:
			widgetWidth := ratTruncInt(boxModel.Width) + boxModel.Margin.Width()
			splitRegion, viewRegion = viewRegion.SplitVertical(widgetWidth)
		case DockEdgeRight:
			widgetWidth := ratTruncInt(boxModel.Width) + boxModel.Margin.Width()
			viewRegion, splitRegion = viewRegion.SplitVertical(-widgetWidth)
		default:
			return nil, Region{}, fmt.Errorf("AssertionError: invalid value for split edge")
		}
		placements = append(placements, WidgetPlacement{
			Region:   splitRegion,
			Offset:   Offset{},
			Margin:   Spacing{},
			Widget:   splitWidget,
			Order:    1,
			Fixed:    true,
			Overlay:  false,
			Absolute: false,
		})
	}

	return placements, viewRegion, nil
}

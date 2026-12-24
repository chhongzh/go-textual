package textual

import (
	"fmt"

	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
	txrender "github.com/chhongzh/go-textualize/render"
)

// arrange.go is a faithful Go port of textual/_arrange.py.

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
func Arrange(widget any, children []any, size txgeom.Size, viewport txgeom.Size, optimal bool) (DockArrangeResult, error) {
	placements := make([]WidgetPlacement, 0)
	scrollSpacing := txgeom.Spacing{}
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
		nonSplitWidgets, splitWidgets := txpycompat.Partition(layoutWidgetIsSplit, widgets)
		var dockRegion txgeom.Region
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
		layoutWidgets, dockWidgets := txpycompat.Partition(layoutWidgetIsDocked, nonSplitWidgets)

		// Arrange docked widgets.
		var dockSpacing txgeom.Spacing
		if len(dockWidgets) > 0 {
			dockPlacements, spacing, err := arrangeDockWidgets(dockWidgets, dockRegion, viewport, !optimal)
			if err != nil {
				return DockArrangeResult{}, err
			}
			placements = append(placements, dockPlacements...)
			dockRegion = dockRegion.Shrink(spacing)
			dockSpacing = spacing
		} else {
			dockSpacing = txgeom.Spacing{}
		}

		dockSpacing = dockSpacing.Add(splitSpacing)

		if len(layoutWidgets) > 0 {
			// Arrange layout widgets (i.e. not docked).
			layoutPlacements, err := arrangeLayoutWidgets(widget, layoutWidgets, dockRegion, styles, optimal)
			if err != nil {
				return DockArrangeResult{}, err
			}
			scrollSpacing = scrollSpacing.GrowMaximum(dockSpacing)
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

// arrangeLayoutWidgets arranges the non-docked layout widgets and applies any
// alignment of the resulting placements.
func arrangeLayoutWidgets(widget any, layoutWidgets []any, dockRegion txgeom.Region, styles *txcss.RenderStyles, optimal bool) ([]WidgetPlacement, error) {
	layout := layoutWidgetLayout(widget)
	arranged, err := layout.Arrange(widget, layoutWidgets, dockRegion.Size(), !optimal)
	if err != nil {
		return nil, err
	}
	layoutPlacements, err := layoutWidgetProcessLayout(widget, arranged)
	if err != nil {
		return nil, err
	}
	placementOffset := dockRegion.Offset()
	// Perform any alignment of the widgets.
	if styles != nil && (styles.AlignHorizontal() != txcsstypes.AlignHorizontalLeft || styles.AlignVertical() != txcsstypes.AlignVerticalTop) {
		boundingRegion, err := WidgetPlacement{}.GetBounds(layoutPlacements)
		if err != nil {
			return nil, err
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
	return layoutPlacements, nil
}

// arrangeDockWidgets arranges widgets which are docked (Python's
// _arrange_dock_widgets).
func arrangeDockWidgets(dockWidgets []any, region txgeom.Region, viewport txgeom.Size, greedy bool) ([]WidgetPlacement, txgeom.Spacing, error) {
	regionOffset := region.Offset()
	size := region.Size()
	width, height := size.Width, size.Height

	top, right, bottom, left := 0, 0, 0, 0
	placements := make([]WidgetPlacement, 0, len(dockWidgets))

	for _, dockWidget := range dockWidgets {
		styles := layoutWidgetStyles(dockWidget)
		edge := txcsstypes.DockEdgeNone
		if styles != nil {
			edge = styles.Dock()
		}

		boxModel, err := layoutWidgetGetBoxModel(
			dockWidget,
			size,
			viewport,
			txcss.ResolveRatFromInt(size.Width),
			txcss.ResolveRatFromInt(size.Height),
			false,
			greedy,
		)
		if err != nil {
			return nil, txgeom.Spacing{}, err
		}
		widgetWidth := txrender.RatTruncInt(boxModel.Width) + boxModel.Margin.Width()
		widgetHeight := txrender.RatTruncInt(boxModel.Height) + boxModel.Margin.Height()

		var dockRegion txgeom.Region
		switch edge {
		case txcsstypes.DockEdgeBottom:
			dockRegion = txgeom.Region{X: 0, Y: height - widgetHeight, Width: widgetWidth, Height: widgetHeight}
			if widgetHeight > bottom {
				bottom = widgetHeight
			}
		case txcsstypes.DockEdgeTop:
			dockRegion = txgeom.Region{X: 0, Y: 0, Width: widgetWidth, Height: widgetHeight}
			if widgetHeight > top {
				top = widgetHeight
			}
		case txcsstypes.DockEdgeLeft:
			dockRegion = txgeom.Region{X: 0, Y: 0, Width: widgetWidth, Height: widgetHeight}
			if widgetWidth > left {
				left = widgetWidth
			}
		case txcsstypes.DockEdgeRight:
			dockRegion = txgeom.Region{X: width - widgetWidth, Y: 0, Width: widgetWidth, Height: widgetHeight}
			if widgetWidth > right {
				right = widgetWidth
			}
		default:
			return nil, txgeom.Spacing{}, fmt.Errorf("AssertionError: invalid value for dock edge")
		}

		dockRegion = dockRegion.Shrink(boxModel.Margin)
		offset := txgeom.Offset{}
		if styles != nil && styles.HasRule("offset") {
			offset, err = styles.Offset().Resolve(size, viewport)
			if err != nil {
				return nil, txgeom.Spacing{}, err
			}
		}
		placements = append(placements, WidgetPlacement{
			Region:   dockRegion.Add(regionOffset),
			Offset:   offset,
			Margin:   txgeom.Spacing{},
			Widget:   dockWidget,
			Order:    TopZ,
			Fixed:    true,
			Overlay:  false,
			Absolute: false,
		})
	}

	return placements, txgeom.Spacing{Top: top, Right: right, Bottom: bottom, Left: left}, nil
}

// arrangeSplitWidgets arranges split widgets (Python's _arrange_split_widgets).
//
// Split widgets are "docked" but also reduce the area available for regular
// widgets.
func arrangeSplitWidgets(splitWidgets []any, size txgeom.Size, viewport txgeom.Size) ([]WidgetPlacement, txgeom.Region, error) {
	placements := make([]WidgetPlacement, 0, len(splitWidgets))
	viewRegion := size.Region()

	for _, splitWidget := range splitWidgets {
		styles := layoutWidgetStyles(splitWidget)
		split := txcsstypes.DockEdgeNone
		if styles != nil {
			split = styles.Split()
		}
		boxModel, err := layoutWidgetGetBoxModel(
			splitWidget,
			size,
			viewport,
			txcss.ResolveRatFromInt(size.Width),
			txcss.ResolveRatFromInt(size.Height),
			false,
			true,
		)
		if err != nil {
			return nil, txgeom.Region{}, err
		}
		var splitRegion txgeom.Region
		switch split {
		case txcsstypes.DockEdgeBottom:
			widgetHeight := txrender.RatTruncInt(boxModel.Height) + boxModel.Margin.Height()
			viewRegion, splitRegion = viewRegion.SplitHorizontal(-widgetHeight)
		case txcsstypes.DockEdgeTop:
			widgetHeight := txrender.RatTruncInt(boxModel.Height) + boxModel.Margin.Height()
			splitRegion, viewRegion = viewRegion.SplitHorizontal(widgetHeight)
		case txcsstypes.DockEdgeLeft:
			widgetWidth := txrender.RatTruncInt(boxModel.Width) + boxModel.Margin.Width()
			splitRegion, viewRegion = viewRegion.SplitVertical(widgetWidth)
		case txcsstypes.DockEdgeRight:
			widgetWidth := txrender.RatTruncInt(boxModel.Width) + boxModel.Margin.Width()
			viewRegion, splitRegion = viewRegion.SplitVertical(-widgetWidth)
		default:
			return nil, txgeom.Region{}, fmt.Errorf("AssertionError: invalid value for split edge")
		}
		placements = append(placements, WidgetPlacement{
			Region:   splitRegion,
			Offset:   txgeom.Offset{},
			Margin:   txgeom.Spacing{},
			Widget:   splitWidget,
			Order:    1,
			Fixed:    true,
			Overlay:  false,
			Absolute: false,
		})
	}

	return placements, viewRegion, nil
}

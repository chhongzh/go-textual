package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// layouts_stream.go is a faithful Go port of textual/layouts/stream.py.
//
// StreamLayout is a cut down version of the vertical layout.
//
// The stream layout is faster, but has a few limitations compared to the
// vertical layout.
//
//   - All widgets are the full width (as if their widget is `1fr`).
//   - All widgets have an effective height of `auto`.
//   - `max-height` is supported, but only if it is a units value, all other
//     extrema rules are ignored.
//   - No absolute positioning.
//   - No overlay: screen.
//   - Layers are ignored.
//   - Non TCSS styles are ignored.
//
// The primary use of `layout: stream` is for a long list of widgets in a
// scrolling container, such as what you might expect from an LLM chat-bot.
type StreamLayout struct {
	BaseLayout
	cachedPlacements []WidgetPlacement
	cachedWidth      int
}

// NewStreamLayout creates a StreamLayout.
func NewStreamLayout() *StreamLayout {
	return &StreamLayout{BaseLayout: BaseLayout{Name: "stream"}}
}

// Arrange arranges children using the stream layout (Python's
// StreamLayout.arrange).
func (l *StreamLayout) Arrange(parent any, children []any, size txgeom.Size, greedy bool) (ArrangeResult, error) {
	layoutWidgetPreLayout(parent, l)
	if len(children) == 0 {
		return []WidgetPlacement{}, nil
	}
	viewport := layoutAppViewportSize(layoutWidgetApp(parent))

	if size.Width != l.cachedWidth {
		l.cachedPlacements = nil
	}
	previousResults := l.cachedPlacements

	layoutWidgets := layoutScreenLayoutWidgets(layoutWidgetScreen(parent), parent)

	placements := make([]WidgetPlacement, 0, len(children))
	width := size.Width
	firstChildStyles := layoutWidgetStyles(children[0])
	y := 0
	previousMargin := 0
	if firstChildStyles != nil {
		// Note: as in Python, the initial previous margin is read from the
		// combined styles (while the loop below reads the base styles).
		previousMargin = firstChildStyles.Margin().Top
	}

	prePopulate := len(previousResults) > 0 && len(layoutWidgets) > 0
	count := len(children)
	if len(previousResults) > count {
		count = len(previousResults)
	}
	for index := 0; index < count; index++ {
		var widget any
		if index < len(children) {
			widget = children[index]
		}
		var placement *WidgetPlacement
		if index < len(previousResults) {
			placement = &previousResults[index]
		}
		if prePopulate && placement != nil && widget != nil && layoutSameWidget(widget, placement.Widget) {
			if _, inLayout := layoutWidgets[widget]; inLayout {
				prePopulate = false
			} else {
				placements = append(placements, *placement)
				y = placement.Region.Bottom()
				if styles := layoutWidgetStyles(widget); styles != nil && styles.Base() != nil {
					previousMargin = styles.Base().Margin().Bottom
				}
				continue
			}
		}
		if widget == nil {
			break
		}

		styles := layoutWidgetStyles(widget)
		if styles == nil {
			continue
		}
		base := styles.Base()
		if base == nil {
			base = &styles.StylesBase
		}
		margin := base.Margin()
		gutterWidth, gutterHeight := base.Gutter().Totals()
		top, right, bottom, left := margin.Top, margin.Right, margin.Bottom, margin.Left
		if top > previousMargin {
			y += top
		} else {
			y += previousMargin
		}
		previousMargin = bottom
		contentHeight, err := layoutWidgetGetContentHeight(widget, size, viewport, width-gutterWidth)
		if err != nil {
			return nil, err
		}
		height := contentHeight + gutterHeight
		if maxHeight := base.MaxHeight(); maxHeight != nil && maxHeight.IsCells() {
			maxHeightValue := int(maxHeight.Value)
			if height >= maxHeightValue {
				height = maxHeightValue
			}
		}
		if minHeight := base.MinHeight(); minHeight != nil && minHeight.IsCells() {
			minHeightValue := int(minHeight.Value)
			if height <= minHeightValue {
				height = minHeightValue
			}
		}
		placements = append(placements, WidgetPlacement{
			Region:   txgeom.Region{X: left, Y: y, Width: width - (left + right), Height: height},
			Offset:   txgeom.Offset{},
			Margin:   margin,
			Widget:   widget,
			Order:    0,
			Fixed:    false,
			Overlay:  false,
			Absolute: false,
		})
		y += height
	}

	l.cachedWidth = size.Width
	l.cachedPlacements = placements
	return placements, nil
}

// GetContentWidth gets the optimal content width by arranging children
// (Python's StreamLayout.get_content_width).
func (l *StreamLayout) GetContentWidth(widget any, container txgeom.Size, viewport txgeom.Size) (int, error) {
	return layoutWidgetScrollableContentRegion(widget).Width, nil
}

// GetContentHeight gets the content height (Python's
// StreamLayout.get_content_height).
func (l *StreamLayout) GetContentHeight(widget any, container txgeom.Size, viewport txgeom.Size, width int) (int, error) {
	if len(layoutWidgetNodes(widget)) == 0 {
		return 0, nil
	}
	arrangement, err := layoutWidgetArrange(widget, txgeom.Size{Width: width, Height: 0}, false)
	if err != nil {
		return 0, err
	}
	return arrangement.TotalRegion().Height, nil
}

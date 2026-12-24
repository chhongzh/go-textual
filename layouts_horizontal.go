package textual

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// layouts_horizontal.go is a faithful Go port of textual/layouts/horizontal.py.

import (
	"math/big"
)

// HorizontalLayout is used to layout Widgets horizontally on screen, from left
// to right (Python's HorizontalLayout).
//
// Since Widgets naturally fill the space of their parent container, all widgets
// used in a horizontal layout should have a specified width.
type HorizontalLayout struct {
	BaseLayout
}

// NewHorizontalLayout creates a HorizontalLayout.
func NewHorizontalLayout() *HorizontalLayout {
	return &HorizontalLayout{BaseLayout: BaseLayout{Name: "horizontal"}}
}

// Arrange arranges children horizontally (Python's HorizontalLayout.arrange).
func (l *HorizontalLayout) Arrange(parent any, children []any, size txgeom.Size, greedy bool) (ArrangeResult, error) {
	layoutWidgetPreLayout(parent, l)
	placements := make([]WidgetPlacement, 0, len(children))
	app := layoutWidgetApp(parent)
	viewport := layoutAppViewportSize(app)

	childStyles := make([]*RenderStyles, len(children))
	for index, child := range children {
		childStyles[index] = layoutWidgetStyles(child)
	}
	boxMargins := make([]txgeom.Spacing, 0, len(childStyles))
	for _, styles := range childStyles {
		if styles != nil && styles.Overlay() != txcsstypes.OverlayScreen {
			boxMargins = append(boxMargins, styles.Margin())
		}
	}

	var resolveMargin txgeom.Size
	if len(boxMargins) > 0 {
		width := 0
		for index := 0; index+1 < len(boxMargins); index++ {
			right := boxMargins[index].Right
			left := boxMargins[index+1].Left
			if left > right {
				right = left
			}
			width += right
		}
		width += boxMargins[0].Left + boxMargins[len(boxMargins)-1].Right
		height := boxMargins[0].Top + boxMargins[0].Bottom
		for _, margin := range boxMargins[1:] {
			if total := margin.Top + margin.Bottom; total > height {
				height = total
			}
		}
		resolveMargin = txgeom.Size{Width: width, Height: height}
	}

	dimensions := make([]*txcssscalar.Scalar, len(childStyles))
	for index, styles := range childStyles {
		if styles != nil {
			dimensions[index] = styles.Width()
		}
	}
	boxModels, err := ResolveBoxModels(
		dimensions,
		layoutBoxWidgets(children),
		size,
		viewport,
		resolveMargin,
		WithResolveDimension("width"),
		WithResolveGreedy(greedy),
	)
	if err != nil {
		return nil, err
	}

	margins := make([]int, 0, len(boxModels))
	for index := 0; index+1 < len(boxModels); index++ {
		right := boxModels[index].Margin.Right
		left := boxModels[index+1].Margin.Left
		if left > right {
			right = left
		}
		margins = append(margins, right)
	}
	if len(boxModels) > 0 {
		margins = append(margins, boxModels[len(boxModels)-1].Margin.Right)
	}

	x := new(big.Rat)
	for index := 0; index < len(boxModels) && index < len(children); index++ {
		styles := layoutWidgetStyles(children[index])
		if styles != nil && styles.Overlay() != txcsstypes.OverlayScreen {
			x = resolveRatFromInt(boxModels[index].Margin.Left)
			break
		}
	}

	for index := 0; index < len(children) && index < len(boxModels) && index < len(margins); index++ {
		widget := children[index]
		boxModel := boxModels[index]
		margin := margins[index]
		styles := layoutWidgetStyles(widget)
		overlay := styles != nil && styles.Overlay() == txcsstypes.OverlayScreen
		contentWidth := boxModel.Width
		contentHeight := boxModel.Height

		offset := txgeom.Offset{}
		if styles != nil && styles.HasRule("offset") {
			offset, err = styles.Offset().Resolve(
				txgeom.Size{Width: ratFloorInt(contentWidth), Height: ratFloorInt(contentHeight)},
				viewport,
			)
			if err != nil {
				return nil, err
			}
		}
		offsetY := boxModel.Margin.Top
		nextX := new(big.Rat).Add(x, contentWidth)
		xFloor := ratFloorInt(x)

		region := txgeom.Region{
			X:      xFloor,
			Y:      offsetY,
			Width:  ratFloorInt(new(big.Rat).Sub(nextX, resolveRatFromInt(xFloor))),
			Height: ratFloorInt(contentHeight),
		}
		absolute := styles != nil && styles.HasRule("position") && styles.Position() == txcsstypes.PositionAbsolute
		placements = append(placements, WidgetPlacement{
			Region:   region,
			Offset:   offset,
			Margin:   boxModel.Margin,
			Widget:   widget,
			Order:    0,
			Fixed:    false,
			Overlay:  overlay,
			Absolute: absolute,
		})
		if !overlay && !absolute {
			x = new(big.Rat).Add(nextX, resolveRatFromInt(margin))
		}
	}
	return placements, nil
}

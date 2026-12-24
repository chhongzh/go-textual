package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// layouts_vertical.go is a faithful Go port of textual/layouts/vertical.py.

import (
	"math/big"
)

// VerticalLayout is used to layout Widgets vertically on screen, from top to
// bottom (Python's VerticalLayout).
type VerticalLayout struct {
	BaseLayout
}

// NewVerticalLayout creates a VerticalLayout.
func NewVerticalLayout() *VerticalLayout {
	return &VerticalLayout{BaseLayout: BaseLayout{Name: "vertical"}}
}

// Arrange arranges children vertically (Python's VerticalLayout.arrange).
func (l *VerticalLayout) Arrange(parent any, children []any, size txgeom.Size, greedy bool) (ArrangeResult, error) {
	layoutWidgetPreLayout(parent, l)
	placements := make([]WidgetPlacement, 0, len(children))
	app := layoutWidgetApp(parent)
	viewport := layoutAppViewportSize(app)
	appSize := layoutAppSize(app)

	childStyles := make([]*txcss.RenderStyles, len(children))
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
		maxWidth := boxMargins[0].Right + boxMargins[0].Left
		for _, margin := range boxMargins[1:] {
			if width := margin.Right + margin.Left; width > maxWidth {
				maxWidth = width
			}
		}
		height := 0
		for index := 0; index+1 < len(boxMargins); index++ {
			bottom := boxMargins[index].Bottom
			top := boxMargins[index+1].Top
			if bottom > top {
				height += bottom
			} else {
				height += top
			}
		}
		height += boxMargins[0].Top + boxMargins[len(boxMargins)-1].Bottom
		resolveMargin = txgeom.Size{Width: maxWidth, Height: height}
	}

	dimensions := make([]*txcssscalar.Scalar, len(childStyles))
	for index, styles := range childStyles {
		if styles != nil {
			dimensions[index] = styles.Height()
		}
	}
	boxModels, err := txcss.ResolveBoxModels(
		dimensions,
		layoutBoxWidgets(children),
		size,
		appSize,
		resolveMargin,
		txcss.WithResolveDimension("height"),
		txcss.WithResolveGreedy(greedy),
	)
	if err != nil {
		return nil, err
	}

	margins := make([]int, 0, len(boxModels))
	for index := 0; index+1 < len(boxModels); index++ {
		bottom := boxModels[index].Margin.Bottom
		top := boxModels[index+1].Margin.Top
		if bottom > top {
			margins = append(margins, bottom)
		} else {
			margins = append(margins, top)
		}
	}
	if len(boxModels) > 0 {
		margins = append(margins, boxModels[len(boxModels)-1].Margin.Bottom)
	}

	y := new(big.Rat)
	for index := 0; index < len(boxModels) && index < len(children); index++ {
		styles := layoutWidgetStyles(children[index])
		if styles != nil && styles.Overlay() != txcsstypes.OverlayScreen {
			y = txcss.ResolveRatFromInt(boxModels[index].Margin.Top)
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
		nextY := new(big.Rat).Add(y, contentHeight)

		offset := txgeom.Offset{}
		if styles != nil && styles.HasRule("offset") {
			offset, err = styles.Offset().Resolve(
				txgeom.Size{Width: txcss.RatFloorInt(contentWidth), Height: txcss.RatFloorInt(contentHeight)},
				viewport,
			)
			if err != nil {
				return nil, err
			}
		}

		region := txgeom.Region{
			X:      boxModel.Margin.Left,
			Y:      txcss.RatFloorInt(y),
			Width:  txcss.RatFloorInt(contentWidth),
			Height: txcss.RatFloorInt(nextY) - txcss.RatFloorInt(y),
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
			y = new(big.Rat).Add(nextY, txcss.ResolveRatFromInt(margin))
		}
	}
	return placements, nil
}

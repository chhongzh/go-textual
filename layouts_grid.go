package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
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

// layouts_grid.go is a faithful Go port of textual/layouts/grid.py.

import (
	"math/big"
)

// GridLayout is used to layout Widgets into a grid (Python's GridLayout).
type GridLayout struct {
	BaseLayout

	// MinColumnWidth maintains a minimum column width, or nil for no minimum.
	MinColumnWidth *int
	// MaxColumnWidth maintains a maximum column width, or nil for no maximum.
	MaxColumnWidth *int
	// StretchHeight stretches the height of cells to be equal in each row.
	StretchHeight bool
	// Regular indicates the grid should be regular (no remainder in last row).
	Regular bool
	// Expand expands the grid to fit the container if it is smaller.
	Expand bool
	// Shrink shrinks the grid to fit the container if it is larger.
	Shrink bool
	// AutoMinimum, when Shrink is true, auto-detects and limits the width.
	AutoMinimum bool

	gridSize    *[2]int
	hasGridSize bool
}

// NewGridLayout creates a GridLayout.
func NewGridLayout() *GridLayout {
	return &GridLayout{BaseLayout: BaseLayout{Name: "grid"}}
}

// GridSize returns the grid size after the last arrange call as (width,
// height); ok is false prior to the first arrange (Python's
// GridLayout.grid_size property).
func (g *GridLayout) GridSize() (width, height int, ok bool) {
	if g.gridSize == nil {
		return 0, 0, false
	}
	return g.gridSize[0], g.gridSize[1], true
}

type gridCellCoord struct {
	widget   any
	isOrigin bool
}

type gridCellEntry struct {
	widget     any
	column     int
	row        int
	columnSpan int
	rowSpan    int
}

// Arrange arranges children into a grid (Python's GridLayout.arrange).
func (g *GridLayout) Arrange(parent any, children []any, size txgeom.Size, greedy bool) (ArrangeResult, error) {
	layoutWidgetPreLayout(parent, g)
	styles := layoutWidgetStyles(parent)
	if styles == nil {
		return nil, nil
	}

	rowScalars := styles.GridRows()
	if len(rowScalars) == 0 {
		if size.Height != 0 && !styles.IsAutoHeight() {
			rowScalars = []txcssscalar.Scalar{mustParseGridScalar("1fr")}
		} else {
			rowScalars = []txcssscalar.Scalar{mustParseGridScalar("auto")}
		}
	}
	columnScalars := styles.GridColumns()
	if len(columnScalars) == 0 {
		columnScalars = []txcssscalar.Scalar{mustParseGridScalar("1fr")}
	}
	gutterHorizontal := styles.GridGutterHorizontal()
	gutterVertical := styles.GridGutterVertical()

	tableSizeColumns := styles.GridSizeColumns()
	if tableSizeColumns < 1 {
		tableSizeColumns = 1
	}
	minColumnWidth := g.MinColumnWidth
	maxColumnWidth := g.MaxColumnWidth

	containerWidth := size.Width
	if maxColumnWidth != nil {
		columnsCount := containerWidth / *maxColumnWidth
		if len(children) < columnsCount {
			columnsCount = len(children)
		}
		if columnsCount < 1 {
			columnsCount = 1
		}
		containerWidth = columnsCount * *maxColumnWidth
		size = txgeom.Size{Width: containerWidth, Height: size.Height}
	}

	if minColumnWidth != nil {
		computed := (containerWidth + gutterHorizontal) / (*minColumnWidth + gutterHorizontal)
		if computed < 1 {
			computed = 1
		}
		tableSizeColumns = computed
		if len(children) < tableSizeColumns {
			tableSizeColumns = len(children)
		}
		if g.Regular {
			for tableSizeColumns > 1 && len(children)%tableSizeColumns != 0 {
				tableSizeColumns--
			}
		}
	}

	tableSizeRows := styles.GridSizeRows()

	viewport := layoutAppViewportSize(layoutWidgetApp(parent))
	keylineStyle := styles.Keyline().Edge
	offset := txgeom.Offset{}
	var gutterSpacing *txgeom.Spacing
	if keylineStyle == txcsstypes.EdgeTypeNone {
		gutterSpacing = nil
	} else {
		size = size.Sub(txgeom.Size{Width: 2, Height: 2})
		offset = txgeom.Offset{X: 1, Y: 1}
		gutterSpacing = &txgeom.Spacing{
			Top:    gutterVertical,
			Right:  gutterHorizontal,
			Bottom: gutterVertical,
			Left:   gutterHorizontal,
		}
	}

	// cell_coords iterates over table coordinates ad infinitum.
	coordColumn := 0
	coordRow := 0
	nextCoord := func() [2]int {
		coord := [2]int{coordColumn, coordRow}
		coordColumn++
		if coordColumn >= tableSizeColumns {
			coordColumn = 0
			coordRow++
		}
		return coord
	}

	cellMap := make(map[[2]int]gridCellCoord)
	cellSizeMap := make([]gridCellEntry, 0, len(children))
	cellSizeIndex := make(map[any]int, len(children))

	cellCoord := [2]int{0, 0}
	column, row := 0, 0
	for _, child := range children {
		childStyles := layoutWidgetStyles(child)
		columnSpan := 1
		rowSpan := 1
		if childStyles != nil {
			if span := childStyles.ColumnSpan(); span != 0 {
				columnSpan = span
			}
			if span := childStyles.RowSpan(); span != 0 {
				rowSpan = span
			}
		}
		// Find a slot where this cell fits. A cell on a previous row may have
		// a row span.
		for {
			column, row = cellCoord[0], cellCoord[1]
			coords := gridWidgetCoords(column, row, columnSpan, rowSpan)
			fits := true
			for _, coord := range coords {
				if _, exists := cellMap[coord]; exists {
					fits = false
					break
				}
			}
			if fits {
				for _, coord := range coords {
					cellMap[coord] = gridCellCoord{widget: child, isOrigin: coord == cellCoord}
				}
				entry := gridCellEntry{
					widget:     child,
					column:     column,
					row:        row,
					columnSpan: columnSpan - 1,
					rowSpan:    rowSpan - 1,
				}
				if index, exists := cellSizeIndex[child]; exists {
					cellSizeMap[index] = entry
				} else {
					cellSizeIndex[child] = len(cellSizeMap)
					cellSizeMap = append(cellSizeMap, entry)
				}
				break
			}
			cellCoord = nextCoord()
		}
		cellCoord = nextCoord()
	}

	columnScalars = gridRepeatScalars(columnScalars, tableSizeColumns)
	if tableSizeRows == 0 {
		tableSizeRows = row + 1
	}
	rowScalars = gridRepeatScalars(rowScalars, tableSizeRows)
	g.gridSize = &[2]int{tableSizeColumns, tableSizeRows}

	applyWidthLimits := func(widget any, width int) (int, error) {
		styles := layoutWidgetStyles(widget)
		if styles == nil {
			return width, nil
		}
		if minWidth := styles.MinWidth(); minWidth != nil {
			resolved, err := minWidth.Resolve(size, viewport, txcss.ResolveRatFromInt(width))
			if err != nil {
				return 0, err
			}
			if value := txrender.RatTruncInt(resolved); value > width {
				width = value
			}
		}
		if maxWidth := styles.MaxWidth(); maxWidth != nil {
			resolved, err := maxWidth.Resolve(size, viewport, txcss.ResolveRatFromInt(width))
			if err != nil {
				return 0, err
			}
			if value := txrender.RatTruncInt(resolved); value < width {
				width = value
			}
		}
		return width, nil
	}

	applyHeightLimits := func(widget any, height int) (int, error) {
		styles := layoutWidgetStyles(widget)
		if styles == nil {
			return height, nil
		}
		if minHeight := styles.MinHeight(); minHeight != nil {
			resolved, err := minHeight.Resolve(size, viewport, txcss.ResolveRatFromInt(height))
			if err != nil {
				return 0, err
			}
			if value := txrender.RatTruncInt(resolved); value > height {
				height = value
			}
		}
		if maxHeight := styles.MaxHeight(); maxHeight != nil {
			resolved, err := maxHeight.Resolve(size, viewport, txcss.ResolveRatFromInt(height))
			if err != nil {
				return 0, err
			}
			if value := txrender.RatTruncInt(resolved); value < height {
				height = value
			}
		}
		return height, nil
	}

	// Handle any auto columns.
	for columnIndex, scalar := range columnScalars {
		if scalar.IsAuto() {
			width := 0.0
			for rowIndex := 0; rowIndex < len(rowScalars); rowIndex++ {
				coord := [2]int{columnIndex, rowIndex}
				info, ok := cellMap[coord]
				if !ok {
					continue
				}
				widget := info.widget
				widgetStyles := layoutWidgetStyles(widget)
				if widgetStyles == nil {
					continue
				}
				if widgetStyles.ColumnSpan() != 1 {
					continue
				}
				contentWidth, err := layoutWidgetGetContentWidth(widget, size, viewport)
				if err != nil {
					return nil, err
				}
				gutterWidth, _ := widgetStyles.Gutter().Totals()
				limited, err := applyWidthLimits(widget, contentWidth+gutterWidth)
				if err != nil {
					return nil, err
				}
				if float64(limited) > width {
					width = float64(limited)
				}
			}
			columnScalars[columnIndex] = txcssscalar.ScalarFromNumber(width)
		}
	}

	var columnMinimums []int
	if g.AutoMinimum && g.Shrink {
		columnMinimums = make([]int, tableSizeColumns)
		for index := range columnMinimums {
			columnMinimums[index] = 1
		}
		for columnIndex := 0; columnIndex < tableSizeColumns; columnIndex++ {
			for rowIndex := 0; rowIndex < len(rowScalars); rowIndex++ {
				coord := [2]int{columnIndex, rowIndex}
				info, ok := cellMap[coord]
				if !ok {
					continue
				}
				widget := info.widget
				visual, err := layoutWidgetVisual(widget)
				if err != nil {
					return nil, err
				}
				widgetStyles := layoutWidgetStyles(widget)
				var rules txcss.RulesMap
				gutterWidth := 0
				if widgetStyles != nil {
					rules = widgetStyles.GetRenderRules()
					gutterWidth, _ = widgetStyles.Gutter().Totals()
				}
				minimal := visual.GetMinimalWidth(rules) + gutterWidth
				if minimal > columnMinimums[columnIndex] {
					columnMinimums[columnIndex] = minimal
				}
			}
		}
	}

	columns, err := txcss.Resolve(
		columnScalars,
		size.Width,
		gutterVertical,
		size,
		viewport,
		txcss.WithResolveExpand(g.Expand),
		txcss.WithResolveShrink(g.Shrink),
		txcss.WithResolveMinimums(columnMinimums),
	)
	if err != nil {
		return nil, err
	}

	// Handle any auto rows.
	for rowIndex, scalar := range rowScalars {
		if scalar.IsAuto() {
			height := 0.0
			for columnIndex := 0; columnIndex < len(columnScalars); columnIndex++ {
				coord := [2]int{columnIndex, rowIndex}
				info, ok := cellMap[coord]
				if !ok {
					continue
				}
				widget := info.widget
				widgetStyles := layoutWidgetStyles(widget)
				if widgetStyles == nil {
					continue
				}
				if widgetStyles.RowSpan() != 1 {
					continue
				}
				columnWidth := 0
				if columnIndex < len(columns) {
					columnWidth = columns[columnIndex].Length
				}
				gutterWidth, gutterHeight := widgetStyles.Gutter().Totals()
				contentHeight, err := layoutWidgetGetContentHeight(widget, size, viewport, columnWidth-gutterWidth)
				if err != nil {
					return nil, err
				}
				limited, err := applyHeightLimits(widget, contentHeight+gutterHeight)
				if err != nil {
					return nil, err
				}
				if float64(limited) > height {
					height = float64(limited)
				}
			}
			rowScalars[rowIndex] = txcssscalar.ScalarFromNumber(height)
		}
	}

	rows, err := txcss.Resolve(rowScalars, size.Height, gutterHorizontal, size, viewport)
	if err != nil {
		return nil, err
	}

	placements := make([]WidgetPlacement, 0, len(cellSizeMap))
	maxColumn := len(columns) - 1
	maxRow := len(rows) - 1
	stretchHeight := g.StretchHeight && len(children) > 1

	for _, cell := range cellSizeMap {
		widget := cell.widget
		if cell.column >= len(columns) {
			break
		}
		x := columns[cell.column].Offset
		if cell.row > maxRow {
			break
		}
		y := rows[cell.row].Offset
		columnEnd := cell.column + cell.columnSpan
		if columnEnd > maxColumn {
			columnEnd = maxColumn
		}
		rowEnd := cell.row + cell.rowSpan
		if rowEnd > maxRow {
			rowEnd = maxRow
		}
		x2, cellWidth := columns[columnEnd].Offset, columns[columnEnd].Length
		y2, cellHeight := rows[rowEnd].Offset, rows[rowEnd].Length
		cellSize := txgeom.Size{Width: cellWidth + x2 - x, Height: cellHeight + y2 - y}

		boxModel, err := layoutWidgetGetBoxModel(
			widget,
			cellSize,
			viewport,
			txcss.ResolveRatFromInt(cellSize.Width),
			txcss.ResolveRatFromInt(cellSize.Height),
			true,
			greedy,
		)
		if err != nil {
			return nil, err
		}
		boxWidth := boxModel.Width
		boxHeight := boxModel.Height
		margin := boxModel.Margin

		if stretchHeight && boxHeight.Cmp(txcss.ResolveRatFromInt(cellSize.Height)) <= 0 {
			boxHeight = txcss.ResolveRatFromInt(cellSize.Height)
		}

		regionWidth := txrender.RatTruncInt(new(big.Rat).Add(boxWidth, txcss.ResolveRatFromInt(margin.Width())))
		regionHeight := txrender.RatTruncInt(new(big.Rat).Add(boxHeight, txcss.ResolveRatFromInt(margin.Height())))
		region := txgeom.Region{X: x, Y: y, Width: regionWidth, Height: regionHeight}.
			CropSize(cellSize).
			Shrink(margin).
			Add(offset)

		widgetStyles := layoutWidgetStyles(widget)
		placementOffset := txgeom.Offset{}
		if widgetStyles != nil && widgetStyles.HasRule("offset") {
			placementOffset, err = widgetStyles.Offset().Resolve(cellSize, viewport)
			if err != nil {
				return nil, err
			}
		}

		// As in Python, `absolute` is passed as the `order` positional
		// argument of WidgetPlacement, and the `absolute` field defaults to
		// False.
		absolute := widgetStyles != nil && widgetStyles.HasRule("position") && styles.Position() == txcsstypes.PositionAbsolute
		placementMargin := margin
		if gutterSpacing != nil {
			placementMargin = margin.GrowMaximum(*gutterSpacing)
		}
		order := 0
		if absolute {
			order = 1
		}
		placements = append(placements, WidgetPlacement{
			Region:   region,
			Offset:   placementOffset,
			Margin:   placementMargin,
			Widget:   widget,
			Order:    order,
			Fixed:    false,
			Overlay:  false,
			Absolute: false,
		})
	}

	return placements, nil
}

// gridWidgetCoords gets the coordinates occupied by a cell (Python's
// widget_coords).
func gridWidgetCoords(columnStart, rowStart, columns, rows int) [][2]int {
	coords := make([][2]int, 0, columns*rows)
	for column := columnStart; column < columnStart+columns; column++ {
		for row := rowStart; row < rowStart+rows; row++ {
			coords = append(coords, [2]int{column, row})
		}
	}
	return coords
}

// gridRepeatScalars repeats an iterable of scalars as many times as required
// to return a list of count values (Python's repeat_scalars).
func gridRepeatScalars(scalars []txcssscalar.Scalar, count int) []txcssscalar.Scalar {
	if count <= 0 {
		return nil
	}
	limited := append([]txcssscalar.Scalar(nil), scalars...)
	if len(scalars) == 0 {
		return limited
	}
	for len(limited) < count {
		limited = append(limited, scalars...)
	}
	return limited[:count]
}

// mustParseGridScalar parses a constant scalar such as "1fr" or "auto".
func mustParseGridScalar(text string) txcssscalar.Scalar {
	scalar, err := txcssscalar.ParseScalar(text)
	if err != nil {
		panic(err)
	}
	return scalar
}

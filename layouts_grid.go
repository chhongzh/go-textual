package textual

import (
	"math/big"

	txcss "github.com/chhongzh/go-textualize/css"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
)

// layouts_grid.go is a faithful Go port of textual/layouts/grid.py.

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

	gridSize *[2]int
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

// gridSetup holds the resolved grid dimensions and track scalars used while
// arranging a grid.
type gridSetup struct {
	rowScalars       []txcssscalar.Scalar
	columnScalars    []txcssscalar.Scalar
	gutterHorizontal int
	gutterVertical   int
	tableSizeColumns int
	tableSizeRows    int
	size             txgeom.Size
}

// gridInitialSetup resolves the track scalars and grid sizes from the parent
// styles (Python's GridLayout.arrange setup).
func (g *GridLayout) gridInitialSetup(styles *txcss.RenderStyles, children []any, size txgeom.Size) gridSetup {
	setup := gridSetup{
		rowScalars:       styles.GridRows(),
		columnScalars:    styles.GridColumns(),
		gutterHorizontal: styles.GridGutterHorizontal(),
		gutterVertical:   styles.GridGutterVertical(),
		tableSizeColumns: styles.GridSizeColumns(),
		tableSizeRows:    styles.GridSizeRows(),
		size:             size,
	}
	if len(setup.rowScalars) == 0 {
		if size.Height != 0 && !styles.IsAutoHeight() {
			setup.rowScalars = []txcssscalar.Scalar{mustParseGridScalar("1fr")}
		} else {
			setup.rowScalars = []txcssscalar.Scalar{mustParseGridScalar("auto")}
		}
	}
	if len(setup.columnScalars) == 0 {
		setup.columnScalars = []txcssscalar.Scalar{mustParseGridScalar("1fr")}
	}
	if setup.tableSizeColumns < 1 {
		setup.tableSizeColumns = 1
	}
	containerWidth := size.Width
	if g.MaxColumnWidth != nil {
		columnsCount := containerWidth / *g.MaxColumnWidth
		if len(children) < columnsCount {
			columnsCount = len(children)
		}
		if columnsCount < 1 {
			columnsCount = 1
		}
		containerWidth = columnsCount * *g.MaxColumnWidth
		setup.size = txgeom.Size{Width: containerWidth, Height: size.Height}
	}
	if g.MinColumnWidth != nil {
		computed := (containerWidth + setup.gutterHorizontal) / (*g.MinColumnWidth + setup.gutterHorizontal)
		if computed < 1 {
			computed = 1
		}
		setup.tableSizeColumns = computed
		if len(children) < setup.tableSizeColumns {
			setup.tableSizeColumns = len(children)
		}
		if g.Regular {
			for setup.tableSizeColumns > 1 && len(children)%setup.tableSizeColumns != 0 {
				setup.tableSizeColumns--
			}
		}
	}
	return setup
}

// gridPlaceCells assigns each child to the first free slot of the grid.
func gridPlaceCells(children []any, tableSizeColumns int) (map[[2]int]gridCellCoord, []gridCellEntry, int) {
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
	lastRow := 0
	for _, child := range children {
		columnSpan := 1
		rowSpan := 1
		if childStyles := layoutWidgetStyles(child); childStyles != nil {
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
			column, row := cellCoord[0], cellCoord[1]
			coords := gridWidgetCoords(column, row, columnSpan, rowSpan)
			fits := true
			for _, coord := range coords {
				if _, exists := cellMap[coord]; exists {
					fits = false
					break
				}
			}
			if !fits {
				cellCoord = nextCoord()
				continue
			}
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
			lastRow = row
			break
		}
		cellCoord = nextCoord()
	}
	return cellMap, cellSizeMap, lastRow
}

// gridWidthLimits applies the widget's min-width and max-width limits.
func gridWidthLimits(styles *txcss.RenderStyles, size, viewport txgeom.Size, width int) (int, error) {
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

// gridHeightLimits applies the widget's min-height and max-height limits.
func gridHeightLimits(styles *txcss.RenderStyles, size, viewport txgeom.Size, height int) (int, error) {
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

// gridResolveAutoColumns sizes auto-width columns to their widest content.
func gridResolveAutoColumns(columnScalars, rowScalars []txcssscalar.Scalar, cellMap map[[2]int]gridCellCoord, size, viewport txgeom.Size) error {
	for columnIndex, scalar := range columnScalars {
		if !scalar.IsAuto() {
			continue
		}
		width := 0.0
		for rowIndex := 0; rowIndex < len(rowScalars); rowIndex++ {
			info, ok := cellMap[[2]int{columnIndex, rowIndex}]
			if !ok {
				continue
			}
			widget := info.widget
			widgetStyles := layoutWidgetStyles(widget)
			if widgetStyles == nil || widgetStyles.ColumnSpan() != 1 {
				continue
			}
			contentWidth, err := layoutWidgetGetContentWidth(widget, size, viewport)
			if err != nil {
				return err
			}
			gutterWidth, _ := widgetStyles.Gutter().Totals()
			limited, err := gridWidthLimits(widgetStyles, size, viewport, contentWidth+gutterWidth)
			if err != nil {
				return err
			}
			if float64(limited) > width {
				width = float64(limited)
			}
		}
		columnScalars[columnIndex] = txcssscalar.ScalarFromNumber(width)
	}
	return nil
}

// gridColumnMinimums computes the auto minimum width of every column.
func gridColumnMinimums(tableSizeColumns int, rowScalars []txcssscalar.Scalar, cellMap map[[2]int]gridCellCoord) ([]int, error) {
	columnMinimums := make([]int, tableSizeColumns)
	for index := range columnMinimums {
		columnMinimums[index] = 1
	}
	for columnIndex := 0; columnIndex < tableSizeColumns; columnIndex++ {
		for rowIndex := 0; rowIndex < len(rowScalars); rowIndex++ {
			info, ok := cellMap[[2]int{columnIndex, rowIndex}]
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
	return columnMinimums, nil
}

// gridResolveAutoRows sizes auto-height rows to their tallest content.
func gridResolveAutoRows(rowScalars, columnScalars []txcssscalar.Scalar, columns []txcss.ResolvedDimension, cellMap map[[2]int]gridCellCoord, size, viewport txgeom.Size) error {
	for rowIndex, scalar := range rowScalars {
		if !scalar.IsAuto() {
			continue
		}
		height := 0.0
		for columnIndex := 0; columnIndex < len(columnScalars); columnIndex++ {
			info, ok := cellMap[[2]int{columnIndex, rowIndex}]
			if !ok {
				continue
			}
			widget := info.widget
			widgetStyles := layoutWidgetStyles(widget)
			if widgetStyles == nil || widgetStyles.RowSpan() != 1 {
				continue
			}
			columnWidth := 0
			if columnIndex < len(columns) {
				columnWidth = columns[columnIndex].Length
			}
			gutterWidth, gutterHeight := widgetStyles.Gutter().Totals()
			contentHeight, err := layoutWidgetGetContentHeight(widget, size, viewport, columnWidth-gutterWidth)
			if err != nil {
				return err
			}
			limited, err := gridHeightLimits(widgetStyles, size, viewport, contentHeight+gutterHeight)
			if err != nil {
				return err
			}
			if float64(limited) > height {
				height = float64(limited)
			}
		}
		rowScalars[rowIndex] = txcssscalar.ScalarFromNumber(height)
	}
	return nil
}

// gridBuildPlacements computes the placement of every cell.
func gridBuildPlacements(styles *txcss.RenderStyles, cellSizeMap []gridCellEntry, columns, rows []txcss.ResolvedDimension, viewport txgeom.Size, greedy, stretchHeight bool, offset txgeom.Offset, gutterSpacing *txgeom.Spacing) ([]WidgetPlacement, error) {
	placements := make([]WidgetPlacement, 0, len(cellSizeMap))
	maxColumn := len(columns) - 1
	maxRow := len(rows) - 1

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
		columnEnd := min(cell.column+cell.columnSpan, maxColumn)
		rowEnd := min(cell.row+cell.rowSpan, maxRow)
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

// Arrange arranges children into a grid (Python's GridLayout.arrange).
func (g *GridLayout) Arrange(parent any, children []any, size txgeom.Size, greedy bool) (ArrangeResult, error) {
	layoutWidgetPreLayout(parent, g)
	styles := layoutWidgetStyles(parent)
	if styles == nil {
		return nil, nil
	}

	setup := g.gridInitialSetup(styles, children, size)
	size = setup.size
	viewport := layoutAppViewportSize(layoutWidgetApp(parent))
	offset := txgeom.Offset{}
	var gutterSpacing *txgeom.Spacing
	if styles.Keyline().Edge != txcsstypes.EdgeTypeNone {
		size = size.Sub(txgeom.Size{Width: 2, Height: 2})
		offset = txgeom.Offset{X: 1, Y: 1}
		gutterSpacing = &txgeom.Spacing{
			Top:    setup.gutterVertical,
			Right:  setup.gutterHorizontal,
			Bottom: setup.gutterVertical,
			Left:   setup.gutterHorizontal,
		}
	}

	cellMap, cellSizeMap, lastRow := gridPlaceCells(children, setup.tableSizeColumns)
	columnScalars := gridRepeatScalars(setup.columnScalars, setup.tableSizeColumns)
	tableSizeRows := setup.tableSizeRows
	if tableSizeRows == 0 {
		tableSizeRows = lastRow + 1
	}
	rowScalars := gridRepeatScalars(setup.rowScalars, tableSizeRows)
	g.gridSize = &[2]int{setup.tableSizeColumns, tableSizeRows}

	// Handle any auto columns.
	if err := gridResolveAutoColumns(columnScalars, rowScalars, cellMap, size, viewport); err != nil {
		return nil, err
	}

	var columnMinimums []int
	if g.AutoMinimum && g.Shrink {
		var err error
		columnMinimums, err = gridColumnMinimums(setup.tableSizeColumns, rowScalars, cellMap)
		if err != nil {
			return nil, err
		}
	}

	columns, err := txcss.Resolve(
		columnScalars,
		size.Width,
		setup.gutterVertical,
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
	if autoRowsErr := gridResolveAutoRows(rowScalars, columnScalars, columns, cellMap, size, viewport); autoRowsErr != nil {
		return nil, autoRowsErr
	}

	rows, err := txcss.Resolve(rowScalars, size.Height, setup.gutterHorizontal, size, viewport)
	if err != nil {
		return nil, err
	}

	stretchHeight := g.StretchHeight && len(children) > 1
	return gridBuildPlacements(styles, cellSizeMap, columns, rows, viewport, greedy, stretchHeight, offset, gutterSpacing)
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
